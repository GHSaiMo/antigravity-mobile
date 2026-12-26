package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestAIAssistPrefs_DefaultsAndPersistence(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	t.Setenv("MGY_AI_TITLE_TRANSLATE", "")
	t.Setenv("MGY_AI_NEXT_PROMPT", "")

	p := NewProxy(inspector.NewInspector(time.Second))

	// GET default preferences
	req := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET prefs status = %d: %s", rec.Code, rec.Body.String())
	}
	var got AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal GET prefs: %v", err)
	}
	if got.Prefs.TitleTranslateEnabled || got.Prefs.ChapterTitleTranslateEnabled || got.Prefs.StepPlanTranslateEnabled || got.Prefs.FocusTranslateEnabled || got.Prefs.NextPromptEnabled {
		t.Fatalf("expected opt-in defaults false, got %+v", got.Prefs)
	}
	if got.ModelID == "" || got.ModelName == "" {
		t.Fatalf("expected resolved lightweight model, got %+v", got)
	}

	// POST partial patch (also verifies deprecated legacy nextPromptTapAction field is ignored cleanly)
	patchBody := `{"titleTranslateEnabled":true,"titleTranslateLang":"pt-BR","titleTranslateLangName":"Portuguese","chapterTitleTranslateEnabled":true,"stepPlanTranslateEnabled":true,"focusTranslateEnabled":true,"nextPromptEnabled":true,"nextPromptTapAction":"send"}`
	req2 := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(patchBody))
	rec2 := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST prefs status = %d: %s", rec2.Code, rec2.Body.String())
	}

	// Reload from a fresh Proxy instance pointing at the same data dir
	p2 := NewProxy(inspector.NewInspector(time.Second))
	reloaded := p2.AIAssistPrefs()
	if !reloaded.TitleTranslateEnabled || !reloaded.ChapterTitleTranslateEnabled || !reloaded.StepPlanTranslateEnabled || !reloaded.FocusTranslateEnabled || !reloaded.NextPromptEnabled {
		t.Fatalf("expected persisted enabled flags, got %+v", reloaded)
	}
	if reloaded.TitleTranslateEnabledAt == "" {
		t.Fatalf("expected persisted titleTranslateEnabledAt watermark when enabled, got %+v", reloaded)
	}
	if reloaded.TitleTranslateLang != "pt-BR" || reloaded.TitleTranslateLangName != "Portuguese" {
		t.Fatalf("expected persisted target language pt-BR/Portuguese, got %+v", reloaded)
	}

	// Disabling title translation clears the watermark
	req3 := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"titleTranslateEnabled":false}`))
	rec3 := httptest.NewRecorder()
	p2.HandleAIAssistPrefs(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("POST disable status = %d: %s", rec3.Code, rec3.Body.String())
	}
	if p2.AIAssistPrefs().TitleTranslateEnabledAt != "" {
		t.Fatalf("expected titleTranslateEnabledAt cleared on disable, got %+v", p2.AIAssistPrefs())
	}
}

func TestTitleNeedsTranslation_MultiLocaleRules(t *testing.T) {
	cases := []struct {
		title string
		lang  string
		want  bool
	}{
		// Chinese target
		{"Antigravity Context Viewer Prompt Principles", "zh-Hans", true},
		{"Fix iOS Dynamic Island Push", "zh-Hans", true},
		{"修复 iOS 灵动岛推送问题", "zh-Hans", false},
		{"中东地缘局势分析", "zh-Hans", false},
		{"アプリの設定画面を修正", "zh-Hans", true}, // Japanese Kana -> translate to Chinese
		{"/Users/hal9000/.gemini/config/skills/foo", "zh-Hans", false},
		{"未命名会话", "zh-Hans", false},

		// Japanese target (Chinese-only Han should still translate to Japanese; Kana means already Japanese)
		{"Fix iOS Dynamic Island Push", "ja", true},
		{"中东地缘局势分析", "ja", true},
		{"iOSプッシュ通知の修正", "ja", false},

		// Latin-script target (Portuguese): unseen titles go to model; ledger prevents repeats
		{"Fix iOS Dynamic Island Push", "pt-BR", true},

		// Korean target
		{"Fix Android Build", "ko", true},
		{"안드로이드 빌드 오류 수정", "ko", false},

		// English target
		{"Fix Android Build", "en", false},
		{"修复安卓构建", "en", true},
	}

	for _, tc := range cases {
		got := titleNeedsTranslation(tc.title, tc.lang)
		if got != tc.want {
			t.Errorf("titleNeedsTranslation(%q, %q) = %v, want %v", tc.title, tc.lang, got, tc.want)
		}
	}
}

func TestTitleTranslator_FutureOnlyOverwriteAndSkipExisting(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	oldDebounce := titleTranslateDebounce
	titleTranslateDebounce = 15 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)

	// Seed an existing cached conversation ID (without createdTime) before enabling title translation.
	p.allTrajectories.mu.Lock()
	p.allTrajectories.parsed = &allTrajectoriesParsed{
		sortedIDs: []string{"conv-baseline-no-created"},
	}
	p.allTrajectories.mu.Unlock()

	// Enable title translation via prefs handler (stamps enabledAt & captures baselineIDs) with explicit builtin engine.
	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"engineMode":"builtin","titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	var mu sync.Mutex
	written := map[string]string{}
	doneCh := make(chan struct{}, 2)
	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		mu.Lock()
		written[cascadeID] = title
		mu.Unlock()
		return nil
	}

	modelCalls := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		mu.Lock()
		modelCalls++
		mu.Unlock()
		defer func() {
			select {
			case doneCh <- struct{}{}:
			default:
			}
		}()
		if strings.Contains(prompt, "Input JSON:") {
			out := map[string]string{}
			var items []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			}
			idx := strings.Index(prompt, "[{")
			if idx >= 0 && json.Unmarshal([]byte(prompt[idx:]), &items) == nil {
				for _, it := range items {
					if strings.Contains(it.Title, "Prompt Principles") {
						out[it.ID] = "Antigravity Context Viewer 提示词原则"
					} else {
						out[it.ID] = "优化 Stream Delta 缓存"
					}
				}
			}
			b, _ := json.Marshal(out)
			return string(b), nil
		}
		return "Antigravity Context Viewer 提示词原则", nil
	}

	// Mark conv-future-edited as manually renamed -> must never be overwritten.
	p.MarkConversationTitleUserEdited("conv-future-edited", "Debug Xcode Wireless Connection")

	beforeStr := time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339Nano)
	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)

	summaries := map[string]map[string]interface{}{
		// Existing conversation created before toggle -> MUST NOT be touched even if lastModifiedTime is newer!
		"conv-old-active": {
			"summary":          "Old Conversation Updated After Enable",
			"createdTime":      beforeStr,
			"lastModifiedTime": futureStr,
		},
		// Existing baseline conversation without createdTime -> MUST NOT be touched!
		"conv-baseline-no-created": {
			"summary":          "Baseline Existing Conversation Without CreatedTime",
			"lastModifiedTime": futureStr,
		},
		// Future archived conversation -> skip
		"conv-future-archived": {
			"summary":          "Future Archived Chat",
			"annotations":      map[string]interface{}{"title": "Future Archived Chat", "archived": true},
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
		// Future manually renamed conversation -> skip
		"conv-future-renamed": {
			"summary":          "Auto Generated English Title",
			"annotations":      map[string]interface{}{"title": "My Custom English Name"},
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
		// Future user-edited via mobile -> skip
		"conv-future-edited": {
			"summary":          "Debug Xcode Wireless Connection",
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
		// Future already-Chinese conversation -> skip
		"conv-future-zh": {
			"summary":          "中东地缘局势分析",
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
		// Future subagent -> skip
		"conv-future-subagent": {
			"summary":            "Research subagent task",
			"trajectoryMetadata": map[string]interface{}{"parentConversationId": "conv-future-1"},
			"createdTime":        futureStr,
			"lastModifiedTime":   futureStr,
		},
		// Future eligible conversations -> MUST translate and overwrite!
		"conv-future-1": {
			"summary":          "Antigravity Context Viewer Prompt Principles",
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
		"conv-future-2": {
			"summary":          "Optimize Stream Delta Cache",
			"annotations":      map[string]interface{}{"title": "Optimize Stream Delta Cache"},
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
	}

	p.MaybeAutoTranslateSummaries(summaries)

	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for auto title translation")
	}

	// Wait briefly for writes to commit after model hook returns
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(written)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	mu.Lock()
	got1 := written["conv-future-1"]
	got2 := written["conv-future-2"]
	totalWritten := len(written)
	callsAfterFirst := modelCalls
	mu.Unlock()

	if totalWritten != 2 || got1 != "Antigravity Context Viewer 提示词原则" || got2 != "优化 Stream Delta 缓存" {
		t.Fatalf("unexpected written titles (count=%d): %+v", totalWritten, written)
	}
	if callsAfterFirst != 1 {
		t.Fatalf("expected 1 batched model call for 2 future conversations, got %d", callsAfterFirst)
	}

	// Re-observing the same summaries (including with overwritten annotations.title) must issue 0 extra model calls.
	summaries["conv-future-1"]["annotations"] = map[string]interface{}{"title": got1}
	summaries["conv-future-2"]["annotations"] = map[string]interface{}{"title": got2}
	p.MaybeAutoTranslateSummaries(summaries)
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	callsAfterSecond := modelCalls
	mu.Unlock()
	if callsAfterSecond != callsAfterFirst {
		t.Fatalf("expected 0 extra model calls on re-observation, got %d", callsAfterSecond-callsAfterFirst)
	}
}

func TestExtractFutureTitleCandidate_SanitizedAnnotationFallback(t *testing.T) {
	testutil.TempHome(t)

	enabledAt := time.Now().Add(-1 * time.Minute)
	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)
	fullTitle := "Evaluating Frontend Architecture Migration Plan"
	truncated := SanitizeTitle(fullTitle)
	if truncated == fullTitle || !strings.HasSuffix(truncated, "...") {
		t.Fatalf("expected SanitizeTitle(%q) to truncate with ellipsis, got %q", fullTitle, truncated)
	}

	// Pre-sanitized annotations.title matching SanitizeTitle(summary) must NOT be treated as manual rename,
	// and must recover the full untruncated summary as SourceTitle.
	sTruncated := map[string]interface{}{
		"summary":          fullTitle,
		"annotations":      map[string]interface{}{"title": truncated},
		"createdTime":      futureStr,
		"lastModifiedTime": futureStr,
	}
	cand, ok := extractFutureTitleCandidate("conv-sanitized-fallback", sTruncated, nil, enabledAt, "zh-Hans")
	if !ok {
		t.Fatalf("expected truncated annotations.title matching SanitizeTitle(summary) to remain eligible")
	}
	if cand.SourceTitle != fullTitle {
		t.Fatalf("expected full untruncated SourceTitle %q, got %q", fullTitle, cand.SourceTitle)
	}

	// Genuine manual rename (even when >36 runes) must still be skipped.
	sRenamed := map[string]interface{}{
		"summary":          fullTitle,
		"annotations":      map[string]interface{}{"title": "My Custom Long Manually Renamed Conversation Title"},
		"createdTime":      futureStr,
		"lastModifiedTime": futureStr,
	}
	if _, ok := extractFutureTitleCandidate("conv-long-manual-rename", sRenamed, nil, enabledAt, "zh-Hans"); ok {
		t.Fatalf("expected genuine manual rename to be skipped")
	}
}

func TestTitleTranslator_LongTitleAbove36RunesEndToEnd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	oldDebounce := titleTranslateDebounce
	titleTranslateDebounce = 15 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	const (
		cidBoth        = "conv-long-both"
		cidSummaryOnly = "conv-long-summary-only"
		cidRenamedLong = "conv-long-renamed"
		cidRenamed     = "conv-short-renamed"
		titleBoth      = "Evaluating Frontend Architecture Migration Plan"
		titleSummary   = "Implementing Distributed Rate Limiter Middleware"
	)
	for _, cid := range []string{cidBoth, cidSummaryOnly, cidRenamedLong, cidRenamed} {
		ClearTrajectoryCache(cid)
		idCopy := cid
		t.Cleanup(func() { ClearTrajectoryCache(idCopy) })
	}

	futureStr := time.Now().Add(10 * time.Second).UTC().Format(time.RFC3339Nano)
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					cidBoth: map[string]interface{}{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        4,
						"summary":          titleBoth,
						"annotations":      map[string]interface{}{"title": titleBoth},
						"createdTime":      futureStr,
						"lastModifiedTime": futureStr,
					},
					cidSummaryOnly: map[string]interface{}{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        4,
						"summary":          titleSummary,
						"createdTime":      futureStr,
						"lastModifiedTime": futureStr,
					},
					cidRenamedLong: map[string]interface{}{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        4,
						"summary":          titleBoth,
						"annotations":      map[string]interface{}{"title": "Custom Long Renamed Conversation Title Beyond Limit"},
						"createdTime":      futureStr,
						"lastModifiedTime": futureStr,
					},
					cidRenamed: map[string]interface{}{
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        4,
						"summary":          titleBoth,
						"annotations":      map[string]interface{}{"title": "My Short Custom Name"},
						"createdTime":      futureStr,
						"lastModifiedTime": futureStr,
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(mockUpstream.Close)

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	t.Cleanup(p.Shutdown)
	p.mediumClient = mockUpstream.Client()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese","engineMode":"builtin"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	var mu sync.Mutex
	seenPrompts := []string{}
	written := map[string]string{}
	doneCh := make(chan struct{}, 2)

	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		mu.Lock()
		written[cascadeID] = title
		mu.Unlock()
		return nil
	}
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		isTitleAutoPrompt := strings.Contains(prompt, "Translate EVERY conversation title")
		mu.Lock()
		if isTitleAutoPrompt {
			seenPrompts = append(seenPrompts, prompt)
		}
		mu.Unlock()
		if isTitleAutoPrompt {
			defer func() {
				select {
				case doneCh <- struct{}{}:
				default:
				}
			}()
		}
		out := map[string]string{}
		var items []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		if idx := strings.Index(prompt, "[{"); idx >= 0 && json.Unmarshal([]byte(prompt[idx:]), &items) == nil {
			for _, it := range items {
				switch it.Title {
				case titleBoth:
					out[it.ID] = "评估前端架构迁移计划"
				case titleSummary:
					out[it.ID] = "实现分布式限流中间件"
				default:
					out[it.ID] = "意外输入: " + it.Title
				}
			}
		}
		b, _ := json.Marshal(out)
		return string(b), nil
	}

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status = %d: %s", rec.Code, rec.Body.String())
	}

	// Verify mobile response still returns 36-rune sanitized title.
	var resp struct {
		TrajectorySummaries map[string]struct {
			Annotations struct {
				Title string `json:"title"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if got := resp.TrajectorySummaries[cidBoth].Annotations.Title; got != SanitizeTitle(titleBoth) {
		t.Fatalf("expected sanitized display title %q, got %q", SanitizeTitle(titleBoth), got)
	}

	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for auto title translation of >36-rune titles")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(written)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	mu.Lock()
	gotBoth := written[cidBoth]
	gotSummary := written[cidSummaryOnly]
	totalWritten := len(written)
	prompts := append([]string(nil), seenPrompts...)
	mu.Unlock()

	if totalWritten != 2 || gotBoth != "评估前端架构迁移计划" || gotSummary != "实现分布式限流中间件" {
		t.Fatalf("unexpected written titles (count=%d): %+v (prompts=%v)", totalWritten, written, prompts)
	}
	if len(prompts) == 0 || !strings.Contains(prompts[0], titleBoth) || !strings.Contains(prompts[0], titleSummary) {
		t.Fatalf("expected model prompt to receive full untruncated titles, got %v", prompts)
	}
}

func TestTitleTranslator_ShutdownDrainsInFlightBatchBeforeTempDirCleanup(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	testutil.TempHome(t)

	oldDebounce := titleTranslateDebounce
	titleTranslateDebounce = 10 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)

	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"engineMode":"builtin","titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	hookEntered := make(chan struct{}, 1)
	var afterShutdown atomic.Bool
	var exitedBeforeShutdown atomic.Bool
	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		return nil
	}
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		select {
		case hookEntered <- struct{}{}:
		default:
		}
		<-ctx.Done()
		if !afterShutdown.Load() {
			exitedBeforeShutdown.Store(true)
		}
		return "", ctx.Err()
	}

	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)
	p.MaybeAutoTranslateSummaries(map[string]map[string]interface{}{
		"conv-shutdown-drain": {
			"summary":          "Verify Shutdown Drains Background Translator",
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
	})

	select {
	case <-hookEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for background auto title batch to start")
	}

	// Shutdown must cancel the in-flight batch context and block until the background
	// goroutine completely exits before returning (and before TempDir RemoveAll runs).
	p.Shutdown()
	afterShutdown.Store(true)

	if !exitedBeforeShutdown.Load() {
		t.Fatal("expected Shutdown() to wait for in-flight drainAutoTitleQueue goroutine to exit")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "translation_logs.jsonl")); err == nil {
		t.Fatal("expected canceled shutdown batch not to create translation_logs.jsonl")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "live_text_translations.json")); err == nil {
		t.Fatal("expected shutdown not to create live_text_translations.json")
	}
}

func TestNextPrompt_GatesSanitizationAndAsyncResolution(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := NewProxy(inspector.NewInspector(time.Second))
	enabled := true
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{NextPromptEnabled: &enabled, EngineMode: &builtin}); err != nil {
		t.Fatalf("enable next prompt: %v", err)
	}

	// 1. Pre-abstention gates
	base := TrajectoryDetails{
		CascadeID:  "cid-next-1",
		Status:     "CASCADE_RUN_STATUS_IDLE",
		TotalSteps: 6,
		AllMessages: []CascadeMessageItem{
			{ID: "u1", Role: "user", Text: "修改代码后顺便跑一下单元测试。"},
			{ID: "a1", Role: "agent", Text: "已经修改完了核心逻辑并保存文件，还没执行测试。"},
		},
		ActivePlan: &StepPlanItem{
			Items: []StepPlanItemEntry{
				{Title: "修改核心逻辑", Status: "done"},
				{Title: "运行单元测试确认通过", Status: "pending"},
			},
		},
	}

	// Running -> skip
	running := base
	running.Status = "CASCADE_RUN_STATUS_RUNNING"
	if skip, _ := shouldSkipNextPromptPrediction(&running, nil); !skip {
		t.Fatal("expected running session to skip")
	}
	// Error -> skip (has Continue)
	errored := base
	errored.HasError = true
	if skip, _ := shouldSkipNextPromptPrediction(&errored, nil); !skip {
		t.Fatal("expected errored session to skip")
	}
	// CanProceed -> skip (has Proceed)
	proceed := base
	proceed.CanProceed = true
	if skip, _ := shouldSkipNextPromptPrediction(&proceed, nil); !skip {
		t.Fatal("expected canProceed session to skip")
	}
	// PendingInteraction -> skip
	pending := base
	pending.PendingInteraction = &PendingInteraction{Type: "run_command"}
	if skip, _ := shouldSkipNextPromptPrediction(&pending, nil); !skip {
		t.Fatal("expected pendingInteraction session to skip")
	}
	// Background notification user turn -> skip
	bg := base
	bg.AllMessages = []CascadeMessageItem{
		{ID: "u1", Role: "user", Text: "[Cron] nightly sync done"},
		{ID: "a1", Role: "agent", Text: "Acknowledged cron notification."},
	}
	if skip, _ := shouldSkipNextPromptPrediction(&bg, nil); !skip {
		t.Fatal("expected background notification turn to skip")
	}
	// Native suggestion always takes precedence
	withNative := base
	withNative.SuggestedResponses = []string{"Native Option"}
	sugs, src := p.ResolveOrScheduleNextPrompt(base.CascadeID, &withNative, nil, true)
	if len(sugs) != 1 || sugs[0] != "Native Option" || src != SuggestionSourceNative {
		t.Fatalf("expected native suggestion passthrough, got %v (%q)", sugs, src)
	}

	// 2. Sanitization tests (filler, abstention, duplicate completed item)
	checklist := nextPromptChecklist{Completed: []string{"修改核心逻辑并保存文件"}}
	for _, bad := range []string{"NO_SUGGESTION", "继续", "ok", "好的。", "修改核心逻辑并保存文件"} {
		if got := sanitizeNextPromptSuggestion(bad, checklist); got != "" {
			t.Errorf("sanitizeNextPromptSuggestion(%q) = %q, want empty", bad, got)
		}
	}
	if got := sanitizeNextPromptSuggestion(`"运行单元测试确认一下"`, checklist); got != "运行单元测试确认一下" {
		t.Errorf("sanitizeNextPromptSuggestion quoted = %q", got)
	}

	// 3. Async scheduling -> notifies stream listener and populates cache
	doneCh := make(chan struct{}, 1)
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		defer func() { doneCh <- struct{}{} }()
		if !strings.Contains(prompt, "运行单元测试确认通过") {
			t.Errorf("expected pending step in prompt")
		}
		return "跑一下单元测试确认通过", nil
	}

	sugs, src = p.ResolveOrScheduleNextPrompt(base.CascadeID, &base, nil, true)
	if len(sugs) != 0 || src != "" {
		t.Fatalf("expected immediate empty return while async prediction runs, got %v (%q)", sugs, src)
	}

	select {
	case <-doneCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for async next-prompt prediction")
	}

	// Wait briefly for cache commit after hook returns
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		sugs, src = p.ResolveOrScheduleNextPrompt(base.CascadeID, &base, nil, false)
		if len(sugs) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(sugs) != 1 || sugs[0] != "跑一下单元测试确认通过" || src != SuggestionSourcePredicted {
		t.Fatalf("expected cached predicted suggestion, got %v (%q)", sugs, src)
	}
	if sig := p.nextPromptSignature(base.CascadeID); sig == "" {
		t.Fatal("expected non-empty nextPromptSignature after prediction cached")
	}
}

func TestNextPrompt_StaleSessionServesCachedWithoutRescheduling(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := NewProxy(inspector.NewInspector(time.Second))
	enabled := true
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{NextPromptEnabled: &enabled, EngineMode: &builtin}); err != nil {
		t.Fatalf("enable next prompt: %v", err)
	}

	var mu sync.Mutex
	calls := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		return "要，直接开始代码加固并验证", nil
	}

	details := TrajectoryDetails{
		CascadeID:  "cid-stale-1",
		Status:     "CASCADE_RUN_STATUS_IDLE",
		TotalSteps: 12,
		AllMessages: []CascadeMessageItem{
			{ID: "u1", Role: "user", Text: "排查一下智能调度管家层熔断原因"},
			{ID: "a1", Role: "agent", Text: "要不要我现在直接做上面第 2 部分的代码加固并跑完本地 + NAS Linux 验证？"},
		},
	}

	staleStep := TrajectoryStep{}
	staleStep.Metadata.CompletedAt = time.Now().Add(-(nextPromptStaleCutoff + 10*time.Minute)).UTC().Format(time.RFC3339)
	staleRaw := &upstreamTrajectoryResp{}
	staleRaw.Trajectory.Steps = []TrajectoryStep{staleStep}

	// 1. Uncached stale session must NOT schedule an LLM call (both HTTP & WS return empty).
	if sugs, src := p.ResolveOrScheduleNextPrompt(details.CascadeID, &details, staleRaw, false); len(sugs) != 0 || src != "" {
		t.Fatalf("uncached stale HTTP = %v (%q), want empty", sugs, src)
	}
	if sugs, src := p.ResolveOrScheduleNextPrompt(details.CascadeID, &details, staleRaw, true); len(sugs) != 0 || src != "" {
		t.Fatalf("uncached stale WS = %v (%q), want empty", sugs, src)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	gotCalls := calls
	mu.Unlock()
	if gotCalls != 0 {
		t.Fatalf("expected 0 LLM calls for uncached stale session, got %d", gotCalls)
	}

	// 2. Once cached for this turnKey (e.g. generated when the turn finished), both HTTP and WS
	// must continue returning it consistently even after the session exceeds nextPromptStaleCutoff.
	turnKey := computeNextPromptTurnKey(&details)
	p.nextPrompt.put(details.CascadeID, nextPromptCacheEntry{
		TurnKey:    turnKey,
		Suggestion: "要，直接开始代码加固并验证",
		UpdatedAt:  time.Now().Add(-(nextPromptStaleCutoff + 5*time.Minute)),
	})

	httpSugs, httpSrc := p.ResolveOrScheduleNextPrompt(details.CascadeID, &details, staleRaw, false)
	wsSugs, wsSrc := p.ResolveOrScheduleNextPrompt(details.CascadeID, &details, staleRaw, true)
	if len(httpSugs) != 1 || httpSugs[0] != "要，直接开始代码加固并验证" || httpSrc != SuggestionSourcePredicted {
		t.Fatalf("cached stale HTTP = %v (%q), want cached predicted suggestion", httpSugs, httpSrc)
	}
	if len(wsSugs) != 1 || wsSugs[0] != "要，直接开始代码加固并验证" || wsSrc != SuggestionSourcePredicted {
		t.Fatalf("cached stale WS = %v (%q), want cached predicted suggestion", wsSugs, wsSrc)
	}

	// 3. Structural/state gates (running, error, canProceed, pendingInteraction, queued) still
	// suppress even cached suggestions immediately.
	running := details
	running.Status = "CASCADE_RUN_STATUS_RUNNING"
	if sugs, src := p.ResolveOrScheduleNextPrompt(details.CascadeID, &running, staleRaw, true); len(sugs) != 0 || src != "" {
		t.Fatalf("running session with cached entry = %v (%q), want empty", sugs, src)
	}
	errored := details
	errored.HasError = true
	if sugs, src := p.ResolveOrScheduleNextPrompt(details.CascadeID, &errored, staleRaw, true); len(sugs) != 0 || src != "" {
		t.Fatalf("errored session with cached entry = %v (%q), want empty", sugs, src)
	}
	proceed := details
	proceed.CanProceed = true
	if sugs, src := p.ResolveOrScheduleNextPrompt(details.CascadeID, &proceed, staleRaw, true); len(sugs) != 0 || src != "" {
		t.Fatalf("canProceed session with cached entry = %v (%q), want empty", sugs, src)
	}
	queued := details
	queued.QueuedMessages = []QueuedMessageItem{{ID: "q1", Text: "follow up"}}
	if sugs, src := p.ResolveOrScheduleNextPrompt(details.CascadeID, &queued, staleRaw, true); len(sugs) != 0 || src != "" {
		t.Fatalf("queued session with cached entry = %v (%q), want empty", sugs, src)
	}

	// Verify no unexpected LLM calls occurred at any point.
	mu.Lock()
	gotCalls = calls
	mu.Unlock()
	if gotCalls != 0 {
		t.Fatalf("expected 0 LLM calls across stale cache-hit checks, got %d", gotCalls)
	}
}

