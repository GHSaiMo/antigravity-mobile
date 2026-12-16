package proxy

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestSendNowSupersedesLateQueuedUpload(t *testing.T) {
	var mu sync.Mutex
	var sentStrategies []float64
	var sentClientIDs []string

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			if r.Header.Get(headerSupersedesClientMsgID) != "" || r.Header.Get(headerSupersedesMsgID) != "" {
				t.Errorf("internal supersede headers must be stripped before forwarding upstream")
			}
			b, _ := io.ReadAll(r.Body)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			mu.Lock()
			if ds, ok := m["deliveryStrategy"].(float64); ok {
				sentStrategies = append(sentStrategies, ds)
			}
			if cid, ok := m["clientMessageId"].(string); ok {
				sentClientIDs = append(sentClientIDs, cid)
			}
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("{}"))
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{Port: upstream.Listener.Addr().(*net.TCPAddr).Port, CSRFToken: "tok", IsHealthy: true})

	// 1. User taps "Send Now" while the slow image WHEN_IDLE (queue-cid-1) upload is still in flight.
	nowReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cas-sup-1","items":[{"text":"check models"}],"media":[{"inlineData":"QUFB","mimeType":"image/jpeg"}],"deliveryStrategy":1}`))
	nowReq.Header.Set("Content-Type", "application/json")
	nowReq.Header.Set("X-Client-Message-Id", "now-cid-1")
	nowReq.Header.Set(headerSupersedesClientMsgID, "queue-cid-1")
	nowRec := httptest.NewRecorder()
	p.ServeHTTP(nowRec, nowReq)
	if nowRec.Code != http.StatusOK {
		t.Fatalf("send-now status = %d, body = %s", nowRec.Code, nowRec.Body.String())
	}

	// 2. Late-arriving WHEN_IDLE upload (queue-cid-1) arrives afterwards: gateway MUST drop it without forwarding upstream.
	lateReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cas-sup-1","items":[{"text":"check models"}],"media":[{"inlineData":"QUFB","mimeType":"image/jpeg"}],"deliveryStrategy":2}`))
	lateReq.Header.Set("Content-Type", "application/json")
	lateReq.Header.Set("X-Client-Message-Id", "queue-cid-1")
	lateRec := httptest.NewRecorder()
	p.ServeHTTP(lateRec, lateReq)
	if lateRec.Code != http.StatusOK || lateRec.Body.String() != "{}" {
		t.Fatalf("late queued upload expected 200 {}, got %d %q", lateRec.Code, lateRec.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(sentClientIDs) != 1 || sentClientIDs[0] != "now-cid-1" {
		t.Fatalf("expected only now-cid-1 forwarded upstream, got %v (strategies=%v)", sentClientIDs, sentStrategies)
	}
}

func TestSendNowDeletesAlreadyQueuedUpstreamByClientID(t *testing.T) {
	origDelays := supersedeProbeDelays
	supersedeProbeDelays = []time.Duration{15 * time.Millisecond, 30 * time.Millisecond}
	defer func() { supersedeProbeDelays = origDelays }()

	var mu sync.Mutex
	var deletedIDs []string
	var streamCalls int

	// realQueuedStepPayload encodes text "排队消息C" with tags=["mgy-client:test-C"].
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
		case strings.HasSuffix(r.URL.Path, "/StreamAgentStateUpdates"):
			mu.Lock()
			streamCalls++
			call := streamCalls
			mu.Unlock()
			// Simulate concurrent WHEN_IDLE landing right after the first immediate probe (call == 1 empty, call >= 2 has pending item).
			var pending []map[string]any
			if call >= 2 {
				pending = []map[string]any{
					{
						"id":               "srv-queued-42",
						"sender":           "user",
						"stepPayload":      realQueuedStepPayload,
						"deliveryStrategy": "MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE",
					},
				}
			}
			frame, _ := json.Marshal(map[string]any{
				"update": map[string]any{
					"conversationId":       "cas-sup-2",
					"pendingAgentMessages": pending,
				},
			})
			w.Header().Set("Content-Type", "application/connect+json")
			w.Write(encodeConnectEnvelope(frame))
		case strings.HasSuffix(r.URL.Path, "/DeleteAgentMessage"):
			var body struct {
				MessageID string `json:"messageId"`
				Recipient string `json:"recipient"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			deletedIDs = append(deletedIDs, body.MessageID)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{Port: upstream.Listener.Addr().(*net.TCPAddr).Port, CSRFToken: "tok", IsHealthy: true})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cas-sup-2","items":[{"text":"排队消息C"}],"deliveryStrategy":1}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Message-Id", "now-cid-2")
	req.Header.Set(headerSupersedesClientMsgID, "test-C")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(deletedIDs)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(deletedIDs) != 1 || deletedIDs[0] != "srv-queued-42" {
		t.Fatalf("expected srv-queued-42 deleted via background raw probe, got %v (streamCalls=%d)", deletedIDs, streamCalls)
	}
}

func TestSendNowDeletesKnownServerMessageIDDirectly(t *testing.T) {
	var mu sync.Mutex
	var deletedIDs []string
	streamCalled := false

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
		case strings.HasSuffix(r.URL.Path, "/StreamAgentStateUpdates"):
			mu.Lock()
			streamCalled = true
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		case strings.HasSuffix(r.URL.Path, "/DeleteAgentMessage"):
			var body struct {
				MessageID string `json:"messageId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			deletedIDs = append(deletedIDs, body.MessageID)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{Port: upstream.Listener.Addr().(*net.TCPAddr).Port, CSRFToken: "tok", IsHealthy: true})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cas-sup-3","items":[{"text":"direct delete"}],"deliveryStrategy":1}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Message-Id", "now-cid-3")
	req.Header.Set(headerSupersedesClientMsgID, "queue-cid-3")
	req.Header.Set(headerSupersedesMsgID, "srv-msg-99")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(deletedIDs) != 1 || deletedIDs[0] != "srv-msg-99" {
		t.Fatalf("expected direct DeleteAgentMessage for srv-msg-99, got %v", deletedIDs)
	}
	if streamCalled {
		t.Errorf("direct delete by known server id must not need StreamAgentStateUpdates probe")
	}
}

func TestDeleteAgentMessageOptimisticResolvesAndSuppresses(t *testing.T) {
	var mu sync.Mutex
	var deletedIDs []string
	var sentUpstream int

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			mu.Lock()
			sentUpstream++
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
		case strings.HasSuffix(r.URL.Path, "/StreamAgentStateUpdates"):
			frame, _ := json.Marshal(map[string]any{
				"update": map[string]any{
					"conversationId": "cas-del-opt",
					"pendingAgentMessages": []map[string]any{
						{
							"id":               "srv-del-77",
							"sender":           "user",
							"stepPayload":      realQueuedStepPayload,
							"deliveryStrategy": "MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE",
						},
					},
				},
			})
			w.Header().Set("Content-Type", "application/connect+json")
			w.Write(encodeConnectEnvelope(frame))
		case strings.HasSuffix(r.URL.Path, "/DeleteAgentMessage"):
			var body struct {
				MessageID string `json:"messageId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			deletedIDs = append(deletedIDs, body.MessageID)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{Port: upstream.Listener.Addr().(*net.TCPAddr).Port, CSRFToken: "tok", IsHealthy: true})

	// Delete optimistic queue item by clientMessageId (empty messageId)
	delReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteAgentMessage",
		strings.NewReader(`{"messageId":"","recipient":"cas-del-opt"}`))
	delReq.Header.Set("Content-Type", "application/json")
	delReq.Header.Set(headerSupersedesClientMsgID, "test-C")
	delRec := httptest.NewRecorder()
	p.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", delRec.Code, delRec.Body.String())
	}

	// Late retry with client id "test-C" must be dropped
	lateReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cas-del-opt","items":[{"text":"排队消息C"}],"deliveryStrategy":2}`))
	lateReq.Header.Set("Content-Type", "application/json")
	lateReq.Header.Set("X-Client-Message-Id", "test-C")
	lateRec := httptest.NewRecorder()
	p.ServeHTTP(lateRec, lateReq)
	if lateRec.Code != http.StatusOK {
		t.Fatalf("late send status = %d", lateRec.Code)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(deletedIDs) != 1 || deletedIDs[0] != "srv-del-77" {
		t.Fatalf("expected srv-del-77 deleted (and no empty messageId forwarded), got %v", deletedIDs)
	}
	if sentUpstream != 0 {
		t.Fatalf("late suppressed send must not reach upstream, got %d", sentUpstream)
	}
}

func TestSendNowUpstreamErrorUnmarksSuppression(t *testing.T) {
	var mu sync.Mutex
	var sends int
	failNext := true

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			mu.Lock()
			sends++
			shouldFail := failNext
			failNext = false
			mu.Unlock()
			if shouldFail {
				http.Error(w, "upstream busy", http.StatusServiceUnavailable)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("{}"))
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{Port: upstream.Listener.Addr().(*net.TCPAddr).Port, CSRFToken: "tok", IsHealthy: true})

	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cas-fail","items":[{"text":"retry me"}],"deliveryStrategy":1}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Client-Message-Id", "now-fail-1")
	req1.Header.Set(headerSupersedesClientMsgID, "queue-orig-1")
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec1.Code)
	}

	// Original queue upload retry should still be allowed since Send-Now failed.
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"cas-fail","items":[{"text":"retry me"}],"deliveryStrategy":2}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Client-Message-Id", "queue-orig-1")
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec2.Code)
	}

	mu.Lock()
	defer mu.Unlock()
	if sends != 2 {
		t.Fatalf("expected both requests to reach upstream after failure rollback, got %d", sends)
	}
}

