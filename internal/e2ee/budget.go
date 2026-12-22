package e2ee

import (
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	defaultPairRateLimitPerIP      = 12
	defaultPairRateLimitGlobal     = 60
	defaultDecryptFailLimitPerMin  = 20
	defaultMaxPendingWSHandshakes  = 32
	defaultMaxConcurrentLargeRPCs  = 4
	defaultMaxInflightLargeRPCBytes = int64(192 << 20) // 192 MiB total inflight large ciphertext budget
	largeRPCBodyThreshold          = int64(1 << 20)   // 1 MiB threshold above which RPC reads draw from large-body budget
	maxE2EERateLimiterEntries      = 4096
	e2eePairReadTimeout            = 10 * time.Second
	e2eeRPCReadTimeout             = 120 * time.Second
	e2eeRPCLargeReadTimeout        = 240 * time.Second
)

// normalizeRateLimitIP normalizes IPv4 (including IPv4-mapped IPv6) and groups IPv6 addresses
// by /64 prefix so a single IPv6 allocation cannot multiply per-IP rate buckets.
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

var (
	trustedProxyCheckerMu sync.RWMutex
	trustedProxyCheckerFn func(remoteAddr string) bool
)

// SetTrustedProxyChecker registers an optional predicate (e.g. auth.IsTrustedProxyAddr)
// so outer reverse proxies configured via MGY_TRUSTED_PROXY_CIDRS are honored by E2EE
// client-IP extraction and rate limiters instead of collapsing all callers into one bucket.
func SetTrustedProxyChecker(fn func(remoteAddr string) bool) {
	trustedProxyCheckerMu.Lock()
	trustedProxyCheckerFn = fn
	trustedProxyCheckerMu.Unlock()
}

func isConfiguredTrustedProxyPeer(remoteAddr string) bool {
	trustedProxyCheckerMu.RLock()
	fn := trustedProxyCheckerFn
	trustedProxyCheckerMu.RUnlock()
	return fn != nil && fn(remoteAddr)
}

// isTrustedOuterProxyHop reports whether the outer HTTP request arrived over a trusted
// hop (loopback local proxy/cloudflared, configured MGY_TRUSTED_PROXY_CIDRS peer, or genuine
// authenticated relay_v1 transport) whose forwarding headers may be honored. Direct
// LAN/private/external peers (including direct requests wrapped by MGY_FORCE_E2EE=1) are NOT trusted.
func isTrustedOuterProxyHop(r *http.Request) bool {
	if r == nil {
		return false
	}
	if IsRelayTransport(r.Context()) && !IsForcedE2EEExternalTransport(r.Context()) {
		return true
	}
	peer := outerPeerIP(r.RemoteAddr)
	if peer == "" || strings.EqualFold(peer, "localhost") {
		return true
	}
	if addr, err := netip.ParseAddr(peer); err == nil {
		if addr.Unmap().IsLoopback() {
			return true
		}
	}
	return isConfiguredTrustedProxyPeer(r.RemoteAddr)
}

func outerPeerIP(remoteAddr string) string {
	peer := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(peer); err == nil && h != "" {
		peer = h
	}
	return strings.Trim(peer, "[]")
}

func extractClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	peer := outerPeerIP(r.RemoteAddr)
	isRelay := IsRelayTransport(r.Context()) && !IsForcedE2EEExternalTransport(r.Context())

	if isTrustedOuterProxyHop(r) {
		cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP"))
		hasCFRay := strings.TrimSpace(r.Header.Get("CF-Ray")) != ""
		xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
		realIP := strings.TrimSpace(r.Header.Get("X-Real-IP"))

		// Authoritative Cloudflare Tunnel / CF-fronted relay requests carry CF-Ray.
		// Ignore client-forged bare CF-Connecting-IP behind non-CF local proxies or direct VPS relays.
		if hasCFRay {
			if cf != "" {
				if addr, err := netip.ParseAddr(strings.Trim(cf, "[]")); err == nil {
					return normalizeRateLimitIP(addr.String())
				}
			}
			if !isRelay {
				return normalizeRateLimitIP(peer)
			}
		}
		if !isRelay && cf != "" && xff == "" && realIP == "" {
			if addr, err := netip.ParseAddr(strings.Trim(cf, "[]")); err == nil {
				return normalizeRateLimitIP(addr.String())
			}
		}
		// Walk X-Forwarded-For right-to-left: skip intermediate hops that are themselves loopback
		// or configured trusted proxies (chained reverse proxies), returning the first untrusted
		// client IP. Fall back to the rightmost valid IP if all entries are trusted hops.
		if xff != "" {
			parts := strings.Split(xff, ",")
			rightmostValid := ""
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.Trim(strings.TrimSpace(parts[i]), "[]")
				addr, err := netip.ParseAddr(cand)
				if err != nil {
					continue
				}
				unmapped := addr.Unmap()
				norm := unmapped.String()
				if rightmostValid == "" {
					rightmostValid = norm
				}
				if !unmapped.IsLoopback() && !isConfiguredTrustedProxyPeer(norm) {
					return normalizeRateLimitIP(norm)
				}
			}
			if rightmostValid != "" {
				return normalizeRateLimitIP(rightmostValid)
			}
		}
		if !isRelay && realIP != "" {
			if addr, err := netip.ParseAddr(strings.Trim(realIP, "[]")); err == nil {
				return normalizeRateLimitIP(addr.String())
			}
		}
	}
	return normalizeRateLimitIP(peer)
}

