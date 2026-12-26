package relay

import (
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultMaxRequestBodyBytes           int64   = 80 << 20        // 80 MiB (> 64 MiB video relay + E2EE overhead)
	defaultPerTunnelRateBytesPerSec      int64   = 2_500_000       // 20 Mbps (2.5 MB/s) sustained per SID
	defaultPerTunnelBurstBytes           int64   = 16 << 20        // 16 MiB burst per SID
	defaultPerTunnelDailySoftBytes       int64   = 2 << 30         // 2 GiB / 24h -> automatic soft-throttle
	defaultPerTunnelDailyHardBytes       int64   = 10 << 30        // 10 GiB / 24h -> hard 429 cutoff
	defaultPerTunnelThrottledBytesPerSec int64   = 256 << 10       // 256 KiB/s (~2 Mbps) when soft-throttled
	defaultPerIPDailySoftBytes           int64   = 6 << 30         // 6 GiB / 24h aggregated per gateway IP -> soft-throttle all SIDs
	defaultPerIPDailyHardBytes           int64   = 20 << 30        // 20 GiB / 24h aggregated per gateway IP -> hard 429 cutoff
	defaultPerTunnelRPS                  float64 = 120             // 120 req/s sustained per SID (accommodates Vite/Next unbundled ESM DevPreview waterfalls)
	defaultPerTunnelRPSBurst             int     = 300             // 300 req burst per SID
	ratePaceChunkSize                            = 32 << 10        // pace in <= 32 KiB chunks for smooth backpressure
	streamAccountBatchBytes                      = 16 << 10        // batch per-stream accounting flushes at >= 16 KiB
	streamAccountFlushInterval                   = 250 * time.Millisecond
	sidQuotaIdleEvictWindow                      = 25 * time.Hour  // evict idle zero-usage SIDs/IPs after 25h
	maxIPQuotaEntries                            = 8192            // hard cap on per-IP 24h quota map entries
)

var errTunnelQuotaExceeded = errors.New("tunnel_quota_exceeded")

// byteLimiter is a dynamic-rate token bucket for pacing stream bandwidth without external dependencies.
type byteLimiter struct {
	mu         sync.Mutex
	rate       float64 // bytes/sec (<= 0 disables pacing)
	burst      float64 // max burst bytes
	tokens     float64
	lastUpdate time.Time
}

func newByteLimiter(rateBytesPerSec, burstBytes int64, now time.Time) *byteLimiter {
	if rateBytesPerSec <= 0 {
		return &byteLimiter{lastUpdate: now}
	}
	if burstBytes <= 0 {
		burstBytes = rateBytesPerSec
	}
	return &byteLimiter{
		rate:       float64(rateBytesPerSec),
		burst:      float64(burstBytes),
		tokens:     float64(burstBytes),
		lastUpdate: now,
	}
}

func (b *byteLimiter) setRate(rateBytesPerSec, burstBytes int64, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refillLocked(now)
	if rateBytesPerSec <= 0 {
		b.rate = 0
		b.burst = 0
		b.tokens = 0
		return
	}
	if burstBytes <= 0 {
		burstBytes = rateBytesPerSec
	}
	b.rate = float64(rateBytesPerSec)
	b.burst = float64(burstBytes)
	if b.tokens > b.burst {
		b.tokens = b.burst
	}
}

func (b *byteLimiter) refillLocked(now time.Time) {
	if b.rate <= 0 {
		b.lastUpdate = now
		return
	}
	if elapsed := now.Sub(b.lastUpdate).Seconds(); elapsed > 0 {
		b.tokens += elapsed * b.rate
		if b.tokens > b.burst {
			b.tokens = b.burst
		}
		b.lastUpdate = now
	}
}

// waitN reserves n bytes and sleeps until tokens become available, aborting early on done or deadline.
func (b *byteLimiter) waitN(n int64, done <-chan struct{}, deadline time.Time) error {
	if n <= 0 {
		return nil
	}
	now := time.Now()
	b.mu.Lock()
	if b.rate <= 0 {
		b.mu.Unlock()
		return nil
	}
	b.refillLocked(now)
	b.tokens -= float64(n)
	if b.tokens >= 0 {
		b.mu.Unlock()
		return nil
	}
	waitSec := -b.tokens / b.rate
	waitDur := time.Duration(waitSec * float64(time.Second))
	if waitDur <= 0 {
		waitDur = time.Millisecond
	}
	if !deadline.IsZero() && now.Add(waitDur).After(deadline) {
		// Refund tokens since we won't wait past the caller's I/O deadline.
		b.tokens += float64(n)
		b.mu.Unlock()
		return os.ErrDeadlineExceeded
	}
	b.mu.Unlock()

	timer := time.NewTimer(waitDur)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-done:
		return net.ErrClosed
	}
}

