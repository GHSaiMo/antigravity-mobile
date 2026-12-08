package hub

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/testutil"
)

func TestHubLifecycleHooksWorkspaceRouting(t *testing.T) {
	testutil.TempHome(t)

	var remoteGetHits, remoteToggleHits, localGetHits atomic.Int32
	remoteNode := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gateway/hooks":
			remoteGetHits.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"source": "remote-m1", "hooks": []any{}})
		case "/gateway/hooks/toggle":
			remoteToggleHits.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"source": "remote-m1", "hooks": []any{}})
		default:
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		}
	}))
	defer remoteNode.Close()

	h, err := NewHub(Options{
		HubID:            "hub-hooks-test",
		HubName:          "HubHooks",
		Headless:         false,
		DataDir:          t.TempDir(),
		Secret:           "hooks-test-secret",
		StaticNodes:      []string{"m1=" + remoteNode.URL + "|mgy_node_hooks"},
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	h.stateMu.Lock()
	h.nodeStates["m1"] = NodeStatus{ID: "m1", Name: "m1", Enabled: true, Online: true, LSHealthy: true}
	h.stateMu.Unlock()

	remoteWS := "/srv/remote-only-repo"
	localWS := "/srv/local-only-repo"
	h.indexMu.Lock()
	h.workspaceIndex[normalizeWorkspaceKey(remoteWS)] = map[string]bool{"m1": true}
	h.workspaceIndex[normalizeWorkspaceKey(localWS)] = map[string]bool{LocalNodeID: true}
	h.indexMu.Unlock()

	localMux := http.NewServeMux()
	localMux.HandleFunc("/gateway/hooks", func(w http.ResponseWriter, r *http.Request) {
		localGetHits.Add(1)
		writeJSON(w, http.StatusOK, map[string]any{"source": "local", "hooks": []any{}})
	})
	localMux.HandleFunc("/gateway/hooks/toggle", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"source": "local", "hooks": []any{}})
	})

	store, err := auth.NewAuthStore(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	devToken := "tok_hub_hooks_device_0123456789"
	if err := store.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-hooks",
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

	doReq := func(method, target string, body string) *httptest.ResponseRecorder {
		t.Helper()
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, target, bytes.NewBufferString(body))
			r.Header.Set("Content-Type", "application/json")
		} else {
			r = httptest.NewRequest(method, target, nil)
		}
		r.Header.Set("Authorization", "Bearer "+devToken)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, r)
		return rec
	}

	// 1. Unauthenticated request blocked with 401.
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodGet, "/gateway/hooks", nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated GET /gateway/hooks, got %d", unauthRec.Code)
	}

	// 2. GET with remote workspacePath routes to remote node m1.
	recRemote := doReq(http.MethodGet, "/gateway/hooks?workspacePath="+url.QueryEscape(remoteWS), "")
	if recRemote.Code != http.StatusOK || !strings.Contains(recRemote.Body.String(), "remote-m1") {
		t.Fatalf("expected remote routing for remoteWS, got %d: %s", recRemote.Code, recRemote.Body.String())
	}

	// 3. POST toggle with remote workspacePath routes to remote node m1.
	togglePayload := `{"scope":"workspace","workspacePath":"/srv/remote-only-repo","sourceDir":".agents","name":"repo-lint","enabled":true}`
	recToggle := doReq(http.MethodPost, "/gateway/hooks/toggle", togglePayload)
	if recToggle.Code != http.StatusOK || !strings.Contains(recToggle.Body.String(), "remote-m1") {
		t.Fatalf("expected remote toggle routing, got %d: %s", recToggle.Code, recToggle.Body.String())
	}

	// 4. GET with local workspacePath stays on local Hub handler.
	recLocal := doReq(http.MethodGet, "/gateway/hooks?workspacePath="+url.QueryEscape(localWS), "")
	if recLocal.Code != http.StatusOK || !strings.Contains(recLocal.Body.String(), `"local"`) {
		t.Fatalf("expected local routing for localWS, got %d: %s", recLocal.Code, recLocal.Body.String())
	}

	if remoteGetHits.Load() != 1 || remoteToggleHits.Load() != 1 || localGetHits.Load() != 1 {
		t.Fatalf("unexpected hit counts remoteGet=%d remoteToggle=%d localGet=%d",
			remoteGetHits.Load(), remoteToggleHits.Load(), localGetHits.Load())
	}
}
