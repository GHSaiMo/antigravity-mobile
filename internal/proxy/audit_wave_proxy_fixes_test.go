package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"antigravity-mobile/internal/auth"
)

func TestGuestShare_FailClosedElevatedPermissionOnPatchAndRenew(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	var failAnnotation atomic.Bool
	failAnnotation.Store(true)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
			if failAnnotation.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"message":"upstream annotation failure"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()

	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  upstream.Client(),
		mediumClient: upstream.Client(),
		streamClient: upstream.Client(),
		wsConns:      map[*websocket.Conn]struct{}{},
		activePort:   port,
		activeToken:  "csrf-test",
	}
	defer p.Shutdown()

	st := auth.NewGuestShareStore()
	defer st.Close()
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return now })
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	const cid = "cas-failclosed-1"
	sh, _, _, _, err := st.Create(auth.CreateGuestShareParams{
		CascadeID:      cid,
		FromStepIndex:  0,
		FromTurnNumber: 1,
		TTL:            time.Hour,
		PermissionMode: "strict",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { ClearManagedQueueStateForCascade(cid) })

	// Switch to readonly, then elevate conversation permission to Auto.
	if _, err := st.SetMode(sh.ShareID, auth.GuestShareModeReadOnly); err != nil {
		t.Fatalf("SetMode readonly: %v", err)
	}
	ObserveUpstreamCascadePermissionPreset(cid, "AGENT_PERMISSION_PRESET_SMART_AUTO")
	p.SyncGuestSharePermissionForCascade(context.Background(), cid, "auto")

	// 1. PATCH readonly -> collaborate with fallback_to_strict=true MUST fail closed when
	//    UpdateConversationAnnotations fails (never grant collaborate while still auto).
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/v1/shares/"+sh.ShareID,
		bytes.NewBufferString(`{"mode":"collaborate","fallback_to_strict":true}`))
	patchRec := httptest.NewRecorder()
	p.HandleShareByID(patchRec, patchReq)
	if patchRec.Code != http.StatusBadGateway {
		t.Fatalf("PATCH fallback_to_strict with failing upstream = %d (%s), want 502", patchRec.Code, patchRec.Body.String())
	}
	cur, ok := st.GetByID(sh.ShareID)
	if !ok || cur.Mode != auth.GuestShareModeReadOnly {
		t.Fatalf("share mode must remain readonly on strict fallback failure, got %+v", cur)
	}

	// 2. Expire the elevated share, then POST /renew MUST fail closed when resetting to strict fails.
	now = now.Add(65 * time.Minute)
	st.Sweep(now)
	renewReq := httptest.NewRequest(http.MethodPost, "/api/v1/shares/"+sh.ShareID+"/renew", bytes.NewBufferString(`{}`))
	renewRec := httptest.NewRecorder()
	p.HandleShareByID(renewRec, renewReq)
	if renewRec.Code != http.StatusBadGateway {
		t.Fatalf("POST /renew with failing strict reset = %d (%s), want 502", renewRec.Code, renewRec.Body.String())
	}
	cur, ok = st.GetByID(sh.ShareID)
	if !ok || cur.Status != auth.GuestShareStatusExpired {
		t.Fatalf("share must remain expired when strict reset fails on renew, got %+v", cur)
	}

	// 3. Once upstream recovers, POST /renew and PATCH fallback_to_strict succeed cleanly.
	failAnnotation.Store(false)
	renewOKRec := httptest.NewRecorder()
	p.HandleShareByID(renewOKRec, httptest.NewRequest(http.MethodPost, "/api/v1/shares/"+sh.ShareID+"/renew", bytes.NewBufferString(`{}`)))
	if renewOKRec.Code != http.StatusOK {
		t.Fatalf("POST /renew after upstream recovery = %d (%s), want 200", renewOKRec.Code, renewOKRec.Body.String())
	}
	var renewed map[string]any
	_ = json.Unmarshal(renewOKRec.Body.Bytes(), &renewed)
	if renewed["status"] != auth.GuestShareStatusActive || renewed["permission_mode"] != "strict" || renewed["reset_to_strict"] != true {
		t.Fatalf("unexpected renewed payload: %+v", renewed)
	}
}

