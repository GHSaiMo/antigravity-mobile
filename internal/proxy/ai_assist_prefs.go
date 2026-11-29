package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

const (
	AIAssistEngineBuiltin   = "builtin"
	AIAssistEngineGemini    = "gemini"
	AIAssistEngineOpenAI    = "openai"
	AIAssistEngineAnthropic = "anthropic"
)

// AIAssistPrefs holds gateway-persisted, cross-device AI Assist preferences.
// All capabilities default to opt-in (false) so no extra model calls are issued unexpectedly.
// Note: CustomAPIKey is intentionally omitted from AIAssistPrefs JSON responses so secrets
// are never echoed back in cleartext; clients inspect HasCustomAPIKey / MaskedAPIKey instead.
type AIAssistPrefs struct {
	TitleTranslateEnabled       bool   `json:"titleTranslateEnabled"`
	TitleTranslateEnabledAt     string `json:"titleTranslateEnabledAt,omitempty"` // RFC3339 timestamp; only conversations created after enabling are auto-translated
	TitleTranslateLang          string `json:"titleTranslateLang,omitempty"`      // BCP-47 tag (e.g. "zh-Hans", "ja", "pt-BR"), empty = auto
	TitleTranslateLangName      string `json:"titleTranslateLangName,omitempty"`  // English display name (e.g. "Simplified Chinese", "Portuguese")
	StepPlanTranslateEnabled    bool   `json:"stepPlanTranslateEnabled"`
	FocusTranslateEnabled       bool   `json:"focusTranslateEnabled"`
	StepDetailTranslateEnabled  bool   `json:"stepDetailTranslateEnabled"`
	NextPromptEnabled           bool   `json:"nextPromptEnabled"`
	PostCompactRehydrateEnabled bool   `json:"postCompactRehydrateEnabled"`

	EngineMode    string `json:"engineMode,omitempty"`    // "builtin" (default), "gemini", "openai", "anthropic"
	CustomBaseURL string `json:"customBaseUrl,omitempty"` // Optional custom endpoint URL
	CustomModel   string `json:"customModel,omitempty"`   // Optional custom model ID
}

// AIAssistPrefsPatch supports partial updates from mobile/web settings clients.
type AIAssistPrefsPatch struct {
	TitleTranslateEnabled       *bool   `json:"titleTranslateEnabled,omitempty"`
	TitleTranslateLang          *string `json:"titleTranslateLang,omitempty"`
	TitleTranslateLangName      *string `json:"titleTranslateLangName,omitempty"`
	StepPlanTranslateEnabled    *bool   `json:"stepPlanTranslateEnabled,omitempty"`
	FocusTranslateEnabled       *bool   `json:"focusTranslateEnabled,omitempty"`
	StepDetailTranslateEnabled  *bool   `json:"stepDetailTranslateEnabled,omitempty"`
	NextPromptEnabled           *bool   `json:"nextPromptEnabled,omitempty"`
	PostCompactRehydrateEnabled *bool   `json:"postCompactRehydrateEnabled,omitempty"`

	EngineMode     *string `json:"engineMode,omitempty"`
	CustomBaseURL  *string `json:"customBaseUrl,omitempty"`
	CustomModel    *string `json:"customModel,omitempty"`
	CustomAPIKey   *string `json:"customApiKey,omitempty"`   // "" clears saved key; non-empty updates key; nil preserves existing key
	TestConnection *bool   `json:"testConnection,omitempty"` // When true, runs a live connectivity check and populates TestOK/TestMessage
}

// AIAssistEndpointPreset describes a gateway-dispatched quick endpoint preset (e.g. DeepSeek, OpenRouter).
type AIAssistEndpointPreset struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	BaseURL      string `json:"baseUrl"`
	DefaultModel string `json:"defaultModel"`
}

// AIAssistProviderSpec describes an inference engine provider dispatched by the gateway so iOS/Web/Android
// clients stay synchronized without hardcoding URLs or model catalogs.
type AIAssistProviderSpec struct {
	ID                 string                   `json:"id"`
	Name               string                   `json:"name"`
	DefaultBaseURL     string                   `json:"defaultBaseUrl,omitempty"`
	DefaultModel       string                   `json:"defaultModel,omitempty"`
	KeyPlaceholder     string                   `json:"keyPlaceholder,omitempty"`
	RecommendedModels  []string                 `json:"recommendedModels,omitempty"`
	EndpointPresets    []AIAssistEndpointPreset `json:"endpointPresets,omitempty"`
	SupportsModelFetch bool                     `json:"supportsModelFetch"`
	RequiresAPIKey     bool                     `json:"requiresApiKey"`
}

