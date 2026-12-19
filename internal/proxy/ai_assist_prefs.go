package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

const (
	AIAssistEngineInherit   = "inherit"
	AIAssistEngineBuiltin   = "builtin"
	AIAssistEngineGemini    = "gemini"
	AIAssistEngineOpenAI    = "openai"
	AIAssistEngineAnthropic = "anthropic"

	// CurrentAIAssistEngineSchemaVersion marks the v2 engine topology where:
	//   - EngineMode / CustomBaseURL / CustomModel = primary AI Assist engine (Next-Prompt & general assist)
	//   - TranslateEngineMode / TranslateCustom*   = optional Smart Translation override ("" = follow primary)
	CurrentAIAssistEngineSchemaVersion = 2

	assistCapabilities    = "X-MGY-AI-Assist-Capabilities"
	translationCapability = "translation-providers-v1"
)

// AIAssistPrefs holds gateway-persisted, cross-device AI Assist preferences.
// All capabilities default to opt-in (false) so no extra model calls are issued unexpectedly.
// Note: API keys are intentionally omitted from AIAssistPrefs JSON responses so secrets
// are never echoed back in cleartext; clients inspect HasCustomAPIKey / MaskedAPIKey / SavedKeySlots instead.
type AIAssistPrefs struct {
	TitleTranslateEnabled        bool     `json:"titleTranslateEnabled"`
	TitleTranslateEnabledAt      string   `json:"titleTranslateEnabledAt,omitempty"` // RFC3339 timestamp; only conversations created after enabling are auto-translated
	TitleTranslateLang           string   `json:"titleTranslateLang,omitempty"`      // BCP-47 tag (e.g. "zh-Hans", "ja", "pt-BR"), empty = auto
	TitleTranslateLangName       string   `json:"titleTranslateLangName,omitempty"`  // English display name (e.g. "Simplified Chinese", "Portuguese")
	ChapterTitleTranslateEnabled bool     `json:"chapterTitleTranslateEnabled"`
	StepPlanTranslateEnabled     bool     `json:"stepPlanTranslateEnabled"`
	FocusTranslateEnabled        bool     `json:"focusTranslateEnabled"`
	StepDetailTranslateEnabled   bool     `json:"stepDetailTranslateEnabled"`
	SwarmTranslateEnabled        bool     `json:"swarmTranslateEnabled"`
	VoiceSummaryTranslateEnabled bool     `json:"voiceSummaryTranslateEnabled"`
	NextPromptEnabled            bool     `json:"nextPromptEnabled"`
	PostCompactRehydrateEnabled  bool     `json:"postCompactRehydrateEnabled"`
	PostCompactRehydrateScope    string   `json:"postCompactRehydrateScope,omitempty"` // ""/"all", "include", "exclude"
	PostCompactRehydratePaths    []string `json:"postCompactRehydratePaths,omitempty"` // normalized absolute workspace root paths

	// Primary AI Assist engine (drives Next-Prompt suggestions and general AI Assist; Smart Translation follows this by default).
	EngineMode    string `json:"engineMode,omitempty"`    // ""/"openai" (default custom API), "gemini", "anthropic", or explicit "builtin"
	CustomBaseURL string `json:"customBaseUrl,omitempty"` // Optional custom endpoint URL
	CustomModel   string `json:"customModel,omitempty"`   // Optional custom model ID

	// Smart Translation engine (defaults to "" = inherit/follow the primary AI Assist engine).
	TranslateEngineMode    string `json:"translateEngineMode,omitempty"`    // "" (follow primary AI Assist engine), "builtin", "gemini", "openai", "anthropic"
	TranslateCustomBaseURL string `json:"translateCustomBaseUrl,omitempty"` // Optional custom endpoint URL for Smart Translation
	TranslateCustomModel   string `json:"translateCustomModel,omitempty"`   // Optional custom model ID for Smart Translation

	// Voice Dictation (STT) engine (defaults to "" / "builtin" = Antigravity native StreamAudioTranscription).
	DictationEngineMode       string `json:"dictationEngineMode,omitempty"`       // ""/"builtin" or "openai_stt"
	DictationBaseURL          string `json:"dictationBaseUrl,omitempty"`          // Optional OpenAI-compatible /v1 or /v1/audio/transcriptions URL
	DictationModel            string `json:"dictationModel,omitempty"`            // Optional STT model ID (e.g. FunAudioLLM/SenseVoiceSmall, whisper-1)
	DictationLanguage         string `json:"dictationLanguage,omitempty"`         // Optional ISO-639-1 language code (e.g. zh, en, ja); empty = auto
	DictationPrompt           string `json:"dictationPrompt,omitempty"`           // Optional hotwords / context prompt injected into STT & refine
	DictationRefineEnabled    bool   `json:"dictationRefineEnabled,omitempty"`    // Optional fast LLM spoken-text polish (filler removal, punctuation, hotword fix)
	DictationRefineEngineMode    string `json:"dictationRefineEngineMode,omitempty"`    // ""/"inherit" (follow primary AI Assist) or "custom" (dedicated OpenAI-compatible endpoint)
	DictationRefineBaseURL       string `json:"dictationRefineBaseUrl,omitempty"`       // Optional dedicated refine endpoint URL (e.g. https://api.deepseek.com/v1)
	DictationRefineModel         string `json:"dictationRefineModel,omitempty"`         // Optional dedicated refine model ID (e.g. deepseek-chat)
	DictationTrailingPunctuation bool   `json:"dictationTrailingPunctuation,omitempty"` // Whether to keep trailing sentence punctuation at the end of voice dictation (default false = strip trailing punctuation)

	// Deprecated v1 fields kept empty after v2 migration for wire compatibility with older clients.
	NextPromptEngineMode    string `json:"nextPromptEngineMode,omitempty"`
	NextPromptCustomBaseURL string `json:"nextPromptCustomBaseUrl,omitempty"`
	NextPromptCustomModel   string `json:"nextPromptCustomModel,omitempty"`
}

// AIAssistPrefsPatch supports partial updates from mobile/web settings clients.
type AIAssistPrefsPatch struct {
	TitleTranslateEnabled        *bool     `json:"titleTranslateEnabled,omitempty"`
	TitleTranslateLang           *string   `json:"titleTranslateLang,omitempty"`
	TitleTranslateLangName       *string   `json:"titleTranslateLangName,omitempty"`
	ChapterTitleTranslateEnabled *bool     `json:"chapterTitleTranslateEnabled,omitempty"`
	StepPlanTranslateEnabled     *bool     `json:"stepPlanTranslateEnabled,omitempty"`
	FocusTranslateEnabled        *bool     `json:"focusTranslateEnabled,omitempty"`
	StepDetailTranslateEnabled   *bool     `json:"stepDetailTranslateEnabled,omitempty"`
	SwarmTranslateEnabled        *bool     `json:"swarmTranslateEnabled,omitempty"`
	VoiceSummaryTranslateEnabled *bool     `json:"voiceSummaryTranslateEnabled,omitempty"`
	NextPromptEnabled            *bool     `json:"nextPromptEnabled,omitempty"`
	PostCompactRehydrateEnabled  *bool     `json:"postCompactRehydrateEnabled,omitempty"`
	PostCompactRehydrateScope    *string   `json:"postCompactRehydrateScope,omitempty"`
	PostCompactRehydratePaths    *[]string `json:"postCompactRehydratePaths,omitempty"`

	EngineMode     *string `json:"engineMode,omitempty"`
	CustomBaseURL  *string `json:"customBaseUrl,omitempty"`
	CustomModel    *string `json:"customModel,omitempty"`
	CustomAPIKey   *string `json:"customApiKey,omitempty"` // "" clears key for target (provider, origin) slot; non-empty saves to slot; nil preserves slot
	TestConnection *bool   `json:"testConnection,omitempty"`
	TestTarget     *string `json:"testTarget,omitempty"` // ""/"assist"/"next_prompt" (primary AI Assist engine) or "translate" (Smart Translation engine)

	TranslateEngineMode    *string `json:"translateEngineMode,omitempty"`
	TranslateCustomBaseURL *string `json:"translateCustomBaseUrl,omitempty"`
	TranslateCustomModel   *string `json:"translateCustomModel,omitempty"`
	TranslateCustomAPIKey  *string `json:"translateCustomApiKey,omitempty"`

	DictationEngineMode       *string `json:"dictationEngineMode,omitempty"`
	DictationBaseURL          *string `json:"dictationBaseUrl,omitempty"`
	DictationModel            *string `json:"dictationModel,omitempty"`
	DictationLanguage         *string `json:"dictationLanguage,omitempty"`
	DictationPrompt           *string `json:"dictationPrompt,omitempty"`
	DictationAPIKey           *string `json:"dictationApiKey,omitempty"` // "" clears key for STT origin slot; non-empty saves; nil preserves
	DictationRefineEnabled    *bool   `json:"dictationRefineEnabled,omitempty"`
	DictationRefineEngineMode *string `json:"dictationRefineEngineMode,omitempty"`
	DictationRefineBaseURL       *string `json:"dictationRefineBaseUrl,omitempty"`
	DictationRefineModel         *string `json:"dictationRefineModel,omitempty"`
	DictationRefineAPIKey        *string `json:"dictationRefineApiKey,omitempty"` // "" clears key for refine origin slot; non-empty saves; nil preserves
	DictationTrailingPunctuation *bool   `json:"dictationTrailingPunctuation,omitempty"`

	// Deprecated v1 fields tolerated on load/migration so legacy configs and older clients never fail decoding.
	NextPromptEngineMode    *string `json:"nextPromptEngineMode,omitempty"`
	NextPromptCustomBaseURL *string `json:"nextPromptCustomBaseUrl,omitempty"`
	NextPromptCustomModel   *string `json:"nextPromptCustomModel,omitempty"`
	NextPromptCustomAPIKey  *string `json:"nextPromptCustomApiKey,omitempty"`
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
	TranslationOnly    *bool                    `json:"translationOnly,omitempty"`
	UsesModel          *bool                    `json:"usesModel,omitempty"`
	UsesBaseURL        *bool                    `json:"usesBaseUrl,omitempty"`
	AcceptsAPIKey      *bool                    `json:"acceptsApiKey,omitempty"`
	Notice             string                   `json:"notice,omitempty"`
}

// AIAssistEngineProfile stores persisted non-secret endpoint & model configuration
// for a provider or (provider, origin) slot so switching engines never overwrites
// previously configured records.
type AIAssistEngineProfile struct {
	BaseURL string `json:"baseUrl,omitempty"`
	Model   string `json:"model,omitempty"`
}

