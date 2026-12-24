package proxy

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"antigravity-mobile/internal/i18n"
)

func slavicPlural(n int, one, few, many string) string {
	if n < 0 {
		n = -n
	}
	mod100 := n % 100
	mod10 := n % 10
	if mod100 >= 11 && mod100 <= 14 {
		return many
	}
	if mod10 == 1 {
		return one
	}
	if mod10 >= 2 && mod10 <= 4 {
		return few
	}
	return many
}

func polishPlural(n int, one, few, many string) string {
	if n < 0 {
		n = -n
	}
	if n == 1 {
		return one
	}
	mod100 := n % 100
	mod10 := n % 10
	if mod100 >= 12 && mod100 <= 14 {
		return many
	}
	if mod10 >= 2 && mod10 <= 4 {
		return few
	}
	return many
}

func arabicPlural(n int, zero, one, two, few, many, other string) string {
	if n < 0 {
		n = -n
	}
	switch {
	case n == 0:
		return zero
	case n == 1:
		return one
	case n == 2:
		return two
	}
	mod100 := n % 100
	if mod100 >= 3 && mod100 <= 10 {
		return few
	}
	if mod100 >= 11 && mod100 <= 99 {
		return many
	}
	return other
}

// formatToolsMessageTextForLang formats the synthetic tools-batch summary text for the given UI language.
func formatToolsMessageTextForLang(lang string, toolCount int) string {
	resolved := i18n.ResolveLang(lang)
	if toolCount <= 0 {
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.thought_deeply")
	}

	switch resolved {
	case i18n.LangZh:
		return fmt.Sprintf("已思考并执行 %d 项操作", toolCount)
	case i18n.LangZhHant:
		return fmt.Sprintf("已思考並執行 %d 項操作", toolCount)
	case i18n.LangJa:
		return fmt.Sprintf("思考し %d 件の操作を実行", toolCount)
	case i18n.LangTr:
		return fmt.Sprintf("Düşündü ve %d işlem yürüttü", toolCount)
	case i18n.LangVi:
		return fmt.Sprintf("Đã suy nghĩ và thực hiện %d thao tác", toolCount)
	case i18n.LangKo:
		return fmt.Sprintf("추론 후 작업 %d개 실행", toolCount)
	case i18n.LangPtBR:
		if toolCount == 1 {
			return "Pensou e executou 1 ação"
		}
		return fmt.Sprintf("Pensou e executou %d ações", toolCount)
	case i18n.LangRu:
		return fmt.Sprintf("Обдумано и выполнено %d %s", toolCount, slavicPlural(toolCount, "действие", "действия", "действий"))
	case i18n.LangEs:
		if toolCount == 1 {
			return "Razonó y ejecutó 1 acción"
		}
		return fmt.Sprintf("Razonó y ejecutó %d acciones", toolCount)
	case i18n.LangDe:
		if toolCount == 1 {
			return "Nachgedacht & 1 Aktion ausgeführt"
		}
		return fmt.Sprintf("Nachgedacht & %d Aktionen ausgeführt", toolCount)
	case i18n.LangFr:
		if toolCount == 1 {
			return "A réfléchi et exécuté 1 action"
		}
		return fmt.Sprintf("A réfléchi et exécuté %d actions", toolCount)
	case i18n.LangId:
		return fmt.Sprintf("Berpikir dan menjalankan %d tindakan", toolCount)
	case i18n.LangTh:
		return fmt.Sprintf("คิดวิเคราะห์และดำเนินการ %d รายการแล้ว", toolCount)
	case i18n.LangIt:
		if toolCount == 1 {
			return "Ragionato ed eseguita 1 azione"
		}
		return fmt.Sprintf("Ragionato ed eseguite %d azioni", toolCount)
	case i18n.LangPl:
		return fmt.Sprintf("Przemyślano i wykonano %d %s", toolCount, polishPlural(toolCount, "akcję", "akcje", "akcji"))
	case i18n.LangAr:
		return fmt.Sprintf("تم التفكير وتنفيذ %d %s", toolCount, arabicPlural(toolCount, "إجراءات", "إجراء", "إجراءين", "إجراءات", "إجراءً", "إجراء"))
	case i18n.LangUk:
		return fmt.Sprintf("Проаналізовано й виконано %d %s", toolCount, slavicPlural(toolCount, "дію", "дії", "дій"))
	case i18n.LangHe:
		if toolCount == 1 {
			return "חשב וביצע פעולה 1"
		}
		return fmt.Sprintf("חשב וביצע %d פעולות", toolCount)
	case i18n.LangMs:
		return fmt.Sprintf("Berfikir dan menjalankan %d tindakan", toolCount)
	default:
		if toolCount == 1 {
			return "Thought and ran 1 action"
		}
		return fmt.Sprintf("Thought and ran %d actions", toolCount)
	}
}

