package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

func isTerminalRPCPath(reqPath string) bool {
	return strings.HasSuffix(reqPath, "/ListTerminals") ||
		strings.HasSuffix(reqPath, "/CreateTerminal") ||
		strings.HasSuffix(reqPath, "/SendTerminalInput") ||
		strings.HasSuffix(reqPath, "/CloseTerminal") ||
		strings.HasSuffix(reqPath, "/StreamTerminalOutput")
}

var allowedUpstreamRPCServicePrefixes = []string{
	"/exa.language_server_pb.",
	"/exa.browser_viewer_pb.",
	"/exa.remoting.",
	"/product.v1.",
}

func isAllowedUpstreamRPCPath(reqPath string) bool {
	if reqPath == "" || strings.Contains(reqPath, "..") || strings.Contains(reqPath, "\\") {
		return false
	}
	if path.Clean(reqPath) != reqPath {
		return false
	}
	for _, prefix := range allowedUpstreamRPCServicePrefixes {
		if strings.HasPrefix(reqPath, prefix) {
			return true
		}
	}
	return false
}

func isTurboAutoExecutionPolicy(val string) bool {
	execPol := strings.TrimSpace(val)
	return isTurboOrAutoRunMode(execPol) ||
		strings.EqualFold(execPol, "CASCADE_COMMANDS_AUTO_EXECUTION_TURBO") ||
		strings.EqualFold(execPol, "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER") ||
		strings.EqualFold(execPol, "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO") ||
		strings.EqualFold(execPol, "EAGER")
}

func isTurboFileAccessPolicy(val string) bool {
	filePol := strings.TrimSpace(val)
	return strings.EqualFold(filePol, "FILE_ACCESS_POLICY_ALLOW") ||
		strings.EqualFold(filePol, "AGENT_SETTING_POLICY_ALLOW") ||
		strings.EqualFold(filePol, "ALLOW")
}

func permissionObjectRequestsTurbo(obj map[string]interface{}) bool {
	if obj == nil {
		return false
	}
	for _, k := range []string{"preset", "mode", "permissionPreset", "permission_preset"} {
		val, exists := obj[k]
		if !exists || val == nil {
			continue
		}
		s, ok := val.(string)
		if !ok {
			// Fail closed on numeric proto enum (e.g. 3) or unexpected non-string value.
			return true
		}
		if _, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			return true
		}
		if isTurboOrAutoRunMode(s) {
			return true
		}
	}
	for _, k := range []string{"autoExecutionPolicy", "auto_execution_policy"} {
		val, exists := obj[k]
		if !exists || val == nil {
			continue
		}
		s, ok := val.(string)
		if !ok {
			return true
		}
		if _, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			return true
		}
		if isTurboAutoExecutionPolicy(s) {
			return true
		}
	}
	for _, k := range []string{"nonWorkspaceFileAccessPolicy", "non_workspace_file_access_policy"} {
		val, exists := obj[k]
		if !exists || val == nil {
			continue
		}
		s, ok := val.(string)
		if !ok {
			return true
		}
		if _, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			return true
		}
		if isTurboFileAccessPolicy(s) {
			return true
		}
	}
	return false
}

func updatePermissionSettingsRequestsTurbo(body []byte) bool {
	if len(bytes.TrimSpace(body)) == 0 {
		return false
	}
	var root map[string]interface{}
	if err := json.Unmarshal(body, &root); err != nil || root == nil {
		// Fail closed on non-JSON (e.g. binary protobuf) or non-object JSON when MGY_DISABLE_TURBO=1.
		return true
	}
	if permissionObjectRequestsTurbo(root) {
		return true
	}
	if rawSettings, exists := root["settings"]; exists && rawSettings != nil {
		settingsMap, ok := rawSettings.(map[string]interface{})
		if !ok {
			return true
		}
		if permissionObjectRequestsTurbo(settingsMap) {
			return true
		}
	}
	return false
}

func (p *Proxy) handleRpcProxy(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() {
		dur := time.Since(start)
		if dur > 100*time.Millisecond &&
			!strings.Contains(r.URL.Path, "Stream") &&
			!strings.Contains(r.URL.Path, "Subscribe") &&
			!strings.Contains(r.URL.Path, "Watch") &&
			// Whitelist: these are known upstream-bound slow RPCs that are now cached at the
			// gateway layer or are inherently full-scan operations; do not spam the log.
			!strings.HasSuffix(r.URL.Path, "/GetCascadeNuxes") &&
			!strings.HasSuffix(r.URL.Path, "/GetAuthStatus") &&
			!strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") &&
			!strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			slog.Warn(fmt.Sprintf("[RPC] ⚠️ SLOW: %s in %v", r.URL.Path, dur))
		}
	}()
	reqPath := strings.TrimPrefix(r.URL.Path, "/api")
	if !isAllowedUpstreamRPCPath(reqPath) {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost && !isReadOnlyRPC(r.URL.Path) {
		// Any non-read RPC may change the cascade list; drop the shared snapshot once it completes.
		defer p.invalidateAllTrajectories()
	}
	p.mu.RLock()
	rp := p.activeProxy
	port := p.activePort
	token := p.activeToken
	p.mu.RUnlock()

	if verboseRPC {
		slog.Info(fmt.Sprintf("[Proxy] RPC: %s %s", r.Method, reqPath))
	}
	if config.GetDisableTerminal() && isTerminalRPCPath(reqPath) {
		writeJSONError(w, "terminal access disabled by host policy", http.StatusForbidden)
		return
	}
	if config.GetDisableRemoteUpdate() && strings.HasSuffix(reqPath, "/ApplyUpdate") {
		writeJSONError(w, "remote update disabled by host policy", http.StatusForbidden)
		return
	}
	if strings.HasSuffix(reqPath, "/UpdatePermissionSettings") {
		if config.GetDisableTurbo() {
			if r.Method != http.MethodPost {
				writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
				return
			}
			rawBody, cleanup, err := readBodyToPool(r.Body, 64*1024)
			if err != nil {
				writeJSONError(w, "failed to read request body", http.StatusBadRequest)
				return
			}
			blocked := updatePermissionSettingsRequestsTurbo(rawBody)
			bodyCopy := append([]byte(nil), rawBody...)
			cleanup()
			if blocked {
				writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyCopy))
			r.ContentLength = int64(len(bodyCopy))
		}
		if r.Method == http.MethodPost {
			p.noteUserPermissionMutation()
		}
	}
	if strings.HasSuffix(reqPath, "/SearchConversations") && r.Method == http.MethodPost {
		p.handleSearchConversations(w, r, rp, reqPath)
		return
	}
	if strings.HasSuffix(reqPath, "/GetAllCascadeTrajectories") && r.Method == http.MethodPost {
		if port == 0 {
			p.triggerBackgroundRescan()
		}
		p.handleGetAllCascadeTrajectories(w, r, port, token)
		return
	}
	if rp == nil {
		port, token, rp = p.ensureActiveUpstream(r.Context())
	}
	if rp == nil {
		p.writeUpstreamUnavailable(w)
		return
	}
	if strings.HasSuffix(reqPath, "/SendUserCascadeMessage") && r.Method == http.MethodPost {
		p.handleSendUserCascadeMessage(w, r, rp, reqPath, port, token)
		return
	}
	if strings.HasSuffix(reqPath, "/JetboxWriteState") && r.Method == http.MethodPost {
		p.handleJetboxWriteState(w, r, rp, reqPath)
		return
	}
	if strings.HasSuffix(reqPath, "/StartCascade") && r.Method == http.MethodPost {
		p.handleStartCascadeProxy(w, r, rp, reqPath)
		return
	}
	if strings.HasSuffix(reqPath, "/GetCascadeNuxes") && r.Method == http.MethodPost {
		p.handleGetCascadeNuxes(w, r, rp, reqPath)
		return
	}
	if strings.HasSuffix(reqPath, "/GetAuthStatus") && r.Method == http.MethodPost {
		p.handleGetAuthStatus(w, r, rp, reqPath)
		return
	}
	if strings.HasSuffix(reqPath, "/GetCascadeTrajectory") && r.Method == http.MethodPost {
		p.handleGetCascadeTrajectoryRPC(w, r, port, token)
		return
	}
	if strings.HasSuffix(reqPath, "/UpdateConversationAnnotations") || strings.HasSuffix(reqPath, "/SetCascadeTrajectoryMetadata") {
		if r.Method == http.MethodPost {
			p.handleUpdateConversationAnnotations(w, r, rp, reqPath)
			return
		}
		if config.GetDisableTurbo() {
			writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
			return
		}
	}
	if strings.HasSuffix(reqPath, "/DeleteCascadeTrajectory") && r.Method == http.MethodPost {
		p.handleDeleteCascadeTrajectory(w, r, rp, reqPath)
		return
	}
	if strings.HasSuffix(reqPath, "/DeleteAgentMessage") && r.Method == http.MethodPost {
		p.handleDeleteAgentMessage(w, r, rp, reqPath, port, token)
		return
	}
	if strings.HasSuffix(reqPath, "/ReadProjects") && r.Method == http.MethodPost {
		p.handleReadProjects(w, r, rp, reqPath)
		return
	}
	if (strings.HasSuffix(reqPath, "/CancelCascadeInvocation") || strings.HasSuffix(reqPath, "/ForceStopCascadeTree")) && r.Method == http.MethodPost {
		p.handleCancelCascadeInvocation(w, r, rp, reqPath)
		return
	}

	// Clone the request to avoid mutating the original before forwarding
	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.URL.RawPath = ""
	rp.ServeHTTP(w, fwdReq)
}

// copyHeadersCloned copies header entries into dst with freshly allocated []string slices
// so downstream middleware (e.g. GzipHandler adding Vary) can never race on cached http.Header slices.
func copyHeadersCloned(dst, src http.Header) {
	for k, v := range src {
		dst[k] = append([]string(nil), v...)
	}
}

func cloneCachedRPCRequest(r *http.Request, reqPath string, reqBody []byte) (*http.Request, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Second)
	fwdReq := r.Clone(ctx)
	fwdReq.URL.Path = reqPath
	fwdReq.URL.RawPath = ""
	if len(reqBody) > 0 {
		fwdReq.Body = io.NopCloser(bytes.NewReader(reqBody))
		fwdReq.ContentLength = int64(len(reqBody))
	} else {
		fwdReq.Body = http.NoBody
		fwdReq.ContentLength = 0
	}
	return fwdReq, cancel
}

// handleGetCascadeNuxes proxies GetCascadeNuxes with a 60s gateway-level cache + singleflight.
// The upstream language_server takes 300-900ms to respond; NUX data is nearly static
// and caching + coalescing eliminates thundering herds on desktop workbench initialization.
func (p *Proxy) handleGetCascadeNuxes(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	// Fast path: return cached response if still fresh
	p.nuxCacheMu.RLock()
	body := p.nuxCacheBody
	headers := p.nuxCacheHeaders
	cachedAt := p.nuxCachedAt
	p.nuxCacheMu.RUnlock()

	if len(body) > 0 && time.Since(cachedAt) < nuxCacheTTL {
		copyHeadersCloned(w.Header(), headers)
		w.Header().Set("X-Gateway-Cache", "HIT")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
		return
	}

	var reqBody []byte
	if r.Body != nil {
		reqBody, _ = io.ReadAll(io.LimitReader(r.Body, 64*1024))
	}

	// Snapshot leader request metadata synchronously BEFORE entering doCtx so the detached
	// singleflight goroutine never reads/clones *http.Request concurrently with net/http finishing it.
	reqMethod := r.Method
	reqHost := r.Host
	reqHeaders := r.Header.Clone()
	var reqURLCopy url.URL
	if r.URL != nil {
		reqURLCopy = *r.URL
	}
	reqURLCopy.Path = reqPath
	reqURLCopy.RawPath = ""

	flightKey := reqPath
	res, err := p.nuxFlights.doCtx(r.Context(), flightKey, func() (cachedRPCResponse, error) {
		p.nuxCacheMu.RLock()
		curBody := p.nuxCacheBody
		curHeaders := p.nuxCacheHeaders
		curAt := p.nuxCachedAt
		genBefore := p.nuxCacheGen
		p.nuxCacheMu.RUnlock()
		if len(curBody) > 0 && time.Since(curAt) < nuxCacheTTL {
			return cachedRPCResponse{statusCode: http.StatusOK, body: curBody, headers: curHeaders}, nil
		}

		rec := newBufferedResponseWriter()
		defer rec.release()

		fwdCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		fwdURL := reqURLCopy
		fwdReq, reqErr := http.NewRequestWithContext(fwdCtx, reqMethod, fwdURL.String(), bytes.NewReader(reqBody))
		if reqErr != nil {
			return cachedRPCResponse{statusCode: http.StatusBadGateway}, nil
		}
		fwdReq.Host = reqHost
		fwdReq.Header = reqHeaders.Clone()
		fwdReq.ContentLength = int64(len(reqBody))
		rp.ServeHTTP(rec, fwdReq)

		if !rec.wroteHeader {
			return cachedRPCResponse{
				statusCode: http.StatusBadGateway,
			}, nil
		}

		respBytes := make([]byte, rec.body.Len())
		copy(respBytes, rec.body.Bytes())
		savedHeaders := rec.header.Clone()

		if rec.statusCode == http.StatusOK && len(respBytes) > 0 {
			p.nuxCacheMu.Lock()
			if p.nuxCacheGen == genBefore {
				p.nuxCacheBody = respBytes
				p.nuxCacheHeaders = savedHeaders
				p.nuxCachedAt = time.Now()
			}
			p.nuxCacheMu.Unlock()
		}
		return cachedRPCResponse{
			statusCode: rec.statusCode,
			body:       respBytes,
			headers:    savedHeaders,
		}, nil
	})
	if err != nil {
		if r.Context().Err() == nil {
			http.Error(w, "Upstream RPC error", http.StatusBadGateway)
		}
		return
	}

	if res.statusCode == http.StatusOK && len(res.body) > 0 {
		copyHeadersCloned(w.Header(), res.headers)
		w.WriteHeader(res.statusCode)
		_, _ = w.Write(res.body)
		return
	}

	// Upstream error: serve cached stale data if available, otherwise pass through
	p.nuxCacheMu.RLock()
	staleBody := p.nuxCacheBody
	staleHeaders := p.nuxCacheHeaders
	p.nuxCacheMu.RUnlock()

	if len(staleBody) > 0 {
		copyHeadersCloned(w.Header(), staleHeaders)
		w.Header().Set("X-Gateway-Cache", "STALE")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(staleBody)
		return
	}

	// No cache at all — pass through whatever upstream returned
	copyHeadersCloned(w.Header(), res.headers)
	if res.statusCode == 0 {
		res.statusCode = http.StatusBadGateway
	}
	w.WriteHeader(res.statusCode)
	_, _ = w.Write(res.body)
}

