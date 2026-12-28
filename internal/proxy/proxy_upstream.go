package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/logx"
)

func (p *Proxy) ActiveUpstream() (int, string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activePort, p.activeToken
}

// ActiveUpstreamScheme returns the negotiated transport scheme ("https" or "http") of the active upstream.
func (p *Proxy) ActiveUpstreamScheme() string {
	if p == nil {
		return "https"
	}
	p.mu.RLock()
	scheme := p.activeScheme
	if scheme == "" {
		scheme = p.lastConnectedScheme
	}
	p.mu.RUnlock()
	return inspector.NormalizeScheme(scheme)
}

func (p *Proxy) upstreamSchemeForPort(port int) string {
	if p == nil {
		return "https"
	}
	p.mu.RLock()
	activePort := p.activePort
	activeScheme := p.activeScheme
	lastPort := p.lastConnectedPort
	lastScheme := p.lastConnectedScheme
	p.mu.RUnlock()
	if port > 0 && port == activePort && activeScheme != "" {
		return inspector.NormalizeScheme(activeScheme)
	}
	if port > 0 && port == lastPort && lastScheme != "" {
		return inspector.NormalizeScheme(lastScheme)
	}
	if activeScheme != "" {
		return inspector.NormalizeScheme(activeScheme)
	}
	return "https"
}

// UpstreamBaseURL returns "https://127.0.0.1:<port>" or "http://127.0.0.1:<port>" matching the
// negotiated transport scheme of the upstream language_server.
func (p *Proxy) UpstreamBaseURL(port int) string {
	return fmt.Sprintf("%s://127.0.0.1:%d", p.upstreamSchemeForPort(port), port)
}

func (p *Proxy) upstreamURL(port int, path string) string {
	return p.UpstreamBaseURL(port) + path
}

func (p *Proxy) upstreamWSURL(port int, path string) string {
	wsScheme := "wss"
	if p.upstreamSchemeForPort(port) == "http" {
		wsScheme = "ws"
	}
	return fmt.Sprintf("%s://127.0.0.1:%d%s", wsScheme, port, path)
}

