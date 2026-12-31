package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestLocalizeAPITextForLang_All20LocalesNoCJKLeak(t *testing.T) {
	allNonZh := []string{
		i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr, i18n.LangVi,
		i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe,
		i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl,
		i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}

	samples := []string{
		"电脑端收件箱已满",
		"该会话的工作区不是 Git 仓库",
		"PNG 图片已截断或不完整（缺少 IEND 结束标记），请重新上传",
		"主目录 (~)",
		"蜂群协作",
		"无效的请求体",
		"缺少 cascadeId",
		"插件安装失败",
		"插件安装成功",
		"请安装 Cockpit Tools,并在网关里用 mgy cockpit 进行配置,即可享受备用账号切换等功能",
		"当前通过中继连接，单文件上限 20MB（局域网直连最高支持 200MB）",
		"文件超过 20MB 上限",
		"一条消息最多附带 5 个文件",
		"附件不存在或已过期: att-123",
		"附件总大小超过 100MB",
		"git commit 超时（30s）",
		"git push 失败: rejected",
		"非法路径: ../etc/passwd",
		"查询会话工作区失败: 该会话没有关联的工作区（独立对话）",
		"browserUrlAllowlist 已达上限 (200)",
		"已成功安装插件 github，请继续执行。",
		"正在拉取仓库数据 (65%)…",
		"仓库已克隆至 /tmp/repo，但加入项目列表失败: 无效的工作区路径",
		"@worker-1 请汇报当前进展与卡点",
		"无效的 Native Memory scope 或路径",
		"删除 Native Memory 失败",
		"保存 Native Memory 失败",
		"未指定工作区路径",
		"路径不在允许的记忆与规则目录内",
		"拒绝写入非法或符号链接路径",
	}

	for _, s := range samples {
		if got := LocalizeAPITextForLang(i18n.LangZh, s); got != s {
			t.Fatalf("zh must stay unchanged: got %q, want %q", got, s)
		}
		for _, lang := range allNonZh {
			got := LocalizeAPITextForLang(lang, s)
			if got == "" {
				t.Fatalf("empty translation for lang=%s key=%q", lang, s)
			}
			if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(got) {
				t.Errorf("Han rune leaked for lang=%s key=%q -> %q", lang, s, got)
			}
		}
	}

	if got := LocalizeAPITextForLang(i18n.LangRu, "主目录 (~)"); got != "Домашняя папка (~)" {
		t.Fatalf("ru Home (~) = %q", got)
	}
	if got := LocalizeAPITextForLang(i18n.LangRu, "正在拉取仓库数据 (65%)…"); !strings.Contains(got, "65%") || containsHanRune(got) {
		t.Fatalf("ru clone progress = %q", got)
	}
}

func TestProxyServeHTTP_LocalizesErrorsByAcceptLanguage(t *testing.T) {
	p := &Proxy{}

	// PUT invalid JSON to /gateway/projects/clone/cancel with Accept-Language: ru
	req := httptest.NewRequest(http.MethodPost, "/gateway/projects/clone/cancel", bytes.NewBufferString("{bad"))
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	errText, _ := body["error"].(string)
	if errText != "Некорректное тело запроса" {
		t.Fatalf("ru error = %q, want %q", errText, "Некорректное тело запроса")
	}

	// Same endpoint with Accept-Language: zh-CN keeps Chinese
	reqZh := httptest.NewRequest(http.MethodPost, "/gateway/projects/clone/cancel", bytes.NewBufferString("{bad"))
	reqZh.Header.Set("Accept-Language", "zh-CN")
	recZh := httptest.NewRecorder()
	p.ServeHTTP(recZh, reqZh)
	var bodyZh map[string]any
	_ = json.Unmarshal(recZh.Body.Bytes(), &bodyZh)
	if bodyZh["error"] != "无效的请求体" {
		t.Fatalf("zh error = %v, want 无效的请求体", bodyZh["error"])
	}
}

