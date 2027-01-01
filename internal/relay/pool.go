package relay

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

const (
	defaultConnsPerNode          = 3
	maxConnsPerNode              = 4
	defaultRefreshInterval       = 6 * time.Hour
	defaultAuthRefreshCooldown   = 2 * time.Minute
	defaultReprobeInterval       = 20 * time.Minute
	defaultHealthPingInterval    = 1 * time.Minute
	defaultDegradedPingThreshold = 450 * time.Millisecond
	defaultDegradedCooldown      = 10 * time.Minute
	defaultDegradedBusyCooldown  = 2 * time.Minute
	severeCongestionMinRTT       = 600 * time.Millisecond
	severeCongestionMinDelta     = 150 * time.Millisecond
	probeSamplesPerNode          = 3
	probeAttemptTimeout          = 2000 * time.Millisecond
	probeSingleLossPenalty       = 100 * time.Millisecond
	probeSevereLossPenalty       = 1000 * time.Millisecond
	probeColdSpikeCutoff         = 900 * time.Millisecond
	probeColdSpikeMaxPenalty     = 200 * time.Millisecond
	// fallbackPriorityThreshold marks nodes with Priority >= this value (e.g. lax-cf at 999)
	// as emergency fallback-only nodes. They do not compete with healthy direct VPS nodes in
	// RTT races and are only probed/selected when all direct nodes fail or suffer severe loss.
	fallbackPriorityThreshold = 900
)

func isFallbackNode(n NodeConfig) bool {
	return n.Priority >= fallbackPriorityThreshold
}

// NodeConfig represents a single VPS relay node dispatched by the Worker pool.
type NodeConfig struct {
	ID        string `json:"id"`
	Region    string `json:"region"`
	Priority  int    `json:"priority"`
	Endpoint  string `json:"endpoint"`
	HealthURL string `json:"health_url"`
	Subdomain string `json:"subdomain"`
	URL       string `json:"url"`
	Token     string `json:"token"`
}

// PoolConfig configures a multi-VPS relay pool client with concurrent RTT race,
// loss-aware scoring, hysteresis pinning, automatic failover, periodic local reprobe,
// runtime ping degradation escape, periodic pool refresh, and optional L0/L1/L2 eco-idle governance.
type PoolConfig struct {
	Nodes                 []NodeConfig
	Listener              *StreamListener // preferred: direct in-process E2EE-guarded HTTP listener
	LocalAddr             string          // fallback if Listener is nil
	ConnsPerNode          int             // parallel yamux connections per node (default 3, max 4; negotiated with server)
	RefreshInterval       time.Duration   // Worker pool/token refresh interval (default 6h)
	EcoRefreshInterval    time.Duration   // Worker pool/token refresh interval while in L1 eco standby (default 24h)
	AuthRefreshCooldown   time.Duration   // minimum interval between reactive 401 token refreshes (default 2m)
	ReprobeInterval       time.Duration   // local RTT reprobe interval across cached nodes (default 20m)
	HealthPingInterval    time.Duration   // runtime yamux ping interval to detect congestion (default 1m)
	DegradedPingThreshold time.Duration   // yamux ping RTT treated as degraded (default 450ms)
	EnableEcoProtocol     bool            // advertise ?eco=1 for single-layer keepalive and CloseCodeIdleStandby (4000) support
	IdleEcoDelay          time.Duration   // zero-business-activity idle threshold to downscale L0->L1 single-slot (<=0 disables)
	StartDormant          bool            // start in L2 dormant standby (0 TCP, 0 probes, 0 Worker refresh) until Wake()
	OnServerIdleStandby   func(node NodeConfig, reason string) time.Duration
	RefreshFunc           func(ctx context.Context) ([]NodeConfig, error)
	OnEndpointChanged     func(node NodeConfig)
	OnConnected           func(node NodeConfig)
	OnAllFailed           func()
	ProbeClient           *http.Client
	NowFunc               func() time.Time
	Logger                *slog.Logger
}

// PoolProvider implements tunnel.Provider across a dynamic pool of mgy-relay VPS nodes.
type PoolProvider struct {
	cfg                   PoolConfig
	logger                *slog.Logger
	connsPerNode          int
	ecoRefreshInterval    time.Duration
	authRefreshCooldown   time.Duration
	reprobeInterval       time.Duration
	healthPingInterval    time.Duration
	degradedPingThreshold time.Duration
	nowFunc               func() time.Time

	mu                sync.RWMutex
	nodes             []NodeConfig
	activeNode        NodeConfig
	activeRTT         time.Duration
	running           bool
	needsInitialProbe bool
	cancel            context.CancelFunc
	epochCancel       context.CancelFunc
	done              chan struct{}
	degradeCh         chan struct{}
	scaleCh           chan struct{}
	wakeCh            chan struct{}
	sessions          map[*yamux.Session]struct{}

	lastBizActivityUnix atomic.Int64
	ecoStandby          atomic.Bool
	dormant             atomic.Bool
	dormantReason       atomic.Value // string

	authRefreshMu   sync.Mutex
	lastAuthRefresh time.Time
}

type idleStandbyError struct {
	Reason string
}

func (e *idleStandbyError) Error() string {
	if e.Reason == "" {
		return ErrIdleStandby.Error()
	}
	return fmt.Sprintf("%s (%s)", ErrIdleStandby.Error(), e.Reason)
}

func (e *idleStandbyError) Unwrap() error { return ErrIdleStandby }

func isIdleStandbyErr(err error) (string, bool) {
	if !errors.Is(err, ErrIdleStandby) {
		return "", false
	}
	var ise *idleStandbyError
	if errors.As(err, &ise) && ise != nil {
		return ise.Reason, true
	}
	return "", true
}

type dialHTTPError struct {
	StatusCode int
	Err        error
}

func (e *dialHTTPError) Error() string { return e.Err.Error() }
func (e *dialHTTPError) Unwrap() error { return e.Err }

func isAuthRejectedErr(err error) bool {
	var he *dialHTTPError
	return errors.As(err, &he) && he.StatusCode == http.StatusUnauthorized
}

