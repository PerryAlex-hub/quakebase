package halfway

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/PerryAlex-hub/quakebase/internal/compat"
	"github.com/PerryAlex-hub/quakebase/internal/datacheck"
	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
	"github.com/jackc/pgx/v5/pgconn"
)

const maxPoints = 10

var concurrently = regexp.MustCompile(`(?i)\bCONCURRENTLY\b`)

type Input struct {
	URL        string
	Statements []string
	Saved      []int
	Clean      datacheck.Fingerprint
	Queries    []traffic.Query
	Before     []compat.Outcome
	Known      []string
}

type Result struct {
	Ran      bool
	Points   int
	Problems []string
	Notes    []string
}

type point struct {
	steps  int
	during bool
}

func NeedsCheck(statements []string, saved []int) bool {
	return len(findPoints(statements, saved)) > 0
}

func findPoints(statements []string, saved []int) []point {
	var points []point
	for i, statement := range statements {
		if concurrently.MatchString(statement) {
			points = append(points, point{steps: i, during: true})
		}
		if i+1 < len(statements) && slices.Contains(saved, i+1) {
			points = append(points, point{steps: i + 1})
		}
	}
	return points
}

func Check(ctx context.Context, in Input) (Result, error) {
	c := &checker{Input: in, result: Result{Ran: true}}
	points := findPoints(in.Statements, in.Saved)
	if len(points) > maxPoints {
		c.result.Notes = append(c.result.Notes, fmt.Sprintf("Only the first %d of %d stopping points were tried.", maxPoints, len(points)))
		points = points[:maxPoints]
	}
	for _, p := range points {
		if err := c.try(ctx, p); err != nil {
			return c.result, fmt.Errorf("stop %s: %w", c.describe(p), err)
		}
	}
	return c.result, nil
}

type checker struct {
	Input
	result   Result
	unstable []string
	checked  bool
}

func (c *checker) try(ctx context.Context, p point) error {
	var different []string
	err := sandbox.WithCopy(ctx, c.URL, func(url string) error {
		if p.steps > 0 {
			if _, err := migration.Run(ctx, url, "quakebase_halfway", c.Statements[:p.steps]); err != nil {
				return err
			}
		}
		if p.during {
			interrupted, err := interrupt(ctx, url, c.Statements[p.steps])
			if err != nil || !interrupted {
				return err
			}
		}
		c.result.Points++

		if err := c.checkApp(ctx, url, p); err != nil {
			return err
		}
		if _, err := migration.Run(ctx, url, "quakebase_halfway", c.Statements); err != nil {
			c.problem(p, "running it again fails: "+message(err))
			return ctx.Err()
		}
		broken, err := brokenIndexes(ctx, url)
		if err != nil {
			return err
		}
		if len(broken) > 0 {
			c.problem(p, "running it again looks fine but leaves a broken index: "+strings.Join(broken, ", "))
		}
		again, err := datacheck.TakeFingerprint(ctx, url)
		different = c.Clean.Differences(again)
		return err
	})
	if err != nil || len(different) == 0 {
		return err
	}

	if err := c.findUnstable(ctx); err != nil {
		return err
	}
	different = slices.DeleteFunc(different, func(table string) bool { return slices.Contains(c.unstable, table) })
	if len(different) > 0 {
		c.problem(p, "running it again works but leaves wrong data in: "+strings.Join(different, ", "))
	}
	return nil
}

func (c *checker) checkApp(ctx context.Context, url string, p point) error {
	if len(c.Queries) == 0 {
		return nil
	}
	now, err := compat.Probe(ctx, url, c.Queries)
	if err != nil {
		return err
	}
	for _, problem := range compat.Judge(compat.Outcomes{OldBefore: c.Before, OldAfter: now}).OldOnNew {
		if !slices.Contains(c.Known, problem) {
			c.problem(p, "the app breaks: "+problem)
		}
	}
	return nil
}

func (c *checker) findUnstable(ctx context.Context) error {
	if c.checked {
		return nil
	}
	// Values like now() differ on every run, so a second clean run shows which tables to ignore.
	err := sandbox.WithCopy(ctx, c.URL, func(url string) error {
		if _, err := migration.Run(ctx, url, "quakebase_halfway", c.Statements); err != nil {
			return err
		}
		second, err := datacheck.TakeFingerprint(ctx, url)
		c.unstable = c.Clean.Differences(second)
		return err
	})
	if len(c.unstable) > 0 {
		c.result.Notes = append(c.result.Notes, "Data after a second run was not compared for these tables, because it differs on every run: "+strings.Join(c.unstable, ", "))
	}
	c.checked = true
	return err
}

func (c *checker) problem(p point, text string) {
	c.result.Problems = append(c.result.Problems, fmt.Sprintf("If it stops %s, %s.", c.describe(p), text))
}

func (c *checker) describe(p point) string {
	if p.during {
		return fmt.Sprintf("during step %d (%s)", p.steps+1, shorten(c.Statements[p.steps]))
	}
	return fmt.Sprintf("after step %d (%s)", p.steps, shorten(c.Statements[p.steps-1]))
}

func shorten(statement string) string {
	const limit = 45
	text := []rune(strings.Join(strings.Fields(statement), " "))
	if len(text) > limit {
		return string(text[:limit]) + "..."
	}
	return string(text)
}

func message(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Message
	}
	return err.Error()
}
