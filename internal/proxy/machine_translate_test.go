package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/testutil"
)

type machineTransport func(*http.Request) (int, string)

func (transport machineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	code, body := transport(req)
	return &http.Response{StatusCode: code, Header: http.Header{"Location": {"https://redirect.invalid"}, "Retry-After": {"120"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func machineProxy(t *testing.T, transport machineTransport) *Proxy {
	t.Helper()
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", "")
	t.Setenv("MGY_AI_ASSIST_API_KEY", "")
	p := &Proxy{}
	p.aiAssistHTTPClient().Transport = transport
	p.aiAssistRateGuard.enforceOnHook = true
	p.lsModelResponseHook = func(context.Context, string, string) (string, error) {
		t.Error("unexpected LS model call")
		return "", errMachineLLM
	}
	t.Cleanup(func() {
		if len(p.aiAssistRateGuard.timestamps) != 0 {
			t.Error("consumed LLM quota")
		}
	})
	t.Cleanup(p.Shutdown)
	return p
}

func configureMachine(t *testing.T, p *Proxy) {
	t.Helper()
	_, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{TranslateEngineMode: new(engineDeepLX), TranslateCustomBaseURL: new("https://translation.invalid"), TitleTranslateLang: new("zh-Hans"), StepPlanTranslateEnabled: new(true), StepDetailTranslateEnabled: new(true), FocusTranslateEnabled: new(true), ChapterTitleTranslateEnabled: new(true), SwarmTranslateEnabled: new(true), VoiceSummaryTranslateEnabled: new(true)})
	if err != nil {
		t.Fatal(err)
	}
}

func machineDetails(t *testing.T, p *Proxy, force bool) map[string]string {
	t.Helper()
	payload := fmt.Sprintf(`{"targetLang":"zh-Hans","force":%t,"client":"desktop","sourceModule":"desktop.step_detail","items":[{"id":"ok","kind":"step_detail","text":"Preparing the database migration [[MGY_7]] test@example.com"},{"id":"echo","kind":"step_detail","text":"Echo the original source text"},{"id":"missing","kind":"step_detail","text":"Missing placeholder [[MGY_12]]"}]}`, force)
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest("POST", "/", strings.NewReader(payload)))
	var result AIAssistTranslateResponse
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil {
		t.Fatal(rec.Code, rec.Body.String())
	}
	return result.Translations
}

func TestMachineEntrypoints(t *testing.T) {
	var calls atomic.Int32
	p := machineProxy(t, func(req *http.Request) (int, string) {
		calls.Add(1)
		if req.URL.Host != "translation.invalid" || req.URL.Path != "/translate" {
			t.Error(req.URL)
			return 500, ""
		}
		var input struct{ Text []string }
		if json.NewDecoder(req.Body).Decode(&input) != nil {
			t.Error("bad input")
			return 500, ""
		}
		for idx, text := range input.Text {
			if strings.Contains(text, "example.com") || strings.Contains(text, "MGY") || strings.Contains(text, "REDACTED") {
				t.Error(text)
			}
			switch {
			case strings.HasPrefix(text, "Echo"):
			case strings.HasPrefix(text, "Missing"):
				input.Text[idx] = "遗漏占位符"
			case strings.HasPrefix(text, "Preparing"):
				input.Text[idx] = "准备数据库迁移 {0} {1}"
			default:
				input.Text[idx] = "完成翻译"
			}
		}
		raw, _ := json.Marshal(map[string]any{"data": input.Text})
		return 200, string(raw)
	})
	configureMachine(t, p)
	ctx := t.Context()
	if p.ResolveTranslationModel(ctx).Name != "DeepLX" || p.ResolveTranslationFallbackModel(ctx, "") != nil || !p.IsTranslationAvailable() {
		t.Fatal("incorrect model resolution")
	}
	if _, _, err := p.CallTranslationModelResponse(ctx, "test", nil); err == nil {
		t.Fatal("translation LLM should reject machine mode")
	}
	if calls.Load() != 0 {
		t.Fatal("unexpected outbound request")
	}
	if _, _, err := p.TestTranslationConnectionForLang(ctx, "", "en"); err != nil {
		t.Fatal(err)
	}
	writes := 0
	p.titleWriteHook = func(_ context.Context, id, title string) error {
		if id != "title" || title != "完成翻译" {
			t.Errorf("%s %s", id, title)
		}
		writes++
		return nil
	}
	for _, batch := range [][]titleCandidate{
		{{CascadeID: "title", SourceTitle: "Improve database performance"}},
		{{CascadeID: "other", SourceTitle: "Echo the original title"}, {CascadeID: "another", SourceTitle: "Missing token [[MGY_4]]"}},
	} {
		translated, failed, err := p.translateAndApplyCandidates(ctx, batch, "zh-Hans", "Simplified Chinese")
		if translated+failed != len(batch) || len(batch) == 1 && err != nil {
			t.Fatal(translated, failed, err)
		}
	}
	if writes != 1 {
		t.Fatal(writes)
	}
	for _, done := range p.scheduleStepPlanTranslationBatch("plan", []string{"Build the new application"}, "zh-Hans", "Simplified Chinese") {
		<-done
	}
	if got, _ := p.lookupLiveTextTranslation(liveTextKindStep, "zh-Hans", "Build the new application"); got != "完成翻译" {
		t.Fatal(got)
	}
	details := TrajectoryDetails{CascadeID: "focus", ActiveFocus: "Updating Android layout and virtual cursor", Status: "CASCADE_RUN_STATUS_RUNNING"}
	p.EnsureLiveTextTranslatedForLiveActivity(ctx, &details, "zh-Hans")
	if details.ActiveFocus != "完成翻译" {
		t.Fatal(details.ActiveFocus)
	}
	chapters := []CascadeChapterTitle{{Title: "Analyze the failing tests"}, {Title: "Echo the chapter unchanged"}}
	out := p.TranslateChapterTitles(ctx, chapters, "zh-Hans")
	if out[0].Title != "完成翻译" || out[1].Title != chapters[1].Title {
		t.Fatal(out)
	}
	swarm := SwarmSnapshot{Title: "Review the database migration"}
	p.ApplySwarmSnapshotTranslation(ctx, &swarm, "zh-Hans", 2*time.Second)
	if swarm.Title != "完成翻译" {
		t.Fatal(swarm.Title)
	}
	brief := &SwarmBrief{Active: true, Title: "Review the settings page changes"}
	p.ApplySwarmBriefTranslation("brief", brief, "zh-Hans", true)
	for _, done := range p.scheduleSwarmTranslationBatch("brief", "brief", "gateway.swarm_brief", []string{brief.Title}, "zh-Hans", "Simplified Chinese") {
		<-done
	}
	if got := p.ApplySwarmBriefTranslation("brief", brief, "zh-Hans", false); got.Title != "完成翻译" {
		t.Fatal(got.Title)
	}
	before := calls.Load()
	for range 2 {
		got := machineDetails(t, p, false)
		if len(got) != 1 || got["ok"] != "准备数据库迁移 [[MGY_7]] [REDACTED_EMAIL]" {
			t.Fatal(got)
		}
	}
	p.TranslateChapterTitles(ctx, chapters, "zh-Hans")
	if calls.Load() != before+1 {
		t.Fatal("cache miss or deterministic retry", calls.Load()-before)
	}
	logs, _, _, _, _ := p.translationLogs.list(100, "", "", "")
	if len(logs) < 7 {
		t.Fatal(len(logs))
	}
	for _, entry := range logs {
		if entry.LLMCalls != 0 || entry.PromptTokens+entry.CompletionTokens+entry.ReasoningTokens+entry.CachedTokens != 0 || entry.Provider != "DeepLX" || strings.Contains(fmt.Sprint(entry.Samples), "example.com") {
			t.Fatal(entry)
		}
	}
}

func TestMachineSwitchAndCooldown(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	p := machineProxy(t, func(req *http.Request) (int, string) {
		close(started)
		<-release
		return 200, `{"data":["旧译文"]}`
	})
	configureMachine(t, p)
	p.stepDetailTranslator.failBackoff = map[string]time.Time{"echo": time.Now().Add(time.Hour)}
	done := p.scheduleFocusTranslation("test", "Review the migration plan", "zh-Hans", "Simplified Chinese")
	<-started
	machinePrefs(t, p, "PATCH", `{"translateEngineMode":"google_translate"}`, true, 200)
	close(release)
	<-done
	if len(p.stepDetailTranslator.failBackoff) != 0 || len(p.liveTextTranslator.failBackoff) != 0 || len(p.liveTextTranslator.cache) != 0 {
		t.Fatal("stale state after engine switch")
	}
	count := 0
	p.aiAssistHTTPClient().Transport = machineTransport(func(*http.Request) (int, string) { count++; return 429, "" })
	for range 2 {
		if len(machineDetails(t, p, true)) != 0 {
			t.Fatal("cached failed translation")
		}
	}
	if count != 1 {
		t.Fatal("force bypassed cooldown", count)
	}
}

func TestMachineLanguages(t *testing.T) {
	langs := strings.Fields("zh-Hans zh-Hant en ja tr vi ko pt-BR ru es de fr id th it pl ar uk he ms")
	for mode, codes := range map[string]string{
		engineBing:   "zh-Hans zh-Hant en ja tr vi ko pt ru es de fr id th it pl ar uk he ms",
		engineGoogle: "zh-CN zh-TW en ja tr vi ko pt-BR ru es de fr id th it pl ar uk he ms",
		engineDeepL:  "ZH-HANS ZH-HANT EN-US JA TR VI KO PT-BR RU ES DE FR ID TH IT PL AR UK HE MS",
		engineDeepLX: "ZH-HANS ZH-HANT EN-US JA TR VI KO PT-BR RU ES DE FR ID - IT PL AR UK HE MS",
		engineLibre:  "zh zt en ja tr vi ko pb ru es de fr id th it pl ar uk he ms",
	} {
		for idx, want := range strings.Fields(codes) {
			got, err := machineLanguage(mode, langs[idx])
			if (want == "-" && err == nil) || (want != "-" && (err != nil || got != want)) {
				t.Errorf("%s %s: %q %v", mode, langs[idx], got, err)
			}
		}
		if _, err := machineLanguage(mode, "unknown"); err == nil {
			t.Error(mode)
		}
	}
}

func TestMachineProtection(t *testing.T) {
	raw := "  > 1. - [x] Hello `secret` [[MGY_1]][[MGY_2]] {0} https://host/path C:\\dir\\file /tmp/file [REDACTED_KEY] test@example.com Bearer abcdef1234567890 A&B <x>  \r\n|---|:---:|\r\n```go\r\nprivate()\r\n```\r\n"
	for _, xmlMode := range []bool{false, true} {
		lines := protectMachineText(raw, xmlMode)
		var out strings.Builder
		for idx, line := range lines {
			if idx != 0 && line.body != "" {
				t.Fatal(line.body)
			}
			if idx == 0 {
				for _, value := range []string{"secret", "MGY", "host", "dir", "tmp", "REDACTED", "example", "abcdef", "[x]"} {
					if strings.Contains(line.body, value) {
						t.Fatal(line.body)
					}
				}
				if xmlMode && (!strings.Contains(line.body, `<mgy id="0"/>`) || !strings.Contains(line.body, "A&amp;B &lt;x&gt;")) {
					t.Fatal(line.body)
				}
			}
			got, ok := line.restore(strings.ReplaceAll(line.body, "Hello", "你好"), xmlMode)
			if !ok {
				t.Fatal(line.body)
			}
			out.WriteString(got)
		}
		if want := strings.ReplaceAll(redactAIText(raw), "Hello", "你好"); out.String() != want {
			t.Fatalf("%q want %q", out.String(), want)
		}
	}
	line := protectMachineText("Open `a` {0} `a`", false)[0]
	for _, bad := range []string{"打开 {0}", "打开 {0}{1}{1}", "打开 {0}{1}{9}", "打开 {0}{1}{2}{3}", "打开 {0}{1}{2"} {
		if _, ok := line.restore(bad, false); ok {
			t.Error(bad)
		}
	}
	if got, ok := line.restore("打开 {1}{2}{0}", false); !ok || got != "打开 {0}`a``a`" {
		t.Fatal(got)
	}
}

func TestMachineAnonymousRedaction(t *testing.T) {
	const normal = `passwordHash getToken accessTokenCount token: expired password: required token == value token := next() password=[REDACTED_SECRET] token: [[MGY_7]] token: {0}`
	if got := redactAIText(normal); got != normal {
		t.Fatal(got)
	}
	input := []string{
		"Check AKIA0123456789ABCDEF",
		"Check eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjMifQ.Sig_z-1",
		"Check -----BEGIN RSA PRIVATE KEY-----\r\nprivatePartOne\r\nprivatePartTwo\r\n-----END RSA PRIVATE KEY-----",
		"Check 01234567-abcd-1234-9876-0123456789ab:fx",
		"Check -----BEGIN PRIVATE KEY-----\ntruncatedPrivatePart",
		"Check Bearer abcdef1234567890",
		"Check sk-proj1234567890abcdef",
		"Check user@example.com",
	}
	for _, mode := range []string{engineGoogle, engineBing} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			p := machineProxy(t, func(req *http.Request) (int, string) {
				calls++
				var texts []string
				if mode == engineGoogle {
					if err := req.ParseForm(); err != nil {
						t.Fatal(err)
					}
					texts = req.PostForm["q"]
				} else if err := json.NewDecoder(req.Body).Decode(&texts); err != nil {
					t.Fatal(err)
				}
				want := []string{"Check {0}", "Check {0}", "Check {0}", "Check {0}", "Check {0}", "Check Bearer {0}", "Check {0}", "Check {0}"}
				if !slices.Equal(texts, want) || req.Header.Get("Authorization") != "" {
					t.Errorf("unexpected outbound %s payload: %q", mode, texts)
				}
				return 429, ""
			})
			_, err := p.translateMachine(t.Context(), translationSnapshot{mode: mode}, "ja", input)
			if calls != 1 || err != machineStatus(429) {
				t.Fatal(calls, err)
			}
		})
	}
}

