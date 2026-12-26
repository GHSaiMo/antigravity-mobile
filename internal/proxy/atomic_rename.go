package proxy

import (
	"os"
	"time"
)

var windowsRenameRetryDelays = []time.Duration{
	15 * time.Millisecond,
	30 * time.Millisecond,
	60 * time.Millisecond,
	120 * time.Millisecond,
}

// renameWithTransientRetry attempts renameFn(src, dst), retrying with delays only when
// isRetryable(err) returns true (e.g. Windows Defender / Search Indexer / transient handle locks).
func renameWithTransientRetry(
	src, dst string,
	renameFn func(string, string) error,
	isRetryable func(error) bool,
	delays []time.Duration,
) error {
	err := renameFn(src, dst)
	if err == nil || isRetryable == nil || !isRetryable(err) {
		return err
	}
	for _, d := range delays {
		if d > 0 {
			time.Sleep(d)
		}
		err = renameFn(src, dst)
		if err == nil || !isRetryable(err) {
			return err
		}
	}
	return err
}

var osRenameFunc = os.Rename
