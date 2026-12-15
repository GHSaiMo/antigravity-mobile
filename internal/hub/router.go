package hub

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/notifier"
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
				slog.Warn("[Hub] Ignoring invalid static node spec", "spec", part, "err", parseErr)
				continue
			}
			if _, err := store.UpsertNode(nc); err != nil {
				slog.Warn("[Hub] Failed to store static node", "spec", part, "err", err)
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
			<-ctx.Done()
			h.Stop()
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
			prev, hadPrev := h.nodeStates[node.ID]
			st.CascadeCount = prev.CascadeCount
			h.nodeStates[node.ID] = st
			h.stateMu.Unlock()

			if st.Online {
				h.ensureRemoteEventWatcher(node)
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
	h.nodeStates[node.ID] = st
	h.stateMu.Unlock()
	if st.Online {
		h.ensureRemoteEventWatcher(node)
	}
	h.BumpEvents()
}

func (h *Hub) markNodeError(nodeID string, err error) {
	h.stateMu.Lock()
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
	st, ok := h.nodeStates[nodeID]
	if ok && st.LSHealthy != lsHealthy {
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
		case path == "/gateway/diagnostics/logs" || path == "/gateway/diagnostics/client-reports":
			h.handleHubDiagnosticsLogs(w, r, local)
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
			path == "/gateway/search/code" ||
			path == "/gateway/search/files" ||
			path == "/gateway/hooks" ||
			path == "/gateway/hooks/toggle" ||
			path == "/gateway/remote/skills" ||
			path == "/gateway/remote/plugins" {
			h.handleWorkspaceOrCreationRoute(w, r, local)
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

// =========================================================================
// Hub Cluster Status & Management Endpoints
// =========================================================================

// BuildStatusResponse builds the full HubStatusResponse snapshot.
func (h *Hub) BuildStatusResponse(includeSecrets bool) HubStatusResponse {
	localHealthy := h.localLSHealthy()
	nodes := h.allNodes()

	h.stateMu.RLock()
	states := make([]NodeStatus, 0, len(nodes)+1)
	onlineCount := 0
	if !h.opts.Headless {
		localStatus := NodeStatus{
			ID:        LocalNodeID,
			Name:      h.localNodeDisplayName(),
			OS:        runtime.GOOS,
			Local:     true,
			Enabled:   true,
			Online:    true,
			LSHealthy: localHealthy,
			LastSeen:  time.Now(),
		}
		states = append(states, localStatus)
		onlineCount++
	}
	for _, n := range nodes {
		st, ok := h.nodeStates[n.ID]
		if !ok {
			st = NodeStatus{
				ID:      n.ID,
				Name:    n.Name,
				BaseURL: n.BaseURL,
				OS:      n.OS,
				Version: n.Version,
				Static:  n.Static,
				Virtual: n.Virtual,
				Enabled: n.Enabled,
			}
			if n.Virtual {
				st.Online = true
				st.LastSeen = time.Now()
			}
		} else {
			st.Name = n.Name
			st.BaseURL = n.BaseURL
			st.Static = n.Static
			st.Virtual = n.Virtual
			st.Enabled = n.Enabled
		}
		if n.Virtual {
			if healthy, hasInsp := h.virtualNodeHealthy(n.ID); hasInsp {
				st.Online = true
				st.LSHealthy = healthy
			}
		}
		if st.Online {
			onlineCount++
		}
		states = append(states, st)
	}
	h.stateMu.RUnlock()

	disc := h.DiscoverableNodes()

	filter := h.store.ActiveFilter()
	if filter == "" {
		filter = "all"
	}

	resp := HubStatusResponse{
		Mode:            "hub",
		Headless:        h.opts.Headless,
		HubID:           h.hubID,
		HubName:         h.hubName,
		ActiveFilter:    filter,
		SecretSet:       h.store.Secret() != "",
		LocalOnline:     !h.opts.Headless,
		LocalLSHealthy:  localHealthy,
		OnlineNodeCount: onlineCount,
		TotalNodeCount:  len(states),
		Nodes:           states,
		Discovered:      disc,
		Timestamp:       time.Now(),
	}
	if includeSecrets {
		resp.JoinCode = h.store.JoinCode()
	}
	return resp
}

func (h *Hub) handleHubStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if r.URL.Query().Get("scan") == "1" {
		h.ScanLAN(r.Context(), 1200*time.Millisecond)
	}
	if r.URL.Query().Get("probe") == "1" {
		h.ProbeAllNodes(r.Context())
	}
	writeJSON(w, http.StatusOK, h.BuildStatusResponse(isLocalAdminCaller(r)))
}

func (h *Hub) handleHubNodes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("scan") == "1" {
			h.ScanLAN(r.Context(), 1200*time.Millisecond)
		}
		if r.URL.Query().Get("probe") == "1" {
			h.ProbeAllNodes(r.Context())
		}
		writeJSON(w, http.StatusOK, h.BuildStatusResponse(isLocalAdminCaller(r)))
		return

	case http.MethodPost:
		if h.opts.LocalDualMode {
			writeJSONError(w, http.StatusBadRequest, "hub mode is not enabled (local dual-upstream only)")
			return
		}
		if !isLocalAdminCaller(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: local admin required")
			return
		}
		var req struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			BaseURL string `json:"base_url"`
			URL     string `json:"url"`
			Token   string `json:"token"`
			Enabled *bool  `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		baseURL := strings.TrimSpace(req.BaseURL)
		if baseURL == "" {
			baseURL = strings.TrimSpace(req.URL)
		}
		// Allow approving a LAN-discovered node by ID without retyping URL.
		if baseURL == "" && req.ID != "" {
			h.discMu.RLock()
			if d, ok := h.discovered[req.ID]; ok {
				baseURL = d.BaseURL
				if req.Name == "" {
					req.Name = d.Name
				}
			}
			h.discMu.RUnlock()
		}
		if err := validateLANTargetURL(NormalizeBaseURL(baseURL)); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		cfg, err := h.store.UpsertNode(NodeConfig{
			ID:      req.ID,
			Name:    req.Name,
			BaseURL: baseURL,
			Token:   strings.TrimSpace(req.Token),
			Static:  true,
			Enabled: enabled,
		})
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		h.probeNodeAndRefresh(cfg)
		respNode := cfg
		respNode.Token = ""
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"node":   respNode,
		})
		return

	case http.MethodDelete:
		if !isLocalAdminCaller(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: local admin required")
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/gateway/hub/nodes/")
		id = strings.TrimSpace(id)
		if id == "" {
			id = strings.TrimSpace(r.URL.Query().Get("id"))
		}
		if id == "" {
			writeJSONError(w, http.StatusBadRequest, "node id is required")
			return
		}
		if h.isVirtualNode(id) {
			writeJSONError(w, http.StatusBadRequest, "cannot remove built-in virtual node")
			return
		}
		node, ok := h.store.GetNode(id)
		if !ok {
			writeJSONError(w, http.StatusNotFound, "node not found")
			return
		}
		canonicalID := node.ID
		if !h.store.RemoveNode(canonicalID) {
			writeJSONError(w, http.StatusNotFound, "node not found")
			return
		}
		h.stopRemoteEventWatcher(canonicalID)
		h.stateMu.Lock()
		delete(h.nodeStates, canonicalID)
		h.stateMu.Unlock()
		h.purgeNodeIndices(canonicalID)
		h.BumpEvents()
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "removed": canonicalID})
		return

	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Hub) handleHubFilter(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		f := h.store.ActiveFilter()
		if f == "" {
			f = "all"
		}
		writeJSON(w, http.StatusOK, map[string]string{"active_filter": f})
	case http.MethodPost:
		var req struct {
			NodeID string `json:"node_id"`
			Filter string `json:"filter"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		target := strings.TrimSpace(req.NodeID)
		if target == "" {
			target = strings.TrimSpace(req.Filter)
		}
		// Resolve by node name or ID (if not all/local)
		if target != "" && !strings.EqualFold(target, "all") && !strings.EqualFold(target, LocalNodeID) && !strings.EqualFold(target, h.localNodeDisplayName()) {
			if n, ok := h.lookupNode(target); ok {
				target = n.ID
			} else {
				writeJSONError(w, http.StatusNotFound, fmt.Sprintf("unknown node: %s", target))
				return
			}
		} else if strings.EqualFold(target, h.localNodeDisplayName()) {
			target = LocalNodeID
		}
		saved := h.store.SetActiveFilter(target)
		if saved == "" {
			saved = "all"
		}
		h.BumpEvents()
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "active_filter": saved})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleNodeRegister handles POST /api/v1/hub/register from LAN mgy nodes.
// Protected by constant-time cluster secret or interactive join code verification.
func (h *Hub) handleNodeRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !isDirectLANOrLoopback(r) {
		writeJSONError(w, http.StatusForbidden, "forbidden: hub node registration is restricted to direct LAN callers")
		return
	}
	if h.registerRL != nil && !h.registerRL.Allow("hub_reg:"+auth.ExtractClientIP(r), 20, time.Minute) {
		writeJSONError(w, http.StatusTooManyRequests, "too many registration attempts")
		return
	}
	var req RegisterNodeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json")
		return
	}

	// Pre-registration Hub identity challenge: proves this Hub knows the cluster secret or active join code
	// without requiring the discovered node to disclose credentials first.
	if challengeNonce := strings.TrimSpace(req.HubChallengeNonce); challengeNonce != "" &&
		strings.TrimSpace(req.Secret) == "" && strings.TrimSpace(req.JoinCode) == "" {
		if len(challengeNonce) < 16 || len(challengeNonce) > 128 {
			writeJSONError(w, http.StatusBadRequest, "hub_challenge_nonce must be 16..128 characters")
			return
		}
		secProof, _ := h.store.ChallengeProofs(challengeNonce)
		writeJSON(w, http.StatusOK, RegisterNodeResponse{
			Status:         "challenge",
			HubID:          h.hubID,
			HubName:        h.hubName,
			HubProofSecret: secProof,
		})
		return
	}

	baseURL := NormalizeBaseURL(req.BaseURL)
	if baseURL == "" {
		if req.Port <= 0 || req.Port > 65535 {
			writeJSONError(w, http.StatusBadRequest, "base_url or valid port is required")
			return
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || host == "" {
			host = r.RemoteAddr
		}
		host = strings.Trim(strings.TrimSpace(host), "[]")
		if host == "::1" {
			host = "127.0.0.1"
		}
		baseURL = "http://" + net.JoinHostPort(host, strconv.Itoa(req.Port))
	}
	if err := validateLANTargetURL(baseURL); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Block non-loopback LAN callers from registering Hub-local loopback addresses (Hub loopback SSRF).
	if parsedBase, pErr := url.Parse(baseURL); pErr == nil && !auth.IsLoopbackAddr(r.RemoteAddr) {
		if auth.IsLoopbackAddr(parsedBase.Hostname()) {
			writeJSONError(w, http.StatusForbidden, "forbidden: non-loopback caller cannot register loopback base_url")
			return
		}
	}

	nodeID := SanitizeNodeID(req.NodeID)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = nodeID
	}
	if nodeID == "" || strings.EqualFold(nodeID, LocalNodeID) {
		nodeID = SanitizeNodeID(name)
	}
	if nodeID == "" || strings.EqualFold(nodeID, LocalNodeID) {
		nodeID = "node-" + randomHex(4)
	}

	cfg, statusCode, err := h.store.RegisterNode(req.Secret, req.JoinCode, req.NodeToken, NodeConfig{
		ID:      nodeID,
		Name:    name,
		BaseURL: baseURL,
		OS:      strings.TrimSpace(req.OS),
		Version: strings.TrimSpace(req.Version),
		Static:  false,
		Enabled: true,
	})
	if err != nil {
		if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
			slog.Warn("[Hub] Rejected node registration attempt", "remote", r.RemoteAddr, "node_id", nodeID, "name", req.Name, "status", statusCode, "err", err)
		}
		writeJSONError(w, statusCode, err.Error())
		return
	}

	slog.Info("[Hub] Registered LAN node", "node_id", cfg.ID, "name", cfg.Name, "url", cfg.BaseURL)
	go h.probeNodeAndRefresh(cfg)

	writeJSON(w, http.StatusOK, RegisterNodeResponse{
		Status:    "ok",
		HubID:     h.hubID,
		HubName:   h.hubName,
		NodeID:    cfg.ID,
		NodeName:  cfg.Name,
		NodeToken: cfg.Token,
	})
}