func TestFilterQueuedMessagesAgainstTrajectory_DistinctClientIDsNotHidden(t *testing.T) {
	p := &Proxy{}
	cascadeID := "cas-distinct-cid"
	sameText := "而且当前手机 App 新建对话的时候，能看到的模型根本就不是桌面端支持的全部的模型，数量非常有限"

	steps := []TrajectoryStep{
		{
			Type: "CORTEX_STEP_TYPE_USER_INPUT",
			UserInput: &TrajectoryUserInput{
				UserResponse:    sameText,
				ClientMessageID: "now-uuid-B",
			},
		},
	}
	allMessages := []CascadeMessageItem{
		{
			ID:              "step-0",
			Type:            "user",
			Text:            sameText,
			ClientMessageID: "now-uuid-B",
		},
	}
	queued := []QueuedMessageItem{
		{ID: "srv-orphaned", Text: sameText, ClientMessageID: "queue-uuid-A"},
		{ID: "srv-same-cid", Text: sameText, ClientMessageID: "now-uuid-B"},
	}

	filtered := p.FilterQueuedMessagesAgainstTrajectory(cascadeID, queued, steps, allMessages)
	if len(filtered) != 1 || filtered[0].ID != "srv-orphaned" {
		t.Fatalf("distinct clientMessageId queued item must NOT be falsely hidden; matching clientMessageId must be filtered. got %+v", filtered)
	}
}

