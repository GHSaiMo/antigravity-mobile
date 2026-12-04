package proxy

import (
	"testing"
	"time"
)

func TestComputeCanonicalSummaryState_PriorityAndBuckets(t *testing.T) {
	now := time.Date(2026, 12, 5, 2, 0, 0, 0, time.UTC)
	recent := now.Add(-10 * time.Minute).Format(time.RFC3339)
	old30d := now.Add(-30 * 24 * time.Hour).Format(time.RFC3339)

	// 1. ACTION beats RUNNING and ERROR
	stAction := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_ERROR",
		"needsInput":       true,
		"actionKind":       ActionKindApproval,
		"hasError":         true,
		"hasRunningTasks":  true,
		"stepCount":        5,
		"lastModifiedTime": recent,
	}, 1, now)
	if stAction.ResolvedStatus != ResolvedStatusAction || stAction.TriageBucket != TriageBucketPending || stAction.ActiveTier != 0 {
		t.Fatalf("ACTION priority mismatch: %+v", stAction)
	}
	if stAction.IsUnread {
		t.Fatalf("ACTION conversation must not be marked unread")
	}

	// 2. Background command while main status IDLE -> RUNNING (isWorking=true, NOT unread!)
	stBg := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"hasRunningTasks":  true,
		"stepCount":        8,
		"lastModifiedTime": recent,
	}, 0, now)
	if stBg.ResolvedStatus != ResolvedStatusRunning || !stBg.IsWorking || stBg.TriageBucket != TriageBucketRunning || stBg.IsUnread || stBg.ActiveTier != 1 {
		t.Fatalf("background task state mismatch: %+v", stBg)
	}

	// 3. Unviewed recent (<14d) conversation -> Unread -> TriageBucketPending + ActiveTier 3
	stRecentUnread := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        4,
		"lastModifiedTime": recent,
	}, 0, now)
	if !stRecentUnread.IsUnread || stRecentUnread.TriageBucket != TriageBucketPending || stRecentUnread.ActiveTier != 3 {
		t.Fatalf("recent unviewed must be unread/pending/tier3: %+v", stRecentUnread)
	}

	// 4. Unviewed legacy (>14d) conversation -> NOT unread (cold-start protection) -> Completed + ActiveTier -1
	stLegacy := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        4,
		"lastModifiedTime": old30d,
	}, 0, now)
	if stLegacy.IsUnread || stLegacy.TriageBucket != TriageBucketCompleted || stLegacy.ActiveTier != -1 {
		t.Fatalf("legacy >14d unviewed must NOT explode unread: %+v", stLegacy)
	}

	// 5. Explicit markedAsUnread overrides >14d window
	stManualUnread := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        4,
		"lastModifiedTime": old30d,
		"annotations":      map[string]interface{}{"markedAsUnread": true},
	}, 0, now)
	if !stManualUnread.IsUnread || stManualUnread.TriageBucket != TriageBucketPending {
		t.Fatalf("explicit markedAsUnread must be unread/pending: %+v", stManualUnread)
	}

	// 6. Cancelled status preserved separately from IDLE
	stCancel := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_CANCELLED",
		"stepCount":        6,
		"lastModifiedTime": recent,
		"annotations":      map[string]interface{}{"lastUserViewTime": now.Format(time.RFC3339)},
	}, 0, now)
	if stCancel.ResolvedStatus != ResolvedStatusCancelled || stCancel.TriageBucket != TriageBucketCompleted {
		t.Fatalf("cancelled state mismatch: %+v", stCancel)
	}

	// 7. Queued read-idle gets ActiveTier 4
	stQueued := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"stepCount":        6,
		"lastModifiedTime": recent,
		"annotations":      map[string]interface{}{"lastUserViewTime": now.Format(time.RFC3339)},
	}, 2, now)
	if stQueued.ActiveTier != 4 || stQueued.QueuedCount != 2 {
		t.Fatalf("queued read-idle should be ActiveTier 4: %+v", stQueued)
	}

	// 8. Archived and subagents are always ActiveTier -1
	stArch := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_ERROR",
		"hasError":         true,
		"stepCount":        6,
		"lastModifiedTime": recent,
		"annotations":      map[string]interface{}{"archived": true},
	}, 0, now)
	if !stArch.IsArchived || stArch.ActiveTier != -1 {
		t.Fatalf("archived must be excluded from activeTier: %+v", stArch)
	}
}
