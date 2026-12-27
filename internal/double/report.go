package double

import (
	"fmt"
	"io"
	"strings"
)

func (r Result) Passed() bool {
	for _, test := range r.Tests {
		if test.Problem != "" {
			return false
		}
	}
	return true
}

func (r Result) Write(w io.Writer) {
	who, pass := "Tap", "a second tap changed nothing in any way tried."
	advice := `put the steps in one transaction, and make the first step claim the work in a way only one tap can win,
such as UPDATE ... WHERE status = 'unpaid' or an INSERT into a table with a unique key.`
	if r.Other > 0 {
		who, pass = "Action", "both actions together never gave a result that one after the other could not."
		advice = `put each action in a transaction that starts by locking a row they share, such as SELECT ... FOR UPDATE,
and check your rule after getting the lock.`
		fmt.Fprintf(w, "\nDid two actions together (steps: %d and %d). The result should match doing one after the other.\n\n", r.Steps, r.Other)
	} else {
		fmt.Fprintf(w, "\nDid the same action twice (steps: %d). The result should match doing it once.\n\n", r.Steps)
	}
	for _, test := range r.Tests {
		switch {
		case test.Tried == 0:
			fmt.Fprintf(w, "%s: safe, it has only one step.\n", test.Name)
		case test.Problem != "":
			fmt.Fprintf(w, "%s: not safe\n", test.Name)
		case test.Total > 1:
			fmt.Fprintf(w, "%s: safe (tried %d of %d ways)\n", test.Name, test.Tried, test.Total)
		default:
			fmt.Fprintf(w, "%s: safe\n", test.Name)
		}
	}
	if len(r.Ignored) > 0 {
		fmt.Fprintln(w, "\nNot compared, because it differs on every run:", strings.Join(r.Ignored, ", "))
	}
	if r.Passed() {
		fmt.Fprintln(w, "\nPASS:", pass)
		return
	}

	fmt.Fprintln(w, "\nFAIL")
	for _, test := range r.Tests {
		if test.Problem == "" {
			continue
		}
		fmt.Fprintf(w, "  - %s: %s.\n", test.Name, test.Problem)
		for i, event := range test.Story {
			note := ""
			if event.Note != "" {
				note = " (" + strings.Replace(event.Note, "other tap", "other "+strings.ToLower(who), 1) + ")"
			}
			fmt.Fprintf(w, "      %d. %s %d: %s%s\n", i+1, who, event.Tap, event.Text, note)
		}
	}
	fmt.Fprintln(w, "\nAdvice:", advice)
}
