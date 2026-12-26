package e2ee

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	maxE2EEWSOpenFrameBytes = 64 << 10 // 64 KiB cap for pre-auth Frame 0 open handshake
	maxE2EEWSFrameBytes     = 32 << 20 // 32 MiB cap raised only AFTER Frame 0 decrypts and validates
	e2eeWSReadTimeout       = 90 * time.Second
)

// WSOpenFrame is the encrypted Frame 0 sent by an E2EE WebSocket client after connecting to `/api/v1/e2ee/ws`.
type WSOpenFrame struct {
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers,omitempty"`
	Enc     string            `json:"enc,omitempty"` // optional "flate" capability for compressed s2c WS frames
	Seq     string            `json:"seq,omitempty"` // optional "v1" for monotonic per-frame sequence AAD binding
	TSMs    int64             `json:"ts,omitempty"`  // optional Unix epoch ms for Frame 0 replay protection
	ReqID   string            `json:"id,omitempty"`  // optional unique request nonce for Frame 0 replay protection
}

var e2eeWSUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 << 10,
	WriteBufferSize: 32 << 10,
	WriteBufferPool: &sync.Pool{},
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// HandleWS terminates an outer E2EE WebSocket (`GET /api/v1/e2ee/ws?d=<device_id>`),
// decrypts Frame 0 to authenticate & locate the real internal WebSocket route (`/gateway/events` or `/gateway/stream`),
// and pumps AES-256-GCM encrypted binary frames transparently in both directions.
func (h *Handler) HandleWS(w http.ResponseWriter, r *http.Request) {
	if IsE2EEDecrypted(r.Context()) {
		writeE2EEError(w, http.StatusBadRequest, "nested_e2ee_forbidden")
		return
	}
	deviceID := strings.TrimSpace(r.URL.Query().Get("d"))
	if deviceID == "" {
		deviceID = strings.TrimSpace(r.Header.Get(HeaderDeviceID))
	}
	if deviceID == "" {
		writeE2EEError(w, http.StatusUnauthorized, "missing_e2ee_device")
		return
	}
	aead, ok := h.lookupAEAD(deviceID)
	if !ok || aead == nil {
		writeE2EEError(w, http.StatusUnauthorized, "unknown_e2ee_device")
		return
	}
	if h.LocalWSAddr == nil {
		writeE2EEError(w, http.StatusServiceUnavailable, "ws_bridge_unconfigured")
		return
	}
	if allowed, retryAfterSec := h.allowDecryptAttemptWithRetryAfter(r, deviceID); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSec))
		writeE2EEError(w, http.StatusTooManyRequests, "e2ee_decrypt_rate_limited")
		return
	}
	releaseHandshakeSlot, acquired := h.acquirePendingWSHandshake(r)
	if !acquired {
		w.Header().Set("Retry-After", "1")
		writeE2EEError(w, http.StatusTooManyRequests, "ws_handshake_busy")
		return
	}
	defer releaseHandshakeSlot()

	upgradeHdr := http.Header{
		HeaderE2EECaps: []string{SupportedCaps},
	}
	outerWS, err := e2eeWSUpgrader.Upgrade(w, r, upgradeHdr)
	if err != nil {
		return
	}
	defer outerWS.Close()
	// SEC: Enforce a tight 64 KiB read limit BEFORE Frame 0 decrypts & validates;
	// only raise to 32 MiB once authenticated.
	outerWS.SetReadLimit(maxE2EEWSOpenFrameBytes)

	// 1. Read encrypted Frame 0 (open control frame) within 10s
	_ = outerWS.SetReadDeadline(time.Now().Add(10 * time.Second))
	mt, frame0, err := outerWS.ReadMessage()
	if err != nil {
		// Only oversized pre-auth frames (ErrReadLimit) count against the decrypt-failure budget.
		// Benign client disconnects, cancellations, EOFs, or transient handoff timeouts before
		// Frame 0 carry no invalid ciphertext and must not trigger e2ee_decrypt_rate_limited.
		if errors.Is(err, websocket.ErrReadLimit) {
			h.recordDecryptFailure(r, deviceID)
			_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseMessageTooBig, "open_frame_too_large"))
		}
		return
	}
	if mt != websocket.BinaryMessage {
		h.recordDecryptFailure(r, deviceID)
		_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "missing_open_frame"))
		return
	}
	_ = outerWS.SetReadDeadline(time.Now().Add(e2eeWSReadTimeout))
	outerWS.SetPongHandler(func(string) error {
		_ = outerWS.SetReadDeadline(time.Now().Add(e2eeWSReadTimeout))
		return nil
	})

	openPlain, err := DecryptWithAEAD(aead, frame0, FrameAAD(deviceID, "ws-open"))
	if err != nil {
		h.recordDecryptFailure(r, deviceID)
		_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "e2ee_open_decrypt_failed"))
		return
	}

	var openReq WSOpenFrame
	if err := json.Unmarshal(openPlain, &openReq); err != nil {
		_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid_open_path"))
		return
	}
	parsedOpenURL, pathOK := validateInnerE2EEPath(openReq.Path)
	if !pathOK {
		_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid_open_path"))
		return
	}

	// Validate Frame 0 replay protection when supplied (or always under StrictReplay).
	if openReq.TSMs != 0 || strings.TrimSpace(openReq.ReqID) != "" || h.StrictReplay {
		if openReq.TSMs == 0 || strings.TrimSpace(openReq.ReqID) == "" {
			_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, ErrReplayRequired))
			return
		}
		if rCode, serverTS := h.replayGuard().Check(deviceID, openReq.ReqID, openReq.TSMs); rCode != "" {
			closeReason := rCode
			if rCode == ErrReplayClockSkew && serverTS > 0 {
				closeReason = fmt.Sprintf("%s:%d", rCode, serverTS)
			}
			_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, closeReason))
			return
		}
	}

	useSeq := false
	if seqMode := strings.TrimSpace(openReq.Seq); seqMode != "" {
		if !strings.EqualFold(seqMode, "v1") {
			_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "unsupported_ws_seq"))
			return
		}
		useSeq = true
	}

	// 2. Explicitly verify ALL credential candidates (Bearer, Cookie agy_dt, query auth_token/token,
	// and one-time ?ticket=) inside decrypted Frame 0 BEFORE dialing loopback so revoked devices or
	// cross-device Cookie/Header/Query/Ticket smuggling cannot authenticate as another device or admin.
	openQuery := parsedOpenURL.Query()
	ticketVal := strings.TrimSpace(openQuery.Get("ticket"))
	headerOrCookieTokens, queryTokens := extractInnerAuthTokensSplit(openReq.Headers, openReq.Path)
	isUpstreamProxyWS := isUpstreamProxyWSPath(parsedOpenURL.Path)
	hasValidTicket := false
	if ticketVal != "" {
		if h.PeekTicketDevice != nil {
			ticketDevID, valid := h.PeekTicketDevice(ticketVal)
			if !valid || ticketDevID != deviceID {
				_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid_auth"))
				return
			}
			hasValidTicket = true
		} else if h.ValidateToken != nil {
			// Fail closed: ticket ownership cannot be verified when auth validation is enabled without PeekTicketDevice.
			_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid_auth"))
			return
		}
	}
	hasTicketOnly := hasValidTicket && len(headerOrCookieTokens) == 0 && (len(queryTokens) == 0 || isUpstreamProxyWS)
	if h.ValidateToken != nil {
		for _, rawToken := range headerOrCookieTokens {
			tokDevID, valid := h.ValidateToken(rawToken)
			if !valid || tokDevID != deviceID {
				_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid_auth"))
				return
			}
		}
		hasVerifiedPrimaryAuth := len(headerOrCookieTokens) > 0 || hasValidTicket
		if len(queryTokens) > 0 {
			if isUpstreamProxyWS && hasVerifiedPrimaryAuth {
				// On proxied dev-preview/sidecar WebSockets (e.g. Vite 6 HMR /?token=<wsToken>),
				// allow upstream non-gateway ?token= values when the socket already authenticated
				// via Bearer/Cookie/ticket, while STILL blocking any cross-device gateway token smuggling.
				for _, rawToken := range queryTokens {
					if tokDevID, valid := h.ValidateToken(rawToken); valid && tokDevID != deviceID {
						_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid_auth"))
						return
					}
				}
			} else {
				for _, rawToken := range queryTokens {
					tokDevID, valid := h.ValidateToken(rawToken)
					if !valid || tokDevID != deviceID {
						_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "invalid_auth"))
						return
					}
				}
			}
		} else if !hasVerifiedPrimaryAuth {
			_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "missing_auth"))
			return
		}
	}

	// 2.5. Track authenticated E2EE WebSocket under deviceID for instant revocation teardown.
	// Re-check lookupAEAD after registering so concurrent RemoveDevice/ClearAll cannot slip through.
	unregisterWS := h.registerWS(deviceID, outerWS)
	defer unregisterWS()
	if curAEAD, ok := h.lookupAEAD(deviceID); !ok || curAEAD == nil {
		_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "device_revoked"))
		return
	}
	// Frame 0 decrypted and validated: release pending handshake slot and raise frame limit to 32 MiB.
	releaseHandshakeSlot()
	outerWS.SetReadLimit(maxE2EEWSFrameBytes)

	// 3. Dial internal gateway WebSocket route on loopback
	localAddr := strings.TrimSpace(h.LocalWSAddr())
	if localAddr == "" {
		_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "no_local_addr"))
		return
	}
	innerHeaders := http.Header{}
	var subprotocols []string
	for k, v := range openReq.Headers {
		lower := strings.ToLower(strings.TrimSpace(k))
		if lower == "sec-websocket-protocol" {
			for _, sp := range strings.Split(v, ",") {
				if trimmed := strings.TrimSpace(sp); trimmed != "" {
					subprotocols = append(subprotocols, trimmed)
				}
			}
			continue
		}
		if lower == "host" || lower == "upgrade" || lower == "connection" ||
			lower == "origin" || strings.HasPrefix(lower, "sec-websocket-") ||
			strings.HasPrefix(lower, "sec-fetch-") || isRestrictedInnerHeader(lower) {
			continue
		}
		if hasTicketOnly && (lower == "cookie" || lower == "authorization") {
			continue
		}
		if lower == "cookie" {
			// Strip agy_sidecar_st from E2EE WS cookies so another device's sidecar session cookie
			// cannot override the validated E2EE device identity on /gateway/sidecar-ui/ WS routes.
			filtered := stripSidecarSessionCookie(v)
			if filtered == "" {
				continue
			}
			v = filtered
		}
		innerHeaders.Set(k, v)
	}
	if strings.TrimSpace(innerHeaders.Get("Accept-Language")) == "" {
		if al := strings.TrimSpace(r.Header.Get("Accept-Language")); al != "" {
			innerHeaders.Set("Accept-Language", al)
		}
	}
	if strings.TrimSpace(innerHeaders.Get("User-Agent")) == "" {
		if ua := strings.TrimSpace(r.Header.Get("User-Agent")); ua != "" {
			innerHeaders.Set("User-Agent", ua)
		}
	}
	if isTrustedOuterProxyHop(r) {
		if cfIP, multiCF := singleNonEmptyHeaderValue(r, "CF-Connecting-IP"); !multiCF && cfIP != "" {
			innerHeaders.Set("CF-Connecting-IP", cfIP)
		}
		if cfRay, multiRay := singleNonEmptyHeaderValue(r, "CF-Ray"); !multiRay && cfRay != "" {
			innerHeaders.Set("CF-Ray", cfRay)
		}
		if xff := joinedHeaderValues(r, "X-Forwarded-For"); xff != "" {
			innerHeaders.Set("X-Forwarded-For", xff)
		}
	} else if peerIP := outerPeerIP(r.RemoteAddr); peerIP != "" {
		innerHeaders.Set("X-Forwarded-For", peerIP)
	}
	innerHeaders.Set("X-Forwarded-Proto", "https")
	// Frame 0 has already authenticated this device's E2EE key and credential.
	// Explicitly stamp a canonical same-origin Origin matching localAddr so propagated
	// browser User-Agents satisfy internal CheckWebSocketOrigin / CookieWSOriginOK
	// checks without weakening direct (non-E2EE) CSWSH protection.
	if origin := localWSOrigin(localAddr); origin != "" {
		innerHeaders.Set("Origin", origin)
	}

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
		Subprotocols:     subprotocols,
		WriteBufferPool:  e2eeWSUpgrader.WriteBufferPool,
	}
	innerWS, resp, err := dialer.Dial("ws://"+localAddr+openReq.Path, innerHeaders)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		code := websocket.CloseInternalServerErr
		if resp != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
			code = websocket.ClosePolicyViolation
		}
		_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(code, "upstream_ws_failed"))
		return
	}
	defer innerWS.Close()
	innerWS.SetReadLimit(maxE2EEWSFrameBytes)

	var outerWriteMu sync.Mutex
	var innerWriteMu sync.Mutex

	// Propagate WebSocket Ping keepalive to survive Cloudflare Edge timeouts
	stopPing := make(chan struct{})
	defer close(stopPing)
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopPing:
				return
			case <-ticker.C:
				outerWriteMu.Lock()
				_ = outerWS.SetWriteDeadline(time.Now().Add(10 * time.Second))
				pErr := outerWS.WriteMessage(websocket.PingMessage, nil)
				outerWriteMu.Unlock()
				if pErr != nil {
					_ = outerWS.Close()
					return
				}
			}
		}
	}()

	errCh := make(chan error, 2)

	// Client -> Local Gateway (decrypt in-place using pooled buffers)
	trimmedDevID := strings.TrimSpace(deviceID)
	staticC2SAAD := FrameAAD(trimmedDevID, "ws-c2s")
	go func() {
		var c2sSeq uint64
		var aadScratch [128]byte
		for {
			msgType, reader, rErr := outerWS.NextReader()
			if rErr != nil {
				errCh <- rErr
				return
			}
			_ = outerWS.SetReadDeadline(time.Now().Add(e2eeWSReadTimeout))
			if msgType != websocket.BinaryMessage {
				_, _ = io.Copy(io.Discard, reader)
				continue
			}
			inBuf, releaseIn := getE2EEBuf(e2eePoolMediumCap)
			buf := bytes.NewBuffer(inBuf)
			if _, copyErr := buf.ReadFrom(reader); copyErr != nil {
				releaseIn()
				errCh <- copyErr
				return
			}
			encData := buf.Bytes()

			aad := staticC2SAAD
			if useSeq {
				aad = appendFrameSeqAAD(aadScratch[:0], trimmedDevID, "ws-c2s", c2sSeq)
				c2sSeq++
			}
			plain, dErr := DecryptWithAEADInPlace(aead, encData, aad)
			if dErr != nil || len(plain) < 1 {
				releaseIn()
				reason := "e2ee_decrypt_failed"
				if dErr != nil {
					h.recordDecryptFailure(r, deviceID)
				} else {
					reason = "e2ee_empty_frame"
				}
				outerWriteMu.Lock()
				_ = outerWS.SetWriteDeadline(time.Now().Add(5 * time.Second))
				_ = outerWS.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, reason))
				outerWriteMu.Unlock()
				if dErr != nil {
					errCh <- dErr
				} else {
					errCh <- fmt.Errorf("%s", reason)
				}
				return
			}
			innerType := int(plain[0])
			if innerType != websocket.TextMessage && innerType != websocket.BinaryMessage {
				innerType = websocket.TextMessage
			}
			innerWriteMu.Lock()
			_ = innerWS.SetWriteDeadline(time.Now().Add(15 * time.Second))
			wErr := innerWS.WriteMessage(innerType, plain[1:])
			innerWriteMu.Unlock()
			releaseIn()
			if wErr != nil {
				errCh <- wErr
				return
			}
		}
	}()

	// Local Gateway -> Client (read directly after [12B nonce | 1B type] header into pooled buffer
	// and seal in-place, with optional RFC 1951 raw deflate when negotiated in Frame 0).
	wsAllowFlate := headerContainsToken(openReq.Enc, "flate")
	staticS2CAAD := FrameAAD(trimmedDevID, "ws-s2c")
	go func() {
		var s2cSeq uint64
		var aadScratch [128]byte
		overhead := aead.Overhead()
		for {
			msgType, reader, rErr := innerWS.NextReader()
			if rErr != nil {
				errCh <- rErr
				return
			}
			rawPoolBuf, releaseRaw := getE2EEBuf(e2eePoolMediumCap)
			rawPoolBuf = rawPoolBuf[:NonceSize+1]
			rawPoolBuf[NonceSize] = byte(msgType)
			buf := bytes.NewBuffer(rawPoolBuf)
			if _, copyErr := buf.ReadFrom(reader); copyErr != nil {
				releaseRaw()
				errCh <- copyErr
				return
			}
			frameBuf := buf.Bytes()
			rawLen := len(frameBuf) - (NonceSize + 1)

			aad := staticS2CAAD
			if useSeq {
				aad = appendFrameSeqAAD(aadScratch[:0], trimmedDevID, "ws-s2c", s2cSeq)
				s2cSeq++
			}

			var enc []byte
			var eErr error
			releaseOut := releaseRaw
			if wsAllowFlate && rawLen >= compressMinBytes {
				compPoolBuf, releaseComp := getE2EEBuf(NonceSize + 1 + rawLen/2 + 64 + overhead)
				compPoolBuf = compPoolBuf[:NonceSize+1]
				compPoolBuf[NonceSize] = byte(msgType) | wsCompressedFlag
				if compOut, ok := deflateRawInto(compPoolBuf, frameBuf[NonceSize+1:]); ok {
					releaseRaw()
					releaseOut = releaseComp
					enc, eErr = sealInPlaceWithNoncePrefix(aead, compOut, aad)
				} else {
					releaseComp()
					enc, eErr = sealInPlaceWithNoncePrefix(aead, frameBuf, aad)
				}
			} else {
				enc, eErr = sealInPlaceWithNoncePrefix(aead, frameBuf, aad)
			}
			if eErr != nil {
				releaseOut()
				errCh <- eErr
				return
			}
			outerWriteMu.Lock()
			_ = outerWS.SetWriteDeadline(time.Now().Add(15 * time.Second))
			wErr := outerWS.WriteMessage(websocket.BinaryMessage, enc)
			outerWriteMu.Unlock()
			releaseOut()
			if wErr != nil {
				errCh <- wErr
				return
			}
		}
	}()

	<-errCh
}

