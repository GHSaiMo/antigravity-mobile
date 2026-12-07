package notifier

import (
	"log/slog"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

// FCMNotification represents the visible notification card in Android notification center.
type FCMNotification struct {
	Title       string `json:"title"`
	Body        string `json:"body"`
	Sound       string `json:"sound,omitempty"`
	Icon        string `json:"icon,omitempty"`
	ChannelID   string `json:"android_channel_id,omitempty"`
	ClickAction string `json:"click_action,omitempty"`
}

// FCMPayload represents the JSON body sent to FCM push endpoint.
type FCMPayload struct {
	To           string            `json:"to"`
	Priority     string            `json:"priority"` // "high" or "normal"
	Notification *FCMNotification  `json:"notification,omitempty"`
	Data         map[string]string `json:"data,omitempty"`
}

// FCMClient handles sending push notifications to Android devices running Multigravity.
type FCMClient struct {
	mu          sync.RWMutex
	endpoint    string
	serverKey   string
	deviceToken string
	deviceLang  string
	iconURL     string
	redact      bool
	store       *PushDeviceStore
	client      *http.Client
}

// SetRedact toggles strict push redaction (suppressing custom gateway labels on outgoing FCM payloads).
func (f *FCMClient) SetRedact(enabled bool) {
	if f == nil {
		return
	}
	f.mu.Lock()
	f.redact = enabled
	f.mu.Unlock()
}

// SetPushStore attaches a shared PushDeviceStore for multi-device Android FCM fan-out.
func (f *FCMClient) SetPushStore(store *PushDeviceStore) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.store = store
}

// NewFCMClient creates an FCMClient from configuration.
func NewFCMClient(cfg config.NotificationConfig) *FCMClient {
	endpoint := strings.TrimSpace(cfg.FCMEndpoint)
	if endpoint == "" {
		endpoint = "https://fcm.googleapis.com/fcm/send"
	}
	return &FCMClient{
		endpoint:    endpoint,
		serverKey:   strings.TrimSpace(cfg.FCMServerKey),
		deviceToken: strings.TrimSpace(cfg.FCMDeviceToken),
		iconURL:     cfg.IconURL,
		redact:      cfg.PushRedact,
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// SetDeviceToken updates the target Android device registration token dynamically.
func (f *FCMClient) SetDeviceToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deviceToken = strings.TrimSpace(token)
}

// DeviceToken returns the current device registration token.
func (f *FCMClient) DeviceToken() string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.deviceToken
}

// SetDeviceLang records the preferred notification language ("zh", "zh-Hant", "en", "ja", or "tr") for the Android device.
// Any explicit non-empty unsupported locale is stored as "en" so it never falls back to Chinese.
func (f *FCMClient) SetDeviceLang(lang string) {
	rawLang := strings.TrimSpace(lang)
	if rawLang == "" {
		return
	}
	norm := i18n.NormalizeLang(rawLang)
	if norm == "" {
		norm = i18n.LangEn
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deviceLang = norm
}

// DeviceLang returns the registered Android device's preferred notification language (or "" if unset).
func (f *FCMClient) DeviceLang() string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.deviceLang
}

// ServerKey returns the configured server key.
func (f *FCMClient) ServerKey() string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.serverKey
}

// Endpoint returns the target FCM HTTP endpoint.
func (f *FCMClient) Endpoint() string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.endpoint
}

// Send dispatches a push notification to all registered FCM Android devices (or the legacy single token).
func (f *FCMClient) Send(ctx context.Context, payload PushPayload) error {
	f.mu.RLock()
	endpoint := f.endpoint
	serverKey := f.serverKey
	legacyToken := f.deviceToken
	legacyLang := f.deviceLang
	iconURL := f.iconURL
	store := f.store
	f.mu.RUnlock()

	if err := validatePushEndpointURL(endpoint); err != nil {
		return err
	}

	var targets []FCMAlertTarget
	hasStoredFCM := false
	if store != nil {
		targets = store.ListFCMTargets()
		hasStoredFCM = store.HasAnyFCMDevice()
	}
	if len(targets) == 0 && !hasStoredFCM && legacyToken != "" {
		targets = []FCMAlertTarget{{
			Token: legacyToken,
			Lang:  legacyLang,
		}}
	}
	if len(targets) == 0 {
		if hasStoredFCM {
			return nil
		}
		return fmt.Errorf("fcm device token not configured")
	}

	if len(targets) == 1 {
		return f.sendOne(ctx, endpoint, serverKey, iconURL, store, targets[0], payload)
	}

	var (
		wg    sync.WaitGroup
		errCh = make(chan error, len(targets))
	)
	for _, target := range targets {
		wg.Add(1)
		go func(t FCMAlertTarget) {
			defer wg.Done()
			if err := f.sendOne(ctx, endpoint, serverKey, iconURL, store, t, payload); err != nil {
				errCh <- err
			}
		}(target)
	}
	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}
	if len(errs) > 0 && len(errs) == len(targets) {
		return errs[0]
	}
	return nil
}

