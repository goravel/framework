package queue

import (
	"fmt"

	contractsdb "github.com/goravel/framework/contracts/database/db"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/errors"
	"github.com/goravel/framework/queue/models"
	"github.com/goravel/framework/queue/utils"
	"github.com/goravel/framework/support/carbon"
)

var (
	_ contractsqueue.Driver = &Database{}
)

type Database struct {
	db        contractsdb.DB
	jobStorer contractsqueue.JobStorer
	json      contractsfoundation.Json

	jobsTable  string
	retryAfter int
}

func NewDatabase(
	config contractsqueue.Config,
	db contractsdb.DB,
	jobStorer contractsqueue.JobStorer,
	json contractsfoundation.Json,
	connection string) (*Database, error) {
	dbConnection := config.GetString(fmt.Sprintf("queue.connections.%s.connection", connection))
	if dbConnection == "" {
		return nil, errors.QueueInvalidDatabaseConnection.Args(connection)
	}

	return &Database{
		db:        db.Connection(dbConnection),
		jobStorer: jobStorer,
		json:      json,

		jobsTable:  config.GetString(fmt.Sprintf("queue.connections.%s.table", connection), "jobs"),
		retryAfter: config.GetInt(fmt.Sprintf("queue.connections.%s.retry_after", connection), 60),
	}, nil
}

func (r *Database) Driver() string {
	return contractsqueue.DriverDatabase
}

// Pop reserves the next available job of the queue by claiming it with a
// conditional primary-key update. A lost claim retries with a fresh select.
func (r *Database) Pop(queue string) (contractsqueue.ReservedJob, error) {
	for {
		var job models.Job
		claimed := false

		if err := r.db.Transaction(func(tx contractsdb.Tx) error {
			if err := tx.Table(r.jobsTable).Where("queue", queue).Where(func(q contractsdb.Query) contractsdb.Query {
				return q.Where(func(q1 contractsdb.Query) contractsdb.Query {
					return r.isAvailable(q1)
				}).OrWhere(func(q1 contractsdb.Query) contractsdb.Query {
					return r.isReservedButExpired(q1)
				})
			}).OrderBy("id").First(&job); err != nil {
				return err
			}

			if job.ID == 0 {
				return errors.QueueDriverNoJobFound.Args(queue)
			}

			attempts := job.Attempts
			job.Increment()
			reservedAt := job.Touch()

			result, err := tx.Table(r.jobsTable).Where("id", job.ID).Where("attempts", attempts).Update(map[string]any{
				"attempts":    job.Attempts,
				"reserved_at": reservedAt,
			})
			if err != nil {
				return errors.QueueFailedToReserveJob.Args(job, err)
			}

			claimed = result.RowsAffected > 0

			return nil
		}); err != nil {
			return nil, err
		}

		if claimed {
			return NewDatabaseReservedJob(&job, r.db, r.jobStorer, r.json, r.jobsTable)
		}
	}
}

func (r *Database) Push(task contractsqueue.Task, queue string) error {
	now := carbon.Now()
	availableAt := carbon.NewDateTime(now)

	if !task.Delay.IsZero() {
		availableAt = carbon.NewDateTime(carbon.FromStdTime(task.Delay))
	}

	payload, err := utils.TaskToJson(task, r.json)
	if err != nil {
		return err
	}

	job := models.Job{
		Queue:       queue,
		Payload:     payload,
		AvailableAt: availableAt,
		CreatedAt:   carbon.NewDateTime(now.Copy()),
	}

	result, err := r.db.Table(r.jobsTable).Insert(&job)
	if err != nil {
		return errors.QueueFailedToInsertJobToDatabase.Args(job, err)
	}
	if result.RowsAffected == 0 {
		return errors.QueueFailedToInsertJobToDatabase.Args(job, nil)
	}

	return nil
}

func (r *Database) isAvailable(query contractsdb.Query) contractsdb.Query {
	return query.WhereNull("reserved_at").Where("available_at <= ?", carbon.Now())
}

// isReservedButExpired matches jobs whose reservation has expired, i.e. the
// worker that reserved them crashed without releasing or deleting them.
// retry_after must exceed the maximum job runtime to avoid double-processing
// long-running jobs (same contract as Laravel).
func (r *Database) isReservedButExpired(query contractsdb.Query) contractsdb.Query {
	return query.Where("reserved_at", "<=", carbon.Now().SubSeconds(r.retryAfter))
}
