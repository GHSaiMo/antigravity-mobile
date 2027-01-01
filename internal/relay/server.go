package relay

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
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
	RelayVersion                     = "1.4.0"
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
type ServerConfig struct {
	SigningSecret            string
	ExtraSigningSecrets      []string       // optional legacy/transition HMAC secrets accepted for verify-only zero-downtime rotation
	ControlHosts             []string       // hosts that serve /healthz and /_mgy_tunnel (e.g. "relay.jiuge.space")
	AllowedSuffixes          []string       // allowed tunnel domain suffixes (e.g. ".jiuge.space")
	ReservedHosts            []string       // domains forbidden from being claimed as user tunnels
	MaxTunnels               int            // global concurrent tunnel ceiling (default 10000)
	MaxStreamsPerTunnel      int            // concurrent HTTP/WS streams per tunnel (default 64)
	MaxStreamsPerIPPerTunnel int            // concurrent HTTP/WS streams per client IP per tunnel (default 32; <0 disables)
	MaxConnsPerTunnel        int            // max parallel yamux connections per gateway domain (default 4)
	TokenMaxAge              time.Duration  // 0 = no expiry (tokens are long-lived until rotated)
	TrustedProxyCIDRs        []*net.IPNet   // optional additional proxy/CDN CIDRs trusted to set CF-Connecting-IP
	Tenants                  []TenantConfig // optional isolated secondary tenants sharing this relay process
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
	PerTunnelRPS                  float64       // sustained per-SID HTTP request rate limit (default 120 req/s)
	PerTunnelRPSBurst             int           // per-SID request burst allowance (default 300)
	SIDStatsSweepInterval         time.Duration // optional background idle sidStats eviction cadence (default 10m; <0 disables background ticker)

	// Server-side idle tunnel governance (applies ONLY to eco-capable clients announcing ?eco=1;
	// legacy clients are never forcefully evicted to avoid failover storms / CF fallback surges).
	IdleEvictTimeout       time.Duration    // zero-business-stream eviction threshold (default 7d; <0 disables)
	IdleEvictSweepInterval time.Duration    // background eviction ticker cadence (default 5m; <0 disables background ticker)
	IdleEvictHighWaterPct  int              // tenant maxTunnels percentage triggering LRU eviction of idle eco tunnels (default 75; <0 disables)
	HighWaterMinIdle       time.Duration    // minimum idle duration before high-water LRU may evict an eco tunnel (default 10m)
	NowFunc                func() time.Time // optional clock override for deterministic tests
}

var errGatewayOffline = errors.New("gateway_offline")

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
	cfg                 ServerConfig
	logger              *slog.Logger
	startedAt           time.Time
	defaultTenant       *relayTenant
	tenants             []*relayTenant
	controlHostToTenant map[string]*relayTenant
	controlHosts        map[string]bool
	reservedHosts       map[string]bool
	suffixes            []string
	trustedProxyCIDRs   []*net.IPNet
	upgrader            websocket.Upgrader
	proxyBufPool        *relayBufferPool

	mu            sync.RWMutex
	tunnels       map[string]*tunnelGroup // domain -> active tunnel group (1..N yamux conns)
	tunnelChanged chan struct{}           // closed & replaced under mu whenever tunnels/conns register or unregister
	activeStreams atomic.Int64
	totalStreams  atomic.Int64

	healthzMu        sync.Mutex
	healthzCachedAt  time.Time
	healthzCachedGen uint64
	healthzBody      []byte
	healthzGen       atomic.Uint64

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

	idleEvictTimeout       time.Duration
	idleEvictSweepInterval time.Duration
	idleEvictHighWaterPct  int
	highWaterMinIdle       time.Duration
	nowFunc                func() time.Time

	closeOnce sync.Once
	stopCh    chan struct{}
	closed    bool
}

type relayResponseControllerKey struct{}

type relayDeadlineState struct {
	rc       *http.ResponseController
	upgraded atomic.Bool
	bodyEOF  atomic.Bool
}

// eofDeadlineClearingBody clears the outer HTTP connection read deadline as soon as the
// client's request body has been fully delivered to the upstream tunnel. This keeps slow
// or withheld uploads strictly bounded by nonWSReadTimeoutForRequest while preventing Go's
// HTTP/1.1 backgroundRead() from aborting long-running E2EE file downloads (POST /api/v1/e2ee/rpc
// with a tiny ~200B request body) once 60s elapses during response streaming.
type eofDeadlineClearingBody struct {
	io.ReadCloser
	rc            *http.ResponseController
	eof           *atomic.Bool
	contentLength int64
	bytesRead     int64
	clearOnce     sync.Once
}

