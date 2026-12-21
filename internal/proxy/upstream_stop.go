package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

const defaultUpstreamStopWaitTimeout = 8 * time.Second

// UpstreamStopCapability describes whether this gateway permits and supports remotely stopping
// the currently connected local Antigravity upstream.
type UpstreamStopCapability struct {
	CanStop bool
	Target  string // "desktop" | "cli" | ""
	State   string // "idle" | "stopping"
	Reason  string // sanitized machine code when CanStop is false
}

// UpstreamStopResponse is returned by POST /gateway/upstream/stop.
type UpstreamStopResponse struct {
	OK              bool   `json:"ok"`
	Status          string `json:"status,omitempty"` // "stopped" | "already_stopped" | "stopping"
	Target          string `json:"target,omitempty"` // "desktop" | "cli"
	Code            string `json:"code,omitempty"`
	Error           string `json:"error,omitempty"`
	Message         string `json:"message,omitempty"`
	ActiveTaskCount int    `json:"active_task_count,omitempty"`
}

func (p *Proxy) effectiveAllowRemoteStopLocked() bool {
	if p.upstreamLaunch.cfg.AllowRemoteStop != nil {
		return *p.upstreamLaunch.cfg.AllowRemoteStop
	}
	return config.GetAllowRemoteStop()
}

func (p *Proxy) probeStopCapability(fresh bool) inspector.DesktopStopCapability {
	p.upstreamLaunch.mu.Lock()
	probeFn := p.upstreamLaunch.probeStopCapFn
	p.upstreamLaunch.mu.Unlock()
	if probeFn != nil {
		return probeFn(fresh)
	}
	return inspector.ProbeDesktopStopCapability(fresh)
}

func (p *Proxy) resolveStopTarget(cur *inspector.InstanceInfo, cliSup UpstreamCLIWaker) (target string, isManagedCLI bool) {
	if cliSup != nil {
		st := cliSup.Status()
		if cur != nil && cur.PID > 0 && st.PID > 0 && cur.PID == st.PID &&
			(st.State == inspector.CLISupervisorRunning || st.State == inspector.CLISupervisorStarting) {
			return "cli", true
		}
	}
	if cur != nil && (cur.IsCLI || cur.FromCLIServer) {
		return "cli", false
	}
	if cliSup != nil && cliSup.PreferCLI() && cur == nil {
		return "cli", false
	}
	return "desktop", false
}

func (p *Proxy) inspectUpstreamStopCapability(cur *inspector.InstanceInfo, allowCache bool) UpstreamStopCapability {
	if p == nil {
		return UpstreamStopCapability{CanStop: false, State: "idle", Reason: "remote_stop_disabled"}
	}

	p.upstreamLaunch.mu.Lock()
	headless := p.upstreamLaunch.cfg.Headless
	allowRemoteStop := p.effectiveAllowRemoteStopLocked()
	cliSup := p.upstreamLaunch.cfg.CLISupervisor
	stopInFlight := p.upstreamLaunch.stopInFlight
	activeStopTarget := p.upstreamLaunch.stopTarget
	p.upstreamLaunch.mu.Unlock()

	state := "idle"
	if stopInFlight {
		state = "stopping"
	}

	if headless {
		return UpstreamStopCapability{CanStop: false, State: state, Reason: "headless_hub"}
	}
	if !allowRemoteStop {
		return UpstreamStopCapability{CanStop: false, State: state, Reason: "remote_stop_disabled"}
	}

	target, isManagedCLI := p.resolveStopTarget(cur, cliSup)
	if stopInFlight && activeStopTarget != "" {
		target = activeStopTarget
	}

	// Managed CLI child owned by CLISupervisor is always cleanly stoppable via PauseManaged.
	if isManagedCLI {
		return UpstreamStopCapability{
			CanStop: true,
			Target:  "cli",
			State:   state,
		}
	}

	// For Desktop (or external CLI), verify OS support and strict profile scoping.
	stopCap := p.probeStopCapability(!allowCache)
	if !stopCap.CanStop {
		reason := stopCap.Reason
		if reason == "" {
			reason = inspector.StopReasonUnsupportedOS
		}
		return UpstreamStopCapability{
			CanStop: false,
			Target:  target,
			State:   state,
			Reason:  reason,
		}
	}
	return UpstreamStopCapability{
		CanStop: true,
		Target:  target,
		State:   state,
	}
}

