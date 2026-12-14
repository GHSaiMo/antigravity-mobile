package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
	"github.com/gorilla/websocket"
)

func utf16LenRef(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// --- #9.1: Incremental stepsUpdate tail-patch, fallback, parse cache parity & COW resume ---

func TestPhase2IncrementalStepsUpdateTailPatchAndFallback(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cid-p2-inc-steps"
	defer ClearTrajectoryCache(cid)

	var fullFetches atomic.Int32
	var pageFetches atomic.Int32
	var lastPageOffset atomic.Int32

	makeStep := func(i int, suffix string) map[string]interface{} {
		if i%2 == 0 {
			return map[string]interface{}{
				"type":      "CORTEX_STEP_TYPE_USER_INPUT",
				"status":    "CORTEX_STEP_STATUS_DONE",
				"userInput": map[string]interface{}{"userResponse": fmt.Sprintf("user-%d%s", i, suffix)},
			}
		}
		return map[string]interface{}{
			"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			"status":          "CORTEX_STEP_STATUS_DONE",
			"plannerResponse": map[string]interface{}{"response": fmt.Sprintf("reply-%d%s", i, suffix)},
		}
	}

	var mu sync.Mutex
	curTotal := 10
	curSuffix := ""

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		total := curTotal
		suffix := curSuffix
		mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			fullFetches.Add(1)
			steps := make([]map[string]interface{}, total)
			for i := 0; i < total; i++ {
				steps[i] = makeStep(i, suffix)
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":        "CASCADE_RUN_STATUS_RUNNING",
				"numTotalSteps": total,
				"trajectory": map[string]interface{}{
					"cascadeId": cid,
					"summary":   "Incremental Test",
					"steps":     steps,
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectorySteps"):
			var req struct {
				StepOffset int `json:"stepOffset"`
				Limit      int `json:"limit"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			pageFetches.Add(1)
			lastPageOffset.Store(int32(req.StepOffset))
			end := total
			if req.Limit > 0 && req.StepOffset+req.Limit < end {
				end = req.StepOffset + req.Limit
			}
			var steps []map[string]interface{}
			for i := req.StepOffset; i < end; i++ {
				steps = append(steps, makeStep(i, suffix))
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"steps": steps,
			})
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	t.Cleanup(p.Shutdown)

	port, token := p.ActiveUpstream()

	// 1. Cold fetch uses GetCascadeTrajectory (full fetch)
	resp1, err := p.fetchUpstreamTrajectoryWithMaxAge(cid, port, token, 0)
	if err != nil {
		t.Fatalf("cold fetch failed: %v", err)
	}
	if len(resp1.Trajectory.Steps) != 10 {
		t.Fatalf("expected 10 steps on cold fetch, got %d", len(resp1.Trajectory.Steps))
	}
	if fullFetches.Load() != 1 || pageFetches.Load() != 0 {
		t.Fatalf("expected 1 full fetch & 0 page fetches, got full=%d page=%d", fullFetches.Load(), pageFetches.Load())
	}
	hashes1 := cachedStepHashesForTrajectory(resp1)
	if len(hashes1) != 10 {
		t.Fatalf("expected 10 cached step hashes, got %d", len(hashes1))
	}

	// 2. Reactive stepsUpdate mutates tail [8..11] (growth from 10 -> 12):
	// must patch via GetCascadeTrajectorySteps(stepOffset=8) WITHOUT another GetCascadeTrajectory!
	mu.Lock()
	curTotal = 12
	curSuffix = "-v2"
	mu.Unlock()
	noteTrajectoryStepsDirty(cid, true, 8, 12, "CASCADE_RUN_STATUS_RUNNING")

	resp2, err := p.fetchUpstreamTrajectoryWithMaxAge(cid, port, token, 0)
	if err != nil {
		t.Fatalf("incremental patch fetch failed: %v", err)
	}
	if fullFetches.Load() != 1 || pageFetches.Load() != 1 || lastPageOffset.Load() != 8 {
		t.Fatalf("expected incremental page fetch at offset=8 with 0 extra full fetches, got full=%d page=%d offset=%d",
			fullFetches.Load(), pageFetches.Load(), lastPageOffset.Load())
	}
	if len(resp2.Trajectory.Steps) != 12 {
		t.Fatalf("expected 12 merged steps, got %d", len(resp2.Trajectory.Steps))
	}
	if resp2.Trajectory.Steps[0].UserInput == nil || resp2.Trajectory.Steps[0].UserInput.UserResponse != "user-0" {
		t.Fatalf("expected closed prefix step[0] preserved untouched, got %+v", resp2.Trajectory.Steps[0].UserInput)
	}
	if resp2.Trajectory.Steps[11].PlannerResponse == nil || resp2.Trajectory.Steps[11].PlannerResponse.Response != "reply-11-v2" {
		t.Fatalf("expected patched tail step[11]='reply-11-v2', got %+v", resp2.Trajectory.Steps[11].PlannerResponse)
	}
	hashes2 := cachedStepHashesForTrajectory(resp2)
	if len(hashes2) != 12 {
		t.Fatalf("expected 12 step hashes after patch, got %d", len(hashes2))
	}
	for i := 0; i < 8; i++ {
		if hashes2[i] != hashes1[i] {
			t.Fatalf("expected immutable prefix step hash[%d] reused identically (%x vs %x)", i, hashes2[i], hashes1[i])
		}
	}

	// 3. Shrink/revert (totalLen=6 < cachedLen=12): must fall back to full GetCascadeTrajectory!
	mu.Lock()
	curTotal = 6
	curSuffix = "-reverted"
	mu.Unlock()
	noteTrajectoryStepsDirty(cid, true, 4, 6, "CASCADE_RUN_STATUS_IDLE")

	resp3, err := p.fetchUpstreamTrajectoryWithMaxAge(cid, port, token, 0)
	if err != nil {
		t.Fatalf("revert fallback fetch failed: %v", err)
	}
	if fullFetches.Load() != 2 {
		t.Fatalf("expected shrink/revert to trigger full GetCascadeTrajectory (full=2), got full=%d page=%d",
			fullFetches.Load(), pageFetches.Load())
	}
	if len(resp3.Trajectory.Steps) != 6 || resp3.Trajectory.Steps[5].PlannerResponse.Response != "reply-5-reverted" {
		t.Fatalf("unexpected reverted trajectory: len=%d", len(resp3.Trajectory.Steps))
	}
}

func TestPhase2ParseCacheBitForBitParity(t *testing.T) {
	testutil.TempHome(t)
	p := &Proxy{}

	buildResp := func(turns int, tailAppend string, tailRunning bool) *upstreamTrajectoryResp {
		r := &upstreamTrajectoryResp{Status: "CASCADE_RUN_STATUS_IDLE"}
		if tailRunning {
			r.Status = "CASCADE_RUN_STATUS_RUNNING"
		}
		r.Trajectory.CascadeID = "cid-parse-parity"
		r.Trajectory.Summary = "Parity Session"
		var steps []TrajectoryStep
		for turn := 0; turn < turns; turn++ {
			ts := fmt.Sprintf("2026-12-08T10:%02d:00Z", turn)
			uStep := TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_USER_INPUT",
				Status: "CORTEX_STEP_STATUS_DONE",
				UserInput: &TrajectoryUserInput{
					UserResponse: fmt.Sprintf("Turn %d question", turn),
				},
			}
			uStep.Metadata.CreatedAt = ts
			steps = append(steps, uStep)

			cmdStatus := "CORTEX_STEP_STATUS_DONE"
			if tailRunning && turn == turns-1 {
				cmdStatus = "CORTEX_STEP_STATUS_RUNNING"
			}
			cmdStep := TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
				Status: cmdStatus,
				RunCommand: &TrajectoryRunCommand{
					CommandLine:  fmt.Sprintf("echo step-%d", turn),
					StdoutBuffer: fmt.Sprintf("ok-%d", turn),
				},
			}
			cmdStep.Metadata.CreatedAt = ts
			steps = append(steps, cmdStep)

			replyText := fmt.Sprintf("Assistant answer for turn %d.", turn)
			replyStatus := "CORTEX_STEP_STATUS_DONE"
			if turn == turns-1 {
				replyText += tailAppend
				if tailRunning {
					replyStatus = "CORTEX_STEP_STATUS_GENERATING"
				}
			}
			pStep := TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status: replyStatus,
				PlannerResponse: &TrajectoryPlannerResponse{
					Thinking: fmt.Sprintf("Reasoning for turn %d", turn),
					Response: replyText,
				},
			}
			pStep.Metadata.CreatedAt = ts
			steps = append(steps, pStep)
		}
		r.Trajectory.Steps = steps
		r.NumTotalSteps = len(steps)
		return r
	}

	var cache *stepParseCache
	scenarios := []struct {
		turns       int
		tailAppend  string
		tailRunning bool
	}{
		{15, "", true},
		{15, " streaming token 1", true},
		{15, " streaming token 1 + token 2", false},
		{16, " new turn started", true},
		{16, " new turn finished!", false},
	}

	for idx, sc := range scenarios {
		raw := buildResp(sc.turns, sc.tailAppend, sc.tailRunning)
		hashes := computeStepHashesIncremental(raw.Trajectory.Steps, nil, 0)

		got, nextCache := p.ParseTrajectoryDetailsWithCache(raw, hashes, cache)
		want := p.ParseTrajectoryDetails(raw)
		cache = nextCache

		gotJSON, err := json.Marshal(struct {
			Status       string
			TotalTools   int
			AllMessages  []CascadeMessageItem
			TurnOutline  []TurnOutlineItem
			RunningTasks []RunningTaskItem
		}{got.Status, got.TotalTools, got.AllMessages, got.TurnOutline, got.RunningTasks})
		if err != nil {
			t.Fatal(err)
		}
		wantJSON, err := json.Marshal(struct {
			Status       string
			TotalTools   int
			AllMessages  []CascadeMessageItem
			TurnOutline  []TurnOutlineItem
			RunningTasks []RunningTaskItem
		}{want.Status, want.TotalTools, want.AllMessages, want.TurnOutline, want.RunningTasks})
		if err != nil {
			t.Fatal(err)
		}
		if string(gotJSON) != string(wantJSON) {
			t.Fatalf("scenario %d: cached parse diverged from fresh parse!\ngot:  %s\nwant: %s", idx, string(gotJSON), string(wantJSON))
		}
	}
}

func TestPhase2StreamResumeCOWStepSigsRace(t *testing.T) {
	var store streamResumeStore
	base := streamDeltaState{deltaVersion: 2}
	steps := make([]TrajectoryStep, 32)
	for i := range steps {
		steps[i] = TrajectoryStep{
			Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			Status:          "CORTEX_STEP_STATUS_DONE",
			PlannerResponse: &TrajectoryPlannerResponse{Response: fmt.Sprintf("step-%d-%s", i, strings.Repeat("x", 140))},
		}
	}
	initPayload := StreamUpdatePayload{Type: "init", CascadeID: "cid-cow", Steps: steps}
	hashes := computeStepHashesIncremental(steps, nil, 0)
	base.applyWithStepHashes(&initPayload, hashes)
	rev := store.save(0, "cid-cow", false, true, "fp-0", &base)

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for iter := 0; iter < 30; iter++ {
				st, _, ok := store.lookup(rev, "cid-cow", false, true)
				if !ok {
					continue
				}
				localSteps := make([]TrajectoryStep, len(steps)+1)
				copy(localSteps, steps)
				localSteps[len(steps)] = TrajectoryStep{
					Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
					Status:          "CORTEX_STEP_STATUS_GENERATING",
					PlannerResponse: &TrajectoryPlannerResponse{Response: fmt.Sprintf("worker-%d-iter-%d", worker, iter)},
				}
				pl := StreamUpdatePayload{Type: "update", CascadeID: "cid-cow", Steps: localSteps}
				st.applyWithStepHashes(&pl, nil)
				store.save(0, "cid-cow", false, true, fmt.Sprintf("fp-%d-%d", worker, iter), &st)
			}
		}(g)
	}
	wg.Wait()
}

// --- #9.2: Per-ID enriched summary cache, relaxed reconcile & prewarm classify cache ---

func TestPhase2PerIDEnrichedSummaryCacheHitRatio(t *testing.T) {
	testutil.TempHome(t)
	p := &Proxy{}

	entries := make(map[string]json.RawMessage, 30)
	for i := 0; i < 30; i++ {
		id := fmt.Sprintf("conv-%02d", i)
		archived := i >= 25
		raw, _ := json.Marshal(map[string]interface{}{
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        i + 2,
			"summary":          fmt.Sprintf("Conversation %d", i),
			"lastModifiedTime": fmt.Sprintf("2026-12-08T10:%02d:00Z", i),
			"archived":         archived,
		})
		entries[id] = raw
	}

	idx1 := buildTrajectoriesIndexFromMap(entries)
	_, perID1, active1, archivedCnt1, err := p.enrichRawTrajectoriesEntries(
		context.Background(), entries, nil, idx1, 0, "", true, false, false, false, "", true,
	)
	if err != nil {
		t.Fatalf("first enrich failed: %v", err)
	}
	if len(perID1) != 30 || len(active1) != 25 || archivedCnt1 != 5 {
		t.Fatalf("unexpected first enrich counts: all=%d active=%d archived=%d", len(perID1), len(active1), archivedCnt1)
	}

	// Mutate only 1 of 30 entries and enrich again -> 29 cache hits, 1 miss!
	entries2 := make(map[string]json.RawMessage, len(entries))
	for k, v := range entries {
		entries2[k] = v
	}
	entries2["conv-00"] = json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":99,"summary":"Updated 0","lastModifiedTime":"2026-12-08T11:00:00Z"}`)

	hitsBefore := p.enrichedList.perIDHits.Load()
	missesBefore := p.enrichedList.perIDMisses.Load()

	idx2 := buildTrajectoriesIndexFromMap(entries2)
	_, perID2, active2, archivedCnt2, err := p.enrichRawTrajectoriesEntries(
		context.Background(), entries2, nil, idx2, 0, "", true, false, false, false, "", true,
	)
	if err != nil {
		t.Fatalf("second enrich failed: %v", err)
	}
	deltaHits := p.enrichedList.perIDHits.Load() - hitsBefore
	deltaMisses := p.enrichedList.perIDMisses.Load() - missesBefore
	if deltaHits != 29 || deltaMisses != 1 {
		t.Fatalf("expected 29 per-ID cache hits & 1 miss on single-entry update, got hits=%d misses=%d", deltaHits, deltaMisses)
	}
	if len(perID2) != 30 || len(active2) != 25 || archivedCnt2 != 5 {
		t.Fatalf("unexpected second enrich counts: all=%d active=%d archived=%d", len(perID2), len(active2), archivedCnt2)
	}

	// Project list invalidation bumps perIDGlobalGen and forces fresh recomputation.
	genBefore := p.enrichedList.perIDGlobalGen.Load()
	p.invalidateProjectsListCache()
	if p.enrichedList.perIDGlobalGen.Load() <= genBefore {
		t.Fatalf("expected invalidateProjectsListCache to bump perIDGlobalGen")
	}
}

func TestPhase2RelaxedReconcileWhenSummariesHubLive(t *testing.T) {
	testutil.TempHome(t)
	// Clear any recent-mutation flags left over from earlier tests in the same package run.
	defaultTrajCache.trajCacheMu.Lock()
	defaultTrajCache.mutatedUntil = make(map[string]time.Time)
	defaultTrajCache.trajCacheMu.Unlock()

	const cid = "reconcile-live-c1"
	var rpcCalls atomic.Int32

	// Construct the proxy directly without SetTestUpstream/updateUpstream so its async
	// scheduleUpstreamHubTransition goroutine cannot race with our manually seeded summariesHub
	// state and call OnUpstreamChanged(..., force=true) right before fetchAllTrajectoriesComplete.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			rpcCalls.Add(1)
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + cid + `":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"One"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	const token = "test-token"
	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		longClient:   srv.Client(),
		activePort:   port,
		activeToken:  token,
	}
	t.Cleanup(p.Shutdown)

	// Seed warm snapshot + live summariesHub with recent lastFullSync (1s ago < 20s reconcile interval).
	entries := map[string]json.RawMessage{
		cid: json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"One"}`),
	}
	p.allTrajectories.mu.Lock()
	p.allTrajectories.entries = entries
	p.allTrajectories.body = []byte(`{"trajectorySummaries":{"` + cid + `":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"One"}}}`)
	p.allTrajectories.parsed = buildTrajectoriesIndexFromMap(entries)
	p.allTrajectories.port = port
	p.allTrajectories.token = token
	p.allTrajectories.fetchedAt = time.Now().Add(-2 * time.Second)
	p.allTrajectories.lastFullReconcileAt = time.Now().Add(-1 * time.Second)
	p.allTrajectories.lastFullReconcilePort = port
	p.allTrajectories.forceFullReconcile = false
	p.allTrajectories.mu.Unlock()

	_, hubCancel := context.WithCancel(context.Background())
	t.Cleanup(hubCancel)
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.live = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {
			cid: json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"One"}`),
		},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	gotEntries, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, token)
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesComplete failed: %v", err)
	}
	if len(gotEntries) != 1 || rpcCalls.Load() != 0 {
		t.Fatalf("expected live summariesHub within reconcile window to skip full RPC (calls=0), got entries=%d calls=%d", len(gotEntries), rpcCalls.Load())
	}

	// Explicit invalidation sets forceFullReconcile and triggers immediate full RPC.
	p.invalidateAllTrajectories()
	gotEntries2, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, token)
	if err != nil {
		t.Fatalf("post-invalidate fetchAllTrajectoriesComplete failed: %v", err)
	}
	if len(gotEntries2) != 1 || rpcCalls.Load() != 1 {
		t.Fatalf("expected invalidateAllTrajectories to force full RPC (calls=1), got entries=%d calls=%d", len(gotEntries2), rpcCalls.Load())
	}
}

func TestPhase2PrewarmClassifyCache(t *testing.T) {
	now := time.Now().UTC()
	perID := map[string]json.RawMessage{
		"run-1":    json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","lastModifiedTime":"%s"}`, now.Add(-5*time.Second).Format(time.RFC3339))),
		"queued-1": json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","queuedCount":2,"lastModifiedTime":"%s"}`, now.Add(-15*time.Second).Format(time.RFC3339))),
		"archived": json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","archived":true,"lastModifiedTime":"%s"}`, now.Format(time.RFC3339))),
	}
	c1 := selectTopPrewarmCandidates(perID, 2)
	c2 := selectTopPrewarmCandidates(perID, 2)
	if len(c1) != 2 || len(c2) != 2 {
		t.Fatalf("expected 2 active non-archived candidates, got %d / %d", len(c1), len(c2))
	}
	if c1[0].id != "run-1" || c1[1].id != "queued-1" || c2[0].id != "run-1" || c2[1].id != "queued-1" {
		t.Fatalf("unexpected prewarm order: c1=%+v c2=%+v", c1, c2)
	}
}