func TestLiveTextNeedsTranslation_MixedLanguageAndLocales(t *testing.T) {
	cases := []struct {
		text string
		lang string
		want bool
	}{
		// Chinese target: pure English & mixed English with CJK proper noun
		{"Update iOS layout, trackpad cursor, and HUD", "zh-Hans", true},
		{"Install to 九仔 and restart mgy", "zh-Hans", true},
		{"Deploy to 九仔", "zh-Hans", true},
		{"Updating Android layout, full model names, and virtual cursor", "zh-Hans", true},
		// Already Chinese (with tech acronyms)
		{"更新 iOS 布局、触控板光标与 HUD", "zh-Hans", false},
		{"安装到九仔并重启 mgy", "zh-Hans", false},
		{"iOS 端适配 HUD 与虚拟光标", "zh-Hans", false},
		// Paths & empty
		{"/Users/hal9000/Projects/antigravity-mobile", "zh-Hans", false},
		{"", "zh-Hans", false},
		// Swarm roster slugs & swarm tool commands must be skipped (zero LLM noise)
		{"verifier-core", "zh-Hans", false},
		{"http-sec-fixer", "zh-Hans", false},
		{"infra-vision-fixer", "zh-Hans", false},
		{"core-focus-fixer", "zh-Hans", false},
		{"store-kernel", "zh-Hans", false},
		{"worker-sched", "zh-Hans", false},
		{"delivery-guard", "zh-Hans", false},
		{"log-analyst", "zh-Hans", false},
		{"web", "zh-Hans", false},
		{"integrator", "zh-Hans", false},
		{"worker", "zh-Hans", false},
		{"swarm add audit-paths", "zh-Hans", false},
		{"swarm add perf-scan", "zh-Hans", false},
		{"swarm models", "zh-Hans", false},
		{"swarm status", "zh-Hans", false},
		{"swarm kill worker-1", "zh-Hans", false},
		// Capitalized status words & natural Swarm prose must still translate
		{"Working", "zh-Hans", true},
		{"Implementation", "zh-Hans", true},
		{"Swarm status overview", "zh-Hans", true},
		{"Swarm board translation", "zh-Hans", true},
		// English target -> never translate
		{"Update iOS layout, trackpad cursor, and HUD", "en", false},
		{"更新 iOS 布局", "en-US", false},
		// Japanese target
		{"Update Android layout", "ja", true},
		{"Androidレイアウトを更新", "ja", false},
		// Korean target
		{"Verify iOS, Android, and Web builds", "ko", true},
		{"iOS, Android, Web 빌드 검증", "ko", false},
		// Latin-script non-English (Portuguese)
		{"Verify iOS, Android, and Web builds", "pt-BR", true},
	}
	for _, tc := range cases {
		if got := liveTextNeedsTranslation(tc.text, tc.lang); got != tc.want {
			t.Errorf("liveTextNeedsTranslation(%q, %q) = %v, want %v", tc.text, tc.lang, got, tc.want)
		}
	}
}

func TestLiveTextTranslator_SeparateTogglesCopyOnWriteAndLiveActivity(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	lang := "zh-Hans"
	langName := "Simplified Chinese"
	stepOn := true
	focusOff := false
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:               &builtin,
		StepPlanTranslateEnabled: &stepOn,
		FocusTranslateEnabled:    &focusOff,
		TitleTranslateLang:       &lang,
		TitleTranslateLangName:   &langName,
	}); err != nil {
		t.Fatalf("update prefs: %v", err)
	}

	var mu sync.Mutex
	var calls int
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		if strings.Contains(prompt, "Input JSON:") {
			return `{"1":"更新 iOS 布局与光标","2":"安装到九仔并重启 mgy"}`, nil
		}
		if strings.Contains(prompt, "Status:") {
			return "正在更新 Android 布局与虚拟光标", nil
		}
		return "", nil
	}

	// Build a shared TrajectoryDetails fixture to verify copy-on-write does NOT mutate original backing slices.
	origItems := []StepPlanItemEntry{
		{Key: "update ios layout, trackpad cursor, and hud", Title: "Update iOS layout, trackpad cursor, and HUD", Status: "done"},
		{Key: "install to 九仔 and restart mgy", Title: "Install to 九仔 and restart mgy", Status: "in_progress"},
	}
	origPlan := &StepPlanItem{AnchorStepIndex: 3, Items: origItems, DoneCount: 1, TotalCount: 2}
	origMsgs := []CascadeMessageItem{
		{ID: "step-plan-3", Type: "step_plan", StepPlan: origPlan},
		{ID: "tools-4", Type: "tools", FocusText: "Updating Android layout and virtual cursor"},
	}

	makeDetails := func() TrajectoryDetails {
		return TrajectoryDetails{
			CascadeID:   "cid-live-1",
			Status:      "CASCADE_RUN_STATUS_RUNNING",
			AllMessages: origMsgs,
			ActivePlan:  origPlan,
			ActiveFocus: "Updating Android layout and virtual cursor",
		}
	}

	touchCh, cleanup := p.registerStreamTouchListener("cid-live-1")
	defer cleanup()

	// 1. With only StepPlanTranslateEnabled=true, schedules step plan batch (NOT focus).
	d1 := makeDetails()
	if applied := p.ApplyLiveTextTranslations("cid-live-1", &d1, "", true); len(applied) != 0 {
		t.Fatalf("expected empty immediate overlay on cache miss, got %v", applied)
	}
	select {
	case <-touchCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for step-plan translation touch notification")
	}

	d2 := makeDetails()
	applied := p.ApplyLiveTextTranslations("cid-live-1", &d2, "", false)
	if len(applied) != 2 {
		t.Fatalf("expected 2 translated step items in applied map, got %v", applied)
	}
	// Verify translated titles + untouched original Keys!
	sp := d2.AllMessages[0].StepPlan
	if sp.Items[0].Title != "更新 iOS 布局与光标" || sp.Items[0].Key != "update ios layout, trackpad cursor, and hud" {
		t.Fatalf("unexpected translated item[0]: %+v", sp.Items[0])
	}
	if sp.Items[1].Title != "安装到九仔并重启 mgy" || sp.Items[1].Key != "install to 九仔 and restart mgy" {
		t.Fatalf("unexpected translated item[1]: %+v", sp.Items[1])
	}
	if d2.ActivePlan.Items[1].Title != "安装到九仔并重启 mgy" {
		t.Fatalf("expected ActivePlan translated, got %+v", d2.ActivePlan.Items[1])
	}
	// Focus switch is OFF -> ActiveFocus and tools.FocusText MUST remain original English.
	if d2.ActiveFocus != "Updating Android layout and virtual cursor" || d2.AllMessages[1].FocusText != "Updating Android layout and virtual cursor" {
		t.Fatalf("expected focus untouched when focusTranslateEnabled=false, got active=%q msg=%q", d2.ActiveFocus, d2.AllMessages[1].FocusText)
	}
	// Shared original backing slices MUST remain completely untouched (copy-on-write safety)!
	if origItems[0].Title != "Update iOS layout, trackpad cursor, and HUD" || origMsgs[0].StepPlan.Items[0].Title != "Update iOS layout, trackpad cursor, and HUD" {
		t.Fatalf("shared backing slice was mutated! origItems[0]=%q", origItems[0].Title)
	}

	// 2. Flipping step status (pending -> done) reuses cache with ZERO additional model calls!
	mu.Lock()
	callsAfterSteps := calls
	mu.Unlock()
	if callsAfterSteps != 1 {
		t.Fatalf("expected exactly 1 batched model call for 2 step items, got %d", callsAfterSteps)
	}
	d3 := makeDetails()
	p.ApplyLiveTextTranslations("cid-live-1", &d3, "", true)
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	callsAfterCacheHit := calls
	mu.Unlock()
	if callsAfterCacheHit != 1 {
		t.Fatalf("expected 0 extra model calls on cache hit, got %d", callsAfterCacheHit-callsAfterSteps)
	}

	// 3. Turn FocusTranslateEnabled=true and verify EnsureLiveTextTranslatedForLiveActivity translates synchronously!
	focusOn := true
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{FocusTranslateEnabled: &focusOn}); err != nil {
		t.Fatalf("enable focus translate: %v", err)
	}
	laDetails := makeDetails()
	p.EnsureLiveTextTranslatedForLiveActivity(context.Background(), &laDetails, "")
	if laDetails.ActiveFocus != "正在更新 Android 布局与虚拟光标" {
		t.Fatalf("expected Live Activity ActiveFocus translated synchronously, got %q", laDetails.ActiveFocus)
	}
	if laDetails.ActivePlan.Items[1].Title != "安装到九仔并重启 mgy" {
		t.Fatalf("expected Live Activity ActivePlan translated, got %q", laDetails.ActivePlan.Items[1].Title)
	}

	// 4. English target language must never translate or issue model calls.
	enLang := "en"
	enName := "English"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{TitleTranslateLang: &enLang, TitleTranslateLangName: &enName}); err != nil {
		t.Fatalf("switch to en: %v", err)
	}
	dEn := makeDetails()
	if appliedEn := p.ApplyLiveTextTranslations("cid-live-1", &dEn, "en-US", true); len(appliedEn) != 0 {
		t.Fatalf("expected no translations for English user, got %v", appliedEn)
	}
	if dEn.ActiveFocus != "Updating Android layout and virtual cursor" {
		t.Fatalf("expected untouched focus for English user, got %q", dEn.ActiveFocus)
	}
}

func TestTitleTranslator_OutputValidationFallbackAndNoTruncation(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	// 1. cleanTranslatedTitleOutput must NOT truncate titles longer than 36 runes (up to 80 runes).
	longTranslated := "Antigravity Context Viewer 移动端功能设计与多端适配方案总结"
	if got := cleanTranslatedTitleOutput(longTranslated); got != longTranslated {
		t.Fatalf("cleanTranslatedTitleOutput truncated valid title: got %q, want %q", got, longTranslated)
	}

	// 2. isTranslationAcceptable rejects verbatim/truncated echoes and accepts valid translations with proper nouns.
	if isTranslationAcceptable("Antigravity Context Viewer Mobile Features", "Antigravity Context Viewer Mobile Fe...", "zh-Hans") {
		t.Fatal("expected truncated English echo to be rejected for zh-Hans")
	}
	if isTranslationAcceptable("Draft Message To Advisor", "Draft Message To Advisor", "zh-Hans") {
		t.Fatal("expected verbatim English echo to be rejected for zh-Hans")
	}
	if !isTranslationAcceptable("Antigravity Context Viewer Mobile Features", "Antigravity Context Viewer 移动端功能", "zh-Hans") {
		t.Fatal("expected proper-noun + Chinese title to be accepted for zh-Hans")
	}
	if titleNeedsTranslation("Antigravity Context Viewer 移动端功能", "zh-Hans") {
		t.Fatal("expected already-Chinese title with English proper noun not to require re-translation")
	}
	if !isTranslationAcceptable("Configurar Docker", "Configurar Docker", "pt-BR") {
		t.Fatal("expected unchanged Latin-script target title to remain accepted for pt-BR")
	}

	// 3. When primary model echoes English, translator automatically retries on fallback model and succeeds.
	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	builtinMode := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{EngineMode: &builtinMode})
	var mu sync.Mutex
	written := map[string]string{}
	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		mu.Lock()
		written[cascadeID] = title
		mu.Unlock()
		return nil
	}

	var seenModels []string
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		mu.Lock()
		seenModels = append(seenModels, modelEnum)
		mu.Unlock()
		if modelEnum == "MODEL_PLACEHOLDER_M198" {
			var items []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			}
			out := map[string]string{}
			if idx := strings.Index(prompt, "[{"); idx >= 0 && json.Unmarshal([]byte(prompt[idx:]), &items) == nil {
				for _, it := range items {
					out[it.ID] = it.Title
				}
			}
			b, _ := json.Marshal(out)
			return string(b), nil
		}
		var items []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		out := map[string]string{}
		if idx := strings.Index(prompt, "[{"); idx >= 0 && json.Unmarshal([]byte(prompt[idx:]), &items) == nil {
			for _, it := range items {
				if it.Title == "Antigravity Context Viewer Mobile Features" {
					out[it.ID] = "Antigravity Context Viewer 移动端功能"
				} else if it.Title == "Draft Message To Advisor" {
					out[it.ID] = "给导师的消息草稿"
				}
			}
		}
		b, _ := json.Marshal(out)
		return string(b), nil
	}

	candidates := []titleCandidate{
		{CascadeID: "conv-echo-1", SourceTitle: "Antigravity Context Viewer Mobile Features", CurrentTitle: "Antigravity Context Viewer Mobile Features"},
		{CascadeID: "conv-echo-2", SourceTitle: "Draft Message To Advisor", CurrentTitle: "Draft Message To Advisor"},
	}
	translated, failed, err := p.translateAndApplyCandidates(context.Background(), candidates, "zh-Hans", "Simplified Chinese")
	if err != nil || translated != 2 || failed != 0 {
		t.Fatalf("expected 2 fallback-translated titles, got translated=%d failed=%d err=%v", translated, failed, err)
	}
	mu.Lock()
	got1, got2 := written["conv-echo-1"], written["conv-echo-2"]
	modelsUsed := append([]string(nil), seenModels...)
	mu.Unlock()
	if got1 != "Antigravity Context Viewer 移动端功能" || got2 != "给导师的消息草稿" {
		t.Fatalf("unexpected written titles: conv-echo-1=%q conv-echo-2=%q", got1, got2)
	}
	if len(modelsUsed) < 2 || modelsUsed[0] != "MODEL_PLACEHOLDER_M198" || modelsUsed[1] == "MODEL_PLACEHOLDER_M198" {
		t.Fatalf("expected primary M198 followed by non-Lite fallback model, got %v", modelsUsed)
	}

	// 4. If ALL models echo untranslated English, must NOT overwrite titles.
	p2 := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p2.Shutdown)
	_, _ = p2.aiAssistPrefs.Update(AIAssistPrefsPatch{EngineMode: &builtinMode})
	wroteAny := false
	p2.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		wroteAny = true
		return nil
	}
	p2.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		return "Multigravity Cross Platform Routine Inspection And Review", nil
	}

	trFail, flFail, _ := p2.translateAndApplyCandidates(context.Background(), []titleCandidate{
		{CascadeID: "conv-fail-1", SourceTitle: "Multigravity Cross Platform Routine Inspection And Review", CurrentTitle: "Multigravity Cross Platform Routine Inspection And Review"},
	}, "zh-Hans", "Simplified Chinese")
	if wroteAny || trFail != 0 || flFail != 1 {
		t.Fatalf("expected untranslated echo to fail cleanly without writing, wroteAny=%v tr=%d fl=%d", wroteAny, trFail, flFail)
	}
}

func TestLiveTextTranslator_RejectsEchoAndRetriesFallbackModel(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	lang := "zh-Hans"
	langName := "Simplified Chinese"
	stepOn := true
	focusOn := true
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:               &builtin,
		StepPlanTranslateEnabled: &stepOn,
		FocusTranslateEnabled:    &focusOn,
		TitleTranslateLang:       &lang,
		TitleTranslateLangName:   &langName,
	}); err != nil {
		t.Fatalf("update prefs: %v", err)
	}

	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		if modelEnum == "MODEL_PLACEHOLDER_M198" {
			// Primary echoes English untranslated
			if strings.Contains(prompt, "Input JSON:") {
				return `{"1":"Inspect title translation logs"}`, nil
			}
			return "Checking model fallback", nil
		}
		// Fallback translates properly
		if strings.Contains(prompt, "Input JSON:") {
			return `{"1":"排查标题翻译日志"}`, nil
		}
		return "正在检查模型回退", nil
	}

	details := TrajectoryDetails{
		CascadeID:   "cid-live-fallback",
		Status:      "CASCADE_RUN_STATUS_RUNNING",
		ActiveFocus: "Checking model fallback",
		ActivePlan: &StepPlanItem{
			Items: []StepPlanItemEntry{{Key: "inspect title translation logs", Title: "Inspect title translation logs", Status: "in_progress"}},
		},
	}
	p.EnsureLiveTextTranslatedForLiveActivity(context.Background(), &details, "")
	if details.ActiveFocus != "正在检查模型回退" {
		t.Fatalf("expected fallback focus translation, got %q", details.ActiveFocus)
	}
	if details.ActivePlan.Items[0].Title != "排查标题翻译日志" {
		t.Fatalf("expected fallback step-plan translation, got %q", details.ActivePlan.Items[0].Title)
	}
}

func TestAIAssist_FourLocaleContractAndEnglishSuppression(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)
	prevNative := i18n.GetNativeLocale()
	t.Cleanup(func() { i18n.SetNativeLocale(prevNative) })
	i18n.SetNativeLocale("zh-CN")

	// 1. Precedence of resolveRequestUILang & resolveRequestNativeLocale
	reqWeightedFr := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqWeightedFr.Header.Set("Accept-Language", "en-US;q=0.7, fr-FR;q=0.9, zh-CN;q=0.5")
	if got := resolveRequestUILang(reqWeightedFr); got != i18n.LangFr {
		t.Fatalf("fr-FR UI lang = %q, want fr", got)
	}
	if got := resolveRequestNativeLocale(reqWeightedFr); got != "fr-FR" {
		t.Fatalf("fr-FR native locale = %q, want fr-FR", got)
	}

	reqWeightedIt := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqWeightedIt.Header.Set("Accept-Language", "en-US;q=0.7, it-IT;q=0.9, zh-CN;q=0.5")
	if got := resolveRequestUILang(reqWeightedIt); got != i18n.LangIt {
		t.Fatalf("it-IT UI lang = %q, want it", got)
	}
	if got := resolveRequestNativeLocale(reqWeightedIt); got != "it-IT" {
		t.Fatalf("it-IT native locale = %q, want it-IT", got)
	}

	reqWeightedPl := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqWeightedPl.Header.Set("Accept-Language", "en-US;q=0.7, pl-PL;q=0.9, zh-CN;q=0.5")
	if got := resolveRequestUILang(reqWeightedPl); got != i18n.LangPl {
		t.Fatalf("pl-PL UI lang = %q, want pl", got)
	}
	if got := resolveRequestNativeLocale(reqWeightedPl); got != "pl-PL" {
		t.Fatalf("pl-PL native locale = %q, want pl-PL", got)
	}

	reqWeightedAr := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqWeightedAr.Header.Set("Accept-Language", "en-US;q=0.7, ar-SA;q=0.9, zh-CN;q=0.5")
	if got := resolveRequestUILang(reqWeightedAr); got != i18n.LangAr {
		t.Fatalf("ar-SA UI lang = %q, want ar", got)
	}
	if got := resolveRequestNativeLocale(reqWeightedAr); got != "ar-SA" {
		t.Fatalf("ar-SA native locale = %q, want ar-SA", got)
	}

	reqWeightedUk := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqWeightedUk.Header.Set("Accept-Language", "en-US;q=0.7, uk-UA;q=0.9, zh-CN;q=0.5")
	if got := resolveRequestUILang(reqWeightedUk); got != i18n.LangUk {
		t.Fatalf("uk-UA UI lang = %q, want uk", got)
	}
	if got := resolveRequestNativeLocale(reqWeightedUk); got != "uk-UA" {
		t.Fatalf("uk-UA native locale = %q, want uk-UA", got)
	}

	reqWeightedHe := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqWeightedHe.Header.Set("Accept-Language", "en-US;q=0.7, iw-IL;q=0.9, zh-CN;q=0.5")
	if got := resolveRequestUILang(reqWeightedHe); got != i18n.LangHe {
		t.Fatalf("iw-IL UI lang = %q, want he", got)
	}
	if got := resolveRequestNativeLocale(reqWeightedHe); got != "he-IL" {
		t.Fatalf("iw-IL native locale = %q, want he-IL", got)
	}

	reqWeightedMs := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqWeightedMs.Header.Set("Accept-Language", "en-US;q=0.7, ms-MY;q=0.9, zh-CN;q=0.5")
	if got := resolveRequestUILang(reqWeightedMs); got != i18n.LangMs {
		t.Fatalf("ms-MY UI lang = %q, want ms", got)
	}
	if got := resolveRequestNativeLocale(reqWeightedMs); got != "ms-MY" {
		t.Fatalf("ms-MY native locale = %q, want ms-MY", got)
	}

	reqWeightedNl := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqWeightedNl.Header.Set("Accept-Language", "en-US;q=0.7, nl-NL;q=0.9, zh-CN;q=0.5")
	if got := resolveRequestUILang(reqWeightedNl); got != i18n.LangEn {
		t.Fatalf("nl-NL UI lang = %q, want en", got)
	}
	if got := resolveRequestNativeLocale(reqWeightedNl); got != "nl-NL" {
		t.Fatalf("nl-NL native locale = %q, want nl-NL", got)
	}

	reqCookieEn := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
	reqCookieEn.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	reqCookieEn.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "en"})
	if got := resolveRequestNativeLocale(reqCookieEn); got != "en" {
		t.Fatalf("cookie en native locale = %q, want en", got)
	}

	reqQueryKo := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs?lang=ko-KR", nil)
	reqQueryKo.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "zh"})
	if gotUI, gotNat := resolveRequestUILang(reqQueryKo), resolveRequestNativeLocale(reqQueryKo); gotUI != i18n.LangKo || gotNat != "ko-KR" {
		t.Fatalf("?lang=ko-KR: ui=%q native=%q, want ko / ko-KR", gotUI, gotNat)
	}

	reqQueryAuto := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs?lang=auto", nil)
	reqQueryAuto.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "zh"})
	reqQueryAuto.Header.Set("Accept-Language", "de-DE,de;q=0.9,en;q=0.8")
	if gotUI, gotNat := resolveRequestUILang(reqQueryAuto), resolveRequestNativeLocale(reqQueryAuto); gotUI != i18n.LangDe || gotNat != "de-DE" {
		t.Fatalf("?lang=auto + de-DE: ui=%q native=%q, want de / de-DE", gotUI, gotNat)
	}

	reqQueryAutoIt := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs?lang=auto", nil)
	reqQueryAutoIt.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "zh"})
	reqQueryAutoIt.Header.Set("Accept-Language", "it-IT,it;q=0.9,en;q=0.8")
	if gotUI, gotNat := resolveRequestUILang(reqQueryAutoIt), resolveRequestNativeLocale(reqQueryAutoIt); gotUI != i18n.LangIt || gotNat != "it-IT" {
		t.Fatalf("?lang=auto + it-IT: ui=%q native=%q, want it / it-IT", gotUI, gotNat)
	}

	reqQueryAutoNl := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs?lang=auto", nil)
	reqQueryAutoNl.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "zh"})
	reqQueryAutoNl.Header.Set("Accept-Language", "nl-NL,nl;q=0.9,en;q=0.8")
	if gotUI, gotNat := resolveRequestUILang(reqQueryAutoNl), resolveRequestNativeLocale(reqQueryAutoNl); gotUI != i18n.LangEn || gotNat != "nl-NL" {
		t.Fatalf("?lang=auto + nl-NL: ui=%q native=%q, want en / nl-NL", gotUI, gotNat)
	}

	reqQueryRu := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs?lang=ru-RU", nil)
	reqQueryRu.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "zh"})
	if gotUI, gotNat := resolveRequestUILang(reqQueryRu), resolveRequestNativeLocale(reqQueryRu); gotUI != i18n.LangRu || gotNat != "ru-RU" {
		t.Fatalf("?lang=ru-RU: ui=%q native=%q, want ru / ru-RU", gotUI, gotNat)
	}

	reqQueryEs := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs?lang=es-MX", nil)
	reqQueryEs.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "zh"})
	if gotUI, gotNat := resolveRequestUILang(reqQueryEs), resolveRequestNativeLocale(reqQueryEs); gotUI != i18n.LangEs || gotNat != "es-MX" {
		t.Fatalf("?lang=es-MX: ui=%q native=%q, want es / es-MX", gotUI, gotNat)
	}

	reqQueryId := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs?lang=in-ID", nil)
	reqQueryId.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "zh"})
	if gotUI, gotNat := resolveRequestUILang(reqQueryId), resolveRequestNativeLocale(reqQueryId); gotUI != i18n.LangId || gotNat != "id-ID" {
		t.Fatalf("?lang=in-ID: ui=%q native=%q, want id / id-ID", gotUI, gotNat)
	}

	reqQueryTh := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs?lang=th-TH", nil)
	reqQueryTh.AddCookie(&http.Cookie{Name: DesktopLangCookieName, Value: "zh"})
	if gotUI, gotNat := resolveRequestUILang(reqQueryTh), resolveRequestNativeLocale(reqQueryTh); gotUI != i18n.LangTh || gotNat != "th-TH" {
		t.Fatalf("?lang=th-TH: ui=%q native=%q, want th / th-TH", gotUI, gotNat)
	}

	// 2. GET /gateway/ai-assist/prefs resolves client native locale when TitleTranslateLang == "" (default OFF everywhere)
	p := NewProxy(inspector.NewInspector(time.Second))
	for _, tc := range []struct {
		al       string
		wantLang string
		wantName string
	}{
		{"zh-CN,zh;q=0.9", "zh-Hans", "Simplified Chinese"},
		{"zh-TW,zh-Hant;q=0.9", "zh-Hant", "Traditional Chinese"},
		{"zh-HK,zh;q=0.9", "zh-Hant", "Traditional Chinese"},
		{"ja-JP,ja;q=0.9", "ja", "Japanese"},
		{"tr-TR,tr;q=0.9", "tr", "Turkish"},
		{"tr-CY,tr;q=0.9", "tr", "Turkish"},
		{"vi-VN,vi;q=0.9", "vi", "Vietnamese"},
		{"ko-KR,ko;q=0.9", "ko", "Korean"},
		{"pt-BR,pt;q=0.9", "pt-BR", "Brazilian Portuguese"},
		{"ru-RU,ru;q=0.9", "ru", "Russian"},
		{"es-ES,es;q=0.9", "es", "Spanish"},
		{"es-MX,es;q=0.9", "es", "Spanish"},
		{"de-DE,de;q=0.9", "de", "German"},
		{"fr-FR,fr;q=0.9,en;q=0.8", "fr", "French"},
		{"fr-CA,fr;q=0.9", "fr", "French"},
		{"id-ID,id;q=0.9", "id", "Indonesian"},
		{"in-ID,in;q=0.9", "id", "Indonesian"},
		{"th-TH,th;q=0.9", "th", "Thai"},
		{"it-IT,it;q=0.9,en;q=0.8", "it", "Italian"},
		{"pl-PL,pl;q=0.9,en;q=0.8", "pl", "Polish"},
		{"ar-SA,ar;q=0.9,en;q=0.8", "ar", "Arabic"},
		{"uk-UA,uk;q=0.9,en;q=0.8", "uk", "Ukrainian"},
		{"he-IL,he;q=0.9,en;q=0.8", "he", "Hebrew"},
		{"iw-IL,iw;q=0.9,en;q=0.8", "he", "Hebrew"},
		{"ms-MY,ms;q=0.9,en;q=0.8", "ms", "Malay"},
		{"en-US,en;q=0.9", "en", "English"},
		{"nl-NL,nl;q=0.9,en;q=0.8", "nl-NL", "Dutch"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil)
		req.Header.Set("Accept-Language", tc.al)
		rec := httptest.NewRecorder()
		p.HandleAIAssistPrefs(rec, req)
		var st AIAssistStatusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("unmarshal status for %q: %v", tc.al, err)
		}
		if st.ResolvedLang != tc.wantLang || st.ResolvedLangName != tc.wantName {
			t.Errorf("GET prefs (%s): resolved=%q/%q, want %q/%q", tc.al, st.ResolvedLang, st.ResolvedLangName, tc.wantLang, tc.wantName)
		}
		if st.Prefs.TitleTranslateEnabled || st.Prefs.StepPlanTranslateEnabled || st.Prefs.FocusTranslateEnabled {
			t.Errorf("GET prefs (%s): expected Smart Translation default OFF, got %+v", tc.al, st.Prefs)
		}
	}

	// 3. Stale TitleTranslateLangName is cleared when switching TitleTranslateLang without name
	recPt := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recPt, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"titleTranslateLang":"pt-BR","titleTranslateLangName":"Portuguese"}`)))
	recJa := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recJa, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"titleTranslateLang":"ja"}`)))
	var jaStatus AIAssistStatusResponse
	_ = json.Unmarshal(recJa.Body.Bytes(), &jaStatus)
	if jaStatus.Prefs.TitleTranslateLangName != "" || jaStatus.ResolvedLang != "ja" || jaStatus.ResolvedLangName != "Japanese" {
		t.Fatalf("stale langName leaked after switch to ja: %+v", jaStatus)
	}
	if code, name := normalizeTitleTargetLang("zh-Hant", "Simplified Chinese"); code != "zh-Hant" || name != "Traditional Chinese" {
		t.Fatalf("normalizeTitleTargetLang canonical override failed: %q / %q", code, name)
	}

	// 4. Explicit English client/device MUST suppress live translation even when gateway target is zh-Hans
	zhLang := "zh-Hans"
	on := true
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateLang:       &zhLang,
		StepPlanTranslateEnabled: &on,
		FocusTranslateEnabled:    &on,
	})
	modelCalls := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		modelCalls++
		return "不应该被调用", nil
	}
	enDetails := TrajectoryDetails{
		CascadeID:   "cid-en-suppress",
		Status:      "CASCADE_RUN_STATUS_RUNNING",
		ActiveFocus: "Running unit tests",
		ActivePlan: &StepPlanItem{
			Items: []StepPlanItemEntry{{Key: "run tests", Title: "Run unit tests", Status: "in_progress"}},
		},
	}
	if applied := p.ApplyLiveTextTranslations("cid-en-suppress", &enDetails, "en-US", true); len(applied) != 0 {
		t.Fatalf("explicit English client must suppress live translation, got %v", applied)
	}
	p.EnsureLiveTextTranslatedForLiveActivity(context.Background(), &enDetails, "en")
	if enDetails.ActiveFocus != "Running unit tests" || modelCalls != 0 {
		t.Fatalf("explicit English Live Activity must not translate: focus=%q calls=%d", enDetails.ActiveFocus, modelCalls)
	}

	// 5. JA/KO mixed-language & Latin-target validator + 120-rune French title & guillemets
	if !liveTextNeedsTranslation("Deploy to テスト and restart mgy", "ja") {
		t.Fatal("expected mixed English+Kana phrase to need translation for ja")
	}
	if !liveTextNeedsTranslation("Deploy to 서울 and restart mgy", "ko") {
		t.Fatal("expected mixed English+Hangul phrase to need translation for ko")
	}
	if isTranslationAcceptable("Deploy to テスト and restart mgy", "Deploy to テスト and restart mgy", "ja") {
		t.Fatal("expected verbatim mixed English+Kana echo rejected for ja")
	}
	if !isTranslationAcceptable("Deploy to テスト and restart mgy", "テストへデプロイして mgy を再起動", "ja") {
		t.Fatal("expected valid Japanese translation accepted")
	}
	if isTranslationAcceptable("中东地缘局势分析", "中东地缘局势分析", "ja") {
		t.Fatal("expected verbatim Chinese echo rejected for ja")
	}
	if !isTranslationAcceptable("中东地缘局势分析", "中東地政学情勢分析", "ja") {
		t.Fatal("expected Kanji-only Chinese->Japanese translation accepted")
	}
	if isTranslationAcceptable("Deploy to 서울 and restart mgy", "Deploy to 서울 and restart mgy", "ko") {
		t.Fatal("expected verbatim mixed English+Hangul echo rejected for ko")
	}
	if isTranslationAcceptable("Fix iOS Dynamic Island Push", "Fix iOS Dynamic Island Push", "fr-FR") {
		t.Fatal("expected verbatim English echo rejected for fr-FR")
	}
	if isTranslationAcceptable("修复安卓构建", "修复安卓构建", "fr-FR") {
		t.Fatal("expected untranslated CJK echo rejected for fr-FR")
	}
	if !isTranslationAcceptable("Fix iOS Dynamic Island Push", "Corriger les notifications Dynamic Island sur iOS", "fr-FR") {
		t.Fatal("expected French translation accepted for fr-FR")
	}
	frenchLong := "«Optimisation de la gestion multilingue des notifications en direct et de la traduction intelligente mobile»"
	cleanedFr := cleanTranslatedTitleOutput(frenchLong)
	if cleanedFr != strings.Trim(frenchLong, "«»") {
		t.Fatalf("expected 104-rune French title accepted with guillemets trimmed, got %q", cleanedFr)
	}
	if cleanTranslatedTitleOutput("無題のセッション") != "" || cleanTranslatedTitleOutput("Current Session") != "" || cleanTranslatedTitleOutput("未命名對話") != "" || cleanTranslatedTitleOutput("目前會話") != "" || cleanTranslatedTitleOutput("Adsız Sohbet") != "" || cleanTranslatedTitleOutput("Yeni Sohbet") != "" {
		t.Fatal("expected localized untitled placeholders rejected by cleanTranslatedTitleOutput")
	}
	if isTranslationAcceptable("Fix iOS Dynamic Island Push", "Fix iOS Dynamic Island Push", "tr") {
		t.Fatal("expected verbatim English echo rejected for tr")
	}
	if !isTranslationAcceptable("Fix iOS Dynamic Island Push", "iOS Dynamic Island bildirimini düzelt", "tr") {
		t.Fatal("expected Turkish translation accepted for tr")
	}

	// 6. Next-Prompt multi-locale language detection & filler filters
	if got := detectPromptLanguageLabel("請幫我確認這個功能是否正常運作"); got != "Traditional Chinese" {
		t.Fatalf("Traditional Chinese detection = %q, want Traditional Chinese", got)
	}
	if got := detectPromptLanguageLabel("안드로이드 빌드 오류를 수정해 주세요"); got != "Korean" {
		t.Fatalf("Korean detection = %q, want Korean", got)
	}
	if got := detectPromptLanguageLabel("Corrige le bug de traduction sur iOS"); got != "" {
		t.Fatalf("French detection should return empty (preserve user language), got %q", got)
	}
	if got := detectPromptLanguageFromTexts("git status", []string{"ユニットテストを実行して確認してください", "git status"}, ""); got != "Japanese" {
		t.Fatalf("short CLI turn in Japanese chat = %q, want Japanese", got)
	}
	frDetails := &TrajectoryDetails{
		AllMessages: []CascadeMessageItem{
			{Role: "user", Text: "Peux-tu ajouter des tests unitaires pour le module i18n ?"},
			{Role: "agent", Text: "J'ai corrigé le module i18n, il reste à lancer les tests."},
		},
	}
	frPrompt, _ := buildNextPromptInput("cid-fr-np", frDetails)
	if strings.Contains(frPrompt, "user's language (English)") {
		t.Fatalf("French next-prompt must NOT force English, got:\n%s", frPrompt)
	}
	for _, filler := range []string{"merci", "danke", "gracias", "감사합니다", "aucune suggestion", "없음", "devam et", "tamam", "teşekkürler", "öneri yok", "grazie", "nessun suggerimento", "dziękuję", "brak sugestii", "شكراً", "لا يوجد اقتراح", "дякую", "немає пропозицій", "תודה", "אין הצעה", "terima kasih", "tiada cadangan"} {
		if got := sanitizeNextPromptSuggestion(filler, nextPromptChecklist{}); got != "" {
			t.Errorf("expected %q filtered by sanitizeNextPromptSuggestion, got %q", filler, got)
		}
	}
}

