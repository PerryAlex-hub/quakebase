package double

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseSteps(t *testing.T) {
	steps, err := ParseSteps("BEGIN;\n-- Stop if: No rows\nSELECT 1;\n-- a note\nSELECT 2;")
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 3 || steps[1].Stop != stopIfNoRows || steps[1].Text != "SELECT 1" || steps[2].Stop != "" {
		t.Errorf("unexpected steps: %+v", steps)
	}
	for _, bad := range []string{"", "-- stop if: maybe\nSELECT 1;", "SELECT 1;\n-- stop if: rows", "-- stop if: rows\n-- stop if: no rows\nSELECT 1;"} {
		if _, err := ParseSteps(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestOrders(t *testing.T) {
	list, total := orders(2, 100)
	want := [][]int{{0, 1, 1, 0}, {0, 1, 0, 1}}
	if !reflect.DeepEqual(list, want) || total != 2 {
		t.Errorf("got %v (%d)", list, total)
	}

	seen := map[string]bool{}
	list, total = orders(4, 1000)
	for _, order := range list {
		seen[key(order)] = true
	}
	if len(seen) != 34 || total != 34 {
		t.Errorf("got %d different orders of %d, want all 34", len(seen), total)
	}
	if list, total = orders(4, 5); len(list) != 5 || total != 34 {
		t.Errorf("got %d of %d, want 5 of 34", len(list), total)
	}
}

func key(order []int) string {
	var b strings.Builder
	for _, who := range order {
		b.WriteByte(byte('0' + who))
	}
	return b.String()
}
