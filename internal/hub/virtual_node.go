package hub

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
)

type memPipeAddr string

func (a memPipeAddr) Network() string { return "mempipe" }
func (a memPipeAddr) String() string  { return string(a) }

// memPipeListener is an in-memory net.Listener backed by net.Pipe().
// It supports full HTTP/1.1 streaming and WebSocket hijacking (gorilla/websocket)
// with zero OS TCP sockets, zero port conflicts, and zero OS firewall prompts.
type memPipeListener struct {
	addr      memPipeAddr
	conns     chan net.Conn
	closed    chan struct{}
	closeOnce sync.Once
	mu        sync.RWMutex
	isClosed  bool
}

func newMemPipeListener(addr string) *memPipeListener {
	return &memPipeListener{
		addr:   memPipeAddr(addr),
		conns:  make(chan net.Conn, 64),
		closed: make(chan struct{}),
	}
}

func (l *memPipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memPipeListener) Close() error {
	l.closeOnce.Do(func() {
		close(l.closed)
		l.mu.Lock()
		l.isClosed = true
		l.mu.Unlock()
		for {
			select {
			case c := <-l.conns:
				_ = c.Close()
			default:
				return
			}
		}
	})
	return nil
}

func (l *memPipeListener) Addr() net.Addr { return l.addr }

func (l *memPipeListener) DialContext(ctx context.Context) (net.Conn, error) {
	l.mu.RLock()
	if l.isClosed {
		l.mu.RUnlock()
		return nil, net.ErrClosed
	}

	clientConn, serverConn := net.Pipe()
	select {
	case l.conns <- serverConn:
		l.mu.RUnlock()
		return clientConn, nil
	case <-l.closed:
		l.mu.RUnlock()
		_ = clientConn.Close()
		_ = serverConn.Close()
		return nil, net.ErrClosed
	case <-ctx.Done():
		l.mu.RUnlock()
		_ = clientConn.Close()
		_ = serverConn.Close()
		return nil, ctx.Err()
	}
}

type virtualNodeRuntime struct {
	spec     VirtualNodeSpec
	config   NodeConfig
	hostKey  string // lowercase "virtual-<id>.mgy.internal:80"
	listener *memPipeListener
	server   *http.Server
}

func (h *Hub) initVirtualNodes(specs []VirtualNodeSpec) {
	if len(specs) == 0 {
		return
	}
	h.virtualNodes = make(map[string]*virtualNodeRuntime, len(specs))
	h.virtualByHost = make(map[string]*virtualNodeRuntime, len(specs))

	for _, spec := range specs {
		if spec.Handler == nil {
			continue
		}
		id := SanitizeNodeID(spec.ID)
		if id == "" || strings.EqualFold(id, LocalNodeID) {
			continue
		}
		if _, exists := h.virtualNodes[id]; exists {
			continue
		}
		name := strings.TrimSpace(spec.Name)
		if name == "" {
			name = id
		}

		host := "virtual-" + strings.ToLower(id) + ".mgy.internal"
		hostKey := host + ":80"
		token := GenerateNodeToken()
		ln := newMemPipeListener(hostKey)

		inner := spec.Handler
		expectedToken := token
		wrapped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqTok := strings.TrimSpace(r.Header.Get(HeaderHubToken))
			if reqTok == "" {
				if authHdr := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
					reqTok = strings.TrimSpace(authHdr[7:])
				}
			}
			if !ConstantTimeEquals(reqTok, expectedToken) {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized virtual node request")
				return
			}
			r.Header.Set(HeaderHubForwarded, "1")
			dev := &auth.PairedDevice{
				DeviceID:   "admin-local",
				DeviceName: "Hub Virtual Node (" + id + ")",
			}
			inner.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), auth.DeviceContextKey, dev)))
		})

		srv := &http.Server{
			Handler:           wrapped,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}

		cfg := NodeConfig{
			ID:      id,
			Name:    name,
			BaseURL: "http://" + host,
			Token:   token,
			OS:      runtime.GOOS,
			Version: strings.TrimSpace(spec.Version),
			Static:  true,
			Virtual: true,
			Enabled: true,
			AddedAt: time.Now(),
		}

		rt := &virtualNodeRuntime{
			spec:     spec,
			config:   cfg,
			hostKey:  hostKey,
			listener: ln,
			server:   srv,
		}
		h.virtualNodes[id] = rt
		h.virtualByHost[hostKey] = rt

		go func(nodeID string, s *http.Server, l *memPipeListener) {
			if err := s.Serve(l); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				slog.Warn("[Hub] Virtual node HTTP server exited", "node", nodeID, "err", err)
			}
		}(id, srv, ln)
	}
}

