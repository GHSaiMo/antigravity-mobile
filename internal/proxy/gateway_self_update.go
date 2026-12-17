package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/updater"
)

// GatewaySelfUpdateStatus describes the version status and live self-update job state of mgy itself.
type GatewaySelfUpdateStatus struct {
	OK                 bool   `json:"ok"`
	CurrentVersion     string `json:"currentVersion"`
	LatestVersion      string `json:"latestVersion,omitempty"`
	Tag                string `json:"tag,omitempty"`
	Channel            string `json:"channel,omitempty"`       // "stable" | "beta"
	InstallMethod      string `json:"installMethod,omitempty"` // "standalone" | "homebrew" | "winget" | "container" | "bind_mount" | "noexec" | "dev" | "go_run" | "readonly" | "policy" | "unsupported"
	HubHeadless        bool   `json:"hubHeadless,omitempty"`
	UpdateAvailable    bool   `json:"updateAvailable"`
	CanSelfUpdate      bool   `json:"canSelfUpdate"`
	CannotUpdateReason string `json:"cannotUpdateReason,omitempty"`
	RestartMode        string `json:"restartMode,omitempty"` // "exec" | "service" | "spawn" | "manual"
	OS                 string `json:"os"`
	Arch               string `json:"arch"`
	RunningCount       int    `json:"runningCount"`
	State              string `json:"state"` // "idle" | "checking" | "downloading" | "verifying" | "replacing" | "restarting" | "completed" | "failed"
	StageMessage       string `json:"stageMessage,omitempty"`
	TargetVersion      string `json:"targetVersion,omitempty"`
	Error              string `json:"error,omitempty"`
	CheckError         string `json:"checkError,omitempty"`
	ReleaseURL         string `json:"releaseUrl,omitempty"`
}

const (
	selfUpdateCheckTimeout     = 10 * time.Second
	selfUpdateCheckedTagMaxAge = 2 * time.Minute
)

var (
	selfUpdateJobTimeout     = 4 * time.Minute
	selfUpdateStaleActiveTTL = 4*time.Minute + 30*time.Second
)

type gatewaySelfUpdateState struct {
	mu                   sync.Mutex
	state                string
	stageKind            string // structured stage key ("checking" | "up_to_date" | "restarting" | "completed_manual" | "")
	stageMessage         string
	targetVersion        string
	latestTag            string
	activeChannel        string
	checkedLatestTag     string
	checkedLatestChannel string
	checkedLatestAt      time.Time
	lastRunningCount     int
	lastErr              string
	updatedAt            time.Time
}

const (
	selfUpdateChannelStable = "stable"
	selfUpdateChannelBeta   = "beta"
)

func resolveSelfUpdateChannel(queryChannel, queryBeta, bodyChannel string, bodyBeta bool, curVer string) string {
	for _, raw := range []string{bodyChannel, queryChannel} {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case selfUpdateChannelBeta, "prerelease", "pre-release":
			return selfUpdateChannelBeta
		case selfUpdateChannelStable, "release":
			return selfUpdateChannelStable
		}
	}
	if bodyBeta {
		return selfUpdateChannelBeta
	}
	switch strings.ToLower(strings.TrimSpace(queryBeta)) {
	case "1", "true", "yes", "on":
		return selfUpdateChannelBeta
	case "0", "false", "no", "off":
		return selfUpdateChannelStable
	}
	if strings.Contains(strings.TrimSpace(curVer), "-") {
		return selfUpdateChannelBeta
	}
	return selfUpdateChannelStable
}