// NewPoolProvider initializes a multi-node relay pool provider.
func NewPoolProvider(cfg PoolConfig) (*PoolProvider, error) {
	var valid []NodeConfig
	for _, n := range cfg.Nodes {
		if strings.TrimSpace(n.Endpoint) != "" && strings.TrimSpace(n.Token) != "" && strings.TrimSpace(n.URL) != "" {
			valid = append(valid, n)
		}
	}
	if len(valid) == 0 {
		return nil, fmt.Errorf("relay pool has no valid nodes")
	}
	if cfg.RefreshInterval <= 0 {
		cfg.RefreshInterval = defaultRefreshInterval
	}
	ecoRefreshInterval := cfg.EcoRefreshInterval
	if ecoRefreshInterval <= 0 {
		ecoRefreshInterval = defaultEcoRefreshInterval
	}
	if ecoRefreshInterval < cfg.RefreshInterval {
		ecoRefreshInterval = cfg.RefreshInterval
	}
	if cfg.AuthRefreshCooldown <= 0 {
		cfg.AuthRefreshCooldown = defaultAuthRefreshCooldown
	}
	nowFn := cfg.NowFunc
	if nowFn == nil {
		nowFn = time.Now
	}
	reprobeInterval := cfg.ReprobeInterval
	if reprobeInterval <= 0 {
		reprobeInterval = defaultReprobeInterval
	}
	healthPingInterval := cfg.HealthPingInterval
	if healthPingInterval <= 0 {
		healthPingInterval = defaultHealthPingInterval
	}
	degradedPingThreshold := cfg.DegradedPingThreshold
	if degradedPingThreshold <= 0 {
		degradedPingThreshold = defaultDegradedPingThreshold
	}
	if cfg.LocalAddr == "" {
		cfg.LocalAddr = "127.0.0.1:58900"
	}
	connsPerNode := cfg.ConnsPerNode
	if connsPerNode <= 0 {
		if envVal := strings.TrimSpace(os.Getenv("MGY_RELAY_CONNS")); envVal != "" {
			if n, err := strconv.Atoi(envVal); err == nil && n > 0 {
				connsPerNode = n
			}
		}
	}
	if connsPerNode <= 0 {
		connsPerNode = defaultConnsPerNode
	}
	if connsPerNode > maxConnsPerNode {
		connsPerNode = maxConnsPerNode
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	initialActive := valid[0]
	for _, n := range valid {
		if !isFallbackNode(n) {
			initialActive = n
			break
		}
	}
	pp := &PoolProvider{
		cfg:                   cfg,
		logger:                logger,
		connsPerNode:          connsPerNode,
		ecoRefreshInterval:    ecoRefreshInterval,
		authRefreshCooldown:   cfg.AuthRefreshCooldown,
		reprobeInterval:       reprobeInterval,
		healthPingInterval:    healthPingInterval,
		degradedPingThreshold: degradedPingThreshold,
		nowFunc:               nowFn,
		nodes:                 valid,
		activeNode:            initialActive,
		degradeCh:             make(chan struct{}, 1),
		scaleCh:               make(chan struct{}, 1),
		wakeCh:                make(chan struct{}, 1),
		sessions:              make(map[*yamux.Session]struct{}),
	}
	pp.lastBizActivityUnix.Store(nowFn().UnixNano())
	pp.dormantReason.Store("")
	return pp, nil
}

func (p *PoolProvider) now() time.Time {
	if p != nil && p.nowFunc != nil {
		return p.nowFunc()
	}
	return time.Now()
}

// IsEcoStandby reports whether the relay pool is currently downscaled to L1 single-slot eco mode.
func (p *PoolProvider) IsEcoStandby() bool {
	if p == nil {
		return false
	}
	return p.ecoStandby.Load()
}

// IsDormant reports whether the relay pool is currently suspended in L2 dormant mode (0 connections).
func (p *PoolProvider) IsDormant() bool {
	if p == nil {
		return false
	}
	return p.dormant.Load()
}

// DormantReason returns the reason the relay pool entered L2 dormant mode, if any.
func (p *PoolProvider) DormantReason() string {
	if p == nil {
		return ""
	}
	r, _ := p.dormantReason.Load().(string)
	return r
}

func (p *PoolProvider) signalScale() {
	select {
	case p.scaleCh <- struct{}{}:
	default:
	}
}

func (p *PoolProvider) signalWake() {
	select {
	case p.wakeCh <- struct{}{}:
	default:
	}
}

// NoteBusinessActivity records real client/mobile/web traffic (excluding health probes).
// If the pool was downscaled to L1 single-slot eco standby, it asynchronously scales back
// up to full parallel connections without blocking the first request.
func (p *PoolProvider) NoteBusinessActivity() {
	if p == nil {
		return
	}
	p.lastBizActivityUnix.Store(p.now().UnixNano())
	if p.ecoStandby.Swap(false) {
		p.logger.Info("⚡ [RelayPool] 检测到业务流，从 L1 节能单槽异步恢复满血并发连接")
		p.signalScale()
	}
}

// EnterDormant suspends all relay connections, probing, and periodic Worker refreshes until Wake() is called.
func (p *PoolProvider) EnterDormant(reason string) bool {
	if p == nil {
		return false
	}
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "idle_dormant"
	}
	if !p.dormant.CompareAndSwap(false, true) {
		return false
	}
	p.dormantReason.Store(cleanReason)
	p.ecoStandby.Store(false)
	p.logger.Info("🌙 [RelayPool] 进入 L2 深度休眠（已释放全部 VPS 连接、暂停探测与 Worker 刷新）", "reason", cleanReason)
	p.closeAllSessions()
	return true
}

// Wake resumes a dormant relay pool (or scales an eco-standby pool back to full speed) immediately.
func (p *PoolProvider) Wake(reason string) bool {
	if p == nil {
		return false
	}
	p.lastBizActivityUnix.Store(p.now().UnixNano())
	wasEco := p.ecoStandby.Swap(false)
	wasDormant := p.dormant.CompareAndSwap(true, false)
	if wasDormant {
		p.dormantReason.Store("")
		p.logger.Info("☀️  [RelayPool] 已从 L2 深度休眠唤醒，立即重连中继节点池", "reason", strings.TrimSpace(reason))
		p.signalWake()
		return true
	}
	if wasEco {
		p.logger.Info("⚡ [RelayPool] 主动唤醒，从 L1 节能单槽恢复满血并发连接", "reason", strings.TrimSpace(reason))
		p.signalScale()
		return true
	}
	// Also interrupt any server-requested idle backoff sleep inside supervise().
	p.signalWake()
	return false
}

func (p *PoolProvider) PublicURL() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activeNode.URL
}

func (p *PoolProvider) Subdomain() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activeNode.Subdomain
}

func (p *PoolProvider) Mode() string {
	return "relay_v1"
}

// ActiveNode returns a snapshot of the currently selected VPS node.
func (p *PoolProvider) ActiveNode() NodeConfig {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activeNode
}

// Start begins concurrent node RTT probing and launches the supervised failover loop.
func (p *PoolProvider) Start(ctx context.Context) error {
	p.mu.Lock()
	if p.running {
		p.mu.Unlock()
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	p.cancel = cancel
	p.done = done
	p.running = true
	p.lastBizActivityUnix.Store(p.now().UnixNano())
	nodesSnap := append([]NodeConfig(nil), p.nodes...)
	startDormant := p.cfg.StartDormant
	if startDormant {
		p.dormant.Store(true)
		p.dormantReason.Store("startup_dormant")
		p.needsInitialProbe = true
	}
	p.mu.Unlock()

	if !startDormant {
		// Pick lowest-RTT healthy node before establishing initial tunnel
		bestNode, bestRTT := p.selectFastestNode(runCtx, nodesSnap)

		p.mu.Lock()
		if !p.running || p.done != done || runCtx.Err() != nil {
			if p.done == done {
				p.running = false
			}
			p.mu.Unlock()
			close(done)
			if err := runCtx.Err(); err != nil {
				return err
			}
			return context.Canceled
		}
		p.mu.Unlock()

		p.setActiveNode(bestNode, bestRTT)
	} else {
		p.logger.Info("🌙 [RelayPool] 冷启动直接进入 L2 深度休眠（0 VPS 连接 / 0 测速 / 0 Worker 刷新），等待本地或设备唤醒")
	}

	go p.supervise(runCtx, done)
	if p.cfg.RefreshFunc != nil {
		go p.refreshLoop(runCtx)
	}
	go p.reprobeLoop(runCtx)
	go p.healthWatchdogLoop(runCtx)
	return nil
}

// Stop terminates all active relay tunnel sessions and halts background supervision.
func (p *PoolProvider) Stop() {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return
	}
	cancel := p.cancel
	epochCancel := p.epochCancel
	done := p.done
	p.running = false
	p.mu.Unlock()

	if epochCancel != nil {
		epochCancel()
	}
	if cancel != nil {
		cancel()
	}
	p.closeAllSessions()
	if done != nil {
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
		}
	}
}

func (p *PoolProvider) addSession(s *yamux.Session) {
	p.mu.Lock()
	p.sessions[s] = struct{}{}
	p.mu.Unlock()
}

func (p *PoolProvider) removeSession(s *yamux.Session) {
	p.mu.Lock()
	delete(p.sessions, s)
	p.mu.Unlock()
}

func (p *PoolProvider) activeSessionCount() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	n := 0
	for s := range p.sessions {
		if !s.IsClosed() {
			n++
		}
	}
	return n
}

func (p *PoolProvider) totalNumStreams() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	total := 0
	for s := range p.sessions {
		if !s.IsClosed() {
			total += s.NumStreams()
		}
	}
	return total
}

func (p *PoolProvider) closeAllSessions() {
	p.mu.Lock()
	list := make([]*yamux.Session, 0, len(p.sessions))
	for s := range p.sessions {
		list = append(list, s)
	}
	epochCancel := p.epochCancel
	p.mu.Unlock()

	if epochCancel != nil {
		epochCancel()
	}
	for _, s := range list {
		_ = s.Close()
	}
}