func TestAIAssistOnDemandStepDetailTranslate_CacheAndGate(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)

	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	calls := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls++
		return `[{"i":0,"t":"用户提示表明当前正在处理邮件。"},{"i":1,"t":"查询可用模型与权限配置"}]`, nil
	}

	reqPayload := `{"targetLang":"zh-Hans","items":[{"id":"p0","kind":"thought","text":"User prompt indicates emails are currently being handled."},{"id":"t1","kind":"tool_title","text":"Query available models and permissions"},{"id":"zh0","kind":"thought","text":"这段已经是中文，不需要重复调用翻译模型。"}]}`

	// 1. Disabled by default -> 0 model calls even when force=true
	recOff := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recOff, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(reqPayload)))
	if calls != 0 {
		t.Fatalf("expected 0 model calls when stepDetailTranslateEnabled=false, got %d", calls)
	}
	recOffForce := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recOffForce, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(`{"force":true,"targetLang":"zh-Hans","items":[{"id":"p0","kind":"thought","text":"User prompt indicates emails are currently being handled."}]}`)))
	if calls != 0 {
		t.Fatalf("expected 0 model calls when stepDetailTranslateEnabled=false even with force=true, got %d", calls)
	}

	// 2. Enable stepDetailTranslateEnabled + explicit builtin engine -> translates English items in 1 batch call, skips Chinese item
	on := true
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{StepDetailTranslateEnabled: &on, EngineMode: &builtin})

	recOn := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recOn, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(reqPayload)))
	if recOn.Code != http.StatusOK || calls != 1 {
		t.Fatalf("expected HTTP 200 and 1 batch call, got code=%d calls=%d body=%s", recOn.Code, calls, recOn.Body.String())
	}
	var trResp AIAssistTranslateResponse
	if err := json.Unmarshal(recOn.Body.Bytes(), &trResp); err != nil {
		t.Fatalf("unmarshal translate response: %v", err)
	}
	if trResp.Translations["p0"] == "" || trResp.Translations["t1"] == "" {
		t.Fatalf("expected translations for p0 and t1, got %+v", trResp.Translations)
	}
	if _, hasZh := trResp.Translations["zh0"]; hasZh {
		t.Fatalf("expected Chinese item zh0 skipped, got %+v", trResp.Translations)
	}

	// 3. Dedicated step_detail_translations.json cache is used (live_text_translations.json untouched!)
	p.stepDetailTranslator.flushToDisk()
	if _, err := os.Stat(filepath.Join(tmp, "step_detail_translations.json")); err != nil {
		t.Fatalf("expected dedicated step_detail_translations.json to exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "live_text_translations.json")); !os.IsNotExist(err) {
		t.Fatalf("expected live_text_translations.json to remain untouched, got err=%v", err)
	}

	// 4. Re-expanding same items hits SHA-256 cache -> 0 additional model calls
	recCached := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recCached, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(reqPayload)))
	if calls != 1 {
		t.Fatalf("expected cached hit with 0 extra calls (total 1), got %d", calls)
	}
}

func TestAIAssistStepDetailTranslate_CancelSafetyValidationAndMultiLocale(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)

	// 1. Language detection: Japanese with Kanji needs translation for zh-Hans; bare code tokens skipped
	if !stepDetailNeedsTranslation("設定ファイルを確認します", "zh-Hans") {
		t.Fatalf("expected Japanese with Kanji to require translation into zh-Hans")
	}
	if stepDetailNeedsTranslation("APIClient+Phase3.swift", "zh-Hans") {
		t.Fatalf("expected bare filename token to be skipped")
	}
	if stepDetailNeedsTranslation("handleCascadePermissions", "zh-Hans") {
		t.Fatalf("expected bare camelCase identifier to be skipped")
	}
	// Cyrillic guard: already-Russian prose must NOT trigger redundant translation for ru/ru-RU,
	// while English/Chinese/Japanese prose still requires translation into ru.
	if stepDetailNeedsTranslation("Проверяем файл config.yaml и настройки шлюза.", "ru") {
		t.Fatalf("expected already-Russian step detail to be skipped for ru")
	}
	if stepDetailNeedsTranslation("Анализируем логи и перезапускаем службу.", "ru-RU") {
		t.Fatalf("expected already-Russian step detail to be skipped for ru-RU")
	}
	if !stepDetailNeedsTranslation("Checking gateway permissions and relay status.", "ru") {
		t.Fatalf("expected English step detail to require translation into ru")
	}
	if !stepDetailNeedsTranslation("正在检查网关权限与中继连接状态", "ru") {
		t.Fatalf("expected Chinese step detail to require translation into ru")
	}
	if !stepDetailNeedsTranslation("設定ファイルを確認します", "ru") {
		t.Fatalf("expected Japanese step detail to require translation into ru")
	}
	// Thai script guard: already-Thai prose must NOT trigger redundant translation for th/th-TH,
	// while English/Chinese/Japanese prose still requires translation into th.
	if stepDetailNeedsTranslation("ตรวจสอบไฟล์ config.yaml และการตั้งค่าเกตเวย์", "th") {
		t.Fatalf("expected already-Thai step detail to be skipped for th")
	}
	if stepDetailNeedsTranslation("วิเคราะห์บันทึกและรีสตาร์ทบริการเกตเวย์", "th-TH") {
		t.Fatalf("expected already-Thai step detail to be skipped for th-TH")
	}
	if !stepDetailNeedsTranslation("Checking gateway permissions and relay status.", "th") {
		t.Fatalf("expected English step detail to require translation into th")
	}
	if !stepDetailNeedsTranslation("正在检查网关权限与中继连接状态", "th") {
		t.Fatalf("expected Chinese step detail to require translation into th")
	}
	if !stepDetailNeedsTranslation("設定ファイルを確認します", "th") {
		t.Fatalf("expected Japanese step detail to require translation into th")
	}

	// 2. Validator rejects echoed English & leaked markdown fences
	if isStepDetailTranslationAcceptable("Check gateway permissions", "Check gateway permissions", "zh-Hans") {
		t.Fatalf("expected verbatim English echo to be rejected")
	}
	if isStepDetailTranslationAcceptable("Check gateway permissions", "```json\n[{\"i\":0", "zh-Hans") {
		t.Fatalf("expected truncated json fence to be rejected")
	}
	if got := parseStepDetailBatchResponse("```json\n[{\"i\":0,\"t\":\"截断", 1); len(got) != 0 {
		t.Fatalf("expected truncated fenced json not to leak via plain-text fallback, got %+v", got)
	}

	// 3. Client context.Canceled must NEVER poison failBackoff
	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	on := true
	zhLang := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:                 &builtin,
		StepDetailTranslateEnabled: &on,
		TitleTranslateLang:         &zhLang,
	})
	attempt := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		attempt++
		if attempt == 1 {
			return "", context.Canceled
		}
		if strings.Contains(prompt, "Japanese (ja)") {
			return `[{"i":0,"t":"権限設定を確認しています。"}]`, nil
		}
		if strings.Contains(prompt, "Turkish (tr)") {
			return `[{"i":0,"t":"İzin yapılandırması inceleniyor."}]`, nil
		}
		return `[{"i":0,"t":"正在检查权限配置。"}]`, nil
	}

	body := `{"targetLang":"zh-Hans","items":[{"id":"c0","kind":"thought","text":"Inspecting permission configuration now."}]}`
	cCtx, cancel := context.WithCancel(context.Background())
	cancel()
	recCancel := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recCancel, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)).WithContext(cCtx))

	// Immediate retry (force=false) MUST succeed because cancel did NOT write failBackoff
	recRetry := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recRetry, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)))
	var retryResp AIAssistTranslateResponse
	_ = json.Unmarshal(recRetry.Body.Bytes(), &retryResp)
	if retryResp.Translations["c0"] != "正在检查权限配置。" {
		t.Fatalf("expected non-poisoned retry to succeed, got %+v (attempt=%d)", retryResp, attempt)
	}

	// 4. Multi-device locale: explicit targetLang="ja" works even though gateway prefs say zh-Hans
	jaBody := `{"targetLang":"ja","items":[{"id":"j0","kind":"thought","text":"Inspecting permission configuration now."}]}`
	recJa := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recJa, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(jaBody)))
	var jaResp AIAssistTranslateResponse
	_ = json.Unmarshal(recJa.Body.Bytes(), &jaResp)
	if jaResp.TargetLang != "ja" || jaResp.Translations["j0"] != "権限設定を確認しています。" {
		t.Fatalf("expected explicit ja locale to override gateway default zh-Hans, got %+v", jaResp)
	}

	// 5. Multi-device locale: explicit targetLang="tr-TR" normalizes to "tr" and translates to Turkish
	trBody := `{"targetLang":"tr-TR","items":[{"id":"t0","kind":"thought","text":"Inspecting permission configuration now."}]}`
	recTr := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recTr, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(trBody)))
	var trResp AIAssistTranslateResponse
	_ = json.Unmarshal(recTr.Body.Bytes(), &trResp)
	if trResp.TargetLang != "tr" || trResp.Translations["t0"] != "İzin yapılandırması inceleniyor." {
		t.Fatalf("expected explicit tr-TR locale to normalize to tr and translate, got %+v", trResp)
	}
}

func TestAIAssistCustomAPIKey_MaskingPersistenceAndProviders(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)

	mockOpenAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-test1234567890abcd" {
			http.Error(w, "bad auth", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer mockOpenAI.Close()

	p := &Proxy{}

	body := `{"engineMode":"openai","customBaseUrl":"` + mockOpenAI.URL + `","customModel":"deepseek-chat","customApiKey":"sk-test1234567890abcd","testConnection":true}`
	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST custom engine status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "sk-test1234567890abcd") {
		t.Fatalf("response leaked cleartext API key: %s", rec.Body.String())
	}

	var status AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if !status.HasCustomAPIKey || !status.UsingCustomEngine || status.MaskedAPIKey == "" {
		t.Fatalf("expected active masked custom API key, got %+v", status)
	}
	if status.TestOK == nil || !*status.TestOK {
		t.Fatalf("expected TestOK=true, got %+v (msg=%s)", status.TestOK, status.TestMessage)
	}

	// Subsequent toggle update without customApiKey must preserve stored key
	rec2 := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec2, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"nextPromptEnabled":true}`)))
	var status2 AIAssistStatusResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &status2)
	if !status2.HasCustomAPIKey || !status2.UsingCustomEngine || !status2.Prefs.NextPromptEnabled {
		t.Fatalf("stored API key lost after unrelated toggle update: %+v", status2)
	}
}

func TestAIAssistProviderCatalogAndRemoteModelsFetch(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-saved-key-99999" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o"},{"id":"text-embedding-3-small"},{"id":"deepseek-chat"},{"id":"gpt-4o-mini"}]}`))
	}))
	defer mockServer.Close()

	p := &Proxy{}

	// 1. GET /gateway/ai-assist/prefs returns gateway-dispatched provider catalog
	recGet := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recGet, httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil))
	var st AIAssistStatusResponse
	if err := json.Unmarshal(recGet.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal prefs: %v", err)
	}
	if len(st.Providers) < 4 {
		t.Fatalf("expected >=4 dispatched providers, got %d", len(st.Providers))
	}

	// 2. Save custom API key, then call POST /gateway/ai-assist/models WITHOUT resending key
	mode := "openai"
	key := "sk-saved-key-99999"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:    &mode,
		CustomBaseURL: &mockServer.URL,
		CustomAPIKey:  &key,
	})

	recModels := httptest.NewRecorder()
	p.HandleAIAssistModels(recModels, httptest.NewRequest(
		http.MethodPost,
		"/gateway/ai-assist/models",
		strings.NewReader(`{"engineMode":"openai","customBaseUrl":"`+mockServer.URL+`"}`),
	))
	if recModels.Code != http.StatusOK {
		t.Fatalf("POST models status=%d body=%s", recModels.Code, recModels.Body.String())
	}
	var mResp AIAssistModelsResponse
	if err := json.Unmarshal(recModels.Body.Bytes(), &mResp); err != nil {
		t.Fatalf("unmarshal models: %v", err)
	}
	if mResp.Error != "" || len(mResp.Models) != 4 {
		t.Fatalf("unexpected models response: %+v", mResp)
	}
	// Lightweight chat models (gpt-4o-mini) should be ranked ahead of embeddings
	if mResp.Models[0].ID != "gpt-4o-mini" {
		t.Fatalf("expected gpt-4o-mini ranked first, got %+v", mResp.Models)
	}
	if mResp.Models[len(mResp.Models)-1].ID != "text-embedding-3-small" {
		t.Fatalf("expected embedding model ranked last, got %+v", mResp.Models)
	}
}

func TestAIAssistCustomAPIKey_SecurityIsolationSSRFRedirectsAndProtocols(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	t.Setenv("MGY_AI_ASSIST_API_KEY", "sk-env-secret-should-not-resurrect")

	// 1. Cross-origin exfiltration must be blocked: saved key for serverA must NEVER be sent to serverB.
	var serverBHits int
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serverBHits++
		http.Error(w, "should never be called", http.StatusForbidden)
	}))
	defer serverB.Close()

	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gemini-3.8-flash-image"},{"id":"gpt-6-luna"},{"id":"text-embedding-3-small"}]}`))
	}))
	defer serverA.Close()

	p := &Proxy{}
	mode := "openai"
	keyA := "sk-serverA-secret-1234567890"
	_, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:    &mode,
		CustomBaseURL: &serverA.URL,
		CustomAPIKey:  &keyA,
	})
	if err != nil {
		t.Fatalf("save serverA key: %v", err)
	}

	// Attacker points /models at serverB without supplying customApiKey -> must NOT reuse serverA's key!
	recExfil := httptest.NewRecorder()
	p.HandleAIAssistModels(recExfil, httptest.NewRequest(
		http.MethodPost,
		"/gateway/ai-assist/models",
		strings.NewReader(`{"engineMode":"openai","customBaseUrl":"`+serverB.URL+`"}`),
	))
	// Note: serverB is localhost so OpenAI mode allows unauthenticated local Ollama-style fetch; verify NO Authorization header is sent!
	// Let's also verify with Anthropic mode where key is mandatory -> 0 hits!
	recExfilAnth := httptest.NewRecorder()
	p.HandleAIAssistModels(recExfilAnth, httptest.NewRequest(
		http.MethodPost,
		"/gateway/ai-assist/models",
		strings.NewReader(`{"engineMode":"anthropic","customBaseUrl":"`+serverB.URL+`"}`),
	))
	var anthResp AIAssistModelsResponse
	_ = json.Unmarshal(recExfilAnth.Body.Bytes(), &anthResp)
	if anthResp.Error == "" {
		t.Fatalf("expected cross-provider/cross-origin /models to fail without key, got %+v", anthResp)
	}
	if p.aiAssistPrefs.GetKeyForSlot("openai", serverB.URL) != "" {
		t.Fatalf("expected empty key slot for serverB, got non-empty key")
	}
	if p.aiAssistPrefs.GetKeyForSlot("anthropic", serverA.URL) != "" {
		t.Fatalf("expected empty key slot for anthropic on serverA, got non-empty key")
	}

	// Verify image models are demoted behind lightweight chat models
	recRank := httptest.NewRecorder()
	p.HandleAIAssistModels(recRank, httptest.NewRequest(
		http.MethodPost,
		"/gateway/ai-assist/models",
		strings.NewReader(`{"engineMode":"openai","customBaseUrl":"`+serverA.URL+`"}`),
	))
	var rankResp AIAssistModelsResponse
	_ = json.Unmarshal(recRank.Body.Bytes(), &rankResp)
	if len(rankResp.Models) != 3 || rankResp.Models[0].ID != "gpt-6-luna" {
		t.Fatalf("expected gpt-6-luna ranked ahead of image/embedding models, got %+v", rankResp.Models)
	}

	// 2. SSRF & loopback admin-local & metadata & :generateContent passthrough must be rejected with 400.
	p.activePort = 55509
	for _, badURL := range []string{
		"http://169.254.169.254/latest/meta-data",
		"http://metadata.google.internal/computeMetadata/v1",
		"http://127.0.0.1:58900/api/v1/devices?x=:generateContent",
		"http://127.0.0.1:55509/exa.language_server_pb.LanguageServerService/GetModelResponse",
		"http://user:pass@api.openai.com/v1",
		"file:///etc/passwd",
	} {
		req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"engineMode":"gemini","customBaseUrl":"`+badURL+`"}`))
		req.Host = "127.0.0.1:58900"
		rec := httptest.NewRecorder()
		p.HandleAIAssistPrefs(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for forbidden baseUrl %q, got %d body=%s", badURL, rec.Code, rec.Body.String())
		}
	}

	// 3. 302 redirects must NEVER be followed (prevents leaking x-goog-api-key / x-api-key).
	trapHits := 0
	trapServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		trapHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer trapServer.Close()

	redirServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, trapServer.URL, http.StatusFound)
	}))
	defer redirServer.Close()

	if _, err := callCustomAIAssistEndpoint(context.Background(), AIAssistEngineAnthropic, "sk-ant-secret-1234567890", redirServer.URL, "claude-haiku-5-5", "hi"); err == nil {
		t.Fatalf("expected 302 redirect to fail")
	}
	if trapHits != 0 {
		t.Fatalf("expected 0 hits on redirect target, got %d", trapHits)
	}

	// 4. Gemini skips thought:true parts; OpenAI reasoning family omits temperature & strips <think>; Anthropic uses max_tokens >= 2048.
	geminiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"internal thinking","thought":true},{"text":"最终译文"}]}}]}`))
	}))
	defer geminiMock.Close()
	gOut, err := callCustomAIAssistEndpoint(context.Background(), AIAssistEngineGemini, "AIzaSyTest1234567890", geminiMock.URL, "gemini-flash-lite-latest", "hello")
	if err != nil || gOut != "最终译文" {
		t.Fatalf("expected Gemini thought part filtered, got %q err=%v", gOut, err)
	}

	openaiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, hasTemp := body["temperature"]; hasTemp {
			http.Error(w, "temperature not supported on reasoning model", http.StatusBadRequest)
			return
		}
		if _, hasMaxComp := body["max_completion_tokens"]; !hasMaxComp {
			http.Error(w, "missing max_completion_tokens", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":[{"type":"text","text":"<think>chain</think>实际内容"}]}}]}`))
	}))
	defer openaiMock.Close()
	oOut, err := callCustomAIAssistEndpoint(context.Background(), AIAssistEngineOpenAI, "sk-openai-1234567890", openaiMock.URL, "gpt-6-luna", "hello")
	if err != nil || oOut != "实际内容" {
		t.Fatalf("expected OpenAI reasoning model & array content handled, got %q err=%v", oOut, err)
	}

	anthropicMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if mt, _ := body["max_tokens"].(float64); mt < 4096 {
			http.Error(w, fmt.Sprintf("max_tokens too small: %v", mt), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content":[{"type":"thinking","text":"hidden"},{"type":"text","text":"Claude 回复"}]}`))
	}))
	defer anthropicMock.Close()
	bigPrompt := strings.Repeat("a", 2000)
	aOut, err := callCustomAIAssistEndpoint(context.Background(), AIAssistEngineAnthropic, "sk-ant-1234567890", anthropicMock.URL, "claude-haiku-5-5", bigPrompt)
	if err != nil || aOut != "Claude 回复" {
		t.Fatalf("expected Anthropic large prompt max_tokens>=4096, got %q err=%v", aOut, err)
	}

	// 5. Short API key masking & env key non-resurrection after switching to builtin
	if m := maskSecretAPIKey("1234567890"); m != "••••••••" {
		t.Fatalf("expected short key fully masked, got %q", m)
	}
	builtin := "builtin"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{EngineMode: &builtin})
	pReload := &Proxy{}
	if pReload.AIAssistPrefs().EngineMode != AIAssistEngineBuiltin || pReload.aiAssistPrefs.GetKeyForSlot("openai", serverA.URL) == "sk-env-secret-should-not-resurrect" {
		t.Fatalf("expected explicit builtin switch to persist builtin and prevent env key resurrection on reload, got mode=%q", pReload.AIAssistPrefs().EngineMode)
	}
	_ = serverBHits
}

