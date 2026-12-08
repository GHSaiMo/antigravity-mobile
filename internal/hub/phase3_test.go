package hub

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"

	"github.com/gorilla/websocket"
)

type atomicStubInspector struct {
	healthy atomic.Bool
	port    int
}

func (s *atomicStubInspector) Current() *inspector.InstanceInfo {
	if !s.healthy.Load() {
		return nil
	}
	return &inspector.InstanceInfo{PID: 1234, Port: s.port, IsHealthy: true}
}
func (s *atomicStubInspector) Scan() *inspector.InstanceInfo         { return s.Current() }
func (s *atomicStubInspector) Start()                                {}
func (s *atomicStubInspector) Stop()                                 {}
func (s *atomicStubInspector) OnUpdate(func(inspector.InstanceInfo)) {}

func TestHubEvents_SharedStateBroadcasterPreparedMessage(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-time hub broadcaster test in short mode")
	}
	testutil.TempHome(t)

	insp := &atomicStubInspector{port: 12345}
	insp.healthy.Store(true)

	h, err := NewHub(Options{
		HubID:            "hub-p3-state",
		HubName:          "HubState",
		DataDir:          t.TempDir(),
		Secret:           "sec-p3-state",
		DisableDiscovery: true,
		Inspector:        insp,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	srv := httptest.NewServer(withTestHubAuth(h.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway/events?beatSec=30"
	const numClients = 4
	conns := make([]*websocket.Conn, numClients)
	for i := 0; i < numClients; i++ {
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial client %d: %v", i, err)
		}
		conns[i] = c
		defer c.Close()

		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		var hello hubEventsFrame
		if err := c.ReadJSON(&hello); err != nil {
			t.Fatalf("client %d hello: %v", i, err)
		}
		if hello.Type != "hello" || hello.Desktop != "ok" {
			t.Fatalf("client %d expected hello desktop=ok, got %+v", i, hello)
		}
	}

	h.events.mu.Lock()
	loopRunning := h.events.stateLoopRunning
	subCount := len(h.events.subs)
	h.events.mu.Unlock()
	if !loopRunning || subCount != numClients {
		t.Fatalf("expected single shared stateLoopRunning=true with %d subs, got running=%v subs=%d", numClients, loopRunning, subCount)
	}

	// Flip desktop state to down and verify ALL 4 clients receive the shared PreparedMessage beat within 2.5s.
	insp.healthy.Store(false)
	for i, c := range conns {
		_ = c.SetReadDeadline(time.Now().Add(2500 * time.Millisecond))
		var f hubEventsFrame
		if err := c.ReadJSON(&f); err != nil {
			t.Fatalf("client %d expected state-change beat: %v", i, err)
		}
		if f.Type != "beat" || f.Desktop != "down" {
			t.Fatalf("client %d expected beat desktop=down, got %+v", i, f)
		}
	}
}

func BenchmarkHubAggregatedList(b *testing.B) {
	testutil.TempHome(b)

	makeNodeSummaries := func(prefix string, count int) map[string]any {
		m := make(map[string]any, count)
		for i := 0; i < count; i++ {
			m[fmt.Sprintf("%s-cid-%03d", prefix, i)] = map[string]any{
				"summary":       fmt.Sprintf("Conversation %s #%d", prefix, i),
				"workspaceName": "repo-" + prefix,
				"status":        "IDLE",
				"stepCount":     12,
			}
		}
		return map[string]any{
			"trajectorySummaries": m,
			"archivedCount":       5,
		}
	}

	remote1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, makeNodeSummaries("m1", 30))
	}))
	defer remote1.Close()
	remote2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, makeNodeSummaries("m2", 30))
	}))
	defer remote2.Close()

	h, err := NewHub(Options{
		HubID:            "hub-bench",
		HubName:          "HubBench",
		DataDir:          b.TempDir(),
		Secret:           "sec-bench",
		DisableDiscovery: true,
		Inspector:        &stubInspector{healthy: true, port: 12345},
	})
	if err != nil {
		b.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	_, _ = h.Store().UpsertNode(NodeConfig{ID: "m1", Name: "M1", BaseURL: remote1.URL, Token: "tok1", Enabled: true})
	_, _ = h.Store().UpsertNode(NodeConfig{ID: "m2", Name: "M2", BaseURL: remote2.URL, Token: "tok2", Enabled: true})

	localPayload := makeNodeSummaries("local", 30)
	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, localPayload)
	})
	wrapped := withTestHubAuth(h.WrapHandler(localHandler))

	// Warm once to obtain valid ETag.
	warmReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	warmRec := httptest.NewRecorder()
	wrapped.ServeHTTP(warmRec, warmReq)
	if warmRec.Code != http.StatusOK {
		b.Fatalf("warm request failed: %d", warmRec.Code)
	}
	etag := warmRec.Header().Get("ETag")

	b.Run("RevCached200", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				b.Fatalf("expected 200, got %d", rec.Code)
			}
		}
	})

	b.Run("RevCachedETag304", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
			req.Header.Set("If-None-Match", etag)
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotModified {
				b.Fatalf("expected 304, got %d", rec.Code)
			}
		}
	})

	b.Run("Cold3NodeFanOut", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			h.BumpEvents()
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
			rec := httptest.NewRecorder()
			wrapped.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				b.Fatalf("expected 200, got %d", rec.Code)
			}
		}
	})
}
