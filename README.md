# Quakebase

[![CI](https://github.com/PerryAlex-hub/quakebase/actions/workflows/ci.yml/badge.svg)](https://github.com/PerryAlex-hub/quakebase/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Shake your database change before real users do.**

A small migration can lock a table and freeze a live app. Quakebase runs your migration on a temporary Postgres while simulated users are querying it, then shows which requests got stuck, for how long, and which lock caused it.

It never connects to your real database. It creates its own, uses it and deletes it.

![Replay of a migration that locked out all 50 users](docs/replay.png)

> Status: early development. Flags and output may change.

## Contents

- [What it checks](#what-it-checks)
- [Install](#install)
- [Quick start](#quick-start)
- [Test your own migration](#test-your-own-migration)
- [Test actions that run at the same time](#test-actions-that-run-at-the-same-time)
- [Test every pull request](#test-every-pull-request)
- [More demos](#more-demos)
- [Reference](#reference)
- [How it works](#how-it-works)
- [Limits](#limits)
- [Tested on real projects](#tested-on-real-projects)
- [Contributing](#contributing)
- [Licence](#licence)

## What it checks

| Question | Command |
|---|---|
| Does the migration freeze the app, and which lock causes it? | `quakebase run` |
| Does it lose or change data? | `quakebase run` |
| Do the old and new versions of the app both work with it? | `quakebase run` |
| Is it safe to run again if it stops halfway? | `quakebase run` |
| What happens when someone taps "Pay" twice? | `quakebase double` |
| Do two different actions clash when they happen together? | `quakebase double --other` |

## Install

You need [Go 1.27 or newer](https://go.dev/dl/). You don't need Docker or Postgres.

```sh
go install github.com/PerryAlex-hub/quakebase/cmd/quakebase@latest
```

If your terminal can't find `quakebase` afterwards, add Go's `bin` folder to your `PATH`. It is the `bin` folder inside the path that `go env GOPATH` prints.

The first run downloads Postgres and keeps it in your user cache folder (about 75 MB).

## Quick start

```sh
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

Every login waited for the index to finish. Now run the safe version, which uses `CREATE INDEX CONCURRENTLY` and first removes any broken index from an earlier try:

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

These are results from one machine. Yours will differ.

To see it happen, save a page that plays the test back and open it in your browser:

```sh
quakebase demo --replay replay.html
```

You can pause, slow it down and drag through time to see who got stuck behind which lock. It is one file that works offline, so you can send it to a teammate. It contains your query names, table names and error messages, plus example values if data changed.

## Test your own migration

```sh
quakebase run --setup schema.sql --migration change.sql --traffic traffic.sql
```

| File | What goes in it |
|---|---|
| `schema.sql` | Your tables, plus enough fake data to be realistic. Repeat `--setup` to use several files |
| `change.sql` | The migration you want to test |
| `traffic.sql` | The queries your users send, each with a name |

A traffic file looks like this:

```sql
-- name: login
UPDATE users SET last_login = now() WHERE id = 1;

-- name: view profile
SELECT * FROM users WHERE id = 1;
```

If the next version of your app sends different queries, put them in a second file and add `--new-traffic new.sql`. Quakebase then tells you whether to run the migration or release the app first.

The [`examples`](examples) folder has the files the demos use.

## Test actions that run at the same time

### One action, twice

People tap "Pay" twice, and apps retry when the connection drops. `quakebase double` runs one action twice and checks that the result matches doing it once:

```sh
quakebase double demo
```

```text
Tap again later: safe
Tap twice at the same moment: not safe
Connection drops, then tap again: not safe

FAIL
  - Tap twice at the same moment: payments has 2 rows instead of 1, wallets.balance is 40 instead of 70.
      1. Tap 1: SELECT 1 FROM orders WHERE id = 1 AND status = 'unpaid'
      2. Tap 2: SELECT 1 FROM orders WHERE id = 1 AND status = 'unpaid'
      3. Tap 2: UPDATE wallets SET balance = balance - 30 WHERE user_id = 1
      ...
```

Run `quakebase double demo --safe` to see the fixed version. To test your own action, write the SQL your app runs, in order:

```sql
-- stop if: no rows
SELECT 1 FROM orders WHERE id = 1 AND status = 'unpaid';

UPDATE wallets SET balance = balance - 30 WHERE user_id = 1;

UPDATE orders SET status = 'paid' WHERE id = 1;
```

```sh
quakebase double --setup schema.sql --action pay.sql
```

`stop if: rows` and `stop if: no rows` stand for the `if` in your app's code. For a write, they look at how many rows it changed. Use a small amount of data, because each try gets its own copy of the database.

Use `--allow` for tables or columns that may change twice, such as a log. `--max-orders` (default `150`) limits how many step orders it tries.

### Two different actions

Some bugs need two people. A team must keep one owner, so the app counts the owners before it lets one leave. But if the last two leave together, both see two owners:

```sh
quakebase double demo --owners
```

```text
Both at the same moment: not safe

FAIL
  - Both at the same moment: members has 1 row instead of 2.
```

`--safe` shows the fixed version. To test your own, put the second action in another file:

```sh
quakebase double --setup schema.sql --action ana-leaves.sql --other ben-leaves.sql
```

You don't write any rules. The result must match doing one action after the other, in either order. Anything else is a problem.

## Test every pull request

Quakebase is also a GitHub Action. It tests the migrations a pull request adds, comments the result and fails the check if it finds problems. Everything runs on your own GitHub runner.

Save this as `.github/workflows/quakebase.yml` and change the paths to match your project:

```yaml
name: Quakebase
on:
  pull_request:
    paths: ["db/migrations/**"]

permissions:
  contents: read
  pull-requests: write

jobs:
  quakebase:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: PerryAlex-hub/quakebase@main
        with:
          migration: db/migrations/*.sql
          setup: |
            db/migrations/*.sql
            db/seed.sql
          traffic: db/traffic.sql
```

This builds the database from your older migrations and `seed.sql`, then tests each new migration in name order. Seed enough fake data to be realistic.

- `new-traffic` and `flags` (such as `flags: --transaction --users 20`) are optional.
- `comment: false` turns off the comment. The result is always in the job summary too.
- Pull requests from forks can't comment, so they only get the job summary.
- Use `pull_request`, not `pull_request_target`, which would give code from forks access to your repository.

## More demos

Each demo shows a different kind of problem.

### Damaged data

Some migrations finish without an error and still ruin data. This one shortens a column to save space:

```sh
quakebase demo --lossy
```

```text
Data check: compared 1600000 rows (tables: 2).

FAIL
  - "view profile" took up to 2.42s. Your limit is 500.0ms.
  - "login" took up to 2.42s. Your limit is 500.0ms.
  - users.country: changed 600000 values, such as "Brazil" to "Brazi".
```

### Changes that break your app

During a release, the old and new versions of an app often run at the same time. This demo renames a column. It takes milliseconds and nobody gets stuck, but it still breaks things:

```sh
quakebase demo --rename
```

```text
Old app on the new database: breaks
New app on the old database: breaks
New app on the new database: works
Advice: No order is safe. Split the change: add the new part, move the app over, then remove the old part.

FAIL
  - Old app on the new database: "view profile" fails: column "country" does not exist.
  - New app on the old database: "view profile" fails: column "location" does not exist.
```

### Migrations that are unsafe to run again

A migration can stop halfway because of a timeout, a crash or a lost connection, and the usual fix is to run it again. This demo changes wallet balances from naira to kobo:

```sh
quakebase demo --halfway
```

```text
Stopping halfway: not safe (stopping points tried: 1).
Advice: use one transaction, or make every step safe to repeat.

FAIL
  - If it stops after step 1 (UPDATE wallets SET balance = balance * 100), running it again works but leaves wrong data in: wallets.
```

The second run multiplies every balance by 100 again. Add `--transaction` to see it become safe.

## Reference

### Flags for `quakebase run`

**Files**

| Flag | Default | Meaning |
|---|---|---|
| `--setup` | required | SQL file with your tables and fake data. Repeat it for more |
| `--migration` | required | SQL file with the change to test |
| `--traffic` | required | SQL file with the queries your users send |
| `--new-traffic` | none | Queries the next version of your app sends |
| `--setup-transaction` | off | Run each setup file in its own transaction, like most migration tools. Files that can't run in one, such as `CREATE INDEX CONCURRENTLY`, run normally |

**Traffic and pass marks**

| Flag | Default | Meaning |
|---|---|---|
| `--users` | `50` | Users sending queries at the same time |
| `--pause` | `50ms` | Average pause between a user's queries |
| `--timeout` | `5s` | How long a user waits before giving up |
| `--warmup` | `3s` | Normal traffic before the migration starts |
| `--max-freeze` | `500ms` | Longest acceptable request during the migration |

**Checks**

| Flag | Default | Meaning |
|---|---|---|
| `--transaction` | off | Run the whole migration in one transaction, as some migration tools do |
| `--allow` | none | A table or `table.column` that is meant to change. Repeat it for more |
| `--skip-data` | off | Skip the check for lost or changed data |
| `--skip-versions` | off | Skip the check for old and new app versions |
| `--skip-stops` | off | Skip the check for stopping halfway |

**Output**

| Flag | Default | Meaning |
|---|---|---|
| `--replay` | none | Also save a replay page to this HTML file |
| `--summary` | none | Also write the report to this file as Markdown |

**Temporary Postgres**

| Flag | Default | Meaning |
|---|---|---|
| `--max-connections` | `100` | Database connection limit |
| `--docker` | off | Run the temporary Postgres in Docker |
| `--image` | `postgres:16-alpine` | Postgres image to use, such as `pgvector/pgvector:pg16` for extensions (needs `--docker`) |
| `--cpus`, `--memory` | none | Limit the temporary Postgres (needs `--docker`) |

Run `quakebase run --help` or `quakebase double --help` for the full list.

### Exit codes

| Code | Meaning |
|---|---|
| `0` | It passed |
| `1` | It found problems |
| `2` | The test could not run |

A CI job can use these to block a pull request.

## How it works

1. **Sandbox:** starts a temporary Postgres 16 that only your machine can reach. The first run downloads it from Maven Central, or from its Google mirror if that fails, and keeps the program (about 75 MB) in your user cache folder. Test data is always deleted.
2. **Data check:** copies the database, saves every value, runs your change on the quiet copy and compares. It follows renamed tables and columns.
3. **Version check:** runs each query from the old and new app on that copy, before and after the change.
4. **Halfway check:** on a fresh copy each time, stops after every saved step and in the middle of `CONCURRENTLY` commands. Then it tests the app, runs the change again and compares the data with a clean run.
5. **Traffic:** opens one connection per simulated user, and each user keeps sending random queries from your file.
6. **Migration:** runs your change in the middle of that traffic.
7. **Watcher:** checks Postgres about every 50ms for waiting users and the locks held by the migration.
8. **Report:** compares requests before and during the migration.

## Limits

- Results are estimates. Your real server has different hardware, data and traffic.
- A lock held for less than about 50ms can be missed, although slow requests are still counted.
- The data check compares every row only in tables with a primary key. Other tables only get a row count. Values that were `NULL` before are ignored, so filling them in is fine.
- Your migration runs several times, on separate databases in one Postgres. Commands that affect the whole server, such as `CREATE ROLE`, fail the second time unless you use `--skip-data`, `--skip-versions` and `--skip-stops` together.
- The halfway check tries the first 10 stopping points. It assumes you would run the whole file again from the start.
- Queries that already failed before the migration are reported as a note, not as a problem.
- The version check runs each query once and only knows the queries in your files.
- The double action check runs only SQL. It can't see code, payment providers or emails between the steps. It tries two taps or two actions, and it switches between them only between statements. Generated ids, and values that differ on every run, are not compared.
- Only Postgres 16 is tested. The default sandbox doesn't include extensions such as pgvector. For those, use `--docker --image` with an image that has them.
- The default sandbox can't run as root. Use a normal user or `--docker`.
- Only run SQL files you trust. They run with full rights inside the temporary database.

## Tested on real projects

Quakebase builds the databases of 17 open source projects from their own migration history, from 22 to 914 migration files each. Some needed one extra setup file for tables their migration tool adds.

## Contributing

Bug reports, ideas and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to set up the project and run its tests. Please report security problems through [SECURITY.md](SECURITY.md), not in a public issue.

## Licence

[MIT](LICENSE)
