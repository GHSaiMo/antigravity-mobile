package notifier

import (
	"fmt"

	"antigravity-mobile/internal/i18n"
)

// Notification message templates — centralized for i18n readiness.
// Exported constants remain in Chinese for backward compatibility with existing callers and tests;
// internal helpers below select native zh / zh-Hant / en / ja / tr copy according to active i18n language.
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
	return i18n.T8For(i18n.ResolveLang(lang), MsgTitleApproval, "⚠️ Antigravity 需要審批", "⚠️ Antigravity Approval Needed", "⚠️ Antigravity 承認が必要です", "⚠️ Antigravity Onay Gerekiyor", "⚠️ Antigravity cần phê duyệt", "⚠️ Antigravity 승인 필요", "⚠️ Antigravity precisa de aprovação")
}

func msgTitleApproval() string { return msgTitleApprovalFor("") }

func msgTitleHighRiskApprovalFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), "🚨 高危操作审批", "🚨 高風險操作審批", "🚨 High-Risk Approval", "🚨 高リスク操作の承認", "🚨 Yüksek Riskli Onay", "🚨 Phê duyệt thao tác rủi ro cao", "🚨 고위험 작업 승인", "🚨 Aprovação de alto risco")
}

func msgTitleHighRiskApproval() string { return msgTitleHighRiskApprovalFor("") }

func msgTitleWorkflowApprovalFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), "⚠️ 动态工作流需审批", "⚠️ 動態工作流需審批", "⚠️ Workflow Approval Needed", "⚠️ ワークフローの承認が必要です", "⚠️ İş Akışı Onayı Gerekiyor", "⚠️ Quy trình cần phê duyệt", "⚠️ 워크플로 승인 필요", "⚠️ Aprovação de fluxo de trabalho")
}

func msgTitleWorkflowApproval() string { return msgTitleWorkflowApprovalFor("") }

func msgTitleQuestionFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgTitleQuestion, "❓ Antigravity 提問", "❓ Antigravity Question", "❓ Antigravity からの質問", "❓ Antigravity Sorusu", "❓ Câu hỏi từ Antigravity", "❓ Antigravity 질문", "❓ Pergunta do Antigravity")
}

func msgTitleQuestion() string { return msgTitleQuestionFor("") }

func msgTitleRunCommandFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgTitleRunCommand, "⚠️ 確認執行終端機指令", "⚠️ Confirm Terminal Command", "⚠️ コマンド実行の確認", "⚠️ Terminal Komutunu Onayla", "⚠️ Xác nhận lệnh terminal", "⚠️ 터미널 명령 실행 확인", "⚠️ Confirmar comando de terminal")
}

func msgTitleRunCommand() string { return msgTitleRunCommandFor("") }

func msgTitleFileAccessFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgTitleFileAccess, "⚠️ 跨目錄檔案存取審批", "⚠️ File Access Approval", "⚠️ 外部ファイルアクセスの承認", "⚠️ Dosya Erişim Onayı", "⚠️ Phê duyệt truy cập tệp", "⚠️ 파일 접근 승인", "⚠️ Aprovação de acesso a arquivo")
}

func msgTitleFileAccess() string { return msgTitleFileAccessFor("") }

func msgTitleProceedFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgTitleProceed, "📋 方案已就緒，等待確認", "📋 Plan Ready to Proceed", "📋 計画の確認待ち", "📋 Plan Onaya Hazır", "📋 Kế hoạch đã sẵn sàng", "📋 계획 준비 완료 · 진행 대기", "📋 Plano pronto para prosseguir")
}

func msgTitleProceed() string { return msgTitleProceedFor("") }

func msgTitleCompletedFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgTitleCompleted, "🎉 Antigravity 任務已完成", "🎉 Antigravity Task Completed", "🎉 Antigravity タスク完了", "🎉 Antigravity Görevi Tamamlandı", "🎉 Tác vụ Antigravity đã hoàn tất", "🎉 Antigravity 작업 완료", "🎉 Tarefa do Antigravity concluída")
}

func msgTitleCompleted() string { return msgTitleCompletedFor("") }

func msgTitleFailedFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgTitleFailed, "❌ Antigravity 任務執行失敗", "❌ Antigravity Task Failed", "❌ Antigravity タスク失敗", "❌ Antigravity Görevi Başarısız", "❌ Tác vụ Antigravity thất bại", "❌ Antigravity 작업 실패", "❌ Falha na tarefa do Antigravity")
}

