package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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

	// 9. Explicit hasRunningTasks=false (after full TrajectoryDetails inspection found only daemons/idle)
	// must override stale upstream backgroundTaskCount/notFullyIdle, whereas uninspected summaries without
	// hasRunningTasks still treat backgroundTaskCount/notFullyIdle as working.
	stUninspectedBg := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":              "CASCADE_RUN_STATUS_IDLE",
		"backgroundTaskCount": 1,
		"notFullyIdle":        true,
		"stepCount":           10,
		"lastModifiedTime":    recent,
	}, 0, now)
	if !stUninspectedBg.IsWorking || stUninspectedBg.ResolvedStatus != ResolvedStatusRunning {
		t.Fatalf("uninspected backgroundTaskCount/notFullyIdle must remain RUNNING: %+v", stUninspectedBg)
	}

	stInspectedDaemonOnly := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":              "CASCADE_RUN_STATUS_IDLE",
		"hasRunningTasks":     false,
		"backgroundTaskCount": 1,
		"notFullyIdle":        true,
		"stepCount":           10,
		"lastModifiedTime":    recent,
	}, 0, now)
	if stInspectedDaemonOnly.IsWorking || stInspectedDaemonOnly.ResolvedStatus != ResolvedStatusIdle {
		t.Fatalf("explicit hasRunningTasks=false must keep daemon-only/idle conversation IDLE: %+v", stInspectedDaemonOnly)
	}
}

func TestIsSubagentBusyFresh_RejectsStaleIdleSubagent(t *testing.T) {
	now := time.Date(2026, 12, 15, 22, 0, 0, 0, time.UTC)
	if !isSubagentBusyFresh("CASCADE_RUN_STATUS_RUNNING", now.Add(-8*time.Hour), now) {
		t.Fatal("actively RUNNING subagent within 12h must remain fresh")
	}
	if isSubagentBusyFresh("CASCADE_RUN_STATUS_RUNNING", now.Add(-48*time.Hour), now) {
		t.Fatal("zombie >12h RUNNING subagent must not resurrect completed parent")
	}
	if !isSubagentBusyFresh("CASCADE_RUN_STATUS_IDLE", now.Add(-2*time.Hour), now) {
		t.Fatal("recent IDLE busy subagent within 6h must remain active")
	}
	if isSubagentBusyFresh("CASCADE_RUN_STATUS_IDLE", now.Add(-24*time.Hour), now) {
		t.Fatal("stale >6h IDLE subagent must not resurrect completed parent")
	}
	if !isSubagentBusyFresh("CASCADE_RUN_STATUS_IDLE", time.Time{}, now) {
		t.Fatal("zero modTime fallback must preserve backwards compatibility")
	}
}

