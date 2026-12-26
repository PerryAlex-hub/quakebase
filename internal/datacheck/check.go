package datacheck

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"

	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/jackc/pgx/v5"
)

const (
	appName      = "quakebase_datacheck"
	copyDatabase = "quakebase_copy"
)

type Finding struct {
	Where   string
	Text    string
	Allowed bool
}

type Result struct {
	Ran      bool
	Tables   int
	Rows     int64
	Findings []Finding
	Notes    []string
}

type checker struct {
	conn   *pgx.Conn
	allow  []string
	result Result
}

func Run(ctx context.Context, databaseURL, migrationSQL string, transaction bool, allow []string) (result Result, err error) {
	source, err := url.Parse(databaseURL)
	if err != nil {
		return result, err
	}
	admin, err := sandbox.Connect(ctx, withDatabase(*source, "template1"), appName)
	if err != nil {
		return result, err
	}
	defer admin.Close(context.WithoutCancel(ctx))

	original := source.Path[1:]
	// Postgres refuses to copy a database while anything is connected to it.
	if _, err := admin.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1", original); err != nil {
		return result, err
	}
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", copyDatabase, quote(original))); err != nil {
		return result, fmt.Errorf("copy the database: %w", err)
	}
	defer func() {
		_, dropErr := admin.Exec(ctx, fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", copyDatabase))
		err = errors.Join(err, dropErr)
	}()

	return check(ctx, withDatabase(*source, copyDatabase), migrationSQL, transaction, allow)
}

func check(ctx context.Context, copyURL, migrationSQL string, transaction bool, allow []string) (Result, error) {
	conn, err := sandbox.Connect(ctx, copyURL, appName)
	if err != nil {
		return Result{}, err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	c := &checker{conn: conn, allow: allow}

	before, err := readTables(ctx, conn)
	if err != nil {
		return c.result, err
	}
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+snapshotSchema); err != nil {
		return c.result, err
	}
	rows := make([]int64, len(before))
	for i, table := range before {
		if rows[i], err = takeSnapshot(ctx, conn, table); err != nil {
			return c.result, fmt.Errorf("snapshot %s: %w", table.label(), err)
		}
		c.result.Rows += rows[i]
	}

	if err := migration.Run(ctx, copyURL, appName, migrationSQL, transaction); err != nil {
		c.note("Data was not compared, because the migration failed on a quiet copy.")
		return c.result, ctx.Err()
	}

	after, err := readTables(ctx, conn)
	if err != nil {
		return c.result, err
	}
	for i, table := range before {
		if err := c.compareTable(ctx, table, after, rows[i]); err != nil {
			return c.result, fmt.Errorf("compare %s: %w", table.label(), err)
		}
	}
	c.result.Ran, c.result.Tables = true, len(before)
	return c.result, nil
}

func (c *checker) found(table, column, format string, args ...any) {
	where := table
	if column != "" {
		where += "." + column
	}
	c.result.Findings = append(c.result.Findings, Finding{
		Where:   where,
		Text:    fmt.Sprintf(format, args...),
		Allowed: slices.Contains(c.allow, where) || slices.Contains(c.allow, table),
	})
}

func plural(n int64, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func (c *checker) note(format string, args ...any) {
	c.result.Notes = append(c.result.Notes, fmt.Sprintf(format, args...))
}

func withDatabase(u url.URL, name string) string {
	u.Path = "/" + name
	return u.String()
}
