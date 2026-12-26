package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

const (
	fcmMaxConcurrency   = 8
	fcmDefaultRetryWait = 1 * time.Second
	fcm429DefaultWait   = 2 * time.Second
	fcm429MaxWait       = 10 * time.Second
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
	CollapseKey  string            `json:"collapse_key,omitempty"`
	TimeToLive   int               `json:"time_to_live,omitempty"`
	Notification *FCMNotification  `json:"notification,omitempty"`
	Data         map[string]string `json:"data,omitempty"`
}

// FCMRelayRequest is the JSON contract accepted by POST /v1/push/fcm on the unified stateless push relay.
type FCMRelayRequest struct {
	DeviceToken string            `json:"device_token"`
	Priority    string            `json:"priority,omitempty"`     // "high" | "normal"
	TTLSec      int               `json:"ttl_sec,omitempty"`      // seconds
	CollapseKey string            `json:"collapse_key,omitempty"` // max 64 chars
	Silent      bool              `json:"silent,omitempty"`
	Data        map[string]string `json:"data"`
}

// FCMRelayResponse is the structured response returned by POST /v1/push/fcm on the stateless push relay.
type FCMRelayResponse struct {
	OK           bool   `json:"ok"`
	Status       int    `json:"status"`
	MessageID    string `json:"message_id,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Source       string `json:"source,omitempty"`
	RetryAfter   int    `json:"retry_after,omitempty"`
	Unregistered bool   `json:"unregistered,omitempty"`
	Throttled    bool   `json:"throttled,omitempty"`
	Error        string `json:"error,omitempty"`
}

const fcmTerminalLiveEndDedupWindow = 5 * time.Second

type fcmTerminalFlight struct {
	done        chan struct{}
	delivered   bool
	deliveredAt time.Time
}

// FCMClient handles sending push notifications to Android devices running Multigravity.
// By default it dispatches Data-only payloads through the unified stateless push relay
// (POST <FCMRelayURL>/v1/push/fcm) with automatic failover to FCMRelayFallbackURL; when
// an explicit legacy FCMEndpoint / FCMServerKey is configured, it preserves legacy direct mode.
type FCMClient struct {
	mu              sync.RWMutex
	relayMode       bool
	relayURL        string
	relayAuthTok    string
	failover        *relayFailover
	endpoint        string
	serverKey       string
	deviceToken     string
	deviceLang      string
	iconURL         string
	redact          bool
	store           *PushDeviceStore
	client          *http.Client
	nowFunc         func() time.Time
	sem             chan struct{}
	terminalMu      sync.Mutex
	terminalFlights map[string]*fcmTerminalFlight
}

// SetFallbackRelayURL overrides the standby push relay URL used on primary outage (502/503/504/52x).
func (f *FCMClient) SetFallbackRelayURL(fallbackURL string) {
	if f == nil || f.failover == nil {
		return
	}
	f.failover.setFallbackURL(fallbackURL)
}

// FallbackRelayURL returns the configured standby push relay URL, if any.
func (f *FCMClient) FallbackRelayURL() string {
	if f == nil || f.failover == nil {
		return ""
	}
	return f.failover.getFallbackURL()
}

// IsRelayMode reports whether this FCMClient dispatches via the stateless push relay (/v1/push/fcm).
func (f *FCMClient) IsRelayMode() bool {
	if f == nil {
		return false
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.relayMode
}

// RelayURL returns the configured stateless push relay base URL (when in relay mode).
func (f *FCMClient) RelayURL() string {
	if f == nil {
		return ""
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.relayURL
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
	rawEndpoint := strings.TrimSpace(cfg.FCMEndpoint)
	serverKey := strings.TrimSpace(cfg.FCMServerKey)
	relayURL := strings.TrimRight(strings.TrimSpace(cfg.FCMRelayURL), "/")
	fallbackURL := strings.TrimRight(strings.TrimSpace(cfg.FCMRelayFallbackURL), "/")
	relayAuth := strings.TrimSpace(cfg.FCMRelayAuthToken)
	if relayAuth == "" {
		relayAuth = strings.TrimSpace(cfg.APNSRelayAuthToken)
	}

	// Preserve legacy direct HTTP mode whenever an explicit custom FCMEndpoint or legacy
	// FCMServerKey is configured (and FCMRelayURL was not explicitly specified alongside).
	useLegacyDirect := rawEndpoint != "" && (relayURL == "" || serverKey != "" || rawEndpoint != config.LegacyDefaultFCMEndpoint)
	if !useLegacyDirect && serverKey != "" && relayURL == "" {
		useLegacyDirect = true
	}

	endpoint := rawEndpoint
	if useLegacyDirect && endpoint == "" {
		endpoint = config.LegacyDefaultFCMEndpoint
	}
	if !useLegacyDirect {
		if relayURL == "" {
			relayURL = strings.TrimRight(strings.TrimSpace(cfg.APNSRelayURL), "/")
		}
		if relayURL == "" {
			relayURL = config.DefaultAPNSRelayURL
		}
		endpoint = relayURL + "/v1/push/fcm"
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: fcmMaxConcurrency,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
	}
	fc := &FCMClient{
		relayMode:    !useLegacyDirect,
		relayURL:     relayURL,
		relayAuthTok: relayAuth,
		endpoint:     endpoint,
		serverKey:    serverKey,
		deviceToken:  strings.TrimSpace(cfg.FCMDeviceToken),
		iconURL:      cfg.IconURL,
		redact:       cfg.PushRedact,
		nowFunc:      time.Now,
		sem:          make(chan struct{}, fcmMaxConcurrency),
		client: &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	if fc.relayMode {
		fc.failover = newRelayFailover(relayURL, fallbackURL, fc.now)
	}
	return fc
}

func (f *FCMClient) now() time.Time {
	if f != nil && f.nowFunc != nil {
		return f.nowFunc()
	}
	return time.Now()
}

// SetDeviceToken updates the target Android device registration token dynamically.
func (f *FCMClient) SetDeviceToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deviceToken = strings.TrimSpace(token)
}

func (f *FCMClient) clearDeviceTokenIfMatch(badToken string) {
	if f == nil || badToken == "" {
		return
	}
	f.mu.Lock()
	if f.deviceToken == badToken {
		f.deviceToken = ""
	}
	f.mu.Unlock()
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

// HasLiveTargets reports whether this FCMClient has at least one Android device eligible
// for silent Live Updates end-state synchronization pushes.
func (f *FCMClient) HasLiveTargets() bool {
	if f == nil {
		return false
	}
	f.mu.RLock()
	store := f.store
	legacyToken := f.deviceToken
	f.mu.RUnlock()
	if store != nil {
		if store.HasFCMLiveTargets() {
			return true
		}
		if store.HasAnyFCMDevice() {
			return false
		}
	}
	return legacyToken != ""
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
	relayMode := f.relayMode
	endpoint := f.endpoint
	serverKey := f.serverKey
	legacyToken := f.deviceToken
	legacyLang := f.deviceLang
	iconURL := f.iconURL
	store := f.store
	f.mu.RUnlock()

	if !relayMode {
		if err := validatePushEndpointURL(endpoint); err != nil {
			return err
		}
	}

	isLiveEnd := payload.Silent && strings.EqualFold(strings.TrimSpace(payload.Action), ActionEndLiveActivity)
	var targets []FCMAlertTarget
	hasStoredFCM := false
	if store != nil {
		if isLiveEnd {
			targets = store.ListFCMLiveTargets()
		} else {
			targets = store.ListFCMTargets()
		}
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

	if !payload.Silent {
		if skipSet := targetHashSet(payload.SkipTargetHashes); len(skipSet) > 0 {
			filtered := make([]FCMAlertTarget, 0, len(targets))
			skipped := 0
			for _, t := range targets {
				if _, skip := skipSet[HashPushTarget("fcm", t.Token)]; skip {
					skipped++
					continue
				}
				filtered = append(filtered, t)
			}
			if skipped > 0 {
				slog.Info("[FCM] ⏭️ Skipped duplicate Hub push for devices already delivered directly by node",
					"skipped", skipped, "remaining", len(filtered), "cascade_id", shortID(payload.CascadeID))
			}
			targets = filtered
			if len(targets) == 0 {
				return nil
			}
		}
	}

	if isLiveEnd {
		filtered := make([]FCMAlertTarget, 0, len(targets))
		for _, t := range targets {
			if key, ok := fcmTerminalSyncKey(payload, t.Token); ok && f.wasTerminalFCMDelivered(ctx, key) {
				continue
			}
			filtered = append(filtered, t)
		}
		targets = filtered
		if len(targets) == 0 {
			return nil
		}
	}

	dispatchOne := func(t FCMAlertTarget) error {
		var (
			termKey string
			flight  *fcmTerminalFlight
		)
		if !payload.Silent {
			if k, ok := fcmTerminalSyncKey(payload, t.Token); ok {
				termKey = k
				flight = f.beginTerminalFCMFlight(termKey)
			}
		}
		var err error
		if relayMode {
			err = f.sendOneRelay(ctx, store, t, payload)
		} else {
			err = f.sendOne(ctx, endpoint, serverKey, iconURL, store, t, payload)
		}
		if flight != nil {
			f.finishTerminalFCMFlight(termKey, flight, err == nil)
		}
		return err
	}

	if len(targets) == 1 {
		return dispatchOne(targets[0])
	}

	sem := f.sem
	if sem == nil {
		sem = make(chan struct{}, fcmMaxConcurrency)
	}

	var (
		wg    sync.WaitGroup
		errCh = make(chan error, len(targets))
	)
	for _, target := range targets {
		wg.Add(1)
		go func(t FCMAlertTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}
			if err := dispatchOne(t); err != nil {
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

func resolveFCMSubtitleLabel(redact bool, target FCMAlertTarget, payload PushPayload) string {
	if redact || payload.Silent {
		return ""
	}
	gwLabel := ""
	if rcHost := strings.TrimSpace(payload.RemoteHost); rcHost != "" {
		gwLabel = truncateString(SanitizePushText(rcHost), 32)
	} else if target.ShowGatewayLabel {
		lbl := strings.TrimSpace(target.GatewayLabel)
		if lbl == "" {
			lbl = strings.TrimSpace(payload.GatewayName)
		}
		if lbl != "" {
			gwLabel = truncateString(SanitizePushText(lbl), 32)
		}
	}
	payloadSubtitle := ""
	if payload.LocalizeSubtitle != nil && target.Lang != "" {
		payloadSubtitle = strings.TrimSpace(payload.LocalizeSubtitle(target.Lang))
	}
	if payloadSubtitle == "" {
		payloadSubtitle = strings.TrimSpace(payload.Subtitle)
	}
	if payloadSubtitle != "" {
		cleanSub := SanitizePushText(payloadSubtitle)
		if gwLabel != "" {
			return truncateString(gwLabel+" · "+cleanSub, 64)
		}
		return truncateString(cleanSub, 64)
	}
	return gwLabel
}

func (f *FCMClient) sendOneRelay(
	ctx context.Context,
	store *PushDeviceStore,
	target FCMAlertTarget,
	payload PushPayload,
) error {
	deviceToken := target.Token
	deviceLang := target.Lang
	gwID := strings.TrimSpace(payload.GatewayID)
	cascadeID := strings.TrimSpace(payload.CascadeID)
	if cascadeID == "" {
		cascadeID = extractCascadeIDFromURL(payload.URL)
	}

	f.mu.RLock()
	redact := f.redact
	authToken := f.relayAuthTok
	f.mu.RUnlock()

	gwLabel := resolveFCMSubtitleLabel(redact, target, payload)

	var (
		relayReq FCMRelayRequest
		logLabel string
	)

	if payload.Silent {
		action := strings.TrimSpace(payload.Action)
		if action == "" {
			action = strings.TrimSpace(payload.Category)
		}
		data := map[string]string{
			"action":    action,
			"category":  payload.Category,
			"cascadeId": cascadeID,
			"silent":    "true",
		}
		if u := strings.TrimSpace(payload.URL); isAppDeepLinkURL(u) {
			data["url"] = u
			data["deeplink"] = u
		}
		if gwID != "" {
			data["gatewayId"] = gwID
		}
		if strings.EqualFold(action, ActionEndLiveActivity) && payload.Meta != nil {
			if st := strings.TrimSpace(payload.Meta.ActionLabel); st != "" {
				data["state"] = st
			}
		}
		collapseKey := ""
		if cascadeID != "" {
			if strings.EqualFold(action, ActionEndLiveActivity) {
				collapseKey = sanitizeFCMCollapseKey("liveend-", cascadeID)
			} else {
				collapseKey = sanitizeFCMCollapseKey("dismiss-", cascadeID)
			}
		}
		relayReq = FCMRelayRequest{
			DeviceToken: deviceToken,
			Priority:    "high",
			TTLSec:      300,
			CollapseKey: collapseKey,
			Silent:      true,
			Data:        data,
		}
		logLabel = "silent:" + action
	} else {
		priority := "normal"
		if !strings.EqualFold(payload.Level, "passive") &&
			(strings.EqualFold(payload.Level, "timeSensitive") ||
				strings.EqualFold(payload.Level, "time-sensitive") ||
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
			"level":            payload.Level,
			"sound":            resolved.sound,
			"androidChannelId": resolved.channelID,
			"soundCategory":    resolved.group,
			"group":            payload.Group,
			"category":         payload.Category,
			"cascadeId":        cascadeID,
		}
		if u := strings.TrimSpace(payload.URL); isAppDeepLinkURL(u) {
			data["url"] = u
			data["deeplink"] = u
		}
		if gwID != "" {
			data["gatewayId"] = gwID
		}
		if gwLabel != "" {
			data["gatewayLabel"] = gwLabel
		}
		if !redact && payload.Meta != nil && isApprovalPushCategory(payload.Category) {
			if it := strings.TrimSpace(payload.Meta.EventType); it != "" {
				data["interactionType"] = it
			}
		}

		collapseKey := ""
		if cascadeID != "" {
			collapseKey = sanitizeFCMCollapseKey("cascade-", cascadeID)
		} else if payload.Category == "quota_alert" && gwID != "" {
			collapseKey = sanitizeFCMCollapseKey("quota-", gwID)
		}

		relayReq = FCMRelayRequest{
			DeviceToken: deviceToken,
			Priority:    priority,
			TTLSec:      3600,
			CollapseKey: collapseKey,
			Silent:      false,
			Data:        data,
		}
	}

	bodyBytes, err := json.Marshal(relayReq)
	if err != nil {
		return fmt.Errorf("failed to marshal fcm relay payload: %w", err)
	}

	candidates := []string{f.relayURL}
	if f.failover != nil {
		candidates = f.failover.candidateBaseURLs()
	}

	var parsed *FCMRelayResponse
	if len(candidates) > 1 {
		parsed, err = f.postFCMRelayWithFailover(ctx, candidates, authToken, bodyBytes)
	} else {
		parsed, err = f.postFCMRelaySingle(ctx, candidates[0], authToken, bodyBytes)
	}
	if err != nil {
		return err
	}
	if parsed.Unregistered {
		slog.Info("[FCM] 🧹 Clearing unregistered FCM device token", "device_id", target.DeviceID, "reason", parsed.Reason)
		if store != nil && target.DeviceID != "" {
			store.ClearFCMToken(target.DeviceID, deviceToken)
		}
		f.clearDeviceTokenIfMatch(deviceToken)
		return nil
	}
	if !parsed.OK {
		return fmt.Errorf("fcm relay rejected (%d %s)", parsed.Status, parsed.Reason)
	}
	if !payload.Silent {
		recordDeliveredTarget(ctx, HashPushTarget("fcm", deviceToken))
	}
	slog.Info(fmt.Sprintf("[FCM] 🚀 推送成功: %s", logLabel))
	return nil
}

func (f *FCMClient) postFCMRelayWithFailover(ctx context.Context, candidates []string, authToken string, bodyBytes []byte) (*FCMRelayResponse, error) {
	primaryURL := f.relayURL
	if f.failover != nil {
		primaryURL = f.failover.getPrimaryURL()
	}

	var lastErr error
	var lastResp *FCMRelayResponse
	for idx, baseURL := range candidates {
		if err := validatePushEndpointURL(baseURL); err != nil {
			if idx == 0 && len(candidates) > 1 {
				lastErr = err
				continue
			}
			return nil, err
		}

		parsed, rawResp, reqErr := f.doFCMRelayOnce(ctx, baseURL+"/v1/push/fcm", authToken, bodyBytes)
		if reqErr != nil {
			lastErr = reqErr
			if ctx.Err() != nil || strings.Contains(reqErr.Error(), "redirect blocked") {
				return nil, reqErr
			}
			if baseURL == primaryURL && f.failover != nil {
				f.failover.markPrimaryFailed()
			}
			if idx+1 < len(candidates) {
				slog.Warn("[FCM] primary push relay failed, failing over to standby relay", "err", reqErr)
				continue
			}
			return nil, reqErr
		}

		if isFailoverStatus(rawResp.StatusCode) {
			lastResp = parsed
			lastErr = fmt.Errorf("fcm relay server error %d: %s", rawResp.StatusCode, strings.TrimSpace(parsed.Error))
			if baseURL == primaryURL && f.failover != nil {
				f.failover.markPrimaryFailed()
			}
			if idx+1 < len(candidates) {
				slog.Warn("[FCM] primary push relay returned outage status, failing over to standby relay", "status", rawResp.StatusCode)
				continue
			}
			return parsed, nil
		}

		if baseURL == primaryURL && f.failover != nil {
			f.failover.markPrimaryHealthy()
		}
		if rawResp.StatusCode == http.StatusOK {
			parsed.OK = true
		}
		return parsed, nil
	}
	if lastResp != nil {
		return lastResp, nil
	}
	return nil, lastErr
}

func (f *FCMClient) postFCMRelaySingle(ctx context.Context, baseURL, authToken string, bodyBytes []byte) (*FCMRelayResponse, error) {
	if err := validatePushEndpointURL(baseURL); err != nil {
		return nil, err
	}
	endpoint := baseURL + "/v1/push/fcm"
	var lastErr error
	nextWait := fcmDefaultRetryWait
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(nextWait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}

		parsed, rawResp, reqErr := f.doFCMRelayOnce(ctx, endpoint, authToken, bodyBytes)
		if reqErr != nil {
			if strings.Contains(reqErr.Error(), "redirect blocked") || ctx.Err() != nil {
				return nil, reqErr
			}
			lastErr = reqErr
			nextWait = fcmDefaultRetryWait
			continue
		}

		if rawResp.StatusCode == http.StatusOK {
			parsed.OK = true
			return parsed, nil
		}
		if attempt == 0 && (rawResp.StatusCode >= 500 || rawResp.StatusCode == http.StatusTooManyRequests) {
			if rawResp.StatusCode == http.StatusTooManyRequests {
				nextWait = parseFCMRetryAfter(rawResp.Header.Get("Retry-After"))
			} else {
				nextWait = fcmDefaultRetryWait
			}
			lastErr = fmt.Errorf("fcm relay server error %d: %s", rawResp.StatusCode, strings.TrimSpace(parsed.Error))
			continue
		}
		return parsed, nil
	}
	return nil, lastErr
}

func (f *FCMClient) doFCMRelayOnce(ctx context.Context, endpoint, authToken string, bodyBytes []byte) (*FCMRelayResponse, *http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, nil, fmt.Errorf("create fcm relay request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if authToken != "" {
		req.Header.Set("Authorization", "Bearer "+authToken)
	}

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, nil, err
	}

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, nil, fmt.Errorf("fcm relay redirect blocked (%d)", resp.StatusCode)
	}

	var parsed FCMRelayResponse
	_ = json.Unmarshal(respBody, &parsed)
	if parsed.Status == 0 {
		parsed.Status = resp.StatusCode
	}
	if parsed.Error != "" {
		parsed.Error = truncateString(SanitizePushText(strings.TrimSpace(parsed.Error)), 240)
	}
	if parsed.Reason != "" {
		parsed.Reason = truncateString(SanitizePushText(strings.TrimSpace(parsed.Reason)), 240)
	}
	if parsed.Reason == "" && parsed.Error != "" {
		parsed.Reason = parsed.Error
	}
	if parsed.Error == "" && resp.StatusCode >= 500 {
		parsed.Error = truncateString(SanitizePushText(strings.TrimSpace(string(respBody))), 240)
	}
	if (resp.StatusCode == http.StatusNotFound && strings.EqualFold(strings.TrimSpace(parsed.Source), "fcm")) ||
		parsed.Reason == "UNREGISTERED" ||
		parsed.Reason == "SENDER_ID_MISMATCH" {
		parsed.Unregistered = true
	}
	return &parsed, resp, nil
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
	gwLabel := resolveFCMSubtitleLabel(redact, target, payload)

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
		collapseKey := ""
		ttlSec := 0
		if strings.EqualFold(action, ActionEndLiveActivity) {
			if payload.Meta != nil {
				if st := strings.TrimSpace(payload.Meta.ActionLabel); st != "" {
					data["state"] = st
				}
			}
			cid := strings.TrimSpace(payload.CascadeID)
			if cid == "" {
				cid = extractCascadeIDFromURL(payload.URL)
			}
			if cid != "" {
				collapseKey = sanitizeFCMCollapseKey("liveend-", cid)
			}
			ttlSec = 300
		}
		fcmMsg = FCMPayload{
			To:          deviceToken,
			Priority:    "high",
			CollapseKey: collapseKey,
			TimeToLive:  ttlSec,
			Data:        data,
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
		if !redact && payload.Meta != nil && isApprovalPushCategory(payload.Category) {
			if it := strings.TrimSpace(payload.Meta.EventType); it != "" {
				data["interactionType"] = it
			}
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
	nextWait := fcmDefaultRetryWait
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			timer := time.NewTimer(nextWait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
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
			nextWait = fcmDefaultRetryWait
			slog.Error(fmt.Sprintf("[FCM] ❌ Failed to send notification (attempt %d)", attempt+1), "err", truncateString(SanitizePushText(err.Error()), 240))
			continue
		}

		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()

		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return fmt.Errorf("fcm redirect blocked (%d)", resp.StatusCode)
		}

		rawBody := string(respBody)
		if resp.StatusCode != http.StatusOK {
			snippet := truncateString(SanitizePushText(rawBody), 240)
			if strings.Contains(rawBody, "NotRegistered") || strings.Contains(rawBody, "InvalidRegistration") {
				slog.Info("[FCM] 🧹 Clearing unregistered FCM device token", "device_id", target.DeviceID)
				if store != nil && target.DeviceID != "" {
					store.ClearFCMToken(target.DeviceID, deviceToken)
				}
				f.clearDeviceTokenIfMatch(deviceToken)
				return nil
			}
			lastErr = fmt.Errorf("fcm server error %d: %s", resp.StatusCode, snippet)
			slog.Warn(fmt.Sprintf("[FCM] ⚠️ Server returned status %d: %s", resp.StatusCode, snippet))

			// Permanent client errors (400/401/403 and other non-transient 4xx) must NEVER retry.
			if resp.StatusCode >= 400 && resp.StatusCode < 500 &&
				resp.StatusCode != http.StatusTooManyRequests &&
				resp.StatusCode != http.StatusRequestTimeout {
				return lastErr
			}
			if resp.StatusCode == http.StatusTooManyRequests {
				nextWait = parseFCMRetryAfter(resp.Header.Get("Retry-After"))
			} else {
				nextWait = fcmDefaultRetryWait
			}
			continue
		}

		if strings.Contains(rawBody, `"NotRegistered"`) || strings.Contains(rawBody, `"InvalidRegistration"`) {
			slog.Info("[FCM] 🧹 Clearing unregistered FCM device token", "device_id", target.DeviceID)
			if store != nil && target.DeviceID != "" {
				store.ClearFCMToken(target.DeviceID, deviceToken)
			}
			f.clearDeviceTokenIfMatch(deviceToken)
			return nil
		}

		if !payload.Silent {
			recordDeliveredTarget(ctx, HashPushTarget("fcm", deviceToken))
		}
		slog.Info(fmt.Sprintf("[FCM] 🚀 推送成功: %s", logLabel))
		return nil
	}

	return lastErr
}

func parseFCMRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fcm429DefaultWait
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		d := time.Duration(secs) * time.Second
		if d < fcmDefaultRetryWait {
			return fcmDefaultRetryWait
		}
		if d > fcm429MaxWait {
			return fcm429MaxWait
		}
		return d
	}
	if t, err := http.ParseTime(raw); err == nil {
		d := time.Until(t)
		if d < fcmDefaultRetryWait {
			return fcmDefaultRetryWait
		}
		if d > fcm429MaxWait {
			return fcm429MaxWait
		}
		return d
	}
	return fcm429DefaultWait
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
	case "antigravity_action", "antigravity_action_high", "antigravity_action_review", "antigravity_action_question", "antigravity_proceed":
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

func (f *FCMClient) nowTime() time.Time {
	if f != nil && f.nowFunc != nil {
		return f.nowFunc()
	}
	return time.Now()
}

func terminalStateForLoudFCMCategory(category string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(category))
	if lower == "" {
		return "", false
	}
	if lower == "antigravity_auto_compact" ||
		lower == "quota_alert" ||
		lower == "cockpit_alert" ||
		strings.Contains(lower, "stall") ||
		strings.Contains(lower, "cache_miss") {
		return "", false
	}
	if strings.Contains(lower, "error") || strings.Contains(lower, "fail") {
		return "FAILED", true
	}
	if strings.Contains(lower, "complete") || strings.Contains(lower, "done") || strings.Contains(lower, "finish") {
		return "COMPLETED", true
	}
	return "", false
}

func fcmTerminalSyncKey(payload PushPayload, token string) (string, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	cid := strings.TrimSpace(payload.CascadeID)
	if cid == "" {
		cid = extractCascadeIDFromURL(payload.URL)
	}
	if cid == "" {
		return "", false
	}

	var normState string
	if payload.Silent {
		if !strings.EqualFold(strings.TrimSpace(payload.Action), ActionEndLiveActivity) {
			return "", false
		}
		rawState := ""
		if payload.Meta != nil {
			rawState = payload.Meta.ActionLabel
		}
		normState = normalizeLiveEndState(rawState)
	} else {
		var ok bool
		normState, ok = terminalStateForLoudFCMCategory(payload.Category)
		if !ok {
			return "", false
		}
	}

	totalSteps := 0
	if payload.Meta != nil && payload.Meta.TotalSteps > 0 {
		totalSteps = payload.Meta.TotalSteps
	}
	return fmt.Sprintf("%s\x00%s\x00%d\x00%s", cid, normState, totalSteps, HashPushTarget("fcm", token)), true
}

func (f *FCMClient) beginTerminalFCMFlight(key string) *fcmTerminalFlight {
	fl := &fcmTerminalFlight{done: make(chan struct{})}
	now := f.nowTime()
	f.terminalMu.Lock()
	if f.terminalFlights == nil {
		f.terminalFlights = make(map[string]*fcmTerminalFlight)
	} else if len(f.terminalFlights) >= 256 {
		for k, existing := range f.terminalFlights {
			if existing != nil && !existing.deliveredAt.IsZero() && now.Sub(existing.deliveredAt) > fcmTerminalLiveEndDedupWindow {
				delete(f.terminalFlights, k)
			}
		}
	}
	f.terminalFlights[key] = fl
	f.terminalMu.Unlock()
	return fl
}

func (f *FCMClient) finishTerminalFCMFlight(key string, fl *fcmTerminalFlight, delivered bool) {
	if fl == nil {
		return
	}
	now := f.nowTime()
	f.terminalMu.Lock()
	fl.delivered = delivered
	fl.deliveredAt = now
	if !delivered && f.terminalFlights[key] == fl {
		delete(f.terminalFlights, key)
	}
	close(fl.done)
	f.terminalMu.Unlock()
}

func (f *FCMClient) wasTerminalFCMDelivered(ctx context.Context, key string) bool {
	f.terminalMu.Lock()
	fl := f.terminalFlights[key]
	f.terminalMu.Unlock()
	if fl == nil {
		return false
	}
	if ctx == nil {
		<-fl.done
	} else {
		select {
		case <-fl.done:
		case <-ctx.Done():
			return false
		}
	}
	now := f.nowTime()
	f.terminalMu.Lock()
	defer f.terminalMu.Unlock()
	if !fl.delivered || fl.deliveredAt.IsZero() {
		return false
	}
	if now.Sub(fl.deliveredAt) <= fcmTerminalLiveEndDedupWindow {
		return true
	}
	if f.terminalFlights[key] == fl {
		delete(f.terminalFlights, key)
	}
	return false
}

func sanitizeFCMCollapseKey(prefix, rawID string) string {
	var b strings.Builder
	b.Grow(len(prefix) + len(rawID))
	b.WriteString(prefix)
	for i := 0; i < len(rawID); i++ {
		c := rawID[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '_' || c == '.' || c == ':' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('-')
		}
		if b.Len() >= 64 {
			break
		}
	}
	return b.String()
}
