package cockpit

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
)

var (
	schedulerMutex sync.Mutex
	isSelfHealing  bool
	backoffUntil   time.Time
	appStartupWait = 30 * time.Second
)

// ResetAutoRefreshCooldown clears any active failure backoff cooldown.
func ResetAutoRefreshCooldown() {
	schedulerMutex.Lock()
	backoffUntil = time.Time{}
	schedulerMutex.Unlock()
}

// FormatCockpitAlert formats a Cockpit Tools offline or timeout alert in lang ("zh", "zh-Hant", "en", "ja").
func FormatCockpitAlert(lang string, port int, timedOut bool) (title, body string) {
	resolved := i18n.ResolveLang(lang)
	if timedOut {
		return i18n.T4For(resolved,
				"⚠️ 座舱助手响应超时",
				"⚠️ 座艙助手回應逾時",
				"⚠️ Cockpit Tools Timed Out",
				"⚠️ Cockpit Tools 応答タイムアウト",
			),
			i18n.Sprintf4For(resolved,
				"Cockpit Tools (127.0.0.1:%d) 连续响应超时，账号配额自动刷新已暂停。",
				"Cockpit Tools (127.0.0.1:%d) 連續回應逾時，帳號額度自動重新整理已暫停。",
				"Cockpit Tools (127.0.0.1:%d) repeatedly timed out; quota auto-refresh paused.",
				"Cockpit Tools (127.0.0.1:%d) の応答が連続でタイムアウトしました。自動更新を一時停止しました。",
				port,
			)
	}
	return i18n.T4For(resolved,
			"⚠️ 座舱助手未能启动",
			"⚠️ 座艙助手未能啟動",
			"⚠️ Cockpit Tools Offline",
			"⚠️ Cockpit Tools 起動失敗",
		),
		i18n.Sprintf4For(resolved,
			"Cockpit Tools 自动拉起 2 轮后仍无法连接 (127.0.0.1:%d)，账号配额自动刷新已暂停。",
			"Cockpit Tools 自動啟動 2 輪後仍無法連線 (127.0.0.1:%d)，帳號額度自動重新整理已暫停。",
			"Cockpit Tools could not be reached after 2 relaunch attempts (127.0.0.1:%d); auto-refresh paused.",
			"Cockpit Tools に2回再起動を試みましたが接続できません (127.0.0.1:%d)。自動更新を一時停止しました。",
			port,
		)
}

// StartQuotaAutoRefresher starts a background goroutine that checks whether Cockpit quota cache is stale
// and triggers Cockpit quota refresh dynamically based on actual data age.
// If refresh fails due to Cockpit Tools being down, it automatically attempts to launch the app,
// waits 30 seconds, probes again (up to 2 rounds), and sends an alert via alertFns if still unreachable.
func StartQuotaAutoRefresher(ctx context.Context, defaultInterval time.Duration, alertFns ...func(title, body string)) {
	var statusFn func(port int, timedOut bool)
	if len(alertFns) > 0 && alertFns[0] != nil {
		cb := alertFns[0]
		statusFn = func(port int, timedOut bool) {
			title, body := FormatCockpitAlert(i18n.GetLang(), port, timedOut)
			cb(title, body)
		}
	}
	StartQuotaAutoRefresherLocalized(ctx, defaultInterval, statusFn)
}

