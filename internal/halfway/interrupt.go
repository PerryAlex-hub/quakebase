package halfway

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/jackc/pgx/v5"
)

const tablesSQL = `
SELECT n.nspname::text, c.relname::text
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'p') AND n.nspname NOT LIKE 'pg\_%' AND n.nspname <> 'information_schema'`

func interrupt(ctx context.Context, url, statement string) (interrupted bool, err error) {
	blocker, err := sandbox.Connect(ctx, url, "quakebase_blocker")
	if err != nil {
		return false, err
	}
	defer blocker.Close(context.WithoutCancel(ctx))
	if err := holdAllTables(ctx, blocker); err != nil {
		return false, err
	}

	worker, err := sandbox.Connect(ctx, url, "quakebase_halfway")
	if err != nil {
		return false, err
	}
	defer worker.Close(context.WithoutCancel(ctx))

	done := make(chan error, 1)
	go func() {
		_, err := worker.PgConn().Exec(ctx, statement).ReadAll()
		done <- err
	}()

	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return false, err
		case <-ticker.C:
		}
		var cancelled bool
		err := blocker.QueryRow(ctx, `
			SELECT coalesce(bool_or(pg_cancel_backend(pid)), false) FROM pg_stat_activity
			WHERE pid = $1 AND wait_event_type = 'Lock'`, worker.PgConn().PID()).Scan(&cancelled)
		if err != nil {
			return false, errors.Join(err, blocker.Close(context.WithoutCancel(ctx)), <-done)
		}
		if cancelled {
			return <-done != nil, ctx.Err()
		}
	}
}

func holdAllTables(ctx context.Context, conn *pgx.Conn) error {
	rows, err := conn.Query(ctx, tablesSQL)
	if err != nil {
		return err
	}
	names, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (string, error) {
		var schema, table string
		err := row.Scan(&schema, &table)
		return pgx.Identifier{schema, table}.Sanitize(), err
	})
	if err != nil || len(names) == 0 {
		return err
	}
	if _, err := conn.Exec(ctx, "BEGIN"); err != nil {
		return err
	}
	// CONCURRENTLY waits for open writes, which gives us a moment to stop it.
	_, err = conn.Exec(ctx, "LOCK TABLE "+strings.Join(names, ", ")+" IN ROW EXCLUSIVE MODE")
	return err
}

func brokenIndexes(ctx context.Context, url string) ([]string, error) {
	conn, err := sandbox.Connect(ctx, url, "quakebase_halfway")
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	rows, err := conn.Query(ctx, `
		SELECT c.relname::text FROM pg_index i
		JOIN pg_class c ON c.oid = i.indexrelid
		WHERE NOT i.indisvalid AND c.relkind = 'i' ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
