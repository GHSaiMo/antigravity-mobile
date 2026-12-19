package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/i18n"
	"github.com/gorilla/websocket"
)

const (
	DictationEngineBuiltin   = "builtin"
	DictationEngineOpenAISTT = "openai_stt"

	DictationRefineModeInherit = ""
	DictationRefineModeCustom  = "custom"
	DictationRefineKeySlot     = "dictation_refine"

	sttDefaultSampleRate    = 16000
	sttMinSampleRate        = 8000
	sttMaxSampleRate        = 48000
	sttMaxSessionDurationS  = 300 // 5 minutes max buffered PCM per dictation session
	sttMaxSegmentDurationMs = 30000
	sttSilenceBreakMs       = 700
	sttMinSpeechForSegMs    = 1200
	sttMinFinalSpeechMs     = 200
	sttSpeechRMSThreshold   = 0.0035 // ~ -49 dBFS: catches soft iOS .measurement speech while rejecting quiet room floor
	sttSegmentTimeout       = 25 * time.Second
	sttRefineTimeout        = 6 * time.Second

	// Incremental live-preview (interim) gates for low-latency LAN/local STT endpoints.
	sttInterimMinSpeechMs = 400
	sttInterimMinDeltaMs  = 350
	sttInterimTimeout     = 6 * time.Second
)

var (
	// Tunable in unit tests; defaults match real-time speech cadence so bursty replays never flood STT.
	sttInterimFirstDelay  = 450 * time.Millisecond
	sttInterimMinInterval = 550 * time.Millisecond
	sttInterimCooldown    = 150 * time.Millisecond
)

// senseVoiceTagRe strips SenseVoice / FunASR inline metadata tags such as <|zh|><|NEUTRAL|><|Speech|><|woitn|>.
var senseVoiceTagRe = regexp.MustCompile(`<\|[^|<>\r\n]{1,32}\|>`)

type customDictationRefineConfig struct {
	Enabled     bool
	Mode        string // "" (inherit primary AI Assist) or "custom" (dedicated OpenAI-compatible chat endpoint)
	BaseURL     string
	Model       string
	APIKey      string
	DisplayName string
	Ready       bool
}

type customDictationConfig struct {
	Mode        string
	BaseURL     string
	Model       string
	Language    string
	Prompt      string
	APIKey      string
	DisplayName string
	Configured  bool // true when user explicitly selected openai_stt
	Ready       bool // true when baseURL (and key if public endpoint) are valid
	Refine      customDictationRefineConfig
}

func normalizeDictationRefineMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "inherit", "follow", "primary", "default":
		return DictationRefineModeInherit
	case DictationRefineModeCustom, "openai", "deepseek", "dedicated":
		return DictationRefineModeCustom
	default:
		return DictationRefineModeInherit
	}
}

func normalizeDictationEngineMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", DictationEngineBuiltin, "native", "antigravity":
		return ""
	case DictationEngineOpenAISTT, "openai", "custom", "stt", "whisper", "sensevoice":
		return DictationEngineOpenAISTT
	default:
		return ""
	}
}

