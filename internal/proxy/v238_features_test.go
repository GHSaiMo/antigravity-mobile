package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
		tmpHome := t.TempDir()
		t.Setenv("HOME", tmpHome)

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
