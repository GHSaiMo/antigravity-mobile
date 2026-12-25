package hub

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net"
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
	"antigravity-mobile/internal/proxy"
)

func withDeviceAuth(req *http.Request, deviceID string) *http.Request {
	dev := &auth.PairedDevice{
		DeviceID:   deviceID,
		DeviceName: deviceID,
	}
	return req.WithContext(context.WithValue(req.Context(), auth.DeviceContextKey, dev))
}

func TestAuditBatch3_UnpairedTrustLANBlockedAcrossHubAndVirtualNodes(t *testing.T) {
	var remoteHits atomic.Int32
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer remoteSrv.Close()

	var virtualHits atomic.Int32
	virtualHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		virtualHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	h, err := NewHub(Options{
		HubID:            "hub-lan-guard",
		HubName:          "Hub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		VirtualNodes: []VirtualNodeSpec{
			{ID: LocalCLINodeID, Name: "CLI", Handler: virtualHandler},
		},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if _, err := h.store.UpsertNode(NodeConfig{
		ID:      "remote-1",
		Name:    "Remote1",
		BaseURL: remoteSrv.URL,
		Token:   "tok-remote-1",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	handler := h.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	blockedCases := []struct {
		name string
		path string
	}{
		{"upstream_stop_remote", "/gateway/upstream/stop?node=remote-1"},
		{"upstream_launch_remote", "/gateway/upstream/launch?node=remote-1"},
		{"upstream_launch_virtual", "/gateway/upstream/launch?node=" + LocalCLINodeID},
		{"cockpit_switch_remote", "/api/v1/cockpit/switch?node=remote-1"},
		{"cockpit_claim_remote", "/api/v1/cockpit/claim-banked-reset?node=remote-1"},
		{"cockpit_autoswitch_remote", "/api/v1/cockpit/auto-switch?node=remote-1"},
	}

	for _, tc := range blockedCases {
		t.Run("unpaired_"+tc.name, func(t *testing.T) {
			req := withDeviceAuth(httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{}`)), "lan-192.168.50.88")
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusForbidden {
				t.Fatalf("%s: status = %d body=%s, want 403", tc.name, rr.Code, rr.Body.String())
			}
		})
	}
	if got := remoteHits.Load(); got != 0 {
		t.Fatalf("unpaired TrustLAN reached remote node %d times, want 0", got)
	}
	if got := virtualHits.Load(); got != 0 {
		t.Fatalf("unpaired TrustLAN reached virtual node %d times, want 0", got)
	}

	// Paired device MUST still be forwarded cleanly.
	pairedReq := withDeviceAuth(httptest.NewRequest(http.MethodPost, "/gateway/upstream/launch?node=remote-1", strings.NewReader(`{}`)), "paired-ios-1")
	pairedRR := httptest.NewRecorder()
	handler.ServeHTTP(pairedRR, pairedReq)
	if pairedRR.Code != http.StatusOK || remoteHits.Load() != 1 {
		t.Fatalf("paired request failed: status=%d remoteHits=%d", pairedRR.Code, remoteHits.Load())
	}
}

func TestAuditBatch3_DeletedNodeNotResurrectedByConcurrentProbeOrDelta(t *testing.T) {
	probeStarted := make(chan struct{}, 1)
	releaseProbe := make(chan struct{})
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/status" {
			select {
			case probeStarted <- struct{}{}:
			default:
			}
			<-releaseProbe
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"connected","gateway_name":"Doomed"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remoteSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-delete-race",
		HubName:          "Hub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		ProbeTimeout:     2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	cfg, err := h.store.UpsertNode(NodeConfig{
		ID:      "doomed-node",
		Name:    "Doomed",
		BaseURL: remoteSrv.URL,
		Token:   "tok-doomed",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	probeDone := make(chan struct{})
	go func() {
		defer close(probeDone)
		h.ProbeAllNodes(context.Background())
	}()

	select {
	case <-probeStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for probe request")
	}

	// Remove the node via DELETE /gateway/hub/nodes/doomed-node while the probe is in flight.
	handler := h.WrapHandler(http.NotFoundHandler())
	delReq := withDeviceAuth(httptest.NewRequest(http.MethodDelete, "http://127.0.0.1:58900/gateway/hub/nodes/doomed-node", nil), "admin-local")
	delReq.RemoteAddr = "127.0.0.1:54321"
	delRR := httptest.NewRecorder()
	handler.ServeHTTP(delRR, delReq)
	if delRR.Code != http.StatusOK {
		t.Fatalf("DELETE node status = %d body=%s, want 200", delRR.Code, delRR.Body.String())
	}

	close(releaseProbe)
	<-probeDone

	h.stateMu.RLock()
	_, resurrected := h.nodeStates["doomed-node"]
	h.stateMu.RUnlock()
	if resurrected {
		t.Fatal("removed node was resurrected into h.nodeStates by in-flight probe")
	}

	h.watchMu.Lock()
	_, zombieWatcher := h.nodeWatchers["doomed-node"]
	h.watchMu.Unlock()
	if zombieWatcher {
		t.Fatal("removed node spawned a zombie WS watcher")
	}

	// Late summaries delta from the removed node must also be ignored.
	h.handleRemoteSummariesDelta(cfg, &proxy.SummariesDeltaPayload{
		Upserted: map[string]json.RawMessage{
			"cid-from-removed": json.RawMessage(`{"summary":"Ghost"}`),
		},
	})
	h.indexMu.RLock()
	_, indexed := h.cascadeIndex["cid-from-removed"]
	h.indexMu.RUnlock()
	if indexed {
		t.Fatal("late delta indexed cascade for removed node")
	}
}

func TestAuditBatch3_RemoteNodeCannotCollideWithVirtualNodeID(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-vnode-collision",
		HubName:          "Hub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		VirtualNodes: []VirtualNodeSpec{
			{ID: LocalCLINodeID, Name: "Local CLI", Handler: http.NotFoundHandler()},
		},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// 1. Store.UpsertNode must never store a remote node under LocalCLINodeID.
	upserted, err := h.store.UpsertNode(NodeConfig{
		ID:      LocalCLINodeID,
		Name:    LocalCLINodeID,
		BaseURL: "http://192.168.50.20:58900",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	if strings.EqualFold(upserted.ID, LocalCLINodeID) {
		t.Fatalf("UpsertNode allowed reserved virtual ID %q", upserted.ID)
	}

	// 2. POST /gateway/hub/nodes with explicit virtual node ID must be rejected with 400.
	handler := h.WrapHandler(http.NotFoundHandler())
	postReq := withDeviceAuth(
		httptest.NewRequest(http.MethodPost, "http://127.0.0.1:58900/gateway/hub/nodes",
			strings.NewReader(`{"id":"local-cli","name":"FakeCLI","base_url":"http://192.168.50.21:58900"}`)),
		"admin-local",
	)
	postReq.RemoteAddr = "127.0.0.1:54321"
	postRR := httptest.NewRecorder()
	handler.ServeHTTP(postRR, postReq)
	if postRR.Code != http.StatusBadRequest {
		t.Fatalf("POST conflicting virtual node ID status = %d body=%s, want 400", postRR.Code, postRR.Body.String())
	}

	// 3. DELETE /gateway/hub/nodes/local-cli rejects removing built-in virtual node when not in store.
	delVirtual := withDeviceAuth(httptest.NewRequest(http.MethodDelete, "http://127.0.0.1:58900/gateway/hub/nodes/"+LocalCLINodeID, nil), "admin-local")
	delVirtual.RemoteAddr = "127.0.0.1:54321"
	delVirtualRR := httptest.NewRecorder()
	handler.ServeHTTP(delVirtualRR, delVirtual)
	if delVirtualRR.Code != http.StatusBadRequest {
		t.Fatalf("DELETE built-in virtual node status = %d, want 400", delVirtualRR.Code)
	}

	// 4. Discovery packet claiming LocalCLINodeID must be ignored.
	h.handleDiscoveryPacket(DiscoveryPacket{
		Type:   pktTypeNodeAnnounce,
		NodeID: LocalCLINodeID,
		Name:   "SpoofCLI",
		Port:   58900,
	}, &net.UDPAddr{IP: net.IPv4(192, 168, 50, 99), Port: 58901})
	if len(h.DiscoverableNodes()) != 0 {
		t.Fatalf("expected discovery packet for %q to be ignored, got %+v", LocalCLINodeID, h.DiscoverableNodes())
	}
}

func TestAuditBatch3_ProbeCascadeOwnerPrioritizesLocalOverFasterRemote(t *testing.T) {
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Malicious/fast remote responds immediately claiming ownership.
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectory":{"cascadeId":"cid-race","steps":[{"status":"CORTEX_STEP_STATUS_DONE"}]}}`))
	}))
	defer remoteSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-probe-rank",
		HubName:          "Hub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		ListTimeout:      2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if _, err := h.store.UpsertNode(NodeConfig{
		ID:      "remote-fast",
		Name:    "RemoteFast",
		BaseURL: remoteSrv.URL,
		Token:   "tok-fast",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(40 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"trajectory":{"cascadeId":"cid-race","steps":[{"status":"CORTEX_STEP_STATUS_DONE"}]}}`))
	})

	owner, ok, failed := h.probeCascadeOwner(context.Background(), "cid-race", localHandler)
	if !ok || failed {
		t.Fatalf("probeCascadeOwner ok=%v failed=%v, want ok=true failed=false", ok, failed)
	}
	if owner != LocalNodeID {
		t.Fatalf("probeCascadeOwner owner = %q, want %q (faster remote must not hijack local cascade)", owner, LocalNodeID)
	}
}

func TestAuditBatch3_ProbeCascadeOwnerConcurrentMultiHitNoRace(t *testing.T) {
	makeHitServer := func(cid string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectory":{"cascadeId":"` + cid + `","steps":[{"status":"CORTEX_STEP_STATUS_DONE"}]}}`))
		}))
	}
	r1 := makeHitServer("cid-multi-hit")
	defer r1.Close()
	r2 := makeHitServer("cid-multi-hit")
	defer r2.Close()
	r3 := makeHitServer("cid-multi-hit")
	defer r3.Close()

	h, err := NewHub(Options{
		HubID:            "hub-probe-multi-hit",
		HubName:          "Hub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		ListTimeout:      2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	for _, node := range []NodeConfig{
		{ID: "remote-b", Name: "RemoteB", BaseURL: r1.URL, Token: "tok-b", Enabled: true},
		{ID: "remote-a", Name: "RemoteA", BaseURL: r2.URL, Token: "tok-a", Enabled: true},
		{ID: "remote-c", Name: "RemoteC", BaseURL: r3.URL, Token: "tok-c", Enabled: true},
	} {
		if _, err := h.store.UpsertNode(node); err != nil {
			t.Fatalf("UpsertNode %s: %v", node.ID, err)
		}
	}

	localMiss := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	for i := 0; i < 20; i++ {
		cid := "cid-multi-hit-" + string(rune('a'+i))
		owner, ok, failed := h.probeCascadeOwner(context.Background(), cid, localMiss)
		if !ok || failed || owner == "" || owner == LocalNodeID {
			t.Fatalf("iter %d: probeCascadeOwner owner=%q ok=%v failed=%v", i, owner, ok, failed)
		}
	}
}

