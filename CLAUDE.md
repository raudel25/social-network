# social-network

REST API of a social network written in Go (Gin + GORM + PostgreSQL). The web
client lives in a separate repository, included as the `client` submodule
(https://github.com/raudel25/social-network-client).

## Commands

```sh
cp .env.example .env             # local configuration (never commit .env)
docker compose up db             # PostgreSQL for local development
make dev                         # go run cmd/main.go -port 5000
go build ./... && go vet ./...   # must pass before every commit
go test -race ./...              # tests; needs Docker (PostgreSQL via testcontainers)
go test -short ./...             # only the tests that need no database
gofmt -l internal cmd            # must print nothing
golangci-lint run ./...          # must report 0 issues
```

CI (`.github/workflows/ci.yml`) runs all of these, `go mod tidy` and the
Docker build on every push (except `main`) and pull request. Docker Hub can be unreachable
from this machine: the tests use the local `postgres:16` image, and need
`TESTCONTAINERS_RYUK_DISABLED=true` when the Ryuk image cannot be pulled.

## Layout

```
cmd/main.go                 entry point: reads the configuration from env vars
internal/config/            router setup: routes, CORS, auth middleware per group
internal/controllers/       HTTP handlers; auth_middleware.go validates the JWT
internal/services/          business logic and database access
internal/models/            GORM models (*_model.go) and request/response DTOs (*_dto.go)
internal/db/                connection and migrations (goose, embedded SQL)
internal/db/migrations/     NNNNN_name.sql, applied in order on startup
internal/docs/              openapi.yaml (embedded), served in /openapi.yaml and /docs
internal/storage/           Storage for photos: Cloudinary (CLOUDINARY_URL) or ./uploads
internal/testdb/            starts PostgreSQL in Docker for the integration tests
internal/pkg/               ApiResponse[T] and Pagination[T]
```

## Configuration

All configuration comes from environment variables (see `.env.example`).
`.env` is optional and only meant for local development; in production
(Render) the variables are set in the service's Environment tab. The app
refuses to start without `SECRET_KEY` and a database (`CONNECTION_STRING` or
`DB_*`). Never commit secrets: no config files with credentials.

## Migrations

The schema lives in `internal/db/migrations`, never in the models: GORM's
`AutoMigrate` is not used. `db.ConnectDatabase` applies the pending migrations
on startup, each in a transaction, with goose.

- A change to the schema is a new file `NNNNN_description.sql` with
  `-- +goose Up` and `-- +goose Down` (and `StatementBegin`/`StatementEnd`
  around `DO` blocks). Never edit a migration that is in `main`: production
  already ran it.
- `00001_baseline.sql` is the schema that `AutoMigrate` created before
  (`testdata/automigrate_schema.sql`, a `pg_dump` of it); it does nothing on
  a database that already has it, like production.
- `internal/db/migrations_test.go` checks that the baseline equals that
  schema, that the migrations upgrade it with its data, and that every
  migration goes down and up again.

## Branches, CI and releases

- `develop` is the working branch and the default branch on GitHub (also in
  social-network-client). `main` only receives releases.
- Render deploys `main` automatically on every push, so never commit or push
  directly to `main`.
- `.github/workflows/ci.yml`: lint, tests and the Docker image, on every push
  (except `main`) and on every pull request. It is also called by the release
  workflow.
- `.github/workflows/release.yml`: on every push to `main`, if the version of
  the API (`info.version` in `internal/docs/openapi.yaml`) has no tag yet, it
  runs CI and publishes the GitHub release `vX.Y.Z` with the notes of that
  version from `CHANGELOG.md`.
- To release, use the `/release` skill (`.claude/skills/release/`) or
  `scripts/release.sh <major|minor|patch|X.Y.Z> [--dry-run]` from a clean
  `develop` in sync with origin. The script bumps the version, dates the
  changelog, runs the checks of CI, merges `develop` into `main` and pushes
  both. Always confirm with the user before running it without `--dry-run`:
  it deploys to production.
- Keep `## [Unreleased]` in `CHANGELOG.md` up to date as changes land: it
  becomes the release notes.

## Conventions

- Handlers behind `AuthMiddleware` read the user with `GetJWT(c)`; never
  check the token inside a handler.
- Every value that comes from a request goes to SQL as a parameter (`?`),
  never with `fmt.Sprintf`, including `ORDER BY` (`clause.Expr`).
- Services return `*pkg.ApiResponse[T]`; error messages are short sentences
  without a final period, e.g. `Profile not found`.
- Never ignore a database error: answer it with `errorResponse` (logs it and
  answers 500) and tell `gorm.ErrRecordNotFound` apart (404).
- Writes that touch more than one row go in `db.Transaction`; inside it,
  return `notFound`/`badRequest`/`conflict` for expected failures so the
  transaction rolls back and `singleResponse` answers with their status.
- Counters (`cant_*`) change only with `incrementCounter` (one atomic
  `UPDATE`), never by reading, incrementing and saving the row. Toggles
  (reactions, follows) lock the parent row with `FOR UPDATE` first.
- Lists of posts load their associations with `withPostPreloads` (one query
  per association, only the viewer's reactions and follows) and always have
  an `ORDER BY`. A list must run the same number of queries for any number
  of rows: `TestFeedQueriesDoNotGrowWithThePosts` shows how to check it.
- The feed is read with a cursor (`pkg.CursorPage`); the other lists, which
  do not change while they are read, with pages (`pkg.Pagination`).
- Log with `log/slog`, never `log` or `fmt.Print`. In a handler, attach the
  cause of a failure to the request (`c.Error(err)`, or return
  `pkg.NewInternalError(err)` from a service): `RequestLogger` logs it in the
  line of the request, with its id.
- `internal/docs/openapi.yaml` describes every route: a new or changed route,
  field or status goes there too. `internal/config/openapi_test.go` fails
  when a route is missing from it, and validates real requests and responses
  against it (`TestResponsesMatchTheSpec`, which must call every operation).
- Every change to the database gets an integration test in
  `internal/services`; concurrency bugs get a test that runs the calls at the
  same time (`concurrently`).
- Commit messages are short and lowercase, describing the change, without
  co-author trailers.
- Record user-visible changes under `## [Unreleased]` in `CHANGELOG.md`.