// StartQuotaAutoRefresherLocalized is like StartQuotaAutoRefresher, but delivers structured
// (port, timedOut) parameters so callers can localize push alerts per target device language.
func StartQuotaAutoRefresherLocalized(ctx context.Context, defaultInterval time.Duration, alertCallback func(port int, timedOut bool)) {
	if defaultInterval <= 0 {
		defaultInterval = 10 * time.Minute
	}

	go func() {
		checkAndRefresh := func() {
			schedulerMutex.Lock()
			if isSelfHealing {
				schedulerMutex.Unlock()
				return
			}
			if time.Now().Before(backoffUntil) {
				schedulerMutex.Unlock()
				return
			}
			schedulerMutex.Unlock()

			targetInterval := GetAutoRefreshInterval(defaultInterval)
			quotas, err := GetQuotas()

			var lastUpdated time.Time
			if err == nil && quotas != nil && quotas.UpdatedAt > 0 {
				lastUpdated = time.UnixMilli(quotas.UpdatedAt)
			}

			now := time.Now()
			isExpired := lastUpdated.IsZero() || now.Sub(lastUpdated) >= targetInterval
			if !isExpired {
				return
			}

			cfg, err := getCockpitConfig()
			if err != nil {
				// Config not available (headless/NAS): run native quota fetch directly
				if fErr := FetchAllRemoteQuotas(); fErr == nil {
					InvalidateQuotaCache()
					schedulerMutex.Lock()
					backoffUntil = time.Time{}
					schedulerMutex.Unlock()
					return
				}
				schedulerMutex.Lock()
				backoffUntil = time.Now().Add(targetInterval)
				schedulerMutex.Unlock()
				return
			}
			if cfg.ReportToken == "" || cfg.ReportToken == "change-this-token" || !cfg.ReportEnabled {
				// Report disabled in config; fall back to direct native quota fetch
				if fErr := FetchAllRemoteQuotas(); fErr == nil {
					InvalidateQuotaCache()
					schedulerMutex.Lock()
					backoffUntil = time.Time{}
					schedulerMutex.Unlock()
					return
				}
				schedulerMutex.Lock()
				backoffUntil = time.Now().Add(targetInterval)
				schedulerMutex.Unlock()
				return
			}

			activePort, portErr := ResolveActiveReportPort(cfg.ReportToken, cfg.ReportPort)
			if portErr != nil && cfg.ReportPort > 0 {
				activePort = cfg.ReportPort
			}

			// First check reachability and execute report query
			var queryErr error
			if activePort <= 0 || !IsCockpitListening(activePort, 2*time.Second) {
				// Cockpit Tools desktop process not listening (e.g. headless Linux or desktop app not running)
				// Try direct native quota fetch
				if fErr := FetchAllRemoteQuotas(); fErr == nil {
					InvalidateQuotaCache()
					schedulerMutex.Lock()
					backoffUntil = time.Time{}
					schedulerMutex.Unlock()
					return
				}
				queryErr = fmt.Errorf("port %d not listening (connection refused)", activePort)
			} else {
				queryErr = QueryReport(activePort, cfg.ReportToken)
			}

			if queryErr == nil {
				schedulerMutex.Lock()
				backoffUntil = time.Time{}
				schedulerMutex.Unlock()
				return
			}

			// Direct native quota fetch fallback before entering GUI self-healing relaunch
			// (uses in-process Transport proxy fallback without mutating host-wide OS networksetup)
			if fErr := FetchAllRemoteQuotas(); fErr == nil {
				InvalidateQuotaCache()
				slog.Info("[Cockpit] Direct native quota fetch succeeded after Cockpit Tools query failure", "queryErr", queryErr)
				schedulerMutex.Lock()
				backoffUntil = time.Time{}
				schedulerMutex.Unlock()
				return
			}

			// On Linux / headless systems, Cockpit desktop app does not exist; skip GUI relaunch
			if runtime.GOOS == "linux" {
				schedulerMutex.Lock()
				backoffUntil = time.Now().Add(targetInterval)
				schedulerMutex.Unlock()
				return
			}

			// Enter self-healing mode
			schedulerMutex.Lock()
			isSelfHealing = true
			schedulerMutex.Unlock()

			defer func() {
				schedulerMutex.Lock()
				isSelfHealing = false
				schedulerMutex.Unlock()
			}()

			for round := 1; round <= 2; round++ {
				slog.Warn(fmt.Sprintf("[Cockpit] ⚠️ Cockpit query error: %v. Attempting auto-launch Cockpit Tools app (Round %d/2)...", queryErr, round))

				if launchErr := LaunchCockpitApp(); launchErr != nil {
					slog.Warn(fmt.Sprintf("[Cockpit] LaunchCockpitApp (Round %d/2) error", round), "err", launchErr)
				} else {
					slog.Info("[Cockpit] 🚀 Cockpit Tools app launch signal sent")
				}

				slog.Info(fmt.Sprintf("[Cockpit] Waiting %v for Cockpit Tools to initialize (Round %d/2)...", appStartupWait, round))
				select {
				case <-ctx.Done():
					slog.Info("[Cockpit] Auto refresher cancelled during self-healing wait")
					return
				case <-time.After(appStartupWait):
				}

				// Re-resolve active report port after app launch in case port changed
				activePort, _ = ResolveActiveReportPort(cfg.ReportToken, cfg.ReportPort)
				if activePort <= 0 {
					activePort = cfg.ReportPort
				}

				slog.Info(fmt.Sprintf("[Cockpit] Probing Cockpit Tools port %d after Round %d launch...", activePort, round))
				if !IsCockpitListening(activePort, 3*time.Second) {
					queryErr = fmt.Errorf("port %d not listening", activePort)
				} else {
					queryErr = QueryReport(activePort, cfg.ReportToken)
				}

				if queryErr == nil {
					slog.Info(fmt.Sprintf("[Cockpit] ✅ Cockpit Tools recovered and quota refreshed successfully on Round %d!", round))
					schedulerMutex.Lock()
					backoffUntil = time.Time{}
					schedulerMutex.Unlock()
					return
				}
				slog.Warn(fmt.Sprintf("[Cockpit] Round %d re-probe failed", round), "err", queryErr)
			}

			// Both rounds failed: attempt direct native quota fetch one last time before alerting
			if fErr := FetchAllRemoteQuotas(); fErr == nil {
				InvalidateQuotaCache()
				slog.Info("[Cockpit] Direct native quota fetch succeeded as last resort; skipping error alert")
				schedulerMutex.Lock()
				backoffUntil = time.Time{}
				schedulerMutex.Unlock()
				return
			}

			// Both rounds failed and direct quota fetch also failed: notify via push alert and enter backoff cooldown
			slog.Error("[Cockpit] ❌ Cockpit Tools failed to recover after 2 launch rounds", "err", queryErr)
			if alertCallback != nil {
				timedOut := IsCockpitListening(activePort, 2*time.Second)
				alertCallback(activePort, timedOut)
			}

			schedulerMutex.Lock()
			backoffUntil = time.Now().Add(targetInterval)
			schedulerMutex.Unlock()
			slog.Info(fmt.Sprintf("[Cockpit] Entering %v cooldown before next auto-refresh attempt to prevent log flooding", targetInterval))
		}

		// Initial check on startup
		checkAndRefresh()

		// Heartbeat check every 15 seconds
		heartbeatTicker := time.NewTicker(15 * time.Second)
		defer heartbeatTicker.Stop()

		for {
			select {
			case <-ctx.Done():
				slog.Info("[Cockpit] Auto refresher stopped")
				return
			case <-heartbeatTicker.C:
				checkAndRefresh()
			}
		}
	}()
}

