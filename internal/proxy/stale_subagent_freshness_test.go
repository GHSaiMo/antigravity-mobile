package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestEnrichRawTrajectoriesEntries_SkipsStaleSubagents(t *testing.T) {
	testutil.TempHome(t)
	now := time.Now().UTC()
	staleMod := now.Add(-14 * 24 * time.Hour).Format(time.RFC3339)
	freshMod := now.Add(-5 * time.Minute).Format(time.RFC3339)

	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					"parent-stale": map[string]any{
						"summary":          "Old Parent",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        4,
						"lastModifiedTime": staleMod,
					},
					"sub-stale-running": map[string]any{
						"summary":              "14d Stuck Running Subagent",
						"status":               "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":            2,
						"parentConversationId": "parent-stale",
						"lastModifiedTime":     staleMod,
					},
					"sub-stale-waiting": map[string]any{
						"summary":              "14d Stuck Waiting Subagent",
						"status":               "CASCADE_RUN_STATUS_IDLE",
						"stepCount":            2,
						"parentConversationId": "parent-stale",
						"waitingSteps":         []any{map[string]any{"stepIndex": 1}},
						"lastModifiedTime":     staleMod,
					},
					"parent-fresh": map[string]any{
						"summary":          "Fresh Parent",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        4,
						"lastModifiedTime": freshMod,
					},
					"sub-fresh-running": map[string]any{
						"summary":              "Fresh Running Subagent",
						"status":               "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":            2,
						"parentConversationId": "parent-fresh",
						"lastModifiedTime":     freshMod,
					},
					"sub-fresh-waiting": map[string]any{
						"summary":              "Fresh Waiting Subagent",
						"status":               "CASCADE_RUN_STATUS_WAITING_FOR_USER",
						"stepCount":            2,
						"parentConversationId": "parent-fresh",
						"waitingSteps":         []any{map[string]any{"stepIndex": 1}},
						"lastModifiedTime":     freshMod,
					},
				},
			})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	staleParent := resp.TrajectorySummaries["parent-stale"]
	if staleParent == nil {
		t.Fatal("missing parent-stale")
	}
	if staleParent["status"] != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("stale 14d subagents must NOT promote parent-stale to RUNNING, got status=%v", staleParent["status"])
	}
	if staleParent["hasRunningSubagents"] == true || staleParent["hasWaitingSubagents"] == true {
		t.Fatalf("stale 14d subagents must NOT leak running/waiting flags onto parent-stale: %+v", staleParent)
	}

	freshParent := resp.TrajectorySummaries["parent-fresh"]
	if freshParent == nil {
		t.Fatal("missing parent-fresh")
	}
	if freshParent["hasRunningSubagents"] != true || freshParent["hasWaitingSubagents"] != true {
		t.Fatalf("fresh active/waiting subagents must still propagate onto parent-fresh: %+v", freshParent)
	}
}

