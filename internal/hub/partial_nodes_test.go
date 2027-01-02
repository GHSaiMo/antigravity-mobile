package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// QA-3 (Hub): Verifies DefaultListTimeout >= 5s (matching standalone gateway budget) and that
// timed-out remote nodes are surfaced explicitly via X-Hub-Partial-Nodes instead of silently omitted.
func TestQA3_HubPartialNodesHeaderAndDefaultListTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time hub timeout test in short mode")
	}
	if DefaultListTimeout < 5*time.Second {
		t.Fatalf("expected DefaultListTimeout >= 5s, got %v", DefaultListTimeout)
	}

	slowNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer slowNode.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"local-1":{"summary":"Local OK","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	})

	h, err := NewHub(Options{
		DataDir:          t.TempDir(),
		HubID:            "hub-qa3",
		HubName:          "HubQA3",
		StaticNodes:      []string{"slow-worker=" + slowNode.URL},
		DisableDiscovery: true,
		ProbeTimeout:     150 * time.Millisecond,
		ListTimeout:      200 * time.Millisecond,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := withTestHubAuth(h.WrapHandler(localMux))
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 partial response, got %d", rec.Code)
	}
	partial := rec.Header().Get(HeaderHubPartialNodes)
	if !strings.Contains(partial, "slow-worker") {
		t.Fatalf("expected %s to include slow-worker, got %q", HeaderHubPartialNodes, partial)
	}
}

// Verifies Hub strips If-None-Match when querying local GetAllCascadeTrajectories during
// aggregated list fan-out, preventing a local 304 Not Modified from silently dropping local chats.
func TestHubAggregatedTrajectoriesStripsIfNoneMatchForLocal(t *testing.T) {
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"remote-1":{"summary":"Remote OK","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	}))
	defer remoteNode.Close()

	const localETag = `W/"mgy-local-etag"`
	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == localETag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", localETag)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"local-1":{"summary":"Local OK","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	})

	h, err := NewHub(Options{
		DataDir:          t.TempDir(),
		HubID:            "hub-etag",
		HubName:          "HubETag",
		StaticNodes:      []string{"remote-worker=" + remoteNode.URL},
		DisableDiscovery: true,
		ProbeTimeout:     200 * time.Millisecond,
		ListTimeout:      1 * time.Second,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := withTestHubAuth(h.WrapHandler(localMux))
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req.Header.Set("If-None-Match", localETag)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 aggregated response, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"local-1"`) || !strings.Contains(body, `"remote-1"`) {
		t.Fatalf("expected both local-1 and remote-1 in aggregated response, got %s", body)
	}
}

func TestHubLocalSource504SetsPartialHeaderAndSkipsAggCache(t *testing.T) {
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"remote-1":{"summary":"Remote OK","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	}))
	defer remoteNode.Close()

	var localFails atomic.Bool
	localFails.Store(true)
	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		if localFails.Load() {
			w.WriteHeader(http.StatusGatewayTimeout)
			_, _ = w.Write([]byte(`{"error":"timeout"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"local-1":{"summary":"Local Recovered","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	})

	h, err := NewHub(Options{
		DataDir:          t.TempDir(),
		HubID:            "hub-local-504",
		HubName:          "HubLocal504",
		StaticNodes:      []string{"remote-worker=" + remoteNode.URL},
		DisableDiscovery: true,
		ProbeTimeout:     200 * time.Millisecond,
		ListTimeout:      1 * time.Second,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Cold local 504 must emit X-Hub-Partial-Nodes: local and MUST NOT pollute trajAggCache.
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 partial response, got %d", rec1.Code)
	}
	if partial := rec1.Header().Get(HeaderHubPartialNodes); !strings.Contains(partial, LocalNodeID) {
		t.Fatalf("expected %s to include %q, got %q", HeaderHubPartialNodes, LocalNodeID, partial)
	}

	// 2. Once local recovers, next request must immediately return local-1 (not stale cached omission).
	localFails.Store(false)
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 recovered response, got %d", rec2.Code)
	}
	if partial := rec2.Header().Get(HeaderHubPartialNodes); partial != "" {
		t.Fatalf("expected empty partial header after recovery, got %q", partial)
	}
	if !strings.Contains(rec2.Body.String(), `"local-1"`) || !strings.Contains(rec2.Body.String(), `"remote-1"`) {
		t.Fatalf("expected recovered local-1 and remote-1, got %s", rec2.Body.String())
	}
}

func TestHubTransientNodeTimeoutRetainsLastGoodWithinGraceTTL(t *testing.T) {
	origGrace := hubNodeGraceTTL
	hubNodeGraceTTL = 180 * time.Millisecond
	t.Cleanup(func() { hubNodeGraceTTL = origGrace })

	var remoteFail atomic.Bool
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if remoteFail.Load() {
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"remote-1":{"summary":"Remote OK","workspaceName":"myrepo","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	}))
	defer remoteNode.Close()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectorySummaries":{"local-1":{"summary":"Local OK","status":"CASCADE_RUN_STATUS_IDLE"}}}`))
	})

	h, err := NewHub(Options{
		DataDir:          t.TempDir(),
		HubID:            "hub-grace",
		HubName:          "HubGrace",
		StaticNodes:      []string{"worker-a=" + remoteNode.URL},
		DisableDiscovery: true,
		ProbeTimeout:     200 * time.Millisecond,
		ListTimeout:      1 * time.Second,
		Inspector:        &stubInspector{healthy: true, port: 44444},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := withTestHubAuth(h.WrapHandler(localMux))

	// 1. Warm success caches lastGood for worker-a.
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if rec1.Code != http.StatusOK || !strings.Contains(rec1.Body.String(), `"remote-1"`) {
		t.Fatalf("warm call failed: code=%d body=%s", rec1.Code, rec1.Body.String())
	}

	// 2. Single transient 504 within grace TTL retains remote-1 without double-prefixing workspaceName,
	// while still surfacing X-Hub-Partial-Nodes.
	remoteFail.Store(true)
	h.BumpEvents()
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("grace call status=%d", rec2.Code)
	}
	if partial := rec2.Header().Get(HeaderHubPartialNodes); !strings.Contains(partial, "worker-a") {
		t.Fatalf("expected X-Hub-Partial-Nodes to contain worker-a, got %q", partial)
	}
	var env2 struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &env2); err != nil {
		t.Fatalf("unmarshal grace response: %v", err)
	}
	rem2, ok := env2.TrajectorySummaries["remote-1"]
	if !ok {
		t.Fatalf("expected remote-1 retained during transient grace window, got %v", env2.TrajectorySummaries)
	}
	if ws, _ := rem2["workspaceName"].(string); strings.Count(ws, "worker-a") > 1 {
		t.Fatalf("expected single node prefix on workspaceName, got %q", ws)
	}

	// 3. After grace TTL expires while still failing, remote-1 is cleanly dropped.
	time.Sleep(220 * time.Millisecond)
	h.BumpEvents()
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if strings.Contains(rec3.Body.String(), `"remote-1"`) {
		t.Fatalf("expected remote-1 dropped after grace TTL expiry, got %s", rec3.Body.String())
	}
}
