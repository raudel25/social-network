# Changelog

All notable changes to this project are documented here. The format is based
on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Changed

- Authentication is a middleware on the route groups instead of a check in
  every handler. The `Authorization` header accepts `Bearer <token>` as well
  as the bare token.
- The configuration comes only from environment variables: `.env` is
  optional, `PORT` overrides the `-port` flag, and the app refuses to start
  without `SECRET_KEY` or a database. The `-env` flag was removed.
- CORS only allows the origins in `CORS_ORIGINS` (comma separated); every
  origin when it is not set.

### Fixed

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
