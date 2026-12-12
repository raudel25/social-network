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

### Fixed

- SQL injection in the profile search: the search text is now a query
  parameter.
- A token with a valid signature but malformed claims returned a panic
  instead of `401`.
- The JWT claims were printed in the logs on every request.

### Removed

- `config.json`, which was not read by the app.
