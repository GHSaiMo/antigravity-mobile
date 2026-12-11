package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/testutil"
)

func TestV238_CapabilitiesRemainAvailableWithoutRemovedRPCs(t *testing.T) {
	base := loadRPCBaseline(t)
	for _, removed := range []string{
		"SendStepsToBackground",
		"GetCascadeMemories",
		"DeleteCascadeMemory",
		"GetAllCustomAgentConfigs",
		"SendAllQueuedMessages",
	} {
		if base[removed] {
			t.Fatalf("expected %s to be absent from 2.38.0 RPC baseline", removed)
		}
	}

	c := evaluateCompatibility(base, "2.38.0")
	if !c.Checked || !c.CoreOK {
		t.Fatalf("expected 2.38.0 compatibility Checked=true CoreOK=true, got %+v", c)
	}
	if len(c.Unavailable) != 0 || len(c.MissingRPCs) != 0 {
		t.Fatalf("expected zero unavailable features on 2.38.0, got unavailable=%v missing=%v", c.Unavailable, c.MissingRPCs)
	}
}

func TestV238_HandleSendStepsToBackgroundGracefullyUnsupportedOn238(t *testing.T) {
	t.Run("short_circuits_when_binary_lacks_rpc", func(t *testing.T) {
		p := &Proxy{}
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods, "2.38.0"), methods)

		req := httptest.NewRequest(http.MethodPost, "/gateway/cascade/steps-to-background", strings.NewReader(`{"cascadeId":"c-1","stepIndices":[1]}`))
		rec := httptest.NewRecorder()
		p.HandleSendStepsToBackground(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected HTTP 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		var body map[string]interface{}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if ok, _ := body["ok"].(bool); ok {
			t.Fatalf("expected ok=false, got %v", body)
		}
		if unsup, _ := body["unsupported"].(bool); !unsup {
			t.Fatalf("expected unsupported=true, got %v", body)
		}
	})
}

