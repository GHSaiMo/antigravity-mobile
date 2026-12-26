package hub

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWave8_UDPDiscoveryRejectsPublicNonLANSources(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-wave8-udp",
		HubName:          "HubWave8",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	publicIPs := []net.IP{
		net.IPv4(8, 8, 8, 8),
		net.IPv4(1, 1, 1, 1),
		net.IPv4(198, 51, 100, 23),
		net.IPv4(203, 0, 113, 45),
	}
	for i, ip := range publicIPs {
		remote := &net.UDPAddr{IP: ip, Port: 58901}
		h.handleDiscoveryPacket(DiscoveryPacket{
			Type:   pktTypeNodeAnnounce,
			NodeID: "pub-node-" + string(rune('a'+i)),
			Name:   "PublicSpoof",
			Port:   58900,
		}, remote)

		if shouldRespondToDiscoveryProbe(DiscoveryPacket{Type: pktTypeHubProbe}, remote) {
			t.Fatalf("shouldRespondToDiscoveryProbe accepted public IP %s", ip)
		}
		if hubURLMatchesUDPSource("http://"+ip.String()+":58900", ip) {
			t.Fatalf("hubURLMatchesUDPSource accepted public IP %s", ip)
		}
	}

	if got := h.DiscoverableNodes(); len(got) != 0 {
		t.Fatalf("expected public UDP announcements to be dropped, got %+v", got)
	}

	// Private RFC 1918 LAN and loopback sources remain accepted.
	lanRemote := &net.UDPAddr{IP: net.IPv4(192, 168, 50, 77), Port: 58901}
	h.handleDiscoveryPacket(DiscoveryPacket{
		Type:   pktTypeNodeAnnounce,
		NodeID: "lan-node-ok",
		Name:   "LANNode",
		Port:   58900,
	}, lanRemote)
	if got := h.DiscoverableNodes(); len(got) != 1 || got[0].NodeID != "lan-node-ok" {
		t.Fatalf("expected private LAN announcement to be accepted, got %+v", got)
	}
	if !shouldRespondToDiscoveryProbe(DiscoveryPacket{Type: pktTypeHubProbe}, lanRemote) {
		t.Fatalf("shouldRespondToDiscoveryProbe rejected valid LAN peer")
	}
	if !hubURLMatchesUDPSource("http://192.168.50.77:58900", lanRemote.IP) {
		t.Fatalf("hubURLMatchesUDPSource rejected matching private LAN IP")
	}
	loopRemote := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 58901}
	if !shouldRespondToDiscoveryProbe(DiscoveryPacket{Type: pktTypeHubAnnounce}, loopRemote) {
		t.Fatalf("shouldRespondToDiscoveryProbe rejected loopback peer")
	}
}