// AIAssistStatusResponse is returned by GET and POST /gateway/ai-assist/prefs.
type AIAssistStatusResponse struct {
	Prefs                  AIAssistPrefs          `json:"prefs"`
	ModelID                string                 `json:"modelId"`
	ModelName              string                 `json:"modelName"`
	ResolvedLang           string                 `json:"resolvedLang"`
	ResolvedLangName       string                 `json:"resolvedLangName"`
	Available              bool                   `json:"available"`
	RehydrateHookInstalled bool                   `json:"rehydrateHookInstalled"`

	HasCustomAPIKey   bool                   `json:"hasCustomApiKey"`
	MaskedAPIKey      string                 `json:"maskedApiKey,omitempty"`
	UsingCustomEngine bool                   `json:"usingCustomEngine"`
	Providers         []AIAssistProviderSpec `json:"providers,omitempty"`

	TestOK        *bool  `json:"testOk,omitempty"`
	TestMessage   string `json:"testMessage,omitempty"`
	TestLatencyMs int64  `json:"testLatencyMs,omitempty"`
}

type aiAssistPrefsDisk struct {
	AIAssistPrefs
	CustomAPIKey string `json:"customApiKey,omitempty"`
}

type aiAssistPrefsStore struct {
	mu           sync.RWMutex
	loaded       bool
	path         string
	prefs        AIAssistPrefs
	customAPIKey string
}

func envBoolDefaultFalse(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

func normalizeAIAssistEngineMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case AIAssistEngineGemini, "google":
		return AIAssistEngineGemini
	case AIAssistEngineOpenAI, "openai-compatible", "compatible":
		return AIAssistEngineOpenAI
	case AIAssistEngineAnthropic, "claude":
		return AIAssistEngineAnthropic
	default:
		return AIAssistEngineBuiltin
	}
}

func maskSecretAPIKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	n := len(runes)
	if n <= 8 {
		return "••••••••"
	}
	prefixLen := 4
	if strings.HasPrefix(trimmed, "sk-") && n > 10 {
		prefixLen = 5
	}
	return string(runes[:prefixLen]) + "••••••" + string(runes[n-4:])
}

func defaultAIAssistPrefs() AIAssistPrefs {
	titleEnabled := envBoolDefaultFalse("MGY_AI_TITLE_TRANSLATE")
	enabledAt := ""
	if titleEnabled {
		enabledAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	mode := normalizeAIAssistEngineMode(os.Getenv("MGY_AI_ASSIST_ENGINE"))
	if mode == AIAssistEngineBuiltin {
		mode = ""
	}
	return AIAssistPrefs{
		TitleTranslateEnabled:       titleEnabled,
		TitleTranslateEnabledAt:     enabledAt,
		StepPlanTranslateEnabled:    envBoolDefaultFalse("MGY_AI_STEP_PLAN_TRANSLATE"),
		FocusTranslateEnabled:       envBoolDefaultFalse("MGY_AI_FOCUS_TRANSLATE"),
		StepDetailTranslateEnabled:  envBoolDefaultFalse("MGY_AI_STEP_DETAIL_TRANSLATE"),
		NextPromptEnabled:           envBoolDefaultFalse("MGY_AI_NEXT_PROMPT"),
		PostCompactRehydrateEnabled: envBoolDefaultFalse("MGY_POST_COMPACT_REHYDRATE"),
		EngineMode:                  mode,
		CustomBaseURL:               strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_BASE_URL")),
		CustomModel:                 strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_MODEL")),
	}
}

func defaultEnvAIAssistAPIKey() string {
	if v := strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_API_KEY")); v != "" {
		return v
	}
	return ""
}

func aiAssistPrefsFilePath() string {
	return filepath.Join(config.GetDataDir(), "ai_assist_prefs.json")
}

