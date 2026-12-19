package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func synthSpeechPCM16(sampleRate, durationMs int, amp float64) []byte {
	n := sampleRate * durationMs / 1000
	out := make([]byte, n*2)
	for i := 0; i < n; i++ {
		v := math.Sin(2 * math.Pi * 440.0 * float64(i) / float64(sampleRate))
		s := int16(v * amp * 32767.0)
		binary.LittleEndian.PutUint16(out[i*2:i*2+2], uint16(s))
	}
	return out
}

func TestCustomSTTUtilities(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"http://127.0.0.1:8000", "http://127.0.0.1:8000/v1/audio/transcriptions"},
		{"http://127.0.0.1:8000/", "http://127.0.0.1:8000/v1/audio/transcriptions"},
		{"http://127.0.0.1:8000/v1", "http://127.0.0.1:8000/v1/audio/transcriptions"},
		{"http://127.0.0.1:8000/v1/", "http://127.0.0.1:8000/v1/audio/transcriptions"},
		{"http://127.0.0.1:8000/v1/audio/transcriptions", "http://127.0.0.1:8000/v1/audio/transcriptions"},
		{"http://127.0.0.1:8080/inference", "http://127.0.0.1:8080/inference"},
		{"https://api.groq.com/openai/v1", "https://api.groq.com/openai/v1/audio/transcriptions"},
	}
	for _, tc := range cases {
		got, err := resolveDictationTranscriptionURL(tc.in)
		if err != nil {
			t.Fatalf("resolveDictationTranscriptionURL(%q) err=%v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("resolveDictationTranscriptionURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	raw := "<|zh|><|NEUTRAL|><|Speech|><|woitn|>  你好世界\n测试  "
	if got := cleanSTTTranscript(raw); got != "你好世界 测试" {
		t.Fatalf("cleanSTTTranscript = %q, want %q", got, "你好世界 测试")
	}

	pcm := synthSpeechPCM16(16000, 250, 0.25)
	wav := encodePCM16ToWAV(pcm, 16000)
	if len(wav) != 44+len(pcm) {
		t.Fatalf("wav len = %d, want %d", len(wav), 44+len(pcm))
	}
	if string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" || string(wav[36:40]) != "data" {
		t.Fatalf("invalid WAV header: %q / %q / %q", wav[0:4], wav[8:12], wav[36:40])
	}
	if sr := binary.LittleEndian.Uint32(wav[24:28]); sr != 16000 {
		t.Fatalf("wav sampleRate = %d, want 16000", sr)
	}
	if rms := pcm16RMS(pcm); rms < 0.1 {
		t.Fatalf("speech pcm RMS = %f, expected > 0.1", rms)
	}
	if rms := pcm16RMS(make([]byte, 3200)); rms != 0 {
		t.Fatalf("silent pcm RMS = %f, expected 0", rms)
	}
}

func TestCustomSTTPrefsAndWebSocketDictation(t *testing.T) {
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", filepath.Join(t.TempDir(), "ai_assist_prefs.json"))
	t.Setenv("MGY_STT_BASE_URL", "")
	t.Setenv("MGY_STT_API_KEY", "")

	var callCount atomic.Int32
	var lastAuth atomic.Value
	var lastModel atomic.Value
	var lastLang atomic.Value
	var failNext atomic.Bool

	sttSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		if failNext.Load() {
			http.Error(w, `{"error":{"message":"local sensevoice unavailable"}}`, http.StatusServiceUnavailable)
			return
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing file", http.StatusBadRequest)
			return
		}
		wavBytes, _ := io.ReadAll(file)
		_ = file.Close()
		if !bytes.HasPrefix(wavBytes, []byte("RIFF")) || hdr.Filename != "audio.wav" {
			http.Error(w, "invalid wav upload", http.StatusBadRequest)
			return
		}
		lastAuth.Store(r.Header.Get("Authorization"))
		lastModel.Store(r.FormValue("model"))
		lastLang.Store(r.FormValue("language"))
		n := callCount.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"text": "<|zh|><|NEUTRAL|><|Speech|><|woitn|>第" + string(rune('0'+n)) + "句",
		})
	}))
	defer sttSrv.Close()

	// Proxy with NO Antigravity upstream (insp == nil) must still serve custom STT!
	p := &Proxy{}

	// 1. Configure custom STT + run testConnection (testTarget="dictation")
	patchBody := map[string]interface{}{
		"dictationEngineMode": "openai_stt",
		"dictationBaseUrl":    sttSrv.URL + "/v1",
		"dictationModel":      "FunAudioLLM/SenseVoiceSmall",
		"dictationLanguage":   "zh",
		"dictationApiKey":     "sk-stt-secret-1234567890",
		"testConnection":      true,
		"testTarget":          "dictation",
	}
	rawPatch, _ := json.Marshal(patchBody)
	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", bytes.NewReader(rawPatch))
	rec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /gateway/ai-assist/prefs status=%d body=%s", rec.Code, rec.Body.String())
	}
	var st AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.TestOK == nil || !*st.TestOK {
		t.Fatalf("expected dictation testOk=true, got %+v", st)
	}
	if !st.DictationUsingCustomEngine || !st.DictationAvailable || !st.DictationHasCustomAPIKey {
		t.Fatalf("unexpected dictation status flags: %+v", st)
	}
	if strings.Contains(rec.Body.String(), "sk-stt-secret-1234567890") {
		t.Fatalf("API key leaked in cleartext response: %s", rec.Body.String())
	}
	if got, _ := lastAuth.Load().(string); got != "Bearer sk-stt-secret-1234567890" {
		t.Fatalf("Authorization = %q, want Bearer key", got)
	}
	if got, _ := lastModel.Load().(string); got != "FunAudioLLM/SenseVoiceSmall" {
		t.Fatalf("model = %q", got)
	}
	if got, _ := lastLang.Load().(string); got != "zh" {
		t.Fatalf("language = %q", got)
	}

	// Reset callCount for WebSocket dictation tests
	callCount.Store(0)

	gwSrv := httptest.NewServer(http.HandlerFunc(p.HandleAudioDictate))
	defer gwSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(gwSrv.URL, "http") + "/gateway/audio/dictate?cascadeId=test-opus&mimeType=audio/pcm;rate=16000"

	// 2. End-to-end WS dictation: 1.4s speech + 0.8s pause (mid-stream flush) + 0.5s speech + {"type":"end"}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial dictate ws: %v", err)
	}
	defer conn.Close()

	// Send chunks in 200ms slices
	sendSlices := func(pcm []byte) {
		const sliceBytes = 16000 * 2 * 200 / 1000 // 200ms = 6400 bytes
		for off := 0; off < len(pcm); off += sliceBytes {
			end := off + sliceBytes
			if end > len(pcm) {
				end = len(pcm)
			}
			if err := conn.WriteMessage(websocket.BinaryMessage, pcm[off:end]); err != nil {
				t.Fatalf("write binary pcm: %v", err)
			}
		}
	}
	sendSlices(synthSpeechPCM16(16000, 1400, 0.25))
	sendSlices(make([]byte, 16000*2*800/1000)) // 800ms silence -> triggers VAD-lite flush #1
	sendSlices(synthSpeechPCM16(16000, 500, 0.25))
	if err := conn.WriteJSON(map[string]string{"type": "end"}); err != nil {
		t.Fatalf("write end: %v", err)
	}

	var texts []string
	gotComplete := false
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, msgBytes, rErr := conn.ReadMessage()
		if rErr != nil {
			break
		}
		var m map[string]interface{}
		if json.Unmarshal(msgBytes, &m) == nil {
			if txt, ok := m["text"].(string); ok && txt != "" {
				texts = append(texts, txt)
			}
			if m["type"] == "complete" {
				gotComplete = true
				break
			}
			if m["type"] == "error" {
				t.Fatalf("unexpected ws error: %s", string(msgBytes))
			}
		}
	}
	if !gotComplete {
		t.Fatalf("expected complete frame from custom STT ws")
	}
	if len(texts) != 2 || texts[0] != "第1句" || texts[1] != "第2句" {
		t.Fatalf("unexpected transcripts = %v, want [第1句 第2句]", texts)
	}

	// 3. Pure silence tap must skip calling STT (anti-hallucination) and still send complete
	beforeCalls := callCount.Load()
	connSil, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial silent ws: %v", err)
	}
	defer connSil.Close()
	_ = connSil.WriteMessage(websocket.BinaryMessage, make([]byte, 16000*2*400/1000))
	_ = connSil.WriteJSON(map[string]string{"type": "end"})
	_ = connSil.SetReadDeadline(time.Now().Add(3 * time.Second))
	silComplete := false
	for {
		_, msgBytes, rErr := connSil.ReadMessage()
		if rErr != nil {
			break
		}
		if strings.Contains(string(msgBytes), `"type":"complete"`) {
			silComplete = true
			break
		}
	}
	if !silComplete || callCount.Load() != beforeCalls {
		t.Fatalf("silent tap: complete=%v calls delta=%d, want true / 0", silComplete, callCount.Load()-beforeCalls)
	}

	// 4. Failing local STT returns error (never silently falls back to Google)
	failNext.Store(true)
	connErr, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial err ws: %v", err)
	}
	defer connErr.Close()
	_ = connErr.WriteMessage(websocket.BinaryMessage, synthSpeechPCM16(16000, 400, 0.25))
	_ = connErr.WriteJSON(map[string]string{"type": "end"})
	_ = connErr.SetReadDeadline(time.Now().Add(3 * time.Second))
	gotErrFrame := false
	for {
		_, msgBytes, rErr := connErr.ReadMessage()
		if rErr != nil {
			break
		}
		if strings.Contains(string(msgBytes), `"type":"error"`) && strings.Contains(string(msgBytes), "local sensevoice unavailable") {
			gotErrFrame = true
			break
		}
	}
	if !gotErrFrame {
		t.Fatalf("expected custom_stt_failed error frame when local STT returns 503")
	}
}

