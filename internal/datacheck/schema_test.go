package datacheck

import "testing"

func TestFindTable(t *testing.T) {
	before := Table{ID: 1, Schema: "public", Name: "users"}
	tests := []struct {
		name  string
		after []Table
		want  uint32
	}{
		{"renamed", []Table{{ID: 1, Schema: "public", Name: "people"}}, 1},
		{"rebuilt with the same name", []Table{{ID: 9, Schema: "public", Name: "users"}}, 9},
		{"swapped names", []Table{{ID: 9, Schema: "public", Name: "users"}, {ID: 1, Schema: "public", Name: "users_old"}}, 1},
		{"gone", []Table{{ID: 9, Schema: "public", Name: "orders"}}, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got, _ := findTable(before, test.after); got.ID != test.want {
				t.Errorf("got table %d, want %d", got.ID, test.want)
			}
		})
	}
}

func TestFindColumn(t *testing.T) {
	email := Column{Number: 2, Name: "email"}
	before := Table{ID: 1, Columns: []Column{email}}
	tests := []struct {
		name  string
		after Table
		want  int16
	}{
		{"renamed", Table{ID: 1, Columns: []Column{{Number: 2, Name: "mail"}}}, 2},
		{"replaced with the same name", Table{ID: 1, Columns: []Column{{Number: 5, Name: "email"}}}, 5},
		{"rebuilt table ignores numbers", Table{ID: 9, Columns: []Column{{Number: 2, Name: "name"}, {Number: 3, Name: "email"}}}, 3},
		{"gone", Table{ID: 1, Columns: []Column{{Number: 3, Name: "name"}}}, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got, _ := findColumn(email, before, test.after); got.Number != test.want {
				t.Errorf("got column %d, want %d", got.Number, test.want)
			}
		})
	}
}
