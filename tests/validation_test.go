package tests

import (
	"context"
	"testing"

	"github.com/goravel/sqlite"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/database"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	contractsvalidation "github.com/goravel/framework/contracts/validation"
	databaseorm "github.com/goravel/framework/database/orm"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	"github.com/goravel/framework/validation"
)

type ValidationTestSuite struct {
	suite.Suite
	queries map[string]*TestQuery
}

func TestValidationTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, &ValidationTestSuite{queries: make(map[string]*TestQuery)})
}

func (s *ValidationTestSuite) SetupSuite() {
	s.queries = NewTestQueryBuilder().All("", false)
}

func (s *ValidationTestSuite) SetupTest() {
	for _, query := range s.queries {
		query.CreateTable(TestTableProducts)
	}
}

func (s *ValidationTestSuite) TearDownSuite() {
	if s.queries[sqlite.Name] != nil {
		docker, err := s.queries[sqlite.Name].Driver().Docker()
		s.NoError(err)
		s.NoError(docker.Shutdown())
	}
}

// useOrm points the validation package at a real ORM for one driver.
func (s *ValidationTestSuite) useOrm(query *TestQuery) {
	dbConfig := query.Driver().Pool().Writers[0]
	queries := map[string]contractsorm.Query{dbConfig.Connection: query.Query()}
	dbConfigs := map[string]database.Config{dbConfig.Connection: dbConfig}
	ormFacade := databaseorm.NewOrm(context.Background(), nil, dbConfig.Connection, dbConfig, query.Query(), databaseorm.NewQueriesCache(queries, dbConfigs), nil, nil, nil, nil)

	app := &mocksfoundation.Application{}
	app.EXPECT().Singleton(binding.Validation, mock.Anything).Return()
	app.EXPECT().MakeOrm().Return(ormFacade)

	(&validation.ServiceProvider{}).Register(app)
}

func (s *ValidationTestSuite) validate(data map[string]any, rules map[string]any) contractsvalidation.Validator {
	validator, err := validation.NewValidation().Make(context.Background(), data, rules)
	s.Require().NoError(err)

	return validator
}

func (s *ValidationTestSuite) insert(query *TestQuery, name string) {
	_, err := query.DB().Table("products").Insert(map[string]any{"name": name})
	s.Require().NoError(err)
}

func (s *ValidationTestSuite) TestExistsBindsNumberAsString() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			s.useOrm(query)
			s.insert(query, "0abc")

			s.True(s.validate(map[string]any{"code": 0}, map[string]any{"code": "exists:products,name"}).Fails())

			s.insert(query, "0")

			s.False(s.validate(map[string]any{"code": 0}, map[string]any{"code": "exists:products,name"}).Fails())
		})
	}
}

func (s *ValidationTestSuite) TestUniqueBindsNumberAsString() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			s.useOrm(query)
			s.insert(query, "0abc")

			s.False(s.validate(map[string]any{"code": 0}, map[string]any{"code": "unique:products,name"}).Fails())

			s.insert(query, "0")

			s.True(s.validate(map[string]any{"code": 0}, map[string]any{"code": "unique:products,name"}).Fails())
		})
	}
}

func (s *ValidationTestSuite) TestExistsBindsBooleanAsString() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			s.useOrm(query)
			s.insert(query, "1abc")

			s.True(s.validate(map[string]any{"code": true}, map[string]any{"code": "exists:products,name"}).Fails())

			s.insert(query, "1")

			s.False(s.validate(map[string]any{"code": true}, map[string]any{"code": "exists:products,name"}).Fails())
		})
	}
}

func (s *ValidationTestSuite) TestExistsChecksEveryArrayElement() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			s.useOrm(query)
			s.insert(query, "SAVE50")
			s.insert(query, "SAVE10")

			s.False(s.validate(map[string]any{"codes": []any{"SAVE50", "SAVE10"}}, map[string]any{"codes": "array|exists:products,name"}).Fails())
			s.True(s.validate(map[string]any{"codes": []any{"SAVE50", "NOPE"}}, map[string]any{"codes": "array|exists:products,name"}).Fails())
			s.True(s.validate(map[string]any{"codes": []any{}}, map[string]any{"codes": "array|exists:products,name"}).Fails())
		})
	}
}

func (s *ValidationTestSuite) TestUniqueChecksEveryArrayElement() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			s.useOrm(query)
			s.insert(query, "SAVE50")

			s.True(s.validate(map[string]any{"codes": []any{"SAVE50", "NEW"}}, map[string]any{"codes": "array|unique:products,name"}).Fails())
			s.False(s.validate(map[string]any{"codes": []any{"NEW1", "NEW2"}}, map[string]any{"codes": "array|unique:products,name"}).Fails())
		})
	}
}

func (s *ValidationTestSuite) TestUniqueExceptSkipsGivenValue() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			s.useOrm(query)
			s.insert(query, "SAVE50")

			s.True(s.validate(map[string]any{"code": "SAVE50"}, map[string]any{"code": "unique:products,name"}).Fails())
			s.False(s.validate(map[string]any{"code": "SAVE50"}, map[string]any{"code": "unique:products,name,name,SAVE50"}).Fails())
		})
	}
}

func (s *ValidationTestSuite) TestDatabaseRulesRejectMapValue() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			s.useOrm(query)

			s.True(s.validate(map[string]any{"code": map[string]any{"k": 1}}, map[string]any{"code": "exists:products,name"}).Fails())
			s.True(s.validate(map[string]any{"code": map[string]any{"k": 1}}, map[string]any{"code": "unique:products,name"}).Fails())
		})
	}
}
