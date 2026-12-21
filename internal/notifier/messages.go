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
	return i18n.T20For(i18n.ResolveLang(lang), MsgTitleApproval, "⚠️ Antigravity 需要審批", "⚠️ Antigravity Approval Needed", "⚠️ Antigravity 承認が必要です", "⚠️ Antigravity Onay Gerekiyor", "⚠️ Antigravity cần phê duyệt", "⚠️ Antigravity 승인 필요", "⚠️ Antigravity precisa de aprovação", "⚠️ Antigravity: требуется подтверждение", "⚠️ Antigravity requiere aprobación", "⚠️ Antigravity: Freigabe erforderlich", "⚠️ Antigravity : approbation requise", "⚠️ Antigravity perlu persetujuan", "⚠️ Antigravity ต้องการการอนุมัติ", "⚠️ Antigravity: approvazione richiesta", "⚠️ Antigravity wymaga zatwierdzenia", "⚠️ Antigravity يتطلب موافقة", "⚠️ Antigravity потребує підтвердження", "⚠️ נדרש אישור ב-Antigravity", "⚠️ Antigravity Memerlukan Kelulusan")
}

func msgTitleApproval() string { return msgTitleApprovalFor("") }

func msgTitleHighRiskApprovalFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), "🚨 高危操作审批", "🚨 高風險操作審批", "🚨 High-Risk Approval", "🚨 高リスク操作の承認", "🚨 Yüksek Riskli Onay", "🚨 Phê duyệt thao tác rủi ro cao", "🚨 고위험 작업 승인", "🚨 Aprovação de alto risco", "🚨 Подтверждение рискованного действия", "🚨 Aprobación de alto riesgo", "🚨 Hochrisiko-Freigabe", "🚨 Approbation à haut risque", "🚨 Persetujuan Risiko Tinggi", "🚨 อนุมัติการดำเนินการความเสี่ยงสูง", "🚨 Approvazione ad alto rischio", "🚨 Zatwierdzenie operacji wysokiego ryzyka", "🚨 موافقة عالية المخاطر", "🚨 Підтвердження ризикованої дії", "🚨 אישור פעולה בסיכון גבוה", "🚨 Kelulusan Berisiko Tinggi")
}

func msgTitleHighRiskApproval() string { return msgTitleHighRiskApprovalFor("") }

func msgTitleWorkflowApprovalFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), "⚠️ 动态工作流需审批", "⚠️ 動態工作流需審批", "⚠️ Workflow Approval Needed", "⚠️ ワークフローの承認が必要です", "⚠️ İş Akışı Onayı Gerekiyor", "⚠️ Quy trình cần phê duyệt", "⚠️ 워크플로 승인 필요", "⚠️ Aprovação de fluxo de trabalho", "⚠️ Требуется подтверждение сценария", "⚠️ Aprobación de flujo de trabajo", "⚠️ Workflow-Freigabe erforderlich", "⚠️ Approbation de workflow requise", "⚠️ Persetujuan Alur Kerja Diperlukan", "⚠️ ต้องการการอนุมัติเวิร์กโฟลว์", "⚠️ Approvazione workflow richiesta", "⚠️ Wymagane zatwierdzenie przepływu pracy", "⚠️ مطلوب موافقة على سير العمل", "⚠️ Потрібне підтвердження робочого процесу", "⚠️ נדרש אישור לתהליך עבודה", "⚠️ Kelulusan Aliran Kerja Diperlukan")
}

func msgTitleWorkflowApproval() string { return msgTitleWorkflowApprovalFor("") }

func msgTitleQuestionFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgTitleQuestion, "❓ Antigravity 提問", "❓ Antigravity Question", "❓ Antigravity からの質問", "❓ Antigravity Sorusu", "❓ Câu hỏi từ Antigravity", "❓ Antigravity 질문", "❓ Pergunta do Antigravity", "❓ Вопрос от Antigravity", "❓ Pregunta de Antigravity", "❓ Frage von Antigravity", "❓ Question d'Antigravity", "❓ Pertanyaan Antigravity", "❓ คำถามจาก Antigravity", "❓ Domanda da Antigravity", "❓ Pytanie od Antigravity", "❓ سؤال من Antigravity", "❓ Запитання від Antigravity", "❓ שאלה מ-Antigravity", "❓ Soalan Antigravity")
}

func msgTitleQuestion() string { return msgTitleQuestionFor("") }

func msgTitleRunCommandFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgTitleRunCommand, "⚠️ 確認執行終端機指令", "⚠️ Confirm Terminal Command", "⚠️ コマンド実行の確認", "⚠️ Terminal Komutunu Onayla", "⚠️ Xác nhận lệnh terminal", "⚠️ 터미널 명령 실행 확인", "⚠️ Confirmar comando de terminal", "⚠️ Подтвердите команду в терминале", "⚠️ Confirmar comando de terminal", "⚠️ Terminalbefehl bestätigen", "⚠️ Confirmer la commande terminal", "⚠️ Konfirmasi Perintah Terminal", "⚠️ ยืนยันคำสั่งเทอร์มินัล", "⚠️ Conferma comando terminale", "⚠️ Potwierdź polecenie terminala", "⚠️ تأكيد أمر الطرفية", "⚠️ Підтвердьте команду термінала", "⚠️ אישור פקודת מסוף", "⚠️ Sahkan Perintah Terminal")
}

func msgTitleRunCommand() string { return msgTitleRunCommandFor("") }

func msgTitleFileAccessFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgTitleFileAccess, "⚠️ 跨目錄檔案存取審批", "⚠️ File Access Approval", "⚠️ 外部ファイルアクセスの承認", "⚠️ Dosya Erişim Onayı", "⚠️ Phê duyệt truy cập tệp", "⚠️ 파일 접근 승인", "⚠️ Aprovação de acesso a arquivo", "⚠️ Подтверждение доступа к файлу", "⚠️ Aprobación de acceso a archivo", "⚠️ Dateizugriff freigeben", "⚠️ Approbation d'accès au fichier", "⚠️ Persetujuan Akses File", "⚠️ อนุมัติการเข้าถึงไฟล์", "⚠️ Approvazione accesso file", "⚠️ Zatwierdzenie dostępu do pliku", "⚠️ موافقة الوصول إلى الملف", "⚠️ Підтвердження доступу до файлу", "⚠️ אישור גישה לקובץ", "⚠️ Kelulusan Akses Fail")
}

func msgTitleFileAccess() string { return msgTitleFileAccessFor("") }

func msgTitleProceedFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgTitleProceed, "📋 方案已就緒，等待確認", "📋 Plan Ready to Proceed", "📋 計画の確認待ち", "📋 Plan Onaya Hazır", "📋 Kế hoạch đã sẵn sàng", "📋 계획 준비 완료 · 진행 대기", "📋 Plano pronto para prosseguir", "📋 План готов — ожидает подтверждения", "📋 Plan listo para continuar", "📋 Plan bereit zum Fortfahren", "📋 Plan prêt à continuer", "📋 Rencana Siap Dilanjutkan", "📋 แผนพร้อมดำเนินการต่อ", "📋 Piano pronto per procedere", "📋 Plan gotowy do kontynuacji", "📋 الخطة جاهزة للمتابعة", "📋 План готовий — очікує підтвердження", "📋 התוכנית מוכנה להמשך", "📋 Pelan Sedia untuk Diteruskan")
}

func msgTitleProceed() string { return msgTitleProceedFor("") }

func msgTitleCompletedFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgTitleCompleted, "🎉 Antigravity 任務已完成", "🎉 Antigravity Task Completed", "🎉 Antigravity タスク完了", "🎉 Antigravity Görevi Tamamlandı", "🎉 Tác vụ Antigravity đã hoàn tất", "🎉 Antigravity 작업 완료", "🎉 Tarefa do Antigravity concluída", "🎉 Задача Antigravity выполнена", "🎉 Tarea de Antigravity completada", "🎉 Antigravity-Aufgabe abgeschlossen", "🎉 Tâche Antigravity terminée", "🎉 Tugas Antigravity Selesai", "🎉 งาน Antigravity เสร็จสิ้น", "🎉 Attività Antigravity completata", "🎉 Zadanie Antigravity ukończone", "🎉 اكتملت مهمة Antigravity", "🎉 Завдання Antigravity виконано", "🎉 משימת Antigravity הושלמה", "🎉 Tugas Antigravity Selesai")
}

func msgTitleCompleted() string { return msgTitleCompletedFor("") }

func msgTitleFailedFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgTitleFailed, "❌ Antigravity 任務執行失敗", "❌ Antigravity Task Failed", "❌ Antigravity タスク失敗", "❌ Antigravity Görevi Başarısız", "❌ Tác vụ Antigravity thất bại", "❌ Antigravity 작업 실패", "❌ Falha na tarefa do Antigravity", "❌ Ошибка задачи Antigravity", "❌ Error en la tarea de Antigravity", "❌ Antigravity-Aufgabe fehlgeschlagen", "❌ Échec de la tâche Antigravity", "❌ Tugas Antigravity Gagal", "❌ งาน Antigravity ล้มเหลว", "❌ Attività Antigravity non riuscita", "❌ Zadanie Antigravity nie powiodło się", "❌ فشلت مهمة Antigravity", "❌ Помилка завдання Antigravity", "❌ משימת Antigravity נכשלה", "❌ Tugas Antigravity Gagal")
}

func msgTitleFailed() string { return msgTitleFailedFor("") }

func msgTitleCockpitOfflineFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgTitleCockpitOffline, "⚠️ 座艙助手未能啟動", "⚠️ Cockpit Tools Offline", "⚠️ Cockpit Tools 起動失敗", "⚠️ Cockpit Tools Çevrimdışı", "⚠️ Cockpit Tools ngoại tuyến", "⚠️ Cockpit Tools 오프라인", "⚠️ Cockpit Tools offline", "⚠️ Cockpit Tools не в сети", "⚠️ Cockpit Tools sin conexión", "⚠️ Cockpit Tools offline", "⚠️ Cockpit Tools hors ligne", "⚠️ Cockpit Tools Offline", "⚠️ Cockpit Tools ออฟไลน์", "⚠️ Cockpit Tools offline", "⚠️ Cockpit Tools offline", "⚠️ Cockpit Tools غير متصل", "⚠️ Cockpit Tools офлайн", "⚠️ Cockpit Tools לא מקוון", "⚠️ Cockpit Tools Luar Talian")
}

func msgTitleCockpitOffline() string { return msgTitleCockpitOfflineFor("") }

func msgTitleCockpitTimeoutFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), "⚠️ 座舱助手响应超时", "⚠️ 座艙助手回應逾時", "⚠️ Cockpit Tools Timed Out", "⚠️ Cockpit Tools 応答タイムアウト", "⚠️ Cockpit Tools Zaman Aşımı", "⚠️ Cockpit Tools hết thời gian phản hồi", "⚠️ Cockpit Tools 응답 시간 초과", "⚠️ Tempo limite do Cockpit Tools", "⚠️ Тайм-аут Cockpit Tools", "⚠️ Tiempo agotado en Cockpit Tools", "⚠️ Zeitüberschreitung bei Cockpit Tools", "⚠️ Délai dépassé pour Cockpit Tools", "⚠️ Cockpit Tools Kehabisan Waktu", "⚠️ Cockpit Tools หมดเวลาการตอบสนอง", "⚠️ Timeout di Cockpit Tools", "⚠️ Przekroczono limit czasu Cockpit Tools", "⚠️ انتهت مهلة Cockpit Tools", "⚠️ Тайм-аут Cockpit Tools", "⚠️ תם הזמן הקצוב ל-Cockpit Tools", "⚠️ Masa Tamat Cockpit Tools")
}

