package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/AR10129/GoMorph/backend/internal/config"
	"github.com/AR10129/GoMorph/backend/internal/database"
	"github.com/AR10129/GoMorph/backend/internal/middleware"
	"github.com/AR10129/GoMorph/backend/internal/models"
	"github.com/AR10129/GoMorph/backend/internal/services"
	"github.com/AR10129/GoMorph/backend/internal/storage"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// GuestDailyConversions is how many files a guest can convert in 24 hours.
const GuestDailyConversions = 10

type UploadHandler struct {
	storage     *storage.S3Storage
	jobService  *services.JobService
	authService *services.AuthService
}

func NewUploadHandler(s3Storage *storage.S3Storage, jobService *services.JobService) *UploadHandler {
	return &UploadHandler{
		storage:     s3Storage,
		jobService:  jobService,
		authService: services.NewAuthService(),
	}
}

// Upload godoc
// @Summary Upload a file for conversion
// @Tags conversion
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "File to convert"
// @Param output_format formData string true "Output format"
// @Success 200 {object} map[string]interface{}
// @Security BearerAuth
// @Router /api/upload [post]
func (h *UploadHandler) Upload(c *gin.Context) {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	if guest, err := h.authService.IsGuest(userID); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Your session has ended, please reload the page"})
		return
	} else if guest {
		var recent int64
		database.DB.Model(&models.Job{}).
			Where("user_id = ? AND created_at > ?", userID, time.Now().Add(-24*time.Hour)).Count(&recent)
		if recent >= GuestDailyConversions {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": fmt.Sprintf(
				"Guests can convert %d files a day. Sign up for free to convert more.", GuestDailyConversions)})
			return
		}
	}

	// Reject oversized requests while reading them, not after buffering them to disk.
	// The extra megabyte leaves room for the multipart headers and other fields.
	maxSize := config.AppConfig.MaxFileSizeMB * 1024 * 1024
	tooLarge := fmt.Sprintf("File size exceeds maximum limit of %dMB", config.AppConfig.MaxFileSizeMB)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSize+1024*1024)

	// Get file from form
	file, err := c.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": tooLarge})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "No file provided"})
		return
	}
	defer c.Request.MultipartForm.RemoveAll()

	if file.Size > maxSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": tooLarge})
		return
	}
	if file.Size == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "The file is empty"})
		return
	}
	if utf8.RuneCountInString(file.Filename) > 255 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "The file name is too long"})
		return
	}

	// Get output format
	if c.PostForm("output_format") == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Output format is required"})
		return
	}
	outputFormat := services.NormalizeFormat(c.PostForm("output_format"))

	// Validate formats
	inputFormat := services.DetectFormat(file.Filename)
	if services.GetFileCategory(inputFormat) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported file format"})
		return
	}
	if !services.CanConvert(inputFormat, outputFormat) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("Cannot convert %s to %s", inputFormat, outputFormat),
		})
		return
	}

	// Open file
	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read file"})
		return
	}
	defer src.Close()

	// Upload to S3
	s3Key, err := h.storage.Upload(c.Request.Context(), src, inputFormat, file.Header.Get("Content-Type"))
	if err != nil {
		log.Printf("Failed to upload file: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to upload file"})
		return
	}

	// Create job record
	job := &models.Job{
		UserID:           userID,
		InputFormat:      inputFormat,
		OutputFormat:     outputFormat,
		OriginalFilename: file.Filename,
		OriginalS3Key:    s3Key,
		FileSizeBytes:    file.Size,
	}

	if err := h.jobService.Enqueue(c.Request.Context(), job); err != nil {
		log.Printf("Failed to queue job: %v", err)
		// Without a job, the cleanup would never find this file
		if delErr := h.storage.Delete(context.WithoutCancel(c.Request.Context()), s3Key); delErr != nil {
			log.Printf("Failed to delete orphaned upload: %v", delErr)
		}
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Conversions are temporarily unavailable, please try again later"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "File uploaded successfully and queued for conversion",
		"job":     job,
	})
}

// GetJobs godoc
// @Summary Get all jobs for the authenticated user
// @Tags conversion
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Security BearerAuth
// @Router /api/jobs [get]
func (h *UploadHandler) GetJobs(c *gin.Context) {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var jobs []models.Job
	if err := database.DB.Where("user_id = ?", userID).Order("created_at DESC").Find(&jobs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch jobs"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"jobs": jobs})
}

// GetJobByID godoc
// @Summary Get job status by ID
// @Tags conversion
// @Produce json
// @Param id path string true "Job ID"
// @Success 200 {object} models.Job
// @Security BearerAuth
// @Router /api/jobs/{id} [get]
func (h *UploadHandler) GetJobByID(c *gin.Context) {
	userID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	jobID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job ID"})
		return
	}

	var job models.Job
	if err := database.DB.Where("id = ? AND user_id = ?", jobID, userID).First(&job).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}

	c.JSON(http.StatusOK, job)
}
