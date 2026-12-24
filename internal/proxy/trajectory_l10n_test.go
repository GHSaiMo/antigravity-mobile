package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

func TestLocalizeTrajectoryMessagesForLang_ToolsAndWorkflowAll20Locales(t *testing.T) {
	orig := []CascadeMessageItem{
		{ID: "u-0", Type: "user", Role: "user", Text: "请帮我查一下", Content: "请帮我查一下"},
		{ID: "tools-1", Type: "tools", Role: "tools", Text: "💭 已深度思考", Content: "💭 已深度思考", ToolCount: 0},
		{ID: "tools-2", Type: "tools", Role: "tools", Text: "已思考并执行 1 项操作", Content: "已思考并执行 1 项操作", ToolCount: 1},
		{ID: "tools-3", Type: "tools", Role: "tools", Text: "已思考并执行 2 项操作", Content: "已思考并执行 2 项操作", ToolCount: 2},
		{ID: "tools-4", Type: "tools", Role: "tools", Text: "已思考并执行 5 项操作", Content: "已思考并执行 5 项操作", ToolCount: 5},
		{ID: "wf-1", Type: "workflow", Role: "assistant", Text: "动态工作流任务", Content: "动态工作流任务"},
		{ID: "wf-2", Type: "workflow", Role: "assistant", Text: "Custom release audit", Content: "Custom release audit"},
	}

	nonCJK := []struct {
		lang      string
		wantDeep  string
		wantOne   string
		wantTwo   string
		wantFive  string
		wantWFSub string
	}{
		{"en", "Thought deeply", "Thought and ran 1 action", "Thought and ran 2 actions", "Thought and ran 5 actions", "Dynamic workflow task"},
		{"tr", "Derin düşünüldü", "Düşündü ve 1 işlem yürüttü", "Düşündü ve 2 işlem yürüttü", "Düşündü ve 5 işlem yürüttü", "Dinamik iş akışı görevi"},
		{"vi", "Đã suy luận sâu", "Đã suy nghĩ và thực hiện 1 thao tác", "Đã suy nghĩ và thực hiện 2 thao tác", "Đã suy nghĩ và thực hiện 5 thao tác", "Tác vụ quy trình động"},
		{"ko", "심층 추론 완료", "추론 후 작업 1개 실행", "추론 후 작업 2개 실행", "추론 후 작업 5개 실행", "동적 워크플로 작업"},
		{"pt-BR", "Pensou profundamente", "Pensou e executou 1 ação", "Pensou e executou 2 ações", "Pensou e executou 5 ações", "Tarefa de fluxo dinâmico"},
		{"ru", "Глубоко обдумано", "Обдумано и выполнено 1 действие", "Обдумано и выполнено 2 действия", "Обдумано и выполнено 5 действий", "Задача динамического рабочего процесса"},
		{"es", "Razonamiento profundo", "Razonó y ejecutó 1 acción", "Razonó y ejecutó 2 acciones", "Razonó y ejecutó 5 acciones", "Tarea de flujo dinámico"},
		{"de", "Tief nachgedacht", "Nachgedacht & 1 Aktion ausgeführt", "Nachgedacht & 2 Aktionen ausgeführt", "Nachgedacht & 5 Aktionen ausgeführt", "Dynamische Workflow-Aufgabe"},
		{"fr", "Réflexion approfondie", "A réfléchi et exécuté 1 action", "A réfléchi et exécuté 2 actions", "A réfléchi et exécuté 5 actions", "Tâche de workflow dynamique"},
		{"id", "Berpikir mendalam", "Berpikir dan menjalankan 1 tindakan", "Berpikir dan menjalankan 2 tindakan", "Berpikir dan menjalankan 5 tindakan", "Tugas alur kerja dinamis"},
		{"th", "คิดวิเคราะห์เชิงลึกแล้ว", "คิดวิเคราะห์และดำเนินการ 1 รายการแล้ว", "คิดวิเคราะห์และดำเนินการ 2 รายการแล้ว", "คิดวิเคราะห์และดำเนินการ 5 รายการแล้ว", "งานเวิร์กโฟลว์แบบไดนามิก"},
		{"it", "Riflessione approfondita", "Ragionato ed eseguita 1 azione", "Ragionato ed eseguite 2 azioni", "Ragionato ed eseguite 5 azioni", "Attività workflow dinamico"},
		{"pl", "Głęboko przeanalizowano", "Przemyślano i wykonano 1 akcję", "Przemyślano i wykonano 2 akcje", "Przemyślano i wykonano 5 akcji", "Dynamiczne zadanie przepływu pracy"},
		{"ar", "فكّر بعمق", "تم التفكير وتنفيذ 1 إجراء", "تم التفكير وتنفيذ 2 إجراءين", "تم التفكير وتنفيذ 5 إجراءات", "مهمة سير عمل ديناميكي"},
		{"uk", "Глибоко проаналізовано", "Проаналізовано й виконано 1 дію", "Проаналізовано й виконано 2 дії", "Проаналізовано й виконано 5 дій", "Завдання динамічного робочого процесу"},
		{"he", "חשב לעומק", "חשב וביצע פעולה 1", "חשב וביצע 2 פעולות", "חשב וביצע 5 פעולות", "משימת תהליך עבודה דינמי"},
		{"ms", "Berfikir secara mendalam", "Berfikir dan menjalankan 1 tindakan", "Berfikir dan menjalankan 2 tindakan", "Berfikir dan menjalankan 5 tindakan", "Tugas aliran kerja dinamik"},
	}

	for _, tc := range nonCJK {
		got := localizeTrajectoryMessagesForLang(orig, tc.lang)
		if got[0].Text != "请帮我查一下" {
			t.Fatalf("(%s) user message must remain untouched, got %q", tc.lang, got[0].Text)
		}
		if got[1].Text != tc.wantDeep || got[1].Content != tc.wantDeep {
			t.Errorf("(%s) deep thinking = %q / %q, want %q", tc.lang, got[1].Text, got[1].Content, tc.wantDeep)
		}
		if strings.Contains(got[1].Text, "💭") {
			t.Errorf("(%s) deep thinking should not carry redundant thought-balloon emoji: %q", tc.lang, got[1].Text)
		}
		if got[2].Text != tc.wantOne || got[2].Content != tc.wantOne {
			t.Errorf("(%s) 1 action = %q / %q, want %q", tc.lang, got[2].Text, got[2].Content, tc.wantOne)
		}
		if got[3].Text != tc.wantTwo || got[3].Content != tc.wantTwo {
			t.Errorf("(%s) 2 actions = %q / %q, want %q", tc.lang, got[3].Text, got[3].Content, tc.wantTwo)
		}
		if got[4].Text != tc.wantFive || got[4].Content != tc.wantFive {
			t.Errorf("(%s) 5 actions = %q / %q, want %q", tc.lang, got[4].Text, got[4].Content, tc.wantFive)
		}
		if got[5].Text != tc.wantWFSub || got[5].Content != tc.wantWFSub {
			t.Errorf("(%s) workflow fallback = %q / %q, want %q", tc.lang, got[5].Text, got[5].Content, tc.wantWFSub)
		}
		if got[6].Text != "Custom release audit" {
			t.Errorf("(%s) custom workflow text was altered: %q", tc.lang, got[6].Text)
		}
		for _, idx := range []int{1, 2, 3, 4, 5} {
			if containsHan([]byte(got[idx].Text)) {
				t.Errorf("(%s) msg[%d] leaked Han characters: %q", tc.lang, idx, got[idx].Text)
			}
		}
	}

	// Verify CJK variants: zh fast-path preserves original; zh-Hant & ja localize properly.
	if gotZh := localizeTrajectoryMessagesForLang(orig, "zh"); gotZh[1].Text != "💭 已深度思考" || gotZh[3].Text != "已思考并执行 2 项操作" {
		t.Errorf("zh fast-path mismatch: %+v", gotZh)
	}
	if gotHant := localizeTrajectoryMessagesForLang(orig, "zh-Hant"); gotHant[1].Text != "已深度思考" || gotHant[3].Text != "已思考並執行 2 項操作" || gotHant[5].Text != "動態工作流程任務" {
		t.Errorf("zh-Hant mismatch: %+v", gotHant)
	}
	if gotJa := localizeTrajectoryMessagesForLang(orig, "ja"); gotJa[1].Text != "思考プロセス" || gotJa[3].Text != "思考し 2 件の操作を実行" || gotJa[5].Text != "動的ワークフロータスク" {
		t.Errorf("ja mismatch: %+v", gotJa)
	}

	// Copy-on-write safety: original shared slice must never be mutated.
	if orig[1].Text != "💭 已深度思考" || orig[3].Text != "已思考并执行 2 项操作" || orig[5].Text != "动态工作流任务" {
		t.Fatalf("input slice was mutated in place: %+v", orig)
	}
}

