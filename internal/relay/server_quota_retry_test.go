package relay

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestTunnelGroup_ErrorHandlerUsesIPQuotaRetryAfter(t *testing.T) {
	srv := &Server{
		cfg: ServerConfig{
			MaxStreamsPerTunnel:      8,
			MaxStreamsPerIPPerTunnel: 4,
		},
	}
	now := time.Now()
	claims := &TokenClaims{
		Domain:    "r-deadbeef.example.com",
		ShortID:   "deadbeef",
		OwnerHash: "ownerhash",
	}

	// Case 1: Only ipQuota is configured and hard-capped (g.quota == nil).
	ipQuota := newIPQuotaState("198.51.100.1", ipQuotaConfig{dailyHardBytes: 100}, nil, now)
	ipQuota.accountOnly(200)
	if !ipQuota.isHardCapped(now) {
		t.Fatal("expected ipQuota to be hard-capped")
	}

	g := srv.newTunnelGroupWithQuota(claims, nil)
	g.ipQuota.Store(ipQuota)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://r-deadbeef.example.com/healthz", nil)
	g.proxy.ErrorHandler(rr, req, errTunnelQuotaExceeded)

	if rr.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rr.Code)
	}
	retryHdr := rr.Header().Get("Retry-After")
	retrySec, err := strconv.Atoi(retryHdr)
	if err != nil || retrySec <= 0 {
		t.Fatalf("Retry-After = %q (parsed=%d err=%v), want positive seconds from ipQuota", retryHdr, retrySec, err)
	}

	// Case 2: Both sidQuota (uncapped) and ipQuota (hard-capped) configured -> Retry-After reflects ipQuota.
	sidQuota := newSIDQuotaState("deadbeef", sidQuotaConfig{dailyHardBytes: 10 << 20}, nil, now)
	g2 := srv.newTunnelGroupWithQuota(claims, sidQuota)
	g2.ipQuota.Store(ipQuota)

	rr2 := httptest.NewRecorder()
	g2.proxy.ErrorHandler(rr2, req, errTunnelQuotaExceeded)

	if rr2.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rr2.Code)
	}
	retrySec2, err := strconv.Atoi(rr2.Header().Get("Retry-After"))
	if err != nil || retrySec2 <= 0 {
		t.Fatalf("Retry-After = %q (parsed=%d err=%v), want positive seconds from hard-capped ipQuota", rr2.Header().Get("Retry-After"), retrySec2, err)
	}
}
