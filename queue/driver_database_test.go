package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	contractsdb "github.com/goravel/framework/contracts/database/db"
	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/errors"
	mocksdb "github.com/goravel/framework/mocks/database/db"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	mocksqueue "github.com/goravel/framework/mocks/queue"
	"github.com/goravel/framework/queue/models"
	"github.com/goravel/framework/queue/utils"
	"github.com/goravel/framework/support/carbon"
)

type DatabaseTestSuite struct {
	suite.Suite
	mockDB        *mocksdb.DB
	mockJobStorer *mocksqueue.JobStorer
	mockJson      *mocksfoundation.Json
	jobsTable     string
	retryAfter    int
	connection    string
	database      *Database
}

func TestDatabaseTestSuite(t *testing.T) {
	suite.Run(t, new(DatabaseTestSuite))
}

func (s *DatabaseTestSuite) SetupTest() {
	s.mockDB = mocksdb.NewDB(s.T())
	s.mockJobStorer = mocksqueue.NewJobStorer(s.T())
	s.mockJson = mocksfoundation.NewJson(s.T())
	s.jobsTable = "jobs"
	s.retryAfter = 60
	s.connection = "default"
	s.database = &Database{
		db:         s.mockDB,
		jobStorer:  s.mockJobStorer,
		json:       s.mockJson,
		jobsTable:  s.jobsTable,
		retryAfter: s.retryAfter,
	}
}

func (s *DatabaseTestSuite) TestNewDatabase() {
	var mockConfig *mocksqueue.Config

	tests := []struct {
		name          string
		setup         func()
		expectedError error
	}{
		{
			name: "successful creation",
			setup: func() {
				mockConfig.EXPECT().GetString("queue.connections.default.connection").Return("mysql").Once()
				mockConfig.EXPECT().GetString("queue.connections.default.table", "jobs").Return("jobs").Once()
				mockConfig.EXPECT().GetInt("queue.connections.default.retry_after", 60).Return(60).Once()
				s.mockDB.EXPECT().Connection("mysql").Return(s.mockDB).Once()
			},
			expectedError: nil,
		},
		{
			name: "invalid database connection",
			setup: func() {
				mockConfig.EXPECT().GetString("queue.connections.default.connection").Return("").Once()
			},
			expectedError: errors.QueueInvalidDatabaseConnection.Args("default"),
		},
	}

	for _, test := range tests {
		s.Run(test.name, func() {
			mockConfig = mocksqueue.NewConfig(s.T())

			test.setup()

			database, err := NewDatabase(mockConfig, s.mockDB, s.mockJobStorer, s.mockJson, s.connection)

			if test.expectedError != nil {
				s.Equal(test.expectedError, err)
				s.Nil(database)
			} else {
				s.NoError(err)
				s.NotNil(database)
				s.Equal(s.mockDB, database.db)
				s.Equal(s.mockJobStorer, database.jobStorer)
				s.Equal(s.mockJson, database.json)
				s.Equal(s.jobsTable, database.jobsTable)
				s.Equal(s.retryAfter, database.retryAfter)
			}
		})
	}
}

func (s *DatabaseTestSuite) TestDriver() {
	s.Equal(contractsqueue.DriverDatabase, s.database.Driver())
}

