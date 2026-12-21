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
