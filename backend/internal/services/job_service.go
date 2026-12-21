package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/AR10129/GoMorph/backend/internal/database"
	"github.com/AR10129/GoMorph/backend/internal/models"
	"github.com/AR10129/GoMorph/backend/internal/storage"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// maxAttempts stops a file that crashes the server from being retried forever.
const maxAttempts = 2

const queueName = "conversion_queue"

// A server renews the lease on its running job every HeartbeatInterval. Once the
// lease runs out, the server must have crashed, and the job can be taken over.
const (
	HeartbeatInterval = 20 * time.Second
	leaseSeconds      = 120
)

// ErrJobLost means that a job was deleted, or taken over by another server.
var ErrJobLost = errors.New("job no longer belongs to this server")

// JobService runs the job queue. Redis holds the queue, as a list of job IDs,
// while PostgreSQL holds the job records themselves. If Redis loses its data,
// requeueWaiting rebuilds the queue from those records.
type JobService struct {
	redis *redis.Client
	// waiting is only for waiting on the queue. It must not retry by itself: Redis
	// may have lost the queue along with the connection, so it has to be rebuilt first.
	waiting *redis.Client
	// serverID marks the jobs that this server is running
	serverID uuid.UUID
}

func NewJobService(redisClient, waitingClient *redis.Client) *JobService {
	return &JobService{redis: redisClient, waiting: waitingClient, serverID: uuid.New()}
}

// Enqueue stores a new job and adds it to the queue.
func (s *JobService) Enqueue(ctx context.Context, job *models.Job) error {
	job.Status = models.JobStatusQueued
	if err := database.DB.WithContext(ctx).Create(job).Error; err != nil {
		return fmt.Errorf("failed to create job: %w", err)
	}

	if err := s.redis.LPush(ctx, queueName, job.ID.String()).Err(); err != nil {
		result := database.DB.WithContext(context.WithoutCancel(ctx)).
			Where("status = ?", models.JobStatusQueued).Delete(job)
		if result.Error == nil && result.RowsAffected == 0 {
			// Only the reply got lost: a worker has already taken the job
			return nil
		}
		if result.Error != nil {
			log.Printf("Failed to remove unqueued job %s: %v", job.ID, result.Error)
		}
		return fmt.Errorf("failed to queue job: %w", err)
	}
	return nil
}

