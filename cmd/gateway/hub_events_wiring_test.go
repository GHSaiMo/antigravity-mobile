package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/testutil"
	"antigravity-mobile/web"

	"github.com/gorilla/websocket"
)

type testGatewayEventsFrame struct {
	Type         string                     `json:"type"`
	Rev          uint64                     `json:"rev"`
	TS           int64                      `json:"ts,omitempty"`
	OrderRev     uint64                     `json:"orderRev,omitempty"`
	UIPrefsRev   uint64                     `json:"uiPrefsRev,omitempty"`
	DraftsRev    uint64                     `json:"draftsRev,omitempty"`
	AccountEpoch uint64                     `json:"accountEpoch,omitempty"`
	Account      *proxy.AccountEventPayload `json:"account,omitempty"`
}

func seedPersistedRoamingWatermarks(t *testing.T, dataDir string, orderRev int64, uiUpdatedAtMs int64, draftsGlobalRev uint64) {
	t.Helper()
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatalf("MkdirAll(%s): %v", dataDir, err)
	}
	orderJSON, err := json.Marshal(proxy.ConversationOrderPrefs{
		OrderMode:   proxy.ConversationOrderModeActivity,
		Rev:         orderRev,
		UpdatedAtMs: uiUpdatedAtMs,
	})
	if err != nil {
		t.Fatalf("marshal conversation order: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "conversation_order_prefs.json"), orderJSON, 0o600); err != nil {
		t.Fatalf("write conversation_order_prefs.json: %v", err)
	}

	uiJSON, err := json.Marshal(map[string]any{
		"showToolDetails": true,
		"updatedAtMs":     uiUpdatedAtMs,
	})
	if err != nil {
		t.Fatalf("marshal ui prefs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "ui_preferences.json"), uiJSON, 0o600); err != nil {
		t.Fatalf("write ui_preferences.json: %v", err)
	}

	draftsJSON, err := json.Marshal(map[string]any{
		"version":   1,
		"globalRev": draftsGlobalRev,
		"drafts":    map[string]any{},
	})
	if err != nil {
		t.Fatalf("marshal drafts: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "drafts.json"), draftsJSON, 0o600); err != nil {
		t.Fatalf("write drafts.json: %v", err)
	}
	proxy.ResetUIPreferencesCache()
	t.Cleanup(proxy.ResetUIPreferencesCache)
}

func readTestEventsFrameOfType(t *testing.T, conn *websocket.Conn, wantType string) testGatewayEventsFrame {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		_ = conn.SetReadDeadline(deadline)
		_, raw, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("ReadMessage waiting for %q: %v", wantType, err)
		}
		var frame testGatewayEventsFrame
		if err := json.Unmarshal(raw, &frame); err != nil {
			t.Fatalf("unmarshal events frame %q: %v", string(raw), err)
		}
		if frame.Type == wantType {
			return frame
		}
		if frame.Type == "beat" || frame.Type == "changed" || frame.Type == "summaries_delta" {
			continue
		}
		t.Fatalf("received unexpected events frame %q while waiting for %q: %+v", frame.Type, wantType, frame)
	}
}

func assertNoExtraTargetEventFrame(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	deadline := time.Now().Add(150 * time.Millisecond)
	for {
		_ = conn.SetReadDeadline(deadline)
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var frame testGatewayEventsFrame
		if json.Unmarshal(raw, &frame) != nil {
			continue
		}
		switch frame.Type {
		case "conversation_order_changed", "ui_preferences_changed", "account_switched", "quota_changed":
			t.Fatalf("unexpected duplicate event frame: %+v", frame)
		}
	}
}

