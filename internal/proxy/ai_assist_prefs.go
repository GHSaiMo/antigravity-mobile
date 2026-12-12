package proxy

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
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

	EngineMode    string `json:"engineMode,omitempty"`    // ""/"openai" (default custom API), "gemini", "anthropic", or explicit "builtin"
	CustomBaseURL string `json:"customBaseUrl,omitempty"` // Optional custom endpoint URL
	CustomModel   string `json:"customModel,omitempty"`   // Optional custom model ID

	NextPromptEngineMode    string `json:"nextPromptEngineMode,omitempty"`    // "" (inherit translation engine), "builtin", "gemini", "openai", "anthropic"
	NextPromptCustomBaseURL string `json:"nextPromptCustomBaseUrl,omitempty"` // Optional custom endpoint URL for Next-Prompt suggestions
	NextPromptCustomModel   string `json:"nextPromptCustomModel,omitempty"`   // Optional custom model ID for Next-Prompt suggestions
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
	TestTarget     *string `json:"testTarget,omitempty"` // ""/"translate" or "next_prompt"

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
	ProviderProfiles           map[string]AIAssistEngineProfile `json:"providerProfiles,omitempty"`           // "<mode>" -> last saved translation profile
	NextPromptProviderProfiles map[string]AIAssistEngineProfile `json:"nextPromptProviderProfiles,omitempty"` // "<mode>" -> last saved next-prompt profile
	SlotProfiles               map[string]AIAssistEngineProfile `json:"slotProfiles,omitempty"`               // "<mode>|<scheme>://<host>" -> last saved host profile
	UsingCustomEngine          bool                             `json:"usingCustomEngine"`
	Providers                  []AIAssistProviderSpec           `json:"providers,omitempty"`

	NextPromptModelID           string `json:"nextPromptModelId,omitempty"`
	NextPromptModelName         string `json:"nextPromptModelName,omitempty"`
	NextPromptAvailable         bool   `json:"nextPromptAvailable"`
	NextPromptHasCustomAPIKey   bool   `json:"nextPromptHasCustomApiKey"`
	NextPromptMaskedAPIKey      string `json:"nextPromptMaskedApiKey,omitempty"`
	NextPromptUsingCustomEngine bool   `json:"nextPromptUsingCustomEngine"`

	TestOK        *bool  `json:"testOk,omitempty"`
	TestMessage   string `json:"testMessage,omitempty"`
	TestLatencyMs int64  `json:"testLatencyMs,omitempty"`
}

type aiAssistPrefsDisk struct {
	AIAssistPrefs
	CustomAPIKeys              map[string]string                `json:"customApiKeys,omitempty"`
	ProviderProfiles           map[string]AIAssistEngineProfile `json:"providerProfiles,omitempty"`
	NextPromptProviderProfiles map[string]AIAssistEngineProfile `json:"nextPromptProviderProfiles,omitempty"`
	SlotProfiles               map[string]AIAssistEngineProfile `json:"slotProfiles,omitempty"`
	EnvKeySuppressed           bool                             `json:"envKeySuppressed,omitempty"`
}

type aiAssistPrefsStore struct {
	mu                         sync.RWMutex
	loaded                     bool
	path                       string
	prefs                      AIAssistPrefs
	customAPIKeys              map[string]string
	providerProfiles           map[string]AIAssistEngineProfile
	nextPromptProviderProfiles map[string]AIAssistEngineProfile
	slotProfiles               map[string]AIAssistEngineProfile
	envKeySuppressed           bool
}

