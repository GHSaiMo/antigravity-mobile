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

	"antigravity-mobile/internal/auth"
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
	selfUpdateCheckedTagMaxAge = 2 * time.Minute
)

var (
	selfUpdateCheckTimeout   = 8 * time.Second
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
	p.selfUpdate.lastErr = i18n.CatFor(uiLang, "proxy.gateway_self_update.update_task_stopped_responding_and_w")
	p.selfUpdate.updatedAt = now
}

func formatSelfUpdateStageMessage(lang, stageKind, rawMessage, targetVer string) string {
	switch stageKind {
	case "checking":
		return i18n.CatFor(lang, "proxy.gateway_self_update.checking_for_latest_mgy_version")
	case "up_to_date":
		return i18n.CatFor(lang, "proxy.gateway_self_update.already_up_to_date")
	case "restarting":
		return i18n.CatKVFor(lang, "proxy.gateway_self_update.installed_v_p1_restarting_gateway", "p1", targetVer)
	case "completed_manual":
		return i18n.CatKVFor(lang, "proxy.gateway_self_update.installed_v_p1_please_restart_the_ga", "p1", targetVer)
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

		var (
			tag string
			err error
			wg  sync.WaitGroup
		)
		wg.Add(2)
		safeGo("selfUpdate.checkLatestTag", func() {
			defer wg.Done()
			tag, err = p.checkLatestSelfTag(ctx, curVer, channel, forceRefresh, uiLang)
		})
		safeGo("selfUpdate.safeRunningCount", func() {
			defer wg.Done()
			runningCount = p.safeRunningCount(r.Context())
		})
		wg.Wait()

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
		capInfo.Reason = i18n.CatFor(uiLang, "proxy.gateway_self_update.remote_update_disabled_by_host_polic")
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
	// Reject guest share identities and unpaired TrustLAN synthetic identities (`lan-<ip>`);
	// triggering host binary download/overwrite/restart requires pairing or local admin.
	if _, isGuest := auth.GuestShareFromContext(r.Context()); isGuest {
		writeJSONStatus(w, http.StatusForbidden, map[string]interface{}{
			"ok":      false,
			"code":    "pairing_required",
			"error":   "pairing_required",
			"message": formatUpstreamLaunchErrorMessage(uiLang, "pairing_required"),
		})
		return
	}
	if devID := p.resolveDeviceID(r); strings.HasPrefix(devID, "lan-") || strings.HasPrefix(devID, auth.GuestDevicePrefix) {
		writeJSONStatus(w, http.StatusForbidden, map[string]interface{}{
			"ok":      false,
			"code":    "pairing_required",
			"error":   "pairing_required",
			"message": formatUpstreamLaunchErrorMessage(uiLang, "pairing_required"),
		})
		return
	}
	var req struct {
		Confirm bool   `json:"confirm"`
		Channel string `json:"channel"`
		Beta    bool   `json:"beta"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
		return
	}
	if !req.Confirm {
		writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.please_confirm_before_updating_the_m"))
		return
	}

	curVer := p.GatewayVersion()
	channel := resolveSelfUpdateChannel(r.URL.Query().Get("channel"), r.URL.Query().Get("beta"), req.Channel, req.Beta, curVer)
	isBetaChannel := channel == selfUpdateChannelBeta
	capInfo := p.inspectSelfUpdateCapability(curVer, uiLang)
	if !capInfo.CanUpdate {
		reason := capInfo.Reason
		if reason == "" {
			reason = i18n.CatFor(uiLang, "proxy.gateway_self_update.remote_auto_update_is_not_supported")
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
			"message":  firstNonEmpty(stageMsg, i18n.CatFor(uiLang, "proxy.gateway_self_update.mgy_gateway_update_is_already_in_pro")),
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
		"message":     i18n.CatFor(uiLang, "proxy.gateway_self_update.started_downloading_and_updating_mgy"),
	})
}