// IsActiveUpstream reports whether (port, token) still matches the currently connected upstream.
func (p *Proxy) IsActiveUpstream(port int, token string) bool {
	if port <= 0 {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activePort == port && p.activeToken == token
}

// invalidateDesktopRPCCaches clears cached GetAuthStatus and GetCascadeNuxes responses
// so upstream disconnects, restarts, or account switches never serve stale account data.
func (p *Proxy) invalidateDesktopRPCCaches() {
	p.authStatusCacheMu.Lock()
	p.authStatusCacheBody = nil
	p.authStatusCacheHeaders = nil
	p.authStatusCachedAt = time.Time{}
	p.authStatusCacheGen++
	p.authStatusCacheMu.Unlock()

	p.nuxCacheMu.Lock()
	p.nuxCacheBody = nil
	p.nuxCacheHeaders = nil
	p.nuxCachedAt = time.Time{}
	p.nuxCacheGen++
	p.nuxCacheMu.Unlock()
}

func (p *Proxy) triggerForceScan() *inspector.InstanceInfo {
	if p.insp == nil {
		return nil
	}
	if fs, ok := p.insp.(inspector.ForceScanner); ok {
		return fs.ForceScan()
	}
	return p.insp.Scan()
}

func (p *Proxy) upstreamFailureReason() string {
	if p.insp != nil {
		if r, ok := p.insp.(inspector.FailureReasonReporter); ok {
			if reason := strings.TrimSpace(r.LastFailureReason()); reason != "" {
				return reason
			}
		}
	}
	return inspector.ReasonAntigravityNotRunning
}

// writeUpstreamUnavailable returns a structured HTTP 503 with X-Mgy-Error so mobile/web clients
// can distinguish "Antigravity not open/ready on computer" from "cloud relay gateway_offline"
// and show clear guidance instead of triggering unnecessary relay node failovers.
func (p *Proxy) writeUpstreamUnavailable(w http.ResponseWriter) {
	reason := p.upstreamFailureReason()
	body := map[string]any{
		"code":    ErrCodeUpstreamUnavailable,
		"reason":  reason,
		"error":   "Antigravity upstream not connected",
		"message": "Antigravity language_server is not connected",
	}
	if reason == inspector.ReasonAntigravityNotRunning {
		if capInfo := p.inspectUpstreamLaunchCapability(true); capInfo.CanLaunch {
			body["can_launch_upstream"] = true
			if capInfo.Target != "" {
				body["launch_target"] = capInfo.Target
			}
			if capInfo.State != "" && capInfo.State != "idle" {
				body["launch_state"] = capInfo.State
			}
		}
	}
	payload, _ := json.Marshal(body)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set(HeaderMgyError, ErrCodeUpstreamUnavailable)
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write(payload)
}

// ensureActiveUpstream returns the currently connected upstream, or performs a singleflight,
// bounded on-demand ForceScan when disconnected so users who just opened Antigravity recover
// immediately without waiting out the background 40s backoff.
func (p *Proxy) ensureActiveUpstream(ctx context.Context) (int, string, *httputil.ReverseProxy) {
	p.mu.RLock()
	port, token, rp := p.activePort, p.activeToken, p.activeProxy
	p.mu.RUnlock()
	if port > 0 || p.insp == nil {
		return port, token, rp
	}

	if ctx == nil {
		ctx = context.Background()
	}
	scanCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	done := make(chan *inspector.InstanceInfo, 1)
	safeGo("proxy.forceRescan", func() {
		defer close(done)
		info, _ := p.rescanFlights.do("force", func() (*inspector.InstanceInfo, error) {
			return p.triggerForceScan(), nil
		})
		done <- info
	})

	select {
	case info := <-done:
		if info != nil && info.IsHealthy && info.Port > 0 {
			p.mu.RLock()
			curPort := p.activePort
			p.mu.RUnlock()
			if curPort == 0 {
				p.updateUpstream(*info)
			}
		}
	case <-scanCtx.Done():
	}

	p.mu.RLock()
	port, token, rp = p.activePort, p.activeToken, p.activeProxy
	p.mu.RUnlock()
	if port == 0 {
		if autoMode := p.effectiveAutoLaunchMode(); autoMode != "off" && p.upstreamFailureReason() == inspector.ReasonAntigravityNotRunning {
			mode := autoMode
			safeGo("proxy.tryAutoLaunchUpstream", func() {
				p.tryAutoLaunchUpstream(mode)
			})
		}
	}
	return port, token, rp
}

// triggerBackgroundRescan kicks off a non-blocking singleflight ForceScan when disconnected
// (used by SQLite-backed list reads and status polls so clients recover immediately without
// waiting out exponential backoff, and without triggering auto-launch).
func (p *Proxy) triggerBackgroundRescan() {
	if p.insp == nil {
		return
	}
	p.mu.RLock()
	port := p.activePort
	p.mu.RUnlock()
	if port > 0 {
		return
	}
	safeGo("proxy.backgroundRescan", func() {
		info, _ := p.rescanFlights.do("force", func() (*inspector.InstanceInfo, error) {
			return p.triggerForceScan(), nil
		})
		if info != nil && info.IsHealthy && info.Port > 0 {
			p.mu.RLock()
			curPort := p.activePort
			p.mu.RUnlock()
			if curPort == 0 {
				p.updateUpstream(*info)
			}
		}
	})
}

// triggerBackgroundRescanOnUpstreamError triggers a debounced singleflight ForceScan when a
// proxied request or WebSocket dial encounters a dead/restarted upstream port (for example right
// after a computer-side account switch before the 5s Inspector poll notices the old process exited).
func (p *Proxy) triggerBackgroundRescanOnUpstreamError(failedPort int) {
	if p == nil || p.insp == nil {
		return
	}
	now := time.Now()
	p.upstreamErrRescanMu.Lock()
	if !p.lastUpstreamErrRescanAt.IsZero() && now.Sub(p.lastUpstreamErrRescanAt) < 1500*time.Millisecond {
		p.upstreamErrRescanMu.Unlock()
		return
	}
	p.lastUpstreamErrRescanAt = now
	p.upstreamErrRescanMu.Unlock()

	safeGo("proxy.errorRescan", func() {
		info, _ := p.rescanFlights.do("err-force", func() (*inspector.InstanceInfo, error) {
			if br, ok := p.insp.(inspector.BackoffResetter); ok {
				br.ResetBackoff()
			}
			return p.triggerForceScan(), nil
		})
		if info != nil && info.IsHealthy && info.Port > 0 {
			p.mu.RLock()
			curPort, curToken := p.activePort, p.activeToken
			p.mu.RUnlock()
			if curPort != info.Port || curToken != info.CSRFToken {
				p.updateUpstream(*info)
			}
			return
		}
		if failedPort > 0 {
			p.mu.RLock()
			stillSame := p.activePort == failedPort
			p.mu.RUnlock()
			if stillSame {
				p.updateUpstream(inspector.InstanceInfo{Port: failedPort, IsHealthy: false})
			}
		}
	})
}

// probeUserStatusAfterReconnect retries GetActiveUserStatus briefly after connecting to a new
// language_server instance so transient post-boot OAuth hydration errors do not suppress external
// account-switch detection and account_switched broadcasts.
func (p *Proxy) probeUserStatusAfterReconnect(ctx context.Context, port int, token string) {
	if p == nil || p.shortClient == nil || port <= 0 {
		return
	}
	delays := []time.Duration{
		0,
		250 * time.Millisecond,
		600 * time.Millisecond,
		1200 * time.Millisecond,
		2000 * time.Millisecond,
		2500 * time.Millisecond,
	}
	for _, d := range delays {
		if d > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(d):
			}
		}
		if ctx.Err() != nil {
			return
		}
		p.mu.RLock()
		curPort, curToken := p.activePort, p.activeToken
		p.mu.RUnlock()
		if curPort != port || curToken != token {
			return
		}
		email, _, err := p.GetActiveUserStatus()
		if err == nil && strings.TrimSpace(email) != "" {
			return
		}
	}
}

// SetTestUpstream configures active port and token for testing.
func (p *Proxy) SetTestUpstream(port int, token string) {
	p.updateUpstream(inspector.InstanceInfo{
		Port:      port,
		CSRFToken: token,
		IsHealthy: true,
	})
}

