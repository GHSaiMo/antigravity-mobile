package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// AIAssistModelInfo describes the lightweight model used for stateless GetModelResponse calls.
type AIAssistModelInfo struct {
	ID   string `json:"id"`
	Enum string `json:"enum"`
	Name string `json:"name"`
}

// preferredAIAssistModels orders candidate lightweight models from fastest/cheapest to heavier fallback.
var preferredAIAssistModels = []AIAssistModelInfo{
	{ID: "gemini-3.5-flash-lite", Enum: "MODEL_PLACEHOLDER_M198", Name: "Gemini 3.5 Flash Lite"},
	{ID: "gemini-3.1-flash-lite", Enum: "MODEL_PLACEHOLDER_M50", Name: "Gemini 3.1 Flash Lite"},
	{ID: "gemini-3-flash", Enum: "MODEL_PLACEHOLDER_M18", Name: "Gemini 3 Flash"},
	{ID: "gemini-3.8-flash-low", Enum: "MODEL_PLACEHOLDER_M320", Name: "Gemini 3.8 Flash (Low)"},
	{ID: "gemini-4-hydrogen-low", Enum: "MODEL_PLACEHOLDER_M527", Name: "Gemini 4 Hydrogen (Low)"},
}

// preferredAIAssistFallbackModels orders stronger non-Lite fallback models used when a Flash Lite
// model echoes untranslated source text or returns malformed batch JSON.
var preferredAIAssistFallbackModels = []AIAssistModelInfo{
	{ID: "gemini-4-hydrogen-low", Enum: "MODEL_PLACEHOLDER_M527", Name: "Gemini 4 Hydrogen (Low)"},
	{ID: "gemini-3.8-flash-low", Enum: "MODEL_PLACEHOLDER_M320", Name: "Gemini 3.8 Flash (Low)"},
	{ID: "gemini-3-flash", Enum: "MODEL_PLACEHOLDER_M18", Name: "Gemini 3 Flash"},
}

var (
	// Bound concurrent stateless GetModelResponse calls so bursts never saturate the local language_server.
	lsModelResponseSem   = make(chan struct{}, 2)
	customAIAssistSem    = make(chan struct{}, 4)
	customAIAssistClient = &http.Client{
		Timeout: 25 * time.Second,
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			MaxIdleConns:        16,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     60 * time.Second,
		},
	}

	reBearerSecret = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._~+/=-]{12,}`)
	reTokenSecret  = regexp.MustCompile(`\b(?:ya29\.[A-Za-z0-9_-]{16,}|AIza[A-Za-z0-9_-]{20,}|sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{16,}|xox[baprs]-[A-Za-z0-9-]{12,}|1//[A-Za-z0-9_-]{16,})\b`)
	reEmailSecret  = regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`)
	reControlChars = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`)
)

// redactSensitiveForAI strips common credentials, tokens, emails, and control characters
// before sending prompt excerpts to GetModelResponse or custom AI Assist endpoints.
func redactSensitiveForAI(raw string) string {
	if raw == "" {
		return ""
	}
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = reControlChars.ReplaceAllString(s, " ")
	s = reBearerSecret.ReplaceAllString(s, "Bearer [REDACTED]")
	s = reTokenSecret.ReplaceAllString(s, "[REDACTED_SECRET]")
	s = reEmailSecret.ReplaceAllString(s, "[REDACTED_EMAIL]")
	return strings.TrimSpace(s)
}

func isLocalhostEndpointURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".local")
}