func TestGuestShare_ReplaceShareClearsOldGuestQueueItems(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	p := &Proxy{}
	st := auth.NewGuestShareStore()
	defer st.Close()
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	const cid = "cas-replace-queue-1"
	t.Cleanup(func() { ClearManagedQueueStateForCascade(cid) })

	createShare := func() string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/shares",
			bytes.NewBufferString(`{"cascade_id":"`+cid+`","from_step_index":0,"ttl_seconds":3600}`))
		rec := httptest.NewRecorder()
		p.HandleShares(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /api/v1/shares status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		id, _ := out["share_id"].(string)
		return id
	}

	share1 := createShare()
	p.EnqueueManagedQueueItem(cid, "host-msg-keep", "", map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "host"}}})
	p.EnqueueManagedQueueItem(cid, guestQueueClientMsgPrefix+share1+":old1", "", map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "old guest 1"}}})
	p.EnqueueManagedQueueItem(cid, guestQueueClientMsgPrefix+share1+":old2", "", map[string]interface{}{"items": []interface{}{map[string]interface{}{"text": "old guest 2"}}})

	if got := p.CountGuestManagedQueueItems(cid); got != 2 {
		t.Fatalf("pre-replace guest queue count = %d, want 2", got)
	}

	// Creating a replacement share for the same cascade must purge the replaced guest's queued messages
	// while keeping the host's own queued message untouched.
	share2 := createShare()
	if share2 == "" || share2 == share1 {
		t.Fatalf("expected distinct replacement share id, got %q", share2)
	}
	if got := p.CountGuestManagedQueueItems(cid); got != 0 {
		t.Fatalf("post-replace guest queue count = %d, want 0", got)
	}
	rem := p.GetManagedQueuedMessages(cid)
	if len(rem) != 1 || rem[0].ClientMessageID != "host-msg-keep" {
		t.Fatalf("expected host item preserved after share replacement, got %+v", rem)
	}
}

func TestGuestShare_AtomicQueueCapUnderConcurrency(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	const cid = "cas-guest-race-cap-1"
	t.Cleanup(func() {
		ClearManagedQueueStateForCascade(cid)
		ClearTrajectoryCache(cid)
	})

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectory": map[string]any{
					"cascadeId": cid,
					"steps":     []any{},
				},
			})
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  upstream.Client(),
		mediumClient: upstream.Client(),
		streamClient: upstream.Client(),
		wsConns:      map[*websocket.Conn]struct{}{},
		queueStopCh:  make(chan struct{}),
		activePort:   port,
		activeToken:  "tok",
	}
	defer p.Shutdown()

	st := auth.NewGuestShareStore()
	defer st.Close()
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	sh, _, _, _, err := st.Create(auth.CreateGuestShareParams{
		CascadeID:     cid,
		FromStepIndex: 0,
		TTL:           time.Hour,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	const workers = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	var accepted atomic.Int32
	var rejected atomic.Int32

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			body := fmt.Sprintf(`{"text":"concurrent guest message %d"}`, idx)
			req := httptest.NewRequest(http.MethodPost, "/gateway/guest/message", strings.NewReader(body))
			req = req.WithContext(context.WithValue(req.Context(), auth.GuestShareContextKey, sh))
			rec := httptest.NewRecorder()
			p.HandleGuestMessage(rec, req)
			switch rec.Code {
			case http.StatusAccepted:
				accepted.Add(1)
			case http.StatusTooManyRequests:
				rejected.Add(1)
			default:
				t.Errorf("worker %d unexpected status=%d body=%s", idx, rec.Code, rec.Body.String())
			}
		}(i)
	}
	close(start)
	wg.Wait()

	queued := p.CountGuestManagedQueueItems(cid)
	if queued != auth.GuestShareMaxQueueItems {
		t.Fatalf("queued guest items = %d, want exact cap %d (accepted=%d rejected=%d)",
			queued, auth.GuestShareMaxQueueItems, accepted.Load(), rejected.Load())
	}
	if int(accepted.Load()) != auth.GuestShareMaxQueueItems {
		t.Fatalf("accepted = %d, want %d", accepted.Load(), auth.GuestShareMaxQueueItems)
	}
	if int(rejected.Load()) != workers-auth.GuestShareMaxQueueItems {
		t.Fatalf("rejected = %d, want %d", rejected.Load(), workers-auth.GuestShareMaxQueueItems)
	}
}