func TestLocalizeTrajectoryMessagesForLang_RespectsRequestOrGatewayLang(t *testing.T) {
	prev := i18n.GetNativeLocale()
	t.Cleanup(func() { i18n.SetNativeLocale(prev) })
	i18n.SetNativeLocale("en-US")

	raw := &upstreamTrajectoryResp{
		Status: "CASCADE_RUN_STATUS_RUNNING",
	}
	raw.Trajectory.Steps = []TrajectoryStep{
		{
			Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			PlannerResponse: &TrajectoryPlannerResponse{
				Thinking: "checking logs",
			},
		},
		{
			Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
			Status: "CORTEX_STEP_STATUS_DONE",
			RunCommand: &TrajectoryRunCommand{
				CommandLine: "go test ./...",
			},
		},
		{
			Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
			Status: "CORTEX_STEP_STATUS_DONE",
			RunCommand: &TrajectoryRunCommand{
				CommandLine: "git status",
			},
		},
	}

	p := &Proxy{}
	details := p.ParseTrajectoryDetails(raw)
	if len(details.AllMessages) != 1 || details.AllMessages[0].Type != "tools" {
		t.Fatalf("expected 1 tools message, got %+v", details.AllMessages)
	}
	// Core parser keeps deterministic canonical fallback for golden/cache stability.
	if details.AllMessages[0].Text != "已思考并执行 2 项操作" {
		t.Fatalf("unexpected canonical tools text: %q", details.AllMessages[0].Text)
	}

	// Request with no Accept-Language falls back to gateway MGY_LANG=en.
	reqNoHeader := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=c1", nil)
	localizedFallback := localizeTrajectoryMessagesForLang(details.AllMessages, resolveRequestUILang(reqNoHeader))
	if localizedFallback[0].Text != "Thought and ran 2 actions" {
		t.Fatalf("expected MGY_LANG=en fallback text, got %q", localizedFallback[0].Text)
	}

	// Request with Accept-Language: de-DE overrides gateway language without mutating cached details.
	reqDe := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId=c1", nil)
	reqDe.Header.Set("Accept-Language", "de-DE,de;q=0.9")
	localizedDe := localizeTrajectoryMessagesForLang(details.AllMessages, resolveRequestUILang(reqDe))
	if localizedDe[0].Text != "Nachgedacht & 2 Aktionen ausgeführt" {
		t.Fatalf("expected de-DE localized text, got %q", localizedDe[0].Text)
	}
	if details.AllMessages[0].Text != "已思考并执行 2 项操作" {
		t.Fatalf("cached details.AllMessages was mutated: %q", details.AllMessages[0].Text)
	}
}