// activeCustomAIAssistConfig resolves any user-configured custom API provider/key/endpoint/model.
func (p *Proxy) activeCustomAIAssistConfig() (mode, apiKey, baseURL, modelID, displayName string, active bool) {
	if p == nil {
		return "", "", "", "", "", false
	}
	prefs, secret := p.aiAssistPrefsWithSecret()
	mode = normalizeAIAssistEngineMode(prefs.EngineMode)
	if mode == AIAssistEngineBuiltin {
		return AIAssistEngineBuiltin, "", "", "", "", false
	}
	apiKey = strings.TrimSpace(secret)
	baseURL = strings.TrimSpace(prefs.CustomBaseURL)
	modelID = strings.TrimSpace(prefs.CustomModel)

	switch mode {
	case AIAssistEngineGemini:
		if baseURL == "" {
			baseURL = "https://generativelanguage.googleapis.com"
		}
		if modelID == "" {
			modelID = "gemini-2.5-flash-lite"
		}
		if apiKey == "" {
			return mode, "", baseURL, modelID, "Gemini API · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "Gemini API · " + modelID, true

	case AIAssistEngineOpenAI:
		if baseURL == "" {
			baseURL = "https://api.openai.com/v1"
		}
		if modelID == "" {
			modelID = "gpt-4o-mini"
		}
		if apiKey == "" && !isLocalhostEndpointURL(baseURL) {
			return mode, "", baseURL, modelID, "OpenAI · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "OpenAI · " + modelID, true

	case AIAssistEngineAnthropic:
		if baseURL == "" {
			baseURL = "https://api.anthropic.com"
		}
		if modelID == "" {
			modelID = "claude-3-5-haiku-latest"
		}
		if apiKey == "" {
			return mode, "", baseURL, modelID, "Claude API · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "Claude API · " + modelID, true
	}

	return AIAssistEngineBuiltin, "", "", "", "", false
}

// ResolveAIAssistModel selects the custom model if a custom API Key is active, otherwise the lightest
// live Flash model available from GetAvailableModels.
func (p *Proxy) ResolveAIAssistModel(ctx context.Context) AIAssistModelInfo {
	if mode, _, _, modelID, displayName, active := p.activeCustomAIAssistConfig(); active {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_" + strings.ToUpper(mode),
			Name: displayName,
		}
	} else if mode != "" && mode != AIAssistEngineBuiltin {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_UNCONFIGURED",
			Name: displayName + " (未填写 API Key)",
		}
	}

	// Ensure liveModels has had a chance to populate if an upstream is active.
	if p != nil {
		port, _ := p.ActiveUpstream()
		if port > 0 {
			liveModels.mu.RLock()
			hasCatalog := len(liveModels.byID) > 0
			liveModels.mu.RUnlock()
			if !hasCatalog {
				rCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
				p.ensureLiveModels(rCtx)
				cancel()
			}
		}
	}

	liveModels.mu.RLock()
	defer liveModels.mu.RUnlock()
	if len(liveModels.byID) > 0 {
		for _, cand := range preferredAIAssistModels {
			if opt, ok := liveModels.byID[strings.ToLower(cand.ID)]; ok && strings.TrimSpace(opt.Enum) != "" {
				if isUnavailableModelTag(opt.Tag) {
					continue
				}
				name := strings.TrimSpace(opt.Name)
				if name == "" {
					name = cand.Name
				}
				return AIAssistModelInfo{
					ID:   opt.ID,
					Enum: opt.Enum,
					Name: name,
				}
			}
		}
		// Secondary dynamic scan: any non-unavailable Gemini Flash Lite / Flash Low model in catalog.
		for _, opt := range liveModels.byID {
			if opt.Provider != "gemini" || strings.TrimSpace(opt.Enum) == "" || isUnavailableModelTag(opt.Tag) || isRetiredEnum(opt.Enum) {
				continue
			}
			lower := strings.ToLower(opt.ID)
			if strings.Contains(lower, "flash-lite") && !strings.Contains(lower, "tab_") && !strings.Contains(lower, "image") {
				name := strings.TrimSpace(opt.Name)
				if name == "" {
					name = opt.ID
				}
				return AIAssistModelInfo{ID: opt.ID, Enum: opt.Enum, Name: name}
			}
		}
	}
	return preferredAIAssistModels[0]
}

// ResolveAIAssistFallbackModel picks a stronger non-Lite model (distinct from excludeEnum) for
// automatic retry when the primary Flash Lite model echoes untranslated input or outputs bad JSON.
func (p *Proxy) ResolveAIAssistFallbackModel(ctx context.Context, excludeEnum string) *AIAssistModelInfo {
	if strings.HasPrefix(excludeEnum, "CUSTOM_API") {
		return nil
	}
	if mode, _, _, _, _, _ := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		return nil
	}

	liveModels.mu.RLock()
	defer liveModels.mu.RUnlock()
	if len(liveModels.byID) > 0 {
		for _, cand := range preferredAIAssistFallbackModels {
			if cand.Enum == excludeEnum {
				continue
			}
			if opt, ok := liveModels.byID[strings.ToLower(cand.ID)]; ok && strings.TrimSpace(opt.Enum) != "" {
				if isUnavailableModelTag(opt.Tag) || opt.Enum == excludeEnum {
					continue
				}
				name := strings.TrimSpace(opt.Name)
				if name == "" {
					name = cand.Name
				}
				return &AIAssistModelInfo{
					ID:   opt.ID,
					Enum: opt.Enum,
					Name: name,
				}
			}
		}
	}
	for _, cand := range preferredAIAssistFallbackModels {
		if cand.Enum != excludeEnum {
			cp := cand
			return &cp
		}
	}
	return nil
}

