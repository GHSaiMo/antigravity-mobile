package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestV234_NeonAndOrchestratorModelMappings(t *testing.T) {
	resetLiveModels(t)

	cases := []struct {
		id   string
		enum string
	}{
		{"gemini-4-neon-xhigh", "MODEL_PLACEHOLDER_M535"},
		{"gemini-4-neon-high", "MODEL_PLACEHOLDER_M532"},
		{"gemini-4-neon-medium", "MODEL_PLACEHOLDER_M533"},
		{"gemini-4-neon-low", "MODEL_PLACEHOLDER_M534"},
		{"gemini-pro-orchestrator-neon", "MODEL_PLACEHOLDER_M537"},
		{"gemini-flash-worker-agy", "MODEL_PLACEHOLDER_M669"},
	}
	for _, tc := range cases {
		if got := resolveModelEnum(tc.id); got != tc.enum {
			t.Errorf("resolveModelEnum(%q) = %q, want %q", tc.id, got, tc.enum)
		}
		if got := canonicalModelName(tc.enum); got != tc.id {
			t.Errorf("canonicalModelName(%q) = %q, want %q", tc.enum, got, tc.id)
		}
	}

	raw := map[string]upstreamModel{
		"gemini-4-neon-high":           {DisplayName: "Gemini 4 Neon (High)", Model: "MODEL_PLACEHOLDER_M532", ModelProvider: "MODEL_PROVIDER_GOOGLE", Recommended: true, TagTitle: "New"},
		"gemini-4-neon-xhigh":          {DisplayName: "Gemini 4 Neon (XHigh)", Model: "MODEL_PLACEHOLDER_M535", ModelProvider: "MODEL_PROVIDER_GOOGLE", Recommended: true, TagTitle: "New"},
		"gemini-pro-orchestrator-neon": {DisplayName: "Orchestrator (Neon)", Model: "MODEL_PLACEHOLDER_M537", ModelProvider: "MODEL_PROVIDER_GOOGLE", Recommended: true, TagTitle: "New"},
	}
	curated := []string{"gemini-4-neon-high", "gemini-4-neon-xhigh", "gemini-pro-orchestrator-neon"}
	o, bi, be := buildModelTables(raw, curated)
	liveModels.set(o, bi, be, "gemini-4-neon-high")

	res, live := liveModels.snapshot()
	if !live {
		t.Fatal("expected live snapshot")
	}
	if res.Defaults["gemini"] != "gemini-4-neon-high" {
		t.Fatalf("gemini default = %q, want gemini-4-neon-high", res.Defaults["gemini"])
	}
	if res.Defaults["orchestrator"] != "gemini-pro-orchestrator-neon" {
		t.Fatalf("orchestrator default = %q, want gemini-pro-orchestrator-neon", res.Defaults["orchestrator"])
	}
	if liveModels.displayName("gemini-4-neon-xhigh") != "Gemini 4 Neon (XHigh)" {
		t.Fatalf("xhigh displayName = %q, want Gemini 4 Neon (XHigh)", liveModels.displayName("gemini-4-neon-xhigh"))
	}
}

func TestV234_SlashCommandDefinitionPathPropagation(t *testing.T) {
	raw := []upstreamSlashCommand{
		{
			Info:        json.RawMessage(`{"name":"demo-skill","type":"SLASH_COMMAND_TYPE_SKILL","icon":"code_blocks","definitionPath":"/tmp/skills/demo-skill/SKILL.md"}`),
			Title:       "demo-skill",
			Description: "Demo skill",
		},
	}
	opts, _ := buildSlashCommandTables(raw)
	var found *SlashCommandOption
	for i := range opts {
		if opts[i].Name == "demo-skill" {
			found = &opts[i]
			break
		}
	}
	if found == nil {
		t.Fatal("demo-skill missing from options")
	}
	if found.DefinitionPath != "/tmp/skills/demo-skill/SKILL.md" {
		t.Fatalf("DefinitionPath = %q, want /tmp/skills/demo-skill/SKILL.md", found.DefinitionPath)
	}

	var ui TrajectoryUserInput
	inputJSON := `{"items":[{"item":{"slashCommand":{"info":{"name":"demo-skill","type":"SLASH_COMMAND_TYPE_SKILL","definitionPath":"/tmp/skills/demo-skill/SKILL.md"}}}},{"text":" hello"}]}`
	if err := json.Unmarshal([]byte(inputJSON), &ui); err != nil {
		t.Fatalf("unmarshal TrajectoryUserInput: %v", err)
	}
	_, mentions := ui.ExtractTextAndSlashCommands()
	if len(mentions) != 1 || mentions[0].DefinitionPath != "/tmp/skills/demo-skill/SKILL.md" {
		t.Fatalf("mentions = %+v, want definitionPath preserved", mentions)
	}
}