// handleInternalNodeEvent handles POST /api/v1/hub/internal/event pushed by registered remote nodes.
func (h *Hub) handleInternalNodeEvent(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	token := strings.TrimSpace(r.Header.Get(HeaderHubToken))
	if token == "" {
		if authHdr := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
			token = strings.TrimSpace(authHdr[7:])
		}
	}
	node, ok := h.store.ValidateNodeToken(token)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized node token")
		return
	}

	var ev NodeEventPayload
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&ev); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event json")
		return
	}

	if evNodeID := strings.TrimSpace(ev.NodeID); evNodeID != "" && !strings.EqualFold(evNodeID, node.ID) {
		slog.Warn("[Hub] Rejected internal node event with mismatched node_id",
			"token_node_id", node.ID, "payload_node_id", evNodeID)
		writeJSONError(w, http.StatusForbidden, "forbidden: event node_id does not match authenticated node token")
		return
	}

	// Guard cascade routing ownership before indexing or dispatching notifications.
	// If another active node owns any cascade referenced by this event, verify ownership
	// with the current owner and reject unauthorized takeover with 409 Conflict.
	claimEventCascade := func(rawCID string) bool {
		cid := strings.TrimSpace(rawCID)
		if cid == "" {
			return true
		}
		if existingOwner, hasOwner := h.lookupCascadeNode(cid); hasOwner && existingOwner != node.ID && h.isOwnerNodeActive(existingOwner) {
			if h.verifyCascadeStillOwnedBy(r.Context(), cid, existingOwner, local) {
				slog.Warn("[Hub] Rejected conflicting internal node event for cascade owned by another node",
					"cascade_id", cid, "existing_owner", existingOwner, "claimed_by", node.ID, "event_type", ev.Type)
				return false
			}
			h.reassignCascade(cid, node.ID)
			return true
		}
		return h.indexCascade(cid, node.ID)
	}
	if !claimEventCascade(ev.CascadeID) {
		writeJSONError(w, http.StatusConflict, "conflict: cascade is owned by another node")
		return
	}
	if ev.Details != nil && strings.TrimSpace(ev.Details.CascadeID) != "" && strings.TrimSpace(ev.Details.CascadeID) != strings.TrimSpace(ev.CascadeID) {
		if !claimEventCascade(ev.Details.CascadeID) {
			writeJSONError(w, http.StatusConflict, "conflict: cascade is owned by another node")
			return
		}
	}

	h.dispatchNodeEvent(node, ev)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Hub) dispatchNodeEvent(node NodeConfig, ev NodeEventPayload) {
	nodeName := node.Name
	if strings.TrimSpace(ev.NodeName) != "" && nodeName == "" {
		nodeName = strings.TrimSpace(ev.NodeName)
	}

	if cid := strings.TrimSpace(ev.CascadeID); cid != "" {
		h.indexCascade(cid, node.ID)
	}

	switch ev.Type {
	case "list_changed":
		h.BumpEvents()

	case "push":
		h.BumpEvents()
		if h.opts.Notifier != nil {
			prefix := "[" + nodeName + "] "
			title := ev.Title
			body := ev.Body
			if !ev.Silent && nodeName != "" && !strings.HasPrefix(body, prefix) && !strings.HasPrefix(title, prefix) {
				body = prefix + body
			}
			var localizeFn func(lang string) (string, string)
			if len(ev.Localized) > 0 {
				locCopy := make(map[string][2]string, len(ev.Localized))
				for k, v := range ev.Localized {
					lt, lb := v[0], v[1]
					if !ev.Silent && nodeName != "" && !strings.HasPrefix(lb, prefix) && !strings.HasPrefix(lt, prefix) {
						lb = prefix + lb
					}
					locCopy[k] = [2]string{lt, lb}
				}
				localizeFn = func(lang string) (string, string) {
					resolved := i18n.ResolveLang(lang)
					if pair, ok := locCopy[resolved]; ok {
						return pair[0], pair[1]
					}
					if pair, ok := locCopy[i18n.LangEn]; ok {
						return pair[0], pair[1]
					}
					return title, body
				}
			}
			payload := notifier.PushPayload{
				Title:       title,
				Body:        body,
				URL:         ev.URL,
				Level:       ev.Level,
				Sound:       ev.Sound,
				Category:    ev.Category,
				CascadeID:   ev.CascadeID,
				GatewayName: nodeName,
				Silent:      ev.Silent,
				Action:      ev.Action,
				Meta:        ev.Meta.Clone(),
				Localize:    localizeFn,
			}
			go func() {
				if err := h.opts.Notifier.DispatchForwardedPush(context.Background(), payload); err != nil {
					slog.Warn("[Hub] Failed to dispatch forwarded push from node", "node", node.ID, "err", err)
				}
			}()
		}

	case "live_activity":
		if ev.Details != nil {
			if ev.Details.CascadeID != "" {
				h.indexCascade(ev.Details.CascadeID, node.ID)
			}
			if h.opts.Notifier != nil && h.opts.Notifier.LiveActivity() != nil {
				d := *ev.Details
				prefix := "[" + nodeName + "] "
				if nodeName != "" && d.Title != "" && !strings.HasPrefix(d.Title, prefix) {
					d.Title = prefix + d.Title
				}
				h.opts.Notifier.LiveActivity().EnqueueLatest(&d)
			}
		}

	case "live_activity_end":
		if h.opts.Notifier != nil && h.opts.Notifier.LiveActivity() != nil && ev.CascadeID != "" {
			title := ev.Title
			prefix := "[" + nodeName + "] "
			if nodeName != "" && title != "" && !strings.HasPrefix(title, prefix) {
				title = prefix + title
			}
			go h.opts.Notifier.LiveActivity().EndSession(context.Background(), ev.CascadeID, title, ev.EndState, ev.TotalSteps)
		}
	}
}

// =========================================================================
// Phase 1 Core Aggregation: /gateway/status & GetAllCascadeTrajectories
// =========================================================================

