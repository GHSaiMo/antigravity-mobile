package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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
				if mode != engineGoogle && req.Header.Get("Content-Type") != "application/json" {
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
				default:
					if !strings.Contains(string(raw), `"q":["Open {0}","Email {0}"]`) || !strings.Contains(string(raw), `"api_key":"token"`) || req.URL.Path != "/translate" {
						t.Error(string(raw), req.URL)
					}
					return 200, `{"translatedText":["打开 {0}","坏项"]}`
				}
			})
			snap := translationSnapshot{mode: mode, base: "https://test.invalid", key: "token"}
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
	if rec.Code != status || rec.Header().Get(assistCapabilities) != translationCapability || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Header().Get("Vary"), assistCapabilities) {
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
		rec := httptest.NewRecorder()
		p.HandleAIAssistModels(rec, httptest.NewRequest("POST", "/", strings.NewReader(`{"engineMode":"`+mode+`","customBaseUrl":"http://169.254.169.254"}`)))
		if rec.Code != 400 || rec.Header().Get(assistCapabilities) != translationCapability || !strings.Contains(rec.Body.String(), "models") {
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
