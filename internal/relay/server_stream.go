package relay

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
)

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

const (
	defaultSlotStallThreshold  = 4 * time.Second
	defaultSlotSuspectCooldown = 20 * time.Second
	defaultSlotProbeTimeout    = 4 * time.Second
)

var (
	slotStallThreshold  = defaultSlotStallThreshold
	slotSuspectCooldown = defaultSlotSuspectCooldown
	slotProbeTimeout    = defaultSlotProbeTimeout
)

// ServerConfig configures the mgy-relay reverse tunnel server.
type tunnelConn struct {
	slotID      string
	gen         string
	wsc         *wsNetConn
	session     *yamux.Session
	connectedAt time.Time
	ecoCapable  bool
	ecoMode     bool
	active      atomic.Int64

	// Slot health tracking prevents openStream's least-loaded sort from repeatedly
	// pinning new requests onto a half-open 0-load zombie yamux session.
	suspectUntilNs    atomic.Int64
	consecutiveStalls atomic.Int32
	probing           atomic.Bool
}

func (c *tunnelConn) isSuspect(nowNs int64) bool {
	return c.suspectUntilNs.Load() > nowNs
}

func (c *tunnelConn) markHealthy() {
	if c.suspectUntilNs.Load() != 0 {
		c.suspectUntilNs.Store(0)
	}
	if c.consecutiveStalls.Load() != 0 {
		c.consecutiveStalls.Store(0)
	}
}

func (c *tunnelConn) markSuspect(now time.Time, probeSession bool) {
	stalls := c.consecutiveStalls.Add(1)
	cooldown := slotSuspectCooldown
	if cooldown <= 0 {
		cooldown = defaultSlotSuspectCooldown
	}
	if stalls >= 2 {
		cooldown *= 2
	}
	until := now.Add(cooldown).UnixNano()
	for {
		cur := c.suspectUntilNs.Load()
		if cur >= until || c.suspectUntilNs.CompareAndSwap(cur, until) {
			break
		}
	}
	if probeSession {
		c.triggerLivenessProbe()
	}
}

// triggerLivenessProbe runs a single asynchronous yamux Ping on a suspect slot:
// if the transport answers PONG promptly, the suspect penalty is cleared immediately
// (avoiding false penalties when a client cancels a legitimately slow upstream RPC);
// if the Ping errors or times out, the dead session is closed so mgy reconnects it cleanly.
func (c *tunnelConn) triggerLivenessProbe() {
	if c == nil || c.session == nil || c.session.IsClosed() {
		return
	}
	if !c.probing.CompareAndSwap(false, true) {
		return
	}
	sess := c.session
	timeout := slotProbeTimeout
	if timeout <= 0 {
		timeout = defaultSlotProbeTimeout
	}
	go func() {
		defer c.probing.Store(false)
		done := make(chan error, 1)
		go func() {
			_, err := sess.Ping()
			done <- err
		}()
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case err := <-done:
			if err == nil {
				c.markHealthy()
			} else {
				_ = sess.Close()
			}
		case <-timer.C:
			_ = sess.Close()
		case <-sess.CloseChan():
		}
	}()
}

type trackedStreamConn struct {
	net.Conn
	tc        *tunnelConn
	quota     *sidQuotaState
	ipQuota   *ipQuotaState
	closed    chan struct{}
	closeOnce sync.Once

	openedAtNs      int64
	wroteBytes      atomic.Bool
	gotResponse     atomic.Bool
	preFirstByteErr atomic.Bool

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
	if n > 0 && !c.gotResponse.Load() {
		c.gotResponse.Store(true)
		if c.tc != nil {
			c.tc.markHealthy()
		}
	}
	if err != nil && !c.gotResponse.Load() && !errors.Is(err, io.EOF) {
		c.preFirstByteErr.Store(true)
	}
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

func (c *trackedStreamConn) noteWriteResult(n int, err error) {
	if n > 0 && !c.wroteBytes.Load() {
		c.wroteBytes.Store(true)
	}
	if err != nil && !c.gotResponse.Load() {
		c.preFirstByteErr.Store(true)
	}
}

func (c *trackedStreamConn) Write(p []byte) (int, error) {
	if (c.quota == nil && c.ipQuota == nil) || len(p) == 0 {
		if len(p) <= yamuxMaxWriteChunkBytes {
			n, err := c.Conn.Write(p)
			c.noteWriteResult(n, err)
			return n, err
		}
		written := 0
		for written < len(p) {
			end := written + yamuxMaxWriteChunkBytes
			if end > len(p) {
				end = len(p)
			}
			n, err := c.Conn.Write(p[written:end])
			written += n
			c.noteWriteResult(n, err)
			if err != nil {
				return written, err
			}
			if n == 0 {
				return written, io.ErrShortWrite
			}
		}
		return written, nil
	}
	dl := c.getWriteDeadline()
	thresh := c.effectiveBatchThreshold()
	// Fast path for small writes (< threshold) when neither SID nor IP is hard-capped:
	// write directly and batch byte accounting until >= threshold or idle flush.
	if int64(len(p)) < thresh && !c.isHardCappedFast() {
		n, err := c.Conn.Write(p)
		c.noteWriteResult(n, err)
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
		c.noteWriteResult(n, err)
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
		if c.tc != nil {
			c.tc.active.Add(-1)
			if !c.gotResponse.Load() && c.wroteBytes.Load() && c.tc.session != nil && !c.tc.session.IsClosed() {
				now := time.Now()
				stalled := c.openedAtNs > 0 && slotStallThreshold > 0 && time.Duration(now.UnixNano()-c.openedAtNs) >= slotStallThreshold
				if c.preFirstByteErr.Load() || stalled {
					c.tc.markSuspect(now, true)
				}
			}
		}
	})
	return c.Conn.Close()
}

