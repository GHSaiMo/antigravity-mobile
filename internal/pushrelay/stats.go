package pushrelay

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type pushRouteKind uint8

const (
	pushRouteUnknown pushRouteKind = iota
	pushRouteAPNsAlert
	pushRouteAPNsBackground
	pushRouteAPNsLiveActivity
	pushRouteFCM
)

func classifyPushRoute(path string) pushRouteKind {
	switch path {
	case "/v1/push/alert":
		return pushRouteAPNsAlert
	case "/v1/push/background":
		return pushRouteAPNsBackground
	case "/v1/push/live-activity":
		return pushRouteAPNsLiveActivity
	case "/v1/push/fcm":
		return pushRouteFCM
	default:
		return pushRouteUnknown
	}
}

type pushUpstreamKind uint8

const (
	pushUpstreamAPNs pushUpstreamKind = iota
	pushUpstreamFCM
)

// pushStatsSnapshot represents an immutable window snapshot emitted by periodic stats logging.
type pushStatsSnapshot struct {
	Window          time.Duration
	Total           int64
	APNsAlert       int64
	APNsBackground  int64
	APNsLiveAct     int64
	FCM             int64
	OK2xx           int64
	Coalesced200    int64
	RateLimited429  int64
	Err4xx          int64
	Err4xxLocal     int64
	Err4xxUpstream  int64
	Err4xxTop       string
	Err5xx          int64
	APNsUpstream    int64
	APNsAvgMs       int64
	APNsMaxMs       int64
	FCMUpstream     int64
	FCMAvgMs        int64
	FCMMaxMs        int64
	UptimeTotalReqs int64
}

type pushStatsCollector struct {
	apnsAlert      atomic.Int64
	apnsBackground atomic.Int64
	apnsLiveAct    atomic.Int64
	fcm            atomic.Int64

	ok2xx          atomic.Int64
	coalesced200   atomic.Int64
	rateLimited429 atomic.Int64
	err4xx         atomic.Int64
	err4xxLocal    atomic.Int64
	err4xxUpstream atomic.Int64
	err5xx         atomic.Int64

	apnsUpstreamCount atomic.Int64
	apnsUpstreamSumMs atomic.Int64
	apnsUpstreamMaxMs atomic.Int64

	fcmUpstreamCount atomic.Int64
	fcmUpstreamSumMs atomic.Int64
	fcmUpstreamMaxMs atomic.Int64

	uptimeTotal atomic.Int64

	mu            sync.Mutex
	windowStarted time.Time
	err4xxReasons map[string]int64
}

const maxErr4xxReasonKeys = 32

func newPushStatsCollector(now time.Time) *pushStatsCollector {
	return &pushStatsCollector{
		windowStarted: now,
		err4xxReasons: make(map[string]int64),
	}
}

func sanitizeStatReason(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "unknown"
	}
	var b strings.Builder
	limit := len(raw)
	if limit > 36 {
		limit = 36
	}
	b.Grow(limit)
	for i := 0; i < len(raw) && b.Len() < 36; i++ {
		c := raw[i]
		switch {
		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.':
			b.WriteByte(c)
		case c == ' ' || c == ':' || c == '/':
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "unknown"
	}
	return out
}

func (c *pushStatsCollector) record4xxReason(origin, reason string) {
	if origin != "apns" && origin != "fcm" {
		origin = "local"
	}
	key := origin + ":" + sanitizeStatReason(reason)
	c.mu.Lock()
	if c.err4xxReasons == nil {
		c.err4xxReasons = make(map[string]int64)
	}
	if _, ok := c.err4xxReasons[key]; !ok && len(c.err4xxReasons) >= maxErr4xxReasonKeys {
		key = origin + ":other"
	}
	c.err4xxReasons[key]++
	c.mu.Unlock()
}

func formatTop4xxReasons(reasons map[string]int64, limit int) string {
	if len(reasons) == 0 || limit <= 0 {
		return ""
	}
	type kv struct {
		k string
		v int64
	}
	items := make([]kv, 0, len(reasons))
	for k, v := range reasons {
		if v > 0 {
			items = append(items, kv{k: k, v: v})
		}
	}
	if len(items) == 0 {
		return ""
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].v != items[j].v {
			return items[i].v > items[j].v
		}
		return items[i].k < items[j].k
	})
	if len(items) > limit {
		items = items[:limit]
	}
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = fmt.Sprintf("%s:%d", it.k, it.v)
	}
	return strings.Join(parts, ",")
}

