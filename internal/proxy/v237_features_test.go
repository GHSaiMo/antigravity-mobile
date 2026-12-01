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
	"unicode/utf8"
)

func TestV237_TruncateGraphemeSafePreservesEmojiAndIndicPersianScripts(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		max    int
		suffix string
	}{
		{"zwj_family_emoji", "👨‍👩‍👧‍👦👨‍👩‍👧‍👦👨‍👩‍👧‍👦", 2, "…"},
		{"flag_emoji", "🇨🇳🇺🇸🇯🇵🇬🇧", 2, "..."},
		{"persian_zwnj", "می‌خواهم برنامه‌نویسی را یاد بگیرم", 8, "…"},
		{"hindi_combining", "नमस्ते दुनिया कंप्यूटर", 6, "…"},
		{"malayalam_combining", "മലയാളം ഭാഷ സുന്ദരമാണ്", 5, "…"},
		{"chinese_mixed", "这是一个包含中英文混合和🚀表情的超长提示文本", 10, "..."},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := truncateGraphemeSafe(tc.input, tc.max, tc.suffix)
			if !utf8.ValidString(out) {
				t.Fatalf("truncated output is not valid UTF-8: %q", out)
			}
			if !strings.HasSuffix(out, tc.suffix) {
				t.Fatalf("expected suffix %q in %q", tc.suffix, out)
			}
			// Must not end right before suffix with a dangling ZWJ (U+200D).
			core := strings.TrimSuffix(out, tc.suffix)
			if strings.HasSuffix(core, "\u200d") {
				t.Fatalf("dangling ZWJ detected in %q", out)
			}
		})
	}
}

func TestV237_McpAppViewRendersInlineAndDoesNotHideAgentReply(t *testing.T) {
	steps := []TrajectoryStep{
		{
			Type: "CORTEX_STEP_TYPE_USER_INPUT",
			UserInput: &TrajectoryUserInput{
				UserResponse: "Show dashboard",
			},
		},
		{
			Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			PlannerResponse: &TrajectoryPlannerResponse{
				Response: "Here is your interactive dashboard.",
				Thinking: "Preparing chart data",
			},
		},
		{
			Type:   "CORTEX_STEP_TYPE_MCP_TOOL",
			Status: "CORTEX_STEP_STATUS_DONE",
			McpTool: &struct {
				ServerName    string `json:"serverName,omitempty"`
				ToolName      string `json:"toolName,omitempty"`
				ArgumentsJson string `json:"argumentsJson,omitempty"`
				ToolCall      *struct {
					ID            string `json:"id,omitempty"`
					Name          string `json:"name,omitempty"`
					ArgumentsJson string `json:"argumentsJson,omitempty"`
				} `json:"toolCall,omitempty"`
				ResultString string `json:"resultString,omitempty"`
				AppView      *struct {
					ResourceURI        string `json:"resourceUri,omitempty"`
					CallToolResultJSON string `json:"callToolResultJson,omitempty"`
				} `json:"appView,omitempty"`
			}{
				ServerName: "analytics",
				ToolName:   "render_chart",
				AppView: &struct {
					ResourceURI        string `json:"resourceUri,omitempty"`
					CallToolResultJSON string `json:"callToolResultJson,omitempty"`
				}{
					ResourceURI: "ui://chart/main",
				},
			},
		},
	}

	msgs, _ := buildTrajectoryMessages(steps)
	foundReply := false
	foundEmbed := false
	for i, m := range msgs {
		if m.Type == "agent" && strings.Contains(m.Text, "Here is your interactive dashboard.") {
			foundReply = true
		}
		if m.Type == "agent" && strings.Contains(m.Text, `<agent-embed src="ui://chart/main?serverName=analytics" title="render_chart"></agent-embed>`) {
			foundEmbed = true
		}
		if i == len(msgs)-1 && m.Type == "tools" {
			t.Fatalf("trailing MCP App must not emit a collapsed tools bubble at the end of turn: %+v", msgs)
		}
	}
	if !foundReply {
		t.Fatalf("expected agent reply to stay visible, got %+v", msgs)
	}
	if !foundEmbed {
		t.Fatalf("expected inline MCP App embed bubble, got %+v", msgs)
	}

	_, _, startedAt := extractActiveTurnPlanAndFocus(steps, 0)
	if startedAt != "" {
		t.Fatalf("completed trailing MCP App must not re-arm activeFocusStartedAt, got %q", startedAt)
	}
}

