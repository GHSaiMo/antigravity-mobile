package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

type nodeWatcherEntry struct {
	baseURL string
	token   string
	cancel  context.CancelFunc
}

const (
	maxHubCascadeIndexCap   = 10000
	maxHubWorkspaceIndexCap = 2048
	maxHubProjectIDIndexCap = 4096
	maxHubTaskIndexCap      = 4096
	maxHubAttachmentsCap    = 2048
	maxHubVerifyCooldownCap = 1024
	maxHubVerifyConcurrency = 4
	maxHubProbeNegCacheCap  = 2048
	maxHubTrajAggCacheCap   = 16
	hubProbeNegativeTTL     = 5 * time.Second
	hubTrajAggCacheTTL      = 15 * time.Second
)

// hubNodeGraceTTL bounds how long a Hub node's last-known-good summary list is softly
// retained during a transient single-poll timeout/5xx so that node's conversations do not
// flash out of the aggregated list. Still sets X-Hub-Partial-Nodes and skips agg cache.
var hubNodeGraceTTL = 45 * time.Second

type hubNodeGoodKey struct {
	nodeID          string
	excludeArchived bool
}

type hubNodeGoodSnapshot struct {
	nodeName      string
	respBytes     []byte
	archivedCount *int
	savedAt       time.Time
}

type localAttachmentEntry struct {
	local      proxy.Attachment
	replicated map[string]proxy.Attachment // nodeID -> remote attachment metadata
	lastAccess int64
}

type trajAggCacheKey struct {
	rev             uint64
	filter          string
	excludeArchived bool
	stripIsUnread   bool
	nodesSig        string
	bodyKey         string
}

type trajAggSnapshot struct {
	key           trajAggCacheKey
	respBytes     []byte
	etag          string
	archivedCount int
	failedNodes   string
	expiresAt     time.Time
}

type trajAggFlight struct {
	done chan struct{}
	snap *trajAggSnapshot
	err  error
}

type refreshIndexFlight struct {
	done chan struct{}
}

type probeOwnerFlight struct {
	done           chan struct{}
	nodeID         string
	found          bool
	hadNodeFailure bool
}

type probeNegEntry struct {
	rev       uint64
	expiresAt time.Time
}

// Hub aggregates a local optional Antigravity gateway and any number of LAN mgy nodes
// behind one unified gateway endpoint (single QR pairing, auth, E2EE, tunnel, and push).
type Hub struct {
	opts    Options
	store   *Store
	hubID   string
	hubName string

	rootCtx    context.Context
	rootCancel context.CancelFunc

	transport    *http.Transport
	probeClient  *http.Client
	listClient   *http.Client
	rpcClient    *http.Client
	streamClient *http.Client
	probeTimeout time.Duration
	listTimeout  time.Duration

	stateMu    sync.RWMutex
	nodeStates map[string]NodeStatus

	discMu       sync.RWMutex
	discovered   map[string]DiscoveredNode
	probeTrigger chan struct{}

	verifyMu       sync.Mutex
	verifyCooldown map[string]hubVerifyWindow
	verifyInflight int
	registerRL     *auth.RateLimiter

	indexMu        sync.RWMutex
	indexSeq       int64
	cascadeIndex   map[string]string          // cascadeID -> nodeID ("local" or remote node ID)
	cascadeSeen    map[string]int64           // cascadeID -> touch seq for bounded LRU eviction
	workspaceIndex map[string]map[string]bool // normalized workspace path/URI -> set of nodeIDs
	workspaceSeen  map[string]int64
	projectIDIndex map[string]string // raw projectID -> nodeID
	projectIDSeen  map[string]int64
	taskIndex      map[string]string // taskID/logURI -> nodeID
	taskSeen       map[string]int64
	attachments    map[string]*localAttachmentEntry

	trajAggMu      sync.Mutex
	trajAggCache   map[trajAggCacheKey]*trajAggSnapshot
	trajAggFlights map[trajAggCacheKey]*trajAggFlight

	nodeLastGoodMu sync.Mutex
	nodeLastGood   map[hubNodeGoodKey]*hubNodeGoodSnapshot

	refreshMu     sync.Mutex
	refreshFlight *refreshIndexFlight

	probeMu      sync.Mutex
	probeFlights map[string]*probeOwnerFlight
	probeNeg     map[string]probeNegEntry

	events hubEventsBroadcaster

	watchMu      sync.Mutex
	nodeWatchers map[string]nodeWatcherEntry

	wsMu    sync.Mutex
	wsConns map[*websocket.Conn]string

	virtualNodes  map[string]*virtualNodeRuntime // nodeID -> in-process virtual node
	virtualByHost map[string]*virtualNodeRuntime // lowercase host:port -> virtual node
}

// NewHub creates a configured Hub instance. Call Start() to begin discovery, health probing, and event fan-in.
func NewHub(opts Options) (*Hub, error) {
	var (
		store *Store
		err   error
	)
	if opts.LocalDualMode {
		store = NewEphemeralStore()
	} else {
		store, err = NewStore(opts.DataDir, opts.Secret)
		if err != nil {
			return nil, err
		}
	}

	probeTimeout := opts.ProbeTimeout
	if probeTimeout <= 0 {
		probeTimeout = DefaultProbeTimeout
	}
	listTimeout := opts.ListTimeout
	if listTimeout <= 0 {
		listTimeout = DefaultListTimeout
	}
	if opts.ProbeInterval <= 0 {
		opts.ProbeInterval = DefaultProbeInterval
	}

	hubID := strings.TrimSpace(opts.HubID)
	if hubID == "" {
		hubID = "hub-" + randomHex(6)
	}
	hubName := strings.TrimSpace(opts.HubName)
	if hubName == "" {
		hubName = "Multigravity Hub"
	}

	rootCtx, rootCancel := context.WithCancel(context.Background())

	h := &Hub{
		opts:           opts,
		store:          store,
		hubID:          hubID,
		hubName:        hubName,
		rootCtx:        rootCtx,
		rootCancel:     rootCancel,
		probeTimeout:   probeTimeout,
		listTimeout:    listTimeout,
		nodeStates:     make(map[string]NodeStatus),
		discovered:     make(map[string]DiscoveredNode),
		probeTrigger:   make(chan struct{}, 1),
		verifyCooldown: make(map[string]hubVerifyWindow),
		registerRL:     auth.NewRateLimiter(),
		cascadeIndex:   make(map[string]string),
		cascadeSeen:    make(map[string]int64),
		workspaceIndex: make(map[string]map[string]bool),
		workspaceSeen:  make(map[string]int64),
		projectIDIndex: make(map[string]string),
		projectIDSeen:  make(map[string]int64),
		taskIndex:      make(map[string]string),
		taskSeen:       make(map[string]int64),
		attachments:    make(map[string]*localAttachmentEntry),
		trajAggCache:   make(map[trajAggCacheKey]*trajAggSnapshot),
		trajAggFlights: make(map[trajAggCacheKey]*trajAggFlight),
		nodeLastGood:   make(map[hubNodeGoodKey]*hubNodeGoodSnapshot),
		probeFlights:   make(map[string]*probeOwnerFlight),
		probeNeg:       make(map[string]probeNegEntry),
		nodeWatchers:   make(map[string]nodeWatcherEntry),
		wsConns:        make(map[*websocket.Conn]string),
	}

	tr := newNodeTransportWithDialer(h.dialNodeContext)
	h.transport = tr
	h.probeClient = &http.Client{Transport: tr, Timeout: probeTimeout + 200*time.Millisecond, CheckRedirect: rejectAllRedirects}
	h.listClient = &http.Client{Transport: tr, Timeout: listTimeout + 300*time.Millisecond, CheckRedirect: rejectAllRedirects}
	h.rpcClient = &http.Client{Transport: tr, Timeout: 30 * time.Second, CheckRedirect: rejectAllRedirects}
	h.streamClient = &http.Client{Transport: tr, Timeout: 0, CheckRedirect: rejectAllRedirects}

	h.initVirtualNodes(opts.VirtualNodes)

	// Register CLI-supplied static nodes (idempotent upsert).
	for _, rawSpec := range opts.StaticNodes {
		for _, part := range strings.Split(rawSpec, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			nc, parseErr := ParseStaticNodeSpec(part)
			if parseErr != nil {
				slog.Warn("[Hub] Ignoring invalid static node spec", "spec", redactStaticNodeSpec(part), "err", parseErr)
				continue
			}
			if _, err := store.UpsertNode(nc); err != nil {
				slog.Warn("[Hub] Failed to store static node", "spec", redactStaticNodeSpec(part), "err", err)
			}
		}
	}

	return h, nil
}

