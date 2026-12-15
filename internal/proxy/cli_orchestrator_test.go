package proxy

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func newFakeTypedLSProxy(t *testing.T, info inspector.InstanceInfo, handler http.HandlerFunc) *Proxy {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	info.Port = port
	info.IsHealthy = true
	if info.CSRFToken == "" {
		info.CSRFToken = "test-token"
	}
	disc := &dynamicDiscoverer{}
	p := NewProxy(disc)
	t.Cleanup(p.Shutdown)
	p.shortClient = srv.Client()
	p.mediumClient = srv.Client()
	p.longClient = srv.Client()
	p.transport = srv.Client().Transport.(*http.Transport)
	disc.mu.Lock()
	infoCopy := info
	disc.cur = &infoCopy
	disc.mu.Unlock()
	p.updateUpstream(info)
	return p
}

const testOrchAvailableModelsJSON = `{
	"response": {
		"defaultAgentModelId": "gemini-4-neon-high",
		"agentModelSorts": [{
			"displayName": "Recommended",
			"groups": [{
				"modelIds": [
					"gemini-4-neon-high",
					"gemini-4-neon-medium",
					"gemini-4-hydrogen-high",
					"claude-opus-5-5-high",
					"gemini-pro-orchestrator-neon",
					"gemini-pro-orchestrator",
					"gemini-pro-orchestrator-argon"
				]
			}]
		}],
		"models": {
			"gemini-4-neon-high": {"displayName":"Gemini 4 Neon (High)","model":"MODEL_PLACEHOLDER_M532","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true},
			"gemini-4-neon-medium": {"displayName":"Gemini 4 Neon (Medium)","model":"MODEL_PLACEHOLDER_M533","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true},
			"gemini-4-hydrogen-high": {"displayName":"Gemini 4 Hydrogen (High)","model":"MODEL_PLACEHOLDER_M525","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true},
			"claude-opus-5-5-high": {"displayName":"Claude Opus 5.5 (High)","model":"MODEL_PLACEHOLDER_M402","modelProvider":"MODEL_PROVIDER_ANTHROPIC","recommended":true,"supportsImages":true,"supportsThinking":true},
			"gemini-pro-orchestrator-neon": {"displayName":"Orchestrator (Neon)","model":"MODEL_PLACEHOLDER_M537","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New"},
			"gemini-pro-orchestrator": {"displayName":"Orchestrator (Carbon)","model":"MODEL_PLACEHOLDER_M667","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New"},
			"gemini-pro-orchestrator-argon": {"displayName":"Orchestrator (Argon)","model":"MODEL_PLACEHOLDER_M681","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New"}
		}
	}
}`

const testOrchMendelFlagsJSON = `{
	"experimentConfig": {
		"experiments": [
			{"keyString":"enable-orchestrator-model-selection","disabled":false},
			{"keyString":"orchestrator-model-roles","disabled":false,"string":"{\"orchestrators\":[\"gemini-4-neon\",\"claude-opus-5-5\"],\"executors\":[\"gemini-4-hydrogen\"]}"}
		]
	}
}`

