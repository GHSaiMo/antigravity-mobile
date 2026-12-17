package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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

	"antigravity-mobile/internal/testutil"
)

func readConnectRequestBody(r *http.Request) []byte {
	b, _ := io.ReadAll(r.Body)
	if len(b) >= 5 && (b[0] == 0 || b[0] == 1) {
		return b[5:]
	}
	return b
}

func TestCloudConversationsSyncReadAndZombieExemption(t *testing.T) {
	// Set up an isolated HOME with a real local conversation .db so filterDeletedZombieSummaries activates.
	tmpHome := testutil.TempHome(t)
	convDir := filepath.Join(tmpHome, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatal(err)
	}
	localID := "11111111-1111-4111-8111-111111111111"
	cloudID := "c0f5d598-e680-48c3-a2f6-268018c70cfb"
	if err := os.WriteFile(filepath.Join(convDir, localID+".db"), []byte("sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}

	cloudPushCh := make(chan map[string]interface{}, 4)
	doneCh := make(chan struct{})
	t.Cleanup(func() { close(doneCh) })

	var loadTrajectoryCalls int32
	var getCascadeTrajCloudCalls int32

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.Backend {
			case backendTypeRemoteAICode:
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":["cloud-proj-1"]}`))
			case backendTypeRemoteEnterprise:
				w.WriteHeader(http.StatusNotImplemented)
				_, _ = w.Write([]byte(`{"code":"unimplemented","message":"unimplemented"}`))
			case backendTypeRemoteControl:
				w.WriteHeader(http.StatusNotImplemented)
				_, _ = w.Write([]byte(`{"code":"unimplemented","message":"remote control backend unavailable"}`))
			default:
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":[]}`))
			}

		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			var req struct {
				IDs []string `json:"ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			projects := make([]map[string]interface{}, 0)
			for _, id := range req.IDs {
				if id == "cloud-proj-1" {
					projects = append(projects, map[string]interface{}{
						"id":   "cloud-proj-1",
						"name": "Cloud Workspace Alpha",
					})
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"projects": projects})

		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(readConnectRequestBody(r), &req)
			flusher, _ := w.(http.Flusher)
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)

			if req.Backend == backendTypeRemoteAICode {
				payload, _ := json.Marshal(map[string]interface{}{
					"updates": map[string]interface{}{
						cloudID: map[string]interface{}{
							"lastModifiedTime": "2026-12-05T02:11:26Z",
							"createdTime":      "2026-12-05T02:09:41Z",
							"trajectoryId":     cloudID,
							"status":           "CASCADE_RUN_STATUS_IDLE",
							"workspaces": []map[string]interface{}{
								{"workspaceFolderAbsoluteUri": "file:///home/antigravity"},
							},
							"annotations": map[string]interface{}{
								"title":            "Google Policy Region URL",
								"lastUserViewTime": "2026-12-05T02:11:28Z",
							},
							"trajectoryMetadata": map[string]interface{}{
								"workspaceUris": []string{"file:///home/antigravity"},
								"projectId":     "outside-of-project",
							},
							"cloud": true,
						},
					},
				})
				_, _ = w.Write(encodeConnectEnvelope(payload))
				if flusher != nil {
					flusher.Flush()
				}
				for {
					select {
					case frame := <-cloudPushCh:
						b, _ := json.Marshal(frame)
						_, _ = w.Write(encodeConnectEnvelope(b))
						if flusher != nil {
							flusher.Flush()
						}
					case <-r.Context().Done():
						return
					case <-doneCh:
						return
					}
				}
			}

			// Default local summaries stream
			payload, _ := json.Marshal(map[string]interface{}{
				"updates": map[string]interface{}{
					localID: map[string]interface{}{
						"summary":          "Local Task",
						"stepCount":        3,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-05T01:00:00Z",
					},
				},
			})
			_, _ = w.Write(encodeConnectEnvelope(payload))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneCh:
			}

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					localID: map[string]interface{}{
						"summary":          "Local Task",
						"stepCount":        3,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-05T01:00:00Z",
					},
				},
			})

		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == cloudID {
				atomic.AddInt32(&getCascadeTrajCloudCalls, 1)
				w.WriteHeader(http.StatusNotImplemented)
				_, _ = w.Write([]byte(`{"code":"unimplemented","message":"unimplemented: cloudproxy: GetConversation: unimplemented"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"status":        "CASCADE_RUN_STATUS_IDLE",
				"numTotalSteps": 1,
				"trajectory": map[string]interface{}{
					"cascadeId": req.CascadeID,
					"steps": []map[string]interface{}{
						{"type": "CORTEX_STEP_TYPE_USER_INPUT", "userInput": map[string]interface{}{"userResponse": "hello local"}},
					},
				},
			})

		case strings.HasSuffix(r.URL.Path, "/GetConversationMetadata"):
			var req struct {
				ConversationID string `json:"conversationId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.ConversationID != cloudID {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"metadata": map[string]interface{}{
					"createdAt":     "2026-12-05T02:09:41Z",
					"workspaceUris": []string{"file:///home/antigravity"},
					"projectId":     "outside-of-project",
				},
				"numSteps":     4,
				"trajectoryId": "traj-cloud-1",
			})

		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectorySteps"):
			var req struct {
				CascadeID  string `json:"cascadeId"`
				StepOffset int    `json:"stepOffset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID != cloudID {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			// Simulate 2-page pagination: offset 0 -> 2 steps, offset 2 -> 2 steps.
			var page []map[string]interface{}
			switch req.StepOffset {
			case 0:
				page = []map[string]interface{}{
					{
						"type":   "CORTEX_STEP_TYPE_USER_INPUT",
						"status": "CORTEX_STEP_STATUS_DONE",
						"userInput": map[string]interface{}{
							"userResponse": "谷歌查看政策地区网址是什么",
						},
					},
					{
						"type":   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
						"status": "CORTEX_STEP_STATUS_DONE",
						"plannerResponse": map[string]interface{}{
							"thinking": "checking policy region url",
						},
					},
				}
			case 2:
				page = []map[string]interface{}{
					{
						"type":   "CORTEX_STEP_TYPE_SEARCH_WEB",
						"status": "CORTEX_STEP_STATUS_DONE",
					},
					{
						"type":   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
						"status": "CORTEX_STEP_STATUS_DONE",
						"plannerResponse": map[string]interface{}{
							"response": "https://policies.google.com/country-association-form",
						},
					},
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"steps": page})

		case strings.HasSuffix(r.URL.Path, "/LoadTrajectory"):
			var req struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.CascadeID == cloudID {
				atomic.AddInt32(&loadTrajectoryCalls, 1)
			}
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"file does not exist"}`))

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	// Wait until both local and remote cloud summaries are merged into summariesHub.
	deadline := time.Now().Add(4 * time.Second)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && snap[localID] != nil && snap[cloudID] != nil && p.CloudBackend() == backendTypeRemoteAICode {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for cloud summary merge: snap=%d cloudBackend=%q", len(snap), p.CloudBackend())
		}
		time.Sleep(15 * time.Millisecond)
	}

	// 1. Verify GetAllCascadeTrajectories returns the cloud conversation with proper fields & exemptions.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	p.handleGetAllCascadeTrajectories(rec, req, port, "tok")
	if rec.Code != http.StatusOK {
		t.Fatalf("handleGetAllCascadeTrajectories status=%d body=%s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if listResp.TrajectorySummaries[localID] == nil {
		t.Fatalf("expected local conversation %s in list", localID)
	}
	cloudSum := listResp.TrajectorySummaries[cloudID]
	if cloudSum == nil {
		t.Fatalf("expected cloud conversation %s in list (zombie or draft filter dropped it!)", cloudID)
	}
	if cloudFlag, _ := cloudSum["cloud"].(bool); !cloudFlag {
		t.Fatalf("expected cloud=true on cloud summary, got %+v", cloudSum)
	}
	if wsName, _ := cloudSum["workspaceName"].(string); wsName != "Chat" {
		t.Fatalf("expected cloud pure chat workspaceName=Chat (not antigravity), got %q", wsName)
	}
	if summ, _ := cloudSum["summary"].(string); summ != "Google Policy Region URL" {
		t.Fatalf("expected backfilled summary from annotations.title, got %q", summ)
	}

	// 2. Fetch full trajectory for the cloud conversation — must use GetConversationMetadata + paged GetCascadeTrajectorySteps.
	traj, err := p.fetchUpstreamTrajectoryWithContext(context.Background(), cloudID, port, "tok")
	if err != nil {
		t.Fatalf("fetchUpstreamTrajectoryWithContext(cloud) failed: %v", err)
	}
	if len(traj.Trajectory.Steps) != 4 || traj.NumTotalSteps != 4 {
		t.Fatalf("expected 4 stitched cloud steps, got len=%d numTotal=%d", len(traj.Trajectory.Steps), traj.NumTotalSteps)
	}
	if traj.Trajectory.Summary != "Google Policy Region URL" {
		t.Fatalf("expected hydrated cloud title, got %q", traj.Trajectory.Summary)
	}
	if atomic.LoadInt32(&loadTrajectoryCalls) != 0 {
		t.Fatalf("LoadTrajectory should never be called for cloud conversations, got %d calls", loadTrajectoryCalls)
	}
	if atomic.LoadInt32(&getCascadeTrajCloudCalls) != 0 {
		t.Fatalf("expected fast-path skipping GetCascadeTrajectory 501 for known cloud ID, got %d calls", getCascadeTrajCloudCalls)
	}

	// 3. Verify handleGetCascadeTrajectoryRPC serves the synthesized cloud trajectory with HTTP 200.
	rpcRec := httptest.NewRecorder()
	rpcReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory",
		strings.NewReader(fmt.Sprintf(`{"cascadeId":%q}`, cloudID)))
	p.handleGetCascadeTrajectoryRPC(rpcRec, rpcReq, port, "tok")
	if rpcRec.Code != http.StatusOK {
		t.Fatalf("handleGetCascadeTrajectoryRPC(cloud) status=%d body=%s", rpcRec.Code, rpcRec.Body.String())
	}

	// 4. Verify cloud project discovery returns cloud-proj-1 with IsCloud=true and does not leak /home/antigravity.
	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects failed: %v", err)
	}
	foundCloudProj := false
	for _, prj := range projects {
		if prj.Name == "antigravity" && strings.Contains(prj.URI, "/home/antigravity") {
			t.Fatalf("cloud sandbox home /home/antigravity leaked into projects list: %+v", prj)
		}
		if prj.ID == "cloud-proj-1" {
			foundCloudProj = true
			if !prj.IsCloud || prj.Backend != backendTypeRemoteAICode || prj.Name != "Cloud Workspace Alpha" {
				t.Fatalf("unexpected cloud project metadata: %+v", prj)
			}
		}
	}
	if !foundCloudProj {
		t.Fatalf("expected cloud-proj-1 in GetProjects, got %+v", projects)
	}

	// 5. Verify live delete frame on cloud stream removes cloudID while preserving localID.
	cloudPushCh <- map[string]interface{}{
		"deletes": []string{cloudID},
	}
	delDeadline := time.Now().Add(3 * time.Second)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && snap[localID] != nil && snap[cloudID] == nil {
			break
		}
		if time.Now().After(delDeadline) {
			t.Fatalf("timed out waiting for cloud delete frame to remove %s", cloudID)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func TestCloudTrajectoryFallbackOnCold501(t *testing.T) {
	cloudID := "cold-501-cloud-cascade"
	var getTrajHits int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			atomic.AddInt32(&getTrajHits, 1)
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"unimplemented: cloudproxy: GetConversation: unimplemented"}`))
		case strings.HasSuffix(r.URL.Path, "/GetConversationMetadata"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"numSteps":1,"trajectoryId":"cold-traj"}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectorySteps"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"hi cloud"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	// Cold call before summariesHub has seen cloudID: hits 501 once, learns cloudID, falls back cleanly.
	resp, err := p.fetchUpstreamTrajectoryWithContext(context.Background(), cloudID, port, "tok")
	if err != nil {
		t.Fatalf("cold 501 fallback failed: %v", err)
	}
	if len(resp.Trajectory.Steps) != 1 || !p.IsCloudCascade(cloudID) {
		t.Fatalf("expected 1 step and cloudID learned, got steps=%d isCloud=%v", len(resp.Trajectory.Steps), p.IsCloudCascade(cloudID))
	}
	if atomic.LoadInt32(&getTrajHits) != 1 {
		t.Fatalf("expected exactly 1 initial GetCascadeTrajectory attempt, got %d", getTrajHits)
	}
}

