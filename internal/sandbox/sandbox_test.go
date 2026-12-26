package sandbox

import (
	"strings"
	"testing"
)

func TestStartRejectsBadOptions(t *testing.T) {
	for _, test := range []struct {
		options Options
		want    string
	}{
		{Options{Image: "postgres:16"}, "need --docker"},
		{Options{CPUs: "1"}, "need --docker"},
		{Options{Docker: true, Image: "--privileged"}, "must be an image name"},
	} {
		if _, err := Start(t.Context(), test.options); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%+v: got %v, want %q", test.options, err, test.want)
		}
	}
}
