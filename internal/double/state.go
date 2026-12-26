package double

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/jackc/pgx/v5"
)

const exampleLimit = 100000

// Generated ids skip numbers after a rollback, so they and columns that point to them are not compared.
const columnsSQL = `
WITH RECURSIVE generated AS (
  SELECT a.attrelid, a.attnum
  FROM pg_attribute a
  LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
  WHERE a.attidentity <> '' OR pg_get_expr(d.adbin, d.adrelid) LIKE 'nextval(%'
  UNION
  SELECT f.conrelid, f.conkey[k]
  FROM pg_constraint f
  CROSS JOIN LATERAL generate_subscripts(f.conkey, 1) AS k
  JOIN generated g ON g.attrelid = f.confrelid AND g.attnum = f.confkey[k]
  WHERE f.contype = 'f'
)
SELECT n.nspname::text, c.relname::text,
  coalesce(array_agg(a.attname::text ORDER BY a.attnum) FILTER (
    WHERE a.attnum IS NOT NULL AND (a.attrelid, a.attnum) NOT IN (SELECT attrelid, attnum FROM generated)), '{}')
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition
  AND n.nspname NOT LIKE 'pg\_%' AND n.nspname <> 'information_schema'
GROUP BY 1, 2 ORDER BY 1, 2`

type table struct {
	Schema  string
	Name    string
	Columns []string
}

type contents struct {
	table  table
	rows   int64
	values map[string]string
}

type state map[string]contents

type difference struct {
	table  table
	column string
	want   int64
	got    int64
}

func (t table) label() string {
	if t.Schema == "public" {
		return t.Name
	}
	return t.Schema + "." + t.Name
}

func (d difference) label() string {
	if d.column == "" {
		return d.table.label()
	}
	return d.table.label() + "." + d.column
}

func readState(ctx context.Context, url string) (state, error) {
	conn, err := sandbox.Connect(ctx, url, appName)
	if err != nil {
		return nil, err
	}
	defer closeConn(conn)

	rows, err := conn.Query(ctx, columnsSQL)
	if err != nil {
		return nil, err
	}
	tables, err := pgx.CollectRows(rows, pgx.RowToStructByPos[table])
	if err != nil {
		return nil, err
	}

	result := state{}
	for _, t := range tables {
		sums := []string{}
		for _, column := range t.Columns {
			name := pgx.Identifier{column}.Sanitize()
			sums = append(sums, fmt.Sprintf("count(%[1]s) || ':' || coalesce(sum(hashtextextended(%[1]s::text, 0)), 0)", name))
		}
		query := fmt.Sprintf("SELECT count(*), ARRAY[%s]::text[] FROM %s",
			strings.Join(sums, ", "), pgx.Identifier{t.Schema, t.Name}.Sanitize())

		found := contents{table: t, values: map[string]string{}}
		var values []string
		if err := conn.QueryRow(ctx, query).Scan(&found.rows, &values); err != nil {
			return nil, fmt.Errorf("read %s: %w", t.label(), err)
		}
		for i, column := range t.Columns {
			found.values[column] = values[i]
		}
		result[t.label()] = found
	}
	return result, nil
}

func (want state) compare(got state, ignore []string) []difference {
	var differences []difference
	add := func(d difference) {
		if !slices.Contains(ignore, d.label()) {
			differences = append(differences, d)
		}
	}
	for label, before := range want {
		after := got[label]
		if slices.Contains(ignore, label) {
			continue
		}
		if before.rows != after.rows {
			add(difference{table: before.table, want: before.rows, got: after.rows})
			continue
		}
		for _, column := range before.table.Columns {
			if before.values[column] != after.values[column] {
				add(difference{table: before.table, column: column})
			}
		}
	}
	slices.SortFunc(differences, func(a, b difference) int { return strings.Compare(a.label(), b.label()) })
	return differences
}

func (d difference) describe(ctx context.Context, wantURL, gotURL string) (string, error) {
	if d.column == "" {
		return fmt.Sprintf("%s has %s instead of %d", d.label(), plural(d.got, "row"), d.want), nil
	}
	want, err := d.countValues(ctx, wantURL)
	if err != nil {
		return "", err
	}
	got, err := d.countValues(ctx, gotURL)
	if err != nil {
		return "", err
	}
	right, wrong := onlyIn(want, got), onlyIn(got, want)
	if len(right) == 1 && len(wrong) == 1 {
		return fmt.Sprintf("%s is %s instead of %s", d.label(), wrong[0], right[0]), nil
	}
	return d.label() + " has different values", nil
}

func (d difference) countValues(ctx context.Context, url string) (map[string]int64, error) {
	conn, err := sandbox.Connect(ctx, url, appName)
	if err != nil {
		return nil, err
	}
	defer closeConn(conn)
	query := fmt.Sprintf("SELECT coalesce(%s::text, 'empty'), count(*) FROM %s GROUP BY 1 LIMIT %d",
		pgx.Identifier{d.column}.Sanitize(), pgx.Identifier{d.table.Schema, d.table.Name}.Sanitize(), exampleLimit+1)
	rows, err := conn.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	counts := map[string]int64{}
	var value string
	var count int64
	_, err = pgx.ForEachRow(rows, []any{&value, &count}, func() error {
		counts[value] = count
		return nil
	})
	if len(counts) > exampleLimit {
		return map[string]int64{}, err
	}
	return counts, err
}

func onlyIn(a, b map[string]int64) []string {
	var values []string
	for value, count := range a {
		if count > b[value] {
			values = append(values, shorten(value))
		}
	}
	return values
}

func plural(n int64, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
