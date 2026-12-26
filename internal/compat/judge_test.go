package compat

import (
	"errors"
	"strings"
	"testing"
)

func works(columns ...Column) []Outcome { return []Outcome{{Query: "read", Columns: columns}} }

func fails() []Outcome { return []Outcome{{Query: "read", Err: errors.New("boom")}} }

func TestAdvice(t *testing.T) {
	tests := []struct {
		name     string
		outcomes Outcomes
		advice   string
		problems int
	}{
		{"old only, works", Outcomes{OldBefore: works(), OldAfter: works()}, "keeps working", 0},
		{"old only, breaks", Outcomes{OldBefore: works(), OldAfter: fails()}, "will break", 1},
		{"either order", Outcomes{works(), works(), works(), works()}, "either order", 0},
		{"migration first", Outcomes{works(), works(), fails(), works()}, "migration first", 0},
		{"app first", Outcomes{works(), fails(), works(), works()}, "app first", 0},
		{"no safe order", Outcomes{works(), fails(), fails(), works()}, "No order", 2},
		{"new app is broken", Outcomes{works(), works(), fails(), fails()}, "", 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := Judge(test.outcomes)
			if !strings.Contains(result.Advice(), test.advice) || (test.advice == "") != (result.Advice() == "") {
				t.Errorf("got advice %q, want %q", result.Advice(), test.advice)
			}
			if problems := result.Problems(); len(problems) != test.problems {
				t.Errorf("got %q, want %d problems", problems, test.problems)
			}
		})
	}
}

func TestJudgeComparesColumns(t *testing.T) {
	id := Column{"id", "integer"}
	name := Column{"name", "text"}

	missing := Judge(Outcomes{OldBefore: works(id, name), OldAfter: works(id)})
	if len(missing.OldOnNew) != 1 {
		t.Errorf("missed the missing column: %+v", missing)
	}
	added := Judge(Outcomes{OldBefore: works(id), OldAfter: works(name, id)})
	if !added.OldWorks() || len(added.Notes) != 0 {
		t.Errorf("an extra column should be fine: %+v", added)
	}
	changed := Judge(Outcomes{OldBefore: works(id), OldAfter: works(Column{"id", "bigint"})})
	if !changed.OldWorks() || len(changed.Notes) != 1 {
		t.Errorf("a new type should only be noted: %+v", changed)
	}
}

func TestJudgeIgnoresQueriesThatWereAlreadyBroken(t *testing.T) {
	result := Judge(Outcomes{OldBefore: fails(), OldAfter: fails()})
	if len(result.Problems()) != 0 || len(result.Notes) != 1 {
		t.Errorf("unexpected result: %+v", result)
	}
}