type windowBucket struct {
	windowStart time.Time
	lastSeen    time.Time
	count       int
}

type boundedWindowLimiter struct {
	mu         sync.Mutex
	window     time.Duration
	maxEntries int
	buckets    map[string]*windowBucket
	lastSweep  time.Time
}

func newBoundedWindowLimiter(window time.Duration, maxEntries int) *boundedWindowLimiter {
	if window <= 0 {
		window = time.Minute
	}
	if maxEntries <= 0 {
		maxEntries = maxE2EERateLimiterEntries
	}
	return &boundedWindowLimiter{
		window:     window,
		maxEntries: maxEntries,
		buckets:    make(map[string]*windowBucket),
	}
}

func (l *boundedWindowLimiter) sweepAndEvictLocked(now time.Time) {
	if len(l.buckets) > l.maxEntries/2 && now.Sub(l.lastSweep) >= 15*time.Second {
		l.lastSweep = now
		for k, b := range l.buckets {
			if now.Sub(b.windowStart) > l.window {
				delete(l.buckets, k)
			}
		}
	}
	if len(l.buckets) >= l.maxEntries {
		l.lastSweep = now
		for k, b := range l.buckets {
			if now.Sub(b.windowStart) > l.window {
				delete(l.buckets, k)
			}
		}
	}
	if len(l.buckets) >= l.maxEntries {
		type entry struct {
			k  string
			ts time.Time
		}
		items := make([]entry, 0, len(l.buckets))
		for k, b := range l.buckets {
			ts := b.lastSeen
			if ts.IsZero() {
				ts = b.windowStart
			}
			items = append(items, entry{k: k, ts: ts})
		}
		sort.Slice(items, func(i, j int) bool {
			return items[i].ts.Before(items[j].ts)
		})
		evictN := len(l.buckets) - l.maxEntries + 32
		if evictN > len(items) {
			evictN = len(items)
		}
		for i := 0; i < evictN; i++ {
			delete(l.buckets, items[i].k)
		}
	}
}

// allow increments the key's counter in the current window and returns true if count <= limit.
func (l *boundedWindowLimiter) allow(key string, limit int) bool {
	if limit <= 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if b, ok := l.buckets[key]; ok {
		b.lastSeen = now
		if now.Sub(b.windowStart) > l.window {
			b.windowStart = now
			b.count = 1
			return true
		}
		b.count++
		return b.count <= limit
	}

	l.sweepAndEvictLocked(now)
	l.buckets[key] = &windowBucket{windowStart: now, lastSeen: now, count: 1}
	return true
}

// isBlocked returns true if the key has already reached or exceeded limit failures in the active window.
func (l *boundedWindowLimiter) isBlocked(key string, limit int) bool {
	blocked, _ := l.blockedRetryAfter(key, limit)
	return blocked
}

// blockedRetryAfter reports whether key is currently blocked and, if so, how many whole seconds
// (clamped to [1, ceil(window)]) remain before the active failure window expires.
func (l *boundedWindowLimiter) blockedRetryAfter(key string, limit int) (bool, int) {
	if limit <= 0 {
		return false, 0
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		return false, 0
	}
	elapsed := now.Sub(b.windowStart)
	if elapsed > l.window {
		delete(l.buckets, key)
		return false, 0
	}
	if b.count < limit {
		return false, 0
	}
	rem := l.window - elapsed
	secs := int((rem + time.Second - 1) / time.Second)
	maxSecs := int((l.window + time.Second - 1) / time.Second)
	if maxSecs < 1 {
		maxSecs = 1
	}
	if secs < 1 {
		secs = 1
	} else if secs > maxSecs {
		secs = maxSecs
	}
	return true, secs
}

// recordFailure records one failure event for key within the current window.
func (l *boundedWindowLimiter) recordFailure(key string) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if b, ok := l.buckets[key]; ok {
		b.lastSeen = now
		if now.Sub(b.windowStart) > l.window {
			b.windowStart = now
			b.count = 1
			return
		}
		b.count++
		return
	}

	l.sweepAndEvictLocked(now)
	l.buckets[key] = &windowBucket{windowStart: now, lastSeen: now, count: 1}
}

type largeBodyBudget struct {
	mu            sync.Mutex
	maxConcurrent int
	maxBytes      int64
	inflightCount int
	inflightBytes int64
}

