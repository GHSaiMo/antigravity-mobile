package cockpit

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

var (
	execLaunchCockpit     = defaultLaunchCockpit
	cockpitProcessChecker = isCockpitProcessRunning
	cockpitFindPIDsFn     = FindCockpitPIDs
	cockpitSignalPIDsFn   = signalPIDsPOSIX
)

func cockpitExternalPIDs() []int {
	selfPID := os.Getpid()
	raw := cockpitFindPIDsFn()
	if len(raw) == 0 {
		return nil
	}
	pids := make([]int, 0, len(raw))
	for _, pid := range raw {
		if pid > 0 && pid != selfPID {
			pids = append(pids, pid)
		}
	}
	return pids
}

// isCockpitProcessRunning checks if the Cockpit Tools executable process is already running.
func isCockpitProcessRunning() bool {
	if runtime.GOOS == "windows" {
		out, err := runCmdTimeout(5*time.Second, "tasklist", "/fi", "IMAGENAME eq cockpit-tools.exe")
		if err == nil && strings.Contains(strings.ToLower(string(out)), "cockpit-tools.exe") {
			return true
		}
		return false
	}
	if runtime.GOOS != "darwin" {
		return len(cockpitExternalPIDs()) > 0
	}
	// macOS: check exact binary name or UID-scoped verified Cockpit PIDs
	if runCmdRunTimeout(3*time.Second, "pgrep", "-x", "cockpit-tools") == nil {
		return true
	}
	return len(cockpitExternalPIDs()) > 0
}

func sanitizeBundleID(id string) string {
	var clean strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			clean.WriteRune(r)
		}
	}
	return clean.String()
}

func getFrontmostAppBundleID() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	out, err := runCmdTimeout(3*time.Second, "osascript", "-e", `tell application "System Events" to get bundle identifier of first application process whose frontmost is true`)
	if err != nil {
		return ""
	}
	return sanitizeBundleID(strings.TrimSpace(string(out)))
}

func guardMacOSFocus(prevBundleID string) {
	if runtime.GOOS != "darwin" {
		return
	}
	go func() {
		checkDelays := []time.Duration{200 * time.Millisecond, 600 * time.Millisecond, 1500 * time.Millisecond}
		for _, delay := range checkDelays {
			time.Sleep(delay)

			// 1. Ensure Cockpit Tools window remains hidden
			script := `tell application "System Events"
	if exists (process "Cockpit Tools") then
		if visible of process "Cockpit Tools" is true then
			set visible of process "Cockpit Tools" to false
		end if
	end if
end tell`
			_ = runCmdRunTimeout(3*time.Second, "osascript", "-e", script)

			// 2. If the user had an active application and Cockpit stole focus, restore it
			cleanID := sanitizeBundleID(prevBundleID)
			// SEC-AUDIT H-1: Strict whitelist validation before interpolating into AppleScript
			if cleanID != "" && cleanID != "com.jlcodes.cockpit-tools" && !strings.ContainsAny(cleanID, "\"'\\\r\n") {
				restoreScript := fmt.Sprintf(`tell application "System Events"
	set frontApp to bundle identifier of first application process whose frontmost is true
	if frontApp is "com.jlcodes.cockpit-tools" then
		tell application id "%s" to activate
	end if
end tell`, cleanID)
				_ = runCmdRunTimeout(3*time.Second, "osascript", "-e", restoreScript)
			}
		}
	}()
}

