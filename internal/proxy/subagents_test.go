package proxy

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

// 结构取自真实抓包：父会话 invoke_subagent 步骤（2 个子代理）。
const invokeSubagentStepJSON = `{
  "type": "CORTEX_STEP_TYPE_INVOKE_SUBAGENT",
  "status": "CORTEX_STEP_STATUS_DONE",
  "metadata": {"sourceTrajectoryStepInfo": {"stepIndex": 6}},
  "invokeSubagent": {
    "subagents": [
      {"typeName": "research", "role": "Embodied AI Researcher", "initialPrompt": "调研具身智能", "inherit": true, "modelTier": "MODEL_TIER_FLASH"},
      {"typeName": "hardware_researcher", "role": "AI Hardware Analyst", "initialPrompt": "调研算力芯片", "modelTier": "MODEL_TIER_FLASH"}
    ],
    "results": [
      {"conversationId": "child-a", "logAbsoluteUri": "file:///x/transcript.jsonl"},
      {"conversationId": "child-b", "logAbsoluteUri": "file:///y/transcript.jsonl"}
    ]
  }
}`

func parseStep(t *testing.T, raw string) TrajectoryStep {
	t.Helper()
	var s TrajectoryStep
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBuildSubagents_PairsSpecsWithResults(t *testing.T) {
	p := &Proxy{}
	items := p.buildSubagents([]TrajectoryStep{{Type: "CORTEX_STEP_TYPE_USER_INPUT"}, parseStep(t, invokeSubagentStepJSON)})
	if len(items) != 2 {
		t.Fatalf("want 2 subagents, got %d: %+v", len(items), items)
	}
	if items[0].ConversationID != "child-a" || items[0].Role != "Embodied AI Researcher" || items[0].TypeName != "research" || items[0].StepIndex != 6 {
		t.Fatalf("first item wrong: %+v", items[0])
	}
	if items[1].ConversationID != "child-b" || items[1].TypeName != "hardware_researcher" || items[1].Prompt != "调研算力芯片" {
		t.Fatalf("second item wrong: %+v", items[1])
	}
}

func TestBuildSubagents_SkipsPendingAndUnrelated(t *testing.T) {
	p := &Proxy{}
	pending := parseStep(t, `{"type":"CORTEX_STEP_TYPE_INVOKE_SUBAGENT","invokeSubagent":{"subagents":[{"typeName":"self"}],"results":[]}}`)
	noID := parseStep(t, `{"type":"CORTEX_STEP_TYPE_INVOKE_SUBAGENT","invokeSubagent":{"subagents":[{"typeName":"self"}],"results":[{"conversationId":"  "}]}}`)
	if got := p.buildSubagents([]TrajectoryStep{pending, noID}); len(got) != 0 {
		t.Fatalf("expected none, got %+v", got)
	}
	if got := p.buildSubagents(nil); got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
}

func TestBuildSubagents_TruncatesLongPrompt(t *testing.T) {
	p := &Proxy{}
	long := strings.Repeat("长", subagentPromptMaxRunes+50)
	step := parseStep(t, `{"type":"CORTEX_STEP_TYPE_INVOKE_SUBAGENT","invokeSubagent":{"subagents":[{"initialPrompt":"`+long+`"}],"results":[{"conversationId":"c"}]}}`)
	items := p.buildSubagents([]TrajectoryStep{step})
	if got := len([]rune(items[0].Prompt)); got != subagentPromptMaxRunes+1 { // +1 for the ellipsis
		t.Fatalf("prompt runes = %d", got)
	}
}

func TestSubagentIdentity(t *testing.T) {
	var raw upstreamTrajectoryResp
	body := `{"trajectory":{"cascadeId":"c","metadata":{"parentConversationId":"parent-1","subagentSpec":{"typeName":"research","role":"Web UI investigator"}}}}`
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatal(err)
	}
	parent, role := subagentIdentity(&raw)
	if parent != "parent-1" || role != "Web UI investigator" {
		t.Fatalf("got %q %q", parent, role)
	}

	// role 缺失时退回 typeName
	raw = upstreamTrajectoryResp{}
	_ = json.Unmarshal([]byte(`{"trajectory":{"metadata":{"parentConversationId":"p","subagentSpec":{"typeName":"self"}}}}`), &raw)
	if _, role := subagentIdentity(&raw); role != "self" {
		t.Fatalf("fallback role = %q", role)
	}

	// 普通会话
	raw = upstreamTrajectoryResp{}
	_ = json.Unmarshal([]byte(`{"trajectory":{"metadata":{"createdAt":"x"}}}`), &raw)
	if parent, role := subagentIdentity(&raw); parent != "" || role != "" {
		t.Fatalf("main conversation reported as subagent: %q %q", parent, role)
	}
	if parent, role := subagentIdentity(nil); parent != "" || role != "" {
		t.Fatal("nil must be a no-op")
	}
}

