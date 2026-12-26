package datacheck

import (
	"context"
	"fmt"
	"slices"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/jackc/pgx/v5"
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

type Checker struct {
	conn   *pgx.Conn
	allow  []string
	tables []Table
	rows   []int64
	result Result
}

func Save(ctx context.Context, url string, allow []string) (*Checker, error) {
	conn, err := sandbox.Connect(ctx, url, "quakebase_datacheck")
	if err != nil {
		return nil, err
	}
	c := &Checker{conn: conn, allow: allow}
	if err := c.save(ctx); err != nil {
		c.Close(ctx)
		return nil, err
	}
	return c, nil
}

func (c *Checker) save(ctx context.Context) error {
	var err error
	if c.tables, err = readTables(ctx, c.conn); err != nil {
		return err
	}
	if _, err := c.conn.Exec(ctx, "CREATE SCHEMA "+snapshotSchema); err != nil {
		return err
	}
	for _, table := range c.tables {
		rows, err := takeSnapshot(ctx, c.conn, table)
		if err != nil {
			return fmt.Errorf("snapshot %s: %w", table.label(), err)
		}
		c.rows = append(c.rows, rows)
		c.result.Rows += rows
	}
	return nil
}

func (c *Checker) Compare(ctx context.Context) (Result, error) {
	after, err := readTables(ctx, c.conn)
	if err != nil {
		return c.result, err
	}
	for i, table := range c.tables {
		if err := c.compareTable(ctx, table, after, c.rows[i]); err != nil {
			return c.result, fmt.Errorf("compare %s: %w", table.label(), err)
		}
	}
	c.result.Ran, c.result.Tables = true, len(c.tables)
	return c.result, nil
}

func (c *Checker) Close(ctx context.Context) {
	c.conn.Close(context.WithoutCancel(ctx))
}

func (c *Checker) found(table, column, format string, args ...any) {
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

func (c *Checker) note(format string, args ...any) {
	c.result.Notes = append(c.result.Notes, fmt.Sprintf(format, args...))
}

func plural(n int64, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
