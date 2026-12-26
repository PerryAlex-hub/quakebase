package replay

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/report"
)

const (
	margin      = time.Second
	placeholder = `"replay data"`
)

//go:embed page.html
var page string

type data struct {
	Name      string       `json:"name"`
	Users     int          `json:"users"`
	Limit     float64      `json:"limit"`
	From      float64      `json:"from"`
	To        float64      `json:"to"`
	Migration float64      `json:"migration"`
	Queries   []string     `json:"queries"`
	Errors    []string     `json:"errors"`
	Requests  [][5]float64 `json:"requests"`
	Locks     []lock       `json:"locks"`
	Rows      []row        `json:"rows"`
	Checks    []check      `json:"checks"`
}

type lock struct {
	Table  string  `json:"table"`
	Mode   string  `json:"mode"`
	Blocks string  `json:"blocks"`
	From   float64 `json:"from"`
	To     float64 `json:"to"`
}

type row struct {
	Query    string `json:"query"`
	Normal   string `json:"normal"`
	Slowest  string `json:"slowest"`
	Requests int    `json:"requests"`
	Failed   int    `json:"failed"`
}

type check struct {
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Lines  []string `json:"lines"`
}

func Write(w io.Writer, r report.Report, name string) error {
	// json.Marshal escapes < and >, so nothing in the data can close the script tag.
	encoded, err := json.Marshal(collect(r, name))
	if err != nil {
		return err
	}
	before, after, found := strings.Cut(page, placeholder)
	if !found {
		return errors.New("the replay page has no place for its data")
	}
	_, err = fmt.Fprint(w, before, string(encoded), after)
	return err
}

func collect(r report.Report, name string) data {
	length := r.End.Sub(r.Start)
	d := data{
		Name:      name,
		Users:     r.Users,
		Limit:     ms(r.MaxFreeze),
		From:      ms(-margin),
		To:        ms(length + margin),
		Migration: ms(length),
		Queries:   []string{},
		Errors:    []string{},
		Requests:  [][5]float64{},
		Locks:     []lock{},
		Rows:      []row{},
		Checks:    checks(r),
	}
	for _, result := range r.Results {
		start := result.Start.Sub(r.Start)
		if start+result.Took < -margin || start > length+margin {
			continue
		}
		failure := -1
		if result.Err != nil {
			failure = indexOf(&d.Errors, result.Err.Error())
		}
		d.Requests = append(d.Requests, [5]float64{
			float64(result.User), float64(indexOf(&d.Queries, result.Query)), ms(start), ms(result.Took), float64(failure),
		})
	}
	for _, held := range r.Findings.Locks {
		d.Locks = append(d.Locks, lock{
			Table: held.Table, Mode: held.Mode, Blocks: report.Blocks(held.Mode),
			From: ms(held.First.Sub(r.Start)), To: ms(held.Last.Sub(r.Start)),
		})
	}
	for _, q := range r.Rows {
		d.Rows = append(d.Rows, row{q.Query, report.Show(q.BeforeP95), report.Show(q.Slowest), q.Requests, q.Failed})
	}
	return d
}

func checks(r report.Report) []check {
	traffic := newCheck("Live traffic", true, r.TrafficProblems(), "Every request during the migration finished in time.")
	for _, held := range r.Findings.Locks {
		traffic.Lines = append(traffic.Lines, fmt.Sprintf("The migration held %s on %q, which blocks %s.", held.Mode, held.Table, report.Blocks(held.Mode)))
	}
	data := newCheck("Data", r.Data.Ran, r.DataProblems(), fmt.Sprintf("Compared %d rows.", r.Data.Rows))
	for _, finding := range r.Data.Findings {
		if finding.Allowed {
			data.Lines = append(data.Lines, fmt.Sprintf("Allowed: %s: %s.", finding.Where, finding.Text))
		}
	}
	versions := newCheck("App versions", r.Compat.Ran, r.Compat.Problems(), "")
	if advice := r.Compat.Advice(); advice != "" {
		versions.Lines = append(versions.Lines, advice)
	}
	halfway := newCheck("Stopping halfway", r.Stops.Ran, r.Stops.Problems, "Safe to run again.")

	data.Lines = append(data.Lines, r.Data.Notes...)
	versions.Lines = append(versions.Lines, r.Compat.Notes...)
	halfway.Lines = append(halfway.Lines, r.Stops.Notes...)
	return []check{traffic, data, versions, halfway}
}

func newCheck(name string, ran bool, problems []string, passed string) check {
	switch {
	case !ran:
		return check{Name: name, Status: "skipped", Lines: []string{}}
	case len(problems) > 0:
		return check{Name: name, Status: "failed", Lines: slices.Clone(problems)}
	case passed == "":
		return check{Name: name, Status: "passed", Lines: []string{}}
	}
	return check{Name: name, Status: "passed", Lines: []string{passed}}
}

func indexOf(list *[]string, value string) int {
	if at := slices.Index(*list, value); at >= 0 {
		return at
	}
	*list = append(*list, value)
	return len(*list) - 1
}

func ms(d time.Duration) float64 {
	return float64(d.Round(100*time.Microsecond).Microseconds()) / 1000
}