// fakeSubagentUpstream serves a list snapshot and records ForceStopCascadeTree calls.
type fakeSubagentUpstream struct {
	mu      sync.Mutex
	list    string
	stopped []string
	srv     *httptest.Server
}

func newFakeSubagentUpstream(t *testing.T, list string) (*fakeSubagentUpstream, *Proxy) {
	t.Helper()
	f := &fakeSubagentUpstream{list: list}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		defer f.mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Write([]byte(f.list))
		case strings.HasSuffix(r.URL.Path, "/ForceStopCascadeTree"):
			var req struct {
				ConversationID string `json:"conversationId"`
			}
			json.NewDecoder(r.Body).Decode(&req)
			f.stopped = append(f.stopped, req.ConversationID)
			w.Write([]byte(`{"stoppedConversationIds":["` + req.ConversationID + `"]}`))
		default:
			w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.activePort = f.srv.Listener.Addr().(*net.TCPAddr).Port
	p.activeToken = "t"
	return f, p
}

func (f *fakeSubagentUpstream) setList(list string) {
	f.mu.Lock()
	f.list = list
	f.mu.Unlock()
}

const subagentListFixture = `{"trajectorySummaries":{
 "main-1":  {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":8,"summary":"Main task","trajectoryMetadata":{"createdAt":"x"}},
 "child-a": {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":12,"summary":"Embodied AI","trajectoryMetadata":{"parentConversationId":"main-1"}},
 "child-b": {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":30,"summary":"Hardware","trajectoryMetadata":{"parentConversationId":"main-1"}}
}}`

func TestEnrichSubagents_LiveStatus(t *testing.T) {
	_, p := newFakeSubagentUpstream(t, subagentListFixture)
	in := []SubagentItem{{ConversationID: "child-a"}, {ConversationID: "child-b"}, {ConversationID: "deleted-c"}}
	out := p.enrichSubagents(in)
	want := []struct {
		status string
		steps  int
		title  string
	}{{"running", 12, "Embodied AI"}, {"done", 30, "Hardware"}, {"gone", 0, ""}}
	for i, w := range want {
		if out[i].Status != w.status || out[i].StepCount != w.steps || out[i].Title != w.title {
			t.Fatalf("item %d = %+v, want %+v", i, out[i], w)
		}
	}
	if in[0].Status != "" {
		t.Fatal("input must not be mutated")
	}
	if got := p.enrichSubagents(nil); got != nil {
		t.Fatalf("nil in, nil out; got %+v", got)
	}
}

func TestSubagentLiveSignature_ChangesWithChildState(t *testing.T) {
	f, p := newFakeSubagentUpstream(t, subagentListFixture)
	raw := &upstreamTrajectoryResp{}
	raw.Trajectory.Steps = []TrajectoryStep{parseStep(t, invokeSubagentStepJSON)}

	first := p.subagentLiveSignature(raw)
	if first == "" {
		t.Fatal("expected a signature when subagents exist")
	}
	if again := p.subagentLiveSignature(raw); again != first {
		t.Fatalf("signature must be stable: %q vs %q", first, again)
	}

	f.setList(strings.Replace(subagentListFixture, `"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":12`, `"status":"CASCADE_RUN_STATUS_IDLE","stepCount":13`, 1))
	p.invalidateAllTrajectories()
	if changed := p.subagentLiveSignature(raw); changed == first {
		t.Fatal("signature must change when a child finishes")
	}

	if got := p.subagentLiveSignature(&upstreamTrajectoryResp{}); got != "" {
		t.Fatalf("no subagents → empty signature, got %q", got)
	}
	if got := p.subagentLiveSignature(nil); got != "" {
		t.Fatalf("nil → empty signature, got %q", got)
	}
}

func postStop(p *Proxy, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/gateway/subagent/stop", strings.NewReader(body))
	rec := httptest.NewRecorder()
	p.HandleSubagentStop(rec, req)
	return rec
}

