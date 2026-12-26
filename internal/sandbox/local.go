package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	embedded "github.com/fergusstrange/embedded-postgres"
)

const readyFile = ".ready"

type local struct {
	postgres *embedded.EmbeddedPostgres
	url      string
	dir      string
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

	binaries, err := prepareBinaries()
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}

	var logs bytes.Buffer
	config := embedded.DefaultConfig().
		Version(embedded.V16).
		Port(uint32(port)).
		Password(newPassword()).
		CachePath(filepath.Dir(binaries)).
		BinariesPath(binaries).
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
		return nil, fmt.Errorf("start postgres: %w\n%s", err, logs.String())
	}

	if err := markReady(binaries); err != nil {
		postgres.Stop()
		os.RemoveAll(dir)
		return nil, err
	}

	s := &local{postgres: postgres, url: config.GetConnectionURL() + "?sslmode=disable", dir: dir}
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

func prepareBinaries() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(cache, "quakebase", "postgres-"+string(embedded.V16))
	if _, err := os.Stat(filepath.Join(path, readyFile)); err == nil {
		return path, nil
	}
	return path, os.RemoveAll(path)
}

func markReady(binaries string) error {
	names := []string{readyFile}
	if runtime.GOOS == "windows" {
		// The library looks for pg_ctl without .exe and unpacks again if it is missing.
		names = append(names, filepath.Join("bin", "pg_ctl"))
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(binaries, name), nil, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (l *local) URL() string { return l.url }

func (l *local) Close() error {
	stopErr := l.postgres.Stop()
	if err := os.RemoveAll(l.dir); err != nil {
		return fmt.Errorf("remove %s: %w", l.dir, err)
	}
	return stopErr
}
