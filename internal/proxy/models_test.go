package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func zeroTime() time.Time { return time.Time{} }

// resetLiveModels isolates the process-wide registry between tests.
func resetLiveModels(t *testing.T) {
	t.Helper()
	liveModels.waitIdle(2 * time.Second)
	liveModels.mu.Lock()
	savedOptions, savedRawOptions, savedByID, savedByEnum := liveModels.options, liveModels.rawOptions, liveModels.byID, liveModels.byEnum
	savedOfficialDef := liveModels.officialDef
	savedInternalByID, savedUnavailableIDs := liveModels.internalByID, liveModels.unavailableIDs
	savedOrchSpecs, savedOrchByEnum := liveModels.orchSpecs, liveModels.orchByPlannerEnum
	savedOrchRoles, savedOrchExecOpts, savedLastPrefExec := liveModels.orchRoles, liveModels.orchExecutorOptions, liveModels.lastPreferredExec
	savedFetched, savedAttempt := liveModels.fetchedAt, liveModels.lastAttempt
	liveModels.options, liveModels.rawOptions, liveModels.byID, liveModels.byEnum = nil, nil, nil, nil
	liveModels.officialDef = ""
	liveModels.internalByID, liveModels.unavailableIDs = nil, nil
	liveModels.orchSpecs, liveModels.orchByPlannerEnum = nil, nil
	liveModels.orchRoles, liveModels.orchExecutorOptions, liveModels.lastPreferredExec = nil, nil, ""
	liveModels.fetchedAt, liveModels.lastAttempt = zeroTime(), zeroTime()
	liveModels.generation++
	liveModels.mu.Unlock()
	t.Cleanup(func() {
		liveModels.waitIdle(2 * time.Second)
		liveModels.mu.Lock()
		liveModels.options, liveModels.rawOptions, liveModels.byID, liveModels.byEnum = savedOptions, savedRawOptions, savedByID, savedByEnum
		liveModels.officialDef = savedOfficialDef
		liveModels.internalByID, liveModels.unavailableIDs = savedInternalByID, savedUnavailableIDs
		liveModels.orchSpecs, liveModels.orchByPlannerEnum = savedOrchSpecs, savedOrchByEnum
		liveModels.orchRoles, liveModels.orchExecutorOptions, liveModels.lastPreferredExec = savedOrchRoles, savedOrchExecOpts, savedLastPrefExec
		liveModels.fetchedAt, liveModels.lastAttempt = savedFetched, savedAttempt
		liveModels.generation++
		liveModels.mu.Unlock()
	})
}

// realisticModels reproduces the shapes seen from a real GetAvailableModels response:
// internal placeholders, duplicate display names behind legacy ids, and a non-recommended model.
func realisticModels() map[string]upstreamModel {
	g := "MODEL_PROVIDER_GOOGLE"
	a := "MODEL_PROVIDER_ANTHROPIC"
	return map[string]upstreamModel{
		"chat_20706":               {Model: "MODEL_CHAT_20706", IsInternal: true},
		"claude-opus-4-6-thinking": {DisplayName: "Claude Opus 4.6 (Thinking)", Model: "MODEL_PLACEHOLDER_M26", ModelProvider: a, Recommended: true, Thinking: true, SupportsImages: true},
		"claude-sonnet-4-6":        {DisplayName: "Claude Sonnet 4.6 (Thinking)", Model: "MODEL_PLACEHOLDER_M35", ModelProvider: a, Recommended: true},
		"gemini-3.8-flash-high":    {DisplayName: "Gemini 3.8 Flash (High)", Model: "MODEL_PLACEHOLDER_M318", ModelProvider: g, Recommended: true, TagTitle: "Leaving Soon"},
		"gemini-3.8-flash-medium":  {DisplayName: "Gemini 3.8 Flash (Medium)", Model: "MODEL_PLACEHOLDER_M319", ModelProvider: g, Recommended: true, TagTitle: "Leaving Soon"},
		"gemini-3.8-flash-low":     {DisplayName: "Gemini 3.8 Flash (Low)", Model: "MODEL_PLACEHOLDER_M320", ModelProvider: g, Recommended: true, TagTitle: "Leaving Soon"},
		"gemini-3.7-flash-high":    {DisplayName: "Gemini 3.7 Flash (High)", Model: "MODEL_PLACEHOLDER_M298", ModelProvider: g, Recommended: true, TagTitle: "Unavailable"},
		"gemini-3.1-pro-high":      {DisplayName: "Gemini 3.1 Pro (High)", Model: "MODEL_PLACEHOLDER_M37", ModelProvider: g, Recommended: true},
		"gemini-pro-agent":         {DisplayName: "Gemini 3.1 Pro (High)", Model: "MODEL_PLACEHOLDER_M16", ModelProvider: g, Recommended: true, TagTitle: "Leaving Soon"},
		// 同一展示名下的旧 id：应该输给带真实版本号的 id
		"gemini-2.5-flash":      {DisplayName: "Gemini 3.5 Flash Lite", Model: "MODEL_GOOGLE_GEMINI_2_5_FLASH", ModelProvider: g, Recommended: true},
		"gemini-3.5-flash-lite": {DisplayName: "Gemini 3.5 Flash Lite", Model: "MODEL_PLACEHOLDER_M198", ModelProvider: g, Recommended: true},
		// 退役枚举：网关会把它改映射到别的模型，不能出现在候选里
		"gemini-2.5-pro":         {DisplayName: "Gemini 2.5 Pro", Model: "MODEL_GOOGLE_GEMINI_2_5_PRO", ModelProvider: g, Recommended: true},
		"gemini-3.1-flash-image": {DisplayName: "Gemini 3.1 Flash Image", Model: "MODEL_PLACEHOLDER_M21", ModelProvider: g, Recommended: false},
		"gpt-oss-120b-medium":    {DisplayName: "GPT-OSS 120B (Medium)", Model: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", ModelProvider: "MODEL_PROVIDER_OPENAI", Recommended: true},
	}
}

func idsOf(opts []ModelOption, provider string) []string {
	var out []string
	for _, o := range opts {
		if o.Provider == provider {
			out = append(out, o.ID)
		}
	}
	return out
}

func TestBuildModelTables_CurationDedupeAndOrder(t *testing.T) {
	options, byID, byEnum := buildModelTables(realisticModels(), nil)

	// 内部占位、未推荐的模型不出现在候选里，但仍可被查到（用于解析会话里实际用到的模型）
	for _, o := range options {
		if strings.HasPrefix(o.ID, "chat_") || o.ID == "gemini-3.1-flash-image" || o.ID == "gemini-2.5-pro" {
			t.Errorf("%s must not be offered", o.ID)
		}
	}
	if _, ok := byID["gemini-2.5-pro"]; !ok {
		t.Error("retired models stay resolvable by id")
	}
	if _, ok := byID["gemini-3.1-flash-image"]; !ok {
		t.Error("non-recommended models must still resolve by id")
	}
	if _, ok := byID["chat_20706"]; ok {
		t.Error("internal placeholder must not be resolvable")
	}

	// 「Unavailable」的 3.7 不提供选择；「Leaving Soon」的 3.8 Flash 仍保留可选且剥离徽章；
	// 同名去重：Pro (High) 选非 Leaving Soon 的 gemini-3.1-pro-high；Flash Lite 选 3.5 而不是 2.5
	gemini := idsOf(options, "gemini")
	want := []string{
		"gemini-3.8-flash-high", "gemini-3.8-flash-medium", "gemini-3.8-flash-low", // 版本新→旧，同版本 High→Low
		"gemini-3.5-flash-lite",
		"gemini-3.1-pro-high", // 与 -agent 同名，-agent 带「Leaving Soon」且为 -agent 别名，输给 gemini-3.1-pro-high
	}
	if strings.Join(gemini, ",") != strings.Join(want, ",") {
		t.Fatalf("gemini order/dedupe:\n got  %v\n want %v", gemini, want)
	}
	for _, o := range options {
		if strings.HasPrefix(o.ID, "gemini-3.8-flash-") && o.Tag != "" {
			t.Errorf("expected Leaving Soon tag stripped on %s, got %q", o.ID, o.Tag)
		}
	}
	if got := idsOf(options, "claude"); len(got) != 2 || got[0] != "claude-opus-4-6-thinking" && got[1] != "claude-opus-4-6-thinking" {
		t.Fatalf("claude options = %v", got)
	}
	if got := idsOf(options, "other"); len(got) != 0 {
		t.Fatalf("other options = %v, want excluded (no gpt-oss)", got)
	}
	if _, ok := byID["gpt-oss-120b-medium"]; !ok {
		t.Error("excluded gpt-oss model must stay resolvable by id")
	}

	// 枚举反查：别名共用枚举时选真实 id
	if byEnum["MODEL_PLACEHOLDER_M16"].ID != "gemini-pro-agent" || byEnum["MODEL_PLACEHOLDER_M37"].ID != "gemini-3.1-pro-high" {
		t.Errorf("enum reverse map wrong: %+v / %+v", byEnum["MODEL_PLACEHOLDER_M16"], byEnum["MODEL_PLACEHOLDER_M37"])
	}
}

func TestRegistrySnapshotDefaults(t *testing.T) {
	resetLiveModels(t)

	// 未取到实时列表：用内置兜底，且标记 Live=false
	res, live := liveModels.snapshot()
	if live || res.Live || len(res.Models) == 0 {
		t.Fatalf("fallback expected, got live=%v models=%d", live, len(res.Models))
	}
	if res.Defaults["gemini"] != "gemini-4-neon-high" || res.Defaults["claude"] != "claude-opus-4-6-thinking" || res.Defaults["orchestrator"] != "gemini-pro-orchestrator-neon" {
		t.Fatalf("fallback defaults = %v", res.Defaults)
	}

	// 实时列表里没有首选默认值时，退化为该厂商的第一个候选
	raw := realisticModels()
	delete(raw, "gemini-3.8-flash-high")
	delete(raw, "claude-opus-4-6-thinking")
	o, bi, be := buildModelTables(raw, nil)
	liveModels.set(o, bi, be, "")
	res, live = liveModels.snapshot()
	if !live || !res.Live {
		t.Fatal("live list expected")
	}
	if res.Defaults["gemini"] != "gemini-3.8-flash-medium" {
		t.Errorf("gemini default = %q, want first remaining", res.Defaults["gemini"])
	}
	if res.Defaults["claude"] != "claude-sonnet-4-6" {
		t.Errorf("claude default = %q", res.Defaults["claude"])
	}
}

func TestResolveModelEnumPrefersLiveList(t *testing.T) {
	resetLiveModels(t)

	// 注册表为空：沿用静态表
	if got := resolveModelEnum("gemini-3.8-flash-high"); got != "MODEL_PLACEHOLDER_M318" {
		t.Fatalf("static fallback = %q", got)
	}
	if got := resolveModelEnum("gemini-3.5-flash-lite"); got != "" {
		t.Fatalf("unknown id without live list must not resolve, got %q", got)
	}

	o, bi, be := buildModelTables(realisticModels(), nil)
	liveModels.set(o, bi, be, "")

	// 静态表里没有的新模型：靠实时列表解析
	if got := resolveModelEnum("gemini-3.5-flash-lite"); got != "MODEL_PLACEHOLDER_M198" {
		t.Errorf("live-only id = %q", got)
	}
	// 大小写不敏感
	if got := resolveModelEnum("Claude-Sonnet-4-6"); got != "MODEL_PLACEHOLDER_M35" {
		t.Errorf("case-insensitive = %q", got)
	}
	// 退役的 2.5 枚举仍旧映射到 M318，保持历史行为
	if got := resolveModelEnum("gemini-2.5-flash"); got != "MODEL_PLACEHOLDER_M318" {
		t.Errorf("legacy remap = %q", got)
	}
	// 直接传枚举
	if got := resolveModelEnum("MODEL_PLACEHOLDER_M26"); got != "MODEL_PLACEHOLDER_M26" {
		t.Errorf("enum passthrough = %q", got)
	}
}

func TestCanonicalModelNameReverseLookup(t *testing.T) {
	resetLiveModels(t)
	if got := canonicalModelName("MODEL_PLACEHOLDER_M198"); got != "MODEL_PLACEHOLDER_M198" {
		t.Fatalf("unknown enum without live list should stay as is, got %q", got)
	}
	o, bi, be := buildModelTables(realisticModels(), nil)
	liveModels.set(o, bi, be, "")

	if got := canonicalModelName("MODEL_PLACEHOLDER_M198"); got != "gemini-3.5-flash-lite" {
		t.Errorf("new enum => %q", got)
	}
	// 静态表优先，保持既有行为
	if got := canonicalModelName("MODEL_PLACEHOLDER_M26"); got != "claude-opus-4-6-thinking" {
		t.Errorf("static enum => %q", got)
	}
}

func TestDisplayNameResolution(t *testing.T) {
	resetLiveModels(t)
	// 兜底表也能给出展示名
	if got := liveModels.displayName("claude-opus-4-6-thinking"); got != "Claude Opus 4.6 (Thinking)" {
		t.Errorf("fallback display = %q", got)
	}
	o, bi, be := buildModelTables(realisticModels(), nil)
	liveModels.set(o, bi, be, "")
	if got := liveModels.displayName("gemini-3.5-flash-lite"); got != "Gemini 3.5 Flash Lite" {
		t.Errorf("by id = %q", got)
	}
	if got := liveModels.displayName("MODEL_PLACEHOLDER_M319"); got != "Gemini 3.8 Flash (Medium)" {
		t.Errorf("by enum = %q", got)
	}
	if got := liveModels.displayName("nonexistent"); got != "" {
		t.Errorf("unknown => %q", got)
	}
}

func TestGeneratorModelOf(t *testing.T) {
	resetLiveModels(t)
	o, bi, be := buildModelTables(realisticModels(), nil)
	liveModels.set(o, bi, be, "")

	var step TrajectoryStep
	step.Metadata.GeneratorModel = "MODEL_PLACEHOLDER_M319"
	id, name := generatorModelOf(step)
	if id != "gemini-3.8-flash-medium" || name != "Gemini 3.8 Flash (Medium)" {
		t.Errorf("got %q / %q", id, name)
	}

	// 未知枚举不应把裸枚举名暴露给用户
	step.Metadata.GeneratorModel = "MODEL_PLACEHOLDER_M99999"
	if id, name := generatorModelOf(step); id != "" || name != "" {
		t.Errorf("unknown enum leaked: %q / %q", id, name)
	}
	step.Metadata.GeneratorModel = ""
	if id, name := generatorModelOf(step); id != "" || name != "" {
		t.Errorf("empty => %q / %q", id, name)
	}
}

func TestAgentMessagesCarryGeneratorModel(t *testing.T) {
	resetLiveModels(t)
	o, bi, be := buildModelTables(realisticModels(), nil)
	liveModels.set(o, bi, be, "")

	mk := func(typ string) TrajectoryStep { return TrajectoryStep{Type: typ} }
	user := mk("CORTEX_STEP_TYPE_USER_INPUT")
	user.UserInput = &TrajectoryUserInput{UserResponse: "hi"}
	a1 := mk("CORTEX_STEP_TYPE_PLANNER_RESPONSE")
	a1.PlannerResponse = &TrajectoryPlannerResponse{Response: "first"}
	a1.Metadata.GeneratorModel = "MODEL_PLACEHOLDER_M318"
	a2 := a1
	a2.PlannerResponse = &TrajectoryPlannerResponse{Response: "second"}
	a2.Metadata.GeneratorModel = "MODEL_PLACEHOLDER_M26"

	msgs, _ := buildTrajectoryMessages([]TrajectoryStep{user, a1, user, a2})
	var agents []CascadeMessageItem
	for _, m := range msgs {
		if m.Type == "agent" {
			agents = append(agents, m)
		}
	}
	if len(agents) != 2 {
		t.Fatalf("got %d agent messages: %+v", len(agents), msgs)
	}
	if agents[0].Model != "gemini-3.8-flash-high" || agents[0].ModelName != "Gemini 3.8 Flash (High)" {
		t.Errorf("first reply model = %q / %q", agents[0].Model, agents[0].ModelName)
	}
	if agents[1].Model != "claude-opus-4-6-thinking" || agents[1].ModelName != "Claude Opus 4.6 (Thinking)" {
		t.Errorf("second reply model = %q / %q (each reply keeps its own model)", agents[1].Model, agents[1].ModelName)
	}
}

func TestTrajectoryStartedAt(t *testing.T) {
	mk := func(ts string) TrajectoryStep {
		var s TrajectoryStep
		s.Metadata.CreatedAt = ts
		return s
	}
	if got := trajectoryStartedAt(nil); got != "" {
		t.Errorf("nil => %q", got)
	}
	steps := []TrajectoryStep{mk(""), mk("not-a-time"), mk("2026-10-08T04:39:13.864926Z"), mk("2026-10-09T00:00:00Z")}
	if got := trajectoryStartedAt(steps); got != "2026-10-08T04:39:13.864926Z" {
		t.Errorf("first valid timestamp expected, got %q", got)
	}
}

func fakeModelsLS(t *testing.T, calls *atomic.Int32, fail bool) *Proxy {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		if fail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"response": map[string]interface{}{"models": realisticModels()}})
	})
	t.Cleanup(p.Shutdown)
	return p
}