// handleGetAuthStatus proxies GetAuthStatus with a 60s gateway-level cache + singleflight.
// Upstream language_server makes a slow outbound call to Google Auth servers on every call,
// taking 3.5s - 6.5s. Caching + coalescing eliminates both the freeze and concurrent stampedes.
func (p *Proxy) handleGetAuthStatus(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	// Fast path: return cached response if still fresh
	p.authStatusCacheMu.RLock()
	body := p.authStatusCacheBody
	headers := p.authStatusCacheHeaders
	cachedAt := p.authStatusCachedAt
	p.authStatusCacheMu.RUnlock()

	if len(body) > 0 && time.Since(cachedAt) < authStatusCacheTTL {
		copyHeadersCloned(w.Header(), headers)
		w.Header().Set("X-Gateway-Cache", "HIT")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
		return
	}

	var reqBody []byte
	if r.Body != nil {
		reqBody, _ = io.ReadAll(io.LimitReader(r.Body, 64*1024))
	}

	// Snapshot leader request metadata synchronously BEFORE entering doCtx so the detached
	// singleflight goroutine never reads/clones *http.Request concurrently with net/http finishing it.
	reqMethod := r.Method
	reqHost := r.Host
	reqHeaders := r.Header.Clone()
	var reqURLCopy url.URL
	if r.URL != nil {
		reqURLCopy = *r.URL
	}
	reqURLCopy.Path = reqPath
	reqURLCopy.RawPath = ""

	flightKey := reqPath
	res, err := p.authStatusFlights.doCtx(r.Context(), flightKey, func() (cachedRPCResponse, error) {
		p.authStatusCacheMu.RLock()
		curBody := p.authStatusCacheBody
		curHeaders := p.authStatusCacheHeaders
		curAt := p.authStatusCachedAt
		genBefore := p.authStatusCacheGen
		p.authStatusCacheMu.RUnlock()
		if len(curBody) > 0 && time.Since(curAt) < authStatusCacheTTL {
			return cachedRPCResponse{statusCode: http.StatusOK, body: curBody, headers: curHeaders}, nil
		}

		rec := newBufferedResponseWriter()
		defer rec.release()

		fwdCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		fwdURL := reqURLCopy
		fwdReq, reqErr := http.NewRequestWithContext(fwdCtx, reqMethod, fwdURL.String(), bytes.NewReader(reqBody))
		if reqErr != nil {
			return cachedRPCResponse{statusCode: http.StatusBadGateway}, nil
		}
		fwdReq.Host = reqHost
		fwdReq.Header = reqHeaders.Clone()
		fwdReq.ContentLength = int64(len(reqBody))
		rp.ServeHTTP(rec, fwdReq)

		if !rec.wroteHeader {
			return cachedRPCResponse{
				statusCode: http.StatusBadGateway,
			}, nil
		}

		respBytes := make([]byte, rec.body.Len())
		copy(respBytes, rec.body.Bytes())
		savedHeaders := rec.header.Clone()

		if rec.statusCode == http.StatusOK && len(respBytes) > 0 {
			p.authStatusCacheMu.Lock()
			if p.authStatusCacheGen == genBefore {
				p.authStatusCacheBody = respBytes
				p.authStatusCacheHeaders = savedHeaders
				p.authStatusCachedAt = time.Now()
			}
			p.authStatusCacheMu.Unlock()
		}
		return cachedRPCResponse{
			statusCode: rec.statusCode,
			body:       respBytes,
			headers:    savedHeaders,
		}, nil
	})
	if err != nil {
		if r.Context().Err() == nil {
			http.Error(w, "Upstream RPC error", http.StatusBadGateway)
		}
		return
	}

	if res.statusCode == http.StatusOK && len(res.body) > 0 {
		copyHeadersCloned(w.Header(), res.headers)
		w.WriteHeader(res.statusCode)
		_, _ = w.Write(res.body)
		return
	}

	// Upstream error: serve cached stale data if available, otherwise pass through
	p.authStatusCacheMu.RLock()
	staleBody := p.authStatusCacheBody
	staleHeaders := p.authStatusCacheHeaders
	p.authStatusCacheMu.RUnlock()

	if len(staleBody) > 0 {
		copyHeadersCloned(w.Header(), staleHeaders)
		w.Header().Set("X-Gateway-Cache", "STALE")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(staleBody)
		return
	}

	copyHeadersCloned(w.Header(), res.headers)
	if res.statusCode == 0 {
		res.statusCode = http.StatusBadGateway
	}
	w.WriteHeader(res.statusCode)
	_, _ = w.Write(res.body)
}

