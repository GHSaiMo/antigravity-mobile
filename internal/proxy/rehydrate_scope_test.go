package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func writeSampleRehydrateTranscript(t *testing.T, dir, codeFile string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tp := filepath.Join(dir, "transcript.jsonl")
	rows := []map[string]any{
		{"step_index": 0, "type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "DONE", "created_at": "2026-12-07T01:00:00Z", "content": "Keep working on scoped project"},
		{
			"step_index": 1,
			"type":       "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			"status":     "DONE",
			"created_at": "2026-12-07T01:00:05Z",
			"content":    "Editing app.go",
			"tool_calls": []map[string]any{{"name": "edit_file", "args": map[string]any{"Path": codeFile}}},
		},
		{"step_index": 2, "type": "CORTEX_STEP_TYPE_CHECKPOINT", "status": "CORTEX_STEP_STATUS_DONE", "created_at": "2026-12-07T01:00:10Z", "content": "Compacted"},
	}
	var buf bytes.Buffer
	for _, r := range rows {
		b, _ := json.Marshal(r)
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(tp, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return tp
}

func TestSanitizeRehydrateScopeAndPaths(t *testing.T) {
	if got := normalizeRehydrateScope("ALL"); got != "" {
		t.Fatalf("expected empty for ALL, got %q", got)
	}
	if got := normalizeRehydrateScope(" Include "); got != RehydrateScopeInclude {
		t.Fatalf("expected include, got %q", got)
	}
	if got := normalizeRehydrateScope("EXCLUDE"); got != RehydrateScopeExclude {
		t.Fatalf("expected exclude, got %q", got)
	}
	if got := normalizeRehydrateScope("bogus"); got != "" {
		t.Fatalf("expected empty fallback for unknown scope, got %q", got)
	}

	tmp := t.TempDir()
	a := filepath.Join(tmp, "alpha")
	b := filepath.Join(tmp, "beta")
	tooLong := filepath.Join(tmp, strings.Repeat("x", rehydrateMaxScopePathBytes+10))
	cleaned := sanitizeRehydrateProjectPaths([]string{
		a,
		a + string(filepath.Separator),
		"relative/path",
		tmp + "/../escape",
		"//unc/share",
		tooLong,
		b,
		"",
	})
	if len(cleaned) != 2 || cleaned[0] != filepath.Clean(a) || cleaned[1] != filepath.Clean(b) {
		t.Fatalf("unexpected sanitized paths: %v", cleaned)
	}
}

func TestPathMatchesScopeRootForOS(t *testing.T) {
	// Sibling prefix collision must NOT match.
	if pathMatchesScopeRootForOS("linux", "/srv/app2", "/srv/app", "/") {
		t.Fatalf("sibling prefix /srv/app2 must not match /srv/app")
	}
	if !pathMatchesScopeRootForOS("linux", "/srv/app", "/srv/app", "/") {
		t.Fatalf("exact match failed")
	}
	if !pathMatchesScopeRootForOS("linux", "/srv/app/sub", "/srv/app", "/") {
		t.Fatalf("subdir match failed")
	}
	// Case sensitivity: linux sensitive; darwin and windows case-insensitive.
	if pathMatchesScopeRootForOS("linux", "/srv/App/sub", "/srv/app", "/") {
		t.Fatalf("linux should be case-sensitive")
	}
	if !pathMatchesScopeRootForOS("darwin", "/Users/Dev/MyRepo/pkg", "/users/dev/myrepo", "/") {
		t.Fatalf("darwin should match case-insensitively")
	}
	if !pathMatchesScopeRootForOS("windows", `C:\Users\Dev\MyRepo\pkg`, `c:\users\dev\myrepo`, `\`) {
		t.Fatalf("windows should match case-insensitively")
	}
	if pathMatchesScopeRootForOS("windows", `C:\Users\Dev\MyRepo2`, `c:\users\dev\myrepo`, `\`) {
		t.Fatalf("windows sibling prefix must not match")
	}
}

func TestExtractWorktreeMainRootFromSlash_UnicodeCaseFoldSafety(t *testing.T) {
	// Turkish 'İ' (U+0130) is 2 UTF-8 bytes uppercase and 3 UTF-8 bytes under strings.ToLower;
	// ensure extracting the main root never drifts byte offsets for either exact or mixed-case markers.
	cases := []struct {
		in   string
		want string
	}{
		{"/Users/İbrahim/repo/.git/worktrees/feat-x", "/Users/İbrahim/repo"},
		{"/Users/İbrahim/repo/.GIT/Worktrees/feat-x", "/Users/İbrahim/repo"},
		{"C:/Users/İbrahim/repo/.GIT/Worktrees/feat-x", "C:/Users/İbrahim/repo"},
		{"/.git/worktrees/feat-x", ""},
		{"/Users/dev/repo/.git/modules/submod", ""},
		{"/Users/dev/repo/.git/worktrees/", ""},
	}
	for _, tc := range cases {
		if got := extractWorktreeMainRootFromSlash(tc.in); got != tc.want {
			t.Fatalf("extractWorktreeMainRootFromSlash(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRehydrateHookProjectScopeIncludeExcludeWorktreeAndCwdPriority(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// Place prefs inside ~/.multigravity/ to ensure Windows openRegularNoFollowWithValidator(..., nil)
	// is not blocked by IsSafeReadableFilePath's sensitiveDirSubstrings.
	prefsDir := filepath.Join(home, ".multigravity")
	if err := os.MkdirAll(prefsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	prefsPath := filepath.Join(prefsDir, "ai_assist_prefs.json")
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", prefsPath)

	root := t.TempDir()
	projA := filepath.Join(root, "proj-a")
	projA2 := filepath.Join(root, "proj-a2")
	projB := filepath.Join(root, "proj-b")
	subA := filepath.Join(projA, "pkg", "sub")
	worktreeA := filepath.Join(root, "proj-a_worktrees", "feat-x")
	for _, d := range []string{projA, projA2, projB, subA, worktreeA, filepath.Join(projA, ".git", "worktrees", "feat-x")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Restrict ALLOWED_WORKSPACE_ROOTS to projB only to prove rehydrate scope loader ignores it.
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", projB)

	// Simulate linked git worktree pointer file.
	gitFile := filepath.Join(worktreeA, ".git")
	gitDirTarget := filepath.Join(projA, ".git", "worktrees", "feat-x")
	if err := os.WriteFile(gitFile, []byte("gitdir: "+gitDirTarget+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	codeA := filepath.Join(projA, "app.go")
	codeA2 := filepath.Join(projA2, "app.go")
	codeB := filepath.Join(projB, "app.go")
	codeWT := filepath.Join(worktreeA, "app.go")
	for _, f := range []string{codeA, codeA2, codeB, codeWT} {
		if err := os.WriteFile(f, []byte("package app\nfunc Run() {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writePrefs := func(scope string, paths []string) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{
			"postCompactRehydrateEnabled": true,
			"postCompactRehydrateScope":   scope,
			"postCompactRehydratePaths":   paths,
		})
		if err := os.WriteFile(prefsPath, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	runHook := func(name string, wsPaths []string, cwd, code string) string {
		t.Helper()
		tp := writeSampleRehydrateTranscript(t, filepath.Join(root, "conv-"+name), code)
		req, _ := json.Marshal(rehydrateHookInput{
			ConversationID:  name,
			WorkspacePaths:  wsPaths,
			Cwd:             cwd,
			TranscriptPath:  tp,
			InitialNumSteps: 4,
		})
		var out bytes.Buffer
		if err := RunRehydrateHook(bytes.NewReader(req), &out); err != nil {
			t.Fatalf("RunRehydrateHook(%s) failed: %v", name, err)
		}
		return strings.TrimSpace(out.String())
	}

	// 1. Missing prefs file falls back to "all".
	if got := runHook("missing-prefs", []string{projB}, "", codeB); got == "{}" {
		t.Fatalf("expected injection when prefs file is missing")
	}

	// 2. Include mode with empty list suppresses all sessions.
	writePrefs("include", nil)
	if got := runHook("include-empty", []string{projA}, "", codeA); got != "{}" {
		t.Fatalf("expected {} for include mode with empty list, got %s", got)
	}

	// 3. Include projA allows projA, subdir, and linked git worktree; skips projA2 and projB.
	writePrefs("include", []string{projA})
	if got := runHook("include-a", []string{projA}, "", codeA); !strings.Contains(got, "Keep working on scoped project") {
		t.Fatalf("expected injection for included projA")
	}
	if got := runHook("include-sub-a", []string{subA}, "", codeA); !strings.Contains(got, "Keep working on scoped project") {
		t.Fatalf("expected injection for subdir of projA")
	}
	if got := runHook("include-wt-a", []string{worktreeA}, "", codeWT); !strings.Contains(got, "Keep working on scoped project") {
		t.Fatalf("expected injection for linked worktree of projA")
	}
	if got := runHook("include-a2", []string{projA2}, "", codeA2); got != "{}" {
		t.Fatalf("expected {} for sibling prefix projA2, got %s", got)
	}
	if got := runHook("include-b", []string{projB}, "", codeB); got != "{}" {
		t.Fatalf("expected {} for non-included projB, got %s", got)
	}

	// 4. WorkspacePaths takes priority over inherited unrelated Cwd.
	if got := runHook("ws-overrides-cwd", []string{projB}, projA, codeB); got != "{}" {
		t.Fatalf("expected WorkspacePaths=[projB] to ignore inherited Cwd=projA, got %s", got)
	}
	// Empty WorkspacePaths falls back to Cwd.
	if got := runHook("cwd-fallback", nil, projA, codeA); !strings.Contains(got, "Keep working on scoped project") {
		t.Fatalf("expected Cwd fallback when WorkspacePaths is empty")
	}

	// 5. Exclude mode skips projA & its linked worktree, allows projB.
	writePrefs("exclude", []string{projA})
	if got := runHook("exclude-a", []string{projA}, "", codeA); got != "{}" {
		t.Fatalf("expected {} for excluded projA")
	}
	if got := runHook("exclude-wt-a", []string{worktreeA}, "", codeWT); got != "{}" {
		t.Fatalf("expected {} for linked worktree of excluded projA")
	}
	if got := runHook("exclude-b", []string{projB}, "", codeB); !strings.Contains(got, "Keep working on scoped project") {
		t.Fatalf("expected injection for non-excluded projB")
	}
}

func TestHandleAIAssistPrefs_PersistsRehydrateScopeAnd64KiBBudget(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", filepath.Join(home, "ai_assist_prefs.json"))
	t.Setenv("MGY_HOOKS_CONFIG_PATH", filepath.Join(home, "hooks.json"))

	p := NewProxy(inspector.NewInspector(time.Second))

	// Build a payload > 32 KiB and < 64 KiB (120 long paths of ~320 bytes ≈ 39 KiB).
	longSeg := strings.Repeat("segment-", 36)
	manyPaths := make([]string, 0, 120)
	for i := 0; i < 120; i++ {
		manyPaths = append(manyPaths, filepath.Join(home, fmt.Sprintf("repo-%03d-%s", i, longSeg)))
	}
	body, _ := json.Marshal(map[string]any{
		"postCompactRehydrateScope": "include",
		"postCompactRehydratePaths": append(manyPaths, "relative/ignored"),
	})
	if len(body) <= 32*1024 || len(body) >= 64*1024 {
		t.Fatalf("test fixture size %d must be between 32 KiB and 64 KiB", len(body))
	}

	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for >32KiB scoped payload, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Prefs.PostCompactRehydrateScope != "include" || len(resp.Prefs.PostCompactRehydratePaths) != 120 {
		t.Fatalf("unexpected persisted scope=%q count=%d", resp.Prefs.PostCompactRehydrateScope, len(resp.Prefs.PostCompactRehydratePaths))
	}

	// Reset back to "all" clears scope and empty array clears paths.
	rec2 := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec2, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"postCompactRehydrateScope":"all","postCompactRehydratePaths":[]}`)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on reset, got %d", rec2.Code)
	}
	var resp2 AIAssistStatusResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if resp2.Prefs.PostCompactRehydrateScope != "" || len(resp2.Prefs.PostCompactRehydratePaths) != 0 {
		t.Fatalf("expected cleared scope/paths, got %q %v", resp2.Prefs.PostCompactRehydrateScope, resp2.Prefs.PostCompactRehydratePaths)
	}
}