func TestShouldStripSummaryIsUnreadForClient(t *testing.T) {
	mkReq := func(ua string, widgetLite bool) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", nil)
		if ua != "" {
			r.Header.Set("User-Agent", ua)
		}
		if widgetLite {
			r.Header.Set("X-Widget-Lite", "1")
		}
		return r
	}

	cases := []struct {
		name   string
		req    *http.Request
		want   bool
	}{
		{"nil request", nil, false},
		{"empty UA", mkReq("", false), false},
		{"iOS Build 88 URLSession", mkReq("Multigravity/88 CFNetwork/3826.400.120 Darwin/27.2.0", false), true},
		{"iOS Build 90 URLSession", mkReq("Multigravity/90 CFNetwork/3826.400.120 Darwin/27.2.0", false), true},
		{"iOS Build 91 URLSession", mkReq("Multigravity/91 CFNetwork/3826.400.120 Darwin/27.2.0", false), true},
		{"iOS Build 92 URLSession (fixed)", mkReq("Multigravity/92 CFNetwork/3826.400.120 Darwin/27.2.0", false), false},
		{"iOS WidgetKit on Build 90", mkReq("Multigravity/90 CFNetwork/3826.400.120 Darwin/27.2.0", true), false},
		{"iOS Tailscale legacy HTTP11Codec", mkReq("Multigravity/1.2.5 (iOS)", false), true},
		{"iOS WS 1.3.4 without build", mkReq("Multigravity/1.3.4 (iPhone; iOS)", false), true},
		{"iOS WS 1.3.4 build 91", mkReq("Multigravity/1.3.4 (iPhone; iOS; build 91)", false), true},
		{"iOS WS 1.3.4 build 92 (fixed)", mkReq("Multigravity/1.3.4 (iPhone; iOS; build 92)", false), false},
		{"iOS Tailscale 1.3.4 build 92 (fixed)", mkReq("Multigravity/1.3.4 (iOS; build 92)", false), false},
		{"iOS WS 1.3.5 (fixed)", mkReq("Multigravity/1.3.5 (iPhone; iOS)", false), false},
		{"Android OkHttp", mkReq("okhttp/4.12.0", false), false},
		{"Desktop Safari/Chrome", mkReq("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", false), false},
		{"Probe UA", mkReq("Multigravity-Probe/1.0", false), false},
	}

	for _, tc := range cases {
		if got := ShouldStripSummaryIsUnreadForClient(tc.req); got != tc.want {
			t.Errorf("%s: ShouldStripSummaryIsUnreadForClient = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestStripIsUnreadFromTrajectorySummariesJSONAndDelta(t *testing.T) {
	origResp := []byte(`{"archivedCount":2,"trajectorySummaries":{"c1":{"status":"CASCADE_RUN_STATUS_IDLE","resolvedStatus":"IDLE","isUnread":true,"activeTier":3,"annotations":{"title":"hello"}},"c2":{"status":"CASCADE_RUN_STATUS_RUNNING","isUnread":false}}}`)
	stripped := StripIsUnreadFromTrajectorySummariesJSON(origResp)

	var decoded struct {
		ArchivedCount       int                        `json:"archivedCount"`
		TrajectorySummaries map[string]map[string]any  `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(stripped, &decoded); err != nil {
		t.Fatalf("unmarshal stripped: %v", err)
	}
	if decoded.ArchivedCount != 2 {
		t.Fatalf("archivedCount = %d, want 2", decoded.ArchivedCount)
	}
	for _, cid := range []string{"c1", "c2"} {
		entry := decoded.TrajectorySummaries[cid]
		if entry == nil {
			t.Fatalf("missing entry %s", cid)
		}
		if _, has := entry["isUnread"]; has {
			t.Fatalf("entry %s must not contain isUnread after strip: %+v", cid, entry)
		}
	}
	if decoded.TrajectorySummaries["c1"]["resolvedStatus"] != "IDLE" || decoded.TrajectorySummaries["c1"]["activeTier"] != float64(3) {
		t.Fatalf("other canonical fields must be preserved: %+v", decoded.TrajectorySummaries["c1"])
	}

	// Delta strip must clone without mutating the shared SummariesDeltaPayload.
	origDelta := &SummariesDeltaPayload{
		BaseRev: 7,
		Upserted: map[string]json.RawMessage{
			"c1": json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","isUnread":true,"activeTier":3}`),
		},
		Removed: []string{"old-1"},
	}
	strippedDelta := StripIsUnreadFromSummariesDelta(origDelta)
	if strippedDelta == origDelta {
		t.Fatalf("expected cloned SummariesDeltaPayload when stripping isUnread")
	}
	if strings.Contains(string(strippedDelta.Upserted["c1"]), `"isUnread"`) {
		t.Fatalf("stripped delta still contains isUnread: %s", string(strippedDelta.Upserted["c1"]))
	}
	if !strings.Contains(string(origDelta.Upserted["c1"]), `"isUnread":true`) {
		t.Fatalf("shared original delta must not be mutated: %s", string(origDelta.Upserted["c1"]))
	}
}