func TestHandleModels_LiveCachesAndRefreshes(t *testing.T) {
	resetLiveModels(t)
	var calls atomic.Int32
	p := fakeModelsLS(t, &calls, false)

	get := func(path string) ModelsResponse {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		p.HandleModels(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		var res ModelsResponse
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}

	res := get("/gateway/models")
	if !res.Live || calls.Load() != 1 {
		t.Fatalf("first call should fetch: live=%v calls=%d", res.Live, calls.Load())
	}
	if res.Defaults["gemini"] != "gemini-3.8-flash-high" || res.Defaults["claude"] != "claude-opus-4-6-thinking" {
		t.Errorf("defaults = %v", res.Defaults)
	}
	get("/gateway/models")
	if calls.Load() != 1 {
		t.Errorf("fresh cache must not refetch, calls=%d", calls.Load())
	}
	get("/gateway/models?refresh=1")
	if calls.Load() != 2 {
		t.Errorf("refresh=1 must refetch, calls=%d", calls.Load())
	}
}

func TestHandleModels_UpstreamFailureFallsBackAndBacksOff(t *testing.T) {
	resetLiveModels(t)
	var calls atomic.Int32
	p := fakeModelsLS(t, &calls, true)

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/gateway/models", nil)
		w := httptest.NewRecorder()
		p.HandleModels(w, req)
		var res ModelsResponse
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		if w.Code != http.StatusOK || res.Live || len(res.Models) == 0 {
			t.Fatalf("fallback list expected on failure: code=%d live=%v n=%d", w.Code, res.Live, len(res.Models))
		}
	}
	if calls.Load() != 1 {
		t.Errorf("failures must back off instead of hammering upstream, calls=%d", calls.Load())
	}

	// 没有上游时同样给兜底
	noUpstream := &Proxy{}
	w := httptest.NewRecorder()
	noUpstream.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	if w.Code != http.StatusOK {
		t.Errorf("no upstream => %d", w.Code)
	}
	w = httptest.NewRecorder()
	noUpstream.HandleModels(w, httptest.NewRequest(http.MethodDelete, "/gateway/models", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE => %d", w.Code)
	}
}

func TestBuildModelTables_UsesVendorCuratedList(t *testing.T) {
	curated := []string{
		"gemini-3.8-flash-high",
		"gemini-3.7-flash-high",
		"claude-sonnet-4-6",
		"claude-opus-4-6-thinking",
		"gpt-oss-120b-medium",
		"no-such-model",         // 官方列表里有、但详细信息里没有：跳过
		"gemini-2.5-pro",        // 退役枚举：跳过
		"gemini-3.8-flash-high", // 重复：只留一个
	}
	options, byID, _ := buildModelTables(realisticModels(), curated)

	var got []string
	for _, o := range options {
		got = append(got, o.ID)
	}
	// 3.7 带「Unavailable」、gpt-oss-120b-medium 已屏蔽：即使官方列表里有也不提供选择；
	// 3.8 Flash 带「Leaving Soon」但在下线前仍保留可选（且剥离 tag）
	want := []string{"gemini-3.8-flash-high", "claude-sonnet-4-6", "claude-opus-4-6-thinking"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("curated list:\n got  %v\n want %v", got, want)
	}
	if options[0].Tag != "" {
		t.Errorf("expected Leaving Soon tag stripped on curated model, got %q", options[0].Tag)
	}
	// 被排除的 gpt-oss-120b-medium 仍可按 id 解析，避免历史会话显示异常
	if _, ok := byID["gpt-oss-120b-medium"]; !ok {
		t.Error("excluded gpt-oss-120b-medium must stay resolvable")
	}
	// 官方列表之外的推荐模型（如 3.5 Flash Lite、3.8 Medium/Low）不再出现，但仍可按 id 解析
	if _, ok := byID["gemini-3.5-flash-lite"]; !ok {
		t.Error("non-listed models must stay resolvable")
	}
	// 被排除的 Unavailable 模型仍可解析，旧会话还在用它时不会丢失
	if _, ok := byID["gemini-3.7-flash-high"]; !ok {
		t.Errorf("gemini-3.7-flash-high must stay resolvable")
	}
}

func TestBuildModelTables_JioLeavingSoonFlashRetainedAndUnavailableExcluded(t *testing.T) {
	resetLiveModels(t)
	g := "MODEL_PROVIDER_GOOGLE"
	a := "MODEL_PROVIDER_ANTHROPIC"
	raw := map[string]upstreamModel{
		"gemini-3.8-flash-high":    {DisplayName: "Gemini 3.8 Flash (High)", Model: "MODEL_PLACEHOLDER_M318", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "Leaving Soon"},
		"gemini-3.8-flash-medium":  {DisplayName: "Gemini 3.8 Flash (Medium)", Model: "MODEL_PLACEHOLDER_M319", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "Leaving Soon"},
		"gemini-3.8-flash-low":     {DisplayName: "Gemini 3.8 Flash (Low)", Model: "MODEL_PLACEHOLDER_M320", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "Leaving Soon"},
		"gemini-3.1-pro-high":      {DisplayName: "Gemini 3.1 Pro (High)", Model: "MODEL_PLACEHOLDER_M37", ModelProvider: g, Recommended: true, TagTitle: "Unavailable"},
		"claude-sonnet-4-6":        {DisplayName: "Claude Sonnet 4.6 (Thinking)", Model: "MODEL_PLACEHOLDER_M35", ModelProvider: a, Recommended: true, Thinking: true},
		"claude-opus-4-6-thinking": {DisplayName: "Claude Opus 4.6 (Thinking)", Model: "MODEL_PLACEHOLDER_M26", ModelProvider: a, Recommended: true, Thinking: true},
		"gpt-oss-120b-medium":      {DisplayName: "GPT-OSS 120B (Medium)", Model: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", ModelProvider: "MODEL_PROVIDER_OPENAI", Recommended: true, TagTitle: "Notice"},
	}
	curated := []string{
		"gemini-3.8-flash-high",
		"gemini-3.8-flash-medium",
		"gemini-3.8-flash-low",
		"gemini-3.1-pro-high",
		"claude-sonnet-4-6",
		"claude-opus-4-6-thinking",
		"gpt-oss-120b-medium",
	}

	for _, tc := range []struct {
		name    string
		curated []string
	}{
		{name: "curated", curated: curated},
		{name: "heuristic", curated: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, byID, byEnum := buildModelTables(raw, tc.curated)
			gemini := idsOf(opts, "gemini")
			wantGemini := "gemini-3.8-flash-high,gemini-3.8-flash-medium,gemini-3.8-flash-low"
			if strings.Join(gemini, ",") != wantGemini {
				t.Fatalf("gemini options = %v, want %s", gemini, wantGemini)
			}
			for _, o := range opts {
				if o.Tag != "" {
					t.Errorf("unexpected tag %q on %s", o.Tag, o.ID)
				}
			}
			if _, ok := byID["gemini-3.1-pro-high"]; !ok {
				t.Errorf("unavailable model must remain resolvable in byID")
			}
			liveModels.set(opts, byID, byEnum, "")
			res, live := liveModels.snapshot()
			if !live || res.Defaults["gemini"] != "gemini-3.8-flash-high" {
				t.Fatalf("expected gemini default gemini-3.8-flash-high, got live=%v defaults=%v", live, res.Defaults)
			}
		})
	}
}

func TestBuildModelTables_ExcludesDisabledPlanGatedModels(t *testing.T) {
	resetLiveModels(t)
	g := "MODEL_PROVIDER_GOOGLE"
	a := "MODEL_PROVIDER_ANTHROPIC"
	raw := map[string]upstreamModel{
		"gemini-4-hydrogen-high":   {DisplayName: "Gemini 4 Hydrogen (High)", Model: "MODEL_PLACEHOLDER_M525", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-4-hydrogen-xhigh":  {DisplayName: "Gemini 4 Hydrogen (XHigh)", Model: "MODEL_PLACEHOLDER_M528", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-4-hydrogen-medium": {DisplayName: "Gemini 4 Hydrogen (Medium)", Model: "MODEL_PLACEHOLDER_M526", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-4-hydrogen-low":    {DisplayName: "Gemini 4 Hydrogen (Low)", Model: "MODEL_PLACEHOLDER_M527", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-3.8-flash-high":    {DisplayName: "Gemini 3.8 Flash (High)", Model: "MODEL_PLACEHOLDER_M318", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "Leaving Soon"},
		"gemini-3.8-flash-medium":  {DisplayName: "Gemini 3.8 Flash (Medium)", Model: "MODEL_PLACEHOLDER_M319", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "Leaving Soon"},
		"gemini-3.8-flash-low":     {DisplayName: "Gemini 3.8 Flash (Low)", Model: "MODEL_PLACEHOLDER_M320", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "Leaving Soon"},
		"gemini-4-carbon-disabled": {DisplayName: "Gemini 4 Carbon", Model: "MODEL_PLACEHOLDER_M670", ModelProvider: g, Recommended: true, Disabled: true, TagTitle: "Paid Pro"},
		"gemini-4-argon-disabled":  {DisplayName: "Gemini 4 Argon", Model: "MODEL_PLACEHOLDER_M421", ModelProvider: g, Recommended: true, Disabled: true, TagTitle: "Paid Pro"},
		"gemini-4-neon-disabled":   {DisplayName: "Gemini 4 Neon", Model: "MODEL_PLACEHOLDER_M536", ModelProvider: g, Recommended: true, Disabled: true, TagTitle: "Paid Pro"},
		"gemini-4-flag-only":       {DisplayName: "Gemini 4 Flag Only", Model: "MODEL_PLACEHOLDER_M991", ModelProvider: g, Recommended: true, Disabled: true, TagTitle: "Paid Pro"},
		"gemini-4-suffix-disabled": {DisplayName: "Gemini 4 Suffix Disabled", Model: "MODEL_PLACEHOLDER_M992", ModelProvider: g, Recommended: true, Disabled: false, TagTitle: "Paid Pro"},
		"claude-sonnet-4-6":        {DisplayName: "Claude Sonnet 4.6 (Thinking)", Model: "MODEL_PLACEHOLDER_M35", ModelProvider: a, Recommended: true, Thinking: true, TagTitle: "Notice"},
		"claude-opus-4-6-thinking": {DisplayName: "Claude Opus 4.6 (Thinking)", Model: "MODEL_PLACEHOLDER_M26", ModelProvider: a, Recommended: true, Thinking: true, TagTitle: "Notice"},
		"gpt-oss-120b-medium":      {DisplayName: "GPT-OSS 120B (Medium)", Model: "MODEL_OPENAI_GPT_OSS_120B_MEDIUM", ModelProvider: "MODEL_PROVIDER_OPENAI", Recommended: true, TagTitle: "Notice"},
	}
	curated := []string{
		"gemini-4-hydrogen-high",
		"gemini-4-hydrogen-xhigh",
		"gemini-4-hydrogen-medium",
		"gemini-4-hydrogen-low",
		"gemini-3.8-flash-high",
		"gemini-3.8-flash-medium",
		"gemini-3.8-flash-low",
		"claude-sonnet-4-6",
		"claude-opus-4-6-thinking",
		"gpt-oss-120b-medium",
		"gemini-4-carbon-disabled",
		"gemini-4-argon-disabled",
		"gemini-4-neon-disabled",
		"gemini-4-flag-only",
		"gemini-4-suffix-disabled",
	}

	for _, tc := range []struct {
		name       string
		curated    []string
		wantGemini string
	}{
		{
			name:       "curated",
			curated:    curated,
			wantGemini: "gemini-4-hydrogen-high,gemini-4-hydrogen-xhigh,gemini-4-hydrogen-medium,gemini-4-hydrogen-low,gemini-3.8-flash-high,gemini-3.8-flash-medium,gemini-3.8-flash-low",
		},
		{
			name:       "heuristic",
			curated:    nil,
			wantGemini: "gemini-4-hydrogen-xhigh,gemini-4-hydrogen-high,gemini-4-hydrogen-medium,gemini-4-hydrogen-low,gemini-3.8-flash-high,gemini-3.8-flash-medium,gemini-3.8-flash-low",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, byID, _ := buildModelTables(raw, tc.curated)
			gemini := idsOf(opts, "gemini")
			if strings.Join(gemini, ",") != tc.wantGemini {
				t.Fatalf("gemini options = %v, want %s", gemini, tc.wantGemini)
			}
			for _, id := range []string{"gemini-4-carbon-disabled", "gemini-4-argon-disabled", "gemini-4-neon-disabled", "gemini-4-flag-only", "gemini-4-suffix-disabled"} {
				if _, ok := byID[id]; !ok {
					t.Errorf("disabled model %s must stay resolvable in byID", id)
				}
			}
		})
	}
}

func TestHandleModels_ExcludesDisabledJSONModels(t *testing.T) {
	resetLiveModels(t)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{
			"response": {
				"defaultAgentModelId": "gemini-4-hydrogen-high",
				"models": {
					"gemini-4-hydrogen-high": {"displayName":"Gemini 4 Hydrogen (High)","model":"MODEL_PLACEHOLDER_M525","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsThinking":true,"tagTitle":"New"},
					"gemini-3.8-flash-high": {"displayName":"Gemini 3.8 Flash (High)","model":"MODEL_PLACEHOLDER_M318","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsThinking":true,"tagTitle":"Leaving Soon"},
					"gemini-4-neon-disabled": {"displayName":"Gemini 4 Neon","model":"MODEL_PLACEHOLDER_M536","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"disabled":true,"tagTitle":"Paid Pro"}
				},
				"agentModelSorts": [{
					"displayName": "Recommended",
					"groups": [{"modelIds": ["gemini-4-hydrogen-high", "gemini-3.8-flash-high", "gemini-4-neon-disabled"]}]
				}]
			}
		}`))
	})

	w := httptest.NewRecorder()
	p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
	var res ModelsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got := idsOf(res.Models, "gemini")
	if strings.Join(got, ",") != "gemini-4-hydrogen-high,gemini-3.8-flash-high" {
		t.Fatalf("got=%v, want [gemini-4-hydrogen-high gemini-3.8-flash-high]", got)
	}
}

func TestBuildModelTables_EmptyCuratedFallsBackToHeuristic(t *testing.T) {
	// 官方列表为空，或其中没有一个可用 id：退回启发式筛选，而不是给出空列表
	for _, curated := range [][]string{nil, {}, {"no-such-model"}} {
		options, _, _ := buildModelTables(realisticModels(), curated)
		if len(options) == 0 {
			t.Fatalf("curated=%v must fall back to heuristic", curated)
		}
	}
}

func TestSnapshotPrefersVendorDefault(t *testing.T) {
	resetLiveModels(t)
	o, bi, be := buildModelTables(realisticModels(), []string{"gemini-3.8-flash-high", "gemini-3.8-flash-medium", "claude-sonnet-4-6", "claude-opus-4-6-thinking"})
	liveModels.set(o, bi, be, "gemini-3.8-flash-medium")
	res, _ := liveModels.snapshot()
	if res.Defaults["gemini"] != "gemini-3.8-flash-medium" {
		t.Errorf("vendor default should win: %v", res.Defaults)
	}
	if res.Defaults["claude"] != "claude-opus-4-6-thinking" {
		t.Errorf("claude keeps gateway preference: %v", res.Defaults)
	}

	// 官方默认不在列表里时忽略它
	liveModels.set(o, bi, be, "gemini-9-nonexistent")
	res, _ = liveModels.snapshot()
	if res.Defaults["gemini"] != "gemini-3.8-flash-high" {
		t.Errorf("unknown vendor default must be ignored: %v", res.Defaults)
	}
}

func TestHandleModels_ParsesVendorPickerList(t *testing.T) {
	resetLiveModels(t)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"response": map[string]interface{}{
			"models":              realisticModels(),
			"defaultAgentModelId": "gemini-3.8-flash-medium",
			"agentModelSorts": []map[string]interface{}{{
				"displayName": "Recommended",
				"groups": []map[string]interface{}{{"modelIds": []string{
					"gemini-3.8-flash-high", "gemini-3.8-flash-medium", "claude-opus-4-6-thinking",
				}}},
			}},
		}})
	})
	w := httptest.NewRecorder()
	p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	var res ModelsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range res.Models {
		ids = append(ids, m.ID)
	}
	if strings.Join(ids, ",") != "gemini-3.8-flash-high,gemini-3.8-flash-medium,claude-opus-4-6-thinking" {
		t.Fatalf("ids = %v", ids)
	}
	if !res.Live || res.Defaults["gemini"] != "gemini-3.8-flash-medium" {
		t.Errorf("live=%v defaults=%v", res.Live, res.Defaults)
	}
}

func TestBuildModelTables_Antigravity230ModelsAndTags(t *testing.T) {
	resetLiveModels(t)
	g := "MODEL_PROVIDER_GOOGLE"
	a := "MODEL_PROVIDER_ANTHROPIC"
	raw := map[string]upstreamModel{
		"gemini-4-argon-high":    {DisplayName: "Gemini 4 Argon (High)", Model: "MODEL_PLACEHOLDER_M417", ModelProvider: g, Recommended: true, Thinking: true, SupportsImages: true, TagTitle: "New"},
		"gemini-4-argon-medium":  {DisplayName: "Gemini 4 Argon (Medium)", Model: "MODEL_PLACEHOLDER_M418", ModelProvider: g, Recommended: true, Thinking: true, SupportsImages: true, TagTitle: "New"},
		"claude-sonnet-5-5-high": {DisplayName: "Claude Sonnet 5.5 (High)", Model: "MODEL_PLACEHOLDER_M405", ModelProvider: a, Recommended: true, Thinking: true, SupportsImages: true, TagTitle: "New"},
		"claude-opus-5-5-high":   {DisplayName: "Claude Opus 5.5 (High)", Model: "MODEL_PLACEHOLDER_M402", ModelProvider: a, Recommended: true, Thinking: true, SupportsImages: true, TagTitle: "New"},
	}
	curated := []string{"gemini-4-argon-high", "gemini-4-argon-medium", "claude-sonnet-5-5-high", "claude-opus-5-5-high"}
	o, bi, be := buildModelTables(raw, curated)
	liveModels.set(o, bi, be, "gemini-4-argon-medium")

	res, live := liveModels.snapshot()
	if !live || res.Defaults["gemini"] != "gemini-4-argon-medium" || res.Defaults["claude"] != "claude-opus-5-5-high" {
		t.Fatalf("2.30 defaults = %v (live=%v)", res.Defaults, live)
	}
	for _, m := range res.Models {
		if m.Tag != "New" {
			t.Errorf("expected Tag='New' on %s, got %q", m.ID, m.Tag)
		}
	}
}

func TestBuildModelTables_StripsNoticeTag(t *testing.T) {
	raw := map[string]upstreamModel{
		"claude-sonnet-4-6": {
			DisplayName:    "Claude Sonnet 4.6 (Thinking)",
			Model:          "MODEL_PLACEHOLDER_M35",
			ModelProvider:  "MODEL_PROVIDER_ANTHROPIC",
			Recommended:    true,
			Thinking:       true,
			SupportsImages: true,
			TagTitle:       "Notice",
		},
		"gemini-3.8-flash-high": {
			DisplayName:   "Gemini 3.8 Flash (High)",
			Model:         "MODEL_PLACEHOLDER_M318",
			ModelProvider: "MODEL_PROVIDER_GOOGLE",
			Recommended:   true,
			TagTitle:      "Fast",
		},
	}
	options, _, _ := buildModelTables(raw, []string{"gemini-3.8-flash-high", "claude-sonnet-4-6"})
	for _, m := range options {
		if m.ID == "claude-sonnet-4-6" && m.Tag != "" {
			t.Errorf("expected Notice tag stripped, got %q", m.Tag)
		}
	}
}

func TestRefreshLiveModelsAfterSwitch_ReplacesOldAccountCache(t *testing.T) {
	resetLiveModels(t)
	// First upstream returns account A models
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"response": map[string]interface{}{
			"models": map[string]upstreamModel{
				"claude-opus-5-5-high": {DisplayName: "Claude Opus 5.5 (High)", Model: "MODEL_PLACEHOLDER_M402", ModelProvider: "MODEL_PROVIDER_ANTHROPIC", Recommended: true},
			},
		}})
	})
	p.HandleModels(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	res, live := liveModels.snapshot()
	if !live || len(res.Models) != 1 || res.Models[0].ID != "claude-opus-5-5-high" {
		t.Fatalf("expected account A cache, got live=%v models=%+v", live, res.Models)
	}

	// Switch upstream to account B (only has claude-sonnet-4-6)
	pB := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"response": map[string]interface{}{
			"models": map[string]upstreamModel{
				"claude-sonnet-4-6": {DisplayName: "Claude Sonnet 4.6 (Thinking)", Model: "MODEL_PLACEHOLDER_M35", ModelProvider: "MODEL_PROVIDER_ANTHROPIC", Recommended: true},
			},
		}})
	})
	pB.RefreshLiveModelsAfterSwitch(t.Context())
	res, live = liveModels.snapshot()
	if !live || len(res.Models) != 1 || res.Models[0].ID != "claude-sonnet-4-6" {
		t.Fatalf("expected account B models after switch refresh, got live=%v models=%+v", live, res.Models)
	}
}

func TestRefreshLiveModelsAfterSwitch_SkipsTrailingSleepAndHonorsRetryDelay(t *testing.T) {
	resetLiveModels(t)
	origDelay := postSwitchModelRefreshRetryDelay
	postSwitchModelRefreshRetryDelay = 20 * time.Millisecond
	t.Cleanup(func() { postSwitchModelRefreshRetryDelay = origDelay })

	var attempts atomic.Int32
	var countAttempts atomic.Bool
	warmupHit := make(chan struct{})
	var warmupOnce sync.Once
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
			if countAttempts.Load() {
				attempts.Add(1)
			} else {
				warmupOnce.Do(func() { close(warmupHit) })
			}
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		http.NotFound(w, r)
	})
	t.Cleanup(p.Shutdown)

	// Drain SetTestUpstream's background ensureLiveModels warmup before counting
	// so it cannot race with RefreshLiveModelsAfterSwitch and inflate attempt counts.
	select {
	case <-warmupHit:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SetTestUpstream background model warmup")
	}
	liveModels.waitIdle(2 * time.Second)

	countAttempts.Store(true)
	start := time.Now()
	p.RefreshLiveModelsAfterSwitch(t.Context())
	elapsed := time.Since(start)

	if got := attempts.Load(); got != 3 {
		t.Fatalf("expected 3 refresh attempts, got %d", got)
	}
	// Only 2 inter-attempt waits should occur (no trailing sleep after the 3rd attempt).
	if elapsed < 35*time.Millisecond {
		t.Fatalf("expected at least 2 retry waits (~40ms), got %v", elapsed)
	}
	if elapsed > 450*time.Millisecond {
		t.Fatalf("RefreshLiveModelsAfterSwitch took too long (%v); retry delay injection or trailing-sleep guard broken", elapsed)
	}
}

func TestBuildModelTables_OrchestratorProviderAndDefaults(t *testing.T) {
	resetLiveModels(t)
	g := "MODEL_PROVIDER_GOOGLE"
	raw := map[string]upstreamModel{
		"gemini-4-carbon-medium":        {DisplayName: "Gemini 4 Carbon (Medium)", Model: "MODEL_PLACEHOLDER_M437", ModelProvider: g, Recommended: true},
		"gemini-pro-orchestrator":       {DisplayName: "Orchestrator (Carbon)", Model: "MODEL_PLACEHOLDER_M667", ModelProvider: g, Recommended: true, TagTitle: "New"},
		"gemini-pro-orchestrator-argon": {DisplayName: "Orchestrator (Argon)", Model: "MODEL_PLACEHOLDER_M681", ModelProvider: g, Recommended: true, TagTitle: "New"},
		"claude-opus-5-5-high":          {DisplayName: "Claude Opus 5.5 (High)", Model: "MODEL_PLACEHOLDER_M402", ModelProvider: "MODEL_PROVIDER_ANTHROPIC", Recommended: true},
	}
	curated := []string{"gemini-4-carbon-medium", "gemini-pro-orchestrator", "gemini-pro-orchestrator-argon", "claude-opus-5-5-high"}
	o, bi, be := buildModelTables(raw, curated)
	liveModels.set(o, bi, be, "gemini-4-carbon-medium")

	res, live := liveModels.snapshot()
	if !live {
		t.Fatal("expected live models")
	}
	if res.Defaults["orchestrator"] != "gemini-pro-orchestrator" {
		t.Fatalf("expected orchestrator default gemini-pro-orchestrator, got %v", res.Defaults)
	}
	orch := idsOf(res.Models, "orchestrator")
	if strings.Join(orch, ",") != "gemini-pro-orchestrator,gemini-pro-orchestrator-argon" {
		t.Fatalf("expected orchestrator models separated from gemini, got %v", orch)
	}
	if canonicalModelName("MODEL_PLACEHOLDER_M667") != "gemini-pro-orchestrator" {
		t.Errorf("M667 canonical = %q", canonicalModelName("MODEL_PLACEHOLDER_M667"))
	}
	if canonicalModelName("MODEL_PLACEHOLDER_M681") != "gemini-pro-orchestrator-argon" {
		t.Errorf("M681 canonical = %q", canonicalModelName("MODEL_PLACEHOLDER_M681"))
	}
}

func TestReadDesktopSelectedModel_AndHandleModels(t *testing.T) {
	resetLiveModels(t)
	tmpHome := testutil.TempHome(t)

	if id, name := readDesktopSelectedModel(); id != "" || name != "" {
		t.Fatalf("expected empty desktop model when file missing, got (%q, %q)", id, name)
	}

	stateDir := filepath.Join(tmpHome, ".gemini", "antigravity")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stateFile := filepath.Join(stateDir, "antigravity_state.pbtxt")
	if err := os.WriteFile(stateFile, []byte("agent_onboarding_completed: AGENT_ONBOARDING_STATE_COMPLETED\nlast_selected_agent_model: MODEL_PLACEHOLDER_M525\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"response": map[string]interface{}{
			"models": map[string]upstreamModel{
				"gemini-4-hydrogen-high": {DisplayName: "Gemini 4 Hydrogen (High)", Model: "MODEL_PLACEHOLDER_M525", ModelProvider: "MODEL_PROVIDER_GOOGLE", Recommended: true},
			},
		}})
	})

	rec := httptest.NewRecorder()
	p.HandleModels(rec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	var res ModelsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.DesktopActiveModel != "gemini-4-hydrogen-high" {
		t.Fatalf("expected desktopActiveModel gemini-4-hydrogen-high, got %q", res.DesktopActiveModel)
	}
	if res.DesktopActiveModelName != "Gemini 4 Hydrogen (High)" {
		t.Fatalf("expected desktopActiveModelName Gemini 4 Hydrogen (High), got %q", res.DesktopActiveModelName)
	}

	if err := os.WriteFile(stateFile, []byte("last_selected_agent_model: MODEL_UNSPECIFIED\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if id, name := readDesktopSelectedModel(); id != "" || name != "" {
		t.Fatalf("expected MODEL_UNSPECIFIED ignored, got (%q, %q)", id, name)
	}
}

func TestReadDesktopSelectedModel_CarbonEnums(t *testing.T) {
	home := testutil.TempHome(t)
	pbPath := filepath.Join(home, ".gemini", "antigravity", "antigravity_state.pbtxt")
	if err := os.MkdirAll(filepath.Dir(pbPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pbPath, []byte("last_selected_agent_model: MODEL_PLACEHOLDER_M427\n"), 0644); err != nil {
		t.Fatal(err)
	}
	id, name := readDesktopSelectedModel()
	if id != "gemini-4-carbon-high" {
		t.Fatalf("expected gemini-4-carbon-high, got %q", id)
	}
	if name != "Gemini 4 Carbon (High)" {
		t.Fatalf("expected Gemini 4 Carbon (High), got %q", name)
	}
}

func TestBuildModelTables_OrchestratorThinkingEffortsAndHighDefault(t *testing.T) {
	resetLiveModels(t)
	g := "MODEL_PROVIDER_GOOGLE"
	raw := map[string]upstreamModel{
		"gemini-pro-orchestrator-neon-low":    {DisplayName: "Orchestrator (Neon) (Low)", Model: "MODEL_PLACEHOLDER_M701", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-pro-orchestrator-neon-medium": {DisplayName: "Orchestrator (Neon) (Medium)", Model: "MODEL_PLACEHOLDER_M702", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-pro-orchestrator-neon-high":   {DisplayName: "Orchestrator (Neon) (High)", Model: "MODEL_PLACEHOLDER_M703", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-pro-orchestrator-neon-xhigh":  {DisplayName: "Orchestrator (Neon) (XHigh)", Model: "MODEL_PLACEHOLDER_M704", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-pro-orchestrator-argon-low":   {DisplayName: "Orchestrator (Argon, Low)", Model: "MODEL_PLACEHOLDER_M705", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"gemini-pro-orchestrator-argon-xhigh": {DisplayName: "Orchestrator (Argon, Extra High)", Model: "MODEL_PLACEHOLDER_M706", ModelProvider: g, Recommended: true, Thinking: true, TagTitle: "New"},
		"custom-multi-agent-high":             {DisplayName: "Orchestrator (Carbon - High)", Model: "MODEL_PLACEHOLDER_M707", ModelProvider: g, Recommended: true, Thinking: true},
	}
	curated := []string{
		"gemini-pro-orchestrator-neon-low",
		"gemini-pro-orchestrator-neon-medium",
		"gemini-pro-orchestrator-neon-high",
		"gemini-pro-orchestrator-neon-xhigh",
		"gemini-pro-orchestrator-argon-low",
		"gemini-pro-orchestrator-argon-xhigh",
		"custom-multi-agent-high",
	}
	o, bi, be := buildModelTables(raw, curated)
	liveModels.set(o, bi, be, "")

	res, live := liveModels.snapshot()
	if !live {
		t.Fatal("expected live models")
	}
	if res.Defaults["orchestrator"] != "gemini-pro-orchestrator-neon-high" {
		t.Fatalf("orchestrator default = %q, want gemini-pro-orchestrator-neon-high", res.Defaults["orchestrator"])
	}
	orch := idsOf(res.Models, "orchestrator")
	if len(orch) != len(curated) {
		t.Fatalf("expected all %d orchestrator options classified as orchestrator, got %v", len(curated), orch)
	}
	byID := map[string]ModelOption{}
	for _, opt := range res.Models {
		byID[opt.ID] = opt
	}
	if got := byID["gemini-pro-orchestrator-neon-xhigh"].Name; got != "Orchestrator (Neon) (XHigh)" {
		t.Errorf("xhigh display name = %q, want Orchestrator (Neon) (XHigh)", got)
	}
	if got := byID["gemini-pro-orchestrator-argon-xhigh"].Name; got != "Orchestrator (Argon, XHigh)" {
		t.Errorf("argon extra high display name = %q, want Orchestrator (Argon, XHigh)", got)
	}

	// Unknown orchestrator slug without preferredDefaults hit still prefers High over Low/Extra
	o2, bi2, be2 := buildModelTables(map[string]upstreamModel{
		"custom-orch-low":   {DisplayName: "Orchestrator (Titanium) (Low)", Model: "MODEL_PLACEHOLDER_M711", ModelProvider: g, Recommended: true},
		"custom-orch-xhigh": {DisplayName: "Orchestrator (Titanium) (XHigh)", Model: "MODEL_PLACEHOLDER_M712", ModelProvider: g, Recommended: true},
		"custom-orch-high":  {DisplayName: "Orchestrator (Titanium) (High)", Model: "MODEL_PLACEHOLDER_M713", ModelProvider: g, Recommended: true},
	}, []string{"custom-orch-low", "custom-orch-xhigh", "custom-orch-high"})
	liveModels.set(o2, bi2, be2, "")
	res2, _ := liveModels.snapshot()
	if res2.Defaults["orchestrator"] != "custom-orch-high" {
		t.Fatalf("unknown orchestrator default = %q, want custom-orch-high", res2.Defaults["orchestrator"])
	}
}

func TestHandleModels_ExpandsOrchestratorFromMendelRoles(t *testing.T) {
	resetLiveModels(t)
	testutil.TempHome(t)

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
			_, _ = w.Write([]byte(`{
				"response": {
					"defaultAgentModelId": "gemini-4-neon-high",
					"models": {
						"gemini-4-neon-high": {"displayName":"Gemini 4 Neon (High)","model":"MODEL_PLACEHOLDER_M532","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
						"gemini-4-neon-xhigh": {"displayName":"Gemini 4 Neon (XHigh)","model":"MODEL_PLACEHOLDER_M535","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
						"gemini-4-neon-medium": {"displayName":"Gemini 4 Neon (Medium)","model":"MODEL_PLACEHOLDER_M533","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
						"gemini-4-neon-low": {"displayName":"Gemini 4 Neon (Low)","model":"MODEL_PLACEHOLDER_M534","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
						"gemini-4-carbon-high": {"displayName":"Gemini 4 Carbon (High)","model":"MODEL_PLACEHOLDER_M427","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
						"gemini-4-carbon-medium": {"displayName":"Gemini 4 Carbon (Medium)","model":"MODEL_PLACEHOLDER_M437","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
						"gemini-4-carbon-low": {"displayName":"Gemini 4 Carbon (Low)","model":"MODEL_PLACEHOLDER_M438","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
						"gemini-4-argon-high": {"displayName":"Gemini 4 Argon (High)","model":"MODEL_PLACEHOLDER_M417","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
						"gemini-4-argon-low": {"displayName":"Gemini 4 Argon (Low)","model":"MODEL_PLACEHOLDER_M419","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
						"gemini-4-hydrogen-high": {"displayName":"Gemini 4 Hydrogen (High)","model":"MODEL_PLACEHOLDER_M525","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
						"gemini-4-hydrogen-xhigh": {"displayName":"Gemini 4 Hydrogen (XHigh)","model":"MODEL_PLACEHOLDER_M528","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
						"claude-opus-5-5-low": {"displayName":"Claude Opus 5.5 (Low)","model":"MODEL_PLACEHOLDER_M400","modelProvider":"MODEL_PROVIDER_ANTHROPIC","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":250000},
						"claude-opus-5-5-medium": {"displayName":"Claude Opus 5.5 (Medium)","model":"MODEL_PLACEHOLDER_M401","modelProvider":"MODEL_PROVIDER_ANTHROPIC","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":250000},
						"claude-opus-5-5-high": {"displayName":"Claude Opus 5.5 (High)","model":"MODEL_PLACEHOLDER_M402","modelProvider":"MODEL_PROVIDER_ANTHROPIC","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":250000},
						"claude-sonnet-5-5-high": {"displayName":"Claude Sonnet 5.5 (High)","model":"MODEL_PLACEHOLDER_M405","modelProvider":"MODEL_PROVIDER_ANTHROPIC","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":250000},
						"gemini-pro-orchestrator-neon": {"displayName":"Orchestrator (Neon)","model":"MODEL_PLACEHOLDER_M537","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New"},
						"gemini-pro-orchestrator": {"displayName":"Orchestrator (Carbon)","model":"MODEL_PLACEHOLDER_M667","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New"},
						"gemini-pro-orchestrator-argon": {"displayName":"Orchestrator (Argon)","model":"MODEL_PLACEHOLDER_M681","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New"}
					},
					"agentModelSorts": [{
						"displayName": "Recommended",
						"groups": [{"modelIds": [
							"gemini-4-neon-high","gemini-4-neon-xhigh","gemini-4-neon-medium","gemini-4-neon-low",
							"gemini-4-carbon-medium","gemini-4-carbon-high","gemini-4-carbon-low",
							"gemini-4-argon-high","gemini-4-argon-low",
							"gemini-4-hydrogen-high","gemini-4-hydrogen-xhigh",
							"gemini-pro-orchestrator-neon","gemini-pro-orchestrator","gemini-pro-orchestrator-argon",
							"claude-opus-5-5-low","claude-opus-5-5-medium","claude-opus-5-5-high",
							"claude-sonnet-5-5-high"
						]}]
					}]
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
			_, _ = w.Write([]byte(`{
				"experimentConfig": {
					"experiments": [
						{"keyString": "enable-orchestrator-model-selection"},
						{"keyString": "orchestrator-model-roles", "string": "{\"orchestrators\":[\"gemini-4-neon\",\"gemini-4-carbon\",\"gemini-4-argon\",\"claude-opus-5-5\"],\"executors\":[\"gemini-4-hydrogen\",\"claude-sonnet-5-5\"]}"}
					]
				}
			}`))
		default:
			http.NotFound(w, r)
		}
	})

	w := httptest.NewRecorder()
	p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var res ModelsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !res.Live {
		t.Fatal("expected live=true")
	}
	if res.Defaults["orchestrator"] != "gemini-pro-orchestrator-neon-high" {
		t.Fatalf("orchestrator default = %q, want gemini-pro-orchestrator-neon-high", res.Defaults["orchestrator"])
	}

	orch := idsOf(res.Models, "orchestrator")
	wantOrch := []string{
		"gemini-pro-orchestrator-neon-high",
		"gemini-pro-orchestrator-neon-xhigh",
		"gemini-pro-orchestrator-neon-medium",
		"gemini-pro-orchestrator-neon-low",
		"gemini-pro-orchestrator-carbon-medium",
		"gemini-pro-orchestrator-carbon-high",
		"gemini-pro-orchestrator-carbon-low",
		"gemini-pro-orchestrator-argon-high",
		"gemini-pro-orchestrator-argon-low",
		"gemini-pro-orchestrator-opus-5-5-low",
		"gemini-pro-orchestrator-opus-5-5-medium",
		"gemini-pro-orchestrator-opus-5-5-high",
	}
	if strings.Join(orch, ",") != strings.Join(wantOrch, ",") {
		t.Fatalf("expanded orchestrators:\n got  %v\n want %v", orch, wantOrch)
	}

	byID := map[string]ModelOption{}
	for _, m := range res.Models {
		byID[m.ID] = m
		if m.Provider == "orchestrator" {
			if m.Enum != "" {
				t.Errorf("synthetic orchestrator option %s must omit exported Enum to avoid client enum collisions, got %q", m.ID, m.Enum)
			}
			if strings.Contains(strings.ToLower(m.ID), "claude") {
				t.Errorf("synthetic orchestrator ID %s must not contain 'claude'", m.ID)
			}
		}
	}
	if got := byID["gemini-pro-orchestrator-neon-xhigh"].Name; got != "Orchestrator (Neon) (XHigh)" {
		t.Errorf("neon xhigh name = %q", got)
	}
	if got := byID["gemini-pro-orchestrator-neon-xhigh"].QuotaPool; got != "gemini" {
		t.Errorf("neon xhigh quotaPool = %q, want gemini", got)
	}
	if got := byID["gemini-pro-orchestrator-opus-5-5-high"].Name; got != "Orchestrator (Opus 5.5) (High)" {
		t.Errorf("opus 5.5 high name = %q", got)
	}
	if got := byID["gemini-pro-orchestrator-opus-5-5-high"].QuotaPool; got != "claude" {
		t.Errorf("opus 5.5 high quotaPool = %q, want claude", got)
	}

	// Resolution and reverse-lookup isolation
	if got := resolveModelEnum("gemini-pro-orchestrator-neon-xhigh"); got != "MODEL_PLACEHOLDER_M535" {
		t.Errorf("resolveModelEnum(neon-xhigh) = %q, want MODEL_PLACEHOLDER_M535", got)
	}
	if got := resolveModelEnum("gemini-pro-orchestrator-opus-5-5-high"); got != "MODEL_PLACEHOLDER_M402" {
		t.Errorf("resolveModelEnum(opus-5-5-high) = %q, want MODEL_PLACEHOLDER_M402", got)
	}
	if got := resolveModelEnum("gemini-pro-orchestrator-neon"); got != "MODEL_PLACEHOLDER_M537" {
		t.Errorf("legacy orchestrator anchor must stay resolvable, got %q", got)
	}
	if got := canonicalModelName("gemini-pro-orchestrator-neon-xhigh"); got != "gemini-pro-orchestrator-neon-xhigh" {
		t.Errorf("canonicalModelName(neon-xhigh) = %q, must preserve orchestrator ID", got)
	}
	if got := canonicalModelName("MODEL_PLACEHOLDER_M535"); got != "gemini-4-neon-xhigh" {
		t.Errorf("canonicalModelName(M535) = %q, must stay regular gemini-4-neon-xhigh", got)
	}

	// applyModelToCascadeConfig + applyOrchestratorAgentSpec for Gemini planner
	cfg := applyModelToCascadeConfig(nil, "MODEL_PLACEHOLDER_M535", "gemini-pro-orchestrator-neon-xhigh")
	cfgMap := cfg.(map[string]interface{})
	pCfg := cfgMap["plannerConfig"].(map[string]interface{})
	if pCfg["planModel"] != "MODEL_PLACEHOLDER_M535" {
		t.Errorf("planModel = %v, want MODEL_PLACEHOLDER_M535", pCfg["planModel"])
	}
	pec, ok := pCfg["planExecuteConfig"].(map[string]interface{})
	if !ok || pec["executionModel"] != "MODEL_PLACEHOLDER_M525" {
		t.Fatalf("planExecuteConfig = %v, want executionModel=MODEL_PLACEHOLDER_M525", pCfg["planExecuteConfig"])
	}
	msgPayload := map[string]interface{}{}
	applyOrchestratorAgentSpec(msgPayload, cfg)
	agentSpec, _ := msgPayload["customAgentSpec"].(map[string]interface{})
	builtin, _ := agentSpec["builtinAgent"].(map[string]interface{})
	defAgent, _ := builtin["defaultAgent"].(map[string]interface{})
	if defAgent["planExecute"] != true || defAgent["isInteractive"] != true || defAgent["surface"] != "AGENT_SURFACE_HUB" {
		t.Fatalf("unexpected customAgentSpec: %+v", msgPayload["customAgentSpec"])
	}

	// applyModelToCascadeConfig for Claude Opus 5.5 planner must clamp Claude checkpoint limits
	claudeOrchCfg := applyModelToCascadeConfig(cfg, "MODEL_PLACEHOLDER_M402", "gemini-pro-orchestrator-opus-5-5-high").(map[string]interface{})
	cpCfg := claudeOrchCfg["checkpointConfig"].(map[string]interface{})
	if cpCfg["maxTokenLimit"] != 160000 {
		t.Errorf("claude orchestrator maxTokenLimit = %v, want 160000", cpCfg["maxTokenLimit"])
	}
	if claudeOrchCfg["plannerConfig"].(map[string]interface{})["planExecuteConfig"].(map[string]interface{})["executionModel"] != "MODEL_PLACEHOLDER_M525" {
		t.Errorf("claude orchestrator executionModel unexpected: %v", claudeOrchCfg["plannerConfig"])
	}

	// Switching back to normal Gemini model must clear planExecuteConfig and restore checkpoint limits
	normalCfg := applyModelToCascadeConfig(claudeOrchCfg, "MODEL_PLACEHOLDER_M532", "gemini-4-neon-high").(map[string]interface{})
	normalPCfg := normalCfg["plannerConfig"].(map[string]interface{})
	if _, stillHasPEC := normalPCfg["planExecuteConfig"]; stillHasPEC {
		t.Errorf("planExecuteConfig must be removed when switching back to normal model, got %v", normalPCfg["planExecuteConfig"])
	}
	if normalCfg["checkpointConfig"].(map[string]interface{})["maxTokenLimit"] != 256000 {
		t.Errorf("normal gemini maxTokenLimit = %v, want 256000", normalCfg["checkpointConfig"])
	}

	// Desktop-initiated planExecute trajectory (no modelName) reverse-maps to synthetic orchestrator ID
	desktopOrchResp := &upstreamTrajectoryResp{}
	desktopOrchResp.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M535","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"}}}`)},
	}
	if activeModel, _ := resolveActiveModel(desktopOrchResp); activeModel != "gemini-pro-orchestrator-neon-xhigh" {
		t.Errorf("resolveActiveModel(desktop planExecute) = %q, want gemini-pro-orchestrator-neon-xhigh", activeModel)
	}

	// Normal trajectory with same planModel but no planExecuteConfig resolves to regular Gemini model
	normalResp := &upstreamTrajectoryResp{}
	normalResp.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M535"}}`)},
	}
	if activeModel, _ := resolveActiveModel(normalResp); activeModel != "gemini-4-neon-xhigh" {
		t.Errorf("resolveActiveModel(normal) = %q, want gemini-4-neon-xhigh", activeModel)
	}
}

func TestExpandOrchestratorOptions_GatesAndDesktopExecutorPref(t *testing.T) {
	g := "MODEL_PROVIDER_GOOGLE"
	a := "MODEL_PROVIDER_ANTHROPIC"
	raw := map[string]upstreamModel{
		"gemini-4-neon-high":     {DisplayName: "Gemini 4 Neon (High)", Model: "MODEL_PLACEHOLDER_M532", ModelProvider: g, Recommended: true},
		"gemini-4-neon-low":      {DisplayName: "Gemini 4 Neon (Low)", Model: "MODEL_PLACEHOLDER_M534", ModelProvider: g, Recommended: true},
		"gemini-4-hydrogen-high": {DisplayName: "Gemini 4 Hydrogen (High)", Model: "MODEL_PLACEHOLDER_M525", ModelProvider: g, Recommended: true},
		"claude-sonnet-5-5-high": {DisplayName: "Claude Sonnet 5.5 (High)", Model: "MODEL_PLACEHOLDER_M405", ModelProvider: a, Recommended: true},
	}
	roles := &orchestratorRoles{
		Enabled:       true,
		Orchestrators: []string{"gemini-4-neon"},
		Executors:     []string{"gemini-4-hydrogen", "claude-sonnet-5-5"},
	}

	// Non-Ultra account without any orchestrator anchor must NOT get synthetic orchestrator rows
	optsNoAnchor, byIDNoAnchor, _ := buildModelTables(raw, []string{"gemini-4-neon-high", "gemini-4-neon-low", "gemini-4-hydrogen-high", "claude-sonnet-5-5-high"})
	merged, specs, _ := expandOrchestratorOptions(optsNoAnchor, byIDNoAnchor, roles, "")
	if len(idsOf(merged, "orchestrator")) != 0 || len(specs) != 0 {
		t.Fatalf("non-anchor account must not expand orchestrators, got opts=%v specs=%v", idsOf(merged, "orchestrator"), specs)
	}

	// With orchestrator anchor + userSettings.orchestratorExecutorModel pointing to Claude Sonnet 5.5 High
	raw["gemini-pro-orchestrator-neon"] = upstreamModel{DisplayName: "Orchestrator (Neon)", Model: "MODEL_PLACEHOLDER_M537", ModelProvider: g, Recommended: true}
	optsWithAnchor, byIDWithAnchor, _ := buildModelTables(raw, []string{"gemini-4-neon-high", "gemini-4-neon-low", "gemini-4-hydrogen-high", "claude-sonnet-5-5-high", "gemini-pro-orchestrator-neon"})
	_, specsPref, _ := expandOrchestratorOptions(optsWithAnchor, byIDWithAnchor, roles, "MODEL_PLACEHOLDER_M405")
	if got := specsPref["gemini-pro-orchestrator-neon-high"].ExecutionEnum; got != "MODEL_PLACEHOLDER_M405" {
		t.Fatalf("preferred desktop executor = %q, want MODEL_PLACEHOLDER_M405", got)
	}
}

func TestHandleJetboxWriteState_PreservesOrchestratorEffortOnAnchorEnum(t *testing.T) {
	resetLiveModels(t)
	cid := "test-jetbox-orch-preserve"
	SetCascadeModel(cid, "gemini-pro-orchestrator-carbon-medium", []byte(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M437","modelName":"gemini-pro-orchestrator-carbon-medium","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"}}}`))
	t.Cleanup(func() {
		defaultTrajCache.cascadeModelsMu.Lock()
		delete(defaultTrajCache.cascadeModels, cid)
		defaultTrajCache.cascadeModelsMu.Unlock()
	})

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	noopRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
		strings.NewReader(`{"appState":{"lastSelectedAgentModel":"MODEL_PLACEHOLDER_M537"}}`))
	req.Header.Set("X-Cascade-Id", cid)
	rec := httptest.NewRecorder()
	p.handleJetboxWriteState(rec, req, noopRP, "/exa.language_server_pb.LanguageServerService/JetboxWriteState")

	if got, _ := GetCascadeModel(cid); got != "gemini-pro-orchestrator-carbon-medium" {
		t.Fatalf("JetboxWriteState anchor enum clobbered cached orchestrator effort: got %q, want gemini-pro-orchestrator-carbon-medium", got)
	}

	// Explicit switch to a non-orchestrator model must still update normally
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
		strings.NewReader(`{"appState":{"lastSelectedAgentModel":"MODEL_PLACEHOLDER_M532"}}`))
	req2.Header.Set("X-Cascade-Id", cid)
	rec2 := httptest.NewRecorder()
	p.handleJetboxWriteState(rec2, req2, noopRP, "/exa.language_server_pb.LanguageServerService/JetboxWriteState")

	if got, _ := GetCascadeModel(cid); got != "gemini-4-neon-high" {
		t.Fatalf("JetboxWriteState switch to regular model failed: got %q, want gemini-4-neon-high", got)
	}
}

func TestOrchestratorBareAnchorResolution_NeverDropsPlanExecuteConfig(t *testing.T) {
	resetLiveModels(t)

	cases := []struct {
		inputModel     string
		inputEnum      string
		wantID         string
		wantPlanner    string
		wantExecNonNil bool
	}{
		{"MODEL_PLACEHOLDER_M537", "MODEL_PLACEHOLDER_M537", "gemini-pro-orchestrator-neon-high", "MODEL_PLACEHOLDER_M532", true},
		{"gemini-pro-orchestrator-neon", "MODEL_PLACEHOLDER_M537", "gemini-pro-orchestrator-neon-high", "MODEL_PLACEHOLDER_M532", true},
		{"MODEL_PLACEHOLDER_M667", "MODEL_PLACEHOLDER_M667", "gemini-pro-orchestrator-carbon-high", "MODEL_PLACEHOLDER_M427", true},
		{"gemini-pro-orchestrator", "MODEL_PLACEHOLDER_M667", "gemini-pro-orchestrator-carbon-high", "MODEL_PLACEHOLDER_M427", true},
		{"MODEL_PLACEHOLDER_M681", "MODEL_PLACEHOLDER_M681", "gemini-pro-orchestrator-argon-high", "MODEL_PLACEHOLDER_M417", true},
		{"gemini-pro-orchestrator-argon", "MODEL_PLACEHOLDER_M681", "gemini-pro-orchestrator-argon-high", "MODEL_PLACEHOLDER_M417", true},
	}

	for _, tc := range cases {
		cfg := applyModelToCascadeConfig(nil, tc.inputEnum, tc.inputModel)
		cfgMap, ok := cfg.(map[string]interface{})
		if !ok {
			t.Fatalf("%s: expected map cascadeConfig, got %T", tc.inputModel, cfg)
		}
		pCfg, _ := cfgMap["plannerConfig"].(map[string]interface{})
		if pCfg["modelName"] != tc.wantID {
			t.Errorf("%s: modelName = %v, want %q", tc.inputModel, pCfg["modelName"], tc.wantID)
		}
		if pCfg["planModel"] != tc.wantPlanner {
			t.Errorf("%s: planModel = %v, want %q", tc.inputModel, pCfg["planModel"], tc.wantPlanner)
		}
		if !cascadeConfigHasPlanExecute(cfgMap) {
			t.Errorf("%s: expected non-empty planExecuteConfig.executionModel, got %v", tc.inputModel, pCfg["planExecuteConfig"])
		}
	}
}

func TestResolveActiveModel_PlanExecuteColdStartAndExecutorMetadata(t *testing.T) {
	resetLiveModels(t)

	// 1. Cold start (liveModels empty): planner M535 + planExecuteConfig must NOT collapse to regular gemini-4-neon-xhigh
	coldStartResp := &upstreamTrajectoryResp{}
	coldStartResp.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M535","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"}}}`)},
	}
	if got, _ := resolveActiveModel(coldStartResp); got != "gemini-pro-orchestrator-neon-xhigh" {
		t.Fatalf("cold-start planExecute resolveActiveModel = %q, want gemini-pro-orchestrator-neon-xhigh", got)
	}

	// 2. Alternating planner + executor metadata where the newest entry is the executor worker (M525)
	alternatingResp := &upstreamTrajectoryResp{}
	alternatingResp.Trajectory.Annotations = &struct {
		Title                  string            `json:"title"`
		LastUserViewTime       string            `json:"lastUserViewTime"`
		PlanExecute            bool              `json:"planExecute,omitempty"`
		SideQuestionCascadeIDs []string          `json:"sideQuestionCascadeIds,omitempty"`
		SideQuestionTitles     map[string]string `json:"sideQuestionTitles,omitempty"`
	}{PlanExecute: true}
	alternatingResp.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M402","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"}}}`)},
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M525"}}`)},
	}
	if got, _ := resolveActiveModel(alternatingResp); got != "gemini-pro-orchestrator-opus-5-5-high" {
		t.Fatalf("alternating planner/executor resolveActiveModel = %q, want gemini-pro-orchestrator-opus-5-5-high", got)
	}

	// 3. PlanExecute annotation true with unmappable enum must still stay on a synthetic Orchestrator ID
	unknownPlanExecResp := &upstreamTrajectoryResp{}
	unknownPlanExecResp.Trajectory.Annotations = &struct {
		Title                  string            `json:"title"`
		LastUserViewTime       string            `json:"lastUserViewTime"`
		PlanExecute            bool              `json:"planExecute,omitempty"`
		SideQuestionCascadeIDs []string          `json:"sideQuestionCascadeIds,omitempty"`
		SideQuestionTitles     map[string]string `json:"sideQuestionTitles,omitempty"`
	}{PlanExecute: true}
	unknownPlanExecResp.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{CascadeConfig: json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M999","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"}}}`)},
	}
	if got, _ := resolveActiveModel(unknownPlanExecResp); !isSyntheticOrchestratorID(got) {
		t.Fatalf("unknown planExecute resolveActiveModel = %q, expected synthetic orchestrator ID", got)
	}
}

func TestHandleSendUserCascadeMessage_PlanExecuteConsistency(t *testing.T) {
	resetLiveModels(t)
	cid := "test-send-plan-exec-consistency"
	SetCascadeModel(cid, "gemini-pro-orchestrator-opus-5-5-high", []byte(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M402","modelName":"gemini-pro-orchestrator-opus-5-5-high","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"}}}`))
	SetCascadePlanExecute(cid, true)
	t.Cleanup(func() {
		defaultTrajCache.cascadeModelsMu.Lock()
		delete(defaultTrajCache.cascadeModels, cid)
		delete(defaultTrajCache.cascadePlanExecute, cid)
		defaultTrajCache.cascadeModelsMu.Unlock()
		defaultTrajCache.cascadeConfigsMu.Lock()
		delete(defaultTrajCache.cascadeConfigs, cid)
		defaultTrajCache.cascadeConfigsMu.Unlock()
	})

	var eventsMu sync.Mutex
	var annotationEvents []map[string]interface{}
	var eventOrder []string
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			eventsMu.Lock()
			annotationEvents = append(annotationEvents, body)
			eventOrder = append(eventOrder, "annotations")
			eventsMu.Unlock()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	port, token := p.ActiveUpstream()

	var forwardedSend map[string]interface{}
	captureRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		eventsMu.Lock()
		eventOrder = append(eventOrder, "send")
		eventsMu.Unlock()
		forwardedSend = nil
		_ = json.NewDecoder(r.Body).Decode(&forwardedSend)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	// 1. Bare anchor M537 from an older client on an existing Opus 5.5 Orchestrator cascade
	//    must preserve Opus 5.5 + planExecuteConfig + planExecute:true.
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","text":"continue"}`))
	req1.Header.Set("X-Antigravity-Model", "MODEL_PLACEHOLDER_M537")
	rec1 := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(rec1, req1, captureRP, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port, token)

	if !cascadeConfigHasPlanExecute(forwardedSend["cascadeConfig"]) {
		t.Fatalf("bare anchor stripped planExecuteConfig: %+v", forwardedSend["cascadeConfig"])
	}
	pCfg1 := forwardedSend["cascadeConfig"].(map[string]interface{})["plannerConfig"].(map[string]interface{})
	if pCfg1["modelName"] != "gemini-pro-orchestrator-opus-5-5-high" || pCfg1["planModel"] != "MODEL_PLACEHOLDER_M402" {
		t.Fatalf("bare anchor failed to preserve cached orchestrator variant: %+v", pCfg1)
	}
	defAgent1 := forwardedSend["customAgentSpec"].(map[string]interface{})["builtinAgent"].(map[string]interface{})["defaultAgent"].(map[string]interface{})
	if defAgent1["planExecute"] != true {
		t.Fatalf("expected customAgentSpec...planExecute=true, got %+v", defAgent1)
	}

	// 2. Switching away to a regular Gemini model must remove planExecuteConfig, explicitly set
	//    customAgentSpec...planExecute=false, and synchronously clear annotations.planExecute=false
	//    before forwarding SendUserCascadeMessage.
	annotationEvents = nil
	eventOrder = nil
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","text":"switch to regular","customAgentSpec":{"builtinAgent":{"defaultAgent":{"isInteractive":true,"surface":"AGENT_SURFACE_HUB","planExecute":true}}}}`))
	req2.Header.Set("X-Antigravity-Model", "gemini-4-neon-high")
	rec2 := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(rec2, req2, captureRP, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port, token)

	if cascadeConfigHasPlanExecute(forwardedSend["cascadeConfig"]) {
		t.Fatalf("switching away did not remove planExecuteConfig: %+v", forwardedSend["cascadeConfig"])
	}
	defAgent2 := forwardedSend["customAgentSpec"].(map[string]interface{})["builtinAgent"].(map[string]interface{})["defaultAgent"].(map[string]interface{})
	if defAgent2["planExecute"] != false {
		t.Fatalf("switching away did not clear customAgentSpec...planExecute=false: %+v", defAgent2)
	}
	if len(annotationEvents) == 0 {
		t.Fatal("expected UpdateConversationAnnotations to clear planExecute=false on switch away")
	}
	annMap, _ := annotationEvents[0]["annotations"].(map[string]interface{})
	if annMap["planExecute"] != false || annotationEvents[0]["mergeAnnotations"] != true {
		t.Fatalf("unexpected UpdateConversationAnnotations payload: %+v", annotationEvents[0])
	}
	if len(eventOrder) < 2 || eventOrder[0] != "annotations" || eventOrder[1] != "send" {
		t.Fatalf("expected annotations clear before send, got order %v", eventOrder)
	}
	if IsCascadePlanExecute(cid) {
		t.Fatal("expected IsCascadePlanExecute to be cleared after switching away")
	}

	// 3. Switching back from a regular model to an Orchestrator model must synchronously set
	//    annotations.planExecute=true before sending and restore planExecuteConfig + customAgentSpec.
	eventsMu.Lock()
	annotationEvents = nil
	eventOrder = nil
	eventsMu.Unlock()
	req3 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","text":"switch back to orch"}`))
	req3.Header.Set("X-Antigravity-Model", "gemini-pro-orchestrator-neon-xhigh")
	rec3 := httptest.NewRecorder()
	p.handleSendUserCascadeMessage(rec3, req3, captureRP, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port, token)

	if !cascadeConfigHasPlanExecute(forwardedSend["cascadeConfig"]) {
		t.Fatalf("switching back to orchestrator missing planExecuteConfig: %+v", forwardedSend["cascadeConfig"])
	}
	defAgent3 := forwardedSend["customAgentSpec"].(map[string]interface{})["builtinAgent"].(map[string]interface{})["defaultAgent"].(map[string]interface{})
	if defAgent3["planExecute"] != true {
		t.Fatalf("switching back to orchestrator did not restore customAgentSpec...planExecute=true: %+v", defAgent3)
	}
	eventsMu.Lock()
	ann3Count := len(annotationEvents)
	var ann3 map[string]interface{}
	if ann3Count > 0 {
		ann3 = annotationEvents[0]
	}
	order3 := append([]string(nil), eventOrder...)
	eventsMu.Unlock()
	if ann3Count == 0 {
		t.Fatal("expected UpdateConversationAnnotations to set planExecute=true when re-entering Orchestrator mode")
	}
	if ann3["annotations"].(map[string]interface{})["planExecute"] != true || ann3["mergeAnnotations"] != true {
		t.Fatalf("unexpected re-enter UpdateConversationAnnotations payload: %+v", ann3)
	}
	if len(order3) < 2 || order3[0] != "annotations" || order3[1] != "send" {
		t.Fatalf("expected annotations enable before send, got order %v", order3)
	}
	if !IsCascadePlanExecute(cid) {
		t.Fatal("expected IsCascadePlanExecute to be true after re-entering Orchestrator mode")
	}
}

func TestHandleJetboxWriteState_SyntheticIDAndColdStartAnchor(t *testing.T) {
	resetLiveModels(t)
	cid1 := "test-jetbox-synth-id"
	cid2 := "test-jetbox-cold-anchor"
	t.Cleanup(func() {
		defaultTrajCache.cascadeModelsMu.Lock()
		delete(defaultTrajCache.cascadeModels, cid1)
		delete(defaultTrajCache.cascadeModels, cid2)
		defaultTrajCache.cascadeModelsMu.Unlock()
		defaultTrajCache.cascadeConfigsMu.Lock()
		delete(defaultTrajCache.cascadeConfigs, cid1)
		delete(defaultTrajCache.cascadeConfigs, cid2)
		defaultTrajCache.cascadeConfigsMu.Unlock()
	})

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	var upstreamModel string
	captureRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			AppState struct {
				LastSelectedAgentModel string `json:"lastSelectedAgentModel"`
			} `json:"appState"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		upstreamModel = body.AppState.LastSelectedAgentModel
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	// 1. Synthetic Orchestrator ID sent by iOS/Android/Web:
	//    local cache preserves exact synthetic ID + planExecuteConfig, while upstream receives valid enum M402.
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
		strings.NewReader(`{"appState":{"lastSelectedAgentModel":"gemini-pro-orchestrator-opus-5-5-high"}}`))
	req1.Header.Set("X-Cascade-Id", cid1)
	p.handleJetboxWriteState(httptest.NewRecorder(), req1, captureRP, "/exa.language_server_pb.LanguageServerService/JetboxWriteState")

	gotModel1, gotCfg1 := GetCascadeModel(cid1)
	if gotModel1 != "gemini-pro-orchestrator-opus-5-5-high" {
		t.Fatalf("cached model = %q, want gemini-pro-orchestrator-opus-5-5-high", gotModel1)
	}
	var cfg1Obj interface{}
	_ = json.Unmarshal(gotCfg1, &cfg1Obj)
	if !cascadeConfigHasPlanExecute(cfg1Obj) {
		t.Fatalf("cached config missing planExecuteConfig: %s", string(gotCfg1))
	}
	if upstreamModel != "MODEL_PLACEHOLDER_M402" {
		t.Fatalf("upstream JetboxWriteState lastSelectedAgentModel = %q, want MODEL_PLACEHOLDER_M402", upstreamModel)
	}

	// 2. Cold-start cascade receiving bare anchor MODEL_PLACEHOLDER_M537 must cache a valid
	//    synthetic Orchestrator spec with planExecuteConfig instead of stripping it.
	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/JetboxWriteState",
		strings.NewReader(`{"appState":{"lastSelectedAgentModel":"MODEL_PLACEHOLDER_M537"}}`))
	req2.Header.Set("X-Cascade-Id", cid2)
	p.handleJetboxWriteState(httptest.NewRecorder(), req2, captureRP, "/exa.language_server_pb.LanguageServerService/JetboxWriteState")

	gotModel2, gotCfg2 := GetCascadeModel(cid2)
	if gotModel2 != "gemini-pro-orchestrator-neon-high" {
		t.Fatalf("cold-start anchor cached model = %q, want gemini-pro-orchestrator-neon-high", gotModel2)
	}
	var cfg2Obj interface{}
	_ = json.Unmarshal(gotCfg2, &cfg2Obj)
	if !cascadeConfigHasPlanExecute(cfg2Obj) {
		t.Fatalf("cold-start anchor cached config missing planExecuteConfig: %s", string(gotCfg2))
	}
}

func TestIssue46_StripDeclarativeMixinAndRegularTurnPersistence(t *testing.T) {
	resetLiveModels(t)
	cid := "test-issue46-declarative-mixin"
	pollutedOrchCfg := []byte(`{
		"plannerConfig": {
			"planModel": "MODEL_PLACEHOLDER_M532",
			"modelName": "gemini-pro-orchestrator-neon-high",
			"planExecuteConfig": {"executionModel": "MODEL_PLACEHOLDER_M525"},
			"declarativeMixinConfig": {
				"tools": ["enter_plan_mode", "exit_plan_mode"],
				"preInvocationHooks": ["plan_mode_review"],
				"preToolHooks": ["plan_mode_gate"],
				"promptSections": ["plan_execute_protocol"],
				"forceDisableFundamentalComponents": true
			}
		}
	}`)

	t.Cleanup(func() {
		defaultTrajCache.cascadeModelsMu.Lock()
		delete(defaultTrajCache.cascadeModels, cid)
		delete(defaultTrajCache.cascadePlanExecute, cid)
		defaultTrajCache.cascadeModelsMu.Unlock()
		defaultTrajCache.cascadeConfigsMu.Lock()
		delete(defaultTrajCache.cascadeConfigs, cid)
		defaultTrajCache.cascadeConfigsMu.Unlock()
	})

	// 1. SetCascadeModel must strip declarativeMixinConfig before caching.
	SetCascadeModel(cid, "gemini-pro-orchestrator-neon-high", pollutedOrchCfg)
	SetCascadePlanExecute(cid, true)
	_, cachedAfterSet := GetCascadeModel(cid)
	if strings.Contains(string(cachedAfterSet), "declarativeMixinConfig") {
		t.Fatalf("SetCascadeModel leaked declarativeMixinConfig into cache: %s", string(cachedAfterSet))
	}

	var eventsMu sync.Mutex
	var annotationEvents []map[string]interface{}
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			eventsMu.Lock()
			annotationEvents = append(annotationEvents, body)
			eventsMu.Unlock()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	port, token := p.ActiveUpstream()

	var forwardedSend map[string]interface{}
	captureRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwardedSend = nil
		_ = json.NewDecoder(r.Body).Decode(&forwardedSend)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	// 2. Turn 1: Client switches from Orchestrator to regular Gemini 4 Hydrogen while echoing
	//    the historical polluted cascadeConfig (including declarativeMixinConfig).
	req1Body := `{"cascadeId":"` + cid + `","text":"turn 1 regular","cascadeConfig":` + string(pollutedOrchCfg) + `}`
	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(req1Body))
	req1.Header.Set("X-Antigravity-Model", "gemini-4-hydrogen-high")
	p.handleSendUserCascadeMessage(httptest.NewRecorder(), req1, captureRP, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port, token)

	pCfg1 := forwardedSend["cascadeConfig"].(map[string]interface{})["plannerConfig"].(map[string]interface{})
	if _, hasPEC := pCfg1["planExecuteConfig"]; hasPEC {
		t.Fatalf("Turn 1 regular model still had planExecuteConfig: %+v", pCfg1)
	}
	if _, hasMixin := pCfg1["declarativeMixinConfig"]; hasMixin {
		t.Fatalf("Turn 1 regular model still had declarativeMixinConfig: %+v", pCfg1)
	}
	defAgent1 := forwardedSend["customAgentSpec"].(map[string]interface{})["builtinAgent"].(map[string]interface{})["defaultAgent"].(map[string]interface{})
	if defAgent1["planExecute"] != false {
		t.Fatalf("Turn 1 expected customAgentSpec...planExecute=false, got %+v", defAgent1)
	}
	_, cachedAfterTurn1 := GetCascadeModel(cid)
	if strings.Contains(string(cachedAfterTurn1), "declarativeMixinConfig") || strings.Contains(string(cachedAfterTurn1), "planExecuteConfig") {
		t.Fatalf("Turn 1 polluted cascade cache: %s", string(cachedAfterTurn1))
	}

	// 3. Turn 2 (and simulated restart: in-memory cascadePlanExecute / cascadeModels cleared):
	//    sending another regular-model message without customAgentSpec must STILL explicitly send
	//    customAgentSpec.builtinAgent.defaultAgent.planExecute = false.
	defaultTrajCache.cascadeModelsMu.Lock()
	delete(defaultTrajCache.cascadeModels, cid)
	delete(defaultTrajCache.cascadePlanExecute, cid)
	defaultTrajCache.cascadeModelsMu.Unlock()
	defaultTrajCache.cascadeConfigsMu.Lock()
	delete(defaultTrajCache.cascadeConfigs, cid)
	defaultTrajCache.cascadeConfigsMu.Unlock()

	req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
		strings.NewReader(`{"cascadeId":"`+cid+`","text":"turn 2 regular after restart"}`))
	req2.Header.Set("X-Antigravity-Model", "gemini-4-hydrogen-high")
	p.handleSendUserCascadeMessage(httptest.NewRecorder(), req2, captureRP, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port, token)

	defAgent2 := forwardedSend["customAgentSpec"].(map[string]interface{})["builtinAgent"].(map[string]interface{})["defaultAgent"].(map[string]interface{})
	if defAgent2["planExecute"] != false {
		t.Fatalf("Turn 2 after restart must still explicitly set customAgentSpec...planExecute=false, got %+v", defAgent2)
	}

	// 4. Previously corrupted payload (planExecuteConfig already removed, only declarativeMixinConfig left)
	//    must still self-heal by stripping declarativeMixinConfig AND clearing annotations.planExecute=false.
	eventsMu.Lock()
	annotationEvents = nil
	eventsMu.Unlock()
	corruptedOnlyMixin := `{"cascadeId":"` + cid + `","text":"self heal","cascadeConfig":{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M525","declarativeMixinConfig":{"tools":["enter_plan_mode"],"promptSections":["plan_execute_protocol"]}}}}`
	req3 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(corruptedOnlyMixin))
	req3.Header.Set("X-Antigravity-Model", "gemini-4-hydrogen-high")
	p.handleSendUserCascadeMessage(httptest.NewRecorder(), req3, captureRP, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port, token)

	pCfg3 := forwardedSend["cascadeConfig"].(map[string]interface{})["plannerConfig"].(map[string]interface{})
	if _, hasMixin := pCfg3["declarativeMixinConfig"]; hasMixin {
		t.Fatalf("self-heal turn still leaked declarativeMixinConfig: %+v", pCfg3)
	}
	eventsMu.Lock()
	ann3Count := len(annotationEvents)
	eventsMu.Unlock()
	if ann3Count == 0 {
		t.Fatalf("expected self-heal turn with residual plan_execute declarativeMixinConfig to clear annotations.planExecute=false")
	}

	// 5. Non-builtin customAgentSpec must be preserved untouched on non-Orchestrator turns.
	nonBuiltinPayload := map[string]interface{}{
		"customAgentSpec": map[string]interface{}{
			"customAgent": map[string]interface{}{"name": "reviewer"},
		},
	}
	clearOrchestratorAgentSpec(nonBuiltinPayload)
	if _, hasBuiltin := nonBuiltinPayload["customAgentSpec"].(map[string]interface{})["builtinAgent"]; hasBuiltin {
		t.Fatalf("clearOrchestratorAgentSpec clobbered non-builtin customAgentSpec: %+v", nonBuiltinPayload["customAgentSpec"])
	}
}

func TestIssue46_ResolveActiveModel_RegularTurnAfterOrchestratorDoesNotRevert(t *testing.T) {
	resetLiveModels(t)
	cid := "test-issue46-resolve-regular-after-orch"
	t.Cleanup(func() {
		defaultTrajCache.cascadeModelsMu.Lock()
		delete(defaultTrajCache.cascadeModels, cid)
		delete(defaultTrajCache.cascadePlanExecute, cid)
		defaultTrajCache.cascadeModelsMu.Unlock()
		defaultTrajCache.cascadeConfigsMu.Lock()
		delete(defaultTrajCache.cascadeConfigs, cid)
		defaultTrajCache.cascadeConfigsMu.Unlock()
	})

	SetCascadePlanExecute(cid, true)

	orchEntry := json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M532","planExecuteConfig":{"executionModel":"MODEL_PLACEHOLDER_M525"},"declarativeMixinConfig":{"tools":["enter_plan_mode","exit_plan_mode"],"promptSections":["plan_execute_protocol"]}}}`)
	regularEntry := json.RawMessage(`{"plannerConfig":{"planModel":"MODEL_PLACEHOLDER_M525","modelName":"gemini-4-hydrogen-high"}}`)

	for _, withNilAnnotations := range []bool{false, true} {
		SetCascadePlanExecute(cid, true)
		resp := &upstreamTrajectoryResp{}
		resp.Trajectory.CascadeID = cid
		if !withNilAnnotations {
			resp.Trajectory.Annotations = &struct {
				Title                  string            `json:"title"`
				LastUserViewTime       string            `json:"lastUserViewTime"`
				PlanExecute            bool              `json:"planExecute,omitempty"`
				SideQuestionCascadeIDs []string          `json:"sideQuestionCascadeIds,omitempty"`
				SideQuestionTitles     map[string]string `json:"sideQuestionTitles,omitempty"`
			}{PlanExecute: false}
		}
		resp.Trajectory.ExecutorMetadatas = []struct {
			CascadeConfig json.RawMessage `json:"cascadeConfig"`
		}{
			{CascadeConfig: orchEntry},
			{CascadeConfig: regularEntry},
		}

		gotModel, gotCfg := resolveActiveModel(resp)
		if gotModel != "gemini-4-hydrogen-high" {
			t.Fatalf("withNilAnnotations=%v: resolveActiveModel model = %q, want gemini-4-hydrogen-high", withNilAnnotations, gotModel)
		}
		if strings.Contains(string(gotCfg), "planExecuteConfig") || strings.Contains(string(gotCfg), "declarativeMixinConfig") {
			t.Fatalf("withNilAnnotations=%v: resolveActiveModel reverted to historical Orchestrator config: %s", withNilAnnotations, string(gotCfg))
		}
		if IsCascadePlanExecute(cid) {
			t.Fatalf("withNilAnnotations=%v: expected IsCascadePlanExecute to be cleared when latest turn is regular", withNilAnnotations)
		}
	}

	// Name-only recorded regular model must also pick newest regular config rather than historical Orchestrator config.
	SetCascadeModel(cid, "gemini-4-hydrogen-high", nil)
	resp2 := &upstreamTrajectoryResp{}
	resp2.Trajectory.CascadeID = cid
	resp2.Trajectory.ExecutorMetadatas = []struct {
		CascadeConfig json.RawMessage `json:"cascadeConfig"`
	}{
		{CascadeConfig: orchEntry},
		{CascadeConfig: regularEntry},
	}
	gotModel2, gotCfg2 := resolveActiveModel(resp2)
	if gotModel2 != "gemini-4-hydrogen-high" {
		t.Fatalf("name-only recorded model = %q, want gemini-4-hydrogen-high", gotModel2)
	}
	if strings.Contains(string(gotCfg2), "planExecuteConfig") || strings.Contains(string(gotCfg2), "declarativeMixinConfig") {
		t.Fatalf("name-only recorded regular model picked historical Orchestrator config: %s", string(gotCfg2))
	}
}

func TestHandleModels_SingleflightCoalescesAndForceRefetches(t *testing.T) {
	resetLiveModels(t)
	var calls atomic.Int32
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var closeStarted sync.Once

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
			http.NotFound(w, r)
			return
		}
		n := calls.Add(1)
		if n == 1 {
			closeStarted.Do(func() { close(firstStarted) })
			<-releaseFirst
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"response": map[string]interface{}{
				"models": map[string]upstreamModel{
					"claude-opus-5-5-high": {DisplayName: "Claude Opus 5.5 (High)", Model: "MODEL_PLACEHOLDER_M402", ModelProvider: "MODEL_PROVIDER_ANTHROPIC", Recommended: true},
				},
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"response": map[string]interface{}{
			"models": map[string]upstreamModel{
				"claude-sonnet-4-6": {DisplayName: "Claude Sonnet 4.6 (Thinking)", Model: "MODEL_PLACEHOLDER_M35", ModelProvider: "MODEL_PROVIDER_ANTHROPIC", Recommended: true},
			},
		}})
	})
	t.Cleanup(p.Shutdown)

	// Wait until the background ensureLiveModels from SetTestUpstream has entered upstream.
	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial refresh to start")
	}

	// 1. Concurrent non-force callers must wait for the in-flight refresh (not return fallback)
	//    and coalesce onto the single upstream call.
	const callers = 4
	results := make([]ModelsResponse, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			rec := httptest.NewRecorder()
			p.HandleModels(rec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
			_ = json.Unmarshal(rec.Body.Bytes(), &results[idx])
		}(i)
	}

	// 2. A caller with a cancelled context unblocks promptly instead of hanging.
	cancelCtx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	cancelRec := httptest.NewRecorder()
	p.HandleModels(cancelRec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil).WithContext(cancelCtx))
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancelled caller status = %d", cancelRec.Code)
	}

	// 3. A concurrent forceRefresh=1 arriving while the non-force refresh is in flight
	//    must wait for it AND trigger a fresh follow-up fetch instead of returning stale v1 data.
	var forceRes ModelsResponse
	var forceWG sync.WaitGroup
	forceWG.Add(1)
	go func() {
		defer forceWG.Done()
		rec := httptest.NewRecorder()
		p.HandleModels(rec, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
		_ = json.Unmarshal(rec.Body.Bytes(), &forceRes)
	}()

	time.Sleep(40 * time.Millisecond)
	close(releaseFirst)
	wg.Wait()
	forceWG.Wait()

	for i, res := range results {
		if !res.Live || len(res.Models) != 1 {
			t.Fatalf("concurrent caller %d got fallback/unexpected models: live=%v models=%+v", i, res.Live, res.Models)
		}
	}
	if !forceRes.Live || len(forceRes.Models) != 1 || forceRes.Models[0].ID != "claude-sonnet-4-6" {
		t.Fatalf("force refresh did not observe fresh v2 models: live=%v models=%+v", forceRes.Live, forceRes.Models)
	}
	if gotCalls := calls.Load(); gotCalls != 2 {
		t.Fatalf("upstream GetAvailableModels calls = %d, want 2 (1 shared + 1 forced)", gotCalls)
	}
}

func TestUpdateUpstream_InvalidatesAuthAndNuxCachesAndProxiesVoiceChats(t *testing.T) {
	resetLiveModels(t)
	var voiceHit atomic.Bool
	var voiceQuery atomic.Value
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/voice/chats" {
			voiceHit.Store(true)
			voiceQuery.Store(r.URL.RawQuery)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"chats":[]}`))
			return
		}
		http.NotFound(w, r)
	})
	t.Cleanup(p.Shutdown)
	port, token := p.ActiveUpstream()
	// Ensure reverse proxy uses the TLS test server's transport.
	p.transport = p.mediumClient.Transport.(*http.Transport)
	p.SetTestUpstream(port, token)

	// 1. /voice/chats must proxy to upstream LS instead of 404/HTML fallback (T1-006).
	voiceRec := httptest.NewRecorder()
	p.ServeHTTP(voiceRec, httptest.NewRequest(http.MethodGet, "/voice/chats?conversation_id=cid-123", nil))
	if voiceRec.Code != http.StatusOK || !voiceHit.Load() {
		t.Fatalf("/voice/chats proxy failed: code=%d hit=%v body=%s", voiceRec.Code, voiceHit.Load(), voiceRec.Body.String())
	}
	if gotQ, _ := voiceQuery.Load().(string); gotQ != "conversation_id=cid-123" {
		t.Fatalf("/voice/chats query = %q, want conversation_id=cid-123", gotQ)
	}

	// 2. IsActiveUpstream matches active (port, token) and rejects stale pairs (T5-010).
	if !p.IsActiveUpstream(port, token) {
		t.Fatal("IsActiveUpstream should match active port/token")
	}
	if p.IsActiveUpstream(port, "other-token") || p.IsActiveUpstream(port+1, token) || p.IsActiveUpstream(0, "") {
		t.Fatal("IsActiveUpstream should reject mismatched or zero upstream")
	}

	// 3. Seed authStatusCache & nuxCache, then switch token -> both caches must be cleared.
	seedCaches := func() {
		p.authStatusCacheMu.Lock()
		p.authStatusCacheBody = []byte(`{"email":"old@example.com"}`)
		p.authStatusCachedAt = time.Now()
		p.authStatusCacheMu.Unlock()
		p.nuxCacheMu.Lock()
		p.nuxCacheBody = []byte(`{"nuxes":[]}`)
		p.nuxCachedAt = time.Now()
		p.nuxCacheMu.Unlock()
	}
	assertCachesCleared := func(label string) {
		t.Helper()
		p.authStatusCacheMu.RLock()
		authEmpty := len(p.authStatusCacheBody) == 0 && p.authStatusCachedAt.IsZero()
		p.authStatusCacheMu.RUnlock()
		p.nuxCacheMu.RLock()
		nuxEmpty := len(p.nuxCacheBody) == 0 && p.nuxCachedAt.IsZero()
		p.nuxCacheMu.RUnlock()
		if !authEmpty || !nuxEmpty {
			t.Fatalf("%s: expected authStatusCache and nuxCache cleared (authEmpty=%v nuxEmpty=%v)", label, authEmpty, nuxEmpty)
		}
	}

	seedCaches()
	p.SetTestUpstream(port, "new-account-token")
	assertCachesCleared("upstream token change")

	// 4. Disconnect (port == 0) must also immediately clear both caches.
	seedCaches()
	p.updateUpstream(inspector.InstanceInfo{IsHealthy: false, Port: 0})
	assertCachesCleared("upstream disconnect")
	if p.IsActiveUpstream(port, "new-account-token") {
		t.Fatal("IsActiveUpstream should be false after disconnect")
	}
}

func TestHandleSendUserCascadeMessage_PlanExecuteAnnotationRetryOn503(t *testing.T) {
	resetLiveModels(t)
	cid := "test-plan-exec-retry-503"
	t.Cleanup(func() {
		defaultTrajCache.cascadeModelsMu.Lock()
		delete(defaultTrajCache.cascadeModels, cid)
		delete(defaultTrajCache.cascadePlanExecute, cid)
		delete(defaultTrajCache.cascadePlanExecuteSynced, cid)
		defaultTrajCache.cascadeModelsMu.Unlock()
		defaultTrajCache.cascadeConfigsMu.Lock()
		delete(defaultTrajCache.cascadeConfigs, cid)
		defaultTrajCache.cascadeConfigsMu.Unlock()
	})

	var annMu sync.Mutex
	var annStatuses []int
	var annValues []bool
	failNextAnn := true

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			annMap, _ := body["annotations"].(map[string]interface{})
			val, _ := annMap["planExecute"].(bool)
			annMu.Lock()
			annValues = append(annValues, val)
			if failNextAnn {
				failNextAnn = false
				annStatuses = append(annStatuses, http.StatusServiceUnavailable)
				annMu.Unlock()
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"upstream 503"}`))
				return
			}
			annStatuses = append(annStatuses, http.StatusOK)
			annMu.Unlock()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	port, token := p.ActiveUpstream()
	noopRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})

	turnNum := 0
	sendTurn := func(model string) {
		turnNum++
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage",
			strings.NewReader(fmt.Sprintf(`{"cascadeId":%q,"text":"turn %d"}`, cid, turnNum)))
		req.Header.Set("X-Antigravity-Model", model)
		rec := httptest.NewRecorder()
		p.handleSendUserCascadeMessage(rec, req, noopRP, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("sendTurn(%s) got %d", model, rec.Code)
		}
	}

	// 1. Entering Orchestrator: first UpdateConversationAnnotations returns 503 -> must retry on Turn 2!
	sendTurn("gemini-pro-orchestrator-opus-5-5-high")
	if synced, ok := GetCascadePlanExecuteSynced(cid); ok && synced {
		t.Fatalf("must not mark planExecute synced=true after 503")
	}
	sendTurn("gemini-pro-orchestrator-opus-5-5-high")
	if synced, ok := GetCascadePlanExecuteSynced(cid); !ok || !synced {
		t.Fatalf("expected planExecute synced=true after Turn 2 retry succeeded")
	}
	// Turn 3 while already synced=true should NOT make a redundant annotation RPC.
	sendTurn("gemini-pro-orchestrator-opus-5-5-high")

	// 2. Switching away to a regular model: first clear returns 503 -> must keep pending and retry on next turn!
	annMu.Lock()
	failNextAnn = true
	annMu.Unlock()

	sendTurn("gemini-4-neon-high")
	if !IsCascadePlanExecute(cid) {
		t.Fatalf("must keep cascadePlanExecute pending after 503 clear failure so next turn retries")
	}
	sendTurn("gemini-4-neon-high")
	if IsCascadePlanExecute(cid) {
		t.Fatalf("expected cascadePlanExecute cleared after Turn 2 clear retry succeeded")
	}
	if synced, ok := GetCascadePlanExecuteSynced(cid); !ok || synced {
		t.Fatalf("expected synced=false after clear retry succeeded, got synced=%v ok=%v", synced, ok)
	}
	// Next regular turn should NOT make a redundant annotation RPC.
	sendTurn("gemini-4-neon-high")

	annMu.Lock()
	defer annMu.Unlock()
	// Expect exactly 4 annotation calls: [true(503), true(200), false(503), false(200)].
	if len(annValues) != 4 || len(annStatuses) != 4 {
		t.Fatalf("expected 4 annotation calls (503+200 enable, 503+200 disable), got values=%v statuses=%v", annValues, annStatuses)
	}
	wantVals := []bool{true, true, false, false}
	wantCodes := []int{http.StatusServiceUnavailable, http.StatusOK, http.StatusServiceUnavailable, http.StatusOK}
	for i := range wantVals {
		if annValues[i] != wantVals[i] || annStatuses[i] != wantCodes[i] {
			t.Fatalf("annotation call[%d]: got (%v, %d), want (%v, %d)", i, annValues[i], annStatuses[i], wantVals[i], wantCodes[i])
		}
	}
}

