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

	"antigravity-mobile/internal/auth"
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
		return i18n.CatFor(uiLang, "proxy.upstream_launch.device_pairing_is_required_before_re")
	case "remote_launch_disabled":
		return i18n.CatFor(uiLang, "proxy.upstream_launch.remote_launching_of_antigravity_is_d")
	case "profile_remote_launch_disabled":
		return i18n.CatFor(uiLang, "proxy.upstream_launch.in_isolated_profile_strict_data_dir")
	case "headless_hub":
		return i18n.CatFor(uiLang, "proxy.upstream_launch.this_gateway_is_running_in_headless")
	case inspector.LaunchReasonNonInteractiveSession:
		return i18n.CatFor(uiLang, "proxy.upstream_launch.the_windows_background_service_is_ru")
	case inspector.LaunchReasonGUISessionUnavailable:
		return i18n.CatFor(uiLang, "proxy.upstream_launch.no_active_graphical_desktop_session")
	case inspector.LaunchReasonAppNotFound:
		return i18n.CatFor(uiLang, "proxy.upstream_launch.antigravity_desktop_app_was_not_foun")
	case "cli_binary_missing":
		return i18n.CatFor(uiLang, "proxy.upstream_launch.antigravity_cli_agy_binary_was_not_f")
	case inspector.ReasonLSAccessDenied:
		return i18n.CatFor(uiLang, "proxy.upstream_launch.antigravity_and_mgy_are_running_at_d")
	case inspector.ReasonCLIMissingCSRF:
		return i18n.CatFor(uiLang, "proxy.upstream_launch.an_external_agy_process_is_missing_c")
	case inspector.LaunchReasonUnsupportedOS:
		return i18n.CatFor(uiLang, "proxy.upstream_launch.remote_desktop_launching_is_not_supp")
	default:
		return i18n.CatFor(uiLang, "proxy.upstream_launch.failed_to_launch_antigravity_on_your")
	}
}

func formatUpstreamLaunchStatusMessage(uiLang, status, target string) string {
	isCLI := target == "cli"
	switch status {
	case "already_running":
		return i18n.CatFor(uiLang, "proxy.upstream_launch.antigravity_is_already_running_and_c")
	case "already_starting":
		return i18n.CatFor(uiLang, "proxy.upstream_launch.antigravity_is_already_starting_wait")
	case "cooldown":
		return i18n.CatFor(uiLang, "proxy.upstream_launch.a_launch_was_triggered_moments_ago_p")
	default:
		if isCLI {
			return i18n.CatFor(uiLang, "proxy.upstream_launch.waking_antigravity_cli_on_your_compu")
		}
		return i18n.CatFor(uiLang, "proxy.upstream_launch.launching_antigravity_on_your_comput")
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

	// Reject guest share identities and unpaired TrustLAN synthetic identities (`lan-<ip>`);
	// host process launching requires pairing or local admin.
	if _, isGuest := auth.GuestShareFromContext(r.Context()); isGuest {
		writeJSONStatus(w, http.StatusForbidden, UpstreamLaunchResponse{
			OK:      false,
			Code:    "pairing_required",
			Error:   "pairing_required",
			Message: formatUpstreamLaunchErrorMessage(uiLang, "pairing_required"),
		})
		return
	}
	if devID := p.resolveDeviceID(r); strings.HasPrefix(devID, "lan-") || strings.HasPrefix(devID, auth.GuestDevicePrefix) {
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