func msgBodyWorkflowDescFor(lang, desc string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), "编排工作流申请执行：%s", "編排工作流申請執行：%s", "Workflow requests execution: %s", "ワークフロー実行リクエスト: %s", "İş akışı çalıştırma izni istiyor: %s", "Quy trình yêu cầu thực thi: %s", "워크플로 실행 요청: %s", "O fluxo solicita execução: %s", "Сценарий запрашивает выполнение: %s", "El flujo solicita ejecución: %s", "Workflow fordert Ausführung an: %s", "Le workflow demande l'exécution : %s", "Alur kerja meminta eksekusi: %s", "เวิร์กโฟลว์ขออนุญาตดำเนินการ: %s", "Il workflow richiede l'esecuzione: %s", "Przepływ pracy żąda wykonania: %s", "يطلب سير العمل التنفيذ: %s", "Робочий процес запитує виконання: %s", "תהליך העבודה מבקש הרצה: %s", "Aliran kerja memohon pelaksanaan: %s", desc)
}

func msgBodyWorkflowDesc(desc string) string { return msgBodyWorkflowDescFor("", desc) }

func msgBodyWorkflowTitleFor(lang, title string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), "动态工作流申请执行：%s", "動態工作流申請執行：%s", "Workflow requests approval: %s", "ワークフロー承認待ち: %s", "İş akışı onay bekliyor: %s", "Quy trình chờ phê duyệt: %s", "워크플로 승인 대기: %s", "O fluxo aguarda aprovação: %s", "Сценарий ждёт подтверждения: %s", "El flujo solicita aprobación: %s", "Workflow wartet auf Freigabe: %s", "Le workflow demande une approbation : %s", "Alur kerja menunggu persetujuan: %s", "เวิร์กโฟลว์รอการอนุมัติ: %s", "Il workflow richiede approvazione: %s", "Przepływ pracy wymaga zatwierdzenia: %s", "يطلب سير العمل الموافقة: %s", "Робочий процес очікує підтвердження: %s", "תהליך העבודה מבקש אישור: %s", "Aliran kerja memohon kelulusan: %s", title)
}

func msgBodyWorkflowTitle(title string) string { return msgBodyWorkflowTitleFor("", title) }

func msgBodyCommandFor(lang, target string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyCommand, "Agent 申請執行指令: %s", "Agent wants to run command: %s", "Agent がコマンド実行を要求: %s", "Agent komut çalıştırmak istiyor: %s", "Agent muốn chạy lệnh: %s", "Agent가 명령 실행을 요청했습니다: %s", "O Agent quer executar o comando: %s", "Агент хочет выполнить команду: %s", "El agente quiere ejecutar el comando: %s", "Agent möchte Befehl ausführen: %s", "L'agent souhaite exécuter la commande : %s", "Agent ingin menjalankan perintah: %s", "Agent ต้องการรันคำสั่ง: %s", "L'agente vuole eseguire il comando: %s", "Agent chce uruchomić polecenie: %s", "يطلب الوكيل تشغيل الأمر: %s", "Агент хоче виконати команду: %s", "הסוכן מבקש להריץ פקודה: %s", "Agent ingin menjalankan perintah: %s", target)
}

func msgBodyCommand(target string) string { return msgBodyCommandFor("", target) }

func msgBodyWriteFileFor(lang, target string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyWriteFile, "Agent 申請修改檔案: %s", "Agent wants to edit file: %s", "Agent がファイル編集を要求: %s", "Agent dosyayı düzenlemek istiyor: %s", "Agent muốn chỉnh sửa tệp: %s", "Agent가 파일 수정을 요청했습니다: %s", "O Agent quer editar o arquivo: %s", "Агент хочет изменить файл: %s", "El agente quiere editar el archivo: %s", "Agent möchte Datei bearbeiten: %s", "L'agent souhaite modifier le fichier : %s", "Agent ingin mengedit file: %s", "Agent ต้องการแก้ไขไฟล์: %s", "L'agente vuole modificare il file: %s", "Agent chce edytować plik: %s", "يطلب الوكيل تعديل الملف: %s", "Агент хоче змінити файл: %s", "הסוכן מבקש לערוך קובץ: %s", "Agent ingin menyunting fail: %s", target)
}

func msgBodyWriteFile(target string) string { return msgBodyWriteFileFor("", target) }

func msgBodyReadFileFor(lang, target string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyReadFile, "Agent 申請讀取外部檔案: %s", "Agent wants to read file: %s", "Agent が外部ファイル閲覧を要求: %s", "Agent harici dosya okumak istiyor: %s", "Agent muốn đọc tệp: %s", "Agent가 외부 파일 읽기를 요청했습니다: %s", "O Agent quer ler o arquivo: %s", "Агент хочет прочитать файл: %s", "El agente quiere leer el archivo: %s", "Agent möchte Datei lesen: %s", "L'agent souhaite lire le fichier : %s", "Agent ingin membaca file: %s", "Agent ต้องการอ่านไฟล์: %s", "L'agente vuole leggere il file: %s", "Agent chce odczytać plik: %s", "يطلب الوكيل قراءة الملف: %s", "Агент хоче прочитати файл: %s", "הסוכן מבקש לקרוא קובץ: %s", "Agent ingin membaca fail: %s", target)
}

func msgBodyReadFile(target string) string { return msgBodyReadFileFor("", target) }

func msgBodyApprovalFor(lang, desc string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyApproval, "Agent 請求審批: %s", "Agent requests approval: %s", "Agent が承認を要求: %s", "Agent onay istiyor: %s", "Agent yêu cầu phê duyệt: %s", "Agent가 승인을 요청했습니다: %s", "O Agent solicita aprovação: %s", "Агент запрашивает подтверждение: %s", "El agente solicita aprobación: %s", "Agent fordert Freigabe an: %s", "L'agent demande une approbation : %s", "Agent meminta persetujuan: %s", "Agent ขออนุมัติ: %s", "L'agente richiede approvazione: %s", "Agent prosi o zatwierdzenie: %s", "يطلب الوكيل الموافقة: %s", "Агент запитує підтвердження: %s", "הסוכן מבקש אישור: %s", "Agent memohon kelulusan: %s", desc)
}

func msgBodyApproval(desc string) string { return msgBodyApprovalFor("", desc) }

func msgBodyGenericActionFor(lang, action, target string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyGenericAction, "Agent 申請 %s 操作: %s", "Agent requests %s: %s", "Agent が %s 操作を要求: %s", "Agent %s işlemi istiyor: %s", "Agent yêu cầu %s: %s", "Agent가 %s 작업을 요청했습니다: %s", "O Agent solicita %s: %s", "Агент запрашивает %s: %s", "El agente solicita %s: %s", "Agent fordert %s an: %s", "L'agent demande %s : %s", "Agent meminta %s: %s", "Agent ขอดำเนินการ %s: %s", "L'agente richiede %s: %s", "Agent żąda %s: %s", "يطلب الوكيل %s: %s", "Агент запитує %s: %s", "הסוכן מבקש %s: %s", "Agent memohon %s: %s", action, target)
}

func msgBodyGenericAction(action, target string) string {
	return msgBodyGenericActionFor("", action, target)
}

func msgBodyQuestionFor(lang, q string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyQuestion, "Agent 提出了新問題: %s", "Agent asked a question: %s", "Agent から質問があります: %s", "Agent bir soru sordu: %s", "Agent đã đặt câu hỏi: %s", "Agent가 질문을 남겼습니다: %s", "O Agent fez uma pergunta: %s", "Агент задал вопрос: %s", "El agente hizo una pregunta: %s", "Agent hat eine Frage gestellt: %s", "L'agent a posé une question : %s", "Agent mengajukan pertanyaan: %s", "Agent ถามคำถาม: %s", "L'agente ha posto una domanda: %s", "Agent zadał pytanie: %s", "طرح الوكيل سؤالاً: %s", "Агент поставив запитання: %s", "הסוכן שאל שאלה: %s", "Agent mengemukakan soalan: %s", q)
}

func msgBodyQuestion(q string) string { return msgBodyQuestionFor("", q) }

func msgBodyAccessFileFor(lang, target string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyAccessFile, "Agent 申請存取外部檔案: %s", "Agent wants to access file: %s", "Agent が外部ファイルアクセスを要求: %s", "Agent harici dosyaya erişmek istiyor: %s", "Agent muốn truy cập tệp: %s", "Agent가 외부 파일 접근을 요청했습니다: %s", "O Agent quer acessar o arquivo: %s", "Агент запрашивает доступ к файлу: %s", "El agente quiere acceder al archivo: %s", "Agent möchte auf Datei zugreifen: %s", "L'agent souhaite accéder au fichier : %s", "Agent ingin mengakses file: %s", "Agent ต้องการเข้าถึงไฟล์: %s", "L'agente vuole accedere al file: %s", "Agent chce uzyskać dostęp do pliku: %s", "يطلب الوكيل الوصول إلى الملف: %s", "Агент запитує доступ до файлу: %s", "הסוכן מבקש גישה לקובץ: %s", "Agent ingin mengakses fail: %s", target)
}

func msgBodyAccessFile(target string) string { return msgBodyAccessFileFor("", target) }

func msgBodyWaitingFor(lang, title string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyWaiting, "Agent 正在等待您的操作: %s", "Agent is waiting for you: %s", "Agent が操作を待っています: %s", "Agent işleminizi bekliyor: %s", "Agent đang chờ bạn thao tác: %s", "Agent가 응답을 기다리고 있습니다: %s", "O Agent está aguardando você: %s", "Агент ждёт вашего ответа: %s", "El agente te está esperando: %s", "Agent wartet auf dich: %s", "L'agent attend votre action : %s", "Agent menunggu tindakan Anda: %s", "Agent กำลังรอการตอบกลับจากคุณ: %s", "L'agente attende la tua azione: %s", "Agent czeka na Twoje działanie: %s", "الوكيل بانتظارك: %s", "Агент чекає на вашу дію: %s", "הסוכן ממתין לך: %s", "Agent sedang menunggu tindakan anda: %s", title)
}

func msgBodyWaiting(title string) string { return msgBodyWaitingFor("", title) }

func msgBodyProceedFor(lang, plan string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyProceed, "「%s」已完成編寫，等待您點擊 Proceed 確認以繼續執行。", "\"%s\" is ready — tap Proceed to continue.", "「%s」の計画が完了しました。Proceed をタップして続行してください。", "\"%s\" hazır — devam etmek için Proceed'e dokunun.", "\"%s\" đã sẵn sàng — nhấn Tiếp tục để tiếp tục.", "\"%s\" 계획이 준비되었어요. 계속을 눌러 진행해 주세요.", "\"%s\" está pronto — toque em Continuar para prosseguir.", "«%s» готов — нажмите Proceed, чтобы продолжить.", "\"%s\" está listo — toca Proceed para continuar.", "„%s“ ist bereit — tippe auf Proceed, um fortzufahren.", "« %s » est prêt — appuyez sur Proceed pour continuer.", "\"%s\" siap — ketuk Proceed untuk melanjutkan.", "\"%s\" พร้อมแล้ว — แตะ Proceed เพื่อดำเนินการต่อ", "\"%s\" è pronto — tocca Proceed per continuare.", "„%s” jest gotowy — stuknij Proceed, aby kontynuować.", "«%s» جاهز — انقر للمتابعة.", "«%s» готовий — натисніть Proceed, щоб продовжити.", "\"%s\" מוכנה — הקישו Proceed כדי להמשיך.", "\"%s\" sedia — ketik Proceed untuk meneruskan.", plan)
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
	return i18n.Sprintf20For(resolved, MsgBodyCompleted, "「%s」已順利執行完畢，共執行 %d 個步驟。", "\"%s\" finished (%d steps).", "「%s」が完了しました（全 %d ステップ）。", "\"%s\" tamamlandı (%d adım).", "\"%s\" đã hoàn tất (%d bước).", "\"%s\" 작업이 완료되었어요 (총 %d단계).", "\"%s\" concluída (%d etapas).", "«%s» завершено (шагов: %d).", "\"%s\" finalizó (%d pasos).", "„%s“ abgeschlossen (%d Schritte).", "« %s » terminé (%d étapes).", "\"%s\" selesai (%d langkah).", "\"%s\" เสร็จสิ้น (%d ขั้นตอน)", "\"%s\" completata (%d passaggi).", "„%s” ukończono (%d kroków).", "اكتملت «%s» (%d خطوات).", "«%s» завершено (%d кроків).", "\"%s\" הושלמה (%d שלבים).", "\"%s\" selesai (%d langkah).", task, steps)
}

