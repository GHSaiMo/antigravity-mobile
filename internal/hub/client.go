package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"
)

func validateDialTargetIP(host, resolvedAddr string) error {
	resolvedHost, _, err := net.SplitHostPort(resolvedAddr)
	if err != nil {
		resolvedHost = resolvedAddr
	}
	resolvedHost = strings.Trim(strings.TrimSpace(resolvedHost), "[]")
	normalizedHost := strings.TrimRight(strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]")), ".")
	if isLoopbackHost(normalizedHost) {
		if !auth.IsLoopbackAddr(resolvedHost) {
			return fmt.Errorf("refusing non-loopback resolved IP %s for loopback host %q", resolvedHost, host)
		}
		return nil
	}
	if strings.HasSuffix(normalizedHost, ".local") {
		if !auth.IsPrivateLANAddr(resolvedHost) && !auth.IsLoopbackAddr(resolvedHost) {
			return fmt.Errorf("refusing non-LAN resolved IP %s for .local host %q", resolvedHost, host)
		}
	}
	return nil
}

func dialNodeTCP(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout:   800 * time.Millisecond,
		KeepAlive: 30 * time.Second,
	}
	if host, _, err := net.SplitHostPort(addr); err == nil {
		normalizedHost := strings.TrimRight(strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]")), ".")
		if isLoopbackHost(normalizedHost) || strings.HasSuffix(normalizedHost, ".local") {
			targetHost := normalizedHost
			dialer.Control = func(_, resolvedAddr string, _ syscall.RawConn) error {
				return validateDialTargetIP(targetHost, resolvedAddr)
			}
		}
	}
	return dialer.DialContext(ctx, network, addr)
}

// nodeTransport builds a tuned HTTP transport for fast LAN node communication.
func newNodeTransport() *http.Transport {
	return newNodeTransportWithDialer(nil)
}

func newNodeTransportWithDialer(dialCtx func(context.Context, string, string) (net.Conn, error)) *http.Transport {
	if dialCtx == nil {
		dialCtx = dialNodeTCP
	}
	return &http.Transport{
		Proxy:                 nil, // LAN & virtual node traffic must NEVER traverse system HTTP proxies
		DialContext:           dialCtx,
		MaxIdleConns:          128,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   2 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func (h *Hub) applyNodeHeaders(dst http.Header, src http.Header, node NodeConfig) {
	if src != nil {
		// Strip RFC 7230 §6.1 dynamic hop-by-hop headers declared via Connection.
		var dynamicHop map[string]struct{}
		for _, connVal := range src.Values("Connection") {
			for _, tok := range strings.Split(connVal, ",") {
				if name := strings.ToLower(strings.TrimSpace(tok)); name != "" {
					if dynamicHop == nil {
						dynamicHop = make(map[string]struct{})
					}
					dynamicHop[name] = struct{}{}
				}
			}
		}
		for k, vals := range src {
			lk := strings.ToLower(strings.TrimSpace(k))
			if isHopByHopHeader(lk) ||
				isSensitiveForwardHeader(lk) ||
				strings.EqualFold(k, "Authorization") ||
				strings.EqualFold(k, "Cookie") ||
				strings.EqualFold(k, "Host") ||
				strings.EqualFold(k, "Accept-Encoding") ||
				strings.EqualFold(k, HeaderHubForwarded) ||
				strings.EqualFold(k, HeaderHubToken) ||
				strings.EqualFold(k, HeaderHubURL) ||
				strings.EqualFold(k, HeaderHubNodeID) {
				continue
			}
			if _, isDyn := dynamicHop[lk]; isDyn {
				continue
			}
			for _, v := range vals {
				dst.Add(k, v)
			}
		}
	}
	dst.Set(HeaderHubForwarded, "1")
	if node.Token != "" {
		dst.Set(HeaderHubToken, node.Token)
		dst.Set("Authorization", "Bearer "+node.Token)
	}
	if adv := NormalizeBaseURL(h.opts.AdvertiseURL); adv != "" {
		dst.Set(HeaderHubURL, adv)
	} else {
		dst.Del(HeaderHubURL)
	}
}

func isHopByHopHeader(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailer", "transfer-encoding", "upgrade", "proxy-connection":
		return true
	default:
		return false
	}
}

// isSensitiveForwardHeader identifies Hub-local credentials, internal E2EE headers, browser
// origin/referer headers (which may leak Hub query tokens or trigger CSRF host mismatch on LAN
// nodes), and reverse-proxy/tunnel forwarding metadata that must never leak to remote nodes.
func isSensitiveForwardHeader(lowerKey string) bool {
	if strings.HasPrefix(lowerKey, "x-mgy-e2ee-") {
		return true
	}
	switch lowerKey {
	case "x-codeium-csrf-token",
		"x-antigravity-csrf-token",
		"x-sidecar-token",
		"x-admin-token",
		"x-auth-token",
		"x-device-token",
		"x-forwarded-for",
		"x-forwarded-host",
		"x-forwarded-proto",
		"x-real-ip",
		"forwarded",
		"cf-connecting-ip",
		"cf-ray",
		"cf-visitor",
		"origin",
		"referer":
		return true
	default:
		return false
	}
}

// isCleanHubPath reports whether p is a canonical absolute URL path without "." / ".." traversal
// segments, backslashes, or double slashes that could bypass exact Hub-pinned route guards.
func isCleanHubPath(p string) bool {
	if p == "" || !strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.Contains(p, "//") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	cleaned := path.Clean(p)
	if cleaned == p {
		return true
	}
	return strings.HasSuffix(p, "/") && cleaned+"/" == p
}

// sanitizeNodeQuery validates rawQuery fail-closed and strips Hub client credentials
// (token, auth_token, ticket) and Hub routing hints (node, mgy_node) case-insensitively
// so compromised remote nodes can never harvest Hub user auth credentials.
func sanitizeNodeQuery(rawQuery string) (string, error) {
	if rawQuery == "" {
		return "", nil
	}
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", fmt.Errorf("malformed query string: %w", err)
	}
	for k := range q {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "token", "auth_token", "ticket", "node", "mgy_node":
			delete(q, k)
		}
	}
	return q.Encode(), nil
}