// invalidateUserStatusCache forces the next GetActiveUserStatus call to query upstream.
func (p *Proxy) invalidateUserStatusCache() {
	p.userStatusMu.Lock()
	p.cachedUserAt = time.Time{}
	p.userStatusMu.Unlock()
}

// drainResponseBody consumes up to 4 KiB of a discarded HTTP response body before Close()
// so Go's http.Transport can reuse the underlying HTTP/1.1 keep-alive / HTTP/2 connection
// during error bursts without risking unbounded reads.
func drainResponseBody(r io.Reader) {
	if r != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r, 4096))
	}
}

// GetActiveUserStatus queries the running Antigravity instance for the currently logged-in user email and name.
func (p *Proxy) GetActiveUserStatus() (email string, name string, err error) {
	return p.GetActiveUserStatusContext(context.Background())
}

// GetActiveUserStatusContext queries the running Antigravity instance for the currently logged-in
// user email and name, respecting ctx cancellation.
func (p *Proxy) GetActiveUserStatusContext(ctx context.Context) (email string, name string, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return "", "", fmt.Errorf("no active Antigravity upstream")
	}

	p.userStatusMu.RLock()
	if p.cachedUserPort == port && p.cachedUserEmail != "" && time.Since(p.cachedUserAt) < activeUserStatusTTL {
		email, name = p.cachedUserEmail, p.cachedUserName
		p.userStatusMu.RUnlock()
		return email, name, nil
	}
	p.userStatusMu.RUnlock()

	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetUserStatus")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		return "", "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.shortClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		drainResponseBody(resp.Body)
		return "", "", fmt.Errorf("GetUserStatus returned status %d", resp.StatusCode)
	}

	var data struct {
		UserStatus struct {
			Name     string `json:"name"`
			Email    string `json:"email"`
			UserTier struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"userTier"`
			PlanStatus struct {
				PlanInfo struct {
					PlanName string `json:"planName"`
				} `json:"planInfo"`
			} `json:"planStatus"`
		} `json:"userStatus"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", "", err
	}

	rawTier := strings.TrimSpace(data.UserStatus.UserTier.Name)
	if rawTier == "" {
		rawTier = strings.TrimSpace(data.UserStatus.UserTier.ID)
	}
	if rawTier == "" {
		rawTier = strings.TrimSpace(data.UserStatus.PlanStatus.PlanInfo.PlanName)
	}
	normTier := cockpit.NormalizeSubscriptionTier(rawTier)

	email = strings.TrimSpace(data.UserStatus.Email)
	name = strings.TrimSpace(data.UserStatus.Name)
	if email != "" {
		lower := strings.ToLower(email)
		p.userStatusMu.Lock()
		prevObserved := p.lastObservedAccountEmail
		prevTier := p.lastObservedAccountTier
		suppressExternal := p.ownedAccountSwitchDepth > 0
		emailChanged := prevObserved != "" && prevObserved != lower
		tierChanged := !emailChanged && prevObserved == lower && prevTier != "" && normTier != "" && prevTier != normTier
		p.lastObservedAccountEmail = lower
		if emailChanged {
			p.lastObservedAccountTier = normTier
		} else if normTier != "" {
			p.lastObservedAccountTier = normTier
		}
		p.cachedUserEmail = email
		p.cachedUserName = name
		p.cachedUserPort = port
		p.cachedUserAt = time.Now()
		p.userStatusMu.Unlock()
		if !suppressExternal && (emailChanged || tierChanged) {
			reason := "external_switch"
			if emailChanged {
				slog.Info("[Proxy] Detected external account switch via GetActiveUserStatus", "from", logx.MaskEmail(prevObserved), "to", logx.MaskEmail(lower), "tier", normTier)
			} else {
				reason = "tier_changed"
				slog.Info("[Proxy] Detected account subscription tier change via GetActiveUserStatus", "email", logx.MaskEmail(lower), "fromTier", prevTier, "toTier", normTier)
			}
			p.InvalidateAllAccountCachesWithTier(email, normTier, reason)
			// Re-populate the fresh user email we just retrieved.
			p.userStatusMu.Lock()
			p.cachedUserEmail = email
			p.cachedUserName = name
			p.cachedUserPort = port
			p.cachedUserAt = time.Now()
			p.userStatusMu.Unlock()
		}
	}
	return email, name, nil
}

// IsOwnedAccountSwitchActive reports whether a gateway-initiated account switch is currently in progress.
func (p *Proxy) IsOwnedAccountSwitchActive() bool {
	if p == nil {
		return false
	}
	p.userStatusMu.Lock()
	active := p.ownedAccountSwitchDepth > 0
	p.userStatusMu.Unlock()
	return active
}

// BeginOwnedAccountSwitch suppresses spurious external_switch invalidations while a
// gateway-initiated account switch (SwitchAccount -> ForceScan -> FinalizeAccountSwitch) is active.
func (p *Proxy) BeginOwnedAccountSwitch() func() {
	if p == nil {
		return func() {}
	}
	p.userStatusMu.Lock()
	p.ownedAccountSwitchDepth++
	p.userStatusMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			p.userStatusMu.Lock()
			if p.ownedAccountSwitchDepth > 0 {
				p.ownedAccountSwitchDepth--
			}
			p.userStatusMu.Unlock()
		})
	}
}

