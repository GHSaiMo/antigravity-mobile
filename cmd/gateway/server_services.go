package main

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
)

func alignGatewayAccountBackend(headless bool) {
	hubCfg := struct{ Headless bool }{Headless: headless}
	// Align Cockpit configuration to prevent switch failures (APP_PATH_NOT_FOUND).
	// Backup account quotas are intentionally NOT polled in the background by mgy:
	// - Active account always reads directly from the local Antigravity Language Server.
	// - Backup accounts refresh only on-demand via Cockpit Tools (lazy on quota-sheet open
	//   with 10-minute cooldown, or explicit manual refresh), while Cockpit Tools' own
	//   auto_refresh_minutes remains completely under user control (recommended: -1).
	if !hubCfg.Headless && !config.StrictAntigravityDataDirEnabled() {
		backendStatus := cockpit.GetAccountBackendStatus()
		switch backendStatus.ActiveKind {
		case cockpit.BackendPowerTools:
			slog.Info("[AccountBackend] Active multi-account backend: Power Tools", "mode", backendStatus.Mode)
		case cockpit.BackendCockpit:
			if backendStatus.PowerToolsInstalled && backendStatus.Mode == cockpit.AccountBackendModeAuto {
				slog.Info("[AccountBackend] Active multi-account backend: Cockpit Tools (Power Tools also detected; set MGY_ACCOUNT_BACKEND=powertools in .env to switch)", "mode", backendStatus.Mode)
			} else {
				slog.Info("[AccountBackend] Active multi-account backend: Cockpit Tools", "mode", backendStatus.Mode)
			}
		default:
			if backendStatus.Mode == cockpit.AccountBackendModeNone {
				slog.Info("[AccountBackend] Multi-account backend disabled (MGY_ACCOUNT_BACKEND=none); using local Antigravity Language Server for active account quota")
			} else if backendStatus.Mode == cockpit.AccountBackendModePowerTools {
				slog.Warn("[AccountBackend] MGY_ACCOUNT_BACKEND=powertools is configured, but no valid Power Tools accounts.json was detected")
			}
		}
		if backendStatus.Mode != cockpit.AccountBackendModeNone && backendStatus.Mode != cockpit.AccountBackendModePowerTools && backendStatus.ActiveKind != cockpit.BackendPowerTools {
			if err := cockpit.EnsureCockpitAntigravityConfig(); err != nil {
				slog.Info("[Cockpit] Note: EnsureCockpitAntigravityConfig", "err", err)
			}
		}
	}
}

type gatewayQuotaGuardianParams struct {
	watcherCtx context.Context
	headless   bool
	notif      *notifier.Notifier
	p          *proxy.Proxy
	cliProxy   *proxy.Proxy
	insp       *inspector.Inspector
	cliInsp    *inspector.Inspector
	getWatcher func() (*notifier.Watcher, *notifier.Watcher)
}

