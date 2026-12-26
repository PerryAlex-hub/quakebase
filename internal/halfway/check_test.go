package halfway

import (
	"reflect"
	"testing"
)

func TestFindPoints(t *testing.T) {
	tests := []struct {
		name       string
		statements []string
		saved      []int
		want       []point
	}{
		{"one step", []string{"a"}, []int{1}, nil},
		{"two steps", []string{"a", "b"}, []int{1, 2}, []point{{steps: 1}}},
		{"one transaction", []string{"BEGIN", "a", "b", "COMMIT"}, []int{4}, nil},
		{"concurrent index", []string{"CREATE INDEX concurrently x"}, []int{1}, []point{{during: true}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := findPoints(test.statements, test.saved); !reflect.DeepEqual(got, test.want) {
				t.Errorf("got %+v, want %+v", got, test.want)
			}
		})
	}
}
