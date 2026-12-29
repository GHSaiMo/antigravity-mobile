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
		{"queue while idle", LocalSendModeQueue, "CASCADE_RUN_STATUS_IDLE", 2, "WHEN_IDLE", "direct"},
		{"interrupt while running", LocalSendModeInterrupt, "CASCADE_RUN_STATUS_RUNNING", 1, "NEXT_INVOCATION", "interrupted"},
		{"interrupt while idle", LocalSendModeInterrupt, "CASCADE_RUN_STATUS_IDLE", 1, "NEXT_INVOCATION", "direct"},
		{"auto while running", LocalSendModeAuto, "CASCADE_RUN_STATUS_RUNNING", 2, "WHEN_IDLE", "queued"},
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
