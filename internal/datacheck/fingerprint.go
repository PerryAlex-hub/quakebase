package datacheck

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

type Fingerprint map[string]string

func TakeFingerprint(ctx context.Context, url string) (Fingerprint, error) {
	conn, err := sandbox.Connect(ctx, url, "quakebase_fingerprint")
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.WithoutCancel(ctx))

	tables, err := readTables(ctx, conn)
	if err != nil {
		return nil, err
	}
	prints := Fingerprint{}
	for _, table := range tables {
		var columns []string
		for _, column := range table.Columns {
			columns = append(columns, quote(column.Name))
		}
		slices.Sort(columns)

		var sum string
		query := fmt.Sprintf("SELECT count(*) || ':' || coalesce(sum(hashtextextended(ROW(%s)::text, 0)), 0) FROM %s",
			strings.Join(columns, ", "), quote(table.Schema, table.Name))
		if err := conn.QueryRow(ctx, query).Scan(&sum); err != nil {
			return nil, fmt.Errorf("fingerprint %s: %w", table.label(), err)
		}
		prints[table.label()] = strings.Join(columns, ",") + ":" + sum
	}
	return prints, nil
}

func (f Fingerprint) Differences(other Fingerprint) []string {
	var tables []string
	for table, sum := range f {
		if other[table] != sum {
			tables = append(tables, table)
		}
	}
	for table := range other {
		if _, ok := f[table]; !ok {
			tables = append(tables, table)
		}
	}
	slices.Sort(tables)
	return tables
}
