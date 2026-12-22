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
	"github.com/AR10129/GoMorph/backend/internal/models"
	"github.com/AR10129/GoMorph/backend/internal/services"
	"github.com/AR10129/GoMorph/backend/internal/storage"
)

type Processor struct {
	jobService        *services.JobService
	conversionService *services.ConversionService
	s3Storage         *storage.S3Storage
	cfg               *config.Config
}

func NewProcessor(jobService *services.JobService, s3Storage *storage.S3Storage, cfg *config.Config) *Processor {
	return &Processor{
		jobService:        jobService,
		conversionService: services.NewConversionService(cfg.MaxVideoSeconds),
		s3Storage:         s3Storage,
		cfg:               cfg,
	}
}

// jobTimeout bounds a single conversion, so one bad file can't block the queue
const jobTimeout = 10 * time.Minute

// retryDelay is the pause after the queue or the database could not be reached
const retryDelay = 5 * time.Second

// saveTimeout bounds how long a worker keeps trying to save the outcome of a job
const saveTimeout = 10 * time.Minute

// shutdownTimeout bounds how long a worker may take to put its job away on shutdown
const shutdownTimeout = 5 * time.Second

// Start processes the queue until ctx is cancelled and all workers have stopped.
func (p *Processor) Start(ctx context.Context) {
	log.Printf("Starting %d workers. Waiting for jobs...", p.cfg.WorkerConcurrency)

	var wg sync.WaitGroup
	run := func(task func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			task(ctx)
		}()
	}
	for i := 0; i < p.cfg.WorkerConcurrency; i++ {
		run(p.work)
	}
	run(p.recoverCrashed)
	run(p.cleanUp)
	wg.Wait()
	log.Println("Workers stopped")
}

// sleep waits for d, or until ctx is cancelled
func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// recoverCrashed takes over the jobs that were running when a server crashed. During
// a deploy the previous server may still be working, so it keeps an eye on those jobs
// until they are finished. After that it stops, to leave an idle database alone.
func (p *Processor) recoverCrashed(ctx context.Context) {
	for ctx.Err() == nil {
		again, err := p.jobService.RecoverCrashed(ctx)
		if err != nil && ctx.Err() == nil {
			log.Printf("Failed to recover interrupted jobs: %v", err)
		}
		if !again {
			return
		}
		sleep(ctx, services.HeartbeatInterval)
	}
}

func (p *Processor) work(ctx context.Context) {
	for ctx.Err() == nil {
		job, err := p.jobService.Next(ctx)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("Error reading queue: %v", err)
				sleep(ctx, retryDelay)
			}
			continue
		}
		p.processJob(ctx, job)
	}
}

// processJob runs a single job and records the outcome
func (p *Processor) processJob(ctx context.Context, job *models.Job) {
	log.Printf("Processing job: %s (User: %s, %s -> %s)", job.ID, job.UserID, job.InputFormat, job.OutputFormat)

	// Keep the lease until the outcome is saved, also during a shutdown
	heartbeatCtx, stopHeartbeat := context.WithCancel(context.WithoutCancel(ctx))
	defer stopHeartbeat()
	jobCtx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	go p.keepLease(heartbeatCtx, job, cancel)

	err := p.convertFile(jobCtx, job)
	if errors.Is(err, services.ErrJobLost) {
		log.Printf("Job %s: %v", job.ID, err)
		return
	}
	if err != nil && ctx.Err() != nil {
		// Shutting down: let the next server do this job
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		if err := p.jobService.Release(releaseCtx, job); err != nil {
			log.Printf("Failed to release job %s: %v", job.ID, err)
		}
		return
	}
	if err != nil {
		log.Printf("Job %s failed: %v", job.ID, err)
	}

	if p.save(ctx, job, func(ctx context.Context) error { return p.jobService.Finish(ctx, job, err) }) != nil {
		return
	}
	entry := services.NewHistoryEntry(job)
	p.save(ctx, job, func(ctx context.Context) error { return p.jobService.SaveHistory(ctx, entry) })
	log.Printf("Job %s finished: %s", job.ID, job.Status)
}

