package notifier

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

const defaultPushRelayFailoverCooldown = 2 * time.Minute

// relayFailover coordinates automatic failover from the primary push relay
// (GCP dual-node pool at push.multigravity.app) to the standby Cloudflare Worker
// fallback (push-cf.multigravity.app).
//
// Failover is triggered ONLY on transport errors or gateway/origin outage status codes
// (502, 503, 504, 520-526). It NEVER fails over on 4xx / 429 rate-limit responses so
// abusive traffic cannot spill onto the Cloudflare Workers free tier.
type relayFailover struct {
	mu            sync.Mutex
	primaryURL    string
	fallbackURL   string
	fallbackUntil time.Time
	cooldown      time.Duration
	nowFunc       func() time.Time
}

func newRelayFailover(primaryURL, fallbackURL string, nowFunc func() time.Time) *relayFailover {
	p := strings.TrimRight(strings.TrimSpace(primaryURL), "/")
	fb := strings.TrimRight(strings.TrimSpace(fallbackURL), "/")
	if fb == p {
		fb = ""
	}
	if nowFunc == nil {
		nowFunc = time.Now
	}
	return &relayFailover{
		primaryURL:  p,
		fallbackURL: fb,
		cooldown:    defaultPushRelayFailoverCooldown,
		nowFunc:     nowFunc,
	}
}

func (rf *relayFailover) setNowFunc(fn func() time.Time) {
	if rf == nil {
		return
	}
	rf.mu.Lock()
	if fn != nil {
		rf.nowFunc = fn
	} else {
		rf.nowFunc = time.Now
	}
	rf.mu.Unlock()
}

func (rf *relayFailover) setCooldown(d time.Duration) {
	if rf == nil || d <= 0 {
		return
	}
	rf.mu.Lock()
	rf.cooldown = d
	rf.mu.Unlock()
}

func (rf *relayFailover) setFallbackURL(raw string) {
	if rf == nil {
		return
	}
	fb := strings.TrimRight(strings.TrimSpace(raw), "/")
	rf.mu.Lock()
	if fb == rf.primaryURL {
		fb = ""
	}
	rf.fallbackURL = fb
	rf.fallbackUntil = time.Time{}
	rf.mu.Unlock()
}

func (rf *relayFailover) getFallbackURL() string {
	if rf == nil {
		return ""
	}
	rf.mu.Lock()
	defer rf.mu.Unlock()
	return rf.fallbackURL
}

func (rf *relayFailover) getPrimaryURL() string {
	if rf == nil {
		return ""
	}
	rf.mu.Lock()
	defer rf.mu.Unlock()
	return rf.primaryURL
}

func (rf *relayFailover) nowLocked() time.Time {
	if rf.nowFunc != nil {
		return rf.nowFunc()
	}
	return time.Now()
}

// candidateBaseURLs returns the ordered relay base URLs to try for the next push request.
// During normal operation it returns [primary, fallback] (or [primary] if fallback is disabled).
// While inside the failover cooldown after a primary outage, it returns [fallback, primary] so
// subsequent pushes avoid paying the primary timeout penalty until cooldown expires.
func (rf *relayFailover) candidateBaseURLs() []string {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	if rf.fallbackURL == "" || rf.fallbackURL == rf.primaryURL {
		return []string{rf.primaryURL}
	}
	if !rf.fallbackUntil.IsZero() && rf.nowLocked().Before(rf.fallbackUntil) {
		return []string{rf.fallbackURL, rf.primaryURL}
	}
	return []string{rf.primaryURL, rf.fallbackURL}
}

func (rf *relayFailover) markPrimaryFailed() {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	if rf.fallbackURL == "" {
		return
	}
	cd := rf.cooldown
	if cd <= 0 {
		cd = defaultPushRelayFailoverCooldown
	}
	rf.fallbackUntil = rf.nowLocked().Add(cd)
}

func (rf *relayFailover) markPrimaryHealthy() {
	rf.mu.Lock()
	defer rf.mu.Unlock()
	rf.fallbackUntil = time.Time{}
}

// isFailoverStatus reports whether an HTTP status code from a push relay indicates
// node/origin unavailability eligible for automatic failover to the backup relay.
// Client errors (4xx, including 429 rate limits) and redirects (3xx) are NEVER eligible.
func isFailoverStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusBadGateway, // 502
		http.StatusServiceUnavailable, // 503
		http.StatusGatewayTimeout,     // 504
		520, 521, 522, 523, 524, 525, 526:
		return true
	default:
		return false
	}
}