func (p *PoolProvider) setActiveNode(node NodeConfig, rtt time.Duration) {
	p.mu.Lock()
	changed := p.activeNode.URL != node.URL || p.activeNode.Endpoint != node.Endpoint
	p.activeNode = node
	if rtt > 0 {
		p.activeRTT = rtt
	}
	p.mu.Unlock()
	if changed && p.cfg.OnEndpointChanged != nil {
		p.cfg.OnEndpointChanged(node)
	}
}

type nodeProbeResult struct {
	node      NodeConfig
	rtt       time.Duration // loss- and jitter-adjusted effective score for ranking
	medianRTT time.Duration // raw median of successful probes
	successes int
	attempts  int
	ok        bool
	idx       int
}

func (r nodeProbeResult) hadLoss() bool {
	return r.attempts > 0 && r.successes < r.attempts
}

func (r nodeProbeResult) severeLoss() bool {
	return r.attempts >= 2 && r.successes <= 1
}

func (p *PoolProvider) selectFastestNode(ctx context.Context, nodes []NodeConfig) (NodeConfig, time.Duration) {
	results := p.probeAllNodes(ctx, nodes)
	if len(results) == 0 {
		return nodes[0], 0
	}
	best := results[0]
	if best.ok {
		p.logger.Info("🌐 [RelayPool] 测速优选完成",
			"node", best.node.ID,
			"region", best.node.Region,
			"fallback", isFallbackNode(best.node),
			"rtt_ms", best.rtt.Milliseconds(),
			"med_ms", best.medianRTT.Milliseconds(),
			"ok", fmt.Sprintf("%d/%d", best.successes, best.attempts))
		return best.node, best.rtt
	}
	return best.node, 0
}

type indexedNode struct {
	idx  int
	node NodeConfig
}

func sortProbeResults(results []nodeProbeResult) {
	// Sort by a strict total order so ranking is invariant to concurrent probe
	// completion order (a ±15ms tolerance inside sort.Slice violates transitivity
	// and can select arbitrarily slower nodes depending on arrival permutation).
	sort.Slice(results, func(i, j int) bool {
		if results[i].ok != results[j].ok {
			return results[i].ok
		}
		if results[i].ok && results[j].ok {
			// Severely lossy nodes (<=1/3 probes succeeded) always rank behind healthy peers.
			if results[i].severeLoss() != results[j].severeLoss() {
				return !results[i].severeLoss()
			}
			// Emergency fallback nodes (Priority >= 900, e.g. lax-cf) always rank behind
			// equally healthy primary direct nodes regardless of RTT.
			iFallback := isFallbackNode(results[i].node)
			jFallback := isFallbackNode(results[j].node)
			if iFallback != jFallback {
				return !iFallback
			}
			if results[i].rtt != results[j].rtt {
				return results[i].rtt < results[j].rtt
			}
		} else {
			// When both failed, still keep primary direct nodes ahead of fallback nodes.
			iFallback := isFallbackNode(results[i].node)
			jFallback := isFallbackNode(results[j].node)
			if iFallback != jFallback {
				return !iFallback
			}
		}
		return results[i].idx < results[j].idx
	})

	// Within 15ms of the fastest node in the winning health/tier bucket, respect
	// Dispatcher's region/priority order by promoting the lowest-idx tied peer to index 0.
	if len(results) <= 1 || !results[0].ok {
		return
	}
	bestRTT := results[0].rtt
	bestSevere := results[0].severeLoss()
	bestFallback := isFallbackNode(results[0].node)
	winnerPos := 0
	for i := 1; i < len(results); i++ {
		if !results[i].ok ||
			results[i].severeLoss() != bestSevere ||
			isFallbackNode(results[i].node) != bestFallback ||
			results[i].rtt-bestRTT > 15*time.Millisecond {
			break
		}
		if results[i].idx < results[winnerPos].idx {
			winnerPos = i
		}
	}
	if winnerPos > 0 {
		winner := results[winnerPos]
		copy(results[1:winnerPos+1], results[0:winnerPos])
		results[0] = winner
	}
}

func (p *PoolProvider) probeNodeGroup(ctx context.Context, group []indexedNode) []nodeProbeResult {
	if len(group) == 0 {
		return nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5500*time.Millisecond)
	defer cancel()

	if len(group) == 1 {
		res := p.probeNode(probeCtx, group[0].node, group[0].idx)
		return []nodeProbeResult{res}
	}

	resCh := make(chan nodeProbeResult, len(group))
	for _, item := range group {
		go func(it indexedNode) {
			resCh <- p.probeNode(probeCtx, it.node, it.idx)
		}(item)
	}

	results := make([]nodeProbeResult, 0, len(group))
	for range group {
		results = append(results, <-resCh)
	}
	sortProbeResults(results)
	return results
}

func (p *PoolProvider) probeAllNodes(ctx context.Context, nodes []NodeConfig) []nodeProbeResult {
	if len(nodes) == 0 {
		return nil
	}
	if len(nodes) == 1 {
		res := p.probeNode(ctx, nodes[0], 0)
		return []nodeProbeResult{res}
	}

	var primary, fallback []indexedNode
	for i, n := range nodes {
		item := indexedNode{idx: i, node: n}
		if isFallbackNode(n) {
			fallback = append(fallback, item)
		} else {
			primary = append(primary, item)
		}
	}

	// Stage 1: Probe primary direct nodes first. If at least one direct node is healthy
	// (ok and without severe packet loss), skip probing emergency fallback nodes (e.g. lax-cf)
	// entirely so fallback endpoints do not steal traffic or burn unnecessary Cloudflare requests.
	primaryResults := p.probeNodeGroup(ctx, primary)
	if len(primaryResults) > 0 && primaryResults[0].ok && !primaryResults[0].severeLoss() {
		return primaryResults
	}

	// Stage 2: No healthy primary direct node was found (all failed, severely lossy, or none configured).
	// Probe emergency fallback nodes on demand and merge-sort both tiers.
	if len(fallback) == 0 {
		return primaryResults
	}
	fallbackResults := p.probeNodeGroup(ctx, fallback)
	combined := make([]nodeProbeResult, 0, len(primaryResults)+len(fallbackResults))
	combined = append(combined, primaryResults...)
	combined = append(combined, fallbackResults...)
	sortProbeResults(combined)
	return combined
}

func (p *PoolProvider) probeSingle(ctx context.Context, node NodeConfig) (time.Duration, bool) {
	res := p.probeNode(ctx, node, 0)
	return res.rtt, res.ok
}

// probeNode executes up to 3 lightweight probes (1 cold + 2 keep-alive warm probes) to expose
// both cold-start SYN/TLS packet loss and evening-peak retransmit jitter, computing a
// loss- and jitter-adjusted effective RTT score.
func (p *PoolProvider) probeNode(ctx context.Context, node NodeConfig, idx int) nodeProbeResult {
	res := nodeProbeResult{node: node, idx: idx}
	healthURL := strings.TrimSpace(node.HealthURL)
	if healthURL == "" {
		return res
	}

	// Prefer direct (Proxy: nil) probes so a developer's local Clash/VPN proxy
	// (often routed via US/EU nodes) does not distort physical RTT selection.
	directRes := p.probeSeries(ctx, healthURL, nil)
	directRes.node = node
	directRes.idx = idx
	if directRes.ok || p.cfg.ProbeClient != nil || ctx.Err() != nil {
		return directRes
	}

	// Proxy fallback: if direct outbound 443 is blocked, try env proxy or detected local/system proxy once.
	if proxyURL := resolveRelayFallbackProxy(healthURL); proxyURL != nil {
		proxyRes := p.probeSeries(ctx, healthURL, proxyURL)
		proxyRes.node = node
		proxyRes.idx = idx
		if proxyRes.ok {
			return proxyRes
		}
	}
	return directRes
}