// keepLease renews the lease on a job, and stops the conversion if the job was lost
func (p *Processor) keepLease(ctx context.Context, job *models.Job, stopJob context.CancelFunc) {
	for {
		sleep(ctx, services.HeartbeatInterval)
		if ctx.Err() != nil {
			return
		}
		err := p.jobService.Heartbeat(ctx, job)
		if errors.Is(err, services.ErrJobLost) {
			stopJob()
			return
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("Job %s: %v", job.ID, err)
		}
	}
}

// save repeats a database update until it works, so that a short outage doesn't
// waste a conversion. During a shutdown there is only a little time left for it.
func (p *Processor) save(ctx context.Context, job *models.Job, update func(context.Context) error) error {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), saveTimeout)
	defer cancel()
	defer context.AfterFunc(ctx, func() { time.AfterFunc(shutdownTimeout, cancel) })()

	for {
		err := update(saveCtx)
		if err == nil {
			return nil
		}
		log.Printf("Job %s: %v", job.ID, err)
		if errors.Is(err, services.ErrJobLost) || saveCtx.Err() != nil {
			return err
		}
		sleep(saveCtx, retryDelay)
	}
}

// cleanUp deletes expired files, now and then every hour
func (p *Processor) cleanUp(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	for {
		p.deleteExpiredFiles(ctx)
		if n, err := services.NewAuthService().DeleteOldGuests(); err != nil {
			log.Printf("Failed to delete old guests: %v", err)
		} else if n > 0 {
			log.Printf("Deleted %d old guests", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (p *Processor) deleteExpiredFiles(ctx context.Context) {
	jobs, err := p.jobService.JobsWithExpiredFiles(ctx, time.Now().Add(-p.cfg.FileRetention))
	if err != nil {
		log.Printf("Failed to look for expired files: %v", err)
		return
	}

	deleted := 0
	for _, job := range jobs {
		if err := p.jobService.DeleteFiles(ctx, p.s3Storage, &job); err != nil {
			log.Printf("Failed to delete files of job %s: %v", job.ID, err) // retried next time
			continue
		}
		deleted++
	}
	if deleted > 0 {
		log.Printf("Deleted expired files of %d jobs", deleted)
	}
}

// convertFile downloads, converts and re-uploads a file. Errors it returns are
// shown to users, so storage details only go to the log.
func (p *Processor) convertFile(ctx context.Context, job *models.Job) error {
	tempDir, err := os.MkdirTemp("", "conversion-*")
	if err != nil {
		log.Printf("Failed to create temp dir: %v", err)
		return errors.New("the server could not process the file")
	}
	defer os.RemoveAll(tempDir)

	inputPath := filepath.Join(tempDir, "input."+job.InputFormat)
	if err := p.s3Storage.Download(ctx, job.OriginalS3Key, inputPath); err != nil {
		log.Printf("Job %s: %v", job.ID, err)
		return errors.New("the uploaded file could not be read from storage")
	}

	outputPath := filepath.Join(tempDir, "output."+job.OutputFormat)
	if err := p.conversionService.Convert(ctx, inputPath, outputPath, job.InputFormat, job.OutputFormat); err != nil {
		return err
	}

	// A retried job stores its result in the same place, so no copies are left behind
	outputS3Key := fmt.Sprintf("converted/%s/%s.%s", job.UserID, job.ID, job.OutputFormat)
	if err := p.save(ctx, job, func(ctx context.Context) error {
		return p.jobService.SetConvertedKey(ctx, job, outputS3Key)
	}); err != nil {
		if errors.Is(err, services.ErrJobLost) {
			return err
		}
		return errors.New("the converted file could not be saved")
	}
	if err := p.s3Storage.UploadFile(ctx, outputPath, outputS3Key); err != nil {
		log.Printf("Job %s: %v", job.ID, err)
		return errors.New("the converted file could not be saved")
	}

	return nil
}