func (p *Proxy) healStaleSelfUpdateLocked(uiLang string, now time.Time) {
	if !isSelfUpdateActiveState(p.selfUpdate.state) {
		return
	}
	if p.selfUpdate.updatedAt.IsZero() || now.Sub(p.selfUpdate.updatedAt) <= selfUpdateStaleActiveTTL {
		return
	}
	slog.Warn("[SelfUpdate] 检测到更新任务长时间无进展，自动重置为失败态以允许重试",
		"stuck_state", p.selfUpdate.state,
		"idle_for", now.Sub(p.selfUpdate.updatedAt).Round(time.Second))
	p.selfUpdate.state = "failed"
	p.selfUpdate.stageKind = ""
	p.selfUpdate.stageMessage = ""
	p.selfUpdate.lastErr = i18n.T20For(
		uiLang,
		"更新任务长时间无响应已自动终止，请重试",
		"更新任務長時間無回應已自動終止，請重試",
		"Update task stopped responding and was automatically reset; please retry",
		"更新タスクが応答しなくなったため自動リセットしました。再試行してください",
		"Güncelleme görevi yanıt vermeyi bıraktı ve otomatik olarak sıfırlandı; lütfen tekrar deneyin",
		"Tác vụ cập nhật không phản hồi và đã tự động đặt lại; vui lòng thử lại",
		"업데이트 작업이 응답하지 않아 자동으로 초기화되었습니다. 다시 시도해 주세요",
		"A tarefa de atualização parou de responder e foi redefinida; tente novamente",
		"Задача обновления перестала отвечать и была сброшена; повторите попытку",
		"La tarea de actualización dejó de responder y se restableció; inténtalo de nuevo",
		"Die Aktualisierung reagierte nicht mehr und wurde zurückgesetzt; bitte erneut versuchen",
		"La tâche de mise à jour ne répondait plus et a été réinitialisée ; veuillez réessayer",
		"Tugas pembaruan berhenti merespons dan direset otomatis; silakan coba lagi",
		"งานอัปเดตไม่ตอบสนองและถูกรีเซ็ตโดยอัตโนมัติ กรุณาลองอีกครั้ง",
		"L'attività di aggiornamento ha smesso di rispondere ed è stata reimpostata automaticamente; riprova",
		"Zadanie aktualizacji przestało odpowiadać i zostało automatycznie zresetowane; spróbuj ponownie",
		"توقفت مهمة التحديث عن الاستجابة وتمت إعادة تعيينها تلقائياً؛ يرجى إعادة المحاولة",
		"Завдання оновлення перестало відповідати та було автоматично скинуто; спробуйте ще раз",
		"משימת העדכון הפסיקה להגיב ואופסה אוטומטית; נא לנסות שוב",
		"Tugas kemas kini berhenti bertindak balas dan ditetapkan semula secara automatik; sila cuba lagi",
	)
	p.selfUpdate.updatedAt = now
}

