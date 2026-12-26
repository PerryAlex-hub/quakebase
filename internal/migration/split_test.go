package migration

import (
	"reflect"
	"testing"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []string
	}{
		{"two statements", "SELECT 1; SELECT 2;", []string{"SELECT 1", "SELECT 2"}},
		{"no final semicolon", "SELECT 1", []string{"SELECT 1"}},
		{"semicolon in string", "SELECT 'a;b'; SELECT 2", []string{"SELECT 'a;b'", "SELECT 2"}},
		{"doubled quote", "SELECT 'it''s; ok'; SELECT 2", []string{"SELECT 'it''s; ok'", "SELECT 2"}},
		{"escape string", `SELECT E'it\'s; ok'; SELECT 2`, []string{`SELECT E'it\'s; ok'`, "SELECT 2"}},
		{"plain backslash", `SELECT 'c:\'; SELECT 2`, []string{`SELECT 'c:\'`, "SELECT 2"}},
		{"quoted name", `SELECT ";"; SELECT 2`, []string{`SELECT ";"`, "SELECT 2"}},
		{"line comment", "SELECT 1 -- a;b\n; SELECT 2", []string{"SELECT 1 -- a;b", "SELECT 2"}},
		{"nested comment", "SELECT 1 /* a; /* b; */ c; */; SELECT 2", []string{"SELECT 1 /* a; /* b; */ c; */", "SELECT 2"}},
		{"function body", "DO $$ BEGIN; END $$; SELECT 2", []string{"DO $$ BEGIN; END $$", "SELECT 2"}},
		{"tagged body", "DO $x$ $$;$$ $x$; SELECT 2", []string{"DO $x$ $$;$$ $x$", "SELECT 2"}},
		{"only comments", "-- nothing\n/* here; */ ;", nil},
		{"empty", "", nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Split(test.sql); !reflect.DeepEqual(got, test.want) {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func FuzzSplit(f *testing.F) {
	f.Add("SELECT E'\\")
	f.Add("/* $a$ ' \" --")
	f.Fuzz(func(t *testing.T, sql string) { Split(sql) })
}
