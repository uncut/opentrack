package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"tracker/backend/internal/model"
)

func (s *Store) EnqueueJob(ctx context.Context, scope string, trackerID *int64) (model.Job, error) {
	var existing model.Job
	err := s.pool.QueryRow(ctx, `
		SELECT id, scope, tracker_id, status, error, requested_at, started_at, finished_at
		FROM refresh_jobs
		WHERE scope=$1 AND (($2::bigint IS NULL AND tracker_id IS NULL) OR tracker_id=$2)
		  AND status IN ('queued','running')
		ORDER BY id DESC LIMIT 1`, scope, trackerID).Scan(&existing.ID, &existing.Scope, &existing.TrackerID, &existing.Status, &existing.Error, &existing.RequestedAt, &existing.StartedAt, &existing.FinishedAt)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return model.Job{}, err
	}
	var job model.Job
	err = s.pool.QueryRow(ctx, `
		INSERT INTO refresh_jobs(scope, tracker_id, status) VALUES($1,$2,'queued')
		RETURNING id, scope, tracker_id, status, error, requested_at, started_at, finished_at`,
		scope, trackerID).Scan(&job.ID, &job.Scope, &job.TrackerID, &job.Status, &job.Error, &job.RequestedAt, &job.StartedAt, &job.FinishedAt)
	return job, err
}

func (s *Store) NextQueuedJob(ctx context.Context) (model.Job, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return model.Job{}, err
	}
	defer tx.Rollback(ctx)
	var job model.Job
	err = tx.QueryRow(ctx, `
		SELECT id, scope, tracker_id, status, error, requested_at, started_at, finished_at
		FROM refresh_jobs WHERE status='queued' ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1`,
	).Scan(&job.ID, &job.Scope, &job.TrackerID, &job.Status, &job.Error, &job.RequestedAt, &job.StartedAt, &job.FinishedAt)
	if err != nil {
		return model.Job{}, err
	}
	if _, err := tx.Exec(ctx, "UPDATE refresh_jobs SET status='running', started_at=now() WHERE id=$1", job.ID); err != nil {
		return model.Job{}, err
	}
	job.Status = "running"
	return job, tx.Commit(ctx)
}

func (s *Store) FinishJob(ctx context.Context, id int64, status, message string) error {
	_, err := s.pool.Exec(ctx, "UPDATE refresh_jobs SET status=$2, error=$3, finished_at=now() WHERE id=$1", id, status, message)
	return err
}

func (s *Store) ListJobs(ctx context.Context, limit, offset int) (model.Page[model.Job], error) {
	total, err := s.count(ctx, "refresh_jobs", "")
	if err != nil {
		return model.Page[model.Job]{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, scope, tracker_id, status, error, requested_at, started_at, finished_at
		FROM refresh_jobs ORDER BY id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return model.Page[model.Job]{}, err
	}
	defer rows.Close()
	items := []model.Job{}
	for rows.Next() {
		var job model.Job
		if err := rows.Scan(&job.ID, &job.Scope, &job.TrackerID, &job.Status, &job.Error, &job.RequestedAt, &job.StartedAt, &job.FinishedAt); err != nil {
			return model.Page[model.Job]{}, err
		}
		items = append(items, job)
	}
	return model.Page[model.Job]{Items: items, Limit: limit, Offset: offset, Total: total}, rows.Err()
}

func (s *Store) GetJob(ctx context.Context, id int64) (model.Job, error) {
	var job model.Job
	err := s.pool.QueryRow(ctx, `
		SELECT id, scope, tracker_id, status, error, requested_at, started_at, finished_at
		FROM refresh_jobs WHERE id=$1`, id).Scan(&job.ID, &job.Scope, &job.TrackerID, &job.Status, &job.Error, &job.RequestedAt, &job.StartedAt, &job.FinishedAt)
	return job, err
}

func (s *Store) AddParseError(ctx context.Context, err model.ParseError) error {
	_, execErr := s.pool.Exec(ctx, `
		INSERT INTO parse_errors(tracker_id, tracker_name, source, error_type, error)
		VALUES($1,$2,$3,$4,$5)`, err.TrackerID, err.TrackerName, err.Source, err.ErrorType, err.Error)
	return execErr
}

// ClearParseErrorsForTracker drops a tracker's recorded errors once a parse
// succeeds, so the error list only shows things that still need fixing.
func (s *Store) ClearParseErrorsForTracker(ctx context.Context, trackerID int64) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM parse_errors WHERE tracker_id=$1", trackerID)
	return err
}

// ClearHubParseErrors drops hub-level skip records before a global refresh
// re-evaluates every hub row.
func (s *Store) ClearHubParseErrors(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM parse_errors WHERE source='hub'")
	return err
}

func (s *Store) ListParseErrors(ctx context.Context, limit, offset int) (model.Page[model.ParseError], error) {
	total, err := s.count(ctx, "parse_errors", "")
	if err != nil {
		return model.Page[model.ParseError]{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, tracker_id, tracker_name, source, error_type, error, created_at
		FROM parse_errors ORDER BY id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return model.Page[model.ParseError]{}, err
	}
	defer rows.Close()
	items := []model.ParseError{}
	for rows.Next() {
		var item model.ParseError
		if err := rows.Scan(&item.ID, &item.TrackerID, &item.TrackerName, &item.Source, &item.ErrorType, &item.Error, &item.CreatedAt); err != nil {
			return model.Page[model.ParseError]{}, err
		}
		items = append(items, item)
	}
	return model.Page[model.ParseError]{Items: items, Limit: limit, Offset: offset, Total: total}, rows.Err()
}