// --- #9.3: Precomputed childrenByParent COW, cached swarm members & async ContextMeter ---

func TestPhase2ChildrenByParentCOWAndSubagentView(t *testing.T) {
	testutil.TempHome(t)
	rawMap := map[string]json.RawMessage{
		"parent-1": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":4,"summary":"Parent"}`),
		"child-1":  json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"Child","parentConversationId":"parent-1"}`),
		"grand-1":  json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":3,"summary":"Grandchild","parentConversationId":"child-1"}`),
	}
	idx1 := buildTrajectoriesIndexFromMap(rawMap)
	if len(idx1.childrenByParent["parent-1"]) != 1 || idx1.childrenByParent["parent-1"][0] != "child-1" {
		t.Fatalf("expected parent-1 -> [child-1], got %v", idx1.childrenByParent["parent-1"])
	}
	if len(idx1.childrenByParent["child-1"]) != 1 || idx1.childrenByParent["child-1"][0] != "grand-1" {
		t.Fatalf("expected child-1 -> [grand-1], got %v", idx1.childrenByParent["child-1"])
	}

	// COW delta adds child-2 under parent-1 and finishes grand-1; idx1 MUST remain unmutated!
	idx2 := idx1.cloneWithDelta(
		map[string]uint64{"child-2": 111, "grand-1": 222},
		map[string]subagentLive{
			"child-2": {Status: "CASCADE_RUN_STATUS_RUNNING", Parent: "parent-1"},
			"grand-1": {Status: "CASCADE_RUN_STATUS_IDLE", Parent: "child-1"},
		},
		map[string]bool{"child-2": true, "grand-1": true},
		nil,
	)
	if len(idx1.childrenByParent["parent-1"]) != 1 {
		t.Fatalf("COW violated: idx1.childrenByParent[parent-1] mutated to %v", idx1.childrenByParent["parent-1"])
	}
	if len(idx2.childrenByParent["parent-1"]) != 2 {
		t.Fatalf("expected idx2 parent-1 to have 2 children, got %v", idx2.childrenByParent["parent-1"])
	}

	// subagentFrameView uses idx.childrenByParent in O(1) per node
	view1 := (&Proxy{}).newSubagentFrameView()
	view1.loaded = true
	view1.idx = idx1
	if !view1.hasRunningDescendant("parent-1") {
		t.Fatalf("expected parent-1 to detect running grandchild grand-1 via precomputed childrenByParent")
	}
	view2 := (&Proxy{}).newSubagentFrameView()
	view2.loaded = true
	view2.idx = idx2
	if !view2.hasRunningDescendant("parent-1") {
		t.Fatalf("expected parent-1 to detect running child-2 in idx2")
	}
	if view2.hasRunningDescendant("child-1") {
		t.Fatalf("expected child-1 to have no running descendants after grand-1 became idle")
	}
}