func defaultLaunchCockpit() error {
	// Guard: if Cockpit Tools is already running, skip launching to avoid sending
	// a reopen event that activates the window and steals foreground focus.
	if cockpitProcessChecker() {
		slog.Info("[Cockpit] Cockpit Tools process is already running; skipping launch to prevent focus stealing")
		return nil
	}

	if runtime.GOOS == "windows" {
		var candidatePaths []string
		if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
			candidatePaths = append(candidatePaths, filepath.Join(localApp, "Cockpit Tools", "cockpit-tools.exe"))
		}
		if progFiles := os.Getenv("ProgramFiles"); progFiles != "" {
			candidatePaths = append(candidatePaths, filepath.Join(progFiles, "Cockpit Tools", "cockpit-tools.exe"))
		}
		if home, err := os.UserHomeDir(); err == nil {
			candidatePaths = append(candidatePaths, filepath.Join(home, "AppData", "Local", "Cockpit Tools", "cockpit-tools.exe"))
		}
		for _, path := range candidatePaths {
			if _, err := os.Stat(path); err == nil {
				cmd := exec.Command(path)
				setHideWindow(cmd)
				if err := cmd.Start(); err != nil {
					return err
				}
				go func() { _ = cmd.Wait() }()
				return nil
			}
		}
		return fmt.Errorf("Cockpit Tools executable not found in AppData or ProgramFiles")
	}

	if runtime.GOOS != "darwin" {
		return fmt.Errorf("auto-launching Cockpit Tools is only supported on macOS and Windows (current: %s)", runtime.GOOS)
	}

	// Capture currently active app before launching to restore focus if needed
	prevAppID := getFrontmostAppBundleID()

	// Priority 1: Launch via app bundle name silently in background (-j -g)
	if err := runCmdRunTimeout(5*time.Second, "open", "-j", "-g", "-a", "Cockpit Tools"); err == nil {
		guardMacOSFocus(prevAppID)
		return nil
	}

	// Priority 2: Fallback to standard /Applications path
	appPath := "/Applications/Cockpit Tools.app"
	if _, err := os.Stat(appPath); err == nil {
		if err := runCmdRunTimeout(5*time.Second, "open", "-j", "-g", appPath); err == nil {
			guardMacOSFocus(prevAppID)
			return nil
		} else {
			return err
		}
	}

	return fmt.Errorf("Cockpit Tools application not found in /Applications")
}

// LaunchCockpitApp launches Cockpit Tools silently in the background without stealing focus.
func LaunchCockpitApp() error {
	return execLaunchCockpit()
}

// IsCockpitListening tests if the Cockpit Tools HTTP/TCP port is accepting connections.
func IsCockpitListening(port int, timeout time.Duration) bool {
	if port <= 0 {
		return false
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// QuitCockpitApp gracefully terminates any running Cockpit Tools process.
func QuitCockpitApp() error {
	if !cockpitProcessChecker() {
		return nil
	}

	if runtime.GOOS == "windows" {
		_ = runCmdRunTimeout(5*time.Second, "taskkill", "/IM", "cockpit-tools.exe")
	} else if runtime.GOOS == "darwin" {
		_ = runCmdRunTimeout(3*time.Second, "osascript", "-e", `if application "Cockpit Tools" is running then tell application "Cockpit Tools" to quit`)
	} else {
		cockpitSignalPIDsFn(cockpitExternalPIDs(), syscall.SIGTERM)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !cockpitProcessChecker() {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}

	// Force kill if graceful termination timed out
	if runtime.GOOS == "windows" {
		_ = runCmdRunTimeout(5*time.Second, "taskkill", "/F", "/IM", "cockpit-tools.exe", "/T")
	} else {
		cockpitSignalPIDsFn(cockpitExternalPIDs(), syscall.SIGKILL)
	}
	forceDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(forceDeadline) {
		if !cockpitProcessChecker() {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	if cockpitProcessChecker() {
		return fmt.Errorf("Cockpit Tools process is still running after termination attempt")
	}
	return nil
}

// RestartCockpitApp restarts the Cockpit Tools application.
func RestartCockpitApp() error {
	if err := QuitCockpitApp(); err != nil {
		return fmt.Errorf("failed to quit Cockpit Tools: %w", err)
	}
	time.Sleep(500 * time.Millisecond)
	return LaunchCockpitApp()
}

