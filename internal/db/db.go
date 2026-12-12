package db

import (
	"fmt"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"social-network-api/internal/models"
)

func ConnectDatabase(config models.Config) *gorm.DB {
	dsn := connectionString(config)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})

	if err != nil {
		log.Fatalf("Failed to connect to database!")
	}

	migrationsDb(db)

	return db
}

func migrationsDb(db *gorm.DB) {
	// levenshtein(), used by the profile search
	if err := db.Exec("CREATE EXTENSION IF NOT EXISTS fuzzystrmatch").Error; err != nil {
		log.Printf("Could not create extension fuzzystrmatch, the profile search will fail: %s", err)
	}

	migrateDb(db, &models.User{})
	migrateDb(db, &models.Profile{})
	migrateDb(db, &models.Photo{})
	migrateDb(db, &models.Follow{})
	migrateDb(db, &models.Post{})
	migrateDb(db, &models.Message{})
	migrateDb(db, &models.Reaction{})
	migrateDb(db, &models.SeenPost{})
}

func migrateDb(db *gorm.DB, model interface{}) {
	err := db.AutoMigrate(model)
	if err != nil {
		log.Fatalf("Error migrating: %s", err)
	}
}

func connectionString(config models.Config) string {
	if len(config.ConnectionString) != 0 {
		return config.ConnectionString
	}
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		config.Database.Host, config.Database.Port, config.Database.User, config.Database.Password, config.Database.DBName)

}
