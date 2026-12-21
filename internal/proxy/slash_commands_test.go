package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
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