// Store returns the underlying persistent node store.
func (h *Hub) Store() *Store { return h.store }

// Secret returns the Hub cluster shared secret.
func (h *Hub) Secret() string { return h.store.Secret() }

// JoinCode returns the current interactive LAN join code.
func (h *Hub) JoinCode() string { return h.store.JoinCode() }

// HubName returns the Hub's display name.
func (h *Hub) HubName() string { return h.hubName }

// Headless reports whether local Antigravity LS is disabled.
func (h *Hub) Headless() bool { return h.opts.Headless }

// Start launches LAN UDP discovery, periodic node health probes, and event fan-in watchers.
func (h *Hub) Start(ctx context.Context) {
	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				h.Stop()
			case <-h.rootCtx.Done():
			}
		}()
	}

	if !h.opts.LocalDualMode {
		h.startHubDiscovery(h.rootCtx)
	}

	// Bridge local proxy summary updates into unified Hub events (if not headless).
	if !h.opts.Headless && h.opts.Proxy != nil {
		go func() {
			wake, unsub := h.opts.Proxy.SubscribeSummaryUpdates()
			defer unsub()
			for {
				select {
				case <-h.rootCtx.Done():
					return
				case <-wake:
					h.BumpEvents()
				}
			}
		}()
	}

	// Bridge in-process virtual node summary updates into unified Hub events immediately.
	for _, rt := range h.virtualNodes {
		if rt != nil && rt.spec.Proxy != nil {
			go func(vp *proxy.Proxy) {
				wake, unsub := vp.SubscribeSummaryUpdates()
				defer unsub()
				for {
					select {
					case <-h.rootCtx.Done():
						return
					case <-wake:
						h.BumpEvents()
					}
				}
			}(rt.spec.Proxy)
		}
	}

	// Initial probe + background health probe loop.
	go func() {
		h.ProbeAllNodes(h.rootCtx)
		ticker := time.NewTicker(h.opts.ProbeInterval)
		defer ticker.Stop()
		for {
			select {
			case <-h.rootCtx.Done():
				return
			case <-ticker.C:
				h.ProbeAllNodes(h.rootCtx)
			}
		}
	}()
}

// Stop shuts down background discovery, health probes, event watchers, and open bridged WebSockets.
func (h *Hub) Stop() {
	h.rootCancel()
	if h.registerRL != nil {
		h.registerRL.Close()
	}

	h.watchMu.Lock()
	for id, entry := range h.nodeWatchers {
		if entry.cancel != nil {
			entry.cancel()
		}
		delete(h.nodeWatchers, id)
	}
	h.watchMu.Unlock()

	h.wsMu.Lock()
	conns := make([]*websocket.Conn, 0, len(h.wsConns))
	for c := range h.wsConns {
		conns = append(conns, c)
	}
	h.wsConns = make(map[*websocket.Conn]string)
	h.wsMu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}

	if h.transport != nil {
		h.transport.CloseIdleConnections()
	}
	h.stopVirtualNodes()
}

func (h *Hub) resolveDeviceID(r *http.Request) string {
	if h == nil || r == nil || h.opts.DeviceIDResolver == nil {
		return ""
	}
	return strings.TrimSpace(h.opts.DeviceIDResolver(r))
}

// isUnpairedLANCaller reports whether r carries a synthetic unpaired TrustLAN identity ("lan-*")
// without a verified paired device credential or admin token.
func (h *Hub) isUnpairedLANCaller(r *http.Request) bool {
	if r == nil {
		return false
	}
	devID := h.resolveDeviceID(r)
	if devID == "" {
		if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
			devID = strings.TrimSpace(dev.DeviceID)
		}
	}
	if !strings.HasPrefix(devID, "lan-") {
		return false
	}
	if tok := auth.ExtractToken(r); tok != "" {
		if adminTok := strings.TrimSpace(auth.GetAdminToken()); adminTok != "" && auth.ConstantTimeTokenEquals(tok, adminTok) {
			return false
		}
	}
	return true
}

// desktopUpdateApplySubpath is a sub-route under the manifest-tracked /gateway/desktop prefix.
const desktopUpdateApplySubpath = "/gateway/desktop/update/apply"

// rejectUnpairedLANRestrictedRoute enforces pairing-required guards before Hub or virtual-node
// forwarding can strip synthetic "lan-*" identities behind X-Mgy-Hub-Token / admin-local.
func (h *Hub) rejectUnpairedLANRestrictedRoute(w http.ResponseWriter, r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	// Check route/method first (O(1), zero allocations) so normal Hub traffic does not
	// invoke DeviceIDResolver / token extraction / AuthStore lookups on every request.
	path := r.URL.Path
	switch path {
	case "/gateway/upstream/stop":
		if r.Method != http.MethodPost || !h.isUnpairedLANCaller(r) {
			return false
		}
		writeJSON(w, http.StatusForbidden, proxy.UpstreamStopResponse{
			OK:      false,
			Code:    "pairing_required",
			Error:   "pairing_required",
			Message: "forbidden: pairing required to remotely quit Antigravity",
		})
		return true
	case "/gateway/upstream/launch":
		if r.Method != http.MethodPost || !h.isUnpairedLANCaller(r) {
			return false
		}
		writeJSON(w, http.StatusForbidden, proxy.UpstreamLaunchResponse{
			OK:      false,
			Code:    "pairing_required",
			Error:   "pairing_required",
			Message: "forbidden: pairing required to launch Antigravity",
		})
		return true
	case desktopUpdateApplySubpath:
		if r.Method != http.MethodPost || !h.isUnpairedLANCaller(r) {
			return false
		}
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok":      false,
			"code":    "pairing_required",
			"error":   "pairing_required",
			"message": "forbidden: pairing required to apply desktop updates",
		})
		return true
	case "/api/v1/cockpit/switch", "/api/v1/cockpit/claim-banked-reset", "/api/v1/cockpit/auto-switch",
		"/api/v1/cockpit/quota-warmup", "/api/v1/cockpit/quota-warmup/trigger":
		if r.Method == http.MethodGet || r.Method == http.MethodHead || !h.isUnpairedLANCaller(r) {
			return false
		}
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": "forbidden: pairing required",
			"code":  "PAIRING_REQUIRED",
		})
		return true
	}
	return false
}

// isCurrentEnabledNode reports whether node still matches the currently registered,
// enabled configuration for node.ID (same BaseURL and Token).
func (h *Hub) isCurrentEnabledNode(node NodeConfig) bool {
	cur, ok := h.lookupNode(node.ID)
	return ok && cur.Enabled && cur.BaseURL == node.BaseURL && cur.Token == node.Token
}

func (h *Hub) isDeviceValid(deviceID string) bool {
	if h == nil || h.opts.DeviceValidator == nil {
		return true
	}
	return h.opts.DeviceValidator(strings.TrimSpace(deviceID))
}

func (h *Hub) trackWS(c *websocket.Conn) func() {
	return h.trackWSForDevice(c, "")
}

func (h *Hub) trackWSForDevice(c *websocket.Conn, deviceID string) func() {
	deviceID = strings.TrimSpace(deviceID)
	h.wsMu.Lock()
	if h.wsConns == nil {
		h.wsConns = make(map[*websocket.Conn]string)
	}
	h.wsConns[c] = deviceID
	h.wsMu.Unlock()
	return func() {
		h.wsMu.Lock()
		delete(h.wsConns, c)
		h.wsMu.Unlock()
	}
}