// AIAssistStatusResponse is returned by GET and POST /gateway/ai-assist/prefs.
type AIAssistStatusResponse struct {
	EngineSchemaVersion    int           `json:"engineSchemaVersion"`
	Prefs                  AIAssistPrefs `json:"prefs"`
	ModelID                string        `json:"modelId"`
	ModelName              string        `json:"modelName"`
	ResolvedLang           string        `json:"resolvedLang"`
	ResolvedLangName       string        `json:"resolvedLangName"`
	Available              bool          `json:"available"`
	RehydrateHookInstalled bool          `json:"rehydrateHookInstalled"`

	HasCustomAPIKey            bool                             `json:"hasCustomApiKey"`
	MaskedAPIKey               string                           `json:"maskedApiKey,omitempty"`
	SavedKeySlots              map[string]string                `json:"savedKeySlots,omitempty"`              // "<mode>|<scheme>://<host>" -> masked preview
	ProviderProfiles           map[string]AIAssistEngineProfile `json:"providerProfiles,omitempty"`           // "<mode>" -> last saved primary AI Assist profile
	TranslateProviderProfiles  map[string]AIAssistEngineProfile `json:"translateProviderProfiles,omitempty"`  // "<mode>" -> last saved Smart Translation profile
	NextPromptProviderProfiles map[string]AIAssistEngineProfile `json:"nextPromptProviderProfiles,omitempty"` // Legacy alias mirroring ProviderProfiles
	SlotProfiles               map[string]AIAssistEngineProfile `json:"slotProfiles,omitempty"`               // "<mode>|<scheme>://<host>" -> last saved host profile
	UsingCustomEngine          bool                             `json:"usingCustomEngine"`
	Providers                  []AIAssistProviderSpec           `json:"providers,omitempty"`

	TranslateModelID           string `json:"translateModelId,omitempty"`
	TranslateModelName         string `json:"translateModelName,omitempty"`
	TranslateAvailable         bool   `json:"translateAvailable"`
	TranslateHasCustomAPIKey   bool   `json:"translateHasCustomApiKey"`
	TranslateMaskedAPIKey      string `json:"translateMaskedApiKey,omitempty"`
	TranslateUsingCustomEngine bool   `json:"translateUsingCustomEngine"`

	// Legacy fields mirrored from primary AI Assist engine so older clients keep working seamlessly.
	NextPromptModelID           string `json:"nextPromptModelId,omitempty"`
	NextPromptModelName         string `json:"nextPromptModelName,omitempty"`
	NextPromptAvailable         bool   `json:"nextPromptAvailable"`
	NextPromptHasCustomAPIKey   bool   `json:"nextPromptHasCustomApiKey"`
	NextPromptMaskedAPIKey      string `json:"nextPromptMaskedApiKey,omitempty"`
	NextPromptUsingCustomEngine bool   `json:"nextPromptUsingCustomEngine"`

	DictationUsingCustomEngine     bool                     `json:"dictationUsingCustomEngine"`
	DictationAvailable             bool                     `json:"dictationAvailable"`
	DictationHasCustomAPIKey       bool                     `json:"dictationHasCustomApiKey"`
	DictationMaskedAPIKey          string                   `json:"dictationMaskedApiKey,omitempty"`
	DictationDisplayName           string                   `json:"dictationDisplayName,omitempty"`
	DictationPresets               []AIAssistEndpointPreset `json:"dictationPresets,omitempty"`
	DictationRefineAvailable       bool                     `json:"dictationRefineAvailable"`
	DictationRefineHasCustomAPIKey bool                     `json:"dictationRefineHasCustomApiKey"`
	DictationRefineMaskedAPIKey    string                   `json:"dictationRefineMaskedApiKey,omitempty"`
	DictationRefineDisplayName     string                   `json:"dictationRefineDisplayName,omitempty"`
	DictationRefinePresets         []AIAssistEndpointPreset `json:"dictationRefinePresets,omitempty"`

	TestOK        *bool  `json:"testOk,omitempty"`
	TestMessage   string `json:"testMessage,omitempty"`
	TestLatencyMs int64  `json:"testLatencyMs,omitempty"`
}

type aiAssistPrefsDisk struct {
	EngineSchemaVersion int `json:"engineSchemaVersion,omitempty"`
	AIAssistPrefs
	CustomAPIKeys             map[string]string                `json:"customApiKeys,omitempty"`
	ProviderProfiles          map[string]AIAssistEngineProfile `json:"providerProfiles,omitempty"`
	TranslateProviderProfiles map[string]AIAssistEngineProfile `json:"translateProviderProfiles,omitempty"`
	MachineProfiles           map[string]AIAssistEngineProfile `json:"machineProfiles,omitempty"`
	SlotProfiles              map[string]AIAssistEngineProfile `json:"slotProfiles,omitempty"`
	EnvKeySuppressed          bool                             `json:"envKeySuppressed,omitempty"`
}

type aiAssistPrefsStore struct {
	mu                        sync.RWMutex
	loaded                    bool
	loadErr                   error
	path                      string
	engineSchemaVersion       int
	prefs                     AIAssistPrefs
	customAPIKeys             map[string]string
	providerProfiles          map[string]AIAssistEngineProfile
	translateProviderProfiles map[string]AIAssistEngineProfile
	machineProfiles           map[string]AIAssistEngineProfile
	slotProfiles              map[string]AIAssistEngineProfile
	envKeySuppressed          bool
	translateVersion          atomic.Uint64
}

type aiAssistProfileMaps struct {
	provider          map[string]AIAssistEngineProfile
	translateProvider map[string]AIAssistEngineProfile
	machine           map[string]AIAssistEngineProfile
	slot              map[string]AIAssistEngineProfile
}

const maxSavedAIAssistSlotProfiles = 32

func isCustomAIAssistMode(mode string) bool {
	switch mode {
	case AIAssistEngineOpenAI, AIAssistEngineGemini, AIAssistEngineAnthropic:
		return true
	default:
		return false
	}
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
	case AIAssistEngineBuiltin:
		return AIAssistEngineBuiltin
	case AIAssistEngineGemini, "google":
		return AIAssistEngineGemini
	case AIAssistEngineOpenAI, "openai-compatible", "compatible":
		return AIAssistEngineOpenAI
	case AIAssistEngineAnthropic, "claude":
		return AIAssistEngineAnthropic
	default:
		// Never default to Antigravity built-in unless explicitly selected by the user.
		return AIAssistEngineOpenAI
	}
}

func normalizeTranslateEngineMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", AIAssistEngineInherit, "same", "follow":
		return ""
	case AIAssistEngineBuiltin:
		return AIAssistEngineBuiltin
	case AIAssistEngineGemini, "google":
		return AIAssistEngineGemini
	case AIAssistEngineOpenAI, "openai-compatible", "compatible":
		return AIAssistEngineOpenAI
	case AIAssistEngineAnthropic, "claude":
		return AIAssistEngineAnthropic
	case engineBing:
		return engineBing
	case engineGoogle:
		return engineGoogle
	case engineDeepL:
		return engineDeepL
	case engineDeepLX:
		return engineDeepLX
	case engineLibre:
		return engineLibre
	default:
		return ""
	}
}

// normalizeNextPromptEngineMode is kept as an alias for v1 -> v2 migration parsing.
func normalizeNextPromptEngineMode(raw string) string {
	return normalizeTranslateEngineMode(raw)
}

func defaultBaseURLForAIAssistMode(mode string) string {
	switch normalizeAIAssistEngineMode(mode) {
	case AIAssistEngineGemini:
		return "https://generativelanguage.googleapis.com"
	case AIAssistEngineOpenAI:
		return "https://api.openai.com/v1"
	case AIAssistEngineAnthropic:
		return "https://api.anthropic.com"
	default:
		return ""
	}
}

// normalizeAIAssistOriginKey binds every persisted API key strictly to (engineMode, scheme://host[:port])
// so changing providers or pointing customBaseUrl at another host can NEVER reuse or exfiltrate a key.
func normalizeAIAssistOriginKey(mode, baseURL string) string {
	var m, raw string
	if strings.EqualFold(strings.TrimSpace(mode), DictationEngineOpenAISTT) {
		m = DictationEngineOpenAISTT
		raw = strings.TrimSpace(baseURL)
		if raw == "" {
			return ""
		}
	} else if strings.EqualFold(strings.TrimSpace(mode), DictationRefineKeySlot) {
		m = DictationRefineKeySlot
		raw = strings.TrimSpace(baseURL)
		if raw == "" {
			return ""
		}
	} else if tr := normalizeTranslateEngineMode(mode); isMachineMode(tr) {
		if isFreeMachine(tr) {
			return ""
		}
		m = tr
		raw = machineBaseURL(tr, baseURL, "")
	} else {
		m = normalizeAIAssistEngineMode(mode)
		if m == AIAssistEngineBuiltin {
			return ""
		}
		raw = strings.TrimSpace(baseURL)
		if raw == "" {
			raw = defaultBaseURLForAIAssistMode(m)
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	origin := scheme + "://" + host
	if port != "" {
		origin += ":" + port
	}
	return m + "|" + origin
}

func maskSecretAPIKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	n := len(runes)
	if n <= 12 {
		return "••••••••"
	}
	prefixLen := 4
	if strings.HasPrefix(trimmed, "sk-") && n > 14 {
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
	rawEnvMode := strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_ENGINE"))
	mode := ""
	if rawEnvMode != "" {
		mode = normalizeAIAssistEngineMode(rawEnvMode)
	}
	envSTTBase, envSTTModel, envSTTLang, _ := defaultEnvSTTConfig()
	dictMode := ""
	if envSTTBase != "" {
		dictMode = DictationEngineOpenAISTT
	}
	return AIAssistPrefs{
		TitleTranslateEnabled:        titleEnabled,
		TitleTranslateEnabledAt:      enabledAt,
		ChapterTitleTranslateEnabled: envBoolDefaultFalse("MGY_AI_CHAPTER_TITLE_TRANSLATE"),
		StepPlanTranslateEnabled:     envBoolDefaultFalse("MGY_AI_STEP_PLAN_TRANSLATE"),
		FocusTranslateEnabled:        envBoolDefaultFalse("MGY_AI_FOCUS_TRANSLATE"),
		StepDetailTranslateEnabled:   envBoolDefaultFalse("MGY_AI_STEP_DETAIL_TRANSLATE"),
		SwarmTranslateEnabled:        envBoolDefaultFalse("MGY_AI_SWARM_TRANSLATE"),
		VoiceSummaryTranslateEnabled: envBoolDefaultFalse("MGY_AI_VOICE_SUMMARY_TRANSLATE"),
		NextPromptEnabled:            envBoolDefaultFalse("MGY_AI_NEXT_PROMPT"),
		PostCompactRehydrateEnabled:  envBoolDefaultFalse("MGY_POST_COMPACT_REHYDRATE"),
		EngineMode:                   mode,
		CustomBaseURL:                strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_BASE_URL")),
		CustomModel:                  strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_MODEL")),
		DictationEngineMode:          dictMode,
		DictationBaseURL:             envSTTBase,
		DictationModel:               envSTTModel,
		DictationLanguage:            envSTTLang,
	}
}

func defaultEnvAIAssistAPIKey() string {
	if v := strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_API_KEY")); v != "" {
		return v
	}
	return ""
}

func aiAssistPrefsFilePath() string {
	if override := strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_PREFS_PATH")); override != "" {
		return override
	}
	return filepath.Join(config.GetDataDir(), "ai_assist_prefs.json")
}

func cloneAIAssistPrefs(p AIAssistPrefs) AIAssistPrefs {
	if len(p.PostCompactRehydratePaths) > 0 {
		cp := make([]string, len(p.PostCompactRehydratePaths))
		copy(cp, p.PostCompactRehydratePaths)
		p.PostCompactRehydratePaths = cp
	}
	return p
}

func sanitizeAIAssistEngineProfile(raw AIAssistEngineProfile) (AIAssistEngineProfile, bool) {
	u := strings.TrimSpace(raw.BaseURL)
	if len(u) > 512 {
		u = ""
	}
	m := strings.TrimSpace(raw.Model)
	if len(m) > 128 {
		m = ""
	}
	if u == "" && m == "" {
		return AIAssistEngineProfile{}, false
	}
	return AIAssistEngineProfile{BaseURL: u, Model: m}, true
}

func cloneProfileMap(src map[string]AIAssistEngineProfile) map[string]AIAssistEngineProfile {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]AIAssistEngineProfile, len(src))
	for k, v := range src {
		if clean, ok := sanitizeAIAssistEngineProfile(v); ok && strings.TrimSpace(k) != "" {
			out[k] = clean
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func setProfileEntry(dst map[string]AIAssistEngineProfile, key, baseURL, model string) {
	if dst == nil || strings.TrimSpace(key) == "" {
		return
	}
	if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: baseURL, Model: model}); ok {
		dst[key] = clean
	} else {
		delete(dst, key)
	}
}

