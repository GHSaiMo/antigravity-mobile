package notifier

import (
	"fmt"

	"antigravity-mobile/internal/i18n"
)

// Notification message templates — centralized for i18n readiness.
// Exported constants remain in Chinese for backward compatibility with existing callers and tests;
// internal helpers below select native zh / zh-Hant / en / ja / tr / vi / ko / pt-BR / ru / es / de / fr / id / th / it / pl / ar / uk / he / ms copy according to active i18n language.
const (
	// Notification titles
	MsgTitleApproval       = "⚠️ Antigravity 需要审批"
	MsgTitleQuestion       = "❓ Antigravity 提问"
	MsgTitleRunCommand     = "⚠️ 确认执行终端命令"
	MsgTitleFileAccess     = "⚠️ 跨目录文件访问审批"
	MsgTitleProceed        = "📋 方案已就绪，等待确认"
	MsgTitleCompleted      = "🎉 Antigravity 任务已完成"
	MsgTitleFailed         = "❌ Antigravity 任务执行失败"
	MsgTitleCockpitOffline = "⚠️ 座舱助手未能启动"

	// Notification body templates (use with fmt.Sprintf)
	MsgBodyCommand        = "Agent 申请执行命令: %s"
	MsgBodyWriteFile      = "Agent 申请修改文件: %s"
	MsgBodyReadFile       = "Agent 申请读取外部文件: %s"
	MsgBodyApproval       = "Agent 请求审批: %s"
	MsgBodyGenericAction  = "Agent 申请 %s 操作: %s"
	MsgBodyQuestion       = "Agent 提出了新问题: %s"
	MsgBodyAccessFile     = "Agent 申请访问外部文件: %s"
	MsgBodyWaiting        = "Agent 正在等待您的操作: %s"
	MsgBodyProceed        = "「%s」已完成编写，等待您点击 Proceed 确认以继续执行。"
	MsgBodyCompleted      = "「%s」已顺利执行完毕，共执行 %d 个步骤。"
	MsgBodyFailed         = "「%s」执行出现异常或已被终止。"
	MsgBodyCockpitOffline = "Cockpit Tools 自动拉起 2 轮后仍无法连接 (127.0.0.1:18081)，账号配额自动刷新已暂停。"

	// Fallback display names
	MsgUntitledSession = "未命名会话"
	MsgDefaultPlan     = "实施方案"
	MsgDefaultTask     = "后台任务"
)

func msgTitleApprovalFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.antigravity_approval_needed")
}

func msgTitleApproval() string { return msgTitleApprovalFor("") }

func msgTitleHighRiskApprovalFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.high_risk_approval")
}

func msgTitleHighRiskApproval() string { return msgTitleHighRiskApprovalFor("") }

func msgTitleWorkflowApprovalFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.workflow_approval_needed")
}

func msgTitleWorkflowApproval() string { return msgTitleWorkflowApprovalFor("") }

func msgTitleQuestionFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.antigravity_question")
}

func msgTitleQuestion() string { return msgTitleQuestionFor("") }

func msgTitleRunCommandFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.confirm_terminal_command")
}

func msgTitleRunCommand() string { return msgTitleRunCommandFor("") }

func msgTitleFileAccessFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.file_access_approval")
}

func msgTitleFileAccess() string { return msgTitleFileAccessFor("") }

func msgTitleProceedFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.plan_ready_to_proceed")
}

func msgTitleProceed() string { return msgTitleProceedFor("") }

func msgTitleCompletedFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.antigravity_task_completed")
}

func msgTitleCompleted() string { return msgTitleCompletedFor("") }

func msgTitleFailedFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.antigravity_task_failed")
}

func msgTitleFailed() string { return msgTitleFailedFor("") }

func msgTitleScheduledMissedFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.scheduled_missed_title")
}

func msgTitleScheduledFailedFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.scheduled_failed_title")
}

func msgTitleCockpitOfflineFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "cockpit.scheduler.cockpit_tools_offline")
}

func msgTitleCockpitOffline() string { return msgTitleCockpitOfflineFor("") }

func msgTitleCockpitTimeoutFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "cockpit.scheduler.cockpit_tools_timed_out")
}

func msgBodyWorkflowDescFor(lang, desc string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.workflow_requests_execution_p1", "p1", desc)
}

func msgBodyWorkflowDesc(desc string) string { return msgBodyWorkflowDescFor("", desc) }

func msgBodyWorkflowTitleFor(lang, title string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.workflow_requests_approval_p1", "p1", title)
}

