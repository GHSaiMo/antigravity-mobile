package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/auth"
)

func TestHubWrapHandler_GuestShareCannotBypassIsolationWithHubForwardedHeader(t *testing.T) {
	h, err := NewHub(Options{
		HubID:            "hub-guest-fwd-guard",
		HubName:          "GuestFwdGuardHub",
		Headless:         false,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	var localHits atomic.Int32
	local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localHits.Add(1)
		w.WriteHeader(http.StatusOK)
	})
	handler := h.WrapHandler(local)

	guestShare := &auth.GuestShare{
		ShareID:       "sh-fwd-1",
		CascadeID:     "cid-shared-fwd",
		GuestDeviceID: auth.GuestDevicePrefix + "fwd1",
		Mode:          auth.GuestShareModeCollaborate,
		Status:        auth.GuestShareStatusActive,
	}
	withGuestForwarded := func(method, target, body string) *http.Request {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set(HeaderHubForwarded, "1")
		ctx := context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{
			DeviceID: guestShare.GuestDeviceID,
			Platform: "guest",
		})
		ctx = context.WithValue(ctx, auth.GuestShareContextKey, guestShare)
		return req.WithContext(ctx)
	}

	blocked := []struct {
		name   string
		method string
		target string
		body   string
	}{
		{"hub_status", http.MethodGet, "/gateway/hub/status", ""},
		{"drafts", http.MethodGet, "/gateway/drafts", ""},
		{"files_content", http.MethodGet, "/api/v1/files/content?uri=/etc/hosts", ""},
		{"steps_other_cascade", http.MethodGet, "/gateway/cascade/steps?cascadeId=cid-other", ""},
		{"steps_node_override", http.MethodGet, "/gateway/cascade/steps?cascadeId=cid-shared-fwd&node=remote-1", ""},
		{"interaction_other_cascade", http.MethodPost, "/gateway/cascade/interaction", `{"cascadeId":"cid-other"}`},
	}
	for _, tc := range blocked {
		t.Run("blocked_"+tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, withGuestForwarded(tc.method, tc.target, tc.body))
			if rr.Code != http.StatusForbidden {
				t.Fatalf("%s with %s: status = %d body=%s, want 403", tc.name, HeaderHubForwarded, rr.Code, rr.Body.String())
			}
		})
	}
	if got := localHits.Load(); got != 0 {
		t.Fatalf("local handler was reached %d times by forbidden guest requests carrying %s, want 0", got, HeaderHubForwarded)
	}

	// Allowed guest route still reaches local on non-headless Hub.
	rrOK := httptest.NewRecorder()
	handler.ServeHTTP(rrOK, withGuestForwarded(http.MethodGet, "/gateway/guest/state", ""))
	if rrOK.Code != http.StatusOK {
		t.Fatalf("allowed guest state with %s: status = %d, want 200", HeaderHubForwarded, rrOK.Code)
	}
	if got := localHits.Load(); got != 1 {
		t.Fatalf("local handler hits = %d, want 1", got)
	}

	// Headless Hub must still reject even allowed guest route when X-Mgy-Hub-Forwarded: 1 is spoofed.
	hHeadless, err := NewHub(Options{
		HubID:            "hub-guest-fwd-headless",
		HubName:          "HeadlessFwdHub",
		Headless:         true,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("NewHub(headless): %v", err)
	}
	defer hHeadless.Stop()

	rrHeadless := httptest.NewRecorder()
	hHeadless.WrapHandler(local).ServeHTTP(rrHeadless, withGuestForwarded(http.MethodGet, "/gateway/guest/state", ""))
	if rrHeadless.Code != http.StatusForbidden {
		t.Fatalf("headless guest state with %s: status = %d, want 403", HeaderHubForwarded, rrHeadless.Code)
	}
	if got := localHits.Load(); got != 1 {
		t.Fatalf("headless local handler hits = %d, want 1", got)
	}
}

func TestHandleAggregatedArchivedConversations_BatchIndexesAndClearsNegativeProbes(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"trajectorySummaries": {
				"cid-arch-remote": {
					"summary": "Remote archived task",
					"workspaceName": "RepoR",
					"lastModifiedTime": "2026-12-20T10:00:00Z",
					"annotations": {"archived": true}
				}
			},
			"total": 1,
			"hasMore": false,
			"nextOffset": 1
		}`))
	}))
	defer remote.Close()

	h, err := NewHub(Options{
		HubID:            "hub-arch-batch",
		HubName:          "ArchBatchHub",
		Headless:         false,
		DataDir:          t.TempDir(),
		DisableDiscovery: true,
		StaticNodes:      []string{"RemoteArch=" + remote.URL + "|tok-arch"},
	})
	if err != nil {
		t.Fatalf("NewHub: %v", err)
	}
	defer h.Stop()

	// Pre-seed negative probe cache entries for both local and remote archived cascades.
	curRev := h.events.currentRev()
	h.recordNegativeProbe("cid-arch-local", curRev)
	h.recordNegativeProbe("cid-arch-remote", curRev)

	local := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"trajectorySummaries": {
				"cid-arch-local": {
					"summary": "Local archived task",
					"workspaceName": "RepoL",
					"lastModifiedTime": "2026-12-21T10:00:00Z",
					"annotations": {"archived": true}
				}
			},
			"total": 1,
			"hasMore": false,
			"nextOffset": 1
		}`))
	})

	req := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=20&offset=0", nil)
	ctx := context.WithValue(req.Context(), auth.DeviceContextKey, &auth.PairedDevice{
		DeviceID: "admin-local",
		Platform: "local",
	})
	rr := httptest.NewRecorder()
	h.WrapHandler(local).ServeHTTP(rr, req.WithContext(ctx))
	if rr.Code != http.StatusOK {
		t.Fatalf("archived aggregation status = %d body=%s, want 200", rr.Code, rr.Body.String())
	}

	if owner, ok := h.lookupCascadeNode("cid-arch-local"); !ok || owner != LocalNodeID {
		t.Fatalf("cid-arch-local owner = (%q, %v), want (%q, true)", owner, ok, LocalNodeID)
	}
	nodes := h.store.ListNodes()
	if len(nodes) != 1 {
		t.Fatalf("expected 1 remote node, got %d", len(nodes))
	}
	if owner, ok := h.lookupCascadeNode("cid-arch-remote"); !ok || owner != nodes[0].ID {
		t.Fatalf("cid-arch-remote owner = (%q, %v), want (%q, true)", owner, ok, nodes[0].ID)
	}
	if h.isCascadeNegativelyCached("cid-arch-local") || h.isCascadeNegativelyCached("cid-arch-remote") {
		t.Fatalf("expected negative probe entries to be cleared after archived indexing")
	}
}