func TestTrajectoryL10n_VoiceWorkMilestoneAndWorkflowApproval(t *testing.T) {
	msgs := []CascadeMessageItem{
		{
			ID:   "m1",
			Type: "user",
			Role: "user",
			VoiceChat: &VoiceChatItem{
				Lines: []VoiceChatLineItem{
					{Role: "user", Text: "hello"},
					{Role: "work", Text: "已执行 3 项操作 · 12s"},
					{Role: "work", Text: "后台处理 · 5s"},
				},
			},
		},
	}

	localized := localizeTrajectoryMessagesForLang(msgs, i18n.LangRu)
	if got := localized[0].VoiceChat.Lines[1].Text; got != "Выполнено 3 действия · 12s" {
		t.Fatalf("ru voice work tools = %q", got)
	}
	if got := localized[0].VoiceChat.Lines[2].Text; got != "Фоновая работа · 5s" {
		t.Fatalf("ru voice work bg = %q", got)
	}
	// Original backing slice must not be mutated
	if msgs[0].VoiceChat.Lines[1].Text != "已执行 3 项操作 · 12s" {
		t.Fatalf("original voice lines mutated: %q", msgs[0].VoiceChat.Lines[1].Text)
	}

	pi := &PendingInteraction{
		Type:        "workflow",
		Title:       "动态工作流执行申请",
		Description: "执行多智能体动态工作流编排脚本",
		WorkflowApproval: &WorkflowApprovalDetails{
			Description: "执行多智能体动态工作流编排脚本",
		},
		Options: []InteractionOption{
			{ID: "1", Text: "允许执行", Scope: 1},
			{ID: "2", Text: "拒绝", IsDeny: true},
		},
	}
	locPI := LocalizePendingInteractionForLang(pi, i18n.LangRu)
	if locPI.Title != "Одобрение запуска динамического воркфлоу" {
		t.Fatalf("ru workflow approval title = %q", locPI.Title)
	}
	if locPI.Description != "Запустить сценарий оркестрации мультиагентного воркфлоу" {
		t.Fatalf("ru workflow approval desc = %q", locPI.Description)
	}
	if locPI.WorkflowApproval.Description != locPI.Description {
		t.Fatalf("ru workflow approval nested desc = %q", locPI.WorkflowApproval.Description)
	}
	if locPI.Options[0].Text != "Разрешить выполнение" || locPI.Options[1].Text != "Отклонить" {
		t.Fatalf("ru workflow approval options = %+v", locPI.Options)
	}
	// Original must remain untouched
	if pi.Title != "动态工作流执行申请" || pi.Options[0].Text != "允许执行" {
		t.Fatalf("original PendingInteraction mutated: %+v", pi)
	}
}