func (s *aiAssistPrefsStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	diskPayload := aiAssistPrefsDisk{
		AIAssistPrefs: s.prefs,
		CustomAPIKey:  s.customAPIKey,
	}
	data, err := json.MarshalIndent(diskPayload, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *aiAssistPrefsStore) ensureLoadedLocked() {
	wantPath := aiAssistPrefsFilePath()
	if s.loaded && s.path == wantPath {
		return
	}
	s.path = wantPath
	s.prefs = defaultAIAssistPrefs()
	s.customAPIKey = defaultEnvAIAssistAPIKey()
	s.loaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var disk struct {
		AIAssistPrefsPatch
		TitleTranslateEnabledAt string `json:"titleTranslateEnabledAt,omitempty"`
	}
	if err := json.Unmarshal(data, &disk); err != nil {
		slog.Warn("[AIAssist] Failed to parse ai_assist_prefs.json, using defaults", "err", err)
		return
	}
	applyAIAssistPrefsPatch(&s.prefs, &s.customAPIKey, disk.AIAssistPrefsPatch)
	if s.prefs.TitleTranslateEnabled {
		if _, ok := parseSummaryTimestamp(disk.TitleTranslateEnabledAt); ok {
			s.prefs.TitleTranslateEnabledAt = strings.TrimSpace(disk.TitleTranslateEnabledAt)
		} else {
			// Backfill a "now" watermark on upgrade so previously existing conversations are never rewritten.
			s.prefs.TitleTranslateEnabledAt = time.Now().UTC().Format(time.RFC3339Nano)
			_ = s.saveLocked()
		}
	} else {
		s.prefs.TitleTranslateEnabledAt = ""
	}
}

func applyAIAssistPrefsPatch(dst *AIAssistPrefs, dstKey *string, patch AIAssistPrefsPatch) {
	if patch.TitleTranslateEnabled != nil {
		dst.TitleTranslateEnabled = *patch.TitleTranslateEnabled
	}
	if patch.TitleTranslateLang != nil {
		lang := strings.TrimSpace(*patch.TitleTranslateLang)
		if strings.EqualFold(lang, "auto") || strings.EqualFold(lang, "system") {
			lang = ""
		}
		if len(lang) <= 32 {
			if patch.TitleTranslateLangName == nil && (lang != dst.TitleTranslateLang || lang == "") {
				// Prevent stale English language name from leaking across language switches or reset to auto.
				dst.TitleTranslateLangName = ""
			}
			dst.TitleTranslateLang = lang
		}
	}
	if patch.TitleTranslateLangName != nil {
		name := strings.TrimSpace(*patch.TitleTranslateLangName)
		if len(name) <= 64 {
			dst.TitleTranslateLangName = name
		}
	}
	if patch.StepPlanTranslateEnabled != nil {
		dst.StepPlanTranslateEnabled = *patch.StepPlanTranslateEnabled
	}
	if patch.FocusTranslateEnabled != nil {
		dst.FocusTranslateEnabled = *patch.FocusTranslateEnabled
	}
	if patch.StepDetailTranslateEnabled != nil {
		dst.StepDetailTranslateEnabled = *patch.StepDetailTranslateEnabled
	}
	if patch.NextPromptEnabled != nil {
		dst.NextPromptEnabled = *patch.NextPromptEnabled
	}
	if patch.PostCompactRehydrateEnabled != nil {
		dst.PostCompactRehydrateEnabled = *patch.PostCompactRehydrateEnabled
	}
	if patch.EngineMode != nil {
		mode := normalizeAIAssistEngineMode(*patch.EngineMode)
		if mode == AIAssistEngineBuiltin {
			dst.EngineMode = ""
		} else {
			dst.EngineMode = mode
		}
	}
	if patch.CustomBaseURL != nil {
		u := strings.TrimSpace(*patch.CustomBaseURL)
		if len(u) <= 512 {
			dst.CustomBaseURL = u
		}
	}
	if patch.CustomModel != nil {
		m := strings.TrimSpace(*patch.CustomModel)
		if len(m) <= 128 {
			dst.CustomModel = m
		}
	}
	if patch.CustomAPIKey != nil && dstKey != nil {
		k := strings.TrimSpace(*patch.CustomAPIKey)
		if len(k) <= 512 {
			*dstKey = k
		}
	}
}

func (s *aiAssistPrefsStore) Get() AIAssistPrefs {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return s.prefs
}

func (s *aiAssistPrefsStore) GetWithSecret() (AIAssistPrefs, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return s.prefs, s.customAPIKey
}

func (s *aiAssistPrefsStore) Update(patch AIAssistPrefsPatch) (AIAssistPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	wasEnabled := s.prefs.TitleTranslateEnabled
	applyAIAssistPrefsPatch(&s.prefs, &s.customAPIKey, patch)
	if s.prefs.TitleTranslateEnabled {
		if !wasEnabled || strings.TrimSpace(s.prefs.TitleTranslateEnabledAt) == "" {
			s.prefs.TitleTranslateEnabledAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
	} else {
		s.prefs.TitleTranslateEnabledAt = ""
	}
	out := s.prefs

	if err := s.saveLocked(); err != nil {
		return out, err
	}
	return out, nil
}

// AIAssistPrefs returns the current gateway AI Assist preferences snapshot.
func (p *Proxy) AIAssistPrefs() AIAssistPrefs {
	if p == nil {
		return defaultAIAssistPrefs()
	}
	return p.aiAssistPrefs.Get()
}

func (p *Proxy) aiAssistPrefsWithSecret() (AIAssistPrefs, string) {
	if p == nil {
		return defaultAIAssistPrefs(), defaultEnvAIAssistAPIKey()
	}
	return p.aiAssistPrefs.GetWithSecret()
}

func (p *Proxy) buildAIAssistStatus(r *http.Request) AIAssistStatusResponse {
	prefs, apiKey := p.aiAssistPrefsWithSecret()
	model := p.ResolveAIAssistModel(r.Context())
	var resolvedLang, resolvedLangName string
	if strings.TrimSpace(prefs.TitleTranslateLang) != "" {
		resolvedLang, resolvedLangName = normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)
	} else {
		resolvedLang, resolvedLangName = normalizeTitleTargetLang(resolveRequestNativeLocale(r), "")
	}
	_, _, _, _, _, customActive := p.activeCustomAIAssistConfig()
	return AIAssistStatusResponse{
		Prefs:                  prefs,
		ModelID:                model.ID,
		ModelName:              model.Name,
		ResolvedLang:           resolvedLang,
		ResolvedLangName:       resolvedLangName,
		Available:              p.IsAIAssistAvailable(),
		RehydrateHookInstalled: IsPostCompactRehydrateHookInstalled(),
		HasCustomAPIKey:        strings.TrimSpace(apiKey) != "",
		MaskedAPIKey:           maskSecretAPIKey(apiKey),
		UsingCustomEngine:      customActive,
		Providers:              buildAIAssistProviderSpecs(),
	}
}

// HandleAIAssistPrefs serves GET/POST /gateway/ai-assist/prefs.
func (p *Proxy) HandleAIAssistPrefs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, p.buildAIAssistStatus(r))
	case http.MethodPost, http.MethodPatch, http.MethodPut:
		var patch AIAssistPrefsPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		prev, prevKey := p.aiAssistPrefsWithSecret()
		updated, err := p.aiAssistPrefs.Update(patch)
		if err != nil {
			writeJSONError(w, "failed to save preferences: "+err.Error(), http.StatusInternalServerError)
			return
		}
		_, updatedKey := p.aiAssistPrefsWithSecret()

		if !prev.TitleTranslateEnabled && updated.TitleTranslateEnabled {
			p.onTitleTranslateEnabled()
		} else if prev.TitleTranslateEnabled && !updated.TitleTranslateEnabled {
			p.onTitleTranslateDisabled()
		}
		// If next-prompt suggestions were disabled, immediately clear cached suggestions and notify active streams.
		if prev.NextPromptEnabled && !updated.NextPromptEnabled {
			p.clearAllNextPromptCache()
		}
		// Sync ~/.gemini/config/hooks.json whenever PostCompactRehydrateEnabled is explicitly updated.
		if patch.PostCompactRehydrateEnabled != nil {
			if hErr := SyncPostCompactRehydrateHook(updated.PostCompactRehydrateEnabled); hErr != nil {
				slog.Warn("[AIAssist] Failed to sync post-compact rehydration hook", "enabled", updated.PostCompactRehydrateEnabled, "err", hErr)
				if updated.PostCompactRehydrateEnabled {
					f := false
					_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{PostCompactRehydrateEnabled: &f})
					writeJSONError(w, "failed to configure hooks.json: "+hErr.Error(), http.StatusInternalServerError)
					return
				}
			}
		}

		engineChanged := prev.EngineMode != updated.EngineMode ||
			prev.CustomBaseURL != updated.CustomBaseURL ||
			prev.CustomModel != updated.CustomModel ||
			prevKey != updatedKey

		// If live step-plan / focus translation switches, target language, or custom engine changed, immediately wake active streams.
		if prev.TitleTranslateLang != updated.TitleTranslateLang || engineChanged {
			p.clearTitleTranslateBackoff()
		}
		if prev.StepPlanTranslateEnabled != updated.StepPlanTranslateEnabled ||
			prev.FocusTranslateEnabled != updated.FocusTranslateEnabled ||
			prev.TitleTranslateLang != updated.TitleTranslateLang ||
			engineChanged {
			p.liveTextTranslator.BumpPrefsVersion()
			p.notifyAllStreamTouch()
		}

		status := p.buildAIAssistStatus(r)
		if patch.TestConnection != nil && *patch.TestConnection {
			tCtx, cancel := context.WithTimeout(r.Context(), 16*time.Second)
			start := time.Now()
			reply, usedModel, testErr := p.TestAIAssistConnection(tCtx)
			elapsedMs := time.Since(start).Milliseconds()
			cancel()
			ok := testErr == nil
			status.TestOK = &ok
			status.TestLatencyMs = elapsedMs
			if testErr != nil {
				status.TestMessage = testErr.Error()
			} else {
				preview := strings.TrimSpace(reply)
				if len([]rune(preview)) > 48 {
					preview = string([]rune(preview)[:48]) + "..."
				}
				status.TestMessage = usedModel.Name + " · " + preview
			}
		}

		writeJSONOK(w, status)
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func writeJSONOK(w http.ResponseWriter, payload interface{}) {
	data, err := json.Marshal(payload)
	if err != nil {
		writeJSONError(w, "marshal error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
