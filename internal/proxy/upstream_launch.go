package proxy

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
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

// UpstreamLaunchConfig configures remote/auto upstream launch behavior on Proxy.
type UpstreamLaunchConfig struct {
	Headless           bool
	AllowRemoteLaunch  *bool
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
	mu          sync.Mutex
	cfg         UpstreamLaunchConfig
	inFlight    bool
	lastLaunch  time.Time
	lastTarget  string
	probeCancel context.CancelFunc

	cachedCap   inspector.DesktopLaunchCapability
	cachedCapAt time.Time

	cooldown        time.Duration
	launchingWindow time.Duration
	probeDelays     []time.Duration
	probeDesktopFn  func() inspector.DesktopLaunchCapability
	launchDesktopFn func(opts inspector.DesktopLaunchOptions) error
	nowFn           func() time.Time
}

// SetUpstreamLaunchConfig configures upstream desktop/CLI launching on this Proxy.
func (p *Proxy) SetUpstreamLaunchConfig(cfg UpstreamLaunchConfig) {
	if p == nil {
		return
	}
	p.upstreamLaunch.mu.Lock()
	p.upstreamLaunch.cfg = cfg
	p.upstreamLaunch.cachedCapAt = time.Time{}
	p.upstreamLaunch.mu.Unlock()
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
	} else {
		capInfo = inspector.ProbeDesktopLaunchCapability()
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

	go func() {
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
	}()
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
	default:
		return http.StatusInternalServerError, "launch_failed"
	}
}