func newLargeBodyBudget(maxConcurrent int, maxBytes int64) *largeBodyBudget {
	return &largeBodyBudget{
		maxConcurrent: maxConcurrent,
		maxBytes:      maxBytes,
	}
}

func (b *largeBodyBudget) acquire(reserveBytes int64) bool {
	if reserveBytes < 0 {
		reserveBytes = 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.maxConcurrent > 0 && b.inflightCount >= b.maxConcurrent {
		return false
	}
	if b.maxBytes > 0 && b.inflightBytes+reserveBytes > b.maxBytes {
		return false
	}
	b.inflightCount++
	b.inflightBytes += reserveBytes
	return true
}

func (b *largeBodyBudget) grow(deltaBytes int64) bool {
	if deltaBytes <= 0 {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.maxBytes > 0 && b.inflightBytes+deltaBytes > b.maxBytes {
		return false
	}
	b.inflightBytes += deltaBytes
	return true
}

func (b *largeBodyBudget) release(reservedBytes int64) {
	if reservedBytes < 0 {
		reservedBytes = 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.inflightCount > 0 {
		b.inflightCount--
	}
	b.inflightBytes -= reservedBytes
	if b.inflightBytes < 0 {
		b.inflightBytes = 0
	}
}

func (b *largeBodyBudget) releaseBytesOnly(reservedBytes int64) {
	if reservedBytes <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.inflightBytes -= reservedBytes
	if b.inflightBytes < 0 {
		b.inflightBytes = 0
	}
}

func (h *Handler) initBudgets() {
	h.budgetInitOnce.Do(func() {
		h.pairIPLimiter = newBoundedWindowLimiter(time.Minute, maxE2EERateLimiterEntries)
		h.pairGlobalLimiter = newBoundedWindowLimiter(time.Minute, 16)
		h.decryptFailLimiter = newBoundedWindowLimiter(time.Minute, maxE2EERateLimiterEntries)

		wsCap := h.MaxPendingWSHandshakes
		if wsCap == 0 {
			wsCap = defaultMaxPendingWSHandshakes
		}
		if wsCap > 0 {
			h.wsPendingSem = make(chan struct{}, wsCap)
		}

		maxConc := h.MaxConcurrentLargeRPCs
		if maxConc == 0 {
			maxConc = defaultMaxConcurrentLargeRPCs
		}
		maxBytes := h.MaxInflightLargeRPCBytes
		if maxBytes == 0 {
			maxBytes = defaultMaxInflightLargeRPCBytes
		}
		if maxConc > 0 || maxBytes > 0 {
			h.rpcLargeBudget = newLargeBodyBudget(maxConc, maxBytes)
		}
	})
}

func (h *Handler) allowPairRequest(r *http.Request) bool {
	h.initBudgets()
	globalLimit := h.PairRateLimitGlobal
	if globalLimit == 0 {
		globalLimit = defaultPairRateLimitGlobal
	}
	ipLimit := h.PairRateLimitPerIP
	if ipLimit == 0 {
		ipLimit = defaultPairRateLimitPerIP
	}
	ipKey := extractClientIP(r)
	if ipKey == "" {
		ipKey = "unknown"
	}
	if ipLimit > 0 && !h.pairIPLimiter.allow(ipKey, ipLimit) {
		return false
	}
	if globalLimit > 0 && !h.pairGlobalLimiter.allow("global", globalLimit) {
		return false
	}
	return true
}

func (h *Handler) decryptFailKey(r *http.Request, deviceID string) string {
	return extractClientIP(r) + "|" + strings.TrimSpace(deviceID)
}

func (h *Handler) allowDecryptAttempt(r *http.Request, deviceID string) bool {
	allowed, _ := h.allowDecryptAttemptWithRetryAfter(r, deviceID)
	return allowed
}

func (h *Handler) allowDecryptAttemptWithRetryAfter(r *http.Request, deviceID string) (bool, int) {
	h.initBudgets()
	limit := h.DecryptFailLimitPerMin
	if limit == 0 {
		limit = defaultDecryptFailLimitPerMin
	}
	if limit < 0 {
		return true, 0
	}
	blocked, retryAfterSec := h.decryptFailLimiter.blockedRetryAfter(h.decryptFailKey(r, deviceID), limit)
	if blocked {
		return false, retryAfterSec
	}
	return true, 0
}

func (h *Handler) recordDecryptFailure(r *http.Request, deviceID string) {
	h.initBudgets()
	if h.DecryptFailLimitPerMin < 0 {
		return
	}
	h.decryptFailLimiter.recordFailure(h.decryptFailKey(r, deviceID))
}

func (h *Handler) acquirePendingWSHandshake() (func(), bool) {
	h.initBudgets()
	if h.wsPendingSem == nil {
		return func() {}, true
	}
	select {
	case h.wsPendingSem <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() {
				<-h.wsPendingSem
			})
		}, true
	default:
		return nil, false
	}
}