// countActiveUpstreamTasks performs a fail-closed check for running or waiting Agent tasks
// before remotely quitting Antigravity so an active turn is never interrupted unexpectedly.
func (p *Proxy) countActiveUpstreamTasks(ctx context.Context) (count int, uncertain bool) {
	if p == nil {
		return 0, false
	}
	if p.HasActiveLocalSideQuestions(time.Now()) {
		count++
	}
	if running := p.safeRunningCount(ctx); running > count {
		count = running
	}
	if port, _ := p.ActiveUpstream(); port <= 0 {
		return count, false
	}
	qCtx := ctx
	if qCtx == nil {
		qCtx = context.Background()
	}
	qCtx, cancel := context.WithTimeout(qCtx, 2*time.Second)
	defer cancel()
	body, status, err := p.callUpstreamRPC(qCtx, "GetAllCascadeTrajectories", map[string]interface{}{})
	if err != nil || status < 200 || status >= 300 || len(body) == 0 {
		return count, true
	}
	var parsed struct {
		TrajectorySummaries map[string]struct {
			Status       string        `json:"status"`
			WaitingSteps []interface{} `json:"waitingSteps"`
		} `json:"trajectorySummaries"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return count, true
	}
	liveCount := 0
	for _, s := range parsed.TrajectorySummaries {
		if strings.EqualFold(strings.TrimSpace(s.Status), "CASCADE_RUN_STATUS_RUNNING") || len(s.WaitingSteps) > 0 {
			liveCount++
		}
	}
	if liveCount > count {
		count = liveCount
	}
	return count, false
}

func (p *Proxy) invokeDesktopStop(ctx context.Context, opts inspector.DesktopStopOptions) error {
	p.upstreamLaunch.mu.Lock()
	stopFn := p.upstreamLaunch.stopDesktopFn
	p.upstreamLaunch.mu.Unlock()
	if stopFn != nil {
		return stopFn(ctx, opts)
	}
	return inspector.StopDesktopApp(ctx, opts)
}

func (p *Proxy) invokeExternalCLIStop(ctx context.Context, pid int, waitTimeout time.Duration) error {
	p.upstreamLaunch.mu.Lock()
	stopFn := p.upstreamLaunch.stopExternalCLIFn
	p.upstreamLaunch.mu.Unlock()
	if stopFn != nil {
		return stopFn(ctx, pid, waitTimeout)
	}
	return inspector.StopExternalCLI(ctx, pid, waitTimeout)
}

func classifyDesktopStopErrCode(err error) (int, string) {
	switch {
	case errors.Is(err, inspector.ErrDesktopStopTimedOut):
		return http.StatusConflict, "stop_timed_out"
	case errors.Is(err, inspector.ErrDesktopStopPermissionDenied):
		return http.StatusConflict, inspector.ReasonLSAccessDenied
	case errors.Is(err, inspector.ErrDesktopStopProfileIsolated):
		return http.StatusConflict, inspector.StopReasonProfileIsolated
	case errors.Is(err, inspector.ErrDesktopStopUnsupportedOS):
		return http.StatusConflict, inspector.StopReasonUnsupportedOS
	default:
		return http.StatusInternalServerError, "stop_failed"
	}
}

func formatUpstreamStopStatusMessage(uiLang, status, target string) string {
	switch status {
	case "already_stopped":
		if target == "cli" {
			return i18n.T20For(
				uiLang,
				"电脑端 Antigravity CLI 当前未运行",
				"電腦端 Antigravity CLI 目前未執行",
				"Antigravity CLI is already stopped on your computer.",
				"PC 側の Antigravity CLI はすでに停止しています。",
				"Bilgisayarınızdaki Antigravity CLI zaten durdurulmuş.",
				"Antigravity CLI trên máy tính đã dừng sẵn.",
				"컴퓨터의 Antigravity CLI가 이미 중지되어 있습니다.",
				"O Antigravity CLI já está parado no computador.",
				"Antigravity CLI на компьютере уже остановлен.",
				"Antigravity CLI ya está detenido en tu computadora.",
				"Antigravity CLI ist auf deinem Computer bereits beendet.",
				"Antigravity CLI est déjà arrêté sur votre ordinateur.",
				"Antigravity CLI di komputer Anda sudah berhenti.",
				"Antigravity CLI บนคอมพิวเตอร์ของคุณหยุดทำงานอยู่แล้ว",
				"Antigravity CLI è già arrestato sul computer.",
				"Antigravity CLI na komputerze jest już zatrzymany.",
				"خدمة Antigravity CLI متوقفة بالفعل على حاسوبك.",
				"Antigravity CLI на комп'ютері вже зупинено.",
				"Antigravity CLI כבר עצור במחשב שלך.",
				"Antigravity CLI sudah dihentikan pada komputer anda.",
			)
		}
		return i18n.T20For(
			uiLang,
			"电脑端 Antigravity 当前未运行",
			"電腦端 Antigravity 目前未執行",
			"Antigravity is already closed on your computer.",
			"PC 側の Antigravity はすでに終了しています。",
			"Bilgisayarınızdaki Antigravity zaten kapalı.",
			"Antigravity trên máy tính đã đóng sẵn.",
			"컴퓨터의 Antigravity가 이미 종료되어 있습니다.",
			"O Antigravity já está fechado no computador.",
			"Antigravity на компьютере уже закрыт.",
			"Antigravity ya está cerrado en tu computadora.",
			"Antigravity ist auf deinem Computer bereits beendet.",
			"Antigravity est déjà fermé sur votre ordinateur.",
			"Antigravity di komputer Anda sudah ditutup.",
			"Antigravity บนคอมพิวเตอร์ของคุณปิดอยู่แล้ว",
			"Antigravity è già chiuso sul computer.",
			"Antigravity na komputerze jest już zamknięty.",
			"تطبيق Antigravity مغلق بالفعل على حاسوبك.",
			"Antigravity на комп'ютері вже закрито.",
			"Antigravity כבר סגור במחשב שלך.",
			"Antigravity sudah ditutup pada komputer anda.",
		)
	case "stopping":
		if target == "cli" {
			return i18n.T20For(
				uiLang,
				"正在优雅停止电脑端 Antigravity CLI...",
				"正在優雅停止電腦端 Antigravity CLI...",
				"Gracefully stopping Antigravity CLI on your computer...",
				"PC 側の Antigravity CLI を正常停止しています...",
				"Bilgisayarınızdaki Antigravity CLI düzgün şekilde durduruluyor...",
				"Đang dừng an toàn Antigravity CLI trên máy tính...",
				"컴퓨터의 Antigravity CLI를 안전하게 중지하는 중...",
				"Parando o Antigravity CLI no computador com segurança...",
				"Корректная остановка Antigravity CLI на компьютере...",
				"Deteniendo Antigravity CLI de forma segura en tu computadora...",
				"Antigravity CLI auf deinem Computer wird ordnungsgemäß beendet...",
				"Arrêt propre d'Antigravity CLI sur votre ordinateur...",
				"Menghentikan Antigravity CLI di komputer Anda secara aman...",
				"กำลังหยุด Antigravity CLI บนคอมพิวเตอร์ของคุณอย่างปลอดภัย...",
				"Arresto controllato di Antigravity CLI sul computer...",
				"Bezpieczne zatrzymywanie Antigravity CLI na komputerze...",
				"جارٍ إيقاف Antigravity CLI بأمان على حاسوبك...",
				"Коректна зупинка Antigravity CLI на комп'ютері...",
				"עוצר בבטחה את Antigravity CLI במחשב שלך...",
				"Menghentikan Antigravity CLI secara selamat pada komputer anda...",
			)
		}
		return i18n.T20For(
			uiLang,
			"正在优雅退出电脑端 Antigravity...",
			"正在優雅結束電腦端 Antigravity...",
			"Gracefully quitting Antigravity on your computer...",
			"PC 側の Antigravity を正常終了しています...",
			"Bilgisayarınızdaki Antigravity düzgün şekilde kapatılıyor...",
			"Đang thoát an toàn Antigravity trên máy tính...",
			"컴퓨터의 Antigravity를 안전하게 종료하는 중...",
			"Encerrando o Antigravity no computador com segurança...",
			"Корректное завершение Antigravity на компьютере...",
			"Cerrando Antigravity de forma segura en tu computadora...",
			"Antigravity auf deinem Computer wird ordnungsgemäß beendet...",
			"Fermeture propre d'Antigravity sur votre ordinateur...",
			"Menutup Antigravity di komputer Anda secara aman...",
			"กำลังปิด Antigravity บนคอมพิวเตอร์ของคุณอย่างปลอดภัย...",
			"Chiusura controllata di Antigravity sul computer...",
			"Bezpieczne zamykanie Antigravity na komputerze...",
			"جارٍ إنهاء Antigravity بأمان على حاسوبك...",
			"Коректне завершення Antigravity на комп'ютері...",
			"סוגר בבטחה את Antigravity במחשב שלך...",
			"Menutup Antigravity secara selamat pada komputer anda...",
		)
	default: // "stopped"
		if target == "cli" {
			return i18n.T20For(
				uiLang,
				"已优雅停止电脑端 Antigravity CLI",
				"已優雅停止電腦端 Antigravity CLI",
				"Antigravity CLI stopped cleanly on your computer.",
				"PC 側の Antigravity CLI を正常停止しました。",
				"Bilgisayarınızdaki Antigravity CLI düzgün şekilde durduruldu.",
				"Đã dừng an toàn Antigravity CLI trên máy tính.",
				"컴퓨터의 Antigravity CLI가 안전하게 중지되었습니다.",
				"O Antigravity CLI foi parado com segurança no computador.",
				"Antigravity CLI на компьютере корректно остановлен.",
				"Antigravity CLI se detuvo de forma segura en tu computadora.",
				"Antigravity CLI wurde auf deinem Computer ordnungsgemäß beendet.",
				"Antigravity CLI a été arrêté proprement sur votre ordinateur.",
				"Antigravity CLI di komputer Anda berhasil dihentikan dengan aman.",
				"หยุด Antigravity CLI บนคอมพิวเตอร์ของคุณเรียบร้อยแล้ว",
				"Antigravity CLI è stato arrestato correttamente sul computer.",
				"Antigravity CLI na komputerze został bezpiecznie zatrzymany.",
				"تم إيقاف Antigravity CLI بأمان على حاسوبك.",
				"Antigravity CLI на комп'ютері коректно зупинено.",
				"Antigravity CLI נעצר בבטחה במחשב שלך.",
				"Antigravity CLI telah dihentikan dengan selamat pada komputer anda.",
			)
		}
		return i18n.T20For(
			uiLang,
			"已优雅退出电脑端 Antigravity",
			"已優雅結束電腦端 Antigravity",
			"Antigravity quit cleanly on your computer.",
			"PC 側の Antigravity を正常終了しました。",
			"Bilgisayarınızdaki Antigravity düzgün şekilde kapatıldı.",
			"Đã thoát an toàn Antigravity trên máy tính.",
			"컴퓨터의 Antigravity가 안전하게 종료되었습니다.",
			"O Antigravity foi encerrado com segurança no computador.",
			"Antigravity на компьютере корректно закрыт.",
			"Antigravity se cerró de forma segura en tu computadora.",
			"Antigravity wurde auf deinem Computer ordnungsgemäß beendet.",
			"Antigravity a été fermé proprement sur votre ordinateur.",
			"Antigravity di komputer Anda berhasil ditutup dengan aman.",
			"ปิด Antigravity บนคอมพิวเตอร์ของคุณเรียบร้อยแล้ว",
			"Antigravity è stato chiuso correttamente sul computer.",
			"Antigravity na komputerze został bezpiecznie zamknięty.",
			"تم إنهاء Antigravity بأمان على حاسوبك.",
			"Antigravity на комп'ютері коректно закрито.",
			"Antigravity נסגר בבטחה במחשב שלך.",
			"Antigravity telah ditutup dengan selamat pada komputer anda.",
		)
	}
}

func formatUpstreamStopErrorMessage(uiLang, code string, activeCount int) string {
	switch code {
	case "pairing_required":
		return i18n.T20For(
			uiLang,
			"远程退出电脑端 Antigravity 需要先完成设备配对授权",
			"遠端結束電腦端 Antigravity 需要先完成裝置配對授權",
			"Device pairing is required before remotely quitting Antigravity on your computer.",
			"PC 側の Antigravity をリモート終了するには、先に端末のペアリング認証が必要です。",
			"Bilgisayarınızda Antigravity'yi uzaktan kapatmadan önce cihaz eşleştirmesi gereklidir.",
			"Cần ghép nối thiết bị trước khi thoát Antigravity từ xa trên máy tính.",
			"컴퓨터의 Antigravity를 원격 종료하려면 먼저 기기 페어링이 필요합니다.",
			"É necessário parear o dispositivo antes de encerrar o Antigravity remotamente no computador.",
			"Перед удалённым закрытием Antigravity на компьютере необходимо выполнить сопряжение устройства.",
			"Se requiere vincular el dispositivo antes de cerrar Antigravity de forma remota en tu computadora.",
			"Vor dem Beenden von Antigravity aus der Ferne ist eine Gerätekopplung erforderlich.",
			"L'appairage de l'appareil est requis avant de quitter Antigravity à distance sur votre ordinateur.",
			"Pairing perangkat diperlukan sebelum menutup Antigravity dari jarak jauh di komputer Anda.",
			"ต้องจับคู่อุปกรณ์ก่อนจึงจะปิด Antigravity จากระยะไกลบนคอมพิวเตอร์ของคุณได้",
			"È necessaria l'associazione del dispositivo prima di chiudere Antigravity da remoto sul computer.",
			"Przed zdalnym zamknięciem Antigravity na komputerze wymagane jest sparowanie urządzenia.",
			"يلزم إقران الجهاز قبل إنهاء Antigravity عن بُعد على حاسوبك.",
			"Перед віддаленим закриттям Antigravity на комп'ютері потрібно виконати сполучення пристрою.",
			"נדרש צימוד מכשיר לפני סגירת Antigravity מרחוק במחשב שלך.",
			"Pemadanan peranti diperlukan sebelum menutup Antigravity dari jauh pada komputer anda.",
		)
	case "remote_stop_disabled":
		return i18n.T20For(
			uiLang,
			"电脑端网关默认未开启远程退出 Antigravity，如需启用请在电脑端配置 MGY_ALLOW_REMOTE_STOP=1",
			"電腦端閘道預設未開啟遠端結束 Antigravity，如需啟用請在電腦端設定 MGY_ALLOW_REMOTE_STOP=1",
			"Remote quitting of Antigravity is disabled by default on this gateway. Set MGY_ALLOW_REMOTE_STOP=1 on your computer to enable it.",
			"このゲートウェイでは Antigravity のリモート終了は既定で無効です。有効にするには PC 側で MGY_ALLOW_REMOTE_STOP=1 を設定してください。",
			"Bu ağ geçidinde Antigravity'yi uzaktan kapatma varsayılan olarak devre dışıdır. Etkinleştirmek için bilgisayarınızda MGY_ALLOW_REMOTE_STOP=1 ayarlayın.",
			"Thoát Antigravity từ xa mặc định bị tắt trên gateway này. Đặt MGY_ALLOW_REMOTE_STOP=1 trên máy tính để bật.",
			"이 게이트웨이에서는 Antigravity 원격 종료가 기본적으로 비활성화되어 있습니다. 활성화하려면 컴퓨터에서 MGY_ALLOW_REMOTE_STOP=1을 설정하세요.",
			"O encerramento remoto do Antigravity vem desativado por padrão neste gateway. Defina MGY_ALLOW_REMOTE_STOP=1 no computador para ativar.",
			"Удалённое закрытие Antigravity на этом шлюзе отключено по умолчанию. Установите MGY_ALLOW_REMOTE_STOP=1 на компьютере, чтобы включить.",
			"El cierre remoto de Antigravity está desactivado por defecto en este gateway. Configura MGY_ALLOW_REMOTE_STOP=1 en tu computadora para activarlo.",
			"Das Beenden von Antigravity aus der Ferne ist auf diesem Gateway standardmäßig deaktiviert. Setze MGY_ALLOW_REMOTE_STOP=1 auf deinem Computer.",
			"La fermeture à distance d'Antigravity est désactivée par défaut sur cette passerelle. Définissez MGY_ALLOW_REMOTE_STOP=1 sur votre ordinateur pour l'activer.",
			"Menutup Antigravity dari jarak jauh dinonaktifkan secara default pada gateway ini. Atur MGY_ALLOW_REMOTE_STOP=1 di komputer Anda untuk mengaktifkannya.",
			"การปิด Antigravity จากระยะไกลถูกปิดไว้เป็นค่าเริ่มต้นบน Gateway นี้ ตั้งค่า MGY_ALLOW_REMOTE_STOP=1 บนคอมพิวเตอร์ของคุณเพื่อเปิดใช้งาน",
			"La chiusura remota di Antigravity è disattivata per impostazione predefinita su questo gateway. Imposta MGY_ALLOW_REMOTE_STOP=1 sul computer per abilitarla.",
			"Zdalne zamykanie Antigravity jest domyślnie wyłączone w tym Gateway. Ustaw MGY_ALLOW_REMOTE_STOP=1 na komputerze, aby je włączyć.",
			"تم تعطيل إنهاء Antigravity عن بُعد افتراضياً على هذه البوابة. اضبط MGY_ALLOW_REMOTE_STOP=1 على حاسوبك لتفعيله.",
			"Віддалене закриття Antigravity на цьому шлюзі вимкнено за замовчуванням. Установіть MGY_ALLOW_REMOTE_STOP=1 на комп'ютері, щоб увімкнути.",
			"סגירת Antigravity מרחוק מושבתת כברירת מחדל בשער זה. הגדר MGY_ALLOW_REMOTE_STOP=1 במחשב שלך כדי להפעיל.",
			"Penutupan jauh Antigravity dinyahdayakan secara lalai pada get laluan ini. Tetapkan MGY_ALLOW_REMOTE_STOP=1 pada komputer anda untuk mengaktifkannya.",
		)
	case "active_tasks_running":
		if activeCount > 0 {
			return fmt.Sprintf(i18n.T20For(
				uiLang,
				"检测到当前仍有 %d 个进行中或等待确认的 Agent 任务，为防止中断与丢稿已阻止退出，请先停止任务或等待完成后重试",
				"偵測到目前仍有 %d 個進行中或等待確認的 Agent 任務，為防止中斷與遺失進度已阻止結束，請先停止任務或等待完成後重試",
				"Blocked quitting because %d Agent task(s) are still running or waiting for approval. Stop or finish them first to avoid interrupting work.",
				"実行中または承認待ちの Agent タスクが %d 件あるため終了を中止しました。作業中断を防ぐため、タスクを停止または完了してから再試行してください。",
				"%d adet çalışan veya onay bekleyen Agent görevi olduğu için kapatma engellendi. Çalışmanın kesilmemesi için önce görevleri durdurun veya tamamlayın.",
				"Đã chặn thoát vì vẫn còn %d tác vụ Agent đang chạy hoặc chờ duyệt. Vui lòng dừng hoặc chờ hoàn tất trước khi thử lại.",
				"실행 중이거나 승인 대기 중인 Agent 작업이 %d개 있어 종료가 차단되었습니다. 작업 중단을 방지하려면 먼저 중지하거나 완료 후 다시 시도하세요.",
				"Encerramento bloqueado porque ainda há %d tarefa(s) do Agent em execução ou aguardando aprovação. Pare ou conclua antes de tentar novamente.",
				"Выход заблокирован: выполняется или ожидает подтверждения %d задач(и) Agent. Остановите или завершите их перед повтором.",
				"Cierre bloqueado porque aún hay %d tarea(s) de Agent en ejecución o esperando aprobación. Detenlas o espera a que terminen antes de reintentar.",
				"Beenden blockiert, da noch %d Agent-Aufgabe(n) laufen oder auf Freigabe warten. Stoppe oder beende sie zuerst, um keinen Fortschritt zu verlieren.",
				"Fermeture bloquée car %d tâche(s) Agent sont encore en cours ou en attente d'approbation. Arrêtez-les ou attendez la fin avant de réessayer.",
				"Penutupan diblokir karena masih ada %d tugas Agent yang berjalan atau menunggu persetujuan. Hentikan atau selesaikan terlebih dahulu.",
				"ระงับการปิดแอปเนื่องจากยังมีงาน Agent ที่กำลังทำงานหรือรอการอนุมัติอยู่ %d รายการ กรุณาหยุดหรือรอให้เสร็จสิ้นก่อนลองใหม่",
				"Chiusura bloccata perché ci sono ancora %d attività Agent in esecuzione o in attesa di approvazione. Fermale o attendi il completamento prima di riprovare.",
				"Zablokowano zamknięcie, ponieważ %d zadań Agent nadal trwa lub czeka na zatwierdzenie. Zatrzymaj je lub poczekaj na zakończenie przed ponowną próbą.",
				"تم منع الإنهاء لوجود %d من مهام Agent ما زالت قيد التشغيل أو بانتظار الموافقة. أوقفها أو انتظر اكتمالها أولاً.",
				"Вихід заблоковано, оскільки %d завдань Agent усе ще виконуються або очікують підтвердження. Зупиніть або завершіть їх перед повтором.",
				"הסגירה נחסמה כי %d משימות Agent עדיין פועלות או ממתינות לאישור. עצור או השלם אותן תחילה לפני ניסיון נוסף.",
				"Penutupan disekat kerana masih terdapat %d tugasan Agent yang sedang berjalan atau menunggu kelulusan. Hentikan atau selesaikan dahulu sebelum mencuba lagi.",
			), activeCount)
		}
		return i18n.T20For(
			uiLang,
			"暂时无法确认电脑端任务是否全部空闲（或存在进行中的任务），为安全起见已阻止远程退出，请稍后重试",
			"暫時無法確認電腦端任務是否全部空閒（或存在進行中的任務），為安全起見已阻止遠端結束，請稍後重試",
			"Could not verify that all Agent tasks are idle. Remote quit was blocked for safety; please retry once tasks finish.",
			"すべての Agent タスクが待機状態であることを確認できなかったため、安全のためリモート終了を中止しました。少し待ってから再試行してください。",
			"Tüm Agent görevlerinin boşta olduğu doğrulanamadı. Güvenlik için uzaktan kapatma engellendi; lütfen görevler bitince tekrar deneyin.",
			"Không thể xác nhận tất cả tác vụ Agent đã nhàn rỗi. Đã chặn thoát từ xa để đảm bảo an toàn; vui lòng thử lại sau.",
			"모든 Agent 작업이 유휴 상태인지 확인할 수 없어 안전을 위해 원격 종료가 차단되었습니다. 작업 완료 후 다시 시도하세요.",
			"Não foi possível confirmar se todas as tarefas do Agent estão ociosas. O encerramento remoto foi bloqueado por segurança; tente novamente em seguida.",
			"Не удалось подтвердить, что все задачи Agent завершены. Удалённое закрытие заблокировано в целях безопасности; повторите позже.",
			"No se pudo verificar que todas las tareas de Agent estén inactivas. El cierre remoto se bloqueó por seguridad; inténtalo de nuevo más tarde.",
			"Es konnte nicht bestätigt werden, dass alle Agent-Aufgaben im Leerlauf sind. Das Beenden aus der Ferne wurde sicherheitshalber blockiert.",
			"Impossible de vérifier que toutes les tâches Agent sont inactives. La fermeture à distance a été bloquée par sécurité ; réessayez plus tard.",
			"Tidak dapat memastikan semua tugas Agent sedang idle. Penutupan jarak jauh diblokir demi keamanan; coba lagi nanti.",
			"ไม่สามารถยืนยันได้ว่างาน Agent ทั้งหมดว่างอยู่ จึงระงับการปิดจากระยะไกลเพื่อความปลอดภัย กรุณาลองใหม่ภายหลัง",
			"Impossibile verificare che tutte le attività Agent siano inattive. La chiusura remota è stata bloccata per sicurezza; riprova più tardi.",
			"Nie udało się potwierdzić, że wszystkie zadania Agent są bezczynne. Zdalne zamknięcie zostało zablokowane ze względów bezpieczeństwa; spróbuj ponownie później.",
			"تعذّر التحقق من خمول جميع مهام Agent. تم منع الإنهاء عن بُعد حرصاً على السلامة؛ يرجى المحاولة لاحقاً.",
			"Не вдалося підтвердити, що всі завдання Agent неактивні. Віддалене закриття заблоковано з міркувань безпеки; спробуйте пізніше.",
			"לא ניתן היה לוודא שכל משימות ה-Agent במצב סרק. הסגירה מרחוק נחסמה לבטיחות; נסה שוב מאוחר יותר.",
			"Tidak dapat mengesahkan semua tugasan Agent sedang melahu. Penutupan jauh disekat demi keselamatan; sila cuba lagi nanti.",
		)
	case "stop_timed_out":
		return i18n.T20For(
			uiLang,
			"已向电脑端发送优雅退出请求，但 Antigravity 未在超时前退出（可能存在未保存文件或关闭确认弹窗），未执行强杀以保护数据，请在电脑端确认",
			"已向電腦端發送優雅結束請求，但 Antigravity 未在逾時前結束（可能存在未儲存檔案或關閉確認彈窗），未執行強殺以保護資料，請在電腦端確認",
			"Sent a graceful quit request, but Antigravity did not exit in time (it may have unsaved changes or a close dialog). Force-kill was skipped to protect your work; please check your computer.",
			"PC 側へ正常終了リクエストを送信しましたが、タイムアウトまでに終了しませんでした（未保存ファイルや確認ダイアログがある可能性があります）。データ保護のため強制終了は行っていません。PC 側でご確認ください。",
			"Düzgün kapatma isteği gönderildi ancak Antigravity zaman aşımından önce kapanmadı (kaydedilmemiş değişiklikler veya onay penceresi olabilir). Verilerinizi korumak için zorla kapatma yapılmadı; lütfen bilgisayarınızı kontrol edin.",
			"Đã gửi yêu cầu thoát an toàn nhưng Antigravity chưa kịp thoát (có thể còn tệp chưa lưu hoặc hộp thoại xác nhận). Không buộc dừng để bảo vệ dữ liệu; vui lòng kiểm tra máy tính.",
			"안전 종료 요청을 보냈지만 시간 내에 Antigravity가 종료되지 않았습니다(저장되지 않은 파일이나 종료 확인 창이 있을 수 있음). 데이터 보호를 위해 강제 종료하지 않았습니다. 컴퓨터에서 확인해 주세요.",
			"Solicitação de encerramento seguro enviada, mas o Antigravity não fechou a tempo (pode haver alterações não salvas ou caixa de diálogo). O encerramento forçado foi evitado para proteger seus dados; verifique no computador.",
			"Отправлен запрос на корректное закрытие, но Antigravity не завершился вовремя (возможно, есть несохранённые файлы или диалог подтверждения). Принудительное завершение не выполнялось ради сохранности данных; проверьте компьютер.",
			"Se envió la solicitud de cierre seguro, pero Antigravity no salió a tiempo (puede haber cambios sin guardar o un diálogo de confirmación). No se forzó el cierre para proteger tu trabajo; revisa tu computadora.",
			"Eine ordnungsgemäße Beendigungsanfrage wurde gesendet, aber Antigravity wurde nicht rechtzeitig geschlossen (möglicherweise ungespeicherte Änderungen oder Dialog). Zum Schutz deiner Daten wurde nicht erzwungen beendet; bitte prüfe deinen Computer.",
			"Une demande de fermeture propre a été envoyée, mais Antigravity ne s'est pas fermé à temps (modifications non enregistrées ou boîte de dialogue possible). Aucun arrêt forcé n'a été effectué pour protéger vos données ; vérifiez votre ordinateur.",
			"Permintaan tutup aman telah dikirim, tetapi Antigravity belum keluar tepat waktu (mungkin ada perubahan belum disimpan atau dialog konfirmasi). Penutupan paksa dilewati demi keamanan data; silakan periksa komputer Anda.",
			"ส่งคำขอปิดแอปอย่างปลอดภัยแล้ว แต่ Antigravity ไม่ปิดภายในเวลาที่กำหนด (อาจมีไฟล์ที่ยังไม่บันทึกหรือหน้าต่างยืนยัน) ไม่ได้บังคับปิดเพื่อปกป้องข้อมูล กรุณาตรวจสอบที่คอมพิวเตอร์",
			"Richiesta di chiusura controllata inviata, ma Antigravity non si è chiuso in tempo (potrebbero esserci modifiche non salvate o una finestra di conferma). La chiusura forzata è stata saltata per proteggere i dati; controlla il computer.",
			"Wysłano żądanie bezpiecznego zamknięcia, ale Antigravity nie zamknął się na czas (możliwe niezapisane zmiany lub okno potwierdzenia). Pominięto wymuszone zamknięcie dla ochrony danych; sprawdź komputer.",
			"تم إرسال طلب إنهاء آمن، لكن Antigravity لم يُغلق قبل انتهاء المهلة (قد توجد تعديلات غير محفوظة أو نافذة تأكيد). تم تجنب الإنهاء القسري لحماية عملك؛ يرجى التحقق من حاسوبك.",
			"Надіслано запит на коректне завершення, але Antigravity не закрився вчасно (можливо, є незбережені зміни або діалог підтвердження). Примусове завершення не виконувалося для захисту даних; перевірте комп'ютер.",
			"נשלחה בקשת סגירה בטוחה, אך Antigravity לא נסגר בזמן (ייתכן שיש שינויים שלא נשמרו או חלון אישור). סגירה כפויה נמנעה כדי להגן על עבודתך; בדוק במחשב.",
			"Permintaan tutup selamat telah dihantar, tetapi Antigravity tidak keluar tepat pada masanya (mungkin terdapat perubahan belum disimpan atau dialog pengesahan). Penutupan paksa dilangkau untuk melindungi data anda; sila semak komputer anda.",
		)
	case inspector.StopReasonProfileIsolated:
		return i18n.T20For(
			uiLang,
			"当前网关处于 --profile / 严格目录隔离模式，无法唯一锁定该分身对应的应用进程，为避免误关主应用已禁用远程退出",
			"目前閘道處於 --profile / 嚴格目錄隔離模式，無法唯一鎖定該分身對應的應用程式進程，為避免誤關主應用程式已停用遠端結束",
			"Remote quit is disabled in isolated --profile / strict data-dir mode because no unique profile launcher is configured to avoid affecting the primary Antigravity app.",
			"分離 --profile / 厳格データディレクトリモードでは、メインの Antigravity への誤終了を防ぐため専用ランチャーが未設定の場合はリモート終了を無効にしています。",
			"Yalıtılmış --profile / katı veri dizini modunda, ana Antigravity uygulamasını etkilememek için benzersiz bir profil başlatıcısı yapılandırılmadığından uzaktan kapatma devre dışıdır.",
			"Thoát từ xa bị tắt trong chế độ --profile cô lập vì chưa có trình khởi chạy riêng để tránh ảnh hưởng ứng dụng Antigravity chính.",
			"격리된 --profile 모드에서는 기본 Antigravity 앱에 영향을 주지 않도록 전용 런처가 설정되지 않은 경우 원격 종료가 비활성화됩니다.",
			"O encerramento remoto está desativado no modo --profile isolado sem um inicializador exclusivo para evitar afetar o Antigravity principal.",
			"Удалённое закрытие отключено в изолированном режиме --profile без отдельного лаунчера, чтобы не затронуть основное приложение Antigravity.",
			"El cierre remoto está desactivado en modo --profile aislado sin un lanzador exclusivo para evitar afectar a la app principal de Antigravity.",
			"Das Beenden aus der Ferne ist im isolierten --profile-Modus ohne eigenen Profil-Launcher deaktiviert, um die Haupt-App von Antigravity nicht zu beeinflussen.",
			"La fermeture à distance est désactivée en mode --profile isolé sans lanceur dédié afin d'éviter d'affecter l'application principale Antigravity.",
			"Penutupan jarak jauh dinonaktifkan pada mode --profile terisolasi tanpa peluncur khusus agar tidak memengaruhi aplikasi Antigravity utama.",
			"ปิดใช้งานการปิดจากระยะไกลในโหมดแยก --profile เนื่องจากไม่ได้ตั้งค่าตัวเปิดเฉพาะโปรไฟล์ เพื่อป้องกันผลกระทบต่อแอป Antigravity หลัก",
			"La chiusura remota è disattivata in modalità --profile isolata senza un launcher dedicato per evitare di influire sull'app Antigravity principale.",
			"Zdalne zamykanie jest wyłączone w izolowanym trybie --profile bez dedykowanego launchera, aby nie wpłynąć na główną aplikację Antigravity.",
			"تم تعطيل الإنهاء عن بُعد في وضع --profile المعزول لعدم وجود مشغّل خاص وتجنّب التأثير على تطبيق Antigravity الرئيسي.",
			"Віддалене закриття вимкнено в ізольованому режимі --profile без окремого запускача, щоб не зачепити основний застосунок Antigravity.",
			"סגירה מרחוק מושבתת במצב --profile מבודד ללא מפעיל ייעודי כדי לא להשפיע על האפליקציה הראשית של Antigravity.",
			"Penutupan jauh dinyahdayakan dalam mod --profile terasing tanpa pelancar khusus bagi mengelakkan kesan kepada apl utama Antigravity.",
		)
	case "headless_hub":
		return i18n.T20For(
			uiLang,
			"当前连接的是无头 Hub 节点，本机不包含可退出的电脑端 Antigravity",
			"目前連線的是無頭 Hub 節點，本機不包含可結束的電腦端 Antigravity",
			"This gateway is running in headless Hub mode with no local Antigravity instance to quit.",
			"現在接続中のゲートウェイはヘッドレス Hub モードのため、ローカルに終了可能な Antigravity がありません。",
			"Bu ağ geçidi başsız Hub modunda çalışıyor; yerel olarak kapatılacak bir Antigravity örneği yok.",
			"Gateway này đang chạy ở chế độ Hub không giao diện, không có ứng dụng Antigravity cục bộ để thoát.",
			"이 게이트웨이는 헤드리스 Hub 모드로 실행 중이어서 종료할 로컬 Antigravity가 없습니다.",
			"Este gateway está em modo Hub headless, sem instância local do Antigravity para encerrar.",
			"Этот шлюз работает в автономном режиме Hub без локального экземпляра Antigravity для закрытия.",
			"Este gateway se ejecuta en modo Hub sin interfaz y no tiene una instancia local de Antigravity para cerrar.",
			"Dieses Gateway läuft im Headless-Hub-Modus ohne lokale Antigravity-Instanz zum Beenden.",
			"Cette passerelle fonctionne en mode Hub sans interface ; aucune instance locale d'Antigravity à fermer.",
			"Gateway ini berjalan dalam mode Hub tanpa antarmuka dan tidak memiliki instans Antigravity lokal untuk ditutup.",
			"Gateway นี้ทำงานในโหมด Hub แบบไม่มีหน้าจอ ไม่มีแอป Antigravity ในเครื่องให้ปิด",
			"Questo gateway è in esecuzione in modalità Hub headless senza alcuna istanza locale di Antigravity da chiudere.",
			"Ten Gateway działa w trybie headless Hub i nie ma lokalnej instancji Antigravity do zamknięcia.",
			"تعمل هذه البوابة في وضع Hub بدون واجهة ولا توجد نسخة Antigravity محلية لإنهائها.",
			"Цей шлюз працює в автономному режимі Hub без локального екземпляра Antigravity для закриття.",
			"שער זה פועל במצב Hub ללא ממשק גרפי ואין מופע מקומי של Antigravity לסגירה.",
			"Get laluan ini berjalan dalam mod Hub tanpa antara muka dan tiada contoh Antigravity setempat untuk ditutup.",
		)
	case "hub_node_required":
		return i18n.T20For(
			uiLang,
			"多机 Hub 聚合模式下必须指定目标宿主机节点，已阻止未指定节点的远程退出操作",
			"多機 Hub 聚合模式下必須指定目標宿主機節點，已阻止未指定節點的遠端結束操作",
			"Multi-host Hub mode requires an explicit target node (?node=<id>) before remotely quitting Antigravity.",
			"マルチホスト Hub モードでは対象ノード（?node=<id>）の明示指定が必要なため、リモート終了をブロックしました。",
			"Çoklu ana bilgisayar Hub modunda uzaktan kapatma için hedef düğüm (?node=<id>) belirtilmelidir.",
			"Chế độ Hub nhiều máy yêu cầu chỉ định rõ nút đích (?node=<id>) trước khi thoát Antigravity từ xa.",
			"다중 호스트 Hub 모드에서는 원격 종료 전에 대상 노드(?node=<id>)를 명시해야 합니다.",
			"O modo Hub multi-host exige informar o nó de destino (?node=<id>) antes de encerrar o Antigravity remotamente.",
			"В режиме многоузлового Hub для удалённого закрытия необходимо явно указать узел (?node=<id>).",
			"El modo Hub multihost requiere especificar un nodo destino (?node=<id>) antes de cerrar Antigravity de forma remota.",
			"Im Multi-Host-Hub-Modus muss vor dem Beenden aus der Ferne ein Zielknoten (?node=<id>) angegeben werden.",
			"Le mode Hub multi-hôtes exige de préciser un nœud cible (?node=<id>) avant de quitter Antigravity à distance.",
			"Mode Hub multi-host mewajibkan penentuan node target (?node=<id>) sebelum menutup Antigravity dari jarak jauh.",
			"โหมด Hub หลายเครื่องต้องระบุโหนดเป้าหมาย (?node=<id>) ก่อนปิด Antigravity จากระยะไกล",
			"La modalità Hub multi-host richiede di specificare il nodo di destinazione (?node=<id>) prima di chiudere Antigravity da remoto.",
			"Tryb Hub wielowęzłowego wymaga wskazania docelowego węzła (?node=<id>) przed zdalnym zamknięciem Antigravity.",
			"يتطلب وضع Hub متعدد الأجهزة تحديد العقدة المستهدفة (?node=<id>) قبل إنهاء Antigravity عن بُعد.",
			"Режим багатовузлового Hub вимагає явного зазначення цільового вузла (?node=<id>) перед віддаленим закриттям Antigravity.",
			"מצב Hub מרובה מארחים מחייב לציין צומת יעד (?node=<id>) לפני סגירת Antigravity מרחוק.",
			"Mod Hub berbilang hos memerlukan nod sasaran yang jelas (?node=<id>) sebelum menutup Antigravity dari jauh.",
		)
	case inspector.ReasonLSAccessDenied:
		return formatUpstreamLaunchErrorMessage(uiLang, inspector.ReasonLSAccessDenied)
	case inspector.StopReasonUnsupportedOS:
		return i18n.T20For(
			uiLang,
			"当前电脑操作系统暂不支持远程退出电脑端 Antigravity",
			"目前電腦作業系統暫不支援遠端結束電腦端 Antigravity",
			"Remote quitting of Antigravity is not supported on this host operating system.",
			"現在のホスト OS では Antigravity のリモート終了に対応していません。",
			"Bu ana bilgisayar işletim sisteminde Antigravity'yi uzaktan kapatma desteklenmiyor.",
			"Hệ điều hành máy chủ hiện tại chưa hỗ trợ thoát Antigravity từ xa.",
			"현재 호스트 운영체제에서는 Antigravity 원격 종료를 지원하지 않습니다.",
			"O encerramento remoto do Antigravity não é suportado neste sistema operacional.",
			"Удалённое закрытие Antigravity не поддерживается в этой операционной системе.",
			"El cierre remoto de Antigravity no es compatible con este sistema operativo.",
			"Das Beenden von Antigravity aus der Ferne wird auf diesem Betriebssystem nicht unterstützt.",
			"La fermeture à distance d'Antigravity n'est pas prise en charge sur ce système d'exploitation.",
			"Penutupan jarak jauh Antigravity tidak didukung pada sistem operasi host ini.",
			"ระบบปฏิบัติการของเครื่องนี้ยังไม่รองรับการปิด Antigravity จากระยะไกล",
			"La chiusura remota di Antigravity non è supportata su questo sistema operativo.",
			"Zdalne zamykanie Antigravity nie jest obsługiwane w tym systemie operacyjnym.",
			"إنهاء Antigravity عن بُعد غير مدعوم على نظام التشغيل هذا.",
			"Віддалене закриття Antigravity не підтримується в цій операційній системі.",
			"סגירת Antigravity מרחוק אינה נתמכת במערכת הפעלה זו.",
			"Penutupan jauh Antigravity tidak disokong pada sistem pengendalian ini.",
		)
	default:
		return i18n.T20For(
			uiLang,
			"退出电脑端 Antigravity 失败，请检查电脑状态后重试",
			"結束電腦端 Antigravity 失敗，請檢查電腦狀態後重試",
			"Failed to quit Antigravity on your computer. Please check your computer and try again.",
			"PC 側の Antigravity の終了に失敗しました。PC の状態を確認して再試行してください。",
			"Bilgisayarınızda Antigravity kapatılamadı. Lütfen bilgisayarınızı kontrol edip tekrar deneyin.",
			"Không thể thoát Antigravity trên máy tính. Vui lòng kiểm tra máy tính và thử lại.",
			"컴퓨터의 Antigravity를 종료하지 못했습니다. 컴퓨터 상태를 확인한 후 다시 시도하세요.",
			"Falha ao encerrar o Antigravity no computador. Verifique o computador e tente novamente.",
			"Не удалось закрыть Antigravity на компьютере. Проверьте компьютер и повторите попытку.",
			"No se pudo cerrar Antigravity en tu computadora. Revisa tu computadora e inténtalo de nuevo.",
			"Antigravity konnte auf deinem Computer nicht beendet werden. Bitte prüfe deinen Computer und versuche es erneut.",
			"Impossible de quitter Antigravity sur votre ordinateur. Vérifiez votre ordinateur et réessayez.",
			"Gagal menutup Antigravity di komputer Anda. Periksa komputer Anda lalu coba lagi.",
			"ปิด Antigravity บนคอมพิวเตอร์ไม่สำเร็จ กรุณาตรวจสอบคอมพิวเตอร์แล้วลองใหม่",
			"Impossibile chiudere Antigravity sul computer. Controlla il computer e riprova.",
			"Nie udało się zamknąć Antigravity na komputerze. Sprawdź komputer i spróbuj ponownie.",
			"تعذّر إنهاء Antigravity على حاسوبك. يرجى التحقق من حاسوبك والمحاولة مرة أخرى.",
			"Не вдалося закрити Antigravity на комп'ютері. Перевірте комп'ютер і спробуйте ще раз.",
			"סגירת Antigravity במחשב נכשלה. בדוק את המחשב ונסה שוב.",
			"Gagal menutup Antigravity pada komputer anda. Sila semak komputer anda dan cuba lagi.",
		)
	}
}

// HandleUpstreamStop handles POST /gateway/upstream/stop to gracefully quit the local
// Antigravity Desktop app (or pause/stop managed CLISupervisor). Opt-in via MGY_ALLOW_REMOTE_STOP=1,
// paired-only, fail-closed on active tasks, and strictly graceful (never SIGKILL or taskkill /F).
func (p *Proxy) HandleUpstreamStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)

	// Defense-in-depth: scoped guest share sessions must never control host process lifecycle.
	if _, isGuest := auth.GuestShareFromContext(r.Context()); isGuest {
		writeJSONStatus(w, http.StatusForbidden, UpstreamStopResponse{
			OK:      false,
			Code:    "pairing_required",
			Error:   "pairing_required",
			Message: formatUpstreamStopErrorMessage(uiLang, "pairing_required", 0),
		})
		return
	}
	// Reject unpaired TrustLAN synthetic identities (`lan-*`).
	if devID := p.resolveDeviceID(r); strings.HasPrefix(devID, "lan-") || strings.HasPrefix(devID, auth.GuestDevicePrefix) {
		writeJSONStatus(w, http.StatusForbidden, UpstreamStopResponse{
			OK:      false,
			Code:    "pairing_required",
			Error:   "pairing_required",
			Message: formatUpstreamStopErrorMessage(uiLang, "pairing_required", 0),
		})
		return
	}

	var cur *inspector.InstanceInfo
	if p.insp != nil {
		cur = p.insp.Current()
	}

	// Evaluate host policy and capability (uncached on explicit POST).
	capInfo := p.inspectUpstreamStopCapability(cur, false)
	if !capInfo.CanStop {
		httpCode := http.StatusConflict
		if capInfo.Reason == "remote_stop_disabled" {
			httpCode = http.StatusForbidden
		}
		writeJSONStatus(w, httpCode, UpstreamStopResponse{
			OK:      false,
			Code:    capInfo.Reason,
			Error:   capInfo.Reason,
			Target:  capInfo.Target,
			Message: formatUpstreamStopErrorMessage(uiLang, capInfo.Reason, 0),
		})
		return
	}

	// Fast path: already disconnected/stopped.
	activePort, _ := p.ActiveUpstream()
	if activePort <= 0 && (cur == nil || !cur.IsHealthy || cur.Port <= 0) {
		writeJSONStatus(w, http.StatusOK, UpstreamStopResponse{
			OK:      true,
			Status:  "already_stopped",
			Target:  capInfo.Target,
			Message: formatUpstreamStopStatusMessage(uiLang, "already_stopped", capInfo.Target),
		})
		return
	}

	// Singleflight guard for concurrent stop or mid-launch overlap.
	p.upstreamLaunch.mu.Lock()
	if p.upstreamLaunch.stopInFlight {
		target := p.upstreamLaunch.stopTarget
		if target == "" {
			target = capInfo.Target
		}
		p.upstreamLaunch.mu.Unlock()
		writeJSONStatus(w, http.StatusAccepted, UpstreamStopResponse{
			OK:      true,
			Status:  "stopping",
			Target:  target,
			Message: formatUpstreamStopStatusMessage(uiLang, "stopping", target),
		})
		return
	}
	cliSup := p.upstreamLaunch.cfg.CLISupervisor
	target, isManagedCLI := p.resolveStopTarget(cur, cliSup)
	p.upstreamLaunch.stopInFlight = true
	p.upstreamLaunch.stopTarget = target
	p.upstreamLaunch.mu.Unlock()

	released := false
	finishStop := func(succeeded bool) {
		if released {
			return
		}
		released = true
		p.upstreamLaunch.mu.Lock()
		p.upstreamLaunch.stopInFlight = false
		p.upstreamLaunch.stopTarget = ""
		p.upstreamLaunch.manuallyStopped = succeeded
		p.upstreamLaunch.mu.Unlock()
	}
	defer finishStop(false)

	// Fail-closed active task guard: never interrupt running or approval-waiting Agent tasks.
	if activeCount, uncertain := p.countActiveUpstreamTasks(r.Context()); activeCount > 0 || uncertain {
		finishStop(false)
		writeJSONStatus(w, http.StatusConflict, UpstreamStopResponse{
			OK:              false,
			Code:            "active_tasks_running",
			Error:           "active_tasks_running",
			Target:          target,
			ActiveTaskCount: activeCount,
			Message:         formatUpstreamStopErrorMessage(uiLang, "active_tasks_running", activeCount),
		})
		return
	}

	// Cancel any pending launch probes and mark manual stop before signaling so auto-launch
	// does not fight the graceful shutdown.
	p.stopUpstreamLaunchProbes()
	p.upstreamLaunch.mu.Lock()
	p.upstreamLaunch.manuallyStopped = true
	p.upstreamLaunch.mu.Unlock()

	stopCtx, cancel := context.WithTimeout(r.Context(), defaultUpstreamStopWaitTimeout+4*time.Second)
	defer cancel()

	var stopErr error
	if isManagedCLI && cliSup != nil {
		slog.Info("[UpstreamStop] 🛑 收到远程停止指令，正在优雅停止并暂停托管 Antigravity CLI")
		if stopper, ok := cliSup.(UpstreamCLIStopper); ok {
			_, stopErr = stopper.PauseManaged(stopCtx)
		} else {
			stopErr = inspector.ErrDesktopStopUnsupportedOS
		}
	} else {
		// If a CLISupervisor exists in standby alongside Desktop, pause it first so it will not
		// immediately spawn a fallback CLI daemon as soon as Desktop finishes quitting.
		if cliSup != nil {
			if stopper, ok := cliSup.(UpstreamCLIStopper); ok {
				_, _ = stopper.PauseManaged(stopCtx)
			}
		}

		connectedPID := 0
		if cur != nil {
			connectedPID = cur.PID
		}
		if target == "cli" && connectedPID > 0 {
			slog.Info("[UpstreamStop] 🛑 收到远程停止指令，正在优雅停止外部 Antigravity CLI", "pid", connectedPID)
			stopErr = p.invokeExternalCLIStop(stopCtx, connectedPID, defaultUpstreamStopWaitTimeout)
		} else {
			slog.Info("[UpstreamStop] 🛑 收到远程停止指令，正在优雅退出电脑端 Antigravity 桌面客户端", "pid", connectedPID)
			stopErr = p.invokeDesktopStop(stopCtx, inspector.DesktopStopOptions{
				ConnectedPID:   connectedPID,
				ConnectedIsCLI: target == "cli",
				WaitTimeout:    defaultUpstreamStopWaitTimeout,
			})
		}
	}

	if stopErr != nil && !errors.Is(stopErr, inspector.ErrDesktopStopNotRunning) {
		finishStop(false)
		httpCode, errCode := classifyDesktopStopErrCode(stopErr)
		slog.Warn("[UpstreamStop] ⚠️ 优雅退出电脑端 Antigravity 未完成", "code", errCode, "target", target, "err", stopErr)
		writeJSONStatus(w, httpCode, UpstreamStopResponse{
			OK:      false,
			Code:    errCode,
			Error:   errCode,
			Target:  target,
			Message: formatUpstreamStopErrorMessage(uiLang, errCode, 0),
		})
		return
	}

	// Clean exit confirmed: record manual stop, clear active proxy state, and refresh Inspector immediately.
	finishStop(true)
	p.updateUpstream(inspector.InstanceInfo{})
	if p.insp != nil {
		if br, ok := p.insp.(inspector.BackoffResetter); ok {
			br.ResetBackoff()
		}
		_ = p.triggerForceScan()
	}

	statusStr := "stopped"
	if errors.Is(stopErr, inspector.ErrDesktopStopNotRunning) {
		statusStr = "already_stopped"
	}
	slog.Info("[UpstreamStop] ✅ 电脑端 Antigravity 已优雅退出", "status", statusStr, "target", target)
	writeJSONStatus(w, http.StatusOK, UpstreamStopResponse{
		OK:      true,
		Status:  statusStr,
		Target:  target,
		Message: formatUpstreamStopStatusMessage(uiLang, statusStr, target),
	})
}
