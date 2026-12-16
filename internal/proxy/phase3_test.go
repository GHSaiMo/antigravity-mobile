package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/testutil"
)

func setupMockUpstreamProxy(t *testing.T, handler http.HandlerFunc) *Proxy {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)

	u, _ := url.Parse(srv.URL)
	_, portStr, _ := net.SplitHostPort(u.Host)
	port, _ := strconv.Atoi(portStr)

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{Transport: tr}
	p := &Proxy{
		shortClient:  client,
		mediumClient: client,
		longClient:   client,
		streamClient: client,
	}
	p.SetTestUpstream(port, "test-token")
	return p
}

func TestParseTrajectoryDetails_ThinkingAndSuggestedResponses(t *testing.T) {
	testutil.TempHome(t)
	resetTrajectoryGlobals()

	rawJSON := `{
		"status": "CASCADE_RUN_STATUS_IDLE",
		"trajectory": {
			"cascadeId": "phase3-traj",
			"steps": [
				{
					"type": "CORTEX_STEP_TYPE_USER_INPUT",
					"userInput": {"userResponse": "analyze repo"}
				},
				{
					"type": "CORTEX_STEP_TYPE_TASK_BOUNDARY",
					"status": "CORTEX_STEP_STATUS_DONE",
					"metadata": {"startedAt": "2026-11-15T10:00:00Z", "completedAt": "2026-11-15T10:00:01Z", "toolAction": "Analyzing"},
					"taskBoundary": {"taskName": "Scan", "taskStatus": "Scanning files", "taskSummary": "Read codebase", "mode": "EXECUTION"}
				},
				{
					"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
					"status": "CORTEX_STEP_STATUS_DONE",
					"plannerResponse": {"thinking": "Need to inspect gateway routes first.", "thinkingDuration": "1.4s", "response": ""}
				},
				{
					"type": "CORTEX_STEP_TYPE_RUN_COMMAND",
					"status": "CORTEX_STEP_STATUS_DONE",
					"metadata": {"startedAt": "2026-11-15T10:00:01Z", "completedAt": "2026-11-15T10:00:03.5Z", "toolSummary": "List files"},
					"runCommand": {"commandLine": "ls -la"}
				},
				{
					"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
					"status": "CORTEX_STEP_STATUS_DONE",
					"plannerResponse": {"thinking": "Everything looks ready.", "thinkingDuration": "2.1s", "response": "Here is the analysis."}
				},
				{
					"type": "CORTEX_STEP_TYPE_SUGGESTED_RESPONSES",
					"status": "CORTEX_STEP_STATUS_DONE",
					"suggestedResponses": {"suggestions": ["Run full tests", "Explain architecture"]}
				}
			]
		}
	}`
	var raw upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
		t.Fatal(err)
	}
	p := &Proxy{}
	d := p.ParseTrajectoryDetails(&raw)

	if len(d.SuggestedResponses) != 2 || d.SuggestedResponses[0] != "Run full tests" {
		t.Fatalf("unexpected suggestedResponses: %#v", d.SuggestedResponses)
	}
	if d.TaskProgress == nil || d.TaskProgress.TaskName != "Scan" || d.TaskProgress.Mode != "EXECUTION" {
		t.Fatalf("unexpected taskProgress: %#v", d.TaskProgress)
	}

	var foundTools *CascadeMessageItem
	for i := range d.AllMessages {
		if d.AllMessages[i].Type == "tools" {
			foundTools = &d.AllMessages[i]
			break
		}
	}
	if foundTools == nil {
		t.Fatalf("expected folded tools capsule, got %#v", d.AllMessages)
	}
	if foundTools.ToolCount != 2 || len(foundTools.ToolDetails) != 2 {
		t.Fatalf("expected 2 tools & toolDetails, got %d / %d", foundTools.ToolCount, len(foundTools.ToolDetails))
	}
	if foundTools.ToolDetails[1].Duration != "2.5s" || foundTools.ToolDetails[1].Summary != "List files" {
		t.Fatalf("unexpected tool detail: %#v", foundTools.ToolDetails[1])
	}
	if !strings.Contains(foundTools.Thinking, "inspect gateway routes") || !strings.Contains(foundTools.Thinking, "looks ready") {
		t.Fatalf("expected merged thinking, got %q", foundTools.Thinking)
	}
	if foundTools.ThinkingDuration != "2.1s" {
		t.Fatalf("expected thinkingDuration 2.1s, got %q", foundTools.ThinkingDuration)
	}
}

func TestParseTrajectoryDetails_ThinkingOnlyNoToolsCapsule(t *testing.T) {
	testutil.TempHome(t)
	resetTrajectoryGlobals()

	rawJSON := `{
		"status": "CASCADE_RUN_STATUS_RUNNING",
		"trajectory": {
			"cascadeId": "phase3-thinking-only",
			"steps": [
				{"type": "CORTEX_STEP_TYPE_USER_INPUT", "userInput": {"userResponse": "hi"}},
				{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_RUNNING", "plannerResponse": {"thinking": "Thinking deeply...", "response": ""}}
			]
		}
	}`
	var raw upstreamTrajectoryResp
	if err := json.Unmarshal([]byte(rawJSON), &raw); err != nil {
		t.Fatal(err)
	}
	d := (&Proxy{}).ParseTrajectoryDetails(&raw)
	if len(d.AllMessages) != 2 || d.AllMessages[1].Type != "tools" || !strings.Contains(d.AllMessages[1].Text, "已深度思考") {
		t.Fatalf("expected thinking-only capsule, got %#v", d.AllMessages)
	}
	if d.AllMessages[1].Thinking != "Thinking deeply..." {
		t.Fatalf("expected streaming thinking text, got %q", d.AllMessages[1].Thinking)
	}
}

func TestHandlePermissions_LocalAndPresets(t *testing.T) {
	testutil.TempHome(t)

	// Seed config.json with unrelated keys that must be preserved.
	cfgPath := resolveLocalGeminiConfigPath()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(`{"theme":"dark","userSettings":{"foo":"bar"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}
	// Switch to sandbox
	req := httptest.NewRequest(http.MethodPost, "/gateway/permissions", strings.NewReader(`{"preset":"sandbox"}`))
	w := httptest.NewRecorder()
	p.HandlePermissions(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var st PermissionState
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st.Preset != "sandbox" || !st.IsUnlocked || !st.EnableTerminalSandbox {
		t.Fatalf("unexpected sandbox state: %+v err=%v", st, err)
	}

	// Verify sibling keys preserved in config.json
	raw, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(raw), `"theme": "dark"`) || !strings.Contains(string(raw), `"foo": "bar"`) {
		t.Fatalf("lost unrelated keys in config.json: %s", raw)
	}

	// GET reads back sandbox
	reqGet := httptest.NewRequest(http.MethodGet, "/gateway/permissions", nil)
	wGet := httptest.NewRecorder()
	p.HandlePermissions(wGet, reqGet)
	var st2 PermissionState
	_ = json.Unmarshal(wGet.Body.Bytes(), &st2)
	if st2.Preset != "sandbox" || st2.Label != "离席沙箱放行" {
		t.Fatalf("GET mismatch: %+v", st2)
	}
}

func TestHandleMemories_CRUDAndPathGuard(t *testing.T) {
	home := testutil.TempHome(t)
	ws := filepath.Join(home, "Projects", "ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideWS := t.TempDir()
	p := &Proxy{}

	// Reject workspacePath outside AllowedWorkspaceRoots()
	outReq := httptest.NewRequest(http.MethodGet, "/gateway/memories?workspacePath="+url.QueryEscape(outsideWS), nil)
	outRec := httptest.NewRecorder()
	p.HandleMemories(outRec, outReq)
	if outRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outside workspacePath, got %d", outRec.Code)
	}

	// Upsert workspace rule
	reqBody, _ := json.Marshal(map[string]string{
		"action":        "upsert",
		"scope":         "workspace",
		"workspacePath": ws,
		"title":         "Style Guide",
		"content":       "# Keep functions short\n",
	})
	req := httptest.NewRequest(http.MethodPost, "/gateway/memories", bytes.NewReader(reqBody))
	w := httptest.NewRecorder()
	p.HandleMemories(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("upsert failed: %d %s", w.Code, w.Body.String())
	}

	// Reject path outside memory roots
	badBody, _ := json.Marshal(map[string]string{
		"action":  "upsert",
		"path":    "/etc/passwd",
		"content": "nope",
	})
	reqBad := httptest.NewRequest(http.MethodPost, "/gateway/memories", bytes.NewReader(badBody))
	wBad := httptest.NewRecorder()
	p.HandleMemories(wBad, reqBad)
	if wBad.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outside path, got %d", wBad.Code)
	}

	// GET lists the rule
	reqGet := httptest.NewRequest(http.MethodGet, "/gateway/memories?workspacePath="+url.QueryEscape(ws), nil)
	wGet := httptest.NewRecorder()
	p.HandleMemories(wGet, reqGet)
	if !strings.Contains(wGet.Body.String(), "Keep functions short") {
		t.Fatalf("expected created rule in GET list: %s", wGet.Body.String())
	}

	// Delete archives a backup before removing original file
	delBody, _ := json.Marshal(map[string]string{
		"action":        "delete",
		"workspacePath": ws,
		"path":          filepath.Join(ws, ".agents", "rules", "style-guide.md"),
	})
	reqDel := httptest.NewRequest(http.MethodPost, "/gateway/memories", bytes.NewReader(delBody))
	wDel := httptest.NewRecorder()
	p.HandleMemories(wDel, reqDel)
	if wDel.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", wDel.Code, wDel.Body.String())
	}
	if _, err := os.Stat(filepath.Join(ws, ".agents", "rules", "style-guide.md")); !os.IsNotExist(err) {
		t.Fatalf("expected original file to be deleted")
	}
	backupMatches, err := filepath.Glob(filepath.Join(home, ".gemini", "backups", "deleted_memories", "*_style-guide.md"))
	if err != nil || len(backupMatches) != 1 {
		t.Fatalf("expected backup copy in deleted_memories, got %v (err=%v)", backupMatches, err)
	}
}

func TestHandleAutomationCreateDelete(t *testing.T) {
	testutil.TempHome(t)
	p := &Proxy{}

	req := httptest.NewRequest(http.MethodPost, "/gateway/automations/create", strings.NewReader(`{
		"name": "Morning Brief",
		"description": "Daily digest",
		"cron": "0 9 * * *",
		"prompt": "Summarize overnight PRs"
	}`))
	w := httptest.NewRecorder()
	p.HandleAutomationCreateDelete(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("create failed: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		OK        bool   `json:"ok"`
		SidecarID string `json:"sidecarId"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if !resp.OK || resp.SidecarID == "" {
		t.Fatalf("unexpected create resp: %+v", resp)
	}

	schedules := readLocalSidecars()
	if sc, ok := schedules[resp.SidecarID]; !ok || sc.CronExpression != "0 9 * * *" || sc.Prompt != "Summarize overnight PRs" {
		t.Fatalf("sidecar not readable via readLocalSidecars: %+v", schedules)
	}

	delBody, _ := json.Marshal(map[string]string{"sidecarId": resp.SidecarID})
	reqDel := httptest.NewRequest(http.MethodPost, "/gateway/automations/delete", bytes.NewReader(delBody))
	wDel := httptest.NewRecorder()
	p.HandleAutomationCreateDelete(wDel, reqDel)
	if wDel.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", wDel.Code, wDel.Body.String())
	}
	if _, ok := readLocalSidecars()[resp.SidecarID]; ok {
		t.Fatalf("expected deleted sidecar to be gone")
	}
}