func (h *Hub) stopVirtualNodes() {
	for _, rt := range h.virtualNodes {
		if rt.server != nil {
			_ = rt.server.Close()
		}
		if rt.listener != nil {
			_ = rt.listener.Close()
		}
	}
}

// dialNodeContext dials in-process virtual nodes via memPipeListener and real LAN nodes via TCP.
func (h *Hub) dialNodeContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if h != nil && len(h.virtualByHost) > 0 {
		if rt, ok := h.virtualByHost[strings.ToLower(strings.TrimSpace(addr))]; ok && rt != nil && rt.listener != nil {
			return rt.listener.DialContext(ctx)
		}
	}
	return dialNodeTCP(ctx, network, addr)
}

func (h *Hub) isVirtualNode(id string) bool {
	if h == nil || len(h.virtualNodes) == 0 {
		return false
	}
	id = strings.TrimSpace(id)
	if _, ok := h.virtualNodes[id]; ok {
		return true
	}
	for _, rt := range h.virtualNodes {
		if strings.EqualFold(rt.config.ID, id) || strings.EqualFold(rt.config.Name, id) {
			return true
		}
	}
	return false
}

func (h *Hub) lookupNode(id string) (NodeConfig, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return NodeConfig{}, false
	}
	if rt, ok := h.virtualNodes[id]; ok && rt != nil {
		return rt.config, true
	}
	for _, rt := range h.virtualNodes {
		if rt != nil && (strings.EqualFold(rt.config.ID, id) || strings.EqualFold(rt.config.Name, id)) {
			return rt.config, true
		}
	}
	if h.store == nil {
		return NodeConfig{}, false
	}
	return h.store.GetNode(id)
}

