package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestIsNextPromptAvailable_SkipsTranslationOnlyModels(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	p := NewProxy(inspector.NewInspector(time.Second))

	modeOpenAI := AIAssistEngineOpenAI
	baseURL := "http://127.0.0.1:9189/v1"
	key := "test-key-placeholder"

	for _, mtModel := range []string{
		"hy-mt2-dev",
		"hy-mt2-general",
		"tencent/hy-mt2-1.8b",
		"hunyuan-mt-7b",
		"qwen-mt-turbo",
		"qwen-mt-plus",
		"qwen/qwen-mt-flash",
		"qwen3-mt-plus",
		"opus-mt-en-zh",
		"nllb-200-distilled-600M",
		"nllb:600m",
		"m2m100_418M",
		"translategemma-4b-it",
	} {
		m := mtModel
		if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
			EngineMode:    &modeOpenAI,
			CustomBaseURL: &baseURL,
			CustomModel:   &m,
			CustomAPIKey:  &key,
		}); err != nil {
			t.Fatalf("update prefs (%s): %v", mtModel, err)
		}
		if !p.IsAIAssistAvailable() {
			t.Fatalf("expected IsAIAssistAvailable=true for %s", mtModel)
		}
		if p.IsNextPromptAvailable() {
			t.Fatalf("expected IsNextPromptAvailable=false for translation-only model %s", mtModel)
		}
		st := p.buildAIAssistStatus(httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil))
		if !st.Available || st.NextPromptAvailable {
			t.Fatalf("status mismatch for %s: available=%v nextPromptAvailable=%v", mtModel, st.Available, st.NextPromptAvailable)
		}
	}

	// General chat models must remain available for Next-Prompt prediction.
	for _, chatModel := range []string{"deepseek-chat", "qwen3.8-flash", "hunyuan-turbo"} {
		m := chatModel
		if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
			EngineMode:    &modeOpenAI,
			CustomBaseURL: &baseURL,
			CustomModel:   &m,
			CustomAPIKey:  &key,
		}); err != nil {
			t.Fatalf("update chat prefs (%s): %v", chatModel, err)
		}
		if !p.IsNextPromptAvailable() {
			t.Fatalf("expected IsNextPromptAvailable=true for general chat model %s", chatModel)
		}
		st := p.buildAIAssistStatus(httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil))
		if !st.Available || !st.NextPromptAvailable {
			t.Fatalf("status mismatch for chat model %s: available=%v nextPromptAvailable=%v", chatModel, st.Available, st.NextPromptAvailable)
		}
	}
}

