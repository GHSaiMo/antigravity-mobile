package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestBuildSlashCommandTables(t *testing.T) {
	mk := func(name, typ, icon string) upstreamSlashCommand {
		info, _ := json.Marshal(map[string]string{"name": name, "type": typ, "icon": icon, "modelFacingText": "TEXT-" + name})
		return upstreamSlashCommand{Info: info, Title: name, Description: "d-" + name}
	}
	raw := []upstreamSlashCommand{
		mk("plan", "SLASH_COMMAND_TYPE_SYSTEM", "ballot"),
		mk("zeta-skill", "SLASH_COMMAND_TYPE_SKILL", "z"),
		mk("schedule", "SLASH_COMMAND_TYPE_SYSTEM", "schedule"),     // 隐藏
		mk("automation", "SLASH_COMMAND_TYPE_SKILL", "schedule"),    // 定时任务创建向导：开放给移动端
		mk("generative_ui", "SLASH_COMMAND_TYPE_SKILL", "widgets"),  // 内联 HTML 交互控件：三端 AgentEmbedView 已支持
		mk("alpha-skill", "SLASH_COMMAND_TYPE_SKILL", "a"),
		mk("goal", "SLASH_COMMAND_TYPE_SYSTEM", "timer"),
		mk("plan", "SLASH_COMMAND_TYPE_SYSTEM", "dup"), // 重复名：忽略
		{Info: json.RawMessage(`{"type":"x"}`)},        // 没有 name：忽略
		{Info: json.RawMessage(`not json`)},
	}
	options, info := buildSlashCommandTables(raw)

	var names []string
	for _, o := range options {
		names = append(names, o.Kind+":"+o.Name)
	}
	want := "system:btw,system:goal,system:plan,system:workflow,skill:alpha-skill,skill:automation,skill:generative_ui,skill:zeta-skill"
	if strings.Join(names, ",") != want {
		t.Fatalf("menu = %v, want %s", names, want)
	}
	// 隐藏的命令不进菜单，但仍可按名称解析（桌面端/旧入口发来时不至于被拒）
	if _, ok := info["schedule"]; !ok {
		t.Error("hidden commands must remain resolvable")
	}
	if !strings.Contains(string(info["plan"]), `"icon":"ballot"`) {
		t.Errorf("duplicate must not overwrite the first entry: %s", info["plan"])
	}
	menuJSON, _ := json.Marshal(options)
	if strings.Contains(string(menuJSON), "TEXT-") || strings.Contains(string(menuJSON), "modelFacingText") {
		t.Errorf("menu must not carry the (large) injected text: %s", menuJSON)
	}
}