func (h *Hub) allNodes() []NodeConfig {
	var out []NodeConfig
	if h.store != nil {
		out = append(out, h.store.ListNodes()...)
	}
	for _, rt := range h.virtualNodes {
		if rt != nil {
			out = append(out, rt.config)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Virtual != out[j].Virtual {
			return out[i].Virtual
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (h *Hub) hasRemoteLANNodes() bool {
	if h.store == nil {
		return false
	}
	for _, n := range h.store.ListNodes() {
		if n.Enabled {
			return true
		}
	}
	return false
}

func (h *Hub) isLocalDualOnly() bool {
	return !h.opts.Headless && len(h.virtualNodes) > 0 && !h.hasRemoteLANNodes()
}

// IsLocalDualMode reports whether this Hub was constructed solely as a single-machine
// dual-upstream aggregator (Desktop + in-process virtual CLI node, no LAN Hub cluster).
func (h *Hub) IsLocalDualMode() bool {
	return h != nil && h.opts.LocalDualMode
}

// shouldPrefixNode reports whether workspace/project names from nodeID should carry a "[Name] " prefix.
// In single-machine dual-upstream mode (Desktop + local CLI only), Desktop stays unprefixed for zero
// visual noise while CLI entries carry "[CLI] ". When remote LAN nodes exist, all nodes are prefixed.
func (h *Hub) shouldPrefixNode(nodeID string) bool {
	if !h.isMultiNode() {
		return false
	}
	if nodeID == LocalNodeID && h.isLocalDualOnly() {
		return false
	}
	return true
}

func (h *Hub) virtualNodeHealthy(id string) (bool, bool) {
	rt, ok := h.virtualNodes[id]
	if !ok || rt == nil {
		return false, false
	}
	if rt.spec.Inspector != nil {
		cur := rt.spec.Inspector.Current()
		return cur != nil && cur.IsHealthy && cur.Port > 0, true
	}
	return false, false
}

// IngestVirtualNodeEvent dispatches push alerts, Live Activity updates, and list changes from an
// in-process virtual node directly into Hub without any HTTP round-trip.
func (h *Hub) IngestVirtualNodeEvent(nodeID string, ev NodeEventPayload) {
	if h == nil {
		return
	}
	rt, ok := h.virtualNodes[strings.TrimSpace(nodeID)]
	if !ok || rt == nil {
		return
	}
	ev.NodeID = rt.config.ID
	if strings.TrimSpace(ev.NodeName) == "" {
		ev.NodeName = rt.config.Name
	}
	h.dispatchNodeEvent(rt.config, ev)
}

type virtualPushRelaySender struct {
	hub    *Hub
	nodeID string
}

func (s *virtualPushRelaySender) Send(_ context.Context, payload notifier.PushPayload) error {
	ev := NodeEventPayload{
		Type:      "push",
		CascadeID: payload.CascadeID,
		Title:     payload.Title,
		Subtitle:  payload.Subtitle,
		Body:      payload.Body,
		URL:       payload.URL,
		Level:     payload.Level,
		Sound:     payload.Sound,
		Category:  payload.Category,
		Silent:    payload.Silent,
		Action:    payload.Action,
		Meta:      payload.Meta.Clone(),
	}
	if payload.Localize != nil {
		ev.Localized = make(map[string][2]string, len(i18n.AllLocales()))
		for _, lang := range i18n.AllLocales() {
			t, b := payload.Localize(lang)
			ev.Localized[lang] = [2]string{t, b}
		}
	}
	if payload.LocalizeSubtitle != nil {
		ev.LocalizedSubtitles = make(map[string]string, len(i18n.AllLocales()))
		for _, lang := range i18n.AllLocales() {
			if sub := strings.TrimSpace(payload.LocalizeSubtitle(lang)); sub != "" {
				ev.LocalizedSubtitles[lang] = sub
			}
		}
	}
	s.hub.IngestVirtualNodeEvent(s.nodeID, ev)
	return nil
}

// AttachVirtualNodeNotifier wires a virtual node's relay-only Notifier so all push alerts,
// Live Activity updates, and Web Alert broadcasts flow directly through Hub's main Notifier
// with clean "[NodeName] " attribution.
func (h *Hub) AttachVirtualNodeNotifier(nodeID string, vp *proxy.Proxy, vn *notifier.Notifier) {
	if h == nil || vn == nil {
		return
	}
	rt, ok := h.virtualNodes[strings.TrimSpace(nodeID)]
	if !ok || rt == nil {
		return
	}
	nodeName := rt.config.Name

	emitLive := func(details *proxy.TrajectoryDetails, existingOnly bool) {
		if details == nil || details.CascadeID == "" {
			return
		}
		trimmed := *details
		trimmed.Steps = nil
		trimmed.AllMessages = nil
		trimmed.QueuedMessages = nil
		h.IngestVirtualNodeEvent(rt.config.ID, NodeEventPayload{
			Type:         "live_activity",
			CascadeID:    trimmed.CascadeID,
			Details:      &trimmed,
			ExistingOnly: existingOnly,
		})
	}

	vn.EnableHubRelay(
		&virtualPushRelaySender{hub: h, nodeID: rt.config.ID},
		func(details *proxy.TrajectoryDetails) {
			emitLive(details, false)
		},
		func(cascadeID, title, state string, totalSteps int) {
			if cascadeID == "" {
				return
			}
			h.IngestVirtualNodeEvent(rt.config.ID, NodeEventPayload{
				Type:       "live_activity_end",
				CascadeID:  cascadeID,
				Title:      title,
				EndState:   state,
				TotalSteps: totalSteps,
			})
		},
	)
	vn.SetHubExistingLiveUpdateHook(func(details *proxy.TrajectoryDetails) {
		emitLive(details, true)
	})
	vn.SetHubLiveEndImmediateHook(func(cascadeID, title, state string, totalSteps int) {
		if cascadeID == "" {
			return
		}
		h.IngestVirtualNodeEvent(rt.config.ID, NodeEventPayload{
			Type:       "live_activity_end",
			CascadeID:  cascadeID,
			Title:      title,
			EndState:   state,
			TotalSteps: totalSteps,
			Immediate:  true,
		})
	})
	vn.SetHubCascadeReadHook(func(cascadeID string, readAt time.Time) {
		if cascadeID == "" {
			return
		}
		var readAtNano int64
		if !readAt.IsZero() {
			readAtNano = readAt.UnixNano()
		}
		h.IngestVirtualNodeEvent(rt.config.ID, NodeEventPayload{
			Type:           "cascade_read",
			CascadeID:      cascadeID,
			ReadAtUnixNano: readAtNano,
		})
	})

	vn.SetWebAlertSink(func(kind, cascadeID, title, body string) {
		if vp == nil {
			h.BroadcastAlertEventWithMeta(kind, cascadeID, title, body, "", prefixWorkspaceWithNode(nodeName, ""), "", 0)
			return
		}
		enriched := vp.EnrichAlert(kind, cascadeID, title, body)
		wsName := enriched.WorkspaceName
		if h.shouldPrefixNode(rt.config.ID) {
			wsName = prefixWorkspaceWithNode(nodeName, wsName)
		}
		h.BroadcastAlertEventWithMeta(
			enriched.Kind,
			enriched.CascadeID,
			enriched.Title,
			enriched.Body,
			enriched.ConversationTitle,
			wsName,
			enriched.Summary,
			enriched.StepCount,
		)
	})
}