// ObserveLiveAccountEmail compares a freshly retrieved live account email against the previously
// observed account email and triggers full account cache invalidation + account_switched broadcast
// if the account changed externally (e.g. inside Antigravity Desktop or Cockpit Tools).
func (p *Proxy) ObserveLiveAccountEmail(email string) {
	p.ObserveLiveAccountStatus(email, "")
}

// ObserveLiveAccountStatus compares a freshly retrieved live account email and optional subscription
// tier against previously observed values, invalidating caches and broadcasting account_switched on
// either an external account switch or a same-email tier change (e.g. Pro -> Free).
func (p *Proxy) ObserveLiveAccountStatus(email, tier string) {
	trimmed := strings.TrimSpace(email)
	if p == nil || trimmed == "" {
		return
	}
	lower := strings.ToLower(trimmed)
	normTier := cockpit.NormalizeSubscriptionTier(tier)
	p.userStatusMu.Lock()
	prev := p.lastObservedAccountEmail
	prevTier := p.lastObservedAccountTier
	suppressExternal := p.ownedAccountSwitchDepth > 0
	emailChanged := prev != "" && prev != lower
	tierChanged := !emailChanged && prev == lower && prevTier != "" && normTier != "" && prevTier != normTier
	p.lastObservedAccountEmail = lower
	if emailChanged {
		p.lastObservedAccountTier = normTier
	} else if normTier != "" {
		p.lastObservedAccountTier = normTier
	}
	p.userStatusMu.Unlock()
	if !suppressExternal && (emailChanged || tierChanged) {
		reason := "external_switch"
		if emailChanged {
			slog.Info("[Proxy] Detected external account switch", "from", logx.MaskEmail(prev), "to", logx.MaskEmail(lower), "tier", normTier)
		} else {
			reason = "tier_changed"
			slog.Info("[Proxy] Detected account subscription tier change", "email", logx.MaskEmail(lower), "fromTier", prevTier, "toTier", normTier)
		}
		p.InvalidateAllAccountCachesWithTier(trimmed, normTier, reason)
	}
}

// InvalidateAllAccountCaches atomically bumps AccountEpoch, clears all account/quota/auth/nux/
// model/desktop caches across the gateway, and broadcasts an account_switched event over
// /gateway/events so Desktop Web, Mobile Web, and iOS synchronize immediately.
func (p *Proxy) InvalidateAllAccountCaches(email, reason string) uint64 {
	return p.InvalidateAllAccountCachesWithTier(email, "", reason)
}

// InvalidateAllAccountCachesWithTier behaves like InvalidateAllAccountCaches while preserving
// the newly observed normalized subscription tier (when known) for subsequent tier-change checks.
func (p *Proxy) InvalidateAllAccountCachesWithTier(email, tier, reason string) uint64 {
	epoch := cockpit.BumpAccountEpoch()
	cockpit.InvalidateQuotaCache()
	liveModels.invalidate()
	ClearDesktopStaticCache()
	if p == nil {
		return epoch
	}
	invalidateAdminControlsCache(p)
	p.builtinPrimaryRejected.Store(false)
	p.cancelPendingPermissionRestore()
	p.invalidateDesktopRPCCaches()
	normTier := cockpit.NormalizeSubscriptionTier(tier)
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	if trimmed := strings.TrimSpace(email); trimmed != "" {
		lower := strings.ToLower(trimmed)
		if p.lastObservedAccountEmail != lower {
			p.lastObservedAccountEmail = lower
			p.lastObservedAccountTier = normTier
		} else if normTier != "" {
			p.lastObservedAccountTier = normTier
		}
	} else if normTier != "" {
		p.lastObservedAccountTier = normTier
	}
	p.userStatusMu.Unlock()
	p.warmLiveModels()
	p.summariesHub.OnAccountSwitched(p)
	p.invalidateProjectsCache()
	p.invalidateAllTrajectories()
	p.BroadcastAccountSwitched(email, epoch, reason)
	return epoch
}

const modelTierRecheckCooldown = 15 * time.Second