func (f *FCMClient) sendOne(
	ctx context.Context,
	endpoint, serverKey, iconURL string,
	store *PushDeviceStore,
	target FCMAlertTarget,
	payload PushPayload,
) error {
	deviceToken := target.Token
	deviceLang := target.Lang
	gwID := strings.TrimSpace(payload.GatewayID)
	f.mu.RLock()
	redact := f.redact
	f.mu.RUnlock()
	gwLabel := ""
	if target.ShowGatewayLabel && !redact {
		lbl := strings.TrimSpace(target.GatewayLabel)
		if lbl == "" {
			lbl = strings.TrimSpace(payload.GatewayName)
		}
		if lbl != "" {
			gwLabel = truncateString(SanitizePushText(lbl), 32)
		}
	}

	var fcmMsg FCMPayload
	var logLabel string

	if payload.Silent {
		action := strings.TrimSpace(payload.Action)
		if action == "" {
			action = strings.TrimSpace(payload.Category)
		}
		data := map[string]string{
			"action":    action,
			"category":  payload.Category,
			"cascadeId": payload.CascadeID,
			"url":       payload.URL,
			"deeplink":  payload.URL,
			"silent":    "true",
		}
		if gwID != "" {
			data["gatewayId"] = gwID
		}
		fcmMsg = FCMPayload{
			To:       deviceToken,
			Priority: "high",
			Data:     data,
		}
		logLabel = "silent:" + action
	} else {
		priority := "normal"
		if !strings.EqualFold(payload.Level, "passive") &&
			(strings.EqualFold(payload.Level, "timeSensitive") ||
				strings.EqualFold(payload.Level, "active") ||
				strings.Contains(payload.Category, "action") ||
				strings.Contains(payload.Category, "proceed") ||
				strings.Contains(payload.Category, "error") ||
				strings.Contains(payload.Category, "complete") ||
				strings.Contains(payload.Category, "quota") ||
				strings.Contains(payload.Category, "stall") ||
				strings.Contains(payload.Category, "cache_miss")) {
			priority = "high"
		}

		resolved := resolveFCMSoundAndChannel(target, payload)
		channelID := resolved.channelID

		icon := payload.Icon
		if icon == "" {
			icon = iconURL
		}

		rawTitle := payload.Title
		rawBody := payload.Body
		if payload.Localize != nil && deviceLang != "" {
			if locTitle, locBody := payload.Localize(deviceLang); locTitle != "" || locBody != "" {
				if locTitle != "" {
					rawTitle = locTitle
				}
				if locBody != "" {
					rawBody = locBody
				}
			}
		}
		cleanTitle := truncateString(SanitizePushText(rawTitle), 120)
		cleanBody := truncateString(SanitizePushText(rawBody), 240)
		logLabel = cleanTitle

		data := map[string]string{
			"title":            cleanTitle,
			"body":             cleanBody,
			"url":              payload.URL,
			"deeplink":         payload.URL,
			"level":            payload.Level,
			"sound":            resolved.sound,
			"androidChannelId": channelID,
			"soundCategory":    resolved.group,
			"group":            payload.Group,
			"category":         payload.Category,
			"cascadeId":        payload.CascadeID,
			"icon":             icon,
		}
		if gwID != "" {
			data["gatewayId"] = gwID
		}
		if gwLabel != "" {
			data["gatewayLabel"] = gwLabel
		}

		fcmMsg = FCMPayload{
			To:       deviceToken,
			Priority: priority,
			Notification: &FCMNotification{
				Title:       cleanTitle,
				Body:        cleanBody,
				Sound:       resolved.notifSound,
				Icon:        "ic_stat_antigravity",
				ChannelID:   channelID,
				ClickAction: "FLUTTER_NOTIFICATION_CLICK", // standard Android notification intent flag
			},
			Data: data,
		}
	}

	bodyBytes, err := json.Marshal(fcmMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal fcm payload: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(1 * time.Second):
			}
			slog.Info(fmt.Sprintf("[FCM] 🔄 Retrying notification send (attempt %d)...", attempt+1))
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return fmt.Errorf("failed to create http request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		if serverKey != "" {
			req.Header.Set("Authorization", "key="+serverKey)
		}

		resp, err := f.client.Do(req)
		if err != nil {
			lastErr = err
			slog.Error(fmt.Sprintf("[FCM] ❌ Failed to send notification (attempt %d)", attempt+1), "err", err)
			continue
		}

		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return fmt.Errorf("fcm redirect blocked (%d)", resp.StatusCode)
		}

		if resp.StatusCode != http.StatusOK {
			snippet := truncateString(SanitizePushText(string(respBody)), 240)
			if store != nil && target.DeviceID != "" &&
				(strings.Contains(snippet, "NotRegistered") || strings.Contains(snippet, "InvalidRegistration")) {
				slog.Info("[FCM] 🧹 Clearing unregistered FCM device token", "device_id", target.DeviceID)
				store.ClearFCMToken(target.DeviceID, deviceToken)
				return nil
			}
			lastErr = fmt.Errorf("fcm server error %d: %s", resp.StatusCode, snippet)
			slog.Warn(fmt.Sprintf("[FCM] ⚠️ Server returned status %d: %s", resp.StatusCode, snippet))
			continue
		}

		if store != nil && target.DeviceID != "" &&
			(strings.Contains(string(respBody), `"NotRegistered"`) || strings.Contains(string(respBody), `"InvalidRegistration"`)) {
			slog.Info("[FCM] 🧹 Clearing unregistered FCM device token", "device_id", target.DeviceID)
			store.ClearFCMToken(target.DeviceID, deviceToken)
			return nil
		}

		slog.Info(fmt.Sprintf("[FCM] 🚀 推送成功: %s", logLabel))
		return nil
	}

	return lastErr
}