func TestGuestShare_StreamErrorInitRedactsDesktopModelAndTracksGuestDevice(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	oldLinger := agentStateStreamLinger.Swap(0)
	defer func() { agentStateStreamLinger.Store(oldLinger) }()

	// Seed desktop selected model so snap.desktopModel is non-empty on first-fetch error.
	agyDir := filepath.Join(tmpHome, ".gemini", "antigravity")
	if err := os.MkdirAll(agyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agyDir, "antigravity_state.pbtxt"),
		[]byte(`last_selected_agent_model: "MODEL_PLACEHOLDER_M26"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	const cid = "cas-guest-err-init-1"
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"upstream down"}`))
	}))
	defer upstream.Close()

	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  upstream.Client(),
		mediumClient: upstream.Client(),
		streamClient: upstream.Client(),
		wsConns:      map[*websocket.Conn]struct{}{},
		wsConnDevices: map[*websocket.Conn]string{},
		activePort:   port,
	}
	defer p.Shutdown()

	st := auth.NewGuestShareStore()
	defer st.Close()
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	sh, _, _, _, err := st.Create(auth.CreateGuestShareParams{
		CascadeID:     cid,
		FromStepIndex: 0,
		TTL:           time.Hour,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Verify ApplyGuestShareToStreamPayload scrubs host queue mode internals.
	pl := &StreamUpdatePayload{
		CascadeID:           cid,
		QueueMode:           QueueModeMerge,
		ManagedQueueEnabled: true,
		DeliveryStrategy:    "WHEN_IDLE",
	}
	ApplyGuestShareToStreamPayload(pl, sh)
	if pl.QueueMode != "" || pl.ManagedQueueEnabled || pl.DeliveryStrategy != "" {
		t.Fatalf("expected host queue policy scrubbed for guest, got mode=%q enabled=%v strategy=%q",
			pl.QueueMode, pl.ManagedQueueEnabled, pl.DeliveryStrategy)
	}

	// Connect guest stream WITHOUT setting deviceIDResolver to verify GuestDeviceID fallback tracking.
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(context.WithValue(r.Context(), auth.GuestShareContextKey, sh))
		p.HandleCascadeStream(w, r)
	}))
	defer gw.Close()
	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "?cascadeId=" + cid + "&format=messages"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial guest ws: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var initFrame StreamUpdatePayload
	if err := conn.ReadJSON(&initFrame); err != nil {
		t.Fatalf("ReadJSON error init frame: %v", err)
	}
	if initFrame.Type != "init" || initFrame.Error == "" {
		t.Fatalf("expected initial error init frame, got %+v", initFrame)
	}
	if initFrame.DesktopActiveModel != "" || initFrame.DesktopActiveModelName != "" {
		t.Fatalf("guest error init frame leaked host desktop model: model=%q name=%q",
			initFrame.DesktopActiveModel, initFrame.DesktopActiveModelName)
	}

	// Revoking/disconnecting GuestDeviceID must immediately close the guest WS.
	p.DisconnectDevice(sh.GuestDeviceID)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, readErr := conn.ReadMessage(); readErr == nil {
		t.Fatal("expected guest WebSocket to close immediately after DisconnectDevice(sh.GuestDeviceID)")
	}
}