func TestLocalizePendingInteractionForLang_ZeroChineseLeak(t *testing.T) {
	cases := []*PendingInteraction{
		{Type: "approval", Title: "操作审批确认"},
		{Type: "browser_download", Title: "浏览器文件下载审批"},
		{Type: "mcp", Title: "MCP 工具调用确认"},
		{Type: "mcp", Title: "MCP 工具调用确认：github/create_issue"},
		{
			Type:            "permission",
			Title:           "Git 权限申请：允许向分支 main 执行 push？",
			PermissionGrant: &PermissionGrantDetails{Binary: "git", Branch: "main", Action: "push"},
		},
		{
			Type:            "permission",
			Title:           "GitHub 权限申请：针对 org/repo 执行 pr_merge？",
			PermissionGrant: &PermissionGrantDetails{Binary: "gh", Org: "org", Repo: "repo", Action: "pr_merge"},
		},
		{
			Type:            "permission",
			Action:          "exec",
			Target:          "/usr/local/bin/deploy",
			Title:           "安全权限申请：exec (/usr/local/bin/deploy)",
			PermissionGrant: &PermissionGrantDetails{Binary: "custom", Action: "exec"},
		},
	}

	for _, orig := range cases {
		origTitle := orig.Title
		enPI := LocalizePendingInteractionForLang(orig, "en")
		if enPI == orig {
			t.Fatalf("expected cloned PendingInteraction for en on %q", origTitle)
		}
		if containsHan([]byte(enPI.Title)) {
			t.Errorf("en PendingInteraction leaked Han: %q (from %q)", enPI.Title, origTitle)
		}
		if orig.Title != origTitle {
			t.Fatalf("original PendingInteraction was mutated: %q -> %q", origTitle, orig.Title)
		}
	}

	if got := LocalizePendingInteractionForLang(cases[4], "en").Title; got != "Git permission: allow push on branch main?" {
		t.Errorf("git branch permission (en) = %q", got)
	}
	if got := LocalizePendingInteractionForLang(cases[5], "ja").Title; got != "GitHub 権限申請: org/repo に対して pr_merge を許可しますか？" {
		t.Errorf("gh repo permission (ja) = %q", got)
	}
	if got := LocalizePendingInteractionForLang(cases[3], "en").Title; got != "MCP tool call approval: github/create_issue" {
		t.Errorf("mcp tool approval (en) = %q", got)
	}

	// Custom English approval title passes through without allocation.
	custom := &PendingInteraction{Type: "approval", Title: "Confirm deployment to staging"}
	if got := LocalizePendingInteractionForLang(custom, "en"); got != custom {
		t.Errorf("expected no-op pointer reuse for non-Chinese title")
	}
}