func formatWorkflowFallbackTextForLang(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "proxy.trajectory_l10n.dynamic_workflow_task")
}

func isSyntheticChineseToolsText(text string) bool {
	return text == "💭 已深度思考" || strings.HasPrefix(text, "已思考并执行 ")
}

var (
	reVoiceWorkToolsAndDur = regexp.MustCompile(`^已执行 (\d+) 项操作 · (\d+)s$`)
	reVoiceWorkToolsOnly   = regexp.MustCompile(`^已执行 (\d+) 项操作$`)
	reVoiceWorkDurOnly     = regexp.MustCompile(`^后台处理 · (\d+)s$`)
)

func formatVoiceWorkToolsForLang(resolved string, toolCount int) string {
	switch resolved {
	case i18n.LangZh:
		return fmt.Sprintf("已执行 %d 项操作", toolCount)
	case i18n.LangZhHant:
		return fmt.Sprintf("已執行 %d 項操作", toolCount)
	case i18n.LangJa:
		return fmt.Sprintf("%d 件の操作を実行", toolCount)
	case i18n.LangTr:
		return fmt.Sprintf("%d işlem yürütüldü", toolCount)
	case i18n.LangVi:
		return fmt.Sprintf("Đã thực hiện %d thao tác", toolCount)
	case i18n.LangKo:
		return fmt.Sprintf("작업 %d개 실행", toolCount)
	case i18n.LangPtBR:
		if toolCount == 1 {
			return "1 ação executada"
		}
		return fmt.Sprintf("%d ações executadas", toolCount)
	case i18n.LangRu:
		return fmt.Sprintf("Выполнено %d %s", toolCount, slavicPlural(toolCount, "действие", "действия", "действий"))
	case i18n.LangEs:
		if toolCount == 1 {
			return "1 acción ejecutada"
		}
		return fmt.Sprintf("%d acciones ejecutadas", toolCount)
	case i18n.LangDe:
		if toolCount == 1 {
			return "1 Aktion ausgeführt"
		}
		return fmt.Sprintf("%d Aktionen ausgeführt", toolCount)
	case i18n.LangFr:
		if toolCount == 1 {
			return "1 action exécutée"
		}
		return fmt.Sprintf("%d actions exécutées", toolCount)
	case i18n.LangId:
		return fmt.Sprintf("%d tindakan dijalankan", toolCount)
	case i18n.LangTh:
		return fmt.Sprintf("ดำเนินการแล้ว %d รายการ", toolCount)
	case i18n.LangIt:
		if toolCount == 1 {
			return "1 azione eseguita"
		}
		return fmt.Sprintf("%d azioni eseguite", toolCount)
	case i18n.LangPl:
		return fmt.Sprintf("Wykonano %d %s", toolCount, polishPlural(toolCount, "akcję", "akcje", "akcji"))
	case i18n.LangAr:
		return fmt.Sprintf("تم تنفيذ %d %s", toolCount, arabicPlural(toolCount, "إجراءات", "إجراء", "إجراءين", "إجراءات", "إجراءً", "إجراء"))
	case i18n.LangUk:
		return fmt.Sprintf("Виконано %d %s", toolCount, slavicPlural(toolCount, "дію", "дії", "дій"))
	case i18n.LangHe:
		if toolCount == 1 {
			return "בוצעה פעולה 1"
		}
		return fmt.Sprintf("בוצעו %d פעולות", toolCount)
	case i18n.LangMs:
		return fmt.Sprintf("%d tindakan dijalankan", toolCount)
	default:
		if toolCount == 1 {
			return "Ran 1 action"
		}
		return fmt.Sprintf("Ran %d actions", toolCount)
	}
}

func localizeVoiceWorkMilestoneForLang(resolved, text string) string {
	if resolved == i18n.LangZh || text == "" {
		return text
	}
	if m := reVoiceWorkToolsAndDur.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		return fmt.Sprintf("%s · %ss", formatVoiceWorkToolsForLang(resolved, n), m[2])
	}
	if m := reVoiceWorkToolsOnly.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		return formatVoiceWorkToolsForLang(resolved, n)
	}
	if m := reVoiceWorkDurOnly.FindStringSubmatch(text); m != nil {
		bg := i18n.CatFor(resolved, "proxy.trajectory_l10n.background_work")
		return fmt.Sprintf("%s · %ss", bg, m[1])
	}
	return text
}

