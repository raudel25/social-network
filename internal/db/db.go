package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	"github.com/pressly/goose/v3"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"social-network-api/internal/models"
)

// slogWriter sends what GORM logs to slog
type slogWriter struct{}

func (slogWriter) Printf(format string, args ...interface{}) {
	slog.Warn("gorm", "message", fmt.Sprintf(format, args...))
}

// gormLogger logs slow queries and GORM's own errors; a missing row is an
// expected result, and the errors of a request are in its log line.
var gormLogger = logger.New(slogWriter{}, logger.Config{
	SlowThreshold:             200 * time.Millisecond,
	LogLevel:                  logger.Warn,
	IgnoreRecordNotFoundError: true,
	Colorful:                  false,
})

//go:embed migrations/*.sql
var migrations embed.FS

// ConnectDatabase connects and applies the pending migrations.
func ConnectDatabase(config models.Config) (*gorm.DB, error) {
	dsn := connectionString(config)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true, Logger: gormLogger})
	if err != nil {
		return nil, fmt.Errorf("connecting to the database: %w", err)
	}

	if err := Migrate(context.Background(), db); err != nil {
		return nil, fmt.Errorf("migrating the database: %w", err)
	}

	return db, nil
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
		slog.Info("applied migration", "migration", result.Source.Path, "duration_ms", result.Duration.Milliseconds())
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