func TestHandleSubagentStop(t *testing.T) {
	f, p := newFakeSubagentUpstream(t, subagentListFixture)

	rec := postStop(p, `{"conversationId":"child-a"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("stop child: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Success bool     `json:"success"`
		Stopped []string `json:"stopped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp.Success || len(resp.Stopped) != 1 || resp.Stopped[0] != "child-a" {
		t.Fatalf("bad response: %s (%v)", rec.Body.String(), err)
	}
	f.mu.Lock()
	got := append([]string(nil), f.stopped...)
	f.mu.Unlock()
	if len(got) != 1 || got[0] != "child-a" {
		t.Fatalf("upstream stop calls = %v", got)
	}

	// 主会话绝不能通过这个接口被停掉
	if rec := postStop(p, `{"conversationId":"main-1"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("main conversation: want 400, got %d", rec.Code)
	}
	if rec := postStop(p, `{"conversationId":"nope"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown: want 404, got %d", rec.Code)
	}
	if rec := postStop(p, `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty: want 400, got %d", rec.Code)
	}
	if rec := postStop(p, `not json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json: want 400, got %d", rec.Code)
	}
	f.mu.Lock()
	n := len(f.stopped)
	f.mu.Unlock()
	if n != 1 {
		t.Fatalf("rejected requests must not reach upstream; stop calls = %d", n)
	}

	req := httptest.NewRequest(http.MethodGet, "/gateway/subagent/stop", nil)
	rr := httptest.NewRecorder()
	p.HandleSubagentStop(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: want 405, got %d", rr.Code)
	}
}

func TestHandleSubagentStop_NoUpstream(t *testing.T) {
	p := NewProxy(inspector.NewInspector(time.Second))
	if rec := postStop(p, `{"conversationId":"x"}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("want 503, got %d", rec.Code)
	}
}

func TestBuildTrajectoryMessages_InlineSubagentCards(t *testing.T) {
	steps := []TrajectoryStep{
		parseStep(t, `{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"userResponse":"并行调研"}}`),
		parseStep(t, `{"type":"CORTEX_STEP_TYPE_VIEW_FILE"}`),
		parseStep(t, invokeSubagentStepJSON),
		parseStep(t, `{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"已派发"}}`),
	}
	msgs, tools := buildTrajectoryMessages(steps)
	// user, tools(1), subagent×2, agent
	var kinds []string
	for _, m := range msgs {
		kinds = append(kinds, m.Type)
	}
	want := []string{"user", "tools", "subagent", "subagent", "agent"}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Fatalf("message kinds = %v, want %v", kinds, want)
	}
	if tools != 1 {
		t.Fatalf("invoke_subagent must not count as a tool step; tools = %d", tools)
	}
	a, b := msgs[2], msgs[3]
	if a.ID != "subagent-child-a" || b.ID != "subagent-child-b" {
		t.Fatalf("stable ids expected, got %q %q", a.ID, b.ID)
	}
	if a.Subagent == nil || a.Subagent.Role != "Embodied AI Researcher" || a.Text != "Embodied AI Researcher" {
		t.Fatalf("card a wrong: %+v", a)
	}
	if a.StepIndex == nil || *a.StepIndex != 2 {
		t.Fatalf("card must carry its step index, got %v", a.StepIndex)
	}
}

func TestEnrichSubagentMessages_DoesNotMutateInput(t *testing.T) {
	_, p := newFakeSubagentUpstream(t, subagentListFixture)
	steps := []TrajectoryStep{parseStep(t, invokeSubagentStepJSON)}
	msgs, _ := buildTrajectoryMessages(steps)

	out := p.enrichSubagentMessages(msgs)
	if out[0].Subagent.Status != "running" || out[0].Subagent.StepCount != 12 {
		t.Fatalf("child-a not enriched: %+v", out[0].Subagent)
	}
	if out[1].Subagent.Status != "done" {
		t.Fatalf("child-b not enriched: %+v", out[1].Subagent)
	}
	if msgs[0].Subagent.Status != "" {
		t.Fatal("cached input messages must stay untouched")
	}

	plain := []CascadeMessageItem{{ID: "x", Type: "agent"}}
	if got := p.enrichSubagentMessages(plain); &got[0] != &plain[0] {
		t.Fatal("no subagent cards → same slice returned")
	}
}

func TestEnrichSubagents_PopulatesRuntimeModelAndWorkflowCards(t *testing.T) {
	origResolver := resolveSubagentRuntimeModel
	resolveSubagentRuntimeModel = func(convID string) string {
		switch convID {
		case "child-a":
			return "Gemini 4 Hydrogen (Orchestrator)"
		case "child-b":
			return "Gemini 4 Neon (High)"
		default:
			return ""
		}
	}
	t.Cleanup(func() { resolveSubagentRuntimeModel = origResolver })

	_, p := newFakeSubagentUpstream(t, subagentListFixture)
	steps := []TrajectoryStep{parseStep(t, invokeSubagentStepJSON)}

	// 1. enrichSubagents populates RuntimeModel while keeping requested ModelTier intact
	subs := p.enrichSubagents(p.buildSubagents(steps))
	if subs[0].ModelTier != "MODEL_TIER_FLASH" || subs[0].RuntimeModel != "Gemini 4 Hydrogen (Orchestrator)" {
		t.Fatalf("sub[0] unexpected model fields: %+v", subs[0])
	}
	if subs[1].RuntimeModel != "Gemini 4 Neon (High)" {
		t.Fatalf("sub[1] unexpected runtimeModel: %+v", subs[1])
	}

	// 2. enrichSubagentMessages populates both inline Subagent cards and Workflow phase Subagents without mutating input
	wfMsg := CascadeMessageItem{
		ID:   "wf-1",
		Type: "workflow",
		Workflow: &WorkflowItem{
			Status: "running",
			Phases: []WorkflowPhaseItem{{
				Name:   "Plan",
				Status: "running",
				Subagents: []SubagentItem{{
					ConversationID: "child-a",
					Role:           "Planner",
					ModelTier:      "inherit",
				}},
			}},
		},
	}
	msgs, _ := buildTrajectoryMessages(steps)
	msgs = append(msgs, wfMsg)

	out := p.enrichSubagentMessages(msgs)
	if out[0].Subagent.RuntimeModel != "Gemini 4 Hydrogen (Orchestrator)" {
		t.Fatalf("inline subagent missing runtimeModel: %+v", out[0].Subagent)
	}
	gotWfSub := out[len(out)-1].Workflow.Phases[0].Subagents[0]
	if gotWfSub.RuntimeModel != "Gemini 4 Hydrogen (Orchestrator)" || gotWfSub.Status != "running" || gotWfSub.StepCount != 12 {
		t.Fatalf("workflow subagent not enriched: %+v", gotWfSub)
	}
	if wfMsg.Workflow.Phases[0].Subagents[0].RuntimeModel != "" {
		t.Fatal("cached workflow message must not be mutated")
	}

	// 3. subagentLiveSignature includes runtimeModel so live stream pushes when model resolves
	raw := &upstreamTrajectoryResp{}
	raw.Trajectory.Steps = steps
	sig := p.subagentLiveSignature(raw)
	if !strings.Contains(sig, "Gemini 4 Hydrogen (Orchestrator)") {
		t.Fatalf("subagentLiveSignature missing runtimeModel: %q", sig)
	}
}

func TestSubagentNestedGrandchildRunningPropagation(t *testing.T) {
	ClearSubagentTokenCaches()
	defer ClearSubagentTokenCaches()

	grandchildStatus := "CASCADE_RUN_STATUS_RUNNING"
	grandchildSteps := 5

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			fmt.Fprintf(w, `{"trajectorySummaries":{
				"parent-1":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":10,"summary":"Parent"},
				"child-1":{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":20,"summary":"DeepCoder","trajectoryMetadata":{"parentConversationId":"parent-1"}},
				"grand-1":{"status":%q,"stepCount":%d,"summary":"Worker","trajectoryMetadata":{"parentConversationId":"child-1"}}
			}}`, grandchildStatus, grandchildSteps)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	})

	// 1. Even though child-1 is IDLE, its own child grand-1 is RUNNING -> child-1 must report "running"
	enriched := p.enrichSubagents([]SubagentItem{{ConversationID: "child-1", Role: "DeepCoder"}})
	if len(enriched) != 1 || enriched[0].Status != subagentStatusRunning {
		t.Fatalf("expected child-1 to be promoted to running while grand-1 runs, got: %+v", enriched)
	}
	if !p.hasRunningSubagentDescendant("parent-1") {
		t.Fatal("expected hasRunningSubagentDescendant(parent-1) = true while grand-1 is running")
	}

	raw := &upstreamTrajectoryResp{}
	raw.Trajectory.Steps = []TrajectoryStep{parseStep(t, `{"type":"CORTEX_STEP_TYPE_INVOKE_SUBAGENT","invokeSubagent":{"results":[{"conversationId":"child-1"}]}}`)}
	sig1 := p.subagentLiveSignature(raw)

	// 2. When grand-1 makes progress, subagentLiveSignature changes so parent stream pushes updates
	grandchildSteps = 12
	p.allTrajectories.mu.Lock()
	p.allTrajectories.fetchedAt = time.Time{}
	p.allTrajectories.mu.Unlock()
	sig2 := p.subagentLiveSignature(raw)
	if sig1 == sig2 {
		t.Fatalf("expected subagentLiveSignature to change when grandchild steps advance (%q vs %q)", sig1, sig2)
	}

	// 3. When grand-1 finishes, child-1 returns to done and parent no longer has running descendants
	grandchildStatus = "CASCADE_RUN_STATUS_IDLE"
	p.allTrajectories.mu.Lock()
	p.allTrajectories.fetchedAt = time.Time{}
	p.allTrajectories.mu.Unlock()
	enrichedDone := p.enrichSubagents([]SubagentItem{{ConversationID: "child-1", Role: "DeepCoder"}})
	if len(enrichedDone) != 1 || enrichedDone[0].Status != subagentStatusDone {
		t.Fatalf("expected child-1 to settle to done once grand-1 finishes, got: %+v", enrichedDone)
	}
	if p.hasRunningSubagentDescendant("parent-1") {
		t.Fatal("expected hasRunningSubagentDescendant(parent-1) = false once grand-1 is idle")
	}
}

func TestEnrichSubagents_LiveRPCModelFallbackAndSubagentSessionModel(t *testing.T) {
	resetLiveModels(t)
	ClearSubagentTokenCaches()
	t.Cleanup(ClearSubagentTokenCaches)

	origResolve := resolveSubagentRuntimeModel
	resolveSubagentRuntimeModel = func(string) string { return "" }
	t.Cleanup(func() { resolveSubagentRuntimeModel = origResolve })

	var genMetaCalls int
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories":
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"child-live":{"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":4,"trajectoryMetadata":{"parentConversationId":"parent-live"}}
			}}`))
		case "/exa.language_server_pb.LanguageServerService/GetCascadeTrajectoryGeneratorMetadata":
			genMetaCalls++
			_, _ = w.Write([]byte(`{"generatorMetadata":[{"chatModel":{"model":"MODEL_PLACEHOLDER_M669","responseModelFull":"gemini-flash-worker-agy","modelDisplayName":"Gemini 4 Hydrogen (Orchestrator)"}}]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	enriched := p.enrichSubagents([]SubagentItem{{ConversationID: "child-live", Role: "Researcher", ModelTier: "inherit"}})
	if len(enriched) != 1 {
		t.Fatalf("expected 1 enriched subagent, got %d", len(enriched))
	}
	if enriched[0].RuntimeModel != "Gemini 4 Hydrogen (Orchestrator)" {
		t.Fatalf("expected live RPC RuntimeModel, got %q", enriched[0].RuntimeModel)
	}
	if genMetaCalls != 1 {
		t.Fatalf("expected 1 live RPC call, got %d", genMetaCalls)
	}

	// Second call within TTL must hit cache (0 additional RPCs).
	enriched2 := p.enrichSubagents([]SubagentItem{{ConversationID: "child-live", Role: "Researcher", ModelTier: "inherit"}})
	if enriched2[0].RuntimeModel != "Gemini 4 Hydrogen (Orchestrator)" || genMetaCalls != 1 {
		t.Fatalf("expected cached RuntimeModel without extra RPC: model=%q calls=%d", enriched2[0].RuntimeModel, genMetaCalls)
	}

	// Subagent's own read-only session model prefers ContextMeter.ModelName > live cache > details.SubagentModel.
	details := &TrajectoryDetails{
		ParentConversation: "parent-live",
		SubagentModel:      "Gemini 4 Neon (High)",
		ContextMeter:       &ContextMeterItem{ModelName: "Gemini 4 Hydrogen (Orchestrator)"},
	}
	if got := resolveSubagentSessionModel("child-live", details); got != "Gemini 4 Hydrogen (Orchestrator)" {
		t.Fatalf("resolveSubagentSessionModel with contextMeter got %q", got)
	}
	details.ContextMeter = nil
	if got := resolveSubagentSessionModel("child-live", details); got != "Gemini 4 Hydrogen (Orchestrator)" {
		t.Fatalf("resolveSubagentSessionModel with live cache got %q", got)
	}

	// Internal worker enum resolves cleanly in generatorModelOf.
	step := TrajectoryStep{}
	step.Metadata.GeneratorModel = "MODEL_PLACEHOLDER_M669"
	id, name := generatorModelOf(step)
	if id != "gemini-flash-worker-agy" || name != "Gemini 4 Hydrogen (Orchestrator)" {
		t.Fatalf("generatorModelOf(M669) = (%q, %q), want (gemini-flash-worker-agy, Gemini 4 Hydrogen (Orchestrator))", id, name)
	}
}

func TestBuildSubagents_ExtractsStepRenderInfoAgentsAndWorkflowPhases(t *testing.T) {
	p := &Proxy{}
	wfStep := parseStep(t, `{
	  "type": "CORTEX_STEP_TYPE_GENERIC",
	  "status": "CORTEX_STEP_STATUS_RUNNING",
	  "metadata": {
	    "sourceTrajectoryStepInfo": {"stepIndex": 9},
	    "toolCall": {
	      "name": "run_workflow",
	      "argumentsJson": "{\"Description\":\"并行拉片第一季\",\"Script\":\"phase('S1')\"}"
	    }
	  },
	  "generic": {
	    "result": {
	      "stepRenderInfo": {
	        "title": "并行拉片第一季",
	        "titleParts": [
	          {"agent": {"conversationId": "wf-title-1", "title": "拉片S1第001-010集", "subtitle": "标题直引"}}
	        ],
	        "contentBlocks": [
	          {"agent": {"conversationId": "wf-block-1", "title": "拉片S1第011-020集", "subtitle": "块直引"}},
	          {
	            "step": {
	              "status": "CORTEX_STEP_STATUS_RUNNING",
	              "renderInfo": {
	                "title": "Parallel Batch",
	                "contentBlocks": [
	                  {"agent": {"conversationId": "wf-nested-1", "title": "拉片S1第021-030集", "subtitle": "嵌套阶段"}},
	                  {"agent": {"conversationId": "child-a", "title": "Duplicate of invoke_subagent"}}
	                ]
	              }
	            }
	          }
	        ]
	      }
	    }
	  }
	}`)

	items := p.buildSubagents([]TrajectoryStep{parseStep(t, invokeSubagentStepJSON), wfStep})
	if len(items) != 5 {
		t.Fatalf("want 5 deduplicated subagents (2 invoke + 3 renderInfo), got %d: %+v", len(items), items)
	}
	// INVOKE_SUBAGENT entry retains priority over duplicate child-a inside StepRenderInfo.
	if items[0].ConversationID != "child-a" || items[0].Role != "Embodied AI Researcher" {
		t.Fatalf("expected invoke_subagent child-a preserved first, got %+v", items[0])
	}
	if items[2].ConversationID != "wf-title-1" || items[2].Title != "拉片S1第001-010集" || items[2].StepIndex != 9 {
		t.Fatalf("unexpected titlePart agent: %+v", items[2])
	}
	if items[3].ConversationID != "wf-block-1" || items[3].Prompt != "块直引" {
		t.Fatalf("unexpected contentBlock agent: %+v", items[3])
	}
	if items[4].ConversationID != "wf-nested-1" || items[4].Title != "拉片S1第021-030集" {
		t.Fatalf("unexpected nested step agent: %+v", items[4])
	}

	// parseWorkflowFromStep attaches StepRenderInfo agents onto the active phase.
	wf := parseWorkflowFromStep(wfStep, 9)
	if wf == nil || len(wf.Phases) != 1 {
		t.Fatalf("expected 1 workflow phase, got %+v", wf)
	}
	if len(wf.Phases[0].Subagents) != 4 {
		t.Fatalf("expected 4 renderInfo subagents on workflow phase, got %d: %+v", len(wf.Phases[0].Subagents), wf.Phases[0].Subagents)
	}
	if wf.Phases[0].Subagents[0].ConversationID != "wf-title-1" || wf.Phases[0].Subagents[2].ConversationID != "wf-nested-1" {
		t.Fatalf("unexpected phase subagents: %+v", wf.Phases[0].Subagents)
	}
}

func TestCollectStepRenderInfoAgents_FiltersStatusOnlySubtitlesFromPrompt(t *testing.T) {
	p := &Proxy{}
	wfStep := parseStep(t, `{
	  "type": "CORTEX_STEP_TYPE_GENERIC",
	  "status": "CORTEX_STEP_STATUS_RUNNING",
	  "metadata": {
	    "sourceTrajectoryStepInfo": {"stepIndex": 12},
	    "toolCall": {
	      "name": "run_workflow",
	      "argumentsJson": "{\"Description\":\"Round-2 4-way parallel re-verification\",\"Script\":\"phase('P1')\"}"
	    }
	  },
	  "generic": {
	    "result": {
	      "stepRenderInfo": {
	        "title": "Round-2 4-way parallel re-verification",
	        "contentBlocks": [
	          {"agent": {"conversationId": "sa-status-1", "title": "R2 Verify: Android Core", "subtitle": "Running · research"}},
	          {"agent": {"conversationId": "sa-status-2", "title": "R2 Verify: Rust Core", "subtitle": "Done · self"}},
	          {"agent": {"conversationId": "sa-status-3", "title": "R2 Verify: Browser", "subtitle": "Waiting"}},
	          {"agent": {"conversationId": "sa-status-4", "title": "R2 Verify: Steps", "subtitle": "Running · 12 steps"}},
	          {"agent": {"conversationId": "sa-real-prompt", "title": "R2 Verify: Real Prompt", "subtitle": "Running full regression checks across backup and security APIs"}},
	          {"agent": {"conversationId": "sa-zh-sub", "title": "R2 Verify: ZH", "subtitle": "复核安全模块"}}
	        ]
	      }
	    }
	  }
	}`)

	items := p.buildSubagents([]TrajectoryStep{wfStep})
	if len(items) != 6 {
		t.Fatalf("want 6 subagents, got %d: %+v", len(items), items)
	}
	byID := make(map[string]SubagentItem, len(items))
	for _, it := range items {
		byID[it.ConversationID] = it
	}
	for _, id := range []string{"sa-status-1", "sa-status-2", "sa-status-3", "sa-status-4"} {
		if got := byID[id].Prompt; got != "" {
			t.Fatalf("expected status-only subtitle to be excluded from Prompt for %s, got %q", id, got)
		}
	}
	if got := byID["sa-real-prompt"].Prompt; got != "Running full regression checks across backup and security APIs" {
		t.Fatalf("expected real prompt preserved, got %q", got)
	}
	if got := byID["sa-zh-sub"].Prompt; got != "复核安全模块" {
		t.Fatalf("expected localized non-status subtitle preserved, got %q", got)
	}
}

func TestEnrichSubagentsForCascade_MergesParentLinkedAndExcludesNonSubagents(t *testing.T) {
	origResolve := resolveSubagentRuntimeModel
	resolveSubagentRuntimeModel = func(string) string { return "" }
	t.Cleanup(func() { resolveSubagentRuntimeModel = origResolve })

	recentBase := time.Now().UTC().Add(-2 * time.Minute)
	t1 := recentBase.Format(time.RFC3339)
	t2 := recentBase.Add(time.Second).Format(time.RFC3339)
	t3 := recentBase.Add(2 * time.Second).Format(time.RFC3339)
	list := `{"trajectorySummaries":{
		"main-wf":      {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":12,"summary":"Write A Script"},
		"wf-child-2":   {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":7,"summary":"拉片S1第071-080集","createdTime":"` + t2 + `","trajectoryMetadata":{"parentConversationId":"main-wf","subagentSpec":{"typeName":"self","role":"拉片S1第071-080集"}}},
		"wf-child-1":   {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":15,"summary":"拉片S1第011-020集","createdTime":"` + t1 + `","trajectoryMetadata":{"parentConversationId":"main-wf","subagentSpec":{"typeName":"self","role":"拉片S1第011-020集"}}},
		"wf-grand-1":   {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":3,"summary":"Grandchild","createdTime":"` + t3 + `","trajectoryMetadata":{"parentConversationId":"wf-child-2","rootConversationId":"main-wf"}},
		"btw-side-1":   {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"summary":"Side Question","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","trajectoryMetadata":{"parentConversationId":"main-wf"}},
		"battle-arm-1": {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":4,"summary":"Battle Arm","trajectoryMetadata":{"parentConversationId":"main-wf","isBattleModeFork":true}},
		"deleted-sub":  {"status":"CASCADE_RUN_STATUS_IDLE","stepCount":1,"summary":"Deleted Sub","trajectoryMetadata":{"parentConversationId":"main-wf"}}
	}}`
	_, p := newFakeSubagentUpstream(t, list)

	RecordDeletedCascade("deleted-sub")
	t.Cleanup(func() {
		RemoveDeletedCascadeTombstone("deleted-sub")
	})

	view := p.newSubagentFrameView()
	// Empty initial items (no INVOKE_SUBAGENT step in parent trajectory, matching run_workflow).
	got := p.enrichSubagentsForCascadeWithView("main-wf", nil, view)
	if len(got) != 2 {
		t.Fatalf("want 2 direct workflow subagents, got %d: %+v", len(got), got)
	}
	if got[0].ConversationID != "wf-child-1" || got[0].Status != subagentStatusDone || got[0].Role != "拉片S1第011-020集" || got[0].TypeName != "self" {
		t.Fatalf("first merged subagent mismatch (expected createdTime order): %+v", got[0])
	}
	if got[1].ConversationID != "wf-child-2" || got[1].Status != subagentStatusRunning || got[1].StepCount != 7 {
		t.Fatalf("second merged subagent mismatch: %+v", got[1])
	}

	// Verify HandleSubagentStop allows stopping a run_workflow subagent and refuses the parent.
	req := httptest.NewRequest(http.MethodPost, "/gateway/subagent/stop", strings.NewReader(`{"conversationId":"wf-child-2"}`))
	rec := httptest.NewRecorder()
	p.HandleSubagentStop(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 stopping workflow subagent, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSubagentLiveSignature_TracksParentLinkedWorkflowSubagents(t *testing.T) {
	origResolve := resolveSubagentRuntimeModel
	resolveSubagentRuntimeModel = func(string) string { return "" }
	t.Cleanup(func() { resolveSubagentRuntimeModel = origResolve })

	list1 := `{"trajectorySummaries":{
		"main-wf":    {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":10,"summary":"Write A Script"},
		"wf-child-1": {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":5,"summary":"拉片S1第011-020集","trajectoryMetadata":{"parentConversationId":"main-wf"}}
	}}`
	f, p := newFakeSubagentUpstream(t, list1)

	// Warm allTrajectories index (as done during initial fetch/Jetbox stream).
	view1 := p.newSubagentFrameView()
	_ = view1.ensureIndex()

	parentRaw := &upstreamTrajectoryResp{}
	parentRaw.Trajectory.CascadeID = "main-wf"
	parentRaw.Trajectory.Steps = []TrajectoryStep{{Type: "CORTEX_STEP_TYPE_GENERIC", Status: "CORTEX_STEP_STATUS_RUNNING"}}

	sig1 := p.subagentLiveSignatureWithView(parentRaw, view1)
	if !strings.Contains(sig1, "wf-child-1:") {
		t.Fatalf("expected signature to include parent-linked workflow subagent wf-child-1, got %q", sig1)
	}

	// Advance child step count and add a second workflow subagent -> signature must change.
	f.setList(`{"trajectorySummaries":{
		"main-wf":    {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":10,"summary":"Write A Script"},
		"wf-child-1": {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":9,"summary":"拉片S1第011-020集","trajectoryMetadata":{"parentConversationId":"main-wf"}},
		"wf-child-2": {"status":"CASCADE_RUN_STATUS_RUNNING","stepCount":2,"summary":"拉片S1第021-030集","trajectoryMetadata":{"parentConversationId":"main-wf"}}
	}}`)
	p.invalidateAllTrajectories()
	view2 := p.newSubagentFrameView()
	_ = view2.ensureIndex()

	sig2 := p.subagentLiveSignatureWithView(parentRaw, view2)
	if sig2 == sig1 || !strings.Contains(sig2, "wf-child-2:") {
		t.Fatalf("expected signature to change when workflow subagent progresses/spawns: sig1=%q sig2=%q", sig1, sig2)
	}
}

func TestLoadTrajectory_SkipsRemoteControlCascade(t *testing.T) {
	var loadCalls int
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/LoadTrajectory") {
			loadCalls++
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	port, token := p.ActiveUpstream()
	err := p.LoadTrajectory("rc~peer-inst-1~550e8400-e29b-41d4-a716-446655440000", port, token)
	if err == nil {
		t.Fatal("expected error skipping local LoadTrajectory for Remote Control cascade")
	}
	if loadCalls != 0 {
		t.Fatalf("expected 0 upstream LoadTrajectory calls for rc~ cascade, got %d", loadCalls)
	}
}
