package report

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"text/tabwriter"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/compat"
	"github.com/PerryAlex-hub/quakebase/internal/datacheck"
	"github.com/PerryAlex-hub/quakebase/internal/halfway"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
	"github.com/PerryAlex-hub/quakebase/internal/watch"
	"github.com/jackc/pgx/v5/pgconn"
)

type Input struct {
	Results      []traffic.Result
	Findings     watch.Findings
	Data         datacheck.Result
	Compat       compat.Result
	Stops        halfway.Result
	CopyFailed   bool
	Start        time.Time
	End          time.Time
	MigrationErr error
	Users        int
	MaxFreeze    time.Duration
}

type Row struct {
	FailingBefore error
	Query         string
	BeforeP95     time.Duration
	Requests      int
	Slowest       time.Duration
	Failed        int
	FirstError    error
}

type Report struct {
	Input
	Rows []Row
}

func Build(in Input) Report {
	before := map[string][]time.Duration{}
	known := failingBefore(in)
	rows := map[string]*Row{}
	for _, result := range in.Results {
		row := rows[result.Query]
		if row == nil {
			row = &Row{Query: result.Query}
			rows[result.Query] = row
		}
		finished := result.Start.Add(result.Took)
		if finished.Before(in.Start) {
			before[result.Query] = append(before[result.Query], result.Took)
			continue
		}
		if result.Start.After(in.End) {
			continue
		}
		row.Requests++
		row.Slowest = max(row.Slowest, result.Took)
		if result.Err == nil {
			continue
		}
		if old := known[result.Query][errorKind(result.Err)]; old != nil {
			row.FailingBefore = old
		} else {
			row.Failed++
			row.FirstError = cmp.Or(row.FirstError, result.Err)
		}
	}

	report := Report{Input: in}
	for name, row := range rows {
		row.BeforeP95 = percentile(before[name], 0.95)
		report.Rows = append(report.Rows, *row)
	}
	slices.SortFunc(report.Rows, func(a, b Row) int {
		return cmp.Or(cmp.Compare(b.Slowest, a.Slowest), cmp.Compare(a.Query, b.Query))
	})
	return report
}

func failingBefore(in Input) map[string]map[string]error {
	known := map[string]map[string]error{}
	for _, result := range in.Results {
		if result.Err == nil || !result.Start.Add(result.Took).Before(in.Start) {
			continue
		}
		if known[result.Query] == nil {
			known[result.Query] = map[string]error{}
		}
		known[result.Query][errorKind(result.Err)] = result.Err
	}
	return known
}

func errorKind(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return err.Error()
}

func (r Report) TrafficNotes() []string {
	var notes []string
	for _, row := range r.Rows {
		if row.FailingBefore != nil {
			notes = append(notes, fmt.Sprintf("%q was already failing before the migration, so the migration is not blamed: %v", row.Query, row.FailingBefore))
		}
	}
	return notes
}

func (r Report) Problems() []string {
	return slices.Concat(r.TrafficProblems(), r.DataProblems(), r.Compat.Problems(), r.Stops.Problems)
}

func (r Report) TrafficProblems() []string {
	var problems []string
	if r.MigrationErr != nil {
		problems = append(problems, fmt.Sprintf("The migration failed: %v", r.MigrationErr))
	}
	for _, row := range r.Rows {
		if row.Failed > 0 {
			problems = append(problems, fmt.Sprintf("%q failed %d times. First error: %v", row.Query, row.Failed, row.FirstError))
		}
		if row.Slowest > r.MaxFreeze {
			problems = append(problems, fmt.Sprintf("%q took up to %s. Your limit is %s.", row.Query, Show(row.Slowest), Show(r.MaxFreeze)))
		}
	}
	return problems
}

func (r Report) DataProblems() []string {
	var problems []string
	for _, finding := range r.Data.Findings {
		if !finding.Allowed {
			problems = append(problems, fmt.Sprintf("%s: %s.", finding.Where, finding.Text))
		}
	}
	return problems
}