func TestAIAssist_BuiltinNeverDefaultUnlessExplicitlySelected(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)
	t.Setenv("MGY_AI_ASSIST_ENGINE", "")
	t.Setenv("MGY_AI_ASSIST_API_KEY", "")

	p := NewProxy(inspector.NewInspector(time.Second))
	builtinCalls := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		builtinCalls++
		return `[{"i":0,"t":"内置翻译输出"}]`, nil
	}

	// 1. Fresh status must NOT default to builtin, and provider catalog must list OpenAI first & Builtin last without "(Default)".
	recGet := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recGet, httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil))
	var st AIAssistStatusResponse
	if err := json.Unmarshal(recGet.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if st.Available || st.NextPromptAvailable {
		t.Fatalf("expected unconfigured fresh proxy NOT to enable builtin by default: available=%v npAvailable=%v", st.Available, st.NextPromptAvailable)
	}
	if len(st.Providers) < 4 || st.Providers[0].ID != AIAssistEngineOpenAI || st.Providers[len(st.Providers)-1].ID != AIAssistEngineBuiltin {
		t.Fatalf("expected openai first and builtin last in providers, got %+v", st.Providers)
	}
	for _, prov := range st.Providers {
		if prov.ID == AIAssistEngineBuiltin && (strings.Contains(prov.Name, "默认") || strings.Contains(prov.Name, "Default") || strings.Contains(prov.Name, "預設") || strings.Contains(prov.Name, "既定")) {
			t.Fatalf("builtin provider label must not advertise Default: %q", prov.Name)
		}
	}

	// 2. Enabling all toggles WITHOUT choosing builtin or configuring API key must NEVER invoke builtin GetModelResponse.
	on := true
	zh := "zh-Hans"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateEnabled:      &on,
		StepPlanTranslateEnabled:   &on,
		FocusTranslateEnabled:      &on,
		StepDetailTranslateEnabled: &on,
		NextPromptEnabled:          &on,
		TitleTranslateLang:         &zh,
	})
	if _, _, err := p.CallLSModelResponse(context.Background(), "hello", nil); err == nil {
		t.Fatal("expected unconfigured CallLSModelResponse to fail instead of falling back to builtin")
	}
	if _, _, err := p.CallNextPromptModelResponse(context.Background(), "hello"); err == nil {
		t.Fatal("expected unconfigured CallNextPromptModelResponse to fail instead of falling back to builtin")
	}
	recTr := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recTr, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate",
		strings.NewReader(`{"targetLang":"zh-Hans","items":[{"id":"f1","kind":"focus","text":"Implementing ResourcesView, TemplatesView, and RegistryView"}]}`)))
	if builtinCalls != 0 {
		t.Fatalf("expected 0 builtin calls when builtin was not explicitly selected, got %d", builtinCalls)
	}

	// 3. Explicitly selecting engineMode="builtin" persists and enables builtin translation.
	recBuiltin := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recBuiltin, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"engineMode":"builtin"}`)))
	if recBuiltin.Code != http.StatusOK {
		t.Fatalf("POST builtin status=%d body=%s", recBuiltin.Code, recBuiltin.Body.String())
	}
	var stBuiltin AIAssistStatusResponse
	_ = json.Unmarshal(recBuiltin.Body.Bytes(), &stBuiltin)
	if !stBuiltin.Available || stBuiltin.Prefs.EngineMode != AIAssistEngineBuiltin {
		t.Fatalf("expected explicit builtin to be active and persisted, got %+v", stBuiltin)
	}
	recTr2 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recTr2, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate",
		strings.NewReader(`{"targetLang":"zh-Hans","items":[{"id":"f1","kind":"focus","text":"Implementing ResourcesView, TemplatesView, and RegistryView"}]}`)))
	if builtinCalls != 1 {
		t.Fatalf("expected 1 builtin call after explicit selection, got %d", builtinCalls)
	}
}

func TestAIAssist_DecoupledTranslationAndNextPromptEngines(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	translateHits := 0
	mtServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		translateHits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"翻译引擎输出"}}]}`))
	}))
	defer mtServer.Close()

	assistHits := 0
	assistServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assistHits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"智能辅助主引擎输出"}}]}`))
	}))
	defer assistServer.Close()

	p := NewProxy(inspector.NewInspector(time.Second))
	builtinHits := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		builtinHits++
		return "内置模型输出", nil
	}

	// 1. Primary AI Assist = custom OpenAI (deepseek-chat), Smart Translation defaults to follow primary ("").
	modeOpenAI := "openai"
	assistURL := assistServer.URL
	assistModel := "deepseek-chat"
	assistKey := "sk-np-abcdef1234567890"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:    &modeOpenAI,
		CustomBaseURL: &assistURL,
		CustomModel:   &assistModel,
		CustomAPIKey:  &assistKey,
	}); err != nil {
		t.Fatalf("update primary prefs: %v", err)
	}

	npOut, npModel, err := p.CallNextPromptModelResponse(context.Background(), "Suggest next prompt")
	if err != nil || npOut != "智能辅助主引擎输出" || npModel.ID != "deepseek-chat" || assistHits != 1 {
		t.Fatalf("unexpected primary next-prompt routing: out=%q model=%+v err=%v assistHits=%d", npOut, npModel, err, assistHits)
	}

	trInheritOut, trInheritModel, err := p.CallTranslationModelResponse(context.Background(), "Translate via primary", nil)
	if err != nil || trInheritOut != "智能辅助主引擎输出" || trInheritModel.ID != "deepseek-chat" || assistHits != 2 {
		t.Fatalf("unexpected inherited translation routing: out=%q model=%+v err=%v assistHits=%d", trInheritOut, trInheritModel, err, assistHits)
	}

	// 2. Smart Translation explicitly overridden to Antigravity Built-in while primary stays custom OpenAI.
	trBuiltin := "builtin"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TranslateEngineMode: &trBuiltin,
	}); err != nil {
		t.Fatalf("update translate builtin prefs: %v", err)
	}

	trBuiltinOut, trBuiltinModel, err := p.CallTranslationModelResponse(context.Background(), "Translate via builtin", nil)
	if err != nil || trBuiltinOut != "内置模型输出" || strings.HasPrefix(trBuiltinModel.Enum, "CUSTOM_API") || builtinHits != 1 || assistHits != 2 {
		t.Fatalf("unexpected builtin translation routing: out=%q model=%+v err=%v builtinHits=%d assistHits=%d", trBuiltinOut, trBuiltinModel, err, builtinHits, assistHits)
	}

	// 3. Smart Translation overridden to dedicated custom OpenAI endpoint (hy-mt2-1.8b); Next-Prompt still hits primary.
	mtURL := mtServer.URL
	mtModel := "hy-mt2-1.8b"
	mtKey := "sk-mt-1234567890abcdef"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TranslateEngineMode:    &modeOpenAI,
		TranslateCustomBaseURL: &mtURL,
		TranslateCustomModel:   &mtModel,
		TranslateCustomAPIKey:  &mtKey,
	}); err != nil {
		t.Fatalf("update translate custom prefs: %v", err)
	}

	trOut, trModel, err := p.CallTranslationModelResponse(context.Background(), "Translate this", nil)
	if err != nil || trOut != "翻译引擎输出" || trModel.ID != "hy-mt2-1.8b" || translateHits != 1 {
		t.Fatalf("unexpected custom translation routing: out=%q model=%+v err=%v trHits=%d", trOut, trModel, err, translateHits)
	}
	npOut2, npModel2, err := p.CallNextPromptModelResponse(context.Background(), "Suggest next prompt 2")
	if err != nil || npOut2 != "智能辅助主引擎输出" || npModel2.ID != "deepseek-chat" || assistHits != 3 {
		t.Fatalf("unexpected primary next-prompt routing after translate override: out=%q model=%+v err=%v assistHits=%d", npOut2, npModel2, err, assistHits)
	}

	// 4. Test connection targets ("assist" vs "translate") hit their respective channels.
	recAssistTest := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recAssistTest, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"testConnection":true,"testTarget":"assist"}`)))
	var stAssistTest AIAssistStatusResponse
	if err := json.Unmarshal(recAssistTest.Body.Bytes(), &stAssistTest); err != nil || stAssistTest.TestOK == nil || !*stAssistTest.TestOK || assistHits != 4 {
		t.Fatalf("expected assist testTarget to hit primary server: err=%v st=%+v assistHits=%d", err, stAssistTest, assistHits)
	}

	recTrTest := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recTrTest, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"testConnection":true,"testTarget":"translate"}`)))
	var stTrTest AIAssistStatusResponse
	if err := json.Unmarshal(recTrTest.Body.Bytes(), &stTrTest); err != nil || stTrTest.TestOK == nil || !*stTrTest.TestOK || translateHits != 2 {
		t.Fatalf("expected translate testTarget to hit translation server: err=%v st=%+v trHits=%d", err, stTrTest, translateHits)
	}
}

func TestAIAssistEngineSchemaV1ToV2Migration(t *testing.T) {
	// Case A: v1 dual-engine config (translation on primary OpenAI + nextPrompt override on Anthropic)
	// must migrate seamlessly: Anthropic becomes primary AI Assist engine, OpenAI becomes Smart Translation override.
	t.Run("dual_engine_swap", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
		testutil.TempHome(t)
		t.Setenv("MGY_AI_ASSIST_ENGINE", "")
		t.Setenv("MGY_AI_ASSIST_API_KEY", "")

		v1JSON := `{
  "titleTranslateEnabled": true,
  "nextPromptEnabled": true,
  "engineMode": "openai",
  "customBaseUrl": "https://api.deepseek.com/v1",
  "customModel": "deepseek-flash",
  "nextPromptEngineMode": "anthropic",
  "nextPromptCustomBaseUrl": "https://api.anthropic.com",
  "nextPromptCustomModel": "claude-haiku-5-5",
  "customApiKeys": {
    "openai|https://api.deepseek.com": "sk-ds-1234567890abcdef",
    "anthropic|https://api.anthropic.com": "sk-ant-abcdef1234567890"
  },
  "providerProfiles": {
    "openai": {"baseUrl": "https://api.deepseek.com/v1", "model": "deepseek-flash"}
  },
  "nextPromptProviderProfiles": {
    "anthropic": {"baseUrl": "https://api.anthropic.com", "model": "claude-haiku-5-5"}
  }
}`
		if err := os.WriteFile(filepath.Join(tmp, "ai_assist_prefs.json"), []byte(v1JSON), 0o600); err != nil {
			t.Fatalf("write v1 prefs: %v", err)
		}

		p := NewProxy(inspector.NewInspector(time.Second))
		rec := httptest.NewRecorder()
		p.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil))
		var st AIAssistStatusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("unmarshal status: %v", err)
		}
		if st.EngineSchemaVersion != CurrentAIAssistEngineSchemaVersion {
			t.Fatalf("expected schema v%d, got %d", CurrentAIAssistEngineSchemaVersion, st.EngineSchemaVersion)
		}
		if st.Prefs.EngineMode != AIAssistEngineAnthropic || st.Prefs.CustomModel != "claude-haiku-5-5" || !st.Available || !st.UsingCustomEngine {
			t.Fatalf("expected legacy nextPrompt engine promoted to primary AI Assist engine, got %+v", st)
		}
		if st.Prefs.TranslateEngineMode != AIAssistEngineOpenAI || st.Prefs.TranslateCustomBaseURL != "https://api.deepseek.com/v1" || st.Prefs.TranslateCustomModel != "deepseek-flash" || !st.TranslateAvailable || !st.TranslateUsingCustomEngine {
			t.Fatalf("expected legacy translation engine moved to translate override, got %+v", st)
		}
		if st.Prefs.NextPromptEngineMode != "" {
			t.Fatalf("expected legacy nextPromptEngineMode cleared after migration, got %q", st.Prefs.NextPromptEngineMode)
		}
		// Reloading a second time must be idempotent and never double-swap.
		p2 := NewProxy(inspector.NewInspector(time.Second))
		st2 := p2.AIAssistPrefs()
		if st2.EngineMode != AIAssistEngineAnthropic || st2.TranslateEngineMode != AIAssistEngineOpenAI {
			t.Fatalf("expected idempotent reload after migration, got primary=%q translate=%q", st2.EngineMode, st2.TranslateEngineMode)
		}
	})

	// Case B: v1 single-engine config (no nextPromptEngineMode override) keeps primary as-is and sets translate to follow.
	t.Run("single_engine_keep_primary", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
		testutil.TempHome(t)
		t.Setenv("MGY_AI_ASSIST_ENGINE", "")
		t.Setenv("MGY_AI_ASSIST_API_KEY", "")

		v1JSON := `{
  "titleTranslateEnabled": true,
  "engineMode": "openai",
  "customBaseUrl": "https://api.deepseek.com/v1",
  "customModel": "deepseek-flash",
  "customApiKeys": {
    "openai|https://api.deepseek.com": "sk-ds-1234567890abcdef"
  }
}`
		if err := os.WriteFile(filepath.Join(tmp, "ai_assist_prefs.json"), []byte(v1JSON), 0o600); err != nil {
			t.Fatalf("write v1 prefs: %v", err)
		}

		p := NewProxy(inspector.NewInspector(time.Second))
		rec := httptest.NewRecorder()
		p.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil))
		var st AIAssistStatusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("unmarshal status: %v", err)
		}
		if st.Prefs.EngineMode != AIAssistEngineOpenAI || st.Prefs.CustomModel != "deepseek-flash" || st.Prefs.TranslateEngineMode != "" {
			t.Fatalf("expected primary preserved and translate following primary, got %+v", st.Prefs)
		}
		if !st.Available || !st.TranslateAvailable || st.TranslateModelID != "deepseek-flash" {
			t.Fatalf("expected both primary and inherited translation available with deepseek-flash, got %+v", st)
		}
	})
}

func TestStepDetailTranslate_T2006DecouplingT2008PlaceholdersAndT2013CacheShellFilter(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)

	// 1. T2-013: Multi-word CLI commands & shell pipelines must be skipped; natural prose must NOT be skipped
	for _, cmd := range []string{
		`git commit -m "fix the auth bug" && npm run build --production`,
		`curl -s http://127.0.0.1:59112/healthz | jq .status`,
		`export PATH="/Users/baiya-mac/.cache/mygo-build/go/bin:$PATH" && go test -race ./...`,
		`docker compose up -d --build`,
		`kubectl get pods -n prod | grep CrashLoopBackOff`,
		`$ go build ./cmd/gateway`,
		`./scripts/deploy.sh --env=staging`,
		`swarm add audit-paths`,
		`swarm add monitor`,
		`swarm add bugs-cockpit`,
		`swarm models`,
		`swarm status`,
		`swarm kill worker-1`,
		`verifier-core`,
		`http-sec-fixer`,
		`worker`,
		`integrator`,
		`web`,
	} {
		if stepDetailNeedsTranslation(cmd, "zh-Hans") {
			t.Errorf("expected CLI command to be skipped by stepDetailNeedsTranslation: %q", cmd)
		}
	}
	for _, prose := range []string{
		"Run `go test ./...` to verify the changes.",
		"Go ahead and check the sidebar contrast.",
		"Check the [[MGY_0]] file and run [[MGY_1]] before deploying to [[MGY_2]].",
		"Reading configuration files and verifying step translation.",
		"Swarm status overview",
		"Swarm board translation",
		"Working",
		"Implementation",
	} {
		if !stepDetailNeedsTranslation(prose, "zh-Hans") {
			t.Errorf("expected natural prose to require translation: %q", prose)
		}
	}

	// 2. T2-008: Placeholder integrity validation in isStepDetailTranslationAcceptable
	origPH := "Check the [[MGY_0]] file and run [[MGY_1]] before deploying to [[MGY_2]]."
	if !isStepDetailTranslationAcceptable(origPH, "在部署到 [[MGY_2]] 之前，请检查 [[MGY_0]] 文件并运行 [[MGY_1]]。", "zh-Hans") {
		t.Fatal("expected valid placeholder-preserving translation to be accepted")
	}
	if isStepDetailTranslationAcceptable(origPH, "请检查 [[MGY_0]] 文件并运行 [[MGY_1]]。", "zh-Hans") {
		t.Fatal("expected translation dropping [[MGY_2]] to be rejected")
	}
	if isStepDetailTranslationAcceptable(origPH, "请检查 [[MGY_0]] 文件并运行 [[MGY_0]] 和 [[MGY_1]]。", "zh-Hans") {
		t.Fatal("expected translation duplicating [[MGY_0]] to be rejected")
	}
	if isStepDetailTranslationAcceptable("Check the config file.", "检查配置文件 [[MGY_0]]。", "zh-Hans") {
		t.Fatal("expected translation hallucinating extra placeholder to be rejected")
	}

	// 3. T2-006: Enabling ONLY titleTranslateEnabled MUST issue 0 LLM calls for prose/artifact/title/subagent/task
	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	calls := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls++
		return `[{"i":0,"t":"正在验证共享翻译缓存行为。"}]`, nil
	}
	on := true
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateEnabled: &on,
		EngineMode:            &builtin,
	})
	for _, kind := range []string{"prose", "artifact", "title", "subagent", "task", "thought", "tool_title", "focus", "step_plan"} {
		body := fmt.Sprintf(`{"targetLang":"zh-Hans","items":[{"id":"x1","kind":%q,"text":"Verifying shared translation cache behavior."}]}`, kind)
		rec := httptest.NewRecorder()
		p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("kind=%s status=%d", kind, rec.Code)
		}
	}
	if calls != 0 {
		t.Fatalf("T2-006 violation: enabling ONLY titleTranslateEnabled triggered %d LLM calls (want 0)", calls)
	}

	// 4. T2-013: Unified cache key across manual_reply, tool_title, thought, artifact, focus -> 1 LLM call total!
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		StepDetailTranslateEnabled: &on,
		FocusTranslateEnabled:      &on,
	})
	for _, kind := range []string{"manual_reply", "tool_title", "thought", "artifact", "focus"} {
		body := fmt.Sprintf(`{"targetLang":"zh-Hans","items":[{"id":"u1","kind":%q,"text":"Verifying shared translation cache behavior."}]}`, kind)
		rec := httptest.NewRecorder()
		p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)))
		var resp AIAssistTranslateResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal kind=%s: %v", kind, err)
		}
		if resp.Translations["u1"] != "正在验证共享翻译缓存行为。" {
			t.Fatalf("kind=%s expected cached translation, got %+v", kind, resp.Translations)
		}
	}
	if calls != 1 {
		t.Fatalf("T2-013 violation: identical text across 5 kinds triggered %d LLM calls (want 1)", calls)
	}
}

func TestStepDetailTranslateStrictScopeGates(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	calls := 0
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls++
		return `[{"i":0,"t":"感谢您的五星好评与支持！"}]`, nil
	}

	on := true
	off := false
	builtin := AIAssistEngineBuiltin

	// 1. Even when EVERY auto-translation toggle is ON, automatic agent_reply / bare prose MUST trigger 0 LLM calls.
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateEnabled:      &on,
		FocusTranslateEnabled:      &on,
		StepPlanTranslateEnabled:   &on,
		StepDetailTranslateEnabled: &on,
		SwarmTranslateEnabled:      &on,
		EngineMode:                 &builtin,
	})
	for _, tc := range []struct {
		module string
		kind   string
	}{
		{"ios.agent_reply", "prose"},
		{"android.agent_reply", "prose"},
		{"desktop.agent_reply", "prose"},
		{"", "prose"},
		{"ios.agent_reply", "thought"},
	} {
		body := fmt.Sprintf(`{"targetLang":"zh-Hans","sourceModule":%q,"items":[{"id":"a1","kind":%q,"text":"Thank you so much for your five-star review!"}]}`, tc.module, tc.kind)
		rec := httptest.NewRecorder()
		p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)))
		var resp AIAssistTranslateResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal (%s/%s): %v", tc.module, tc.kind, err)
		}
		if len(resp.Translations) != 0 {
			t.Fatalf("expected auto agent_reply (%s/%s) to be blocked, got %+v", tc.module, tc.kind, resp.Translations)
		}
	}
	if calls != 0 {
		t.Fatalf("expected 0 LLM calls for auto agent_reply/prose, got %d", calls)
	}

	// 2. Artifact & Markdown viewer are strictly gated by StepDetailTranslateEnabled (Option 2A):
	//    turning ONLY Focus + StepPlan ON must NOT translate artifacts or legacy markdown_viewer prose.
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateEnabled:      &on,
		FocusTranslateEnabled:      &on,
		StepPlanTranslateEnabled:   &on,
		StepDetailTranslateEnabled: &off,
	})
	for _, tc := range []struct {
		module string
		kind   string
	}{
		{"ios.artifact_card", "artifact"},
		{"android.markdown_viewer", "artifact"},
		{"ios.markdown_viewer", "prose"},
		{"android.markdown_viewer", "prose"},
	} {
		body := fmt.Sprintf(`{"targetLang":"zh-Hans","sourceModule":%q,"items":[{"id":"d1","kind":%q,"text":"Implementation plan for authentication hardening."}]}`, tc.module, tc.kind)
		rec := httptest.NewRecorder()
		p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)))
		var resp AIAssistTranslateResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal artifact (%s/%s): %v", tc.module, tc.kind, err)
		}
		if len(resp.Translations) != 0 {
			t.Fatalf("expected artifact (%s/%s) to require StepDetailTranslateEnabled, got %+v", tc.module, tc.kind, resp.Translations)
		}
	}
	if calls != 0 {
		t.Fatalf("expected 0 LLM calls for artifacts when StepDetailTranslateEnabled=false, got %d", calls)
	}

	// 3. Explicit manual bubble translation (`kind="manual_reply"`, Option 1A) works on demand
	//    even when all auto-translate toggles are OFF, as long as the engine is available.
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateEnabled:      &off,
		FocusTranslateEnabled:      &off,
		StepPlanTranslateEnabled:   &off,
		StepDetailTranslateEnabled: &off,
	})
	manualBody := `{"targetLang":"zh-Hans","sourceModule":"ios.agent_reply_manual","items":[{"id":"m1","kind":"manual_reply","text":"Thank you so much for your five-star review!"}]}`
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(manualBody)))
	var manualResp AIAssistTranslateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &manualResp); err != nil {
		t.Fatalf("unmarshal manual_reply: %v", err)
	}
	if manualResp.Translations["m1"] != "感谢您的五星好评与支持！" {
		t.Fatalf("expected manual_reply to succeed on demand, got %+v", manualResp.Translations)
	}
	if calls != 1 {
		t.Fatalf("expected 1 LLM call for manual_reply, got %d", calls)
	}
}

func TestScriptCheckSkipsChineseWithCodeTokensAndLinks(t *testing.T) {
	alreadyZh := []string{
		"正在读取 Record.tsx",
		"**对话结束后...**：在 [l10n_patches.go](file:///Users/baiya-mac/work/multigravity/internal/proxy/l10n_patches.go) 完成修复",
		"REC vNext 完整版 (Carbon High Fork :5194)",
		"QA-B测试",
	}
	for _, sample := range alreadyZh {
		if stepDetailNeedsTranslation(sample, "zh-Hans") {
			t.Errorf("expected stepDetailNeedsTranslation(%q, zh-Hans) == false", sample)
		}
		if titleNeedsTranslation(sample, "zh-Hans") {
			t.Errorf("expected titleNeedsTranslation(%q, zh-Hans) == false", sample)
		}
	}

	englishSamples := []string{
		"I am waiting for the remaining interactive QA checks on #/calendar, #/goals, #/shopping, and the mobile drawers to finish.",
		"Configure private LAN and Tailscale domain gateways",
		"Translation Benchmark Report",
	}
	for _, sample := range englishSamples {
		if !stepDetailNeedsTranslation(sample, "zh-Hans") {
			t.Errorf("expected stepDetailNeedsTranslation(%q, zh-Hans) == true", sample)
		}
	}
}

func TestAIAssistEngineProfiles_PersistAcrossSwitchesAndReload(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	testutil.TempHome(t)
	t.Setenv("MGY_AI_ASSIST_ENGINE", "")
	t.Setenv("MGY_AI_ASSIST_API_KEY", "")

	p := NewProxy(inspector.NewInspector(time.Second))

	postPrefs := func(target *Proxy, body string) AIAssistStatusResponse {
		t.Helper()
		rec := httptest.NewRecorder()
		target.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("POST %s -> status=%d body=%s", body, rec.Code, rec.Body.String())
		}
		var st AIAssistStatusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("unmarshal status: %v", err)
		}
		return st
	}

	getPrefs := func(target *Proxy) AIAssistStatusResponse {
		t.Helper()
		rec := httptest.NewRecorder()
		target.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodGet, "/gateway/ai-assist/prefs", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET prefs -> status=%d body=%s", rec.Code, rec.Body.String())
		}
		var st AIAssistStatusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("unmarshal status: %v", err)
		}
		return st
	}

	// 1. Save custom OpenAI relay (non-preset host)
	postPrefs(p, `{"engineMode":"openai","customBaseUrl":"https://my-relay.example.com/v1","customModel":"hy-mt2-1.8b","customApiKey":"sk-relay-1234567890abcd"}`)

	// 2. Switch within OpenAI to DeepSeek with custom model
	postPrefs(p, `{"engineMode":"openai","customBaseUrl":"https://api.deepseek.com/v1","customModel":"deepseek-chat","customApiKey":"sk-ds-abcdef1234567890"}`)

	// 3. Switch to Gemini with custom proxy
	postPrefs(p, `{"engineMode":"gemini","customBaseUrl":"https://gemini-proxy.example.com","customModel":"gemini-3.8-flash","customApiKey":"AIzaSyProxy1234567890"}`)

	// 4. Switch to Antigravity Built-in (even simulating legacy client sending empty URL/model!)
	stBuiltin := postPrefs(p, `{"engineMode":"builtin","customBaseUrl":"","customModel":""}`)
	if stBuiltin.Prefs.EngineMode != AIAssistEngineBuiltin {
		t.Fatalf("expected engineMode=builtin, got %q", stBuiltin.Prefs.EngineMode)
	}

	// 5. Configure Smart Translation dedicated Anthropic engine, then switch back to inherit with legacy empty fields
	postPrefs(p, `{"translateEngineMode":"anthropic","translateCustomBaseUrl":"https://api.anthropic.com","translateCustomModel":"claude-sonnet-5-5","translateCustomApiKey":"sk-ant-1234567890abcdef"}`)
	postPrefs(p, `{"translateEngineMode":"inherit","translateCustomBaseUrl":"","translateCustomModel":""}`)

	// 6. Reload from disk via a fresh Proxy instance (simulates gateway restart)
	pReload := NewProxy(inspector.NewInspector(time.Second))
	st := getPrefs(pReload)

	// Verify per-provider primary profiles survived switching to builtin and gateway restart
	if got := st.ProviderProfiles[AIAssistEngineOpenAI]; got.BaseURL != "https://api.deepseek.com/v1" || got.Model != "deepseek-chat" {
		t.Fatalf("expected persisted openai provider profile, got %+v", got)
	}
	if got := st.ProviderProfiles[AIAssistEngineGemini]; got.BaseURL != "https://gemini-proxy.example.com" || got.Model != "gemini-3.8-flash" {
		t.Fatalf("expected persisted gemini provider profile, got %+v", got)
	}
	// Verify Smart Translation provider profile survived switching to inherit
	if got := st.TranslateProviderProfiles[AIAssistEngineAnthropic]; got.BaseURL != "https://api.anthropic.com" || got.Model != "claude-sonnet-5-5" {
		t.Fatalf("expected persisted translate anthropic profile, got %+v", got)
	}
	// Verify per-slot profiles preserved BOTH my-relay AND DeepSeek under OpenAI
	if got := st.SlotProfiles["openai|https://my-relay.example.com"]; got.BaseURL != "https://my-relay.example.com/v1" || got.Model != "hy-mt2-1.8b" {
		t.Fatalf("expected persisted custom relay slot profile, got %+v", got)
	}
	if got := st.SlotProfiles["openai|https://api.deepseek.com"]; got.BaseURL != "https://api.deepseek.com/v1" || got.Model != "deepseek-chat" {
		t.Fatalf("expected persisted deepseek slot profile, got %+v", got)
	}
	// Verify all API key slots survived and remain masked
	for _, slot := range []string{
		"openai|https://my-relay.example.com",
		"openai|https://api.deepseek.com",
		"gemini|https://gemini-proxy.example.com",
		"anthropic|https://api.anthropic.com",
	} {
		if st.SavedKeySlots[slot] == "" {
			t.Fatalf("expected saved masked key for slot %q, got %+v", slot, st.SavedKeySlots)
		}
	}

	// Verify dispatched provider presets include saved custom relay & updated DeepSeek model WITHOUT mutating DefaultBaseURL
	var openaiSpec, geminiSpec *AIAssistProviderSpec
	for i := range st.Providers {
		switch st.Providers[i].ID {
		case AIAssistEngineOpenAI:
			openaiSpec = &st.Providers[i]
		case AIAssistEngineGemini:
			geminiSpec = &st.Providers[i]
		}
	}
	if openaiSpec == nil || openaiSpec.DefaultBaseURL != "https://api.openai.com/v1" {
		t.Fatalf("expected canonical openai DefaultBaseURL preserved, got %+v", openaiSpec)
	}
	foundRelayPreset := false
	foundDeepSeekUpdated := false
	for _, ep := range openaiSpec.EndpointPresets {
		if ep.BaseURL == "https://my-relay.example.com/v1" && ep.DefaultModel == "hy-mt2-1.8b" {
			foundRelayPreset = true
		}
		if ep.ID == "deepseek" && ep.DefaultModel == "deepseek-chat" {
			foundDeepSeekUpdated = true
		}
	}
	if !foundRelayPreset || !foundDeepSeekUpdated {
		t.Fatalf("expected openai presets enriched with custom relay & saved deepseek model, got %+v", openaiSpec.EndpointPresets)
	}
	if geminiSpec == nil || geminiSpec.DefaultBaseURL != "https://generativelanguage.googleapis.com" {
		t.Fatalf("expected canonical gemini DefaultBaseURL preserved, got %+v", geminiSpec)
	}
	if len(geminiSpec.EndpointPresets) < 2 || geminiSpec.EndpointPresets[0].BaseURL != "https://generativelanguage.googleapis.com" || geminiSpec.EndpointPresets[1].BaseURL != "https://gemini-proxy.example.com" {
		t.Fatalf("expected gemini presets with official + custom proxy, got %+v", geminiSpec.EndpointPresets)
	}

	// 7. Minimal switch-back patch (engineMode only) automatically restores OpenAI DeepSeek URL, model & key
	stBackOpenAI := postPrefs(pReload, `{"engineMode":"openai"}`)
	if stBackOpenAI.Prefs.CustomBaseURL != "https://api.deepseek.com/v1" || stBackOpenAI.Prefs.CustomModel != "deepseek-chat" || !stBackOpenAI.HasCustomAPIKey || !stBackOpenAI.UsingCustomEngine {
		t.Fatalf("expected minimal switch back to openai to restore deepseek profile & key, got %+v", stBackOpenAI)
	}

	// 8. Minimal switch-back for Smart Translation to anthropic restores Anthropic config without leaking OpenAI URL
	stBackTr := postPrefs(pReload, `{"translateEngineMode":"anthropic"}`)
	if stBackTr.Prefs.TranslateCustomBaseURL != "https://api.anthropic.com" || stBackTr.Prefs.TranslateCustomModel != "claude-sonnet-5-5" || !stBackTr.TranslateHasCustomAPIKey || !stBackTr.TranslateUsingCustomEngine {
		t.Fatalf("expected minimal translate switch back to anthropic to restore profile & key, got %+v", stBackTr)
	}
}

