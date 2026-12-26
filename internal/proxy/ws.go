package proxy

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/localtls"

	"github.com/gorilla/websocket"
)

// allowedOrigins holds trusted origins loaded from MULTIGRAVITY_ALLOWED_ORIGINS (or ALLOWED_ORIGINS).
// Format: comma-separated list of origins, e.g. "https://my-ddns.example.com,https://[2001:db8::1]:58900"
var allowedOrigins []string

func init() {
	origins := os.Getenv("MULTIGRAVITY_ALLOWED_ORIGINS")
	if origins == "" {
		origins = os.Getenv("ALLOWED_ORIGINS")
	}
	if origins != "" {
		for _, o := range strings.Split(origins, ",") {
			o = strings.TrimSpace(o)
			if o != "" {
				allowedOrigins = append(allowedOrigins, strings.ToLower(o))
			}
		}
	}
}

func isLoopbackHostname(h string) bool {
	h = strings.ToLower(strings.Trim(strings.TrimSpace(h), "[]"))
	if h == "" {
		return false
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "127.0.0.1" || h == "::1" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

func matchesConfiguredOrigin(u *url.URL, raw string) bool {
	if u == nil || u.Hostname() == "" {
		return false
	}
	au, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || au.Hostname() == "" {
		return false
	}
	return strings.EqualFold(au.Scheme, u.Scheme) && strings.EqualFold(au.Host, u.Host)
}

func isConfiguredAllowedOrigin(u *url.URL) bool {
	for _, allowed := range allowedOrigins {
		if matchesConfiguredOrigin(u, allowed) {
			return true
		}
	}
	for _, env := range []string{"MULTIGRAVITY_ALLOWED_ORIGINS", "ALLOWED_ORIGINS"} {
		for _, o := range strings.Split(os.Getenv(env), ",") {
			if matchesConfiguredOrigin(u, o) {
				return true
			}
		}
	}
	return false
}

func extractNormalizedHostname(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			return strings.ToLower(strings.Trim(u.Hostname(), "[]"))
		}
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	return strings.ToLower(strings.Trim(s, "[]"))
}

func resolvedOriginPort(u *url.URL) string {
	if u == nil {
		return ""
	}
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "wss":
		return "443"
	case "http", "ws":
		return "80"
	default:
		return ""
	}
}

func isDefaultSchemePort(u *url.URL, port string) bool {
	scheme := strings.ToLower(u.Scheme)
	return ((scheme == "https" || scheme == "wss") && port == "443") ||
		((scheme == "http" || scheme == "ws") && port == "80")
}

func trustedHostOriginMatchesPort(u *url.URL, th string, requestHost string) bool {
	originPort := resolvedOriginPort(u)
	if originPort == "" {
		return false
	}
	reqHost := strings.TrimSpace(requestHost)
	if reqHost == "" {
		return isDefaultSchemePort(u, originPort)
	}
	reqHostname, reqPort, err := net.SplitHostPort(reqHost)
	if err != nil {
		reqHostname = reqHost
		reqPort = ""
	}
	reqHostname = strings.ToLower(strings.Trim(reqHostname, "[]"))
	if reqHostname == th {
		if reqPort != "" {
			return originPort == reqPort
		}
		return isDefaultSchemePort(u, originPort)
	}
	// Behind a reverse proxy that rewrites Host to loopback (e.g. 127.0.0.1:58900),
	// only standard default HTTPS/HTTP ports (443/80) are accepted.
	if isLoopbackHostname(reqHostname) {
		return isDefaultSchemePort(u, originPort)
	}
	return false
}

func loopbackOriginMatchesRequestPort(u *url.URL, requestHost string) bool {
	if requestHost == "" {
		return false
	}
	reqHostname, reqPort, err := net.SplitHostPort(requestHost)
	if err != nil {
		reqHostname = requestHost
		reqPort = ""
	}
	reqHostname = strings.Trim(reqHostname, "[]")
	if !isLoopbackHostname(reqHostname) {
		return false
	}
	originPort := u.Port()
	if reqPort != "" {
		if originPort == "" {
			if strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "wss") {
				originPort = "443"
			} else if strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "ws") {
				originPort = "80"
			}
		}
		return originPort == reqPort
	}
	return originPort == "" ||
		(originPort == "80" && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "ws"))) ||
		(originPort == "443" && (strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "wss")))
}

// IsAllowedOrigin validates that an Origin header represents a trusted caller.
// It blocks Cross-Site WebSocket Hijacking (CSWSH) from malicious third-party websites.
func IsAllowedOrigin(origin string, requestHost string) bool {
	// Allow requests with no Origin header (native mobile apps, CLI, curl)
	if origin == "" {
		return true
	}

	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}

	// Explicitly configured allowed origins (MULTIGRAVITY_ALLOWED_ORIGINS / ALLOWED_ORIGINS)
	// matched via parsed URL scheme + exact host:port comparison.
	if isConfiguredAllowedOrigin(u) {
		return true
	}

	originHost := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	lowerOrigin := strings.ToLower(origin)

	// 1. Loopback addresses MUST match requestHost's loopback port; never fall through to trustedHosts
	//    (e.g. when MULTIGRAVITY_HOST=127.0.0.1 and an attacker runs a local server on :3000).
	if isLoopbackHostname(originHost) {
		return loopbackOriginMatchesRequestPort(u, requestHost)
	}

	// 2. Configured host / DDNS domains from environment (loopback and wildcard bind hosts excluded).
	var trustedHosts []string
	addTrustedHost := func(raw string) {
		th := extractNormalizedHostname(raw)
		if th == "" || isLoopbackHostname(th) || th == "0.0.0.0" || th == "::" {
			return
		}
		trustedHosts = append(trustedHosts, th)
	}
	addTrustedHost(os.Getenv("DDNS_HOST"))
	if gh := strings.TrimSpace(os.Getenv("MULTIGRAVITY_HOST")); gh != "" {
		addTrustedHost(gh)
	} else if gh := strings.TrimSpace(os.Getenv("GATEWAY_HOST")); gh != "" {
		addTrustedHost(gh)
	}
	// S5: Tunnel relay server addresses intentionally excluded — they are relay endpoints, not a
	// browser origin. Including it would allow CSWSH from any page on that domain.
	// Add it to ALLOWED_ORIGINS if truly needed.

	for _, th := range trustedHosts {
		if originHost == th && trustedHostOriginMatchesPort(u, th, requestHost) {
			return true
		}
	}

	// 3. Exact same-origin match against requestHost ONLY IF requestHost itself is a verified
	//    private/link-local IP or configured trusted domain (loopback was already resolved in step 1).
	if requestHost != "" {
		reqHostname, _, err := net.SplitHostPort(requestHost)
		if err != nil {
			reqHostname = requestHost
		}
		reqHostname = strings.ToLower(strings.Trim(reqHostname, "[]"))

		isSafeReqHost := false
		if ip := net.ParseIP(reqHostname); ip != nil && !ip.IsLoopback() && (ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
			isSafeReqHost = true
		} else {
			for _, th := range trustedHosts {
				if reqHostname == th || strings.HasSuffix(reqHostname, "."+th) {
					isSafeReqHost = true
					break
				}
			}
		}

		if isSafeReqHost {
			for _, prefix := range []string{"http://", "https://"} {
				if lowerOrigin == prefix+strings.ToLower(requestHost) {
					return true
				}
			}
		}
	}

	return false
}

// HasBrowserFingerprint detects whether an incoming HTTP request originates from a standard web browser.
// Standard web browsers compliant with RFC 6455 MUST include an Origin header during WebSocket handshakes.
func HasBrowserFingerprint(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") != "" || r.Header.Get("Sec-Fetch-Mode") != "" || r.Header.Get("Sec-Fetch-Dest") != "" {
		return true
	}
	ua := r.Header.Get("User-Agent")
	if strings.Contains(ua, "Mozilla/") && !strings.Contains(ua, "Antigravity") && !strings.Contains(ua, "CFNetwork") && !strings.Contains(ua, "Darwin") {
		return true
	}
	return false
}

