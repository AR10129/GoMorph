package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/AR10129/GoMorph/backend/internal/config"
	"github.com/AR10129/GoMorph/backend/internal/database"
	"github.com/AR10129/GoMorph/backend/internal/models"
	"github.com/AR10129/GoMorph/backend/internal/services"
	"github.com/AR10129/GoMorph/backend/internal/storage"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type Processor struct {
	jobService        *services.JobService
	conversionService *services.ConversionService
	s3Storage         *storage.S3Storage
	redisClient       *redis.Client
	cfg               *config.Config
}

func NewProcessor(redisClient *redis.Client, s3Storage *storage.S3Storage, cfg *config.Config) *Processor {
	return &Processor{
		jobService:        services.NewJobService(redisClient),
		conversionService: services.NewConversionService(),
		s3Storage:         s3Storage,
		redisClient:       redisClient,
		cfg:               cfg,
	}
}

// jobTimeout bounds a single conversion, so one bad file can't block the queue
const jobTimeout = 10 * time.Minute

// Start processes the queue until ctx is cancelled and all workers have stopped.
func (p *Processor) Start(ctx context.Context) {
	log.Printf("Starting %d workers. Waiting for jobs...", p.cfg.WorkerConcurrency)

	var wg sync.WaitGroup
	for i := 0; i < p.cfg.WorkerConcurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.work(ctx)
		}()
	}
	wg.Wait()
	log.Println("Workers stopped")
}

func (p *Processor) work(ctx context.Context) {
	for ctx.Err() == nil {
		task, err := p.jobService.DequeueJob(ctx)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("Error reading queue: %v", err)
				time.Sleep(1 * time.Second) // Brief pause on error
			}
			continue
		}
		p.processJob(ctx, task)
	}
}

// processJob runs a single job and records the outcome
func (p *Processor) processJob(ctx context.Context, task *services.JobTask) {
	log.Printf("Processing job: %s (User: %s, %s -> %s)",
		task.JobID, task.UserID, task.InputFormat, task.OutputFormat)

	if err := p.jobService.UpdateJobStatus(ctx, task.JobID, models.JobStatusProcessing, "", ""); err != nil {
		log.Printf("Failed to update job status to processing: %v", err)
	}

	jobCtx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()

	outputS3Key, err := p.convertFile(jobCtx, task)
	if ctx.Err() != nil {
		// Shutting down: leave the job unfinished so the next start picks it up
		return
	}

	status, message := models.JobStatusCompleted, ""
	if err != nil {
		log.Printf("Job %s failed: %v", task.JobID, err)
		status, message = models.JobStatusFailed, err.Error()
	}

	if err := p.jobService.UpdateJobStatus(ctx, task.JobID, status, outputS3Key, message); err != nil {
		log.Printf("Failed to update job status to %s: %v", status, err)
		return
	}
	if err := p.saveConversionHistory(ctx, task, outputS3Key, status); err != nil {
		log.Printf("Failed to save conversion history: %v", err)
	}
	log.Printf("Job %s finished: %s", task.JobID, status)
}

// convertFile downloads, converts and re-uploads a file. Errors it returns are
// shown to users, so storage details only go to the log.
func (p *Processor) convertFile(ctx context.Context, task *services.JobTask) (string, error) {
	tempDir, err := os.MkdirTemp("", "conversion-*")
	if err != nil {
		log.Printf("Failed to create temp dir: %v", err)
		return "", errors.New("the server could not process the file")
	}
	defer os.RemoveAll(tempDir)

	inputPath := filepath.Join(tempDir, "input."+task.InputFormat)
	if err := p.s3Storage.Download(ctx, task.InputS3Key, inputPath); err != nil {
		log.Printf("Job %s: %v", task.JobID, err)
		return "", errors.New("the uploaded file could not be read from storage")
	}

	outputPath := filepath.Join(tempDir, "output."+task.OutputFormat)
	if err := p.conversionService.Convert(ctx, inputPath, outputPath, task.InputFormat, task.OutputFormat); err != nil {
		return "", err
	}

	outputS3Key := fmt.Sprintf("converted/%s/%s.%s", task.UserID, uuid.New(), task.OutputFormat)
	if err := p.s3Storage.UploadFile(ctx, outputPath, outputS3Key); err != nil {
		log.Printf("Job %s: %v", task.JobID, err)
		return "", errors.New("the converted file could not be saved")
	}

	return outputS3Key, nil
}

// saveConversionHistory saves the conversion to history table
func (p *Processor) saveConversionHistory(ctx context.Context, task *services.JobTask, outputS3Key string, status models.JobStatus) error {
	var job models.Job
	if err := database.DB.Where("id = ?", task.JobID).First(&job).Error; err != nil {
		return fmt.Errorf("failed to load job for history: %w", err)
	}

	convertedAt := time.Now()
	if status == models.JobStatusCompleted && job.CompletedAt != nil {
		convertedAt = *job.CompletedAt
	}

	conversionSeconds := convertedAt.Sub(job.CreatedAt).Seconds()
	if conversionSeconds < 0 {
		conversionSeconds = 0
	}

	history := &models.ConversionHistory{
		ID:                    uuid.New(),
		UserID:                task.UserID,
		JobID:                 task.JobID,
		InputFormat:           task.InputFormat,
		OutputFormat:          task.OutputFormat,
		OriginalS3Key:         task.InputS3Key,
		ConvertedS3Key:        outputS3Key,
		FileSizeBytes:         job.FileSizeBytes,
		ConversionTimeSeconds: conversionSeconds,
		Status:                status,
		ConvertedAt:           convertedAt,
	}

	if err := database.DB.Create(history).Error; err != nil {
		return fmt.Errorf("failed to create history record: %w", err)
	}

	return nil
}
