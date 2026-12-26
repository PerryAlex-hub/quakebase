package datacheck

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

type pair struct {
	before Column
	after  Column
}

func snapshotName(t Table) string {
	return pgx.Identifier{snapshotSchema, fmt.Sprintf("t%d", t.ID)}.Sanitize()
}

func snapshotColumn(c Column) string {
	return fmt.Sprintf("c%d", c.Number)
}

func takeSnapshot(ctx context.Context, conn *pgx.Conn, t Table) (int64, error) {
	columns := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		columns[i] = fmt.Sprintf("%s::text AS %s", quote(c.Name), snapshotColumn(c))
	}
	tag, err := conn.Exec(ctx, fmt.Sprintf("CREATE UNLOGGED TABLE %s AS SELECT %s FROM %s",
		snapshotName(t), strings.Join(columns, ", "), quote(t.Schema, t.Name)))
	return tag.RowsAffected(), err
}

func (c *Checker) compareTable(ctx context.Context, before Table, after []Table, rows int64) error {
	if rows == 0 {
		return nil
	}
	now, ok := findTable(before, after)
	if !ok {
		c.found(before.label(), "", "lost the whole table and %s", plural(rows, "row"))
		return nil
	}

	var pairs []pair
	for _, column := range before.Columns {
		if match, ok := findColumn(column, before, now); ok {
			pairs = append(pairs, pair{column, match})
			continue
		}
		var values int64
		query := fmt.Sprintf("SELECT count(%s) FROM %s", snapshotColumn(column), snapshotName(before))
		if err := c.conn.QueryRow(ctx, query).Scan(&values); err != nil {
			return err
		}
		if values > 0 {
			c.found(before.label(), column.Name, "lost the whole column and %s", plural(values, "value"))
		}
	}

	var keys, others []pair
	for _, p := range pairs {
		if slices.Contains(before.Key, p.before.Number) {
			keys = append(keys, p)
		} else {
			others = append(others, p)
		}
	}
	if len(keys) == 0 || len(keys) < len(before.Key) {
		return c.compareCounts(ctx, before, now, rows)
	}

	lost, changed, err := c.countChanges(ctx, before, now, keys, others)
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		return c.compareOneByOne(ctx, before, now, keys, others)
	}
	c.reportLost(before, lost)
	for i, p := range others {
		if err := c.reportChanged(ctx, before, now, keys, p, changed[i]); err != nil {
			return err
		}
	}
	return nil
}

func (c *Checker) compareOneByOne(ctx context.Context, before, now Table, keys, others []pair) error {
	lost, _, err := c.countChanges(ctx, before, now, keys, nil)
	if err != nil {
		c.note("Could not match rows in %s: %v", before.label(), err)
		return ctx.Err()
	}
	c.reportLost(before, lost)
	for _, p := range others {
		_, changed, err := c.countChanges(ctx, before, now, keys, []pair{p})
		if err != nil {
			c.note("Could not compare %s.%s: %v", before.label(), p.before.Name, err)
			continue
		}
		if err := c.reportChanged(ctx, before, now, keys, p, changed[0]); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (c *Checker) compareCounts(ctx context.Context, before, now Table, rows int64) error {
	c.note("%s has no usable primary key, so only its row count was compared.", before.label())
	var left int64
	if err := c.conn.QueryRow(ctx, "SELECT count(*) FROM "+quote(now.Schema, now.Name)).Scan(&left); err != nil {
		return err
	}
	c.reportLost(before, rows-left)
	return nil
}

func (c *Checker) countChanges(ctx context.Context, before, now Table, keys, others []pair) (int64, []int64, error) {
	counts := []string{fmt.Sprintf("count(*) FILTER (WHERE a.%s IS NULL)", snapshotColumn(keys[0].before))}
	for _, p := range others {
		counts = append(counts, fmt.Sprintf("count(*) FILTER (WHERE %s)", changedCondition(keys, p)))
	}
	values := make([]int64, len(counts))
	targets := make([]any, len(counts))
	for i := range values {
		targets[i] = &values[i]
	}

	query := "SELECT " + strings.Join(counts, ", ") + join(before, now, keys, others)
	if err := c.conn.QueryRow(ctx, query).Scan(targets...); err != nil {
		return 0, nil, err
	}
	return values[0], values[1:], nil
}

func (c *Checker) reportLost(t Table, lost int64) {
	if lost > 0 {
		c.found(t.label(), "", "lost %s", plural(lost, "row"))
	}
}

func (c *Checker) reportChanged(ctx context.Context, before, now Table, keys []pair, p pair, changed int64) error {
	if changed == 0 {
		return nil
	}
	var old string
	var current *string
	name := snapshotColumn(p.before)
	query := fmt.Sprintf("SELECT b.%s, a.%s %s WHERE %s LIMIT 1", name, name,
		join(before, now, keys, []pair{p}), changedCondition(keys, p))
	if err := c.conn.QueryRow(ctx, query).Scan(&old, &current); err != nil {
		return err
	}
	shown := "NULL"
	if current != nil {
		shown = shorten(*current)
	}
	c.found(before.label(), p.before.Name, "changed %s, such as %s to %s", plural(changed, "value"), shorten(old), shown)
	return nil
}

func changedCondition(keys []pair, p pair) string {
	name := snapshotColumn(p.before)
	return fmt.Sprintf("a.%s IS NOT NULL AND b.%s IS NOT NULL AND b.%s IS DISTINCT FROM a.%s",
		snapshotColumn(keys[0].before), name, name, name)
}

func join(before, now Table, keys, others []pair) string {
	var columns, matches []string
	for _, p := range append(append([]pair{}, keys...), others...) {
		columns = append(columns, fmt.Sprintf("%s AS %s", currentValue(p), snapshotColumn(p.before)))
	}
	for _, p := range keys {
		name := snapshotColumn(p.before)
		matches = append(matches, fmt.Sprintf("a.%s = b.%s", name, name))
	}
	return fmt.Sprintf(" FROM %s b LEFT JOIN (SELECT %s FROM %s) a ON %s", snapshotName(before),
		strings.Join(columns, ", "), quote(now.Schema, now.Name), strings.Join(matches, " AND "))
}

func currentValue(p pair) string {
	name := quote(p.after.Name)
	if p.before.Type == p.after.Type {
		return name + "::text"
	}
	// Going back to the old type stops 1 and 1.00 from looking like a change.
	return fmt.Sprintf("(%s::%s)::text", name, p.before.Type)
}

func quote(parts ...string) string {
	return pgx.Identifier(parts).Sanitize()
}

func shorten(value string) string {
	const limit = 40
	if runes := []rune(value); len(runes) > limit {
		value = string(runes[:limit]) + "..."
	}
	return fmt.Sprintf("%q", value)
}