const (
	fcmLegacyChannelID = "antigravity_alerts"
	fcmGroupComplete   = "complete"
	fcmGroupAction     = "action"
	fcmGroupError      = "error"
	fcmDefaultComplete = "glass"
	fcmDefaultAction   = "alarm"
	fcmDefaultError    = "suspense"
)

type resolvedFCMSound struct {
	group      string
	sound      string
	notifSound string
	channelID  string
}

// classifyFCMSoundGroup maps a PushPayload's category and level into one of the three
// configurable notification sound groups ("complete", "action", "error"), mirroring apns.go.
func classifyFCMSoundGroup(payload PushPayload) string {
	switch strings.ToLower(strings.TrimSpace(payload.Category)) {
	case "antigravity_action", "antigravity_action_high", "antigravity_proceed":
		return fcmGroupAction
	case "antigravity_error", "antigravity_stall", "cockpit_alert", "task_stall_alert", "cache_miss_alert":
		return fcmGroupError
	case "quota_alert":
		if strings.EqualFold(payload.Level, "timeSensitive") || strings.EqualFold(payload.Level, "time-sensitive") {
			return fcmGroupAction
		}
		return fcmGroupComplete
	case "antigravity_complete":
		return fcmGroupComplete
	default:
		return fcmGroupComplete
	}
}

func defaultFCMSoundForGroup(group string) string {
	switch group {
	case fcmGroupAction:
		return fcmDefaultAction
	case fcmGroupError:
		return fcmDefaultError
	default:
		return fcmDefaultComplete
	}
}

func normalizeFCMSound(group, raw string) string {
	clean := normalizeSoundPreference(raw)
	switch clean {
	case "default":
		return "default"
	case "silence", "none":
		return "silence"
	case "failure":
		return fcmDefaultError
	case "alarm", "anticipate", "bell", "chime", "electronic", "fanfare", "glass", "horn", "paymentsuccess", "suspense":
		return clean
	default:
		return defaultFCMSoundForGroup(group)
	}
}

func resolveFCMSoundAndChannel(target FCMAlertTarget, payload PushPayload) resolvedFCMSound {
	group := classifyFCMSoundGroup(payload)

	// Backward compatibility: older Android clients never send sound_* fields.
	// Preserve the legacy single notification channel ("antigravity_alerts") and "default" sound.
	if strings.TrimSpace(target.SoundComplete) == "" &&
		strings.TrimSpace(target.SoundAction) == "" &&
		strings.TrimSpace(target.SoundError) == "" {
		return resolvedFCMSound{
			group:      group,
			sound:      payload.Sound,
			notifSound: "default",
			channelID:  fcmLegacyChannelID,
		}
	}

	var raw string
	switch group {
	case fcmGroupAction:
		raw = target.SoundAction
	case fcmGroupError:
		raw = target.SoundError
	default:
		raw = target.SoundComplete
	}

	sound := normalizeFCMSound(group, raw)
	channelID := "antigravity_" + group + "_" + sound

	notifSound := sound
	switch sound {
	case "silence":
		notifSound = ""
	case "default":
		notifSound = "default"
	}

	return resolvedFCMSound{
		group:      group,
		sound:      sound,
		notifSound: notifSound,
		channelID:  channelID,
	}
}
