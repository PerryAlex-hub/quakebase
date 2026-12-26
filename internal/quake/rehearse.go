package quake

import (
	"context"
	"fmt"

	"github.com/PerryAlex-hub/quakebase/internal/compat"
	"github.com/PerryAlex-hub/quakebase/internal/datacheck"
	"github.com/PerryAlex-hub/quakebase/internal/halfway"
	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
)

type rehearsal struct {
	data   datacheck.Result
	compat compat.Result
	before compat.Outcomes
	saved  []int
	clean  datacheck.Fingerprint
	failed bool
}

func rehearse(ctx context.Context, url string, config Config, old, new []traffic.Query) (rehearsal, error) {
	var r rehearsal
	err := sandbox.WithCopy(ctx, url, func(copyURL string) error {
		var checker *datacheck.Checker
		var outcomes compat.Outcomes
		var err error

		if !config.SkipData {
			if checker, err = datacheck.Save(ctx, copyURL, config.Allow); err != nil {
				return fmt.Errorf("data check: %w", err)
			}
			defer checker.Close(ctx)
		}
		if !config.SkipCompat {
			if outcomes.OldBefore, outcomes.NewBefore, err = probe(ctx, copyURL, old, new); err != nil {
				return err
			}
		}

		r.before = outcomes
		if r.saved, err = migration.Run(ctx, copyURL, "quakebase_rehearsal", config.statements()); err != nil {
			r.failed = true
			return ctx.Err()
		}

		if checker != nil {
			if r.data, err = checker.Compare(ctx); err != nil {
				return fmt.Errorf("data check: %w", err)
			}
		}
		if !config.SkipCompat {
			if outcomes.OldAfter, outcomes.NewAfter, err = probe(ctx, copyURL, old, new); err != nil {
				return err
			}
			r.compat = compat.Judge(outcomes)
		}
		if !config.SkipStops && halfway.NeedsCheck(config.statements(), r.saved) {
			r.clean, err = datacheck.TakeFingerprint(ctx, copyURL)
		}
		return err
	})
	return r, err
}

func probe(ctx context.Context, url string, old, new []traffic.Query) ([]compat.Outcome, []compat.Outcome, error) {
	oldOutcomes, err := compat.Probe(ctx, url, old)
	if err != nil {
		return nil, nil, fmt.Errorf("old app check: %w", err)
	}
	newOutcomes, err := compat.Probe(ctx, url, new)
	if err != nil {
		return nil, nil, fmt.Errorf("new app check: %w", err)
	}
	return oldOutcomes, newOutcomes, nil
}