func msgTitleFailed() string { return msgTitleFailedFor("") }

func msgTitleCockpitOfflineFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgTitleCockpitOffline, "⚠️ 座艙助手未能啟動", "⚠️ Cockpit Tools Offline", "⚠️ Cockpit Tools 起動失敗", "⚠️ Cockpit Tools Çevrimdışı", "⚠️ Cockpit Tools ngoại tuyến", "⚠️ Cockpit Tools 오프라인", "⚠️ Cockpit Tools offline")
}

func msgTitleCockpitOffline() string { return msgTitleCockpitOfflineFor("") }

func msgTitleCockpitTimeoutFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), "⚠️ 座舱助手响应超时", "⚠️ 座艙助手回應逾時", "⚠️ Cockpit Tools Timed Out", "⚠️ Cockpit Tools 応答タイムアウト", "⚠️ Cockpit Tools Zaman Aşımı", "⚠️ Cockpit Tools hết thời gian phản hồi", "⚠️ Cockpit Tools 응답 시간 초과", "⚠️ Tempo limite do Cockpit Tools")
}

func msgBodyWorkflowDescFor(lang, desc string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), "编排工作流申请执行：%s", "編排工作流申請執行：%s", "Workflow requests execution: %s", "ワークフロー実行リクエスト: %s", "İş akışı çalıştırma izni istiyor: %s", "Quy trình yêu cầu thực thi: %s", "워크플로 실행 요청: %s", "O fluxo solicita execução: %s", desc)
}

func msgBodyWorkflowDesc(desc string) string { return msgBodyWorkflowDescFor("", desc) }

func msgBodyWorkflowTitleFor(lang, title string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), "动态工作流申请执行：%s", "動態工作流申請執行：%s", "Workflow requests approval: %s", "ワークフロー承認待ち: %s", "İş akışı onay bekliyor: %s", "Quy trình chờ phê duyệt: %s", "워크플로 승인 대기: %s", "O fluxo aguarda aprovação: %s", title)
}

func msgBodyWorkflowTitle(title string) string { return msgBodyWorkflowTitleFor("", title) }

func msgBodyCommandFor(lang, target string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyCommand, "Agent 申請執行指令: %s", "Agent wants to run command: %s", "Agent がコマンド実行を要求: %s", "Agent komut çalıştırmak istiyor: %s", "Agent muốn chạy lệnh: %s", "Agent가 명령 실행을 요청했습니다: %s", "O Agent quer executar o comando: %s", target)
}

func msgBodyCommand(target string) string { return msgBodyCommandFor("", target) }

func msgBodyWriteFileFor(lang, target string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyWriteFile, "Agent 申請修改檔案: %s", "Agent wants to edit file: %s", "Agent がファイル編集を要求: %s", "Agent dosyayı düzenlemek istiyor: %s", "Agent muốn chỉnh sửa tệp: %s", "Agent가 파일 수정을 요청했습니다: %s", "O Agent quer editar o arquivo: %s", target)
}

func msgBodyWriteFile(target string) string { return msgBodyWriteFileFor("", target) }

func msgBodyReadFileFor(lang, target string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyReadFile, "Agent 申請讀取外部檔案: %s", "Agent wants to read file: %s", "Agent が外部ファイル閲覧を要求: %s", "Agent harici dosya okumak istiyor: %s", "Agent muốn đọc tệp: %s", "Agent가 외부 파일 읽기를 요청했습니다: %s", "O Agent quer ler o arquivo: %s", target)
}

func msgBodyReadFile(target string) string { return msgBodyReadFileFor("", target) }

func msgBodyApprovalFor(lang, desc string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyApproval, "Agent 請求審批: %s", "Agent requests approval: %s", "Agent が承認を要求: %s", "Agent onay istiyor: %s", "Agent yêu cầu phê duyệt: %s", "Agent가 승인을 요청했습니다: %s", "O Agent solicita aprovação: %s", desc)
}

func msgBodyApproval(desc string) string { return msgBodyApprovalFor("", desc) }

func msgBodyGenericActionFor(lang, action, target string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyGenericAction, "Agent 申請 %s 操作: %s", "Agent requests %s: %s", "Agent が %s 操作を要求: %s", "Agent %s işlemi istiyor: %s", "Agent yêu cầu %s: %s", "Agent가 %s 작업을 요청했습니다: %s", "O Agent solicita %s: %s", action, target)
}

