//go:build darwin

package inspector

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

var darwinOpenRunner = func(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "open", args...).CombinedOutput()
}

func probeDesktopLaunchCapabilityOS(strictTarget string) DesktopLaunchCapability {
	appPath := strictTarget
	if appPath == "" {
		appPath = DetectDesktopAppPath()
	}
	if appPath == "" {
		return DesktopLaunchCapability{
			CanLaunch: false,
			Reason:    LaunchReasonAppNotFound,
		}
	}
	if _, err := exec.LookPath("open"); err != nil {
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

func classifyDarwinOpenError(err error, out string) error {
	lower := strings.ToLower(strings.TrimSpace(out))
	if strings.Contains(lower, "-10810") ||
		strings.Contains(lower, "klsnosessionerr") ||
		strings.Contains(lower, "windowserver") ||
		strings.Contains(lower, "lsopenurlswithrole") ||
		strings.Contains(lower, "cannot connect to window server") {
		return fmt.Errorf("%w: %v (%s)", ErrDesktopGUISessionUnavailable, err, strings.TrimSpace(out))
	}
	if strings.Contains(lower, "unable to find application") ||
		strings.Contains(lower, "does not exist") {
		return fmt.Errorf("%w: %v (%s)", ErrDesktopAppNotFound, err, strings.TrimSpace(out))
	}
	if strings.TrimSpace(out) != "" {
		return fmt.Errorf("open Antigravity.app: %w (%s)", err, strings.TrimSpace(out))
	}
	return fmt.Errorf("open Antigravity.app: %w", err)
}

func launchDesktopAppOS(opts DesktopLaunchOptions, strictTarget string) error {
	appPath := strictTarget
	if appPath == "" {
		if custom := configuredDesktopAppPath(); custom != "" {
			appPath = custom
		} else if pref := validatedPreferredDesktopAppPath(opts.PreferredAppPath); pref != "" {
			appPath = pref
		} else {
			appPath = DetectDesktopAppPath()
		}
	}
	if appPath == "" {
		return ErrDesktopAppNotFound
	}

	args := make([]string, 0, 12)
	if opts.Background {
		args = append(args, "-g")
	}
	args = append(args, "-a", appPath)

	proxy := strings.TrimSpace(opts.ProxyURL)
	if IsSafeDesktopProxyURL(proxy) {
		noProxy := strings.TrimSpace(opts.NoProxy)
		if noProxy == "" || strings.ContainsAny(noProxy, "\r\n\x00") {
			noProxy = "127.0.0.1,localhost,::1"
		}
		for _, key := range []string{"http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY", "all_proxy", "ALL_PROXY"} {
			args = append(args, "--env", key+"="+proxy)
		}
		args = append(args, "--env", "no_proxy="+noProxy, "--env", "NO_PROXY="+noProxy)
	}

	if strings.TrimSpace(strictTarget) == "" {
		if safeArgs := SanitizeDesktopExtraArgs(opts.ExtraArgs); len(safeArgs) > 0 {
			args = append(args, "--args")
			args = append(args, safeArgs...)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := darwinOpenRunner(ctx, args...)
	if err != nil {
		return classifyDarwinOpenError(err, string(out))
	}
	return nil
}