func msgBodyWorkflowTitle(title string) string { return msgBodyWorkflowTitleFor("", title) }

func msgBodyCommandFor(lang, target string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.agent_wants_to_run_command_p1", "p1", target)
}

func msgBodyCommand(target string) string { return msgBodyCommandFor("", target) }

func msgBodyWriteFileFor(lang, target string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.agent_wants_to_edit_file_p1", "p1", target)
}

func msgBodyWriteFile(target string) string { return msgBodyWriteFileFor("", target) }

func msgBodyReadFileFor(lang, target string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.agent_wants_to_read_file_p1", "p1", target)
}

func msgBodyReadFile(target string) string { return msgBodyReadFileFor("", target) }

func msgBodyApprovalFor(lang, desc string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.agent_requests_approval_p1", "p1", desc)
}

func msgBodyApproval(desc string) string { return msgBodyApprovalFor("", desc) }

func msgBodyGenericActionFor(lang, action, target string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.agent_requests_p1_p2", "p1", action, "p2", target)
}

func msgBodyGenericAction(action, target string) string {
	return msgBodyGenericActionFor("", action, target)
}

func msgBodyQuestionFor(lang, q string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.agent_asked_a_question_p1", "p1", q)
}

func msgBodyQuestion(q string) string { return msgBodyQuestionFor("", q) }

func msgBodyAccessFileFor(lang, target string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.agent_wants_to_access_file_p1", "p1", target)
}

func msgBodyAccessFile(target string) string { return msgBodyAccessFileFor("", target) }

func msgBodyWaitingFor(lang, title string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.agent_is_waiting_for_you_p1", "p1", title)
}

func msgBodyWaiting(title string) string { return msgBodyWaitingFor("", title) }

func msgBodyProceedFor(lang, plan string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.p1_is_ready_tap_proceed_to_continue", "p1", plan)
}

func msgBodyProceed(plan string) string { return msgBodyProceedFor("", plan) }

func msgBodyCompletedFor(lang, task string, steps int) string {
	resolved := i18n.ResolveLang(lang)
	if resolved == i18n.LangPl {
		return fmt.Sprintf("„%s” ukończono (%d %s).", task, steps, i18n.PluralPl(steps, "krok", "kroki", "kroków"))
	}
	if resolved == i18n.LangAr {
		stepText := i18n.PluralAr(steps, "0 خطوة", "خطوة واحدة", "خطوتان", fmt.Sprintf("%d خطوات", steps), fmt.Sprintf("%d خطوة", steps), fmt.Sprintf("%d خطوة", steps))
		return fmt.Sprintf("اكتملت «%s» (%s).", task, stepText)
	}
	if resolved == i18n.LangUk {
		return fmt.Sprintf("«%s» завершено (%d %s).", task, steps, i18n.PluralUk(steps, "крок", "кроки", "кроків"))
	}
	if resolved == i18n.LangHe {
		stepText := i18n.PluralHe(steps, "שלב אחד", "שני שלבים", fmt.Sprintf("%d שלבים", steps))
		return fmt.Sprintf("\"%s\" הושלמה (%s).", task, stepText)
	}
	return i18n.CatKVFor(resolved, "notifier.messages.p1_finished_p2_steps", "p1", task, "p2", steps)
}

func msgBodyCompleted(task string, steps int) string { return msgBodyCompletedFor("", task, steps) }

func msgBodyFailedFor(lang, task string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.p1_encountered_an_error_or_was_stopp", "p1", task)
}

func msgBodyFailed(task string) string { return msgBodyFailedFor("", task) }

func msgBodyCockpitOfflineFor(lang string) string {
	return msgBodyCockpitOfflinePortFor(lang, 18081)
}

func msgBodyCockpitOfflinePortFor(lang string, port int) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "cockpit.scheduler.cockpit_tools_could_not_be_reached_a", "p1", port)
}

func msgBodyCockpitTimeoutPortFor(lang string, port int) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "cockpit.scheduler.cockpit_tools_127_0_0_1_p1_repeatedl", "p1", port)
}

func msgBodyCockpitOffline() string { return msgBodyCockpitOfflineFor("") }

func msgDefaultPlanFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.implementation_plan")
}

func msgDefaultPlan() string { return msgDefaultPlanFor("") }

func msgDefaultTaskFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.background_task")
}

func msgDefaultTask() string { return msgDefaultTaskFor("") }

func formatSessionPrefixFor(lang, sessionTitle, body string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.p1_p2", "p1", sessionTitle, "p2", body)
}