func msgBodyCompleted(task string, steps int) string { return msgBodyCompletedFor("", task, steps) }

func msgBodyFailedFor(lang, task string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), MsgBodyFailed, "「%s」執行出現異常或已被終止。", "\"%s\" encountered an error or was stopped.", "「%s」でエラーが発生したか停止されました。", "\"%s\" hata verdi veya durduruldu.", "\"%s\" gặp lỗi hoặc đã bị dừng.", "\"%s\"에서 오류가 발생했거나 중단되었습니다.", "\"%s\" encontrou um erro ou foi interrompida.", "«%s» завершилась с ошибкой или была остановлена.", "\"%s\" encontró un error o se detuvo.", "„%s“ ist auf einen Fehler gestoßen oder wurde gestoppt.", "« %s » a rencontré une erreur ou a été arrêté.", "\"%s\" mengalami error atau dihentikan.", "\"%s\" พบข้อผิดพลาดหรือถูกหยุดแล้ว", "\"%s\" ha riscontrato un errore o è stata interrotta.", "„%s” napotkało błąd lub zostało zatrzymane.", "واجهت «%s» خطأ أو تم إيقافها.", "«%s» завершилося з помилкою або було зупинено.", "\"%s\" נתקלה בשגיאה או הופסקה.", "\"%s\" mengalami ralat atau telah dihentikan.", task)
}

func msgBodyFailed(task string) string { return msgBodyFailedFor("", task) }

func msgBodyCockpitOfflineFor(lang string) string {
	return msgBodyCockpitOfflinePortFor(lang, 18081)
}

func msgBodyCockpitOfflinePortFor(lang string, port int) string {
	return i18n.Sprintf20For(
		i18n.ResolveLang(lang),
		"Cockpit Tools 自动拉起 2 轮后仍无法连接 (127.0.0.1:%d)，账号配额自动刷新已暂停。",
		"Cockpit Tools 自動啟動 2 輪後仍無法連線 (127.0.0.1:%d)，帳號額度自動重新整理已暫停。",
		"Cockpit Tools could not be reached after 2 relaunch attempts (127.0.0.1:%d); auto-refresh paused.",
		"Cockpit Tools に2回再起動を試みましたが接続できません (127.0.0.1:%d)。自動更新を一時停止しました。",
		"Cockpit Tools 2 yeniden başlatma denemesinden sonra ulaşılamadı (127.0.0.1:%d); kota otomatik yenileme duraklatıldı.",
		"Không thể kết nối Cockpit Tools sau 2 lần khởi động lại (127.0.0.1:%d); đã tạm dừng tự động làm mới hạn mức.",
		"2회 재시작 후에도 Cockpit Tools에 연결할 수 없습니다 (127.0.0.1:%d). 할당량 자동 새로고침이 일시 중지되었습니다.",
		"Não foi possível conectar ao Cockpit Tools após 2 tentativas (127.0.0.1:%d); a atualização automática de cota foi pausada.",
		"Не удалось подключиться к Cockpit Tools после 2 перезапусков (127.0.0.1:%d); автообновление квот приостановлено.",
		"No se pudo conectar con Cockpit Tools tras 2 reinicios (127.0.0.1:%d); la actualización automática de cuotas está en pausa.",
		"Cockpit Tools war nach 2 Neustartversuchen nicht erreichbar (127.0.0.1:%d); automatische Kontingentaktualisierung pausiert.",
		"Impossible de joindre Cockpit Tools après 2 relances (127.0.0.1:%d) ; l'actualisation automatique est en pause.",
		"Cockpit Tools tidak dapat dijangkau setelah 2 kali peluncuran ulang (127.0.0.1:%d); pembaruan otomatis dijeda.",
		"ไม่สามารถเชื่อมต่อ Cockpit Tools ได้หลังจากเปิดใหม่ 2 ครั้ง (127.0.0.1:%d) ระบบจึงหยุดรีเฟรชอัตโนมัติชั่วคราว",
		"Impossibile raggiungere Cockpit Tools dopo 2 tentativi di riavvio (127.0.0.1:%d); aggiornamento automatico in pausa.",
		"Nie udało się połączyć z Cockpit Tools po 2 próbach ponownego uruchomienia (127.0.0.1:%d); automatyczne odświeżanie wstrzymane.",
		"تعذّر الوصول إلى Cockpit Tools بعد محاولتي إعادة تشغيل (127.0.0.1:%d)؛ تم إيقاف التحديث التلقائي مؤقتاً.",
		"Не вдалося підключитися до Cockpit Tools після 2 спроб перезапуску (127.0.0.1:%d); автооновлення призупинено.",
		"לא ניתן היה להגיע אל Cockpit Tools לאחר 2 ניסיונות הפעלה מחדש (127.0.0.1:%d); הרענון האוטומטי הושהה.",
		"Cockpit Tools tidak dapat dihubungi selepas 2 cubaan lancaran semula (127.0.0.1:%d); muat semula automatik dijeda.",
		port,
	)
}

func msgBodyCockpitTimeoutPortFor(lang string, port int) string {
	return i18n.Sprintf20For(
		i18n.ResolveLang(lang),
		"Cockpit Tools (127.0.0.1:%d) 连续响应超时，账号配额自动刷新已暂停。",
		"Cockpit Tools (127.0.0.1:%d) 連續回應逾時，帳號額度自動重新整理已暫停。",
		"Cockpit Tools (127.0.0.1:%d) repeatedly timed out; quota auto-refresh paused.",
		"Cockpit Tools (127.0.0.1:%d) の応答が連続でタイムアウトしました。自動更新を一時停止しました。",
		"Cockpit Tools (127.0.0.1:%d) art arda zaman aşımına uğradı; kota otomatik yenileme duraklatıldı.",
		"Cockpit Tools (127.0.0.1:%d) liên tục hết thời gian phản hồi; đã tạm dừng tự động làm mới hạn mức.",
		"Cockpit Tools (127.0.0.1:%d) 응답이 연속으로 시간 초과되었습니다. 할당량 자동 새로고침이 일시 중지되었습니다.",
		"Cockpit Tools (127.0.0.1:%d) atingiu o tempo limite repetidamente; a atualização automática de cota foi pausada.",
		"Cockpit Tools (127.0.0.1:%d) многократно превысил время ожидания; автообновление квот приостановлено.",
		"Cockpit Tools (127.0.0.1:%d) agotó el tiempo de espera repetidamente; actualización automática de cuotas en pausa.",
		"Zeitüberschreitung bei Cockpit Tools (127.0.0.1:%d); automatische Kontingentaktualisierung pausiert.",
		"Cockpit Tools (127.0.0.1:%d) n'a pas répondu à temps de façon répétée ; l'actualisation automatique des quotas est en pause.",
		"Cockpit Tools (127.0.0.1:%d) berulang kali kehabisan waktu; pembaruan kuota otomatis dijeda.",
		"Cockpit Tools (127.0.0.1:%d) หมดเวลาตอบสนองซ้ำหลายครั้ง ระบบจึงหยุดรีเฟรชโควตาอัตโนมัติชั่วคราว",
		"Cockpit Tools (127.0.0.1:%d) ha superato ripetutamente il timeout; aggiornamento automatico delle quote in pausa.",
		"Cockpit Tools (127.0.0.1:%d) wielokrotnie przekroczył limit czasu; automatyczne odświeżanie limitów wstrzymane.",
		"انتهت مهلة Cockpit Tools (127.0.0.1:%d) بشكل متكرر؛ تم إيقاف التحديث التلقائي للحصص مؤقتاً.",
		"Cockpit Tools (127.0.0.1:%d) багаторазово перевищив час очікування; автооновлення квот призупинено.",
		"Cockpit Tools (127.0.0.1:%d) חרג מהזמן הקצוב שוב ושוב; רענון המכסות האוטומטי הושהה.",
		"Cockpit Tools (127.0.0.1:%d) berulang kali tamat masa; muat semula kuota automatik dijeda.",
		port,
	)
}

func msgBodyCockpitOffline() string { return msgBodyCockpitOfflineFor("") }

func msgDefaultPlanFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgDefaultPlan, "實施方案", "Implementation Plan", "実装計画", "Uygulama Planı", "Kế hoạch triển khai", "구현 계획", "Plano de implementação", "План реализации", "Plan de implementación", "Umsetzungsplan", "Plan d'implémentation", "Rencana Implementasi", "แผนการดำเนินการ", "Piano di implementazione", "Plan wdrożenia", "خطة التنفيذ", "План реалізації", "תוכנית יישום", "Pelan Pelaksanaan")
}

func msgDefaultPlan() string { return msgDefaultPlanFor("") }

func msgDefaultTaskFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang), MsgDefaultTask, "背景任務", "Background Task", "バックグラウンドタスク", "Arka Plan Görevi", "Tác vụ nền", "백그라운드 작업", "Tarefa em segundo plano", "Фоновая задача", "Tarea en segundo plano", "Hintergrundaufgabe", "Tâche en arrière-plan", "Tugas Latar Belakang", "งานเบื้องหลัง", "Attività in background", "Zadanie w tle", "مهمة بالخلفية", "Фонове завдання", "משימת רקע", "Tugas Latar Belakang")
}

func msgDefaultTask() string { return msgDefaultTaskFor("") }

func formatSessionPrefixFor(lang, sessionTitle, body string) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang), "【%s】%s", "【%s】%s", "[%s] %s", "【%s】%s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", sessionTitle, body)
}

func formatSessionPrefix(sessionTitle, body string) string {
	return formatSessionPrefixFor("", sessionTitle, body)
}

