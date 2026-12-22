package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
)

type stubCIAlertSink struct {
	mu      sync.Mutex
	notifs  []CIRunItem
	cascIDs []string
}

func (s *stubCIAlertSink) OnTrajectoryUpdate(*TrajectoryDetails) {}

func (s *stubCIAlertSink) OnCIRunCompleted(cascadeID string, run CIRunItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cascIDs = append(s.cascIDs, cascadeID)
	s.notifs = append(s.notifs, run)
}

func TestParseGitHubActionsRunURL(t *testing.T) {
	ref, ok := ParseGitHubActionsRunURL("https://github.com/GHSaiMo/antigravity-mobile/actions/runs/50692524446/job/156423326703")
	if !ok {
		t.Fatalf("expected valid actions run URL")
	}
	if ref.Host != "github.com" || ref.Owner != "GHSaiMo" || ref.Repo != "antigravity-mobile" || ref.RunID != 50692524446 {
		t.Fatalf("unexpected parsed ref: %+v", ref)
	}

	if _, ok := ParseGitHubActionsRunURL("https://evil.example.com/GHSaiMo/antigravity-mobile/actions/runs/12345"); ok {
		t.Fatalf("expected non-allowlisted host to be rejected")
	}
	if _, ok := ParseGitHubActionsRunURL("https://github.com/GHSaiMo/antigravity-mobile/pull/42"); ok {
		t.Fatalf("expected PR URL not to match actions run parser")
	}
}

func TestSelectPrimaryCIJobIndex(t *testing.T) {
	jobs := []CIJobItem{
		{ID: 1, Name: "resolve-meta", Status: "completed", Conclusion: "success", TotalSteps: 3},
		{ID: 2, Name: "build-gateway", Status: "in_progress", TotalSteps: 5},
		{ID: 3, Name: "build-android", Status: "in_progress", TotalSteps: 20},
		{ID: 4, Name: "publish", Status: "queued", TotalSteps: 4},
	}
	if got := selectPrimaryCIJobIndex(jobs); got != 2 {
		t.Fatalf("expected largest running job index 2, got %d", got)
	}
	jobs[0].Conclusion = "failure"
	if got := selectPrimaryCIJobIndex(jobs); got != 0 {
		t.Fatalf("expected failed job index 0 to take priority, got %d", got)
	}
}