func (p *PoolProvider) probeSeries(ctx context.Context, healthURL string, proxyURL *url.URL) nodeProbeResult {
	client := p.cfg.ProbeClient
	var ownedTransport *http.Transport
	if client == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		// Keep connections alive across the 3 samples of this node so sample 0 tests
		// cold TCP+TLS connect while samples 1-2 measure warm RTT and retransmit jitter.
		tr.DisableKeepAlives = false
		tr.MaxIdleConnsPerHost = 2
		if proxyURL != nil {
			tr.Proxy = http.ProxyURL(proxyURL)
		} else {
			tr.Proxy = nil
		}
		if tr.TLSClientConfig == nil {
			tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		} else if tr.TLSClientConfig.MinVersion < tls.VersionTLS12 {
			tr.TLSClientConfig.MinVersion = tls.VersionTLS12
		}
		ownedTransport = tr
		client = &http.Client{
			Transport: tr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		defer ownedTransport.CloseIdleConnections()
	}

	var (
		rtts             []time.Duration
		coldRTT          time.Duration
		attempts         int
		consecutiveFails int
	)

	for i := 0; i < probeSamplesPerNode; i++ {
		if ctx.Err() != nil {
			break
		}
		attempts++
		attemptCtx, cancel := context.WithTimeout(ctx, probeAttemptTimeout)
		rtt, ok := p.probeOnceWithClient(attemptCtx, client, healthURL)
		cancel()
		if ok {
			consecutiveFails = 0
			if len(rtts) == 0 {
				coldRTT = rtt
			}
			rtts = append(rtts, rtt)
		} else {
			consecutiveFails++
			// If 2 consecutive attempts failed and already consumed >=1.5s, stop early
			// so dead/heavily-congested nodes don't stall startup probing.
			if consecutiveFails >= 2 && rtt >= 1500*time.Millisecond {
				break
			}
		}
	}

	res := nodeProbeResult{
		attempts:  attempts,
		successes: len(rtts),
		ok:        len(rtts) > 0,
	}
	if !res.ok {
		return res
	}

	res.medianRTT = medianDuration(rtts)
	res.rtt = scoreProbeSamples(rtts, coldRTT, attempts)
	return res
}

// scoreProbeSamples turns raw probe RTTs into a loss- and jitter-aware score:
//   - 3/3 ok: uses warm samples (rtts[1:]) weighted 25% min + 75% max so retransmit spikes
//     (e.g. 49ms -> 302ms) are penalized instead of hidden by min(), plus a mild cold-connect
//     penalty if TCP+TLS handshake exceeded 900ms (SYN retransmit).
//   - 2/3 ok (1 transient failure): adds +100ms loss penalty on top of the post-recovery RTT.
//   - 1/3 ok (>=50% loss): adds +1000ms severe-loss penalty (and ranked behind healthy peers).
func scoreProbeSamples(rtts []time.Duration, coldRTT time.Duration, attempts int) time.Duration {
	if len(rtts) == 0 {
		return 0
	}
	var score time.Duration
	if len(rtts) >= 3 {
		warmMin, warmMax := rtts[1], rtts[1]
		for _, d := range rtts[2:] {
			if d < warmMin {
				warmMin = d
			}
			if d > warmMax {
				warmMax = d
			}
		}
		score = (warmMin + 3*warmMax) / 4
		if coldRTT > probeColdSpikeCutoff {
			extra := (coldRTT - probeColdSpikeCutoff) / 4
			if extra > probeColdSpikeMaxPenalty {
				extra = probeColdSpikeMaxPenalty
			}
			score += extra
		}
	} else if len(rtts) == 2 {
		// rtts[0] was cold (after 1st failed), rtts[1] was warm.
		// Penalize if warm jumped above cold or still spiky.
		warm := rtts[1]
		if warm > rtts[0] {
			score = (rtts[0] + 3*warm) / 4
		} else {
			score = warm
		}
		if rtts[0] > probeColdSpikeCutoff {
			extra := (rtts[0] - probeColdSpikeCutoff) / 4
			if extra > probeColdSpikeMaxPenalty {
				extra = probeColdSpikeMaxPenalty
			}
			score += extra
		}
	} else {
		score = rtts[0]
	}

	failures := attempts - len(rtts)
	if failures >= 2 || (attempts >= 2 && len(rtts) == 1) {
		score += probeSevereLossPenalty
	} else if failures == 1 {
		score += probeSingleLossPenalty
	}
	if score <= 0 {
		score = time.Millisecond
	}
	return score
}

func medianDuration(vals []time.Duration) time.Duration {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]time.Duration(nil), vals...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2
}

func (p *PoolProvider) probeOnceWithClient(ctx context.Context, client *http.Client, healthURL string) (time.Duration, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return 0, false
	}
	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return elapsed, false
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return elapsed, false
	}
	return elapsed, true
}

var (
	fallbackProxyResolverMu sync.RWMutex
	fallbackProxyResolver   func(rawURL string) *url.URL = defaultEnvFallbackProxy
)

// SetFallbackProxyResolver registers an optional fallback proxy resolver (e.g. OS/local
// proxy detection from internal/config) used when direct relay probing or dialing fails.
// Keeping this decoupled preserves standalone cmd/relay Docker builds.
func SetFallbackProxyResolver(fn func(rawURL string) *url.URL) {
	fallbackProxyResolverMu.Lock()
	if fn == nil {
		fallbackProxyResolver = defaultEnvFallbackProxy
	} else {
		fallbackProxyResolver = fn
	}
	fallbackProxyResolverMu.Unlock()
}

func defaultEnvFallbackProxy(rawURL string) *url.URL {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u == nil {
		return nil
	}
	switch strings.ToLower(u.Scheme) {
	case "wss":
		u.Scheme = "https"
	case "ws":
		u.Scheme = "http"
	}
	proxyURL, err := http.ProxyFromEnvironment(&http.Request{URL: u})
	if err != nil || proxyURL == nil {
		return nil
	}
	return proxyURL
}

func resolveRelayFallbackProxy(rawURL string) *url.URL {
	fallbackProxyResolverMu.RLock()
	fn := fallbackProxyResolver
	fallbackProxyResolverMu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn(rawURL)
}

func hasEnvProxyForURL(rawURL string) bool {
	return defaultEnvFallbackProxy(rawURL) != nil
}

