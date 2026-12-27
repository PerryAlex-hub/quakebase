package double

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

type pair struct {
	url      string
	actions  [][]Step
	allow    []string
	expected []expected
}

type expected struct {
	url    string
	state  state
	ignore []string
}

func CheckPair(ctx context.Context, url string, first, second []Step, allow []string, maxOrders int) (Result, error) {
	result := Result{Steps: len(first), Other: len(second)}
	p := &pair{url: url, actions: [][]Step{first, second}, allow: allow}
	err := sandbox.WithCopy(ctx, url, func(firstURL string) error {
		return sandbox.WithCopy(ctx, url, func(secondURL string) error {
			before, err := readState(ctx, url)
			if err != nil {
				return err
			}
			for i, copyURL := range []string{firstURL, secondURL} {
				if err := p.learn(ctx, before, copyURL, i); err != nil {
					return err
				}
				for _, label := range p.expected[i].ignore[len(allow):] {
					if !slices.Contains(result.Ignored, label) {
						result.Ignored = append(result.Ignored, label)
					}
				}
			}
			test, err := p.together(ctx, maxOrders)
			result.Tests = []Test{test}
			return err
		})
	})
	return result, err
}

func (p *pair) learn(ctx context.Context, before state, url string, starts int) error {
	got, err := p.oneByOne(ctx, url, starts)
	if err != nil {
		return err
	}
	want := expected{url: url, state: got, ignore: append([]string{}, p.allow...)}
	err = sandbox.WithCopy(ctx, p.url, func(copyURL string) error {
		again, err := p.oneByOne(ctx, copyURL, starts)
		if err != nil {
			return err
		}
		for _, d := range got.compare(again, want.ignore) {
			want.ignore = append(want.ignore, d.label())
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(before.compare(got, nil)) == 0 {
		return errors.New("the actions changed nothing, so there is nothing to check. Is a COMMIT missing?")
	}
	p.expected = append(p.expected, want)
	return nil
}

func (p *pair) oneByOne(ctx context.Context, url string, starts int) (state, error) {
	order := weave([]int{len(p.actions[starts])}, []int{len(p.actions[1-starts])})
	for i := range order {
		if starts == 1 {
			order[i] = 1 - order[i]
		}
	}
	events, err := play(ctx, url, p.actions, order, 0)
	if err != nil {
		return nil, err
	}
	for _, event := range events {
		if event.Tap == starts+1 && strings.HasPrefix(event.Note, "failed") {
			return nil, fmt.Errorf("action %d does not work even alone: %s (%s)", event.Tap, event.Note, event.Text)
		}
	}
	return readState(ctx, url)
}

func (p *pair) together(ctx context.Context, maxOrders int) (Test, error) {
	test := Test{Name: "Both at the same moment"}
	var list [][]int
	list, test.Total = pairOrders(len(p.actions[0]), len(p.actions[1]), maxOrders)
	for _, order := range list {
		err := sandbox.WithCopy(ctx, p.url, func(url string) error {
			events, err := play(ctx, url, p.actions, order, 0)
			if err != nil {
				return err
			}
			// Postgres cancelled one action to protect the other, and the app gets an error it can retry.
			if slices.ContainsFunc(events, func(e Event) bool { return e.canceled }) {
				return nil
			}
			got, err := readState(ctx, url)
			if err != nil {
				return err
			}
			problem, err := p.problem(ctx, url, got)
			if problem != "" {
				test.Problem, test.Story = problem, events
			}
			return err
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

func (p *pair) problem(ctx context.Context, url string, got state) (string, error) {
	var closest []difference
	var closestURL string
	for _, want := range p.expected {
		differences := want.state.compare(got, want.ignore)
		if len(differences) == 0 {
			return "", nil
		}
		if closest == nil || len(differences) < len(closest) {
			closest, closestURL = differences, want.url
		}
	}
	var problems []string
	for _, d := range closest {
		text, err := d.describe(ctx, closestURL, url)
		if err != nil {
			return "", err
		}
		problems = append(problems, text)
	}
	return strings.Join(problems, ", "), nil
}