func TestV238_ScheduleArgsReuseConversationAndCustomCommands(t *testing.T) {
	t.Run("reuse_conversation_after_cron_preserves_model_and_prompt", func(t *testing.T) {
		args := []string{
			"CRON_TZ=America/New_York 0 9 * * *",
			"--reuse-conversation",
			"agentapi",
			"new-conversation",
			"--model=gemini-4-neon",
			"--profile", "daily",
			"--",
			"Compare metrics with yesterday",
		}
		parts := splitScheduleArgs(args)
		if !parts.isAgentAPI || !parts.reuseConversation {
			t.Fatalf("expected isAgentAPI=true reuseConversation=true, got %+v", parts)
		}
		cron, tz, model, prompt, flags := parseScheduleArgs(args)
		if cron != "CRON_TZ=America/New_York 0 9 * * *" || tz != "America/New_York" || model != "gemini-4-neon" || prompt != "Compare metrics with yesterday" {
			t.Fatalf("unexpected parse: cron=%q tz=%q model=%q prompt=%q", cron, tz, model, prompt)
		}
		if len(flags) != 3 {
			t.Fatalf("expected 3 agentapi flags, got %v", flags)
		}

		// Rebuilding without specifying reuseConversation preserves --reuse-conversation right after cron.
		newModel := "gemini-4-carbon"
		rebuilt := buildScheduleArgs(args, "CRON_TZ=America/New_York 30 9 * * *", &newModel, "Updated daily prompt")
		want := []string{
			"CRON_TZ=America/New_York 30 9 * * *",
			"--reuse-conversation",
			"agentapi",
			"new-conversation",
			"--model=gemini-4-carbon",
			"--profile", "daily",
			"--",
			"Updated daily prompt",
		}
		if !reflect.DeepEqual(rebuilt, want) {
			t.Fatalf("rebuilt mismatch:\n got: %v\nwant: %v", rebuilt, want)
		}

		// Explicitly disabling reuseConversation strips --reuse-conversation cleanly.
		disable := false
		disabled := buildScheduleArgsWithReuse(rebuilt, "0 10 * * *", nil, "Fresh run prompt", &disable)
		if splitScheduleArgs(disabled).reuseConversation {
			t.Fatalf("expected reuseConversation=false after disable, got %v", disabled)
		}
		if disabled[0] != "0 10 * * *" || disabled[1] != "agentapi" || disabled[2] != "new-conversation" {
			t.Fatalf("unexpected disabled layout: %v", disabled)
		}

		// Explicitly enabling reuseConversation inserts it right after cron.
		enable := true
		enabled := buildScheduleArgsWithReuse(disabled, "0 10 * * *", nil, "Continue prompt", &enable)
		if !splitScheduleArgs(enabled).reuseConversation || enabled[1] != "--reuse-conversation" || enabled[2] != "agentapi" {
			t.Fatalf("unexpected enabled layout: %v", enabled)
		}
	})

	t.Run("once_plus_reuse_conversation", func(t *testing.T) {
		args := []string{"--once", "0 8 * * *", "--reuse-conversation", "agentapi", "new-conversation", "--", "One-shot"}
		rebuilt := buildScheduleArgs(args, "0 9 * * *", nil, "One-shot edited")
		want := []string{"--once", "0 9 * * *", "--reuse-conversation", "agentapi", "new-conversation", "--", "One-shot edited"}
		if !reflect.DeepEqual(rebuilt, want) {
			t.Fatalf("got %v, want %v", rebuilt, want)
		}
	})

	t.Run("custom_command_schedule_preserves_arguments_on_update", func(t *testing.T) {
		orig := []string{"CRON_TZ=UTC 0 2 * * *", "/usr/local/bin/backup.sh", "--incremental", "--target", "/vol1/backups"}
		parts := splitScheduleArgs(orig)
		if parts.isAgentAPI {
			t.Fatalf("custom command must not be classified as agentapi")
		}
		rebuilt := buildScheduleArgs(orig, "CRON_TZ=UTC 0 3 * * *", nil, "")
		want := []string{"CRON_TZ=UTC 0 3 * * *", "/usr/local/bin/backup.sh", "--incremental", "--target", "/vol1/backups"}
		if !reflect.DeepEqual(rebuilt, want) {
			t.Fatalf("custom command args corrupted:\n got: %v\nwant: %v", rebuilt, want)
		}
	})

	t.Run("offline_update_preserves_reuse_and_custom_command", func(t *testing.T) {
		tmpHome := testutil.TempHome(t)

		// 1) Reuse-conversation agentapi automation
		dirReuse := filepath.Join(tmpHome, ".gemini", "config", "sidecars", "schedule-reuse")
		if err := os.MkdirAll(dirReuse, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dirReuse, "sidecar.json"), []byte(`{
			"builtin": "schedule",
			"args": ["CRON_TZ=Asia/Shanghai 0 9 * * *", "--reuse-conversation", "agentapi", "new-conversation", "--model=gemini-4-neon", "--", "Old prompt"],
			"display_name": "Reuse Job"
		}`), 0o644); err != nil {
			t.Fatal(err)
		}

		// 2) Custom command automation
		dirCustom := filepath.Join(tmpHome, ".gemini", "config", "sidecars", "schedule-custom")
		if err := os.MkdirAll(dirCustom, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dirCustom, "sidecar.json"), []byte(`{
			"builtin": "schedule",
			"args": ["0 2 * * *", "python3", "/scripts/sync.py", "--dry-run"],
			"display_name": "Sync Script"
		}`), 0o644); err != nil {
			t.Fatal(err)
		}

		local := readLocalSidecars()
		if sc := local["schedule-reuse"]; sc == nil || !sc.ReuseConversation || sc.Prompt != "Old prompt" || sc.Model != "gemini-4-neon" {
			t.Fatalf("unexpected local schedule-reuse: %+v", sc)
		}

		p := &Proxy{}
		// Update schedule-reuse prompt; must keep --reuse-conversation intact.
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/gateway/automations/update", bytes.NewBufferString(`{"sidecarId":"schedule-reuse","prompt":"New prompt"}`))
		p.HandleUpdateAutomation(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("update schedule-reuse failed: %d %s", rec.Code, rec.Body.String())
		}
		updated := readLocalSidecars()["schedule-reuse"]
		if updated == nil || !updated.ReuseConversation || updated.Prompt != "New prompt" || updated.Model != "gemini-4-neon" {
			t.Fatalf("schedule-reuse damaged after update: %+v", updated)
		}

		// Update schedule-custom cron without prompt; must succeed and keep custom command args.
		rec2 := httptest.NewRecorder()
		req2 := httptest.NewRequest(http.MethodPost, "/gateway/automations/update", bytes.NewBufferString(`{"sidecarId":"schedule-custom","cron":"0 4 * * *"}`))
		p.HandleUpdateAutomation(rec2, req2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("update schedule-custom failed: %d %s", rec2.Code, rec2.Body.String())
		}
		rawBytes, err := os.ReadFile(filepath.Join(dirCustom, "sidecar.json"))
		if err != nil {
			t.Fatal(err)
		}
		var saved struct {
			Args []string `json:"args"`
		}
		if err := json.Unmarshal(rawBytes, &saved); err != nil {
			t.Fatal(err)
		}
		wantArgs := []string{"0 4 * * *", "python3", "/scripts/sync.py", "--dry-run"}
		if !reflect.DeepEqual(saved.Args, wantArgs) {
			t.Fatalf("schedule-custom args overwritten:\n got: %v\nwant: %v", saved.Args, wantArgs)
		}
	})
}

