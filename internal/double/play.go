package double

import (
	"context"
	"errors"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	appName = "quakebase_double"
	idle    = 'I'
)

const waited = "waited for the other tap"

type Event struct {
	canceled bool
	Tap      int
	Text     string
	Note     string
}

type outcome struct {
	rows int64
	err  error
}

type tap struct {
	number  int
	conn    *pgx.Conn
	steps   []Step
	next    int
	event   int
	pending chan outcome
	done    bool
}

type player struct {
	watcher *pgx.Conn
	taps    []*tap
	events  []Event
}

func play(ctx context.Context, url string, actions [][]Step, order []int, dropAfter int) ([]Event, error) {
	ctx, cancel := context.WithCancel(ctx)
	p := &player{}
	defer func() {
		cancel()
		p.close()
	}()

	var err error
	if p.watcher, err = sandbox.Connect(ctx, url, appName); err != nil {
		return nil, err
	}
	for i, steps := range actions {
		conn, err := sandbox.Connect(ctx, url, appName)
		if err != nil {
			return nil, err
		}
		p.taps = append(p.taps, &tap{number: i + 1, conn: conn, steps: steps})
		if _, err := conn.Exec(ctx, "SET statement_timeout = '10s'"); err != nil {
			return nil, err
		}
	}

	for i, who := range order {
		if dropAfter > 0 && i == dropAfter {
			p.drop(p.taps[0])
		}
		if err := p.turn(ctx, p.taps[who]); err != nil {
			return nil, err
		}
	}
	return p.events, p.finish(ctx)
}

func (p *player) finish(ctx context.Context) error {
	for {
		working := false
		for _, t := range p.taps {
			if err := p.turn(ctx, t); err != nil {
				return err
			}
			working = working || !t.done
		}
		if !working {
			return nil
		}
	}
}

func (p *player) turn(ctx context.Context, t *tap) error {
	if t.done {
		return nil
	}
	if t.pending == nil {
		p.start(ctx, t)
	}
	for {
		select {
		case result := <-t.pending:
			t.pending = nil
			return p.record(ctx, t, result)
		case <-time.After(5 * time.Millisecond):
		}
		var blocked bool
		err := p.watcher.QueryRow(ctx, "SELECT cardinality(pg_blocking_pids($1)) > 0", int32(t.conn.PgConn().PID())).Scan(&blocked)
		if err != nil {
			return err
		}
		if blocked {
			p.events[t.event].Note = waited
			return nil
		}
	}
}

func (p *player) start(ctx context.Context, t *tap) {
	step := t.steps[t.next]
	t.event = len(p.events)
	p.events = append(p.events, Event{Tap: t.number, Text: step.Text})
	pending := make(chan outcome, 1)
	t.pending = pending
	go func() {
		results, err := t.conn.PgConn().Exec(ctx, step.SQL).ReadAll()
		var rows int64
		if len(results) > 0 {
			rows = results[len(results)-1].CommandTag.RowsAffected()
		}
		pending <- outcome{rows, err}
	}()
}

func (p *player) record(ctx context.Context, t *tap, result outcome) error {
	step := t.steps[t.next]
	t.next++
	event := &p.events[t.event]

	var pgErr *pgconn.PgError
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.As(result.err, &pgErr):
		event.Note = "failed: " + pgErr.Message
		event.canceled = pgErr.Code == "40P01" || pgErr.Code == "40001"
		t.done = true
	case result.err != nil:
		return result.err
	case step.stops(result.rows):
		event.Note = "stopped here"
		t.done = true
	default:
		t.done = t.next == len(t.steps)
	}
	if t.done && t.conn.PgConn().TxStatus() != idle {
		_, err := t.conn.Exec(ctx, "ROLLBACK")
		return err
	}
	return nil
}

func (p *player) drop(t *tap) {
	if t.done {
		return
	}
	t.done = true
	p.events = append(p.events, Event{Tap: t.number, Text: "connection lost"})
	closeConn(t.conn)
}

func (p *player) close() {
	for _, t := range p.taps {
		if t.pending != nil {
			<-t.pending
		}
		closeConn(t.conn)
	}
	if p.watcher != nil {
		closeConn(p.watcher)
	}
}

func closeConn(conn *pgx.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn.Close(ctx)
}