func msgBodyGenericAction(action, target string) string {
	return msgBodyGenericActionFor("", action, target)
}

func msgBodyQuestionFor(lang, q string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyQuestion, "Agent 提出了新問題: %s", "Agent asked a question: %s", "Agent から質問があります: %s", "Agent bir soru sordu: %s", "Agent đã đặt câu hỏi: %s", "Agent가 질문을 남겼습니다: %s", "O Agent fez uma pergunta: %s", q)
}

func msgBodyQuestion(q string) string { return msgBodyQuestionFor("", q) }

func msgBodyAccessFileFor(lang, target string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyAccessFile, "Agent 申請存取外部檔案: %s", "Agent wants to access file: %s", "Agent が外部ファイルアクセスを要求: %s", "Agent harici dosyaya erişmek istiyor: %s", "Agent muốn truy cập tệp: %s", "Agent가 외부 파일 접근을 요청했습니다: %s", "O Agent quer acessar o arquivo: %s", target)
}

func msgBodyAccessFile(target string) string { return msgBodyAccessFileFor("", target) }

func msgBodyWaitingFor(lang, title string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyWaiting, "Agent 正在等待您的操作: %s", "Agent is waiting for you: %s", "Agent が操作を待っています: %s", "Agent işleminizi bekliyor: %s", "Agent đang chờ bạn thao tác: %s", "Agent가 응답을 기다리고 있습니다: %s", "O Agent está aguardando você: %s", title)
}

func msgBodyWaiting(title string) string { return msgBodyWaitingFor("", title) }

func msgBodyProceedFor(lang, plan string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyProceed, "「%s」已完成編寫，等待您點擊 Proceed 確認以繼續執行。", "\"%s\" is ready — tap Proceed to continue.", "「%s」の計画が完了しました。Proceed をタップして続行してください。", "\"%s\" hazır — devam etmek için Proceed'e dokunun.", "\"%s\" đã sẵn sàng — nhấn Proceed để tiếp tục.", "\"%s\" 계획이 준비되었습니다. Proceed를 눌러 계속 진행하세요.", "\"%s\" está pronto — toque em Proceed para continuar.", plan)
}

func msgBodyProceed(plan string) string { return msgBodyProceedFor("", plan) }

func msgBodyCompletedFor(lang, task string, steps int) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyCompleted, "「%s」已順利執行完畢，共執行 %d 個步驟。", "\"%s\" finished (%d steps).", "「%s」が完了しました（全 %d ステップ）。", "\"%s\" tamamlandı (%d adım).", "\"%s\" đã hoàn tất (%d bước).", "\"%s\" 작업이 완료되었습니다 (총 %d단계).", "\"%s\" concluída (%d passos).", task, steps)
}

func msgBodyCompleted(task string, steps int) string { return msgBodyCompletedFor("", task, steps) }

func msgBodyFailedFor(lang, task string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), MsgBodyFailed, "「%s」執行出現異常或已被終止。", "\"%s\" encountered an error or was stopped.", "「%s」でエラーが発生したか停止されました。", "\"%s\" hata verdi veya durduruldu.", "\"%s\" gặp lỗi hoặc đã bị dừng.", "\"%s\"에서 오류가 발생했거나 중단되었습니다.", "\"%s\" encontrou um erro ou foi interrompida.", task)
}

func msgBodyFailed(task string) string { return msgBodyFailedFor("", task) }

func msgBodyCockpitOfflineFor(lang string) string {
	return msgBodyCockpitOfflinePortFor(lang, 18081)
}