// buildNodeURL constructs the full target URL for a node given path and raw query.
func buildNodeURL(baseURL, reqPath, rawQuery string) (string, error) {
	if !isCleanHubPath(reqPath) {
		return "", fmt.Errorf("invalid node request path %q", reqPath)
	}
	cleanQuery, err := sanitizeNodeQuery(rawQuery)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	u.Path = strings.TrimRight(u.Path, "/") + reqPath
	u.RawQuery = cleanQuery
	return u.String(), nil
}

// doNodeJSON performs a short/bounded HTTP request to a remote node and returns status code + body.
func (h *Hub) doNodeRequest(ctx context.Context, client *http.Client, node NodeConfig, method, reqPath, rawQuery string, body []byte, contentType string) (int, http.Header, []byte, error) {
	targetURL, err := buildNodeURL(node.BaseURL, reqPath, rawQuery)
	if err != nil {
		return 0, nil, nil, err
	}
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return 0, nil, nil, err
	}
	h.applyNodeHeaders(req.Header, nil, node)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if strings.HasPrefix(reqPath, "/api/exa.") || strings.HasPrefix(reqPath, "/exa.") {
		req.Header.Set("Connect-Protocol-Version", "1")
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return resp.StatusCode, resp.Header, nil, err
	}
	return resp.StatusCode, resp.Header, respBody, nil
}

// rejectAllRedirects prevents Hub HTTP clients from following redirects that could leak
// custom auth headers (X-Mgy-Hub-Token) or credentials across origins, and lets reverse-proxied
// 3xx responses pass through untouched to the caller.
func rejectAllRedirects(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

// rejectCrossOriginOrDowngradeRedirect blocks cross-origin redirects and HTTPS->HTTP downgrades
// on credential-bearing NodeAgent HTTP clients.
func rejectCrossOriginOrDowngradeRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	if len(via) >= 5 {
		return fmt.Errorf("too many redirects")
	}
	orig := via[0].URL
	prev := via[len(via)-1].URL
	if strings.EqualFold(prev.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("refusing HTTPS to HTTP redirect downgrade to %s", req.URL.Redacted())
	}
	if !strings.EqualFold(req.URL.Scheme, orig.Scheme) || !strings.EqualFold(req.URL.Host, orig.Host) {
		return fmt.Errorf("refusing cross-origin redirect from %s://%s to %s://%s", orig.Scheme, orig.Host, req.URL.Scheme, req.URL.Host)
	}
	return nil
}

// forwardHooks separates status-only hooks (which run as soon as response headers arrive
// with zero response-body buffering) from body-inspecting hooks (which only apply to
// bounded non-streaming JSON responses).
type forwardHooks struct {
	onStatus    func(statusCode int)
	inspectBody func(statusCode int, body []byte)
}

