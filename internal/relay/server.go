package relay

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"regexp"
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
	TunnelUpgradePath                = "/_mgy_tunnel"
	RelayVersion                     = "1.2.3"
	HeaderPoolMaxConns               = "X-Mgy-Relay-Pool-Max"
	defaultMaxConnsPerTunnel         = 4
	relayWSReadBufferSize            = 16 << 10 // TLS records cap at 16 KiB; avoids 64 KiB idle per-conn bloat
	relayWSWriteBufferSize           = 32 << 10 // pooled via WriteBufferPool so idle conns hold 0 B write buffer
	relayProxyCopyBufferSize         = 32 << 10 // shared across ReverseProxy instances via httputil.BufferPool
	maxIPRateEntries                 = 8192     // hard cap on per-IP register rate table entries
	ipRateSweepInterval              = 15 * time.Second
	defaultSIDStatsSweepInterval     = 10 * time.Minute
	defaultMaxStreamsPerIPPerTunnel  = 32
	largeProxyUploadThreshold        = int64(1 << 20) // 1 MiB threshold for slow-network large upload read deadline
	nonWSProxyReadTimeout            = 60 * time.Second
	nonWSProxyLargeUploadReadTimeout = 240 * time.Second
	nonWSProxyWriteTimeout           = 240 * time.Second
)

// relayBufferPool implements httputil.BufferPool using a sync.Pool of fixed-size byte slices.
type relayBufferPool struct {
	pool sync.Pool
}

func newRelayBufferPool(size int) *relayBufferPool {
	return &relayBufferPool{
		pool: sync.Pool{
			New: func() any {
				b := make([]byte, size)
				return &b
			},
		},
	}
}

func (p *relayBufferPool) Get() []byte {
	return *(p.pool.Get().(*[]byte))
}

func (p *relayBufferPool) Put(b []byte) {
	if b == nil {
		return
	}
	p.pool.Put(&b)
}

// ServerConfig configures the mgy-relay reverse tunnel server.
type ServerConfig struct {
	SigningSecret            string
	ControlHosts             []string      // hosts that serve /healthz and /_mgy_tunnel (e.g. "relay.jiuge.space")
	AllowedSuffixes          []string      // allowed tunnel domain suffixes (e.g. ".jiuge.space")
	ReservedHosts            []string      // domains forbidden from being claimed as user tunnels
	MaxTunnels               int           // global concurrent tunnel ceiling (default 10000)
	MaxStreamsPerTunnel      int           // concurrent HTTP/WS streams per tunnel (default 64)
	MaxStreamsPerIPPerTunnel int           // concurrent HTTP/WS streams per client IP per tunnel (default 32; <0 disables)
	MaxConnsPerTunnel        int           // max parallel yamux connections per gateway domain (default 4)
	TokenMaxAge              time.Duration // 0 = no expiry (tokens are long-lived until rotated)
	TrustedProxyCIDRs        []*net.IPNet  // optional additional proxy/CDN CIDRs trusted to set CF-Connecting-IP
	Logger                   *slog.Logger

	// Per-SID anti-abuse guards (0 = safe default; < 0 = disabled).
	MaxRequestBodyBytes           int64         // per-request HTTP body cap (default 80 MiB; WebSocket exempt)
	PerTunnelRateBytesPerSec      int64         // sustained per-SID bandwidth cap (default 2.5 MB/s = 20 Mbps)
	PerTunnelBurstBytes           int64         // burst allowance per SID (default 16 MiB)
	PerTunnelDailySoftBytes       int64         // rolling 24h bytes triggering automatic soft-throttle (default 2 GiB)
	PerTunnelDailyHardBytes       int64         // rolling 24h bytes triggering hard 429 cutoff (default 10 GiB)
	PerTunnelThrottledBytesPerSec int64         // downgraded bandwidth when soft-throttled (default 256 KiB/s)
	PerIPDailySoftBytes           int64         // rolling 24h bytes aggregated per gateway source IP triggering soft-throttle (default 6 GiB; <0 disables)
	PerIPDailyHardBytes           int64         // rolling 24h bytes aggregated per gateway source IP triggering hard 429 cutoff (default 20 GiB; <0 disables)
	PerTunnelRPS                  float64       // sustained per-SID HTTP request rate limit (default 30 req/s)
	PerTunnelRPSBurst             int           // per-SID request burst allowance (default 60)
	SIDStatsSweepInterval         time.Duration // optional background idle sidStats eviction cadence (default 10m; <0 disables background ticker)
}

var errGatewayOffline = errors.New("gateway_offline")

type tunnelConn struct {
	slotID      string
	gen         string
	session     *yamux.Session
	connectedAt time.Time
	active      atomic.Int64
}

type trackedStreamConn struct {
	net.Conn
	tc        *tunnelConn
	quota     *sidQuotaState
	ipQuota   *ipQuotaState
	closed    chan struct{}
	closeOnce sync.Once

	readDeadlineUnixNano  atomic.Int64
	writeDeadlineUnixNano atomic.Int64

	pendingBytes      atomic.Int64
	lastFlushUnixNano atomic.Int64
}

func deadlineToUnixNano(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func unixNanoToDeadline(ns int64) time.Time {
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
}

func (c *trackedStreamConn) SetDeadline(t time.Time) error {
	ns := deadlineToUnixNano(t)
	c.readDeadlineUnixNano.Store(ns)
	c.writeDeadlineUnixNano.Store(ns)
	return c.Conn.SetDeadline(t)
}

func (c *trackedStreamConn) SetReadDeadline(t time.Time) error {
	c.readDeadlineUnixNano.Store(deadlineToUnixNano(t))
	return c.Conn.SetReadDeadline(t)
}

func (c *trackedStreamConn) SetWriteDeadline(t time.Time) error {
	c.writeDeadlineUnixNano.Store(deadlineToUnixNano(t))
	return c.Conn.SetWriteDeadline(t)
}

func (c *trackedStreamConn) getReadDeadline() time.Time {
	return unixNanoToDeadline(c.readDeadlineUnixNano.Load())
}

func (c *trackedStreamConn) getWriteDeadline() time.Time {
	return unixNanoToDeadline(c.writeDeadlineUnixNano.Load())
}

func (c *trackedStreamConn) paceBytes(total int64, dl time.Time) error {
	rem := total
	for rem > 0 {
		step := rem
		if step > ratePaceChunkSize {
			step = ratePaceChunkSize
		}
		if c.quota != nil {
			if err := c.quota.accountAndPace(step, c.closed, dl); err != nil {
				if c.ipQuota != nil {
					c.ipQuota.accountOnly(step)
				}
				return err
			}
		}
		if c.ipQuota != nil {
			if err := c.ipQuota.accountAndPace(step, c.closed, dl); err != nil {
				return err
			}
		}
		rem -= step
	}
	return nil
}

func (c *trackedStreamConn) effectiveBatchThreshold() int64 {
	thresh := int64(streamAccountBatchBytes)
	if c.quota != nil {
		if t := c.quota.batchThresholdBytes(); t < thresh {
			thresh = t
		}
	}
	if c.ipQuota != nil {
		if t := c.ipQuota.batchThresholdBytes(); t < thresh {
			thresh = t
		}
	}
	if thresh < 1 {
		thresh = 1
	}
	return thresh
}

func (c *trackedStreamConn) isHardCappedFast() bool {
	return (c.quota != nil && c.quota.hardCapped.Load()) ||
		(c.ipQuota != nil && c.ipQuota.hardCapped.Load())
}

// accountStreamBytes batches per-stream accounting updates to avoid taking shared
// SID/IP daily/bandwidth mutexes on every tiny Read/Write chunk, flushing whenever
// accumulated bytes reach >= threshold (16 KiB default) or idle >= 250ms.
func (c *trackedStreamConn) accountStreamBytes(n int64, dl time.Time, force bool) error {
	if c.quota == nil && c.ipQuota == nil {
		return nil
	}
	if n > 0 {
		c.pendingBytes.Add(n)
	}
	if !force {
		pending := c.pendingBytes.Load()
		if pending <= 0 {
			return nil
		}
		if !c.isHardCappedFast() && pending < c.effectiveBatchThreshold() {
			nowNs := time.Now().UnixNano()
			lastNs := c.lastFlushUnixNano.Load()
			if lastNs == 0 {
				c.lastFlushUnixNano.CompareAndSwap(0, nowNs)
				return nil
			}
			if nowNs-lastNs < int64(streamAccountFlushInterval) {
				return nil
			}
		}
	}
	flushed := c.pendingBytes.Swap(0)
	if flushed <= 0 {
		return nil
	}
	c.lastFlushUnixNano.Store(time.Now().UnixNano())
	return c.paceBytes(flushed, dl)
}

func (c *trackedStreamConn) flushPendingAccountingOnly() {
	if c.quota == nil && c.ipQuota == nil {
		return
	}
	if rem := c.pendingBytes.Swap(0); rem > 0 {
		if c.quota != nil {
			c.quota.accountOnly(rem)
		}
		if c.ipQuota != nil {
			c.ipQuota.accountOnly(rem)
		}
	}
}

func (c *trackedStreamConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if c.quota != nil || c.ipQuota != nil {
		if n > 0 {
			if qerr := c.accountStreamBytes(int64(n), c.getReadDeadline(), false); qerr != nil {
				return n, qerr
			}
		}
		if err != nil {
			c.flushPendingAccountingOnly()
		}
	}
	return n, err
}

func (c *trackedStreamConn) Write(p []byte) (int, error) {
	if (c.quota == nil && c.ipQuota == nil) || len(p) == 0 {
		return c.Conn.Write(p)
	}
	dl := c.getWriteDeadline()
	thresh := c.effectiveBatchThreshold()
	// Fast path for small writes (< threshold) when neither SID nor IP is hard-capped:
	// write directly and batch byte accounting until >= threshold or idle flush.
	if int64(len(p)) < thresh && !c.isHardCappedFast() {
		n, err := c.Conn.Write(p)
		if n > 0 {
			if qerr := c.accountStreamBytes(int64(n), dl, err != nil); qerr != nil {
				return n, qerr
			}
		} else if err != nil {
			c.flushPendingAccountingOnly()
		}
		return n, err
	}

	written := 0
	for written < len(p) {
		end := written + ratePaceChunkSize
		if end > len(p) {
			end = len(p)
		}
		chunk := p[written:end]
		if qerr := c.accountStreamBytes(int64(len(chunk)), dl, true); qerr != nil {
			return written, qerr
		}
		n, err := c.Conn.Write(chunk)
		written += n
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

func (c *trackedStreamConn) Close() error {
	c.closeOnce.Do(func() {
		c.flushPendingAccountingOnly()
		close(c.closed)
		c.tc.active.Add(-1)
	})
	return c.Conn.Close()
}

type tunnelGroup struct {
	domain       string
	shortID      string
	ownerHash    string
	sem          chan struct{}
	quota        *sidQuotaState
	ipQuota      atomic.Pointer[ipQuotaState]
	proxy        *httputil.ReverseProxy
	maxStreamsIP int

	ipSemMu   sync.Mutex
	ipStreams map[string]int

	mu    sync.RWMutex
	conns []*tunnelConn
	rr    atomic.Uint64
}

func (g *tunnelGroup) acquireIPSlot(ipKey string) bool {
	if g.maxStreamsIP <= 0 {
		return true
	}
	g.ipSemMu.Lock()
	defer g.ipSemMu.Unlock()
	if g.ipStreams == nil {
		g.ipStreams = make(map[string]int)
	}
	if g.ipStreams[ipKey] >= g.maxStreamsIP {
		return false
	}
	g.ipStreams[ipKey]++
	return true
}

func (g *tunnelGroup) releaseIPSlot(ipKey string) {
	if g.maxStreamsIP <= 0 {
		return
	}
	g.ipSemMu.Lock()
	defer g.ipSemMu.Unlock()
	if cur := g.ipStreams[ipKey]; cur <= 1 {
		delete(g.ipStreams, ipKey)
	} else {
		g.ipStreams[ipKey] = cur - 1
	}
}

func (g *tunnelGroup) hasLiveConn() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	for _, c := range g.conns {
		if !c.session.IsClosed() {
			return true
		}
	}
	return false
}

// openStream selects live yamux connections in least-loaded order (rotating ties across slots)
// and falls back across sibling slots automatically if a slot dies right before OpenStream.
func (g *tunnelGroup) openStream(ctx context.Context) (net.Conn, error) {
	type candidate struct {
		tc   *tunnelConn
		load int64
		ord  int
	}

	g.mu.RLock()
	n := len(g.conns)
	if n == 0 {
		g.mu.RUnlock()
		return nil, errGatewayOffline
	}
	start := int(g.rr.Add(1) % uint64(n))
	cands := make([]candidate, 0, n)
	for i := 0; i < n; i++ {
		c := g.conns[(start+i)%n]
		if c.session.IsClosed() {
			continue
		}
		cands = append(cands, candidate{
			tc:   c,
			load: c.active.Load() + int64(c.session.NumStreams()),
			ord:  i,
		})
	}
	g.mu.RUnlock()

	if len(cands) == 0 {
		return nil, errGatewayOffline
	}
	if len(cands) > 1 {
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].load != cands[j].load {
				return cands[i].load < cands[j].load
			}
			return cands[i].ord < cands[j].ord
		})
	}

	var lastErr error
	for _, cand := range cands {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		stream, err := cand.tc.session.OpenStream()
		if err == nil {
			cand.tc.active.Add(1)
			return &trackedStreamConn{
				Conn:    stream,
				tc:      cand.tc,
				quota:   g.quota,
				ipQuota: g.ipQuota.Load(),
				closed:  make(chan struct{}),
			}, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errGatewayOffline
}

// Server terminates inbound gateway WSS tunnels and routes public HTTPS/WSS traffic
// by Host header to the corresponding gateway's multiplexed yamux session pool.
// Strict zero-logging: request paths, headers, tokens, and bodies are never logged.
// defaultRelayCloudflareCIDRs lists Cloudflare's published edge proxy IPv4/IPv6 ranges so
// CF-Connecting-IP + CF-Ray are trusted only when the TCP peer is actually Cloudflare or listed
// in ServerConfig.TrustedProxyCIDRs (never implicit loopback/private reverse proxies).
var defaultRelayCloudflareCIDRs = mustParseRelayCIDRs([]string{
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
})

func mustParseRelayCIDRs(raws []string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(raws))
	for _, r := range raws {
		_, n, err := net.ParseCIDR(r)
		if err == nil && n != nil {
			out = append(out, n)
		}
	}
	return out
}