func msgBodyCockpitOfflinePortFor(lang string, port int) string {
	return i18n.Sprintf8For(
		i18n.ResolveLang(lang),
		"Cockpit Tools 自动拉起 2 轮后仍无法连接 (127.0.0.1:%d)，账号配额自动刷新已暂停。",
		"Cockpit Tools 自動啟動 2 輪後仍無法連線 (127.0.0.1:%d)，帳號額度自動重新整理已暫停。",
		"Cockpit Tools could not be reached after 2 relaunch attempts (127.0.0.1:%d); auto-refresh paused.",
		"Cockpit Tools に2回再起動を試みましたが接続できません (127.0.0.1:%d)。自動更新を一時停止しました。",
		"Cockpit Tools 2 yeniden başlatma denemesinden sonra ulaşılamadı (127.0.0.1:%d); kota otomatik yenileme duraklatıldı.",
		"Không thể kết nối Cockpit Tools sau 2 lần khởi động lại (127.0.0.1:%d); đã tạm dừng tự động làm mới hạn mức.",
		"2회 재시작 후에도 Cockpit Tools에 연결할 수 없습니다 (127.0.0.1:%d). 할당량 자동 새로고침이 일시 중지되었습니다.",
		"Não foi possível conectar ao Cockpit Tools após 2 tentativas (127.0.0.1:%d); a atualização automática de cota foi pausada.",
		port,
	)
}

func msgBodyCockpitTimeoutPortFor(lang string, port int) string {
	return i18n.Sprintf8For(
		i18n.ResolveLang(lang),
		"Cockpit Tools (127.0.0.1:%d) 连续响应超时，账号配额自动刷新已暂停。",
		"Cockpit Tools (127.0.0.1:%d) 連續回應逾時，帳號額度自動重新整理已暫停。",
		"Cockpit Tools (127.0.0.1:%d) repeatedly timed out; quota auto-refresh paused.",
		"Cockpit Tools (127.0.0.1:%d) の応答が連続でタイムアウトしました。自動更新を一時停止しました。",
		"Cockpit Tools (127.0.0.1:%d) art arda zaman aşımına uğradı; kota otomatik yenileme duraklatıldı.",
		"Cockpit Tools (127.0.0.1:%d) liên tục hết thời gian phản hồi; đã tạm dừng tự động làm mới hạn mức.",
		"Cockpit Tools (127.0.0.1:%d) 응답이 연속으로 시간 초과되었습니다. 할당량 자동 새로고침이 일시 중지되었습니다.",
		"Cockpit Tools (127.0.0.1:%d) atingiu o tempo limite repetidamente; a atualização automática de cota foi pausada.",
		port,
	)
}

func msgBodyCockpitOffline() string { return msgBodyCockpitOfflineFor("") }

func msgDefaultPlanFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgDefaultPlan, "實施方案", "Implementation Plan", "実装計画", "Uygulama Planı", "Kế hoạch triển khai", "구현 계획", "Plano de implementação")
}

func msgDefaultPlan() string { return msgDefaultPlanFor("") }

func msgDefaultTaskFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang), MsgDefaultTask, "背景任務", "Background Task", "バックグラウンドタスク", "Arka Plan Görevi", "Tác vụ nền", "백그라운드 작업", "Tarefa em segundo plano")
}

func msgDefaultTask() string { return msgDefaultTaskFor("") }

func formatSessionPrefixFor(lang, sessionTitle, body string) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang), "【%s】%s", "【%s】%s", "[%s] %s", "【%s】%s", "[%s] %s", "[%s] %s", "[%s] %s", "[%s] %s", sessionTitle, body)
}

func formatSessionPrefix(sessionTitle, body string) string {
	return formatSessionPrefixFor("", sessionTitle, body)
}

func msgTitleCacheMissAlertFor(lang string) string {
	return i18n.T8For(
		i18n.ResolveLang(lang),
		"⚠️ 缓存连续未命中预警",
		"⚠️ 快取連續未命中預警",
		"⚠️ Prompt Cache Miss Alert",
		"⚠️ キャッシュ連続ミス警告",
		"⚠️ Prompt Cache Kaçırma Uyarısı",
		"⚠️ Cảnh báo bỏ lỡ Prompt Cache liên tiếp",
		"⚠️ 프롬프트 캐시 연속 미스 경고",
		"⚠️ Alerta de falhas seguidas no Prompt Cache",
	)
}

func msgTitleCacheMissAlert() string { return msgTitleCacheMissAlertFor("") }

