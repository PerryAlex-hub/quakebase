package quake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/halfway"
	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/report"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
	"github.com/PerryAlex-hub/quakebase/internal/watch"
)

const reservedConnections = 10

type Config struct {
	Setup       string
	Migration   string
	Traffic     string
	NewTraffic  string
	Transaction bool
	SkipData    bool
	SkipCompat  bool
	SkipStops   bool
	Allow       []string
	Warmup      time.Duration
	Cooldown    time.Duration
	MaxFreeze   time.Duration
	Users       traffic.Options
	Sandbox     sandbox.Options
}

func (c Config) statements() []string { return migration.Statements(c.Migration, c.Transaction) }

func (c Config) validate() error {
	switch {
	case c.Users.Users < 1:
		return errors.New("--users must be at least 1")
	case c.Users.Users > c.Sandbox.MaxConnections-reservedConnections:
		return fmt.Errorf("--users must be at least %d below --max-connections", reservedConnections)
	case c.Users.Pause < 0 || c.Warmup < 0:
		return errors.New("--pause and --warmup cannot be negative")
	case c.Users.Timeout < time.Millisecond || c.MaxFreeze <= 0:
		return errors.New("--timeout and --max-freeze must be positive")
	case len(migration.Split(c.Migration)) == 0:
		return errors.New("the migration has no SQL statements")
	}
	return nil
}

func Run(ctx context.Context, config Config, log io.Writer) (result report.Report, err error) {
	if err := config.validate(); err != nil {
		return result, err
	}
	queries, err := traffic.Parse(config.Traffic)
	if err != nil {
		return result, fmt.Errorf("traffic: %w", err)
	}
	var newQueries []traffic.Query
	if config.NewTraffic != "" {
		if newQueries, err = traffic.Parse(config.NewTraffic); err != nil {
			return result, fmt.Errorf("new traffic: %w", err)
		}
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

	var practice rehearsal
	if !config.SkipData || !config.SkipCompat || !config.SkipStops {
		fmt.Fprintln(log, "Checking data and app versions on a quiet copy...")
		if practice, err = rehearse(ctx, box.URL(), config, queries, newQueries); err != nil {
			return result, err
		}
	}
	before := practice.before.OldBefore
	if practice.compat.Ran && !practice.compat.OldWorks() && practice.compat.NewWorksEarly() {
		queries, before = newQueries, practice.before.NewBefore
	}

	var stops halfway.Result
	if !config.SkipStops && !practice.failed {
		fmt.Fprintln(log, "Stopping the migration halfway on more copies...")
		input := halfway.Input{
			URL:        box.URL(),
			Statements: config.statements(),
			Saved:      practice.saved,
			Clean:      practice.clean,
			Known:      practice.compat.OldOnNew,
		}
		if !config.SkipCompat {
			input.Queries, input.Before = queries, before
		}
		if stops, err = halfway.Check(ctx, input); err != nil {
			return result, err
		}
	}

	fmt.Fprintf(log, "Sending traffic from %d users...\n", config.Users.Users)
	crowd, err := traffic.Start(ctx, box.URL(), queries, config.Users)
	if err != nil {
		return result, err
	}
	if err := sleep(ctx, config.Warmup); err != nil {
		crowd.Stop()
		return result, err
	}

	watcher, err := watch.Start(ctx, box.URL())
	if err != nil {
		crowd.Stop()
		return result, err
	}

	fmt.Fprintln(log, "Running the migration...")
	start := time.Now()
	_, migrationErr := migration.Run(ctx, box.URL(), migration.AppName, config.statements())
	end := time.Now()

	findings, watchErr := watcher.Stop()
	_ = sleep(ctx, config.Cooldown)
	results := crowd.Stop()
	if err := errors.Join(ctx.Err(), watchErr); err != nil {
		return result, err
	}

	return report.Build(report.Input{
		Results:      results,
		Findings:     findings,
		Data:         practice.data,
		Compat:       practice.compat,
		Stops:        stops,
		CopyFailed:   practice.failed,
		Start:        start,
		End:          end,
		MigrationErr: migrationErr,
		Users:        config.Users.Users,
		MaxFreeze:    config.MaxFreeze,
	}), nil
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
