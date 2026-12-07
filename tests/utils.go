package tests

import (
	"context"

	contractsconfig "github.com/goravel/framework/contracts/config"
	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	contractslog "github.com/goravel/framework/contracts/log"
	databaseorm "github.com/goravel/framework/database/orm"
	"github.com/goravel/framework/database/schema"
	"github.com/goravel/framework/testing/utils"
)

const (
	testDatabase = "goravel"
	testUsername = "goravel"
	testPassword = "Framework!123"
	testSchema   = "goravel"
)

// newOrm builds an ORM over every connection in connectionToTestQuery, with testQuery as the
// current one.
func newOrm(config contractsconfig.Config, log contractslog.Log, testQuery *TestQuery, connectionToTestQuery map[string]*TestQuery) *databaseorm.Orm {
	queries := make(map[string]contractsorm.Query, len(connectionToTestQuery))
	dbConfigs := make(map[string]contractsdatabase.Config, len(connectionToTestQuery))
	for connection, query := range connectionToTestQuery {
		queries[connection] = query.Query()
		dbConfigs[connection] = query.Driver().Pool().Writers[0]
	}

	dbConfig := testQuery.Driver().Pool().Writers[0]

	return databaseorm.NewOrm(context.Background(), config, dbConfig.Connection, dbConfig, testQuery.Query(), databaseorm.NewQueriesCache(queries, dbConfigs), log, nil, nil, nil)
}

func newSchema(testQuery *TestQuery, connectionToTestQuery map[string]*TestQuery) *schema.Schema {
	log := utils.NewTestLog()
	orm := newOrm(testQuery.Config(), log, testQuery, connectionToTestQuery)

	schema, err := schema.NewSchema(testQuery.Config(), log, orm, testQuery.Driver(), nil)
	if err != nil {
		log.Panic(err.Error())
	}

	return schema
}