func TestGetAllCascadeTrajectories_IOSDateGEUnreadShieldAndCacheIsolation(t *testing.T) {
	recent := time.Now().UTC().Add(-5 * time.Minute).Format(time.RFC3339)
	p, cleanup := newMockArchivedUpstreamProxy(t, map[string]map[string]interface{}{
		"conv-unread": {
			"summary":          "Unread test",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        4,
			"lastModifiedTime": recent,
		},
	})
	defer cleanup()

	call := func(ua string, widgetLite bool) (int, string, map[string]map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Exclude-Archived", "1")
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		if widgetLite {
			req.Header.Set("X-Widget-Lite", "1")
		}
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		var env struct {
			TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
		}
		if rec.Code == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("unmarshal response for UA=%q: %v", ua, err)
			}
		}
		return rec.Code, rec.Header().Get("ETag"), env.TrajectorySummaries
	}

	// 1. Android / modern client gets isUnread: true.
	codeA, etagA, sumA := call("okhttp/4.12.0", false)
	if codeA != http.StatusOK || sumA["conv-unread"]["isUnread"] != true {
		t.Fatalf("Android client expected isUnread=true, got code=%d entry=%+v", codeA, sumA["conv-unread"])
	}

	// 2. Vulnerable iOS Build 90 must NOT get isUnread (and gets a distinct ETag / cache slot).
	codeIOS90, etagIOS90, sumIOS90 := call("Multigravity/90 CFNetwork/3826.400.120 Darwin/27.2.0", false)
	if codeIOS90 != http.StatusOK {
		t.Fatalf("iOS Build 90 status = %d, want 200", codeIOS90)
	}
	if _, has := sumIOS90["conv-unread"]["isUnread"]; has {
		t.Fatalf("iOS Build 90 must omit isUnread to prevent iOS 27.2.0 Date.>= crash, got %+v", sumIOS90["conv-unread"])
	}
	if etagIOS90 == "" || etagIOS90 == etagA {
		t.Fatalf("iOS compat response must have distinct ETag from standard response: ios=%q std=%q", etagIOS90, etagA)
	}

	// 3. Cached HIT for iOS Build 90 still omits isUnread and honors 304 Not Modified.
	req304 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req304.Header.Set("Content-Type", "application/json")
	req304.Header.Set("X-Exclude-Archived", "1")
	req304.Header.Set("User-Agent", "Multigravity/90 CFNetwork/3826.400.120 Darwin/27.2.0")
	req304.Header.Set("If-None-Match", etagIOS90)
	rec304 := httptest.NewRecorder()
	p.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on cached iOS Build 90 ETag match, got %d", rec304.Code)
	}

	// 4. Fixed iOS Build 92 and WidgetKit both continue receiving isUnread=true.
	_, _, sumIOS92 := call("Multigravity/92 CFNetwork/3826.400.120 Darwin/27.2.0", false)
	if sumIOS92["conv-unread"]["isUnread"] != true {
		t.Fatalf("iOS Build 92 expected isUnread=true, got %+v", sumIOS92["conv-unread"])
	}
	_, _, sumWidget := call("Multigravity/90 CFNetwork/3826.400.120 Darwin/27.2.0", true)
	if sumWidget["conv-unread"]["isUnread"] != true {
		t.Fatalf("WidgetKit expected isUnread=true, got %+v", sumWidget["conv-unread"])
	}
}