func (b *eofDeadlineClearingBody) markEOFAndClearDeadline() {
	if b.eof != nil {
		b.eof.Store(true)
	}
	b.clearOnce.Do(func() {
		if b.rc != nil {
			_ = b.rc.SetReadDeadline(time.Time{})
		}
	})
}

func (b *eofDeadlineClearingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.bytesRead += int64(n)
	}
	if err == io.EOF || (err == nil && b.contentLength >= 0 && b.bytesRead >= b.contentLength) {
		b.markEOFAndClearDeadline()
	}
	return n, err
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
	cfg.SigningSecret = strings.TrimSpace(cfg.SigningSecret)
	if cfg.SigningSecret == "" {
		return nil, fmt.Errorf("SigningSecret is required")
	}
	if len(cfg.ExtraSigningSecrets) > 0 {
		cleanExtras := make([]string, 0, len(cfg.ExtraSigningSecrets))
		seen := map[string]struct{}{cfg.SigningSecret: {}}
		for _, raw := range cfg.ExtraSigningSecrets {
			s := strings.TrimSpace(raw)
			if s == "" {
				continue
			}
			if _, ok := seen[s]; ok {
				continue
			}
			seen[s] = struct{}{}
			cleanExtras = append(cleanExtras, s)
		}
		cfg.ExtraSigningSecrets = cleanExtras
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

	defaultTenant, tenants, ctrlToTenant, reserved, err := buildRelayTenants(cfg)
	if err != nil {
		return nil, err
	}

	sidSweepInterval := cfg.SIDStatsSweepInterval
	if sidSweepInterval == 0 {
		sidSweepInterval = defaultSIDStatsSweepInterval
	}

	idleEvictTimeout := cfg.IdleEvictTimeout
	if idleEvictTimeout == 0 {
		idleEvictTimeout = defaultIdleEvictTimeout
	} else if idleEvictTimeout < 0 {
		idleEvictTimeout = 0
	}
	idleEvictSweepInterval := cfg.IdleEvictSweepInterval
	if idleEvictSweepInterval == 0 {
		idleEvictSweepInterval = defaultIdleEvictSweepInterval
	}
	idleEvictHighWaterPct := cfg.IdleEvictHighWaterPct
	if idleEvictHighWaterPct == 0 {
		idleEvictHighWaterPct = defaultIdleEvictHighWaterPct
	} else if idleEvictHighWaterPct < 0 {
		idleEvictHighWaterPct = 0
	}
	if idleEvictHighWaterPct > 100 {
		idleEvictHighWaterPct = 100
	}
	highWaterMinIdle := cfg.HighWaterMinIdle
	if highWaterMinIdle <= 0 {
		highWaterMinIdle = defaultHighWaterMinIdle
	}
	nowFn := cfg.NowFunc
	if nowFn == nil {
		nowFn = time.Now
	}

	srv := &Server{
		cfg:                 cfg,
		logger:              logger,
		startedAt:           nowFn(),
		defaultTenant:       defaultTenant,
		tenants:             tenants,
		controlHostToTenant: ctrlToTenant,
		controlHosts:        defaultTenant.controlHosts,
		reservedHosts:       reserved,
		suffixes:            defaultTenant.suffixes,
		trustedProxyCIDRs:   append(append([]*net.IPNet(nil), defaultRelayCloudflareCIDRs...), cfg.TrustedProxyCIDRs...),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  relayWSReadBufferSize,
			WriteBufferSize: relayWSWriteBufferSize,
			WriteBufferPool: &sync.Pool{},
			CheckOrigin: func(r *http.Request) bool {
				// Tunnel ingress is authenticated by Bearer HMAC token, never cookies.
				return true
			},
		},
		proxyBufPool:           newRelayBufferPool(relayProxyCopyBufferSize),
		tunnels:                make(map[string]*tunnelGroup),
		tunnelChanged:          make(chan struct{}),
		ipRates:                make(map[string]*ipBucket),
		quotaCfg:               quotaCfg,
		sidStats:               make(map[string]*sidQuotaState),
		sidSweepInterval:       sidSweepInterval,
		ipQuotaCfg:             ipQuotaCfg,
		ipStats:                make(map[string]*ipQuotaState),
		idleEvictTimeout:       idleEvictTimeout,
		idleEvictSweepInterval: idleEvictSweepInterval,
		idleEvictHighWaterPct:  idleEvictHighWaterPct,
		highWaterMinIdle:       highWaterMinIdle,
		nowFunc:                nowFn,
		stopCh:                 make(chan struct{}),
	}
	if sidSweepInterval > 0 {
		go srv.runSIDStatsSweeper(sidSweepInterval)
	}
	if idleEvictSweepInterval > 0 && (idleEvictTimeout > 0 || idleEvictHighWaterPct > 0) {
		go srv.runIdleEvictor(idleEvictSweepInterval)
	}
	return srv, nil
}