type tunnelGroup struct {
	tenant       *relayTenant
	domain       string
	shortID      string
	ownerHash    string
	sem          chan struct{}
	quota        *sidQuotaState
	ipQuota      atomic.Pointer[ipQuotaState]
	proxy        *httputil.ReverseProxy
	maxStreamsIP int

	connectedAtUnix atomic.Int64
	lastStreamUnix  atomic.Int64
	businessStreams atomic.Int64
	ecoCapable      atomic.Bool
	evicted         atomic.Bool

	ipSemMu   sync.Mutex
	ipStreams map[string]int

	mu    sync.RWMutex
	conns []*tunnelConn
	rr    atomic.Uint64
}

func (g *tunnelGroup) lastActivityUnix() int64 {
	if last := g.lastStreamUnix.Load(); last > 0 {
		return last
	}
	return g.connectedAtUnix.Load()
}

func (g *tunnelGroup) recordBusinessStream(nowUnix int64) {
	g.lastStreamUnix.Store(nowUnix)
	g.businessStreams.Add(1)
}

func (g *tunnelGroup) activeStreamCount() int64 {
	g.mu.RLock()
	defer g.mu.RUnlock()
	var total int64
	for _, c := range g.conns {
		if c != nil && !c.session.IsClosed() {
			total += c.active.Load() + int64(c.session.NumStreams())
		}
	}
	return total
}

func (g *tunnelGroup) refreshEcoFlagsLocked() {
	eco := false
	for _, c := range g.conns {
		if c != nil && !c.session.IsClosed() && c.ecoCapable {
			eco = true
			break
		}
	}
	g.ecoCapable.Store(eco)
}

// snapshotConnState returns live connection count, eco capability, and whether all live
// connections explicitly declared eco standby mode.
func (g *tunnelGroup) snapshotConnState() (liveConns int, ecoCapable bool, allEcoMode bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	allEcoMode = true
	for _, c := range g.conns {
		if c == nil || c.session.IsClosed() {
			continue
		}
		liveConns++
		if c.ecoCapable {
			ecoCapable = true
		}
		if !c.ecoMode {
			allEcoMode = false
		}
	}
	if liveConns == 0 {
		allEcoMode = false
	}
	return liveConns, ecoCapable, allEcoMode
}

// closeWithIdleStandby gently evicts an eco-capable idle tunnel by sending RFC 6455
// close code 4000 (CloseCodeIdleStandby) before tearing down each yamux session.
func (g *tunnelGroup) closeWithIdleStandby(reason string) bool {
	if g == nil || !g.evicted.CompareAndSwap(false, true) {
		return false
	}
	g.mu.RLock()
	conns := append([]*tunnelConn(nil), g.conns...)
	g.mu.RUnlock()
	for _, c := range conns {
		if c == nil {
			continue
		}
		if c.wsc != nil {
			_ = c.wsc.CloseWithCode(CloseCodeIdleStandby, reason)
		}
		if c.session != nil {
			_ = c.session.Close()
		}
	}
	return true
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

// openStream selects live yamux connections preferring healthy slots over suspect/stalled
// slots, then least-loaded order (rotating ties across slots), and falls back across sibling
// slots automatically if a slot dies right before OpenStream.
func (g *tunnelGroup) openStream(ctx context.Context) (net.Conn, error) {
	type candidate struct {
		tc             *tunnelConn
		suspect        bool
		suspectUntilNs int64
		load           int64
		ord            int
	}

	nowNs := time.Now().UnixNano()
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
		susUntil := c.suspectUntilNs.Load()
		cands = append(cands, candidate{
			tc:             c,
			suspect:        susUntil > nowNs,
			suspectUntilNs: susUntil,
			load:           c.active.Load() + int64(c.session.NumStreams()),
			ord:            i,
		})
	}
	g.mu.RUnlock()

	if len(cands) == 0 {
		return nil, errGatewayOffline
	}
	if len(cands) > 1 {
		sort.Slice(cands, func(i, j int) bool {
			if cands[i].suspect != cands[j].suspect {
				return !cands[i].suspect
			}
			if cands[i].suspect && cands[i].suspectUntilNs != cands[j].suspectUntilNs {
				return cands[i].suspectUntilNs < cands[j].suspectUntilNs
			}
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
				Conn:       stream,
				tc:         cand.tc,
				quota:      g.quota,
				ipQuota:    g.ipQuota.Load(),
				closed:     make(chan struct{}),
				openedAtNs: time.Now().UnixNano(),
			}, nil
		}
		cand.tc.markSuspect(time.Now(), !cand.tc.session.IsClosed())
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
	if oh == "" || strings.HasSuffix(oh, ".") {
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
