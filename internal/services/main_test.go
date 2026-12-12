package services

import (
	"context"
	"flag"
	"log"
	"os"
	"testing"

	"social-network-api/internal/db"
	"social-network-api/internal/models"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"gorm.io/gorm"
)

// testDB is a real PostgreSQL started once for the package. It is nil with
// -short, and the tests that need it are skipped.
var testDB *gorm.DB

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}

	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:16",
		postgres.WithDatabase("social_network"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Fatalf("starting postgres (is Docker running? use -short to skip): %s", err)
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	testDB = db.ConnectDatabase(models.Config{ConnectionString: dsn})

	code := m.Run()

	if err := testcontainers.TerminateContainer(container); err != nil {
		log.Printf("terminating postgres: %s", err)
	}
	os.Exit(code)
}

// setupDB returns the test database, empty.
func setupDB(t *testing.T) *gorm.DB {
	t.Helper()
	if testDB == nil {
		t.Skip("needs PostgreSQL in Docker; run without -short")
	}

	err := testDB.Exec("TRUNCATE users, profiles, photos, follows, posts, messages, reactions, seen_posts RESTART IDENTITY CASCADE").Error
	if err != nil {
		t.Fatal(err)
	}

	return testDB
}

// createProfile inserts a user and its profile directly, skipping bcrypt so
// tests that do not log in stay fast.
func createProfile(t *testing.T, gormDB *gorm.DB, username string) *models.JWTDto {
	t.Helper()

	user := models.User{Username: username, Email: username + "@example.com", Password: "-"}
	if err := gormDB.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	profile := models.Profile{UserID: user.ID, Name: username}
	if err := gormDB.Create(&profile).Error; err != nil {
		t.Fatal(err)
	}

	return &models.JWTDto{ID: profile.ID, Username: username}
}

func createPost(t *testing.T, gormDB *gorm.DB, author *models.JWTDto) uint {
	t.Helper()

	post := models.Post{ProfileID: author.ID}
	if err := gormDB.Create(&post).Error; err != nil {
		t.Fatal(err)
	}

	return post.ID
}

func reloadPost(t *testing.T, gormDB *gorm.DB, id uint) models.Post {
	t.Helper()

	var post models.Post
	if err := gormDB.First(&post, id).Error; err != nil {
		t.Fatal(err)
	}

	return post
}

func count(t *testing.T, gormDB *gorm.DB, model interface{}, query string, args ...interface{}) int64 {
	t.Helper()

	var n int64
	if err := gormDB.Model(model).Where(query, args...).Count(&n).Error; err != nil {
		t.Fatal(err)
	}

	return n
}
