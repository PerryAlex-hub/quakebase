package double

import (
	"os"
	"strings"
	"testing"

	"github.com/PerryAlex-hub/quakebase/examples"
	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

func TestPairOrders(t *testing.T) {
	list, total := pairOrders(2, 1, 100)
	if total != 1 || key(list[0]) != "010" {
		t.Errorf("got %v (%d), want only 010", list, total)
	}
	list, total = pairOrders(3, 2, 100)
	seen := map[string]bool{}
	for _, order := range list {
		if strings.Count(key(order), "0") != 3 || strings.Count(key(order), "1") != 2 {
			t.Errorf("wrong number of steps in %v", order)
		}
		seen[key(order)] = true
	}
	if len(seen) != 8 || total != 8 {
		t.Errorf("got %d different orders of %d, want all 8", len(seen), total)
	}
	if list, total = pairOrders(3, 2, 3); len(list) != 3 || total != 8 {
		t.Errorf("got %d of %d, want 3 of 8", len(list), total)
	}
}

func TestCheckPair(t *testing.T) {
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	box, err := sandbox.Start(t.Context(), sandbox.Options{Docker: os.Getenv("QUAKEBASE_TEST_DOCKER") != "", MaxConnections: 50})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := box.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := migration.Run(t.Context(), box.URL(), "quakebase_setup", migration.Split(examples.OwnersSchema)); err != nil {
		t.Fatal(err)
	}

	for name, test := range map[string]struct{ first, second, problem, err string }{
		"both owners leave":            {examples.OwnersAna, examples.OwnersBen, "members has 1 row instead of 2", ""},
		"both owners leave, with lock": {examples.OwnersSafeAna, examples.OwnersSafeBen, "", ""},
		"different rows":               {"UPDATE members SET role = 'editor' WHERE name = 'Ana'; SELECT 1;", "UPDATE members SET role = 'editor' WHERE name = 'Ben'; SELECT 1;", "", ""},
		"last write wins":              {"UPDATE teams SET name = 'A'; SELECT 1;", "UPDATE teams SET name = 'B'; SELECT 1;", "", ""},
		"deadlock":                     {"BEGIN; UPDATE members SET role = 'a' WHERE name = 'Ana'; UPDATE members SET role = 'a' WHERE name = 'Ben'; COMMIT;", "BEGIN; UPDATE members SET role = 'b' WHERE name = 'Ben'; UPDATE members SET role = 'b' WHERE name = 'Ana'; COMMIT;", "", ""},
		"second is refused":            {"INSERT INTO teams VALUES (2, 'X'); SELECT 1;", "INSERT INTO teams VALUES (2, 'X'); SELECT 1;", "", ""},
		"broken second action":         {examples.OwnersAna, "SELECT * FROM missing;", "", "action 2 does not work even alone"},
		"no change":                    {"SELECT 1;", "SELECT 2;", "", "changed nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			first, err := ParseSteps(test.first)
			if err != nil {
				t.Fatal(err)
			}
			second, err := ParseSteps(test.second)
			if err != nil {
				t.Fatal(err)
			}
			result, err := CheckPair(t.Context(), box.URL(), first, second, nil, 40)
			if test.err != "" {
				if err == nil || !strings.Contains(err.Error(), test.err) {
					t.Errorf("got %v, want %q", err, test.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := result.Tests[0].Problem; got != test.problem {
				t.Errorf("got %q, want %q", got, test.problem)
			}
		})
	}
}