// localizeTrajectoryMessagesForLang returns a copy-on-write slice of messages with synthetic
// gateway-generated Chinese fallback strings ("💭 已深度思考", "已思考并执行 %d 项操作",
// "动态工作流任务") localized for lang, and enriches known upstream-English actionable errors
// (such as Antigravity's built-in browser Hub-window requirement) for all 20 locales including zh.
// It never mutates the input backing array (which may be shared across requests via TrajectoryCache).
func localizeTrajectoryMessagesForLang(msgs []CascadeMessageItem, lang string) []CascadeMessageItem {
	if len(msgs) == 0 {
		return msgs
	}
	resolved := i18n.ResolveLang(lang)

	var out []CascadeMessageItem
	ensureCopy := func() {
		if out == nil {
			out = make([]CascadeMessageItem, len(msgs))
			copy(out, msgs)
		}
	}

	for i := range msgs {
		m := &msgs[i]
		switch m.Type {
		case "tools":
			if resolved != i18n.LangZh && (isSyntheticChineseToolsText(m.Text) || isSyntheticChineseToolsText(m.Content)) {
				localized := formatToolsMessageTextForLang(resolved, m.ToolCount)
				if m.Text != localized || m.Content != localized {
					ensureCopy()
					out[i].Text = localized
					out[i].Content = localized
				}
			}
			if len(m.ToolDetails) > 0 {
				var tdCopy []ToolDetailItem
				for j := range m.ToolDetails {
					errText := m.ToolDetails[j].ErrorText
					if !isHubWindowRequiredError(errText) {
						continue
					}
					enriched := enrichHubWindowRequiredErrorForLang(resolved, errText)
					if enriched == errText {
						continue
					}
					if tdCopy == nil {
						tdCopy = make([]ToolDetailItem, len(m.ToolDetails))
						copy(tdCopy, m.ToolDetails)
					}
					tdCopy[j].ErrorText = enriched
				}
				if tdCopy != nil {
					ensureCopy()
					out[i].ToolDetails = tdCopy
				}
			}
		case "workflow":
			if resolved == i18n.LangZh || (m.Text != "动态工作流任务" && m.Content != "动态工作流任务") {
				continue
			}
			localized := formatWorkflowFallbackTextForLang(resolved)
			if m.Text == localized && m.Content == localized {
				continue
			}
			ensureCopy()
			if out[i].Text == "动态工作流任务" {
				out[i].Text = localized
			}
			if out[i].Content == "动态工作流任务" {
				out[i].Content = localized
			}
		case "error":
			locText := localizeErrorMessageForLang(m.Text, resolved)
			locContent := locText
			if m.Content != m.Text {
				locContent = localizeErrorMessageForLang(m.Content, resolved)
			}
			if locText != m.Text || locContent != m.Content {
				ensureCopy()
				out[i].Text = locText
				out[i].Content = locContent
			}
		case "user":
			if resolved == i18n.LangZh {
				continue
			}
			locText := localizeAttachmentUploadedFallbackForLang(resolved, m.Text)
			locContent := localizeAttachmentUploadedFallbackForLang(resolved, m.Content)
			if locText != m.Text || locContent != m.Content {
				ensureCopy()
				out[i].Text = locText
				out[i].Content = locContent
			}
		}

		// Also catch retry suffixes on any message carrying AttemptCount > 0.
		if m.AttemptCount > 0 && m.Type != "error" {
			cur := m
			if out != nil {
				cur = &out[i]
			}
			locText := localizeErrorRetryTextForLang(resolved, cur.Text)
			locContent := localizeErrorRetryTextForLang(resolved, cur.Content)
			if locText != cur.Text || locContent != cur.Content {
				ensureCopy()
				out[i].Text = locText
				out[i].Content = locContent
			}
		}

		// Localize synthetic Chinese work-milestone dividers inside VoiceChat bubbles (copy-on-write).
		if m.VoiceChat != nil && len(m.VoiceChat.Lines) > 0 {
			var linesCopy []VoiceChatLineItem
			for j := range m.VoiceChat.Lines {
				ln := &m.VoiceChat.Lines[j]
				if ln.Role != "work" {
					continue
				}
				loc := localizeVoiceWorkMilestoneForLang(resolved, ln.Text)
				if loc == ln.Text {
					continue
				}
				if linesCopy == nil {
					linesCopy = make([]VoiceChatLineItem, len(m.VoiceChat.Lines))
					copy(linesCopy, m.VoiceChat.Lines)
				}
				linesCopy[j].Text = loc
			}
			if linesCopy != nil {
				ensureCopy()
				vcCopy := *m.VoiceChat
				vcCopy.Lines = linesCopy
				out[i].VoiceChat = &vcCopy
			}
		}
	}

	if out != nil {
		return out
	}
	return msgs
}