func formatSelfUpdateStageMessage(lang, stageKind, rawMessage, targetVer string) string {
	switch stageKind {
	case "checking":
		return i18n.T20For(
			lang,
			"正在检查 mgy 最新版本...",
			"正在檢查 mgy 最新版本...",
			"Checking for latest mgy version...",
			"mgy の最新バージョンを確認中...",
			"En son mgy sürümü denetleniyor...",
			"Đang kiểm tra phiên bản mgy mới nhất...",
			"최신 mgy 버전을 확인하는 중...",
			"Verificando a versão mais recente do mgy...",
			"Проверка последней версии mgy...",
			"Comprobando la última versión de mgy...",
			"Suche nach der neuesten mgy-Version...",
			"Recherche de la dernière version de mgy...",
			"Memeriksa versi mgy terbaru...",
			"กำลังตรวจสอบเวอร์ชันล่าสุดของ mgy...",
			"Verifica dell'ultima versione di mgy in corso...",
			"Sprawdzanie najnowszej wersji mgy...",
			"جارٍ التحقق من أحدث إصدار لـ mgy...",
			"Перевірка останньої версії mgy...",
			"בודק את גרסת mgy האחרונה...",
			"Menyemak versi mgy terkini...",
		)
	case "up_to_date":
		return i18n.T20For(
			lang,
			"当前已是最新版本",
			"目前已是最新版本",
			"Already up to date",
			"すでに最新バージョンです",
			"Zaten güncel",
			"Đã là phiên bản mới nhất",
			"이미 최신 버전입니다",
			"Já está atualizado",
			"Уже установлена последняя версия",
			"Ya está actualizado",
			"Bereits auf dem neuesten Stand",
			"Déjà à jour",
			"Sudah versi terbaru",
			"เป็นเวอร์ชันล่าสุดแล้ว",
			"Già aggiornato all'ultima versione",
			"Wersja jest już aktualna",
			"محدّث لآخر إصدار",
			"Вже встановлено останню версію",
			"כבר מעודכן לגרסה האחרונה",
			"Sudah terkini",
		)
	case "restarting":
		return i18n.Sprintf20For(
			lang,
			"已安装 v%s，正在重启网关...",
			"已安裝 v%s，正在重新啟動閘道...",
			"Installed v%s, restarting gateway...",
			"v%s をインストールしました。ゲートウェイを再起動中...",
			"v%s yüklendi, ağ geçidi yeniden başlatılıyor...",
			"Đã cài đặt v%s, đang khởi động lại gateway...",
			"v%s 설치 완료, 게이트웨이를 재시작하는 중...",
			"v%s instalado, reiniciando o gateway...",
			"Установлена версия v%s, перезапуск шлюза...",
			"v%s instalada, reiniciando el gateway...",
			"v%s installiert, Gateway wird neu gestartet...",
			"v%s installée, redémarrage de la passerelle...",
			"v%s terpasang, memulai ulang gateway...",
			"ติดตั้ง v%s แล้ว กำลังรีสตาร์ท Gateway...",
			"v%s installata, riavvio del gateway in corso...",
			"Zainstalowano v%s, ponowne uruchamianie Gateway...",
			"تم تثبيت v%s، جارٍ إعادة تشغيل البوابة...",
			"Встановлено v%s, перезапуск шлюзу...",
			"גרסה v%s הותקנה, מפעיל מחדש את השער...",
			"v%s dipasang, memulakan semula get laluan...",
			targetVer,
		)
	case "completed_manual":
		return i18n.Sprintf20For(
			lang,
			"已安装 v%s，请重启网关使新版本生效",
			"已安裝 v%s，請重新啟動閘道以套用新版本",
			"Installed v%s; please restart the gateway to apply",
			"v%s をインストールしました。ゲートウェイを再起動してください",
			"v%s yüklendi; uygulamak için lütfen ağ geçidini yeniden başlatın",
			"Đã cài đặt v%s; vui lòng khởi động lại gateway để áp dụng",
			"v%s 설치 완료. 적용하려면 게이트웨이를 재시작하세요",
			"v%s instalado; reinicie o gateway para aplicar",
			"Установлена версия v%s; перезапустите шлюз для применения",
			"v%s instalada; reinicia el gateway para aplicarla",
			"v%s installiert; bitte starte das Gateway neu, um die Änderung anzuwenden",
			"v%s installée ; veuillez redémarrer la passerelle pour l'appliquer",
			"v%s terpasang; mulai ulang gateway untuk menerapkannya",
			"ติดตั้ง v%s แล้ว กรุณารีสตาร์ท Gateway เพื่อเริ่มใช้งาน",
			"v%s installata; riavvia il gateway per applicare l'aggiornamento",
			"Zainstalowano v%s; uruchom ponownie Gateway, aby zastosować zmianę",
			"تم تثبيت v%s؛ يرجى إعادة تشغيل البوابة للتطبيق",
			"Встановлено v%s; перезапустіть шлюз, щоб застосувати оновлення",
			"גרסה v%s הותקנה; יש להפעיל מחדש את השער כדי להחיל",
			"v%s dipasang; sila mulakan semula get laluan untuk mengguna pakai",
			targetVer,
		)
	default:
		return rawMessage
	}
}

func isSelfUpdateActiveState(state string) bool {
	switch state {
	case "checking", "downloading", "verifying", "replacing", "restarting":
		return true
	default:
		return false
	}
}

// SetGatewayVersion sets the running mgy binary version string (without or with leading "v").
func (p *Proxy) SetGatewayVersion(version string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gatewayVersion = strings.TrimSpace(version)
}

// GatewayVersion returns the normalized running mgy binary version string.
func (p *Proxy) GatewayVersion() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return updater.NormalizeVersion(p.gatewayVersion)
}

// SetSelfRestartFunc registers the callback that triggers a graceful gateway self-restart
// after a new binary has been verified and written to disk.
func (p *Proxy) SetSelfRestartFunc(fn func(binaryPath string), mode string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.selfRestartFn = fn
	p.selfRestartMode = strings.TrimSpace(mode)
}

func (p *Proxy) inspectSelfUpdateCapability(curVer, lang string) updater.SelfUpdateCapability {
	if p.selfUpdateCapFn != nil {
		return p.selfUpdateCapFn(curVer)
	}
	return updater.InspectSelfUpdateCapabilityForLang("", curVer, lang)
}