func startGatewayQuotaGuardian(gp gatewayQuotaGuardianParams) *cockpit.QuotaAlerterHandle {
	watcherCtx := gp.watcherCtx
	hubCfg := struct{ Headless bool }{Headless: gp.headless}
	notif := gp.notif
	p := gp.p
	cliProxy := gp.cliProxy
	insp := gp.insp
	cliInsp := gp.cliInsp
	var quotaAlerter *cockpit.QuotaAlerterHandle
	// Multi-bucket quota guardian: 5 buckets low-quota, Gemini Weekly official early bonus-reset, and rapid-drop anomaly alerts.
	// Uses the exact same live quota-panel pipeline (FetchLiveQuota + BuildQuotaResponse) every 30s,
	// skipping non-live Cockpit fallback snapshots so stale disk cache never overwrites live baselines.
	if !hubCfg.Headless && notif != nil && !envDisabled("QUOTA_ALERT_ENABLED") {
		alertCfg := cockpit.QuotaAlertConfigFromEnv()
		alertCfg.StatePath = filepath.Join(config.GetDataDir(), "quota_alert_state.json")
		alertCfg.LiveEmail = func() string {
			email, _, _ := activeQuotaProxy(p, cliProxy).GetActiveUserStatus()
			return email
		}
		alertCfg.FetchQuota = func() (*cockpit.CockpitQuotaResponse, string, error) {
			resp, liveEmail, hasLive, err := fetchQuotaPanelSnapshot(activeQuotaProxy(p, cliProxy), false)
			if err != nil || !hasLive {
				return nil, "", err
			}
			return resp, liveEmail, nil
		}
		alertCfg.Notify = func(a cockpit.QuotaAlert) {
			if err := notif.NotifyQuotaAlertLocalized(a.Level, a.StateKey, a.Title, a.Body, a.Localize); err != nil {
				slog.Warn("[QuotaAlert] push failed", "err", err)
			}
		}
		alertCfg.OnSnapshot = func(q *cockpit.CockpitQuotaResponse, liveEmail string) {
			liveTier := ""
			if q != nil && q.CurrentAccount != nil && strings.EqualFold(q.CurrentAccount.Email, liveEmail) {
				liveTier = q.CurrentAccount.SubscriptionTier
			}
			p.ObserveLiveAccountStatus(liveEmail, liveTier)
			isBusyFn := func() bool {
				w, cw := gp.getWatcher()
				if w != nil {
					if _, idle := w.IdleSince(); !idle {
						return true
					}
				}
				if cw != nil {
					if _, idle := cw.IdleSince(); !idle {
						return true
					}
				}
				return false
			}
			qp := activeQuotaProxy(p, cliProxy)
			cockpit.EvaluateQuotaWarmup(watcherCtx, q, liveEmail, cockpit.QuotaWarmupRuntime{
				IsBusy: isBusyFn,
				IsSwitching: func() bool {
					return p.IsOwnedAccountSwitchActive() || (cliProxy != nil && cliProxy.IsOwnedAccountSwitchActive())
				},
				ExecuteWarmup: func(ctx context.Context, modelID string) (cockpit.QuotaWarmupExecResult, error) {
					if qp == nil {
						return cockpit.QuotaWarmupExecResult{}, cockpit.ErrQuotaWarmupUnavailable
					}
					return qp.RunQuotaWarmup(ctx, modelID)
				},
				RefreshAfter: func(ctx context.Context) {
					cockpit.InvalidateQuotaCache()
					if qp != nil {
						_, _, _, _ = fetchQuotaPanelSnapshot(qp, false)
						qp.BroadcastQuotaChanged(liveEmail, cockpit.CurrentAccountEpoch(), "quota_warmup")
					}
				},
			})
			if config.StrictAntigravityDataDirEnabled() {
				return
			}
			cockpit.EvaluateAutoSwitch(q, liveEmail, cockpit.AutoSwitchRuntime{
				IsBusy: isBusyFn,
				SwitchAccount: func(accountID string) error {
					savedPermMode := p.CaptureGlobalPermissionForSwitch(watcherCtx)
					doneSwitch := p.BeginOwnedAccountSwitch()
					defer doneSwitch()
					if cliProxy != nil {
						doneCLISwitch := cliProxy.BeginOwnedAccountSwitch()
						defer doneCLISwitch()
					}
					if err := cockpit.SwitchAccount(accountID); err != nil {
						return err
					}
					rescanInspectorAfterSwitch(watcherCtx, insp, postSwitchRescanMaxWait, postSwitchRescanInterval)
					switchedEmail, epoch := p.FinalizeAccountSwitch(watcherCtx, accountID, "auto_switch", savedPermMode)
					syncDualCLIProxyAfterSwitch(watcherCtx, cliProxy, cliInsp, switchedEmail, epoch, "auto_switch")
					return nil
				},
				Notify: alertCfg.Notify,
			})
		}
		quotaAlerter = cockpit.StartQuotaAlerter(watcherCtx, alertCfg)
	}
	return quotaAlerter
}
