package tests

import (
	"testing"

	"github.com/goravel/sqlite"
	"github.com/stretchr/testify/suite"

	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/foundation/json"
	mocksdb "github.com/goravel/framework/mocks/database/db"
	mocksqueue "github.com/goravel/framework/mocks/queue"
	"github.com/goravel/framework/queue"
	"github.com/goravel/framework/support/carbon"
)

type QueueTestSuite struct {
	suite.Suite
	queries map[string]*TestQuery
}

func TestQueueTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, &QueueTestSuite{})
}

func (s *QueueTestSuite) SetupSuite() {
	s.queries = NewTestQueryBuilder().All("", false)
}

func (s *QueueTestSuite) SetupTest() {
	for _, query := range s.queries {
		query.CreateTable(TestTableJobs)
	}
}

func (s *QueueTestSuite) TearDownSuite() {
	if s.queries[sqlite.Name] != nil {
		docker, err := s.queries[sqlite.Name].Driver().Docker()
		s.NoError(err)
		s.NoError(docker.Shutdown())
	}
}

func (s *QueueTestSuite) TestDatabasePopTakesAnExpiredReservation() {
	for driver, query := range s.queries {
		s.Run(driver, func() {
			mockConfig := mocksqueue.NewConfig(s.T())
			mockConfig.EXPECT().GetString("queue.connections.database.connection").Return(driver).Once()
			mockConfig.EXPECT().GetString("queue.connections.database.table", "jobs").Return("jobs").Once()
			mockConfig.EXPECT().GetInt("queue.connections.database.retry_after", 60).Return(60).Once()
			mockDB := mocksdb.NewDB(s.T())
			mockDB.EXPECT().Connection(driver).Return(query.DB()).Once()

			jobStorer := queue.NewJobStorer()
			jobStorer.Register([]contractsqueue.Job{&QueueTestJob{}})
			database, err := queue.NewDatabase(mockConfig, mockDB, jobStorer, json.New(), "database")
			s.Require().NoError(err)

			s.Require().NoError(database.Push(contractsqueue.Task{UUID: "expired", ChainJob: contractsqueue.ChainJob{Job: &QueueTestJob{}}}, "default"))
			_, err = database.Pop("default")
			s.Require().NoError(err)

			_, err = query.DB().Table("jobs").Where("queue", "default").Update("reserved_at", carbon.NewDateTime(carbon.Now().SubHour()))
			s.Require().NoError(err)

			job, err := database.Pop("default")
			s.Require().NoError(err)
			s.Equal("expired", job.Task().UUID)
			s.Equal(2, job.Attempts())
		})
	}
}

type QueueTestJob struct{}

func (r *QueueTestJob) Signature() string {
	return "queue_test_job"
}

func (r *QueueTestJob) Handle(args ...any) error {
	return nil
}