func isStreamingHTTPResponse(reqPath string, respHeader http.Header) bool {
	if strings.Contains(reqPath, "Stream") || strings.Contains(reqPath, "stream") {
		return true
	}
	ct := strings.ToLower(strings.TrimSpace(respHeader.Get("Content-Type")))
	return strings.HasPrefix(ct, "text/event-stream") ||
		strings.HasPrefix(ct, "application/connect+") ||
		strings.HasPrefix(ct, "application/grpc")
}

func streamCopyWithFlush(w http.ResponseWriter, r io.Reader) {
	flusher, canFlush := w.(http.Flusher)
	bufPtr := hubWSCopyBufferPool.Get().(*[]byte)
	defer hubWSCopyBufferPool.Put(bufPtr)
	buf := *bufPtr
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			if _, wErr := w.Write(buf[:n]); wErr != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if readErr != nil {
			return
		}
	}
}

// forwardHTTPToNode transparently reverse-proxies an HTTP request (including streaming responses)
// to the target remote node, optionally overriding path, rawQuery, or body bytes.
// Status-only hooks (hooks.onStatus) run immediately after response headers arrive with zero
// body buffering. Body-inspecting hooks (hooks.inspectBody) buffer up to 8 MiB ONLY for
// non-streaming responses and never block streaming paths/Content-Types.
func (h *Hub) forwardHTTPToNode(
	w http.ResponseWriter,
	r *http.Request,
	node NodeConfig,
	overridePath string,
	overrideRawQuery *string,
	overrideBody []byte,
	hooks *forwardHooks,
) {
	reqPath := r.URL.Path
	if overridePath != "" {
		reqPath = overridePath
	}
	rawQuery := r.URL.RawQuery
	if overrideRawQuery != nil {
		rawQuery = *overrideRawQuery
	}
	targetURL, err := buildNodeURL(node.BaseURL, reqPath, rawQuery)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "invalid node url")
		return
	}

	var bodyReader io.Reader
	if overrideBody != nil {
		bodyReader = bytes.NewReader(overrideBody)
	} else if r.Body != nil {
		bodyReader = r.Body
	}

	outReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, bodyReader)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "failed to construct upstream request")
		return
	}
	h.applyNodeHeaders(outReq.Header, r.Header, node)
	if overrideBody != nil {
		outReq.ContentLength = int64(len(overrideBody))
		outReq.Header.Set("Content-Length", strconv.Itoa(len(overrideBody)))
	} else if r.ContentLength >= 0 {
		outReq.ContentLength = r.ContentLength
	}

	// Pick streaming client (no 30s rpcClient cap) for streaming endpoints, file transfers,
	// and slow mutating RPCs that may ingest large video/media attachments upstream.
	client := h.rpcClient
	if strings.Contains(reqPath, "Stream") || strings.Contains(reqPath, "stream") ||
		strings.HasPrefix(reqPath, "/api/v1/files/") || strings.HasPrefix(reqPath, "/api/v1/attachments") ||
		isRPCMethod(reqPath, "SendUserCascadeMessage") ||
		reqPath == "/gateway/btw/start" || reqPath == "/gateway/btw/reply" ||
		reqPath == "/api/v1/cockpit/switch" || reqPath == "/api/v1/cockpit/quota-warmup/trigger" {
		client = h.streamClient
	}

	resp, err := client.Do(outReq)
	if err != nil {
		if r.Context().Err() == nil && !errors.Is(err, context.Canceled) {
			h.markNodeError(node.ID, err)
		}
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("node %s unreachable: %v", node.Name, err))
		return
	}
	defer resp.Body.Close()

	const maxHubInspectResponseBytes = 8 << 20 // 8 MiB passive inspection cap

	if hooks != nil && hooks.inspectBody != nil && !isStreamingHTTPResponse(reqPath, resp.Header) {
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxHubInspectResponseBytes+1))
		if readErr != nil {
			writeJSONError(w, http.StatusBadGateway, "failed to read node response")
			return
		}
		if len(respBytes) <= maxHubInspectResponseBytes {
			hooks.inspectBody(resp.StatusCode, respBytes)
			if hooks.onStatus != nil {
				hooks.onStatus(resp.StatusCode)
			}
			copyRemoteResponseHeaders(w.Header(), resp.Header, reqPath, true)
			w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
			w.WriteHeader(resp.StatusCode)
			_, _ = w.Write(respBytes)
			return
		}
		// Response exceeds passive JSON inspection cap: skip body parsing, preserve upstream
		// framing/Content-Length, and stream the buffered prefix plus remainder with flushing.
		hooks.inspectBody(resp.StatusCode, nil)
		if hooks.onStatus != nil {
			hooks.onStatus(resp.StatusCode)
		}
		copyRemoteResponseHeaders(w.Header(), resp.Header, reqPath, false)
		w.WriteHeader(resp.StatusCode)
		if _, wErr := w.Write(respBytes); wErr != nil {
			return
		}
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		streamCopyWithFlush(w, resp.Body)
		return
	}

	if hooks != nil && hooks.onStatus != nil {
		hooks.onStatus(resp.StatusCode)
	}
	copyRemoteResponseHeaders(w.Header(), resp.Header, reqPath, false)
	w.WriteHeader(resp.StatusCode)
	streamCopyWithFlush(w, resp.Body)
}

