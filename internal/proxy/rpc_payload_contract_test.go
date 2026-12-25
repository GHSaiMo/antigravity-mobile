package proxy

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func newContractMockProxy(t *testing.T, handler http.HandlerFunc) *Proxy {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	info := inspector.InstanceInfo{
		PID:       4200,
		Port:      port,
		CSRFToken: "contract-csrf-token",
		IsHealthy: true,
		Version:   "2.36.0",
	}
	disc := &stubDiscoverer{info: &info}
	p := NewProxy(disc)
	t.Cleanup(p.Shutdown)
	p.updateUpstream(info)
	return p
}

// TestHandleCreateCascade_OrdinarySessionExplicitlyClearsOrchestratorAndPermissions locks
// the field-level RPC contract of projects_create.go when creating ordinary (non-Orchestrator)
// cascades, even when upstream GetCascadeConfig / lastKnownCascadeConfig is polluted with
// Orchestrator planExecuteConfig, declarativeMixinConfig, and stale toolConfig permissions.
func TestHandleCreateCascade_OrdinarySessionExplicitlyClearsOrchestratorAndPermissions(t *testing.T) {
	testutil.TempHome(t)
	liveModels.invalidate()
	t.Cleanup(func() { liveModels.invalidate() })

	// Pollute last known config with Orchestrator & permission fields to verify explicit cleanup.
	pollutedCfg := []byte(`{
		"plannerConfig": {
			"planModel": "MODEL_PLACEHOLDER_M532",
			"modelName": "gemini-pro-orchestrator-neon-high",
			"planExecuteConfig": {"executionModel": "MODEL_PLACEHOLDER_M525"},
			"declarativeMixinConfig": {"tools": ["enter_plan_mode", "exit_plan_mode"]},
			"toolConfig": {
				"runCommand": {"autoRunCommands": true, "allowedCommands": ["rm -rf"]},
				"permissionConfig": {"autoApprove": true}
			}
		}
	}`)
	SetLastKnownCascadeConfig(pollutedCfg)
	t.Cleanup(func() { SetLastKnownCascadeConfig(nil) })

	var (
		mu            sync.Mutex
		nextSeq       int
		capturedStart map[string]interface{}
		capturedAnn   map[string]interface{}
		capturedSend  map[string]interface{}
		sendCalled    bool
	)

	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)

		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			nextSeq++
			capturedStart = body
			_ = json.NewEncoder(w).Encode(map[string]string{
				"cascadeId": "ordinary-cid-" + string(rune('0'+nextSeq)),
			})
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			capturedAnn = body
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			sendCalled = true
			capturedSend = body
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	cases := []struct {
		name               string
		req                CreateCascadeRequest
		wantModelEnum      string
		wantClaudeClamped  bool
		wantSendCalled     bool
		wantStartSource    string
		wantStartProjectID string
	}{
		{
			name: "ordinary Gemini session with prompt cleans Orchestrator & permissions",
			req: CreateCascadeRequest{
				ProjectID: "proj-alpha",
				Prompt:    "hello ordinary gemini",
				Model:     "gemini-4-neon-high",
			},
			wantModelEnum:      "MODEL_PLACEHOLDER_M532",
			wantClaudeClamped:  false,
			wantSendCalled:     true,
			wantStartSource:    "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT",
			wantStartProjectID: "proj-alpha",
		},
		{
			name: "ordinary Claude session clamps checkpoint limits and cleans Orchestrator",
			req: CreateCascadeRequest{
				Prompt: "hello ordinary claude",
				Model:  "claude-opus-5-5-high",
			},
			wantModelEnum:      "MODEL_PLACEHOLDER_M402",
			wantClaudeClamped:  true,
			wantSendCalled:     true,
			wantStartSource:    "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT",
			wantStartProjectID: "outside-of-project",
		},
		{
			name: "ordinary unknown custom model still strips Orchestrator and sets planExecute=false",
			req: CreateCascadeRequest{
				Prompt: "hello future unknown model",
				Model:  "brand-new-unknown-model-999",
			},
			wantModelEnum:      "",
			wantClaudeClamped:  false,
			wantSendCalled:     true,
			wantStartSource:    "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT",
			wantStartProjectID: "outside-of-project",
		},
		{
			name: "empty ordinary session clears annotations and cached Orchestrator/permissions",
			req: CreateCascadeRequest{
				ProjectID: "proj-empty",
				Prompt:    "",
				Model:     "gemini-4-neon-high",
			},
			wantModelEnum:      "MODEL_PLACEHOLDER_M532",
			wantClaudeClamped:  false,
			wantSendCalled:     false,
			wantStartSource:    "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT",
			wantStartProjectID: "proj-empty",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mu.Lock()
			capturedStart = nil
			capturedAnn = nil
			capturedSend = nil
			sendCalled = false
			mu.Unlock()
			SetLastKnownCascadeConfig(pollutedCfg)

			rawBody, _ := json.Marshal(tc.req)
			rec := httptest.NewRecorder()
			p.HandleCreateCascade(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", strings.NewReader(string(rawBody))))
			if rec.Code != http.StatusOK {
				t.Fatalf("HandleCreateCascade status=%d body=%s", rec.Code, rec.Body.String())
			}
			var createResp CreateCascadeResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &createResp); err != nil || createResp.CascadeID == "" {
				t.Fatalf("decode CreateCascadeResponse: %v body=%s", err, rec.Body.String())
			}
			cid := createResp.CascadeID

			mu.Lock()
			startBody := capturedStart
			annBody := capturedAnn
			sendBody := capturedSend
			didSend := sendCalled
			mu.Unlock()

			// 1. StartCascade field contract
			if startBody["source"] != tc.wantStartSource {
				t.Errorf("StartCascade.source = %v, want %q", startBody["source"], tc.wantStartSource)
			}
			if uris, ok := startBody["workspaceUris"].([]interface{}); !ok || len(uris) != 0 {
				t.Errorf("StartCascade.workspaceUris must be empty [] when projectEnvConfig is set, got %v", startBody["workspaceUris"])
			}
			envCfg, _ := startBody["projectEnvConfig"].(map[string]interface{})
			if envCfg["projectId"] != tc.wantStartProjectID {
				t.Errorf("StartCascade.projectEnvConfig.projectId = %v, want %q", envCfg["projectId"], tc.wantStartProjectID)
			}

			// 2. UpdateConversationAnnotations MUST explicitly clear planExecute=false with mergeAnnotations=true
			if annBody == nil {
				t.Fatal("expected UpdateConversationAnnotations RPC call")
			}
			if annBody["mergeAnnotations"] != true {
				t.Errorf("UpdateConversationAnnotations.mergeAnnotations = %v, want true", annBody["mergeAnnotations"])
			}
			annFields, _ := annBody["annotations"].(map[string]interface{})
			if annFields["planExecute"] != false {
				t.Errorf("ordinary session must explicitly set annotations.planExecute=false, got %v", annFields["planExecute"])
			}
			if IsCascadePlanExecute(cid) {
				t.Errorf("IsCascadePlanExecute(%s) = true, want false", cid)
			}
			if synced, ok := GetCascadePlanExecuteSynced(cid); !ok || synced {
				t.Errorf("GetCascadePlanExecuteSynced(%s) = (%v, %v), want (false, true)", cid, synced, ok)
			}

			// 3. SendUserCascadeMessage field contract
			if didSend != tc.wantSendCalled {
				t.Fatalf("sendCalled = %v, want %v", didSend, tc.wantSendCalled)
			}
			if didSend {
				cfgMap, _ := sendBody["cascadeConfig"].(map[string]interface{})
				pCfg, _ := cfgMap["plannerConfig"].(map[string]interface{})
				if _, hasPEC := pCfg["planExecuteConfig"]; hasPEC {
					t.Errorf("ordinary SendUserCascadeMessage must strip plannerConfig.planExecuteConfig, got %v", pCfg["planExecuteConfig"])
				}
				if _, hasMixin := pCfg["declarativeMixinConfig"]; hasMixin {
					t.Errorf("ordinary SendUserCascadeMessage must strip plannerConfig.declarativeMixinConfig, got %v", pCfg["declarativeMixinConfig"])
				}
				if tc.wantModelEnum != "" && pCfg["planModel"] != tc.wantModelEnum {
					t.Errorf("plannerConfig.planModel = %v, want %q", pCfg["planModel"], tc.wantModelEnum)
				}
				if toolCfg, ok := pCfg["toolConfig"].(map[string]interface{}); ok && len(toolCfg) > 0 {
					if _, hasRC := toolCfg["runCommand"]; hasRC {
						t.Errorf("ordinary SendUserCascadeMessage must strip stale plannerConfig.toolConfig.runCommand, got %v", toolCfg)
					}
					if _, hasPM := toolCfg["permissionConfig"]; hasPM {
						t.Errorf("ordinary SendUserCascadeMessage must strip stale plannerConfig.toolConfig.permissionConfig, got %v", toolCfg)
					}
				}
				if tc.wantClaudeClamped {
					cpCfg, _ := cfgMap["checkpointConfig"].(map[string]interface{})
					if limit, ok := getNumberAsInt(cpCfg["maxTokenLimit"]); !ok || limit != 160000 {
						t.Errorf("Claude checkpointConfig.maxTokenLimit = %v, want 160000", cpCfg["maxTokenLimit"])
					}
					if thresh, ok := getNumberAsInt(cpCfg["tokenThreshold"]); !ok || thresh != 50000 {
						t.Errorf("Claude checkpointConfig.tokenThreshold = %v, want 50000", cpCfg["tokenThreshold"])
					}
				}
				specMap, _ := sendBody["customAgentSpec"].(map[string]interface{})
				builtin, _ := specMap["builtinAgent"].(map[string]interface{})
				defAgent, _ := builtin["defaultAgent"].(map[string]interface{})
				if defAgent["planExecute"] != false {
					t.Errorf("ordinary SendUserCascadeMessage must set customAgentSpec.builtinAgent.defaultAgent.planExecute=false, got %+v", sendBody["customAgentSpec"])
				}
			} else {
				// Empty session cached model config must also be spotless.
				_, cachedCfg := GetCascadeModel(cid)
				if strings.Contains(string(cachedCfg), "planExecuteConfig") ||
					strings.Contains(string(cachedCfg), "declarativeMixinConfig") ||
					strings.Contains(string(cachedCfg), "autoRunCommands") {
					t.Errorf("empty ordinary session cached config still carries Orchestrator/permission residue: %s", string(cachedCfg))
				}
			}
		})
	}
}

