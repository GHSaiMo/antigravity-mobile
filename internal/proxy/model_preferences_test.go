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
)

func writeCockpitCurrentAccount(t *testing.T, homeDir, email string) {
	t.Helper()
	dir := filepath.Join(homeDir, ".antigravity_cockpit")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir cockpit dir: %v", err)
	}
	payload, _ := json.Marshal(map[string]string{"email": email})
	if err := os.WriteFile(filepath.Join(dir, "current_account.json"), payload, 0644); err != nil {
		t.Fatalf("write current_account.json: %v", err)
	}
}

func TestHandleModelPreferencesPerAccountAndLastWriteWins(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")

	writeCockpitCurrentAccount(t, tmpHome, "Alice@Example.com")
	p := &Proxy{}

	// 1. Initial GET returns uncustomized for Alice.
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/model-preferences", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET initial status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var initial ModelPreferencesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &initial); err != nil {
		t.Fatalf("unmarshal initial: %v", err)
	}
	if initial.Customized || initial.Account != "alice@example.com" {
		t.Fatalf("initial = %+v, want customized=false account=alice@example.com", initial)
	}

	// 2. Device A writes preferences for Alice.
	putBody := `{"favoriteModel1":"gemini-4-neon-xhigh","favoriteModel2":"gemini-4-neon-high"}`
	putRec := httptest.NewRecorder()
	p.ServeHTTP(putRec, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences", bytes.NewBufferString(putBody)))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT Alice status = %d, want 200; body=%s", putRec.Code, putRec.Body.String())
	}
	var savedA ModelPreferencesResponse
	if err := json.Unmarshal(putRec.Body.Bytes(), &savedA); err != nil {
		t.Fatalf("unmarshal savedA: %v", err)
	}
	if !savedA.Customized || savedA.Source != "account" || savedA.Account != "alice@example.com" ||
		savedA.FavoriteModel1 != "gemini-4-neon-xhigh" || savedA.FavoriteModel2 != "gemini-4-neon-high" || savedA.UpdatedAt == "" {
		t.Fatalf("savedA = %+v", savedA)
	}

	// 3. Reinstalled device / Device B checks /gateway/models -> gets Alice's saved preferences embedded.
	modelsRec := httptest.NewRecorder()
	p.ServeHTTP(modelsRec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	if modelsRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/models status = %d", modelsRec.Code)
	}
	var modelsResp ModelsResponse
	if err := json.Unmarshal(modelsRec.Body.Bytes(), &modelsResp); err != nil {
		t.Fatalf("unmarshal modelsResp: %v", err)
	}
	if modelsResp.AccountEmail != "alice@example.com" || modelsResp.ModelPreferences == nil ||
		!modelsResp.ModelPreferences.Customized ||
		modelsResp.ModelPreferences.FavoriteModel1 != "gemini-4-neon-xhigh" ||
		modelsResp.ModelPreferences.FavoriteModel2 != "gemini-4-neon-high" {
		t.Fatalf("modelsResp prefs = %+v (email=%q)", modelsResp.ModelPreferences, modelsResp.AccountEmail)
	}

	// 4. Device B updates only favoriteModel2 for Alice -> Last-Write-Wins merges favoriteModel1.
	putRec2 := httptest.NewRecorder()
	p.ServeHTTP(putRec2, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences", bytes.NewBufferString(`{"favoriteModel2":"claude-opus-5-5-high"}`)))
	if putRec2.Code != http.StatusOK {
		t.Fatalf("PUT partial status = %d", putRec2.Code)
	}
	var savedA2 ModelPreferencesResponse
	if err := json.Unmarshal(putRec2.Body.Bytes(), &savedA2); err != nil {
		t.Fatalf("unmarshal savedA2: %v", err)
	}
	if savedA2.FavoriteModel1 != "gemini-4-neon-xhigh" || savedA2.FavoriteModel2 != "claude-opus-5-5-high" {
		t.Fatalf("savedA2 = %+v, want merged fav1+fav2", savedA2)
	}

	// 5. Switch active account to Bob (unconfigured yet) -> inherits default fallback cleanly.
	writeCockpitCurrentAccount(t, tmpHome, "bob@example.com")
	bobGet := httptest.NewRecorder()
	p.ServeHTTP(bobGet, httptest.NewRequest(http.MethodGet, "/gateway/model-preferences", nil))
	var bobInitial ModelPreferencesResponse
	if err := json.Unmarshal(bobGet.Body.Bytes(), &bobInitial); err != nil {
		t.Fatalf("unmarshal bobInitial: %v", err)
	}
	if !bobInitial.Customized || bobInitial.Source != "default" || bobInitial.Account != "bob@example.com" ||
		bobInitial.FavoriteModel1 != "gemini-4-neon-xhigh" {
		t.Fatalf("bobInitial = %+v, want default inheritance", bobInitial)
	}

	// 6. Save Bob's own preferences -> stored separately under Bob without clobbering Alice.
	bobPut := httptest.NewRecorder()
	p.ServeHTTP(bobPut, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences", bytes.NewBufferString(`{"favoriteModel1":"gemini-4-carbon-high","favoriteModel2":"claude-sonnet-5-5-high"}`)))
	if bobPut.Code != http.StatusOK {
		t.Fatalf("PUT Bob status = %d", bobPut.Code)
	}

	// 7. Switch BACK to Alice -> Alice's exact saved settings are restored!
	writeCockpitCurrentAccount(t, tmpHome, "alice@example.com")
	aliceBack := httptest.NewRecorder()
	p.ServeHTTP(aliceBack, httptest.NewRequest(http.MethodGet, "/gateway/model-preferences", nil))
	var aliceRestored ModelPreferencesResponse
	if err := json.Unmarshal(aliceBack.Body.Bytes(), &aliceRestored); err != nil {
		t.Fatalf("unmarshal aliceRestored: %v", err)
	}
	if !aliceRestored.Customized || aliceRestored.Source != "account" ||
		aliceRestored.FavoriteModel1 != "gemini-4-neon-xhigh" ||
		aliceRestored.FavoriteModel2 != "claude-opus-5-5-high" {
		t.Fatalf("aliceRestored = %+v, want Alice's saved pair restored", aliceRestored)
	}

	// 8. DELETE resets Alice's account entry.
	delRec := httptest.NewRecorder()
	p.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/gateway/model-preferences", nil))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE Alice status = %d", delRec.Code)
	}
}