func TestExtendedEffortTiers_MaxUltraMinimalNone(t *testing.T) {
	// 1. splitModelBaseAndEffort + effortOrderScore + effortDisplayLabelFromSuffix
	cases := []struct {
		id         string
		wantBase   string
		wantSuffix string
		wantLabel  string
		wantScore  int
	}{
		{"gpt-6.3-astra-none", "gpt-6.3-astra", "none", "None", 0},
		{"gpt-6.3-astra-minimal", "gpt-6.3-astra", "minimal", "Minimal", 1},
		{"gpt-6.3-astra-low", "gpt-6.3-astra", "low", "Low", 2},
		{"gpt-6.3-astra-medium", "gpt-6.3-astra", "medium", "Medium", 3},
		{"gpt-6.3-astra-high", "gpt-6.3-astra", "high", "High", 4},
		{"gpt-6.3-astra-xhigh", "gpt-6.3-astra", "xhigh", "XHigh", 5},
		{"gpt-6.3-astra-max", "gpt-6.3-astra", "max", "Max", 6},
		{"gpt-6.3-astra-ultra", "gpt-6.3-astra", "ultra", "Ultra", 7},
	}
	for _, tc := range cases {
		base, suf := splitModelBaseAndEffort(tc.id)
		if base != tc.wantBase || suf != tc.wantSuffix {
			t.Errorf("splitModelBaseAndEffort(%q) = (%q, %q), want (%q, %q)", tc.id, base, suf, tc.wantBase, tc.wantSuffix)
		}
		if got := effortDisplayLabelFromSuffix(suf); got != tc.wantLabel {
			t.Errorf("effortDisplayLabelFromSuffix(%q) = %q, want %q", suf, got, tc.wantLabel)
		}
		if got := effortOrderScore(suf); got != tc.wantScore {
			t.Errorf("effortOrderScore(%q) = %d, want %d", suf, got, tc.wantScore)
		}
	}

	// 2. effortOf descending sort order (Ultra -> Max -> XHigh -> High -> Medium -> Low -> Minimal -> None)
	names := []string{
		"GPT-6.3-Astra (Ultra)",
		"GPT-6.3-Astra (Max)",
		"GPT-6.3-Astra (XHigh)",
		"GPT-6.3-Astra (High)",
		"GPT-6.3-Astra (Medium)",
		"GPT-6.3-Astra (Low)",
		"GPT-6.3-Astra (Minimal)",
		"GPT-6.3-Astra (None)",
	}
	for i := 1; i < len(names); i++ {
		if !(effortOf(names[i-1]) < effortOf(names[i])) {
			t.Errorf("expected effortOf(%q)=%d < effortOf(%q)=%d", names[i-1], effortOf(names[i-1]), names[i], effortOf(names[i]))
		}
	}
	if !isHighEffortOption(ModelOption{ID: "gpt-6.3-astra-high", Name: "GPT-6.3-Astra (High)"}) {
		t.Errorf("isHighEffortOption(High) must be true")
	}
	if isHighEffortOption(ModelOption{ID: "gpt-6.3-astra-max", Name: "GPT-6.3-Astra (Max)"}) {
		t.Errorf("isHighEffortOption(Max) must be false")
	}
}