func TestLoopbackProxies_StripAuthAndSmugglingHeaders(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	ResetDevPreviewRememberedPortsCache()
	t.Cleanup(ResetDevPreviewRememberedPortsCache)

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	t.Setenv("MULTIGRAVITY_DEV_PREVIEW_PORTS", strconv.Itoa(port))

	var mu sync.Mutex
	var captured http.Header
	srv := &httptest.Server{
		Listener: ln,
		Config: &http.Server{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				captured = r.Header.Clone()
				mu.Unlock()
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("ok"))
			}),
		},
	}
	srv.Start()
	defer srv.Close()

	// Mock upstream LS returning two sidecars pointing to our local mock server:
	// one with an upstream ?token= and one without.
	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sidecars": []map[string]any{
					{"id": "with-tok", "baseUrl": fmt.Sprintf("http://127.0.0.1:%d/?token=authoritative-sidecar-tok", port)},
					{"id": "no-tok", "baseUrl": fmt.Sprintf("http://127.0.0.1:%d/", port)},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer lsSrv.Close()
	_, lsPortStr, _ := net.SplitHostPort(lsSrv.Listener.Addr().String())
	lsPort, _ := strconv.Atoi(lsPortStr)

	p := &Proxy{
		shortClient:  lsSrv.Client(),
		mediumClient: lsSrv.Client(),
		activePort:   lsPort,
		activeToken:  "ls-csrf",
	}

	injectPoisonHeaders := func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer gw-secret")
		req.Header.Set("Proxy-Authorization", "Basic secret")
		req.Header.Set("X-Device-Token", "dev-secret-token")
		req.Header.Set("X-Auth-Token", "auth-secret")
		req.Header.Set("X-Admin-Token", "admin-secret")
		req.Header.Set("X-Sidecar-Token", "client-spoofed-sidecar-token")
		req.Header.Set("X-Codeium-Csrf-Token", "ls-csrf-leak")
		req.Header.Set("X-Mgy-Custom", "internal")
		req.Header.Set("X-Antigravity-Secret", "internal")
		req.Header.Set("X-Gateway-Id", "gw-1")
		req.Header.Set("X-Relay-Node", "relay-1")
		req.Header.Set("X-Hub-Token", "hub-1")
		req.Header.Set("Forwarded", "host=evil.example;proto=https")
		req.Header.Set("X-Forwarded-For", "198.51.100.42")
		req.Header.Set("X-Forwarded-Host", "evil.example")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Port", "443")
		req.Header.Set("X-Real-IP", "198.51.100.42")
		req.Header.Set("True-Client-IP", "198.51.100.42")
		req.Header.Set("CDN-Loop", "cloudflare")
		req.Header.Set("X-Original-URL", "/admin")
		req.Header.Set("X-Rewrite-URL", "/admin")
		req.Header.Set("CF-Connecting-IP", "198.51.100.42")
		req.Header.Set("Cookie", "agy_dt=s1; mgy_lang=en; __mgy_loopback_sid=s2; csrftoken=s3; app_cookie=keep")
	}

	mustBeStripped := []string{
		"Authorization", "Proxy-Authorization", "X-Device-Token", "X-Auth-Token", "X-Admin-Token",
		"X-Codeium-Csrf-Token", "X-Mgy-Custom", "X-Antigravity-Secret", "X-Gateway-Id",
		"X-Relay-Node", "X-Hub-Token", "Forwarded", "X-Forwarded-For", "X-Forwarded-Host",
		"X-Forwarded-Proto", "X-Forwarded-Port", "X-Real-IP", "True-Client-IP", "CDN-Loop",
		"X-Original-URL", "X-Rewrite-URL", "CF-Connecting-IP",
	}

	checkCaptured := func(label, wantSidecarToken string) {
		t.Helper()
		mu.Lock()
		hdrs := captured
		mu.Unlock()
		for _, h := range mustBeStripped {
			if got := hdrs.Get(h); got != "" {
				t.Errorf("%s: header %q leaked to loopback upstream: %q", label, h, got)
			}
		}
		if got := hdrs.Get("X-Sidecar-Token"); got != wantSidecarToken {
			t.Errorf("%s: X-Sidecar-Token = %q, want %q", label, got, wantSidecarToken)
		}
		if gotCookie := hdrs.Get("Cookie"); strings.Contains(gotCookie, "agy_dt") ||
			strings.Contains(gotCookie, "mgy_lang") ||
			strings.Contains(gotCookie, "__mgy_loopback_sid") ||
			strings.Contains(gotCookie, "csrftoken") ||
			!strings.Contains(gotCookie, "app_cookie=keep") {
			t.Errorf("%s: unexpected Cookie forwarded: %q", label, gotCookie)
		}
	}

	// 1. Dev Preview proxy
	devReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/gateway/dev-preview/%d/ping", port), nil)
	injectPoisonHeaders(devReq)
	devRec := httptest.NewRecorder()
	p.HandleDevPreviewProxy(devRec, devReq)
	if devRec.Code != http.StatusOK {
		t.Fatalf("dev-preview status=%d body=%s", devRec.Code, devRec.Body.String())
	}
	checkCaptured("dev-preview", "")

	// 2. Sidecar UI with no upstream token: client-supplied X-Sidecar-Token MUST be stripped.
	scNoTokReq := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/no-tok/ping", nil)
	injectPoisonHeaders(scNoTokReq)
	scNoTokRec := httptest.NewRecorder()
	p.HandleSidecarUI(scNoTokRec, scNoTokReq)
	if scNoTokRec.Code != http.StatusOK {
		t.Fatalf("sidecar no-tok status=%d body=%s", scNoTokRec.Code, scNoTokRec.Body.String())
	}
	checkCaptured("sidecar-no-tok", "")

	// 3. Sidecar UI with authoritative upstream token: client spoof replaced by authoritative token.
	scTokReq := httptest.NewRequest(http.MethodGet, "/gateway/sidecar-ui/with-tok/ping", nil)
	injectPoisonHeaders(scTokReq)
	scTokRec := httptest.NewRecorder()
	p.HandleSidecarUI(scTokRec, scTokReq)
	if scTokRec.Code != http.StatusOK {
		t.Fatalf("sidecar with-tok status=%d body=%s", scTokRec.Code, scTokRec.Body.String())
	}
	checkCaptured("sidecar-with-tok", "authoritative-sidecar-tok")
}