// CheckWebSocketOrigin validates the Origin of an incoming WebSocket upgrade request.
func CheckWebSocketOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		if HasBrowserFingerprint(r) {
			slog.Warn(fmt.Sprintf("[WS] Rejected WebSocket connection: missing Origin header from browser client (host: %s, UA: %s)", r.Host, r.Header.Get("User-Agent")))
			return false
		}
		return true
	}
	allowed := IsAllowedOrigin(origin, r.Host)
	if !allowed {
		slog.Warn(fmt.Sprintf("[WS] Rejected WebSocket connection from untrusted origin: %s (host: %s)", origin, r.Host))
	}
	return allowed
}

var proxyWriteBufferPool = &sync.Pool{}

var upgrader = websocket.Upgrader{
	ReadBufferSize:    131072, // 128KB (was 32KB)
	WriteBufferSize:   131072, // 128KB (was 32KB)
	WriteBufferPool:   proxyWriteBufferPool,
	CheckOrigin:       CheckWebSocketOrigin,
	EnableCompression: true, // PERF: permessage-deflate — reduces text/JSON WS bandwidth by 60-80%
}

// streamWriteBufferPool backs streamUpgrader's write buffers. gorilla borrows a buffer only while a
// message is being written, so an idle (or between-pushes) stream connection holds no write buffer.
// Pools must not be shared between upgraders with different WriteBufferSize.
var streamWriteBufferPool = &sync.Pool{}

// streamUpgrader serves the per-cascade stream (HandleCascadeStream). Unlike the proxy/mux upgrader
// it neither carries bulk data nor receives anything but control frames from clients, so it uses
// small buffers: payloads larger than the write buffer are simply split across frames, which every
// client (browsers, OkHttp, NWConnection) reassembles transparently.
var streamUpgrader = websocket.Upgrader{
	ReadBufferSize:    4096,
	WriteBufferSize:   32 * 1024,
	WriteBufferPool:   streamWriteBufferPool,
	CheckOrigin:       CheckWebSocketOrigin,
	EnableCompression: true,
}

// sanitizeWebSocketHeaders normalizes HTTP headers required for WebSocket upgrade.
// Reverse proxies (e.g. Cloudflare Tunnel, Nginx, ALB) or HTTP/2 gateways often:
// 1. Join duplicate Sec-WebSocket-Key headers into a comma-separated list (e.g. "key1, key2")
// 2. Omit or strip Sec-WebSocket-Key when converting from HTTP/2 Extended CONNECT (RFC 8441)
// 3. Add surrounding quotes or spaces
// This function ensures RFC 6455 compliance before passing the request to Gorilla WebSocket.
func sanitizeWebSocketHeaders(r *http.Request) {
	// 1. Normalize 'Connection' header to ensure it contains 'upgrade'
	conn := r.Header.Get("Connection")
	if !strings.Contains(strings.ToLower(conn), "upgrade") {
		r.Header.Set("Connection", "Upgrade")
	}

	// 2. Normalize 'Upgrade' header to ensure it contains 'websocket'
	up := r.Header.Get("Upgrade")
	if !strings.Contains(strings.ToLower(up), "websocket") {
		r.Header.Set("Upgrade", "websocket")
	}

	// 3. Normalize 'Sec-WebSocket-Version'
	if r.Header.Get("Sec-Websocket-Version") == "" {
		r.Header.Set("Sec-Websocket-Version", "13")
	}

	// 4. Normalize 'Sec-WebSocket-Key'
	// Extract candidate keys from all header entries and comma-separated tokens
	var validKey string
	for k, vv := range r.Header {
		if strings.EqualFold(k, "Sec-WebSocket-Key") {
			for _, rawHeader := range vv {
				for _, part := range strings.Split(rawHeader, ",") {
					candidate := strings.TrimSpace(part)
					candidate = strings.Trim(candidate, "\"")
					if decoded, err := base64.StdEncoding.DecodeString(candidate); err == nil && len(decoded) == 16 {
						validKey = candidate
						break
					}
				}
				if validKey != "" {
					break
				}
			}
		}
		if validKey != "" {
			break
		}
	}

	// If no valid 16-byte base64 key was found (e.g. stripped by an HTTP/2 proxy),
	// generate a compliant RFC 6455 16-byte nonce so the handshake completes cleanly.
	if validKey == "" {
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err == nil {
			validKey = base64.StdEncoding.EncodeToString(nonce)
		} else {
			validKey = "dGhlIHNhbXBsZSBub25jZQ==" // fallback RFC 6455 example nonce
		}
	}

	// Remove any duplicate or unconventional cased keys and set standard canonical key
	var toDelete []string
	for k := range r.Header {
		if strings.EqualFold(k, "Sec-WebSocket-Key") {
			toDelete = append(toDelete, k)
		}
	}
	for _, k := range toDelete {
		delete(r.Header, k)
	}
	r.Header.Set("Sec-Websocket-Key", validKey)
}

// isWebSocketUpgradeIntent reports whether r carries any WebSocket handshake signal
// (including partial headers left after HTTP/2 or reverse-proxy translation).
// Plain HTTP requests such as Antigravity Desktop Workbench's HTTPS priming fetch
// (`fetch("https://<host>/connect-websocket", { credentials: "include", mode: "no-cors" })`)
// carry none of these headers and must not be coerced into a WebSocket Hijack.
func isWebSocketUpgradeIntent(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, v := range r.Header.Values("Upgrade") {
		if strings.Contains(strings.ToLower(v), "websocket") {
			return true
		}
	}
	for _, v := range r.Header.Values("Connection") {
		if strings.Contains(strings.ToLower(v), "upgrade") {
			return true
		}
	}
	if strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key")) != "" ||
		strings.TrimSpace(r.Header.Get("Sec-WebSocket-Version")) != "" ||
		strings.TrimSpace(r.Header.Get("Sec-WebSocket-Protocol")) != "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Mode")), "websocket") {
		return true
	}
	return false
}