// LocalizePendingInteractionForLang returns a copy-on-write PendingInteraction whose synthetic
// Chinese fallback Title strings (if any) are localized for lang.
func LocalizePendingInteractionForLang(pi *PendingInteraction, lang string) *PendingInteraction {
	if pi == nil {
		return nil
	}
	resolved := i18n.ResolveLang(lang)
	if resolved == i18n.LangZh {
		return pi
	}

	var localizedTitle string
	switch {
	case pi.Title == "动态工作流执行申请":
		localizedTitle = i18n.CatFor(resolved, "proxy.trajectory_l10n.dynamic_workflow_execution_approval")
	case pi.Title == "MCP 补充信息输入":
		localizedTitle = i18n.CatFor(resolved, "proxy.trajectory_l10n.mcp_additional_input")
	case strings.HasPrefix(pi.Title, "MCP 补充信息 (") && strings.HasSuffix(pi.Title, ")"):
		srv := strings.TrimSuffix(strings.TrimPrefix(pi.Title, "MCP 补充信息 ("), ")")
		localizedTitle = i18n.CatKVFor(resolved, "proxy.trajectory_l10n.mcp_additional_input_p1", "p1", srv)
	case pi.Title == "操作审批确认":
		localizedTitle = i18n.CatFor(resolved, "proxy.trajectory_l10n.action_approval_required")
	case pi.Title == "浏览器文件下载审批":
		localizedTitle = i18n.CatFor(resolved, "proxy.trajectory_l10n.browser_file_download_approval")
	case pi.Title == "MCP 工具调用确认":
		localizedTitle = i18n.CatFor(resolved, "proxy.trajectory_l10n.mcp_tool_call_approval")
	case strings.HasPrefix(pi.Title, "MCP 工具调用确认："):
		mcpLabel := strings.TrimPrefix(pi.Title, "MCP 工具调用确认：")
		localizedTitle = i18n.CatKVFor(resolved, "proxy.trajectory_l10n.mcp_tool_call_approval_p1", "p1", mcpLabel)
	case pi.PermissionGrant != nil && (strings.HasPrefix(pi.Title, "Git 权限申请：") || strings.HasPrefix(pi.Title, "GitHub 权限申请：") || strings.HasPrefix(pi.Title, "安全权限申请：")):
		pg := pi.PermissionGrant
		switch pg.Binary {
		case "git":
			if pg.Branch != "" {
				localizedTitle = i18n.CatfFor(resolved, "proxy.trajectory_l10n.git_permission_allow_s_on_branch_s", argOrderForGitBranch(resolved, pg.Branch, pg.Action)...)
			} else {
				localizedTitle = i18n.CatKVFor(resolved, "proxy.trajectory_l10n.git_permission_allow_p1", "p1", pg.Action)
			}
		case "gh":
			repoStr := pg.Repo
			if pg.Org != "" && pg.Repo != "" {
				repoStr = pg.Org + "/" + pg.Repo
			}
			if repoStr != "" {
				localizedTitle = i18n.CatfFor(resolved, "proxy.trajectory_l10n.github_permission_allow_s_on_s", argOrderForGitBranch(resolved, repoStr, pg.Action)...)
			} else {
				localizedTitle = i18n.CatKVFor(resolved, "proxy.trajectory_l10n.github_permission_allow_p1", "p1", pg.Action)
			}
		default:
			localizedTitle = i18n.CatKVFor(resolved, "proxy.trajectory_l10n.security_permission_p1_p2", "p1", pi.Action, "p2", pi.Target)
		}
	}

	cp := *pi
	changed := false
	if localizedTitle != "" && localizedTitle != pi.Title {
		cp.Title = localizedTitle
		changed = true
	}

	const wfDefaultDesc = "执行多智能体动态工作流编排脚本"
	if pi.Description == wfDefaultDesc || (pi.WorkflowApproval != nil && pi.WorkflowApproval.Description == wfDefaultDesc) {
		locWfDesc := i18n.T20For(resolved,
			wfDefaultDesc, "執行多智能體動態工作流程編排腳本", "Run multi-agent dynamic workflow orchestration script", "マルチエージェント動的ワークフローオーケストレーションを実行",
			"Çoklu ajan dinamik iş akışı orkestrasyon betiğini çalıştır", "Chạy tập lệnh điều phối quy trình đa tác tử động", "멀티 에이전트 동적 워크플로 오케스트레이션 스크립트 실행",
			"Executar script de orquestração de fluxo dinâmico multiagente", "Запустить сценарий оркестрации мультиагентного воркфлоу", "Ejecutar script de orquestación de flujo dinámico multiagente",
			"Multi-Agent-Workflow-Orchestrierungsskript ausführen", "Exécuter le script d'orchestration multi-agents", "Jalankan skrip orkestrasi alur kerja dinamis multi-agen",
			"รันสคริปต์ควบคุมเวิร์กโฟลว์แบบไดนามิกหลายเอเจนต์", "Esegui script di orchestrazione workflow dinamico multi-agente", "Uruchom skrypt orkiestracji wieloagentowego przepływu pracy",
			"تشغيل سكربت تنسيق سير العمل الديناميكي متعدد الوكلاء", "Запустити скрипт оркестрації мультиагентного робочого процесу", "הרץ סקריפט תזמור תהליך עבודה דינמי רב-סוכנים",
			"Jalankan skrip orkestrasi aliran kerja dinamik pelbagai ejen",
		)
		if pi.Description == wfDefaultDesc {
			cp.Description = locWfDesc
			changed = true
		}
		if pi.WorkflowApproval != nil && pi.WorkflowApproval.Description == wfDefaultDesc {
			waCopy := *pi.WorkflowApproval
			waCopy.Description = locWfDesc
			cp.WorkflowApproval = &waCopy
			changed = true
		}
	}

	if len(pi.Options) > 0 {
		var optsCopy []InteractionOption
		for i := range pi.Options {
			loc := localizeInteractionOptionText(resolved, pi.Options[i].Text)
			if loc != pi.Options[i].Text {
				if optsCopy == nil {
					optsCopy = make([]InteractionOption, len(pi.Options))
					copy(optsCopy, pi.Options)
				}
				optsCopy[i].Text = loc
			}
		}
		if optsCopy != nil {
			cp.Options = optsCopy
			changed = true
		}
	}

	if locLbl := localizeWriteInFieldText(resolved, pi.WriteInLabel); locLbl != pi.WriteInLabel {
		cp.WriteInLabel = locLbl
		changed = true
	}
	if locPh := localizeWriteInFieldText(resolved, pi.WriteInPlaceholder); locPh != pi.WriteInPlaceholder {
		cp.WriteInPlaceholder = locPh
		changed = true
	}

	if len(pi.Questions) > 0 {
		var qCopy []InteractionQuestion
		for i := range pi.Questions {
			q := pi.Questions[i]
			qChanged := false
			if len(q.Options) > 0 {
				var qOpts []InteractionOption
				for j := range q.Options {
					loc := localizeInteractionOptionText(resolved, q.Options[j].Text)
					if loc != q.Options[j].Text {
						if qOpts == nil {
							qOpts = make([]InteractionOption, len(q.Options))
							copy(qOpts, q.Options)
						}
						qOpts[j].Text = loc
					}
				}
				if qOpts != nil {
					q.Options = qOpts
					qChanged = true
				}
			}
			if locLbl := localizeWriteInFieldText(resolved, q.WriteInLabel); locLbl != q.WriteInLabel {
				q.WriteInLabel = locLbl
				qChanged = true
			}
			if locPh := localizeWriteInFieldText(resolved, q.WriteInPlaceholder); locPh != q.WriteInPlaceholder {
				q.WriteInPlaceholder = locPh
				qChanged = true
			}
			if qChanged {
				if qCopy == nil {
					qCopy = make([]InteractionQuestion, len(pi.Questions))
					copy(qCopy, pi.Questions)
				}
				qCopy[i] = q
			}
		}
		if qCopy != nil {
			cp.Questions = qCopy
			changed = true
		}
	}

	if !changed {
		return pi
	}
	return &cp
}

