package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/testutil"
)

func TestV241MarketplacePluginUpdatesAndDismiss(t *testing.T) {
	var dismissedIDs []string
	mux := http.NewServeMux()
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/GetSidecars", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"sidecars":[]}`))
	})
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/GetAllPlugins", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"plugins": [
				{
					"id": "cloudflare",
					"catalogId": "antigravity-plugins-partners/plugin/cloudflare",
					"name": "cloudflare",
					"displayName": "Cloudflare",
					"version": "1.2.0",
					"enabled": true
				}
			]
		}`))
	})
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/ListPluginAuthProviders", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"providers":[]}`))
	})
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/ListPluginPermissionGrants", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"grants":[]}`))
	})
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/GetMcpServerStates", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"states":[]}`))
	})
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/FetchAdminControls", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/GetMarketplacePluginUpdates", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"updates": [
				{
					"pluginId": "cloudflare",
					"installedVersion": "1.2.0",
					"customization": {
						"id": "antigravity-plugins-partners/plugin/cloudflare",
						"displayName": "Cloudflare",
						"description": "Workers, D1, R2 and KV tooling",
						"version": "1.3.0",
						"kind": "CUSTOMIZATION_KIND_PLUGIN"
					},
					"addedMemberNames": ["basin"]
				}
			],
			"recentAutoUpdates": [
				{
					"id": "auto-1",
					"pluginId": "gmail",
					"customizationId": "antigravity-plugins-official/plugin/gmail",
					"displayName": "Gmail",
					"previousVersion": "1.0.0",
					"newVersion": "1.0.1",
					"updatedAtUnixMs": "1765780000000",
					"needsSetup": false
				}
			]
		}`))
	})
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/DismissMarketplacePluginUpdates", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		dismissedIDs = body.IDs
		_, _ = w.Write([]byte(`{}`))
	})

	p := newFakeLSProxy(t, mux.ServeHTTP)

	// 1. GET /gateway/plugins returns updates + recentAutoUpdates and enriches matching plugin item.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil)
	p.HandleGetPlugins(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/plugins status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp PluginListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Updates) != 1 {
		t.Fatalf("expected 1 update, got %d (%+v)", len(resp.Updates), resp.Updates)
	}
	if resp.Updates[0].AvailableVersion != "1.3.0" || resp.Updates[0].InstalledVersion != "1.2.0" {
		t.Fatalf("unexpected update versions: %+v", resp.Updates[0])
	}
	if resp.Updates[0].CatalogID != "antigravity-plugins-partners/plugin/cloudflare" {
		t.Fatalf("unexpected catalogId: %q", resp.Updates[0].CatalogID)
	}
	if len(resp.RecentAutoUpdates) != 1 || resp.RecentAutoUpdates[0].UpdatedAtUnixMs != 1765780000000 {
		t.Fatalf("unexpected recentAutoUpdates: %+v", resp.RecentAutoUpdates)
	}
	if len(resp.Plugins) != 1 || resp.Plugins[0].UpdateAvailableVersion != "1.3.0" {
		t.Fatalf("expected plugin enriched with UpdateAvailableVersion=1.3.0, got %+v", resp.Plugins)
	}

	// 2. POST /gateway/plugins/updates/dismiss rejects empty ids.
	recBad := httptest.NewRecorder()
	p.HandleDismissPluginUpdates(recBad, httptest.NewRequest(http.MethodPost, "/gateway/plugins/updates/dismiss", strings.NewReader(`{"ids":[]}`)))
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on empty ids, got %d", recBad.Code)
	}

	// 3. POST /gateway/plugins/updates/dismiss forwards deduplicated ids.
	recOK := httptest.NewRecorder()
	p.HandleDismissPluginUpdates(recOK, httptest.NewRequest(http.MethodPost, "/gateway/plugins/updates/dismiss", strings.NewReader(`{"ids":["antigravity-plugins-partners/plugin/cloudflare","antigravity-plugins-partners/plugin/cloudflare"]}`)))
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on dismiss, got %d: %s", recOK.Code, recOK.Body.String())
	}
	if len(dismissedIDs) != 1 || dismissedIDs[0] != "antigravity-plugins-partners/plugin/cloudflare" {
		t.Fatalf("unexpected dismissedIDs: %+v", dismissedIDs)
	}
}

func TestV241SwarmMemberStatusReconciliation(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearAntigravityPathEnv(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	coordID := "11111111-1111-1111-1111-111111111111"
	workerRunning := "22222222-2222-2222-2222-222222222222"
	workerStuck := "33333333-3333-3333-3333-333333333333"
	workerQuota := "44444444-4444-4444-4444-444444444444"
	workerWaiting := "55555555-5555-5555-5555-555555555555"

	brainBase := filepath.Join(tmpHome, ".gemini", "antigravity", "brain")
	swarmDir := filepath.Join(brainBase, coordID, ".system_generated", "swarm")
	if err := os.MkdirAll(swarmDir, 0o755); err != nil {
		t.Fatalf("mkdir swarmDir: %v", err)
	}

	writeTranscript := func(cid, line string) {
		p := filepath.Join(brainBase, cid, ".system_generated", "logs", "transcript.jsonl")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir logs: %v", err)
		}
		if err := os.WriteFile(p, []byte(line+"\n"), 0o600); err != nil {
			t.Fatalf("write transcript: %v", err)
		}
	}

	writeTranscript(coordID, `{"type":"GENERIC","status":"DONE","content":"Waiting for a message"}`)
	writeTranscript(workerRunning, `{"type":"PLANNER_RESPONSE","status":"RUNNING","tool_calls":[{"name":"run_command","args":{"CommandLine":"go test ./..."}}]}`)
	writeTranscript(workerStuck, `{"type":"PLANNER_RESPONSE","status":"RUNNING","tool_calls":[{"name":"edit_file","args":{"Path":"/tmp/a.go"}}]}`)
	writeTranscript(workerQuota, `{"type":"GENERIC","status":"DONE","content":"Model quota exhausted for Gemini 4 Neon"}`)
	writeTranscript(workerWaiting, `{"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"swarm_wait"}]}`)

	membersJSON := `{
		"title": "v2.41 Swarm Test",
		"members": {
			"coordinator": {"conversation_id": "` + coordID + `", "role": "coordinator"},
			"w-run": {"conversation_id": "` + workerRunning + `", "role": "worker"},
			"w-stuck": {"conversation_id": "` + workerStuck + `", "role": "worker"},
			"w-quota": {"conversation_id": "` + workerQuota + `", "role": "worker"},
			"w-wait": {"conversation_id": "` + workerWaiting + `", "role": "worker"}
		}
	}`
	if err := os.WriteFile(filepath.Join(swarmDir, "members.json"), []byte(membersJSON), 0o600); err != nil {
		t.Fatalf("write members.json: %v", err)
	}

	rawStatuses := map[string]string{
		coordID:       "CASCADE_RUN_STATUS_IDLE",
		workerRunning: "CASCADE_RUN_STATUS_RUNNING",
		workerStuck:   "CASCADE_RUN_STATUS_IDLE",
		workerQuota:   "CASCADE_RUN_STATUS_RUNNING",
		workerWaiting: "CASCADE_RUN_STATUS_IDLE",
	}

	snap, notMod, err := GetSwarmSnapshotPagedWithUpstream(coordID, 0, 0, 50, "", "", rawStatuses)
	if err != nil || notMod || snap == nil {
		t.Fatalf("GetSwarmSnapshotPagedWithUpstream err=%v notMod=%v snap=%v", err, notMod, snap)
	}

	byName := make(map[string]SwarmMemberInfo, len(snap.Members))
	for _, m := range snap.Members {
		byName[m.Name] = m
	}
	if byName["w-run"].Status != "working" {
		t.Errorf("w-run status = %q, want working", byName["w-run"].Status)
	}
	if byName["w-stuck"].Status != "stuck" {
		t.Errorf("w-stuck status = %q, want stuck", byName["w-stuck"].Status)
	}
	if byName["w-quota"].Status != "error" {
		t.Errorf("w-quota status = %q, want error", byName["w-quota"].Status)
	}
	if byName["w-wait"].Status != "waiting" {
		t.Errorf("w-wait status = %q, want waiting", byName["w-wait"].Status)
	}
	if snap.Brief.WorkingCount != 1 {
		t.Errorf("WorkingCount = %d, want 1 (only w-run)", snap.Brief.WorkingCount)
	}

	// ETag must change immediately when w-run transitions from RUNNING to ERROR.
	rawStatuses2 := map[string]string{
		coordID:       "CASCADE_RUN_STATUS_IDLE",
		workerRunning: "CASCADE_RUN_STATUS_ERROR",
		workerStuck:   "CASCADE_RUN_STATUS_IDLE",
		workerQuota:   "CASCADE_RUN_STATUS_IDLE",
		workerWaiting: "CASCADE_RUN_STATUS_IDLE",
	}
	snap2, notMod2, err2 := GetSwarmSnapshotPagedWithUpstream(coordID, 0, 0, 50, snap.ETag, "", rawStatuses2)
	if err2 != nil || notMod2 || snap2 == nil {
		t.Fatalf("expected ETag invalidation on upstream status transition, got err=%v notMod=%v", err2, notMod2)
	}
	if snap2.Brief.WorkingCount != 0 {
		t.Errorf("WorkingCount after error = %d, want 0", snap2.Brief.WorkingCount)
	}
	// List inspector must also exclude errored worker from workingCount.
	listSummary := InspectSwarmCoordinatorForList(coordID, rawStatuses, nil)
	if listSummary == nil || listSummary.WorkingCount != 1 {
		t.Errorf("InspectSwarmCoordinatorForList WorkingCount = %+v, want 1", listSummary)
	}
}

