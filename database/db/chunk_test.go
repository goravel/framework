package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"sync/atomic"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	gormio "gorm.io/gorm"
	gormtests "gorm.io/gorm/utils/tests"

	contractsdb "github.com/goravel/framework/contracts/database/db"
	"github.com/goravel/framework/errors"
	mocksdriver "github.com/goravel/framework/mocks/database/driver"
	mockslogger "github.com/goravel/framework/mocks/database/logger"
)

func TestChunkByID(t *testing.T) {
	tests := []struct {
		name            string
		pages           [][]any
		queryErr        error
		callbackErr     error
		run             func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error
		expectedSizes   []int
		expectedQueries []string
		expectedErr     error
	}{
		{
			name:  "replaces the orders and stops at a chunk that is not full",
			pages: [][]any{{1, 2}, {3}},
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.OrderBy("name").InRandomOrder().ChunkByID(2, callback)
			},
			expectedSizes: []int{2, 1},
			expectedQueries: []string{
				"SELECT * FROM users ORDER BY id ASC LIMIT 2 []",
				"SELECT * FROM users WHERE id > ? ORDER BY id ASC LIMIT 2 [2]",
			},
		},
		{
			name:  "groups the conditions and stops at an empty chunk",
			pages: [][]any{{1, 2}},
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Where("a", 1).OrWhere("b", 2).ChunkByID(2, callback)
			},
			expectedSizes: []int{2},
			expectedQueries: []string{
				"SELECT * FROM users WHERE (a = ? OR b = ?) ORDER BY id ASC LIMIT 2 [1 2]",
				"SELECT * FROM users WHERE (((a = ? OR b = ?)) AND id > ?) ORDER BY id ASC LIMIT 2 [1 2 2]",
			},
		},
		{
			name:  "groups a raw OR condition",
			pages: [][]any{{1, 2}},
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Where("a = ? OR b = ?", 1, 2).ChunkByID(2, callback)
			},
			expectedSizes: []int{2},
			expectedQueries: []string{
				"SELECT * FROM users WHERE a = ? OR b = ? ORDER BY id ASC LIMIT 2 [1 2]",
				"SELECT * FROM users WHERE ((a = ? OR b = ?) AND id > ?) ORDER BY id ASC LIMIT 2 [1 2 2]",
			},
		},
		{
			name:  "applies the offset to the first chunk only and respects the limit",
			pages: [][]any{{2, 3}, {4}, {5}},
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.Offset(1).Limit(3).ChunkByID(2, callback)
			},
			expectedSizes: []int{2, 1},
			expectedQueries: []string{
				"SELECT * FROM users ORDER BY id ASC LIMIT 2 OFFSET 1 []",
				"SELECT * FROM users WHERE id > ? ORDER BY id ASC LIMIT 1 [3]",
			},
		},
		{
			name:  "descending with a qualified column",
			pages: [][]any{{3, 2}, {1}},
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.ChunkByIDDesc(2, callback, "users.id")
			},
			expectedSizes: []int{2, 1},
			expectedQueries: []string{
				"SELECT * FROM users ORDER BY users.id DESC LIMIT 2 []",
				"SELECT * FROM users WHERE users.id < ? ORDER BY users.id DESC LIMIT 2 [2]",
			},
		},
		{
			name:  "without the column in the result",
			pages: [][]any{{1, 2}},
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.ChunkByID(2, callback, "uuid")
			},
			expectedSizes:   []int{2},
			expectedQueries: []string{"SELECT * FROM users ORDER BY uuid ASC LIMIT 2 []"},
			expectedErr:     errors.DatabaseChunkColumnNotFound,
		},
		{
			name: "invalid size",
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.ChunkByID(0, callback)
			},
			expectedErr: errors.DatabaseInvalidChunkSize,
		},
		{
			name:     "returns the error of the query",
			queryErr: assert.AnError,
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.ChunkByID(2, callback)
			},
			expectedQueries: []string{"SELECT * FROM users ORDER BY id ASC LIMIT 2 []"},
			expectedErr:     assert.AnError,
		},
		{
			name:        "stops when the callback returns an error",
			pages:       [][]any{{1, 2}, {3, 4}},
			callbackErr: assert.AnError,
			run: func(query contractsdb.Query, callback func(rows []contractsdb.Row) error) error {
				return query.ChunkByID(2, callback)
			},
			expectedSizes:   []int{2},
			expectedQueries: []string{"SELECT * FROM users ORDER BY id ASC LIMIT 2 []"},
			expectedErr:     assert.AnError,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			query, fake := newChunkQuery(t, &chunkDriver{column: "id", err: test.queryErr, pages: test.pages})

			var sizes []int
			err := test.run(query, func(rows []contractsdb.Row) error {
				sizes = append(sizes, len(rows))
				return test.callbackErr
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

func newChunkQuery(t *testing.T, fake *chunkDriver) (contractsdb.Query, *chunkDriver) {
	name := fmt.Sprintf("goravel-db-chunk-%d", chunkDriverID.Add(1))
	sql.Register(name, fake)

	sqlDB, err := sql.Open(name, "")
	assert.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	gormDB, err := gormio.Open(gormtests.DummyDialector{}, &gormio.Config{ConnPool: sqlDB})
	assert.NoError(t, err)

	mockGrammar := mocksdriver.NewGrammar(t)
	mockGrammar.EXPECT().CompilePlaceholderFormat().Return(nil).Maybe()
	mockLogger := mockslogger.NewLogger(t)
	mockLogger.EXPECT().Trace(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return().Maybe()

	builder := &Builder{DB: sqlx.NewDb(sqlDB, name), gormDB: gormDB}

	return NewQuery(context.Background(), builder, builder, mockGrammar, mockLogger, "users", nil), fake
}