func defaultDictationPresets() []AIAssistEndpointPreset {
	return []AIAssistEndpointPreset{
		{ID: "xiaoai-nas-sensevoice", Label: "NAS SenseVoice", BaseURL: "http://192.168.9.89:4402/v1", DefaultModel: "FunAudioLLM/SenseVoiceSmall"},
		{ID: "local-sensevoice", Label: "Local SenseVoice", BaseURL: "http://127.0.0.1:8000/v1", DefaultModel: "FunAudioLLM/SenseVoiceSmall"},
		{ID: "whisper-cpp", Label: "whisper.cpp", BaseURL: "http://127.0.0.1:8080/v1", DefaultModel: "whisper-1"},
		{ID: "siliconflow-stt", Label: "SiliconFlow", BaseURL: "https://api.siliconflow.cn/v1", DefaultModel: "FunAudioLLM/SenseVoiceSmall"},
		{ID: "groq-stt", Label: "Groq", BaseURL: "https://api.groq.com/openai/v1", DefaultModel: "whisper-large-v3-turbo"},
		{ID: "openai-stt", Label: "OpenAI", BaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-4o-mini-transcribe"},
	}
}

func defaultDictationRefinePresets() []AIAssistEndpointPreset {
	return []AIAssistEndpointPreset{
		{ID: "deepseek-refine", Label: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", DefaultModel: "deepseek-chat"},
		{ID: "siliconflow-refine", Label: "SiliconFlow", BaseURL: "https://api.siliconflow.cn/v1", DefaultModel: "Qwen/Qwen2.5-7B-Instruct"},
		{ID: "groq-refine", Label: "Groq", BaseURL: "https://api.groq.com/openai/v1", DefaultModel: "llama-3.1-8b-instant"},
		{ID: "openai-refine", Label: "OpenAI", BaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-4o-mini"},
	}
}

func isKeyOptionalSTTEndpoint(rawURL string) bool {
	if isLocalhostEndpointURL(rawURL) {
		return true
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.TrimSpace(u.Hostname())
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	// Allow Tailscale / CGNAT 100.64.0.0/10 LAN mesh endpoints without requiring an API key.
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return true
	}
	return false
}

func defaultEnvSTTConfig() (baseURL, model, lang, apiKey string) {
	return strings.TrimSpace(os.Getenv("MGY_STT_BASE_URL")),
		strings.TrimSpace(os.Getenv("MGY_STT_MODEL")),
		strings.TrimSpace(os.Getenv("MGY_STT_LANGUAGE")),
		strings.TrimSpace(os.Getenv("MGY_STT_API_KEY"))
}

func resolveDictationDisplayName(baseURL, model string) string {
	host := customPresetLabelFromURL(baseURL)
	m := strings.TrimSpace(model)
	switch {
	case host != "" && m != "":
		return host + " · " + m
	case m != "":
		return m
	case host != "":
		return host
	default:
		return "OpenAI STT"
	}
}

func (p *Proxy) activeDictationRefineConfig(prefs AIAssistPrefs) customDictationRefineConfig {
	mode := normalizeDictationRefineMode(prefs.DictationRefineEngineMode)
	if mode == DictationRefineModeCustom {
		baseURL := strings.TrimSpace(prefs.DictationRefineBaseURL)
		model := strings.TrimSpace(prefs.DictationRefineModel)
		apiKey := ""
		if p != nil && baseURL != "" {
			apiKey = p.aiAssistPrefs.GetKeyForSlot(DictationRefineKeySlot, baseURL)
		}
		ready := baseURL != "" && model != "" && (apiKey != "" || isKeyOptionalSTTEndpoint(baseURL))
		return customDictationRefineConfig{
			Enabled:     prefs.DictationRefineEnabled,
			Mode:        DictationRefineModeCustom,
			BaseURL:     baseURL,
			Model:       model,
			APIKey:      apiKey,
			DisplayName: resolveDictationDisplayName(baseURL, model),
			Ready:       ready,
		}
	}

	// Inherit primary OpenAI-compatible AI Assist engine when configured.
	baseURL := strings.TrimSpace(prefs.CustomBaseURL)
	model := strings.TrimSpace(prefs.CustomModel)
	apiKey := ""
	if p != nil {
		_, activeKey, _ := p.aiAssistPrefsWithSecret()
		apiKey = strings.TrimSpace(activeKey)
	}
	primaryMode := normalizeAIAssistEngineMode(prefs.EngineMode)
	if baseURL == "" && primaryMode == AIAssistEngineOpenAI {
		baseURL = defaultBaseURLForAIAssistMode(primaryMode)
	}
	ready := primaryMode == AIAssistEngineOpenAI && baseURL != "" && model != "" && (apiKey != "" || isKeyOptionalSTTEndpoint(baseURL))
	displayName := resolveDictationDisplayName(baseURL, model)
	if displayName == "OpenAI STT" {
		displayName = "AI Assist"
	}
	return customDictationRefineConfig{
		Enabled:     prefs.DictationRefineEnabled,
		Mode:        DictationRefineModeInherit,
		BaseURL:     baseURL,
		Model:       model,
		APIKey:      apiKey,
		DisplayName: displayName,
		Ready:       ready,
	}
}

func (p *Proxy) activeCustomDictationConfig() customDictationConfig {
	var prefs AIAssistPrefs
	if p != nil {
		prefs = p.AIAssistPrefs()
	} else {
		prefs = defaultAIAssistPrefs()
	}
	refine := p.activeDictationRefineConfig(prefs)
	mode := normalizeDictationEngineMode(prefs.DictationEngineMode)
	if mode != DictationEngineOpenAISTT {
		return customDictationConfig{Mode: DictationEngineBuiltin, Prompt: strings.TrimSpace(prefs.DictationPrompt), Refine: refine}
	}
	baseURL := strings.TrimSpace(prefs.DictationBaseURL)
	model := strings.TrimSpace(prefs.DictationModel)
	lang := strings.TrimSpace(prefs.DictationLanguage)
	prompt := strings.TrimSpace(prefs.DictationPrompt)
	apiKey := ""
	if p != nil && baseURL != "" {
		apiKey = p.aiAssistPrefs.GetKeyForSlot(DictationEngineOpenAISTT, baseURL)
	}
	if apiKey == "" {
		envBase, _, _, envKey := defaultEnvSTTConfig()
		if envKey != "" && (baseURL == "" || normalizeAIAssistOriginKey(DictationEngineOpenAISTT, envBase) == normalizeAIAssistOriginKey(DictationEngineOpenAISTT, baseURL)) {
			apiKey = envKey
		}
	}
	ready := baseURL != "" && (apiKey != "" || isKeyOptionalSTTEndpoint(baseURL))
	return customDictationConfig{
		Mode:        DictationEngineOpenAISTT,
		BaseURL:     baseURL,
		Model:       model,
		Language:    lang,
		Prompt:      prompt,
		APIKey:      apiKey,
		DisplayName: resolveDictationDisplayName(baseURL, model),
		Configured:  true,
		Ready:       ready,
		Refine:      refine,
	}
}

// resolveDictationTranscriptionURL normalizes a user-supplied base URL into the concrete
// OpenAI-compatible POST /audio/transcriptions endpoint URL.
func resolveDictationTranscriptionURL(rawBaseURL string) (string, error) {
	trimmed := strings.TrimSpace(rawBaseURL)
	if trimmed == "" {
		return "", errors.New("empty dictation base URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", errors.New("invalid dictation base URL")
	}
	cleanPath := strings.TrimRight(u.Path, "/")
	lowerPath := strings.ToLower(cleanPath)
	switch {
	case strings.HasSuffix(lowerPath, "/audio/transcriptions"),
		strings.HasSuffix(lowerPath, "/inference"):
		u.Path = cleanPath
	case cleanPath == "":
		u.Path = "/v1/audio/transcriptions"
	default:
		u.Path = cleanPath + "/audio/transcriptions"
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// parsePCM16SampleRate extracts `rate=<Hz>` from a mimeType string such as "audio/pcm;rate=16000".
func parsePCM16SampleRate(mimeType string) int {
	for _, part := range strings.Split(mimeType, ";") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "rate") {
			if n, err := strconv.Atoi(strings.TrimSpace(kv[1])); err == nil && n >= sttMinSampleRate && n <= sttMaxSampleRate {
				return n
			}
		}
	}
	return sttDefaultSampleRate
}

// encodePCM16ToWAV wraps raw 16-bit signed little-endian mono PCM bytes in a canonical 44-byte RIFF/WAV header.
func encodePCM16ToWAV(pcm []byte, sampleRate int) []byte {
	if sampleRate < sttMinSampleRate || sampleRate > sttMaxSampleRate {
		sampleRate = sttDefaultSampleRate
	}
	// Ensure sample alignment (2 bytes per Int16 sample).
	dataLen := len(pcm) &^ 1
	const (
		numChannels   = 1
		bitsPerSample = 16
	)
	byteRate := uint32(sampleRate * numChannels * (bitsPerSample / 8))
	blockAlign := uint16(numChannels * (bitsPerSample / 8))

	out := make([]byte, 44+dataLen)
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(36+dataLen))
	copy(out[8:12], "WAVE")
	copy(out[12:16], "fmt ")
	binary.LittleEndian.PutUint32(out[16:20], 16) // PCM fmt chunk size
	binary.LittleEndian.PutUint16(out[20:22], 1)  // PCM format
	binary.LittleEndian.PutUint16(out[22:24], numChannels)
	binary.LittleEndian.PutUint32(out[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(out[28:32], byteRate)
	binary.LittleEndian.PutUint16(out[32:34], blockAlign)
	binary.LittleEndian.PutUint16(out[34:36], bitsPerSample)
	copy(out[36:40], "data")
	binary.LittleEndian.PutUint32(out[40:44], uint32(dataLen))
	copy(out[44:], pcm[:dataLen])
	return out
}

// pcm16RMS returns the normalized RMS energy in [0, 1] of 16-bit signed LE PCM bytes.
func pcm16RMS(pcm []byte) float64 {
	n := len(pcm) / 2
	if n == 0 {
		return 0
	}
	var sumSq float64
	for i := 0; i < n; i++ {
		sample := int16(binary.LittleEndian.Uint16(pcm[i*2 : i*2+2]))
		norm := float64(sample) / 32768.0
		sumSq += norm * norm
	}
	return math.Sqrt(sumSq / float64(n))
}

// cleanSTTTranscript removes SenseVoice/FunASR special tokens and trims control whitespace.
func cleanSTTTranscript(raw string) string {
	cleaned := senseVoiceTagRe.ReplaceAllString(raw, "")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", " ")
	cleaned = strings.ReplaceAll(cleaned, "\n", " ")
	cleaned = strings.ReplaceAll(cleaned, "\r", " ")
	return strings.TrimSpace(cleaned)
}

func parseSTTResponseText(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return ""
	}
	var obj map[string]interface{}
	if json.Unmarshal(trimmed, &obj) == nil && obj != nil {
		for _, k := range []string{"text", "transcript", "result"} {
			if s, ok := obj[k].(string); ok {
				return cleanSTTTranscript(s)
			}
		}
		if res, ok := obj["result"].(map[string]interface{}); ok {
			if s, ok := res["text"].(string); ok {
				return cleanSTTTranscript(s)
			}
		}
		return ""
	}
	// Plain text response (e.g. response_format=text or minimalist local wrapper).
	return cleanSTTTranscript(string(trimmed))
}

func extractSTTErrorDetail(body []byte, statusCode int) string {
	var parsed struct {
		Error interface{} `json:"error"`
		Msg   string      `json:"message"`
		Det   string      `json:"detail"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		switch e := parsed.Error.(type) {
		case string:
			if strings.TrimSpace(e) != "" {
				return strings.TrimSpace(e)
			}
		case map[string]interface{}:
			if m, ok := e["message"].(string); ok && strings.TrimSpace(m) != "" {
				return strings.TrimSpace(m)
			}
		}
		if strings.TrimSpace(parsed.Msg) != "" {
			return strings.TrimSpace(parsed.Msg)
		}
		if strings.TrimSpace(parsed.Det) != "" {
			return strings.TrimSpace(parsed.Det)
		}
	}
	snippet := strings.TrimSpace(string(body))
	if len(snippet) > 200 {
		snippet = snippet[:200] + "..."
	}
	if snippet != "" {
		return fmt.Sprintf("HTTP %d: %s", statusCode, snippet)
	}
	return fmt.Sprintf("HTTP %d", statusCode)
}

func (p *Proxy) callCustomSTTTranscription(ctx context.Context, cfg customDictationConfig, pcm []byte, sampleRate int, reqHost, uiLang string) (string, error) {
	if err := p.validateAIAssistBaseURL(cfg.BaseURL, reqHost, uiLang); err != nil {
		return "", err
	}
	endpoint, err := resolveDictationTranscriptionURL(cfg.BaseURL)
	if err != nil {
		return "", err
	}
	wav := encodePCM16ToWAV(pcm, sampleRate)

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "audio.wav")
	if err != nil {
		return "", err
	}
	if _, err := part.Write(wav); err != nil {
		return "", err
	}
	if cfg.Model != "" {
		_ = mw.WriteField("model", cfg.Model)
	}
	if cfg.Language != "" {
		_ = mw.WriteField("language", cfg.Language)
	}
	if cfg.Prompt != "" {
		_ = mw.WriteField("prompt", cfg.Prompt)
	}
	_ = mw.WriteField("response_format", "json")
	if err := mw.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body.Bytes()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json, text/plain;q=0.9")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	resp, err := p.aiAssistHTTPClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := extractSTTErrorDetail(respBytes, resp.StatusCode)
		if strings.HasPrefix(detail, "HTTP ") {
			return "", fmt.Errorf("STT %s", detail)
		}
		return "", fmt.Errorf("STT HTTP %d: %s", resp.StatusCode, detail)
	}
	return parseSTTResponseText(respBytes), nil
}

func resolveDictationRefineChatURL(rawBaseURL string) (string, error) {
	trimmed := strings.TrimSpace(rawBaseURL)
	if trimmed == "" {
		return "", errors.New("empty refine base URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", errors.New("invalid refine base URL")
	}
	cleanPath := strings.TrimRight(u.Path, "/")
	lowerPath := strings.ToLower(cleanPath)
	switch {
	case strings.HasSuffix(lowerPath, "/chat/completions"):
		u.Path = cleanPath
	case cleanPath == "":
		u.Path = "/v1/chat/completions"
	default:
		u.Path = cleanPath + "/chat/completions"
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func (p *Proxy) callDictationRefineLLM(ctx context.Context, refineCfg customDictationRefineConfig, promptHints, rawText, reqHost, uiLang string) (string, error) {
	if err := p.validateAIAssistBaseURL(refineCfg.BaseURL, reqHost, uiLang); err != nil {
		return "", err
	}
	endpoint, err := resolveDictationRefineChatURL(refineCfg.BaseURL)
	if err != nil {
		return "", err
	}
	sysPrompt := "你是极速语音转写口语精修器。请将用户的语音识别原始文本润色为干净、准确、带自然标点的书面输入：\n" +
		"1. 去除口语赘词、结巴重复（如“呃、那个、就是说”），修正同音错别字与标点；\n" +
		"2. 严格保留用户原意、语气和指令内容，严禁回答用户的问题、严禁扩写、严禁添加解释或引号包裹；\n" +
		"3. 只输出精修后的纯文本。"
	if hints := strings.TrimSpace(promptHints); hints != "" {
		sysPrompt += "\n4. 优先按以下热词与专业术语拼写进行纠偏：" + hints
	}

	payload := map[string]interface{}{
		"model":       refineCfg.Model,
		"temperature": 0.1,
		"max_tokens":  512,
		"messages": []map[string]string{
			{"role": "system", "content": sysPrompt},
			{"role": "user", "content": rawText},
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if refineCfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+refineCfg.APIKey)
	}

	resp, err := p.aiAssistHTTPClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := extractSTTErrorDetail(respBytes, resp.StatusCode)
		return "", fmt.Errorf("Refine HTTP %d: %s", resp.StatusCode, detail)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("empty refine choices")
	}
	out := cleanSTTTranscript(parsed.Choices[0].Message.Content)
	if out == "" {
		return "", errors.New("empty refined text")
	}
	return out, nil
}

// refineDictationTranscript runs optional fast LLM polish with strict timeout and lossless fallback.
func (p *Proxy) refineDictationTranscript(ctx context.Context, cfg customDictationConfig, rawText, reqHost, uiLang string) string {
	trimmed := strings.TrimSpace(rawText)
	if trimmed == "" || !cfg.Refine.Enabled || !cfg.Refine.Ready {
		return trimmed
	}
	rCtx, cancel := context.WithTimeout(ctx, sttRefineTimeout)
	defer cancel()
	refined, err := p.callDictationRefineLLM(rCtx, cfg.Refine, cfg.Prompt, trimmed, reqHost, uiLang)
	if err != nil {
		slog.Warn("[Dictate/Refine] polish failed, falling back to raw transcript",
			"endpoint", cfg.Refine.DisplayName,
			"err", redactCustomAIAssistError(err, cfg.Refine.APIKey))
		return trimmed
	}
	// Guard against runaway expansion (e.g. model answering the user's question instead of polishing).
	rawLen := len([]rune(trimmed))
	refLen := len([]rune(refined))
	if refLen > rawLen*2+32 {
		slog.Warn("[Dictate/Refine] output unexpectedly expanded, falling back to raw transcript",
			"rawLen", rawLen, "refLen", refLen)
		return trimmed
	}
	return refined
}

// TestDictationRefineConnectionForLang probes the configured spoken-text refine LLM endpoint.
func (p *Proxy) TestDictationRefineConnectionForLang(ctx context.Context, reqHost, uiLang string) (string, string, error) {
	cfg := p.activeCustomDictationConfig()
	if !cfg.Refine.Ready {
		return "", cfg.Refine.DisplayName, errors.New(i18n.T20For(uiLang,
			"口语精修模型配置不完整，请检查 Base URL、模型 ID 与 API Key。",
			"口語精修模型設定不完整，請檢查 Base URL、模型 ID 與 API Key。",
			"Speech polish model is incomplete. Check Base URL, Model ID, and API Key.",
			"音声整形モデルの設定が不完全です。Base URL、モデル ID、API Key を確認してください。",
			"Konuşma düzeltme modeli eksik. Base URL, Model ID ve API Key'i kontrol edin.",
			"Cấu hình mô hình tinh chỉnh giọng nói chưa đầy đủ. Kiểm tra Base URL, Model ID và API Key.",
			"음성 다듬기 모델 설정이 불완전합니다. Base URL, 모델 ID, API 키를 확인하세요.",
			"O modelo de refinamento de fala está incompleto. Verifique Base URL, Model ID e API Key.",
			"Модель постобработки речи настроена не полностью. Проверьте Base URL, Model ID и API Key.",
			"El modelo de pulido de voz está incompleto. Revisa Base URL, Model ID y API Key.",
			"Das Sprach-Feinschliff-Modell ist unvollständig. Prüfe Base URL, Model ID und API Key.",
			"Le modèle de polissage vocal est incomplet. Vérifiez Base URL, Model ID et API Key.",
			"Model pemoles suara belum lengkap. Periksa Base URL, Model ID, dan API Key.",
			"ตั้งค่าโมเดลขัดเกลาเสียงไม่ครบ กรุณาตรวจสอบ Base URL, Model ID และ API Key",
			"Il modello di rifinitura vocale è incompleto. Controlla Base URL, Model ID e API Key.",
			"Model dopracowania mowy jest niekompletny. Sprawdź Base URL, Model ID i API Key.",
			"إعداد نموذج تنقيح الكلام غير مكتمل. تحقق من Base URL و Model ID و API Key.",
			"Модель постобробки мовлення налаштована не повністю. Перевірте Base URL, Model ID і API Key.",
			"הגדרת מודל ליטוש הדיבור חלקית. בדוק Base URL, Model ID ו-API Key.",
			"Model penambahbaikan pertuturan tidak lengkap. Semak Base URL, Model ID dan API Key.",
		))
	}
	sample := "呃 那个 帮我看一下 multigravity 的代码提交记录"
	out, err := p.callDictationRefineLLM(ctx, cfg.Refine, cfg.Prompt, sample, reqHost, uiLang)
	if err != nil {
		return "", cfg.Refine.DisplayName, err
	}
	return out, cfg.Refine.DisplayName, nil
}

// TestDictationConnectionForLang probes the active dictation engine.
// When custom OpenAI-compatible STT is selected, sends a short 300ms silent WAV to /audio/transcriptions
// so servers without /v1/models (common for local SenseVoice/whisper.cpp) are tested reliably.
func (p *Proxy) TestDictationConnectionForLang(ctx context.Context, reqHost, uiLang string) (string, string, error) {
	cfg := p.activeCustomDictationConfig()
	if !cfg.Configured {
		name := i18n.T20For(uiLang, "Antigravity 原生", "Antigravity 原生", "Antigravity Native", "Antigravity ネイティブ", "Antigravity Yerel", "Antigravity gốc", "Antigravity 기본", "Antigravity Nativo", "Встроенный Antigravity", "Antigravity nativo", "Antigravity nativ", "Antigravity natif", "Antigravity Bawaan", "Antigravity ในตัว", "Antigravity nativo", "Natywny Antigravity", "Antigravity الأصلي", "Вбудований Antigravity", "Antigravity מקורי", "Antigravity Asli")
		port, _, _ := p.ensureActiveUpstream(ctx)
		if port <= 0 {
			return "", name, errors.New(i18n.T20For(uiLang,
				"未检测到运行中的 Antigravity 上游实例",
				"未偵測到執行中的 Antigravity 上游執行個體",
				"No running Antigravity upstream instance detected",
				"実行中の Antigravity インスタンスが検出されませんでした",
				"Çalışan Antigravity örneği bulunamadı",
				"Không phát hiện tiến trình Antigravity đang chạy",
				"실행 중인 Antigravity 인스턴스를 찾을 수 없습니다",
				"Nenhuma instância do Antigravity em execução foi detectada",
				"Запущенный экземпляр Antigravity не обнаружен",
				"No se detectó ninguna instancia de Antigravity en ejecución",
				"Keine laufende Antigravity-Instanz erkannt",
				"Aucune instance Antigravity active détectée",
				"Tidak ada instans Antigravity yang berjalan",
				"ไม่พบอินสแตนซ์ Antigravity ที่กำลังทำงาน",
				"Nessuna istanza Antigravity attiva rilevata",
				"Nie wykryto działającej instancji Antigravity",
				"لم يتم اكتشاف أي مثيل نشط لـ Antigravity",
				"Не знайдено запущеного екземпляра Antigravity",
				"לא נמצא מופע פעיל של Antigravity",
				"Tiada tika Antigravity yang sedang berjalan dikesan",
			))
		}
		return "OK", name, nil
	}
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return "", cfg.DisplayName, errors.New(i18n.T20For(uiLang,
			"请先填写语音识别接口 Base URL",
			"請先填寫語音辨識介面 Base URL",
			"Please enter a Speech-to-Text Base URL first",
			"音声認識 API の Base URL を入力してください",
			"Lütfen önce Ses Tanıma Base URL girin",
			"Vui lòng nhập Base URL nhận dạng giọng nói trước",
			"먼저 음성 인식 Base URL을 입력해 주세요",
			"Informe primeiro a Base URL do serviço de reconhecimento de voz",
			"Сначала укажите Base URL сервиса распознавания речи",
			"Primero ingresa la Base URL del servicio de reconocimiento de voz",
			"Bitte gib zuerst eine Base-URL für die Spracherkennung ein",
			"Veuillez d'abord saisir l'URL de base de reconnaissance vocale",
			"Masukkan Base URL layanan pengenalan suara terlebih dahulu",
			"กรุณากรอก Base URL ของบริการรู้จำเสียงพูดก่อน",
			"Inserisci prima il Base URL del servizio di riconoscimento vocale",
			"Najpierw podaj Base URL usługi rozpoznawania mowy",
			"يرجى إدخال Base URL لخدمة التعرف على الصوت أولاً",
			"Спочатку введіть Base URL сервісу розпізнавання мовлення",
			"נא להזין תחילה Base URL לשירות זיהוי הדיבור",
			"Sila masukkan Base URL pengecaman pertuturan terlebih dahulu",
		))
	}
	if !cfg.Ready {
		return "", cfg.DisplayName, errors.New(i18n.T20For(uiLang,
			"当前远程语音识别接口需要配置 API Key",
			"目前遠端語音辨識介面需要設定 API Key",
			"An API Key is required for this remote Speech-to-Text endpoint",
			"このリモート音声認識エンドポイントには API Key が必要です",
			"Bu uzak ses tanıma uç noktası için API Key gerekli",
			"Cần API Key cho điểm cuối nhận dạng giọng nói từ xa này",
			"이 원격 음성 인식 엔드포인트에는 API 키가 필요합니다",
			"É necessária uma API Key para este endpoint remoto de voz",
			"Для этого удалённого сервиса распознавания речи требуется API Key",
			"Se requiere una API Key para este endpoint remoto de voz",
			"Für diesen Remote-Spracherkennungs-Endpunkt ist ein API-Schlüssel erforderlich",
			"Une clé API est requise pour ce point de terminaison vocal distant",
			"API Key diperlukan untuk endpoint pengenalan suara jarak jauh ini",
			"จำเป็นต้องใช้ API Key สำหรับปลายทางรู้จำเสียงระยะไกลนี้",
			"È richiesta una chiave API per questo endpoint vocale remoto",
			"Ten zdalny punkt końcowy rozpoznawania mowy wymaga klucza API",
			"مطلوب API Key لنقطة نهاية التعرف على الصوت البعيدة هذه",
			"Для цього віддаленого сервісу розпізнавання мовлення потрібен API Key",
			"נדרש מפתח API עבור נקודת קצה מרוחקת זו לזיהוי דיבור",
			"Kunci API diperlukan untuk titik hujung pengecaman pertuturan jauh ini",
		))
	}
	// 300 ms of silent 16kHz mono PCM16 (~9.6 KB WAV).
	silentPCM := make([]byte, (sttDefaultSampleRate*300/1000)*2)
	text, err := p.callCustomSTTTranscription(ctx, cfg, silentPCM, sttDefaultSampleRate, reqHost, uiLang)
	if err != nil {
		return "", cfg.DisplayName, err
	}
	if text == "" {
		return "OK", cfg.DisplayName, nil
	}
	return text, cfg.DisplayName, nil
}

func localizeCustomSTTError(uiLang string, rawErr error, apiKey string) string {
	detail := redactCustomAIAssistError(rawErr, apiKey)
	prefix := i18n.T20For(uiLang,
		"自定义语音识别失败",
		"自訂語音辨識失敗",
		"Custom speech recognition failed",
		"カスタム音声認識に失敗しました",
		"Özel ses tanıma başarısız",
		"Nhận dạng giọng nói tùy chỉnh thất bại",
		"사용자 지정 음성 인식 실패",
		"Falha no reconhecimento de voz personalizado",
		"Ошибка пользовательского распознавания речи",
		"Error en el reconocimiento de voz personalizado",
		"Benutzerdefinierte Spracherkennung fehlgeschlagen",
		"Échec de la reconnaissance vocale personnalisée",
		"Pengenalan suara kustom gagal",
		"การรู้จำเสียงพูดแบบกำหนดเองล้มเหลว",
		"Riconoscimento vocale personalizzato non riuscito",
		"Błąd niestandardowego rozpoznawania mowy",
		"فشل التعرف على الصوت المخصص",
		"Помилка власного розпізнавання мовлення",
		"זיהוי הדיבור המותאם אישית נכשל",
		"Pengecaman pertuturan tersuai gagal",
	)
	if detail == "" {
		return prefix
	}
	return prefix + ": " + detail
}

// handleCustomSTTDictate serves WS /gateway/audio/dictate using a configured OpenAI-compatible
// /v1/audio/transcriptions backend (e.g. local SenseVoice, whisper.cpp, faster-whisper, Groq, SiliconFlow).
// Audio is segmented on natural pauses (VAD-lite) so long dictations stream back progressively,
// with final tail flush on {"type":"end"}. Never silently falls back to Google native dictation.
func (p *Proxy) handleCustomSTTDictate(
	r *http.Request,
	conn *websocket.Conn,
	writeJSONMsg func(interface{}) error,
	writeRawMsg func(int, []byte) error,
	cascadeID, mimeType, uiLang string,
	cfg customDictationConfig,
) {
	if !cfg.Ready {
		msg := i18n.T20For(uiLang,
			"已启用自定义语音识别，但尚未完成接口配置，请前往「设置 → 智能辅助 → 语音识别引擎」检查 Base URL 与 API Key。",
			"已啟用自訂語音辨識，但尚未完成介面設定，請前往「設定 → 智慧輔助 → 語音辨識引擎」檢查 Base URL 與 API Key。",
			"Custom speech recognition is enabled but incomplete. Check Base URL and API Key in Settings → AI Assist → Voice Dictation Engine.",
			"カスタム音声認識が有効ですが設定が未完了です。「設定 → AI アシスト → 音声認識エンジン」で Base URL と API Key を確認してください。",
			"Özel ses tanıma etkin ancak yapılandırma eksik. Ayarlar → AI Asistan → Ses Tanıma Motoru bölümünden Base URL ve API Key'i kontrol edin.",
			"Đã bật nhận dạng giọng nói tùy chỉnh nhưng chưa cấu hình xong. Hãy kiểm tra Base URL và API Key trong Cài đặt → Hỗ trợ AI → Công cụ nhận dạng giọng nói.",
			"사용자 지정 음성 인식이 켜져 있지만 설정이 완료되지 않았습니다. 설정 → AI 보조 → 음성 인식 엔진에서 Base URL과 API 키를 확인하세요.",
			"O reconhecimento de voz personalizado está ativado, mas incompleto. Verifique a Base URL e a API Key em Configurações → Assistente IA → Motor de Reconhecimento de Voz.",
			"Пользовательское распознавание речи включено, но не настроено. Проверьте Base URL и API Key в Настройки → AI-помощник → Движок распознавания речи.",
			"El reconocimiento de voz personalizado está activado pero incompleto. Revisa Base URL y API Key en Ajustes → Asistente IA → Motor de reconocimiento de voz.",
			"Benutzerdefinierte Spracherkennung ist aktiviert, aber unvollständig. Prüfe Base-URL und API-Schlüssel unter Einstellungen → KI-Assistent → Spracherkennungs-Engine.",
			"La reconnaissance vocale personnalisée est activée mais incomplète. Vérifiez l'URL de base et la clé API dans Réglages → Assistant IA → Moteur de reconnaissance vocale.",
			"Pengenalan suara kustom aktif tetapi belum lengkap. Periksa Base URL dan API Key di Pengaturan → Asisten AI → Mesin Pengenalan Suara.",
			"เปิดใช้การรู้จำเสียงแบบกำหนดเองแล้วแต่ตั้งค่าไม่ครบ กรุณาตรวจสอบ Base URL และ API Key ที่ การตั้งค่า → ผู้ช่วย AI → เอนจินรู้จำเสียงพูด",
			"Il riconoscimento vocale personalizzato è attivo ma incompleto. Controlla Base URL e API Key in Impostazioni → Assistente IA → Motore di riconoscimento vocale.",
			"Niestandardowe rozpoznawanie mowy jest włączone, ale niekompletne. Sprawdź Base URL i klucz API w Ustawienia → Asystent AI → Silnik rozpoznawania mowy.",
			"تم تفعيل التعرف على الصوت المخصص لكنه غير مكتمل. تحقق من Base URL و API Key في الإعدادات ← المساعد الذكي ← محرك التعرف على الصوت.",
			"Власне розпізнавання мовлення увімкнено, але налаштування неповні. Перевірте Base URL і API Key у Налаштуваннях → AI-помічник → Рушій розпізнавання мовлення.",
			"זיהוי הדיבור המותאם מופעל אך חסר הגדרות. בדוק Base URL ו-API Key בהגדרות ← עוזר AI ← מנוע זיהוי דיבור.",
			"Pengecaman pertuturan tersuai didayakan tetapi tidak lengkap. Semak Base URL dan Kunci API dalam Tetapan → Pembantu AI → Enjin Pengecaman Pertuturan.",
		)
		_ = writeJSONMsg(map[string]interface{}{"type": "error", "error": msg, "code": "custom_stt_unconfigured"})
		return
	}

	sampleRate := parsePCM16SampleRate(mimeType)
	bytesPerMs := (sampleRate * 2) / 1000
	if bytesPerMs < 16 {
		bytesPerMs = 32
	}
	maxSessionBytes := sampleRate * 2 * sttMaxSessionDurationS
	maxSegBytes := bytesPerMs * sttMaxSegmentDurationMs
	minSpeechSegBytes := bytesPerMs * sttMinSpeechForSegMs
	minFinalSpeechBytes := bytesPerMs * sttMinFinalSpeechMs
	silenceBreakBytes := bytesPerMs * sttSilenceBreakMs
	minInterimSpeechBytes := bytesPerMs * sttInterimMinSpeechMs
	minInterimDeltaBytes := bytesPerMs * sttInterimMinDeltaMs
	interimEnabled := isKeyOptionalSTTEndpoint(cfg.BaseURL)

	var randID [6]byte
	_, _ = rand.Read(randID[:])
	sessionID := "custom-stt-" + hex.EncodeToString(randID[:])
	sessionStart := time.Now()
	log.Printf("[Dictate/CustomSTT] 🎙️ 自定义语音识别开始 (session=%s, cascadeId=%s, endpoint=%s, rate=%dHz)",
		sessionID, cascadeID, cfg.DisplayName, sampleRate)

	_ = writeJSONMsg(map[string]interface{}{
		"ready": map[string]interface{}{"sessionId": sessionID},
	})

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	pingStop := make(chan struct{})
	defer close(pingStop)
	safeGo("dictateCustomSTT.ping", func() {
		pingTicker := time.NewTicker(20 * time.Second)
		defer pingTicker.Stop()
		for {
			select {
			case <-pingStop:
				return
			case <-ctx.Done():
				return
			case <-pingTicker.C:
				if err := writeRawMsg(websocket.PingMessage, nil); err != nil {
					cancel()
					_ = conn.Close()
					return
				}
			}
		}
	})

	type sttSegment struct {
		seq uint64
		pcm []byte
	}
	type sttInterimJob struct {
		seq uint64
		pcm []byte
	}
	segCh := make(chan sttSegment, 8)
	workerDone := make(chan struct{})
	var workerErr atomic.Value
	var textsEmitted atomic.Int64
	var previewsEmitted atomic.Int64
	var totalRunes atomic.Int64

	var (
		emitMu          sync.Mutex
		lastInterimText string
		currentSegSeq   atomic.Uint64
		sessionEnding   atomic.Bool
	)
	currentSegSeq.Store(1)

	var (
		interimMu           sync.Mutex
		activeInterimCancel context.CancelFunc
		interimBusy         atomic.Bool
		lastPreviewStartNs  atomic.Int64
		lastPreviewDoneNs   atomic.Int64
		interimCh           chan sttInterimJob
		interimDone         chan struct{}
	)
	cancelActiveInterim := func() {
		interimMu.Lock()
		fn := activeInterimCancel
		activeInterimCancel = nil
		interimMu.Unlock()
		if fn != nil {
			fn()
		}
	}
	if interimEnabled {
		interimCh = make(chan sttInterimJob, 1)
		interimDone = make(chan struct{})
		safeGo("dictateCustomSTT.interimWorker", func() {
			defer close(interimDone)
			for job := range interimCh {
				func() {
					defer func() {
						cancelActiveInterim()
						lastPreviewDoneNs.Store(time.Now().UnixNano())
						interimBusy.Store(false)
					}()
					if ctx.Err() != nil || sessionEnding.Load() || job.seq != currentSegSeq.Load() {
						return
					}
					callCtx, callCancel := context.WithTimeout(ctx, sttInterimTimeout)
					interimMu.Lock()
					if job.seq != currentSegSeq.Load() || sessionEnding.Load() || ctx.Err() != nil {
						interimMu.Unlock()
						callCancel()
						return
					}
					activeInterimCancel = callCancel
					interimMu.Unlock()

					txt, err := p.callCustomSTTTranscription(callCtx, cfg, job.pcm, sampleRate, r.Host, uiLang)
					if err != nil || txt == "" {
						// Interim preview errors are non-fatal; final worker owns error reporting.
						return
					}
					emitMu.Lock()
					defer emitMu.Unlock()
					if ctx.Err() != nil || sessionEnding.Load() || job.seq != currentSegSeq.Load() {
						return
					}
					if txt == lastInterimText {
						return
					}
					if err := writeJSONMsg(map[string]interface{}{
						"text":       txt,
						"transcript": txt,
						"isFinal":    false,
						"transcription": map[string]interface{}{
							"text":    txt,
							"isFinal": false,
						},
					}); err != nil {
						return
					}
					lastInterimText = txt
					previewsEmitted.Add(1)
				}()
			}
		})
	}

	safeGo("dictateCustomSTT.worker", func() {
		defer close(workerDone)
		for seg := range segCh {
			if ctx.Err() != nil {
				return
			}
			callCtx, callCancel := context.WithTimeout(ctx, sttSegmentTimeout)
			txt, err := p.callCustomSTTTranscription(callCtx, cfg, seg.pcm, sampleRate, r.Host, uiLang)
			callCancel()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				workerErr.Store(err.Error())
				friendly := localizeCustomSTTError(uiLang, err, cfg.APIKey)
				slog.Warn("[Dictate/CustomSTT] transcription failed", "session", sessionID, "endpoint", cfg.DisplayName, "err", redactCustomAIAssistError(err, cfg.APIKey))
				_ = writeJSONMsg(map[string]interface{}{
					"type":  "error",
					"error": friendly,
					"code":  "custom_stt_failed",
				})
				cancel()
				_ = conn.SetReadDeadline(time.Now())
				return
			}
			if txt != "" {
				if cfg.Refine.Enabled && cfg.Refine.Ready {
					txt = p.refineDictationTranscript(ctx, cfg, txt, r.Host, uiLang)
				}
				emitMu.Lock()
				lastInterimText = ""
				writeErr := writeJSONMsg(map[string]interface{}{
					"text":       txt,
					"transcript": txt,
					"isFinal":    true,
					"transcription": map[string]interface{}{
						"text":    txt,
						"isFinal": true,
					},
				})
				emitMu.Unlock()
				if writeErr != nil {
					cancel()
					return
				}
				textsEmitted.Add(1)
				totalRunes.Add(int64(len([]rune(txt))))
			}
		}
	})

	type sttClientTelemetry struct {
		CapturedChunks    int    `json:"capturedChunks"`
		SentChunks        int    `json:"sentChunks"`
		DroppedOverflow   int    `json:"droppedOverflow"`
		ConvertErrs       int    `json:"convertErrs"`
		SendErrs          int    `json:"sendErrs"`
		FirstChunkMs      int64  `json:"firstChunkMs"`
		LastChunkMs       int64  `json:"lastChunkMs"`
		LastChunkGapMs    int64  `json:"lastChunkGapMs"`
		Interruptions     int    `json:"interruptions"`
		RouteChanges      int    `json:"routeChanges"`
		ConfigChanges     int    `json:"configChanges"`
		ConverterRebuilds int    `json:"converterRebuilds"`
		LastEvent         string `json:"lastEvent"`
	}

	var (
		segBuf                 bytes.Buffer
		totalBytes             int
		totalSpeechBytes       int
		speechBytes            int
		trailingSilBytes       int
		segFirstSpeechAt       time.Time
		lastPreviewSpeechBytes int
		maxChunkRMS            float64
		segsSent               int
		segsDropped            int
		clientEnded            bool
		clientTelemetry        *sttClientTelemetry
		readLoopErr            error
	)

	maybeScheduleInterim := func() {
		if !interimEnabled || interimCh == nil || sessionEnding.Load() || interimBusy.Load() {
			return
		}
		if speechBytes < minInterimSpeechBytes || segFirstSpeechAt.IsZero() {
			return
		}
		if speechBytes-lastPreviewSpeechBytes < minInterimDeltaBytes {
			return
		}
		now := time.Now()
		if lastPreviewSpeechBytes == 0 {
			if now.Sub(segFirstSpeechAt) < sttInterimFirstDelay {
				return
			}
		} else {
			if startNs := lastPreviewStartNs.Load(); startNs > 0 && now.Sub(time.Unix(0, startNs)) < sttInterimMinInterval {
				return
			}
			if doneNs := lastPreviewDoneNs.Load(); doneNs > 0 && now.Sub(time.Unix(0, doneNs)) < sttInterimCooldown {
				return
			}
		}
		pcmSnap := make([]byte, segBuf.Len())
		copy(pcmSnap, segBuf.Bytes())
		seq := currentSegSeq.Load()
		if !interimBusy.CompareAndSwap(false, true) {
			return
		}
		lastPreviewStartNs.Store(now.UnixNano())
		lastPreviewSpeechBytes = speechBytes
		select {
		case interimCh <- sttInterimJob{seq: seq, pcm: pcmSnap}:
		default:
			interimBusy.Store(false)
		}
	}

	enqueueSegment := func(force bool) {
		if segBuf.Len() == 0 {
			return
		}
		minNeed := minSpeechSegBytes
		if force {
			minNeed = minFinalSpeechBytes
		}
		if speechBytes < minNeed {
			// Skip pure-silence taps so Whisper/SenseVoice never hallucinates phantom text.
			segsDropped++
			segBuf.Reset()
			speechBytes = 0
			trailingSilBytes = 0
			segFirstSpeechAt = time.Time{}
			lastPreviewSpeechBytes = 0
			return
		}
		// Advance segment generation and abort any in-flight interim request so final transcription
		// gets immediate STT capacity and stale interim text can never overwrite a finalized clause.
		segSeq := currentSegSeq.Load()
		currentSegSeq.Add(1)
		cancelActiveInterim()

		pcmCopy := make([]byte, segBuf.Len())
		copy(pcmCopy, segBuf.Bytes())
		segBuf.Reset()
		speechBytes = 0
		trailingSilBytes = 0
		segFirstSpeechAt = time.Time{}
		lastPreviewSpeechBytes = 0
		segsSent++
		select {
		case segCh <- sttSegment{seq: segSeq, pcm: pcmCopy}:
		case <-ctx.Done():
		}
	}

	ingestPCM := func(chunk []byte) {
		if len(chunk) == 0 || totalBytes >= maxSessionBytes {
			return
		}
		remaining := maxSessionBytes - totalBytes
		if len(chunk) > remaining {
			chunk = chunk[:remaining]
		}
		totalBytes += len(chunk)
		_, _ = segBuf.Write(chunk)

		rms := pcm16RMS(chunk)
		if rms > maxChunkRMS {
			maxChunkRMS = rms
		}
		if rms >= sttSpeechRMSThreshold {
			if segFirstSpeechAt.IsZero() {
				segFirstSpeechAt = time.Now()
			}
			speechBytes += len(chunk)
			totalSpeechBytes += len(chunk)
			trailingSilBytes = 0
		} else if speechBytes > 0 {
			trailingSilBytes += len(chunk)
		}

		// Flush completed utterance on natural pause or max segment cap so text appears progressively.
		// When hitting the max segment cap, use the lower final-speech threshold (force=true) so
		// long low-volume speech is never silently discarded by the stricter mid-pause VAD gate.
		if segBuf.Len() >= maxSegBytes {
			enqueueSegment(true)
		} else if speechBytes >= minSpeechSegBytes && trailingSilBytes >= silenceBreakBytes {
			enqueueSegment(false)
		} else {
			maybeScheduleInterim()
		}
	}

	for {
		if ctx.Err() != nil {
			break
		}
		msgType, raw, readErr := conn.ReadMessage()
		if readErr != nil || ctx.Err() != nil {
			readLoopErr = readErr
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))

		if msgType == websocket.BinaryMessage {
			ingestPCM(raw)
			continue
		}

		var ctrl struct {
			Type      string              `json:"type"`
			Data      string              `json:"data"`
			Telemetry *sttClientTelemetry `json:"telemetry"`
		}
		if json.Unmarshal(raw, &ctrl) == nil {
			switch ctrl.Type {
			case "chunk":
				if decoded, err := base64.StdEncoding.DecodeString(ctrl.Data); err == nil {
					ingestPCM(decoded)
				}
			case "end":
				sessionEnding.Store(true)
				cancelActiveInterim()
				clientEnded = true
				clientTelemetry = ctrl.Telemetry
				enqueueSegment(true)
			}
		}
		if clientEnded {
			break
		}
	}

	sessionEnding.Store(true)
	cancelActiveInterim()
	if interimCh != nil {
		close(interimCh)
	}
	if !clientEnded {
		// Client disconnected or cancelled mid-utterance: abort pending transcriptions immediately.
		cancel()
	}
	close(segCh)

	if clientEnded {
		select {
		case <-workerDone:
		case <-time.After(sttSegmentTimeout):
			cancel()
		}
		if workerErr.Load() == nil && ctx.Err() == nil {
			_ = writeJSONMsg(map[string]interface{}{"type": "complete"})
		}
	} else {
		select {
		case <-workerDone:
		case <-time.After(500 * time.Millisecond):
		}
	}
	if interimDone != nil {
		select {
		case <-interimDone:
		case <-time.After(500 * time.Millisecond):
		}
	}

	endedBy := "disconnect"
	if clientEnded {
		endedBy = "client_end"
	} else if workerErr.Load() != nil {
		endedBy = "stt_error"
	} else if readLoopErr != nil {
		endedBy = fmt.Sprintf("read_err(%v)", readLoopErr)
	}
	durMs := totalBytes / bytesPerMs
	speechMs := totalSpeechBytes / bytesPerMs
	clientDiag := ""
	if clientTelemetry != nil {
		t := clientTelemetry
		lastEv := t.LastEvent
		if len(lastEv) > 48 {
			lastEv = lastEv[:48]
		}
		clientDiag = fmt.Sprintf(", client={cap=%d sent=%d drop=%d convErr=%d sendErr=%d firstMs=%d lastMs=%d gapMs=%d intr=%d route=%d cfg=%d rebuild=%d ev=%q}",
			t.CapturedChunks, t.SentChunks, t.DroppedOverflow, t.ConvertErrs, t.SendErrs,
			t.FirstChunkMs, t.LastChunkMs, t.LastChunkGapMs,
			t.Interruptions, t.RouteChanges, t.ConfigChanges, t.ConverterRebuilds, lastEv)
	}
	log.Printf("[Dictate/CustomSTT] 🏁 会话结束 (session=%s, endedBy=%s, wallMs=%d, audioMs=%d, speechMs=%d, maxRMS=%.4f, segsSent=%d, segsDropped=%d, previews=%d, texts=%d, runes=%d%s)",
		sessionID, endedBy, time.Since(sessionStart).Milliseconds(), durMs, speechMs, maxChunkRMS, segsSent, segsDropped, previewsEmitted.Load(), textsEmitted.Load(), totalRunes.Load(), clientDiag)
}
