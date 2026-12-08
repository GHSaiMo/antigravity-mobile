package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestHandleGetAllCascadeTrajectories_AsyncNonBlockingEnrichment(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time async enrichment timing test in short mode")
	}
	testutil.TempHome(t)
	const cid = "cid-async-nonblock"
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	trajDone := make(chan struct{}, 1)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + cid + `": {
						"summary": "Async candidate",
						"status": "CASCADE_RUN_STATUS_RUNNING",
						"stepCount": 2,
						"lastModifiedTime": "2026-12-01T10:00:00Z"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			// Deliberately slow upstream full-trajectory fetch (350ms)
			time.Sleep(350 * time.Millisecond)
			_, _ = w.Write([]byte(`{
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectory": {
					"cascadeId": "` + cid + `",
					"steps": [
						{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
						{
							"type":"CORTEX_STEP_TYPE_GENERIC",
							"status":"CORTEX_STEP_STATUS_WAITING",
							"requestedInteraction":{"permission":{"resource":{"action":"run_command","target":"ls"}}}
						}
					]
				}
			}`))
			select {
			case trajDone <- struct{}{}:
			default:
			}
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. First request MUST return immediately (far below the 350ms upstream trajectory latency)
	start := time.Now()
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	elapsed := time.Since(start)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first list status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	if elapsed >= 250*time.Millisecond {
		t.Fatalf("GetAllCascadeTrajectories blocked synchronously for %v (expected non-blocking < 250ms)", elapsed)
	}

	// 2. Wait for background probe to complete and warm trajCache
	select {
	case <-trajDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for background trajectory probe")
	}

	// Poll briefly until trajCache has the parsed snapshot
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		defaultTrajCache.trajCacheMu.RLock()
		_, cached := defaultTrajCache.trajCache[cid]
		defaultTrajCache.trajCacheMu.RUnlock()
		if cached {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// 3. Subsequent list request immediately enriches needsInput=true from in-memory trajCache (0ms)
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second list status=%d", rec2.Code)
	}
	var resp2 struct {
		TrajectorySummaries map[string]struct {
			NeedsInput *bool `json:"needsInput"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatal(err)
	}
	if item := resp2.TrajectorySummaries[cid]; item.NeedsInput == nil || !*item.NeedsInput {
		t.Fatalf("expected needsInput=true from warmed cache on second request, got %+v", item.NeedsInput)
	}
}

func TestHandleGetAllCascadeTrajectories_WarmedCachePropagatesErrorStatus(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cid-async-err"
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	trajDone := make(chan struct{}, 1)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + cid + `": {
						"summary": "Broken run",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"lastModifiedTime": "2026-12-01T10:00:00Z"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectory": {
					"cascadeId": "` + cid + `",
					"steps": [
						{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
						{"type":"CORTEX_STEP_TYPE_ERROR_MESSAGE","status":"CORTEX_STEP_STATUS_ERROR","errorMessage":{"error":{"shortError":"checkpoint validation failed"}}}
					]
				}
			}`))
			select {
			case trajDone <- struct{}{}:
			default:
			}
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1st call triggers async probe
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("status=%d", rec1.Code)
	}
	select {
	case <-trajDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for background error probe")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		defaultTrajCache.trajCacheMu.RLock()
		_, ok := defaultTrajCache.trajCache[cid]
		defaultTrajCache.trajCacheMu.RUnlock()
		if ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// 2nd call enriches HasError + CASCADE_RUN_STATUS_ERROR + ErrorMessage at 0ms from cache
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	var resp2 struct {
		TrajectorySummaries map[string]struct {
			Status       string `json:"status"`
			HasError     bool   `json:"hasError"`
			ErrorMessage string `json:"errorMessage"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatal(err)
	}
	got := resp2.TrajectorySummaries[cid]
	if !got.HasError || got.Status != "CASCADE_RUN_STATUS_ERROR" || !strings.Contains(got.ErrorMessage, "checkpoint validation failed") {
		t.Fatalf("expected error enrichment from warmed cache, got %+v", got)
	}
}
