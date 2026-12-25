package pushrelay

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// RelayVersion is reported by GET /healthz for diagnostics.
	RelayVersion    = "1.4.0"
	maxRequestBytes = 8 * 1024
	maxFCMDataKeys  = 32
)

var (
	hexTokenRe        = regexp.MustCompile(`^[0-9a-fA-F]{64,256}$`)
	fcmTokenRe        = regexp.MustCompile(`^[A-Za-z0-9:_-]{20,512}$`)
	safeAppSchemeRe   = regexp.MustCompile(`^(?:agy|antigravity|multigravity)://[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+$`)
	safeBGActionRe    = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9_.-]{0,63}$`)
	safeGatewayIDRe   = regexp.MustCompile(`^[a-zA-Z0-9_-]{4,64}$`)
	safeFCMDataKeyRe  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	safeCollapseKeyRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)
)

const maxRawCollapseIDBytes = 256

func hasControlChar(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// normalizeAPNsCollapseID validates and normalizes an optional APNs collapse_id.
// Control characters (CR/LF/NUL/etc.) and oversized payloads (>256 bytes) are rejected
// with ok=false (HTTP 400) to block header injection. Valid keys matching safeCollapseKeyRe
// pass through unchanged; benign printable legacy keys (e.g. <=v1.3.8 gateways forwarding
// slash/space/Unicode/>64-byte IDs) are deterministically hashed to "norm-<32hex>" so the
// push still coalesces at APNs and legacy gateways exit EndSession 4xx retry loops cleanly.
func normalizeAPNsCollapseID(raw string) (string, bool) {
	if hasControlChar(raw) {
		return "", false
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", true
	}
	if len(trimmed) > maxRawCollapseIDBytes {
		return "", false
	}
	if safeCollapseKeyRe.MatchString(trimmed) {
		return trimmed, true
	}
	sum := sha256.Sum256([]byte(trimmed))
	return "norm-" + hex.EncodeToString(sum[:16]), true
}

// defaultCloudflareCIDRs lists Cloudflare's published edge proxy IPv4/IPv6 ranges so
// CF-Connecting-IP is trusted only when the TCP peer is actually Cloudflare or listed
// in Config.TrustedProxyCIDRs.
var defaultCloudflareCIDRs = mustParseCIDRs([]string{
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
})

func mustParseCIDRs(raws []string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(raws))
	for _, r := range raws {
		_, n, err := net.ParseCIDR(r)
		if err == nil && n != nil {
			out = append(out, n)
		}
	}
	return out
}

// APNsConfig holds Apple APNs ES256 signing credentials.
type APNsConfig struct {
	PrivateKeyPEM  string
	KeyID          string
	TeamID         string
	BundleID       string
	ProdBaseURL    string // optional override for tests
	SandboxBaseURL string // optional override for tests
}

// FCMConfig holds Google Firebase Service Account credentials for FCM HTTP v1.
type FCMConfig struct {
	ServiceAccountJSON string
	TokenURL           string // optional override for tests
	APIBaseURL         string // optional override for tests
}

// Config configures the unified stateless APNs + FCM push relay server.
type Config struct {
	NodeName          string
	AuthToken         string
	APNs              APNsConfig
	FCM               FCMConfig
	TrustedProxyCIDRs []*net.IPNet
	HTTPClient        *http.Client
	NowFunc           func() time.Time
	Logger            *slog.Logger
	StatsInterval     time.Duration
}

// Server serves stateless APNs and FCM HTTP v1 push relay endpoints with zero persistence.
type Server struct {
	nodeName          string
	authTokenHash     [32]byte
	hasAuthToken      bool
	apns              *apnsDispatcher
	fcm               *fcmDispatcher
	throttle          *throttleStore
	trustedProxyCIDRs []*net.IPNet
	ownedTransport    *http.Transport
	nowFunc           func() time.Time
	logger            *slog.Logger
	stats             *pushStatsCollector
	statsStopCh       chan struct{}
	statsDoneCh       chan struct{}
	closeOnce         sync.Once
}

// NewServer initializes a stateless push relay handler supporting APNs and/or FCM HTTP v1.
func NewServer(cfg Config) (*Server, error) {
	nowFunc := cfg.NowFunc
	if nowFunc == nil {
		nowFunc = time.Now
	}
	var ownedTransport *http.Transport
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		ownedTransport = &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   5 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
			},
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   32,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 8 * time.Second,
		}
		httpClient = &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
			Transport: ownedTransport,
		}
	}

	apnsDisp, err := newAPNsDispatcher(cfg.APNs, httpClient, nowFunc)
	if err != nil {
		return nil, err
	}
	fcmDisp, err := newFCMDispatcher(cfg.FCM, httpClient, nowFunc)
	if err != nil {
		return nil, err
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	s := &Server{
		nodeName:          strings.TrimSpace(cfg.NodeName),
		apns:              apnsDisp,
		fcm:               fcmDisp,
		throttle:          newThrottleStore(nowFunc),
		trustedProxyCIDRs: append(append([]*net.IPNet(nil), defaultCloudflareCIDRs...), cfg.TrustedProxyCIDRs...),
		ownedTransport:    ownedTransport,
		nowFunc:           nowFunc,
		logger:            logger,
		stats:             newPushStatsCollector(nowFunc()),
	}
	if tok := strings.TrimSpace(cfg.AuthToken); tok != "" {
		s.authTokenHash = sha256.Sum256([]byte(tok))
		s.hasAuthToken = true
	}
	if cfg.StatsInterval > 0 {
		s.startStatsLoop(cfg.StatsInterval)
	}
	return s, nil
}

// APNsConfigured reports whether Apple APNs signing is enabled.
func (s *Server) APNsConfigured() bool { return s != nil && s.apns != nil }

// FCMConfigured reports whether Google FCM HTTP v1 signing is enabled.
func (s *Server) FCMConfigured() bool { return s != nil && s.fcm != nil }

// ServeHTTP dispatches push relay endpoints.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && (r.URL.Path == "/" || r.URL.Path == "/healthz") {
		apnsOK := s.APNsConfigured()
		fcmOK := s.FCMConfigured()
		configured := apnsOK || fcmOK
		status := "unconfigured"
		if configured {
			status = "ok"
		}
		resp := map[string]any{
			"status":          status,
			"service":         "Multigravity Unified Stateless Push Relay",
			"version":         RelayVersion,
			"configured":      configured,
			"apns_configured": apnsOK,
			"fcm_configured":  fcmOK,
		}
		if s.nodeName != "" {
			resp["node"] = s.nodeName
		}
		writeJSON(w, http.StatusOK, resp, nil)
		return
	}

	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"}, nil)
		return
	}

	if route := classifyPushRoute(r.URL.Path); route != pushRouteUnknown {
		tracker := &pushResponseTracker{ResponseWriter: w}
		w = tracker
		defer func() {
			s.stats.recordRequest(route, tracker.status, tracker.coalesced, tracker.errOrigin, tracker.errReason)
		}()
	}

	if !s.verifyAuth(r) {
		markResponseErrorReason(w, "local", "unauthorized")
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"}, nil)
		return
	}

	clientIP := s.extractClientIP(r)
	if !s.throttle.checkIPBucket(clientIP, "g", ipGlobalAbuseMaxPerWin) {
		writeRelayRateLimited(w, "RelayRateLimited", relayBurstRetryAfterSec)
		return
	}

	if r.ContentLength > maxRequestBytes {
		markResponseErrorReason(w, "local", "body_too_large")
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "payload too large"}, nil)
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBytes+1))
	if err != nil {
		markResponseErrorReason(w, "local", "body_read_failed")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "failed to read request body"}, nil)
		return
	}
	if len(rawBody) > maxRequestBytes {
		markResponseErrorReason(w, "local", "body_too_large")
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": "payload too large"}, nil)
		return
	}

	switch r.URL.Path {
	case "/v1/push/alert":
		s.handleAPNsAlert(w, r, rawBody, clientIP)
	case "/v1/push/background":
		s.handleAPNsBackground(w, r, rawBody, clientIP)
	case "/v1/push/live-activity":
		s.handleAPNsLiveActivity(w, r, rawBody, clientIP)
	case "/v1/push/fcm":
		s.handleFCM(w, r, rawBody, clientIP)
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"}, nil)
	}
}

func (s *Server) verifyAuth(r *http.Request) bool {
	if !s.hasAuthToken {
		return true
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) < 7 || !strings.EqualFold(auth[:7], "Bearer ") {
		return false
	}
	candidate := strings.TrimSpace(auth[7:])
	if candidate == "" {
		return false
	}
	sum := sha256.Sum256([]byte(candidate))
	return subtle.ConstantTimeCompare(sum[:], s.authTokenHash[:]) == 1
}

func (s *Server) isTrustedProxyPeer(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil && h != "" {
		host = h
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, cidr := range s.trustedProxyCIDRs {
		if cidr != nil && cidr.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) extractClientIP(r *http.Request) string {
	if s.isTrustedProxyPeer(r.RemoteAddr) && strings.TrimSpace(r.Header.Get("CF-Ray")) != "" {
		if vals := r.Header.Values("CF-Connecting-IP"); len(vals) == 1 {
			if cf := strings.TrimSpace(vals[0]); cf != "" {
				if parsed := net.ParseIP(strings.Trim(cf, "[]")); parsed != nil {
					return parsed.String()
				}
			}
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(strings.TrimSpace(r.RemoteAddr), "[]")
}

func isSafePushTargetURL(raw string) bool {
	if hasControlChar(raw) {
		return false
	}
	u := strings.TrimSpace(raw)
	if u == "" || len(u) > 512 {
		return false
	}
	if strings.ContainsRune(u, '\\') || strings.Contains(u, "..") {
		return false
	}
	if strings.HasPrefix(u, "/") {
		return !strings.HasPrefix(u, "//")
	}
	return safeAppSchemeRe.MatchString(u)
}

func resolveAPNsTopic(bundleID, rawSuffix string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(rawSuffix)) {
	case "":
		return bundleID, true
	case ".watchkitapp":
		return bundleID + ".watchkitapp", true
	default:
		return "", false
	}
}

func (s *Server) handleAPNsAlert(w http.ResponseWriter, r *http.Request, rawBody []byte, clientIP string) {
	if s.apns == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "apns relay not configured"}, nil)
		return
	}

	var body struct {
		DeviceToken       string `json:"device_token"`
		Env               string `json:"env"`
		TopicSuffix       string `json:"topic_suffix"`
		Title             string `json:"title"`
		Subtitle          string `json:"subtitle"`
		Body              string `json:"body"`
		Sound             string `json:"sound"`
		InterruptionLevel string `json:"interruption_level"`
		Badge             *int   `json:"badge"`
		ThreadID          string `json:"thread_id"`
		CollapseID        string `json:"collapse_id"`
		Category          string `json:"category"`
		CascadeID         string `json:"cascade_id"`
		GatewayID         string `json:"gateway_id"`
		URL               string `json:"url"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		markResponseErrorReason(w, "local", "invalid_json")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json"}, nil)
		return
	}

	deviceToken := strings.ToLower(strings.TrimSpace(body.DeviceToken))
	if !hexTokenRe.MatchString(deviceToken) {
		markResponseErrorReason(w, "local", "invalid_device_token")
		writeInvalidToken(w, "invalid device_token", "BadDeviceToken")
		return
	}
	apnsTopic, ok := resolveAPNsTopic(s.apns.bundleID, body.TopicSuffix)
	if !ok {
		markResponseErrorReason(w, "local", "disallowed_topic_suffix")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "disallowed topic_suffix"}, nil)
		return
	}
	collapseID, ok := normalizeAPNsCollapseID(body.CollapseID)
	if !ok {
		markResponseErrorReason(w, "local", "invalid_collapse_id")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid collapse_id"}, nil)
		return
	}
	title := strings.TrimSpace(body.Title)
	bodyText := strings.TrimSpace(body.Body)
	if title == "" && bodyText == "" {
		markResponseErrorReason(w, "local", "missing_title_body")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "title or body is required"}, nil)
		return
	}
	targetURL := strings.TrimSpace(body.URL)
	if targetURL != "" && !isSafePushTargetURL(targetURL) {
		markResponseErrorReason(w, "local", "disallowed_url")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "disallowed url scheme (only relative '/' or app deep-links permitted)"}, nil)
		return
	}

	if !s.throttle.checkIPBucket(clientIP, "c", ipCriticalMaxPerWin) {
		writeRelayRateLimited(w, "RelayRateLimited", relayBurstRetryAfterSec)
		return
	}
	dec := s.throttle.checkToken("a", deviceToken, "alert", "10", "")
	if dec.Action == actionRateLimit {
		writeRelayRateLimited(w, dec.Reason, dec.RetryAfter)
		return
	}

	alert := map[string]any{}
	if title != "" {
		alert["title"] = title
	}
	if sub := strings.TrimSpace(body.Subtitle); sub != "" {
		alert["subtitle"] = sub
	}
	if bodyText != "" {
		alert["body"] = bodyText
	}

	sound := strings.TrimSpace(body.Sound)
	if sound == "" {
		sound = "default"
	}
	aps := map[string]any{
		"alert": alert,
		"sound": sound,
	}
	if lvl := normalizeInterruptionLevel(body.InterruptionLevel); lvl != "" {
		aps["interruption-level"] = lvl
	}
	if body.Badge != nil && *body.Badge >= 0 {
		aps["badge"] = *body.Badge
	}
	if tid := strings.TrimSpace(body.ThreadID); tid != "" {
		aps["thread-id"] = tid
	}
	if cat := strings.TrimSpace(body.Category); cat != "" {
		aps["category"] = cat
	}

	apnsPayload := map[string]any{"aps": aps}
	if cid := strings.TrimSpace(body.CascadeID); cid != "" {
		apnsPayload["cascadeId"] = cid
	}
	if gw := strings.TrimSpace(body.GatewayID); safeGatewayIDRe.MatchString(gw) {
		apnsPayload["gatewayId"] = gw
	}
	if targetURL != "" {
		apnsPayload["url"] = targetURL
	}
	if cat := strings.TrimSpace(body.Category); cat != "" {
		apnsPayload["category"] = cat
	}

	payloadBytes, err := json.Marshal(apnsPayload)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "marshal apns payload failed"}, nil)
		return
	}
	if len(payloadBytes) > maxAPNsPayloadBytes {
		markResponseErrorReason(w, "local", "payload_too_large")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "apns payload exceeds 4KB limit"}, nil)
		return
	}

	apnsEnv := normalizeAPNsEnv(body.Env)
	extraHeaders := map[string]string{
		"apns-push-type":  "alert",
		"apns-topic":      apnsTopic,
		"apns-priority":   "10",
		"apns-expiration": strconv.FormatInt(s.nowFunc().Unix()+apnsTTLAlertSec, 10),
	}
	if collapseID != "" {
		extraHeaders["apns-collapse-id"] = collapseID
	}

	start := s.nowFunc()
	status, out, hdrs := s.apns.dispatch(r.Context(), apnsEnv, deviceToken, extraHeaders, payloadBytes)
	s.stats.recordUpstream(pushUpstreamAPNs, s.nowFunc().Sub(start))
	markUpstreamErrorIf4xx(w, "apns", status, out)
	writeJSON(w, status, out, hdrs)
}