func TestCLIUpstream_PreservesBareServerManagedOrchestratorAndSkipsPlanExecuteConfig(t *testing.T) {
	resetLiveModels(t)
	home := testutil.TempHome(t)

	var (
		mu              sync.Mutex
		startPayloads   []map[string]interface{}
		annPayloads     []map[string]interface{}
		sendPayloads    []map[string]interface{}
		jetboxPayloads  []map[string]interface{}
	)

	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		PID:        4101,
		Version:    "2.41.1",
		AppDataDir: filepath.Join(home, ".gemini", "antigravity-cli"),
		IsCLI:      true,
	}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
			_, _ = w.Write([]byte(testOrchAvailableModelsJSON))
		case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
			_, _ = w.Write([]byte(testOrchMendelFlagsJSON))
		case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
			_, _ = w.Write([]byte(`{"userStatus":{"email":"cli-user@example.com"}}`))
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			startPayloads = append(startPayloads, body)
			id := "cli-orch-cas-" + string(rune('0'+len(startPayloads)))
			mu.Unlock()
			_, _ = w.Write([]byte(`{"cascadeId":"` + id + `"}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			annPayloads = append(annPayloads, body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			sendPayloads = append(sendPayloads, body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/JetboxWriteState"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			jetboxPayloads = append(jetboxPayloads, body)
			mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	if !p.IsCLIUpstream() {
		t.Fatal("expected IsCLIUpstream() == true")
	}

	// 1. GET /gateway/models?refresh=1 must expose unexpanded bare Orchestrator rows
	//    and suppress OrchestratorExecutorOptions even when Mendel flags are enabled.
	modRec := httptest.NewRecorder()
	p.HandleModels(modRec, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
	if modRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/models = %d body=%s", modRec.Code, modRec.Body.String())
	}
	var modResp ModelsResponse
	if err := json.Unmarshal(modRec.Body.Bytes(), &modResp); err != nil {
		t.Fatalf("unmarshal /gateway/models: %v", err)
	}
	if modResp.Defaults["orchestrator"] != "gemini-pro-orchestrator-neon" {
		t.Fatalf("CLI orchestrator default = %q, want gemini-pro-orchestrator-neon", modResp.Defaults["orchestrator"])
	}
	if len(modResp.OrchestratorExecutorOptions) != 0 || modResp.OrchestratorExecutorModel != "" {
		t.Fatalf("CLI must omit Orchestrator executor picker, got opts=%d model=%q",
			len(modResp.OrchestratorExecutorOptions), modResp.OrchestratorExecutorModel)
	}
	gotOrch := idsOf(modResp.Models, "orchestrator")
	wantOrch := []string{"gemini-pro-orchestrator-neon", "gemini-pro-orchestrator", "gemini-pro-orchestrator-argon"}
	if strings.Join(gotOrch, ",") != strings.Join(wantOrch, ",") {
		t.Fatalf("CLI orchestrator options = %v, want %v", gotOrch, wantOrch)
	}
	for _, m := range modResp.Models {
		if m.ID == "gemini-pro-orchestrator-neon" && m.Enum != "MODEL_PLACEHOLDER_M537" {
			t.Fatalf("bare Orchestrator (Neon) enum = %q, want MODEL_PLACEHOLDER_M537", m.Enum)
		}
	}

	// 2. CreateConversation with bare anchor AND with legacy cached synthetic "-high" ID:
	//    both must send MODEL_PLACEHOLDER_M537, omit planExecuteConfig, and omit planExecute.
	for idx, reqModel := range []string{"gemini-pro-orchestrator-neon", "gemini-pro-orchestrator-neon-high"} {
		body, _ := json.Marshal(CreateCascadeRequest{
			Prompt: "implement feature",
			Model:  reqModel,
		})
		rec := httptest.NewRecorder()
		p.HandleCreateCascade(rec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", bytes.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("create[%d] (%s) status=%d body=%s", idx, reqModel, rec.Code, rec.Body.String())
		}
	}

	mu.Lock()
	if len(startPayloads) != 2 || len(annPayloads) != 2 || len(sendPayloads) != 2 {
		t.Fatalf("unexpected RPC counts: start=%d ann=%d send=%d", len(startPayloads), len(annPayloads), len(sendPayloads))
	}
	for i := 0; i < 2; i++ {
		if startPayloads[i]["requestedModel"] != "MODEL_PLACEHOLDER_M537" {
			t.Errorf("create[%d] StartCascade.requestedModel = %v, want MODEL_PLACEHOLDER_M537", i, startPayloads[i]["requestedModel"])
		}
		anns, _ := annPayloads[i]["annotations"].(map[string]interface{})
		if _, hasPE := anns["planExecute"]; hasPE {
			t.Errorf("create[%d] CLI bare Orchestrator must omit annotations.planExecute, got %+v", i, anns)
		}
		cfg, _ := sendPayloads[i]["cascadeConfig"].(map[string]interface{})
		pCfg, _ := cfg["plannerConfig"].(map[string]interface{})
		if pCfg["planModel"] != "MODEL_PLACEHOLDER_M537" {
			t.Errorf("create[%d] planModel = %v, want MODEL_PLACEHOLDER_M537", i, pCfg["planModel"])
		}
		rm, _ := pCfg["requestedModel"].(map[string]interface{})
		if rm["model"] != "MODEL_PLACEHOLDER_M537" {
			t.Errorf("create[%d] requestedModel.model = %v, want MODEL_PLACEHOLDER_M537", i, rm["model"])
		}
		if pCfg["modelName"] != "gemini-pro-orchestrator-neon" {
			t.Errorf("create[%d] modelName = %v, want gemini-pro-orchestrator-neon", i, pCfg["modelName"])
		}
		if _, hasPEC := pCfg["planExecuteConfig"]; hasPEC {
			t.Errorf("create[%d] CLI must NOT inject planExecuteConfig, got %+v", i, pCfg["planExecuteConfig"])
		}
		specMap, _ := sendPayloads[i]["customAgentSpec"].(map[string]interface{})
		builtin, _ := specMap["builtinAgent"].(map[string]interface{})
		defAgent, _ := builtin["defaultAgent"].(map[string]interface{})
		if _, hasPE := defAgent["planExecute"]; hasPE {
			t.Errorf("create[%d] CLI bare Orchestrator must omit customAgentSpec...planExecute, got %+v", i, defAgent)
		}
	}
	mu.Unlock()

	// 3. SendUserCascadeMessage self-heals a pre-fix broken CLI cascade whose cascadeConfig
	//    still carried planModel=M532 + planExecuteConfig={executionModel: M525} with no explicit model field.
	staleCID := "cli-stale-broken-cas"
	t.Cleanup(func() {
		SetCascadeModel(staleCID, "", nil)
		SetCascadePlanExecute(staleCID, false)
	})
	staleReq := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{
			"cascadeId": "`+staleCID+`",
			"items": [{"text": "continue"}],
			"cascadeConfig": {
				"plannerConfig": {
					"planModel": "MODEL_PLACEHOLDER_M532",
					"requestedModel": {"model": "MODEL_PLACEHOLDER_M532"},
					"modelName": "gemini-pro-orchestrator-neon-high",
					"planExecuteConfig": {"executionModel": "MODEL_PLACEHOLDER_M525"}
				}
			}
		}`))
	staleReq.Header.Set("Content-Type", "application/json")
	staleRec := httptest.NewRecorder()
	p.ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusOK {
		t.Fatalf("self-heal send status=%d body=%s", staleRec.Code, staleRec.Body.String())
	}

	mu.Lock()
	healedSend := sendPayloads[len(sendPayloads)-1]
	healedAnn := annPayloads[len(annPayloads)-1]
	mu.Unlock()

	healedCfg, _ := healedSend["cascadeConfig"].(map[string]interface{})
	healedPCfg, _ := healedCfg["plannerConfig"].(map[string]interface{})
	if healedPCfg["planModel"] != "MODEL_PLACEHOLDER_M537" {
		t.Fatalf("self-healed planModel = %v, want MODEL_PLACEHOLDER_M537", healedPCfg["planModel"])
	}
	if _, hasPEC := healedPCfg["planExecuteConfig"]; hasPEC {
		t.Fatalf("self-healed send must strip planExecuteConfig, got %+v", healedPCfg["planExecuteConfig"])
	}
	if specMap, _ := healedSend["customAgentSpec"].(map[string]interface{}); specMap != nil {
		if builtin, _ := specMap["builtinAgent"].(map[string]interface{}); builtin != nil {
			if defAgent, _ := builtin["defaultAgent"].(map[string]interface{}); defAgent != nil {
				if _, hasPE := defAgent["planExecute"]; hasPE {
					t.Fatalf("self-healed send must omit customAgentSpec...planExecute, got %+v", defAgent)
				}
			}
		}
	}
	if healedAnnFields, _ := healedAnn["annotations"].(map[string]interface{}); healedAnnFields["planExecute"] != false {
		t.Fatalf("self-healed send must clear stale annotations.planExecute=false, got %+v", healedAnnFields)
	}
	if recModel, _ := GetCascadeModel(staleCID); recModel != "gemini-pro-orchestrator-neon" {
		t.Fatalf("self-healed cached cascade model = %q, want gemini-pro-orchestrator-neon", recModel)
	}

	// 4. JetboxWriteState with cached synthetic ID normalizes to M537 without planExecuteConfig.
	jCID := "cli-jetbox-cas"
	t.Cleanup(func() { SetCascadeModel(jCID, "", nil) })
	jReq := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/JetboxWriteState",
		strings.NewReader(`{"appState":{"lastSelectedAgentModel":"gemini-pro-orchestrator-neon-high"}}`))
	jReq.Header.Set("Content-Type", "application/json")
	jReq.Header.Set("X-Cascade-Id", jCID)
	jRec := httptest.NewRecorder()
	p.ServeHTTP(jRec, jReq)
	if jRec.Code != http.StatusOK {
		t.Fatalf("JetboxWriteState status=%d body=%s", jRec.Code, jRec.Body.String())
	}
	mu.Lock()
	lastJetbox := jetboxPayloads[len(jetboxPayloads)-1]
	mu.Unlock()
	appState, _ := lastJetbox["appState"].(map[string]interface{})
	if appState["lastSelectedAgentModel"] != "MODEL_PLACEHOLDER_M537" {
		t.Fatalf("CLI JetboxWriteState forwarded lastSelectedAgentModel = %v, want MODEL_PLACEHOLDER_M537", appState["lastSelectedAgentModel"])
	}
	cachedModel, cachedCfg := GetCascadeModel(jCID)
	if cachedModel != "gemini-pro-orchestrator-neon" {
		t.Fatalf("CLI JetboxWriteState cached model = %q, want gemini-pro-orchestrator-neon", cachedModel)
	}
	if strings.Contains(string(cachedCfg), "planExecuteConfig") {
		t.Fatalf("CLI JetboxWriteState cached config must not contain planExecuteConfig: %s", string(cachedCfg))
	}
}