func TestDetectCascadeCISignals_URLCommandAndWorkspace(t *testing.T) {
	tmp := t.TempDir()
	gitDir := filepath.Join(tmp, ".git")
	if err := os.MkdirAll(filepath.Join(gitDir, "refs", "heads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "refs", "heads", "main"), []byte("3025ef3201495a5b3670b9153ae074a77339acab\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte("[remote \"origin\"]\n\turl = git@github.com:GHSaiMo/antigravity-mobile.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := &Proxy{}
	now := time.Now().UTC()
	stepIdx := 2
	details := &TrajectoryDetails{
		CascadeID:    "casc-ci-1",
		WorkspaceURI: localPathToFileURI(tmp),
		AllMessages: []CascadeMessageItem{
			{
				ID:        "msg-2",
				Type:      "agent",
				Text:      "已推送 tag，可在此查看 https://github.com/GHSaiMo/antigravity-mobile/actions/runs/50692881204",
				StepIndex: &stepIdx,
				Timestamp: now.Format(time.RFC3339),
			},
		},
		Steps: []TrajectoryStep{
			{
				Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
				Status: "CORTEX_STEP_STATUS_DONE",
				RunCommand: &TrajectoryRunCommand{
					CommandLine: "git tag v1.3.9 && git push origin v1.3.9",
				},
			},
		},
	}
	details.Steps[0].Metadata.CompletedAt = now.Format(time.RFC3339)

	sig := p.detectCascadeCISignals(details)
	if sig.Owner != "GHSaiMo" || sig.Repo != "antigravity-mobile" || sig.Branch != "main" || sig.HeadSHA != "3025ef3201495a5b3670b9153ae074a77339acab" {
		t.Fatalf("unexpected workspace git metadata: %+v", sig)
	}
	if len(sig.ExplicitRefs) != 1 || sig.ExplicitRefs[0].RunID != 50692881204 || sig.ExplicitRefs[0].AnchorMessageID != "msg-2" {
		t.Fatalf("expected explicit run ref anchored to msg-2, got %+v", sig.ExplicitRefs)
	}
	if !sig.HasPushOrCI || sig.PushSource != "command" {
		t.Fatalf("expected command push/tag signal, got %+v", sig)
	}
	foundTag := false
	for _, r := range sig.PushRefs {
		if r == "v1.3.9" {
			foundTag = true
		}
	}
	if !foundTag {
		t.Fatalf("expected v1.3.9 in pushRefs, got %+v", sig.PushRefs)
	}
}

func TestHandleGitHubActionsRuns_ETagAndWatchNotification(t *testing.T) {
	var runPhase atomic.Int32 // 0 = in_progress, 1 = completed/success
	var runCalls atomic.Int32
	var notModHits atomic.Int32

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/GHSaiMo/antigravity-mobile/actions/runs/99001":
			runCalls.Add(1)
			phase := runPhase.Load()
			etag := `"run-v1"`
			if phase == 1 {
				etag = `"run-v2"`
			}
			if r.Header.Get("If-None-Match") == etag {
				notModHits.Add(1)
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", etag)
			w.Header().Set("Content-Type", "application/json")
			status := "in_progress"
			conclusion := ""
			if phase == 1 {
				status = "completed"
				conclusion = "success"
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"id":             99001,
				"name":           "Release Multigravity",
				"head_branch":    "v1.3.9",
				"head_sha":       "abcdef1234567890",
				"status":         status,
				"conclusion":     conclusion,
				"html_url":       "https://github.com/GHSaiMo/antigravity-mobile/actions/runs/99001",
				"run_attempt":    1,
				"run_started_at": "2026-12-21T02:00:00Z",
				"updated_at":     "2026-12-21T02:01:00Z",
			})
		case r.URL.Path == "/repos/GHSaiMo/antigravity-mobile/actions/runs/99001/jobs":
			w.Header().Set("Content-Type", "application/json")
			phase := runPhase.Load()
			step2Status := "in_progress"
			step2Conc := ""
			jobStatus := "in_progress"
			jobConc := ""
			if phase == 1 {
				step2Status = "completed"
				step2Conc = "success"
				jobStatus = "completed"
				jobConc = "success"
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"jobs": []map[string]interface{}{
					{
						"id":         88001,
						"name":       "build-android",
						"status":     jobStatus,
						"conclusion": jobConc,
						"started_at": "2026-12-21T02:00:05Z",
						"steps": []map[string]interface{}{
							{"number": 1, "name": "Checkout", "status": "completed", "conclusion": "success"},
							{"number": 2, "name": "Assemble APK", "status": step2Status, "conclusion": step2Conc},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ghSrv.Close()

	p := &Proxy{queueStopCh: make(chan struct{})}
	defer close(p.queueStopCh)
	p.ciActions.apiBaseOverride = ghSrv.URL
	p.ciActions.tokenOverride = "test-token"
	p.ciActions.httpClientOverride = ghSrv.Client()
	sink := &stubCIAlertSink{}
	p.SetNotificationSink(sink)

	// 1. Fetch run via POST /gateway/github/actions/runs
	reqBody := `{"cascadeId":"casc-watch-1","urls":["https://github.com/GHSaiMo/antigravity-mobile/actions/runs/99001"]}`
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/gateway/github/actions/runs", strings.NewReader(reqBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Runs []CIRunItem `json:"runs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Runs) != 1 {
		t.Fatalf("expected 1 CI run, got %d", len(resp.Runs))
	}
	if resp.Runs[0].WorkflowName != "Release Multigravity" || resp.Runs[0].Jobs[0].CompletedSteps != 1 || resp.Runs[0].Jobs[0].TotalSteps != 2 {
		t.Fatalf("unexpected CI run payload: %+v", resp.Runs[0])
	}

	// 2. Re-fetch directly via fetchGitHubJSONWithETag after TTL expires -> should hit 304 Not Modified
	p.ciActions.mu.Lock()
	for k, v := range p.ciActions.etagCache {
		v.FetchedAt = time.Now().Add(-time.Minute)
		p.ciActions.etagCache[k] = v
	}
	p.ciActions.mu.Unlock()
	if _, err := p.fetchGitHubJSONWithETag(context.Background(), ghSrv.URL+"/repos/GHSaiMo/antigravity-mobile/actions/runs/99001", "github.com", time.Second, false); err != nil {
		t.Fatalf("ETag fetch failed: %v", err)
	}
	if notModHits.Load() < 1 {
		t.Fatalf("expected HTTP 304 ETag reuse, got %d hits", notModHits.Load())
	}

	// 3. Guest share device must be blocked from mutating CI watches
	guestReq := httptest.NewRequest(http.MethodPost, "/gateway/github/actions/watch", strings.NewReader(`{"owner":"GHSaiMo","repo":"antigravity-mobile","runId":99001,"cascadeId":"casc-watch-1","enabled":true}`))
	guestCtx := context.WithValue(guestReq.Context(), auth.GuestShareContextKey, &auth.GuestShare{CascadeID: "casc-watch-1"})
	guestRec := httptest.NewRecorder()
	p.ServeHTTP(guestRec, guestReq.WithContext(guestCtx))
	if guestRec.Code != http.StatusForbidden {
		t.Fatalf("expected guest watch mutation to return 403, got %d", guestRec.Code)
	}

	// 4. Enable notification watch on run 99001
	watchReq := httptest.NewRequest(http.MethodPost, "/gateway/github/actions/watch", strings.NewReader(`{"owner":"GHSaiMo","repo":"antigravity-mobile","runId":99001,"cascadeId":"casc-watch-1","enabled":true}`))
	watchRec := httptest.NewRecorder()
	p.ServeHTTP(watchRec, watchReq)
	if watchRec.Code != http.StatusOK {
		t.Fatalf("expected watch 200, got %d: %s", watchRec.Code, watchRec.Body.String())
	}

	// 5. Transition GitHub run to completed/success and trigger one watcher poll -> dispatches notification once!
	runPhase.Store(1)
	_ = p.pollWatchedCIRunsOnce(context.Background())

	sink.mu.Lock()
	gotNotifs := len(sink.notifs)
	var firstRun CIRunItem
	if gotNotifs > 0 {
		firstRun = sink.notifs[0]
	}
	sink.mu.Unlock()
	if gotNotifs != 1 || firstRun.Conclusion != "success" || firstRun.RunID != 99001 {
		t.Fatalf("expected exactly 1 completion notification for run 99001, got %d (%+v)", gotNotifs, firstRun)
	}

	// Second poll must NOT duplicate notification
	_ = p.pollWatchedCIRunsOnce(context.Background())
	sink.mu.Lock()
	dupCount := len(sink.notifs)
	sink.mu.Unlock()
	if dupCount != 1 {
		t.Fatalf("expected deduped single notification, got %d", dupCount)
	}
}

func makeTempGitHubRepo(t *testing.T, branch, headSHA, remoteURL string) string {
	t.Helper()
	tmp := t.TempDir()
	gitDir := filepath.Join(tmp, ".git")
	if err := os.MkdirAll(filepath.Join(gitDir, "refs", "heads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/"+branch+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "refs", "heads", branch), []byte(headSHA+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte("[remote \"origin\"]\n\turl = "+remoteURL+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return tmp
}

func TestDetectCascadeCISignals_PlainTextRunIDAndSummaryFallback(t *testing.T) {
	repoDir := makeTempGitHubRepo(t, "main", "c014628933f9117b773f545eb31371de7526fac3", "git@github.com:GHSaiMo/antigravity-mobile.git")
	now := time.Now().UTC()

	// 1. Plain-text backticked Run ID + summary cache fallback when details.WorkspaceURI is empty.
	p := &Proxy{}
	p.allTrajectories.entries = map[string]json.RawMessage{
		"casc-plain-1": json.RawMessage(`{"workspaces":[{"workspaceFolderAbsoluteUri":` + jsonStringLiteral(localPathToFileURI(repoDir)) + `}]}`),
	}
	details := &TrajectoryDetails{
		CascadeID:    "casc-plain-1",
		WorkspaceURI: "", // intentionally omitted to exercise LookupSummaryRaw fallback
		AllMessages: []CascadeMessageItem{
			{
				ID:        "msg-9",
				Type:      "agent",
				Text:      "CI 核对中：正在后台跟进 GitHub Actions Run `50919372324`（含新增的 `relay-docker` 双架构编译与容器冒烟测试），跑完后会同步结果。",
				Timestamp: now.Format(time.RFC3339),
			},
		},
	}
	sig := p.detectCascadeCISignals(details)
	if sig.Owner != "GHSaiMo" || sig.Repo != "antigravity-mobile" || sig.HeadSHA != "c014628933f9117b773f545eb31371de7526fac3" {
		t.Fatalf("expected summary fallback to populate repo meta, got %+v", sig)
	}
	if len(sig.ExplicitRefs) != 1 || sig.ExplicitRefs[0].RunID != 50919372324 || sig.ExplicitRefs[0].Owner != "GHSaiMo" {
		t.Fatalf("expected plain-text Actions Run ID 50919372324 to be extracted, got %+v", sig.ExplicitRefs)
	}

	// 2. Cross-repo URL must NOT be duplicated onto the local workspace repo by plain-text extractor.
	detailsCross := &TrajectoryDetails{
		CascadeID:    "casc-plain-2",
		WorkspaceURI: localPathToFileURI(repoDir),
		AllMessages: []CascadeMessageItem{
			{
				ID:        "msg-10",
				Type:      "agent",
				Text:      "GitHub Actions Run `50919372324` at https://github.com/other-org/other-repo/actions/runs/50919372324",
				Timestamp: now.Format(time.RFC3339),
			},
		},
	}
	sigCross := p.detectCascadeCISignals(detailsCross)
	if len(sigCross.ExplicitRefs) != 1 || sigCross.ExplicitRefs[0].Owner != "other-org" || sigCross.ExplicitRefs[0].Repo != "other-repo" {
		t.Fatalf("expected cross-repo URL to take precedence without duplicating onto local repo, got %+v", sigCross.ExplicitRefs)
	}

	// 3. When WorkspaceURI and summary cache are both empty, gh run watch / plain Run ID populate PendingRunIDs
	// and materialize cleanly once repo metadata is resolved.
	pEmpty := &Proxy{}
	detailsNoWS := &TrajectoryDetails{
		CascadeID: "casc-no-ws",
		RunningTasks: []RunningTaskItem{
			{CommandLine: "gh run watch 50919372324 --exit-status", StartedAt: now.Format(time.RFC3339)},
		},
	}
	sigNoWS := pEmpty.detectCascadeCISignals(detailsNoWS)
	if len(sigNoWS.PendingRunIDs) != 1 || sigNoWS.PendingRunIDs[0].RunID != 50919372324 {
		t.Fatalf("expected pending run ID 50919372324 when repo unknown, got %+v", sigNoWS.PendingRunIDs)
	}
	sigNoWS.Host = "github.com"
	sigNoWS.Owner = "GHSaiMo"
	sigNoWS.Repo = "antigravity-mobile"
	materializePendingCIRunIDs(&sigNoWS)
	if len(sigNoWS.ExplicitRefs) != 1 || sigNoWS.ExplicitRefs[0].RunID != 50919372324 || len(sigNoWS.PendingRunIDs) != 0 {
		t.Fatalf("expected materialized explicit ref 50919372324, got refs=%+v pending=%+v", sigNoWS.ExplicitRefs, sigNoWS.PendingRunIDs)
	}
}

func jsonStringLiteral(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestCachedCIRunsForCascade_PostPushRetryRecoversDelayedRun(t *testing.T) {
	repoDir := makeTempGitHubRepo(t, "main", "c014628933f9117b773f545eb31371de7526fac3", "git@github.com:GHSaiMo/antigravity-mobile.git")
	var listCalls atomic.Int32

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/repos/GHSaiMo/antigravity-mobile/actions/runs":
			call := listCalls.Add(1)
			// Simulate GitHub Actions lag: first probe returns empty (for head_sha + branch + unfiltered),
			// subsequent retry probe returns the newly spawned queued run.
			if r.URL.Query().Get("head_sha") == "c014628933f9117b773f545eb31371de7526fac3" && call >= 4 {
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"workflow_runs": []map[string]interface{}{
						{
							"id":            50919372324,
							"name":          "CI",
							"display_title": "feat(relay,ci): add multi-arch GHCR Docker image",
							"head_branch":   "main",
							"head_sha":      "c014628933f9117b773f545eb31371de7526fac3",
							"status":        "queued",
							"html_url":      "https://github.com/GHSaiMo/antigravity-mobile/actions/runs/50919372324",
							"created_at":    time.Now().UTC().Format(time.RFC3339),
						},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"workflow_runs": []interface{}{}})
		case r.URL.Path == "/repos/GHSaiMo/antigravity-mobile/actions/runs/50919372324/jobs":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jobs": []interface{}{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ghSrv.Close()

	p := &Proxy{queueStopCh: make(chan struct{})}
	defer close(p.queueStopCh)
	p.ciActions.apiBaseOverride = ghSrv.URL
	p.ciActions.tokenOverride = "test-token"
	p.ciActions.httpClientOverride = ghSrv.Client()
	p.ciActions.retryDelaysOverride = []time.Duration{15 * time.Millisecond, 25 * time.Millisecond}

	touchCh, cleanupTouch := p.registerStreamTouchListener("casc-delayed-ci")
	defer cleanupTouch()

	now := time.Now().UTC()
	details := &TrajectoryDetails{
		CascadeID:    "casc-delayed-ci",
		WorkspaceURI: localPathToFileURI(repoDir),
		Steps: []TrajectoryStep{
			{
				Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
				Status: "CORTEX_STEP_STATUS_DONE",
				RunCommand: &TrajectoryRunCommand{
					CommandLine: "git commit -m 'feat' && git push origin main",
				},
			},
		},
	}
	details.Steps[0].Metadata.CompletedAt = now.Format(time.RFC3339)

	// Trigger once (simulating stream frame right after git push), then stay completely idle.
	if initial := p.cachedCIRunsForCascade(details); len(initial) != 0 {
		t.Fatalf("expected cold cache to return empty synchronously, got %d", len(initial))
	}

	// Wait for staggered retry to discover the run and wake the idle stream via notifyStreamTouch.
	deadline := time.After(2 * time.Second)
	for {
		select {
		case <-touchCh:
			if sig := p.ciRunsSignature("casc-delayed-ci"); sig != "" {
				runs := p.cachedCIRunsForCascade(details)
				if len(runs) != 1 || runs[0].RunID != 50919372324 {
					t.Fatalf("expected run 50919372324 after retry, got %+v", runs)
				}
				return
			}
		case <-deadline:
			t.Fatalf("timed out waiting for delayed CI run to load via post-push retry (listCalls=%d)", listCalls.Load())
		}
	}
}

func TestCachedCIRunsForCascade_SignalChangeBypassesEmptyCacheTTL(t *testing.T) {
	repoDir := makeTempGitHubRepo(t, "main", "c014628933f9117b773f545eb31371de7526fac3", "git@github.com:GHSaiMo/antigravity-mobile.git")

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/GHSaiMo/antigravity-mobile/actions/runs":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"workflow_runs": []interface{}{}})
		case "/repos/GHSaiMo/antigravity-mobile/actions/runs/50919372324":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"id":          50919372324,
				"name":        "CI",
				"head_branch": "main",
				"status":      "in_progress",
				"html_url":    "https://github.com/GHSaiMo/antigravity-mobile/actions/runs/50919372324",
			})
		case "/repos/GHSaiMo/antigravity-mobile/actions/runs/50919372324/jobs":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jobs": []interface{}{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ghSrv.Close()

	p := &Proxy{queueStopCh: make(chan struct{})}
	defer close(p.queueStopCh)
	p.ciActions.apiBaseOverride = ghSrv.URL
	p.ciActions.tokenOverride = "test-token"
	p.ciActions.httpClientOverride = ghSrv.Client()
	// Use a long retry delay so only signal-change invalidation can trigger the immediate fetch.
	p.ciActions.retryDelaysOverride = []time.Duration{10 * time.Second}

	touchCh, cleanupTouch := p.registerStreamTouchListener("casc-sig-change")
	defer cleanupTouch()

	now := time.Now().UTC()
	detailsBefore := &TrajectoryDetails{
		CascadeID:    "casc-sig-change",
		WorkspaceURI: localPathToFileURI(repoDir),
		Steps: []TrajectoryStep{
			{
				Type:       "CORTEX_STEP_TYPE_RUN_COMMAND",
				Status:     "CORTEX_STEP_STATUS_DONE",
				RunCommand: &TrajectoryRunCommand{CommandLine: "git push origin main"},
			},
		},
	}
	detailsBefore.Steps[0].Metadata.CompletedAt = now.Format(time.RFC3339)

	// Populate empty cache entry (simulating fresh 15s TTL after initial push miss).
	_ = p.resolveCIRunsForSignalsWithStatus(context.Background(), "casc-sig-change", p.detectCascadeCISignals(detailsBefore), "", false)

	// Immediately afterward (well within 15s TTL), Agent outputs plain-text Run ID 50919372324.
	detailsAfter := *detailsBefore
	detailsAfter.AllMessages = []CascadeMessageItem{
		{
			ID:        "msg-after",
			Type:      "agent",
			Text:      "CI 核对中：正在后台跟进 GitHub Actions Run `50919372324`",
			Timestamp: now.Add(2 * time.Second).Format(time.RFC3339),
		},
	}
	_ = p.cachedCIRunsForCascade(&detailsAfter)

	select {
	case <-touchCh:
		runs := p.cachedCIRunsForCascade(&detailsAfter)
		if len(runs) != 1 || runs[0].RunID != 50919372324 {
			t.Fatalf("expected signal change to bypass 15s empty TTL and load run 50919372324, got %+v", runs)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for signal-change cache invalidation to load run 50919372324")
	}
}

func TestResolveCIRuns_ErrorPreservesExistingCache(t *testing.T) {
	var failMode atomic.Bool
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failMode.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/GHSaiMo/antigravity-mobile/actions/runs/99002":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"id":          99002,
				"name":        "CI",
				"head_branch": "main",
				"status":      "in_progress",
				"html_url":    "https://github.com/GHSaiMo/antigravity-mobile/actions/runs/99002",
			})
		case "/repos/GHSaiMo/antigravity-mobile/actions/runs/99002/jobs":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jobs": []interface{}{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ghSrv.Close()

	p := &Proxy{queueStopCh: make(chan struct{})}
	defer close(p.queueStopCh)
	p.ciActions.apiBaseOverride = ghSrv.URL
	p.ciActions.tokenOverride = "test-token"
	p.ciActions.httpClientOverride = ghSrv.Client()

	sig := detectedCascadeCISignals{
		ExplicitRefs: []CIRunRef{{Host: "github.com", Owner: "GHSaiMo", Repo: "antigravity-mobile", RunID: 99002}},
	}
	res1 := p.resolveCIRunsForSignalsWithStatus(context.Background(), "casc-keep-cache", sig, "", true)
	if len(res1.runs) != 1 || res1.hadError {
		t.Fatalf("expected initial fetch to succeed with 1 run, got runs=%d err=%v", len(res1.runs), res1.hadError)
	}

	// Simulate transient GitHub 502 error on forced refresh (without etag fallback).
	p.ciActions.mu.Lock()
	p.ciActions.etagCache = nil
	p.ciActions.mu.Unlock()
	failMode.Store(true)

	res2 := p.resolveCIRunsForSignalsWithStatus(context.Background(), "casc-keep-cache", sig, "", true)
	if !res2.hadError {
		t.Fatalf("expected hadError=true on 502 response")
	}

	p.ciActions.mu.Lock()
	cached := cloneCIRunItems(p.ciActions.cascadeCache["casc-keep-cache"].Runs)
	p.ciActions.mu.Unlock()
	if len(cached) != 1 || cached[0].RunID != 99002 {
		t.Fatalf("expected existing cached CI run to be preserved on API error, got %+v", cached)
	}
}

func TestResolveGitHubAuthToken_ShortNegativeCacheTTL(t *testing.T) {
	t.Setenv("MGY_GITHUB_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("MGY_DISABLE_GH_CLI", "")

	baseNow := time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC)
	curNow := baseNow
	p := &Proxy{}
	p.ciActions.nowFn = func() time.Time { return curNow }
	p.ciActions.tokenCache = map[string]struct {
		token     string
		fetchedAt time.Time
	}{
		"cached-ok.example.com": {token: "gho_cached_ok", fetchedAt: baseNow},
		"cached-empty.example":  {token: "", fetchedAt: baseNow},
	}

	// Within 15s, both positive and negative entries are served from cache.
	curNow = baseNow.Add(10 * time.Second)
	if got := p.resolveGitHubAuthToken(context.Background(), "cached-ok.example.com"); got != "gho_cached_ok" {
		t.Fatalf("expected positive cached token at +10s, got %q", got)
	}
	if got := p.resolveGitHubAuthToken(context.Background(), "cached-empty.example"); got != "" {
		t.Fatalf("expected negative cached empty token at +10s, got %q", got)
	}

	// After 20s (>15s negative TTL, <10m positive TTL), positive stays cached while empty is eligible for refresh.
	curNow = baseNow.Add(20 * time.Second)
	if got := p.resolveGitHubAuthToken(context.Background(), "cached-ok.example.com"); got != "gho_cached_ok" {
		t.Fatalf("expected positive cached token to remain valid at +20s, got %q", got)
	}
	// Verify negative entry TTL expired by checking tokenCache timestamp gets updated (or attempted) when called.
	p.ciActions.mu.Lock()
	p.ciActions.tokenCache["cached-empty.example"] = struct {
		token     string
		fetchedAt time.Time
	}{token: "", fetchedAt: baseNow}
	p.ciActions.mu.Unlock()
	_ = p.resolveGitHubAuthToken(context.Background(), "cached-empty.example")
	p.ciActions.mu.Lock()
	refreshedAt := p.ciActions.tokenCache["cached-empty.example"].fetchedAt
	p.ciActions.mu.Unlock()
	if lookupGHBinary() != "" && !refreshedAt.Equal(curNow) {
		t.Fatalf("expected negative cache entry to expire after %v and re-probe gh, fetchedAt=%v curNow=%v", ciTokenNegativeCacheTTL, refreshedAt, curNow)
	}
}

func TestCachedCIRunsForCascade_InflightSignalCoalescing(t *testing.T) {
	repoDir := makeTempGitHubRepo(t, "main", "c014628933f9117b773f545eb31371de7526fac3", "git@github.com:GHSaiMo/antigravity-mobile.git")
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var firstOnce sync.Once

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/repos/GHSaiMo/antigravity-mobile/actions/runs":
			firstOnce.Do(func() {
				close(firstStarted)
				<-releaseFirst
			})
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"workflow_runs": []interface{}{}})
		case "/repos/GHSaiMo/antigravity-mobile/actions/runs/50919372324":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"id":          50919372324,
				"name":        "CI",
				"head_branch": "main",
				"status":      "queued",
				"html_url":    "https://github.com/GHSaiMo/antigravity-mobile/actions/runs/50919372324",
			})
		case "/repos/GHSaiMo/antigravity-mobile/actions/runs/50919372324/jobs":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"jobs": []interface{}{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ghSrv.Close()

	p := &Proxy{queueStopCh: make(chan struct{})}
	defer close(p.queueStopCh)
	p.ciActions.apiBaseOverride = ghSrv.URL
	p.ciActions.tokenOverride = "test-token"
	p.ciActions.httpClientOverride = ghSrv.Client()
	p.ciActions.retryDelaysOverride = []time.Duration{10 * time.Second}

	touchCh, cleanupTouch := p.registerStreamTouchListener("casc-coalesce")
	defer cleanupTouch()

	now := time.Now().UTC()
	details1 := &TrajectoryDetails{
		CascadeID:    "casc-coalesce",
		WorkspaceURI: localPathToFileURI(repoDir),
		Steps: []TrajectoryStep{
			{
				Type:       "CORTEX_STEP_TYPE_RUN_COMMAND",
				Status:     "CORTEX_STEP_STATUS_DONE",
				RunCommand: &TrajectoryRunCommand{CommandLine: "git push origin main"},
			},
		},
	}
	details1.Steps[0].Metadata.CompletedAt = now.Format(time.RFC3339)

	// Start first inflight probe (blocked in mock server).
	_ = p.cachedCIRunsForCascade(details1)
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for first probe to start")
	}

	// While first probe is still inflight, a new signal (`gh run watch 50919372324`) arrives.
	details2 := *details1
	details2.RunningTasks = []RunningTaskItem{
		{CommandLine: "gh run watch 50919372324", StartedAt: now.Add(time.Second).Format(time.RFC3339)},
	}
	_ = p.cachedCIRunsForCascade(&details2)

	// Release first probe; the goroutine must drain the queued pending signal immediately.
	close(releaseFirst)

	select {
	case <-touchCh:
		runs := p.cachedCIRunsForCascade(&details2)
		if len(runs) != 1 || runs[0].RunID != 50919372324 {
			t.Fatalf("expected coalesced pending signal to resolve run 50919372324, got %+v", runs)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for coalesced pending signal to notify stream")
	}
}

func TestResolveCIRunTimelineAnchors_ChronologicalAndEarliestMention(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	repoDir := makeTempGitHubRepo(t, "main", "c014628933f9117b773f545eb31371de7526fac3", "git@github.com:GHSaiMo/antigravity-mobile.git")
	base := time.Date(2026, 12, 22, 0, 20, 0, 0, time.UTC)

	details := &TrajectoryDetails{
		CascadeID:    "casc-timeline-1",
		WorkspaceURI: localPathToFileURI(repoDir),
		AllMessages: []CascadeMessageItem{
			{
				ID:        "step-10",
				Type:      "user",
				StepIndex: intPtr(10),
				Text:      "发一下 beta2",
				Timestamp: base.Add(5 * time.Minute).Format(time.RFC3339), // 00:25
			},
			{
				ID:        "tools-11",
				Type:      "tools",
				StartedAt: base.Add(6 * time.Minute).Format(time.RFC3339), // 00:26
				ToolDetails: []ToolDetailItem{
					{
						StepIndex: 11,
						Command:   "git tag v1.3.9-beta.2 && git push origin v1.3.9-beta.2",
						Status:    "done",
					},
					{
						StepIndex: 12,
						Command:   "gh run watch 50910001",
						Status:    "done",
					},
				},
			},
			{
				ID:        "step-13",
				Type:      "agent",
				StepIndex: intPtr(13),
				Text:      "已验证 GHCR HTTP 200，构建链接 https://github.com/GHSaiMo/antigravity-mobile/actions/runs/50910001",
				Timestamp: base.Add(16 * time.Minute).Format(time.RFC3339), // 00:36
			},
			{
				ID:        "step-14",
				Type:      "user",
				StepIndex: intPtr(14),
				Text:      "看下 issue 和 pr 哪些可以让对方在 beta2 里验收的（对应 runs/50910001）",
				Timestamp: base.Add(17 * time.Minute).Format(time.RFC3339), // 00:37
			},
			{
				ID:        "tools-15",
				Type:      "tools",
				StartedAt: base.Add(18 * time.Minute).Format(time.RFC3339), // 00:38
				ToolDetails: []ToolDetailItem{
					{StepIndex: 15, Command: "gh issue list", Status: "running"},
				},
			},
		},
	}

	p := &Proxy{}
	p.ciActions.nowFn = func() time.Time { return base.Add(18 * time.Minute) }

	// 1. Explicit gh run watch + later URL re-quote must anchor to the earliest mention (tools-11 / step 12),
	//    never pulled down to step-14 or tools-15.
	sig := p.detectCascadeCISignals(details)
	if len(sig.ExplicitRefs) != 1 {
		t.Fatalf("expected 1 explicit ref, got %+v", sig.ExplicitRefs)
	}
	if sig.ExplicitRefs[0].RunID != 50910001 || sig.ExplicitRefs[0].AnchorMessageID != "tools-11" {
		t.Fatalf("expected run 50910001 anchored to earliest mention tools-11, got %+v", sig.ExplicitRefs[0])
	}
	if sig.ExplicitRefs[0].AnchorStepIndex == nil || *sig.ExplicitRefs[0].AnchorStepIndex != 12 {
		t.Fatalf("expected run 50910001 anchorStepIndex=12, got %+v", sig.ExplicitRefs[0].AnchorStepIndex)
	}

	// 2. Resolve anchors for three runs:
	//    - runA (command push with 5s clock skew before tools-11) -> tools-11
	//    - runB (workspace_active started at 00:36:30 between step-13 and step-14) -> step-13
	//    - runC (workspace_active started at 00:10 before step-10) -> stays empty (leading slot)
	runs := []CIRunItem{
		{
			Owner:      "GHSaiMo",
			Repo:       "antigravity-mobile",
			RunID:      50910002,
			HeadBranch: "v1.3.9-beta.2",
			Source:     "command",
			StartedAt:  base.Add(6*time.Minute - 5*time.Second).Format(time.RFC3339), // 00:25:55 (clock skew)
		},
		{
			Owner:      "GHSaiMo",
			Repo:       "antigravity-mobile",
			RunID:      50910003,
			HeadBranch: "main",
			Source:     "workspace_active",
			StartedAt:  base.Add(16*time.Minute + 30*time.Second).Format(time.RFC3339), // 00:36:30
		},
		{
			Owner:      "GHSaiMo",
			Repo:       "antigravity-mobile",
			RunID:      50910004,
			HeadBranch: "main",
			Source:     "workspace_active",
			StartedAt:  base.Add(-10 * time.Minute).Format(time.RFC3339), // 00:10 (before first message)
		},
	}
	resolveCIRunTimelineAnchors(details, &sig, runs)

	if runs[0].AnchorMessageID != "tools-11" {
		t.Fatalf("expected push-triggered runA to anchor to tools-11 despite clock skew, got %q", runs[0].AnchorMessageID)
	}
	if runs[1].AnchorMessageID != "step-13" || runs[1].AnchorStepIndex == nil || *runs[1].AnchorStepIndex != 13 {
		t.Fatalf("expected 00:36:30 runB to anchor to step-13 (before 00:37 step-14), got msg=%q step=%v", runs[1].AnchorMessageID, runs[1].AnchorStepIndex)
	}
	if runs[2].AnchorMessageID != "" {
		t.Fatalf("expected pre-conversation runC to stay unanchored for leading slot, got %q", runs[2].AnchorMessageID)
	}
}

func TestFetchSingleCIRun_CacheDoesNotLeakCrossCascadeAnchor(t *testing.T) {
	p := &Proxy{}
	now := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	p.ciActions.nowFn = func() time.Time { return now }
	stepA := 7
	refA := CIRunRef{Host: "github.com", Owner: "GHSaiMo", Repo: "antigravity-mobile", RunID: 77701, AnchorMessageID: "step-7", AnchorStepIndex: &stepA}
	p.ciActions.runCache = map[string]ciCachedRunEntry{
		refA.key(): {
			Run: CIRunItem{
				Host:            "github.com",
				Owner:           "GHSaiMo",
				Repo:            "antigravity-mobile",
				RunID:           77701,
				Status:          "completed",
				Conclusion:      "success",
				AnchorMessageID: "step-7",
				AnchorStepIndex: &stepA,
			},
			FetchedAt: now,
		},
	}

	stepB := 22
	refB := CIRunRef{Host: "github.com", Owner: "GHSaiMo", Repo: "antigravity-mobile", RunID: 77701, AnchorMessageID: "step-22", AnchorStepIndex: &stepB}
	got, err := p.fetchSingleCIRun(context.Background(), refB, false)
	if err != nil {
		t.Fatalf("expected cache hit, got error: %v", err)
	}
	if got.AnchorMessageID != "step-22" || got.AnchorStepIndex == nil || *got.AnchorStepIndex != 22 {
		t.Fatalf("expected refB anchor (step-22 / 22), got msg=%q step=%v", got.AnchorMessageID, got.AnchorStepIndex)
	}
}