// HandleWebSocket handles client WebSocket connections and proxies to upstream language_server.
func (p *Proxy) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	var upstreamPort int
	var upstreamToken string
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			upstreamPort = cur.Port
			upstreamToken = cur.CSRFToken
		}
	} else {
		upstreamPort, upstreamToken = p.ActiveUpstream()
	}
	if upstreamPort <= 0 {
		upstreamPort, upstreamToken, _ = p.ensureActiveUpstream(r.Context())
	}
	if upstreamPort <= 0 {
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.upstream_unavailable"), http.StatusServiceUnavailable)
		return
	}

	// Antigravity Desktop Workbench's WebSocket transport (wss://) issues a same-origin HTTP
	// priming fetch(`https://<host>/connect-websocket`, { credentials: "include", mode: "no-cors" })
	// before dialing/redialing /connect-websocket. After the initial socket has opened once, any
	// non-2xx priming response (e.g. HTTP 500 from attempting Hijack on an E2EE RPC buffered
	// ResponseWriter or HTTP/2 stream, or a hijacked 101 on HTTP/1.1) permanently blocks WebSocket
	// redial ("Skipped WebSocket redial: priming fetch unhealthy"). Return 204 No Content when
	// upstream is healthy so reconnects proceed cleanly without touching Hijack.
	if !isWebSocketUpgradeIntent(r) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Upgrade", "websocket")
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.upgrade_required"), http.StatusUpgradeRequired)
		return
	}
	if e2ee.IsE2EEDecrypted(r.Context()) {
		w.Header().Set("Upgrade", "websocket")
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.ws_e2ee_required"), http.StatusUpgradeRequired)
		return
	}

	deviceID := p.resolveDeviceID(r)
	sanitizeWebSocketHeaders(r)

	// Upgrade client connection
	clientConn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[WS] Upgrade failed", "err", err)
		return
	}
	_ = clientConn.SetCompressionLevel(flate.BestSpeed)
	defer clientConn.Close()
	defer p.trackWSConnForDevice(clientConn, deviceID)()
	if deviceID != "" && !p.isDeviceValid(deviceID) {
		return
	}

	// Dial upstream language_server (wss:// for HTTPS upstreams, ws:// for plain-HTTP upstreams)
	upstreamURL := p.upstreamWSURL(upstreamPort, "/connect-websocket")
	dialer := websocket.Dialer{
		TLSClientConfig:   localtls.ClientConfig(),
		NetDialContext:    localtls.DialContext,
		NetDialTLSContext: localtls.DialTLSContext,
		HandshakeTimeout:  5 * time.Second,
		ReadBufferSize:    131072, // 128KB
		WriteBufferSize:   131072, // 128KB
		EnableCompression: false,  // PERF: disabled on loopback to eliminate redundant deflate/inflate CPU overhead
	}

	reqHeader := make(http.Header)
	reqHeader.Set("x-codeium-csrf-token", upstreamToken)

	upstreamConn, resp, err := dialer.DialContext(r.Context(), upstreamURL, reqHeader)
	if err != nil {
		slog.Warn(fmt.Sprintf("[WS] Upstream dial failed (%s)", upstreamURL), "err", err)
		p.triggerBackgroundRescanOnUpstreamError(upstreamPort)
		if resp != nil {
			if resp.Body != nil {
				drainResponseBody(resp.Body)
				_ = resp.Body.Close()
			}
			slog.Info(fmt.Sprintf("[WS] Upstream response status: %d", resp.StatusCode))
		}
		clientConn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "Upstream connection failed"))
		return
	}
	defer upstreamConn.Close()
	defer p.trackWSConnForDevice(upstreamConn, deviceID)()

	var wg sync.WaitGroup
	wg.Add(2)

	const wsTimeout = 60 * time.Second
	const maxWSMessageSize = 32 * 1024 * 1024 // 32MB safety ceiling against memory exhaustion (M-3)

	// Set up read limits, deadlines and pong handlers for both sides
	clientConn.SetReadLimit(maxWSMessageSize)
	clientConn.SetReadDeadline(time.Now().Add(wsTimeout))
	clientConn.SetPongHandler(func(string) error {
		clientConn.SetReadDeadline(time.Now().Add(wsTimeout))
		return nil
	})
	upstreamConn.SetReadLimit(maxWSMessageSize)
	upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))
	upstreamConn.SetPongHandler(func(string) error {
		upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))
		return nil
	})

	// Active server-side heartbeat ping to keep connections alive through reverse proxies
	stopHeartbeat := make(chan struct{})
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			close(stopHeartbeat)
			_ = clientConn.Close()
			_ = upstreamConn.Close()
		})
	}
	defer closeBoth()

	const wsWriteChunkTimeout = 10 * time.Second
	clientWriter := newWSConnWriter(clientConn, wsWriteChunkTimeout)
	upstreamWriter := newWSConnWriter(upstreamConn, wsWriteChunkTimeout)

	safeGo("ws.heartbeat", func() {
		interval := wsProxyHeartbeatInterval
		if interval <= 0 {
			interval = 20 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-ticker.C:
				_ = clientWriter.SendPing(5 * time.Second)
				_ = upstreamWriter.SendPing(5 * time.Second)
			}
		}
	})

	type wsPendingSend struct {
		id          uint64
		streamID    string
		cascadeID   string
		payloadHead []byte
	}
	var (
		pendingSendMu     sync.Mutex
		pendingSendNextID uint64
		pendingSends      []wsPendingSend
	)
	enqueuePendingSend := func(streamID, cid string, head []byte) uint64 {
		if cid == "" {
			return 0
		}
		headCopy := append([]byte(nil), head...)
		pendingSendMu.Lock()
		pendingSendNextID++
		id := pendingSendNextID
		if len(pendingSends) >= 32 {
			pendingSends = pendingSends[1:]
		}
		pendingSends = append(pendingSends, wsPendingSend{id: id, streamID: streamID, cascadeID: cid, payloadHead: headCopy})
		pendingSendMu.Unlock()
		return id
	}
	cancelPendingSend := func(id uint64) {
		if id == 0 {
			return
		}
		pendingSendMu.Lock()
		for i, ps := range pendingSends {
			if ps.id == id {
				pendingSends = append(pendingSends[:i], pendingSends[i+1:]...)
				break
			}
		}
		pendingSendMu.Unlock()
	}
	confirmOrAbortPendingSend := func(respHead []byte) {
		respStreamID := extractJSONStringField(respHead, "streamId")
		respType := extractJSONStringField(respHead, "type")
		isErr := isUpstreamWSErrorFrame(respHead)

		pendingSendMu.Lock()
		if len(pendingSends) == 0 {
			pendingSendMu.Unlock()
			return
		}
		idx := -1
		if respStreamID != "" {
			// JSON /connect-websocket multiplexed frame: strictly match by streamId so
			// unrelated streaming RPC responses never pop a pending SendUserCascadeMessage.
			for i, ps := range pendingSends {
				if ps.streamID == respStreamID {
					idx = i
					break
				}
			}
			if idx < 0 {
				pendingSendMu.Unlock()
				return
			}
			// Wait for the final "end" frame (which carries statusCode/error) unless an error already arrived.
			if respType == "data" && !isErr {
				pendingSendMu.Unlock()
				return
			}
		} else {
			// Legacy / binary non-multiplexed frame fallback: only match entries without a streamID.
			if len(respHead) > 0 {
				for i, ps := range pendingSends {
					if ps.streamID == "" && ps.cascadeID != "" && bytes.Contains(respHead, []byte(ps.cascadeID)) {
						idx = i
						break
					}
				}
			}
			if idx < 0 {
				for i, ps := range pendingSends {
					if ps.streamID == "" {
						idx = i
						break
					}
				}
			}
			if idx < 0 {
				pendingSendMu.Unlock()
				return
			}
		}
		ps := pendingSends[idx]
		pendingSends = append(pendingSends[:idx], pendingSends[idx+1:]...)
		pendingSendMu.Unlock()

		if isErr {
			slog.Warn("[WS] SendUserCascadeMessage received upstream error frame; preserving draft", "cascadeId", shortCascadeID(ps.cascadeID))
			return
		}
		p.MarkDraftSentFromPayload(ps.cascadeID, ps.payloadHead)
	}
	flushCleanPendingSends := func() {
		pendingSendMu.Lock()
		batch := pendingSends
		pendingSends = nil
		pendingSendMu.Unlock()
		for _, ps := range batch {
			p.MarkDraftSentFromPayload(ps.cascadeID, ps.payloadHead)
		}
	}

	policyGuard := newWSHostPolicyGuard()

	const maxWSSendPayloadScanBytes = 256 * 1024
	// Pump: Client -> Upstream (streaming when no host policy is active; inspected fail-closed otherwise)
	safeGo("ws.clientToUpstream", func() {
		defer wg.Done()
		defer closeBoth()
		const initialMethodScanBytes = 4096
		for {
			msgType, r, err := clientConn.NextReader()
			if err != nil {
				break
			}
			clientConn.SetReadDeadline(time.Now().Add(wsTimeout))
			if hasActiveHostWSPolicy() {
				if msgType != websocket.TextMessage {
					_ = clientWriter.WriteMessage(
						websocket.CloseMessage,
						websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "binary frames disabled under active host policy"),
					)
					break
				}
				frameBytes, readErr := io.ReadAll(r)
				if readErr != nil {
					break
				}
				decision := policyGuard.evaluateTextFrame(frameBytes)
				switch decision.action {
				case wsPolicyDropSilent:
					continue
				case wsPolicyRejectStream:
					errFrame := buildConnectWSPolicyErrorFrame(decision.streamID, decision.reason)
					if wErr := clientWriter.WriteMessage(websocket.TextMessage, errFrame); wErr != nil {
						return
					}
					continue
				case wsPolicyCloseConn:
					_ = clientWriter.WriteMessage(
						websocket.CloseMessage,
						websocket.FormatCloseMessage(websocket.ClosePolicyViolation, decision.reason),
					)
					return
				}

				var pendingSendID uint64
				if strings.HasSuffix(decision.procedure, "/SendUserCascadeMessage") || bytes.Contains(frameBytes[:min(len(frameBytes), initialMethodScanBytes)], []byte("SendUserCascadeMessage")) {
					scanSlice := frameBytes
					if len(scanSlice) > maxWSSendPayloadScanBytes {
						scanSlice = scanSlice[:maxWSSendPayloadScanBytes]
					}
					sentCascadeID := extractCascadeIDFromBinaryBody(scanSlice)
					sentStreamID := decision.streamID
					if sentStreamID == "" {
						sentStreamID = extractJSONStringField(scanSlice, "streamId")
					}
					if sentCascadeID != "" {
						pendingSendID = enqueuePendingSend(sentStreamID, sentCascadeID, scanSlice)
					}
				}
				if wErr := upstreamWriter.WriteMessage(msgType, frameBytes); wErr != nil {
					cancelPendingSend(pendingSendID)
					break
				}
				continue
			}

			upstreamWriter.BeginWrite()
			w, err := upstreamConn.NextWriter(msgType)
			if err != nil {
				upstreamWriter.EndWrite(false)
				break
			}
			buf := GetLargeBuffer()
			rawBuf := buf.Bytes()[:cap(buf.Bytes())]
			var scanBuf []byte
			isSendMsg := false
			var sentCascadeID string
			var copyErr error
			for {
				n, readErr := r.Read(rawBuf)
				if n > 0 {
					chunk := rawBuf[:n]
					if !isSendMsg && len(scanBuf) < initialMethodScanBytes {
						room := initialMethodScanBytes - len(scanBuf)
						take := n
						if take > room {
							take = room
						}
						scanBuf = append(scanBuf, chunk[:take]...)
						if bytes.Contains(scanBuf, []byte("SendUserCascadeMessage")) {
							isSendMsg = true
							// Capture any remaining bytes from this chunk up to 256 KB so
							// large slash-command modelFacingText payloads don't truncate trailing text items.
							if n > take && len(scanBuf) < maxWSSendPayloadScanBytes {
								extraRoom := maxWSSendPayloadScanBytes - len(scanBuf)
								extra := chunk[take:]
								if len(extra) > extraRoom {
									extra = extra[:extraRoom]
								}
								scanBuf = append(scanBuf, extra...)
							}
						}
					} else if isSendMsg && len(scanBuf) < maxWSSendPayloadScanBytes {
						room := maxWSSendPayloadScanBytes - len(scanBuf)
						take := n
						if take > room {
							take = room
						}
						scanBuf = append(scanBuf, chunk[:take]...)
					}
					if isSendMsg && sentCascadeID == "" {
						sentCascadeID = extractCascadeIDFromBinaryBody(scanBuf)
					}
					upstreamWriter.RefreshDeadline()
					if _, wErr := w.Write(chunk); wErr != nil {
						copyErr = wErr
						break
					}
				}
				if readErr != nil {
					if readErr != io.EOF {
						copyErr = readErr
					}
					break
				}
			}
			PutLargeBuffer(buf)
			// Register pending send BEFORE closing the upstream WebSocket frame so a fast
			// upstream response can never race ahead of enqueuePendingSend on ws.upstreamToClient.
			var pendingSendID uint64
			if copyErr == nil && isSendMsg {
				if sentCascadeID == "" {
					sentCascadeID = extractCascadeIDFromBinaryBody(scanBuf)
				}
				sentStreamID := extractJSONStringField(scanBuf, "streamId")
				if sentCascadeID != "" {
					pendingSendID = enqueuePendingSend(sentStreamID, sentCascadeID, scanBuf)
				}
			}
			upstreamWriter.RefreshDeadline()
			closeErr := w.Close()
			upstreamWriter.EndWrite(closeErr == nil && copyErr == nil)
			if closeErr != nil || copyErr != nil {
				cancelPendingSend(pendingSendID)
				break
			}
		}
	})

	// Pump: Upstream -> Client (streaming with smart small-message normalization)
	safeGo("ws.upstreamToClient", func() {
		defer wg.Done()
		defer closeBoth()

		const maxNormalizeSize = 128 * 1024 // 128KB: only file tree/stat responses ever need FILE_TYPE_ enum normalization

		for {
			msgType, r, err := upstreamConn.NextReader()
			if err != nil {
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					flushCleanPendingSends()
				}
				break
			}
			upstreamConn.SetReadDeadline(time.Now().Add(wsTimeout))

			// Fast path for non-text/binary control messages (if any)
			if msgType != websocket.TextMessage && msgType != websocket.BinaryMessage {
				clientWriter.BeginWrite()
				w, err := clientConn.NextWriter(msgType)
				if err != nil {
					clientWriter.EndWrite(false)
					break
				}
				buf := GetLargeBuffer()
				dw := &deadlineRefreshingWriter{cw: clientWriter, w: w}
				_, copyErr := io.CopyBuffer(dw, r, buf.Bytes()[:cap(buf.Bytes())])
				PutLargeBuffer(buf)
				clientWriter.RefreshDeadline()
				closeErr := w.Close()
				clientWriter.EndWrite(closeErr == nil && copyErr == nil)
				if closeErr != nil || copyErr != nil {
					break
				}
				continue
			}

			// Read up to maxNormalizeSize to determine if message needs normalization
			peekBuf := GetLargeBuffer()
			lr := io.LimitReader(r, maxNormalizeSize+1)
			_, readErr := peekBuf.ReadFrom(lr)
			if readErr != nil && readErr != io.EOF {
				PutLargeBuffer(peekBuf)
				break
			}

			confirmOrAbortPendingSend(peekBuf.Bytes())
			policyGuard.onUpstreamFrame(peekBuf.Bytes())

			if peekBuf.Len() <= maxNormalizeSize {
				// Entire message fit within 128KB — check for FILE_TYPE_ enum strings
				raw := peekBuf.Bytes()
				if bytes.Contains(raw, []byte("FILE_TYPE_")) {
					norm := normalizeFileTypes(raw)
					writeErr := clientWriter.WriteMessage(msgType, norm)
					PutLargeBuffer(peekBuf)
					if writeErr != nil {
						break
					}
					continue
				}
				// Small message without FILE_TYPE_ — send directly
				writeErr := clientWriter.WriteMessage(msgType, raw)
				PutLargeBuffer(peekBuf)
				if writeErr != nil {
					break
				}
				continue
			}

			// Message is larger than 128KB (e.g. multi-MB conversation trajectory, large files)
			// It NEVER requires FILE_TYPE_ replacement. Stream it directly to avoid multi-MB memory allocations!
			streamStart := time.Now()
			clientWriter.BeginWrite()
			w, err := clientConn.NextWriter(msgType)
			if err != nil {
				clientWriter.EndWrite(false)
				PutLargeBuffer(peekBuf)
				break
			}
			dw := &deadlineRefreshingWriter{cw: clientWriter, w: w}

			// 1. Write the already-read prefix
			prefixLen := peekBuf.Len()
			if _, writeErr := dw.Write(peekBuf.Bytes()); writeErr != nil {
				PutLargeBuffer(peekBuf)
				w.Close()
				clientWriter.EndWrite(false)
				break
			}
			PutLargeBuffer(peekBuf)

			// 2. Stream the rest directly from upstream reader to client writer with per-chunk deadline refresh
			streamBuf := GetLargeBuffer()
			streamedBytes, copyErr := io.CopyBuffer(dw, r, streamBuf.Bytes()[:cap(streamBuf.Bytes())])
			PutLargeBuffer(streamBuf)

			totalBytes := int64(prefixLen) + streamedBytes
			clientWriter.RefreshDeadline()
			closeErr := w.Close()
			clientWriter.EndWrite(closeErr == nil && copyErr == nil)
			slog.Info(fmt.Sprintf("[WS] Streamed large message: %d bytes (%.2f MB) in %v", totalBytes, float64(totalBytes)/(1024*1024), time.Since(streamStart)))
			if closeErr != nil || copyErr != nil {
				break
			}
		}
	})

	wg.Wait()
}