func msgTitleCacheMissAlertFor(lang string) string {
	return i18n.T20For(
		i18n.ResolveLang(lang),
		"⚠️ 缓存连续未命中预警",
		"⚠️ 快取連續未命中預警",
		"⚠️ Prompt Cache Miss Alert",
		"⚠️ キャッシュ連続ミス警告",
		"⚠️ Prompt Cache Kaçırma Uyarısı",
		"⚠️ Cảnh báo bỏ lỡ Prompt Cache liên tiếp",
		"⚠️ 프롬프트 캐시 연속 미스 경고",
		"⚠️ Alerta de falhas seguidas no Prompt Cache",
		"⚠️ Серия промахов Prompt Cache",
		"⚠️ Alerta de fallos seguidos de Prompt Cache",
		"⚠️ Warnung: Wiederholte Prompt-Cache-Misses",
		"⚠️ Alerte : échecs répétés du Prompt Cache",
		"⚠️ Peringatan Prompt Cache Miss Beruntun",
		"⚠️ แจ้งเตือน Prompt Cache ไม่ตรงต่อเนื่อง",
		"⚠️ Avviso Prompt Cache Miss",
		"⚠️ Ostrzeżenie o brakach Prompt Cache",
		"⚠️ تنبيه عدم تطابق ذاكرة التخزين المؤقت",
		"⚠️ Попередження про промахи Prompt Cache",
		"⚠️ התראת החטאות מטמון Prompt",
		"⚠️ Amaran Kegagalan Cache Prompt",
	)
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
	return i18n.Sprintf20For(
		resolved,
		"连续 %d 步未命中缓存（累计重算 %s 输入），可能正在加速消耗周额度，建议查看或及时中断。",
		"連續 %d 步未命中快取（累計重算 %s 輸入），可能正在加速消耗週額度，建議檢視或及時中斷。",
		"%d consecutive cache misses (%s uncached input) — weekly quota may drain faster. Check or interrupt if needed.",
		"%d ステップ連続でキャッシュ未命中（再計算入力 %s）。週間クォータを急消費している可能性があります。",
		"Art arda %d adım önbellek kaçırdı (%s önbelleksiz girdi) — haftalık kota hızlı tükenebilir. Gerekirse kontrol edin veya durdurun.",
		"%d bước liên tiếp không trúng cache (%s đầu vào chưa cache) — hạn mức tuần có thể cạn nhanh hơn. Hãy kiểm tra hoặc dừng nếu cần.",
		"%d단계 연속 캐시 미스(미캐시 입력 %s) — 주간 할당량이 빠르게 소모될 수 있습니다. 확인하거나 필요 시 중단하세요.",
		"%d falhas consecutivas de cache (%s de entrada sem cache) — a cota semanal pode acabar mais rápido. Verifique ou interrompa se necessário.",
		"%d промахов кэша подряд (%s без кэша) — недельная квота может расходоваться быстрее. Проверьте или остановите при необходимости.",
		"%d fallos de caché consecutivos (%s de entrada sin caché) — la cuota semanal podría agotarse más rápido. Revisa o detén si es necesario.",
		"%d Cache-Misses in Folge (%s uncached Input) — Wochenkontingent könnte schneller sinken. Bei Bedarf prüfen oder abbrechen.",
		"%d échecs de cache consécutifs (%s d'entrée non mise en cache) — le quota hebdomadaire risque de diminuer plus vite. Vérifiez ou interrompez si nécessaire.",
		"%d cache miss berturut-turut (%s input tanpa cache) — kuota mingguan bisa terkuras lebih cepat. Periksa atau hentikan jika perlu.",
		"พลาดแคชต่อเนื่อง %d ขั้นตอน (อินพุตที่ไม่ติดแคช %s) — โควตารายสัปดาห์อาจลดลงเร็วกว่าปกติ โปรดตรวจสอบหรือหยุดหากจำเป็น",
		"%d cache miss consecutivi (%s di input senza cache) — la quota settimanale potrebbe esaurirsi più rapidamente. Controlla o interrompi se necessario.",
		"%d kolejnych braków trafienia w cache (%s bez cache) — tygodniowy limit może wyczerpać się szybciej. Sprawdź lub przerwij w razie potrzeby.",
		"%d إخفاقات متتالية لذاكرة التخزين المؤقت (%s إدخال غير مخبّأ) — قد تنفد الحصة الأسبوعية أسرع. تحقق أو أوقف التنفيذ عند الحاجة.",
		"%d промахів кешу поспіль (%s без кешу) — тижнева квота може витрачатися швидше. Перевірте або зупиніть за потреби.",
		"%d החטאות מטמון ברצף (%s קלט ללא מטמון) — המכסה השבועית עלולה להיגמר מהר יותר. בדקו או עצרו לפי הצורך.",
		"%d kegagalan cache berturut-turut (%s input tanpa cache) — kuota mingguan mungkin berkurang lebih pantas. Semak atau hentikan jika perlu.",
		streak,
		tokensText,
	)
}

func msgBodyCacheMissAlert(streak int, tokensText string) string {
	return msgBodyCacheMissAlertFor("", streak, tokensText)
}

func msgTitleStallAlertFor(lang string) string {
	return i18n.T20For(
		i18n.ResolveLang(lang),
		"⏳ 任务长时间无进展",
		"⏳ 任務長時間無進展",
		"⏳ Task Appears Stalled",
		"⏳ タスクが停止している可能性",
		"⏳ Görev Takılmış Görünüyor",
		"⏳ Tác vụ có vẻ bị đứng",
		"⏳ 작업이 멈춘 것으로 보임",
		"⏳ A tarefa parece parada",
		"⏳ Задача, похоже, зависла",
		"⏳ La tarea parece detenida",
		"⏳ Aufgabe scheint festzustecken",
		"⏳ La tâche semble bloquée",
		"⏳ Tugas Tampak Terhenti",
		"⏳ งานดูเหมือนหยุดค้าง",
		"⏳ L'attività sembra ferma",
		"⏳ Zadanie wygląda na zawieszone",
		"⏳ تبدو المهمة متوقفة",
		"⏳ Схоже, завдання зупинилося",
		"⏳ נראה שהמשימה נתקעה",
		"⏳ Tugas Kelihatan Tersekat",
	)
}

func msgTitleStallAlert() string { return msgTitleStallAlertFor("") }

func msgBodyStallAlertFor(lang string, stalledMinutes int) string {
	return i18n.Sprintf20For(
		i18n.ResolveLang(lang),
		"已连续 %d 分钟无新输出或步骤推进，可能已卡住，点击查看或中止。",
		"已連續 %d 分鐘無新輸出或步驟推進，可能已卡住，點擊檢視或中止。",
		"No new output or step progress for %d min — it may be stuck. Tap to inspect or stop.",
		"%d 分間新しい出力やステップの進行がありません。確認または停止してください。",
		"%d dakikadır yeni çıktı veya adım ilerlemesi yok — takılmış olabilir. İncelemek veya durdurmak için dokunun.",
		"Không có đầu ra hoặc bước mới trong %d phút — tác vụ có thể đã bị kẹt. Nhấn để kiểm tra hoặc dừng.",
		"%d분 동안 새 출력이나 단계 진행이 없습니다. 멈췄을 수 있으니 눌러서 확인하거나 중단하세요.",
		"Sem nova saída ou avanço há %d min — pode estar travada. Toque para verificar ou interromper.",
		"Нет нового вывода или шагов уже %d мин — возможно, задача зависла. Нажмите, чтобы проверить или остановить.",
		"Sin nueva salida ni avances durante %d min — podría estar bloqueada. Toca para revisar o detener.",
		"Seit %d Min. keine neue Ausgabe oder Fortschritt — hängt möglicherweise. Tippen zum Prüfen oder Stoppen.",
		"Aucune nouvelle sortie ni progression depuis %d min — la tâche est peut-être bloquée. Appuyez pour inspecter ou arrêter.",
		"Tidak ada output atau progres langkah baru selama %d menit — mungkin macet. Ketuk untuk memeriksa atau menghentikan.",
		"ไม่มีเอาต์พุตหรือความคืบหน้าใหม่มา %d นาทีแล้ว — อาจค้างอยู่ แตะเพื่อตรวจสอบหรือหยุด",
		"Nessun nuovo output o avanzamento da %d min — potrebbe essersi fermata. Tocca per ispezionare o interrompere.",
		"Brak nowego wyjścia lub postępu od %d min — zadanie mogło się zawiesić. Stuknij, aby sprawdzić lub zatrzymać.",
		"لا مخرجات جديدة أو تقدم في الخطوات منذ %d دقيقة — قد تكون عالقة. انقر للفحص أو الإيقاف.",
		"Немає нового виводу чи прогресу вже %d хв — можливо, завдання зависло. Натисніть, щоб перевірити або зупинити.",
		"אין פלט חדש או התקדמות כבר %d דקות — ייתכן שהמשימה תקועה. הקישו לבדיקה או עצירה.",
		"Tiada output baharu atau kemajuan langkah selama %d min — mungkin tersekat. Ketik untuk menyemak atau menghentikan.",
		stalledMinutes,
	)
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
	return i18n.T20For(i18n.ResolveLang(lang), "Antigravity 会话", "Antigravity 對話", "Antigravity Session", "Antigravity セッション", "Antigravity Oturumu", "Phiên Antigravity", "Antigravity 세션", "Sessão do Antigravity", "Сессия Antigravity", "Sesión de Antigravity", "Antigravity-Sitzung", "Session Antigravity", "Sesi Antigravity", "เซสชัน Antigravity", "Sessione Antigravity", "Sesja Antigravity", "جلسة Antigravity", "Сесія Antigravity", "הפעלת Antigravity", "Sesi Antigravity")
}