func (h *Handler) registerWS(deviceID string, conn *websocket.Conn) func() {
	if h == nil || deviceID == "" || conn == nil {
		return func() {}
	}
	h.wsMu.Lock()
	if h.activeWS == nil {
		h.activeWS = make(map[string]map[*websocket.Conn]struct{})
	}
	conns := h.activeWS[deviceID]
	if conns == nil {
		conns = make(map[*websocket.Conn]struct{})
		h.activeWS[deviceID] = conns
	}
	conns[conn] = struct{}{}
	h.wsMu.Unlock()

	return func() {
		h.wsMu.Lock()
		if conns := h.activeWS[deviceID]; conns != nil {
			delete(conns, conn)
			if len(conns) == 0 {
				delete(h.activeWS, deviceID)
			}
		}
		h.wsMu.Unlock()
	}
}

// DisconnectDevice forcefully closes all active E2EE WebSocket connections owned by deviceID.
func (h *Handler) DisconnectDevice(deviceID string) {
	if h == nil {
		return
	}
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return
	}
	h.wsMu.Lock()
	connsMap := h.activeWS[deviceID]
	if len(connsMap) == 0 {
		h.wsMu.Unlock()
		return
	}
	conns := make([]*websocket.Conn, 0, len(connsMap))
	for c := range connsMap {
		conns = append(conns, c)
	}
	delete(h.activeWS, deviceID)
	h.wsMu.Unlock()

	closePayload := websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "device_revoked")
	for _, c := range conns {
		if c == nil {
			continue
		}
		_ = c.WriteControl(websocket.CloseMessage, closePayload, time.Now().Add(time.Second))
		_ = c.Close()
	}
}