func TestAttachmentHeader_All20LocalesAndBackwardCompatParsing(t *testing.T) {
	allNonZh := []string{
		i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr, i18n.LangVi,
		i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe,
		i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl,
		i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}

	if got := attachmentHeaderForLang(""); got != attachmentHeader {
		t.Fatalf("empty lang should preserve canonical header, got %q", got)
	}
	if got := attachmentHeaderForLang(i18n.LangZh); got != attachmentHeader {
		t.Fatalf("zh should preserve canonical header, got %q", got)
	}

	for _, lang := range allNonZh {
		hdr := attachmentHeaderForLang(lang)
		if !strings.HasPrefix(hdr, "📎 ") {
			t.Fatalf("lang=%s header missing 📎 prefix: %q", lang, hdr)
		}
		if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(hdr) {
			t.Errorf("Han rune leaked in attachmentHeader for lang=%s: %q", lang, hdr)
		}

		sample := "Please check\n\n" + hdr + "\n- /tmp/0123456789abcdef-Запись_20261217.m4a (m4a, 42 KB)"
		if !hasAttachmentHeader(sample) {
			t.Errorf("hasAttachmentHeader failed for lang=%s", lang)
		}
		ids := extractAttachmentIDsFromText(sample)
		if len(ids) != 1 || ids[0] != "0123456789abcdef" {
			t.Errorf("extractAttachmentIDsFromText(%s) = %v, want [0123456789abcdef]", lang, ids)
		}
		body, attLines := splitAttachmentBlockFromText(sample)
		if body != "Please check" || len(attLines) != 1 {
			t.Errorf("splitAttachmentBlockFromText(%s) = (%q, %v)", lang, body, attLines)
		}
		outBody, outFiles := splitAttachmentBlock(sample)
		if outBody != "Please check" || len(outFiles) != 1 || outFiles[0] != "0123456789abcdef-Запись_20261217.m4a" {
			t.Errorf("splitAttachmentBlock(%s) = (%q, %v)", lang, outBody, outFiles)
		}
	}

	// Structural fallback should also parse any future/custom localized header line
	future := "Check this\n\n📎 Priponke (naloženo lokalno):\n- /tmp/fedcba9876543210-voice.m4a (m4a, 18 KB)"
	if !hasAttachmentHeader(future) {
		t.Fatalf("structural fallback did not detect future localized header")
	}
	if ids := extractAttachmentIDsFromText(future); len(ids) != 1 || ids[0] != "fedcba9876543210" {
		t.Fatalf("structural fallback extractAttachmentIDsFromText = %v", ids)
	}
	if body, files := splitAttachmentBlock(future); body != "Check this" || len(files) != 1 {
		t.Fatalf("structural fallback splitAttachmentBlock = (%q, %v)", body, files)
	}

	// Merged queue dispatch should emit localized header matching entry UILang
	merged, _ := buildMergedDispatchPayload([]managedQueueEntry{
		{
			ID:     "q1",
			UILang: i18n.LangRu,
			Text:   "Первый\n\n" + attachmentHeader + "\n- /tmp/a.m4a (m4a, 10 KB)",
			Payload: map[string]interface{}{
				"items": []interface{}{map[string]interface{}{"text": "Первый\n\n" + attachmentHeader + "\n- /tmp/a.m4a (m4a, 10 KB)"}},
			},
		},
		{
			ID:     "q2",
			UILang: i18n.LangRu,
			Text:   "Второй\n\n" + attachmentHeaderForLang(i18n.LangRu) + "\n- /tmp/b.m4a (m4a, 12 KB)",
			Payload: map[string]interface{}{
				"items": []interface{}{map[string]interface{}{"text": "Второй\n\n" + attachmentHeaderForLang(i18n.LangRu) + "\n- /tmp/b.m4a (m4a, 12 KB)"}},
			},
		},
	})
	mergedText, _ := merged["text"].(string)
	if !strings.Contains(mergedText, attachmentHeaderForLang(i18n.LangRu)) || strings.Contains(mergedText, attachmentHeader) {
		t.Fatalf("merged queue text should use Russian header only, got: %q", mergedText)
	}
}