// HasActiveDeviceConnection reports whether deviceID currently holds any live Hub WebSocket
// connection (unified /gateway/events or bridged stream).
func (h *Hub) HasActiveDeviceConnection(deviceID string) bool {
	deviceID = strings.TrimSpace(deviceID)
	if h == nil || deviceID == "" {
		return false
	}
	h.wsMu.Lock()
	defer h.wsMu.Unlock()
	for _, dev := range h.wsConns {
		if dev == deviceID {
			return true
		}
	}
	return false
}

// DisconnectDevice immediately closes all Hub-hosted WebSocket connections belonging to deviceID.
func (h *Hub) DisconnectDevice(deviceID string) int {
	deviceID = strings.TrimSpace(deviceID)
	if h == nil || deviceID == "" {
		return 0
	}
	h.wsMu.Lock()
	var targets []*websocket.Conn
	for c, dev := range h.wsConns {
		if dev == deviceID {
			targets = append(targets, c)
			delete(h.wsConns, c)
		}
	}
	h.wsMu.Unlock()
	for _, c := range targets {
		_ = c.Close()
	}
	return len(targets)
}

// DisconnectAllWS immediately closes all Hub-hosted WebSocket connections (used on ClearAll devices).
func (h *Hub) DisconnectAllWS() int {
	if h == nil {
		return 0
	}
	h.wsMu.Lock()
	targets := make([]*websocket.Conn, 0, len(h.wsConns))
	for c := range h.wsConns {
		targets = append(targets, c)
	}
	h.wsConns = make(map[*websocket.Conn]string)
	h.wsMu.Unlock()
	for _, c := range targets {
		_ = c.Close()
	}
	return len(targets)
}

func (h *Hub) localLSHealthy() bool {
	if h.opts.Headless || h.opts.Inspector == nil {
		return false
	}
	cur := h.opts.Inspector.Current()
	return cur != nil && cur.IsHealthy && cur.Port > 0
}

// HasAnyHealthyNode reports whether local LS (non-headless), any virtual node, or any enabled remote node has a healthy LS.
func (h *Hub) HasAnyHealthyNode() bool {
	if h.localLSHealthy() {
		return true
	}
	for id := range h.virtualNodes {
		if healthy, ok := h.virtualNodeHealthy(id); ok && healthy {
			return true
		}
	}
	h.stateMu.RLock()
	defer h.stateMu.RUnlock()
	for _, st := range h.nodeStates {
		if st.Enabled && st.Online && st.LSHealthy {
			return true
		}
	}
	return false
}

// ProbeAllNodes concurrently probes all registered remote and virtual nodes and ensures event watchers for online nodes.
func (h *Hub) ProbeAllNodes(ctx context.Context) {
	nodes := h.allNodes()
	if len(nodes) == 0 {
		return
	}
	var wg sync.WaitGroup
	changed := false
	var changedMu sync.Mutex

	for _, n := range nodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			st := h.probeNode(ctx, node)

			h.stateMu.Lock()
			cur, exists := h.lookupNode(node.ID)
			if !exists || cur.BaseURL != node.BaseURL || cur.Token != node.Token {
				h.stateMu.Unlock()
				if !exists {
					h.stopRemoteEventWatcher(node.ID)
				}
				return
			}
			if !cur.Enabled {
				st.Enabled = false
				st.Online = false
				st.LSHealthy = false
				if st.LastError == "" {
					st.LastError = "disabled"
				}
			}
			prev, hadPrev := h.nodeStates[node.ID]
			st.CascadeCount = prev.CascadeCount
			h.nodeStates[node.ID] = st
			h.stateMu.Unlock()

			if !cur.Enabled {
				h.stopRemoteEventWatcher(node.ID)
			} else if st.Online {
				h.ensureRemoteEventWatcher(cur)
			}
			if !hadPrev || prev.Online != st.Online || prev.LSHealthy != st.LSHealthy {
				changedMu.Lock()
				changed = true
				changedMu.Unlock()
			}
		}(n)
	}
	wg.Wait()

	if changed {
		h.BumpEvents()
	}
}

func (h *Hub) probeNodeAndRefresh(node NodeConfig) {
	st := h.probeNode(h.rootCtx, node)
	h.stateMu.Lock()
	cur, exists := h.lookupNode(node.ID)
	if !exists || cur.BaseURL != node.BaseURL || cur.Token != node.Token {
		h.stateMu.Unlock()
		if !exists {
			h.stopRemoteEventWatcher(node.ID)
		}
		return
	}
	if !cur.Enabled {
		st.Enabled = false
		st.Online = false
		st.LSHealthy = false
		if st.LastError == "" {
			st.LastError = "disabled"
		}
	}
	prev := h.nodeStates[node.ID]
	st.CascadeCount = prev.CascadeCount
	h.nodeStates[node.ID] = st
	h.stateMu.Unlock()
	if !cur.Enabled {
		h.stopRemoteEventWatcher(node.ID)
	} else if st.Online {
		h.ensureRemoteEventWatcher(cur)
	}
	h.BumpEvents()
}

func (h *Hub) markNodeError(nodeID string, err error) {
	h.stateMu.Lock()
	cur, ok := h.lookupNode(nodeID)
	if !ok || !cur.Enabled {
		h.stateMu.Unlock()
		return
	}
	st := h.nodeStates[nodeID]
	wasOnline := st.Online
	st.ID = nodeID
	st.Online = false
	st.LSHealthy = false
	if err != nil {
		st.LastError = err.Error()
	}
	h.nodeStates[nodeID] = st
	h.stateMu.Unlock()
	if wasOnline {
		h.BumpEvents()
	}
}

func (h *Hub) updateNodeDesktopState(nodeID string, lsHealthy bool) {
	h.stateMu.Lock()
	cur, exists := h.lookupNode(nodeID)
	if !exists || !cur.Enabled {
		h.stateMu.Unlock()
		return
	}
	st, ok := h.nodeStates[nodeID]
	if ok && st.Enabled && st.LSHealthy != lsHealthy {
		st.LSHealthy = lsHealthy
		st.Online = true
		st.LastSeen = time.Now()
		h.nodeStates[nodeID] = st
		h.stateMu.Unlock()
		h.BumpEvents()
		return
	}
	h.stateMu.Unlock()
}

// ValidateHubAuthToken checks whether an incoming token belongs to a registered node (used by AuthPolicy).
func (h *Hub) ValidateHubAuthToken(token string) (string, bool) {
	if node, ok := h.store.ValidateNodeToken(token); ok {
		return "hub-node:" + node.ID, true
	}
	return "", false
}

// isOwnerNodeActive reports whether ownerID refers to an active local or enabled remote node.
func (h *Hub) isOwnerNodeActive(ownerID string) bool {
	if ownerID == "" {
		return false
	}
	if ownerID == LocalNodeID {
		return !h.opts.Headless
	}
	n, ok := h.lookupNode(ownerID)
	return ok && n.Enabled
}

// activeNodeSetSnapshot captures currently active node IDs outside indexMu so batch
// indexing never acquires store.mu repeatedly inside indexMu.Lock().
func (h *Hub) activeNodeSetSnapshot() map[string]bool {
	active := make(map[string]bool, 8)
	if !h.opts.Headless {
		active[LocalNodeID] = true
	}
	for _, n := range h.allNodes() {
		if n.Enabled {
			active[n.ID] = true
		}
	}
	return active
}

func evictOldestFromSeqMap[V any](m map[string]V, seen map[string]int64, capLimit int) {
	if capLimit <= 0 || len(m) <= capLimit {
		return
	}
	type seqEntry struct {
		key string
		seq int64
	}
	items := make([]seqEntry, 0, len(m))
	for k := range m {
		items = append(items, seqEntry{key: k, seq: seen[k]})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].seq < items[j].seq })
	drop := len(m) - capLimit
	if minDrop := capLimit / 10; minDrop > drop {
		drop = minDrop
	}
	if drop > len(items) {
		drop = len(items)
	}
	for i := 0; i < drop; i++ {
		delete(m, items[i].key)
		delete(seen, items[i].key)
	}
}