func (p *Proxy) checkLatestSelfTag(ctx context.Context, curVer, channel string, force bool, lang string) (string, error) {
	if channel == selfUpdateChannelBeta {
		if p.selfUpdateCheckBetaFn != nil {
			return p.selfUpdateCheckBetaFn(ctx, curVer, force)
		}
		if p.selfUpdateCheckFn != nil {
			return p.selfUpdateCheckFn(ctx, curVer, force)
		}
		tag, _, err := updater.CheckLatestBetaCached(ctx, curVer, force, updater.Options{
			CurrentVersion: curVer,
			Beta:           true,
			Lang:           lang,
		})
		return tag, err
	}
	if p.selfUpdateCheckFn != nil {
		return p.selfUpdateCheckFn(ctx, curVer, force)
	}
	tag, _, err := updater.CheckLatestCached(ctx, curVer, force, updater.Options{
		CurrentVersion: curVer,
		Lang:           lang,
	})
	return tag, err
}

func (p *Proxy) runSelfUpdate(ctx context.Context, opts updater.Options) (*updater.Result, error) {
	if p.selfUpdateRunFn != nil {
		return p.selfUpdateRunFn(ctx, opts)
	}
	return updater.Run(ctx, opts)
}

func (p *Proxy) selfRestartConfig() (func(string), string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	mode := p.selfRestartMode
	if mode == "" {
		if p.selfRestartFn != nil {
			mode = "exec"
		} else {
			mode = "manual"
		}
	}
	return p.selfRestartFn, mode
}

func (p *Proxy) safeRunningCount(ctx context.Context) int {
	if p.insp == nil {
		return 0
	}
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return 0
	}
	sctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if summary := p.computeGatewaySummary(sctx, false); summary != nil {
		return summary.RunningCount
	}
	return 0
}

func buildReleaseURL(tag, channel string) string {
	t := strings.TrimSpace(tag)
	if t == "" {
		return ""
	}
	if channel == selfUpdateChannelBeta && strings.Contains(t, "-") {
		return fmt.Sprintf("%s/%s/releases/tag/%s", updater.DefaultGitHubBaseURL, updater.RepoFromEnv(), updater.BetaChannelTag)
	}
	return fmt.Sprintf("%s/%s/releases/tag/%s", updater.DefaultGitHubBaseURL, updater.RepoFromEnv(), t)
}

// HandleGatewaySelfUpdate serves GET /gateway/self/update and POST /gateway/self/update/apply.
func (p *Proxy) HandleGatewaySelfUpdate(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/gateway/self/update":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p.handleGatewaySelfUpdateStatus(w, r)

	case "/gateway/self/update/apply":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p.handleGatewaySelfUpdateApply(w, r)

	default:
		http.NotFound(w, r)
	}
}