// wsProxyHeartbeatInterval controls the server-side WS proxy ping cadence (overridable in tests).
var wsProxyHeartbeatInterval = 20 * time.Second

const wsPolicyMaxTrackedStreams = 1024

type wsPolicyAction int

const (
	wsPolicyAllow wsPolicyAction = iota
	wsPolicyDropSilent
	wsPolicyRejectStream
	wsPolicyCloseConn
)

type wsPolicyDecision struct {
	action    wsPolicyAction
	streamID  string
	procedure string
	reason    string
}

type wsHostPolicyGuard struct {
	mu             sync.Mutex
	streamProcs    map[string]string
	blockedStreams map[string]struct{}
}

func newWSHostPolicyGuard() *wsHostPolicyGuard {
	return &wsHostPolicyGuard{
		streamProcs:    make(map[string]string),
		blockedStreams: make(map[string]struct{}),
	}
}

func hasActiveHostWSPolicy() bool {
	return config.GetDisableTerminal() || config.GetDisableTurbo() || config.GetDisableRemoteUpdate()
}

func isTurboProtectedRPCPath(reqPath string) bool {
	return strings.HasSuffix(reqPath, "/UpdatePermissionSettings") ||
		strings.HasSuffix(reqPath, "/SetUserSettings") ||
		strings.HasSuffix(reqPath, "/JetboxWriteState") ||
		strings.HasSuffix(reqPath, "/UpdateConversationAnnotations") ||
		strings.HasSuffix(reqPath, "/SetCascadeTrajectoryMetadata")
}