// TestHandleCreateCascade_OrchestratorSessionEnablesPlanExecuteContract verifies the symmetric
// Orchestrator creation path sets annotations.planExecute=true, valid planExecuteConfig.executionModel,
// strips declarativeMixinConfig, and enables customAgentSpec.builtinAgent.defaultAgent.planExecute=true.
func TestHandleCreateCascade_OrchestratorSessionEnablesPlanExecuteContract(t *testing.T) {
	testutil.TempHome(t)
	liveModels.invalidate()
	t.Cleanup(func() { liveModels.invalidate() })

	var (
		mu           sync.Mutex
		capturedAnn  map[string]interface{}
		capturedSend map[string]interface{}
	)
	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			_, _ = w.Write([]byte(`{"cascadeId":"orch-create-cid-1"}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			capturedAnn = body
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			capturedSend = body
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	reqBody, _ := json.Marshal(CreateCascadeRequest{
		ProjectID: "proj-orch",
		Prompt:    "plan and execute refactor",
		Model:     "gemini-pro-orchestrator-neon-high",
	})
	rec := httptest.NewRecorder()
	p.HandleCreateCascade(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", strings.NewReader(string(reqBody))))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	mu.Lock()
	ann := capturedAnn
	send := capturedSend
	mu.Unlock()

	if ann["mergeAnnotations"] != true {
		t.Fatalf("expected mergeAnnotations=true, got %+v", ann)
	}
	if annFields, _ := ann["annotations"].(map[string]interface{}); annFields["planExecute"] != true {
		t.Fatalf("expected annotations.planExecute=true for Orchestrator session, got %+v", annFields)
	}
	cfgMap, _ := send["cascadeConfig"].(map[string]interface{})
	pCfg, _ := cfgMap["plannerConfig"].(map[string]interface{})
	pec, _ := pCfg["planExecuteConfig"].(map[string]interface{})
	if execModel, _ := pec["executionModel"].(string); strings.TrimSpace(execModel) == "" {
		t.Fatalf("expected non-empty planExecuteConfig.executionModel, got %+v", pCfg)
	}
	if _, hasMixin := pCfg["declarativeMixinConfig"]; hasMixin {
		t.Fatalf("expected declarativeMixinConfig stripped, got %+v", pCfg)
	}
	specMap, _ := send["customAgentSpec"].(map[string]interface{})
	builtin, _ := specMap["builtinAgent"].(map[string]interface{})
	defAgent, _ := builtin["defaultAgent"].(map[string]interface{})
	if defAgent["planExecute"] != true || defAgent["isInteractive"] != true || defAgent["surface"] != "AGENT_SURFACE_HUB" {
		t.Fatalf("unexpected Orchestrator customAgentSpec: %+v", send["customAgentSpec"])
	}
}

// TestConnectRPC_SendUserCascadeMessageFieldContract locks field-level rewrites, header stripping,
// non-builtin customAgentSpec preservation, and validation error codes on SendUserCascadeMessage.
func TestConnectRPC_SendUserCascadeMessageFieldContract(t *testing.T) {
	testutil.TempHome(t)
	liveModels.invalidate()
	t.Cleanup(func() { liveModels.invalidate() })

	var (
		mu              sync.Mutex
		capturedBody    map[string]interface{}
		capturedHeaders http.Header
	)
	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			capturedBody = body
			capturedHeaders = r.Header.Clone()
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{}`))
	})

	// Minimal valid 1x1 PNG bytes for media[] image validation.
	validPNG := base64.StdEncoding.EncodeToString([]byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	})

	t.Run("strips gateway fields/headers, drops duplicate images[], preserves non-builtin customAgentSpec", func(t *testing.T) {
		mu.Lock()
		capturedBody = nil
		capturedHeaders = nil
		mu.Unlock()

		payload := `{
			"cascadeId": "cid-contract-send-1",
			"text": "synthesized from legacy text field",
			"model": "gemini-4-neon-high",
			"draftScopeKey": "conv:cid-contract-send-1",
			"useCloudDraft": false,
			"draftRev": 1,
			"cascadeConfigRaw": "{\"plannerConfig\":{\"planExecuteConfig\":{\"executionModel\":\"MODEL_PLACEHOLDER_M525\"},\"toolConfig\":{\"runCommand\":{\"autoRunCommands\":true},\"permissionConfig\":{\"autoApprove\":true}}}}",
			"media": [{"mimeType":"image/png","inlineData":"` + validPNG + `"}],
			"images": [{"base64Data":"` + validPNG + `"}],
			"customAgentSpec": {"customProfile": {"id": "code-reviewer"}}
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer gw-secret-token")
		req.Header.Set("Proxy-Authorization", "Basic secret")
		req.Header.Set("X-Device-Token", "dev-secret-1")
		req.Header.Set("X-Auth-Token", "auth-secret-1")
		req.Header.Set("X-Admin-Token", "admin-secret-1")
		req.Header.Set("X-Antigravity-Model", "gemini-4-neon-high")
		req.Header.Set("X-Model", "gemini-4-neon-high")
		req.Header.Set("X-Client-Message-Id", "cmsg-contract-001")
		req.Header.Set("Idempotency-Key", "idem-contract-001")
		req.Header.Set("X-Mgy-Draft-Scope", "conv:cid-contract-send-1")
		req.Header.Set("X-Mgy-Hub-Token", "hub-secret-1")
		req.Header.Set("X-Mgy-E2EE-Device", "dev-e2ee-1")
		req.Header.Set("X-Gateway-Custom", "gw-custom")
		req.Header.Set("X-Relay-Node", "relay-hk-1")
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		req.Header.Set("X-Forwarded-Host", "r-demo.multigravity.app")
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("CF-Connecting-IP", "203.0.113.9")
		req.Header.Set("CF-Ray", "12345-HKG")
		req.Header.Set("Origin", "https://r-demo.multigravity.app")
		req.Header.Set("Referer", "https://r-demo.multigravity.app/chat")
		req.Header.Set("User-Agent", "Multigravity/108 CFNetwork/3826.400.120 Darwin/27.2.0")
		req.AddCookie(&http.Cookie{Name: "agy_dt", Value: "gw-cookie-secret"})
		req.AddCookie(&http.Cookie{Name: "mgy_lang", Value: "zh-CN"})
		req.AddCookie(&http.Cookie{Name: "csrfToken", Value: "native-csrf-ok"})
		req.Header.Set(headerSupersedesClientMsgID, "cmsg-old-001")
		req.Header.Set(headerSupersedesMsgID, "queue-old-001")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}

		mu.Lock()
		body := capturedBody
		hdrs := capturedHeaders
		mu.Unlock()

		for _, forbidden := range []string{"model", "cascadeConfigRaw", "draftScopeKey", "useCloudDraft", "draftRev", "images", "tags"} {
			if _, exists := body[forbidden]; exists {
				t.Errorf("forwarded SendUserCascadeMessage must strip %q, got %+v", forbidden, body)
			}
		}
		for _, forbiddenHdr := range []string{
			"Authorization", "Proxy-Authorization", "X-Device-Token", "X-Auth-Token", "X-Admin-Token",
			"X-Antigravity-Model", "X-Model", "X-Client-Message-Id", "Idempotency-Key",
			"X-Mgy-Draft-Scope", "X-Mgy-Hub-Token", "X-Mgy-E2EE-Device",
			"X-Gateway-Custom", "X-Relay-Node",
			"X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto",
			"CF-Connecting-IP", "CF-Ray",
			headerSupersedesClientMsgID, headerSupersedesMsgID,
		} {
			if hdrs.Get(forbiddenHdr) != "" {
				t.Errorf("forwarded headers must strip %q, got %q", forbiddenHdr, hdrs.Get(forbiddenHdr))
			}
		}
		if ua := hdrs.Get("User-Agent"); ua != "" {
			t.Errorf("mobile Multigravity User-Agent must be suppressed upstream, got %q", ua)
		}
		if gotOrigin := hdrs.Get("Origin"); !strings.HasPrefix(gotOrigin, "https://127.0.0.1:") && !strings.HasPrefix(gotOrigin, "http://127.0.0.1:") {
			t.Errorf("Origin must be normalized to loopback upstream, got %q", gotOrigin)
		}
		if gotRef := hdrs.Get("Referer"); !strings.HasPrefix(gotRef, "https://127.0.0.1:") && !strings.HasPrefix(gotRef, "http://127.0.0.1:") {
			t.Errorf("Referer must be normalized to loopback upstream, got %q", gotRef)
		}
		if gotCookie := hdrs.Get("Cookie"); strings.Contains(gotCookie, "agy_dt") || strings.Contains(gotCookie, "mgy_lang") || !strings.Contains(gotCookie, "csrfToken=native-csrf-ok") {
			t.Errorf("forwarded Cookie must strip agy_/mgy_ while keeping native csrfToken, got %q", gotCookie)
		}
		if body["clientMessageId"] != "cmsg-contract-001" {
			t.Errorf("clientMessageId = %v, want cmsg-contract-001", body["clientMessageId"])
		}
		items, _ := body["items"].([]interface{})
		if len(items) != 1 || items[0].(map[string]interface{})["text"] != "synthesized from legacy text field" {
			t.Errorf("expected synthesized items[] from legacy text, got %+v", body["items"])
		}
		// Non-builtin customAgentSpec must be preserved untouched.
		spec, _ := body["customAgentSpec"].(map[string]interface{})
		if prof, _ := spec["customProfile"].(map[string]interface{}); prof["id"] != "code-reviewer" {
			t.Errorf("non-builtin customAgentSpec was clobbered: %+v", spec)
		}
		// Polluted cascadeConfigRaw must have planExecuteConfig & toolConfig.runCommand stripped.
		cfg, _ := body["cascadeConfig"].(map[string]interface{})
		pCfg, _ := cfg["plannerConfig"].(map[string]interface{})
		if _, hasPEC := pCfg["planExecuteConfig"]; hasPEC {
			t.Errorf("planExecuteConfig must be stripped on regular model turn, got %+v", pCfg)
		}
		if toolCfg, ok := pCfg["toolConfig"].(map[string]interface{}); ok {
			if _, hasRC := toolCfg["runCommand"]; hasRC {
				t.Errorf("plannerConfig.toolConfig.runCommand must be stripped, got %+v", toolCfg)
			}
			if _, hasPC := toolCfg["permissionConfig"]; hasPC {
				t.Errorf("plannerConfig.toolConfig.permissionConfig must be stripped, got %+v", toolCfg)
			}
		}
	})

	t.Run("rejects empty cascadeId with structured X-Mgy-Error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(`{"text":"hello"}`))
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || rec.Header().Get(HeaderMgyError) != ErrCodeInvalidCascadeID {
			t.Fatalf("want 400 + %s, got %d hdr=%q", ErrCodeInvalidCascadeID, rec.Code, rec.Header().Get(HeaderMgyError))
		}
	})

	t.Run("rejects corrupt inline image with structured X-Mgy-Error", func(t *testing.T) {
		truncatedPNG := base64.StdEncoding.EncodeToString([]byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52, 0xff})
		payload := `{"cascadeId":"cid-bad-img","items":[{"text":"hi"}],"media":[{"mimeType":"image/png","inlineData":"` + truncatedPNG + `"}]}`
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || rec.Header().Get(HeaderMgyError) != ErrCodeInvalidImage {
			t.Fatalf("want 400 + %s, got %d hdr=%q body=%s", ErrCodeInvalidImage, rec.Code, rec.Header().Get(HeaderMgyError), rec.Body.String())
		}
	})
}

// TestConnectRPC_StartCascadeAndAnnotationsFieldContract locks source upgrading on StartCascade
// and legacy SetCascadeTrajectoryMetadata -> UpdateConversationAnnotations path/payload rewriting.
func TestConnectRPC_StartCascadeAndAnnotationsFieldContract(t *testing.T) {
	testutil.TempHome(t)

	var (
		mu           sync.Mutex
		capturedPath string
		capturedBody map[string]interface{}
		upstreamHits int
	)
	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/StartCascade") ||
			strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") ||
			strings.HasSuffix(r.URL.Path, "/SetCascadeTrajectoryMetadata") {
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			upstreamHits++
			capturedPath = r.URL.Path
			capturedBody = body
			mu.Unlock()
		}
		_, _ = w.Write([]byte(`{"cascadeId":"started-1"}`))
	})

	t.Run("StartCascade upgrades missing/unspecified source and preserves explicit source", func(t *testing.T) {
		for _, tc := range []struct {
			in   string
			want string
		}{
			{`{"workspaceUris":["file:///tmp/a"]}`, "CORTEX_TRAJECTORY_SOURCE_INTERACTIVE_CASCADE"},
			{`{"source":"CORTEX_TRAJECTORY_SOURCE_UNSPECIFIED"}`, "CORTEX_TRAJECTORY_SOURCE_INTERACTIVE_CASCADE"},
			{`{"source":"CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT"}`, "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT"},
		} {
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/StartCascade", strings.NewReader(tc.in)))
			if rec.Code != http.StatusOK {
				t.Fatalf("StartCascade(%s) status=%d", tc.in, rec.Code)
			}
			mu.Lock()
			gotSrc := capturedBody["source"]
			mu.Unlock()
			if gotSrc != tc.want {
				t.Errorf("StartCascade(%s) forwarded source=%v, want %q", tc.in, gotSrc, tc.want)
			}
		}
	})

	t.Run("legacy SetCascadeTrajectoryMetadata rewrites to UpdateConversationAnnotations", func(t *testing.T) {
		mu.Lock()
		capturedPath = ""
		capturedBody = nil
		mu.Unlock()

		req := httptest.NewRequest(
			http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/SetCascadeTrajectoryMetadata",
			strings.NewReader(`{"cascadeId":"cid-legacy-1","annotations":{"title":"Renamed Legacy","pinned":true}}`),
		)
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}

		mu.Lock()
		gotPath := capturedPath
		gotBody := capturedBody
		mu.Unlock()

		if gotPath != "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations" {
			t.Errorf("rewritten path = %q, want UpdateConversationAnnotations", gotPath)
		}
		if gotBody["mergeAnnotations"] != true {
			t.Errorf("expected mergeAnnotations=true, got %+v", gotBody)
		}
		ids, _ := gotBody["cascadeIds"].([]interface{})
		if len(ids) != 1 || ids[0] != "cid-legacy-1" {
			t.Errorf("expected normalized cascadeIds=[cid-legacy-1], got %+v", gotBody["cascadeIds"])
		}
	})

	t.Run("UpdateConversationAnnotations rejects invalid cascadeId and absorbs deleted tombstones", func(t *testing.T) {
		recBad := httptest.NewRecorder()
		p.ServeHTTP(recBad, httptest.NewRequest(
			http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
			strings.NewReader(`{"cascadeId":"../escape","annotations":{"title":"evil"}}`),
		))
		if recBad.Code != http.StatusBadRequest {
			t.Fatalf("invalid cascadeId status=%d, want 400", recBad.Code)
		}

		const deletedID = "cid-deleted-tombstone-1"
		RecordDeletedCascade(deletedID)
		t.Cleanup(func() { RemoveDeletedCascadeTombstone(deletedID) })

		mu.Lock()
		hitsBefore := upstreamHits
		mu.Unlock()

		recTomb := httptest.NewRecorder()
		p.ServeHTTP(recTomb, httptest.NewRequest(
			http.MethodPost,
			"/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations",
			strings.NewReader(`{"cascadeId":"`+deletedID+`","annotations":{"title":"ghost"}}`),
		))
		if recTomb.Code != http.StatusOK || strings.TrimSpace(recTomb.Body.String()) != "{}" {
			t.Fatalf("tombstone update status=%d body=%s, want 200 {}", recTomb.Code, recTomb.Body.String())
		}
		mu.Lock()
		hitsAfter := upstreamHits
		mu.Unlock()
		if hitsAfter != hitsBefore {
			t.Fatalf("deleted tombstone update must not hit upstream (hits %d -> %d)", hitsBefore, hitsAfter)
		}
	})
}

// TestConnectRPC_PayloadDriftResilienceContract locks compatibility when upstream ConnectRPC
// payloads add unknown future fields, alternate JSON scalar types (e.g. string maxTokens),
// executor error termination fields, subagents, or /btw side-question branches.
func TestConnectRPC_PayloadDriftResilienceContract(t *testing.T) {
	testutil.TempHome(t)
	liveModels.invalidate()
	t.Cleanup(func() { liveModels.invalidate() })

	recentBase := time.Now().UTC().Add(-5 * time.Minute)
	rootMod := recentBase.Format(time.RFC3339)
	subMod := recentBase.Add(time.Minute).Format(time.RFC3339)
	btwMod := recentBase.Add(2 * time.Minute).Format(time.RFC3339)
	errMod := recentBase.Add(3 * time.Minute).Format(time.RFC3339)
	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{
				"unknownFutureTopLevelField": {"nested": [1, 2, 3]},
				"trajectorySummaries": {
					"root-1": {
						"summary": "Parent Task",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 5,
						"lastModifiedTime": "` + rootMod + `",
						"annotations": {"sideQuestionCascadeIds": ["btw-1"], "sideQuestionTitles": {"btw-1": "Quick side check"}},
						"futureNestedObject": {"experimental": true}
					},
					"sub-1": {
						"summary": "Running Child Subagent",
						"status": "CASCADE_RUN_STATUS_RUNNING",
						"stepCount": 2,
						"lastModifiedTime": "` + subMod + `",
						"trajectoryMetadata": {"parentConversationId": "root-1", "nestingDepth": 1}
					},
					"btw-1": {
						"summary": "Quick side check",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"lastModifiedTime": "` + btwMod + `",
						"trajectoryMetadata": {"sourceMetadata": {"sideQuestion": true}}
					},
					"err-1": {
						"summary": "Executor Crashed",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 3,
						"lastModifiedTime": "` + errMod + `",
						"latestExecutorTerminationReason": "EXECUTOR_TERMINATION_REASON_ERROR"
					}
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
			_, _ = w.Write([]byte(`{
				"futureMetadata": {"rolloutBucket": 42},
				"response": {
					"defaultAgentModelId": "gemini-4-neon-high",
					"agentModelSorts": [{"displayName": "Recommended", "groups": [{"modelIds": ["gemini-4-neon-high", "gemini-3.8-flash-high", "claude-opus-5-5-high", "retired-unavail"]}]}],
					"models": {
						"gemini-4-neon-high": {"displayName": "Gemini 4 Neon (High)", "model": "MODEL_PLACEHOLDER_M532", "modelProvider": "MODEL_PROVIDER_GOOGLE", "recommended": true, "tagTitle": "Notice", "maxTokens": "1048576", "futureModelAttr": "ignored"},
						"gemini-3.8-flash-high": {"displayName": "Gemini 3.8 Flash (High)", "model": "MODEL_PLACEHOLDER_M318", "modelProvider": "MODEL_PROVIDER_GOOGLE", "recommended": true, "tagTitle": "Leaving Soon", "maxTokens": 1000000},
						"claude-opus-5-5-high": {"displayName": "Claude Opus 5.5 (High)", "model": "MODEL_PLACEHOLDER_M402", "modelProvider": "MODEL_PROVIDER_ANTHROPIC", "recommended": true, "maxTokens": 250000},
						"retired-unavail": {"displayName": "Unavailable Model", "model": "MODEL_PLACEHOLDER_M999", "modelProvider": "MODEL_PROVIDER_GOOGLE", "recommended": true, "tagTitle": "Unavailable"},
						"internal-debug": {"displayName": "Internal Debug", "model": "MODEL_PLACEHOLDER_M998", "modelProvider": "MODEL_PROVIDER_GOOGLE", "isInternal": true}
					}
				}
			}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// Register btw-1 as a known side-question branch so isSideQuestionTrajectoryMap matches consistently.
	defaultBtwTracker.record(BtwSideQuestionEntry{
		CascadeID:       "btw-1",
		ParentCascadeID: "root-1",
		Title:           "Quick side check",
	})
	t.Cleanup(func() { defaultBtwTracker.remove("btw-1") })

	// 1. Mobile/PWA /api/ GetAllCascadeTrajectories contract
	apiRec := httptest.NewRecorder()
	p.ServeHTTP(apiRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if apiRec.Code != http.StatusOK {
		t.Fatalf("/api/ GetAllCascadeTrajectories status=%d body=%s", apiRec.Code, apiRec.Body.String())
	}
	var apiResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(apiRec.Body.Bytes(), &apiResp); err != nil {
		t.Fatalf("decode /api/ summaries: %v", err)
	}
	if _, hasSub := apiResp.TrajectorySummaries["sub-1"]; hasSub {
		t.Errorf("internal subagent sub-1 must be filtered from summaries")
	}
	rootSummary := apiResp.TrajectorySummaries["root-1"]
	if rootSummary["status"] != "CASCADE_RUN_STATUS_RUNNING" || rootSummary["hasRunningSubagents"] != true {
		t.Errorf("running subagent must propagate running status to root-1, got %+v", rootSummary)
	}
	btwSummary := apiResp.TrajectorySummaries["btw-1"]
	if btwSummary == nil || btwSummary["isSideQuestion"] != true || btwSummary["branchParentId"] != "root-1" {
		t.Errorf("/api/ client must keep btw-1 with branch metadata, got %+v", btwSummary)
	}
	errSummary := apiResp.TrajectorySummaries["err-1"]
	if errSummary["hasError"] != true || errSummary["status"] != "CASCADE_RUN_STATUS_ERROR" {
		t.Errorf("EXECUTOR_TERMINATION_REASON_ERROR must promote hasError + ERROR status, got %+v", errSummary)
	}

	// 2. Desktop Workbench /exa.language_server_pb... GetAllCascadeTrajectories hides /btw branches
	deskRec := httptest.NewRecorder()
	p.ServeHTTP(deskRec, httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if deskRec.Code != http.StatusOK {
		t.Fatalf("desktop GetAllCascadeTrajectories status=%d", deskRec.Code)
	}
	var deskResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(deskRec.Body.Bytes(), &deskResp); err != nil {
		t.Fatalf("decode desktop summaries: %v", err)
	}
	if _, hasBtw := deskResp.TrajectorySummaries["btw-1"]; hasBtw {
		t.Errorf("Desktop Workbench variant must keep /btw side-question btw-1 filtered out")
	}

	// 3. /gateway/models payload drift contract
	modRec := httptest.NewRecorder()
	p.ServeHTTP(modRec, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
	if modRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/models status=%d body=%s", modRec.Code, modRec.Body.String())
	}
	var modResp ModelsResponse
	if err := json.Unmarshal(modRec.Body.Bytes(), &modResp); err != nil {
		t.Fatalf("decode /gateway/models: %v", err)
	}
	byID := map[string]ModelOption{}
	for _, m := range modResp.Models {
		byID[m.ID] = m
	}
	if neon, ok := byID["gemini-4-neon-high"]; !ok || neon.MaxTokens != 1048576 || neon.Tag != "" {
		t.Errorf("expected gemini-4-neon-high with string maxTokens=1048576 and stripped Notice tag, got %+v", neon)
	}
	if flash, ok := byID["gemini-3.8-flash-high"]; !ok || flash.MaxTokens != 1000000 || flash.Tag != "" {
		t.Errorf("expected Leaving Soon model selectable with stripped badge, got %+v", flash)
	}
	if _, hasUnavail := byID["retired-unavail"]; hasUnavail {
		t.Errorf("Unavailable model must be excluded from picker")
	}
	if _, hasInternal := byID["internal-debug"]; hasInternal {
		t.Errorf("isInternal model must be excluded from picker")
	}
}