func (p *Proxy) handleGatewaySelfUpdateStatus(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	q := r.URL.Query()
	forceRefresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true") ||
		q.Get("force") == "1" || strings.EqualFold(q.Get("force"), "true")
	if forceRefresh {
		p.invalidateDesktopRemoteUpdateCache()
	}

	curVer := p.GatewayVersion()
	channel := resolveSelfUpdateChannel(q.Get("channel"), q.Get("beta"), "", false, curVer)
	capInfo := p.inspectSelfUpdateCapability(curVer, uiLang)
	_, restartMode := p.selfRestartConfig()

	p.selfUpdate.mu.Lock()
	p.healStaleSelfUpdateLocked(uiLang, time.Now())
	curState := p.selfUpdate.state
	if curState == "" {
		curState = "idle"
	}
	if forceRefresh && !isSelfUpdateActiveState(curState) {
		p.selfUpdate.state = "idle"
		p.selfUpdate.stageKind = ""
		p.selfUpdate.stageMessage = ""
		p.selfUpdate.lastErr = ""
		curState = "idle"
	}
	active := isSelfUpdateActiveState(curState)
	stageKind := p.selfUpdate.stageKind
	rawStageMsg := p.selfUpdate.stageMessage
	targetVer := p.selfUpdate.targetVersion
	jobLatestTag := p.selfUpdate.latestTag
	jobActiveChannel := p.selfUpdate.activeChannel
	jobErr := p.selfUpdate.lastErr
	cachedRunningCount := p.selfUpdate.lastRunningCount
	p.selfUpdate.mu.Unlock()
	if active && jobActiveChannel != "" {
		channel = jobActiveChannel
	}
	stageMsg := formatSelfUpdateStageMessage(uiLang, stageKind, rawStageMsg, targetVer)

	var latestTag string
	var checkErrMsg string
	runningCount := cachedRunningCount
	if active {
		latestTag = jobLatestTag
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), selfUpdateCheckTimeout)
		defer cancel()
		tag, err := p.checkLatestSelfTag(ctx, curVer, channel, forceRefresh, uiLang)
		latestTag = strings.TrimSpace(tag)
		if err != nil {
			checkErrMsg = err.Error()
		} else if latestTag != "" {
			p.selfUpdate.mu.Lock()
			p.selfUpdate.checkedLatestTag = latestTag
			p.selfUpdate.checkedLatestChannel = channel
			p.selfUpdate.checkedLatestAt = time.Now()
			p.selfUpdate.mu.Unlock()
		}
		if latestTag == "" && jobLatestTag != "" && (jobActiveChannel == "" || jobActiveChannel == channel) {
			latestTag = jobLatestTag
		}
		runningCount = p.safeRunningCount(r.Context())
		p.selfUpdate.mu.Lock()
		p.selfUpdate.lastRunningCount = runningCount
		p.selfUpdate.mu.Unlock()
	}

	latestVer := updater.NormalizeVersion(latestTag)
	if latestTag == "" && targetVer != "" && (jobActiveChannel == "" || jobActiveChannel == channel) {
		latestVer = updater.NormalizeVersion(targetVer)
		if t, err := updater.EnsureTag(latestVer); err == nil {
			latestTag = t
		}
	}

	updateAvailable := false
	if latestVer != "" && curVer != "" {
		updateAvailable = updater.IsNewer(latestVer, curVer)
	}

	installMethod := strings.TrimSpace(capInfo.InstallMethod)
	if installMethod == "" {
		if capInfo.CanUpdate {
			installMethod = "standalone"
		} else {
			installMethod = "unsupported"
		}
	}

	if config.GetDisableRemoteUpdate() {
		capInfo.CanUpdate = false
		installMethod = "policy"
		capInfo.Reason = i18n.T20For(
			uiLang,
			"宿主机策略已禁用远程更新",
			"主機策略已停用遠端更新",
			"Remote update disabled by host policy",
			"ホストポリシーによりリモート更新は無効化されています",
			"Uzak güncelleme ana bilgisayar politikasıyla devre dışı bırakıldı",
			"Cập nhật từ xa đã bị vô hiệu hóa theo chính sách máy chủ",
			"호스트 정책에 의해 원격 업데이트가 비활성화되었습니다",
			"Atualização remota desativada pela política do host",
			"Удалённое обновление отключено политикой хоста",
			"La actualización remota está desactivada por la política del host",
			"Remote-Update durch Host-Richtlinie deaktiviert",
			"Mise à jour à distance désactivée par la politique de l'hôte",
			"Pembaruan jarak jauh dinonaktifkan oleh kebijakan host",
			"การอัปเดตระยะไกลถูกปิดใช้งานตามนโยบายของโฮสต์",
			"Aggiornamento remoto disattivato dalla policy dell'host",
			"Zdalna aktualizacja jest wyłączona przez politykę hosta",
			"تم تعطيل التحديث عن بُعد بواسطة سياسة المضيف",
			"Віддалене оновлення вимкнено політикою хоста",
			"עדכון מרחוק מושבת לפי מדיניות המארח",
			"Kemas kini jauh dinyahdayakan oleh dasar hos",
		)
	}

	p.upstreamLaunch.mu.Lock()
	hubHeadless := p.upstreamLaunch.cfg.Headless
	p.upstreamLaunch.mu.Unlock()

	resp := GatewaySelfUpdateStatus{
		OK:                 true,
		CurrentVersion:     curVer,
		LatestVersion:      latestVer,
		Tag:                latestTag,
		Channel:            channel,
		InstallMethod:      installMethod,
		HubHeadless:        hubHeadless,
		UpdateAvailable:    updateAvailable,
		CanSelfUpdate:      capInfo.CanUpdate,
		CannotUpdateReason: capInfo.Reason,
		RestartMode:        restartMode,
		OS:                 runtime.GOOS,
		Arch:               runtime.GOARCH,
		RunningCount:       runningCount,
		State:              curState,
		StageMessage:       stageMsg,
		TargetVersion:      targetVer,
		Error:              jobErr,
		CheckError:         checkErrMsg,
		ReleaseURL:         buildReleaseURL(latestTag, channel),
	}
	writeJSONStatus(w, http.StatusOK, resp)
}