func TestSubagentInteractions_IgnoresStaleDeadChildOnResumedParent(t *testing.T) {
	testutil.TempHome(t)
	now := time.Now().UTC()
	staleMod := now.Add(-14 * 24 * time.Hour).Format(time.RFC3339)
	freshMod := now.Add(-2 * time.Minute).Format(time.RFC3339)

	const (
		parentStale = "cid-parent-resumed-today"
		childStale  = "cid-child-dead-14d"
		parentFresh = "cid-parent-fresh-active"
		childFresh  = "cid-child-fresh-waiting"
	)
	for _, cid := range []string{parentStale, childStale, parentFresh, childFresh} {
		ClearTrajectoryCache(cid)
		id := cid
		t.Cleanup(func() { ClearTrajectoryCache(id) })
	}

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"trajectorySummaries": map[string]any{
					parentStale: map[string]any{
						"summary":          "Resumed Parent",
						"status":           "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":        4,
						"lastModifiedTime": freshMod,
					},
					childStale: map[string]any{
						"summary":              "14d Dead Child",
						"status":               "CASCADE_RUN_STATUS_IDLE",
						"stepCount":            2,
						"parentConversationId": parentStale,
						"waitingSteps":         []any{map[string]any{"stepIndex": 1}},
						"lastModifiedTime":     staleMod,
					},
					parentFresh: map[string]any{
						"summary":          "Fresh Parent",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        2,
						"lastModifiedTime": freshMod,
					},
					childFresh: map[string]any{
						"summary":              "Fresh Waiting Child",
						"status":               "CASCADE_RUN_STATUS_RUNNING",
						"stepCount":            2,
						"parentConversationId": parentFresh,
						"waitingSteps":         []any{map[string]any{"stepIndex": 1}},
						"lastModifiedTime":     freshMod,
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.CascadeID {
			case parentStale:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status": "CASCADE_RUN_STATUS_RUNNING", "numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": parentStale, "cascadeId": parentStale,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type": "CORTEX_STEP_TYPE_INVOKE_SUBAGENT", "status": "CORTEX_STEP_STATUS_DONE",
								"invokeSubagent": map[string]any{
									"subagents": []any{map[string]any{"typeName": "browser", "role": "Old Browser"}},
									"results":   []any{map[string]any{"conversationId": childStale}},
								},
							},
						},
					},
				})
			case childStale:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status": "CASCADE_RUN_STATUS_IDLE", "numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": childStale, "cascadeId": childStale,
						"metadata": map[string]any{"parentConversationId": parentStale},
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
								"status":               "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "echo stale-zombie"}},
							},
						},
					},
				})
			case parentFresh:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status": "CASCADE_RUN_STATUS_IDLE", "numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": parentFresh, "cascadeId": parentFresh,
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type": "CORTEX_STEP_TYPE_INVOKE_SUBAGENT", "status": "CORTEX_STEP_STATUS_RUNNING",
								"invokeSubagent": map[string]any{
									"subagents": []any{map[string]any{"typeName": "browser", "role": "Fresh Browser"}},
									"results":   []any{map[string]any{"conversationId": childFresh}},
								},
							},
						},
					},
				})
			case childFresh:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status": "CASCADE_RUN_STATUS_RUNNING", "numTotalSteps": 2,
					"trajectory": map[string]any{
						"trajectoryId": childFresh, "cascadeId": childFresh,
						"metadata": map[string]any{"parentConversationId": parentFresh},
						"steps": []any{
							map[string]any{"type": "CORTEX_STEP_TYPE_USER_INPUT", "status": "CORTEX_STEP_STATUS_DONE"},
							map[string]any{
								"type":                 "CORTEX_STEP_TYPE_RUN_COMMAND",
								"status":               "CORTEX_STEP_STATUS_WAITING",
								"requestedInteraction": map[string]any{"runCommand": map[string]any{"commandLine": "echo fresh-live"}},
							},
						},
					},
				})
			default:
				http.NotFound(w, r)
			}
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// Warm the trajectories index so parseSingleSummaryEntry populates LastModified.
	port, token := p.ActiveUpstream()
	idx, err := p.fetchAllTrajectoriesIndex(context.Background(), port, token)
	if err != nil || idx == nil {
		t.Fatalf("fetchAllTrajectoriesIndex: %v", err)
	}
	if idx.liveByID[childStale].LastModified.IsZero() {
		t.Fatal("expected parseSingleSummaryEntry to populate subagentLive.LastModified")
	}

	// 1. Resumed parent must NOT bubble the 14d dead child's waiting step!
	staleDet, err := p.FetchTrajectoryDetails(parentStale, 0)
	if err != nil || staleDet == nil {
		t.Fatalf("FetchTrajectoryDetails(parentStale): %v", err)
	}
	if staleDet.PendingInteraction != nil {
		t.Fatalf("expected 14d dead child interaction NOT to bubble onto resumed parent, got %+v", staleDet.PendingInteraction)
	}
	for _, sa := range staleDet.Subagents {
		if sa.ConversationID == childStale && (sa.Waiting || sa.Status == subagentStatusRunning) {
			t.Fatalf("expected 14d dead child to report done/not-waiting in applyLive, got %+v", sa)
		}
	}

	// 2. Fresh waiting child MUST still bubble cleanly onto parentFresh!
	freshDet, err := p.FetchTrajectoryDetails(parentFresh, 0)
	if err != nil || freshDet == nil {
		t.Fatalf("FetchTrajectoryDetails(parentFresh): %v", err)
	}
	if freshDet.PendingInteraction == nil || freshDet.PendingInteraction.SourceCascadeID != childFresh {
		t.Fatalf("expected fresh waiting child interaction to bubble onto parentFresh, got %+v", freshDet.PendingInteraction)
	}
}