func (s *aiAssistPrefsStore) pruneSlotProfilesLocked() {
	if len(s.slotProfiles) <= maxSavedAIAssistSlotProfiles {
		return
	}
	protected := make(map[string]struct{}, 8)
	if m := normalizeAIAssistEngineMode(s.prefs.EngineMode); isCustomAIAssistMode(m) {
		if slot := normalizeAIAssistOriginKey(m, s.prefs.CustomBaseURL); slot != "" {
			protected[slot] = struct{}{}
		}
	}
	if trM := normalizeTranslateEngineMode(s.prefs.TranslateEngineMode); hasTranslateProfile(trM) {
		if slot := normalizeAIAssistOriginKey(trM, s.prefs.TranslateCustomBaseURL); slot != "" {
			protected[slot] = struct{}{}
		}
	}
	for mode, prof := range s.providerProfiles {
		if slot := normalizeAIAssistOriginKey(mode, prof.BaseURL); slot != "" {
			protected[slot] = struct{}{}
		}
	}
	for mode, prof := range s.translateProviderProfiles {
		if slot := normalizeAIAssistOriginKey(mode, prof.BaseURL); slot != "" {
			protected[slot] = struct{}{}
		}
	}
	for mode, prof := range s.machineProfiles {
		if slot := normalizeAIAssistOriginKey(mode, prof.BaseURL); slot != "" {
			protected[slot] = struct{}{}
		}
	}
	var keyless []string
	var keyed []string
	for slot := range s.slotProfiles {
		if _, keep := protected[slot]; keep {
			continue
		}
		if strings.TrimSpace(s.customAPIKeys[slot]) != "" {
			keyed = append(keyed, slot)
		} else {
			keyless = append(keyless, slot)
		}
	}
	sort.Strings(keyless)
	sort.Strings(keyed)
	for _, slot := range keyless {
		if len(s.slotProfiles) <= maxSavedAIAssistSlotProfiles {
			return
		}
		delete(s.slotProfiles, slot)
	}
	for _, slot := range keyed {
		if len(s.slotProfiles) <= maxSavedAIAssistSlotProfiles {
			break
		}
		delete(s.slotProfiles, slot)
		delete(s.customAPIKeys, slot)
	}
	if len(s.customAPIKeys) > maxSavedAIAssistSlotProfiles {
		var staleKeys []string
		for slot := range s.customAPIKeys {
			if _, keep := protected[slot]; keep {
				continue
			}
			if _, hasProf := s.slotProfiles[slot]; hasProf {
				continue
			}
			staleKeys = append(staleKeys, slot)
		}
		sort.Strings(staleKeys)
		for _, slot := range staleKeys {
			if len(s.customAPIKeys) <= maxSavedAIAssistSlotProfiles {
				break
			}
			delete(s.customAPIKeys, slot)
		}
	}
}

func (s *aiAssistPrefsStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	s.pruneSlotProfilesLocked()
	var keysCopy map[string]string
	if len(s.customAPIKeys) > 0 {
		keysCopy = make(map[string]string, len(s.customAPIKeys))
		for k, v := range s.customAPIKeys {
			if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
				keysCopy[k] = v
			}
		}
	}
	diskPayload := aiAssistPrefsDisk{
		EngineSchemaVersion:       CurrentAIAssistEngineSchemaVersion,
		AIAssistPrefs:             s.prefs,
		CustomAPIKeys:             keysCopy,
		ProviderProfiles:          cloneProfileMap(s.providerProfiles),
		TranslateProviderProfiles: cloneProfileMap(s.translateProviderProfiles),
		MachineProfiles:           cloneProfileMap(s.machineProfiles),
		SlotProfiles:              cloneProfileMap(s.slotProfiles),
		EnvKeySuppressed:          s.envKeySuppressed,
	}
	data, err := json.MarshalIndent(diskPayload, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomicSync(s.path, append(data, '\n'), 0o600)
}

func (s *aiAssistPrefsStore) ensureLoadedLocked() {
	wantPath := aiAssistPrefsFilePath()
	if s.loaded && s.path == wantPath && s.loadErr == nil {
		return
	}
	s.loaded = false
	s.loadErr = nil
	s.path = wantPath
	s.engineSchemaVersion = CurrentAIAssistEngineSchemaVersion
	s.prefs = defaultAIAssistPrefs()
	s.customAPIKeys = make(map[string]string)
	s.providerProfiles = make(map[string]AIAssistEngineProfile)
	s.translateProviderProfiles = make(map[string]AIAssistEngineProfile)
	s.machineProfiles = make(map[string]AIAssistEngineProfile)
	s.slotProfiles = make(map[string]AIAssistEngineProfile)
	s.envKeySuppressed = false
	if envKey := defaultEnvAIAssistAPIKey(); envKey != "" {
		if slot := normalizeAIAssistOriginKey(s.prefs.EngineMode, s.prefs.CustomBaseURL); slot != "" {
			s.customAPIKeys[slot] = envKey
		}
	}

	data, err := os.ReadFile(wantPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.loaded = true
			return
		}
		slog.Warn("[AIAssist] Failed to read ai_assist_prefs.json; keeping defaults in memory and blocking writes until resolved", "path", wantPath, "err", err)
		s.loadErr = fmt.Errorf("failed to read ai_assist_prefs.json: %w", err)
		return
	}
	var disk struct {
		EngineSchemaVersion int `json:"engineSchemaVersion,omitempty"`
		AIAssistPrefsPatch
		TitleTranslateEnabledAt    string                           `json:"titleTranslateEnabledAt,omitempty"`
		CustomAPIKeys              map[string]string                `json:"customApiKeys,omitempty"`
		ProviderProfiles           map[string]AIAssistEngineProfile `json:"providerProfiles,omitempty"`
		TranslateProviderProfiles  map[string]AIAssistEngineProfile `json:"translateProviderProfiles,omitempty"`
		MachineProfiles            map[string]AIAssistEngineProfile `json:"machineProfiles,omitempty"`
		NextPromptProviderProfiles map[string]AIAssistEngineProfile `json:"nextPromptProviderProfiles,omitempty"`
		SlotProfiles               map[string]AIAssistEngineProfile `json:"slotProfiles,omitempty"`
		EnvKeySuppressed           bool                             `json:"envKeySuppressed,omitempty"`
	}
	if err := json.Unmarshal(data, &disk); err != nil {
		slog.Warn("[AIAssist] Failed to parse ai_assist_prefs.json; keeping defaults in memory and blocking writes until resolved", "path", wantPath, "err", err)
		s.loadErr = fmt.Errorf("failed to parse ai_assist_prefs.json: %w", err)
		return
	}
	s.loaded = true
	s.loadErr = nil
	s.envKeySuppressed = disk.EnvKeySuppressed
	if s.envKeySuppressed {
		s.customAPIKeys = make(map[string]string)
	}
	if len(disk.CustomAPIKeys) > 0 {
		for k, v := range disk.CustomAPIKeys {
			if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
				s.customAPIKeys[k] = strings.TrimSpace(v)
			}
		}
	}
	for rawMode, prof := range disk.ProviderProfiles {
		mode := normalizeAIAssistEngineMode(rawMode)
		if isCustomAIAssistMode(mode) {
			if clean, ok := sanitizeAIAssistEngineProfile(prof); ok {
				s.providerProfiles[mode] = clean
			}
		}
	}
	for rawMode, prof := range disk.TranslateProviderProfiles {
		mode := normalizeTranslateEngineMode(rawMode)
		if isCustomAIAssistMode(mode) {
			if clean, ok := sanitizeAIAssistEngineProfile(prof); ok {
				s.translateProviderProfiles[mode] = clean
			}
		}
	}
	for rawMode, prof := range disk.MachineProfiles {
		mode := normalizeTranslateEngineMode(rawMode)
		if isMachineMode(mode) && !isFreeMachine(mode) {
			if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: prof.BaseURL}); ok {
				s.machineProfiles[mode] = clean
			}
		}
	}
	legacyNPProfiles := make(map[string]AIAssistEngineProfile)
	for rawMode, prof := range disk.NextPromptProviderProfiles {
		mode := normalizeNextPromptEngineMode(rawMode)
		if isCustomAIAssistMode(mode) {
			if clean, ok := sanitizeAIAssistEngineProfile(prof); ok {
				legacyNPProfiles[mode] = clean
			}
		}
	}
	for rawSlot, prof := range disk.SlotProfiles {
		slot := strings.TrimSpace(rawSlot)
		if slot == "" || !strings.Contains(slot, "|") {
			continue
		}
		if clean, ok := sanitizeAIAssistEngineProfile(prof); ok {
			s.slotProfiles[slot] = clean
		}
	}
	// If the disk file explicitly saved settings, override env engineMode when disk stored builtin/empty.
	if disk.EnvKeySuppressed && disk.EngineMode == nil {
		s.prefs.EngineMode = ""
	}
	// Apply persisted top-level fields without mutating disk profile maps during load, then migrate
	// v1 engine topology (translation primary + nextPrompt override) -> v2 (AI Assist primary + translate override).
	applyAIAssistPrefsPatch(&s.prefs, s.customAPIKeys, nil, &s.envKeySuppressed, disk.AIAssistPrefsPatch)

	needsMigrationSave := false
	if disk.EngineSchemaVersion < CurrentAIAssistEngineSchemaVersion {
		legacyNPMode := ""
		if disk.NextPromptEngineMode != nil {
			legacyNPMode = normalizeNextPromptEngineMode(*disk.NextPromptEngineMode)
			if isMachineMode(legacyNPMode) {
				legacyNPMode = ""
			}
		}
		legacyNPURL := ""
		if disk.NextPromptCustomBaseURL != nil {
			legacyNPURL = strings.TrimSpace(*disk.NextPromptCustomBaseURL)
		}
		legacyNPModel := ""
		if disk.NextPromptCustomModel != nil {
			legacyNPModel = strings.TrimSpace(*disk.NextPromptCustomModel)
		}

		if legacyNPMode != "" && normalizeTranslateEngineMode(s.prefs.TranslateEngineMode) == "" {
			// v1 user configured a dedicated Next-Prompt engine B alongside a Translation engine A:
			// preserve both engines seamlessly by moving A -> translate override and promoting B -> primary AI Assist.
			oldPrimaryMode := normalizeAIAssistEngineMode(s.prefs.EngineMode)
			oldPrimaryURL := s.prefs.CustomBaseURL
			oldPrimaryModel := s.prefs.CustomModel

			s.prefs.TranslateEngineMode = oldPrimaryMode
			if oldPrimaryMode == AIAssistEngineBuiltin {
				s.prefs.TranslateCustomBaseURL = ""
				s.prefs.TranslateCustomModel = ""
			} else {
				s.prefs.TranslateCustomBaseURL = oldPrimaryURL
				s.prefs.TranslateCustomModel = oldPrimaryModel
			}

			s.prefs.EngineMode = legacyNPMode
			if legacyNPMode == AIAssistEngineBuiltin {
				s.prefs.CustomBaseURL = ""
				s.prefs.CustomModel = ""
				s.envKeySuppressed = true
			} else {
				s.prefs.CustomBaseURL = legacyNPURL
				s.prefs.CustomModel = legacyNPModel
			}

			for mode, prof := range s.providerProfiles {
				if _, exists := s.translateProviderProfiles[mode]; !exists {
					s.translateProviderProfiles[mode] = prof
				}
			}
			for mode, prof := range legacyNPProfiles {
				s.providerProfiles[mode] = prof
			}
		} else {
			// v1 single-engine user (nextPrompt followed translation): primary stays primary and translation follows primary.
			for mode, prof := range legacyNPProfiles {
				if _, exists := s.providerProfiles[mode]; !exists {
					s.providerProfiles[mode] = prof
				}
			}
		}
		s.prefs.NextPromptEngineMode = ""
		s.prefs.NextPromptCustomBaseURL = ""
		s.prefs.NextPromptCustomModel = ""
		s.engineSchemaVersion = CurrentAIAssistEngineSchemaVersion
		needsMigrationSave = true
	}

	if isCustomAIAssistMode(s.prefs.EngineMode) {
		if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: s.prefs.CustomBaseURL, Model: s.prefs.CustomModel}); ok {
			if _, exists := s.providerProfiles[s.prefs.EngineMode]; !exists {
				s.providerProfiles[s.prefs.EngineMode] = clean
			}
			if slot := normalizeAIAssistOriginKey(s.prefs.EngineMode, clean.BaseURL); slot != "" {
				if _, exists := s.slotProfiles[slot]; !exists {
					s.slotProfiles[slot] = clean
				}
			}
		}
	}
	if trMode := normalizeTranslateEngineMode(s.prefs.TranslateEngineMode); hasTranslateProfile(trMode) {
		if isMachineMode(trMode) {
			s.prefs.TranslateCustomModel = ""
			if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: s.prefs.TranslateCustomBaseURL}); ok {
				if _, exists := s.machineProfiles[trMode]; !exists {
					s.machineProfiles[trMode] = clean
				}
				if slot := normalizeAIAssistOriginKey(trMode, clean.BaseURL); slot != "" {
					if _, exists := s.slotProfiles[slot]; !exists {
						s.slotProfiles[slot] = clean
					}
				}
			}
		} else if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: s.prefs.TranslateCustomBaseURL, Model: s.prefs.TranslateCustomModel}); ok {
			if _, exists := s.translateProviderProfiles[trMode]; !exists {
				s.translateProviderProfiles[trMode] = clean
			}
			if slot := normalizeAIAssistOriginKey(trMode, clean.BaseURL); slot != "" {
				if _, exists := s.slotProfiles[slot]; !exists {
					s.slotProfiles[slot] = clean
				}
			}
		}
	} else if trMode := normalizeTranslateEngineMode(s.prefs.TranslateEngineMode); isFreeMachine(trMode) {
		s.prefs.TranslateCustomBaseURL = ""
		s.prefs.TranslateCustomModel = ""
	}
	if s.prefs.TitleTranslateEnabled {
		if _, ok := parseSummaryTimestamp(disk.TitleTranslateEnabledAt); ok {
			s.prefs.TitleTranslateEnabledAt = strings.TrimSpace(disk.TitleTranslateEnabledAt)
		} else {
			// Backfill a "now" watermark on upgrade so previously existing conversations are never rewritten.
			s.prefs.TitleTranslateEnabledAt = time.Now().UTC().Format(time.RFC3339Nano)
			needsMigrationSave = true
		}
	} else {
		s.prefs.TitleTranslateEnabledAt = ""
	}
	if needsMigrationSave {
		_ = s.saveLocked()
	}
}