func TestHandleSidecarUI_PortRedirectBlocksTraversal(t *testing.T) {
	lsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetSidecars") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"sidecars":[{"id":"demo-sc","baseUrl":"http://127.0.0.1:41234/"}]}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer lsSrv.Close()
	_, lsPortStr, _ := net.SplitHostPort(lsSrv.Listener.Addr().String())
	lsPort, _ := strconv.Atoi(lsPortStr)

	p := &Proxy{
		shortClient:  lsSrv.Client(),
		mediumClient: lsSrv.Client(),
		activePort:   lsPort,
	}

	traversalURLs := []string{
		"/gateway/sidecar-ui/_port/41234/../../gateway/status",
		"/gateway/sidecar-ui/_port/41234/sub/../../../gateway/status",
		"/gateway/sidecar-ui/_port/41234/%2e%2e/gateway/status",
		"/gateway/sidecar-ui/_port/41234/%2E%2E/gateway/status",
		"/gateway/sidecar-ui/_port/41234/a%5cb",
	}
	for _, rawURL := range traversalURLs {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+rawURL, nil)
		rec := httptest.NewRecorder()
		p.HandleSidecarUI(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("HandleSidecarUI(%q) status=%d loc=%q, want 400", rawURL, rec.Code, rec.Header().Get("Location"))
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("HandleSidecarUI(%q) must not emit Location header, got %q", rawURL, loc)
		}
	}
}

