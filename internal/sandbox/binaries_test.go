package sandbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFirstRunsDoNotShareAFolder(t *testing.T) {
	folder := t.TempDir()
	var runs []binaries
	for range 2 {
		b, err := findBinariesIn(folder)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(b.path(), "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		runs = append(runs, b)
	}
	if runs[0].path() == runs[1].path() {
		t.Fatal("two first runs unpack into the same folder")
	}
	for _, b := range runs {
		b.save()
	}

	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || filepath.Join(folder, entries[0].Name()) != runs[0].saved {
		t.Errorf("leftover folders: %v", entries)
	}
	later, err := findBinariesIn(folder)
	if err != nil || later.path() != runs[0].saved {
		t.Errorf("a later run should reuse the saved copy: %+v, %v", later, err)
	}
}
