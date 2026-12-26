# Quakebase

[![CI](https://github.com/PerryAlex-hub/quakebase/actions/workflows/ci.yml/badge.svg)](https://github.com/PerryAlex-hub/quakebase/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Shake your database change before real users do.**

A small migration can lock a table and freeze a live app. Quakebase runs your migration on a temporary Postgres while simulated users are querying it, then shows which requests got stuck, for how long, and which lock caused it. It also checks whether the migration lost or changed any data.

It never connects to your real database. It creates its own, uses it and deletes it.

> Status: early development. Flags and output may change.

## Try it

You need [Go 1.27 or newer](https://go.dev/dl/). You don't need Docker or Postgres.

```sh
go install github.com/PerryAlex-hub/quakebase/cmd/quakebase@latest
quakebase demo
```

The demo adds an index to a table with 1.5 million users while 50 people use the app:

```text
Migration ran for 2.07s with 50 users active.

QUERY          NORMAL (P95)   SLOWEST DURING   REQUESTS   FAILED
login          1.3ms          2.06s            55         0
view profile   0.7ms          5.6ms            61         0

Most users stuck behind a table lock at once: 50
The migration held ShareLock on "users", which blocks writes.
```

Every login waited for the index to finish. Now run the safe version, which uses `CREATE INDEX CONCURRENTLY`:

```sh
quakebase demo --safe
```

```text
Migration ran for 2.43s with 50 users active.

QUERY          NORMAL (P95)   SLOWEST DURING   REQUESTS   FAILED
login          1.4ms          5.5ms            1198       0
view profile   0.7ms          3.5ms            1188       0

Most users stuck behind a table lock at once: 0
```

### Catch damaged data

Some migrations finish without an error and still ruin data. This one shortens a column to save space:

```sh
quakebase demo --lossy
```

```text
Data check: compared 1500000 rows (tables: 1).

FAIL
  - "view profile" took up to 2.42s. Your limit is 500.0ms.
  - "login" took up to 2.42s. Your limit is 500.0ms.
  - users.country: changed 600000 values, such as "Brazil" to "Brazi".
```

These are results from one machine. Yours will differ.

## Test your own migration

```sh
quakebase run --setup schema.sql --migration change.sql --traffic traffic.sql
```

| File | What goes in it |
|---|---|
| `schema.sql` | Your tables, plus enough fake data to be realistic |
| `change.sql` | The migration you want to test |
| `traffic.sql` | The queries your users send, each with a name |

A traffic file looks like this:

```sql
-- name: login
UPDATE users SET last_login = now() WHERE id = 1;

-- name: view profile
SELECT * FROM users WHERE id = 1;
```

See [`examples`](examples) for the files the demo uses.

### Useful flags

| Flag | Default | Meaning |
|---|---|---|
| `--users` | `50` | Users sending queries at the same time |
| `--timeout` | `5s` | How long a user waits before giving up |
| `--max-freeze` | `500ms` | Longest acceptable request during the migration |
| `--max-connections` | `100` | Database connection limit |
| `--transaction` | off | Run the whole migration in one transaction, as some migration tools do |
| `--allow` | none | A table or `table.column` that is meant to change. Repeat it for more |
| `--skip-data` | off | Skip the check for lost or changed data |
| `--docker` | off | Run the temporary Postgres in Docker |
| `--cpus`, `--memory` | none | Limit the temporary Postgres (needs `--docker`) |

Run `quakebase run --help` for the full list.

### Exit codes

`0` means it passed, `1` means it found problems, and `2` means the test could not run. A CI job can use these to block a pull request.

## How it works

1. **Sandbox:** starts a temporary Postgres 16 that only your machine can reach. The first run downloads it from Maven Central and keeps the program (about 75 MB) in your user cache folder. Test data is always deleted.
2. **Data check:** copies the database, saves every value, runs your change on the quiet copy and compares. It follows renamed tables and columns.
3. **Traffic:** opens one connection per simulated user, and each user keeps sending random queries from your file.
4. **Migration:** runs your change in the middle of that traffic.
5. **Watcher:** checks Postgres about every 50ms for waiting users and the locks held by the migration.
6. **Report:** compares requests before and during the migration.

## Limits

- Results are estimates. Your real server has different hardware, data and traffic.
- A lock held for less than about 50ms can be missed, although slow requests are still counted.
- The data check compares every row only in tables with a primary key. Other tables only get a row count. Values that were `NULL` before are ignored, so filling them in is fine.
- Your migration runs twice, on two databases in one Postgres. Commands that affect the whole server, such as `CREATE ROLE`, fail the second time unless you use `--skip-data`.
- Only Postgres 16 is supported for now.
- The default sandbox can't run as root. Use a normal user or `--docker`.
- Only run SQL files you trust. They run with full rights inside the temporary database.

## Roadmap

- [x] Run a migration under traffic and report freezes
- [x] Check for lost or changed data
- [ ] Run queries from the old version of an app against the new schema
- [ ] Stop a migration halfway and check what it leaves behind
- [ ] Find double actions, such as one payment going through twice
- [ ] GitHub Action that comments on pull requests
- [ ] Replay page with a timeline

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security problems through [SECURITY.md](SECURITY.md).

## Licence

[MIT](LICENSE)