func TestValidateBrowserNavigateURL_BlocksDevPreviewDangerousPorts(t *testing.T) {
	p := &Proxy{}
	blocked := []string{
		"http://127.0.0.1:9222/json/list",
		"http://localhost:9229/",
		"http://127.0.0.1:2375/containers/json",
		"https://127.0.0.1:2376/version",
		"http://[::1]:6379/",
		"http://127.0.0.1:11434/api/tags",
		"http://127.0.0.1:7890/",
		"http://127.0.0.1:5432/",
	}
	for _, u := range blocked {
		if _, err := p.validateBrowserNavigateURL(u, nil); err == nil {
			t.Errorf("expected dangerous loopback URL %q to be rejected", u)
		}
		var nilProxy *Proxy
		if _, err := nilProxy.validateBrowserNavigateURL(u, nil); err == nil {
			t.Errorf("expected dangerous loopback URL %q to be rejected even on nil Proxy", u)
		}
	}
	for _, good := range []string{"http://localhost:5173/", "http://127.0.0.1:3000/app", "https://example.com/"} {
		if _, err := p.validateBrowserNavigateURL(good, nil); err != nil {
			t.Errorf("expected legitimate URL %q to be allowed, got err=%v", good, err)
		}
	}

	// NAT64 (RFC 6052 / RFC 8215) & SIIT (RFC 2765) IPv4-embedded metadata/loopback addresses must be blocked
	// across both AI Assist / dialer guard and browser navigation, while public IPv4 over NAT64 stays allowed.
	for _, natBad := range []string{
		"http://[64:ff9b::169.254.169.254]/latest/meta-data/",
		"http://[64:ff9b::100.100.100.200]/latest/meta-data/",
		"http://[64:ff9b::192.0.0.192]/opc/v2/instance/",
		"http://[64:ff9b::127.0.0.1]:9222/",
		"http://[64:ff9b:1::169.254.169.254]/",
		"http://[::ffff:0:169.254.169.254]/",
		"http://[::ffff:0:127.0.0.1]:8080/",
	} {
		if _, err := p.validateBrowserNavigateURL(natBad, nil); err == nil {
			t.Errorf("expected NAT64/SIIT blocked URL %q to be rejected", natBad)
		}
	}
	if ip, ok := parseAIAssistIP("64:ff9b::104.18.7.192"); !ok || isBlockedAIAssistIP(ip) {
		t.Fatalf("expected public IPv4 over NAT64 (64:ff9b::104.18.7.192) to remain allowed")
	}
}

func TestReactiveSummaryHub_RemoteControlBurstCommitNoDataRace(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	t.Setenv("MGY_INCLUDE_REMOTE_CONTROL", "1")

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries") {
			flusher, _ := w.(http.Flusher)
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			updates := make(map[string]any, 20)
			for i := 0; i < 20; i++ {
				updates[fmt.Sprintf("rc-race-%d", i)] = map[string]any{
					"summary": fmt.Sprintf("Peer %d", i),
					"status":  "CASCADE_RUN_STATUS_IDLE",
					"trajectoryMetadata": map[string]any{
						"environmentId": fmt.Sprintf("env-peer-%04d", i),
					},
				}
			}
			frameBytes, _ := json.Marshal(map[string]any{"updates": updates})
			_, _ = w.Write(encodeConnectEnvelope(frameBytes))
			if flusher != nil {
				flusher.Flush()
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: srv.Client(),
		wsConns:      map[*websocket.Conn]struct{}{},
		activePort:   port,
		activeToken:  "tok",
	}
	defer p.Shutdown()

	hub := &p.summariesHub
	hub.mu.Lock()
	hub.port = port
	hub.runGen = 1
	hub.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Concurrently mutate entriesByBackend[backendTypeRemoteControl] while the remote-control
	// burst commits and logs its schema sample. Under -race, sharing staging unsafely panics/races.
	stopMut := make(chan struct{})
	var mutWG sync.WaitGroup
	mutWG.Add(1)
	go func() {
		defer mutWG.Done()
		for i := 0; ; i++ {
			select {
			case <-stopMut:
				return
			default:
			}
			id := fmt.Sprintf("rc-race-%d", i%20)
			hub.PatchEntryTitle(port, id, fmt.Sprintf("Renamed %d", i))
			hub.DeleteEntry(fmt.Sprintf("rc-ephemeral-%d", i%5))
		}
	}()

	frames, _ := hub.streamRemoteSummariesOnce(ctx, p, port, "tok", 1, backendTypeRemoteControl)
	close(stopMut)
	mutWG.Wait()

	if frames == 0 {
		t.Fatal("expected at least 1 remote-control summary frame")
	}
}

