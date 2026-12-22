package sqldb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// JobRepository keeps the jobs in jobs, the macros each runs in job_macros and
// the plans that say when in job_plans.
type JobRepository struct{ base }

// NewJobRepository creates the repository for the given dialect.
func NewJobRepository(db DB, dialect string) *JobRepository {
	return &JobRepository{base{db: db, dialect: dialect}}
}

var _ repository.JobRepository = (*JobRepository)(nil)

const jobColumns = "id, name, description, valid, invalid_for_now, criteria, last_run_at"

// jobCriteria is how the tickets a job took were kept in its criteria column
// before filters had groups, a list of ids for each field and the lock - read
// still, as one group, and written no more. The column keeps its name and holds
// the filter now.
type jobCriteria struct {
	QueueIDs    []uint `json:"queueIds,omitempty"`
	StateIDs    []uint `json:"stateIds,omitempty"`
	PriorityIDs []uint `json:"priorityIds,omitempty"`
	TypeIDs     []uint `json:"typeIds,omitempty"`
	Locked      *bool  `json:"locked,omitempty"`
}

func scanJob(row interface{ Scan(dest ...any) error }) (*model.Job, error) {
	var (
		job      model.Job
		criteria string
		lastRun  dateTime
	)

	if err := row.Scan(&job.ID, &job.Name, &job.Description, &job.Valid, &job.InvalidForNow, &criteria, &lastRun); err != nil {
		return nil, err
	}

	var kept keptFilter
	if err := json.Unmarshal([]byte(criteria), &kept); err != nil {
		return nil, err
	}

	job.Filter = kept.filter()

	job.LastRunAt = ptr(lastRun)

	return &job, nil
}

// encodeFilter is a job's filter as its criteria column keeps it.
func encodeFilter(filter model.TicketFilter) (string, error) {
	encoded, err := json.Marshal(filterDataOf(filter))

	return string(encoded), err
}

func (r *JobRepository) GetAll(ctx context.Context) ([]*model.Job, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+jobColumns+" FROM jobs ORDER BY name")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	jobs := make([]*model.Job, 0)

	for rows.Next() {
		job, scanErr := scanJob(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	for _, job := range jobs {
		if err := r.fill(ctx, job); err != nil {
			return nil, err
		}
	}

	return jobs, nil
}

func (r *JobRepository) GetByID(ctx context.Context, id uint) (*model.Job, error) {
	job, err := scanJob(r.db.QueryRowContext(ctx, r.rebind("SELECT "+jobColumns+" FROM jobs WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("job", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	if err := r.fill(ctx, job); err != nil {
		return nil, err
	}

	return job, nil
}

func (r *JobRepository) Save(ctx context.Context, job *model.Job) (*model.Job, error) {
	criteria, err := encodeFilter(job.Filter)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	var id uint

	err = r.withTx(ctx, func(tx base) error {
		newID, err := tx.insert(ctx, "INSERT INTO jobs (name, description, valid, invalid_for_now, criteria) VALUES (?, ?, ?, ?, ?)",
			job.Name, job.Description, job.Valid, job.InvalidForNow, criteria)
		if err != nil {
			return translateJobErr(err, job.Name)
		}

		id = newID

		return replaceJobParts(ctx, tx, newID, job)
	})
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, id)
}

func (r *JobRepository) Update(ctx context.Context, job *model.Job) (*model.Job, error) {
	criteria, err := encodeFilter(job.Filter)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	err = r.withTx(ctx, func(tx base) error {
		found, err := tx.update(ctx, "jobs",
			"UPDATE jobs SET name = ?, description = ?, valid = ?, invalid_for_now = ?, criteria = ? WHERE id = ?",
			job.ID, job.Name, job.Description, job.Valid, job.InvalidForNow, criteria, job.ID)
		if err != nil {
			return translateJobErr(err, job.Name)
		}

		if !found {
			return apperror.NotFound("job", strconv.FormatUint(uint64(job.ID), 10))
		}

		return replaceJobParts(ctx, tx, job.ID, job)
	})
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, job.ID)
}

func (r *JobRepository) RanAt(ctx context.Context, id uint, at time.Time) error {
	if _, err := r.exec(ctx, "UPDATE jobs SET last_run_at = ? WHERE id = ?", at, id); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

func (r *JobRepository) Delete(ctx context.Context, id uint) error {
	return r.withTx(ctx, func(tx base) error {
		for _, query := range []string{
			"DELETE FROM job_run_lines WHERE run_id IN (SELECT id FROM job_runs WHERE job_id = ?)",
			"DELETE FROM job_runs WHERE job_id = ?",
			"DELETE FROM job_macros WHERE job_id = ?",
			"DELETE FROM job_plans WHERE job_id = ?",
		} {
			if _, err := tx.exec(ctx, query, id); err != nil {
				return apperror.Internal(err)
			}
		}

		affected, err := tx.exec(ctx, "DELETE FROM jobs WHERE id = ?", id)
		if err != nil {
			return apperror.Internal(err)
		}

		if affected == 0 {
			return apperror.NotFound("job", strconv.FormatUint(uint64(id), 10))
		}

		return nil
	})
}

// fill reads the macros a job runs, in order, and its plans.
func (r *JobRepository) fill(ctx context.Context, job *model.Job) error {
	macros, err := r.ids(ctx, "SELECT macro_id FROM job_macros WHERE job_id = ? ORDER BY position", job.ID)
	if err != nil {
		return err
	}

	plans, err := r.ids(ctx, "SELECT plan_id FROM job_plans WHERE job_id = ? ORDER BY plan_id", job.ID)
	if err != nil {
		return err
	}

	job.MacroIDs, job.PlanIDs = macros, plans

	return nil
}

// replaceJobParts writes a job's macros and plans in place of the ones it had.
func replaceJobParts(ctx context.Context, tx base, id uint, job *model.Job) error {
	for _, query := range []string{
		"DELETE FROM job_macros WHERE job_id = ?",
		"DELETE FROM job_plans WHERE job_id = ?",
	} {
		if _, err := tx.exec(ctx, query, id); err != nil {
			return apperror.Internal(err)
		}
	}

	for position, macro := range job.MacroIDs {
		if _, err := tx.exec(ctx, "INSERT INTO job_macros (job_id, macro_id, position) VALUES (?, ?, ?)",
			id, macro, position); err != nil {
			return apperror.Internal(err)
		}
	}

	for _, plan := range job.PlanIDs {
		if _, err := tx.exec(ctx, "INSERT INTO job_plans (job_id, plan_id) VALUES (?, ?)", id, plan); err != nil {
			return apperror.Internal(err)
		}
	}

	return nil
}

func translateJobErr(err error, name string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("a job named %q already exists", name).WithCode("jobNameTaken", name)
	}

	return apperror.Internal(err)
}