type Server struct {
	cfg               ServerConfig
	logger            *slog.Logger
	startedAt         time.Time
	controlHosts      map[string]bool
	reservedHosts     map[string]bool
	suffixes          []string
	trustedProxyCIDRs []*net.IPNet
	upgrader          websocket.Upgrader
	proxyBufPool      *relayBufferPool

	mu            sync.RWMutex
	tunnels       map[string]*tunnelGroup // domain -> active tunnel group (1..N yamux conns)
	activeStreams atomic.Int64
	totalStreams  atomic.Int64

	healthzMu       sync.Mutex
	healthzCachedAt time.Time
	healthzCachedGen uint64
	healthzBody     []byte
	healthzGen      atomic.Uint64

	rateMu        sync.Mutex
	ipRates       map[string]*ipBucket
	lastRateSweep time.Time

	quotaCfg         sidQuotaConfig
	sidStatsMu       sync.Mutex
	sidStats         map[string]*sidQuotaState
	lastSIDSweep     time.Time
	sidSweepInterval time.Duration

	ipQuotaCfg  ipQuotaConfig
	ipStatsMu   sync.Mutex
	ipStats     map[string]*ipQuotaState
	lastIPSweep time.Time

	closeOnce sync.Once
	stopCh    chan struct{}
	closed    bool
}

type relayResponseControllerKey struct{}

type relayDeadlineState struct {
	rc       *http.ResponseController
	upgraded atomic.Bool
}

const (
	relayControlTimeout     = 15 * time.Second
	relayDrainTimeout       = 5 * time.Second
	relayHealthzCacheWindow = 2 * time.Second
)

const maxSIDQuotaEntries = 8192

type ipBucket struct {
	windowStart time.Time
	lastSeen    time.Time
	count       int
}

// NewServer constructs a new mgy-relay HTTP/WebSocket handler.
func NewServer(cfg ServerConfig) (*Server, error) {
	if strings.TrimSpace(cfg.SigningSecret) == "" {
		return nil, fmt.Errorf("SigningSecret is required")
	}
	if cfg.MaxTunnels <= 0 {
		cfg.MaxTunnels = 10000
	}
	if cfg.MaxStreamsPerTunnel <= 0 {
		cfg.MaxStreamsPerTunnel = 64
	}
	if cfg.MaxStreamsPerIPPerTunnel == 0 {
		if cfg.MaxStreamsPerTunnel < defaultMaxStreamsPerIPPerTunnel {
			cfg.MaxStreamsPerIPPerTunnel = cfg.MaxStreamsPerTunnel
		} else {
			cfg.MaxStreamsPerIPPerTunnel = defaultMaxStreamsPerIPPerTunnel
		}
	}
	if cfg.MaxConnsPerTunnel <= 0 {
		cfg.MaxConnsPerTunnel = defaultMaxConnsPerTunnel
	}
	if cfg.MaxConnsPerTunnel > 8 {
		cfg.MaxConnsPerTunnel = 8
	}
	if cfg.MaxRequestBodyBytes == 0 {
		cfg.MaxRequestBodyBytes = defaultMaxRequestBodyBytes
	}
	if cfg.PerTunnelRateBytesPerSec == 0 {
		cfg.PerTunnelRateBytesPerSec = defaultPerTunnelRateBytesPerSec
	}
	if cfg.PerTunnelBurstBytes == 0 {
		cfg.PerTunnelBurstBytes = defaultPerTunnelBurstBytes
	}
	if cfg.PerTunnelDailySoftBytes == 0 {
		cfg.PerTunnelDailySoftBytes = defaultPerTunnelDailySoftBytes
	}
	if cfg.PerTunnelDailyHardBytes == 0 {
		cfg.PerTunnelDailyHardBytes = defaultPerTunnelDailyHardBytes
	}
	if cfg.PerTunnelThrottledBytesPerSec == 0 {
		cfg.PerTunnelThrottledBytesPerSec = defaultPerTunnelThrottledBytesPerSec
	}
	if cfg.PerIPDailySoftBytes == 0 {
		cfg.PerIPDailySoftBytes = defaultPerIPDailySoftBytes
	}
	if cfg.PerIPDailyHardBytes == 0 {
		cfg.PerIPDailyHardBytes = defaultPerIPDailyHardBytes
	}
	if cfg.PerTunnelRPS == 0 {
		cfg.PerTunnelRPS = defaultPerTunnelRPS
	}
	if cfg.PerTunnelRPS > 0 && cfg.PerTunnelRPSBurst == 0 {
		if cfg.PerTunnelRPS == defaultPerTunnelRPS {
			cfg.PerTunnelRPSBurst = defaultPerTunnelRPSBurst
		} else {
			cfg.PerTunnelRPSBurst = int(math.Ceil(cfg.PerTunnelRPS * 2))
			if cfg.PerTunnelRPSBurst < 1 {
				cfg.PerTunnelRPSBurst = 1
			}
		}
	}
	throttledBurst := cfg.PerTunnelThrottledBytesPerSec
	if throttledBurst > 0 {
		if throttledBurst < 4<<10 {
			throttledBurst = 4 << 10
		}
		if cfg.PerTunnelBurstBytes > 0 && throttledBurst > cfg.PerTunnelBurstBytes {
			throttledBurst = cfg.PerTunnelBurstBytes
		}
	}
	quotaCfg := sidQuotaConfig{
		normalRate:     cfg.PerTunnelRateBytesPerSec,
		normalBurst:    cfg.PerTunnelBurstBytes,
		dailySoftBytes: cfg.PerTunnelDailySoftBytes,
		dailyHardBytes: cfg.PerTunnelDailyHardBytes,
		throttledRate:  cfg.PerTunnelThrottledBytesPerSec,
		throttledBurst: throttledBurst,
		rps:            cfg.PerTunnelRPS,
		rpsBurst:       cfg.PerTunnelRPSBurst,
	}
	ipQuotaCfg := ipQuotaConfig{
		dailySoftBytes: cfg.PerIPDailySoftBytes,
		dailyHardBytes: cfg.PerIPDailyHardBytes,
		throttledRate:  cfg.PerTunnelThrottledBytesPerSec,
		throttledBurst: throttledBurst,
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	ctrl := make(map[string]bool, len(cfg.ControlHosts))
	for _, h := range cfg.ControlHosts {
		h = normalizeHost(h)
		if h != "" {
			ctrl[h] = true
		}
	}

	var suffixes []string
	usesOfficialSpace := false
	usesOfficialApp := false
	for _, s := range cfg.AllowedSuffixes {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		if !strings.HasPrefix(s, ".") {
			s = "." + s
		}
		if s == ".jiuge.space" || strings.HasSuffix(s, ".jiuge.space") {
			usesOfficialSpace = true
		}
		if s == ".multigravity.app" || strings.HasSuffix(s, ".multigravity.app") {
			usesOfficialApp = true
		}
		suffixes = append(suffixes, s)
	}
	for h := range ctrl {
		if h == "jiuge.space" || strings.HasSuffix(h, ".jiuge.space") {
			usesOfficialSpace = true
		}
		if h == "multigravity.app" || strings.HasSuffix(h, ".multigravity.app") {
			usesOfficialApp = true
		}
	}

	reserved := make(map[string]bool)
	if usesOfficialSpace {
		for _, official := range []string{
			"jiuge.space",
			"www.jiuge.space",
			"mgy.jiuge.space",
			"dispatcher.jiuge.space",
			"push.jiuge.space",
			"relay.jiuge.space",
			"hal9000.jiuge.space",
		} {
			reserved[official] = true
		}
	}
	if usesOfficialApp {
		for _, official := range []string{
			"multigravity.app",
			"www.multigravity.app",
			"dispatcher.multigravity.app",
			"push.multigravity.app",
			"relay.multigravity.app",
		} {
			reserved[official] = true
		}
	}
	for h := range ctrl {
		reserved[h] = true
	}
	for _, h := range cfg.ReservedHosts {
		h = normalizeHost(h)
		if h != "" {
			reserved[h] = true
		}
	}

	sidSweepInterval := cfg.SIDStatsSweepInterval
	if sidSweepInterval == 0 {
		sidSweepInterval = defaultSIDStatsSweepInterval
	}

	srv := &Server{
		cfg:               cfg,
		logger:            logger,
		startedAt:         time.Now(),
		controlHosts:      ctrl,
		reservedHosts:     reserved,
		suffixes:          suffixes,
		trustedProxyCIDRs: append(append([]*net.IPNet(nil), defaultRelayCloudflareCIDRs...), cfg.TrustedProxyCIDRs...),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  relayWSReadBufferSize,
			WriteBufferSize: relayWSWriteBufferSize,
			WriteBufferPool: &sync.Pool{},
			CheckOrigin: func(r *http.Request) bool {
				// Tunnel ingress is authenticated by Bearer HMAC token, never cookies.
				return true
			},
		},
		proxyBufPool:     newRelayBufferPool(relayProxyCopyBufferSize),
		tunnels:          make(map[string]*tunnelGroup),
		ipRates:          make(map[string]*ipBucket),
		quotaCfg:         quotaCfg,
		sidStats:         make(map[string]*sidQuotaState),
		sidSweepInterval: sidSweepInterval,
		ipQuotaCfg:       ipQuotaCfg,
		ipStats:          make(map[string]*ipQuotaState),
		stopCh:           make(chan struct{}),
	}
	if sidSweepInterval > 0 {
		go srv.runSIDStatsSweeper(sidSweepInterval)
	}
	return srv, nil
}