func TestV234_McpAppResourceBridgeAndFileContentRouting(t *testing.T) {
	var calls []string
	var resourceCalls int
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetMcpAppResource"):
			calls = append(calls, "GetMcpAppResource:"+stringField(body["serverName"]))
			resourceCalls++
			if resourceCalls == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"code":"unavailable","message":"server not started"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"contents":[{"uri":"ui://weather-app/card","mimeType":"text/html","text":"<h1>Sunny</h1>"}]}`))
		case strings.HasSuffix(r.URL.Path, "/LaunchMcpApp"):
			calls = append(calls, "LaunchMcpApp:"+stringField(body["serverName"]))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	// 1. /api/v1/files/content?uri=ui://weather-app/card auto-infers serverName, auto-launches, and returns HTML content.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri=ui://weather-app/card", nil)
	rec := httptest.NewRecorder()
	p.HandleFileContent(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleFileContent ui:// status=%d body=%s", rec.Code, rec.Body.String())
	}
	var fc FileContentResult
	if err := json.Unmarshal(rec.Body.Bytes(), &fc); err != nil {
		t.Fatalf("unmarshal FileContentResult: %v", err)
	}
	if fc.Content != "<h1>Sunny</h1>" {
		t.Fatalf("content = %q, want <h1>Sunny</h1>", fc.Content)
	}
	if got := strings.Join(calls, ","); got != "GetMcpAppResource:weather-app,LaunchMcpApp:weather-app,GetMcpAppResource:weather-app" {
		t.Fatalf("unexpected RPC sequence: %s", got)
	}

	// 2. /gateway/mcp/app/resource also normalizes content field for direct callers.
	req2 := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/resource", strings.NewReader(`{"uri":"ui://weather-app/card"}`))
	rec2 := httptest.NewRecorder()
	p.HandleMcpApp(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("HandleMcpApp resource status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	var m map[string]interface{}
	if err := json.Unmarshal(rec2.Body.Bytes(), &m); err != nil {
		t.Fatalf("unmarshal resource resp: %v", err)
	}
	if m["content"] != "<h1>Sunny</h1>" {
		t.Fatalf("normalized content = %v, want <h1>Sunny</h1>", m["content"])
	}
}

func stringField(v interface{}) string {
	s, _ := v.(string)
	return s
}

func TestV234_GitStatusCacheAndInvalidation(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-m", "init")

	invalidateGitStatusCache(dir)
	defer invalidateGitStatusCache(dir)

	st1, err := gitStatusCached(context.Background(), dir, false)
	if err != nil {
		t.Fatalf("gitStatusCached 1: %v", err)
	}
	if !st1.Clean {
		t.Fatalf("expected clean repo, got %+v", st1.Files)
	}

	// Create a new file on disk; cached status should still report clean within TTL.
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st2, err := gitStatusCached(context.Background(), dir, false)
	if err != nil {
		t.Fatalf("gitStatusCached 2: %v", err)
	}
	if !st2.Clean {
		t.Fatalf("expected cached clean response within TTL, got %+v", st2.Files)
	}

	// Invalidating cache immediately observes b.txt.
	invalidateGitStatusCache(dir)
	st3, err := gitStatusCached(context.Background(), dir, false)
	if err != nil {
		t.Fatalf("gitStatusCached 3: %v", err)
	}
	if st3.Clean || len(st3.Files) != 1 || st3.Files[0].Path != "b.txt" {
		t.Fatalf("expected b.txt after invalidation, got %+v", st3.Files)
	}
}

func TestMcpApp_StripsSyntheticServerNameQueryAndHydratesStepContext(t *testing.T) {
	var seenURIs []string
	var seenServers []string
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.HasSuffix(r.URL.Path, "/GetMcpAppResource") {
			u := stringField(body["uri"])
			s := stringField(body["serverName"])
			seenURIs = append(seenURIs, u)
			seenServers = append(seenServers, s)
			// Real MCP servers reject synthetic ?serverName= query parameters with an error -> HTTP 500.
			if strings.Contains(u, "serverName=") {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"internal","message":"resource not found: ` + u + `"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"html":"<h1>Actions Dashboard</h1>","mimeType":"text/html;profile=mcp-app"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	// 1. Parse trajectory containing an MCP App tool step (exact shape of TestFlight feedback).
	raw := &upstreamTrajectoryResp{}
	raw.Trajectory.CascadeID = "cid-actions-1"
	raw.Trajectory.Steps = []TrajectoryStep{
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
				ServerName: "github_plugin",
				ToolCall: &struct {
					ID            string `json:"id,omitempty"`
					Name          string `json:"name,omitempty"`
					ArgumentsJson string `json:"argumentsJson,omitempty"`
				}{
					ID:            "call-1",
					Name:          "open_actions",
					ArgumentsJson: `{"repo":"owner/app"}`,
				},
				AppView: &struct {
					ResourceURI        string `json:"resourceUri,omitempty"`
					CallToolResultJSON string `json:"callToolResultJson,omitempty"`
				}{
					ResourceURI:        "ui://github/actions.html",
					CallToolResultJSON: `{"content":[{"type":"text","text":"ok"}],"structuredContent":{"runs":3}}`,
				},
			},
		},
	}
	details := p.ParseTrajectoryDetails(raw)
	if len(details.AllMessages) == 0 || !strings.Contains(details.AllMessages[0].Text, `src="ui://github/actions.html?serverName=github_plugin#mgy=cid-actions-1:0"`) {
		t.Fatalf("unexpected embed message: %+v", details.AllMessages)
	}

	// 2. Request /api/v1/files/content with the synthesized ?serverName=...#mgy=<cid>:<step> embed URI.
	embedURI := "ui://github/actions.html?serverName=github_plugin#mgy=cid-actions-1:0"
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(embedURI)+"&cascade_id=cid-actions-1", nil)
	rec := httptest.NewRecorder()
	p.HandleFileContent(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleFileContent status=%d body=%s", rec.Code, rec.Body.String())
	}
	var fc FileContentResult
	if err := json.Unmarshal(rec.Body.Bytes(), &fc); err != nil {
		t.Fatalf("unmarshal FileContentResult: %v", err)
	}
	if fc.Filename != "actions.html" {
		t.Fatalf("Filename = %q, want actions.html", fc.Filename)
	}
	if fc.Content != "<h1>Actions Dashboard</h1>" {
		t.Fatalf("Content = %q, want <h1>Actions Dashboard</h1>", fc.Content)
	}
	if fc.McpServerName != "github_plugin" || fc.McpToolName != "open_actions" || fc.McpToolInput != `{"repo":"owner/app"}` || !strings.Contains(fc.McpToolResult, `"runs":3`) {
		t.Fatalf("expected hydrated MCP context, got %+v", fc)
	}
	if len(seenURIs) != 1 || seenURIs[0] != "ui://github/actions.html" || seenServers[0] != "github_plugin" {
		t.Fatalf("upstream received uri=%v server=%v, want ui://github/actions.html + github_plugin", seenURIs, seenServers)
	}

	// 3. Preserve legitimate non-synthetic query parameters while stripping serverName.
	embedWithParam := "ui://github/actions.html?tab=runs&serverName=github_plugin"
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape(embedWithParam), nil)
	rec2 := httptest.NewRecorder()
	p.HandleFileContent(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("HandleFileContent with tab param status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if seenURIs[len(seenURIs)-1] != "ui://github/actions.html?tab=runs" {
		t.Fatalf("expected preserved tab query param, got %q", seenURIs[len(seenURIs)-1])
	}
}

func TestMcpApp_NamespaceMismatchFallbackAndProtoTranslation(t *testing.T) {
	var callBodies []map[string]interface{}
	var launchBodies []map[string]interface{}
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetMcpAppResource"):
			srv := stringField(body["serverName"])
			u := stringField(body["uri"])
			if srv == "analytics" && u == "ui://chart/main" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"html":"<div>Chart</div>","mimeType":"text/html;profile=mcp-app"}`))
				return
			}
			if srv == "tasks_tasks" && u == "ui://tasks/actions.html" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"html":"<div>Tasks</div>","mimeType":"text/html;profile=mcp-app"}`))
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"mcp server not found"}`))
		case strings.HasSuffix(r.URL.Path, "/GetMcpServerStates"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"states":[{"spec":{"serverName":"tasks_tasks","pluginName":"tasks"},"tools":[{"name":"open_tasks","_meta":{"ui":{"resourceUri":"ui://tasks/actions.html"}}}]}]}`))
		case strings.HasSuffix(r.URL.Path, "/CallMcpAppTool"):
			callBodies = append(callBodies, body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"callToolResultJson":"{\"content\":[{\"type\":\"text\",\"text\":\"saved\"}],\"structuredContent\":{\"ok\":true}}"}`))
		case strings.HasSuffix(r.URL.Path, "/LaunchMcpApp"):
			launchBodies = append(launchBodies, body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"callToolResultJson":"{}"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	// 1. /gateway/mcp/app/resource must allow ui:// host ("chart") != serverName ("analytics").
	req1 := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/resource", strings.NewReader(`{"uri":"ui://chart/main","serverName":"analytics"}`))
	rec1 := httptest.NewRecorder()
	p.HandleMcpApp(rec1, req1)
	var m1 map[string]interface{}
	if rec1.Code != http.StatusOK || json.Unmarshal(rec1.Body.Bytes(), &m1) != nil || stringField(m1["content"]) != "<div>Chart</div>" {
		t.Fatalf("expected 200 for host!=serverName, got %d body=%s", rec1.Code, rec1.Body.String())
	}

	// 2. Explicit ?serverName= mismatch must still be blocked with 403.
	req2 := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/resource", strings.NewReader(`{"uri":"ui://chart/main?serverName=evil","serverName":"analytics"}`))
	rec2 := httptest.NewRecorder()
	p.HandleMcpApp(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for explicit serverName mismatch, got %d body=%s", rec2.Code, rec2.Body.String())
	}

	// 3. Bare ui://tasks/actions.html without ?serverName= discovers plugin server tasks_tasks via GetMcpServerStates.
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape("ui://tasks/actions.html"), nil)
	rec3 := httptest.NewRecorder()
	p.HandleFileContent(rec3, req3)
	var fc3 FileContentResult
	if rec3.Code != http.StatusOK || json.Unmarshal(rec3.Body.Bytes(), &fc3) != nil || fc3.Content != "<div>Tasks</div>" {
		t.Fatalf("expected fallback server discovery to succeed, got %d body=%s", rec3.Code, rec3.Body.String())
	}

	// 4. Genuine missing resource normalizes upstream 500 "not found" -> 404 + X-Mgy-Error: mcp_app_resource_failed.
	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri="+url.QueryEscape("ui://missing/none.html?serverName=missing_srv"), nil)
	rec4 := httptest.NewRecorder()
	p.HandleFileContent(rec4, req4)
	if rec4.Code != http.StatusNotFound || rec4.Header().Get(HeaderMgyError) != "mcp_app_resource_failed" {
		t.Fatalf("expected 404 + mcp_app_resource_failed, got %d hdr=%q body=%s", rec4.Code, rec4.Header().Get(HeaderMgyError), rec4.Body.String())
	}

	// 5. /gateway/mcp/app/call translates arguments -> argumentsJson and appUri -> clean appResourceUri.
	req5 := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/call", strings.NewReader(`{"toolName":"save_board","arguments":{"id":42},"appUri":"ui://tasks/actions.html?serverName=tasks_tasks","serverName":"tasks_tasks","cascadeId":"cid-9"}`))
	rec5 := httptest.NewRecorder()
	p.HandleMcpApp(rec5, req5)
	if rec5.Code != http.StatusOK {
		t.Fatalf("HandleMcpApp call status=%d body=%s", rec5.Code, rec5.Body.String())
	}
	if len(callBodies) != 1 {
		t.Fatalf("expected 1 CallMcpAppTool call, got %d", len(callBodies))
	}
	cb := callBodies[0]
	if _, hasBad := cb["arguments"]; hasBad {
		t.Fatalf("CallMcpAppTool must not send raw 'arguments' field: %+v", cb)
	}
	if _, hasBad := cb["appUri"]; hasBad {
		t.Fatalf("CallMcpAppTool must not send unknown 'appUri' field: %+v", cb)
	}
	if stringField(cb["argumentsJson"]) != `{"id":42}` || stringField(cb["appResourceUri"]) != "ui://tasks/actions.html" || stringField(cb["cascadeId"]) != "cid-9" || stringField(cb["serverName"]) != "tasks_tasks" {
		t.Fatalf("unexpected CallMcpAppTool payload: %+v", cb)
	}
	var callResp map[string]interface{}
	if err := json.Unmarshal(rec5.Body.Bytes(), &callResp); err != nil {
		t.Fatalf("unmarshal call resp: %v", err)
	}
	if _, hasTR := callResp["toolResult"]; !hasTR {
		t.Fatalf("expected normalized toolResult in CallMcpAppTool response, got %+v", callResp)
	}

	// 6. /gateway/mcp/app/launch translates arguments -> argumentsJson and omits unknown uri field.
	req6 := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/launch", strings.NewReader(`{"serverName":"tasks_tasks","toolName":"open_tasks","uri":"ui://tasks/actions.html","arguments":{"view":"all"},"cascadeId":"cid-9"}`))
	rec6 := httptest.NewRecorder()
	p.HandleMcpApp(rec6, req6)
	if rec6.Code != http.StatusOK || len(launchBodies) != 1 {
		t.Fatalf("HandleMcpApp launch status=%d count=%d body=%s", rec6.Code, len(launchBodies), rec6.Body.String())
	}
	if _, hasURI := launchBodies[0]["uri"]; hasURI {
		t.Fatalf("LaunchMcpApp must not send unknown 'uri' field: %+v", launchBodies[0])
	}
	if stringField(launchBodies[0]["argumentsJson"]) != `{"view":"all"}` || stringField(launchBodies[0]["toolName"]) != "open_tasks" {
		t.Fatalf("unexpected LaunchMcpApp payload: %+v", launchBodies[0])
	}
}