func TestHandleCascadeMessages_LocalizesToolsAndPendingInteractionPerRequest(t *testing.T) {
	prev := i18n.GetNativeLocale()
	t.Cleanup(func() { i18n.SetNativeLocale(prev) })
	// Simulate a Chinese host gateway so English clients must still receive zero Han characters.
	i18n.SetNativeLocale("zh-CN")

	const cid = "cid-l10n-tools-167"
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(`{
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectory": {
					"cascadeId": "` + cid + `",
					"steps": [
						{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE", "userInput": {"userResponse": "Check CI"}},
						{"type": "CORTEX_STEP_TYPE_PLANNER_RESPONSE", "status": "CORTEX_STEP_STATUS_DONE", "plannerResponse": {"thinking": "Inspecting workflow"}},
						{"type": "CORTEX_STEP_TYPE_RUN_COMMAND", "status": "CORTEX_STEP_STATUS_DONE", "runCommand": {"commandLine": "go test ./..."}},
						{"type": "CORTEX_STEP_TYPE_RUN_COMMAND", "status": "CORTEX_STEP_STATUS_DONE", "runCommand": {"commandLine": "git status"}},
						{"type": "CORTEX_STEP_TYPE_MCP_TOOL", "status": "CORTEX_STEP_STATUS_WAITING", "mcpTool": {"serverName": "github", "toolName": "create_issue"}, "requestedInteraction": {"mcp": {}}}
					]
				}
			}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.activePort = port
	p.activeToken = "tok"

	fetch := func(acceptLang string) CascadeMessagesResponse {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=15", nil)
		if acceptLang != "" {
			req.Header.Set("Accept-Language", acceptLang)
		}
		rec := httptest.NewRecorder()
		p.handleCascadeMessages(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("(%s) expected 200, got %d: %s", acceptLang, rec.Code, rec.Body.String())
		}
		var out CascadeMessagesResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("(%s) unmarshal: %v", acceptLang, err)
		}
		return out
	}

	enResp := fetch("en-US,en;q=0.9")
	zhResp := fetch("zh-CN,zh;q=0.9")
	jaResp := fetch("ja-JP,ja;q=0.9")

	if enResp.HistoryEpoch != zhResp.HistoryEpoch {
		t.Errorf("historyEpoch should stay language-independent: en=%q zh=%q", enResp.HistoryEpoch, zhResp.HistoryEpoch)
	}

	findTools := func(msgs []CascadeMessageItem) *CascadeMessageItem {
		for i := range msgs {
			if msgs[i].Type == "tools" {
				return &msgs[i]
			}
		}
		return nil
	}

	enTools := findTools(enResp.Messages)
	zhTools := findTools(zhResp.Messages)
	jaTools := findTools(jaResp.Messages)
	if enTools == nil || zhTools == nil || jaTools == nil {
		t.Fatalf("expected tools message in all responses: en=%+v zh=%+v ja=%+v", enResp.Messages, zhResp.Messages, jaResp.Messages)
	}
	if enTools.Text != "Thought and ran 3 actions" || containsHan([]byte(enTools.Text)) {
		t.Errorf("en tools text = %q, want %q", enTools.Text, "Thought and ran 3 actions")
	}
	if zhTools.Text != "已思考并执行 3 项操作" {
		t.Errorf("zh tools text = %q, want %q", zhTools.Text, "已思考并执行 3 项操作")
	}
	if jaTools.Text != "思考し 3 件の操作を実行" {
		t.Errorf("ja tools text = %q, want %q", jaTools.Text, "思考し 3 件の操作を実行")
	}
	if enResp.PendingInteraction == nil || enResp.PendingInteraction.Title != "MCP tool call approval: github/create_issue" || containsHan([]byte(enResp.PendingInteraction.Title)) {
		t.Errorf("en pendingInteraction = %+v", enResp.PendingInteraction)
	}
	if zhResp.PendingInteraction == nil || zhResp.PendingInteraction.Title != "MCP 工具调用确认：github/create_issue" {
		t.Errorf("zh pendingInteraction = %+v", zhResp.PendingInteraction)
	}
}

func TestLocalizeTrajectoryMessagesForLang_HubWindowRequiredAll20Locales(t *testing.T) {
	const rawErr = "Encountered error in step execution: conversation is not open in any Hub window; please open this conversation in a Hub window and try again"
	const rawToolErr = "conversation is not open in any Hub window; please open this conversation in a Hub window and try again"

	orig := []CascadeMessageItem{
		{
			ID:        "err-1",
			Type:      "error",
			Role:      "error",
			Text:      rawErr,
			Content:   rawErr,
			ErrorKind: ErrKindHubWindowRequired,
		},
		{
			ID:        "tools-1",
			Type:      "tools",
			Role:      "tools",
			Text:      "已思考并执行 1 项操作",
			Content:   "已思考并执行 1 项操作",
			ToolCount: 1,
			ToolDetails: []ToolDetailItem{
				{
					Name:      "webview_browser",
					Status:    "error",
					ErrorText: rawToolErr,
				},
			},
		},
	}

	cjkAllowed := map[string]bool{
		i18n.LangZh:     true,
		i18n.LangZhHant: true,
		i18n.LangJa:     true,
	}

	for _, lang := range i18n.AllLocales() {
		wantHint := i18n.CatFor(lang, "proxy.trajectory_l10n.hub_window_required_hint")
		if wantHint == "" || wantHint == "proxy.trajectory_l10n.hub_window_required_hint" {
			t.Fatalf("(%s) missing catalog hint", lang)
		}

		got := localizeTrajectoryMessagesForLang(orig, lang)
		if !strings.HasPrefix(got[0].Text, wantHint+"\n\n") || !strings.Contains(got[0].Text, rawErr) {
			t.Errorf("(%s) error bubble text = %q, want prefix %q + raw error", lang, got[0].Text, wantHint)
		}
		if got[0].Content != got[0].Text {
			t.Errorf("(%s) error bubble content mismatch: %q != %q", lang, got[0].Content, got[0].Text)
		}

		gotToolErr := got[1].ToolDetails[0].ErrorText
		if !strings.HasPrefix(gotToolErr, wantHint+"\n\n") || !strings.Contains(gotToolErr, rawToolErr) {
			t.Errorf("(%s) tool error text = %q, want prefix %q + raw error", lang, gotToolErr, wantHint)
		}

		gotTopErr := localizeErrorMessageForLang(rawErr, lang)
		if gotTopErr != got[0].Text {
			t.Errorf("(%s) localizeErrorMessageForLang = %q, want %q", lang, gotTopErr, got[0].Text)
		}

		if !cjkAllowed[lang] {
			if containsHan([]byte(wantHint)) {
				t.Errorf("(%s) hint leaked Han characters: %q", lang, wantHint)
			}
		}

		// Idempotency: re-running localization must not duplicate the hint.
		again := localizeTrajectoryMessagesForLang(got, lang)
		if again[0].Text != got[0].Text || again[1].ToolDetails[0].ErrorText != gotToolErr {
			t.Errorf("(%s) localization was not idempotent: err=%q tool=%q", lang, again[0].Text, again[1].ToolDetails[0].ErrorText)
		}
	}

	// Copy-on-write safety: original shared slices must never be mutated.
	if orig[0].Text != rawErr || orig[0].Content != rawErr {
		t.Fatalf("orig error item mutated in place: %+v", orig[0])
	}
	if orig[1].ToolDetails[0].ErrorText != rawToolErr {
		t.Fatalf("orig ToolDetails mutated in place: %+v", orig[1].ToolDetails[0])
	}

	// ParseTrajectoryDetails integration: both tool-step and error-message step get classified/localized end-to-end.
	var rawResp upstreamTrajectoryResp
	const rawJSON = `{
		"status": "CASCADE_RUN_STATUS_ERROR",
		"trajectory": {
			"steps": [
				{
					"type": "CORTEX_STEP_TYPE_GENERIC_TOOL",
					"status": "CORTEX_STEP_STATUS_ERROR",
					"generic": {
						"toolName": "webview_browser",
						"args": {"action": "open", "url": "https://example.com"}
					},
					"error": {
						"shortError": "conversation is not open in any Hub window; please open this conversation in a Hub window and try again"
					}
				},
				{
					"type": "CORTEX_STEP_TYPE_ERROR_MESSAGE",
					"status": "CORTEX_STEP_STATUS_ERROR",
					"errorMessage": {
						"shouldShowUser": true,
						"error": {
							"shortError": "Encountered error in step execution: conversation is not open in any Hub window; please open this conversation in a Hub window and try again"
						}
					}
				}
			]
		}
	}`
	if err := json.Unmarshal([]byte(rawJSON), &rawResp); err != nil {
		t.Fatalf("json.Unmarshal rawResp: %v", err)
	}
	p := &Proxy{}
	details := p.ParseTrajectoryDetails(&rawResp)
	if len(details.AllMessages) < 2 {
		t.Fatalf("expected tools + error messages from ParseTrajectoryDetails, got %+v", details.AllMessages)
	}
	errMsg := details.AllMessages[len(details.AllMessages)-1]
	if errMsg.Type != "error" || errMsg.ErrorKind != ErrKindHubWindowRequired {
		t.Fatalf("expected hub_window_required errorKind from ParseTrajectoryDetails, got %+v", errMsg)
	}
	zhLoc := localizeTrajectoryMessagesForLang(details.AllMessages, i18n.LangZh)
	zhHint := i18n.CatFor(i18n.LangZh, "proxy.trajectory_l10n.hub_window_required_hint")
	if !strings.HasPrefix(zhLoc[len(zhLoc)-1].Text, zhHint+"\n\n") {
		t.Fatalf("expected zh localized error bubble hint, got %q", zhLoc[len(zhLoc)-1].Text)
	}
	if len(zhLoc[0].ToolDetails) == 0 || !strings.HasPrefix(zhLoc[0].ToolDetails[0].ErrorText, zhHint+"\n\n") {
		t.Fatalf("expected zh localized tool detail ErrorText hint, got %+v", zhLoc[0].ToolDetails)
	}
	if !strings.HasPrefix(localizeErrorMessageForLang(details.ErrorMessage, i18n.LangZh), zhHint+"\n\n") {
		t.Fatalf("expected zh localized top-level ErrorMessage hint, got %q", localizeErrorMessageForLang(details.ErrorMessage, i18n.LangZh))
	}
}
