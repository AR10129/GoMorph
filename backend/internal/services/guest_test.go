package services

import (
	"os"
	"testing"
	"time"

	"github.com/AR10129/GoMorph/backend/internal/config"
	"github.com/AR10129/GoMorph/backend/internal/database"
	"github.com/AR10129/GoMorph/backend/internal/models"
	"github.com/google/uuid"
)

// These run against a real PostgreSQL, given as TEST_DATABASE_URL. Use a
// throwaway database: the tests write to it.
func testDB(t *testing.T) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	config.AppConfig = &config.Config{JWTSecret: "test-secret"}
	if err := database.Connect(url); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(); err != nil {
		t.Fatal(err)
	}
}

func addJob(t *testing.T, userID uuid.UUID, status models.JobStatus, key string, created time.Time) models.Job {
	t.Helper()
	job := models.Job{
		ID: uuid.New(), UserID: userID, Status: status, InputFormat: "pdf", OutputFormat: "docx",
		OriginalFilename: "a.pdf", OriginalS3Key: key, ConvertedS3Key: key, CreatedAt: created,
	}
	if err := database.DB.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	history := models.ConversionHistory{UserID: userID, JobID: job.ID, InputFormat: "pdf", OutputFormat: "docx", Status: status}
	if err := database.DB.Create(&history).Error; err != nil {
		t.Fatal(err)
	}
	return job
}

func TestGuestCannotLogIn(t *testing.T) {
	testDB(t)
	auth := NewAuthService()
	_, guest, err := auth.CreateGuest()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := auth.Login(guest.Email, ""); err != ErrInvalidCredentials {
		t.Fatalf("logging in as a guest: got %v, want %v", err, ErrInvalidCredentials)
	}
}

func TestClaimGuestMovesConversions(t *testing.T) {
	testDB(t)
	auth := NewAuthService()
	guestToken, guest, err := auth.CreateGuest()
	if err != nil {
		t.Fatal(err)
	}
	job := addJob(t, guest.ID, models.JobStatusCompleted, "k", time.Now())

	email := "claim-" + uuid.NewString() + "@example.com"
	user, err := auth.Register("u"+uuid.NewString()[:12], email, "password123")
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ClaimGuest(guestToken, user.ID); err != nil {
		t.Fatal(err)
	}

	var moved models.Job
	database.DB.First(&moved, "id = ?", job.ID)
	if moved.UserID != user.ID {
		t.Errorf("job belongs to %s, want %s", moved.UserID, user.ID)
	}
	var histories int64
	database.DB.Model(&models.ConversionHistory{}).Where("job_id = ? AND user_id = ?", job.ID, user.ID).Count(&histories)
	if histories != 1 {
		t.Errorf("%d history entries moved, want 1", histories)
	}
	var left int64
	database.DB.Model(&models.User{}).Where("id = ?", guest.ID).Count(&left)
	if left != 0 {
		t.Error("the guest was not deleted")
	}

	// A second claim, or claiming a real account, does nothing
	if err := auth.ClaimGuest(guestToken, user.ID); err != ErrNotGuest {
		t.Errorf("claiming twice: got %v, want %v", err, ErrNotGuest)
	}
	other, _ := auth.Register("u"+uuid.NewString()[:12], "o-"+email, "password123")
	token, _, _ := auth.Login(email, "password123")
	if err := auth.ClaimGuest(token, other.ID); err != ErrNotGuest {
		t.Errorf("claiming a real account: got %v, want %v", err, ErrNotGuest)
	}
}

func TestDeleteOldGuests(t *testing.T) {
	testDB(t)
	auth := NewAuthService()
	old := time.Now().Add(-GuestLifetime - time.Hour)

	makeGuest := func() uuid.UUID {
		_, guest, err := auth.CreateGuest()
		if err != nil {
			t.Fatal(err)
		}
		database.DB.Model(&models.User{}).Where("id = ?", guest.ID).Update("created_at", old)
		return guest.ID
	}
	expired := makeGuest()
	addJob(t, expired, models.JobStatusCompleted, "", old) // files already gone
	withFiles := makeGuest()
	addJob(t, withFiles, models.JobStatusCompleted, "still-there", old)
	_, recent, _ := auth.CreateGuest()

	if _, err := auth.DeleteOldGuests(); err != nil {
		t.Fatal(err)
	}
	exists := func(id uuid.UUID) bool {
		var n int64
		database.DB.Model(&models.User{}).Where("id = ?", id).Count(&n)
		return n == 1
	}
	if exists(expired) {
		t.Error("an old guest without files was kept")
	}
	if !exists(withFiles) {
		t.Error("a guest whose files aren't deleted yet was removed")
	}
	if !exists(recent.ID) {
		t.Error("a new guest was removed")
	}
}
