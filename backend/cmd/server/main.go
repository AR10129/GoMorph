package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/AR10129/GoMorph/backend/internal/config"
	"github.com/AR10129/GoMorph/backend/internal/database"
	"github.com/AR10129/GoMorph/backend/internal/routes"
	"github.com/AR10129/GoMorph/backend/internal/services"
	"github.com/AR10129/GoMorph/backend/internal/storage"
	"github.com/AR10129/GoMorph/backend/internal/worker"
	"github.com/redis/go-redis/v9"
)

func main() {
	// Load configuration
	log.Println("Loading configuration...")
	config.Load()

	// Connect to database
	log.Println("Connecting to database...")
	if err := database.Connect(config.AppConfig.DatabaseURL); err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	// Run migrations
	if err := database.Migrate(); err != nil {
		log.Fatal("Failed to run migrations:", err)
	}

	// Initialize S3 storage
	log.Println("Initializing S3 storage...")
	s3Storage, err := storage.NewS3Storage()
	if err != nil {
		log.Fatal("Failed to initialize S3 storage:", err)
	}

	// Redis holds the job queue. The server also starts without it, so that an
	// outage only affects new conversions.
	redisClient, err := newRedisClient(config.AppConfig.RedisURL, config.AppConfig.RedisPassword)
	if err != nil {
		log.Fatal("Invalid REDIS_URL:", err)
	}
	if err := redisClient.Ping(context.Background()).Err(); err != nil {
		log.Println("Warning: Redis is unreachable, conversions are unavailable:", err)
	}
	waitingClient, err := newWaitingRedisClient(config.AppConfig.RedisURL, config.AppConfig.RedisPassword)
	if err != nil {
		log.Fatal("Invalid REDIS_URL:", err)
	}
	jobService := services.NewJobService(redisClient, waitingClient)

	// Setup router
	log.Println("Setting up routes...")
	router := routes.SetupRouter(s3Storage, jobService)

	// Start background worker
	log.Println("Starting background worker...")
	processor := worker.NewProcessor(jobService, s3Storage, config.AppConfig)
	workerCtx, workerCancel := context.WithCancel(context.Background())

	workersDone := make(chan struct{})
	go func() {
		processor.Start(workerCtx)
		close(workersDone)
	}()

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Start server in a goroutine
	server := &http.Server{
		Addr:              ":" + config.AppConfig.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("Server starting on port %s", config.AppConfig.Port)

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal("Failed to start server:", err)
		}
	}()

	// Wait for shutdown signal
	<-sigChan
	log.Println("\n Shutting down gracefully...")

	// Stop the workers, which put their jobs back in the queue, and finish open requests
	workerCancel()
	// Closing the connection also stops workers that are waiting for a job
	if err := waitingClient.Close(); err != nil {
		log.Println("Error closing Redis connection:", err)
	}
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Println("Error shutting down server:", err)
	}
	select {
	case <-workersDone:
	case <-shutdownCtx.Done():
	}
	if err := redisClient.Close(); err != nil {
		log.Println("Error closing Redis connection:", err)
	}

	log.Println(" Server stopped")
}

func newRedisClient(url, password string) (*redis.Client, error) {
	options, err := redisOptions(url, password)
	if err != nil {
		return nil, err
	}
	return redis.NewClient(options), nil
}

// newWaitingRedisClient makes the client that waits for jobs. It never retries;
// JobService explains why. Its options are built from scratch: options taken from
// another client share that client's notification handlers, and NewClient panics
// when it registers them a second time.
func newWaitingRedisClient(url, password string) (*redis.Client, error) {
	options, err := redisOptions(url, password)
	if err != nil {
		return nil, err
	}
	options.MaxRetries = -1
	return redis.NewClient(options), nil
}

// redisOptions accepts both redis:// (or rediss://) URLs and plain host:port addresses
func redisOptions(url, password string) (*redis.Options, error) {
	if strings.Contains(url, "://") {
		return redis.ParseURL(url)
	}
	return &redis.Options{Addr: url, Password: password}, nil
}