// reqLimiter is a lightweight per-SID HTTP request QPS token bucket.
type reqLimiter struct {
	mu         sync.Mutex
	rate       float64 // req/s (<= 0 disables)
	burst      float64
	tokens     float64
	lastUpdate time.Time
}

func newReqLimiter(rps float64, burst int, now time.Time) *reqLimiter {
	if rps <= 0 {
		return &reqLimiter{lastUpdate: now}
	}
	if burst <= 0 {
		burst = int(math.Ceil(rps * 2))
		if burst < 1 {
			burst = 1
		}
	}
	return &reqLimiter{
		rate:       rps,
		burst:      float64(burst),
		tokens:     float64(burst),
		lastUpdate: now,
	}
}

func (r *reqLimiter) allow(now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rate <= 0 {
		return true
	}
	if elapsed := now.Sub(r.lastUpdate).Seconds(); elapsed > 0 {
		r.tokens += elapsed * r.rate
		if r.tokens > r.burst {
			r.tokens = r.burst
		}
		r.lastUpdate = now
	}
	if r.tokens < 1.0 {
		return false
	}
	r.tokens -= 1.0
	return true
}

type hourBucket struct {
	hour  int64
	bytes int64
}

// rolling24hCounter tracks traffic over the trailing 24 hourly buckets in fixed O(1) memory.
type rolling24hCounter struct {
	mu         sync.Mutex
	buckets    [24]hourBucket
	cachedHour int64
	cachedSum  int64
}

func (c *rolling24hCounter) recomputeSumLocked(curHour int64) int64 {
	var total int64
	for i := range c.buckets {
		b := c.buckets[i]
		if b.hour > 0 && curHour-b.hour >= 0 && curHour-b.hour < 24 {
			total += b.bytes
		}
	}
	c.cachedHour = curHour
	c.cachedSum = total
	return total
}

func (c *rolling24hCounter) add(n int64, now time.Time) int64 {
	if n <= 0 {
		return c.sum(now)
	}
	curHour := now.Unix() / 3600
	idx := int(curHour % 24)
	if idx < 0 {
		idx += 24
	}
	c.mu.Lock()
	if c.buckets[idx].hour != curHour {
		c.buckets[idx] = hourBucket{hour: curHour, bytes: n}
		total := c.recomputeSumLocked(curHour)
		c.mu.Unlock()
		return total
	}
	c.buckets[idx].bytes += n
	var total int64
	if c.cachedHour == curHour {
		c.cachedSum += n
		total = c.cachedSum
	} else {
		total = c.recomputeSumLocked(curHour)
	}
	c.mu.Unlock()
	return total
}

func (c *rolling24hCounter) sum(now time.Time) int64 {
	curHour := now.Unix() / 3600
	c.mu.Lock()
	if c.cachedHour == curHour && curHour > 0 {
		total := c.cachedSum
		c.mu.Unlock()
		return total
	}
	total := c.recomputeSumLocked(curHour)
	c.mu.Unlock()
	return total
}

func (c *rolling24hCounter) retryAfterSeconds(now time.Time) int {
	curHour := now.Unix() / 3600
	c.mu.Lock()
	var oldest int64
	for i := range c.buckets {
		b := c.buckets[i]
		if b.bytes > 0 && b.hour > 0 && curHour-b.hour >= 0 && curHour-b.hour < 24 {
			if oldest == 0 || b.hour < oldest {
				oldest = b.hour
			}
		}
	}
	c.mu.Unlock()
	if oldest == 0 {
		return 60
	}
	expireAt := (oldest + 24) * 3600
	wait := int(expireAt - now.Unix())
	if wait < 60 {
		return 60
	}
	if wait > 3600 {
		return 3600
	}
	return wait
}

type sidQuotaConfig struct {
	normalRate     int64
	normalBurst    int64
	dailySoftBytes int64
	dailyHardBytes int64
	throttledRate  int64
	throttledBurst int64
	rps            float64
	rpsBurst       int
}

// sidQuotaState holds per-SID anti-abuse state that persists across tunnel reconnects
// so an abusive gateway cannot reset its 24h traffic window by reconnecting.
type sidQuotaState struct {
	sid    string
	cfg    sidQuotaConfig
	logger *slog.Logger

	bw    *byteLimiter
	req   *reqLimiter
	daily rolling24hCounter

	lastActiveUnix atomic.Int64
	throttled      atomic.Bool
	hardCapped     atomic.Bool

	stateMu          sync.Mutex
	lastSoftWarnHour int64
	lastHardWarnHour int64
}

