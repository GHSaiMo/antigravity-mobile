package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
)

const (
	defaultUpstreamLaunchCooldown = 30 * time.Second
	defaultUpstreamLaunchWindow   = 20 * time.Second
	desktopCapabilityCacheTTL     = 5 * time.Second
)

// UpstreamCLIWaker is implemented by *inspector.CLISupervisor to coordinate
// on-demand upstream launch requests with managed CLI supervision.
type UpstreamCLIWaker interface {
	Wakeup()
	PreferCLI() bool
	Status() inspector.CLISupervisorStatus
}

// UpstreamCLIReloader is optionally implemented by *inspector.CLISupervisor to restart
// a mgy-managed Antigravity CLI process after persisting local CLI settings.
type UpstreamCLIReloader interface {
	RestartManaged() bool
}

// UpstreamCLIStopper is optionally implemented by *inspector.CLISupervisor to gracefully stop
// and pause a mgy-managed Antigravity CLI process so it does not auto-restart after remote stop.
type UpstreamCLIStopper interface {
	PauseManaged(ctx context.Context) (stoppedManaged bool, err error)
}

// UpstreamLaunchConfig configures remote/auto upstream launch and graceful stop behavior on Proxy.
type UpstreamLaunchConfig struct {
	Headless           bool
	AllowRemoteLaunch  *bool
	AllowRemoteStop    *bool
	AutoLaunchMode     string
	CLISupervisor      UpstreamCLIWaker
	DesktopProxyLoader func() inspector.DesktopLaunchOptions
}

// UpstreamLaunchCapability describes whether and how this gateway can launch Antigravity locally.
type UpstreamLaunchCapability struct {
	CanLaunch   bool
	Target      string // "desktop" | "cli" | ""
	State       string // "idle" | "launching" | "cooldown"
	Reason      string // sanitized machine code when CanLaunch is false
	CooldownSec int
}

// UpstreamLaunchResponse is returned by POST /gateway/upstream/launch.
type UpstreamLaunchResponse struct {
	OK                   bool   `json:"ok"`
	Status               string `json:"status,omitempty"` // "launching" | "already_running" | "already_starting" | "cooldown"
	Target               string `json:"target,omitempty"` // "desktop" | "cli"
	Code                 string `json:"code,omitempty"`
	Error                string `json:"error,omitempty"`
	Message              string `json:"message,omitempty"`
	CooldownRemainingSec int    `json:"cooldown_remaining_sec,omitempty"`
}

type upstreamLaunchState struct {
	mu              sync.Mutex
	cfg             UpstreamLaunchConfig
	inFlight        bool
	stopInFlight    bool
	stopTarget      string
	manuallyStopped bool
	lastLaunch      time.Time
	lastTarget      string
	probeCancel     context.CancelFunc

	cachedCap   inspector.DesktopLaunchCapability
	cachedCapAt time.Time

	cooldown          time.Duration
	launchingWindow   time.Duration
	probeDelays       []time.Duration
	probeDesktopFn    func() inspector.DesktopLaunchCapability
	launchDesktopFn   func(opts inspector.DesktopLaunchOptions) error
	probeStopCapFn    func(fresh bool) inspector.DesktopStopCapability
	stopDesktopFn     func(ctx context.Context, opts inspector.DesktopStopOptions) error
	stopExternalCLIFn func(ctx context.Context, pid int, waitTimeout time.Duration) error
	nowFn             func() time.Time
}

func isNilUpstreamCLIWaker(w UpstreamCLIWaker) bool {
	if w == nil {
		return true
	}
	rv := reflect.ValueOf(w)
	return rv.Kind() == reflect.Ptr && rv.IsNil()
}

// SetUpstreamLaunchConfig configures upstream desktop/CLI launching on this Proxy.
func (p *Proxy) SetUpstreamLaunchConfig(cfg UpstreamLaunchConfig) {
	if p == nil {
		return
	}
	if isNilUpstreamCLIWaker(cfg.CLISupervisor) {
		cfg.CLISupervisor = nil
	}
	p.upstreamLaunch.mu.Lock()
	p.upstreamLaunch.cfg = cfg
	p.upstreamLaunch.cachedCapAt = time.Time{}
	p.upstreamLaunch.mu.Unlock()
}

