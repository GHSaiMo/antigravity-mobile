package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestV239_RPCBaselineAndCompatibility(t *testing.T) {
	base := loadRPCBaseline(t)
	if !base["SetDefaultRemotePlugin"] {
		t.Fatalf("expected SetDefaultRemotePlugin to be present in 2.39.0 RPC baseline")
	}
	if len(base) < 379 {
		t.Fatalf("expected >= 379 RPC methods in 2.39.0 baseline, got %d", len(base))
	}

	c := evaluateCompatibility(base, "2.39.0")
	if !c.Checked || !c.CoreOK {
		t.Fatalf("expected 2.39.0 compatibility Checked=true CoreOK=true, got %+v", c)
	}
	if len(c.Unavailable) != 0 || len(c.MissingRPCs) != 0 {
		t.Fatalf("expected zero unavailable features on 2.39.0, got unavailable=%v missing=%v", c.Unavailable, c.MissingRPCs)
	}
}

func TestV239_ConsolidatedThreeTierPermissions(t *testing.T) {
	if !isAntigravityVersionAtLeast("2.39.0", 2, 39, 0) {
		t.Fatalf("expected 2.39.0 >= 2.39.0")
	}
	if !isAntigravityVersionAtLeast("v2.40.1-beta", 2, 39, 0) {
		t.Fatalf("expected v2.40.1-beta >= 2.39.0")
	}
	if isAntigravityVersionAtLeast("2.38.9", 2, 39, 0) {
		t.Fatalf("expected 2.38.9 < 2.39.0")
	}

	// Upstream 2.39.0 folds legacy "default" and "sandbox" into "strict" (Request Review)
	p239 := &Proxy{}
	methods239 := loadRPCBaseline(t)
	p239.compat.setWithMethods("pid|2.39.0", evaluateCompatibility(methods239, "2.39.0"), methods239)
	if !p239.isConsolidatedPermissionsUpstream() {
		t.Fatalf("expected 2.39.0 proxy to report consolidated permissions")
	}
	st := PermissionState{
		Mode:             "default",
		Preset:           "default",
		PermissionPreset: "AGENT_PERMISSION_PRESET_DEFAULT",
	}
	folded := foldConsolidatedPermissionState(st, true)
	if !folded.ConsolidatedPresets || folded.Mode != "strict" || folded.Preset != "strict" || folded.PermissionPreset != "AGENT_PERMISSION_PRESET_REQUEST_REVIEW" {
		t.Fatalf("unexpected folded state on 2.39.0: %+v", folded)
	}

	// Upstream 2.38.0 preserves 4-tier presets unchanged
	p238 := &Proxy{}
	methods238 := map[string]bool{"GetStatus": true}
	p238.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods238, "2.38.0"), methods238)
	if p238.isConsolidatedPermissionsUpstream() {
		t.Fatalf("expected 2.38.0 proxy to preserve 4-tier permissions")
	}
	kept := foldConsolidatedPermissionState(st, false)
	if kept.ConsolidatedPresets || kept.Mode != "default" || kept.PermissionPreset != "AGENT_PERMISSION_PRESET_DEFAULT" {
		t.Fatalf("unexpected state on 2.38.0: %+v", kept)
	}
}

func TestV239_HiddenDesktopOnlyFeedbackSlashCommand(t *testing.T) {
	if !hiddenSlashCommands["feedback"] {
		t.Fatalf("expected /feedback to be hidden in hiddenSlashCommands")
	}
}