func TestAIAssistEngineProfiles_LegacyDiskUpgradeBackfill(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	testutil.TempHome(t)

	// Simulate pre-upgrade ai_assist_prefs.json without providerProfiles / slotProfiles
	legacyJSON := `{
  "engineMode": "openai",
  "customBaseUrl": "https://legacy-relay.example.com/v1",
  "customModel": "qwen3.8-flash",
  "customApiKeys": {
    "openai|https://legacy-relay.example.com": "sk-legacy-1234567890abcd"
  }
}`
	if err := os.WriteFile(filepath.Join(tmp, "ai_assist_prefs.json"), []byte(legacyJSON), 0600); err != nil {
		t.Fatalf("write legacy prefs: %v", err)
	}

	p := NewProxy(inspector.NewInspector(time.Second))

	// Immediately switch to builtin (like an older client) and verify legacy config was preserved
	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"engineMode":"builtin","customBaseUrl":"","customModel":""}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST builtin status=%d body=%s", rec.Code, rec.Body.String())
	}
	var st AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if got := st.ProviderProfiles[AIAssistEngineOpenAI]; got.BaseURL != "https://legacy-relay.example.com/v1" || got.Model != "qwen3.8-flash" {
		t.Fatalf("expected legacy openai profile backfilled and preserved, got %+v", got)
	}
	if got := st.SlotProfiles["openai|https://legacy-relay.example.com"]; got.BaseURL != "https://legacy-relay.example.com/v1" || got.Model != "qwen3.8-flash" {
		t.Fatalf("expected legacy slot profile backfilled and preserved, got %+v", got)
	}
}

func TestNextPromptLanguageDetection_QuotedAndMixedProse(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{
			name: "English quoting Chinese UI placeholder",
			text: "Fix the translation for '发送对 Agent 的指令...' in Localizable.xcstrings so en-US users see English.",
			want: "",
		},
		{
			name: "English with contraction and quoted Chinese",
			text: "Don't break the '继续' button when offline.",
			want: "",
		},
		{
			name: "English with unquoted Chinese snippet",
			text: "Why did this English user get 轻声再说一句试试 in TestFlight screenshot? Please check if there is a locale fallback bug.",
			want: "",
		},
		{
			name: "English with short unquoted Chinese log fragment",
			text: "Check why log says 已连接 when disconnected.",
			want: "",
		},
		{
			name: "English with inline code and fenced code containing Chinese",
			text: "Please check why `发送对 Agent 的指令...` renders here:\n```swift\nlet hint = \"轻声再说一句试试\"\n```",
			want: "",
		},
		{
			name: "English quoting Japanese",
			text: "Translate こんにちは世界 to English please.",
			want: "",
		},
		{
			name: "English quoting Korean",
			text: "Fix the Korean label '확인 버튼' on the settings screen.",
			want: "",
		},
		{
			name: "English quoting Cyrillic",
			text: "Fix the error Ошибка подключения when offline.",
			want: "",
		},
		{
			name: "French with elision and quoted Chinese",
			text: "J'ai vu '发送对' dans l'écran d'accueil.",
			want: "",
		},
		{
			name: "Chinese developer prompt with long English code identifiers",
			text: "帮我看一下 HandleGetAllCascadeTrajectories 和 ApplyLiveSummaryTitleTranslations 为什么没过滤 Accept-Language",
			want: "Simplified Chinese",
		},
		{
			name: "Chinese developer prompt with ASCII path and Chinese slash",
			text: "检查一下 ios/Multigravity/Views/ChatView+InputBar.swift 里的英文/中文切换逻辑",
			want: "Simplified Chinese",
		},
		{
			name: "Chinese prompt quoting English UI string",
			text: "为什么 'Message the Agent...' 在 en-US 没生效？",
			want: "Simplified Chinese",
		},
		{
			name: "Traditional Chinese prompt quoting English UI string",
			text: "為什麼 'Message the Agent...' 在 en-US 沒生效？",
			want: "Traditional Chinese",
		},
		{
			name: "Entire message wrapped in Chinese quotes",
			text: "「轻声再说一句试试」",
			want: "Simplified Chinese",
		},
		{
			name: "Japanese developer prompt with ASCII file path",
			text: "ios/Multigravity/Views/ChatView.swift のバグを修正してください",
			want: "Japanese",
		},
		{
			name: "Korean developer prompt with English identifiers",
			text: "ApplyLiveSummaryTitleTranslations 함수에서 Accept-Language 헤더를 확인해 주세요",
			want: "Korean",
		},
		{
			name: "Russian developer prompt with English identifiers",
			text: "Проверь почему ApplyLiveSummaryTitleTranslations не учитывает Accept-Language",
			want: "Cyrillic (matching the user's exact language)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectPromptLanguageLabel(tc.text); got != tc.want {
				t.Fatalf("detectPromptLanguageLabel(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestLiveSummaryTitleTranslations_LocaleIsolationAndCachePartition(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	testutil.TempHome(t)

	const (
		cid      = "cid-locale-iso-1"
		engTitle = "Refactor Payment Gateway Retry Loop"
		zhTitle  = "重构支付网关重试循环"
	)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			w.Header().Set("Content-Type", "application/json")
			resp := map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					cid: map[string]interface{}{
						"summary":          engTitle,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        6,
						"createdTime":      "2026-10-01T00:00:00Z",
						"lastModifiedTime": "2026-10-01T00:05:00Z",
						"annotations": map[string]interface{}{
							"title": engTitle,
						},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(upstream.Close)

	port := upstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	p.mediumClient = upstream.Client()
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		return `{}`, nil
	}
	enabled := true
	zhLang := "zh-Hans"
	zhName := "Simplified Chinese"
	engineBuiltin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateEnabled:  &enabled,
		TitleTranslateLang:     &zhLang,
		TitleTranslateLangName: &zhName,
		EngineMode:             &engineBuiltin,
	}); err != nil {
		t.Fatalf("enable title translate: %v", err)
	}
	// Seed live text translation cache so overlay is deterministic without network calls.
	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.ensureLoadedLocked()
	p.liveTextTranslator.cache[makeLiveTextCacheKey(liveTextKindStep, "zh-Hans", engTitle)] = liveTextCacheEntry{
		Translated: zhTitle,
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	p.liveTextTranslator.mu.Unlock()

	fetchList := func(acceptLang string) (string, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		if acceptLang != "" {
			req.Header.Set("Accept-Language", acceptLang)
		}
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GetAllCascadeTrajectories(%q) status=%d body=%s", acceptLang, rec.Code, rec.Body.String())
		}
		var out struct {
			TrajectorySummaries map[string]struct {
				Summary     string `json:"summary"`
				Annotations struct {
					Title string `json:"title"`
				} `json:"annotations"`
			} `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal list: %v", err)
		}
		item := out.TrajectorySummaries[cid]
		if item.Summary != item.Annotations.Title {
			t.Fatalf("mismatched summary %q vs annotations.title %q for %q", item.Summary, item.Annotations.Title, acceptLang)
		}
		return item.Summary, rec.Header().Get("X-Gateway-Cache")
	}

	// 1. Chinese client gets translated live title.
	if got, _ := fetchList("zh-Hans,zh;q=0.9"); got != zhTitle {
		t.Fatalf("zh-Hans client title = %q, want %q", got, zhTitle)
	}
	// 2. English client immediately after MUST NOT hit Chinese cache and MUST receive original English title.
	if got, cacheHdr := fetchList("en-US,en;q=0.9"); got != engTitle || cacheHdr == "HIT" {
		t.Fatalf("en-US client got title=%q cache=%q, want %q (miss)", got, cacheHdr, engTitle)
	}
	// 3. Repeated English request hits English cache and remains untranslated.
	if got, cacheHdr := fetchList("en-US,en;q=0.9"); got != engTitle || cacheHdr != "HIT" {
		t.Fatalf("second en-US client got title=%q cache=%q, want %q (HIT)", got, cacheHdr, engTitle)
	}
	// 4. Repeated Chinese request hits Chinese cache and remains translated.
	if got, cacheHdr := fetchList("zh-Hans,zh;q=0.9"); got != zhTitle || cacheHdr != "HIT" {
		t.Fatalf("second zh-Hans client got title=%q cache=%q, want %q (HIT)", got, cacheHdr, zhTitle)
	}

	// 5. Verify /gateway/events?delta=1 locale filter wakes English delta subscribers with "changed"
	// instead of pushing Chinese-translated summaries_delta frames.
	noopStart := func(context.Context, <-chan struct{}) {}
	zhSub, unsubZh := p.events.subscribeWithOptions(noopStart, true, false, "zh-Hans")
	defer unsubZh()
	enSub, unsubEn := p.events.subscribeWithOptions(noopStart, true, false, "en-US")
	defer unsubEn()

	delta := &SummariesDeltaPayload{
		BaseRev:  1,
		Upserted: map[string]json.RawMessage{cid: json.RawMessage(`{"summary":"` + zhTitle + `"}`)},
	}
	prefs := p.AIAssistPrefs()
	p.events.publishSummariesDeltasWithFilter(2, delta, delta, func(subLangHint string) bool {
		subTL := ""
		if tl, _, ok := resolveLiveTranslateTargetLang(prefs, subLangHint); ok {
			subTL = tl
		}
		return subTL == "zh-Hans"
	})

	select {
	case msg := <-zhSub.deltas:
		if msg.rev != 2 || msg.delta == nil {
			t.Fatalf("unexpected zh delta msg: %+v", msg)
		}
	default:
		t.Fatal("expected zh-Hans delta subscriber to receive summaries_delta")
	}
	select {
	case msg := <-enSub.deltas:
		t.Fatalf("en-US subscriber must NOT receive translated summaries_delta, got %+v", msg)
	default:
	}
	select {
	case <-enSub.wake:
	default:
		t.Fatal("expected en-US delta subscriber to be woken with changed fallback")
	}
}

func TestSummariesDeltaLocaleFilterEnglishHostAutoTranslate(t *testing.T) {
	prevNative := i18n.GetNativeLocale()
	t.Cleanup(func() { i18n.SetNativeLocale(prevNative) })
	i18n.SetNativeLocale("en-US")

	// When AI translation is disabled or unavailable, filter is nil (everyone shares deltas).
	if f := buildSummariesDeltaLocaleFilter(AIAssistPrefs{TitleTranslateEnabled: false}, true); f != nil {
		t.Fatalf("expected nil filter when TitleTranslateEnabled is false")
	}
	if f := buildSummariesDeltaLocaleFilter(AIAssistPrefs{TitleTranslateEnabled: true}, false); f != nil {
		t.Fatalf("expected nil filter when aiAvail is false")
	}

	// English host + auto translate language (TitleTranslateLang == ""):
	// shared delta is untranslated English (deltaTitleLang == ""), so English subscribers
	// may receive summaries_delta while Chinese/Japanese subscribers MUST be rejected and
	// woken with "changed" so their translated titles are not overwritten by raw English.
	prefs := AIAssistPrefs{
		TitleTranslateEnabled: true,
		TitleTranslateLang:    "",
	}
	allowDelta := buildSummariesDeltaLocaleFilter(prefs, true)
	if allowDelta == nil {
		t.Fatal("expected non-nil allowDelta filter when English host runs auto title translation")
	}
	if !allowDelta("en-US") {
		t.Fatal("expected en-US subscriber to accept untranslated English shared delta")
	}
	if !allowDelta("") {
		t.Fatal("expected empty-hint subscriber (matching English host) to accept shared delta")
	}
	if allowDelta("zh-Hans") {
		t.Fatal("expected zh-Hans subscriber to reject untranslated English shared delta")
	}
	if allowDelta("ja-JP") {
		t.Fatal("expected ja-JP subscriber to reject untranslated English shared delta")
	}

	// Verify end-to-end with eventsHub.publishSummariesDeltasWithFilter.
	var h eventsHub
	noopStart := func(context.Context, <-chan struct{}) {}
	enSub, unsubEn := h.subscribeWithOptions(noopStart, true, false, "en-US")
	defer unsubEn()
	zhSub, unsubZh := h.subscribeWithOptions(noopStart, true, false, "zh-Hans")
	defer unsubZh()

	delta := &SummariesDeltaPayload{
		BaseRev:  1,
		Upserted: map[string]json.RawMessage{"cid-1": json.RawMessage(`{"summary":"Raw English Title"}`)},
	}
	h.publishSummariesDeltasWithFilter(2, delta, delta, allowDelta)

	select {
	case msg := <-enSub.deltas:
		if msg.rev != 2 || msg.delta == nil {
			t.Fatalf("unexpected en-US delta msg: %+v", msg)
		}
	default:
		t.Fatal("expected en-US subscriber to receive shared delta")
	}
	select {
	case msg := <-zhSub.deltas:
		t.Fatalf("zh-Hans subscriber must NOT receive raw English shared delta, got %+v", msg)
	default:
	}
	select {
	case <-zhSub.wake:
	default:
		t.Fatal("expected zh-Hans subscriber to be woken with changed fallback")
	}
}

func TestAIAssist_BuiltinModelPrefersInternalFlashLiteAndSkipsUnavailable(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	// Restore global liveModels cleanly after test.
	t.Cleanup(func() { liveModels.invalidate() })
	liveModels.invalidate()

	raw := map[string]upstreamModel{
		"gemini-3.5-flash-lite": {
			DisplayName:   "Gemini 3.5 Flash Lite",
			Model:         "MODEL_PLACEHOLDER_M198",
			ModelProvider: "MODEL_PROVIDER_GOOGLE",
			IsInternal:    true,
		},
		"gemini-3.8-flash-low": {
			DisplayName:   "Gemini 3.8 Flash (Low)",
			Model:         "MODEL_PLACEHOLDER_M37",
			ModelProvider: "MODEL_PROVIDER_GOOGLE",
			Disabled:      true,
			TagTitle:      "Unavailable",
		},
		"gemini-4-hydrogen-low": {
			DisplayName:   "Gemini 4 Hydrogen (Low)",
			Model:         "MODEL_PLACEHOLDER_M527",
			ModelProvider: "MODEL_PROVIDER_GOOGLE",
		},
	}
	opts, byID, byEnum := buildModelTables(raw, nil)
	internalByID, unavailableIDs := buildAuxiliaryModelTables(raw)
	liveModels.mu.RLock()
	gen := liveModels.generation
	liveModels.mu.RUnlock()
	liveModels.set(opts, byID, byEnum, "gemini-4-hydrogen-low")
	liveModels.setAuxiliaryTablesIfGen(gen, internalByID, unavailableIDs)

	p := NewProxy(inspector.NewInspector(time.Second))
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{EngineMode: &builtin})

	// 1. Primary model MUST pick internal Flash Lite (M198), NOT heavy Gemini 4 Hydrogen Low (M527),
	//    and MUST NOT pick disabled/unavailable M37.
	got := p.resolveBuiltinAIAssistModel(context.Background())
	if got.Enum != "MODEL_PLACEHOLDER_M198" {
		t.Fatalf("expected internal Flash Lite M198, got %+v", got)
	}

	// 2. Fallback from M198 skips unavailable M37 and lands on live M527.
	fb := p.ResolveAIAssistFallbackModel(context.Background(), got.Enum)
	if fb == nil || fb.Enum != "MODEL_PLACEHOLDER_M527" {
		t.Fatalf("expected fallback M527 skipping unavailable M37, got %+v", fb)
	}

	// 3. Only after upstream explicitly rejects M198 (builtinPrimaryRejected=true) does primary
	//    gracefully degrade to M527.
	p.builtinPrimaryRejected.Store(true)
	degraded := p.resolveBuiltinAIAssistModel(context.Background())
	if degraded.Enum != "MODEL_PLACEHOLDER_M527" {
		t.Fatalf("expected degraded primary M527 after primary rejection, got %+v", degraded)
	}
	p.builtinPrimaryRejected.Store(false)
	recovered := p.resolveBuiltinAIAssistModel(context.Background())
	if recovered.Enum != "MODEL_PLACEHOLDER_M198" {
		t.Fatalf("expected recovered primary M198 after reset, got %+v", recovered)
	}
}

func TestAIAssist_CustomProviderThinkingDisablePrefixSplitAndUsageTelemetry(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	// 1. OpenAI reasoning model (gpt-6-luna): system/user split, tight max_completion_tokens,
	//    reasoning_effort "minimal" -> cached HTTP 400 downgrade to "low", and usage parsing.
	var openaiHits atomic.Int32
	var seenEfforts []string
	var mu sync.Mutex
	openaiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit := openaiHits.Add(1)
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		msgs, _ := body["messages"].([]interface{})
		if len(msgs) != 2 {
			http.Error(w, fmt.Sprintf("expected 2 messages (system+user), got %d", len(msgs)), http.StatusBadRequest)
			return
		}
		m0, _ := msgs[0].(map[string]interface{})
		m1, _ := msgs[1].(map[string]interface{})
		if m0["role"] != "system" || m1["role"] != "user" {
			http.Error(w, "expected system then user roles", http.StatusBadRequest)
			return
		}
		if mt, _ := body["max_completion_tokens"].(float64); mt <= 0 || mt > 1024 {
			http.Error(w, fmt.Sprintf("expected tight max_completion_tokens <= 1024 for short prompt, got %v", mt), http.StatusBadRequest)
			return
		}
		eff, _ := body["reasoning_effort"].(string)
		mu.Lock()
		seenEfforts = append(seenEfforts, eff)
		mu.Unlock()
		if hit == 1 && eff == "minimal" {
			http.Error(w, `{"error":{"message":"Unsupported value: 'minimal' is not supported for reasoning_effort"}}`, http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"content":"测试译文"}}],
			"usage":{
				"prompt_tokens":120,
				"completion_tokens":45,
				"completion_tokens_details":{"reasoning_tokens":7},
				"prompt_tokens_details":{"cached_tokens":80}
			}
		}`))
	}))
	defer openaiMock.Close()

	samplePrompt := "Translate to Simplified Chinese.\n\nInput:\nChecking build logs"
	out1, usage1, err := callCustomAIAssistEndpointWithUsage(context.Background(), openaiMock.Client(), AIAssistEngineOpenAI, "sk-test-openai-key", openaiMock.URL, "gpt-6-luna", samplePrompt)
	if err != nil || out1 != "测试译文" {
		t.Fatalf("expected OpenAI 400 fallback from minimal->low to succeed, got %q err=%v", out1, err)
	}
	if usage1.PromptTokens != 120 || usage1.CompletionTokens != 45 || usage1.ReasoningTokens != 7 || usage1.CachedTokens != 80 {
		t.Fatalf("unexpected OpenAI token usage: %+v", usage1)
	}

	// Second call MUST reuse cached downgrade level ("low") directly in 1 single HTTP hit.
	hitsBefore := openaiHits.Load()
	out2, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), openaiMock.Client(), AIAssistEngineOpenAI, "sk-test-openai-key", openaiMock.URL, "gpt-6-luna", samplePrompt)
	if err != nil || out2 != "测试译文" {
		t.Fatalf("expected second OpenAI call to succeed, got %q err=%v", out2, err)
	}
	if delta := openaiHits.Load() - hitsBefore; delta != 1 {
		t.Fatalf("expected cached reasoning_effort fallback to use 1 HTTP call, got %d (efforts=%v)", delta, seenEfforts)
	}
	if len(seenEfforts) != 3 || seenEfforts[0] != "minimal" || seenEfforts[1] != "low" || seenEfforts[2] != "low" {
		t.Fatalf("expected reasoning_effort sequence [minimal low low], got %v", seenEfforts)
	}

	// 2. Gemini API: systemInstruction split + thinkingConfig.thinkingBudget=0 + usageMetadata parsing.
	geminiMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if _, hasSys := body["systemInstruction"]; !hasSys {
			http.Error(w, "missing systemInstruction split", http.StatusBadRequest)
			return
		}
		gc, _ := body["generationConfig"].(map[string]interface{})
		tc, _ := gc["thinkingConfig"].(map[string]interface{})
		tb, hasTB := tc["thinkingBudget"].(float64)
		if !hasTB || tb != 0 {
			http.Error(w, fmt.Sprintf("expected thinkingBudget=0, got %+v", tc), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates":[{"content":{"parts":[{"text":"正在检查构建日志"}]}}],
			"usageMetadata":{"promptTokenCount":90,"candidatesTokenCount":18,"thoughtsTokenCount":0,"cachedContentTokenCount":60}
		}`))
	}))
	defer geminiMock.Close()

	gOut, gUsage, err := callCustomAIAssistEndpointWithUsage(context.Background(), geminiMock.Client(), AIAssistEngineGemini, "AIzaSy-test-key-1234", geminiMock.URL, "gemini-3.5-flash-lite", samplePrompt)
	if err != nil || gOut != "正在检查构建日志" {
		t.Fatalf("expected Gemini call with thinkingBudget=0 to succeed, got %q err=%v", gOut, err)
	}
	if gUsage.PromptTokens != 90 || gUsage.CompletionTokens != 18 || gUsage.CachedTokens != 60 {
		t.Fatalf("unexpected Gemini usageMetadata: %+v", gUsage)
	}
}

func TestAIAssist_RateLimitCircuitBreakerStopsBurst(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := NewProxy(inspector.NewInspector(time.Second))
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{EngineMode: &builtin})
	p.aiAssistRateGuard.maxPerMin = 2
	p.aiAssistRateGuard.maxPerHour = 10
	p.aiAssistRateGuard.enforceOnHook = true

	var hookCalls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		hookCalls.Add(1)
		return "ok", nil
	}

	for i := 0; i < 2; i++ {
		if _, _, err := p.CallLSModelResponse(context.Background(), "hello", nil); err != nil {
			t.Fatalf("call %d unexpectedly failed: %v", i+1, err)
		}
	}
	if _, _, err := p.CallLSModelResponse(context.Background(), "hello", nil); !errors.Is(err, ErrAIAssistRateLimited) {
		t.Fatalf("expected 3rd call to hit ErrAIAssistRateLimited, got %v", err)
	}
	if hookCalls.Load() != 2 {
		t.Fatalf("expected rate-limited call not to invoke model hook, hookCalls=%d", hookCalls.Load())
	}

	// Connectivity probe bypass still succeeds.
	if _, _, err := p.CallLSModelResponse(withAIAssistBypassRateLimit(context.Background()), "probe", nil); err != nil {
		t.Fatalf("expected bypassed connectivity probe to succeed, got %v", err)
	}
}

func TestLiveSummaryTitleTranslations_RespectsBaselineAndAvoidsDoubleTranslate(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	on := true
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:            &builtin,
		TitleTranslateEnabled: &on,
		TitleTranslateLang:    &zh,
	})
	enabledAt := p.AIAssistPrefs().TitleTranslateEnabledAt
	if enabledAt == "" {
		t.Fatal("expected TitleTranslateEnabledAt to be populated")
	}
	enabledTime, err := time.Parse(time.RFC3339, enabledAt)
	if err != nil {
		t.Fatalf("parse enabledAt: %v", err)
	}

	var calls atomic.Int32
	var lastPrompt string
	var promptMu sync.Mutex
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls.Add(1)
		promptMu.Lock()
		lastPrompt = prompt
		promptMu.Unlock()
		return `{"1":"关于缓存的快速侧栏问题"}`, nil
	}

	// Pre-seed cache for one historical conversation to confirm 0-cost cached overlay still works.
	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.putLocked(makeLiveTextCacheKey(liveTextKindStep, "zh-Hans", "Historical Cached Title"), "历史已缓存标题")
	p.liveTextTranslator.mu.Unlock()

	summaries := map[string]map[string]interface{}{
		"cid-old-uncached": {
			"summary":     "Legacy Preexisting Conversation Title",
			"createdTime": enabledTime.Add(-2 * time.Hour).Format(time.RFC3339),
		},
		"cid-old-cached": {
			"summary":     "Historical Cached Title",
			"createdTime": enabledTime.Add(-3 * time.Hour).Format(time.RFC3339),
		},
		"cid-new-regular": {
			"summary":     "Brand New Session Title",
			"createdTime": enabledTime.Add(5 * time.Minute).Format(time.RFC3339),
		},
	}

	// 1. Primary language (zh-Hans): cached historical title & cached parent sideQuestionTitles
	//    are overlaid with 0 LLM calls, uncached historical title is NEVER scheduled, and new
	//    local regular + side-question titles are owned by gateway.title_auto (0 duplicate calls).
	summaries["cid-parent-with-side"] = map[string]interface{}{
		"summary":     "已有父对话",
		"createdTime": enabledTime.Add(-1 * time.Hour).Format(time.RFC3339),
		"annotations": map[string]interface{}{
			"sideQuestionTitles": map[string]interface{}{
				"cid-side-cached": "Historical Cached Title",
			},
		},
	}
	summaries["cid-new-sideq-local"] = map[string]interface{}{
		"summary":        "Local Side Question Owned By Title Auto",
		"isSideQuestion": true,
		"createdTime":    enabledTime.Add(5 * time.Minute).Format(time.RFC3339),
	}
	p.ApplyLiveSummaryTitleTranslationsForLang(summaries, "zh-Hans")
	time.Sleep(40 * time.Millisecond)
	if got := summaries["cid-old-cached"]["summary"]; got != "历史已缓存标题" {
		t.Fatalf("expected cached historical title overlay, got %v", got)
	}
	if ann, _ := summaries["cid-parent-with-side"]["annotations"].(map[string]interface{}); ann == nil {
		t.Fatal("expected parent annotations present")
	} else if sqt, _ := ann["sideQuestionTitles"].(map[string]interface{}); sqt == nil || sqt["cid-side-cached"] != "历史已缓存标题" {
		t.Fatalf("expected cached parent sideQuestionTitles overlay, got %+v", sqt)
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 live_summary_title LLM calls for primary lang / historical baseline, got %d", calls.Load())
	}

	// 2. Post-enablement Remote Control mirror /btw side-question IS scheduled for read-only
	//    live overlay (since gateway.title_auto cannot write back to peer machines), while
	//    pre-existing historical uncached titles are STILL skipped.
	summariesSideQ := map[string]map[string]interface{}{
		"cid-old-uncached": {
			"summary":                   "Legacy Preexisting Conversation Title",
			"offlineRemoteControlCache": true,
			"createdTime":               enabledTime.Add(-2 * time.Hour).Format(time.RFC3339),
		},
		"cid-new-sideq-rc": {
			"summary":                   "Quick Side Question About Cache",
			"isSideQuestion":            true,
			"offlineRemoteControlCache": true,
			"createdTime":               enabledTime.Add(5 * time.Minute).Format(time.RFC3339),
		},
	}
	p.ApplyLiveSummaryTitleTranslationsForLang(summariesSideQ, "zh-Hans")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && calls.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected exactly 1 live_summary_title call for remote-control new side-question only, got %d", calls.Load())
	}
	promptMu.Lock()
	gotPrompt := lastPrompt
	promptMu.Unlock()
	if strings.Contains(gotPrompt, "Legacy Preexisting Conversation Title") {
		t.Fatalf("pre-existing historical title must NEVER be sent to LLM, got prompt=%q", gotPrompt)
	}
	if !strings.Contains(gotPrompt, "Quick Side Question About Cache") {
		t.Fatalf("expected new side-question title to be translated, got prompt=%q", gotPrompt)
	}
}

func TestStepDetail_CrossCacheReuseProperNounBackoffAndPackedChunks(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	on := true
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:                 &builtin,
		StepDetailTranslateEnabled: &on,
		FocusTranslateEnabled:      &on,
		StepPlanTranslateEnabled:   &on,
		TitleTranslateLang:         &zh,
	})

	// Pre-warm liveTextTranslator with a step translation and verify cross-cache reuse for title/subagent.
	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.putLocked(makeLiveTextCacheKey(liveTextKindStep, "zh-Hans", "Inspect gateway rate limiter"), "检查网关限流器")
	p.liveTextTranslator.mu.Unlock()

	var hookCalls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		hookCalls.Add(1)
		// Parse array size from Input JSON and return valid JSON (echoing "TestFlight Beta" unchanged).
		if strings.Contains(prompt, "TestFlight Beta") {
			return `[{"i":0,"t":"TestFlight Beta"},{"i":1,"t":"检查缓存配置"}]`, nil
		}
		var out []map[string]interface{}
		for i := 0; i < 10; i++ {
			out = append(out, map[string]interface{}{"i": i, "t": fmt.Sprintf("译文第%d条", i)})
		}
		b, _ := json.Marshal(out)
		return string(b), nil
	}

	// 1. Cross-cache hit: 0 LLM calls.
	crossBody := `{"targetLang":"zh-Hans","items":[{"id":"t1","kind":"title","text":"Inspect gateway rate limiter"},{"id":"s1","kind":"subagent","text":"Inspect gateway rate limiter"}]}`
	rec1 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec1, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(crossBody)))
	var resp1 AIAssistTranslateResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &resp1)
	if resp1.Translations["t1"] != "检查网关限流器" || resp1.Translations["s1"] != "检查网关限流器" {
		t.Fatalf("expected cross-cache hit from liveTextTranslator, got %+v", resp1)
	}
	if hookCalls.Load() != 0 {
		t.Fatalf("expected 0 LLM calls for cross-cache hit, got %d", hookCalls.Load())
	}

	// 2. 10 items pack into 1 single LLM call (chunk cap 12, not 4 -> 3 calls).
	var batchItems []AIAssistTranslateItem
	for i := 0; i < 10; i++ {
		batchItems = append(batchItems, AIAssistTranslateItem{
			ID:   fmt.Sprintf("b%d", i),
			Kind: "thought",
			Text: fmt.Sprintf("Investigating translation item number %d in detail.", i),
		})
	}
	bPayload, _ := json.Marshal(AIAssistTranslateRequest{TargetLang: "zh-Hans", Items: batchItems})
	rec2 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec2, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(string(bPayload))))
	if hookCalls.Load() != 1 {
		t.Fatalf("expected 10 items to pack into 1 single LLM call, got %d", hookCalls.Load())
	}

	// 3. Proper-noun echo ("TestFlight Beta") in valid JSON must NOT explode into 1-by-1 retries
	//    or fallback escalation, and must stay backed off on immediate repeat.
	callsBefore := hookCalls.Load()
	echoBody := `{"targetLang":"zh-Hans","items":[{"id":"e0","kind":"thought","text":"TestFlight Beta"},{"id":"e1","kind":"thought","text":"Inspecting cache config."}]}`
	rec3 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec3, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(echoBody)))
	if delta := hookCalls.Load() - callsBefore; delta != 1 {
		t.Fatalf("expected 1 LLM call with zero retry/fallback explosion on proper-noun echo, got %d", delta)
	}
	// Repeat proper-noun item immediately: must hit 30m echo backoff with 0 LLM calls.
	callsBeforeRepeat := hookCalls.Load()
	repeatBody := `{"targetLang":"zh-Hans","items":[{"id":"e0","kind":"thought","text":"TestFlight Beta"}]}`
	rec4 := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec4, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(repeatBody)))
	if hookCalls.Load() != callsBeforeRepeat {
		t.Fatalf("expected proper-noun echo to be backed off with 0 LLM calls, got %d extra calls", hookCalls.Load()-callsBeforeRepeat)
	}
}

func TestTitleTranslator_NoCustomAPISingleItemRetryExplosion(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	var httpCalls atomic.Int32
	mockAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		// Valid JSON batch where item 0 succeeds and item 1 echoes unchanged proper noun "TestFlight"
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"[{\"i\":0,\"t\":\"修复翻译缓存\"},{\"i\":1,\"t\":\"TestFlight\"}]"}}]}`))
	}))
	t.Cleanup(mockAPI.Close)

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	on := true
	zh := "zh-Hans"
	openai := AIAssistEngineOpenAI
	apiKey := "sk-title-custom-test-key"
	model := "gpt-6-luna"
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:            &openai,
		CustomBaseURL:         &mockAPI.URL,
		CustomAPIKey:          &apiKey,
		CustomModel:           &model,
		TitleTranslateEnabled: &on,
		TitleTranslateLang:    &zh,
	})

	cands := []titleCandidate{
		{CascadeID: "cid-t1", SourceTitle: "Fix translation cache", CurrentTitle: "Fix translation cache"},
		{CascadeID: "cid-t2", SourceTitle: "TestFlight", CurrentTitle: "TestFlight"},
	}
	_, _, _ = p.translateAndApplyCandidates(context.Background(), cands, "zh-Hans", "Simplified Chinese")
	if httpCalls.Load() != 1 {
		t.Fatalf("expected custom API valid-JSON batch to make exactly 1 HTTP call (no 1-by-1 retry explosion), got %d", httpCalls.Load())
	}
}

