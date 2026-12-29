package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

func isTerminalRPCPath(reqPath string) bool {
	return strings.HasSuffix(reqPath, "/ListTerminals") ||
		strings.HasSuffix(reqPath, "/CreateTerminal") ||
		strings.HasSuffix(reqPath, "/SendTerminalInput") ||
		strings.HasSuffix(reqPath, "/CloseTerminal") ||
		strings.HasSuffix(reqPath, "/StreamTerminalOutput") ||
		strings.HasSuffix(reqPath, "/StreamTerminalShellCommand") ||
		strings.HasSuffix(reqPath, "/ValidateTerminalSetupScript")
}

const maxJSONDuplicateKeyDepth = 64

// jsonHasDuplicateOrInvalidKeys reports whether data is malformed JSON, contains trailing tokens,
// exceeds maxJSONDuplicateKeyDepth nesting, or defines duplicate keys in any JSON object.
// Security-sensitive policy checks fail closed when this returns true so duplicate-key smuggling
// (e.g. {"permissionPreset":"TURBO","permissionPreset":"DEFAULT"}) cannot evade Go's last-key-wins map unmarshaling.
func jsonHasDuplicateOrInvalidKeys(data []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	if !validateJSONValueNoDupKeys(dec, 0) {
		return true
	}
	if _, err := dec.Token(); err != io.EOF {
		return true
	}
	return false
}

func validateJSONValueNoDupKeys(dec *json.Decoder, depth int) bool {
	if depth > maxJSONDuplicateKeyDepth {
		return false
	}
	tok, err := dec.Token()
	if err != nil {
		return false
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return true
	}
	switch delim {
	case '{':
		seen := make(map[string]struct{})
		for dec.More() {
			kTok, err := dec.Token()
			if err != nil {
				return false
			}
			key, ok := kTok.(string)
			if !ok {
				return false
			}
			if _, dup := seen[key]; dup {
				return false
			}
			seen[key] = struct{}{}
			if !validateJSONValueNoDupKeys(dec, depth+1) {
				return false
			}
		}
		endTok, err := dec.Token()
		return err == nil && endTok == json.Delim('}')
	case '[':
		for dec.More() {
			if !validateJSONValueNoDupKeys(dec, depth+1) {
				return false
			}
		}
		endTok, err := dec.Token()
		return err == nil && endTok == json.Delim(']')
	default:
		return false
	}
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
	if jsonHasDuplicateOrInvalidKeys(body) {
		return true
	}
	var root map[string]interface{}
	if err := json.Unmarshal(body, &root); err != nil || root == nil {
		// Fail closed on non-JSON (e.g. binary protobuf) or non-object JSON when MGY_DISABLE_TURBO=1.
		return true
	}
	if permissionObjectRequestsTurbo(root) {
		return true
	}
	for _, key := range []string{"settings", "permissionSettings", "permission_settings", "userSettings", "user_settings"} {
		rawSettings, exists := root[key]
		if !exists || rawSettings == nil {
			continue
		}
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

func extractJetboxWriteStateUserSettingsList(body []byte) ([]map[string]interface{}, bool) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, true
	}
	if jsonHasDuplicateOrInvalidKeys(body) {
		return nil, false
	}
	var root map[string]interface{}
	if err := json.Unmarshal(body, &root); err != nil || root == nil {
		return nil, false
	}
	var list []map[string]interface{}
	for _, cfgKey := range []string{"userConfig", "user_config"} {
		rawCfg, exists := root[cfgKey]
		if !exists || rawCfg == nil {
			continue
		}
		cfgMap, ok := rawCfg.(map[string]interface{})
		if !ok {
			return nil, false
		}
		for _, usKey := range []string{"userSettings", "user_settings"} {
			rawUS, ok := cfgMap[usKey]
			if !ok || rawUS == nil {
				continue
			}
			usMap, ok := rawUS.(map[string]interface{})
			if !ok {
				return nil, false
			}
			list = append(list, usMap)
		}
	}
	return list, true
}

func jetboxWriteStateRequestsTurbo(body []byte) bool {
	list, ok := extractJetboxWriteStateUserSettingsList(body)
	if !ok {
		return true
	}
	for _, usMap := range list {
		if permissionObjectRequestsTurbo(usMap) {
			return true
		}
	}
	return false
}

