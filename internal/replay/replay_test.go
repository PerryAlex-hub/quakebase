package replay

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/report"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
	"github.com/PerryAlex-hub/quakebase/internal/watch"
)

func TestWrite(t *testing.T) {
	start := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return start.Add(d) }
	r := report.Build(report.Input{
		Users: 2, Start: start, End: at(2 * time.Second), MaxFreeze: 500 * time.Millisecond,
		Results: []traffic.Result{
			{User: 0, Query: "login", Start: at(-5 * time.Second), Took: time.Millisecond},
			{User: 1, Query: "login", Start: at(time.Second), Took: 700 * time.Millisecond, Err: errors.New("</script><b>")},
		},
		Findings: watch.Findings{Locks: []watch.Lock{{Table: "users", Mode: "ShareLock", First: at(time.Second), Last: at(2 * time.Second)}}},
	})

	var out strings.Builder
	if err := Write(&out, r, "a.sql"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "</script><b>") {
		t.Error("data can break out of its script tag")
	}

	_, rest, _ := strings.Cut(out.String(), `<script id="data" type="application/json">`)
	encoded, _, _ := strings.Cut(rest, "</script>")
	var got data
	if err := json.Unmarshal([]byte(encoded), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Requests) != 1 || got.Requests[0] != [5]float64{1, 0, 1000, 700, 0} {
		t.Errorf("unexpected requests: %v", got.Requests)
	}
	if got.Locks[0].From != 1000 || got.Locks[0].To != 2000 || got.To != 3000 {
		t.Errorf("unexpected times: %+v", got)
	}
	if got.Checks[0].Status != "failed" || got.Checks[1].Status != "skipped" {
		t.Errorf("unexpected checks: %+v", got.Checks)
	}
}