func (c *pushStatsCollector) recordRequest(kind pushRouteKind, status int, coalesced bool, errOrigin, errReason string) {
	if c == nil || kind == pushRouteUnknown {
		return
	}
	switch kind {
	case pushRouteAPNsAlert:
		c.apnsAlert.Add(1)
	case pushRouteAPNsBackground:
		c.apnsBackground.Add(1)
	case pushRouteAPNsLiveActivity:
		c.apnsLiveAct.Add(1)
	case pushRouteFCM:
		c.fcm.Add(1)
	}
	c.uptimeTotal.Add(1)

	switch {
	case status >= 200 && status < 300:
		if coalesced {
			c.coalesced200.Add(1)
		} else {
			c.ok2xx.Add(1)
		}
	case status == http.StatusTooManyRequests:
		c.rateLimited429.Add(1)
	case status >= 400 && status < 500:
		c.err4xx.Add(1)
		if errOrigin == "apns" || errOrigin == "fcm" {
			c.err4xxUpstream.Add(1)
		} else {
			c.err4xxLocal.Add(1)
		}
		c.record4xxReason(errOrigin, errReason)
	case status >= 500:
		c.err5xx.Add(1)
	}
}

func (c *pushStatsCollector) recordUpstream(kind pushUpstreamKind, elapsed time.Duration) {
	if c == nil {
		return
	}
	ms := elapsed.Milliseconds()
	if ms < 0 {
		ms = 0
	}
	switch kind {
	case pushUpstreamAPNs:
		c.apnsUpstreamCount.Add(1)
		c.apnsUpstreamSumMs.Add(ms)
		atomicMaxInt64(&c.apnsUpstreamMaxMs, ms)
	case pushUpstreamFCM:
		c.fcmUpstreamCount.Add(1)
		c.fcmUpstreamSumMs.Add(ms)
		atomicMaxInt64(&c.fcmUpstreamMaxMs, ms)
	}
}

func atomicMaxInt64(dst *atomic.Int64, val int64) {
	for {
		cur := dst.Load()
		if val <= cur {
			return
		}
		if dst.CompareAndSwap(cur, val) {
			return
		}
	}
}

func (c *pushStatsCollector) swapWindow(now time.Time) pushStatsSnapshot {
	c.mu.Lock()
	window := now.Sub(c.windowStarted)
	if window < 0 {
		window = 0
	}
	c.windowStarted = now
	prevReasons := c.err4xxReasons
	c.err4xxReasons = make(map[string]int64)
	c.mu.Unlock()

	apnsAlert := c.apnsAlert.Swap(0)
	apnsBg := c.apnsBackground.Swap(0)
	apnsLA := c.apnsLiveAct.Swap(0)
	fcm := c.fcm.Swap(0)

	apnsUpCount := c.apnsUpstreamCount.Swap(0)
	apnsUpSum := c.apnsUpstreamSumMs.Swap(0)
	apnsUpMax := c.apnsUpstreamMaxMs.Swap(0)

	fcmUpCount := c.fcmUpstreamCount.Swap(0)
	fcmUpSum := c.fcmUpstreamSumMs.Swap(0)
	fcmUpMax := c.fcmUpstreamMaxMs.Swap(0)

	var apnsAvg, fcmAvg int64
	if apnsUpCount > 0 {
		apnsAvg = apnsUpSum / apnsUpCount
	}
	if fcmUpCount > 0 {
		fcmAvg = fcmUpSum / fcmUpCount
	}

	return pushStatsSnapshot{
		Window:          window.Round(time.Second),
		Total:           apnsAlert + apnsBg + apnsLA + fcm,
		APNsAlert:       apnsAlert,
		APNsBackground:  apnsBg,
		APNsLiveAct:     apnsLA,
		FCM:             fcm,
		OK2xx:           c.ok2xx.Swap(0),
		Coalesced200:    c.coalesced200.Swap(0),
		RateLimited429:  c.rateLimited429.Swap(0),
		Err4xx:          c.err4xx.Swap(0),
		Err4xxLocal:     c.err4xxLocal.Swap(0),
		Err4xxUpstream:  c.err4xxUpstream.Swap(0),
		Err4xxTop:       formatTop4xxReasons(prevReasons, 5),
		Err5xx:          c.err5xx.Swap(0),
		APNsUpstream:    apnsUpCount,
		APNsAvgMs:       apnsAvg,
		APNsMaxMs:       apnsUpMax,
		FCMUpstream:     fcmUpCount,
		FCMAvgMs:        fcmAvg,
		FCMMaxMs:        fcmUpMax,
		UptimeTotalReqs: c.uptimeTotal.Load(),
	}
}