func (h *Hub) handleAggregatedStatus(w http.ResponseWriter, r *http.Request, local http.Handler) {
	// Single-node fast path: zero JSON decode/re-encode overhead when no remote nodes are enabled.
	if !h.opts.Headless && len(h.enabledRemoteNodes()) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}
	wantSummary := r.URL.Query().Get("summary") == "1" || strings.EqualFold(r.URL.Query().Get("summary"), "true")

	var localStatus proxy.GatewayStatus
	hasLocal := false
	if !h.opts.Headless {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(r, nil))
		if rec.Code == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &localStatus) == nil {
			hasLocal = true
		}
	}

	remoteNodes := h.filteredRemoteNodes()
	type remoteRes struct {
		node   NodeConfig
		status *proxy.GatewayStatus
		ok     bool
	}
	results := make([]remoteRes, len(remoteNodes))
	if len(remoteNodes) > 0 {
		var wg sync.WaitGroup
		for i, n := range remoteNodes {
			wg.Add(1)
			go func(idx int, node NodeConfig) {
				defer wg.Done()
				// Fast path: reuse recent probe if !wantSummary and seen within 3s.
				if !wantSummary {
					h.stateMu.RLock()
					st, ok := h.nodeStates[node.ID]
					h.stateMu.RUnlock()
					if ok && st.Online && time.Since(st.LastSeen) < 3*time.Second {
						statusStr := "disconnected"
						if st.LSHealthy {
							statusStr = "connected"
						}
						results[idx] = remoteRes{
							node: node,
							ok:   true,
							status: &proxy.GatewayStatus{
								Status:             statusStr,
								Summary:            st.Summary,
								CloudConversations: st.CloudConversations,
								CloudBackend:       st.CloudBackend,
							},
						}
						return
					}
				}
				ctx, cancel := context.WithTimeout(r.Context(), h.probeTimeout)
				defer cancel()
				q := ""
				if wantSummary {
					q = "summary=1"
				}
				code, _, body, err := h.doNodeRequest(ctx, h.probeClient, node, http.MethodGet, "/gateway/status", q, nil, "")
				if err != nil || code != http.StatusOK {
					return
				}
				var gs proxy.GatewayStatus
				if json.Unmarshal(body, &gs) == nil {
					results[idx] = remoteRes{node: node, status: &gs, ok: true}
					h.stateMu.Lock()
					st := h.nodeStates[node.ID]
					st.ID = node.ID
					st.Name = node.Name
					st.BaseURL = node.BaseURL
					st.Enabled = node.Enabled
					st.Online = true
					st.LSHealthy = strings.EqualFold(gs.Status, "connected")
					st.LastSeen = time.Now()
					st.Summary = gs.Summary
					st.CloudConversations = gs.CloudConversations
					st.CloudBackend = gs.CloudBackend
					h.nodeStates[node.ID] = st
					h.stateMu.Unlock()
				}
			}(i, n)
		}
		wg.Wait()
	}

	out := localStatus
	if !hasLocal {
		out = proxy.GatewayStatus{
			Status:      "disconnected",
			OS:          runtime.GOOS,
			Platform:    runtime.GOOS,
			GatewayID:   h.hubID,
			GatewayName: h.hubName,
			Timestamp:   time.Now(),
		}
		if h.opts.Proxy != nil {
			if gwID, gwName := h.opts.Proxy.GatewayIdentity(); gwID != "" {
				out.GatewayID = gwID
				if gwName != "" {
					out.GatewayName = gwName
				}
			}
		}
	}

	if !h.includeLocalInAggregation() {
		out.CloudConversations = false
		out.CloudBackend = ""
	}
	anyConnected := !h.opts.Headless && strings.EqualFold(out.Status, "connected") && h.includeLocalInAggregation()
	aggSummary := &proxy.GatewaySummary{}
	hasSummary := false
	if hasLocal && out.Summary != nil && h.includeLocalInAggregation() {
		aggSummary.RunningCount += out.Summary.RunningCount
		aggSummary.ActionCount += out.Summary.ActionCount
		aggSummary.UnreadCount += out.Summary.UnreadCount
		aggSummary.TotalActive += out.Summary.TotalActive
		hasSummary = true
	}

	for _, res := range results {
		if !res.ok || res.status == nil {
			continue
		}
		if strings.EqualFold(res.status.Status, "connected") {
			anyConnected = true
		}
		if res.status.Summary != nil {
			aggSummary.RunningCount += res.status.Summary.RunningCount
			aggSummary.ActionCount += res.status.Summary.ActionCount
			aggSummary.UnreadCount += res.status.Summary.UnreadCount
			aggSummary.TotalActive += res.status.Summary.TotalActive
			hasSummary = true
		}
		if out.Compat == nil && res.status.Compat != nil {
			out.Compat = res.status.Compat
		}
		if out.Upstream == nil && res.status.Upstream != nil {
			out.Upstream = res.status.Upstream
		}
		if strings.EqualFold(res.status.Status, "connected") && (res.status.CloudConversations || res.status.CloudBackend != "") {
			out.CloudConversations = true
			if out.CloudBackend == "" || (res.status.CloudBackend == "BACKEND_TYPE_REMOTE_AICODE" && out.CloudBackend != "BACKEND_TYPE_REMOTE_AICODE") {
				out.CloudBackend = res.status.CloudBackend
			}
		}
	}

	if anyConnected {
		out.Status = "connected"
		out.CanLaunchUpstream = false
		out.LaunchTarget = ""
		out.LaunchState = ""
	} else {
		out.Status = "disconnected"
		out.CloudConversations = false
		out.CloudBackend = ""
		if h.opts.Headless {
			out.CanLaunchUpstream = false
			out.LaunchTarget = ""
			out.LaunchState = ""
		}
	}
	if hasSummary || wantSummary {
		out.Summary = aggSummary
	}
	out.Timestamp = time.Now()

	writeJSON(w, http.StatusOK, out)
}

// handleAggregatedBootstrap serves GET /gateway/bootstrap in single-node and multi-node/headless Hub modes.
// Single-node Hubs pass straight through to local; multi-node/headless Hubs concurrently gather Hub's
// aggregated /gateway/status alongside /gateway/models and /gateway/file-limits so clients never lose
// cluster status on boot.
func (h *Hub) handleAggregatedBootstrap(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if !h.opts.Headless && len(h.enabledRemoteNodes()) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}

	makeSubReq := func(subPath, rawQuery string) *http.Request {
		sub := r.Clone(r.Context())
		u := *r.URL
		u.Path = subPath
		u.RawQuery = rawQuery
		sub.URL = &u
		sub.Header = r.Header.Clone()
		sub.Header.Del("Accept-Encoding")
		sub.Header.Del("If-None-Match")
		sub.Header.Del("If-Modified-Since")
		return sub
	}

	var (
		wg             sync.WaitGroup
		statusRaw      json.RawMessage
		modelsRaw      json.RawMessage
		fileLimitsRaw  json.RawMessage
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		h.handleAggregatedStatus(rec, makeSubReq("/gateway/status", "summary=1"), local)
		if rec.Code == http.StatusOK && json.Valid(rec.Body.Bytes()) {
			statusRaw = append(json.RawMessage(nil), bytes.TrimSpace(rec.Body.Bytes())...)
		}
	}()
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		h.handleCascadeRoutedRequest(rec, makeSubReq("/gateway/models", ""), local)
		if rec.Code == http.StatusOK && json.Valid(rec.Body.Bytes()) {
			modelsRaw = append(json.RawMessage(nil), bytes.TrimSpace(rec.Body.Bytes())...)
		}
	}()
	go func() {
		defer wg.Done()
		rec := httptest.NewRecorder()
		if local != nil {
			req := makeSubReq("/gateway/file-limits", "")
			req.Header.Set(HeaderHubForwarded, "1")
			local.ServeHTTP(rec, req)
		} else {
			h.handleCascadeRoutedRequest(rec, makeSubReq("/gateway/file-limits", ""), local)
		}
		if rec.Code == http.StatusOK && json.Valid(rec.Body.Bytes()) {
			fileLimitsRaw = append(json.RawMessage(nil), bytes.TrimSpace(rec.Body.Bytes())...)
		}
	}()
	wg.Wait()

	payload := struct {
		OK         bool            `json:"ok"`
		Status     json.RawMessage `json:"status,omitempty"`
		Models     json.RawMessage `json:"models,omitempty"`
		FileLimits json.RawMessage `json:"fileLimits,omitempty"`
	}{
		OK:         true,
		Status:     statusRaw,
		Models:     modelsRaw,
		FileLimits: fileLimitsRaw,
	}
	writeJSON(w, http.StatusOK, payload)
}

func hubETagMatches(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" || etag == "" {
		return false
	}
	normalize := func(s string) string {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "W/") || strings.HasPrefix(s, "w/") {
			s = strings.TrimSpace(s[2:])
		}
		return s
	}
	want := normalize(etag)
	for _, part := range strings.Split(ifNoneMatch, ",") {
		p := strings.TrimSpace(part)
		if p == "*" || normalize(p) == want {
			return true
		}
	}
	return false
}

func buildHubNodesSig(nodes []NodeConfig, includeLocal bool) string {
	var b strings.Builder
	if includeLocal {
		b.WriteString("local;")
	}
	for _, n := range nodes {
		b.WriteString(n.ID)
		b.WriteByte('=')
		b.WriteString(n.BaseURL)
		b.WriteByte(';')
	}
	return b.String()
}