func TestOrchestrator_PrefersUserStatusRolesAndSkipsRetiredByIDExecutors(t *testing.T) {
	const availableModelsJSON = `{
		"response": {
			"defaultAgentModelId": "gemini-4-neon-high",
			"models": {
				"gemini-4-neon-high": {"displayName":"Gemini 4 Neon (High)","model":"MODEL_PLACEHOLDER_M532","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
				"gemini-4-neon-xhigh": {"displayName":"Gemini 4 Neon (XHigh)","model":"MODEL_PLACEHOLDER_M535","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
				"gemini-helium-high": {"displayName":"Gemini Helium (High)","model":"MODEL_PLACEHOLDER_M690","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
				"gemini-helium-xhigh": {"displayName":"Gemini Helium (XHigh)","model":"MODEL_PLACEHOLDER_M691","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New","maxTokens":1048576},
				"gemini-4-hydrogen-high": {"displayName":"Gemini 4 Hydrogen (High)","model":"MODEL_PLACEHOLDER_M525","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":false,"supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
				"gemini-4-hydrogen-xhigh": {"displayName":"Gemini 4 Hydrogen (XHigh)","model":"MODEL_PLACEHOLDER_M528","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":false,"disabled":true,"tagTitle":"Unavailable","supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
				"claude-sonnet-5-5-high": {"displayName":"Claude Sonnet 5.5 (High)","model":"MODEL_PLACEHOLDER_M405","modelProvider":"MODEL_PROVIDER_ANTHROPIC","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":250000},
				"gemini-pro-orchestrator-neon": {"displayName":"Orchestrator (Neon)","model":"MODEL_PLACEHOLDER_M537","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"tagTitle":"New"}
			},
			"agentModelSorts": [{
				"displayName": "Recommended",
				"groups": [{"modelIds": [
					"gemini-4-neon-high","gemini-4-neon-xhigh",
					"gemini-helium-high","gemini-helium-xhigh",
					"gemini-pro-orchestrator-neon",
					"claude-sonnet-5-5-high"
				]}]
			}]
		}
	}`
	const staleMendelJSON = `{
		"experimentConfig": {
			"experiments": [
				{"keyString": "enable-orchestrator-model-selection"},
				{"keyString": "orchestrator-model-roles", "string": "{\"orchestrators\":[\"gemini-4-neon\"],\"executors\":[\"gemini-4-hydrogen\",\"gemini-4-neon\",\"claude-sonnet-5-5\"]}"}
			]
		}
	}`

	t.Run("userStatus_roles_override_stale_mendel_and_stale_config_pref", func(t *testing.T) {
		resetLiveModels(t)
		home := testutil.TempHome(t)
		cfgDir := filepath.Join(home, ".gemini", "config")
		if err := os.MkdirAll(cfgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		// Persist retired Hydrogen enum in desktop config.json (pre-Helium swap leftover).
		if err := os.WriteFile(filepath.Join(cfgDir, "config.json"),
			[]byte(`{"userSettings":{"orchestratorExecutorModel":"MODEL_PLACEHOLDER_M525"}}`), 0o600); err != nil {
			t.Fatal(err)
		}

		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
				_, _ = w.Write([]byte(availableModelsJSON))
			case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
				_, _ = w.Write([]byte(staleMendelJSON))
			case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
				_, _ = w.Write([]byte(`{
					"userStatus": {
						"email": "ultra@example.com",
						"cascadeModelConfigData": {
							"orchestratorModelRoles": {
								"orchestrators": ["gemini-4-neon"],
								"executors": ["gemini-helium", "gemini-4-neon", "claude-sonnet-5-5"]
							}
						}
					}
				}`))
			default:
				http.NotFound(w, r)
			}
		})

		w := httptest.NewRecorder()
		p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		var res ModelsResponse
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if res.OrchestratorExecutorModel != "" {
			t.Fatalf("stale retired config executor must collapse to Auto (\"\"), got %q", res.OrchestratorExecutorModel)
		}
		for _, opt := range res.OrchestratorExecutorOptions {
			if strings.Contains(opt.ID, "hydrogen") || opt.Enum == "MODEL_PLACEHOLDER_M525" || opt.Enum == "MODEL_PLACEHOLDER_M528" {
				t.Fatalf("retired Hydrogen leaked into OrchestratorExecutorOptions: %+v", res.OrchestratorExecutorOptions)
			}
		}
		spec, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-high")
		if !ok {
			t.Fatalf("missing orchSpec for gemini-pro-orchestrator-neon-high")
		}
		if spec.ExecutionModelID != "gemini-helium-high" || spec.ExecutionEnum != "MODEL_PLACEHOLDER_M690" {
			t.Fatalf("neon-high executor = (%q, %q), want (gemini-helium-high, MODEL_PLACEHOLDER_M690)", spec.ExecutionModelID, spec.ExecutionEnum)
		}

		// Cached cascadeConfig still carrying retired M525 must be re-sanitized to live Helium (M690).
		staleCfg := map[string]interface{}{
			"plannerConfig": map[string]interface{}{
				"planModel":         "MODEL_PLACEHOLDER_M532",
				"modelName":         "gemini-pro-orchestrator-neon-high",
				"planExecuteConfig": map[string]interface{}{"executionModel": "MODEL_PLACEHOLDER_M525"},
			},
		}
		patched, recModel, changed := sanitizeCascadeConfigModelForSend(staleCfg, "cas-stale-m525", "test")
		if !changed {
			t.Fatalf("expected stale M525 executionModel to be re-sanitized")
		}
		if recModel != "gemini-pro-orchestrator-neon-high" {
			t.Fatalf("recordedModel = %q, want gemini-pro-orchestrator-neon-high", recModel)
		}
		gotExec := patched.(map[string]interface{})["plannerConfig"].(map[string]interface{})["planExecuteConfig"].(map[string]interface{})["executionModel"]
		if gotExec != "MODEL_PLACEHOLDER_M690" {
			t.Fatalf("sanitized executionModel = %v, want MODEL_PLACEHOLDER_M690", gotExec)
		}
	})

	t.Run("stale_mendel_without_userStatus_roles_never_falls_back_to_retired_byID", func(t *testing.T) {
		resetLiveModels(t)
		home := testutil.TempHome(t)
		cfgDir := filepath.Join(home, ".gemini", "config")
		if err := os.MkdirAll(cfgDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "config.json"),
			[]byte(`{"userSettings":{"orchestratorExecutorModel":"MODEL_PLACEHOLDER_M525"}}`), 0o600); err != nil {
			t.Fatal(err)
		}

		var mu sync.Mutex
		var sentPayload map[string]interface{}
		var annPayload map[string]interface{}
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
				_, _ = w.Write([]byte(availableModelsJSON))
			case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
				_, _ = w.Write([]byte(staleMendelJSON))
			case strings.HasSuffix(r.URL.Path, "/StartCascade"):
				_, _ = w.Write([]byte(`{"cascadeId":"cas-orch-neon-live"}`))
			case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				mu.Lock()
				annPayload = body
				mu.Unlock()
				_, _ = w.Write([]byte(`{}`))
			case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				mu.Lock()
				sentPayload = body
				mu.Unlock()
				_, _ = w.Write([]byte(`{}`))
			default:
				http.NotFound(w, r)
			}
		})

		w := httptest.NewRecorder()
		p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		var res ModelsResponse
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		for _, opt := range res.OrchestratorExecutorOptions {
			if strings.Contains(opt.ID, "hydrogen") {
				t.Fatalf("non-curated Hydrogen must never appear in OrchestratorExecutorOptions: %+v", res.OrchestratorExecutorOptions)
			}
		}
		// Neon High (M532) skips retired Hydrogen (M525) and same-enum Neon High (M532) -> Claude Sonnet 5.5 High (M405).
		specHigh, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-high")
		if !ok || specHigh.ExecutionEnum != "MODEL_PLACEHOLDER_M405" {
			t.Fatalf("neon-high spec = %+v (ok=%v), want ExecutionEnum=MODEL_PLACEHOLDER_M405", specHigh, ok)
		}
		// Neon XHigh (M535) skips retired Hydrogen (M525) -> Neon High (M532).
		specXHigh, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-xhigh")
		if !ok || specXHigh.ExecutionEnum != "MODEL_PLACEHOLDER_M532" {
			t.Fatalf("neon-xhigh spec = %+v (ok=%v), want ExecutionEnum=MODEL_PLACEHOLDER_M532", specXHigh, ok)
		}

		// End-to-end CreateCascade ("在吗") with Orch Neon High must send M405, NEVER retired M525.
		createRec := httptest.NewRecorder()
		createReq := httptest.NewRequest(http.MethodPost, "/gateway/cascade/new",
			strings.NewReader(`{"prompt":"在吗","model":"gemini-pro-orchestrator-neon-high"}`))
		p.HandleCreateCascade(createRec, createReq)
		if createRec.Code != http.StatusOK {
			t.Fatalf("HandleCreateCascade status=%d body=%s", createRec.Code, createRec.Body.String())
		}
		mu.Lock()
		defer mu.Unlock()
		if annPayload == nil || annPayload["annotations"].(map[string]interface{})["planExecute"] != true {
			t.Fatalf("expected annotations.planExecute=true, got %+v", annPayload)
		}
		gotExec := sentPayload["cascadeConfig"].(map[string]interface{})["plannerConfig"].(map[string]interface{})["planExecuteConfig"].(map[string]interface{})["executionModel"]
		if gotExec != "MODEL_PLACEHOLDER_M405" {
			t.Fatalf("CreateCascade sent executionModel = %v, want MODEL_PLACEHOLDER_M405 (never retired M525)", gotExec)
		}
	})

	t.Run("all_configured_executors_retired_keeps_server_managed_anchor_without_orphaned_planExecute", func(t *testing.T) {
		resetLiveModels(t)
		testutil.TempHome(t)

		var mu sync.Mutex
		var annPayload map[string]interface{}
		var sentPayload map[string]interface{}
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
				_, _ = w.Write([]byte(availableModelsJSON))
			case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
				// Only retired hydrogen is listed as executor.
				_, _ = w.Write([]byte(`{
					"experimentConfig": {
						"experiments": [
							{"keyString": "enable-orchestrator-model-selection"},
							{"keyString": "orchestrator-model-roles", "string": "{\"orchestrators\":[\"gemini-4-neon\"],\"executors\":[\"gemini-4-hydrogen\"]}"}
						]
					}
				}`))
			case strings.HasSuffix(r.URL.Path, "/StartCascade"):
				_, _ = w.Write([]byte(`{"cascadeId":"cas-orch-bare-fallback"}`))
			case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				mu.Lock()
				annPayload = body
				mu.Unlock()
				_, _ = w.Write([]byte(`{}`))
			case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
				var body map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&body)
				mu.Lock()
				sentPayload = body
				mu.Unlock()
				_, _ = w.Write([]byte(`{}`))
			default:
				http.NotFound(w, r)
			}
		})

		if err := p.syncLiveModels(context.Background(), true, 0); err != nil {
			t.Fatalf("syncLiveModels: %v", err)
		}
		if p.allowSyntheticOrchestrator() {
			t.Fatalf("expected allowSyntheticOrchestrator=false when zero live executors match")
		}

		createRec := httptest.NewRecorder()
		p.HandleCreateCascade(createRec, httptest.NewRequest(http.MethodPost, "/gateway/cascade/new",
			strings.NewReader(`{"prompt":"在吗","model":"gemini-pro-orchestrator-neon-high"}`)))
		if createRec.Code != http.StatusOK {
			t.Fatalf("HandleCreateCascade status=%d body=%s", createRec.Code, createRec.Body.String())
		}
		mu.Lock()
		defer mu.Unlock()
		if anns, _ := annPayload["annotations"].(map[string]interface{}); anns != nil {
			if _, hasPE := anns["planExecute"]; hasPE {
				t.Fatalf("server-managed bare anchor fallback must omit annotations.planExecute, got %+v", anns)
			}
		}
		pCfg := sentPayload["cascadeConfig"].(map[string]interface{})["plannerConfig"].(map[string]interface{})
		if pCfg["planModel"] != "MODEL_PLACEHOLDER_M537" {
			t.Fatalf("expected fallback to server-managed anchor M537, got %+v", pCfg)
		}
		if _, hasPEC := pCfg["planExecuteConfig"]; hasPEC {
			t.Fatalf("must not inject planExecuteConfig when falling back to bare anchor, got %+v", pCfg)
		}
	})

	t.Run("static_spec_cold_start_and_helium_and_coordinator_helpers", func(t *testing.T) {
		resetLiveModels(t)
		// Cold start (liveModels empty): must pick still-active claude-sonnet-5-5-high (M405), not retired M525.
		coldSpec, ok := resolveStaticOrchestratorSpec("gemini-pro-orchestrator-neon-high")
		if !ok || coldSpec.PlannerEnum != "MODEL_PLACEHOLDER_M532" || coldSpec.ExecutionEnum != "MODEL_PLACEHOLDER_M405" {
			t.Fatalf("cold-start resolveStaticOrchestratorSpec(neon-high) = %+v (ok=%v), want planner=M532 exec=M405", coldSpec, ok)
		}
		// Once liveModels is populated with Gemini Helium (and Hydrogen retired in byID only),
		// resolveStaticOrchestratorSpec must prefer live Helium over retired Hydrogen.
		g := "MODEL_PROVIDER_GOOGLE"
		raw := map[string]upstreamModel{
			"gemini-4-neon-high":     {DisplayName: "Gemini 4 Neon (High)", Model: "MODEL_PLACEHOLDER_M532", ModelProvider: g, Recommended: true},
			"gemini-helium-high":     {DisplayName: "Gemini Helium (High)", Model: "MODEL_PLACEHOLDER_M690", ModelProvider: g, Recommended: true},
			"gemini-4-hydrogen-high": {DisplayName: "Gemini 4 Hydrogen (High)", Model: "MODEL_PLACEHOLDER_M525", ModelProvider: g, Recommended: false},
		}
		opts, byID, byEnum := buildModelTables(raw, []string{"gemini-4-neon-high", "gemini-helium-high"})
		liveModels.set(opts, byID, byEnum, "gemini-4-neon-high")
		liveSpec, ok := resolveStaticOrchestratorSpec("gemini-pro-orchestrator-neon-high")
		if !ok || liveSpec.ExecutionModelID != "gemini-helium-high" || liveSpec.ExecutionEnum != "MODEL_PLACEHOLDER_M690" {
			t.Fatalf("live resolveStaticOrchestratorSpec(neon-high) = %+v (ok=%v), want gemini-helium-high/M690", liveSpec, ok)
		}
		if providerOf("MODEL_PROVIDER_GOOGLE", "gemini-pro-coordinator", "Coordinator") != "orchestrator" {
			t.Fatalf("expected gemini-pro-coordinator to classify as orchestrator")
		}
		if base, eff := splitModelBaseAndEffort("gemini-helium-high-effort"); base != "gemini-helium" || eff != "high" {
			t.Fatalf("splitModelBaseAndEffort(gemini-helium-high-effort) = (%q, %q), want (gemini-helium, high)", base, eff)
		}
		if hint, prov := orchestratorFamilyToRegularHint("helium", "xhigh"); hint != "gemini-helium-xhigh" || prov != "gemini" {
			t.Fatalf("orchestratorFamilyToRegularHint(helium, xhigh) = (%q, %q)", hint, prov)
		}
	})
}

