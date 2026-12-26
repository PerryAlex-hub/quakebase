package sandbox

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetryDownload(t *testing.T) {
	refused := errors.New("no version found matching 16.9.0")
	broken := errors.New("could not start postgres")
	tests := []struct {
		name    string
		results []error
		want    error
	}{
		{"works at once", []error{nil}, nil},
		{"works on the mirror", []error{refused, nil}, nil},
		{"gives up", []error{refused, refused, refused}, refused},
		{"other errors are not retried", []error{broken}, broken},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var used []string
			err := retryDownload(t.Context(), make([]time.Duration, 3), func(source string) error {
				used = append(used, source)
				return test.results[len(used)-1]
			})
			if !errors.Is(err, test.want) || len(used) != len(test.results) {
				t.Errorf("got %v after %d tries, want %v after %d", err, len(used), test.want, len(test.results))
			}
			if len(used) > 1 && used[0] == used[1] {
				t.Error("the second try should use the mirror")
			}
		})
	}
}

func TestRetryDownloadStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := retryDownload(ctx, []time.Duration{time.Hour}, func(string) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}