func TestMachineRedactedEcho(t *testing.T) {
	p := machineProxy(t, func(req *http.Request) (int, string) {
		return 200, `["Check {0}"]`
	})
	input := []string{"Check AKIA0123456789ABCDEF"}
	got, err := p.translateMachine(t.Context(), translationSnapshot{mode: engineGoogle}, "fr", input)
	if err != nil || got[0] != "" {
		t.Fatal(got, err)
	}
}

func TestMachineGoogleResponses(t *testing.T) {
	for _, test := range []struct {
		body string
		want []string
	}{
		{`["你好"]`, []string{"你好"}},
		{`[["你好","en"]]`, []string{"你好"}},
		{`["你好","再见"]`, []string{"你好", "再见"}},
		{`[["你好","en"],["再见","en"]]`, []string{"你好", "再见"}},
		{`[["你好","en"],"再见"]`, []string{"你好", "再见"}},
		{`[null]`, nil},
		{`[[]]`, nil},
		{`[{}]`, nil},
	} {
		t.Run(test.body, func(t *testing.T) {
			input := []string{"Hello", "Goodbye"}[:max(1, len(test.want))]
			p := machineProxy(t, func(req *http.Request) (int, string) {
				if req.ParseForm() != nil || !slices.Equal(req.PostForm["q"], input) {
					t.Fatal(req.PostForm)
				}
				return 200, test.body
			})
			got, err := p.translateMachine(t.Context(), translationSnapshot{mode: engineGoogle}, "zh-Hans", input)
			if test.want == nil && err == nil || test.want != nil && (err != nil || !slices.Equal(got, test.want)) {
				t.Fatal(got, err)
			}
		})
	}
}

func TestMachineOutputLimits(t *testing.T) {
	p := machineProxy(t, func(req *http.Request) (int, string) {
		return 200, `{"data":["  ` + strings.Repeat("译", swarmTextMaxOutputRunes+1) + `\u0007  "]}`
	})
	configureMachine(t, p)
	ctx := t.Context()
	check := func(label, got string, maxRunes int) {
		t.Helper()
		if got != strings.Repeat("译", maxRunes) {
			t.Errorf("%s: expected %d clean runes, got %q", label, maxRunes, got)
		}
	}
	var written string
	p.titleWriteHook = func(_ context.Context, id, title string) error {
		written = title
		return nil
	}
	batch := []titleCandidate{{CascadeID: "title", SourceTitle: "Improve database performance"}}
	if _, _, err := p.translateAndApplyCandidates(ctx, batch, "zh-Hans", "Simplified Chinese"); err != nil {
		t.Fatal(err)
	}
	check("title", written, maxTranslatedTitleRunes)
	const step = "Build the new application"
	for _, done := range p.scheduleStepPlanTranslationBatch("plan", []string{step}, "zh-Hans", "Simplified Chinese") {
		<-done
	}
	got, _ := p.lookupLiveTextTranslation(liveTextKindStep, "zh-Hans", step)
	check("step", got, liveTextMaxStepOutputRunes)
	details := TrajectoryDetails{CascadeID: "focus", ActiveFocus: "Updating Android layout and virtual cursor", Status: "CASCADE_RUN_STATUS_RUNNING"}
	p.EnsureLiveTextTranslatedForLiveActivity(ctx, &details, "zh-Hans")
	check("focus", details.ActiveFocus, liveTextMaxFocusOutputRunes)
	chapters := p.TranslateChapterTitles(ctx, []CascadeChapterTitle{{Title: "Analyze the failing tests"}}, "zh-Hans")
	check("chapter", chapters[0].Title, liveTextMaxChapterOutputRunes)
	swarm := SwarmSnapshot{Title: "Review the database migration"}
	p.ApplySwarmSnapshotTranslation(ctx, &swarm, "zh-Hans", 2*time.Second)
	check("swarm", swarm.Title, swarmTextMaxOutputRunes)
}

func TestMachineHTTP(t *testing.T) {
	for mode := range machineNames {
		t.Run(mode, func(t *testing.T) {
			probes := 0
			p := machineProxy(t, func(req *http.Request) (int, string) {
				if req.URL.Path == "/languages" {
					probes++
					if mode != engineLibre || req.Method != "GET" {
						t.Error(req.URL)
					}
					return 200, `[{"code":"en","targets":["zh"]}]`
				}
				if req.Method != "POST" {
					t.Error(req.Method)
				}
				raw, _ := io.ReadAll(req.Body)
				if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "example.com") || strings.Contains(req.URL.String(), "token") {
					t.Error("leaked protected content")
				}
				if mode != engineGoogle && mode != engineYoudao && req.Header.Get("Content-Type") != "application/json" {
					t.Error(req.Header)
				}
				if mode == engineYoudao && req.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
					t.Error(req.Header)
				}
				auth := req.Header.Get("Authorization")
				switch mode {
				case engineBing:
					if req.URL.String() != "https://edge.microsoft.com/translate/translatetext?to=zh-Hans&isEnterpriseClient=false" || auth != "" || string(raw) != `["Open {0}","Email {0}"]` {
						t.Error(req.URL, string(raw))
					}
					return 200, `[{"translations":[{"text":"打开 {0}"}]},{"translations":[{"text":"坏项"}]}]`
				case engineGoogle:
					req.Body = io.NopCloser(strings.NewReader(string(raw)))
					if req.ParseForm() != nil || req.URL.String() != "https://translate.googleapis.com/translate_a/t?client=gtx&sl=auto&tl=zh-CN" || !slices.Equal(req.PostForm["q"], []string{"Open {0}", "Email {0}"}) || auth != "" {
						t.Error(req.URL, string(raw))
					}
					return 200, `[["打开 {0}","en"],["坏项","en"]]`
				case engineDeepL:
					var payload struct {
						Text     []string
						Version  string   `json:"tag_handling_version"`
						Ignore   []string `json:"ignore_tags"`
						Handling string   `json:"tag_handling"`
					}
					if json.Unmarshal(raw, &payload) != nil || payload.Version != "v2" || payload.Handling != "xml" || !slices.Equal(payload.Ignore, []string{"mgy"}) || payload.Text[0] != `Open <mgy id="0"/>` || auth != "DeepL-Auth-Key token" || req.URL.Path != "/v2/translate" {
						t.Error(string(raw), req.URL)
					}
					return 200, `{"translations":[{"text":"打开 <mgy id=\"0\"/>"},{"text":"坏项"}]}`
				case engineDeepLX:
					if !strings.Contains(string(raw), `"text":["Open {0}","Email {0}"]`) || auth != "Bearer token" || req.URL.Path != "/translate" {
						t.Error(string(raw), req.URL)
					}
					return 200, `{"data":["打开 {0}","坏项"]}`
				case engineYoudao:
					vals, err := url.ParseQuery(string(raw))
					if err != nil || vals.Get("appKey") != "app-id" || vals.Get("signType") != "v3" || req.URL.Path != "/api" {
						t.Error(string(raw), req.URL)
					}
					if vals.Get("q") == "Open {0}" {
						return 200, `{"errorCode":"0","translation":["打开 {0}"]}`
					}
					return 200, `{"errorCode":"0","translation":["坏项"]}`
				case engineOpenAIMT:
					var payload struct {
						Model    string `json:"model"`
						Messages []struct {
							Role    string `json:"role"`
							Content string `json:"content"`
						} `json:"messages"`
					}
					if json.Unmarshal(raw, &payload) != nil || payload.Model != "hy-mt2-dev" || auth != "Bearer token" || req.URL.Path != "/v1/chat/completions" || len(payload.Messages) != 1 || payload.Messages[0].Role != "user" {
						t.Error(string(raw), req.URL)
					}
					if strings.Contains(payload.Messages[0].Content, "Open {0}") {
						return 200, `{"choices":[{"message":{"content":"打开 {0}"}}]}`
					}
					return 200, `{"choices":[{"message":{"content":"坏项"}}]}`
				default:
					if !strings.Contains(string(raw), `"q":["Open {0}","Email {0}"]`) || !strings.Contains(string(raw), `"api_key":"token"`) || req.URL.Path != "/translate" {
						t.Error(string(raw), req.URL)
					}
					return 200, `{"translatedText":["打开 {0}","坏项"]}`
				}
			})
			snap := translationSnapshot{mode: mode, base: "https://test.invalid", key: "token"}
			if mode == engineYoudao {
				snap.key = "app-id:app-secret"
			}
			if mode == engineOpenAIMT {
				snap.model = "hy-mt2-dev"
			}
			for range 2 {
				got, err := p.translateMachine(t.Context(), snap, "zh-Hans", []string{"Open `private`", "Email test@example.com"})
				if err != nil || !slices.Equal(got, []string{"打开 `private`", ""}) {
					t.Fatal(got, err)
				}
			}
			if mode == engineLibre {
				_, err := p.translateMachine(t.Context(), snap, "zh-Hant", []string{"Hello"})
				if err == nil || !strings.Contains(err.Error(), "zt") || probes != 1 {
					t.Fatal(probes, err)
				}
			}
		})
	}
}

func TestMachineDeepLX(t *testing.T) {
	for _, status := range []int{200, 400, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var arrays, active, maxActive atomic.Int32
			p := machineProxy(t, func(req *http.Request) (int, string) {
				var input struct{ Text any }
				_ = json.NewDecoder(req.Body).Decode(&input)
				if rows, ok := input.Text.([]any); ok {
					arrays.Add(1)
					if status != 503 {
						return status, `{"data":"legacy"}`
					}
					units := 0
					var result []string
					for _, value := range rows {
						str := value.(string)
						if str == "bad" {
							return 503, ""
						}
						units += len([]rune(str)) + strings.Count(str, "😀")
						result = append(result, "译"+str)
					}
					if units > 1500 {
						t.Error(units)
					}
					body, _ := json.Marshal(map[string]any{"data": result})
					return 200, string(body)
				}
				count := active.Add(1)
				if count > maxActive.Load() {
					maxActive.Store(count)
				}
				time.Sleep(time.Millisecond)
				active.Add(-1)
				return 200, fmt.Sprintf(`{"data":"译%s"}`, input.Text)
			})
			snap := translationSnapshot{mode: engineDeepLX, base: "https://x.invalid"}
			large := "word" + strings.Repeat("😀", 500)
			if status == 503 {
				got, err := p.translateMachine(t.Context(), snap, "ja", []string{"first", "bad", "last"})
				if err != machineStatus(503) || !slices.Equal(got, []string{"译first", "", "译last"}) || arrays.Load() != 5 || maxActive.Load() != 0 {
					t.Fatal(err, got, arrays.Load(), maxActive.Load())
				}
				return
			}
			for range 2 {
				got, err := p.translateMachine(t.Context(), snap, "ja", []string{"first", "last", large, large})
				if err != nil || !slices.Equal(got, []string{"译first", "译last", "译" + large, "译" + large}) {
					t.Fatal(err, got)
				}
			}
			if arrays.Load() != 1 || maxActive.Load() > 3 {
				t.Fatal(arrays.Load(), maxActive.Load())
			}
			state, _ := p.machineOrigins.Load(normalizeAIAssistOriginKey(snap.mode, snap.base))
			until := &state.(*machineOrigin).singleUntil
			if ttl := time.Until(time.Unix(0, until.Load())); ttl < 29*time.Minute || ttl > 30*time.Minute {
				t.Fatal("unexpected single mode TTL", ttl)
			}
			until.Store(time.Now().Add(-time.Second).UnixNano())
			if _, err := p.translateMachine(t.Context(), snap, "ja", []string{"again"}); err != nil || arrays.Load() != 2 {
				t.Fatal("batch not retried after expiry", err, arrays.Load())
			}
		})
	}
}

func TestMachineDeepLXOutage(t *testing.T) {
	for _, test := range []struct {
		name        string
		size, calls int
	}{
		{"batch", 12, 3},
		{"one", 1, 1},
		{"single", 1, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			p := machineProxy(t, func(req *http.Request) (int, string) {
				if calls.Add(1) == 1 && test.name == "single" {
					return 400, ""
				}
				return 503, ""
			})
			snap := translationSnapshot{mode: engineDeepLX, base: "https://x.invalid"}
			texts := make([]string, test.size)
			for idx := range texts {
				texts[idx] = "Translate this"
			}
			got, err := p.translateMachine(t.Context(), snap, "ja", texts)
			if err != machineStatus(503) || !slices.Equal(got, make([]string, test.size)) || int(calls.Load()) != test.calls {
				t.Fatal(got, err, calls.Load())
			}
			if _, err := p.translateMachine(t.Context(), snap, "ja", texts); err == nil || int(calls.Load()) != test.calls {
				t.Fatal("missing cooldown", err, calls.Load())
			}
		})
	}
}

func TestMachineRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for value, want := range map[string]time.Duration{
		"120":                  2 * time.Minute,
		"18446744073709551615": time.Hour,
		now.Add(24 * time.Hour).Format(http.TimeFormat):  time.Hour,
		now.Add(5 * time.Minute).Format(http.TimeFormat): 5 * time.Minute,
		"invalid": time.Minute,
	} {
		if got := machineRetryDelay(value, now); got != want {
			t.Errorf("Retry-After %q: got %v, want %v", value, got, want)
		}
	}
	calls := 0
	p := machineProxy(t, func(req *http.Request) (int, string) {
		calls++
		if req.URL.Path != "/proxy/v2/translate" {
			t.Error(req.URL.Path)
		}
		return 456, ""
	})
	for _, suffix := range []string{"/v2/", "/v2/translate/"} {
		snap := translationSnapshot{mode: engineDeepL, base: "https://x.invalid/proxy" + suffix, key: "test"}
		if _, err := p.translateMachine(t.Context(), snap, "ja", []string{"Hello"}); err == nil || calls != 1 {
			t.Fatal(err, calls)
		}
	}
}

