package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

// errAPNsTokenUnregistered is returned by SendLiveActivity when APNs reports 410 Unregistered
// (or BadDeviceToken/ExpiredToken) and the stale token has been removed from the device store,
// so LiveActivityDispatcher rolls back started/sent markers without applying failure backoff.
var errAPNsTokenUnregistered = errors.New("apns push token unregistered")

// APNsRelayAlertRequest is the JSON contract accepted by /v1/push/alert on the Cloudflare APNs relay.
type APNsRelayAlertRequest struct {
	DeviceToken       string `json:"device_token"`
	Env               string `json:"env"`                    // "production" | "sandbox"
	TopicSuffix       string `json:"topic_suffix,omitempty"` // "" (iOS) | ".watchkitapp" (watchOS)
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle,omitempty"`
	Body              string `json:"body"`
	Sound             string `json:"sound,omitempty"`
	InterruptionLevel string `json:"interruption_level,omitempty"` // "active" | "time-sensitive" | "passive"
	ThreadID          string `json:"thread_id,omitempty"`
	CollapseID        string `json:"collapse_id,omitempty"`
	Category          string `json:"category,omitempty"`
	CascadeID         string `json:"cascade_id,omitempty"`
	GatewayID         string `json:"gateway_id,omitempty"`
	URL               string `json:"url,omitempty"`
}

// APNsRelayBackgroundRequest is the JSON contract accepted by /v1/push/background on the Cloudflare APNs relay.
type APNsRelayBackgroundRequest struct {
	DeviceToken string `json:"device_token"`
	Env         string `json:"env"`                    // "production" | "sandbox"
	TopicSuffix string `json:"topic_suffix,omitempty"` // "" (iOS) | ".watchkitapp" (watchOS)
	Action      string `json:"action"`
	CascadeID   string `json:"cascade_id,omitempty"`
	GatewayID   string `json:"gateway_id,omitempty"`
	CollapseID  string `json:"collapse_id,omitempty"`
}

// APNsLiveActivityAlert carries the alert dictionary required by iOS for Push-to-Start ("start") events.
type APNsLiveActivityAlert struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Sound string `json:"sound,omitempty"`
}

// APNsLiveActivityRequest is the JSON contract accepted by /v1/push/live-activity on the Cloudflare APNs relay.
type APNsLiveActivityRequest struct {
	PushToken      string                   `json:"push_token"`
	Env            string                   `json:"env"`   // "production" | "sandbox"
	Event          string                   `json:"event"` // "start" | "update" | "end"
	Priority       int                      `json:"priority"`
	Timestamp      int64                    `json:"timestamp"`
	StaleDate      int64                    `json:"stale_date,omitempty"`
	DismissalDate  int64                    `json:"dismissal_date,omitempty"`
	CollapseID     string                   `json:"collapse_id,omitempty"`
	AttributesType string                   `json:"attributes_type,omitempty"`
	Attributes     *LiveActivityAttributes  `json:"attributes,omitempty"`
	ContentState   LiveActivityContentState `json:"content_state"`
	Alert          *APNsLiveActivityAlert   `json:"alert,omitempty"`
	InputPushToken bool                     `json:"input_push_token,omitempty"`
}