// ActiveTunnels returns the number of currently connected gateways.
func (s *Server) ActiveTunnels() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.tunnels)
}

// ActiveConns returns the total number of live yamux connections across all gateways.
func (s *Server) ActiveConns() int {
	s.mu.RLock()
	groups := make([]*tunnelGroup, 0, len(s.tunnels))
	for _, g := range s.tunnels {
		groups = append(groups, g)
	}
	s.mu.RUnlock()

	total := 0
	for _, g := range groups {
		g.mu.RLock()
		for _, c := range g.conns {
			if !c.session.IsClosed() {
				total++
			}
		}
		g.mu.RUnlock()
	}
	return total
}

// Close terminates all active gateway sessions gracefully.
func (s *Server) Close() {
	s.closeOnce.Do(func() {
		if s.stopCh != nil {
			close(s.stopCh)
		}
	})
	s.mu.Lock()
	s.closed = true
	groups := make([]*tunnelGroup, 0, len(s.tunnels))
	for _, g := range s.tunnels {
		groups = append(groups, g)
	}
	s.tunnels = make(map[string]*tunnelGroup)
	s.mu.Unlock()

	for _, g := range groups {
		g.mu.Lock()
		conns := append([]*tunnelConn(nil), g.conns...)
		g.conns = nil
		g.mu.Unlock()
		for _, c := range conns {
			_ = c.session.Close()
		}
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	ds := &relayDeadlineState{rc: rc}
	hasBody := r.Body != nil && r.Body != http.NoBody
	now := time.Now()
	// Bound all control, auth-error, and early-return paths so unauthenticated HTTP/1.1 callers
	// withholding body bytes cannot pin net/http finishRequest() draining up to 256 KiB forever.
	if hasBody {
		_ = rc.SetReadDeadline(now.Add(relayControlTimeout))
	}
	_ = rc.SetWriteDeadline(now.Add(relayControlTimeout))
	defer func() {
		if ds.upgraded.Load() {
			return
		}
		if hasBody {
			_ = rc.SetReadDeadline(time.Now().Add(relayDrainTimeout))
		} else {
			_ = rc.SetReadDeadline(time.Time{})
		}
		_ = rc.SetWriteDeadline(time.Now().Add(relayDrainTimeout))
	}()
	r = r.WithContext(context.WithValue(r.Context(), relayResponseControllerKey{}, ds))

	host := normalizeHost(r.Host)

	// 1. Gateway reverse-tunnel registration endpoint
	if r.URL.Path == TunnelUpgradePath && (s.isControlHostOrIP(host) || len(s.controlHosts) == 0) {
		s.handleTunnelConnect(w, r)
		return
	}

	// 2. Relay server health check (only on control hosts, loopback, or raw IP — NEVER hijack user tunnel /healthz!)
	if (r.URL.Path == "/healthz" || r.URL.Path == "/") && s.isControlHostOrIP(host) {
		s.handleHealthz(w, r)
		return
	}

	// 3. Forward public traffic to the registered gateway session for this Host
	s.handlePublicProxy(w, r, host)
}

func (s *Server) isControlHost(host string) bool {
	return s.controlHosts[host]
}

func (s *Server) isControlHostOrIP(host string) bool {
	if s.controlHosts[host] || host == "" || host == "localhost" {
		return true
	}
	return net.ParseIP(host) != nil
}

func (s *Server) isDomainAllowed(domain string) bool {
	if s.reservedHosts[domain] {
		return false
	}
	if len(s.suffixes) == 0 {
		return true
	}
	for _, suf := range s.suffixes {
		if strings.HasSuffix(domain, suf) && len(domain) > len(suf) {
			return true
		}
	}
	return false
}

// normalizeRateLimitIP canonicalizes IPv4/IPv6 client addresses and groups IPv6 clients
// by /64 prefix so a single IPv6 allocation cannot multiply rate-limit buckets.
func normalizeRateLimitIP(raw string) string {
	s := strings.TrimSpace(strings.Trim(raw, "[]"))
	if s == "" {
		return ""
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		addr = addr.Unmap()
		if addr.Is6() {
			return netip.PrefixFrom(addr, 64).Masked().String()
		}
		return addr.String()
	}
	return s
}

func hasValidTokenFormat(token string) bool {
	if !strings.HasPrefix(token, tokenPrefix+".") || len(token) > 4096 {
		return false
	}
	parts := strings.Split(token, ".")
	return len(parts) == 3 && parts[0] == tokenPrefix && len(parts[1]) > 0 && len(parts[2]) > 0
}

func (s *Server) allowRegisterIP(ip string) bool {
	key := normalizeRateLimitIP(ip)
	now := time.Now()
	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	if b, ok := s.ipRates[key]; ok {
		b.lastSeen = now
		if now.Sub(b.windowStart) > time.Minute {
			b.windowStart = now
			b.count = 1
			return true
		}
		b.count++
		return b.count <= 30
	}

	if len(s.ipRates) > 4096 && now.Sub(s.lastRateSweep) >= ipRateSweepInterval {
		s.lastRateSweep = now
		for k, b := range s.ipRates {
			if now.Sub(b.windowStart) > time.Minute {
				delete(s.ipRates, k)
			}
		}
	}

	// SEC: Force-sweep expired entries BEFORE rejecting or evicting when at cap,
	// and if still at cap evict oldest entries so spoofed floods cannot globally lock out new gateways.
	if len(s.ipRates) >= maxIPRateEntries {
		s.lastRateSweep = now
		for k, b := range s.ipRates {
			if now.Sub(b.windowStart) > time.Minute {
				delete(s.ipRates, k)
			}
		}
	}

	if len(s.ipRates) >= maxIPRateEntries {
		type ipEntry struct {
			k  string
			ts time.Time
		}
		entries := make([]ipEntry, 0, len(s.ipRates))
		for k, b := range s.ipRates {
			ts := b.lastSeen
			if ts.IsZero() {
				ts = b.windowStart
			}
			entries = append(entries, ipEntry{k: k, ts: ts})
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].ts.Before(entries[j].ts)
		})
		evictN := len(s.ipRates) - maxIPRateEntries + 64
		if evictN > len(entries) {
			evictN = len(entries)
		}
		for i := 0; i < evictN; i++ {
			delete(s.ipRates, entries[i].k)
		}
	}

	s.ipRates[key] = &ipBucket{windowStart: now, lastSeen: now, count: 1}
	return true
}

// LegacyCFTunnels returns the number of active tunnels registered on legacy orange-cloud fallback domains.
func (s *Server) LegacyCFTunnels() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for domain := range s.tunnels {
		if isLegacyCFTunnelDomain(domain) {
			n++
		}
	}
	return n
}

func (s *Server) runSIDStatsSweeper(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			s.sweepIdleSIDStats(now)
		}
	}
}

func (s *Server) sweepIdleSIDStatsLocked(now time.Time) int {
	s.lastSIDSweep = now
	evicted := 0
	evictSec := int64(sidQuotaIdleEvictWindow.Seconds())
	for key, st := range s.sidStats {
		if now.Unix()-st.lastActiveUnix.Load() <= evictSec {
			continue
		}
		if st.daily.sum(now) == 0 {
			delete(s.sidStats, key)
			evicted++
		}
	}
	return evicted
}

// sweepIdleSIDStats evicts disconnected/idle SID and IP quota entries independently of /healthz scraping.
func (s *Server) sweepIdleSIDStats(now time.Time) int {
	s.sidStatsMu.Lock()
	evicted := s.sweepIdleSIDStatsLocked(now)
	s.sidStatsMu.Unlock()

	s.ipStatsMu.Lock()
	evicted += s.sweepIdleIPStatsLocked(now)
	s.ipStatsMu.Unlock()
	return evicted
}

func (s *Server) sweepIdleIPStatsLocked(now time.Time) int {
	s.lastIPSweep = now
	evicted := 0
	evictSec := int64(sidQuotaIdleEvictWindow.Seconds())
	for key, st := range s.ipStats {
		if now.Unix()-st.lastActiveUnix.Load() <= evictSec {
			continue
		}
		if st.daily.sum(now) == 0 {
			delete(s.ipStats, key)
			evicted++
		}
	}
	return evicted
}

func (s *Server) getOrCreateIPQuota(rawIP string) *ipQuotaState {
	if s.ipQuotaCfg.dailySoftBytes <= 0 && s.ipQuotaCfg.dailyHardBytes <= 0 {
		return nil
	}
	ipKey := normalizeRateLimitIP(rawIP)
	if ipKey == "" {
		return nil
	}
	now := time.Now()
	s.ipStatsMu.Lock()
	defer s.ipStatsMu.Unlock()
	if st, ok := s.ipStats[ipKey]; ok {
		st.lastActiveUnix.Store(now.Unix())
		return st
	}
	if len(s.ipStats) >= maxIPQuotaEntries {
		s.sweepIdleIPStatsLocked(now)
		// If still at hard cap after idle eviction, evict the oldest inactive zero/low entry.
		if len(s.ipStats) >= maxIPQuotaEntries {
			var oldestKey string
			var oldestUnix int64
			for k, v := range s.ipStats {
				u := v.lastActiveUnix.Load()
				if oldestKey == "" || u < oldestUnix {
					oldestKey = k
					oldestUnix = u
				}
			}
			if oldestKey != "" {
				delete(s.ipStats, oldestKey)
			}
		}
	}
	st := newIPQuotaState(ipKey, s.ipQuotaCfg, s.logger, now)
	s.ipStats[ipKey] = st
	return st
}

func (s *Server) getOrCreateSIDQuota(key, sid string) *sidQuotaState {
	now := time.Now()
	s.sidStatsMu.Lock()
	defer s.sidStatsMu.Unlock()
	if st, ok := s.sidStats[key]; ok {
		st.lastActiveUnix.Store(now.Unix())
		return st
	}
	if len(s.sidStats) >= maxSIDQuotaEntries {
		s.sweepIdleSIDStatsLocked(now)
		if len(s.sidStats) >= maxSIDQuotaEntries {
			var oldestKey string
			var oldestUnix int64
			for k, v := range s.sidStats {
				u := v.lastActiveUnix.Load()
				if oldestKey == "" || u < oldestUnix {
					oldestKey = k
					oldestUnix = u
				}
			}
			if oldestKey != "" {
				delete(s.sidStats, oldestKey)
			}
		}
	} else if len(s.sidStats) > 4096 && now.Sub(s.lastSIDSweep) >= defaultSIDStatsSweepInterval {
		s.sweepIdleSIDStatsLocked(now)
	}
	st := newSIDQuotaState(sid, s.quotaCfg, s.logger, now)
	s.sidStats[key] = st
	return st
}

