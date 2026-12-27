package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/PerryAlex-hub/quakebase/examples"
	"github.com/PerryAlex-hub/quakebase/internal/double"
	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/quake"
	"github.com/PerryAlex-hub/quakebase/internal/replay"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

const usage = `Quakebase shakes your database change before real users do.

Usage:
  quakebase demo [--safe | --lossy | --rename | --halfway] [flags]
  quakebase run --setup schema.sql --migration change.sql --traffic traffic.sql [flags]
  quakebase double --setup schema.sql --action pay.sql [flags]
  quakebase double --setup schema.sql --action one.sql --other two.sql [flags]
  quakebase double demo [--owners] [--safe]
  quakebase version

Run "quakebase run --help" to see every flag.
Exit codes: 0 pass, 1 problems found, 2 could not run the test.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	passed, err := execute(ctx, os.Args[1:])
	stop()

	switch {
	case errors.Is(err, flag.ErrHelp):
	case err != nil:
		fmt.Fprintln(os.Stderr, "quakebase:", err)
		os.Exit(2)
	case !passed:
		os.Exit(1)
	}
}

func execute(ctx context.Context, args []string) (bool, error) {
	command := "help"
	if len(args) > 0 {
		command = args[0]
	}
	switch command {
	case "demo", "run":
		out, config, err := parseFlags(command, args[1:])
		if err != nil {
			return false, err
		}
		result, err := quake.Run(ctx, config, os.Stderr)
		if err != nil {
			return false, err
		}
		result.Write(os.Stdout)
		if out.summary != "" {
			var markdown bytes.Buffer
			result.WriteMarkdown(&markdown, out.name)
			if err := os.WriteFile(out.summary, markdown.Bytes(), 0o644); err != nil {
				return false, fmt.Errorf("write the summary: %w", err)
			}
		}
		if out.replay != "" {
			var page bytes.Buffer
			if err := replay.Write(&page, result, out.name); err != nil {
				return false, err
			}
			if err := os.WriteFile(out.replay, page.Bytes(), 0o644); err != nil {
				return false, fmt.Errorf("write the replay: %w", err)
			}
			fmt.Fprintf(os.Stderr, "\nReplay saved. Open %s in your browser.\n", out.replay)
		}
		return len(result.Problems()) == 0, nil
	case "double":
		config, err := parseDouble(args[1:])
		if err != nil {
			return false, err
		}
		result, err := double.Run(ctx, config, os.Stderr)
		if err != nil {
			return false, err
		}
		result.Write(os.Stdout)
		return result.Passed(), nil
	case "version", "--version":
		fmt.Println(version())
		return true, nil
	case "help", "--help", "-h":
		fmt.Print(usage)
		return true, nil
	}
	return false, fmt.Errorf("unknown command %q\n\n%s", command, usage)
}

type output struct {
	name    string
	summary string
	replay  string
}

func parseFlags(command string, args []string) (output, quake.Config, error) {
	var config quake.Config
	var out output
	var setup []string
	var change, traffic, newTraffic string
	var safe, lossy, rename, halfway, setupTransaction bool

	flags := flag.NewFlagSet("quakebase "+command, flag.ContinueOnError)
	if command == "demo" {
		flags.BoolVar(&safe, "safe", false, "run the safe version of the demo migration")
		flags.BoolVar(&lossy, "lossy", false, "run a demo migration that damages data")
		flags.BoolVar(&rename, "rename", false, "run a demo migration that breaks the old app")
		flags.BoolVar(&halfway, "halfway", false, "run a demo migration that is unsafe to run again if it stops")
	} else {
		flags.BoolVar(&setupTransaction, "setup-transaction", false, "run each setup file in its own transaction, like most migration tools")
		flags.Func("setup", "SQL file that creates tables and fake data (repeatable, runs in order)", func(path string) error {
			setup = append(setup, path)
			return nil
		})
		flags.StringVar(&change, "migration", "", "SQL file with the change to test")
		flags.StringVar(&traffic, "traffic", "", "SQL file with the queries users send")
		flags.StringVar(&newTraffic, "new-traffic", "", "optional SQL file with the queries the next version of the app sends")
	}
	flags.StringVar(&out.summary, "summary", "", "also write the report to this file as Markdown")
	flags.StringVar(&out.replay, "replay", "", "also save a replay page to this HTML file")
	flags.IntVar(&config.Users.Users, "users", 50, "users sending queries at the same time")
	flags.DurationVar(&config.Users.Pause, "pause", 50*time.Millisecond, "average pause between a user's queries")
	flags.DurationVar(&config.Users.Timeout, "timeout", 5*time.Second, "how long a user waits before giving up")
	flags.DurationVar(&config.Warmup, "warmup", 3*time.Second, "normal traffic before the migration")
	flags.DurationVar(&config.MaxFreeze, "max-freeze", 500*time.Millisecond, "longest acceptable request during the migration")
	flags.BoolVar(&config.Transaction, "transaction", false, "run the whole migration in one transaction")
	flags.BoolVar(&config.SkipData, "skip-data", false, "skip the check for lost or changed data")
	flags.BoolVar(&config.SkipCompat, "skip-versions", false, "skip the check for old and new app versions")
	flags.BoolVar(&config.SkipStops, "skip-stops", false, "skip the check for stopping halfway")
	flags.Func("allow", "table or table.column that is meant to change (repeatable)", func(value string) error {
		config.Allow = append(config.Allow, value)
		return nil
	})
	sandboxFlags(flags, &config.Sandbox)
	if err := flags.Parse(args); err != nil {
		return out, config, err
	}
	if flags.NArg() > 0 {
		return out, config, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if out.replay != "" {
		config.Cooldown = time.Second
	}

	if command == "demo" {
		out.name = "demo"
		config.Setup, config.Traffic, config.Migration = examples.Schema, examples.Traffic, examples.Dangerous
		chosen := 0
		for _, demo := range []bool{safe, lossy, rename, halfway} {
			if demo {
				chosen++
			}
		}
		switch {
		case chosen > 1:
			return out, config, errors.New("choose only one demo")
		case safe:
			config.Migration = examples.Safe
		case lossy:
			config.Migration = examples.Lossy
		case rename:
			config.Migration, config.NewTraffic = examples.Rename, examples.NewTraffic
		case halfway:
			config.Migration = examples.Halfway
			config.Allow = append(config.Allow, "wallets.balance")
		}
		return out, config, nil
	}

	out.name = filepath.Base(change)
	var err error
	if config.Setup, err = readSetup(setup, setupTransaction); err != nil {
		return out, config, err
	}
	if config.Migration, err = readFile("migration", change); err != nil {
		return out, config, err
	}
	if config.Traffic, err = readFile("traffic", traffic); err != nil {
		return out, config, err
	}
	if newTraffic != "" {
		config.NewTraffic, err = readFile("new-traffic", newTraffic)
	}
	return out, config, err
}

func parseDouble(args []string) (double.Config, error) {
	var config double.Config
	var setup []string
	var action, other string
	var safe, owners, setupTransaction bool

	demo := len(args) > 0 && args[0] == "demo"
	flags := flag.NewFlagSet("quakebase double", flag.ContinueOnError)
	if demo {
		args = args[1:]
		flags.BoolVar(&safe, "safe", false, "run the safe version of the demo")
		flags.BoolVar(&owners, "owners", false, "run a demo where the last two owners of a team leave together")
	} else {
		flags.BoolVar(&setupTransaction, "setup-transaction", false, "run each setup file in its own transaction, like most migration tools")
		flags.Func("setup", "SQL file that creates tables and fake data (repeatable, runs in order)", func(path string) error {
			setup = append(setup, path)
			return nil
		})
		flags.StringVar(&action, "action", "", "SQL file with the steps of one action, such as a payment")
		flags.StringVar(&other, "other", "", "optional SQL file with a second action, done at the same moment as the first instead of repeating it")
	}
	flags.Func("allow", "table or table.column that may change twice (repeatable)", func(value string) error {
		config.Allow = append(config.Allow, value)
		return nil
	})
	flags.IntVar(&config.MaxOrders, "max-orders", 150, "most step orders to try for two taps at the same moment")
	sandboxFlags(flags, &config.Sandbox)
	if err := flags.Parse(args); err != nil {
		return config, err
	}
	if flags.NArg() > 0 {
		return config, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if demo {
		config.Setup, config.Action = examples.DoubleSchema, examples.DoublePay
		switch {
		case owners && safe:
			config.Setup, config.Action, config.Other = examples.OwnersSchema, examples.OwnersSafeAna, examples.OwnersSafeBen
		case owners:
			config.Setup, config.Action, config.Other = examples.OwnersSchema, examples.OwnersAna, examples.OwnersBen
		case safe:
			config.Action = examples.DoubleSafePay
		}
		return config, nil
	}

	var err error
	if config.Setup, err = readSetup(setup, setupTransaction); err != nil {
		return config, err
	}
	if config.Action, err = readFile("action", action); err != nil || other == "" {
		return config, err
	}
	config.Other, err = readFile("other", other)
	return config, err
}

func sandboxFlags(flags *flag.FlagSet, options *sandbox.Options) {
	flags.IntVar(&options.MaxConnections, "max-connections", 100, "database connection limit")
	flags.BoolVar(&options.Docker, "docker", false, "run the temporary Postgres in Docker")
	flags.StringVar(&options.Image, "image", "", "Postgres image, such as pgvector/pgvector:pg16 (needs --docker)")
	flags.StringVar(&options.CPUs, "cpus", "", "CPU limit, such as 0.5 (needs --docker)")
	flags.StringVar(&options.Memory, "memory", "", "memory limit, such as 512m (needs --docker)")
}

func readSetup(paths []string, transaction bool) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("--setup is required")
	}
	var all strings.Builder
	for _, path := range paths {
		sql, err := readFile("setup", path)
		if err != nil {
			return "", err
		}
		if transaction {
			sql = migration.OwnTransaction(sql)
		}
		all.WriteString(sql + "\n;\n")
	}
	return all.String(), nil
}

func readFile(name, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("--%s is required", name)
	}
	content, err := os.ReadFile(path)
	return string(content), err
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}
