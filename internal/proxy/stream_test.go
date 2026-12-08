package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
	"github.com/gorilla/websocket"
)

func TestCascadeStreamWebSocket(t *testing.T) {
	insp := inspector.NewInspector(5 * time.Second)
	info := insp.Scan()
	if info == nil {
		t.Skip("Antigravity instance not available, skipping test")
	}

	p := NewProxy(insp)
	server := httptest.NewServer(http.HandlerFunc(p.ServeHTTP))
	defer server.Close()

	// 1. First get a valid cascade ID by listing trajectories
	rpcReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	rpcReq.Header.Set("Content-Type", "application/json")
	rpcRec := httptest.NewRecorder()
	p.ServeHTTP(rpcRec, rpcReq)

	if rpcRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from GetAllCascadeTrajectories, got %d", rpcRec.Code)
	}

	var allResp struct {
		TrajectorySummaries map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rpcRec.Body.Bytes(), &allResp); err != nil {
		t.Fatalf("failed to decode summaries: %v", err)
	}

	if len(allResp.TrajectorySummaries) == 0 {
		t.Skip("No active cascade trajectories found to test stream")
	}

	var targetCascadeID string
	var latestMod string
	for id, raw := range allResp.TrajectorySummaries {
		if m, ok := raw.(map[string]interface{}); ok {
			if isSummaryArchived(m) {
				continue
			}
			sc := summaryStepCount(m["stepCount"])
			if sc == 0 || sc > 100 {
				continue
			}
			mod, _ := m["lastModifiedTime"].(string)
			if targetCascadeID == "" || mod > latestMod {
				targetCascadeID = id
				latestMod = mod
			}
		} else if targetCascadeID == "" {
			targetCascadeID = id
		}
	}
	if targetCascadeID == "" {
		for id := range allResp.TrajectorySummaries {
			targetCascadeID = id
			break
		}
	}

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/gateway/cascade/stream?cascadeId=" + targetCascadeID
	t.Logf("Connecting to %s", wsURL)

	c, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial failed: %v (resp: %+v)", err, resp)
	}
	defer c.Close()

	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	msgType, data, err := c.ReadMessage()
	if err != nil {
		t.Fatalf("Failed to read initial stream message: %v", err)
	}

	if msgType != websocket.TextMessage {
		t.Errorf("expected text message, got %d", msgType)
	}

	var payload StreamUpdatePayload
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("Failed to decode stream payload: %v (data: %s)", err, string(data))
	}

	if payload.Type != "init" {
		t.Errorf("expected payload.Type init, got %s", payload.Type)
	}
	if payload.CascadeID != targetCascadeID {
		t.Errorf("expected cascadeId %s, got %s", targetCascadeID, payload.CascadeID)
	}
	t.Logf("Stream init received: steps=%d, tools=%d, status=%s", payload.TotalSteps, payload.TotalTools, payload.Status)
}

func TestSanitizeWebSocketHeaders(t *testing.T) {
	t.Run("duplicate comma-separated keys from proxy", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream", nil)
		req.Header.Set("Connection", "keep-alive, Upgrade")
		req.Header.Set("Upgrade", "websocket")
		req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==, dGhlIHNhbXBsZSBub25jZQ==")

		sanitizeWebSocketHeaders(req)

		gotKey := req.Header.Get("Sec-WebSocket-Key")
		if gotKey != "dGhlIHNhbXBsZSBub25jZQ==" {
			t.Errorf("expected single cleaned key, got: %q", gotKey)
		}
	})

	t.Run("missing Sec-WebSocket-Key synthesized", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream", nil)
		sanitizeWebSocketHeaders(req)

		gotKey := req.Header.Get("Sec-WebSocket-Key")
		if gotKey == "" {
			t.Fatal("expected synthesized Sec-WebSocket-Key, got empty")
		}
		if req.Header.Get("Connection") != "Upgrade" {
			t.Errorf("expected Connection: Upgrade, got: %s", req.Header.Get("Connection"))
		}
		if req.Header.Get("Upgrade") != "websocket" {
			t.Errorf("expected Upgrade: websocket, got: %s", req.Header.Get("Upgrade"))
		}
		if req.Header.Get("Sec-WebSocket-Version") != "13" {
			t.Errorf("expected Sec-WebSocket-Version: 13, got: %s", req.Header.Get("Sec-WebSocket-Version"))
		}
	})

	t.Run("quoted and whitespace key", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/stream", nil)
		req.Header.Set("Sec-WebSocket-Key", " \"dGhlIHNhbXBsZSBub25jZQ==\" ")

		sanitizeWebSocketHeaders(req)

		gotKey := req.Header.Get("Sec-WebSocket-Key")
		if gotKey != "dGhlIHNhbXBsZSBub25jZQ==" {
			t.Errorf("expected unquoted trimmed key, got: %q", gotKey)
		}
	})
}