type relayQuotaSnapshot struct {
	throttledTunnels       int
	topTunnelMB            float64
	activeThrottledTunnels int
	activeTopTunnelMB      float64
	throttledIPs           int
	activeThrottledIPs     int
	topIPMB                float64
}

func (s *Server) quotaMetrics(now time.Time) relayQuotaSnapshot {
	// Snapshot live tunnel quota pointers without holding s.mu while iterating stats maps.
	activeSIDs := make(map[*sidQuotaState]*ipQuotaState)
	activeIPs := make(map[*ipQuotaState]struct{})
	s.mu.RLock()
	for _, g := range s.tunnels {
		if g == nil || !g.hasLiveConn() {
			continue
		}
		ipq := g.ipQuota.Load()
		if g.quota != nil {
			activeSIDs[g.quota] = ipq
		}
		if ipq != nil {
			activeIPs[ipq] = struct{}{}
		}
	}
	s.mu.RUnlock()

	var snap relayQuotaSnapshot
	var maxBytes int64
	var activeMaxBytes int64

	s.sidStatsMu.Lock()
	for key, st := range s.sidStats {
		isThrottled, sum := st.isSoftThrottled(now)
		if isThrottled {
			snap.throttledTunnels++
		}
		if sum > maxBytes {
			maxBytes = sum
		}
		if ipq, isLive := activeSIDs[st]; isLive {
			if sum > activeMaxBytes {
				activeMaxBytes = sum
			}
			ipThrottled := false
			if ipq != nil {
				ipThrottled, _ = ipq.isSoftThrottled(now)
			}
			if isThrottled || ipThrottled {
				snap.activeThrottledTunnels++
			}
		}
		if sum == 0 && now.Unix()-st.lastActiveUnix.Load() > int64(sidQuotaIdleEvictWindow.Seconds()) {
			delete(s.sidStats, key)
		}
	}
	s.lastSIDSweep = now
	s.sidStatsMu.Unlock()

	var maxIPBytes int64
	s.ipStatsMu.Lock()
	for key, st := range s.ipStats {
		isThrottled, sum := st.isSoftThrottled(now)
		if isThrottled {
			snap.throttledIPs++
			if _, isLive := activeIPs[st]; isLive {
				snap.activeThrottledIPs++
			}
		}
		if sum > maxIPBytes {
			maxIPBytes = sum
		}
		if sum == 0 && now.Unix()-st.lastActiveUnix.Load() > int64(sidQuotaIdleEvictWindow.Seconds()) {
			delete(s.ipStats, key)
		}
	}
	s.lastIPSweep = now
	s.ipStatsMu.Unlock()

	if maxBytes > 0 {
		snap.topTunnelMB = round1(float64(maxBytes) / (1024 * 1024))
	}
	if activeMaxBytes > 0 {
		snap.activeTopTunnelMB = round1(float64(activeMaxBytes) / (1024 * 1024))
	}
	if maxIPBytes > 0 {
		snap.topIPMB = round1(float64(maxIPBytes) / (1024 * 1024))
	}
	return snap
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	now := time.Now()
	curGen := s.healthzGen.Load()
	s.healthzMu.Lock()
	if len(s.healthzBody) > 0 && s.healthzCachedGen == curGen && now.Sub(s.healthzCachedAt) < relayHealthzCacheWindow {
		cached := s.healthzBody
		s.healthzMu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}
	s.healthzMu.Unlock()

	qm := s.quotaMetrics(now)
	payload := map[string]any{
		"status":                         "ok",
		"service":                        "mgy-relay",
		"version":                        RelayVersion,
		"active_tunnels":                 s.ActiveTunnels(),
		"active_conns":                   s.ActiveConns(),
		"active_streams":                 s.activeStreams.Load(),
		"total_streams":                  s.totalStreams.Load(),
		"uptime_sec":                     int64(time.Since(s.startedAt).Seconds()),
		"throttled_tunnels":              qm.throttledTunnels,
		"top_tunnel_bytes_24h_mb":        qm.topTunnelMB,
		"active_throttled_tunnels":       qm.activeThrottledTunnels,
		"active_top_tunnel_bytes_24h_mb": qm.activeTopTunnelMB,
		"throttled_ips":                  qm.throttledIPs,
		"active_throttled_ips":           qm.activeThrottledIPs,
		"top_ip_bytes_24h_mb":            qm.topIPMB,
		"legacy_cf_tunnels":              s.LegacyCFTunnels(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		writeRelayJSON(w, http.StatusOK, payload)
		return
	}
	s.healthzMu.Lock()
	if s.healthzGen.Load() == curGen {
		s.healthzBody = raw
		s.healthzCachedAt = time.Now()
		s.healthzCachedGen = curGen
	}
	s.healthzMu.Unlock()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleTunnelConnect(w http.ResponseWriter, r *http.Request) {
	// Reject requests missing a syntactically valid `Bearer mgyr1.*` token BEFORE touching ipRates
	// so unauthenticated scanner traffic cannot churn the registration rate-limit table.
	token := extractBearerToken(r)
	if token == "" {
		writeRelayJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing_token"})
		return
	}
	if !hasValidTokenFormat(token) {
		writeRelayJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
		return
	}

	clientIP := s.extractClientIP(r)
	if !s.allowRegisterIP(clientIP) {
		writeRelayJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate_limited"})
		return
	}

	claims, err := VerifyToken(s.cfg.SigningSecret, token, time.Now(), s.cfg.TokenMaxAge)
	if err != nil {
		writeRelayJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
		return
	}

	if !s.isDomainAllowed(claims.Domain) {
		writeRelayJSON(w, http.StatusForbidden, map[string]string{"error": "domain_not_allowed"})
		return
	}

	// Verify capacity and owner binding BEFORE upgrading to WebSocket
	s.mu.RLock()
	existing := s.tunnels[claims.Domain]
	curCount := len(s.tunnels)
	s.mu.RUnlock()

	if existing != nil {
		if subtle.ConstantTimeCompare([]byte(existing.ownerHash), []byte(claims.OwnerHash)) != 1 {
			writeRelayJSON(w, http.StatusForbidden, map[string]string{"error": "domain_owner_mismatch"})
			return
		}
	} else if curCount >= s.cfg.MaxTunnels {
		writeRelayJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "relay_capacity_full"})
		return
	}

	slotID := strings.TrimSpace(r.URL.Query().Get("conn"))
	if len(slotID) > 16 {
		slotID = slotID[:16]
	}
	gen := strings.TrimSpace(r.URL.Query().Get("gen"))
	if len(gen) > 32 {
		gen = gen[:32]
	}

	respHeader := http.Header{
		HeaderPoolMaxConns: []string{strconv.Itoa(s.cfg.MaxConnsPerTunnel)},
	}
	ws, err := s.upgrader.Upgrade(w, r, respHeader)
	if err != nil {
		return
	}
	if ds, ok := r.Context().Value(relayResponseControllerKey{}).(*relayDeadlineState); ok && ds != nil {
		ds.upgraded.Store(true)
	}

	wsc := newWSNetConn(ws)
	ycfg := defaultYamuxConfig()
	sess, err := yamux.Server(wsc, ycfg)
	if err != nil {
		_ = wsc.Close()
		return
	}

	tc := &tunnelConn{
		slotID:      slotID,
		gen:         gen,
		session:     sess,
		connectedAt: time.Now(),
	}

	// Pre-fetch SID and IP quota buckets OUTSIDE s.mu.Lock() so quota map sweeps never stall
	// concurrent handlePublicProxy RLock readers.
	quotaKey := claims.ShortID
	if quotaKey == "" {
		quotaKey = claims.Domain
	}
	sidQuota := s.getOrCreateSIDQuota(quotaKey, claims.ShortID)
	ipQuota := s.getOrCreateIPQuota(clientIP)

	// Register atomically into the domain's tunnelGroup.
	// - Legacy clients (no ?conn= slot) replace all existing connections (1:1 backwards-compatible).
	// - Multi-connection pool clients (?conn=0..N&gen=...) coexist up to MaxConnsPerTunnel,
	//   evicting same-slot reconnects and previous process generations automatically.
	var toClose []*tunnelConn
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		_ = sess.Close()
		return
	}
	g := s.tunnels[claims.Domain]
	if g != nil && subtle.ConstantTimeCompare([]byte(g.ownerHash), []byte(claims.OwnerHash)) != 1 {
		s.mu.Unlock()
		_ = sess.Close()
		return
	}
	if g == nil {
		if len(s.tunnels) >= s.cfg.MaxTunnels {
			s.mu.Unlock()
			_ = sess.Close()
			return
		}
		g = s.newTunnelGroupWithQuota(claims, sidQuota)
		s.tunnels[claims.Domain] = g
	}
	g.ipQuota.Store(ipQuota)
	g.mu.Lock()
	if slotID == "" {
		toClose = append(toClose, g.conns...)
		g.conns = []*tunnelConn{tc}
	} else {
		kept := make([]*tunnelConn, 0, len(g.conns)+1)
		for _, prev := range g.conns {
			superseded := prev.session.IsClosed() ||
				prev.slotID == "" ||
				prev.slotID == slotID ||
				(gen != "" && prev.gen != "" && prev.gen != gen)
			if superseded {
				toClose = append(toClose, prev)
			} else {
				kept = append(kept, prev)
			}
		}
		kept = append(kept, tc)
		for len(kept) > s.cfg.MaxConnsPerTunnel {
			toClose = append(toClose, kept[0])
			kept = kept[1:]
		}
		g.conns = kept
	}
	groupConns := len(g.conns)
	g.mu.Unlock()
	total := len(s.tunnels)
	s.mu.Unlock()
	s.healthzGen.Add(1)

	for _, prev := range toClose {
		_ = prev.session.Close()
	}

	s.logger.Info("tunnel connected", "sid", claims.ShortID, "region", claims.Region, "slot", slotID, "conns", groupConns, "active_tunnels", total)

	// Block until this yamux session closes, then remove only this connection from its group
	<-sess.CloseChan()
	_ = wsc.Close()

	s.mu.Lock()
	remainingConns := 0
	if curGroup := s.tunnels[claims.Domain]; curGroup == g {
		g.mu.Lock()
		filtered := g.conns[:0]
		for _, c := range g.conns {
			if c != tc {
				filtered = append(filtered, c)
			}
		}
		clear(g.conns[len(filtered):])
		g.conns = filtered
		remainingConns = len(g.conns)
		g.mu.Unlock()
		if remainingConns == 0 {
			delete(s.tunnels, claims.Domain)
		}
	}
	remainingTunnels := len(s.tunnels)
	s.mu.Unlock()
	s.healthzGen.Add(1)

	s.logger.Info("tunnel disconnected", "sid", claims.ShortID, "slot", slotID, "conns", remainingConns, "active_tunnels", remainingTunnels)
}

func (s *Server) newTunnelGroup(claims *TokenClaims) *tunnelGroup {
	quotaKey := claims.ShortID
	if quotaKey == "" {
		quotaKey = claims.Domain
	}
	return s.newTunnelGroupWithQuota(claims, s.getOrCreateSIDQuota(quotaKey, claims.ShortID))
}