func newSIDQuotaState(sid string, cfg sidQuotaConfig, logger *slog.Logger, now time.Time) *sidQuotaState {
	st := &sidQuotaState{
		sid:    sid,
		cfg:    cfg,
		logger: logger,
		bw:     newByteLimiter(cfg.normalRate, cfg.normalBurst, now),
		req:    newReqLimiter(cfg.rps, cfg.rpsBurst, now),
	}
	st.lastActiveUnix.Store(now.Unix())
	return st
}

func (q *sidQuotaState) allowRequest(now time.Time) bool {
	q.lastActiveUnix.Store(now.Unix())
	return q.req.allow(now)
}

func (q *sidQuotaState) isHardCapped(now time.Time) bool {
	if q.cfg.dailyHardBytes <= 0 {
		return false
	}
	sum := q.daily.sum(now)
	q.syncThrottleState(sum, now)
	if sum >= q.cfg.dailyHardBytes {
		q.hardCapped.Store(true)
		q.logHardCapOncePerHour(sum, now)
		return true
	}
	q.hardCapped.Store(false)
	return false
}

func (q *sidQuotaState) batchThresholdBytes() int64 {
	thresh := int64(streamAccountBatchBytes)
	if q.cfg.dailySoftBytes > 0 && q.cfg.dailySoftBytes/4 < thresh {
		thresh = q.cfg.dailySoftBytes / 4
	}
	if q.cfg.dailyHardBytes > 0 && q.cfg.dailyHardBytes/4 < thresh {
		thresh = q.cfg.dailyHardBytes / 4
	}
	if q.cfg.normalBurst > 0 && q.cfg.normalBurst/4 < thresh {
		thresh = q.cfg.normalBurst / 4
	}
	if thresh < 1 {
		thresh = 1
	}
	return thresh
}

// accountOnly records residual per-stream bytes on close/EOF without blocking on bandwidth pacing.
func (q *sidQuotaState) accountOnly(n int64) {
	if q == nil || n <= 0 {
		return
	}
	now := time.Now()
	q.lastActiveUnix.Store(now.Unix())
	sum := q.daily.add(n, now)
	q.syncThrottleState(sum, now)
	if q.cfg.dailyHardBytes > 0 && sum >= q.cfg.dailyHardBytes {
		q.hardCapped.Store(true)
		q.logHardCapOncePerHour(sum, now)
	} else {
		q.hardCapped.Store(false)
	}
}

func (q *sidQuotaState) isSoftThrottled(now time.Time) (bool, int64) {
	sum := q.daily.sum(now)
	q.syncThrottleState(sum, now)
	if q.cfg.dailySoftBytes <= 0 {
		return false, sum
	}
	return sum >= q.cfg.dailySoftBytes, sum
}

func (q *sidQuotaState) retryAfterSeconds(now time.Time) int {
	return q.daily.retryAfterSeconds(now)
}

// accountAndPace meters transferred bytes, updates 24h soft/hard state, and paces bandwidth.
func (q *sidQuotaState) accountAndPace(n int64, done <-chan struct{}, deadline time.Time) error {
	if n <= 0 {
		return nil
	}
	now := time.Now()
	q.lastActiveUnix.Store(now.Unix())
	sum := q.daily.add(n, now)
	q.syncThrottleState(sum, now)
	if q.cfg.dailyHardBytes > 0 && sum >= q.cfg.dailyHardBytes {
		q.hardCapped.Store(true)
		q.logHardCapOncePerHour(sum, now)
		return errTunnelQuotaExceeded
	}
	q.hardCapped.Store(false)
	return q.bw.waitN(n, done, deadline)
}

func (q *sidQuotaState) syncThrottleState(sum int64, now time.Time) {
	if q.cfg.dailySoftBytes <= 0 || q.cfg.throttledRate <= 0 {
		return
	}
	wantThrottled := sum >= q.cfg.dailySoftBytes
	// Lock-free fast path: skip stateMu on steady-state chunks when throttle state hasn't flipped.
	if q.throttled.Load() == wantThrottled {
		return
	}
	q.stateMu.Lock()
	curThrottled := q.throttled.Load()
	shouldLog := false
	curHour := now.Unix() / 3600
	if wantThrottled && !curThrottled {
		q.throttled.Store(true)
		if q.lastSoftWarnHour != curHour {
			q.lastSoftWarnHour = curHour
			shouldLog = true
		}
	} else if !wantThrottled && curThrottled {
		q.throttled.Store(false)
	}
	q.stateMu.Unlock()

	if wantThrottled && !curThrottled {
		q.bw.setRate(q.cfg.throttledRate, q.cfg.throttledBurst, now)
		if shouldLog && q.logger != nil {
			q.logger.Warn("tunnel soft-throttled",
				"sid", q.sid,
				"bytes_24h_mb", round1(float64(sum)/(1024*1024)),
				"rate_kbps", q.cfg.throttledRate/1024,
			)
		}
	} else if !wantThrottled && curThrottled {
		q.bw.setRate(q.cfg.normalRate, q.cfg.normalBurst, now)
	}
}

