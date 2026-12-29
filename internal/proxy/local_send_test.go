package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestResolveLocalSendDeliveryStrategy(t *testing.T) {
	tests := []struct {
		name         string
		mode         string
		targetStatus string
		wantStrategy int
		wantName     string
		wantDelivery string
	}{
		{"queue while running", LocalSendModeQueue, "CASCADE_RUN_STATUS_RUNNING", 2, "WHEN_IDLE", "queued"},
		{"queue while waiting for user", LocalSendModeQueue, "CASCADE_RUN_STATUS_WAITING_FOR_USER", 2, "WHEN_IDLE", "queued"},
		{"queue while busy", LocalSendModeQueue, "CASCADE_RUN_STATUS_BUSY", 2, "WHEN_IDLE", "queued"},
		{"queue while status unknown", LocalSendModeQueue, "", 2, "WHEN_IDLE", "queued"},
		{"queue while idle", LocalSendModeQueue, "CASCADE_RUN_STATUS_IDLE", 2, "WHEN_IDLE", "direct"},
		{"interrupt while running", LocalSendModeInterrupt, "CASCADE_RUN_STATUS_RUNNING", 1, "NEXT_INVOCATION", "interrupted"},
		{"interrupt while waiting for user", LocalSendModeInterrupt, "CASCADE_RUN_STATUS_WAITING_FOR_USER", 1, "NEXT_INVOCATION", "interrupted"},
		{"interrupt while status unknown", LocalSendModeInterrupt, "", 1, "NEXT_INVOCATION", "interrupted"},
		{"interrupt while idle", LocalSendModeInterrupt, "CASCADE_RUN_STATUS_IDLE", 1, "NEXT_INVOCATION", "direct"},
		{"auto while running", LocalSendModeAuto, "CASCADE_RUN_STATUS_RUNNING", 2, "WHEN_IDLE", "queued"},
		{"auto while waiting for user", LocalSendModeAuto, "CASCADE_RUN_STATUS_WAITING_FOR_USER", 2, "WHEN_IDLE", "queued"},
		{"auto while status unknown fails safe to when_idle", LocalSendModeAuto, "", 2, "WHEN_IDLE", "queued"},
		{"auto while idle", LocalSendModeAuto, "CASCADE_RUN_STATUS_IDLE", 0, "UNSPECIFIED", "direct"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotStrategy, gotName, gotDelivery := ResolveLocalSendDeliveryStrategy(tc.mode, tc.targetStatus)
			if gotStrategy != tc.wantStrategy || gotName != tc.wantName || gotDelivery != tc.wantDelivery {
				t.Fatalf("ResolveLocalSendDeliveryStrategy(%q, %q) = (%d, %q, %q), want (%d, %q, %q)",
					tc.mode, tc.targetStatus, gotStrategy, gotName, gotDelivery,
					tc.wantStrategy, tc.wantName, tc.wantDelivery)
			}
		})
	}
}

