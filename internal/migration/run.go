package migration

import (
	"context"
	"fmt"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

const AppName = "quakebase_migration"

func Run(ctx context.Context, url, appName, sql string, transaction bool) error {
	statements := Split(sql)
	if len(statements) == 0 {
		return fmt.Errorf("no SQL statements found")
	}
	if transaction {
		statements = append(append([]string{"BEGIN"}, statements...), "COMMIT")
	}

	conn, err := sandbox.Connect(ctx, url, appName)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))

	for _, statement := range statements {
		if _, err := conn.PgConn().Exec(ctx, statement).ReadAll(); err != nil {
			return fmt.Errorf("%w\nstatement: %s", err, statement)
		}
	}
	return nil
}