func TestCLIUpstream_ResolveActiveModel_PreservesBareAnchorAcrossWorkerSteps(t *testing.T) {
	resetLiveModels(t)

	// Official CLI session: planner M537 followed by server-managed worker M669 (gemini-flash-worker-agy).
	officialResp := &upstreamTrajectoryResp{}
	officialResp.Trajectory.CascadeID = "cli-worker-cas-1"
	officialResp.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M537"}}`)},
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M669"}}`)},
	}
	if got, _ := resolveActiveModelForMode(officialResp, false); got != "gemini-pro-orchestrator-neon" {
		t.Fatalf("CLI M537+M669 resolveActiveModel = %q, want gemini-pro-orchestrator-neon", got)
	}

	// Pre-fix broken CLI session with M532 + planExecuteConfig -> collapses to bare gemini-pro-orchestrator-neon.
	preFixResp := &upstreamTrajectoryResp{}
	preFixResp.Trajectory.CascadeID = "cli-worker-cas-2"
	preFixResp.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M532","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"}}}`)},
	}
	if got, _ := resolveActiveModelForMode(preFixResp, false); got != "gemini-pro-orchestrator-neon" {
		t.Fatalf("CLI pre-fix planExecute resolveActiveModel = %q, want gemini-pro-orchestrator-neon", got)
	}
}