func TestHandleCreateCascadeCloudPayloads(t *testing.T) {
	var mu sync.Mutex
	var capturedStart []map[string]interface{}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			capturedStart = append(capturedStart, body)
			idx := len(capturedStart)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"cascadeId": fmt.Sprintf("cloud-new-%d", idx)})
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	// Case 1: Pure cloud conversation (outside-of-project -> must omit projectEnvConfig, set backend=BACKEND_TYPE_REMOTE_AICODE)
	req1 := httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", bytes.NewBufferString(`{"cloud":true,"projectId":"outside-of-project"}`))
	rec1 := httptest.NewRecorder()
	p.HandleCreateCascade(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("pure cloud create status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	if !p.IsCloudCascade("cloud-new-1") {
		t.Fatalf("expected cloud-new-1 to be registered as cloud cascade immediately")
	}

	// Case 2: Cloud project conversation -> must set backend AND projectEnvConfig.projectId
	req2 := httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", bytes.NewBufferString(`{"cloud":true,"projectId":"cloud-proj-42","workspaceUri":"cloud://project/cloud-proj-42"}`))
	rec2 := httptest.NewRecorder()
	p.HandleCreateCascade(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("cloud project create status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(capturedStart) != 2 {
		t.Fatalf("expected 2 StartCascade calls, got %d", len(capturedStart))
	}
	if capturedStart[0]["backend"] != backendTypeRemoteAICode {
		t.Fatalf("pure cloud backend=%v, want %s", capturedStart[0]["backend"], backendTypeRemoteAICode)
	}
	if _, hasEnv := capturedStart[0]["projectEnvConfig"]; hasEnv {
		t.Fatalf("pure cloud chat should omit projectEnvConfig, got %+v", capturedStart[0]["projectEnvConfig"])
	}
	if capturedStart[1]["backend"] != backendTypeRemoteAICode {
		t.Fatalf("cloud project backend=%v, want %s", capturedStart[1]["backend"], backendTypeRemoteAICode)
	}
	envCfg, _ := capturedStart[1]["projectEnvConfig"].(map[string]interface{})
	if envCfg == nil || envCfg["projectId"] != "cloud-proj-42" {
		t.Fatalf("expected projectEnvConfig.projectId=cloud-proj-42, got %+v", capturedStart[1]["projectEnvConfig"])
	}
}

func TestCloudBackendSurvivesZeroFrameIdleEOFAndTransientProbeFailure(t *testing.T) {
	origBase := reactiveRetryBaseDelay.Swap(20 * time.Millisecond)
	origMax := reactiveRetryMaxDelay.Swap(60 * time.Millisecond)
	origIdle := remoteCloudAvailableIdleDelay.Swap(30 * time.Millisecond)
	t.Cleanup(func() {
		reactiveRetryBaseDelay.Store(origBase)
		reactiveRetryMaxDelay.Store(origMax)
		remoteCloudAvailableIdleDelay.Store(origIdle)
	})

	var aiCodeProbeCalls int32
	var enterpriseProbeCalls int32
	var aiCodeStreamCalls int32
	closeFirstIdleStream := make(chan struct{})
	doneCh := make(chan struct{})
	t.Cleanup(func() { close(doneCh) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.Backend {
			case backendTypeRemoteAICode:
				n := atomic.AddInt32(&aiCodeProbeCalls, 1)
				if n == 1 {
					// Transient 503 during startup
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte(`{"code":"unavailable","message":"starting up"}`))
					return
				}
				if n == 2 {
					// Warmup failed_precondition right after account switch
					w.WriteHeader(http.StatusPreconditionFailed)
					_, _ = w.Write([]byte(`{"code":"failed_precondition","message":"auth warming"}`))
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":[]}`))
			case backendTypeRemoteEnterprise:
				atomic.AddInt32(&enterpriseProbeCalls, 1)
				w.WriteHeader(http.StatusNotImplemented)
				_, _ = w.Write([]byte(`{"code":"unimplemented"}`))
			default:
				w.WriteHeader(http.StatusNotImplemented)
				_, _ = w.Write([]byte(`{"code":"unimplemented"}`))
			}

		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(readConnectRequestBody(r), &req)
			flusher, _ := w.(http.Flusher)

			if req.Backend == backendTypeRemoteAICode {
				n := atomic.AddInt32(&aiCodeStreamCalls, 1)
				if n == 1 {
					// Attempt 1: stays open long enough for availTimer (0 frames / 0 cloud convs), then EOF!
					w.Header().Set("Content-Type", "application/connect+json")
					w.WriteHeader(http.StatusOK)
					if flusher != nil {
						flusher.Flush()
					}
					select {
					case <-closeFirstIdleStream:
					case <-r.Context().Done():
					case <-doneCh:
					}
					return
				}
				if n == 2 {
					// Attempt 2: transient HTTP 503 on reconnect
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte(`{"code":"unavailable"}`))
					return
				}
				// Attempt 3: succeeds and stays open with a cloud summary
				w.Header().Set("Content-Type", "application/connect+json")
				w.WriteHeader(http.StatusOK)
				payload := []byte(`{"updates":{"cloud-recovered-1":{"summary":"Recovered Cloud","cloud":true,"status":"CASCADE_RUN_STATUS_IDLE"}}}`)
				_, _ = w.Write(encodeConnectEnvelope(payload))
				if flusher != nil {
					flusher.Flush()
				}
				select {
				case <-r.Context().Done():
				case <-doneCh:
				}
				return
			}

			// Local stream
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"local-1":{"summary":"Local","status":"CASCADE_RUN_STATUS_IDLE"}}}`)))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneCh:
			}

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	// 1. Wait for retried ListProjects probe + idle stream timer to mark cloud available.
	deadline := time.Now().Add(3 * time.Second)
	for p.CloudBackend() != backendTypeRemoteAICode {
		if time.Now().After(deadline) {
			t.Fatalf("expected CloudBackend=%s after transient probe recovery, got %q (probeCalls=%d, streamCalls=%d)",
				backendTypeRemoteAICode, p.CloudBackend(), atomic.LoadInt32(&aiCodeProbeCalls), atomic.LoadInt32(&aiCodeStreamCalls))
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Permanent 501 backend must have stopped after a single probe (no retry spam).
	if got := atomic.LoadInt32(&enterpriseProbeCalls); got != 1 {
		t.Fatalf("expected permanent unimplemented backend to probe once, got %d", got)
	}

	// 2. Drop the 0-frame idle stream with EOF. Cloud availability must survive AND stream must reconnect.
	close(closeFirstIdleStream)

	deadline = time.Now().Add(3 * time.Second)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && snap["cloud-recovered-1"] != nil && atomic.LoadInt32(&aiCodeStreamCalls) >= 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected cloud stream to reconnect after 0-frame EOF & 503: cloudBackend=%q streamCalls=%d",
				p.CloudBackend(), atomic.LoadInt32(&aiCodeStreamCalls))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := p.CloudBackend(); got != backendTypeRemoteAICode {
		t.Fatalf("expected CloudBackend to remain %s after 0-frame idle EOF + reconnect, got %q", backendTypeRemoteAICode, got)
	}
}

func TestCloudBackendDisablesOnPermanentStreamErrorAndBlocksLateTimer(t *testing.T) {
	origBase := reactiveRetryBaseDelay.Swap(20 * time.Millisecond)
	origIdle := remoteCloudAvailableIdleDelay.Swap(40 * time.Millisecond)
	t.Cleanup(func() {
		reactiveRetryBaseDelay.Store(origBase)
		remoteCloudAvailableIdleDelay.Store(origIdle)
	})

	var streamCalls int32
	doneCh := make(chan struct{})
	t.Cleanup(func() { close(doneCh) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Backend == backendTypeRemoteAICode {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":[]}`))
				return
			}
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented"}`))

		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(readConnectRequestBody(r), &req)
			flusher, _ := w.(http.Flusher)
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			if req.Backend == backendTypeRemoteAICode {
				atomic.AddInt32(&streamCalls, 1)
				// Connect EndStream frame (flag=2) with permission_denied
				errPayload := []byte(`{"error":{"code":"permission_denied","message":"no cloud access"}}`)
				env := encodeConnectEnvelope(errPayload)
				env[0] = 2
				_, _ = w.Write(env)
				if flusher != nil {
					flusher.Flush()
				}
				return
			}
			_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"local-1":{"summary":"Local","status":"CASCADE_RUN_STATUS_IDLE"}}}`)))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneCh:
			}

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&streamCalls) < 1 {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for remote stream attempt")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// Give enough time to verify no reconnect loop and late availTimer cannot resurrect cloud.
	time.Sleep(120 * time.Millisecond)

	if got := atomic.LoadInt32(&streamCalls); got != 1 {
		t.Fatalf("expected permanent stream error not to retry, got %d stream calls", got)
	}
	if got := p.CloudBackend(); got != "" {
		t.Fatalf("expected CloudBackend empty after permanent permission_denied, got %q", got)
	}

	// Simulate a late availTimer callback racing with the same runGen — must be ignored.
	p.summariesHub.mu.Lock()
	gen := p.summariesHub.runGen
	p.summariesHub.mu.Unlock()
	p.summariesHub.setRemoteBackendAvailable(p, port, gen, backendTypeRemoteAICode, true)
	if got := p.CloudBackend(); got != "" {
		t.Fatalf("late setRemoteBackendAvailable(true) resurrected permanently unsupported backend: %q", got)
	}
}

func TestBuildProjectsListMergesCloudMetadataOverOfficialProjectAndCountsAnnotationProjectID(t *testing.T) {
	tmpHome, _, _, _ := setupIsolatedProjectActivityEnv(t)

	// Pre-seed app_storage.json with two cloud project IDs and one local project ID so
	// fetchOfficialProjects runs BEFORE fetchCloudProjects and inserts them into byID first.
	appStorageDir := filepath.Join(tmpHome, ".config", "Antigravity")
	if err := os.MkdirAll(appStorageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	projectsOrder, _ := json.Marshal([]string{"cloud-virtual-1", "cloud-sandbox-2", "local-proj-1"})
	appStorageBytes, _ := json.Marshal(map[string]interface{}{
		"projectsOrder": string(projectsOrder),
	})
	if err := os.WriteFile(filepath.Join(appStorageDir, "app_storage.json"), appStorageBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	localDir := filepath.Join(tmpHome, "repo-local")
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	localURI := normalizeURI(localDir)

	doneCh := make(chan struct{})
	t.Cleanup(func() { close(doneCh) })

	tsCloud1 := "2026-12-13T11:34:49Z"
	tsCloud2 := "2026-12-13T11:35:10Z"
	tsMoved := "2026-12-13T11:36:00Z"

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Backend == backendTypeRemoteAICode {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":["cloud-virtual-1","cloud-sandbox-2"]}`))
				return
			}
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented"}`))

		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			var req struct {
				IDs []string `json:"ids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			var projects []map[string]interface{}
			for _, id := range req.IDs {
				switch id {
				case "cloud-virtual-1":
					projects = append(projects, map[string]interface{}{
						"id":   "cloud-virtual-1",
						"name": "Cloud Virtual Alpha",
					})
				case "cloud-sandbox-2":
					projects = append(projects, map[string]interface{}{
						"id":   "cloud-sandbox-2",
						"name": "Cloud Sandbox Beta",
						"projectResources": map[string]interface{}{
							"resources": []map[string]interface{}{
								{"folderUri": "file:///home/antigravity"},
							},
						},
					})
				case "local-proj-1":
					projects = append(projects, map[string]interface{}{
						"id":   "local-proj-1",
						"name": "Local Repo",
						"projectResources": map[string]interface{}{
							"resources": []map[string]interface{}{
								{"folderUri": localURI},
							},
						},
					})
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"projects": projects})

		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(readConnectRequestBody(r), &req)
			flusher, _ := w.(http.Flusher)
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)

			if req.Backend == backendTypeRemoteAICode {
				payload, _ := json.Marshal(map[string]interface{}{
					"updates": map[string]interface{}{
						// Cloud conversation with projectId ONLY in annotations.projectId
						"cloud-conv-ann-1": map[string]interface{}{
							"summary":          "Cloud Ann Only",
							"cloud":            true,
							"status":           "CASCADE_RUN_STATUS_IDLE",
							"lastModifiedTime": tsCloud1,
							"annotations":      map[string]interface{}{"projectId": "cloud-virtual-1"},
							"trajectoryMetadata": map[string]interface{}{
								"workspaceUris": []string{"file:///home/antigravity"},
							},
						},
						// Second cloud conversation with trajectoryMetadata.projectId
						"cloud-conv-meta-2": map[string]interface{}{
							"summary":          "Cloud Meta",
							"cloud":            true,
							"status":           "CASCADE_RUN_STATUS_IDLE",
							"lastModifiedTime": tsCloud2,
							"trajectoryMetadata": map[string]interface{}{
								"projectId":     "cloud-virtual-1",
								"workspaceUris": []string{"file:///home/antigravity"},
							},
						},
					},
				})
				_, _ = w.Write(encodeConnectEnvelope(payload))
				if flusher != nil {
					flusher.Flush()
				}
				select {
				case <-r.Context().Done():
				case <-doneCh:
				}
				return
			}

			// Local stream:
			// 1) local-moved-to-cloud: originally local-proj-1, moved via annotations.projectId -> cloud-sandbox-2
			// 2) local-moved-outside: originally local-proj-1, moved via annotations.projectId -> outside-of-project
			payload, _ := json.Marshal(map[string]interface{}{
				"updates": map[string]interface{}{
					"local-moved-to-cloud": map[string]interface{}{
						"summary":          "Moved to Cloud Sandbox",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": tsMoved,
						"annotations":      map[string]interface{}{"projectId": "cloud-sandbox-2"},
						"trajectoryMetadata": map[string]interface{}{
							"projectId":     "local-proj-1",
							"workspaceUris": []string{localURI},
						},
					},
					"local-moved-outside": map[string]interface{}{
						"summary":          "Moved Outside",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": tsMoved,
						"annotations":      map[string]interface{}{"projectId": "outside-of-project"},
						"trajectoryMetadata": map[string]interface{}{
							"projectId":     "local-proj-1",
							"workspaceUris": []string{localURI},
						},
					},
				},
			})
			_, _ = w.Write(encodeConnectEnvelope(payload))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneCh:
			}

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	deadline := time.Now().Add(3 * time.Second)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && p.CloudBackend() == backendTypeRemoteAICode && snap["cloud-conv-ann-1"] != nil && snap["local-moved-to-cloud"] != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for local+cloud summariesHub snapshots (cloudBackend=%q)", p.CloudBackend())
		}
		time.Sleep(15 * time.Millisecond)
	}

	projects, err := p.buildProjectsList(port, "tok")
	if err != nil {
		t.Fatalf("buildProjectsList failed: %v", err)
	}

	byID := make(map[string]ProjectItem, len(projects))
	for _, prj := range projects {
		byID[prj.ID] = prj
	}

	c1, ok := byID["cloud-virtual-1"]
	if !ok {
		t.Fatalf("missing cloud-virtual-1 in projects: %+v", projects)
	}
	if !c1.IsCloud || c1.IsVirtual || c1.Backend != backendTypeRemoteAICode {
		t.Fatalf("cloud-virtual-1 lost cloud metadata after merge: %+v", c1)
	}
	if c1.URI != "cloud://project/cloud-virtual-1" {
		t.Fatalf("cloud-virtual-1 URI=%q, want cloud://project/cloud-virtual-1", c1.URI)
	}
	if c1.SessionCount != 2 {
		t.Fatalf("cloud-virtual-1 SessionCount=%d, want 2 (1 annotations.projectId + 1 trajectoryMetadata.projectId)", c1.SessionCount)
	}

	c2, ok := byID["cloud-sandbox-2"]
	if !ok {
		t.Fatalf("missing cloud-sandbox-2 in projects: %+v", projects)
	}
	if !c2.IsCloud || c2.IsVirtual || c2.Backend != backendTypeRemoteAICode {
		t.Fatalf("cloud-sandbox-2 lost cloud metadata after merge: %+v", c2)
	}
	if c2.URI != "cloud://project/cloud-sandbox-2" || isCloudSandboxHomeURI(c2.Path) {
		t.Fatalf("cloud-sandbox-2 should replace sandbox home URI/path, got URI=%q Path=%q", c2.URI, c2.Path)
	}
	if c2.SessionCount != 1 {
		t.Fatalf("cloud-sandbox-2 SessionCount=%d, want 1 (moved via annotations.projectId)", c2.SessionCount)
	}

	loc, ok := byID["local-proj-1"]
	if !ok {
		t.Fatalf("missing local-proj-1 in projects: %+v", projects)
	}
	if loc.IsCloud {
		t.Fatalf("local-proj-1 should not be marked IsCloud: %+v", loc)
	}
	if loc.SessionCount != 0 {
		t.Fatalf("local-proj-1 SessionCount=%d, want 0 (both chats moved out via annotations.projectId)", loc.SessionCount)
	}
}

func TestExtractRealSessionActivityHonorsAnnotationsProjectID(t *testing.T) {
	ts := "2026-12-13T12:00:00Z"

	// 1. annotations.projectId present while trajectoryMetadata.projectId is empty
	var itemAnnOnly upstreamTrajectorySummaryItem
	if err := json.Unmarshal([]byte(`{
		"lastModifiedTime": "`+ts+`",
		"annotations": {"projectId": "cloud-p1"},
		"trajectoryMetadata": {"workspaceUris": ["file:///home/antigravity"]}
	}`), &itemAnnOnly); err != nil {
		t.Fatal(err)
	}
	pid, uris, activeTime, ok := extractRealSessionActivity("c1", itemAnnOnly, nil)
	if !ok || pid != "cloud-p1" || len(uris) != 0 || activeTime.IsZero() {
		t.Fatalf("expected cloud-p1 from annotations.projectId, got ok=%v pid=%q uris=%v ts=%v", ok, pid, uris, activeTime)
	}

	// 2. annotations.projectId overrides stale trajectoryMetadata.projectId
	var itemMoved upstreamTrajectorySummaryItem
	if err := json.Unmarshal([]byte(`{
		"lastModifiedTime": "`+ts+`",
		"annotations": {"projectId": "target-p2"},
		"trajectoryMetadata": {"projectId": "old-p1", "workspaceUris": ["file:///tmp/old"]}
	}`), &itemMoved); err != nil {
		t.Fatal(err)
	}
	pid, _, _, ok = extractRealSessionActivity("c2", itemMoved, nil)
	if !ok || pid != "target-p2" {
		t.Fatalf("expected target-p2 override, got ok=%v pid=%q", ok, pid)
	}

	// 3. annotations.projectId = outside-of-project excludes stale projectId & workspaceUris
	var itemOutside upstreamTrajectorySummaryItem
	if err := json.Unmarshal([]byte(`{
		"lastModifiedTime": "`+ts+`",
		"annotations": {"projectId": "outside-of-project"},
		"trajectoryMetadata": {"projectId": "old-p1", "workspaceUris": ["file:///tmp/old"]}
	}`), &itemOutside); err != nil {
		t.Fatal(err)
	}
	if pid, uris, _, ok := extractRealSessionActivity("c3", itemOutside, nil); ok {
		t.Fatalf("expected moved outside-of-project chat to be excluded, got pid=%q uris=%v", pid, uris)
	}
}

func TestCloudBackendSurvivesExtendedWarmupPreconditionAndNudgeWake(t *testing.T) {
	origBase := reactiveRetryBaseDelay.Swap(15 * time.Millisecond)
	origMax := reactiveRetryMaxDelay.Swap(60 * time.Millisecond)
	origPrecondMax := remoteProbePreconditionMaxDelay.Swap(5 * time.Second)
	origWakeMin := remoteProbeWakeMinInterval.Swap(10 * time.Millisecond)
	origIdle := remoteCloudAvailableIdleDelay.Swap(25 * time.Millisecond)
	t.Cleanup(func() {
		reactiveRetryBaseDelay.Store(origBase)
		reactiveRetryMaxDelay.Store(origMax)
		remoteProbePreconditionMaxDelay.Store(origPrecondMax)
		remoteProbeWakeMinInterval.Store(origWakeMin)
		remoteCloudAvailableIdleDelay.Store(origIdle)
	})

	var aiCodeProbeCalls int32
	var enterpriseProbeCalls int32
	var cloudReady int32
	doneCh := make(chan struct{})
	t.Cleanup(func() { close(doneCh) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			switch req.Backend {
			case backendTypeRemoteAICode:
				atomic.AddInt32(&aiCodeProbeCalls, 1)
				if atomic.LoadInt32(&cloudReady) == 0 {
					w.WriteHeader(http.StatusPreconditionFailed)
					_, _ = w.Write([]byte(`{"code":"failed_precondition","message":"cloud proxy warming up"}`))
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":["cloud-proj-warmed"]}`))
			case backendTypeRemoteEnterprise:
				atomic.AddInt32(&enterpriseProbeCalls, 1)
				w.WriteHeader(http.StatusNotImplemented)
				_, _ = w.Write([]byte(`{"code":"unimplemented"}`))
			default:
				w.WriteHeader(http.StatusNotImplemented)
				_, _ = w.Write([]byte(`{"code":"unimplemented"}`))
			}

		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"projects":[{"id":"cloud-proj-warmed","name":"Warmed Cloud Project"}]}`))

		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(readConnectRequestBody(r), &req)
			flusher, _ := w.(http.Flusher)
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			if req.Backend == backendTypeRemoteAICode {
				payload := []byte(`{"updates":{"cloud-warmed-1":{"summary":"Warmed Cloud Chat","cloud":true,"status":"CASCADE_RUN_STATUS_IDLE","trajectoryMetadata":{"projectId":"cloud-proj-warmed"}}}}`)
				_, _ = w.Write(encodeConnectEnvelope(payload))
			} else {
				_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"local-1":{"summary":"Local","status":"CASCADE_RUN_STATUS_IDLE"}}}`)))
			}
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneCh:
			}

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	// Wait until more than the old 2-retry limit of failed_precondition probes have occurred,
	// proving the coordinator no longer gives up permanently during multi-minute warmup.
	deadline := time.Now().Add(3 * time.Second)
	for atomic.LoadInt32(&aiCodeProbeCalls) < 5 {
		if time.Now().After(deadline) {
			t.Fatalf("expected >=5 failed_precondition probe attempts, got %d", atomic.LoadInt32(&aiCodeProbeCalls))
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := p.CloudBackend(); got != "" {
		t.Fatalf("expected CloudBackend empty while warming up, got %q", got)
	}

	// Simulate Antigravity finishing its ~3-minute cloud warmup while the probe goroutine
	// is sleeping on a long backoff (5s), then trigger a client pull-to-refresh on /gateway/projects.
	atomic.StoreInt32(&cloudReady, 1)
	nudgeAt := time.Now()
	rec := httptest.NewRecorder()
	p.HandleProjects(rec, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleProjects status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Cloud backend and summary must recover almost immediately via NudgeRemoteProbe (well below 5s backoff).
	recoverDeadline := nudgeAt.Add(1500 * time.Millisecond)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && p.CloudBackend() == backendTypeRemoteAICode && snap["cloud-warmed-1"] != nil {
			break
		}
		if time.Now().After(recoverDeadline) {
			t.Fatalf("timed out waiting for immediate NudgeRemoteProbe recovery (elapsed=%v, cloudBackend=%q, probeCalls=%d)",
				time.Since(nudgeAt), p.CloudBackend(), atomic.LoadInt32(&aiCodeProbeCalls))
		}
		time.Sleep(15 * time.Millisecond)
	}

	// Permanent 501 backend must still have stopped after a single probe even after nudges.
	if got := atomic.LoadInt32(&enterpriseProbeCalls); got != 1 {
		t.Fatalf("expected permanent 501 enterprise backend to stay at 1 probe, got %d", got)
	}
}

func TestCloudBackendRecoversFromStreamFailedPreconditionWithoutPermanentLockout(t *testing.T) {
	origBase := reactiveRetryBaseDelay.Swap(15 * time.Millisecond)
	origMax := reactiveRetryMaxDelay.Swap(50 * time.Millisecond)
	origPrecondMax := remoteProbePreconditionMaxDelay.Swap(60 * time.Millisecond)
	origIdle := remoteCloudAvailableIdleDelay.Swap(25 * time.Millisecond)
	t.Cleanup(func() {
		reactiveRetryBaseDelay.Store(origBase)
		reactiveRetryMaxDelay.Store(origMax)
		remoteProbePreconditionMaxDelay.Store(origPrecondMax)
		remoteCloudAvailableIdleDelay.Store(origIdle)
	})

	var streamCalls int32
	doneCh := make(chan struct{})
	t.Cleanup(func() { close(doneCh) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Backend == backendTypeRemoteAICode {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":[]}`))
				return
			}
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented"}`))

		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(readConnectRequestBody(r), &req)
			flusher, _ := w.(http.Flusher)

			if req.Backend == backendTypeRemoteAICode {
				n := atomic.AddInt32(&streamCalls, 1)
				if n == 1 {
					// Attempt 1: Connect EndStream frame (flag=2) with failed_precondition
					w.Header().Set("Content-Type", "application/connect+json")
					w.WriteHeader(http.StatusOK)
					env := encodeConnectEnvelope([]byte(`{"error":{"code":"failed_precondition","message":"cloud auth warming"}}`))
					env[0] = 2
					_, _ = w.Write(env)
					if flusher != nil {
						flusher.Flush()
					}
					return
				}
				if n == 2 {
					// Attempt 2: HTTP 412 failed_precondition
					w.WriteHeader(http.StatusPreconditionFailed)
					_, _ = w.Write([]byte(`{"code":"failed_precondition","message":"cloud auth still warming"}`))
					return
				}
				// Attempt 3: succeeds
				w.Header().Set("Content-Type", "application/connect+json")
				w.WriteHeader(http.StatusOK)
				payload := []byte(`{"updates":{"cloud-stream-precond-recovered":{"summary":"Recovered After Precondition","cloud":true,"status":"CASCADE_RUN_STATUS_IDLE"}}}`)
				_, _ = w.Write(encodeConnectEnvelope(payload))
				if flusher != nil {
					flusher.Flush()
				}
				select {
				case <-r.Context().Done():
				case <-doneCh:
				}
				return
			}

			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"local-1":{"summary":"Local","status":"CASCADE_RUN_STATUS_IDLE"}}}`)))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneCh:
			}

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	deadline := time.Now().Add(3 * time.Second)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && p.CloudBackend() == backendTypeRemoteAICode && snap["cloud-stream-precond-recovered"] != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected cloud stream to recover after failed_precondition frames (streamCalls=%d, cloudBackend=%q)",
				atomic.LoadInt32(&streamCalls), p.CloudBackend())
		}
		time.Sleep(15 * time.Millisecond)
	}
	if got := atomic.LoadInt32(&streamCalls); got < 3 {
		t.Fatalf("expected >=3 stream attempts through both failed_precondition errors, got %d", got)
	}
}

func TestRemoteControlBackendIsNotSubscribedAndOfflineMirrorFilteredFromWatcher(t *testing.T) {
	t.Setenv("MGY_INCLUDE_REMOTE_CONTROL", "")
	t.Setenv("MULTIGRAVITY_INCLUDE_REMOTE_CONTROL", "")
	var rcListCalls int32
	var rcStreamCalls int32
	doneCh := make(chan struct{})
	t.Cleanup(func() { close(doneCh) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Backend == backendTypeRemoteControl {
				atomic.AddInt32(&rcListCalls, 1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":["peer-proj-1"]}`))
				return
			}
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"unimplemented"}`))

		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(readConnectRequestBody(r), &req)
			flusher, _ := w.(http.Flusher)
			if req.Backend == backendTypeRemoteControl {
				atomic.AddInt32(&rcStreamCalls, 1)
				w.Header().Set("Content-Type", "application/connect+json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"peer-cas-1":{"summary":"Peer Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":138}}}`)))
				if flusher != nil {
					flusher.Flush()
				}
				return
			}
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"local-cas-1":{"summary":"Local Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":12},"offline-rc-1":{"summary":"Cached Peer Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":138,"offlineRemoteControlCache":true}}}`)))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneCh:
			}

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"local-cas-1":{"summary":"Local Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":12},"offline-rc-1":{"summary":"Cached Peer Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":138,"offlineRemoteControlCache":true}}}`))

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	deadline := time.Now().Add(2 * time.Second)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && snap["local-cas-1"] != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for local summary hub ready")
		}
		time.Sleep(15 * time.Millisecond)
	}
	// Give remote coordinator a brief moment to ensure BACKEND_TYPE_REMOTE_CONTROL is never probed.
	time.Sleep(80 * time.Millisecond)

	if got := atomic.LoadInt32(&rcListCalls); got != 0 {
		t.Fatalf("expected 0 ListProjects probes for BACKEND_TYPE_REMOTE_CONTROL, got %d", got)
	}
	if got := atomic.LoadInt32(&rcStreamCalls); got != 0 {
		t.Fatalf("expected 0 JetboxSubscribeToSummaries streams for BACKEND_TYPE_REMOTE_CONTROL, got %d", got)
	}

	wSnap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot failed: %v", err)
	}
	if _, ok := wSnap.Summaries["local-cas-1"]; !ok {
		t.Fatalf("expected local-cas-1 in watcher snapshot")
	}
	if _, leaked := wSnap.Summaries["offline-rc-1"]; leaked {
		t.Fatalf("expected offlineRemoteControlCache mirror offline-rc-1 to be excluded from watcher snapshot")
	}
	if _, leaked := wSnap.Summaries["peer-cas-1"]; leaked {
		t.Fatalf("expected peer-cas-1 from BACKEND_TYPE_REMOTE_CONTROL to never enter watcher snapshot")
	}
}