func TestTrajectoryL10n_OutlineRetryUploadedDurationAndUntitled_All20Locales(t *testing.T) {
	allNonZh := []string{
		i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr, i18n.LangVi,
		i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe,
		i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl,
		i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}

	outline := []TurnOutlineItem{
		{TurnIndex: 1, PromptSummary: "会话开场与初始化"},
		{TurnIndex: 2, PromptSummary: "用户消息"},
		{TurnIndex: 3, PromptSummary: "[附件: voice.m4a]"},
		{TurnIndex: 4, PromptSummary: "[附件: voice.m4a 等 3 个文件]"},
		{TurnIndex: 5, PromptSummary: "[包含 2 张图片]"},
	}
	msgs := []CascadeMessageItem{
		{
			ID:           "e1",
			Type:         "error",
			AttemptCount: 2,
			Text:         "API error (attempt 2/9 · 已重试 2 次): timeout",
			Content:      "API error (attempt 2/9 · 已重试 2 次): timeout",
		},
		{
			ID:           "e2",
			Type:         "error",
			AttemptCount: 3,
			Text:         "network failed (已重试 3 次)",
			Content:      "network failed (已重试 3 次)",
		},
		{
			ID:      "u1",
			Type:    "user",
			Role:    "user",
			Text:    "用户保留文案, 已上传)\n\n" + attachmentHeader + "\n- /tmp/clip.m4a (m4a, 已上传)",
			Content: "用户保留文案, 已上传)\n\n" + attachmentHeader + "\n- /tmp/clip.m4a (m4a, 已上传)",
		},
	}

	for _, lang := range allNonZh {
		locOut := localizeTurnOutlineForLang(outline, lang)
		for idx, item := range locOut {
			if item.PromptSummary == "" {
				t.Fatalf("empty outline summary lang=%s idx=%d", lang, idx)
			}
			if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(item.PromptSummary) {
				t.Errorf("Han rune leaked in outline lang=%s idx=%d: %q", lang, idx, item.PromptSummary)
			}
		}

		locMsgs := localizeTrajectoryMessagesForLang(msgs, lang)
		if lang != i18n.LangZhHant && lang != i18n.LangJa {
			if containsHanRune(locMsgs[0].Text) || containsHanRune(locMsgs[1].Text) {
				t.Errorf("Han rune leaked in retry error lang=%s: %q / %q", lang, locMsgs[0].Text, locMsgs[1].Text)
			}
		}
		// User prose before attachment header must remain untouched, while attachment tail ", 已上传)" is localized
		if !strings.HasPrefix(locMsgs[2].Text, "用户保留文案, 已上传)\n\n") {
			t.Errorf("user prose corrupted for lang=%s: %q", lang, locMsgs[2].Text)
		}
		if strings.HasSuffix(locMsgs[2].Text, ", 已上传)") {
			t.Errorf("attachment tail fallback not localized for lang=%s: %q", lang, locMsgs[2].Text)
		}

		for _, dur := range []string{"0秒", "45秒", "3分15秒", "1小时2分"} {
			gotDur := localizeDurationTextForLang(dur, lang)
			if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(gotDur) {
				t.Errorf("Han rune leaked in duration lang=%s raw=%q -> %q", lang, dur, gotDur)
			}
		}

		gotUntitled := localizeUntitledSessionForLang(lang)
		if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(gotUntitled) {
			t.Errorf("Han rune leaked in untitled session lang=%s: %q", lang, gotUntitled)
		}
	}

	// Copy-on-write safety check: original slices untouched
	if outline[2].PromptSummary != "[附件: voice.m4a]" {
		t.Fatalf("original outline mutated: %q", outline[2].PromptSummary)
	}
	if msgs[0].Text != "API error (attempt 2/9 · 已重试 2 次): timeout" {
		t.Fatalf("original error msg mutated: %q", msgs[0].Text)
	}
}