func (p *PoolProvider) supervise(ctx context.Context, done chan struct{}) {
	defer close(done)

	consecutiveOnNode := 0
	totalConsecutiveFailures := 0
	allFailedNotified := false
	backoffStep := 0
	failedNodes := make(map[string]struct{})

	for {
		if ctx.Err() != nil {
			return
		}
		if p.dormant.Load() {
			select {
			case <-ctx.Done():
				return
			case <-p.wakeCh:
			}
			continue
		}

		p.mu.Lock()
		doInitialProbe := p.needsInitialProbe
		p.needsInitialProbe = false
		nodesSnap := append([]NodeConfig(nil), p.nodes...)
		p.mu.Unlock()
		if doInitialProbe {
			// Refresh cached pool nodes once on cold-dormant wakeup (best-effort short timeout).
			if p.cfg.RefreshFunc != nil {
				rCtx, rCancel := context.WithTimeout(ctx, 4*time.Second)
				fresh, rErr := p.cfg.RefreshFunc(rCtx)
				rCancel()
				if rErr == nil && len(fresh) > 0 {
					p.mu.Lock()
					p.nodes = fresh
					nodesSnap = append([]NodeConfig(nil), fresh...)
					p.mu.Unlock()
				}
			}
			if len(nodesSnap) > 0 {
				bestNode, bestRTT := p.selectFastestNode(ctx, nodesSnap)
				if ctx.Err() != nil {
					return
				}
				p.setActiveNode(bestNode, bestRTT)
			}
		}

		node := p.ActiveNode()
		startedAt := time.Now()
		allDownOutage, err := p.runNodeEpoch(ctx, node)
		if ctx.Err() != nil {
			return
		}
		if p.dormant.Load() {
			consecutiveOnNode = 0
			totalConsecutiveFailures = 0
			backoffStep = 0
			clear(failedNodes)
			continue
		}

		// Server gently evicted this idle tunnel via CloseCodeIdleStandby (4000):
		// NEVER fail over across sibling VPS nodes and NEVER trigger Cloudflare fallback.
		if standbyReason, ok := isIdleStandbyErr(err); ok {
			consecutiveOnNode = 0
			totalConsecutiveFailures = 0
			backoffStep = 0
			clear(failedNodes)

			retryAfter := 60 * time.Minute
			if p.cfg.OnServerIdleStandby != nil {
				retryAfter = p.cfg.OnServerIdleStandby(node, standbyReason)
			}
			if p.dormant.Load() {
				continue
			}
			if retryAfter <= 0 {
				p.EnterDormant("server_idle_standby")
				continue
			}
			p.ecoStandby.Store(true)
			p.logger.Info("🌙 [RelayPool] 服务端温和下线空闲隧道（4000），暂停重连等待退避或唤醒",
				"node", node.ID, "reason", standbyReason, "retry_in", retryAfter.Round(time.Second))
			timer := time.NewTimer(retryAfter)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-p.wakeCh:
				timer.Stop()
			case <-timer.C:
			}
			continue
		}

		// If refreshLoop explicitly switched activeNode or rotated its token while this epoch was running, reconnect immediately.
		if cur := p.ActiveNode(); cur.ID != node.ID || cur.Endpoint != node.Endpoint || cur.Token != node.Token {
			consecutiveOnNode = 0
			backoffStep = 0
			clear(failedNodes)
			continue
		}

		// If the relay rejected our cached token with HTTP 401 (e.g. secret rotation or shared
		// fallback domain migrated to another VPS), immediately refresh the pool/tokens under cooldown
		// instead of waiting up to 6h for the periodic refresh ticker.
		if isAuthRejectedErr(err) && p.cfg.RefreshFunc != nil {
			if p.refreshOnAuthRejected(ctx, node) {
				consecutiveOnNode = 0
				totalConsecutiveFailures = 0
				backoffStep = 0
				clear(failedNodes)
				continue
			}
		}

		if allDownOutage {
			if time.Since(startedAt) >= 30*time.Second {
				totalConsecutiveFailures = 0
				allFailedNotified = false
				clear(failedNodes)
			}
			consecutiveOnNode = 3
			totalConsecutiveFailures += 3
			backoffStep++
		} else if time.Since(startedAt) >= 30*time.Second || err == nil {
			consecutiveOnNode = 0
			totalConsecutiveFailures = 0
			backoffStep = 0
			allFailedNotified = false
			clear(failedNodes)
		} else {
			consecutiveOnNode++
			totalConsecutiveFailures++
			backoffStep++
		}

		// Failover to next healthy node in pool after 3 consecutive failures on current node
		if consecutiveOnNode >= 3 {
			failedNodes[node.Endpoint] = struct{}{}

			p.mu.RLock()
			allNodes := append([]NodeConfig(nil), p.nodes...)
			p.mu.RUnlock()

			poolExhausted := len(allNodes) > 0 && totalConsecutiveFailures >= len(allNodes)*3

			if len(allNodes) > 1 {
				var unfailed, alternatives []NodeConfig
				for _, cand := range allNodes {
					if cand.ID != node.ID || cand.Endpoint != node.Endpoint {
						alternatives = append(alternatives, cand)
						if _, failed := failedNodes[cand.Endpoint]; !failed {
							unfailed = append(unfailed, cand)
						}
					}
				}
				candidates := unfailed
				if len(candidates) == 0 {
					clear(failedNodes)
					failedNodes[node.Endpoint] = struct{}{}
					candidates = alternatives
				}
				nextNode, nextRTT := p.selectFastestNode(ctx, candidates)
				if nextRTT > 0 {
					p.logger.Warn("🔄 [RelayPool] 当前节点不可达，自动故障转移至备用节点",
						"from", node.ID, "to", nextNode.ID, "rtt_ms", nextRTT.Milliseconds())
					p.setActiveNode(nextNode, nextRTT)
					consecutiveOnNode = 0
					if !poolExhausted {
						backoffStep = 0
						continue
					}
				}
			}

			// All pool nodes are currently down or every node has failed a full cycle;
			// notify fallback hook once so gateway can activate Cloudflare fallback.
			if !allFailedNotified && p.cfg.OnAllFailed != nil {
				allFailedNotified = true
				go p.cfg.OnAllFailed()
			}
		}

		delay := nextClientBackoff(backoffStep)
		p.logger.Warn("⚠️  [RelayPool] 中继节点连接断开，准备重连",
			"node", node.ID, "err", err, "retry_in", delay.Round(100*time.Millisecond))

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func shouldMigrateIdle(cur, best nodeProbeResult, degraded bool) bool {
	if !best.ok || best.node.ID == cur.node.ID {
		return false
	}
	// Never migrate from a healthy primary direct node onto an emergency fallback node
	// (Priority >= 900, e.g. lax-cf) merely because the fallback has lower RTT.
	if !isFallbackNode(cur.node) && isFallbackNode(best.node) && cur.ok && !cur.severeLoss() {
		return false
	}
	// Always escape an emergency fallback node promptly as soon as any healthy primary direct
	// node is reachable, without requiring an RTT delta advantage.
	if isFallbackNode(cur.node) && !isFallbackNode(best.node) && best.ok && !best.severeLoss() {
		return true
	}
	if !cur.ok {
		return true
	}
	// Escape a severely lossy node (<=1/3 probes succeeded) when a healthy peer is available.
	if cur.severeLoss() && !best.severeLoss() {
		return true
	}
	// Always escape a lossy current node when a zero-loss faster alternative exists.
	if cur.hadLoss() && !best.hadLoss() && best.rtt < cur.rtt {
		return true
	}
	// If runtime ping watchdog flagged sustained congestion, use a lower escape threshold.
	if degraded {
		return cur.rtt-best.rtt >= 30*time.Millisecond && float64(best.rtt) < float64(cur.rtt)*0.75
	}
	// Normal hysteresis: require >=50ms improvement AND >40% faster to avoid route flapping.
	return cur.rtt-best.rtt >= 50*time.Millisecond && float64(best.rtt) < float64(cur.rtt)*0.6
}

// shouldMigrateUnderSevereCongestion decides whether runtime evening-peak congestion is bad
// enough to migrate even while long-lived client SSE/WebSocket streams keep totalNumStreams() > 0.
// Mobile and Web clients transparently re-lock onto the new active node via RelayPoolResolver.
func shouldMigrateUnderSevereCongestion(cur, best nodeProbeResult) bool {
	if !best.ok || best.node.ID == cur.node.ID {
		return false
	}
	// Never preempt active streams onto an emergency fallback node unless the active direct node is down/severely lossy.
	if !isFallbackNode(cur.node) && isFallbackNode(best.node) && cur.ok && !cur.severeLoss() {
		return false
	}
	// Promptly escape an emergency fallback node once a clean primary direct node is healthy.
	if isFallbackNode(cur.node) && !isFallbackNode(best.node) && best.ok && !best.hadLoss() {
		return true
	}
	if !cur.ok {
		return true
	}
	if cur.severeLoss() && !best.severeLoss() {
		return true
	}
	// Sustained severe RTT (>=600ms) while a zero-loss peer is >=150ms and >45% faster.
	return !best.hadLoss() &&
		cur.rtt >= severeCongestionMinRTT &&
		cur.rtt-best.rtt >= severeCongestionMinDelta &&
		float64(best.rtt) < float64(cur.rtt)*0.55
}

func (p *PoolProvider) evaluateAndMigrateIdle(ctx context.Context, nodes []NodeConfig, curNode NodeConfig, reason string, degraded bool) bool {
	if len(nodes) <= 1 {
		return false
	}
	busyAtStart := p.totalNumStreams() != 0
	if busyAtStart && !degraded {
		return false
	}
	results := p.probeAllNodes(ctx, nodes)
	if len(results) == 0 || !results[0].ok {
		return false
	}
	best := results[0]
	if best.node.ID == curNode.ID {
		return false
	}
	var curRes nodeProbeResult
	foundCur := false
	for _, r := range results {
		if r.node.ID == curNode.ID && r.node.Endpoint == curNode.Endpoint {
			curRes = r
			foundCur = true
			break
		}
	}
	if !foundCur {
		if isFallbackNode(curNode) && !isFallbackNode(best.node) && best.ok && !best.severeLoss() {
			// Current node is an emergency fallback (e.g. lax-cf) and a healthy primary direct node
			// was found in Stage 1; migrate back without wasting a probe on the fallback endpoint.
			curRes = nodeProbeResult{node: curNode, ok: true}
		} else {
			curRes = p.probeNode(ctx, curNode, len(results))
		}
	}
	// Re-check stream count right before closing sessions: idle migration uses hysteresis,
	// whereas active-stream migration requires severe congestion so healthy SSE sessions aren't churned.
	busyNow := p.totalNumStreams() != 0
	var migrate bool
	if busyNow {
		migrate = degraded && shouldMigrateUnderSevereCongestion(curRes, best)
	} else {
		migrate = shouldMigrateIdle(curRes, best, degraded)
	}
	if migrate {
		msg := "🚀 [RelayPool] 发现更优节点，空闲时无感切换"
		if busyNow {
			msg = "🚀 [RelayPool] 检测到严重拥堵/丢包，主动切换至更优节点"
		}
		p.logger.Info(msg,
			"reason", reason,
			"busy_streams", busyNow,
			"escape_fallback", isFallbackNode(curNode) && !isFallbackNode(best.node),
			"from", curNode.ID, "from_ms", curRes.rtt.Milliseconds(), "from_ok", fmt.Sprintf("%d/%d", curRes.successes, curRes.attempts),
			"to", best.node.ID, "to_ms", best.rtt.Milliseconds(), "to_ok", fmt.Sprintf("%d/%d", best.successes, best.attempts))
		p.setActiveNode(best.node, best.rtt)
		p.closeAllSessions()
		return true
	}
	return false
}

func (p *PoolProvider) applyRefreshedNodes(ctx context.Context, fresh []NodeConfig, reason string, allowIdleMigrate bool) (changed bool) {
	// Refresh cached pool nodes and update activeNode in place (preserving activeRTT)
	// when still present so rotated relay tokens/URLs take effect immediately on reconnect.
	p.mu.Lock()
	p.nodes = fresh
	curNode := p.activeNode
	stillPresent := false
	tokenRotated := false
	urlChanged := false
	var updatedNode NodeConfig
	for _, n := range fresh {
		if n.ID == curNode.ID && n.Endpoint == curNode.Endpoint {
			stillPresent = true
			tokenRotated = n.Token != curNode.Token
			urlChanged = n.URL != curNode.URL
			p.activeNode = n
			curNode = n
			updatedNode = n
			break
		}
	}
	p.mu.Unlock()

	if stillPresent {
		if tokenRotated {
			p.logger.Info("🔑 [RelayPool] 检测到当前中继节点令牌已轮换，已更新活跃节点凭据", "node", updatedNode.ID, "reason", reason)
		}
		if urlChanged && p.cfg.OnEndpointChanged != nil {
			p.cfg.OnEndpointChanged(updatedNode)
		}
		if allowIdleMigrate {
			if p.evaluateAndMigrateIdle(ctx, fresh, curNode, reason, false) {
				return true
			}
		}
		return tokenRotated || urlChanged
	}

	bestNode, bestRTT := p.selectFastestNode(ctx, fresh)
	p.logger.Info("🔄 [RelayPool] 当前节点已从池中下线，平滑迁移至新节点", "from", curNode.ID, "to", bestNode.ID, "reason", reason)
	p.setActiveNode(bestNode, bestRTT)
	p.closeAllSessions()
	return true
}

func (p *PoolProvider) refreshOnAuthRejected(ctx context.Context, rejectedNode NodeConfig) bool {
	if p.cfg.RefreshFunc == nil {
		return false
	}
	p.authRefreshMu.Lock()
	defer p.authRefreshMu.Unlock()

	// Another goroutine may have already refreshed the active node while we waited for the lock.
	if cur := p.ActiveNode(); cur.ID != rejectedNode.ID || cur.Endpoint != rejectedNode.Endpoint || cur.Token != rejectedNode.Token {
		return true
	}
	if !p.lastAuthRefresh.IsZero() && time.Since(p.lastAuthRefresh) < p.authRefreshCooldown {
		return false
	}
	p.lastAuthRefresh = time.Now()

	refreshCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	p.logger.Warn("🔑 [RelayPool] 中继节点返回 HTTP 401，立即向调度器刷新节点池与令牌", "node", rejectedNode.ID)
	fresh, err := p.cfg.RefreshFunc(refreshCtx)
	if err != nil || len(fresh) == 0 {
		if err != nil {
			p.logger.Warn("⚠️  [RelayPool] 401 触发令牌刷新失败", "node", rejectedNode.ID, "err", err)
		}
		return false
	}
	return p.applyRefreshedNodes(ctx, fresh, "auth_401_refresh", false)
}

func (p *PoolProvider) refreshLoop(ctx context.Context) {
	ticker := time.NewTicker(p.cfg.RefreshInterval)
	defer ticker.Stop()
	lastRefreshedAt := p.now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if p.dormant.Load() {
				continue
			}
			if p.ecoStandby.Load() && p.now().Sub(lastRefreshedAt) < p.ecoRefreshInterval {
				continue
			}
			fresh, err := p.cfg.RefreshFunc(ctx)
			if err != nil || len(fresh) == 0 {
				continue
			}
			lastRefreshedAt = p.now()
			p.applyRefreshedNodes(ctx, fresh, "pool_refresh", !p.ecoStandby.Load())
		}
	}
}

