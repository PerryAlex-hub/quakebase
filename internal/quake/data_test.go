package quake

import (
	"os"
	"strings"
	"testing"

	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/report"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
	"github.com/PerryAlex-hub/quakebase/internal/traffic"
)

const dataSetup = `
CREATE TYPE level AS ENUM ('new', 'pro');
CREATE TABLE users (id int PRIMARY KEY, name text, level level, info json);
INSERT INTO users SELECT n, 'user' || n, 'new', '{"a": 1}' FROM generate_series(1, 1000) n;
CREATE TABLE extra (note text);
INSERT INTO extra VALUES ('a'), ('b'), ('c');`

func startBox(t *testing.T) sandbox.Sandbox {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	box, err := sandbox.Start(t.Context(), sandbox.Options{
		Docker:         os.Getenv("QUAKEBASE_TEST_DOCKER") != "",
		MaxConnections: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := box.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := migration.Run(t.Context(), box.URL(), "quakebase_setup", dataSetup, false); err != nil {
		t.Fatal(err)
	}
	return box
}

func TestDataCheck(t *testing.T) {
	tests := []struct {
		name  string
		sql   string
		want  []string
		allow []string
	}{
		{name: "rename keeps data", sql: "ALTER TABLE users RENAME name TO full_name;"},
		{name: "wider type", sql: "ALTER TABLE users ALTER id TYPE bigint;"},
		{name: "same value in a new type", sql: "ALTER TABLE users ALTER id TYPE numeric(10,2);"},
		{name: "deleted rows", sql: "DELETE FROM users WHERE id > 900;", want: []string{"users: lost 100 rows."}},
		{name: "dropped column", sql: "ALTER TABLE users DROP name;", want: []string{"users.name: lost the whole column and 1000 values."}},
		{name: "dropped table", sql: "DROP TABLE extra;", want: []string{"extra: lost the whole table and 3 rows."}},
		{name: "cut off", sql: "UPDATE users SET name = left(name, 5) WHERE id = 10;", want: []string{`users.name: changed 1 value, such as "user10" to "user1".`}},
		{name: "allowed", sql: "UPDATE users SET name = upper(name);", allow: []string{"users.name"}},
		{name: "no key", sql: "DELETE FROM extra WHERE note = 'a';", want: []string{"extra: lost 1 row."}},
		{name: "rebuilt table", sql: `
			CREATE TABLE new_users AS SELECT * FROM users WHERE id <> 7;
			DROP TABLE users;
			ALTER TABLE new_users RENAME TO users;`, want: []string{"users: lost 1 row."}},
		{name: "dropped type", sql: "ALTER TABLE users ALTER level TYPE text; DROP TYPE level;"},
	}
	box := startBox(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			practice, err := rehearse(t.Context(), box.URL(), Config{Migration: test.sql, Allow: test.allow, SkipCompat: true}, nil, nil)
			if err != nil || practice.failed {
				t.Fatal(err, practice.failed)
			}
			problems := report.Build(report.Input{Data: practice.data}).Problems()
			if strings.Join(problems, "\n") != strings.Join(test.want, "\n") {
				t.Errorf("got %q, want %q", problems, test.want)
			}
		})
	}
}

func TestAppVersions(t *testing.T) {
	const byName, byFullName = "SELECT id, name FROM users", "SELECT id, full_name FROM users"
	tests := []struct {
		name     string
		sql      string
		old      string
		new      string
		oldWorks bool
		newEarly bool
		notes    int
	}{
		{"rename", "ALTER TABLE users RENAME name TO full_name;", byName, byFullName, false, false, 0},
		{"rename hidden by star", "ALTER TABLE users RENAME name TO full_name;", "SELECT * FROM users", byFullName, false, false, 0},
		{"new column", "ALTER TABLE users ADD full_name text;", byName, byFullName, true, false, 0},
		{"dropped column", "ALTER TABLE users DROP name;", byName, "SELECT id FROM users", false, true, 0},
		{"new required column", "ALTER TABLE extra ADD kind text NOT NULL DEFAULT 'x'; ALTER TABLE extra ALTER kind DROP DEFAULT;",
			"INSERT INTO extra (note) VALUES ('d')", "INSERT INTO extra (note, kind) VALUES ('d', 'y')", false, false, 0},
		{"wider type", "ALTER TABLE users ALTER id TYPE bigint;", byName, byName, true, true, 1},
		{"already broken", "SELECT 1;", "SELECT nothing FROM users", byName, true, true, 1},
	}
	box := startBox(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			practice, err := rehearse(t.Context(), box.URL(), Config{Migration: test.sql, SkipData: true},
				[]traffic.Query{{Name: "old", SQL: test.old}}, []traffic.Query{{Name: "new", SQL: test.new}})
			if err != nil || practice.failed {
				t.Fatal(err, practice.failed)
			}
			got := practice.compat
			if got.OldWorks() != test.oldWorks || got.NewWorksEarly() != test.newEarly || len(got.Notes) != test.notes {
				t.Errorf("unexpected result: %+v", got)
			}
		})
	}
}