func TestV241StreamingPlannerToolCallsProgress(t *testing.T) {
	// 1. Active GENERATING planner step with 2 real tool calls + 1 silent tool call.
	step1 := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		Status: "CORTEX_STEP_STATUS_GENERATING",
		PlannerResponse: &TrajectoryPlannerResponse{
			Thinking: "Planning edits",
			ToolCalls: []TrajectoryPlannerToolCall{
				{ID: "tc-0", Name: "update_focus", ArgumentsJson: `{"focus":"Editing"}`},
				{ID: "tc-1", Name: "edit_file", ArgumentsJson: `{"Path":"/repo/internal/proxy/swarm.go","Target":"foo`},
				{ID: "tc-2", Name: "run_command", ArgumentsJson: `{"CommandLine":"go test ./internal/proxy`},
			},
		},
	}
	msgs, totalTools := buildTrajectoryMessages([]TrajectoryStep{step1})
	if totalTools != 2 {
		t.Fatalf("totalTools = %d, want 2 (excluding silent update_focus)", totalTools)
	}
	if len(msgs) != 1 || msgs[0].Type != "tools" {
		t.Fatalf("expected single tools batch message, got %+v", msgs)
	}
	if len(msgs[0].ToolDetails) != 2 {
		t.Fatalf("expected 2 preparing tool details, got %+v", msgs[0].ToolDetails)
	}
	if msgs[0].ToolDetails[0].Prefix != "Preparing" || msgs[0].ToolDetails[0].FileName != "swarm.go" || msgs[0].ToolDetails[0].Status != "running" {
		t.Errorf("unexpected first preparing detail: %+v", msgs[0].ToolDetails[0])
	}
	if msgs[0].ToolDetails[1].Kind != "terminal" || msgs[0].ToolDetails[1].Command != "go test ./internal/proxy" {
		t.Errorf("unexpected second preparing detail: %+v", msgs[0].ToolDetails[1])
	}
	if len(msgs[0].ThinkingBlocks) != 1 || msgs[0].ThinkingBlocks[0].Status != "done" {
		t.Errorf("expected thinking block marked done once toolCalls start streaming, got %+v", msgs[0].ThinkingBlocks)
	}

	// 2. Once tc-1 materializes as a real step, preparing list must deduplicate it.
	matStep := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_CODE_ACTION",
		Status: "CORTEX_STEP_STATUS_RUNNING",
	}
	matStep.Metadata.ToolCall = &struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
	}{ID: "tc-1", Name: "edit_file"}

	prepRemaining := buildPreparingToolDetails([]TrajectoryStep{step1, matStep}, 0, step1.PlannerResponse.ToolCalls)
	if len(prepRemaining) != 1 || prepRemaining[0].Name != "run_command" {
		t.Fatalf("expected only unmaterialized tc-2 (run_command), got %+v", prepRemaining)
	}

	// 3. Stream signatures must change as toolCalls stream in.
	sigA := hashStepLight(&step1)
	step1More := step1
	step1More.PlannerResponse = &TrajectoryPlannerResponse{
		Thinking: "Planning edits",
		ToolCalls: append(append([]TrajectoryPlannerToolCall(nil), step1.PlannerResponse.ToolCalls...), TrajectoryPlannerToolCall{
			ID: "tc-3", Name: "read_file", ArgumentsJson: `{"Path":"/repo/README.md"}`,
		}),
	}
	sigB := hashStepLight(&step1More)
	if sigA == sigB {
		t.Errorf("expected hashStepLight to change when streaming PlannerResponse.ToolCalls grows")
	}
}