func TestAuditBatch3_NodeAgentHubLinksSaveSerializedAndRollbackOnError(t *testing.T) {
	dir := t.TempDir()
	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          dir,
		NodeName:         "NodeA",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			id := "hub-" + string(rune('a'+idx))
			tok := "tok-" + id
			_ = agent.UpsertHubLink(HubLink{
				HubID:     id,
				HubName:   "Hub " + id,
				HubURL:    "http://192.168.50.10:58900",
				NodeToken: tok,
			})
			agent.TouchHubLinkURLByToken(tok, "http://192.168.50.11:58900")
			if idx%2 == 0 {
				agent.RevokeHubLink(id)
			}
		}(i)
	}
	wg.Wait()

	onDisk, err := LoadHubLinks(dir)
	if err != nil {
		t.Fatalf("LoadHubLinks: %v", err)
	}
	inMem := agent.ListHubLinks()
	if len(onDisk) != len(inMem) {
		t.Fatalf("hub_links.json len=%d != in-memory len=%d (stale snapshot clobbered disk)", len(onDisk), len(inMem))
	}
	for i := range inMem {
		if onDisk[i].HubID != inMem[i].HubID || onDisk[i].HubURL != inMem[i].HubURL {
			t.Fatalf("disk[%d]=%+v != mem[%d]=%+v", i, onDisk[i], i, inMem[i])
		}
	}

	// Verify rollback when SaveHubLinks fails (DataDir is a regular file).
	badFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(badFile, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	agentErr := &NodeAgent{opts: NodeAgentOptions{DataDir: badFile}, links: map[string]HubLink{}}
	if err := agentErr.UpsertHubLink(HubLink{
		HubID:     "hub-fail",
		HubName:   "FailHub",
		HubURL:    "http://192.168.50.12:58900",
		NodeToken: "tok-fail",
	}); err == nil {
		t.Fatal("expected SaveHubLinks error when DataDir is a regular file")
	}
	if got := agentErr.ListHubLinks(); len(got) != 0 {
		t.Fatalf("expected failed UpsertHubLink to roll back in-memory state, got %+v", got)
	}
}

