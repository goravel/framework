package orm

import (
	"context"
	"database/sql"

	"github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/db"
)

type Orm interface {
	// Config gets the database config.
	Config() database.Config
	// Connection gets an Orm instance from the connection pool.
	Connection(name string) Orm
	// DB gets the underlying database connection.
	DB() (*sql.DB, error)
	// Factory gets a new factory instance for the given model name.
	Factory() Factory
	// DatabaseName gets the current database name.
	DatabaseName() string
	// Name gets the current connection name.
	Name() string
	// Observe registers an observer with the Orm.
	Observe(model any, observer Observer)
	// Query gets a new query builder instance.
	Query() Query
	// Fresh closes the cached connections and their pools, then resets the Orm and the
	// database query builder instances and resolves both again before returning.
	//
	// Fresh is a test setup operation: call it while nothing else uses the Orm or the database
	// query builder, and do not use references resolved before it, because their pools are closed.
	Fresh()
	// SetQuery sets the query builder instance.
	SetQuery(query Query)
	// Transaction runs a callback wrapped in a database transaction.
	Transaction(txFunc func(tx Query) error) error
	// WithContext sets the context to be used by the Orm.
	WithContext(ctx context.Context) Orm
}

type Query interface {
	// Association gets an association instance by name.
	Association(association string) Association
	// Begin begins a new transaction
	// DEPRECATED Use BeginTransaction instead.
	Begin() (Query, error)
	// BeginTransaction begins a new transaction
	BeginTransaction() (Query, error)
	// Chunk chunks the query into smaller chunks. Set an order to get the chunks in a stable order, and use
	// ChunkByID instead if the callback changes the rows that the query matches.
	Chunk(size uint64, callback func(rows []db.Row) error) error
	// ChunkByID chunks the query by comparing the column, "id" by default, with its last value instead of using
	// an offset, so the callback can safely update or delete the rows it receives. The column must be unique and
	// selected. The results are always ordered by the column, any other order is ignored.
	ChunkByID(size uint64, callback func(rows []db.Row) error, column ...string) error
	// ChunkByIDDesc is the same as ChunkByID, but in descending order.
	ChunkByIDDesc(size uint64, callback func(rows []db.Row) error, column ...string) error
	// Commit commits the changes in a transaction.
	Commit() error
	// Context gets the context used by the query.
	Context() context.Context
	// Count retrieve the "count" result of the query.
	Count() (int64, error)
	// Create inserts new record into the database.
	Create(value any) error
	// CrossJoin adds a CROSS JOIN to the query. Pass only the table expression, e.g. "roles", the
	// "CROSS JOIN" keyword is added automatically. args only fill "?" placeholders in that expression.
	CrossJoin(query string, args ...any) Query
	// Cursor returns a cursor, use scan to iterate over the returned rows.
	// If the iteration is stopped before the channel is closed (e.g. break), cancel the context passed to
	// WithContext, otherwise the underlying goroutine, rows and connection are not released.
	Cursor() chan db.Row
	// DB gets the underlying database connection.
	DB() (*sql.DB, error)
	// Decrement decrements the given column's value by the given amount (default 1).
	// When the query has a model with a primary key (Model(&user)), the column and updated_at
	// of that model are also updated in memory. JSON path columns (data->x) are not supported.
	Decrement(column string, value ...uint64) error
	// Delete deletes records matching given conditions, if the conditions are empty will delete all records.
	Delete(value ...any) (*db.Result, error)
	// Distinct specifies distinct fields to query.
	Distinct(columns ...string) Query
	// DoesntExist determines if no rows exist for the current query.
	DoesntExist() (bool, error)
	// DoesntHave adds a condition that the model has no related records through the relation.
	// See Has for the relation names.
	DoesntHave(relation string) Query
	// Driver gets the driver for the query.
	Driver() string
	// Each executes the query and passes each row to the callback.
	Each(callback func(row db.Row) error) error
	// Exec executes raw sql
	Exec(sql string, values ...any) (*db.Result, error)
	// Exists returns true if matching records exist; otherwise, it returns false.
	Exists() (bool, error)
	// Find finds records that match given conditions. A single string cond is bound to the primary key when the
	// model's primary key is a string (e.g. UUID, ULID); use Where for raw SQL conditions.
	Find(dest any, conds ...any) error
	// FindOrFail finds records that match given conditions or throws an error. A single string cond is bound to the
	// primary key when the model's primary key is a string (e.g. UUID, ULID); use Where for raw SQL conditions.
	FindOrFail(dest any, conds ...any) error
	// First finds record that match given conditions.
	First(dest any) error
	// FirstOr finds the first record that matches the given conditions or
	// execute the callback and return its result if no record is found.
	FirstOr(dest any, callback func() error) error
	// FirstOrCreate finds the first record that matches the given attributes
	// or create a new one with those attributes if none was found.
	FirstOrCreate(dest any, conds ...any) error
	// FirstOrFail finds the first record that matches the given conditions or throws an error.
	FirstOrFail(dest any) error
	// FirstOrNew finds the first record that matches the given conditions or
	// return a new instance of the model initialized with those attributes.
	FirstOrNew(dest any, attributes any, values ...any) error
	// ForceDelete forces delete records matching given conditions.
	ForceDelete(value ...any) (*db.Result, error)
	// Get retrieves all rows from the database.
	Get(dest any) error
	// Group specifies the group method on the query.
	// DEPRECATED Use GroupBy instead.
	Group(column string) Query
	// GroupBy specifies the group method on the query.
	GroupBy(column ...string) Query
	// Has adds a condition that the model has related records through the relation: the Go field name of a
	// relationship, as in With, e.g. "Books", or a nested path such as "Books.Author". By default at least one
	// related record is required; an operator and a count compare their number instead, e.g. Has("Books", ">=", 3).
	// The model of the query, from Model or the destination of Find, First or similar, must be set.
	Has(relation string, args ...any) Query
	// Having specifying HAVING conditions for the query.
	Having(query any, args ...any) Query
	// Increment increments the given column's value by the given amount (default 1).
	// When the query has a model with a primary key (Model(&user)), the column and updated_at
	// of that model are also updated in memory. JSON path columns (data->x) are not supported.
	Increment(column string, value ...uint64) error
	// InRandomOrder specifies the order randomly.
	InRandomOrder() Query
	// InTransaction checks if the query is in a transaction.
	InTransaction() bool
	// Join specifying JOIN conditions for the query.
	Join(query string, args ...any) Query
	// Latest orders the query by the given column descending, default column is "created_at".
	// The column follows the OrderBy rule.
	Latest(column ...string) Query
	// LeftJoin adds a LEFT JOIN to the query. Pass the table and its condition without the keyword,
	// e.g. "posts ON posts.user_id = users.id", the "LEFT JOIN" keyword is added automatically.
	LeftJoin(query string, args ...any) Query
	// Limit the number of records returned.
	Limit(limit int) Query
	// Load loads a relationship for the model.
	Load(dest any, relation string, args ...any) error
	// LoadMissing loads a relationship for the model that is not already loaded.
	LoadMissing(dest any, relation string, args ...any) error
	// LockForUpdate locks the selected rows in the table for updating.
	LockForUpdate() Query
	// Model sets the model instance to be queried.
	Model(value any) Query
	// Offset specifies the number of records to skip before starting to return the records.
	Offset(offset int) Query
	// Omit specifies columns that should be omitted from the query.
	Omit(columns ...string) Query
	// Order specifies the order in which the results should be returned.
	// Order is raw by definition, so never pass user input to it.
	// DEPRECATED Use OrderByRaw instead.
	Order(value any) Query
	// OrderBy specifies the order should be ascending.
	// The column must be a plain column name (group, users.group) or a JSON selector (data->name), and the
	// direction must be ASC or DESC. A plain column and a JSON selector are quoted or compiled by the
	// connection that runs the query; anything else fails and must go through OrderByRaw.
	OrderBy(column string, direction ...string) Query
	// OrderByDesc specifies the order should be descending.
	// The column follows the OrderBy rule.
	OrderByDesc(column string) Query
	// OrderByRaw specifies the order should be raw. It is put into the SQL as is, so never pass user input to it.
	OrderByRaw(raw string) Query
	// OrDoesntHave adds an "or" condition that the model has no related records through the relation.
	OrDoesntHave(relation string) Query
	// OrHas adds an "or" condition that the model has related records through the relation, like Has.
	OrHas(relation string, args ...any) Query
	// OrWhere add an "or where" clause to the query.
	OrWhere(query any, args ...any) Query
	// OrWhereBetween adds an "or where column between x and y" clause to the query.
	OrWhereBetween(column string, x, y any) Query
	// OrWhereColumn adds an "or where" clause comparing two columns to the query.
	OrWhereColumn(column1 string, column2 ...string) Query
	// OrWhereDoesntHave adds an "or" condition that the model has no related records matching the callback.
	OrWhereDoesntHave(relation string, callback func(Query) Query) Query
	// OrWhereHas adds an "or" condition that the model has related records matching the callback, like WhereHas.
	OrWhereHas(relation string, callback func(Query) Query, args ...any) Query
	// OrWhereIn adds an "or where column in" clause to the query.
	OrWhereIn(column string, values []any) Query
	// OrWhereJsonContains adds an "or where JSON contains" clause to the query.
	OrWhereJsonContains(column string, value any) Query
	// OrWhereJsonContainsKey add a clause that determines if a JSON path exists to the query.
	OrWhereJsonContainsKey(column string) Query
	// OrWhereJsonDoesntContain add an "or where JSON not contains" clause to the query.
	OrWhereJsonDoesntContain(column string, value any) Query
	// OrWhereJsonDoesntContainKey add a clause that determines if a JSON path does not exist to the query.
	OrWhereJsonDoesntContainKey(column string) Query
	// OrWhereJsonLength add an "or where JSON length" clause to the query.
	OrWhereJsonLength(column string, length int) Query
	// OrWhereLike adds an "or where column like" clause to the query.
	OrWhereLike(column string, value string) Query
	// OrWhereNot adds an "or where not" clause that negates the given conditions as a group.
	OrWhereNot(query any, args ...any) Query
	// OrWhereNotBetween adds an "or where column not between x and y" clause to the query.
	OrWhereNotBetween(column string, x, y any) Query
	// OrWhereNotIn adds an "or where column not in" clause to the query.
	OrWhereNotIn(column string, values []any) Query
	// OrWhereNotLike adds an "or where column not like" clause to the query.
	OrWhereNotLike(column string, value string) Query
	// OrWhereNotNull adds an "or where column is not null" clause to the query.
	OrWhereNotNull(column string) Query
	// OrWhereNull adds a "or where column is null" clause to the query.
	OrWhereNull(column string) Query
	// OrWhereRaw adds a raw "or where" clause to the query.
	OrWhereRaw(raw string, args []any) Query
	// Paginate the given query into a simple paginator.
	Paginate(page, limit int, dest any, total *int64) error
	// Pluck retrieves a single column from the database.
	Pluck(column string, dest any) error
	// Raw creates a raw query.
	Raw(sql string, values ...any) Query
	// Restore restores a soft deleted model.
	Restore(model ...any) (*db.Result, error)
	// RightJoin adds a RIGHT JOIN to the query. Pass the table and its condition without the keyword,
	// e.g. "posts ON posts.user_id = users.id", the "RIGHT JOIN" keyword is added automatically.
	RightJoin(query string, args ...any) Query
	// Rollback rolls back the changes in a transaction.
	Rollback() error
	// Save updates value in a database
	Save(value any) error
	// SaveQuietly updates value in a database without firing events
	SaveQuietly(value any) error
	// Scan scans the query result and populates the destination object.
	Scan(dest any) error
	// Scopes applies one or more query scopes.
	Scopes(funcs ...func(Query) Query) Query
	// Select specifies fields that should be retrieved from the database.
	Select(columns ...string) Query
	// SelectRaw specifies a raw SQL query for selecting fields.
	SelectRaw(query any, args ...any) Query
	// SharedLock locks the selected rows in the table.
	SharedLock() Query
	// Sum calculates the sum of a column's values and populates the destination object.
	Sum(column string, dest any) error
	// Avg calculates the average of a column's values.
	Avg(column string, dest any) error
	// Min calculates the minimum value of a column.
	Min(column string, dest any) error
	// Max calculates the maximum value of a column.
	Max(column string, dest any) error
	// Table specifies the table for the query.
	Table(name string, args ...any) Query
	// ToSql returns the query as a SQL string.
	ToSql() ToSql
	// ToRawSql returns the query as a raw SQL string.
	ToRawSql() ToSql
	// Update updates records with the given column and values
	Update(column any, value ...any) (*db.Result, error)
	// UpdateOrCreate finds the first record that matches the given attributes
	// or create a new one with those attributes if none was found.
	UpdateOrCreate(dest any, attributes any, values any) error
	// Value gets a single column's value from the first result of a query.
	Value(column string, dest any) error
	// When executes the callback if the condition is true, otherwise the falseCallback if it is given.
	When(condition bool, callback func(query Query) Query, falseCallback ...func(query Query) Query) Query
	// Where add a "where" clause to the query.
	Where(query any, args ...any) Query
	// WhereAll adds a "where all columns match" clause to the query.
	WhereAll(columns []string, args ...any) Query
	// WhereAny adds a "where any of columns match" clause to the query.
	WhereAny(columns []string, args ...any) Query
	// WhereBetween adds a "where column between x and y" clause to the query.
	WhereBetween(column string, x, y any) Query
	// WhereColumn adds a "where" clause comparing two columns to the query.
	WhereColumn(column1 string, column2 ...string) Query
	// WhereDoesntHave adds a condition that the model has no related records through the relation matching the
	// callback, which receives a query on the related model.
	WhereDoesntHave(relation string, callback func(Query) Query) Query
	// WhereExists adds an exists clause to the query.
	WhereExists(query func() Query) Query
	// WhereHas adds a condition that the model has related records through the relation matching the callback,
	// which receives a query on the related model. See Has for the relation names and the optional operator and
	// count, e.g. WhereHas("Books", func(q Query) Query { return q.Where("published", true) }, ">=", 2).
	WhereHas(relation string, callback func(Query) Query, args ...any) Query
	// WhereIn adds a "where column in" clause to the query.
	WhereIn(column string, values []any) Query
	// WhereJsonContains add a "where JSON contains" clause to the query.
	WhereJsonContains(column string, value any) Query
	// WhereJsonContainsKey add a clause that determines if a JSON path exists to the query.
	WhereJsonContainsKey(column string) Query
	// WhereJsonDoesntContain add a "where JSON not contains" clause to the query.
	WhereJsonDoesntContain(column string, value any) Query
	// WhereJsonDoesntContainKey add a clause that determines if a JSON path does not exist to the query.
	WhereJsonDoesntContainKey(column string) Query
	// WhereJsonLength add a "where JSON length" clause to the query.
	WhereJsonLength(column string, length int) Query
	// WhereLike adds a "where like" clause to the query.
	WhereLike(column string, value string) Query
	// WhereNone adds a "where none of columns match" clause to the query.
	WhereNone(columns []string, args ...any) Query
	// WhereNot adds a "where not" clause that negates the given conditions as a group.
	WhereNot(query any, args ...any) Query
	// WhereNotBetween adds a "where column not between x and y" clause to the query.
	WhereNotBetween(column string, x, y any) Query
	// WhereNotIn adds a "where column not in" clause to the query.
	WhereNotIn(column string, values []any) Query
	// WhereNotLike adds a "where not like" clause to the query.
	WhereNotLike(column string, value string) Query
	// WhereNotNull adds a "where column is not null" clause to the query.
	WhereNotNull(column string) Query
	// WhereNull adds a "where column is null" clause to the query.
	WhereNull(column string) Query
	// WhereRaw adds a raw where clause to the query.
	WhereRaw(raw string, args []any) Query
	// WithoutEvents disables event firing for the query.
	WithoutEvents() Query
	// WithoutGlobalScopes disables all global scopes for the query.
	WithoutGlobalScopes(names ...string) Query
	// WithTrashed allows soft deleted models to be included in the results.
	WithTrashed() Query
	// With returns a new query instance with the given relationships eager loaded.
	With(query string, args ...any) Query
	// WithCount selects the number of related records as an extra column. The relation is the Go field
	// name of a relationship. The column is the relation in snake case with a "_count" suffix, such as
	// "books_count" for "Books", and "Books as published_books_count" sets its name. The model needs a
	// field for the column, such as `BooksCount int64` with the tag `gorm:"->"`. The callback receives a
	// query on the related model and limits the records that are counted. The model of the query, from
	// Model or the destination of Find, First or similar, must be set.
	WithCount(relation string, callback ...func(Query) Query) Query
}

type QueryWithContext interface {
	WithContext(ctx context.Context) Query
}

type QueryWithObserver interface {
	Observe(model any, observer Observer)
}

type Association interface {
	// Find finds records that match given conditions.
	Find(out any, conds ...any) error
	// Append appending a model to the association.
	Append(values ...any) error
	// Replace replaces the association with the given value.
	Replace(values ...any) error
	// Delete deletes the given value from the association.
	Delete(values ...any) error
	// Clear clears the association.
	Clear() error
	// Count returns the number of records in the association.
	Count() int64
}

type ModelWithConnection interface {
	// Connection gets the connection name for the model.
	Connection() string
}

type ModelWithGlobalScopes interface {
	GlobalScopes() map[string]func(Query) Query
}

type ToSql interface {
	Count() string
	Create(value any) string
	Delete(value ...any) string
	// Find binds a single string cond to the primary key when the model's primary key is a string, like Query.Find.
	Find(dest any, conds ...any) string
	First(dest any) string
	ForceDelete(value ...any) string
	Get(dest any) string
	Pluck(column string, dest any) string
	Save(value any) string
	Sum(column string, dest any) string
	Update(column any, value ...any) string
}