// TriggerModelAndTierRecheck asynchronously re-queries GetUserStatus and GetAvailableModels
// (rate-limited to once per modelTierRecheckCooldown) when an upstream send or trajectory turn
// reports a model-unavailable/subscription-gate error. This catches same-email Pro -> Free
// downgrades or vendor model removals immediately without waiting for the 5-minute model cache TTL.
func (p *Proxy) TriggerModelAndTierRecheck(reason string) {
	if p == nil {
		return
	}
	if port, _ := p.ActiveUpstream(); port == 0 {
		return
	}
	now := time.Now()
	p.userStatusMu.Lock()
	if !p.lastModelTierRecheckAt.IsZero() && now.Sub(p.lastModelTierRecheckAt) < modelTierRecheckCooldown {
		p.userStatusMu.Unlock()
		return
	}
	p.lastModelTierRecheckAt = now
	p.cachedUserAt = time.Time{}
	p.userStatusMu.Unlock()

	safeGo("proxy.recheckModelAndTier", func() {
		ctx, cancel := context.WithTimeout(context.Background(), liveModelsTimeout+2*time.Second)
		defer cancel()

		beforeEpoch := cockpit.CurrentAccountEpoch()
		beforeSig := liveModels.selectableOptionSignature(p.IsCLIUpstream())

		email, _, _ := p.GetActiveUserStatusContext(ctx)
		if cockpit.CurrentAccountEpoch() != beforeEpoch {
			// GetActiveUserStatusContext already detected an email or tier change, invalidated
			// liveModels, and broadcast account_switched. Force-complete model refresh now.
			_ = p.syncLiveModels(ctx, true, 0)
			return
		}

		if err := p.syncLiveModels(ctx, true, 0); err != nil {
			return
		}
		afterSig := liveModels.selectableOptionSignature(p.IsCLIUpstream())
		if beforeSig != "" && afterSig != "" && beforeSig != afterSig {
			slog.Info("[Proxy] Live selectable model catalog changed after model error recheck",
				"reason", reason, "email", logx.MaskEmail(email))
			p.invalidateAllTrajectories()
			p.BroadcastAccountSwitched(email, cockpit.BumpAccountEpoch(), "models_changed")
		}
	})
}

// FinalizeAccountSwitch runs after an explicit or automatic account switch: it invalidates all
// gateway/cockpit/desktop caches, refreshes the new account's live models, optionally restores
// the pre-switch global permission preset (respecting host DisableTurbo and new-account
// AdminControls), and pushes an account_switched event to all connected clients.
func (p *Proxy) FinalizeAccountSwitch(ctx context.Context, fallbackIdentifier, reason string, preservePermissionMode ...string) (string, uint64) {
	if p == nil {
		epoch := cockpit.BumpAccountEpoch()
		cockpit.InvalidateQuotaCache()
		ClearDesktopStaticCache()
		return strings.TrimSpace(fallbackIdentifier), epoch
	}
	// Mark this switch as gateway-owned and clear the prior observed email BEFORE bumping epoch
	// so GetActiveUserStatus() / concurrent updateUpstream probes never misclassify our own switch
	// as an external_switch (which would double-bump accountEpoch and cancel permission restore).
	doneOwned := p.BeginOwnedAccountSwitch()
	defer doneOwned()
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	p.lastObservedAccountEmail = ""
	p.lastObservedAccountTier = ""
	p.userStatusMu.Unlock()

	epoch := cockpit.BumpAccountEpoch()
	cockpit.InvalidateQuotaCache()
	ClearDesktopStaticCache()
	invalidateAdminControlsCache(p)
	p.builtinPrimaryRejected.Store(false)
	p.cancelPendingPermissionRestore()
	startPermGen := p.currentPermissionMutationGen()
	p.RefreshLiveModelsAfterSwitch(ctx)
	resolvedEmail := strings.TrimSpace(fallbackIdentifier)
	liveResolved := false
	if liveEmail, _, err := p.GetActiveUserStatus(); err == nil && strings.TrimSpace(liveEmail) != "" {
		resolvedEmail = strings.TrimSpace(liveEmail)
		liveResolved = true
	}
	p.userStatusMu.Lock()
	// Never store a raw Cockpit account UUID into lastObservedAccountEmail when live lookup failed;
	// leaving it empty allows the first post-boot GetActiveUserStatus() to record the new email
	// without firing a false external_switch that cancels delayed permission verification.
	if liveResolved || strings.Contains(resolvedEmail, "@") {
		p.lastObservedAccountEmail = strings.ToLower(resolvedEmail)
	}
	p.userStatusMu.Unlock()
	p.summariesHub.OnAccountSwitched(p)
	p.invalidateProjectsCache()
	p.invalidateAllTrajectories()
	if len(preservePermissionMode) > 0 {
		if wantedMode := normalizeCascadePermissionMode(preservePermissionMode[0]); wantedMode != "" {
			if shouldVerify := p.restoreGlobalPermissionAfterSwitch(ctx, wantedMode, epoch, startPermGen, reason); shouldVerify {
				p.schedulePermissionRestoreVerification(wantedMode, epoch, startPermGen, reason)
			}
		}
	}
	p.BroadcastAccountSwitched(resolvedEmail, epoch, reason)
	return resolvedEmail, epoch
}

// SyncSiblingAccountSwitch synchronizes a sibling proxy (such as the local CLI proxy in -dual mode)
// after an account switch finalized on the primary proxy, clearing per-proxy caches and broadcasting
// account_switched with the exact same AccountEpoch without double-bumping the global epoch.
func (p *Proxy) SyncSiblingAccountSwitch(ctx context.Context, email string, epoch uint64, reason string) {
	if p == nil {
		return
	}
	doneOwned := p.BeginOwnedAccountSwitch()
	defer doneOwned()
	invalidateAdminControlsCache(p)
	p.builtinPrimaryRejected.Store(false)
	p.cancelPendingPermissionRestore()
	p.invalidateDesktopRPCCaches()
	trimmed := strings.TrimSpace(email)
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	p.lastObservedAccountTier = ""
	if strings.Contains(trimmed, "@") {
		p.lastObservedAccountEmail = strings.ToLower(trimmed)
	} else {
		p.lastObservedAccountEmail = ""
	}
	p.userStatusMu.Unlock()
	if port, _ := p.ActiveUpstream(); port > 0 {
		p.RefreshLiveModelsAfterSwitch(ctx)
	}
	p.summariesHub.OnAccountSwitched(p)
	p.invalidateProjectsCache()
	p.invalidateAllTrajectories()
	p.BroadcastAccountSwitched(trimmed, epoch, reason)
}

