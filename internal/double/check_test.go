package double

import (
	"os"
	"strings"
	"testing"

	"github.com/PerryAlex-hub/quakebase/examples"
	"github.com/PerryAlex-hub/quakebase/internal/migration"
	"github.com/PerryAlex-hub/quakebase/internal/sandbox"
)

const extraSetup = `
CREATE TABLE claims (key text PRIMARY KEY);
CREATE TABLE receipts (id serial PRIMARY KEY, order_id int UNIQUE);
CREATE TABLE receipt_lines (receipt_id int REFERENCES receipts (id), note text);
`

func TestCheck(t *testing.T) {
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
	setup := migration.Split(examples.DoubleSchema + extraSetup)
	if _, err := migration.Run(t.Context(), box.URL(), "quakebase_setup", setup); err != nil {
		t.Fatal(err)
	}

	const takeMoney = "UPDATE wallets SET balance = balance - 30 WHERE user_id = 1;"
	tests := []struct {
		name   string
		action string
		allow  []string
		want   [3]string
	}{
		{"unsafe payment", examples.DoublePay, nil, [3]string{"", "payments has 2 rows instead of 1", "wallets.balance is 40 instead of 70"}},
		{"safe payment", examples.DoubleSafePay, nil, [3]string{}},
		{"no protection", takeMoney, nil, [3]string{"wallets.balance is 40 instead of 70", "", ""}},
		{"allowed table", takeMoney, []string{"wallets"}, [3]string{}},
		{"setting a value twice", "UPDATE orders SET status = 'paid' WHERE id = 1;", nil, [3]string{}},
		{"transaction alone is not enough", "BEGIN; -- stop if: no rows\nSELECT 1 FROM orders WHERE id = 1 AND status = 'unpaid';" +
			takeMoney + "UPDATE orders SET status = 'paid' WHERE id = 1; COMMIT;", nil, [3]string{"", "wallets.balance is 40 instead of 70", ""}},
		{"row lock", "BEGIN;\n-- stop if: no rows\nSELECT 1 FROM orders WHERE id = 1 AND status = 'unpaid' FOR UPDATE;" +
			takeMoney + "UPDATE orders SET status = 'paid' WHERE id = 1; COMMIT;", nil, [3]string{}},
		{"unique key with generated ids", "BEGIN; INSERT INTO receipts (order_id) VALUES (1);" +
			"INSERT INTO receipt_lines VALUES (currval('receipts_id_seq'), 'x');" + takeMoney + "COMMIT;", nil, [3]string{}},
		{"claim that is never released", "-- stop if: no rows\nINSERT INTO claims VALUES ('pay-1') ON CONFLICT DO NOTHING;" + takeMoney,
			nil, [3]string{"", "", "wallets.balance is 100 instead of 70"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			steps, err := ParseSteps(strings.ReplaceAll(test.action, "BEGIN; --", "BEGIN;\n--"))
			if err != nil {
				t.Fatal(err)
			}
			result, err := Check(t.Context(), box.URL(), steps, test.allow, 20)
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range test.want {
				got := result.Tests[i].Problem
				if (want == "") != (got == "") || !strings.Contains(got, want) {
					t.Errorf("%s: got %q, want %q", result.Tests[i].Name, got, want)
				}
			}
		})
	}

	t.Run("deadlock", func(t *testing.T) {
		steps, err := ParseSteps("BEGIN; LOCK TABLE orders IN SHARE MODE; UPDATE orders SET status = 'paid' WHERE id = 1; COMMIT;")
		if err != nil {
			t.Fatal(err)
		}
		result, err := Check(t.Context(), box.URL(), steps, nil, 20)
		if err != nil || !result.Passed() {
			t.Errorf("got %+v, %v", result, err)
		}
		err = sandbox.WithCopy(t.Context(), box.URL(), func(url string) error {
			events, err := play(t.Context(), url, [][]Step{steps, steps}, []int{0, 0, 1, 1, 1, 0, 0, 1}, 0)
			for _, event := range events {
				if strings.Contains(event.Note, "deadlock") {
					return err
				}
			}
			t.Errorf("no deadlock happened: %+v", events)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	for name, test := range map[string]struct{ action, want string }{
		"broken action": {"SELECT * FROM missing;", "does not work even once"},
		"no change":     {"BEGIN; " + takeMoney, "changed nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			steps, err := ParseSteps(test.action)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Check(t.Context(), box.URL(), steps, nil, 20); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want %q", err, test.want)
			}
		})
	}
}