func TestWave8_HubEndpointsReturn413OnOversizedBodies(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-wave8-413",
		HubName:          "Hub413",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	dummyLocal := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	cases := []struct {
		name    string
		method  string
		path    string
		size    int
		invoke  func(w http.ResponseWriter, r *http.Request)
	}{
		{
			name:   "queue-mode",
			method: http.MethodPost,
			path:   "/gateway/queue-mode",
			size:   16*1024 + 1,
			invoke: func(w http.ResponseWriter, r *http.Request) { h.handleHubQueueMode(w, r, dummyLocal) },
		},
		{
			name:   "background-task-log",
			method: http.MethodPost,
			path:   "/gateway/tasks/background/log",
			size:   16*1024 + 1,
			invoke: func(w http.ResponseWriter, r *http.Request) { h.handleBackgroundTaskLogRoute(w, r, dummyLocal) },
		},
		{
			name:   "permissions",
			method: http.MethodPost,
			path:   "/gateway/permissions",
			size:   64*1024 + 1,
			invoke: func(w http.ResponseWriter, r *http.Request) { h.handleHubPermissions(w, r, dummyLocal) },
		},
		{
			name:   "search",
			method: http.MethodPost,
			path:   "/api/exa.language_server_pb.LanguageServerService/SearchConversations",
			size:   64*1024 + 1,
			invoke: func(w http.ResponseWriter, r *http.Request) { h.handleAggregatedSearch(w, r, dummyLocal) },
		},
		{
			name:   "slash-commands",
			method: http.MethodPost,
			path:   "/gateway/slash-commands",
			size:   64*1024 + 1,
			invoke: func(w http.ResponseWriter, r *http.Request) { h.handleHubSlashCommands(w, r, dummyLocal) },
		},
		{
			name:   "read-projects",
			method: http.MethodPost,
			path:   "/api/exa.language_server_pb.LanguageServerService/ReadProjects",
			size:   256*1024 + 1,
			invoke: func(w http.ResponseWriter, r *http.Request) { h.handleAggregatedReadProjects(w, r, dummyLocal) },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewReader(bytes.Repeat([]byte("a"), tc.size)))
			rec := httptest.NewRecorder()
			tc.invoke(rec, req)
			if rec.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("%s status = %d body=%s, want 413", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestWave8_TrajAggSingleflightNilSnapDoesNotPanic(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-wave8-sf",
		HubName:          "HubSF",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		Headless:         true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	key := trajAggCacheKey{
		rev:             h.events.currentRev(),
		filter:          h.store.ActiveFilter(),
		excludeArchived: false,
		stripIsUnread:   false,
		nodesSig:        buildHubNodesSig(h.filteredRemoteNodes(), h.includeLocalInAggregation()),
		bodyKey:         "",
	}
	abortedFlight := &trajAggFlight{done: make(chan struct{})}
	close(abortedFlight.done) // Simulates a leader that panicked before populating snap/err.

	h.trajAggMu.Lock()
	h.trajAggFlights = map[trajAggCacheKey]*trajAggFlight{key: abortedFlight}
	h.trajAggMu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	rec := httptest.NewRecorder()
	h.handleAggregatedTrajectories(rec, req, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("aborted singleflight status = %d body=%s, want 500", rec.Code, rec.Body.String())
	}
}

func TestWave8_NilLocalHandlerDoesNotPanicInNonHeadlessHub(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-wave8-nil-local",
		HubName:          "HubNilLocal",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		Headless:         false,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// Add one disabled/unreachable check or call handlers directly with local == nil.
	reqs := []struct {
		name   string
		invoke func(w http.ResponseWriter)
	}{
		{
			name: "status",
			invoke: func(w http.ResponseWriter) {
				req := httptest.NewRequest(http.MethodGet, "/gateway/status", nil)
				h.handleAggregatedStatus(w, req, nil)
			},
		},
		{
			name: "projects",
			invoke: func(w http.ResponseWriter) {
				req := httptest.NewRequest(http.MethodGet, "/gateway/projects", nil)
				h.handleAggregatedProjects(w, req, nil)
			},
		},
		{
			name: "read-projects",
			invoke: func(w http.ResponseWriter) {
				req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/ReadProjects", strings.NewReader("{}"))
				h.handleAggregatedReadProjects(w, req, nil)
			},
		},
		{
			name: "search",
			invoke: func(w http.ResponseWriter) {
				req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":"x"}`))
				h.handleAggregatedSearch(w, req, nil)
			},
		},
		{
			name: "background-tasks",
			invoke: func(w http.ResponseWriter) {
				req := httptest.NewRequest(http.MethodGet, "/gateway/tasks/background", nil)
				h.handleAggregatedBackgroundTasks(w, req, nil)
			},
		},
		{
			name: "ai-assist-delete",
			invoke: func(w http.ResponseWriter) {
				req := httptest.NewRequest(http.MethodDelete, "/gateway/ai-assist/prefs", nil)
				h.handleHubAIAssistPrefs(w, req, nil)
			},
		},
		{
			name: "ai-assist-post",
			invoke: func(w http.ResponseWriter) {
				req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"enabled":true}`))
				h.handleHubAIAssistPrefs(w, req, nil)
			},
		},
		{
			name: "attachment-upload",
			invoke: func(w http.ResponseWriter) {
				req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", strings.NewReader("x"))
				h.handleHubAttachmentUpload(w, req, nil)
			},
		},
	}

	for _, tc := range reqs {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.invoke(rec)
			if rec.Code == 0 {
				t.Fatalf("%s did not write any HTTP status", tc.name)
			}
		})
	}
}

func TestWave8_WaitContextTimerStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if waitContextTimer(ctx, 10*time.Second) {
		t.Fatal("waitContextTimer returned true on canceled context")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("waitContextTimer did not exit promptly on cancel: %v", time.Since(start))
	}
	if !waitContextTimer(context.Background(), 5*time.Millisecond) {
		t.Fatal("waitContextTimer returned false when timer fired normally")
	}
}

func TestWave8_HubRejectsUnpairedLANDestopUpdateApplyBeforeForwarding(t *testing.T) {
	var remoteHits int
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer remoteSrv.Close()

	h, err := NewHub(Options{
		HubID:            "hub-wave8-lan-update",
		HubName:          "HubLANUpdate",
		DataDir:          t.TempDir(),
		StaticNodes:      []string{"mac=" + remoteSrv.URL},
		DisableDiscovery: true,
		Headless:         true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	handler := h.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Unpaired TrustLAN synthetic caller ("lan-*") must be blocked before Hub forwards to remote node.
	unpairedReq := withDeviceAuth(
		httptest.NewRequest(http.MethodPost, "/gateway/desktop/update/apply?node=mac", strings.NewReader(`{"confirm":true}`)),
		"lan-192.168.50.99",
	)
	recUnpaired := httptest.NewRecorder()
	handler.ServeHTTP(recUnpaired, unpairedReq)
	if recUnpaired.Code != http.StatusForbidden {
		t.Fatalf("unpaired LAN POST /gateway/desktop/update/apply status = %d body=%s, want 403", recUnpaired.Code, recUnpaired.Body.String())
	}
	if remoteHits != 0 {
		t.Fatalf("expected 0 remote hits for blocked unpaired LAN request, got %d", remoteHits)
	}

	// Paired device must still be allowed to forward.
	pairedReq := withDeviceAuth(
		httptest.NewRequest(http.MethodPost, "/gateway/desktop/update/apply?node=mac", strings.NewReader(`{"confirm":true}`)),
		"dev-paired-ios",
	)
	recPaired := httptest.NewRecorder()
	handler.ServeHTTP(recPaired, pairedReq)
	if recPaired.Code != http.StatusOK || remoteHits != 1 {
		t.Fatalf("paired POST /gateway/desktop/update/apply status=%d remoteHits=%d, want 200 and 1", recPaired.Code, remoteHits)
	}
}

func TestWave8_RejectUnpairedLANSkipsDeviceIDResolverOnNonRestrictedRoutes(t *testing.T) {
	var resolverCalls int
	h, err := NewHub(Options{
		HubID:            "hub-wave8-fastpath",
		HubName:          "HubFast",
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		DeviceIDResolver: func(r *http.Request) string {
			resolverCalls++
			return "lan-192.168.50.10"
		},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	req := withDeviceAuth(httptest.NewRequest(http.MethodGet, "/gateway/status", nil), "lan-192.168.50.10")
	rec := httptest.NewRecorder()
	if h.rejectUnpairedLANRestrictedRoute(rec, req) {
		t.Fatal("GET /gateway/status should not be rejected")
	}
	if resolverCalls != 0 {
		t.Fatalf("DeviceIDResolver called %d times for non-restricted route, want 0", resolverCalls)
	}

	restrictedReq := withDeviceAuth(httptest.NewRequest(http.MethodPost, "/gateway/upstream/stop", nil), "lan-192.168.50.10")
	rec2 := httptest.NewRecorder()
	if !h.rejectUnpairedLANRestrictedRoute(rec2, restrictedReq) {
		t.Fatal("POST /gateway/upstream/stop should be rejected for unpaired LAN caller")
	}
	if resolverCalls != 1 {
		t.Fatalf("DeviceIDResolver called %d times for restricted route, want 1", resolverCalls)
	}
}

func TestWave8_TouchHubLinkURLByTokenFastPathAvoidsWriteLockWhenUnchangedOrInvalid(t *testing.T) {
	agent, err := NewNodeAgent(NodeAgentOptions{
		DataDir:          t.TempDir(),
		NodeName:         "NodeFast",
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewNodeAgent: %v", err)
	}
	const tok = "mgy_node_tok_fastpath"
	const url1 = "http://192.168.50.10:58900"
	const url2 = "http://192.168.50.20:58900"
	if err := agent.UpsertHubLink(HubLink{
		HubID:     "hub-fast",
		HubName:   "HubFast",
		HubURL:    url1,
		NodeToken: tok,
	}); err != nil {
		t.Fatalf("UpsertHubLink: %v", err)
	}

	// Hold exclusive linksSaveMu to prove unchanged and invalid TouchHubLinkURLByToken calls
	// exit via the RLock fast path without ever blocking on linksSaveMu.
	agent.linksSaveMu.Lock()
	done := make(chan struct{})
	go func() {
		agent.TouchHubLinkURLByToken(tok, url1)
		agent.TouchHubLinkURLByToken("invalid_token", url2)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		agent.linksSaveMu.Unlock()
		t.Fatal("TouchHubLinkURLByToken blocked on linksSaveMu for unchanged/invalid token")
	}
	agent.linksSaveMu.Unlock()

	// Actual URL migration still updates and persists properly.
	agent.TouchHubLinkURLByToken(tok, url2)
	links := agent.ListHubLinks()
	if len(links) != 1 || links[0].HubURL != url2 {
		t.Fatalf("expected HubURL updated to %q, got %+v", url2, links)
	}
}
