package compat

import (
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5/pgconn"
)

type Outcomes struct {
	OldBefore []Outcome
	OldAfter  []Outcome
	NewBefore []Outcome
	NewAfter  []Outcome
}

type Result struct {
	Ran      bool
	HasNew   bool
	OldOnNew []string
	NewOnOld []string
	NewOnNew []string
	Notes    []string
}

func Judge(o Outcomes) Result {
	result := Result{Ran: true, HasNew: len(o.NewAfter) > 0}
	for _, outcome := range o.OldBefore {
		if outcome.Err != nil {
			result.note(outcome.Query, "already fails before the migration: "+message(outcome.Err))
		}
	}
	for _, outcome := range o.NewAfter {
		if outcome.Err != nil {
			result.NewOnNew = append(result.NewOnNew, fmt.Sprintf("%q fails: %s", outcome.Query, message(outcome.Err)))
		}
	}
	result.OldOnNew = result.compare(o.OldBefore, o.OldAfter, true)
	result.NewOnOld = result.compare(o.NewAfter, o.NewBefore, false)
	return result
}

func (r *Result) compare(expected, actual []Outcome, noteTypes bool) []string {
	var problems []string
	for i, want := range expected {
		got := actual[i]
		if want.Err != nil {
			continue
		}
		if got.Err != nil {
			problems = append(problems, fmt.Sprintf("%q fails: %s", want.Query, message(got.Err)))
			continue
		}
		for _, column := range want.Columns {
			at := slices.IndexFunc(got.Columns, func(c Column) bool { return c.Name == column.Name })
			if at < 0 {
				problems = append(problems, fmt.Sprintf("%q runs, but %q is missing from its results", want.Query, column.Name))
			} else if noteTypes && got.Columns[at].Type != column.Type {
				r.note(want.Query, fmt.Sprintf("now returns %q as %s instead of %s. Some apps read these differently.",
					column.Name, got.Columns[at].Type, column.Type))
			}
		}
	}
	return problems
}

func (r Result) OldWorks() bool { return len(r.OldOnNew) == 0 }

func (r Result) NewWorksEarly() bool { return r.HasNew && len(r.NewOnOld) == 0 && len(r.NewOnNew) == 0 }

func (r Result) Problems() []string {
	var problems []string
	for _, problem := range r.NewOnNew {
		problems = append(problems, "New app on the new database: "+problem+".")
	}
	if r.OldWorks() || r.NewWorksEarly() {
		return problems
	}
	for _, problem := range r.OldOnNew {
		problems = append(problems, "Old app on the new database: "+problem+".")
	}
	for _, problem := range r.NewOnOld {
		problems = append(problems, "New app on the old database: "+problem+".")
	}
	return problems
}

func (r Result) Advice() string {
	switch {
	case !r.Ran || len(r.NewOnNew) > 0:
		return ""
	case r.OldWorks() && r.NewWorksEarly():
		return "Safe in either order."
	case r.OldWorks() && r.HasNew:
		return "Run the migration first, then release the new app."
	case r.OldWorks():
		return "The old app keeps working after the migration."
	case r.NewWorksEarly():
		return "Release the new app first, then run the migration."
	case r.HasNew:
		return "No order is safe. Split the change: add the new part, move the app over, then remove the old part."
	}
	return "Users on the old app will break. Pass --new-traffic to check if releasing the new app first is safe."
}

func (r *Result) note(query, text string) {
	r.Notes = append(r.Notes, fmt.Sprintf("%q %s", query, text))
}

func message(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Message
	}
	return err.Error()
}
