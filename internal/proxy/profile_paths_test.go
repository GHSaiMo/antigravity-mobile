package proxy

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestAntigravityPathsStrictProfileIsolation(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	defaultDir := filepath.Join(tmpHome, ".gemini", "antigravity")
	if err := os.MkdirAll(defaultDir, 0o700); err != nil {
		t.Fatalf("mkdir defaultDir: %v", err)
	}
	workDir := filepath.Join(tmpHome, ".antigravity-profiles", "work", "home", ".gemini", "antigravity")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		t.Fatalf("mkdir workDir: %v", err)
	}

	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", workDir)
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", defaultDir)

	cands := antigravityHomeCandidatesForHome(tmpHome)
	if len(cands) != 1 || cands[0] != workDir {
		t.Fatalf("strict candidates = %v, want ONLY [%q]", cands, workDir)
	}
	if primary := resolveAntigravityHomeDirForHome(tmpHome); primary != workDir {
		t.Fatalf("strict primary = %q, want %q", primary, workDir)
	}

	// Fail closed when MGY_PROFILE is active without any target Antigravity data dir:
	// must NOT leak default ~/.gemini/antigravity.
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	if candsEmpty := antigravityHomeCandidatesForHome(tmpHome); len(candsEmpty) != 0 {
		t.Fatalf("expected empty candidates when strict profile has no target dir, got %v", candsEmpty)
	}
	if primaryEmpty := resolveAntigravityHomeDirForHome(tmpHome); primaryEmpty != "" {
		t.Fatalf("expected empty primary dir when strict profile has no target dir, got %q", primaryEmpty)
	}
}

func TestDesktopWakeGuardedInProfileMode(t *testing.T) {
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "1")

	cap := inspector.ProbeDesktopLaunchCapability()
	if cap.CanLaunch {
		t.Fatalf("expected ProbeDesktopLaunchCapability().CanLaunch = false in profile mode")
	}
	if cap.Reason != inspector.LaunchReasonProfileIsolated {
		t.Fatalf("expected Reason = %q, got %q", inspector.LaunchReasonProfileIsolated, cap.Reason)
	}

	err := inspector.LaunchDesktopApp(inspector.DesktopLaunchOptions{Background: true})
	if err == nil {
		t.Fatalf("expected LaunchDesktopApp to fail closed in profile mode")
	}
	status, code := classifyDesktopLaunchErrCode(err)
	if status != http.StatusConflict || code != inspector.LaunchReasonProfileIsolated {
		t.Fatalf("classifyDesktopLaunchErrCode = (%d, %q), want (%d, %q)", status, code, http.StatusConflict, inspector.LaunchReasonProfileIsolated)
	}
	if msg := formatUpstreamLaunchErrorMessage("en", code); msg == "" {
		t.Fatalf("expected non-empty localized message for %q", code)
	}
}