func formatSessionPrefix(sessionTitle, body string) string {
	return formatSessionPrefixFor("", sessionTitle, body)
}

func msgTitleCacheMissAlertFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.prompt_cache_miss_alert")
}

func msgTitleCacheMissAlert() string { return msgTitleCacheMissAlertFor("") }

func msgBodyCacheMissAlertFor(lang string, streak int, tokensText string) string {
	resolved := i18n.ResolveLang(lang)
	if resolved == i18n.LangRu {
		m10, m100 := streak%10, streak%100
		missWord := "промахов"
		if m10 == 1 && m100 != 11 {
			missWord = "промах"
		} else if m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14) {
			missWord = "промаха"
		}
		return fmt.Sprintf("%d %s кэша подряд (%s без кэша) — недельная квота может расходоваться быстрее. Проверьте или остановите при необходимости.", streak, missWord, tokensText)
	}
	if resolved == i18n.LangPl {
		missPhrase := i18n.PluralPl(streak, "kolejny brak trafienia w cache", "kolejne braki trafienia w cache", "kolejnych braków trafienia w cache")
		return fmt.Sprintf("%d %s (%s bez cache) — tygodniowy limit może wyczerpać się szybciej. Sprawdź lub przerwij w razie potrzeby.", streak, missPhrase, tokensText)
	}
	if resolved == i18n.LangAr {
		missPhrase := i18n.PluralAr(streak, "0 إخفاق متتالٍ لذاكرة التخزين المؤقت", "إخفاق واحد متتالٍ لذاكرة التخزين المؤقت", "إخفاقان متتاليان لذاكرة التخزين المؤقت", fmt.Sprintf("%d إخفاقات متتالية لذاكرة التخزين المؤقت", streak), fmt.Sprintf("%d إخفاقاً متتالياً لذاكرة التخزين المؤقت", streak), fmt.Sprintf("%d إخفاق متتالٍ لذاكرة التخزين المؤقت", streak))
		return fmt.Sprintf("%s (%s إدخال غير مخبّأ) — قد تنفد الحصة الأسبوعية أسرع. تحقق أو أوقف التنفيذ عند الحاجة.", missPhrase, tokensText)
	}
	if resolved == i18n.LangUk {
		missPhrase := i18n.PluralUk(streak, "промах кешу поспіль", "промахи кешу поспіль", "промахів кешу поспіль")
		return fmt.Sprintf("%d %s (%s без кешу) — тижнева квота може витрачатися швидше. Перевірте або зупиніть за потреби.", streak, missPhrase, tokensText)
	}
	if resolved == i18n.LangHe {
		missPhrase := i18n.PluralHe(streak, "החטאת מטמון אחת ברצף", "שתי החטאות מטמון ברצף", fmt.Sprintf("%d החטאות מטמון ברצף", streak))
		return fmt.Sprintf("%s (%s קלט ללא מטמון) — המכסה השבועית עלולה להיגמר מהר יותר. בדקו או עצרו לפי הצורך.", missPhrase, tokensText)
	}
	return i18n.CatKVFor(resolved, "notifier.messages.p1_consecutive_cache_misses_p2_uncac", "p1", streak, "p2", tokensText)
}

func msgBodyCacheMissAlert(streak int, tokensText string) string {
	return msgBodyCacheMissAlertFor("", streak, tokensText)
}

func msgTitleStallAlertFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.task_appears_stalled")
}

func msgTitleStallAlert() string { return msgTitleStallAlertFor("") }

func msgBodyStallAlertFor(lang string, stalledMinutes int) string {
	resolved := i18n.ResolveLang(lang)
	switch resolved {
	case i18n.LangAr:
		minText := i18n.PluralAr(stalledMinutes, "0 دقيقة", "دقيقة واحدة", "دقيقتين", fmt.Sprintf("%d دقائق", stalledMinutes), fmt.Sprintf("%d دقيقة", stalledMinutes), fmt.Sprintf("%d دقيقة", stalledMinutes))
		return fmt.Sprintf("لا مخرجات جديدة أو تقدم في الخطوات منذ %s — قد تكون عالقة. انقر للفحص أو الإيقاف.", minText)
	case i18n.LangHe:
		minText := i18n.PluralHe(stalledMinutes, "דקה אחת", "שתי דקות", fmt.Sprintf("%d דקות", stalledMinutes))
		return fmt.Sprintf("אין פלט חדש או התקדמות כבר %s — ייתכן שהמשימה תקועה. הקישו לבדיקה או עצירה.", minText)
	}
	return i18n.CatKVFor(resolved, "notifier.messages.no_new_output_or_step_progress_for_p", "p1", stalledMinutes)
}

