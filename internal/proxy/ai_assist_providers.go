package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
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

func defaultAIAssistProviderSpecsForLang(lang string) []AIAssistProviderSpec {
	return []AIAssistProviderSpec{
		machineProvider(engineBing, lang),
		machineProvider(engineGoogle, lang),
		machineProvider(engineDeepL, lang),
		machineProvider(engineDeepLX, lang),
		machineProvider(engineLibre, lang),
		machineProvider(engineYoudao, lang),
		machineProvider(engineOpenAIMT, lang),
		{
			ID:             AIAssistEngineOpenAI,
			Name:           i18n.CatFor(lang, "proxy.ai_assist_providers.openai_compatible_api"),
			Category:       providerCategoryLLM,
			DefaultBaseURL: "https://api.openai.com/v1",
			DefaultModel:   "gpt-6-luna",
			KeyPlaceholder: "sk-...",
			RecommendedModels: []string{
				"gpt-6-luna",
				"gpt-6.1-terra",
				"gpt-6.2-sol",
				"deepseek-flash",
				"qwen3.8-flash",
				"google/gemini-flash-lite-latest",
			},
			EndpointPresets: []AIAssistEndpointPreset{
				{ID: "openai", Label: "OpenAI", BaseURL: "https://api.openai.com/v1", DefaultModel: "gpt-6-luna"},
				{ID: "deepseek", Label: "DeepSeek", BaseURL: "https://api.deepseek.com/v1", DefaultModel: "deepseek-flash"},
				{ID: "openrouter", Label: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", DefaultModel: "google/gemini-flash-lite-latest"},
				{ID: "dashscope", Label: "DashScope", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", DefaultModel: "qwen3.8-flash"},
				{ID: "siliconflow", Label: "SiliconFlow", BaseURL: "https://api.siliconflow.cn/v1", DefaultModel: "Qwen/Qwen3.8-Flash"},
				{ID: "zhipu", Label: "Zhipu GLM", BaseURL: "https://open.bigmodel.cn/api/paas/v4", DefaultModel: "glm-5.3-flashx"},
				{ID: "moonshot", Label: "Moonshot", BaseURL: "https://api.moonshot.cn/v1", DefaultModel: "kimi-k3"},
				{ID: "groq", Label: "Groq", BaseURL: "https://api.groq.com/openai/v1", DefaultModel: "llama-4-scout-17b-16e-instruct"},
				{ID: "ollama", Label: "Ollama", BaseURL: "http://127.0.0.1:11434/v1", DefaultModel: "qwen3:8b"},
			},
			SupportsModelFetch: true,
			RequiresAPIKey:     true,
		},
		{
			ID:             AIAssistEngineGemini,
			Name:           i18n.CatFor(lang, "proxy.ai_assist_providers.google_gemini_api"),
			Category:       providerCategoryLLM,
			DefaultBaseURL: "https://generativelanguage.googleapis.com",
			DefaultModel:   "gemini-flash-lite-latest",
			KeyPlaceholder: "AIzaSy...",
			RecommendedModels: []string{
				"gemini-flash-lite-latest",
				"gemini-3.8-flash",
				"gemini-flash-latest",
			},
			SupportsModelFetch: true,
			RequiresAPIKey:     true,
		},
		{
			ID:             AIAssistEngineAnthropic,
			Name:           "Anthropic Claude API",
			Category:       providerCategoryLLM,
			DefaultBaseURL: "https://api.anthropic.com",
			DefaultModel:   "claude-haiku-5-5",
			KeyPlaceholder: "sk-ant-...",
			RecommendedModels: []string{
				"claude-haiku-5-5",
				"claude-sonnet-5-5",
			},
			SupportsModelFetch: true,
			RequiresAPIKey:     true,
		},
		{
			ID:                 AIAssistEngineBuiltin,
			Name:               i18n.CatFor(lang, "proxy.ai_assist_providers.antigravity_built_in"),
			Category:           providerCategoryLLM,
			DefaultModel:       "gemini-3.5-flash-lite",
			SupportsModelFetch: false,
			RequiresAPIKey:     false,
			Notice:             i18n.CatFor(lang, "proxy.ai_assist_providers.note_antigravity_built_in_calls_a_li"),
		},
	}
}

// buildAIAssistProviderSpecsForLang returns the gateway-dispatched provider catalog.
// Advanced users can optionally place ~/.multigravity/ai_assist_providers.json to customize presets.
func buildAIAssistProviderSpecsForLang(lang string) []AIAssistProviderSpec {
	overridePath := filepath.Join(config.GetDataDir(), "ai_assist_providers.json")
	if raw, err := os.ReadFile(overridePath); err == nil && len(raw) > 0 {
		var custom []AIAssistProviderSpec
		if err := json.Unmarshal(raw, &custom); err == nil && len(custom) > 0 {
			return custom
		}
	}
	return defaultAIAssistProviderSpecsForLang(lang)
}

func customPresetLabelFromURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || strings.TrimSpace(u.Host) == "" {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(u.Host))
	runes := []rune(host)
	if len(runes) > 28 {
		return string(runes[:27]) + "…"
	}
	return host
}

func officialPresetLabelForProvider(mode string) string {
	switch mode {
	case AIAssistEngineGemini:
		return "Gemini"
	case AIAssistEngineAnthropic:
		return "Anthropic"
	case AIAssistEngineOpenAI:
		return "OpenAI"
	default:
		return mode
	}
}

// enrichAIAssistProviderSpecsWithSaved merges persisted per-host URL/model records into the
// gateway-dispatched endpointPresets so:
//  1. Tapping a built-in preset (e.g. DeepSeek, DashScope) restores the user's saved URL/model.
//  2. Custom third-party relay hosts saved by the user appear as clickable presets for easy round-trip switching.
//
// Note: spec.DefaultBaseURL is NEVER mutated so empty-URL origin slot resolution stays canonical.
func enrichAIAssistProviderSpecsWithSaved(
	specs []AIAssistProviderSpec,
	slotProfiles map[string]AIAssistEngineProfile,
	savedKeySlots map[string]string,
	activeMode, activeBaseURL string,
	providerProfiles map[string]AIAssistEngineProfile,
	translateProviderProfiles map[string]AIAssistEngineProfile,
) []AIAssistProviderSpec {
	if len(specs) == 0 || len(slotProfiles) == 0 {
		return specs
	}
	out := make([]AIAssistProviderSpec, len(specs))
	copy(out, specs)

	normActiveMode := normalizeAIAssistEngineMode(activeMode)
	activeSlot := ""
	if isCustomAIAssistMode(normActiveMode) && strings.TrimSpace(activeBaseURL) != "" {
		activeSlot = normalizeAIAssistOriginKey(normActiveMode, activeBaseURL)
	}

	sortedSlots := make([]string, 0, len(slotProfiles))
	for slot := range slotProfiles {
		sortedSlots = append(sortedSlots, slot)
	}
	sort.Strings(sortedSlots)

	for idx := range out {
		spec := out[idx]
		if !isCustomAIAssistMode(spec.ID) && !isOpenAIMTMode(spec.ID) {
			continue
		}
		presets := make([]AIAssistEndpointPreset, len(spec.EndpointPresets))
		copy(presets, spec.EndpointPresets)

		seenSlots := make(map[string]struct{}, len(presets)+2)
		for i := range presets {
			slot := normalizeAIAssistOriginKey(spec.ID, presets[i].BaseURL)
			if slot == "" {
				continue
			}
			seenSlots[slot] = struct{}{}
			if saved, ok := slotProfiles[slot]; ok {
				if strings.TrimSpace(saved.BaseURL) != "" {
					presets[i].BaseURL = strings.TrimSpace(saved.BaseURL)
				}
				if strings.TrimSpace(saved.Model) != "" {
					presets[i].DefaultModel = strings.TrimSpace(saved.Model)
				}
			}
		}

		defaultSlot := normalizeAIAssistOriginKey(spec.ID, spec.DefaultBaseURL)
		providerLastSlot := ""
		if pProf, ok := providerProfiles[spec.ID]; ok && strings.TrimSpace(pProf.BaseURL) != "" {
			providerLastSlot = normalizeAIAssistOriginKey(spec.ID, pProf.BaseURL)
		}
		trProviderLastSlot := ""
		if trProf, ok := translateProviderProfiles[spec.ID]; ok && strings.TrimSpace(trProf.BaseURL) != "" {
			trProviderLastSlot = normalizeAIAssistOriginKey(spec.ID, trProf.BaseURL)
		}

		prefix := spec.ID + "|"
		var customPresets []AIAssistEndpointPreset
		for _, slot := range sortedSlots {
			if !strings.HasPrefix(slot, prefix) {
				continue
			}
			if _, already := seenSlots[slot]; already {
				continue
			}
			if len(presets) == 0 && slot == defaultSlot {
				continue
			}
			prof := slotProfiles[slot]
			baseURL := strings.TrimSpace(prof.BaseURL)
			if baseURL == "" {
				continue
			}
			hasSavedKey := strings.TrimSpace(savedKeySlots[slot]) != ""
			isLocal := isLocalhostEndpointURL(baseURL)
			isCurrent := slot == activeSlot
			isProviderLast := slot == providerLastSlot || slot == trProviderLastSlot
			if !hasSavedKey && !isLocal && !isCurrent && !isProviderLast {
				continue
			}
			label := customPresetLabelFromURL(baseURL)
			if label == "" {
				continue
			}
			model := strings.TrimSpace(prof.Model)
			if model == "" {
				model = spec.DefaultModel
			}
			customPresets = append(customPresets, AIAssistEndpointPreset{
				ID:           "saved:" + slot,
				Label:        label,
				BaseURL:      baseURL,
				DefaultModel: model,
			})
			seenSlots[slot] = struct{}{}
		}

		if len(customPresets) > 0 {
			if len(presets) == 0 && strings.TrimSpace(spec.DefaultBaseURL) != "" {
				officialURL := spec.DefaultBaseURL
				officialModel := spec.DefaultModel
				if saved, ok := slotProfiles[defaultSlot]; ok {
					if strings.TrimSpace(saved.BaseURL) != "" {
						officialURL = strings.TrimSpace(saved.BaseURL)
					}
					if strings.TrimSpace(saved.Model) != "" {
						officialModel = strings.TrimSpace(saved.Model)
					}
				}
				presets = append([]AIAssistEndpointPreset{{
					ID:           spec.ID + "-official",
					Label:        officialPresetLabelForProvider(spec.ID),
					BaseURL:      officialURL,
					DefaultModel: officialModel,
				}}, customPresets...)
			} else {
				presets = append(customPresets, presets...)
			}
		}

		spec.EndpointPresets = presets
		out[idx] = spec
	}
	return out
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
		return trimmed + "?limit=100"
	}
	if strings.HasSuffix(lower, "/messages") {
		return trimmed[:len(trimmed)-len("/messages")] + "/models?limit=100"
	}
	if strings.HasSuffix(lower, "/v1") {
		return trimmed + "/models?limit=100"
	}
	return trimmed + "/v1/models?limit=100"
}