func formatUpstreamLaunchErrorMessage(uiLang, code string) string {
	switch code {
	case "pairing_required":
		return i18n.T5For(uiLang,
			"远程启动电脑端 Antigravity 需要先完成设备配对授权",
			"遠端啟動電腦端 Antigravity 需要先完成裝置配對授權",
			"Device pairing is required before remotely launching Antigravity on your computer.",
			"PC 側の Antigravity をリモート起動するには、先に端末のペアリング認証が必要です。",
			"Bilgisayarınızda Antigravity'yi uzaktan başlatmadan önce cihaz eşleştirmesi gereklidir.",
		)
	case "remote_launch_disabled":
		return i18n.T5For(uiLang,
			"电脑端网关已禁用远程启动 Antigravity（MGY_ALLOW_REMOTE_LAUNCH=0）",
			"電腦端閘道已停用遠端啟動 Antigravity（MGY_ALLOW_REMOTE_LAUNCH=0）",
			"Remote launching of Antigravity is disabled on this gateway (MGY_ALLOW_REMOTE_LAUNCH=0).",
			"このゲートウェイでは Antigravity のリモート起動が無効化されています（MGY_ALLOW_REMOTE_LAUNCH=0）。",
			"Bu ağ geçidinde Antigravity'yi uzaktan başlatma devre dışı (MGY_ALLOW_REMOTE_LAUNCH=0).",
		)
	case "headless_hub":
		return i18n.T5For(uiLang,
			"当前连接的是无头 Hub 节点，本机不包含可启动的桌面端 Antigravity",
			"目前連線的是無頭 Hub 節點，本機不包含可啟動的桌面端 Antigravity",
			"This gateway is running in headless Hub mode with no local Antigravity instance to launch.",
			"現在接続中のゲートウェイはヘッドレス Hub モードのため、ローカルに起動可能な Antigravity がありません。",
			"Bu ağ geçidi başsız Hub modunda çalışıyor; yerel olarak başlatılacak bir Antigravity örneği yok.",
		)
	case inspector.LaunchReasonNonInteractiveSession:
		return i18n.T5For(uiLang,
			"Windows 后台服务当前处于非交互会话（Session 0），无法拉起桌面窗口；请改用 `mgy service install -logon-only` 或启用 `mgy -cli`",
			"Windows 背景服務目前處於非互動工作階段（Session 0），無法啟動桌面視窗；請改用 `mgy service install -logon-only` 或啟用 `mgy -cli`",
			"The Windows background service is running in a non-interactive session (Session 0) and cannot launch desktop windows. Reinstall with `mgy service install -logon-only` or use `mgy -cli`.",
			"Windows バックグラウンドサービスが非対話セッション（Session 0）で動作しているためデスクトップを起動できません。`mgy service install -logon-only` または `mgy -cli` をご利用ください。",
			"Windows arka plan hizmeti etkileşimsiz oturumda (Session 0) çalıştığından masaüstü penceresi başlatılamıyor. `mgy service install -logon-only` ile yeniden kurun veya `mgy -cli` kullanın.",
		)
	case inspector.LaunchReasonGUISessionUnavailable:
		return i18n.T5For(uiLang,
			"电脑当前缺少可用的图形桌面会话，无法拉起 Antigravity 窗口；请先登录电脑桌面或改用 `mgy -cli` 无头模式",
			"電腦目前缺少可用的圖形桌面工作階段，無法啟動 Antigravity 視窗；請先登入電腦桌面或改用 `mgy -cli` 無頭模式",
			"No active graphical desktop session is available on the computer to open Antigravity. Sign in on the desktop or use headless `mgy -cli`.",
			"PC 側で利用可能なグラフィカルデスクトップセッションが見つからないため起動できません。デスクトップにログインするか、ヘッドレスの `mgy -cli` をご利用ください。",
			"Bilgisayarda Antigravity'yi açmak için etkin bir grafik masaüstü oturumu yok. Masaüstüne giriş yapın veya başsız `mgy -cli` kullanın.",
		)
	case inspector.LaunchReasonAppNotFound:
		return i18n.T5For(uiLang,
			"未在电脑标准安装目录找到 Antigravity 桌面客户端（可在 .env 中配置 MGY_DESKTOP_APP_PATH 指定路径）",
			"未在電腦標準安裝目錄找到 Antigravity 桌面用戶端（可在 .env 中設定 MGY_DESKTOP_APP_PATH 指定路徑）",
			"Antigravity desktop app was not found in standard install paths (you can set MGY_DESKTOP_APP_PATH in .env).",
			"標準のインストール先で Antigravity デスクトップアプリが見つかりませんでした（.env の MGY_DESKTOP_APP_PATH でパス指定できます）。",
			"Antigravity masaüstü uygulaması standart kurulum yollarında bulunamadı (.env içinde MGY_DESKTOP_APP_PATH ayarlayabilirsiniz).",
		)
	case "cli_binary_missing":
		return i18n.T5For(uiLang,
			"未找到 Antigravity CLI（agy），请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY",
			"未找到 Antigravity CLI（agy），請先安裝 agy 或在 .env 中設定 MGY_CLI_BINARY",
			"Antigravity CLI (agy) binary was not found. Install agy or configure MGY_CLI_BINARY in .env.",
			"Antigravity CLI（agy）が見つかりません。agy をインストールするか .env で MGY_CLI_BINARY を設定してください。",
			"Antigravity CLI (agy) ikili dosyası bulunamadı. agy'yi kurun veya .env içinde MGY_CLI_BINARY değerini yapılandırın.",
		)
	case inspector.ReasonLSAccessDenied:
		return i18n.T5For(uiLang,
			"检测到 Antigravity 与 mgy 运行权限不一致（如管理员权限隔离），无法通过远程拉起恢复，请统一使用普通权限重启",
			"偵測到 Antigravity 與 mgy 執行權限不一致（如管理員權限隔離），無法透過遠端啟動恢復，請統一使用一般權限重新啟動",
			"Antigravity and mgy are running at different elevation levels (UAC isolation). Restart both with standard user privileges.",
			"Antigravity と mgy の実行権限が一致していません（管理者権限の分離）。両方とも通常権限で再起動してください。",
			"Antigravity ve mgy farklı yetki düzeylerinde çalışıyor (UAC yalıtımı). İkisini de standart kullanıcı ayrıcalıklarıyla yeniden başlatın.",
		)
	case inspector.ReasonCLIMissingCSRF:
		return i18n.T5For(uiLang,
			"检测到外部 agy 缺少 --csrf_token：请二选一避免双进程分脑——先停掉旧 agy 再改用 `mgy -cli` / MGY_AUTO_START_CLI=1，或由外部带随机 --csrf_token 启动 agy 并配置 MGY_AUTO_START_CLI=0",
			"偵測到外部 agy 缺少 --csrf_token：請二選一避免雙行程分腦——先停掉舊 agy 再改用 `mgy -cli` / MGY_AUTO_START_CLI=1，或由外部帶隨機 --csrf_token 啟動 agy 並設定 MGY_AUTO_START_CLI=0",
			"An external agy process is missing --csrf_token. To avoid split-brain dual processes, either stop the old agy before using `mgy -cli` / MGY_AUTO_START_CLI=1, or start external agy with a random --csrf_token and set MGY_AUTO_START_CLI=0.",
			"外部の agy プロセスに --csrf_token がありません。二重起動の競合を防ぐため、旧 agy を停止してから `mgy -cli` / MGY_AUTO_START_CLI=1 を使うか、外部 agy をランダムな --csrf_token 付きで起動し MGY_AUTO_START_CLI=0 に設定してください。",
			"Harici bir agy işleminde --csrf_token eksik. Çift süreç ayrışmasını önlemek için eski agy'yi durdurup `mgy -cli` / MGY_AUTO_START_CLI=1 kullanın veya harici agy'yi rastgele --csrf_token ile başlatıp MGY_AUTO_START_CLI=0 ayarlayın.",
		)
	case inspector.LaunchReasonUnsupportedOS:
		return i18n.T5For(uiLang,
			"当前宿主机操作系统暂不支持远程启动桌面端 Antigravity",
			"目前主機作業系統暫不支援遠端啟動桌面端 Antigravity",
			"Remote desktop launching is not supported on this host operating system.",
			"このホスト OS ではデスクトップ版 Antigravity のリモート起動に対応していません。",
			"Bu ana bilgisayar işletim sisteminde uzaktan masaüstü başlatma desteklenmiyor.",
		)
	default:
		return i18n.T5For(uiLang,
			"尝试启动电脑端 Antigravity 失败，请确认电脑已解锁并在本地查看运行状态",
			"嘗試啟動電腦端 Antigravity 失敗，請確認電腦已解鎖並在本地檢視執行狀態",
			"Failed to launch Antigravity on your computer. Check that your computer is unlocked and inspect the gateway logs.",
			"PC 側の Antigravity 起動に失敗しました。PC のロック解除とゲートウェイログをご確認ください。",
			"Bilgisayarınızda Antigravity başlatılamadı. Bilgisayarın kilidinin açık olduğunu kontrol edin ve ağ geçidi günlüklerini inceleyin.",
		)
	}
}