func TestMachineConnectionTarget(t *testing.T) {
	for _, lang := range []string{"fr", "en", ""} {
		t.Run(lang, func(t *testing.T) {
			want := "zh"
			if lang == "fr" {
				want = "fr"
			}
			p := machineProxy(t, func(req *http.Request) (int, string) {
				if req.URL.Path == "/proxy/languages" {
					return 200, `[{"code":"en","targets":["` + want + `"]}]`
				}
				var input struct{ Target string }
				if req.URL.Path != "/proxy/translate" || json.NewDecoder(req.Body).Decode(&input) != nil || input.Target != want {
					t.Error(req.URL, input)
				}
				return 200, `{"translatedText":["Bonjour"]}`
			})
			_, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{TranslateEngineMode: new(engineLibre), TranslateCustomBaseURL: new("https://x.invalid/proxy/translate/"), TitleTranslateLang: &lang})
			if err != nil {
				t.Fatal(err)
			}
			if got, _, err := p.TestTranslationConnectionForLang(t.Context(), "", "en"); err != nil || got != "Bonjour" {
				t.Fatal(got, err)
			}
		})
	}
}

func TestMachineHTTPFailures(t *testing.T) {
	for _, status := range []int{200, 302, 403, 429} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			p := machineProxy(t, func(req *http.Request) (int, string) { calls++; return status, "[]" })
			snap := translationSnapshot{mode: engineGoogle}
			for range 2 {
				if _, err := p.translateMachine(t.Context(), snap, "ja", []string{"example"}); err == nil {
					t.Fatal(status)
				}
			}
			if status >= 400 && calls != 1 || status < 400 && calls != 2 {
				t.Fatal(calls)
			}
			if status >= 400 {
				state, _ := p.machineOrigins.Load(engineGoogle)
				if time.Until(state.(*machineOrigin).cooldown) < 110*time.Second {
					t.Fatal("Retry-After ignored")
				}
			}
			snap.mode, snap.base = engineDeepLX, "http://169.254.169.254"
			before := calls
			if _, err := p.translateMachine(t.Context(), snap, "ja", []string{"test"}); err == nil || before != calls {
				t.Fatal("SSRF")
			}
		})
	}
}

func machinePrefs(t *testing.T, p *Proxy, method, body string, modern bool, status int) AIAssistStatusResponse {
	t.Helper()
	req := httptest.NewRequest(method, "/gateway/ai-assist/prefs", strings.NewReader(body))
	if modern {
		req.Header.Set(assistCapabilities, translationCapability)
	}
	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, req)
	if rec.Code != status || rec.Header().Get(assistCapabilities) != advertisedAssistCapabilities || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Header().Get("Vary"), assistCapabilities) {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body.String())
	}
	var result AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if status == 409 && !strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatal(rec.Body.String())
	}
	return result
}

func TestMachinePrefs(t *testing.T) {
	p := machineProxy(t, func(*http.Request) (int, string) { t.Error("unexpected network"); return 500, "" })
	machinePrefs(t, p, "POST", `{"engineMode":"openai","customBaseUrl":"https://old.invalid","customModel":"custom","customApiKey":"old"}`, false, 200)
	// 主 AI Assist 引擎不接受机翻模式
	machinePrefs(t, p, "POST", `{"engineMode":"deepl"}`, true, 400)
	machinePrefs(t, p, "POST", `{"translateEngineMode":"deeplx"}`, true, 400)
	status := machinePrefs(t, p, "PUT", `{"translateEngineMode":"deepl","translateCustomApiKey":"abc:fx"}`, true, 200)
	if status.Prefs.TranslateCustomBaseURL != "https://api-free.deepl.com" || status.Prefs.TranslateCustomModel != "" || !status.TranslateHasCustomAPIKey || !status.TranslateAvailable || !status.NextPromptAvailable || !status.Available {
		t.Fatal(status)
	}
	count := 0
	for _, spec := range status.Providers {
		if isMachineMode(spec.ID) {
			count++
			if !*spec.TranslationOnly || *spec.UsesModel || *spec.UsesBaseURL == isFreeMachine(spec.ID) || *spec.AcceptsAPIKey == isFreeMachine(spec.ID) {
				t.Fatal(spec)
			}
			if isFreeMachine(spec.ID) && strings.TrimSpace(spec.Notice) == "" {
				t.Fatalf("expected non-empty notice for free engine %s", spec.ID)
			}
		}
	}
	if count != 5 {
		t.Fatal(count)
	}
	before, _ := os.ReadFile(aiAssistPrefsFilePath())
	var disk aiAssistPrefsDisk
	if json.Unmarshal(before, &disk) != nil || disk.MachineProfiles[engineDeepL].BaseURL != status.Prefs.TranslateCustomBaseURL || disk.TranslateProviderProfiles[engineDeepL].BaseURL != "" || disk.ProviderProfiles["openai"].Model != "custom" {
		t.Fatal(disk)
	}
	var reboot aiAssistPrefsStore
	if prefs := reboot.Get(); prefs.TranslateCustomBaseURL != status.Prefs.TranslateCustomBaseURL || reboot.GetKeyForSlot(engineDeepL, prefs.TranslateCustomBaseURL) != "abc:fx" {
		t.Fatal(prefs)
	}
	for _, body := range []string{`{"translateEngineMode":"openai"}`, `{"translateCustomModel":""}`, `{"translateCustomApiKey":""}`, `{"translateCustomBaseUrl":"","stepPlanTranslateEnabled":true}`, `{"testConnection":true,"testTarget":"translate"}`} {
		machinePrefs(t, p, "PATCH", body, false, 409)
	}
	after, _ := os.ReadFile(aiAssistPrefsFilePath())
	if string(before) != string(after) {
		t.Fatal("rejected update mutated prefs")
	}
	for _, method := range []string{"GET", "POST", "PATCH", "PUT"} {
		legacy := machinePrefs(t, p, method, `{"focusTranslateEnabled":true,"translateCustomApiKey":null}`, false, 200)
		if legacy.Prefs.TranslateEngineMode != engineDeepL || !legacy.TranslateUsingCustomEngine || legacy.TranslateModelName != "DeepL" || legacy.Prefs.TranslateCustomBaseURL != "" || legacy.Prefs.TranslateCustomModel != "" || legacy.TranslateHasCustomAPIKey || legacy.TranslateMaskedAPIKey != "" || legacy.TranslateModelID != "" || !legacy.NextPromptHasCustomAPIKey || len(legacy.SavedKeySlots) != 1 || len(legacy.ProviderProfiles) != 1 || len(legacy.SlotProfiles) != 1 {
			t.Fatal(legacy)
		}
		for _, spec := range legacy.Providers {
			if isMachineMode(spec.ID) {
				t.Fatal(spec)
			}
		}
	}
	if !p.AIAssistPrefs().FocusTranslateEnabled {
		t.Fatal("toggle blocked")
	}
	for mode := range machineNames {
		if machineUsesModel(mode) {
			continue
		}
		rec := httptest.NewRecorder()
		p.HandleAIAssistModels(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"engineMode":"`+mode+`","customBaseUrl":"http://169.254.169.254"}`)))
		if rec.Code != 400 || rec.Header().Get(assistCapabilities) != advertisedAssistCapabilities || !strings.Contains(rec.Body.String(), "models") {
			t.Fatal(rec.Code, rec.Body.String())
		}
	}
	if machinePrefs(t, p, "PATCH", `{"translateCustomBaseUrl":"https://other.invalid"}`, true, 200).TranslateHasCustomAPIKey {
		t.Fatal("key crossed origin")
	}
	pro := machinePrefs(t, p, "PATCH", `{"translateCustomBaseUrl":"","translateCustomApiKey":"pro"}`, true, 200)
	if pro.Prefs.TranslateCustomBaseURL != "https://api.deepl.com" || !pro.TranslateHasCustomAPIKey {
		t.Fatal(pro)
	}
	if machinePrefs(t, p, "PATCH", `{"translateCustomApiKey":""}`, true, 200).TranslateHasCustomAPIKey {
		t.Fatal("key not cleared")
	}
	if !machinePrefs(t, p, "PATCH", `{"translateCustomBaseUrl":"https://api-free.deepl.com"}`, true, 200).TranslateHasCustomAPIKey {
		t.Fatal("free slot cleared")
	}
	for _, mode := range []string{engineGoogle, engineBing} {
		status = machinePrefs(t, p, "POST", `{"translateEngineMode":"`+mode+`","translateCustomBaseUrl":"http://169.254.169.254","translateCustomApiKey":"discard"}`, true, 200)
		if !status.TranslateAvailable || status.TranslateHasCustomAPIKey || status.Prefs.TranslateCustomBaseURL != "" {
			t.Fatal(status)
		}
	}
	if got := machinePrefs(t, p, "PUT", `{"translateEngineMode":""}`, true, 200); got.Prefs.CustomModel != "custom" || !got.HasCustomAPIKey || !got.TranslateHasCustomAPIKey {
		t.Fatal(got)
	}
}

func TestMachineProtectPreservesURLsPathsHashesAndCodeFences(t *testing.T) {
	urlStr := "https://github.com/GHSaiMo/antigravity-mobile/issues/139"
	pathStr := "C:/Users/demo/Projects/antigravity-mobile-v12/internal/proxy/step_detail_translate.go"
	shaStr := "828652409fb628ee9a3ae8d8f5bea567bfe864d1"
	requestID := "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789"
	codeLine := "const endpoint = \"https://github.com/GHSaiMo/antigravity-mobile/commit/828652409fb628ee9a3ae8d8f5bea567bfe864d1\""
	input := strings.Join([]string{
		"Open " + urlStr + " and inspect " + pathStr,
		"Commit " + shaStr + " with request " + requestID,
		"```go",
		codeLine,
		"```",
	}, "\n")

	lines := protectMachineText(input, false)
	if len(lines) != 5 {
		t.Fatalf("expected 5 lines, got %d", len(lines))
	}
	// 代码围栏内行保持原样不出网
	if lines[3].body != "" || strings.TrimSuffix(lines[3].local, "\n") != codeLine {
		t.Fatalf("code fence line mutated or scheduled outbound: %+v", lines[3])
	}
	// URL 与文件路径以占位符保护，不进入出网正文
	for _, protectedTok := range []string{urlStr, pathStr} {
		if strings.Contains(lines[0].body, protectedTok) {
			t.Fatalf("outbound body leaked protected token %q: %q", protectedTok, lines[0].body)
		}
	}
	// 还原后 URL、路径、Git SHA 与普通长标识符均完整保留
	got0, ok0 := lines[0].restore("打开 {0} 并检查 {1}", false)
	if !ok0 || !strings.Contains(got0, urlStr) || !strings.Contains(got0, pathStr) || strings.Contains(got0, "REDACTED") {
		t.Fatalf("line 0 corrupted URL/path: ok=%v got=%q", ok0, got0)
	}
	got1, ok1 := lines[1].restore("提交 "+shaStr+" 请求 "+requestID, false)
	if !ok1 || !strings.Contains(got1, shaStr) || !strings.Contains(got1, requestID) || strings.Contains(got1, "REDACTED") {
		t.Fatalf("line 1 mismatch: ok=%v got=%q", ok1, got1)
	}

	// 普通代码围栏内出现 "> ```" 不得提前闭合围栏，后续代码不得送翻，围栏外正文正常送翻
	fenceInput := strings.Join([]string{
		"```markdown",
		"> ```",
		"stillInsideFence()",
		"```",
		"Translate outside prose",
	}, "\n")
	fenceLines := protectMachineText(fenceInput, false)
	if len(fenceLines) != 5 {
		t.Fatalf("expected 5 fence lines, got %d", len(fenceLines))
	}
	for i := 0; i < 4; i++ {
		if fenceLines[i].body != "" {
			t.Fatalf("line %d inside code fence leaked outbound: %+v", i, fenceLines[i])
		}
	}
	if fenceLines[4].body != "Translate outside prose" {
		t.Fatalf("prose after closing fence not scheduled outbound: %+v", fenceLines[4])
	}
}

func TestMachineDeepLClearBaseURLKeepsFreeSlotAndLibreGetNoContentType(t *testing.T) {
	var getContentType string
	p := machineProxy(t, func(r *http.Request) (int, string) {
		switch r.URL.Path {
		case "/languages":
			getContentType = r.Header.Get("Content-Type")
			return 200, `[{"code":"en","targets":["zh"]}]`
		case "/translate":
			return 200, `{"translatedText":["你好世界"]}`
		default:
			return 404, ""
		}
	})
	if s := machinePrefs(t, p, "POST", `{"translateEngineMode":"deepl","translateCustomBaseUrl":"","translateCustomApiKey":"demo-key:fx"}`, true, 200); s.Prefs.TranslateCustomBaseURL != "https://api-free.deepl.com" || !s.TranslateHasCustomAPIKey {
		t.Fatalf("expected solidified free slot, got %+v", s)
	}
	// 后续清空 URL 但未重传 Key 时，若仅存在 Free 槽应保持 Free 端点不丢 Key
	if s := machinePrefs(t, p, "PATCH", `{"translateCustomBaseUrl":""}`, true, 200); s.Prefs.TranslateCustomBaseURL != "https://api-free.deepl.com" || !s.TranslateHasCustomAPIKey {
		t.Fatalf("expected free slot preserved on empty translateCustomBaseUrl patch, got %+v", s)
	}

	machinePrefs(t, p, "POST", `{"translateEngineMode":"libretranslate","translateCustomBaseUrl":"https://libre.invalid"}`, true, 200)
	rows, err := p.translateMachine(context.Background(), p.translationSnapshot(), "zh-Hans", []string{"Hello world"})
	if err != nil || len(rows) != 1 || rows[0] != "你好世界" {
		t.Fatalf("libretranslate failed: rows=%v err=%v", rows, err)
	}
	if getContentType != "" {
		t.Fatalf("expected no Content-Type on GET /languages, got %q", getContentType)
	}
}