// APNsRelayResponse is the structured response returned by the Cloudflare APNs relay Worker.
type APNsRelayResponse struct {
	OK           bool   `json:"ok"`
	Status       int    `json:"status"`
	APNsID       string `json:"apns_id,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Source       string `json:"source,omitempty"`
	RetryAfter   int    `json:"retry_after,omitempty"`
	Unregistered bool   `json:"unregistered,omitempty"`
	Error        string `json:"error,omitempty"`
}

// APNsRelayClient dispatches native iOS alerts and Live Activity updates through the stateless push relay.
type APNsRelayClient struct {
	relayURL               string
	failover               *relayFailover
	store                  *PushDeviceStore
	client                 *http.Client
	nowFunc                func() time.Time
	alertSem               chan struct{}
	rateMu                 sync.Mutex
	routineRateLimitUntil  time.Time
	criticalRateLimitUntil time.Time
	redactMu               sync.RWMutex
	redact                 bool
	authTokenMu            sync.RWMutex
	authToken              string
}

// SetFallbackRelayURL configures an optional standby push relay URL (e.g. Cloudflare Worker)
// used automatically when the primary push relay is unreachable or returns 502/503/504/52x.
func (c *APNsRelayClient) SetFallbackRelayURL(fallbackURL string) {
	if c == nil || c.failover == nil {
		return
	}
	c.failover.setFallbackURL(fallbackURL)
}

// FallbackRelayURL returns the configured standby push relay URL, if any.
func (c *APNsRelayClient) FallbackRelayURL() string {
	if c == nil || c.failover == nil {
		return ""
	}
	return c.failover.getFallbackURL()
}

// SetAuthToken configures an optional Bearer token sent in Authorization headers to the APNs relay.
// When empty, no Authorization header is sent.
func (c *APNsRelayClient) SetAuthToken(token string) {
	if c == nil {
		return
	}
	c.authTokenMu.Lock()
	c.authToken = strings.TrimSpace(token)
	c.authTokenMu.Unlock()
}

// AuthToken returns the configured APNs relay Bearer token, if any.
func (c *APNsRelayClient) AuthToken() string {
	if c == nil {
		return ""
	}
	c.authTokenMu.RLock()
	defer c.authTokenMu.RUnlock()
	return c.authToken
}

// SetRedact toggles strict push redaction (stripping gateway labels/subtitles on outgoing APNs payloads).
func (c *APNsRelayClient) SetRedact(enabled bool) {
	if c == nil {
		return
	}
	c.redactMu.Lock()
	c.redact = enabled
	c.redactMu.Unlock()
}

// Redact reports whether strict push redaction is active on this APNs relay client.
func (c *APNsRelayClient) Redact() bool {
	if c == nil {
		return false
	}
	c.redactMu.RLock()
	defer c.redactMu.RUnlock()
	return c.redact
}

// NewAPNsRelayClient creates an APNsRelayClient bound to relayURL and store.
func NewAPNsRelayClient(relayURL string, store *PushDeviceStore) *APNsRelayClient {
	relayURL = strings.TrimRight(strings.TrimSpace(relayURL), "/")
	if relayURL == "" {
		relayURL = config.DefaultAPNSRelayURL
	}
	c := &APNsRelayClient{
		relayURL: relayURL,
		store:    store,
		nowFunc:  time.Now,
		alertSem: make(chan struct{}, 8),
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				MaxIdleConns:        16,
				MaxIdleConnsPerHost: 8,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
	c.failover = newRelayFailover(relayURL, "", c.now)
	return c
}

// Store returns the underlying PushDeviceStore.
func (c *APNsRelayClient) Store() *PushDeviceStore {
	return c.store
}

// RelayURL returns the configured relay base URL.
func (c *APNsRelayClient) RelayURL() string {
	return c.relayURL
}

// HasAlertTargets reports whether at least one iOS device is subscribed to APNs alerts.
func (c *APNsRelayClient) HasAlertTargets() bool {
	return c != nil && c.store != nil && c.store.HasAlertTargets()
}

// HasLiveActivityTargets reports whether at least one iOS device is subscribed to Live Activity pushes.
func (c *APNsRelayClient) HasLiveActivityTargets() bool {
	return c != nil && c.store != nil && c.store.HasLiveActivityTargets()
}

// Send implements NotificationSender, broadcasting an alert or silent background notification to all registered iOS devices.
func (c *APNsRelayClient) Send(ctx context.Context, payload PushPayload) error {
	if c == nil || c.store == nil {
		return nil
	}
	targets := c.store.ListAlertTargets()
	if len(targets) == 0 {
		return nil
	}

	cascadeID := strings.TrimSpace(payload.CascadeID)
	if cascadeID == "" {
		cascadeID = extractCascadeIDFromURL(payload.URL)
	}

	if payload.Silent {
		return c.sendBackground(ctx, targets, payload, cascadeID)
	}

	if skipSet := targetHashSet(payload.SkipTargetHashes); len(skipSet) > 0 {
		filtered := make([]APNsAlertTarget, 0, len(targets))
		skipped := 0
		for _, t := range targets {
			if _, skip := skipSet[HashPushTarget("apns", t.Token)]; skip {
				skipped++
				continue
			}
			filtered = append(filtered, t)
		}
		if skipped > 0 {
			slog.Info("[APNs] ⏭️ Skipped duplicate Hub push for devices already delivered directly by node",
				"skipped", skipped, "remaining", len(filtered), "cascade_id", shortID(cascadeID))
		}
		targets = filtered
		if len(targets) == 0 {
			return nil
		}
	}

	interruption := "active"
	if strings.EqualFold(payload.Level, "timeSensitive") || strings.EqualFold(payload.Level, "time-sensitive") {
		interruption = "time-sensitive"
	} else if strings.EqualFold(payload.Level, "passive") {
		interruption = "passive"
	}

	collapseID := ""
	if cascadeID != "" {
		collapseID = sanitizeAPNsCollapseID("cascade-", cascadeID)
	} else if payload.Category == "quota_alert" && strings.TrimSpace(payload.GatewayID) != "" {
		collapseID = sanitizeAPNsCollapseID("quota-", payload.GatewayID)
	}

	cleanTitle := truncateString(SanitizePushText(payload.Title), 80)
	cleanBody := truncateString(SanitizePushText(payload.Body), 240)

	var (
		wg    sync.WaitGroup
		errCh = make(chan error, len(targets))
	)

	sem := c.alertSem
	if sem == nil {
		sem = make(chan struct{}, 8)
	}

	for _, target := range targets {
		wg.Add(1)
		go func(t APNsAlertTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}
			targetTitle := cleanTitle
			targetBody := cleanBody
			if payload.Localize != nil && t.Lang != "" {
				locTitle, locBody := payload.Localize(t.Lang)
				if locTitle != "" {
					targetTitle = truncateString(SanitizePushText(locTitle), 80)
				}
				if locBody != "" {
					targetBody = truncateString(SanitizePushText(locBody), 240)
				}
			}
			targetSubtitle := ""
			threadID := "multigravity"
			rcHost := strings.TrimSpace(payload.RemoteHost)
			if !c.Redact() && rcHost != "" {
				targetSubtitle = truncateString(SanitizePushText(rcHost), 32)
			}
			if t.ShowGatewayLabel {
				if !c.Redact() && targetSubtitle == "" {
					lbl := strings.TrimSpace(t.GatewayLabel)
					if lbl == "" {
						lbl = strings.TrimSpace(payload.GatewayName)
					}
					if lbl != "" {
						targetSubtitle = truncateString(SanitizePushText(lbl), 32)
					}
				}
				if gw := strings.TrimSpace(payload.GatewayID); gw != "" {
					threadID = "multigravity-" + gw
				}
			}
			if !c.Redact() {
				payloadSubtitle := ""
				if payload.LocalizeSubtitle != nil && t.Lang != "" {
					payloadSubtitle = strings.TrimSpace(payload.LocalizeSubtitle(t.Lang))
				}
				if payloadSubtitle == "" {
					payloadSubtitle = strings.TrimSpace(payload.Subtitle)
				}
				if payloadSubtitle != "" {
					cleanSub := SanitizePushText(payloadSubtitle)
					if targetSubtitle != "" {
						targetSubtitle = truncateString(targetSubtitle+" · "+cleanSub, 64)
					} else {
						targetSubtitle = truncateString(cleanSub, 64)
					}
				}
			}
			apnsURL := strings.TrimSpace(payload.URL)
			if !isAppDeepLinkURL(apnsURL) {
				apnsURL = ""
			}
			req := APNsRelayAlertRequest{
				DeviceToken:       t.Token,
				Env:               t.Env,
				TopicSuffix:       t.TopicSuffix,
				Title:             targetTitle,
				Subtitle:          targetSubtitle,
				Body:              targetBody,
				Sound:             resolveAlertSound(t, payload),
				InterruptionLevel: interruption,
				ThreadID:          threadID,
				CollapseID:        collapseID,
				Category:          payload.Category,
				CascadeID:         cascadeID,
				GatewayID:         strings.TrimSpace(payload.GatewayID),
				URL:               apnsURL,
			}
			resp, err := c.postRelay(ctx, "/v1/push/alert", req, true)
			if err != nil {
				errCh <- err
				return
			}
			if resp.Unregistered {
				slog.Info("[APNs] 🧹 Clearing unregistered alert device token", "device_id", t.DeviceID, "reason", resp.Reason)
				c.store.ClearAlertToken(t.DeviceID, t.Token)
				return
			}
			if !resp.OK {
				errCh <- fmt.Errorf("apns alert rejected (%d %s)", resp.Status, resp.Reason)
				return
			}
			recordDeliveredTarget(ctx, HashPushTarget("apns", t.Token))
			slog.Info(fmt.Sprintf("[APNs] 🚀 推送成功: %s", targetTitle), "device_id", t.DeviceID, "env", t.Env)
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

func (c *APNsRelayClient) sendBackground(ctx context.Context, targets []APNsAlertTarget, payload PushPayload, cascadeID string) error {
	if c.isCriticalRateLimited() {
		return fmt.Errorf("apns critical rate limited; retry later")
	}
	action := strings.TrimSpace(payload.Action)
	if action == "" {
		action = strings.TrimSpace(payload.Category)
	}
	if action == "" {
		return nil
	}

	collapseID := ""
	if cascadeID != "" {
		collapseID = sanitizeAPNsCollapseID("dismiss-", cascadeID)
	}

	var (
		wg    sync.WaitGroup
		errCh = make(chan error, len(targets))
	)
	sem := c.alertSem
	if sem == nil {
		sem = make(chan struct{}, 8)
	}

	for _, target := range targets {
		wg.Add(1)
		go func(t APNsAlertTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}
			req := APNsRelayBackgroundRequest{
				DeviceToken: t.Token,
				Env:         t.Env,
				TopicSuffix: t.TopicSuffix,
				Action:      action,
				CascadeID:   cascadeID,
				GatewayID:   strings.TrimSpace(payload.GatewayID),
				CollapseID:  collapseID,
			}
			resp, err := c.postRelay(ctx, "/v1/push/background", req, false)
			if err != nil {
				errCh <- err
				return
			}
			if resp.Unregistered {
				slog.Info("[APNs] 🧹 Clearing unregistered alert device token", "device_id", t.DeviceID, "reason", resp.Reason)
				c.store.ClearAlertToken(t.DeviceID, t.Token)
				return
			}
			if resp.Status == http.StatusNotFound {
				// Graceful degradation if pointed at an older self-hosted APNs relay without /v1/push/background.
				slog.Debug("[APNs] relay does not support /v1/push/background yet", "device_id", t.DeviceID)
				return
			}
			if !resp.OK {
				errCh <- fmt.Errorf("apns background %s rejected (%d %s)", action, resp.Status, resp.Reason)
				return
			}
			slog.Info("[APNs] 🧹 静默推送成功", "action", action, "cascade_id", shortID(cascadeID), "device_id", t.DeviceID, "env", t.Env)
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

func (c *APNsRelayClient) now() time.Time {
	if c != nil && c.nowFunc != nil {
		return c.nowFunc()
	}
	return time.Now()
}

func (c *APNsRelayClient) isRoutineRateLimited() bool {
	c.rateMu.Lock()
	defer c.rateMu.Unlock()
	now := c.now()
	return (!c.routineRateLimitUntil.IsZero() && now.Before(c.routineRateLimitUntil)) ||
		(!c.criticalRateLimitUntil.IsZero() && now.Before(c.criticalRateLimitUntil))
}

func (c *APNsRelayClient) isCriticalRateLimited() bool {
	c.rateMu.Lock()
	defer c.rateMu.Unlock()
	now := c.now()
	return !c.criticalRateLimitUntil.IsZero() && now.Before(c.criticalRateLimitUntil)
}

func (c *APNsRelayClient) markRateLimited(critical bool, d time.Duration) {
	c.rateMu.Lock()
	defer c.rateMu.Unlock()
	until := c.now().Add(d)
	if critical {
		if until.After(c.criticalRateLimitUntil) {
			c.criticalRateLimitUntil = until
		}
		if until.After(c.routineRateLimitUntil) {
			c.routineRateLimitUntil = until
		}
		return
	}
	if until.After(c.routineRateLimitUntil) {
		c.routineRateLimitUntil = until
	}
}

func parseAPNsRetryAfter(resp *http.Response, parsed *APNsRelayResponse) time.Duration {
	const (
		defaultRelayBackoff = 15 * time.Second
		defaultAPNsBackoff  = 60 * time.Second
		minBackoff          = 5 * time.Second
		maxBackoff          = 10 * time.Minute
	)
	clamp := func(sec int) time.Duration {
		d := time.Duration(sec) * time.Second
		if d < minBackoff {
			return minBackoff
		}
		if d > maxBackoff {
			return maxBackoff
		}
		return d
	}
	if parsed != nil && parsed.RetryAfter > 0 {
		return clamp(parsed.RetryAfter)
	}
	if resp != nil {
		if raw := strings.TrimSpace(resp.Header.Get("Retry-After")); raw != "" {
			if sec, err := strconv.Atoi(raw); err == nil && sec > 0 {
				return clamp(sec)
			}
		}
	}
	if parsed != nil && strings.EqualFold(strings.TrimSpace(parsed.Source), "apns") {
		return defaultAPNsBackoff
	}
	return defaultRelayBackoff
}

// apnsRejectedError preserves the HTTP status code and APNs reason when a non-unregistered push is rejected.
type apnsRejectedError struct {
	Event  string
	Status int
	Reason string
}

func (e *apnsRejectedError) Error() string {
	return fmt.Sprintf("apns live-activity %s rejected (%d %s)", e.Event, e.Status, e.Reason)
}

func (e *apnsRejectedError) IsNonRateLimitClientError() bool {
	return e != nil && e.Status >= 400 && e.Status < 500 && e.Status != http.StatusTooManyRequests
}

// SendLiveActivity sends a single Live Activity start/update/end push to a specific target and cleans up stale tokens on 410.
func (c *APNsRelayClient) SendLiveActivity(ctx context.Context, target APNsLiveActivityTarget, req APNsLiveActivityRequest) error {
	if c == nil || c.store == nil {
		return nil
	}
	isRoutine := req.Event == "update" && req.Priority == 5
	if req.Event != "end" {
		if isRoutine && c.isRoutineRateLimited() {
			return fmt.Errorf("apns relay routine rate-limited, backing off")
		}
		if !isRoutine && c.isCriticalRateLimited() {
			return fmt.Errorf("apns relay rate-limited, backing off")
		}
	}
	req.PushToken = target.Token
	req.Env = target.Env

	resp, err := c.postRelay(ctx, "/v1/push/live-activity", req, !isRoutine)
	if err != nil {
		return err
	}
	if resp.Unregistered {
		if target.IsStart {
			slog.Info("[APNs] 🧹 Clearing unregistered push-to-start token", "device_id", target.DeviceID, "reason", resp.Reason)
			c.store.ClearLiveActivityStartToken(target.DeviceID, target.Token)
		} else {
			slog.Info("[APNs] 🧹 Clearing stale Live Activity token", "device_id", target.DeviceID, "cascade_id", shortID(target.CascadeID), "reason", resp.Reason)
			c.store.RemoveLiveActivityTokenIfMatch(target.DeviceID, target.CascadeID, target.Token)
		}
		return errAPNsTokenUnregistered
	}
	if !resp.OK {
		return &apnsRejectedError{
			Event:  req.Event,
			Status: resp.Status,
			Reason: resp.Reason,
		}
	}
	return nil
}

func (c *APNsRelayClient) postRelay(ctx context.Context, path string, body any, critical bool) (*APNsRelayResponse, error) {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal apns relay payload: %w", err)
	}

	candidates := []string{c.relayURL}
	if c.failover != nil {
		candidates = c.failover.candidateBaseURLs()
	}

	if len(candidates) > 1 {
		return c.postRelayWithFailover(ctx, candidates, path, bodyBytes, critical)
	}
	return c.postRelaySingle(ctx, candidates[0], path, bodyBytes, critical)
}

func (c *APNsRelayClient) postRelayWithFailover(ctx context.Context, candidates []string, path string, bodyBytes []byte, critical bool) (*APNsRelayResponse, error) {
	primaryURL := c.relayURL
	if c.failover != nil {
		primaryURL = c.failover.getPrimaryURL()
	}

	var lastErr error
	var lastResp *APNsRelayResponse
	for idx, baseURL := range candidates {
		if err := validatePushEndpointURL(baseURL); err != nil {
			if idx == 0 && len(candidates) > 1 {
				lastErr = err
				continue
			}
			return nil, err
		}

		parsed, rawResp, reqErr := c.doRelayOnce(ctx, baseURL+path, bodyBytes)
		if reqErr != nil {
			lastErr = reqErr
			if ctx.Err() != nil || strings.Contains(reqErr.Error(), "redirect blocked") {
				return nil, reqErr
			}
			if baseURL == primaryURL && c.failover != nil {
				c.failover.markPrimaryFailed()
			}
			if idx+1 < len(candidates) {
				slog.Warn("[APNs] primary push relay failed, failing over to standby relay", "path", path, "err", reqErr)
				continue
			}
			return nil, reqErr
		}

		if isFailoverStatus(rawResp.StatusCode) {
			lastResp = parsed
			lastErr = fmt.Errorf("apns relay server error %d: %s", rawResp.StatusCode, strings.TrimSpace(parsed.Error))
			if baseURL == primaryURL && c.failover != nil {
				c.failover.markPrimaryFailed()
			}
			if idx+1 < len(candidates) {
				slog.Warn("[APNs] primary push relay returned outage status, failing over to standby relay", "path", path, "status", rawResp.StatusCode)
				continue
			}
			return parsed, nil
		}

		if baseURL == primaryURL && c.failover != nil {
			c.failover.markPrimaryHealthy()
		}
		return c.finalizeRelayResponse(rawResp, parsed, critical), nil
	}
	if lastResp != nil {
		return lastResp, nil
	}
	return nil, lastErr
}

func (c *APNsRelayClient) postRelaySingle(ctx context.Context, baseURL, path string, bodyBytes []byte, critical bool) (*APNsRelayResponse, error) {
	if err := validatePushEndpointURL(baseURL); err != nil {
		return nil, err
	}

	endpoint := baseURL + path
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(700 * time.Millisecond):
			}
		}

		parsed, rawResp, reqErr := c.doRelayOnce(ctx, endpoint, bodyBytes)
		if reqErr != nil {
			if strings.Contains(reqErr.Error(), "redirect blocked") || ctx.Err() != nil {
				return nil, reqErr
			}
			lastErr = reqErr
			slog.Warn("[APNs] relay request failed", "path", path, "attempt", attempt+1, "err", reqErr)
			continue
		}

		if rawResp.StatusCode >= 500 && attempt == 0 {
			lastErr = fmt.Errorf("apns relay server error %d: %s", rawResp.StatusCode, strings.TrimSpace(parsed.Error))
			continue
		}
		return c.finalizeRelayResponse(rawResp, parsed, critical), nil
	}
	return nil, lastErr
}

func (c *APNsRelayClient) doRelayOnce(ctx context.Context, endpoint string, bodyBytes []byte) (*APNsRelayResponse, *http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, nil, fmt.Errorf("create apns relay request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if tok := c.AuthToken(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, nil, err
	}

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, nil, fmt.Errorf("apns relay redirect blocked (%d)", resp.StatusCode)
	}

	var parsed APNsRelayResponse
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
	if parsed.Error == "" && resp.StatusCode >= 500 {
		parsed.Error = truncateString(SanitizePushText(strings.TrimSpace(string(respBody))), 240)
	}
	return &parsed, resp, nil
}

func (c *APNsRelayClient) finalizeRelayResponse(resp *http.Response, parsed *APNsRelayResponse, critical bool) *APNsRelayResponse {
	if resp.StatusCode == http.StatusOK {
		parsed.OK = true
		return parsed
	}
	if resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode == http.StatusForbidden && parsed.Reason == "") {
		backoff := parseAPNsRetryAfter(resp, parsed)
		escalateCritical := critical || strings.EqualFold(strings.TrimSpace(parsed.Source), "apns")
		c.markRateLimited(escalateCritical, backoff)
		if parsed.Reason == "" {
			parsed.Reason = "TooManyRequests"
		}
	}
	if resp.StatusCode == http.StatusGone || isPermanentTokenRejection(parsed.Reason) {
		parsed.Unregistered = true
	}
	return parsed
}

func isPermanentTokenRejection(reason string) bool {
	switch strings.TrimSpace(reason) {
	case "Unregistered", "BadDeviceToken", "DeviceTokenNotForTopic", "BadEnvironmentKeyInToken", "TopicDisallowed", "ExpiredToken":
		return true
	default:
		return false
	}
}

func extractCascadeIDFromURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	// Expected format: antigravity://cascade/<cascadeID>?action=review
	const marker = "://cascade/"
	idx := strings.Index(rawURL, marker)
	if idx == -1 {
		return ""
	}
	rest := rawURL[idx+len(marker):]
	if q := strings.IndexAny(rest, "?#/"); q != -1 {
		rest = rest[:q]
	}
	return strings.TrimSpace(rest)
}

func resolveAlertSound(target APNsAlertTarget, payload PushPayload) string {
	var raw string
	switch payload.Category {
	case "antigravity_action", "antigravity_action_high", "antigravity_action_review", "antigravity_action_question", "antigravity_proceed":
		raw = target.SoundAction
		if raw == "" {
			raw = payload.Sound
		}
		if raw == "" {
			raw = "alarm"
		}
	case "antigravity_complete", "antigravity_auto_compact":
		raw = target.SoundComplete
		if raw == "" {
			raw = payload.Sound
		}
		if raw == "" {
			raw = "glass"
		}
	case "antigravity_error", "antigravity_stall", "cockpit_alert", "task_stall_alert", "cache_miss_alert":
		raw = target.SoundError
		if raw == "" {
			raw = payload.Sound
		}
		if raw == "" {
			raw = "suspense"
		}
	case "quota_alert":
		if strings.EqualFold(payload.Level, "timeSensitive") || strings.EqualFold(payload.Level, "time-sensitive") {
			raw = target.SoundAction
			if raw == "" {
				raw = payload.Sound
			}
			if raw == "" {
				raw = "alarm"
			}
		} else {
			raw = payload.Sound
		}
	default:
		raw = payload.Sound
	}
	return formatAPNSSound(raw)
}

func formatAPNSSound(raw string) string {
	clean := normalizeSoundPreference(raw)
	switch clean {
	case "", "default":
		return "default"
	case "silence", "none":
		return "silence.caf"
	case "failure":
		return "suspense.caf"
	default:
		return clean + ".caf"
	}
}
