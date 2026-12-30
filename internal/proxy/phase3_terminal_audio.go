package proxy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"

	"github.com/gorilla/websocket"
)

var (
	safeNarrationVoiceRe      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _().-]{0,63}$`)
	safeBrowserWhitelistHostRe = regexp.MustCompile(`^(\*\.)?[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:\d{1,5})?$`)
	narrationSaySem           = make(chan struct{}, 2)
)

const (
	maxBrowserWhitelistEntryLen = 512
	maxBrowserWhitelistEntries  = 256
	maxLocalNarrationAudioBytes = 16 << 20
)

func buildConnectFrame(payload interface{}) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	frame := make([]byte, 5+len(raw))
	frame[0] = 0
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(raw)))
	copy(frame[5:], raw)
	return frame, nil
}

// HandleTerminals handles listing, creating, sending input to, closing, and streaming interactive terminals.
func (p *Proxy) HandleTerminals(w http.ResponseWriter, r *http.Request) {
	if config.GetDisableTerminal() {
		writeJSONError(w, "terminal access disabled by host policy", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	switch r.URL.Path {
	case "/gateway/terminals":
		body, status, err := p.callUpstreamRPC(ctx, "ListTerminals", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	case "/gateway/terminal/create":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req map[string]interface{}
		_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
		if req == nil {
			req = map[string]interface{}{}
		}
		body, status, err := p.callUpstreamRPC(ctx, "CreateTerminal", req)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	case "/gateway/terminal/input":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			TerminalID     string `json:"terminalId"`
			Input          string `json:"input"`
			ConversationID string `json:"conversationId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, "无效的请求体")
			return
		}
		if req.TerminalID == "" {
			writeRPCError(w, http.StatusBadRequest, "缺少 terminalId")
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "SendTerminalInput", map[string]interface{}{
			"terminalId":     req.TerminalID,
			"input":          req.Input,
			"conversationId": req.ConversationID,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	case "/gateway/terminal/close":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			TerminalID string `json:"terminalId"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
		body, status, err := p.callUpstreamRPC(ctx, "CloseTerminal", map[string]interface{}{
			"terminalId": req.TerminalID,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

// HandleTerminalStream bridges StreamTerminalOutput Connect frames onto a WebSocket connection.
func (p *Proxy) HandleTerminalStream(w http.ResponseWriter, r *http.Request) {
	if config.GetDisableTerminal() {
		writeJSONError(w, "terminal access disabled by host policy", http.StatusForbidden)
		return
	}
	terminalID := strings.TrimSpace(r.URL.Query().Get("terminalId"))
	if terminalID == "" {
		http.Error(w, "Missing terminalId", http.StatusBadRequest)
		return
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		http.Error(w, "No upstream", http.StatusServiceUnavailable)
		return
	}

	deviceID := p.resolveDeviceID(r)
	sanitizeWebSocketHeaders(r)
	conn, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	untrack := p.trackWSConnForDevice(conn, deviceID)
	defer untrack()
	defer conn.Close()
	if deviceID != "" && !p.isDeviceValid(deviceID) {
		return
	}

	conn.SetReadLimit(1 << 20)
	_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		return nil
	})

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	doneCh := make(chan struct{})
	defer close(doneCh)

	// Drain client control/close frames so disconnecting clients cancel the upstream HTTP/2 stream immediately.
	safeGo("terminalWS.readPump", func() {
		defer cancel()
		for {
			if _, _, readErr := conn.ReadMessage(); readErr != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		}
	})

	var writeMu sync.Mutex
	writeJSONMsg := func(v interface{}) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteJSON(v)
	}
	writeRawMsg := func(msgType int, payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(msgType, payload)
	}

	safeGo("terminalWS.ping", func() {
		pingTicker := time.NewTicker(20 * time.Second)
		defer pingTicker.Stop()
		for {
			select {
			case <-doneCh:
				return
			case <-ctx.Done():
				return
			case <-pingTicker.C:
				if err := writeRawMsg(websocket.PingMessage, nil); err != nil {
					cancel()
					return
				}
			}
		}
	})

	frame, _ := buildConnectFrame(map[string]interface{}{
		"terminalId": terminalID,
	})
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/StreamTerminalOutput")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(frame))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.streamingHTTPClient().Do(req)
	if err != nil {
		_ = writeJSONMsg(map[string]interface{}{"type": "error", "error": err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		drainResponseBody(resp.Body)
		_ = writeJSONMsg(map[string]interface{}{
			"type":  "error",
			"error": extractConnectErrorMessage(errBody, fmt.Sprintf("upstream HTTP %d", resp.StatusCode)),
		})
		return
	}

	lastTitle := ""
	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			break
		}
		if flag == 2 {
			endMsg := map[string]interface{}{"type": "end"}
			if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && json.Valid(trimmed) {
				endMsg["raw"] = json.RawMessage(trimmed)
			}
			_ = writeJSONMsg(endMsg)
			break
		}
		if err := writeRawMsg(websocket.TextMessage, body); err != nil {
			cancel()
			break
		}
		// Antigravity 2.39.0: forward live dynamic terminal titles (explicit field or OSC 0/2 sequence).
		if title := extractTerminalStreamTitle(body); title != "" && title != lastTitle {
			lastTitle = title
			_ = writeJSONMsg(map[string]interface{}{"type": "title", "title": title})
		}
	}
}

// HandleSendStepsToBackground sends running steps to background via SendStepsToBackground.
func (p *Proxy) HandleSendStepsToBackground(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID   string `json:"cascadeId"`
		StepIndices []int  `json:"stepIndices"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	if known, present := p.hasUpstreamLSRPC("SendStepsToBackground"); known && !present {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":          false,
			"unsupported": true,
			"message":     "SendStepsToBackground is not supported by this Antigravity version (removed in 2.38.0)",
		})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	body, status, err := p.callUpstreamRPC(ctx, "SendStepsToBackground", map[string]interface{}{
		"cascadeId":   req.CascadeID,
		"stepIndices": req.StepIndices,
	})
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if status != http.StatusOK {
		msg := strings.TrimSpace(string(body))
		lower := strings.ToLower(msg)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":          false,
			"unsupported": status == http.StatusNotFound || status == http.StatusNotImplemented || strings.Contains(lower, "deprecated") || strings.Contains(lower, "unimplemented"),
			"message":     msg,
		})
		return
	}
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
}