func TestV238_CortexStepTypeConfigHiddenFromMessagesStepPlanAndContext(t *testing.T) {
	cfgStep := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_CONFIG",
		Status: "CORTEX_STEP_STATUS_DONE",
	}
	cfgStep.Metadata.CreatedAt = "2026-12-04T01:00:00Z"
	if !isHiddenToolStep(cfgStep) {
		t.Fatal("CORTEX_STEP_TYPE_CONFIG must be classified as a hidden tool step")
	}

	userStep := TrajectoryStep{
		Type: "CORTEX_STEP_TYPE_USER_INPUT",
		UserInput: &TrajectoryUserInput{
			UserResponse: "Hello 2.38.0",
		},
	}
	userStep.Metadata.CreatedAt = "2026-12-04T01:00:01Z"

	plannerStep := TrajectoryStep{
		Type: "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
		PlannerResponse: &TrajectoryPlannerResponse{
			Response: "Everything looks good.",
		},
	}
	plannerStep.Metadata.CreatedAt = "2026-12-04T01:00:02Z"

	trailingCfgStep := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_CONFIG",
		Status: "CORTEX_STEP_STATUS_DONE",
	}
	trailingCfgStep.Metadata.CreatedAt = "2026-12-04T01:00:03Z"

	steps := []TrajectoryStep{cfgStep, userStep, cfgStep, plannerStep, trailingCfgStep}

	msgs, totalTools := buildTrajectoryMessages(steps)
	if totalTools != 0 {
		t.Fatalf("expected totalTools=0 when only CORTEX_STEP_TYPE_CONFIG is present, got %d", totalTools)
	}
	for _, m := range msgs {
		if m.Type == "tools" {
			t.Fatalf("CORTEX_STEP_TYPE_CONFIG must not produce a tools bubble: %+v", msgs)
		}
	}

	_, _, startedAt := extractActiveTurnPlanAndFocus(steps, 0)
	if startedAt != "" {
		t.Fatalf("trailing CORTEX_STEP_TYPE_CONFIG must not arm activeFocusStartedAt, got %q", startedAt)
	}

	cat, _, _, tok := estimateSingleStepContribution(0, cfgStep, "en")
	if tok != 0 || cat == "tools" {
		t.Fatalf("CORTEX_STEP_TYPE_CONFIG must not contribute tool tokens, got cat=%q tok=%d", cat, tok)
	}
}

func TestV238_DesktopConversationOrder238SignaturesAndDynamicIndented(t *testing.T) {
	patchByName := map[string]desktopOrderPatch{}
	for _, p := range desktopConversationOrderPatches {
		patchByName[p.name] = p
	}

	// 1. Dynamic isIndented extraction for 2.38.0 (g) vs 2.37.0 (f)
	hdr238 := `var oxd=F.memo(({cascadeId:a,variant:b="sidebar",surface:c="sidebar",customSubtitle:d,subtitleContext:f,isIndented:g,isScrolling:h})=>{`
	if m := reConversationRowIndented.FindStringSubmatch(hdr238); len(m) != 2 || m[1] != "g" {
		t.Fatalf("expected isIndented=g on 2.38.0 header, got %v", m)
	}
	hdr237 := `var nxd=F.memo(({cascadeId:a,variant:b="sidebar",surface:c="sidebar",subtitleContext:d,isIndented:f,isScrolling:g})=>{`
	if m := reConversationRowIndented.FindStringSubmatch(hdr237); len(m) != 2 || m[1] != "f" {
		t.Fatalf("expected isIndented=f on 2.37.0 header, got %v", m)
	}

	// 2. Verify all 6 previously drifted 2.38.0 signatures match cleanly and expand properly
	cases := []struct {
		name         string
		sample       string
		indentedVar  string
		wantContains string
	}{
		{
			name:         "sort_mode_change_callback",
			sample:       "var qc=(0,F.useCallback)(nb=>{nb===\n\"custom\"&&wa.length===0&&oa(w5(ka,xa,wa).map(pb=>pb.cascadeId));na(nb)},[wa])",
			wantContains: `mgyDesktopConversationOrder.changeMode("activity")`,
		},
		{
			name:         "repo_group_sort_lock",
			sample:       `h==="last_updated"||h==="last_user_prompt"?K.sort((W,X)=>W.lastUpdated!==X.lastUpdated?X.lastUpdated-W.lastUpdated:W.label.localeCompare(X.label)):K.sort((W,X)=>W.label.localeCompare(X.label));`,
			wantContains: `mgyDesktopConversationOrder.lockFolderOrder||(`,
		},
		{
			name:         "unindexed_folder_sort_lock",
			sample:       "h===\"last_updated\"||h===\"last_user_prompt\"?D.sort((W,X)=>W.lastUpdated!==X.lastUpdated?X.lastUpdated-\nW.lastUpdated:V(W,X)):D.sort(V);",
			wantContains: `mgyDesktopConversationOrder.sortUnindexedFolders(D,d)`,
		},
		{
			name:         "pinned_row_subtitle_indented_guard",
			sample:       `cc=vVc(a,ob&&!V&&b==="sidebar",f)`,
			indentedVar:  "g",
			wantContains: `cc=vVc(a,ob&&!g&&!V&&b==="sidebar",f)`,
		},
		{
			name:         "pinned_row_indicator_indented",
			sample:       `b==="sidebar"&&ob&&V&&F.createElement(dA,{name:"keep",size:14,className:"text-muted-foreground shrink-0","data-testid":"conversation-pinned-indicator"})`,
			indentedVar:  "g",
			wantContains: `b==="sidebar"&&ob&&(V||g)&&F.createElement(`,
		},
		{
			name:         "folder_drag_collapse_all_guard",
			sample:       "id=(0,F.useMemo)(()=>{if(Xb){var Ub={...Ha};for(var Wc of Ob)Ub[Wc]=!0;return Ub}if(!tb)return Ha;\nWc={...Ha};for(Ub of d)Wc[Ub.id]=!0;return Wc},[tb,Xb,Ob,Ha,d])",
			wantContains: `new Proxy(Ub,`,
		},
	}

	for _, tc := range cases {
		p, ok := patchByName[tc.name]
		if !ok {
			t.Fatalf("missing patch %q", tc.name)
		}
		locs := p.re.FindAllSubmatchIndex([]byte(tc.sample), 2)
		if len(locs) != 1 {
			t.Fatalf("patch %s expected 1 match on 2.38.0 sample, got %d", tc.name, len(locs))
		}
		repl := p.repl
		if tc.indentedVar != "" {
			repl = strings.ReplaceAll(repl, "__MGY_INDENTED__", tc.indentedVar)
		}
		expanded := string(p.re.Expand(nil, []byte(repl), []byte(tc.sample), locs[0]))
		if !strings.Contains(expanded, tc.wantContains) {
			t.Fatalf("patch %s expanded unexpectedly:\n got: %s\nwant substring: %s", tc.name, expanded, tc.wantContains)
		}
	}
}

