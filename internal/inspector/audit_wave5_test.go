package inspector

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuditWave5_LookupProcessDetailsEvictsDeadCachedPID(t *testing.T) {
	const deadPID = 2147482999
	if pidAlive(deadPID) {
		t.Skipf("unexpectedly alive synthetic PID %d", deadPID)
	}

	procDetailsCacheMu.Lock()
	procDetailsCache[deadPID] = cachedProcessDetails{
		details: ProcessDetails{
			ExecutablePath: "/stale/Antigravity",
			Version:        "1.2.3",
			CommandLine:    "/stale/Antigravity --csrf_token=abc",
		},
		expiresAt: time.Now().Add(30 * time.Second),
	}
	procDetailsCacheMu.Unlock()
	t.Cleanup(func() {
		procDetailsCacheMu.Lock()
		delete(procDetailsCache, deadPID)
		procDetailsCacheMu.Unlock()
	})

	if got := LookupProcessDetails(deadPID); got != (ProcessDetails{}) {
		t.Fatalf("LookupProcessDetails returned stale details for dead PID: %+v", got)
	}

	procDetailsCacheMu.RLock()
	_, stillCached := procDetailsCache[deadPID]
	procDetailsCacheMu.RUnlock()
	if stillCached {
		t.Fatal("expected dead PID entry to be evicted from procDetailsCache")
	}
}

func TestAuditWave5_InspectorStartIdempotent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var scans atomic.Int32
	insp := NewInspector(200 * time.Millisecond)
	insp.findCandidatesFn = func(context.Context) processScanResult {
		scans.Add(1)
		return processScanResult{}
	}
	t.Cleanup(insp.Stop)

	insp.Start()
	insp.Start()
	insp.Start()

	// Multiple Start() calls must execute only one initial scan (guarded by startOnce).
	if got := scans.Load(); got != 1 {
		t.Fatalf("expected exactly 1 initial scan across repeated Start() calls, got %d", got)
	}
}
