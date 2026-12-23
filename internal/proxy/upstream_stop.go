package proxy

import (
	"context"
	"encoding/json"
	"errors"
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
			return i18n.CatFor(uiLang, "proxy.upstream_stop.antigravity_cli_is_already_stopped_o")
		}
		return i18n.CatFor(uiLang, "proxy.upstream_stop.antigravity_is_already_closed_on_you")
	case "stopping":
		if target == "cli" {
			return i18n.CatFor(uiLang, "proxy.upstream_stop.gracefully_stopping_antigravity_cli")
		}
		return i18n.CatFor(uiLang, "proxy.upstream_stop.gracefully_quitting_antigravity_on_y")
	default: // "stopped"
		if target == "cli" {
			return i18n.CatFor(uiLang, "proxy.upstream_stop.antigravity_cli_stopped_cleanly_on_y")
		}
		return i18n.CatFor(uiLang, "proxy.upstream_stop.antigravity_quit_cleanly_on_your_com")
	}
}

func formatUpstreamStopErrorMessage(uiLang, code string, activeCount int) string {
	switch code {
	case "pairing_required":
		return i18n.CatFor(uiLang, "proxy.upstream_stop.device_pairing_is_required_before_re")
	case "remote_stop_disabled":
		return i18n.CatFor(uiLang, "proxy.upstream_stop.remote_quitting_of_antigravity_is_di")
	case "active_tasks_running":
		if activeCount > 0 {
			return i18n.CatKVFor(uiLang, "proxy.upstream_stop.blocked_quitting_because_p1_agent_ta", "p1", activeCount)
		}
		return i18n.CatFor(uiLang, "proxy.upstream_stop.could_not_verify_that_all_agent_task")
	case "stop_timed_out":
		return i18n.CatFor(uiLang, "proxy.upstream_stop.sent_a_graceful_quit_request_but_ant")
	case inspector.StopReasonProfileIsolated:
		return i18n.CatFor(uiLang, "proxy.upstream_stop.remote_quit_is_disabled_in_isolated")
	case "headless_hub":
		return i18n.CatFor(uiLang, "proxy.upstream_stop.this_gateway_is_running_in_headless")
	case "hub_node_required":
		return i18n.CatFor(uiLang, "proxy.upstream_stop.multi_host_hub_mode_requires_an_expl")
	case inspector.ReasonLSAccessDenied:
		return formatUpstreamLaunchErrorMessage(uiLang, inspector.ReasonLSAccessDenied)
	case inspector.StopReasonUnsupportedOS:
		return i18n.CatFor(uiLang, "proxy.upstream_stop.remote_quitting_of_antigravity_is_no")
	default:
		return i18n.CatFor(uiLang, "proxy.upstream_stop.failed_to_quit_antigravity_on_your_c")
	}
}

func formatDesktopStopErrorMessage(uiLang string, err error, code string) string {
	switch {
	case errors.Is(err, inspector.ErrDesktopStopKeepInMenuBar):
		return i18n.CatFor(uiLang, "proxy.upstream_stop.stop_timed_out_keep_in_menu_bar")
	case errors.Is(err, inspector.ErrDesktopStopWindowsTimedOut):
		return i18n.CatFor(uiLang, "proxy.upstream_stop.stop_timed_out_windows")
	default:
		return formatUpstreamStopErrorMessage(uiLang, code, 0)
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
			Message: formatDesktopStopErrorMessage(uiLang, stopErr, errCode),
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
