package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestRunQuotaWarmup_TargetsM527HidesAndDeletesCascade(t *testing.T) {
	var (
		startCalls  atomic.Int32
		sendCalls   atomic.Int32
		pollCalls   atomic.Int32
		deleteCalls atomic.Int32
		gotModel    string
		deletedID   string
		wasHidden   bool
	)

	var p *Proxy
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeModelConfigData"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"clientModelConfigs":[{"label":"Gemini 4 Hydrogen (Low)","modelOrAlias":{"model":"MODEL_PLACEHOLDER_M527"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			startCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"cascadeId":"warmup-temp-12345"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			sendCalls.Add(1)
			if p.IsEphemeralWarmupCascade("warmup-temp-12345") {
				wasHidden = true
			}
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			rawCfg, _ := json.Marshal(body["cascadeConfig"])
			gotModel = string(rawCfg)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			n := pollCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_RUNNING","trajectory":{"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT"},{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE"}]}}`))
		case strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory"):
			deleteCalls.Add(1)
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			deletedID, _ = body["cascadeId"].(string)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	parts := strings.Split(strings.TrimPrefix(srv.URL, "https://"), ":")
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	p = NewProxy(inspector.NewInspector(time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1001,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	res, err := p.RunQuotaWarmup(context.Background(), "gemini-4-hydrogen-low")
	if err != nil {
		t.Fatalf("RunQuotaWarmup failed: %v", err)
	}
	if !res.CleanupOK {
		t.Fatalf("expected CleanupOK=true, got %+v", res)
	}
	if res.ModelEnum != "MODEL_PLACEHOLDER_M527" {
		t.Fatalf("ModelEnum=%q, want MODEL_PLACEHOLDER_M527", res.ModelEnum)
	}
	if !strings.Contains(gotModel, "MODEL_PLACEHOLDER_M527") {
		t.Fatalf("SendUserCascadeMessage cascadeConfig did not pin M527: %s", gotModel)
	}
	if !wasHidden {
		t.Fatalf("expected warmup cascade to be marked ephemeral/hidden before SendUserCascadeMessage")
	}
	if startCalls.Load() != 1 || sendCalls.Load() != 1 || deleteCalls.Load() != 1 || deletedID != "warmup-temp-12345" {
		t.Fatalf("unexpected RPC counts: start=%d send=%d delete=%d deletedID=%q",
			startCalls.Load(), sendCalls.Load(), deleteCalls.Load(), deletedID)
	}
	if !p.IsEphemeralWarmupCascade("warmup-temp-12345") {
		t.Fatalf("expected post-delete grace hiding to remain active")
	}
}