func isBlockedRemoteResponseHeader(lowerKey string) bool {
	switch lowerKey {
	case "set-cookie",
		"set-cookie2",
		"strict-transport-security",
		"x-frame-options",
		"x-content-type-options",
		"referrer-policy",
		"permissions-policy",
		"feature-policy",
		"access-control-allow-origin",
		"access-control-allow-credentials",
		"access-control-allow-methods",
		"access-control-allow-headers",
		"access-control-expose-headers",
		"access-control-max-age",
		"x-antigravity-cloud-url",
		"x-antigravity-lan-url",
		"service-worker-allowed",
		"clear-site-data",
		"content-security-policy-report-only":
		return true
	default:
		return false
	}
}

func isRestrictiveSandboxCSP(raw string) bool {
	v := strings.TrimSpace(raw)
	if v == "" || strings.ContainsAny(v, "\r\n,") {
		return false
	}
	hasDefaultNone := false
	hasStrictSandbox := false
	seenScriptSrc := false
	seenScriptSrcElem := false
	seenScriptSrcAttr := false
	seenObjectSrc := false
	seenBaseURI := false
	for _, part := range strings.Split(v, ";") {
		fields := strings.Fields(strings.ToLower(strings.TrimSpace(part)))
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "default-src":
			// Per CSP3 §2.2.1, duplicate directives are ignored (first wins), so reject any
			// permissive or duplicate default-src instead of skipping it.
			if hasDefaultNone || len(fields) != 2 || fields[1] != "'none'" {
				return false
			}
			hasDefaultNone = true
		case "sandbox":
			// Only accept a single bare `sandbox` (reject `sandbox allow-scripts`, `sandbox allow-same-origin`, or duplicates).
			if hasStrictSandbox || len(fields) != 1 {
				return false
			}
			hasStrictSandbox = true
		case "script-src":
			if seenScriptSrc || len(fields) != 2 || fields[1] != "'none'" {
				return false
			}
			seenScriptSrc = true
		case "script-src-elem":
			if seenScriptSrcElem || len(fields) != 2 || fields[1] != "'none'" {
				return false
			}
			seenScriptSrcElem = true
		case "script-src-attr":
			if seenScriptSrcAttr || len(fields) != 2 || fields[1] != "'none'" {
				return false
			}
			seenScriptSrcAttr = true
		case "object-src":
			if seenObjectSrc || len(fields) != 2 || fields[1] != "'none'" {
				return false
			}
			seenObjectSrc = true
		case "base-uri":
			if seenBaseURI || len(fields) != 2 || fields[1] != "'none'" {
				return false
			}
			seenBaseURI = true
		case "report-uri", "report-to":
			return false
		}
	}
	return hasDefaultNone && hasStrictSandbox
}

func isCrossNodeFilePath(reqPath string) bool {
	return reqPath == "/api/v1/files/raw" ||
		reqPath == "/api/v1/files/zip-entry" ||
		strings.HasPrefix(reqPath, "/static/artifacts/")
}

func isSafePassiveFileMediaType(mediaType string) bool {
	switch mediaType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp",
		"image/x-icon", "image/vnd.microsoft.icon", "image/avif", "image/heic", "image/heif",
		"audio/mpeg", "audio/wav", "audio/mp4", "audio/amr", "audio/aac", "audio/ogg", "audio/webm", "audio/flac",
		"video/mp4", "video/webm", "video/quicktime", "video/ogg",
		"text/plain", "text/csv", "text/markdown", "text/yaml", "application/json":
		return true
	default:
		return false
	}
}

const (
	remoteFileSandboxCSP = "default-src 'none'; sandbox"
	remoteFilePDFSafeCSP = "default-src 'none'; script-src 'none'; object-src 'self'; base-uri 'none'"
)

