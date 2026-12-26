package quake

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/report"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
)

const setup = `
CREATE TABLE users (id int PRIMARY KEY, name text);
INSERT INTO users SELECT n, 'user' || n FROM generate_series(1, 1000) n;`

const queries = `
-- name: read
SELECT * FROM users WHERE id = 1;`

func run(t *testing.T, migrationSQL string) report.Report {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	result, err := Run(t.Context(), Config{
		Setup:     setup,
		Migration: migrationSQL,
		Traffic:   queries,
		Warmup:    500 * time.Millisecond,
		MaxFreeze: 700 * time.Millisecond,
		Users:     traffic.Options{Users: 10, Pause: 10 * time.Millisecond, Timeout: 5 * time.Second},
		Sandbox:   sandbox.Options{Docker: os.Getenv("QUAKEBASE_TEST_DOCKER") != "", MaxConnections: 50},
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestCatchesLockHeldInTransaction(t *testing.T) {
	result := run(t, "BEGIN; ALTER TABLE users ADD COLUMN age int; SELECT pg_sleep(1.5); COMMIT;")
	if len(result.Problems()) == 0 || result.Findings.PeakWaiting == 0 {
		t.Errorf("missed the freeze: %+v", result.Rows)
	}
	if len(result.Findings.Locks) != 1 || result.Findings.Locks[0].Mode != "AccessExclusiveLock" {
		t.Errorf("unexpected locks: %+v", result.Findings.Locks)
	}
}

func TestPassesQuickMigration(t *testing.T) {
	if problems := run(t, "ALTER TABLE users ADD COLUMN age int;").Problems(); len(problems) != 0 {
		t.Errorf("unexpected problems: %q", problems)
	}
}

func TestReportsBrokenQueries(t *testing.T) {
	problems := run(t, "ALTER TABLE users RENAME TO people; SELECT pg_sleep(0.5);").Problems()
	if len(problems) != 3 || !strings.Contains(problems[0], "failed") || !strings.Contains(problems[1], "Old app") || !strings.Contains(problems[2], "running it again fails") {
		t.Errorf("unexpected problems: %q", problems)
	}
}

func TestReportsMigrationError(t *testing.T) {
	problems := run(t, "ALTER TABLE nowhere ADD COLUMN age int;").Problems()
	if len(problems) != 1 || !strings.Contains(problems[0], "migration failed") {
		t.Errorf("unexpected problems: %q", problems)
	}
}