func (s *DatabaseTestSuite) TestPop() {
	queue := "default"
	payload := "{\"signature\":\"test_job_one\",\"args\":null,\"delay\":null,\"uuid\":\"test\",\"chain\":[]}"
	testJobOne := &TestJobOne{}

	carbon.SetTestNow(carbon.Now())
	defer carbon.ClearTestNow()

	reservedAt := carbon.NewDateTime(carbon.Now())

	expectTask := func() {
		var task utils.Task
		s.mockJson.EXPECT().UnmarshalString(payload, &task).
			Run(func(_ string, taskPtr any) {
				*taskPtr.(*utils.Task) = utils.Task{
					UUID: "test",
					Job: utils.Job{
						Signature: testJobOne.Signature(),
					},
				}
			}).Return(nil).Once()
		s.mockJobStorer.EXPECT().Get(testJobOne.Signature()).Return(testJobOne, nil).Once()
	}

	expectTransaction := func(mockTx *mocksdb.Tx) {
		s.mockDB.EXPECT().Transaction(mock.Anything).RunAndReturn(func(txFunc func(contractsdb.Tx) error) error {
			return txFunc(mockTx)
		}).Once()
	}

	expectTransactionRetries := func(mockTx1, mockTx2 *mocksdb.Tx) {
		calls := 0
		s.mockDB.EXPECT().Transaction(mock.Anything).RunAndReturn(func(txFunc func(contractsdb.Tx) error) error {
			calls++
			if calls == 1 {
				return txFunc(mockTx1)
			}
			return txFunc(mockTx2)
		}).Twice()
	}

	expectSelect := func(mockQuery *mocksdb.Query, job *models.Job, selected models.Job) {
		mockQuery.EXPECT().Where("queue", queue).Return(mockQuery).Once()
		mockQuery.EXPECT().Where(mock.Anything).Return(mockQuery).Once()
		mockQuery.EXPECT().OrderBy("id").Return(mockQuery).Once()
		mockQuery.EXPECT().First(job).Run(func(dest any) {
			*dest.(*models.Job) = selected
		}).Return(nil).Once()
	}

	wantReservedJob := func(job *models.Job) *DatabaseReservedJob {
		return &DatabaseReservedJob{
			db:        s.mockDB,
			job:       job,
			jobsTable: s.jobsTable,
			task: contractsqueue.Task{
				UUID: "test",
				ChainJob: contractsqueue.ChainJob{
					Job: testJobOne,
				},
			},
		}
	}

	tests := []struct {
		name            string
		setup           func()
		wantReservedJob contractsqueue.ReservedJob
		wantError       error
	}{
		{
			name: "happy path",
			setup: func() {
				mockTx := mocksdb.NewTx(s.T())
				mockQuery := mocksdb.NewQuery(s.T())

				expectTransaction(mockTx)

				mockTx.EXPECT().Table(s.jobsTable).Return(mockQuery).Twice()

				var job models.Job
				expectSelect(mockQuery, &job, models.Job{
					ID:      1,
					Queue:   queue,
					Payload: payload,
				})

				mockQuery.EXPECT().Where("id", uint(1)).Return(mockQuery).Once()
				mockQuery.EXPECT().Where("attempts", 0).Return(mockQuery).Once()
				mockQuery.EXPECT().Update(map[string]any{
					"attempts":    1,
					"reserved_at": reservedAt,
				}).Return(&contractsdb.Result{RowsAffected: 1}, nil).Once()

				expectTask()
			},
			wantReservedJob: wantReservedJob(&models.Job{
				ID:         1,
				Queue:      queue,
				Payload:    payload,
				Attempts:   1,
				ReservedAt: reservedAt,
			}),
			wantError: nil,
		},
		{
			name: "claim contention retries and claims another job",
			setup: func() {
				mockTx1 := mocksdb.NewTx(s.T())
				mockQuery1 := mocksdb.NewQuery(s.T())
				mockTx2 := mocksdb.NewTx(s.T())
				mockQuery2 := mocksdb.NewQuery(s.T())

				expectTransactionRetries(mockTx1, mockTx2)

				mockTx1.EXPECT().Table(s.jobsTable).Return(mockQuery1).Twice()
				var job1 models.Job
				expectSelect(mockQuery1, &job1, models.Job{
					ID:      1,
					Queue:   queue,
					Payload: payload,
				})
				mockQuery1.EXPECT().Where("id", uint(1)).Return(mockQuery1).Once()
				mockQuery1.EXPECT().Where("attempts", 0).Return(mockQuery1).Once()
				mockQuery1.EXPECT().Update(map[string]any{
					"attempts":    1,
					"reserved_at": reservedAt,
				}).Return(&contractsdb.Result{RowsAffected: 0}, nil).Once()

				mockTx2.EXPECT().Table(s.jobsTable).Return(mockQuery2).Twice()
				var job2 models.Job
				expectSelect(mockQuery2, &job2, models.Job{
					ID:       2,
					Queue:    queue,
					Payload:  payload,
					Attempts: 1,
				})
				mockQuery2.EXPECT().Where("id", uint(2)).Return(mockQuery2).Once()
				mockQuery2.EXPECT().Where("attempts", 1).Return(mockQuery2).Once()
				mockQuery2.EXPECT().Update(map[string]any{
					"attempts":    2,
					"reserved_at": reservedAt,
				}).Return(&contractsdb.Result{RowsAffected: 1}, nil).Once()

				expectTask()
			},
			wantReservedJob: wantReservedJob(&models.Job{
				ID:         2,
				Queue:      queue,
				Payload:    payload,
				Attempts:   2,
				ReservedAt: reservedAt,
			}),
			wantError: nil,
		},
		{
			name: "no job found",
			setup: func() {
				mockTx := mocksdb.NewTx(s.T())
				mockQuery := mocksdb.NewQuery(s.T())

				expectTransaction(mockTx)

				mockTx.EXPECT().Table(s.jobsTable).Return(mockQuery).Once()

				var job models.Job
				expectSelect(mockQuery, &job, models.Job{})
			},
			wantError: errors.QueueDriverNoJobFound.Args(queue),
		},
		{
			name: "lost race followed by empty select does not claim stale row",
			setup: func() {
				mockTx1 := mocksdb.NewTx(s.T())
				mockQuery1 := mocksdb.NewQuery(s.T())
				mockTx2 := mocksdb.NewTx(s.T())
				mockQuery2 := mocksdb.NewQuery(s.T())

				expectTransactionRetries(mockTx1, mockTx2)

				mockTx1.EXPECT().Table(s.jobsTable).Return(mockQuery1).Twice()
				var job1 models.Job
				expectSelect(mockQuery1, &job1, models.Job{
					ID:      1,
					Queue:   queue,
					Payload: payload,
				})
				mockQuery1.EXPECT().Where("id", uint(1)).Return(mockQuery1).Once()
				mockQuery1.EXPECT().Where("attempts", 0).Return(mockQuery1).Once()
				mockQuery1.EXPECT().Update(map[string]any{
					"attempts":    1,
					"reserved_at": reservedAt,
				}).Return(&contractsdb.Result{RowsAffected: 0}, nil).Once()

				mockTx2.EXPECT().Table(s.jobsTable).Return(mockQuery2).Once()
				var job2 models.Job
				expectSelect(mockQuery2, &job2, models.Job{})
			},
			wantError: errors.QueueDriverNoJobFound.Args(queue),
		},
		{
			name: "select returns database error",
			setup: func() {
				mockTx := mocksdb.NewTx(s.T())
				mockQuery := mocksdb.NewQuery(s.T())

				expectTransaction(mockTx)

				mockTx.EXPECT().Table(s.jobsTable).Return(mockQuery).Once()
				mockQuery.EXPECT().Where("queue", queue).Return(mockQuery).Once()
				mockQuery.EXPECT().Where(mock.Anything).Return(mockQuery).Once()
				mockQuery.EXPECT().OrderBy("id").Return(mockQuery).Once()

				var job models.Job
				mockQuery.EXPECT().First(&job).Return(assert.AnError).Once()
			},
			wantError: assert.AnError,
		},
		{
			name: "claim update returns error",
			setup: func() {
				mockTx := mocksdb.NewTx(s.T())
				mockQuery := mocksdb.NewQuery(s.T())

				expectTransaction(mockTx)

				mockTx.EXPECT().Table(s.jobsTable).Return(mockQuery).Twice()

				var job models.Job
				expectSelect(mockQuery, &job, models.Job{
					ID:      1,
					Queue:   queue,
					Payload: payload,
				})

				mockQuery.EXPECT().Where("id", uint(1)).Return(mockQuery).Once()
				mockQuery.EXPECT().Where("attempts", 0).Return(mockQuery).Once()
				mockQuery.EXPECT().Update(map[string]any{
					"attempts":    1,
					"reserved_at": reservedAt,
				}).Return(nil, assert.AnError).Once()
			},
			wantError: errors.QueueFailedToReserveJob.Args(models.Job{
				ID:         1,
				Queue:      queue,
				Payload:    payload,
				Attempts:   1,
				ReservedAt: reservedAt,
			}, assert.AnError),
		},
	}

	for _, test := range tests {
		s.Run(test.name, func() {
			test.setup()

			job, err := s.database.Pop(queue)

			s.Equal(test.wantReservedJob, job)
			s.Equal(test.wantError, err)
		})
	}
}

