package gorm

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"
	gormtests "gorm.io/gorm/utils/tests"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsdb "github.com/goravel/framework/contracts/database/db"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/errors"
)

func TestChunk(t *testing.T) {
	tests := []struct {
		name            string
		pages           [][]any
		run             func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error
		expectedSizes   []int
		expectedQueries []string
		expectedErr     error
	}{
		{
			name:  "Chunk stops at a chunk that is not full",
			pages: [][]any{{1, 2}, {3}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.OrderBy("id").Chunk(2, callback)
			},
			expectedSizes: []int{2, 1},
			expectedQueries: []string{
				"SELECT * FROM `users` ORDER BY `id` LIMIT ? [2]",
				"SELECT * FROM `users` ORDER BY `id` LIMIT ? OFFSET ? [2 2]",
			},
		},
		{
			name:  "Chunk stops at an empty chunk",
			pages: [][]any{{1, 2}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Chunk(2, callback)
			},
			expectedSizes: []int{2},
			expectedQueries: []string{
				"SELECT * FROM `users` LIMIT ? [2]",
				"SELECT * FROM `users` LIMIT ? OFFSET ? [2 2]",
			},
		},
		{
			name:  "Chunk respects offset and limit",
			pages: [][]any{{2, 3}, {4}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Offset(1).Limit(3).Chunk(2, callback)
			},
			expectedSizes: []int{2, 1},
			expectedQueries: []string{
				"SELECT * FROM `users` LIMIT ? OFFSET ? [2 1]",
				"SELECT * FROM `users` LIMIT ? OFFSET ? [1 3]",
			},
		},
		{
			name:  "Chunk stops when the limit is reached",
			pages: [][]any{{1, 2}, {3, 4}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Limit(2).Chunk(2, callback)
			},
			expectedSizes:   []int{2},
			expectedQueries: []string{"SELECT * FROM `users` LIMIT ? [2]"},
		},
		{
			name: "Chunk with an invalid size",
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Chunk(0, callback)
			},
			expectedErr: errors.DatabaseInvalidChunkSize,
		},
		{
			name:  "Each fetches the rows in chunks of 1000",
			pages: [][]any{{1, 2}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Each(func(row contractsdb.Row) error {
					return callback([]contractsdb.Row{row})
				})
			},
			expectedSizes:   []int{1, 1},
			expectedQueries: []string{"SELECT * FROM `users` LIMIT ? [1000]"},
		},
		{
			name:  "ChunkByID replaces the orders",
			pages: [][]any{{1, 2}, {3}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.OrderBy("name").ChunkByID(2, callback)
			},
			expectedSizes: []int{2, 1},
			expectedQueries: []string{
				"SELECT * FROM `users` ORDER BY `id` LIMIT ? [2]",
				"SELECT * FROM `users` WHERE `id` > ? ORDER BY `id` LIMIT ? [2 2]",
			},
		},
		{
			name:  "ChunkByID groups the conditions",
			pages: [][]any{{1, 2}, {5, 6}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Where("a", 1).OrWhere("b", 2).ChunkByID(2, callback)
			},
			expectedSizes: []int{2, 2},
			expectedQueries: []string{
				"SELECT * FROM `users` WHERE `a` = ? OR `b` = ? ORDER BY `id` LIMIT ? [1 2 2]",
				"SELECT * FROM `users` WHERE (`a` = ? OR `b` = ?) AND `id` > ? ORDER BY `id` LIMIT ? [1 2 2 2]",
				"SELECT * FROM `users` WHERE (`a` = ? OR `b` = ?) AND `id` > ? ORDER BY `id` LIMIT ? [1 2 6 2]",
			},
		},
		{
			name:  "ChunkByID groups a raw OR condition",
			pages: [][]any{{1, 2}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Where("a = ? OR b = ?", 1, 2).ChunkByID(2, callback)
			},
			expectedSizes: []int{2},
			expectedQueries: []string{
				"SELECT * FROM `users` WHERE a = ? OR b = ? ORDER BY `id` LIMIT ? [1 2 2]",
				"SELECT * FROM `users` WHERE (a = ? OR b = ?) AND `id` > ? ORDER BY `id` LIMIT ? [1 2 2 2]",
			},
		},
		{
			name:  "ChunkByID applies the offset to the first chunk only",
			pages: [][]any{{2, 3}, {4}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Offset(1).Limit(3).ChunkByID(2, callback)
			},
			expectedSizes: []int{2, 1},
			expectedQueries: []string{
				"SELECT * FROM `users` ORDER BY `id` LIMIT ? OFFSET ? [2 1]",
				"SELECT * FROM `users` WHERE `id` > ? ORDER BY `id` LIMIT ? [3 1]",
			},
		},
		{
			name:  "ChunkByIDDesc with a qualified column",
			pages: [][]any{{3, 2}, {1}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.ChunkByIDDesc(2, callback, "users.id")
			},
			expectedSizes: []int{2, 1},
			expectedQueries: []string{
				"SELECT * FROM `users` ORDER BY `users`.`id` DESC LIMIT ? [2]",
				"SELECT * FROM `users` WHERE `users`.`id` < ? ORDER BY `users`.`id` DESC LIMIT ? [2 2]",
			},
		},
		{
			name:  "ChunkByID without the column in the result",
			pages: [][]any{{1, 2}},
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.ChunkByID(2, callback, "uuid")
			},
			expectedSizes:   []int{2},
			expectedQueries: []string{"SELECT * FROM `users` ORDER BY `uuid` LIMIT ? [2]"},
			expectedErr:     errors.DatabaseChunkColumnNotFound,
		},
		{
			name: "ChunkByID with an invalid size",
			run: func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
				return query.ChunkByID(0, callback)
			},
			expectedErr: errors.DatabaseInvalidChunkSize,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			query, fake := newChunkQuery(t, &chunkDriver{column: "id", pages: test.pages})

			var sizes []int
			err := test.run(query, func(rows []contractsdb.Row) error {
				sizes = append(sizes, len(rows))
				return nil
			})

			if test.expectedErr != nil {
				assert.ErrorIs(t, err, test.expectedErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, test.expectedSizes, sizes)
			assert.Equal(t, test.expectedQueries, fake.queries)
		})
	}
}

