package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/testutil"
)

func TestHubAIAssistPrefs_RehydrateScopeNotBroadcast(t *testing.T) {
	testutil.TempHome(t)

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

	get := func(target string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Authorization", "Bearer "+devToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 4. Null paths patch (a no-op on gateway; [] clears) and mixed-case keys stay single-node.
	beforeTotal := localHits.Load() + peer1Hits.Load() + peer2Hits.Load()
	rec3 := post("/gateway/ai-assist/prefs", `{"postCompactRehydratePaths":null}`)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for null paths patch, got %d", rec3.Code)
	}
	if afterTotal := localHits.Load() + peer1Hits.Load() + peer2Hits.Load(); afterTotal != beforeTotal+1 {
		t.Fatalf("null paths patch must NOT broadcast: before=%d after=%d", beforeTotal, afterTotal)
	}
	beforeTotal = localHits.Load() + peer1Hits.Load() + peer2Hits.Load()
	recMixed := post("/gateway/ai-assist/prefs", `{"PostCompactRehydratePaths":null}`)
	if recMixed.Code != http.StatusOK {
		t.Fatalf("expected 200 for mixed-case null paths patch, got %d", recMixed.Code)
	}
	if afterTotal := localHits.Load() + peer1Hits.Load() + peer2Hits.Load(); afterTotal != beforeTotal+1 {
		t.Fatalf("mixed-case null paths patch must NOT broadcast: before=%d after=%d", beforeTotal, afterTotal)
	}

	// 5. Explicit GET ?node=m2 and GET ?node=local route symmetrically; unknown ?node= fails closed with 503.
	beforeLocal, beforeM1, beforeM2 = localHits.Load(), peer1Hits.Load(), peer2Hits.Load()
	recGetM2 := get("/gateway/ai-assist/prefs?node=m2")
	if recGetM2.Code != http.StatusOK || !strings.Contains(recGetM2.Body.String(), `"m2"`) {
		t.Fatalf("expected GET ?node=m2 -> m2, got %d: %s", recGetM2.Code, recGetM2.Body.String())
	}
	if localHits.Load() != beforeLocal || peer1Hits.Load() != beforeM1 || peer2Hits.Load() != beforeM2+1 {
		t.Fatalf("GET ?node=m2 misrouted: local=%d m1=%d m2=%d", localHits.Load(), peer1Hits.Load(), peer2Hits.Load())
	}

	beforeLocal, beforeM1, beforeM2 = localHits.Load(), peer1Hits.Load(), peer2Hits.Load()
	recGetLocal := get("/gateway/ai-assist/prefs?node=" + LocalNodeID)
	if recGetLocal.Code != http.StatusOK || !strings.Contains(recGetLocal.Body.String(), `"local"`) {
		t.Fatalf("expected GET ?node=local -> local, got %d: %s", recGetLocal.Code, recGetLocal.Body.String())
	}
	if localHits.Load() != beforeLocal+1 || peer1Hits.Load() != beforeM1 || peer2Hits.Load() != beforeM2 {
		t.Fatalf("GET ?node=local misrouted: local=%d m1=%d m2=%d", localHits.Load(), peer1Hits.Load(), peer2Hits.Load())
	}

	beforeTotal = localHits.Load() + peer1Hits.Load() + peer2Hits.Load()
	if recMissGet := get("/gateway/ai-assist/prefs?node=missing-node"); recMissGet.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for unknown GET ?node=, got %d", recMissGet.Code)
	}
	if recMissPost := post("/gateway/ai-assist/prefs?node=missing-node", `{"postCompactRehydratePaths":["/srv/repo"]}`); recMissPost.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for unknown POST ?node=, got %d", recMissPost.Code)
	}
	if afterTotal := localHits.Load() + peer1Hits.Load() + peer2Hits.Load(); afterTotal != beforeTotal {
		t.Fatalf("unknown explicit ?node= must NOT fall back to default/local node: before=%d after=%d", beforeTotal, afterTotal)
	}

	// 6. Oversized (>64 KiB) or malformed JSON must fail closed (413 / 400) and NEVER broadcast to peers.
	beforeTotal = localHits.Load() + peer1Hits.Load() + peer2Hits.Load()
	oversized := `{"customApiKey":"sk-secret","postCompactRehydratePaths":["/` + strings.Repeat("a", maxAIAssistPrefsBodyBytes+256) + `"]}`
	if recTooLarge := post("/gateway/ai-assist/prefs", oversized); recTooLarge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for >64KiB body, got %d: %s", recTooLarge.Code, recTooLarge.Body.String())
	}
	if recBadJSON := post("/gateway/ai-assist/prefs", `{"customApiKey":"sk-secret","truncated":`); recBadJSON.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON body, got %d: %s", recBadJSON.Code, recBadJSON.Body.String())
	}
	if afterTotal := localHits.Load() + peer1Hits.Load() + peer2Hits.Load(); afterTotal != beforeTotal {
		t.Fatalf("oversized/malformed body leaked to backend nodes: before=%d after=%d", beforeTotal, afterTotal)
	}
}