func TestOrchestrator_RescuesFromUserStatusAndSecondarySortsAndForwardsForceRefresh(t *testing.T) {
	const regularOnlyAvailableModelsJSON = `{
		"response": {
			"defaultAgentModelId": "gemini-4-neon-high",
			"models": {
				"gemini-4-neon-high": {"displayName":"Gemini 4 Neon (High)","model":"MODEL_PLACEHOLDER_M532","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
				"gemini-4-neon-medium": {"displayName":"Gemini 4 Neon (Medium)","model":"MODEL_PLACEHOLDER_M533","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
				"gemini-helium-high": {"displayName":"Gemini Helium (High)","model":"MODEL_PLACEHOLDER_M690","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":1048576},
				"claude-opus-5-5-high": {"displayName":"Claude Opus 5.5 (High)","model":"MODEL_PLACEHOLDER_M402","modelProvider":"MODEL_PROVIDER_ANTHROPIC","recommended":true,"supportsImages":true,"supportsThinking":true,"maxTokens":250000}
			},
			"agentModelSorts": [{
				"displayName": "Recommended",
				"groups": [{"modelIds": [
					"gemini-4-neon-high","gemini-4-neon-medium",
					"gemini-helium-high",
					"claude-opus-5-5-high"
				]}]
			}]
		}
	}`

	t.Run("ultra_coordinator_anchor_in_userStatus_rescued_and_expanded_even_when_mendel_unavailable", func(t *testing.T) {
		resetLiveModels(t)
		testutil.TempHome(t)

		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
				_, _ = w.Write([]byte(regularOnlyAvailableModelsJSON))
			case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
				// Simulate Mendel endpoint error / missing flag while GetUserStatus already carries
				// Antigravity 2.42+/2.43+ server-pushed clientModelConfigs + orchestratorModelRoles.
				http.Error(w, "mendel unavailable", http.StatusServiceUnavailable)
			case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
				_, _ = w.Write([]byte(`{
					"userStatus": {
						"email": "ultra-coord@example.com",
						"cascadeModelConfigData": {
							"clientModelConfigs": [
								{"label":"Gemini 4 Neon (High)","modelId":"gemini-4-neon-high","modelOrAlias":{"model":"MODEL_PLACEHOLDER_M532"}},
								{"label":"Orchestrator","modelId":"gemini-pro-coordinator","modelOrAlias":{"model":"MODEL_PLACEHOLDER_M667"},"disabled":false,"supportsImages":true,"tagTitle":"New"}
							],
							"orchestratorModelRoles": {
								"orchestrators": ["gemini-4-neon", "claude-opus-5-5"],
								"executors": ["gemini-helium", "gemini-4-neon"]
							}
						}
					}
				}`))
			default:
				http.NotFound(w, r)
			}
		})

		w := httptest.NewRecorder()
		p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		var res ModelsResponse
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		orch := idsOf(res.Models, "orchestrator")
		want := []string{
			"gemini-pro-orchestrator-neon-high",
			"gemini-pro-orchestrator-neon-medium",
			"gemini-pro-orchestrator-opus-5-5-high",
		}
		if strings.Join(orch, ",") != strings.Join(want, ",") {
			t.Fatalf("rescued & expanded orchestrators = %v, want %v", orch, want)
		}
		if len(res.OrchestratorExecutorOptions) == 0 {
			t.Fatalf("expected OrchestratorExecutorOptions populated after rescuing Ultra anchor")
		}
		if spec, ok := liveModels.orchestratorSpecForID("gemini-pro-orchestrator-neon-high"); !ok || spec.ExecutionEnum != "MODEL_PLACEHOLDER_M690" {
			t.Fatalf("neon-high spec = %+v (ok=%v), want ExecutionEnum=MODEL_PLACEHOLDER_M690", spec, ok)
		}
	})

	t.Run("non_ultra_disabled_coordinator_in_userStatus_never_leaks_orchestrator", func(t *testing.T) {
		resetLiveModels(t)
		testutil.TempHome(t)

		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
				_, _ = w.Write([]byte(regularOnlyAvailableModelsJSON))
			case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
				_, _ = w.Write([]byte(`{
					"experimentConfig": {
						"experiments": [
							{"keyString": "enable-orchestrator-model-selection"},
							{"keyString": "orchestrator-model-roles", "string": "{\"orchestrators\":[\"gemini-4-neon\"],\"executors\":[\"gemini-helium\"]}"}
						]
					}
				}`))
			case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
				_, _ = w.Write([]byte(`{
					"userStatus": {
						"email": "pro@example.com",
						"cascadeModelConfigData": {
							"clientModelConfigs": [
								{"label":"Gemini 4 Neon (High)","modelId":"gemini-4-neon-high","modelOrAlias":{"model":"MODEL_PLACEHOLDER_M532"}},
								{"label":"Orchestrator","modelId":"gemini-pro-coordinator","modelOrAlias":{"model":"MODEL_PLACEHOLDER_M667"},"disabled":true,"tagTitle":"Ultra"}
							],
							"orchestratorModelRoles": {
								"orchestrators": ["gemini-4-neon"],
								"executors": ["gemini-helium"]
							}
						}
					}
				}`))
			default:
				http.NotFound(w, r)
			}
		})

		w := httptest.NewRecorder()
		p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
		var res ModelsResponse
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if orch := idsOf(res.Models, "orchestrator"); len(orch) != 0 {
			t.Fatalf("disabled coordinator must never leak Orchestrator to non-Ultra account, got %v", orch)
		}
		if len(res.OrchestratorExecutorOptions) != 0 {
			t.Fatalf("non-Ultra account must have empty OrchestratorExecutorOptions, got %+v", res.OrchestratorExecutorOptions)
		}
	})

	t.Run("secondary_sort_and_isInternal_curated_anchor_preserved_without_leaking_extra_regular_models", func(t *testing.T) {
		resetLiveModels(t)
		testutil.TempHome(t)

		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
				_, _ = w.Write([]byte(`{
					"response": {
						"defaultAgentModelId": "gemini-4-neon-high",
						"models": {
							"gemini-4-neon-high": {"displayName":"Gemini 4 Neon (High)","model":"MODEL_PLACEHOLDER_M532","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true},
							"gemini-helium-high": {"displayName":"Gemini Helium (High)","model":"MODEL_PLACEHOLDER_M690","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true},
							"gemini-extra-secondary": {"displayName":"Gemini Extra Secondary","model":"MODEL_PLACEHOLDER_M999","modelProvider":"MODEL_PROVIDER_GOOGLE","recommended":true},
							"gemini-pro-coordinator": {"displayName":"","model":"MODEL_PLACEHOLDER_M667","modelProvider":"MODEL_PROVIDER_GOOGLE","isInternal":true,"recommended":false}
						},
						"agentModelSorts": [
							{"displayName":"Recommended","groups":[{"modelIds":["gemini-4-neon-high","gemini-helium-high"]}]},
							{"displayName":"All","groups":[{"modelIds":["gemini-extra-secondary","gemini-pro-coordinator"]}]}
						]
					}
				}`))
			case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
				_, _ = w.Write([]byte(`{
					"experimentConfig": {
						"experiments": [
							{"keyString": "enable-orchestrator-model-selection", "disabled": true}
						]
					}
				}`))
			case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
				_, _ = w.Write([]byte(`{"userStatus":{"email":"ultra-sort2@example.com"}}`))
			default:
				http.NotFound(w, r)
			}
		})

		w := httptest.NewRecorder()
		p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
		var res ModelsResponse
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		// Explicit mendel disable keeps bare anchor unexpanded, and secondary sort must NOT pull in unrelated regular models.
		for _, m := range res.Models {
			if m.ID == "gemini-extra-secondary" {
				t.Fatalf("non-orchestrator model from AgentModelSorts[1] leaked into curated options: %+v", res.Models)
			}
		}
		orch := idsOf(res.Models, "orchestrator")
		if len(orch) != 1 || orch[0] != "gemini-pro-coordinator" {
			t.Fatalf("expected bare rescued coordinator anchor, got %v", orch)
		}
		for _, m := range res.Models {
			if m.ID == "gemini-pro-coordinator" && m.Name != "Orchestrator" {
				t.Fatalf("empty displayName coordinator anchor should default to Orchestrator, got %q", m.Name)
			}
		}
	})

	t.Run("refresh_1_forwards_forceRefresh_true_while_routine_fetch_sends_empty_body", func(t *testing.T) {
		resetLiveModels(t)
		testutil.TempHome(t)

		var mu sync.Mutex
		var bodies []string
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/GetAvailableModels") {
				var raw map[string]interface{}
				_ = json.NewDecoder(r.Body).Decode(&raw)
				b, _ := json.Marshal(raw)
				mu.Lock()
				bodies = append(bodies, string(b))
				mu.Unlock()
				_, _ = w.Write([]byte(regularOnlyAvailableModelsJSON))
				return
			}
			http.NotFound(w, r)
		})
		t.Cleanup(p.Shutdown)

		// Wait for SetTestUpstream initial background fetch (non-force) to settle.
		liveModels.waitIdle(2 * time.Second)
		p.HandleModels(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
		p.HandleModels(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))

		mu.Lock()
		defer mu.Unlock()
		if len(bodies) < 2 {
			t.Fatalf("expected >= 2 GetAvailableModels calls (initial + forced), got %v", bodies)
		}
		if bodies[0] != "{}" {
			t.Fatalf("routine GetAvailableModels body = %s, want {}", bodies[0])
		}
		if bodies[len(bodies)-1] != `{"forceRefresh":true}` {
			t.Fatalf("forced /gateway/models?refresh=1 body = %s, want {\"forceRefresh\":true}", bodies[len(bodies)-1])
		}
	})

	t.Run("cli_upstream_rescues_bare_coordinator_without_client_expansion", func(t *testing.T) {
		resetLiveModels(t)
		home := testutil.TempHome(t)

		p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
			PID:        5901,
			Version:    "2.43.1",
			AppDataDir: filepath.Join(home, ".gemini", "antigravity-cli"),
			IsCLI:      true,
		}, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/GetAvailableModels"):
				_, _ = w.Write([]byte(regularOnlyAvailableModelsJSON))
			case strings.HasSuffix(r.URL.Path, "/GetMendelFlags"):
				_, _ = w.Write([]byte(`{
					"experimentConfig": {
						"experiments": [
							{"keyString": "enable-orchestrator-model-selection"},
							{"keyString": "orchestrator-model-roles", "string": "{\"orchestrators\":[\"gemini-4-neon\"],\"executors\":[\"gemini-helium\"]}"}
						]
					}
				}`))
			case strings.HasSuffix(r.URL.Path, "/GetUserStatus"):
				_, _ = w.Write([]byte(`{
					"userStatus": {
						"email": "ultra-cli@example.com",
						"cascadeModelConfigData": {
							"clientModelConfigs": [
								{"label":"Orchestrator","modelId":"gemini-pro-coordinator","modelOrAlias":{"model":"MODEL_PLACEHOLDER_M667"},"disabled":false}
							]
						}
					}
				}`))
			default:
				http.NotFound(w, r)
			}
		})

		w := httptest.NewRecorder()
		p.HandleModels(w, httptest.NewRequest(http.MethodGet, "/gateway/models?refresh=1", nil))
		var res ModelsResponse
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		orch := idsOf(res.Models, "orchestrator")
		if len(orch) != 1 || orch[0] != "gemini-pro-coordinator" {
			t.Fatalf("CLI upstream should expose rescued bare coordinator anchor only, got %v", orch)
		}
		if len(res.OrchestratorExecutorOptions) != 0 {
			t.Fatalf("CLI upstream must omit OrchestratorExecutorOptions, got %+v", res.OrchestratorExecutorOptions)
		}
	})
}
