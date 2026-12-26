package compat

import (
	"context"
	"errors"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Column struct {
	Name string
	Type string
}

type Outcome struct {
	Query   string
	Err     error
	Columns []Column
}

func Probe(ctx context.Context, url string, queries []traffic.Query) ([]Outcome, error) {
	conn, err := sandbox.Connect(ctx, url, "quakebase_compat")
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.WithoutCancel(ctx))

	var outcomes []Outcome
	for _, query := range queries {
		fields, queryErr, err := try(ctx, conn, query.SQL)
		if err != nil {
			return nil, err
		}
		columns, err := describe(ctx, conn, fields)
		if err != nil {
			return nil, err
		}
		outcomes = append(outcomes, Outcome{Query: query.Name, Err: queryErr, Columns: columns})
	}
	return outcomes, nil
}

func try(ctx context.Context, conn *pgx.Conn, sql string) (fields []pgconn.FieldDescription, queryErr, err error) {
	if _, err := conn.Exec(ctx, "BEGIN"); err != nil {
		return nil, nil, err
	}
	results, queryErr := conn.PgConn().Exec(ctx, sql).ReadAll()
	for _, result := range results {
		if len(result.FieldDescriptions) > 0 {
			fields = result.FieldDescriptions
		}
	}
	var pgErr *pgconn.PgError
	if queryErr != nil && !errors.As(queryErr, &pgErr) {
		return nil, nil, queryErr
	}
	_, err = conn.Exec(ctx, "ROLLBACK")
	return fields, queryErr, err
}

func describe(ctx context.Context, conn *pgx.Conn, fields []pgconn.FieldDescription) ([]Column, error) {
	columns := make([]Column, len(fields))
	for i, field := range fields {
		columns[i].Name = field.Name
		err := conn.QueryRow(ctx, "SELECT format_type($1, NULL)", field.DataTypeOID).Scan(&columns[i].Type)
		if err != nil {
			return nil, err
		}
	}
	return columns, nil
}