func TestInFlightQueuedSendSupersededByEditDoesNotTombstoneRestoredDraft(t *testing.T) {
	origDelays := supersedeProbeDelays
	supersedeProbeDelays = []time.Duration{10 * time.Millisecond, 25 * time.Millisecond}
	defer func() { supersedeProbeDelays = origDelays }()

	_, _ = setupIsolatedDraftEnv(t)

	sendEntered := make(chan struct{})
	releaseSend := make(chan struct{})
	var mu sync.Mutex
	var deletedIDs []string
	var pendingLanded bool

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			close(sendEntered)
			<-releaseSend
			mu.Lock()
			pendingLanded = true
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
		case strings.HasSuffix(r.URL.Path, "/StreamAgentStateUpdates"):
			mu.Lock()
			landed := pendingLanded
			mu.Unlock()
			var pending []map[string]any
			if landed {
				pending = []map[string]any{
					{
						"id":               "srv-edit-race-88",
						"sender":           "user",
						"stepPayload":      realQueuedStepPayload,
						"deliveryStrategy": "MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE",
					},
				}
			}
			frame, _ := json.Marshal(map[string]any{
				"update": map[string]any{
					"conversationId":       "cas-edit-race",
					"pendingAgentMessages": pending,
				},
			})
			w.Header().Set("Content-Type", "application/connect+json")
			w.Write(encodeConnectEnvelope(frame))
		case strings.HasSuffix(r.URL.Path, "/DeleteAgentMessage"):
			var body struct {
				MessageID string `json:"messageId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			deletedIDs = append(deletedIDs, body.MessageID)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("{}"))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{Port: upstream.Listener.Addr().(*net.TCPAddr).Port, CSRFToken: "tok", IsHealthy: true})

	cascadeID := "cas-edit-race"
	scopeKey := "conv:" + cascadeID
	msgText := "排队消息C"

	// 1. Start slow WHEN_IDLE queued send with clientMessageId "test-C" (matches realQueuedStepPayload).
	sendDone := make(chan int, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			strings.NewReader(`{"cascadeId":"`+cascadeID+`","items":[{"text":"`+msgText+`"}],"deliveryStrategy":2,"draftScopeKey":"`+scopeKey+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Client-Message-Id", "test-C")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		sendDone <- rec.Code
	}()

	<-sendEntered

	// 2. While the queued send is still in flight upstream, user taps Edit:
	//    client sends DeleteAgentMessage (superseding "test-C") and force-pushes the restored draft.
	delReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/DeleteAgentMessage",
		strings.NewReader(`{"messageId":"","recipient":"`+cascadeID+`"}`))
	delReq.Header.Set("Content-Type", "application/json")
	delReq.Header.Set(headerSupersedesClientMsgID, "test-C")
	delRec := httptest.NewRecorder()
	p.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", delRec.Code, delRec.Body.String())
	}

	putRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scopeKey,
		"baseRev":     0,
		"deviceId":    "ios-1",
		"deviceLabel": "iPhone",
		"text":        msgText,
		"force":       true,
	})
	if putRec.Code != http.StatusOK {
		t.Fatalf("force-push restored draft status = %d, body = %s", putRec.Code, putRec.Body.String())
	}

	// 3. Release the in-flight upstream SendUserCascadeMessage.
	close(releaseSend)
	if code := <-sendDone; code != http.StatusOK {
		t.Fatalf("in-flight send status = %d", code)
	}

	// 4. Restored draft MUST remain live (not tombstoned by the late superseded send).
	draftsMu.Lock()
	stored := cloneDraft(draftsStore[scopeKey])
	draftsMu.Unlock()
	if stored == nil || stored.Deleted || stored.Text != msgText {
		t.Fatalf("expected restored draft to remain live with text %q, got %+v", msgText, stored)
	}

	// 5. Late-landed upstream queued item MUST be cleaned up.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(deletedIDs)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(deletedIDs) == 0 || deletedIDs[0] != "srv-edit-race-88" {
		t.Fatalf("expected late superseded upstream queued item srv-edit-race-88 deleted, got %v", deletedIDs)
	}
}