func normalizeConnectWSProcedure(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", true
	}
	if strings.ContainsAny(s, "\\\x00?#% \t\r\n") || strings.Contains(s, "..") {
		return "", false
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	cleaned := path.Clean(s)
	if cleaned == "/" || strings.Contains(cleaned, "..") {
		return "", false
	}
	cleaned = strings.TrimPrefix(cleaned, "/api")
	if cleaned == "" || !strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	return cleaned, true
}

func decodeOptionalStrictJSONString(env map[string]json.RawMessage, key string) (val string, present bool, ok bool) {
	raw, exists := env[key]
	if !exists {
		return "", false, true
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", false, true
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return "", true, false
	}
	return s, true, true
}

func wsPayloadRequestsTurboForProc(proc string, payload []byte) bool {
	switch {
	case strings.HasSuffix(proc, "/UpdatePermissionSettings"), strings.HasSuffix(proc, "/SetUserSettings"):
		return updatePermissionSettingsRequestsTurbo(payload)
	case strings.HasSuffix(proc, "/JetboxWriteState"):
		return jetboxWriteStateRequestsTurbo(payload)
	case strings.HasSuffix(proc, "/UpdateConversationAnnotations"), strings.HasSuffix(proc, "/SetCascadeTrajectoryMetadata"):
		return annotationPayloadRequestsTurbo(payload)
	default:
		return false
	}
}

func buildConnectWSPolicyErrorFrame(streamID, reason string) []byte {
	frame := map[string]any{
		"streamId":   streamID,
		"type":       "end",
		"statusCode": http.StatusForbidden,
		"error": map[string]string{
			"code":    "permission_denied",
			"message": reason,
		},
	}
	b, _ := json.Marshal(frame)
	return b
}

func (g *wsHostPolicyGuard) onUpstreamFrame(respHead []byte) {
	if g == nil || len(respHead) == 0 {
		return
	}
	if extractJSONStringField(respHead, "type") != "end" {
		return
	}
	sid := extractJSONStringField(respHead, "streamId")
	if sid == "" {
		return
	}
	g.mu.Lock()
	delete(g.streamProcs, sid)
	delete(g.blockedStreams, sid)
	g.mu.Unlock()
}

func (g *wsHostPolicyGuard) evaluateTextFrame(frame []byte) wsPolicyDecision {
	if len(bytes.TrimSpace(frame)) == 0 || jsonHasDuplicateOrInvalidKeys(frame) {
		return wsPolicyDecision{action: wsPolicyCloseConn, reason: "malformed frame rejected under active host policy"}
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(frame, &env); err != nil || env == nil {
		return wsPolicyDecision{action: wsPolicyCloseConn, reason: "malformed frame rejected under active host policy"}
	}

	sidCamel, hasCamelSID, ok := decodeOptionalStrictJSONString(env, "streamId")
	if !ok {
		return wsPolicyDecision{action: wsPolicyCloseConn, reason: "invalid streamId"}
	}
	sidSnake, hasSnakeSID, ok := decodeOptionalStrictJSONString(env, "stream_id")
	if !ok {
		return wsPolicyDecision{action: wsPolicyCloseConn, reason: "invalid stream_id"}
	}
	if hasCamelSID && hasSnakeSID && sidCamel != sidSnake {
		return wsPolicyDecision{action: wsPolicyCloseConn, reason: "conflicting streamId fields"}
	}
	streamID := strings.TrimSpace(sidCamel)
	if streamID == "" {
		streamID = strings.TrimSpace(sidSnake)
	}

	rawType, _, ok := decodeOptionalStrictJSONString(env, "type")
	if !ok {
		return wsPolicyDecision{action: wsPolicyCloseConn, reason: "invalid frame type"}
	}
	frameType := strings.ToLower(strings.TrimSpace(rawType))

	var normProc string
	for _, pk := range []string{"procedure", "method", "path"} {
		rawVal, present, ok := decodeOptionalStrictJSONString(env, pk)
		if !ok {
			return wsPolicyDecision{action: wsPolicyCloseConn, reason: "invalid procedure field"}
		}
		if !present || strings.TrimSpace(rawVal) == "" {
			continue
		}
		cand, valid := normalizeConnectWSProcedure(rawVal)
		if !valid {
			if streamID != "" {
				return wsPolicyDecision{action: wsPolicyRejectStream, streamID: streamID, reason: "invalid procedure path"}
			}
			return wsPolicyDecision{action: wsPolicyCloseConn, reason: "invalid procedure path"}
		}
		if normProc != "" && normProc != cand {
			return wsPolicyDecision{action: wsPolicyCloseConn, reason: "conflicting procedure fields"}
		}
		normProc = cand
	}

	isExplicitUnary := false
	if rawStream, exists := env["stream"]; exists {
		trimmedStream := bytes.TrimSpace(rawStream)
		if len(trimmedStream) > 0 && !bytes.Equal(trimmedStream, []byte("null")) {
			var isStream bool
			if err := json.Unmarshal(trimmedStream, &isStream); err != nil {
				return wsPolicyDecision{action: wsPolicyCloseConn, reason: "invalid stream flag"}
			}
			isExplicitUnary = !isStream
		}
	}

	payloadKeys := []string{"payload", "data", "message", "body", "request"}
	hasAnyPayload := false
	for _, pk := range payloadKeys {
		if raw, exists := env[pk]; exists {
			trimmed := bytes.TrimSpace(raw)
			if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
				hasAnyPayload = true
				break
			}
		}
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if streamID != "" {
		if _, blocked := g.blockedStreams[streamID]; blocked {
			if frameType == "end" || frameType == "cancel" {
				delete(g.blockedStreams, streamID)
			}
			return wsPolicyDecision{action: wsPolicyDropSilent, streamID: streamID}
		}
	}

	rejectWith := func(reason string) wsPolicyDecision {
		if streamID != "" {
			delete(g.streamProcs, streamID)
			if frameType != "end" && frameType != "cancel" {
				if len(g.blockedStreams) >= wsPolicyMaxTrackedStreams {
					return wsPolicyDecision{action: wsPolicyCloseConn, reason: reason}
				}
				g.blockedStreams[streamID] = struct{}{}
			}
			return wsPolicyDecision{action: wsPolicyRejectStream, streamID: streamID, procedure: normProc, reason: reason}
		}
		return wsPolicyDecision{action: wsPolicyCloseConn, reason: reason}
	}

	effectiveProc := normProc
	if streamID != "" {
		if existingProc, hasExisting := g.streamProcs[streamID]; hasExisting {
			if normProc != "" && normProc != existingProc {
				return rejectWith("conflicting procedure for active stream")
			}
			effectiveProc = existingProc
		}
	}

	// Fail closed if a data/payload frame arrives without a known procedure while host policy is active.
	if effectiveProc == "" && hasAnyPayload && frameType != "ping" && frameType != "pong" {
		if streamID != "" {
			return wsPolicyDecision{action: wsPolicyRejectStream, streamID: streamID, reason: "unknown stream rejected under active host policy"}
		}
		return wsPolicyDecision{action: wsPolicyCloseConn, reason: "unknown stream rejected under active host policy"}
	}

	if config.GetDisableTerminal() && isTerminalRPCPath(effectiveProc) {
		return rejectWith("terminal access disabled by host policy")
	}
	if config.GetDisableRemoteUpdate() && strings.HasSuffix(effectiveProc, "/ApplyUpdate") {
		return rejectWith("remote update disabled by host policy")
	}
	if config.GetDisableTurbo() && isTurboProtectedRPCPath(effectiveProc) {
		for _, pk := range payloadKeys {
			raw, exists := env[pk]
			if !exists {
				continue
			}
			trimmed := bytes.TrimSpace(raw)
			if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
				continue
			}
			if wsPayloadRequestsTurboForProc(effectiveProc, trimmed) {
				return rejectWith("turbo mode disabled by host policy")
			}
		}
		// Also fail closed if turbo fields are smuggled at the top level of the WS envelope itself.
		if wsPayloadRequestsTurboForProc(effectiveProc, frame) {
			return rejectWith("turbo mode disabled by host policy")
		}
	}

	// Update tracked stream map for multi-frame streaming RPCs.
	if streamID != "" {
		if frameType == "end" || frameType == "cancel" {
			delete(g.streamProcs, streamID)
		} else if normProc != "" && !isExplicitUnary {
			if _, exists := g.streamProcs[streamID]; !exists && len(g.streamProcs) >= wsPolicyMaxTrackedStreams {
				return wsPolicyDecision{action: wsPolicyRejectStream, streamID: streamID, reason: "too many concurrent streams under active host policy"}
			}
			g.streamProcs[streamID] = normProc
		}
	}

	return wsPolicyDecision{action: wsPolicyAllow, streamID: streamID, procedure: effectiveProc}
}