func TestHandleModelPreferencesIfUnsetAndValidation(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
	writeCockpitCurrentAccount(t, tmpHome, "user@example.com")

	p := &Proxy{}

	// ifUnset seeds when store is empty.
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences",
		bytes.NewBufferString(`{"favoriteModel1":"gemini-4-neon-xhigh","favoriteModel2":"gemini-4-neon-high","ifUnset":true}`)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("seed ifUnset status = %d, body=%s", rec1.Code, rec1.Body.String())
	}
	var seeded ModelPreferencesResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &seeded)
	if !seeded.Customized || seeded.FavoriteModel1 != "gemini-4-neon-xhigh" {
		t.Fatalf("seeded = %+v", seeded)
	}

	// Second ifUnset does NOT overwrite existing preference.
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences",
		bytes.NewBufferString(`{"favoriteModel1":"gemini-3.8-flash-high","favoriteModel2":"claude-opus-4-6-thinking","ifUnset":true}`)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("second ifUnset status = %d", rec2.Code)
	}
	var kept ModelPreferencesResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &kept)
	if kept.FavoriteModel1 != "gemini-4-neon-xhigh" || kept.FavoriteModel2 != "gemini-4-neon-high" {
		t.Fatalf("second ifUnset overwrote existing prefs: %+v", kept)
	}

	// Validation checks.
	badCases := []struct {
		name string
		body string
	}{
		{"empty pair", `{}`},
		{"control char", `{"favoriteModel1":"gemini\n4"}`},
		{"bad account", `{"account":"../evil","favoriteModel1":"gemini-4-neon-high"}`},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences", bytes.NewBufferString(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestOrchestratorExecutorModelSettingEndToEnd(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
	writeCockpitCurrentAccount(t, tmpHome, "ultra@example.com")

	// Pre-populate unrelated keys in ~/.gemini/config/config.json to verify preservation.
	cfgDir := filepath.Join(tmpHome, ".gemini", "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"themeMode":"dark","permissionPreset":"AGENT_PERMISSION_PRESET_AUTO"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	rawOpts := []ModelOption{
		{ID: "gemini-4-neon-low", Name: "Gemini 4 Neon (Low)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M534"},
		{ID: "gemini-4-neon-high", Name: "Gemini 4 Neon (High)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M532"},
		{ID: "gemini-4-neon-xhigh", Name: "Gemini 4 Neon (XHigh)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M535"},
		{ID: "gemini-4-hydrogen-medium", Name: "Gemini 4 Hydrogen (Medium)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M526"},
		{ID: "gemini-4-hydrogen-high", Name: "Gemini 4 Hydrogen (High)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M525"},
		{ID: "gemini-4-hydrogen-xhigh", Name: "Gemini 4 Hydrogen (XHigh)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M528"},
		{ID: "claude-sonnet-5-5-low", Name: "Claude Sonnet 5.5 (Low)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M403"},
		{ID: "claude-sonnet-5-5-medium", Name: "Claude Sonnet 5.5 (Medium)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M404"},
		{ID: "claude-sonnet-5-5-high", Name: "Claude Sonnet 5.5 (High)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M405"},
		{ID: "claude-opus-5-5-high", Name: "Claude Opus 5.5 (High)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M402"},
		{ID: "gemini-pro-orchestrator-neon", Name: "Orchestrator (Neon)", Provider: "orchestrator", Enum: "MODEL_PLACEHOLDER_M537"},
	}
	byID := map[string]ModelOption{}
	byEnum := map[string]ModelOption{}
	for _, opt := range rawOpts {
		byID[strings.ToLower(opt.ID)] = opt
		byEnum[opt.Enum] = opt
	}
	roles := &orchestratorRoles{
		Enabled:       true,
		Orchestrators: []string{"gemini-4-neon", "claude-opus-5-5"},
		Executors:     []string{"gemini-4-hydrogen", "gemini-4-neon", "claude-sonnet-5-5"},
	}

	// Non-Ultra (no orchestrator anchor) must produce zero executor options.
	var noAnchor []ModelOption
	for _, o := range rawOpts {
		if o.Provider != "orchestrator" {
			noAnchor = append(noAnchor, o)
		}
	}
	if got := collectAllOrchestratorExecutorOptions(noAnchor, byID, roles); len(got) != 0 {
		t.Fatalf("expected 0 executor options without orchestrator anchor, got %d", len(got))
	}

	// Ultra account expands ALL effort tiers across executor families in priority order.
	execOpts := collectAllOrchestratorExecutorOptions(rawOpts, byID, roles)
	wantOrder := []string{
		"gemini-4-hydrogen-xhigh", "gemini-4-hydrogen-high", "gemini-4-hydrogen-medium",
		"gemini-4-neon-xhigh", "gemini-4-neon-high", "gemini-4-neon-low",
		"claude-sonnet-5-5-high", "claude-sonnet-5-5-medium", "claude-sonnet-5-5-low",
	}
	if len(execOpts) != len(wantOrder) {
		t.Fatalf("execOpts len = %d, want %d: %+v", len(execOpts), len(wantOrder), execOpts)
	}
	for i, wantID := range wantOrder {
		if execOpts[i].ID != wantID {
			t.Fatalf("execOpts[%d] = %s, want %s", i, execOpts[i].ID, wantID)
		}
	}

	// Seed liveModels with metadata and restore cleanly afterward.
	origLive := liveModels
	liveModels = &modelRegistry{generation: 1}
	t.Cleanup(func() { liveModels = origLive })

	merged, orchSpecs, orchByPlanner := expandOrchestratorOptions(rawOpts, byID, roles, "")
	liveModels.setWithOrchestratorMetaIfGen(1, merged, rawOpts, byID, byEnum, "gemini-4-neon-high", orchSpecs, orchByPlanner, roles, execOpts, "")

	p := &Proxy{}

	// 1. Default state: unset -> "" and default execution model is gemini-4-hydrogen-high (M525).
	if spec, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-high"); !ok || spec.ExecutionEnum != "MODEL_PLACEHOLDER_M525" {
		t.Fatalf("initial spec = %+v (ok=%v), want M525", spec, ok)
	}

	// 2. PUT only orchestratorExecutorModel = claude-sonnet-5-5-medium (non-high effort tier!).
	putRec := httptest.NewRecorder()
	p.ServeHTTP(putRec, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences",
		bytes.NewBufferString(`{"orchestratorExecutorModel":"claude-sonnet-5-5-medium"}`)))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT orchestratorExecutorModel status = %d, body=%s", putRec.Code, putRec.Body.String())
	}
	var putResp ModelPreferencesResponse
	if err := json.Unmarshal(putRec.Body.Bytes(), &putResp); err != nil {
		t.Fatalf("unmarshal putResp: %v", err)
	}
	if putResp.OrchestratorExecutorModel != "claude-sonnet-5-5-medium" {
		t.Fatalf("putResp.OrchestratorExecutorModel = %q, want claude-sonnet-5-5-medium", putResp.OrchestratorExecutorModel)
	}

	// Verify ~/.gemini/config/config.json persisted the protobuf enum string and kept existing keys.
	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var cfgDoc map[string]interface{}
	if err := json.Unmarshal(rawCfg, &cfgDoc); err != nil {
		t.Fatal(err)
	}
	us := cfgDoc["userSettings"].(map[string]interface{})
	if us["orchestratorExecutorModel"] != "MODEL_PLACEHOLDER_M404" {
		t.Fatalf("config.json orchestratorExecutorModel = %v, want MODEL_PLACEHOLDER_M404", us["orchestratorExecutorModel"])
	}
	if us["themeMode"] != "dark" || us["permissionPreset"] != "AGENT_PERMISSION_PRESET_AUTO" {
		t.Fatalf("unrelated userSettings overwritten: %+v", us)
	}

	// Verify live orchSpecs updated immediately in memory.
	if spec, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-high"); !ok || spec.ExecutionEnum != "MODEL_PLACEHOLDER_M404" || spec.ExecutionModelID != "claude-sonnet-5-5-medium" {
		t.Fatalf("updated spec = %+v (ok=%v), want M404/claude-sonnet-5-5-medium", spec, ok)
	}

	// 3. Reject non-executor model (claude-opus-5-5-high is planner-only, not in roles.Executors).
	badRec := httptest.NewRecorder()
	p.ServeHTTP(badRec, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences",
		bytes.NewBufferString(`{"orchestratorExecutorModel":"claude-opus-5-5-high"}`)))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("non-executor PUT status = %d, want 400; body=%s", badRec.Code, badRec.Body.String())
	}

	// 4. External desktop change to config.json is picked up on GET /gateway/models and refreshes orchSpecs.
	us["orchestratorExecutorModel"] = "MODEL_PLACEHOLDER_M535" // gemini-4-neon-xhigh
	buf, _ := json.Marshal(cfgDoc)
	if err := os.WriteFile(cfgPath, buf, 0o600); err != nil {
		t.Fatal(err)
	}
	modelsRec := httptest.NewRecorder()
	p.ServeHTTP(modelsRec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	if modelsRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/models status = %d, body=%s", modelsRec.Code, modelsRec.Body.String())
	}
	var modelsResp ModelsResponse
	if err := json.Unmarshal(modelsRec.Body.Bytes(), &modelsResp); err != nil {
		t.Fatal(err)
	}
	if modelsResp.OrchestratorExecutorModel != "gemini-4-neon-xhigh" {
		t.Fatalf("modelsResp.OrchestratorExecutorModel = %q, want gemini-4-neon-xhigh", modelsResp.OrchestratorExecutorModel)
	}
	if len(modelsResp.OrchestratorExecutorOptions) != len(wantOrder) {
		t.Fatalf("modelsResp.OrchestratorExecutorOptions len = %d, want %d", len(modelsResp.OrchestratorExecutorOptions), len(wantOrder))
	}
	// Planner Neon (High, M532) != Executor Neon (XHigh, M535) -> uses M535;
	// Planner Neon (XHigh, M535) == Executor Neon (XHigh, M535) -> falls back to Hydrogen (High, M525)!
	if spec, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-high"); !ok || spec.ExecutionEnum != "MODEL_PLACEHOLDER_M535" {
		t.Fatalf("neon-high spec = %+v, want M535", spec)
	}
	if spec, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-xhigh"); !ok || spec.ExecutionEnum != "MODEL_PLACEHOLDER_M525" {
		t.Fatalf("neon-xhigh collision fallback spec = %+v, want M525", spec)
	}

	// 5. Clearing back to Auto ("") deletes userSettings.orchestratorExecutorModel and restores default M525.
	clearRec := httptest.NewRecorder()
	p.ServeHTTP(clearRec, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences",
		bytes.NewBufferString(`{"orchestratorExecutorModel":""}`)))
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear PUT status = %d, body=%s", clearRec.Code, clearRec.Body.String())
	}
	rawCfgAfter, _ := os.ReadFile(cfgPath)
	var cfgDocAfter map[string]interface{}
	_ = json.Unmarshal(rawCfgAfter, &cfgDocAfter)
	if _, exists := cfgDocAfter["userSettings"].(map[string]interface{})["orchestratorExecutorModel"]; exists {
		t.Fatalf("expected orchestratorExecutorModel deleted from config.json, got %s", string(rawCfgAfter))
	}
	if spec, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-high"); !ok || spec.ExecutionEnum != "MODEL_PLACEHOLDER_M525" {
		t.Fatalf("after clear spec = %+v, want M525", spec)
	}
}
