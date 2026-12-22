package routes

import (
	"strings"
	"time"

	"github.com/AR10129/GoMorph/backend/internal/config"
	"github.com/AR10129/GoMorph/backend/internal/handlers"
	"github.com/AR10129/GoMorph/backend/internal/middleware"
	"github.com/AR10129/GoMorph/backend/internal/services"
	"github.com/AR10129/GoMorph/backend/internal/storage"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func SetupRouter(s3Storage *storage.S3Storage, jobService *services.JobService) *gin.Engine {
	router := gin.Default()
	allowedOrigins := parseAllowedOrigins(config.AppConfig.AllowedOrigins)

	// CORS middleware
	router.Use(cors.New(cors.Config{
		AllowOrigins:     allowedOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	// Rate limiting middleware (100 requests per minute, burst of 20)
	rateLimiter := middleware.NewRateLimiter(600*time.Millisecond, 20)
	router.Use(rateLimiter.Middleware())

	guestLimiter := middleware.NewRateLimiter(20*time.Minute, 3)
	guestCeiling := middleware.NewGlobalLimiter(30*time.Second, 120)

	// Initialize handlers
	authHandler := handlers.NewAuthHandler()
	uploadHandler := handlers.NewUploadHandler(s3Storage, jobService)
	downloadHandler := handlers.NewDownloadHandler(s3Storage)
	historyHandler := handlers.NewHistoryHandler(s3Storage, jobService)

	// API routes
	api := router.Group("/api")
	{
		// Public routes
		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			// Guest accounts are cheap to make, so each address gets few of them,
			// and there is a ceiling for everyone together.
			auth.POST("/guest", guestLimiter.Middleware(), guestCeiling.Middleware(), authHandler.Guest)
		}

		// Protected routes
		protected := api.Group("")
		protected.Use(middleware.AuthMiddleware())
		{
			// Auth
			protected.GET("/auth/profile", authHandler.GetProfile)

			// File operations
			protected.POST("/upload", uploadHandler.Upload)
			protected.GET("/jobs", uploadHandler.GetJobs)
			protected.GET("/jobs/:id", uploadHandler.GetJobByID)
			protected.GET("/download/:id", downloadHandler.Download)

			// History
			protected.GET("/history", historyHandler.GetHistory)
			protected.GET("/history/stats", historyHandler.GetHistoryStats)
			protected.DELETE("/history/:id", historyHandler.DeleteHistory)
		}
	}

	// Health check
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// Root endpoint
	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{"service": "GoMorph backend", "status": "ok"})
	})

	return router
}

func parseAllowedOrigins(origins string) []string {
	if strings.TrimSpace(origins) == "" {
		return []string{"http://localhost:8080", "http://localhost:5173", "http://localhost:3000"}
	}

	parts := strings.Split(origins, ",")
	allowed := make([]string, 0, len(parts))
	for _, origin := range parts {
		origin = strings.TrimSpace(origin)
		if origin != "" {
			allowed = append(allowed, origin)
		}
	}

	if len(allowed) == 0 {
		return []string{"http://localhost:8080", "http://localhost:5173", "http://localhost:3000"}
	}

	return allowed
}
