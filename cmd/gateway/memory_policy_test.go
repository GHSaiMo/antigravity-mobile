package main

import (
	"runtime/debug"
	"testing"
)

func TestConfigureGatewayMemoryPolicy(t *testing.T) {
	origLimit := debug.SetMemoryLimit(-1)
	origGOGC := debug.SetGCPercent(100)
	debug.SetGCPercent(origGOGC)
	t.Cleanup(func() {
		debug.SetMemoryLimit(origLimit)
		debug.SetGCPercent(origGOGC)
	})

	t.Run("defaults_applied_when_env_unset", func(t *testing.T) {
		t.Setenv("GOMEMLIMIT", "")
		t.Setenv("GOGC", "")
		t.Setenv("MGY_MEMORY_LIMIT_MB", "")
		debug.SetMemoryLimit(1 << 30)
		debug.SetGCPercent(100)

		configureGatewayMemoryPolicy()

		if got := debug.SetMemoryLimit(-1); got != defaultGatewayMemoryLimitBytes {
			t.Fatalf("memory limit = %d, want %d", got, defaultGatewayMemoryLimitBytes)
		}
		gotGC := debug.SetGCPercent(100)
		if gotGC != defaultGatewayGCPercent {
			t.Fatalf("GOGC = %d, want %d", gotGC, defaultGatewayGCPercent)
		}
	})

	t.Run("explicit_GOMEMLIMIT_and_GOGC_not_overridden", func(t *testing.T) {
		t.Setenv("GOMEMLIMIT", "512MiB")
		t.Setenv("GOGC", "120")
		t.Setenv("MGY_MEMORY_LIMIT_MB", "128")
		debug.SetMemoryLimit(512 << 20)
		debug.SetGCPercent(120)

		configureGatewayMemoryPolicy()

		if got := debug.SetMemoryLimit(-1); got != 512<<20 {
			t.Fatalf("memory limit should remain unchanged when GOMEMLIMIT is set, got %d", got)
		}
		gotGC := debug.SetGCPercent(100)
		if gotGC != 120 {
			t.Fatalf("GOGC should remain unchanged when GOGC env is set, got %d", gotGC)
		}
	})

	t.Run("custom_MGY_MEMORY_LIMIT_MB_and_disable", func(t *testing.T) {
		t.Setenv("GOMEMLIMIT", "")
		t.Setenv("GOGC", "100")
		t.Setenv("MGY_MEMORY_LIMIT_MB", "192")
		debug.SetMemoryLimit(1 << 30)

		configureGatewayMemoryPolicy()
		if got := debug.SetMemoryLimit(-1); got != 192<<20 {
			t.Fatalf("memory limit = %d, want 192MiB", got)
		}

		t.Setenv("MGY_MEMORY_LIMIT_MB", "off")
		debug.SetMemoryLimit(1 << 30)
		configureGatewayMemoryPolicy()
		if got := debug.SetMemoryLimit(-1); got != 1<<30 {
			t.Fatalf("MGY_MEMORY_LIMIT_MB=off should leave existing limit untouched, got %d", got)
		}
	})
}
