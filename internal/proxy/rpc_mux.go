package proxy

import (
	"bytes"
	"compress/flate"
	"context"
	"encoding/binary"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var validRPCMuxPathRe = regexp.MustCompile(`^/(?:api/)?exa\.language_server_pb\.[A-Za-z0-9_.]+/[A-Za-z0-9_]+$`)

// RPC multiplexing over a single WebSocket.
//
// The desktop workbench keeps ~6 long-lived streaming RPCs (Subscribe*/Watch*/*Stream) open. Over
// plain HTTP/1.1 a browser allows only 6 connections per host, so those streams alone exhaust the
// pool and every further request (opening the settings page, analytics, ...) queues forever.
// The injected desktop shim therefore tunnels streaming RPCs through this endpoint instead.
//
// Frame layout (binary): [type u8][stream id u32 BE][payload]
//
//	client -> server: muxOpen   payload = [json len u32 BE][json {"path","headers"}][request body]
//	                  muxCancel payload = empty
//	server -> client: muxHead   payload = json {"status","headers"}
//	                  muxChunk  payload = response bytes
//	                  muxEnd    payload = empty
//	                  muxErr    payload = error text
const (
	muxOpen   byte = 1
	muxCancel byte = 3
	muxHead   byte = 4
	muxChunk  byte = 5
	muxEnd    byte = 6
	muxErr    byte = 7

	muxWriteTimeout         = 15 * time.Second
	muxReadTimeout          = 60 * time.Second
	muxPingInterval         = 25 * time.Second
	muxMaxFrame             = 8 * 1024 * 1024
	muxMaxChunkBytes        = 64 * 1024
	muxMaxConcurrentStreams = 64
	muxMaxSidecarStreams    = 16
	sidecarUIPrefix         = "/gateway/sidecar-ui/"
	devPreviewUIPrefix      = "/gateway/dev-preview/"
)

type muxOpenMeta struct {
	Method  string            `json:"method,omitempty"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
}

func isRPCMuxBlockedHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch lower {
	case "host", "cookie", "authorization", "proxy-authorization",
		"content-length", "connection", "upgrade", "accept-encoding",
		"transfer-encoding", "te", "trailer", "forwarded",
		"x-real-ip", "x-sidecar-token",
		"x-device-token", "x-auth-token", "x-admin-token":
		return true
	}
	return strings.HasPrefix(lower, "x-mgy-") ||
		strings.HasPrefix(lower, "x-gateway-") ||
		strings.HasPrefix(lower, "x-relay-") ||
		strings.HasPrefix(lower, "x-hub-") ||
		strings.HasPrefix(lower, "x-antigravity-") ||
		strings.HasPrefix(lower, "x-forwarded-") ||
		strings.HasPrefix(lower, "cf-")
}

// validateRPCMuxOpen enforces the strict path/method allowlist for /gateway/rpc-mux streams:
//   - ConnectRPC streaming endpoints: POST only, exact validRPCMuxPathRe (no query/fragment/..).
//   - Sidecar UI SSE streams: GET only with empty body, normalized under /gateway/sidecar-ui/<id>/...
//     with optional query string, strict traversal rejection, and cross-node mgy_node guard.
func validateRPCMuxOpen(method, rawPath string, bodyLen int, wsNode string) (normMethod, targetURI string, isSidecar bool, errMsg string) {
	normMethod = strings.ToUpper(strings.TrimSpace(method))
	if normMethod == "" {
		normMethod = http.MethodPost
	}
	if rawPath == "" || strings.ContainsAny(rawPath, "\r\n\x00\\") {
		return "", "", false, "path not allowed"
	}

	matchedPrefix := ""
	if strings.HasPrefix(rawPath, sidecarUIPrefix) {
		matchedPrefix = sidecarUIPrefix
	} else if strings.HasPrefix(rawPath, devPreviewUIPrefix) {
		matchedPrefix = devPreviewUIPrefix
	}
	if matchedPrefix != "" {
		if normMethod != http.MethodGet {
			return "", "", true, "method not allowed"
		}
		if bodyLen > 0 {
			return "", "", true, "request body not allowed"
		}
		if strings.Contains(rawPath, "#") {
			return "", "", true, "path not allowed"
		}
		rawPathOnly := rawPath
		if qIdx := strings.IndexByte(rawPath, '?'); qIdx >= 0 {
			rawPathOnly = rawPath[:qIdx]
		}
		if strings.HasPrefix(rawPathOnly, "//") || strings.Contains(rawPathOnly, "//") {
			return "", "", true, "path not allowed"
		}
		lowerRaw := strings.ToLower(rawPathOnly)
		if strings.Contains(lowerRaw, "%2e") || strings.Contains(lowerRaw, "%2f") ||
			strings.Contains(lowerRaw, "%5c") || strings.Contains(lowerRaw, "%00") {
			return "", "", true, "path not allowed"
		}
		u, err := url.ParseRequestURI(rawPath)
		if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || u.User != nil || u.Fragment != "" {
			return "", "", true, "path not allowed"
		}
		for _, seg := range strings.Split(u.Path, "/") {
			if seg == ".." {
				return "", "", true, "path not allowed"
			}
		}
		cleaned := path.Clean(u.Path)
		if !strings.HasPrefix(cleaned, matchedPrefix) || len(cleaned) <= len(matchedPrefix) {
			return "", "", true, "path not allowed"
		}
		if matchedPrefix == devPreviewUIPrefix {
			rest := strings.TrimPrefix(cleaned, devPreviewUIPrefix)
			portSeg := rest
			if slash := strings.IndexByte(rest, '/'); slash >= 0 {
				portSeg = rest[:slash]
			}
			if portSeg == "" || len(portSeg) > 5 {
				return "", "", true, "path not allowed"
			}
			for i := 0; i < len(portSeg); i++ {
				if portSeg[i] < '0' || portSeg[i] > '9' {
					return "", "", true, "path not allowed"
				}
			}
		}
		if reqNode := strings.TrimSpace(u.Query().Get("mgy_node")); reqNode != "" {
			if wsNode == "" || !strings.EqualFold(reqNode, wsNode) {
				return "", "", true, "cross-node sidecar stream not allowed"
			}
		}
		return http.MethodGet, u.RequestURI(), true, ""
	}

	if normMethod != http.MethodPost {
		return "", "", false, "method not allowed"
	}
	// Only normalized language-server RPC methods may be tunnelled (no .., ?, or #).
	if !validRPCMuxPathRe.MatchString(rawPath) || strings.Contains(rawPath, "..") {
		return "", "", false, "path not allowed"
	}
	return http.MethodPost, rawPath, false, ""
}

type muxConn struct {
	conn    *websocket.Conn
	writeMu sync.Mutex
	closed  bool
}

func (m *muxConn) send(typ byte, id uint32, payload []byte) error {
	var hdr [5]byte
	hdr[0] = typ
	binary.BigEndian.PutUint32(hdr[1:5], id)

	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	if m.closed {
		return websocket.ErrCloseSent
	}
	_ = m.conn.SetWriteDeadline(time.Now().Add(muxWriteTimeout))
	w, err := m.conn.NextWriter(websocket.BinaryMessage)
	if err != nil {
		return err
	}
	if _, err := w.Write(hdr[:]); err != nil {
		_ = w.Close()
		return err
	}
	if len(payload) > 0 {
		if _, err := w.Write(payload); err != nil {
			_ = w.Close()
			return err
		}
	}
	return w.Close()
}

func (m *muxConn) sendPing() error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	if m.closed {
		return websocket.ErrCloseSent
	}
	_ = m.conn.SetWriteDeadline(time.Now().Add(muxWriteTimeout))
	return m.conn.WriteMessage(websocket.PingMessage, nil)
}

func (m *muxConn) sendClose(code int, text string) error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	if m.closed {
		return websocket.ErrCloseSent
	}
	m.closed = true
	_ = m.conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
	return m.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(code, text))
}

// muxResponseWriter adapts a proxied RPC response onto mux frames.
type muxResponseWriter struct {
	mc          *muxConn
	id          uint32
	header      http.Header
	wrote       bool
	failed      bool
	onWriteFail func()
}

func (w *muxResponseWriter) Header() http.Header { return w.header }

func (w *muxResponseWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.wrote = true
	hdrs := make(map[string]string, len(w.header))
	for k, vv := range w.header {
		switch strings.ToLower(k) {
		case "content-length", "content-encoding", "transfer-encoding", "connection", "set-cookie":
			continue
		}
		hdrs[k] = strings.Join(vv, ", ")
	}
	payload, _ := json.Marshal(map[string]any{"status": status, "headers": hdrs})
	if err := w.mc.send(muxHead, w.id, payload); err != nil {
		w.failed = true
		if w.onWriteFail != nil {
			w.onWriteFail()
		}
	}
}

func (w *muxResponseWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	if w.failed {
		return 0, context.Canceled
	}
	if len(b) == 0 {
		return 0, nil
	}
	written := 0
	for len(b) > 0 {
		n := len(b)
		if n > muxMaxChunkBytes {
			n = muxMaxChunkBytes
		}
		if err := w.mc.send(muxChunk, w.id, b[:n]); err != nil {
			w.failed = true
			if w.onWriteFail != nil {
				w.onWriteFail()
			}
			return written, err
		}
		written += n
		b = b[n:]
	}
	return written, nil
}

// Flush is a no-op: every Write is already sent as its own frame.
func (w *muxResponseWriter) Flush() {}

// HandleRPCMux serves GET /gateway/rpc-mux (WebSocket). Authentication is enforced by the
// gateway auth middleware before the request reaches this handler.
func (p *Proxy) HandleRPCMux(w http.ResponseWriter, r *http.Request) {
	deviceID := p.resolveDeviceID(r)
	sanitizeWebSocketHeaders(r)
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[RPCMux] WebSocket upgrade failed", "err", err)
		return
	}
	_ = conn.SetCompressionLevel(flate.BestSpeed)
	defer p.trackWSConnForDevice(conn, deviceID)()
	defer conn.Close()
	if deviceID != "" && !p.isDeviceValid(deviceID) {
		return
	}
	conn.SetReadLimit(muxMaxFrame)

	mc := &muxConn{conn: conn}
	connCtx, cancelAll := context.WithCancel(r.Context())
	defer cancelAll()

	_ = conn.SetReadDeadline(time.Now().Add(muxReadTimeout))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(muxReadTimeout))
	})

	safeGo("rpcMux.ping", func() {
		pingTicker := time.NewTicker(muxPingInterval)
		defer pingTicker.Stop()
		for {
			select {
			case <-connCtx.Done():
				return
			case <-pingTicker.C:
				if err := mc.sendPing(); err != nil {
					_ = conn.Close()
					return
				}
			}
		}
	})

	wsNode := strings.TrimSpace(r.URL.Query().Get("mgy_node"))
	wsAcceptLang := strings.TrimSpace(r.Header.Get("Accept-Language"))

	type muxStreamEntry struct {
		cancel    context.CancelFunc
		isSidecar bool
	}

	var mu sync.Mutex
	cancels := make(map[uint32]*muxStreamEntry)
	sidecarStreams := 0

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(muxReadTimeout))
		if len(msg) < 5 {
			continue
		}
		typ := msg[0]
		id := binary.BigEndian.Uint32(msg[1:5])
		payload := msg[5:]

		switch typ {
		case muxCancel:
			mu.Lock()
			if c, ok := cancels[id]; ok {
				c.cancel()
			}
			mu.Unlock()

		case muxOpen:
			if deviceID != "" && !p.isDeviceValid(deviceID) {
				_ = mc.send(muxErr, id, []byte("device revoked"))
				cancelAll()
				mu.Lock()
				for _, c := range cancels {
					c.cancel()
				}
				mu.Unlock()
				_ = mc.sendClose(websocket.ClosePolicyViolation, "device revoked")
				// Half-close write direction (TCP FIN) and briefly wait for the peer to drain
				// muxErr + CloseMessage and close its side, preventing Windows loopback TCP from
				// aborting unread frames with WSAECONNABORTED on immediate closesocket().
				if cw, ok := conn.UnderlyingConn().(interface{ CloseWrite() error }); ok {
					_ = cw.CloseWrite()
				}
				_ = conn.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
				for {
					if _, _, rErr := conn.ReadMessage(); rErr != nil {
						break
					}
				}
				_ = conn.Close()
				return
			}
			if len(payload) < 4 {
				_ = mc.send(muxErr, id, []byte("bad open frame"))
				continue
			}
			jl := int(binary.BigEndian.Uint32(payload[:4]))
			if jl < 0 || 4+jl > len(payload) {
				_ = mc.send(muxErr, id, []byte("bad open frame"))
				continue
			}
			var meta muxOpenMeta
			if err := json.Unmarshal(payload[4:4+jl], &meta); err != nil {
				_ = mc.send(muxErr, id, []byte("bad open metadata"))
				continue
			}
			normMethod, targetURI, isSidecar, errMsg := validateRPCMuxOpen(meta.Method, meta.Path, len(payload)-(4+jl), wsNode)
			if errMsg != "" {
				_ = mc.send(muxErr, id, []byte(errMsg))
				continue
			}
			var body []byte
			if !isSidecar {
				body = append([]byte(nil), payload[4+jl:]...)
			}

			mu.Lock()
			prev, exists := cancels[id]
			nextTotal := len(cancels)
			nextSidecar := sidecarStreams
			if exists {
				nextTotal--
				if prev.isSidecar {
					nextSidecar--
				}
			}
			if isSidecar && nextSidecar >= muxMaxSidecarStreams {
				mu.Unlock()
				_ = mc.send(muxErr, id, []byte("too many concurrent sidecar streams"))
				continue
			}
			if nextTotal >= muxMaxConcurrentStreams {
				mu.Unlock()
				_ = mc.send(muxErr, id, []byte("too many concurrent streams"))
				continue
			}
			if exists {
				prev.cancel()
				delete(cancels, id)
				if prev.isSidecar {
					sidecarStreams--
				}
			}
			reqCtx, cancel := context.WithCancel(connCtx)
			entry := &muxStreamEntry{cancel: cancel, isSidecar: isSidecar}
			cancels[id] = entry
			if isSidecar {
				sidecarStreams++
			}
			mu.Unlock()

			go func(streamEntry *muxStreamEntry, streamID uint32, method, reqURI string, sidecar bool, reqHeaders map[string]string, reqBody []byte) {
				defer func() {
					// ReverseProxy aborts with http.ErrAbortHandler when the stream is cancelled
					// mid-copy; net/http normally swallows it, but this goroutine is ours.
					if rec := recover(); rec != nil && rec != http.ErrAbortHandler {
						slog.Error("[RPCMux] stream handler panic", "panic", rec)
						_ = mc.send(muxErr, streamID, []byte("internal stream error"))
					}
					cancel()
					mu.Lock()
					if cancels[streamID] == streamEntry {
						delete(cancels, streamID)
						if streamEntry.isSidecar {
							sidecarStreams--
						}
					}
					mu.Unlock()
				}()
				var bodyReader *bytes.Reader
				if len(reqBody) > 0 {
					bodyReader = bytes.NewReader(reqBody)
				} else {
					bodyReader = bytes.NewReader(nil)
				}
				req, err := http.NewRequestWithContext(reqCtx, method, reqURI, bodyReader)
				if err != nil {
					_ = mc.send(muxErr, streamID, []byte(err.Error()))
					return
				}
				for k, v := range reqHeaders {
					if isRPCMuxBlockedHeader(k) {
						continue
					}
					if sidecar && strings.EqualFold(strings.TrimSpace(k), "x-codeium-csrf-token") {
						continue
					}
					req.Header.Set(k, v)
				}
				if sidecar {
					req.Header.Set("Accept-Encoding", "identity")
				}
				if req.Header.Get("Accept-Language") == "" && wsAcceptLang != "" {
					req.Header.Set("Accept-Language", wsAcceptLang)
				}
				req.Host = r.Host
				req.RemoteAddr = r.RemoteAddr
				abortWedgedWS := func() {
					cancelAll()
					_ = conn.Close()
				}
				rw := &muxResponseWriter{mc: mc, id: streamID, header: make(http.Header), onWriteFail: abortWedgedWS}
				p.ServeHTTP(rw, req)
				if rw.failed {
					// Slow/wedged consumer already failed a write; close the WS immediately
					// instead of blocking another 15s holding writeMu to send muxEnd (T5-013).
					abortWedgedWS()
					return
				}
				if !rw.wrote {
					rw.WriteHeader(http.StatusOK)
					if rw.failed {
						abortWedgedWS()
						return
					}
				}
				if reqCtx.Err() == nil {
					if err := mc.send(muxEnd, streamID, nil); err != nil {
						abortWedgedWS()
					}
				}
			}(entry, id, normMethod, targetURI, isSidecar, meta.Headers, body)
		}
	}
}
