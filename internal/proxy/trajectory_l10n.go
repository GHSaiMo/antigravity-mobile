package proxy

import (
	"fmt"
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
		return i18n.T20For(resolved,
			"💭 已深度思考",
			"已深度思考",
			"Thought deeply",
			"思考プロセス",
			"Derin düşünüldü",
			"Đã suy luận sâu",
			"심층 추론 완료",
			"Pensou profundamente",
			"Глубоко обдумано",
			"Razonamiento profundo",
			"Tief nachgedacht",
			"Réflexion approfondie",
			"Berpikir mendalam",
			"คิดวิเคราะห์เชิงลึกแล้ว",
			"Riflessione approfondita",
			"Głęboko przeanalizowano",
			"فكّر بعمق",
			"Глибоко проаналізовано",
			"חשב לעומק",
			"Berfikir secara mendalam",
		)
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
	return i18n.T20For(i18n.ResolveLang(lang),
		"动态工作流任务",
		"動態工作流程任務",
		"Dynamic workflow task",
		"動的ワークフロータスク",
		"Dinamik iş akışı görevi",
		"Tác vụ quy trình động",
		"동적 워크플로 작업",
		"Tarefa de fluxo dinâmico",
		"Задача динамического рабочего процесса",
		"Tarea de flujo dinámico",
		"Dynamische Workflow-Aufgabe",
		"Tâche de workflow dynamique",
		"Tugas alur kerja dinamis",
		"งานเวิร์กโฟลว์แบบไดนามิก",
		"Attività workflow dinamico",
		"Dynamiczne zadanie przepływu pracy",
		"مهمة سير عمل ديناميكي",
		"Завдання динамічного робочого процесу",
		"משימת תהליך עבודה דינמי",
		"Tugas aliran kerja dinamik",
	)
}

func isSyntheticChineseToolsText(text string) bool {
	return text == "💭 已深度思考" || strings.HasPrefix(text, "已思考并执行 ")
}