// DisconnectAllWS forcefully closes all active E2EE WebSocket connections across all devices
// using ClosePolicyViolation (used when paired devices are cleared).
func (h *Handler) DisconnectAllWS() {
	h.closeAllWSWithReason(websocket.ClosePolicyViolation, "devices_cleared")
}

// Shutdown gracefully closes all active E2EE WebSocket connections using CloseGoingAway
// so clients recognize a normal gateway restart/shutdown rather than device revocation.
func (h *Handler) Shutdown() {
	h.closeAllWSWithReason(websocket.CloseGoingAway, "gateway shutting down")
}

func (h *Handler) closeAllWSWithReason(closeCode int, reason string) {
	if h == nil {
		return
	}
	h.wsMu.Lock()
	if len(h.activeWS) == 0 {
		h.wsMu.Unlock()
		return
	}
	var conns []*websocket.Conn
	for _, connsMap := range h.activeWS {
		for c := range connsMap {
			conns = append(conns, c)
		}
	}
	h.activeWS = nil
	h.wsMu.Unlock()

	closePayload := websocket.FormatCloseMessage(closeCode, reason)
	for _, c := range conns {
		if c == nil {
			continue
		}
		_ = c.WriteControl(websocket.CloseMessage, closePayload, time.Now().Add(time.Second))
		_ = c.Close()
	}
}

