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
		bg := i18n.T20For(resolved,
			"后台处理", "背景處理", "Background work", "バックグラウンド処理",
			"Arka plan işlemi", "Xử lý nền", "백그라운드 작업", "Trabalho em segundo plano",
			"Фоновая работа", "Trabajo en segundo plano", "Hintergrundarbeit", "Travail en arrière-plan",
			"Kerja latar belakang", "งานเบื้องหลัง", "Attività in background", "Praca w tle",
			"عمل في الخلفية", "Фонова робота", "עבודה ברקע", "Kerja latar belakang",
		)
		return fmt.Sprintf("%s · %ss", bg, m[1])
	}
	return text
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
		localizedTitle = i18n.T20For(resolved,
			"动态工作流执行申请", "動態工作流程執行申請", "Dynamic workflow execution approval", "動的ワークフロー実行承認",
			"Dinamik iş akışı çalıştırma onayı", "Phê duyệt thực thi quy trình động", "동적 워크플로 실행 승인",
			"Aprovação de execução de fluxo dinâmico", "Одобрение запуска динамического воркфлоу", "Aprobación de ejecución de flujo dinámico",
			"Freigabe für dynamische Workflow-Ausführung", "Approbation d'exécution du workflow dynamique", "Persetujuan eksekusi alur kerja dinamis",
			"อนุมัติการรันเวิร์กโฟลว์แบบไดนามิก", "Approvazione esecuzione workflow dinamico", "Zatwierdzenie uruchomienia dynamicznego przepływu pracy",
			"الموافقة على تشغيل سير عمل ديناميكي", "Схвалення запуску динамічного робочого процесу", "אישור הרצת תהליך עבודה דינמי",
			"Kelulusan pelaksanaan aliran kerja dinamik",
		)
	case pi.Title == "MCP 补充信息输入":
		localizedTitle = i18n.T20For(resolved,
			"MCP 补充信息输入", "MCP 補充資訊輸入", "MCP additional input", "MCP 追加情報の入力",
			"MCP ek bilgi girişi", "Nhập thông tin bổ sung MCP", "MCP 추가 정보 입력",
			"Entrada adicional do MCP", "Дополнительный ввод MCP", "Entrada adicional de MCP",
			"MCP-Zusatzeingabe", "Saisie supplémentaire MCP", "Input tambahan MCP",
			"กรอกข้อมูลเพิ่มเติมของ MCP", "Input aggiuntivo MCP", "Dodatkowe dane wejściowe MCP",
			"إدخال معلومات إضافية لـ MCP", "Додаткове введення MCP", "קלט נוסף עבור MCP",
			"Input tambahan MCP",
		)
	case strings.HasPrefix(pi.Title, "MCP 补充信息 (") && strings.HasSuffix(pi.Title, ")"):
		srv := strings.TrimSuffix(strings.TrimPrefix(pi.Title, "MCP 补充信息 ("), ")")
		localizedTitle = i18n.Sprintf20For(resolved,
			"MCP 补充信息 (%s)", "MCP 補充資訊 (%s)", "MCP additional input (%s)", "MCP 追加情報 (%s)",
			"MCP ek bilgi (%s)", "Thông tin bổ sung MCP (%s)", "MCP 추가 정보 (%s)",
			"Entrada adicional do MCP (%s)", "Дополнительные данные MCP (%s)", "Información adicional de MCP (%s)",
			"MCP-Zusatzeingabe (%s)", "Informations supplémentaires MCP (%s)", "Info tambahan MCP (%s)",
			"ข้อมูลเพิ่มเติม MCP (%s)", "Info aggiuntive MCP (%s)", "Dodatkowe dane MCP (%s)",
			"معلومات إضافية لـ MCP (%s)", "Додаткові дані MCP (%s)", "קלט נוסף עבור MCP (%s)",
			"Maklumat tambahan MCP (%s)",
			srv,
		)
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
		return i18n.T20For(resolved,
			"允许 (Allow)", "允許 (Allow)", "Allow", "許可",
			"İzin Ver", "Cho phép", "허용", "Permitir",
			"Разрешить", "Permitir", "Erlauben", "Autoriser",
			"Izinkan", "อนุญาต", "Consenti", "Zezwól",
			"سماح", "Дозволити", "אפשר", "Benarkan",
		)
	case "拒绝 (Deny)":
		return i18n.T20For(resolved,
			"拒绝 (Deny)", "拒絕 (Deny)", "Deny", "拒否",
			"Reddet", "Từ chối", "거부", "Negar",
			"Отклонить", "Denegar", "Ablehnen", "Refuser",
			"Tolak", "ปฏิเสธ", "Nega", "Odrzuć",
			"رفض", "Відхилити", "דחה", "Tolak",
		)
	case "允许执行":
		return i18n.T20For(resolved,
			"允许执行", "允許執行", "Allow", "実行を許可",
			"Çalıştırmaya İzin Ver", "Cho phép thực thi", "실행 허용", "Permitir execução",
			"Разрешить выполнение", "Permitir ejecución", "Ausführung erlauben", "Autoriser l'exécution",
			"Izinkan eksekusi", "อนุญาตให้ดำเนินการ", "Consenti esecuzione", "Zezwól na wykonanie",
			"السماح بالتنفيذ", "Дозволити виконання", "אפשר הרצה", "Benarkan pelaksanaan",
		)
	case "拒绝":
		return i18n.T20For(resolved,
			"拒绝", "拒絕", "Deny", "拒否",
			"Reddet", "Từ chối", "거부", "Negar",
			"Отклонить", "Denegar", "Ablehnen", "Refuser",
			"Tolak", "ปฏิเสธ", "Nega", "Odrzuć",
			"رفض", "Відхилити", "דחה", "Tolak",
		)
	case "确认继续":
		return i18n.T20For(resolved,
			"确认继续", "確認繼續", "Confirm & Continue", "確認して続行",
			"Onayla ve Devam Et", "Xác nhận và tiếp tục", "확인 후 계속", "Confirmar e continuar",
			"Подтвердить и продолжить", "Confirmar y continuar", "Bestätigen & fortfahren", "Confirmer et continuer",
			"Konfirmasi & Lanjutkan", "ยืนยันและดำเนินการต่อ", "Conferma e continua", "Potwierdź i kontynuuj",
			"تأكيد والمتابعة", "Підтвердити і продовжити", "אשר והמשך", "Sahkan & Teruskan",
		)
	case "取消":
		return i18n.T20For(resolved,
			"取消", "取消", "Cancel", "キャンセル",
			"İptal", "Hủy", "취소", "Cancelar",
			"Отмена", "Cancelar", "Abbrechen", "Annuler",
			"Batal", "ยกเลิก", "Annulla", "Anuluj",
			"إلغاء", "Скасувати", "ביטול", "Batal",
		)
	case "是 (True)":
		return i18n.T20For(resolved,
			"是 (True)", "是 (True)", "Yes (True)", "はい (True)",
			"Evet (True)", "Có (True)", "예 (True)", "Sim (True)",
			"Да (True)", "Sí (True)", "Ja (True)", "Oui (True)",
			"Ya (True)", "ใช่ (True)", "Sì (True)", "Tak (True)",
			"نعم (True)", "Так (True)", "כן (True)", "Ya (True)",
		)
	case "否 (False)":
		return i18n.T20For(resolved,
			"否 (False)", "否 (False)", "No (False)", "いいえ (False)",
			"Hayır (False)", "Không (False)", "아니요 (False)", "Não (False)",
			"Нет (False)", "No (False)", "Nein (False)", "Non (False)",
			"Tidak (False)", "ไม่ (False)", "No (False)", "Nie (False)",
			"لا (False)", "Ні (False)", "לא (False)", "Tidak (False)",
		)
	default:
		return text
	}
}