func TestSendLocalCascadeMessagePayloadMapping(t *testing.T) {
	var lastStatus string
	var gotPayloads []map[string]interface{}

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"status":"` + lastStatus + `","trajectory":{"cascadeId":"conv-local-send-1","steps":[],"executorMetadatas":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var payload map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode SendUserCascadeMessage: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			gotPayloads = append(gotPayloads, payload)
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer upstream.Close()

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatalf("parse upstream url: %v", err)
	}
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(inspector.NewInspector(time.Hour))
	t.Cleanup(p.Shutdown)
	p.updateUpstream(inspector.InstanceInfo{Port: port, CSRFToken: "csrf-local-send", IsHealthy: true})

	// 1. queue mode while running -> deliveryStrategy=2 (WHEN_IDLE)
	lastStatus = "CASCADE_RUN_STATUS_RUNNING"
	ClearTrajectoryCache("conv-local-send-1")
	res, status, code, err := p.SendLocalCascadeMessage(context.Background(), LocalSendRequest{
		ConversationID: "conv-local-send-1",
		Message:        "hello queued",
		Mode:           LocalSendModeQueue,
	})
	if err != nil || status != http.StatusOK || code != "" {
		t.Fatalf("queue send failed: res=%+v status=%d code=%q err=%v", res, status, code, err)
	}
	if res.DeliveryStrategy != 2 || res.DeliveryStrategyName != "WHEN_IDLE" || res.Delivery != "queued" {
		t.Fatalf("unexpected queue result: %+v", res)
	}
	if len(gotPayloads) != 1 || gotPayloads[0]["deliveryStrategy"] != float64(2) {
		t.Fatalf("expected deliveryStrategy=2 in payload, got %+v", gotPayloads)
	}

	// 2. interrupt mode while running -> deliveryStrategy=1 (NEXT_INVOCATION)
	ClearTrajectoryCache("conv-local-send-1")
	res, status, code, err = p.SendLocalCascadeMessage(context.Background(), LocalSendRequest{
		ConversationID: "conv-local-send-1",
		Message:        "hello interrupt",
		Mode:           LocalSendModeInterrupt,
	})
	if err != nil || status != http.StatusOK || code != "" {
		t.Fatalf("interrupt send failed: res=%+v status=%d code=%q err=%v", res, status, code, err)
	}
	if res.DeliveryStrategy != 1 || res.DeliveryStrategyName != "NEXT_INVOCATION" || res.Delivery != "interrupted" {
		t.Fatalf("unexpected interrupt result: %+v", res)
	}
	if len(gotPayloads) != 2 || gotPayloads[1]["deliveryStrategy"] != float64(1) {
		t.Fatalf("expected deliveryStrategy=1 in payload, got %+v", gotPayloads)
	}

	// 3. auto mode while idle -> omits deliveryStrategy for direct delivery
	lastStatus = "CASCADE_RUN_STATUS_IDLE"
	ClearTrajectoryCache("conv-local-send-1")
	res, status, code, err = p.SendLocalCascadeMessage(context.Background(), LocalSendRequest{
		ConversationID: "conv-local-send-1",
		Message:        "hello idle",
		Mode:           LocalSendModeAuto,
	})
	if err != nil || status != http.StatusOK || code != "" {
		t.Fatalf("auto idle send failed: res=%+v status=%d code=%q err=%v", res, status, code, err)
	}
	if res.DeliveryStrategy != 0 || res.Delivery != "direct" {
		t.Fatalf("unexpected auto idle result: %+v", res)
	}
	if _, exists := gotPayloads[2]["deliveryStrategy"]; exists {
		t.Fatalf("expected auto idle payload to omit deliveryStrategy, got %+v", gotPayloads[2])
	}
}

func TestSendLocalCascadeMessageNoGlobalConfigBleedAndProbeFailSafe(t *testing.T) {
	// Seed an unrelated conversation's global lastKnownConfig and verify local_send never bleeds it.
	unrelatedCfg := json.RawMessage(`{"plannerConfig":{"requestedModel":{"model":"MODEL_UNRELATED_SESSION"}}}`)
	defaultTrajCache.lastKnownConfigMu.RLock()
	origLastKnown := append(json.RawMessage(nil), defaultTrajCache.lastKnownConfig...)
	defaultTrajCache.lastKnownConfigMu.RUnlock()
	SetLastKnownCascadeConfig(unrelatedCfg)
	t.Cleanup(func() {
		defaultTrajCache.lastKnownConfigMu.Lock()
		defaultTrajCache.lastKnownConfig = origLastKnown
		defaultTrajCache.lastKnownConfigMu.Unlock()
	})

	var gotPayloads []map[string]interface{}
	var probeShouldFail bool

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			if probeShouldFail {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"message":"temporary probe error"}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"conv-fresh-no-bleed","steps":[],"executorMetadatas":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var payload map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode SendUserCascadeMessage: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			gotPayloads = append(gotPayloads, payload)
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(inspector.NewInspector(time.Hour))
	t.Cleanup(p.Shutdown)
	p.updateUpstream(inspector.InstanceInfo{Port: port, CSRFToken: "csrf-no-bleed", IsHealthy: true})

	// 1. Fresh session without its own cascadeConfig must NOT inherit unrelated lastKnownConfig.
	ClearTrajectoryCache("conv-fresh-no-bleed")
	res, status, code, err := p.SendLocalCascadeMessage(context.Background(), LocalSendRequest{
		ConversationID: "conv-fresh-no-bleed",
		Message:        "hello clean",
		Mode:           LocalSendModeAuto,
	})
	if err != nil || status != http.StatusOK || code != "" {
		t.Fatalf("clean send failed: res=%+v status=%d code=%q err=%v", res, status, code, err)
	}
	if len(gotPayloads) != 1 {
		t.Fatalf("expected 1 payload, got %d", len(gotPayloads))
	}
	if _, hasCfg := gotPayloads[0]["cascadeConfig"]; hasCfg {
		t.Fatalf("local_send must not bleed global lastKnownConfig into target session, got %+v", gotPayloads[0]["cascadeConfig"])
	}

	// 2. When trajectory probe fails in auto mode, fail safe to WHEN_IDLE (2) / delivery="queued".
	probeShouldFail = true
	ClearTrajectoryCache("conv-fresh-no-bleed")
	res, status, code, err = p.SendLocalCascadeMessage(context.Background(), LocalSendRequest{
		ConversationID: "conv-fresh-no-bleed",
		Message:        "hello fail safe",
		Mode:           LocalSendModeAuto,
	})
	if err != nil || status != http.StatusOK || code != "" {
		t.Fatalf("probe-fail-safe send failed: res=%+v status=%d code=%q err=%v", res, status, code, err)
	}
	if res.DeliveryStrategy != 2 || res.DeliveryStrategyName != "WHEN_IDLE" || res.Delivery != "queued" {
		t.Fatalf("expected fail-safe WHEN_IDLE/queued on probe failure, got %+v", res)
	}
	if len(gotPayloads) != 2 || gotPayloads[1]["deliveryStrategy"] != float64(2) {
		t.Fatalf("expected deliveryStrategy=2 on probe failure, got %+v", gotPayloads)
	}
}

