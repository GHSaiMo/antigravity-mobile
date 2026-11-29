package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
)

type AIAssistRemoteModelItem struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

type AIAssistModelsRequest struct {
	EngineMode    string `json:"engineMode"`
	CustomBaseURL string `json:"customBaseUrl,omitempty"`
	CustomAPIKey  string `json:"customApiKey,omitempty"`
}

type AIAssistModelsResponse struct {
	Models []AIAssistRemoteModelItem `json:"models"`
	Source string                    `json:"source,omitempty"`
	Error  string                    `json:"error,omitempty"`
}

func defaultAIAssistProviderSpecs() []AIAssistProviderSpec {
	return []AIAssistProviderSpec{
		{
			ID:                 AIAssistEngineBuiltin,
			Name:               "Antigravity 内置（默认）",
			DefaultModel:       "gemini-3.5-flash-lite",
			SupportsModelFetch: false,
			RequiresAPIKey:     false,
		},
		{
			ID:             AIAssistEngineGemini,
			Name:           "Gemini 官方 API",
			DefaultBaseURL: "https://generativelanguage.googleapis.com",
			DefaultModel:   "gemini-2.5-flash-lite",
			KeyPlaceholder: "AIzaSy...",
			RecommendedModels: []string{
				"gemini-2.5-flash-lite",
				"gemini-2.5-flash",
				"gemini-2.0-flash",
			},
			SupportsModelFetch: true,
			RequiresAPIKey:     true,
		},
		{
			ID:             AIAssistEngineOpenAI,
			Name:           "OpenAI 兼容接口",
			DefaultBaseURL: "https://api.openai.com/v1",
			DefaultModel:   "gpt-4o-mini",
			KeyPlaceholder: "sk-...",
			RecommendedModels: []string{
				"gpt-4o-mini",
				"deepseek-chat",
				"qwen-turbo",
				"google/gemini-2.5-flash-lite",
			},
			EndpointPresets: []AIAssistEndpointPreset{
				{ID: "openai", Label: "OpenAI", BaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-4o-mini"},
				{ID: "deepseek", Label: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", DefaultModel: "deepseek-chat"},
				{ID: "openrouter", Label: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", DefaultModel: "google/gemini-2.5-flash-lite"},
				{ID: "siliconflow", Label: "硅基流动", BaseURL: "https://api.siliconflow.cn/v1", DefaultModel: "Qwen/Qwen2.5-7B-Instruct"},
				{ID: "dashscope", Label: "阿里百炼", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", DefaultModel: "qwen-turbo"},
				{ID: "ollama", Label: "Ollama 本地", BaseURL: "http://127.0.0.1:11434/v1", DefaultModel: "qwen2.5:7b"},
			},
			SupportsModelFetch: true,
			RequiresAPIKey:     true,
		},
		{
			ID:             AIAssistEngineAnthropic,
			Name:           "Anthropic Claude API",
			DefaultBaseURL: "https://api.anthropic.com",
			DefaultModel:   "claude-3-5-haiku-latest",
			KeyPlaceholder: "sk-ant-...",
			RecommendedModels: []string{
				"claude-3-5-haiku-latest",
				"claude-sonnet-4-20250514",
			},
			SupportsModelFetch: true,
			RequiresAPIKey:     true,
		},
	}
}

// buildAIAssistProviderSpecs returns the gateway-dispatched provider catalog.
// Advanced users can optionally place ~/.multigravity/ai_assist_providers.json to customize presets.
func buildAIAssistProviderSpecs() []AIAssistProviderSpec {
	overridePath := filepath.Join(config.GetDataDir(), "ai_assist_providers.json")
	if raw, err := os.ReadFile(overridePath); err == nil && len(raw) > 0 {
		var custom []AIAssistProviderSpec
		if err := json.Unmarshal(raw, &custom); err == nil && len(custom) > 0 {
			return custom
		}
	}
	return defaultAIAssistProviderSpecs()
}

var trailingVersionRe = regexp.MustCompile(`/v\d+$`)

func resolveGeminiModelsListURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://generativelanguage.googleapis.com"
	}
	if idx := strings.Index(trimmed, "/models"); idx > 0 {
		return trimmed[:idx] + "/models?pageSize=200"
	}
	if strings.HasSuffix(trimmed, "/v1beta") || strings.HasSuffix(trimmed, "/v1") {
		return trimmed + "/models?pageSize=200"
	}
	return trimmed + "/v1beta/models?pageSize=200"
}

func resolveOpenAIModelsListURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://api.openai.com/v1"
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/models") {
		return trimmed
	}
	if strings.HasSuffix(lower, "/chat/completions") {
		return trimmed[:len(trimmed)-len("/chat/completions")] + "/models"
	}
	if trailingVersionRe.MatchString(lower) || strings.HasSuffix(lower, "/openai") {
		return trimmed + "/models"
	}
	return trimmed + "/v1/models"
}

func resolveAnthropicModelsListURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://api.anthropic.com"
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/models") {
		return trimmed
	}
	if strings.HasSuffix(lower, "/messages") {
		return trimmed[:len(trimmed)-len("/messages")] + "/models"
	}
	if strings.HasSuffix(lower, "/v1") {
		return trimmed + "/models"
	}
	return trimmed + "/v1/models"
}

func lightweightModelRank(id string) int {
	lower := strings.ToLower(id)
	// Demote non-text / embedding / audio / moderation / image models
	for _, bad := range []string{"embedding", "embed", "whisper", "tts", "dall-e", "imagen", "veo", "moderation", "audio", "realtime", "transcribe", "rerank", "bge-"} {
		if strings.Contains(lower, bad) {
			return 50
		}
	}
	// Promote fast, economical lightweight chat/translation models to the top
	if strings.Contains(lower, "flash-lite") || strings.Contains(lower, "haiku") || strings.Contains(lower, "4o-mini") || strings.Contains(lower, "gpt-4.1-mini") || strings.Contains(lower, "gpt-4.1-nano") {
		return 0
	}
	if strings.Contains(lower, "flash") || strings.Contains(lower, "mini") || strings.Contains(lower, "lite") || strings.Contains(lower, "turbo") || strings.Contains(lower, "deepseek-chat") || strings.Contains(lower, "nano") {
		return 1
	}
	return 10
}

func sortRemoteModels(items []AIAssistRemoteModelItem) []AIAssistRemoteModelItem {
	seen := make(map[string]struct{}, len(items))
	deduped := make([]AIAssistRemoteModelItem, 0, len(items))
	for _, it := range items {
		id := strings.TrimSpace(it.ID)
		if id == "" {
			continue
		}
		key := strings.ToLower(id)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = id
		}
		deduped = append(deduped, AIAssistRemoteModelItem{ID: id, Name: name})
	}
	sort.Slice(deduped, func(i, j int) bool {
		ri, rj := lightweightModelRank(deduped[i].ID), lightweightModelRank(deduped[j].ID)
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(deduped[i].ID) < strings.ToLower(deduped[j].ID)
	})
	if len(deduped) > 200 {
		deduped = deduped[:200]
	}
	return deduped
}