// localizeTrajectoryMessagesForLang returns a copy-on-write slice of messages with synthetic
// gateway-generated Chinese fallback strings ("💭 已深度思考", "已思考并执行 %d 项操作",
// "动态工作流任务") localized for lang. It never mutates the input backing array (which may be
// shared across requests via TrajectoryCache).
func localizeTrajectoryMessagesForLang(msgs []CascadeMessageItem, lang string) []CascadeMessageItem {
	if len(msgs) == 0 {
		return msgs
	}
	resolved := i18n.ResolveLang(lang)
	if resolved == i18n.LangZh {
		return msgs
	}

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
			if !isSyntheticChineseToolsText(m.Text) && !isSyntheticChineseToolsText(m.Content) {
				continue
			}
			localized := formatToolsMessageTextForLang(resolved, m.ToolCount)
			if m.Text == localized && m.Content == localized {
				continue
			}
			ensureCopy()
			out[i].Text = localized
			out[i].Content = localized
		case "workflow":
			if m.Text != "动态工作流任务" && m.Content != "动态工作流任务" {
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
	case pi.Title == "操作审批确认":
		localizedTitle = i18n.T20For(resolved,
			"操作审批确认", "操作審批確認", "Action approval required", "操作の承認確認",
			"İşlem onayı gerekiyor", "Xác nhận phê duyệt thao tác", "작업 승인 확인",
			"Confirmação de aprovação", "Подтверждение действия", "Confirmación de aprobación",
			"Freigabebestätigung", "Confirmation d'approbation", "Konfirmasi persetujuan tindakan",
			"ยืนยันการอนุมัติการดำเนินการ", "Conferma approvazione azione", "Potwierdzenie zatwierdzenia akcji",
			"تأكيد الموافقة على الإجراء", "Підтвердження схвалення дії", "אישור פעולה",
			"Pengesahan kelulusan tindakan",
		)
	case pi.Title == "浏览器文件下载审批":
		localizedTitle = i18n.T20For(resolved,
			"浏览器文件下载审批", "瀏覽器檔案下載審批", "Browser file download approval", "ブラウザのファイルダウンロード承認",
			"Tarayıcı dosya indirme onayı", "Phê duyệt tải tệp từ trình duyệt", "브라우저 파일 다운로드 승인",
			"Aprovação de download do navegador", "Одобрение загрузки файла в браузере", "Aprobación de descarga del navegador",
			"Freigabe für Browser-Dateidownload", "Approbation du téléchargement navigateur", "Persetujuan unduhan file browser",
			"การอนุมัติดาวน์โหลดไฟล์จากเบราว์เซอร์", "Approvazione download file del browser", "Zatwierdzenie pobierania pliku w przeglądarce",
			"الموافقة على تنزيل ملف المتصفح", "Схвалення завантаження файлу в браузері", "אישור הורדת קובץ מהדפדפן",
			"Kelulusan muat turun fail pelayar",
		)
	case pi.Title == "MCP 工具调用确认":
		localizedTitle = i18n.T20For(resolved,
			"MCP 工具调用确认", "MCP 工具呼叫確認", "MCP tool call approval", "MCP ツール呼び出しの確認",
			"MCP araç çağrısı onayı", "Xác nhận gọi công cụ MCP", "MCP 도구 호출 승인",
			"Confirmação de chamada de ferramenta MCP", "Подтверждение вызова инструмента MCP", "Confirmación de llamada a herramienta MCP",
			"Freigabe für MCP-Tool-Aufruf", "Confirmation d'appel d'outil MCP", "Konfirmasi pemanggilan alat MCP",
			"ยืนยันการเรียกใช้เครื่องมือ MCP", "Conferma chiamata strumento MCP", "Potwierdzenie wywołania narzędzia MCP",
			"تأكيد استدعاء أداة MCP", "Підтвердження виклику інструмента MCP", "אישור קריאה לכלי MCP",
			"Pengesahan panggilan alat MCP",
		)
	case strings.HasPrefix(pi.Title, "MCP 工具调用确认："):
		mcpLabel := strings.TrimPrefix(pi.Title, "MCP 工具调用确认：")
		localizedTitle = i18n.Sprintf20For(resolved,
			"MCP 工具调用确认：%s", "MCP 工具呼叫確認：%s", "MCP tool call approval: %s", "MCP ツール呼び出しの確認: %s",
			"MCP araç çağrısı onayı: %s", "Xác nhận gọi công cụ MCP: %s", "MCP 도구 호출 승인: %s",
			"Confirmação de ferramenta MCP: %s", "Подтверждение инструмента MCP: %s", "Aprobación de herramienta MCP: %s",
			"MCP-Tool-Freigabe: %s", "Approbation d'outil MCP : %s", "Persetujuan alat MCP: %s",
			"อนุมัติเครื่องมือ MCP: %s", "Approvazione strumento MCP: %s", "Zatwierdzenie narzędzia MCP: %s",
			"الموافقة على أداة MCP: %s", "Підтвердження інструмента MCP: %s", "אישור כלי MCP: %s",
			"Kelulusan alat MCP: %s",
			mcpLabel,
		)
	case pi.PermissionGrant != nil && (strings.HasPrefix(pi.Title, "Git 权限申请：") || strings.HasPrefix(pi.Title, "GitHub 权限申请：") || strings.HasPrefix(pi.Title, "安全权限申请：")):
		pg := pi.PermissionGrant
		switch pg.Binary {
		case "git":
			if pg.Branch != "" {
				localizedTitle = i18n.Sprintf20For(resolved,
					"Git 权限申请：允许向分支 %s 执行 %s？",
					"Git 權限申請：允許向分支 %s 執行 %s？",
					"Git permission: allow %s on branch %s?",
					"Git 権限申請: ブランチ %s で %s を許可しますか？",
					"Git izni: %s dalında %s işlemine izin verilsin mi?",
					"Quyền Git: cho phép %s trên nhánh %s?",
					"Git 권한 요청: %s 브랜치에서 %s 실행을 허용할까요?",
					"Permissão Git: permitir %s na branch %s?",
					"Разрешение Git: разрешить %s в ветке %s?",
					"Permiso de Git: ¿permitir %s en la rama %s?",
					"Git-Berechtigung: %s auf Branch %s erlauben?",
					"Autorisation Git : autoriser %s sur la branche %s ?",
					"Izin Git: izinkan %s pada cabang %s?",
					"สิทธิ์ Git: อนุญาตให้ทำ %s บนบรานช์ %s หรือไม่?",
					"Permesso Git: consentire %s sul branch %s?",
					"Uprawnienie Git: zezwolić na %s w gałęzi %s?",
					"إذن Git: هل تسمح بتنفيذ %s على الفرع %s؟",
					"Дозвіл Git: дозволити %s у гілці %s?",
					"הרשאת Git: לאפשר %s בענף %s?",
					"Kebenaran Git: benarkan %s pada cabang %s?",
					argOrderForGitBranch(resolved, pg.Branch, pg.Action)...,
				)
			} else {
				localizedTitle = i18n.Sprintf20For(resolved,
					"Git 权限申请：允许执行 %s？",
					"Git 權限申請：允許執行 %s？",
					"Git permission: allow %s?",
					"Git 権限申請: %s の実行を許可しますか？",
					"Git izni: %s işlemine izin verilsin mi?",
					"Quyền Git: cho phép thực hiện %s?",
					"Git 권한 요청: %s 실행을 허용할까요?",
					"Permissão Git: permitir %s?",
					"Разрешение Git: разрешить %s?",
					"Permiso de Git: ¿permitir %s?",
					"Git-Berechtigung: %s erlauben?",
					"Autorisation Git : autoriser %s ?",
					"Izin Git: izinkan %s?",
					"สิทธิ์ Git: อนุญาตให้ทำ %s หรือไม่?",
					"Permesso Git: consentire %s?",
					"Uprawnienie Git: zezwolić na %s?",
					"إذن Git: هل تسمح بتنفيذ %s؟",
					"Дозвіл Git: дозволити %s?",
					"הרשאת Git: לאפשר %s?",
					"Kebenaran Git: benarkan %s?",
					pg.Action,
				)
			}
		case "gh":
			repoStr := pg.Repo
			if pg.Org != "" && pg.Repo != "" {
				repoStr = pg.Org + "/" + pg.Repo
			}
			if repoStr != "" {
				localizedTitle = i18n.Sprintf20For(resolved,
					"GitHub 权限申请：针对 %s 执行 %s？",
					"GitHub 權限申請：針對 %s 執行 %s？",
					"GitHub permission: allow %s on %s?",
					"GitHub 権限申請: %s に対して %s を許可しますか？",
					"GitHub izni: %s üzerinde %s işlemine izin verilsin mi?",
					"Quyền GitHub: cho phép %s trên %s?",
					"GitHub 권한 요청: %s에서 %s 실행을 허용할까요?",
					"Permissão GitHub: permitir %s em %s?",
					"Разрешение GitHub: разрешить %s для %s?",
					"Permiso de GitHub: ¿permitir %s en %s?",
					"GitHub-Berechtigung: %s für %s erlauben?",
					"Autorisation GitHub : autoriser %s sur %s ?",
					"Izin GitHub: izinkan %s pada %s?",
					"สิทธิ์ GitHub: อนุญาตให้ทำ %s บน %s หรือไม่?",
					"Permesso GitHub: consentire %s su %s?",
					"Uprawnienie GitHub: zezwolić na %s dla %s?",
					"إذن GitHub: هل تسمح بتنفيذ %s على %s؟",
					"Дозвіл GitHub: дозволити %s для %s?",
					"הרשאת GitHub: לאפשר %s ב-%s?",
					"Kebenaran GitHub: benarkan %s pada %s?",
					argOrderForGitBranch(resolved, repoStr, pg.Action)...,
				)
			} else {
				localizedTitle = i18n.Sprintf20For(resolved,
					"GitHub 权限申请：允许 %s 操作？",
					"GitHub 權限申請：允許 %s 操作？",
					"GitHub permission: allow %s?",
					"GitHub 権限申請: %s 操作を許可しますか？",
					"GitHub izni: %s işlemine izin verilsin mi?",
					"Quyền GitHub: cho phép thao tác %s?",
					"GitHub 권한 요청: %s 작업을 허용할까요?",
					"Permissão GitHub: permitir %s?",
					"Разрешение GitHub: разрешить %s?",
					"Permiso de GitHub: ¿permitir %s?",
					"GitHub-Berechtigung: %s erlauben?",
					"Autorisation GitHub : autoriser %s ?",
					"Izin GitHub: izinkan %s?",
					"สิทธิ์ GitHub: อนุญาตการดำเนินการ %s หรือไม่?",
					"Permesso GitHub: consentire %s?",
					"Uprawnienie GitHub: zezwolić na %s?",
					"إذن GitHub: هل تسمح بعملية %s؟",
					"Дозвіл GitHub: дозволити %s?",
					"הרשאת GitHub: לאפשר %s?",
					"Kebenaran GitHub: benarkan %s?",
					pg.Action,
				)
			}
		default:
			localizedTitle = i18n.Sprintf20For(resolved,
				"安全权限申请：%s (%s)",
				"安全權限申請：%s (%s)",
				"Security permission: %s (%s)",
				"セキュリティ権限申請: %s (%s)",
				"Güvenlik izni: %s (%s)",
				"Quyền bảo mật: %s (%s)",
				"보안 권한 요청: %s (%s)",
				"Permissão de segurança: %s (%s)",
				"Разрешение безопасности: %s (%s)",
				"Permiso de seguridad: %s (%s)",
				"Sicherheitsberechtigung: %s (%s)",
				"Autorisation de sécurité : %s (%s)",
				"Izin keamanan: %s (%s)",
				"สิทธิ์ความปลอดภัย: %s (%s)",
				"Permesso di sicurezza: %s (%s)",
				"Uprawnienie bezpieczeństwa: %s (%s)",
				"إذن أمني: %s (%s)",
				"Дозвіл безпеки: %s (%s)",
				"הרשאת אבטחה: %s (%s)",
				"Kebenaran keselamatan: %s (%s)",
				pi.Action, pi.Target,
			)
		}
	}

	if localizedTitle == "" || localizedTitle == pi.Title {
		return pi
	}
	cp := *pi
	cp.Title = localizedTitle
	return &cp
}

func argOrderForGitBranch(resolved, target, action string) []any {
	switch resolved {
	case i18n.LangZh, i18n.LangZhHant, i18n.LangJa, i18n.LangTr, i18n.LangKo:
		return []any{target, action}
	default:
		return []any{action, target}
	}
}