type aiAssistProfileMaps struct {
	provider           map[string]AIAssistEngineProfile
	nextPromptProvider map[string]AIAssistEngineProfile
	slot               map[string]AIAssistEngineProfile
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

func normalizeNextPromptEngineMode(raw string) string {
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
	default:
		return ""
	}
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
	m := normalizeAIAssistEngineMode(mode)
	if m == AIAssistEngineBuiltin {
		return ""
	}
	raw := strings.TrimSpace(baseURL)
	if raw == "" {
		raw = defaultBaseURLForAIAssistMode(m)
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
	if npM := normalizeNextPromptEngineMode(s.prefs.NextPromptEngineMode); isCustomAIAssistMode(npM) {
		if slot := normalizeAIAssistOriginKey(npM, s.prefs.NextPromptCustomBaseURL); slot != "" {
			protected[slot] = struct{}{}
		}
	}
	for mode, prof := range s.providerProfiles {
		if slot := normalizeAIAssistOriginKey(mode, prof.BaseURL); slot != "" {
			protected[slot] = struct{}{}
		}
	}
	for mode, prof := range s.nextPromptProviderProfiles {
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
		AIAssistPrefs:              s.prefs,
		CustomAPIKeys:              keysCopy,
		ProviderProfiles:           cloneProfileMap(s.providerProfiles),
		NextPromptProviderProfiles: cloneProfileMap(s.nextPromptProviderProfiles),
		SlotProfiles:               cloneProfileMap(s.slotProfiles),
		EnvKeySuppressed:           s.envKeySuppressed,
	}
	data, err := json.MarshalIndent(diskPayload, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0600)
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
	s.customAPIKeys = make(map[string]string)
	s.providerProfiles = make(map[string]AIAssistEngineProfile)
	s.nextPromptProviderProfiles = make(map[string]AIAssistEngineProfile)
	s.slotProfiles = make(map[string]AIAssistEngineProfile)
	s.envKeySuppressed = false
	if envKey := defaultEnvAIAssistAPIKey(); envKey != "" {
		if slot := normalizeAIAssistOriginKey(s.prefs.EngineMode, s.prefs.CustomBaseURL); slot != "" {
			s.customAPIKeys[slot] = envKey
		}
	}
	s.loaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var disk struct {
		AIAssistPrefsPatch
		TitleTranslateEnabledAt    string                           `json:"titleTranslateEnabledAt,omitempty"`
		CustomAPIKeys              map[string]string                `json:"customApiKeys,omitempty"`
		ProviderProfiles           map[string]AIAssistEngineProfile `json:"providerProfiles,omitempty"`
		NextPromptProviderProfiles map[string]AIAssistEngineProfile `json:"nextPromptProviderProfiles,omitempty"`
		SlotProfiles               map[string]AIAssistEngineProfile `json:"slotProfiles,omitempty"`
		EnvKeySuppressed           bool                             `json:"envKeySuppressed,omitempty"`
	}
	if err := json.Unmarshal(data, &disk); err != nil {
		slog.Warn("[AIAssist] Failed to parse ai_assist_prefs.json, using defaults", "err", err)
		return
	}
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
	for rawMode, prof := range disk.NextPromptProviderProfiles {
		mode := normalizeNextPromptEngineMode(rawMode)
		if isCustomAIAssistMode(mode) {
			if clean, ok := sanitizeAIAssistEngineProfile(prof); ok {
				s.nextPromptProviderProfiles[mode] = clean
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
	// Apply persisted top-level fields without mutating disk profile maps during load, then backfill
	// legacy single-slot configs into providerProfiles/slotProfiles automatically on upgrade.
	applyAIAssistPrefsPatch(&s.prefs, s.customAPIKeys, nil, &s.envKeySuppressed, disk.AIAssistPrefsPatch)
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
	if npMode := normalizeNextPromptEngineMode(s.prefs.NextPromptEngineMode); isCustomAIAssistMode(npMode) {
		if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: s.prefs.NextPromptCustomBaseURL, Model: s.prefs.NextPromptCustomModel}); ok {
			if _, exists := s.nextPromptProviderProfiles[npMode]; !exists {
				s.nextPromptProviderProfiles[npMode] = clean
			}
			if slot := normalizeAIAssistOriginKey(npMode, clean.BaseURL); slot != "" {
				if _, exists := s.slotProfiles[slot]; !exists {
					s.slotProfiles[slot] = clean
				}
			}
		}
	}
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

	nextPromptPatchTouched := patch.NextPromptEngineMode != nil || patch.NextPromptCustomBaseURL != nil || patch.NextPromptCustomModel != nil || patch.NextPromptCustomAPIKey != nil
	if nextPromptPatchTouched {
		prevNPMode := normalizeNextPromptEngineMode(dst.NextPromptEngineMode)
		if profiles != nil && isCustomAIAssistMode(prevNPMode) {
			if prevClean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.NextPromptCustomBaseURL, Model: dst.NextPromptCustomModel}); ok {
				if _, exists := profiles.nextPromptProvider[prevNPMode]; !exists {
					profiles.nextPromptProvider[prevNPMode] = prevClean
				}
				if prevSlot := normalizeAIAssistOriginKey(prevNPMode, prevClean.BaseURL); prevSlot != "" {
					if _, exists := profiles.slot[prevSlot]; !exists {
						profiles.slot[prevSlot] = prevClean
					}
				}
			}
		}

		if patch.NextPromptEngineMode != nil {
			dst.NextPromptEngineMode = normalizeNextPromptEngineMode(*patch.NextPromptEngineMode)
		}

		newNPMode := normalizeNextPromptEngineMode(dst.NextPromptEngineMode)
		if patch.NextPromptEngineMode != nil && newNPMode != prevNPMode && isCustomAIAssistMode(newNPMode) {
			var restored AIAssistEngineProfile
			if profiles != nil {
				var ok bool
				restored, ok = profiles.nextPromptProvider[newNPMode]
				if !ok {
					restored = profiles.provider[newNPMode]
				}
			}
			if patch.NextPromptCustomBaseURL == nil {
				dst.NextPromptCustomBaseURL = restored.BaseURL
			}
			if patch.NextPromptCustomModel == nil {
				dst.NextPromptCustomModel = restored.Model
			}
		}

		if patch.NextPromptCustomBaseURL != nil {
			u := strings.TrimSpace(*patch.NextPromptCustomBaseURL)
			if len(u) <= 512 {
				dst.NextPromptCustomBaseURL = u
			}
		}
		if patch.NextPromptCustomModel != nil {
			m := strings.TrimSpace(*patch.NextPromptCustomModel)
			if len(m) <= 128 {
				dst.NextPromptCustomModel = m
			}
		}
		if patch.NextPromptCustomAPIKey != nil && keys != nil {
			k := strings.TrimSpace(*patch.NextPromptCustomAPIKey)
			if isCustomAIAssistMode(newNPMode) {
				slot := normalizeAIAssistOriginKey(newNPMode, dst.NextPromptCustomBaseURL)
				if slot != "" {
					if k == "" {
						delete(keys, slot)
					} else if len(k) <= 2048 {
						keys[slot] = k
					}
				}
			}
		}

		if profiles != nil && isCustomAIAssistMode(newNPMode) {
			setProfileEntry(profiles.nextPromptProvider, newNPMode, dst.NextPromptCustomBaseURL, dst.NextPromptCustomModel)
			if slot := normalizeAIAssistOriginKey(newNPMode, dst.NextPromptCustomBaseURL); slot != "" {
				if clean, ok := sanitizeAIAssistEngineProfile(AIAssistEngineProfile{BaseURL: dst.NextPromptCustomBaseURL, Model: dst.NextPromptCustomModel}); ok {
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

func (s *aiAssistPrefsStore) GetWithSecret() (AIAssistPrefs, string, map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	activeSlot := normalizeAIAssistOriginKey(s.prefs.EngineMode, s.prefs.CustomBaseURL)
	activeKey := ""
	if activeSlot != "" {
		activeKey = strings.TrimSpace(s.customAPIKeys[activeSlot])
	}
	maskedSlots := make(map[string]string, len(s.customAPIKeys))
	for slot, secret := range s.customAPIKeys {
		if m := maskSecretAPIKey(secret); m != "" {
			maskedSlots[slot] = m
		}
	}
	return cloneAIAssistPrefs(s.prefs), activeKey, maskedSlots
}

func (s *aiAssistPrefsStore) GetProfiles() (providerProfiles, nextPromptProviderProfiles, slotProfiles map[string]AIAssistEngineProfile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return cloneProfileMap(s.providerProfiles), cloneProfileMap(s.nextPromptProviderProfiles), cloneProfileMap(s.slotProfiles)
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

func (s *aiAssistPrefsStore) Update(patch AIAssistPrefsPatch) (AIAssistPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	wasEnabled := s.prefs.TitleTranslateEnabled
	applyAIAssistPrefsPatch(&s.prefs, s.customAPIKeys, &aiAssistProfileMaps{
		provider:           s.providerProfiles,
		nextPromptProvider: s.nextPromptProviderProfiles,
		slot:               s.slotProfiles,
	}, &s.envKeySuppressed, patch)
	if s.prefs.TitleTranslateEnabled {
		if !wasEnabled || strings.TrimSpace(s.prefs.TitleTranslateEnabledAt) == "" {
			s.prefs.TitleTranslateEnabledAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
	} else {
		s.prefs.TitleTranslateEnabledAt = ""
	}
	out := cloneAIAssistPrefs(s.prefs)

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

func (p *Proxy) aiAssistProfiles() (providerProfiles, nextPromptProviderProfiles, slotProfiles map[string]AIAssistEngineProfile) {
	if p == nil {
		return nil, nil, nil
	}
	return p.aiAssistPrefs.GetProfiles()
}

func (p *Proxy) buildAIAssistStatus(r *http.Request) AIAssistStatusResponse {
	prefs, apiKey, maskedSlots := p.aiAssistPrefsWithSecret()
	providerProfiles, nextPromptProviderProfiles, slotProfiles := p.aiAssistProfiles()
	uiLang := resolveRequestUILang(r)
	model := p.ResolveAIAssistModel(r.Context())
	var resolvedLang, resolvedLangName string
	if strings.TrimSpace(prefs.TitleTranslateLang) != "" {
		resolvedLang, resolvedLangName = normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)
	} else {
		resolvedLang, resolvedLangName = normalizeTitleTargetLang(resolveRequestNativeLocale(r), "")
	}
	_, _, _, _, _, customActive := p.activeCustomAIAssistConfig()
	npModel := p.ResolveNextPromptModel(r.Context())
	npMode := normalizeNextPromptEngineMode(prefs.NextPromptEngineMode)
	npCustomActive := customActive
	npApiKey := apiKey
	if npMode == AIAssistEngineBuiltin {
		npCustomActive = false
		npApiKey = ""
	} else if npMode != "" {
		var npSecret string
		_, npSecret, _, _, _, npCustomActive = p.activeCustomNextPromptConfig()
		npApiKey = npSecret
	}
	providers := enrichAIAssistProviderSpecsWithSaved(
		buildAIAssistProviderSpecsForLang(uiLang),
		slotProfiles,
		maskedSlots,
		prefs.EngineMode,
		prefs.CustomBaseURL,
		providerProfiles,
		nextPromptProviderProfiles,
	)
	return AIAssistStatusResponse{
		Prefs:                       prefs,
		ModelID:                     model.ID,
		ModelName:                   model.Name,
		ResolvedLang:                resolvedLang,
		ResolvedLangName:            resolvedLangName,
		Available:                   p.IsAIAssistAvailable(),
		RehydrateHookInstalled:      IsPostCompactRehydrateHookInstalled(),
		HasCustomAPIKey:             strings.TrimSpace(apiKey) != "",
		MaskedAPIKey:                maskSecretAPIKey(apiKey),
		SavedKeySlots:               maskedSlots,
		ProviderProfiles:            providerProfiles,
		NextPromptProviderProfiles:  nextPromptProviderProfiles,
		SlotProfiles:                slotProfiles,
		UsingCustomEngine:           customActive,
		Providers:                   providers,
		NextPromptModelID:           npModel.ID,
		NextPromptModelName:         npModel.Name,
		NextPromptAvailable:         p.IsNextPromptAvailable(),
		NextPromptHasCustomAPIKey:   strings.TrimSpace(npApiKey) != "",
		NextPromptMaskedAPIKey:      maskSecretAPIKey(npApiKey),
		NextPromptUsingCustomEngine: npCustomActive,
	}
}

// HandleAIAssistPrefs serves GET/POST /gateway/ai-assist/prefs.
func (p *Proxy) HandleAIAssistPrefs(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, p.buildAIAssistStatus(r))
	case http.MethodPost, http.MethodPatch, http.MethodPut:
		var patch AIAssistPrefsPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		// Reject oversized fields explicitly instead of silently dropping them.
		if (patch.CustomBaseURL != nil && len(strings.TrimSpace(*patch.CustomBaseURL)) > 512) ||
			(patch.NextPromptCustomBaseURL != nil && len(strings.TrimSpace(*patch.NextPromptCustomBaseURL)) > 512) {
			writeJSONError(w, i18n.T20For(uiLang, "Base URL 长度不能超过 512 字符", "Base URL 長度不可超過 512 字元", "Base URL must not exceed 512 characters", "Base URL は 512 文字以内で入力してください", "Base URL 512 karakteri aşamaz", "Base URL không được vượt quá 512 ký tự", "Base URL은 512자를 초과할 수 없습니다", "A Base URL não pode exceder 512 caracteres", "Длина Base URL не может превышать 512 символов", "La URL base no puede superar los 512 caracteres", "Die Base-URL darf 512 Zeichen nicht überschreiten", "L'URL de base ne doit pas dépasser 512 caractères", "Base URL tidak boleh melebihi 512 karakter", "Base URL ต้องมีความยาวไม่เกิน 512 ตัวอักษร", "L'URL di base non può superare 512 caratteri", "Base URL nie może przekraczać 512 znaków", "يجب ألا يتجاوز طول Base URL 512 حرفاً", "Довжина Base URL не може перевищувати 512 символів", "אורך ה-Base URL לא יכול לעלות על 512 תווים", "Base URL tidak boleh melebihi 512 aksara"), http.StatusBadRequest)
			return
		}
		if (patch.CustomModel != nil && len(strings.TrimSpace(*patch.CustomModel)) > 128) ||
			(patch.NextPromptCustomModel != nil && len(strings.TrimSpace(*patch.NextPromptCustomModel)) > 128) {
			writeJSONError(w, i18n.T20For(uiLang, "模型 ID 长度不能超过 128 字符", "模型 ID 長度不可超過 128 字元", "Model ID must not exceed 128 characters", "モデル ID は 128 文字以内で入力してください", "Model ID 128 karakteri aşamaz", "ID mô hình không được vượt quá 128 ký tự", "모델 ID는 128자를 초과할 수 없습니다", "O ID do modelo não pode exceder 128 caracteres", "Длина ID модели не может превышать 128 символов", "El ID del modelo no puede superar los 128 caracteres", "Die Modell-ID darf 128 Zeichen nicht überschreiten", "L'ID du modèle ne doit pas dépasser 128 caractères", "ID model tidak boleh melebihi 128 karakter", "รหัสโมเดลต้องมีความยาวไม่เกิน 128 ตัวอักษร", "L'ID del modello non può superare 128 caratteri", "ID modelu nie może przekraczać 128 znaków", "يجب ألا يتجاوز طول معرّف النموذج 128 حرفاً", "Довжина ID моделі не може перевищувати 128 символів", "אורך מזהה המודל לא יכול לעלות על 128 תווים", "ID model tidak boleh melebihi 128 aksara"), http.StatusBadRequest)
			return
		}
		if (patch.CustomAPIKey != nil && len(strings.TrimSpace(*patch.CustomAPIKey)) > 2048) ||
			(patch.NextPromptCustomAPIKey != nil && len(strings.TrimSpace(*patch.NextPromptCustomAPIKey)) > 2048) {
			writeJSONError(w, i18n.T20For(uiLang, "API Key 长度不能超过 2048 字符", "API Key 長度不可超過 2048 字元", "API Key must not exceed 2048 characters", "API Key は 2048 文字以内で入力してください", "API Key 2048 karakteri aşamaz", "API Key không được vượt quá 2048 ký tự", "API 키는 2048자를 초과할 수 없습니다", "A chave de API não pode exceder 2048 caracteres", "Длина API-ключа не может превышать 2048 символов", "La clave de API no puede superar los 2048 caracteres", "Der API-Schlüssel darf 2048 Zeichen nicht überschreiten", "La clé API ne doit pas dépasser 2048 caractères", "API Key tidak boleh melebihi 2048 karakter", "API Key ต้องมีความยาวไม่เกิน 2048 ตัวอักษร", "La chiave API non può superare 2048 caratteri", "Klucz API nie może przekraczać 2048 znaków", "يجب ألا يتجاوز طول API Key 2048 حرفاً", "Довжина API Key не може перевищувати 2048 символів", "אורך מפתח ה-API לא יכול לעלות על 2048 תווים", "Kunci API tidak boleh melebihi 2048 aksara"), http.StatusBadRequest)
			return
		}

		prev, prevKey, _ := p.aiAssistPrefsWithSecret()
		prevProviderProfiles, prevNPProviderProfiles, _ := p.aiAssistProfiles()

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

		prevNPMode := normalizeNextPromptEngineMode(prev.NextPromptEngineMode)
		targetNPMode := prevNPMode
		if patch.NextPromptEngineMode != nil {
			targetNPMode = normalizeNextPromptEngineMode(*patch.NextPromptEngineMode)
		}
		targetNPBaseURL := strings.TrimSpace(prev.NextPromptCustomBaseURL)
		if patch.NextPromptCustomBaseURL != nil {
			targetNPBaseURL = strings.TrimSpace(*patch.NextPromptCustomBaseURL)
		} else if patch.NextPromptEngineMode != nil && targetNPMode != prevNPMode && isCustomAIAssistMode(targetNPMode) {
			if prof, ok := prevNPProviderProfiles[targetNPMode]; ok {
				targetNPBaseURL = strings.TrimSpace(prof.BaseURL)
			} else {
				targetNPBaseURL = strings.TrimSpace(prevProviderProfiles[targetNPMode].BaseURL)
			}
		}
		if targetNPMode != "" && targetNPMode != AIAssistEngineBuiltin && targetNPBaseURL != "" {
			if err := p.validateAIAssistBaseURL(targetNPBaseURL, r.Host, uiLang); err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		updated, err := p.aiAssistPrefs.Update(patch)
		if err != nil {
			writeJSONError(w, "failed to save preferences: "+err.Error(), http.StatusInternalServerError)
			return
		}
		_, updatedKey, _ := p.aiAssistPrefsWithSecret()

		if !prev.TitleTranslateEnabled && updated.TitleTranslateEnabled {
			p.onTitleTranslateEnabled()
		} else if prev.TitleTranslateEnabled && !updated.TitleTranslateEnabled {
			p.onTitleTranslateDisabled()
		}
		// If next-prompt suggestions were disabled or their engine changed, clear cached suggestions.
		nextPromptEngineChanged := prev.NextPromptEngineMode != updated.NextPromptEngineMode ||
			prev.NextPromptCustomBaseURL != updated.NextPromptCustomBaseURL ||
			prev.NextPromptCustomModel != updated.NextPromptCustomModel ||
			patch.NextPromptCustomAPIKey != nil
		if (prev.NextPromptEnabled && !updated.NextPromptEnabled) || nextPromptEngineChanged {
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

		status := p.buildAIAssistStatus(r)
		testPassed := true
		if patch.TestConnection != nil && *patch.TestConnection {
			tCtx, cancel := context.WithTimeout(r.Context(), 16*time.Second)
			start := time.Now()
			isNextPromptTest := patch.TestTarget != nil && strings.EqualFold(strings.TrimSpace(*patch.TestTarget), "next_prompt")
			var (
				reply     string
				usedModel AIAssistModelInfo
				testErr   error
			)
			redactKey := updatedKey
			if isNextPromptTest {
				if _, npSecret, _, _, _, _ := p.activeCustomNextPromptConfig(); npSecret != "" {
					redactKey = npSecret
				}
				reply, usedModel, testErr = p.TestNextPromptConnectionForLang(tCtx, r.Host, uiLang)
			} else {
				reply, usedModel, testErr = p.TestAIAssistConnectionForLang(tCtx, r.Host, uiLang)
			}
			elapsedMs := time.Since(start).Milliseconds()
			cancel()
			ok := testErr == nil
			testPassed = ok
			status.TestOK = &ok
			status.TestLatencyMs = elapsedMs
			if testErr != nil {
				status.TestMessage = redactCustomAIAssistError(testErr, redactKey)
			} else {
				preview := strings.TrimSpace(reply)
				if len([]rune(preview)) > 48 {
					preview = string([]rune(preview)[:48]) + "..."
				}
				status.TestMessage = usedModel.Name + " · " + preview
			}
		}

		// Only wake background translation streams after connection test passes (or when test was not requested).
		if prev.TitleTranslateLang != updated.TitleTranslateLang || (engineChanged && testPassed) {
			p.clearTitleTranslateBackoff()
			p.clearLiveTextTranslateBackoff()
		}
		if prev.TitleTranslateEnabled != updated.TitleTranslateEnabled ||
			prev.TitleTranslateLang != updated.TitleTranslateLang ||
			(engineChanged && testPassed) {
			p.invalidateEnrichedListCache()
		}
		if prev.StepPlanTranslateEnabled != updated.StepPlanTranslateEnabled ||
			prev.FocusTranslateEnabled != updated.FocusTranslateEnabled ||
			prev.ChapterTitleTranslateEnabled != updated.ChapterTitleTranslateEnabled ||
			prev.SwarmTranslateEnabled != updated.SwarmTranslateEnabled ||
			prev.TitleTranslateLang != updated.TitleTranslateLang ||
			(engineChanged && testPassed) {
			p.liveTextTranslator.BumpPrefsVersion()
			p.notifyAllStreamTouch()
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