func applyAIAssistPrefsPatch(dst *AIAssistPrefs, keys map[string]string, profiles *aiAssistProfileMaps, envSuppressed *bool, patch AIAssistPrefsPatch) {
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
	if patch.ChapterTitleTranslateEnabled != nil {
		dst.ChapterTitleTranslateEnabled = *patch.ChapterTitleTranslateEnabled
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
	if patch.SwarmTranslateEnabled != nil {
		dst.SwarmTranslateEnabled = *patch.SwarmTranslateEnabled
	}
	if patch.VoiceSummaryTranslateEnabled != nil {
		dst.VoiceSummaryTranslateEnabled = *patch.VoiceSummaryTranslateEnabled
	}
	if patch.NextPromptEnabled != nil {
		dst.NextPromptEnabled = *patch.NextPromptEnabled
	}
	if patch.PostCompactRehydrateEnabled != nil {
		dst.PostCompactRehydrateEnabled = *patch.PostCompactRehydrateEnabled
	}
	if patch.PostCompactRehydrateScope != nil {
		dst.PostCompactRehydrateScope = normalizeRehydrateScope(*patch.PostCompactRehydrateScope)
	}
	if patch.PostCompactRehydratePaths != nil {
		dst.PostCompactRehydratePaths = sanitizeRehydrateProjectPaths(*patch.PostCompactRehydratePaths)
	}

	enginePatchTouched := patch.EngineMode != nil || patch.CustomBaseURL != nil || patch.CustomModel != nil || patch.CustomAPIKey != nil
	if enginePatchTouched {
		prevRawMode := strings.TrimSpace(dst.EngineMode)
		prevMode := normalizeAIAssistEngineMode(prevRawMode)
		// Snapshot the previous custom engine configuration before overwriting/switching so it is never lost.
		if profiles != nil && isCustomAIAssistMode(prevMode) && (prevRawMode != "" || strings.TrimSpace(dst.CustomBaseURL) != "" || strings.TrimSpace(dst.CustomModel) != "") {
			if prevClean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.CustomBaseURL, Model: dst.CustomModel}); ok {
				if _, exists := profiles.provider[prevMode]; !exists {
					profiles.provider[prevMode] = prevClean
				}
				if prevSlot := normalizeAIAssistOriginKey(prevMode, prevClean.BaseURL); prevSlot != "" {
					if _, exists := profiles.slot[prevSlot]; !exists {
						profiles.slot[prevSlot] = prevClean
					}
				}
			}
		}

		if patch.EngineMode != nil {
			rawMode := strings.TrimSpace(*patch.EngineMode)
			if rawMode == "" {
				dst.EngineMode = ""
				if envSuppressed != nil {
					*envSuppressed = true
				}
			} else {
				mode := normalizeAIAssistEngineMode(rawMode)
				dst.EngineMode = mode
				if mode == AIAssistEngineBuiltin && envSuppressed != nil {
					*envSuppressed = true
				}
			}
		}

		newMode := normalizeAIAssistEngineMode(dst.EngineMode)
		// When switching to a different custom provider without explicit URL/model in the patch,
		// automatically restore that provider's persisted profile instead of leaking the old provider's URL/model.
		if patch.EngineMode != nil && newMode != prevMode && isCustomAIAssistMode(newMode) {
			var restored AIAssistEngineProfile
			if profiles != nil {
				restored = profiles.provider[newMode]
			}
			if patch.CustomBaseURL == nil {
				dst.CustomBaseURL = restored.BaseURL
			}
			if patch.CustomModel == nil {
				dst.CustomModel = restored.Model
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
		if patch.CustomAPIKey != nil && keys != nil {
			k := strings.TrimSpace(*patch.CustomAPIKey)
			slot := normalizeAIAssistOriginKey(dst.EngineMode, dst.CustomBaseURL)
			if slot != "" {
				if k == "" {
					delete(keys, slot)
					if envSuppressed != nil {
						*envSuppressed = true
					}
				} else if len(k) <= 2048 {
					keys[slot] = k
				}
			}
		}

		// Persist the active custom provider & (provider, origin) slot profile for future round-trip switches.
		if profiles != nil && isCustomAIAssistMode(newMode) && (strings.TrimSpace(dst.EngineMode) != "" || patch.CustomBaseURL != nil || patch.CustomModel != nil || patch.CustomAPIKey != nil) {
			setProfileEntry(profiles.provider, newMode, dst.CustomBaseURL, dst.CustomModel)
			if slot := normalizeAIAssistOriginKey(newMode, dst.CustomBaseURL); slot != "" {
				if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.CustomBaseURL, Model: dst.CustomModel}); ok {
					profiles.slot[slot] = clean
				} else if patch.CustomBaseURL != nil && patch.CustomModel != nil {
					delete(profiles.slot, slot)
				}
			}
		}
	}

	translatePatchTouched := patch.TranslateEngineMode != nil || patch.TranslateCustomBaseURL != nil || patch.TranslateCustomModel != nil || patch.TranslateCustomAPIKey != nil
	if translatePatchTouched {
		prevTrMode := normalizeTranslateEngineMode(dst.TranslateEngineMode)
		prevTrBaseURL := strings.TrimSpace(dst.TranslateCustomBaseURL)
		if profiles != nil && hasTranslateProfile(prevTrMode) {
			if isMachineMode(prevTrMode) {
				if prevClean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.TranslateCustomBaseURL}); ok {
					if _, exists := profiles.machine[prevTrMode]; !exists {
						profiles.machine[prevTrMode] = prevClean
					}
					if prevSlot := normalizeAIAssistOriginKey(prevTrMode, prevClean.BaseURL); prevSlot != "" {
						if _, exists := profiles.slot[prevSlot]; !exists {
							profiles.slot[prevSlot] = prevClean
						}
					}
				}
			} else if prevClean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.TranslateCustomBaseURL, Model: dst.TranslateCustomModel}); ok {
				if _, exists := profiles.translateProvider[prevTrMode]; !exists {
					profiles.translateProvider[prevTrMode] = prevClean
				}
				if prevSlot := normalizeAIAssistOriginKey(prevTrMode, prevClean.BaseURL); prevSlot != "" {
					if _, exists := profiles.slot[prevSlot]; !exists {
						profiles.slot[prevSlot] = prevClean
					}
				}
			}
		}

		if patch.TranslateEngineMode != nil {
			dst.TranslateEngineMode = normalizeTranslateEngineMode(*patch.TranslateEngineMode)
		}

		newTrMode := normalizeTranslateEngineMode(dst.TranslateEngineMode)
		if isFreeMachine(newTrMode) {
			dst.TranslateCustomBaseURL = ""
			dst.TranslateCustomModel = ""
		} else if isMachineMode(newTrMode) {
			if patch.TranslateEngineMode != nil && newTrMode != prevTrMode && patch.TranslateCustomBaseURL == nil {
				if profiles != nil {
					dst.TranslateCustomBaseURL = profiles.machine[newTrMode].BaseURL
				} else {
					dst.TranslateCustomBaseURL = ""
				}
			}
			if patch.TranslateCustomBaseURL != nil {
				u := strings.TrimSpace(*patch.TranslateCustomBaseURL)
				if len(u) <= 512 {
					dst.TranslateCustomBaseURL = u
				}
			}
			dst.TranslateCustomModel = ""
			if newTrMode == engineDeepL && strings.TrimSpace(dst.TranslateCustomBaseURL) == "" {
				if patch.TranslateCustomAPIKey != nil && strings.TrimSpace(*patch.TranslateCustomAPIKey) != "" {
					dst.TranslateCustomBaseURL = machineBaseURL(engineDeepL, "", strings.TrimSpace(*patch.TranslateCustomAPIKey))
				} else if patch.TranslateCustomAPIKey == nil && keys != nil {
					freeSlot := normalizeAIAssistOriginKey(engineDeepL, "https://api-free.deepl.com")
					proSlot := normalizeAIAssistOriginKey(engineDeepL, "https://api.deepl.com")
					if strings.TrimSpace(keys[freeSlot]) != "" && strings.TrimSpace(keys[proSlot]) == "" {
						dst.TranslateCustomBaseURL = "https://api-free.deepl.com"
					}
				}
			}
			if patch.TranslateCustomAPIKey != nil && keys != nil {
				k := strings.TrimSpace(*patch.TranslateCustomAPIKey)
				slot := normalizeAIAssistOriginKey(newTrMode, dst.TranslateCustomBaseURL)
				if k == "" && newTrMode == engineDeepL && prevTrMode == engineDeepL && strings.TrimSpace(dst.TranslateCustomBaseURL) == "" && prevTrBaseURL != "" {
					slot = normalizeAIAssistOriginKey(engineDeepL, prevTrBaseURL)
				}
				if slot != "" {
					if k == "" {
						delete(keys, slot)
					} else if len(k) <= 2048 {
						keys[slot] = k
					}
				}
			}
			if profiles != nil {
				setProfileEntry(profiles.machine, newTrMode, dst.TranslateCustomBaseURL, "")
				if slot := normalizeAIAssistOriginKey(newTrMode, dst.TranslateCustomBaseURL); slot != "" {
					if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.TranslateCustomBaseURL}); ok {
						profiles.slot[slot] = clean
					}
				}
			}
		} else {
			if patch.TranslateEngineMode != nil && newTrMode != prevTrMode && isCustomAIAssistMode(newTrMode) {
				var restored AIAssistEngineProfile
				if profiles != nil {
					var ok bool
					restored, ok = profiles.translateProvider[newTrMode]
					if !ok {
						restored = profiles.provider[newTrMode]
					}
				}
				if patch.TranslateCustomBaseURL == nil {
					dst.TranslateCustomBaseURL = restored.BaseURL
				}
				if patch.TranslateCustomModel == nil {
					dst.TranslateCustomModel = restored.Model
				}
			}

			if patch.TranslateCustomBaseURL != nil {
				u := strings.TrimSpace(*patch.TranslateCustomBaseURL)
				if len(u) <= 512 {
					dst.TranslateCustomBaseURL = u
				}
			}
			if patch.TranslateCustomModel != nil {
				m := strings.TrimSpace(*patch.TranslateCustomModel)
				if len(m) <= 128 {
					dst.TranslateCustomModel = m
				}
			}
			if patch.TranslateCustomAPIKey != nil && keys != nil {
				k := strings.TrimSpace(*patch.TranslateCustomAPIKey)
				if isCustomAIAssistMode(newTrMode) {
					slot := normalizeAIAssistOriginKey(newTrMode, dst.TranslateCustomBaseURL)
					if slot != "" {
						if k == "" {
							delete(keys, slot)
						} else if len(k) <= 2048 {
							keys[slot] = k
						}
					}
				}
			}

			if profiles != nil && isCustomAIAssistMode(newTrMode) {
				setProfileEntry(profiles.translateProvider, newTrMode, dst.TranslateCustomBaseURL, dst.TranslateCustomModel)
				if slot := normalizeAIAssistOriginKey(newTrMode, dst.TranslateCustomBaseURL); slot != "" {
					if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.TranslateCustomBaseURL, Model: dst.TranslateCustomModel}); ok {
						profiles.slot[slot] = clean
					}
				}
			}
		}
	}

	dictationPatchTouched := patch.DictationEngineMode != nil ||
		patch.DictationBaseURL != nil ||
		patch.DictationModel != nil ||
		patch.DictationLanguage != nil ||
		patch.DictationPrompt != nil ||
		patch.DictationAPIKey != nil ||
		patch.DictationRefineEnabled != nil ||
		patch.DictationRefineEngineMode != nil ||
		patch.DictationRefineBaseURL != nil ||
		patch.DictationRefineModel != nil ||
		patch.DictationRefineAPIKey != nil ||
		patch.DictationTrailingPunctuation != nil
	if dictationPatchTouched {
		if patch.DictationEngineMode != nil {
			dst.DictationEngineMode = normalizeDictationEngineMode(*patch.DictationEngineMode)
		}
		if patch.DictationBaseURL != nil {
			u := strings.TrimSpace(*patch.DictationBaseURL)
			if len(u) <= 512 {
				dst.DictationBaseURL = u
			}
		}
		if patch.DictationModel != nil {
			m := strings.TrimSpace(*patch.DictationModel)
			if len(m) <= 128 {
				dst.DictationModel = m
			}
		}
		if patch.DictationLanguage != nil {
			l := strings.TrimSpace(*patch.DictationLanguage)
			if len(l) <= 24 {
				dst.DictationLanguage = l
			}
		}
		if patch.DictationPrompt != nil {
			pr := strings.TrimSpace(*patch.DictationPrompt)
			if len(pr) <= 2000 {
				dst.DictationPrompt = pr
			}
		}
		if patch.DictationAPIKey != nil && keys != nil {
			k := strings.TrimSpace(*patch.DictationAPIKey)
			slot := normalizeAIAssistOriginKey(DictationEngineOpenAISTT, dst.DictationBaseURL)
			if slot != "" {
				if k == "" {
					delete(keys, slot)
				} else if len(k) <= 2048 {
					keys[slot] = k
				}
			}
		}
		if patch.DictationRefineEnabled != nil {
			dst.DictationRefineEnabled = *patch.DictationRefineEnabled
		}
		if patch.DictationTrailingPunctuation != nil {
			dst.DictationTrailingPunctuation = *patch.DictationTrailingPunctuation
		}
		if patch.DictationRefineEngineMode != nil {
			dst.DictationRefineEngineMode = normalizeDictationRefineMode(*patch.DictationRefineEngineMode)
		}
		if patch.DictationRefineBaseURL != nil {
			u := strings.TrimSpace(*patch.DictationRefineBaseURL)
			if len(u) <= 512 {
				dst.DictationRefineBaseURL = u
			}
		}
		if patch.DictationRefineModel != nil {
			m := strings.TrimSpace(*patch.DictationRefineModel)
			if len(m) <= 128 {
				dst.DictationRefineModel = m
			}
		}
		if patch.DictationRefineAPIKey != nil && keys != nil {
			k := strings.TrimSpace(*patch.DictationRefineAPIKey)
			slot := normalizeAIAssistOriginKey(DictationRefineKeySlot, dst.DictationRefineBaseURL)
			if slot != "" {
				if k == "" {
					delete(keys, slot)
				} else if len(k) <= 2048 {
					keys[slot] = k
				}
			}
		}
		if profiles != nil && normalizeDictationEngineMode(dst.DictationEngineMode) == DictationEngineOpenAISTT {
			if slot := normalizeAIAssistOriginKey(DictationEngineOpenAISTT, dst.DictationBaseURL); slot != "" {
				if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.DictationBaseURL, Model: dst.DictationModel}); ok {
					profiles.slot[slot] = clean
				}
			}
		}
		if profiles != nil && normalizeDictationRefineMode(dst.DictationRefineEngineMode) == DictationRefineModeCustom {
			if slot := normalizeAIAssistOriginKey(DictationRefineKeySlot, dst.DictationRefineBaseURL); slot != "" {
				if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.DictationRefineBaseURL, Model: dst.DictationRefineModel}); ok {
					profiles.slot[slot] = clean
				}
			}
		}
	}
}