func TestMcpApp_CrossConversationAndMultiStepIsolation(t *testing.T) {
	var seenResourceURIs []string
	var seenCallURIs []string
	var upstreamTrajCalls int

	makeMcpStep := func(uri, argsJSON, resultJSON string) TrajectoryStep {
		return TrajectoryStep{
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
				ServerName:    "quick-choice_cards",
				ToolName:      "show_choices",
				ArgumentsJson: argsJSON,
				AppView: &struct {
					ResourceURI        string `json:"resourceUri,omitempty"`
					CallToolResultJSON string `json:"callToolResultJson,omitempty"`
				}{
					ResourceURI:        uri,
					CallToolResultJSON: resultJSON,
				},
			},
		}
	}

	rawA := &upstreamTrajectoryResp{}
	rawA.Trajectory.CascadeID = "cid-iso-A"
	rawA.Trajectory.Steps = []TrajectoryStep{
		makeMcpStep("ui://quick-choice/card.html", `{"q":"A-step0"}`, `{"structuredContent":{"choice":"A0"}}`),
		makeMcpStep("ui://quick-choice/card.html", `{"q":"A-step1"}`, `{"structuredContent":{"choice":"A1"}}`),
		makeMcpStep("ui://quick-choice/card.html#view=detail", `{"q":"A-frag"}`, `{"structuredContent":{"choice":"AFrag"}}`),
	}
	rawB := &upstreamTrajectoryResp{}
	rawB.Trajectory.CascadeID = "cid-iso-B"
	rawB.Trajectory.Steps = []TrajectoryStep{
		makeMcpStep("ui://quick-choice/card.html", `{"q":"B-step0"}`, `{"structuredContent":{"choice":"B0"}}`),
	}

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetMcpAppResource"):
			u := stringField(body["uri"])
			seenResourceURIs = append(seenResourceURIs, u)
			if strings.Contains(u, "mgy=") || strings.Contains(u, "serverName=") {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"message":"leaked synthetic param: ` + u + `"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"html":"<div>static-card</div>","mimeType":"text/html;profile=mcp-app"}`))
		case strings.HasSuffix(r.URL.Path, "/CallMcpAppTool"):
			seenCallURIs = append(seenCallURIs, stringField(body["appResourceUri"]))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"callToolResultJson":"{\"content\":[{\"type\":\"text\",\"text\":\"ok\"}]}"}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			upstreamTrajCalls++
			cid := stringField(body["cascadeId"])
			w.Header().Set("Content-Type", "application/json")
			if cid == "cid-iso-B" {
				_ = json.NewEncoder(w).Encode(rawB)
				return
			}
			_ = json.NewEncoder(w).Encode(rawA)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	// Clear shared caches for deterministic isolation testing.
	mcpAppStepCacheMu.Lock()
	mcpAppStepCache = map[string]mcpAppStepContext{}
	mcpAppStepCacheMu.Unlock()
	defaultTrajCache.trajCacheMu.Lock()
	delete(defaultTrajCache.trajCache, "cid-iso-A")
	delete(defaultTrajCache.trajCache, "cid-iso-B")
	delete(defaultTrajCache.trajCache, "cid-iso-uncached")
	defaultTrajCache.trajCacheMu.Unlock()

	detailsA := p.ParseTrajectoryDetails(rawA)
	detailsB := p.ParseTrajectoryDetails(rawB)

	// 1. Distinct scoped embed URIs across conversations, steps, and pre-existing fragments.
	if len(detailsA.AllMessages) != 3 {
		t.Fatalf("expected 3 messages in A, got %d", len(detailsA.AllMessages))
	}
	wantA0 := `src="ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-A:0"`
	wantA1 := `src="ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-A:1"`
	wantA2 := `src="ui://quick-choice/card.html?serverName=quick-choice_cards#view=detail~mgy=cid-iso-A:2"`
	wantB0 := `src="ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-B:0"`
	if !strings.Contains(detailsA.AllMessages[0].Text, wantA0) {
		t.Fatalf("A[0] missing %s: %s", wantA0, detailsA.AllMessages[0].Text)
	}
	if !strings.Contains(detailsA.AllMessages[1].Text, wantA1) {
		t.Fatalf("A[1] missing %s: %s", wantA1, detailsA.AllMessages[1].Text)
	}
	if !strings.Contains(detailsA.AllMessages[2].Text, wantA2) {
		t.Fatalf("A[2] missing %s: %s", wantA2, detailsA.AllMessages[2].Text)
	}
	if len(detailsB.AllMessages) != 1 || !strings.Contains(detailsB.AllMessages[0].Text, wantB0) {
		t.Fatalf("B[0] missing %s: %+v", wantB0, detailsB.AllMessages)
	}

	fetchEmbed := func(embedURI, cid string) FileContentResult {
		t.Helper()
		u := "/api/v1/files/content?uri=" + url.QueryEscape(embedURI)
		if cid != "" {
			u += "&cascade_id=" + url.QueryEscape(cid)
		}
		req := httptest.NewRequest(http.MethodGet, u, nil)
		rec := httptest.NewRecorder()
		p.HandleFileContent(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("HandleFileContent(%s, %s) status=%d body=%s", embedURI, cid, rec.Code, rec.Body.String())
		}
		var fc FileContentResult
		if err := json.Unmarshal(rec.Body.Bytes(), &fc); err != nil {
			t.Fatalf("unmarshal FileContentResult: %v", err)
		}
		return fc
	}

	// 2. Per-step and cross-conversation hydration stays exact; upstream receives clean URIs (including original #view=detail).
	fcA0 := fetchEmbed("ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-A:0", "cid-iso-A")
	fcA1 := fetchEmbed("ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-A:1", "cid-iso-A")
	fcA2 := fetchEmbed("ui://quick-choice/card.html?serverName=quick-choice_cards#view=detail~mgy=cid-iso-A:2", "cid-iso-A")
	fcB0 := fetchEmbed("ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-B:0", "cid-iso-B")

	if !strings.Contains(fcA0.McpToolResult, `"A0"`) || !strings.Contains(fcA0.McpToolInput, `"A-step0"`) {
		t.Fatalf("A0 context mismatch: %+v", fcA0)
	}
	if !strings.Contains(fcA1.McpToolResult, `"A1"`) || !strings.Contains(fcA1.McpToolInput, `"A-step1"`) {
		t.Fatalf("A1 context mismatch: %+v", fcA1)
	}
	if !strings.Contains(fcA2.McpToolResult, `"AFrag"`) || !strings.Contains(fcA2.McpToolInput, `"A-frag"`) {
		t.Fatalf("A2 (pre-existing fragment) context mismatch: %+v", fcA2)
	}
	if !strings.Contains(fcB0.McpToolResult, `"B0"`) || !strings.Contains(fcB0.McpToolInput, `"B-step0"`) {
		t.Fatalf("B0 context mismatch: %+v", fcB0)
	}
	if len(seenResourceURIs) < 4 || seenResourceURIs[0] != "ui://quick-choice/card.html" || seenResourceURIs[2] != "ui://quick-choice/card.html#view=detail" {
		t.Fatalf("unexpected upstream GetMcpAppResource URIs: %v", seenResourceURIs)
	}

	// 3. Uncached conversation must NEVER receive A or B's payload via global latest fallback.
	if _, ok := lookupMcpAppStepContext("cid-iso-uncached", "quick-choice_cards", "ui://quick-choice/card.html", 0, true); ok {
		t.Fatalf("uncached cascade must not hit global latest fallback with stepIdx")
	}
	if _, ok := lookupMcpAppStepContext("cid-iso-uncached", "quick-choice_cards", "ui://quick-choice/card.html", 0, false); ok {
		t.Fatalf("uncached cascade must not hit global latest fallback without stepIdx")
	}

	// 4. Warm trajCache + evicted mcpAppStepCache must rehydrate in-memory without an upstream RPC.
	parsedSigA := rawTrajectorySignature(rawA)
	defaultTrajCache.trajCacheMu.Lock()
	defaultTrajCache.trajCache["cid-iso-A"] = &trajectoryCacheEntry{
		fetchedAt: time.Now(),
		data:      rawA,
		parsed:    &detailsA,
		parsedSig: parsedSigA,
	}
	defaultTrajCache.trajCacheMu.Unlock()
	mcpAppStepCacheMu.Lock()
	mcpAppStepCache = map[string]mcpAppStepContext{}
	mcpAppStepCacheMu.Unlock()

	beforeCalls := upstreamTrajCalls
	fcA0Warm := fetchEmbed("ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-A:0", "cid-iso-A")
	if !strings.Contains(fcA0Warm.McpToolResult, `"A0"`) {
		t.Fatalf("warm trajCache rehydration failed for A0: %+v", fcA0Warm)
	}
	if upstreamTrajCalls != beforeCalls {
		t.Fatalf("warm trajCache rehydration should not call upstream, got %d new calls", upstreamTrajCalls-beforeCalls)
	}

	// 5. Cold cache (after gateway restart: both mcpAppStepCache and trajCache empty) must rehydrate via upstream fetch.
	mcpAppStepCacheMu.Lock()
	mcpAppStepCache = map[string]mcpAppStepContext{}
	mcpAppStepCacheMu.Unlock()
	defaultTrajCache.trajCacheMu.Lock()
	delete(defaultTrajCache.trajCache, "cid-iso-B")
	defaultTrajCache.trajCacheMu.Unlock()

	fcB0Cold := fetchEmbed("ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-B:0", "")
	if !strings.Contains(fcB0Cold.McpToolResult, `"B0"`) {
		t.Fatalf("cold cache rehydration via #mgy fragment failed for B0: %+v", fcB0Cold)
	}
	if upstreamTrajCalls != beforeCalls+1 {
		t.Fatalf("expected 1 upstream trajectory call for cold rehydration, got %d", upstreamTrajCalls-beforeCalls)
	}

	// 6. CallMcpAppTool strips #mgy=... before forwarding appResourceUri upstream.
	callReq := httptest.NewRequest(http.MethodPost, "/gateway/mcp/app/call", strings.NewReader(`{"toolName":"show_choices","arguments":{"pick":"x"},"appUri":"ui://quick-choice/card.html?serverName=quick-choice_cards#mgy=cid-iso-B:0","serverName":"quick-choice_cards","cascadeId":"cid-iso-B"}`))
	callRec := httptest.NewRecorder()
	p.HandleMcpApp(callRec, callReq)
	if callRec.Code != http.StatusOK || len(seenCallURIs) != 1 || seenCallURIs[0] != "ui://quick-choice/card.html" {
		t.Fatalf("CallMcpAppTool status=%d seenCallURIs=%v body=%s", callRec.Code, seenCallURIs, callRec.Body.String())
	}

	// 7. Mismatched step ResourceURI (e.g. after conversation revert) must not return stale step context.
	if _, ok := lookupMcpAppStepContext("cid-iso-B", "quick-choice_cards", "ui://other-app/card.html", 0, true); ok {
		t.Fatalf("mismatched ResourceURI on step:<cid>:<idx> must not return stale context")
	}
}