func TestSendLocalCascadeMessageRespectsManagedQueueFIFO(t *testing.T) {
	resetQueueCoordForTest(t)

	var upstreamSendCount int
	var lastPayload map[string]interface{}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_RUNNING","trajectory":{"cascadeId":"conv-mq-1","steps":[]}}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			upstreamSendCount++
			_ = json.NewDecoder(r.Body).Decode(&lastPayload)
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(inspector.NewInspector(time.Hour))
	t.Cleanup(p.Shutdown)
	p.updateUpstream(inspector.InstanceInfo{Port: port, CSRFToken: "csrf-mq", IsHealthy: true})
	p.SetManagedQueueEnabled(true)

	// Seed an existing managed queue item for conv-mq-1 (simulating a mobile/web queued message).
	p.EnqueueManagedQueueItem("conv-mq-1", "existing-client-msg-1", "", map[string]interface{}{
		"cascadeId":        "conv-mq-1",
		"items":            []interface{}{map[string]interface{}{"text": "first mobile msg"}},
		"deliveryStrategy": 2,
	})

	// 1. Queue mode local_send must append to ManagedQueue instead of jumping ahead to upstream LS.
	res, status, code, err := p.SendLocalCascadeMessage(context.Background(), LocalSendRequest{
		ConversationID: "conv-mq-1",
		Message:        "second local send msg",
		Mode:           LocalSendModeQueue,
	})
	if err != nil || status != http.StatusOK || code != "" {
		t.Fatalf("managed-queue local_send failed: res=%+v status=%d code=%q err=%v", res, status, code, err)
	}
	if res.Delivery != "queued" || res.DeliveryStrategy != 2 {
		t.Fatalf("unexpected managed-queue result: %+v", res)
	}
	if upstreamSendCount != 0 {
		t.Fatalf("queue local_send must not bypass existing managed queue items (upstreamSendCount=%d)", upstreamSendCount)
	}
	items := p.GetManagedQueuedMessages("conv-mq-1")
	if len(items) != 2 || items[1].Text != "second local send msg" {
		t.Fatalf("expected 2 FIFO managed queue items, got %+v", items)
	}

	// 2. Interrupt mode still dispatches directly to upstream with deliveryStrategy=1.
	res, status, code, err = p.SendLocalCascadeMessage(context.Background(), LocalSendRequest{
		ConversationID: "conv-mq-1",
		Message:        "urgent interrupt msg",
		Mode:           LocalSendModeInterrupt,
	})
	if err != nil || status != http.StatusOK || code != "" {
		t.Fatalf("interrupt local_send failed: res=%+v status=%d code=%q err=%v", res, status, code, err)
	}
	if upstreamSendCount != 1 || lastPayload["deliveryStrategy"] != float64(1) {
		t.Fatalf("interrupt mode must dispatch immediately with deliveryStrategy=1, count=%d payload=%+v", upstreamSendCount, lastPayload)
	}
}
