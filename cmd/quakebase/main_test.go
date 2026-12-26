package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PerryAlex-hub/quakebase/internal/migration"
)

func TestSetupFilesRunInOrder(t *testing.T) {
	dir := t.TempDir()
	for name, sql := range map[string]string{"1.sql": "SELECT 1 -- no semicolon", "2.sql": "SELECT 2;"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first, second := filepath.Join(dir, "1.sql"), filepath.Join(dir, "2.sql")
	args := []string{"--setup", first, "--setup", second, "--migration", second, "--traffic", second}

	_, config, err := parseFlags("run", args)
	if err != nil {
		t.Fatal(err)
	}
	if got := migration.Split(config.Setup); len(got) != 2 || got[1] != "SELECT 2" {
		t.Errorf("unexpected setup: %q", got)
	}
}