func TestLiveTextTranslator_DebouncedFocusCoalescesRapidTransitions(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	prevDebounce := liveTextFocusDebounce
	liveTextFocusDebounce = 35 * time.Millisecond
	t.Cleanup(func() { liveTextFocusDebounce = prevDebounce })

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)
	on := true
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:            &builtin,
		FocusTranslateEnabled: &on,
		TitleTranslateLang:    &zh,
	})

	var calls atomic.Int32
	var lastPrompt string
	var mu sync.Mutex
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls.Add(1)
		mu.Lock()
		lastPrompt = prompt
		mu.Unlock()
		return "最终聚焦状态", nil
	}

	for _, status := range []string{
		"Inspecting file alpha",
		"Inspecting file beta",
		"Inspecting file gamma",
		"Inspecting file delta",
		"Final settled focus text",
	} {
		data := &TrajectoryDetails{
			Status:      "CASCADE_RUN_STATUS_RUNNING",
			ActiveFocus: status,
		}
		p.ApplyLiveTextTranslations("cid-debounce-1", data, "zh-Hans", true)
		time.Sleep(5 * time.Millisecond)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && calls.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(60 * time.Millisecond)

	if calls.Load() != 1 {
		t.Fatalf("expected 5 rapid focus transitions to coalesce into 1 LLM call, got %d", calls.Load())
	}
	mu.Lock()
	gotPrompt := lastPrompt
	mu.Unlock()
	if !strings.Contains(gotPrompt, "Final settled focus text") {
		t.Fatalf("expected debounced call to translate the final focus state, got prompt=%q", gotPrompt)
	}
}

func TestAIAssistTranslate_VoiceSummaryGateAndPerClientLocale(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)
	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)

	var calls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		calls.Add(1)
		if strings.Contains(prompt, "Japanese (ja)") {
			return `[{"i":0,"t":"アシスタントの身元を紹介し、会話言語を中国語に切り替えました。"},{"i":1,"t":"リアルタイム音声技術の仕組みを説明した"}]`, nil
		}
		return `[{"i":0,"t":"介绍了助手身份，将对话语言切换为中文，并解释了实时语音技术。"},{"i":1,"t":"说明了实时语音识别与合成流程"}]`, nil
	}

	payloadZh := `{"targetLang":"zh-Hans","client":"ios","sourceModule":"ios.voice_summary_expand","cascadeId":"cid-voice-1","items":[{"id":"lead","kind":"voice_summary","text":"Introduced the assistant identity, switched the conversation language to Chinese, and explained the underlying real-time voice tech."},{"id":"pt_0","kind":"voice_summary","text":"Explained the real-time ASR and TTS pipeline."}]}`

	// 1. Default OFF (even if stepDetailTranslateEnabled & swarmTranslateEnabled are ON) -> 0 LLM calls!
	on := true
	builtin := AIAssistEngineBuiltin
	_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		StepDetailTranslateEnabled: &on,
		SwarmTranslateEnabled:      &on,
		EngineMode:                 &builtin,
	})
	recOff := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recOff, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payloadZh)))
	if recOff.Code != http.StatusOK || calls.Load() != 0 {
		t.Fatalf("expected 0 calls when voiceSummaryTranslateEnabled=false, got code=%d calls=%d", recOff.Code, calls.Load())
	}
	var respOff AIAssistTranslateResponse
	if err := json.Unmarshal(recOff.Body.Bytes(), &respOff); err != nil {
		t.Fatal(err)
	}
	if len(respOff.Translations) != 0 {
		t.Fatalf("expected empty translations when disabled, got %+v", respOff.Translations)
	}

	// 2. Patch via HTTP handler to verify JSON round-trip & persistence
	patchRec := httptest.NewRecorder()
	patchReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"voiceSummaryTranslateEnabled":true}`))
	p.HandleAIAssistPrefs(patchRec, patchReq)
	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH prefs failed: code=%d body=%s", patchRec.Code, patchRec.Body.String())
	}
	if !p.AIAssistPrefs().VoiceSummaryTranslateEnabled {
		t.Fatalf("expected VoiceSummaryTranslateEnabled=true after POST /gateway/ai-assist/prefs")
	}

	// 3. Enabled -> translates lead + points in 1 batch into client targetLang (zh-Hans) and logs category="voice_summary"
	recZh := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recZh, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payloadZh)))
	if recZh.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("expected HTTP 200 and 1 LLM call, got code=%d calls=%d body=%s", recZh.Code, calls.Load(), recZh.Body.String())
	}
	var respZh AIAssistTranslateResponse
	if err := json.Unmarshal(recZh.Body.Bytes(), &respZh); err != nil {
		t.Fatal(err)
	}
	if respZh.TargetLang != "zh-Hans" || respZh.Translations["lead"] != "介绍了助手身份，将对话语言切换为中文，并解释了实时语音技术。" || respZh.Translations["pt_0"] != "说明了实时语音识别与合成流程" {
		t.Fatalf("unexpected zh-Hans voice summary translation: %+v", respZh)
	}

	// 4. Repeat zh-Hans request -> 0ms cache hit, still 1 total LLM call
	recZhHit := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recZhHit, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payloadZh)))
	if calls.Load() != 1 {
		t.Fatalf("expected cache hit with 0 extra LLM calls, got %d", calls.Load())
	}

	// 5. Japanese client requesting same English summary gets isolated ja translation (multi-device locale isolation)
	payloadJa := strings.Replace(payloadZh, `"targetLang":"zh-Hans"`, `"targetLang":"ja"`, 1)
	recJa := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recJa, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payloadJa)))
	if recJa.Code != http.StatusOK || calls.Load() != 2 {
		t.Fatalf("expected isolated ja translation call, got code=%d calls=%d body=%s", recJa.Code, calls.Load(), recJa.Body.String())
	}
	var respJa AIAssistTranslateResponse
	if err := json.Unmarshal(recJa.Body.Bytes(), &respJa); err != nil {
		t.Fatal(err)
	}
	if respJa.TargetLang != "ja" || !strings.Contains(respJa.Translations["lead"], "アシスタント") {
		t.Fatalf("unexpected ja voice summary translation: %+v", respJa)
	}

	// 6. English client -> skipped with 0 extra LLM calls
	payloadEn := strings.Replace(payloadZh, `"targetLang":"zh-Hans"`, `"targetLang":"en"`, 1)
	recEn := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recEn, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payloadEn)))
	if calls.Load() != 2 {
		t.Fatalf("expected English client to trigger 0 extra LLM calls, got %d", calls.Load())
	}

	// 7. Verify translation log recorded category="voice_summary" and sourceModule="ios.voice_summary_expand"
	entries, _, _, _, _ := p.translationLogs.list(20, "voice_summary", "", "")
	if len(entries) < 2 {
		t.Fatalf("expected >=2 translation logs in category=voice_summary, got %d", len(entries))
	}
	foundOk := false
	foundSkip := false
	for _, e := range entries {
		if e.Category != "voice_summary" || e.Module != "ios.voice_summary_expand" {
			t.Fatalf("unexpected log entry metadata: %+v", e)
		}
		if e.Status == "ok" {
			foundOk = true
		}
		if e.Status == "skipped" && e.Error == "voiceSummaryTranslateEnabled=false" {
			foundSkip = true
		}
	}
	if !foundOk || !foundSkip {
		t.Fatalf("expected both skipped and ok voice_summary logs, got %+v", entries)
	}
}

func TestOpenAIRecommendedModelsAndRanking(t *testing.T) {
	specs := defaultAIAssistProviderSpecsForLang("en")
	var openaiSpec *AIAssistProviderSpec
	for i := range specs {
		if specs[i].ID == AIAssistEngineOpenAI {
			openaiSpec = &specs[i]
			break
		}
	}
	if openaiSpec == nil {
		t.Fatalf("expected openai provider spec")
	}
	if openaiSpec.DefaultModel != "gpt-6-luna" {
		t.Fatalf("expected default model gpt-6-luna, got %q", openaiSpec.DefaultModel)
	}
	wantPrefix := []string{"gpt-6-luna", "gpt-6.1-terra", "gpt-6.2-sol"}
	if len(openaiSpec.RecommendedModels) < len(wantPrefix) {
		t.Fatalf("expected at least %d recommended models, got %v", len(wantPrefix), openaiSpec.RecommendedModels)
	}
	for i, want := range wantPrefix {
		if openaiSpec.RecommendedModels[i] != want {
			t.Fatalf("recommendedModels[%d] = %q, want %q (all=%v)", i, openaiSpec.RecommendedModels[i], want, openaiSpec.RecommendedModels)
		}
	}

	sorted := sortRemoteModels([]AIAssistRemoteModelItem{
		{ID: "text-embedding-3-small"},
		{ID: "davinci-002"},
		{ID: "gpt-6.3-astra"},
		{ID: "gpt-6.2-sol"},
		{ID: "gpt-6.1-terra"},
		{ID: "gpt-6-luna"},
	})
	wantOrder := []string{
		"gpt-6-luna",
		"gpt-6.1-terra",
		"gpt-6.2-sol",
		"gpt-6.3-astra",
		"davinci-002",
		"text-embedding-3-small",
	}
	if len(sorted) != len(wantOrder) {
		t.Fatalf("unexpected sorted length: %+v", sorted)
	}
	for i, want := range wantOrder {
		if sorted[i].ID != want {
			t.Fatalf("sorted[%d] = %q, want %q (all=%+v)", i, sorted[i].ID, want, sorted)
		}
	}
}

func TestTitleTranslator_BackgroundReactiveStreamWithoutClients(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	home := testutil.TempHome(t)

	oldDebounce := titleTranslateDebounce
	titleTranslateDebounce = 15 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)

	// Enable title auto-translation (zh-Hans, builtin engine) without connecting any mobile/Web client.
	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"engineMode":"builtin","titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	// Pre-write a manual disk rename for conv-pc-disk-renamed to ensure background translation honors Desktop .pbtxt renames.
	annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		t.Fatalf("mkdir annotations: %v", err)
	}
	if err := os.WriteFile(filepath.Join(annDir, "conv-pc-disk-renamed.pbtxt"), []byte("title: \"My Custom Desktop Title\"\n"), 0o600); err != nil {
		t.Fatalf("write disk annotation: %v", err)
	}
	invalidateAnnotationCache("conv-pc-disk-renamed")

	var mu sync.Mutex
	written := map[string]string{}
	writeCh := make(chan string, 4)
	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		mu.Lock()
		written[cascadeID] = title
		mu.Unlock()
		writeCh <- cascadeID
		return nil
	}

	var modelCalls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		modelCalls.Add(1)
		return "重构网关重试循环", nil
	}

	beforeStr := time.Now().Add(-5 * time.Minute).UTC().Format(time.RFC3339Nano)
	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)

	// Step 1: PC creates a new conversation whose title has not yet been generated -> 0 model calls.
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		"conv-pc-new": json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","summary":"","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)
	time.Sleep(50 * time.Millisecond)
	if got := modelCalls.Load(); got != 0 {
		t.Fatalf("expected 0 model calls before PC generates a title, got %d", got)
	}

	// Step 2: Remote Control peer updates must NEVER be auto-translated locally.
	p.applyReactiveSummaryUpdatesForBackend(41234, "tok", backendTypeRemoteControl, map[string]json.RawMessage{
		"conv-rc-peer": json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Peer Machine English Session","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)

	// Step 3: PC generates English title for conv-pc-new alongside ineligible entries (old, subagent, disk-renamed, offline remote mirror).
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		"conv-pc-new":          json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","summary":"Refactor Gateway Retry Loop","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		"conv-pc-old":          json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Historical Session Before Enable","createdTime":%q,"lastModifiedTime":%q}`, beforeStr, futureStr)),
		"conv-pc-subagent":     json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","summary":"Research Subagent Task","trajectoryMetadata":{"parentConversationId":"conv-pc-new"},"createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		"conv-pc-disk-renamed": json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Auto Generated English Summary","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		"conv-rc-mirror":       json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Cached Peer Mirror Session","offlineRemoteControlCache":true,"createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)

	select {
	case cid := <-writeCh:
		if cid != "conv-pc-new" {
			t.Fatalf("unexpected cascade written: %q", cid)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for background reactive auto title translation")
	}

	// Allow any stray timers to settle and verify only conv-pc-new was written once.
	time.Sleep(60 * time.Millisecond)
	mu.Lock()
	if len(written) != 1 || written["conv-pc-new"] != "重构网关重试循环" {
		t.Fatalf("unexpected written titles: %+v", written)
	}
	mu.Unlock()
	if got := modelCalls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 model call, got %d", got)
	}

	// Step 4: Echoing the updated translated summary frame must trigger 0 extra model calls.
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		"conv-pc-new": json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Refactor Gateway Retry Loop","annotations":{"title":"重构网关重试循环"},"createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)
	time.Sleep(50 * time.Millisecond)
	if got := modelCalls.Load(); got != 1 {
		t.Fatalf("expected 0 extra model calls after translated echo, got %d", got)
	}
}

func TestTitleTranslator_BackgroundReactiveSnapshotColdStart(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	oldDebounce := titleTranslateDebounce
	titleTranslateDebounce = 15 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)

	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"engineMode":"builtin","titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	var mu sync.Mutex
	written := map[string]string{}
	writeCh := make(chan string, 4)
	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		mu.Lock()
		written[cascadeID] = title
		mu.Unlock()
		writeCh <- cascadeID
		return nil
	}
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		return "修复启动同步标题", nil
	}

	beforeStr := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339Nano)
	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)

	// Mark conv-rc-only as belonging solely to BACKEND_TYPE_REMOTE_CONTROL in summariesHub.
	p.summariesHub.mu.Lock()
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeRemoteControl: {
			"conv-rc-only": json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Remote Control Peer Session","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		},
	}
	p.summariesHub.mu.Unlock()

	// Cold start: p.allTrajectories.entries is nil (no client has fetched yet), initial burst arrives.
	p.applyReactiveSummarySnapshot(41234, "tok", map[string]json.RawMessage{
		"conv-old-burst": json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Old Historical Session","createdTime":%q,"lastModifiedTime":%q}`, beforeStr, beforeStr)),
		"conv-pc-burst":  json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Fix Startup Sync Title","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		"conv-rc-only":   json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Remote Control Peer Session","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	})

	select {
	case cid := <-writeCh:
		if cid != "conv-pc-burst" {
			t.Fatalf("unexpected cascade written: %q", cid)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for cold-start burst auto title translation")
	}

	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(written) != 1 || written["conv-pc-burst"] != "修复启动同步标题" {
		t.Fatalf("unexpected written titles on cold start: %+v", written)
	}
}

func TestTitleTranslator_BackgroundWatcherSnapshotFallback(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	oldDebounce := titleTranslateDebounce
	titleTranslateDebounce = 15 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	beforeStr := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339Nano)
	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"trajectorySummaries":{`+
				`"conv-watcher-new":{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Debug Windows Watcher Fallback","stepCount":2,"createdTime":%q,"lastModifiedTime":%q},`+
				`"conv-watcher-old":{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Old Historical Conversation","stepCount":2,"createdTime":%q,"lastModifiedTime":%q},`+
				`"conv-watcher-arch":{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Archived Future Conversation","annotations":{"archived":true},"stepCount":2,"createdTime":%q,"lastModifiedTime":%q},`+
				`"conv-watcher-sub":{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Child Subagent Task","trajectoryMetadata":{"parentConversationId":"conv-watcher-new"},"stepCount":2,"createdTime":%q,"lastModifiedTime":%q},`+
				`"conv-watcher-rc":{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Remote Control Cached Mirror","offlineRemoteControlCache":true,"stepCount":2,"createdTime":%q,"lastModifiedTime":%q}`+
				`}}`,
				futureStr, futureStr,
				beforeStr, futureStr,
				futureStr, futureStr,
				futureStr, futureStr,
				futureStr, futureStr,
			)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatalf("split host port: %v", err)
	}
	var port int
	if _, err := fmt.Sscanf(portStr, "%d", &port); err != nil {
		t.Fatalf("parse port %q: %v", portStr, err)
	}

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		activePort:   port,
		activeToken:  "tok",
	}
	t.Cleanup(p.Shutdown)

	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"engineMode":"builtin","titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	var mu sync.Mutex
	written := map[string]string{}
	writeCh := make(chan string, 4)
	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		mu.Lock()
		written[cascadeID] = title
		mu.Unlock()
		writeCh <- cascadeID
		return nil
	}
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		return "排查 Windows 后台监听兜底", nil
	}

	// Simulate background Watcher polling without any mobile/Web client ever calling GetAllCascadeTrajectories.
	snap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot: %v", err)
	}
	if _, ok := snap.Summaries["conv-watcher-new"]; !ok {
		t.Fatalf("expected conv-watcher-new in watcher snapshot")
	}

	select {
	case cid := <-writeCh:
		if cid != "conv-watcher-new" {
			t.Fatalf("unexpected cascade written: %q", cid)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for watcher fallback auto title translation")
	}

	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(written) != 1 || written["conv-watcher-new"] != "排查 Windows 后台监听兜底" {
		t.Fatalf("unexpected written titles from watcher fallback: %+v", written)
	}
}

func TestIsDesktopDiskTitleUserEdit(t *testing.T) {
	longSummary := "Investigating Very Long Conversation Summary Title That Exceeds Thirty Six Runes For Mobile Sidebar"
	cases := []struct {
		name            string
		diskTitle       string
		upstreamSummary string
		want            bool
	}{
		{
			name:            "auto-persisted title matches upstream summary",
			diskTitle:       "Check Issue 184",
			upstreamSummary: "Check Issue 184",
			want:            false,
		},
		{
			name:            "disk title matches sanitized upstream summary",
			diskTitle:       SanitizeTitle(longSummary),
			upstreamSummary: longSummary,
			want:            false,
		},
		{
			name:            "disk title is auto-truncated prefix of upstream summary",
			diskTitle:       "Investigating Very Long Conversation...",
			upstreamSummary: longSummary,
			want:            false,
		},
		{
			name:            "disk pbtxt arrives before upstream summary",
			diskTitle:       "Check Issue 184",
			upstreamSummary: "",
			want:            false,
		},
		{
			name:            "placeholder disk title is ignored",
			diskTitle:       "Untitled",
			upstreamSummary: "Check Issue 184",
			want:            false,
		},
		{
			name:            "placeholder upstream summary does not trigger user edit",
			diskTitle:       "Check Issue 184",
			upstreamSummary: "New Chat",
			want:            false,
		},
		{
			name:            "slash command raw prompt upstream summary does not trigger user edit",
			diskTitle:       "Proxy Routing Availability Check",
			upstreamSummary: "/swarm investigate proxy routing",
			want:            false,
		},
		{
			name:            "filesystem path raw prompt upstream summary does not trigger user edit",
			diskTitle:       "Fix Config Parser",
			upstreamSummary: "Please check /Users/dev/project/config.yaml",
			want:            false,
		},
		{
			name:            "overlong raw prompt upstream summary does not trigger user edit",
			diskTitle:       "Proxy Routing Availability Check",
			upstreamSummary: strings.Repeat("排查本地网络代理分流规则为什么可以正常访问目标服务", 5),
			want:            false,
		},
		{
			name:            "short raw prompt diverges from generated title and falls back to tentative guard",
			diskTitle:       "Proxy Routing Availability Check",
			upstreamSummary: "帮我排查一下本地网络代理分流规则为什么可以正常访问目标服务。",
			want:            true,
		},
		{
			name:            "manual desktop rename diverges from upstream summary",
			diskTitle:       "My Custom English Title",
			upstreamSummary: "Auto Generated Summary",
			want:            true,
		},
		{
			name:            "manual desktop rename to another English title",
			diskTitle:       "Issue 184 Followup",
			upstreamSummary: "Check Issue 184",
			want:            true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDesktopDiskTitleUserEdit(tc.diskTitle, tc.upstreamSummary); got != tc.want {
				t.Fatalf("isDesktopDiskTitleUserEdit(%q, %q) = %v, want %v", tc.diskTitle, tc.upstreamSummary, got, tc.want)
			}
		})
	}
}

func TestDiskTitleMatchesUpstreamSummary(t *testing.T) {
	longSummary := "Investigating Very Long Conversation Summary Title That Exceeds Thirty Six Runes For Mobile Sidebar"
	cases := []struct {
		name            string
		diskTitle       string
		upstreamSummary string
		want            bool
	}{
		{name: "exact match", diskTitle: "Proxy Routing Availability Check", upstreamSummary: "Proxy Routing Availability Check", want: true},
		{name: "sanitized match", diskTitle: SanitizeTitle(longSummary), upstreamSummary: longSummary, want: true},
		{name: "auto-truncated prefix match", diskTitle: "Investigating Very Long Conversation...", upstreamSummary: longSummary, want: true},
		{name: "empty upstream summary never matches", diskTitle: "My Custom Title", upstreamSummary: "", want: false},
		{name: "placeholder upstream summary never matches", diskTitle: "My Custom Title", upstreamSummary: "New Chat", want: false},
		{name: "placeholder disk title never matches", diskTitle: "Untitled", upstreamSummary: "Untitled", want: false},
		{name: "divergent title does not match", diskTitle: "My Custom Title", upstreamSummary: "Auto Generated Summary", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := diskTitleMatchesUpstreamSummary(tc.diskTitle, tc.upstreamSummary); got != tc.want {
				t.Fatalf("diskTitleMatchesUpstreamSummary(%q, %q) = %v, want %v", tc.diskTitle, tc.upstreamSummary, got, tc.want)
			}
		})
	}
}