func (h *Hub) indexCascadeLocked(cascadeID, nodeID string, activeNodes map[string]bool) bool {
	cid := strings.TrimSpace(cascadeID)
	nid := strings.TrimSpace(nodeID)
	if cid == "" || nid == "" {
		return false
	}
	if existing, ok := h.cascadeIndex[cid]; ok && existing != nid {
		ownerActive := false
		if activeNodes != nil {
			ownerActive = activeNodes[existing]
		} else {
			ownerActive = h.isOwnerNodeActive(existing)
		}
		if ownerActive {
			slog.Warn("[Hub] Blocked cascade routing overwrite by non-owner node",
				"cascade_id", cid, "existing_owner", existing, "claimed_by", nid)
			return false
		}
	}
	if h.cascadeIndex == nil {
		h.cascadeIndex = make(map[string]string)
	}
	if h.cascadeSeen == nil {
		h.cascadeSeen = make(map[string]int64)
	}
	h.indexSeq++
	h.cascadeIndex[cid] = nid
	h.cascadeSeen[cid] = h.indexSeq
	evictOldestFromSeqMap(h.cascadeIndex, h.cascadeSeen, maxHubCascadeIndexCap)
	return true
}

func (h *Hub) indexWorkspaceLocked(rawURI, nodeID string) {
	norm := normalizeWorkspaceKey(rawURI)
	if norm == "" || nodeID == "" {
		return
	}
	if h.workspaceIndex == nil {
		h.workspaceIndex = make(map[string]map[string]bool)
	}
	if h.workspaceSeen == nil {
		h.workspaceSeen = make(map[string]int64)
	}
	set := h.workspaceIndex[norm]
	if set == nil {
		set = make(map[string]bool)
		h.workspaceIndex[norm] = set
	}
	set[nodeID] = true
	h.indexSeq++
	h.workspaceSeen[norm] = h.indexSeq
	evictOldestFromSeqMap(h.workspaceIndex, h.workspaceSeen, maxHubWorkspaceIndexCap)
}

func (h *Hub) indexProjectIDLocked(projectID, nodeID string, activeNodes map[string]bool) bool {
	pid := strings.TrimSpace(projectID)
	nid := strings.TrimSpace(nodeID)
	if pid == "" || nid == "" {
		return false
	}
	if existing, ok := h.projectIDIndex[pid]; ok && existing != nid {
		ownerActive := false
		if activeNodes != nil {
			ownerActive = activeNodes[existing]
		} else {
			ownerActive = h.isOwnerNodeActive(existing)
		}
		if ownerActive {
			return false
		}
	}
	if h.projectIDIndex == nil {
		h.projectIDIndex = make(map[string]string)
	}
	if h.projectIDSeen == nil {
		h.projectIDSeen = make(map[string]int64)
	}
	h.indexSeq++
	h.projectIDIndex[pid] = nid
	h.projectIDSeen[pid] = h.indexSeq
	evictOldestFromSeqMap(h.projectIDIndex, h.projectIDSeen, maxHubProjectIDIndexCap)
	return true
}

func (h *Hub) indexTaskLocked(key, nodeID string, activeNodes map[string]bool) bool {
	key = strings.TrimSpace(key)
	nid := strings.TrimSpace(nodeID)
	if key == "" || nid == "" {
		return false
	}
	if existing, ok := h.taskIndex[key]; ok && existing != nid {
		ownerActive := false
		if activeNodes != nil {
			ownerActive = activeNodes[existing]
		} else {
			ownerActive = h.isOwnerNodeActive(existing)
		}
		if ownerActive {
			slog.Warn("[Hub] Blocked task routing overwrite by non-owner node",
				"task_key", key, "existing_owner", existing, "claimed_by", nid)
			return false
		}
	}
	if h.taskIndex == nil {
		h.taskIndex = make(map[string]string)
	}
	if h.taskSeen == nil {
		h.taskSeen = make(map[string]int64)
	}
	h.indexSeq++
	h.taskIndex[key] = nid
	h.taskSeen[key] = h.indexSeq
	evictOldestFromSeqMap(h.taskIndex, h.taskSeen, maxHubTaskIndexCap)
	return true
}

func (h *Hub) aggregationNodeRank(nodeID string) int {
	if nodeID == LocalNodeID {
		return 0
	}
	if _, isVirtual := h.virtualNodes[nodeID]; isVirtual {
		return 1
	}
	return 2
}

func (h *Hub) indexSummaryMetadataLocked(cid string, summary map[string]any, nodeID string, activeNodes map[string]bool) bool {
	if !h.indexCascadeLocked(cid, nodeID, activeNodes) {
		return false
	}
	if summary == nil {
		return true
	}
	if bp, _ := summary["branchParentId"].(string); bp != "" {
		h.indexCascadeLocked(bp, nodeID, activeNodes)
	}
	if ann, ok := summary["annotations"].(map[string]any); ok {
		if rawIDs, ok := ann["sideQuestionCascadeIds"].([]any); ok {
			for _, rawID := range rawIDs {
				if sid, _ := rawID.(string); sid != "" {
					h.indexCascadeLocked(sid, nodeID, activeNodes)
				}
			}
		}
	}
	if meta, ok := summary["trajectoryMetadata"].(map[string]any); ok {
		if p, _ := meta["parentConversationId"].(string); p != "" {
			h.indexCascadeLocked(p, nodeID, activeNodes)
		}
		if root, _ := meta["rootConversationId"].(string); root != "" {
			h.indexCascadeLocked(root, nodeID, activeNodes)
		}
		if pid, _ := meta["projectId"].(string); pid != "" {
			h.indexProjectIDLocked(pid, nodeID, activeNodes)
		}
		if uris, ok := meta["workspaceUris"].([]any); ok {
			for _, u := range uris {
				if us, _ := u.(string); us != "" {
					h.indexWorkspaceLocked(us, nodeID)
				}
			}
		}
	}
	if workspaces, ok := summary["workspaces"].([]any); ok {
		for _, ws := range workspaces {
			if wm, ok := ws.(map[string]any); ok {
				if u, _ := wm["workspaceFolderAbsoluteUri"].(string); u != "" {
					h.indexWorkspaceLocked(u, nodeID)
				}
			}
		}
	}
	return true
}

func (h *Hub) recordAttachmentLocked(id string, localAtt proxy.Attachment, nodeID string, remoteAtt proxy.Attachment) {
	if id == "" {
		return
	}
	if h.attachments == nil {
		h.attachments = make(map[string]*localAttachmentEntry)
	}
	entry := h.attachments[id]
	if entry == nil {
		entry = &localAttachmentEntry{replicated: make(map[string]proxy.Attachment)}
		h.attachments[id] = entry
	}
	if localAtt.ID != "" || localAtt.Path != "" {
		entry.local = localAtt
	}
	if nodeID != "" && (remoteAtt.ID != "" || remoteAtt.Path != "") {
		entry.replicated[nodeID] = remoteAtt
	}
	h.indexSeq++
	entry.lastAccess = h.indexSeq

	if len(h.attachments) > maxHubAttachmentsCap {
		type attAge struct {
			id  string
			seq int64
		}
		items := make([]attAge, 0, len(h.attachments))
		for k, v := range h.attachments {
			var seq int64
			if v != nil {
				seq = v.lastAccess
			}
			items = append(items, attAge{id: k, seq: seq})
		}
		sort.Slice(items, func(i, j int) bool { return items[i].seq < items[j].seq })
		drop := len(items) - maxHubAttachmentsCap
		if minDrop := maxHubAttachmentsCap / 10; minDrop > drop {
			drop = minDrop
		}
		if drop > len(items) {
			drop = len(items)
		}
		for i := 0; i < drop; i++ {
			delete(h.attachments, items[i].id)
		}
	}
}

func (h *Hub) clearNegativeProbe(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	h.probeMu.Lock()
	delete(h.probeNeg, cid)
	h.probeMu.Unlock()
}

func (h *Hub) clearNegativeProbes(ids map[string]map[string]any) {
	if len(ids) == 0 {
		return
	}
	h.probeMu.Lock()
	if len(h.probeNeg) > 0 {
		for cid := range ids {
			delete(h.probeNeg, strings.TrimSpace(cid))
		}
	}
	h.probeMu.Unlock()
}