func writeTrajAggSnapshot(w http.ResponseWriter, r *http.Request, snap *trajAggSnapshot) {
	if snap.failedNodes != "" {
		w.Header().Set(HeaderHubPartialNodes, snap.failedNodes)
	}
	if snap.etag != "" {
		w.Header().Set("ETag", snap.etag)
	}
	w.Header().Set("X-Archived-Count", strconv.Itoa(snap.archivedCount))
	if snap.failedNodes == "" && hubETagMatches(r.Header.Get("If-None-Match"), snap.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.Header().Set("Content-Length", strconv.Itoa(len(snap.respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(snap.respBytes)
}

func (h *Hub) handleAggregatedTrajectories(w http.ResponseWriter, r *http.Request, local http.Handler) {
	// Single-node fast path: zero fan-out / JSON re-marshal overhead when running locally with no enabled remotes.
	if !h.opts.Headless && len(h.enabledRemoteNodes()) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	trimmedBody := bytes.TrimSpace(bodyBytes)
	if len(trimmedBody) == 0 {
		bodyBytes = []byte("{}")
		trimmedBody = bodyBytes
	}

	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()
	excludeArchived := r.Header.Get("X-Exclude-Archived") == "1" ||
		r.URL.Query().Get("excludeArchived") == "1" ||
		r.URL.Query().Get("includeArchived") == "0"
	stripIsUnread := proxy.ShouldStripSummaryIsUnreadForClient(r)

	bodyKey := ""
	if !bytes.Equal(trimmedBody, []byte("{}")) {
		bSum := sha256.Sum256(trimmedBody)
		bodyKey = hex.EncodeToString(bSum[:8])
	}
	cacheKey := trajAggCacheKey{
		rev:             h.events.currentRev(),
		filter:          h.store.ActiveFilter(),
		excludeArchived: excludeArchived,
		stripIsUnread:   stripIsUnread,
		nodesSig:        buildHubNodesSig(remoteNodes, includeLocal),
		bodyKey:         bodyKey,
	}

	now := time.Now()
	h.trajAggMu.Lock()
	if snap, ok := h.trajAggCache[cacheKey]; ok && snap != nil && now.Before(snap.expiresAt) {
		h.trajAggMu.Unlock()
		writeTrajAggSnapshot(w, r, snap)
		return
	}
	if fl, ok := h.trajAggFlights[cacheKey]; ok && fl != nil {
		h.trajAggMu.Unlock()
		select {
		case <-fl.done:
			if fl.err != nil {
				writeJSONError(w, http.StatusInternalServerError, fl.err.Error())
				return
			}
			writeTrajAggSnapshot(w, r, fl.snap)
		case <-r.Context().Done():
			writeJSONError(w, http.StatusRequestTimeout, "request canceled")
		}
		return
	}
	fl := &trajAggFlight{done: make(chan struct{})}
	if h.trajAggFlights == nil {
		h.trajAggFlights = make(map[trajAggCacheKey]*trajAggFlight)
	}
	h.trajAggFlights[cacheKey] = fl
	h.trajAggMu.Unlock()

	var snap *trajAggSnapshot
	var buildErr error
	defer func() {
		fl.snap = snap
		fl.err = buildErr
		h.trajAggMu.Lock()
		if h.trajAggFlights[cacheKey] == fl {
			delete(h.trajAggFlights, cacheKey)
		}
		if buildErr == nil && snap != nil && snap.failedNodes == "" && h.events.currentRev() == cacheKey.rev {
			if h.trajAggCache == nil {
				h.trajAggCache = make(map[trajAggCacheKey]*trajAggSnapshot)
			}
			if len(h.trajAggCache) >= maxHubTrajAggCacheCap {
				clear(h.trajAggCache)
			}
			h.trajAggCache[cacheKey] = snap
		}
		h.trajAggMu.Unlock()
		close(fl.done)
	}()

	// Detach fan-out context from a single caller's cancellation so coalesced waiters are not aborted.
	fanCtx, fanCancel := context.WithTimeout(h.rootCtx, h.listTimeout+time.Second)
	defer fanCancel()

	type trajSourceResult struct {
		nodeID        string
		nodeName      string
		summaries     map[string]map[string]any
		archivedCount *int
		ok            bool
	}

	totalSources := len(remoteNodes)
	if includeLocal {
		totalSources++
	}
	results := make([]trajSourceResult, 0, totalSources)
	var failedNodes []string
	var mu sync.Mutex
	var wg sync.WaitGroup

	// Local source
	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			localReq := cloneLocalRequestWithContext(fanCtx, r, bodyBytes)
			// Strip conditional validators so local never returns 304 Not Modified and drops
			// local conversations from the multi-node aggregated response.
			localReq.Header.Del("If-None-Match")
			localReq.Header.Del("If-Modified-Since")
			local.ServeHTTP(rec, localReq)
			if rec.Code != http.StatusOK {
				return
			}
			var env struct {
				TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
				ArchivedCount       *int                      `json:"archivedCount"`
			}
			if json.Unmarshal(rec.Body.Bytes(), &env) == nil && env.TrajectorySummaries != nil {
				mu.Lock()
				results = append(results, trajSourceResult{
					nodeID:        LocalNodeID,
					nodeName:      h.localNodeDisplayName(),
					summaries:     env.TrajectorySummaries,
					archivedCount: env.ArchivedCount,
					ok:            true,
				})
				mu.Unlock()
			}
		}()
	}

	remoteQuery := ""
	if excludeArchived {
		remoteQuery = "excludeArchived=1"
	}

	// Remote nodes (concurrent, bounded LAN timeout so offline/sleeping nodes NEVER block!)
	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(fanCtx, h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(
				ctx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
				remoteQuery, bodyBytes, "application/json",
			)
			if reqErr != nil {
				h.markNodeError(node.ID, reqErr)
				mu.Lock()
				failedNodes = append(failedNodes, node.ID)
				mu.Unlock()
				return
			}
			if code != http.StatusOK {
				// For in-process virtual nodes (e.g. same-machine CLI in dual-upstream mode),
				// 502/503 simply means that local upstream is not started yet — never treat it
				// as a remote network failure or trigger partial-sync warning banners.
				if node.Virtual && (code == http.StatusBadGateway || code == http.StatusServiceUnavailable) {
					return
				}
				mu.Lock()
				failedNodes = append(failedNodes, node.ID)
				mu.Unlock()
				return
			}
			var env struct {
				TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
				ArchivedCount       *int                      `json:"archivedCount"`
			}
			if json.Unmarshal(respBody, &env) != nil || env.TrajectorySummaries == nil {
				mu.Lock()
				failedNodes = append(failedNodes, node.ID)
				mu.Unlock()
				return
			}
			h.stateMu.Lock()
			st := h.nodeStates[node.ID]
			st.ID = node.ID
			st.Name = node.Name
			st.BaseURL = node.BaseURL
			st.Enabled = node.Enabled
			st.Online = true
			st.LSHealthy = true
			st.LastSeen = time.Now()
			st.CascadeCount = len(env.TrajectorySummaries)
			h.nodeStates[node.ID] = st
			h.stateMu.Unlock()

			mu.Lock()
			results = append(results, trajSourceResult{
				nodeID:        node.ID,
				nodeName:      node.Name,
				summaries:     env.TrajectorySummaries,
				archivedCount: env.ArchivedCount,
				ok:            true,
			})
			mu.Unlock()
		}(n)
	}

	wg.Wait()

	// Sort aggregation results deterministically: LocalNodeID -> virtual nodes -> remote nodes (by nodeID),
	// so a faster compromised remote node can never beat local/virtual nodes on a cold cascadeIndex.
	sort.Slice(results, func(i, j int) bool {
		ri, rj := h.aggregationNodeRank(results[i].nodeID), h.aggregationNodeRank(results[j].nodeID)
		if ri != rj {
			return ri < rj
		}
		return results[i].nodeID < results[j].nodeID
	})

	merged := make(map[string]map[string]any)
	totalArchivedCount := 0

	// Batch all cascade/workspace/project indexing across all sources under ONE indexMu.Lock().
	activeNodes := h.activeNodeSetSnapshot()
	h.indexMu.Lock()
	for _, res := range results {
		if !res.ok {
			continue
		}
		if res.archivedCount != nil {
			totalArchivedCount += *res.archivedCount
		}
		for cid, summary := range res.summaries {
			if summary == nil {
				continue
			}
			if !h.indexSummaryMetadataLocked(cid, summary, res.nodeID, activeNodes) {
				continue
			}

			// Handle legacy remote nodes that did not honor excludeArchived=1.
			isArch := isHubSummaryArchived(summary)
			if isArch {
				if res.archivedCount == nil {
					if isSQ, _ := summary["isSideQuestion"].(bool); !isSQ {
						totalArchivedCount++
					}
				}
				if excludeArchived {
					continue
				}
			}

			if h.shouldPrefixNode(res.nodeID) {
				curWS, _ := summary["workspaceName"].(string)
				summary["workspaceName"] = prefixWorkspaceWithNode(res.nodeName, curWS)
			}
			if stripIsUnread {
				delete(summary, "isUnread")
			}
			merged[cid] = summary
		}
	}
	h.indexMu.Unlock()

	if len(merged) > 0 {
		h.clearNegativeProbes(merged)
	}

	respBytes, mErr := json.Marshal(map[string]any{
		"trajectorySummaries": merged,
		"archivedCount":       totalArchivedCount,
	})
	if mErr != nil {
		buildErr = mErr
		writeJSONError(w, http.StatusInternalServerError, mErr.Error())
		return
	}

	sum := sha256.Sum256(respBytes)
	etag := `W/"mgy-hub-` + hex.EncodeToString(sum[:8]) + `"`
	failedHeader := ""
	if len(failedNodes) > 0 {
		sort.Strings(failedNodes)
		failedHeader = strings.Join(failedNodes, ",")
	}
	snap = &trajAggSnapshot{
		key:           cacheKey,
		respBytes:     respBytes,
		etag:          etag,
		archivedCount: totalArchivedCount,
		failedNodes:   failedHeader,
		expiresAt:     time.Now().Add(hubTrajAggCacheTTL),
	}
	writeTrajAggSnapshot(w, r, snap)
}

func isHubSummaryArchived(summary map[string]any) bool {
	if summary == nil {
		return false
	}
	if ann, ok := summary["annotations"].(map[string]any); ok && ann != nil {
		if archived, ok := ann["archived"].(bool); ok {
			return archived
		}
	}
	if archived, ok := summary["archived"].(bool); ok {
		return archived
	}
	return false
}

func isHubSummarySubagent(summary map[string]any) bool {
	if summary == nil {
		return false
	}
	if isSQ, _ := summary["isSideQuestion"].(bool); isSQ {
		return false
	}
	if parent, _ := summary["parentConversationId"].(string); strings.TrimSpace(parent) != "" {
		return true
	}
	if depth, ok := summary["nestingDepth"].(float64); ok && depth > 0 {
		return true
	}
	if meta, ok := summary["trajectoryMetadata"].(map[string]any); ok && meta != nil {
		if parent, _ := meta["parentConversationId"].(string); strings.TrimSpace(parent) != "" {
			return true
		}
		if fork, _ := meta["isBattleModeFork"].(bool); fork {
			return true
		}
		if depth, ok := meta["nestingDepth"].(float64); ok && depth > 0 {
			return true
		}
		if meta["subagentSpec"] != nil || meta["agentScript"] != nil {
			return true
		}
	}
	return false
}

func matchesHubArchivedFilters(cid string, summary map[string]any, searchQueryLower, wsFilterLower string) bool {
	var title, summaryText, wsName, projectID, wsURI string
	if ann, ok := summary["annotations"].(map[string]any); ok && ann != nil {
		title, _ = ann["title"].(string)
	}
	summaryText, _ = summary["summary"].(string)
	wsName, _ = summary["workspaceName"].(string)
	if meta, ok := summary["trajectoryMetadata"].(map[string]any); ok && meta != nil {
		projectID, _ = meta["projectId"].(string)
		if uris, ok := meta["workspaceUris"].([]any); ok && len(uris) > 0 {
			wsURI, _ = uris[0].(string)
		}
	}
	if wsURI == "" {
		if wss, ok := summary["workspaces"].([]any); ok && len(wss) > 0 {
			if wm, ok := wss[0].(map[string]any); ok {
				wsURI, _ = wm["workspaceFolderAbsoluteUri"].(string)
			}
		}
	}
	if wsFilterLower != "" {
		if strings.ToLower(strings.TrimSpace(wsName)) != wsFilterLower &&
			strings.ToLower(strings.TrimSpace(projectID)) != wsFilterLower {
			return false
		}
	}
	if searchQueryLower != "" {
		haystack := strings.ToLower(title + "\n" + summaryText + "\n" + wsName + "\n" + projectID + "\n" + wsURI + "\n" + cid)
		if !strings.Contains(haystack, searchQueryLower) {
			return false
		}
	}
	return true
}

func (h *Hub) handleAggregatedArchivedConversations(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if !h.isMultiNode() {
		if local != nil {
			local.ServeHTTP(w, r)
		} else {
			writeJSONError(w, http.StatusServiceUnavailable, "local proxy unavailable")
		}
		return
	}

	q := r.URL.Query()
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			limit = n
		}
	}
	if limit < 1 {
		limit = 1
	} else if limit > 200 {
		limit = 200
	}
	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}
	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	sortByCreated := sortMode == "created" || sortMode == "createdtime" || sortMode == "created_at"

	// Request enough top entries from each node to satisfy merged pagination [offset:offset+limit].
	// Guard against signed integer overflow when offset is near math.MaxInt.
	const maxPerNodeArchivedLimit = 2000
	perNodeLimit := maxPerNodeArchivedLimit
	if offset < maxPerNodeArchivedLimit-limit {
		perNodeLimit = offset + limit
	}
	rawWSFilter := strings.TrimSpace(q.Get("workspace"))
	targetNodeFilter := ""
	unprefixedWSFilter := rawWSFilter
	if strings.HasPrefix(rawWSFilter, "[") {
		if closeIdx := strings.Index(rawWSFilter, "] "); closeIdx > 1 {
			targetNodeFilter = strings.TrimSpace(rawWSFilter[1:closeIdx])
			unprefixedWSFilter = strings.TrimSpace(rawWSFilter[closeIdx+2:])
		}
	}
	searchQueryRaw := strings.TrimSpace(q.Get("q"))
	searchQueryLower := strings.ToLower(searchQueryRaw)
	unprefixedWSLower := strings.ToLower(unprefixedWSFilter)

	buildFanQuery := func(pageLimit, pageOffset int) string {
		fq := url.Values{}
		fq.Set("limit", strconv.Itoa(pageLimit))
		fq.Set("offset", strconv.Itoa(pageOffset))
		if searchQueryRaw != "" {
			fq.Set("q", searchQueryRaw)
		}
		if unprefixedWSFilter != "" {
			fq.Set("workspace", unprefixedWSFilter)
		}
		if sortMode != "" {
			fq.Set("sort", sortMode)
		}
		return fq.Encode()
	}

	type archivedPageEnvelope struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
		Total               int                       `json:"total"`
		HasMore             bool                      `json:"hasMore"`
		NextOffset          int                       `json:"nextOffset"`
	}

	type archivedSourceResult struct {
		nodeID    string
		nodeName  string
		summaries map[string]map[string]any
		total     int
	}

	// Single-node HandleGetArchivedConversations clamps limit to 200, so fetch in <=200 slices
	// when merged Hub pagination needs deeper offsets.
	const maxNodePageSize = 200
	const maxFetchPages = 32
	fetchPaged := func(fetchSlice func(pageLimit, pageOffset int) (int, []byte, error)) (map[string]map[string]any, int, int, bool) {
		collected := make(map[string]map[string]any)
		reportedTotal := 0
		curOffset := 0
		for page := 0; page < maxFetchPages && len(collected) < perNodeLimit; page++ {
			need := perNodeLimit - len(collected)
			if need > maxNodePageSize {
				need = maxNodePageSize
			}
			code, body, err := fetchSlice(need, curOffset)
			if err != nil {
				if curOffset == 0 {
					return nil, 0, 0, false
				}
				break
			}
			if code != http.StatusOK {
				if curOffset == 0 {
					return nil, 0, code, false
				}
				break
			}
			var env archivedPageEnvelope
			if json.Unmarshal(body, &env) != nil {
				if curOffset == 0 {
					return nil, 0, code, false
				}
				break
			}
			if curOffset == 0 || env.Total > reportedTotal {
				reportedTotal = env.Total
			}
			if len(env.TrajectorySummaries) == 0 {
				break
			}
			prevCount := len(collected)
			for cid, summary := range env.TrajectorySummaries {
				collected[cid] = summary
			}
			if len(collected) == prevCount {
				// No new cascade IDs added on this page — stop to prevent infinite pagination loop.
				break
			}
			if !env.HasMore {
				break
			}
			nextOffset := env.NextOffset
			if nextOffset <= curOffset {
				nextOffset = curOffset + len(env.TrajectorySummaries)
			}
			curOffset = nextOffset
		}
		return collected, reportedTotal, http.StatusOK, true
	}

	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()
	if targetNodeFilter != "" && !strings.EqualFold(targetNodeFilter, h.localNodeDisplayName()) {
		includeLocal = false
	}
	results := make([]archivedSourceResult, 0, len(remoteNodes)+1)
	var mu sync.Mutex
	var wg sync.WaitGroup

	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			summaries, total, _, ok := fetchPaged(func(pageLimit, pageOffset int) (int, []byte, error) {
				req := r.Clone(r.Context())
				u := *r.URL
				u.RawQuery = buildFanQuery(pageLimit, pageOffset)
				req.URL = &u
				rec := httptest.NewRecorder()
				local.ServeHTTP(rec, req)
				return rec.Code, rec.Body.Bytes(), nil
			})
			if ok {
				mu.Lock()
				results = append(results, archivedSourceResult{
					nodeID:    LocalNodeID,
					nodeName:  h.localNodeDisplayName(),
					summaries: summaries,
					total:     total,
				})
				mu.Unlock()
			}
		}()
	}

	for _, n := range remoteNodes {
		if targetNodeFilter != "" && !strings.EqualFold(targetNodeFilter, strings.TrimSpace(n.Name)) {
			continue
		}
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			summaries, total, code, ok := fetchPaged(func(pageLimit, pageOffset int) (int, []byte, error) {
				c, _, body, reqErr := h.doNodeRequest(
					ctx, h.listClient, node, http.MethodGet,
					"/gateway/conversations/archived", buildFanQuery(pageLimit, pageOffset), nil, "",
				)
				return c, body, reqErr
			})
			if !ok && code == http.StatusNotFound {
				// Legacy remote node (<= v1.3.2) without /gateway/conversations/archived:
				// fall back to GetAllCascadeTrajectories and filter archived sessions locally.
				c, _, respBody, reqErr := h.doNodeRequest(
					ctx, h.listClient, node, http.MethodPost,
					"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", "", []byte("{}"), "application/json",
				)
				if reqErr == nil && c == http.StatusOK {
					var env struct {
						TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
					}
					if json.Unmarshal(respBody, &env) == nil {
						legacyArchived := make(map[string]map[string]any)
						for cid, summary := range env.TrajectorySummaries {
							if summary == nil || !isHubSummaryArchived(summary) || isHubSummarySubagent(summary) {
								continue
							}
							if isSQ, _ := summary["isSideQuestion"].(bool); isSQ {
								continue
							}
							if !matchesHubArchivedFilters(cid, summary, searchQueryLower, unprefixedWSLower) {
								continue
							}
							legacyArchived[cid] = summary
						}
						summaries = legacyArchived
						total = len(legacyArchived)
						ok = true
					}
				}
			}
			if ok {
				mu.Lock()
				results = append(results, archivedSourceResult{
					nodeID:    node.ID,
					nodeName:  node.Name,
					summaries: summaries,
					total:     total,
				})
				mu.Unlock()
			}
		}(n)
	}

	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		ri, rj := h.aggregationNodeRank(results[i].nodeID), h.aggregationNodeRank(results[j].nodeID)
		if ri != rj {
			return ri < rj
		}
		return results[i].nodeID < results[j].nodeID
	})

	type mergedArchivedItem struct {
		id      string
		summary map[string]any
		sortTS  string
	}
	items := make([]mergedArchivedItem, 0, perNodeLimit)
	totalAcrossNodes := 0
	seen := make(map[string]bool)
	for _, res := range results {
		totalAcrossNodes += res.total
		for cid, summary := range res.summaries {
			if summary == nil || seen[cid] {
				continue
			}
			if !h.indexCascade(cid, res.nodeID) {
				continue
			}
			seen[cid] = true
			if h.shouldPrefixNode(res.nodeID) {
				curWS, _ := summary["workspaceName"].(string)
				summary["workspaceName"] = prefixWorkspaceWithNode(res.nodeName, curWS)
			}
			var ts string
			if sortByCreated {
				ts, _ = summary["createdTime"].(string)
				if ts == "" {
					ts, _ = summary["lastModifiedTime"].(string)
				}
			} else {
				ts, _ = summary["lastModifiedTime"].(string)
				if ts == "" {
					ts, _ = summary["createdTime"].(string)
				}
			}
			items = append(items, mergedArchivedItem{id: cid, summary: summary, sortTS: ts})
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].sortTS != items[j].sortTS {
			return items[i].sortTS > items[j].sortTS
		}
		return items[i].id < items[j].id
	})

	start := offset
	if start > len(items) {
		start = len(items)
	}
	end := start + limit
	if end > len(items) {
		end = len(items)
	}
	pageSummaries := make(map[string]map[string]any, end-start)
	orderedIDs := make([]string, 0, end-start)
	for _, item := range items[start:end] {
		pageSummaries[item.id] = item.summary
		orderedIDs = append(orderedIDs, item.id)
	}

	respBytes, err := json.Marshal(map[string]any{
		"trajectorySummaries": pageSummaries,
		"orderedIds":          orderedIDs,
		"total":               totalAcrossNodes,
		"offset":              offset,
		"limit":               limit,
		"hasMore":             end < totalAcrossNodes && len(orderedIDs) > 0,
		"nextOffset":          offset + len(orderedIDs),
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

func prefixWorkspaceWithNode(nodeName, wsName string) string {
	nodeName = strings.TrimSpace(nodeName)
	wsName = strings.TrimSpace(wsName)
	if nodeName == "" {
		return wsName
	}
	prefix := "[" + nodeName + "] "
	if strings.HasPrefix(wsName, prefix) {
		return wsName
	}
	if wsName == "" || strings.EqualFold(wsName, "Chat") {
		return prefix + "Chat"
	}
	return prefix + wsName
}

// =========================================================================
// Phase 1 Core Cascade-Scoped HTTP / ConnectRPC / WebSocket Routing
// =========================================================================

type cascadeRoutingFields struct {
	CascadeID            string `json:"cascadeId"`
	CascadeIDSnake       string `json:"cascade_id"`
	ConversationID       string `json:"conversationId"`
	ConversationIDSnake  string `json:"conversation_id"`
	ParentCascadeID      string `json:"parentCascadeId"`
	ParentConversationID string `json:"parentConversationId"`
	RootCascadeID        string `json:"rootCascadeId"`
	RootConversationID   string `json:"rootConversationId"`
	SideQuestionID       string `json:"sideQuestionId"`
	SourceCascadeID      string `json:"sourceCascadeId"`
}

func (f cascadeRoutingFields) firstCascadeID() string {
	for _, s := range []string{
		f.CascadeID, f.CascadeIDSnake, f.ConversationID, f.ConversationIDSnake,
		f.ParentCascadeID, f.ParentConversationID, f.RootCascadeID, f.RootConversationID,
		f.SideQuestionID, f.SourceCascadeID,
	} {
		if v := strings.TrimSpace(s); v != "" {
			return v
		}
	}
	return ""
}

type cascadeRoutingPeek struct {
	cascadeRoutingFields
	TaskID string `json:"taskId"`
	Calls  []struct {
		Body cascadeRoutingFields `json:"body"`
	} `json:"calls"`
}

func (p *cascadeRoutingPeek) extractCascadeID() string {
	if cid := p.cascadeRoutingFields.firstCascadeID(); cid != "" {
		return cid
	}
	for _, c := range p.Calls {
		if cid := c.Body.firstCascadeID(); cid != "" {
			return cid
		}
	}
	return ""
}

func isRemoteDraftOrAttachmentPath(path string) bool {
	return isRPCMethod(path, "SendUserCascadeMessage") ||
		path == "/gateway/btw/start" ||
		path == "/gateway/btw/reply"
}

func (h *Hub) handleCascadeRoutedRequest(w http.ResponseWriter, r *http.Request, local http.Handler) {
	// 1. Check explicit node override (?node= or ?mgy_node=); fail closed if target node is unavailable/disabled.
	if explicit := firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get("mgy_node")); explicit != "" {
		if strings.EqualFold(explicit, LocalNodeID) {
			if h.opts.Headless || local == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable on headless hub")
				return
			}
			local.ServeHTTP(w, r)
			return
		}
		node, ok := h.lookupNode(explicit)
		if !ok || !node.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", explicit))
			return
		}
		if isWebSocketUpgrade(r) {
			h.bridgeWSToNode(w, r, node, "")
		} else {
			h.forwardHTTPToNode(w, r, node, "", nil, nil, nil)
		}
		return
	}

	// 1b. Single-node Hub fast path: direct zero-copy passthrough to local when no remote nodes are enabled.
	enabledRemotes := h.enabledRemoteNodes()
	if !h.opts.Headless && len(enabledRemotes) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}

	// 2. Extract cascadeId from query parameters first (works for GET + WebSocket upgrades + query-scoped POSTs without touching body)
	cascadeID := extractCascadeIDFromQuery(r.URL.Query())

	// 3. Only read/peek request body when cascadeId was NOT provided in query params.
	// Uses a minimal targeted struct instead of map[string]any to avoid allocating full ASTs on large payloads.
	var bodyBytes []byte
	var taskIDFromBody string
	isMutatingHTTP := !isWebSocketUpgrade(r) && r.Body != nil &&
		(r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete)
	if cascadeID == "" && isMutatingHTTP {
		var err error
		bodyBytes, err = io.ReadAll(io.LimitReader(r.Body, 50<<20))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "failed to read request body")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		r.ContentLength = int64(len(bodyBytes))
		if len(bodyBytes) > 0 {
			var peek cascadeRoutingPeek
			if json.Unmarshal(bodyBytes, &peek) == nil {
				cascadeID = peek.extractCascadeID()
				taskIDFromBody = strings.TrimSpace(peek.TaskID)
			}
		}
	}

	// 4. Resolve target node from cascadeIndex (or taskIndex for task stop)
	var targetNodeID string
	var found bool
	if cascadeID != "" {
		targetNodeID, found = h.lookupCascadeNode(cascadeID)
	}
	if !found && taskIDFromBody != "" {
		targetNodeID, found = h.lookupTaskNode(taskIDFromBody)
	}

	// If cascadeId is still unknown and we have remote nodes, check the 5s negative probe cache
	// first; otherwise refresh trajectory indices (singleflight) and fall back to bounded
	// concurrent read-only owner probe (singleflight).
	var hadProbeFailure bool
	if !found && cascadeID != "" && len(enabledRemotes) > 0 {
		if !h.isCascadeNegativelyCached(cascadeID) {
			h.refreshCascadeIndexQuick(r.Context(), local)
			targetNodeID, found = h.lookupCascadeNode(cascadeID)
			if !found {
				targetNodeID, found, hadProbeFailure = h.probeCascadeOwner(r.Context(), cascadeID, local)
			}
		}
	}

	var remoteNode NodeConfig
	useRemote := false
	if found {
		if targetNodeID != LocalNodeID {
			n, ok := h.lookupNode(targetNodeID)
			if !ok || !n.Enabled {
				writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("target node %s is disabled or unavailable", targetNodeID))
				return
			}
			remoteNode = n
			useRemote = true
		} else if h.opts.Headless {
			writeJSONError(w, http.StatusServiceUnavailable, "local node is disabled in headless hub mode")
			return
		}
	} else if cascadeID != "" && (len(enabledRemotes) > 0 || h.opts.Headless) {
		// Explicit cascade-scoped request could not be matched to any node: never silently misroute
		// it to the default node (which would execute against the wrong machine).
		if hadProbeFailure {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("cascade %s could not be located (one or more Hub nodes are unreachable)", cascadeID))
		} else {
			writeJSONError(w, http.StatusNotFound, fmt.Sprintf("cascade %s not found on any Hub node", cascadeID))
		}
		return
	} else {
		// Unscoped gateway endpoint (e.g. /gateway/models, /connect-websocket without cascadeId),
		// or single-node non-headless Hub with no remote nodes: route locally or to default remote node.
		remoteNode, useRemote = h.pickDefaultTarget()
	}

	ownerNodeID := LocalNodeID
	if useRemote {
		ownerNodeID = remoteNode.ID
	}

	// Only read/unmarshal rawMap when forwarding to a remote node on draft/attachment-rewriting endpoints,
	// preserving remote draftScopeKey stripping, cloud-draft hydration, and attachment replication even when
	// cascadeId was supplied in query params.
	var rawMap map[string]any
	var remoteDraftScopeKey string
	var hubDraftSentPayload []byte
	if useRemote && isMutatingHTTP && isRemoteDraftOrAttachmentPath(r.URL.Path) {
		if bodyBytes == nil && r.Body != nil {
			var err error
			bodyBytes, err = io.ReadAll(io.LimitReader(r.Body, 50<<20))
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "failed to read request body")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
		if len(bodyBytes) > 0 && json.Unmarshal(bodyBytes, &rawMap) == nil && rawMap != nil {
			if dsk, ok := rawMap["draftScopeKey"].(string); ok {
				remoteDraftScopeKey = strings.TrimSpace(dsk)
				delete(rawMap, "draftScopeKey")
				if stripped, err := json.Marshal(rawMap); err == nil {
					bodyBytes = stripped
				}
			}
			hubDraftSentPayload = bodyBytes
		}
	}

	// Build response hooks for creation/fork/btw/subagent/swarm/delete so cascadeIndex & events
	// stay immediately up to date for BOTH local and remote nodes.
	// Status-only hooks (onStatus) never buffer response bodies so streaming ConnectRPC POSTs
	// (e.g. StreamTerminalOutput, StreamAgentStateUpdates) stream immediately with per-chunk Flush().
	var hooks *forwardHooks
	if !isWebSocketUpgrade(r) {
		switch {
		case useRemote && isRPCMethod(r.URL.Path, "SendUserCascadeMessage"):
			hooks = &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 {
						if cascadeID != "" || remoteDraftScopeKey != "" {
							sentPayload := hubDraftSentPayload
							if len(sentPayload) == 0 {
								sentPayload = bodyBytes
							}
							proxy.MarkDraftSentFromPayload(cascadeID, sentPayload, remoteDraftScopeKey)
						}
						h.BumpEvents()
					}
				},
			}
		case isRPCMethod(r.URL.Path, "DeleteCascadeTrajectory"):
			hooks = &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 && cascadeID != "" {
						h.removeCascade(cascadeID)
						proxy.MarkDraftDeletedForCascade(cascadeID)
						h.BumpEvents()
					}
				},
			}
		case r.URL.Path == "/gateway/cascade/fork" || r.URL.Path == "/gateway/btw/start" || r.URL.Path == "/gateway/btw/promote":
			hooks = &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						h.indexRelatedCascadesFromResponse(r.URL.Path, respBody, ownerNodeID)
						if r.URL.Path == "/gateway/btw/promote" && cascadeID != "" {
							h.removeCascade(cascadeID)
							proxy.MarkDraftDeletedForCascade(cascadeID)
						}
						h.BumpEvents()
					}
				},
			}
		case r.URL.Path == "/gateway/btw/list" ||
			r.URL.Path == "/gateway/btw/status" ||
			r.URL.Path == "/gateway/cascade/messages" ||
			r.URL.Path == "/gateway/swarm":
			hooks = &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						h.indexRelatedCascadesFromResponse(r.URL.Path, respBody, ownerNodeID)
					}
				},
			}
		case useRemote && r.Method == http.MethodPost && !isReadOnlyHubRPC(r.URL.Path):
			hooks = &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 {
						h.BumpEvents()
					}
				},
			}
		}
	}

	if !useRemote {
		if hooks != nil && hooks.inspectBody != nil {
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			respBytes := rec.Body.Bytes()
			hooks.inspectBody(rec.Code, respBytes)
			if hooks.onStatus != nil {
				hooks.onStatus(rec.Code)
			}
			copyResponseHeaders(w.Header(), rec.Header(), true)
			w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
			w.WriteHeader(rec.Code)
			_, _ = w.Write(respBytes)
			return
		}
		if hooks != nil && hooks.onStatus != nil {
			cw := &statusCaptureResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			local.ServeHTTP(cw, r)
			hooks.onStatus(cw.statusCode)
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	// WebSocket bridge
	if isWebSocketUpgrade(r) {
		h.bridgeWSToNode(w, r, remoteNode, "")
		return
	}

	// Phase 2: Before forwarding SendUserCascadeMessage or /gateway/btw/{start,reply} to a remote node,
	// first hydrate any Hub-stored cloud draft (since /gateway/drafts lives on Hub local), then
	// lazily replicate any Hub-staged file or media attachments onto that remote node!
	if rawMap != nil && isRPCMethod(r.URL.Path, "SendUserCascadeMessage") {
		hydrated, stripped, releaseCloudDraft, draftErr := proxy.HydrateCloudDraftForSend(rawMap, cascadeID, remoteDraftScopeKey)
		if releaseCloudDraft != nil {
			defer releaseCloudDraft()
		}
		if draftErr != nil {
			errCode := proxy.ErrCodeDraftStale
			if errors.Is(draftErr, proxy.ErrCloudDraftInFlight) {
				errCode = proxy.ErrCodeDraftInFlight
			}
			w.Header().Set(proxy.HeaderMgyError, errCode)
			writeJSON(w, http.StatusConflict, map[string]string{
				"code":  errCode,
				"error": draftErr.Error(),
			})
			return
		}
		if hydrated || stripped {
			if updated, merr := json.Marshal(rawMap); merr == nil {
				bodyBytes = updated
				hubDraftSentPayload = updated
			}
		}
	}
	if rawMap != nil && (isRPCMethod(r.URL.Path, "SendUserCascadeMessage") ||
		r.URL.Path == "/gateway/btw/start" ||
		r.URL.Path == "/gateway/btw/reply") {
		if rewritten, changed, repErr := h.replicateAttachmentsForRemoteNode(r.Context(), remoteNode, rawMap); repErr != nil {
			slog.Warn("[Hub] Failed to replicate attachments to remote node", "node", remoteNode.ID, "err", repErr)
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("failed to transfer attachment to node %s: %v", remoteNode.Name, repErr))
			return
		} else if changed {
			bodyBytes = rewritten
		}
	}

	h.forwardHTTPToNode(w, r, remoteNode, "", nil, bodyBytes, hooks)
}

