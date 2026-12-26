package traffic

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/jackc/pgx/v5"
)

const AppName = "quakebase_user"

type Result struct {
	User  int
	Query string
	Start time.Time
	Took  time.Duration
	Err   error
}

type Options struct {
	Users   int
	Pause   time.Duration
	Timeout time.Duration
}

type Crowd struct {
	conns   []*pgx.Conn
	stop    chan struct{}
	wg      sync.WaitGroup
	results [][]Result
}

func Start(ctx context.Context, url string, queries []Query, opts Options) (*Crowd, error) {
	c := &Crowd{stop: make(chan struct{}), results: make([][]Result, opts.Users)}
	for range opts.Users {
		conn, err := sandbox.Connect(ctx, url, AppName)
		if err == nil {
			c.conns = append(c.conns, conn)
			_, err = conn.Exec(ctx, fmt.Sprintf("SET statement_timeout = %d", opts.Timeout.Milliseconds()))
		}
		if err != nil {
			c.closeAll()
			return nil, fmt.Errorf("connect user %d: %w", len(c.conns), err)
		}
	}
	for i := range c.conns {
		c.wg.Go(func() { c.results[i] = c.user(ctx, i, queries, opts.Pause) })
	}
	return c, nil
}

func (c *Crowd) user(ctx context.Context, id int, queries []Query, pause time.Duration) []Result {
	conn := c.conns[id]
	var results []Result
	for {
		wait := time.Duration(float64(pause) * (0.5 + rand.Float64()))
		select {
		case <-c.stop:
			return results
		case <-ctx.Done():
			return results
		case <-time.After(wait):
		}

		query := queries[rand.IntN(len(queries))]
		start := time.Now()
		_, err := conn.PgConn().Exec(ctx, query.SQL).ReadAll()
		if ctx.Err() != nil {
			return results
		}
		results = append(results, Result{User: id, Query: query.Name, Start: start, Took: time.Since(start), Err: err})
		if conn.IsClosed() {
			return results
		}
	}
}

func (c *Crowd) Stop() []Result {
	close(c.stop)
	c.wg.Wait()
	c.closeAll()

	var all []Result
	for _, results := range c.results {
		all = append(all, results...)
	}
	return all
}

func (c *Crowd) closeAll() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, conn := range c.conns {
		conn.Close(ctx)
	}
}
