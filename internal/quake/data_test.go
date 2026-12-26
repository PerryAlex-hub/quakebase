package quake

import (
	"os"
	"strings"
	"testing"

	"github.com/PerryAlex-hub/quakebase/internal/datacheck"
	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/report"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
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
			result, err := datacheck.Run(t.Context(), box.URL(), test.sql, false, test.allow)
			if err != nil {
				t.Fatal(err)
			}
			problems := report.Build(report.Input{Data: result}).Problems()
			if strings.Join(problems, "\n") != strings.Join(test.want, "\n") {
				t.Errorf("got %q, want %q", problems, test.want)
			}
		})
	}
}