// handleHubQueueMode routes per-cascade /gateway/queue-mode requests to the owning remote node
// and fans out global `enabled` toggle changes across Hub local + all remote nodes.
func (h *Hub) handleHubQueueMode(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method == http.MethodGet {
		cid := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		if cid != "" {
			if nodeID, ok := h.lookupCascadeNode(cid); ok && nodeID != LocalNodeID {
				if remoteNode, found := h.lookupNode(nodeID); found && remoteNode.Enabled {
					h.forwardHTTPToNode(w, r, remoteNode, "", nil, nil, nil)
					return
				}
			}
		}
		local.ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		local.ServeHTTP(w, r)
		return
	}
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 16*1024))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed reading body")
		return
	}
	var req struct {
		Enabled   *bool  `json:"enabled,omitempty"`
		CascadeID string `json:"cascadeId"`
		Mode      string `json:"mode"`
	}
	_ = json.Unmarshal(bodyBytes, &req)
	cid := strings.TrimSpace(req.CascadeID)
	if cid == "" {
		cid = strings.TrimSpace(r.URL.Query().Get("cascadeId"))
	}

	// Fan-out global enabled flag to all remote nodes when toggled.
	if req.Enabled != nil {
		if togglePayload, merr := json.Marshal(map[string]any{"enabled": *req.Enabled}); merr == nil {
			for _, node := range h.filteredRemoteNodes() {
				go func(n NodeConfig) {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					_, _, _, _ = h.doNodeRequest(ctx, h.listClient, n, http.MethodPut, "/gateway/queue-mode", "", togglePayload, "application/json")
				}(node)
			}
		}
	}

	if cid != "" {
		if nodeID, ok := h.lookupCascadeNode(cid); ok && nodeID != LocalNodeID {
			if remoteNode, found := h.lookupNode(nodeID); found && remoteNode.Enabled {
				if req.Enabled != nil {
					rec := httptest.NewRecorder()
					local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
				}
				h.forwardHTTPToNode(w, r, remoteNode, "", nil, bodyBytes, nil)
				return
			}
		}
	}
	local.ServeHTTP(w, cloneLocalRequest(r, bodyBytes))
}

type statusCaptureResponseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
}

func (w *statusCaptureResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.statusCode = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusCaptureResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.statusCode = http.StatusOK
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusCaptureResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusCaptureResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (h *Hub) indexTrajectorySummariesJSON(body []byte, nodeID string) {
	var env struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if json.Unmarshal(body, &env) != nil || len(env.TrajectorySummaries) == 0 {
		return
	}
	activeNodes := h.activeNodeSetSnapshot()
	h.indexMu.Lock()
	for cid, summary := range env.TrajectorySummaries {
		h.indexSummaryMetadataLocked(cid, summary, nodeID, activeNodes)
	}
	h.indexMu.Unlock()
	h.clearNegativeProbes(env.TrajectorySummaries)
}

func (h *Hub) indexRelatedCascadesFromResponse(path string, respBody []byte, ownerNodeID string) {
	if len(respBody) == 0 || ownerNodeID == "" {
		return
	}
	var ids []string
	switch path {
	case "/gateway/cascade/fork", "/gateway/btw/start", "/gateway/btw/promote":
		if newCID := extractNewCascadeIDFromResponse(respBody); newCID != "" {
			ids = append(ids, newCID)
		}
	case "/gateway/btw/list":
		var env struct {
			ParentCascadeID string `json:"parentCascadeId"`
			Items           []struct {
				CascadeID string `json:"cascadeId"`
			} `json:"items"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.ParentCascadeID != "" {
				ids = append(ids, env.ParentCascadeID)
			}
			for _, it := range env.Items {
				if it.CascadeID != "" {
					ids = append(ids, it.CascadeID)
				}
			}
		}
	case "/gateway/btw/status":
		var env struct {
			CascadeID       string `json:"cascadeId"`
			ParentCascadeID string `json:"parentCascadeId"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				ids = append(ids, env.CascadeID)
			}
			if env.ParentCascadeID != "" {
				ids = append(ids, env.ParentCascadeID)
			}
		}
	case "/gateway/cascade/messages":
		var env struct {
			CascadeID          string `json:"cascadeId"`
			ParentConversation string `json:"parentConversationId"`
			BranchOrigin       *struct {
				ParentCascadeID string `json:"parentCascadeId"`
			} `json:"branchOrigin"`
			Swarm *struct {
				CoordinatorID string `json:"coordinatorId"`
			} `json:"swarm"`
			Subagents []struct {
				ConversationID string `json:"conversationId"`
			} `json:"subagents"`
			SideQuestions []struct {
				CascadeID string `json:"cascadeId"`
			} `json:"sideQuestions"`
			Messages []struct {
				Subagent *struct {
					ConversationID string `json:"conversationId"`
				} `json:"subagent"`
				Workflow *struct {
					Phases []struct {
						Subagents []struct {
							ConversationID string `json:"conversationId"`
						} `json:"subagents"`
					} `json:"phases"`
				} `json:"workflow"`
			} `json:"messages"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				ids = append(ids, env.CascadeID)
			}
			if env.ParentConversation != "" {
				ids = append(ids, env.ParentConversation)
			}
			if env.BranchOrigin != nil && env.BranchOrigin.ParentCascadeID != "" {
				ids = append(ids, env.BranchOrigin.ParentCascadeID)
			}
			if env.Swarm != nil && env.Swarm.CoordinatorID != "" {
				ids = append(ids, env.Swarm.CoordinatorID)
			}
			for _, sa := range env.Subagents {
				if sa.ConversationID != "" {
					ids = append(ids, sa.ConversationID)
				}
			}
			for _, sq := range env.SideQuestions {
				if sq.CascadeID != "" {
					ids = append(ids, sq.CascadeID)
				}
			}
			for _, m := range env.Messages {
				if m.Subagent != nil && m.Subagent.ConversationID != "" {
					ids = append(ids, m.Subagent.ConversationID)
				}
				if m.Workflow != nil {
					for _, ph := range m.Workflow.Phases {
						for _, sa := range ph.Subagents {
							if sa.ConversationID != "" {
								ids = append(ids, sa.ConversationID)
							}
						}
					}
				}
			}
		}
	case "/gateway/swarm":
		var env struct {
			CascadeID     string `json:"cascadeId"`
			CoordinatorID string `json:"coordinatorId"`
			Members       []struct {
				ConversationID string `json:"conversationId"`
			} `json:"members"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				ids = append(ids, env.CascadeID)
			}
			if env.CoordinatorID != "" {
				ids = append(ids, env.CoordinatorID)
			}
			for _, m := range env.Members {
				if m.ConversationID != "" {
					ids = append(ids, m.ConversationID)
				}
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	activeNodes := h.activeNodeSetSnapshot()
	h.indexMu.Lock()
	for _, cid := range ids {
		h.indexCascadeLocked(cid, ownerNodeID, activeNodes)
	}
	h.indexMu.Unlock()
	h.probeMu.Lock()
	if len(h.probeNeg) > 0 {
		for _, cid := range ids {
			delete(h.probeNeg, strings.TrimSpace(cid))
		}
	}
	h.probeMu.Unlock()
}

func (h *Hub) refreshCascadeIndexQuick(ctx context.Context, local http.Handler) {
	// Singleflight coalescing: concurrent unknown-cascade lookups share one cluster index refresh.
	h.refreshMu.Lock()
	if fl := h.refreshFlight; fl != nil {
		h.refreshMu.Unlock()
		select {
		case <-fl.done:
		case <-ctx.Done():
		}
		return
	}
	fl := &refreshIndexFlight{done: make(chan struct{})}
	h.refreshFlight = fl
	h.refreshMu.Unlock()

	defer func() {
		h.refreshMu.Lock()
		if h.refreshFlight == fl {
			h.refreshFlight = nil
		}
		h.refreshMu.Unlock()
		close(fl.done)
	}()

	refreshCtx, cancelAll := context.WithTimeout(h.rootCtx, h.listTimeout)
	defer cancelAll()

	nodes := h.enabledRemoteNodes()
	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequestWithContext(refreshCtx, http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", bytes.NewReader([]byte("{}")))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK {
				h.indexTrajectorySummariesJSON(rec.Body.Bytes(), LocalNodeID)
			}
		}()
	}
	for _, n := range nodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			code, _, body, err := h.doNodeRequest(
				refreshCtx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
				"", []byte("{}"), "application/json",
			)
			if err != nil || code != http.StatusOK {
				return
			}
			h.indexTrajectorySummariesJSON(body, node.ID)
		}(n)
	}
	wg.Wait()
}