func TestWebSocketUpgradeWithMangledHeaders(t *testing.T) {
	// Verify that a request with comma-separated Sec-WebSocket-Key (like Cloudflare Tunnel produces)
	// successfully upgrades to 101 Switching Protocols without error.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sanitizeWebSocketHeaders(r)
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrader.Upgrade failed: %v", err)
			return
		}
		defer conn.Close()
		_ = conn.WriteMessage(websocket.TextMessage, []byte("ok"))
	}))
	defer server.Close()

	// Dial using raw TCP to simulate proxy forwarding duplicated comma-separated key
	rawConn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatalf("TCP dial failed: %v", err)
	}
	defer rawConn.Close()

	rawReq := "GET / HTTP/1.1\r\n" +
		"Host: " + server.Listener.Addr().String() + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==, dGhlIHNhbXBsZSBub25jZQ==\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"

	if _, err := rawConn.Write([]byte(rawReq)); err != nil {
		t.Fatalf("Write raw request failed: %v", err)
	}

	reader := bufio.NewReader(rawConn)
	statusLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("Read status line failed: %v", err)
	}

	if !strings.Contains(statusLine, "101") {
		t.Errorf("expected status 101 Switching Protocols, got: %s", statusLine)
	}
}

func TestIsAllowedOrigin(t *testing.T) {
	// 1. Empty origin (native apps, CLI, curl) must be allowed
	if !IsAllowedOrigin("", "127.0.0.1:58900") {
		t.Errorf("expected empty origin to be allowed")
	}

	// 2. Localhost and loopback origins on matching port must be allowed
	loopbackOrigins := []string{
		"http://localhost:58900",
		"http://127.0.0.1:58900",
		"http://[::1]:58900",
		"https://localhost:58900",
	}
	for _, orig := range loopbackOrigins {
		if !IsAllowedOrigin(orig, "localhost:58900") {
			t.Errorf("expected %s to be allowed", orig)
		}
	}
	// Cross-port loopback origins must be rejected unless explicitly listed in ALLOWED_ORIGINS
	for _, crossPortOrig := range []string{"http://localhost", "http://localhost:3000", "http://127.0.0.1:8080"} {
		if IsAllowedOrigin(crossPortOrig, "localhost:58900") {
			t.Errorf("expected cross-port loopback origin %s to be rejected", crossPortOrig)
		}
	}
	if !IsAllowedOrigin("http://localhost", "localhost") {
		t.Errorf("expected default-port http://localhost against localhost to be allowed")
	}

	// 3. Same-host LAN origins are allowed; a different private IP is not.
	if !IsAllowedOrigin("http://192.168.1.100:58900", "192.168.1.100:58900") {
		t.Errorf("expected same-host LAN origin to be allowed")
	}
	if IsAllowedOrigin("http://10.0.0.50:58900", "192.168.1.100:58900") {
		t.Errorf("expected mismatched LAN origin to be rejected")
	}

	// 4. Malicious external origins MUST BE REJECTED!
	evilOrigins := []string{
		"http://evil.com",
		"http://evil.com:58900",
		"https://attacker.site",
		"http://127.0.0.1.evil.com",
		"http://localhost.evil.com",
	}
	for _, orig := range evilOrigins {
		// Even if attacker sets Host to evil.com, it must be rejected!
		if IsAllowedOrigin(orig, "evil.com") {
			t.Errorf("CRITICAL: expected evil origin %s to be REJECTED, but was allowed!", orig)
		}
		if IsAllowedOrigin(orig, "127.0.0.1:58900") {
			t.Errorf("CRITICAL: expected evil origin %s to be REJECTED against loopback host, but was allowed!", orig)
		}
	}

	// 5. Configured DDNS / Gateway host origins
	os.Setenv("DDNS_HOST", "my-mac.example.com")
	defer os.Unsetenv("DDNS_HOST")

	if !IsAllowedOrigin("https://my-mac.example.com:58900", "my-mac.example.com:58900") {
		t.Errorf("expected DDNS host origin to be allowed")
	}

	// Subdomains of DDNS host should also match
	if !IsAllowedOrigin("https://sub.my-mac.example.com:58900", "sub.my-mac.example.com:58900") {
		t.Errorf("expected DDNS subdomain origin to be allowed")
	}
}