func TestPhase2DirectSwarmMembersCachedAndNegativeMiss(t *testing.T) {
	home := testutil.TempHome(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	const coordID = "coord-swarm-cache-1"
	swarmDir := filepath.Join(home, ".gemini", "antigravity", "brain", coordID, ".system_generated", "swarm")
	if err := os.MkdirAll(swarmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	membersJSON := `{"members":{"worker-a":{"conversation_id":"worker-conv-a"},"worker-b":{"conversation_id":"worker-conv-b"}}}`
	if err := os.WriteFile(filepath.Join(swarmDir, "members.json"), []byte(membersJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	m1 := directSwarmMemberConversationIDs(coordID)
	m2 := directSwarmMemberConversationIDs(coordID)
	if len(m1) != 2 || len(m2) != 2 {
		t.Fatalf("expected 2 cached swarm members, got m1=%v m2=%v", m1, m2)
	}

	// Non-existent cascade populates negative miss cache cleanly.
	const missingID = "coord-missing-swarm-999"
	if got := directSwarmMemberConversationIDs(missingID); len(got) != 0 {
		t.Fatalf("expected empty members for missing swarm, got %v", got)
	}
	directSwarmMissMu.RLock()
	_, hasNeg := directSwarmMissCache[missingID]
	directSwarmMissMu.RUnlock()
	if !hasNeg {
		t.Fatalf("expected negative miss cache entry for %s", missingID)
	}
}

func TestPhase2SubagentContextMeterAsyncRefreshBoundedParallel(t *testing.T) {
	testutil.TempHome(t)
	const rootID = "root-cm-async"

	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	var metaCalls atomic.Int32

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata") {
			cur := inFlight.Add(1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			metaCalls.Add(1)
			time.Sleep(35 * time.Millisecond)
			inFlight.Add(-1)
			_, _ = w.Write([]byte(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_PLACEHOLDER_M37","usage":{"inputTokens":"1000","outputTokens":"200","cacheReadTokens":"500"}}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	t.Cleanup(p.Shutdown)
	port, token := p.ActiveUpstream()

	// Seed 6 running subagents linked to rootID
	subs := make([]SubagentItem, 6)
	rawSummaries := map[string]json.RawMessage{
		rootID: json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":2,"summary":"Root"}`),
	}
	for i := 0; i < 6; i++ {
		subID := fmt.Sprintf("sub-cm-async-%d", i)
		subs[i] = SubagentItem{ConversationID: subID, Status: subagentStatusRunning}
		rawSummaries[subID] = json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":3,"summary":"Sub %d","parentConversationId":"%s"}`, i, rootID))
	}
	registerTrajectorySubagentLinks(rootID, "", subs, nil)
	p.allTrajectories.mu.Lock()
	p.allTrajectories.entries = rawSummaries
	p.allTrajectories.parsed = buildTrajectoriesIndexFromMap(rawSummaries)
	p.allTrajectories.port = port
	p.allTrajectories.fetchedAt = time.Now()
	p.allTrajectories.mu.Unlock()

	base := &ContextMeterItem{UsedTokens: 10000, MaxTokens: 200000, SessionTotalTokens: 10000, SessionSteps: 2}
	// First call: cold parallel fetch (bounded to <= subagentUsageRefreshWorkers = 4)
	res1 := p.overlaySubagentSessionUsage(rootID, port, token, base)
	if res1 == nil || res1.SubagentCount != 6 {
		t.Fatalf("expected overlay with 6 subagents, got %+v", res1)
	}
	if maxInFlight.Load() > int32(subagentUsageRefreshWorkers) {
		t.Fatalf("expected max concurrency <= %d, got %d", subagentUsageRefreshWorkers, maxInFlight.Load())
	}

	// Second immediate call: hits overlay cache in <5ms without blocking on upstream!
	t0 := time.Now()
	res2 := p.overlaySubagentSessionUsage(rootID, port, token, base)
	elapsed := time.Since(t0)
	if res2 == nil || res2.SubagentCount != 6 {
		t.Fatalf("expected cached overlay with 6 subagents, got %+v", res2)
	}
	if elapsed > 20*time.Millisecond {
		t.Fatalf("expected immediate cached overlay return (<20ms), took %v", elapsed)
	}
}

// --- #9.4: Shared Broadcast Hub Fan-out & Decoupled Writer/Ping Liveness ---

func TestPhase2StreamHubFanoutSharesSingleProducer(t *testing.T) {
	testutil.TempHome(t)
	oldLinger := agentStateStreamLinger
	agentStateStreamLinger = 0
	defer func() { agentStateStreamLinger = oldLinger }()

	const cid = "cid-stream-hub-fanout"
	defer ClearTrajectoryCache(cid)

	baseText := strings.TrimSpace(strings.Repeat("Streaming response block with CJK中文 and emoji🚀! ", 4)) // > 128 bytes
	var mu sync.Mutex
	curResp := baseText
	var getTrajCalls atomic.Int32

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			getTrajCalls.Add(1)
			mu.Lock()
			txt := curResp
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectory": map[string]interface{}{
					"cascadeId": cid,
					"summary":   "Shared Hub Test",
					"steps": []map[string]interface{}{
						{
							"type":      "CORTEX_STEP_TYPE_USER_INPUT",
							"status":    "CORTEX_STEP_STATUS_DONE",
							"userInput": map[string]interface{}{"userResponse": "Hi"},
						},
						{
							"type":            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
							"status":          "CORTEX_STEP_STATUS_GENERATING",
							"plannerResponse": map[string]interface{}{"response": txt},
						},
					},
				},
			})
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	t.Cleanup(p.Shutdown)

	gw := httptest.NewServer(http.HandlerFunc(p.ServeHTTP))
	defer gw.Close()
	wsBase := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid

	// Connect 4 diverse clients concurrently on the same cascadeId
	queries := []string{
		"&format=messages&delta=2",
		"&format=messages&delta=1",
		"&messages=0&delta=2&paged=1",
		"&messages=0&delta=1",
	}
	conns := make([]*websocket.Conn, len(queries))
	for i, q := range queries {
		c, _, err := websocket.DefaultDialer.Dial(wsBase+q, nil)
		if err != nil {
			t.Fatalf("dial client %d (%s): %v", i, q, err)
		}
		defer c.Close()
		conns[i] = c
	}

	// All 4 clients receive their tailored init frame
	for i, c := range conns {
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		var frame StreamUpdatePayload
		if err := c.ReadJSON(&frame); err != nil {
			t.Fatalf("client %d read init: %v", i, err)
		}
		if frame.Type != "init" {
			t.Fatalf("client %d expected init, got %q", i, frame.Type)
		}
	}

	initCalls := getTrajCalls.Load()
	if initCalls > 2 {
		t.Fatalf("expected shared hub producer to coalesce K=4 clients into 1 initial fetch (<=2), got %d", initCalls)
	}

	// Append tokens and notify touch -> ALL 4 clients receive tailored delta update frames!
	const appended = " + delta2 suffix 🎉"
	mu.Lock()
	curResp = baseText + appended
	mu.Unlock()
	expireTrajectoryCacheFreshness(cid)
	p.notifyStreamTouch(cid)

	expectedBaseUTF16 := utf16LenRef(baseText)
	for i, c := range conns {
		_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
		_, rawBytes, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("client %d read update: %v", i, err)
		}
		var frame StreamUpdatePayload
		if err := json.Unmarshal(rawBytes, &frame); err != nil {
			t.Fatalf("client %d decode update: %v", i, err)
		}
		if frame.Type != "update" || !frame.Delta {
			t.Fatalf("client %d expected delta update, got type=%q delta=%v", i, frame.Type, frame.Delta)
		}
		switch i {
		case 0: // format=messages&delta=2 -> message textAppend
			if len(frame.Messages) != 1 || frame.Messages[0].TextAppend != appended || frame.Messages[0].TextBaseLen == nil || *frame.Messages[0].TextBaseLen != expectedBaseUTF16 {
				t.Fatalf("client 0 (messages delta=2) expected textAppend=%q baseLen=%d, got %+v", appended, expectedBaseUTF16, frame.Messages)
			}
		case 1: // format=messages&delta=1 -> full text, NO textAppend
			if len(frame.Messages) != 1 || frame.Messages[0].Text != baseText+appended || frame.Messages[0].TextAppend != "" {
				t.Fatalf("client 1 (messages delta=1) expected full text & empty textAppend, got %+v", frame.Messages)
			}
		case 2: // messages=0&delta=2&paged=1 -> plannerResponse.responseAppend
			if len(frame.Steps) != 1 || frame.Steps[0].PlannerResponse == nil || frame.Steps[0].PlannerResponse.ResponseAppend != appended || frame.Steps[0].PlannerResponse.ResponseBaseLen == nil || *frame.Steps[0].PlannerResponse.ResponseBaseLen != expectedBaseUTF16 {
				t.Fatalf("client 2 (steps delta=2) expected responseAppend=%q baseLen=%d, got %+v", appended, expectedBaseUTF16, frame.Steps)
			}
		case 3: // messages=0&delta=1 -> full plannerResponse.response, NO responseAppend
			if len(frame.Steps) != 1 || frame.Steps[0].PlannerResponse == nil || frame.Steps[0].PlannerResponse.Response != baseText+appended || frame.Steps[0].PlannerResponse.ResponseAppend != "" {
				t.Fatalf("client 3 (steps delta=1) expected full response & empty responseAppend, got %+v", frame.Steps)
			}
		}
	}
}

func TestPhase2StreamPingNotStarvedBySlowUpstreamRPC(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time stream ping starvation test in short mode")
	}
	testutil.TempHome(t)
	oldPing := streamPingInterval
	streamPingInterval = 40 * time.Millisecond
	defer func() { streamPingInterval = oldPing }()

	oldLinger := agentStateStreamLinger
	agentStateStreamLinger = 0
	defer func() { agentStateStreamLinger = oldLinger }()

	const cid = "cid-stream-ping-slow-rpc"
	defer ClearTrajectoryCache(cid)

	rpcStarted := make(chan struct{})
	releaseRPC := make(chan struct{})
	var startOnce sync.Once

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			startOnce.Do(func() { close(rpcStarted) })
			select {
			case <-releaseRPC:
			case <-r.Context().Done():
				return
			}
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"hi"}}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})
	t.Cleanup(p.Shutdown)

	gw := httptest.NewServer(http.HandlerFunc(p.ServeHTTP))
	defer gw.Close()
	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid + "&format=messages&delta=2"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	defer conn.Close()

	var pingCount atomic.Int32
	conn.SetPingHandler(func(appData string) error {
		pingCount.Add(1)
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(time.Second))
	})

	// Background reader processes incoming Ping control frames while waiting for init.
	initDone := make(chan error, 1)
	go func() {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		var pl StreamUpdatePayload
		initDone <- conn.ReadJSON(&pl)
	}()

	select {
	case <-rpcStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream RPC never started")
	}

	// Keep upstream RPC blocked for 240ms and verify WS pings STILL arrive (>=3 at 40ms cadence)!
	time.Sleep(240 * time.Millisecond)
	pingsDuringSlowRPC := pingCount.Load()
	close(releaseRPC)

	if err := <-initDone; err != nil {
		t.Fatalf("failed reading init frame after releasing RPC: %v", err)
	}
	if pingsDuringSlowRPC < 3 {
		t.Fatalf("expected >=3 WebSocket Ping frames during 240ms blocked upstream RPC (pingInterval=40ms), got %d", pingsDuringSlowRPC)
	}
}