func looksLikeOwnedTrajectoryResponse(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) < 2 {
		return false
	}
	var m map[string]any
	if json.Unmarshal(trimmed, &m) != nil || len(m) == 0 {
		return false
	}
	if _, hasErr := m["error"]; hasErr {
		return false
	}
	if codeStr, ok := m["code"].(string); ok && strings.TrimSpace(codeStr) != "" {
		return false
	}
	return true
}

// probeCascadeOwner performs a bounded, read-only concurrent GetCascadeTrajectory probe across
// local and enabled remote nodes to locate cascades absent from GetAllCascadeTrajectories
// (e.g. hidden subagents, Swarm workers, or cascades on nodes whose list refresh timed out).
// Coalesces concurrent probes for the same cascadeID via singleflight and caches confirmed
// negative results (all nodes reachable, none own cascadeID) for 5s.
func (h *Hub) probeCascadeOwner(ctx context.Context, cascadeID string, local http.Handler) (nodeID string, found bool, hadNodeFailure bool) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return "", false, false
	}
	if h.isCascadeNegativelyCached(cascadeID) {
		return "", false, false
	}

	h.probeMu.Lock()
	if fl, ok := h.probeFlights[cascadeID]; ok && fl != nil {
		h.probeMu.Unlock()
		select {
		case <-fl.done:
			return fl.nodeID, fl.found, fl.hadNodeFailure
		case <-ctx.Done():
			return "", false, true
		}
	}
	fl := &probeOwnerFlight{done: make(chan struct{})}
	if h.probeFlights == nil {
		h.probeFlights = make(map[string]*probeOwnerFlight)
	}
	h.probeFlights[cascadeID] = fl
	h.probeMu.Unlock()

	startRev := h.events.currentRev()
	defer func() {
		fl.nodeID = nodeID
		fl.found = found
		fl.hadNodeFailure = hadNodeFailure
		h.probeMu.Lock()
		if h.probeFlights[cascadeID] == fl {
			delete(h.probeFlights, cascadeID)
		}
		h.probeMu.Unlock()
		if !found && !hadNodeFailure {
			h.recordNegativeProbe(cascadeID, startRev)
		}
		close(fl.done)
	}()

	probeBody, err := json.Marshal(map[string]string{"cascadeId": cascadeID})
	if err != nil {
		return "", false, false
	}

	probeCtx, cancel := context.WithTimeout(h.rootCtx, h.listTimeout)
	defer cancel()

	hitCh := make(chan string, 1)
	var hitFound atomic.Bool
	var failMu sync.Mutex
	recordHit := func(nid string) {
		if hitFound.CompareAndSwap(false, true) {
			hitCh <- nid
			cancel()
		}
	}

	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, rErr := http.NewRequestWithContext(probeCtx, http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", bytes.NewReader(probeBody))
			if rErr != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK && looksLikeOwnedTrajectoryResponse(rec.Body.Bytes()) {
				recordHit(LocalNodeID)
			}
		}()
	}

	for _, n := range h.enabledRemoteNodes() {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			code, _, body, reqErr := h.doNodeRequest(
				probeCtx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory",
				"", probeBody, "application/json",
			)
			if reqErr != nil {
				if !hitFound.Load() && h.rootCtx.Err() == nil {
					failMu.Lock()
					hadNodeFailure = true
					failMu.Unlock()
				}
				return
			}
			if code == http.StatusOK && looksLikeOwnedTrajectoryResponse(body) {
				recordHit(node.ID)
				return
			}
			if code >= 500 && code != http.StatusNotFound {
				// 502/503/504 from node proxy usually indicates upstream LS offline/error
				// (note: ConnectRPC NotFound can occasionally surface as 404 or 500 with not_found text).
				lower := strings.ToLower(string(body))
				if !strings.Contains(lower, "not found") && !strings.Contains(lower, "not_found") && !strings.Contains(lower, "does not exist") {
					failMu.Lock()
					hadNodeFailure = true
					failMu.Unlock()
				}
			}
		}(n)
	}

	doneCh := make(chan struct{})
	go func() {
		wg.Wait()
		close(doneCh)
	}()

	select {
	case nid := <-hitCh:
		h.indexCascade(cascadeID, nid)
		return nid, true, false
	case <-doneCh:
		select {
		case nid := <-hitCh:
			h.indexCascade(cascadeID, nid)
			return nid, true, false
		default:
			failMu.Lock()
			failed := hadNodeFailure
			failMu.Unlock()
			return "", false, failed
		}
	}
}