func (q *sidQuotaState) logHardCapOncePerHour(sum int64, now time.Time) {
	curHour := now.Unix() / 3600
	q.stateMu.Lock()
	shouldLog := q.lastHardWarnHour != curHour
	if shouldLog {
		q.lastHardWarnHour = curHour
	}
	q.stateMu.Unlock()
	if shouldLog && q.logger != nil {
		q.logger.Warn("tunnel daily quota exceeded",
			"sid", q.sid,
			"bytes_24h_mb", round1(float64(sum)/(1024*1024)),
		)
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// maskIPForLog redacts the host portion of a normalized IPv4 or IPv6 /64 key for privacy-safe logs.
func maskIPForLog(ipKey string) string {
	s := strings.TrimSpace(ipKey)
	if s == "" {
		return "unknown"
	}
	if strings.Contains(s, ":") {
		// IPv6 keys are already /64 prefixes (e.g. "2001:db8:abcd:1234::/64"); mask last 32 bits of prefix.
		parts := strings.Split(s, ":")
		if len(parts) >= 3 {
			return parts[0] + ":" + parts[1] + "::/32"
		}
		return "ipv6"
	}
	parts := strings.Split(s, ".")
	if len(parts) == 4 {
		return parts[0] + "." + parts[1] + ".x.x"
	}
	return "redacted"
}

type ipQuotaConfig struct {
	dailySoftBytes int64
	dailyHardBytes int64
	throttledRate  int64
	throttledBurst int64
}

// ipQuotaState aggregates rolling 24h traffic across all SIDs registered from the same
// gateway source IP (IPv4 or IPv6 /64) so churning SIDs via re-pairing cannot bypass quotas.
type ipQuotaState struct {
	ipKey  string
	cfg    ipQuotaConfig
	logger *slog.Logger

	throttledBW *byteLimiter
	daily       rolling24hCounter

	lastActiveUnix atomic.Int64
	throttled      atomic.Bool
	hardCapped     atomic.Bool

	stateMu          sync.Mutex
	lastSoftWarnHour int64
	lastHardWarnHour int64
}

func newIPQuotaState(ipKey string, cfg ipQuotaConfig, logger *slog.Logger, now time.Time) *ipQuotaState {
	st := &ipQuotaState{
		ipKey:       ipKey,
		cfg:         cfg,
		logger:      logger,
		throttledBW: newByteLimiter(cfg.throttledRate, cfg.throttledBurst, now),
	}
	st.lastActiveUnix.Store(now.Unix())
	return st
}

func (q *ipQuotaState) batchThresholdBytes() int64 {
	thresh := int64(streamAccountBatchBytes)
	if q.cfg.dailySoftBytes > 0 && q.cfg.dailySoftBytes/4 < thresh {
		thresh = q.cfg.dailySoftBytes / 4
	}
	if q.cfg.dailyHardBytes > 0 && q.cfg.dailyHardBytes/4 < thresh {
		thresh = q.cfg.dailyHardBytes / 4
	}
	if thresh < 1 {
		thresh = 1
	}
	return thresh
}

func (q *ipQuotaState) isHardCapped(now time.Time) bool {
	if q == nil || q.cfg.dailyHardBytes <= 0 {
		return false
	}
	sum := q.daily.sum(now)
	q.syncThrottleState(sum, now)
	if sum >= q.cfg.dailyHardBytes {
		q.hardCapped.Store(true)
		q.logHardCapOncePerHour(sum, now)
		return true
	}
	q.hardCapped.Store(false)
	return false
}

func (q *ipQuotaState) isSoftThrottled(now time.Time) (bool, int64) {
	if q == nil {
		return false, 0
	}
	sum := q.daily.sum(now)
	q.syncThrottleState(sum, now)
	if q.cfg.dailySoftBytes <= 0 {
		return false, sum
	}
	return sum >= q.cfg.dailySoftBytes, sum
}

func (q *ipQuotaState) retryAfterSeconds(now time.Time) int {
	if q == nil {
		return 60
	}
	return q.daily.retryAfterSeconds(now)
}

func (q *ipQuotaState) accountOnly(n int64) {
	if q == nil || n <= 0 {
		return
	}
	now := time.Now()
	q.lastActiveUnix.Store(now.Unix())
	sum := q.daily.add(n, now)
	q.syncThrottleState(sum, now)
	if q.cfg.dailyHardBytes > 0 && sum >= q.cfg.dailyHardBytes {
		q.hardCapped.Store(true)
		q.logHardCapOncePerHour(sum, now)
	} else {
		q.hardCapped.Store(false)
	}
}

func (q *ipQuotaState) accountAndPace(n int64, done <-chan struct{}, deadline time.Time) error {
	if q == nil || n <= 0 {
		return nil
	}
	now := time.Now()
	q.lastActiveUnix.Store(now.Unix())
	sum := q.daily.add(n, now)
	q.syncThrottleState(sum, now)
	if q.cfg.dailyHardBytes > 0 && sum >= q.cfg.dailyHardBytes {
		q.hardCapped.Store(true)
		q.logHardCapOncePerHour(sum, now)
		return errTunnelQuotaExceeded
	}
	q.hardCapped.Store(false)
	if q.throttled.Load() && q.cfg.throttledRate > 0 {
		return q.throttledBW.waitN(n, done, deadline)
	}
	return nil
}

func (q *ipQuotaState) syncThrottleState(sum int64, now time.Time) {
	if q.cfg.dailySoftBytes <= 0 || q.cfg.throttledRate <= 0 {
		return
	}
	wantThrottled := sum >= q.cfg.dailySoftBytes
	if q.throttled.Load() == wantThrottled {
		return
	}
	q.stateMu.Lock()
	curThrottled := q.throttled.Load()
	shouldLog := false
	curHour := now.Unix() / 3600
	if wantThrottled && !curThrottled {
		q.throttled.Store(true)
		if q.lastSoftWarnHour != curHour {
			q.lastSoftWarnHour = curHour
			shouldLog = true
		}
	} else if !wantThrottled && curThrottled {
		q.throttled.Store(false)
	}
	q.stateMu.Unlock()

	if wantThrottled && !curThrottled {
		q.throttledBW.setRate(q.cfg.throttledRate, q.cfg.throttledBurst, now)
		if shouldLog && q.logger != nil {
			q.logger.Warn("gateway ip soft-throttled",
				"ip", maskIPForLog(q.ipKey),
				"bytes_24h_mb", round1(float64(sum)/(1024*1024)),
				"rate_kbps", q.cfg.throttledRate/1024,
			)
		}
	}
}

func (q *ipQuotaState) logHardCapOncePerHour(sum int64, now time.Time) {
	curHour := now.Unix() / 3600
	q.stateMu.Lock()
	shouldLog := q.lastHardWarnHour != curHour
	if shouldLog {
		q.lastHardWarnHour = curHour
	}
	q.stateMu.Unlock()
	if shouldLog && q.logger != nil {
		q.logger.Warn("gateway ip daily quota exceeded",
			"ip", maskIPForLog(q.ipKey),
			"bytes_24h_mb", round1(float64(sum)/(1024*1024)),
		)
	}
}

// isLegacyCFTunnelDomain returns true for legacy orange-cloud fallback domains
// (3-label r-<sid>.jiuge.space or r-<sid>.multigravity.app without a regional node subdomain).
func isLegacyCFTunnelDomain(domain string) bool {
	d := normalizeHost(domain)
	if !strings.HasPrefix(d, "r-") {
		return false
	}
	for _, suf := range []string{".jiuge.space", ".multigravity.app"} {
		if strings.HasSuffix(d, suf) {
			prefix := strings.TrimSuffix(d, suf)
			return prefix != "" && !strings.Contains(prefix, ".")
		}
	}
	return false
}

func isWebSocketUpgrade(r *http.Request) bool {
	if r == nil {
		return false
	}
	// RFC 6455 §4.1: WebSocket opening handshake must be GET with no request body,
	// Sec-WebSocket-Version: 13, and a non-empty Sec-WebSocket-Key.
	if r.Method != http.MethodGet {
		return false
	}
	if r.ContentLength > 0 || len(r.TransferEncoding) > 0 {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		return false
	}
	if strings.TrimSpace(r.Header.Get("Sec-WebSocket-Version")) != "13" ||
		strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key")) == "" {
		return false
	}
	for _, v := range r.Header.Values("Connection") {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), "upgrade") {
				return true
			}
		}
	}
	return false
}
