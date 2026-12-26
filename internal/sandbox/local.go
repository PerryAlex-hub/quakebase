package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	embedded "github.com/fergusstrange/embedded-postgres"
)

type local struct {
	postgres *embedded.EmbeddedPostgres
	url      string
	dir      string
	binaries binaries
}

func startLocal(ctx context.Context, opts Options) (Sandbox, error) {
	if os.Geteuid() == 0 {
		return nil, fmt.Errorf("postgres refuses to run as root: use a normal user or --docker")
	}

	port, err := freePort()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "quakebase-")
	if err != nil {
		return nil, err
	}

	// The library writes its log to the default temp folder, so point that at ours.
	defer setTempDir(dir)()

	binaries, err := findBinaries()
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}

	var logs bytes.Buffer
	config := embedded.DefaultConfig().
		Version(embedded.V16).
		Port(uint32(port)).
		Password(newPassword()).
		CachePath(binaries.unpacked).
		BinariesPath(binaries.path()).
		RuntimePath(filepath.Join(dir, "runtime")).
		DataPath(filepath.Join(dir, "data")).
		StartTimeout(60 * time.Second).
		StartParameters(map[string]string{
			"max_connections":  strconv.Itoa(opts.MaxConnections),
			"listen_addresses": "localhost",
		}).
		Logger(&logs)

	var postgres *embedded.EmbeddedPostgres
	err = retryDownload(ctx, retryWaits, func(source string) error {
		postgres = embedded.NewDatabase(config.BinaryRepositoryURL(source))
		return postgres.Start()
	})
	if err != nil {
		os.RemoveAll(dir)
		os.RemoveAll(binaries.unpacked)
		return nil, fmt.Errorf("start postgres: %w\n%s", err, logs.String())
	}

	s := &local{postgres: postgres, url: config.GetConnectionURL() + "?sslmode=disable", dir: dir, binaries: binaries}
	if err := waitUntilReady(ctx, s.url); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func setTempDir(dir string) (restore func()) {
	previous, existed := os.LookupEnv("TMPDIR")
	os.Setenv("TMPDIR", dir)
	return func() {
		if existed {
			os.Setenv("TMPDIR", previous)
		} else {
			os.Unsetenv("TMPDIR")
		}
	}
}

func (l *local) URL() string { return l.url }

func (l *local) Close() error {
	stopErr := l.postgres.Stop()
	l.binaries.save()
	if err := os.RemoveAll(l.dir); err != nil {
		return fmt.Errorf("remove %s: %w", l.dir, err)
	}
	return stopErr
}