func newSlashTestProxy(t *testing.T, slashCalls *int32, sent *map[string]interface{}) *Proxy {
	t.Helper()
	testutil.TempHome(t)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			atomic.AddInt32(slashCalls, 1)
			_, _ = w.Write([]byte(`{"commands":[
			  {"info":{"name":"compact","type":"SLASH_COMMAND_TYPE_SYSTEM","icon":"collapse_all","modelFacingText":"<COMPACT>summarize context</COMPACT>"},"title":"compact","description":"Compact context"},
			  {"info":{"name":"plan","type":"SLASH_COMMAND_TYPE_SYSTEM","icon":"ballot","modelFacingText":"<PLAN>think first</PLAN>"},"title":"plan","description":"Plan carefully"},
			  {"info":{"name":"bird-twitter","type":"SLASH_COMMAND_TYPE_SKILL","definitionPath":"/x/SKILL.md","modelFacingText":"<SKILL>use bird</SKILL>"},"title":"bird-twitter","description":"Twitter"},
			  {"info":{"name":"schedule","type":"SLASH_COMMAND_TYPE_SYSTEM","modelFacingText":"S"},"title":"schedule","description":"hidden"}]}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			*sent = body
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{PID: 1, Port: srv.Listener.Addr().(*net.TCPAddr).Port, CSRFToken: "t", IsHealthy: true})
	return p
}

func doSend(p *Proxy, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	return rec
}

func TestSlashCommandsEndpointAndCache(t *testing.T) {
	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	get := func(path string) SlashCommandsResponse {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s => %d %s", path, rec.Code, rec.Body.String())
		}
		var res SlashCommandsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := get("/gateway/slash-commands")
	if len(res.Commands) != 5 || res.Commands[0].Name != "btw" || res.Commands[1].Name != "compact" || res.Commands[2].Name != "plan" || res.Commands[3].Name != "workflow" || res.Commands[4].Name != "bird-twitter" {
		t.Fatalf("commands = %+v", res.Commands)
	}
	get("/gateway/slash-commands")
	if atomic.LoadInt32(&calls) != 1 {
		t.Errorf("second call must hit the cache, upstream calls = %d", calls)
	}
	get("/gateway/slash-commands?refresh=1")
	if atomic.LoadInt32(&calls) != 2 {
		t.Errorf("refresh=1 must refetch, upstream calls = %d", calls)
	}

	// 没有上游：503，而不是挂起
	rec := httptest.NewRecorder()
	(&Proxy{}).HandleSlashCommands(rec, httptest.NewRequest(http.MethodGet, "/gateway/slash-commands", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no upstream => %d", rec.Code)
	}
}

func TestSendExpandsSlashCommandToAuthoritativeInfo(t *testing.T) {
	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	// 客户端只传名称；网关补上权威 info（含 modelFacingText），并保留后面的文本条目
	rec := doSend(p, `{"cascadeId":"c1","text":"hi","items":[{"item":{"slashCommand":{"info":{"name":"plan","modelFacingText":"FORGED"}}}},{"text":"帮我规划"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	items, _ := sent["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("forwarded items = %v", sent["items"])
	}
	info := items[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if info["modelFacingText"] != "<PLAN>think first</PLAN>" || info["name"] != "plan" {
		t.Errorf("client-supplied text must be replaced by the authoritative one: %v", info)
	}
	if items[1].(map[string]interface{})["text"] != "帮我规划" {
		t.Errorf("text item lost: %v", items[1])
	}

	// 技能命令带 definitionPath
	rec = doSend(p, `{"cascadeId":"c1","items":[{"item":{"slashCommand":{"info":{"name":"bird-twitter"}}}}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("slash-only message => %d %s", rec.Code, rec.Body.String())
	}
	info = sent["items"].([]interface{})[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if info["definitionPath"] != "/x/SKILL.md" {
		t.Errorf("skill info = %v", info)
	}

	// 隐藏命令仍可被解析
	if rec = doSend(p, `{"cascadeId":"c1","items":[{"item":{"slashCommand":{"info":{"name":"schedule"}}}}]}`, nil); rec.Code != http.StatusOK {
		t.Errorf("hidden command must still resolve, got %d", rec.Code)
	}

	// 多斜杠命令组合：按顺序展开所有命令条目，并保留中间空格分隔项与尾部正文
	rec = doSend(p, `{"cascadeId":"c1","items":[{"item":{"slashCommand":{"info":{"name":"plan"}}}},{"text":" "},{"item":{"slashCommand":{"info":{"name":"bird-twitter"}}}},{"text":" 联合执行"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("multi-slash => %d %s", rec.Code, rec.Body.String())
	}
	items, _ = sent["items"].([]interface{})
	if len(items) != 4 {
		t.Fatalf("multi-slash forwarded items = %v", sent["items"])
	}
	firstInfo := items[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	secondInfo := items[2].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if firstInfo["modelFacingText"] != "<PLAN>think first</PLAN>" {
		t.Errorf("first slash command not expanded: %v", firstInfo)
	}
	if items[1].(map[string]interface{})["text"] != " " {
		t.Errorf("spacer between slash commands lost: %v", items[1])
	}
	if secondInfo["modelFacingText"] != "<SKILL>use bird</SKILL>" || secondInfo["definitionPath"] != "/x/SKILL.md" {
		t.Errorf("second slash command not expanded: %v", secondInfo)
	}
	if items[3].(map[string]interface{})["text"] != " 联合执行" {
		t.Errorf("trailing text lost: %v", items[3])
	}
}

func TestSendRejectsUnknownOrEmptySlashCommand(t *testing.T) {
	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	sent = map[string]interface{}{"sentinel": true}
	rec := doSend(p, `{"cascadeId":"c1","items":[{"item":{"slashCommand":{"info":{"name":"no-such-command"}}}}]}`, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unknown slash command") {
		t.Fatalf("unknown => %d %s", rec.Code, rec.Body.String())
	}
	rec = doSend(p, `{"cascadeId":"c1","items":[{"item":{"slashCommand":{"info":{}}}}]}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty name => %d", rec.Code)
	}
	if sent["sentinel"] != true {
		t.Error("rejected messages must never reach language_server")
	}
}

func TestSendLeavesPlainMessagesUntouched(t *testing.T) {
	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	rec := doSend(p, `{"cascadeId":"c1","items":[{"text":"普通消息"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Error("plain messages must not trigger a GetSlashCommands round trip")
	}
	if _, has := sent["tags"]; has {
		t.Errorf("messages without deliveryStrategy must not be tagged: %v", sent["tags"])
	}
}

func TestSlashDedupeDistinguishesCommands(t *testing.T) {
	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	body := func(cmd string) string {
		return `{"cascadeId":"dedupe-1","items":[{"item":{"slashCommand":{"info":{"name":"` + cmd + `"}}}},{"text":"同样的文字"}]}`
	}
	doSend(p, body("plan"), nil)
	first := sent
	sent = nil
	// 同样文字、不同命令：不能被当成重复消息吞掉
	doSend(p, body("bird-twitter"), nil)
	if sent == nil {
		t.Fatal("a different slash command with identical text was wrongly deduplicated")
	}
	// 完全相同的重复发送仍被去重
	sent = nil
	doSend(p, body("bird-twitter"), nil)
	if sent != nil {
		t.Error("identical repeat within the window should still be deduplicated")
	}
	_ = first
}

func TestExtractUserInputSlashCommands(t *testing.T) {
	raw := `{
		"userResponse": "/grill-me \n/Users/hal9000/Projects/\n测试内容",
		"items": [
			{"item": {"slashCommand": {"info": {"name": "grill-me", "type": "SLASH_COMMAND_TYPE_SYSTEM", "icon": "forum"}}}},
			{"text": " "},
			{"text": "\n"},
			{"text": "/Users/hal9000/Projects/\n测试内容"},
			{"item": {"slashCommand": {"info": {"name": "vip-memory", "type": "SLASH_COMMAND_TYPE_SKILL"}}}}
		]
	}`
	var ui TrajectoryUserInput
	if err := json.Unmarshal([]byte(raw), &ui); err != nil {
		t.Fatal(err)
	}
	text, cmds := ui.ExtractTextAndSlashCommands()
	if !strings.HasPrefix(text, "/grill-me ") {
		t.Fatalf("unexpected text: %q", text)
	}
	if len(cmds) != 2 {
		t.Fatalf("expected 2 slash commands, got %+v", cmds)
	}
	if cmds[0].Name != "grill-me" || cmds[0].Icon != "forum" || cmds[0].Kind != "system" {
		t.Errorf("unexpected cmd[0]: %+v", cmds[0])
	}
	if cmds[1].Name != "vip-memory" || cmds[1].Icon != "code_blocks" || cmds[1].Kind != "skill" {
		t.Errorf("unexpected cmd[1]: %+v", cmds[1])
	}
}

func TestSendUpgradesLeadingPlainTextSystemSlashCommands(t *testing.T) {
	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	// 1. Plain-text "/compact" from older clients or manual typing upgrades to structured slashCommand
	rec := doSend(p, `{"cascadeId":"c-plain-1","items":[{"text":"/compact"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	items, _ := sent["items"].([]interface{})
	if len(items) != 1 {
		t.Fatalf("expected 1 upgraded item for /compact, got %v", sent["items"])
	}
	info := items[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if info["name"] != "compact" || info["modelFacingText"] != "<COMPACT>summarize context</COMPACT>" {
		t.Fatalf("unexpected upgraded compact info: %v", info)
	}

	// 2. Leading "/Plan 帮我拆分步骤" (case-insensitive + trailing text) upgrades and preserves remainder
	sent = nil
	rec = doSend(p, `{"cascadeId":"c-plain-2","items":[{"text":"  /Plan 帮我拆分步骤"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	items, _ = sent["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("expected 2 items for /Plan + text, got %v", sent["items"])
	}
	info = items[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if info["name"] != "plan" || info["modelFacingText"] != "<PLAN>think first</PLAN>" {
		t.Fatalf("unexpected upgraded plan info: %v", info)
	}
	if items[1].(map[string]interface{})["text"] != " 帮我拆分步骤" {
		t.Fatalf("trailing text mismatch: %v", items[1])
	}

	// 3. Legacy text-only payload {"text": "/compact"} also upgrades
	sent = nil
	rec = doSend(p, `{"cascadeId":"c-plain-3","text":"/compact"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	items, _ = sent["items"].([]interface{})
	if len(items) != 1 {
		t.Fatalf("expected 1 upgraded item for legacy text /compact, got %v", sent["items"])
	}
	info = items[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if info["name"] != "compact" {
		t.Fatalf("unexpected legacy compact info: %v", info)
	}

	// 4. Mid-sentence mention, file path, unknown slash, skill, and hidden system command stay plain text
	for _, tc := range []struct {
		id   string
		text string
	}{
		{"c-keep-1", "为什么 /compact 没生效"},
		{"c-keep-2", "/Users/hal9000/Projects/test.go"},
		{"c-keep-3", "/plan/readme.md"},
		{"c-keep-4", "/unknown-cmd hello"},
		{"c-keep-5", "/bird-twitter 搜一下"},
		{"c-keep-6", "/schedule 明天提醒我"},
	} {
		sent = nil
		body, _ := json.Marshal(map[string]interface{}{
			"cascadeId": tc.id,
			"items":     []interface{}{map[string]interface{}{"text": tc.text}},
		})
		rec = doSend(p, string(body), nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d: %s", tc.id, rec.Code, rec.Body.String())
		}
		items, _ = sent["items"].([]interface{})
		if len(items) != 1 || items[0].(map[string]interface{})["text"] != tc.text {
			t.Errorf("%s must stay plain text %q, got %v", tc.id, tc.text, items)
		}
	}

	// 5. File paths starting with "/" must NOT even trigger GetSlashCommands
	var pathCalls int32
	var pathSent map[string]interface{}
	p2 := newSlashTestProxy(t, &pathCalls, &pathSent)
	rec = doSend(p2, `{"cascadeId":"c-path","items":[{"text":"/Users/hal9000/file.txt"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("path status %d", rec.Code)
	}
	if atomic.LoadInt32(&pathCalls) != 0 {
		t.Errorf("file path must not trigger GetSlashCommands, calls = %d", pathCalls)
	}
}

func TestSlashCommandsUsageCountPropagation(t *testing.T) {
	testutil.TempHome(t)
	cockpit.ResetSlashUsageCache()
	t.Cleanup(cockpit.ResetSlashUsageCache)

	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	// Send /plan twice and /bird-twitter once through gateway.
	rec := doSend(p, `{"cascadeId":"c-u1","items":[{"item":{"slashCommand":{"info":{"name":"plan"}}}},{"text":" step 1"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("send plan 1 => %d %s", rec.Code, rec.Body.String())
	}
	rec = doSend(p, `{"cascadeId":"c-u2","items":[{"text":"/plan step 2"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("send plan 2 => %d %s", rec.Code, rec.Body.String())
	}
	rec = doSend(p, `{"cascadeId":"c-u3","items":[{"item":{"slashCommand":{"info":{"name":"bird-twitter"}}}}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("send bird-twitter => %d %s", rec.Code, rec.Body.String())
	}

	getRec := httptest.NewRecorder()
	p.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/gateway/slash-commands", nil))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/slash-commands => %d %s", getRec.Code, getRec.Body.String())
	}
	var res SlashCommandsResponse
	if err := json.Unmarshal(getRec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	byName := map[string]int{}
	for _, cmd := range res.Commands {
		byName[cmd.Name] = cmd.UsageCount
	}
	if byName["plan"] != 2 {
		t.Errorf("plan usageCount = %d, want 2 (all=%v)", byName["plan"], byName)
	}
	if byName["bird-twitter"] != 1 {
		t.Errorf("bird-twitter usageCount = %d, want 1 (all=%v)", byName["bird-twitter"], byName)
	}
}

func TestSyntheticSlashCommandsEnumAndExpansion(t *testing.T) {
	// 1. Synthetic info entries must use valid SLASH_COMMAND_TYPE_SYSTEM enum (never COMMAND_TYPE_SYSTEM).
	_, info := buildSlashCommandTables(nil)
	for _, name := range []string{"workflow", "btw"} {
		raw := string(info[name])
		if strings.Contains(raw, "COMMAND_TYPE_SYSTEM") && !strings.Contains(raw, "SLASH_COMMAND_TYPE_SYSTEM") {
			t.Fatalf("synthetic %s has wrong enum: %s", name, raw)
		}
		if !strings.Contains(raw, `"type":"SLASH_COMMAND_TYPE_SYSTEM"`) {
			t.Fatalf("synthetic %s missing SLASH_COMMAND_TYPE_SYSTEM: %s", name, raw)
		}
	}

	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	// 2. Synthetic /workflow downgrades cleanly to plain text "/workflow" (even when combined with real /plan).
	rec := doSend(p, `{"cascadeId":"c-wf","items":[{"item":{"slashCommand":{"info":{"name":"plan"}}}},{"text":" "},{"item":{"slashCommand":{"info":{"name":"workflow"}}}},{"text":" run parallel audit"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("synthetic workflow send => %d %s", rec.Code, rec.Body.String())
	}
	items, _ := sent["items"].([]interface{})
	if len(items) != 4 {
		t.Fatalf("unexpected items after workflow downgrade: %v", items)
	}
	firstInfo := items[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if firstInfo["modelFacingText"] != "<PLAN>think first</PLAN>" {
		t.Errorf("real /plan not expanded: %v", firstInfo)
	}
	if items[2].(map[string]interface{})["text"] != "/workflow" {
		t.Errorf("synthetic /workflow must downgrade to plain text, got: %v", items[2])
	}
	if _, hasItem := items[2].(map[string]interface{})["item"]; hasItem {
		t.Errorf("downgraded /workflow must not retain slashCommand item: %v", items[2])
	}

	// 3. Synthetic /btw in SendUserCascadeMessage must be rejected with 400 and never reach LS.
	sent = map[string]interface{}{"sentinel": true}
	rec = doSend(p, `{"cascadeId":"c-btw","items":[{"item":{"slashCommand":{"info":{"name":"btw"}}}},{"text":" side question with attachment"}]}`, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("synthetic /btw via SendUserCascadeMessage => %d %s, want 400", rec.Code, rec.Body.String())
	}
	if sent["sentinel"] != true {
		t.Errorf("rejected /btw must never reach language_server, got: %v", sent)
	}
}

func newWorkspaceSlashTestProxy(t *testing.T) (p *Proxy, wsADir, wsBDir, wsAURI, wsBURI string, getSlashReqs *[]map[string]interface{}, sentMu *sync.Mutex, sentMsgs *[]map[string]interface{}, skillsReqs *[]map[string]interface{}) {
	t.Helper()
	home := testutil.TempHome(t)
	wsADir = filepath.Join(home, "proj-alpha")
	wsBDir = filepath.Join(home, "proj-beta")
	if err := os.MkdirAll(wsADir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wsBDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Resolve symlinks (e.g. /var -> /private/var on macOS) so URIs match validateWorkspaceDir.
	wsADir = evalSymlinksExistingPrefix(wsADir)
	wsBDir = evalSymlinksExistingPrefix(wsBDir)
	wsAURI = filePathToURI(wsADir)
	wsBURI = filePathToURI(wsBDir)

	var mu sync.Mutex
	var slashReqLog []map[string]interface{}
	var sentLog []map[string]interface{}
	var skillReqLog []map[string]interface{}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			resp := map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					"11111111-1111-4111-8111-111111111111": map[string]interface{}{
						"workspaces": []map[string]string{{"workspaceFolderAbsoluteUri": wsAURI}},
					},
					"22222222-2222-4222-8222-222222222222": map[string]interface{}{
						"workspaces": []map[string]string{{"workspaceFolderAbsoluteUri": wsBURI}},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"projectIds": []string{"proj-alpha-id", "proj-beta-id"},
			})
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			resp := map[string]interface{}{
				"projects": []map[string]interface{}{
					{
						"id":   "proj-alpha-id",
						"name": "Alpha",
						"projectResources": map[string]interface{}{
							"resources": []map[string]string{{"folderUri": wsAURI}},
						},
					},
					{
						"id":   "proj-beta-id",
						"name": "Beta",
						"projectResources": map[string]interface{}{
							"resources": []map[string]string{{"folderUri": wsBURI}},
						},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case strings.HasSuffix(r.URL.Path, "/GetSlashCommands"):
			var reqBody map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&reqBody)
			mu.Lock()
			slashReqLog = append(slashReqLog, reqBody)
			mu.Unlock()

			// Mirror real Antigravity LS behavior: bare non-URI workspaceUris drop all skills.
			var wsList []string
			if arr, ok := reqBody["workspaceUris"].([]interface{}); ok {
				for _, it := range arr {
					if s, ok := it.(string); ok {
						wsList = append(wsList, s)
					}
				}
			}
			for _, u := range wsList {
				if !strings.HasPrefix(u, "file://") && !isRemoteURI(u) {
					_, _ = w.Write([]byte(`{"commands":[{"info":{"name":"plan","type":"SLASH_COMMAND_TYPE_SYSTEM","modelFacingText":"<PLAN>"},"title":"plan","description":"Plan"}]}`))
					return
				}
			}

			cmds := []map[string]interface{}{
				{
					"info":        map[string]interface{}{"name": "plan", "type": "SLASH_COMMAND_TYPE_SYSTEM", "icon": "ballot", "modelFacingText": "<PLAN>"},
					"title":       "plan",
					"description": "Plan",
				},
			}
			hasA := false
			hasB := false
			for _, u := range wsList {
				if normalizeURI(u) == normalizeURI(wsAURI) {
					hasA = true
				}
				if normalizeURI(u) == normalizeURI(wsBURI) {
					hasB = true
				}
			}
			if hasA {
				cmds = append(cmds,
					map[string]interface{}{
						"info":        map[string]interface{}{"name": "shared-skill", "type": "SLASH_COMMAND_TYPE_SKILL", "definitionPath": filepath.Join(wsADir, ".agents/skills/shared-skill/SKILL.md"), "modelFacingText": "<LOCAL-A-OVERRIDE>"},
						"title":       "shared-skill",
						"description": "Workspace A override",
					},
					map[string]interface{}{
						"info":        map[string]interface{}{"name": "alpha-local-skill", "type": "SLASH_COMMAND_TYPE_SKILL", "definitionPath": filepath.Join(wsADir, ".agents/skills/alpha-local-skill/SKILL.md"), "modelFacingText": "<ALPHA-LOCAL>"},
						"title":       "alpha-local-skill",
						"description": "Only in workspace A",
					},
				)
			} else {
				cmds = append(cmds, map[string]interface{}{
					"info":        map[string]interface{}{"name": "shared-skill", "type": "SLASH_COMMAND_TYPE_SKILL", "definitionPath": filepath.Join(home, ".gemini/config/skills/shared-skill/SKILL.md"), "modelFacingText": "<GLOBAL-SHARED>"},
					"title":       "shared-skill",
					"description": "Global shared skill",
				})
			}
			if hasB {
				cmds = append(cmds, map[string]interface{}{
					"info":        map[string]interface{}{"name": "beta-local-skill", "type": "SLASH_COMMAND_TYPE_SKILL", "definitionPath": filepath.Join(wsBDir, ".agents/skills/beta-local-skill/SKILL.md"), "modelFacingText": "<BETA-LOCAL>"},
					"title":       "beta-local-skill",
					"description": "Only in workspace B",
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"commands": cmds})
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			_, _ = w.Write([]byte(`{"cascadeId":"99999999-9999-4999-8999-999999999999"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			sentLog = append(sentLog, body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllSkills"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			body["_rawQuery"] = r.URL.RawQuery
			body["_hdrCid"] = r.Header.Get("X-Mgy-Cascade-Id")
			mu.Lock()
			skillReqLog = append(skillReqLog, body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{"skills":[]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)

	p = NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{PID: 1, Port: srv.Listener.Addr().(*net.TCPAddr).Port, CSRFToken: "t", IsHealthy: true})
	return p, wsADir, wsBDir, wsAURI, wsBURI, &slashReqLog, &mu, &sentLog, &skillReqLog
}

func TestSlashCommandsScopedWorkspaceDiscoveryAndCaching(t *testing.T) {
	p, wsADir, _, wsAURI, _, slashReqLog, mu, _, _ := newWorkspaceSlashTestProxy(t)

	fetchMap := func(method, urlStr, body string) map[string]SlashCommandOption {
		t.Helper()
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, urlStr, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(method, urlStr, nil)
		}
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s => %d %s", method, urlStr, rec.Code, rec.Body.String())
		}
		var res SlashCommandsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		out := make(map[string]SlashCommandOption, len(res.Commands))
		for _, c := range res.Commands {
			out[c.Name] = c
		}
		return out
	}

	// 1. Global unscoped request gets only global skills (no workspace-local skills).
	globalCmds := fetchMap(http.MethodGet, "/gateway/slash-commands", "")
	if _, ok := globalCmds["alpha-local-skill"]; ok {
		t.Fatalf("unscoped menu must not contain alpha-local-skill: %+v", globalCmds)
	}
	if globalCmds["shared-skill"].Description != "Global shared skill" {
		t.Fatalf("expected global shared-skill, got %+v", globalCmds["shared-skill"])
	}

	// 2. Active conversation POST with cascadeId resolves workspace A via summaries and discovers local skills + override.
	cidA := "11111111-1111-4111-8111-111111111111"
	cmdsA := fetchMap(http.MethodPost, "/gateway/slash-commands", `{"cascadeId":"`+cidA+`"}`)
	if _, ok := cmdsA["alpha-local-skill"]; !ok {
		t.Fatalf("expected alpha-local-skill for cidA, got %+v", cmdsA)
	}
	if cmdsA["shared-skill"].Description != "Workspace A override" {
		t.Fatalf("expected workspace A override for shared-skill, got %+v", cmdsA["shared-skill"])
	}
	if _, leaked := cmdsA["beta-local-skill"]; leaked {
		t.Fatalf("beta-local-skill must not appear in cidA: %+v", cmdsA)
	}

	// 3. Cached hit for cidA must not trigger an extra GetSlashCommands RPC, and global cache stays isolated.
	mu.Lock()
	countAfterA := len(*slashReqLog)
	mu.Unlock()
	_ = fetchMap(http.MethodPost, "/gateway/slash-commands", `{"cascadeId":"`+cidA+`"}`)
	mu.Lock()
	if len(*slashReqLog) != countAfterA {
		t.Errorf("second cidA fetch should hit scoped cache: got %d calls, want %d", len(*slashReqLog), countAfterA)
	}
	mu.Unlock()
	globalAgain := fetchMap(http.MethodGet, "/gateway/slash-commands", "")
	if _, leaked := globalAgain["alpha-local-skill"]; leaked {
		t.Fatalf("global cache was polluted by workspace A: %+v", globalAgain)
	}

	// 4. Raw filesystem path (without file://) in workspaceUri is normalized to file:// before calling LS.
	rawPathCmds := fetchMap(http.MethodPost, "/gateway/slash-commands", `{"workspaceUri":`+mustJSONStr(t, wsADir)+`}`)
	if _, ok := rawPathCmds["alpha-local-skill"]; !ok {
		t.Fatalf("raw local workspace path must normalize to file:// and discover alpha-local-skill: %+v", rawPathCmds)
	}
	mu.Lock()
	lastReq := (*slashReqLog)[len(*slashReqLog)-1]
	mu.Unlock()
	gotWS, _ := lastReq["workspaceUris"].([]interface{})
	if len(gotWS) != 1 || gotWS[0] != wsAURI {
		t.Fatalf("expected normalized workspaceUris=[%q], got %v", wsAURI, gotWS)
	}

	// 5. Draft projectId-only request resolves workspace B from projects list.
	projBCmds := fetchMap(http.MethodPost, "/gateway/slash-commands", `{"projectId":"proj-beta-id"}`)
	if _, ok := projBCmds["beta-local-skill"]; !ok {
		t.Fatalf("expected beta-local-skill for proj-beta-id, got %+v", projBCmds)
	}
	if _, leaked := projBCmds["alpha-local-skill"]; leaked {
		t.Fatalf("alpha-local-skill must not appear in proj-beta-id: %+v", projBCmds)
	}

	// 6. Unsafe caller workspaceUri (e.g. /etc) is stripped before calling LS.
	unsafeCmds := fetchMap(http.MethodPost, "/gateway/slash-commands", `{"workspaceUri":"/etc"}`)
	if _, ok := unsafeCmds["alpha-local-skill"]; ok {
		t.Fatalf("unsafe workspaceUri must fall back to global menu: %+v", unsafeCmds)
	}
}

func TestSendExpandsLocalWorkspaceSkillAndOverride(t *testing.T) {
	p, _, _, wsAURI, _, _, mu, sentLog, _ := newWorkspaceSlashTestProxy(t)
	cidA := "11111111-1111-4111-8111-111111111111"
	cidB := "22222222-2222-4222-8222-222222222222"

	// 1. Sending workspace-local skill alpha-local-skill in cidA expands authoritative local modelFacingText.
	rec := doSend(p, `{"cascadeId":"`+cidA+`","items":[{"item":{"slashCommand":{"info":{"name":"alpha-local-skill"}}}},{"text":" run"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("local skill send in cidA => %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	firstSent := (*sentLog)[len(*sentLog)-1]
	mu.Unlock()
	info := firstSent["items"].([]interface{})[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if info["modelFacingText"] != "<ALPHA-LOCAL>" {
		t.Fatalf("expected <ALPHA-LOCAL>, got %v", info)
	}

	// 2. Sending shared-skill in cidA expands workspace A's local override (NOT global).
	rec = doSend(p, `{"cascadeId":"`+cidA+`","items":[{"item":{"slashCommand":{"info":{"name":"shared-skill"}}}}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("overridden skill send in cidA => %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	overrideSent := (*sentLog)[len(*sentLog)-1]
	mu.Unlock()
	info = overrideSent["items"].([]interface{})[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if info["modelFacingText"] != "<LOCAL-A-OVERRIDE>" {
		t.Fatalf("expected <LOCAL-A-OVERRIDE>, got %v", info)
	}

	// 3. Cross-workspace isolation: cidB cannot invoke workspace A's alpha-local-skill.
	rec = doSend(p, `{"cascadeId":"`+cidB+`","items":[{"item":{"slashCommand":{"info":{"name":"alpha-local-skill"}}}}]}`, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unknown slash command") {
		t.Fatalf("cross-workspace skill send in cidB => %d %s, want 400 unknown slash command", rec.Code, rec.Body.String())
	}

	// 4. Freshly created cascade (not yet in GetAllCascadeTrajectories) resolves via RecordCascadeWorkspaceScope.
	freshCID := "33333333-3333-4333-8333-333333333333"
	p.RecordCascadeWorkspaceScope(freshCID, "", []string{wsAURI})
	rec = doSend(p, `{"cascadeId":"`+freshCID+`","items":[{"item":{"slashCommand":{"info":{"name":"alpha-local-skill"}}}}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("fresh cascade local skill send => %d %s", rec.Code, rec.Body.String())
	}
}

func TestBtwAndDraftScopeExpandLocalWorkspaceSkill(t *testing.T) {
	p, _, _, wsAURI, _, _, mu, sentLog, _ := newWorkspaceSlashTestProxy(t)
	cidA := "11111111-1111-4111-8111-111111111111"

	// 1. Side-question (/btw) cascade inherits parentCascadeId's local workspace skill via btwTracker.
	sideCID := "44444444-4444-4444-8444-444444444444"
	defaultBtwTracker.record(BtwSideQuestionEntry{CascadeID: sideCID, ParentCascadeID: cidA, Question: "explain"})
	t.Cleanup(func() { defaultBtwTracker.remove(sideCID) })

	rec := doSend(p, `{"cascadeId":"`+sideCID+`","items":[{"item":{"slashCommand":{"info":{"name":"alpha-local-skill"}}}},{"text":" explain"}]}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("side-question SendUserCascadeMessage with parent local skill => %d %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	if len(*sentLog) == 0 {
		mu.Unlock()
		t.Fatal("expected side-question SendUserCascadeMessage to reach upstream")
	}
	lastSent := (*sentLog)[len(*sentLog)-1]
	mu.Unlock()
	items := lastSent["items"].([]interface{})
	info := items[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if info["modelFacingText"] != "<ALPHA-LOCAL>" {
		t.Fatalf("side-question did not expand parent local skill: %v", info)
	}

	// 2. Explicit parentCascadeId scope (as passed by handleBtwStart) expands local workspace skill.
	btwStartPayload := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"slashCommand": map[string]interface{}{
						"info": map[string]interface{}{"name": "alpha-local-skill"},
					},
				},
			},
		},
	}
	if _, err := p.expandSlashCommandsForScopeAndLang(t.Context(), btwStartPayload, slashCommandScope{CascadeID: cidA}, "en"); err != nil {
		t.Fatalf("explicit parent cascade scope expansion failed: %v", err)
	}
	bInfo := btwStartPayload["items"].([]interface{})[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if bInfo["modelFacingText"] != "<ALPHA-LOCAL>" {
		t.Fatalf("parent cascade scope did not expand local skill: %v", bInfo)
	}

	// 3. Draft new-chat scope (e.g. scheduled prompt before cascadeId exists) expands via explicit workspaceUri.
	draftPayload := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{
				"item": map[string]interface{}{
					"slashCommand": map[string]interface{}{
						"info": map[string]interface{}{"name": "alpha-local-skill"},
					},
				},
			},
		},
	}
	if _, err := p.expandSlashCommandsForScopeAndLang(t.Context(), draftPayload, slashCommandScope{WorkspaceURIs: []string{wsAURI}}, "en"); err != nil {
		t.Fatalf("draft scope expansion failed: %v", err)
	}
	dInfo := draftPayload["items"].([]interface{})[0].(map[string]interface{})["item"].(map[string]interface{})["slashCommand"].(map[string]interface{})["info"].(map[string]interface{})
	if dInfo["modelFacingText"] != "<ALPHA-LOCAL>" {
		t.Fatalf("draft scope did not expand local skill: %v", dInfo)
	}
}

func TestGetAllSkillsEnrichesWorkspaceURIsFromCascadeHint(t *testing.T) {
	p, _, _, wsAURI, _, _, mu, _, skillReqs := newWorkspaceSlashTestProxy(t)
	cidA := "11111111-1111-4111-8111-111111111111"

	// 1. Query hint (?cascadeId=...) injects workspaceUris and strips RawQuery upstream.
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllSkills?cascadeId="+cidA, strings.NewReader(`{}`))
	req1.Header.Set("Content-Type", "application/json")
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("GetAllSkills query hint => %d %s", rec1.Code, rec1.Body.String())
	}

	// 2. Header hint (X-Mgy-Cascade-Id) injects workspaceUris and strips internal header upstream.
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllSkills", strings.NewReader(`{}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Mgy-Cascade-Id", cidA)
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("GetAllSkills header hint => %d %s", rec2.Code, rec2.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(*skillReqs) != 2 {
		t.Fatalf("expected 2 GetAllSkills upstream calls, got %d", len(*skillReqs))
	}
	for i, got := range *skillReqs {
		ws, _ := got["workspaceUris"].([]interface{})
		if len(ws) != 1 || ws[0] != wsAURI {
			t.Errorf("call %d workspaceUris = %v, want [%q]", i, ws, wsAURI)
		}
		if got["_rawQuery"] != "" {
			t.Errorf("call %d leaked RawQuery upstream: %q", i, got["_rawQuery"])
		}
		if got["_hdrCid"] != "" {
			t.Errorf("call %d leaked X-Mgy-Cascade-Id header upstream: %q", i, got["_hdrCid"])
		}
	}
}

func mustJSONStr(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
