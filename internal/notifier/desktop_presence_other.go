//go:build !darwin && !windows

package notifier

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func probeDesktopPresenceOS() DesktopPresenceSnapshot {
	// Only probe when a graphical session is present; headless Linux servers fail open.
	if strings.TrimSpace(os.Getenv("DISPLAY")) == "" && strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) == "" {
		return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1000*time.Millisecond)
	defer cancel()

	if path, err := exec.LookPath("xprintidle"); err == nil && path != "" {
		if out, err := exec.CommandContext(ctx, path).Output(); err == nil {
			if ms, perr := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); perr == nil && ms >= 0 {
				return DesktopPresenceSnapshot{
					Supported:    true,
					ScreenLocked: false,
					IdleDuration: time.Duration(ms) * time.Millisecond,
					CheckedAt:    time.Now(),
				}
			}
		}
	}
	return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
}
