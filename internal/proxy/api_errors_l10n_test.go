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
		"查询会话工作区失败: 该会话没有关联的工作区（纯对话）",
		"browserUrlAllowlist 已达上限 (200)",
		"已成功安装插件 github，请继续执行。",
		"正在拉取仓库数据 (65%)…",
		"仓库已克隆至 /tmp/repo，但加入项目列表失败: 无效的工作区路径",
		"@worker-1 请汇报当前进展与卡点",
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