func TestDirectProxyHandlers_LocalizeErrorsWithoutServeHTTP(t *testing.T) {
	t.Setenv("MGY_INBOX_DIR", t.TempDir())
	p := &Proxy{}
	allNonZh := []string{
		i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr, i18n.LangVi,
		i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe,
		i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl,
		i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}

	// Direct mux invocation (bypassing Proxy.ServeHTTP) must still localize empty_file errors.
	for _, lang := range allNonZh {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", nil)
		req.Header.Set("X-File-Name", "empty.txt")
		req.Header.Set("Accept-Language", lang)
		rec := httptest.NewRecorder()
		p.HandleAttachmentUpload(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("lang=%s status = %d, want 400: %s", lang, rec.Code, rec.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("lang=%s decode: %v", lang, err)
		}
		msg := body["message"]
		if msg == "" || msg == "文件为空" {
			t.Fatalf("lang=%s empty_file message not localized: %q", lang, msg)
		}
		if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(msg) {
			t.Errorf("lang=%s empty_file leaked Han rune: %q", lang, msg)
		}
	}

	// Direct mux invocation with corrupt PNG bytes must localize validateUploadedImageFile error.
	badPNGReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader([]byte("not-a-valid-png-header")))
	badPNGReq.Header.Set("X-File-Name", "broken.png")
	badPNGReq.Header.Set("Accept-Language", "ru-RU")
	badPNGRec := httptest.NewRecorder()
	p.HandleAttachmentUpload(badPNGRec, badPNGReq)
	if badPNGRec.Code != http.StatusBadRequest {
		t.Fatalf("corrupt png status = %d, want 400: %s", badPNGRec.Code, badPNGRec.Body.String())
	}
	var badPNGBody map[string]string
	if err := json.Unmarshal(badPNGRec.Body.Bytes(), &badPNGBody); err != nil {
		t.Fatalf("decode corrupt png body: %v", err)
	}
	if badPNGBody["message"] == "" || containsHanRune(badPNGBody["message"]) {
		t.Fatalf("corrupt png ru error leaked Han or empty: %q", badPNGBody["message"])
	}

	// Invalid per-conversation permission mode must interpolate rawTarget in all 20 locales (including ar, uk, he).
	const badMode = "bogus_mode_xyz"
	for _, lang := range append([]string{i18n.LangZh}, allNonZh...) {
		req := httptest.NewRequest(http.MethodPost, "/gateway/cascade/permissions", bytes.NewBufferString(`{"cascadeId":"abc12345","mode":"`+badMode+`"}`))
		req.Header.Set("Accept-Language", lang)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("lang=%s status = %d, want 400: %s", lang, rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("lang=%s decode: %v", lang, err)
		}
		errMsg, _ := body["error"].(string)
		if !strings.Contains(errMsg, badMode) {
			t.Errorf("lang=%s invalid permission mode missing rawTarget %q: %q", lang, badMode, errMsg)
		}
		if lang != i18n.LangZh && lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(errMsg) {
			t.Errorf("lang=%s invalid permission mode leaked Han rune: %q", lang, errMsg)
		}
	}
}

func TestTrajectoryL10n_TopLevelWriteInAndErrorMessage_All20Locales(t *testing.T) {
	allNonZh := []string{
		i18n.LangZhHant, i18n.LangEn, i18n.LangJa, i18n.LangTr, i18n.LangVi,
		i18n.LangKo, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe,
		i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl,
		i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs,
	}

	origPI := &PendingInteraction{
		Type:               "ask_user",
		Title:              "需要你的输入",
		WriteInLabel:       "填写 target_branch",
		WriteInPlaceholder: "输入 target_branch...",
		Questions: []InteractionQuestion{
			{
				Question:           "Branch?",
				WriteInLabel:       "填写 target_branch",
				WriteInPlaceholder: "输入 target_branch...",
			},
		},
	}

	const rawErr = "API error (attempt 2/9 · 已重试 2 次): timeout"
	for _, lang := range allNonZh {
		locPI := LocalizePendingInteractionForLang(origPI, lang)
		if locPI.WriteInLabel == "" || !strings.Contains(locPI.WriteInLabel, "target_branch") {
			t.Errorf("lang=%s top-level WriteInLabel invalid: %q", lang, locPI.WriteInLabel)
		}
		if locPI.WriteInPlaceholder == "" || !strings.Contains(locPI.WriteInPlaceholder, "target_branch") {
			t.Errorf("lang=%s top-level WriteInPlaceholder invalid: %q", lang, locPI.WriteInPlaceholder)
		}
		if lang != i18n.LangZhHant && lang != i18n.LangJa {
			if containsHanRune(locPI.WriteInLabel) || containsHanRune(locPI.WriteInPlaceholder) {
				t.Errorf("lang=%s top-level WriteIn leaked Han: label=%q placeholder=%q", lang, locPI.WriteInLabel, locPI.WriteInPlaceholder)
			}
		}

		locErr := localizeErrorRetryTextForLang(i18n.ResolveLang(lang), rawErr)
		if lang != i18n.LangZhHant && lang != i18n.LangJa && containsHanRune(locErr) {
			t.Errorf("lang=%s top-level ErrorMessage leaked Han: %q", lang, locErr)
		}
	}

	if origPI.WriteInLabel != "填写 target_branch" || origPI.WriteInPlaceholder != "输入 target_branch..." {
		t.Fatalf("original PendingInteraction WriteIn fields mutated: %+v", origPI)
	}
}