func (h *Hub) isCascadeNegativelyCached(cascadeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return false
	}
	now := time.Now()
	curRev := h.events.currentRev()
	h.probeMu.Lock()
	entry, ok := h.probeNeg[cid]
	if ok {
		if entry.rev != curRev || !now.Before(entry.expiresAt) {
			delete(h.probeNeg, cid)
			ok = false
		}
	}
	h.probeMu.Unlock()
	return ok
}

func (h *Hub) recordNegativeProbe(cascadeID string, rev uint64) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	now := time.Now()
	h.probeMu.Lock()
	if h.probeNeg == nil {
		h.probeNeg = make(map[string]probeNegEntry)
	}
	h.probeNeg[cid] = probeNegEntry{
		rev:       rev,
		expiresAt: now.Add(hubProbeNegativeTTL),
	}
	if len(h.probeNeg) > maxHubProbeNegCacheCap {
		for k, e := range h.probeNeg {
			if !now.Before(e.expiresAt) || e.rev != rev {
				delete(h.probeNeg, k)
			}
		}
		if len(h.probeNeg) > maxHubProbeNegCacheCap {
			type negAge struct {
				k   string
				exp time.Time
			}
			items := make([]negAge, 0, len(h.probeNeg))
			for k, e := range h.probeNeg {
				items = append(items, negAge{k: k, exp: e.expiresAt})
			}
			sort.Slice(items, func(i, j int) bool { return items[i].exp.Before(items[j].exp) })
			drop := len(items) - maxHubProbeNegCacheCap
			if minDrop := maxHubProbeNegCacheCap / 10; minDrop > drop {
				drop = minDrop
			}
			if drop > len(items) {
				drop = len(items)
			}
			for i := 0; i < drop; i++ {
				delete(h.probeNeg, items[i].k)
			}
		}
	}
	h.probeMu.Unlock()
}

// indexCascade records cascadeId -> nodeID only when unowned, owned by the same node,
// or when the previous owner node is no longer active (removed/disabled).
// Returns true if cascadeID is now owned by nodeID.
func (h *Hub) indexCascade(cascadeID, nodeID string) bool {
	h.indexMu.Lock()
	ok := h.indexCascadeLocked(cascadeID, nodeID, nil)
	h.indexMu.Unlock()
	if ok {
		h.clearNegativeProbe(cascadeID)
	}
	return ok
}

// reassignCascade updates cascade ownership after the Hub has verified the prior owner no longer holds it.
func (h *Hub) reassignCascade(cascadeID, nodeID string) {
	cid := strings.TrimSpace(cascadeID)
	nid := strings.TrimSpace(nodeID)
	if cid == "" || nid == "" {
		return
	}
	h.indexMu.Lock()
	if h.cascadeIndex == nil {
		h.cascadeIndex = make(map[string]string)
	}
	if h.cascadeSeen == nil {
		h.cascadeSeen = make(map[string]int64)
	}
	h.indexSeq++
	h.cascadeIndex[cid] = nid
	h.cascadeSeen[cid] = h.indexSeq
	evictOldestFromSeqMap(h.cascadeIndex, h.cascadeSeen, maxHubCascadeIndexCap)
	h.indexMu.Unlock()
	h.clearNegativeProbe(cid)
}

// verifyCascadeStillOwnedBy actively queries ownerNodeID to check whether it still owns cascadeID.
// Fails closed (returns true) on transient transport/5xx errors so an unreachable node's cascades
// cannot be hijacked by another node.
func (h *Hub) verifyCascadeStillOwnedBy(ctx context.Context, cascadeID, ownerNodeID string, local http.Handler) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || ownerNodeID == "" || !h.isOwnerNodeActive(ownerNodeID) {
		return false
	}
	probeBody, err := json.Marshal(map[string]string{"cascadeId": cid})
	if err != nil {
		return true
	}
	probeCtx, cancel := context.WithTimeout(ctx, h.listTimeout)
	defer cancel()

	var (
		code int
		body []byte
	)
	if ownerNodeID == LocalNodeID {
		if local == nil {
			return true
		}
		req, rErr := http.NewRequestWithContext(probeCtx, http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", bytes.NewReader(probeBody))
		if rErr != nil {
			return true
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set(HeaderHubForwarded, "1")
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, req)
		code = rec.Code
		body = rec.Body.Bytes()
	} else {
		ownerNode, ok := h.lookupNode(ownerNodeID)
		if !ok || !ownerNode.Enabled {
			return false
		}
		var reqErr error
		code, _, body, reqErr = h.doNodeRequest(
			probeCtx, h.listClient, ownerNode, http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory",
			"", probeBody, "application/json",
		)
		if reqErr != nil {
			return true
		}
	}

	if code == http.StatusOK && looksLikeOwnedTrajectoryResponse(body) {
		return true
	}
	if code == http.StatusNotFound {
		return false
	}
	lower := strings.ToLower(string(body))
	if strings.Contains(lower, "not found") || strings.Contains(lower, "not_found") || strings.Contains(lower, "does not exist") {
		return false
	}
	// Fail closed on 5xx or ambiguous upstream errors.
	return true
}

func (h *Hub) purgeNodeIndices(nodeID string) {
	nid := strings.TrimSpace(nodeID)
	if nid == "" {
		return
	}
	h.indexMu.Lock()
	for cid, owner := range h.cascadeIndex {
		if owner == nid {
			delete(h.cascadeIndex, cid)
			delete(h.cascadeSeen, cid)
		}
	}
	for tid, owner := range h.taskIndex {
		if owner == nid {
			delete(h.taskIndex, tid)
			delete(h.taskSeen, tid)
		}
	}
	for pid, owner := range h.projectIDIndex {
		if owner == nid {
			delete(h.projectIDIndex, pid)
			delete(h.projectIDSeen, pid)
		}
	}
	for ws, set := range h.workspaceIndex {
		delete(set, nid)
		if len(set) == 0 {
			delete(h.workspaceIndex, ws)
			delete(h.workspaceSeen, ws)
		}
	}
	h.indexMu.Unlock()
}

func (h *Hub) removeCascade(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	h.indexMu.Lock()
	delete(h.cascadeIndex, cid)
	delete(h.cascadeSeen, cid)
	h.indexMu.Unlock()
}

func (h *Hub) lookupCascadeNode(cascadeID string) (string, bool) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return "", false
	}
	h.indexMu.RLock()
	nid, ok := h.cascadeIndex[cid]
	h.indexMu.RUnlock()
	return nid, ok
}

func (h *Hub) indexWorkspace(rawURI, nodeID string) {
	h.indexMu.Lock()
	h.indexWorkspaceLocked(rawURI, nodeID)
	h.indexMu.Unlock()
}

func (h *Hub) lookupUniqueWorkspaceNode(rawURI string) (string, bool) {
	norm := normalizeWorkspaceKey(rawURI)
	if norm == "" {
		return "", false
	}
	h.indexMu.RLock()
	defer h.indexMu.RUnlock()
	if set, ok := h.workspaceIndex[norm]; ok && len(set) == 1 {
		for nid := range set {
			return nid, true
		}
	}
	// Prefix match for files inside a uniquely owned workspace directory.
	var bestNode string
	bestLen := 0
	ambiguous := false
	for root, set := range h.workspaceIndex {
		if len(root) < 4 {
			continue
		}
		if norm == root || strings.HasPrefix(norm, root+"/") {
			if len(root) > bestLen {
				if len(set) == 1 {
					for nid := range set {
						bestNode = nid
					}
					bestLen = len(root)
					ambiguous = false
				} else {
					ambiguous = true
					bestLen = len(root)
				}
			}
		}
	}
	if !ambiguous && bestNode != "" {
		return bestNode, true
	}
	return "", false
}

func (h *Hub) indexProjectID(projectID, nodeID string) bool {
	h.indexMu.Lock()
	ok := h.indexProjectIDLocked(projectID, nodeID, nil)
	h.indexMu.Unlock()
	return ok
}

func (h *Hub) lookupProjectIDNode(projectID string) (string, bool) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return "", false
	}
	h.indexMu.RLock()
	nid, ok := h.projectIDIndex[pid]
	h.indexMu.RUnlock()
	return nid, ok
}