// NewProxy creates a new reverse proxy backed by the inspector.
var fileTypeNormalizeLimitBytes int64 = 16 * 1024 * 1024

// scheduleUpstreamHubTransition serializes reactive hub connect/disconnect notifications with a
// monotonic generation guard so a stale disconnect goroutine can never tear down a newer upstream.
// If a disconnect or process change is coalesced before running, hubPendingForceRestart ensures the
// next connect forces full teardown + restart even when the new upstream reuses the same port.
func (p *Proxy) scheduleUpstreamHubTransition(port int, ensureStarted bool, forceRestart bool) {
	if port == 0 || forceRestart {
		p.hubPendingForceRestart.Store(true)
	}
	gen := p.hubTransitionGen.Add(1)
	safeGo("proxy.upstreamHubTransition", func() {
		p.hubTransitionMu.Lock()
		defer p.hubTransitionMu.Unlock()
		if p.hubTransitionGen.Load() != gen {
			return
		}
		force := forceRestart || p.hubPendingForceRestart.Swap(false)
		p.agentStateHub.OnUpstreamChanged(p, port, force)
		p.summariesHub.OnUpstreamChanged(p, port, force)
		if ensureStarted && port > 0 {
			p.summariesHub.EnsureStarted(p, port)
		}
	})
}

// sanitizeUpstreamProxyHeaders strips Multigravity-private, gateway-auth, and external
// relay/CDN forwarding headers before ReverseProxy forwards a request to the local
// Antigravity language_server, and normalizes Origin/Referer to the loopback upstream.
func sanitizeUpstreamProxyHeaders(req *http.Request, upstreamOrigin string) {
	if req == nil || req.Header == nil {
		return
	}
	for k := range req.Header {
		lk := strings.ToLower(k)
		switch {
		case lk == "authorization",
			lk == "proxy-authorization",
			lk == "x-device-token",
			lk == "x-auth-token",
			lk == "x-admin-token",
			lk == "x-model",
			lk == "x-client-message-id",
			lk == "idempotency-key",
			lk == "x-cascade-id",
			lk == "x-file-name",
			lk == "x-widget-lite",
			lk == "x-exclude-archived",
			lk == "x-ui-lang",
			lk == "x-accept-language-override",
			lk == "x-forwarded-for",
			lk == "x-forwarded-host",
			lk == "x-forwarded-proto",
			lk == "x-forwarded-port",
			lk == "x-real-ip",
			lk == "forwarded",
			lk == "true-client-ip",
			lk == "cdn-loop",
			strings.HasPrefix(lk, "x-mgy-"),
			strings.HasPrefix(lk, "x-gateway-"),
			strings.HasPrefix(lk, "x-relay-"),
			strings.HasPrefix(lk, "x-hub-"),
			strings.HasPrefix(lk, "cf-"),
			(strings.HasPrefix(lk, "x-antigravity-") && lk != "x-antigravity-csrf-token"):
			delete(req.Header, k)
		}
	}
	// Explicitly set nil so net/http/httputil.ReverseProxy does not re-inject
	// X-Forwarded-For after Director returns.
	req.Header["X-Forwarded-For"] = nil

	if ua := strings.ToLower(req.Header.Get("User-Agent")); strings.Contains(ua, "multigravity") ||
		strings.Contains(ua, "cfnetwork") || strings.Contains(ua, "okhttp") {
		// Suppress mobile/Multigravity client User-Agent without triggering Go's default Go-http-client UA.
		req.Header.Set("User-Agent", "")
	}

	// Strip gateway-scoped cookies (agy_* / mgy_*) while preserving native cookies such as csrfToken.
	if cookies := req.Cookies(); len(cookies) > 0 {
		req.Header.Del("Cookie")
		for _, c := range cookies {
			lowerName := strings.ToLower(strings.TrimSpace(c.Name))
			if strings.HasPrefix(lowerName, "agy_") || strings.HasPrefix(lowerName, "mgy_") {
				continue
			}
			req.AddCookie(c)
		}
	}

	if upstreamOrigin != "" {
		if req.Header.Get("Origin") != "" {
			req.Header.Set("Origin", upstreamOrigin)
		}
		if req.Header.Get("Referer") != "" {
			path := "/"
			if req.URL != nil && req.URL.Path != "" {
				path = req.URL.Path
			}
			req.Header.Set("Referer", upstreamOrigin+path)
		}
	}
}