func makeConnectEnvelopeFrame(flags byte, payload string) []byte {
	raw := []byte(payload)
	buf := make([]byte, 5+len(raw))
	buf[0] = flags
	binary.BigEndian.PutUint32(buf[1:5], uint32(len(raw)))
	copy(buf[5:], raw)
	return buf
}

func TestV238_GetModelResponseThinkingLevelAndServedModel(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	t.Run("sends_minimal_thinking_level_on_238_and_parses_served_model", func(t *testing.T) {
		var sawThinking string
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/GetModelResponse") {
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				sawThinking, _ = body["thinkingLevel"].(string)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"response":"Translated text","servedModel":"MODEL_PLACEHOLDER_M26"}`))
				return
			}
			http.NotFound(w, r)
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods, "2.38.0"), methods)

		override := &AIAssistModelInfo{ID: "gemini-flash-lite", Enum: "MODEL_PLACEHOLDER_M26", Name: "Gemini Flash Lite"}
		out, info, err := p.callBuiltinLSModelResponse(context.Background(), "hello", override)
		if err != nil {
			t.Fatalf("callBuiltinLSModelResponse failed: %v", err)
		}
		if sawThinking != "GET_MODEL_RESPONSE_THINKING_LEVEL_MINIMAL" {
			t.Fatalf("expected thinkingLevel=GET_MODEL_RESPONSE_THINKING_LEVEL_MINIMAL, got %q", sawThinking)
		}
		if out != "Translated text" || info.ServedModel != "MODEL_PLACEHOLDER_M26" {
			t.Fatalf("unexpected result out=%q info=%+v", out, info)
		}
	})

	t.Run("retries_without_thinking_level_on_400", func(t *testing.T) {
		var calls atomic.Int32
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/GetModelResponse") {
				n := calls.Add(1)
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				if _, has := body["thinkingLevel"]; has {
					http.Error(w, `{"code":"invalid_argument","message":"unknown field thinkingLevel"}`, http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"response":"Fallback OK"}`))
				if n < 2 {
					t.Errorf("expected retry on 2nd call, got call %d", n)
				}
				return
			}
			http.NotFound(w, r)
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods, "2.38.0"), methods)

		override := &AIAssistModelInfo{ID: "gemini-flash-lite", Enum: "MODEL_PLACEHOLDER_M26", Name: "Gemini Flash Lite"}
		out, _, err := p.callBuiltinLSModelResponse(context.Background(), "hello", override)
		if err != nil {
			t.Fatalf("expected 400 retry to succeed, got err=%v", err)
		}
		if out != "Fallback OK" || calls.Load() != 2 {
			t.Fatalf("unexpected fallback out=%q calls=%d", out, calls.Load())
		}
	})
}