func (h *Hub) indexTask(key, nodeID string) bool {
	h.indexMu.Lock()
	ok := h.indexTaskLocked(key, nodeID, nil)
	h.indexMu.Unlock()
	return ok
}

func (h *Hub) lookupTaskNode(key string) (string, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", false
	}
	h.indexMu.RLock()
	nid, ok := h.taskIndex[key]
	h.indexMu.RUnlock()
	return nid, ok
}

func (h *Hub) isMultiNode() bool {
	if h.opts.Headless {
		return true
	}
	if len(h.virtualNodes) > 0 {
		return true
	}
	return h.hasRemoteLANNodes()
}

func (h *Hub) localNodeDisplayName() string {
	name := strings.TrimSpace(h.hubName)
	if name == "" {
		return "Local"
	}
	return name
}

func (h *Hub) activeFilterMatches(nodeID, nodeName string) bool {
	f := h.store.ActiveFilter()
	if f == "" {
		return true
	}
	return strings.EqualFold(f, nodeID) || strings.EqualFold(f, nodeName)
}

func (h *Hub) enabledRemoteNodes() []NodeConfig {
	all := h.allNodes()
	var out []NodeConfig
	for _, n := range all {
		if !n.Enabled {
			continue
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (h *Hub) filteredRemoteNodes() []NodeConfig {
	all := h.allNodes()
	var out []NodeConfig
	for _, n := range all {
		if !n.Enabled {
			continue
		}
		if !h.activeFilterMatches(n.ID, n.Name) {
			continue
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (h *Hub) includeLocalInAggregation() bool {
	if h.opts.Headless {
		return false
	}
	return h.activeFilterMatches(LocalNodeID, h.localNodeDisplayName())
}

// pickDefaultRemoteOrLocal chooses the target node when no explicit cascade/workspace matches.
// Returns (node, true) for a remote/virtual node, or (zero, false) to handle locally.
func (h *Hub) pickDefaultTarget() (NodeConfig, bool) {
	// If single-node filter points to a specific remote or virtual node, prefer it.
	if f := h.store.ActiveFilter(); f != "" && !strings.EqualFold(f, LocalNodeID) && !strings.EqualFold(f, h.localNodeDisplayName()) {
		if n, ok := h.lookupNode(f); ok && n.Enabled {
			return n, true
		}
	}
	// Non-headless with healthy local LS -> handle locally.
	if !h.opts.Headless && h.localLSHealthy() {
		return NodeConfig{}, false
	}
	// Headless or local LS down -> pick first online healthy remote/virtual node (or first online node).
	nodes := h.filteredRemoteNodes()
	for _, n := range nodes {
		if n.Virtual {
			if healthy, ok := h.virtualNodeHealthy(n.ID); ok && healthy {
				return n, true
			}
		}
	}
	h.stateMu.RLock()
	defer h.stateMu.RUnlock()
	for _, n := range nodes {
		if st, ok := h.nodeStates[n.ID]; ok && st.Online && st.LSHealthy {
			return n, true
		}
	}
	for _, n := range nodes {
		if st, ok := h.nodeStates[n.ID]; ok && st.Online {
			return n, true
		}
	}
	if h.opts.Headless && len(nodes) > 0 {
		return nodes[0], true
	}
	return NodeConfig{}, false
}

func requireHubDeviceAuth(w http.ResponseWriter, r *http.Request) bool {
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		return true
	}
	writeJSONError(w, http.StatusUnauthorized, "unauthorized: authentication required")
	return false
}

// WrapHandler wraps the gateway's inner HTTP handler (mounted after AuthMiddleware and inside E2EE).
// Requests with X-Mgy-Hub-Forwarded: 1 bypass Hub logic to prevent forwarding loops.
func (h *Hub) WrapHandler(local http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w = withHubLang(w, r)
		path := r.URL.Path
		if !isCleanHubPath(path) {
			writeJSONError(w, http.StatusBadRequest, "invalid request path")
			return
		}

		// Defense in depth: subordinate node identities ("hub-node:*") are strictly restricted
		// to POST /api/v1/hub/internal/event even if a caller sets X-Mgy-Hub-Forwarded.
		if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil && strings.HasPrefix(dev.DeviceID, "hub-node:") {
			if r.Method != http.MethodPost || path != "/api/v1/hub/internal/event" {
				writeJSONError(w, http.StatusForbidden, "forbidden: hub node token is restricted to /api/v1/hub/internal/event")
				return
			}
			h.handleInternalNodeEvent(w, r, local)
			return
		}

		// Defense-in-depth guest share isolation: scoped guest tokens MUST NEVER bypass
		// confinement via X-Mgy-Hub-Forwarded, reach Hub cluster management, select
		// ?node=/?mgy_node= overrides, or forward over Hub X-Mgy-Hub-Token / memPipe links
		// (which drop GuestShareContextKey).
		if isGuestHubRequest(r) {
			h.handleGuestHubRequest(w, r, local)
			return
		}

		// Strict loop prevention: requests forwarded from a Hub are served strictly locally,
		// except in LocalDualMode where this Hub has no remote LAN nodes (only in-process
		// memPipe virtual nodes, which cannot re-enter WrapHandler) so an upstream LAN Hub
		// can still aggregate both Desktop and CLI sessions from a `-dual` node.
		if r.Header.Get(HeaderHubForwarded) == "1" && !h.opts.LocalDualMode {
			local.ServeHTTP(w, r)
			return
		}

		// 1a. Public, self-authenticated, or local-only passthrough routes (must not require DeviceFromContext).
		switch {
		case path == "/api/v1/hub/register":
			if h.opts.LocalDualMode {
				writeJSONError(w, http.StatusBadRequest, "hub mode is not enabled (local dual-upstream only)")
				return
			}
			h.handleNodeRegister(w, r)
			return
		case path == "/api/v1/hub/internal/event":
			if h.opts.LocalDualMode {
				writeJSONError(w, http.StatusBadRequest, "hub mode is not enabled (local dual-upstream only)")
				return
			}
			h.handleInternalNodeEvent(w, r, local)
			return
		case path == "/gateway/desktop-bundle.js" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			local.ServeHTTP(w, r)
			return
		case strings.HasPrefix(path, "/gateway/self/"):
			local.ServeHTTP(w, r)
			return
		case path == "/gateway/drafts":
			local.ServeHTTP(w, r)
			return
		case path == "/gateway/conversation-order":
			local.ServeHTTP(w, r)
			return
		case path == "/gateway/ui-preferences":
			local.ServeHTTP(w, r)
			return
		case strings.HasPrefix(path, "/api/v1/attachments/") && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			local.ServeHTTP(w, r)
			return
		}

		// 2. Public readiness probe: ready if local LS is healthy OR any remote node is healthy.
		if path == "/readyz" && r.Method == http.MethodGet {
			if h.HasAnyHealthyNode() {
				writeJSON(w, http.StatusOK, map[string]any{
					"status":   "ready",
					"mode":     "hub",
					"headless": h.opts.Headless,
					"os":       runtime.GOOS,
					"platform": runtime.GOOS,
				})
				return
			}
			local.ServeHTTP(w, r)
			return
		}

		// Defense-in-depth auth guard: every protected Hub-handled route below (cluster management,
		// aggregation, file/attachment routing, and node forwarding) MUST carry an authenticated
		// device identity in context from AuthMiddleware. Non-Hub fallthrough paths (static assets,
		// /api/v1/auth/*, /api/v1/e2ee/*, /healthz, /api/v1/version) continue directly to local.
		isProtectedHubRoute := isHubRoutablePath(path) ||
			(path == "/api/v1/attachments" && r.Method == http.MethodPost) ||
			path == "/api/v1/files/content" ||
			path == "/api/v1/files/raw" ||
			path == "/api/v1/files/wechat-chat" ||
			path == "/api/v1/files/zip-entry" ||
			strings.HasPrefix(path, "/static/artifacts/")
		if isProtectedHubRoute && !requireHubDeviceAuth(w, r) {
			return
		}
		if h.rejectUnpairedLANRestrictedRoute(w, r) {
			return
		}

		// 1b. Protected Hub cluster management & gateway-pinned routes
		switch {
		case path == "/gateway/hub/status":
			h.handleHubStatus(w, r)
			return
		case path == "/gateway/hub/nodes" || strings.HasPrefix(path, "/gateway/hub/nodes/"):
			h.handleHubNodes(w, r)
			return
		case path == "/gateway/hub/filter":
			h.handleHubFilter(w, r)
			return
		case path == "/gateway/hub/pair/start":
			if h.opts.LocalDualMode {
				writeJSONError(w, http.StatusBadRequest, "hub mode is not enabled (local dual-upstream only)")
				return
			}
			h.handleHubPairStart(w, r)
			return
		case path == "/gateway/hub/pair/confirm":
			if h.opts.LocalDualMode {
				writeJSONError(w, http.StatusBadRequest, "hub mode is not enabled (local dual-upstream only)")
				return
			}
			h.handleHubPairConfirm(w, r)
			return
		case path == "/gateway/queue-mode":
			h.handleHubQueueMode(w, r, local)
			return
		case path == "/gateway/scheduled-prompts",
			strings.HasPrefix(path, "/gateway/scheduled-prompts/"):
			h.handleHubScheduledPrompts(w, r, local)
			return
		case path == "/gateway/diagnostics/logs" || path == "/gateway/diagnostics/client-reports":
			h.handleHubDiagnosticsLogs(w, r, local)
			return
		case path == "/gateway/upstream/stop":
			h.handleHubUpstreamStop(w, r, local)
			return
		}

		// 3. Unified Hub WebSocket event stream (/gateway/events)
		if path == "/gateway/events" {
			h.HandleEvents(w, r)
			return
		}

		// 4. Aggregated /gateway/status & /gateway/bootstrap
		if path == "/gateway/status" && r.Method == http.MethodGet {
			h.handleAggregatedStatus(w, r, local)
			return
		}
		if path == "/gateway/bootstrap" && r.Method == http.MethodGet {
			h.handleAggregatedBootstrap(w, r, local)
			return
		}

		// 5. Aggregated GetAllCascadeTrajectories & paginated archived conversations
		if isRPCMethod(path, "GetAllCascadeTrajectories") && r.Method == http.MethodPost {
			h.handleAggregatedTrajectories(w, r, local)
			return
		}
		if path == "/gateway/conversations/archived" && r.Method == http.MethodGet {
			h.handleAggregatedArchivedConversations(w, r, local)
			return
		}
		if path == "/gateway/cascade/mute" && r.Method == http.MethodGet {
			h.handleAggregatedCascadeMute(w, r, local)
			return
		}

		// 6. Phase 2: Projects aggregation (GET /gateway/projects & ReadProjects)
		if path == "/gateway/projects" && r.Method == http.MethodGet {
			h.handleAggregatedProjects(w, r, local)
			return
		}
		if isRPCMethod(path, "ReadProjects") && r.Method == http.MethodPost {
			h.handleAggregatedReadProjects(w, r, local)
			return
		}

		// 7. Phase 2: SearchConversations fan-out & merge
		if isRPCMethod(path, "SearchConversations") && r.Method == http.MethodPost {
			h.handleAggregatedSearch(w, r, local)
			return
		}

		// 8. Phase 2: Global background tasks aggregation & task log/stop routing
		if path == "/gateway/tasks/background" {
			h.handleAggregatedBackgroundTasks(w, r, local)
			return
		}
		if path == "/gateway/tasks/background/log" && r.Method == http.MethodPost {
			h.handleBackgroundTaskLogRoute(w, r, local)
			return
		}

		// 9. Phase 2: Permission preset & AI Assist prefs broadcast
		if path == "/gateway/permissions" {
			h.handleHubPermissions(w, r, local)
			return
		}
		if path == "/gateway/ai-assist/prefs" {
			h.handleHubAIAssistPrefs(w, r, local)
			return
		}
		if path == "/gateway/ai-assist/models" {
			h.handleHubAIAssistModels(w, r, local)
			return
		}
		if path == "/gateway/ai-assist/logs" {
			if local != nil {
				local.ServeHTTP(w, r)
			} else {
				writeJSONError(w, http.StatusServiceUnavailable, "local proxy unavailable")
			}
			return
		}
		if path == "/gateway/slash-commands" {
			h.handleHubSlashCommands(w, r, local)
			return
		}

		// 10. Phase 2: Attachments upload (Hub inbox staging + direct routing if cascadeId/node known)
		if path == "/api/v1/attachments" && r.Method == http.MethodPost {
			h.handleHubAttachmentUpload(w, r, local)
			return
		}

		// 11. Phase 2: Cross-node file & artifact reading
		if path == "/api/v1/files/content" ||
			path == "/api/v1/files/raw" ||
			path == "/api/v1/files/wechat-chat" ||
			path == "/api/v1/files/zip-entry" ||
			strings.HasPrefix(path, "/static/artifacts/") {
			h.handleCrossNodeFile(w, r, local)
			return
		}

		// 12. Phase 2: New conversation & workspace-targeted creation routes
		if path == "/gateway/cascade/new" ||
			(isRPCMethod(path, "StartCascade") && r.Method == http.MethodPost) ||
			strings.HasPrefix(path, "/gateway/worktree/") ||
			path == "/gateway/projects/alias" ||
			path == "/gateway/projects/trust" ||
			path == "/gateway/git/status" ||
			path == "/gateway/git/commit" ||
			path == "/gateway/git/push" ||
			path == "/gateway/git/branches" ||
			path == "/gateway/git/checkout" ||
			path == "/gateway/git/discard" ||
			path == "/gateway/github/actions/runs" ||
			path == "/gateway/github/actions/watch" ||
			path == "/gateway/search/code" ||
			path == "/gateway/search/files" ||
			path == "/gateway/hooks" ||
			path == "/gateway/hooks/toggle" ||
			path == "/gateway/remote/skills" ||
			path == "/gateway/remote/plugins" {
			h.handleWorkspaceOrCreationRoute(w, r, local)
			return
		}

		// 12b. Multi-node UpdateConversationAnnotations / SetCascadeTrajectoryMetadata bucket fan-out
		if (isRPCMethod(path, "UpdateConversationAnnotations") || isRPCMethod(path, "SetCascadeTrajectoryMetadata")) && r.Method == http.MethodPost {
			h.handleHubUpdateConversationAnnotations(w, r, local)
			return
		}

		// 13. Cascade-scoped WebSockets & HTTP/ConnectRPC routes
		if isHubRoutablePath(path) {
			h.handleCascadeRoutedRequest(w, r, local)
			return
		}

		// All other routes (auth, E2EE, push-token registration, static web UI, healthz, version) stay on Hub!
		local.ServeHTTP(w, r)
	})
}

func isGuestHubRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if _, ok := auth.GuestShareFromContext(r.Context()); ok {
		return true
	}
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		if dev.Platform == "guest" || strings.HasPrefix(dev.DeviceID, auth.GuestDevicePrefix) {
			return true
		}
	}
	return false
}

// handleGuestHubRequest enforces fail-closed isolation for scoped guest share requests in Hub
// and -dual modes: only exact guest-allowed local routes targeting guestShare.CascadeID are
// permitted, and requests are pinned strictly to the local handler so GuestShareContextKey is
// never stripped by Hub forwarding or virtual-node memPipe serialization.
func (h *Hub) handleGuestHubRequest(w http.ResponseWriter, r *http.Request, local http.Handler) {
	sh, ok := auth.GuestShareFromContext(r.Context())
	if !ok || sh == nil || strings.TrimSpace(sh.CascadeID) == "" {
		writeJSONError(w, http.StatusForbidden, "forbidden: guest share context required")
		return
	}
	if firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get("mgy_node")) != "" {
		writeJSONError(w, http.StatusForbidden, "forbidden: guest share cannot select hub nodes")
		return
	}
	if h.opts.Headless || local == nil {
		writeJSONError(w, http.StatusForbidden, "forbidden: guest share requires local node")
		return
	}
	path := r.URL.Path
	switch path {
	case "/gateway/guest/state":
		if r.Method != http.MethodGet {
			writeJSONError(w, http.StatusForbidden, "forbidden: endpoint not permitted for guest share")
			return
		}
		local.ServeHTTP(w, r)
		return
	case "/gateway/guest/message":
		if r.Method != http.MethodPost || sh.Status != auth.GuestShareStatusActive || sh.Mode != auth.GuestShareModeCollaborate {
			writeJSONError(w, http.StatusForbidden, "forbidden: guest share cannot post message")
			return
		}
		local.ServeHTTP(w, r)
		return
	case "/gateway/cascade/steps", "/gateway/cascade/stream":
		if r.Method != http.MethodGet || sh.Status != auth.GuestShareStatusActive {
			writeJSONError(w, http.StatusForbidden, "forbidden: guest share is not active")
			return
		}
		if strings.TrimSpace(r.URL.Query().Get("cascadeId")) != sh.CascadeID {
			writeJSONError(w, http.StatusForbidden, "forbidden: guest cascade mismatch")
			return
		}
		local.ServeHTTP(w, r)
		return
	case "/gateway/cascade/interaction":
		if r.Method != http.MethodPost || sh.Status != auth.GuestShareStatusActive || sh.Mode != auth.GuestShareModeCollaborate {
			writeJSONError(w, http.StatusForbidden, "forbidden: guest share cannot send interaction")
			return
		}
		const maxGuestInteractionBody = 1 << 20
		if r.Body == nil {
			writeJSONError(w, http.StatusBadRequest, "missing request body")
			return
		}
		bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxGuestInteractionBody+1))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "failed to read request body")
			return
		}
		if len(bodyBytes) > maxGuestInteractionBody {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		r.ContentLength = int64(len(bodyBytes))
		var peek cascadeRoutingPeek
		if json.Unmarshal(bodyBytes, &peek) != nil || strings.TrimSpace(peek.extractCascadeID()) != sh.CascadeID {
			writeJSONError(w, http.StatusForbidden, "forbidden: guest interaction cascade mismatch")
			return
		}
		local.ServeHTTP(w, r)
		return
	default:
		writeJSONError(w, http.StatusForbidden, "forbidden: endpoint not permitted for guest share")
		return
	}
}

