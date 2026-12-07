//go:build darwin

package notifier

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reHIDIdleTime     = regexp.MustCompile(`"HIDIdleTime"\s*=\s*(\d+)`)
	reIOConsoleLocked = regexp.MustCompile(`"IOConsoleLocked"\s*=\s*(Yes|No|true|false)`)
	reCGScreenLocked  = regexp.MustCompile(`"CGSSessionScreenIsLocked"\s*=\s*(Yes|No|true|false|1|0)`)
)

func probeDesktopPresenceOS() DesktopPresenceSnapshot {
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()

	// 1. Check screen lock status via IORegistry root (zero privacy prompts, works on Apple Silicon & Intel).
	if lockOut, err := exec.CommandContext(ctx, "ioreg", "-r", "-d", "1", "-k", "IOConsoleLocked").Output(); err == nil {
		if parseDarwinScreenLocked(string(lockOut)) {
			return DesktopPresenceSnapshot{
				Supported:    true,
				ScreenLocked: true,
				CheckedAt:    time.Now(),
			}
		}
	}

	// 2. Query IOHIDSystem HIDIdleTime (nanoseconds since last keyboard/mouse/trackpad event).
	out, err := exec.CommandContext(ctx, "ioreg", "-c", "IOHIDSystem", "-d", "4").Output()
	if err != nil {
		return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
	}
	idle, ok := parseDarwinHIDIdleTime(string(out))
	if !ok {
		return DesktopPresenceSnapshot{Supported: false, CheckedAt: time.Now()}
	}
	return DesktopPresenceSnapshot{
		Supported:    true,
		ScreenLocked: false,
		IdleDuration: idle,
		CheckedAt:    time.Now(),
	}
}

func parseDarwinHIDIdleTime(raw string) (time.Duration, bool) {
	m := reHIDIdleTime.FindStringSubmatch(raw)
	if len(m) < 2 {
		return 0, false
	}
	ns, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || ns < 0 {
		return 0, false
	}
	return time.Duration(ns), true
}

func parseDarwinScreenLocked(raw string) bool {
	if m := reIOConsoleLocked.FindStringSubmatch(raw); len(m) >= 2 {
		v := strings.ToLower(strings.TrimSpace(m[1]))
		if v == "yes" || v == "true" {
			return true
		}
	}
	if m := reCGScreenLocked.FindStringSubmatch(raw); len(m) >= 2 {
		v := strings.ToLower(strings.TrimSpace(m[1]))
		if v == "yes" || v == "true" || v == "1" {
			return true
		}
	}
	return false
}