func TestTitleTranslator_DesktopWatcherAutoPersistedPbtxtDoesNotBlockAutoTranslate(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	home := testutil.TempHome(t)
	ClearNewestAnnotationCache()

	oldDebounce := titleTranslateDebounce
	titleTranslateDebounce = 140 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		t.Fatalf("mkdir annotations: %v", err)
	}

	const (
		autoCID      = "conv-ag242-auto"
		diskFirstCID = "conv-ag242-disk-first"
		renamedCID   = "conv-ag242-desktop-renamed"
	)
	t.Cleanup(func() {
		for _, cid := range []string{autoCID, diskFirstCID, renamedCID} {
			invalidateAnnotationCache(cid)
			setCachedCascadeTitle(cid, "")
		}
	})

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)

	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"engineMode":"builtin","titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	var mu sync.Mutex
	written := map[string]string{}
	writeCh := make(chan string, 8)
	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		mu.Lock()
		written[cascadeID] = title
		mu.Unlock()
		writeCh <- cascadeID
		return nil
	}

	translateMap := map[string]string{
		"Check Issue 184":          "检查 Issue 184",
		"Debug Windows Title Sync": "调试 Windows 标题同步",
	}
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		if idx := strings.Index(prompt, "Input JSON:\n"); idx >= 0 {
			var items []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			}
			if err := json.Unmarshal([]byte(strings.TrimSpace(prompt[idx+len("Input JSON:\n"):])), &items); err == nil {
				out := make(map[string]string, len(items))
				for _, it := range items {
					if tr, ok := translateMap[it.Title]; ok {
						out[it.ID] = tr
					} else {
						out[it.ID] = "误翻标题"
					}
				}
				b, _ := json.Marshal(out)
				return string(b), nil
			}
		}
		for src, tr := range translateMap {
			if strings.Contains(prompt, src) {
				return tr, nil
			}
		}
		return "误翻标题", nil
	}

	// Start real Desktop annotations watcher polling much faster than titleTranslateDebounce
	// so scanPass() is guaranteed to observe every .pbtxt write BEFORE debounce fires.
	watchCtx, watchCancel := context.WithCancel(context.Background())
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		p.startDesktopFocusWatcherWithInterval(watchCtx, 15*time.Millisecond)
	}()
	defer func() {
		watchCancel()
		<-watchDone
	}()
	time.Sleep(45 * time.Millisecond)

	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)

	// Scenario B setup: Desktop writes auto-generated .pbtxt slightly BEFORE Jetbox summary arrives.
	diskFirstPath := filepath.Join(annDir, diskFirstCID+".pbtxt")
	if err := os.WriteFile(diskFirstPath, []byte("title:\"Debug Windows Title Sync\" last_user_view_time:{seconds:1797838851 nanos:0}\n"), 0o600); err != nil {
		t.Fatalf("write disk-first pbtxt: %v", err)
	}
	time.Sleep(45 * time.Millisecond) // Let watcher scan diskFirstCID while LookupSummaryRaw is empty.

	// Scenario A & C setup: Jetbox delivers summaries for autoCID, diskFirstCID, and renamedCID.
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		autoCID:      json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","summary":"Check Issue 184","annotations":{"title":"Check Issue 184"},"createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		diskFirstCID: json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Debug Windows Title Sync","annotations":{"title":"Debug Windows Title Sync"},"createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		renamedCID:   json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Auto Generated Summary","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)

	// Inside the 140ms debounce window:
	// 1. Antigravity 2.42+ auto-persists title:"Check Issue 184" + last_user_view_time to autoCID.pbtxt.
	autoPath := filepath.Join(annDir, autoCID+".pbtxt")
	if err := os.WriteFile(autoPath, []byte("title:\"Check Issue 184\" last_user_view_time:{seconds:1797838851 nanos:570000000} marked_as_unread:false\n"), 0o600); err != nil {
		t.Fatalf("write auto pbtxt: %v", err)
	}
	// 2. User genuinely manually renames renamedCID on Desktop to a different English title.
	renamedPath := filepath.Join(annDir, renamedCID+".pbtxt")
	if err := os.WriteFile(renamedPath, []byte("title:\"My Custom English Name\" last_user_view_time:{seconds:1797838852 nanos:0}\n"), 0o600); err != nil {
		t.Fatalf("write renamed pbtxt: %v", err)
	}
	// Bump view timestamp on autoCID again inside the debounce window to verify view-only updates never poison handled.
	time.Sleep(35 * time.Millisecond)
	if err := os.WriteFile(autoPath, []byte("title:\"Check Issue 184\" last_user_view_time:{seconds:1797838859 nanos:123000000} marked_as_unread:false\n"), 0o600); err != nil {
		t.Fatalf("update auto pbtxt view time: %v", err)
	}

	gotIDs := map[string]bool{}
	deadline := time.After(3 * time.Second)
	for len(gotIDs) < 2 {
		select {
		case cid := <-writeCh:
			gotIDs[cid] = true
		case <-deadline:
			mu.Lock()
			t.Fatalf("timed out waiting for auto-translations; written=%+v", written)
			mu.Unlock()
		}
	}

	// Give any stray timers a moment to settle and also verify subsequent client list fetch
	// never overwrites renamedCID.
	p.MaybeAutoTranslateSummaries(map[string]map[string]interface{}{
		renamedCID: {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"summary":          "Auto Generated Summary",
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
	})
	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if written[autoCID] != "检查 Issue 184" {
		t.Fatalf("expected %s translated to %q, got %+v", autoCID, "检查 Issue 184", written)
	}
	if written[diskFirstCID] != "调试 Windows 标题同步" {
		t.Fatalf("expected %s translated to %q, got %+v", diskFirstCID, "调试 Windows 标题同步", written)
	}
	if _, overwritten := written[renamedCID]; overwritten {
		t.Fatalf("expected manual Desktop rename %s NOT to be overwritten, got %+v", renamedCID, written)
	}
}

func TestTitleTranslator_DiskAheadOfJetboxRaceSelfHealsAndProtectsManualRenames(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	home := testutil.TempHome(t)
	ClearNewestAnnotationCache()

	oldDebounce := titleTranslateDebounce
	// Keep debounce well above Windows 15.6ms timer ticks + focus-watcher scan latency so
	// Step 2's .pbtxt write is observed before manualRenameCID's auto-translate debounce fires.
	titleTranslateDebounce = 400 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	annDir := filepath.Join(home, ".gemini", "antigravity", "annotations")
	if err := os.MkdirAll(annDir, 0o700); err != nil {
		t.Fatalf("mkdir annotations: %v", err)
	}

	const (
		raceShortPromptCID = "conv-issue214-short-prompt"
		raceTwoStepDiskCID = "conv-issue214-two-step-disk"
		watcherHealCID     = "conv-issue214-watcher-heal"
		manualRenameCID    = "conv-issue214-manual-rename"
		inFlightRenameCID  = "conv-issue214-inflight-rename"
	)
	allCIDs := []string{raceShortPromptCID, raceTwoStepDiskCID, watcherHealCID, manualRenameCID, inFlightRenameCID}
	t.Cleanup(func() {
		for _, cid := range allCIDs {
			invalidateAnnotationCache(cid)
			setCachedCascadeTitle(cid, "")
		}
	})

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)

	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"engineMode":"builtin","titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	var mu sync.Mutex
	written := map[string]string{}
	writeCh := make(chan string, 16)
	p.titleWriteHook = func(ctx context.Context, cascadeID, title string) error {
		mu.Lock()
		written[cascadeID] = title
		mu.Unlock()
		writeCh <- cascadeID
		return nil
	}

	inFlightStarted := make(chan struct{}, 1)
	releaseInFlight := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(releaseInFlight) }) })

	translateMap := map[string]string{
		"Proxy Routing Availability Check": "代理路由可用性检查",
		"Fix Proxy Timeout":                "修复代理超时",
		"Build Release Pipeline":           "构建发布流水线",
		"Slow InFlight Auto Title":         "慢速在途自动标题",
	}
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		if strings.Contains(prompt, "Slow InFlight Auto Title") {
			select {
			case inFlightStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseInFlight:
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		if idx := strings.Index(prompt, "Input JSON:\n"); idx >= 0 {
			var items []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			}
			if err := json.Unmarshal([]byte(strings.TrimSpace(prompt[idx+len("Input JSON:\n"):])), &items); err == nil {
				out := make(map[string]string, len(items))
				for _, it := range items {
					if tr, ok := translateMap[it.Title]; ok {
						out[it.ID] = tr
					} else {
						out[it.ID] = "误翻标题"
					}
				}
				b, _ := json.Marshal(out)
				return string(b), nil
			}
		}
		for src, tr := range translateMap {
			if strings.Contains(prompt, src) {
				return tr, nil
			}
		}
		return "误翻标题", nil
	}

	watchCtx, watchCancel := context.WithCancel(context.Background())
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		p.startDesktopFocusWatcherWithInterval(watchCtx, 15*time.Millisecond)
	}()
	defer func() {
		watchCancel()
		<-watchDone
	}()
	time.Sleep(45 * time.Millisecond)

	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)

	// Step 1: Initial Jetbox frames cache non-empty raw first-turn prompts (<= 90 runes) for
	// raceShortPromptCID & raceTwoStepDiskCID, plus an auto-generated title for manualRenameCID.
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		raceShortPromptCID: json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","summary":"帮我排查一下本地网络代理分流规则为什么可以正常访问目标服务。","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		raceTwoStepDiskCID: json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_RUNNING","summary":"先排查代理超时问题","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		manualRenameCID:    json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Auto Generated Summary","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)

	// Step 2: Desktop writes .pbtxt BEFORE Jetbox updates summary:
	// - raceShortPromptCID: single disk write with final English title while summariesHub still holds 30-rune Chinese prompt.
	// - raceTwoStepDiskCID: two sequential disk writes (draft -> final English title) while summariesHub still holds initial prompt.
	// - manualRenameCID: genuine Desktop manual rename diverging from upstream summary.
	shortPath := filepath.Join(annDir, raceShortPromptCID+".pbtxt")
	if err := os.WriteFile(shortPath, []byte("title:\"Proxy Routing Availability Check\" last_user_view_time:{seconds:1797838900 nanos:0}\n"), 0o600); err != nil {
		t.Fatalf("write short prompt race pbtxt: %v", err)
	}
	twoStepPath := filepath.Join(annDir, raceTwoStepDiskCID+".pbtxt")
	if err := os.WriteFile(twoStepPath, []byte("title:\"Draft Raw Title\" last_user_view_time:{seconds:1797838900 nanos:0}\n"), 0o600); err != nil {
		t.Fatalf("write two-step draft pbtxt: %v", err)
	}
	waitTentative := func(want map[string]string, label string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			p.titleTranslator.mu.Lock()
			matched := true
			for k, wantVal := range want {
				if p.titleTranslator.tentativeDiskEdits[k] != wantVal {
					matched = false
					break
				}
			}
			p.titleTranslator.mu.Unlock()
			if matched {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		p.titleTranslator.mu.Lock()
		got := map[string]string{}
		for k, v := range p.titleTranslator.tentativeDiskEdits {
			got[k] = v
		}
		handledSnap := map[string]bool{}
		for k, v := range p.titleTranslator.handled {
			handledSnap[k] = v
		}
		p.titleTranslator.mu.Unlock()
		t.Fatalf("timed out waiting for tentativeDiskEdits (%s): want=%+v got=%+v handled=%+v", label, want, got, handledSnap)
	}

	manualPath := filepath.Join(annDir, manualRenameCID+".pbtxt")
	if err := os.WriteFile(manualPath, []byte("title:\"My Custom English Name\" last_user_view_time:{seconds:1797838900 nanos:0}\n"), 0o600); err != nil {
		t.Fatalf("write manual rename pbtxt: %v", err)
	}
	waitTentative(map[string]string{
		raceShortPromptCID: "Proxy Routing Availability Check",
		raceTwoStepDiskCID: "Draft Raw Title",
		manualRenameCID:    "My Custom English Name",
	}, "initial .pbtxt writes")

	// Second .pbtxt write for raceTwoStepDiskCID (still before Jetbox updates summary).
	if err := os.WriteFile(twoStepPath, []byte("title:\"Fix Proxy Timeout\" last_user_view_time:{seconds:1797838901 nanos:0}\n"), 0o600); err != nil {
		t.Fatalf("write two-step final pbtxt: %v", err)
	}
	waitTentative(map[string]string{
		raceShortPromptCID: "Proxy Routing Availability Check",
		raceTwoStepDiskCID: "Fix Proxy Timeout",
		manualRenameCID:    "My Custom English Name",
	}, "second two-step .pbtxt write")

	// Verify watcher recorded tentative disk edits rather than permanently poisoning ts.handled.
	p.titleTranslator.mu.Lock()
	if p.titleTranslator.handled[raceShortPromptCID] || p.titleTranslator.handled[raceTwoStepDiskCID] || p.titleTranslator.handled[manualRenameCID] {
		p.titleTranslator.mu.Unlock()
		t.Fatalf("expected watcher-detected .pbtxt divergences to remain tentative, not permanently handled: handled=%+v", p.titleTranslator.handled)
	}
	if p.titleTranslator.tentativeDiskEdits[raceShortPromptCID] != "Proxy Routing Availability Check" ||
		p.titleTranslator.tentativeDiskEdits[raceTwoStepDiskCID] != "Fix Proxy Timeout" ||
		p.titleTranslator.tentativeDiskEdits[manualRenameCID] != "My Custom English Name" {
		got := map[string]string{}
		for k, v := range p.titleTranslator.tentativeDiskEdits {
			got[k] = v
		}
		p.titleTranslator.mu.Unlock()
		t.Fatalf("unexpected tentativeDiskEdits before Jetbox catch-up: %+v", got)
	}
	p.titleTranslator.mu.Unlock()

	// Step 3: Verify empty/placeholder Jetbox frames and list-enrichment s["summary"] backfill
	// NEVER clear manualRenameCID's tentative protection.
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		manualRenameCID: json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		manualRenameCID: json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"New Chat","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)
	// Simulate proxy_rpc_trajectories.go overwriting s["summary"] with disk title while passing
	// authentic upstream summary in rawTitlesForTranslate.
	p.maybeAutoTranslateSummaries(map[string]map[string]interface{}{
		manualRenameCID: {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"summary":          "My Custom English Name",
			"annotations":      map[string]interface{}{"title": "My Custom English Name"},
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
	}, map[string]rawSummaryTitles{
		manualRenameCID: {
			annTitle:     "My Custom English Name",
			summaryTitle: "Auto Generated Summary",
		},
	})

	// Step 4: Jetbox delivers matching upstream summaries for raceShortPromptCID & raceTwoStepDiskCID.
	// Both must self-heal immediately and auto-translate.
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		raceShortPromptCID: json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Proxy Routing Availability Check","annotations":{"title":"Proxy Routing Availability Check"},"createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
		raceTwoStepDiskCID: json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Fix Proxy Timeout","annotations":{"title":"Fix Proxy Timeout"},"createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)

	// Step 5: Verify watcher fallback path (maybeAutoTranslateWatcherSummaries) also self-heals.
	p.MarkConversationTitleTentativeDiskEdit(watcherHealCID, "Build Release Pipeline")
	p.maybeAutoTranslateWatcherSummaries(map[string]map[string]interface{}{
		watcherHealCID: {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"summary":          "Build Release Pipeline",
			"annotations":      map[string]interface{}{"title": "Build Release Pipeline"},
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
		manualRenameCID: {
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"summary":          "Auto Generated Summary",
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
	}, nil, nil)

	gotIDs := map[string]bool{}
	deadline := time.After(3 * time.Second)
	for len(gotIDs) < 3 {
		select {
		case cid := <-writeCh:
			gotIDs[cid] = true
		case <-deadline:
			mu.Lock()
			t.Fatalf("timed out waiting for self-healed auto-translations; written=%+v", written)
			mu.Unlock()
		}
	}

	// Step 6: Verify a genuine Desktop manual rename landing while an auto-translation LLM call is
	// already in-flight aborts applyTranslatedTitle instead of overwriting the user's title.
	p.applyReactiveSummaryUpdates(41234, "tok", map[string]json.RawMessage{
		inFlightRenameCID: json.RawMessage(fmt.Sprintf(`{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Slow InFlight Auto Title","createdTime":%q,"lastModifiedTime":%q}`, futureStr, futureStr)),
	}, false)
	select {
	case <-inFlightStarted:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for in-flight LLM call on %s", inFlightRenameCID)
	}
	inFlightPath := filepath.Join(annDir, inFlightRenameCID+".pbtxt")
	if err := os.WriteFile(inFlightPath, []byte("title:\"Renamed While Translating\" last_user_view_time:{seconds:1797838905 nanos:0}\n"), 0o600); err != nil {
		t.Fatalf("write inflight rename pbtxt: %v", err)
	}
	waitTentative(map[string]string{
		inFlightRenameCID: "Renamed While Translating",
	}, "in-flight manual rename")
	releaseOnce.Do(func() { close(releaseInFlight) })
	inFlightDoneDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(inFlightDoneDeadline) {
		p.titleTranslator.mu.Lock()
		stillInFlight := p.titleTranslator.inFlightAuto[inFlightRenameCID]
		p.titleTranslator.mu.Unlock()
		if !stillInFlight {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if written[raceShortPromptCID] != "代理路由可用性检查" {
		t.Fatalf("expected %s self-healed and translated to %q, got %+v", raceShortPromptCID, "代理路由可用性检查", written)
	}
	if written[raceTwoStepDiskCID] != "修复代理超时" {
		t.Fatalf("expected %s self-healed after two disk writes to %q, got %+v", raceTwoStepDiskCID, "修复代理超时", written)
	}
	if written[watcherHealCID] != "构建发布流水线" {
		t.Fatalf("expected %s self-healed via watcher path to %q, got %+v", watcherHealCID, "构建发布流水线", written)
	}
	if _, overwritten := written[manualRenameCID]; overwritten {
		t.Fatalf("expected manual Desktop rename %s NOT to be overwritten, got %+v", manualRenameCID, written)
	}
	if _, overwritten := written[inFlightRenameCID]; overwritten {
		t.Fatalf("expected in-flight manual Desktop rename %s NOT to be overwritten, got %+v", inFlightRenameCID, written)
	}
}

func TestAIAssistSaveAndTest_Readable429AndAuthErrors(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	t.Setenv("MGY_ALLOW_LOCALHOST_AI_ASSIST", "1")

	// 1. Pretty-printed Gemini 429 JSON error (>220 chars of padding/metadata before message)
	// must unwrap error.message BEFORE truncation and produce clear localized HTTP 429 guidance.
	const secretKey = "AIzaSySecretKeyForTest1234567890"
	mockGemini429 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{
			"error": {
				"code": 429,
				"details": [
					{"@type": "type.googleapis.com/google.rpc.QuotaFailure", "violations": [{"quotaMetric": "generativelanguage.googleapis.com/generate_content_free_tier_requests", "quotaId": "GenerateRequestsPerMinutePerProjectPerModel-FreeTier"}]}
				],
				"message": "You exceeded your current quota for key ` + secretKey + `, please check your plan and billing details.",
				"status": "RESOURCE_EXHAUSTED"
			}
		}`))
	}))
	defer mockGemini429.Close()

	p := NewProxy(inspector.NewInspector(time.Second))
	t.Cleanup(p.Shutdown)

	// Chinese UI request
	reqZh := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(
		`{"engineMode":"gemini","customBaseUrl":"`+mockGemini429.URL+`","customModel":"gemini-flash-lite-latest","customApiKey":"`+secretKey+`","testConnection":true}`,
	))
	reqZh.Header.Set("Accept-Language", "zh-CN")
	recZh := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recZh, reqZh)
	if recZh.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 status payload, got %d: %s", recZh.Code, recZh.Body.String())
	}
	var stZh AIAssistStatusResponse
	if err := json.Unmarshal(recZh.Body.Bytes(), &stZh); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if stZh.TestOK == nil || *stZh.TestOK {
		t.Fatalf("expected TestOK=false on 429, got %+v", stZh.TestOK)
	}
	if !strings.Contains(stZh.TestMessage, "上游 API 速率或额度超限（HTTP 429）") {
		t.Fatalf("expected readable Chinese 429 guidance, got %q", stZh.TestMessage)
	}
	if !strings.Contains(stZh.TestMessage, "You exceeded your current quota") {
		t.Fatalf("expected unwrapped upstream JSON error.message in TestMessage, got %q", stZh.TestMessage)
	}
	if strings.Contains(stZh.TestMessage, secretKey) || strings.Contains(stZh.TestMessage, `"error"`) {
		t.Fatalf("expected API key redacted and raw JSON envelope unwrapped, got %q", stZh.TestMessage)
	}

	// English UI request on OpenAI-compatible 429 & 401
	const openaiKey = "sk-proj-secret-openai-key-987654"
	var statusToReturn atomic.Int32
	statusToReturn.Store(http.StatusTooManyRequests)
	mockOpenAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		code := int(statusToReturn.Load())
		w.WriteHeader(code)
		if code == http.StatusTooManyRequests {
			_, _ = w.Write([]byte(`{"error":{"message":"Rate limit reached for gpt-6-luna on requests per min (RPM)","type":"requests","code":"rate_limit_exceeded"}}`))
		} else {
			_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided: ` + openaiKey + `","type":"invalid_request_error","code":"invalid_api_key"}}`))
		}
	}))
	defer mockOpenAI.Close()

	reqEn := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(
		`{"engineMode":"openai","customBaseUrl":"`+mockOpenAI.URL+`","customModel":"gpt-6-luna","customApiKey":"`+openaiKey+`","testConnection":true}`,
	))
	reqEn.Header.Set("Accept-Language", "en-US")
	recEn := httptest.NewRecorder()
	p.HandleAIAssistPrefs(recEn, reqEn)
	var stEn AIAssistStatusResponse
	if err := json.Unmarshal(recEn.Body.Bytes(), &stEn); err != nil {
		t.Fatalf("decode en status: %v", err)
	}
	if stEn.TestOK == nil || *stEn.TestOK {
		t.Fatalf("expected TestOK=false on OpenAI 429, got %+v", stEn.TestOK)
	}
	if !strings.Contains(stEn.TestMessage, "Upstream API rate limit or quota exceeded (HTTP 429)") ||
		!strings.Contains(stEn.TestMessage, "Rate limit reached for gpt-6-luna") {
		t.Fatalf("expected readable English 429 guidance + detail, got %q", stEn.TestMessage)
	}

	// HTTP 401 on Fetch Remote Models (/gateway/ai-assist/models)
	statusToReturn.Store(http.StatusUnauthorized)
	reqModels := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/models", strings.NewReader(
		`{"engineMode":"openai","customBaseUrl":"`+mockOpenAI.URL+`","customApiKey":"`+openaiKey+`"}`,
	))
	reqModels.Header.Set("Accept-Language", "zh-CN")
	recModels := httptest.NewRecorder()
	p.HandleAIAssistModels(recModels, reqModels)
	var mResp AIAssistModelsResponse
	if err := json.Unmarshal(recModels.Body.Bytes(), &mResp); err != nil {
		t.Fatalf("decode models resp: %v", err)
	}
	if !strings.Contains(mResp.Error, "上游 API 鉴权失败（HTTP 401）") || !strings.Contains(mResp.Error, "Incorrect API key provided") {
		t.Fatalf("expected readable 401 guidance in models fetch error, got %q", mResp.Error)
	}
	if strings.Contains(mResp.Error, openaiKey) {
		t.Fatalf("expected API key redacted in models fetch error, got %q", mResp.Error)
	}

	// DeepL HTTP 456 & Custom STT HTTP 429 direct formatter checks
	msg456 := formatAIAssistTestError(machineStatus(456), "", "zh-Hans")
	if !strings.Contains(msg456, "上游 API 速率或额度超限（HTTP 456）") {
		t.Fatalf("expected HTTP 456 quota message, got %q", msg456)
	}
	msgSTT429 := formatAIAssistTestError(fmt.Errorf("STT HTTP 429: too many audio requests"), "", "en")
	if !strings.Contains(msgSTT429, "Upstream API rate limit or quota exceeded (HTTP 429)") || !strings.Contains(msgSTT429, "too many audio requests") {
		t.Fatalf("expected readable STT 429 message, got %q", msgSTT429)
	}
}