func localizeInteractionOptionText(resolved, text string) string {
	switch text {
	case "允许 (Allow)":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.allow")
	case "拒绝 (Deny)":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.deny")
	case "允许执行":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.allow_8f65d8")
	case "拒绝":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.deny_d3942a")
	case "确认继续":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.confirm_continue")
	case "取消":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.cancel")
	case "是 (True)":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.yes_true")
	case "否 (False)":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.no_false")
	default:
		return text
	}
}

func localizeWriteInFieldText(resolved, text string) string {
	if strings.HasPrefix(text, "填写 ") {
		field := strings.TrimPrefix(text, "填写 ")
		return i18n.CatKVFor(resolved, "proxy.trajectory_l10n.fill_p1", "p1", field)
	}
	if strings.HasPrefix(text, "输入 ") && strings.HasSuffix(text, "...") {
		field := strings.TrimSuffix(strings.TrimPrefix(text, "输入 "), "...")
		return i18n.CatKVFor(resolved, "proxy.trajectory_l10n.enter_p1", "p1", field)
	}
	return text
}

func argOrderForGitBranch(resolved, target, action string) []any {
	switch resolved {
	case i18n.LangZh, i18n.LangZhHant, i18n.LangJa, i18n.LangTr, i18n.LangKo:
		return []any{target, action}
	default:
		return []any{action, target}
	}
}

var (
	reChineseRetryCount = regexp.MustCompile(`已重试 (\d+) 次`)
	reOutlineSingleAtt  = regexp.MustCompile(`^\[附件: (.+)\]$`)
	reOutlineMultiAtt   = regexp.MustCompile(`^\[附件: (.+) 等 (\d+) 个文件\]$`)
	reOutlineImages     = regexp.MustCompile(`^\[包含 (\d+) 张图片\]$`)
	reChineseDurationHM = regexp.MustCompile(`^(\d+)小时(\d+)分$`)
	reChineseDurationMS = regexp.MustCompile(`^(\d+)分(\d+)秒$`)
	reChineseDurationS  = regexp.MustCompile(`^(\d+)秒$`)
)