func formatUpstreamLaunchStatusMessage(uiLang, status, target string) string {
	isCLI := target == "cli"
	switch status {
	case "already_running":
		return i18n.T5For(uiLang,
			"电脑端 Antigravity 已运行并连接就绪",
			"電腦端 Antigravity 已執行並連線就緒",
			"Antigravity is already running and connected.",
			"PC 側の Antigravity はすでに起動して接続済みです。",
			"Antigravity zaten çalışıyor ve bağlı.",
		)
	case "already_starting":
		return i18n.T5For(uiLang,
			"电脑端 Antigravity 正在启动中，正在等待服务就绪...",
			"電腦端 Antigravity 正在啟動中，正在等待服務就緒...",
			"Antigravity is already starting; waiting for the local service to become ready...",
			"PC 側の Antigravity は起動中です。サービスの準備完了を待っています...",
			"Antigravity zaten başlatılıyor; yerel hizmetin hazır olması bekleniyor...",
		)
	case "cooldown":
		return i18n.T5For(uiLang,
			"刚刚已触发过启动请求，请稍等片刻后重试连接",
			"剛剛已觸發過啟動請求，請稍等片刻後重試連線",
			"A launch was triggered moments ago; please wait briefly and retry.",
			"直前に起動リクエストを実行済みです。少し待ってから再試行してください。",
			"Az önce bir başlatma isteği tetiklendi; lütfen kısa süre bekleyip tekrar deneyin.",
		)
	default:
		if isCLI {
			return i18n.T5For(uiLang,
				"已唤醒电脑端 Antigravity CLI 服务，正在等待就绪...",
				"已喚醒電腦端 Antigravity CLI 服務，正在等待就緒...",
				"Waking Antigravity CLI on your computer; waiting for service readiness...",
				"PC 側の Antigravity CLI サービスを起動しています。準備完了を待っています...",
				"Bilgisayarınızda Antigravity CLI uyandırılıyor; hizmetin hazır olması bekleniyor...",
			)
		}
		return i18n.T5For(uiLang,
			"已触发启动电脑端 Antigravity，正在等待服务就绪...",
			"已觸發啟動電腦端 Antigravity，正在等待服務就緒...",
			"Launching Antigravity on your computer; waiting for service readiness...",
			"PC 側の Antigravity を起動しています。サービスの準備完了を待っています...",
			"Bilgisayarınızda Antigravity başlatılıyor; hizmetin hazır olması bekleniyor...",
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
	p.upstreamLaunch.lastTarget = capInfo.Target
	cliSup := p.upstreamLaunch.cfg.CLISupervisor
	p.upstreamLaunch.mu.Unlock()

	releaseInFlight := func(recordLaunch bool) {
		p.upstreamLaunch.mu.Lock()
		p.upstreamLaunch.inFlight = false
		if recordLaunch {
			p.upstreamLaunch.lastLaunch = p.upstreamLaunchNow()
			p.upstreamLaunch.lastTarget = capInfo.Target
		}
		p.upstreamLaunch.mu.Unlock()
	}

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
	if p.upstreamLaunch.inFlight {
		p.upstreamLaunch.mu.Unlock()
		return
	}
	state, _ := p.currentLaunchStateLocked(now)
	if state != "idle" {
		p.upstreamLaunch.mu.Unlock()
		return
	}
	p.upstreamLaunch.inFlight = true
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