func msgBodyCacheMissAlertFor(lang string, streak int, tokensText string) string {
	return i18n.Sprintf8For(
		i18n.ResolveLang(lang),
		"连续 %d 步未命中缓存（累计重算 %s 输入），可能正在加速消耗周额度，建议查看或及时中断。",
		"連續 %d 步未命中快取（累計重算 %s 輸入），可能正在加速消耗週額度，建議檢視或及時中斷。",
		"%d consecutive cache misses (%s uncached input) — weekly quota may drain faster. Check or interrupt if needed.",
		"%d ステップ連続でキャッシュ未命中（再計算入力 %s）。週間クォータを急消費している可能性があります。",
		"Art arda %d adım önbellek kaçırdı (%s önbelleksiz girdi) — haftalık kota hızlı tükenebilir. Gerekirse kontrol edin veya durdurun.",
		"%d bước liên tiếp không trúng cache (%s đầu vào chưa cache) — hạn mức tuần có thể cạn nhanh hơn. Hãy kiểm tra hoặc dừng nếu cần.",
		"%d단계 연속 캐시 미스(미캐시 입력 %s) — 주간 할당량이 빠르게 소모될 수 있습니다. 확인하거나 필요 시 중단하세요.",
		"%d falhas consecutivas de cache (%s de entrada sem cache) — a cota semanal pode acabar mais rápido. Verifique ou interrompa se necessário.",
		streak,
		tokensText,
	)
}

func msgBodyCacheMissAlert(streak int, tokensText string) string {
	return msgBodyCacheMissAlertFor("", streak, tokensText)
}

func msgTitleStallAlertFor(lang string) string {
	return i18n.T8For(
		i18n.ResolveLang(lang),
		"⏳ 任务长时间无进展",
		"⏳ 任務長時間無進展",
		"⏳ Task Appears Stalled",
		"⏳ タスクが停止している可能性",
		"⏳ Görev Takılmış Görünüyor",
		"⏳ Tác vụ có vẻ bị đứng",
		"⏳ 작업이 멈춘 것으로 보임",
		"⏳ A tarefa parece parada",
	)
}

func msgTitleStallAlert() string { return msgTitleStallAlertFor("") }