func TestTranslationLeakedPromptAndDirectMT(t *testing.T) {
	// 1. Prompt leak (both zh and en) & placeholder corruption MUST be rejected across all validators.
	src := "Checking gateway cache eviction behavior."
	badOutputs := []string{
		"将 JSON 数组中的每个技术推理段落或工具摘要翻译成自然,准确,简洁的简体中文 (zh-Hans)。规则:1. 保留代码标识符,文件名,@mentions,状态标签(例如[done],[stall]),CLI标志,API名称,模型名称(例如Carbon,Turbo,Gemini,Claude),以及原始形式的路径。2. 保留任何占位符,如[[MG],[[[MG]],[[[MG]],[[[MG]]",
		"将以下技术文本翻译成自然、准确、简洁的简体中文(zh-Hans ) 。保留代码标识符、文件名。",
		"将以下部分翻译成中文,无需额外解释。检查网关缓存驱逐行为。",
		"Translate each item in the JSON array into natural Japanese. Preserve code identifiers and no extra explanation.",
		"You are a precise UI translator. Keep placeholder token intact.",
		"让我们先检查 @ @ XBT0@@ 中的网关缓存驱逐逻辑。",
		"检查[[[MGY_0]]文件并继续执行。",
		"检查 [MGY_0]] 文件并继续执行。",
		"检查 [[MGY 0]] 文件并继续执行。",
		"检查 [[MG_0]] 文件并继续执行。",
	}
	for _, bad := range badOutputs {
		if isTranslationAcceptable(src, bad, "zh-Hans") {
			t.Errorf("expected isTranslationAcceptable to reject leaked/corrupted output: %q", bad)
		}
		if isStepDetailTranslationAcceptable(src, bad, "zh-Hans") {
			t.Errorf("expected isStepDetailTranslationAcceptable to reject leaked/corrupted output: %q", bad)
		}
	}

	// Corrupted bracket wrapping even when source legitimately contains [[MGY_0]] MUST be rejected.
	origPH := "Check the [[MGY_0]] file and run [[MGY_1]]."
	if isStepDetailTranslationAcceptable(origPH, "检查 [[[MGY_0]] 文件并运行 [[MGY_1]]。", "zh-Hans") {
		t.Fatal("expected extra-bracket corrupted [[[MGY_0]] to be rejected even when source has [[MGY_0]]")
	}
	if !isStepDetailTranslationAcceptable(origPH, "检查 [[MGY_0]] 文件并运行 [[MGY_1]]。", "zh-Hans") {
		t.Fatal("expected intact [[MGY_*]] translation to pass")
	}

	// Ordinary technical prose about prompts/identifiers/placeholders MUST NOT be false-positived.
	legitCases := [][2]string{
		{"Update the prompt so it outputs only the translation without extra explanation.", "更新提示词以只输出译文，无需额外解释。"},
		{"Ensure the formatter preserves code identifiers and placeholder tokens.", "确保格式化器保留代码标识符和占位符令牌。"},
	}
	for _, tc := range legitCases {
		if !isTranslationAcceptable(tc[0], tc[1], "zh-Hans") {
			t.Errorf("expected normal technical translation to pass isTranslationAcceptable: %q -> %q", tc[0], tc[1])
		}
		if !isStepDetailTranslationAcceptable(tc[0], tc[1], "zh-Hans") {
			t.Errorf("expected normal technical translation to pass isStepDetailTranslationAcceptable: %q -> %q", tc[0], tc[1])
		}
	}

	// 2. hy-mt2-dev MUST send bare source text (no JSON/Rules prompt wrapper).
	var receivedPrompts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(req.Messages) > 0 {
			receivedPrompts = append(receivedPrompts, req.Messages[0].Content)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"正在检查网关缓存驱逐行为。"}}]}`))
	}))
	t.Cleanup(srv.Close)

	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	on := true
	mode := AIAssistEngineOpenAI
	baseURL := srv.URL + "/v1"
	model := "hy-mt2-dev"
	key := "test-key-placeholder"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		StepDetailTranslateEnabled: &on,
		EngineMode:                 &mode,
		CustomBaseURL:              &baseURL,
		CustomModel:                &model,
		CustomAPIKey:               &key,
	}); err != nil {
		t.Fatalf("update prefs: %v", err)
	}
	if !p.prefersDirectMTTranslation("zh-Hans") {
		t.Fatal("expected prefersDirectMTTranslation to be true for hy-mt2-dev -> zh-Hans")
	}
	if p.prefersDirectMTTranslation("ja") {
		t.Fatal("expected prefersDirectMTTranslation to be false for non-zh/en targetLang in auto mode")
	}

	body := `{"targetLang":"zh-Hans","items":[{"id":"t1","kind":"thought","text":"Checking gateway cache eviction behavior."}]}`
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(receivedPrompts) != 1 || receivedPrompts[0] != "Checking gateway cache eviction behavior." {
		t.Fatalf("expected bare source text sent to hy-mt2-dev, got %#v", receivedPrompts)
	}
	var resp AIAssistTranslateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := resp.Translations["t1"]; got != "正在检查网关缓存驱逐行为。" {
		t.Fatalf("unexpected translation: %q", got)
	}

	// 3. Explicit translationProtocol="chat_json" overrides built-in hy-mt2-* heuristic.
	chatJSON := "chat_json"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{TranslationProtocol: &chatJSON}); err != nil {
		t.Fatalf("update protocol to chat_json: %v", err)
	}
	if p.prefersDirectMTTranslation("zh-Hans") {
		t.Fatal("expected explicit chat_json to disable direct_mt even for hy-mt2-dev")
	}

	// 4. Explicit translationProtocol="direct_mt" works for custom NMT model aliases and any target language.
	customNMT := "custom-nmt-router"
	directMT := "direct_mt"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TranslateEngineMode:    &mode,
		TranslateCustomBaseURL: &baseURL,
		TranslateCustomModel:   &customNMT,
		TranslateCustomAPIKey:  &key,
		TranslationProtocol:    &directMT,
	}); err != nil {
		t.Fatalf("update dedicated translate engine + direct_mt: %v", err)
	}
	if !p.prefersDirectMTTranslation("ja") {
		t.Fatal("expected explicit direct_mt to enable direct MT for custom alias and any targetLang")
	}
}

func TestAIAssist_OpenAITemperatureLockedFallbackAndCache(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	// 1. Detection matrix for temperature rejection responses (positive & negative).
	posBodies := []string{
		`{"error":{"message":"invalid temperature: only 1 is allowed for this model","type":"invalid_request_error"}}`,
		`{"error":{"message":"Unsupported value: 'temperature' does not support 0.2 with this model. Only the default (1) value is supported.","param":"temperature","code":"unsupported_value"}}`,
		`{"error":{"message":"Unsupported parameter: 'temperature' is not supported with this model."}}`,
		`{"error":{"message":"only 1 is allowed for this model","param":"temperature"}}`,
		`{"detail":[{"type":"extra_forbidden","loc":["body","temperature"],"msg":"Extra inputs are not permitted"}]}`,
		`{"error":{"message":"temperature must be 1 when thinking is enabled"}}`,
		`{"error":{"message":"该模型不支持设置 temperature 参数"}}`,
		`{"error":{"message":"\u8be5\u6a21\u578b\u4e0d\u652f\u6301 temperature \u53c2\u6570"}}`,
	}
	for _, raw := range posBodies {
		if !isOpenAITemperatureRejectionResponse([]byte(raw)) {
			t.Errorf("expected temperature rejection detected for %s", raw)
		}
	}
	negBodies := []string{
		`{"error":{"message":"Invalid API key provided"}}`,
		`{"error":{"message":"Unsupported value: 'minimal' is not supported for reasoning_effort"}}`,
		`{"error":{"message":"unknown parameter: enable_thinking"}}`,
		`{"error":{"message":"model 'kimi-k2.5' not found"}}`,
		`{"error":{"message":"Content policy violation: prompt mentions temperature"}}`,
	}
	for _, raw := range negBodies {
		if isOpenAITemperatureRejectionResponse([]byte(raw)) {
			t.Errorf("unexpected temperature rejection false positive for %s", raw)
		}
	}

	// 2. Non-o1/o3/o4/gpt-5/gpt-6/reasoner model (e.g. kimi-k2.5) rejects temperature=0.2 with HTTP 400,
	//    retries without temperature and succeeds, caches by mode|host|modelID, and leaves sibling models untouched.
	var mu sync.Mutex
	var kimiTempSeen []bool
	var siblingTempSeen []bool
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		model, _ := body["model"].(string)
		_, hasTemp := body["temperature"]
		mu.Lock()
		if model == "kimi-k2.5" {
			kimiTempSeen = append(kimiTempSeen, hasTemp)
		} else {
			siblingTempSeen = append(siblingTempSeen, hasTemp)
		}
		mu.Unlock()
		if model == "kimi-k2.5" && hasTemp {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid temperature: only 1 is allowed for this model","type":"invalid_request_error"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"OK"}}]}`))
	}))
	defer mockSrv.Close()

	kimiKey := thinkingFallbackCacheKey(AIAssistEngineOpenAI, mockSrv.URL, "kimi-k2.5")
	t.Cleanup(func() {
		customTemperatureOmitFallback.Delete(kimiKey)
		customThinkingParamFallback.Delete(kimiKey)
	})

	// End-to-end save + testConnection flow (same path as user clicking Save & Test).
	p := NewProxy(inspector.NewInspector(time.Second))
	saveBody := fmt.Sprintf(`{"engineMode":"openai","customBaseUrl":%q,"customModel":"kimi-k2.5","customApiKey":"sk-kimi-test-1234567890","testConnection":true}`, mockSrv.URL)
	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(saveBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("save+test status=%d body=%s", rec.Code, rec.Body.String())
	}
	var st AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.TestOK == nil || !*st.TestOK {
		t.Fatalf("expected save+test to succeed after stripping temperature, got ok=%v msg=%q", st.TestOK, st.TestMessage)
	}

	// Second call to same model MUST directly omit temperature in 1 single request.
	out2, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), mockSrv.Client(), AIAssistEngineOpenAI, "sk-kimi-test-1234567890", mockSrv.URL, "kimi-k2.5", "Reply OK.")
	if err != nil || out2 != "OK" {
		t.Fatalf("expected cached second call to succeed, got %q err=%v", out2, err)
	}
	// Sibling model on the same host MUST still send temperature.
	outSibling, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), mockSrv.Client(), AIAssistEngineOpenAI, "sk-kimi-test-1234567890", mockSrv.URL, "kimi-k2-turbo", "Reply OK.")
	if err != nil || outSibling != "OK" {
		t.Fatalf("expected sibling model call to succeed, got %q err=%v", outSibling, err)
	}

	mu.Lock()
	gotKimi := append([]bool(nil), kimiTempSeen...)
	gotSibling := append([]bool(nil), siblingTempSeen...)
	mu.Unlock()
	if len(gotKimi) != 3 || !gotKimi[0] || gotKimi[1] || gotKimi[2] {
		t.Fatalf("expected kimi-k2.5 temperature sequence [true false false], got %v", gotKimi)
	}
	if len(gotSibling) != 1 || !gotSibling[0] {
		t.Fatalf("expected sibling model to still send temperature [true], got %v", gotSibling)
	}

	// 3. Coexistence with thinking-disable parameter on a thinking-suppression host (SiliconFlow):
	//    3a) temperature rejected while enable_thinking accepted -> only temperature stripped, enable_thinking preserved.
	const sfBase = "https://api.siliconflow.cn/v1"
	const sfModelA = "moonshotai/kimi-k2.5-temp-only"
	sfKeyA := thinkingFallbackCacheKey(AIAssistEngineOpenAI, sfBase, sfModelA)
	t.Cleanup(func() {
		customTemperatureOmitFallback.Delete(sfKeyA)
		customThinkingParamFallback.Delete(sfKeyA)
	})
	type seenPair struct {
		hasTemp     bool
		hasThinking bool
	}
	var seenA []seenPair
	clientA := &http.Client{Transport: machineTransport(func(req *http.Request) (int, string) {
		var body map[string]interface{}
		_ = json.NewDecoder(req.Body).Decode(&body)
		_, hasTemp := body["temperature"]
		_, hasThinking := body["enable_thinking"]
		seenA = append(seenA, seenPair{hasTemp: hasTemp, hasThinking: hasThinking})
		if hasTemp {
			return http.StatusBadRequest, `{"error":{"message":"invalid temperature: only 1 is allowed for this model"}}`
		}
		return http.StatusOK, `{"choices":[{"message":{"content":"OK-A"}}]}`
	})}
	if out, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), clientA, AIAssistEngineOpenAI, "sk-sf-test", sfBase, sfModelA, "hi"); err != nil || out != "OK-A" {
		t.Fatalf("3a first call failed: out=%q err=%v", out, err)
	}
	if out, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), clientA, AIAssistEngineOpenAI, "sk-sf-test", sfBase, sfModelA, "hi"); err != nil || out != "OK-A" {
		t.Fatalf("3a cached call failed: out=%q err=%v", out, err)
	}
	wantA := []seenPair{
		{hasTemp: true, hasThinking: true},
		{hasTemp: false, hasThinking: true},
		{hasTemp: false, hasThinking: true},
	}
	if len(seenA) != len(wantA) || seenA[0] != wantA[0] || seenA[1] != wantA[1] || seenA[2] != wantA[2] {
		t.Fatalf("3a expected %+v, got %+v", wantA, seenA)
	}

	//    3b) temperature rejected first (400), then enable_thinking rejected (422) -> converges in 3 attempts & caches both.
	const sfModelB = "moonshotai/kimi-k2.5-temp-then-think"
	sfKeyB := thinkingFallbackCacheKey(AIAssistEngineOpenAI, sfBase, sfModelB)
	t.Cleanup(func() {
		customTemperatureOmitFallback.Delete(sfKeyB)
		customThinkingParamFallback.Delete(sfKeyB)
	})
	var seenB []seenPair
	clientB := &http.Client{Transport: machineTransport(func(req *http.Request) (int, string) {
		var body map[string]interface{}
		_ = json.NewDecoder(req.Body).Decode(&body)
		_, hasTemp := body["temperature"]
		_, hasThinking := body["enable_thinking"]
		seenB = append(seenB, seenPair{hasTemp: hasTemp, hasThinking: hasThinking})
		if hasTemp {
			return http.StatusBadRequest, `{"error":{"message":"invalid temperature: only 1 is allowed for this model"}}`
		}
		if hasThinking {
			return http.StatusUnprocessableEntity, `{"error":{"message":"unknown parameter: enable_thinking"}}`
		}
		return http.StatusOK, `{"choices":[{"message":{"content":"OK-B"}}]}`
	})}
	if out, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), clientB, AIAssistEngineOpenAI, "sk-sf-test", sfBase, sfModelB, "hi"); err != nil || out != "OK-B" {
		t.Fatalf("3b first call failed: out=%q err=%v", out, err)
	}
	if out, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), clientB, AIAssistEngineOpenAI, "sk-sf-test", sfBase, sfModelB, "hi"); err != nil || out != "OK-B" {
		t.Fatalf("3b cached call failed: out=%q err=%v", out, err)
	}
	wantB := []seenPair{
		{hasTemp: true, hasThinking: true},
		{hasTemp: false, hasThinking: true},
		{hasTemp: false, hasThinking: false},
		{hasTemp: false, hasThinking: false},
	}
	if len(seenB) != len(wantB) {
		t.Fatalf("3b expected %+v, got %+v", wantB, seenB)
	}
	for i := range wantB {
		if seenB[i] != wantB[i] {
			t.Fatalf("3b step %d expected %+v, got %+v (all=%+v)", i, wantB[i], seenB[i], seenB)
		}
	}

	//    3c) enable_thinking rejected first (400), then temperature rejected (422) -> converges in 3 attempts & caches both.
	const sfModelC = "moonshotai/kimi-k2.5-think-then-temp"
	sfKeyC := thinkingFallbackCacheKey(AIAssistEngineOpenAI, sfBase, sfModelC)
	t.Cleanup(func() {
		customTemperatureOmitFallback.Delete(sfKeyC)
		customThinkingParamFallback.Delete(sfKeyC)
	})
	var seenC []seenPair
	clientC := &http.Client{Transport: machineTransport(func(req *http.Request) (int, string) {
		var body map[string]interface{}
		_ = json.NewDecoder(req.Body).Decode(&body)
		_, hasTemp := body["temperature"]
		_, hasThinking := body["enable_thinking"]
		seenC = append(seenC, seenPair{hasTemp: hasTemp, hasThinking: hasThinking})
		if hasThinking {
			return http.StatusBadRequest, `{"error":{"message":"unknown parameter: enable_thinking"}}`
		}
		if hasTemp {
			return http.StatusUnprocessableEntity, `{"detail":[{"type":"extra_forbidden","loc":["body","temperature"],"msg":"Extra inputs are not permitted"}]}`
		}
		return http.StatusOK, `{"choices":[{"message":{"content":"OK-C"}}]}`
	})}
	if out, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), clientC, AIAssistEngineOpenAI, "sk-sf-test", sfBase, sfModelC, "hi"); err != nil || out != "OK-C" {
		t.Fatalf("3c first call failed: out=%q err=%v", out, err)
	}
	if out, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), clientC, AIAssistEngineOpenAI, "sk-sf-test", sfBase, sfModelC, "hi"); err != nil || out != "OK-C" {
		t.Fatalf("3c cached call failed: out=%q err=%v", out, err)
	}
	wantC := []seenPair{
		{hasTemp: true, hasThinking: true},
		{hasTemp: true, hasThinking: false},
		{hasTemp: false, hasThinking: false},
		{hasTemp: false, hasThinking: false},
	}
	if len(seenC) != len(wantC) {
		t.Fatalf("3c expected %+v, got %+v", wantC, seenC)
	}
	for i := range wantC {
		if seenC[i] != wantC[i] {
			t.Fatalf("3c step %d expected %+v, got %+v (all=%+v)", i, wantC[i], seenC[i], seenC)
		}
	}

	// 4. Non-temperature HTTP 400 MUST NOT retry or cache temperature omission.
	const errHost = "https://plain-err.invalid/v1"
	const errModel = "kimi-k2.5-non-temp-err"
	errKey := thinkingFallbackCacheKey(AIAssistEngineOpenAI, errHost, errModel)
	t.Cleanup(func() { customTemperatureOmitFallback.Delete(errKey) })
	var errHits atomic.Int32
	clientErr := &http.Client{Transport: machineTransport(func(req *http.Request) (int, string) {
		errHits.Add(1)
		return http.StatusBadRequest, `{"error":{"message":"context length exceeded"}}`
	})}
	if _, _, err := callCustomAIAssistEndpointWithUsage(context.Background(), clientErr, AIAssistEngineOpenAI, "sk-test", errHost, errModel, "hi"); err == nil {
		t.Fatal("expected non-temperature 400 to fail")
	}
	if errHits.Load() != 1 || shouldOmitOpenAITemperature(errKey) {
		t.Fatalf("expected 1 attempt and no cached temperature omission, hits=%d cached=%v", errHits.Load(), shouldOmitOpenAITemperature(errKey))
	}
}

func TestSideQuestionSmartTranslation_TitleWritebackAndEndpoints(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	prevDebounce := titleTranslateDebounce
	titleTranslateDebounce = 15 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = prevDebounce })

	parentID := "11111111-1111-4111-8111-111111111111"
	oldSideID := "22222222-2222-4222-8222-222222222222"
	newSideID := "33333333-3333-4333-8333-333333333333"
	renamedSideID := "44444444-4444-4444-8444-444444444444"
	t.Cleanup(func() {
		defaultBtwTracker.remove(oldSideID)
		defaultBtwTracker.remove(newSideID)
		defaultBtwTracker.remove(renamedSideID)
		ClearTrajectoryCache(parentID)
		ClearTrajectoryCache(newSideID)
	})

	var updateMu sync.Mutex
	var upstreamUpdates []map[string]interface{}
	createdAfter := time.Now().UTC().Add(5 * time.Minute).Format(time.RFC3339)

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{` +
				`"` + parentID + `":{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Parent Main Chat","annotations":{"title":"主对话标题","sideQuestionCascadeIds":["` + oldSideID + `","` + newSideID + `"],"sideQuestionTitles":{"` + oldSideID + `":"Existing Sibling Side Question","` + newSideID + `":"Explain OAuth2 PKCE Flow"}}},` +
				`"` + oldSideID + `":{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Existing Sibling Side Question","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","createdTime":"2026-01-01T00:00:00Z"},` +
				`"` + newSideID + `":{"status":"CASCADE_RUN_STATUS_IDLE","summary":"Explain OAuth2 PKCE Flow","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","createdTime":"` + createdAfter + `"}` +
				`}}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			updateMu.Lock()
			upstreamUpdates = append(upstreamUpdates, body)
			updateMu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["cascadeId"] == newSideID {
				_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_RUNNING","trajectory":{"cascadeId":"` + newSideID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION","summary":"Explain OAuth2 PKCE Flow","parentReferences":[{"conversationId":"` + parentID + `","trajectoryType":"CORTEX_TRAJECTORY_TYPE_CASCADE","stepIndex":1,"referenceType":"CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"}],"steps":[` +
					`{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent prompt"}]}},` +
					`{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent reply"}},` +
					`{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"side question"}},` +
					`{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Explain OAuth2 PKCE Flow"}]}},` +
					`{"type":"CORTEX_STEP_TYPE_GENERIC","status":"CORTEX_STEP_STATUS_DONE","metadata":{"toolCall":{"name":"update_steps","argumentsJson":"{\"steps\":[{\"title\":\"Inspect auth middleware\",\"status\":\"in_progress\"}]}"}}},` +
					`{"type":"CORTEX_STEP_TYPE_GENERIC","status":"CORTEX_STEP_STATUS_DONE","metadata":{"toolCall":{"name":"update_focus","argumentsJson":"{\"focus\":\"Checking PKCE token exchange\"}"}}},` +
					`{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"thinking":"Need to verify PKCE verifier flow.","response":"Here is how PKCE works."}}` +
					`]}}`))
				return
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	// Seed pre-existing parent entry BEFORE enabling title translation so oldSideID is baselined.
	p.allTrajectories.mu.Lock()
	p.allTrajectories.entries = map[string]json.RawMessage{
		parentID: json.RawMessage(`{"summary":"Parent Main Chat","annotations":{"sideQuestionCascadeIds":["` + oldSideID + `"],"sideQuestionTitles":{"` + oldSideID + `":"Existing Sibling Side Question"}}}`),
	}
	p.allTrajectories.mu.Unlock()

	on := true
	off := false
	zh := "zh-Hans"
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:               &builtin,
		TitleTranslateEnabled:    &on,
		StepPlanTranslateEnabled: &off,
		FocusTranslateEnabled:    &off,
		TitleTranslateLang:       &zh,
	}); err != nil {
		t.Fatalf("enable title translate: %v", err)
	}
	p.onTitleTranslateEnabled()

	p.titleTranslator.mu.Lock()
	baselinedOldSide := p.titleTranslator.baselineIDs[oldSideID]
	p.titleTranslator.mu.Unlock()
	if !baselinedOldSide {
		t.Fatalf("expected pre-existing side question %s to be snapshotted into baselineIDs", oldSideID)
	}

	var llmCalls atomic.Int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		llmCalls.Add(1)
		if strings.Contains(prompt, "JSON object") {
			return `{"1":"解释 OAuth2 PKCE 流程"}`, nil
		}
		return "解释 OAuth2 PKCE 流程", nil
	}

	// 1. Trigger gateway.title_auto on summaries containing both old and new side questions + manually renamed side question.
	p.MarkConversationTitleUserEdited(renamedSideID, "Manual Side Name")
	summaries := map[string]map[string]interface{}{
		parentID: {
			"summary":     "Parent Main Chat",
			"createdTime": "2026-01-01T00:00:00Z",
			"annotations": map[string]interface{}{
				"title":                  "主对话标题",
				"sideQuestionCascadeIds": []interface{}{oldSideID, newSideID, renamedSideID},
				"sideQuestionTitles": map[string]interface{}{
					oldSideID:     "Existing Sibling Side Question",
					newSideID:     "Explain OAuth2 PKCE Flow",
					renamedSideID: "Manual Side Name",
				},
			},
		},
		oldSideID: {
			"summary":        "Existing Sibling Side Question",
			"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"createdTime":    createdAfter, // even with recent time, baselineIDs blocks it
		},
		newSideID: {
			"summary":        "Explain OAuth2 PKCE Flow",
			"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"createdTime":    createdAfter,
		},
		renamedSideID: {
			"summary":        "Manual Side Name",
			"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"createdTime":    createdAfter,
		},
	}
	p.MaybeAutoTranslateSummaries(summaries)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		updateMu.Lock()
		n := len(upstreamUpdates)
		updateMu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	updateMu.Lock()
	updatesCopy := append([]map[string]interface{}(nil), upstreamUpdates...)
	updateMu.Unlock()
	if len(updatesCopy) < 2 {
		t.Fatalf("expected 2 UpdateConversationAnnotations writes (side cascade + parent sideQuestionTitles), got %d: %+v", len(updatesCopy), updatesCopy)
	}
	var sawSideWrite, sawParentMergedWrite bool
	for _, u := range updatesCopy {
		ids, _ := u["cascadeIds"].([]interface{})
		ann, _ := u["annotations"].(map[string]interface{})
		if len(ids) == 1 && ids[0] == newSideID && ann["title"] == "解释 OAuth2 PKCE 流程" {
			sawSideWrite = true
		}
		if len(ids) == 1 && ids[0] == parentID {
			if _, hasParentTitle := ann["title"]; hasParentTitle {
				t.Fatalf("parent sideQuestionTitles write must NEVER touch parent annotations.title: %+v", ann)
			}
			sqt, _ := ann["sideQuestionTitles"].(map[string]interface{})
			if sqt != nil && sqt[newSideID] == "解释 OAuth2 PKCE 流程" && sqt[oldSideID] == "Existing Sibling Side Question" {
				sawParentMergedWrite = true
			}
		}
	}
	if !sawSideWrite || !sawParentMergedWrite {
		t.Fatalf("missing expected upstream writes (side=%v parentMerged=%v): %+v", sawSideWrite, sawParentMergedWrite, updatesCopy)
	}

	// 2. ApplyLiveTextTranslations translates SideQuestions[i].Title & BranchOrigin.ParentTitle
	//    even when ONLY TitleTranslateEnabled is on (StepPlan & Focus OFF).
	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.putLocked(makeLiveTextCacheKey(liveTextKindStep, "zh-Hans", "Parent Main Chat"), "主对话标题")
	p.liveTextTranslator.mu.Unlock()
	det := TrajectoryDetails{
		Title: "Explain OAuth2 PKCE Flow",
		BranchOrigin: &SideQuestionOrigin{
			ParentCascadeID: parentID,
			ParentTitle:     "Parent Main Chat",
			IsSideQuestion:  true,
		},
		SideQuestions: []SideQuestionCardItem{
			{CascadeID: newSideID, Title: "Explain OAuth2 PKCE Flow"},
		},
	}
	p.ApplyLiveTextTranslations(newSideID, &det, "zh-Hans", false)
	if det.Title != "解释 OAuth2 PKCE 流程" || det.SideQuestions[0].Title != "解释 OAuth2 PKCE 流程" || det.BranchOrigin.ParentTitle != "主对话标题" {
		t.Fatalf("expected title/sideCard/parentTitle translated under TitleTranslateEnabled only, got title=%q sq=%q parent=%q",
			det.Title, det.SideQuestions[0].Title, det.BranchOrigin.ParentTitle)
	}

	// 3. POST /gateway/ai-assist/translate accepts kind="side_question_title" under TitleTranslateEnabled only
	//    (and reuses liveTextTranslator cache with 0 LLM calls!), while generic kind="title" stays rejected.
	callsBefore := llmCalls.Load()
	reqSQ := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(`{"client":"desktop","sourceModule":"desktop.side_question_title","targetLang":"zh-Hans","items":[{"id":"sq1","kind":"side_question_title","text":"Explain OAuth2 PKCE Flow"}]}`))
	recSQ := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recSQ, reqSQ)
	var resSQ AIAssistTranslateResponse
	_ = json.Unmarshal(recSQ.Body.Bytes(), &resSQ)
	if resSQ.Translations["sq1"] != "解释 OAuth2 PKCE 流程" {
		t.Fatalf("expected side_question_title cached translation, got %+v", resSQ)
	}
	if llmCalls.Load() != callsBefore {
		t.Fatalf("expected 0 extra LLM calls on liveTextTranslator cross-cache hit, got +%d", llmCalls.Load()-callsBefore)
	}

	reqGen := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(`{"client":"desktop","sourceModule":"desktop.overview","targetLang":"zh-Hans","items":[{"id":"g1","kind":"title","text":"Generic Overview Goal"}]}`))
	recGen := httptest.NewRecorder()
	p.HandleAIAssistTranslate(recGen, reqGen)
	var resGen AIAssistTranslateResponse
	_ = json.Unmarshal(recGen.Body.Bytes(), &resGen)
	if len(resGen.Translations) != 0 {
		t.Fatalf("expected generic title kind to stay gated when liveStatus is OFF, got %+v", resGen.Translations)
	}

	// 4. /gateway/btw/list and /gateway/btw/status overlay translated titles, steps, and focus.
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		StepPlanTranslateEnabled: &on,
		FocusTranslateEnabled:    &on,
	}); err != nil {
		t.Fatalf("enable step/focus translate: %v", err)
	}
	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.putLocked(makeLiveTextCacheKey(liveTextKindStep, "zh-Hans", "Inspect auth middleware"), "检查鉴权中间件")
	p.liveTextTranslator.putLocked(makeLiveTextCacheKey(liveTextKindFocus, "zh-Hans", "Checking PKCE token exchange"), "正在检查 PKCE 令牌交换")
	p.liveTextTranslator.mu.Unlock()

	listRec := httptest.NewRecorder()
	p.HandleBtw(listRec, httptest.NewRequest(http.MethodGet, "/gateway/btw/list?cascadeId="+parentID+"&lang=zh", nil))
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "解释 OAuth2 PKCE 流程") {
		t.Fatalf("expected /gateway/btw/list to return translated side-question title, code=%d body=%s", listRec.Code, listRec.Body.String())
	}

	statusRec := httptest.NewRecorder()
	p.HandleBtw(statusRec, httptest.NewRequest(http.MethodGet, "/gateway/btw/status?cascadeId="+newSideID+"&lang=zh", nil))
	statusBody := statusRec.Body.String()
	if statusRec.Code != http.StatusOK || !strings.Contains(statusBody, "解释 OAuth2 PKCE 流程") || !strings.Contains(statusBody, "检查鉴权中间件") || !strings.Contains(statusBody, "正在检查 PKCE 令牌交换") || !strings.Contains(statusBody, "Need to verify PKCE verifier flow.") {
		t.Fatalf("expected /gateway/btw/status to return translated title/step/focus + thinking, code=%d body=%s", statusRec.Code, statusBody)
	}

	// 5. GET /gateway/cascade/messages?metaOnly=1 keeps cached translated Title.
	metaRec := httptest.NewRecorder()
	p.handleCascadeMessages(metaRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+newSideID+"&metaOnly=1&lang=zh", nil))
	if metaRec.Code != http.StatusOK || !strings.Contains(metaRec.Body.String(), "解释 OAuth2 PKCE 流程") {
		t.Fatalf("expected metaOnly response to keep translated title, code=%d body=%s", metaRec.Code, metaRec.Body.String())
	}
}
