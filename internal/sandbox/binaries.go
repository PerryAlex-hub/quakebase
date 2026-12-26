package sandbox

import (
	"os"
	"path/filepath"
	"runtime"

	embedded "github.com/fergusstrange/embedded-postgres"
)

type binaries struct {
	saved    string
	unpacked string
}

func findBinaries() (binaries, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return binaries{}, err
	}
	return findBinariesIn(filepath.Join(cache, "quakebase"))
}

func findBinariesIn(folder string) (binaries, error) {
	b := binaries{saved: filepath.Join(folder, "postgres-"+string(embedded.V16)+"-ready")}
	if _, err := os.Stat(b.saved); err == nil {
		return b, nil
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return b, err
	}
	var err error
	b.unpacked, err = os.MkdirTemp(folder, "unpack-")
	return b, err
}

func (b binaries) path() string {
	if b.unpacked == "" {
		return b.saved
	}
	return filepath.Join(b.unpacked, "postgres")
}

func (b binaries) save() {
	if b.unpacked == "" {
		return
	}
	if runtime.GOOS == "windows" {
		// The library looks for pg_ctl without .exe and unpacks again if it is missing.
		os.WriteFile(filepath.Join(b.path(), "bin", "pg_ctl"), nil, 0o644)
	}
	// Renaming is all or nothing, and fails harmlessly if another run saved its copy first.
	os.Rename(b.path(), b.saved)
	os.RemoveAll(b.unpacked)
}