func (s *aiAssistPrefsStore) Get() AIAssistPrefs {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return cloneAIAssistPrefs(s.prefs)
}

func (s *aiAssistPrefsStore) activePrimaryKeyLocked() string {
	slot := normalizeAIAssistOriginKey(s.prefs.EngineMode, s.prefs.CustomBaseURL)
	if slot == "" {
		return ""
	}
	return strings.TrimSpace(s.customAPIKeys[slot])
}

func (s *aiAssistPrefsStore) activeTranslateKeyLocked() string {
	trMode := normalizeTranslateEngineMode(s.prefs.TranslateEngineMode)
	if trMode == "" {
		return s.activePrimaryKeyLocked()
	}
	slot := normalizeAIAssistOriginKey(trMode, s.prefs.TranslateCustomBaseURL)
	if slot == "" {
		return ""
	}
	return strings.TrimSpace(s.customAPIKeys[slot])
}

func (s *aiAssistPrefsStore) GetWithSecret() (AIAssistPrefs, string, map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	activeKey := s.activePrimaryKeyLocked()
	maskedSlots := make(map[string]string, len(s.customAPIKeys))
	for slot, secret := range s.customAPIKeys {
		if m := maskSecretAPIKey(secret); m != "" {
			maskedSlots[slot] = m
		}
	}
	return cloneAIAssistPrefs(s.prefs), activeKey, maskedSlots
}

func (s *aiAssistPrefsStore) GetProfiles() (providerProfiles, translateProviderProfiles, slotProfiles map[string]AIAssistEngineProfile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return cloneProfileMap(s.providerProfiles), cloneProfileMap(s.translateProviderProfiles), cloneProfileMap(s.slotProfiles)
}

func (s *aiAssistPrefsStore) GetMachineProfiles() map[string]AIAssistEngineProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return cloneProfileMap(s.machineProfiles)
}

// GetKeyForSlot returns the persisted API key ONLY if an exact (mode, origin) slot matches.
// This guarantees no key can ever be reused across different providers or domains.
func (s *aiAssistPrefsStore) GetKeyForSlot(mode, baseURL string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	slot := normalizeAIAssistOriginKey(mode, baseURL)
	if slot == "" {
		return ""
	}
	return strings.TrimSpace(s.customAPIKeys[slot])
}