func TestRawTrajectorySignature(t *testing.T) {
	var resp1 upstreamTrajectoryResp
	resp1.Status = "CASCADE_RUN_STATUS_RUNNING"
	resp1.Trajectory.Steps = []TrajectoryStep{
		{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE", Content: "hello"},
	}

	sig1 := rawTrajectorySignature(&resp1)
	if sig1 == "" {
		t.Fatal("expected non-empty signature")
	}

	// Same structure should yield exact same signature
	var resp2 upstreamTrajectoryResp
	resp2.Status = "CASCADE_RUN_STATUS_RUNNING"
	resp2.Trajectory.Steps = []TrajectoryStep{
		{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE", Content: "hello"},
	}
	sig2 := rawTrajectorySignature(&resp2)
	if sig1 != sig2 {
		t.Fatalf("expected identical signatures, got %q vs %q", sig1, sig2)
	}

	// New step added should change signature
	resp2.Trajectory.Steps = append(resp2.Trajectory.Steps, TrajectoryStep{
		Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		Status:          "CORTEX_STEP_STATUS_RUNNING",
		PlannerResponse: &TrajectoryPlannerResponse{Response: "working..."},
	})
	sig3 := rawTrajectorySignature(&resp2)
	if sig3 == sig1 {
		t.Fatalf("expected different signature after adding step, got %q", sig3)
	}

	// Token streaming change should change signature
	resp2.Trajectory.Steps[1].PlannerResponse.Response = "working... more tokens"
	sig4 := rawTrajectorySignature(&resp2)
	if sig4 == sig3 {
		t.Fatalf("expected different signature on response length change, got %q", sig4)
	}

	// Status transition to idle should change signature
	resp2.Status = "CASCADE_RUN_STATUS_IDLE"
	sig5 := rawTrajectorySignature(&resp2)
	if sig5 == sig4 {
		t.Fatalf("expected different signature on status transition, got %q", sig5)
	}
}

func TestStreamUpdatePayloadFingerprintIncludesDesktopActiveModel(t *testing.T) {
	p1 := StreamUpdatePayload{
		Type:               "update",
		CascadeID:          "c1",
		Status:             "CASCADE_RUN_STATUS_IDLE",
		DesktopActiveModel: "gemini-4-hydrogen-high",
	}
	p2 := p1
	p2.DesktopActiveModel = "gemini-4-carbon-high"
	if p1.Fingerprint() == p2.Fingerprint() {
		t.Fatalf("expected Fingerprint to change when DesktopActiveModel changes")
	}

	p1.Steps = []TrajectoryStep{{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"}}
	p2.Steps = p1.Steps
	if p1.Fingerprint() == p2.Fingerprint() {
		t.Fatalf("expected non-empty Steps Fingerprint to change when DesktopActiveModel changes")
	}
}

func TestRawTrajectorySignature_DetectsEarlierStepMutationAndProceedDismissed(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	makeResp := func(midStatus, midStdout string) *upstreamTrajectoryResp {
		r := &upstreamTrajectoryResp{Status: "CASCADE_RUN_STATUS_RUNNING"}
		r.Trajectory.Steps = []TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE", Content: "run parallel checks"},
			{
				Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
				Status: midStatus,
				RunCommand: &TrajectoryRunCommand{
					CommandLine:  "go test ./...",
					StdoutBuffer: midStdout,
				},
			},
			{Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE", Status: "CORTEX_STEP_STATUS_RUNNING", PlannerResponse: &TrajectoryPlannerResponse{Response: "waiting"}},
		}
		return r
	}

	r1 := makeResp("CORTEX_STEP_STATUS_RUNNING", "running...")
	r2 := makeResp("CORTEX_STEP_STATUS_DONE", "running...\nPASS\n")

	// Mutation in steps[1] (NOT the tail step) MUST change rawTrajectorySignature
	if rawTrajectorySignature(r1) == rawTrajectorySignature(r2) {
		t.Fatalf("rawTrajectorySignature failed to detect mutation in earlier step steps[1]")
	}

	// StreamUpdatePayload.Fingerprint (with Messages=nil, as used by Web PWA messages=0) MUST also change
	fp1 := (&StreamUpdatePayload{Type: "update", CascadeID: "c1", Status: "CASCADE_RUN_STATUS_RUNNING", TotalSteps: 3, Steps: r1.Trajectory.Steps}).Fingerprint()
	fp2 := (&StreamUpdatePayload{Type: "update", CascadeID: "c1", Status: "CASCADE_RUN_STATUS_RUNNING", TotalSteps: 3, Steps: r2.Trajectory.Steps}).Fingerprint()
	if fp1 == fp2 {
		t.Fatalf("Fingerprint failed to detect mutation in earlier step steps[1]")
	}

	// ProceedDismissed/AttentionDismissed signature flips on MarkProceedDismissed / MarkAttentionDismissed and clears on advance
	p := &Proxy{}
	const cid = "cid-proceed-sig"
	ClearProceedDismissed(cid)
	ClearAttentionDismissed(cid, "all")
	if got := p.proceedDismissedSignature(cid, 10); got != "ad:000" {
		t.Fatalf("initial proceed sig = %q, want ad:000", got)
	}
	MarkProceedDismissed(cid, 10)
	if got := p.proceedDismissedSignature(cid, 10); got != "ad:100" {
		t.Fatalf("dismissed proceed sig = %q, want ad:100", got)
	}
	MarkAttentionDismissed(cid, "error", 10)
	if got := p.proceedDismissedSignature(cid, 10); got != "ad:110" {
		t.Fatalf("dismissed proceed+error sig = %q, want ad:110", got)
	}
	if got := p.proceedDismissedSignature(cid, 11); got != "ad:000" {
		t.Fatalf("advanced-step proceed sig = %q, want ad:000", got)
	}
	ClearProceedDismissed(cid)
	ClearAttentionDismissed(cid, "all")
	if got := p.proceedDismissedSignature(cid, 10); got != "ad:000" {
		t.Fatalf("cleared proceed sig = %q, want ad:000", got)
	}
}

func TestCascadeStream_PaginatedInitAndCascadeStepsEndpoint(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cid-stream-paginated-150"
	defer ClearTrajectoryCache(cid)

	// Build 150 steps
	var stepParts []string
	for i := 0; i < 150; i++ {
		if i%2 == 0 {
			stepParts = append(stepParts, fmt.Sprintf(`{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"turn-%d"}}`, i))
		} else {
			stepParts = append(stepParts, fmt.Sprintf(`{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"reply-%d"}}`, i))
		}
	}
	trajJSON := `{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","summary":"Long chat","steps":[` + strings.Join(stepParts, ",") + `]}}`

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(trajJSON))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gateway/cascade/steps" {
			p.HandleCascadeSteps(w, r)
			return
		}
		p.ServeHTTP(w, r)
	}))
	defer gw.Close()

	// 1. Default stream (no paged=1) stays backward-compatible and returns all 150 steps
	wsDefaultURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid + "&delta=1&messages=0"
	connDefault, _, err := websocket.DefaultDialer.Dial(wsDefaultURL, nil)
	if err != nil {
		t.Fatalf("WS default dial failed: %v", err)
	}
	defer connDefault.Close()
	_ = connDefault.SetReadDeadline(time.Now().Add(3 * time.Second))
	var defaultPayload StreamUpdatePayload
	if err := connDefault.ReadJSON(&defaultPayload); err != nil {
		t.Fatalf("read default init payload: %v", err)
	}
	if defaultPayload.Type != "init" || defaultPayload.TotalSteps != 150 || len(defaultPayload.Steps) != 150 || defaultPayload.StepsOffset != 0 || defaultPayload.HasMoreSteps {
		t.Fatalf("unexpected default full init payload: type=%q total=%d len=%d offset=%d hasMore=%v",
			defaultPayload.Type, defaultPayload.TotalSteps, len(defaultPayload.Steps), defaultPayload.StepsOffset, defaultPayload.HasMoreSteps)
	}

	// 2. Opt-in paged=1 stream slices init payload to latest 120 steps with stepsOffset=30, hasMoreSteps=true
	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid + "&delta=1&messages=0&paged=1"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var initPayload StreamUpdatePayload
	if err := conn.ReadJSON(&initPayload); err != nil {
		t.Fatalf("read init payload: %v", err)
	}
	if initPayload.Type != "init" || initPayload.TotalSteps != 150 || len(initPayload.Steps) != 120 || initPayload.StepsOffset != 30 || !initPayload.HasMoreSteps {
		t.Fatalf("unexpected paginated init payload: type=%q total=%d len=%d offset=%d hasMore=%v",
			initPayload.Type, initPayload.TotalSteps, len(initPayload.Steps), initPayload.StepsOffset, initPayload.HasMoreSteps)
	}

	// 3. full=1 explicitly overrides paged=1 and returns all 150 steps
	wsFullURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid + "&paged=1&full=1&messages=0"
	connFull, _, err := websocket.DefaultDialer.Dial(wsFullURL, nil)
	if err != nil {
		t.Fatalf("WS full dial failed: %v", err)
	}
	defer connFull.Close()
	_ = connFull.SetReadDeadline(time.Now().Add(3 * time.Second))
	var fullPayload StreamUpdatePayload
	if err := connFull.ReadJSON(&fullPayload); err != nil {
		t.Fatalf("read full init payload: %v", err)
	}
	if len(fullPayload.Steps) != 150 || fullPayload.StepsOffset != 0 || fullPayload.HasMoreSteps {
		t.Fatalf("unexpected full=1 payload: len=%d offset=%d hasMore=%v", len(fullPayload.Steps), fullPayload.StepsOffset, fullPayload.HasMoreSteps)
	}

	// 3. GET /gateway/cascade/steps?cascadeId=...&offset=0&limit=30 fetches the remaining 30 earlier steps + ETag/304
	reqSteps := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId="+cid+"&offset=0&limit=30", nil)
	recSteps := httptest.NewRecorder()
	p.HandleCascadeSteps(recSteps, reqSteps)
	if recSteps.Code != http.StatusOK {
		t.Fatalf("steps status=%d body=%s", recSteps.Code, recSteps.Body.String())
	}
	var stepsResp CascadeStepsResponse
	if err := json.Unmarshal(recSteps.Body.Bytes(), &stepsResp); err != nil {
		t.Fatal(err)
	}
	if len(stepsResp.Steps) != 30 || stepsResp.TotalSteps != 150 || stepsResp.Offset != 0 || stepsResp.HasMore {
		t.Fatalf("unexpected steps page: len=%d total=%d offset=%d hasMore=%v",
			len(stepsResp.Steps), stepsResp.TotalSteps, stepsResp.Offset, stepsResp.HasMore)
	}
	etag := recSteps.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag on /gateway/cascade/steps")
	}
	reqSteps304 := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId="+cid+"&offset=0&limit=30", nil)
	reqSteps304.Header.Set("If-None-Match", etag)
	recSteps304 := httptest.NewRecorder()
	p.HandleCascadeSteps(recSteps304, reqSteps304)
	if recSteps304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on /gateway/cascade/steps If-None-Match, got %d", recSteps304.Code)
	}

	// Middle page offset=10&limit=20 reports hasMore=true
	reqMid := httptest.NewRequest(http.MethodGet, "/gateway/cascade/steps?cascadeId="+cid+"&offset=10&limit=20", nil)
	recMid := httptest.NewRecorder()
	p.HandleCascadeSteps(recMid, reqMid)
	var midResp CascadeStepsResponse
	_ = json.Unmarshal(recMid.Body.Bytes(), &midResp)
	if len(midResp.Steps) != 20 || midResp.Offset != 10 || !midResp.HasMore {
		t.Fatalf("unexpected middle steps page: len=%d offset=%d hasMore=%v", len(midResp.Steps), midResp.Offset, midResp.HasMore)
	}
}