func localizeWriteInFieldText(resolved, text string) string {
	if strings.HasPrefix(text, "填写 ") {
		field := strings.TrimPrefix(text, "填写 ")
		return i18n.Sprintf20For(resolved,
			"填写 %s", "填寫 %s", "Fill %s", "%s を入力",
			"%s doldurun", "Điền %s", "%s 입력", "Preencher %s",
			"Заполнить %s", "Completar %s", "%s ausfüllen", "Remplir %s",
			"Isi %s", "กรอก %s", "Compila %s", "Wypełnij %s",
			"تعبئة %s", "Заповнити %s", "מלא %s", "Isi %s",
			field,
		)
	}
	if strings.HasPrefix(text, "输入 ") && strings.HasSuffix(text, "...") {
		field := strings.TrimSuffix(strings.TrimPrefix(text, "输入 "), "...")
		return i18n.Sprintf20For(resolved,
			"输入 %s...", "輸入 %s...", "Enter %s...", "%s を入力...",
			"%s girin...", "Nhập %s...", "%s 입력...", "Digite %s...",
			"Введите %s...", "Introduce %s...", "%s eingeben...", "Saisir %s...",
			"Masukkan %s...", "กรอก %s...", "Inserisci %s...", "Wpisz %s...",
			"أدخل %s...", "Введіть %s...", "הזן %s...", "Masukkan %s...",
			field,
		)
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
