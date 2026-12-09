package pushrelay

import (
	"net/http"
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
}

func newPushStatsCollector(now time.Time) *pushStatsCollector {
	return &pushStatsCollector{
		windowStarted: now,
	}
}

func (c *pushStatsCollector) recordRequest(kind pushRouteKind, status int, coalesced bool) {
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

// Close stops the periodic stats logger (if enabled) and flushes any remaining non-empty window.
func (s *Server) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		if s.statsStopCh != nil {
			close(s.statsStopCh)
			<-s.statsDoneCh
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