func TestSwarmActivity_IgnoresStaleRunningWorker(t *testing.T) {
	home := testutil.TempHome(t)
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	staleTime := now.Add(-14 * 24 * time.Hour)
	freshTime := now.Add(-2 * time.Hour)

	const (
		coordID       = "cas-swarm-stale-run-coord"
		staleWorkerID = "11111111-1111-1111-1111-111111111111"
		freshWorkerID = "22222222-2222-2222-2222-222222222222"
	)
	antigravityDir := filepath.Join(home, ".gemini", "antigravity")
	swarmDir := filepath.Join(antigravityDir, "brain", coordID, ".system_generated", "swarm")
	if err := os.MkdirAll(swarmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	membersPath := filepath.Join(swarmDir, "members.json")
	membersJSON := `{
		"title": "Stale vs Fresh Running Worker",
		"members": {
			"coordinator": {"conversation_id": "` + coordID + `", "role": "coordinator", "wake_mode": "mentions", "killed": false},
			"stale-worker": {"conversation_id": "` + staleWorkerID + `", "role": "worker", "wake_mode": "working", "killed": false},
			"fresh-worker": {"conversation_id": "` + freshWorkerID + `", "role": "worker", "wake_mode": "working", "killed": false}
		}
	}`
	if err := os.WriteFile(membersPath, []byte(membersJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(membersPath, staleTime, staleTime)

	// Give freshWorkerID a recent transcript mtime (2h ago) so workerFreshRef stays fresh even if upstream modTime is old.
	freshLogDir := filepath.Join(antigravityDir, "brain", freshWorkerID, ".system_generated", "logs")
	if err := os.MkdirAll(freshLogDir, 0o755); err != nil {
		t.Fatal(err)
	}
	freshTranscript := filepath.Join(freshLogDir, "transcript.jsonl")
	if err := os.WriteFile(freshTranscript, []byte(`{"role":"assistant"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(freshTranscript, freshTime, freshTime)

	// 1. Only stale-worker is RUNNING (14d old) -> must NOT count as WorkingWorkerCount.
	stStale := inspectSwarmActivityForWatcherInDirs(
		[]string{antigravityDir},
		coordID,
		map[string]string{staleWorkerID: "CASCADE_RUN_STATUS_RUNNING", freshWorkerID: "CASCADE_RUN_STATUS_IDLE"},
		nil,
		map[string]time.Time{staleWorkerID: staleTime, freshWorkerID: staleTime},
		now,
	)
	if stStale == nil || !stStale.HasSwarm {
		t.Fatalf("expected HasSwarm=true, got %+v", stStale)
	}
	if stStale.WorkingWorkerCount != 0 || stStale.IsActivelyWorking() {
		t.Fatalf("14d stuck RUNNING swarm worker must NOT count as actively working, got %+v", stStale)
	}

	// 2. fresh-worker is RUNNING with recent transcript write (2h ago) -> MUST count as WorkingWorkerCount=1.
	stFresh := inspectSwarmActivityForWatcherInDirs(
		[]string{antigravityDir},
		coordID,
		map[string]string{staleWorkerID: "CASCADE_RUN_STATUS_RUNNING", freshWorkerID: "CASCADE_RUN_STATUS_RUNNING"},
		nil,
		map[string]time.Time{staleWorkerID: staleTime, freshWorkerID: staleTime},
		now,
	)
	if stFresh == nil || stFresh.WorkingWorkerCount != 1 || !stFresh.IsActivelyWorking() {
		t.Fatalf("expected 1 actively working swarm worker (fresh transcript), got %+v", stFresh)
	}
}