func (s *Server) handleAPNsBackground(w http.ResponseWriter, r *http.Request, rawBody []byte, clientIP string) {
	if s.apns == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "apns relay not configured"}, nil)
		return
	}

	var body struct {
		DeviceToken string `json:"device_token"`
		Env         string `json:"env"`
		TopicSuffix string `json:"topic_suffix"`
		Action      string `json:"action"`
		CascadeID   string `json:"cascade_id"`
		GatewayID   string `json:"gateway_id"`
		CollapseID  string `json:"collapse_id"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		markResponseErrorReason(w, "local", "invalid_json")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json"}, nil)
		return
	}

	deviceToken := strings.ToLower(strings.TrimSpace(body.DeviceToken))
	if !hexTokenRe.MatchString(deviceToken) {
		markResponseErrorReason(w, "local", "invalid_device_token")
		writeInvalidToken(w, "invalid device_token", "BadDeviceToken")
		return
	}
	apnsTopic, ok := resolveAPNsTopic(s.apns.bundleID, body.TopicSuffix)
	if !ok {
		markResponseErrorReason(w, "local", "disallowed_topic_suffix")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "disallowed topic_suffix"}, nil)
		return
	}
	action := strings.TrimSpace(body.Action)
	if !safeBGActionRe.MatchString(action) {
		markResponseErrorReason(w, "local", "invalid_action")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid or missing action"}, nil)
		return
	}

	apnsEnv := normalizeAPNsEnv(body.Env)
	bgCascadeID := strings.TrimSpace(body.CascadeID)
	if len(bgCascadeID) > 128 {
		bgCascadeID = bgCascadeID[:128]
	}
	bgCollapseID, ok := normalizeAPNsCollapseID(body.CollapseID)
	if !ok {
		markResponseErrorReason(w, "local", "invalid_collapse_id")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid collapse_id"}, nil)
		return
	}
	bgSig := action + "|" + bgCascadeID + "|" + bgCollapseID

	if !s.throttle.checkIPBucket(clientIP, "r", ipRoutineMaxPerWin) {
		markResponseCoalesced(w)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"status":    http.StatusOK,
			"throttled": true,
			"reason":    "coalesced_ip_limit",
			"env":       apnsEnv,
		}, nil)
		return
	}

	dec := s.throttle.checkToken("bg", deviceToken, "background", "5", bgSig)
	if dec.Action == actionCoalesce {
		markResponseCoalesced(w)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"status":    http.StatusOK,
			"throttled": true,
			"reason":    dec.Reason,
			"env":       apnsEnv,
		}, nil)
		return
	}
	if dec.Action == actionRateLimit {
		writeRelayRateLimited(w, dec.Reason, dec.RetryAfter)
		return
	}

	apnsPayload := map[string]any{
		"aps": map[string]any{
			"content-available": 1,
		},
		"action":   action,
		"category": action,
	}
	if bgCascadeID != "" {
		apnsPayload["cascadeId"] = bgCascadeID
	}
	if gw := strings.TrimSpace(body.GatewayID); safeGatewayIDRe.MatchString(gw) {
		apnsPayload["gatewayId"] = gw
	}
	if bgCollapseID != "" {
		apnsPayload["collapseId"] = bgCollapseID
	}

	payloadBytes, err := json.Marshal(apnsPayload)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "marshal apns payload failed"}, nil)
		return
	}
	if len(payloadBytes) > maxAPNsPayloadBytes {
		markResponseErrorReason(w, "local", "payload_too_large")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "apns payload exceeds 4KB limit"}, nil)
		return
	}

	extraHeaders := map[string]string{
		"apns-push-type":  "background",
		"apns-topic":      apnsTopic,
		"apns-priority":   "5",
		"apns-expiration": strconv.FormatInt(s.nowFunc().Unix()+apnsTTLBackgroundSec, 10),
	}
	if bgCollapseID != "" {
		extraHeaders["apns-collapse-id"] = bgCollapseID
	}

	start := s.nowFunc()
	status, out, hdrs := s.apns.dispatch(r.Context(), apnsEnv, deviceToken, extraHeaders, payloadBytes)
	s.stats.recordUpstream(pushUpstreamAPNs, s.nowFunc().Sub(start))
	markUpstreamErrorIf4xx(w, "apns", status, out)
	writeJSON(w, status, out, hdrs)
}

func (s *Server) handleAPNsLiveActivity(w http.ResponseWriter, r *http.Request, rawBody []byte, clientIP string) {
	if s.apns == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "apns relay not configured"}, nil)
		return
	}

	var body struct {
		PushToken      string         `json:"push_token"`
		Env            string         `json:"env"`
		Event          string         `json:"event"`
		Priority       any            `json:"priority"`
		Timestamp      int64          `json:"timestamp"`
		StaleDate      int64          `json:"stale_date"`
		DismissalDate  *int64         `json:"dismissal_date"`
		CollapseID     string         `json:"collapse_id"`
		AttributesType string         `json:"attributes_type"`
		Attributes     map[string]any `json:"attributes"`
		ContentState   map[string]any `json:"content_state"`
		InputPushToken bool           `json:"input_push_token"`
		Alert          *struct {
			Title string `json:"title"`
			Body  string `json:"body"`
			Sound string `json:"sound"`
		} `json:"alert"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		markResponseErrorReason(w, "local", "invalid_json")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json"}, nil)
		return
	}

	pushToken := strings.ToLower(strings.TrimSpace(body.PushToken))
	if !hexTokenRe.MatchString(pushToken) {
		markResponseErrorReason(w, "local", "invalid_push_token")
		writeInvalidToken(w, "invalid push_token", "BadDeviceToken")
		return
	}
	event := strings.ToLower(strings.TrimSpace(body.Event))
	if event != "start" && event != "update" && event != "end" {
		markResponseErrorReason(w, "local", "invalid_event")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "event must be start, update, or end"}, nil)
		return
	}
	laCollapseID := ""
	if event != "start" {
		var cidOK bool
		laCollapseID, cidOK = normalizeAPNsCollapseID(body.CollapseID)
		if !cidOK {
			markResponseErrorReason(w, "local", "invalid_collapse_id")
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid collapse_id"}, nil)
			return
		}
	}
	if body.ContentState == nil {
		markResponseErrorReason(w, "local", "missing_content_state")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "content_state object is required"}, nil)
		return
	}

	nowSec := s.nowFunc().Unix()
	ts := body.Timestamp
	if ts <= 0 {
		ts = nowSec
	}
	aps := map[string]any{
		"timestamp":     ts,
		"event":         event,
		"content-state": body.ContentState,
	}

	if event == "start" {
		attrType := strings.TrimSpace(body.AttributesType)
		if attrType == "" || body.Attributes == nil {
			markResponseErrorReason(w, "local", "missing_start_attrs")
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "start event requires attributes_type and attributes"}, nil)
			return
		}
		aps["attributes-type"] = attrType
		aps["attributes"] = body.Attributes
		if body.InputPushToken {
			aps["input-push-token"] = 1
		}
	}
	if body.StaleDate > 0 {
		aps["stale-date"] = body.StaleDate
	}
	if event == "end" && body.DismissalDate != nil && *body.DismissalDate >= 0 {
		aps["dismissal-date"] = *body.DismissalDate
	}
	if body.Alert != nil {
		laAlert := map[string]any{}
		if body.Alert.Title != "" {
			laAlert["title"] = body.Alert.Title
		}
		if body.Alert.Body != "" {
			laAlert["body"] = body.Alert.Body
		}
		if len(laAlert) > 0 {
			laAlert["sound"] = strings.TrimSpace(body.Alert.Sound)
			aps["alert"] = laAlert
		}
	}

	payloadBytes, err := json.Marshal(map[string]any{"aps": aps})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "marshal live activity payload failed"}, nil)
		return
	}
	if len(payloadBytes) > maxAPNsPayloadBytes {
		markResponseErrorReason(w, "local", "payload_too_large")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "live activity payload exceeds 4KB limit"}, nil)
		return
	}

	apnsEnv := normalizeAPNsEnv(body.Env)
	priority := "10"
	switch pv := body.Priority.(type) {
	case float64:
		if int(pv) == 5 {
			priority = "5"
		}
	case string:
		if strings.TrimSpace(pv) == "5" {
			priority = "5"
		}
	}
	isRoutine := event == "update" && priority == "5"

	if isRoutine {
		if !s.throttle.checkIPBucket(clientIP, "r", ipRoutineMaxPerWin) {
			markResponseCoalesced(w)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"status":    http.StatusOK,
				"throttled": true,
				"reason":    "coalesced_ip_limit",
				"env":       apnsEnv,
			}, nil)
			return
		}
	} else {
		if !s.throttle.checkIPBucket(clientIP, "c", ipCriticalMaxPerWin) {
			writeRelayRateLimited(w, "RelayRateLimited", relayBurstRetryAfterSec)
			return
		}
	}

	stateSig := ""
	if event != "end" {
		stateSig = contentStateSignature(body.ContentState)
	}
	dec := s.throttle.checkToken("la", pushToken, event, priority, stateSig)
	if dec.Action == actionCoalesce {
		markResponseCoalesced(w)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"status":    http.StatusOK,
			"throttled": true,
			"reason":    dec.Reason,
			"env":       apnsEnv,
		}, nil)
		return
	}
	if dec.Action == actionRateLimit {
		writeRelayRateLimited(w, dec.Reason, dec.RetryAfter)
		return
	}

	ttlSec := int64(apnsTTLLACriticalSec)
	if isRoutine {
		ttlSec = apnsTTLLARoutineSec
	}
	extraHeaders := map[string]string{
		"apns-push-type":  "liveactivity",
		"apns-topic":      s.apns.bundleID + ".push-type.liveactivity",
		"apns-priority":   priority,
		"apns-expiration": strconv.FormatInt(nowSec+ttlSec, 10),
	}
	if event != "start" && laCollapseID != "" {
		extraHeaders["apns-collapse-id"] = laCollapseID
	}

	start := s.nowFunc()
	status, out, hdrs := s.apns.dispatch(r.Context(), apnsEnv, pushToken, extraHeaders, payloadBytes)
	s.stats.recordUpstream(pushUpstreamAPNs, s.nowFunc().Sub(start))
	markUpstreamErrorIf4xx(w, "apns", status, out)
	writeJSON(w, status, out, hdrs)
}