// handleGetCascadeTrajectoryRPC intercepts the standard Connect-RPC GetCascadeTrajectory
// call from the desktop workbench and routes it through the gateway's TrajectoryCache,
// eliminating redundant upstream fetches when the same cascade is already cached.
func (p *Proxy) handleGetCascadeTrajectoryRPC(w http.ResponseWriter, r *http.Request, port int, token string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 64*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var rawFields map[string]json.RawMessage
	var req struct {
		CascadeID string `json:"cascadeId"`
	}
	if len(bodyBytes) > 0 {
		_ = json.Unmarshal(bodyBytes, &rawFields)
		_ = json.Unmarshal(bodyBytes, &req)
	}

	cascadeID := strings.TrimSpace(req.CascadeID)
	hasExtraFields := len(rawFields) > 1
	if cascadeID == "" || port == 0 || hasExtraFields {
		// Missing cascadeId, extra request options, or no upstream — fall through to raw proxy
		p.mu.RLock()
		rp := p.activeProxy
		p.mu.RUnlock()
		if rp == nil {
			p.writeUpstreamUnavailable(w)
			return
		}
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = "/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory"
		fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		fwdReq.ContentLength = int64(len(bodyBytes))
		rp.ServeHTTP(w, fwdReq)
		return
	}

	// Use the same cache as the stream / messages endpoints.
	// For running cascades use a short 300ms maxAge so the desktop stays responsive;
	// for idle cascades 15s is fine since the content is static.
	maxAge := 300 * time.Millisecond
	defaultTrajCache.trajCacheMu.RLock()
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok && cached != nil && cached.port == port && cached.data != nil {
		if cached.data.Status != "" && cached.data.Status != "CASCADE_RUN_STATUS_RUNNING" {
			maxAge = 15 * time.Second
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	rawResp, fetchErr := p.fetchUpstreamTrajectoryWithMaxAge(cascadeID, port, token, maxAge)
	if fetchErr != nil {
		// Forward raw to upstream on cache miss / error
		p.mu.RLock()
		rp := p.activeProxy
		p.mu.RUnlock()
		if rp == nil {
			p.writeUpstreamUnavailable(w)
			return
		}
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = "/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory"
		fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		fwdReq.ContentLength = int64(len(bodyBytes))
		rp.ServeHTTP(w, fwdReq)
		return
	}

	var respBytes []byte
	defaultTrajCache.trajCacheMu.RLock()
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok && cached != nil && cached.data == rawResp && len(cached.rawJSON) > 0 {
		cached.touch(time.Now())
		respBytes = cached.rawJSON
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	if len(respBytes) == 0 {
		// Cloud conversations do not implement upstream GetCascadeTrajectory (501), so encode
		// the synthesized response directly instead of forwarding raw to upstream.
		if p.IsCloudCascade(cascadeID) {
			var encErr error
			respBytes, encErr = json.Marshal(rawResp)
			if encErr != nil {
				writeJSONError(w, "Failed to encode trajectory response", http.StatusInternalServerError)
				return
			}
		} else {
			// Large trajectories (> maxRawTrajectoryCacheBytes) do not retain rawJSON in memory.
			// Forward directly to upstream when activeProxy is available so desktop clients preserve
			// 100% of unknown proto fields without re-marshaling tens of megabytes in Go.
			p.mu.RLock()
			rp := p.activeProxy
			p.mu.RUnlock()
			if rp != nil {
				fwdReq := r.Clone(r.Context())
				fwdReq.URL.Path = "/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory"
				fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
				fwdReq.ContentLength = int64(len(bodyBytes))
				rp.ServeHTTP(w, fwdReq)
				return
			}
			var encErr error
			respBytes, encErr = json.Marshal(rawResp)
			if encErr != nil {
				writeJSONError(w, "Failed to encode trajectory response", http.StatusInternalServerError)
				return
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.Header().Set("X-Gateway-Cache", "HIT")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	w.Write(respBytes)
}

func (p *Proxy) handleCancelCascadeInvocation(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 64*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var rawMap map[string]interface{}
	targetID := ""
	if err := json.Unmarshal(bodyBytes, &rawMap); err == nil && rawMap != nil {
		if cid, ok := rawMap["cascadeId"].(string); ok {
			targetID = strings.TrimSpace(cid)
		}
		if targetID == "" {
			if cid, ok := rawMap["conversationId"].(string); ok {
				targetID = strings.TrimSpace(cid)
			}
		}
		// Antigravity 2.30+ supports killBackgroundTasks on CancelCascadeInvocation.
		// Default to true when the caller did not specify it, unless the session has a standing daemon (IsDaemon=true).
		if strings.HasSuffix(reqPath, "/CancelCascadeInvocation") {
			if _, hasKill := rawMap["killBackgroundTasks"]; !hasKill {
				hasDaemon := false
				if targetID != "" {
					defaultTrajCache.trajCacheMu.RLock()
					entry := defaultTrajCache.trajCache[targetID]
					defaultTrajCache.trajCacheMu.RUnlock()
					if entry != nil && entry.data != nil {
						for _, t := range buildRunningTasks(entry.data.Trajectory.Steps) {
							if t.IsDaemon {
								hasDaemon = true
								break
							}
						}
					}
				}
				if !hasDaemon {
					rawMap["killBackgroundTasks"] = true
					if patched, err := json.Marshal(rawMap); err == nil {
						bodyBytes = patched
					}
				}
			}
		}
	}

	if targetID != "" {
		// Pause auto-dispatch briefly after manual Stop so users can review/edit queued prompts.
		p.PauseManagedQueueDispatch(targetID, 5*time.Second)
	}

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	fwdReq.ContentLength = int64(len(bodyBytes))
	fwdReq.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))

	rp.ServeHTTP(w, fwdReq)

	if targetID != "" {
		ClearTrajectoryCache(targetID)
		MarkCascadeMutated(targetID, 4*time.Second)
		ClearPendingMessagesCache(targetID)
		p.notifyStreamTouch(targetID)
		if verboseRPC {
			slog.Info(fmt.Sprintf("[Proxy] CancelCascadeInvocation forwarded and cache invalidated for: %s", shortCascadeID(targetID)))
		}
	}
}

type bufferedResponseWriter struct {
	header      http.Header
	body        *bytes.Buffer
	statusCode  int
	wroteHeader bool
}

func newBufferedResponseWriter() *bufferedResponseWriter {
	return &bufferedResponseWriter{
		header:     make(http.Header),
		body:       GetLargeBuffer(), // P3: reuse pooled buffer instead of heap-allocating
		statusCode: http.StatusOK,
	}
}

// release returns the body buffer to the pool. Must be called after the response body
// has been fully consumed (i.e. after w.Write(rec.body.Bytes())).
func (b *bufferedResponseWriter) release() {
	PutLargeBuffer(b.body)
	b.body = nil
}

func (b *bufferedResponseWriter) Header() http.Header {
	return b.header
}

func (b *bufferedResponseWriter) WriteHeader(code int) {
	if !b.wroteHeader {
		b.statusCode = code
		b.wroteHeader = true
	}
}

func (b *bufferedResponseWriter) Write(p []byte) (int, error) {
	if !b.wroteHeader {
		b.wroteHeader = true
	}
	return b.body.Write(p)
}

func (p *Proxy) handleReadProjects(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 64*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	rec := newBufferedResponseWriter()
	defer rec.release()

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	fwdReq.ContentLength = int64(len(bodyBytes))
	fwdReq.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))

	rp.ServeHTTP(rec, fwdReq)

	if rec.wroteHeader && rec.statusCode == http.StatusOK && rec.body.Len() > 0 {
		respBytes := rec.body.Bytes()
		p.projectsCacheMu.Lock()
		p.lastReadProjectsResp = make([]byte, len(respBytes))
		copy(p.lastReadProjectsResp, respBytes)
		p.projectsCacheMu.Unlock()
		syncDiscoveredWorkspaceRootsFromReadProjectsJSON(respBytes)

		copyHeadersCloned(w.Header(), rec.header)
		w.WriteHeader(rec.statusCode)
		w.Write(respBytes)
		return
	}

	p.projectsCacheMu.RLock()
	cached := p.lastReadProjectsResp
	p.projectsCacheMu.RUnlock()

	if len(cached) > 0 {
		slog.Info(fmt.Sprintf("[Proxy] Upstream ReadProjects returned status %d; serving cached projects list (%d bytes)", rec.statusCode, len(cached)))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Connect-Protocol-Version", "1")
		w.Header().Set("Content-Length", strconv.Itoa(len(cached)))
		w.WriteHeader(http.StatusOK)
		w.Write(cached)
		return
	}

	if !rec.wroteHeader {
		writeJSONError(w, "Upstream ReadProjects failed", http.StatusBadGateway)
		return
	}

	copyHeadersCloned(w.Header(), rec.header)
	w.WriteHeader(rec.statusCode)
	w.Write(rec.body.Bytes())
}

func isSpaceOnly(b []byte) bool {
	return len(bytes.TrimSpace(b)) == 0
}

// writeJSONError writes a properly JSON-encoded error response.
// S6: using json.Marshal prevents injection when err.Error() contains quotes or backslashes.
func writeJSONError(w http.ResponseWriter, msg string, status int) {
	if lang := responseWriterUILang(w); lang != "" {
		msg = LocalizeAPITextForLang(lang, msg)
	}
	body, _ := json.Marshal(map[string]string{"error": msg})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
}

func (p *Proxy) handleGetAllCascadeTrajectories(w http.ResponseWriter, r *http.Request, port int, token string) {
	if p.CloudBackend() == "" {
		p.NudgeRemoteProbe()
	}
	// 1. Ensure historical trajectories on disk are loaded into upstream memory asynchronously
	if port > 0 && !HasSyncedHistoricalTrajectories(port) {
		prt, tok := port, token
		safeGo("rpc.syncHistoricalTrajectories", func() {
			_ = p.SyncHistoricalTrajectories(prt, tok)
		})
	}

	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	// P4: enforce the 6s budget (raised from 4s for Antigravity 2.35+ unlimited local history)
	// via a context deadline instead of allocating a new http.Client per request.
	listCtx, listCancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer listCancel()

	isApiClient := strings.HasPrefix(r.URL.Path, "/api/")
	isWidgetLite := r.Header.Get("X-Widget-Lite") == "1"
	excludeArchived := isApiClient && !isWidgetLite && (r.Header.Get("X-Exclude-Archived") == "1" || r.URL.Query().Get("excludeArchived") == "1" || r.URL.Query().Get("includeArchived") == "0")
	stripIsUnread := isApiClient && !isWidgetLite && ShouldStripSummaryIsUnreadForClient(r)
	reqLangHint := extractRequestLangHint(r)
	reqTitleLang, _, _ := p.resolveLiveSummaryTitleTargetLang(reqLangHint)
	defaultDeltaTitleLang, _, _ := p.resolveLiveSummaryTitleTargetLang("")
	variant := "desktop"
	if isWidgetLite {
		variant = "widget"
	} else if excludeArchived {
		variant = "api-active"
	} else if isApiClient {
		variant = "api"
	}
	cacheVariant := variant
	if reqTitleLang != "" {
		cacheVariant = variant + "|tl:" + reqTitleLang
	}
	if stripIsUnread {
		cacheVariant += "|ios-ucompat"
	}
	ifNoneMatch := r.Header.Get("If-None-Match")

	var (
		rawEntries   map[string]json.RawMessage
		extraRawMap  map[string]json.RawMessage
		parsedIdx    *allTrajectoriesParsed
		cacheKey     enrichedListCacheKey
		canUseCache  bool
		usedFallback bool
	)
	if trimmed := bytes.TrimSpace(bodyBytes); len(trimmed) == 0 || string(trimmed) == "{}" {
		// Unfiltered list: share one upstream call with the Watcher and other clients
		// and read per-ID raw entries directly without marshaling/unmarshaling a combined envelope.
		entries, idx, err := p.fetchAllTrajectoriesEntriesMaxAge(listCtx, port, token, allTrajectoriesTTL)
		if err != nil {
			// Zero-RPC Fallback to Antigravity 2.26 local SQLite store
			if localSummaries, lerr := FetchLocalConversationSummariesForDB(listCtx, p.getAntigravityDBPath()); lerr == nil && len(localSummaries) > 0 {
				rawEntries = make(map[string]json.RawMessage, len(localSummaries))
				for id, item := range localSummaries {
					if b, merr := json.Marshal(item); merr == nil {
						rawEntries[id] = b
					}
				}
				w.Header().Set("X-Gateway-Fallback", "sqlite")
				usedFallback = true
			} else {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		} else {
			if rawSig, okSig := idx.computeListSignature(); okSig {
				cacheKey = enrichedListCacheKey{
					variant:         cacheVariant,
					port:            port,
					token:           token,
					rawListSig:      rawSig,
					enrichmentVer:   defaultSummaryEnrichment.Version(),
					invalidationGen: p.enrichedList.currentGen(),
				}
				canUseCache = true
				if cachedResp, cachedETag, cachedArchivedCount, hit := p.enrichedList.get(cacheKey); hit {
					w.Header().Set("ETag", cachedETag)
					w.Header().Set("Cache-Control", "no-cache")
					if isApiClient && !isWidgetLite {
						w.Header().Set("X-Archived-Count", strconv.Itoa(cachedArchivedCount))
					}
					if etagMatches(ifNoneMatch, cachedETag) {
						w.WriteHeader(http.StatusNotModified)
						return
					}
					w.Header().Set("X-Gateway-Cache", "HIT")
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("Content-Length", strconv.Itoa(len(cachedResp)))
					w.WriteHeader(http.StatusOK)
					w.Write(cachedResp)
					return
				}
			}
			rawEntries = entries
			parsedIdx = idx
		}
	} else {
		var rawMap map[string]json.RawMessage
		url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories")
		req, err := http.NewRequestWithContext(listCtx, http.MethodPost, url, bytes.NewReader(bodyBytes))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}

		resp, err := p.mediumClient.Do(req)
		if err != nil {
			if localSummaries, lerr := FetchLocalConversationSummariesForDB(listCtx, p.getAntigravityDBPath()); lerr == nil && len(localSummaries) > 0 {
				rawEntries = make(map[string]json.RawMessage, len(localSummaries))
				for id, item := range localSummaries {
					if b, merr := json.Marshal(item); merr == nil {
						rawEntries[id] = b
					}
				}
				w.Header().Set("X-Gateway-Fallback", "sqlite")
				usedFallback = true
			} else {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		} else {
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				copyHeadersCloned(w.Header(), resp.Header)
				w.WriteHeader(resp.StatusCode)
				io.Copy(w, resp.Body)
				return
			}
			if err := json.NewDecoder(io.LimitReader(resp.Body, maxAllTrajectoriesBody)).Decode(&rawMap); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if summariesRaw, ok := rawMap["trajectorySummaries"]; ok {
				if err := json.Unmarshal(summariesRaw, &rawEntries); err != nil {
					respBytes, merr := json.Marshal(rawMap)
					if merr != nil {
						http.Error(w, merr.Error(), http.StatusInternalServerError)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
					w.WriteHeader(http.StatusOK)
					w.Write(respBytes)
					return
				}
				delete(rawMap, "trajectorySummaries")
				extraRawMap = rawMap
			} else {
				respBytes, merr := json.Marshal(rawMap)
				if merr != nil {
					http.Error(w, merr.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
				w.WriteHeader(http.StatusOK)
				w.Write(respBytes)
				return
			}
		}
	}

	respBytes, perID, _, archivedCount, err := p.enrichRawTrajectoriesEntries(listCtx, rawEntries, extraRawMap, parsedIdx, port, token, isApiClient, isWidgetLite, excludeArchived, true, reqLangHint, false)
	if err != nil {
		slog.Warn("[Proxy] GetAllCascadeTrajectories: failed to encode response", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if stripIsUnread {
		respBytes = StripIsUnreadFromTrajectorySummariesJSON(respBytes)
	}

	etag := computeWeakETag(respBytes)
	if canUseCache && !usedFallback {
		// Refresh enrichmentVer in case fast-path inline probe updated SummaryEnrichmentStore.
		cacheKey.enrichmentVer = defaultSummaryEnrichment.Version()
		p.enrichedList.put(cacheKey, respBytes, etag, archivedCount)
		if isApiClient && !isWidgetLite && perID != nil && reqTitleLang == defaultDeltaTitleLang {
			if excludeArchived {
				p.enrichedList.seedActiveDeltaBaseline(p.events.currentRev(), perID, archivedCount)
			} else {
				p.enrichedList.seedDeltaBaseline(p.events.currentRev(), perID)
			}
		}
	}
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if isApiClient && !isWidgetLite {
		w.Header().Set("X-Archived-Count", strconv.Itoa(archivedCount))
	}
	if etagMatches(ifNoneMatch, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	w.Write(respBytes)
}

func hashSummaryEnrichmentEntry(h *fnv64, e SummaryEnrichment, ok bool) {
	if !ok {
		h.u8(0)
		return
	}
	h.u8(1)
	h.i64(e.UpdatedAtUnix)
	h.num(e.StepCount)
	h.str(e.RawStatus)
	h.str(e.DerivedStatus)
	h.flag(e.HasError)
	h.str(e.ErrorMessage)
	h.flag(e.NeedsInput)
	h.str(e.ActionKind)
	h.flag(e.CanProceed)
	h.flag(e.HasPendingInteract)
	h.num(e.RunningTaskCount)
	h.flag(e.HasRunningTasks)
	h.flag(e.HasRunningSubagents)
	h.str(e.FallbackTitle)
	if e.BranchOrigin != nil {
		h.u8(1)
		h.str(e.BranchOrigin.ParentCascadeID)
		h.str(e.BranchOrigin.ParentTitle)
		h.num(e.BranchOrigin.ForkStepIndex)
		h.flag(e.BranchOrigin.IsSideQuestion)
	} else {
		h.u8(0)
	}
}

func extractSummaryWorkspaceURIsFast(s map[string]interface{}) []string {
	var wsURIs []string
	if meta, _ := s["trajectoryMetadata"].(map[string]interface{}); meta != nil {
		if uris, ok := meta["workspaceUris"].([]interface{}); ok {
			for _, u := range uris {
				if us, ok := u.(string); ok && us != "" {
					wsURIs = append(wsURIs, us)
				}
			}
		}
	}
	if len(wsURIs) == 0 {
		if wss, ok := s["workspaces"].([]interface{}); ok {
			for _, w := range wss {
				if wm, ok := w.(map[string]interface{}); ok {
					if uri, ok := wm["workspaceFolderAbsoluteUri"].(string); ok && uri != "" {
						wsURIs = append(wsURIs, uri)
					}
				}
			}
		}
	}
	return wsURIs
}

func (p *Proxy) enrichRawTrajectoriesMap(
	listCtx context.Context,
	rawMap map[string]json.RawMessage,
	port int,
	token string,
	isApiClient bool,
	isWidgetLite bool,
	excludeArchived bool,
	allowFastPathWait bool,
	langHint string,
) ([]byte, map[string]json.RawMessage, int, error) {
	summariesRaw, ok := rawMap["trajectorySummaries"]
	if !ok {
		respBytes, err := json.Marshal(rawMap)
		return respBytes, nil, 0, err
	}
	var rawEntries map[string]json.RawMessage
	if err := json.Unmarshal(summariesRaw, &rawEntries); err != nil {
		respBytes, merr := json.Marshal(rawMap)
		return respBytes, nil, 0, merr
	}
	var extra map[string]json.RawMessage
	if len(rawMap) > 1 {
		extra = make(map[string]json.RawMessage, len(rawMap)-1)
		for k, v := range rawMap {
			if k != "trajectorySummaries" {
				extra[k] = v
			}
		}
	}
	respBytes, perID, _, archivedCount, err := p.enrichRawTrajectoriesEntries(
		listCtx, rawEntries, extra, nil, port, token, isApiClient, isWidgetLite, excludeArchived, allowFastPathWait, langHint, false,
	)
	return respBytes, perID, archivedCount, err
}

func (p *Proxy) enrichRawTrajectoriesEntries(
	listCtx context.Context,
	rawEntries map[string]json.RawMessage,
	extraRawMap map[string]json.RawMessage,
	idx *allTrajectoriesParsed,
	port int,
	token string,
	isApiClient bool,
	isWidgetLite bool,
	excludeArchived bool,
	allowFastPathWait bool,
	langHint string,
	wantActiveSplit bool,
) ([]byte, map[string]json.RawMessage, map[string]json.RawMessage, int, error) {
	var sigByID map[string]uint64
	if idx != nil {
		sigByID = idx.sigByID
	}
	parsedEntries := decodeRawSummariesCached(rawEntries, sigByID)

	// Resolve hierarchy metadata from SQLite/cache without cloning all 500+ raw maps unnecessarily:
	// first build a lightweight map only for IDs lacking parentConversationId so EnrichSummariesHierarchy
	// can populate hierarchyCache (gated by Phase 1 sqliteDBStamp + singleflight).
	hierarchyByID := make(map[string]hierarchyMeta)
	needHierarchy := make(map[string]map[string]interface{})
	hierarchyMu.RLock()
	for id, cs := range parsedEntries {
		if cs.parentID != "" {
			continue
		}
		if h, ok := hierarchyCache[id]; ok {
			if h.parentID != "" || h.depth > 0 {
				hierarchyByID[id] = h
			}
			if cs.status == "CASCADE_RUN_STATUS_RUNNING" {
				needHierarchy[id] = shallowCopySummaryMap(cs.data)
			}
		} else {
			needHierarchy[id] = shallowCopySummaryMap(cs.data)
		}
	}
	hierarchyMu.RUnlock()
	if len(needHierarchy) > 0 {
		EnrichSummariesHierarchyForDB(listCtx, p.getAntigravityDBPath(), needHierarchy)
		for id, m := range needHierarchy {
			pid := extractSummaryParentID(m)
			depth := summaryStepCount(m["nestingDepth"])
			if pid != "" || depth > 0 {
				hierarchyByID[id] = hierarchyMeta{parentID: pid, depth: depth}
			}
		}
	}

	// Build zombie-filtered ID set without mutating shared cached raw maps.
	zombieCheck := make(map[string]map[string]interface{}, len(parsedEntries))
	for id, cs := range parsedEntries {
		zombieCheck[id] = cs.data
	}
	if zombies := p.filterDeletedZombieSummaries(zombieCheck); len(zombies) > 0 {
		p.evictExternallyDeletedCascades(zombies, false)
	}

	rawStatuses := make(map[string]string, len(zombieCheck))
	rawModTimes := make(map[string]time.Time, len(zombieCheck))
	subagentIDs := make(map[string]bool)
	subagentParents := make(map[string]string)
	subagentRoots := make(map[string]string)
	sideParentByID := make(map[string]string)
	sideTitleByID := make(map[string]string)
	sideForkStepByID := make(map[string]int)

	for id := range zombieCheck {
		cs := parsedEntries[id]
		if cs == nil {
			continue
		}
		if cs.status != "" {
			rawStatuses[id] = cs.status
		}
		if !cs.modTime.IsZero() {
			rawModTimes[id] = cs.modTime
		}
		hMeta := hierarchyByID[id]
		isSub := cs.isSubagent || hMeta.parentID != "" || hMeta.depth > 0
		if isSub {
			subagentIDs[id] = true
			pid := cs.parentID
			if pid == "" {
				pid = hMeta.parentID
			}
			if pid != "" {
				subagentParents[id] = pid
				registerSubagentLink(pid, id)
			}
			if cs.status != "" {
				noteSubagentRunStatus(id, cs.status)
			}
			if cs.rootID != "" {
				subagentRoots[id] = cs.rootID
			}
		}
		if !IsCascadeDeletedOrEvicted(id) {
			if !cs.archived {
				rawPreset := cs.permissionPreset
				if rawPreset == "" {
					rawPreset = readAnnotationPermissionPreset(id)
				}
				ObserveUpstreamCascadePermissionPreset(id, rawPreset)
			}
			for _, sid := range cs.sideChildIDs {
				sideParentByID[sid] = id
			}
			for sid, title := range cs.sideTitles {
				sideTitleByID[sid] = title
			}
		}
	}
	for pid, children := range snapshotSubagentLinks() {
		for _, cid := range children {
			if subagentParents[cid] == "" {
				subagentParents[cid] = pid
			}
			if _, exists := zombieCheck[cid]; exists {
				subagentIDs[cid] = true
			}
		}
	}
	for sid, entry := range defaultBtwTracker.snapshotAll() {
		if entry.ParentCascadeID != "" && sideParentByID[sid] == "" {
			sideParentByID[sid] = entry.ParentCascadeID
		}
		if sideTitleByID[sid] == "" {
			if t := strings.TrimSpace(firstNonEmpty(entry.Title, entry.Question)); t != "" {
				sideTitleByID[sid] = t
			}
		}
		if entry.ForkStepIndex != nil && *entry.ForkStepIndex >= 0 {
			sideForkStepByID[sid] = *entry.ForkStepIndex
		}
	}

	resolveVisibleAncestor := func(id string) string {
		cur := id
		visited := map[string]bool{id: true}
		for depth := 0; depth < 16; depth++ {
			next := subagentParents[cur]
			if next == "" || visited[next] {
				break
			}
			visited[next] = true
			if !subagentIDs[next] {
				if _, exists := zombieCheck[next]; exists && !IsCascadeDeletedOrEvicted(next) {
					return next
				}
				break
			}
			cur = next
		}
		if root := subagentRoots[id]; root != "" && !subagentIDs[root] {
			if _, exists := zombieCheck[root]; exists && !IsCascadeDeletedOrEvicted(root) {
				return root
			}
		}
		return ""
	}

	runningSubagentParents := make(map[string]bool)
	waitingSubagentParents := make(map[string]bool)
	subagentLatestModTime := make(map[string]time.Time)
	for id := range subagentIDs {
		if IsCascadeDeletedOrEvicted(id) {
			continue
		}
		cs := parsedEntries[id]
		if cs == nil {
			continue
		}
		ancestor := resolveVisibleAncestor(id)
		if ancestor == "" {
			continue
		}
		if waitingSteps, _ := cs.data["waitingSteps"].([]interface{}); len(waitingSteps) > 0 {
			waitingSubagentParents[ancestor] = true
		}
		if cs.status == "CASCADE_RUN_STATUS_RUNNING" {
			runningSubagentParents[ancestor] = true
		}
		if !cs.modTime.IsZero() {
			if prev, exists := subagentLatestModTime[ancestor]; !exists || cs.modTime.After(prev) {
				subagentLatestModTime[ancestor] = cs.modTime
			}
		}
	}

	// Snapshot trajCache entries once; entries in hot RAM trajCache (<=50) bypass per-ID cache so
	// fresh in-memory TrajectoryDetails always take precedence.
	defaultTrajCache.trajCacheMu.RLock()
	type snapEntry struct {
		cid       string
		fetchedAt time.Time
		data      *upstreamTrajectoryResp
	}
	inTrajCache := make(map[string]snapEntry, len(defaultTrajCache.trajCache))
	for cid, entry := range defaultTrajCache.trajCache {
		if entry != nil && entry.data != nil {
			inTrajCache[cid] = snapEntry{
				cid:       cid,
				fetchedAt: entry.fetchedAt,
				data:      entry.data,
			}
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	reqTitleLang, _, titleTransActive := p.resolveLiveSummaryTitleTargetLang(langHint)
	perIDVariant := "desktop"
	if isWidgetLite {
		perIDVariant = "widget"
	} else if isApiClient {
		perIDVariant = "api"
	}
	if reqTitleLang != "" {
		perIDVariant += "|tl:" + reqTitleLang
	}
	perIDGlobalGen := p.enrichedList.currentPerIDGen()
	annHomeCandidates := p.antigravityHomeCandidates()
	autoTitleEnabled := !isEnglishLangTag(langHint) && p.AIAssistPrefs().TitleTranslateEnabled && p.IsTranslationAvailable()
	now := time.Now()

	reusedPerID := make(map[string]*perIDEnrichedSummaryEntry, len(zombieCheck))
	dirtySummaries := make(map[string]map[string]interface{})
	dirtyEnrichSigs := make(map[string]uint64)
	dirtyRawHashes := make(map[string]uint64)
	archivedCount := 0
	inspectedFresh := make(map[string]bool, len(zombieCheck))
	reusedMetaByID := make(map[string]*perIDEnrichedSummaryEntry)

	computeEnrichSig := func(id string, cs *cachedRawSummary) (uint64, bool) {
		h := newFNV64()
		h.i64(int64(perIDGlobalGen))
		h.flag(IsCascadeMuted(id))
		h.num(p.GetSummaryQueuedCount(id))
		h.flag(IsProceedDismissed(id, cs.stepCount))
		h.flag(IsErrorDismissed(id, cs.stepCount))
		h.flag(IsInteractionDismissed(id, cs.stepCount))
		isCloud := isCloudSummaryMap(cs.data) || p.IsCloudCascade(id)
		h.flag(isCloud)

		annFields := readAnnotationFieldsInDirs(annHomeCandidates, id)
		isArch := cs.archived
		if !isArch && annFields.hasArchived && annFields.archived {
			isArch = true
		}
		h.flag(isArch)

		if !isArch {
			if annFields.hasStarred && annFields.starred {
				h.u8(1)
			} else {
				h.u8(0)
			}
			if !isCloud {
				if annFields.hasLastUserViewTime || annFields.hasMarkedAsUnread {
					if annFields.hasLastUserViewTime {
						h.i64(annFields.lastUserViewTime.UnixNano())
					} else {
						h.i64(0)
					}
					if annFields.hasMarkedAsUnread {
						h.u8(1)
						h.flag(annFields.markedAsUnread)
					} else {
						h.u8(0)
					}
				} else {
					h.i64(0)
					h.u8(0)
				}
				// Always fold disk .pbtxt title into the per-ID signature (not only when !cs.hasTitle)
				// so a Desktop rename written to annotations/<id>.pbtxt always invalidates perIDCache
				// even when the upstream summary already had an auto-generated summary string.
				h.str(annFields.title)
			}
			if cs.permissionPreset == "" {
				h.str(annFields.permissionPreset)
			}
			modStr, _ := cs.data["lastModifiedTime"].(string)
			se, seOK := defaultSummaryEnrichment.GetFresh(id, cs.stepCount, modStr, cs.status)
			hashSummaryEnrichmentEntry(&h, se, seOK)
			if forkRec, hasFork := lookupForkLineage(id); hasFork {
				h.u8(1)
				h.str(forkRec.ParentCascadeID)
				h.str(forkRec.ParentTitle)
				h.str(forkRec.PromotedFromCascadeID)
			} else if standaloneOrigin, hasStandalone := defaultSummaryEnrichment.GetKnownStandaloneOrigin(id); hasStandalone {
				h.u8(2)
				h.str(standaloneOrigin.ParentCascadeID)
				h.str(standaloneOrigin.ParentTitle)
			} else {
				h.u8(0)
			}

			if sw := InspectSwarmCoordinatorForList(id, rawStatuses, rawModTimes); sw != nil && sw.HasSwarm {
				h.u8(1)
				h.num(sw.TotalMembers)
				h.num(sw.WorkingCount)
				h.i64(sw.LatestActivityTime.UnixNano())
			} else {
				h.u8(0)
			}

			if !isCloudSummaryMap(cs.data) && !p.IsCloudCascade(id) {
				if wsURIs := extractSummaryWorkspaceURIsFast(cs.data); len(wsURIs) > 0 {
					br, pr, repoRoot, needsWarmup := cachedWorkspacePullRequest(wsURIs, port)
					h.str(br)
					if pr != nil {
						h.u8(1)
						h.num(pr.Number)
						h.str(pr.State)
						h.str(pr.Title)
					} else {
						h.u8(0)
					}
					if needsWarmup && p.insp != nil {
						p.scheduleWorkspacePRWarmup(repoRoot, br, port, token)
					}
				}
			}

			if titleTransActive && reqTitleLang != "" {
				// Fold cached live translation for this summary's effective title into signature.
				var effTitle string
				if ann, ok := cs.data["annotations"].(map[string]interface{}); ok && ann != nil {
					if t, ok := ann["title"].(string); ok {
						effTitle = strings.TrimSpace(t)
					}
				}
				if effTitle == "" && !isCloud {
					effTitle = strings.TrimSpace(annFields.title)
				}
				if sm, ok := cs.data["summary"].(string); ok {
					sm = strings.TrimSpace(sm)
					if effTitle == "" || isAutoTruncatedSummaryTitle(effTitle, sm) {
						effTitle = sm
					}
				}
				if effTitle != "" {
					if tr, hit := p.lookupLiveTextTranslation(liveTextKindStep, reqTitleLang, effTitle); hit {
						h.str(tr)
					} else if titleNeedsTranslation(effTitle, reqTitleLang) {
						// Translation missing: fall through to dirty path so translation gets scheduled.
						return 0, false
					}
				}
			}
		}

		if !cs.hasTitle {
			if isCloud {
				h.str(annFields.title)
			}
			defaultTrajCache.cascadeTitlesMu.RLock()
			h.str(defaultTrajCache.cascadeTitles[id])
			defaultTrajCache.cascadeTitlesMu.RUnlock()
		}
		return uint64(h), true
	}

	// Partition entries into O(1) per-ID cache hits vs O(|delta|) dirty entries to enrich.
	for id := range zombieCheck {
		if IsCascadeDeletedOrEvicted(id) || subagentIDs[id] {
			continue
		}
		cs := parsedEntries[id]
		if cs == nil {
			continue
		}
		_, hotInTraj := inTrajCache[id]
		canTryPerID := !cs.isSideQuestion &&
			!hotInTraj &&
			!runningSubagentParents[id] &&
			!waitingSubagentParents[id] &&
			subagentLatestModTime[id].IsZero() &&
			!autoTitleEnabled

		if canTryPerID {
			if enrichSig, okSig := computeEnrichSig(id, cs); okSig {
				if hit, okHit := p.enrichedList.getPerID(id, perIDVariant, port, cs.rawHash, enrichSig, now); okHit {
					if hit.filteredOut {
						continue
					}
					if hit.isArchived {
						if excludeArchived {
							archivedCount++
							continue
						}
						if len(hit.marshaled) > 0 {
							archivedCount++
							reusedPerID[id] = hit
							reusedMetaByID[id] = hit
							if hit.inspectedFresh {
								inspectedFresh[id] = true
							}
							continue
						}
					} else if len(hit.marshaled) > 0 {
						reusedPerID[id] = hit
						reusedMetaByID[id] = hit
						if hit.inspectedFresh {
							inspectedFresh[id] = true
						}
						continue
					}
				}
				dirtyEnrichSigs[id] = enrichSig
				dirtyRawHashes[id] = cs.rawHash
			}
		}

		p.enrichedList.perIDMisses.Add(1)
		var decoded map[string]interface{}
		if raw := rawEntries[id]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &decoded); err != nil || decoded == nil {
				continue
			}
		} else {
			continue
		}
		if hMeta, hasH := hierarchyByID[id]; hasH {
			if hMeta.parentID != "" {
				decoded["parentConversationId"] = hMeta.parentID
			}
			if hMeta.depth > 0 {
				decoded["nestingDepth"] = hMeta.depth
			}
		}
		dirtySummaries[id] = decoded
	}

	// For side-question branches whose parent hit perIDCache, pull parent's summary map from
	// parsedEntries/dirtySummaries cleanly when inheriting parent title/workspace/projectId.
	var summaries = dirtySummaries
	sidecarProjectIDs := fetchSidecarProjectIDs()
	resolveWorkspace := p.BuildWorkspaceResolver()
	var (
		fallbackProjectsLoaded bool
		fallbackProjects       []ProjectItem
		fallbackCfgProjects    []ProjectItem
	)
	lazyMatchProjectID := func(wsURIs []string) string {
		if !fallbackProjectsLoaded {
			fallbackProjectsLoaded = true
			fallbackCfgProjects = fetchProjectsFromGeminiConfig()
			if prjs, err := p.GetProjects(); err == nil && len(prjs) > 0 {
				fallbackProjects = prjs
			} else {
				fallbackProjects = fallbackCfgProjects
			}
		}
		return matchProjectIDFromProjects(wsURIs, fallbackProjects, fallbackCfgProjects)
	}

	for id, s := range summaries {
		if s == nil {
			continue
		}
		if !isSummaryArchived(s) {
			ann, ok := s["annotations"].(map[string]interface{})
			if ok && ann != nil {
				rawPreset, _ := ann["permissionPreset"].(string)
				if strings.TrimSpace(rawPreset) == "" {
					if diskPreset := readAnnotationFieldsInDirs(annHomeCandidates, id).permissionPreset; diskPreset != "" {
						ann["permissionPreset"] = diskPreset
					}
				}
			}
		}
	}

	type savedSideOrigTitle struct {
		annTitle string
		summary  string
	}
	origSideTitles := make(map[string]savedSideOrigTitle)
	restoreDemotedSideTitle := func(cid string, s map[string]interface{}) {
		orig, ok := origSideTitles[cid]
		if !ok || s == nil || s["isSideQuestion"] == true {
			return
		}
		delete(origSideTitles, cid)
		restoredAnn := SanitizeTitle(orig.annTitle)
		if restoredAnn == "" {
			if diskTitle := strings.TrimSpace(readAnnotationFieldsInDirs(annHomeCandidates, cid).title); diskTitle != "" && diskTitle != "未命名会话" {
				restoredAnn = SanitizeTitle(diskTitle)
			}
		}
		restoredSum := SanitizeTitle(orig.summary)
		ann, _ := s["annotations"].(map[string]interface{})
		if ann == nil {
			ann = make(map[string]interface{})
		}
		if restoredAnn != "" {
			ann["title"] = restoredAnn
			s["annotations"] = ann
			if restoredSum != "" {
				s["summary"] = restoredSum
			} else {
				s["summary"] = restoredAnn
			}
			setCachedCascadeTitle(cid, restoredAnn)
		} else if restoredSum != "" {
			ann["title"] = restoredSum
			s["annotations"] = ann
			s["summary"] = restoredSum
			setCachedCascadeTitle(cid, restoredSum)
		} else {
			delete(ann, "title")
			s["annotations"] = ann
			delete(s, "summary")
		}
	}

	var keptSideQuestionIDs []string
	var forkedStandaloneIDs []string
	untitledIDs := make(map[string]bool)
	rawTitlesForTranslate := make(map[string]rawSummaryTitles, len(summaries))
	dirtyFilteredOut := make(map[string]bool)
	dirtyArchived := make(map[string]bool)

	// Enrich ONLY the dirty/missed entries (O(|delta|) instead of O(N))!
	for id, s := range summaries {
		if IsCascadeDeletedOrEvicted(id) {
			delete(summaries, id)
			continue
		}
		if isSubagentTrajectoryMap(s, id) || subagentIDs[id] {
			delete(summaries, id)
			continue
		}

		isSideQ := isSideQuestionTrajectoryMap(s, id)
		if isSideQ {
			if !isApiClient || isWidgetLite {
				delete(summaries, id)
				continue
			}
			s["isSideQuestion"] = true
			if pid := sideParentByID[id]; pid != "" {
				s["branchParentId"] = pid
			}
			if fi, ok := sideForkStepByID[id]; ok {
				s["forkStepIndex"] = fi
			}
			if sqTitle := sideTitleByID[id]; sqTitle != "" {
				cleanSQ := SanitizeTitle(sqTitle)
				if cleanSQ != "" {
					var prevAnnTitle, prevSummary string
					if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
						if t, ok := ann["title"].(string); ok {
							prevAnnTitle = strings.TrimSpace(t)
						}
					}
					if sm, ok := s["summary"].(string); ok {
						prevSummary = strings.TrimSpace(sm)
					}
					origSideTitles[id] = savedSideOrigTitle{
						annTitle: prevAnnTitle,
						summary:  prevSummary,
					}
					ann, _ := s["annotations"].(map[string]interface{})
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["title"] = cleanSQ
					s["annotations"] = ann
					s["summary"] = cleanSQ
					setCachedCascadeTitle(id, cleanSQ)
				}
			}
			keptSideQuestionIDs = append(keptSideQuestionIDs, id)
		} else if forkParentID, _ := s["forkParentConversationId"].(string); strings.TrimSpace(forkParentID) != "" && strings.TrimSpace(forkParentID) != id {
			delete(s, "isSideQuestion")
			fp := strings.TrimSpace(forkParentID)
			if cur, _ := s["branchParentId"].(string); cur == "" {
				s["branchParentId"] = fp
			}
			s["forkStepIndex"] = -1
			forkedStandaloneIDs = append(forkedStandaloneIDs, id)
		} else if forkRec, hasFork := lookupForkLineage(id); hasFork {
			delete(s, "isSideQuestion")
			if forkRec.ParentCascadeID != "" && forkRec.ParentCascadeID != id {
				if cur, _ := s["branchParentId"].(string); cur == "" {
					s["branchParentId"] = forkRec.ParentCascadeID
				}
				if cur, _ := s["branchParentTitle"].(string); cur == "" && forkRec.ParentTitle != "" {
					s["branchParentTitle"] = forkRec.ParentTitle
				}
				s["forkStepIndex"] = -1
				forkedStandaloneIDs = append(forkedStandaloneIDs, id)
			}
		} else if standaloneOrigin, hasStandalone := defaultSummaryEnrichment.GetKnownStandaloneOrigin(id); hasStandalone {
			delete(s, "isSideQuestion")
			if standaloneOrigin.ParentCascadeID != "" && standaloneOrigin.ParentCascadeID != id {
				if cur, _ := s["branchParentId"].(string); cur == "" {
					s["branchParentId"] = standaloneOrigin.ParentCascadeID
				}
				if cur, _ := s["branchParentTitle"].(string); cur == "" && standaloneOrigin.ParentTitle != "" {
					s["branchParentTitle"] = standaloneOrigin.ParentTitle
				}
				s["forkStepIndex"] = -1
				forkedStandaloneIDs = append(forkedStandaloneIDs, id)
			}
		}

		annFields := readAnnotationFieldsInDirs(annHomeCandidates, id)

		// Backfill archived state from top-level archived flag or disk .pbtxt when upstream omits annotations.archived.
		if ann, ok := s["annotations"].(map[string]interface{}); !ok || ann == nil || ann["archived"] == nil {
			if topArchived, ok := s["archived"].(bool); ok && topArchived {
				if ann == nil {
					ann = make(map[string]interface{})
				}
				ann["archived"] = true
				s["annotations"] = ann
			} else if annFields.hasArchived && annFields.archived {
				if ann == nil {
					ann = make(map[string]interface{})
				}
				ann["archived"] = true
				s["annotations"] = ann
			}
		}

		if isSummaryArchived(s) {
			dirtyArchived[id] = true
			if !isSideQ {
				archivedCount++
			}
			if excludeArchived {
				delete(summaries, id)
				continue
			}
		}

		// Backfill starred state from disk .pbtxt when upstream omits the field (skip archived sessions).
		if !isSummaryArchived(s) {
			if ann, ok := s["annotations"].(map[string]interface{}); !ok || ann == nil || ann["starred"] == nil {
				if annFields.hasStarred && annFields.starred {
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["starred"] = true
					s["annotations"] = ann
				}
			}
			if !isCloudSummaryMap(s) && !p.IsCloudCascade(id) {
				overlayDiskReadStateInDirs(annHomeCandidates, id, s)
			}
		}

		// Overlay gateway-persisted per-session push mute state.
		if IsCascadeMuted(id) {
			ann, _ := s["annotations"].(map[string]interface{})
			if ann == nil {
				ann = make(map[string]interface{})
			}
			ann["muted"] = true
			s["annotations"] = ann
		}

		// Capture raw upstream title fields before SanitizeTitle truncates them to 36 runes for mobile UI.
		var rawTitle rawSummaryTitles
		if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
			if t, ok := ann["title"].(string); ok {
				if trimmed := strings.TrimSpace(t); trimmed != "" && trimmed != "未命名会话" {
					rawTitle.annTitle = trimmed
				}
			}
		}
		if sm, ok := s["summary"].(string); ok {
			if trimmed := strings.TrimSpace(sm); trimmed != "" && trimmed != "未命名会话" {
				rawTitle.summaryTitle = trimmed
			}
		}

		hasTitle := false
		if ann, ok := s["annotations"].(map[string]interface{}); ok {
			if t, ok := ann["title"].(string); ok && strings.TrimSpace(t) != "" && t != "未命名会话" {
				cleanTitle := SanitizeTitle(t)
				if cleanTitle != "" {
					ann["title"] = cleanTitle
					if sm, _ := s["summary"].(string); strings.TrimSpace(sm) == "" {
						s["summary"] = cleanTitle
					}
					setCachedCascadeTitle(id, cleanTitle)
					hasTitle = true
				}
			}
		}
		if !hasTitle {
			if t := strings.TrimSpace(annFields.title); t != "" && t != "未命名会话" {
				if rawTitle.annTitle == "" {
					rawTitle.annTitle = strings.TrimSpace(t)
				}
				cleanTitle := SanitizeTitle(t)
				if cleanTitle != "" {
					ann, _ := s["annotations"].(map[string]interface{})
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["title"] = cleanTitle
					s["annotations"] = ann
					s["summary"] = cleanTitle
					setCachedCascadeTitle(id, cleanTitle)
					hasTitle = true
				}
			}
		}
		rawTitlesForTranslate[id] = rawTitle
		if !hasTitle {
			if sm, ok := s["summary"].(string); ok && strings.TrimSpace(sm) != "" && sm != "未命名会话" {
				cleanTitle := SanitizeTitle(sm)
				if cleanTitle != "" {
					ann, _ := s["annotations"].(map[string]interface{})
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["title"] = cleanTitle
					s["annotations"] = ann
					s["summary"] = cleanTitle
					setCachedCascadeTitle(id, cleanTitle)
					hasTitle = true
				}
			}
		}
		if !hasTitle {
			defaultTrajCache.cascadeTitlesMu.RLock()
			cachedT := defaultTrajCache.cascadeTitles[id]
			defaultTrajCache.cascadeTitlesMu.RUnlock()
			if cachedT != "" && cachedT != "未命名会话" {
				cleanTitle := SanitizeTitle(cachedT)
				if cleanTitle != "" {
					ann, _ := s["annotations"].(map[string]interface{})
					if ann == nil {
						ann = make(map[string]interface{})
					}
					ann["title"] = cleanTitle
					s["annotations"] = ann
					s["summary"] = cleanTitle
					hasTitle = true
				}
			}
		}

		meta, _ := s["trajectoryMetadata"].(map[string]interface{})
		curPID, _ := meta["projectId"].(string)
		annPID := ""
		if annMap, ok := s["annotations"].(map[string]interface{}); ok {
			if rawAnnPID, ok := annMap["projectId"].(string); ok {
				annPID = strings.TrimSpace(rawAnnPID)
			}
		}
		if annPID != "" {
			curPID = annPID
			if meta == nil {
				meta = make(map[string]interface{})
			}
			meta["projectId"] = annPID
			s["trajectoryMetadata"] = meta
		}
		var sourceMeta map[string]interface{}
		if meta != nil {
			sourceMeta, _ = meta["sourceMetadata"].(map[string]interface{})
		}
		wsURIs := extractSummaryWorkspaceURIsFast(s)
		isCloud := isCloudSummaryMap(s) || p.IsCloudCascade(id)
		if isCloud {
			s["cloud"] = true
		}

		// When a conversation was explicitly moved via annotations.projectId (Antigravity 2.40.0),
		// honor the target project or outside-of-project instead of letting stale workspaceUris pull it back.
		effectiveWSURIs := wsURIs
		if annPID == "outside-of-project" {
			effectiveWSURIs = nil
		}
		wsRes := resolveWorkspace(curPID, effectiveWSURIs, sourceMeta)
		setCachedCascadeScheduled(id, wsRes.IsScheduledTask)
		if annPID == "outside-of-project" {
			s["workspaceName"] = "Chat"
		} else if wsRes.IsScheduledTask {
			s["isScheduledTask"] = true
			if (curPID == "" || curPID == "outside-of-project") && wsRes.ProjectID != "" {
				if meta == nil {
					meta = make(map[string]interface{})
				}
				meta["projectId"] = wsRes.ProjectID
				s["trajectoryMetadata"] = meta
			}
			if wsRes.WorkspaceName != "" {
				s["workspaceName"] = wsRes.WorkspaceName
			}
		} else if isCloud && (curPID == "" || curPID == "outside-of-project") && areAllCloudSandboxHomeURIs(wsURIs) {
			s["workspaceName"] = "Chat"
		} else {
			resolvedPID, resolvedWSName := wsRes.ProjectID, wsRes.WorkspaceName
			if annPID == "" && (curPID == "" || curPID == "outside-of-project" || sidecarProjectIDs[curPID]) && len(wsURIs) > 0 {
				if resolvedPID == "" {
					resolvedPID = lazyMatchProjectID(wsURIs)
					if resolvedPID != "" && resolvedWSName == "" {
						resolvedWSName = resolveWorkspace(resolvedPID, wsURIs, nil).WorkspaceName
					}
				}
				if resolvedPID != "" {
					if meta == nil {
						meta = make(map[string]interface{})
					}
					meta["projectId"] = resolvedPID
					s["trajectoryMetadata"] = meta
				}
			}
			if resolvedWSName != "" {
				s["workspaceName"] = resolvedWSName
			}
		}
		repoName, envKind, envName := resolveSessionGroupingMetadata(s, wsURIs, isCloud, wsRes.IsScheduledTask)
		if repoName != "" {
			s["repoName"] = repoName
		}
		if envKind != "" {
			s["environmentKind"] = envKind
		}
		if envName != "" {
			s["environmentName"] = envName
		}
		if len(wsURIs) > 0 && !isSummaryArchived(s) && !isCloud {
			br, pr, repoRoot, needsWarmup := cachedWorkspacePullRequest(wsURIs, port)
			if br != "" {
				s["currentBranch"] = br
			}
			if pr != nil {
				s["pullRequest"] = pr
			}
			if needsWarmup && p.insp != nil {
				p.scheduleWorkspacePRWarmup(repoRoot, br, port, token)
			}
		}

		status, _ := s["status"].(string)
		stepCount := summaryStepCount(s["stepCount"])

		if !isCloud && !isSummaryArchived(s) && stepCount == 0 && status != "CASCADE_RUN_STATUS_RUNNING" && !hasTitle {
			isRecent := false
			if modStr, ok := s["lastModifiedTime"].(string); ok {
				if t, err := parseTime(modStr); err == nil && time.Since(t) < 15*time.Minute {
					isRecent = true
				}
			}
			if !isRecent {
				dirtyFilteredOut[id] = true
				delete(summaries, id)
			}
		} else if !hasTitle && (stepCount > 0 || isCloud) {
			if !isSummaryArchived(s) {
				untitledIDs[id] = true
			}
		}
	}

	// Inherit resolved parent title, projectId, and workspaceName onto kept side-question branches.
	for _, sid := range keptSideQuestionIDs {
		s := summaries[sid]
		if s == nil {
			continue
		}
		pid, _ := s["branchParentId"].(string)
		if pid == "" {
			continue
		}
		parent := summaries[pid]
		if parent == nil {
			if rp, ok := reusedPerID[pid]; ok && rp != nil && len(rp.marshaled) > 0 {
				var dec map[string]interface{}
				if json.Unmarshal(rp.marshaled, &dec) == nil {
					parent = dec
				}
			}
		}
		if parent == nil {
			continue
		}
		if ann, ok := parent["annotations"].(map[string]interface{}); ok {
			if pt, ok := ann["title"].(string); ok && strings.TrimSpace(pt) != "" {
				s["branchParentTitle"] = pt
			}
		}
		if _, hasPT := s["branchParentTitle"]; !hasPT {
			if pt, ok := parent["summary"].(string); ok && strings.TrimSpace(pt) != "" {
				s["branchParentTitle"] = pt
			}
		}
		if pws, ok := parent["workspaceName"].(string); ok && pws != "" {
			if cur, _ := s["workspaceName"].(string); cur == "" {
				s["workspaceName"] = pws
			}
		}
		if pSched, ok := parent["isScheduledTask"].(bool); ok && pSched {
			if _, exists := s["isScheduledTask"]; !exists {
				s["isScheduledTask"] = true
			}
			setCachedCascadeScheduled(sid, true)
		}
		if pMeta, ok := parent["trajectoryMetadata"].(map[string]interface{}); ok && pMeta != nil {
			if ppid, ok := pMeta["projectId"].(string); ok && ppid != "" {
				sMeta, _ := s["trajectoryMetadata"].(map[string]interface{})
				if sMeta == nil {
					sMeta = make(map[string]interface{})
				}
				if curPID, _ := sMeta["projectId"].(string); curPID == "" || curPID == "outside-of-project" {
					sMeta["projectId"] = ppid
					s["trajectoryMetadata"] = sMeta
				}
			}
		}
	}

	// Resolve parent display title onto standalone forked / promoted-from-side-question summaries
	// using Antigravity 2.39+ native forkParentConversationId.
	for _, fid := range forkedStandaloneIDs {
		s := summaries[fid]
		if s == nil {
			continue
		}
		if cur, _ := s["branchParentTitle"].(string); strings.TrimSpace(cur) != "" {
			continue
		}
		pid, _ := s["branchParentId"].(string)
		if pid == "" {
			continue
		}
		parent := summaries[pid]
		if parent == nil {
			if rp, ok := reusedPerID[pid]; ok && rp != nil && len(rp.marshaled) > 0 {
				var dec map[string]interface{}
				if json.Unmarshal(rp.marshaled, &dec) == nil {
					parent = dec
				}
			}
		}
		if parent != nil {
			if ann, ok := parent["annotations"].(map[string]interface{}); ok {
				if pt, ok := ann["title"].(string); ok && strings.TrimSpace(pt) != "" {
					s["branchParentTitle"] = pt
					continue
				}
			}
			if pt, ok := parent["summary"].(string); ok && strings.TrimSpace(pt) != "" {
				s["branchParentTitle"] = pt
				continue
			}
		}
		if pt := getCachedCascadeTitleAny(pid); pt != "" {
			s["branchParentTitle"] = pt
		}
	}

	// Propagate running and waiting status from subagents up to parent conversations
	for parentID := range runningSubagentParents {
		if parent, ok := summaries[parentID]; ok {
			parent["status"] = "CASCADE_RUN_STATUS_RUNNING"
			parent["hasRunningSubagents"] = true
		}
	}
	for parentID := range waitingSubagentParents {
		if parent, ok := summaries[parentID]; ok {
			parent["hasWaitingSubagents"] = true
			if !IsInteractionDismissed(parentID, summaryStepCount(parent["stepCount"])) {
				parent["needsInput"] = true
				if ak, _ := parent["actionKind"].(string); ak == "" {
					parent["actionKind"] = ActionKindApproval
				}
			}
		}
	}

	// Non-blocking auto-translation check for newly generated recent conversation titles.
	if !isEnglishLangTag(langHint) && len(summaries) > 0 {
		p.maybeAutoTranslateSummaries(summaries, rawTitlesForTranslate)
	}
	if len(summaries) > 0 {
		p.ApplyLiveSummaryTitleTranslationsForLang(summaries, langHint)
	}

	// 1. Fast enrichment projection on dirty entries.
	for cid, s := range summaries {
		if s == nil || isSummaryArchived(s) {
			continue
		}
		stepCount := summaryStepCount(s["stepCount"])
		if rawStatuses[cid] != "CASCADE_RUN_STATUS_RUNNING" && isSummaryExecutorError(s) {
			if IsErrorDismissed(cid, stepCount) {
				s["hasError"] = false
				s["errorDismissed"] = true
				s["attentionDismissed"] = true
				if s["status"] == "CASCADE_RUN_STATUS_ERROR" {
					s["status"] = "CASCADE_RUN_STATUS_IDLE"
				}
			} else {
				s["hasError"] = true
				s["status"] = "CASCADE_RUN_STATUS_ERROR"
			}
		}
		modStr, _ := s["lastModifiedTime"].(string)
		if entry, ok := defaultSummaryEnrichment.GetFresh(cid, stepCount, modStr, rawStatuses[cid]); ok {
			ApplySummaryEnrichmentToMap(s, entry, untitledIDs)
			restoreDemotedSideTitle(cid, s)
			inspectedFresh[cid] = true
		}
	}

	for _, sn := range inTrajCache {
		if s := summaries[sn.cid]; s != nil {
			if !isTrajectorySnapshotFreshForSummary(s, rawStatuses[sn.cid], sn.fetchedAt, sn.data) {
				defaultTrajCache.trajCacheMu.Lock()
				if cur, ok := defaultTrajCache.trajCache[sn.cid]; ok && cur.data == sn.data {
					delete(defaultTrajCache.trajCache, sn.cid)
				}
				defaultTrajCache.trajCacheMu.Unlock()
				continue
			}
			inspectedFresh[sn.cid] = true
			details := p.ParseTrajectoryDetailsCached(sn.data)
			modStr, _ := s["lastModifiedTime"].(string)
			stepCount := summaryStepCount(s["stepCount"])
			defaultSummaryEnrichment.RecordFromDetails(sn.cid, stepCount, modStr, rawStatuses[sn.cid], details, untitledIDs[sn.cid])
			applyTrajectoryDetailsToSummary(s, sn.cid, details, untitledIDs)
			restoreDemotedSideTitle(sn.cid, s)
		}
	}

	// Propagate subagent modification timestamps and swarm coordinator state AFTER Step 1's trajCache check.
	for parentID, subMod := range subagentLatestModTime {
		if parent := summaries[parentID]; parent != nil {
			bumpSummaryLastModifiedTime(parent, subMod)
		}
	}
	for id, s := range summaries {
		if s == nil || isSummaryArchived(s) {
			continue
		}
		if sw := InspectSwarmCoordinatorForList(id, rawStatuses, rawModTimes); sw != nil && sw.HasSwarm {
			s["hasSwarm"] = true
			if sw.TotalMembers > 0 {
				s["swarmTotalMembers"] = sw.TotalMembers
			}
			if sw.WorkingCount > 0 {
				s["swarmWorkingCount"] = sw.WorkingCount
				s["status"] = "CASCADE_RUN_STATUS_RUNNING"
				s["hasRunningSubagents"] = true
			}
			if !sw.LatestActivityTime.IsZero() {
				bumpSummaryLastModifiedTime(s, sw.LatestActivityTime)
			}
		}
	}

	// 2. Priority-ordered candidates that need live upstream probing (spans both dirty & reused non-archived entries).
	var orderedCandidates []probeCandidate
	candidateSeen := make(map[string]bool)
	addCandidate := func(cid string, prio int) {
		if cid == "" || candidateSeen[cid] || inspectedFresh[cid] {
			return
		}
		var stepCount int
		var modStr string
		var wasUntitled bool
		if s := summaries[cid]; s != nil {
			stepCount = summaryStepCount(s["stepCount"])
			modStr, _ = s["lastModifiedTime"].(string)
			wasUntitled = untitledIDs[cid]
		} else if rm := reusedMetaByID[cid]; rm != nil {
			cs := parsedEntries[cid]
			if cs == nil {
				return
			}
			stepCount = cs.stepCount
			modStr, _ = cs.data["lastModifiedTime"].(string)
			wasUntitled = rm.wasUntitled
		} else {
			return
		}
		candidateSeen[cid] = true
		orderedCandidates = append(orderedCandidates, probeCandidate{
			cid:         cid,
			priority:    prio,
			stepCount:   stepCount,
			modTime:     modStr,
			modParsed:   rawModTimes[cid],
			rawStatus:   rawStatuses[cid],
			wasUntitled: wasUntitled,
		})
	}

	if !isWidgetLite {
		// P1: Uncached RUNNING sessions
		for id, s := range summaries {
			if isSummaryArchived(s) || inspectedFresh[id] {
				continue
			}
			if status, _ := s["status"].(string); status == "CASCADE_RUN_STATUS_RUNNING" {
				addCandidate(id, 1)
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.isArchived || inspectedFresh[id] {
				continue
			}
			if rawStatuses[id] == "CASCADE_RUN_STATUS_RUNNING" {
				addCandidate(id, 1)
			}
		}

		// P2: Recent uncached UNREAD non-archived sessions (last 14 days, max 20)
		type unreadItem struct {
			id string
			t  time.Time
		}
		unreadCutoff := time.Now().Add(-14 * 24 * time.Hour)
		var unreadRecent []unreadItem
		for id, s := range summaries {
			if inspectedFresh[id] || candidateSeen[id] || s["hasError"] == true {
				continue
			}
			if isSummaryLikelyUnread(s, rawStatuses[id]) {
				mt := rawModTimes[id]
				if mt.IsZero() || mt.After(unreadCutoff) {
					unreadRecent = append(unreadRecent, unreadItem{id: id, t: mt})
				}
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.isArchived || inspectedFresh[id] || candidateSeen[id] || rm.hasError {
				continue
			}
			if rm.isLikelyUnread {
				mt := rawModTimes[id]
				if mt.IsZero() || mt.After(unreadCutoff) {
					unreadRecent = append(unreadRecent, unreadItem{id: id, t: mt})
				}
			}
		}
		if len(unreadRecent) > 0 {
			sort.Slice(unreadRecent, func(i, j int) bool {
				if !unreadRecent[i].t.Equal(unreadRecent[j].t) {
					return unreadRecent[i].t.After(unreadRecent[j].t)
				}
				return unreadRecent[i].id < unreadRecent[j].id
			})
			for i := 0; i < len(unreadRecent) && i < 20; i++ {
				addCandidate(unreadRecent[i].id, 2)
			}
		}

		// P3: Uncached non-running sessions with implementation_plan.md.metadata.json requestFeedback==true
		if primaryHome := p.resolveAntigravityHomeDir(); primaryHome != "" {
			checkPlanMeta := func(cid string, isArch, needsIn bool, status string) {
				if isArch || needsIn || inspectedFresh[cid] || candidateSeen[cid] || status == "CASCADE_RUN_STATUS_RUNNING" {
					return
				}
				walkthroughStatKey := "stat:" + primaryHome + "\x00" + cid
				defaultTrajCache.metadataCacheMu.RLock()
				statEntry, statCached := defaultTrajCache.metadataCache[walkthroughStatKey]
				defaultTrajCache.metadataCacheMu.RUnlock()
				walkthroughExists := false
				if statCached && time.Since(statEntry.fetchedAt) < metadataCacheTTL {
					walkthroughExists = statEntry.requestFeedback
				} else {
					walkthroughFile := p.resolveAntigravitySubPath("brain", cid, "walkthrough.md")
					_, serr := os.Stat(walkthroughFile)
					walkthroughExists = serr == nil
					setMetadataCacheEntry(walkthroughStatKey, &metadataCacheEntry{
						requestFeedback: walkthroughExists,
						fetchedAt:       time.Now(),
					})
				}
				if walkthroughExists {
					return
				}
				planMetaKey := "planmeta:" + primaryHome + "\x00" + cid
				defaultTrajCache.metadataCacheMu.RLock()
				metaEntry, metaCached := defaultTrajCache.metadataCache[planMetaKey]
				defaultTrajCache.metadataCacheMu.RUnlock()
				hasReqFeedback := false
				if metaCached && time.Since(metaEntry.fetchedAt) < metadataCacheTTL {
					hasReqFeedback = metaEntry.requestFeedback
				} else {
					metaFile := p.resolveAntigravitySubPath("brain", cid, "implementation_plan.md.metadata.json")
					hasReqFeedback = readMetadataRequestFeedback(metaFile)
					setMetadataCacheEntry(planMetaKey, &metadataCacheEntry{
						requestFeedback: hasReqFeedback,
						fetchedAt:       time.Now(),
					})
				}
				if hasReqFeedback {
					addCandidate(cid, 3)
				}
			}
			for cid, s := range summaries {
				st, _ := s["status"].(string)
				checkPlanMeta(cid, isSummaryArchived(s), s["needsInput"] == true, st)
			}
			for cid, rm := range reusedMetaByID {
				checkPlanMeta(cid, rm.isArchived, rm.needsInput, rawStatuses[cid])
			}
		}

		// P4: Top 5 most recently modified non-archived sessions + Top 3 untitled sessions + Top 8 cloud missing steps.
		type recentItem struct {
			id         string
			t          time.Time
			needsInput bool
		}
		var recentItems []recentItem
		for id, s := range summaries {
			if isSummaryArchived(s) {
				continue
			}
			if t, ok := rawModTimes[id]; ok && !t.IsZero() {
				recentItems = append(recentItems, recentItem{id: id, t: t, needsInput: s["needsInput"] == true})
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.isArchived {
				continue
			}
			if t, ok := rawModTimes[id]; ok && !t.IsZero() {
				recentItems = append(recentItems, recentItem{id: id, t: t, needsInput: rm.needsInput})
			}
		}
		if len(recentItems) > 0 {
			sort.Slice(recentItems, func(i, j int) bool {
				if !recentItems[i].t.Equal(recentItems[j].t) {
					return recentItems[i].t.After(recentItems[j].t)
				}
				return recentItems[i].id < recentItems[j].id
			})
			for i := 0; i < len(recentItems) && i < 5; i++ {
				if recentItems[i].needsInput {
					continue
				}
				addCandidate(recentItems[i].id, 4)
			}
		}

		var untitledRecent []recentItem
		for id := range untitledIDs {
			if summaries[id] != nil {
				untitledRecent = append(untitledRecent, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.wasUntitled && !rm.isArchived {
				untitledRecent = append(untitledRecent, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		if len(untitledRecent) > 0 {
			sort.Slice(untitledRecent, func(i, j int) bool {
				if !untitledRecent[i].t.Equal(untitledRecent[j].t) {
					return untitledRecent[i].t.After(untitledRecent[j].t)
				}
				return untitledRecent[i].id < untitledRecent[j].id
			})
			for i := 0; i < len(untitledRecent) && i < 3; i++ {
				addCandidate(untitledRecent[i].id, 4)
			}
		}

		var cloudMissingSteps []recentItem
		for id, s := range summaries {
			if isSummaryArchived(s) || inspectedFresh[id] || candidateSeen[id] {
				continue
			}
			if isCloudSummaryMap(s) && summaryStepCount(s["stepCount"]) == 0 {
				cloudMissingSteps = append(cloudMissingSteps, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		for id, rm := range reusedMetaByID {
			if rm.isArchived || inspectedFresh[id] || candidateSeen[id] {
				continue
			}
			if rm.isCloud && parsedEntries[id] != nil && parsedEntries[id].stepCount == 0 {
				cloudMissingSteps = append(cloudMissingSteps, recentItem{id: id, t: rawModTimes[id]})
			}
		}
		if len(cloudMissingSteps) > 0 {
			sort.Slice(cloudMissingSteps, func(i, j int) bool {
				if !cloudMissingSteps[i].t.Equal(cloudMissingSteps[j].t) {
					return cloudMissingSteps[i].t.After(cloudMissingSteps[j].t)
				}
				return cloudMissingSteps[i].id < cloudMissingSteps[j].id
			})
			for i := 0; i < len(cloudMissingSteps) && i < 8; i++ {
				addCandidate(cloudMissingSteps[i].id, 4)
			}
		}

		sort.Slice(orderedCandidates, func(i, j int) bool {
			if orderedCandidates[i].priority != orderedCandidates[j].priority {
				return orderedCandidates[i].priority < orderedCandidates[j].priority
			}
			if !orderedCandidates[i].modParsed.Equal(orderedCandidates[j].modParsed) {
				return orderedCandidates[i].modParsed.After(orderedCandidates[j].modParsed)
			}
			return orderedCandidates[i].cid < orderedCandidates[j].cid
		})
	}

	probeUpdated := make(map[string]bool)
	if len(orderedCandidates) > 0 {
		if done, collect := p.probeTrajectoryCandidatesAsync(orderedCandidates, port, token); done != nil && allowFastPathWait {
			timer := time.NewTimer(trajBgProbeFastPathWait)
			select {
			case <-done:
				timer.Stop()
			case <-timer.C:
			}
			for cid, details := range collect() {
				s := summaries[cid]
				if s == nil {
					if rm := reusedPerID[cid]; rm != nil && len(rm.marshaled) > 0 {
						var dec map[string]interface{}
						if json.Unmarshal(rm.marshaled, &dec) == nil && dec != nil {
							s = dec
							summaries[cid] = s
							delete(reusedPerID, cid)
						}
					}
				}
				if s != nil {
					applyTrajectoryDetailsToSummary(s, cid, details, untitledIDs)
					restoreDemotedSideTitle(cid, s)
					probeUpdated[cid] = true
				}
			}
		}
	}

	// Stamp canonical single-source-of-truth state onto dirty summaries.
	canonicalNow := time.Now()
	for cid, s := range summaries {
		if s == nil {
			continue
		}
		ApplyCanonicalStateToSummaryMap(s, p.GetSummaryQueuedCount(cid), canonicalNow)
	}

	if isWidgetLite {
		summaries = compactSummariesForWidget(summaries)
		extraRawMap = nil
	}

	// Marshal ONLY the dirty entries and merge with O(1) reused cached entries.
	perID := make(map[string]json.RawMessage, len(reusedPerID)+len(summaries))
	var activePerID map[string]json.RawMessage
	if wantActiveSplit {
		activePerID = make(map[string]json.RawMessage, len(reusedPerID)+len(summaries))
	}
	for id, ent := range reusedPerID {
		perID[id] = ent.marshaled
		if wantActiveSplit && !ent.isArchived {
			activePerID[id] = ent.marshaled
		}
	}

	var toCache []*perIDEnrichedSummaryEntry
	for id, s := range summaries {
		b, merr := json.Marshal(s)
		if merr != nil {
			return nil, nil, nil, 0, merr
		}
		rawMsg := json.RawMessage(b)
		perID[id] = rawMsg
		isArch := isSummaryArchived(s)
		if wantActiveSplit && !isArch {
			activePerID[id] = rawMsg
		}
		if enrichSig, hasSig := dirtyEnrichSigs[id]; hasSig && !probeUpdated[id] {
			toCache = append(toCache, &perIDEnrichedSummaryEntry{
				key: perIDEnrichedSummaryKey{
					id:        id,
					variant:   perIDVariant,
					port:      port,
					rawHash:   dirtyRawHashes[id],
					enrichSig: enrichSig,
				},
				marshaled:      rawMsg,
				isArchived:     isArch,
				inspectedFresh: inspectedFresh[id],
				hasError:       s["hasError"] == true,
				needsInput:     s["needsInput"] == true,
				isLikelyUnread: !isArch && isSummaryLikelyUnread(s, rawStatuses[id]),
				wasUntitled:    untitledIDs[id],
				isCloud:        isCloudSummaryMap(s),
				cachedAt:       canonicalNow,
			})
		}
	}
	for id := range dirtyFilteredOut {
		if enrichSig, hasSig := dirtyEnrichSigs[id]; hasSig {
			toCache = append(toCache, &perIDEnrichedSummaryEntry{
				key: perIDEnrichedSummaryKey{
					id:        id,
					variant:   perIDVariant,
					port:      port,
					rawHash:   dirtyRawHashes[id],
					enrichSig: enrichSig,
				},
				filteredOut: true,
				cachedAt:    canonicalNow,
			})
		}
	}
	if excludeArchived {
		for id := range dirtyArchived {
			if _, inOut := summaries[id]; inOut {
				continue
			}
			if enrichSig, hasSig := dirtyEnrichSigs[id]; hasSig {
				toCache = append(toCache, &perIDEnrichedSummaryEntry{
					key: perIDEnrichedSummaryKey{
						id:        id,
						variant:   perIDVariant,
						port:      port,
						rawHash:   dirtyRawHashes[id],
						enrichSig: enrichSig,
					},
					isArchived: true,
					cachedAt:   canonicalNow,
				})
			}
		}
	}
	if len(toCache) > 0 {
		p.enrichedList.putPerIDBatch(toCache)
	}

	summariesJSON := assembleSummariesObjectJSON(perID)
	outMap := make(map[string]json.RawMessage, len(extraRawMap)+2)
	for k, v := range extraRawMap {
		outMap[k] = v
	}
	outMap["trajectorySummaries"] = summariesJSON
	if isApiClient && !isWidgetLite {
		outMap["archivedCount"] = json.RawMessage(strconv.Itoa(archivedCount))
	}
	respBytes, err := json.Marshal(outMap)
	if err != nil {
		return nil, nil, nil, 0, err
	}
	return respBytes, perID, activePerID, archivedCount, nil
}

func applyTrajectoryDetailsToSummary(s map[string]interface{}, cid string, details TrajectoryDetails, untitledIDs map[string]bool) {
	if s == nil {
		return
	}
	if summaryStepCount(s["stepCount"]) == 0 && details.TotalSteps > 0 {
		s["stepCount"] = details.TotalSteps
	}
	if untitledIDs[cid] && applyFallbackSummaryTitle(s, details.Title) {
		delete(untitledIDs, cid)
	}
	effectiveNeedsInput := (details.PendingInteraction != nil && !details.InteractionDismissed) || (details.CanProceed && !details.ProceedDismissed)
	if !isSummaryArchived(s) && effectiveNeedsInput {
		s["needsInput"] = true
		if ak := resolveActionKindFromDetails(details); ak != "" {
			s["actionKind"] = ak
		}
	} else if details.InteractionDismissed || details.ProceedDismissed {
		s["needsInput"] = false
		delete(s, "actionKind")
	}
	if details.ProceedDismissed {
		s["proceedDismissed"] = true
		s["attentionDismissed"] = true
	}
	if details.InteractionDismissed {
		s["interactionDismissed"] = true
		s["attentionDismissed"] = true
	}
	if details.HasError {
		if details.ErrorDismissed {
			s["hasError"] = false
			s["errorDismissed"] = true
			s["attentionDismissed"] = true
			s["status"] = "CASCADE_RUN_STATUS_IDLE"
			s["errorMessage"] = details.ErrorMessage
		} else {
			s["hasError"] = true
			s["status"] = "CASCADE_RUN_STATUS_ERROR"
			s["errorMessage"] = details.ErrorMessage
		}
	} else if s["status"] == "CASCADE_RUN_STATUS_ERROR" && !isSummaryExecutorError(s) {
		s["hasError"] = false
		s["status"] = details.Status
		delete(s, "errorMessage")
	}
	if len(details.RunningTasks) > 0 {
		s["runningTaskCount"] = len(details.RunningTasks)
		// hasRunningTasks drives the "running" badge on native conversation lists, so it only
		// counts turn-blocking tasks; standing daemons (IsDaemon=true) stay in runningTaskCount.
		if HasActiveNonDaemonTasks(details.RunningTasks) {
			s["hasRunningTasks"] = true
			s["status"] = "CASCADE_RUN_STATUS_RUNNING"
		} else if details.Status != "CASCADE_RUN_STATUS_RUNNING" {
			s["hasRunningTasks"] = false
		}
	} else if details.Status != "CASCADE_RUN_STATUS_RUNNING" {
		s["hasRunningTasks"] = false
	}
	if details.HasRunningSubagents {
		s["hasRunningSubagents"] = true
		s["status"] = "CASCADE_RUN_STATUS_RUNNING"
	}
	if details.BranchOrigin != nil {
		effectiveSide := details.BranchOrigin.IsSideQuestion && !isExplicitNonSideSummary(s) && !isTrackedStandaloneFork(cid)
		if effectiveSide {
			s["isSideQuestion"] = true
			if details.BranchOrigin.ParentCascadeID != "" {
				if cur, _ := s["branchParentId"].(string); cur == "" {
					s["branchParentId"] = details.BranchOrigin.ParentCascadeID
				}
			}
			if details.BranchOrigin.ParentTitle != "" {
				if cur, _ := s["branchParentTitle"].(string); cur == "" {
					s["branchParentTitle"] = details.BranchOrigin.ParentTitle
				}
			}
			if details.BranchOrigin.ForkStepIndex >= 0 {
				s["forkStepIndex"] = details.BranchOrigin.ForkStepIndex
			}
		} else {
			delete(s, "isSideQuestion")
			if details.BranchOrigin.ParentCascadeID != "" {
				s["branchParentId"] = details.BranchOrigin.ParentCascadeID
			}
			if details.BranchOrigin.ParentTitle != "" {
				s["branchParentTitle"] = details.BranchOrigin.ParentTitle
			}
			s["forkStepIndex"] = -1
		}
	}
}

type probeCandidate struct {
	cid         string
	priority    int
	stepCount   int
	modTime     string
	modParsed   time.Time
	rawStatus   string
	wasUntitled bool
}

var (
	trajBgProbeMu           sync.Mutex
	trajBgProbeInFlight     = make(map[string]time.Time)
	trajBgProbeSem          = make(chan struct{}, 3)
	trajBgProbeFastPathWait = 120 * time.Millisecond
)

const (
	trajBgProbeMaxBatch    = 12
	trajBgProbeMaxDrain    = 120
	trajBgProbeThrottleTTL = 1500 * time.Millisecond
)

// probeTrajectoryCandidatesAsync refreshes stale trajectory candidates off the HTTP request
// critical path in deterministic priority order (P1 running -> P2 unread -> P3 plans -> P4 recent),
// recording lightweight results into SummaryEnrichmentStore and firing notifyEnrichedChange ONLY
// when a list-visible signal actually changed.
func (p *Proxy) probeTrajectoryCandidatesAsync(ordered []probeCandidate, port int, token string) (<-chan struct{}, func() map[string]TrajectoryDetails) {
	if p == nil || port <= 0 || len(ordered) == 0 {
		return nil, nil
	}
	now := time.Now()
	var (
		batch    []probeCandidate
		overflow []probeCandidate
	)
	trajBgProbeMu.Lock()
	for cid, ts := range trajBgProbeInFlight {
		if now.Sub(ts) > 10*time.Second {
			delete(trajBgProbeInFlight, cid)
		}
	}
	for _, cand := range ordered {
		if last, busy := trajBgProbeInFlight[cand.cid]; busy && now.Sub(last) < trajBgProbeThrottleTTL {
			continue
		}
		if len(batch) < trajBgProbeMaxBatch {
			trajBgProbeInFlight[cand.cid] = now
			batch = append(batch, cand)
		} else if cand.priority <= 2 && len(overflow) < trajBgProbeMaxDrain {
			// Automatically drain remaining P1 (running) and P2 (unread) candidates in background
			// waves so 50+ unread errored sessions converge without needing another list poll.
			overflow = append(overflow, cand)
		}
	}
	trajBgProbeMu.Unlock()

	if len(batch) == 0 {
		return nil, nil
	}

	done := make(chan struct{})
	var (
		changedMu sync.Mutex
		results   = make(map[string]TrajectoryDetails, len(batch))
	)

	probeOne := func(ctx context.Context, cand probeCandidate) (TrajectoryDetails, bool, bool) {
		select {
		case trajBgProbeSem <- struct{}{}:
			defer func() { <-trajBgProbeSem }()
		case <-ctx.Done():
			return TrajectoryDetails{}, false, false
		}

		raw, err := p.fetchUpstreamTrajectoryWithContext(ctx, cand.cid, port, token)
		trajBgProbeMu.Lock()
		delete(trajBgProbeInFlight, cand.cid)
		trajBgProbeMu.Unlock()
		if err != nil || raw == nil {
			return TrajectoryDetails{}, false, false
		}
		details := p.ParseTrajectoryDetailsCached(raw)
		listChanged := defaultSummaryEnrichment.RecordFromDetails(
			cand.cid,
			cand.stepCount,
			cand.modTime,
			cand.rawStatus,
			details,
			cand.wasUntitled,
		)
		return details, true, listChanged
	}

	safeGo("proxyRPC.bgProbeBatch", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()

		doneClosed := false
		defer func() {
			if !doneClosed {
				close(done)
			}
		}()

		var (
			wg        sync.WaitGroup
			anySignal bool
		)

		for _, cand := range batch {
			c := cand
			wg.Add(1)
			safeGo("proxyRPC.bgProbeOne", func() {
				defer wg.Done()
				details, ok, listChanged := probeOne(ctx, c)
				if !ok {
					return
				}
				changedMu.Lock()
				results[c.cid] = details
				if listChanged {
					anySignal = true
				}
				changedMu.Unlock()
			})
		}

		wg.Wait()
		doneClosed = true
		close(done)
		if anySignal {
			p.notifyEnrichedListChanged()
		}

		// Drain remaining P1/P2 (running/unread) candidates in bounded waves off the hot path.
		if len(overflow) > 0 {
			rem := overflow
			safeGo("proxyRPC.bgProbeOverflow", func() {
				drainCtx, drainCancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer drainCancel()
				for offset := 0; offset < len(rem); offset += trajBgProbeMaxBatch {
					if drainCtx.Err() != nil {
						return
					}
					end := offset + trajBgProbeMaxBatch
					if end > len(rem) {
						end = len(rem)
					}
					var wave []probeCandidate
					waveNow := time.Now()
					trajBgProbeMu.Lock()
					for _, cand := range rem[offset:end] {
						if _, fresh := defaultSummaryEnrichment.GetFresh(cand.cid, cand.stepCount, cand.modTime, cand.rawStatus); fresh {
							continue
						}
						if last, busy := trajBgProbeInFlight[cand.cid]; busy && waveNow.Sub(last) < trajBgProbeThrottleTTL {
							continue
						}
						trajBgProbeInFlight[cand.cid] = waveNow
						wave = append(wave, cand)
					}
					trajBgProbeMu.Unlock()
					if len(wave) == 0 {
						continue
					}
					var (
						wwg      sync.WaitGroup
						wMu      sync.Mutex
						wChanged bool
					)
					for _, cand := range wave {
						c := cand
						wwg.Add(1)
						safeGo("proxyRPC.bgProbeWaveOne", func() {
							defer wwg.Done()
							_, ok, changed := probeOne(drainCtx, c)
							if ok && changed {
								wMu.Lock()
								wChanged = true
								wMu.Unlock()
							}
						})
					}
					wwg.Wait()
					if wChanged {
						p.notifyEnrichedListChanged()
					}
				}
			})
		}
	})

	collect := func() map[string]TrajectoryDetails {
		changedMu.Lock()
		defer changedMu.Unlock()
		out := make(map[string]TrajectoryDetails, len(results))
		for k, v := range results {
			out[k] = v
		}
		return out
	}
	return done, collect
}

func applyFallbackSummaryTitle(s map[string]interface{}, rawTitle string) bool {
	if s == nil || isUntitledPlaceholderTitle(rawTitle) {
		return false
	}
	cleanTitle := SanitizeTitle(rawTitle)
	if cleanTitle == "" || isUntitledPlaceholderTitle(cleanTitle) {
		return false
	}
	ann, _ := s["annotations"].(map[string]interface{})
	if ann == nil {
		ann = make(map[string]interface{})
	}
	ann["title"] = cleanTitle
	s["annotations"] = ann
	s["summary"] = cleanTitle
	return true
}

// compactSummariesForWidget strips bulky step/metadata payloads and archived sessions
// when serving iOS WidgetKit background fetches (30 MB Jetsam memory cap).
func compactSummariesForWidget(summaries map[string]map[string]interface{}) map[string]map[string]interface{} {
	lite := make(map[string]map[string]interface{}, len(summaries))
	keepKeys := [...]string{
		"summary",
		"stepCount",
		"createdTime",
		"lastModifiedTime",
		"status",
		"workspaceName",
		"isScheduledTask",
		"cloud",
		"workspaces",
		"needsInput",
		"hasError",
		"attentionDismissed",
		"errorDismissed",
		"interactionDismissed",
		"proceedDismissed",
		"hasRunningTasks",
		"runningTaskCount",
		"hasRunningSubagents",
		"hasSwarm",
		"swarmWorkingCount",
		"swarmTotalMembers",
		"notFullyIdle",
		"backgroundTaskCount",
		"resolvedStatus",
		"actionKind",
		"isWorking",
		"isUnread",
		"triageBucket",
		"activeTier",
		"queuedCount",
	}
	for id, s := range summaries {
		if s == nil {
			continue
		}
		if ann, ok := s["annotations"].(map[string]interface{}); ok {
			if archived, _ := ann["archived"].(bool); archived {
				continue
			}
		}
		item := make(map[string]interface{}, 10)
		for _, k := range keepKeys {
			if v, exists := s[k]; exists {
				item[k] = v
			}
		}
		if ann, ok := s["annotations"].(map[string]interface{}); ok {
			liteAnn := make(map[string]interface{}, 4)
			for _, ak := range [...]string{"title", "markedAsUnread", "pinned", "muted"} {
				if av, exists := ann[ak]; exists {
					liteAnn[ak] = av
				}
			}
			if len(liteAnn) > 0 {
				item["annotations"] = liteAnn
			}
		}
		lite[id] = item
	}
	return lite
}

// isTrajectorySnapshotFreshForSummary reports whether a cached GetCascadeTrajectory snapshot
// is still consistent with the live summary entry from GetAllCascadeTrajectories.
func isTrajectorySnapshotFreshForSummary(s map[string]interface{}, rawSummaryStatus string, fetchedAt time.Time, data *upstreamTrajectoryResp) bool {
	if data == nil {
		return false
	}
	cachedStatus := data.Status
	if rawSummaryStatus != "" && cachedStatus != "" && rawSummaryStatus != cachedStatus {
		return false
	}
	if rawSummaryStatus == "CASCADE_RUN_STATUS_RUNNING" || cachedStatus == "CASCADE_RUN_STATUS_RUNNING" {
		if time.Since(fetchedAt) > 1500*time.Millisecond {
			return false
		}
	}
	if modStr, ok := s["lastModifiedTime"].(string); ok && modStr != "" {
		if modTime, err := parseTime(modStr); err == nil && modTime.After(fetchedAt) {
			return false
		}
	}
	if summarySteps := summaryStepCount(s["stepCount"]); summarySteps > 0 && len(data.Trajectory.Steps) > 0 && summarySteps != len(data.Trajectory.Steps) {
		return false
	}
	return true
}

func summaryStepCount(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	case int64:
		return int(n)
	default:
		return 0
	}
}

func extractSummaryParentID(s map[string]interface{}) string {
	if s == nil {
		return ""
	}
	if pid, ok := s["parentConversationId"].(string); ok && strings.TrimSpace(pid) != "" {
		return strings.TrimSpace(pid)
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if pid, ok := meta["parentConversationId"].(string); ok && strings.TrimSpace(pid) != "" {
			return strings.TrimSpace(pid)
		}
	}
	return ""
}

func extractSummaryRootID(s map[string]interface{}) string {
	if s == nil {
		return ""
	}
	if rid, ok := s["rootConversationId"].(string); ok && strings.TrimSpace(rid) != "" {
		return strings.TrimSpace(rid)
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if rid, ok := meta["rootConversationId"].(string); ok && strings.TrimSpace(rid) != "" {
			return strings.TrimSpace(rid)
		}
	}
	return ""
}

func bumpSummaryLastModifiedTime(s map[string]interface{}, candidate time.Time) {
	if s == nil || candidate.IsZero() {
		return
	}
	if curStr, ok := s["lastModifiedTime"].(string); ok && curStr != "" {
		if curT, err := parseTime(curStr); err == nil && !candidate.After(curT) {
			return
		}
	}
	s["lastModifiedTime"] = candidate.UTC().Format(time.RFC3339Nano)
}

// isSubagentTrajectoryMap checks if a trajectory summary map belongs to an internal subagent.
func isSubagentTrajectoryMap(s map[string]interface{}, id string) bool {
	if s == nil || isSideQuestionTrajectoryMap(s, id) {
		return false
	}
	if parent, ok := s["parentConversationId"].(string); ok && strings.TrimSpace(parent) != "" {
		return true
	}
	if depth, ok := s["nestingDepth"].(float64); ok && depth > 0 {
		return true
	}
	if depth, ok := s["nestingDepth"].(int); ok && depth > 0 {
		return true
	}
	meta, ok := s["trajectoryMetadata"].(map[string]interface{})
	if !ok || meta == nil {
		return false
	}

	if parent, ok := meta["parentConversationId"].(string); ok && strings.TrimSpace(parent) != "" {
		return true
	}
	if isFork, ok := meta["isBattleModeFork"].(bool); ok && isFork {
		return true
	}
	if spec, ok := meta["subagentSpec"]; ok && spec != nil {
		return true
	}
	if script, ok := meta["agentScript"]; ok && script != nil {
		return true
	}
	if depth, ok := meta["nestingDepth"].(float64); ok && depth > 0 {
		return true
	}
	if depth, ok := meta["nestingDepth"].(int); ok && depth > 0 {
		return true
	}

	return false
}

const deletedZombieGracePeriod = 10 * time.Second

// filterDeletedZombieSummaries removes in-memory zombie trajectories that upstream
// language_server failed to evict after a partial DeleteCascadeTrajectory (for example
// when desktop Antigravity deletes a conversation and hits "unlinkat brain/<id>: directory
// not empty" after already removing conversations/<id>.db and conversation_summaries.db).
//
// Safety invariants to prevent false positives in tests, non-default app_data_dir setups,
// or brand-new conversations:
//   - Only activates when ~/.gemini/antigravity/conversations exists and at least one
//     entry in summaries is backed by a .db/.pb file there (or the missing entry itself
//     still has a brain/<id> or annotations/<id>.pbtxt residue under ~/.gemini/antigravity).
//   - Never filters 0-step drafts, currently running sessions, or sessions modified within
//     deletedZombieGracePeriod.
var (
	diskConvIDsMu      sync.RWMutex
	diskConvIDsDir     string
	diskConvIDsModNano int64
	diskConvIDsAt      time.Time
	diskConvIDsMap     map[string]struct{}
)

func loadCachedDiskConvIDs(convDir string) (map[string]struct{}, bool) {
	dirFi, err := os.Stat(convDir)
	if err != nil || !dirFi.IsDir() {
		return nil, false
	}
	modNano := dirFi.ModTime().UnixNano()
	now := time.Now()

	diskConvIDsMu.RLock()
	if diskConvIDsMap != nil && diskConvIDsDir == convDir && diskConvIDsModNano == modNano && now.Sub(diskConvIDsAt) < 3*time.Second {
		m := diskConvIDsMap
		diskConvIDsMu.RUnlock()
		return m, true
	}
	diskConvIDsMu.RUnlock()

	entries, err := os.ReadDir(convDir)
	if err != nil {
		return nil, false
	}
	ids := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".db") {
			ids[strings.TrimSuffix(name, ".db")] = struct{}{}
		} else if strings.HasSuffix(name, ".pb") {
			ids[strings.TrimSuffix(name, ".pb")] = struct{}{}
		}
	}

	diskConvIDsMu.Lock()
	diskConvIDsDir = convDir
	diskConvIDsModNano = modNano
	diskConvIDsAt = now
	diskConvIDsMap = ids
	diskConvIDsMu.Unlock()
	return ids, true
}

func isCloudSummaryMap(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	v, _ := s["cloud"].(bool)
	return v
}

func isCloudSandboxHomeURI(raw string) bool {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	return u == "file:///home/antigravity" || u == "/home/antigravity"
}

func areAllCloudSandboxHomeURIs(uris []string) bool {
	if len(uris) == 0 {
		return true
	}
	for _, u := range uris {
		if strings.TrimSpace(u) == "" {
			continue
		}
		if !isCloudSandboxHomeURI(u) {
			return false
		}
	}
	return true
}

func invalidateCachedDiskConvIDs(convDir string) {
	diskConvIDsMu.Lock()
	if convDir == "" || diskConvIDsDir == convDir {
		diskConvIDsMap = nil
		diskConvIDsModNano = 0
		diskConvIDsAt = time.Time{}
	}
	diskConvIDsMu.Unlock()
}

func hasBackingConversationFileOnDisk(convDir, id string) bool {
	if convDir == "" || id == "" {
		return false
	}
	if fi, err := os.Stat(filepath.Join(convDir, id+".db")); err == nil && !fi.IsDir() {
		return true
	}
	if fi, err := os.Stat(filepath.Join(convDir, id+".pb")); err == nil && !fi.IsDir() {
		return true
	}
	return false
}

func (p *Proxy) filterDeletedZombieSummaries(summaries map[string]map[string]interface{}) []string {
	if len(summaries) == 0 {
		return nil
	}
	convDir := findExistingAntigravitySubPathInDirs(p.antigravityHomeCandidates(), "conversations")
	if convDir == "" {
		return nil
	}
	var protectedCloud map[string]map[string]interface{}
	if p != nil {
		for id, s := range summaries {
			if !isCloudSummaryMap(s) && p.IsCloudCascade(id) {
				if protectedCloud == nil {
					protectedCloud = make(map[string]map[string]interface{})
				}
				protectedCloud[id] = s
				delete(summaries, id)
			}
		}
	}
	removed := filterDeletedZombieSummariesForDir(summaries, convDir)
	for id, s := range protectedCloud {
		summaries[id] = s
	}
	return removed
}

func filterDeletedZombieSummaries(summaries map[string]map[string]interface{}) []string {
	return filterDeletedZombieSummariesForDir(summaries, resolveAntigravitySubPath("conversations"))
}

func filterDeletedZombieSummariesForDir(summaries map[string]map[string]interface{}, convDir string) []string {
	if len(summaries) == 0 {
		return nil
	}
	if convDir == "" {
		return nil
	}
	agDir := filepath.Dir(convDir)
	diskConvIDs, ok := loadCachedDiskConvIDs(convDir)
	if !ok {
		return nil
	}

	matchedOnDisk := false
	for id := range summaries {
		if _, ok := diskConvIDs[id]; ok {
			matchedOnDisk = true
			break
		}
	}

	now := time.Now()
	var removed []string
	diskCacheStale := false
	for id, s := range summaries {
		if isCloudSummaryMap(s) {
			continue
		}
		if _, ok := diskConvIDs[id]; ok {
			continue
		}
		if !cascadeIDRe.MatchString(id) || s == nil {
			continue
		}
		if summaryStepCount(s["stepCount"]) <= 0 {
			continue
		}
		if status, _ := s["status"].(string); status == "CASCADE_RUN_STATUS_RUNNING" {
			continue
		}

		tsStr, _ := s["lastModifiedTime"].(string)
		if tsStr == "" {
			tsStr, _ = s["createdTime"].(string)
		}
		if tsStr == "" {
			continue
		}
		ts, err := parseTime(tsStr)
		if err != nil || now.Sub(ts) < deletedZombieGracePeriod {
			continue
		}

		// Re-verify directly via os.Stat before evicting so a warm 3s directory-listing cache
		// (or coarse filesystem mtime granularity) can never false-evict a newly created session.
		if hasBackingConversationFileOnDisk(convDir, id) {
			diskCacheStale = true
			continue
		}

		if !matchedOnDisk {
			hasResidue := false
			if _, serr := os.Stat(filepath.Join(agDir, "brain", id)); serr == nil {
				hasResidue = true
			} else if _, serr := os.Stat(filepath.Join(agDir, "annotations", id+".pbtxt")); serr == nil {
				hasResidue = true
			}
			if !hasResidue {
				continue
			}
		}

		delete(summaries, id)
		removed = append(removed, id)
	}
	if diskCacheStale {
		invalidateCachedDiskConvIDs(convDir)
	}
	return removed
}

// isGrpcWebFramed checks if data matches gRPC-Web / Connect framed streaming format:
// A sequence of frames where each frame has [1 byte flag][4 bytes big-endian length][payload bytes].
func isGrpcWebFramed(data []byte) bool {
	if len(data) < 5 {
		return false
	}
	idx := 0
	for idx < len(data) {
		if idx+5 > len(data) {
			return false
		}
		flag := data[idx]
		// Valid gRPC-Web flags: 0x00 (data), 0x01 (compressed data), 0x80 (trailers)
		if flag != 0x00 && flag != 0x01 && flag != 0x80 {
			return false
		}
		rawLen := binary.BigEndian.Uint32(data[idx+1 : idx+5])
		if uint64(rawLen) > uint64(len(data)-idx-5) {
			return false
		}
		idx += 5 + int(rawLen)
	}
	return idx == len(data)
}

var (
	fileTypePrefixBytes      = []byte(`"FILE_TYPE_`)
	fileTypeDirSuffix        = []byte(`DIRECTORY"`)
	fileTypeFileSuffix       = []byte(`FILE"`)
	fileTypeSymlinkSuffix    = []byte(`SYMLINK"`)
	fileTypeUnspecifiedSuf   = []byte(`UNSPECIFIED"`)
)

// replaceFileTypeEnums replaces all four proto FILE_TYPE_* JSON enum strings with their
// numeric values in a single linear pass and at most one allocation.
func replaceFileTypeEnums(body []byte) []byte {
	idx := bytes.Index(body, fileTypePrefixBytes)
	if idx < 0 {
		return body
	}
	out := make([]byte, 0, len(body))
	pos := 0
	for {
		out = append(out, body[pos:pos+idx]...)
		start := pos + idx
		rest := body[start+len(fileTypePrefixBytes):]
		switch {
		case bytes.HasPrefix(rest, fileTypeDirSuffix):
			out = append(out, '2')
			pos = start + len(fileTypePrefixBytes) + len(fileTypeDirSuffix)
		case bytes.HasPrefix(rest, fileTypeFileSuffix):
			out = append(out, '1')
			pos = start + len(fileTypePrefixBytes) + len(fileTypeFileSuffix)
		case bytes.HasPrefix(rest, fileTypeSymlinkSuffix):
			out = append(out, '3')
			pos = start + len(fileTypePrefixBytes) + len(fileTypeSymlinkSuffix)
		case bytes.HasPrefix(rest, fileTypeUnspecifiedSuf):
			out = append(out, '0')
			pos = start + len(fileTypePrefixBytes) + len(fileTypeUnspecifiedSuf)
		default:
			out = append(out, fileTypePrefixBytes...)
			pos = start + len(fileTypePrefixBytes)
		}
		idx = bytes.Index(body[pos:], fileTypePrefixBytes)
		if idx < 0 {
			out = append(out, body[pos:]...)
			return out
		}
	}
}

// normalizeFileTypes transforms proto enum string values ("FILE_TYPE_DIRECTORY", etc.)
// into numeric enum values (2, 1, 3, 0) expected by the ConnectRPC client in main.js.
// It supports both raw JSON and gRPC-Web / Connect enveloped streams, adjusting
// the 4-byte big-endian frame lengths to prevent "protocol error: incomplete envelope".
func normalizeFileTypes(body []byte) []byte {
	if !bytes.Contains(body, []byte("FILE_TYPE_")) {
		return body
	}
	if !isGrpcWebFramed(body) {
		return replaceFileTypeEnums(body)
	}

	var out bytes.Buffer
	idx := 0
	for idx < len(body) {
		flag := body[idx]
		rawLen := binary.BigEndian.Uint32(body[idx+1 : idx+5])
		if uint64(rawLen) > uint64(len(body)-idx-5) {
			return body
		}
		msgLen := int(rawLen)
		payload := body[idx+5 : idx+5+msgLen]

		if flag == 0x00 || flag == 0x01 {
			normPayload := replaceFileTypeEnums(payload)
			out.WriteByte(flag)
			var lenBuf [4]byte
			binary.BigEndian.PutUint32(lenBuf[:], uint32(len(normPayload)))
			out.Write(lenBuf[:])
			out.Write(normPayload)
		} else {
			out.WriteByte(flag)
			var lenBuf [4]byte
			binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
			out.Write(lenBuf[:])
			out.Write(payload)
		}
		idx += 5 + msgLen
	}
	return out.Bytes()
}

// isReadOnlyRPC reports whether an RPC path is a read-only query that cannot mutate the cascade list.
func isReadOnlyRPC(path string) bool {
	name := path[strings.LastIndex(path, "/")+1:]
	for _, prefix := range [...]string{
		"Get", "List", "Read", "Search", "Stat", "Find", "Retrieve",
		"Check", "Query", "Stream", "JetboxSubscribe",
	} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return name == "LoadTrajectory"
}

// handleSearchConversations handles SearchConversations RPC with instant FTS5 SQLite query.
func (p *Proxy) handleSearchConversations(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	const maxSearchReqBytes = 64 * 1024
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxSearchReqBytes+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(bodyBytes) > maxSearchReqBytes {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	var req struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	_ = json.Unmarshal(bodyBytes, &req)

	query := strings.TrimSpace(req.Query)
	if query != "" {
		// Fast Path: Try local FTS5 SQLite query first (<10ms)
		if results, err := SearchConversationsFTS5ForDB(r.Context(), p.getAntigravityDBPath(), query, req.Limit); err == nil && len(results) > 0 {
			enrichSearchResultsWithSideQuestions(results)
			respBytes, _ := json.Marshal(ConversationSearchResponse{Results: results})
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Gateway-Search", "FTS5")
			w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
			w.WriteHeader(http.StatusOK)
			w.Write(respBytes)
			return
		}
	}

	// Fallback to upstream if available
	if rp != nil {
		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		fwdReq.URL.RawPath = ""
		fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		rec := newBufferedResponseWriter()
		defer rec.release()
		rp.ServeHTTP(rec, fwdReq)
		if !rec.wroteHeader {
			writeJSONError(w, "Upstream search failed", http.StatusBadGateway)
			return
		}
		body := rec.body.Bytes()
		if rec.statusCode == http.StatusOK && len(body) > 2 {
			var parsed ConversationSearchResponse
			if json.Unmarshal(body, &parsed) == nil && len(parsed.Results) > 0 {
				enrichSearchResultsWithSideQuestions(parsed.Results)
				if patched, err := json.Marshal(parsed); err == nil {
					body = patched
				}
			}
		}
		for k, vals := range rec.header {
			if strings.EqualFold(k, "Content-Length") {
				continue
			}
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(rec.statusCode)
		_, _ = w.Write(body)
		return
	}

	// If upstream not available and FTS5 returned empty, return empty results
	respBytes, _ := json.Marshal(ConversationSearchResponse{Results: []ConversationSearchResult{}})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(respBytes)
}

// enrichSearchResultsWithSideQuestions attaches side-question parentage metadata so clients
// selecting a /btw search hit can open both the parent conversation and its side-question directly.
func enrichSearchResultsWithSideQuestions(results []ConversationSearchResult) {
	if len(results) == 0 {
		return
	}
	btwSnap := defaultBtwTracker.snapshotAll()
	for i := range results {
		cid := strings.TrimSpace(results[i].CascadeID)
		if cid == "" {
			continue
		}
		if entry, ok := btwSnap[cid]; ok {
			results[i].IsSideQuestion = true
			if entry.ParentCascadeID != "" {
				results[i].ParentConversationID = entry.ParentCascadeID
			}
			if results[i].Title == "" {
				results[i].Title = strings.TrimSpace(firstNonEmpty(entry.Title, entry.Question))
			}
			continue
		}
		hierarchyMu.RLock()
		hm, hasHierarchy := hierarchyCache[cid]
		hierarchyMu.RUnlock()
		if hasHierarchy && hm.parentID != "" {
			if isSideQuestionTrajectoryMap(map[string]interface{}{}, cid) {
				results[i].IsSideQuestion = true
				results[i].ParentConversationID = hm.parentID
			}
		}
	}
}