func cloneStringMap(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func cloneRawProfileMap(src map[string]AIAssistEngineProfile) map[string]AIAssistEngineProfile {
	out := make(map[string]AIAssistEngineProfile, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// SetKeyForSlot stores or clears an API key bound strictly to (mode, origin) in the 0600 key store.
func (s *aiAssistPrefsStore) SetKeyForSlot(mode, baseURL, apiKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if s.loadErr != nil {
		return fmt.Errorf("refusing to overwrite ai_assist_prefs.json after load failure: %w", s.loadErr)
	}
	slot := normalizeAIAssistOriginKey(mode, baseURL)
	if slot == "" {
		return nil
	}
	prevVal, hadPrev := s.customAPIKeys[slot]
	trimmed := strings.TrimSpace(apiKey)
	if trimmed == "" {
		delete(s.customAPIKeys, slot)
	} else if len(trimmed) <= 2048 {
		s.customAPIKeys[slot] = trimmed
	}
	if err := s.saveLocked(); err != nil {
		if hadPrev {
			s.customAPIKeys[slot] = prevVal
		} else {
			delete(s.customAPIKeys, slot)
		}
		return err
	}
	return nil
}
var errLegacyMachineConflict = errors.New("Active Smart Translation engine requires a newer client.")

func (s *aiAssistPrefsStore) Update(patch AIAssistPrefsPatch) (AIAssistPrefs, error) {
	return s.UpdateGuarded(patch, false)
}

func (s *aiAssistPrefsStore) UpdateGuarded(patch AIAssistPrefsPatch, rejectIfMachine bool) (AIAssistPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	if s.loadErr != nil {
		return cloneAIAssistPrefs(s.prefs), fmt.Errorf("refusing to overwrite ai_assist_prefs.json after load failure: %w", s.loadErr)
	}
	if rejectIfMachine && isMachineMode(normalizeTranslateEngineMode(s.prefs.TranslateEngineMode)) {
		return cloneAIAssistPrefs(s.prefs), errLegacyMachineConflict
	}
	prevPrefs := cloneAIAssistPrefs(s.prefs)
	prevKeys := cloneStringMap(s.customAPIKeys)
	prevProvider := cloneRawProfileMap(s.providerProfiles)
	prevTranslateProvider := cloneRawProfileMap(s.translateProviderProfiles)
	prevMachine := cloneRawProfileMap(s.machineProfiles)
	prevSlot := cloneRawProfileMap(s.slotProfiles)
	prevEnvSuppressed := s.envKeySuppressed

	wasEnabled := s.prefs.TitleTranslateEnabled
	applyAIAssistPrefsPatch(&s.prefs, s.customAPIKeys, &aiAssistProfileMaps{
		provider:          s.providerProfiles,
		translateProvider: s.translateProviderProfiles,
		machine:           s.machineProfiles,
		slot:              s.slotProfiles,
	}, &s.envKeySuppressed, patch)
	if s.prefs.TitleTranslateEnabled {
		if !wasEnabled || strings.TrimSpace(s.prefs.TitleTranslateEnabledAt) == "" {
			s.prefs.TitleTranslateEnabledAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
	} else {
		s.prefs.TitleTranslateEnabledAt = ""
	}
	if err := s.saveLocked(); err != nil {
		s.prefs = prevPrefs
		s.customAPIKeys = prevKeys
		s.providerProfiles = prevProvider
		s.translateProviderProfiles = prevTranslateProvider
		s.machineProfiles = prevMachine
		s.slotProfiles = prevSlot
		s.envKeySuppressed = prevEnvSuppressed
		return cloneAIAssistPrefs(s.prefs), err
	}
	if patch.TitleTranslateEnabled != nil || patch.TitleTranslateLang != nil || patch.TitleTranslateLangName != nil ||
		patch.TranslateEngineMode != nil || patch.TranslateCustomBaseURL != nil || patch.TranslateCustomModel != nil || patch.TranslateCustomAPIKey != nil ||
		(normalizeTranslateEngineMode(s.prefs.TranslateEngineMode) == "" && (patch.EngineMode != nil || patch.CustomBaseURL != nil || patch.CustomModel != nil || patch.CustomAPIKey != nil)) {
		s.translateVersion.Add(1)
	}
	return cloneAIAssistPrefs(s.prefs), nil
}

// AIAssistPrefs returns the current gateway AI Assist preferences snapshot.
func (p *Proxy) AIAssistPrefs() AIAssistPrefs {
	if p == nil {
		return defaultAIAssistPrefs()
	}
	return p.aiAssistPrefs.Get()
}

func (p *Proxy) aiAssistPrefsWithSecret() (AIAssistPrefs, string, map[string]string) {
	if p == nil {
		prefs := defaultAIAssistPrefs()
		envKey := defaultEnvAIAssistAPIKey()
		slots := map[string]string{}
		if envKey != "" {
			if slot := normalizeAIAssistOriginKey(prefs.EngineMode, prefs.CustomBaseURL); slot != "" {
				slots[slot] = maskSecretAPIKey(envKey)
			}
		}
		return prefs, envKey, slots
	}
	return p.aiAssistPrefs.GetWithSecret()
}

func (p *Proxy) aiAssistProfiles() (providerProfiles, translateProviderProfiles, slotProfiles map[string]AIAssistEngineProfile) {
	if p == nil {
		return nil, nil, nil
	}
	return p.aiAssistPrefs.GetProfiles()
}

func setAssistCapabilities(w http.ResponseWriter) {
	w.Header().Set(assistCapabilities, translationCapability)
	w.Header().Add("Vary", assistCapabilities)
	w.Header().Set("Cache-Control", "no-store")
}

func hasAssistCapability(r *http.Request, cap string) bool {
	if r == nil {
		return false
	}
	for _, h := range r.Header.Values(assistCapabilities) {
		for tok := range strings.SplitSeq(h, ",") {
			if strings.TrimSpace(tok) == cap {
				return true
			}
		}
	}
	return false
}

func isMachineOriginSlot(slot string) bool {
	mode, _, ok := strings.Cut(slot, "|")
	return ok && isMachineMode(mode)
}

func (p *Proxy) buildAIAssistStatus(r *http.Request) AIAssistStatusResponse {
	prefs, apiKey, maskedSlots := p.aiAssistPrefsWithSecret()
	providerProfiles, translateProviderProfiles, slotProfiles := p.aiAssistProfiles()
	var machineProfiles map[string]AIAssistEngineProfile
	if p != nil {
		machineProfiles = p.aiAssistPrefs.GetMachineProfiles()
	}
	modern := hasAssistCapability(r, translationCapability)
	uiLang := resolveRequestUILang(r)
	model := p.ResolveAIAssistModel(r.Context())
	var resolvedLang, resolvedLangName string
	if strings.TrimSpace(prefs.TitleTranslateLang) != "" {
		resolvedLang, resolvedLangName = normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)
	} else {
		resolvedLang, resolvedLangName = normalizeTitleTargetLang(resolveRequestNativeLocale(r), "")
	}
	_, _, _, _, _, customActive := p.activeCustomAIAssistConfig()
	mainAvail := p.IsAIAssistAvailable()
	hasMainKey := strings.TrimSpace(apiKey) != ""
	maskedMainKey := maskSecretAPIKey(apiKey)

	trModel := p.ResolveTranslationModel(r.Context())
	trMode := normalizeTranslateEngineMode(prefs.TranslateEngineMode)
	trCustomActive := customActive
	trApiKey := apiKey
	if trMode == AIAssistEngineBuiltin {
		trCustomActive = false
		trApiKey = ""
	} else if trMode != "" {
		var trSecret string
		_, trSecret, _, _, _, trCustomActive = p.activeCustomTranslationConfig()
		trApiKey = trSecret
	}
	trAvail := p.IsTranslationAvailable()

	if modern && len(machineProfiles) > 0 {
		merged := cloneProfileMap(translateProviderProfiles)
		if merged == nil {
			merged = make(map[string]AIAssistEngineProfile, len(machineProfiles))
		}
		for mode, prof := range machineProfiles {
			merged[mode] = prof
		}
		translateProviderProfiles = merged
	}
	if !modern {
		for slot := range maskedSlots {
			if isMachineOriginSlot(slot) {
				delete(maskedSlots, slot)
			}
		}
		for slot := range slotProfiles {
			if isMachineOriginSlot(slot) {
				delete(slotProfiles, slot)
			}
		}
		if isMachineMode(trMode) {
			prefs.TranslateCustomBaseURL = ""
			prefs.TranslateCustomModel = ""
			trModel = AIAssistModelInfo{Name: machineNames[trMode]}
			trCustomActive = true
			trApiKey = ""
		}
	}

	rawProviders := buildAIAssistProviderSpecsForLang(uiLang)
	if !modern {
		filtered := make([]AIAssistProviderSpec, 0, len(rawProviders))
		for _, spec := range rawProviders {
			if !isMachineMode(spec.ID) {
				filtered = append(filtered, spec)
			}
		}
		rawProviders = filtered
	}
	providers := enrichAIAssistProviderSpecsWithSaved(
		rawProviders,
		slotProfiles,
		maskedSlots,
		prefs.EngineMode,
		prefs.CustomBaseURL,
		providerProfiles,
		translateProviderProfiles,
	)
	dictCfg := p.activeCustomDictationConfig()
	dictPresets := defaultDictationPresets()
	for i := range dictPresets {
		slot := normalizeAIAssistOriginKey(DictationEngineOpenAISTT, dictPresets[i].BaseURL)
		if saved, ok := slotProfiles[slot]; ok {
			if strings.TrimSpace(saved.BaseURL) != "" {
				dictPresets[i].BaseURL = strings.TrimSpace(saved.BaseURL)
			}
			if strings.TrimSpace(saved.Model) != "" {
				dictPresets[i].DefaultModel = strings.TrimSpace(saved.Model)
			}
		}
	}
	dictRefinePresets := defaultDictationRefinePresets()
	for i := range dictRefinePresets {
		slot := normalizeAIAssistOriginKey(DictationRefineKeySlot, dictRefinePresets[i].BaseURL)
		if saved, ok := slotProfiles[slot]; ok {
			if strings.TrimSpace(saved.BaseURL) != "" {
				dictRefinePresets[i].BaseURL = strings.TrimSpace(saved.BaseURL)
			}
			if strings.TrimSpace(saved.Model) != "" {
				dictRefinePresets[i].DefaultModel = strings.TrimSpace(saved.Model)
			}
		}
	}
	dictDisplayName := dictCfg.DisplayName
	if !dictCfg.Configured {
		dictDisplayName = i18n.T20For(uiLang, "Antigravity 原生", "Antigravity 原生", "Antigravity Native", "Antigravity ネイティブ", "Antigravity Yerel", "Antigravity gốc", "Antigravity 기본", "Antigravity Nativo", "Встроенный Antigravity", "Antigravity nativo", "Antigravity nativ", "Antigravity natif", "Antigravity Bawaan", "Antigravity ในตัว", "Antigravity nativo", "Natywny Antigravity", "Antigravity الأصلي", "Вбудований Antigravity", "Antigravity מקורי", "Antigravity Asli")
	}
	dictAvailable := !dictCfg.Configured || dictCfg.Ready
	dictRefineCfg := dictCfg.Refine
	return AIAssistStatusResponse{
		EngineSchemaVersion:         CurrentAIAssistEngineSchemaVersion,
		Prefs:                       prefs,
		ModelID:                     model.ID,
		ModelName:                   model.Name,
		ResolvedLang:                resolvedLang,
		ResolvedLangName:            resolvedLangName,
		Available:                   mainAvail,
		RehydrateHookInstalled:      IsPostCompactRehydrateHookInstalled(),
		HasCustomAPIKey:             hasMainKey,
		MaskedAPIKey:                maskedMainKey,
		SavedKeySlots:               maskedSlots,
		ProviderProfiles:            providerProfiles,
		TranslateProviderProfiles:   translateProviderProfiles,
		NextPromptProviderProfiles:  providerProfiles,
		SlotProfiles:                slotProfiles,
		UsingCustomEngine:           customActive,
		Providers:                   providers,
		TranslateModelID:            trModel.ID,
		TranslateModelName:          trModel.Name,
		TranslateAvailable:          trAvail,
		TranslateHasCustomAPIKey:    strings.TrimSpace(trApiKey) != "",
		TranslateMaskedAPIKey:       maskSecretAPIKey(trApiKey),
		TranslateUsingCustomEngine:  trCustomActive,
		NextPromptModelID:           model.ID,
		NextPromptModelName:         model.Name,
		NextPromptAvailable:         p.IsNextPromptAvailable(),
		NextPromptHasCustomAPIKey:   hasMainKey,
		NextPromptMaskedAPIKey:      maskedMainKey,
		NextPromptUsingCustomEngine: customActive,
		DictationUsingCustomEngine:     dictCfg.Configured,
		DictationAvailable:             dictAvailable,
		DictationHasCustomAPIKey:       strings.TrimSpace(dictCfg.APIKey) != "",
		DictationMaskedAPIKey:          maskSecretAPIKey(dictCfg.APIKey),
		DictationDisplayName:           dictDisplayName,
		DictationPresets:               dictPresets,
		DictationRefineAvailable:       dictRefineCfg.Ready,
		DictationRefineHasCustomAPIKey: strings.TrimSpace(dictRefineCfg.APIKey) != "",
		DictationRefineMaskedAPIKey:    maskSecretAPIKey(dictRefineCfg.APIKey),
		DictationRefineDisplayName:     dictRefineCfg.DisplayName,
		DictationRefinePresets:         dictRefinePresets,
	}
}

// HandleAIAssistPrefs serves GET/POST /gateway/ai-assist/prefs.
func (p *Proxy) HandleAIAssistPrefs(w http.ResponseWriter, r *http.Request) {
	setAssistCapabilities(w)
	uiLang := resolveRequestUILang(r)
	modern := hasAssistCapability(r, translationCapability)
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, p.buildAIAssistStatus(r))
	case http.MethodPost, http.MethodPatch, http.MethodPut:
		var patch AIAssistPrefsPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		if patch.EngineMode != nil && isMachineMode(normalizeTranslateEngineMode(*patch.EngineMode)) {
			writeJSONError(w, "Machine translation engines are only supported for Smart Translation.", http.StatusBadRequest)
			return
		}
		// Reject oversized fields explicitly instead of silently dropping them.
		if (patch.CustomBaseURL != nil && len(strings.TrimSpace(*patch.CustomBaseURL)) > 512) ||
			(patch.TranslateCustomBaseURL != nil && len(strings.TrimSpace(*patch.TranslateCustomBaseURL)) > 512) ||
			(patch.NextPromptCustomBaseURL != nil && len(strings.TrimSpace(*patch.NextPromptCustomBaseURL)) > 512) ||
			(patch.DictationBaseURL != nil && len(strings.TrimSpace(*patch.DictationBaseURL)) > 512) ||
			(patch.DictationRefineBaseURL != nil && len(strings.TrimSpace(*patch.DictationRefineBaseURL)) > 512) {
			writeJSONError(w, i18n.T20For(uiLang, "Base URL 长度不能超过 512 字符", "Base URL 長度不可超過 512 字元", "Base URL must not exceed 512 characters", "Base URL は 512 文字以内で入力してください", "Base URL 512 karakteri aşamaz", "Base URL không được vượt quá 512 ký tự", "Base URL은 512자를 초과할 수 없습니다", "A Base URL não pode exceder 512 caracteres", "Длина Base URL не может превышать 512 символов", "La URL base no puede superar los 512 caracteres", "Die Base-URL darf 512 Zeichen nicht überschreiten", "L'URL de base ne doit pas dépasser 512 caractères", "Base URL tidak boleh melebihi 512 karakter", "Base URL ต้องมีความยาวไม่เกิน 512 ตัวอักษร", "L'URL di base non può superare 512 caratteri", "Base URL nie może przekraczać 512 znaków", "يجب ألا يتجاوز طول Base URL 512 حرفاً", "Довжина Base URL не може перевищувати 512 символів", "אורך ה-Base URL לא יכול לעלות על 512 תווים", "Base URL tidak boleh melebihi 512 aksara"), http.StatusBadRequest)
			return
		}
		if (patch.CustomModel != nil && len(strings.TrimSpace(*patch.CustomModel)) > 128) ||
			(patch.TranslateCustomModel != nil && len(strings.TrimSpace(*patch.TranslateCustomModel)) > 128) ||
			(patch.NextPromptCustomModel != nil && len(strings.TrimSpace(*patch.NextPromptCustomModel)) > 128) ||
			(patch.DictationModel != nil && len(strings.TrimSpace(*patch.DictationModel)) > 128) ||
			(patch.DictationRefineModel != nil && len(strings.TrimSpace(*patch.DictationRefineModel)) > 128) {
			writeJSONError(w, i18n.T20For(uiLang, "模型 ID 长度不能超过 128 字符", "模型 ID 長度不可超過 128 字元", "Model ID must not exceed 128 characters", "モデル ID は 128 文字以内で入力してください", "Model ID 128 karakteri aşamaz", "ID mô hình không được vượt quá 128 ký tự", "모델 ID는 128자를 초과할 수 없습니다", "O ID do modelo não pode exceder 128 caracteres", "Длина ID модели не может превышать 128 символов", "El ID del modelo no puede superar los 128 caracteres", "Die Modell-ID darf 128 Zeichen nicht überschreiten", "L'ID du modèle ne doit pas dépasser 128 caractères", "ID model tidak boleh melebihi 128 karakter", "รหัสโมเดลต้องมีความยาวไม่เกิน 128 ตัวอักษร", "L'ID del modello non può superare 128 caratteri", "ID modelu nie może przekraczać 128 znaków", "يجب ألا يتجاوز طول معرّف النموذج 128 حرفاً", "Довжина ID моделі не може перевищувати 128 символів", "אורך מזהה המודל לא יכול לעלות על 128 תווים", "ID model tidak boleh melebihi 128 aksara"), http.StatusBadRequest)
			return
		}
		if (patch.CustomAPIKey != nil && len(strings.TrimSpace(*patch.CustomAPIKey)) > 2048) ||
			(patch.TranslateCustomAPIKey != nil && len(strings.TrimSpace(*patch.TranslateCustomAPIKey)) > 2048) ||
			(patch.NextPromptCustomAPIKey != nil && len(strings.TrimSpace(*patch.NextPromptCustomAPIKey)) > 2048) ||
			(patch.DictationAPIKey != nil && len(strings.TrimSpace(*patch.DictationAPIKey)) > 2048) ||
			(patch.DictationRefineAPIKey != nil && len(strings.TrimSpace(*patch.DictationRefineAPIKey)) > 2048) {
			writeJSONError(w, i18n.T20For(uiLang, "API Key 长度不能超过 2048 字符", "API Key 長度不可超過 2048 字元", "API Key must not exceed 2048 characters", "API Key は 2048 文字以内で入力してください", "API Key 2048 karakteri aşamaz", "API Key không được vượt quá 2048 ký tự", "API 키는 2048자를 초과할 수 없습니다", "A chave de API não pode exceder 2048 caracteres", "Длина API-ключа не может превышать 2048 символов", "La clave de API no puede superar los 2048 caracteres", "Der API-Schlüssel darf 2048 Zeichen nicht überschreiten", "La clé API ne doit pas dépasser 2048 caractères", "API Key tidak boleh melebihi 2048 karakter", "API Key ต้องมีความยาวไม่เกิน 2048 ตัวอักษร", "La chiave API non può superare 2048 caratteri", "Klucz API nie może przekraczać 2048 znaków", "يجب ألا يتجاوز طول API Key 2048 حرفاً", "Довжина API Key не може перевищувати 2048 символів", "אורך מפתח ה-API לא יכול לעלות על 2048 תווים", "Kunci API tidak boleh melebihi 2048 aksara"), http.StatusBadRequest)
			return
		}

		prev, prevKey, _ := p.aiAssistPrefsWithSecret()
		prevProviderProfiles, prevTrProviderProfiles, _ := p.aiAssistProfiles()
		prevMachineProfiles := p.aiAssistPrefs.GetMachineProfiles()

		prevTrMode := normalizeTranslateEngineMode(prev.TranslateEngineMode)
		isTranslateTestReq := patch.TestConnection != nil && *patch.TestConnection &&
			patch.TestTarget != nil && strings.EqualFold(strings.TrimSpace(*patch.TestTarget), "translate")
		legacyTranslateWrite := !modern && (patch.TranslateEngineMode != nil || patch.TranslateCustomBaseURL != nil ||
			patch.TranslateCustomModel != nil || patch.TranslateCustomAPIKey != nil || isTranslateTestReq)
		if legacyTranslateWrite && isMachineMode(prevTrMode) {
			writeJSONError(w, errLegacyMachineConflict.Error(), http.StatusConflict)
			return
		}

		// Validate candidate baseURL BEFORE persisting to disk when configuring an external provider.
		prevMode := normalizeAIAssistEngineMode(prev.EngineMode)
		targetMode := prevMode
		if patch.EngineMode != nil {
			targetMode = normalizeAIAssistEngineMode(*patch.EngineMode)
		}
		targetBaseURL := strings.TrimSpace(prev.CustomBaseURL)
		if patch.CustomBaseURL != nil {
			targetBaseURL = strings.TrimSpace(*patch.CustomBaseURL)
		} else if patch.EngineMode != nil && targetMode != prevMode {
			targetBaseURL = strings.TrimSpace(prevProviderProfiles[targetMode].BaseURL)
		}
		if targetMode != AIAssistEngineBuiltin && targetBaseURL != "" {
			if err := p.validateAIAssistBaseURL(targetBaseURL, r.Host, uiLang); err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		targetTrMode := prevTrMode
		if patch.TranslateEngineMode != nil {
			targetTrMode = normalizeTranslateEngineMode(*patch.TranslateEngineMode)
		}
		targetTrBaseURL := strings.TrimSpace(prev.TranslateCustomBaseURL)
		if isFreeMachine(targetTrMode) {
			targetTrBaseURL = ""
		} else if patch.TranslateCustomBaseURL != nil {
			targetTrBaseURL = strings.TrimSpace(*patch.TranslateCustomBaseURL)
		} else if patch.TranslateEngineMode != nil && targetTrMode != prevTrMode {
			if isMachineMode(targetTrMode) {
				targetTrBaseURL = strings.TrimSpace(prevMachineProfiles[targetTrMode].BaseURL)
			} else if isCustomAIAssistMode(targetTrMode) {
				if prof, ok := prevTrProviderProfiles[targetTrMode]; ok {
					targetTrBaseURL = strings.TrimSpace(prof.BaseURL)
				} else {
					targetTrBaseURL = strings.TrimSpace(prevProviderProfiles[targetTrMode].BaseURL)
				}
			}
		}
		if targetTrMode == engineDeepLX && targetTrBaseURL == "" {
			writeJSONError(w, "DeepLX requires a Base URL.", http.StatusBadRequest)
			return
		}
		if targetTrMode != "" && targetTrMode != AIAssistEngineBuiltin && !isFreeMachine(targetTrMode) && targetTrBaseURL != "" {
			if err := p.validateAIAssistBaseURL(targetTrBaseURL, r.Host, uiLang); err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		targetDictMode := normalizeDictationEngineMode(prev.DictationEngineMode)
		if patch.DictationEngineMode != nil {
			targetDictMode = normalizeDictationEngineMode(*patch.DictationEngineMode)
		}
		targetDictBaseURL := strings.TrimSpace(prev.DictationBaseURL)
		if patch.DictationBaseURL != nil {
			targetDictBaseURL = strings.TrimSpace(*patch.DictationBaseURL)
		}
		if targetDictMode == DictationEngineOpenAISTT && targetDictBaseURL != "" {
			if err := p.validateAIAssistBaseURL(targetDictBaseURL, r.Host, uiLang); err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		if patch.DictationPrompt != nil && len(strings.TrimSpace(*patch.DictationPrompt)) > 2000 {
			writeJSONError(w, "Dictation prompt must not exceed 2000 characters", http.StatusBadRequest)
			return
		}

		targetDictRefineMode := normalizeDictationRefineMode(prev.DictationRefineEngineMode)
		if patch.DictationRefineEngineMode != nil {
			targetDictRefineMode = normalizeDictationRefineMode(*patch.DictationRefineEngineMode)
		}
		targetDictRefineBaseURL := strings.TrimSpace(prev.DictationRefineBaseURL)
		if patch.DictationRefineBaseURL != nil {
			targetDictRefineBaseURL = strings.TrimSpace(*patch.DictationRefineBaseURL)
		}
		if targetDictRefineMode == DictationRefineModeCustom && targetDictRefineBaseURL != "" {
			if err := p.validateAIAssistBaseURL(targetDictRefineBaseURL, r.Host, uiLang); err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		updated, err := p.aiAssistPrefs.UpdateGuarded(patch, legacyTranslateWrite)
		if err != nil {
			if errors.Is(err, errLegacyMachineConflict) {
				writeJSONError(w, err.Error(), http.StatusConflict)
				return
			}
			writeJSONError(w, "failed to save preferences: "+err.Error(), http.StatusInternalServerError)
			return
		}
		_, updatedKey, _ := p.aiAssistPrefsWithSecret()

		if !prev.TitleTranslateEnabled && updated.TitleTranslateEnabled {
			p.onTitleTranslateEnabled()
		} else if prev.TitleTranslateEnabled && !updated.TitleTranslateEnabled {
			p.onTitleTranslateDisabled()
		}

		engineChanged := prev.EngineMode != updated.EngineMode ||
			prev.CustomBaseURL != updated.CustomBaseURL ||
			prev.CustomModel != updated.CustomModel ||
			prevKey != updatedKey ||
			patch.CustomAPIKey != nil

		translateEngineChanged := prev.TranslateEngineMode != updated.TranslateEngineMode ||
			prev.TranslateCustomBaseURL != updated.TranslateCustomBaseURL ||
			prev.TranslateCustomModel != updated.TranslateCustomModel ||
			patch.TranslateCustomAPIKey != nil

		if translateEngineChanged {
			if trMode := normalizeTranslateEngineMode(updated.TranslateEngineMode); isMachineMode(trMode) && !isFreeMachine(trMode) {
				_, trSecret, trBase, _, _, _ := p.activeCustomTranslationConfig()
				p.resetMachineOrigin(trMode, trBase, trSecret)
			}
		}

		// Next-Prompt directly consumes the primary AI Assist engine; clear cached predictions on disable or primary engine change.
		if (prev.NextPromptEnabled && !updated.NextPromptEnabled) || engineChanged {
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

		status := p.buildAIAssistStatus(r)
		translationTestPassed := true
		if patch.TestConnection != nil && *patch.TestConnection {
			tCtx, cancel := context.WithTimeout(r.Context(), 16*time.Second)
			start := time.Now()
			testTarget := ""
			if patch.TestTarget != nil {
				testTarget = strings.ToLower(strings.TrimSpace(*patch.TestTarget))
			}
			isTranslateTest := testTarget == "translate"
			isDictationTest := testTarget == "dictation" || testTarget == "stt"
			isDictationRefineTest := testTarget == "dictation_refine" || testTarget == "stt_refine"
			var (
				reply       string
				usedName    string
				testErr     error
				redactKey   = updatedKey
			)
			if isDictationRefineTest {
				dictCfg := p.activeCustomDictationConfig()
				if dictCfg.Refine.APIKey != "" {
					redactKey = dictCfg.Refine.APIKey
				}
				reply, usedName, testErr = p.TestDictationRefineConnectionForLang(tCtx, r.Host, uiLang)
			} else if isDictationTest {
				dictCfg := p.activeCustomDictationConfig()
				if dictCfg.APIKey != "" {
					redactKey = dictCfg.APIKey
				}
				reply, usedName, testErr = p.TestDictationConnectionForLang(tCtx, r.Host, uiLang)
			} else if isTranslateTest {
				var usedModel AIAssistModelInfo
				if _, trSecret, _, _, _, _ := p.activeCustomTranslationConfig(); trSecret != "" {
					redactKey = trSecret
				}
				reply, usedModel, testErr = p.TestTranslationConnectionForLang(tCtx, r.Host, uiLang)
				usedName = usedModel.Name
			} else {
				var usedModel AIAssistModelInfo
				reply, usedModel, testErr = p.TestAIAssistConnectionForLang(tCtx, r.Host, uiLang)
				usedName = usedModel.Name
			}
			elapsedMs := time.Since(start).Milliseconds()
			cancel()
			ok := testErr == nil
			if !isDictationTest && !isDictationRefineTest && (isTranslateTest || normalizeTranslateEngineMode(updated.TranslateEngineMode) == "") {
				translationTestPassed = ok
			}
			status.TestOK = &ok
			status.TestLatencyMs = elapsedMs
			if testErr != nil {
				status.TestMessage = formatAIAssistTestError(testErr, redactKey, uiLang)
			} else {
				preview := strings.TrimSpace(reply)
				if len([]rune(preview)) > 48 {
					preview = string([]rune(preview)[:48]) + "..."
				}
				status.TestMessage = usedName + " · " + preview
			}
		}

		effectiveTranslateEngineChanged := translateEngineChanged || (engineChanged && normalizeTranslateEngineMode(updated.TranslateEngineMode) == "")
		// Only wake background translation streams after connection test passes (or when test was not requested).
		if translationTestPassed {
			if prev.TitleTranslateLang != updated.TitleTranslateLang || effectiveTranslateEngineChanged {
				p.clearTitleTranslateBackoff()
				p.clearLiveTextTranslateBackoff()
				sd := &p.stepDetailTranslator
				sd.mu.Lock()
				clear(sd.failBackoff)
				sd.mu.Unlock()
			}
			if prev.TitleTranslateEnabled != updated.TitleTranslateEnabled ||
				prev.TitleTranslateLang != updated.TitleTranslateLang ||
				effectiveTranslateEngineChanged {
				p.invalidateEnrichedListCache()
			}
			if prev.StepPlanTranslateEnabled != updated.StepPlanTranslateEnabled ||
				prev.FocusTranslateEnabled != updated.FocusTranslateEnabled ||
				prev.ChapterTitleTranslateEnabled != updated.ChapterTitleTranslateEnabled ||
				prev.SwarmTranslateEnabled != updated.SwarmTranslateEnabled ||
				prev.TitleTranslateLang != updated.TitleTranslateLang ||
				effectiveTranslateEngineChanged {
				p.liveTextTranslator.BumpPrefsVersion()
				p.notifyAllStreamTouch()
			}
		}

		writeJSONOK(w, status)
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

var aiAssistHTTPStatusRe = regexp.MustCompile(`(?i)\bHTTP\s+(\d{3})\b`)

// formatAIAssistTestError converts raw upstream AI Assist / Translation / STT connection-test errors
// into clear, 20-locale human-readable diagnostics so upstream HTTP 429/456 rate/quota limits and
// HTTP 401/403 authentication failures are immediately distinguished from Multigravity issues.
func formatAIAssistTestError(err error, apiKey string, uiLang string) string {
	if err == nil {
		return ""
	}
	raw := redactCustomAIAssistError(err, apiKey)
	if raw == "" {
		return ""
	}

	statusCode := 0
	detail := ""
	if loc := aiAssistHTTPStatusRe.FindStringSubmatchIndex(raw); len(loc) == 4 {
		if code, convErr := strconv.Atoi(raw[loc[2]:loc[3]]); convErr == nil {
			statusCode = code
		}
		after := strings.TrimSpace(raw[loc[1]:])
		after = strings.TrimLeft(after, ":：-— ")
		after = strings.TrimSpace(after)
		if after != "" {
			if unwrapped := extractUpstreamJSONErrorMessage([]byte(after)); unwrapped != "" {
				detail = redactSensitiveForAI(unwrapped)
				if k := strings.TrimSpace(apiKey); len(k) >= 6 {
					detail = strings.ReplaceAll(detail, k, "[REDACTED]")
				}
			} else {
				detail = after
			}
		}
	} else if unwrapped := extractUpstreamJSONErrorMessage([]byte(raw)); unwrapped != "" {
		detail = redactSensitiveForAI(unwrapped)
		if k := strings.TrimSpace(apiKey); len(k) >= 6 {
			detail = strings.ReplaceAll(detail, k, "[REDACTED]")
		}
	}

	lower := strings.ToLower(raw + " " + detail)
	isRateOrQuota := statusCode == http.StatusTooManyRequests ||
		statusCode == 456 ||
		strings.Contains(lower, "resource_exhausted") ||
		strings.Contains(lower, "resource exhausted") ||
		strings.Contains(lower, "rate_limit") ||
		strings.Contains(lower, "rate limit") ||
		strings.Contains(lower, "insufficient_quota") ||
		strings.Contains(lower, "quota exceeded") ||
		strings.Contains(lower, "exceeded your current quota") ||
		strings.Contains(lower, "too many requests")

	appendDetail := func(prefix, d string) string {
		d = strings.TrimSpace(d)
		if d == "" {
			return prefix
		}
		out := prefix + " · " + d
		runes := []rune(out)
		if len(runes) > 320 {
			return string(runes[:320]) + "..."
		}
		return out
	}

	if isRateOrQuota {
		displayCode := statusCode
		if displayCode == 0 {
			displayCode = http.StatusTooManyRequests
		}
		tpl := i18n.T20For(
			uiLang,
			"上游 API 速率或额度超限（HTTP %d），非本工具故障；请稍后重试或检查该服务商额度与账单",
			"上游 API 速率或額度超限（HTTP %d），非本工具故障；請稍後重試或檢查該服務商額度與帳單",
			"Upstream API rate limit or quota exceeded (HTTP %d) — not a Multigravity issue. Retry later or check your provider's quota and billing",
			"上流 API のレート制限または利用枠を超過しました（HTTP %d）。Multigravity の不具合ではないため、時間を置いて再試行するか提供元の残高・上限を確認してください",
			"Yukarı akış API hız veya kota sınırı aşıldı (HTTP %d) — Multigravity hatası değildir. Daha sonra tekrar deneyin veya sağlayıcı kotanızı/faturanızı kontrol edin",
			"API thượng nguồn đã vượt giới hạn tốc độ hoặc hạn mức (HTTP %d) — không phải lỗi của Multigravity. Hãy thử lại sau hoặc kiểm tra hạn mức và thanh toán của nhà cung cấp",
			"업스트림 API 속도 또는 할당량 한도를 초과했습니다(HTTP %d). Multigravity 오류가 아니므로 잠시 후 다시 시도하거나 제공업체의 할당량·결제를 확인해 주세요",
			"Limite de taxa ou cota da API upstream excedido (HTTP %d) — não é um erro do Multigravity. Tente novamente depois ou verifique a cota e o faturamento do provedor",
			"Превышен лимит запросов или квоты внешнего API (HTTP %d) — это не ошибка Multigravity. Повторите позже или проверьте баланс и квоту провайдера",
			"Se excedió el límite de velocidad o cuota de la API externa (HTTP %d); no es un fallo de Multigravity. Reintenta más tarde o revisa la cuota y facturación del proveedor",
			"Raten- oder Kontingentlimit der Upstream-API überschritten (HTTP %d) — kein Multigravity-Fehler. Später erneut versuchen oder Kontingent/Abrechnung beim Anbieter prüfen",
			"Limite de débit ou de quota de l'API externe dépassée (HTTP %d) — ce n'est pas un problème de Multigravity. Réessayez plus tard ou vérifiez votre quota/facturation",
			"Batas kecepatan atau kuota API upstream terlampaui (HTTP %d) — bukan masalah Multigravity. Coba lagi nanti atau periksa kuota dan tagihan penyedia Anda",
			"เกินขีดจำกัดอัตราหรือโควตาของ API ปลายทาง (HTTP %d) — ไม่ใช่ปัญหาของ Multigravity โปรดลองใหม่ภายหลังหรือตรวจสอบโควตาและการเรียกเก็บเงินของผู้ให้บริการ",
			"Limite di frequenza o quota dell'API upstream superato (HTTP %d) — non è un problema di Multigravity. Riprova più tardi o verifica quota e fatturazione del provider",
			"Przekroczono limit zapytań lub przydział zewnętrznego API (HTTP %d) — to nie błąd Multigravity. Spróbuj później lub sprawdź limity i rozliczenia u dostawcy",
			"تم تجاوز حد المعدل أو الحصة في واجهة API الخارجية (HTTP %d) — ليست مشكلة في Multigravity. أعد المحاولة لاحقًا أو تحقق من حصة المزوّد وفواتيره",
			"Перевищено ліміт запитів або квоти зовнішнього API (HTTP %d) — це не помилка Multigravity. Спробуйте пізніше або перевірте квоту й баланс провайдера",
			"חריגה ממגבלת הקצב או המכסה של ה-API החיצוני (HTTP %d) — זו אינה תקלה ב-Multigravity. נסו שוב מאוחר יותר או בדקו את המכסה והחיוב אצל הספק",
			"Had kadar atau kuota API huluan melebihi batas (HTTP %d) — bukan isu Multigravity. Cuba lagi kemudian atau semak kuota dan bil pembekal anda",
		)
		return appendDetail(fmt.Sprintf(tpl, displayCode), detail)
	}

	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		tpl := i18n.T20For(
			uiLang,
			"上游 API 鉴权失败（HTTP %d），请检查 API Key、账号余额或模型权限",
			"上游 API 驗證失敗（HTTP %d），請檢查 API Key、帳號餘額或模型權限",
			"Upstream API authentication failed (HTTP %d). Check your API key, account balance, or model permissions",
			"上流 API の認証に失敗しました（HTTP %d）。API キー・残高・モデル権限を確認してください",
			"Yukarı akış API kimlik doğrulaması başarısız (HTTP %d). API anahtarınızı, bakiyenizi veya model izinlerinizi kontrol edin",
			"Xác thực API thượng nguồn thất bại (HTTP %d). Hãy kiểm tra API Key, số dư tài khoản hoặc quyền truy cập mô hình",
			"업스트림 API 인증에 실패했습니다(HTTP %d). API 키, 계정 잔액 또는 모델 권한을 확인해 주세요",
			"Falha na autenticação da API upstream (HTTP %d). Verifique sua API Key, saldo ou permissões do modelo",
			"Ошибка авторизации внешнего API (HTTP %d). Проверьте API-ключ, баланс или права доступа к модели",
			"Error de autenticación en la API externa (HTTP %d). Revisa tu API Key, saldo o permisos del modelo",
			"Authentifizierung bei der Upstream-API fehlgeschlagen (HTTP %d). Prüfe API-Key, Guthaben oder Modellberechtigungen",
			"Échec d'authentification auprès de l'API externe (HTTP %d). Vérifiez votre clé API, votre solde ou les droits du modèle",
			"Autentikasi API upstream gagal (HTTP %d). Periksa API Key, saldo akun, atau izin model Anda",
			"การยืนยันตัวตนกับ API ปลายทางล้มเหลว (HTTP %d) โปรดตรวจสอบ API Key ยอดคงเหลือ หรือสิทธิ์ของโมเดล",
			"Autenticazione API upstream fallita (HTTP %d). Controlla la API Key, il saldo o i permessi del modello",
			"Uwierzytelnianie zewnętrznego API nie powiodło się (HTTP %d). Sprawdź klucz API, saldo lub uprawnienia modelu",
			"فشلت مصادقة واجهة API الخارجية (HTTP %d). تحقّق من مفتاح API أو رصيد الحساب أو أذونات النموذج",
			"Помилка автентифікації зовнішнього API (HTTP %d). Перевірте API-ключ, баланс або права доступу до моделі",
			"אימות ה-API החיצוני נכשל (HTTP %d). בדקו את מפתח ה-API, היתרה או הרשאות המודל",
			"Pengesahan API huluan gagal (HTTP %d). Semak API Key, baki akaun atau kebenaran model anda",
		)
		return appendDetail(fmt.Sprintf(tpl, statusCode), detail)
	}

	if statusCode > 0 && detail != "" && strings.Contains(raw, "{") {
		if loc := aiAssistHTTPStatusRe.FindStringIndex(raw); len(loc) == 2 {
			prefix := strings.TrimSpace(raw[:loc[1]])
			return appendDetail(prefix, detail)
		}
	}
	return raw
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