func TestHubAIAssistPrefs_HeadlessRejectsExplicitLocalNode(t *testing.T) {
	testutil.TempHome(t)

	var localHits, peerHits atomic.Int32
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peerHits.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "node": "m1"})
	}))
	defer peer.Close()

	h, err := NewHub(Options{
		HubID:            "hub-headless-scope-test",
		HubName:          "HubHeadlessScope",
		Headless:         true,
		DataDir:          t.TempDir(),
		Secret:           "scope-secret",
		StaticNodes:      []string{"m1=" + peer.URL + "|mgy_m1"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Stop()
	h.stateMu.Lock()
	h.nodeStates["m1"] = NodeStatus{ID: "m1", Name: "m1", Enabled: true, Online: true, LSHealthy: true}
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
	devToken := "tok_hub_headless_scope_0123456789"
	if err := store.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-headless",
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

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		var body *bytes.Buffer
		if method == http.MethodPost {
			body = bytes.NewBufferString(`{"postCompactRehydrateScope":"include","postCompactRehydratePaths":["/srv/app"]}`)
		} else {
			body = bytes.NewBuffer(nil)
		}
		req := httptest.NewRequest(method, "/gateway/ai-assist/prefs?node="+LocalNodeID, body)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+devToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("headless %s ?node=local: expected 503, got %d: %s", method, rec.Code, rec.Body.String())
		}
	}
	if localHits.Load() != 0 || peerHits.Load() != 0 {
		t.Fatalf("headless ?node=local should not hit local (%d) or peer (%d)", localHits.Load(), peerHits.Load())
	}
}

func TestIsSingleNodeAIAssistPrefsPatch_DictationEngineVsDisplayPref(t *testing.T) {
	singleNodeBodies := []string{
		`{"dictationEngineMode":"openai_stt","dictationBaseUrl":"http://192.168.9.89:4402/v1"}`,
		`{"dictationApiKey":"sk-stt-secret"}`,
		`{"dictationRefineEnabled":true,"dictationRefineBaseUrl":"https://api.deepseek.com/v1","dictationRefineModel":"deepseek-flash"}`,
		`{"dictationRefineApiKey":"sk-refine-secret"}`,
		`{"dictationPrompt":"Multigravity"}`,
	}
	for _, body := range singleNodeBodies {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &raw); err != nil {
			t.Fatalf("unmarshal %s: %v", body, err)
		}
		if !isSingleNodeAIAssistPrefsPatch(raw) {
			t.Fatalf("expected voice engine patch to stay single-node: %s", body)
		}
	}

	var displayRaw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"dictationTrailingPunctuation":true}`), &displayRaw); err != nil {
		t.Fatalf("unmarshal display pref: %v", err)
	}
	if isSingleNodeAIAssistPrefsPatch(displayRaw) {
		t.Fatalf("expected pure display pref dictationTrailingPunctuation to remain broadcastable")
	}
}
