package cockpit

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	// Keep cockpit unit tests hermetic: disable live-internet async pricing/FX refreshes
	// unless explicitly enabled, preventing stray background goroutines from creating files
	// inside another test's t.TempDir() during Windows TempDir RemoveAll cleanup.
	if os.Getenv("MGY_DISABLE_PRICING_SYNC") == "" {
		_ = os.Setenv("MGY_DISABLE_PRICING_SYNC", "1")
	}
	if os.Getenv("MGY_DISABLE_FX_SYNC") == "" {
		_ = os.Setenv("MGY_DISABLE_FX_SYNC", "1")
	}
	os.Exit(m.Run())
}
