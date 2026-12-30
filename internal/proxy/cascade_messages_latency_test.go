package proxy

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestHandleCascadeMessages_SlowAuxRPCsBoundedByBudget(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cascade-aux-budget-test"

	origBudget := cascadeMessagesAuxBudget
	cascadeMessagesAuxBudget = 80 * time.Millisecond
	t.Cleanup(func() {
		cascadeMessagesAuxBudget = origBudget
		ClearTrajectoryCache(cid)
		contextMeterCacheMu.Lock()
		delete(contextMeterCache, cid)
		contextMeterCacheMu.Unlock()
		pendingCacheMu.Lock()
		delete(pendingCache, cid)
		pendingCacheMu.Unlock()
	})

	metaDone := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","summary":"Aux Budget","steps":[` +
				`{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"ping"}]}},` +
				`{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"pong"}}` +
				`]}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata"):
			time.Sleep(350 * time.Millisecond)
			_, _ = w.Write([]byte(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_GEMINI_4_NEON","usage":{"inputTokens":"1200","outputTokens":"300"}}}]}`))
			select {
			case <-metaDone:
			default:
				close(metaDone)
			}
		case strings.HasSuffix(r.URL.Path, "/GetCascadeQueuedMessages"), strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectorySteps"):
			time.Sleep(350 * time.Millisecond)
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer upstream.Close()

	port := upstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          2001,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	start := time.Now()
	req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=15", nil)
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	elapsed := time.Since(start)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if elapsed > 280*time.Millisecond {
		t.Fatalf("handleCascadeMessages stalled on slow aux RPCs: took %v (budget=%v)", elapsed, cascadeMessagesAuxBudget)
	}
	var resp CascadeMessagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp.Messages) < 2 {
		t.Fatalf("expected messages returned immediately despite slow aux RPCs, got %d", len(resp.Messages))
	}

	// Background warm-up should still populate contextMeterCache shortly afterwards.
	select {
	case <-metaDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for background generator metadata warm-up")
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if cm, ok := p.peekCachedUpstreamGeneratorMetadata(cid); ok && cm != nil && cm.UsedTokens > 0 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("expected background generator metadata fetch to populate contextMeterCache")
}

func TestHandleCascadeMessages_RespectsRequestContextCancel(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cascade-ctx-cancel-test"
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	releaseUpstream := make(chan struct{})
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			select {
			case <-releaseUpstream:
			case <-time.After(2 * time.Second):
			}
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer func() {
		close(releaseUpstream)
		upstream.Close()
	}()

	port := upstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          2002,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=15", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	start := time.Now()
	p.ServeHTTP(rec, req)
	elapsed := time.Since(start)
	if elapsed > 400*time.Millisecond {
		t.Fatalf("handleCascadeMessages did not cancel promptly when client aborted: took %v", elapsed)
	}
}