func TestV239_ErrorClassify_FiveHourLimitAndGeminiAPIKey(t *testing.T) {
	if got := classifyUpstreamErrorHeader(http.StatusTooManyRequests, []byte(`{"message":"You have reached your 5-hour rolling limit for this model group"}`)); got != ErrCodeUpstreamFiveHourLimit {
		t.Fatalf("expected %s, got %q", ErrCodeUpstreamFiveHourLimit, got)
	}
	if got := classifyUpstreamErrorHeader(http.StatusForbidden, []byte(`{"message":"Personal Gemini API key invalid or quota exceeded (API_KEY_INVALID)"}`)); got != ErrCodeGeminiAPIKeyError {
		t.Fatalf("expected %s, got %q", ErrCodeGeminiAPIKeyError, got)
	}
	if got := ClassifyErrorKind("5-hour rolling usage cap exceeded"); got != "rolling_limit_5h" {
		t.Fatalf("expected rolling_limit_5h, got %q", got)
	}
	if got := ClassifyErrorKind("Gemini API key authentication failed: API_KEY_INVALID"); got != "api_key_error" {
		t.Fatalf("expected api_key_error, got %q", got)
	}
}

func TestV239_ForkLineagePersistenceAndResolveOrigin(t *testing.T) {
	testutil.TempHome(t)
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()

	recordForkLineage("child-fork-1", "parent-conv-1", "Release Checklist", 7, true)

	rec, ok := lookupForkLineage("child-fork-1")
	if !ok {
		t.Fatalf("expected fork lineage record to exist")
	}
	if rec.ParentCascadeID != "parent-conv-1" || rec.ParentTitle != "Release Checklist" || rec.ForkStepIndex != 7 || !rec.CreateWorktree {
		t.Fatalf("unexpected fork lineage record: %+v", rec)
	}

	// Simulate fresh process reload from disk
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineageMu.Unlock()

	p := &Proxy{}
	origin := p.resolveForkOriginForCascade("child-fork-1", 0, "")
	if origin == nil {
		t.Fatalf("expected resolved fork origin from persisted file")
	}
	if origin.ParentCascadeID != "parent-conv-1" || origin.ParentTitle != "Release Checklist" || origin.ForkStepIndex != 7 || origin.IsSideQuestion {
		t.Fatalf("unexpected resolved fork origin: %+v", origin)
	}
}

func TestV239_TerminalLiveTitleExtraction(t *testing.T) {
	if got := extractOSCTerminalTitle("hello \x1b]0;npm run dev\x07 world"); got != "npm run dev" {
		t.Fatalf("BEL OSC title mismatch: got %q", got)
	}
	if got := extractOSCTerminalTitle("\x1b]2;pytest -k auth\x1b\\done\x1b]0;git status\x07"); got != "git status" {
		t.Fatalf("last OSC title should win, got %q", got)
	}
	if got := extractTerminalStreamTitle([]byte(`{"displayTitle":"go test ./..."}`)); got != "go test ./..." {
		t.Fatalf("explicit displayTitle mismatch: got %q", got)
	}
	if got := extractTerminalStreamTitle([]byte(`{"output":"\u001b]2;vite build\u0007compiling"}`)); got != "vite build" {
		t.Fatalf("embedded OSC stream title mismatch: got %q", got)
	}
}

func TestV239_AutomationsStartingState(t *testing.T) {
	const sid = "test-auto-starting-239"
	noteAutomationStarting(sid)

	now := time.Now()
	oldEventTS := now.Add(-10 * time.Minute).UTC().Format(time.RFC3339)
	if starting, _ := isAutomationStarting(sid, oldEventTS, now); !starting {
		t.Fatalf("expected starting=true when latest event predates run_now")
	}

	// Once a newer event arrives, starting clears automatically
	newEventTS := now.Add(1 * time.Second).UTC().Format(time.RFC3339)
	if starting, _ := isAutomationStarting(sid, newEventTS, now.Add(2*time.Second)); starting {
		t.Fatalf("expected starting=false once a newer event arrives")
	}

	// Expired TTL clears automatically
	noteAutomationStarting(sid)
	if starting, _ := isAutomationStarting(sid, "", now.Add(automationStartingTTL+5*time.Second)); starting {
		t.Fatalf("expected starting=false after TTL expiration")
	}
}

