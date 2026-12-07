package hub

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
)

func TestHubAIAssistPrefs_RehydrateScopeNotBroadcast(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var peer1Hits, peer2Hits, localHits atomic.Int32
	peer1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer1Hits.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "m1"})
	}))
	defer peer1.Close()

	peer2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer2Hits.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "m2"})
	}))
	defer peer2.Close()

	h, err := NewHub(Options{
		HubID:            "hub-scope-test",
		HubName:          "HubScope",
		Headless:         false,
		DataDir:          t.TempDir(),
		Secret:           "scope-secret",
		StaticNodes:      []string{"m1=" + peer1.URL + "|mgy_m1", "m2=" + peer2.URL + "|mgy_m2"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Stop()
	h.stateMu.Lock()
	h.nodeStates["m1"] = NodeStatus{ID: "m1", Name: "m1", Enabled: true, Online: true, LSHealthy: true}
	h.nodeStates["m2"] = NodeStatus{ID: "m2", Name: "m2", Enabled: true, Online: true, LSHealthy: true}
	h.stateMu.Unlock()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/ai-assist/prefs", func(w http.ResponseWriter, r *http.Request) {
		localHits.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "local"})
	})

	store, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	devToken := "tok_hub_scope_device_0123456789"
	if err := store.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-scope",
		DeviceName: "iPhone",
		Platform:   "ios",
		TokenHash:  auth.HashToken(devToken),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	router := auth.AuthMiddlewareWithPolicy(store, h.WrapHandler(localMux), auth.AuthPolicy{
		TrustLAN:       false,
		ListenLoopback: false,
	})

	post := func(target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, target, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+devToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 1. Scope/path patch without ?node= hits ONLY the single default target (m1 here since local LS isn't marked healthy); zero broadcast to m2 or local.
	rec1 := post("/gateway/ai-assist/prefs", `{"postCompactRehydrateScope":"include","postCompactRehydratePaths":["/Users/dev/core"]}`)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}
	if total := localHits.Load() + peer1Hits.Load() + peer2Hits.Load(); total != 1 {
		t.Fatalf("scope patch must NOT broadcast (want 1 hit total, got %d): local=%d m1=%d m2=%d",
			total, localHits.Load(), peer1Hits.Load(), peer2Hits.Load())
	}

	// 2. Explicit ?node=m2 routes ONLY to m2.
	beforeLocal, beforeM1, beforeM2 := localHits.Load(), peer1Hits.Load(), peer2Hits.Load()
	rec2 := post("/gateway/ai-assist/prefs?node=m2", `{"postCompactRehydratePaths":["/srv/linux-repo"]}`)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 for explicit node, got %d: %s", rec2.Code, rec2.Body.String())
	}
	if localHits.Load() != beforeLocal || peer1Hits.Load() != beforeM1 || peer2Hits.Load() != beforeM2+1 {
		t.Fatalf("explicit node=m2 scope patch leaked: local=%d m1=%d m2=%d", localHits.Load(), peer1Hits.Load(), peer2Hits.Load())
	}

	// 3. Explicit ?node=local routes ONLY to local.
	beforeLocal, beforeM1, beforeM2 = localHits.Load(), peer1Hits.Load(), peer2Hits.Load()
	recLocal := post("/gateway/ai-assist/prefs?node="+LocalNodeID, `{"postCompactRehydrateScope":"all","postCompactRehydratePaths":[]}`)
	if recLocal.Code != http.StatusOK {
		t.Fatalf("expected 200 for explicit local node, got %d: %s", recLocal.Code, recLocal.Body.String())
	}
	if localHits.Load() != beforeLocal+1 || peer1Hits.Load() != beforeM1 || peer2Hits.Load() != beforeM2 {
		t.Fatalf("explicit node=local scope patch leaked: local=%d m1=%d m2=%d", localHits.Load(), peer1Hits.Load(), peer2Hits.Load())
	}

	// 4. Clearing with null paths also stays single-node (never broadcasts to all peers).
	beforeTotal := localHits.Load() + peer1Hits.Load() + peer2Hits.Load()
	rec3 := post("/gateway/ai-assist/prefs", `{"postCompactRehydratePaths":null}`)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for null clear, got %d", rec3.Code)
	}
	if afterTotal := localHits.Load() + peer1Hits.Load() + peer2Hits.Load(); afterTotal != beforeTotal+1 {
		t.Fatalf("null paths patch must NOT broadcast: before=%d after=%d", beforeTotal, afterTotal)
	}
}
