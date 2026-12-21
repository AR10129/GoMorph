package database

import (
	"log"
	"os"
	"time"

	"github.com/AR10129/GoMorph/backend/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func Connect(databaseURL string) error {
	var err error
	DB, err = gorm.Open(postgres.Open(databaseURL), &gorm.Config{
		// Info would log every query, including emails and password hashes
		Logger: logger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), logger.Config{
			SlowThreshold:             time.Second,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
		}),
	})
	if err != nil {
		return err
	}

	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	sqlDB.SetMaxOpenConns(10)
	// Drop idle connections before a serverless database suspends and breaks them
	sqlDB.SetConnMaxIdleTime(2 * time.Minute)

	log.Println(" Database connected successfully")
	return nil
}

func Migrate() error {
	log.Println("Running database migrations...")

	err := DB.AutoMigrate(
		&models.User{},
		&models.Job{},
		&models.ConversionHistory{},
	)

	if err != nil {
		return err
	}

	log.Println("Migrations completed successfully")
	return nil
}