func msgRedactedActionBodyFor(lang, kind string, isHighRisk bool) string {
	resolved := i18n.ResolveLang(lang)
	if isHighRisk {
		return i18n.T20For(resolved,
			"高危操作等待审批，请打开客户端查看详情",
			"高風險操作等待審批，請開啟用戶端檢視詳情",
			"High-risk action awaits approval. Open app to review.",
			"高リスク操作の承認待ちです。アプリで確認してください。",
			"Yüksek riskli işlem onay bekliyor. İncelemek için uygulamayı açın.",
			"Thao tác rủi ro cao đang chờ phê duyệt. Mở ứng dụng để kiểm tra.",
			"고위험 작업이 승인을 기다리고 있습니다. 앱을 열어 확인하세요.",
			"Ação de alto risco aguardando aprovação. Abra o app para revisar.",
			"Рискованное действие ждёт подтверждения. Откройте приложение для проверки.",
			"Una acción de alto riesgo espera aprobación. Abre la app para revisarla.",
			"Hochrisiko-Aktion wartet auf Freigabe. Zum Prüfen App öffnen.",
			"Action à haut risque en attente d'approbation. Ouvrez l'app pour vérifier.",
			"Tindakan berisiko tinggi menunggu persetujuan. Buka aplikasi untuk meninjau.",
			"การดำเนินการความเสี่ยงสูงรอการอนุมัติ เปิดแอปเพื่อตรวจสอบ",
			"Azione ad alto rischio in attesa di approvazione. Apri l'app per verificare.",
			"Operacja wysokiego ryzyka czeka na zatwierdzenie. Otwórz aplikację, aby sprawdzić.",
			"إجراء عالي المخاطر بانتظار الموافقة. افتح التطبيق للمراجعة.",
			"Ризикована дія очікує підтвердження. Відкрийте застосунок для перевірки.",
			"פעולה בסיכון גבוה ממתינה לאישור. פתחו את האפליקציה לבדיקה.",
			"Tindakan berisiko tinggi menunggu kelulusan. Buka apl untuk menyemak.",
		)
	}
	switch kind {
	case "ask_question":
		return i18n.T20For(resolved,
			"Agent 提出了新问题，请打开客户端查看并回复",
			"Agent 提出了新問題，請開啟用戶端檢視並回覆",
			"Agent asked a question. Open app to reply.",
			"Agent から質問があります。アプリで回答してください。",
			"Agent bir soru sordu. Yanıtlamak için uygulamayı açın.",
			"Agent đã đặt câu hỏi. Mở ứng dụng để trả lời.",
			"Agent가 질문을 남겼습니다. 앱을 열어 답변하세요.",
			"O Agent fez uma pergunta. Abra o app para responder.",
			"Агент задал вопрос. Откройте приложение, чтобы ответить.",
			"El agente hizo una pregunta. Abre la app para responder.",
			"Agent hat eine Frage gestellt. Zum Antworten App öffnen.",
			"L'agent a posé une question. Ouvrez l'app pour répondre.",
			"Agent mengajukan pertanyaan. Buka aplikasi untuk membalas.",
			"Agent ถามคำถาม เปิดแอปเพื่อตอบกลับ",
			"L'agente ha posto una domanda. Apri l'app per rispondere.",
			"Agent zadał pytanie. Otwórz aplikację, aby odpowiedzieć.",
			"طرح الوكيل سؤالاً. افتح التطبيق للرد.",
			"Агент поставив запитання. Відкрийте застосунок, щоб відповісти.",
			"הסוכן שאל שאלה. פתחו את האפליקציה כדי להשיב.",
			"Agent mengemukakan soalan. Buka apl untuk membalas.",
		)
	case "run_command", "command":
		return i18n.T20For(resolved,
			"终端命令等待审批，请打开客户端查看",
			"終端機指令等待審批，請開啟用戶端檢視",
			"Terminal command awaits approval. Open app to review.",
			"コマンド実行の承認待ちです。アプリで確認してください。",
			"Terminal komutu onay bekliyor. İncelemek için uygulamayı açın.",
			"Lệnh terminal đang chờ phê duyệt. Mở ứng dụng để kiểm tra.",
			"터미널 명령이 승인을 기다리고 있습니다. 앱을 열어 확인하세요.",
			"Comando de terminal aguardando aprovação. Abra o app para revisar.",
			"Команда терминала ждёт подтверждения. Откройте приложение для проверки.",
			"Un comando de terminal espera aprobación. Abre la app para revisarlo.",
			"Terminalbefehl wartet auf Freigabe. Zum Prüfen App öffnen.",
			"Commande terminal en attente d'approbation. Ouvrez l'app pour vérifier.",
			"Perintah terminal menunggu persetujuan. Buka aplikasi untuk meninjau.",
			"คำสั่งเทอร์มินัลรอการอนุมัติ เปิดแอปเพื่อตรวจสอบ",
			"Comando terminale in attesa di approvazione. Apri l'app per verificare.",
			"Polecenie terminala czeka na zatwierdzenie. Otwórz aplikację, aby sprawdzić.",
			"أمر طرفية بانتظار الموافقة. افتح التطبيق للمراجعة.",
			"Команда термінала очікує підтвердження. Відкрийте застосунок для перевірки.",
			"פקודת מסוף ממתינה לאישור. פתחו את האפליקציה לבדיקה.",
			"Perintah terminal menunggu kelulusan. Buka apl untuk menyemak.",
		)
	case "file_permission", "file":
		return i18n.T20For(resolved,
			"文件操作等待审批，请打开客户端查看",
			"檔案操作等待審批，請開啟用戶端檢視",
			"File access awaits approval. Open app to review.",
			"ファイル操作の承認待ちです。アプリで確認してください。",
			"Dosya erişimi onay bekliyor. İncelemek için uygulamayı açın.",
			"Quyền truy cập tệp đang chờ phê duyệt. Mở ứng dụng để kiểm tra.",
			"파일 접근이 승인을 기다리고 있습니다. 앱을 열어 확인하세요.",
			"Acesso a arquivo aguardando aprovação. Abra o app para revisar.",
			"Доступ к файлу ждёт подтверждения. Откройте приложение для проверки.",
			"El acceso a un archivo espera aprobación. Abre la app para revisarlo.",
			"Dateizugriff wartet auf Freigabe. Zum Prüfen App öffnen.",
			"Accès au fichier en attente d'approbation. Ouvrez l'app pour vérifier.",
			"Akses file menunggu persetujuan. Buka aplikasi untuk meninjau.",
			"การเข้าถึงไฟล์รอการอนุมัติ เปิดแอปเพื่อตรวจสอบ",
			"Accesso al file in attesa di approvazione. Apri l'app per verificare.",
			"Dostęp do pliku czeka na zatwierdzenie. Otwórz aplikację, aby sprawdzić.",
			"طلب وصول إلى ملف بانتظار الموافقة. افتح التطبيق للمراجعة.",
			"Доступ до файлу очікує підтвердження. Відкрийте застосунок для перевірки.",
			"גישה לקובץ ממתינה לאישור. פתחו את האפליקציה לבדיקה.",
			"Akses fail menunggu kelulusan. Buka apl untuk menyemak.",
		)
	case "workflow_approval":
		return i18n.T20For(resolved,
			"动态工作流等待审批，请打开客户端查看",
			"動態工作流等待審批，請開啟用戶端檢視",
			"Workflow awaits approval. Open app to review.",
			"ワークフローの承認待ちです。アプリで確認してください。",
			"İş akışı onay bekliyor. İncelemek için uygulamayı açın.",
			"Quy trình đang chờ phê duyệt. Mở ứng dụng để kiểm tra.",
			"워크플로가 승인을 기다리고 있습니다. 앱을 열어 확인하세요.",
			"Fluxo de trabalho aguardando aprovação. Abra o app para revisar.",
			"Сценарий ждёт подтверждения. Откройте приложение для проверки.",
			"Un flujo de trabajo espera aprobación. Abre la app para revisarlo.",
			"Workflow wartet auf Freigabe. Zum Prüfen App öffnen.",
			"Workflow en attente d'approbation. Ouvrez l'app pour vérifier.",
			"Alur kerja menunggu persetujuan. Buka aplikasi untuk meninjau.",
			"เวิร์กโฟลว์รอการอนุมัติ เปิดแอปเพื่อตรวจสอบ",
			"Workflow in attesa di approvazione. Apri l'app per verificare.",
			"Przepływ pracy czeka na zatwierdzenie. Otwórz aplikację, aby sprawdzić.",
			"سير عمل بانتظار الموافقة. افتح التطبيق للمراجعة.",
			"Робочий процес очікує підтвердження. Відкрийте застосунок для перевірки.",
			"תהליך עבודה ממתין לאישור. פתחו את האפליקציה לבדיקה.",
			"Aliran kerja menunggu kelulusan. Buka apl untuk menyemak.",
		)
	default:
		return i18n.T20For(resolved,
			"有操作等待审批，请打开客户端查看",
			"有操作等待審批，請開啟用戶端檢視",
			"An action awaits your approval. Open app to review.",
			"承認待ちの操作があります。アプリで確認してください。",
			"Bir işlem onayınızı bekliyor. İncelemek için uygulamayı açın.",
			"Có thao tác đang chờ bạn phê duyệt. Mở ứng dụng để kiểm tra.",
			"승인을 기다리는 작업이 있습니다. 앱을 열어 확인하세요.",
			"Uma ação aguarda sua aprovação. Abra o app para revisar.",
			"Действие ждёт вашего подтверждения. Откройте приложение для проверки.",
			"Una acción espera tu aprobación. Abre la app para revisarla.",
			"Eine Aktion wartet auf deine Freigabe. Zum Prüfen App öffnen.",
			"Une action attend votre approbation. Ouvrez l'app pour vérifier.",
			"Ada tindakan yang menunggu persetujuan Anda. Buka aplikasi untuk meninjau.",
			"มีการดำเนินการรอการอนุมัติจากคุณ เปิดแอปเพื่อตรวจสอบ",
			"Un'azione attende la tua approvazione. Apri l'app per verificare.",
			"Operacja czeka na Twoje zatwierdzenie. Otwórz aplikację, aby sprawdzić.",
			"هناك إجراء بانتظار موافقتك. افتح التطبيق للمراجعة.",
			"Дія очікує вашого підтвердження. Відкрийте застосунок для перевірки.",
			"פעולה ממתינה לאישורכם. פתחו את האפליקציה לבדיקה.",
			"Satu tindakan menunggu kelulusan anda. Buka apl untuk menyemak.",
		)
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
		return i18n.Sprintf20For(resolved,
			"方案已就绪（共 %d 步），请打开客户端确认 Proceed。",
			"方案已就緒（共 %d 步），請開啟用戶端確認 Proceed。",
			"Plan ready (%d steps). Open app to confirm Proceed.",
			"計画の準備が完了しました（全 %d ステップ）。アプリで Proceed を確認してください。",
			"Plan hazır (%d adım). Proceed'i onaylamak için uygulamayı açın.",
			"Kế hoạch đã sẵn sàng (%d bước). Mở ứng dụng để nhấn Tiếp tục.",
			"계획이 준비되었어요(총 %d단계). 앱을 열어 계속을 눌러 주세요.",
			"Plano pronto (%d etapas). Abra o app e toque em Continuar.",
			"План готов (шагов: %d). Откройте приложение, чтобы подтвердить Proceed.",
			"Plan listo (%d pasos). Abre la app para confirmar Proceed.",
			"Plan bereit (%d Schritte). App öffnen, um Proceed zu bestätigen.",
			"Plan prêt (%d étapes). Ouvrez l'app pour confirmer Proceed.",
			"Rencana siap (%d langkah). Buka aplikasi untuk mengonfirmasi Proceed.",
			"แผนพร้อมแล้ว (%d ขั้นตอน) เปิดแอปเพื่อยืนยัน Proceed",
			"Piano pronto (%d passaggi). Apri l'app per confermare Proceed.",
			"Plan gotowy (%d kroków). Otwórz aplikację, aby potwierdzić Proceed.",
			"الخطة جاهزة (%d خطوات). افتح التطبيق لتأكيد المتابعة.",
			"План готовий (%d кроків). Відкрийте застосунок, щоб підтвердити Proceed.",
			"התוכנית מוכנה (%d שלבים). פתחו את האפליקציה כדי לאשר Proceed.",
			"Pelan sedia (%d langkah). Buka apl untuk mengesahkan Proceed.",
			totalSteps,
		)
	}
	return i18n.T20For(resolved,
		"方案已就绪，请打开客户端确认 Proceed。",
		"方案已就緒，請開啟用戶端確認 Proceed。",
		"Plan ready. Open app to confirm Proceed.",
		"計画の準備が完了しました。アプリで Proceed を確認してください。",
		"Plan hazır. Proceed'i onaylamak için uygulamayı açın.",
		"Kế hoạch đã sẵn sàng. Mở ứng dụng để nhấn Tiếp tục.",
		"계획이 준비되었어요. 앱을 열어 계속을 눌러 주세요.",
		"Plano pronto. Abra o app e toque em Continuar.",
		"План готов. Откройте приложение, чтобы подтвердить Proceed.",
		"Plan listo. Abre la app para confirmar Proceed.",
		"Plan bereit. App öffnen, um Proceed zu bestätigen.",
		"Plan prêt. Ouvrez l'app pour confirmer Proceed.",
		"Rencana siap. Buka aplikasi untuk mengonfirmasi Proceed.",
		"แผนพร้อมแล้ว เปิดแอปเพื่อยืนยัน Proceed",
		"Piano pronto. Apri l'app per confermare Proceed.",
		"Plan gotowy. Otwórz aplikację, aby potwierdzić Proceed.",
		"الخطة جاهزة. افتح التطبيق لتأكيد المتابعة.",
		"План готовий. Відкрийте застосунок, щоб підтвердити Proceed.",
		"התוכנית מוכנה. פתחו את האפליקציה כדי לאשר Proceed.",
		"Pelan sedia. Buka apl untuk mengesahkan Proceed.",
	)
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
		return i18n.Sprintf20For(resolved,
			"任务已完成，共执行 %d 个步骤。",
			"任務已完成，共執行 %d 個步驟。",
			"Task finished (%d steps).",
			"タスクが完了しました（全 %d ステップ）。",
			"Görev tamamlandı (%d adım).",
			"Tác vụ đã hoàn tất (%d bước).",
			"작업이 완료되었어요(총 %d단계).",
			"Tarefa concluída (%d etapas).",
			"Задача выполнена (шагов: %d).",
			"Tarea finalizada (%d pasos).",
			"Aufgabe abgeschlossen (%d Schritte).",
			"Tâche terminée (%d étapes).",
			"Tugas selesai (%d langkah).",
			"งานเสร็จสิ้น (%d ขั้นตอน)",
			"Attività completata (%d passaggi).",
			"Zadanie ukończone (%d kroków).",
			"انتهت المهمة (%d خطوات).",
			"Завдання виконано (%d кроків).",
			"המשימה הושלמה (%d שלבים).",
			"Tugas selesai (%d langkah).",
			totalSteps,
		)
	}
	return i18n.T20For(resolved,
		"任务已顺利执行完毕。",
		"任務已順利執行完畢。",
		"Task finished.",
		"タスクが完了しました。",
		"Görev tamamlandı.",
		"Tác vụ đã hoàn tất.",
		"작업이 완료되었습니다.",
		"Tarefa concluída.",
		"Задача выполнена.",
		"Tarea finalizada.",
		"Aufgabe abgeschlossen.",
		"Tâche terminée.",
		"Tugas selesai.",
		"งานเสร็จสิ้นแล้ว",
		"Attività completata.",
		"Zadanie ukończone.",
		"انتهت المهمة.",
		"Завдання виконано.",
		"המשימה הושלמה.",
		"Tugas selesai.",
	)
}

func msgRedactedFailedBodyFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"任务执行出现异常或已被终止，请打开客户端查看。",
		"任務執行出現異常或已被終止，請開啟用戶端檢視。",
		"Task encountered an error or was stopped. Open app for details.",
		"タスクでエラーが発生したか停止されました。アプリで確認してください。",
		"Görev hata verdi veya durduruldu. Ayrıntılar için uygulamayı açın.",
		"Tác vụ gặp lỗi hoặc đã bị dừng. Mở ứng dụng để xem chi tiết.",
		"작업 중 오류가 발생했거나 중단되었습니다. 앱을 열어 확인하세요.",
		"A tarefa encontrou um erro ou foi interrompida. Abra o app para detalhes.",
		"Задача завершилась с ошибкой или была остановлена. Откройте приложение для подробностей.",
		"La tarea encontró un error o se detuvo. Abre la app para ver los detalles.",
		"Aufgabe ist fehlgeschlagen oder wurde gestoppt. Details in der App ansehen.",
		"La tâche a rencontré une erreur ou a été arrêtée. Ouvrez l'app pour les détails.",
		"Tugas mengalami error atau dihentikan. Buka aplikasi untuk detail.",
		"งานพบข้อผิดพลาดหรือถูกหยุดแล้ว เปิดแอปเพื่อดูรายละเอียด",
		"L'attività ha riscontrato un errore o è stata interrotta. Apri l'app per i dettagli.",
		"Zadanie napotkało błąd lub zostało zatrzymane. Otwórz aplikację, aby zobaczyć szczegóły.",
		"واجهت المهمة خطأ أو تم إيقافها. افتح التطبيق للتفاصيل.",
		"Завдання завершилося з помилкою або було зупинено. Відкрийте застосунок для деталей.",
		"המשימה נתקלה בשגיאה או הופסקה. פתחו את האפליקציה לפרטים.",
		"Tugas mengalami ralat atau telah dihentikan. Buka apl untuk butiran.",
	)
}

func msgRedactedQuotaCopyFor(lang, level string) (string, string) {
	resolved := i18n.ResolveLang(lang)
	switch level {
	case "critical":
		return i18n.T20For(resolved, "🚨 配额紧急预警", "🚨 額度緊急預警", "🚨 Critical Quota Alert", "🚨 クォータ緊急警告", "🚨 Kritik Kota Uyarısı", "🚨 Cảnh báo hạn mức khẩn cấp", "🚨 할당량 긴급 경고", "🚨 Alerta crítico de cota", "🚨 Критически низкая квота", "🚨 Alerta crítica de cuota", "🚨 Kritische Kontingentwarnung", "🚨 Alerte quota critique", "🚨 Peringatan Kuota Kritis", "🚨 แจ้งเตือนโควตาวิกฤต", "🚨 Avviso quota critica", "🚨 Krytyczny poziom limitu", "🚨 تنبيه حصة حرجة", "🚨 Критичний рівень квоти", "🚨 התראת מכסה קריטית", "🚨 Amaran Kuota Kritikal"),
			i18n.T20For(resolved, "当前配额接近耗尽，请打开客户端查看。", "目前額度接近耗盡，請開啟用戶端檢視。", "Quota is critically low. Open app for details.", "クォータ残量が極めて少なくなっています。アプリで確認してください。", "Kota kritik düzeyde düşük. Ayrıntılar için uygulamayı açın.", "Hạn mức đang ở mức rất thấp. Mở ứng dụng để xem chi tiết.", "할당량이 매우 부족합니다. 앱을 열어 확인하세요.", "A cota está criticamente baixa. Abra o app para detalhes.", "Квота почти исчерпана. Откройте приложение для подробностей.", "La cuota es críticamente baja. Abre la app para ver los detalles.", "Kontingent ist kritisch niedrig. Details in der App ansehen.", "Le quota est critique. Ouvrez l'app pour les détails.", "Kuota sangat kritis. Buka aplikasi untuk detail.", "โควตาเหลือน้อยมากในระดับวิกฤต เปิดแอปเพื่อดูรายละเอียด", "La quota è criticamente bassa. Apri l'app per i dettagli.", "Limit jest krytycznie niski. Otwórz aplikację, aby zobaczyć szczegóły.", "الحصة منخفضة بشكل حرج. افتح التطبيق للتفاصيل.", "Квота майже вичерпана. Відкрийте застосунок для деталей.", "המכסה נמוכה באופן קריטי. פתחו את האפליקציה לפרטים.", "Kuota berada pada tahap kritikal. Buka apl untuk butiran.")
	case "bonus_reset":
		return i18n.T20For(resolved, "✨ 配额状态更新", "✨ 額度狀態更新", "✨ Quota Update", "✨ クォータ更新", "✨ Kota Güncellemesi", "✨ Cập nhật hạn mức", "✨ 할당량 업데이트", "✨ Atualização de cota", "✨ Обновление квоты", "✨ Actualización de cuota", "✨ Kontingent-Update", "✨ Mise à jour du quota", "✨ Pembaruan Kuota", "✨ อัปเดตโควตา", "✨ Aggiornamento quota", "✨ Aktualizacja limitu", "✨ تحديث الحصة", "✨ Оновлення квоти", "✨ עדכון מכסה", "✨ Kemas Kini Kuota"),
			i18n.T20For(resolved, "检测到配额已刷新，请打开客户端查看。", "偵測到額度已重新整理，請開啟用戶端檢視。", "Quota has been refreshed. Open app for details.", "クォータが更新されました。アプリで確認してください。", "Kota yenilendi. Ayrıntılar için uygulamayı açın.", "Hạn mức đã được làm mới. Mở ứng dụng để xem chi tiết.", "할당량이 새로고침되었습니다. 앱을 열어 확인하세요.", "A cota foi renovada. Abra o app para detalhes.", "Квота обновилась. Откройте приложение для подробностей.", "La cuota se ha renovado. Abre la app para ver los detalles.", "Kontingent wurde aktualisiert. Details in der App ansehen.", "Le quota a été renouvelé. Ouvrez l'app pour les détails.", "Kuota telah diperbarui. Buka aplikasi untuk detail.", "รีเฟรชโควตาแล้ว เปิดแอปเพื่อดูรายละเอียด", "La quota è stata rinnovata. Apri l'app per i dettagli.", "Limit został odnowiony. Otwórz aplikację, aby zobaczyć szczegóły.", "تم تحديث الحصة. افتح التطبيق للتفاصيل.", "Квоту оновлено. Відкрийте застосунок для деталей.", "המכסה רועננה. פתחו את האפליקציה לפרטים.", "Kuota telah dimuat semula. Buka apl untuk butiran.")
	case "anomaly":
		return i18n.T20For(resolved, "⚠️ 配额消耗异常", "⚠️ 額度消耗異常", "⚠️ Quota Usage Alert", "⚠️ クォータ異常警告", "⚠️ Olağandışı Kota Kullanımı", "⚠️ Cảnh báo tiêu thụ hạn mức bất thường", "⚠️ 비정상 할당량 소모 경고", "⚠️ Alerta de uso incomum de cota", "⚠️ Аномальный расход квоты", "⚠️ Alerta de consumo inusual de cuota", "⚠️ Ungewöhnlicher Kontingentverbrauch", "⚠️ Alerte d'utilisation du quota", "⚠️ Peringatan Penggunaan Kuota", "⚠️ แจ้งเตือนการใช้โควตาผิดปกติ", "⚠️ Avviso consumo quota", "⚠️ Ostrzeżenie o zużyciu limitu", "⚠️ تنبيه استهلاك الحصة", "⚠️ Попередження про витрату квоти", "⚠️ התראת שימוש חריג במכסה", "⚠️ Amaran Penggunaan Kuota"),
			i18n.T20For(resolved, "检测到配额消耗异常，请打开客户端查看。", "偵測到額度消耗異常，請開啟用戶端檢視。", "Unusual quota usage detected. Open app for details.", "クォータの異常消費を検知しました。アプリで確認してください。", "Olağandışı kota tüketimi tespit edildi. Ayrıntılar için uygulamayı açın.", "Phát hiện mức tiêu thụ hạn mức bất thường. Mở ứng dụng để xem chi tiết.", "비정상적인 할당량 소모가 감지되었습니다. 앱을 열어 확인하세요.", "Uso incomum de cota detectado. Abra o app para detalhes.", "Обнаружен необычный расход квоты. Откройте приложение для подробностей.", "Se detectó un consumo inusual de cuota. Abre la app para ver los detalles.", "Ungewöhnlicher Kontingentverbrauch erkannt. Details in der App ansehen.", "Consommation inhabituelle du quota détectée. Ouvrez l'app pour les détails.", "Terdeteksi penggunaan kuota tidak biasa. Buka aplikasi untuk detail.", "ตรวจพบการใช้โควตาผิดปกติ เปิดแอปเพื่อดูรายละเอียด", "Rilevato consumo insolito della quota. Apri l'app per i dettagli.", "Wykryto nietypowe zużycie limitu. Otwórz aplikację, aby zobaczyć szczegóły.", "تم رصد استهلاك غير معتاد للحصة. افتح التطبيق للتفاصيل.", "Виявлено незвичне використання квоти. Відкрийте застосунок для деталей.", "זוהה שימוש חריג במכסה. פתחו את האפליקציה לפרטים.", "Penggunaan kuota luar biasa dikesan. Buka apl untuk butiran.")
	case "info", "auto_switch":
		return i18n.T20For(resolved, "🔄 账号配额状态更新", "🔄 帳號額度狀態更新", "🔄 Account Quota Update", "🔄 アカウント・クォータ更新", "🔄 Hesap Kota Güncellemesi", "🔄 Cập nhật hạn mức tài khoản", "🔄 계정 할당량 업데이트", "🔄 Atualização de cota da conta", "🔄 Обновление квоты аккаунта", "🔄 Actualización de cuota de cuenta", "🔄 Konto-Kontingent aktualisiert", "🔄 Mise à jour du quota du compte", "🔄 Pembaruan Kuota Akun", "🔄 อัปเดตโควตาบัญชี", "🔄 Aggiornamento quota account", "🔄 Aktualizacja limitu konta", "🔄 تحديث حصة الحساب", "🔄 Оновлення квоти облікового запису", "🔄 עדכון מכסת חשבון", "🔄 Kemas Kini Kuota Akaun"),
			i18n.T20For(resolved, "账号状态已更新，请打开客户端查看详情。", "帳號狀態已更新，請開啟用戶端檢視詳情。", "Account status updated. Open app for details.", "アカウント状態が更新されました。アプリで確認してください。", "Hesap durumu güncellendi. Ayrıntılar için uygulamayı açın.", "Trạng thái tài khoản đã được cập nhật. Mở ứng dụng để xem chi tiết.", "계정 상태가 업데이트되었습니다. 앱을 열어 확인하세요.", "Status da conta atualizado. Abra o app para detalhes.", "Статус аккаунта обновлён. Откройте приложение для подробностей.", "Estado de la cuenta actualizado. Abre la app para ver los detalles.", "Kontostatus aktualisiert. Details in der App ansehen.", "Statut du compte mis à jour. Ouvrez l'app pour les détails.", "Status akun diperbarui. Buka aplikasi untuk detail.", "อัปเดตสถานะบัญชีแล้ว เปิดแอปเพื่อดูรายละเอียด", "Stato account aggiornato. Apri l'app per i dettagli.", "Status konta został zaktualizowany. Otwórz aplikację, aby zobaczyć szczegóły.", "تم تحديث حالة الحساب. افتح التطبيق للتفاصيل.", "Статус облікового запису оновлено. Відкрийте застосунок для деталей.", "סטטוס החשבון עודכן. פתחו את האפליקציה לפרטים.", "Status akaun telah dikemas kini. Buka apl untuk butiran.")
	default:
		return i18n.T20For(resolved, "⚠️ 配额偏低提醒", "⚠️ 額度偏低提醒", "⚠️ Low Quota Alert", "⚠️ クォータ低下警告", "⚠️ Düşük Kota Uyarısı", "⚠️ Cảnh báo hạn mức thấp", "⚠️ 할당량 부족 알림", "⚠️ Alerta de cota baixa", "⚠️ Низкая квота", "⚠️ Alerta de cuota baja", "⚠️ Niedriges Kontingent", "⚠️ Alerte quota faible", "⚠️ Peringatan Kuota Rendah", "⚠️ แจ้งเตือนโควตาเหลือน้อย", "⚠️ Avviso quota bassa", "⚠️ Ostrzeżenie o niskim limicie", "⚠️ تنبيه انخفاض الحصة", "⚠️ Низька квота", "⚠️ התראת מכסה נמוכה", "⚠️ Amaran Kuota Rendah"),
			i18n.T20For(resolved, "当前配额偏低，请打开客户端查看。", "目前額度偏低，請開啟用戶端檢視。", "Quota is running low. Open app for details.", "クォータ残量が少なくなっています。アプリで確認してください。", "Kota azalıyor. Ayrıntılar için uygulamayı açın.", "Hạn mức đang giảm thấp. Mở ứng dụng để xem chi tiết.", "할당량이 부족해지고 있습니다. 앱을 열어 확인하세요.", "A cota está ficando baixa. Abra o app para detalhes.", "Квота на исходе. Откройте приложение для подробностей.", "La cuota se está agotando. Abre la app para ver los detalles.", "Kontingent wird knapp. Details in der App ansehen.", "Le quota est faible. Ouvrez l'app pour les détails.", "Kuota mulai menipis. Buka aplikasi untuk detail.", "โควตาเหลือน้อย เปิดแอปเพื่อดูรายละเอียด", "La quota si sta esaurendo. Apri l'app per i dettagli.", "Limit się kończy. Otwórz aplikację, aby zobaczyć szczegóły.", "أوشكت الحصة على النفاد. افتح التطبيق للتفاصيل.", "Квота закінчується. Відкрийте застосунок для деталей.", "המכסה הולכת ואוזלת. פתחו את האפליקציה לפרטים.", "Kuota semakin rendah. Buka apl untuk butiran.")
	}
}

func msgRedactedCacheMissBodyFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"检测到连续缓存未命中，请打开客户端查看详情。",
		"偵測到連續快取未命中，請開啟用戶端檢視詳情。",
		"Repeated prompt cache misses detected. Open app for details.",
		"キャッシュの連続ミスを検知しました。アプリで詳細を確認してください。",
		"Art arda önbellek kaçırmaları tespit edildi. Ayrıntılar için uygulamayı açın.",
		"Phát hiện bỏ lỡ cache liên tiếp. Mở ứng dụng để xem chi tiết.",
		"연속 캐시 미스가 감지되었습니다. 앱을 열어 확인하세요.",
		"Falhas seguidas de cache detectadas. Abra o app para detalhes.",
		"Обнаружена серия промахов кэша. Откройте приложение для подробностей.",
		"Se detectaron fallos seguidos de caché. Abre la app para ver los detalles.",
		"Wiederholte Cache-Misses erkannt. Details in der App ansehen.",
		"Échecs de cache répétés détectés. Ouvrez l'app pour les détails.",
		"Cache miss beruntun terdeteksi. Buka aplikasi untuk detail.",
		"ตรวจพบแคชไม่ตรงต่อเนื่อง เปิดแอปเพื่อดูรายละเอียด",
		"Rilevati cache miss consecutivi. Apri l'app per i dettagli.",
		"Wykryto kolejne braki trafienia w cache. Otwórz aplikację, aby zobaczyć szczegóły.",
		"تم رصد إخفاقات متتالية لذاكرة التخزين المؤقت. افتح التطبيق للتفاصيل.",
		"Виявлено серію промахів кешу. Відкрийте застосунок для деталей.",
		"זוהו החטאות מטמון רצופות. פתחו את האפליקציה לפרטים.",
		"Kegagalan cache berturut-turut dikesan. Buka apl untuk butiran.",
	)
}

func msgRedactedCockpitBodyFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"本地配额服务未能连接，请打开客户端或电脑查看。",
		"本機額度服務未能連線，請開啟用戶端或電腦檢視。",
		"Local quota service is unreachable. Open app or host to check.",
		"ローカルクォータサービスに接続できません。アプリまたはPCで確認してください。",
		"Yerel kota servisine ulaşılamıyor. Uygulamadan veya bilgisayardan kontrol edin.",
		"Không thể kết nối dịch vụ hạn mức cục bộ. Mở ứng dụng hoặc máy tính để kiểm tra.",
		"로컬 할당량 서비스에 연결할 수 없습니다. 앱이나 PC에서 확인하세요.",
		"O serviço local de cota está inacessível. Abra o app ou verifique no computador.",
		"Локальный сервис квот недоступен. Проверьте в приложении или на компьютере.",
		"El servicio local de cuotas no está disponible. Revisa la app o tu equipo.",
		"Lokaler Kontingentdienst nicht erreichbar. In der App oder am Computer prüfen.",
		"Service local de quota inaccessible. Vérifiez dans l'app ou sur l'ordinateur.",
		"Layanan kuota lokal tidak dapat dijangkau. Periksa di aplikasi atau komputer.",
		"ไม่สามารถเชื่อมต่อบริการโควตาในเครื่องได้ โปรดตรวจสอบในแอปหรือบนคอมพิวเตอร์",
		"Servizio locale delle quote non raggiungibile. Apri l'app o verifica sul computer.",
		"Lokalna usługa limitów jest nieosiągalna. Otwórz aplikację lub sprawdź na komputerze.",
		"خدمة الحصص المحلية غير متاحة. افتح التطبيق أو الجهاز المضيف للتحقق.",
		"Локальна служба квот недоступна. Перевірте в застосунку або на комп'ютері.",
		"שירות המכסות המקומי אינו זמין. פתחו את האפליקציה או בדקו במחשב.",
		"Perkhidmatan kuota tempatan tidak dapat dihubungi. Buka apl atau hos untuk menyemak.",
	)
}

func msgRedactedLiveActivityRunningTasksFor(lang string, count int) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang),
		"后台任务运行中 (%d)",
		"背景任務執行中 (%d)",
		"Running tasks (%d)",
		"バックグラウンド実行中 (%d)",
		"Çalışan görevler (%d)",
		"Tác vụ đang chạy (%d)",
		"실행 중인 작업 (%d)",
		"Tarefas em execução (%d)",
		"Фоновые задачи (%d)",
		"Tareas en curso (%d)",
		"Laufende Aufgaben (%d)",
		"Tâches en cours (%d)",
		"Tugas berjalan (%d)",
		"งานที่กำลังทำงาน (%d)",
		"Attività in corso (%d)",
		"Aktywne zadania (%d)",
		"المهام قيد التشغيل (%d)",
		"Фонові завдання (%d)",
		"משימות פעילות (%d)",
		"Tugas sedang berjalan (%d)",
		count,
	)
}

func msgRedactedLiveActivityHighRiskFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"高危操作待审批",
		"高風險操作待審批",
		"High-risk approval needed",
		"高リスク承認待ち",
		"Yüksek riskli onay bekleniyor",
		"Cần phê duyệt rủi ro cao",
		"고위험 작업 승인 필요",
		"Aprovação de alto risco",
		"Нужно подтверждение (высокий риск)",
		"Aprobación de alto riesgo",
		"Hochrisiko-Freigabe nötig",
		"Approbation haut risque requise",
		"Perlu persetujuan risiko tinggi",
		"ต้องอนุมัติความเสี่ยงสูง",
		"Approvazione ad alto rischio richiesta",
		"Wymagane zatwierdzenie wysokiego ryzyka",
		"مطلوب موافقة عالية المخاطر",
		"Потрібне підтвердження (високий ризик)",
		"נדרש אישור בסיכון גבוה",
		"Kelulusan berisiko tinggi diperlukan",
	)
}

func msgTitleCIRunSuccessFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"✅ GitHub CI 已通过",
		"✅ GitHub CI 已通過",
		"✅ GitHub CI Passed",
		"✅ GitHub CI が成功しました",
		"✅ GitHub CI Başarılı",
		"✅ GitHub CI đã thành công",
		"✅ GitHub CI 통과",
		"✅ GitHub CI aprovado",
		"✅ GitHub CI пройден",
		"✅ GitHub CI superado",
		"✅ GitHub CI erfolgreich",
		"✅ GitHub CI réussi",
		"✅ GitHub CI Berhasil",
		"✅ GitHub CI ผ่านแล้ว",
		"✅ GitHub CI superato",
		"✅ GitHub CI zakończony sukcesem",
		"✅ نجح GitHub CI",
		"✅ GitHub CI успішно пройдено",
		"✅ GitHub CI עבר בהצלחה",
		"✅ GitHub CI Berjaya",
	)
}

func msgTitleCIRunFailedFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"❌ GitHub CI 执行失败",
		"❌ GitHub CI 執行失敗",
		"❌ GitHub CI Failed",
		"❌ GitHub CI が失敗しました",
		"❌ GitHub CI Başarısız",
		"❌ GitHub CI thất bại",
		"❌ GitHub CI 실패",
		"❌ Falha no GitHub CI",
		"❌ Ошибка GitHub CI",
		"❌ Error en GitHub CI",
		"❌ GitHub CI fehlgeschlagen",
		"❌ Échec de GitHub CI",
		"❌ GitHub CI Gagal",
		"❌ GitHub CI ล้มเหลว",
		"❌ GitHub CI non riuscito",
		"❌ GitHub CI nie powiódł się",
		"❌ فشل GitHub CI",
		"❌ Помилка GitHub CI",
		"❌ GitHub CI נכשל",
		"❌ GitHub CI Gagal",
	)
}

func msgTitleCIRunCompletedFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"ℹ️ GitHub CI 已结束",
		"ℹ️ GitHub CI 已結束",
		"ℹ️ GitHub CI Finished",
		"ℹ️ GitHub CI が終了しました",
		"ℹ️ GitHub CI Tamamlandı",
		"ℹ️ GitHub CI đã kết thúc",
		"ℹ️ GitHub CI 종료",
		"ℹ️ GitHub CI finalizado",
		"ℹ️ GitHub CI завершён",
		"ℹ️ GitHub CI finalizado",
		"ℹ️ GitHub CI beendet",
		"ℹ️ GitHub CI terminé",
		"ℹ️ GitHub CI Selesai",
		"ℹ️ GitHub CI สิ้นสุดแล้ว",
		"ℹ️ GitHub CI terminato",
		"ℹ️ GitHub CI zakończony",
		"ℹ️ انتهى GitHub CI",
		"ℹ️ GitHub CI завершено",
		"ℹ️ GitHub CI הסתיים",
		"ℹ️ GitHub CI Selesai",
	)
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
		return i18n.T20For(i18n.ResolveLang(lang),
			"您订阅的 GitHub Actions 构建失败，请打开 Multigravity 查看日志。",
			"您訂閱的 GitHub Actions 建置失敗，請開啟 Multigravity 查看日誌。",
			"Your watched GitHub Actions workflow failed. Open Multigravity to inspect.",
			"監視中の GitHub Actions ワークフローが失敗しました。Multigravity で確認してください。",
			"Takip ettiğiniz GitHub Actions iş akışı başarısız oldu. İncelemek için Multigravity'yi açın.",
			"Quy trình GitHub Actions bạn theo dõi đã thất bại. Mở Multigravity để xem chi tiết.",
			"구독 중인 GitHub Actions 워크플로가 실패했습니다. Multigravity에서 확인하세요.",
			"O workflow do GitHub Actions monitorado falhou. Abra o Multigravity para ver.",
			"Отслеживаемый workflow GitHub Actions завершился с ошибкой. Откройте Multigravity.",
			"El flujo de GitHub Actions que sigues falló. Abre Multigravity para revisarlo.",
			"Dein beobachteter GitHub-Actions-Workflow ist fehlgeschlagen. Öffne Multigravity.",
			"Le workflow GitHub Actions suivi a échoué. Ouvrez Multigravity pour vérifier.",
			"Workflow GitHub Actions yang dipantau gagal. Buka Multigravity untuk memeriksa.",
			"เวิร์กโฟลว์ GitHub Actions ที่ติดตามล้มเหลว เปิด Multigravity เพื่อตรวจสอบ",
			"Il workflow GitHub Actions monitorato non è riuscito. Apri Multigravity.",
			"Obserwowany workflow GitHub Actions nie powiódł się. Otwórz Multigravity.",
			"فشل سير عمل GitHub Actions المتابع. افتح Multigravity للمعاينة.",
			"Відстежуваний workflow GitHub Actions завершився помилкою. Відкрийте Multigravity.",
			"תהליך ה-GitHub Actions במעקב נכשל. פתח את Multigravity לבדיקה.",
			"Aliran kerja GitHub Actions yang dipantau gagal. Buka Multigravity untuk semakan.",
		)
	}
	return i18n.T20For(i18n.ResolveLang(lang),
		"您订阅的 GitHub Actions 构建已完成，请打开 Multigravity 查看结果。",
		"您訂閱的 GitHub Actions 建置已完成，請開啟 Multigravity 查看結果。",
		"Your watched GitHub Actions workflow finished. Open Multigravity to inspect.",
		"監視中の GitHub Actions ワークフローが完了しました。Multigravity で確認してください。",
		"Takip ettiğiniz GitHub Actions iş akışı tamamlandı. İncelemek için Multigravity'yi açın.",
		"Quy trình GitHub Actions bạn theo dõi đã hoàn tất. Mở Multigravity để xem kết quả.",
		"구독 중인 GitHub Actions 워크플로가 완료되었습니다. Multigravity에서 확인하세요.",
		"O workflow do GitHub Actions monitorado foi concluído. Abra o Multigravity.",
		"Отслеживаемый workflow GitHub Actions завершён. Откройте Multigravity.",
		"El flujo de GitHub Actions que sigues finalizó. Abre Multigravity para verlo.",
		"Dein beobachteter GitHub-Actions-Workflow wurde abgeschlossen. Öffne Multigravity.",
		"Le workflow GitHub Actions suivi est terminé. Ouvrez Multigravity.",
		"Workflow GitHub Actions yang dipantau telah selesai. Buka Multigravity.",
		"เวิร์กโฟลว์ GitHub Actions ที่ติดตามเสร็จสิ้นแล้ว เปิด Multigravity เพื่อดูผลลัพธ์",
		"Il workflow GitHub Actions monitorato è terminato. Apri Multigravity.",
		"Obserwowany workflow GitHub Actions został zakończony. Otwórz Multigravity.",
		"اكتمل سير عمل GitHub Actions المتابع. افتح Multigravity للاطلاع.",
		"Відстежуваний workflow GitHub Actions завершено. Відкрийте Multigravity.",
		"תהליך ה-GitHub Actions במעקב הושלם. פתח את Multigravity לצפייה.",
		"Aliran kerja GitHub Actions yang dipantau selesai. Buka Multigravity untuk hasil.",
	)
}

func msgTitleAutoCompactSuggestedFor(lang string) string {
	return i18n.T20For(
		i18n.ResolveLang(lang),
		"🗜️ 建议压缩上下文",
		"🗜️ 建議壓縮上下文",
		"🗜️ Context Compact Recommended",
		"🗜️ コンテキスト圧縮のおすすめ",
		"🗜️ Bağlam Sıkıştırma Önerisi",
		"🗜️ Gợi ý nén ngữ cảnh",
		"🗜️ 컨텍스트 압축 권장",
		"🗜️ Recomendação de compactação",
		"🗜️ Рекомендуется сжать контекст",
		"🗜️ Se recomienda compactar el contexto",
		"🗜️ Kontext-Komprimierung empfohlen",
		"🗜️ Compression du contexte recommandée",
		"🗜️ Disarankan padatkan konteks",
		"🗜️ แนะนำให้บีบอัดบริบท",
		"🗜️ Compattazione contesto consigliata",
		"🗜️ Zalecana kompaktacja kontekstu",
		"🗜️ يُنصح بضغط السياق",
		"🗜️ Рекомендується стиснути контекст",
		"🗜️ מומלץ לדחוס את ההקשר",
		"🗜️ Cadangan pemadatan konteks",
	)
}

func msgBodyAutoCompactThresholdFor(lang string, pct int, tokensText string) string {
	return i18n.Sprintf20For(
		i18n.ResolveLang(lang),
		"上下文已达 %d%%（%s），轻点下方按钮即可一键压缩节省额度。",
		"上下文已達 %d%%（%s），輕點下方按鈕即可一鍵壓縮節省額度。",
		"Context reached %d%% (%s). Tap Compact Now to save quota.",
		"コンテキストが %d%%（%s）に達しました。タップしてすぐ圧縮し枠を節約できます。",
		"Bağlam %%%d (%s) seviyesine ulaştı. Kota tasarrufu için Şimdi Sıkıştır'a dokunun.",
		"Ngữ cảnh đã đạt %d%% (%s). Chạm Nén ngay để tiết kiệm hạn mức.",
		"컨텍스트가 %d%%(%s)에 도달했습니다. 지금 압축을 눌러 할당량을 절약하세요.",
		"O contexto atingiu %d%% (%s). Toque em Compactar agora para economizar cota.",
		"Контекст достиг %d%% (%s). Нажмите «Сжать сейчас», чтобы сэкономить квоту.",
		"El contexto alcanzó %d%% (%s). Toca Compactar ahora para ahorrar cuota.",
		"Kontext hat %d%% (%s) erreicht. Tippe auf Jetzt komprimieren, um Kontingent zu sparen.",
		"Le contexte atteint %d%% (%s). Appuyez sur Compacter maintenant pour économiser le quota.",
		"Konteks mencapai %d%% (%s). Ketuk Padatkan sekarang untuk menghemat kuota.",
		"บริบทถึง %d%% (%s) แล้ว แตะบีบอัดตอนนี้เพื่อประหยัดโควตา",
		"Il contesto ha raggiunto il %d%% (%s). Tocca Compatta ora per risparmiare quota.",
		"Kontekst osiągnął %d%% (%s). Kliknij Kompaktuj teraz, aby oszczędzić limit.",
		"وصل السياق إلى %d%% (%s). اضغط «ضغط الآن» لتوفير الحصة.",
		"Контекст досяг %d%% (%s). Натисніть «Стиснути зараз», щоб заощадити квоту.",
		"ההקשר הגיע ל-%d%% (%s). הקישו «דחוס עכשיו» כדי לחסוך מכסה.",
		"Konteks mencecah %d%% (%s). Ketik Padatkan sekarang untuk menjimatkan kuota.",
		pct, tokensText,
	)
}

func msgBodyAutoCompactIdleFor(lang string, tokensText string, idleMinutes int) string {
	return i18n.Sprintf20For(
		i18n.ResolveLang(lang),
		"上下文已达 %s 且闲置满 %d 分钟（缓存已冷），建议先压缩再继续以省额度。",
		"上下文已達 %s 且閒置滿 %d 分鐘（快取已冷），建議先壓縮再繼續以省額度。",
		"Context is %s and idle for %dm (cache cold). Compact before resuming to save quota.",
		"コンテキストが %s で %d 分間アイドル（キャッシュ冷却済）。再開前の圧縮をおすすめします。",
		"Bağlam %s ve %d dk boşta (önbellek soğudu). Kota için devam etmeden önce sıkıştırın.",
		"Ngữ cảnh đạt %s và rảnh %d phút (cache đã nguội). Nên nén trước khi tiếp tục.",
		"컨텍스트가 %s이며 %d분간 유휴(캐시 만료) 상태입니다. 재개 전 압축을 권장합니다.",
		"Contexto em %s e inativo há %d min (cache frio). Compacte antes de retomar.",
		"Контекст %s, простой %d мин (кэш остыл). Рекомендуется сжать перед продолжением.",
		"Contexto en %s e inactivo %d min (caché fría). Compacta antes de continuar.",
		"Kontext bei %s und %d Min. inaktiv (Cache kalt). Vor dem Fortsetzen komprimieren.",
		"Contexte à %s, inactif %d min (cache froid). Compactez avant de reprendre.",
		"Konteks %s dan diam %d mnt (cache dingin). Padatkan sebelum melanjutkan.",
		"บริบทอยู่ที่ %s และว่าง %d นาที (แคชเย็นแล้ว) แนะนำให้บีบอัดก่อนทำต่อ",
		"Contesto a %s e inattivo da %d min (cache fredda). Compatta prima di riprendere.",
		"Kontekst ma %s i jest bezczynny od %d min (zimna pamięć). Skompaktuj przed wznowieniem.",
		"السياق %s وخامل منذ %d دقيقة (الذاكرة باردة). يُنصح بالضغط قبل المتابعة.",
		"Контекст %s і бездіяльний %d хв (кеш охолов). Стисніть перед продовженням.",
		"ההקשר ב-%s ולא פעיל %d דק׳ (מטמון קר). מומלץ לדחוס לפני המשך.",
		"Konteks %s dan melahu %d min (cache sejuk). Padatkan sebelum menyambung.",
		tokensText, idleMinutes,
	)
}

func msgRedactedAutoCompactBodyFor(lang string) string {
	return i18n.T20For(
		i18n.ResolveLang(lang),
		"有会话达到自动压缩阈值，轻点即可一键压缩上下文。",
		"有會話達到自動壓縮閾值，輕點即可一鍵壓縮上下文。",
		"A session reached your auto-compact threshold. Tap to compact context.",
		"自動圧縮のしきい値に達したセッションがあります。タップして圧縮できます。",
		"Bir oturum otomatik sıkıştırma eşiğine ulaştı. Sıkıştırmak için dokunun.",
		"Một phiên đã đạt ngưỡng tự động nén. Chạm để nén ngữ cảnh.",
		"세션이 자동 압축 기준에 도달했습니다. 눌러서 컨텍스트를 압축하세요.",
		"Uma sessão atingiu o limite de compactação automática. Toque para compactar.",
		"Сессия достигла порога автосжатия. Нажмите, чтобы сжать контекст.",
		"Una sesión alcanzó el umbral de compactación automática. Toca para compactar.",
		"Eine Sitzung hat die Auto-Komprimierungsschwelle erreicht. Zum Komprimieren tippen.",
		"Une session a atteint le seuil de compression auto. Appuyez pour compacter.",
		"Sebuah sesi mencapai ambang pemadatan otomatis. Ketuk untuk memadatkan.",
		"มีเซสชันถึงเกณฑ์บีบอัดอัตโนมัติ แตะเพื่อบีบอัดบริบท",
		"Una sessione ha raggiunto la soglia di compattazione automatica. Tocca per compattare.",
		"Sesja osiągnęła próg autokompaktacji. Kliknij, aby skompaktować kontekst.",
		"وصلت جلسة إلى حد الضغط التلقائي. اضغط لضغط السياق.",
		"Сесія досягла порога автостискання. Натисніть, щоб стиснути контекст.",
		"שיחה הגיעה לסף הדחיסה האוטומטית. הקישו לדחיסת ההקשר.",
		"Satu sesi mencapai ambang pemadatan automatik. Ketik untuk memadatkan konteks.",
	)
}
