package cockpit

import (
	"os"
	"testing"
)

var packageDefaultPreSwitchLaunchCheck func() error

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
	// Preserve the real production hook for dedicated pre-flight tests, while keeping legacy
	// mocked SwitchAccount unit tests hermetic on Windows CI runners (which may run in Session 0).
	packageDefaultPreSwitchLaunchCheck = preSwitchLaunchCheckFn
	preSwitchLaunchCheckFn = func() error { return nil }
	os.Exit(m.Run())
}