func TestV237_ApprovalScopeFilterBlocksDisallowedAlwaysAllow(t *testing.T) {
	pi := &PendingInteraction{Type: "permission"}
	applyPermissionOptions(pi)
	filterPermissionOptionsByScope(pi, []string{"PERMISSION_SCOPE_ONCE"})

	if len(pi.Options) != 2 {
		t.Fatalf("expected only Allow-Once + Deny after scope filter, got %+v", pi.Options)
	}
	if pi.Options[0].Scope != 1 || !pi.Options[1].IsDeny {
		t.Fatalf("unexpected filtered options: %+v", pi.Options)
	}

	pi2 := &PendingInteraction{Type: "permission"}
	applyDirectoryScopedPermissionOptions(pi2, "~/notes/*")
	filterPermissionOptionsByScope(pi2, []string{"PERMISSION_SCOPE_ONCE", "PERMISSION_SCOPE_CONVERSATION"})
	if len(pi2.Options) != 3 {
		t.Fatalf("expected 3 options (once + conversation + deny), got %+v", pi2.Options)
	}
	for _, opt := range pi2.Options {
		if opt.Scope == 3 || opt.Scope == 4 {
			t.Fatalf("blocked project/global always-allow scope leaked: %+v", opt)
		}
	}
}

func TestV237_AdminControlsDisableMarketplaceAndLockPermissions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	var searchCalled bool
	var updatePermCalled bool
	longCNError := strings.Repeat("权限受限错误消息", 40) // 320 runes / 960 bytes; also test 100 runes = 300 bytes (>240 bytes, <240 runes)
	midCNError := strings.Repeat("拒绝修改策略", 16)    // 96 runes = 288 bytes (>240 bytes, <240 runes -> previously panicked!)

	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/FetchAdminControls":
			_, _ = w.Write([]byte(`{"adminControlsApplicable":true,"pluginControls":{"pluginsDisabled":false,"marketplaceDisabled":true},"agentControls":{"permissionPresetLocked":true,"maxPermissionPreset":"AGENT_PERMISSION_PRESET_DEFAULT"}}`))
		case "/exa.language_server_pb.LanguageServerService/SearchMarketplace":
			searchCalled = true
			_, _ = w.Write([]byte(`{"customizations":[]}`))
		case "/exa.language_server_pb.LanguageServerService/UpdatePermissionSettings":
			updatePermCalled = true
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(longCNError))
		case "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(midCNError))
		case "/exa.language_server_pb.LanguageServerService/GetAllPlugins":
			_, _ = w.Write([]byte(`{"plugins":[]}`))
		case "/exa.language_server_pb.LanguageServerService/GetSidecars",
			"/exa.language_server_pb.LanguageServerService/ListPluginAuthProviders",
			"/exa.language_server_pb.LanguageServerService/ListPluginPermissionGrants":
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})
	defer invalidateAdminControlsCache(p)

	// 1. Marketplace returns 403 MARKETPLACE_DISABLED_BY_ADMIN without falling back to SearchMarketplace.
	rec := httptest.NewRecorder()
	p.HandleMarketplace(rec, httptest.NewRequest(http.MethodGet, "/gateway/marketplace/featured", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when marketplace disabled by admin, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"MARKETPLACE_DISABLED_BY_ADMIN"`) || searchCalled {
		t.Fatalf("expected MARKETPLACE_DISABLED_BY_ADMIN without SearchMarketplace fallback; searchCalled=%v body=%s", searchCalled, rec.Body.String())
	}

	// 2. GET /gateway/plugins exposes marketplaceDisabled=true.
	recPl := httptest.NewRecorder()
	p.HandleGetPlugins(recPl, httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil))
	if recPl.Code != http.StatusOK || !strings.Contains(recPl.Body.String(), `"marketplaceDisabled":true`) {
		t.Fatalf("expected marketplaceDisabled=true in /gateway/plugins, got %d: %s", recPl.Code, recPl.Body.String())
	}

	// 3. POST /gateway/permissions blocked by admin lock BEFORE mutating local config.json.
	recPerm := httptest.NewRecorder()
	p.HandlePermissions(recPerm, httptest.NewRequest(http.MethodPost, "/gateway/permissions", strings.NewReader(`{"mode":"turbo"}`)))
	if recPerm.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when permission preset locked, got %d: %s", recPerm.Code, recPerm.Body.String())
	}
	if updatePermCalled {
		t.Fatalf("expected admin lock to block before calling UpdatePermissionSettings")
	}
	if _, err := os.Stat(resolveLocalGeminiConfigPath()); err == nil {
		t.Fatalf("expected local config.json NOT to be written when admin policy blocks permission change")
	}

	// 4. POST /gateway/cascade/permissions with multi-byte Chinese upstream error (>240 bytes, <240 runes) must not panic.
	recCasc := httptest.NewRecorder()
	p.HandleCascadePermissions(recCasc, httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions", strings.NewReader(`{"cascadeId":"11111111-2222-3333-4444-555555555555","mode":"turbo"}`)))
	if recCasc.Code != http.StatusForbidden {
		t.Fatalf("expected 403 passthrough without panic, got %d: %s", recCasc.Code, recCasc.Body.String())
	}
}

func TestV237_OAuthMissingAuthURLReturnsRetryableErrorAndCodeFallback(t *testing.T) {
	var receivedAuthCode string
	p, _ := newPhase4MockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/StartPluginAuthSignIn",
			"/exa.language_server_pb.LanguageServerService/StartMcpOAuthSignIn":
			_, _ = w.Write([]byte(`{"authUrl":""}`))
		case "/exa.language_server_pb.LanguageServerService/CompleteMcpOAuth":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			receivedAuthCode = body["authorizationCode"]
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	rec1 := httptest.NewRecorder()
	p.HandlePluginManageExtra(rec1, httptest.NewRequest(http.MethodPost, "/gateway/plugins/auth/start", strings.NewReader(`{"plugin":"github","provider":"github"}`)))
	if rec1.Code != http.StatusBadGateway || !strings.Contains(rec1.Body.String(), `"MISSING_AUTH_URL"`) || !strings.Contains(rec1.Body.String(), `"retryable":true`) {
		t.Fatalf("expected 502 MISSING_AUTH_URL for empty plugin authUrl, got %d: %s", rec1.Code, rec1.Body.String())
	}

	rec2 := httptest.NewRecorder()
	p.HandleMcpOAuth(rec2, httptest.NewRequest(http.MethodPost, "/gateway/mcp/oauth/start", strings.NewReader(`{"serverName":"linear"}`)))
	if rec2.Code != http.StatusBadGateway || !strings.Contains(rec2.Body.String(), `"MISSING_AUTH_URL"`) {
		t.Fatalf("expected 502 MISSING_AUTH_URL for empty MCP authUrl, got %d: %s", rec2.Code, rec2.Body.String())
	}

	// Legacy "code" fallback works seamlessly alongside "authorizationCode".
	rec3 := httptest.NewRecorder()
	p.HandleMcpOAuth(rec3, httptest.NewRequest(http.MethodPost, "/gateway/mcp/oauth/complete", strings.NewReader(`{"serverName":"linear","code":"legacy-code-123"}`)))
	if rec3.Code != http.StatusOK || receivedAuthCode != "legacy-code-123" {
		t.Fatalf("expected CompleteMcpOAuth legacy code fallback to forward authorizationCode, got %d code=%q body=%s", rec3.Code, receivedAuthCode, rec3.Body.String())
	}
}

func TestV237_ContextItemsOnlySendAndUserInputScopeExtraction(t *testing.T) {
	p, rec := newSendTestProxy(t)

	// Payload has ONLY items + contextItems (no model, no text, no attachments, no X-Client-Message-Id).
	payload := map[string]any{
		"cascadeId": "11111111-2222-3333-4444-555555555555",
		"items":     []any{map[string]any{"text": "check this "}},
		"contextItems": []any{
			map[string]any{"type": "conversation", "cascadeId": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "label": "Prev Chat"},
			map[string]any{"type": "link", "url": "https://antigravity.google/docs/changelog", "title": "Changelog"},
		},
	}
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	p.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("SendUserCascadeMessage failed: %d %s", rr.Code, rr.Body.String())
	}

	rec.mu.Lock()
	var forwarded map[string]any
	if len(rec.bodies) > 0 {
		forwarded = rec.bodies[len(rec.bodies)-1]
	}
	rec.mu.Unlock()
	if forwarded == nil {
		t.Fatalf("expected SendUserCascadeMessage to be forwarded upstream")
	}
	if _, leaked := forwarded["contextItems"]; leaked {
		t.Fatalf("contextItems must be normalized into items[] and stripped before forwarding: %+v", forwarded)
	}
	items, _ := forwarded["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("expected 3 items (text + conversation + link), got %d: %+v", len(items), forwarded)
	}

	// Verify TrajectoryUserInput extracts link title & conversation mention when userResponse is empty.
	rawUI := `{"items":[{"text":"See "},{"item":{"link":{"url":"https://antigravity.google","title":"Antigravity"}}},{"text":" and "},{"item":{"conversation":{"id":"abc","title":"Prev Chat"}}}]}`
	var ui TrajectoryUserInput
	if err := json.Unmarshal([]byte(rawUI), &ui); err != nil {
		t.Fatalf("unmarshal TrajectoryUserInput: %v", err)
	}
	extracted, _ := ui.ExtractTextAndSlashCommands()
	if extracted != "See [Antigravity](https://antigravity.google) and @Prev Chat" {
		t.Fatalf("unexpected extracted user input text: %q", extracted)
	}
}

func TestV237_SwarmIncrementalBoardCacheAndWeakETag(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	coordID := "22222222-3333-4444-5555-666666666666"
	workerID := "33333333-4444-5555-6666-777777777777"
	swarmDir := filepath.Join(home, ".gemini", "antigravity", "brain", coordID, ".system_generated", "swarm")
	workerLogDir := filepath.Join(home, ".gemini", "antigravity", "brain", workerID, ".system_generated", "logs")
	if err := os.MkdirAll(swarmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workerLogDir, 0o755); err != nil {
		t.Fatal(err)
	}

	membersJSON := fmt.Sprintf(`{"title":"Big Swarm","members":{"coordinator":{"conversation_id":%q,"role":"coordinator"},"worker-1":{"conversation_id":%q,"role":"worker"}}}`, coordID, workerID)
	if err := os.WriteFile(filepath.Join(swarmDir, "members.json"), []byte(membersJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workerLogDir, "transcript.jsonl"), []byte(`{"step_index":0,"type":"PLANNER_RESPONSE","status":"DONE","content":"ok"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	boardPath := filepath.Join(swarmDir, "board.jsonl")
	line1 := `{"seq":1,"agent":"coordinator","text":"hello @worker-1","time":"2026-12-01T00:00:01Z"}` + "\n"
	if err := os.WriteFile(boardPath, []byte(line1), 0o600); err != nil {
		t.Fatal(err)
	}

	snap1, notMod1, err := GetSwarmSnapshotPaged(coordID, 0, 0, 50, "")
	if err != nil || notMod1 || snap1.TotalMessages != 1 {
		t.Fatalf("unexpected snap1: err=%v notMod=%v snap=%+v", err, notMod1, snap1)
	}

	// Weak ETag W/"..." returned through Cloudflare must still match 304.
	_, notModWeak, err := GetSwarmSnapshotPaged(coordID, 0, 0, 50, "W/"+snap1.ETag)
	if err != nil || !notModWeak {
		t.Fatalf("expected weak ETag W/%s to match 304, got notMod=%v err=%v", snap1.ETag, notModWeak, err)
	}

	// Append line 2 and verify incremental board reader picks it up with updated post counts.
	time.Sleep(15 * time.Millisecond)
	line2 := `{"seq":2,"agent":"worker-1","text":"done 🚀","time":"2026-12-01T00:00:02Z"}` + "\n"
	f, err := os.OpenFile(boardPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(line2)
	_ = f.Close()

	snap2, notMod2, err := GetSwarmSnapshotPaged(coordID, 1, 0, 50, snap1.ETag)
	if err != nil || notMod2 {
		t.Fatalf("expected incremental update after board append, got notMod=%v err=%v", notMod2, err)
	}
	if snap2.TotalMessages != 2 || len(snap2.Messages) != 1 || snap2.Messages[0].Seq != 2 {
		t.Fatalf("unexpected incremental snap2: total=%d msgs=%+v", snap2.TotalMessages, snap2.Messages)
	}
}

func TestV237_ArtifactMetadataCacheBoundedEviction(t *testing.T) {
	dir := t.TempDir()
	defaultTrajCache.metadataCacheMu.Lock()
	defaultTrajCache.metadataCache = make(map[string]*metadataCacheEntry)
	defaultTrajCache.metadataCacheMu.Unlock()

	for i := 0; i < maxArtifactMetadataCacheSize+50; i++ {
		_, _ = readCachedArtifactMetadata(filepath.Join(dir, fmt.Sprintf("missing-%d.metadata.json", i)))
	}

	defaultTrajCache.metadataCacheMu.RLock()
	size := len(defaultTrajCache.metadataCache)
	defaultTrajCache.metadataCacheMu.RUnlock()
	if size > maxArtifactMetadataCacheSize {
		t.Fatalf("metadataCache exceeded hard cap %d: got %d", maxArtifactMetadataCacheSize, size)
	}
}
