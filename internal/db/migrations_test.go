package db

import (
	"context"
	"flag"
	"log"
	"net/url"
	"os"
	"strings"
	"testing"

	"social-network-api/internal/testdb"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// serverDSN connects to the PostgreSQL started for the package; each test
// creates its own database in it. It is empty with -short.
var serverDSN string

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}

	dsn, stop, err := testdb.Start(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	serverDSN = dsn

	code := m.Run()

	stop()
	os.Exit(code)
}

func open(t *testing.T, dsn string) *gorm.DB {
	t.Helper()

	// The simple protocol runs files with several statements
	gormDB, err := gorm.Open(postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true}),
		&gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := gormDB.DB(); err == nil {
			sqlDB.Close() //nolint:errcheck // the test is over
		}
	})

	return gormDB
}

// newDatabase creates an empty database named after the test and suffix.
func newDatabase(t *testing.T, suffix string) string {
	t.Helper()
	if serverDSN == "" {
		t.Skip("needs PostgreSQL in Docker; run without -short")
	}

	name := strings.ToLower(t.Name() + "_" + suffix)
	admin := open(t, serverDSN)
	for _, statement := range []string{"DROP DATABASE IF EXISTS " + name, "CREATE DATABASE " + name} {
		if err := admin.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}

	dsn, err := url.Parse(serverDSN)
	if err != nil {
		t.Fatal(err)
	}
	dsn.Path = "/" + name
	return dsn.String()
}

// loadAutoMigrateSchema builds the schema that production has (see
// testdata/automigrate_schema.sql) in its own connection, since the dump
// empties the search_path of the session.
func loadAutoMigrateSchema(t *testing.T, dsn string) {
	t.Helper()

	schema, err := os.ReadFile("testdata/automigrate_schema.sql")
	if err != nil {
		t.Fatal(err)
	}

	conn := open(t, dsn)
	if err := conn.Exec(string(schema)).Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := conn.DB()
	sqlDB.Close() //nolint:errcheck // only used to load the schema
}

func exec(t *testing.T, gormDB *gorm.DB, statements ...string) {
	t.Helper()

	for _, statement := range statements {
		if err := gormDB.Exec(statement).Error; err != nil {
			t.Fatalf("%s: %s", statement, err)
		}
	}
}

func version(t *testing.T, gormDB *gorm.DB) int64 {
	t.Helper()

	provider, err := newProvider(gormDB)
	if err != nil {
		t.Fatal(err)
	}
	current, err := provider.GetDBVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	sources := provider.ListSources()
	if latest := sources[len(sources)-1].Version; current != latest {
		t.Fatalf("expected version %d, got %d", latest, current)
	}

	return current
}

func seenPostsReference(t *testing.T, gormDB *gorm.DB) string {
	t.Helper()

	var table string
	err := gormDB.Raw("SELECT confrelid::regclass::text FROM pg_constraint WHERE conname = 'fk_seen_posts_profile'").
		Scan(&table).Error
	if err != nil {
		t.Fatal(err)
	}

	return table
}

// schema describes the columns, constraints and indexes of the tables of the
// app, to compare two databases.
func schema(t *testing.T, gormDB *gorm.DB) []string {
	t.Helper()

	var rows []string
	err := gormDB.Raw(`
		SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || is_nullable
			|| ' ' || coalesce(column_default, '')
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
		UNION ALL
		SELECT 'constraint ' || conrelid::regclass::text || ' ' || conname || ' ' || pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE connamespace = 'public'::regnamespace AND conrelid::regclass::text <> 'goose_db_version'
		UNION ALL
		SELECT 'index ' || indexdef
		FROM pg_indexes
		WHERE schemaname = 'public' AND tablename <> 'goose_db_version'
		ORDER BY 1`).Scan(&rows).Error
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

func TestBaselineIsTheAutoMigrateSchema(t *testing.T) {
	autoMigrate := newDatabase(t, "automigrate")
	loadAutoMigrateSchema(t, autoMigrate)

	baseline := open(t, newDatabase(t, "baseline"))
	provider, err := newProvider(baseline)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(context.Background(), 1); err != nil {
		t.Fatal(err)
	}

	got, want := schema(t, baseline), schema(t, open(t, autoMigrate))
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("00001_baseline.sql differs from the AutoMigrate schema.\ngot:\n%s\n\nwant:\n%s",
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestMigrationsOnANewDatabase(t *testing.T) {
	gormDB := open(t, newDatabase(t, "db"))
	if err := Migrate(context.Background(), gormDB); err != nil {
		t.Fatal(err)
	}

	version(t, gormDB)
	if table := seenPostsReference(t, gormDB); table != "profiles" {
		t.Fatalf("seen_posts.profile_id references %s", table)
	}
	exec(t, gormDB, "SELECT levenshtein('alice', 'alce')")
}

func TestMigrationsUpgradeTheAutoMigrateDatabase(t *testing.T) {
	dsn := newDatabase(t, "db")
	loadAutoMigrateSchema(t, dsn)

	gormDB := open(t, dsn)
	// Profile ids that differ from the ids of their users, which the old
	// foreign key of seen_posts did not allow
	exec(t, gormDB,
		"INSERT INTO users (id, username) VALUES (1, 'alice'), (2, 'bob')",
		"INSERT INTO profiles (id, user_id, name) VALUES (1, 1, 'alice'), (10, 2, 'bob')",
		"INSERT INTO posts (id, profile_id) VALUES (1, 1)",
		"INSERT INTO seen_posts (profile_id, post_id) VALUES (1, 1)",
	)

	if err := Migrate(context.Background(), gormDB); err != nil {
		t.Fatal(err)
	}

	version(t, gormDB)
	if table := seenPostsReference(t, gormDB); table != "profiles" {
		t.Fatalf("seen_posts.profile_id references %s", table)
	}
	exec(t, gormDB, "INSERT INTO seen_posts (profile_id, post_id) VALUES (10, 1)")

	var seen int64
	if err := gormDB.Table("seen_posts").Count(&seen).Error; err != nil {
		t.Fatal(err)
	}
	if seen != 2 {
		t.Fatalf("expected the 2 seen posts, got %d", seen)
	}
}

func TestMigrationsGoDownAndUpAgain(t *testing.T) {
	gormDB := open(t, newDatabase(t, "db"))
	ctx := context.Background()

	if err := Migrate(ctx, gormDB); err != nil {
		t.Fatal(err)
	}
	provider, err := newProvider(gormDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, gormDB); err != nil {
		t.Fatal(err)
	}

	version(t, gormDB)
}