func fetchRemoteAIAssistModels(ctx context.Context, mode, apiKey, baseURL string) ([]AIAssistRemoteModelItem, error) {
	switch mode {
	case AIAssistEngineGemini:
		endpoint := resolveGeminiModelsListURL(baseURL)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		if apiKey != "" {
			req.Header.Set("x-goog-api-key", apiKey)
		}
		resp, err := customAIAssistClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("Gemini Models HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(raw))
		}
		var parsed struct {
			Models []struct {
				Name                       string   `json:"name"`
				DisplayName                string   `json:"displayName"`
				SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
			} `json:"models"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("parse Gemini models: %w", err)
		}
		out := make([]AIAssistRemoteModelItem, 0, len(parsed.Models))
		for _, m := range parsed.Models {
			supportsGen := len(m.SupportedGenerationMethods) == 0
			for _, method := range m.SupportedGenerationMethods {
				if method == "generateContent" {
					supportsGen = true
					break
				}
			}
			if !supportsGen {
				continue
			}
			id := strings.TrimPrefix(strings.TrimSpace(m.Name), "models/")
			if id == "" {
				continue
			}
			out = append(out, AIAssistRemoteModelItem{
				ID:   id,
				Name: strings.TrimSpace(m.DisplayName),
			})
		}
		return sortRemoteModels(out), nil

	case AIAssistEngineOpenAI:
		endpoint := resolveOpenAIModelsListURL(baseURL)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
		resp, err := customAIAssistClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("OpenAI Models HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(raw))
		}
		var parsed struct {
			Data []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"data"`
			Models []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"models"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("parse OpenAI models: %w", err)
		}
		out := make([]AIAssistRemoteModelItem, 0, len(parsed.Data)+len(parsed.Models))
		for _, m := range parsed.Data {
			out = append(out, AIAssistRemoteModelItem{ID: m.ID, Name: m.Name})
		}
		for _, m := range parsed.Models {
			id := strings.TrimSpace(m.ID)
			if id == "" {
				id = strings.TrimSpace(m.Name)
			}
			out = append(out, AIAssistRemoteModelItem{ID: id, Name: m.Name})
		}
		return sortRemoteModels(out), nil

	case AIAssistEngineAnthropic:
		endpoint := resolveAnthropicModelsListURL(baseURL)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		if apiKey != "" {
			req.Header.Set("x-api-key", apiKey)
		}
		req.Header.Set("anthropic-version", "2023-06-01")
		resp, err := customAIAssistClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("Anthropic Models HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(raw))
		}
		var parsed struct {
			Data []struct {
				ID          string `json:"id"`
				DisplayName string `json:"display_name"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("parse Anthropic models: %w", err)
		}
		out := make([]AIAssistRemoteModelItem, 0, len(parsed.Data))
		for _, m := range parsed.Data {
			out = append(out, AIAssistRemoteModelItem{ID: m.ID, Name: m.DisplayName})
		}
		return sortRemoteModels(out), nil
	}

	return nil, fmt.Errorf("unsupported provider for remote model fetch: %s", mode)
}

// HandleAIAssistModels serves POST /gateway/ai-assist/models to query available models from the
// selected custom API provider (reusing the saved gateway API key if customApiKey is omitted).
func (p *Proxy) HandleAIAssistModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req AIAssistModelsRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}

	prefs, savedKey := p.aiAssistPrefsWithSecret()
	mode := normalizeAIAssistEngineMode(req.EngineMode)
	if mode == AIAssistEngineBuiltin {
		mode = normalizeAIAssistEngineMode(prefs.EngineMode)
	}
	if mode == AIAssistEngineBuiltin {
		writeJSONOK(w, AIAssistModelsResponse{
			Models: []AIAssistRemoteModelItem{},
			Source: "builtin",
			Error:  "请先选择外部 API 引擎",
		})
		return
	}

	baseURL := strings.TrimSpace(req.CustomBaseURL)
	if baseURL == "" {
		baseURL = strings.TrimSpace(prefs.CustomBaseURL)
	}
	apiKey := strings.TrimSpace(req.CustomAPIKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(savedKey)
	}

	if apiKey == "" && !(mode == AIAssistEngineOpenAI && isLocalhostEndpointURL(baseURL)) {
		writeJSONOK(w, AIAssistModelsResponse{
			Models: []AIAssistRemoteModelItem{},
			Error:  "请先填写或保存 API Key",
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	models, err := fetchRemoteAIAssistModels(ctx, mode, apiKey, baseURL)
	if err != nil {
		writeJSONOK(w, AIAssistModelsResponse{
			Models: []AIAssistRemoteModelItem{},
			Error:  err.Error(),
		})
		return
	}
	writeJSONOK(w, AIAssistModelsResponse{
		Models: models,
		Source: "remote",
	})
}