func TestWireHubEventSinks_HubAndDualMode(t *testing.T) {
	cases := []struct {
		name          string
		localDualMode bool
	}{
		{name: "hub_mode", localDualMode: false},
		{name: "local_dual_mode", localDualMode: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpHome := t.TempDir()
			t.Setenv("HOME", tmpHome)
			testutil.SetHome(t, tmpHome)
			t.Setenv("MULTIGRAVITY_DATA_DIR", "")

			const (
				wantOrderRev        int64  = 7
				wantUIUpdatedAtMs   int64  = 1765000000123
				wantDraftsGlobalRev uint64 = 12
			)
			dataDir := config.GetDataDir()
			seedPersistedRoamingWatermarks(t, dataDir, wantOrderRev, wantUIUpdatedAtMs, wantDraftsGlobalRev)

			insp := noopInspector{}
			p := proxy.NewProxy(insp)
			t.Cleanup(p.Shutdown)

			var (
				cliProxy     *proxy.Proxy
				cliInsp      *stubScopedDiscoverer
				virtualNodes []hub.VirtualNodeSpec
			)
			if tc.localDualMode {
				cliInsp = &stubScopedDiscoverer{scope: inspector.ScopeCLIOnly}
				cliProxy = proxy.NewProxy(cliInsp)
				cliProxy.SetTargetScope(inspector.ScopeCLIOnly)
				t.Cleanup(cliProxy.Shutdown)
				virtualNodes = append(virtualNodes, hub.VirtualNodeSpec{
					ID:        hub.LocalCLINodeID,
					Name:      "CLI",
					Version:   Version,
					Handler:   buildVirtualNodeHandler(cliProxy, cliInsp),
					Proxy:     cliProxy,
					Inspector: cliInsp,
				})
			}

			authStore, err := auth.NewAuthStore(filepath.Join(dataDir, "devices.json"))
			if err != nil {
				t.Fatalf("NewAuthStore: %v", err)
			}
			t.Cleanup(authStore.Close)

			const testTok = "tok-hub-events-wiring-test"
			if err := authStore.AddDevice(auth.PairedDevice{
				DeviceID:   "dev-hub-events",
				DeviceName: "TestClient",
				Platform:   "web",
				TokenHash:  auth.HashToken(testTok),
				CreatedAt:  time.Now(),
			}); err != nil {
				t.Fatalf("AddDevice: %v", err)
			}

			pm := auth.NewPairingManager()
			authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
			t.Cleanup(authHandler.Close)

			notif := notifier.NewNotifier(config.NotificationConfig{Enabled: false})
			hubOpts := hub.Options{
				HubID:            "hub-events-wiring-" + tc.name,
				HubName:          "TestHub",
				LocalDualMode:    tc.localDualMode,
				DataDir:          dataDir,
				DisableDiscovery: true,
				Proxy:            p,
				Inspector:        insp,
				Notifier:         notif,
				VirtualNodes:     virtualNodes,
			}
			if !tc.localDualMode {
				hubOpts.Secret = "test-hub-secret"
			}
			hubMgr, err := hub.NewHub(hubOpts)
			if err != nil {
				t.Fatalf("hub.NewHub: %v", err)
			}
			t.Cleanup(hubMgr.Stop)

			baseEpoch := cockpit.CurrentAccountEpoch()
			t.Cleanup(wireHubEventSinks(hubMgr, p))

			if tc.localDualMode {
				ctx, cancel := context.WithCancel(context.Background())
				t.Cleanup(cancel)
				hubMgr.Start(ctx)
			}

			policy := auth.AuthPolicy{ListenLoopback: true}
			if !tc.localDualMode {
				policy.HubTokenValidator = hubMgr.ValidateHubAuthToken
			}
			router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), policy, routerOptions{
				HubMgr:   hubMgr,
				CLIProxy: cliProxy,
				CLIInsp:  cliInsp,
			})

			srv := httptest.NewServer(router)
			t.Cleanup(srv.Close)

			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/gateway/events"
			wsHdr := http.Header{"Authorization": []string{"Bearer " + testTok}}
			conn, _, err := websocket.DefaultDialer.Dial(wsURL, wsHdr)
			if err != nil {
				t.Fatalf("dial /gateway/events: %v", err)
			}
			t.Cleanup(func() { _ = conn.Close() })

			// 1. Hello frame carries initial persisted/live watermarks.
			hello := readTestEventsFrameOfType(t, conn, "hello")
			if hello.OrderRev != uint64(wantOrderRev) ||
				hello.UIPrefsRev != uint64(wantUIUpdatedAtMs) ||
				hello.DraftsRev != wantDraftsGlobalRev ||
				hello.AccountEpoch != baseEpoch {
				t.Fatalf("unexpected hello watermarks: got=%+v want orderRev=%d uiPrefsRev=%d draftsRev=%d accountEpoch=%d",
					hello, wantOrderRev, wantUIUpdatedAtMs, wantDraftsGlobalRev, baseEpoch)
			}

			// 2. Local POST /gateway/conversation-order fans out conversation_order_changed with incremented orderRev.
			ordReq, err := http.NewRequest(http.MethodPost, srv.URL+"/gateway/conversation-order", bytes.NewReader([]byte(`{"orderMode":"creation"}`)))
			if err != nil {
				t.Fatalf("NewRequest(conversation-order): %v", err)
			}
			ordReq.Header.Set("Authorization", "Bearer "+testTok)
			ordReq.Header.Set("Content-Type", "application/json")
			ordResp, err := http.DefaultClient.Do(ordReq)
			if err != nil {
				t.Fatalf("POST /gateway/conversation-order: %v", err)
			}
			var ordStatus proxy.ConversationOrderStatusResponse
			if err := json.NewDecoder(ordResp.Body).Decode(&ordStatus); err != nil {
				_ = ordResp.Body.Close()
				t.Fatalf("decode conversation-order response: %v", err)
			}
			_ = ordResp.Body.Close()
			if ordResp.StatusCode != http.StatusOK || ordStatus.Rev != wantOrderRev+1 {
				t.Fatalf("unexpected POST /gateway/conversation-order result: status=%d resp=%+v", ordResp.StatusCode, ordStatus)
			}
			ordFrame := readTestEventsFrameOfType(t, conn, "conversation_order_changed")
			if ordFrame.OrderRev != uint64(wantOrderRev)+1 || ordFrame.TS != ordStatus.UpdatedAtMs {
				t.Fatalf("unexpected conversation_order_changed frame: got=%+v want orderRev=%d ts=%d",
					ordFrame, wantOrderRev+1, ordStatus.UpdatedAtMs)
			}

			// 3. Local POST /gateway/ui-preferences fans out ui_preferences_changed over Hub /gateway/events.
			req, err := http.NewRequest(http.MethodPost, srv.URL+"/gateway/ui-preferences", bytes.NewReader([]byte(`{"showToolDetails":false}`)))
			if err != nil {
				t.Fatalf("NewRequest: %v", err)
			}
			req.Header.Set("Authorization", "Bearer "+testTok)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("POST /gateway/ui-preferences: %v", err)
			}
			var updated proxy.UIPreferences
			if err := json.NewDecoder(resp.Body).Decode(&updated); err != nil {
				_ = resp.Body.Close()
				t.Fatalf("decode ui prefs response: %v", err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK || updated.ShowToolDetails || updated.UpdatedAtMs <= wantUIUpdatedAtMs {
				t.Fatalf("unexpected POST /gateway/ui-preferences result: status=%d prefs=%+v", resp.StatusCode, updated)
			}

			uiFrame := readTestEventsFrameOfType(t, conn, "ui_preferences_changed")
			if uiFrame.TS != updated.UpdatedAtMs || uiFrame.UIPrefsRev != uint64(wantUIUpdatedAtMs)+1 {
				t.Fatalf("unexpected ui_preferences_changed frame: got=%+v want ts=%d uiPrefsRev=%d",
					uiFrame, updated.UpdatedAtMs, uint64(wantUIUpdatedAtMs)+1)
			}

			// 3. Account switch fans out account_switched with the exact bumped epoch (no double-bump).
			newEpoch := p.InvalidateAllAccountCaches("alice@example.com", "external_switch")
			if newEpoch <= baseEpoch {
				t.Fatalf("expected InvalidateAllAccountCaches to bump epoch > %d, got %d", baseEpoch, newEpoch)
			}
			accFrame := readTestEventsFrameOfType(t, conn, "account_switched")
			if accFrame.AccountEpoch != newEpoch ||
				accFrame.Account == nil ||
				accFrame.Account.Email != "alice@example.com" ||
				accFrame.Account.Epoch != newEpoch ||
				accFrame.Account.Reason != "external_switch" {
				t.Fatalf("unexpected account_switched frame: got=%+v want epoch=%d", accFrame, newEpoch)
			}

			// 4. Quota refresh fans out quota_changed without spuriously bumping accountEpoch.
			p.BroadcastQuotaChanged("alice@example.com", newEpoch, "manual_refresh")
			quotaFrame := readTestEventsFrameOfType(t, conn, "quota_changed")
			if quotaFrame.AccountEpoch != newEpoch ||
				quotaFrame.Account == nil ||
				quotaFrame.Account.Email != "alice@example.com" ||
				quotaFrame.Account.Epoch != newEpoch ||
				quotaFrame.Account.Reason != "manual_refresh" {
				t.Fatalf("unexpected quota_changed frame: got=%+v want epoch=%d", quotaFrame, newEpoch)
			}

			// 5. No duplicate broadcasts.
			assertNoExtraTargetEventFrame(t, conn)
		})
	}
}

