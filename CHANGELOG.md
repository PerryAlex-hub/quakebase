# Changelog

This project follows [Semantic Versioning](https://semver.org).

## [0.1.0] - 2026-12-26

### Added

- `quakebase demo` and `quakebase run`, which run a migration under simulated traffic.
- Report of slow requests, failed requests and table locks, with exit codes for CI.
- Check for lost rows, lost columns and changed values, with `--allow` for changes you expect.
- Check that old and new versions of an app work with the change, with advice on what to release first.
- Check that a migration is safe to run again if it stops halfway.
- GitHub Action that tests new migrations in a pull request and comments the result.
- `--replay` saves a page that plays the test back, with a timeline of every request.
- `--summary` for a Markdown report, and `--setup` can be repeated.
- `quakebase double` runs an action twice, in many orders, and finds double payments and similar bugs.
- `--setup-transaction` runs each setup file in its own transaction, so a project's own migration history can build the database.
- `quakebase double --other` runs two different actions together and checks that the result matches doing one after the other.
- `--image` to choose the Docker image, for extensions such as pgvector.
- Queries that already failed before the migration no longer count against it.
- Temporary Postgres that needs no Docker, and an optional Docker mode with CPU and memory limits.

[0.1.0]: https://github.com/PerryAlex-hub/quakebase/releases/tag/v0.1.0