func formatRetriedCountForLang(resolved string, n int) string {
	switch resolved {
	case i18n.LangZh:
		return fmt.Sprintf("已重试 %d 次", n)
	case i18n.LangZhHant:
		return fmt.Sprintf("已重試 %d 次", n)
	case i18n.LangJa:
		return fmt.Sprintf("%d 回再試行", n)
	case i18n.LangTr:
		return fmt.Sprintf("%d kez yeniden denendi", n)
	case i18n.LangVi:
		return fmt.Sprintf("đã thử lại %d lần", n)
	case i18n.LangKo:
		return fmt.Sprintf("%d회 재시도", n)
	case i18n.LangPtBR:
		if n == 1 {
			return "tentado novamente 1 vez"
		}
		return fmt.Sprintf("tentado novamente %d vezes", n)
	case i18n.LangRu:
		return fmt.Sprintf("повторов: %d", n)
	case i18n.LangEs:
		if n == 1 {
			return "reintentado 1 vez"
		}
		return fmt.Sprintf("reintentado %d veces", n)
	case i18n.LangDe:
		return fmt.Sprintf("%d× wiederholt", n)
	case i18n.LangFr:
		if n == 1 {
			return "1 nouvelle tentative"
		}
		return fmt.Sprintf("%d nouvelles tentatives", n)
	case i18n.LangId:
		return fmt.Sprintf("dicoba ulang %d kali", n)
	case i18n.LangTh:
		return fmt.Sprintf("ลองใหม่แล้ว %d ครั้ง", n)
	case i18n.LangIt:
		if n == 1 {
			return "riprovato 1 volta"
		}
		return fmt.Sprintf("riprovato %d volte", n)
	case i18n.LangPl:
		return fmt.Sprintf("ponowiono %d %s", n, polishPlural(n, "raz", "razy", "razy"))
	case i18n.LangAr:
		return fmt.Sprintf("أُعيدت المحاولة %d مرة", n)
	case i18n.LangUk:
		return fmt.Sprintf("повторів: %d", n)
	case i18n.LangHe:
		if n == 1 {
			return "נוסה שוב פעם אחת"
		}
		return fmt.Sprintf("נוסה שוב %d פעמים", n)
	case i18n.LangMs:
		return fmt.Sprintf("dicuba semula %d kali", n)
	default:
		if n == 1 {
			return "retried 1 time"
		}
		return fmt.Sprintf("retried %d times", n)
	}
}

func enrichHubWindowRequiredErrorForLang(resolved, text string) string {
	if !isHubWindowRequiredError(text) {
		return text
	}
	hint := i18n.CatFor(resolved, "proxy.trajectory_l10n.hub_window_required_hint")
	if hint == "" || hint == "proxy.trajectory_l10n.hub_window_required_hint" || strings.Contains(text, hint) {
		return text
	}
	return hint + "\n\n" + strings.TrimSpace(text)
}

func localizeErrorMessageForLang(raw, lang string) string {
	if raw == "" {
		return raw
	}
	resolved := i18n.ResolveLang(lang)
	out := localizeErrorRetryTextForLang(resolved, raw)
	return enrichHubWindowRequiredErrorForLang(resolved, out)
}

func localizeErrorRetryTextForLang(resolved, text string) string {
	if resolved == i18n.LangZh || !strings.Contains(text, "已重试 ") {
		return text
	}
	return reChineseRetryCount.ReplaceAllStringFunc(text, func(match string) string {
		sub := reChineseRetryCount.FindStringSubmatch(match)
		if len(sub) != 2 {
			return match
		}
		n, err := strconv.Atoi(sub[1])
		if err != nil {
			return match
		}
		return formatRetriedCountForLang(resolved, n)
	})
}

func formatUploadedLabelForLang(resolved string) string {
	return i18n.CatFor(resolved, "proxy.trajectory_l10n.uploaded")
}

func localizeAttachmentUploadedFallbackForLang(resolved, text string) string {
	if resolved == i18n.LangZh || !strings.Contains(text, ", 已上传)") {
		return text
	}
	_, end := findLastAttachmentHeader(text)
	if end < 0 {
		return text
	}
	tail := text[end:]
	if !strings.Contains(tail, ", 已上传)") {
		return text
	}
	repl := ", " + formatUploadedLabelForLang(resolved) + ")"
	return text[:end] + strings.ReplaceAll(tail, ", 已上传)", repl)
}