func (p *Proxy) updateUpstream(info inspector.InstanceInfo) {
	if !info.IsHealthy || info.Port <= 0 {
		p.mu.Lock()
		wasConnected := p.activePort != 0
		prevWarmCancel := p.modelsWarmCancel
		p.modelsWarmCancel = nil
		p.activeProxy = nil
		p.activePort = 0
		p.activeScheme = ""
		p.activeToken = ""
		p.activeIsCLI = false
		p.mu.Unlock()
		if prevWarmCancel != nil {
			prevWarmCancel()
		}
		if p.transport != nil {
			p.transport.CloseIdleConnections()
		}
		p.invalidateDesktopRPCCaches()
		if wasConnected {
			p.invalidateAllTrajectories()
			p.invalidateProjectsCache()
			p.invalidateDesktopRemoteUpdateCache()
			p.scheduleUpstreamHubTransition(0, false, true)
		}
		return
	}

	if info.AppDataDir != "" {
		cleanedDir := filepath.Clean(strings.TrimSpace(info.AppDataDir))
		p.mu.Lock()
		p.activeDataDir = cleanedDir
		scope := p.dataDirScope
		p.mu.Unlock()
		if scope == inspector.ScopeAny {
			setActiveAntigravityDataDir(cleanedDir)
		}
	}
	p.invalidateDesktopRemoteUpdateCache()

	p.mu.Lock()

	scheme := info.UpstreamScheme()
	targetURL, _ := url.Parse(fmt.Sprintf("%s://127.0.0.1:%d", scheme, info.Port))
	rp := httputil.NewSingleHostReverseProxy(targetURL)
	if p.transport != nil {
		rp.Transport = p.transport
	} else if p.mediumClient != nil && p.mediumClient.Transport != nil {
		rp.Transport = p.mediumClient.Transport
	}
	token := info.CSRFToken
	port := info.Port

	rp.FlushInterval = -1 // Flush immediately to deliver streaming responses without buffering
	rp.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, err error) {
		if errors.Is(err, context.Canceled) || errors.Is(req.Context().Err(), context.Canceled) {
			// Client disconnected or canceled the request (e.g. page navigation or switching tabs)
			return
		}
		slog.Warn(fmt.Sprintf("[Proxy] Upstream proxy error for %s %s", req.Method, req.URL.Path), "err", err)
		p.triggerBackgroundRescanOnUpstreamError(port)
		rw.Header().Set(HeaderMgyError, ErrCodeUpstreamProxyError)
		rw.WriteHeader(http.StatusBadGateway)
	}

	originalDirector := rp.Director
	upstreamOrigin := fmt.Sprintf("%s://127.0.0.1:%d", scheme, port)

	rp.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = fmt.Sprintf("127.0.0.1:%d", port)
		// Preserve resolved UI language (including mgy_lang cookie) before stripping gateway cookies.
		withResolvedDesktopLang(req, ResolveDesktopLang(req))
		sanitizeUpstreamProxyHeaders(req, upstreamOrigin)
		req.Header.Set("x-codeium-csrf-token", token)
		if req.Header.Get("Connect-Protocol-Version") == "" {
			req.Header.Set("Connect-Protocol-Version", "1")
		}
		// Ask upstream not to compress (best-effort; HTTP/2 may ignore this)
		req.Header.Del("Accept-Encoding")
	}

	// Decompress gzip responses from upstream so browsers can parse JSON directly.
	// The Antigravity language_server (HTTP/2) may compress regardless of Accept-Encoding.
	rp.ModifyResponse = func(resp *http.Response) error {
		if resp.Request != nil && resp.Request.URL != nil {
			path := resp.Request.URL.Path

			needsModification := resp.StatusCode == http.StatusOK &&
				(strings.HasSuffix(path, "/ReadDir") || strings.HasSuffix(path, "/StatUri") ||
					strings.HasSuffix(path, "/GetFileDetails") || strings.HasSuffix(path, "/FindFiles"))

			if resp.StatusCode == http.StatusOK && isL10nRPCPath(path) &&
				strings.Contains(resp.Header.Get("Content-Type"), "json") {
				if err := localizeRPCResponse(resp); err != nil {
					return err
				}
			}

			if needsModification {
				maxFileTypeNormalizeBytes := fileTypeNormalizeLimitBytes
				if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
					gzReader, err := GetGzipReader(resp.Body)
					if err != nil {
						return err
					}
					resp.Body = &pooledGzipReadCloser{gz: gzReader, body: resp.Body}
					resp.Header.Del("Content-Encoding")
					resp.Header.Del("Content-Length")
					resp.ContentLength = -1
				}

				buf := GetHugeBuffer()
				_, readErr := buf.ReadFrom(io.LimitReader(resp.Body, maxFileTypeNormalizeBytes+1))
				if readErr != nil {
					PutHugeBuffer(buf)
					return readErr
				}
				if int64(buf.Len()) > maxFileTypeNormalizeBytes {
					// Exceeds 16 MiB normalize cap: stream already-read prefix + remaining body without unbounded buffering.
					prefix := make([]byte, buf.Len())
					copy(prefix, buf.Bytes())
					PutHugeBuffer(buf)
					origBody := resp.Body
					resp.Header.Del("Content-Length")
					resp.ContentLength = -1
					resp.Body = struct {
						io.Reader
						io.Closer
					}{
						Reader: io.MultiReader(bytes.NewReader(prefix), origBody),
						Closer: origBody,
					}
				} else {
					raw := make([]byte, buf.Len())
					copy(raw, buf.Bytes())
					PutHugeBuffer(buf)
					_ = resp.Body.Close()
					norm := normalizeFileTypes(raw)
					resp.Body = io.NopCloser(bytes.NewReader(norm))
					resp.ContentLength = int64(len(norm))
					resp.Header.Set("Content-Length", strconv.Itoa(len(norm)))
				}
			}
		}
		if resp.StatusCode >= 400 {
			peekAndAnnotateUpstreamError(resp)
		}
		return nil
	}

	prevPort, prevScheme, prevToken := p.activePort, p.activeScheme, p.activeToken
	wasEverConnected := p.lastConnectedPort != 0
	sameProcessInstance := p.lastConnectedPort == port &&
		inspector.NormalizeScheme(p.lastConnectedScheme) == scheme &&
		p.lastConnectedToken == token &&
		(info.PID == 0 || p.lastConnectedPID == 0 || p.lastConnectedPID == info.PID)
	upstreamSwitched := prevPort != 0 && (prevPort != port || inspector.NormalizeScheme(prevScheme) != scheme || prevToken != token)
	reconnectedNewInstance := wasEverConnected && !sameProcessInstance
	endpointChanged := prevPort != port || inspector.NormalizeScheme(prevScheme) != scheme || prevToken != token

	p.activeProxy = rp
	p.activePort = port
	p.activeScheme = scheme
	p.activeToken = token
	p.activeIsCLI = info.IsCLI || inspector.IsAntigravityCLIDataDir(info.AppDataDir)
	p.lastConnectedPID = info.PID
	p.lastConnectedPort = port
	p.lastConnectedScheme = scheme
	p.lastConnectedToken = token
	var (
		prevWarmCancel context.CancelFunc
		warmCtx        context.Context
	)
	if upstreamSwitched || !sameProcessInstance {
		prevWarmCancel = p.modelsWarmCancel
		var warmCancel context.CancelFunc
		warmCtx, warmCancel = context.WithCancel(context.Background())
		p.modelsWarmCancel = warmCancel
	}
	p.mu.Unlock()

	if prevWarmCancel != nil {
		prevWarmCancel()
	}
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	p.userStatusMu.Unlock()
	if endpointChanged || !sameProcessInstance {
		p.invalidateDesktopRPCCaches()
	}
	p.invalidateAllTrajectories()
	p.invalidateProjectsCache()
	p.onUpstreamConnectedResetLaunch()
	if upstreamSwitched || !sameProcessInstance {
		p.builtinPrimaryRejected.Store(false)
		gen := liveModels.invalidate()
		if p.mediumClient != nil {
			safeGo("proxy.ensureLiveModels", func() {
				p.ensureLiveModelsForGen(warmCtx, gen)
			})
		}
		if upstreamSwitched || reconnectedNewInstance {
			if p.transport != nil {
				p.transport.CloseIdleConnections()
			}
			ClearDesktopStaticCache()
			cockpit.InvalidateQuotaCache()
			if p.shortClient != nil {
				probePort, probeToken := port, token
				safeGo("proxy.refreshUserStatus", func() {
					p.probeUserStatusAfterReconnect(warmCtx, probePort, probeToken)
				})
			}
		}
	}
	if endpointChanged || !sameProcessInstance {
		p.events.requestCheck()
		p.scheduleUpstreamHubTransition(port, true, !sameProcessInstance)
	}
	if verboseRPC {
		slog.Info(fmt.Sprintf("[Proxy] Updated upstream proxy to %s://127.0.0.1:%d", scheme, port))
	}

	// 升级自检：读取这个实例的二进制方法清单，判断哪些功能可用（后台执行，不阻塞切换）
	if !sameProcessInstance {
		compatGen := p.compat.beginRefresh(upstreamSwitched || reconnectedNewInstance)
		safeGo("proxy.refreshCompatibility", func() {
			p.refreshCompatibilityForGen(info, compatGen)
		})
	}

	// Only reset eager historical trajectory sync state & desktop bundle cache when connecting
	// to a genuinely new language_server instance. Reconnecting to the exact same PID+Port+CSRFToken
	// after a transient timeout must NOT re-blast 200 LoadTrajectory RPCs into an overloaded server.
	if !sameProcessInstance {
		p.resetHistoricalSyncStateIfActive(port, token)
	}
	if port > 0 && p.shortClient != nil && (!sameProcessInstance || !hasSyncedHistoricalTrajectories(port, token)) {
		if p.IsActiveUpstream(port, token) {
			prt, tok := port, token
			safeGo("proxy.syncHistoricalTrajectories", func() {
				_ = p.syncHistoricalTrajectories(prt, tok, true)
			})
		}
	}

	if !sameProcessInstance {
		ClearDesktopStaticCache()
		if port > 0 && p.mediumClient != nil {
			prt, tok := port, token
			safeGo("proxy.warmupDesktopStatic", func() {
				p.WarmupDesktopStatic(prt, tok)
			})
		}
	}
}

// ServeHTTP handles incoming HTTP requests.