// IsAIAssistAvailable reports whether AI Assist can execute model calls (either via a configured
// custom API Key or the connected language_server's GetModelResponse RPC).
func (p *Proxy) IsAIAssistAvailable() bool {
	if p == nil {
		return false
	}
	if mode, _, _, _, _, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		return active
	}
	c := p.currentCompatibility(nil)
	if c == nil || !c.Checked {
		return true
	}
	for _, u := range c.Unavailable {
		if u == "ai_assist" {
			return false
		}
	}
	return true
}

// TestAIAssistConnection sends a minimal verification prompt through the currently selected engine.
func (p *Proxy) TestAIAssistConnection(ctx context.Context) (string, AIAssistModelInfo, error) {
	if mode, _, _, _, displayName, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin && !active {
		return "", AIAssistModelInfo{Name: displayName}, fmt.Errorf("请先填写有效的 API Key")
	}
	return p.CallLSModelResponse(ctx, "Reply with the single word OK.", nil)
}

// CallLSModelResponse invokes either the configured custom AI Assist API (Gemini / OpenAI-compatible /
// Anthropic) or the local Antigravity language_server's stateless GetModelResponse RPC.
func (p *Proxy) CallLSModelResponse(ctx context.Context, prompt string, modelOverride *AIAssistModelInfo) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}

	if p != nil {
		if mode, apiKey, baseURL, modelID, displayName, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
			customInfo := AIAssistModelInfo{
				ID:   modelID,
				Enum: "CUSTOM_API_" + strings.ToUpper(mode),
				Name: displayName,
			}
			if !active {
				return "", customInfo, fmt.Errorf("custom AI Assist API key is not configured")
			}
			select {
			case customAIAssistSem <- struct{}{}:
				defer func() { <-customAIAssistSem }()
			case <-ctx.Done():
				return "", customInfo, ctx.Err()
			}
			reply, err := callCustomAIAssistEndpoint(ctx, mode, apiKey, baseURL, modelID, prompt)
			return strings.TrimSpace(reply), customInfo, err
		}
	}

	model := preferredAIAssistModels[0]
	if modelOverride != nil && strings.TrimSpace(modelOverride.Enum) != "" {
		model = *modelOverride
	} else {
		model = p.ResolveAIAssistModel(ctx)
	}

	if p != nil && p.lsModelResponseHook != nil {
		text, err := p.lsModelResponseHook(ctx, prompt, model.Enum)
		return strings.TrimSpace(text), model, err
	}

	if p == nil {
		return "", model, fmt.Errorf("proxy is nil")
	}

	select {
	case lsModelResponseSem <- struct{}{}:
		defer func() { <-lsModelResponseSem }()
	case <-ctx.Done():
		return "", model, ctx.Err()
	}

	reqBody := map[string]interface{}{
		"prompt": prompt,
		"model":  model.Enum,
	}
	rawResp, status, err := p.callUpstreamRPCLong(ctx, "GetModelResponse", reqBody)
	if err != nil {
		return "", model, err
	}
	if status != http.StatusOK {
		return "", model, fmt.Errorf("GetModelResponse HTTP %d: %s", status, strings.TrimSpace(string(rawResp)))
	}

	var parsed struct {
		Response string `json:"response"`
	}
	if err := json.Unmarshal(rawResp, &parsed); err != nil {
		return "", model, fmt.Errorf("parse GetModelResponse: %w", err)
	}
	return strings.TrimSpace(parsed.Response), model, nil
}