func (p *Proxy) handleGatewaySelfUpdateApply(w http.ResponseWriter, r *http.Request) {
	if config.GetDisableRemoteUpdate() {
		writeJSONError(w, "remote update disabled by host policy", http.StatusForbidden)
		return
	}
	uiLang := resolveRequestUILang(r)
	var req struct {
		Confirm bool   `json:"confirm"`
		Channel string `json:"channel"`
		Beta    bool   `json:"beta"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
		return
	}
	if !req.Confirm {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "请确认后再执行 mgy 网关更新", "請確認後再執行 mgy 閘道更新", "Please confirm before updating the mgy gateway", "mgy ゲートウェイを更新する前に確認してください", "Lütfen mgy ağ geçidini güncellemeden önce onaylayın", "Vui lòng xác nhận trước khi cập nhật gateway mgy", "mgy 게이트웨이를 업데이트하기 전에 확인해 주세요", "Confirme antes de atualizar o gateway mgy", "Подтвердите перед обновлением шлюза mgy", "Confirma antes de actualizar el Gateway mgy", "Bitte bestätige vor dem Aktualisieren des mgy-Gateways", "Veuillez confirmer avant de mettre à jour la passerelle mgy", "Harap konfirmasi sebelum memperbarui gateway mgy", "กรุณายืนยันก่อนอัปเดต mgy Gateway", "Conferma prima di aggiornare il gateway mgy", "Potwierdź przed aktualizacją Gateway mgy", "يرجى التأكيد قبل تحديث بوابة mgy", "Підтвердьте перед оновленням шлюзу mgy", "יש לאשר לפני עדכון שער mgy", "Sila sahkan sebelum mengemas kini get laluan mgy"))
		return
	}

	curVer := p.GatewayVersion()
	channel := resolveSelfUpdateChannel(r.URL.Query().Get("channel"), r.URL.Query().Get("beta"), req.Channel, req.Beta, curVer)
	isBetaChannel := channel == selfUpdateChannelBeta
	capInfo := p.inspectSelfUpdateCapability(curVer, uiLang)
	if !capInfo.CanUpdate {
		reason := capInfo.Reason
		if reason == "" {
			reason = i18n.T20For(
				uiLang,
				"当前环境不支持远程自动更新，请在电脑端执行 mgy update",
				"目前環境不支援遠端自動更新，請在電腦端執行 mgy update",
				"Remote auto-update is not supported in this environment. Run `mgy update` on your computer.",
				"この環境ではリモート自動更新に対応していません。PCで `mgy update` を実行してください。",
				"Bu ortamda uzaktan otomatik güncelleme desteklenmiyor. Bilgisayarınızda `mgy update` komutunu çalıştırın.",
				"Môi trường hiện tại không hỗ trợ tự cập nhật từ xa. Hãy chạy `mgy update` trên máy tính.",
				"현재 환경에서는 원격 자동 업데이트를 지원하지 않습니다. 컴퓨터에서 `mgy update`를 실행하세요.",
				"A atualização automática remota não é suportada neste ambiente. Execute `mgy update` no computador.",
				"Удалённое автообновление не поддерживается в этой среде. Выполните `mgy update` на компьютере.",
				"La actualización automática remota no es compatible en este entorno. Ejecuta `mgy update` en tu computadora.",
				"Remote-Auto-Update wird in dieser Umgebung nicht unterstützt. Führe `mgy update` auf deinem Computer aus.",
				"La mise à jour automatique à distance n'est pas prise en charge dans cet environnement. Exécutez `mgy update` sur votre ordinateur.",
				"Pembaruan otomatis jarak jauh tidak didukung di lingkungan ini. Jalankan `mgy update` di komputer Anda.",
				"สภาพแวดล้อมนี้ไม่รองรับการอัปเดตอัตโนมัติจากระยะไกล กรุณารัน `mgy update` บนคอมพิวเตอร์ของคุณ",
				"L'aggiornamento automatico remoto non è supportato in questo ambiente. Esegui `mgy update` sul computer.",
				"Zdalna automatyczna aktualizacja nie jest obsługiwana w tym środowisku. Uruchom `mgy update` na komputerze.",
				"التحديث التلقائي عن بُعد غير مدعوم في هذه البيئة. نفّذ `mgy update` على حاسوبك.",
				"Віддалене автооновлення не підтримується в цьому середовищі. Виконайте `mgy update` на комп'ютері.",
				"עדכון אוטומטי מרחוק אינו נתמך בסביבה זו. יש להריץ `mgy update` במחשב שלך.",
				"Kemas kini automatik jauh tidak disokong dalam persekitaran ini. Sila jalankan `mgy update` pada komputer anda.",
			)
		}
		writeRPCError(w, http.StatusBadRequest, reason)
		return
	}

	p.selfUpdate.mu.Lock()
	now := time.Now()
	p.healStaleSelfUpdateLocked(uiLang, now)
	if isSelfUpdateActiveState(p.selfUpdate.state) {
		curState := p.selfUpdate.state
		stageMsg := formatSelfUpdateStageMessage(uiLang, p.selfUpdate.stageKind, p.selfUpdate.stageMessage, p.selfUpdate.targetVersion)
		p.selfUpdate.mu.Unlock()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"accepted": true,
			"state":    curState,
			"message": firstNonEmpty(stageMsg, i18n.T20For(
				uiLang,
				"mgy 网关更新正在进行中",
				"mgy 閘道更新正在進行中",
				"mgy gateway update is already in progress",
				"mgy ゲートウェイの更新が進行中です",
				"mgy ağ geçidi güncellemesi zaten devam ediyor",
				"Quá trình cập nhật gateway mgy đang diễn ra",
				"mgy 게이트웨이 업데이트가 이미 진행 중입니다",
				"A atualização do gateway mgy já está em andamento",
				"Обновление шлюза mgy уже выполняется",
				"La actualización del gateway mgy ya está en curso",
				"Die Aktualisierung des mgy-Gateways läuft bereits",
				"La mise à jour de la passerelle mgy est déjà en cours",
				"Pembaruan gateway mgy sedang berlangsung",
				"กำลังอัปเดต mgy Gateway อยู่แล้ว",
				"L'aggiornamento del gateway mgy è già in corso",
				"Aktualizacja Gateway mgy jest już w toku",
				"تحديث بوابة mgy قيد التقدم بالفعل",
				"Оновлення шлюзу mgy вже триває",
				"עדכון שער mgy כבר מתבצע",
				"Kemas kini get laluan mgy sedang dijalankan",
			)),
		})
		return
	}
	var reusedTargetTag string
	if !isBetaChannel {
		if rawTag := strings.TrimSpace(p.selfUpdate.checkedLatestTag); rawTag != "" &&
			(p.selfUpdate.checkedLatestChannel == "" || p.selfUpdate.checkedLatestChannel == selfUpdateChannelStable) &&
			!strings.EqualFold(rawTag, updater.BetaChannelTag) &&
			!p.selfUpdate.checkedLatestAt.IsZero() &&
			now.Sub(p.selfUpdate.checkedLatestAt) <= selfUpdateCheckedTagMaxAge {
			if validTag, err := updater.EnsureTag(rawTag); err == nil {
				if curVer == "" || updater.IsNewer(updater.NormalizeVersion(validTag), curVer) {
					reusedTargetTag = validTag
				}
			}
		}
	}
	p.selfUpdate.state = "checking"
	p.selfUpdate.stageKind = "checking"
	p.selfUpdate.stageMessage = formatSelfUpdateStageMessage(uiLang, "checking", "", "")
	p.selfUpdate.activeChannel = channel
	if reusedTargetTag != "" {
		p.selfUpdate.targetVersion = updater.NormalizeVersion(reusedTargetTag)
		p.selfUpdate.latestTag = reusedTargetTag
	} else {
		p.selfUpdate.targetVersion = ""
	}
	p.selfUpdate.lastErr = ""
	p.selfUpdate.updatedAt = now
	p.selfUpdate.mu.Unlock()

	restartFn, restartMode := p.selfRestartConfig()
	restartDelay := p.selfRestartDelay
	if restartDelay <= 0 {
		// Exceed the 1200ms client poll interval so active mobile/web pollers reliably observe
		// state="restarting" before TCP/relay sockets drop during process handover.
		restartDelay = 1500 * time.Millisecond
	}

	safeGo("selfUpdate.run", func() {
		ctx, cancel := context.WithTimeout(context.Background(), selfUpdateJobTimeout)
		defer cancel()

		setStage := func(stage, detail string) {
			p.selfUpdate.mu.Lock()
			p.selfUpdate.state = stage
			p.selfUpdate.stageKind = ""
			p.selfUpdate.stageMessage = detail
			p.selfUpdate.updatedAt = time.Now()
			p.selfUpdate.mu.Unlock()
		}

		res, err := p.runSelfUpdate(ctx, updater.Options{
			CurrentVersion: curVer,
			TargetVersion:  reusedTargetTag,
			Beta:           isBetaChannel,
			Out:            io.Discard,
			Lang:           uiLang,
			OnProgress: func(stage, detail string) {
				setStage(stage, detail)
			},
		})
		if err != nil {
			slog.Warn("[SelfUpdate] mgy 远程自动更新失败", "err", err)
			p.selfUpdate.mu.Lock()
			p.selfUpdate.state = "failed"
			p.selfUpdate.stageKind = ""
			p.selfUpdate.stageMessage = ""
			p.selfUpdate.lastErr = err.Error()
			p.selfUpdate.updatedAt = time.Now()
			p.selfUpdate.mu.Unlock()
			return
		}

		if res == nil || (!res.Updated && res.UpToDate) {
			latestTag := ""
			if res != nil {
				latestTag = res.Tag
			}
			p.selfUpdate.mu.Lock()
			p.selfUpdate.state = "completed"
			p.selfUpdate.stageKind = "up_to_date"
			p.selfUpdate.stageMessage = formatSelfUpdateStageMessage(uiLang, "up_to_date", "", "")
			if latestTag != "" {
				p.selfUpdate.latestTag = latestTag
			}
			p.selfUpdate.lastErr = ""
			p.selfUpdate.updatedAt = time.Now()
			p.selfUpdate.mu.Unlock()
			return
		}

		if res.Tag != "" {
			if isBetaChannel {
				updater.SaveCachedLatestBetaTag(res.Tag)
			} else {
				updater.SaveCachedLatestTag(res.Tag)
			}
		}

		slog.Info("✅ [SelfUpdate] mgy 新版本已校验并替换就绪",
			"from", res.CurrentVersion,
			"to", res.LatestVersion,
			"target", res.TargetPath,
			"restart_mode", restartMode)

		if restartFn != nil {
			p.selfUpdate.mu.Lock()
			p.selfUpdate.state = "restarting"
			p.selfUpdate.stageKind = "restarting"
			p.selfUpdate.targetVersion = res.LatestVersion
			p.selfUpdate.latestTag = res.Tag
			p.selfUpdate.stageMessage = formatSelfUpdateStageMessage(uiLang, "restarting", "", res.LatestVersion)
			p.selfUpdate.lastErr = ""
			p.selfUpdate.updatedAt = time.Now()
			p.selfUpdate.mu.Unlock()

			time.Sleep(restartDelay)
			restartFn(res.TargetPath)
			return
		}

		p.selfUpdate.mu.Lock()
		p.selfUpdate.state = "completed"
		p.selfUpdate.stageKind = "completed_manual"
		p.selfUpdate.targetVersion = res.LatestVersion
		p.selfUpdate.latestTag = res.Tag
		p.selfUpdate.stageMessage = formatSelfUpdateStageMessage(uiLang, "completed_manual", "", res.LatestVersion)
		p.selfUpdate.lastErr = ""
		p.selfUpdate.updatedAt = time.Now()
		p.selfUpdate.mu.Unlock()
	})

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":          true,
		"accepted":    true,
		"state":       "checking",
		"restartMode": restartMode,
		"message": i18n.T20For(
			uiLang,
			"已开始下载并更新 mgy 网关",
			"已開始下載並更新 mgy 閘道",
			"Started downloading and updating mgy gateway",
			"mgy ゲートウェイのダウンロードと更新を開始しました",
			"mgy ağ geçidini indirme ve güncelleme başlatıldı",
			"Đã bắt đầu tải xuống và cập nhật gateway mgy",
			"mgy 게이트웨이 다운로드 및 업데이트를 시작했습니다",
			"Download e atualização do gateway mgy iniciados",
			"Запущена загрузка и обновление шлюза mgy",
			"Se inició la descarga y actualización del gateway mgy",
			"Download und Aktualisierung des mgy-Gateways gestartet",
			"Téléchargement et mise à jour de la passerelle mgy démarrés",
			"Mulai mengunduh dan memperbarui gateway mgy",
			"เริ่มดาวน์โหลดและอัปเดต mgy Gateway แล้ว",
			"Download e aggiornamento del gateway mgy avviati",
			"Rozpoczęto pobieranie i aktualizację Gateway mgy",
			"بدأ تنزيل وتحديث بوابة mgy",
			"Розпочато завантаження та оновлення шлюзу mgy",
			"החלה הורדה ועדכון של שער mgy",
			"Mula memuat turun dan mengemas kini get laluan mgy",
		),
	})
}