// wsConnWriter coordinates write deadlines, concurrent frame writes, and heartbeat pings on a
// single *websocket.Conn so concurrent writers (e.g. upstream voice relay + gateway fallback
// task reports) and 5s ping WriteControl calls never race or shorten active write deadlines.
// Lock order: always acquire frameMu before mu.
type wsConnWriter struct {
	frameMu      sync.Mutex
	mu           sync.Mutex
	conn         *websocket.Conn
	chunkTimeout time.Duration
	writingFrame bool
	pingPending  bool
}

func newWSConnWriter(conn *websocket.Conn, chunkTimeout time.Duration) *wsConnWriter {
	return &wsConnWriter{conn: conn, chunkTimeout: chunkTimeout}
}

func (cw *wsConnWriter) BeginWrite() {
	cw.frameMu.Lock()
	cw.mu.Lock()
	cw.writingFrame = true
	_ = cw.conn.SetWriteDeadline(time.Now().Add(cw.chunkTimeout))
	cw.mu.Unlock()
}

func (cw *wsConnWriter) RefreshDeadline() {
	cw.mu.Lock()
	_ = cw.conn.SetWriteDeadline(time.Now().Add(cw.chunkTimeout))
	cw.mu.Unlock()
}

func (cw *wsConnWriter) EndWrite(writeOK bool) {
	cw.mu.Lock()
	cw.writingFrame = false
	needPing := cw.pingPending && writeOK
	cw.pingPending = false
	cw.mu.Unlock()
	cw.frameMu.Unlock()
	if needPing {
		_ = cw.SendPing(5 * time.Second)
	}
}

func (cw *wsConnWriter) WriteMessage(msgType int, data []byte) error {
	cw.BeginWrite()
	err := cw.conn.WriteMessage(msgType, data)
	cw.EndWrite(err == nil)
	return err
}

func (cw *wsConnWriter) SendPing(timeout time.Duration) error {
	cw.mu.Lock()
	if cw.writingFrame {
		cw.pingPending = true
		cw.mu.Unlock()
		return nil
	}
	err := cw.conn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(timeout))
	// Clear the 5s ping deadline so it never lingers and prematurely times out a future frame write.
	_ = cw.conn.SetWriteDeadline(time.Time{})
	cw.mu.Unlock()
	return err
}

func (cw *wsConnWriter) WriteClose(code int, text string, timeout time.Duration) error {
	cw.frameMu.Lock()
	defer cw.frameMu.Unlock()
	cw.mu.Lock()
	defer cw.mu.Unlock()
	return cw.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, text), time.Now().Add(timeout))
}

type deadlineRefreshingWriter struct {
	cw *wsConnWriter
	w  io.Writer
}

func (d *deadlineRefreshingWriter) Write(p []byte) (int, error) {
	d.cw.RefreshDeadline()
	return d.w.Write(p)
}

var upstreamWSErrorTokens = [][]byte{
	[]byte(`"code":"invalid_argument"`),
	[]byte(`"code":"internal"`),
	[]byte(`"code":"unavailable"`),
	[]byte(`"code":"permission_denied"`),
	[]byte(`"code":"unauthenticated"`),
	[]byte(`"code":"resource_exhausted"`),
	[]byte(`"code":"failed_precondition"`),
	[]byte(`"code":"not_found"`),
	[]byte(`"code":"deadline_exceeded"`),
	[]byte(`"code":"aborted"`),
	[]byte(`"code":"canceled"`),
	[]byte(`"code":"unknown"`),
	[]byte(`"error":{`),
	[]byte(`"error": {`),
	[]byte(`"error":"`),
	[]byte(`"error": "`),
	[]byte(`"status":4`),
	[]byte(`"status":5`),
	[]byte(`"statusCode":4`),
	[]byte(`"statusCode":5`),
}

// isUpstreamWSErrorFrame inspects the leading bytes of a connect-websocket upstream response
// frame to detect ConnectRPC / HTTP error envelopes before confirming a sent-draft tombstone.
func isUpstreamWSErrorFrame(head []byte) bool {
	if len(head) == 0 {
		return false
	}
	scan := head
	if len(scan) > 4096 {
		scan = scan[:4096]
	}
	for _, tok := range upstreamWSErrorTokens {
		if bytes.Contains(scan, tok) {
			return true
		}
	}
	return false
}

var voiceWriteBufferPool = &sync.Pool{}

// voiceUpgrader handles /voice/ws full-duplex audio WebSocket upgrades.
// Compression is disabled because 40ms PCM16LE binary frames (1280B) are latency-sensitive
// and incompressible. Subprotocols negotiates "jetski-voice-proto" required by Antigravity 2.29+.
var voiceUpgrader = websocket.Upgrader{
	ReadBufferSize:    32 * 1024,
	WriteBufferSize:   32 * 1024,
	WriteBufferPool:   voiceWriteBufferPool,
	CheckOrigin:       CheckWebSocketOrigin,
	EnableCompression: false,
	Subprotocols:      []string{"jetski-voice-proto"},
}

// stripGatewayAuthQuery removes gateway-specific query authentication parameters
// and normalizes string plan_model IDs/enums (e.g., "gemini-3.8-flash-high" or "MODEL_PLACEHOLDER_M318")
// into the integer exa.codeium_common_pb.Model enum (1000 + N) expected by /voice/ws.
func isGatewayAuthQueryParam(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "ticket", "token", "auth_token":
		return true
	default:
		return false
	}
}

func normalizeVoicePlanModelValue(pm string) string {
	pm = strings.TrimSpace(pm)
	if pm == "" {
		return ""
	}
	if _, err := strconv.Atoi(pm); err != nil {
		enumStr := resolveModelEnum(pm)
		if suffix, ok := strings.CutPrefix(enumStr, "MODEL_PLACEHOLDER_M"); ok {
			if n, err := strconv.Atoi(suffix); err == nil && n > 0 {
				return strconv.Itoa(1000 + n)
			}
		}
	}
	return pm
}

func stripGatewayAuthQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	clean := url.Values{}
	q, err := url.ParseQuery(rawQuery)
	if err == nil {
		for k, vals := range q {
			if isGatewayAuthQueryParam(k) {
				continue
			}
			for _, v := range vals {
				clean.Add(k, v)
			}
		}
	} else {
		// Fail closed on semicolon-delimited or malformed percent-escape queries: never return
		// rawQuery verbatim where a gateway ticket/token/auth_token could leak upstream or into logs.
		for _, part := range strings.FieldsFunc(rawQuery, func(r rune) bool { return r == '&' || r == ';' }) {
			if part == "" {
				continue
			}
			rawKey, rawVal, hasEq := strings.Cut(part, "=")
			key, kErr := url.QueryUnescape(rawKey)
			if kErr != nil || isGatewayAuthQueryParam(key) || isGatewayAuthQueryParam(rawKey) {
				continue
			}
			if !hasEq {
				clean.Add(key, "")
				continue
			}
			val, vErr := url.QueryUnescape(rawVal)
			if vErr != nil {
				continue
			}
			clean.Add(key, val)
		}
	}
	if pm := strings.TrimSpace(clean.Get("plan_model")); pm != "" {
		clean.Set("plan_model", normalizeVoicePlanModelValue(pm))
	}
	return clean.Encode()
}

func redactURLQueryForLog(rawURL string) string {
	if idx := strings.IndexByte(rawURL, '?'); idx >= 0 {
		return rawURL[:idx] + "?[redacted]"
	}
	return rawURL
}

const (
	// voiceFailureReasonRelayDisabled is a gateway-originated SessionStatus.failure_reason
	// sent when the upstream Antigravity backend returns HTTP 404 for /voice/ws
	// (e.g. agy CLI `remote-control serve`, where SubclientType=="cli" disables /voice/*).
	// Uses a high enum value (100) to avoid colliding with upstream failure reasons.
	voiceFailureReasonRelayDisabled = 100

	// voiceCloseCodeRelayDisabled is a private-use WebSocket close code (RFC 6455 4000-4999)
	// sent after the SessionStatus failure frame when upstream /voice/ws returns HTTP 404.
	voiceCloseCodeRelayDisabled = 4404

	voiceRelayDisabledDefaultMessage = "Real-time voice is disabled by this Antigravity backend (HTTP 404 on /voice/ws, e.g. agy CLI remote-control serve). Use streaming voice dictation instead."
)

func appendProtoVarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v&0x7F)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

// encodeVoiceSessionFailedFrame encodes a standard jetski-voice-proto VoiceServerMessage
// carrying SessionStatus{state=FAILED(5), failure_reason, message}. Sending this frame before
// closing lets all clients (including E2EE-tunneled and older mobile clients) display an exact
// reason instead of a generic disconnect or desktop troubleshooting prompt.
func encodeVoiceSessionFailedFrame(failureReason int, message string) []byte {
	var status []byte
	status = append(status, 0x08) // field 1 (state), wire type 0 (varint)
	status = appendProtoVarint(status, 5)
	if failureReason > 0 {
		status = append(status, 0x10) // field 2 (failure_reason), wire type 0 (varint)
		status = appendProtoVarint(status, uint64(failureReason))
	}
	if message != "" {
		status = append(status, 0x1A) // field 3 (message), wire type 2 (length-delimited)
		status = appendProtoVarint(status, uint64(len(message)))
		status = append(status, message...)
	}

	outer := make([]byte, 0, len(status)+4)
	outer = append(outer, 0x12) // VoiceServerMessage.status (field 2, wire type 2)
	outer = appendProtoVarint(outer, uint64(len(status)))
	outer = append(outer, status...)
	return outer
}