func TestForcePushRestoredDraftOverwritesSentTombstone(t *testing.T) {
	p, _ := setupIsolatedDraftEnv(t)
	cid := "cas-force-restore"
	scopeKey := "conv:" + cid
	msgText := "排查队列编辑消失问题"

	// 1. Seed draft at rev=1, then send/enqueue to create sent tombstone at rev=2 with SentTextHash.
	if rec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scopeKey,
		"baseRev":     0,
		"deviceId":    "ios-1",
		"deviceLabel": "iPhone",
		"text":        msgText,
	}); rec.Code != http.StatusOK {
		t.Fatalf("seed draft status=%d", rec.Code)
	}
	p.MarkDraftSentFromPayload(cid, []byte(`{"cascadeId":"`+cid+`","items":[{"text":"`+msgText+`"}]}`), scopeKey)

	// 2. Non-force PUT with stale baseRev=1 is rejected as superseded_by_sent carrying SentTextHash.
	staleRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scopeKey,
		"baseRev":     1,
		"deviceId":    "ios-1",
		"deviceLabel": "iPhone",
		"text":        msgText,
		"force":       false,
	})
	var staleResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(staleRec.Body.Bytes(), &staleResp); err != nil {
		t.Fatalf("decode staleResp: %v", err)
	}
	if staleResp.Status != "superseded_by_sent" || staleResp.Draft == nil || staleResp.Draft.SentTextHash != hashDraftText(msgText) {
		t.Fatalf("expected superseded_by_sent with SentTextHash, got %+v", staleResp)
	}

	// 3. Authoritative force-push from editQueuedMessage overwrites the sent tombstone cleanly.
	forceRec := doDraftPut(t, p, map[string]any{
		"scopeKey":    scopeKey,
		"baseRev":     1,
		"deviceId":    "ios-1",
		"deviceLabel": "iPhone",
		"text":        msgText,
		"force":       true,
	})
	var forceResp struct {
		Status string        `json:"status"`
		Draft  *RoamingDraft `json:"draft"`
	}
	if err := json.Unmarshal(forceRec.Body.Bytes(), &forceResp); err != nil {
		t.Fatalf("decode forceResp: %v", err)
	}
	if forceResp.Status != "ok" || forceResp.Draft == nil || forceResp.Draft.Deleted || forceResp.Draft.Text != msgText || forceResp.Draft.Rev != 3 {
		t.Fatalf("expected live restored draft at rev=3, got %+v", forceResp)
	}
}

func TestRecentlyDispatchedDistinctClientIDNotHidden(t *testing.T) {
	p := &Proxy{}
	cid := "cas-redispatch-distinct"

	queueCoordMu.Lock()
	recentlyDispatchedMap[cid] = []dispatchedQueueMarker{{
		ID:              "mgyq-old",
		ClientMessageID: "cid-old",
		NormText:        normalizeTextForComparison("继续"),
		DispatchedAt:    time.Now(),
	}}
	queueCoordMu.Unlock()
	defer func() {
		queueCoordMu.Lock()
		delete(recentlyDispatchedMap, cid)
		queueCoordMu.Unlock()
	}()

	upstream := []QueuedMessageItem{
		{ID: "srv-old-copy", ClientMessageID: "cid-old", Text: "继续"},
		{ID: "srv-new-reenqueue", ClientMessageID: "cid-new", Text: "继续"},
	}
	merged := p.MergeWithManagedQueuedMessages(cid, upstream)
	if len(merged) != 1 || merged[0].ID != "srv-new-reenqueue" {
		t.Fatalf("expected distinct clientMessageId item srv-new-reenqueue preserved and cid-old filtered, got %+v", merged)
	}
}