func TestCustomSTTPromptAndRefineFallback(t *testing.T) {
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", filepath.Join(t.TempDir(), "ai_assist_prefs.json"))
	t.Setenv("MGY_STT_BASE_URL", "")
	t.Setenv("MGY_STT_API_KEY", "")

	var gotPrompt atomic.Value
	sttSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotPrompt.Store(r.FormValue("prompt"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text":"呃 那个 帮我看一下 multigravity 的提交记录"}`))
	}))
	defer sttSrv.Close()

	var refineFail atomic.Bool
	var refinePromptSeen atomic.Value
	refineSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refineFail.Load() {
			http.Error(w, `{"error":{"message":"upstream busy"}}`, http.StatusServiceUnavailable)
			return
		}
		body, _ := io.ReadAll(r.Body)
		refinePromptSeen.Store(string(body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"帮我看一下 Multigravity 的提交记录。"}}]}`))
	}))
	defer refineSrv.Close()

	p := &Proxy{}
	reqBody := map[string]interface{}{
		"dictationEngineMode":       "openai_stt",
		"dictationBaseUrl":          sttSrv.URL + "/v1",
		"dictationModel":            "FunAudioLLM/SenseVoiceSmall",
		"dictationLanguage":         "zh",
		"dictationPrompt":           "Multigravity, Antigravity, SenseVoice",
		"dictationRefineEnabled":    true,
		"dictationRefineEngineMode": "custom",
		"dictationRefineBaseUrl":    refineSrv.URL + "/v1",
		"dictationRefineModel":      "deepseek-chat",
		"dictationRefineApiKey":     "test-refine-key-placeholder",
	}
	raw, _ := json.Marshal(reqBody)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", bytes.NewReader(raw))
	req.Host = "127.0.0.1:58900"
	p.HandleAIAssistPrefs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save prefs HTTP %d: %s", rec.Code, rec.Body.String())
	}
	var status AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.DictationRefineAvailable || !status.DictationRefineHasCustomAPIKey {
		t.Fatalf("expected refine ready with key, got avail=%v hasKey=%v", status.DictationRefineAvailable, status.DictationRefineHasCustomAPIKey)
	}
	if strings.Contains(rec.Body.String(), "test-refine-key-placeholder") {
		t.Fatalf("refine API key leaked in status JSON")
	}

	cfg := p.activeCustomDictationConfig()
	rawText, err := p.callCustomSTTTranscription(t.Context(), cfg, synthSpeechPCM16(16000, 300, 0.2), 16000, "127.0.0.1:58900", "zh-CN")
	if err != nil {
		t.Fatalf("callCustomSTTTranscription err=%v", err)
	}
	if gotPrompt.Load() != "Multigravity, Antigravity, SenseVoice" {
		t.Fatalf("expected prompt field forwarded, got %v", gotPrompt.Load())
	}
	polished := p.refineDictationTranscript(t.Context(), cfg, rawText, "127.0.0.1:58900", "zh-CN")
	if polished != "帮我看一下 Multigravity 的提交记录。" {
		t.Fatalf("refined text = %q", polished)
	}
	if s, _ := refinePromptSeen.Load().(string); !strings.Contains(s, "Multigravity, Antigravity, SenseVoice") {
		t.Fatalf("expected hotwords injected into refine system prompt")
	}

	// Verify graceful fallback on refine error
	refineFail.Store(true)
	fallback := p.refineDictationTranscript(t.Context(), cfg, rawText, "127.0.0.1:58900", "zh-CN")
	if fallback != rawText {
		t.Fatalf("expected lossless fallback %q, got %q", rawText, fallback)
	}
}

func TestDictationRefineInheritMultiProtocolAndEndOfUtteranceOnce(t *testing.T) {
	t.Setenv("MGY_AI_ASSIST_PREFS_PATH", filepath.Join(t.TempDir(), "ai_assist_prefs.json"))
	t.Setenv("MGY_STT_BASE_URL", "")
	t.Setenv("MGY_STT_API_KEY", "")

	// 1. Verify cleanRefinedDictationOutput strips <think>, <transcript>, and outer quotes.
	cleaned := cleanRefinedDictationOutput("<think>check grammar</think>\n<transcript>\"帮我看一下提交记录。\"</transcript>")
	if cleaned != "帮我看一下提交记录。" {
		t.Fatalf("cleanRefinedDictationOutput = %q", cleaned)
	}

	// 2. Verify inherit mode works with unified AI Assist (e.g., Built-in / Gemini / Anthropic via CallLSModelResponse hook).
	var sttCalls atomic.Int32
	sttSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := sttCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_, _ = w.Write([]byte(`{"text":"呃 那个 第一段先看看"}`))
		} else {
			_, _ = w.Write([]byte(`{"text":"multigravity 的构建日志"}`))
		}
	}))
	defer sttSrv.Close()

	var refineCalls atomic.Int32
	var lastRefinePrompt atomic.Value
	p := &Proxy{
		lsModelResponseHook: func(ctx context.Context, prompt, modelEnum string) (string, error) {
			refineCalls.Add(1)
			lastRefinePrompt.Store(prompt)
			return "第一段先看看 Multigravity 的构建日志。", nil
		},
	}

	saveBody, _ := json.Marshal(map[string]interface{}{
		"engineMode":                "builtin",
		"dictationEngineMode":       "openai_stt",
		"dictationBaseUrl":          sttSrv.URL + "/v1",
		"dictationModel":            "SenseVoiceSmall",
		"dictationPrompt":           "Multigravity",
		"dictationRefineEnabled":    true,
		"dictationRefineEngineMode": "",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs", bytes.NewReader(saveBody))
	req.Host = "127.0.0.1:58900"
	p.HandleAIAssistPrefs(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save inherit prefs HTTP %d: %s", rec.Code, rec.Body.String())
	}
	var st AIAssistStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !st.DictationRefineAvailable {
		t.Fatalf("expected inherit refine available with builtin AI Assist")
	}

	// 3. Multi-segment WS dictation: emits raw mid-utterance segments, then refines ONCE at end with replace=true.
	wsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.HandleAudioDictate(w, r)
	}))
	defer wsSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(wsSrv.URL, "http") + "/gateway/audio/dictate?cascadeId=test-refine&mimeType=audio/pcm;rate=16000&supportsReplace=1"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial dictate ws: %v", err)
	}
	defer conn.Close()

	// Segment 1: 1300ms speech (>= sttMinSpeechForSegMs=1200ms) + 800ms silence (>= sttSilenceBreakMs=700ms) triggers mid-utterance flush.
	if err := conn.WriteMessage(websocket.BinaryMessage, synthSpeechPCM16(16000, 1300, 0.25)); err != nil {
		t.Fatalf("write speech 1: %v", err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, make([]byte, 16000*2*800/1000)); err != nil {
		t.Fatalf("write silence: %v", err)
	}
	// Segment 2: 400ms speech + end triggers final flush + single whole-utterance refine.
	if err := conn.WriteMessage(websocket.BinaryMessage, synthSpeechPCM16(16000, 400, 0.25)); err != nil {
		t.Fatalf("write speech 2: %v", err)
	}
	if err := conn.WriteJSON(map[string]string{"type": "end"}); err != nil {
		t.Fatalf("write end: %v", err)
	}

	var gotReplace bool
	var replaceText string
	var gotComplete bool
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var frame map[string]interface{}
		if json.Unmarshal(data, &frame) != nil {
			continue
		}
		if frame["type"] == "complete" {
			gotComplete = true
			break
		}
		if rep, _ := frame["replace"].(bool); rep {
			gotReplace = true
			replaceText, _ = frame["text"].(string)
		}
	}
	if !gotComplete {
		t.Fatalf("expected complete frame")
	}
	if !gotReplace || replaceText != "第一段先看看 Multigravity 的构建日志。" {
		t.Fatalf("expected final replace frame with refined text, got replace=%v text=%q", gotReplace, replaceText)
	}
	if gotCalls := refineCalls.Load(); gotCalls != 1 {
		t.Fatalf("expected refine LLM called exactly once at utterance end, got %d", gotCalls)
	}
	if lp, _ := lastRefinePrompt.Load().(string); !strings.Contains(lp, "<transcript>") || !strings.Contains(lp, "第一段先看看") || !strings.Contains(lp, "构建日志") {
		t.Fatalf("expected full multi-segment transcript wrapped in <transcript>, got %q", lp)
	}
}
