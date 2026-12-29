package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"antigravity-mobile/internal/testutil"
)

func setupAnnotationTestHub(t *testing.T, nodes []NodeConfig, localHandler http.Handler) (*Hub, http.Handler) {
	t.Helper()
	testutil.TempHome(t)

	h, err := NewHub(Options{
		HubID:            "hub-ann-test",
		HubName:          "HubAnnTest",
		DataDir:          t.TempDir(),
		Secret:           "sec-ann-test",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	for _, n := range nodes {
		if _, err := h.Store().UpsertNode(n); err != nil {
			t.Fatalf("UpsertNode(%s): %v", n.ID, err)
		}
	}
	t.Cleanup(h.Stop)

	return h, withTestHubAuth(h.WrapHandler(localHandler))
}

func TestHubUpdateConversationAnnotations_SingleCascadeIdsRoutesToOwner(t *testing.T) {
	var mu sync.Mutex
	var remoteIDs []string
	var localHits int

	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
			var body struct {
				CascadeIDs []string `json:"cascadeIds"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			remoteIDs = append(remoteIDs, body.CascadeIDs...)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remoteSrv.Close()

	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		localHits++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})

	h, handler := setupAnnotationTestHub(t, []NodeConfig{
		{ID: "node-a", Name: "Node A", BaseURL: remoteSrv.URL, Token: "tok-a", Enabled: true},
	}, localHandler)
	h.indexCascade("cid-remote-1", "node-a")

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		bytes.NewBufferString(`{"cascadeIds":["cid-remote-1"],"annotations":{"markedAsUnread":false},"mergeAnnotations":true}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if localHits != 0 {
		t.Fatalf("expected 0 local hits for remote-owned cascadeIds, got %d", localHits)
	}
	if !reflect.DeepEqual(remoteIDs, []string{"cid-remote-1"}) {
		t.Fatalf("expected remote node-a to receive [cid-remote-1], got %v", remoteIDs)
	}
}

func TestHubUpdateConversationAnnotations_MultiNodeBatchFanout(t *testing.T) {
	var mu sync.Mutex
	gotByNode := map[string][]string{}
	gotMerge := map[string]bool{}

	makeNodeHandler := func(nodeID string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var body struct {
				CascadeIDs       []string       `json:"cascadeIds"`
				Annotations      map[string]any `json:"annotations"`
				MergeAnnotations bool           `json:"mergeAnnotations"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("%s decode body: %v", nodeID, err)
			}
			mu.Lock()
			gotByNode[nodeID] = append(gotByNode[nodeID], body.CascadeIDs...)
			gotMerge[nodeID] = body.MergeAnnotations
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}

	remoteA := httptest.NewServer(makeNodeHandler("node-a"))
	defer remoteA.Close()
	remoteB := httptest.NewServer(makeNodeHandler("node-b"))
	defer remoteB.Close()

	h, handler := setupAnnotationTestHub(t, []NodeConfig{
		{ID: "node-a", Name: "Node A", BaseURL: remoteA.URL, Token: "tok-a", Enabled: true},
		{ID: "node-b", Name: "Node B", BaseURL: remoteB.URL, Token: "tok-b", Enabled: true},
	}, makeNodeHandler(LocalNodeID))

	h.indexCascade("cid-local-1", LocalNodeID)
	h.indexCascade("cid-a-1", "node-a")
	h.indexCascade("cid-b-1", "node-b")
	h.indexCascade("cid-a-2", "node-a")

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		bytes.NewBufferString(`{"cascadeIds":["cid-local-1","cid-a-1","cid-b-1","cid-a-2","cid-a-1"],"annotations":{"markedAsUnread":false,"lastUserViewTime":"2026-12-30T00:00:00.000Z"},"mergeAnnotations":true}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if partial := rec.Header().Get("X-Hub-Partial-Nodes"); partial != "" {
		t.Fatalf("expected empty X-Hub-Partial-Nodes, got %q", partial)
	}

	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(gotByNode[LocalNodeID], []string{"cid-local-1"}) {
		t.Fatalf("local bucket mismatch: %v", gotByNode[LocalNodeID])
	}
	if !reflect.DeepEqual(gotByNode["node-a"], []string{"cid-a-1", "cid-a-2"}) {
		t.Fatalf("node-a bucket mismatch: %v", gotByNode["node-a"])
	}
	if !reflect.DeepEqual(gotByNode["node-b"], []string{"cid-b-1"}) {
		t.Fatalf("node-b bucket mismatch: %v", gotByNode["node-b"])
	}
	for _, nid := range []string{LocalNodeID, "node-a", "node-b"} {
		if !gotMerge[nid] {
			t.Fatalf("expected mergeAnnotations=true preserved on %s", nid)
		}
	}
}

func TestHubUpdateConversationAnnotations_FailClosedOnPolicy403(t *testing.T) {
	remoteA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"turbo mode disabled by host policy"}`))
	}))
	defer remoteA.Close()

	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})

	h, handler := setupAnnotationTestHub(t, []NodeConfig{
		{ID: "node-a", Name: "Node A", BaseURL: remoteA.URL, Token: "tok-a", Enabled: true},
	}, localHandler)
	h.indexCascade("cid-local-1", LocalNodeID)
	h.indexCascade("cid-a-1", "node-a")

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		bytes.NewBufferString(`{"cascadeIds":["cid-local-1","cid-a-1"],"annotations":{"permissionPreset":"AGENT_PERMISSION_PRESET_TURBO"}}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected fail-closed 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHubUpdateConversationAnnotations_PartialOutageSetsPartialHeader(t *testing.T) {
	var localGot []string
	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CascadeIDs []string `json:"cascadeIds"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		localGot = body.CascadeIDs
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})

	remoteDown := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"upstream offline"}`))
	}))
	defer remoteDown.Close()

	h, handler := setupAnnotationTestHub(t, []NodeConfig{
		{ID: "node-down", Name: "Node Down", BaseURL: remoteDown.URL, Token: "tok-d", Enabled: true},
	}, localHandler)
	h.indexCascade("cid-local-1", LocalNodeID)
	h.indexCascade("cid-down-1", "node-down")

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		bytes.NewBufferString(`{"cascadeIds":["cid-local-1","cid-down-1"],"annotations":{"markedAsUnread":false},"mergeAnnotations":true}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with partial header when local succeeded, got %d: %s", rec.Code, rec.Body.String())
	}
	if !reflect.DeepEqual(localGot, []string{"cid-local-1"}) {
		t.Fatalf("expected local to receive [cid-local-1], got %v", localGot)
	}
	if partial := rec.Header().Get("X-Hub-Partial-Nodes"); partial != "node-down" {
		t.Fatalf("expected X-Hub-Partial-Nodes=node-down, got %q", partial)
	}
}

func TestHubUpdateConversationAnnotations_AllUnknownReturns404(t *testing.T) {
	remoteA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remoteA.Close()

	var localUpdateHits int
	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
			localUpdateHits++
		}
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})

	_, handler := setupAnnotationTestHub(t, []NodeConfig{
		{ID: "node-a", Name: "Node A", BaseURL: remoteA.URL, Token: "tok-a", Enabled: true},
	}, localHandler)

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
		bytes.NewBufferString(`{"cascadeIds":["ghost-1","ghost-2"],"annotations":{"markedAsUnread":false}}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown cascades, got %d: %s", rec.Code, rec.Body.String())
	}
	if localUpdateHits != 0 {
		t.Fatalf("must not misroute unknown cascades to local node, got %d hits", localUpdateHits)
	}
}