func TestRemoteControlBackendOptInEnvEnablesSubscriptionAndProtectsFromZombieEviction(t *testing.T) {
	t.Setenv("MGY_INCLUDE_REMOTE_CONTROL", "1")
	t.Setenv("MULTIGRAVITY_INCLUDE_REMOTE_CONTROL", "")

	var rcListCalls int32
	var rcStreamCalls int32
	doneCh := make(chan struct{})
	t.Cleanup(func() { close(doneCh) })

	const (
		localUUID  = "11111111-2222-4333-8444-555555555555"
		peerUUID   = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
		offlineUID = "99999999-8888-4777-8666-555555555555"
	)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Backend == backendTypeRemoteControl {
				atomic.AddInt32(&rcListCalls, 1)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"projectIds":["peer-proj-gb14"]}`))
				return
			}
			w.WriteHeader(http.StatusNotImplemented)
			_, _ = w.Write([]byte(`{"code":"unimplemented","message":"unimplemented"}`))

		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			_ = json.Unmarshal(readConnectRequestBody(r), &req)
			flusher, _ := w.(http.Flusher)
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			if req.Backend == backendTypeRemoteControl {
				atomic.AddInt32(&rcStreamCalls, 1)
				_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"` + peerUUID + `":{"summary":"Googlebook Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":24,"lastModifiedTime":"2026-01-01T00:00:00Z","trajectoryMetadata":{"environmentId":"gb14-env-9988"}},"` + offlineUID + `":{"summary":"Offline Cached Peer","status":"CASCADE_RUN_STATUS_IDLE","stepCount":10,"offlineRemoteControlCache":true}}}`)))
			} else {
				_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"` + localUUID + `":{"summary":"Local Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":12,"lastModifiedTime":"2026-01-01T00:00:00Z"}}}`)))
			}
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneCh:
			}

		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + localUUID + `":{"summary":"Local Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":12}}}`))

		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	// Prepare a fake local conversations dir containing ONLY localUUID (so peerUUID is missing on disk).
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	convDir := filepath.Join(tmpHome, ".gemini", "antigravity", "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(convDir, localUUID+".pb"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write local pb: %v", err)
	}

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	deadline := time.Now().Add(3 * time.Second)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && snap[localUUID] != nil && snap[peerUUID] != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for opted-in BACKEND_TYPE_REMOTE_CONTROL sync (rcList=%d rcStream=%d)",
				atomic.LoadInt32(&rcListCalls), atomic.LoadInt32(&rcStreamCalls))
		}
		time.Sleep(15 * time.Millisecond)
	}

	if !p.IsRemoteControlCascade(peerUUID) {
		t.Fatalf("expected IsRemoteControlCascade(%s)=true", peerUUID)
	}
	if p.IsCloudCascade(peerUUID) {
		t.Fatalf("expected IsCloudCascade(%s)=false for Remote Control peer cascade", peerUUID)
	}
	if p.IsRemoteControlCascade(localUUID) {
		t.Fatalf("expected IsRemoteControlCascade(%s)=false for local cascade", localUUID)
	}

	wSnap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot failed: %v", err)
	}
	if _, ok := wSnap.Summaries[localUUID]; !ok {
		t.Fatalf("expected local cascade in watcher snapshot")
	}
	if _, ok := wSnap.Summaries[peerUUID]; !ok {
		t.Fatalf("expected opted-in active Remote Control cascade %s to survive zombie filtering and appear in watcher snapshot", peerUUID)
	}
	if _, leaked := wSnap.Summaries[offlineUID]; leaked {
		t.Fatalf("expected offlineRemoteControlCache mirror %s to stay excluded even when opted in", offlineUID)
	}
}