func msgBodyStallAlertFor(lang string, stalledMinutes int) string {
	return i18n.Sprintf8For(
		i18n.ResolveLang(lang),
		"已连续 %d 分钟无新输出或步骤推进，可能已卡住，点击查看或中止。",
		"已連續 %d 分鐘無新輸出或步驟推進，可能已卡住，點擊檢視或中止。",
		"No new output or step progress for %d min — it may be stuck. Tap to inspect or stop.",
		"%d 分間新しい出力やステップの進行がありません。確認または停止してください。",
		"%d dakikadır yeni çıktı veya adım ilerlemesi yok — takılmış olabilir. İncelemek veya durdurmak için dokunun.",
		"Không có đầu ra hoặc bước mới trong %d phút — tác vụ có thể đã bị kẹt. Nhấn để kiểm tra hoặc dừng.",
		"%d분 동안 새 출력이나 단계 진행이 없습니다. 멈췄을 수 있으니 눌러서 확인하거나 중단하세요.",
		"Sem nova saída ou avanço há %d min — pode estar travada. Toque para verificar ou interromper.",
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
	return i18n.T8For(i18n.ResolveLang(lang), "Antigravity 会话", "Antigravity 對話", "Antigravity Session", "Antigravity セッション", "Antigravity Oturumu", "Phiên Antigravity", "Antigravity 세션", "Sessão do Antigravity")
}

func msgRedactedActionBodyFor(lang, kind string, isHighRisk bool) string {
	resolved := i18n.ResolveLang(lang)
	if isHighRisk {
		return i18n.T8For(resolved,
			"高危操作等待审批，请打开客户端查看详情",
			"高風險操作等待審批，請開啟用戶端檢視詳情",
			"High-risk action awaits approval. Open app to review.",
			"高リスク操作の承認待ちです。アプリで確認してください。",
			"Yüksek riskli işlem onay bekliyor. İncelemek için uygulamayı açın.",
			"Thao tác rủi ro cao đang chờ phê duyệt. Mở ứng dụng để kiểm tra.",
			"고위험 작업이 승인을 기다리고 있습니다. 앱을 열어 확인하세요.",
			"Ação de alto risco aguardando aprovação. Abra o app para revisar.",
		)
	}
	switch kind {
	case "ask_question":
		return i18n.T8For(resolved,
			"Agent 提出了新问题，请打开客户端查看并回复",
			"Agent 提出了新問題，請開啟用戶端檢視並回覆",
			"Agent asked a question. Open app to reply.",
			"Agent から質問があります。アプリで回答してください。",
			"Agent bir soru sordu. Yanıtlamak için uygulamayı açın.",
			"Agent đã đặt câu hỏi. Mở ứng dụng để trả lời.",
			"Agent가 질문을 남겼습니다. 앱을 열어 답변하세요.",
			"O Agent fez uma pergunta. Abra o app para responder.",
		)
	case "run_command", "command":
		return i18n.T8For(resolved,
			"终端命令等待审批，请打开客户端查看",
			"終端機指令等待審批，請開啟用戶端檢視",
			"Terminal command awaits approval. Open app to review.",
			"コマンド実行の承認待ちです。アプリで確認してください。",
			"Terminal komutu onay bekliyor. İncelemek için uygulamayı açın.",
			"Lệnh terminal đang chờ phê duyệt. Mở ứng dụng để kiểm tra.",
			"터미널 명령이 승인을 기다리고 있습니다. 앱을 열어 확인하세요.",
			"Comando de terminal aguardando aprovação. Abra o app para revisar.",
		)
	case "file_permission", "file":
		return i18n.T8For(resolved,
			"文件操作等待审批，请打开客户端查看",
			"檔案操作等待審批，請開啟用戶端檢視",
			"File access awaits approval. Open app to review.",
			"ファイル操作の承認待ちです。アプリで確認してください。",
			"Dosya erişimi onay bekliyor. İncelemek için uygulamayı açın.",
			"Quyền truy cập tệp đang chờ phê duyệt. Mở ứng dụng để kiểm tra.",
			"파일 접근이 승인을 기다리고 있습니다. 앱을 열어 확인하세요.",
			"Acesso a arquivo aguardando aprovação. Abra o app para revisar.",
		)
	case "workflow_approval":
		return i18n.T8For(resolved,
			"动态工作流等待审批，请打开客户端查看",
			"動態工作流等待審批，請開啟用戶端檢視",
			"Workflow awaits approval. Open app to review.",
			"ワークフローの承認待ちです。アプリで確認してください。",
			"İş akışı onay bekliyor. İncelemek için uygulamayı açın.",
			"Quy trình đang chờ phê duyệt. Mở ứng dụng để kiểm tra.",
			"워크플로가 승인을 기다리고 있습니다. 앱을 열어 확인하세요.",
			"Fluxo de trabalho aguardando aprovação. Abra o app para revisar.",
		)
	default:
		return i18n.T8For(resolved,
			"有操作等待审批，请打开客户端查看",
			"有操作等待審批，請開啟用戶端檢視",
			"An action awaits your approval. Open app to review.",
			"承認待ちの操作があります。アプリで確認してください。",
			"Bir işlem onayınızı bekliyor. İncelemek için uygulamayı açın.",
			"Có thao tác đang chờ bạn phê duyệt. Mở ứng dụng để kiểm tra.",
			"승인을 기다리는 작업이 있습니다. 앱을 열어 확인하세요.",
			"Uma ação aguarda sua aprovação. Abra o app para revisar.",
		)
	}
}

func msgRedactedProceedBodyFor(lang string, totalSteps int) string {
	resolved := i18n.ResolveLang(lang)
	if totalSteps > 0 {
		return i18n.Sprintf8For(resolved,
			"方案已就绪（共 %d 步），请打开客户端确认 Proceed。",
			"方案已就緒（共 %d 步），請開啟用戶端確認 Proceed。",
			"Plan ready (%d steps). Open app to confirm Proceed.",
			"計画の準備が完了しました（全 %d ステップ）。アプリで Proceed を確認してください。",
			"Plan hazır (%d adım). Proceed'i onaylamak için uygulamayı açın.",
			"Kế hoạch đã sẵn sàng (%d bước). Mở ứng dụng để xác nhận Proceed.",
			"계획이 준비되었습니다(총 %d단계). 앱을 열어 Proceed를 확인하세요.",
			"Plano pronto (%d passos). Abra o app para confirmar Proceed.",
			totalSteps,
		)
	}
	return i18n.T8For(resolved,
		"方案已就绪，请打开客户端确认 Proceed。",
		"方案已就緒，請開啟用戶端確認 Proceed。",
		"Plan ready. Open app to confirm Proceed.",
		"計画の準備が完了しました。アプリで Proceed を確認してください。",
		"Plan hazır. Proceed'i onaylamak için uygulamayı açın.",
		"Kế hoạch đã sẵn sàng. Mở ứng dụng để xác nhận Proceed.",
		"계획이 준비되었습니다. 앱을 열어 Proceed를 확인하세요.",
		"Plano pronto. Abra o app para confirmar Proceed.",
	)
}

func msgRedactedCompletedBodyFor(lang string, totalSteps int) string {
	resolved := i18n.ResolveLang(lang)
	if totalSteps > 0 {
		return i18n.Sprintf8For(resolved,
			"任务已完成，共执行 %d 个步骤。",
			"任務已完成，共執行 %d 個步驟。",
			"Task finished (%d steps).",
			"タスクが完了しました（全 %d ステップ）。",
			"Görev tamamlandı (%d adım).",
			"Tác vụ đã hoàn tất (%d bước).",
			"작업이 완료되었습니다(총 %d단계).",
			"Tarefa concluída (%d passos).",
			totalSteps,
		)
	}
	return i18n.T8For(resolved,
		"任务已顺利执行完毕。",
		"任務已順利執行完畢。",
		"Task finished.",
		"タスクが完了しました。",
		"Görev tamamlandı.",
		"Tác vụ đã hoàn tất.",
		"작업이 완료되었습니다.",
		"Tarefa concluída.",
	)
}

func msgRedactedFailedBodyFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang),
		"任务执行出现异常或已被终止，请打开客户端查看。",
		"任務執行出現異常或已被終止，請開啟用戶端檢視。",
		"Task encountered an error or was stopped. Open app for details.",
		"タスクでエラーが発生したか停止されました。アプリで確認してください。",
		"Görev hata verdi veya durduruldu. Ayrıntılar için uygulamayı açın.",
		"Tác vụ gặp lỗi hoặc đã bị dừng. Mở ứng dụng để xem chi tiết.",
		"작업 중 오류가 발생했거나 중단되었습니다. 앱을 열어 확인하세요.",
		"A tarefa encontrou um erro ou foi interrompida. Abra o app para detalhes.",
	)
}