func localizeTurnOutlineSummaryForLang(resolved, summary string) string {
	if resolved == i18n.LangZh || summary == "" {
		return summary
	}
	switch summary {
	case "会话开场与初始化":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.session_opening_setup")
	case "用户消息":
		return i18n.CatFor(resolved, "proxy.trajectory_l10n.user_message")
	}
	if m := reOutlineMultiAtt.FindStringSubmatch(summary); len(m) == 3 {
		firstFile := m[1]
		if n, err := strconv.Atoi(m[2]); err == nil && n > 0 {
			switch resolved {
			case i18n.LangZhHant:
				return fmt.Sprintf("[附件: %s 等 %d 個檔案]", firstFile, n)
			case i18n.LangJa:
				return fmt.Sprintf("[添付: %s 他 %d 件]", firstFile, n)
			case i18n.LangTr:
				return fmt.Sprintf("[Ekler: %s (%d dosya)]", firstFile, n)
			case i18n.LangVi:
				return fmt.Sprintf("[Tệp đính kèm: %s (%d tệp)]", firstFile, n)
			case i18n.LangKo:
				return fmt.Sprintf("[첨부: %s 외 총 %d개 파일]", firstFile, n)
			case i18n.LangPtBR:
				return fmt.Sprintf("[Anexos: %s (%d arquivos)]", firstFile, n)
			case i18n.LangRu:
				return fmt.Sprintf("[Вложения: %s (%d %s)]", firstFile, n, slavicPlural(n, "файл", "файла", "файлов"))
			case i18n.LangEs:
				return fmt.Sprintf("[Adjuntos: %s (%d archivos)]", firstFile, n)
			case i18n.LangDe:
				return fmt.Sprintf("[Anhänge: %s (%d Dateien)]", firstFile, n)
			case i18n.LangFr:
				return fmt.Sprintf("[Pièces jointes : %s (%d fichiers)]", firstFile, n)
			case i18n.LangId:
				return fmt.Sprintf("[Lampiran: %s (%d file)]", firstFile, n)
			case i18n.LangTh:
				return fmt.Sprintf("[ไฟล์แนบ: %s (%d ไฟล์)]", firstFile, n)
			case i18n.LangIt:
				return fmt.Sprintf("[Allegati: %s (%d file)]", firstFile, n)
			case i18n.LangPl:
				return fmt.Sprintf("[Załączniki: %s (%d %s)]", firstFile, n, polishPlural(n, "plik", "pliki", "plików"))
			case i18n.LangAr:
				return fmt.Sprintf("[المرفقات: %s (%d ملفات)]", firstFile, n)
			case i18n.LangUk:
				return fmt.Sprintf("[Вкладення: %s (%d %s)]", firstFile, n, slavicPlural(n, "файл", "файли", "файлів"))
			case i18n.LangHe:
				return fmt.Sprintf("[קבצים מצורפים: %s (%d קבצים)]", firstFile, n)
			case i18n.LangMs:
				return fmt.Sprintf("[Lampiran: %s (%d fail)]", firstFile, n)
			default:
				return fmt.Sprintf("[Attachments: %s (%d files)]", firstFile, n)
			}
		}
	}
	if m := reOutlineSingleAtt.FindStringSubmatch(summary); len(m) == 2 {
		return i18n.CatKVFor(resolved, "proxy.trajectory_l10n.attachment_p1", "p1", m[1])
	}
	if m := reOutlineImages.FindStringSubmatch(summary); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			switch resolved {
			case i18n.LangZhHant:
				return fmt.Sprintf("[包含 %d 張圖片]", n)
			case i18n.LangJa:
				return fmt.Sprintf("[画像 %d 枚]", n)
			case i18n.LangTr:
				return fmt.Sprintf("[%d görsel]", n)
			case i18n.LangVi:
				return fmt.Sprintf("[%d ảnh]", n)
			case i18n.LangKo:
				return fmt.Sprintf("[이미지 %d장]", n)
			case i18n.LangPtBR:
				if n == 1 {
					return "[1 imagem]"
				}
				return fmt.Sprintf("[%d imagens]", n)
			case i18n.LangRu:
				return fmt.Sprintf("[%d %s]", n, slavicPlural(n, "изображение", "изображения", "изображений"))
			case i18n.LangEs:
				if n == 1 {
					return "[1 imagen]"
				}
				return fmt.Sprintf("[%d imágenes]", n)
			case i18n.LangDe:
				if n == 1 {
					return "[1 Bild]"
				}
				return fmt.Sprintf("[%d Bilder]", n)
			case i18n.LangFr:
				if n == 1 {
					return "[1 image]"
				}
				return fmt.Sprintf("[%d images]", n)
			case i18n.LangId:
				return fmt.Sprintf("[%d gambar]", n)
			case i18n.LangTh:
				return fmt.Sprintf("[%d รูปภาพ]", n)
			case i18n.LangIt:
				if n == 1 {
					return "[1 immagine]"
				}
				return fmt.Sprintf("[%d immagini]", n)
			case i18n.LangPl:
				return fmt.Sprintf("[%d %s]", n, polishPlural(n, "obraz", "obrazy", "obrazów"))
			case i18n.LangAr:
				return fmt.Sprintf("[%d صور]", n)
			case i18n.LangUk:
				return fmt.Sprintf("[%d %s]", n, slavicPlural(n, "зображення", "зображення", "зображень"))
			case i18n.LangHe:
				if n == 1 {
					return "[תמונה אחת]"
				}
				return fmt.Sprintf("[%d תמונות]", n)
			case i18n.LangMs:
				return fmt.Sprintf("[%d imej]", n)
			default:
				if n == 1 {
					return "[1 image]"
				}
				return fmt.Sprintf("[%d images]", n)
			}
		}
	}
	return summary
}

