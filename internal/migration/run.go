package migration

import (
	"context"
	"errors"
	"fmt"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

const AppName = "quakebase_migration"

const idle = 'I'

func Statements(sql string, transaction bool) []string {
	statements := Split(sql)
	if transaction && len(statements) > 0 {
		return append(append([]string{"BEGIN"}, statements...), "COMMIT")
	}
	return statements
}

func Run(ctx context.Context, url, appName string, statements []string) (saved []int, err error) {
	if len(statements) == 0 {
		return nil, errors.New("no SQL statements found")
	}
	conn, err := sandbox.Connect(ctx, url, appName)
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.WithoutCancel(ctx))

	for i, statement := range statements {
		if _, err := conn.PgConn().Exec(ctx, statement).ReadAll(); err != nil {
			return saved, fmt.Errorf("%w\nstatement: %s", err, statement)
		}
		if conn.PgConn().TxStatus() == idle {
			saved = append(saved, i+1)
		}
	}
	return saved, nil
}