func TestSanitizeNextPromptSuggestion_RejectsGarbledAndPromptLeak(t *testing.T) {
	badCases := []struct {
		name       string
		raw        string
		wantReason string
	}{
		{name: "mojibake_with_fffd", raw: "已经结束 輼\uFFFDWà輼_澼聼蠺蠼込込聼込螠迠輠輠貼澼聼込螠Wà\uFFFD\uFFFD_请_请_Wà_Wà_Wà_Wà_Wà_Wà__F)@W.", wantReason: "replacement_char"},
		{name: "mojibake_no_fffd", raw: "已经结束 輼Wà輼_澼聼蠺蠼込込聼込螠迠輠輠貼澼聼込螠Wà_请_请_Wà_Wà_Wà_Wà_Wà_Wà__F)@W.", wantReason: "mojibake_latin1"},
		{name: "mojibake_adjacent_latin1", raw: "已经结束 輼Wà 澼ÝÞ 聼", wantReason: "mojibake_latin1"},
		{name: "invalid_utf8", raw: "run tests \xff\xfe now", wantReason: "replacement_char"},
		{name: "rare_plane_mojibake", raw: "🠠➠à𞠠𞠠⾠𞠶𸠤𸠾⾼ 聼澠荼 聼辻迮込_辯𻓾澼ÝÞ𸠤𸠤𸮠蠮☠", wantReason: "rare_plane_mojibake"},
		{name: "token_collapse", raw: "T@T@BT@@BT@@BT@@BT@@BT@_L.T@BT@@BT@@BT@@BT@", wantReason: "repeated_token_collapse"},
		{name: "prompt_leak_goals_colon", raw: "Confirmed recent user goals:", wantReason: "prompt_leak"},
		{name: "prompt_leak_goals_bare", raw: "Confirmed recent user goals", wantReason: "prompt_leak"},
		{name: "prompt_leak_trimmed", raw: "Earlier trimmed turns:", wantReason: "prompt_leak"},
		{name: "prompt_leak_constraints_colon", raw: "Hard constraints: output only one sentence", wantReason: "prompt_leak"},
		{name: "prompt_leak_tag", raw: "[TOOL_SUMMARY] run tests", wantReason: "prompt_leak"},
		{name: "control_char", raw: "run tests\x00now", wantReason: "control_or_pua"},
	}
	for _, tc := range badCases {
		got, reason := sanitizeNextPromptSuggestionWithReason(tc.raw, nextPromptChecklist{})
		if got != "" || reason != tc.wantReason {
			t.Errorf("%s: got=(%q, %q), want (\"\", %q)", tc.name, got, reason, tc.wantReason)
		}
	}

	goodCases := []string{
		"Apply the fix and run unit tests",
		"Check the diff in internal/proxy/next_prompt.go",
		"Verify the release build v1.3.8 (114)",
		"Vérifie les tests unitaires après déploiement",
		"Update the café page layout",
		"Try changing the port to 10000000",
		"テストを実行して確認して",
		"检查 1280×800 和 390×844 的布局",
		"确认 10÷2 和 20÷4 的结果",
		"检查 français 和 español 本地化翻译",
		"Last user request timed out, please check the logs",
		"Hard constraints on mobile layout should be relaxed",
	}
	for _, good := range goodCases {
		if got, reason := sanitizeNextPromptSuggestionWithReason(good, nextPromptChecklist{}); got != good {
			t.Errorf("good case %q rejected: got=%q reason=%q", good, got, reason)
		}
	}

	// Tabs inside valid suggestions should normalize to spaces rather than fail control-char checks.
	if got, reason := sanitizeNextPromptSuggestionWithReason("Run\tunit tests", nextPromptChecklist{}); got != "Run unit tests" || reason != "" {
		t.Errorf("tab normalization failed: got=%q reason=%q", got, reason)
	}
}