func TestCascadeStream_PagedWindowReanchorsOnRevert(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cid-stream-paged-revert"
	defer ClearTrajectoryCache(cid)

	buildTraj := func(n int) string {
		var parts []string
		for i := 0; i < n; i++ {
			parts = append(parts, fmt.Sprintf(`{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"turn-%d"}}`, i))
		}
		return `{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","summary":"Revert test","steps":[` + strings.Join(parts, ",") + `]}}`
	}

	var currentSteps atomic.Int32
	currentSteps.Store(100)

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(buildTraj(int(currentSteps.Load()))))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	gw := httptest.NewServer(http.HandlerFunc(p.ServeHTTP))
	defer gw.Close()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid + "&delta=1&messages=0&stepWindow=40"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))

	var first StreamUpdatePayload
	if err := conn.ReadJSON(&first); err != nil {
		t.Fatalf("read first init: %v", err)
	}
	if first.Type != "init" || len(first.Steps) != 40 || first.StepsOffset != 60 || !first.HasMoreSteps {
		t.Fatalf("unexpected initial stepWindow=40 payload: type=%q len=%d offset=%d hasMore=%v",
			first.Type, len(first.Steps), first.StepsOffset, first.HasMoreSteps)
	}

	// Simulate revert down to 20 steps (< previous stepsBaseOffset=60)
	currentSteps.Store(20)
	ClearTrajectoryCache(cid)
	p.notifyStreamTouch(cid)

	var afterRevert StreamUpdatePayload
	if err := conn.ReadJSON(&afterRevert); err != nil {
		t.Fatalf("read post-revert frame: %v", err)
	}
	if afterRevert.Type != "init" || afterRevert.Delta || len(afterRevert.Steps) != 20 || afterRevert.StepsOffset != 0 || afterRevert.HasMoreSteps {
		t.Fatalf("expected re-anchored full init after revert, got type=%q delta=%v len=%d offset=%d hasMore=%v",
			afterRevert.Type, afterRevert.Delta, len(afterRevert.Steps), afterRevert.StepsOffset, afterRevert.HasMoreSteps)
	}
}