// handleVoiceHealth proxies GET /voice/health to the active Antigravity language_server.
func (p *Proxy) handleVoiceHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.method_not_allowed"), http.StatusMethodNotAllowed)
		return
	}
	if _, ok := validateUpstreamProxySubpath(r.URL, "/voice/"); !ok {
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.invalid_voice_path"), http.StatusBadRequest)
		return
	}
	p.mu.RLock()
	rp := p.activeProxy
	p.mu.RUnlock()

	if rp == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"ready":false,"state":"unavailable"}`))
		return
	}
	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = "/voice/health"
	fwdReq.URL.RawPath = ""
	rp.ServeHTTP(w, fwdReq)
}

var (
	voiceUpstreamCloseGrace     = 500 * time.Millisecond
	voicePostCloseRefreshDelays = []time.Duration{
		500 * time.Millisecond,
		1500 * time.Millisecond,
		3500 * time.Millisecond,
		7000 * time.Millisecond,
		12000 * time.Millisecond,
	}
	voiceLiveStreamTouchInterval = 1200 * time.Millisecond
	voiceSummaryPollInterval     = 2000 * time.Millisecond
	voiceSummaryPollMaxAttempts  = 7
)

// HandleVoiceWebSocket proxies full-duplex binary Protobuf voice streams (/voice/ws)
// between mobile/web clients and the upstream Antigravity language_server.
func (p *Proxy) HandleVoiceWebSocket(w http.ResponseWriter, r *http.Request) {
	cascadeID := strings.TrimSpace(r.URL.Query().Get("conversation_id"))
	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}
	if port <= 0 {
		http.Error(w, i18n.CatFor(resolveRequestUILang(r), "api.err.upstream_unavailable"), http.StatusServiceUnavailable)
		return
	}

	deviceID := p.resolveDeviceID(r)
	sanitizeWebSocketHeaders(r)

	clientConn, err := voiceUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[VoiceWS] Upgrade failed", "err", err)
		return
	}
	defer clientConn.Close()
	defer p.trackWSConnForDevice(clientConn, deviceID)()
	if deviceID != "" && !p.isDeviceValid(deviceID) {
		return
	}

	upstreamURL := p.upstreamWSURL(port, "/voice/ws")
	if cleanQuery := stripGatewayAuthQuery(r.URL.RawQuery); cleanQuery != "" {
		upstreamURL += "?" + cleanQuery
	}

	dialer := websocket.Dialer{
		TLSClientConfig:   localtls.ClientConfig(),
		NetDialContext:    localtls.DialContext,
		NetDialTLSContext: localtls.DialTLSContext,
		HandshakeTimeout:  8 * time.Second,
		ReadBufferSize:    32 * 1024,
		WriteBufferSize:   32 * 1024,
		EnableCompression: false,
		Subprotocols:      []string{"jetski-voice-proto"},
	}

	reqHeader := make(http.Header)
	if token != "" {
		reqHeader.Set("x-codeium-csrf-token", token)
	}

	upstreamConn, resp, err := dialer.DialContext(r.Context(), upstreamURL, reqHeader)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
			_ = resp.Body.Close()
		}
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			p.markVoiceRelayDisabled()
			slog.Warn(fmt.Sprintf("[VoiceWS] Upstream /voice/ws returned 404 (%s): real-time voice relay is disabled on this backend (e.g. agy CLI remote-control serve); use streaming voice dictation instead", redactURLQueryForLog(upstreamURL)))
			frame := encodeVoiceSessionFailedFrame(voiceFailureReasonRelayDisabled, voiceRelayDisabledDefaultMessage)
			_ = clientConn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			_ = clientConn.WriteMessage(websocket.BinaryMessage, frame)
			_ = clientConn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(voiceCloseCodeRelayDisabled, "voice_relay_disabled"),
				time.Now().Add(2*time.Second),
			)
			return
		}
		slog.Warn(fmt.Sprintf("[VoiceWS] Upstream dial failed (%s)", redactURLQueryForLog(upstreamURL)), "err", err)
		if resp != nil {
			slog.Info(fmt.Sprintf("[VoiceWS] Upstream response status: %d", resp.StatusCode))
		}
		_ = clientConn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "Upstream voice connection failed"),
			time.Now().Add(2*time.Second),
		)
		return
	}
	p.markVoiceRelayEnabled()
	defer upstreamConn.Close()
	defer p.trackWSConnForDevice(upstreamConn, deviceID)()

	var activeCascadeMu sync.Mutex
	effectiveCascadeID := cascadeID
	markedActiveID := ""
	setEffectiveCascadeID := func(nextID string) string {
		nextID = strings.TrimSpace(nextID)
		activeCascadeMu.Lock()
		defer activeCascadeMu.Unlock()
		if nextID != "" && nextID != effectiveCascadeID {
			if markedActiveID != "" {
				MarkVoiceCallActive(markedActiveID, false)
			}
			effectiveCascadeID = nextID
			markedActiveID = nextID
			MarkVoiceCallActive(nextID, true)
		} else if markedActiveID == "" && effectiveCascadeID != "" {
			markedActiveID = effectiveCascadeID
			MarkVoiceCallActive(effectiveCascadeID, true)
		}
		return effectiveCascadeID
	}
	getEffectiveCascadeID := func() string {
		activeCascadeMu.Lock()
		defer activeCascadeMu.Unlock()
		return effectiveCascadeID
	}
	if effectiveCascadeID != "" {
		setEffectiveCascadeID(effectiveCascadeID)
	}
	defer func() {
		activeCascadeMu.Lock()
		prev := markedActiveID
		markedActiveID = ""
		activeCascadeMu.Unlock()
		if prev != "" {
			MarkVoiceCallActive(prev, false)
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)

	const voiceWSTimeout = 60 * time.Second
	const maxVoiceMessageSize = 4 * 1024 * 1024 // 4MB ceiling for voice protobuf frames

	clientConn.SetReadLimit(maxVoiceMessageSize)
	clientConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
	clientConn.SetPongHandler(func(string) error {
		clientConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
		return nil
	})
	upstreamConn.SetReadLimit(maxVoiceMessageSize)
	upstreamConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
	upstreamConn.SetPongHandler(func(string) error {
		upstreamConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
		return nil
	})

	stopHeartbeat := make(chan struct{})
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			close(stopHeartbeat)
			_ = clientConn.Close()
			_ = upstreamConn.Close()
		})
	}
	defer closeBoth()

	voiceClientWriter := newWSConnWriter(clientConn, 10*time.Second)
	voiceUpstreamWriter := newWSConnWriter(upstreamConn, 10*time.Second)

	voiceSess := p.registerVoiceSession(effectiveCascadeID, voiceClientWriter)
	defer p.unregisterVoiceSession(voiceSess)

	safeGo("voiceWS.heartbeat", func() {
		interval := wsProxyHeartbeatInterval
		if interval <= 0 {
			interval = 20 * time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-ticker.C:
				_ = voiceClientWriter.SendPing(5 * time.Second)
				_ = voiceUpstreamWriter.SendPing(5 * time.Second)
			}
		}
	})

	upstreamDone := make(chan struct{})

	// Pump: Client -> Upstream (16kHz PCM16LE mic_audio & settings_update binary frames)
	safeGo("voiceWS.clientToUpstream", func() {
		defer wg.Done()
		defer closeBoth()
		for {
			msgType, data, err := clientConn.ReadMessage()
			if err != nil {
				closeCode := websocket.CloseNormalClosure
				closeText := "User hang up"
				if ce, ok := err.(*websocket.CloseError); ok && ce.Code >= 1000 && ce.Code < 5000 && ce.Code != websocket.CloseNoStatusReceived && ce.Code != websocket.CloseAbnormalClosure {
					closeCode = ce.Code
					closeText = ce.Text
				}
				// Always forward a clean Close frame upstream and allow a brief grace window so
				// Antigravity 2.36.0+ can persist spoken voice context into the local conversation.
				_ = voiceUpstreamWriter.WriteClose(closeCode, closeText, time.Second)
				if voiceUpstreamCloseGrace > 0 {
					select {
					case <-upstreamDone:
					case <-time.After(voiceUpstreamCloseGrace):
					}
				}
				break
			}
			clientConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
			if err := voiceUpstreamWriter.WriteMessage(msgType, data); err != nil {
				break
			}
		}
	})

	// Pump: Upstream -> Client (24kHz PCM16LE voice_audio, status, transcripts, clear_audio)
	safeGo("voiceWS.upstreamToClient", func() {
		defer close(upstreamDone)
		defer wg.Done()
		defer closeBoth()
		var lastLiveTouch time.Time
		for {
			msgType, data, err := upstreamConn.ReadMessage()
			if err != nil {
				if ce, ok := err.(*websocket.CloseError); ok && ce.Code >= 1000 && ce.Code < 5000 && ce.Code != websocket.CloseNoStatusReceived && ce.Code != websocket.CloseAbnormalClosure {
					_ = voiceClientWriter.WriteClose(ce.Code, ce.Text, time.Second)
				}
				break
			}
			upstreamConn.SetReadDeadline(time.Now().Add(voiceWSTimeout))
			if msgType == websocket.BinaryMessage && len(data) > 0 {
				boundCID, hasActivity, hasAudio := inspectVoiceServerFrameEx(data)
				if hasAudio {
					p.noteVoiceSessionServerAudio(voiceSess, time.Now())
				}
				cid := getEffectiveCascadeID()
				if boundCID != "" && boundCID != cid {
					cid = setEffectiveCascadeID(boundCID)
					p.rebindVoiceSession(voiceSess, cid)
					ClearTrajectoryCache(cid)
					ClearVoiceChatsCache(cid)
					MarkCascadeMutated(cid, 8*time.Second)
					p.notifyStreamTouch(cid)
					lastLiveTouch = time.Now()
				} else if hasActivity && cid != "" {
					TouchVoiceCallRecent(cid, 30*time.Second)
					if voiceLiveStreamTouchInterval <= 0 || time.Since(lastLiveTouch) >= voiceLiveStreamTouchInterval {
						lastLiveTouch = time.Now()
						MarkCascadeMutated(cid, 6*time.Second)
						ClearVoiceChatsCache(cid)
						p.notifyStreamTouch(cid)
					}
				}
			}
			if err := voiceClientWriter.WriteMessage(msgType, data); err != nil {
				break
			}
		}
	})

	wg.Wait()

	// Antigravity 2.36–2.39 persists spoken voice transcripts & async AI summaries into /voice/chats
	// and may also finalize handoff steps shortly after /voice/ws closes. Invalidate both trajectory
	// and voice-chats caches and wake connected streams across the post-hangup persistence window.
	finalCascadeID := getEffectiveCascadeID()
	if finalCascadeID != "" {
		TouchVoiceCallRecent(finalCascadeID, 25*time.Second)
		ClearTrajectoryCache(finalCascadeID)
		ClearVoiceChatsCache(finalCascadeID)
		MarkCascadeMutated(finalCascadeID, 16*time.Second)
		p.notifyStreamTouch(finalCascadeID)
		delays := append([]time.Duration(nil), voicePostCloseRefreshDelays...)
		if len(delays) > 0 {
			cid, waitList := finalCascadeID, delays
			stopCh := p.queueStopCh
			safeGo("voiceWS.postCloseRefresh", func() {
				var prev time.Duration
				for _, d := range waitList {
					step := d - prev
					if step > 0 && !sleepWithStopCh(step, stopCh) {
						return
					}
					prev = d
					ClearTrajectoryCache(cid)
					ClearVoiceChatsCache(cid)
					p.notifyStreamTouch(cid)
				}
				// Continue lightweight refresh while upstream async call summarization is still pending.
				if voiceSummaryPollInterval > 0 {
					for attempt := 0; attempt < voiceSummaryPollMaxAttempts && HasPendingVoiceSummary(cid); attempt++ {
						if !sleepWithStopCh(voiceSummaryPollInterval, stopCh) {
							return
						}
						ClearVoiceChatsCache(cid)
						p.notifyStreamTouch(cid)
					}
				}
			})
		}
	}
}

func sleepWithStopCh(d time.Duration, stopCh <-chan struct{}) bool {
	if d <= 0 {
		select {
		case <-stopCh:
			return false
		default:
			return true
		}
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-stopCh:
		return false
	case <-timer.C:
		return true
	}
}