func TestHandleGitExtra_BranchAndDiscard(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping git subprocess test in short mode")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", repo)
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	runGit("config", "core.autocrlf", "false")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "a.txt")
	runGit("commit", "-m", "init")

	p := &Proxy{}
	// Create & checkout branch
	bodyCheckout, _ := json.Marshal(map[string]interface{}{
		"repoPath": repo,
		"branch":   "feat/phase3",
		"create":   true,
	})
	w := httptest.NewRecorder()
	p.HandleGitExtra(w, httptest.NewRequest(http.MethodPost, "/gateway/git/checkout", bytes.NewReader(bodyCheckout)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"current":"feat/phase3"`) {
		t.Fatalf("checkout failed: %d %s", w.Code, w.Body.String())
	}

	// Modify tracked file & create untracked file, then discard both
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("dirty\n"), 0o644)
	_ = os.WriteFile(filepath.Join(repo, "untracked.tmp"), []byte("tmp\n"), 0o644)
	bodyDiscard, _ := json.Marshal(map[string]interface{}{
		"repoPath": repo,
		"paths":    []string{"a.txt", "untracked.tmp"},
	})
	wDisc := httptest.NewRecorder()
	p.HandleGitExtra(wDisc, httptest.NewRequest(http.MethodPost, "/gateway/git/discard", bytes.NewReader(bodyDiscard)))
	if wDisc.Code != http.StatusOK {
		t.Fatalf("discard failed: %d %s", wDisc.Code, wDisc.Body.String())
	}
	got, _ := os.ReadFile(filepath.Join(repo, "a.txt"))
	if string(got) != "hello\n" {
		t.Fatalf("expected restored a.txt, got %q", got)
	}
	if _, err := os.Stat(filepath.Join(repo, "untracked.tmp")); !os.IsNotExist(err) {
		t.Fatalf("expected untracked.tmp removed")
	}
}

func TestHandleContextMentionsAndNormalization(t *testing.T) {
	ws := t.TempDir()
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", ws)
	_ = os.MkdirAll(filepath.Join(ws, "pkg"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "server.go"), []byte("package pkg\n"), 0o644)

	p := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetMatchingContextScopeItems"):
			_, _ = w.Write([]byte(`{"items":[]}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
		case strings.HasSuffix(r.URL.Path, "/ForkConversation"):
			_, _ = w.Write([]byte(`{"cascadeId":"forked-123"}`))
		case strings.HasSuffix(r.URL.Path, "/ToggleMcpServer"):
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/SendAgentMessage"):
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/SendTerminalInput"):
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// Mentions scan workspace
	reqBody, _ := json.Marshal(map[string]string{
		"query":        "server",
		"workspaceUri": filePathToURI(ws),
	})
	w := httptest.NewRecorder()
	p.HandleContextMentions(w, httptest.NewRequest(http.MethodPost, "/gateway/context/mentions", bytes.NewReader(reqBody)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "server.go") {
		t.Fatalf("expected server.go in mentions, got %d %s", w.Code, w.Body.String())
	}

	// Normalization into upstream items[]
	rawMap := map[string]interface{}{
		"items": []interface{}{map[string]interface{}{"text": "check this"}},
		"contextItems": []interface{}{
			map[string]interface{}{"type": "file", "path": filepath.Join(ws, "pkg", "server.go")},
			map[string]interface{}{"type": "conversation", "cascadeId": "c-prev", "label": "Prev Chat"},
		},
	}
	appendNormalizedContextItems(rawMap)
	items := rawMap["items"].([]interface{})
	if len(items) != 3 {
		t.Fatalf("expected 3 items after normalization, got %d", len(items))
	}
	if _, exists := rawMap["contextItems"]; exists {
		t.Fatalf("contextItems should be deleted after normalization")
	}

	// ForkConversation
	wFork := httptest.NewRecorder()
	p.HandleCascadeFork(wFork, httptest.NewRequest(http.MethodPost, "/gateway/cascade/fork", strings.NewReader(`{"cascadeId":"c-1","stepIndex":3,"createWorktree":true}`)))
	if wFork.Code != http.StatusOK || !strings.Contains(wFork.Body.String(), `"forked-123"`) {
		t.Fatalf("fork failed: %d %s", wFork.Code, wFork.Body.String())
	}

	// ToggleMcpServer, SendAgentMessage, SendTerminalInput
	wMcp := httptest.NewRecorder()
	p.HandleMcpManage(wMcp, httptest.NewRequest(http.MethodPost, "/gateway/mcp/toggle", strings.NewReader(`{"serverName":"github","enabled":false}`)))
	if wMcp.Code != http.StatusOK {
		t.Fatalf("mcp toggle failed: %d %s", wMcp.Code, wMcp.Body.String())
	}
	wMsg := httptest.NewRecorder()
	p.HandleSubagentMessage(wMsg, httptest.NewRequest(http.MethodPost, "/gateway/subagent/message", strings.NewReader(`{"recipient":"sub-1","content":"focus on tests"}`)))
	if wMsg.Code != http.StatusOK {
		t.Fatalf("subagent msg failed: %d %s", wMsg.Code, wMsg.Body.String())
	}
	wTerm := httptest.NewRecorder()
	p.HandleTerminals(wTerm, httptest.NewRequest(http.MethodPost, "/gateway/terminal/input", strings.NewReader(`{"terminalId":"t-1","input":"y\n"}`)))
	if wTerm.Code != http.StatusOK {
		t.Fatalf("terminal input failed: %d %s", wTerm.Code, wTerm.Body.String())
	}
}

func TestHandleCreateProject_UpstreamAndOfflineAndValidation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", home)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(home, ".gemini", "antigravity"))
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, "mgy-data"))

	gitDir := filepath.Join(home, "Projects", "my-git-app")
	normalDir := filepath.Join(home, "Projects", "notes")
	filePath := filepath.Join(home, "Projects", "readme.txt")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(normalDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	var createPayloads []map[string]interface{}
	p := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ResolveFolder"):
			var body struct {
				FolderURI string `json:"folderUri"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if strings.Contains(body.FolderURI, "my-git-app") {
				_, _ = w.Write([]byte(`{"resourceType":"FOLDER_TYPE_GIT_FOLDER"}`))
			} else {
				_, _ = w.Write([]byte(`{"resourceType":"FOLDER_TYPE_NORMAL_FOLDER"}`))
			}
		case strings.HasSuffix(r.URL.Path, "/GetRepoInfos"):
			_, _ = w.Write([]byte(`{"repos":[{"branches":[{"name":"main","isCurrentBranch":true}]}]}`))
		case strings.HasSuffix(r.URL.Path, "/CreateProject"):
			var payload map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			createPayloads = append(createPayloads, payload)
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. Validation errors
	for _, bad := range []string{`{"path":""}`, `{"path":"relative/dir"}`, `{"path":"` + filePath + `"}`, `{"path":"` + filepath.Join(home, "missing") + `"}`} {
		wBad := httptest.NewRecorder()
		p.ServeHTTP(wBad, httptest.NewRequest(http.MethodPost, "/gateway/projects/create", strings.NewReader(bad)))
		if wBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d: %s", bad, wBad.Code, wBad.Body.String())
		}
	}

	// 2. Git folder via ~/Projects/my-git-app
	wGit := httptest.NewRecorder()
	p.ServeHTTP(wGit, httptest.NewRequest(http.MethodPost, "/gateway/projects/create", strings.NewReader(`{"path":"~/Projects/my-git-app"}`)))
	if wGit.Code != http.StatusOK {
		t.Fatalf("expected 200 for git dir, got %d: %s", wGit.Code, wGit.Body.String())
	}
	var respGit struct {
		OK            bool        `json:"ok"`
		AlreadyExists bool        `json:"alreadyExists"`
		Project       ProjectItem `json:"project"`
	}
	if err := json.Unmarshal(wGit.Body.Bytes(), &respGit); err != nil {
		t.Fatal(err)
	}
	if !respGit.OK || respGit.AlreadyExists || respGit.Project.Name != "my-git-app" || !sameLocalPath(evalSymlinksExistingPrefix(respGit.Project.Path), evalSymlinksExistingPrefix(gitDir)) {
		t.Fatalf("unexpected git create resp: %+v", respGit)
	}
	if len(createPayloads) != 1 {
		t.Fatalf("expected 1 CreateProject RPC, got %d", len(createPayloads))
	}
	projObj := createPayloads[0]["project"].(map[string]interface{})
	resources := projObj["projectResources"].(map[string]interface{})["resources"].([]interface{})
	gitRes := resources[0].(map[string]interface{})["gitFolder"].(map[string]interface{})
	if gitRes["defaultBranch"] != "main" {
		t.Fatalf("expected defaultBranch main, got %#v", gitRes)
	}

	// 3. Normal folder via offline fallback (port == 0)
	pOffline := &Proxy{}
	bodyNorm, _ := json.Marshal(map[string]string{"path": normalDir})
	wNorm := httptest.NewRecorder()
	pOffline.ServeHTTP(wNorm, httptest.NewRequest(http.MethodPost, "/gateway/projects/create", bytes.NewReader(bodyNorm)))
	if wNorm.Code != http.StatusOK {
		t.Fatalf("expected 200 for offline normal dir, got %d: %s", wNorm.Code, wNorm.Body.String())
	}
	projects, err := pOffline.GetProjects()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range projects {
		if sameLocalPath(evalSymlinksExistingPrefix(item.Path), evalSymlinksExistingPrefix(normalDir)) && item.Name == "notes" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected offline created project %s in GetProjects(), got %+v", normalDir, projects)
	}

	// 4. Duplicate path returns alreadyExists: true without extra CreateProject
	wDup := httptest.NewRecorder()
	pOffline.ServeHTTP(wDup, httptest.NewRequest(http.MethodPost, "/gateway/projects/create", bytes.NewReader(bodyNorm)))
	if wDup.Code != http.StatusOK || !strings.Contains(wDup.Body.String(), `"alreadyExists":true`) {
		t.Fatalf("expected alreadyExists:true on duplicate, got %d: %s", wDup.Code, wDup.Body.String())
	}
}

func TestHandleAudioDictate_Normalization(t *testing.T) {
	p := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/StreamAudioTranscription":
			w.Header().Set("Content-Type", "application/connect+json")
			// Frame 1: ready
			f1, _ := buildConnectFrame(map[string]interface{}{
				"ready": map[string]interface{}{"sessionId": "test-sid-999"},
			})
			_, _ = w.Write(f1)
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			time.Sleep(20 * time.Millisecond)

			// Frame 2: transcription proto JSON (upstream format)
			f2, _ := buildConnectFrame(map[string]interface{}{
				"transcription": map[string]interface{}{
					"text":    "测试语音识别",
					"isFinal": true,
				},
			})
			_, _ = w.Write(f2)
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			time.Sleep(20 * time.Millisecond)

			// Frame 3: Connect trailer (flag 2)
			trailer := []byte{2, 0, 0, 0, 2, '{', '}'}
			_, _ = w.Write(trailer)
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}

		case "/exa.language_server_pb.LanguageServerService/SendAudioChunk":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{}"))

		case "/exa.language_server_pb.LanguageServerService/EndAudioSession":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{}"))

		default:
			http.NotFound(w, r)
		}
	})

	gwServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/audio/dictate" {
			p.HandleAudioDictate(w, r)
			return
		}
		http.NotFound(w, r)
	}))
	defer gwServer.Close()

	wsURL := "ws" + strings.TrimPrefix(gwServer.URL, "http") + "/gateway/audio/dictate?cascadeId=test-cid"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("failed to dial audio dictate ws: %v", err)
	}
	defer conn.Close()

	// Wait for messages
	var receivedNormalized bool
	deadline := time.Now().Add(3 * time.Second)
	_ = conn.SetReadDeadline(deadline)

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var parsed map[string]interface{}
		if err := json.Unmarshal(msg, &parsed); err != nil {
			continue
		}
		// Check that the gateway normalized the message to include top-level text & transcript
		if parsed["text"] == "测试语音识别" && parsed["transcript"] == "测试语音识别" {
			receivedNormalized = true
			if isFinal, ok := parsed["isFinal"].(bool); !ok || !isFinal {
				t.Errorf("expected isFinal=true, got %v", parsed["isFinal"])
			}
			// And also preserves the original transcription block
			if tr, ok := parsed["transcription"].(map[string]interface{}); !ok || tr["text"] != "测试语音识别" {
				t.Errorf("expected original transcription block preserved, got %v", tr)
			}
			break
		}
	}

	if !receivedNormalized {
		t.Fatalf("did not receive normalized transcription message with text and transcript")
	}

	// Send an audio chunk and end message
	_ = conn.WriteMessage(websocket.BinaryMessage, make([]byte, 3200))
	_ = conn.WriteJSON(map[string]interface{}{"type": "end"})
}

func TestHandleNarration_VoiceSelection(t *testing.T) {
	p := &Proxy{}

	// Test 1: Empty text returns 400
	req := httptest.NewRequest(http.MethodPost, "/gateway/narration", bytes.NewBufferString(`{"text":""}`))
	w := httptest.NewRecorder()
	p.HandleNarration(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty text, got %d", w.Code)
	}

	// Test 2: If say exists (e.g. macOS), test narration fallback with voice
	if testing.Short() {
		t.Skip("skipping macOS say subprocess narration test in short mode")
	}
	if _, err := exec.LookPath("say"); err != nil {
		t.Skip("say command not available on this platform")
	}

	t.Setenv("MGY_NARRATION_VOICE", "Yue")
	t.Setenv("MGY_NARRATION_RATE", "2.0")
	req = httptest.NewRequest(http.MethodPost, "/gateway/narration", bytes.NewBufferString(`{"text":"测试语音播报"}`))
	w = httptest.NewRecorder()
	p.HandleNarration(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if src := w.Header().Get("X-Narration-Source"); src != "macos-say" {
		t.Errorf("expected X-Narration-Source=macos-say, got %s", src)
	}
	if voice := w.Header().Get("X-Narration-Voice"); voice != "Yue" {
		t.Errorf("expected X-Narration-Voice=Yue, got %s", voice)
	}
	if rate := w.Header().Get("X-Narration-Rate"); rate != "2.00" {
		t.Errorf("expected X-Narration-Rate=2.00, got %s", rate)
	}
	if w.Body.Len() == 0 {
		t.Fatalf("expected non-empty audio body")
	}

	// Test 3: Explicit rate in request body overrides env
	req = httptest.NewRequest(http.MethodPost, "/gateway/narration", bytes.NewBufferString(`{"text":"测试语音播报","rate":1.5}`))
	w = httptest.NewRecorder()
	p.HandleNarration(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if rate := w.Header().Get("X-Narration-Rate"); rate != "1.50" {
		t.Errorf("expected X-Narration-Rate=1.50, got %s", rate)
	}
}

func TestHandleSidecarUI_NamespacedSidecarID(t *testing.T) {
	var seenPath, seenRawQuery, seenCookie string
	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenRawQuery = r.URL.RawQuery
		seenCookie = r.Header.Get("Cookie")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok:" + r.URL.Path))
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"sidecars": []map[string]interface{}{
					{
						"sidecarId": "demo-plugin/panel_board",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})

	// 1. Bare sidecar URL without trailing slash redirects to trailing slash and strips ?ticket=
	reqBare := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/demo-plugin/panel_board?ticket=one-time&view=aux", nil)
	recBare := httptest.NewRecorder()
	p.HandleSidecarUI(recBare, reqBare)
	if recBare.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect for bare sidecar root, got %d", recBare.Code)
	}
	if loc := recBare.Header().Get("Location"); loc != "/gateway/sidecar-ui/demo-plugin/panel_board/?view=aux" {
		t.Fatalf("unexpected redirect location: %q", loc)
	}

	// 2. Sub-resource request under namespaced sidecarId proxies cleanly and strips gateway cookies & ticket
	reqAsset := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/demo-plugin/panel_board/app.js?ticket=secret&v=1", nil)
	reqAsset.AddCookie(&http.Cookie{Name: "agy_sidecar_st", Value: "scoped-sess"})
	reqAsset.AddCookie(&http.Cookie{Name: "csrfToken", Value: "upstream-csrf"})
	reqAsset.AddCookie(&http.Cookie{Name: "mgy_device", Value: "gw-tok"})
	reqAsset.AddCookie(&http.Cookie{Name: "plugin_pref", Value: "dark"})
	recAsset := httptest.NewRecorder()
	p.HandleSidecarUI(recAsset, reqAsset)
	if recAsset.Code != http.StatusOK || recAsset.Body.String() != "ok:/app.js" {
		t.Fatalf("expected 200 ok:/app.js, got %d %q", recAsset.Code, recAsset.Body.String())
	}
	if seenPath != "/app.js" || seenRawQuery != "v=1" {
		t.Fatalf("unexpected upstream path/query: path=%q query=%q", seenPath, seenRawQuery)
	}
	if strings.Contains(seenCookie, "agy_sidecar_st") || strings.Contains(seenCookie, "csrfToken") || strings.Contains(seenCookie, "mgy_device") || !strings.Contains(seenCookie, "plugin_pref=dark") {
		t.Fatalf("expected gateway/csrf cookies stripped and plugin cookie preserved, got %q", seenCookie)
	}
}

func TestHandleSidecarUI_UpstreamTokenHTMLRewriteOriginAndPortRedirect(t *testing.T) {
	invalidateSidecarUICache()
	t.Cleanup(invalidateSidecarUICache)

	var seenQuery url.Values
	var seenOrigin, seenReferer, seenSidecarToken string
	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenQuery = r.URL.Query()
		seenOrigin = r.Header.Get("Origin")
		seenReferer = r.Header.Get("Referer")
		seenSidecarToken = r.Header.Get("X-Sidecar-Token")

		// Enforce Antigravity sidecar-proxy auth token just like live localhost proxy ports.
		if seenQuery.Get("token") != "upstream-sidecar-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; connect-src 'none'; sandbox allow-scripts; frame-ancestors 'none'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		html := `<!doctype html><html><head><script src="/preload.js"></script><link rel="stylesheet" href="/styles.css"><a href="//cdn.example/x">x</a></head><body>ok</body></html>`
		if r.URL.Query().Get("gz") == "1" {
			var buf bytes.Buffer
			gw := gzip.NewWriter(&buf)
			_, _ = gw.Write([]byte(html))
			_ = gw.Close()
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(buf.Bytes())
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(html))
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port
	baseURLWithToken := "http://127.0.0.1:" + strconv.Itoa(sidecarPort) + "?token=upstream-sidecar-secret"

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"sidecars": []map[string]interface{}{
					{
						"sidecarId": "agy-market/market_pane",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort - 1,
						"baseUrl":   baseURLWithToken,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})

	// 1. _port/<port> canonical redirect resolves registered sidecar ports and strips client token params.
	reqPort := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/_port/"+strconv.Itoa(sidecarPort)+"/settings?token=leak&ticket=t1&tab=1", nil)
	recPort := httptest.NewRecorder()
	p.HandleSidecarUI(recPort, reqPort)
	if recPort.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect for registered sidecar port, got %d (%q)", recPort.Code, recPort.Body.String())
	}
	if loc := recPort.Header().Get("Location"); loc != "/gateway/sidecar-ui/agy-market/market_pane/settings?tab=1" {
		t.Fatalf("unexpected _port redirect location: %q", loc)
	}

	// 2. Unregistered loopback port is strictly rejected (no SSRF to arbitrary local services).
	reqBadPort := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/_port/65432/", nil)
	recBadPort := httptest.NewRecorder()
	p.HandleSidecarUI(recBadPort, reqBadPort)
	if recBadPort.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 for unregistered port, got %d", recBadPort.Code)
	}
	reqInvalidPort := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/_port/notaport/", nil)
	recInvalidPort := httptest.NewRecorder()
	p.HandleSidecarUI(recInvalidPort, reqInvalidPort)
	if recInvalidPort.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid port, got %d", recInvalidPort.Code)
	}

	// 3. Proxied HTML request preserves upstream baseUrl ?token=, strips client spoofed token/ticket,
	//    rewrites Origin/Referer to loopback sidecar origin, strips upstream framing headers, and
	//    rewrites root-absolute HTML asset URLs + injects runtime subpath shim (both plain & gzip).
	for _, gz := range []string{"0", "1"} {
		req := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/agy-market/market_pane/?ticket=gw-secret&token=spoofed&view=all&gz="+gz, nil)
		req.Header.Set("Origin", "https://r-demo.multigravity.app")
		req.Header.Set("Referer", "https://r-demo.multigravity.app/gateway/sidecar-ui/agy-market/market_pane/")
		rec := httptest.NewRecorder()
		p.HandleSidecarUI(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("gz=%s: expected 200 OK, got %d body=%q", gz, rec.Code, rec.Body.String())
		}
		if seenQuery.Get("token") != "upstream-sidecar-secret" {
			t.Fatalf("gz=%s: upstream token=%q, want upstream-sidecar-secret", gz, seenQuery.Get("token"))
		}
		if seenSidecarToken != "upstream-sidecar-secret" {
			t.Fatalf("gz=%s: X-Sidecar-Token=%q, want upstream-sidecar-secret", gz, seenSidecarToken)
		}
		if seenQuery.Get("ticket") != "" || seenQuery.Get("view") != "all" {
			t.Fatalf("gz=%s: unexpected forwarded query: %v", gz, seenQuery)
		}
		wantOrigin := "http://127.0.0.1:" + strconv.Itoa(sidecarPort)
		if seenOrigin != wantOrigin || seenReferer != wantOrigin+"/" {
			t.Fatalf("gz=%s: unexpected Origin/Referer: origin=%q referer=%q", gz, seenOrigin, seenReferer)
		}
		if v := rec.Header().Get("X-Frame-Options"); v != "" {
			t.Fatalf("gz=%s: upstream X-Frame-Options must be stripped, got %q", gz, v)
		}
		gotCSP := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(gotCSP, "frame-ancestors 'self'") || strings.Contains(gotCSP, "frame-ancestors 'none'") {
			t.Fatalf("gz=%s: upstream CSP frame-ancestors must be rewritten to 'self', got %q", gz, gotCSP)
		}
		if !strings.Contains(gotCSP, "connect-src 'none'") || !strings.Contains(gotCSP, "sandbox allow-scripts") {
			t.Fatalf("gz=%s: non-framing upstream CSP directives must be preserved, got %q", gz, gotCSP)
		}
		if !strings.Contains(gotCSP, "script-src 'self' 'sha256-") {
			t.Fatalf("gz=%s: strict script-src must remain strict with exact shim hash, got %q", gz, gotCSP)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `src="/gateway/sidecar-ui/agy-market/market_pane/preload.js"`) {
			t.Fatalf("gz=%s: expected root-absolute script src rewritten, got %q", gz, body)
		}
		if !strings.Contains(body, `href="/gateway/sidecar-ui/agy-market/market_pane/styles.css"`) {
			t.Fatalf("gz=%s: expected root-absolute stylesheet href rewritten, got %q", gz, body)
		}
		if !strings.Contains(body, `href="//cdn.example/x"`) {
			t.Fatalf("gz=%s: protocol-relative href should stay untouched, got %q", gz, body)
		}
		if !strings.Contains(body, `data-mgy-sidecar-base`) {
			t.Fatalf("gz=%s: expected sidecar runtime subpath shim injected", gz)
		}
	}

	// 4. Escaped path characters (? and #) in _port redirect remain percent-encoded in Location.
	reqEsc := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/_port/"+strconv.Itoa(sidecarPort)+"/item%3F1%23frag?tab=2", nil)
	recEsc := httptest.NewRecorder()
	p.HandleSidecarUI(recEsc, reqEsc)
	if recEsc.Code != http.StatusTemporaryRedirect {
		t.Fatalf("escaped _port status=%d, want 307", recEsc.Code)
	}
	if loc := recEsc.Header().Get("Location"); loc != "/gateway/sidecar-ui/agy-market/market_pane/item%3F1%23frag?tab=2" {
		t.Fatalf("escaped _port Location=%q, want percent-encoded path preserved", loc)
	}
}

func TestHandleSidecarUI_LargeHTMLAndUnsupportedEncodingPassthrough(t *testing.T) {
	invalidateSidecarUICache()
	t.Cleanup(invalidateSidecarUICache)

	// 4.5 MiB HTML exceeding the 4 MiB rewrite cap must stream completely without truncation.
	largePrefix := "<!doctype html><html><head></head><body>"
	largeSuffix := "TAIL_MARKER_END</body></html>"
	largeHTML := largePrefix + strings.Repeat("A", (4<<20)+64*1024) + largeSuffix
	brPayload := []byte{0x1b, 0x0f, 0x00, 0x00, 0x24, 0x62, 0x72, 0x2d, 0x72, 0x61, 0x77}

	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/large":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(largeHTML))
		case "/brotli":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Encoding", "br")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(brPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"sidecars": []map[string]interface{}{
					{
						"sidecarId": "edge-plugin/ui",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	})

	// 1. Oversized HTML passes through completely without truncation or shim injection.
	recLarge := httptest.NewRecorder()
	p.HandleSidecarUI(recLarge, httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/edge-plugin/ui/large", nil))
	if recLarge.Code != http.StatusOK {
		t.Fatalf("large html status=%d, want 200", recLarge.Code)
	}
	if recLarge.Body.Len() != len(largeHTML) || !strings.HasSuffix(recLarge.Body.String(), largeSuffix) {
		t.Fatalf("large html truncated: got %d bytes, want %d bytes", recLarge.Body.Len(), len(largeHTML))
	}
	if strings.Contains(recLarge.Body.String(), "data-mgy-sidecar-base") {
		t.Fatalf("large html should not be rewritten")
	}

	// 2. Unsupported Content-Encoding (br) passes through byte-for-byte untouched.
	recBr := httptest.NewRecorder()
	p.HandleSidecarUI(recBr, httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/edge-plugin/ui/brotli", nil))
	if recBr.Code != http.StatusOK {
		t.Fatalf("brotli status=%d, want 200", recBr.Code)
	}
	if recBr.Header().Get("Content-Encoding") != "br" || !bytes.Equal(recBr.Body.Bytes(), brPayload) {
		t.Fatalf("brotli payload corrupted: enc=%q bytes=%x", recBr.Header().Get("Content-Encoding"), recBr.Body.Bytes())
	}
}

func TestHandleSidecarUI_HardeningFollowUp(t *testing.T) {
	invalidateSidecarUICache()
	t.Cleanup(invalidateSidecarUICache)

	var seenSidecarToken string
	sidecarSrvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenSidecarToken = r.Header.Get("X-Sidecar-Token")
		switch r.URL.Path {
		case "/no-content":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNoContent)
			return
		case "/csp-edge":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'nonce-abc'; script-src-elem 'none', default-src 'self'; frame-ancestors 'none'")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodHead {
				return
			}
			_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"><script src="/app.js"></script><script>var s = "src='/keep";</script></head><body>ok</body></html>`))
			return
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodHead {
				return
			}
			_, _ = w.Write([]byte(`<html><head></head><body>a</body></html>`))
		}
	}))
	defer sidecarSrvA.Close()
	portA := sidecarSrvA.Listener.Addr().(*net.TCPAddr).Port

	sidecarSrvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("sidecar-b-ok"))
	}))
	defer sidecarSrvB.Close()
	portB := sidecarSrvB.Listener.Addr().(*net.TCPAddr).Port

	sidecarBStarted := false
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			list := []map[string]interface{}{
				{
					"sidecarId": "plugin-a/panel",
					"status":    "SIDECAR_STATUS_RUNNING",
					"baseUrl":   "http://127.0.0.1:" + strconv.Itoa(portA) + "?token=authoritative-secret",
				},
			}
			if sidecarBStarted {
				list = append(list, map[string]interface{}{
					"sidecarId": "plugin-b/panel",
					"status":    "SIDECAR_STATUS_RUNNING",
					"webPort":   portB,
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"sidecars": list})
			return
		}
		http.NotFound(w, r)
	})

	// 1. Authoritative upstream token overwrites spoofed client X-Sidecar-Token, preserves early
	//    <meta charset="utf-8"> before injected shim, ignores mismatched quotes inside inline JS,
	//    and adapts multi-policy + nonce-shadowed + script-src-elem CSP headers properly.
	req := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/plugin-a/panel/csp-edge", nil)
	req.Header.Set("X-Sidecar-Token", "spoofed-client-token")
	rec := httptest.NewRecorder()
	p.HandleSidecarUI(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("csp-edge status=%d, want 200", rec.Code)
	}
	if seenSidecarToken != "authoritative-secret" {
		t.Fatalf("expected authoritative X-Sidecar-Token to overwrite spoofed header, got %q", seenSidecarToken)
	}
	body := rec.Body.String()
	metaIdx := strings.Index(body, `<meta charset="utf-8">`)
	shimIdx := strings.Index(body, `<script data-mgy-sidecar-base>`)
	appIdx := strings.Index(body, `src="/gateway/sidecar-ui/plugin-a/panel/app.js"`)
	if metaIdx < 0 || shimIdx < 0 || appIdx < 0 || !(metaIdx < shimIdx && shimIdx < appIdx) {
		t.Fatalf("expected <meta charset> < shim < rewritten script order, got meta=%d shim=%d app=%d body=%q", metaIdx, shimIdx, appIdx, body)
	}
	if !strings.Contains(body, `var s = "src='/keep";`) {
		t.Fatalf("mismatched quote inside inline script must not be mangled, got %q", body)
	}
	gotCSP := rec.Header().Get("Content-Security-Policy")
	if strings.Contains(gotCSP, "frame-ancestors 'none'") || !strings.Contains(gotCSP, "frame-ancestors 'self'") {
		t.Fatalf("comma-separated second CSP policy must rewrite frame-ancestors to 'self', got %q", gotCSP)
	}
	if !strings.Contains(gotCSP, "script-src 'self' 'unsafe-inline' 'nonce-abc' 'sha256-") {
		t.Fatalf("nonce-shadowed script-src must still append shim hash, got %q", gotCSP)
	}
	if strings.Contains(gotCSP, "script-src-elem 'none'") || !strings.Contains(gotCSP, "script-src-elem 'sha256-") {
		t.Fatalf("script-src-elem 'none' must drop 'none' and allow shim hash, got %q", gotCSP)
	}

	// 2. HEAD and 204 No Content must skip HTML shim injection so no illegal body is synthesized.
	recHead := httptest.NewRecorder()
	p.HandleSidecarUI(recHead, httptest.NewRequest(http.MethodHead, "/gateway/sidecar-ui/plugin-a/panel/csp-edge", nil))
	if recHead.Code != http.StatusOK || recHead.Body.Len() != 0 {
		t.Fatalf("HEAD response must not inject shim body: status=%d len=%d", recHead.Code, recHead.Body.Len())
	}
	rec204 := httptest.NewRecorder()
	p.HandleSidecarUI(rec204, httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/plugin-a/panel/no-content", nil))
	if rec204.Code != http.StatusNoContent || rec204.Body.Len() != 0 {
		t.Fatalf("204 response must not inject shim body: status=%d len=%d", rec204.Code, rec204.Body.Len())
	}

	// 3. Cache-miss one-shot refresh: newly started sidecar resolves immediately even while 3s cache is warm.
	sidecarBStarted = true
	recPortB := httptest.NewRecorder()
	p.HandleSidecarUI(recPortB, httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/_port/"+strconv.Itoa(portB)+"/home", nil))
	if recPortB.Code != http.StatusTemporaryRedirect {
		t.Fatalf("expected immediate 307 redirect for newly started sidecar on cache miss, got %d", recPortB.Code)
	}
	if loc := recPortB.Header().Get("Location"); loc != "/gateway/sidecar-ui/plugin-b/panel/home" {
		t.Fatalf("unexpected Location for newly started sidecar: %q", loc)
	}
	recDirectB := httptest.NewRecorder()
	p.HandleSidecarUI(recDirectB, httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/plugin-b/panel/", nil))
	if recDirectB.Code != http.StatusOK || recDirectB.Body.String() != "sidecar-b-ok" {
		t.Fatalf("direct proxy to newly started sidecar failed: status=%d body=%q", recDirectB.Code, recDirectB.Body.String())
	}
}

func TestHandleSidecarUI_SidecarSDKContextBridgeAndParamLifecycle(t *testing.T) {
	invalidateSidecarUICache()
	invalidateWorkspaceRootsCache()
	t.Cleanup(func() {
		invalidateSidecarUICache()
		invalidateWorkspaceRootsCache()
	})

	home := testutil.TempHome(t)
	wsDir := filepath.Join(home, "my repo", "demo workspace")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatalf("mkdir temp workspace: %v", err)
	}
	resolvedWsDir := evalSymlinksExistingPrefix(wsDir)
	expectedWsURI := localDirToFileURI(resolvedWsDir)
	if !strings.HasPrefix(expectedWsURI, "file:///") || !strings.Contains(expectedWsURI, "my%20repo/demo%20workspace") {
		t.Fatalf("unexpected localDirToFileURI output: %q", expectedWsURI)
	}
	// Cross-platform localDirToFileURI coverage (POSIX spaces + Windows drive paths).
	if got := localDirToFileURI("/Users/foo/my repo"); got != "file:///Users/foo/my%20repo" {
		t.Fatalf("posix localDirToFileURI=%q", got)
	}
	if got := localDirToFileURI(`C:\Users\foo\my repo`); got != "file:///C:/Users/foo/my%20repo" {
		t.Fatalf("windows localDirToFileURI=%q", got)
	}

	const validCascadeUUID = "550e8400-e29b-41d4-a716-446655440000"
	const emptyWsCascadeUUID = "660e8400-e29b-41d4-a716-446655440001"

	var lastQuery url.Values
	sidecarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.Query()
		if lastQuery.Get("token") != "upstream-sidecar-secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/app.js" {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("console.log('ok');"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; frame-ancestors 'none'")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"><script src="/preload.js"></script></head><body>panel</body></html>`))
	}))
	defer sidecarSrv.Close()
	sidecarPort := sidecarSrv.Listener.Addr().(*net.TCPAddr).Port

	trajCalls := 0
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetSidecars"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"sidecars": []map[string]interface{}{
					{
						"sidecarId": "demo-plugin/panel",
						"status":    "SIDECAR_STATUS_RUNNING",
						"webPort":   sidecarPort,
						"baseUrl":   "http://127.0.0.1:" + strconv.Itoa(sidecarPort) + "?token=upstream-sidecar-secret",
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			trajCalls++
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					validCascadeUUID: map[string]interface{}{
						"workspaces": []map[string]interface{}{
							{"workspaceFolderAbsoluteUri": expectedWsURI},
						},
					},
					emptyWsCascadeUUID: map[string]interface{}{
						"workspaces": []map[string]interface{}{},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	})

	// 1. /_port/<port> 307 redirect strips ticket while preserving mgy_cascade, mgy_theme, and plugin params.
	recPort := httptest.NewRecorder()
	p.HandleSidecarUI(recPort, httptest.NewRequest(
		http.MethodGet,
		"/gateway/sidecar-ui/_port/"+strconv.Itoa(sidecarPort)+"?ticket=t1&mgy_cascade="+validCascadeUUID+"&mgy_theme=dark&tab=2",
		nil,
	))
	if recPort.Code != http.StatusTemporaryRedirect {
		t.Fatalf("_port status=%d, want 307", recPort.Code)
	}
	portLoc, err := url.Parse(recPort.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse _port Location: %v", err)
	}
	if portLoc.Path != "/gateway/sidecar-ui/demo-plugin/panel/" {
		t.Fatalf("_port Location path=%q, want /gateway/sidecar-ui/demo-plugin/panel/", portLoc.Path)
	}
	portQ := portLoc.Query()
	if portQ.Get("ticket") != "" || portQ.Get("mgy_cascade") != validCascadeUUID || portQ.Get("mgy_theme") != "dark" || portQ.Get("tab") != "2" {
		t.Fatalf("_port Location query mismatch: %v", portQ)
	}

	// 2. Bare /gateway/sidecar-ui/demo-plugin/panel (no trailing slash) 307 redirect strips ticket and preserves mgy_*.
	recBare := httptest.NewRecorder()
	p.HandleSidecarUI(recBare, httptest.NewRequest(
		http.MethodGet,
		"/gateway/sidecar-ui/demo-plugin/panel?ticket=t1&mgy_cascade="+validCascadeUUID+"&mgy_theme=dark",
		nil,
	))
	if recBare.Code != http.StatusTemporaryRedirect {
		t.Fatalf("bare path status=%d, want 307", recBare.Code)
	}
	bareLoc, err := url.Parse(recBare.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse bare Location: %v", err)
	}
	if bareLoc.Path != "/gateway/sidecar-ui/demo-plugin/panel/" {
		t.Fatalf("bare Location path=%q, want /gateway/sidecar-ui/demo-plugin/panel/", bareLoc.Path)
	}
	bareQ := bareLoc.Query()
	if bareQ.Get("ticket") != "" || bareQ.Get("mgy_cascade") != validCascadeUUID || bareQ.Get("mgy_theme") != "dark" {
		t.Fatalf("bare Location query mismatch: %v", bareQ)
	}

	// 3. Static JS asset skips workspace lookup and strips mgy_cascade/mgy_theme before reaching upstream.
	trajCallsBeforeJS := trajCalls
	recJS := httptest.NewRecorder()
	p.HandleSidecarUI(recJS, httptest.NewRequest(
		http.MethodGet,
		"/gateway/sidecar-ui/demo-plugin/panel/app.js?ticket=t1&mgy_cascade="+validCascadeUUID+"&mgy_theme=dark&tab=2",
		nil,
	))
	if recJS.Code != http.StatusOK {
		t.Fatalf("js asset status=%d, want 200", recJS.Code)
	}
	if trajCalls != trajCallsBeforeJS {
		t.Fatalf("non-HTML asset should not trigger workspace resolution, trajCalls delta=%d", trajCalls-trajCallsBeforeJS)
	}
	if lastQuery.Has("mgy_cascade") || lastQuery.Has("mgy_theme") || lastQuery.Has("ticket") {
		t.Fatalf("gateway-only params leaked to upstream on static asset: %v", lastQuery)
	}
	if lastQuery.Get("tab") != "2" || lastQuery.Get("token") != "upstream-sidecar-secret" {
		t.Fatalf("expected plugin tab & upstream token preserved, got %v", lastQuery)
	}

	// 4. Proxied HTML strips mgy_* before reaching upstream, resolves workspace server-side,
	//    injects context + theme variables, and updates CSP SHA-256 hash to match exact script bytes.
	recHTML := httptest.NewRecorder()
	p.HandleSidecarUI(recHTML, httptest.NewRequest(
		http.MethodGet,
		"/gateway/sidecar-ui/demo-plugin/panel/?ticket=t1&mgy_cascade="+validCascadeUUID+"&mgy_theme=dark&MGY_THEME=light&tab=2",
		nil,
	))
	if recHTML.Code != http.StatusOK {
		t.Fatalf("html status=%d, want 200 body=%q", recHTML.Code, recHTML.Body.String())
	}
	if lastQuery.Has("mgy_cascade") || lastQuery.Has("mgy_theme") || lastQuery.Has("MGY_THEME") || lastQuery.Has("ticket") {
		t.Fatalf("gateway-only params leaked to upstream HTML request: %v", lastQuery)
	}
	if lastQuery.Get("tab") != "2" || lastQuery.Get("token") != "upstream-sidecar-secret" {
		t.Fatalf("expected tab=2 and upstream token preserved, got %v", lastQuery)
	}

	htmlBody := recHTML.Body.String()
	const openTag = `<script data-mgy-sidecar-base>`
	startIdx := strings.Index(htmlBody, openTag)
	if startIdx < 0 {
		t.Fatalf("expected %s in rewritten HTML", openTag)
	}
	innerStart := startIdx + len(openTag)
	endRel := strings.Index(htmlBody[innerStart:], `</script>`)
	if endRel < 0 {
		t.Fatalf("expected closing </script> for injected shim")
	}
	injectedScript := htmlBody[innerStart : innerStart+endRel]

	if !strings.Contains(injectedScript, expectedWsURI) {
		t.Fatalf("expected server-resolved workspace URI %q in injected shim, got %q", expectedWsURI, injectedScript)
	}
	if !strings.Contains(injectedScript, validCascadeUUID) {
		t.Fatalf("expected cascadeId %q in injected shim", validCascadeUUID)
	}
	if !strings.Contains(injectedScript, `"theme":"dark"`) || !strings.Contains(injectedScript, `"--background":"#09090b"`) || !strings.Contains(injectedScript, `"color-scheme":"dark"`) {
		t.Fatalf("expected dark theme variables in injected shim")
	}
	if strings.Contains(strings.ToLower(injectedScript), "</script><script>") {
		t.Fatalf("unescaped closing script tag found in shim")
	}

	sum := sha256.Sum256([]byte(injectedScript))
	wantCSPHash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	gotCSP := recHTML.Header().Get("Content-Security-Policy")
	if !strings.Contains(gotCSP, wantCSPHash) {
		t.Fatalf("CSP header %q does not contain exact injected shim hash %s", gotCSP, wantCSPHash)
	}

	// 5. Script-closing / HTML-comment / JS line-separator payloads are strictly JSON-escaped.
	evilJS := buildSidecarSDKBridgeJS(&sidecarSDKBridgeContext{
		CascadeID:     "cid-safe",
		HasCascade:    true,
		WorkspaceURIs: []string{"file:///tmp/</script><script>alert(1)</script><!--\u2028\u2029"},
		Theme:         "dark",
		CSSVars:       sidecarThemeCSSVariables("dark"),
	})
	if strings.Contains(strings.ToLower(evilJS), "</script>") || strings.Contains(evilJS, "<!--") {
		t.Fatalf("bridge JS must escape </script> and <!--, got %q", evilJS)
	}
	if !strings.Contains(evilJS, `\u003c/script\u003e\u003cscript\u003ealert(1)\u003c/script\u003e\u003c!--`) {
		t.Fatalf("expected < and > escaped as \\u003c/\\u003e, got %q", evilJS)
	}
	if strings.ContainsRune(evilJS, '\u2028') || strings.ContainsRune(evilJS, '\u2029') ||
		!strings.Contains(evilJS, `\u2028`) || !strings.Contains(evilJS, `\u2029`) {
		t.Fatalf("expected U+2028/U+2029 escaped as literal \\u2028/\\u2029")
	}

	// 6. Valid cascade with no associated workspaces still injects hasCascade:true and empty uris:[].
	recEmptyWs := httptest.NewRecorder()
	p.HandleSidecarUI(recEmptyWs, httptest.NewRequest(
		http.MethodGet,
		"/gateway/sidecar-ui/demo-plugin/panel/?mgy_cascade="+emptyWsCascadeUUID,
		nil,
	))
	if recEmptyWs.Code != http.StatusOK {
		t.Fatalf("empty workspace html status=%d, want 200", recEmptyWs.Code)
	}
	if !strings.Contains(recEmptyWs.Body.String(), `"hasCascade":true,"uris":[]`) {
		t.Fatalf("expected empty non-null uris array for workspace-less cascade, got %q", recEmptyWs.Body.String())
	}

	// 7. Malformed mgy_cascade (traversal or illegal chars) and spoofed ?workspace=/etc are rejected.
	for _, badQuery := range []string{
		"mgy_cascade=../../etc/passwd&workspace=/etc",
		"mgy_cascade=bad.cascade.id&workspace=/etc",
		"workspace=/etc",
	} {
		recBad := httptest.NewRecorder()
		p.HandleSidecarUI(recBad, httptest.NewRequest(
			http.MethodGet,
			"/gateway/sidecar-ui/demo-plugin/panel/?"+badQuery,
			nil,
		))
		if recBad.Code != http.StatusOK {
			t.Fatalf("bad query %q status=%d, want 200", badQuery, recBad.Code)
		}
		badBody := recBad.Body.String()
		if strings.Contains(badBody, "__ANTIGRAVITY_SIDECAR_CONFIG__") ||
			strings.Contains(badBody, "file:///etc") ||
			strings.Contains(badBody, "workspace-change") {
			t.Fatalf("gateway must ignore invalid mgy_cascade / spoofed workspace for %q, got %q", badQuery, badBody)
		}
	}
}

func TestSecurityHardening_MethodAndCascadeIDAndSlugGuards(t *testing.T) {
	home := testutil.TempHome(t)
	p := &Proxy{}

	// 1. POST-only enforcement on state-mutating endpoints (HIGH-07)
	for _, ep := range []string{
		"/gateway/rescan",
		"/gateway/cascade/touch?cascadeId=test-1",
		"/gateway/cascade/invalidate?cascadeId=test-1",
		"/gateway/mcp/app/launch",
		"/gateway/mcp/app/call",
	} {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ep, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405 for GET %s, got %d", ep, rec.Code)
		}
	}

	// 2. cascadeIDRe path traversal rejection (HIGH-05)
	writeAnnotationTitle("../escape-title", "pwn")
	if _, err := os.Stat(filepath.Join(home, ".gemini", "antigravity", "escape-title.pbtxt")); !os.IsNotExist(err) {
		t.Fatalf("expected no escaped pbtxt file outside annotations")
	}
	recSwarm := httptest.NewRecorder()
	p.HandleGetSwarm(recSwarm, httptest.NewRequest(http.MethodGet, "/gateway/swarm?cascadeId=../../etc/passwd", nil))
	if recSwarm.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid swarm cascadeId, got %d", recSwarm.Code)
	}

	// 3. GitHub slug strict validation (HIGH-04)
	if got := normalizeGitHubSlug("https://github.com/octocat/hello-world.git"); got != "octocat/hello-world" {
		t.Fatalf("expected octocat/hello-world, got %q", got)
	}
	for _, badSlug := range []string{
		"https://evil.example.com/octocat/hello-world.git",
		"-oProxyCommand=evil/repo",
		"octocat/-upload-pack",
		"../repo",
	} {
		if got := normalizeGitHubSlug(badSlug); got != "" {
			t.Fatalf("expected bad slug %q to be rejected, got %q", badSlug, got)
		}
	}

	// 4. Narration voice injection guard (HIGH-06)
	recNar := httptest.NewRecorder()
	p.HandleNarration(recNar, httptest.NewRequest(http.MethodPost, "/gateway/narration", strings.NewReader(`{"text":"hello","voice":"-o /tmp/pwn"}`)))
	if recNar.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unsafe narration voice, got %d", recNar.Code)
	}
}

func TestPerformanceHardening_FlightCoalesceAndReactiveDeltaAndZipQuota(t *testing.T) {
	// 1. P0-1: Short-deadline caller timing out must not cancel shared upstream singleflight.
	fg := &trajFlightGroup{calls: make(map[string]*trajFlightCall)}
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer shortCancel()
	longCtx, longCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer longCancel()

	var wg sync.WaitGroup
	var longResp *upstreamTrajectoryResp
	var longErr error
	started := make(chan struct{})

	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err := fg.doCtx(shortCtx, "cid-shared", func(upCtx context.Context) (*upstreamTrajectoryResp, error) {
			close(started)
			select {
			case <-time.After(80 * time.Millisecond):
				var out upstreamTrajectoryResp
				out.Status = "CASCADE_RUN_STATUS_IDLE"
				return &out, nil
			case <-upCtx.Done():
				return nil, upCtx.Err()
			}
		})
		if err == nil {
			t.Errorf("expected short caller to time out")
		}
	}()

	<-started
	wg.Add(1)
	go func() {
		defer wg.Done()
		longResp, longErr = fg.doCtx(longCtx, "cid-shared", func(context.Context) (*upstreamTrajectoryResp, error) {
			t.Errorf("expected second caller to coalesce into in-flight call")
			return nil, nil
		})
	}()
	wg.Wait()
	if longErr != nil || longResp == nil || longResp.Status != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("expected coalesced long waiter to succeed despite short caller timeout, got resp=%+v err=%v", longResp, longErr)
	}

	// 2. P0-2: O(|delta|) reactive summary updates keep s.body lazy until raw JSON is requested.
	p := &Proxy{}
	p.SetTestUpstream(59999, "tok-delta")
	p.applyReactiveSummaryUpdates(59999, "tok-delta", map[string]json.RawMessage{
		"cid-a": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":2}`),
		"cid-b": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":5}`),
	}, true)
	p.applyReactiveSummaryUpdates(59999, "tok-delta", map[string]json.RawMessage{
		"cid-a": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":3}`),
	}, false)

	p.allTrajectories.mu.Lock()
	bodyBeforeRaw := p.allTrajectories.body
	liveA := p.allTrajectories.parsed.liveByID["cid-a"]
	p.allTrajectories.mu.Unlock()
	if bodyBeforeRaw != nil {
		t.Fatalf("expected s.body to stay nil (lazy) until raw snapshot read")
	}
	if liveA.StepCount != 3 || liveA.Status != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("unexpected delta-updated live entry: %+v", liveA)
	}
	rawSnap, err := p.fetchAllTrajectoriesRaw(context.Background(), 59999, "tok-delta")
	if err != nil || !bytes.Contains(rawSnap, []byte(`"stepCount":3`)) {
		t.Fatalf("expected lazy materialization to include updated stepCount=3, err=%v body=%s", err, string(rawSnap))
	}

	// 3. P1-1: CleanupZipEntryCache enforces TTL and maxTotalBytes LRU eviction.
	cacheDir := t.TempDir()
	oldFile := filepath.Join(cacheDir, "old.bin")
	midFile := filepath.Join(cacheDir, "mid.bin")
	newFile := filepath.Join(cacheDir, "new.bin")
	for _, f := range []string{oldFile, midFile, newFile} {
		if err := os.WriteFile(f, bytes.Repeat([]byte("x"), 1024), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	_ = os.Chtimes(oldFile, now.Add(-10*time.Hour), now.Add(-10*time.Hour))
	_ = os.Chtimes(midFile, now.Add(-30*time.Minute), now.Add(-30*time.Minute))
	_ = os.Chtimes(newFile, now.Add(-1*time.Minute), now.Add(-1*time.Minute))

	removed := CleanupZipEntryCache(cacheDir, 6*time.Hour, 1500)
	if removed != 2 {
		t.Fatalf("expected 2 cache files evicted (1 TTL + 1 LRU), got %d", removed)
	}
	if _, err := os.Stat(newFile); err != nil {
		t.Fatalf("expected newest file retained: %v", err)
	}
}

func TestHandleMcpManage_StatesAndPluginToggleError(t *testing.T) {
	p := setupMockUpstreamProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetMcpServerStates"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"states": [
					{
						"spec": {
							"serverName": "google-developer-knowledge",
							"serverUrl": "https://developerknowledge.googleapis.com/mcp",
							"pluginName": "google-developer-knowledge",
							"pluginAuthProvider": "google-cloud"
						},
						"status": "MCP_SERVER_STATUS_ERROR",
						"error": "missing Google Cloud ADC credentials",
						"needsPluginSignIn": true,
						"tools": []
					},
					{
						"spec": {
							"serverName": "github",
							"command": "npx",
							"disabled": true
						},
						"status": "MCP_SERVER_STATUS_READY",
						"tools": [{"name": "search_code"}]
					}
				],
				"isLoading": false
			}`))
		case strings.HasSuffix(r.URL.Path, "/ToggleMcpServer"):
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"unknown","message":"server \"google-developer-knowledge\" not found in config"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. GET /gateway/mcp/states returns raw states + flattened backward-compatible servers.
	wGet := httptest.NewRecorder()
	p.HandleMcpManage(wGet, httptest.NewRequest(http.MethodGet, "/gateway/mcp/states", nil))
	if wGet.Code != http.StatusOK {
		t.Fatalf("expected 200 from /gateway/mcp/states, got %d: %s", wGet.Code, wGet.Body.String())
	}
	var resp struct {
		States    []map[string]interface{} `json:"states"`
		Servers   []map[string]interface{} `json:"servers"`
		IsLoading bool                     `json:"isLoading"`
	}
	if err := json.Unmarshal(wGet.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode /gateway/mcp/states failed: %v", err)
	}
	if len(resp.States) != 2 || len(resp.Servers) != 2 {
		t.Fatalf("expected 2 states and 2 servers, got %d / %d", len(resp.States), len(resp.Servers))
	}
	if resp.Servers[0]["pluginName"] != "google-developer-knowledge" || resp.Servers[0]["needsPluginSignIn"] != true || resp.Servers[0]["error"] != "missing Google Cloud ADC credentials" {
		t.Fatalf("unexpected flattened server[0]: %+v", resp.Servers[0])
	}
	if resp.Servers[1]["enabled"] != false || resp.Servers[1]["disabled"] != true {
		t.Fatalf("expected disabled server[1] to report enabled=false: %+v", resp.Servers[1])
	}

	// 2. Method enforcement on /gateway/mcp/states and /gateway/mcp/toggle.
	wBadStates := httptest.NewRecorder()
	p.HandleMcpManage(wBadStates, httptest.NewRequest(http.MethodPost, "/gateway/mcp/states", nil))
	if wBadStates.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for POST /gateway/mcp/states, got %d", wBadStates.Code)
	}
	wBadToggle := httptest.NewRecorder()
	p.HandleMcpManage(wBadToggle, httptest.NewRequest(http.MethodGet, "/gateway/mcp/toggle", nil))
	if wBadToggle.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /gateway/mcp/toggle, got %d", wBadToggle.Code)
	}

	// 3. Plugin-managed ToggleMcpServer error ("not found in config") is translated cleanly.
	reqToggle := httptest.NewRequest(http.MethodPost, "/gateway/mcp/toggle", strings.NewReader(`{"serverName":"google-developer-knowledge","enabled":false}`))
	reqToggle.Header.Set("X-Antigravity-Lang", "en")
	wToggle := httptest.NewRecorder()
	p.HandleMcpManage(wToggle, reqToggle)
	if wToggle.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for plugin toggle failure, got %d", wToggle.Code)
	}
	if !strings.Contains(wToggle.Body.String(), "managed by a plugin") {
		t.Fatalf("expected clean plugin guidance error, got: %s", wToggle.Body.String())
	}
}

func TestGitDiscardStagedRenamedAndUnbornHead(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	runGitCmd := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
		return string(out)
	}

	// --- Part 1: Repository with existing commits covering M, MM, A, D, R, and R-over-existing ---
	repo := t.TempDir()
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", repo)
	runGitCmd(t, repo, "init")
	runGitCmd(t, repo, "config", "core.autocrlf", "false")
	runGitCmd(t, repo, "config", "user.email", "test@example.com")
	runGitCmd(t, repo, "config", "user.name", "Test")

	for name, body := range map[string]string{
		"mod.txt":     "orig-mod\n",
		"mod2.txt":    "orig-mod2\n",
		"del.txt":     "orig-del\n",
		"ren_src.txt": "orig-ren-line-1\norig-ren-line-2\norig-ren-line-3\n",
		"mv_src.txt":  "unique-source-payload-alpha-beta-gamma-delta-0123456789\nsecond-line-for-rename-detection\n",
		"mv_dst.txt":  "different-existing-destination-content-xyz-9876543210\n",
	} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGitCmd(t, repo, "add", ".")
	runGitCmd(t, repo, "commit", "-m", "init")

	// Prepare all staged states:
	// 1. M  (staged modification)
	_ = os.WriteFile(filepath.Join(repo, "mod.txt"), []byte("staged-mod\n"), 0o644)
	runGitCmd(t, repo, "add", "mod.txt")
	// 2. MM (staged + worktree modification)
	_ = os.WriteFile(filepath.Join(repo, "mod2.txt"), []byte("staged-mod2\n"), 0o644)
	runGitCmd(t, repo, "add", "mod2.txt")
	_ = os.WriteFile(filepath.Join(repo, "mod2.txt"), []byte("worktree-mod2\n"), 0o644)
	// 3. A  (staged addition)
	_ = os.WriteFile(filepath.Join(repo, "added.txt"), []byte("new-staged\n"), 0o644)
	runGitCmd(t, repo, "add", "added.txt")
	// 4. D  (staged deletion)
	runGitCmd(t, repo, "rm", "del.txt")
	// 5. R  (staged rename to brand-new target)
	runGitCmd(t, repo, "mv", "ren_src.txt", "ren_dst.txt")
	// 6. git mv -f overwriting an existing HEAD file (shows as M mv_dst.txt + D mv_src.txt)
	runGitCmd(t, repo, "mv", "-f", "mv_src.txt", "mv_dst.txt")

	p := &Proxy{}
	discardAll := []string{"mod.txt", "mod2.txt", "added.txt", "del.txt", "ren_dst.txt", "mv_dst.txt", "mv_src.txt"}
	body, _ := json.Marshal(map[string]interface{}{
		"repoPath": repo,
		"paths":    discardAll,
	})
	w := httptest.NewRecorder()
	p.HandleGitExtra(w, httptest.NewRequest(http.MethodPost, "/gateway/git/discard", bytes.NewReader(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 discarding staged files, got %d: %s", w.Code, w.Body.String())
	}

	if st := strings.TrimSpace(runGitCmd(t, repo, "status", "--porcelain")); st != "" {
		t.Fatalf("expected completely clean repo after discarding staged changes, got:\n%s", st)
	}
	checkContent := func(name, want string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil {
			t.Fatalf("read %s failed: %v", name, err)
		}
		if string(b) != want {
			t.Fatalf("%s content = %q, want %q", name, string(b), want)
		}
	}
	checkContent("mod.txt", "orig-mod\n")
	checkContent("mod2.txt", "orig-mod2\n")
	checkContent("del.txt", "orig-del\n")
	checkContent("ren_src.txt", "orig-ren-line-1\norig-ren-line-2\norig-ren-line-3\n")
	checkContent("mv_src.txt", "unique-source-payload-alpha-beta-gamma-delta-0123456789\nsecond-line-for-rename-detection\n")
	checkContent("mv_dst.txt", "different-existing-destination-content-xyz-9876543210\n")
	for _, removed := range []string{"added.txt", "ren_dst.txt"} {
		if _, err := os.Stat(filepath.Join(repo, removed)); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be deleted, stat err=%v", removed, err)
		}
	}

	// Idempotent second call on clean paths must also succeed with 200 OK.
	w2 := httptest.NewRecorder()
	p.HandleGitExtra(w2, httptest.NewRequest(http.MethodPost, "/gateway/git/discard", bytes.NewReader(body)))
	if w2.Code != http.StatusOK {
		t.Fatalf("expected idempotent 200 on clean paths, got %d: %s", w2.Code, w2.Body.String())
	}

	// --- Part 2: Unborn HEAD (brand-new git init with zero commits) ---
	unborn := t.TempDir()
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", unborn)
	runGitCmd(t, unborn, "init")
	runGitCmd(t, unborn, "config", "core.autocrlf", "false")
	_ = os.WriteFile(filepath.Join(unborn, "first.txt"), []byte("hello\n"), 0o644)
	runGitCmd(t, unborn, "add", "first.txt")

	bodyUnborn, _ := json.Marshal(map[string]interface{}{
		"repoPath": unborn,
		"path":     "first.txt",
	})
	wUnborn := httptest.NewRecorder()
	p.HandleGitExtra(wUnborn, httptest.NewRequest(http.MethodPost, "/gateway/git/discard", bytes.NewReader(bodyUnborn)))
	if wUnborn.Code != http.StatusOK {
		t.Fatalf("expected 200 discarding staged file on unborn HEAD, got %d: %s", wUnborn.Code, wUnborn.Body.String())
	}
	if st := strings.TrimSpace(runGitCmd(t, unborn, "status", "--porcelain")); st != "" {
		t.Fatalf("expected clean unborn repo, got:\n%s", st)
	}
	if _, err := os.Stat(filepath.Join(unborn, "first.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected first.txt removed on unborn HEAD, err=%v", err)
	}
}
