# Changelog

All notable changes to this project are documented here. The format is based
on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

## [1.0.0] - 2026-12-12

### Added

- OpenAPI description of the API in `GET /openapi.yaml`, and Swagger UI in
  `GET /docs` to read it and try every route with a token.
- Versioned releases: each one is a GitHub release with its notes from this
  changelog, and its version is the one of the API in `/docs`.
- Photos are saved in Cloudinary when `CLOUDINARY_URL` is set (in
  `./uploads` otherwise, for development): the disk of the container was lost
  on every deploy. `GET /photo/:id` redirects to them; photos saved before
  on the disk are still served from it.
- Logs are JSON lines with `log/slog` (`LOG_FORMAT=text` for readable
  ones): one line per request with its id (`X-Request-ID`), route, status,
  duration and user, and the cause of a `500` or a panic in it. Queries
  slower than 200 ms are logged.

### Changed

- The feed (`GET /post`) is read with a cursor: `?limit=10&cursor=<id>`
  answers `{ rows, nextCursor }` (`null` on the last page) instead of
  `page`/`totalPages`, so posts published while scrolling never shift or
  repeat a page. It has the viewer's own posts and those of the profiles they
  follow, newest first.
  Requires the client with cursor support (social-network-client).
- Authentication is a middleware on the route groups instead of a check in
  every handler. The `Authorization` header accepts `Bearer <token>` as well
  as the bare token.
- The configuration comes only from environment variables: `.env` is
  optional, `PORT` overrides the `-port` flag, and the app refuses to start
  without `SECRET_KEY` or a database. The `-env` flag was removed.
- CORS only allows the origins in `CORS_ORIGINS` (comma separated); every
  origin when it is not set.
- The schema is managed with versioned migrations (goose, embedded in the
  binary) instead of GORM's `AutoMigrate`; they run on startup. The first one
  is the existing schema, so production keeps its data.
- The Docker image is built in two stages: a static binary on distroless,
  without shell or compiler, as a user without privileges (26.6 MB).
  `docker-compose.yml` runs it with the variables of `.env`.

### Fixed

- Reloading the feed, or opening it in another tab, showed it empty: it left
  out every post it had delivered before. Reading the feed no longer changes
  it.
- Unfollowed profiles kept appearing in the feed, and so did deleted posts.
- The feed had no order, so its pages could repeat or skip posts; the posts
  of a profile and the reposts of a post had no order either (now newest
  first).
- Reposts in the feed came without the original post.
- The feed ran two queries per post and computed the previous page again on
  every request; every list loaded all the reactions and follows of its
  posts. Lists now run a fixed number of queries and only load the viewer's
  reaction and follow.
- Indexes for the feed, follows, reactions, messages and seen posts.
- The foreign key of `seen_posts.profile_id` referenced `users` instead of
  `profiles`.
- SQL injection in the profile search: the search text is now a query
  parameter.
- A token with a valid signature but malformed claims returned a panic
  instead of `401`.
- The JWT claims were printed in the logs on every request.
- Login answered `404` for unknown users and `401` for wrong passwords, and
  faster for unknown users, so it told which users exist. Both are now `401`
  and take the same time.
- Concurrent reactions, messages and reposts lost increments of their
  counters; concurrent toggles could create a reaction or a follow twice.
- Reposts, messages, reactions, follows and registrations are transactions:
  a failure leaves nothing half written.
- Database errors were ignored and answered as success or as `404`; they are
  now `500` (and logged).
- The profile search failed on a new database: the `fuzzystrmatch`
  extension is created on startup.
- Following yourself is `400`.
- Page sizes above 100 are `400`; a limit of `0` divided by zero.
- Photo uploads accept only JPEG, PNG, GIF and WebP images (checked by their
  content) of up to 5 MB: `415` and `413` otherwise.

### Removed

- `config.json`, which was not read by the app.
