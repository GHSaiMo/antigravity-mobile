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
	now := time.Now().UTC()
	perID := make(map[string]json.RawMessage)
	// Add 10 read+idle tasks (must NOT consume prewarm slots!)
	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("read-idle-%02d", i)
		mod := now.Add(-time.Duration(i+1) * time.Minute).Format(time.RFC3339)
		view := now.Format(time.RFC3339)
		perID[id] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":%d,"lastModifiedTime":%q,"annotations":{"lastUserViewTime":%q}}`, i+1, mod, view))
	}
	// Add 2 recent unread idle tasks (ActiveTier 3 -> priority 2)
	for i := 0; i < 2; i++ {
		id := fmt.Sprintf("unread-%02d", i)
		mod := now.Add(-time.Duration(i+1) * time.Minute).Format(time.RFC3339)
		perID[id] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":5,"lastModifiedTime":%q}`, mod))
	}
	// Add 3 running tasks (ActiveTier 1 -> priority 4)
	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("run-%02d", i)
		mod := now.Add(-time.Duration(i+1) * time.Minute).Format(time.RFC3339)
		perID[id] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":10,"lastModifiedTime":%q}`, mod))
	}
	// Add 2 needsInput tasks (ActiveTier 0 -> priority 5, highest!)
	for i := 0; i < 2; i++ {
		id := fmt.Sprintf("action-%02d", i)
		mod := now.Add(-time.Duration(i+1) * time.Minute).Format(time.RFC3339)
		perID[id] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","needsInput":true,"stepCount":8,"lastModifiedTime":%q}`, mod))
	}
	// Add archived via annotations.archived, archived via top-level, and a subagent (ALL must be excluded!)
	perID["archived-ann"] = json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":99,"lastModifiedTime":"2026-12-05T00:59:00Z","annotations":{"archived":true}}`)
	perID["archived-top"] = json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","archived":true,"stepCount":99,"lastModifiedTime":"2026-12-05T00:59:00Z"}`)
	perID["subagent-run"] = json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","parentConversationId":"root-1","stepCount":12,"lastModifiedTime":"2026-12-05T00:59:00Z"}`)

	got := selectTopPrewarmCandidates(perID, ActiveTasksPrewarmTopN)
	// Strictly 2 action + 3 running + 2 unread = 7 (read-idle, archived, subagent excluded!)
	if len(got) != 7 {
		t.Fatalf("got %d candidates, want 7 (excluding read-idle, archived, subagents): %+v", len(got), got)
	}
	for _, c := range got {
		if c.id == "archived-ann" || c.id == "archived-top" || c.id == "subagent-run" {
			t.Fatalf("excluded cascade %s must not be selected for prewarm", c.id)
		}
	}
	// First 2 must be priority 5 (ACTION), next 3 priority 4 (RUNNING), last 2 priority 2 (UNREAD)
	for i := 0; i < 2; i++ {
		if got[i].priority != 5 {
			t.Fatalf("got[%d] (%s) priority = %d, want 5", i, got[i].id, got[i].priority)
		}
	}
	for i := 2; i < 5; i++ {
		if got[i].priority != 4 {
			t.Fatalf("got[%d] (%s) priority = %d, want 4", i, got[i].id, got[i].priority)
		}
	}
	for i := 5; i < 7; i++ {
		if got[i].priority != 2 {
			t.Fatalf("got[%d] (%s) priority = %d, want 2", i, got[i].id, got[i].priority)
		}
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