func TestAIAssistFailedConnectionTestDoesNotWakeStreams(t *testing.T) {
	var failOpenAI atomic.Bool
	failOpenAI.Store(true)
	p := machineProxy(t, func(r *http.Request) (int, string) {
		if failOpenAI.Load() {
			return 500, `{"error":{"message":"upstream down"}}`
		}
		return 200, `{"choices":[{"message":{"content":"OK"}}]}`
	})
	configureMachine(t, p)

	p.liveTextTranslator.mu.Lock()
	p.liveTextTranslator.ensureLoadedLocked()
	p.liveTextTranslator.failBackoff["step|zh-Hans|x"] = time.Now().Add(time.Hour)
	prefsVersionBefore := p.liveTextTranslator.prefsVersion
	p.liveTextTranslator.mu.Unlock()

	p.stepDetailTranslator.mu.Lock()
	p.stepDetailTranslator.failBackoff = map[string]time.Time{"sd|zh-Hans|x": time.Now().Add(time.Hour)}
	p.stepDetailTranslator.mu.Unlock()

	p.titleTranslator.mu.Lock()
	p.titleTranslator.ensureInitLocked()
	p.titleTranslator.failBackoff["cid-1"] = time.Now().Add(time.Hour)
	p.titleTranslator.mu.Unlock()

	// 同一次混合 PATCH 同时改翻译引擎、语言与功能开关且翻译连接测试失败时，也不得清空退避或唤醒后台流。
	failedStatus := machinePrefs(t, p, "PATCH", `{"translateEngineMode":"openai","translateCustomBaseUrl":"https://llm.invalid/v1","translateCustomModel":"gpt-4o-mini","translateCustomApiKey":"sk-bad","titleTranslateLang":"ja","focusTranslateEnabled":false,"testConnection":true,"testTarget":"translate"}`, true, 200)
	if failedStatus.TestOK == nil || *failedStatus.TestOK {
		t.Fatalf("expected failed testConnection, got %+v", failedStatus.TestOK)
	}
	p.liveTextTranslator.mu.Lock()
	gotVersion := p.liveTextTranslator.prefsVersion
	liveBackoffLen := len(p.liveTextTranslator.failBackoff)
	p.liveTextTranslator.mu.Unlock()
	p.stepDetailTranslator.mu.Lock()
	sdBackoffLen := len(p.stepDetailTranslator.failBackoff)
	p.stepDetailTranslator.mu.Unlock()
	p.titleTranslator.mu.Lock()
	titleBackoffLen := len(p.titleTranslator.failBackoff)
	p.titleTranslator.mu.Unlock()
	if gotVersion != prefsVersionBefore || liveBackoffLen != 1 || sdBackoffLen != 1 || titleBackoffLen != 1 {
		t.Fatalf("failed testConnection woke streams or cleared backoff: ver=%d/%d backoffs=%d/%d/%d", gotVersion, prefsVersionBefore, liveBackoffLen, sdBackoffLen, titleBackoffLen)
	}

	// 修复后连接测试通过，应清空三类退避并推进 prefsVersion 唤醒后台流。
	failOpenAI.Store(false)
	okStatus := machinePrefs(t, p, "PATCH", `{"translateCustomApiKey":"sk-good","testConnection":true,"testTarget":"translate"}`, true, 200)
	if okStatus.TestOK == nil || !*okStatus.TestOK {
		t.Fatalf("expected successful testConnection, got %+v %q", okStatus.TestOK, okStatus.TestMessage)
	}
	p.liveTextTranslator.mu.Lock()
	gotVersionAfter := p.liveTextTranslator.prefsVersion
	liveBackoffAfter := len(p.liveTextTranslator.failBackoff)
	p.liveTextTranslator.mu.Unlock()
	p.stepDetailTranslator.mu.Lock()
	sdBackoffAfter := len(p.stepDetailTranslator.failBackoff)
	p.stepDetailTranslator.mu.Unlock()
	p.titleTranslator.mu.Lock()
	titleBackoffAfter := len(p.titleTranslator.failBackoff)
	p.titleTranslator.mu.Unlock()
	if gotVersionAfter <= prefsVersionBefore || liveBackoffAfter != 0 || sdBackoffAfter != 0 || titleBackoffAfter != 0 {
		t.Fatalf("passed testConnection did not wake streams/clear backoffs: ver=%d->%d backoffs=%d/%d/%d", prefsVersionBefore, gotVersionAfter, liveBackoffAfter, sdBackoffAfter, titleBackoffAfter)
	}
}

func TestMachinePreservesMarkdownAndInlineCodeEndToEnd(t *testing.T) {
	p := machineProxy(t, func(req *http.Request) (int, string) {
		var input struct{ Text []string }
		if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
			t.Error(err)
			return 500, ""
		}
		out := make([]string, len(input.Text))
		for i, text := range input.Text {
			switch text {
			case "Run {0}":
				out[i] = "运行 {0}"
			case "Fix <Card> layout":
				out[i] = "修复 <Card> 布局"
			case "First status line":
				out[i] = "第一行状态"
			case "Second status line":
				out[i] = "第二行状态"
			default:
				out[i] = "译文 " + text
			}
		}
		raw, _ := json.Marshal(map[string]any{"data": out})
		return 200, string(raw)
	})
	configureMachine(t, p)
	ctx := t.Context()

	// 1. 标题路径保留末尾反引号与 <Card> 标签
	written := map[string]string{}
	p.titleWriteHook = func(_ context.Context, id, title string) error {
		written[id] = title
		return nil
	}
	batch := []titleCandidate{
		{CascadeID: "t1", SourceTitle: "Run `go test`"},
		{CascadeID: "t2", SourceTitle: "Fix <Card> layout"},
	}
	if translated, failed, err := p.translateAndApplyCandidates(ctx, batch, "zh-Hans", "Simplified Chinese"); err != nil || translated != 2 || failed != 0 {
		t.Fatalf("title translate failed: translated=%d failed=%d err=%v", translated, failed, err)
	}
	if written["t1"] != "运行 `go test`" || written["t2"] != "修复 <Card> 布局" {
		t.Fatalf("title output corrupted: %+v", written)
	}

	// 2. Step plan / Focus / Chapter / Swarm 端到端均保留反引号与多行内容
	const codeItem = "Run `go test`"
	for _, done := range p.scheduleStepPlanTranslationBatch("plan", []string{codeItem}, "zh-Hans", "Simplified Chinese") {
		<-done
	}
	if got, ok := p.lookupLiveTextTranslation(liveTextKindStep, "zh-Hans", codeItem); !ok || got != "运行 `go test`" {
		t.Fatalf("step plan corrupted backticks: ok=%v got=%q", ok, got)
	}

	details := TrajectoryDetails{CascadeID: "focus-code", ActiveFocus: codeItem, Status: "CASCADE_RUN_STATUS_RUNNING"}
	p.EnsureLiveTextTranslatedForLiveActivity(ctx, &details, "zh-Hans")
	if details.ActiveFocus != "运行 `go test`" {
		t.Fatalf("focus corrupted backticks: %q", details.ActiveFocus)
	}

	chapters := p.TranslateChapterTitles(ctx, []CascadeChapterTitle{{Title: codeItem}}, "zh-Hans")
	if len(chapters) != 1 || chapters[0].Title != "运行 `go test`" {
		t.Fatalf("chapter corrupted backticks: %+v", chapters)
	}

	swarm := SwarmSnapshot{Title: codeItem, View: &SwarmView{RunningSummary: "First status line\nSecond status line"}}
	p.ApplySwarmSnapshotTranslation(ctx, &swarm, "zh-Hans", 2*time.Second)
	if swarm.Title != "运行 `go test`" || swarm.View.RunningSummary != "第一行状态\n第二行状态" {
		t.Fatalf("swarm output corrupted: title=%q summary=%q", swarm.Title, swarm.View.RunningSummary)
	}
}

func TestMachineDeepLXOversizedLineSplitsWithoutBackoff(t *testing.T) {
	var maxSeenUnits atomic.Int32
	var seenChunks atomic.Int32
	p := machineProxy(t, func(req *http.Request) (int, string) {
		var input struct{ Text []string }
		if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
			t.Error(err)
			return 500, ""
		}
		out := make([]string, len(input.Text))
		for i, seg := range input.Text {
			seenChunks.Add(1)
			u := int32(utf16Units(seg))
			for {
				cur := maxSeenUnits.Load()
				if u <= cur || maxSeenUnits.CompareAndSwap(cur, u) {
					break
				}
			}
			if u > 1500 {
				t.Errorf("chunk exceeded DeepLX 1500 UTF-16 limit: %d", u)
				return 413, ""
			}
			// 检查占位符未被截断（所有 '{' 都配对成完整 '{n}'）
			if strings.Count(seg, "{") != strings.Count(seg, "}") {
				t.Errorf("split broke placeholder: %q", seg)
			}
			out[i] = "译文 " + seg
		}
		raw, _ := json.Marshal(map[string]any{"data": out})
		return 200, string(raw)
	})
	configureMachine(t, p)

	// 构造一条 ~1850 字符（超过 DeepLX 1500 UTF-16 上限、但在 Step Detail 2400 字符上限内）的段落，
	// 并在切分边界附近嵌入行内代码与 [[MGY_9]] 占位符。
	longPrefix := strings.Repeat("Sentence about gateway translation architecture. ", 30) // ~1470 chars
	longSuffix := strings.Repeat("Followup explanation of streaming verification. ", 8)   // ~376 chars
	longPara := longPrefix + "Check `internal/proxy/step_detail_translate.go` and [[MGY_9]] carefully. " + longSuffix
	if utf16Units(longPara) <= 1500 || utf16Units(longPara) >= 2400 {
		t.Fatalf("unexpected test paragraph length: %d", utf16Units(longPara))
	}

	payloadBytes, _ := json.Marshal(map[string]any{
		"targetLang":   "zh-Hans",
		"client":       "desktop",
		"sourceModule": "desktop.step_detail",
		"items": []map[string]string{
			{"id": "long1", "kind": "step_detail", "text": longPara},
		},
	})
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest("POST", "/", strings.NewReader(string(payloadBytes))))
	var resp AIAssistTranslateResponse
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &resp) != nil {
		t.Fatalf("translate failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	got := resp.Translations["long1"]
	if got == "" || !strings.Contains(got, "`internal/proxy/step_detail_translate.go`") || !strings.Contains(got, "[[MGY_9]]") {
		t.Fatalf("oversized paragraph failed or corrupted placeholders: %q", got)
	}
	if seenChunks.Load() < 2 || maxSeenUnits.Load() > 1500 {
		t.Fatalf("expected >=2 chunks <=1500 units, got chunks=%d maxUnits=%d", seenChunks.Load(), maxSeenUnits.Load())
	}
	p.stepDetailTranslator.mu.Lock()
	backoffCount := len(p.stepDetailTranslator.failBackoff)
	p.stepDetailTranslator.mu.Unlock()
	if backoffCount != 0 {
		t.Fatalf("expected 0 failBackoff entries for valid oversized paragraph, got %d", backoffCount)
	}
}

func TestAutoTitleDebounceRespectsLanguageSwitch(t *testing.T) {
	var seenTargetLangs []string
	p := machineProxy(t, func(req *http.Request) (int, string) {
		var input struct {
			Text       []string `json:"text"`
			TargetLang string   `json:"target_lang"`
		}
		if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
			t.Error(err)
			return 500, ""
		}
		seenTargetLangs = append(seenTargetLangs, input.TargetLang)
		out := make([]string, len(input.Text))
		for i := range input.Text {
			if input.TargetLang == "JA" {
				out[i] = "データベース性能を改善する"
			} else {
				out[i] = "优化数据库性能"
			}
		}
		raw, _ := json.Marshal(map[string]any{"data": out})
		return 200, string(raw)
	})
	_, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TranslateEngineMode:    new(engineDeepLX),
		TranslateCustomBaseURL: new("https://translation.invalid"),
		TitleTranslateEnabled:  new(true),
		TitleTranslateLang:     new("zh-Hans"),
		TitleTranslateLangName: new("Simplified Chinese"),
	})
	if err != nil {
		t.Fatal(err)
	}

	var writtenTitles []string
	p.titleWriteHook = func(_ context.Context, id, title string) error {
		writtenTitles = append(writtenTitles, id+":"+title)
		return nil
	}

	// 排队时语言是 zh-Hans
	const cid = "11111111-2222-3333-4444-555555555555"
	future := time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano)
	summaries := map[string]map[string]interface{}{
		cid: {
			"summary":          "Improve database performance",
			"createdTime":      future,
			"lastModifiedTime": future,
		},
	}
	p.MaybeAutoTranslateSummaries(summaries)
	// 停止防抖定时器，模拟防抖等待期间用户把语言切换到日语 ja
	p.titleTranslator.mu.Lock()
	if p.titleTranslator.debounceTmr != nil {
		p.titleTranslator.debounceTmr.Stop()
	}
	p.titleTranslator.mu.Unlock()

	_, err = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateLang:     new("ja"),
		TitleTranslateLangName: new("Japanese"),
	})
	if err != nil {
		t.Fatal(err)
	}

	// 防抖到期执行：必须使用新语言 JA，绝不能按排队时的旧语言 ZH-HANS 写回
	p.drainAutoTitleQueue()
	if !slices.Equal(seenTargetLangs, []string{"JA"}) {
		t.Fatalf("expected target_lang [JA] after language switch during debounce, got %v", seenTargetLangs)
	}
	if !slices.Equal(writtenTitles, []string{cid + ":データベース性能を改善する"}) {
		t.Fatalf("unexpected written titles: %v", writtenTitles)
	}

	// 再验证防抖期间切换到英语 en：直接跳过且不发起请求
	const cid2 = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	p.MaybeAutoTranslateSummaries(map[string]map[string]interface{}{
		cid2: {
			"summary":          "Add unit tests for gateway",
			"createdTime":      future,
			"lastModifiedTime": future,
		},
	})
	p.titleTranslator.mu.Lock()
	if p.titleTranslator.debounceTmr != nil {
		p.titleTranslator.debounceTmr.Stop()
	}
	p.titleTranslator.mu.Unlock()
	_, err = p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TitleTranslateLang:     new("en"),
		TitleTranslateLangName: new("English"),
	})
	if err != nil {
		t.Fatal(err)
	}
	p.drainAutoTitleQueue()
	if len(seenTargetLangs) != 1 || len(writtenTitles) != 1 {
		t.Fatalf("switching to English during debounce should not translate or write: langs=%v titles=%v", seenTargetLangs, writtenTitles)
	}
}