const (
	sidecarSessionCookieName    = "agy_sidecar_st"
	devPreviewSessionCookieName = "agy_devpreview_st"
)

func stripSidecarSessionCookie(rawCookie string) string {
	probe := http.Request{Header: http.Header{"Cookie": []string{rawCookie}}}
	cookies := probe.Cookies()
	if len(cookies) == 0 {
		return ""
	}
	kept := make([]string, 0, len(cookies))
	for _, c := range cookies {
		if c.Name == sidecarSessionCookieName || c.Name == devPreviewSessionCookieName {
			continue
		}
		kept = append(kept, c.Name+"="+c.Value)
	}
	return strings.Join(kept, "; ")
}

func isUpstreamProxyWSPath(p string) bool {
	if !IsCanonicalCleanPath(p) {
		return false
	}
	if strings.HasPrefix(p, "/gateway/sidecar-ui/") && len(p) > len("/gateway/sidecar-ui/") {
		return true
	}
	const devPrefix = "/gateway/dev-preview/"
	if !strings.HasPrefix(p, devPrefix) {
		return false
	}
	rest := p[len(devPrefix):]
	if rest == "" {
		return false
	}
	portSeg := rest
	if idx := strings.IndexByte(rest, '/'); idx >= 0 {
		portSeg = rest[:idx]
	}
	if len(portSeg) == 0 || len(portSeg) > 5 {
		return false
	}
	for i := 0; i < len(portSeg); i++ {
		if portSeg[i] < '0' || portSeg[i] > '9' {
			return false
		}
	}
	return true
}

// localWSOrigin returns a canonical same-origin Origin header matching Gorilla WebSocket's
// Host header when HandleWS dials ws://<localAddr>. Using https:// aligns with the
// X-Forwarded-Proto: https header injected by HandleWS so both proxy.CheckWebSocketOrigin
// and auth.CookieWSOriginOK accept authenticated E2EE sessions across IPv4 and IPv6.
func localWSOrigin(localAddr string) string {
	addr := strings.TrimSpace(localAddr)
	if addr == "" {
		return ""
	}
	if ip := net.ParseIP(addr); ip != nil && ip.To4() == nil {
		return "https://[" + addr + "]"
	}
	return "https://" + addr
}