func jetboxWriteStateTouchesPermissions(body []byte) bool {
	list, ok := extractJetboxWriteStateUserSettingsList(body)
	if !ok || len(list) == 0 {
		return false
	}
	for _, usMap := range list {
		for _, k := range []string{
			"permissionPreset", "permission_preset",
			"autoExecutionPolicy", "auto_execution_policy",
			"nonWorkspaceFileAccessPolicy", "non_workspace_file_access_policy",
			"enableTerminalSandbox", "enable_terminal_sandbox",
		} {
			if _, exists := usMap[k]; exists {
				return true
			}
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
	if strings.HasSuffix(reqPath, "/UpdatePermissionSettings") || strings.HasSuffix(reqPath, "/SetUserSettings") {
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
	if config.GetDisableTurbo() && r.Method != http.MethodPost &&
		(strings.HasSuffix(reqPath, "/JetboxWriteState") ||
			strings.HasSuffix(reqPath, "/UpdateConversationAnnotations") ||
			strings.HasSuffix(reqPath, "/SetCascadeTrajectoryMetadata")) {
		writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
		return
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
	if strings.HasSuffix(reqPath, "/GetAllSkills") && r.Method == http.MethodPost {
		p.handleGetAllSkillsProxy(w, r, rp, reqPath, port, token)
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
	if strings.HasSuffix(reqPath, "/SetProjectArchived") && r.Method == http.MethodPost {
		p.handleSetProjectArchivedRPC(w, r, rp, reqPath)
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

	diskFPBefore := currentGeminiConfigDiskFP()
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
		parsedArch := parseReadProjectsArchivedMap(respBytes)
		now := time.Now()
		p.projectsCacheMu.Lock()
		p.lastReadProjectsResp = make([]byte, len(respBytes))
		copy(p.lastReadProjectsResp, respBytes)
		p.lastReadProjectsAt = now
		p.lastReadProjectsDiskFP = diskFPBefore
		p.lastReadProjectsArchived = parsedArch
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

// handleSetProjectArchivedRPC intercepts direct upstream LanguageServerService/SetProjectArchived
// RPCs (e.g. from Desktop Web) so project archive state and trajectory caches stay immediately in sync.
func (p *Proxy) handleSetProjectArchivedRPC(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 16*1024)
	if err != nil {
		writeJSONError(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var req struct {
		ID       string `json:"id"`
		Archived bool   `json:"archived"`
	}
	_ = json.Unmarshal(bodyBytes, &req)

	rec := newBufferedResponseWriter()
	defer rec.release()

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.URL.RawPath = ""
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	fwdReq.ContentLength = int64(len(bodyBytes))
	fwdReq.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))

	rp.ServeHTTP(rec, fwdReq)

	if rec.wroteHeader && rec.statusCode == http.StatusOK {
		if pid := strings.TrimSpace(req.ID); pid != "" && pid != "outside-of-project" {
			p.recordProjectArchiveOverride(pid, req.Archived)
		}
		p.invalidateProjectsCache()
		p.invalidateAllTrajectories()
	}

	if !rec.wroteHeader {
		writeJSONError(w, "Upstream SetProjectArchived failed", http.StatusBadGateway)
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
	lang := responseWriterUILang(w)
	if lang == "" {
		lang = i18n.GetLang()
	}
	if code, localized, ok := lookupProxyAPIError(lang, msg); ok {
		writeCodedJSONError(w, status, code, localized)
		return
	}
	if lang != "" {
		msg = LocalizeAPITextForLang(lang, msg)
	}
	body, _ := json.Marshal(map[string]string{"error": msg})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(body)
}

// writeCodedJSONError writes a backwards-compatible JSON error response {"code": code, "error": msg}
// so shipped clients continue rendering .error while newer clients can branch on .code.
func writeCodedJSONError(w http.ResponseWriter, status int, code, msg string) {
	payload := map[string]string{"error": msg}
	if code != "" {
		payload["code"] = code
		if strings.TrimSpace(w.Header().Get(HeaderMgyError)) == "" {
			w.Header().Set(HeaderMgyError, code)
		}
	}
	body, _ := json.Marshal(payload)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// writeAPIError writes a localized 20-language JSON error response with a stable machine code.
func writeAPIError(w http.ResponseWriter, r *http.Request, status int, code, key string, kv ...any) {
	uiLang := resolveRequestUILang(r)
	var msg string
	if len(kv) > 0 {
		msg = i18n.CatKVFor(uiLang, key, kv...)
	} else {
		msg = i18n.CatFor(uiLang, key)
	}
	writeCodedJSONError(w, status, code, msg)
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
			results = p.filterHiddenSearchResults(r.Context(), results)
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
				parsed.Results = p.filterHiddenSearchResults(r.Context(), parsed.Results)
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