// reprobeLoop periodically re-evaluates cached pool nodes locally (without hitting Worker)
// and also reacts to sustained congestion signals from healthWatchdogLoop so evening-peak
// degradation triggers idle escape in minutes instead of waiting for the 6h Worker refresh.
func (p *PoolProvider) reprobeLoop(ctx context.Context) {
	ticker := time.NewTicker(p.reprobeInterval)
	defer ticker.Stop()
	var lastDegradedProbe time.Time
	degradedCooldown := defaultDegradedCooldown
	for {
		degraded := false
		reason := "periodic_reprobe"
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-p.degradeCh:
			if !lastDegradedProbe.IsZero() && time.Since(lastDegradedProbe) < degradedCooldown {
				continue
			}
			lastDegradedProbe = time.Now()
			degraded = true
			reason = "runtime_degraded"
		}

		if p.dormant.Load() || (p.ecoStandby.Load() && !degraded) {
			continue
		}

		p.mu.RLock()
		nodesSnap := append([]NodeConfig(nil), p.nodes...)
		curNode := p.activeNode
		p.mu.RUnlock()

		migrated := p.evaluateAndMigrateIdle(ctx, nodesSnap, curNode, reason, degraded)
		if degraded {
			if migrated || p.totalNumStreams() == 0 {
				degradedCooldown = defaultDegradedCooldown
			} else {
				// Active streams prevented mild-congestion migration; retry sooner once congestion worsens or clears to idle.
				degradedCooldown = defaultDegradedBusyCooldown
			}
		}
	}
}

func (p *PoolProvider) pickLiveSession() *yamux.Session {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for s := range p.sessions {
		if !s.IsClosed() {
			return s
		}
	}
	return nil
}

// healthWatchdogLoop pings one live yamux session periodically; 3 consecutive slow/failed
// pings (>= degradedPingThreshold) signal reprobeLoop to escape evening-peak congestion when idle.
func (p *PoolProvider) healthWatchdogLoop(ctx context.Context) {
	ticker := time.NewTicker(p.healthPingInterval)
	defer ticker.Stop()

	consecutiveBad := 0
	var lastNodeID string
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if p.dormant.Load() || p.ecoStandby.Load() {
				consecutiveBad = 0
				continue
			}
			p.mu.RLock()
			nodeCount := len(p.nodes)
			curID := p.activeNode.ID
			p.mu.RUnlock()
			if nodeCount <= 1 {
				consecutiveBad = 0
				continue
			}
			if curID != lastNodeID {
				lastNodeID = curID
				consecutiveBad = 0
			}
			sess := p.pickLiveSession()
			if sess == nil {
				continue
			}
			rtt, err := sess.Ping()
			if ctx.Err() != nil {
				return
			}
			if err != nil || rtt >= p.degradedPingThreshold {
				consecutiveBad++
				if consecutiveBad >= 3 {
					p.logger.Warn("⚠️  [RelayPool] 检测到当前节点持续高延迟/拥堵，触发空闲重选",
						"node", curID, "ping_ms", rtt.Milliseconds(), "err", err)
					consecutiveBad = 0
					select {
					case p.degradeCh <- struct{}{}:
					default:
					}
				}
			} else {
				consecutiveBad = 0
			}
		}
	}
}