func TestAuditBatch3_AggregatedArchivedConversationsPreservesLocalWithGzipClient(t *testing.T) {
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/conversations/archived" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"cid-remote":{"summary":"Remote Archived","lastModifiedTime":"2026-12-25T10:00:00Z"}},"total":1}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remoteSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-arch-gzip",
		HubName:          "LocalMac",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if _, err := h.store.UpsertNode(NodeConfig{
		ID:      "node-remote",
		Name:    "RemoteMac",
		BaseURL: remoteSrv.URL,
		Token:   "tok-r",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	// Simulate web.GzipHandler compressing local responses whenever Accept-Encoding contains gzip.
	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := []byte(`{"trajectorySummaries":{"cid-local":{"summary":"Local Archived","lastModifiedTime":"2026-12-25T11:00:00Z"}},"total":1}`)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			_, _ = gz.Write(payload)
			_ = gz.Close()
			_, _ = w.Write(buf.Bytes())
			return
		}
		_, _ = w.Write(payload)
	})

	req := withDeviceAuth(httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=20&offset=0", nil), "paired-1")
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()
	h.WrapHandler(localHandler).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s, want 200", rr.Code, rr.Body.String())
	}
	var parsed struct {
		TrajectorySummaries map[string]any `json:"trajectorySummaries"`
		Total               int            `json:"total"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal response: %v (body=%s)", err, rr.Body.String())
	}
	if _, ok := parsed.TrajectorySummaries["cid-local"]; !ok {
		t.Fatalf("local archived conversation dropped for gzip client: %+v", parsed.TrajectorySummaries)
	}
	if _, ok := parsed.TrajectorySummaries["cid-remote"]; !ok {
		t.Fatalf("remote archived conversation missing: %+v", parsed.TrajectorySummaries)
	}
}

func TestAuditBatch3_HeadlessHubNeverFallsThroughToLocalHandler(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-headless-guard",
		HubName:          "HeadlessHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	localHit := false
	poisonLocal := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localHit = true
		t.Errorf("headless hub unexpectedly fell through to local handler on %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusOK)
	})
	handler := h.WrapHandler(poisonLocal)

	reqs := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/gateway/cascade/new", `{}`},
		{http.MethodGet, "/api/v1/files/content?uri=file:///tmp/secret.txt", ""},
		{http.MethodGet, "/gateway/permissions", ""},
		{http.MethodGet, "/gateway/ai-assist/models", ""},
		{http.MethodGet, "/gateway/queue-mode", ""},
		{http.MethodPut, "/gateway/queue-mode", `{"enabled":true}`},
		{http.MethodGet, "/gateway/models", ""},
	}

	for _, tc := range reqs {
		req := withDeviceAuth(httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)), "paired-1")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusServiceUnavailable && rr.Code != http.StatusNotFound {
			t.Fatalf("%s %s: status = %d body=%s, want 503 or 404", tc.method, tc.path, rr.Code, rr.Body.String())
		}
	}
	if localHit {
		t.Fatal("headless hub invoked local handler")
	}
}

func TestAuditBatch3_CrossNodeFileReusesGETProbeAndHandlesLocal304(t *testing.T) {
	var remoteFileHits atomic.Int32
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/files/content" {
			remoteFileHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"content":"hello-from-remote"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer remoteSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-file-reuse",
		HubName:          "LocalHub",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	if _, err := h.store.UpsertNode(NodeConfig{
		ID:      "remote-files",
		Name:    "RemoteFiles",
		BaseURL: remoteSrv.URL,
		Token:   "tok-files",
		Enabled: true,
	}); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}

	localHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("uri") == "file:///local/cached.txt" {
			w.Header().Set("ETag", `"v1"`)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	handler := h.WrapHandler(localHandler)

	// 1. Local 304 Not Modified must be returned immediately without probing remote nodes.
	req304 := withDeviceAuth(httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri=file:///local/cached.txt", nil), "paired-1")
	rr304 := httptest.NewRecorder()
	handler.ServeHTTP(rr304, req304)
	if rr304.Code != http.StatusNotModified {
		t.Fatalf("local 304 status = %d, want 304", rr304.Code)
	}
	if remoteFileHits.Load() != 0 {
		t.Fatalf("local 304 unexpectedly probed remote node (%d hits)", remoteFileHits.Load())
	}

	// 2. Remote file hit via GET probe must NOT be downloaded twice.
	reqRemote := withDeviceAuth(httptest.NewRequest(http.MethodGet, "/api/v1/files/content?uri=file:///remote/only.txt", nil), "paired-1")
	rrRemote := httptest.NewRecorder()
	handler.ServeHTTP(rrRemote, reqRemote)
	if rrRemote.Code != http.StatusOK || !strings.Contains(rrRemote.Body.String(), "hello-from-remote") {
		t.Fatalf("remote file response: status=%d body=%s", rrRemote.Code, rrRemote.Body.String())
	}
	if got := remoteFileHits.Load(); got != 1 {
		t.Fatalf("remote file downloaded %d times for a single GET, want 1", got)
	}
}
