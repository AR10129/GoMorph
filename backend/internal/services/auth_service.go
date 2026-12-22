package services

import (
	"errors"
	"strings"
	"time"

	"github.com/AR10129/GoMorph/backend/internal/config"
	"github.com/AR10129/GoMorph/backend/internal/database"
	"github.com/AR10129/GoMorph/backend/internal/models"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrUserExists         = errors.New("that email or username is already taken")
	ErrInvalidCredentials = errors.New("incorrect email or password")
	ErrNotGuest           = errors.New("not a guest")
)

const (
	userTokenLifetime  = 24 * time.Hour
	guestTokenLifetime = 7 * 24 * time.Hour
	// GuestLifetime is how long a guest account and its history are kept.
	GuestLifetime = 7 * 24 * time.Hour
)

type AuthService struct{}

func NewAuthService() *AuthService {
	return &AuthService{}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Register creates a new user
func (s *AuthService) Register(username, email, password string) (*models.User, error) {
	username = strings.TrimSpace(username)
	email = normalizeEmail(email)

	// Check if user already exists
	var existingUser models.User
	if err := database.DB.Where("LOWER(email) = ? OR username = ?", email, username).First(&existingUser).Error; err == nil {
		return nil, ErrUserExists
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	user := &models.User{
		Username: username,
		Email:    email,
		Password: string(hashedPassword),
	}

	if err := database.DB.Create(user).Error; err != nil {
		// Lost a race against another registration with the same details
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrUserExists
		}
		return nil, err
	}

	return user, nil
}

// Login authenticates a user and returns JWT token
func (s *AuthService) Login(email, password string) (string, *models.User, error) {
	var user models.User
	if err := database.DB.Where("LOWER(email) = ?", normalizeEmail(email)).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil, ErrInvalidCredentials
		}
		return "", nil, err
	}

	// Verify password
	if user.IsGuest || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)) != nil {
		return "", nil, ErrInvalidCredentials
	}

	tokenString, err := issueToken(&user, userTokenLifetime)
	if err != nil {
		return "", nil, err
	}
	return tokenString, &user, nil
}

func issueToken(user *models.User, lifetime time.Duration) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": user.ID.String(),
		"email":   user.Email,
		"exp":     time.Now().Add(lifetime).Unix(),
	})
	return token.SignedString([]byte(config.AppConfig.JWTSecret))
}

// CreateGuest makes an account for someone who converts without signing up.
func (s *AuthService) CreateGuest() (string, *models.User, error) {
	id := uuid.New()
	user := &models.User{
		ID:       id,
		Username: "guest-" + id.String(),
		Email:    "guest-" + id.String() + "@guest.invalid",
		IsGuest:  true,
	}
	if err := database.DB.Create(user).Error; err != nil {
		return "", nil, err
	}
	token, err := issueToken(user, guestTokenLifetime)
	if err != nil {
		return "", nil, err
	}
	return token, user, nil
}

// IsGuest reports whether a user is a guest.
func (s *AuthService) IsGuest(userID uuid.UUID) (bool, error) {
	var user models.User
	err := database.DB.Select("is_guest").Where("id = ?", userID).First(&user).Error
	return user.IsGuest, err
}

// ClaimGuest moves a guest's conversions to the account that just signed in,
// then deletes the guest. A token that isn't a guest's is ignored.
func (s *AuthService) ClaimGuest(guestToken string, userID uuid.UUID) error {
	guestID, err := s.ValidateToken(guestToken)
	if err != nil || guestID == userID {
		return ErrNotGuest
	}
	return database.DB.Transaction(func(tx *gorm.DB) error {
		// Lock the guest, so two sign-ins can't both claim it
		var guest models.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND is_guest", guestID).First(&guest).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotGuest
		}
		if err != nil {
			return err
		}
		// Move the rows before deleting the guest, which they reference
		if err := tx.Model(&models.Job{}).Where("user_id = ?", guestID).Update("user_id", userID).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.ConversionHistory{}).Where("user_id = ?", guestID).Update("user_id", userID).Error; err != nil {
			return err
		}
		return tx.Delete(&guest).Error
	})
}

// DeleteOldGuests removes guests older than GuestLifetime whose files are gone.
func (s *AuthService) DeleteOldGuests() (int64, error) {
	var deleted int64
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		old := tx.Model(&models.User{}).Select("id").
			Where("is_guest AND created_at < ?", time.Now().Add(-GuestLifetime)).
			Where("NOT EXISTS (SELECT 1 FROM jobs WHERE jobs.user_id = users.id AND " +
				"(original_s3_key <> '' OR converted_s3_key <> '' OR status IN ('queued', 'processing')))")
		var ids []uuid.UUID
		if err := old.Limit(500).Pluck("id", &ids).Error; err != nil || len(ids) == 0 {
			return err
		}
		if err := tx.Where("user_id IN ?", ids).Delete(&models.ConversionHistory{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id IN ?", ids).Delete(&models.Job{}).Error; err != nil {
			return err
		}
		res := tx.Where("id IN ?", ids).Delete(&models.User{})
		deleted = res.RowsAffected
		return res.Error
	})
	return deleted, err
}

// ValidateToken validates a JWT token and returns the user ID
func (s *AuthService) ValidateToken(tokenString string) (uuid.UUID, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("invalid signing method")
		}
		return []byte(config.AppConfig.JWTSecret), nil
	})

	if err != nil || !token.Valid {
		return uuid.Nil, errors.New("invalid token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return uuid.Nil, errors.New("invalid token claims")
	}

	userIDStr, ok := claims["user_id"].(string)
	if !ok {
		return uuid.Nil, errors.New("user_id not found in token")
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil, errors.New("invalid user_id format")
	}

	return userID, nil
}
