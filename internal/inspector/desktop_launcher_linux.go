//go:build linux

package inspector

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var linuxAntigravityUserServices = []string{
	"antigravity-cli-daemon.service",
	"antigravity-ls.service",
}

var (
	linuxSystemctlOutputFn = func(d time.Duration, args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), d)
		defer cancel()
		fullArgs := append([]string{"--user"}, args...)
		return exec.CommandContext(ctx, "systemctl", fullArgs...).CombinedOutput()
	}
	linuxStartDesktopGUIFn = defaultLinuxStartDesktopGUI
)

func detectLinuxAntigravityUserService() string {
	for _, svc := range linuxAntigravityUserServices {
		if _, err := linuxSystemctlOutputFn(2*time.Second, "cat", svc); err == nil {
			return svc
		}
	}
	return ""
}

func collectLinuxGUIEnv() map[string]string {
	keys := []string{"DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR"}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			out[k] = v
		}
	}
	if out["DISPLAY"] != "" || out["WAYLAND_DISPLAY"] != "" {
		return out
	}

	// Under `systemd --user`, GUI display variables may have been imported into the user manager
	// even if the mgy.service unit file did not declare them statically.
	raw, err := linuxSystemctlOutputFn(2*time.Second, "show-environment")
	if err != nil {
		return out
	}
	wanted := map[string]bool{
		"DISPLAY":                  true,
		"WAYLAND_DISPLAY":          true,
		"XAUTHORITY":               true,
		"DBUS_SESSION_BUS_ADDRESS": true,
		"XDG_RUNTIME_DIR":          true,
	}
	for _, line := range strings.Split(string(raw), "\n") {
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if wanted[k] && v != "" && out[k] == "" {
			out[k] = v
		}
	}
	return out
}

func hasLinuxGUISession(env map[string]string) bool {
	return strings.TrimSpace(env["DISPLAY"]) != "" || strings.TrimSpace(env["WAYLAND_DISPLAY"]) != ""
}

func mergeEnvOverrides(base []string, overrides map[string]string) []string {
	if len(overrides) == 0 {
		return base
	}
	out := make([]string, 0, len(base)+len(overrides))
	seen := make(map[string]bool, len(overrides))
	for _, kv := range base {
		idx := strings.IndexByte(kv, '=')
		if idx > 0 {
			k := kv[:idx]
			if v, ok := overrides[k]; ok {
				out = append(out, k+"="+v)
				seen[k] = true
				continue
			}
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		if !seen[k] && v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func defaultLinuxStartDesktopGUI(binPath string, guiEnv map[string]string, opts DesktopLaunchOptions) error {
	safeArgs := SanitizeDesktopExtraArgs(opts.ExtraArgs)
	cmd := exec.Command(binPath, safeArgs...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	env := mergeEnvOverrides(os.Environ(), guiEnv)
	env = appendDesktopProxyEnv(env, opts)
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start Antigravity on Linux: %w", err)
	}
	// Reap the child asynchronously so launched GUI wrappers never accumulate as <defunct> zombies.
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

func resolveStrictLinuxDesktopBinary(strictTarget string) string {
	p := strings.TrimSpace(strictTarget)
	if p == "" || strings.ContainsAny(p, "\r\n\x00") {
		return ""
	}
	p = expandStrictDesktopPathTilde(p)
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return ""
	}
	return p
}

func probeDesktopLaunchCapabilityOS(strictTarget string) DesktopLaunchCapability {
	var appPath string
	if strings.TrimSpace(strictTarget) != "" {
		// Strict profile mode: honor ONLY the explicitly configured target; never fall back
		// to the global systemd --user service or primary DetectDesktopAppPath().
		appPath = resolveStrictLinuxDesktopBinary(strictTarget)
	} else {
		if svc := detectLinuxAntigravityUserService(); svc != "" {
			return DesktopLaunchCapability{
				CanLaunch: true,
				AppPath:   "systemd:" + svc,
			}
		}
		appPath = DetectDesktopAppPath()
	}
	if appPath == "" {
		return DesktopLaunchCapability{
			CanLaunch: false,
			Reason:    LaunchReasonAppNotFound,
		}
	}
	guiEnv := collectLinuxGUIEnv()
	if !hasLinuxGUISession(guiEnv) {
		return DesktopLaunchCapability{
			CanLaunch: false,
			AppPath:   appPath,
			Reason:    LaunchReasonGUISessionUnavailable,
		}
	}
	return DesktopLaunchCapability{
		CanLaunch: true,
		AppPath:   appPath,
	}
}

func launchDesktopAppOS(opts DesktopLaunchOptions, strictTarget string) error {
	var appPath string
	if strings.TrimSpace(strictTarget) != "" {
		appPath = resolveStrictLinuxDesktopBinary(strictTarget)
		opts.ExtraArgs = nil
	} else {
		if svc := detectLinuxAntigravityUserService(); svc != "" {
			out, err := linuxSystemctlOutputFn(10*time.Second, "start", svc)
			if err != nil {
				return fmt.Errorf("systemctl --user start %s: %w (%s)", svc, err, strings.TrimSpace(string(out)))
			}
			return nil
		}
		appPath = DetectDesktopAppPath()
	}
	if appPath == "" {
		return ErrDesktopAppNotFound
	}
	guiEnv := collectLinuxGUIEnv()
	if !hasLinuxGUISession(guiEnv) {
		return ErrDesktopGUISessionUnavailable
	}
	return linuxStartDesktopGUIFn(appPath, guiEnv, opts)
}