func TestWireHubEventSinks_StandaloneAndNilSafety(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	testutil.SetHome(t, tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	proxy.ResetUIPreferencesCache()
	t.Cleanup(proxy.ResetUIPreferencesCache)

	insp := noopInspector{}
	p := proxy.NewProxy(insp)
	t.Cleanup(p.Shutdown)

	// Nil combinations must be safe no-ops.
	wireHubEventSinks(nil, nil)()
	wireHubEventSinks(nil, p)()

	hubMgr, err := hub.NewHub(hub.Options{
		HubID:            "hub-nil-proxy-test",
		HubName:          "NilProxyHub",
		Headless:         true,
		DataDir:          config.GetDataDir(),
		DisableDiscovery: true,
	})
	if err != nil {
		t.Fatalf("hub.NewHub: %v", err)
	}
	t.Cleanup(hubMgr.Stop)
	detachNilProxy := wireHubEventSinks(hubMgr, nil)
	detachNilProxy()

	// Wire and then detach: after detach, Hub must stop receiving events from Proxy.
	detach := wireHubEventSinks(hubMgr, p)
	detach()

	// Single-node Proxy events continue working normally after Hub sinks are detached.
	srv := httptest.NewServer(http.HandlerFunc(p.HandleEvents))
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial standalone /gateway/events: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	_ = readTestEventsFrameOfType(t, conn, "hello")

	wantShow := false
	if _, changed, err := p.ApplyUIPreferencesPatch(proxy.UIPreferencesPatch{ShowToolDetails: &wantShow}); err != nil || !changed {
		t.Fatalf("ApplyUIPreferencesPatch: changed=%v err=%v", changed, err)
	}
	uiFrame := readTestEventsFrameOfType(t, conn, "ui_preferences_changed")
	if uiFrame.UIPrefsRev == 0 {
		t.Fatalf("expected non-zero uiPrefsRev on standalone proxy, got %+v", uiFrame)
	}

	ep := cockpit.BumpAccountEpoch()
	p.BroadcastAccountSwitched("solo@example.com", ep, "manual_switch")
	accFrame := readTestEventsFrameOfType(t, conn, "account_switched")
	if accFrame.Account == nil || accFrame.Account.Email != "solo@example.com" || accFrame.Account.Epoch != ep {
		t.Fatalf("unexpected standalone account_switched frame: %+v", accFrame)
	}

	p.BroadcastQuotaChanged("solo@example.com", ep, "manual_refresh")
	quotaFrame := readTestEventsFrameOfType(t, conn, "quota_changed")
	if quotaFrame.Account == nil || quotaFrame.Account.Reason != "manual_refresh" || quotaFrame.Account.Epoch != ep {
		t.Fatalf("unexpected standalone quota_changed frame: %+v", quotaFrame)
	}

	// Detached Hub must still have its initial watermarks without receiving the standalone broadcasts above.
	authStore, err := auth.NewAuthStore(filepath.Join(config.GetDataDir(), "detach_devices.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)
	const detachTok = "tok-detach-check"
	if err := authStore.AddDevice(auth.PairedDevice{
		DeviceID:   "dev-detach",
		DeviceName: "DetachClient",
		Platform:   "web",
		TokenHash:  auth.HashToken(detachTok),
		CreatedAt:  time.Now(),
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}
	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)
	hubRouter := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{
		ListenLoopback:    true,
		HubTokenValidator: hubMgr.ValidateHubAuthToken,
	}, routerOptions{HubMgr: hubMgr})
	hubAuthSrv := httptest.NewServer(hubRouter)
	t.Cleanup(hubAuthSrv.Close)
	hConn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(hubAuthSrv.URL, "http")+"/gateway/events", http.Header{
		"Authorization": []string{"Bearer " + detachTok},
	})
	if err != nil {
		t.Fatalf("dial detached hub /gateway/events: %v", err)
	}
	t.Cleanup(func() { _ = hConn.Close() })
	hubHello := readTestEventsFrameOfType(t, hConn, "hello")
	if hubHello.AccountEpoch >= ep || hubHello.UIPrefsRev != 0 {
		t.Fatalf("detached hub unexpectedly received standalone events: %+v (standalone ep=%d)", hubHello, ep)
	}
}