// --- Cross-Layer ?delta=2 Wire Contract & UTF-16 Surrogate-Pair Accuracy ---

func TestPhase2Delta2MessageUTF16AppendAndBackwardCompat(t *testing.T) {
	// Mix ASCII + BMP CJK (1 UTF-16 unit each) + SMP emoji/ZWJ sequence (2 UTF-16 units per >0xFFFF rune)
	baseText := strings.Repeat("Hello世界🚀👨‍👩‍👧‍👦 ", 8) // >128 bytes, len(UTF-16) != len(UTF-8) != len(runes)
	if len(baseText) < delta2MinBaseBytes {
		t.Fatalf("test setup error: baseText len %d < %d", len(baseText), delta2MinBaseBytes)
	}
	baseThinking := strings.Repeat("深度思考🧠✨ ", 10)
	if len(baseThinking) < delta2MinBaseBytes {
		t.Fatalf("test setup error: baseThinking len %d < %d", len(baseThinking), delta2MinBaseBytes)
	}

	// 1. delta=2 pure prefix-append on BOTH text & thinking
	d2 := streamDeltaState{deltaVersion: 2}
	initFrame := StreamUpdatePayload{
		Type: "init",
		Messages: []CascadeMessageItem{
			{ID: "m1", Type: "assistant", Role: "assistant", Text: baseText, Content: baseText, Thinking: baseThinking},
		},
	}
	d2.apply(&initFrame)

	const textSuffix = "新token🔥"
	const thinkSuffix = "继续推理💡"
	updFrame := StreamUpdatePayload{
		Type: "update",
		Messages: []CascadeMessageItem{
			{ID: "m1", Type: "assistant", Role: "assistant", Text: baseText + textSuffix, Content: baseText + textSuffix, Thinking: baseThinking + thinkSuffix},
		},
	}
	d2.apply(&updFrame)

	raw, err := json.Marshal(updFrame)
	if err != nil {
		t.Fatal(err)
	}
	var rawObj struct {
		Messages []map[string]json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(raw, &rawObj); err != nil {
		t.Fatal(err)
	}
	if len(rawObj.Messages) != 1 {
		t.Fatalf("expected 1 delta message, got %d", len(rawObj.Messages))
	}
	msgMap := rawObj.Messages[0]
	if _, hasText := msgMap["text"]; hasText {
		t.Fatalf("delta=2 textAppend frame must omit full \"text\", got JSON: %s", string(raw))
	}
	if _, hasContent := msgMap["content"]; hasContent {
		t.Fatalf("delta=2 textAppend frame must omit full \"content\", got JSON: %s", string(raw))
	}
	if _, hasThinking := msgMap["thinking"]; hasThinking {
		t.Fatalf("delta=2 thinkingAppend frame must omit full \"thinking\", got JSON: %s", string(raw))
	}

	gotMsg := updFrame.Messages[0]
	if gotMsg.TextAppend != textSuffix || gotMsg.TextBaseLen == nil || *gotMsg.TextBaseLen != utf16LenRef(baseText) {
		t.Fatalf("unexpected textAppend/baseLen: append=%q baseLen=%v want=%d", gotMsg.TextAppend, gotMsg.TextBaseLen, utf16LenRef(baseText))
	}
	if gotMsg.ThinkingAppend != thinkSuffix || gotMsg.ThinkingBaseLen == nil || *gotMsg.ThinkingBaseLen != utf16LenRef(baseThinking) {
		t.Fatalf("unexpected thinkingAppend/baseLen: append=%q baseLen=%v want=%d", gotMsg.ThinkingAppend, gotMsg.ThinkingBaseLen, utf16LenRef(baseThinking))
	}

	// Verify UTF-16 client roundtrip
	reconstructed := baseText + gotMsg.TextAppend
	if utf16LenRef(baseText) != *gotMsg.TextBaseLen || reconstructed != baseText+textSuffix {
		t.Fatalf("UTF-16 client roundtrip mismatch")
	}

	// 2. Thinking-only append while text == "" MUST still keep "text":"" on JSON
	d2Think := streamDeltaState{deltaVersion: 2}
	tInit := StreamUpdatePayload{
		Type:     "init",
		Messages: []CascadeMessageItem{{ID: "m2", Type: "assistant", Role: "assistant", Text: "", Thinking: baseThinking}},
	}
	d2Think.apply(&tInit)
	tUpd := StreamUpdatePayload{
		Type:     "update",
		Messages: []CascadeMessageItem{{ID: "m2", Type: "assistant", Role: "assistant", Text: "", Thinking: baseThinking + thinkSuffix}},
	}
	d2Think.apply(&tUpd)
	rawThinkOnly, _ := json.Marshal(tUpd.Messages[0])
	var thinkOnlyMap map[string]json.RawMessage
	_ = json.Unmarshal(rawThinkOnly, &thinkOnlyMap)
	if string(thinkOnlyMap["text"]) != `""` {
		t.Fatalf("thinking-only append must preserve \"text\":\"\", got %s", string(rawThinkOnly))
	}
	if _, hasThinking := thinkOnlyMap["thinking"]; hasThinking {
		t.Fatalf("thinking-only append must omit full \"thinking\", got %s", string(rawThinkOnly))
	}

	// 3. Non-prefix edit or non-text metadata change (e.g. ToolCount change) MUST fall back to full text!
	rewriteFrame := StreamUpdatePayload{
		Type: "update",
		Messages: []CascadeMessageItem{
			{ID: "m1", Type: "assistant", Role: "assistant", Text: "REWRITTEN" + baseText, Content: "REWRITTEN" + baseText, Thinking: baseThinking + thinkSuffix},
		},
	}
	d2.apply(&rewriteFrame)
	if rewriteFrame.Messages[0].TextAppend != "" || rewriteFrame.Messages[0].Text != "REWRITTEN"+baseText {
		t.Fatalf("non-prefix rewrite must send full text without textAppend, got %+v", rewriteFrame.Messages[0])
	}

	metaChangeFrame := StreamUpdatePayload{
		Type: "update",
		Messages: []CascadeMessageItem{
			{ID: "m1", Type: "assistant", Role: "assistant", Text: "REWRITTEN" + baseText + " more", Content: "REWRITTEN" + baseText + " more", Thinking: baseThinking + thinkSuffix, ToolCount: 1},
		},
	}
	d2.apply(&metaChangeFrame)
	if metaChangeFrame.Messages[0].TextAppend != "" || metaChangeFrame.Messages[0].ToolCount != 1 {
		t.Fatalf("non-text field change must send full message without textAppend, got %+v", metaChangeFrame.Messages[0])
	}

	// 4. Short base (<128B) MUST send full text without textAppend
	d2Short := streamDeltaState{deltaVersion: 2}
	sInit := StreamUpdatePayload{Type: "init", Messages: []CascadeMessageItem{{ID: "ms", Type: "assistant", Role: "assistant", Text: "short"}}}
	d2Short.apply(&sInit)
	sUpd := StreamUpdatePayload{Type: "update", Messages: []CascadeMessageItem{{ID: "ms", Type: "assistant", Role: "assistant", Text: "short + more"}}}
	d2Short.apply(&sUpd)
	if sUpd.Messages[0].TextAppend != "" || sUpd.Messages[0].Text != "short + more" {
		t.Fatalf("<128B base must send full text, got %+v", sUpd.Messages[0])
	}

	// 5. delta=1 backward compat: NEVER emit *Append/*BaseLen and ALWAYS serialize "text":""
	d1 := streamDeltaState{deltaVersion: 1}
	d1Init := StreamUpdatePayload{
		Type:     "init",
		Messages: []CascadeMessageItem{{ID: "m1", Type: "assistant", Role: "assistant", Text: baseText, Content: baseText}},
	}
	d1.apply(&d1Init)
	d1Upd := StreamUpdatePayload{
		Type:     "update",
		Messages: []CascadeMessageItem{{ID: "m1", Type: "assistant", Role: "assistant", Text: baseText + textSuffix, Content: baseText + textSuffix}},
	}
	d1.apply(&d1Upd)
	rawD1, _ := json.Marshal(d1Upd)
	if strings.Contains(string(rawD1), "textAppend") || strings.Contains(string(rawD1), "textBaseLen") {
		t.Fatalf("delta=1 must never emit delta=2 append fields, got %s", string(rawD1))
	}
	emptyItemJSON, _ := json.Marshal(CascadeMessageItem{ID: "e1", Type: "assistant", Role: "assistant", Text: ""})
	if !strings.Contains(string(emptyItemJSON), `"text":""`) {
		t.Fatalf("non-delta/delta=1 empty CascadeMessageItem must preserve \"text\":\"\" for older iOS clients, got %s", string(emptyItemJSON))
	}
}

func TestPhase2Delta2StepPlannerResponseUTF16Append(t *testing.T) {
	baseResp := strings.Repeat("Markdown chunk 段落🚀 ", 10)
	baseThink := strings.Repeat("Planner thinking 思考🧠 ", 10)
	baseRawThink := strings.Repeat("Raw thought 原文✨ ", 10)

	d2 := streamDeltaState{deltaVersion: 2}
	initFrame := StreamUpdatePayload{
		Type: "init",
		Steps: []TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
			{
				Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status: "CORTEX_STEP_STATUS_GENERATING",
				PlannerResponse: &TrajectoryPlannerResponse{
					Response:    baseResp,
					Thinking:    baseThink,
					RawThinking: baseRawThink,
				},
			},
		},
	}
	d2.apply(&initFrame)

	const rAdd = "追加答案🎯"
	const tAdd = "追加思考💭"
	const rtAdd = "追加原思⚡"
	updFrame := StreamUpdatePayload{
		Type: "update",
		Steps: []TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
			{
				Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status: "CORTEX_STEP_STATUS_GENERATING",
				PlannerResponse: &TrajectoryPlannerResponse{
					Response:    baseResp + rAdd,
					Thinking:    baseThink + tAdd,
					RawThinking: baseRawThink + rtAdd,
				},
			},
		},
	}
	d2.apply(&updFrame)

	if updFrame.StepsFrom == nil || *updFrame.StepsFrom != 1 || len(updFrame.Steps) != 1 {
		t.Fatalf("expected stepsFrom=1 with 1 step, got from=%v len=%d", updFrame.StepsFrom, len(updFrame.Steps))
	}
	pr := updFrame.Steps[0].PlannerResponse
	if pr == nil {
		t.Fatal("expected PlannerResponse")
	}
	if pr.ResponseAppend != rAdd || pr.ResponseBaseLen == nil || *pr.ResponseBaseLen != utf16LenRef(baseResp) {
		t.Fatalf("unexpected responseAppend=%q baseLen=%v want=%d", pr.ResponseAppend, pr.ResponseBaseLen, utf16LenRef(baseResp))
	}
	if pr.ThinkingAppend != tAdd || pr.ThinkingBaseLen == nil || *pr.ThinkingBaseLen != utf16LenRef(baseThink) {
		t.Fatalf("unexpected thinkingAppend=%q baseLen=%v want=%d", pr.ThinkingAppend, pr.ThinkingBaseLen, utf16LenRef(baseThink))
	}
	if pr.RawThinkingAppend != rtAdd || pr.RawThinkingBaseLen == nil || *pr.RawThinkingBaseLen != utf16LenRef(baseRawThink) {
		t.Fatalf("unexpected rawThinkingAppend=%q baseLen=%v want=%d", pr.RawThinkingAppend, pr.RawThinkingBaseLen, utf16LenRef(baseRawThink))
	}

	raw, err := json.Marshal(pr)
	if err != nil {
		t.Fatal(err)
	}
	var prMap map[string]json.RawMessage
	_ = json.Unmarshal(raw, &prMap)
	for _, omitted := range []string{"response", "thinking", "rawThinking"} {
		if _, exists := prMap[omitted]; exists {
			t.Fatalf("delta=2 plannerResponse append must omit %q, got %s", omitted, string(raw))
		}
	}

	// Step status change (GENERATING -> DONE) must fall back to full response!
	doneFrame := StreamUpdatePayload{
		Type: "update",
		Steps: []TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
			{
				Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status: "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &TrajectoryPlannerResponse{
					Response:    baseResp + rAdd + " [DONE]",
					Thinking:    baseThink + tAdd,
					RawThinking: baseRawThink + rtAdd,
				},
			},
		},
	}
	d2.apply(&doneFrame)
	if doneFrame.Steps[0].PlannerResponse.ResponseAppend != "" || doneFrame.Steps[0].PlannerResponse.Response != baseResp+rAdd+" [DONE]" {
		t.Fatalf("status transition must emit full plannerResponse without responseAppend, got %+v", doneFrame.Steps[0].PlannerResponse)
	}
}

