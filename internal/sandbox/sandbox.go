package sandbox

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Options struct {
	Docker         bool
	Image          string
	CPUs           string
	Memory         string
	MaxConnections int
}

type Sandbox interface {
	URL() string
	Close() error
}

func Start(ctx context.Context, opts Options) (Sandbox, error) {
	if strings.HasPrefix(opts.Image, "-") {
		return nil, errors.New("--image must be an image name, such as postgres:16-alpine")
	}
	if opts.Docker {
		return startDocker(ctx, opts)
	}
	if opts.CPUs != "" || opts.Memory != "" || opts.Image != "" {
		return nil, errors.New("--image, --cpus and --memory need --docker")
	}
	return startLocal(ctx, opts)
}

func Connect(ctx context.Context, url, appName string) (*pgx.Conn, error) {
	config, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	config.RuntimeParams["application_name"] = appName
	return pgx.ConnectConfig(ctx, config)
}

func waitUntilReady(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	for {
		conn, err := Connect(ctx, url, "quakebase_setup")
		if err == nil {
			return conn.Close(ctx)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("postgres did not become ready: %w", err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

func newPassword() string {
	return rand.Text()
}