func (s *Server) broadcastTunnelChangeLocked() {
	if s.tunnelChanged != nil {
		close(s.tunnelChanged)
		s.tunnelChanged = make(chan struct{})
	}
}

func (s *Server) waitForTenantTunnel(ctx context.Context, tenantID, domain string) error {
	normTenant := strings.ToLower(strings.TrimSpace(tenantID))
	if normTenant == "" {
		normTenant = "default"
	}
	normDomain := normalizeHost(domain)
	for {
		s.mu.RLock()
		g := s.tunnels[normDomain]
		ready := g != nil && g.tenant != nil && g.tenant.id == normTenant && g.hasLiveConn()
		closed := s.closed
		ch := s.tunnelChanged
		s.mu.RUnlock()
		if ready {
			return nil
		}
		if closed {
			return net.ErrClosed
		}
		if ch == nil {
			return fmt.Errorf("relay server tunnel notification channel not initialized")
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// ActiveTunnels returns the total number of currently connected gateways across all tenants.
func (s *Server) ActiveTunnels() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.tunnels)
}

// TenantActiveTunnels returns the number of currently connected gateways for a specific tenant ID.
func (s *Server) TenantActiveTunnels(tenantID string) int {
	t := s.tenantByID(tenantID)
	if t == nil {
		return 0
	}
	return s.activeTunnelsForTenant(t)
}

// TenantActiveConns returns the number of live yamux connections for a specific tenant ID.
func (s *Server) TenantActiveConns(tenantID string) int {
	t := s.tenantByID(tenantID)
	if t == nil {
		return 0
	}
	return s.activeConnsForTenant(t)
}

func (s *Server) tenantByID(id string) *relayTenant {
	norm := strings.ToLower(strings.TrimSpace(id))
	if norm == "" || norm == "default" {
		return s.defaultTenant
	}
	for _, t := range s.tenants {
		if t.id == norm {
			return t
		}
	}
	return nil
}

func (s *Server) tenantTunnelCountLocked(t *relayTenant) int {
	n := 0
	for _, g := range s.tunnels {
		if g != nil && g.tenant == t {
			n++
		}
	}
	return n
}

func (s *Server) activeTunnelsForTenant(t *relayTenant) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tenantTunnelCountLocked(t)
}