func TestChunkErrors(t *testing.T) {
	chunks := map[string]func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error{
		"Chunk": func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
			return query.Chunk(2, callback)
		},
		"Each": func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
			return query.Each(func(row contractsdb.Row) error {
				return callback([]contractsdb.Row{row})
			})
		},
		"ChunkByID": func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
			return query.ChunkByID(2, callback)
		},
		"ChunkByIDDesc": func(query contractsorm.Query, callback func(rows []contractsdb.Row) error) error {
			return query.ChunkByIDDesc(2, callback)
		},
	}

	for name, chunk := range chunks {
		t.Run(name+" returns the error of the query", func(t *testing.T) {
			query, _ := newChunkQuery(t, &chunkDriver{column: "id", err: assert.AnError})
			calls := 0
			err := chunk(query, func(rows []contractsdb.Row) error {
				calls++
				return nil
			})

			assert.ErrorIs(t, err, assert.AnError)
			assert.Equal(t, 0, calls)
		})

		t.Run(name+" stops when the callback returns an error", func(t *testing.T) {
			query, fake := newChunkQuery(t, &chunkDriver{column: "id", pages: [][]any{{1, 2}, {3, 4}}})
			calls := 0
			err := chunk(query, func(rows []contractsdb.Row) error {
				calls++
				return assert.AnError
			})

			assert.Equal(t, assert.AnError, err)
			assert.Equal(t, 1, calls)
			assert.Len(t, fake.queries, 1)
		})
	}
}

// chunkDriver is a database/sql driver that records its queries and answers them with the pages in order, one
// row per id. A query without a page left gets no rows, a query with err fails.
type chunkDriver struct {
	column  string
	err     error
	pages   [][]any
	queries []string
}

func (r *chunkDriver) Open(string) (driver.Conn, error) { return &chunkConn{driver: r}, nil }

type chunkConn struct{ driver *chunkDriver }

func (r *chunkConn) Prepare(query string) (driver.Stmt, error) {
	return &chunkStmt{driver: r.driver, query: query}, nil
}
func (r *chunkConn) Close() error              { return nil }
func (r *chunkConn) Begin() (driver.Tx, error) { return nil, assert.AnError }

type chunkStmt struct {
	driver *chunkDriver
	query  string
}

func (r *chunkStmt) Close() error                               { return nil }
func (r *chunkStmt) NumInput() int                              { return -1 }
func (r *chunkStmt) Exec([]driver.Value) (driver.Result, error) { return nil, assert.AnError }
func (r *chunkStmt) Query(args []driver.Value) (driver.Rows, error) {
	r.driver.queries = append(r.driver.queries, fmt.Sprintf("%s %v", r.query, args))
	if r.driver.err != nil {
		return nil, r.driver.err
	}

	rows := &chunkRows{column: r.driver.column}
	if len(r.driver.pages) > 0 {
		rows.ids, r.driver.pages = r.driver.pages[0], r.driver.pages[1:]
	}

	return rows, nil
}

type chunkRows struct {
	column string
	ids    []any
}

func (r *chunkRows) Columns() []string { return []string{r.column} }
func (r *chunkRows) Close() error      { return nil }
func (r *chunkRows) Next(dest []driver.Value) error {
	if len(r.ids) == 0 {
		return io.EOF
	}
	dest[0], r.ids = r.ids[0], r.ids[1:]

	return nil
}

var chunkDriverID atomic.Int64

func newChunkQuery(t *testing.T, fake *chunkDriver) (contractsorm.Query, *chunkDriver) {
	name := fmt.Sprintf("goravel-orm-chunk-%d", chunkDriverID.Add(1))
	sql.Register(name, fake)

	sqlDB, err := sql.Open(name, "")
	assert.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gormio.Open(gormtests.DummyDialector{}, &gormio.Config{ConnPool: sqlDB, Logger: logger.Discard})
	assert.NoError(t, err)

	return NewQuery(context.Background(), nil, contractsdatabase.Config{}, db, nil, nil, nil, nil, nil).Table("users"), fake
}
