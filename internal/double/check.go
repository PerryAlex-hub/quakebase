package double

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

type Config struct {
	Setup     string
	Action    string
	Other     string
	Allow     []string
	MaxOrders int
	Sandbox   sandbox.Options
}

type Test struct {
	Name    string
	Tried   int
	Total   int
	Problem string
	Story   []Event
}

type Result struct {
	Steps   int
	Other   int
	Tests   []Test
	Ignored []string
}

type trial struct {
	order     []int
	dropAfter int
}

type checker struct {
	url     string
	onceURL string
	steps   []Step
	once    state
	ignore  []string
}

func Run(ctx context.Context, config Config, log io.Writer) (result Result, err error) {
	steps, err := ParseSteps(config.Action)
	if err != nil {
		return result, fmt.Errorf("action: %w", err)
	}
	var other []Step
	if config.Other != "" {
		if other, err = ParseSteps(config.Other); err != nil {
			return result, fmt.Errorf("other action: %w", err)
		}
	}
	if config.MaxOrders < 1 {
		return result, errors.New("--max-orders must be at least 1")
	}

	fmt.Fprintln(log, "Starting a temporary Postgres (the first run downloads it)...")
	box, err := sandbox.Start(ctx, config.Sandbox)
	if err != nil {
		return result, err
	}
	defer func() {
		fmt.Fprintln(log, "Deleting the temporary Postgres...")
		if closeErr := box.Close(); closeErr != nil && ctx.Err() == nil {
			err = errors.Join(err, closeErr)
		}
	}()

	fmt.Fprintln(log, "Creating tables and fake data...")
	if _, err := migration.Run(ctx, box.URL(), "quakebase_setup", migration.Split(config.Setup)); err != nil {
		return result, fmt.Errorf("setup: %w", err)
	}
	if other != nil {
		fmt.Fprintln(log, "Doing both actions at the same moment, in different ways...")
		return CheckPair(ctx, box.URL(), steps, other, config.Allow, config.MaxOrders)
	}
	fmt.Fprintln(log, "Doing the action twice, in different ways...")
	return Check(ctx, box.URL(), steps, config.Allow, config.MaxOrders)
}

func Check(ctx context.Context, url string, steps []Step, allow []string, maxOrders int) (Result, error) {
	result := Result{Steps: len(steps)}
	err := sandbox.WithCopy(ctx, url, func(onceURL string) error {
		c := &checker{url: url, onceURL: onceURL, steps: steps, ignore: allow}
		if err := c.runOnce(ctx); err != nil {
			return err
		}
		result.Ignored = c.ignore[len(allow):]

		together, total := orders(len(steps), maxOrders)
		var overlaps, drops []trial
		for _, order := range together {
			overlaps = append(overlaps, trial{order: order})
		}
		for i := 1; i < len(steps); i++ {
			drops = append(drops, trial{order: weave([]int{i}, []int{len(steps)}), dropAfter: i})
		}
		for _, plan := range []struct {
			name   string
			trials []trial
			total  int
		}{
			{"Tap again later", []trial{{order: inTurn(len(steps))}}, 1},
			{"Tap twice at the same moment", overlaps, total},
			{"Connection drops, then tap again", drops, len(drops)},
		} {
			test, err := c.test(ctx, plan.name, plan.trials)
			if err != nil {
				return fmt.Errorf("%s: %w", strings.ToLower(plan.name), err)
			}
			test.Total = plan.total
			result.Tests = append(result.Tests, test)
		}
		return nil
	})
	return result, err
}

func (c *checker) runOnce(ctx context.Context) error {
	before, err := readState(ctx, c.onceURL)
	if err != nil {
		return err
	}
	if c.once, err = c.single(ctx, c.onceURL); err != nil {
		return err
	}
	if len(before.compare(c.once, nil)) == 0 {
		return errors.New("the action changed nothing when it ran once, so there is nothing to check. Is a COMMIT missing?")
	}
	return sandbox.WithCopy(ctx, c.url, func(url string) error {
		again, err := c.single(ctx, url)
		if err != nil {
			return err
		}
		// Values like now() differ on every run, so they say nothing about a second tap.
		for _, d := range c.once.compare(again, c.ignore) {
			c.ignore = append(c.ignore, d.label())
		}
		return nil
	})
}

func (c *checker) single(ctx context.Context, url string) (state, error) {
	events, err := play(ctx, url, [][]Step{c.steps}, nil, 0)
	if err != nil {
		return nil, err
	}
	last := events[len(events)-1]
	if strings.HasPrefix(last.Note, "failed") {
		return nil, fmt.Errorf("the action does not work even once: %s (%s)", last.Note, last.Text)
	}
	return readState(ctx, url)
}

func (c *checker) test(ctx context.Context, name string, trials []trial) (Test, error) {
	test := Test{Name: name}
	for _, trial := range trials {
		err := sandbox.WithCopy(ctx, c.url, func(url string) error {
			events, err := play(ctx, url, [][]Step{c.steps, c.steps}, trial.order, trial.dropAfter)
			if err != nil {
				return err
			}
			got, err := readState(ctx, url)
			if err != nil {
				return err
			}
			var problems []string
			for _, d := range c.once.compare(got, c.ignore) {
				text, err := d.describe(ctx, c.onceURL, url)
				if err != nil {
					return err
				}
				problems = append(problems, text)
			}
			if len(problems) > 0 {
				test.Problem, test.Story = strings.Join(problems, ", "), events
			}
			return nil
		})
		if err != nil {
			return test, err
		}
		test.Tried++
		if test.Problem != "" {
			break
		}
	}
	return test, nil
}