// readHubBodyWithLimit reads up to maxBytes from r.Body, returning HTTP 413 if the body exceeds
// maxBytes instead of silently truncating payloads into malformed JSON.
func readHubBodyWithLimit(w http.ResponseWriter, r *http.Request, maxBytes int64, readErrMsg string) ([]byte, bool) {
	if r == nil || r.Body == nil {
		return nil, true
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		if readErrMsg == "" {
			readErrMsg = "failed to read request body"
		}
		writeJSONError(w, http.StatusBadRequest, readErrMsg)
		return nil, false
	}
	if int64(len(bodyBytes)) > maxBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "request body too large")
		return nil, false
	}
	return bodyBytes, true
}

func isRPCMethod(path, method string) bool {
	return path == "/api/exa.language_server_pb.LanguageServerService/"+method ||
		path == "/exa.language_server_pb.LanguageServerService/"+method
}

func isHubRoutablePath(path string) bool {
	if strings.HasPrefix(path, "/gateway/") ||
		strings.HasPrefix(path, "/exa.language_server_pb.") ||
		strings.HasPrefix(path, "/exa.browser_viewer_pb.") ||
		strings.HasPrefix(path, "/exa.remoting.") ||
		strings.HasPrefix(path, "/product.v1.") ||
		path == "/connect-websocket" ||
		strings.HasPrefix(path, "/voice/") {
		return true
	}
	if strings.HasPrefix(path, "/api/exa.") || strings.HasPrefix(path, "/api/product.") {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/cockpit/") {
		return true
	}
	return false
}