func TestDesktopNoMendel_BareOrchestratorPassesThroughWithoutDowngrade(t *testing.T) {
	resetLiveModels(t)
	g := "MODEL_PROVIDER_GOOGLE"

	// Desktop with Mendel enable-orchestrator-model-selection disabled (roles == nil -> orchSpecs empty),
	// but account has native bare Orchestrator (Neon) M537.
	seedLiveModelsForSendTest(t, map[string]upstreamModel{
		"gemini-4-neon-high":           {DisplayName: "Gemini 4 Neon (High)", Model: "MODEL_PLACEHOLDER_M532", ModelProvider: g, Recommended: true},
		"gemini-pro-orchestrator-neon": {DisplayName: "Orchestrator (Neon)", Model: "MODEL_PLACEHOLDER_M537", ModelProvider: g, Recommended: true},
	}, []string{"gemini-4-neon-high", "gemini-pro-orchestrator-neon"}, "gemini-4-neon-high", nil)

	got := liveModels.resolveSendableModel("gemini-pro-orchestrator-neon")
	if got.Downgraded || got.Enum != "MODEL_PLACEHOLDER_M537" || got.CanonicalName != "gemini-pro-orchestrator-neon" {
		t.Fatalf("non-expanded bare Orchestrator should pass through cleanly, got %+v", got)
	}

	cfg := applyModelToCascadeConfig(nil, got.Enum, got.CanonicalName).(map[string]interface{})
	pCfg := cfg["plannerConfig"].(map[string]interface{})
	if pCfg["planModel"] != "MODEL_PLACEHOLDER_M537" {
		t.Fatalf("planModel = %v, want MODEL_PLACEHOLDER_M537", pCfg["planModel"])
	}
	if _, hasPEC := pCfg["planExecuteConfig"]; hasPEC {
		t.Fatalf("non-expanded bare Orchestrator must not inject planExecuteConfig: %+v", pCfg["planExecuteConfig"])
	}
	msg := map[string]interface{}{}
	applyOrchestratorAgentSpec(msg, cfg)
	defAgent := msg["customAgentSpec"].(map[string]interface{})["builtinAgent"].(map[string]interface{})["defaultAgent"].(map[string]interface{})
	if _, hasPE := defAgent["planExecute"]; hasPE {
		t.Fatalf("non-expanded bare Orchestrator must omit planExecute, got %+v", defAgent)
	}
}