func TestCascadeStream_ProgressFramesGatedByQueryParam(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cid-stream-progress-check"
	defer ClearTrajectoryCache(cid)

	trajJSON := `{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","summary":"Progress check","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"hi"}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"hello"}}]}}`

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(trajJSON))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.ServeHTTP(w, r)
	}))
	defer gw.Close()

	// 1. Without progress=1: very first frame must be "init" (100% backwards-compatible)
	wsLegacy := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid + "&format=messages"
	connLegacy, _, err := websocket.DefaultDialer.Dial(wsLegacy, nil)
	if err != nil {
		t.Fatalf("legacy WS dial failed: %v", err)
	}
	defer connLegacy.Close()
	_ = connLegacy.SetReadDeadline(time.Now().Add(3 * time.Second))
	var firstLegacy StreamUpdatePayload
	if err := connLegacy.ReadJSON(&firstLegacy); err != nil {
		t.Fatalf("read legacy first frame: %v", err)
	}
	if firstLegacy.Type != "init" {
		t.Fatalf("expected legacy first frame type=init, got %q", firstLegacy.Type)
	}

	// 2. With progress=1: receives at least one "progress" frame followed by "init"
	ClearTrajectoryCache(cid)
	wsProg := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid + "&format=messages&progress=1"
	connProg, _, err := websocket.DefaultDialer.Dial(wsProg, nil)
	if err != nil {
		t.Fatalf("progress WS dial failed: %v", err)
	}
	defer connProg.Close()
	_ = connProg.SetReadDeadline(time.Now().Add(3 * time.Second))
	sawProgress := false
	sawInit := false
	for i := 0; i < 8; i++ {
		var frame StreamUpdatePayload
		if err := connProg.ReadJSON(&frame); err != nil {
			t.Fatalf("read progress stream frame #%d: %v", i, err)
		}
		if frame.Type == "progress" {
			sawProgress = true
			if frame.ProgressStage == "" || frame.ProgressPercent <= 0 {
				t.Fatalf("expected non-empty stage & positive percent on progress frame, got stage=%q pct=%d", frame.ProgressStage, frame.ProgressPercent)
			}
		} else if frame.Type == "init" {
			sawInit = true
			break
		}
	}
	if !sawProgress || !sawInit {
		t.Fatalf("expected both progress and init frames when progress=1 (sawProgress=%v, sawInit=%v)", sawProgress, sawInit)
	}
}