func TestStreamDeltaAndFingerprint_DetectsExtendedMessageAndStepFields(t *testing.T) {
	// 1. CascadeMessageItem extended fields (Quotes, ErrorKind, IsOverflow, Workflow.Error)
	var dm streamDeltaState
	m0 := CascadeMessageItem{
		ID:       "m1",
		Type:     "user",
		Text:     "hello",
		Workflow: &WorkflowItem{Status: "running", Phases: []WorkflowPhaseItem{{Name: "p1", Status: "running"}}},
	}
	initMsg := StreamUpdatePayload{Type: "init", Messages: []CascadeMessageItem{m0}}
	dm.apply(&initMsg)

	// Quotes added
	m1 := m0
	m1.Quotes = []QuotedTextItem{{Content: "selected snippet", Label: "main.go"}}
	u1 := StreamUpdatePayload{Type: "update", Messages: []CascadeMessageItem{m1}}
	dm.apply(&u1)
	if len(u1.Messages) != 1 || len(u1.Messages[0].Quotes) != 1 {
		t.Fatalf("delta missed Quotes update: %+v", u1.Messages)
	}

	// ErrorKind + IsOverflow added
	m2 := m1
	m2.ErrorKind = "context_overflow"
	m2.IsOverflow = true
	u2 := StreamUpdatePayload{Type: "update", Messages: []CascadeMessageItem{m2}}
	dm.apply(&u2)
	if len(u2.Messages) != 1 || u2.Messages[0].ErrorKind != "context_overflow" || !u2.Messages[0].IsOverflow {
		t.Fatalf("delta missed ErrorKind/IsOverflow update: %+v", u2.Messages)
	}

	// Workflow.Error + phase Duration updated
	m3 := m2
	m3.Workflow = &WorkflowItem{
		Status: "running",
		Error:  "step failed",
		Phases: []WorkflowPhaseItem{{Name: "p1", Status: "running", Duration: "1.2s"}},
	}
	u3 := StreamUpdatePayload{Type: "update", Messages: []CascadeMessageItem{m3}}
	dm.apply(&u3)
	if len(u3.Messages) != 1 || u3.Messages[0].Workflow.Error != "step failed" {
		t.Fatalf("delta missed Workflow.Error/Phase.Duration update: %+v", u3.Messages)
	}

	// 2. TrajectoryStep extended fields (McpTool, TaskBoundary, Checkpoint, CompletedInteractions)
	var ds streamDeltaState
	sBase := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_MCP_TOOL",
		Status: "CORTEX_STEP_STATUS_DONE",
	}
	initStep := StreamUpdatePayload{Type: "init", Steps: []TrajectoryStep{sBase}}
	fp0 := initStep.Fingerprint()
	ds.apply(&initStep)

	sMCP := sBase
	sMCP.McpTool = &struct {
		ServerName    string `json:"serverName,omitempty"`
		ToolName      string `json:"toolName,omitempty"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
		ToolCall      *struct {
			ID            string `json:"id,omitempty"`
			Name          string `json:"name,omitempty"`
			ArgumentsJson string `json:"argumentsJson,omitempty"`
		} `json:"toolCall,omitempty"`
		ResultString string `json:"resultString,omitempty"`
		AppView      *struct {
			ResourceURI        string `json:"resourceUri,omitempty"`
			CallToolResultJSON string `json:"callToolResultJson,omitempty"`
		} `json:"appView,omitempty"`
	}{
		ServerName:   "chart-server",
		ToolName:     "render_chart",
		ResultString: `{"ok":true}`,
		AppView: &struct {
			ResourceURI        string `json:"resourceUri,omitempty"`
			CallToolResultJSON string `json:"callToolResultJson,omitempty"`
		}{
			ResourceURI:        "ui://chart/1",
			CallToolResultJSON: `{"points":[1,2,3]}`,
		},
	}
	uStep1 := StreamUpdatePayload{Type: "update", Steps: []TrajectoryStep{sMCP}}
	fp1 := uStep1.Fingerprint()
	if fp1 == fp0 {
		t.Fatal("Fingerprint() missed McpTool.AppView update")
	}
	ds.apply(&uStep1)
	if uStep1.StepsFrom == nil || *uStep1.StepsFrom != 0 || len(uStep1.Steps) != 1 {
		t.Fatalf("delta missed McpTool update: from=%v len=%d", uStep1.StepsFrom, len(uStep1.Steps))
	}

	// TaskBoundary update
	sTB := sMCP
	sTB.TaskBoundary = &struct {
		TaskName    string `json:"taskName"`
		TaskStatus  string `json:"taskStatus"`
		TaskSummary string `json:"taskSummary"`
		Mode        string `json:"mode"`
	}{TaskName: "Audit", TaskStatus: "Running", TaskSummary: "Checking proxy", Mode: "EXECUTION"}
	uStep2 := StreamUpdatePayload{Type: "update", Steps: []TrajectoryStep{sTB}}
	fp2 := uStep2.Fingerprint()
	if fp2 == fp1 {
		t.Fatal("Fingerprint() missed TaskBoundary update")
	}
	ds.apply(&uStep2)
	if uStep2.StepsFrom == nil || *uStep2.StepsFrom != 0 || len(uStep2.Steps) != 1 {
		t.Fatalf("delta missed TaskBoundary update: from=%v len=%d", uStep2.StepsFrom, len(uStep2.Steps))
	}

	// Checkpoint summary update
	sCP := sTB
	sCP.Checkpoint = &struct {
		SessionSummary           string `json:"sessionSummary,omitempty"`
		CodeChangeSummary        string `json:"codeChangeSummary,omitempty"`
		UserIntent               string `json:"userIntent,omitempty"`
		MemorySummary            string `json:"memorySummary,omitempty"`
		ModelSummarizationFailed bool   `json:"modelSummarizationFailed,omitempty"`
	}{SessionSummary: "Compacted history summary"}
	uStep3 := StreamUpdatePayload{Type: "update", Steps: []TrajectoryStep{sCP}}
	fp3 := uStep3.Fingerprint()
	if fp3 == fp2 {
		t.Fatal("Fingerprint() missed Checkpoint update")
	}
	ds.apply(&uStep3)
	if uStep3.StepsFrom == nil || *uStep3.StepsFrom != 0 || len(uStep3.Steps) != 1 {
		t.Fatalf("delta missed Checkpoint update: from=%v len=%d", uStep3.StepsFrom, len(uStep3.Steps))
	}
}

func TestSleepWithStopCh_CancelsPromptlyOnShutdown(t *testing.T) {
	stopCh := make(chan struct{})
	done := make(chan bool, 1)
	start := time.Now()
	go func() {
		done <- sleepWithStopCh(10*time.Second, stopCh)
	}()
	time.Sleep(10 * time.Millisecond)
	close(stopCh)

	select {
	case completed := <-done:
		if completed {
			t.Fatal("sleepWithStopCh returned true after stopCh closed")
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("sleepWithStopCh took too long to cancel: %v", elapsed)
		}
	case <-time.After(time.Second):
		t.Fatal("sleepWithStopCh did not unblock on stopCh close")
	}

	if !sleepWithStopCh(5*time.Millisecond, nil) {
		t.Fatal("sleepWithStopCh with nil stopCh should complete normally")
	}
}
