---
name: release
description: Publish a new version of the social-network API. Reviews what changed since the last release, completes the [Unreleased] section of CHANGELOG.md, proposes the semantic version, and runs scripts/release.sh, which bumps the version, merges develop into main and pushes (Render deploys main, and GitHub Actions tests it, tags it and publishes the release). Use when the user asks to release, deploy to production, publish a version, cut a release or tag a version.
---

# Release

Releases go from `develop` (the working branch) to `main` (only released versions). Pushing to
`main` does two things:

- **Render deploys it** (the Docker image of the repository). On startup the API applies the
  pending migrations to the production database.
- `.github/workflows/release.yml` runs the checks of CI and publishes the GitHub release `vX.Y.Z`
  with the notes of that version from `CHANGELOG.md`.

The version is `info.version` of `internal/docs/openapi.yaml` (the version of the API, shown in
`/docs`).

## Steps

1. **Check the state.** Be on `develop`, with a clean working tree, in sync with `origin/develop`
   (`git status`, `git fetch`, `git log origin/develop..develop`). If not, tell the user what is
   pending and stop. CI must be green on the last commit of `develop`
   (`gh run list --branch develop --limit 1`).

2. **See what changed since the last release.** `git log --oneline origin/main..develop`
   (and `git describe --tags --abbrev=0` for the last tag, if any).

3. **Complete the changelog.** Compare those commits with the `## [Unreleased]` section of
   `CHANGELOG.md` and add what is missing, in English, in the Keep a Changelog groups
   (`Added`, `Changed`, `Fixed`, `Removed`). Describe changes for users of the API, not commit by
   commit. Commit it on `develop` and push it (`git push origin develop`).

4. **Check what the deploy needs.** Before publishing, tell the user what production needs:
   - new migrations since the last release (`git diff --stat origin/main..develop -- internal/db/migrations`):
     they run on startup, so recommend a backup of the database first;
   - new environment variables (`git diff origin/main..develop -- .env.example`), which must be
     set in the Environment tab of the service in Render before the deploy;
   - breaking changes for the client (social-network-client): the client that supports them
     must be deployed first.

5. **Propose the version** (semantic versioning, current version in `internal/docs/openapi.yaml`):
   - `major`: incompatible changes for clients (removed or renamed routes or fields, a different
     shape of a response, new required parameters);
   - `minor`: new features (routes, fields, options);
   - `patch`: only fixes.
   Tell the user the proposed version and why.

6. **Dry run.** `scripts/release.sh <major|minor|patch|X.Y.Z> --dry-run` and show the user the
   version and the notes that will be published.

7. **Ask for confirmation before publishing.** The release pushes to `main`, which deploys to
   production and publishes a GitHub release: it is outward facing and hard to undo. Do not run
   it without an explicit yes.

8. **Publish.** `scripts/release.sh <version>`. It updates `internal/docs/openapi.yaml` and
   `CHANGELOG.md`, runs `gofmt`, `go vet` and the tests (they need Docker; with
   `TESTCONTAINERS_RYUK_DISABLED=true` if the Ryuk image cannot be pulled), commits
   `release vX.Y.Z [skip ci]` on `develop` (the release workflow already tests that code), merges
   into `main` and pushes both branches.

9. **Follow the workflow** with `gh run watch` on the latest `release.yml` run, and report the
   result: the release URL (`gh release view vX.Y.Z --json url -q .url`) or the failing step.
   Remind the user to check the deploy in Render (its logs show `applied migration` and
   `listening`).

## If something fails

- Checks fail in `release.sh`: the files are restored and nothing is committed or pushed. Fix the
  problem on `develop` and start again.
- The workflow fails after the push: Render may have deployed already; tell the user. The tag is
  not created until the last step, so the release can be retried by fixing the problem on
  `develop` and merging it into `main` again with the same version (the workflow only publishes
  versions that have no tag yet).
- A deploy that breaks production: in Render, roll back to the previous deploy (Events →
  Rollback), then fix it on `develop`. Migrations are not rolled back by that.
- Never move or delete a published tag without asking the user.