func TestV239_AgentPlugins110HooksReadOnlyAndFailOpen(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	globalHooksPath := filepath.Join(tmpHome, ".gemini", "config", "hooks.json")
	t.Setenv("MGY_HOOKS_CONFIG_PATH", globalHooksPath)

	// Global PreToolUse hook
	if err := os.MkdirAll(filepath.Dir(globalHooksPath), 0o755); err != nil {
		t.Fatal(err)
	}
	globalHooks := `{
		"user-guard": {
			"enabled": true,
			"PreToolUse": [
				{
					"matcher": "run_command",
					"hooks": [{"type": "command", "command": "echo check"}]
				}
			]
		}
	}`
	if err := os.WriteFile(globalHooksPath, []byte(globalHooks), 0o600); err != nil {
		t.Fatal(err)
	}

	// Workspace PreToolUse hook
	wsDir := filepath.Join(tmpHome, "workspace-demo")
	if err := os.MkdirAll(filepath.Join(wsDir, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	wsHooks := `{
		"ws-lint": {
			"enabled": true,
			"PreToolUse": [
				{
					"matcher": "edit_file",
					"hooks": [{"type": "command", "command": "npm run lint"}]
				}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(wsDir, ".agents", "hooks.json"), []byte(wsHooks), 0o600); err != nil {
		t.Fatal(err)
	}

	// Agent Plugins 1.1.0 bundled plugin hooks.json (read-only)
	pluginDir := filepath.Join(tmpHome, ".gemini", "config", "plugins", "demo-guard-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pluginHooks := `{
		"plugin-policy": {
			"enabled": true,
			"PreToolUse": [
				{
					"matcher": "run_command",
					"hooks": [{"type": "command", "command": "policy-check --token=secret123"}]
				}
			]
		}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "hooks.json"), []byte(pluginHooks), 0o600); err != nil {
		t.Fatal(err)
	}

	resp := collectLifecycleHooksForLang(wsDir, "en")
	var foundGlobal, foundWS, foundPlugin *HookEntrySummary
	for i := range resp.Hooks {
		h := &resp.Hooks[i]
		switch h.Scope {
		case "global":
			if h.Name == "user-guard" {
				foundGlobal = h
			}
		case "workspace":
			if h.Name == "ws-lint" {
				foundWS = h
			}
		case "plugin":
			if h.Name == "plugin-policy" {
				foundPlugin = h
			}
		}
	}
	if foundGlobal == nil || foundGlobal.ReadOnly || foundGlobal.FailMode != "fail_open" {
		t.Fatalf("expected global PreToolUse hook to be writable and fail_open, got %+v", foundGlobal)
	}
	if foundWS == nil || foundWS.ReadOnly || foundWS.FailMode != "fail_open" {
		t.Fatalf("expected workspace PreToolUse hook to be writable and fail_open, got %+v", foundWS)
	}
	if foundPlugin == nil || !foundPlugin.ReadOnly || foundPlugin.PluginName != "demo-guard-plugin" || foundPlugin.FailMode != "" {
		t.Fatalf("expected plugin hook to be readOnly with pluginName=demo-guard-plugin and empty failMode, got %+v", foundPlugin)
	}

	// Attempting to toggle a plugin hook must be rejected with HTTP 400
	p := &Proxy{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/hooks/toggle", strings.NewReader(`{"scope":"plugin","name":"plugin-policy","enabled":false}`))
	p.HandleLifecycleHooks(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected HTTP 400 when toggling read-only plugin hook, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestV239_RemoteToolsHandlers_SuccessAndUnsupportedFallback(t *testing.T) {
	t.Run("success_paths", func(t *testing.T) {
		var defaultPluginSet string
		var uploadedSkillName string
		var movedTargetProject string

		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/UpdateAgentRemoteSession"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				movedTargetProject, _ = body["projectId"].(string)
				_, _ = w.Write([]byte(`{"ok":true}`))
			case strings.HasSuffix(r.URL.Path, "/UploadRemoteSkill"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				uploadedSkillName, _ = body["name"].(string)
				_, _ = w.Write([]byte(`{"uploaded":true}`))
			case strings.HasSuffix(r.URL.Path, "/ListRemotePlugins"):
				_, _ = w.Write([]byte(`{"plugins":[{"id":"cloud-runner","name":"Cloud Runner","isDefault":false}]}`))
			case strings.HasSuffix(r.URL.Path, "/SetDefaultRemotePlugin"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				defaultPluginSet, _ = body["pluginId"].(string)
				_, _ = w.Write([]byte(`{}`))
			default:
				http.NotFound(w, r)
			}
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.39.0", evaluateCompatibility(methods, "2.39.0"), methods)

		// 1. Move remote conversation to project
		recMove := httptest.NewRecorder()
		p.HandleRemoteMoveProject(recMove, httptest.NewRequest(http.MethodPost, "/gateway/remote/move-project", strings.NewReader(`{"cascadeId":"c-remote-1","projectId":"proj-cloud-9"}`)))
		if recMove.Code != http.StatusOK || movedTargetProject != "proj-cloud-9" || !strings.Contains(recMove.Body.String(), `"ok":true`) {
			t.Fatalf("move project failed: code=%d target=%q body=%s", recMove.Code, movedTargetProject, recMove.Body.String())
		}

		// 2. Upload remote skill from temp HOME skill file
		tmpHome := testutil.TempHome(t)
		skillDir := filepath.Join(tmpHome, ".gemini", "antigravity", "skills", "demo-skill")
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			t.Fatal(err)
		}
		skillFile := filepath.Join(skillDir, "SKILL.md")
		if err := os.WriteFile(skillFile, []byte("# Demo Skill\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		postBody, _ := json.Marshal(map[string]string{"name": "demo-skill", "skillPath": skillDir})
		recSkill := httptest.NewRecorder()
		p.HandleRemoteSkills(recSkill, httptest.NewRequest(http.MethodPost, "/gateway/remote/skills", strings.NewReader(string(postBody))))
		if recSkill.Code != http.StatusOK || uploadedSkillName != "demo-skill" || !strings.Contains(recSkill.Body.String(), `"ok":true`) {
			t.Fatalf("upload remote skill failed: code=%d name=%q body=%s", recSkill.Code, uploadedSkillName, recSkill.Body.String())
		}

		// 3. List remote plugins + SetDefaultRemotePlugin
		recList := httptest.NewRecorder()
		p.HandleRemotePlugins(recList, httptest.NewRequest(http.MethodGet, "/gateway/remote/plugins", nil))
		if recList.Code != http.StatusOK || !strings.Contains(recList.Body.String(), `"cloud-runner"`) {
			t.Fatalf("list remote plugins failed: code=%d body=%s", recList.Code, recList.Body.String())
		}

		recDef := httptest.NewRecorder()
		p.HandleRemotePlugins(recDef, httptest.NewRequest(http.MethodPost, "/gateway/remote/plugins", strings.NewReader(`{"action":"set_default","pluginId":"cloud-runner","enabled":true}`)))
		if recDef.Code != http.StatusOK || defaultPluginSet != "cloud-runner" || !strings.Contains(recDef.Body.String(), `"ok":true`) {
			t.Fatalf("set default remote plugin failed: code=%d plugin=%q body=%s", recDef.Code, defaultPluginSet, recDef.Body.String())
		}
	})

	t.Run("unimplemented_returns_graceful_unsupported", func(t *testing.T) {
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"remote backend disabled"}`))
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.39.0", evaluateCompatibility(methods, "2.39.0"), methods)

		rec := httptest.NewRecorder()
		p.HandleRemotePlugins(rec, httptest.NewRequest(http.MethodGet, "/gateway/remote/plugins", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unsupported":true`) {
			t.Fatalf("expected graceful unsupported:true, got code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}