func (s *DatabaseTestSuite) TestPush() {
	testJobOne := &TestJobOne{}
	payload := "{\"signature\":\"test_job_one\",\"args\":null,\"delay\":null,\"uuid\":\"test\",\"chain\":[]}"
	queue := "default"
	task := contractsqueue.Task{
		UUID: "test",
		ChainJob: contractsqueue.ChainJob{
			Job: &TestJobOne{},
		},
	}
	internalTask := utils.Task{
		UUID: "test",
		Job: utils.Job{
			Signature: testJobOne.Signature(),
		},
	}
	carbon.SetTestNow(carbon.Now())
	defer carbon.ClearTestNow()

	tests := []struct {
		name          string
		setup         func()
		expectedError error
	}{
		{
			name: "successful push",
			setup: func() {
				s.mockJson.EXPECT().MarshalString(internalTask).Return(payload, nil).Once()
				mockQuery := mocksdb.NewQuery(s.T())
				s.mockDB.EXPECT().Table(s.jobsTable).Return(mockQuery).Once()
				mockQuery.EXPECT().Insert(&models.Job{
					Queue:       queue,
					Payload:     payload,
					AvailableAt: carbon.NewDateTime(carbon.Now()),
					CreatedAt:   carbon.NewDateTime(carbon.Now()),
				}).Return(&contractsdb.Result{RowsAffected: 1}, nil).Once()
			},
			expectedError: nil,
		},
		{
			name: "failed to marshal task",
			setup: func() {
				s.mockJson.EXPECT().MarshalString(internalTask).Return("", assert.AnError).Once()
			},
			expectedError: assert.AnError,
		},
		{
			name: "failed to insert job",
			setup: func() {
				s.mockJson.EXPECT().MarshalString(internalTask).Return(payload, nil).Once()
				mockQuery := mocksdb.NewQuery(s.T())
				s.mockDB.EXPECT().Table(s.jobsTable).Return(mockQuery).Once()
				mockQuery.EXPECT().Insert(&models.Job{
					Queue:       queue,
					Payload:     payload,
					AvailableAt: carbon.NewDateTime(carbon.Now()),
					CreatedAt:   carbon.NewDateTime(carbon.Now()),
				}).Return(nil, assert.AnError).Once()
			},
			expectedError: errors.QueueFailedToInsertJobToDatabase.Args(models.Job{
				Queue:       queue,
				Payload:     payload,
				AvailableAt: carbon.NewDateTime(carbon.Now()),
				CreatedAt:   carbon.NewDateTime(carbon.Now()),
			}, assert.AnError),
		},
	}

	for _, test := range tests {
		s.Run(test.name, func() {
			test.setup()

			database := &Database{
				db:        s.mockDB,
				jobStorer: s.mockJobStorer,
				json:      s.mockJson,
				jobsTable: s.jobsTable,
			}

			err := database.Push(task, queue)

			s.Equal(test.expectedError, err)
		})
	}
}

func (s *DatabaseTestSuite) TestIsAvailable() {
	now := carbon.Now()
	carbon.SetTestNow(now)

	mockQuery := mocksdb.NewQuery(s.T())
	mockQuery.EXPECT().WhereNull("reserved_at").Return(mockQuery).Once()
	mockQuery.EXPECT().Where("available_at <= ?", now).Return(mockQuery).Once()

	database := &Database{}
	result := database.isAvailable(mockQuery)

	s.Equal(mockQuery, result)
}

func (s *DatabaseTestSuite) TestIsReservedButExpired() {
	now := carbon.Now()
	carbon.SetTestNow(now)
	defer carbon.ClearTestNow()

	s.database.retryAfter = 60
	mockQuery := mocksdb.NewQuery(s.T())
	mockQuery.EXPECT().Where("reserved_at", "<=", carbon.Now().SubSeconds(60)).Return(mockQuery).Once()

	result := s.database.isReservedButExpired(mockQuery)

	s.Equal(mockQuery, result)
}
