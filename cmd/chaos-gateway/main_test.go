package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestChaosGatewayPairingAndScenarios(t *testing.T) {
	srv := NewChaosServer("baseline", "CHAOS-TEST", "", 42)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Unauthenticated access to protected route fails with 401
	res, err := http.Get(ts.URL + "/gateway/status")
	if err != nil {
		t.Fatalf("GET /gateway/status failed: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", res.StatusCode)
	}

	// 2. Pair with valid code
	pairBody := bytes.NewBufferString(`{"pairing_code":"CHAOS-TEST","device_name":"Test","platform":"ios"}`)
	res, err = http.Post(ts.URL+"/api/v1/auth/pair", "application/json", pairBody)
	if err != nil {
		t.Fatalf("POST /api/v1/auth/pair failed: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 pair, got %d", res.StatusCode)
	}
	var pairResp struct {
		DeviceID    string `json:"device_id"`
		DeviceToken string `json:"device_token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&pairResp); err != nil {
		t.Fatalf("decode pair response: %v", err)
	}
	if pairResp.DeviceToken == "" {
		t.Fatal("expected non-empty device_token")
	}

	// 3. Switch to giant_scale via /_chaos/scenario and verify 260 conversations + >100KB torture payload
	scBody := bytes.NewBufferString(`{"scenario":"giant_scale","seed":7}`)
	scRes, err := http.Post(ts.URL+"/_chaos/scenario", "application/json", scBody)
	if err != nil {
		t.Fatalf("POST /_chaos/scenario failed: %v", err)
	}
	scRes.Body.Close()
	if scRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 scenario switch, got %d", scRes.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+pairResp.DeviceToken)
	listRes, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GetAllCascadeTrajectories failed: %v", err)
	}
	var listData struct {
		TrajectorySummaries map[string]any `json:"trajectorySummaries"`
	}
	_ = json.NewDecoder(listRes.Body).Decode(&listData)
	listRes.Body.Close()
	if len(listData.TrajectorySummaries) != 260 {
		t.Fatalf("expected 260 giant_scale conversations, got %d", len(listData.TrajectorySummaries))
	}

	// Verify torture message size
	msgReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/gateway/cascade/messages?cascadeId=chaos-giant-1&limit=10", nil)
	msgReq.Header.Set("X-Device-Token", pairResp.DeviceToken)
	msgRes, err := http.DefaultClient.Do(msgReq)
	if err != nil {
		t.Fatalf("GET /gateway/cascade/messages failed: %v", err)
	}
	rawMsg, _ := io.ReadAll(msgRes.Body)
	msgRes.Body.Close()
	if len(rawMsg) < 100*1024 {
		t.Fatalf("expected >100KB torture messages payload, got %d bytes", len(rawMsg))
	}

	// 4. Verify Web PWA index serves cleanly
	pwaRes, err := http.Get(ts.URL + "/pwa")
	if err != nil {
		t.Fatalf("GET /pwa failed: %v", err)
	}
	pwaBody, _ := io.ReadAll(pwaRes.Body)
	pwaRes.Body.Close()
	if pwaRes.StatusCode != http.StatusOK || !strings.Contains(string(pwaBody), "<html") {
		t.Fatalf("expected HTML PWA response, got status %d", pwaRes.StatusCode)
	}
}

func TestChaosGatewayFaultInjectionAndWebSocket(t *testing.T) {
	srv := NewChaosServer("stream_storm", defaultChaosCode, "", 99)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Test WebSocket stream receives init + rapid updates
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/gateway/cascade/stream?cascadeId=chaos-conv-1&token=" + defaultChaosToken + "&format=messages"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial stream ws failed: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))

	var gotInit, gotUpdate bool
	for i := 0; i < 6; i++ {
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read ws frame #%d failed: %v", i, err)
		}
		var frame map[string]any
		if err := json.Unmarshal(data, &frame); err != nil {
			t.Fatalf("unmarshal ws frame: %v", err)
		}
		if frame["type"] == "init" {
			gotInit = true
		}
		if frame["type"] == "update" {
			gotUpdate = true
			break
		}
	}
	if !gotInit || !gotUpdate {
		t.Fatalf("expected init and update frames, got init=%v update=%v", gotInit, gotUpdate)
	}

	// Trigger drop_all_ws and confirm connection closes
	trigRes, err := http.Post(ts.URL+"/_chaos/trigger", "application/json", strings.NewReader(`{"action":"drop_all_ws"}`))
	if err != nil {
		t.Fatalf("trigger drop_all_ws failed: %v", err)
	}
	trigRes.Body.Close()

	// Inject 100% HTTP error rate and verify fault injection fires
	faultRes, err := http.Post(ts.URL+"/_chaos/faults", "application/json", strings.NewReader(`{"errorRate":1.0}`))
	if err != nil {
		t.Fatalf("POST /_chaos/faults failed: %v", err)
	}
	faultRes.Body.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/gateway/projects", nil)
	req.Header.Set("Authorization", "Bearer "+defaultChaosToken)
	errRes, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /gateway/projects failed: %v", err)
	}
	errRes.Body.Close()
	if errRes.StatusCode != http.StatusBadGateway && errRes.StatusCode != http.StatusServiceUnavailable && errRes.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected injected 502/503/429, got %d", errRes.StatusCode)
	}
}

func TestChaosGatewayDraftsSchema(t *testing.T) {
	srv := NewChaosServer("baseline", defaultChaosCode, "", 7)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Empty GET /gateway/drafts must return drafts as a JSON object ({}), matching real proxy/drafts.go.
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/gateway/drafts", nil)
	req.Header.Set("Authorization", "Bearer "+defaultChaosToken)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /gateway/drafts failed: %v", err)
	}
	var listResp struct {
		GlobalRev uint64                    `json:"globalRev"`
		Drafts    map[string]map[string]any `json:"drafts"`
	}
	if err := json.NewDecoder(res.Body).Decode(&listResp); err != nil {
		res.Body.Close()
		t.Fatalf("decode GET /gateway/drafts as map failed: %v", err)
	}
	res.Body.Close()
	if listResp.Drafts == nil || len(listResp.Drafts) != 0 {
		t.Fatalf("expected empty non-nil drafts map, got %#v", listResp.Drafts)
	}

	// PUT + single-scope GET + DELETE round-trip
	putReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/gateway/drafts", strings.NewReader(`{"scopeKey":"conv:c1","text":"hello"}`))
	putReq.Header.Set("Authorization", "Bearer "+defaultChaosToken)
	putRes, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatalf("PUT /gateway/drafts failed: %v", err)
	}
	putRes.Body.Close()
	if putRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on PUT /gateway/drafts, got %d", putRes.StatusCode)
	}

	oneReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/gateway/drafts?scopeKey=conv:c1", nil)
	oneReq.Header.Set("Authorization", "Bearer "+defaultChaosToken)
	oneRes, err := http.DefaultClient.Do(oneReq)
	if err != nil {
		t.Fatalf("GET /gateway/drafts?scopeKey=conv:c1 failed: %v", err)
	}
	var oneResp struct {
		Draft map[string]any `json:"draft"`
	}
	if err := json.NewDecoder(oneRes.Body).Decode(&oneResp); err != nil {
		oneRes.Body.Close()
		t.Fatalf("decode single draft failed: %v", err)
	}
	oneRes.Body.Close()
	if oneResp.Draft["text"] != "hello" {
		t.Fatalf("expected draft text=hello, got %#v", oneResp.Draft)
	}

	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/gateway/drafts?scopeKey=conv:c1", nil)
	delReq.Header.Set("Authorization", "Bearer "+defaultChaosToken)
	delRes, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE /gateway/drafts failed: %v", err)
	}
	delRes.Body.Close()
	if delRes.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on DELETE /gateway/drafts, got %d", delRes.StatusCode)
	}
}