func TestSideQuestionUnreadSuppressedAndRestoredOnPromote(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	recent := now.Add(-5 * time.Minute).Format(time.RFC3339)
	olderView := now.Add(-30 * time.Minute).Format(time.RFC3339)

	// 1. Active side question with no view time, newer mod time, or legacy markedAsUnread=true -> never unread
	for _, tc := range []struct {
		name string
		sum  map[string]interface{}
	}{
		{
			name: "unviewed_recent_side_question",
			sum: map[string]interface{}{
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        4,
				"lastModifiedTime": recent,
				"isSideQuestion":   true,
			},
		},
		{
			name: "older_view_time_side_question",
			sum: map[string]interface{}{
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        4,
				"lastModifiedTime": recent,
				"isSideQuestion":   true,
				"annotations":      map[string]interface{}{"lastUserViewTime": olderView},
			},
		},
		{
			name: "legacy_marked_unread_side_question",
			sum: map[string]interface{}{
				"status":           "CASCADE_RUN_STATUS_IDLE",
				"stepCount":        4,
				"lastModifiedTime": recent,
				"isSideQuestion":   true,
				"annotations":      map[string]interface{}{"markedAsUnread": true},
			},
		},
	} {
		st := ComputeCanonicalSummaryState(tc.sum, 0, now)
		if !st.IsSideQuestion {
			t.Fatalf("%s: expected IsSideQuestion=true, got %+v", tc.name, st)
		}
		if st.IsUnread || st.TriageBucket != TriageBucketCompleted || st.ActiveTier != -1 {
			t.Fatalf("%s: side question must not be unread/pending/tier3: %+v", tc.name, st)
		}
		if isSummaryLikelyUnread(tc.sum, "CASCADE_RUN_STATUS_IDLE") {
			t.Fatalf("%s: isSummaryLikelyUnread must be false for side question", tc.name)
		}
	}

	// 2. Active side questions still retain RUNNING / ACTION / ERROR statuses & tiers
	stSideRunning := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_RUNNING",
		"stepCount":        3,
		"lastModifiedTime": recent,
		"isSideQuestion":   true,
	}, 0, now)
	if stSideRunning.ResolvedStatus != ResolvedStatusRunning || !stSideRunning.IsWorking || stSideRunning.ActiveTier != 1 || stSideRunning.IsUnread {
		t.Fatalf("running side question state mismatch: %+v", stSideRunning)
	}

	stSideAction := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_WAITING_FOR_USER",
		"needsInput":       true,
		"actionKind":       ActionKindApproval,
		"stepCount":        3,
		"lastModifiedTime": recent,
		"isSideQuestion":   true,
	}, 0, now)
	if stSideAction.ResolvedStatus != ResolvedStatusAction || stSideAction.TriageBucket != TriageBucketPending || stSideAction.ActiveTier != 0 || stSideAction.IsUnread {
		t.Fatalf("action side question state mismatch: %+v", stSideAction)
	}

	stSideError := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_ERROR",
		"hasError":         true,
		"stepCount":        3,
		"lastModifiedTime": recent,
		"isSideQuestion":   true,
	}, 0, now)
	if stSideError.ResolvedStatus != ResolvedStatusError || stSideError.TriageBucket != TriageBucketError || stSideError.ActiveTier != 2 || stSideError.IsUnread {
		t.Fatalf("error side question state mismatch: %+v", stSideError)
	}

	// 3. Promoted standalone conversation (even if upstream still carries SIDE_QUESTION trajectoryType)
	// has isSideQuestion cleared and resumes normal unread semantics.
	stPromoted := ComputeCanonicalSummaryState(map[string]interface{}{
		"status":           "CASCADE_RUN_STATUS_IDLE",
		"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
		"stepCount":        5,
		"lastModifiedTime": recent,
	}, 0, now)
	if stPromoted.IsSideQuestion || !stPromoted.IsUnread || stPromoted.TriageBucket != TriageBucketPending || stPromoted.ActiveTier != 3 {
		t.Fatalf("promoted standalone conversation must restore unread semantics: %+v", stPromoted)
	}

	// 4. Prewarm classifier skips idle unviewed side question even on raw upstream trajectoryType,
	// while keeping running side question eligible.
	rawIdleSide := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","stepCount":4,"lastModifiedTime":"` + time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339) + `"}`)
	if _, ok := classifyPrewarmCandidate("side-idle-prewarm", rawIdleSide); ok {
		t.Fatalf("idle unviewed side question must not enter unread prewarm tier")
	}
	rawRunningSide := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_RUNNING","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","stepCount":4,"lastModifiedTime":"` + time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339) + `"}`)
	if cand, ok := classifyPrewarmCandidate("side-running-prewarm", rawRunningSide); !ok || cand.priority != 4 {
		t.Fatalf("running side question must remain prewarm-eligible at priority 4, got ok=%v cand=%+v", ok, cand)
	}

	// 5. End-to-end GetAllCascadeTrajectories: active side question gets isUnread=false and clears
	// legacy markedAsUnread=true, while promoted standalone session restores isUnread=true.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()
	t.Cleanup(func() {
		forkLineageMu.Lock()
		forkLineageCache = nil
		forkLineagePath = ""
		forkLineageMu.Unlock()
	})
	modRecent := time.Now().UTC().Add(-3 * time.Minute).Format(time.RFC3339)
	const sideID = "side-unread-e2e"
	const promotedID = "promoted-unread-e2e"
	recordPromotedForkLineage(promotedID, "old-ephemeral-side", "parent-main", "Parent Main", false)

	p, cleanup := newMockArchivedUpstreamProxy(t, map[string]map[string]interface{}{
		sideID: {
			"summary":          "Side Question Unread Check",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"stepCount":        4,
			"lastModifiedTime": modRecent,
			"annotations": map[string]interface{}{
				"title":          "Side Question Unread Check",
				"markedAsUnread": true,
			},
		},
		promotedID: {
			"summary":          "Promoted Standalone Check",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"stepCount":        6,
			"lastModifiedTime": modRecent,
		},
	})
	defer cleanup()

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Type", "ios")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status = %d, want 200", rec.Code)
	}
	var env struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	sideEntry := env.TrajectorySummaries[sideID]
	if sideEntry == nil || sideEntry["isSideQuestion"] != true {
		t.Fatalf("expected active side question entry, got %+v", sideEntry)
	}
	if sideEntry["isUnread"] != false {
		t.Fatalf("active side question must emit isUnread=false, got %+v", sideEntry)
	}
	if ann, _ := sideEntry["annotations"].(map[string]any); ann != nil && ann["markedAsUnread"] == true {
		t.Fatalf("active side question must clear legacy markedAsUnread=true in outbound response, got %+v", ann)
	}
	promotedEntry := env.TrajectorySummaries[promotedID]
	if promotedEntry == nil || promotedEntry["isSideQuestion"] == true {
		t.Fatalf("promoted standalone entry must not be flagged isSideQuestion=true, got %+v", promotedEntry)
	}
	if promotedEntry["isUnread"] != true {
		t.Fatalf("promoted standalone entry must restore isUnread=true, got %+v", promotedEntry)
	}
}