func TestDualUpstream_DesktopExpandedAndCLIBareOrchestratorCoexistWithoutContamination(t *testing.T) {
	resetLiveModels(t)
	home := testutil.TempHome(t)

	var (
		mu          sync.Mutex
		desktopSend map[string]interface{}
		cliSend     map[string]interface{}
	)

	makeHandler := func(onSend func(map[string]interface{})) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
				_, _ = w.Write([]byte(testOrchAvailableModelsJSON))
			case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
				_, _ = w.Write([]byte(testOrchMendelFlagsJSON))
			case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
				_, _ = w.Write([]byte(`{"userStatus":{"email":"dual@example.com"}}`))
			case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				onSend(body)
				_, _ = w.Write([]byte(`{}`))
			default:
				_, _ = w.Write([]byte(`{}`))
			}
		}
	}

	desktopProxy := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		PID:        5001,
		Version:    "2.41.1",
		AppDataDir: filepath.Join(home, ".gemini", "antigravity"),
		IsCLI:      false,
	}, makeHandler(func(b map[string]interface{}) {
		mu.Lock()
		desktopSend = b
		mu.Unlock()
	}))

	cliProxy := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		PID:        5002,
		Version:    "2.41.1",
		AppDataDir: filepath.Join(home, ".gemini", "antigravity-cli"),
		IsCLI:      true,
	}, makeHandler(func(b map[string]interface{}) {
		mu.Lock()
		cliSend = b
		mu.Unlock()
	}))

	// Refresh models via Desktop first, then inspect both Desktop and CLI /gateway/models.
	dModRec := httptest.NewRecorder()
	desktopProxy.HandleModels(dModRec, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
	var dModels ModelsResponse
	if err := json.Unmarshal(dModRec.Body.Bytes(), &dModels); err != nil {
		t.Fatalf("desktop /gateway/models decode: %v", err)
	}
	cModRec := httptest.NewRecorder()
	cliProxy.HandleModels(cModRec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	var cModels ModelsResponse
	if err := json.Unmarshal(cModRec.Body.Bytes(), &cModels); err != nil {
		t.Fatalf("cli /gateway/models decode: %v", err)
	}

	if dModels.Defaults["orchestrator"] != "gemini-pro-orchestrator-neon-high" {
		t.Fatalf("desktop default orchestrator = %q, want gemini-pro-orchestrator-neon-high", dModels.Defaults["orchestrator"])
	}
	if len(dModels.OrchestratorExecutorOptions) == 0 {
		t.Fatal("desktop should still expose OrchestratorExecutorOptions")
	}
	if cModels.Defaults["orchestrator"] != "gemini-pro-orchestrator-neon" {
		t.Fatalf("cli default orchestrator = %q, want gemini-pro-orchestrator-neon", cModels.Defaults["orchestrator"])
	}
	if len(cModels.OrchestratorExecutorOptions) != 0 {
		t.Fatalf("cli must not expose OrchestratorExecutorOptions, got %d", len(cModels.OrchestratorExecutorOptions))
	}

	// Send via both proxies simultaneously: Desktop keeps custom M532+M525, CLI keeps bare M537.
	dReq := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"dual-desk-1","model":"gemini-pro-orchestrator-neon-high","items":[{"text":"hi desk"}]}`))
	dReq.Header.Set("Content-Type", "application/json")
	desktopProxy.ServeHTTP(httptest.NewRecorder(), dReq)

	cReq := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"dual-cli-1","model":"gemini-pro-orchestrator-neon-high","items":[{"text":"hi cli"}]}`))
	cReq.Header.Set("Content-Type", "application/json")
	cliProxy.ServeHTTP(httptest.NewRecorder(), cReq)

	mu.Lock()
	defer mu.Unlock()
	dPCfg := desktopSend["cascadeConfig"].(map[string]interface{})["plannerConfig"].(map[string]interface{})
	if dPCfg["planModel"] != "MODEL_PLACEHOLDER_M532" || !cascadeConfigHasPlanExecute(desktopSend["cascadeConfig"]) {
		t.Fatalf("desktop send unexpectedly lost custom Plan & Execute: %+v", dPCfg)
	}
	cPCfg := cliSend["cascadeConfig"].(map[string]interface{})["plannerConfig"].(map[string]interface{})
	if cPCfg["planModel"] != "MODEL_PLACEHOLDER_M537" || cascadeConfigHasPlanExecute(cliSend["cascadeConfig"]) {
		t.Fatalf("cli send unexpectedly got contaminated by desktop orchSpecs: %+v", cPCfg)
	}
}