// copyRemoteResponseHeaders filters untrusted headers from a remote Hub node before copying them
// to the client response. It strips RFC 7230 hop-by-hop headers (including dynamic Connection-listed
// headers) and security/origin-sensitive headers, NEVER deletes Hub's pre-set Content-Security-Policy,
// intersects restrictive sandbox CSPs via dst.Add, and enforces a fail-closed sandbox/PDF-safe CSP on
// cross-node file/artifact endpoints even when a remote node omits CSP.
func copyRemoteResponseHeaders(dst, src http.Header, reqPath string, stripContentLength bool) {
	dynamicHopByHop := make(map[string]struct{})
	for _, connVal := range src.Values("Connection") {
		for _, tok := range strings.Split(connVal, ",") {
			if name := strings.ToLower(strings.TrimSpace(tok)); name != "" {
				dynamicHopByHop[name] = struct{}{}
			}
		}
	}

	appendedSandboxCSP := false
	for k, vals := range src {
		lowerK := strings.ToLower(strings.TrimSpace(k))
		if isHopByHopHeader(lowerK) {
			continue
		}
		if _, isDyn := dynamicHopByHop[lowerK]; isDyn {
			continue
		}
		if stripContentLength && lowerK == "content-length" {
			continue
		}
		if isBlockedRemoteResponseHeader(lowerK) {
			continue
		}
		if lowerK == "content-security-policy" {
			// CRITICAL: never call dst.Del("Content-Security-Policy"); preserve Hub's pre-set CSP
			// and only intersect genuinely restrictive sandbox policies via dst.Add.
			for _, v := range vals {
				if isRestrictiveSandboxCSP(v) {
					dst.Add("Content-Security-Policy", strings.TrimSpace(v))
					appendedSandboxCSP = true
				}
			}
			continue
		}
		dst.Del(k)
		for _, v := range vals {
			dst.Add(k, v)
		}
	}

	if isCrossNodeFilePath(reqPath) && !appendedSandboxCSP {
		ctVals := dst.Values("Content-Type")
		mediaType := ""
		if len(ctVals) == 1 {
			rawCT := strings.TrimSpace(ctVals[0])
			if rawCT != "" {
				if parsed, _, err := mime.ParseMediaType(rawCT); err == nil {
					mediaType = strings.ToLower(strings.TrimSpace(parsed))
				} else {
					mediaType = strings.ToLower(strings.TrimSpace(strings.SplitN(rawCT, ";", 2)[0]))
				}
			}
		}
		if mediaType == "application/pdf" {
			dst.Add("Content-Security-Policy", remoteFilePDFSafeCSP)
		} else if !isSafePassiveFileMediaType(mediaType) {
			dst.Add("Content-Security-Policy", remoteFileSandboxCSP)
		}
	}
}

func copyResponseHeaders(dst, src http.Header, stripContentLength bool) {
	for k, vals := range src {
		if isHopByHopHeader(k) {
			continue
		}
		if stripContentLength && strings.EqualFold(k, "Content-Length") {
			continue
		}
		dst.Del(k)
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

// probeNode fetches /gateway/status?summary=1 from a single remote node within the short probe timeout.
func (h *Hub) probeNode(ctx context.Context, node NodeConfig) NodeStatus {
	start := time.Now()
	st := NodeStatus{
		ID:      node.ID,
		Name:    node.Name,
		BaseURL: node.BaseURL,
		OS:      node.OS,
		Version: node.Version,
		Static:  node.Static,
		Virtual: node.Virtual,
		Enabled: node.Enabled,
	}
	if !node.Enabled {
		st.LastError = "disabled"
		return st
	}

	pctx, cancel := context.WithTimeout(ctx, h.probeTimeout)
	defer cancel()

	code, _, body, err := h.doNodeRequest(pctx, h.probeClient, node, http.MethodGet, "/gateway/status", "summary=1", nil, "")
	if err != nil {
		st.LastError = err.Error()
		return st
	}
	if code != http.StatusOK {
		st.LastError = fmt.Sprintf("HTTP %d", code)
		return st
	}

	var gwStatus proxy.GatewayStatus
	if err := json.Unmarshal(body, &gwStatus); err != nil {
		st.LastError = "invalid status json"
		return st
	}
	st.Online = true
	st.LSHealthy = strings.EqualFold(gwStatus.Status, "connected")
	st.LatencyMs = time.Since(start).Milliseconds()
	st.LastSeen = time.Now()
	st.Summary = gwStatus.Summary
	st.CloudConversations = gwStatus.CloudConversations
	st.CloudBackend = gwStatus.CloudBackend
	if gwStatus.OS != "" {
		st.OS = gwStatus.OS
	}
	if st.Name == "" && gwStatus.GatewayName != "" {
		st.Name = gwStatus.GatewayName
	}
	return st
}