// handleHubDiagnosticsLogs keeps /gateway/diagnostics/logs pinned to the local Hub gateway by
// default (including in headless mode or when the local LS is unhealthy) so field-log export
// captures Hub/relay/E2EE diagnostics rather than an arbitrary remote node. Callers may still
// explicitly target a remote node via ?node=<id> (or ?mgy_node=<id>).
func (h *Hub) handleHubDiagnosticsLogs(w http.ResponseWriter, r *http.Request, local http.Handler) {
	targetNodeID := firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get(nodeURIQueryParam))
	if targetNodeID != "" && !strings.EqualFold(targetNodeID, LocalNodeID) {
		node, ok := h.lookupNode(targetNodeID)
		if !ok || !node.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", targetNodeID))
			return
		}
		h.forwardHTTPToNode(w, r, node, "", nil, nil, nil)
		return
	}
	local.ServeHTTP(w, r)
}

// handleHubUpstreamStop routes POST /gateway/upstream/stop safely in Hub mode:
//   - Explicit ?node=<id> (or ?mgy_node=<id>) targets that exact node (or local when "local").
//   - Single-node non-headless Hub passes straight through to local.
//   - Multi-node or headless Hub without an explicit target node fails closed (409 hub_node_required)
//     so an unscoped request can never accidentally quit Antigravity on an arbitrary host.
func (h *Hub) handleHubUpstreamStop(w http.ResponseWriter, r *http.Request, local http.Handler) {
	targetNodeID := firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get(nodeURIQueryParam))
	if targetNodeID != "" {
		if strings.EqualFold(targetNodeID, LocalNodeID) {
			if h.opts.Headless || local == nil {
				writeJSON(w, http.StatusConflict, proxy.UpstreamStopResponse{
					OK:      false,
					Code:    "headless_hub",
					Error:   "headless_hub",
					Message: "This gateway is running in headless Hub mode with no local Antigravity instance to quit.",
				})
				return
			}
			local.ServeHTTP(w, r)
			return
		}
		node, ok := h.lookupNode(targetNodeID)
		if !ok || !node.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", targetNodeID))
			return
		}
		h.forwardHTTPToNode(w, r, node, "", nil, nil, nil)
		return
	}
	if !h.opts.Headless && len(h.enabledRemoteNodes()) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}
	if h.opts.Headless {
		writeJSON(w, http.StatusConflict, proxy.UpstreamStopResponse{
			OK:      false,
			Code:    "headless_hub",
			Error:   "headless_hub",
			Message: "This gateway is running in headless Hub mode with no local Antigravity instance to quit.",
		})
		return
	}
	writeJSON(w, http.StatusConflict, proxy.UpstreamStopResponse{
		OK:      false,
		Code:    "hub_node_required",
		Error:   "hub_node_required",
		Message: "Multi-host Hub mode requires an explicit target node (?node=<id>) before remotely quitting Antigravity.",
	})
}

func (h *Hub) handleAggregatedCascadeMute(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get("mgy_node")) != "" {
		h.handleCascadeRoutedRequest(w, r, local)
		return
	}
	if !h.isMultiNode() {
		if local != nil {
			local.ServeHTTP(w, r)
		} else {
			writeJSONError(w, http.StatusServiceUnavailable, "local proxy unavailable")
		}
		return
	}

	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()
	mutedSet := make(map[string]struct{})
	var mu sync.Mutex
	var wg sync.WaitGroup

	addMuted := func(ids []string) {
		if len(ids) == 0 {
			return
		}
		mu.Lock()
		for _, raw := range ids {
			if cid := strings.TrimSpace(raw); cid != "" {
				mutedSet[cid] = struct{}{}
			}
		}
		mu.Unlock()
	}

	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, nil))
			if rec.Code != http.StatusOK {
				return
			}
			var env struct {
				MutedIDs []string `json:"mutedIds"`
			}
			if json.Unmarshal(rec.Body.Bytes(), &env) == nil {
				addMuted(env.MutedIDs)
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(
				ctx, h.listClient, node, http.MethodGet,
				"/gateway/cascade/mute", "", nil, "",
			)
			if reqErr != nil || code != http.StatusOK {
				return
			}
			var env struct {
				MutedIDs []string `json:"mutedIds"`
			}
			if json.Unmarshal(respBody, &env) == nil {
				addMuted(env.MutedIDs)
			}
		}(n)
	}

	wg.Wait()

	ids := make([]string, 0, len(mutedSet))
	for cid := range mutedSet {
		ids = append(ids, cid)
	}
	sort.Strings(ids)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"mutedIds": ids,
	})
}
