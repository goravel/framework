package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	contractsdb "github.com/goravel/framework/contracts/database/db"
	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/errors"
	mocksdb "github.com/goravel/framework/mocks/database/db"
	mocksqueue "github.com/goravel/framework/mocks/queue"
)

type ApplicationTestSuite struct {
	suite.Suite
	mockConfig *mocksqueue.Config
}

func TestApplicationTestSuite(t *testing.T) {
	suite.Run(t, new(ApplicationTestSuite))
}

func (s *ApplicationTestSuite) SetupTest() {
	s.mockConfig = mocksqueue.NewConfig(s.T())
}

func (s *ApplicationTestSuite) TestWorkerUsesConfiguredQueueListForDefaultConnection() {
	s.mockConfig.EXPECT().DefaultConnection().Return("sync").Once()
	s.mockConfig.EXPECT().DefaultConcurrent().Return(2).Once()
	s.mockConfig.EXPECT().GetString("queue.connections.sync.queue", "default").Return("high,default").Once()
	s.mockConfig.EXPECT().Driver("sync").Return(contractsqueue.DriverSync).Once()
	s.mockConfig.EXPECT().Timeout("sync").Return(defaultReceiveTimeout).Once()
	s.mockConfig.EXPECT().Debug().Return(false).Once()

	worker := NewApplication(s.mockConfig, nil, nil, nil, nil, nil).Worker().(*Worker)

	s.Equal("high,default", worker.queue)
	s.Equal(2, worker.concurrent)
}

func (s *ApplicationTestSuite) TestWorkerUsesConfiguredQueueListForSelectedConnection() {
	s.mockConfig.EXPECT().DefaultConnection().Return("sync").Once()
	s.mockConfig.EXPECT().DefaultConcurrent().Return(1).Once()
	s.mockConfig.EXPECT().GetString("queue.connections.redis.queue", "default").Return("high,default").Once()
	s.mockConfig.EXPECT().GetInt("queue.connections.redis.concurrent", 1).Return(3).Once()
	s.mockConfig.EXPECT().Driver("redis").Return(contractsqueue.DriverSync).Once()
	s.mockConfig.EXPECT().Timeout("redis").Return(defaultReceiveTimeout).Once()
	s.mockConfig.EXPECT().Debug().Return(false).Once()

	worker := NewApplication(s.mockConfig, nil, nil, nil, nil, nil).Worker(contractsqueue.Args{
		Connection: "redis",
	}).(*Worker)

	s.Equal("high,default", worker.queue)
	s.Equal(3, worker.concurrent)
}

func TestApplication_CurrentDB(t *testing.T) {
	failerDB := mocksdb.NewDB(t)

	tests := []struct {
		name        string
		resolved    contractsdb.DB
		expect      func(config *mocksqueue.Config)
		call        func(app *Application) error
		expectError error
	}{
		{
			name: "Connection",
			expect: func(config *mocksqueue.Config) {
				config.EXPECT().Driver("database").Return(contractsqueue.DriverDatabase).Once()
			},
			call: func(app *Application) error {
				_, err := app.Connection("database")

				return err
			},
			expectError: errors.QueueInvalidDatabaseConnection.Args("database"),
		},
		{
			name:     "Failer",
			resolved: failerDB,
			expect: func(config *mocksqueue.Config) {
				config.EXPECT().GetString("queue.failed.database").Return("mysql").Once()
				config.EXPECT().GetString("queue.failed.table").Return("failed_jobs").Once()
				failerDB.EXPECT().Connection("mysql").Return(failerDB).Once()
				failerDB.EXPECT().Table("failed_jobs").Return(mocksdb.NewQuery(t)).Once()
			},
			call: func(app *Application) error {
				app.Failer()

				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := mocksqueue.NewConfig(t)
			tt.expect(config)

			// The build-time query builder has no expectations, so any use of it fails the test.
			app := NewApplication(config, nil, mocksdb.NewDB(t), nil, nil, nil, WithDBResolver(func() contractsdb.DB {
				return tt.resolved
			}))

			assert.Equal(t, tt.expectError, tt.call(app))
		})
	}
}