func TestV241AutomationsStartupErrorClearsNextRunAndBlocksMalformedOverwrite(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	sidecarsDir := filepath.Join(tmpHome, ".gemini", "config", "sidecars", "broken-job")
	if err := os.MkdirAll(sidecarsDir, 0o755); err != nil {
		t.Fatalf("mkdir sidecarsDir: %v", err)
	}
	// Disk job with malformed cron expression.
	if err := os.WriteFile(filepath.Join(sidecarsDir, "sidecar.json"), []byte(`{
		"builtin": "schedule",
		"display_name": "Broken Job",
		"args": ["not-a-valid-cron", "agentapi", "new-conversation", "run checks"]
	}`), 0o600); err != nil {
		t.Fatalf("write sidecar.json: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/GetSidecars", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"sidecars": [
				{
					"sidecarId": "failed-startup-job",
					"status": "SIDECAR_STATUS_ERROR",
					"lastError": "failed to start scheduler: invalid credential",
					"config": {
						"builtin": "schedule",
						"displayName": "Failed Startup Job",
						"args": ["0 * * * *", "agentapi", "new-conversation", "hello"]
					},
					"userConfig": { "enabled": true }
				}
			]
		}`))
	})
	mux.HandleFunc("/exa.language_server_pb.LanguageServerService/GetSidecarEvents", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"events":[]}`))
	})

	p := newFakeLSProxy(t, mux.ServeHTTP)

	// 1. Failed startup automation must clear NextRunAt even though enabled=true.
	rec := httptest.NewRecorder()
	p.HandleGetAutomations(rec, httptest.NewRequest(http.MethodGet, "/gateway/automations", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/automations status=%d body=%s", rec.Code, rec.Body.String())
	}
	var autoResp AutomationsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &autoResp); err != nil {
		t.Fatalf("decode automations: %v", err)
	}
	foundFailed := false
	for _, a := range autoResp.Automations {
		if a.ID == "failed-startup-job" {
			foundFailed = true
			if a.NextRunAt != "" {
				t.Errorf("expected empty NextRunAt when automation has startup error, got %q", a.NextRunAt)
			}
			if !strings.Contains(a.LastError, "invalid credential") {
				t.Errorf("expected LastError preserved, got %q", a.LastError)
			}
		}
	}
	if !foundFailed {
		t.Fatalf("failed-startup-job not found in response: %+v", autoResp.Automations)
	}

	// 2. Updating prompt on broken-job without fixing malformed cron must return 400 (not overwrite).
	pOffline := &Proxy{}
	updBody := bytes.NewBufferString(`{"sidecarId":"broken-job","prompt":"updated prompt"}`)
	recUpd := httptest.NewRecorder()
	pOffline.HandleUpdateAutomation(recUpd, httptest.NewRequest(http.MethodPost, "/gateway/automations/update", updBody))
	if recUpd.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting overwrite of malformed cron schedule, got %d: %s", recUpd.Code, recUpd.Body.String())
	}
}
