package report

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestWriteMarkdown(t *testing.T) {
	tests := []struct {
		name   string
		report Report
		want   string
	}{
		{"pass", build(result(time.Second, time.Millisecond, nil)), "### ✅ `a.sql` passed"},
		{"one problem", build(result(time.Second, time.Millisecond, errors.New("boom"))), "### ❌ `a.sql` has 1 problem\n"},
		{"two problems", build(result(time.Second, 5*time.Second, errors.New("boom"))), "### ❌ `a.sql` has 2 problems\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var out strings.Builder
			test.report.WriteMarkdown(&out, "a.sql")
			if !strings.HasPrefix(out.String(), test.want) || !strings.Contains(out.String(), "Migration ran for") {
				t.Errorf("unexpected markdown:\n%s", out.String())
			}
		})
	}
}

func TestCodeBlock(t *testing.T) {
	if got := codeBlock("a ``` b"); got != "````text\na ``` b\n````" {
		t.Errorf("text can escape its block: %q", got)
	}
	if got := codeBlock(strings.Repeat("é", markdownLimit)); len(got) > markdownLimit+100 {
		t.Errorf("long text was not cut: %d bytes", len(got))
	}
}