func msgRedactedQuotaCopyFor(lang, level string) (string, string) {
	resolved := i18n.ResolveLang(lang)
	switch level {
	case "critical":
		return i18n.T8For(resolved, "🚨 配额紧急预警", "🚨 額度緊急預警", "🚨 Critical Quota Alert", "🚨 クォータ緊急警告", "🚨 Kritik Kota Uyarısı", "🚨 Cảnh báo hạn mức khẩn cấp", "🚨 할당량 긴급 경고", "🚨 Alerta crítico de cota"),
			i18n.T8For(resolved, "当前配额接近耗尽，请打开客户端查看。", "目前額度接近耗盡，請開啟用戶端檢視。", "Quota is critically low. Open app for details.", "クォータ残量が極めて少なくなっています。アプリで確認してください。", "Kota kritik düzeyde düşük. Ayrıntılar için uygulamayı açın.", "Hạn mức đang ở mức rất thấp. Mở ứng dụng để xem chi tiết.", "할당량이 매우 부족합니다. 앱을 열어 확인하세요.", "A cota está criticamente baixa. Abra o app para detalhes.")
	case "bonus_reset":
		return i18n.T8For(resolved, "✨ 配额状态更新", "✨ 額度狀態更新", "✨ Quota Update", "✨ クォータ更新", "✨ Kota Güncellemesi", "✨ Cập nhật hạn mức", "✨ 할당량 업데이트", "✨ Atualização de cota"),
			i18n.T8For(resolved, "检测到配额已刷新，请打开客户端查看。", "偵測到額度已重新整理，請開啟用戶端檢視。", "Quota has been refreshed. Open app for details.", "クォータが更新されました。アプリで確認してください。", "Kota yenilendi. Ayrıntılar için uygulamayı açın.", "Hạn mức đã được làm mới. Mở ứng dụng để xem chi tiết.", "할당량이 새로고침되었습니다. 앱을 열어 확인하세요.", "A cota foi renovada. Abra o app para detalhes.")
	case "anomaly":
		return i18n.T8For(resolved, "⚠️ 配额消耗异常", "⚠️ 額度消耗異常", "⚠️ Quota Usage Alert", "⚠️ クォータ異常警告", "⚠️ Olağandışı Kota Kullanımı", "⚠️ Cảnh báo tiêu thụ hạn mức bất thường", "⚠️ 비정상 할당량 소모 경고", "⚠️ Alerta de uso incomum de cota"),
			i18n.T8For(resolved, "检测到配额消耗异常，请打开客户端查看。", "偵測到額度消耗異常，請開啟用戶端檢視。", "Unusual quota usage detected. Open app for details.", "クォータの異常消費を検知しました。アプリで確認してください。", "Olağandışı kota tüketimi tespit edildi. Ayrıntılar için uygulamayı açın.", "Phát hiện mức tiêu thụ hạn mức bất thường. Mở ứng dụng để xem chi tiết.", "비정상적인 할당량 소모가 감지되었습니다. 앱을 열어 확인하세요.", "Uso incomum de cota detectado. Abra o app para detalhes.")
	case "info", "auto_switch":
		return i18n.T8For(resolved, "🔄 账号配额状态更新", "🔄 帳號額度狀態更新", "🔄 Account Quota Update", "🔄 アカウント・クォータ更新", "🔄 Hesap Kota Güncellemesi", "🔄 Cập nhật hạn mức tài khoản", "🔄 계정 할당량 업데이트", "🔄 Atualização de cota da conta"),
			i18n.T8For(resolved, "账号状态已更新，请打开客户端查看详情。", "帳號狀態已更新，請開啟用戶端檢視詳情。", "Account status updated. Open app for details.", "アカウント状態が更新されました。アプリで確認してください。", "Hesap durumu güncellendi. Ayrıntılar için uygulamayı açın.", "Trạng thái tài khoản đã được cập nhật. Mở ứng dụng để xem chi tiết.", "계정 상태가 업데이트되었습니다. 앱을 열어 확인하세요.", "Status da conta atualizado. Abra o app para detalhes.")
	default:
		return i18n.T8For(resolved, "⚠️ 配额偏低提醒", "⚠️ 額度偏低提醒", "⚠️ Low Quota Alert", "⚠️ クォータ低下警告", "⚠️ Düşük Kota Uyarısı", "⚠️ Cảnh báo hạn mức thấp", "⚠️ 할당량 부족 알림", "⚠️ Alerta de cota baixa"),
			i18n.T8For(resolved, "当前配额偏低，请打开客户端查看。", "目前額度偏低，請開啟用戶端檢視。", "Quota is running low. Open app for details.", "クォータ残量が少なくなっています。アプリで確認してください。", "Kota azalıyor. Ayrıntılar için uygulamayı açın.", "Hạn mức đang giảm thấp. Mở ứng dụng để xem chi tiết.", "할당량이 부족해지고 있습니다. 앱을 열어 확인하세요.", "A cota está ficando baixa. Abra o app para detalhes.")
	}
}

func msgRedactedCockpitBodyFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang),
		"本地配额服务未能连接，请打开客户端或电脑查看。",
		"本機額度服務未能連線，請開啟用戶端或電腦檢視。",
		"Local quota service is unreachable. Open app or host to check.",
		"ローカルクォータサービスに接続できません。アプリまたはPCで確認してください。",
		"Yerel kota servisine ulaşılamıyor. Uygulamadan veya bilgisayardan kontrol edin.",
		"Không thể kết nối dịch vụ hạn mức cục bộ. Mở ứng dụng hoặc máy tính để kiểm tra.",
		"로컬 할당량 서비스에 연결할 수 없습니다. 앱이나 PC에서 확인하세요.",
		"O serviço local de cota está inacessível. Abra o app ou verifique no computador.",
	)
}

func msgRedactedLiveActivityRunningTasksFor(lang string, count int) string {
	return i18n.Sprintf8For(i18n.ResolveLang(lang),
		"后台任务运行中 (%d)",
		"背景任務執行中 (%d)",
		"Running tasks (%d)",
		"バックグラウンド実行中 (%d)",
		"Çalışan görevler (%d)",
		"Tác vụ đang chạy (%d)",
		"실행 중인 작업 (%d)",
		"Tarefas em execução (%d)",
		count,
	)
}

func msgRedactedLiveActivityHighRiskFor(lang string) string {
	return i18n.T8For(i18n.ResolveLang(lang),
		"高危操作待审批",
		"高風險操作待審批",
		"High-risk approval needed",
		"高リスク承認待ち",
		"Yüksek riskli onay bekleniyor",
		"Cần phê duyệt rủi ro cao",
		"고위험 작업 승인 필요",
		"Aprovação de alto risco",
	)
}