func isReadOnlyHubRPC(path string) bool {
	for _, suffix := range []string{
		"/GetAllCascadeTrajectories", "/GetCascadeTrajectory", "/GetCascadeTrajectorySteps", "/GetCascadeNuxes",
		"/GetAuthStatus", "/ReadProjects", "/SearchConversations",
		"/ListBackgroundTasks",
		"/StreamTerminalOutput", "/StreamAgentStateUpdates",
		"/gateway/status", "/gateway/projects", "/gateway/models",
		"/gateway/cascade/messages", "/gateway/cascade/changes", "/gateway/cascade/chapters",
		"/gateway/swarm", "/gateway/btw/list", "/gateway/btw/status",
	} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	// Treat read-only streaming ConnectRPC subscriptions (e.g. *ReactiveUpdates / StreamSearch*)
	// as read-only without hardcoding non-capability method names.
	if idx := strings.LastIndex(path, "/"); idx >= 0 {
		method := path[idx+1:]
		if strings.HasPrefix(method, "Stream") && (strings.HasSuffix(method, "Updates") || strings.HasSuffix(method, "Output") || strings.HasPrefix(method, "StreamSearch")) {
			return true
		}
	}
	return false
}

func extractCascadeIDFromQuery(q url.Values) string {
	for _, key := range []string{"cascadeId", "cascade_id", "conversationId", "conversation_id", "parentCascadeId", "parentConversationId", "id"} {
		if v := strings.TrimSpace(q.Get(key)); v != "" {
			return v
		}
	}
	return ""
}

func extractCascadeIDFromMap(m map[string]any) string {
	for _, key := range []string{
		"cascadeId", "cascade_id", "conversationId", "conversation_id",
		"parentCascadeId", "parentConversationId", "rootCascadeId", "rootConversationId",
		"sideQuestionId", "sourceCascadeId",
	} {
		if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	// Peek into /gateway/rpc-mux batched calls if present
	if calls, ok := m["calls"].([]any); ok {
		for _, c := range calls {
			if cm, ok := c.(map[string]any); ok {
				if body, ok := cm["body"].(map[string]any); ok {
					if cid := extractCascadeIDFromMap(body); cid != "" {
						return cid
					}
				}
			}
		}
	}
	return ""
}

func extractNewCascadeIDFromResponse(body []byte) string {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		return ""
	}
	for _, key := range []string{"cascadeId", "cascade_id", "sideQuestionId", "conversationId", "newCascadeId"} {
		if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func cloneLocalRequest(r *http.Request, body []byte) *http.Request {
	return cloneLocalRequestWithContext(r.Context(), r, body)
}

func cloneLocalRequestWithContext(ctx context.Context, r *http.Request, body []byte) *http.Request {
	req := r.Clone(ctx)
	req.Header = r.Header.Clone()
	req.Header.Del("Accept-Encoding")
	req.Header.Set(HeaderHubForwarded, "1")
	if body != nil {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
	}
	return req
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
