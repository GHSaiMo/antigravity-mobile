package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSelectTopPrewarmCandidates_PrioritizesActiveAndExcludesArchived(t *testing.T) {
	perID := make(map[string]json.RawMessage)
	// Add 15 idle recent tasks
	for i := 0; i < 15; i++ {
		id := fmt.Sprintf("idle-%02d", i)
		perID[id] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":%d,"lastModifiedTime":"2026-12-05T00:%02d:00Z"}`, i+1, i))
	}
	// Add 3 running tasks
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("run-%02d", i)
		perID[id] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":10,"lastModifiedTime":"2026-12-04T23:%02d:00Z"}`, i))
	}
	// Add 2 waiting-for-user tasks
	for i := 0; i < 2; i++ {
		id := fmt.Sprintf("wait-%02d", i)
		perID[id] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_WAITING_FOR_USER","stepCount":8,"lastModifiedTime":"2026-12-04T22:%02d:00Z"}`, i))
	}
	// Add an archived running task (must be excluded)
	perID["archived-run"] = json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","archived":true,"stepCount":99,"lastModifiedTime":"2026-12-05T00:59:00Z"}`)

	got := selectTopPrewarmCandidates(perID, ActiveTasksPrewarmTopN)
	if len(got) != ActiveTasksPrewarmTopN {
		t.Fatalf("got %d candidates, want %d", len(got), ActiveTasksPrewarmTopN)
	}
	for _, c := range got {
		if c.id == "archived-run" {
			t.Fatalf("archived cascade must not be selected for prewarm")
		}
	}
	// First 3 must be priority 3 (running), next 2 must be priority 2 (waiting), remaining 5 priority 1 (newest idle)
	for i := 0; i < 3; i++ {
		if got[i].priority != 3 {
			t.Fatalf("got[%d] (%s) priority = %d, want 3", i, got[i].id, got[i].priority)
		}
	}
	for i := 3; i < 5; i++ {
		if got[i].priority != 2 {
			t.Fatalf("got[%d] (%s) priority = %d, want 2", i, got[i].id, got[i].priority)
		}
	}
	if got[5].id != "idle-14" {
		t.Fatalf("expected newest idle task idle-14 at index 5, got %s", got[5].id)
	}
}

func TestActivePrewarmCoordinator_RateLimitsAndDedupesSignature(t *testing.T) {
	coord := newActivePrewarmCoordinator()
	var currentConc atomic.Int32
	var maxConc atomic.Int32
	var mu sync.Mutex
	warmed := make(map[string]int)
	var wg sync.WaitGroup
	wg.Add(10)

	coord.warmFuncTest = func(ctx context.Context, cascadeID string) {
		defer wg.Done()
		c := currentConc.Add(1)
		for {
			prev := maxConc.Load()
			if c <= prev || maxConc.CompareAndSwap(prev, c) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
		currentConc.Add(-1)
		mu.Lock()
		warmed[cascadeID]++
		mu.Unlock()
	}

	perID := make(map[string]json.RawMessage)
	for i := 0; i < 20; i++ {
		id := fmt.Sprintf("task-%02d", i)
		perID[id] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":%d,"lastModifiedTime":"2026-12-05T00:%02d:00Z"}`, i+1, i))
	}

	p := &Proxy{}
	p.scheduleActiveTasksPrewarmWithCoord(coord, perID)
	wg.Wait()

	if maxConc.Load() > activePrewarmMaxConcurrency {
		t.Fatalf("max concurrency %d exceeded cap %d", maxConc.Load(), activePrewarmMaxConcurrency)
	}
	mu.Lock()
	totalWarmed := len(warmed)
	mu.Unlock()
	if totalWarmed != 10 {
		t.Fatalf("expected exactly Top 10 warmed, got %d", totalWarmed)
	}

	// Re-running with identical signatures after sweep gap must NOT re-warm unchanged tasks.
	coord.mu.Lock()
	coord.lastSweepAt = time.Now().Add(-10 * time.Second)
	coord.mu.Unlock()
	coord.warmFuncTest = func(ctx context.Context, cascadeID string) {
		t.Errorf("unchanged cascade %s should not be re-warmed", cascadeID)
	}
	p.scheduleActiveTasksPrewarmWithCoord(coord, perID)
}
