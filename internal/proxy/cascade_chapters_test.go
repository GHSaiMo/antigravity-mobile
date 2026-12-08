package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestHandleCascadeChapters_AsyncPollConvergence(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	origInterval := chapterPollInterval
	origMaxWait := chapterPollMaxWait
	chapterPollInterval = 15 * time.Millisecond
	chapterPollMaxWait = 200 * time.Millisecond
	t.Cleanup(func() {
		chapterPollInterval = origInterval
		chapterPollMaxWait = origMaxWait
	})

	var calls int32
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetChapterTitles") {
			http.NotFound(w, r)
			return
		}
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			// First call triggers async generation and returns only the first cached chapter
			// (also omits startStepIndex: 0 to simulate proto3 JSON emission)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"chapters": []map[string]interface{}{
					{
						"endStepIndexExclusive": 120,
						"title":                 "Initial codebase exploration",
						"generatedAt":           "2026-11-10T04:59:24Z",
					},
				},
			})
			return
		}
		// Second call returns both chapters
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"chapters": []map[string]interface{}{
				{
					"endStepIndexExclusive": 120,
					"title":                 "Initial codebase exploration",
					"generatedAt":           "2026-11-10T04:59:24Z",
				},
				{
					"startStepIndex":        120,
					"endStepIndexExclusive": 240,
					"title":                 "Implementing Antigravity 2.30.0 chapter TOC",
					"generatedAt":           "2026-11-10T04:59:25Z",
				},
			},
		})
	})

	body := `{"cascadeId":"casc-chap-1","ranges":[{"startStepIndex":0,"endStepIndexExclusive":120},{"startStepIndex":120,"endStepIndexExclusive":240}]}`
	w := postJSON(t, p.HandleCascadeChapters, "/gateway/cascade/chapters", body)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp CascadeChaptersResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Chapters) != 2 {
		t.Fatalf("expected 2 chapters after poll convergence, got %+v", resp.Chapters)
	}
	if resp.Chapters[0].StartStepIndex != 0 || resp.Chapters[0].EndStepIndexExclusive != 120 || resp.Chapters[0].Title != "Initial codebase exploration" {
		t.Fatalf("unexpected chapter[0]: %+v", resp.Chapters[0])
	}
	if resp.Chapters[1].StartStepIndex != 120 || resp.Chapters[1].EndStepIndexExclusive != 240 || resp.Chapters[1].Title != "Implementing Antigravity 2.30.0 chapter TOC" {
		t.Fatalf("unexpected chapter[1]: %+v", resp.Chapters[1])
	}
	if atomic.LoadInt32(&calls) < 2 {
		t.Fatalf("expected at least 2 upstream calls, got %d", atomic.LoadInt32(&calls))
	}
}