func generateEpochGen() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%x", time.Now().UnixNano()&0xffffffff)
}

func appendTunnelSlotQuery(endpoint, gen string, slot int, ecoCapable, ecoMode bool) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	q := u.Query()
	q.Set("gen", gen)
	q.Set("conn", strconv.Itoa(slot))
	if ecoCapable {
		q.Set("eco", "1")
		if ecoMode {
			q.Set("mode", "eco")
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func parseKeepAliveSecHeader(resp *http.Response) int {
	if resp == nil {
		return 0
	}
	raw := strings.TrimSpace(resp.Header.Get(HeaderKeepAliveSec))
	if raw == "" {
		return 0
	}
	sec, err := strconv.Atoi(raw)
	if err != nil || sec < 10 || sec > 300 {
		return 0
	}
	return sec
}

func parsePoolMaxConns(resp *http.Response) int {
	if resp == nil {
		return 1
	}
	raw := strings.TrimSpace(resp.Header.Get(HeaderPoolMaxConns))
	if raw == "" {
		return 1
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 1
	}
	if n > maxConnsPerNode {
		return maxConnsPerNode
	}
	return n
}

func (p *PoolProvider) dialSlot(ctx context.Context, node NodeConfig, gen string, slot int) (*wsNetConn, *yamux.Session, int, error) {
	hdr := http.Header{}
	hdr.Set("Authorization", "Bearer "+node.Token)
	if p.cfg.EnableEcoProtocol {
		hdr.Set("User-Agent", "Multigravity-RelayPool/1.2")
	} else {
		hdr.Set("User-Agent", "Multigravity-RelayPool/1.1")
	}

	ecoMode := p.cfg.EnableEcoProtocol && p.ecoStandby.Load()
	targetEndpoint := appendTunnelSlotQuery(node.Endpoint, gen, slot, p.cfg.EnableEcoProtocol, ecoMode)

	// Try direct connection first (bypassing local dev proxies like Clash/V2Ray so the
	// tunnel follows the physical low-latency route and survives proxy restarts), falling
	// back to env proxy or detected local/system proxy when direct dial fails.
	directDialer := websocket.Dialer{
		Proxy:             nil,
		TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
		HandshakeTimeout:  10 * time.Second,
		ReadBufferSize:    64 << 10,
		WriteBufferSize:   64 << 10,
		WriteBufferPool:   relayClientWSWriteBufferPool,
		EnableCompression: false,
	}
	ws, resp, err := directDialer.DialContext(ctx, targetEndpoint, hdr)
	if err != nil && ctx.Err() == nil && (resp == nil || resp.StatusCode != http.StatusUnauthorized) {
		if proxyURL := resolveRelayFallbackProxy(node.Endpoint); proxyURL != nil {
			if resp != nil {
				_ = resp.Body.Close()
			}
			if p.logger != nil {
				p.logger.Info("🌐 [RelayPool] 直连中继失败，自动回退本地代理重试", "node", node.ID, "slot", slot, "proxy", proxyURL.Redacted())
			}
			proxyDialer := websocket.Dialer{
				Proxy:             http.ProxyURL(proxyURL),
				TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
				HandshakeTimeout:  15 * time.Second,
				ReadBufferSize:    64 << 10,
				WriteBufferSize:   64 << 10,
				WriteBufferPool:   relayClientWSWriteBufferPool,
				EnableCompression: false,
			}
			ws, resp, err = proxyDialer.DialContext(ctx, targetEndpoint, hdr)
		}
	}
	if err != nil {
		safeErr := redactDialErr(err)
		if resp != nil {
			defer resp.Body.Close()
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return nil, nil, 1, &dialHTTPError{
				StatusCode: resp.StatusCode,
				Err:        fmt.Errorf("dial %s:slot%d (HTTP %d): %w (%s)", node.ID, slot, resp.StatusCode, safeErr, strings.TrimSpace(string(body))),
			}
		}
		return nil, nil, 1, fmt.Errorf("dial %s:slot%d: %w", node.ID, slot, safeErr)
	}
	serverMax := parsePoolMaxConns(resp)
	serverKeepAliveSec := parseKeepAliveSecHeader(resp)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	wsOpts := wsConnOptions{
		enableWakeDetect: true,
		onWake: func(gap time.Duration) {
			if p.logger != nil {
				p.logger.Info("⏰ [RelayPool] 检测到主机休眠唤醒，立即探活节点隧道", "node", node.ID, "slot", slot, "sleep_gap", gap.Round(time.Second))
			}
		},
	}
	var ycfg *yamux.Config
	if p.cfg.EnableEcoProtocol && serverKeepAliveSec > 0 {
		pingDur := time.Duration(serverKeepAliveSec) * time.Second
		pongWait := pingDur*2 + 25*time.Second
		if pongWait < 90*time.Second {
			pongWait = 90 * time.Second
		}
		wsOpts.pingInterval = pingDur
		wsOpts.pongWait = pongWait
		ycfg = ecoYamuxConfig()
	} else {
		ycfg = defaultYamuxConfig()
	}
	wsc := newWSNetConnWithOptions(ws, wsOpts)
	sess, err := yamux.Client(wsc, ycfg)
	if err != nil {
		_ = wsc.Close()
		return nil, nil, serverMax, fmt.Errorf("yamux init: %w", err)
	}
	return wsc, sess, serverMax, nil
}

func (p *PoolProvider) serveSession(ctx context.Context, wsc *wsNetConn, sess *yamux.Session) error {
	p.addSession(sess)
	doneCh := make(chan struct{})
	defer func() {
		close(doneCh)
		_ = sess.Close()
		_ = wsc.Close()
		p.removeSession(sess)
	}()

	go func() {
		select {
		case <-ctx.Done():
			_ = sess.Close()
		case <-doneCh:
		}
	}()

	for {
		stream, err := sess.AcceptStream()
		if err != nil {
			if code, reason := wsc.CloseCode(); code == CloseCodeIdleStandby {
				return &idleStandbyError{Reason: reason}
			}
			return err
		}
		if p.cfg.Listener != nil {
			p.cfg.Listener.EnqueueContext(ctx, newChunkedWriteConn(stream, yamuxMaxWriteChunkBytes))
		} else {
			go pipeStreamToTCP(ctx, stream, p.cfg.LocalAddr)
		}
	}
}

// runNodeEpoch establishes slot 0 to probe server multi-connection support (X-Mgy-Relay-Pool-Max).
// When supported (>=2), it runs up to connsPerNode parallel yamux tunnels under a shared epoch so
// individual TCP drops heal silently with zero user-visible downtime and zero Head-of-Line blocking.
func (p *PoolProvider) runNodeEpoch(parentCtx context.Context, node NodeConfig) (bool, error) {
	epochCtx, epochCancel := context.WithCancel(parentCtx)
	p.mu.Lock()
	p.epochCancel = epochCancel
	p.mu.Unlock()
	defer func() {
		epochCancel()
		p.mu.Lock()
		if p.epochCancel != nil {
			p.epochCancel = nil
		}
		p.mu.Unlock()
	}()

	gen := generateEpochGen()
	wsc0, sess0, serverMax, err := p.dialSlot(epochCtx, node, gen, 0)
	if err != nil {
		return false, err
	}

	targetConns := p.connsPerNode
	if serverMax < targetConns {
		targetConns = serverMax
	}
	if targetConns < 1 {
		targetConns = 1
	}

	if targetConns == 1 {
		p.logger.Info("✅ [RelayPool] E2EE 中继隧道就绪", "node", node.ID, "conns", 1, "url", node.URL)
		if p.cfg.OnConnected != nil {
			go p.cfg.OnConnected(node)
		}
		return false, p.serveSession(epochCtx, wsc0, sess0)
	}

	p.logger.Info("✅ [RelayPool] E2EE 并发中继隧道池就绪", "node", node.ID, "conns", targetConns, "url", node.URL)
	if p.cfg.OnConnected != nil {
		go p.cfg.OnConnected(node)
	}

	var (
		allDownFailures atomic.Int32
		outageTriggered atomic.Bool
		lastErrMu       sync.Mutex
		lastErr         error
		slot0Done       = make(chan struct{})
		auxMgrDone      = make(chan struct{})
	)
	recordErr := func(e error) {
		if e == nil {
			return
		}
		lastErrMu.Lock()
		// Preserve server idle-standby sentinel so sibling slot close errors cannot mask Close 4000.
		if _, alreadyStandby := isIdleStandbyErr(lastErr); !alreadyStandby || errors.Is(e, ErrIdleStandby) {
			lastErr = e
		}
		lastErrMu.Unlock()
	}

	runSlot := func(slotCtx context.Context, slot int, initWSC *wsNetConn, initSess *yamux.Session, onDone func()) {
		defer onDone()
		if slot > 0 {
			stagger := time.NewTimer(time.Duration(slot) * 80 * time.Millisecond)
			select {
			case <-slotCtx.Done():
				stagger.Stop()
				return
			case <-stagger.C:
			}
		}

		backoff := 0
		wsc := initWSC
		sess := initSess

		for {
			if slotCtx.Err() != nil {
				return
			}
			if sess == nil {
				// Pick up in-place rotated token/URL for the same active node before re-dialing this slot.
				dialNode := node
				if cur := p.ActiveNode(); cur.ID != "" && cur.ID == node.ID && cur.Endpoint == node.Endpoint {
					dialNode = cur
				}
				var dialErr error
				wsc, sess, _, dialErr = p.dialSlot(slotCtx, dialNode, gen, slot)
				if dialErr != nil {
					if slotCtx.Err() != nil {
						return
					}
					recordErr(dialErr)
					if isAuthRejectedErr(dialErr) && p.cfg.RefreshFunc != nil {
						go p.refreshOnAuthRejected(epochCtx, dialNode)
					}
					backoff++
					if p.activeSessionCount() == 0 {
						if allDownFailures.Add(1) >= 3 {
							outageTriggered.Store(true)
							epochCancel()
							return
						}
					}
					delay := nextClientBackoff(backoff)
					timer := time.NewTimer(delay)
					select {
					case <-slotCtx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
					continue
				}
			}

			// Connected: only reset allDownFailures once the session survives stably (>= 30s)
			// so a broken node that accepts HTTP 101 WS upgrades and drops immediately still triggers failover.
			connectedAt := time.Now()
			stableTimer := time.AfterFunc(30*time.Second, func() {
				if slotCtx.Err() == nil {
					allDownFailures.Store(0)
				}
			})
			serveErr := p.serveSession(slotCtx, wsc, sess)
			stableTimer.Stop()
			wsc = nil
			sess = nil
			if _, isStandby := isIdleStandbyErr(serveErr); isStandby {
				recordErr(serveErr)
				epochCancel()
				return
			}
			if slotCtx.Err() != nil {
				return
			}
			recordErr(serveErr)
			if time.Since(connectedAt) >= 30*time.Second {
				allDownFailures.Store(0)
				backoff = 0
			} else {
				backoff++
				if serveErr != nil && p.activeSessionCount() == 0 {
					if allDownFailures.Add(1) >= 3 {
						outageTriggered.Store(true)
						epochCancel()
						return
					}
				}
			}
			// Brief jitter before reconnecting this slot while sibling slots keep serving traffic
			delay := nextClientBackoff(backoff)
			if delay > 5*time.Second {
				delay = 5 * time.Second
			}
			timer := time.NewTimer(delay)
			select {
			case <-slotCtx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}

	// Single-owner goroutine managing auxiliary slots (1..targetConns-1) for L0 <-> L1 eco downscaling.
	// Keeping all auxWG Add/Wait calls inside this goroutine eliminates WaitGroup reuse races by design.
	go func() {
		defer close(auxMgrDone)
		var (
			auxCancel  context.CancelFunc
			auxRunning bool
			auxWG      sync.WaitGroup
		)
		startAux := func() {
			if auxRunning || epochCtx.Err() != nil {
				return
			}
			auxCtx, cancel := context.WithCancel(epochCtx)
			auxCancel = cancel
			auxRunning = true
			for slot := 1; slot < targetConns; slot++ {
				auxWG.Add(1)
				go runSlot(auxCtx, slot, nil, nil, auxWG.Done)
			}
		}
		stopAux := func() {
			if !auxRunning {
				return
			}
			if auxCancel != nil {
				auxCancel()
				auxCancel = nil
			}
			auxWG.Wait()
			auxRunning = false
		}
		defer stopAux()

		if !p.ecoStandby.Load() {
			startAux()
		}

		var ecoTicker *time.Ticker
		var ecoTickCh <-chan time.Time
		if p.cfg.IdleEcoDelay > 0 {
			checkEvery := p.cfg.IdleEcoDelay / 2
			if checkEvery > time.Minute {
				checkEvery = time.Minute
			}
			if checkEvery < 20*time.Millisecond {
				checkEvery = 20 * time.Millisecond
			}
			ecoTicker = time.NewTicker(checkEvery)
			defer ecoTicker.Stop()
			ecoTickCh = ecoTicker.C
		}

		for {
			select {
			case <-epochCtx.Done():
				return
			case <-slot0Done:
				return
			case <-p.scaleCh:
				if p.ecoStandby.Load() {
					stopAux()
				} else {
					startAux()
				}
			case <-ecoTickCh:
				if p.ecoStandby.Load() || p.cfg.IdleEcoDelay <= 0 {
					continue
				}
				if p.totalNumStreams() > 0 {
					p.lastBizActivityUnix.Store(p.now().UnixNano())
					continue
				}
				lastNs := p.lastBizActivityUnix.Load()
				if lastNs > 0 && p.now().Sub(time.Unix(0, lastNs)) >= p.cfg.IdleEcoDelay {
					if p.ecoStandby.CompareAndSwap(false, true) {
						p.logger.Info("🍃 [RelayPool] 空闲超时，自动切换至 L1 节能单槽模式（仅保留 1 条热连接，0ms 唤醒）",
							"node", node.ID, "idle_delay", p.cfg.IdleEcoDelay)
						stopAux()
					}
				}
			}
		}
	}()

	go runSlot(epochCtx, 0, wsc0, sess0, func() { close(slot0Done) })
	<-slot0Done
	epochCancel()
	<-auxMgrDone

	lastErrMu.Lock()
	retErr := lastErr
	lastErrMu.Unlock()
	return outageTriggered.Load(), retErr
}

func redactDialErr(err error) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		safeURL := ue.URL
		if parsed, parseErr := url.Parse(ue.URL); parseErr == nil {
			parsed.User = nil
			parsed.RawQuery = ""
			parsed.Fragment = ""
			safeURL = parsed.String()
		}
		return &url.Error{
			Op:  ue.Op,
			URL: safeURL,
			Err: redactDialErr(ue.Err),
		}
	}
	return err
}

var relayStreamCopyPool = newRelayBufferPool(32 << 10)

func pipeStreamToTCP(ctx context.Context, stream *yamux.Stream, localAddr string) {
	defer stream.Close()
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	localConn, err := dialer.DialContext(ctx, "tcp", localAddr)
	if err != nil {
		return
	}
	defer localConn.Close()
	stopCancel := context.AfterFunc(ctx, func() {
		_ = localConn.SetDeadline(time.Unix(1, 0))
		_ = localConn.Close()
		_ = stream.SetDeadline(time.Unix(1, 0))
		_ = stream.Close()
	})
	defer stopCancel()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		buf := relayStreamCopyPool.Get()
		defer relayStreamCopyPool.Put(buf)
		_, _ = io.CopyBuffer(localConn, stream, buf)
		if tc, ok := localConn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		buf := relayStreamCopyPool.Get()
		defer relayStreamCopyPool.Put(buf)
		_, _ = io.CopyBuffer(stream, localConn, buf)
		_ = stream.Close()
	}()
	wg.Wait()
}