func TestMachineDeepLClearURLAndKeyDeletesFreeSlotWithoutTouchingPro(t *testing.T) {
	p := machineProxy(t, func(*http.Request) (int, string) { t.Error("unexpected network"); return 500, "" })

	// 1. Free 单槽：同时清空 URL 与 Key 时，必须删掉 Free 槽，且重启重载后不会复活
	machinePrefs(t, p, "POST", `{"translateEngineMode":"deepl","translateCustomBaseUrl":"","translateCustomApiKey":"free-only:fx"}`, true, 200)
	if p.aiAssistPrefs.GetKeyForSlot(engineDeepL, "https://api-free.deepl.com") != "free-only:fx" {
		t.Fatal("free slot not stored")
	}
	cleared := machinePrefs(t, p, "PATCH", `{"translateCustomBaseUrl":"","translateCustomApiKey":""}`, true, 200)
	if cleared.TranslateHasCustomAPIKey {
		t.Fatalf("expected no active key after clearing free slot, got %+v", cleared)
	}
	if got := p.aiAssistPrefs.GetKeyForSlot(engineDeepL, "https://api-free.deepl.com"); got != "" {
		t.Fatalf("free slot key survived simultaneous clear: %q", got)
	}
	var reboot aiAssistPrefsStore
	if got := reboot.GetKeyForSlot(engineDeepL, "https://api-free.deepl.com"); got != "" {
		t.Fatalf("free slot key revived after disk reload: %q", got)
	}

	// 2. Free + Pro 双槽：在 Free 激活时同时清空 URL 与 Key，只删 Free 槽，绝不误删 Pro 槽
	machinePrefs(t, p, "POST", `{"translateEngineMode":"deepl","translateCustomBaseUrl":"https://api.deepl.com","translateCustomApiKey":"pro-secret"}`, true, 200)
	machinePrefs(t, p, "PATCH", `{"translateCustomBaseUrl":"https://api-free.deepl.com","translateCustomApiKey":"free-secret:fx"}`, true, 200)
	machinePrefs(t, p, "PATCH", `{"translateCustomBaseUrl":"","translateCustomApiKey":""}`, true, 200)
	if got := p.aiAssistPrefs.GetKeyForSlot(engineDeepL, "https://api-free.deepl.com"); got != "" {
		t.Fatalf("free slot key not deleted in dual-slot test: %q", got)
	}
	if got := p.aiAssistPrefs.GetKeyForSlot(engineDeepL, "https://api.deepl.com"); got != "pro-secret" {
		t.Fatalf("pro slot key was accidentally deleted: %q", got)
	}
}

func TestMachineLegacy409GuardIsAtomicUnderLock(t *testing.T) {
	p := machineProxy(t, func(*http.Request) (int, string) { t.Error("unexpected network"); return 500, "" })

	// 模拟竞态窗口：旧客户端读快照时翻译通道仍是 OpenAI，但在其拿到写锁前，新客户端已切换到 DeepL 并保存密钥
	machinePrefs(t, p, "POST", `{"translateEngineMode":"openai","translateCustomBaseUrl":"https://llm.invalid/v1","translateCustomApiKey":"sk-old"}`, true, 200)
	machinePrefs(t, p, "POST", `{"translateEngineMode":"deepl","translateCustomBaseUrl":"","translateCustomApiKey":"deepl-live:fx"}`, true, 200)

	// 直接以 legacyTranslateWrite=true 进入 UpdateGuarded（模拟绕过锁外预检后的并发交错）
	empty := ""
	_, err := p.aiAssistPrefs.UpdateGuarded(AIAssistPrefsPatch{TranslateCustomAPIKey: &empty}, true)
	if err != errLegacyMachineConflict {
		t.Fatalf("expected errLegacyMachineConflict under lock, got %v", err)
	}
	if got := p.aiAssistPrefs.GetKeyForSlot(engineDeepL, "https://api-free.deepl.com"); got != "deepl-live:fx" {
		t.Fatalf("concurrent legacy write corrupted DeepL key: %q", got)
	}
}

func TestMachineRetryDelayZeroAndWhitespace(t *testing.T) {
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	for value, want := range map[string]time.Duration{
		"0":     time.Minute,
		"  0  ": time.Minute,
		" 120 ": 2 * time.Minute,
		"  ":    time.Minute,
	} {
		if got := machineRetryDelay(value, now); got != want {
			t.Errorf("machineRetryDelay(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestMachineCooldownResetOnKeyUpdateAndTestConnection(t *testing.T) {
	var allowKey atomic.Bool
	p := machineProxy(t, func(req *http.Request) (int, string) {
		if req.URL.Path != "/v2/translate" {
			t.Errorf("unexpected path %s", req.URL.Path)
			return 404, ""
		}
		if req.Header.Get("Authorization") == "DeepL-Auth-Key exhausted:fx" && !allowKey.Load() {
			return 456, ""
		}
		return 200, `{"translations":[{"text":"你好世界"}]}`
	})

	machinePrefs(t, p, "POST", `{"translateEngineMode":"deepl","translateCustomBaseUrl":"","translateCustomApiKey":"exhausted:fx","titleTranslateLang":"zh-Hans"}`, true, 200)
	// First call triggers 456 -> origin enters cooldown.
	if _, err := p.translateMachine(t.Context(), p.translationSnapshot(), "zh-Hans", []string{"Hello world"}); err != machineStatus(456) {
		t.Fatalf("expected HTTP 456, got %v", err)
	}
	if _, err := p.translateMachine(t.Context(), p.translationSnapshot(), "zh-Hans", []string{"Hello world"}); err == nil || !strings.Contains(err.Error(), "cooling down") {
		t.Fatalf("expected cooldown error on second call, got %v", err)
	}

	// 1. Replacing the API key + TestConnection must clear stale cooldown immediately and succeed.
	status := machinePrefs(t, p, "PATCH", `{"translateCustomApiKey":"fresh-key:fx","testConnection":true,"testTarget":"translate"}`, true, 200)
	if status.TestOK == nil || !*status.TestOK {
		t.Fatalf("expected new DeepL key testConnection to pass despite prior 456 cooldown, got ok=%v msg=%q", status.TestOK, status.TestMessage)
	}
	if got, err := p.translateMachine(t.Context(), p.translationSnapshot(), "zh-Hans", []string{"Hello world"}); err != nil || got[0] != "你好世界" {
		t.Fatalf("expected background translation to resume after key update, got=%v err=%v", got, err)
	}

	// 2. Same key recovers externally: explicit TestConnection bypasses cooldown and clears it on 200.
	machinePrefs(t, p, "PATCH", `{"translateCustomApiKey":"exhausted:fx"}`, true, 200)
	if _, err := p.translateMachine(t.Context(), p.translationSnapshot(), "zh-Hans", []string{"Hello world"}); err != machineStatus(456) {
		t.Fatalf("expected HTTP 456 again, got %v", err)
	}
	allowKey.Store(true)
	if reply, _, err := p.TestTranslationConnectionForLang(t.Context(), "", "en"); err != nil || reply != "你好世界" {
		t.Fatalf("expected explicit TestTranslationConnectionForLang to bypass cooldown on recovery, reply=%q err=%v", reply, err)
	}
	if got, err := p.translateMachine(t.Context(), p.translationSnapshot(), "zh-Hans", []string{"Hello world"}); err != nil || got[0] != "你好世界" {
		t.Fatalf("expected cooldown cleared after successful test connection, got=%v err=%v", got, err)
	}
}

func TestMachineLibreTestConnectionUsesCallerLangAndRefreshesLanguages(t *testing.T) {
	var supportsJa atomic.Bool
	var langProbes atomic.Int32
	p := machineProxy(t, func(req *http.Request) (int, string) {
		switch req.URL.Path {
		case "/languages":
			langProbes.Add(1)
			if supportsJa.Load() {
				return 200, `[{"code":"en","targets":["ja"]}]`
			}
			return 200, `[{"code":"en","targets":["fr"]}]`
		case "/translate":
			var input struct{ Target string }
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil || input.Target != "ja" {
				t.Errorf("expected target ja, got %+v err=%v", input, err)
				return 400, ""
			}
			return 200, `{"translatedText":["こんにちは世界"]}`
		default:
			return 404, ""
		}
	})

	machinePrefs(t, p, "POST", `{"translateEngineMode":"libretranslate","translateCustomBaseUrl":"https://libre.invalid","titleTranslateLang":""}`, true, 200)
	// First background call caches ["/languages"] -> ["fr"] for 15m and fails for "ja".
	if _, err := p.translateMachine(t.Context(), p.translationSnapshot(), "ja", []string{"Hello world"}); err == nil {
		t.Fatal("expected unsupported ja before model install")
	}
	if langProbes.Load() != 1 {
		t.Fatalf("expected 1 language probe, got %d", langProbes.Load())
	}

	// Self-hosted server installs Japanese model; explicit TestTranslationConnectionForLang with uiLang="ja"
	// must use "ja" instead of hardcoded "zh-Hans" and refresh /languages immediately.
	supportsJa.Store(true)
	reply, _, err := p.TestTranslationConnectionForLang(t.Context(), "", "ja")
	if err != nil || reply != "こんにちは世界" {
		t.Fatalf("expected refreshed LibreTranslate ja test to succeed, reply=%q err=%v", reply, err)
	}
	if langProbes.Load() != 2 {
		t.Fatalf("expected /languages refresh during test connection, probes=%d", langProbes.Load())
	}
}

func TestMachineStepDetailHardeningAndPartialChunkCancel(t *testing.T) {
	t.Run("sanitizesControlCharsRejectsRunawayAllowsCodeFence", func(t *testing.T) {
		p := machineProxy(t, func(req *http.Request) (int, string) {
			var input struct{ Text []string }
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				t.Error(err)
				return 500, ""
			}
			out := make([]string, len(input.Text))
			for i, seg := range input.Text {
				switch {
				case strings.Contains(seg, "Clean"):
					out[i] = "清理\x07控制字符"
				case strings.Contains(seg, "Runaway"):
					out[i] = strings.Repeat("膨胀", 500)
				case strings.Contains(seg, "Explain"):
					out[i] = "说明上方代码块"
				default:
					out[i] = "译文"
				}
			}
			raw, _ := json.Marshal(map[string]any{"data": out})
			return 200, string(raw)
		})
		configureMachine(t, p)

		fenced := "```go\nfmt.Println(\"hi\")\n```\nExplain the code block above"
		payloadBytes, _ := json.Marshal(map[string]any{
			"targetLang":   "zh-Hans",
			"client":       "desktop",
			"sourceModule": "desktop.step_detail",
			"items": []map[string]string{
				{"id": "ctrl", "kind": "step_detail", "text": "Clean control characters"},
				{"id": "runaway", "kind": "step_detail", "text": "Runaway output check"},
				{"id": "fence", "kind": "step_detail", "text": fenced},
			},
		})
		rec := httptest.NewRecorder()
		p.HandleAIAssistTranslate(rec, httptest.NewRequest("POST", "/", strings.NewReader(string(payloadBytes))))
		var resp AIAssistTranslateResponse
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &resp) != nil {
			t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
		}
		if got := resp.Translations["ctrl"]; got != "清理 控制字符" {
			t.Fatalf("control char not sanitized: %q", got)
		}
		if got, ok := resp.Translations["runaway"]; ok {
			t.Fatalf("runaway machine output was accepted: len=%d", len(got))
		}
		wantFence := "```go\nfmt.Println(\"hi\")\n```\n说明上方代码块"
		if got := resp.Translations["fence"]; got != wantFence {
			t.Fatalf("leading fenced code block translation mismatch: got=%q want=%q", got, wantFence)
		}
	})

	t.Run("chunk2CancelPreservesChunk1CacheWithoutBackoff", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var chunkCalls atomic.Int32
		p := machineProxy(t, func(req *http.Request) (int, string) {
			n := chunkCalls.Add(1)
			var input struct{ Text []string }
			_ = json.NewDecoder(req.Body).Decode(&input)
			if n == 2 {
				cancel()
				return 500, ""
			}
			out := make([]string, len(input.Text))
			for i := range input.Text {
				out[i] = fmt.Sprintf("译文第%d条", i+1)
			}
			raw, _ := json.Marshal(map[string]any{"data": out})
			return 200, string(raw)
		})
		configureMachine(t, p)

		// 13 distinct items -> chunk 1 (12 items) + chunk 2 (1 item)
		items := make([]map[string]string, 13)
		for i := range items {
			items[i] = map[string]string{
				"id":   fmt.Sprintf("item-%d", i),
				"kind": "step_detail",
				"text": fmt.Sprintf("Translate step detail entry number %d carefully", i+1),
			}
		}
		payloadBytes, _ := json.Marshal(map[string]any{
			"targetLang":   "zh-Hans",
			"client":       "desktop",
			"sourceModule": "desktop.step_detail",
			"items":        items,
		})
		req := httptest.NewRequest("POST", "/", strings.NewReader(string(payloadBytes))).WithContext(ctx)
		rec := httptest.NewRecorder()
		p.HandleAIAssistTranslate(rec, req)

		// Wait briefly for detached stepDetail goroutine to persist chunk 1 and release inFlight.
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			p.stepDetailTranslator.mu.Lock()
			inFlightLen := len(p.stepDetailTranslator.inFlight)
			cacheLen := len(p.stepDetailTranslator.cache)
			backoffLen := len(p.stepDetailTranslator.failBackoff)
			p.stepDetailTranslator.mu.Unlock()
			if inFlightLen == 0 {
				if cacheLen != 12 || backoffLen != 0 {
					t.Fatalf("expected 12 cached chunk-1 items and 0 failBackoff on chunk-2 cancel, got cache=%d backoff=%d", cacheLen, backoffLen)
				}
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("timed out waiting for stepDetail goroutine to finish")
	})
}

func TestMachineProtectSlashProseVsPaths(t *testing.T) {
	prose := "Verify read/write and/or client/server before/after true/false iOS/Android v1.3/v1.4 behavior"
	proseLines := protectMachineText(prose, false)
	if len(proseLines) != 1 || proseLines[0].body != prose || len(proseLines[0].values) != 0 {
		t.Fatalf("ordinary English slash pairs were over-protected: body=%q values=%v", proseLines[0].body, proseLines[0].values)
	}

	paths := "Inspect /tmp/file ~/config ./run.sh ../app/main .github/workflows docs/guide.md internal/proxy/machine_translate.go step_detail/handler `read/write` C:\\dir\\file \\\\srv\\share"
	pathLines := protectMachineText(paths, false)
	if len(pathLines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(pathLines))
	}
	for _, mustProtect := range []string{"/tmp/file", "~/config", "./run.sh", "../app/main", ".github/workflows", "docs/guide.md", "internal/proxy/machine_translate.go", "step_detail/handler", "`read/write`", `C:\dir\file`, `\\srv\share`} {
		if strings.Contains(pathLines[0].body, mustProtect) {
			t.Fatalf("real path/code token leaked into outbound body: %q in %q", mustProtect, pathLines[0].body)
		}
	}
	got, ok := pathLines[0].restore(strings.Replace(pathLines[0].body, "Inspect", "检查", 1), false)
	if !ok || got != strings.Replace(paths, "Inspect", "检查", 1) {
		t.Fatalf("path restore mismatch: ok=%v got=%q", ok, got)
	}
}

