package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
)

var copies atomic.Int64

func WithCopy(ctx context.Context, databaseURL string, use func(copyURL string) error) (err error) {
	source, err := url.Parse(databaseURL)
	if err != nil {
		return err
	}
	admin, err := Connect(ctx, withDatabase(*source, "template1"), "quakebase_copy")
	if err != nil {
		return err
	}
	defer admin.Close(context.WithoutCancel(ctx))

	copyName := fmt.Sprintf("quakebase_copy_%d", copies.Add(1))
	original := strings.TrimPrefix(source.Path, "/")
	// Postgres refuses to copy a database while anything is connected to it.
	if _, err := admin.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1", original); err != nil {
		return err
	}
	create := fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", copyName, pgx.Identifier{original}.Sanitize())
	if _, err := admin.Exec(ctx, create); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	defer func() {
		_, dropErr := admin.Exec(ctx, fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", copyName))
		err = errors.Join(err, dropErr)
	}()

	return use(withDatabase(*source, copyName))
}

func withDatabase(u url.URL, name string) string {
	u.Path = "/" + name
	return u.String()
}
