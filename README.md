# Social Network API

[![CI](https://github.com/raudel25/social-network/actions/workflows/ci.yml/badge.svg?branch=develop)](https://github.com/raudel25/social-network/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/go-1.26-00ADD8)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

The REST API of a small social network: profiles, follows, posts with rich
text and photos, reposts, comments, reactions, a personal feed and fuzzy
profile search. Written in Go with Gin, GORM and PostgreSQL.

The React client lives in
[social-network-client](https://github.com/raudel25/social-network-client).

The features are the usual ones; this README is mostly about how they are
built: a feed that pages correctly while it changes, counters that stay right
under concurrent requests, migrations that adopted a schema already in
production, and tests that run against a real PostgreSQL.

## Architecture

```mermaid
flowchart LR
    client[React client] -->|JSON over HTTP| gin

    subgraph api[Go API]
        gin[Gin router<br/>CORS] --> auth[AuthMiddleware<br/>JWT]
        auth --> controllers[Controllers<br/>parse and validate the request]
        controllers --> services[Services<br/>business rules, transactions]
        services --> gorm[GORM]
    end

    gorm --> pg[(PostgreSQL)]
    migrations[goose migrations<br/>embedded SQL] -->|on startup| pg
```

- **Controllers** (`internal/controllers`) only read the request: path and
  query parameters, the body, the user that `AuthMiddleware` put in the
  context. They never touch the database.
- **Services** (`internal/services`) hold the rules and the queries, and
  return `ApiResponse[T]`, which becomes `{ "ok", "message", "data" }`.
- **Migrations** (`internal/db/migrations`) own the schema; the models only
  map rows.

## Design decisions

### The feed: a cursor, not pages

`GET /post` returns the viewer's own posts and those of the profiles they
follow, newest first.

Paging it with `LIMIT/OFFSET` breaks while the user scrolls: a post published
between page 1 and page 2 shifts every row down, so page 2 repeats the last
post of page 1. The feed is read with a cursor instead, the id of the last
post of the previous page:

```
GET /post?limit=10              → { "rows": [...], "nextCursor": 812 }
GET /post?limit=10&cursor=812   → { "rows": [...], "nextCursor": 790 }
GET /post?limit=10&cursor=790   → { "rows": [...], "nextCursor": null }
```

```sql
SELECT * FROM posts
WHERE (posts.profile_id = $viewer OR EXISTS (SELECT 1 FROM follows ...))
  AND posts.id < $cursor
ORDER BY posts.id DESC
LIMIT $limit + 1          -- the extra row tells whether there is a next page
```

New posts never move a page that is being read; they show up the next time
the feed is loaded. There is no `COUNT(*)` either, which an infinite list
does not need.

Reading the feed does not change it. It used to leave out the posts it had
already delivered, which made a reload, a second tab or the back button show
an empty feed; with the cursor there are no repeats to avoid while scrolling,
so the filter only hid posts. The `seen_posts` table is no longer written.
Lists that do not change while they are read (the posts of a profile, the
followers of a profile) keep regular pages, which give the client a total.

### A fixed number of queries per page

A page of posts needs their authors, the original of each repost, and
whether the viewer reacted to each post and follows each author.
`withPostPreloads` loads each of these with one query for the whole page, and
only the viewer's reaction and follow, not every reaction of a popular post.
`TestFeedQueriesDoNotGrowWithThePosts` counts the SQL statements of a page of
3 posts and of 30 and requires the same number; with one query per post
added back it fails with 12 against 66.

### Counters that do not lose updates

Posts keep counters (`cant_reactions`, `cant_messages`, `cant_re_posts`).
Reading the post, adding one and saving it loses increments when two requests
interleave: in the test that sends 20 comments at once, that version counted
2. Counters change with a single statement instead:

```sql
UPDATE posts SET cant_messages = cant_messages + 1 WHERE id = $1
```

Toggles (react/unreact, follow/unfollow) are a read followed by an insert or
a delete, which an atomic update cannot cover: two concurrent toggles both
read "not following" and both insert. They lock the parent row first
(`SELECT ... FOR UPDATE`), so toggles of the same post or profile run one
after the other. Without the lock, 11 concurrent follow toggles left 3 to 5
follow rows instead of 1.

Every write that touches more than one row (a repost and its counter, a user
and its profile) runs in a transaction. Expected failures (`not found`,
`conflict`) are returned from inside it as typed errors, so the transaction
rolls back and the client gets the right status; any other database error is
logged and answered with a `500` that does not leak it.

### Security

- **Every value from a request reaches SQL as a parameter**, including the
  `ORDER BY` of the fuzzy search (`levenshtein`). A test searches for
  `'; DROP TABLE users; --` and checks that it is just text.
- **Authentication is a middleware** on the route groups; handlers read the
  user from the context and cannot forget the check. Tokens with a valid
  signature but malformed claims are a `401`, not a panic.
- **Login does not reveal which users exist**: an unknown user and a wrong
  password both answer `401`, and both take the time of a bcrypt comparison
  (an unknown user is compared against a dummy hash of the same cost).
- **Uploads** must be JPEG, PNG, GIF or WebP, detected from their content,
  not their name, and at most 5 MB.

### Photos in Cloudinary

A container's disk is lost on every deploy, so photos go to
[Cloudinary](https://cloudinary.com) through a `Storage` interface, with the
local disk as the implementation for development. The upload is a signed
request to Cloudinary's API, about 60 lines of plain HTTP instead of its SDK;
the signature is tested against the example of Cloudinary's documentation.
`GET /photo/:id` keeps its contract and redirects to the CDN, so the client
did not change.
- **Configuration comes from the environment**; the app refuses to start
  without a secret key, and CORS only allows the origins in `CORS_ORIGINS`.

### Migrations that adopted a production schema

The schema was first created by GORM's `AutoMigrate`, which cannot rename,
drop or fix anything, and had already put a wrong foreign key in production
(`seen_posts.profile_id` referenced `users`). It is now managed with
versioned SQL migrations ([goose](https://github.com/pressly/goose)), embedded
in the binary and applied on startup, each one in a transaction.

The first migration is the schema that `AutoMigrate` had created, taken with
`pg_dump` from a database built by the previous version. It does nothing on a
database that already has it, so production keeps its data, and the next
migrations add the indexes of the feed and fix the foreign key. The tests
check that:

- the first migration builds exactly the `AutoMigrate` schema (columns,
  constraints and indexes compared from the PostgreSQL catalog);
- a database with that schema and data is upgraded without losing it;
- every migration goes down and up again.

### Logs

Logs are JSON lines (`log/slog`), one per request with its id, route,
status, duration and user:

```json
{"level":"INFO","msg":"request","request_id":"demo-1","method":"GET","path":"/post","status":401,"duration_ms":0,"ip":"::1"}
```

The id comes from `X-Request-ID` or is generated, and is returned in that
header so a client can report it. A `500` tells the client nothing; its
cause (the database error, or a panic with its stack) goes in the line of
its request instead. Paths are logged without their query string, which may
carry tokens, and queries slower than 200 ms are logged too.

## Testing

```sh
go test -race ./...     # everything; starts PostgreSQL in Docker
go test -short ./...    # only the tests that need no database
```

The integration tests run against a real PostgreSQL started with
[testcontainers](https://golang.testcontainers.org/), not a mock or SQLite:
row locks, `levenshtein`, constraints and migrations behave as in
production. Concurrency bugs have tests that send the requests at the same
time, with the race detector on.

Each of these tests was checked by breaking the code on purpose (the atomic
counter, the row lock, the preloads, the baseline migration) and watching it
fail, so it guards what it claims to guard.

The OpenAPI description is tested against the code, so it cannot fall
behind: one test requires every route of the router to be in it and every
operation in it to exist, and another calls every operation against the real
database and validates each request and response against its schemas
([kin-openapi](https://github.com/getkin/kin-openapi)). Renaming a JSON field
or returning `null` where the description says otherwise fails it.

CI (GitHub Actions) runs `gofmt`, `go mod tidy`, `golangci-lint`, the tests
with `-race`, and builds the Docker image and checks that it starts, on every
push and pull request.

## API

The full description is in OpenAPI ([`internal/docs/openapi.yaml`](internal/docs/openapi.yaml)),
with Swagger UI in `GET /docs` to try every route. Every response is
`{ "ok": bool, "message": string, "data"?: T }`. All routes but login,
register and reading a photo need `Authorization: Bearer <token>`.

| Method | Route | Description |
|---|---|---|
| `POST` | `/auth/register` | Create a user and its profile; returns a token |
| `POST` | `/auth/login` | Log in with username or email; returns a token |
| `POST` | `/auth/renew` | Renew the token |
| `GET` | `/post?limit&cursor` | The feed (cursor) |
| `POST` | `/post` | Publish a post, or repost with `rePostId` |
| `GET` | `/post/:id` | A post with its comments |
| `GET` | `/post/user/:username?page&limit` | The posts of a profile |
| `GET` | `/post/rePost/:id?page&limit` | The reposts of a post |
| `POST` | `/post/message/:id` | Comment on a post |
| `POST` | `/post/reaction/:id` | React to a post, or undo it |
| `GET` | `/profile?page&limit` | Suggested profiles: followed by those you follow |
| `GET` | `/profile/search?search&page&limit` | Fuzzy search by username or name |
| `GET` | `/profile/user/:username` | A profile |
| `GET` | `/profile/followed/:username?page&limit` | Its followers |
| `GET` | `/profile/follower/:username?page&limit` | The profiles it follows |
| `GET` | `/profile/reactions/:id?page&limit` | The profiles that reacted to a post |
| `PUT` | `/profile` | Edit your profile |
| `POST` | `/profile/followUnFollow/:id` | Follow a profile, or unfollow it |
| `POST` | `/photo/upload` | Upload a photo (multipart `file`); returns its id |
| `GET` | `/photo/:id` | A photo |

## Running it

Requirements: Go 1.26 and Docker.

```sh
cp .env.example .env            # and fill in SECRET_KEY and the database
docker compose up db            # PostgreSQL
make dev                        # the API on :5000, migrating the database
```

Or everything in Docker: `docker compose up`.

| Variable | |
|---|---|
| `CONNECTION_STRING` | PostgreSQL connection string; or `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME` |
| `SECRET_KEY` | Signs the JWTs. Required: `openssl rand -base64 48` |
| `CORS_ORIGINS` | Allowed origins, comma separated; every origin if empty |
| `CLOUDINARY_URL` | `cloudinary://<api_key>:<api_secret>@<cloud_name>`; photos go to `./uploads` if empty |
| `LOG_FORMAT` | `text` for readable logs; JSON lines otherwise |
| `PORT` | Port to listen on (default `5000`, or the `-port` flag) |

## Deployment

The image is built in two stages: a static binary copied onto distroless,
with no shell or compiler, running as a user without privileges (26.6 MB). It
runs on [Render](https://render.com), which deploys `main`; `develop` is the
working branch. A release (`scripts/release.sh`) bumps the version, merges
`develop` into `main` and pushes it: Render deploys it, and GitHub Actions
runs CI again and publishes the GitHub release with its notes from
[`CHANGELOG.md`](CHANGELOG.md).

## Project layout

```
cmd/main.go               entry point: configuration from the environment
internal/config/          routes, CORS and which groups need a token
internal/controllers/     HTTP handlers and AuthMiddleware
internal/services/        business rules, queries and transactions
internal/models/          GORM models and request/response DTOs
internal/db/              connection and migrations (internal/db/migrations)
internal/pkg/             ApiResponse, Pagination and CursorPage
internal/docs/            openapi.yaml and Swagger UI in /docs
internal/storage/         where photos are saved: Cloudinary or the local disk
internal/testdb/          PostgreSQL in Docker for the integration tests
```

## Known limitations

- There is no rate limiting on login or registration.

## License

[MIT](LICENSE)