func TestHandleCascadeChapters_SmartTranslationAndCache(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	testutil.TempHome(t)

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetChapterTitles") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"chapters": []map[string]interface{}{
				{
					"startStepIndex":        0,
					"endStepIndexExclusive": 80,
					"title":                 "Executing hourly growth ops patrol",
					"generatedAt":           "2026-11-30T02:00:00Z",
				},
				{
					"startStepIndex":        80,
					"endStepIndexExclusive": 160,
					"title":                 "修复 iOS 导轨样式",
					"generatedAt":           "2026-11-30T02:01:00Z",
				},
			},
		})
	})

	var modelCalls int32
	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		atomic.AddInt32(&modelCalls, 1)
		if modelEnum == "MODEL_PLACEHOLDER_M198" {
			// Simulate primary model echoing untranslated English to exercise fallback retry
			return `{"1":"Executing hourly growth ops patrol"}`, nil
		}
		return `{"1":"执行每小时增长运营巡检"}`, nil
	}

	reqBody := `{"cascadeId":"casc-chap-tr-1","ranges":[{"startStepIndex":0,"endStepIndexExclusive":80},{"startStepIndex":80,"endStepIndexExclusive":160}]}`

	// 1. Default OFF: returns raw English with zero model calls.
	recOff := httptest.NewRecorder()
	reqOff := httptest.NewRequest(http.MethodPost, "/gateway/cascade/chapters", strings.NewReader(reqBody))
	reqOff.Header.Set("Content-Type", "application/json")
	reqOff.Header.Set("Accept-Language", "zh-Hans")
	p.HandleCascadeChapters(recOff, reqOff)
	if recOff.Code != http.StatusOK {
		t.Fatalf("off status = %d: %s", recOff.Code, recOff.Body.String())
	}
	var respOff CascadeChaptersResponse
	if err := json.Unmarshal(recOff.Body.Bytes(), &respOff); err != nil {
		t.Fatal(err)
	}
	if len(respOff.Chapters) != 2 || respOff.Chapters[0].Title != "Executing hourly growth ops patrol" {
		t.Fatalf("expected raw title when OFF, got %+v", respOff.Chapters)
	}
	if atomic.LoadInt32(&modelCalls) != 0 {
		t.Fatalf("expected 0 model calls when OFF, got %d", atomic.LoadInt32(&modelCalls))
	}

	// 2. Enable ChapterTitleTranslateEnabled + explicit builtin engine: translates English chapter (with fallback retry), skips already-Chinese chapter.
	on := true
	lang := "zh-Hans"
	langName := "Simplified Chinese"
	builtin := AIAssistEngineBuiltin
	if _, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		EngineMode:                   &builtin,
		ChapterTitleTranslateEnabled: &on,
		TitleTranslateLang:           &lang,
		TitleTranslateLangName:       &langName,
	}); err != nil {
		t.Fatalf("enable chapter translate: %v", err)
	}

	recOn := httptest.NewRecorder()
	reqOn := httptest.NewRequest(http.MethodPost, "/gateway/cascade/chapters", strings.NewReader(reqBody))
	reqOn.Header.Set("Content-Type", "application/json")
	reqOn.Header.Set("Accept-Language", "zh-Hans")
	p.HandleCascadeChapters(recOn, reqOn)
	var respOn CascadeChaptersResponse
	if err := json.Unmarshal(recOn.Body.Bytes(), &respOn); err != nil {
		t.Fatal(err)
	}
	if len(respOn.Chapters) != 2 {
		t.Fatalf("expected 2 chapters, got %+v", respOn.Chapters)
	}
	if respOn.Chapters[0].Title != "执行每小时增长运营巡检" {
		t.Fatalf("expected translated chapter[0], got %q", respOn.Chapters[0].Title)
	}
	if respOn.Chapters[1].Title != "修复 iOS 导轨样式" {
		t.Fatalf("expected Chinese chapter[1] preserved, got %q", respOn.Chapters[1].Title)
	}
	callsAfterFirst := atomic.LoadInt32(&modelCalls)
	if callsAfterFirst != 2 {
		t.Fatalf("expected 2 model calls (primary echo + fallback), got %d", callsAfterFirst)
	}

	// 3. Second call hits persistent cache with zero additional model calls.
	recCached := httptest.NewRecorder()
	reqCached := httptest.NewRequest(http.MethodPost, "/gateway/cascade/chapters", strings.NewReader(reqBody))
	reqCached.Header.Set("Content-Type", "application/json")
	reqCached.Header.Set("Accept-Language", "zh-Hans")
	p.HandleCascadeChapters(recCached, reqCached)
	var respCached CascadeChaptersResponse
	_ = json.Unmarshal(recCached.Body.Bytes(), &respCached)
	if respCached.Chapters[0].Title != "执行每小时增长运营巡检" {
		t.Fatalf("expected cached translated title, got %q", respCached.Chapters[0].Title)
	}
	if atomic.LoadInt32(&modelCalls) != callsAfterFirst {
		t.Fatalf("expected 0 extra model calls on cache hit, got %d", atomic.LoadInt32(&modelCalls)-callsAfterFirst)
	}

	// 4. Explicit English client MUST suppress chapter translation even when gateway prefs are enabled for zh-Hans.
	recEn := httptest.NewRecorder()
	reqEn := httptest.NewRequest(http.MethodPost, "/gateway/cascade/chapters", strings.NewReader(reqBody))
	reqEn.Header.Set("Content-Type", "application/json")
	reqEn.Header.Set("Accept-Language", "en-US,en;q=0.9")
	p.HandleCascadeChapters(recEn, reqEn)
	var respEn CascadeChaptersResponse
	_ = json.Unmarshal(recEn.Body.Bytes(), &respEn)
	if respEn.Chapters[0].Title != "Executing hourly growth ops patrol" {
		t.Fatalf("expected English client to receive untranslated title, got %q", respEn.Chapters[0].Title)
	}
}
