package sandbox

import (
	"context"
	"fmt"
	"strings"
	"time"
)

var sources = []string{
	"https://repo1.maven.org/maven2",
	"https://maven-central.storage-download.googleapis.com/maven2",
}

var retryWaits = []time.Duration{0, time.Second, 5 * time.Second, 15 * time.Second}

func retryDownload(ctx context.Context, waits []time.Duration, start func(source string) error) error {
	var err error
	for i, wait := range waits {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		if err = start(sources[i%len(sources)]); err == nil || !isDownloadError(err) {
			return err
		}
	}
	return fmt.Errorf("could not download postgres, check your internet and try again: %w", err)
}

func isDownloadError(err error) bool {
	// The library has no typed errors, and says "no version found" for any refused download.
	for _, text := range []string{"no version found", "unable to connect", "sha256", "checksums do not match", "error fetching postgres"} {
		if strings.Contains(err.Error(), text) {
			return true
		}
	}
	return false
}
