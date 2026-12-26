package datacheck

import (
	"context"

	"github.com/jackc/pgx/v5"
)

const snapshotSchema = "quakebase_before"

type Column struct {
	Number int16
	Name   string
	Type   string
}

type Table struct {
	ID      uint32
	Schema  string
	Name    string
	Columns []Column
	Key     []int16
}

func (t Table) label() string {
	if t.Schema == "public" {
		return t.Name
	}
	return t.Schema + "." + t.Name
}

func readTables(ctx context.Context, conn *pgx.Conn) ([]Table, error) {
	rows, err := conn.Query(ctx, `
		SELECT c.oid, n.nspname::text, c.relname::text
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition AND c.relpersistence <> 't'
		  AND n.nspname NOT LIKE 'pg\_%' AND n.nspname NOT IN ('information_schema', $1)
		ORDER BY 2, 3`, snapshotSchema)
	if err != nil {
		return nil, err
	}
	tables, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Table, error) {
		var t Table
		return t, row.Scan(&t.ID, &t.Schema, &t.Name)
	})
	if err != nil {
		return nil, err
	}

	for i := range tables {
		t := &tables[i]
		if t.Columns, err = readColumns(ctx, conn, t.ID); err != nil {
			return nil, err
		}
		rows, err := conn.Query(ctx, `
			SELECT unnest(conkey) FROM pg_constraint WHERE conrelid = $1 AND contype = 'p'`, t.ID)
		if err != nil {
			return nil, err
		}
		if t.Key, err = pgx.CollectRows(rows, pgx.RowTo[int16]); err != nil {
			return nil, err
		}
	}
	return tables, nil
}

func readColumns(ctx context.Context, conn *pgx.Conn, table uint32) ([]Column, error) {
	rows, err := conn.Query(ctx, `
		SELECT attnum, attname::text, format_type(atttypid, atttypmod)
		FROM pg_attribute
		WHERE attrelid = $1 AND attnum > 0 AND NOT attisdropped
		ORDER BY attnum`, table)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Column])
}

func findTable(before Table, after []Table) (Table, bool) {
	for _, t := range after {
		if t.ID == before.ID {
			return t, true
		}
	}
	for _, t := range after {
		if t.Schema == before.Schema && t.Name == before.Name {
			return t, true
		}
	}
	return Table{}, false
}

func findColumn(before Column, tableBefore, tableAfter Table) (Column, bool) {
	if tableBefore.ID == tableAfter.ID {
		for _, c := range tableAfter.Columns {
			if c.Number == before.Number {
				return c, true
			}
		}
	}
	for _, c := range tableAfter.Columns {
		if c.Name == before.Name {
			return c, true
		}
	}
	return Column{}, false
}
