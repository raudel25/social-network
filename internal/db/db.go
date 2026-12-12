package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"

	"github.com/pressly/goose/v3"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"social-network-api/internal/models"
)

//go:embed migrations/*.sql
var migrations embed.FS

func ConnectDatabase(config models.Config) *gorm.DB {
	dsn := connectionString(config)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})

	if err != nil {
		log.Fatalf("Failed to connect to database!")
	}

	if err := Migrate(context.Background(), db); err != nil {
		log.Fatalf("Error migrating: %s", err)
	}

	return db
}

// Migrate applies the migrations of internal/db/migrations that the database
// does not have yet, each one in a transaction.
func Migrate(ctx context.Context, db *gorm.DB) error {
	provider, err := newProvider(db)
	if err != nil {
		return err
	}

	results, err := provider.Up(ctx)
	for _, result := range results {
		log.Printf("Applied migration %s in %s", result.Source.Path, result.Duration)
	}
	return err
}

func newProvider(db *gorm.DB) (*goose.Provider, error) {
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}

	return goose.NewProvider(goose.DialectPostgres, sqlDB, files)
}

func connectionString(config models.Config) string {
	if len(config.ConnectionString) != 0 {
		return config.ConnectionString
	}
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		config.Database.Host, config.Database.Port, config.Database.User, config.Database.Password, config.Database.DBName)

}
