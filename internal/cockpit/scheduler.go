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

// FormatCockpitAlert formats a Cockpit Tools offline or timeout alert in lang ("zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms").
func FormatCockpitAlert(lang string, port int, timedOut bool) (title, body string) {
	resolved := i18n.ResolveLang(lang)
	if timedOut {
		return i18n.T20For(resolved,
				"⚠️ 座舱助手响应超时",
				"⚠️ 座艙助手回應逾時",
				"⚠️ Cockpit Tools Timed Out",
				"⚠️ Cockpit Tools 応答タイムアウト",
				"⚠️ Cockpit Tools Zaman Aşımı",
				"⚠️ Cockpit Tools hết thời gian phản hồi",
				"⚠️ Cockpit Tools 응답 시간 초과",
				"⚠️ Tempo limite do Cockpit Tools",
				"⚠️ Тайм-аут Cockpit Tools",
				"⚠️ Tiempo agotado en Cockpit Tools",
				"⚠️ Zeitüberschreitung bei Cockpit Tools",
				"⚠️ Délai dépassé pour Cockpit Tools",
				"⚠️ Cockpit Tools Kehabisan Waktu",
				"⚠️ Cockpit Tools หมดเวลาการตอบสนอง",
				"⚠️ Timeout di Cockpit Tools",
				"⚠️ Przekroczono limit czasu Cockpit Tools",
				"⚠️ انتهت مهلة Cockpit Tools",
				"⚠️ Тайм-аут Cockpit Tools",
				"⚠️ תם הזמן הקצוב ל-Cockpit Tools",
				"⚠️ Masa Tamat Cockpit Tools",
			),
			i18n.Sprintf20For(resolved,
				"Cockpit Tools (127.0.0.1:%d) 连续响应超时，账号配额自动刷新已暂停。",
				"Cockpit Tools (127.0.0.1:%d) 連續回應逾時，帳號額度自動重新整理已暫停。",
				"Cockpit Tools (127.0.0.1:%d) repeatedly timed out; quota auto-refresh paused.",
				"Cockpit Tools (127.0.0.1:%d) の応答が連続でタイムアウトしました。自動更新を一時停止しました。",
				"Cockpit Tools (127.0.0.1:%d) art arda zaman aşımına uğradı; kota otomatik yenileme duraklatıldı.",
				"Cockpit Tools (127.0.0.1:%d) liên tục hết thời gian phản hồi; đã tạm dừng tự động làm mới hạn mức.",
				"Cockpit Tools (127.0.0.1:%d) 응답이 연속으로 시간 초과되었습니다. 할당량 자동 새로고침이 일시 중지되었습니다.",
				"Cockpit Tools (127.0.0.1:%d) atingiu o tempo limite repetidamente; a atualização automática de cota foi pausada.",
				"Cockpit Tools (127.0.0.1:%d) многократно превысил время ожидания; автообновление квот приостановлено.",
				"Cockpit Tools (127.0.0.1:%d) agotó el tiempo de espera repetidamente; actualización automática de cuotas en pausa.",
				"Zeitüberschreitung bei Cockpit Tools (127.0.0.1:%d); automatische Kontingentaktualisierung pausiert.",
				"Cockpit Tools (127.0.0.1:%d) n'a pas répondu à temps de façon répétée ; l'actualisation automatique des quotas est en pause.",
				"Cockpit Tools (127.0.0.1:%d) berulang kali kehabisan waktu; pembaruan kuota otomatis dijeda.",
				"Cockpit Tools (127.0.0.1:%d) หมดเวลาตอบสนองซ้ำหลายครั้ง ระบบจึงหยุดรีเฟรชโควตาอัตโนมัติชั่วคราว",
				"Cockpit Tools (127.0.0.1:%d) ha superato ripetutamente il timeout; aggiornamento automatico delle quote in pausa.",
				"Cockpit Tools (127.0.0.1:%d) wielokrotnie przekroczył limit czasu; automatyczne odświeżanie limitów wstrzymane.",
				"انتهت مهلة Cockpit Tools (127.0.0.1:%d) بشكل متكرر؛ تم إيقاف التحديث التلقائي للحصص مؤقتاً.",
				"Cockpit Tools (127.0.0.1:%d) багаторазово перевищив час очікування; автооновлення квот призупинено.",
				"Cockpit Tools (127.0.0.1:%d) חרג מהזמן הקצוב שוב ושוב; רענון המכסות האוטומטי הושהה.",
				"Cockpit Tools (127.0.0.1:%d) berulang kali tamat masa; muat semula kuota automatik dijeda.",
				port,
			)
	}
	return i18n.T20For(resolved,
			"⚠️ 座舱助手未能启动",
			"⚠️ 座艙助手未能啟動",
			"⚠️ Cockpit Tools Offline",
			"⚠️ Cockpit Tools 起動失敗",
			"⚠️ Cockpit Tools Çevrimdışı",
			"⚠️ Cockpit Tools ngoại tuyến",
			"⚠️ Cockpit Tools 오프라인",
			"⚠️ Cockpit Tools offline",
			"⚠️ Cockpit Tools не в сети",
			"⚠️ Cockpit Tools sin conexión",
			"⚠️ Cockpit Tools offline",
			"⚠️ Cockpit Tools hors ligne",
			"⚠️ Cockpit Tools Offline",
			"⚠️ Cockpit Tools ออฟไลน์",
			"⚠️ Cockpit Tools offline",
			"⚠️ Cockpit Tools offline",
			"⚠️ Cockpit Tools غير متصل",
			"⚠️ Cockpit Tools офлайн",
			"⚠️ Cockpit Tools לא מקוון",
			"⚠️ Cockpit Tools Luar Talian",
		),
		i18n.Sprintf20For(resolved,
			"Cockpit Tools 自动拉起 2 轮后仍无法连接 (127.0.0.1:%d)，账号配额自动刷新已暂停。",
			"Cockpit Tools 自動啟動 2 輪後仍無法連線 (127.0.0.1:%d)，帳號額度自動重新整理已暫停。",
			"Cockpit Tools could not be reached after 2 relaunch attempts (127.0.0.1:%d); auto-refresh paused.",
			"Cockpit Tools に2回再起動を試みましたが接続できません (127.0.0.1:%d)。自動更新を一時停止しました。",
			"Cockpit Tools 2 yeniden başlatma denemesinden sonra ulaşılamadı (127.0.0.1:%d); kota otomatik yenileme duraklatıldı.",
			"Không thể kết nối Cockpit Tools sau 2 lần khởi động lại (127.0.0.1:%d); đã tạm dừng tự động làm mới hạn mức.",
			"2회 재시작 후에도 Cockpit Tools에 연결할 수 없습니다 (127.0.0.1:%d). 할당량 자동 새로고침이 일시 중지되었습니다.",
			"Não foi possível conectar ao Cockpit Tools após 2 tentativas (127.0.0.1:%d); a atualização automática de cota foi pausada.",
			"Не удалось подключиться к Cockpit Tools после 2 перезапусков (127.0.0.1:%d); автообновление квот приостановлено.",
			"No se pudo conectar con Cockpit Tools tras 2 reinicios (127.0.0.1:%d); la actualización automática de cuotas está en pausa.",
			"Cockpit Tools war nach 2 Neustartversuchen nicht erreichbar (127.0.0.1:%d); automatische Kontingentaktualisierung pausiert.",
			"Impossible de joindre Cockpit Tools après 2 relances (127.0.0.1:%d) ; l'actualisation automatique est en pause.",
			"Cockpit Tools tidak dapat dijangkau setelah 2 kali peluncuran ulang (127.0.0.1:%d); pembaruan otomatis dijeda.",
			"ไม่สามารถเชื่อมต่อ Cockpit Tools ได้หลังจากเปิดใหม่ 2 ครั้ง (127.0.0.1:%d) ระบบจึงหยุดรีเฟรชอัตโนมัติชั่วคราว",
			"Impossibile raggiungere Cockpit Tools dopo 2 tentativi di riavvio (127.0.0.1:%d); aggiornamento automatico in pausa.",
			"Nie udało się połączyć z Cockpit Tools po 2 próbach ponownego uruchomienia (127.0.0.1:%d); automatyczne odświeżanie wstrzymane.",
			"تعذّر الوصول إلى Cockpit Tools بعد محاولتي إعادة تشغيل (127.0.0.1:%d)؛ تم إيقاف التحديث التلقائي مؤقتاً.",
			"Не вдалося підключитися до Cockpit Tools після 2 спроб перезапуску (127.0.0.1:%d); автооновлення призупинено.",
			"לא ניתן היה להגיע אל Cockpit Tools לאחר 2 ניסיונות הפעלה מחדש (127.0.0.1:%d); הרענון האוטומטי הושהה.",
			"Cockpit Tools tidak dapat dihubungi selepas 2 cubaan lancaran semula (127.0.0.1:%d); muat semula automatik dijeda.",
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
			if targetInterval <= 0 {
				return
			}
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
				schedulerMutex.Lock()
				backoffUntil = time.Now().Add(targetInterval)
				schedulerMutex.Unlock()
				return
			}
			if cfg.ReportToken == "" || cfg.ReportToken == "change-this-token" || !cfg.ReportEnabled {
				schedulerMutex.Lock()
				backoffUntil = time.Now().Add(targetInterval)
				schedulerMutex.Unlock()
				return
			}

			activePort, portErr := ResolveActiveReportPort(cfg.ReportToken, cfg.ReportPort)

			// First check verified report port and execute report query (never leak ReportToken to unverified listeners)
			var queryErr error
			if portErr != nil || activePort <= 0 {
				if portErr != nil {
					queryErr = portErr
				} else {
					queryErr = fmt.Errorf("cockpit report port not resolved")
				}
			} else {
				queryErr = QueryReport(activePort, cfg.ReportToken)
			}

			if queryErr == nil {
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

				// Re-resolve active report port after app launch in case port changed.
				// Never fall back to raw cfg.ReportPort without tokenless verification.
				var rePortErr error
				activePort, rePortErr = ResolveActiveReportPort(cfg.ReportToken, cfg.ReportPort)

				slog.Info(fmt.Sprintf("[Cockpit] Probing Cockpit Tools port %d after Round %d launch...", activePort, round))
				if rePortErr != nil || activePort <= 0 {
					if rePortErr != nil {
						queryErr = rePortErr
					} else {
						queryErr = fmt.Errorf("cockpit report port not verified after launch")
					}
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

			// Both rounds failed: notify via push alert and enter backoff cooldown
			slog.Error("[Cockpit] ❌ Cockpit Tools failed to recover after 2 launch rounds", "err", queryErr)
			if alertCallback != nil {
				reportPort := activePort
				if reportPort <= 0 {
					reportPort = cfg.ReportPort
				}
				timedOut := activePort > 0 && IsCockpitListening(activePort, 2*time.Second)
				alertCallback(reportPort, timedOut)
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