func msgBodyStallAlert(stalledMinutes int) string {
	return msgBodyStallAlertFor("", stalledMinutes)
}

func formatCompactTokens(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000.0)
	case n >= 1_000:
		return fmt.Sprintf("%.0fK", float64(n)/1_000.0)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// Redacted push notification templates (used when MGY_PUSH_REDACT / PUSH_REDACT / APNS_REDACT is enabled).
// These strip all session titles, terminal commands, file paths, questions, plan text, and account details,
// preserving only notification category, risk level, and numeric progress counts.

func msgRedactedSessionTitleFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.antigravity_session")
}

func msgRedactedActionBodyFor(lang, kind string, isHighRisk bool) string {
	resolved := i18n.ResolveLang(lang)
	if isHighRisk {
		return i18n.CatFor(resolved, "notifier.messages.high_risk_action_awaits_approval_ope")
	}
	switch kind {
	case "ask_question":
		return i18n.CatFor(resolved, "notifier.messages.agent_asked_a_question_open_app_to_r")
	case "run_command", "command":
		return i18n.CatFor(resolved, "notifier.messages.terminal_command_awaits_approval_ope")
	case "file_permission", "file":
		return i18n.CatFor(resolved, "notifier.messages.file_access_awaits_approval_open_app")
	case "workflow_approval":
		return i18n.CatFor(resolved, "notifier.messages.workflow_awaits_approval_open_app_to")
	default:
		return i18n.CatFor(resolved, "notifier.messages.an_action_awaits_your_approval_open")
	}
}

func msgRedactedProceedBodyFor(lang string, totalSteps int) string {
	resolved := i18n.ResolveLang(lang)
	if totalSteps > 0 {
		if resolved == i18n.LangPl {
			return fmt.Sprintf("Plan gotowy (%d %s). Otwórz aplikację, aby potwierdzić Proceed.", totalSteps, i18n.PluralPl(totalSteps, "krok", "kroki", "kroków"))
		}
		if resolved == i18n.LangAr {
			stepText := i18n.PluralAr(totalSteps, "0 خطوة", "خطوة واحدة", "خطوتان", fmt.Sprintf("%d خطوات", totalSteps), fmt.Sprintf("%d خطوة", totalSteps), fmt.Sprintf("%d خطوة", totalSteps))
			return fmt.Sprintf("الخطة جاهزة (%s). افتح التطبيق لتأكيد المتابعة.", stepText)
		}
		if resolved == i18n.LangUk {
			return fmt.Sprintf("План готовий (%d %s). Відкрийте застосунок, щоб підтвердити Proceed.", totalSteps, i18n.PluralUk(totalSteps, "крок", "кроки", "кроків"))
		}
		if resolved == i18n.LangHe {
			stepText := i18n.PluralHe(totalSteps, "שלב אחד", "שני שלבים", fmt.Sprintf("%d שלבים", totalSteps))
			return fmt.Sprintf("התוכנית מוכנה (%s). פתחו את האפליקציה כדי לאשר Proceed.", stepText)
		}
		return i18n.CatKVFor(resolved, "notifier.messages.plan_ready_p1_steps_open_app_to_conf", "p1", totalSteps)
	}
	return i18n.CatFor(resolved, "notifier.messages.plan_ready_open_app_to_confirm_proce")
}

func msgRedactedCompletedBodyFor(lang string, totalSteps int) string {
	resolved := i18n.ResolveLang(lang)
	if totalSteps > 0 {
		if resolved == i18n.LangPl {
			return fmt.Sprintf("Zadanie ukończone (%d %s).", totalSteps, i18n.PluralPl(totalSteps, "krok", "kroki", "kroków"))
		}
		if resolved == i18n.LangAr {
			stepText := i18n.PluralAr(totalSteps, "0 خطوة", "خطوة واحدة", "خطوتان", fmt.Sprintf("%d خطوات", totalSteps), fmt.Sprintf("%d خطوة", totalSteps), fmt.Sprintf("%d خطوة", totalSteps))
			return fmt.Sprintf("انتهت المهمة (%s).", stepText)
		}
		if resolved == i18n.LangUk {
			return fmt.Sprintf("Завдання виконано (%d %s).", totalSteps, i18n.PluralUk(totalSteps, "крок", "кроки", "кроків"))
		}
		if resolved == i18n.LangHe {
			stepText := i18n.PluralHe(totalSteps, "שלב אחד", "שני שלבים", fmt.Sprintf("%d שלבים", totalSteps))
			return fmt.Sprintf("המשימה הושלמה (%s).", stepText)
		}
		return i18n.CatKVFor(resolved, "notifier.messages.task_finished_p1_steps", "p1", totalSteps)
	}
	return i18n.CatFor(resolved, "notifier.messages.task_finished")
}

func msgRedactedFailedBodyFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.task_encountered_an_error_or_was_sto")
}

func msgRedactedQuotaCopyFor(lang, level string) (string, string) {
	resolved := i18n.ResolveLang(lang)
	switch level {
	case "critical":
		return i18n.CatFor(resolved, "notifier.messages.critical_quota_alert"),
			i18n.CatFor(resolved, "notifier.messages.quota_is_critically_low_open_app_for")
	case "bonus_reset":
		return i18n.CatFor(resolved, "notifier.messages.quota_update"),
			i18n.CatFor(resolved, "notifier.messages.quota_has_been_refreshed_open_app_fo")
	case "anomaly":
		return i18n.CatFor(resolved, "notifier.messages.quota_usage_alert"),
			i18n.CatFor(resolved, "notifier.messages.unusual_quota_usage_detected_open_ap")
	case "info", "auto_switch":
		return i18n.CatFor(resolved, "notifier.messages.account_quota_update"),
			i18n.CatFor(resolved, "notifier.messages.account_status_updated_open_app_for")
	default:
		return i18n.CatFor(resolved, "notifier.messages.low_quota_alert"),
			i18n.CatFor(resolved, "notifier.messages.quota_is_running_low_open_app_for_de")
	}
}

func msgRedactedCacheMissBodyFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.repeated_prompt_cache_misses_detecte")
}

func msgRedactedCockpitBodyFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.local_quota_service_is_unreachable_o")
}

func msgRedactedLiveActivityRunningTasksFor(lang string, count int) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.running_tasks_p1", "p1", count)
}

func msgRedactedLiveActivityHighRiskFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.high_risk_approval_needed")
}

func msgTitleCIRunSuccessFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.github_ci_passed")
}

func msgTitleCIRunFailedFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.github_ci_failed")
}

func msgTitleCIRunCompletedFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.github_ci_finished")
}

func msgBodyCIRunFor(lang, workflow, repo, branch, detail string) string {
	summary := fmt.Sprintf("%s (%s · %s)", workflow, repo, branch)
	if detail != "" {
		summary = fmt.Sprintf("%s — %s", summary, detail)
	}
	return summary
}

func msgRedactedCIRunBodyFor(lang, conclusion string) string {
	if conclusion == "failure" || conclusion == "timed_out" {
		return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.your_watched_github_actions_workflow")
	}
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.your_watched_github_actions_workflow_5346a7")
}

func msgTitleAutoCompactSuggestedFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.context_compact_recommended")
}

func msgBodyAutoCompactThresholdFor(lang string, pct int, tokensText string) string {
	return i18n.CatKVFor(i18n.ResolveLang(lang), "notifier.messages.context_reached_p1_p2_tap_compact_no", "p1", pct, "p2", tokensText)
}

func msgBodyAutoCompactIdleFor(lang string, tokensText string, idleMinutes int) string {
	resolved := i18n.ResolveLang(lang)
	switch resolved {
	case i18n.LangAr:
		minText := i18n.PluralAr(idleMinutes, "0 دقيقة", "دقيقة واحدة", "دقيقتين", fmt.Sprintf("%d دقائق", idleMinutes), fmt.Sprintf("%d دقيقة", idleMinutes), fmt.Sprintf("%d دقيقة", idleMinutes))
		return fmt.Sprintf("السياق %s وخامل منذ %s (الذاكرة باردة). يُنصح بالضغط قبل المتابعة.", tokensText, minText)
	case i18n.LangHe:
		minText := i18n.PluralHe(idleMinutes, "דקה אחת", "שתי דקות", fmt.Sprintf("%d דק׳", idleMinutes))
		return fmt.Sprintf("ההקשר ב-%s ולא פעיל %s (מטמון קר). מומלץ לדחוס לפני המשך.", tokensText, minText)
	}
	return i18n.CatKVFor(resolved, "notifier.messages.context_is_p1_and_idle_for_p2_m_cach", "p1", tokensText, "p2", idleMinutes)
}

func msgRedactedAutoCompactBodyFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.a_session_reached_your_auto_compact")
}