// HandleSubagentMessage forwards a direct mid-run message to an active subagent via SendAgentMessage.
func (p *Proxy) HandleSubagentMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Recipient    string `json:"recipient"`
		CascadeID    string `json:"cascadeId"`
		Content      string `json:"content"`
		SenderID     string `json:"senderId"`
		DisplayTitle string `json:"displayTitle"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	recipient := firstNonEmpty(req.Recipient, req.CascadeID)
	if recipient == "" || strings.TrimSpace(req.Content) == "" {
		writeRPCError(w, http.StatusBadRequest, "缺少 recipient 或 content")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	body, status, err := p.callUpstreamRPC(ctx, "SendAgentMessage", map[string]interface{}{
		"recipient":    recipient,
		"content":      req.Content,
		"senderId":     firstNonEmpty(req.SenderID, "user"),
		"displayTitle": req.DisplayTitle,
	})
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, strings.TrimSpace(string(body)))
		return
	}
	p.notifyStreamTouch(recipient)
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
}

// HandleBrowserSubagent exposes live browser subagent URL, latest screenshot URI, and whitelist/skip actions.
func (p *Proxy) HandleBrowserSubagent(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/gateway/subagent/browser":
		cid := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		if cid == "" {
			cid = strings.TrimSpace(r.URL.Query().Get("conversationId"))
		}
		port, token := p.ActiveUpstream()
		if port <= 0 {
			writeRPCError(w, http.StatusServiceUnavailable, "no upstream")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		var urlStr, pageTitle, screenshotURI, screenshotB64 string
		if cid != "" {
			if raw, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, cid, port, token, 500*time.Millisecond); err == nil && raw != nil {
				for i := len(raw.Trajectory.Steps) - 1; i >= 0; i-- {
					s := raw.Trajectory.Steps[i]
					if s.CaptureBrowserScreenshot != nil {
						screenshotURI = firstNonEmpty(screenshotURI, s.CaptureBrowserScreenshot.ScreenshotURI)
						screenshotB64 = firstNonEmpty(screenshotB64, s.CaptureBrowserScreenshot.ImageBase64)
						urlStr = firstNonEmpty(urlStr, s.CaptureBrowserScreenshot.URL)
						pageTitle = firstNonEmpty(pageTitle, s.CaptureBrowserScreenshot.PageTitle)
						break
					}
					if args := extractStepToolArgsJSON(s); args != "" {
						var parsed struct {
							URL           string `json:"url"`
							UrlUpper      string `json:"Url"`
							ScreenshotURI string `json:"screenshotUri"`
						}
						if json.Unmarshal([]byte(args), &parsed) == nil {
							urlStr = firstNonEmpty(urlStr, parsed.URL, parsed.UrlUpper)
							screenshotURI = firstNonEmpty(screenshotURI, parsed.ScreenshotURI)
						}
					}
				}
			}
		}

		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":            true,
			"cascadeId":     cid,
			"url":           urlStr,
			"pageTitle":     pageTitle,
			"screenshotUri": screenshotURI,
			"imageBase64":   screenshotB64,
		})
	case "/gateway/subagent/browser/skip":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			CascadeID string `json:"cascadeId"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		body, status, err := p.callUpstreamRPC(ctx, "SkipBrowserSubagent", map[string]interface{}{
			"cascadeId": req.CascadeID,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	case "/gateway/subagent/browser/whitelist":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			URL string `json:"url"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
		targetURL, valErr := validateBrowserWhitelistEntry(req.URL)
		if valErr != nil {
			writeRPCError(w, http.StatusBadRequest, valErr.Error())
			return
		}
		// Antigravity 2.35.0 removed AddToBrowserWhitelist RPC; persist directly to ~/.gemini/config/config.json.
		if err := appendLocalBrowserWhitelist(targetURL); err != nil {
			writeRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":     true,
			"url":    targetURL,
			"remote": false,
		})
	default:
		http.NotFound(w, r)
	}
}

func validateBrowserWhitelistEntry(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("缺少 url")
	}
	if len(s) > maxBrowserWhitelistEntryLen {
		return "", fmt.Errorf("url 过长")
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= 0x20 || s[i] == 0x7f {
			return "", fmt.Errorf("url 包含非法控制字符或空白")
		}
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return "", fmt.Errorf("无效的 url")
		}
		scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
		if scheme != "http" && scheme != "https" {
			return "", fmt.Errorf("仅支持 http/https URL")
		}
		if u.User != nil {
			return "", fmt.Errorf("url 不允许包含凭据")
		}
		host := strings.TrimSpace(u.Hostname())
		if host == "" || host == "*" || strings.Contains(host, "..") {
			return "", fmt.Errorf("无效的主机名")
		}
		return s, nil
	}
	if strings.Contains(s, "..") || !safeBrowserWhitelistHostRe.MatchString(s) {
		return "", fmt.Errorf("无效的域名或 URL 格式")
	}
	if idx := strings.LastIndexByte(s, ':'); idx >= 0 {
		portNum, err := strconv.Atoi(s[idx+1:])
		if err != nil || portNum <= 0 || portNum > 65535 {
			return "", fmt.Errorf("无效的端口号")
		}
	}
	return s, nil
}

func appendLocalBrowserWhitelist(targetURL string) error {
	return mutateLocalGeminiConfig(true, func(doc map[string]interface{}) (bool, error) {
		us, _ := doc["userSettings"].(map[string]interface{})
		if us == nil {
			us = make(map[string]interface{})
		}
		existing, _ := us["browserUrlAllowlist"].([]interface{})
		for _, it := range existing {
			if s, ok := it.(string); ok && s == targetURL {
				return false, nil
			}
		}
		if len(existing) >= maxBrowserWhitelistEntries {
			return false, fmt.Errorf("browserUrlAllowlist 已达上限 (%d)", maxBrowserWhitelistEntries)
		}
		us["browserUrlAllowlist"] = append(existing, targetURL)
		doc["userSettings"] = us
		return true, nil
	})
}

func (p *Proxy) openNativeDictationStream(
	ctx context.Context,
	port int,
	token, cascadeID, mimeType string,
	langCodes []string,
) (*http.Response, error) {
	payload := map[string]interface{}{
		"cascadeId":  cascadeID,
		"mimeType":   mimeType,
		"continuous": true,
	}
	if len(langCodes) > 0 {
		payload["languageCodes"] = langCodes
		payload["languageCodesExplicit"] = true
	}
	frame, err := buildConnectFrame(payload)
	if err != nil {
		return nil, err
	}
	streamURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/StreamAudioTranscription")
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, streamURL, bytes.NewReader(frame))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/connect+json")
	httpReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		httpReq.Header.Set("x-codeium-csrf-token", token)
	}
	return p.streamingHTTPClient().Do(httpReq)
}

func isUpstreamDictationLanguageFieldRejection(status int, errMsg string) bool {
	if status != http.StatusBadRequest && !strings.Contains(strings.ToLower(errMsg), "invalid_argument") {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(errMsg))
	if lower == "" {
		return false
	}
	if strings.Contains(lower, "unknown field") || strings.Contains(lower, "unknown name") {
		return strings.Contains(lower, "languagecodes") || strings.Contains(lower, "language_codes")
	}
	return false
}

// HandleAudioDictate bridges browser/mobile PCM16 audio chunks either to a user-configured
// OpenAI-compatible /v1/audio/transcriptions backend (e.g. local SenseVoice / Whisper) or
// to Antigravity native StreamAudioTranscription -> SendAudioChunk -> EndAudioSession.
func (p *Proxy) HandleAudioDictate(w http.ResponseWriter, r *http.Request) {
	dictCfg := p.activeCustomDictationConfig()
	var port int
	var token string
	if !dictCfg.Configured {
		port, token, _ = p.ensureActiveUpstream(r.Context())
		if port <= 0 {
			http.Error(w, "No upstream", http.StatusServiceUnavailable)
			return
		}
	}

	deviceID := p.resolveDeviceID(r)
	sanitizeWebSocketHeaders(r)
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	untrack := p.trackWSConnForDevice(conn, deviceID)
	defer untrack()
	defer conn.Close()
	if deviceID != "" && !p.isDeviceValid(deviceID) {
		return
	}
	conn.SetReadLimit(1 << 20)
	_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		return nil
	})

	var writeMu sync.Mutex
	writeJSONMsg := func(v interface{}) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteJSON(v)
	}
	writeTextMsg := func(payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(websocket.TextMessage, payload)
	}
	writeRawMsg := func(msgType int, payload []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(msgType, payload)
	}

	cascadeID := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
	mimeType := firstNonEmpty(r.URL.Query().Get("mimeType"), "audio/pcm;rate=16000")
	supportsReplace := r.URL.Query().Get("supportsReplace") == "1"
	uiLang := resolveRequestUILang(r)
	if dictCfg.Configured {
		p.handleCustomSTTDictate(r, conn, writeJSONMsg, writeRawMsg, cascadeID, mimeType, uiLang, dictCfg)
		return
	}
	nativeRefineActive := supportsReplace && dictCfg.Refine.Enabled && dictCfg.Refine.Ready
	nativeLangCodes, nativeLangSource := resolveNativeDictationLanguageCodes(dictCfg.Language)
	log.Printf("[Dictate] 🎙️ 原生流式听写开始 (cascadeId=%s, mime=%s, langs=%v, langSource=%s, refine=%v)",
		cascadeID, mimeType, nativeLangCodes, nativeLangSource, nativeRefineActive)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	pingStop := make(chan struct{})
	defer close(pingStop)
	safeGo("dictateWS.ping", func() {
		pingTicker := time.NewTicker(20 * time.Second)
		defer pingTicker.Stop()
		for {
			select {
			case <-pingStop:
				return
			case <-ctx.Done():
				return
			case <-pingTicker.C:
				if err := writeRawMsg(websocket.PingMessage, nil); err != nil {
					cancel()
					_ = conn.Close()
					return
				}
			}
		}
	})

	resp, err := p.openNativeDictationStream(ctx, port, token, cascadeID, mimeType, nativeLangCodes)
	if err != nil {
		log.Printf("[Dictate] ❌ 请求上游 StreamAudioTranscription 失败: %v", err)
		p.triggerBackgroundRescanOnUpstreamError(port)
		friendlyMsg, errCode := classifyDictationError(uiLang, err.Error())
		payload := map[string]interface{}{"type": "error", "error": friendlyMsg}
		if errCode != "" {
			payload["code"] = errCode
		}
		_ = writeJSONMsg(payload)
		return
	}
	usedLangHints := len(nativeLangCodes) > 0
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		drainResponseBody(resp.Body)
		_ = resp.Body.Close()
		msg := extractConnectErrorMessage(errBody, fmt.Sprintf("upstream HTTP %d", resp.StatusCode))
		if usedLangHints && isUpstreamDictationLanguageFieldRejection(resp.StatusCode, msg) {
			log.Printf("[Dictate] ⚠️ 上游版本不识别 languageCodes/languageCodesExplicit (%s)，自动回退默认语言模式重试", msg)
			usedLangHints = false
			resp, err = p.openNativeDictationStream(ctx, port, token, cascadeID, mimeType, nil)
			if err != nil {
				log.Printf("[Dictate] ❌ 回退重试 StreamAudioTranscription 失败: %v", err)
				p.triggerBackgroundRescanOnUpstreamError(port)
				friendlyMsg, errCode := classifyDictationError(uiLang, err.Error())
				payload := map[string]interface{}{"type": "error", "error": friendlyMsg}
				if errCode != "" {
					payload["code"] = errCode
				}
				_ = writeJSONMsg(payload)
				return
			}
		} else {
			log.Printf("[Dictate] ❌ 上游 StreamAudioTranscription 返回 HTTP %d: %s", resp.StatusCode, msg)
			friendlyMsg, errCode := classifyDictationError(uiLang, msg)
			payload := map[string]interface{}{"type": "error", "error": friendlyMsg}
			if errCode != "" {
				payload["code"] = errCode
			}
			_ = writeJSONMsg(payload)
			return
		}
	}
	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		drainResponseBody(resp.Body)
		_ = resp.Body.Close()
		msg := extractConnectErrorMessage(errBody, fmt.Sprintf("upstream HTTP %d", resp.StatusCode))
		log.Printf("[Dictate] ❌ 上游 StreamAudioTranscription 返回 HTTP %d: %s", resp.StatusCode, msg)
		friendlyMsg, errCode := classifyDictationError(uiLang, msg)
		payload := map[string]interface{}{"type": "error", "error": friendlyMsg}
		if errCode != "" {
			payload["code"] = errCode
		}
		_ = writeJSONMsg(payload)
		return
	}

	sessionCh := make(chan string, 1)
	doneCh := make(chan struct{})
	activeResp := resp
	safeGo("dictateWS.upstreamReader", func() {
		defer close(doneCh)
		defer func() {
			if activeResp != nil && activeResp.Body != nil {
				_ = activeResp.Body.Close()
			}
		}()
		gotComplete := false
		var streamErr error
		defer func() {
			if !gotComplete && ctx.Err() == nil {
				errMsg := LocalizeAPITextForLang(uiLang, "上游听写流已断开")
				errCode := ""
				if streamErr != nil && streamErr != io.EOF {
					errMsg, errCode = classifyDictationError(uiLang, streamErr.Error())
				}
				payload := map[string]interface{}{"type": "error", "error": errMsg}
				if errCode != "" {
					payload["code"] = errCode
				}
				_ = writeJSONMsg(payload)
			}
			cancel()
			// Unblock main loop's conn.ReadMessage() immediately so client doesn't hang up to 70s.
			_ = conn.SetReadDeadline(time.Now())
		}()
		sentSession := false
		var committedNative, lastInterimNative string
		for {
			flag, body, readErr := readConnectEnvelope(activeResp.Body)
			if readErr != nil {
				streamErr = readErr
				break
			}
			if flag == 2 {
				var endStream struct {
					Error *struct {
						Code    string `json:"code"`
						Message string `json:"message"`
					} `json:"error"`
				}
				if json.Unmarshal(body, &endStream) == nil && endStream.Error != nil && (endStream.Error.Code != "" || endStream.Error.Message != "") {
					var rawErr string
					switch {
					case endStream.Error.Code != "" && endStream.Error.Message != "":
						rawErr = strings.TrimSpace(endStream.Error.Code + ": " + endStream.Error.Message)
					case endStream.Error.Message != "":
						rawErr = strings.TrimSpace(endStream.Error.Message)
					default:
						rawErr = strings.TrimSpace(endStream.Error.Code)
					}
					if !sentSession && usedLangHints && isUpstreamDictationLanguageFieldRejection(http.StatusBadRequest, rawErr) {
						log.Printf("[Dictate] ⚠️ 上游听写流不识别 languageCodes/languageCodesExplicit (%s)，自动回退默认语言模式重试", rawErr)
						usedLangHints = false
						_ = activeResp.Body.Close()
						activeResp = nil
						retryResp, retryErr := p.openNativeDictationStream(ctx, port, token, cascadeID, mimeType, nil)
						if retryErr != nil {
							streamErr = retryErr
							break
						}
						if retryResp.StatusCode != http.StatusOK {
							errBody, _ := io.ReadAll(io.LimitReader(retryResp.Body, 4096))
							drainResponseBody(retryResp.Body)
							_ = retryResp.Body.Close()
							retryMsg := extractConnectErrorMessage(errBody, fmt.Sprintf("upstream HTTP %d", retryResp.StatusCode))
							gotComplete = true
							friendlyMsg, errCode := classifyDictationError(uiLang, retryMsg)
							payload := map[string]interface{}{"type": "error", "error": friendlyMsg}
							if errCode != "" {
								payload["code"] = errCode
							}
							_ = writeJSONMsg(payload)
							break
						}
						activeResp = retryResp
						continue
					}
					gotComplete = true
					log.Printf("[Dictate] ❌ 上游听写流返回错误 (sessionReady=%v): %s", sentSession, rawErr)
					friendlyMsg, errCode := classifyDictationError(uiLang, rawErr)
					payload := map[string]interface{}{"type": "error", "error": friendlyMsg}
					if errCode != "" {
						payload["code"] = errCode
					}
					_ = writeJSONMsg(payload)
				} else {
					gotComplete = true
					if nativeRefineActive {
						fullRaw := joinDictationSegments(committedNative, lastInterimNative)
						if fullRaw != "" {
							refined := p.refineDictationTranscript(ctx, dictCfg, fullRaw, r.Host, uiLang)
							if refined != "" && refined != fullRaw {
								_ = writeJSONMsg(map[string]interface{}{
									"text":       refined,
									"transcript": refined,
									"isFinal":    true,
									"replace":    true,
									"refined":    true,
									"transcription": map[string]interface{}{
										"text":    refined,
										"isFinal": true,
										"replace": true,
									},
								})
							}
						}
					}
					_ = writeJSONMsg(map[string]interface{}{"type": "complete"})
				}
				break
			}
			var msg map[string]interface{}
			if json.Unmarshal(body, &msg) == nil {
				if ready, ok := msg["ready"].(map[string]interface{}); ok {
					if sid, ok := ready["sessionId"].(string); ok && sid != "" && !sentSession {
						sentSession = true
						sessionCh <- sid
						log.Printf("[Dictate] ⚡ 上游听写会话建立: %s", sid)
					}
				}
				if sid, ok := msg["sessionId"].(string); ok && sid != "" && !sentSession {
					sentSession = true
					sessionCh <- sid
					log.Printf("[Dictate] ⚡ 上游听写会话建立: %s", sid)
				}
				// 关键协议归一化：上游返回格式为 {"transcription":{"text":"...","isFinal":...}}
				// 解包并在顶层注入 text, transcript, isFinal，兼容所有端（iOS、Android、Web）
				if tr, ok := msg["transcription"].(map[string]interface{}); ok {
					if txt, ok := tr["text"].(string); ok {
						msg["text"] = txt
						msg["transcript"] = txt
						msg["isFinal"] = tr["isFinal"]
						if norm, err := json.Marshal(msg); err == nil {
							body = norm
						}
						isFinal, _ := tr["isFinal"].(bool)
						if isFinal {
							committedNative = joinDictationSegments(committedNative, txt)
							lastInterimNative = ""
						} else if strings.TrimSpace(txt) != "" {
							lastInterimNative = strings.TrimSpace(txt)
						}
						slog.Debug("[Dictate] transcription chunk", "runes", len([]rune(txt)), "isFinal", isFinal)
					}
				}
			}
			if err := writeTextMsg(body); err != nil {
				break
			}
		}
	})

	var sessionID string
	var seq int64
	for {
		if ctx.Err() != nil {
			break
		}
		msgType, raw, readErr := conn.ReadMessage()
		if readErr != nil || ctx.Err() != nil {
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		if sessionID == "" {
			select {
			case sid := <-sessionCh:
				sessionID = sid
			case <-doneCh:
				_ = writeJSONMsg(map[string]interface{}{"type": "error", "error": LocalizeAPITextForLang(uiLang, "上游听写流已提前关闭")})
				return
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
				log.Printf("[Dictate] ⚠️ 上游听写会话建立超时")
				_ = writeJSONMsg(map[string]interface{}{"type": "error", "error": LocalizeAPITextForLang(uiLang, "上游听写会话建立超时")})
				return
			}
		}

		if msgType == websocket.BinaryMessage {
			seq++
			if _, st, err := p.callUpstreamRPC(ctx, "SendAudioChunk", map[string]interface{}{
				"sessionId":      sessionID,
				"data":           base64.StdEncoding.EncodeToString(raw),
				"sequenceNumber": seq,
			}); err != nil || (st >= 400 && st != 0) {
				slog.Warn("[Dictate] SendAudioChunk failed", "seq", seq, "status", st, "err", err)
			}
			continue
		}

		var ctrl struct {
			Type string `json:"type"`
			Data string `json:"data"`
		}
		if json.Unmarshal(raw, &ctrl) == nil {
			switch ctrl.Type {
			case "chunk":
				seq++
				if _, st, err := p.callUpstreamRPC(ctx, "SendAudioChunk", map[string]interface{}{
					"sessionId":      sessionID,
					"data":           ctrl.Data,
					"sequenceNumber": seq,
				}); err != nil || (st >= 400 && st != 0) {
					slog.Warn("[Dictate] SendAudioChunk(json) failed", "seq", seq, "status", st, "err", err)
				}
			case "end":
				slog.Debug("[Dictate] client ended dictation", "sessionId", sessionID, "chunks", seq)
				endCtx, endCancel := context.WithTimeout(context.Background(), 3*time.Second)
				_, _, _ = p.callUpstreamRPC(endCtx, "EndAudioSession", map[string]interface{}{
					"sessionId":          sessionID,
					"lastSequenceNumber": seq,
				})
				endCancel()
				// Antigravity 2.37.0 parity: wait up to 5s (or 12s when end-of-utterance LLM refine is active)
				// for upstream finalization words before closing (returns immediately as soon as doneCh signals complete).
				finalizeWait := 5 * time.Second
				if nativeRefineActive {
					finalizeWait = 12 * time.Second
				}
				select {
				case <-doneCh:
				case <-time.After(finalizeWait):
				}
				return
			}
		}
	}
	if sessionID != "" {
		log.Printf("[Dictate] 🛑 客户端连接断开，终止上游会话 (sessionId=%s, chunks=%d)", sessionID, seq)
		endCtx, endCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _, _ = p.callUpstreamRPC(endCtx, "EndAudioSession", map[string]interface{}{
			"sessionId":          sessionID,
			"lastSequenceNumber": seq,
		})
		endCancel()
		select {
		case <-doneCh:
		case <-time.After(1 * time.Second):
		}
	}
}

func parseNarrationRate(rawReq interface{}) (multiplier float64, wpm int) {
	switch v := rawReq.(type) {
	case float64:
		multiplier = v
	case int:
		multiplier = float64(v)
	case int64:
		multiplier = float64(v)
	case string:
		clean := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(v), "x"), "X")
		if parsed, err := strconv.ParseFloat(clean, 64); err == nil {
			multiplier = parsed
		}
	case json.Number:
		if parsed, err := v.Float64(); err == nil {
			multiplier = parsed
		}
	}

	if math.IsNaN(multiplier) || math.IsInf(multiplier, 0) || multiplier <= 0 {
		multiplier = 0
		rawEnv := strings.TrimSpace(os.Getenv("MGY_NARRATION_RATE"))
		if rawEnv == "" {
			rawEnv = strings.TrimSpace(os.Getenv("MGY_NARRATION_SPEED"))
		}
		if rawEnv == "" {
			rawEnv = strings.TrimSpace(os.Getenv("MULTIGRAVITY_NARRATION_RATE"))
		}
		if rawEnv != "" {
			clean := strings.TrimSuffix(strings.TrimSuffix(rawEnv, "x"), "X")
			if parsed, err := strconv.ParseFloat(clean, 64); err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
				multiplier = parsed
			}
		}
	}

	if math.IsNaN(multiplier) || math.IsInf(multiplier, 0) || multiplier <= 0 {
		return 1.0, 0
	}

	if multiplier > 20 {
		// Treat as direct WPM (words per minute), e.g. 300; clamp before int conversion & ratio.
		if multiplier > 600 {
			wpm = 600
		} else {
			wpm = int(math.Round(multiplier))
			if wpm < 50 {
				wpm = 50
			} else if wpm > 600 {
				wpm = 600
			}
		}
		return float64(wpm) / 150.0, wpm
	}

	if math.Abs(multiplier-1.0) < 0.05 {
		return 1.0, 0
	}

	// For standard Chinese voices on macOS, 150 WPM is approx 1.0x.
	// 2.0x -> 300 WPM, 1.5x -> 225 WPM.
	wpm = int(math.Round(150.0 * multiplier))
	if wpm < 50 {
		wpm = 50
		multiplier = float64(wpm) / 150.0
	} else if wpm > 600 {
		wpm = 600
		multiplier = float64(wpm) / 150.0
	}
	return multiplier, wpm
}

// HandleNarration synthesizes speech for an Agent bubble via StartNarration, falling back to local TTS when unavailable.
func (p *Proxy) HandleNarration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Text  string      `json:"text"`
		Voice string      `json:"voice"`
		Rate  interface{} `json:"rate"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeRPCError(w, http.StatusBadRequest, "缺少朗读文本")
		return
	}
	if len([]rune(text)) > 4000 {
		runes := []rune(text)
		text = string(runes[:4000])
	}

	voice := strings.TrimSpace(req.Voice)
	if voice != "" && !safeNarrationVoiceRe.MatchString(voice) {
		writeRPCError(w, http.StatusBadRequest, "无效的语音名称")
		return
	}
	if voice == "" {
		if v := strings.TrimSpace(os.Getenv("MGY_NARRATION_VOICE")); v != "" && safeNarrationVoiceRe.MatchString(v) {
			voice = v
		} else if v := strings.TrimSpace(os.Getenv("MULTIGRAVITY_NARRATION_VOICE")); v != "" && safeNarrationVoiceRe.MatchString(v) {
			voice = v
		}
	}
	multiplier, wpm := parseNarrationRate(req.Rate)

	// 1. Try upstream Antigravity StartNarration -> SendNarrationTurn -> EndNarration.
	if audioBytes, mimeType := p.tryUpstreamNarration(r.Context(), text); len(audioBytes) > 0 {
		w.Header().Set("Content-Type", firstNonEmpty(mimeType, "audio/mpeg"))
		w.Header().Set("X-Narration-Source", "upstream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(audioBytes)
		return
	}

	// 2. Fallback to macOS `say` synthesizing AAC (.m4a) cleanly when upstream narration service is unavailable locally.
	// Guard strictly on runtime.GOOS == "darwin" and feed text via stdin (`-f -`) so narration text never appears in argv/ps.
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("say"); err == nil {
			select {
			case narrationSaySem <- struct{}{}:
				defer func() { <-narrationSaySem }()
			case <-r.Context().Done():
				writeRPCError(w, http.StatusRequestTimeout, "语音播报请求已取消")
				return
			}
			narrDir := filepath.Join(config.GetDataDir(), "cache", "narration")
			if dirErr := ensurePrivateCacheDir(narrDir); dirErr == nil {
				if f, tmpErr := os.CreateTemp(narrDir, "mgy-narr-*.m4a"); tmpErr == nil {
					tmpFile := f.Name()
					_ = f.Chmod(0o600)
					_ = f.Close()
					defer os.Remove(tmpFile)
					sayCtx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
					sayArgs := []string{"-o", tmpFile, "--data-format=aac"}
					if voice != "" {
						sayArgs = append(sayArgs, "-v", voice)
					}
					if wpm > 0 {
						sayArgs = append(sayArgs, "-r", strconv.Itoa(wpm))
					}
					sayArgs = append(sayArgs, "-f", "-")
					cmd := exec.CommandContext(sayCtx, "say", sayArgs...)
					cmd.Stdin = strings.NewReader(text)
					runErr := cmd.Run()
					cancel()
					if runErr != nil && (voice != "" || wpm > 0) {
						// Retry without voice or rate flag in case the specified voice/rate is unavailable
						retryCtx, retryCancel := context.WithTimeout(r.Context(), 20*time.Second)
						retryCmd := exec.CommandContext(retryCtx, "say", "-o", tmpFile, "--data-format=aac", "-f", "-")
						retryCmd.Stdin = strings.NewReader(text)
						runErr = retryCmd.Run()
						retryCancel()
						if runErr == nil {
							voice = ""
							multiplier = 1.0
						}
					}
					_ = os.Chmod(tmpFile, 0o600)
					if runErr == nil {
						if data, readErr := readRegularFileLimitedNoFollowWithValidator(tmpFile, maxLocalNarrationAudioBytes, func(string) bool { return true }); readErr == nil && len(data) > 0 {
							w.Header().Set("Content-Type", "audio/mp4")
							w.Header().Set("X-Narration-Source", "macos-say")
							if voice != "" {
								w.Header().Set("X-Narration-Voice", voice)
							}
							if multiplier > 0 {
								w.Header().Set("X-Narration-Rate", fmt.Sprintf("%.2f", multiplier))
							}
							w.WriteHeader(http.StatusOK)
							_, _ = w.Write(data)
							return
						}
					}
				}
			}
		}
	}

	writeRPCError(w, http.StatusServiceUnavailable, "当前环境暂无可用语音播报引擎")
}