// --- Cross-Layer GET /gateway/bootstrap ---

func TestPhase2GatewayBootstrapEndpoint(t *testing.T) {
	testutil.TempHome(t)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()
	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	p.SetGatewayIdentity("gw-boot-1", "BootTestMac")
	p.updateUpstream(inspector.InstanceInfo{Port: port, CSRFToken: "tok", IsHealthy: true})

	// 1. Non-GET must return 405
	postRec := httptest.NewRecorder()
	p.ServeHTTP(postRec, httptest.NewRequest(http.MethodPost, "/gateway/bootstrap", nil))
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /gateway/bootstrap expected 405, got %d", postRec.Code)
	}

	// 2. GET /gateway/bootstrap vs individual /gateway/status, /gateway/models, /gateway/file-limits
	bootRec := httptest.NewRecorder()
	p.ServeHTTP(bootRec, httptest.NewRequest(http.MethodGet, "/gateway/bootstrap", nil))
	if bootRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/bootstrap status=%d body=%s", bootRec.Code, bootRec.Body.String())
	}
	var boot GatewayBootstrapResponse
	if err := json.Unmarshal(bootRec.Body.Bytes(), &boot); err != nil {
		t.Fatalf("decode bootstrap: %v", err)
	}
	if !boot.OK {
		t.Fatalf("expected bootstrap.ok=true")
	}

	statusRec := httptest.NewRecorder()
	p.ServeHTTP(statusRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	var wantStatus GatewayStatus
	if err := json.Unmarshal(statusRec.Body.Bytes(), &wantStatus); err != nil {
		t.Fatalf("decode status: %v", err)
	}

	modelsRec := httptest.NewRecorder()
	p.ServeHTTP(modelsRec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	var wantModels ModelsResponse
	if err := json.Unmarshal(modelsRec.Body.Bytes(), &wantModels); err != nil {
		t.Fatalf("decode models: %v", err)
	}

	limitsRec := httptest.NewRecorder()
	p.ServeHTTP(limitsRec, httptest.NewRequest(http.MethodGet, "/gateway/file-limits", nil))
	var wantLimits FileTransferPrefs
	if err := json.Unmarshal(limitsRec.Body.Bytes(), &wantLimits); err != nil {
		t.Fatalf("decode file-limits: %v", err)
	}

	if boot.Status.GatewayID != wantStatus.GatewayID || boot.Status.GatewayName != wantStatus.GatewayName || boot.Status.Status != wantStatus.Status || boot.Status.OS != wantStatus.OS {
		t.Fatalf("bootstrap.status mismatch: got %+v vs want %+v", boot.Status, wantStatus)
	}
	if len(boot.Models.Models) != len(wantModels.Models) || boot.Models.Live != wantModels.Live || len(boot.Models.Defaults) != len(wantModels.Defaults) {
		t.Fatalf("bootstrap.models mismatch: got len=%d live=%v defaults=%v vs want len=%d live=%v defaults=%v",
			len(boot.Models.Models), boot.Models.Live, boot.Models.Defaults, len(wantModels.Models), wantModels.Live, wantModels.Defaults)
	}
	if boot.FileLimits != wantLimits {
		t.Fatalf("bootstrap.fileLimits mismatch: got %+v vs want %+v", boot.FileLimits, wantLimits)
	}

	// 3. Disconnected / nil inspector safety
	bare := &Proxy{}
	bareRec := httptest.NewRecorder()
	bare.ServeHTTP(bareRec, httptest.NewRequest(http.MethodGet, "/gateway/bootstrap", nil))
	if bareRec.Code != http.StatusOK {
		t.Fatalf("bare proxy GET /gateway/bootstrap expected 200, got %d", bareRec.Code)
	}
	var bareBoot GatewayBootstrapResponse
	if err := json.Unmarshal(bareRec.Body.Bytes(), &bareBoot); err != nil {
		t.Fatalf("decode bare bootstrap: %v", err)
	}
	if !bareBoot.OK || bareBoot.Status.Status != "disconnected" {
		t.Fatalf("unexpected bare bootstrap response: %+v", bareBoot)
	}
}
