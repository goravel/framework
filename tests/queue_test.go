package tests

import (
	"fmt"
	"testing"

	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/database/schema"
	"github.com/goravel/framework/foundation/json"
	mocksqueue "github.com/goravel/framework/mocks/queue"
	"github.com/goravel/framework/queue"
	"github.com/goravel/framework/queue/models"
	queueutils "github.com/goravel/framework/queue/utils"
	"github.com/goravel/framework/support/carbon"
	"github.com/goravel/sqlite"
	"github.com/stretchr/testify/suite"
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

func (s *QueueTestSuite) TearDownSuite() {
	if s.queries[sqlite.Name] != nil {
		docker, err := s.queries[sqlite.Name].Driver().Docker()
		s.NoError(err)
		s.NoError(docker.Shutdown())
	}
}

func (s *QueueTestSuite) TestPop_ExpiredReservation() {
	const (
		connection = "database"
		queueName  = "default"
		retryAfter = 60
	)

	for driver, testQuery := range s.queries {
		s.Run(driver, func() {
			s.createJobsTable(testQuery)

			config := mocksqueue.NewConfig(s.T())
			config.EXPECT().GetString(fmt.Sprintf("queue.connections.%s.connection", connection)).
				Return(testQuery.Driver().Pool().Writers[0].Connection).Once()
			config.EXPECT().GetString(fmt.Sprintf("queue.connections.%s.table", connection), "jobs").
				Return("jobs").Once()
			config.EXPECT().GetInt(fmt.Sprintf("queue.connections.%s.retry_after", connection), 60).
				Return(retryAfter).Once()

			jsonHandler := json.New()
			jobStorer := queue.NewJobStorer()
			jobStorer.Register([]contractsqueue.Job{&queueTestJob{}})

			database, err := queue.NewDatabase(config, testQuery.DB(), jobStorer, jsonHandler, connection)
			s.Require().NoError(err)

			payload, err := queueutils.TaskToJson(contractsqueue.Task{
				UUID:     "test",
				ChainJob: contractsqueue.ChainJob{Job: &queueTestJob{}},
			}, jsonHandler)
			s.Require().NoError(err)

			now := carbon.Now()
			_, err = testQuery.DB().Table("jobs").Insert(&models.Job{
				Queue:       queueName,
				Payload:     payload,
				AvailableAt: carbon.NewDateTime(now),
				CreatedAt:   carbon.NewDateTime(now),
				ReservedAt:  carbon.NewDateTime(now.SubSeconds(retryAfter + 60)),
			})
			s.Require().NoError(err)

			reservedJob, err := database.Pop(queueName)

			s.Require().NoError(err)
			s.Require().NotNil(reservedJob)
			s.Equal(1, reservedJob.Attempts())
			s.Equal((&queueTestJob{}).Signature(), reservedJob.Task().Job.Signature())
		})
	}
}

func (s *QueueTestSuite) createJobsTable(testQuery *TestQuery) {
	blueprint := schema.NewBlueprint(nil, "", "jobs")
	blueprint.Create()
	blueprint.ID()
	blueprint.String("queue")
	blueprint.LongText("payload")
	blueprint.UnsignedTinyInteger("attempts").Default(0)
	blueprint.DateTimeTz("reserved_at", 3).Nullable()
	blueprint.DateTimeTz("available_at", 3)
	blueprint.DateTimeTz("created_at", 3).UseCurrent()
	blueprint.Index("queue")

	sqls, err := blueprint.ToSql(testQuery.Driver().Grammar())
	s.Require().NoError(err)

	for _, sql := range sqls {
		_, err := testQuery.Query().Exec(sql)
		s.Require().NoError(err)
	}
}

type queueTestJob struct{}

func (r *queueTestJob) Signature() string {
	return "queue_test_job"
}

func (r *queueTestJob) Handle(args ...any) error {
	return nil
}