// hasActiveUpstreamTasksForReload performs a fresh upstream trajectory check before restarting a
// managed CLI child process so an active or waiting turn is never interrupted. Fail-closed: if the
// live check cannot confirm idle state, it returns true to defer the restart.
func (p *Proxy) hasActiveUpstreamTasksForReload(ctx context.Context) bool {
	if p == nil {
		return false
	}
	if p.HasActiveLocalSideQuestions(time.Now()) {
		return true
	}
	if p.safeRunningCount(ctx) > 0 {
		return true
	}
	if port, _ := p.ActiveUpstream(); port <= 0 {
		return false
	}
	qCtx := ctx
	if qCtx == nil {
		qCtx = context.Background()
	}
	qCtx, cancel := context.WithTimeout(qCtx, 1500*time.Millisecond)
	defer cancel()
	body, status, err := p.callUpstreamRPC(qCtx, "GetAllCascadeTrajectories", map[string]interface{}{})
	if err != nil || status < 200 || status >= 300 || len(body) == 0 {
		return true
	}
	var parsed struct {
		TrajectorySummaries map[string]struct {
			Status       string        `json:"status"`
			WaitingSteps []interface{} `json:"waitingSteps"`
		} `json:"trajectorySummaries"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return true
	}
	for _, s := range parsed.TrajectorySummaries {
		if strings.EqualFold(strings.TrimSpace(s.Status), "CASCADE_RUN_STATUS_RUNNING") || len(s.WaitingSteps) > 0 {
			return true
		}
	}
	return false
}

// tryReloadManagedCLI restarts the mgy-managed Antigravity CLI child process when it is
// currently the active upstream AND completely idle (no running conversations or /btw tasks).
// Returns (reloaded, deferredBecauseActive). External (non-supervised) CLI daemons are never killed.
func (p *Proxy) tryReloadManagedCLI(ctx context.Context) (bool, bool) {
	if p == nil {
		return false, false
	}
	p.upstreamLaunch.mu.Lock()
	sup := p.upstreamLaunch.cfg.CLISupervisor
	p.upstreamLaunch.mu.Unlock()
	if isNilUpstreamCLIWaker(sup) {
		return false, false
	}
	reloader, ok := sup.(UpstreamCLIReloader)
	if !ok {
		return false, false
	}
	st := sup.Status()
	if st.State != inspector.CLISupervisorRunning || st.PID <= 0 {
		return false, false
	}
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.PID > 0 && cur.PID != st.PID {
			// Connected to an externally managed CLI daemon, not our supervised child.
			return false, false
		}
	}
	if p.hasActiveUpstreamTasksForReload(ctx) {
		return false, true
	}
	return reloader.RestartManaged(), false
}

func (p *Proxy) upstreamLaunchNow() time.Time {
	if p != nil && p.upstreamLaunch.nowFn != nil {
		return p.upstreamLaunch.nowFn()
	}
	return time.Now()
}

func (p *Proxy) upstreamLaunchCooldown() time.Duration {
	if p != nil && p.upstreamLaunch.cooldown > 0 {
		return p.upstreamLaunch.cooldown
	}
	return defaultUpstreamLaunchCooldown
}

func (p *Proxy) upstreamLaunchWindow() time.Duration {
	if p != nil && p.upstreamLaunch.launchingWindow > 0 {
		return p.upstreamLaunch.launchingWindow
	}
	return defaultUpstreamLaunchWindow
}

func (p *Proxy) upstreamLaunchProbeDelays() []time.Duration {
	if p != nil && len(p.upstreamLaunch.probeDelays) > 0 {
		return p.upstreamLaunch.probeDelays
	}
	return []time.Duration{
		1 * time.Second,
		2 * time.Second,
		3500 * time.Millisecond,
		5 * time.Second,
		8 * time.Second,
		12 * time.Second,
		18 * time.Second,
	}
}

func (p *Proxy) effectiveAllowRemoteLaunchLocked() bool {
	if p.upstreamLaunch.cfg.AllowRemoteLaunch != nil {
		return *p.upstreamLaunch.cfg.AllowRemoteLaunch
	}
	return config.GetAllowRemoteLaunch()
}

func (p *Proxy) effectiveAutoLaunchMode() string {
	p.upstreamLaunch.mu.Lock()
	raw := strings.ToLower(strings.TrimSpace(p.upstreamLaunch.cfg.AutoLaunchMode))
	p.upstreamLaunch.mu.Unlock()
	if raw == "" {
		return config.GetAutoLaunchUpstream()
	}
	switch raw {
	case "desktop", "app":
		return "desktop"
	case "cli":
		return "cli"
	default:
		return "off"
	}
}

func (p *Proxy) probeDesktopCapability(allowCache bool) inspector.DesktopLaunchCapability {
	p.upstreamLaunch.mu.Lock()
	probeFn := p.upstreamLaunch.probeDesktopFn
	now := p.upstreamLaunchNow()
	if allowCache && probeFn == nil && !p.upstreamLaunch.cachedCapAt.IsZero() && now.Sub(p.upstreamLaunch.cachedCapAt) < desktopCapabilityCacheTTL {
		cached := p.upstreamLaunch.cachedCap
		p.upstreamLaunch.mu.Unlock()
		return cached
	}
	p.upstreamLaunch.mu.Unlock()

	var capInfo inspector.DesktopLaunchCapability
	if probeFn != nil {
		capInfo = probeFn()
	} else if allowCache {
		capInfo = inspector.ProbeDesktopLaunchCapability()
	} else {
		capInfo = inspector.ProbeDesktopLaunchCapabilityFresh()
	}

	if probeFn == nil {
		p.upstreamLaunch.mu.Lock()
		p.upstreamLaunch.cachedCap = capInfo
		p.upstreamLaunch.cachedCapAt = p.upstreamLaunchNow()
		p.upstreamLaunch.mu.Unlock()
	}
	return capInfo
}

func (p *Proxy) currentLaunchStateLocked(now time.Time) (state string, cooldownRem int) {
	if p.upstreamLaunch.inFlight {
		return "launching", 0
	}
	if p.upstreamLaunch.lastLaunch.IsZero() {
		return "idle", 0
	}
	elapsed := now.Sub(p.upstreamLaunch.lastLaunch)
	cooldown := p.upstreamLaunchCooldown()
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed < cooldown {
		rem := int(math.Ceil((cooldown - elapsed).Seconds()))
		if rem < 1 {
			rem = 1
		}
		if elapsed < p.upstreamLaunchWindow() {
			return "launching", rem
		}
		return "cooldown", rem
	}
	return "idle", 0
}

func (p *Proxy) inspectUpstreamLaunchCapability(allowCache bool) UpstreamLaunchCapability {
	if p == nil {
		return UpstreamLaunchCapability{CanLaunch: false, State: "idle", Reason: "remote_launch_disabled"}
	}

	p.upstreamLaunch.mu.Lock()
	headless := p.upstreamLaunch.cfg.Headless
	allowRemote := p.effectiveAllowRemoteLaunchLocked()
	cliSup := p.upstreamLaunch.cfg.CLISupervisor
	now := p.upstreamLaunchNow()
	state, cooldownRem := p.currentLaunchStateLocked(now)
	p.upstreamLaunch.mu.Unlock()

	if headless {
		return UpstreamLaunchCapability{CanLaunch: false, State: "idle", Reason: "headless_hub"}
	}
	if !allowRemote {
		return UpstreamLaunchCapability{CanLaunch: false, State: "idle", Reason: "remote_launch_disabled"}
	}

	// Guard against accidentally waking the primary default Antigravity app or an unscoped CLI
	// under strict profile/data-dir pinning: only a validated per-profile launcher may be opened
	// (on macOS: an explicit MGY_DESKTOP_APP_PATH or the unique bundle declaring MGYProfile, never
	// com.google.antigravity; elsewhere: an explicit MGY_DESKTOP_APP_PATH).
	if config.StrictAntigravityDataDirEnabled() {
		var res inspector.ProfileLauncherResolution
		if allowCache {
			res = inspector.CachedStrictDesktopLaunchTarget()
		} else {
			res = inspector.ResolveStrictDesktopLaunchTarget()
		}
		if res.Path == "" {
			return UpstreamLaunchCapability{
				CanLaunch: false,
				Target:    "desktop",
				State:     "idle",
				Reason:    "profile_remote_launch_disabled",
			}
		}
		deskCap := p.probeDesktopCapability(allowCache)
		if deskCap.CanLaunch {
			return UpstreamLaunchCapability{
				CanLaunch:   true,
				Target:      "desktop",
				State:       state,
				CooldownSec: cooldownRem,
			}
		}
		reason := deskCap.Reason
		if reason == "" {
			reason = inspector.LaunchReasonAppNotFound
		}
		return UpstreamLaunchCapability{
			CanLaunch: false,
			Target:    "desktop",
			State:     state,
			Reason:    reason,
		}
	}

	// Coordinate with CLISupervisor: if -cli / MGY_PREFER_TARGET=cli is active, wake the managed CLI
	// instead of spawning an unexpected Desktop GUI window.
	if cliSup != nil && cliSup.PreferCLI() {
		st := cliSup.Status()
		if st.State == inspector.CLISupervisorBinaryMissing {
			return UpstreamLaunchCapability{
				CanLaunch: false,
				Target:    "cli",
				State:     state,
				Reason:    "cli_binary_missing",
			}
		}
		return UpstreamLaunchCapability{
			CanLaunch:   true,
			Target:      "cli",
			State:       state,
			CooldownSec: cooldownRem,
		}
	}

	deskCap := p.probeDesktopCapability(allowCache)
	if deskCap.CanLaunch {
		return UpstreamLaunchCapability{
			CanLaunch:   true,
			Target:      "desktop",
			State:       state,
			CooldownSec: cooldownRem,
		}
	}

	// If desktop cannot launch on this host (e.g. headless Linux / Windows Session 0) but
	// CLISupervisor is configured and has its binary, gracefully fall back to waking CLI.
	if cliSup != nil && cliSup.Status().State != inspector.CLISupervisorBinaryMissing {
		return UpstreamLaunchCapability{
			CanLaunch:   true,
			Target:      "cli",
			State:       state,
			CooldownSec: cooldownRem,
		}
	}

	reason := deskCap.Reason
	if reason == "" {
		reason = inspector.LaunchReasonAppNotFound
	}
	return UpstreamLaunchCapability{
		CanLaunch: false,
		Target:    "desktop",
		State:     state,
		Reason:    reason,
	}
}

func (p *Proxy) onUpstreamConnectedResetLaunch() {
	if p == nil {
		return
	}
	p.upstreamLaunch.mu.Lock()
	cancel := p.upstreamLaunch.probeCancel
	p.upstreamLaunch.probeCancel = nil
	p.upstreamLaunch.inFlight = false
	p.upstreamLaunch.lastLaunch = time.Time{}
	if !p.upstreamLaunch.stopInFlight {
		p.upstreamLaunch.manuallyStopped = false
	}
	p.upstreamLaunch.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (p *Proxy) stopUpstreamLaunchProbes() {
	if p == nil {
		return
	}
	p.upstreamLaunch.mu.Lock()
	cancel := p.upstreamLaunch.probeCancel
	p.upstreamLaunch.probeCancel = nil
	p.upstreamLaunch.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (p *Proxy) startPostLaunchProbes() {
	if p == nil || p.insp == nil {
		return
	}
	if br, ok := p.insp.(inspector.BackoffResetter); ok {
		br.ResetBackoff()
	}

	ctx, cancel := context.WithCancel(context.Background())
	p.upstreamLaunch.mu.Lock()
	prev := p.upstreamLaunch.probeCancel
	p.upstreamLaunch.probeCancel = cancel
	delays := p.upstreamLaunchProbeDelays()
	p.upstreamLaunch.mu.Unlock()
	if prev != nil {
		prev()
	}

	safeGo("upstreamLaunch.probeLoop", func() {
		defer cancel()
		for _, d := range delays {
			timer := time.NewTimer(d)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			if port, _ := p.ActiveUpstream(); port > 0 {
				return
			}
			if br, ok := p.insp.(inspector.BackoffResetter); ok {
				br.ResetBackoff()
			}
			if info := p.triggerForceScan(); info != nil && info.IsHealthy && info.Port > 0 {
				p.mu.RLock()
				curPort := p.activePort
				p.mu.RUnlock()
				if curPort == 0 {
					p.updateUpstream(*info)
				}
				return
			}
		}
	})
}

func (p *Proxy) invokeDesktopLaunch() error {
	p.upstreamLaunch.mu.Lock()
	launchFn := p.upstreamLaunch.launchDesktopFn
	proxyLoader := p.upstreamLaunch.cfg.DesktopProxyLoader
	p.upstreamLaunch.mu.Unlock()

	opts := inspector.DesktopLaunchOptions{Background: true}
	if proxyLoader != nil {
		opts = proxyLoader()
		opts.Background = true
	}
	if launchFn != nil {
		return launchFn(opts)
	}
	return inspector.LaunchDesktopApp(opts)
}

func classifyDesktopLaunchErrCode(err error) (int, string) {
	switch {
	case errors.Is(err, inspector.ErrDesktopNonInteractiveSession):
		return http.StatusConflict, inspector.LaunchReasonNonInteractiveSession
	case errors.Is(err, inspector.ErrDesktopGUISessionUnavailable):
		return http.StatusConflict, inspector.LaunchReasonGUISessionUnavailable
	case errors.Is(err, inspector.ErrDesktopAppNotFound):
		return http.StatusConflict, inspector.LaunchReasonAppNotFound
	case errors.Is(err, inspector.ErrDesktopUnsupportedOS):
		return http.StatusConflict, inspector.LaunchReasonUnsupportedOS
	case errors.Is(err, inspector.ErrDesktopProfileIsolated):
		return http.StatusConflict, inspector.LaunchReasonProfileIsolated
	default:
		return http.StatusInternalServerError, "launch_failed"
	}
}

func formatUpstreamLaunchErrorMessage(uiLang, code string) string {
	switch code {
	case "pairing_required":
		return i18n.T20For(
			uiLang,
			"远程启动电脑端 Antigravity 需要先完成设备配对授权",
			"遠端啟動電腦端 Antigravity 需要先完成裝置配對授權",
			"Device pairing is required before remotely launching Antigravity on your computer.",
			"PC 側の Antigravity をリモート起動するには、先に端末のペアリング認証が必要です。",
			"Bilgisayarınızda Antigravity'yi uzaktan başlatmadan önce cihaz eşleştirmesi gereklidir.",
			"Cần ghép nối thiết bị trước khi khởi chạy Antigravity từ xa trên máy tính.",
			"컴퓨터에서 Antigravity를 원격 실행하려면 먼저 기기 페어링이 필요합니다.",
			"É necessário parear o dispositivo antes de iniciar o Antigravity remotamente no computador.",
			"Перед удалённым запуском Antigravity на компьютере необходимо выполнить сопряжение устройства.",
			"Se requiere vincular el dispositivo antes de iniciar Antigravity de forma remota en tu computadora.",
			"Vor dem Fernstart von Antigravity auf deinem Computer ist eine Gerätekopplung erforderlich.",
			"L'appairage de l'appareil est requis avant de lancer Antigravity à distance sur votre ordinateur.",
			"Pairing perangkat diperlukan sebelum meluncurkan Antigravity dari jarak jauh di komputer Anda.",
			"ต้องจับคู่อุปกรณ์ก่อนจึงจะเปิด Antigravity จากระยะไกลบนคอมพิวเตอร์ของคุณได้",
			"È necessaria l'associazione del dispositivo prima di avviare Antigravity da remoto sul computer.",
			"Przed zdalnym uruchomieniem Antigravity na komputerze wymagane jest sparowanie urządzenia.",
			"يلزم إقران الجهاز قبل تشغيل Antigravity عن بُعد على حاسوبك.",
			"Перед віддаленим запуском Antigravity на комп'ютері потрібно виконати сполучення пристрою.",
			"נדרש צימוד מכשיר לפני הפעלת Antigravity מרחוק במחשב שלך.",
			"Pemadanan peranti diperlukan sebelum melancarkan Antigravity dari jauh pada komputer anda.",
		)
	case "remote_launch_disabled":
		return i18n.T20For(
			uiLang,
			"电脑端网关已禁用远程启动 Antigravity（MGY_ALLOW_REMOTE_LAUNCH=0）",
			"電腦端閘道已停用遠端啟動 Antigravity（MGY_ALLOW_REMOTE_LAUNCH=0）",
			"Remote launching of Antigravity is disabled on this gateway (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"このゲートウェイでは Antigravity のリモート起動が無効化されています（MGY_ALLOW_REMOTE_LAUNCH=0）。",
			"Bu ağ geçidinde Antigravity'yi uzaktan başlatma devre dışı (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"Cổng máy tính đã tắt khởi chạy Antigravity từ xa (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"이 게이트웨이에서는 Antigravity 원격 실행이 비활성화되어 있습니다(MGY_ALLOW_REMOTE_LAUNCH=0).",
			"A inicialização remota do Antigravity está desativada neste gateway (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"Удалённый запуск Antigravity отключён на этом шлюзе (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"El inicio remoto de Antigravity está desactivado en este gateway (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"Der Fernstart von Antigravity ist auf diesem Gateway deaktiviert (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"Le lancement à distance d'Antigravity est désactivé sur cette passerelle (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"Peluncuran jarak jauh Antigravity dinonaktifkan pada gateway ini (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"ปิดใช้งานการเปิด Antigravity จากระยะไกลบน Gateway นี้แล้ว (MGY_ALLOW_REMOTE_LAUNCH=0)",
			"L'avvio remoto di Antigravity è disattivato su questo gateway (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"Zdalne uruchamianie Antigravity jest wyłączone w tym Gateway (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"تم تعطيل التشغيل عن بُعد لـ Antigravity على هذه البوابة (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"Віддалений запуск Antigravity вимкнено на цьому шлюзі (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"הפעלת Antigravity מרחוק מושבתת בשער זה (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"Pelancaran jauh Antigravity dinyahdayakan pada get laluan ini (MGY_ALLOW_REMOTE_LAUNCH=0).",
		)
	case "profile_remote_launch_disabled":
		return i18n.T20For(
			uiLang,
			"当前网关处于 --profile / 严格目录隔离模式，只能拉起该分身自己的启动器，不会打开主应用（com.google.antigravity）；请为该 profile 保留唯一一个在 Info.plist 中声明 MGYProfile 的启动器，或在 profile 的 .env 中用 MGY_DESKTOP_APP_PATH 指定启动器",
			"目前閘道處於 --profile / 嚴格目錄隔離模式，只能啟動該分身自己的啟動器，不會開啟主應用程式（com.google.antigravity）；請為該 profile 保留唯一一個在 Info.plist 中宣告 MGYProfile 的啟動器，或在 profile 的 .env 中用 MGY_DESKTOP_APP_PATH 指定啟動器",
			"In isolated --profile / strict data-dir mode the gateway only opens this profile's own launcher, never the primary Antigravity app (com.google.antigravity). Keep exactly one launcher whose Info.plist declares MGYProfile for this profile, or set MGY_DESKTOP_APP_PATH to the launcher in the profile's .env.",
			"分離 --profile / 厳格データディレクトリモードでは、このプロファイル専用のランチャーだけを起動し、メインの Antigravity（com.google.antigravity）は開きません。Info.plist で MGYProfile を宣言したランチャーをこのプロファイルに 1 つだけ置くか、プロファイルの .env で MGY_DESKTOP_APP_PATH にランチャーを指定してください。",
			"Yalıtılmış --profile / katı veri dizini modunda ağ geçidi yalnızca bu profilin kendi başlatıcısını açar, ana Antigravity uygulamasını (com.google.antigravity) asla açmaz. Bu profil için Info.plist dosyasında MGYProfile bildiren tek bir başlatıcı bırakın veya profilin .env dosyasında MGY_DESKTOP_APP_PATH ile başlatıcıyı belirtin.",
			"Ở chế độ --profile / ghim thư mục nghiêm ngặt, gateway chỉ mở trình khởi chạy riêng của profile này, không bao giờ mở ứng dụng Antigravity chính (com.google.antigravity). Hãy giữ đúng một trình khởi chạy khai báo MGYProfile trong Info.plist cho profile này, hoặc đặt MGY_DESKTOP_APP_PATH trỏ tới trình khởi chạy trong .env của profile.",
			"격리된 --profile / 엄격한 데이터 디렉터리 모드에서는 이 프로필 전용 런처만 실행하며 기본 Antigravity 앱(com.google.antigravity)은 열지 않습니다. Info.plist에 MGYProfile을 선언한 런처를 이 프로필에 하나만 두거나, 프로필 .env에서 MGY_DESKTOP_APP_PATH로 런처를 지정하세요.",
			"No modo isolado --profile / diretório estrito, o gateway só abre o inicializador próprio deste perfil, nunca o app principal do Antigravity (com.google.antigravity). Mantenha exatamente um inicializador cujo Info.plist declare MGYProfile para este perfil, ou defina MGY_DESKTOP_APP_PATH com o inicializador no .env do perfil.",
			"В изолированном режиме --profile / строгой привязки каталога шлюз открывает только собственный лаунчер этого профиля и никогда не открывает основное приложение Antigravity (com.google.antigravity). Оставьте ровно один лаунчер, в Info.plist которого указан MGYProfile для этого профиля, или задайте путь к лаунчеру в MGY_DESKTOP_APP_PATH в .env профиля.",
			"En modo aislado --profile / directorio estricto, el gateway solo abre el lanzador propio de este perfil, nunca la app principal de Antigravity (com.google.antigravity). Deja exactamente un lanzador cuyo Info.plist declare MGYProfile para este perfil, o define MGY_DESKTOP_APP_PATH con el lanzador en el .env del perfil.",
			"Im isolierten --profile- / Strict-Data-Dir-Modus öffnet das Gateway nur den eigenen Launcher dieses Profils, niemals die Haupt-App von Antigravity (com.google.antigravity). Behalte genau einen Launcher, dessen Info.plist MGYProfile für dieses Profil angibt, oder setze MGY_DESKTOP_APP_PATH in der Profil-.env auf den Launcher.",
			"En mode isolé --profile / répertoire strict, la passerelle n'ouvre que le lanceur propre à ce profil, jamais l'application principale Antigravity (com.google.antigravity). Gardez un seul lanceur dont l'Info.plist déclare MGYProfile pour ce profil, ou définissez MGY_DESKTOP_APP_PATH sur le lanceur dans le .env du profil.",
			"Dalam mode terisolasi --profile / direktori ketat, gateway hanya membuka peluncur milik profil ini, tidak pernah aplikasi utama Antigravity (com.google.antigravity). Sisakan tepat satu peluncur yang Info.plist-nya mendeklarasikan MGYProfile untuk profil ini, atau atur MGY_DESKTOP_APP_PATH ke peluncur tersebut di .env profil.",
			"ในโหมดแยก --profile / โฟลเดอร์เข้มงวด เกตเวย์จะเปิดเฉพาะตัวเปิดแอปของโปรไฟล์นี้เท่านั้น และจะไม่เปิดแอป Antigravity หลัก (com.google.antigravity) กรุณาเก็บตัวเปิดแอปที่ประกาศ MGYProfile ใน Info.plist ไว้สำหรับโปรไฟล์นี้เพียงตัวเดียว หรือกำหนด MGY_DESKTOP_APP_PATH ให้ชี้ไปที่ตัวเปิดแอปในไฟล์ .env ของโปรไฟล์",
			"In modalità isolata --profile / directory dati rigorosa il gateway apre solo il launcher proprio di questo profilo, mai l'app Antigravity principale (com.google.antigravity). Mantieni esattamente un launcher il cui Info.plist dichiari MGYProfile per questo profilo, oppure imposta MGY_DESKTOP_APP_PATH sul launcher nel file .env del profilo.",
			"W izolowanym trybie --profile / ścisłego katalogu danych brama Gateway uruchamia wyłącznie własny launcher tego profilu, nigdy główną aplikację Antigravity (com.google.antigravity). Pozostaw dokładnie jeden launcher z wpisanym MGYProfile w Info.plist dla tego profilu albo ustaw MGY_DESKTOP_APP_PATH w pliku .env profilu.",
			"في وضع --profile المعزول / data-dir الصارم تفتح البوابة مشغّل هذا الملف الشخصي فقط، ولا تفتح تطبيق Antigravity الرئيسي (com.google.antigravity) أبداً. احتفظ بمشغّل واحد فقط يصرّح فيه Info.plist بـ MGYProfile لهذا الملف الشخصي، أو اضبط MGY_DESKTOP_APP_PATH على المشغّل في ملف .env للملف الشخصي.",
			"В ізольованому режимі --profile / суворого каталогу даних шлюз відкриває лише власний запускач цього профілю та ніколи не відкриває основний застосунок Antigravity (com.google.antigravity). Залиште рівно один запускач, у Info.plist якого зазначено MGYProfile для цього профілю, або вкажіть MGY_DESKTOP_APP_PATH у файлі .env профілю.",
			"במצב --profile מבודד / data-dir קפדני השער פותח רק את המפעיל של פרופיל זה, ולעולם לא את האפליקציה הראשית של Antigravity (com.google.antigravity). השאר בדיוק מפעיל אחד שבקובץ Info.plist שלו מוגדר MGYProfile עבור פרופיל זה, או הגדר MGY_DESKTOP_APP_PATH בקובץ .env של הפרופיל.",
			"Dalam mod --profile terasing / direktori data ketat, get laluan hanya membuka pelancar milik profil ini, bukan apl utama Antigravity (com.google.antigravity). Kekalkan tepat satu pelancar yang mengisytiharkan MGYProfile dalam Info.plist untuk profil ini, atau tetapkan MGY_DESKTOP_APP_PATH dalam fail .env profil.",
		)
	case "headless_hub":
		return i18n.T20For(
			uiLang,
			"当前连接的是无头 Hub 节点，本机不包含可启动的桌面端 Antigravity",
			"目前連線的是無頭 Hub 節點，本機不包含可啟動的桌面端 Antigravity",
			"This gateway is running in headless Hub mode with no local Antigravity instance to launch.",
			"現在接続中のゲートウェイはヘッドレス Hub モードのため、ローカルに起動可能な Antigravity がありません。",
			"Bu ağ geçidi başsız Hub modunda çalışıyor; yerel olarak başlatılacak bir Antigravity örneği yok.",
			"Gateway này đang chạy ở chế độ Hub không giao diện, không có ứng dụng Antigravity cục bộ để khởi chạy.",
			"이 게이트웨이는 헤드리스 Hub 모드로 실행 중이어서 실행할 로컬 Antigravity가 없습니다.",
			"Este gateway está em modo Hub headless, sem instância local do Antigravity para iniciar.",
			"Этот шлюз работает в автономном режиме Hub без локального экземпляра Antigravity для запуска.",
			"Este gateway se ejecuta en modo Hub sin interfaz y no tiene una instancia local de Antigravity para iniciar.",
			"Dieses Gateway läuft im Headless-Hub-Modus ohne lokale Antigravity-Instanz zum Starten.",
			"Cette passerelle fonctionne en mode Hub sans interface graphique ; aucune instance locale d'Antigravity à lancer.",
			"Gateway ini berjalan dalam mode Hub tanpa antarmuka dan tidak memiliki instans Antigravity lokal untuk diluncurkan.",
			"Gateway นี้ทำงานในโหมด Hub แบบไม่มีหน้าจอ ไม่มีแอป Antigravity ในเครื่องให้เปิดใช้งาน",
			"Questo gateway è in esecuzione in modalità Hub headless senza alcuna istanza locale di Antigravity da avviare.",
			"Ten Gateway działa w trybie headless Hub i nie ma lokalnej instancji Antigravity do uruchomienia.",
			"تعمل هذه البوابة في وضع Hub بدون واجهة ولا توجد نسخة Antigravity محلية لتشغيلها.",
			"Цей шлюз працює в автономному режимі Hub без локального екземпляра Antigravity для запуску.",
			"שער זה פועל במצב Hub ללא ממשק גרפי ואין מופע מקומי של Antigravity להפעלה.",
			"Get laluan ini berjalan dalam mod Hub tanpa antara muka dan tiada contoh Antigravity setempat untuk dilancarkan.",
		)
	case inspector.LaunchReasonNonInteractiveSession:
		return i18n.T20For(
			uiLang,
			"Windows 后台服务当前处于非交互会话（Session 0），无法拉起桌面窗口；请改用 `mgy service install -logon-only` 或启用 `mgy -cli`",
			"Windows 背景服務目前處於非互動工作階段（Session 0），無法啟動桌面視窗；請改用 `mgy service install -logon-only` 或啟用 `mgy -cli`",
			"The Windows background service is running in a non-interactive session (Session 0) and cannot launch desktop windows. Reinstall with `mgy service install -logon-only` or use `mgy -cli`.",
			"Windows バックグラウンドサービスが非対話セッション（Session 0）で動作しているためデスクトップを起動できません。`mgy service install -logon-only` または `mgy -cli` をご利用ください。",
			"Windows arka plan hizmeti etkileşimsiz oturumda (Session 0) çalıştığından masaüstü penceresi başlatılamıyor. `mgy service install -logon-only` ile yeniden kurun veya `mgy -cli` kullanın.",
			"Dịch vụ nền Windows đang chạy ở phiên không tương tác (Session 0) nên không thể mở cửa sổ desktop. Hãy cài lại bằng `mgy service install -logon-only` hoặc dùng `mgy -cli`.",
			"Windows 백그라운드 서비스가 비대화형 세션(Session 0)에서 실행 중이어서 데스크톱 창을 열 수 없습니다. `mgy service install -logon-only`로 재설치하거나 `mgy -cli`를 사용하세요.",
			"O serviço em segundo plano do Windows está em uma sessão não interativa (Session 0) e não pode abrir janelas. Reinstale com `mgy service install -logon-only` ou use `mgy -cli`.",
			"Фоновая служба Windows работает в неинтерактивной сессии (Session 0) и не может открывать окна рабочего стола. Переустановите её с помощью `mgy service install -logon-only` или используйте `mgy -cli`.",
			"El servicio en segundo plano de Windows se ejecuta en una sesión no interactiva (Session 0) y no puede abrir ventanas de escritorio. Reinstálalo con `mgy service install -logon-only` o usa `mgy -cli`.",
			"Der Windows-Hintergrunddienst läuft in einer nicht interaktiven Sitzung (Session 0) und kann keine Desktop-Fenster öffnen. Installiere ihn mit `mgy service install -logon-only` neu oder verwende `mgy -cli`.",
			"Le service d'arrière-plan Windows s'exécute dans une session non interactive (Session 0) et ne peut pas ouvrir de fenêtre. Réinstallez avec `mgy service install -logon-only` ou utilisez `mgy -cli`.",
			"Layanan latar belakang Windows berjalan di sesi non-interaktif (Session 0) sehingga tidak dapat membuka jendela desktop. Pasang ulang dengan `mgy service install -logon-only` atau gunakan `mgy -cli`.",
			"บริการเบื้องหลังของ Windows กำลังทำงานในเซสชันแบบไม่โต้ตอบ (Session 0) จึงไม่สามารถเปิดหน้าต่างเดสก์ท็อปได้ กรุณาติดตั้งใหม่ด้วย `mgy service install -logon-only` หรือใช้ `mgy -cli`",
			"Il servizio in background di Windows è in esecuzione in una sessione non interattiva (Session 0) e non può aprire finestre desktop. Reinstalla con `mgy service install -logon-only` oppure usa `mgy -cli`.",
			"Usługa w tle systemu Windows działa w sesji nieinteraktywnej (Session 0) i nie może otwierać okien pulpitu. Zainstaluj ją ponownie za pomocą `mgy service install -logon-only` lub użyj `mgy -cli`.",
			"تعمل خدمة Windows الخلفية ضمن جلسة غير تفاعلية (Session 0) ولا يمكنها تشغيل نوافذ سطح المكتب. أعد التثبيت باستخدام `mgy service install -logon-only` أو استخدم `mgy -cli`.",
			"Фонова служба Windows працює в неінтерактивній сесії (Session 0) і не може відкривати вікна робочого столу. Перевстановіть її за допомогою `mgy service install -logon-only` або скористайтеся `mgy -cli`.",
			"שירות הרקע של Windows פועל בהפעלה לא אינטראקטיבית (Session 0) ואינו יכול לפתוח חלונות שולחן עבודה. יש להתקין מחדש עם `mgy service install -logon-only` או להשתמש ב-`mgy -cli`.",
			"Perkhidmatan latar belakang Windows sedang berjalan dalam sesi bukan interaktif (Session 0) dan tidak boleh membuka tetingkap desktop. Pasang semula dengan `mgy service install -logon-only` atau gunakan `mgy -cli`.",
		)
	case inspector.LaunchReasonGUISessionUnavailable:
		return i18n.T20For(
			uiLang,
			"电脑当前缺少可用的图形桌面会话，无法拉起 Antigravity 窗口；请先登录电脑桌面或改用 `mgy -cli` 无头模式",
			"電腦目前缺少可用的圖形桌面工作階段，無法啟動 Antigravity 視窗；請先登入電腦桌面或改用 `mgy -cli` 無頭模式",
			"No active graphical desktop session is available on the computer to open Antigravity. Sign in on the desktop or use headless `mgy -cli`.",
			"PC 側で利用可能なグラフィカルデスクトップセッションが見つからないため起動できません。デスクトップにログインするか、ヘッドレスの `mgy -cli` をご利用ください。",
			"Bilgisayarda Antigravity'yi açmak için etkin bir grafik masaüstü oturumu yok. Masaüstüne giriş yapın veya başsız `mgy -cli` kullanın.",
			"Máy tính hiện không có phiên đồ họa hoạt động để mở cửa sổ Antigravity. Hãy đăng nhập màn hình desktop hoặc dùng chế độ không giao diện `mgy -cli`.",
			"컴퓨터에 활성 그래픽 데스크톱 세션이 없어 Antigravity 창을 열 수 없습니다. 데스크톱에 로그인하거나 헤드리스 `mgy -cli`를 사용하세요.",
			"Não há sessão gráfica ativa no computador para abrir o Antigravity. Faça login na área de trabalho ou use o modo headless `mgy -cli`.",
			"На компьютере нет активной графической сессии рабочего стола для запуска Antigravity. Войдите в систему на рабочем столе или используйте режим без GUI `mgy -cli`.",
			"No hay ninguna sesión gráfica de escritorio activa en la computadora para abrir Antigravity. Inicia sesión en el escritorio o usa el modo sin interfaz `mgy -cli`.",
			"Auf dem Computer ist keine aktive grafische Desktop-Sitzung verfügbar, um Antigravity zu öffnen. Melde dich am Desktop an oder verwende `mgy -cli` im Headless-Modus.",
			"Aucune session graphique active n'est disponible sur l'ordinateur pour ouvrir Antigravity. Connectez-vous au bureau ou utilisez `mgy -cli` sans interface.",
			"Tidak ada sesi desktop grafis yang aktif di komputer untuk membuka Antigravity. Masuk ke desktop atau gunakan mode tanpa antarmuka `mgy -cli`.",
			"ไม่มีเซสชันเดสก์ท็อปแบบกราฟิกที่ใช้งานอยู่บนคอมพิวเตอร์สำหรับเปิด Antigravity กรุณาลงชื่อเข้าใช้เดสก์ท็อปหรือใช้โหมดไร้หน้าจอ `mgy -cli`",
			"Nessuna sessione desktop grafica attiva disponibile sul computer per aprire Antigravity. Accedi al desktop oppure usa la modalità headless `mgy -cli`.",
			"Brak aktywnej graficznej sesji pulpitu na komputerze, aby otworzyć Antigravity. Zaloguj się do pulpitu lub użyj trybu headless `mgy -cli`.",
			"لا توجد جلسة سطح مكتب رسومية نشطة على الحاسوب لفتح Antigravity. سجّل الدخول إلى سطح المكتب أو استخدم `mgy -cli` بدون واجهة.",
			"На комп'ютері немає активної графічної сесії робочого столу для відкриття Antigravity. Увійдіть на робочий стіл або скористайтеся режимом без інтерфейсу `mgy -cli`.",
			"אין הפעלת שולחן עבודה גרפית פעילה במחשב כדי לפתוח את Antigravity. התחבר לשולחן העבודה או השתמש במצב ללא ממשק `mgy -cli`.",
			"Tiada sesi desktop grafik yang aktif pada komputer untuk membuka Antigravity. Log masuk ke desktop atau gunakan mod tanpa antara muka `mgy -cli`.",
		)
	case inspector.LaunchReasonAppNotFound:
		return i18n.T20For(
			uiLang,
			"未在电脑标准安装目录找到 Antigravity 桌面客户端（可在 .env 中配置 MGY_DESKTOP_APP_PATH 指定路径）",
			"未在電腦標準安裝目錄找到 Antigravity 桌面用戶端（可在 .env 中設定 MGY_DESKTOP_APP_PATH 指定路徑）",
			"Antigravity desktop app was not found in standard install paths (you can set MGY_DESKTOP_APP_PATH in .env).",
			"標準のインストール先で Antigravity デスクトップアプリが見つかりませんでした（.env の MGY_DESKTOP_APP_PATH でパス指定できます）。",
			"Antigravity masaüstü uygulaması standart kurulum yollarında bulunamadı (.env içinde MGY_DESKTOP_APP_PATH ayarlayabilirsiniz).",
			"Không tìm thấy ứng dụng Antigravity desktop ở thư mục chuẩn (có thể đặt MGY_DESKTOP_APP_PATH trong .env).",
			"표준 설치 경로에서 Antigravity 데스크톱 앱을 찾지 못했습니다(.env에서 MGY_DESKTOP_APP_PATH 설정 가능).",
			"Aplicativo desktop Antigravity não encontrado nos caminhos padrão (você pode definir MGY_DESKTOP_APP_PATH no .env).",
			"Настольное приложение Antigravity не найдено в стандартных каталогах установки (путь можно задать через MGY_DESKTOP_APP_PATH в .env).",
			"No se encontró la aplicación de escritorio de Antigravity en las rutas de instalación estándar (puedes configurar MGY_DESKTOP_APP_PATH en .env).",
			"Die Antigravity-Desktop-App wurde in den Standard-Installationspfaden nicht gefunden (du kannst MGY_DESKTOP_APP_PATH in .env festlegen).",
			"L'application Antigravity Desktop est introuvable dans les chemins standard (vous pouvez définir MGY_DESKTOP_APP_PATH dans .env).",
			"Aplikasi desktop Antigravity tidak ditemukan di lokasi instalasi standar (Anda dapat mengatur MGY_DESKTOP_APP_PATH di .env).",
			"ไม่พบแอปเดสก์ท็อป Antigravity ในเส้นทางติดตั้งมาตรฐาน (สามารถกำหนด MGY_DESKTOP_APP_PATH ใน .env ได้)",
			"App desktop Antigravity non trovata nei percorsi di installazione standard (puoi impostare MGY_DESKTOP_APP_PATH in .env).",
			"Nie znaleziono aplikacji desktopowej Antigravity w standardowych ścieżkach instalacji (możesz ustawić MGY_DESKTOP_APP_PATH w .env).",
			"لم يتم العثور على تطبيق سطح المكتب Antigravity في مسارات التثبيت القياسية (يمكنك ضبط MGY_DESKTOP_APP_PATH في .env).",
			"Настільний застосунок Antigravity не знайдено у стандартних шляхах встановлення (можна задати MGY_DESKTOP_APP_PATH у .env).",
			"אפליקציית שולחן העבודה של Antigravity לא נמצאה בנתיבי ההתקנה הסטנדרטיים (ניתן להגדיר MGY_DESKTOP_APP_PATH בקובץ .env).",
			"Apl desktop Antigravity tidak ditemui di laluan pemasangan standard (anda boleh menetapkan MGY_DESKTOP_APP_PATH dalam .env).",
		)
	case "cli_binary_missing":
		return i18n.T20For(
			uiLang,
			"未找到 Antigravity CLI（agy），请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY",
			"未找到 Antigravity CLI（agy），請先安裝 agy 或在 .env 中設定 MGY_CLI_BINARY",
			"Antigravity CLI (agy) binary was not found. Install agy or configure MGY_CLI_BINARY in .env.",
			"Antigravity CLI（agy）が見つかりません。agy をインストールするか .env で MGY_CLI_BINARY を設定してください。",
			"Antigravity CLI (agy) ikili dosyası bulunamadı. agy'yi kurun veya .env içinde MGY_CLI_BINARY değerini yapılandırın.",
			"Không tìm thấy Antigravity CLI (agy). Hãy cài agy hoặc cấu hình MGY_CLI_BINARY trong .env.",
			"Antigravity CLI(agy)를 찾지 못했습니다. agy를 설치하거나 .env에 MGY_CLI_BINARY를 설정하세요.",
			"Binário do Antigravity CLI (agy) não encontrado. Instale o agy ou configure MGY_CLI_BINARY no .env.",
			"Исполняемый файл Antigravity CLI (agy) не найден. Установите agy или задайте MGY_CLI_BINARY в .env.",
			"No se encontró el binario de Antigravity CLI (agy). Instala agy o configura MGY_CLI_BINARY en .env.",
			"Die Antigravity-CLI-Binärdatei (agy) wurde nicht gefunden. Installiere agy oder konfiguriere MGY_CLI_BINARY in .env.",
			"Le binaire Antigravity CLI (agy) est introuvable. Installez agy ou configurez MGY_CLI_BINARY dans .env.",
			"Biner Antigravity CLI (agy) tidak ditemukan. Pasang agy atau atur MGY_CLI_BINARY di .env.",
			"ไม่พบไฟล์ไบนารี Antigravity CLI (agy) กรุณาติดตั้ง agy หรือกำหนดค่า MGY_CLI_BINARY ใน .env",
			"File binario Antigravity CLI (agy) non trovato. Installa agy o configura MGY_CLI_BINARY in .env.",
			"Nie znaleziono pliku binarnego Antigravity CLI (agy). Zainstaluj agy lub ustaw MGY_CLI_BINARY w .env.",
			"لم يتم العثور على ملف Antigravity CLI (agy) التنفيذي. ثبّت agy أو اضبط MGY_CLI_BINARY في .env.",
			"Виконуваний файл Antigravity CLI (agy) не знайдено. Встановіть agy або налаштуйте MGY_CLI_BINARY у .env.",
			"קובץ ההפעלה של Antigravity CLI (agy) לא נמצא. התקן את agy או הגדר MGY_CLI_BINARY בקובץ .env.",
			"Fail binari Antigravity CLI (agy) tidak ditemui. Pasang agy atau konfigurasikan MGY_CLI_BINARY dalam .env.",
		)
	case inspector.ReasonLSAccessDenied:
		return i18n.T20For(
			uiLang,
			"检测到 Antigravity 与 mgy 运行权限不一致（如管理员权限隔离），无法通过远程拉起恢复，请统一使用普通权限重启",
			"偵測到 Antigravity 與 mgy 執行權限不一致（如管理員權限隔離），無法透過遠端啟動恢復，請統一使用一般權限重新啟動",
			"Antigravity and mgy are running at different elevation levels (UAC isolation). Restart both with standard user privileges.",
			"Antigravity と mgy の実行権限が一致していません（管理者権限の分離）。両方とも通常権限で再起動してください。",
			"Antigravity ve mgy farklı yetki düzeylerinde çalışıyor (UAC yalıtımı). İkisini de standart kullanıcı ayrıcalıklarıyla yeniden başlatın.",
			"Antigravity và mgy đang chạy ở mức quyền khác nhau (cách ly UAC). Hãy khởi động lại cả hai bằng quyền người dùng thường.",
			"Antigravity와 mgy가 서로 다른 권한 수준(UAC 격리)으로 실행 중입니다. 둘 다 일반 사용자 권한으로 다시 시작하세요.",
			"Antigravity e mgy estão rodando em níveis de privilégio diferentes (isolamento UAC). Reinicie ambos com privilégios normais.",
			"Antigravity и mgy запущены с разными уровнями прав (изоляция UAC). Перезапустите оба процесса с обычными правами пользователя.",
			"Antigravity y mgy se ejecutan con distintos niveles de privilegios (aislamiento UAC). Reinicia ambos con permisos de usuario estándar.",
			"Antigravity und mgy laufen mit unterschiedlichen Berechtigungsstufen (UAC-Isolation). Starte beide mit normalen Benutzerrechten neu.",
			"Antigravity et mgy s'exécutent avec des niveaux d'élévation différents (isolation UAC). Redémarrez les deux avec des droits utilisateur standard.",
			"Antigravity dan mgy berjalan dengan tingkat hak akses berbeda (isolasi UAC). Mulai ulang keduanya dengan hak pengguna standar.",
			"Antigravity และ mgy ทำงานด้วยระดับสิทธิ์ไม่ตรงกัน (การแยกสิทธิ์ UAC) กรุณารีสตาร์ททั้งคู่ด้วยสิทธิ์ผู้ใช้ทั่วไป",
			"Antigravity e mgy sono in esecuzione con livelli di privilegi diversi (isolamento UAC). Riavvia entrambi con privilegi utente standard.",
			"Antigravity i mgy działają z różnymi poziomami uprawnień (izolacja UAC). Uruchom oba ponownie ze standardowymi uprawnieniami użytkownika.",
			"يعمل Antigravity وmgy بمستويي صلاحيات مختلفين (عزل UAC). أعد تشغيل كليهما بصلاحيات المستخدم القياسية.",
			"Antigravity та mgy працюють із різними рівнями прав (ізоляція UAC). Перезапустіть обидва зі стандартними правами користувача.",
			"Antigravity ו-mgy פועלים ברמות הרשאה שונות (בידוד UAC). הפעל מחדש את שניהם בהרשאות משתמש רגילות.",
			"Antigravity dan mgy berjalan pada tahap keistimewaan yang berbeza (pengasingan UAC). Mulakan semula kedua-duanya dengan keistimewaan pengguna standard.",
		)
	case inspector.ReasonCLIMissingCSRF:
		return i18n.T20For(
			uiLang,
			"检测到外部 agy 缺少 --csrf_token：请二选一避免双进程分脑——先停掉旧 agy 再改用 `mgy -cli` / MGY_AUTO_START_CLI=1，或由外部带随机 --csrf_token 启动 agy 并配置 MGY_AUTO_START_CLI=0",
			"偵測到外部 agy 缺少 --csrf_token：請二選一避免雙行程分腦——先停掉舊 agy 再改用 `mgy -cli` / MGY_AUTO_START_CLI=1，或由外部帶隨機 --csrf_token 啟動 agy 並設定 MGY_AUTO_START_CLI=0",
			"An external agy process is missing --csrf_token. To avoid split-brain dual processes, either stop the old agy before using `mgy -cli` / MGY_AUTO_START_CLI=1, or start external agy with a random --csrf_token and set MGY_AUTO_START_CLI=0.",
			"外部の agy プロセスに --csrf_token がありません。二重起動の競合を防ぐため、旧 agy を停止してから `mgy -cli` / MGY_AUTO_START_CLI=1 を使うか、外部 agy をランダムな --csrf_token 付きで起動し MGY_AUTO_START_CLI=0 に設定してください。",
			"Harici bir agy işleminde --csrf_token eksik. Çift süreç ayrışmasını önlemek için eski agy'yi durdurup `mgy -cli` / MGY_AUTO_START_CLI=1 kullanın veya harici agy'yi rastgele --csrf_token ile başlatıp MGY_AUTO_START_CLI=0 ayarlayın.",
			"Phát hiện tiến trình agy bên ngoài thiếu --csrf_token. Để tránh xung đột 2 tiến trình, hãy dừng agy cũ trước khi dùng `mgy -cli` / MGY_AUTO_START_CLI=1, hoặc chạy agy ngoài kèm --csrf_token ngẫu nhiên và đặt MGY_AUTO_START_CLI=0.",
			"외부 agy 프로세스에 --csrf_token이 없습니다. 이중 프로세스 충돌을 피하려면 기존 agy를 중지한 뒤 `mgy -cli` / MGY_AUTO_START_CLI=1을 사용하거나, 외부 agy를 무작위 --csrf_token과 함께 실행하고 MGY_AUTO_START_CLI=0으로 설정하세요.",
			"Foi detectado um processo agy externo sem --csrf_token. Para evitar conflito de processos, encerre o agy antigo antes de usar `mgy -cli` / MGY_AUTO_START_CLI=1, ou inicie o agy externo com um --csrf_token aleatório e defina MGY_AUTO_START_CLI=0.",
			"У внешнего процесса agy отсутствует --csrf_token. Чтобы избежать конфликта двух процессов, остановите старый agy перед использованием `mgy -cli` / MGY_AUTO_START_CLI=1, либо запустите внешний agy со случайным --csrf_token и задайте MGY_AUTO_START_CLI=0.",
			"A un proceso externo de agy le falta --csrf_token. Para evitar conflictos entre dos procesos, detén el agy anterior antes de usar `mgy -cli` / MGY_AUTO_START_CLI=1, o inicia agy externamente con un --csrf_token aleatorio y configura MGY_AUTO_START_CLI=0.",
			"Bei einem externen agy-Prozess fehlt --csrf_token. Um Konflikte durch parallele Prozesse zu vermeiden, beende entweder den alten agy-Prozess vor der Nutzung von `mgy -cli` / MGY_AUTO_START_CLI=1 oder starte den externen agy mit einem zufälligen --csrf_token und setze MGY_AUTO_START_CLI=0.",
			"Un processus agy externe n'a pas de --csrf_token. Pour éviter un conflit entre deux processus, arrêtez l'ancien agy avant d'utiliser `mgy -cli` / MGY_AUTO_START_CLI=1, ou lancez agy avec un --csrf_token aléatoire et définissez MGY_AUTO_START_CLI=0.",
			"Proses agy eksternal tidak memiliki --csrf_token. Untuk menghindari konflik dua proses, hentikan agy lama sebelum memakai `mgy -cli` / MGY_AUTO_START_CLI=1, atau jalankan agy eksternal dengan --csrf_token acak dan atur MGY_AUTO_START_CLI=0.",
			"พบโปรเซส agy ภายนอกที่ไม่มี --csrf_token เพื่อป้องกันความขัดแย้งของสองโปรเซส ให้หยุด agy เดิมก่อนใช้ `mgy -cli` / MGY_AUTO_START_CLI=1 หรือเปิด agy ภายนอกพร้อม --csrf_token แบบสุ่มและตั้งค่า MGY_AUTO_START_CLI=0",
			"Un processo agy esterno è privo di --csrf_token. Per evitare conflitti tra due processi, arresta il vecchio agy prima di usare `mgy -cli` / MGY_AUTO_START_CLI=1, oppure avvia agy esterno con un --csrf_token casuale e imposta MGY_AUTO_START_CLI=0.",
			"Zewnętrzny proces agy nie ma flagi --csrf_token. Aby uniknąć konfliktu dwóch procesów, zatrzymaj stary proces agy przed użyciem `mgy -cli` / MGY_AUTO_START_CLI=1 albo uruchom zewnętrzny agy z losowym --csrf_token i ustaw MGY_AUTO_START_CLI=0.",
			"تفتقر عملية agy خارجية إلى --csrf_token. لتجنب تضارب العمليتين، أوقف agy القديمة قبل استخدام `mgy -cli` / MGY_AUTO_START_CLI=1، أو شغّل agy الخارجية بـ --csrf_token عشوائي واضبط MGY_AUTO_START_CLI=0.",
			"У зовнішнього процесу agy відсутній --csrf_token. Щоб уникнути конфлікту двох процесів, зупиніть старий agy перед використанням `mgy -cli` / MGY_AUTO_START_CLI=1 або запустіть зовнішній agy з випадковим --csrf_token і встановіть MGY_AUTO_START_CLI=0.",
			"לתהליך agy חיצוני חסר --csrf_token. כדי למנוע התנגשות בין שני תהליכים, עצור את agy הישן לפני שימוש ב-`mgy -cli` / MGY_AUTO_START_CLI=1, או הפעל את agy החיצוני עם --csrf_token אקראי והגדר MGY_AUTO_START_CLI=0.",
			"Proses agy luaran tiada --csrf_token. Untuk mengelakkan konflik dua proses, hentikan agy lama sebelum menggunakan `mgy -cli` / MGY_AUTO_START_CLI=1, atau mulakan agy luaran dengan --csrf_token rawak dan tetapkan MGY_AUTO_START_CLI=0.",
		)
	case inspector.LaunchReasonUnsupportedOS:
		return i18n.T20For(
			uiLang,
			"当前宿主机操作系统暂不支持远程启动桌面端 Antigravity",
			"目前主機作業系統暫不支援遠端啟動桌面端 Antigravity",
			"Remote desktop launching is not supported on this host operating system.",
			"このホスト OS ではデスクトップ版 Antigravity のリモート起動に対応していません。",
			"Bu ana bilgisayar işletim sisteminde uzaktan masaüstü başlatma desteklenmiyor.",
			"Hệ điều hành máy chủ hiện tại chưa hỗ trợ khởi chạy Antigravity từ xa.",
			"현재 호스트 운영 체제에서는 데스크톱 Antigravity 원격 실행을 지원하지 않습니다.",
			"A inicialização remota do desktop não é suportada neste sistema operacional.",
			"Удалённый запуск настольного приложения не поддерживается в этой операционной системе.",
			"El inicio remoto de la aplicación de escritorio no es compatible con este sistema operativo.",
			"Der Fernstart der Desktop-App wird auf diesem Host-Betriebssystem nicht unterstützt.",
			"Le lancement à distance de l'application Desktop n'est pas pris en charge sur ce système d'exploitation.",
			"Peluncuran desktop jarak jauh tidak didukung pada sistem operasi host ini.",
			"ระบบปฏิบัติการของเครื่องโฮสต์นี้ไม่รองรับการเปิดแอปเดสก์ท็อปจากระยะไกล",
			"L'avvio remoto dell'app desktop non è supportato su questo sistema operativo host.",
			"Zdalne uruchamianie aplikacji desktopowej nie jest obsługiwane w tym systemie operacyjnym hosta.",
			"التشغيل عن بُعد لسطح المكتب غير مدعوم على نظام التشغيل المضيف هذا.",
			"Віддалений запуск настільного застосунку не підтримується в цій операційній системі хоста.",
			"הפעלת אפליקציית שולחן העבודה מרחוק אינה נתמכת במערכת ההפעלה של המארח.",
			"Pelancaran desktop jauh tidak disokong pada sistem pengendalian hos ini.",
		)
	default:
		return i18n.T20For(
			uiLang,
			"尝试启动电脑端 Antigravity 失败，请确认电脑已解锁并在本地查看运行状态",
			"嘗試啟動電腦端 Antigravity 失敗，請確認電腦已解鎖並在本地檢視執行狀態",
			"Failed to launch Antigravity on your computer. Check that your computer is unlocked and inspect the gateway logs.",
			"PC 側の Antigravity 起動に失敗しました。PC のロック解除とゲートウェイログをご確認ください。",
			"Bilgisayarınızda Antigravity başlatılamadı. Bilgisayarın kilidinin açık olduğunu kontrol edin ve ağ geçidi günlüklerini inceleyin.",
			"Không thể khởi chạy Antigravity trên máy tính. Hãy kiểm tra máy đã mở khóa và xem nhật ký gateway.",
			"컴퓨터에서 Antigravity를 실행하지 못했습니다. 잠금이 해제되어 있는지 확인하고 게이트웨이 로그를 점검하세요.",
			"Falha ao iniciar o Antigravity no computador. Verifique se ele está desbloqueado e consulte os logs do gateway.",
			"Не удалось запустить Antigravity на компьютере. Убедитесь, что компьютер разблокирован, и проверьте журналы шлюза.",
			"No se pudo iniciar Antigravity en tu computadora. Comprueba que esté desbloqueada y revisa los registros del gateway.",
			"Antigravity konnte auf deinem Computer nicht gestartet werden. Prüfe, ob der Computer entsperrt ist, und schau in die Gateway-Logs.",
			"Impossible de lancer Antigravity sur votre ordinateur. Vérifiez qu'il est déverrouillé et consultez les journaux de la passerelle.",
			"Gagal meluncurkan Antigravity di komputer Anda. Pastikan komputer tidak terkunci dan periksa log gateway.",
			"ไม่สามารถเปิด Antigravity บนคอมพิวเตอร์ของคุณได้ กรุณาตรวจสอบว่าปลดล็อกคอมพิวเตอร์แล้วและดูบันทึกของ Gateway",
			"Impossibile avviare Antigravity sul computer. Verifica che il computer sia sbloccato e controlla i log del gateway.",
			"Nie udało się uruchomić Antigravity na komputerze. Sprawdź, czy komputer jest odblokowany, i przejrzyj logi Gateway.",
			"فشل تشغيل Antigravity على حاسوبك. تأكد من فتح قفل حاسوبك وافحص سجلات البوابة.",
			"Не вдалося запустити Antigravity на комп'ютері. Переконайтеся, що комп'ютер розблоковано, та перевірте журнали шлюзу.",
			"הפעלת Antigravity במחשב שלך נכשלה. ודא שהמחשב לא נעול ובדוק את יומני השער.",
			"Gagal melancarkan Antigravity pada komputer anda. Pastikan komputer anda dibuka kuncinya dan semak log get laluan.",
		)
	}
}

func formatUpstreamLaunchStatusMessage(uiLang, status, target string) string {
	isCLI := target == "cli"
	switch status {
	case "already_running":
		return i18n.T20For(
			uiLang,
			"电脑端 Antigravity 已运行并连接就绪",
			"電腦端 Antigravity 已執行並連線就緒",
			"Antigravity is already running and connected.",
			"PC 側の Antigravity はすでに起動して接続済みです。",
			"Antigravity zaten çalışıyor ve bağlı.",
			"Antigravity đã chạy và kết nối sẵn sàng.",
			"Antigravity가 이미 실행 중이며 연결되었습니다.",
			"O Antigravity já está em execução e conectado.",
			"Antigravity уже запущен и подключён.",
			"Antigravity ya está en ejecución y conectado.",
			"Antigravity läuft bereits und ist verbunden.",
			"Antigravity est déjà en cours d'exécution et connecté.",
			"Antigravity sudah berjalan dan terhubung.",
			"Antigravity กำลังทำงานและเชื่อมต่อพร้อมแล้ว",
			"Antigravity è già in esecuzione e connesso.",
			"Antigravity już działa i jest połączony.",
			"يعمل Antigravity وهو متصل بالفعل.",
			"Antigravity вже запущено та підключено.",
			"Antigravity כבר פועל ומחובר.",
			"Antigravity sudah berjalan dan disambungkan.",
		)
	case "already_starting":
		return i18n.T20For(
			uiLang,
			"电脑端 Antigravity 正在启动中，正在等待服务就绪...",
			"電腦端 Antigravity 正在啟動中，正在等待服務就緒...",
			"Antigravity is already starting; waiting for the local service to become ready...",
			"PC 側の Antigravity は起動中です。サービスの準備完了を待っています...",
			"Antigravity zaten başlatılıyor; yerel hizmetin hazır olması bekleniyor...",
			"Antigravity đang khởi động, chờ dịch vụ cục bộ sẵn sàng...",
			"Antigravity가 시작 중입니다. 로컬 서비스 준비를 기다리는 중...",
			"O Antigravity já está iniciando; aguardando o serviço local ficar pronto...",
			"Antigravity уже запускается; ожидание готовности локальной службы...",
			"Antigravity ya se está iniciando; esperando a que el servicio local esté listo...",
			"Antigravity wird bereits gestartet; warte auf die Bereitschaft des lokalen Dienstes...",
			"Antigravity est déjà en cours de démarrage ; en attente du service local...",
			"Antigravity sedang dimulai; menunggu layanan lokal siap...",
			"Antigravity กำลังเริ่มทำงาน รอบริการในเครื่องพร้อม...",
			"Antigravity è già in fase di avvio; in attesa che il servizio locale sia pronto...",
			"Antigravity już się uruchamia; oczekiwanie na gotowość usługi lokalnej...",
			"جارٍ تشغيل Antigravity بالفعل؛ بانتظار جاهزية الخدمة المحلية...",
			"Antigravity вже запускається; очікування готовності локальної служби...",
			"Antigravity כבר בתהליך הפעלה; ממתין שהשירות המקומי יהיה מוכן...",
			"Antigravity sedang dimulakan; menunggu perkhidmatan setempat bersedia...",
		)
	case "cooldown":
		return i18n.T20For(
			uiLang,
			"刚刚已触发过启动请求，请稍等片刻后重试连接",
			"剛剛已觸發過啟動請求，請稍等片刻後重試連線",
			"A launch was triggered moments ago; please wait briefly and retry.",
			"直前に起動リクエストを実行済みです。少し待ってから再試行してください。",
			"Az önce bir başlatma isteği tetiklendi; lütfen kısa süre bekleyip tekrar deneyin.",
			"Yêu cầu khởi động vừa được gửi, vui lòng đợi một lát rồi kết nối lại.",
			"방금 실행 요청을 보냈습니다. 잠시 후 다시 연결해 주세요.",
			"Uma inicialização acabou de ser solicitada; aguarde um momento e tente novamente.",
			"Запуск уже был запрошен мгновение назад; подождите немного и повторите попытку.",
			"Se solicitó un inicio hace unos momentos; espera brevemente y vuelve a intentarlo.",
			"Ein Start wurde gerade eben ausgelöst; bitte warte einen Moment und versuche es erneut.",
			"Un lancement vient d'être déclenché ; veuillez patienter un instant puis réessayer.",
			"Permintaan peluncuran baru saja dipicu; tunggu sebentar lalu coba lagi.",
			"เพิ่งส่งคำขอเปิดใช้งานไปเมื่อครู่ กรุณารอสักครู่แล้วลองใหม่",
			"Un avvio è stato avviato pochi istanti fa; attendi un momento e riprova.",
			"Uruchomienie zostało wywołane przed chwilą; poczekaj chwilę i spróbuj ponownie.",
			"تم تشغيل أمر البدء منذ لحظات؛ يرجى الانتظار قليلاً ثم إعادة المحاولة.",
			"Запуск уже було ініційовано щойно; зачекайте мить і повторіть спробу.",
			"הפעלה כבר הופעלה לפני רגע; נא להמתין מעט ולנסות שוב.",
			"Pelancaran baru sahaja dicetuskan sebentar tadi; sila tunggu sebentar dan cuba lagi.",
		)
	default:
		if isCLI {
			return i18n.T20For(
				uiLang,
				"已唤醒电脑端 Antigravity CLI 服务，正在等待就绪...",
				"已喚醒電腦端 Antigravity CLI 服務，正在等待就緒...",
				"Waking Antigravity CLI on your computer; waiting for service readiness...",
				"PC 側の Antigravity CLI サービスを起動しています。準備完了を待っています...",
				"Bilgisayarınızda Antigravity CLI uyandırılıyor; hizmetin hazır olması bekleniyor...",
				"Đang đánh thức dịch vụ Antigravity CLI trên máy tính, chờ sẵn sàng...",
				"컴퓨터의 Antigravity CLI 서비스를 깨우는 중입니다. 준비될 때까지 기다리는 중...",
				"Ativando o serviço Antigravity CLI no computador; aguardando ficar pronto...",
				"Запуск службы Antigravity CLI на компьютере; ожидание готовности...",
				"Activando el servicio Antigravity CLI en tu computadora; esperando a que esté listo...",
				"Antigravity CLI auf deinem Computer wird gestartet; warte auf Dienstbereitschaft...",
				"Réveil d'Antigravity CLI sur votre ordinateur ; en attente du service...",
				"Membangunkan Antigravity CLI di komputer Anda; menunggu layanan siap...",
				"กำลังปลุกบริการ Antigravity CLI บนคอมพิวเตอร์ของคุณ รอบริการพร้อม...",
				"Riattivazione di Antigravity CLI sul computer; in attesa della disponibilità del servizio...",
				"Wybudzanie usługi Antigravity CLI na komputerze; oczekiwanie na gotowość...",
				"جارٍ تنبيه Antigravity CLI على حاسوبك؛ بانتظار جاهزية الخدمة...",
				"Пробудження Antigravity CLI на комп'ютері; очікування готовності служби...",
				"מעיר את Antigravity CLI במחשב שלך; ממתין לזמינות השירות...",
				"Mengejutkan Antigravity CLI pada komputer anda; menunggu perkhidmatan bersedia...",
			)
		}
		return i18n.T20For(
			uiLang,
			"已触发启动电脑端 Antigravity，正在等待服务就绪...",
			"已觸發啟動電腦端 Antigravity，正在等待服務就绪...",
			"Launching Antigravity on your computer; waiting for service readiness...",
			"PC 側の Antigravity を起動しています。サービスの準備完了を待っています...",
			"Bilgisayarınızda Antigravity başlatılıyor; hizmetin hazır olması bekleniyor...",
			"Đang khởi chạy Antigravity trên máy tính, chờ dịch vụ sẵn sàng...",
			"컴퓨터에서 Antigravity를 실행 중입니다. 서비스가 준비될 때까지 기다리는 중...",
			"Iniciando o Antigravity no computador; aguardando o serviço ficar pronto...",
			"Запуск Antigravity на компьютере; ожидание готовности службы...",
			"Iniciando Antigravity en tu computadora; esperando a que el servicio esté listo...",
			"Antigravity wird auf deinem Computer gestartet; warte auf Dienstbereitschaft...",
			"Lancement d'Antigravity sur votre ordinateur ; en attente du service...",
			"Meluncurkan Antigravity di komputer Anda; menunggu layanan siap...",
			"กำลังเปิด Antigravity บนคอมพิวเตอร์ของคุณ รอบริการพร้อม...",
			"Avvio di Antigravity sul computer; in attesa della disponibilità del servizio...",
			"Uruchamianie Antigravity na komputerze; oczekiwanie na gotowość usługi...",
			"جارٍ تشغيل Antigravity على حاسوبك؛ بانتظار جاهزية الخدمة...",
			"Запуск Antigravity на комп'ютері; очікування готовності служби...",
			"מפעיל את Antigravity במחשב שלך; ממתין לזמינות השירות...",
			"Melancarkan Antigravity pada komputer anda; menunggu perkhidmatan bersedia...",
		)
	}
}

// HandleUpstreamLaunch handles POST /gateway/upstream/launch to safely wake Antigravity Desktop
// (or managed CLISupervisor when CLI mode is preferred) with pairing auth, singleflight, and cooldown.
func (p *Proxy) HandleUpstreamLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)

	// Reject unpaired TrustLAN synthetic identities (`lan-<ip>`); host process launching requires pairing or local admin.
	if devID := p.resolveDeviceID(r); strings.HasPrefix(devID, "lan-") {
		writeJSONStatus(w, http.StatusForbidden, UpstreamLaunchResponse{
			OK:      false,
			Code:    "pairing_required",
			Error:   "pairing_required",
			Message: formatUpstreamLaunchErrorMessage(uiLang, "pairing_required"),
		})
		return
	}

	// Fast path: already connected.
	if port, _ := p.ActiveUpstream(); port > 0 {
		writeJSONStatus(w, http.StatusOK, UpstreamLaunchResponse{
			OK:      true,
			Status:  "already_running",
			Message: formatUpstreamLaunchStatusMessage(uiLang, "already_running", ""),
		})
		return
	}
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			p.updateUpstream(*cur)
			writeJSONStatus(w, http.StatusOK, UpstreamLaunchResponse{
				OK:      true,
				Status:  "already_running",
				Message: formatUpstreamLaunchStatusMessage(uiLang, "already_running", ""),
			})
			return
		}
	}

	// Evaluate capability (uncached on explicit POST so recent install/session changes are accurate).
	capInfo := p.inspectUpstreamLaunchCapability(false)

	// Reject failure states that re-launching cannot resolve, or short-circuit if already starting.
	reason := p.upstreamFailureReason()
	switch reason {
	case inspector.ReasonLSAccessDenied:
		writeJSONStatus(w, http.StatusConflict, UpstreamLaunchResponse{
			OK:      false,
			Code:    inspector.ReasonLSAccessDenied,
			Error:   inspector.ReasonLSAccessDenied,
			Message: formatUpstreamLaunchErrorMessage(uiLang, inspector.ReasonLSAccessDenied),
		})
		return
	case inspector.ReasonCLIMissingCSRF:
		if capInfo.Target != "cli" {
			writeJSONStatus(w, http.StatusConflict, UpstreamLaunchResponse{
				OK:      false,
				Code:    inspector.ReasonCLIMissingCSRF,
				Error:   inspector.ReasonCLIMissingCSRF,
				Message: formatUpstreamLaunchErrorMessage(uiLang, inspector.ReasonCLIMissingCSRF),
			})
			return
		}
	case inspector.ReasonLSNotReady:
		p.startPostLaunchProbes()
		writeJSONStatus(w, http.StatusOK, UpstreamLaunchResponse{
			OK:      true,
			Status:  "already_starting",
			Target:  capInfo.Target,
			Message: formatUpstreamLaunchStatusMessage(uiLang, "already_starting", capInfo.Target),
		})
		return
	}

	if !capInfo.CanLaunch {
		httpCode := http.StatusConflict
		if capInfo.Reason == "remote_launch_disabled" {
			httpCode = http.StatusForbidden
		}
		writeJSONStatus(w, httpCode, UpstreamLaunchResponse{
			OK:      false,
			Code:    capInfo.Reason,
			Error:   capInfo.Reason,
			Target:  capInfo.Target,
			Message: formatUpstreamLaunchErrorMessage(uiLang, capInfo.Reason),
		})
		return
	}

	// Singleflight & cooldown guard.
	p.upstreamLaunch.mu.Lock()
	now := p.upstreamLaunchNow()
	if p.upstreamLaunch.stopInFlight {
		p.upstreamLaunch.mu.Unlock()
		writeJSONStatus(w, http.StatusConflict, UpstreamLaunchResponse{
			OK:      false,
			Code:    "stopping_in_progress",
			Error:   "stopping_in_progress",
			Target:  capInfo.Target,
			Message: formatUpstreamStopStatusMessage(uiLang, "stopping", capInfo.Target),
		})
		return
	}
	if p.upstreamLaunch.inFlight {
		target := p.upstreamLaunch.lastTarget
		if target == "" {
			target = capInfo.Target
		}
		p.upstreamLaunch.mu.Unlock()
		writeJSONStatus(w, http.StatusAccepted, UpstreamLaunchResponse{
			OK:      true,
			Status:  "already_starting",
			Target:  target,
			Message: formatUpstreamLaunchStatusMessage(uiLang, "already_starting", target),
		})
		return
	}
	state, cooldownRem := p.currentLaunchStateLocked(now)
	if state == "launching" || state == "cooldown" {
		target := p.upstreamLaunch.lastTarget
		if target == "" {
			target = capInfo.Target
		}
		p.upstreamLaunch.mu.Unlock()
		if state == "launching" {
			p.startPostLaunchProbes()
			writeJSONStatus(w, http.StatusAccepted, UpstreamLaunchResponse{
				OK:                   true,
				Status:               "already_starting",
				Target:               target,
				CooldownRemainingSec: cooldownRem,
				Message:              formatUpstreamLaunchStatusMessage(uiLang, "already_starting", target),
			})
			return
		}
		writeJSONStatus(w, http.StatusOK, UpstreamLaunchResponse{
			OK:                   true,
			Status:               "cooldown",
			Target:               target,
			CooldownRemainingSec: cooldownRem,
			Message:              formatUpstreamLaunchStatusMessage(uiLang, "cooldown", target),
		})
		return
	}
	p.upstreamLaunch.inFlight = true
	p.upstreamLaunch.manuallyStopped = false
	p.upstreamLaunch.lastTarget = capInfo.Target
	cliSup := p.upstreamLaunch.cfg.CLISupervisor
	p.upstreamLaunch.mu.Unlock()

	released := false
	releaseInFlight := func(recordLaunch bool) {
		if released {
			return
		}
		released = true
		p.upstreamLaunch.mu.Lock()
		p.upstreamLaunch.inFlight = false
		if recordLaunch {
			p.upstreamLaunch.lastLaunch = p.upstreamLaunchNow()
			p.upstreamLaunch.lastTarget = capInfo.Target
		}
		p.upstreamLaunch.mu.Unlock()
	}
	defer releaseInFlight(false)

	// Pre-launch ForceScan prevents opening a duplicate window if Antigravity just started seconds ago.
	if p.insp != nil {
		if info := p.triggerForceScan(); info != nil && info.IsHealthy && info.Port > 0 {
			p.mu.RLock()
			curPort := p.activePort
			p.mu.RUnlock()
			if curPort == 0 {
				p.updateUpstream(*info)
			}
			releaseInFlight(false)
			writeJSONStatus(w, http.StatusOK, UpstreamLaunchResponse{
				OK:      true,
				Status:  "already_running",
				Target:  capInfo.Target,
				Message: formatUpstreamLaunchStatusMessage(uiLang, "already_running", capInfo.Target),
			})
			return
		}
		freshReason := p.upstreamFailureReason()
		if freshReason == inspector.ReasonLSNotReady {
			releaseInFlight(false)
			p.startPostLaunchProbes()
			writeJSONStatus(w, http.StatusOK, UpstreamLaunchResponse{
				OK:      true,
				Status:  "already_starting",
				Target:  capInfo.Target,
				Message: formatUpstreamLaunchStatusMessage(uiLang, "already_starting", capInfo.Target),
			})
			return
		}
		if freshReason == inspector.ReasonLSAccessDenied {
			releaseInFlight(false)
			writeJSONStatus(w, http.StatusConflict, UpstreamLaunchResponse{
				OK:      false,
				Code:    inspector.ReasonLSAccessDenied,
				Error:   inspector.ReasonLSAccessDenied,
				Message: formatUpstreamLaunchErrorMessage(uiLang, inspector.ReasonLSAccessDenied),
			})
			return
		}
	}

	// Perform launch.
	if capInfo.Target == "cli" && cliSup != nil {
		slog.Info("[UpstreamLaunch] 🚀 远程唤醒托管 Antigravity CLI (CLISupervisor.Wakeup)")
		cliSup.Wakeup()
	} else {
		slog.Info("[UpstreamLaunch] 🚀 远程触发启动电脑端 Antigravity 桌面客户端")
		if err := p.invokeDesktopLaunch(); err != nil {
			releaseInFlight(false)
			httpCode, errCode := classifyDesktopLaunchErrCode(err)
			slog.Warn("[UpstreamLaunch] ⚠️ 启动电脑端 Antigravity 失败", "code", errCode, "err", err)
			writeJSONStatus(w, httpCode, UpstreamLaunchResponse{
				OK:      false,
				Code:    errCode,
				Error:   errCode,
				Target:  capInfo.Target,
				Message: formatUpstreamLaunchErrorMessage(uiLang, errCode),
			})
			return
		}
	}

	releaseInFlight(true)
	p.startPostLaunchProbes()
	writeJSONStatus(w, http.StatusAccepted, UpstreamLaunchResponse{
		OK:      true,
		Status:  "launching",
		Target:  capInfo.Target,
		Message: formatUpstreamLaunchStatusMessage(uiLang, "launching", capInfo.Target),
	})
}

// tryAutoLaunchUpstream runs asynchronously when opt-in MGY_AUTO_LAUNCH_UPSTREAM=desktop|cli is
// enabled and an active interactive RPC encounters antigravity_not_running.
func (p *Proxy) tryAutoLaunchUpstream(mode string) {
	if p == nil || mode == "" || mode == "off" {
		return
	}
	if port, _ := p.ActiveUpstream(); port > 0 {
		return
	}
	if p.upstreamFailureReason() != inspector.ReasonAntigravityNotRunning {
		return
	}

	capInfo := p.inspectUpstreamLaunchCapability(true)
	if !capInfo.CanLaunch {
		return
	}
	if mode == "cli" && capInfo.Target != "cli" {
		return
	}
	if mode == "desktop" && capInfo.Target != "desktop" {
		return
	}

	p.upstreamLaunch.mu.Lock()
	now := p.upstreamLaunchNow()
	if p.upstreamLaunch.inFlight || p.upstreamLaunch.stopInFlight || p.upstreamLaunch.manuallyStopped {
		p.upstreamLaunch.mu.Unlock()
		return
	}
	state, _ := p.currentLaunchStateLocked(now)
	if state != "idle" {
		p.upstreamLaunch.mu.Unlock()
		return
	}
	p.upstreamLaunch.inFlight = true
	p.upstreamLaunch.manuallyStopped = false
	p.upstreamLaunch.lastTarget = capInfo.Target
	cliSup := p.upstreamLaunch.cfg.CLISupervisor
	p.upstreamLaunch.mu.Unlock()

	ok := false
	defer func() {
		p.upstreamLaunch.mu.Lock()
		p.upstreamLaunch.inFlight = false
		if ok {
			p.upstreamLaunch.lastLaunch = p.upstreamLaunchNow()
			p.upstreamLaunch.lastTarget = capInfo.Target
		}
		p.upstreamLaunch.mu.Unlock()
		if ok {
			p.startPostLaunchProbes()
		}
	}()

	if capInfo.Target == "cli" && cliSup != nil {
		slog.Info("[UpstreamLaunch] 🚀 自动拉起模式 (MGY_AUTO_LAUNCH_UPSTREAM=cli) 唤醒托管 CLI")
		cliSup.Wakeup()
		ok = true
		return
	}

	slog.Info("[UpstreamLaunch] 🚀 自动拉起模式 (MGY_AUTO_LAUNCH_UPSTREAM=desktop) 启动电脑端 Antigravity")
	if err := p.invokeDesktopLaunch(); err != nil {
		slog.Warn("[UpstreamLaunch] ⚠️ 自动拉起电脑端 Antigravity 失败", "err", err)
		return
	}
	ok = true
}