// localizeTurnOutlineForLang returns a copy-on-write slice with gateway-synthesized Chinese
// placeholder summaries ("[附件: ...]", "[包含 N 张图片]", "会话开场与初始化", "用户消息")
// localized for lang.
func localizeTurnOutlineForLang(outline []TurnOutlineItem, lang string) []TurnOutlineItem {
	if len(outline) == 0 {
		return outline
	}
	resolved := i18n.ResolveLang(lang)
	if resolved == i18n.LangZh {
		return outline
	}
	var out []TurnOutlineItem
	for i := range outline {
		loc := localizeTurnOutlineSummaryForLang(resolved, outline[i].PromptSummary)
		if loc == outline[i].PromptSummary {
			continue
		}
		if out == nil {
			out = make([]TurnOutlineItem, len(outline))
			copy(out, outline)
		}
		out[i].PromptSummary = loc
	}
	if out != nil {
		return out
	}
	return outline
}

// localizeDurationTextForLang localizes compact trajectory duration strings produced by
// formatDuration ("0秒", "%d小时%d分", "%d分%d秒", "%d秒") for lang.
func localizeDurationTextForLang(raw, lang string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return raw
	}
	resolved := i18n.ResolveLang(lang)
	if resolved == i18n.LangZh {
		return raw
	}
	if m := reChineseDurationHM.FindStringSubmatch(trimmed); len(m) == 3 {
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		switch resolved {
		case i18n.LangZhHant:
			return fmt.Sprintf("%d小時%d分", h, min)
		case i18n.LangJa:
			return fmt.Sprintf("%d時間%d分", h, min)
		case i18n.LangKo:
			return fmt.Sprintf("%d시간 %d분", h, min)
		case i18n.LangRu, i18n.LangUk:
			return fmt.Sprintf("%dч %dм", h, min)
		case i18n.LangTr:
			return fmt.Sprintf("%dsa %ddk", h, min)
		case i18n.LangTh:
			return fmt.Sprintf("%dชม. %dน.", h, min)
		case i18n.LangAr:
			return fmt.Sprintf("%dس %dد", h, min)
		case i18n.LangHe:
			return fmt.Sprintf("%dש׳ %dד׳", h, min)
		case i18n.LangPl:
			return fmt.Sprintf("%dg %dmin", h, min)
		case i18n.LangDe:
			return fmt.Sprintf("%d Std. %d Min.", h, min)
		case i18n.LangId, i18n.LangMs:
			return fmt.Sprintf("%dj %dm", h, min)
		default:
			return fmt.Sprintf("%dh %dm", h, min)
		}
	}
	if m := reChineseDurationMS.FindStringSubmatch(trimmed); len(m) == 3 {
		min, _ := strconv.Atoi(m[1])
		sec, _ := strconv.Atoi(m[2])
		switch resolved {
		case i18n.LangZhHant, i18n.LangJa:
			return fmt.Sprintf("%d分%d秒", min, sec)
		case i18n.LangKo:
			return fmt.Sprintf("%d분 %d초", min, sec)
		case i18n.LangRu, i18n.LangUk:
			return fmt.Sprintf("%dм %dс", min, sec)
		case i18n.LangTr:
			return fmt.Sprintf("%ddk %dsn", min, sec)
		case i18n.LangTh:
			return fmt.Sprintf("%dน. %dวิ.", min, sec)
		case i18n.LangAr:
			return fmt.Sprintf("%dد %dث", min, sec)
		case i18n.LangHe:
			return fmt.Sprintf("%dד׳ %dשנ׳", min, sec)
		default:
			return fmt.Sprintf("%dm %ds", min, sec)
		}
	}
	if m := reChineseDurationS.FindStringSubmatch(trimmed); len(m) == 2 {
		sec, _ := strconv.Atoi(m[1])
		switch resolved {
		case i18n.LangZhHant, i18n.LangJa:
			return fmt.Sprintf("%d秒", sec)
		case i18n.LangKo:
			return fmt.Sprintf("%d초", sec)
		case i18n.LangRu, i18n.LangUk:
			return fmt.Sprintf("%dс", sec)
		case i18n.LangTr:
			return fmt.Sprintf("%dsn", sec)
		case i18n.LangTh:
			return fmt.Sprintf("%dวิ.", sec)
		case i18n.LangAr:
			return fmt.Sprintf("%dث", sec)
		case i18n.LangHe:
			return fmt.Sprintf("%dשנ׳", sec)
		default:
			return fmt.Sprintf("%ds", sec)
		}
	}
	return raw
}

func localizeUntitledSessionForLang(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "proxy.trajectory_l10n.untitled_session")
}
