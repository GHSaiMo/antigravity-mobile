package proxy

import (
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
		"opus-mt-en-zh",
		"nllb-200-distilled-600M",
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
	}

	// General chat model must remain available for Next-Prompt prediction.
	chatModel := "deepseek-chat"
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:    &modeOpenAI,
		CustomBaseURL: &baseURL,
		CustomModel:   &chatModel,
		CustomAPIKey:  &key,
	}); err != nil {
		t.Fatalf("update chat prefs: %v", err)
	}
	if !p.IsNextPromptAvailable() {
		t.Fatal("expected IsNextPromptAvailable=true for general chat model deepseek-chat")
	}
}

func TestSanitizeNextPromptSuggestion_RejectsGarbledAndPromptLeak(t *testing.T) {
	badCases := []struct {
		name string
		raw  string
	}{
		{name: "mojibake_with_fffd", raw: "已经结束 輼\uFFFDWà輼_澼聼蠺蠼込込聼込螠迠輠輠貼澼聼込螠Wà\uFFFD\uFFFD_请_请_Wà_Wà_Wà_Wà_Wà_Wà__F)@W."},
		{name: "mojibake_no_fffd", raw: "已经结束 輼Wà輼_澼聼蠺蠼込込聼込螠迠輠輠貼澼聼込螠Wà_请_请_Wà_Wà_Wà_Wà_Wà_Wà__F)@W."},
		{name: "rare_plane_mojibake", raw: "🠠➠à𞠠𞠠⾠𞠶𸠤𸠾⾼ 聼澠荼 聼辻迮込_辯𻓾澼ÝÞ𸠤𸠤𸮠蠮☠"},
		{name: "token_collapse", raw: "T@T@BT@@BT@@BT@@BT@@BT@_L.T@BT@@BT@@BT@@BT@"},
		{name: "prompt_leak_goals", raw: "Confirmed recent user goals:"},
		{name: "prompt_leak_trimmed", raw: "Earlier trimmed turns:"},
		{name: "prompt_leak_tag", raw: "[TOOL_SUMMARY] run tests"},
		{name: "control_char", raw: "run tests\x00now"},
	}
	for _, tc := range badCases {
		if got, reason := sanitizeNextPromptSuggestionWithReason(tc.raw, nextPromptChecklist{}); got != "" || reason == "" {
			t.Errorf("%s: expected rejected, got=%q reason=%q", tc.name, got, reason)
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
	}
	for _, good := range goodCases {
		if got, reason := sanitizeNextPromptSuggestionWithReason(good, nextPromptChecklist{}); got != good {
			t.Errorf("good case %q rejected: got=%q reason=%q", good, got, reason)
		}
	}
}
