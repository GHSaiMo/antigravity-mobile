package hub

import (
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

const (
	hubWSReadTimeout     = 60 * time.Second
	hubWSWriteTimeout    = 10 * time.Second
	hubWSPingInterval    = 20 * time.Second
	hubWSMaxMessageBytes = 32 * 1024 * 1024
	hubWSCopyBufferSize  = 32 << 10
)

var (
	hubWSWriteBufferPool = &sync.Pool{}
	hubWSCopyBufferPool  = sync.Pool{
		New: func() any {
			b := make([]byte, hubWSCopyBufferSize)
			return &b
		},
	}
)

var hubWSUpgrader = websocket.Upgrader{
	ReadBufferSize:    32 << 10,
	WriteBufferSize:   32 << 10,
	WriteBufferPool:   hubWSWriteBufferPool,
	EnableCompression: true,
	CheckOrigin:       proxy.CheckWebSocketOrigin,
}

func isWebSocketUpgrade(r *http.Request) bool {
	if r == nil || r.Method != http.MethodGet {
		return false
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Upgrade")), "websocket")
}

// buildNodeWSURL converts an http(s) node base URL into a ws(s) URL, stripping client auth query parameters.
func buildNodeWSURL(baseURL, reqPath, rawQuery string) (string, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	if !isCleanHubPath(reqPath) {
		return "", fmt.Errorf("invalid node ws path %q", reqPath)
	}
	cleanQuery, err := sanitizeNodeQuery(rawQuery)
	if err != nil {
		return "", err
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		u.Scheme = "wss"
	default:
		u.Scheme = "ws"
	}
	u.Path = strings.TrimRight(u.Path, "/") + reqPath
	u.RawQuery = cleanQuery
	return u.String(), nil
}

// bridgeWSToNode upgrades a client WebSocket connection and transparently bridges all frames
// bidirectionally to the target remote LAN node.
func (h *Hub) bridgeWSToNode(w http.ResponseWriter, r *http.Request, node NodeConfig, overridePath string) {
	// Validate WebSocket upgrade headers and Origin BEFORE dialing the remote node with Hub
	// credentials so rejected cross-origin/malformed requests never open upstream WS sessions.
	if !websocket.IsWebSocketUpgrade(r) {
		writeJSONError(w, http.StatusBadRequest, "websocket upgrade required")
		return
	}
	if !proxy.CheckWebSocketOrigin(r) {
		writeJSONError(w, http.StatusForbidden, "websocket origin not allowed")
		return
	}

	reqPath := r.URL.Path
	if overridePath != "" {
		reqPath = overridePath
	}
	upstreamURL, err := buildNodeWSURL(node.BaseURL, reqPath, r.URL.RawQuery)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "invalid node ws url")
		return
	}

	dialHeader := make(http.Header)
	dialHeader.Set(HeaderHubForwarded, "1")
	if node.Token != "" {
		dialHeader.Set(HeaderHubToken, node.Token)
		dialHeader.Set("Authorization", "Bearer "+node.Token)
	}
	if proto := r.Header.Get("Sec-WebSocket-Protocol"); proto != "" {
		dialHeader.Set("Sec-WebSocket-Protocol", proto)
	}
	if al := strings.TrimSpace(r.Header.Get("Accept-Language")); al != "" {
		dialHeader.Set("Accept-Language", al)
	}

	dialer := websocket.Dialer{
		Proxy:             nil, // Direct LAN or in-memory virtual pipe dial
		NetDialContext:    h.dialNodeContext,
		HandshakeTimeout:  5 * time.Second,
		ReadBufferSize:    32 << 10,
		WriteBufferSize:   32 << 10,
		WriteBufferPool:   hubWSWriteBufferPool,
		EnableCompression: false,
	}

	upstreamConn, resp, err := dialer.DialContext(r.Context(), upstreamURL, dialHeader)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		isClientCancel := r.Context().Err() != nil || errors.Is(err, context.Canceled)
		isClient4xx := resp != nil && resp.StatusCode >= 400 && resp.StatusCode < 500
		if !isClientCancel && !isClient4xx {
			h.markNodeError(node.ID, err)
		}
		writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("node %s websocket dial failed: %v", node.Name, err))
		return
	}

	var upgradeHeader http.Header
	if negotiated := strings.TrimSpace(upstreamConn.Subprotocol()); negotiated != "" {
		upgradeHeader = http.Header{"Sec-WebSocket-Protocol": []string{negotiated}}
	}

	deviceID := h.resolveDeviceID(r)
	clientConn, err := hubWSUpgrader.Upgrade(w, r, upgradeHeader)
	if err != nil {
		_ = upstreamConn.Close()
		slog.Warn("[HubWS] Client upgrade failed", "node", node.ID, "path", reqPath, "err", err)
		return
	}
	_ = clientConn.SetCompressionLevel(flate.BestSpeed)

	untrackClient := h.trackWSForDevice(clientConn, deviceID)
	untrackUpstream := h.trackWSForDevice(upstreamConn, deviceID)
	defer untrackClient()
	defer untrackUpstream()
	if deviceID != "" && !h.isDeviceValid(deviceID) {
		_ = clientConn.Close()
		_ = upstreamConn.Close()
		return
	}

	clientConn.SetReadLimit(hubWSMaxMessageBytes)
	upstreamConn.SetReadLimit(hubWSMaxMessageBytes)
	_ = clientConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	_ = upstreamConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	clientConn.SetPongHandler(func(string) error {
		return clientConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	})
	upstreamConn.SetPongHandler(func(string) error {
		return upstreamConn.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
	})

	var clientWriteMu, upstreamWriteMu sync.Mutex
	stopPing := make(chan struct{})
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			close(stopPing)
			_ = clientConn.Close()
			_ = upstreamConn.Close()
		})
	}
	defer closeBoth()

	go func() {
		ticker := time.NewTicker(hubWSPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopPing:
				return
			case <-ticker.C:
				clientWriteMu.Lock()
				_ = clientConn.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
				err1 := clientConn.WriteMessage(websocket.PingMessage, nil)
				clientWriteMu.Unlock()

				upstreamWriteMu.Lock()
				_ = upstreamConn.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
				err2 := upstreamConn.WriteMessage(websocket.PingMessage, nil)
				upstreamWriteMu.Unlock()

				if err1 != nil || err2 != nil {
					closeBoth()
					return
				}
			}
		}
	}()

	pumpFrame := func(src, dst *websocket.Conn, dstWriteMu *sync.Mutex) error {
		mt, reader, err := src.NextReader()
		if err != nil {
			return err
		}
		_ = src.SetReadDeadline(time.Now().Add(hubWSReadTimeout))
		dstWriteMu.Lock()
		_ = dst.SetWriteDeadline(time.Now().Add(hubWSWriteTimeout))
		writer, wErr := dst.NextWriter(mt)
		if wErr == nil {
			bufPtr := hubWSCopyBufferPool.Get().(*[]byte)
			_, wErr = io.CopyBuffer(writer, reader, *bufPtr)
			hubWSCopyBufferPool.Put(bufPtr)
			if closeErr := writer.Close(); wErr == nil {
				wErr = closeErr
			}
		}
		dstWriteMu.Unlock()
		return wErr
	}

	var wg sync.WaitGroup
	wg.Add(2)

	// client -> upstream (streaming zero-full-buffer copy)
	go func() {
		defer wg.Done()
		defer closeBoth()
		for {
			if err := pumpFrame(clientConn, upstreamConn, &upstreamWriteMu); err != nil {
				return
			}
		}
	}()

	// upstream -> client (streaming zero-full-buffer copy)
	go func() {
		defer wg.Done()
		defer closeBoth()
		for {
			if err := pumpFrame(upstreamConn, clientConn, &clientWriteMu); err != nil {
				return
			}
		}
	}()

	wg.Wait()
}
