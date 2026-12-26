package traffic

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	got, err := Parse("-- name: login\nSELECT 1;\n\n-- name: view profile\nSELECT 2;\n")
	want := []Query{{"login", "SELECT 1;"}, {"view profile", "SELECT 2;"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
}

func TestParseRejectsBadFiles(t *testing.T) {
	for _, sql := range []string{
		"",
		"SELECT 1;",
		"-- name: login\n",
		"-- name: login\nSELECT 1;\n-- name: login\nSELECT 2;",
	} {
		if _, err := Parse(sql); err == nil {
			t.Errorf("expected an error for %q", sql)
		}
	}
}