func TestV238_CallLSModelResponseStreamAndUnaryFallback(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	t.Run("streams_connect_envelopes_in_order", func(t *testing.T) {
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/StreamModelResponse") {
				w.Header().Set("Content-Type", "application/connect+json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(makeConnectEnvelopeFrame(0, `{"deltaText":"Hello "}`))
				_, _ = w.Write(makeConnectEnvelopeFrame(0, `{"deltaThinking":"plan"}`))
				_, _ = w.Write(makeConnectEnvelopeFrame(0, `{"deltaText":"2.38.0!"}`))
				_, _ = w.Write(makeConnectEnvelopeFrame(2, `{}`))
				return
			}
			http.NotFound(w, r)
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods, "2.38.0"), methods)
		builtin := AIAssistEngineBuiltin
		if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{EngineMode: &builtin}); err != nil {
			t.Fatal(err)
		}

		override := &AIAssistModelInfo{ID: "gemini-flash-lite", Enum: "MODEL_PLACEHOLDER_M26", Name: "Gemini Flash Lite"}
		var chunks []string
		var thinkingChunks []string
		out, _, err := p.CallLSModelResponseStream(context.Background(), "hi", override, func(textDelta, thinkingDelta string) {
			if textDelta != "" {
				chunks = append(chunks, textDelta)
			}
			if thinkingDelta != "" {
				thinkingChunks = append(thinkingChunks, thinkingDelta)
			}
		})
		if err != nil {
			t.Fatalf("CallLSModelResponseStream failed: %v", err)
		}
		if out != "Hello 2.38.0!" || !reflect.DeepEqual(chunks, []string{"Hello ", "2.38.0!"}) || !reflect.DeepEqual(thinkingChunks, []string{"plan"}) {
			t.Fatalf("unexpected stream output out=%q chunks=%v thinking=%v", out, chunks, thinkingChunks)
		}
	})

	t.Run("falls_back_to_unary_on_404_without_deadlock", func(t *testing.T) {
		var unaryHit atomic.Bool
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/StreamModelResponse"):
				http.NotFound(w, r)
			case strings.HasSuffix(r.URL.Path, "/GetModelResponse"):
				unaryHit.Store(true)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"response":"Unary fallback text"}`))
			default:
				http.NotFound(w, r)
			}
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods, "2.38.0"), methods)
		builtin := AIAssistEngineBuiltin
		if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{EngineMode: &builtin}); err != nil {
			t.Fatal(err)
		}

		override := &AIAssistModelInfo{ID: "gemini-flash-lite", Enum: "MODEL_PLACEHOLDER_M26", Name: "Gemini Flash Lite"}
		var gotDelta string
		out, _, err := p.CallLSModelResponseStream(context.Background(), "hi", override, func(textDelta, _ string) {
			gotDelta += textDelta
		})
		if err != nil {
			t.Fatalf("fallback failed: %v", err)
		}
		if !unaryHit.Load() || out != "Unary fallback text" || gotDelta != "Unary fallback text" {
			t.Fatalf("unexpected fallback state unary=%v out=%q delta=%q", unaryHit.Load(), out, gotDelta)
		}
	})
}

func TestV238_HandleGeminiApiKey(t *testing.T) {
	t.Run("get_and_post_on_238_without_echoing_secret", func(t *testing.T) {
		var savedKey string
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetGeminiApiKeyStatus"):
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"hasSavedKey":    savedKey != "",
					"supported":      true,
					"active":         savedKey != "",
					"savedKeyLength": len(savedKey),
					"savedKeySuffix": func() string {
						if len(savedKey) >= 4 {
							return savedKey[len(savedKey)-4:]
						}
						return ""
					}(),
				})
			case strings.HasSuffix(r.URL.Path, "/SetGeminiApiKey"):
				var req struct {
					APIKey string `json:"apiKey"`
				}
				_ = json.NewDecoder(r.Body).Decode(&req)
				savedKey = req.APIKey
				_, _ = w.Write([]byte(`{}`))
			default:
				http.NotFound(w, r)
			}
		})
		methods := loadRPCBaseline(t)
		p.compat.setWithMethods("pid|2.38.0", evaluateCompatibility(methods, "2.38.0"), methods)

		// 1. GET initial status
		recGet := httptest.NewRecorder()
		p.HandleGeminiApiKey(recGet, httptest.NewRequest(http.MethodGet, "/gateway/account/gemini-api-key", nil))
		if recGet.Code != http.StatusOK || !strings.Contains(recGet.Body.String(), `"supported":true`) {
			t.Fatalf("unexpected GET status=%d body=%s", recGet.Code, recGet.Body.String())
		}

		// 2. POST save secret key; response must NOT echo raw key
		const secret = "AIzaSySecretKey1234567890WXYZ"
		recPost := httptest.NewRecorder()
		p.HandleGeminiApiKey(recPost, httptest.NewRequest(http.MethodPost, "/gateway/account/gemini-api-key", strings.NewReader(`{"apiKey":"`+secret+`"}`)))
		if recPost.Code != http.StatusOK {
			t.Fatalf("POST save failed: %d %s", recPost.Code, recPost.Body.String())
		}
		if strings.Contains(recPost.Body.String(), secret) {
			t.Fatalf("response must never echo raw API key: %s", recPost.Body.String())
		}
		if !strings.Contains(recPost.Body.String(), `"savedKeySuffix":"WXYZ"`) || savedKey != secret {
			t.Fatalf("expected saved key status suffix WXYZ, got %s", recPost.Body.String())
		}

		// 3. POST empty string clears saved key
		recClear := httptest.NewRecorder()
		p.HandleGeminiApiKey(recClear, httptest.NewRequest(http.MethodPost, "/gateway/account/gemini-api-key", strings.NewReader(`{"apiKey":""}`)))
		if recClear.Code != http.StatusOK || savedKey != "" || !strings.Contains(recClear.Body.String(), `"hasSavedKey":false`) {
			t.Fatalf("clear failed: code=%d saved=%q body=%s", recClear.Code, savedKey, recClear.Body.String())
		}
	})

	t.Run("short_circuits_unsupported_on_237", func(t *testing.T) {
		p := &Proxy{}
		methods := map[string]bool{"GetStatus": true}
		p.compat.setWithMethods("pid|2.37.0", evaluateCompatibility(methods, "2.37.0"), methods)

		recGet := httptest.NewRecorder()
		p.HandleGeminiApiKey(recGet, httptest.NewRequest(http.MethodGet, "/gateway/account/gemini-api-key", nil))
		if recGet.Code != http.StatusOK || !strings.Contains(recGet.Body.String(), `"unsupported":true`) {
			t.Fatalf("expected unsupported GET on 2.37.0, got %d %s", recGet.Code, recGet.Body.String())
		}

		recPost := httptest.NewRecorder()
		p.HandleGeminiApiKey(recPost, httptest.NewRequest(http.MethodPost, "/gateway/account/gemini-api-key", strings.NewReader(`{"apiKey":"abc"}`)))
		if recPost.Code != http.StatusOK || !strings.Contains(recPost.Body.String(), `"unsupported":true`) {
			t.Fatalf("expected unsupported POST on 2.37.0, got %d %s", recPost.Code, recPost.Body.String())
		}
	})
}

func TestV238_HandleCascadeChangesPagination(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetRevertPreview") {
			_, _ = w.Write([]byte(`{
				"codeEditPreviews": [
					{"fileUri":"file:///w/a.go","actionType":"CODE_REVERT_ACTION_TYPE_DELETE","diff":{"lines":[{"text":"a","type":"UNIFIED_DIFF_LINE_TYPE_DELETE"}]}},
					{"fileUri":"file:///w/b.go","actionType":"CODE_REVERT_ACTION_TYPE_DELETE","diff":{"lines":[{"text":"b1","type":"UNIFIED_DIFF_LINE_TYPE_DELETE"},{"text":"b2","type":"UNIFIED_DIFF_LINE_TYPE_DELETE"}]}},
					{"fileUri":"file:///w/c.go","actionType":"CODE_REVERT_ACTION_TYPE_CREATE","diff":{"lines":[{"text":"c","type":"UNIFIED_DIFF_LINE_TYPE_INSERT"}]}}
				]
			}`))
			return
		}
		http.NotFound(w, r)
	})

	// 1. Default unpaginated request keeps legacy JSON shape (no totalFileCount/hasMore)
	recAll := httptest.NewRecorder()
	p.HandleCascadeChanges(recAll, httptest.NewRequest(http.MethodPost, "/gateway/cascade/changes", strings.NewReader(`{"cascadeId":"cid-page-1"}`)))
	if recAll.Code != http.StatusOK {
		t.Fatalf("unpaginated status=%d", recAll.Code)
	}
	if strings.Contains(recAll.Body.String(), `"totalFileCount"`) || strings.Contains(recAll.Body.String(), `"hasMore"`) {
		t.Fatalf("unpaginated payload must omit pagination metadata for legacy compat: %s", recAll.Body.String())
	}

	// 2. Page 1: offset=0, limit=2
	recP1 := httptest.NewRecorder()
	p.HandleCascadeChanges(recP1, httptest.NewRequest(http.MethodPost, "/gateway/cascade/changes", strings.NewReader(`{"cascadeId":"cid-page-1","offset":0,"limit":2}`)))
	if recP1.Code != http.StatusOK {
		t.Fatalf("page1 status=%d", recP1.Code)
	}
	var p1 CascadeChangesResponse
	if err := json.Unmarshal(recP1.Body.Bytes(), &p1); err != nil {
		t.Fatal(err)
	}
	if len(p1.Files) != 2 || p1.FileCount != 2 || p1.TotalFileCount != 3 || !p1.HasMore || p1.Additions != 3 || p1.Deletions != 1 || !p1.HasChanges {
		t.Fatalf("unexpected page1: %+v", p1)
	}

	// 3. Page 2: offset=2, limit=2
	recP2 := httptest.NewRecorder()
	p.HandleCascadeChanges(recP2, httptest.NewRequest(http.MethodPost, "/gateway/cascade/changes", strings.NewReader(`{"cascadeId":"cid-page-1","offset":2,"limit":2}`)))
	var p2 CascadeChangesResponse
	if err := json.Unmarshal(recP2.Body.Bytes(), &p2); err != nil {
		t.Fatal(err)
	}
	if len(p2.Files) != 1 || p2.FileCount != 1 || p2.TotalFileCount != 3 || p2.Offset != 2 || p2.HasMore || p2.Files[0].FileName != "c.go" {
		t.Fatalf("unexpected page2: %+v", p2)
	}
	if recP1.Header().Get("ETag") == recP2.Header().Get("ETag") {
		t.Fatalf("different pages must produce distinct ETags")
	}

	// 4. Out-of-range page returns empty array (non-null) with hasMore=false and totalFileCount=3
	recEmpty := httptest.NewRecorder()
	p.HandleCascadeChanges(recEmpty, httptest.NewRequest(http.MethodPost, "/gateway/cascade/changes", strings.NewReader(`{"cascadeId":"cid-page-1","offset":10,"limit":2}`)))
	var pEmpty CascadeChangesResponse
	if err := json.Unmarshal(recEmpty.Body.Bytes(), &pEmpty); err != nil {
		t.Fatal(err)
	}
	if pEmpty.Files == nil || len(pEmpty.Files) != 0 || pEmpty.FileCount != 0 || pEmpty.TotalFileCount != 3 || pEmpty.HasMore || !pEmpty.HasChanges {
		t.Fatalf("unexpected empty page: %+v", pEmpty)
	}
}

func TestV238_DesktopL10nNew238StringsAllFourLanguages(t *testing.T) {
	sample := []byte(`var cfg=[{label:"Same conversation each run",description:"Hide your name, email, and profile photo from the greeting, settings, and feedback screens."},{title:"Gemini API Key",tooltip:"Good voice call",subtitle:"Runs on this machine"}];`)

	expectations := map[string][]string{
		i18n.LangZh:     {"每次运行复用同一会话", "在欢迎页、设置与反馈界面中隐藏您的姓名、邮箱和头像。", "Gemini API 密钥", "通话体验良好", "在本机运行"},
		i18n.LangZhHant: {"每次執行沿用同一對話", "在歡迎畫面、設定與意見回饋頁面中隱藏您的姓名、電子郵件與大頭貼。", "Gemini API 金鑰", "通話體驗良好", "在本機執行"},
		i18n.LangJa:     {"毎回同じ会話を使用", "挨拶画面、設定、フィードバック画面で名前、メールアドレス、プロフィール写真を非表示にします。", "Gemini API キー", "良い音声通話", "このマシンで実行"},
		i18n.LangTr:     {"Her çalıştırmada aynı sohbet", "Karşılama, ayarlar ve geri bildirim ekranlarında adınızı, e-postanızı ve profil fotoğrafınızı gizleyin.", "Gemini API Anahtarı", "İyi sesli arama", "Bu makinede çalışır"},
		i18n.LangVi:     {"Dùng cùng một cuộc trò chuyện mỗi lần chạy", "Ẩn tên, email và ảnh đại diện của bạn khỏi màn hình chào mừng, cài đặt và phản hồi.", "Khóa API Gemini", "Cuộc gọi thoại tốt", "Chạy trên máy này"},
		i18n.LangKo:     {"매 실행마다 같은 대화 사용", "환영 화면, 설정 및 피드백 화면에서 이름, 이메일 및 프로필 사진을 숨겨요.", "Gemini API 키", "좋은 음성 통화", "이 기기에서 실행"},
		i18n.LangPtBR:   {"Mesma conversa a cada execução", "Oculte seu nome, e-mail e foto de perfil das telas de boas-vindas, configurações e feedback.", "Chave de API Gemini", "Boa chamada de voz", "Executa nesta máquina"},
		i18n.LangRu:     {"Один и тот же диалог при каждом запуске", "Скрывайте имя, эл. почту и фото профиля на экранах приветствия, настроек и обратной связи.", "Ключ Gemini API", "Хороший голосовой звонок", "Выполняется на этом компьютере"},
		i18n.LangEs:     {"Misma conversación en cada ejecución", "Oculta tu nombre, correo y foto de perfil en las pantallas de bienvenida, ajustes y comentarios.", "Clave de API de Gemini", "Buena llamada de voz", "Se ejecuta en este equipo"},
		i18n.LangDe:     {"Bei jedem Lauf derselbe Chat", "Blende deinen Namen, deine E-Mail-Adresse und dein Profilfoto auf den Begrüßungs-, Einstellungs- und Feedback-Bildschirmen aus.", "Gemini API-Schlüssel", "Guter Sprachanruf", "Läuft auf diesem Gerät"},
		i18n.LangFr:     {"Même conversation à chaque exécution", "Masquez votre nom, votre adresse e-mail et votre photo de profil des écrans d'accueil, de paramètres et de commentaires.", "Clé API Gemini", "Bon appel vocal", "S'exécute sur cette machine"},
		i18n.LangId:     {"Percakapan yang sama setiap kali dijalankan", "Sembunyikan nama, email, dan foto profil Anda dari layar sapaan, pengaturan, dan masukan.", "Kunci API Gemini", "Panggilan suara baik", "Berjalan di perangkat ini"},
		i18n.LangTh:     {"ใช้การสนทนาเดิมทุกครั้งที่เรียกใช้", "ซ่อนชื่อ อีเมล และรูปโปรไฟล์ของคุณจากหน้าจอต้อนรับ การตั้งค่า และข้อเสนอแนะ", "คีย์ API ของ Gemini", "การสนทนาด้วยเสียงดี", "ทำงานบนเครื่องนี้"},
		i18n.LangIt:     {"Stessa conversazione a ogni esecuzione", "Nascondi nome, e-mail e foto profilo dalle schermate di benvenuto, impostazioni e feedback.", "Chiave API Gemini", "Buona chiamata vocale", "In esecuzione su questa macchina"},
		i18n.LangPl:     {"Ta sama rozmowa przy każdym uruchomieniu", "Ukryj imię, adres e-mail i zdjęcie profilowe na ekranach powitalnym, ustawień i opinii.", "Klucz API Gemini", "Dobre połączenie głosowe", "Działa na tym komputerze"},
		i18n.LangAr:     {"نفس المحادثة في كل تشغيل", "إخفاء اسمك وبريدك الإلكتروني وصورة ملفك الشخصي من شاشات الترحيب والإعدادات والملاحظات.", "مفتاح Gemini API", "مكالمة صوتية جيدة", "يعمل على هذا الجهاز"},
		i18n.LangUk:     {"Та сама розмова під час кожного запуску", "Приховайте своє ім'я, електронну пошту та фото профілю на екранах привітання, налаштувань і відгуку.", "Ключ Gemini API", "Вдалий голосовий виклик", "Виконується на цьому комп'ютері"},
		i18n.LangHe:     {"אותה שיחה בכל הרצה", "הסתר את שמך, כתובת האימייל ותמונת הפרופיל ממסכי הפתיחה, ההגדרות והמשוב.", "מפתח Gemini API", "שיחה קולית טובה", "פועל במחשב זה"},
		i18n.LangMs:     {"Perbualan sama setiap kali dijalankan", "Sembunyikan nama, e-mel dan foto profil anda daripada skrin alu-aluan, tetapan dan maklum balas.", "Kunci API Gemini", "Panggilan suara baik", "Berjalan pada komputer ini"},
	}

	for lang, wants := range expectations {
		out := string(LocalizeMainJSForLang(sample, lang))
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("[%s] missing translated 2.38.0 string %q in:\n%s", lang, want, out)
			}
		}
	}
}

func TestV238_PatchMainJSDevirtualizedDisposeGC(t *testing.T) {
	in238 := []byte(`function dub(a,b,c){c.gcTimer!==void 0&&clearTimeout(c.gcTimer);c.gcTimer=setTimeout(()=>{a.JSC$10072__states.get(b)===c&&c.holds<=0&&cub(a,b)},3E4)}`)
	out238 := string(PatchMainJS(in238))
	want238 := `c.gcTimer=setTimeout(()=>{a.JSC$10072__states.get(b)===c&&c.holds<=0&&cub(a,b)},0)`
	if !strings.Contains(out238, want238) {
		t.Fatalf("expected 2.38.0 gcTimer 3E4 to be patched to 0, got: %s", out238)
	}

	inLegacy := []byte(`this._scheduleGc=a=>{this._gc=setTimeout(()=>{this._disposeEntry(a)},3E4)}`)
	outLegacy := string(PatchMainJS(inLegacy))
	if !strings.Contains(outLegacy, `this._disposeEntry(a)},0)`) {
		t.Fatalf("expected legacy _disposeEntry 3E4 to still be patched to 0, got: %s", outLegacy)
	}
}