func lightweightModelRank(id string) int {
	lower := strings.ToLower(id)
	// Demote non-text / embedding / audio / moderation / image / video models so they never rank above chat models.
	for _, bad := range []string{
		"embedding", "embed", "whisper", "tts", "dall-e", "imagen", "image", "veo", "sora",
		"video", "music", "flux", "sdxl", "moderation", "audio", "realtime", "transcribe", "rerank", "bge-",
	} {
		if strings.Contains(lower, bad) {
			return 50
		}
	}
	// Promote fast, economical lightweight chat/translation models to the top.
	for _, top := range []string{
		"flash-lite", "haiku", "gpt-6-luna", "deepseek-flash", "qwen3.8-flash",
		"glm-5.3-flash", "hy4-flash", "4o-mini", "gpt-4.1-mini", "gpt-4.1-nano",
	} {
		if strings.Contains(lower, top) {
			return 0
		}
	}
	for _, fast := range []string{
		"flash", "luna", "gpt-6.1-terra", "gpt-6.2-sol", "mini", "lite", "turbo", "deepseek-chat", "nano",
	} {
		if strings.Contains(lower, fast) {
			return 1
		}
	}
	for _, flagship := range []string{"gpt-6.3-astra", "gpt-6.2-astra", "gpt-6-sol", "gpt-6.1-sol"} {
		if strings.Contains(lower, flagship) {
			return 2
		}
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
	if len(deduped) > 500 {
		deduped = deduped[:500]
	}
	return deduped
}

func fetchRemoteAIAssistModels(ctx context.Context, mode, apiKey, baseURL string) ([]AIAssistRemoteModelItem, error) {
	return fetchRemoteAIAssistModelsWithClient(ctx, customAIAssistClient, mode, apiKey, baseURL)
}

func fetchRemoteAIAssistModelsWithClient(ctx context.Context, client *http.Client, mode, apiKey, baseURL string) ([]AIAssistRemoteModelItem, error) {
	if client == nil {
		client = customAIAssistClient
	}
	const maxModelsBodyBytes = 8 * 1024 * 1024 // Accommodate large catalogs like OpenRouter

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
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxModelsBodyBytes))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("Gemini Models HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(raw, apiKey))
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

	case AIAssistEngineOpenAI, engineOpenAIMT:
		endpoint := resolveOpenAIModelsListURL(baseURL)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxModelsBodyBytes))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("OpenAI Models HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(raw, apiKey))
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
		sorted := sortRemoteModels(out)
		if mode == engineOpenAIMT {
			sort.SliceStable(sorted, func(i, j int) bool {
				mi, mj := isTranslationOnlyModelID(sorted[i].ID), isTranslationOnlyModelID(sorted[j].ID)
				if mi != mj {
					return mi
				}
				return false
			})
		}
		return sorted, nil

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
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxModelsBodyBytes))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("Anthropic Models HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(raw, apiKey))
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
// selected custom API provider. Persisted keys are ONLY reused when (engineMode, scheme://host[:port])
// matches an exact saved slot, preventing cross-origin key exfiltration.
func (p *Proxy) HandleAIAssistModels(w http.ResponseWriter, r *http.Request) {
	setAssistCapabilities(w)
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)

	var req AIAssistModelsRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}

	prefs := p.AIAssistPrefs()
	rawReqMode := strings.TrimSpace(req.EngineMode)
	normTrMode := normalizeTranslateEngineMode(rawReqMode)
	if isMachineMode(normTrMode) && !machineUsesModel(normTrMode) {
		writeJSONError(w, "Machine translation providers do not use models.", http.StatusBadRequest)
		return
	}
	var mode string
	if isOpenAIMTMode(normTrMode) {
		mode = engineOpenAIMT
	} else {
		mode = normalizeAIAssistEngineMode(rawReqMode)
		if rawReqMode == "" && strings.TrimSpace(prefs.EngineMode) != "" {
			mode = normalizeAIAssistEngineMode(prefs.EngineMode)
		}
	}
	if mode == AIAssistEngineBuiltin {
		writeJSONOK(w, AIAssistModelsResponse{
			Models: []AIAssistRemoteModelItem{},
			Source: "builtin",
			Error:  i18n.CatFor(uiLang, "proxy.ai_assist_providers.please_select_an_external_api_provid"),
		})
		return
	}

	baseURL := strings.TrimSpace(req.CustomBaseURL)
	if baseURL == "" {
		if mode == engineOpenAIMT {
			if normalizeTranslateEngineMode(prefs.TranslateEngineMode) == engineOpenAIMT {
				baseURL = strings.TrimSpace(prefs.TranslateCustomBaseURL)
			}
		} else if normalizeAIAssistEngineMode(prefs.EngineMode) == mode && strings.TrimSpace(prefs.CustomBaseURL) != "" {
			// Only inherit saved CustomBaseURL when querying the same provider; otherwise use provider default.
			baseURL = strings.TrimSpace(prefs.CustomBaseURL)
		} else {
			baseURL = defaultBaseURLForAIAssistMode(mode)
		}
	}
	if mode == engineOpenAIMT && baseURL == "" {
		writeJSONOK(w, AIAssistModelsResponse{
			Models: []AIAssistRemoteModelItem{},
			Error:  openAIMTRequiresBaseURLError(uiLang),
		})
		return
	}
	if err := p.validateAIAssistBaseURL(baseURL, r.Host, uiLang); err != nil {
		writeJSONOK(w, AIAssistModelsResponse{
			Models: []AIAssistRemoteModelItem{},
			Error:  err.Error(),
		})
		return
	}

	apiKey := strings.TrimSpace(req.CustomAPIKey)
	if apiKey == "" {
		// Strict per-(provider, origin) slot lookup — NEVER send a saved key to a different provider or origin!
		apiKey = p.aiAssistPrefs.GetKeyForSlot(mode, baseURL)
	}

	if apiKey == "" && mode != engineOpenAIMT && !(mode == AIAssistEngineOpenAI && isLocalhostEndpointURL(baseURL)) {
		writeJSONOK(w, AIAssistModelsResponse{
			Models: []AIAssistRemoteModelItem{},
			Error:  i18n.CatFor(uiLang, "proxy.ai_assist_providers.no_saved_api_key_for_this_host_pleas"),
		})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	models, err := fetchRemoteAIAssistModelsWithClient(ctx, p.aiAssistHTTPClient(), mode, apiKey, baseURL)
	if err != nil {
		writeJSONOK(w, AIAssistModelsResponse{
			Models: []AIAssistRemoteModelItem{},
			Error:  formatAIAssistTestError(err, apiKey, uiLang),
		})
		return
	}
	writeJSONOK(w, AIAssistModelsResponse{
		Models: models,
		Source: "remote",
	})
}