func (r Report) Write(w io.Writer) {
	fmt.Fprintf(w, "\nMigration ran for %s with %d users active.\n\n", Show(r.End.Sub(r.Start)), r.Users)

	table := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	fmt.Fprintln(table, "QUERY\tNORMAL (P95)\tSLOWEST DURING\tREQUESTS\tFAILED")
	for _, row := range r.Rows {
		fmt.Fprintf(table, "%s\t%s\t%s\t%d\t%d\n", row.Query, Show(row.BeforeP95), Show(row.Slowest), row.Requests, row.Failed)
	}
	table.Flush()

	for _, note := range r.TrafficNotes() {
		fmt.Fprintln(w, "Note:", note)
	}

	fmt.Fprintf(w, "\nMost users stuck behind a table lock at once: %d\n", r.Findings.PeakWaiting)
	for _, lock := range r.Findings.Locks {
		fmt.Fprintf(w, "The migration held %s on %q, which blocks %s.\n", lock.Mode, lock.Table, Blocks(lock.Mode))
	}

	r.writeData(w)
	r.writeCompat(w)
	r.writeStops(w)

	problems := r.Problems()
	if len(problems) == 0 {
		fmt.Fprintf(w, "\nPASS: no problems found. Every request finished within %s.\n", Show(r.MaxFreeze))
		return
	}
	fmt.Fprintln(w, "\nFAIL")
	for _, problem := range problems {
		fmt.Fprintln(w, "  -", problem)
	}
}

func (r Report) writeData(w io.Writer) {
	if r.Data.Ran {
		fmt.Fprintf(w, "\nData check: compared %d rows (tables: %d).\n", r.Data.Rows, r.Data.Tables)
	}
	for _, finding := range r.Data.Findings {
		if finding.Allowed {
			fmt.Fprintf(w, "Allowed: %s: %s.\n", finding.Where, finding.Text)
		}
	}
	for _, note := range r.Data.Notes {
		fmt.Fprintln(w, "Note:", note)
	}
}

func (r Report) writeCompat(w io.Writer) {
	if r.CopyFailed {
		fmt.Fprintln(w, "\nNote: only the traffic test ran, because the migration failed on a quiet copy.")
	}
	if !r.Compat.Ran {
		return
	}
	fmt.Fprintf(w, "\nOld app on the new database: %s\n", verdict(r.Compat.OldOnNew))
	if r.Compat.HasNew {
		fmt.Fprintf(w, "New app on the old database: %s\n", verdict(r.Compat.NewOnOld))
		fmt.Fprintf(w, "New app on the new database: %s\n", verdict(r.Compat.NewOnNew))
	}
	if advice := r.Compat.Advice(); advice != "" {
		fmt.Fprintln(w, "Advice:", advice)
	}
	for _, note := range r.Compat.Notes {
		fmt.Fprintln(w, "Note:", note)
	}
}

func (r Report) writeStops(w io.Writer) {
	switch {
	case !r.Stops.Ran:
		return
	case r.Stops.Points == 0:
		fmt.Fprintln(w, "\nStopping halfway: safe, it either finishes or changes nothing.")
	case len(r.Stops.Problems) == 0:
		fmt.Fprintf(w, "\nStopping halfway: safe to run again (stopping points tried: %d).\n", r.Stops.Points)
	default:
		fmt.Fprintf(w, "\nStopping halfway: not safe (stopping points tried: %d).\n", r.Stops.Points)
		fmt.Fprintln(w, "Advice: use one transaction, or make every step safe to repeat.")
	}
	for _, note := range r.Stops.Notes {
		fmt.Fprintln(w, "Note:", note)
	}
}

func verdict(problems []string) string {
	if len(problems) == 0 {
		return "works"
	}
	return "breaks"
}

func Blocks(mode string) string {
	switch mode {
	case "AccessExclusiveLock":
		return "all reads and writes"
	case "ExclusiveLock", "ShareRowExclusiveLock", "ShareLock":
		return "writes"
	}
	return "some operations"
}

func percentile(values []time.Duration, p float64) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(values))
	return sorted[int(math.Ceil(p*float64(len(sorted))))-1]
}

func Show(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000)
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}