func (s *Server) newTunnelGroupWithQuota(claims *TokenClaims, quota *sidQuotaState) *tunnelGroup {
	g := &tunnelGroup{
		domain:       claims.Domain,
		shortID:      claims.ShortID,
		ownerHash:    claims.OwnerHash,
		sem:          make(chan struct{}, s.cfg.MaxStreamsPerTunnel),
		quota:        quota,
		maxStreamsIP: s.cfg.MaxStreamsPerIPPerTunnel,
		ipStreams:    make(map[string]int),
	}

	targetURL := &url.URL{Scheme: "http", Host: "mgy.local"}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return g.openStream(ctx)
		},
		// Opening a fresh yamux stream is 0-RTT over the persistent WSS tunnel; disabling HTTP/1.1
		// idle keep-alive pooling eliminates stale-stream EOF 502 errors on non-idempotent POSTs.
		// Allow up to 95s before response headers so slow E2EE RPCs (e.g. SendUserCascadeMessage
		// ingesting large video/media attachments or account switching) do not trip premature 502s
		// while still staying below Cloudflare's 100s edge origin timeout.
		DisableKeepAlives:     true,
		ResponseHeaderTimeout: 95 * time.Second,
		DisableCompression:    true, // preserve upstream gzip/br/ETag transparently
	}

	g.proxy = &httputil.ReverseProxy{
		Transport:     transport,
		BufferPool:    s.proxyBufPool,
		FlushInterval: -1, // immediate flush for SSE / streaming
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(targetURL)
			pr.Out.Host = pr.In.Host
			pr.SetXForwarded()
			pr.Out.Header.Set("X-Mgy-Relay", "1")
			pr.Out.Header.Del("CF-Connecting-IP")
			pr.Out.Header.Del("CF-Ray")
			if s.isTrustedProxyPeer(pr.In.RemoteAddr) {
				if cfRay := strings.TrimSpace(pr.In.Header.Get("CF-Ray")); cfRay != "" {
					if cfIP := strings.TrimSpace(pr.In.Header.Get("CF-Connecting-IP")); cfIP != "" {
						if parsed := net.ParseIP(strings.Trim(cfIP, "[]")); parsed != nil {
							pr.Out.Header.Set("CF-Connecting-IP", parsed.String())
						}
					}
					pr.Out.Header.Set("CF-Ray", cfRay)
				}
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			if resp == nil || resp.Request == nil {
				return nil
			}
			if ds, ok := resp.Request.Context().Value(relayResponseControllerKey{}).(*relayDeadlineState); ok && ds != nil && ds.rc != nil {
				if resp.StatusCode == http.StatusSwitchingProtocols {
					ds.upgraded.Store(true)
					_ = ds.rc.SetReadDeadline(time.Time{})
					_ = ds.rc.SetWriteDeadline(time.Time{})
				} else if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
					_ = ds.rc.SetReadDeadline(time.Time{})
					_ = ds.rc.SetWriteDeadline(time.Time{})
				}
			}
			if isRelayCORSPath(resp.Request.URL.Path) {
				if allowedOrigin := allowedRelayCORSOrigin(resp.Request.Host, resp.Request.Header.Get("Origin")); allowedOrigin != "" {
					resp.Header.Set("Access-Control-Allow-Origin", allowedOrigin)
					appendVaryHeader(resp.Header, "Origin")
				}
			}
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
			if req.Context().Err() != nil {
				return
			}
			if isRelayCORSPath(req.URL.Path) {
				if allowedOrigin := allowedRelayCORSOrigin(req.Host, req.Header.Get("Origin")); allowedOrigin != "" {
					rw.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
					appendVaryHeader(rw.Header(), "Origin")
				}
			}
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				writeRelayJSON(rw, http.StatusRequestEntityTooLarge, map[string]any{
					"error":     "request_body_too_large",
					"max_bytes": maxBytesErr.Limit,
				})
				return
			}
			if errors.Is(err, errTunnelQuotaExceeded) {
				if g.quota != nil {
					rw.Header().Set("Retry-After", strconv.Itoa(g.quota.retryAfterSeconds(time.Now())))
				}
				writeRelayJSON(rw, http.StatusTooManyRequests, map[string]string{
					"error": "tunnel_quota_exceeded",
				})
				return
			}
			if errors.Is(err, errGatewayOffline) {
				reqHost := normalizeHost(req.Host)
				if shouldServeOfflineAutoHealHTML(req) {
					if sid := extractOfficialRelayHostSID(reqHost); sid != "" {
						writeOfflineAutoHealHTML(rw, sid, reqHost)
						return
					}
					if extractRelayHostSID(reqHost) != "" {
						writeSelfHostedOfflineHTML(rw, reqHost)
						return
					}
				}
				writeRelayJSON(rw, http.StatusServiceUnavailable, map[string]string{
					"error": "gateway_offline",
				})
				return
			}
			writeRelayJSON(rw, http.StatusBadGateway, map[string]string{
				"error": "gateway_unreachable",
			})
		},
	}

	return g
}

func (s *Server) handlePublicProxy(w http.ResponseWriter, r *http.Request, host string) {
	if !s.isDomainAllowed(host) {
		writeRelayJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_host"})
		return
	}

	// Strict per-SID CORS preflight for /healthz and /api/v1/e2ee/pair (enables dedicated portal & 503 auto-heal)
	if r.Method == http.MethodOptions && isRelayCORSPath(r.URL.Path) {
		if allowedOrigin := allowedRelayCORSOrigin(host, r.Header.Get("Origin")); allowedOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			appendVaryHeader(w.Header(), "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}

	s.mu.RLock()
	g := s.tunnels[host]
	s.mu.RUnlock()

	applyPublicCORS := func() {
		if isRelayCORSPath(r.URL.Path) {
			if allowedOrigin := allowedRelayCORSOrigin(host, r.Header.Get("Origin")); allowedOrigin != "" {
				w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
				appendVaryHeader(w.Header(), "Origin")
			}
		}
	}

	if g == nil || !g.hasLiveConn() {
		applyPublicCORS()
		if shouldServeOfflineAutoHealHTML(r) {
			if sid := extractOfficialRelayHostSID(host); sid != "" {
				writeOfflineAutoHealHTML(w, sid, host)
				return
			}
			if extractRelayHostSID(host) != "" {
				writeSelfHostedOfflineHTML(w, host)
				return
			}
		}
		writeRelayJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "gateway_offline",
		})
		return
	}

	wsUpgrade := isWebSocketUpgrade(r)
	if !wsUpgrade && s.cfg.MaxRequestBodyBytes > 0 && r.ContentLength > s.cfg.MaxRequestBodyBytes {
		applyPublicCORS()
		writeRelayJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"error":     "request_body_too_large",
			"max_bytes": s.cfg.MaxRequestBodyBytes,
		})
		return
	}

	if g.quota != nil || g.ipQuota.Load() != nil {
		now := time.Now()
		sidCapped := g.quota != nil && g.quota.isHardCapped(now)
		ipq := g.ipQuota.Load()
		ipCapped := ipq != nil && ipq.isHardCapped(now)
		if sidCapped || ipCapped {
			applyPublicCORS()
			retryAfter := 60
			if sidCapped {
				if sec := g.quota.retryAfterSeconds(now); sec > retryAfter {
					retryAfter = sec
				}
			}
			if ipCapped {
				if sec := ipq.retryAfterSeconds(now); sec > retryAfter {
					retryAfter = sec
				}
			}
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			writeRelayJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": "tunnel_quota_exceeded",
			})
			return
		}
		if g.quota != nil && !g.quota.allowRequest(now) {
			applyPublicCORS()
			w.Header().Set("Retry-After", "1")
			writeRelayJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": "tunnel_rate_limited",
			})
			return
		}
	}

	clientIPKey := normalizeRateLimitIP(s.extractClientIP(r))
	if !g.acquireIPSlot(clientIPKey) {
		applyPublicCORS()
		writeRelayJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "tunnel_ip_busy",
		})
		return
	}
	defer g.releaseIPSlot(clientIPKey)

	select {
	case g.sem <- struct{}{}:
		defer func() { <-g.sem }()
	default:
		applyPublicCORS()
		writeRelayJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "tunnel_busy",
		})
		return
	}

	ds, _ := r.Context().Value(relayResponseControllerKey{}).(*relayDeadlineState)
	var rc *http.ResponseController
	if ds != nil && ds.rc != nil {
		rc = ds.rc
	} else {
		rc = http.NewResponseController(w)
		ds = &relayDeadlineState{rc: rc}
		r = r.WithContext(context.WithValue(r.Context(), relayResponseControllerKey{}, ds))
	}
	hasBody := r.Body != nil && r.Body != http.NoBody
	if !wsUpgrade {
		// Bound slow-body uploads and response drains on plain HTTP requests without imposing a
		// server-wide ReadTimeout that would break long-lived WebSocket tunnels.
		// Only set a read deadline when the request actually carries a body: on bodyless HTTP/1.1
		// requests Go's net/http runs cr.backgroundRead() concurrently, and a 60s conn read deadline
		// would cancel r.Context() and kill long-lived SSE streams, slow GET RPCs, and large downloads.
		if hasBody {
			_ = rc.SetReadDeadline(time.Now().Add(nonWSReadTimeoutForRequest(r)))
		}
		_ = rc.SetWriteDeadline(time.Now().Add(nonWSProxyWriteTimeout))
		if s.cfg.MaxRequestBodyBytes > 0 && r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxRequestBodyBytes)
		}
	} else {
		// Enforce handshake deadlines until the upstream confirms 101 Switching Protocols in ModifyResponse.
		_ = rc.SetReadDeadline(time.Now().Add(nonWSProxyReadTimeout))
		_ = rc.SetWriteDeadline(time.Now().Add(nonWSProxyWriteTimeout))
	}

	s.activeStreams.Add(1)
	s.totalStreams.Add(1)
	defer func() {
		s.activeStreams.Add(-1)
	}()

	g.proxy.ServeHTTP(w, r)
}

func nonWSReadTimeoutForRequest(r *http.Request) time.Duration {
	if r != nil && r.ContentLength > largeProxyUploadThreshold {
		return nonWSProxyLargeUploadReadTimeout
	}
	return nonWSProxyReadTimeout
}

func defaultYamuxConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.LogOutput = io.Discard
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 20 * time.Second
	cfg.ConnectionWriteTimeout = 20 * time.Second
	cfg.MaxStreamWindowSize = 1 << 20 // 1 MiB per stream to avoid window stalls on lossy WAN links
	return cfg
}

func normalizeHost(h string) string {
	h = strings.TrimSpace(h)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return strings.ToLower(strings.Trim(h, "[]"))
}

func extractBearerToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func (s *Server) isTrustedProxyPeer(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil && h != "" {
		host = h
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if s != nil {
		for _, cidr := range s.trustedProxyCIDRs {
			if cidr != nil && cidr.Contains(ip) {
				return true
			}
		}
	}
	return false
}

func (s *Server) extractClientIP(r *http.Request) string {
	if s.isTrustedProxyPeer(r.RemoteAddr) && strings.TrimSpace(r.Header.Get("CF-Ray")) != "" {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			if parsed := net.ParseIP(strings.Trim(cf, "[]")); parsed != nil {
				return parsed.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(strings.TrimSpace(r.RemoteAddr), "[]")
}

func writeRelayJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if status >= 400 {
		if m, ok := payload.(map[string]string); ok {
			if code := strings.TrimSpace(m["error"]); code != "" {
				w.Header().Set("X-Mgy-Error", code)
			}
		}
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func appendVaryHeader(h http.Header, value string) {
	for _, existing := range h.Values("Vary") {
		for _, part := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(part), value) {
				return
			}
		}
	}
	h.Add("Vary", value)
}

func isRelayCORSPath(path string) bool {
	return path == "/healthz" || path == "/api/v1/e2ee/pair"
}

func isHex8(s string) bool {
	if len(s) != 8 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

var officialRelayHostRe = regexp.MustCompile(`^r-([0-9a-f]{8})\.(?:[a-z0-9-]+\.)?(?:multigravity\.app|jiuge\.space)$`)

func extractRelayHostSID(host string) string {
	h := normalizeHost(host)
	dot := strings.IndexByte(h, '.')
	if dot <= 0 {
		return ""
	}
	first := h[:dot]
	if strings.HasPrefix(first, "r-") {
		cand := first[2:]
		if isHex8(cand) {
			return cand
		}
	}
	return ""
}

// extractOfficialRelayHostSID returns the 8-hex SID ONLY when host matches an official
// managed relay node (`^r-([0-9a-f]{8})\.(?:[a-z0-9-]+\.)?(?:multigravity\.app|jiuge\.space)$`).
// Self-hosted BYO-Relay domains return "" so they never call official dispatchers or link to official portals.
func extractOfficialRelayHostSID(host string) string {
	h := normalizeHost(host)
	m := officialRelayHostRe.FindStringSubmatch(h)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

// allowedRelayCORSOrigin allows browser CORS calls ONLY from origins belonging to the exact same
// gateway short ID (https://<sid>.multigravity.app, https://<sid>.jiuge.space, or sibling r-<sid>.*
// relay nodes under the official managed domains). Self-hosted BYO-Relay hosts, unrelated sites,
// and other users' SIDs are rejected.
func allowedRelayCORSOrigin(reqHost, rawOrigin string) string {
	origin := strings.TrimSpace(rawOrigin)
	if origin == "" {
		return ""
	}
	sid := extractOfficialRelayHostSID(reqHost)
	if sid == "" {
		return ""
	}
	u, err := url.Parse(origin)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return ""
	}
	if port := u.Port(); port != "" && port != "443" {
		return ""
	}
	oh := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	if oh == "" {
		return ""
	}
	if oh == sid+".multigravity.app" || oh == sid+".jiuge.space" {
		return "https://" + oh
	}
	if extractOfficialRelayHostSID(oh) == sid {
		return "https://" + oh
	}
	return ""
}

func isSafeRelayAutoHealSegment(seg string) bool {
	if len(seg) == 0 || len(seg) > 128 {
		return false
	}
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 {
			if !isAlphaNum {
				return false
			}
			continue
		}
		if !isAlphaNum && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func isSafeRelayAutoHealSPARoutePath(path string) bool {
	switch path {
	case "/history", "/onboarding", "/settings", "/settings-standalone",
		"/terminal-standalone", "/feeds", "/artifact", "/s",
		"/customizations", "/customizations/bundles", "/sidecars", "/chatski-connect":
		return true
	}
	if !strings.HasPrefix(path, "/") || len(path) > 512 {
		return false
	}
	parts := strings.Split(path[1:], "/")
	switch parts[0] {
	case "c", "battle":
		return len(parts) == 2 && isSafeRelayAutoHealSegment(parts[1])
	case "forked":
		return len(parts) == 3 && isSafeRelayAutoHealSegment(parts[1]) && isSafeRelayAutoHealSegment(parts[2])
	case "view":
		if len(parts) < 2 || len(parts) > 5 {
			return false
		}
		for _, seg := range parts[1:] {
			if !isSafeRelayAutoHealSegment(seg) {
				return false
			}
		}
		return true
	case "sidecars":
		if len(parts) == 2 {
			return isSafeRelayAutoHealSegment(parts[1])
		}
		return len(parts) == 3 && parts[1] == "triggers" && isSafeRelayAutoHealSegment(parts[2])
	case "customizations":
		if len(parts) == 3 && (parts[1] == "plugins" || parts[1] == "sidecars") {
			return isSafeRelayAutoHealSegment(parts[2])
		}
		if len(parts) == 5 && parts[1] == "marketplaces" &&
			isSafeRelayAutoHealSegment(parts[2]) &&
			(parts[3] == "bundles" || parts[3] == "plugins" || parts[3] == "skills") &&
			isSafeRelayAutoHealSegment(parts[4]) {
			return true
		}
	}
	return false
}

func shouldServeOfflineAutoHealHTML(r *http.Request) bool {
	if r == nil || r.Method != http.MethodGet {
		return false
	}
	switch r.URL.Path {
	case "/", "/index.html", "/desktop", "/pwa":
	default:
		if !isSafeRelayAutoHealSPARoutePath(r.URL.Path) {
			return false
		}
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/html")
}

func newCSPNonce() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "mgy-fallback-nonce"
	}
	return base64.RawStdEncoding.EncodeToString(raw[:])
}

func writeOfflineAutoHealHTML(w http.ResponseWriter, sid, currentHost string) {
	portalURL := fmt.Sprintf("https://%s.multigravity.app", sid)
	nonce := newCSPNonce()
	htmlDoc := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>Multigravity · %s</title>
<style>
  :root { color-scheme: light dark; --bg:#f5f6f8; --card:#ffffff; --fg:#18181b; --sub:#64748b; --line:#e2e8f0; --accent:#4f46e5; --err:#dc2626; }
  @media (prefers-color-scheme: dark) { :root { --bg:#0f1115; --card:#171a21; --fg:#f1f5f9; --sub:#94a3b8; --line:#272c38; --accent:#6366f1; --err:#f87171; } }
  * { box-sizing: border-box; }
  body { margin:0; min-height:100vh; display:flex; align-items:center; justify-content:center; padding:20px; background:var(--bg); color:var(--fg);
         font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","PingFang TC","Hiragino Sans","Microsoft YaHei",sans-serif; }
  .card { width:min(440px,100%%); background:var(--card); border:1px solid var(--line); border-radius:16px; padding:28px; }
  .spinner { width:26px; height:26px; border:2.5px solid var(--line); border-top-color:var(--accent); border-radius:50%%; animation:spin .8s linear infinite; margin-bottom:14px; }
  @keyframes spin { to { transform:rotate(360deg); } }
  h1 { font-size:19px; margin:0 0 8px; }
  p { margin:0 0 18px; font-size:13.5px; line-height:1.58; color:var(--sub); }
  .actions { display:flex; gap:10px; flex-wrap:wrap; }
  a.btn, button.btn { flex:1 1 auto; text-align:center; text-decoration:none; padding:10px 14px; font-size:14px; font-weight:600; border-radius:10px; border:1px solid var(--line); cursor:pointer; }
  button.primary { background:var(--accent); border-color:var(--accent); color:#fff; }
  a.secondary { background:transparent; color:var(--fg); }
  .hidden { display:none !important; }
  .meta { margin-top:16px; font-size:12px; color:var(--sub); }
  code { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; }
</style>
</head>
<body>
<div class="card">
  <div id="spinner" class="spinner"></div>
  <h1 id="title"></h1>
  <p id="desc"></p>
  <div id="actions" class="actions hidden">
    <button id="retryBtn" class="btn primary" type="button"></button>
    <a class="btn secondary" href=%q id="portalLink"></a>
  </div>
  <div class="meta"><code>%s</code></div>
</div>
<script nonce="%s">
(function () {
  "use strict";
  const SID = %q;
  const CURRENT_HOST = %q;
  const PORTAL_URL = %q;
  const nav = String(navigator.language || "en").toLowerCase().replace(/_/g, "-");
  const isZhHant = nav.startsWith("zh-tw") || nav.startsWith("zh-hk") || nav.startsWith("zh-mo") || nav.startsWith("zh-hant");
  const isZh = !isZhHant && nav.startsWith("zh");
  const isJa = nav.startsWith("ja");
  const isTr = nav.startsWith("tr");
  const isVi = nav.startsWith("vi");
  const isKo = nav.startsWith("ko");
  const isPt = nav.startsWith("pt");
  const isRu = nav.startsWith("ru");
  const isEs = nav.startsWith("es");
  const isDe = nav.startsWith("de");
  const isFr = nav.startsWith("fr");
  const isId = nav === "id" || nav.startsWith("id-") || nav === "in" || nav.startsWith("in-");
  const isTh = nav.startsWith("th");
  const isIt = nav === "it" || nav.startsWith("it-");
  const isPl = nav === "pl" || nav.startsWith("pl-");
  const isAr = nav === "ar" || nav.startsWith("ar-");
  const isUk = nav === "uk" || nav.startsWith("uk-");
  const isHe = nav === "he" || nav.startsWith("he-") || nav === "iw" || nav.startsWith("iw-");
  const isMs = nav === "ms" || nav.startsWith("ms-");
  const copy = isZh ? {
    searching: "正在自动寻找新节点…",
    searchDesc: "检测到您的电脑可能已切换至更优中继节点，正在无感迁移连接（免重新配对）。",
    offline: "网关暂未在线",
    offlineDesc: "全节点均未检测到在线网关，请确认电脑上的 mgy 正在运行后重试。",
    retry: "重新探测",
    portal: "前往固定专属入口",
  } : isZhHant ? {
    searching: "正在自動尋找新節點…",
    searchDesc: "偵測到您的電腦可能已切換至更佳中繼節點，正在無感遷移連線（免重新配對）。",
    offline: "閘道暫未上線",
    offlineDesc: "全節點均未偵測到線上閘道，請確認電腦上的 mgy 正在執行後重試。",
    retry: "重新探測",
    portal: "前往固定專屬入口",
  } : isJa ? {
    searching: "アクティブなノードを検索中…",
    searchDesc: "PC が別の高速リレーノードに切り替わった可能性があります。再ペアリング不要で自動移動します。",
    offline: "ゲートウェイがオフラインです",
    offlineDesc: "オンラインのノードが見つかりませんでした。PC で mgy が起動しているか確認して再試行してください。",
    retry: "再試行",
    portal: "固定専用URLへ移動",
  } : isTr ? {
    searching: "Aktif Relay düğümü aranıyor…",
    searchDesc: "Bilgisayarınız daha hızlı bir E2EE Relay düğümüne geçmiş olabilir. Yeniden eşleştirme gerekmeden otomatik aktarılıyor.",
    offline: "Gateway Çevrimdışı",
    offlineDesc: "Bu Gateway için aktif bir Relay düğümü bulunamadı. Bilgisayarınızda mgy'nin çalıştığını doğrulayıp tekrar deneyin.",
    retry: "Tekrar Dene",
    portal: "Kalıcı URL'yi Aç",
  } : isVi ? {
    searching: "Đang tìm nút Relay hoạt động…",
    searchDesc: "Máy tính của bạn có thể đã chuyển sang nút Relay E2EE nhanh hơn. Đang tự động chuyển kết nối mà không cần ghép nối lại.",
    offline: "Gateway ngoại tuyến",
    offlineDesc: "Không tìm thấy nút Relay đang hoạt động cho Gateway này. Hãy kiểm tra mgy đang chạy trên máy tính rồi thử lại.",
    retry: "Thử lại",
    portal: "Mở URL cố định",
  } : isKo ? {
    searching: "활성 릴레이 노드를 찾는 중…",
    searchDesc: "컴퓨터가 더 빠른 E2EE 릴레이 노드로 전환되었을 수 있습니다. 재페어링 없이 자동으로 이동합니다.",
    offline: "게이트웨이 오프라인",
    offlineDesc: "이 게이트웨이에 연결된 활성 릴레이 노드가 없습니다. 컴퓨터에서 mgy가 실행 중인지 확인한 뒤 다시 시도해 주세요.",
    retry: "다시 시도",
    portal: "고정 URL 열기",
  } : isPt ? {
    searching: "Localizando nó de relay ativo…",
    searchDesc: "Seu computador pode ter mudado para um nó de relay E2EE mais rápido. Migrando automaticamente sem novo pareamento.",
    offline: "Gateway offline",
    offlineDesc: "Nenhum nó de relay ativo foi encontrado para este gateway. Verifique se o mgy está em execução no computador e tente novamente.",
    retry: "Tentar novamente",
    portal: "Abrir URL permanente",
  } : isRu ? {
    searching: "Поиск активного узла релея…",
    searchDesc: "Ваш компьютер мог переключиться на более быстрый узел E2EE-релея. Переход выполняется автоматически без повторного сопряжения.",
    offline: "Шлюз не в сети",
    offlineDesc: "Активный узел релея для этого шлюза не найден. Убедитесь, что mgy запущен на компьютере, и повторите попытку.",
    retry: "Повторить",
    portal: "Открыть постоянный URL",
  } : isEs ? {
    searching: "Buscando nodo de relay activo…",
    searchDesc: "Tu equipo puede haber cambiado a un nodo de relay E2EE más rápido. Migrando automáticamente sin volver a vincular.",
    offline: "Gateway sin conexión",
    offlineDesc: "No se encontró un nodo de relay activo para este gateway. Comprueba que mgy esté en ejecución en tu equipo e inténtalo de nuevo.",
    retry: "Reintentar",
    portal: "Abrir URL permanente",
  } : isDe ? {
    searching: "Aktiver Relay-Knoten wird gesucht…",
    searchDesc: "Dein Computer hat möglicherweise zu einem schnelleren E2EE-Relay-Knoten gewechselt. Automatische Umstellung ohne erneute Kopplung.",
    offline: "Gateway offline",
    offlineDesc: "Für dieses Gateway wurde kein aktiver Relay-Knoten gefunden. Prüfe, ob mgy auf deinem Computer läuft, und versuche es erneut.",
    retry: "Erneut versuchen",
    portal: "Permanente URL öffnen",
  } : isFr ? {
    searching: "Recherche d'un nœud Relay actif…",
    searchDesc: "Votre ordinateur a peut-être basculé vers un nœud Relay E2EE plus rapide. Migration automatique sans réappairage.",
    offline: "Gateway hors ligne",
    offlineDesc: "Aucun nœud Relay actif n'a été trouvé pour ce Gateway. Vérifiez que mgy est en cours d'exécution sur votre ordinateur puis réessayez.",
    retry: "Réessayer",
    portal: "Ouvrir l'URL permanente",
  } : isId ? {
    searching: "Mencari node Relay aktif…",
    searchDesc: "Komputer Anda mungkin telah beralih ke node Relay E2EE yang lebih cepat. Beralih otomatis tanpa perlu memasangkan ulang.",
    offline: "Gateway Offline",
    offlineDesc: "Tidak ada node Relay aktif yang ditemukan untuk Gateway ini. Pastikan mgy sedang berjalan di komputer Anda lalu coba lagi.",
    retry: "Coba Lagi",
    portal: "Buka URL Permanen",
  } : isTh ? {
    searching: "กำลังค้นหาโหนด Relay ที่ออนไลน์…",
    searchDesc: "คอมพิวเตอร์ของคุณอาจสลับไปยังโหนด Relay E2EE ที่เร็วกว่าแล้ว กำลังย้ายการเชื่อมต่ออัตโนมัติโดยไม่ต้องจับคู่ใหม่",
    offline: "Gateway ออฟไลน์",
    offlineDesc: "ไม่พบโหนด Relay ที่ทำงานอยู่สำหรับ Gateway นี้ โปรดตรวจสอบว่า mgy กำลังทำงานบนคอมพิวเตอร์ของคุณแล้วลองอีกครั้ง",
    retry: "ลองอีกครั้ง",
    portal: "เปิด URL ถาวร",
  } : isIt ? {
    searching: "Ricerca di un nodo Relay attivo…",
    searchDesc: "Il computer potrebbe essere passato a un nodo Relay E2EE più veloce. Migrazione automatica senza nuova associazione.",
    offline: "Gateway offline",
    offlineDesc: "Nessun nodo Relay attivo trovato per questo gateway. Verifica che mgy sia in esecuzione sul computer e riprova.",
    retry: "Riprova",
    portal: "Apri URL permanente",
  } : isPl ? {
    searching: "Wyszukiwanie aktywnego węzła Relay…",
    searchDesc: "Twój komputer mógł przełączyć się na szybszy węzeł Relay E2EE. Automatyczna migracja bez ponownego parowania.",
    offline: "Gateway offline",
    offlineDesc: "Nie znaleziono aktywnego węzła Relay dla tego gatewaya. Upewnij się, że mgy działa na komputerze, i spróbuj ponownie.",
    retry: "Spróbuj ponownie",
    portal: "Otwórz stały adres URL",
  } : isAr ? {
    searching: "جارٍ البحث عن عقدة Relay نشطة…",
    searchDesc: "ربما انتقل حاسوبك إلى عقدة Relay E2EE أسرع. جارٍ الترحيل التلقائي دون الحاجة لإعادة الإقران.",
    offline: "البوابة غير متصلة",
    offlineDesc: "لم يتم العثور على عقدة Relay نشطة لهذه البوابة. تأكد من تشغيل mgy على حاسوبك ثم أعد المحاولة.",
    retry: "إعادة المحاولة",
    portal: "فتح الرابط الدائم",
  } : isUk ? {
    searching: "Пошук активного вузла Relay…",
    searchDesc: "Можливо, ваш комп'ютер перейшов на швидший вузол E2EE Relay. Автоматичний перехід без повторного сполучення.",
    offline: "Шлюз офлайн",
    offlineDesc: "Активний вузол Relay для цього шлюзу не знайдено. Переконайтеся, що mgy запущено на комп'ютері, і повторіть спробу.",
    retry: "Повторити",
    portal: "Відкрити постійний URL",
  } : isHe ? {
    searching: "מאתר צומת Relay פעיל…",
    searchDesc: "ייתכן שהמחשב שלך עבר לצומת E2EE Relay מהיר יותר. מתבצע מעבר אוטומטי ללא צורך בצימוד מחדש.",
    offline: "השער לא מקוון",
    offlineDesc: "לא נמצא צומת Relay פעיל עבור שער זה. ודא ש-mgy פועל במחשב שלך ונסה שוב.",
    retry: "נסה שוב",
    portal: "פתח כתובת קבועה",
  } : isMs ? {
    searching: "Mencari nod Relay aktif…",
    searchDesc: "Komputer anda mungkin telah bertukar ke nod E2EE Relay yang lebih pantas. Berpindah secara automatik tanpa padanan semula.",
    offline: "Gateway Luar Talian",
    offlineDesc: "Tiada nod Relay aktif ditemui untuk gateway ini. Pastikan mgy sedang berjalan di komputer anda dan cuba lagi.",
    retry: "Cuba Lagi",
    portal: "Buka URL Kekal",
  } : {
    searching: "Locating active relay node...",
    searchDesc: "Your computer may have switched to a faster E2EE relay node. Migrating automatically without re-pairing.",
    offline: "Gateway Offline",
    offlineDesc: "No active relay node was found for this gateway. Verify that mgy is running on your computer and retry.",
    retry: "Retry",
    portal: "Open Permanent URL",
  };
  if (isAr) {
    document.documentElement.lang = "ar";
    document.documentElement.dir = "rtl";
  } else if (isHe) {
    document.documentElement.lang = "he";
    document.documentElement.dir = "rtl";
  }
  document.getElementById("title").textContent = copy.searching;
  document.getElementById("desc").textContent = copy.searchDesc;
  document.getElementById("retryBtn").textContent = copy.retry;
  document.getElementById("portalLink").textContent = copy.portal;

  function b64UrlEncode(bytes) {
    let bin = "";
    for (let i = 0; i < bytes.length; i += 0x8000) {
      bin += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
    }
    return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }
  function b64DecodeFlexible(str) {
    let s = String(str || "").trim().replace(/-/g, "+").replace(/_/g, "/");
    const rem = s.length %% 4;
    if (rem > 0) s += "=".repeat(4 - rem);
    const bin = atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }
  function publicKeysEqual(a, b) {
    if (typeof a !== "string" || typeof b !== "string") return false;
    const ta = a.trim(), tb = b.trim();
    if (!ta || !tb) return false;
    try {
      const ba = b64DecodeFlexible(ta), bb = b64DecodeFlexible(tb);
      if (!ba.length || ba.length !== bb.length) return false;
      let diff = 0;
      for (let i = 0; i < ba.length; i++) diff |= ba[i] ^ bb[i];
      return diff === 0;
    } catch (_) { return false; }
  }
  function getPinnedPub() {
    try {
      return (localStorage.getItem("agy_e2ee_pinned_pub") || localStorage.getItem("agy_e2ee_gw_pub") || "").trim();
    } catch (_) { return ""; }
  }
  function getCredsHandoffHash(pinnedPub) {
    try {
      const d = localStorage.getItem("agy_e2ee_device_id");
      const k = localStorage.getItem("agy_e2ee_key_b64");
      const b = localStorage.getItem("agy_e2ee_bearer");
      if (d && k && b && pinnedPub) {
        const enc = new TextEncoder().encode(JSON.stringify({ d, k, b, g: pinnedPub, s: SID, p: PORTAL_URL }));
        return "#mgy_handoff=" + b64UrlEncode(enc);
      }
    } catch (_) {}
    return "";
  }
  async function fetchPool() {
    for (const ep of ["https://dispatcher.multigravity.app/api/relay/pool", "https://dispatcher.jiuge.space/api/relay/pool"]) {
      try {
        const r = await fetch(ep, { mode: "cors", credentials: "omit", cache: "no-store" });
        if (!r.ok) continue;
        const j = await r.json();
        if (j && Array.isArray(j.nodes) && j.nodes.length > 0) return j.nodes;
      } catch (_) {}
    }
    return [];
  }
  async function probe(origin, pinnedPub) {
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), 4500);
    try {
      const r = await fetch(origin + "/healthz", { mode: "cors", credentials: "omit", cache: "no-store", signal: ctrl.signal });
      if (!r.ok) throw new Error("status");
      const j = await r.json();
      if (!j || j.status !== "ok") throw new Error("not ok");
      const pub = typeof j.e2ee_pub === "string" ? j.e2ee_pub.trim() : "";
      if (pinnedPub && (!pub || !publicKeysEqual(pub, pinnedPub))) throw new Error("e2ee_pub mismatch");
      return { origin, e2ee_pub: pub };
    } finally {
      clearTimeout(timer);
    }
  }
  const RELAY_HOST_RE = new RegExp("^r-" + SID + "\\.(?:[a-z0-9-]+\\.)?(?:multigravity\\.app|jiuge\\.space)$");
  function validateNextRelayURL(raw) {
    if (!raw) return null;
    try {
      const u = new URL(raw);
      if (u.protocol !== "https:" || u.port || u.pathname !== "/" || u.search || u.hash) return null;
      const host = u.hostname.toLowerCase();
      if (!RELAY_HOST_RE.test(host)) return null;
      return u.origin;
    } catch (_) {
      return null;
    }
  }
  async function run() {
    document.getElementById("spinner").classList.remove("hidden");
    document.getElementById("actions").classList.add("hidden");
    if (isAr) {
    document.documentElement.lang = "ar";
    document.documentElement.dir = "rtl";
  } else if (isHe) {
    document.documentElement.lang = "he";
    document.documentElement.dir = "rtl";
  }
  document.getElementById("title").textContent = copy.searching;
    document.getElementById("desc").textContent = copy.searchDesc;
    const pinnedPub = getPinnedPub();
    const nodes = await fetchPool();
    const origins = [];
    const seen = new Set();
    for (const n of nodes) {
      if (!n || !n.host_template) continue;
      const h = String(n.host_template).replace("{sid}", SID).trim().toLowerCase();
      if (!h || h === CURRENT_HOST) continue;
      const safeOrigin = validateNextRelayURL("https://" + h);
      if (!safeOrigin || seen.has(safeOrigin)) continue;
      seen.add(safeOrigin);
      origins.push(safeOrigin);
    }
    try {
      if (origins.length > 0) {
        const found = await Promise.any(origins.map((o) => probe(o, pinnedPub)));
        const safeLive = validateNextRelayURL(found && found.origin);
        if (safeLive) {
          if (pinnedPub && found.e2ee_pub && publicKeysEqual(found.e2ee_pub, pinnedPub)) {
            const target = safeLive + location.pathname + location.search + getCredsHandoffHash(pinnedPub);
            location.replace(target);
            return;
          }
          // Without a verified local gateway pubkey pin, never send #mgy_handoff directly to a peer origin;
          // bounce through the permanent portal so the portal verifies its pinned e2ee_pub first.
          const nextDest = safeLive + location.pathname + location.search;
          location.replace(PORTAL_URL + "/?next=" + encodeURIComponent(nextDest));
          return;
        }
      }
    } catch (_) {}
    document.getElementById("spinner").classList.add("hidden");
    document.getElementById("actions").classList.remove("hidden");
    document.getElementById("title").textContent = copy.offline;
    document.getElementById("desc").textContent = copy.offlineDesc;
  }
  document.getElementById("retryBtn").addEventListener("click", run);
  run();
})();
</script>
</body>
</html>`, sid, portalURL, html.EscapeString(currentHost), nonce, sid, currentHost, portalURL)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; script-src 'nonce-%s'; style-src 'unsafe-inline'; connect-src https:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'", nonce))
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, htmlDoc)
}

// writeSelfHostedOfflineHTML renders a standalone offline page for self-hosted BYO-Relay domains
// without contacting official dispatchers or linking to official multigravity.app portals.
func writeSelfHostedOfflineHTML(w http.ResponseWriter, currentHost string) {
	escapedHost := html.EscapeString(currentHost)
	nonce := newCSPNonce()
	doc := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>Gateway Offline · %s</title>
<style>
  :root { color-scheme: light dark; --bg:#f5f6f8; --card:#ffffff; --fg:#18181b; --sub:#64748b; --line:#e2e8f0; --accent:#4f46e5; }
  @media (prefers-color-scheme: dark) { :root { --bg:#0f1115; --card:#171a21; --fg:#f1f5f9; --sub:#94a3b8; --line:#272c38; --accent:#6366f1; } }
  * { box-sizing: border-box; }
  body { margin:0; min-height:100vh; display:flex; align-items:center; justify-content:center; padding:20px; background:var(--bg); color:var(--fg);
         font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","PingFang TC","Hiragino Sans","Microsoft YaHei",sans-serif; }
  .card { width:min(440px,100%%); background:var(--card); border:1px solid var(--line); border-radius:16px; padding:28px; }
  h1 { font-size:19px; margin:0 0 8px; }
  p { margin:0 0 18px; font-size:13.5px; line-height:1.58; color:var(--sub); }
  button.btn { width:100%%; text-align:center; padding:10px 14px; font-size:14px; font-weight:600; border-radius:10px; border:1px solid var(--accent); background:var(--accent); color:#fff; cursor:pointer; }
  .meta { margin-top:16px; font-size:12px; color:var(--sub); }
  code { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; }
</style>
</head>
<body>
<div class="card">
  <h1 id="title">Gateway Offline</h1>
  <p id="desc">This self-hosted gateway is currently offline. Verify that mgy is running and retry.</p>
  <button id="retryBtn" class="btn" type="button">Retry</button>
  <div class="meta"><code>%s</code></div>
</div>
<script nonce="%s">
(function () {
  "use strict";
  const nav = String(navigator.language || "en").toLowerCase().replace(/_/g, "-");
  const isZhHant = nav.startsWith("zh-tw") || nav.startsWith("zh-hk") || nav.startsWith("zh-mo") || nav.startsWith("zh-hant");
  const isZh = !isZhHant && nav.startsWith("zh");
  const isJa = nav.startsWith("ja");
  const isTr = nav.startsWith("tr");
  const isVi = nav.startsWith("vi");
  const isKo = nav.startsWith("ko");
  const isPt = nav.startsWith("pt");
  const isRu = nav.startsWith("ru");
  const isEs = nav.startsWith("es");
  const isDe = nav.startsWith("de");
  const isFr = nav.startsWith("fr");
  const isId = nav === "id" || nav.startsWith("id-") || nav === "in" || nav.startsWith("in-");
  const isTh = nav.startsWith("th");
  const isIt = nav === "it" || nav.startsWith("it-");
  const isPl = nav === "pl" || nav.startsWith("pl-");
  const isAr = nav === "ar" || nav.startsWith("ar-");
  const isUk = nav === "uk" || nav.startsWith("uk-");
  const isHe = nav === "he" || nav.startsWith("he-") || nav === "iw" || nav.startsWith("iw-");
  const isMs = nav === "ms" || nav.startsWith("ms-");
  const copy = isZh ? {
    title: "网关暂未在线",
    desc: "未检测到当前自建中继下的在线网关，请确认电脑上的 mgy 正在运行后重试。",
    retry: "重新连接",
  } : isZhHant ? {
    title: "閘道暫未上線",
    desc: "未偵測到目前自建中繼下的線上閘道，請確認電腦上的 mgy 正在執行後重試。",
    retry: "重新連線",
  } : isJa ? {
    title: "ゲートウェイがオフラインです",
    desc: "このセルフホストリレーに接続中のゲートウェイが見つかりません。PC で mgy が起動しているか確認して再試行してください。",
    retry: "再試行",
  } : isTr ? {
    title: "Gateway Çevrimdışı",
    desc: "Bu kendi barındırılan aktarım sunucusuna bağlı çevrimiçi bir Gateway bulunamadı. Bilgisayarınızda mgy'nin çalıştığını doğrulayıp tekrar deneyin.",
    retry: "Tekrar Dene",
  } : isVi ? {
    title: "Gateway ngoại tuyến",
    desc: "Không tìm thấy Gateway đang trực tuyến trên máy chủ Relay tự lưu trữ này. Hãy kiểm tra mgy đang chạy trên máy tính rồi thử lại.",
    retry: "Thử lại",
  } : isKo ? {
    title: "게이트웨이 오프라인",
    desc: "이 자체 호스팅 릴레이에 연결된 온라인 게이트웨이를 찾을 수 없습니다. 컴퓨터에서 mgy가 실행 중인지 확인한 뒤 다시 시도해 주세요.",
    retry: "다시 시도",
  } : isPt ? {
    title: "Gateway offline",
    desc: "Nenhum gateway online foi encontrado neste relay auto-hospedado. Verifique se o mgy está em execução no computador e tente novamente.",
    retry: "Tentar novamente",
  } : isRu ? {
    title: "Шлюз не в сети",
    desc: "Не найден активный шлюз на этом собственном релее. Убедитесь, что mgy запущен на компьютере, и повторите попытку.",
    retry: "Повторить",
  } : isEs ? {
    title: "Gateway sin conexión",
    desc: "Este gateway autoalojado está sin conexión. Comprueba que mgy esté en ejecución en tu equipo e inténtalo de nuevo.",
    retry: "Reintentar",
  } : isDe ? {
    title: "Gateway offline",
    desc: "Dieses selbst gehostete Gateway ist derzeit offline. Prüfe, ob mgy auf deinem Computer läuft, und versuche es erneut.",
    retry: "Erneut versuchen",
  } : isFr ? {
    title: "Gateway hors ligne",
    desc: "Cette passerelle auto-hébergée est actuellement hors ligne. Vérifiez que mgy est en cours d'exécution sur votre ordinateur puis réessayez.",
    retry: "Réessayer",
  } : isId ? {
    title: "Gateway Offline",
    desc: "Gateway self-hosted ini sedang offline. Pastikan mgy sedang berjalan di komputer Anda lalu coba lagi.",
    retry: "Coba Lagi",
  } : isTh ? {
    title: "Gateway ออฟไลน์",
    desc: "ไม่พบ Gateway ที่ออนไลน์บน Relay ที่โฮสต์เองนี้ โปรดตรวจสอบว่า mgy กำลังทำงานบนคอมพิวเตอร์ของคุณแล้วลองอีกครั้ง",
    retry: "ลองอีกครั้ง",
  } : isIt ? {
    title: "Gateway offline",
    desc: "Questo gateway self-hosted è attualmente offline. Verifica che mgy sia in esecuzione sul computer e riprova.",
    retry: "Riprova",
  } : isPl ? {
    title: "Gateway offline",
    desc: "Ten własny gateway (self-hosted) jest obecnie offline. Upewnij się, że mgy działa na komputerze, i spróbuj ponownie.",
    retry: "Spróbuj ponownie",
  } : isAr ? {
    title: "البوابة غير متصلة",
    desc: "هذه البوابة المستضافة ذاتياً غير متصلة حالياً. تأكد من تشغيل mgy على حاسوبك ثم أعد المحاولة.",
    retry: "إعادة المحاولة",
  } : isUk ? {
    title: "Шлюз офлайн",
    desc: "Цей власний шлюз (self-hosted) зараз офлайн. Переконайтеся, що mgy запущено на комп'ютері, і повторіть спробу.",
    retry: "Повторити",
  } : isHe ? {
    title: "השער לא מקוון",
    desc: "שער זה באירוח עצמי אינו מקוון כרגע. ודא ש-mgy פועל במחשב שלך ונסה שוב.",
    retry: "נסה שוב",
  } : isMs ? {
    title: "Gateway Luar Talian",
    desc: "Gateway hos sendiri ini sedang luar talian. Pastikan mgy sedang berjalan di komputer anda dan cuba lagi.",
    retry: "Cuba Lagi",
  } : null;
  if (isAr) {
    document.documentElement.lang = "ar";
    document.documentElement.dir = "rtl";
  } else if (isHe) {
    document.documentElement.lang = "he";
    document.documentElement.dir = "rtl";
  }
  if (copy) {
    document.getElementById("title").textContent = copy.title;
    document.getElementById("desc").textContent = copy.desc;
    document.getElementById("retryBtn").textContent = copy.retry;
  }
  document.getElementById("retryBtn").addEventListener("click", function () { location.reload(); });
})();
</script>
</body>
</html>`, escapedHost, escapedHost, nonce)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", fmt.Sprintf("default-src 'none'; script-src 'nonce-%s'; style-src 'unsafe-inline'; connect-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'", nonce))
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, doc)
}
