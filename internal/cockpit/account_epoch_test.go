package cockpit

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// QA-5: Verifies AccountEpoch isolates concurrent pre-switch quota reads from poisoning
// quotaCacheByEmail after a switch, and markCachedFallback exposes is_stale=true in JSON.
func TestQA5_AccountEpochPreventsSwitchRacePoisoningAndExposesIsStale(t *testing.T) {
	InvalidateQuotaCache()
	t.Cleanup(InvalidateQuotaCache)

	oldEpoch := CurrentAccountEpoch()
	newEpoch := BumpAccountEpoch()
	if newEpoch != oldEpoch+1 {
		t.Fatalf("expected epoch %d, got %d", oldEpoch+1, newEpoch)
	}

	staleResp := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			ID:    "old-acc",
			Email: "old@example.com",
		},
		AccountEpoch: oldEpoch,
	}
	// Late in-flight write from oldEpoch MUST be rejected so it cannot poison the new epoch's cache
	if ok := writeQuotaCacheIfEpoch("shared@example.com", oldEpoch, staleResp, 10*time.Second); ok {
		t.Fatalf("expected oldEpoch write to be rejected after BumpAccountEpoch")
	}

	quotaCacheMu.RLock()
	_, poisoned := quotaCacheByEmail["shared@example.com"]
	quotaCacheMu.RUnlock()
	if poisoned {
		t.Fatalf("quotaCacheByEmail was poisoned by stale pre-switch epoch")
	}

	freshResp := &CockpitQuotaResponse{
		CurrentAccount: &AccountQuota{
			ID:    "new-acc",
			Email: "new@example.com",
		},
		AccountEpoch: newEpoch,
	}
	if ok := writeQuotaCacheIfEpoch("shared@example.com", newEpoch, freshResp, 10*time.Second); !ok {
		t.Fatalf("expected current epoch write to succeed")
	}

	// Verify markCachedFallback exposes is_stale=true in JSON while keeping IsCachedFallback=true internally
	fallback := markCachedFallback(&QuotaMetric{
		RemainingFraction: 0.12,
		RemainingPercent:  12,
	})
	if !fallback.IsCachedFallback || !fallback.IsStale {
		t.Fatalf("expected IsCachedFallback=true and IsStale=true, got %+v", fallback)
	}
	raw, err := json.Marshal(fallback)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"is_stale":true`) {
		t.Fatalf("expected JSON to include is_stale=true, got %s", string(raw))
	}
}

func TestAccountEpochInitialSeedMonotonicAcrossRestarts(t *testing.T) {
	const jsMaxSafeInt uint64 = 9_007_199_254_740_991

	cur := CurrentAccountEpoch()
	if cur < 1_000_000_000_000 {
		t.Fatalf("expected startup accountEpoch to be seeded from unix ms (>=1e12), got %d", cur)
	}
	if cur >= jsMaxSafeInt {
		t.Fatalf("accountEpoch %d exceeds JS Number.MAX_SAFE_INTEGER", cur)
	}

	t1 := time.Date(2026, 12, 22, 9, 46, 25, 0, time.UTC)
	t2 := time.Date(2026, 12, 22, 9, 47, 5, 0, time.UTC)
	e1 := initialAccountEpoch(t1)
	e2 := initialAccountEpoch(t2)
	if e2 <= e1 {
		t.Fatalf("expected restart seed at %v (%d) to exceed earlier boot (%d)", t2, e2, e1)
	}
	if clamped := initialAccountEpoch(time.Unix(-10, 0)); clamped != 1 {
		t.Fatalf("expected pre-1970 clock to clamp to 1, got %d", clamped)
	}
}