func (p *Proxy) tryUpstreamNarration(parent context.Context, text string) ([]byte, string) {
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return nil, ""
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()

	frame, err := buildConnectFrame(map[string]interface{}{"userText": text})
	if err != nil {
		return nil, ""
	}
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/StartNarration")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(frame))
	if err != nil {
		return nil, ""
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.upstreamClient().Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			drainResponseBody(resp.Body)
			resp.Body.Close()
		}
		return nil, ""
	}
	defer resp.Body.Close()

	const maxUpstreamNarrationBytes = 16 << 20 // 16 MiB cap against runaway narration audio streams
	var audioBuf bytes.Buffer
	var mimeType string
	var sessionID string
	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			break
		}
		if flag == 2 {
			break
		}
		var chunk map[string]interface{}
		if json.Unmarshal(body, &chunk) != nil {
			continue
		}
		if ready, ok := chunk["ready"].(map[string]interface{}); ok {
			if sid, ok := ready["sessionId"].(string); ok && sid != "" && sessionID == "" {
				sessionID = sid
				_, _, _ = p.callUpstreamRPC(ctx, "SendNarrationTurn", map[string]interface{}{
					"sessionId": sessionID,
					"text":      text,
				})
				_, _, _ = p.callUpstreamRPC(ctx, "EndNarration", map[string]interface{}{
					"sessionId": sessionID,
				})
			}
		}
		if audioChunk, ok := chunk["audioChunk"].(map[string]interface{}); ok {
			if mt, ok := audioChunk["mimeType"].(string); ok && mt != "" {
				mimeType = mt
			}
			if b64, ok := audioChunk["data"].(string); ok && b64 != "" {
				if base64.StdEncoding.DecodedLen(len(b64)) > maxUpstreamNarrationBytes-audioBuf.Len() {
					return nil, ""
				}
				if raw, decErr := base64.StdEncoding.DecodeString(b64); decErr == nil {
					if audioBuf.Len()+len(raw) > maxUpstreamNarrationBytes {
						return nil, ""
					}
					audioBuf.Write(raw)
				}
			}
		}
	}
	return audioBuf.Bytes(), mimeType
}