func TestCascadeStream_FirstFetchTransientErrorEmitsRetryAndRecovers(t *testing.T) {
	testutil.TempHome(t)
	origBackoff := streamFirstFetchErrBackoff
	streamFirstFetchErrBackoff = 20 * time.Millisecond
	t.Cleanup(func() { streamFirstFetchErrBackoff = origBackoff })
	const cid = "cid-stream-retry-recover"
	defer ClearTrajectoryCache(cid)

	var attempts atomic.Int32
	trajJSON := `{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","summary":"Recovered chat","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"hi"}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"recovered"}}]}}`

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"error":"transient upstream hiccup"}`))
				return
			}
			_, _ = w.Write([]byte(trajJSON))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	gw := httptest.NewServer(http.HandlerFunc(p.ServeHTTP))
	defer gw.Close()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/gateway/cascade/stream?cascadeId=" + cid + "&format=messages&sinceRev=42&retry=1"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
	var first StreamUpdatePayload
	if err := conn.ReadJSON(&first); err != nil {
		t.Fatalf("read first frame: %v", err)
	}
	if first.Type != "retry" || first.Error == "" {
		t.Fatalf("expected non-destructive retry frame on first transient error with retry=1, got type=%q err=%q", first.Type, first.Error)
	}
	if strings.Contains(first.Error, "127.0.0.1:") {
		t.Fatalf("expected loopback port redacted from stream error, got %q", first.Error)
	}

	var recovered StreamUpdatePayload
	if err := conn.ReadJSON(&recovered); err != nil {
		t.Fatalf("read recovered frame: %v", err)
	}
	if recovered.Type != "init" || len(recovered.Messages) != 2 {
		t.Fatalf("expected full init with 2 messages after retry recovery, got type=%q msgs=%d", recovered.Type, len(recovered.Messages))
	}
}

func TestCascadeStream_LegacyClientWithoutRetryFlagPreservesCompat(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cid-stream-legacy-compat"
	defer ClearTrajectoryCache(cid)

	var attempts atomic.Int32
	trajJSON := `{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","summary":"Legacy chat","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"hi"}},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"ok"}}]}}`

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			if attempts.Add(1) == 1 {
				w.WriteHeader(http.StatusBadGateway)
				_, _ = w.Write([]byte(`{"error":"upstream hiccup"}`))
				return
			}
			_, _ = w.Write([]byte(trajJSON))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	// Seed a resume baseline so legacy ?delta=1&sinceRev=<rev> hits resumedFromRev=true without retry=1.
	rev := p.streamResume.save(0, cid, true, false, "fp-1", &streamDeltaState{msgSigs: map[string]uint64{"m1": 1}})
	gw := httptest.NewServer(http.HandlerFunc(p.ServeHTTP))
	defer gw.Close()

	wsURL := fmt.Sprintf("ws%s/gateway/cascade/stream?cascadeId=%s&format=messages&delta=1&sinceRev=%d", strings.TrimPrefix(gw.URL, "http"), cid, rev)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial failed: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
	var first StreamUpdatePayload
	if err := conn.ReadJSON(&first); err != nil {
		t.Fatalf("read first legacy frame: %v", err)
	}
	if first.Type != "noop" {
		t.Fatalf("expected legacy resumed client without retry=1 to receive noop (never retry/empty init), got type=%q", first.Type)
	}
}

func TestSubagentApplyLive_WaitingKeepsRunningStatusAndSetsWaitingFlag(t *testing.T) {
	orig := resolveSubagentRuntimeModel
	resolveSubagentRuntimeModel = func(string) string { return "" }
	defer func() { resolveSubagentRuntimeModel = orig }()

	it := SubagentItem{ConversationID: "sub-wait-1"}
	applyLive(&it, map[string]subagentLive{
		"sub-wait-1": {Status: "CASCADE_RUN_STATUS_IDLE", WaitingSteps: 1, StepCount: 5, Title: "Waiter"},
	})
	if it.Status != subagentStatusRunning {
		t.Fatalf("expected waiting subagent to keep Status=%q for cross-client compat, got %q", subagentStatusRunning, it.Status)
	}
	if !it.Waiting {
		t.Fatalf("expected Waiting=true when WaitingSteps > 0")
	}
}

func TestBtw_IdempotencyDedupAndMediaAttachmentIDs(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(tmp, "Inbox"))

	inbox, err := AttachmentInboxDir()
	if err != nil {
		t.Fatalf("AttachmentInboxDir: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	attID := "abcdef0123456789"
	subDir := filepath.Join(inbox, "2026-12")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(subDir, attID+"-shot.png"), pngBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write png: %v", err)
	}

	var startCalls atomic.Int32
	var sendCalls atomic.Int32
	var lastMediaCount atomic.Int32
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			startCalls.Add(1)
			_, _ = w.Write([]byte(`{"cascadeId":"side-btw-1"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			sendCalls.Add(1)
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if ml, ok := body["media"].([]interface{}); ok {
				lastMediaCount.Store(int32(len(ml)))
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// 1. /gateway/btw/start with mediaAttachmentIds only (no text) hydrates image & deduplicates retries.
	startBody := `{"parentCascadeId":"parent-1","mediaAttachmentIds":["` + attID + `"]}`
	req1 := httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(startBody))
	req1.Header.Set("X-Client-Message-Id", "btw-start-key-1")
	rec1 := httptest.NewRecorder()
	p.HandleBtw(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("btw start status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	if lastMediaCount.Load() != 1 {
		t.Fatalf("expected 1 hydrated media item on /btw/start, got %d", lastMediaCount.Load())
	}

	req1Dup := httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(startBody))
	req1Dup.Header.Set("X-Client-Message-Id", "btw-start-key-1")
	rec1Dup := httptest.NewRecorder()
	p.HandleBtw(rec1Dup, req1Dup)
	if rec1Dup.Code != http.StatusOK || !strings.Contains(rec1Dup.Body.String(), `"deduped":true`) || !strings.Contains(rec1Dup.Body.String(), `"cascadeId":"side-btw-1"`) {
		t.Fatalf("expected 200 deduped=true with cascadeId on retry, got %d body=%s", rec1Dup.Code, rec1Dup.Body.String())
	}
	if startCalls.Load() != 1 || sendCalls.Load() != 1 {
		t.Fatalf("expected duplicate /btw/start not to call upstream twice (starts=%d sends=%d)", startCalls.Load(), sendCalls.Load())
	}

	// 1b. /gateway/btw/start also hydrates attachmentId embedded inside media[].
	lastMediaCount.Store(0)
	embeddedBody := `{"parentCascadeId":"parent-1","media":[{"attachmentId":"` + attID + `"}]}`
	req1b := httptest.NewRequest(http.MethodPost, "/gateway/btw/start", strings.NewReader(embeddedBody))
	rec1b := httptest.NewRecorder()
	p.HandleBtw(rec1b, req1b)
	if rec1b.Code != http.StatusOK || lastMediaCount.Load() != 1 {
		t.Fatalf("expected embedded media[].attachmentId hydration on /btw/start, status=%d media=%d body=%s", rec1b.Code, lastMediaCount.Load(), rec1b.Body.String())
	}

	// 2. /gateway/btw/reply with mediaAttachmentIds hydrates image & deduplicates retries.
	lastMediaCount.Store(0)
	replyBody := `{"cascadeId":"side-btw-1","mediaAttachmentIds":["` + attID + `"],"clientMessageId":"btw-reply-key-1"}`
	req2 := httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", strings.NewReader(replyBody))
	rec2 := httptest.NewRecorder()
	p.HandleBtw(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("btw reply status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if lastMediaCount.Load() != 1 {
		t.Fatalf("expected 1 hydrated media item on /btw/reply, got %d", lastMediaCount.Load())
	}

	req2Dup := httptest.NewRequest(http.MethodPost, "/gateway/btw/reply", strings.NewReader(replyBody))
	rec2Dup := httptest.NewRecorder()
	p.HandleBtw(rec2Dup, req2Dup)
	if rec2Dup.Code != http.StatusOK || !strings.Contains(rec2Dup.Body.String(), `"deduped":true`) {
		t.Fatalf("expected 200 deduped=true on /btw/reply retry, got %d body=%s", rec2Dup.Code, rec2Dup.Body.String())
	}
	if sendCalls.Load() != 3 {
		t.Fatalf("expected duplicate /btw/reply not to hit upstream twice, sends=%d", sendCalls.Load())
	}
}