func TestResolveOrScheduleNextPrompt_TranslationOnlySkipLogAndNativeGuard(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	p := NewProxy(inspector.NewInspector(time.Second))

	enabled := true
	modeOpenAI := AIAssistEngineOpenAI
	baseURL := "http://127.0.0.1:9189/v1"
	mtModel := "hy-mt2-dev"
	key := "test-key-placeholder"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		NextPromptEnabled: &enabled,
		EngineMode:        &modeOpenAI,
		CustomBaseURL:     &baseURL,
		CustomModel:       &mtModel,
		CustomAPIKey:      &key,
	}); err != nil {
		t.Fatalf("update prefs: %v", err)
	}

	// 1. Without upstream (!canNative && !canPredict), streaming RUNNING frames and stale sessions
	// must NOT spam translation_only_model skip logs.
	cid := "33333333-3333-4333-8333-333333333333"
	runningDetails := TrajectoryDetails{
		CascadeID:  cid,
		Status:     "CASCADE_RUN_STATUS_RUNNING",
		TotalSteps: 2,
		AllMessages: []CascadeMessageItem{
			{ID: "u1", Role: "user", Text: "帮我查下日志"},
			{ID: "a1", Role: "agent", Text: "正在排查"},
		},
	}
	for _, chunk := range []string{"正在排查", "正在排查中...", "正在排查中，已定位到问题"} {
		runningDetails.AllMessages[1].Text = chunk
		p.ResolveOrScheduleNextPrompt(cid, &runningDetails, nil, true)
	}
	p.nextPrompt.mu.RLock()
	runningLogged := p.nextPrompt.lastSkipLog[cid]
	p.nextPrompt.mu.RUnlock()
	if runningLogged != "" {
		t.Fatalf("expected no skip log during RUNNING frames, got %q", runningLogged)
	}

	idleDetails := runningDetails
	idleDetails.Status = "CASCADE_RUN_STATUS_IDLE"
	staleStep := TrajectoryStep{}
	staleStep.Metadata.CompletedAt = time.Now().Add(-(nextPromptStaleCutoff + 10*time.Minute)).UTC().Format(time.RFC3339)
	staleRaw := &upstreamTrajectoryResp{}
	staleRaw.Trajectory.Steps = []TrajectoryStep{staleStep}
	p.ResolveOrScheduleNextPrompt(cid, &idleDetails, staleRaw, true)
	p.nextPrompt.mu.RLock()
	staleLogged := p.nextPrompt.lastSkipLog[cid]
	p.nextPrompt.mu.RUnlock()
	if staleLogged != "" {
		t.Fatalf("expected no translation_only_model log on stale session, got %q", staleLogged)
	}

	// Once idle and fresh, it logs once for the turn.
	p.ResolveOrScheduleNextPrompt(cid, &idleDetails, nil, true)
	wantSig := computeNextPromptTurnKey(&idleDetails) + ":translation_only_model"
	p.nextPrompt.mu.RLock()
	idleLogged := p.nextPrompt.lastSkipLog[cid]
	p.nextPrompt.mu.RUnlock()
	if idleLogged != wantSig {
		t.Fatalf("expected skip log signature %q, got %q", wantSig, idleLogged)
	}

	// 2. With upstream (canNative && !canPredict), native garbled output is filtered,
	// MT LLM is never called, and valid native suggestions (even with tabs) pass through.
	var nativeReply atomic.Value
	nativeReply.Store("已经结束 輼\uFFFDWà輼_Wà_Wà_Wà_Wà")
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exa.language_server_pb.LanguageServerService/GetSuggestedUserInput" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"suggestedUserInput": nativeReply.Load().(string),
				"stepIndex":          2,
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer up.Close()

	u, _ := url.Parse(up.URL)
	port, _ := strconv.Atoi(u.Port())
	p.mu.Lock()
	p.activePort = port
	p.activeScheme = "http"
	p.activeToken = "tok"
	p.mu.Unlock()

	var llmCalls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		llmCalls.Add(1)
		return "should not be called", nil
	}

	cidGarbled := "44444444-4444-4444-8444-444444444444"
	garbledDetails := idleDetails
	garbledDetails.CascadeID = cidGarbled
	garbledTurnKey := computeNextPromptTurnKey(&garbledDetails)
	p.ResolveOrScheduleNextPrompt(cidGarbled, &garbledDetails, nil, true)

	cached := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if entry, ok := p.nextPrompt.get(cidGarbled, garbledTurnKey); ok {
			if !entry.Abstained || entry.Suggestion != "" {
				t.Fatalf("expected abstained empty cache for garbled native suggestion, got %+v", entry)
			}
			cached = true
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !cached {
		t.Fatal("timed out waiting for abstained cache entry on garbled native suggestion")
	}
	if llmCalls.Load() != 0 {
		t.Fatalf("expected 0 MT model calls on native fallback, got %d", llmCalls.Load())
	}
	p.nextPrompt.mu.RLock()
	fallbackLogged := p.nextPrompt.lastSkipLog[cidGarbled]
	p.nextPrompt.mu.RUnlock()
	if fallbackLogged != garbledTurnKey+":translation_only_model" {
		t.Fatalf("expected native-fallback skip log %q, got %q", garbledTurnKey+":translation_only_model", fallbackLogged)
	}

	// Valid native suggestion containing a tab should normalize cleanly and surface as native.
	nativeReply.Store("运行\t完整单测")
	cidValid := "55555555-5555-4555-8555-555555555555"
	validDetails := idleDetails
	validDetails.CascadeID = cidValid
	p.ResolveOrScheduleNextPrompt(cidValid, &validDetails, nil, true)

	var sugs []string
	var src string
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		sugs, src = p.ResolveOrScheduleNextPrompt(cidValid, &validDetails, nil, false)
		if len(sugs) == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(sugs) != 1 || sugs[0] != "运行 完整单测" || src != SuggestionSourceNative {
		t.Fatalf("expected normalized native suggestion, got sugs=%v src=%q", sugs, src)
	}
}