func resolveGeminiGenerateURL(baseURL, modelID string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	cleanModel := strings.TrimPrefix(strings.TrimSpace(modelID), "models/")
	if strings.Contains(trimmed, ":generateContent") {
		return trimmed
	}
	if strings.HasSuffix(trimmed, "/v1beta") || strings.HasSuffix(trimmed, "/v1") {
		return fmt.Sprintf("%s/models/%s:generateContent", trimmed, url.PathEscape(cleanModel))
	}
	return fmt.Sprintf("%s/v1beta/models/%s:generateContent", trimmed, url.PathEscape(cleanModel))
}

func resolveOpenAIChatCompletionsURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/chat/completions") {
		return trimmed
	}
	// Providers like /v1, /v4 (Zhipu), /compatible-mode/v1 (DashScope), /api/paas/v4, /openai
	if regexp.MustCompile(`/v\d+$`).MatchString(lower) || strings.HasSuffix(lower, "/openai") {
		return trimmed + "/chat/completions"
	}
	return trimmed + "/v1/chat/completions"
}

func resolveAnthropicMessagesURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/messages") {
		return trimmed
	}
	if strings.HasSuffix(lower, "/v1") {
		return trimmed + "/messages"
	}
	return trimmed + "/v1/messages"
}

func truncateHTTPErrorSnippet(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > 220 {
		return s[:220] + "..."
	}
	return s
}

func callCustomAIAssistEndpoint(ctx context.Context, mode, apiKey, baseURL, modelID, prompt string) (string, error) {
	switch mode {
	case AIAssistEngineGemini:
		endpoint := resolveGeminiGenerateURL(baseURL, modelID)
		payload := map[string]interface{}{
			"contents": []map[string]interface{}{
				{
					"role": "user",
					"parts": []map[string]string{
						{"text": prompt},
					},
				},
			},
			"generationConfig": map[string]interface{}{
				"temperature": 0.2,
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
		req.Header.Set("x-goog-api-key", apiKey)

		resp, err := customAIAssistClient.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return "", err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("Gemini API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes))
		}
		var parsed struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("parse Gemini response: %w", err)
		}
		var sb strings.Builder
		if len(parsed.Candidates) > 0 {
			for _, part := range parsed.Candidates[0].Content.Parts {
				sb.WriteString(part.Text)
			}
		}
		out := strings.TrimSpace(sb.String())
		if out == "" {
			return "", fmt.Errorf("Gemini API returned empty content")
		}
		return out, nil

	case AIAssistEngineOpenAI:
		endpoint := resolveOpenAIChatCompletionsURL(baseURL)
		payload := map[string]interface{}{
			"model": modelID,
			"messages": []map[string]string{
				{"role": "user", "content": prompt},
			},
			"temperature": 0.2,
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
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}

		resp, err := customAIAssistClient.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return "", err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("OpenAI API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes))
		}
		var parsed struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("parse OpenAI response: %w", err)
		}
		if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
			return "", fmt.Errorf("OpenAI API returned empty choices")
		}
		return strings.TrimSpace(parsed.Choices[0].Message.Content), nil

	case AIAssistEngineAnthropic:
		endpoint := resolveAnthropicMessagesURL(baseURL)
		payload := map[string]interface{}{
			"model":      modelID,
			"max_tokens": 1024,
			"messages": []map[string]string{
				{"role": "user", "content": prompt},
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
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")

		resp, err := customAIAssistClient.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return "", err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("Anthropic API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes))
		}
		var parsed struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("parse Anthropic response: %w", err)
		}
		var sb strings.Builder
		for _, block := range parsed.Content {
			if block.Type == "" || block.Type == "text" {
				sb.WriteString(block.Text)
			}
		}
		out := strings.TrimSpace(sb.String())
		if out == "" {
			return "", fmt.Errorf("Anthropic API returned empty content")
		}
		return out, nil
	}

	return "", fmt.Errorf("unsupported AI Assist engine mode: %s", mode)
}
