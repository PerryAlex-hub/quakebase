package watch

import (
	"context"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
	"github.com/jackc/pgx/v5"
)

const interval = 50 * time.Millisecond

const waitingSQL = `
SELECT count(*) FROM pg_stat_activity
WHERE application_name = $1 AND wait_event_type = 'Lock' AND wait_event = 'relation'`

const locksSQL = `
SELECT DISTINCT c.relname::text, l.mode
FROM pg_locks l
JOIN pg_class c ON c.oid = l.relation
JOIN pg_namespace n ON n.oid = c.relnamespace
JOIN pg_stat_activity a ON a.pid = l.pid
WHERE a.application_name = $1 AND l.granted AND c.relkind IN ('r', 'p')
  AND n.nspname NOT LIKE 'pg\_%' AND n.nspname <> 'information_schema'
  AND l.mode IN ('ShareLock', 'ShareRowExclusiveLock', 'ExclusiveLock', 'AccessExclusiveLock')`

type Lock struct {
	Table string
	Mode  string
	First time.Time
	Last  time.Time
}

type lockKey struct{ Table, Mode string }

type Findings struct {
	PeakWaiting int
	Locks       []Lock
}

type Watcher struct {
	conn     *pgx.Conn
	cancel   context.CancelFunc
	done     chan struct{}
	findings Findings
	err      error
}

func Start(ctx context.Context, url string) (*Watcher, error) {
	conn, err := sandbox.Connect(ctx, url, "quakebase_watcher")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	w := &Watcher{conn: conn, cancel: cancel, done: make(chan struct{})}
	go w.loop(ctx)
	return w, nil
}

func (w *Watcher) loop(ctx context.Context) {
	defer close(w.done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	seen := map[lockKey]int{}
	for {
		if err := w.look(ctx, seen); err != nil {
			if ctx.Err() == nil {
				w.err = err
			}
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Watcher) look(ctx context.Context, seen map[lockKey]int) error {
	var waiting int
	if err := w.conn.QueryRow(ctx, waitingSQL, traffic.AppName).Scan(&waiting); err != nil {
		return err
	}
	w.findings.PeakWaiting = max(w.findings.PeakWaiting, waiting)

	rows, err := w.conn.Query(ctx, locksSQL, migration.AppName)
	if err != nil {
		return err
	}
	locks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[lockKey])
	if err != nil {
		return err
	}
	now := time.Now()
	for _, key := range locks {
		at, ok := seen[key]
		if !ok {
			at = len(w.findings.Locks)
			seen[key] = at
			w.findings.Locks = append(w.findings.Locks, Lock{Table: key.Table, Mode: key.Mode, First: now})
		}
		w.findings.Locks[at].Last = now
	}
	return nil
}

func (w *Watcher) Stop() (Findings, error) {
	w.cancel()
	<-w.done
	w.conn.Close(context.Background())
	return w.findings, w.err
}
