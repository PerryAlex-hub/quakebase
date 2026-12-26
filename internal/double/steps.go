package double

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/PerryAlex-hub/quakebase/internal/migration"
)

type Step struct {
	SQL  string
	Text string
	Stop string
}

const (
	stopIfRows   = "rows"
	stopIfNoRows = "no rows"
)

var (
	stopLine    = regexp.MustCompile(`(?im)^[ \t]*--[ \t]*stop if:[ \t]*(.*?)[ \t\r]*$`)
	commentLine = regexp.MustCompile(`(?m)^[ \t]*--.*$`)
)

func ParseSteps(sql string) ([]Step, error) {
	var steps []Step
	used := 0
	for _, statement := range migration.Split(sql) {
		step := Step{SQL: statement, Text: shorten(commentLine.ReplaceAllString(statement, ""))}
		rules := stopLine.FindAllStringSubmatch(statement, -1)
		if len(rules) > 1 {
			return nil, fmt.Errorf("%q has more than one \"stop if\" line", step.Text)
		}
		if len(rules) == 1 {
			used++
			step.Stop = strings.ToLower(rules[0][1])
			if step.Stop != stopIfRows && step.Stop != stopIfNoRows {
				return nil, fmt.Errorf("unknown rule \"stop if: %s\": use \"rows\" or \"no rows\"", rules[0][1])
			}
		}
		steps = append(steps, step)
	}
	if len(steps) == 0 {
		return nil, errors.New("no SQL statements found")
	}
	if used != len(stopLine.FindAllString(sql, -1)) {
		return nil, errors.New("put each \"stop if\" line above the statement it belongs to")
	}
	return steps, nil
}

func (s Step) stops(rows int64) bool {
	return s.Stop == stopIfRows && rows > 0 || s.Stop == stopIfNoRows && rows == 0
}

func shorten(statement string) string {
	const limit = 70
	text := []rune(strings.Join(strings.Fields(statement), " "))
	if len(text) > limit {
		return string(text[:limit]) + "..."
	}
	return string(text)
}