func (s *Server) activeConnsForTenant(t *relayTenant) int {
	s.mu.RLock()
	groups := make([]*tunnelGroup, 0, len(s.tunnels))
	for _, g := range s.tunnels {
		if g != nil && g.tenant == t {
			groups = append(groups, g)
		}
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
	s.broadcastTunnelChangeLocked()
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

	// 1. Gateway reverse-tunnel registration endpoint (strictly tenant-scoped by control host + upgrade path)
	if tenant := s.controlTenantForUpgrade(host, r.URL.Path); tenant != nil {
		s.handleTunnelConnect(w, r, tenant)
		return
	}

	// 2. Relay server health check (only on control hosts, loopback, or raw IP — NEVER hijack user tunnel /healthz!)
	if r.URL.Path == "/healthz" || r.URL.Path == "/" {
		if tenant := s.controlTenantForHealthz(host); tenant != nil {
			s.handleHealthz(w, r, tenant)
			return
		}
	}

	// 3. Forward public traffic to the registered gateway session for this Host
	s.handlePublicProxy(w, r, host)
}

func (s *Server) isControlHost(host string) bool {
	_, ok := s.controlHostToTenant[host]
	return ok
}

func (s *Server) isControlHostOrIP(host string) bool {
	return s.controlTenantForHealthz(host) != nil
}

func (s *Server) isDomainAllowed(domain string) bool {
	return s.publicTenantForHost(domain) != nil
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
	return s.legacyCFTunnelsForTenant(s.defaultTenant)
}

func (s *Server) legacyCFTunnelsForTenant(t *relayTenant) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for domain, g := range s.tunnels {
		if g != nil && g.tenant == t && isLegacyCFTunnelDomain(domain) {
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
	return s.getOrCreateIPQuotaForTenant(s.defaultTenant, rawIP)
}

func (s *Server) getOrCreateIPQuotaForTenant(tenant *relayTenant, rawIP string) *ipQuotaState {
	if s.ipQuotaCfg.dailySoftBytes <= 0 && s.ipQuotaCfg.dailyHardBytes <= 0 {
		return nil
	}
	ipKey := normalizeRateLimitIP(rawIP)
	if ipKey == "" {
		return nil
	}
	mapKey := quotaKeyForTenant(tenant, ipKey)
	now := time.Now()
	s.ipStatsMu.Lock()
	defer s.ipStatsMu.Unlock()
	if st, ok := s.ipStats[mapKey]; ok {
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
	st := newIPQuotaState(mapKey, s.ipQuotaCfg, s.logger, now)
	s.ipStats[mapKey] = st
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
	return s.quotaMetricsForTenant(s.defaultTenant, now)
}

func (s *Server) quotaMetricsForTenant(tenant *relayTenant, now time.Time) relayQuotaSnapshot {
	// Snapshot live tunnel quota pointers for this tenant without holding s.mu while iterating stats maps.
	activeSIDs := make(map[*sidQuotaState]*ipQuotaState)
	activeIPs := make(map[*ipQuotaState]struct{})
	s.mu.RLock()
	for _, g := range s.tunnels {
		if g == nil || g.tenant != tenant || !g.hasLiveConn() {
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
		if quotaKeyBelongsToTenant(key, tenant) {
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
		if quotaKeyBelongsToTenant(key, tenant) {
			if isThrottled {
				snap.throttledIPs++
				if _, isLive := activeIPs[st]; isLive {
					snap.activeThrottledIPs++
				}
			}
			if sum > maxIPBytes {
				maxIPBytes = sum
			}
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

func (s *Server) now() time.Time {
	if s != nil && s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

func (s *Server) runIdleEvictor(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.SweepIdleTunnels(s.now())
		}
	}
}

type idleTunnelMetrics struct {
	ecoCapable  int
	legacyProto int
	ecoStandby  int
	active1h    int
	idle24h     int
	idle7d      int
	idleEvicted int64
}

func (s *Server) idleMetricsForTenant(t *relayTenant, now time.Time) idleTunnelMetrics {
	nowUnix := now.Unix()
	s.mu.RLock()
	groups := make([]*tunnelGroup, 0, len(s.tunnels))
	for _, g := range s.tunnels {
		if g != nil && g.tenant == t {
			groups = append(groups, g)
		}
	}
	s.mu.RUnlock()

	var m idleTunnelMetrics
	m.idleEvicted = t.idleEvictedTotal.Load()
	for _, g := range groups {
		liveConns, ecoCapable, allEcoMode := g.snapshotConnState()
		if liveConns == 0 {
			continue
		}
		if ecoCapable {
			m.ecoCapable++
		} else {
			m.legacyProto++
		}
		lastAct := g.lastActivityUnix()
		idleSec := int64(0)
		if lastAct > 0 && nowUnix > lastAct {
			idleSec = nowUnix - lastAct
		}
		if ecoCapable && liveConns == 1 && (allEcoMode || idleSec >= 15*60) {
			m.ecoStandby++
		}
		lastBiz := g.lastStreamUnix.Load()
		if lastBiz > 0 && nowUnix-lastBiz <= 3600 {
			m.active1h++
		}
		if idleSec >= 24*3600 {
			m.idle24h++
		}
		if idleSec >= 7*24*3600 {
			m.idle7d++
		}
	}
	return m
}

// SweepIdleTunnels evaluates idle eviction policies across all tenants and gently evicts
// qualifying eco-capable tunnels with CloseCodeIdleStandby (4000). Legacy clients that do
// not advertise ?eco=1 are never evicted so they cannot trigger failover storms.
func (s *Server) SweepIdleTunnels(now time.Time) int {
	if s == nil {
		return 0
	}
	nowUnix := now.Unix()
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return 0
	}
	byTenant := make(map[*relayTenant][]*tunnelGroup, len(s.tenants))
	for _, g := range s.tunnels {
		if g == nil || g.tenant == nil {
			continue
		}
		byTenant[g.tenant] = append(byTenant[g.tenant], g)
	}
	s.mu.RUnlock()

	type evictCandidate struct {
		group      *tunnelGroup
		lastActive int64
		reason     string
	}
	evictedTotal := 0

	for tenant, groups := range byTenant {
		evictedInTenant := make(map[*tunnelGroup]struct{})

		// Pass 1: Hard idle timeout eviction for eco-capable tunnels with zero active streams.
		if s.idleEvictTimeout > 0 {
			timeoutSec := int64(s.idleEvictTimeout.Seconds())
			if timeoutSec < 1 {
				timeoutSec = 1
			}
			for _, g := range groups {
				if !g.ecoCapable.Load() {
					continue
				}
				if g.activeStreamCount() > 0 {
					continue
				}
				lastAct := g.lastActivityUnix()
				if lastAct <= 0 || nowUnix-lastAct < timeoutSec {
					continue
				}
				if g.closeWithIdleStandby("idle_timeout") {
					evictedInTenant[g] = struct{}{}
					tenant.idleEvictedTotal.Add(1)
					evictedTotal++
					s.logger.Info("evicted idle eco tunnel", "tenant", tenant.id, "sid", g.shortID, "reason", "idle_timeout", "idle_sec", nowUnix-lastAct)
				}
			}
		}

		// Pass 2: High-water LRU eviction when active tunnels reach IdleEvictHighWaterPct of tenant maxTunnels.
		if s.idleEvictHighWaterPct > 0 && tenant.maxTunnels > 0 {
			remaining := len(groups) - len(evictedInTenant)
			highWater := (tenant.maxTunnels * s.idleEvictHighWaterPct) / 100
			if highWater < 1 {
				highWater = 1
			}
			if remaining >= highWater {
				target := highWater - 1
				if target < 0 {
					target = 0
				}
				needEvict := remaining - target
				minIdleSec := int64(s.highWaterMinIdle.Seconds())
				if minIdleSec < 1 {
					minIdleSec = 1
				}
				var cands []evictCandidate
				for _, g := range groups {
					if _, done := evictedInTenant[g]; done {
						continue
					}
					if !g.ecoCapable.Load() || g.activeStreamCount() > 0 {
						continue
					}
					lastAct := g.lastActivityUnix()
					if lastAct <= 0 || nowUnix-lastAct < minIdleSec {
						continue
					}
					cands = append(cands, evictCandidate{group: g, lastActive: lastAct, reason: "high_water_lru"})
				}
				sort.Slice(cands, func(i, j int) bool {
					if cands[i].lastActive != cands[j].lastActive {
						return cands[i].lastActive < cands[j].lastActive
					}
					return cands[i].group.domain < cands[j].group.domain
				})
				for i := 0; i < len(cands) && i < needEvict; i++ {
					g := cands[i].group
					if g.closeWithIdleStandby(cands[i].reason) {
						tenant.idleEvictedTotal.Add(1)
						evictedTotal++
						s.logger.Info("evicted idle eco tunnel", "tenant", tenant.id, "sid", g.shortID, "reason", cands[i].reason, "idle_sec", nowUnix-cands[i].lastActive)
					}
				}
			}
		}
	}

	return evictedTotal
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request, tenant *relayTenant) {
	if tenant == nil {
		tenant = s.defaultTenant
	}
	now := s.now()
	curGen := tenant.healthzGen.Load()
	tenant.healthzMu.Lock()
	if len(tenant.healthzBody) > 0 && tenant.healthzCachedGen == curGen && now.Sub(tenant.healthzCachedAt) < relayHealthzCacheWindow {
		cached := tenant.healthzBody
		tenant.healthzMu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}
	tenant.healthzMu.Unlock()

	qm := s.quotaMetricsForTenant(tenant, now)
	im := s.idleMetricsForTenant(tenant, now)
	payload := map[string]any{
		"status":                         "ok",
		"service":                        tenant.serviceName,
		"version":                        RelayVersion,
		"active_tunnels":                 s.activeTunnelsForTenant(tenant),
		"active_conns":                   s.activeConnsForTenant(tenant),
		"active_streams":                 tenant.activeStreams.Load(),
		"total_streams":                  tenant.totalStreams.Load(),
		"uptime_sec":                     int64(now.Sub(s.startedAt).Seconds()),
		"throttled_tunnels":              qm.throttledTunnels,
		"top_tunnel_bytes_24h_mb":        qm.topTunnelMB,
		"active_throttled_tunnels":       qm.activeThrottledTunnels,
		"active_top_tunnel_bytes_24h_mb": qm.activeTopTunnelMB,
		"throttled_ips":                  qm.throttledIPs,
		"active_throttled_ips":           qm.activeThrottledIPs,
		"top_ip_bytes_24h_mb":            qm.topIPMB,
		"eco_capable_tunnels":            im.ecoCapable,
		"legacy_protocol_tunnels":        im.legacyProto,
		"eco_standby_tunnels":            im.ecoStandby,
		"active_1h_tunnels":              im.active1h,
		"idle_24h_tunnels":               im.idle24h,
		"idle_7d_tunnels":                im.idle7d,
		"idle_evicted_total":             im.idleEvicted,
	}
	if tenant.isDefault {
		payload["legacy_cf_tunnels"] = s.legacyCFTunnelsForTenant(tenant)
	} else {
		payload["tenant"] = tenant.id
		payload["max_tunnels"] = tenant.maxTunnels
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		writeRelayJSON(w, http.StatusOK, payload)
		return
	}
	tenant.healthzMu.Lock()
	if tenant.healthzGen.Load() == curGen {
		tenant.healthzBody = raw
		tenant.healthzCachedAt = s.now()
		tenant.healthzCachedGen = curGen
	}
	tenant.healthzMu.Unlock()

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleTunnelConnect(w http.ResponseWriter, r *http.Request, tenant *relayTenant) {
	if tenant == nil {
		tenant = s.defaultTenant
	}
	// Reject requests missing a syntactically valid `Bearer <prefix>.*` token BEFORE touching ipRates
	// so unauthenticated scanner traffic cannot churn the registration rate-limit table.
	token := extractBearerToken(r)
	if token == "" {
		writeRelayJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing_token"})
		return
	}
	if !hasValidTokenFormatWithPrefix(tenant.tokenPrefix, token) {
		writeRelayJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
		return
	}

	clientIP := s.extractClientIP(r)
	if !s.allowRegisterIP(clientIP) {
		writeRelayJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate_limited"})
		return
	}

	claims, err := VerifyTokenWithPrefixAny(tenant.tokenPrefix, tenant.signingSecret, tenant.extraSigningSecrets, token, time.Now(), tenant.tokenMaxAge)
	if err != nil {
		writeRelayJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_token"})
		return
	}

	if !s.isDomainAllowedForTenant(tenant, claims.Domain) {
		writeRelayJSON(w, http.StatusForbidden, map[string]string{"error": "domain_not_allowed"})
		return
	}

	// Verify capacity and owner binding BEFORE upgrading to WebSocket
	s.mu.RLock()
	existing := s.tunnels[claims.Domain]
	curCount := s.tenantTunnelCountLocked(tenant)
	s.mu.RUnlock()

	if existing != nil {
		if existing.tenant != tenant || subtle.ConstantTimeCompare([]byte(existing.ownerHash), []byte(claims.OwnerHash)) != 1 {
			writeRelayJSON(w, http.StatusForbidden, map[string]string{"error": "domain_owner_mismatch"})
			return
		}
	} else if curCount >= tenant.maxTunnels {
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
	ecoCapable := strings.TrimSpace(r.URL.Query().Get("eco")) == "1"
	ecoMode := ecoCapable && strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("mode")), "eco")
	viaCFProxy := (s.isTrustedProxyPeer(r.RemoteAddr) && strings.TrimSpace(r.Header.Get("CF-Ray")) != "") || isLegacyCFTunnelDomain(claims.Domain)

	wsOpts := wsConnOptions{}
	keepAliveSec := 0
	if ecoCapable {
		if viaCFProxy {
			wsOpts.pingInterval = ecoCFWSPingInterval
			wsOpts.pongWait = ecoCFWSPongWait
			keepAliveSec = int(ecoCFWSPingInterval / time.Second)
		} else {
			wsOpts.pingInterval = ecoDirectWSPingInterval
			wsOpts.pongWait = ecoDirectWSPongWait
			keepAliveSec = int(ecoDirectWSPingInterval / time.Second)
		}
	}

	respHeader := http.Header{
		tenant.poolMaxHeader: []string{strconv.Itoa(s.cfg.MaxConnsPerTunnel)},
	}
	if ecoCapable && tenant.isDefault && keepAliveSec > 0 {
		respHeader.Set(HeaderKeepAliveSec, strconv.Itoa(keepAliveSec))
	}
	ws, err := s.upgrader.Upgrade(w, r, respHeader)
	if err != nil {
		return
	}
	if ds, ok := r.Context().Value(relayResponseControllerKey{}).(*relayDeadlineState); ok && ds != nil {
		ds.upgraded.Store(true)
	}

	wsc := newWSNetConnWithOptions(ws, wsOpts)
	var ycfg *yamux.Config
	if ecoCapable {
		ycfg = ecoYamuxConfig()
	} else {
		ycfg = defaultYamuxConfig()
	}
	backlog := tenant.maxStreamsPerTunnel
	if backlog < 16 {
		backlog = 16
	}
	if backlog > 256 {
		backlog = 256
	}
	ycfg.AcceptBacklog = backlog
	sess, err := yamux.Server(wsc, ycfg)
	if err != nil {
		_ = wsc.Close()
		return
	}

	connectedAt := s.now()
	tc := &tunnelConn{
		slotID:      slotID,
		gen:         gen,
		wsc:         wsc,
		session:     sess,
		connectedAt: connectedAt,
		ecoCapable:  ecoCapable,
		ecoMode:     ecoMode,
	}

	// Pre-fetch SID and IP quota buckets OUTSIDE s.mu.Lock() so quota map sweeps never stall
	// concurrent handlePublicProxy RLock readers.
	baseQuotaKey := claims.ShortID
	if baseQuotaKey == "" {
		baseQuotaKey = claims.Domain
	}
	quotaKey := quotaKeyForTenant(tenant, baseQuotaKey)
	sidQuota := s.getOrCreateSIDQuota(quotaKey, claims.ShortID)
	ipQuota := s.getOrCreateIPQuotaForTenant(tenant, clientIP)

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
	if g != nil && (g.tenant != tenant || subtle.ConstantTimeCompare([]byte(g.ownerHash), []byte(claims.OwnerHash)) != 1) {
		s.mu.Unlock()
		_ = sess.Close()
		return
	}
	if g == nil {
		if s.tenantTunnelCountLocked(tenant) >= tenant.maxTunnels {
			s.mu.Unlock()
			_ = sess.Close()
			return
		}
		g = s.newTunnelGroupForTenant(tenant, claims, sidQuota)
		g.connectedAtUnix.Store(connectedAt.Unix())
		s.tunnels[claims.Domain] = g
	} else if g.evicted.Load() {
		// Reconnecting after an eviction starts a fresh group lifecycle so it is not stuck marked evicted.
		g.evicted.Store(false)
		g.connectedAtUnix.Store(connectedAt.Unix())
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
	g.refreshEcoFlagsLocked()
	groupConns := len(g.conns)
	g.mu.Unlock()
	total := s.tenantTunnelCountLocked(tenant)
	s.broadcastTunnelChangeLocked()
	s.mu.Unlock()
	tenant.healthzGen.Add(1)
	s.healthzGen.Add(1)

	for _, prev := range toClose {
		_ = prev.session.Close()
	}

	s.logger.Info("tunnel connected", "tenant", tenant.id, "sid", claims.ShortID, "region", claims.Region, "slot", slotID, "conns", groupConns, "active_tunnels", total)

	// Block until this yamux session closes, and reject any unsolicited client-initiated stream
	// immediately: in mgy-relay only the server opens streams toward the gateway. Leaving acceptCh
	// unread would let a malicious tunnel peer pin AcceptBacklog * initialStreamWindow of RAM.
	if stream, err := sess.AcceptStream(); err == nil && stream != nil {
		s.logger.Warn("closing tunnel session after unsolicited client-initiated stream",
			"tenant", tenant.id, "sid", claims.ShortID, "slot", slotID)
		_ = stream.Close()
		_ = sess.Close()
	} else if !sess.IsClosed() {
		_ = sess.Close()
	}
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
		g.refreshEcoFlagsLocked()
		remainingConns = len(g.conns)
		g.mu.Unlock()
		if remainingConns == 0 {
			delete(s.tunnels, claims.Domain)
		}
	}
	remainingTunnels := s.tenantTunnelCountLocked(tenant)
	s.broadcastTunnelChangeLocked()
	s.mu.Unlock()
	tenant.healthzGen.Add(1)
	s.healthzGen.Add(1)

	s.logger.Info("tunnel disconnected", "tenant", tenant.id, "sid", claims.ShortID, "slot", slotID, "conns", remainingConns, "active_tunnels", remainingTunnels)
}

func (s *Server) newTunnelGroup(claims *TokenClaims) *tunnelGroup {
	quotaKey := claims.ShortID
	if quotaKey == "" {
		quotaKey = claims.Domain
	}
	return s.newTunnelGroupForTenant(s.defaultTenant, claims, s.getOrCreateSIDQuota(quotaKey, claims.ShortID))
}

func (s *Server) newTunnelGroupWithQuota(claims *TokenClaims, quota *sidQuotaState) *tunnelGroup {
	return s.newTunnelGroupForTenant(s.defaultTenant, claims, quota)
}

func (s *Server) newTunnelGroupForTenant(tenant *relayTenant, claims *TokenClaims, quota *sidQuotaState) *tunnelGroup {
	if tenant == nil {
		tenant = s.defaultTenant
	}
	maxStreams := s.cfg.MaxStreamsPerTunnel
	proxyHeader := "X-Mgy-Relay"
	disableOfflineHTML := false
	if tenant != nil {
		if tenant.maxStreamsPerTunnel > 0 {
			maxStreams = tenant.maxStreamsPerTunnel
		}
		if tenant.proxyHeader != "" {
			proxyHeader = tenant.proxyHeader
		}
		disableOfflineHTML = tenant.disableOfflineHTML
	}
	if maxStreams <= 0 {
		maxStreams = 64
	}
	g := &tunnelGroup{
		tenant:       tenant,
		domain:       claims.Domain,
		shortID:      claims.ShortID,
		ownerHash:    claims.OwnerHash,
		sem:          make(chan struct{}, maxStreams),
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
			pr.Out.Header.Set(proxyHeader, "1")
			pr.Out.Header.Del("CF-Connecting-IP")
			pr.Out.Header.Del("CF-Ray")
			if s.isTrustedProxyPeer(pr.In.RemoteAddr) {
				if cfRay := strings.TrimSpace(pr.In.Header.Get("CF-Ray")); cfRay != "" {
					if cfVals := pr.In.Header.Values("CF-Connecting-IP"); len(cfVals) == 1 {
						if cfIP := strings.TrimSpace(cfVals[0]); cfIP != "" {
							if parsed := net.ParseIP(strings.Trim(cfIP, "[]")); parsed != nil {
								pr.Out.Header.Set("CF-Connecting-IP", parsed.String())
							}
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
				} else if ds.bodyEOF.Load() || resp.Request.ContentLength == 0 {
					_ = ds.rc.SetReadDeadline(time.Time{})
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
				if sec := g.quotaRetryAfterSeconds(time.Now()); sec > 0 {
					rw.Header().Set("Retry-After", strconv.Itoa(sec))
				}
				writeRelayJSON(rw, http.StatusTooManyRequests, map[string]string{
					"error": "tunnel_quota_exceeded",
				})
				return
			}
			if errors.Is(err, errGatewayOffline) {
				reqHost := normalizeHost(req.Host)
				if !disableOfflineHTML && shouldServeOfflineAutoHealHTML(req) {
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

func (g *tunnelGroup) quotaRetryAfterSeconds(now time.Time) int {
	if g == nil {
		return 0
	}
	retryAfter := 0
	if g.quota != nil && g.quota.isHardCapped(now) {
		if sec := g.quota.retryAfterSeconds(now); sec > retryAfter {
			retryAfter = sec
		}
	}
	if ipq := g.ipQuota.Load(); ipq != nil && ipq.isHardCapped(now) {
		if sec := ipq.retryAfterSeconds(now); sec > retryAfter {
			retryAfter = sec
		}
	}
	if retryAfter <= 0 {
		if g.quota != nil {
			retryAfter = g.quota.retryAfterSeconds(now)
		} else if ipq := g.ipQuota.Load(); ipq != nil {
			retryAfter = ipq.retryAfterSeconds(now)
		}
	}
	return retryAfter
}

func (s *Server) handlePublicProxy(w http.ResponseWriter, r *http.Request, host string) {
	tenant := s.publicTenantForHost(host)
	if tenant == nil {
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
	if g != nil && g.tenant != tenant {
		g = nil
	}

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
		if !tenant.disableOfflineHTML && shouldServeOfflineAutoHealHTML(r) {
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
		w.Header().Set("Retry-After", "1")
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
		w.Header().Set("Retry-After", "1")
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
		if hasBody {
			r.Body = &eofDeadlineClearingBody{
				ReadCloser:    r.Body,
				rc:            rc,
				eof:           &ds.bodyEOF,
				contentLength: r.ContentLength,
			}
		}
	} else {
		// Enforce handshake deadlines until the upstream confirms 101 Switching Protocols in ModifyResponse.
		_ = rc.SetReadDeadline(time.Now().Add(nonWSProxyReadTimeout))
		_ = rc.SetWriteDeadline(time.Now().Add(nonWSProxyWriteTimeout))
	}

	if isBusinessProxyPath(r.URL.Path) {
		g.recordBusinessStream(s.now().Unix())
	}

	s.activeStreams.Add(1)
	s.totalStreams.Add(1)
	tenant.activeStreams.Add(1)
	tenant.totalStreams.Add(1)
	defer func() {
		s.activeStreams.Add(-1)
		tenant.activeStreams.Add(-1)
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
	cfg.KeepAliveInterval = 12 * time.Second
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
	return strings.TrimSuffix(strings.ToLower(strings.Trim(h, "[]")), ".")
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
		if cfVals := r.Header.Values("CF-Connecting-IP"); len(cfVals) == 1 {
			if cf := strings.TrimSpace(cfVals[0]); cf != "" {
				if parsed := net.ParseIP(strings.Trim(cf, "[]")); parsed != nil {
					return parsed.String()
				}
			}
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(strings.TrimSpace(r.RemoteAddr), "[]")
}