func (s *Server) logStatsSnapshot(snap pushStatsSnapshot, reason string) {
	if s == nil || s.logger == nil {
		return
	}
	args := []any{
		"window", snap.Window.String(),
		"total", snap.Total,
		"apns_alert", snap.APNsAlert,
		"apns_bg", snap.APNsBackground,
		"apns_la", snap.APNsLiveAct,
		"fcm", snap.FCM,
		"ok_2xx", snap.OK2xx,
		"coalesced_200", snap.Coalesced200,
		"rate_limited_429", snap.RateLimited429,
		"err_4xx", snap.Err4xx,
		"err_4xx_local", snap.Err4xxLocal,
		"err_4xx_upstream", snap.Err4xxUpstream,
		"err_5xx", snap.Err5xx,
		"apns_upstream", snap.APNsUpstream,
		"apns_avg_ms", snap.APNsAvgMs,
		"apns_max_ms", snap.APNsMaxMs,
		"fcm_upstream", snap.FCMUpstream,
		"fcm_avg_ms", snap.FCMAvgMs,
		"fcm_max_ms", snap.FCMMaxMs,
		"uptime_total", snap.UptimeTotalReqs,
	}
	if s.nodeName != "" {
		args = append([]any{"node", s.nodeName}, args...)
	}
	if snap.Err4xxTop != "" {
		args = append(args, "err_4xx_top", snap.Err4xxTop)
	}
	if reason != "" {
		args = append(args, "reason", reason)
	}
	s.logger.Info("push relay stats", args...)
}

// FlushStats swaps the current window counters and emits a single summary log line.
// When skipIfEmpty is true and no push requests occurred in the window, nothing is logged.
func (s *Server) FlushStats(skipIfEmpty bool, reason string) pushStatsSnapshot {
	if s == nil || s.stats == nil {
		return pushStatsSnapshot{}
	}
	snap := s.stats.swapWindow(s.nowFunc())
	if skipIfEmpty && snap.Total == 0 {
		return snap
	}
	s.logStatsSnapshot(snap, reason)
	return snap
}

// Close stops the periodic stats logger (if enabled), flushes any remaining non-empty window,
// and closes idle connections on any internally owned HTTP transport.
func (s *Server) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		if s.statsStopCh != nil {
			close(s.statsStopCh)
			<-s.statsDoneCh
		}
		if s.ownedTransport != nil {
			s.ownedTransport.CloseIdleConnections()
		}
	})
}

func (s *Server) startStatsLoop(interval time.Duration) {
	if interval <= 0 {
		return
	}
	s.statsStopCh = make(chan struct{})
	s.statsDoneCh = make(chan struct{})
	go func() {
		defer close(s.statsDoneCh)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.FlushStats(false, "periodic")
			case <-s.statsStopCh:
				s.FlushStats(true, "shutdown")
				return
			}
		}
	}()
}

type pushResponseTracker struct {
	http.ResponseWriter
	status    int
	coalesced bool
	errOrigin string
	errReason string
}

func (t *pushResponseTracker) WriteHeader(code int) {
	if t.status == 0 {
		t.status = code
	}
	t.ResponseWriter.WriteHeader(code)
}

func (t *pushResponseTracker) Write(p []byte) (int, error) {
	if t.status == 0 {
		t.status = http.StatusOK
	}
	return t.ResponseWriter.Write(p)
}

func (t *pushResponseTracker) Unwrap() http.ResponseWriter {
	return t.ResponseWriter
}

func markResponseCoalesced(w http.ResponseWriter) {
	if t, ok := w.(*pushResponseTracker); ok {
		t.coalesced = true
	}
}

func markResponseErrorReason(w http.ResponseWriter, origin, reason string) {
	if t, ok := w.(*pushResponseTracker); ok {
		t.errOrigin = origin
		t.errReason = reason
	}
}