// RecoverCrashed takes over jobs whose server stopped without releasing them. It
// reports whether other servers still have running jobs, which may need it later.
func (s *JobService) RecoverCrashed(ctx context.Context) (bool, error) {
	db := database.DB.WithContext(ctx)
	crashed := func(tx *gorm.DB) *gorm.DB {
		return tx.Where("status = ? AND server_id IS DISTINCT FROM ?", models.JobStatusProcessing, s.serverID).
			Where("COALESCE(heartbeat_at, updated_at) < now() - make_interval(secs => ?)", leaseSeconds)
	}

	reset := db.Model(&models.Job{}).Scopes(crashed).Where("attempts < ?", maxAttempts).
		Update("status", models.JobStatusQueued)
	if reset.Error != nil {
		return true, fmt.Errorf("failed to reset jobs: %w", reset.Error)
	}
	if reset.RowsAffected > 0 {
		if err := s.requeueWaiting(ctx); err != nil {
			return true, err
		}
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		var jobs []models.Job
		if err := tx.Model(&jobs).Clauses(clause.Returning{}).Scopes(crashed).Updates(map[string]any{
			"status":        models.JobStatusFailed,
			"error_message": "the server could not process this file, it may be too large or complex",
		}).Error; err != nil {
			return err
		}
		for i := range jobs {
			if err := tx.Create(NewHistoryEntry(&jobs[i])).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return true, fmt.Errorf("failed to give up on jobs: %w", err)
	}

	var others int64
	err := db.Model(&models.Job{}).
		Where("status = ? AND server_id IS DISTINCT FROM ?", models.JobStatusProcessing, s.serverID).
		Count(&others).Error
	return others > 0 || err != nil, err
}

// requeueWaiting adds every waiting job to the queue, in case Redis lost them.
// Jobs may end up in the queue twice. That's harmless, as claim skips them the second time.
func (s *JobService) requeueWaiting(ctx context.Context) error {
	var ids []string
	if err := database.DB.WithContext(ctx).Model(&models.Job{}).
		Where("status = ?", models.JobStatusQueued).
		Order("created_at").
		Pluck("id", &ids).Error; err != nil {
		return fmt.Errorf("failed to load waiting jobs: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}

	if err := s.redis.LPush(ctx, queueName, ids).Err(); err != nil {
		return fmt.Errorf("failed to queue waiting jobs: %w", err)
	}
	log.Printf("Requeued %d waiting jobs", len(ids))
	return nil
}

// Next takes the next job from the queue, waiting until there is one. Closing
// the waiting client interrupts the wait; cancelling ctx alone does not.
func (s *JobService) Next(ctx context.Context) (*models.Job, error) {
	for {
		value, err := s.pop(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to read queue: %w", err)
		}

		id, err := uuid.Parse(value)
		if err != nil {
			log.Printf("Skipping invalid queue entry %q", value)
			continue
		}

		// Don't let a shutdown interrupt this, or the entry could get lost
		ctx := context.WithoutCancel(ctx)
		job, err := s.claim(ctx, id)
		if err != nil {
			// Put it back, or it would wait until the next restart
			if pushErr := s.redis.RPush(ctx, queueName, id.String()).Err(); pushErr != nil {
				log.Printf("Failed to return job %s to the queue: %v", id, pushErr)
			}
			return nil, err
		}
		if job != nil {
			return job, nil
		}
	}
}

// pop takes the next value from the queue, waiting until there is one.
func (s *JobService) pop(ctx context.Context) (string, error) {
	value, err := s.waiting.RPop(ctx, queueName).Result()
	if !errors.Is(err, redis.Nil) {
		return value, err
	}

	// The queue is empty, but maybe because Redis restarted. Only check this before
	// waiting, not while waiting, so that an idle server leaves the database idle too.
	if err := s.requeueWaiting(ctx); err != nil {
		return "", err
	}
	result, err := s.waiting.BRPop(ctx, 0, queueName).Result()
	if err != nil {
		return "", err
	}
	return result[1], nil // result is [queue, value]
}

// claim marks a queued job as processing. It returns nil if the job is no longer waiting.
func (s *JobService) claim(ctx context.Context, id uuid.UUID) (*models.Job, error) {
	var job models.Job
	result := database.DB.WithContext(ctx).Model(&job).Clauses(clause.Returning{}).
		Where("id = ? AND status = ?", id, models.JobStatusQueued).
		Updates(map[string]any{
			"status":       models.JobStatusProcessing,
			"attempts":     gorm.Expr("attempts + 1"),
			"server_id":    s.serverID,
			"heartbeat_at": gorm.Expr("now()"),
		})
	if result.Error != nil {
		return nil, fmt.Errorf("failed to claim job: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, nil
	}
	return &job, nil
}

// updateOwn changes a job that this server is running. It returns ErrJobLost if it no longer is.
func (s *JobService) updateOwn(ctx context.Context, job *models.Job, changes map[string]any) error {
	result := database.DB.WithContext(ctx).Model(&models.Job{}).
		Where("id = ? AND status = ? AND server_id = ?", job.ID, models.JobStatusProcessing, s.serverID).
		Updates(changes)
	if result.Error != nil {
		return fmt.Errorf("failed to update job: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrJobLost
	}
	return nil
}

// Heartbeat renews the lease on a running job.
func (s *JobService) Heartbeat(ctx context.Context, job *models.Job) error {
	return s.updateOwn(ctx, job, map[string]any{"heartbeat_at": gorm.Expr("now()")})
}

// SetConvertedKey records where the result will be stored. Do this before storing
// it, so that the cleanup finds the file whatever happens next.
func (s *JobService) SetConvertedKey(ctx context.Context, job *models.Job, key string) error {
	return s.updateOwn(ctx, job, map[string]any{"converted_s3_key": key})
}

// Release puts a job that was interrupted by a shutdown back in the queue. That
// doesn't count as an attempt, because the file did nothing wrong.
func (s *JobService) Release(ctx context.Context, job *models.Job) error {
	if err := s.updateOwn(ctx, job, map[string]any{
		"status":   models.JobStatusQueued,
		"attempts": gorm.Expr("attempts - 1"),
	}); err != nil {
		return err
	}
	// Another server may already be waiting. If this fails, the next start finds the job.
	if err := s.redis.RPush(ctx, queueName, job.ID.String()).Err(); err != nil {
		return fmt.Errorf("failed to return job to the queue: %w", err)
	}
	return nil
}

// Finish records the outcome of a job. It can be called again after an error.
func (s *JobService) Finish(ctx context.Context, job *models.Job, jobErr error) error {
	changes := map[string]any{"status": models.JobStatusCompleted, "completed_at": gorm.Expr("now()")}
	job.Status = models.JobStatusCompleted
	if jobErr != nil {
		changes = map[string]any{"status": models.JobStatusFailed, "error_message": jobErr.Error()}
		job.Status = models.JobStatusFailed
	}

	err := s.updateOwn(ctx, job, changes)
	if !errors.Is(err, ErrJobLost) {
		return err
	}
	// An earlier call may have worked even though it returned an error
	var saved int64
	if err := database.DB.WithContext(ctx).Model(&models.Job{}).
		Where("id = ? AND status = ? AND server_id = ?", job.ID, job.Status, s.serverID).
		Count(&saved).Error; err != nil {
		return fmt.Errorf("failed to check job: %w", err)
	}
	if saved == 0 {
		return ErrJobLost
	}
	return nil
}

// SaveHistory adds a finished job to the user's history. The entry has a fixed ID,
// so it can be called again after an error.
func (s *JobService) SaveHistory(ctx context.Context, entry *models.ConversionHistory) error {
	if err := database.DB.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(entry).Error; err != nil {
		return fmt.Errorf("failed to save history: %w", err)
	}
	return nil
}

// NewHistoryEntry describes a job that finished just now.
func NewHistoryEntry(job *models.Job) *models.ConversionHistory {
	finishedAt := time.Now()
	return &models.ConversionHistory{
		ID:                    uuid.New(),
		UserID:                job.UserID,
		JobID:                 job.ID,
		InputFormat:           job.InputFormat,
		OutputFormat:          job.OutputFormat,
		FileSizeBytes:         job.FileSizeBytes,
		ConversionTimeSeconds: finishedAt.Sub(job.CreatedAt).Seconds(),
		Status:                job.Status,
		ConvertedAt:           finishedAt,
	}
}

// JobsWithExpiredFiles returns jobs that finished before the cutoff and whose files still exist.
func (s *JobService) JobsWithExpiredFiles(ctx context.Context, cutoff time.Time) ([]models.Job, error) {
	var jobs []models.Job
	err := database.DB.WithContext(ctx).
		Where("status IN ?", []models.JobStatus{models.JobStatusCompleted, models.JobStatusFailed}).
		Where("COALESCE(completed_at, updated_at) < ?", cutoff).
		Where("original_s3_key <> '' OR converted_s3_key <> ''").
		Order("created_at").Limit(500).
		Find(&jobs).Error
	return jobs, err
}

// DeleteFiles deletes a finished job's files, and records that they are gone.
func (s *JobService) DeleteFiles(ctx context.Context, files *storage.S3Storage, job *models.Job) error {
	for _, key := range []string{job.OriginalS3Key, job.ConvertedS3Key} {
		if key == "" {
			continue
		}
		if err := files.Delete(ctx, key); err != nil {
			return err
		}
	}
	return database.DB.WithContext(ctx).Model(&models.Job{}).Where("id = ?", job.ID).
		Updates(map[string]any{"original_s3_key": "", "converted_s3_key": ""}).Error
}
