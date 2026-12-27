package report

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/traffic"
	"github.com/jackc/pgx/v5/pgconn"
)

var start = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

func result(at, took time.Duration, err error) traffic.Result {
	return traffic.Result{Query: "login", Start: start.Add(at), Took: took, Err: err}
}

func build(results ...traffic.Result) Report {
	return Build(Input{Results: results, Start: start, End: start.Add(2 * time.Second), MaxFreeze: time.Second})
}

func TestBuildSeparatesPhases(t *testing.T) {
	row := build(
		result(-time.Second, 5*time.Millisecond, nil),
		result(-time.Millisecond, 1500*time.Millisecond, nil),
		result(time.Second, 10*time.Millisecond, nil),
		result(3*time.Second, 9*time.Second, nil),
	).Rows[0]

	if row.BeforeP95 != 5*time.Millisecond || row.Requests != 2 || row.Slowest != 1500*time.Millisecond {
		t.Errorf("unexpected row: %+v", row)
	}
}

func TestProblems(t *testing.T) {
	tests := []struct {
		name   string
		report Report
		want   int
	}{
		{"fast", build(result(0, time.Millisecond, nil)), 0},
		{"slow", build(result(0, 2*time.Second, nil)), 1},
		{"failed", build(result(0, time.Millisecond, errors.New("boom"))), 1},
		{"migration error", Build(Input{MigrationErr: errors.New("bad SQL")}), 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.report.Problems(); len(got) != test.want {
				t.Errorf("got %q, want %d problems", got, test.want)
			}
		})
	}
}

func TestDoesNotBlameMigrationForOldFailures(t *testing.T) {
	duplicate := &pgconn.PgError{Code: "23505", Message: "duplicate key"}
	missing := &pgconn.PgError{Code: "42P01", Message: "missing table"}
	report := build(
		result(time.Second, time.Millisecond, duplicate),
		result(-time.Second, time.Millisecond, duplicate),
	)
	if got := report.Problems(); len(got) != 0 || len(report.TrafficNotes()) != 1 {
		t.Errorf("got problems %q and notes %q", got, report.TrafficNotes())
	}
	report = build(
		result(-time.Second, time.Millisecond, duplicate),
		result(time.Second, time.Millisecond, missing),
	)
	if got := report.Problems(); len(got) != 1 || !strings.Contains(got[0], "missing table") {
		t.Errorf("missed a new kind of failure: %q", got)
	}
}

func TestPercentile(t *testing.T) {
	values := make([]time.Duration, 100)
	for i := range values {
		values[i] = time.Duration(100 - i)
	}
	if got := percentile(values, 0.95); got != 95 {
		t.Errorf("got %d, want 95", got)
	}
	if got := percentile(nil, 0.95); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
}

func TestWriteShowsVerdict(t *testing.T) {
	var out strings.Builder
	build(result(0, 2*time.Second, nil)).Write(&out)
	if !strings.Contains(out.String(), "FAIL") {
		t.Errorf("missing verdict:\n%s", out.String())
	}
}
