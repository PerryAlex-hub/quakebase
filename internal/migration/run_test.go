package migration

import (
	"strings"
	"testing"
)

func TestOwnTransaction(t *testing.T) {
	for sql, wrapped := range map[string]bool{
		"CREATE TEMP TABLE a ON COMMIT DROP AS SELECT 1; SELECT * FROM a;": true,
		"-- note\nALTER TABLE a ADD b int; UPDATE a SET b = 1;":            true,
		"SELECT 1;":                false,
		"SELECT 1; -- done":        false,
		"BEGIN; SELECT 1; COMMIT;": false,
		"SELECT 1; /* why */ CREATE INDEX CONCURRENTLY i ON a (b);": false,
		"SELECT 1; -- why\ndrop index concurrently i;":              false,
		"SELECT 1; CREATE UNIQUE INDEX CONCURRENTLY i ON a (b);":    false,
		"SELECT 1; VACUUM a;":                           false,
		"SELECT 1; SELECT 'CREATE INDEX CONCURRENTLY';": true,
	} {
		if got := strings.HasPrefix(OwnTransaction(sql), "BEGIN;\n"); got != wrapped {
			t.Errorf("%q: wrapped is %v, want %v", sql, got, wrapped)
		}
	}
}

func TestShortenLongStatements(t *testing.T) {
	if got := shorten(strings.Repeat("é", 600)); got != strings.Repeat("é", 500)+"..." {
		t.Errorf("got %d bytes", len(got))
	}
	if got := shorten("SELECT 1"); got != "SELECT 1" {
		t.Errorf("got %q", got)
	}
}