func TestAIAssistV1MigrationRejectsMachineNextPromptMode(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", "")
	t.Setenv("MGY_AI_ASSIST_API_KEY", "")

	v1Disk := `{"engineSchemaVersion":1,"engineMode":"openai","nextPromptEngineMode":"deepl"}`
	if err := os.WriteFile(aiAssistPrefsFilePath(), []byte(v1Disk), 0600); err != nil {
		t.Fatal(err)
	}
	var store aiAssistPrefsStore
	prefs := store.Get()
	if isMachineMode(prefs.EngineMode) {
		t.Fatalf("v1 migration promoted machine mode into primary EngineMode: %+v", prefs)
	}
}

func TestOpenAIMTChannelEndToEndAndCapabilities(t *testing.T) {
	var seenMsgs [][]struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	var seenMu sync.Mutex

	p := machineProxy(t, func(req *http.Request) (int, string) {
		switch req.URL.Path {
		case "/v1/models":
			return 200, `{"data":[{"id":"gpt-6-luna"},{"id":"hy-mt2-dev"},{"id":"HY-MT1.5-7B"}]}`
		case "/v1/chat/completions":
			var body struct {
				Model    string `json:"model"`
				Messages []struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"messages"`
			}
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Errorf("decode openai_mt body: %v", err)
				return 400, `{"error":{"message":"bad json"}}`
			}
			seenMu.Lock()
			seenMsgs = append(seenMsgs, body.Messages)
			seenMu.Unlock()
			if len(body.Messages) != 1 || body.Messages[0].Role != "user" {
				t.Errorf("expected single user message without system split, got %+v", body.Messages)
			}
			c := body.Messages[0].Content
			var out string
			switch {
			case strings.Contains(c, "Japanese (ja)"):
				out = "ゲートウェイキャッシュを確認しています"
			case strings.Contains(c, "Hello world"):
				out = "你好世界"
			case strings.Contains(c, "Here is the plan:"):
				out = "以下是计划："
			case strings.Contains(c, "Run {0} and inspect {1}"):
				out = "运行 {0} 并检查 {1}"
			case strings.Contains(c, "Run {0}"):
				out = "运行 {0}"
			case strings.Contains(c, "First swarm line"):
				out = "第一行集群状态"
			case strings.Contains(c, "Second swarm line"):
				out = "第二行集群状态"
			default:
				out = "译文：" + c
			}
			resp, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{"content": out}}},
			})
			return 200, string(resp)
		default:
			return 404, `{"error":{"message":"not found"}}`
		}
	})

	callPrefs := func(method, body, caps string, wantCode int) AIAssistStatusResponse {
		t.Helper()
		req := httptest.NewRequest(method, "/gateway/ai-assist/prefs", strings.NewReader(body))
		if caps != "" {
			req.Header.Set(assistCapabilities, caps)
		}
		rec := httptest.NewRecorder()
		p.HandleAIAssistPrefs(rec, req)
		if rec.Code != wantCode {
			t.Fatalf("%s %s (caps=%q): want=%d got=%d body=%s", method, body, caps, wantCode, rec.Code, rec.Body.String())
		}
		var st AIAssistStatusResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &st)
		return st
	}

	// 1. Validation: primary engine rejects openai_mt; openai_mt requires Base URL & Model ID; invalid protocol returns 400.
	callPrefs("POST", `{"engineMode":"openai_mt"}`, advertisedAssistCapabilities, 400)
	callPrefs("POST", `{"translateEngineMode":"openai_mt","translateCustomModel":"hy-mt2-dev"}`, advertisedAssistCapabilities, 400)
	callPrefs("POST", `{"translateEngineMode":"openai_mt","translateCustomBaseUrl":"https://nmt.invalid/v1"}`, advertisedAssistCapabilities, 400)
	callPrefs("POST", `{"translationProtocol":"bogus_proto"}`, advertisedAssistCapabilities, 400)

	// 2. Configure openai_mt WITHOUT API key (optional key for local/self-hosted gateways) + testConnection.
	st := callPrefs("POST", `{
		"translateEngineMode":"openai_mt",
		"translateCustomBaseUrl":"https://nmt.invalid/v1",
		"translateCustomModel":"hy-mt2-dev",
		"translationProtocol":"direct_mt",
		"titleTranslateEnabled":true,
		"chapterTitleTranslateEnabled":true,
		"stepPlanTranslateEnabled":true,
		"focusTranslateEnabled":true,
		"stepDetailTranslateEnabled":true,
		"swarmTranslateEnabled":true,
		"titleTranslateLang":"zh-Hans",
		"testConnection":true,
		"testTarget":"translate"
	}`, advertisedAssistCapabilities, 200)
	if !st.TranslateAvailable || !st.TranslateUsingCustomEngine || st.TranslateHasCustomAPIKey {
		t.Fatalf("unexpected openai_mt status: %+v", st)
	}
	if st.TestOK == nil || !*st.TestOK || !strings.Contains(st.TestMessage, "你好世界") {
		t.Fatalf("expected openai_mt testConnection to translate 'Hello world', got ok=%v msg=%q", st.TestOK, st.TestMessage)
	}
	foundMT := false
	for _, spec := range st.Providers {
		if spec.ID == engineOpenAIMT {
			foundMT = true
			if spec.Category != providerCategoryDedicatedMT || spec.TranslationOnly == nil || !*spec.TranslationOnly || spec.UsesModel == nil || !*spec.UsesModel || !spec.SupportsModelFetch {
				t.Fatalf("unexpected openai_mt provider spec: %+v", spec)
			}
		}
	}
	if !foundMT {
		t.Fatal("expected openai_mt provider in v2 capability status")
	}

	// 3. Remote /models fetch works on openai_mt even without API key and prioritizes MT models.
	modRec := httptest.NewRecorder()
	p.HandleAIAssistModels(modRec, httptest.NewRequest("POST", "/gateway/ai-assist/models", strings.NewReader(`{"engineMode":"openai_mt","customBaseUrl":"https://nmt.invalid/v1"}`)))
	if modRec.Code != 200 {
		t.Fatalf("models fetch status=%d body=%s", modRec.Code, modRec.Body.String())
	}
	var modResp AIAssistModelsResponse
	if err := json.Unmarshal(modRec.Body.Bytes(), &modResp); err != nil || len(modResp.Models) != 3 {
		t.Fatalf("unexpected models response: %+v err=%v", modResp, err)
	}
	if !isTranslationOnlyModelID(modResp.Models[0].ID) {
		t.Fatalf("expected MT model ranked first for openai_mt, got %+v", modResp.Models)
	}

	// 4. Capability negotiation: v1-only client hides openai_mt and gets 409 on translate write.
	v1Get := callPrefs("GET", "", translationCapability, 200)
	for _, spec := range v1Get.Providers {
		if spec.ID == engineOpenAIMT {
			t.Fatal("v1-only client should not receive openai_mt provider")
		}
	}
	callPrefs("PATCH", `{"translateEngineMode":"openai"}`, translationCapability, 409)

	// 5. All 6 translation pipelines execute via openai_mt with local code/placeholder protection and NO system-prompt split on ":\n\n".
	ctx := t.Context()
	writtenTitles := map[string]string{}
	p.titleWriteHook = func(_ context.Context, id, title string) error {
		writtenTitles[id] = title
		return nil
	}
	if tr, fail, err := p.translateAndApplyCandidates(ctx, []titleCandidate{{CascadeID: "mt-title", SourceTitle: "Run `go test`"}}, "zh-Hans", "Simplified Chinese"); err != nil || tr != 1 || fail != 0 || writtenTitles["mt-title"] != "运行 `go test`" {
		t.Fatalf("title pipeline failed: tr=%d fail=%d err=%v written=%v", tr, fail, err, writtenTitles)
	}
	for _, done := range p.scheduleStepPlanTranslationBatch("mt-plan", []string{"Run `go test`"}, "zh-Hans", "Simplified Chinese") {
		<-done
	}
	if got, ok := p.lookupLiveTextTranslation(liveTextKindStep, "zh-Hans", "Run `go test`"); !ok || got != "运行 `go test`" {
		t.Fatalf("step_plan pipeline failed: ok=%v got=%q", ok, got)
	}
	details := TrajectoryDetails{CascadeID: "mt-focus", ActiveFocus: "Run `go test`", Status: "CASCADE_RUN_STATUS_RUNNING"}
	p.EnsureLiveTextTranslatedForLiveActivity(ctx, &details, "zh-Hans")
	if details.ActiveFocus != "运行 `go test`" {
		t.Fatalf("focus pipeline failed: %q", details.ActiveFocus)
	}
	chapters := p.TranslateChapterTitles(ctx, []CascadeChapterTitle{{Title: "Run `go test`"}}, "zh-Hans")
	if len(chapters) != 1 || chapters[0].Title != "运行 `go test`" {
		t.Fatalf("chapter pipeline failed: %+v", chapters)
	}
	swarm := SwarmSnapshot{Title: "Run `go test`", View: &SwarmView{RunningSummary: "First swarm line\nSecond swarm line"}}
	p.ApplySwarmSnapshotTranslation(ctx, &swarm, "zh-Hans", 2*time.Second)
	if swarm.Title != "运行 `go test`" || swarm.View.RunningSummary != "第一行集群状态\n第二行集群状态" {
		t.Fatalf("swarm pipeline corrupted multiline or inline code: title=%q summary=%q", swarm.Title, swarm.View.RunningSummary)
	}
	// Step detail with ":\n\n" + inline code + [[MGY_0]] MUST NOT split into system prompt and MUST preserve placeholders!
	sdBody := `{"targetLang":"zh-Hans","items":[{"id":"s1","kind":"thought","text":"Here is the plan:\n\nRun ` + "`cache.go`" + ` and inspect [[MGY_0]]"}]}`
	sdRec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(sdRec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(sdBody)))
	if sdRec.Code != 200 {
		t.Fatalf("step_detail status=%d body=%s", sdRec.Code, sdRec.Body.String())
	}
	var sdResp AIAssistTranslateResponse
	if err := json.Unmarshal(sdRec.Body.Bytes(), &sdResp); err != nil {
		t.Fatal(err)
	}
	wantSD := "以下是计划：\n\n运行 `cache.go` 并检查 [[MGY_0]]"
	if sdResp.Translations["s1"] != wantSD {
		t.Fatalf("step_detail mismatch: want=%q got=%q", wantSD, sdResp.Translations["s1"])
	}

	// 6. Auto protocol on multi-language target ("ja") sends minimal_prompt containing target language!
	seenMu.Lock()
	seenMsgs = nil
	seenMu.Unlock()
	callPrefs("PATCH", `{"translateCustomModel":"HY-MT1.5-7B","translationProtocol":"auto"}`, advertisedAssistCapabilities, 200)
	jaBody := `{"targetLang":"ja","items":[{"id":"j1","kind":"thought","text":"Checking gateway cache"}]}`
	jaRec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(jaRec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(jaBody)))
	if jaRec.Code != 200 {
		t.Fatalf("ja status=%d body=%s", jaRec.Code, jaRec.Body.String())
	}
	seenMu.Lock()
	if len(seenMsgs) != 1 || len(seenMsgs[0]) != 1 || !strings.Contains(seenMsgs[0][0].Content, "Japanese (ja)") {
		t.Fatalf("expected minimal_prompt with target language for ja, got %+v", seenMsgs)
	}
	seenMu.Unlock()

	// 7. Switching away from openai_mt to openai resets TranslationProtocol (no ghost hijack), and switching back restores it!
	callPrefs("PATCH", `{"translationProtocol":"direct_mt"}`, advertisedAssistCapabilities, 200)
	sw := callPrefs("PATCH", `{"translateEngineMode":"openai","translateCustomBaseUrl":"https://llm.invalid/v1","translateCustomModel":"gpt-6-luna"}`, advertisedAssistCapabilities, 200)
	if sw.Prefs.TranslationProtocol != "" {
		t.Fatalf("expected TranslationProtocol reset when switching away from openai_mt, got %q", sw.Prefs.TranslationProtocol)
	}
	if p.prefersDirectMTTranslation("zh-Hans") {
		t.Fatal("stale direct_mt leaked into standard openai LLM after provider switch")
	}
	back := callPrefs("PATCH", `{"translateEngineMode":"openai_mt"}`, advertisedAssistCapabilities, 200)
	if back.Prefs.TranslateCustomBaseURL != "https://nmt.invalid/v1" || back.Prefs.TranslateCustomModel != "HY-MT1.5-7B" || back.Prefs.TranslationProtocol != "direct_mt" {
		t.Fatalf("expected openai_mt profile (baseUrl+model+protocol) restored on round-trip switch, got %+v", back.Prefs)
	}
}

func TestOpenAIMT_LocalizedNamesAndValidationErrors20Langs(t *testing.T) {
	// 1. Verify fixed OpenAI-Compatible MT provider names (compatible preserved in 6 langs, Thai direction fixed)
	wantNames := map[string]string{
		i18n.LangPtBR: "MT compatível com OpenAI",
		i18n.LangEs:   "MT compatible con OpenAI",
		i18n.LangFr:   "MT compatible OpenAI",
		i18n.LangId:   "MT Kompatibel OpenAI",
		i18n.LangIt:   "MT compatibile OpenAI",
		i18n.LangPl:   "MT zgodny z OpenAI",
		i18n.LangTh:   "โมเดลแปลภาษาเข้ากันได้กับ OpenAI",
	}
	for lang, want := range wantNames {
		if got := openAIMTLocalizedName(lang); got != want {
			t.Errorf("openAIMTLocalizedName(%s) = %q, want %q", lang, got, want)
		}
	}
	if arNotice := machineProvider(engineOpenAIMT, i18n.LangAr).Notice; strings.Contains(arNotice, "محلياً") || !strings.Contains(arNotice, "محليًا") {
		t.Errorf("ar openai_mt Notice tanwin mismatch: %q", arNotice)
	}
	if arFreeNotice := machineProvider(engineGoogle, i18n.LangAr).Notice; strings.Contains(arFreeNotice, "محلياً") || !strings.Contains(arFreeNotice, "محليًا") {
		t.Errorf("ar free MT Notice tanwin mismatch: %q", arFreeNotice)
	}

	// 2. Verify HandleAIAssistPrefs and HandleAIAssistModels return 20-lang localized validation errors
	p := machineProxy(t, func(req *http.Request) (int, string) {
		return 200, `{}`
	})
	for _, tc := range []struct {
		acceptLang string
		body       string
		wantSub    string
	}{
		{"zh-CN", `{"translateEngineMode":"openai_mt","translateCustomModel":"hy-mt2-dev"}`, "需要填写 Base URL"},
		{"ja-JP", `{"translateEngineMode":"openai_mt","translateCustomModel":"hy-mt2-dev"}`, "Base URL の入力が必要"},
		{"de-DE", `{"translateEngineMode":"openai_mt","translateCustomBaseUrl":"https://nmt.invalid/v1"}`, "Modell-ID erforderlich"},
		{"ar-SA", `{"translateEngineMode":"openai_mt","translateCustomBaseUrl":"https://nmt.invalid/v1"}`, "معرّف النموذج"},
		{"he-IL", `{"engineMode":"openai_mt"}`, "תרגום חכם"},
		{"ko-KR", `{"translateEngineMode":"deeplx"}`, "DeepLX에는 Base URL이 필요합니다"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(tc.body))
		req.Header.Set(assistCapabilities, advertisedAssistCapabilities)
		req.Header.Set("Accept-Language", tc.acceptLang)
		rec := httptest.NewRecorder()
		p.HandleAIAssistPrefs(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantSub) {
			t.Errorf("prefs(%s, %s): status=%d body=%s, want 400 containing %q", tc.acceptLang, tc.body, rec.Code, rec.Body.String(), tc.wantSub)
		}
	}

	modReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/models", strings.NewReader(`{"engineMode":"openai_mt"}`))
	modReq.Header.Set("Accept-Language", "zh-CN")
	modRec := httptest.NewRecorder()
	p.HandleAIAssistModels(modRec, modReq)
	if modRec.Code != http.StatusOK || !strings.Contains(modRec.Body.String(), "需要填写 Base URL") {
		t.Errorf("models(zh-CN): status=%d body=%s", modRec.Code, modRec.Body.String())
	}
}

func TestMachineOpenAIMT_TemperatureLockedFallbackAndCache(t *testing.T) {
	// 1. Standard OpenAI-compatible MT endpoint rejecting temperature=0.2 with HTTP 400
	//    strips temperature, retries, and caches omission by mode|host|modelID.
	const base = "https://mt-temp-locked.invalid/v1"
	const model = "kimi-k2.5-mt"
	fbKey := thinkingFallbackCacheKey(engineOpenAIMT, base, model)
	t.Cleanup(func() {
		customTemperatureOmitFallback.Delete(fbKey)
		customThinkingParamFallback.Delete(fbKey)
	})

	var mu sync.Mutex
	var tempSeen []bool
	p := machineProxy(t, func(req *http.Request) (int, string) {
		var body map[string]any
		_ = json.NewDecoder(req.Body).Decode(&body)
		_, hasTemp := body["temperature"]
		mu.Lock()
		tempSeen = append(tempSeen, hasTemp)
		mu.Unlock()
		if hasTemp {
			return http.StatusBadRequest, `{"error":{"message":"invalid temperature: only 1 is allowed for this model","type":"invalid_request_error"}}`
		}
		return http.StatusOK, `{"choices":[{"message":{"content":"你好世界"}}]}`
	})
	snap := translationSnapshot{mode: engineOpenAIMT, base: base, model: model, key: "sk-mt-test"}
	got1, err := p.translateMachine(t.Context(), snap, "zh-Hans", []string{"Hello world"})
	if err != nil || !slices.Equal(got1, []string{"你好世界"}) {
		t.Fatalf("first translateMachine failed: got=%v err=%v", got1, err)
	}
	got2, err := p.translateMachine(t.Context(), snap, "zh-Hans", []string{"Hello again"})
	if err != nil || !slices.Equal(got2, []string{"你好世界"}) {
		t.Fatalf("second translateMachine failed: got=%v err=%v", got2, err)
	}
	mu.Lock()
	gotTemps := append([]bool(nil), tempSeen...)
	mu.Unlock()
	if !slices.Equal(gotTemps, []bool{true, false, false}) {
		t.Fatalf("expected openai_mt temperature sequence [true false false], got %v", gotTemps)
	}

	// 2. Coexistence of temperature (via JSON param field) + thinking fallback on SiliconFlow MT.
	const sfBase = "https://api.siliconflow.cn/v1"
	const sfModel = "moonshotai/kimi-k2.5-mt-both"
	sfKey := thinkingFallbackCacheKey(engineOpenAIMT, sfBase, sfModel)
	t.Cleanup(func() {
		customTemperatureOmitFallback.Delete(sfKey)
		customThinkingParamFallback.Delete(sfKey)
	})
	var hits atomic.Int32
	p2 := machineProxy(t, func(req *http.Request) (int, string) {
		hits.Add(1)
		var body map[string]any
		_ = json.NewDecoder(req.Body).Decode(&body)
		_, hasTemp := body["temperature"]
		_, hasThinking := body["enable_thinking"]
		if hasTemp {
			return http.StatusBadRequest, `{"error":{"message":"only 1 is allowed for this model","param":"temperature"}}`
		}
		if hasThinking {
			return http.StatusUnprocessableEntity, `{"error":{"message":"unknown parameter: enable_thinking"}}`
		}
		return http.StatusOK, `{"choices":[{"message":{"content":"测试通过"}}]}`
	})
	snapSF := translationSnapshot{mode: engineOpenAIMT, base: sfBase, model: sfModel, key: "sk-sf-mt"}
	outSF, err := p2.translateMachine(t.Context(), snapSF, "zh-Hans", []string{"Check logs"})
	if err != nil || !slices.Equal(outSF, []string{"测试通过"}) {
		t.Fatalf("SF translateMachine failed: out=%v err=%v", outSF, err)
	}
	if hits.Load() != 3 {
		t.Fatalf("expected 3 attempts (temp->thinking->ok), got %d", hits.Load())
	}
	// Cached call should take exactly 1 hit.
	if outSF2, err := p2.translateMachine(t.Context(), snapSF, "zh-Hans", []string{"Check again"}); err != nil || !slices.Equal(outSF2, []string{"测试通过"}) {
		t.Fatalf("SF cached translateMachine failed: out=%v err=%v", outSF2, err)
	}
	if hits.Load() != 4 {
		t.Fatalf("expected 1 cached hit (total 4), got %d", hits.Load())
	}
}

func TestMachineYoudao_ProtocolAndNegotiation(t *testing.T) {
	const (
		appKey    = "4f8c1d9e2a7b3056"
		appSecret = "K9pQx7mR2vL8nT4wY6zB1cE5fH3jN0sD"
		packedKey = appKey + ":" + appSecret
	)

	// 1. Verify truncate & credential parsing/masking/redaction
	if got := youdaoTruncate("Hello world"); got != "Hello world" {
		t.Fatalf("short truncate = %q", got)
	}
	longText := "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if got := youdaoTruncate(longText); got != "012345678936QRSTUVWXYZ" {
		t.Fatalf("long truncate = %q", got)
	}
	if got := youdaoTruncate("一二三四五六七八九十甲乙丙丁戊己庚辛壬癸子"); got != "一二三四五六七八九十21乙丙丁戊己庚辛壬癸子" {
		t.Fatalf("unicode truncate = %q", got)
	}
	if ak, sk, ok := parseYoudaoCredentials(packedKey); !ok || ak != appKey || sk != appSecret {
		t.Fatalf("parseYoudaoCredentials valid failed: ak=%q sk=%q ok=%v", ak, sk, ok)
	}
	if ak, sk, ok := parseYoudaoCredentials(appKey + "：" + appSecret); !ok || ak != appKey || sk != appSecret {
		t.Fatalf("parseYoudaoCredentials fullwidth colon failed: ak=%q sk=%q ok=%v", ak, sk, ok)
	}
	for _, bad := range []string{"", "onlykey", "onlykey:", ":onlysecret", "a b:secret", "key:sec ret", "key:sec\nret"} {
		if _, _, ok := parseYoudaoCredentials(bad); ok {
			t.Fatalf("expected invalid credentials for %q", bad)
		}
	}
	masked := maskYoudaoCredential(packedKey)
	if masked != "4f8c••••3056" || strings.Contains(masked, "N0sD") || strings.Contains(masked, "K9pQ") {
		t.Fatalf("maskYoudaoCredential leaked or mismatched: %q", masked)
	}
	redacted := redactCustomAIAssistError(fmt.Errorf("upstream failed with key=%s secret=%s pair=%s", appKey, appSecret, packedKey), packedKey)
	if strings.Contains(redacted, appKey) || strings.Contains(redacted, appSecret) {
		t.Fatalf("redactCustomAIAssistError leaked Youdao credentials: %q", redacted)
	}

	// 2. Verify all 20 target languages map cleanly for Youdao
	for _, tc := range []struct{ in, want string }{
		{"zh-Hans", "zh-CHS"}, {"zh-Hant", "zh-CHT"}, {"pt-BR", "pt"},
		{"en", "en"}, {"ja", "ja"}, {"ko", "ko"}, {"he", "he"}, {"ms", "ms"}, {"uk", "uk"},
	} {
		if got, err := machineLanguage(engineYoudao, tc.in); err != nil || got != tc.want {
			t.Fatalf("machineLanguage(youdao, %q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}

	// 3. Verify standard /api v3 SHA256 signature, code placeholder protection, and /v2/api batch endpoint
	var v1Hits, v2Hits atomic.Int32
	p := machineProxy(t, func(req *http.Request) (int, string) {
		raw, _ := io.ReadAll(req.Body)
		vals, err := url.ParseQuery(string(raw))
		if err != nil {
			t.Errorf("parse form: %v", err)
			return 400, `{}`
		}
		if vals.Get("signType") != "v3" || vals.Get("appKey") != appKey || vals.Get("from") != "auto" {
			t.Errorf("unexpected form fields: %v", vals)
			return 400, `{}`
		}
		salt := vals.Get("salt")
		curtime := vals.Get("curtime")
		qs := vals["q"]
		joined := strings.Join(qs, "")
		wantSign := youdaoSignV3(appKey, youdaoTruncate(joined), salt, curtime, appSecret)
		if vals.Get("sign") != wantSign {
			t.Errorf("signature mismatch: got=%s want=%s for q=%v", vals.Get("sign"), wantSign, qs)
			return 200, `{"errorCode":"202"}`
		}
		if req.URL.Path == "/v2/api" {
			v2Hits.Add(1)
			var results []map[string]string
			for _, q := range qs {
				results = append(results, map[string]string{"translation": "批译:" + q})
			}
			b, _ := json.Marshal(map[string]any{"errorCode": "0", "translateResults": results})
			return 200, string(b)
		}
		v1Hits.Add(1)
		if req.URL.Path != "/api" {
			t.Errorf("unexpected path %q", req.URL.Path)
		}
		q := vals.Get("q")
		if q == "trigger-411" {
			return 200, `{"errorCode":"411"}`
		}
		if q == "trigger-110" {
			return 200, `{"errorCode":"110"}`
		}
		return 200, fmt.Sprintf(`{"errorCode":"0","translation":[%q]}`, "译:"+q)
	})

	snap := translationSnapshot{mode: engineYoudao, base: "https://youdao.invalid", key: packedKey}
	got, err := p.translateMachine(t.Context(), snap, "zh-Hans", []string{"Open `config.go` now", "Hello world"})
	if err != nil || !slices.Equal(got, []string{"译:Open `config.go` now", "译:Hello world"}) {
		t.Fatalf("youdao /api failed: got=%v err=%v", got, err)
	}
	if v1Hits.Load() != 2 {
		t.Fatalf("expected 2 /api hits, got %d", v1Hits.Load())
	}

	// Batch /v2/api when explicitly configured
	batchSnap := translationSnapshot{mode: engineYoudao, base: "https://youdao.invalid/v2/api", key: packedKey}
	batchGot, err := p.translateMachine(t.Context(), batchSnap, "zh-Hant", []string{"First line", "Second line"})
	if err != nil || !slices.Equal(batchGot, []string{"批译:First line", "批译:Second line"}) || v2Hits.Load() != 1 {
		t.Fatalf("youdao /v2/api failed: got=%v err=%v hits=%d", batchGot, err, v2Hits.Load())
	}

	// Error code 110 -> clear 403/service-not-bound diagnostic
	if _, err := p.translateMachine(t.Context(), snap, "zh-Hans", []string{"trigger-110"}); err == nil || !strings.Contains(err.Error(), "110") {
		t.Fatalf("expected error 110, got %v", err)
	}

	// Error code 411 -> triggers cooldown and subsequent non-bypass call fails with cooling down
	if _, err := p.translateMachine(t.Context(), snap, "zh-Hans", []string{"trigger-411"}); err == nil || !strings.Contains(err.Error(), "411") {
		t.Fatalf("expected error 411, got %v", err)
	}
	if _, err := p.translateMachine(t.Context(), snap, "zh-Hans", []string{"Hello world"}); err == nil || !strings.Contains(err.Error(), "cooling down") {
		t.Fatalf("expected cooldown after 411, got %v", err)
	}

	// 4. Prefs API: reject incomplete credentials with 400, save valid credentials, test connection, and enforce v3 capability guard
	callPrefs := func(method, body, capHeader string, wantStatus int) AIAssistStatusResponse {
		t.Helper()
		req := httptest.NewRequest(method, "/gateway/ai-assist/prefs", strings.NewReader(body))
		if capHeader != "" {
			req.Header.Set(assistCapabilities, capHeader)
		}
		req.Header.Set("Accept-Language", "zh-CN")
		rec := httptest.NewRecorder()
		p.HandleAIAssistPrefs(rec, req)
		if rec.Code != wantStatus {
			t.Fatalf("%s %s (cap=%q): status=%d want=%d body=%s", method, body, capHeader, rec.Code, wantStatus, rec.Body.String())
		}
		var out AIAssistStatusResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}

	// Incomplete credential rejected before persisting
	callPrefs("POST", `{"translateEngineMode":"youdao","translateCustomApiKey":"onlyAppKey"}`, advertisedAssistCapabilities, 400)
	// Save valid Youdao credentials + test connection
	saved := callPrefs("POST", fmt.Sprintf(`{"translateEngineMode":"youdao","translateCustomBaseUrl":"https://youdao.invalid","translateCustomApiKey":%q,"testConnection":true,"testTarget":"translate"}`, packedKey), advertisedAssistCapabilities, 200)
	if !saved.TranslateAvailable || !saved.TranslateHasCustomAPIKey || saved.TranslateMaskedAPIKey != "4f8c••••3056" {
		t.Fatalf("unexpected saved status: avail=%v hasKey=%v masked=%q", saved.TranslateAvailable, saved.TranslateHasCustomAPIKey, saved.TranslateMaskedAPIKey)
	}
	if saved.TestOK == nil || !*saved.TestOK || !strings.Contains(saved.TestMessage, "有道智云") {
		t.Fatalf("expected test pass with localized Youdao name, got ok=%v msg=%q", saved.TestOK, saved.TestMessage)
	}
	var foundSpec *AIAssistProviderSpec
	for i := range saved.Providers {
		if saved.Providers[i].ID == engineYoudao {
			foundSpec = &saved.Providers[i]
			break
		}
	}
	if foundSpec == nil || foundSpec.Category != providerCategoryMachineAPI || foundSpec.CredentialFormat != credentialFormatAppKeySecret || foundSpec.DefaultBaseURL != "https://openapi.youdao.com" {
		t.Fatalf("unexpected Youdao provider spec: %+v", foundSpec)
	}

	// v2-only legacy client must NOT see youdao provider/slot and gets 409 on translate write while youdao is active
	v2Cap := translationCapability + "," + dedicatedMTCapability
	v2Status := callPrefs("GET", "", v2Cap, 200)
	for _, spec := range v2Status.Providers {
		if spec.ID == engineYoudao {
			t.Fatalf("v2-only client should not receive youdao provider spec")
		}
	}
	for slot := range v2Status.SavedKeySlots {
		if strings.HasPrefix(slot, engineYoudao+"|") {
			t.Fatalf("v2-only client should not see youdao saved key slot: %q", slot)
		}
	}
	callPrefs("POST", `{"translateEngineMode":"openai"}`, v2Cap, 409)
}

type failingMachineTransport func(*http.Request) (*http.Response, error)

func (fn failingMachineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestMachineTransportErrorDiagnosticPreservedAndRedacted(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", "")
	t.Setenv("MGY_AI_ASSIST_API_KEY", "")

	// 1. Bing Translate connection test surfaces the real transport error instead of opaque "translation request failed".
	p := &Proxy{}
	t.Cleanup(p.Shutdown)
	p.aiAssistHTTPClient().Transport = failingMachineTransport(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("dial tcp: lookup edge.microsoft.com: no such host")
	})
	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", strings.NewReader(`{"translateEngineMode":"bing_translate","testConnection":true,"testTarget":"translate"}`))
	req.Header.Set(assistCapabilities, advertisedAssistCapabilities)
	req.Header.Set("Accept-Language", "zh-CN")
	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var status AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.TestOK == nil || *status.TestOK {
		t.Fatalf("expected test failure, got ok=%v msg=%q", status.TestOK, status.TestMessage)
	}
	if status.TestMessage == "translation request failed" || !strings.Contains(status.TestMessage, "no such host") {
		t.Fatalf("expected underlying transport diagnostic, got %q", status.TestMessage)
	}

	// 2. Credentials embedded in transport errors (DeepL key, Youdao appKey/appSecret) remain redacted.
	ver := p.aiAssistPrefs.translateVersion.Load()
	deeplKey := "11112222-3333-4444-5555-666677778888:fx"
	p.aiAssistHTTPClient().Transport = failingMachineTransport(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("tls handshake failed with key=%s", deeplKey)
	})
	_, err := p.translateMachine(t.Context(), translationSnapshot{mode: engineDeepL, key: deeplKey, version: ver}, "zh-Hans", []string{"Hello"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), deeplKey) || !strings.Contains(err.Error(), "tls handshake failed") {
		t.Fatalf("expected redacted transport diagnostic, got %q", err.Error())
	}

	appKey := "4f8c9a12b7e03056"
	appSecret := "superSecretYoudaoToken987654"
	packed := appKey + ":" + appSecret
	p.aiAssistHTTPClient().Transport = failingMachineTransport(func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("connection reset appKey=%s secret=%s", appKey, appSecret)
	})
	_, err = p.translateMachine(t.Context(), translationSnapshot{mode: engineYoudao, base: "https://openapi.youdao.com", key: packed, version: ver}, "zh-Hans", []string{"Hello"})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), appKey) || strings.Contains(err.Error(), appSecret) || !strings.Contains(err.Error(), "connection reset") {
		t.Fatalf("expected redacted Youdao transport diagnostic, got %q", err.Error())
	}
}

func TestMachineProtectPowerShellAndCommandLines(t *testing.T) {
	// 1. Standalone PowerShell / Windows commands must be detected as shell commands and skipped by protectMachineText.
	shellLines := []string{
		`Select-Object Name, Length, LastWriteTime`,
		`Get-ChildItem -Recurse | Where-Object { $_.Length -gt 0 } | Select-Object -First 5 FullName, LastWriteTime`,
		`PS C:\Users\dev> powershell -NoProfile -Command "Get-Process | Select-Object Name, Id"`,
		`Format-Table -AutoSize Name, Status`,
		`pwsh -NoProfile -File .\scripts\check.ps1`,
	}
	for _, cmd := range shellLines {
		if !looksLikeShellCommand(cmd) {
			t.Errorf("looksLikeShellCommand(%q) = false, want true", cmd)
		}
		if stepDetailNeedsTranslation(cmd, "zh-Hans") {
			t.Errorf("stepDetailNeedsTranslation(%q, zh-Hans) = true, want false", cmd)
		}
		lines := protectMachineText(cmd, false)
		if len(lines) != 1 || lines[0].body != "" || lines[0].local != cmd {
			t.Errorf("protectMachineText(%q) should keep raw shell command untouched: body=%q local=%q", cmd, lines[0].body, lines[0].local)
		}
	}

	// 2. Ordinary English prose with hyphens or slashes must NOT be misclassified or over-protected.
	proseSamples := []string{
		"Verify real-time side-question translation on Windows desktop web.",
		"Get started with the high-level guide before switching accounts.",
		"Select an option from the drop-down menu and save changes.",
	}
	for _, prose := range proseSamples {
		if looksLikeShellCommand(prose) {
			t.Errorf("looksLikeShellCommand(%q) = true, want false", prose)
		}
		lines := protectMachineText(prose, false)
		if len(lines) != 1 || lines[0].body != prose || len(lines[0].values) != 0 {
			t.Errorf("protectMachineText(%q) over-protected prose: body=%q values=%v", prose, lines[0].body, lines[0].values)
		}
	}

	// 3. Prefixed command lines and prose containing inline PowerShell cmdlets + PascalCase property lists
	//    must replace the PowerShell segment with a placeholder so MT (e.g. Youdao) never translates cmdlets/properties.
	mixedCases := []struct {
		input       string
		mustHide    []string
		fakeMT      func(body string) string
		wantRestored string
	}{
		{
			input:    "Ran command: Get-Process | Select-Object -First 5 Name, Id",
			mustHide: []string{"Get-Process", "Select-Object", "Name", "Id", "-First"},
			fakeMT: func(body string) string {
				return strings.Replace(body, "Ran command:", "已运行命令：", 1)
			},
			wantRestored: "已运行命令： Get-Process | Select-Object -First 5 Name, Id",
		},
		{
			input:    "Ran Get-ChildItem -Recurse | Select-Object Name, LastWriteTime",
			mustHide: []string{"Get-ChildItem", "Select-Object", "Name", "LastWriteTime"},
			fakeMT: func(body string) string {
				return strings.Replace(body, "Ran ", "已运行 ", 1)
			},
			wantRestored: "已运行 Get-ChildItem -Recurse | Select-Object Name, LastWriteTime",
		},
		{
			input:    "Filtered results using Select-Object -First 10 Name, Length, LastWriteTime before export",
			mustHide: []string{"Select-Object", "-First", "Name", "Length", "LastWriteTime"},
			fakeMT: func(body string) string {
				s := strings.Replace(body, "Filtered results using", "使用以下规则筛选结果：", 1)
				return strings.Replace(s, "before export", "后再导出", 1)
			},
			wantRestored: "使用以下规则筛选结果： Select-Object -First 10 Name, Length, LastWriteTime 后再导出",
		},
	}
	for _, tc := range mixedCases {
		lines := protectMachineText(tc.input, false)
		if len(lines) != 1 || lines[0].body == "" {
			t.Fatalf("protectMachineText(%q) unexpected lines=%+v", tc.input, lines)
		}
		for _, tok := range tc.mustHide {
			if strings.Contains(lines[0].body, tok) {
				t.Fatalf("token %q leaked into outbound MT body %q (input=%q)", tok, lines[0].body, tc.input)
			}
		}
		got, ok := lines[0].restore(tc.fakeMT(lines[0].body), false)
		if !ok || got != tc.wantRestored {
			t.Fatalf("restore(%q) = (%q, %v), want (%q, true)", tc.input, got, ok, tc.wantRestored)
		}
	}

	// 4. End-to-end Youdao API check via /gateway/ai-assist/translate:
	//    pure PowerShell snippet never hits Youdao, and inline Select-Object properties survive round-trip verbatim.
	var seenQueries []string
	var seenMu sync.Mutex
	p := machineProxy(t, func(req *http.Request) (int, string) {
		bodyBytes, _ := io.ReadAll(req.Body)
		vals, _ := url.ParseQuery(string(bodyBytes))
		q := vals.Get("q")
		seenMu.Lock()
		seenQueries = append(seenQueries, q)
		seenMu.Unlock()
		if strings.Contains(q, "Select-Object") || strings.Contains(q, "LastWriteTime") {
			t.Errorf("PowerShell cmdlet or property leaked to Youdao API: q=%q", q)
		}
		tr := strings.Replace(q, "Filtered entries with", "筛选条目使用", 1)
		tr = strings.Replace(tr, "in workspace", "在工作区中", 1)
		raw, _ := json.Marshal(map[string]any{"errorCode": "0", "translation": []string{tr}})
		return 200, string(raw)
	})
	_, err := p.aiAssistPrefs.Update(AIAssistPrefsPatch{
		TranslateEngineMode:        new(engineYoudao),
		TranslateCustomBaseURL:     new("https://openapi.youdao.com/api"),
		TranslateCustomAPIKey:      new("app123456:secret654321"),
		TitleTranslateLang:         new("zh-Hans"),
		StepDetailTranslateEnabled: new(true),
		FocusTranslateEnabled:      new(true),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := `{"targetLang":"zh-Hans","client":"desktop","sourceModule":"desktop.step_header","items":[` +
		`{"id":"raw_ps","kind":"tool_title","text":"Select-Object Name, Length, LastWriteTime"},` +
		`{"id":"mixed_ps","kind":"tool_title","text":"Filtered entries with Select-Object -First 3 Name, LastWriteTime in workspace"}` +
		`]}`
	rec := httptest.NewRecorder()
	p.HandleAIAssistTranslate(rec, httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/translate", strings.NewReader(payload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp AIAssistTranslateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if _, sent := resp.Translations["raw_ps"]; sent {
		t.Fatalf("raw PowerShell command should not be translated, got %q", resp.Translations["raw_ps"])
	}
	wantMixed := "筛选条目使用 Select-Object -First 3 Name, LastWriteTime 在工作区中"
	if got := resp.Translations["mixed_ps"]; got != wantMixed {
		t.Fatalf("mixed_ps = %q, want %q", got, wantMixed)
	}
	if len(seenQueries) != 1 {
		t.Fatalf("expected exactly 1 Youdao query (mixed_ps only), got %d: %v", len(seenQueries), seenQueries)
	}
}
