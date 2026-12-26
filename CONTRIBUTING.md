# Contributing

Thanks for helping. Small, focused changes are the easiest to review.

## Set up

You need Go 1.27 or newer. Docker is optional.

```sh
git clone https://github.com/PerryAlex-hub/quakebase
cd quakebase
go test -short ./...
go test ./...
```

`-short` skips the tests that start Postgres. To run those in Docker instead, set `QUAKEBASE_TEST_DOCKER=1`.

To change the replay page, you also need Node 22.18 or newer:

```sh
cd web/replay
npm ci
npm run check
npm test
npm run build
```

The build writes `internal/replay/page.html`. Commit that file too, so people can install Quakebase without Node.

## Branches

1. Create a branch from `dev`, such as `feat/replay-page` or `fix/lock-names`.
2. Open a pull request into `dev`.
3. `dev` is merged into `main` for a release.

## Before you open a pull request

- Run `gofmt -w .`, `go vet ./...` and `go test ./...`.
- Add a test for any behaviour you change.
- Add a line to `CHANGELOG.md` if users will notice the change.
- Avoid code comments unless they are truly needed, and keep them to one short sentence.

## Project layout

| Folder | Job |
|---|---|
| `cmd/quakebase` | Reads commands and flags |
| `action.yml`, `action` | GitHub Action |
| `internal/quake` | Runs the steps in order |
| `internal/sandbox` | Starts and deletes the temporary Postgres |
| `internal/traffic` | Simulates users |
| `internal/migration` | Splits and runs SQL |
| `internal/compat` | Checks old and new app versions |
| `internal/datacheck` | Finds lost or changed data |
| `internal/double` | Runs one action twice in different orders |
| `internal/halfway` | Stops the migration at different points |
| `internal/watch` | Watches locks |
| `internal/report` | Works out and prints the result |
| `internal/replay` | Puts the recorded data into the replay page |
| `web/replay` | The replay page, in TypeScript |
