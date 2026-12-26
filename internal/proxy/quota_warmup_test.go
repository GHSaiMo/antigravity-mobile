package proxy

import (
	"context"
	"encoding/json"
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

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestRunQuotaWarmup_TargetsM527HidesAndDeletesCascade(t *testing.T) {
	testutil.TempHome(t)
	liveModels.invalidate()
	t.Cleanup(func() { liveModels.invalidate() })

	var (
		mu          sync.Mutex
		startCalls  atomic.Int32
		sendCalls   atomic.Int32
		pollCalls   atomic.Int32
		deleteCalls atomic.Int32
		startBody   map[string]interface{}
		sendBody    map[string]interface{}
		pollID      string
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
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			startBody = body
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			src, _ := body["source"].(string)
			if strings.TrimSpace(src) == "" || src == "CORTEX_TRAJECTORY_SOURCE_UNSPECIFIED" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"invalid_argument: CortexTrajectorySource is unspecified"}`))
				return
			}
			_, _ = w.Write([]byte(`{"cascadeId":"warmup-temp-12345"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			sendCalls.Add(1)
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			rawCfg, _ := json.Marshal(body["cascadeConfig"])
			mu.Lock()
			if p.IsEphemeralWarmupCascade("warmup-temp-12345") {
				wasHidden = true
			}
			sendBody = body
			gotModel = string(rawCfg)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			n := pollCalls.Add(1)
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			pollID, _ = body["cascadeId"].(string)
			mu.Unlock()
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
			mu.Lock()
			deletedID, _ = body["cascadeId"].(string)
			mu.Unlock()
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

	mu.Lock()
	gotStart := startBody
	gotSend := sendBody
	gotPollID := pollID
	gotModelStr := gotModel
	gotDeletedID := deletedID
	gotWasHidden := wasHidden
	mu.Unlock()

	// Lock StartCascade payload contract for Antigravity 2.43+ (explicit source, empty workspaceUris, outside-of-project).
	if gotStart["source"] != "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT" {
		t.Fatalf("StartCascade.source = %v, want CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT", gotStart["source"])
	}
	if uris, ok := gotStart["workspaceUris"].([]interface{}); !ok || len(uris) != 0 {
		t.Fatalf("StartCascade.workspaceUris = %v, want empty []", gotStart["workspaceUris"])
	}
	envCfg, _ := gotStart["projectEnvConfig"].(map[string]interface{})
	if envCfg["projectId"] != "outside-of-project" {
		t.Fatalf("StartCascade.projectEnvConfig.projectId = %v, want outside-of-project", envCfg["projectId"])
	}
	if _, ok := envCfg["defaultProjectEnvironment"].(map[string]interface{}); !ok {
		t.Fatalf("StartCascade.projectEnvConfig.defaultProjectEnvironment missing: %+v", envCfg)
	}
	if gotStart["requestedModel"] != "MODEL_PLACEHOLDER_M527" {
		t.Fatalf("StartCascade.requestedModel = %v, want MODEL_PLACEHOLDER_M527", gotStart["requestedModel"])
	}

	// Lock SendUserCascadeMessage payload contract: pinned M527 + explicit planExecute=false.
	if gotSend["cascadeId"] != "warmup-temp-12345" {
		t.Fatalf("SendUserCascadeMessage.cascadeId = %v, want warmup-temp-12345", gotSend["cascadeId"])
	}
	if !strings.Contains(gotModelStr, "MODEL_PLACEHOLDER_M527") {
		t.Fatalf("SendUserCascadeMessage cascadeConfig did not pin M527: %s", gotModelStr)
	}
	specMap, _ := gotSend["customAgentSpec"].(map[string]interface{})
	builtin, _ := specMap["builtinAgent"].(map[string]interface{})
	defAgent, _ := builtin["defaultAgent"].(map[string]interface{})
	if defAgent["planExecute"] != false {
		t.Fatalf("SendUserCascadeMessage must explicitly set customAgentSpec.builtinAgent.defaultAgent.planExecute=false, got %+v", gotSend["customAgentSpec"])
	}

	if gotPollID != "warmup-temp-12345" {
		t.Fatalf("GetCascadeTrajectory.cascadeId = %q, want warmup-temp-12345", gotPollID)
	}
	if !gotWasHidden {
		t.Fatalf("expected warmup cascade to be marked ephemeral/hidden before SendUserCascadeMessage")
	}
	if startCalls.Load() != 1 || sendCalls.Load() != 1 || deleteCalls.Load() != 1 || gotDeletedID != "warmup-temp-12345" {
		t.Fatalf("unexpected RPC counts: start=%d send=%d delete=%d deletedID=%q",
			startCalls.Load(), sendCalls.Load(), deleteCalls.Load(), gotDeletedID)
	}
	if !p.IsEphemeralWarmupCascade("warmup-temp-12345") {
		t.Fatalf("expected post-delete grace hiding to remain active")
	}
}

func TestRunQuotaWarmup_BrainDirNotEmptyRetryAndCancelOnTimeout(t *testing.T) {
	home := testutil.TempHome(t)
	liveModels.invalidate()
	t.Cleanup(func() { liveModels.invalidate() })

	const cid = "warmup-retry-98765"
	agDir := filepath.Join(home, ".gemini", "antigravity")
	brainDir := filepath.Join(agDir, "brain", cid)
	convDB := filepath.Join(agDir, "conversations", cid+".db")
	if err := os.MkdirAll(filepath.Join(brainDir, ".user_uploaded"), 0o755); err != nil {
		t.Fatalf("mkdir brain: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(convDB), 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(brainDir, ".user_uploaded", "tmp.bin"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write brain file: %v", err)
	}
	if err := os.WriteFile(convDB, []byte("db"), 0o600); err != nil {
		t.Fatalf("write conv db: %v", err)
	}

	var (
		cancelCalls atomic.Int32
		deleteCalls atomic.Int32
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeModelConfigData"):
			_, _ = w.Write([]byte(`{"clientModelConfigs":[{"label":"Gemini 4 Hydrogen (Low)","modelOrAlias":{"model":"MODEL_PLACEHOLDER_M527"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["source"] != "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"code":"invalid_argument","message":"invalid_argument: CortexTrajectorySource is unspecified"}`))
				return
			}
			_, _ = w.Write([]byte(`{"cascadeId":"` + cid + `"}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_RUNNING","trajectory":{"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT"}]}}`))
		case strings.HasSuffix(r.URL.Path, "/CancelCascadeInvocation"):
			cancelCalls.Add(1)
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory"):
			if deleteCalls.Add(1) == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"code":"internal","message":"unlinkat ` + brainDir + `: directory not empty"}`))
				return
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	parts := strings.Split(strings.TrimPrefix(srv.URL, "https://"), ":")
	port, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	p := NewProxy(inspector.NewInspector(time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		PID:        1002,
		Port:       port,
		CSRFToken:  "test-token",
		IsHealthy:  true,
		AppDataDir: agDir,
	})

	runCtx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	res, err := p.RunQuotaWarmup(runCtx, "gemini-4-hydrogen-low")
	if err == nil {
		t.Fatalf("expected timeout error from RunQuotaWarmup, got nil")
	}
	if !res.CleanupOK {
		t.Fatalf("expected CleanupOK=true after brain-dir retry, got %+v", res)
	}
	if cancelCalls.Load() != 1 {
		t.Fatalf("expected CancelCascadeInvocation to be called once on poll timeout, got %d", cancelCalls.Load())
	}
	if deleteCalls.Load() != 2 {
		t.Fatalf("expected DeleteCascadeTrajectory retry count=2, got %d", deleteCalls.Load())
	}
	if _, statErr := os.Stat(brainDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected brain dir %s to be removed, stat err=%v", brainDir, statErr)
	}
	if _, statErr := os.Stat(convDB); !os.IsNotExist(statErr) {
		t.Fatalf("expected residual conversation db %s to be removed, stat err=%v", convDB, statErr)
	}
}