func (s *Server) handleFCM(w http.ResponseWriter, r *http.Request, rawBody []byte, clientIP string) {
	if s.fcm == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "fcm relay not configured"}, nil)
		return
	}

	var body struct {
		DeviceToken string            `json:"device_token"`
		Priority    string            `json:"priority"` // "high" | "normal"
		TTLSec      int               `json:"ttl_sec"`
		CollapseKey string            `json:"collapse_key"`
		Silent      bool              `json:"silent"`
		Data        map[string]string `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &body); err != nil {
		markResponseErrorReason(w, "local", "invalid_json")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json"}, nil)
		return
	}

	deviceToken := strings.TrimSpace(body.DeviceToken)
	if !fcmTokenRe.MatchString(deviceToken) {
		markResponseErrorReason(w, "local", "invalid_fcm_token")
		writeInvalidToken(w, "invalid device_token", "INVALID_ARGUMENT")
		return
	}
	if len(body.Data) == 0 {
		markResponseErrorReason(w, "local", "missing_data")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "data map is required"}, nil)
		return
	}
	if len(body.Data) > maxFCMDataKeys {
		markResponseErrorReason(w, "local", "too_many_data_keys")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "too many data keys"}, nil)
		return
	}

	cleanData := make(map[string]string, len(body.Data))
	for k, v := range body.Data {
		k = strings.TrimSpace(k)
		if !safeFCMDataKeyRe.MatchString(k) || isReservedFCMDataKey(k) {
			markResponseErrorReason(w, "local", "invalid_data_key")
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid or reserved data key: " + k}, nil)
			return
		}
		cleanData[k] = v
	}

	for _, urlKey := range []string{"url", "deeplink"} {
		if candidate := strings.TrimSpace(cleanData[urlKey]); candidate != "" {
			if !isSafePushTargetURL(candidate) {
				markResponseErrorReason(w, "local", "disallowed_url")
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "disallowed url scheme (only relative '/' or app deep-links permitted)"}, nil)
				return
			}
			cleanData[urlKey] = candidate
		}
	}

	collapseKey := strings.TrimSpace(body.CollapseKey)
	if len(collapseKey) > 64 {
		collapseKey = collapseKey[:64]
	}
	if collapseKey != "" && !safeCollapseKeyRe.MatchString(collapseKey) {
		collapseKey = ""
	}

	isSilent := body.Silent || strings.EqualFold(strings.TrimSpace(cleanData["silent"]), "true")
	if isSilent {
		action := strings.TrimSpace(cleanData["action"])
		if action == "" {
			action = strings.TrimSpace(cleanData["category"])
		}
		if !safeBGActionRe.MatchString(action) {
			markResponseErrorReason(w, "local", "invalid_silent_action")
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid or missing silent action"}, nil)
			return
		}
		cleanData["silent"] = "true"
		if !s.throttle.checkIPBucket(clientIP, "r", ipRoutineMaxPerWin) {
			markResponseCoalesced(w)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"status":    http.StatusOK,
				"throttled": true,
				"reason":    "coalesced_ip_limit",
			}, nil)
			return
		}
		bgSig := action + "|" + strings.TrimSpace(cleanData["cascadeId"]) + "|" + collapseKey
		dec := s.throttle.checkToken("fcm_bg", deviceToken, "background", "5", bgSig)
		if dec.Action == actionCoalesce {
			markResponseCoalesced(w)
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":        true,
				"status":    http.StatusOK,
				"throttled": true,
				"reason":    dec.Reason,
			}, nil)
			return
		}
		if dec.Action == actionRateLimit {
			writeRelayRateLimited(w, dec.Reason, dec.RetryAfter)
			return
		}
	} else {
		if strings.TrimSpace(cleanData["title"]) == "" && strings.TrimSpace(cleanData["body"]) == "" {
			markResponseErrorReason(w, "local", "missing_title_body")
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "data.title or data.body is required"}, nil)
			return
		}
		if !s.throttle.checkIPBucket(clientIP, "c", ipCriticalMaxPerWin) {
			writeRelayRateLimited(w, "RelayRateLimited", relayBurstRetryAfterSec)
			return
		}
		dec := s.throttle.checkToken("fcm_a", deviceToken, "alert", "10", "")
		if dec.Action == actionRateLimit {
			writeRelayRateLimited(w, dec.Reason, dec.RetryAfter)
			return
		}
	}

	androidPriority := "HIGH"
	if strings.EqualFold(strings.TrimSpace(body.Priority), "normal") {
		androidPriority = "NORMAL"
	}

	ttlSec := body.TTLSec
	if isSilent {
		if ttlSec <= 0 {
			ttlSec = apnsTTLBackgroundSec
		}
		if ttlSec < 30 {
			ttlSec = 30
		} else if ttlSec > 3600 {
			ttlSec = 3600
		}
	} else {
		if ttlSec <= 0 {
			ttlSec = apnsTTLAlertSec
		}
		if ttlSec < 60 {
			ttlSec = 60
		} else if ttlSec > 86400 {
			ttlSec = 86400
		}
	}

	// Strictly Data-only message (NO top-level notification block) so Android
	// AntigravityMessagingService.onMessageReceived() always runs in background/killed states.
	envPayload := fcmV1Envelope{
		Message: fcmV1Message{
			Token: deviceToken,
			Data:  cleanData,
			Android: &fcmV1AndroidBlock{
				Priority:    androidPriority,
				TTL:         strconv.Itoa(ttlSec) + "s",
				CollapseKey: collapseKey,
			},
		},
	}

	payloadBytes, err := json.Marshal(envPayload)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "marshal fcm payload failed"}, nil)
		return
	}
	if len(payloadBytes) > maxFCMPayloadBytes {
		markResponseErrorReason(w, "local", "payload_too_large")
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "fcm payload exceeds 4KB limit"}, nil)
		return
	}

	start := s.nowFunc()
	status, out, hdrs := s.fcm.dispatch(r.Context(), payloadBytes)
	s.stats.recordUpstream(pushUpstreamFCM, s.nowFunc().Sub(start))
	markUpstreamErrorIf4xx(w, "fcm", status, out)
	writeJSON(w, status, out, hdrs)
}

func markUpstreamErrorIf4xx(w http.ResponseWriter, origin string, status int, out map[string]any) {
	if status < 400 || status >= 500 || status == http.StatusTooManyRequests {
		return
	}
	reason := ""
	if out != nil {
		if r, ok := out["reason"].(string); ok && strings.TrimSpace(r) != "" {
			reason = strings.TrimSpace(r)
		}
	}
	if reason == "" {
		reason = strconv.Itoa(status)
	}
	markResponseErrorReason(w, origin, reason)
}

func writeInvalidToken(w http.ResponseWriter, errMsg, reason string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"ok":           false,
		"status":       http.StatusBadRequest,
		"error":        errMsg,
		"reason":       reason,
		"source":       "relay",
		"unregistered": true,
	}, nil)
}

func isReservedFCMDataKey(k string) bool {
	lower := strings.ToLower(k)
	if lower == "from" || lower == "message_type" || lower == "collapse_key" {
		return true
	}
	return strings.HasPrefix(lower, "google.") || strings.HasPrefix(lower, "gcm.")
}

func writeRelayRateLimited(w http.ResponseWriter, reason string, retryAfterSec int) {
	if retryAfterSec < 1 {
		retryAfterSec = relayBurstRetryAfterSec
	}
	if reason == "" {
		reason = "RelayRateLimited"
	}
	writeJSON(w, http.StatusTooManyRequests, map[string]any{
		"ok":           false,
		"status":       http.StatusTooManyRequests,
		"reason":       reason,
		"source":       "relay",
		"retry_after":  retryAfterSec,
		"unregistered": false,
	}, map[string]string{
		"Retry-After": strconv.Itoa(retryAfterSec),
	})
}

func writeJSON(w http.ResponseWriter, status int, data any, extraHeaders map[string]string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	for k, v := range extraHeaders {
		w.Header().Set(k, v)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// ErrPushNotConfigured is returned if neither APNs nor FCM credentials are provided when constructing a push relay.
var ErrPushNotConfigured = errors.New("push relay enabled without APNs or FCM credentials")
