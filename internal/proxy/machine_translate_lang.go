package proxy

import (
	"errors"
	"fmt"
	"strings"

	"antigravity-mobile/internal/i18n"
)

const (
	engineBing     = "bing_translate"
	engineGoogle   = "google_translate"
	engineDeepL    = "deepl"
	engineDeepLX   = "deeplx"
	engineLibre    = "libretranslate"
	engineYoudao   = "youdao"
	engineOpenAIMT = "openai_mt"

	credentialFormatAppKeySecret = "app_key_secret"

	translationProtocolAuto          = ""
	translationProtocolMinimalPrompt = "minimal_prompt"
	translationProtocolDirectMT      = "direct_mt"
	translationProtocolChatJSON      = "chat_json"

	providerCategoryMachineFree = "machine_free"
	providerCategoryMachineAPI  = "machine_api"
	providerCategoryDedicatedMT = "dedicated_mt"
	providerCategoryLLM         = "llm"
)

var machineNames = map[string]string{
	engineBing:     "Bing Translate",
	engineGoogle:   "Google Translate",
	engineDeepL:    "DeepL",
	engineDeepLX:   "DeepLX",
	engineLibre:    "LibreTranslate",
	engineYoudao:   "Youdao Translate",
	engineOpenAIMT: "OpenAI-Compatible MT",
}

var errMachineLLM = errors.New("machine translation cannot run language model requests")

func isMachineMode(mode string) bool    { return machineNames[mode] != "" }
func isFreeMachine(mode string) bool    { return mode == engineBing || mode == engineGoogle }
func isYoudaoMode(mode string) bool     { return mode == engineYoudao }
func isOpenAIMTMode(mode string) bool   { return mode == engineOpenAIMT }
func machineUsesModel(mode string) bool { return mode == engineOpenAIMT }

// parseYoudaoCredentials parses the packed "<appKey>:<appSecret>" credential stored in the
// per-origin secret slot. Both parts must be non-empty and free of whitespace or control chars.
func parseYoudaoCredentials(raw string) (appKey, appSecret string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", false
	}
	left, right, found := strings.Cut(trimmed, ":")
	if !found {
		left, right, found = strings.Cut(trimmed, "：")
	}
	if !found {
		return "", "", false
	}
	appKey = strings.TrimSpace(left)
	appSecret = strings.TrimSpace(right)
	if appKey == "" || appSecret == "" {
		return "", "", false
	}
	if strings.ContainsAny(appKey, " \t\r\n:：") || strings.ContainsAny(appSecret, " \t\r\n") {
		return "", "", false
	}
	return appKey, appSecret, true
}

// maskYoudaoCredential returns a masked preview of AppKey only, never exposing any character of AppSecret.
func maskYoudaoCredential(raw string) string {
	appKey, _, ok := parseYoudaoCredentials(raw)
	if !ok {
		return maskSecretAPIKey(raw)
	}
	runes := []rune(appKey)
	n := len(runes)
	if n <= 4 {
		return "••••••••"
	}
	if n <= 8 {
		return string(runes[:2]) + "••••" + string(runes[n-2:])
	}
	return string(runes[:4]) + "••••" + string(runes[n-4:])
}

func youdaoLocalizedName(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.youdao_translate")
}
func hasTranslateProfile(mode string) bool {
	return isCustomAIAssistMode(mode) || (isMachineMode(mode) && !isFreeMachine(mode))
}

func normalizeTranslationProtocol(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return translationProtocolAuto, true
	case translationProtocolMinimalPrompt:
		return translationProtocolMinimalPrompt, true
	case translationProtocolDirectMT:
		return translationProtocolDirectMT, true
	case translationProtocolChatJSON:
		return translationProtocolChatJSON, true
	default:
		return "", false
	}
}

func isBuiltInDirectMTModelID(modelID string) bool {
	m := strings.ToLower(strings.TrimSpace(modelID))
	if idx := strings.LastIndexByte(m, '/'); idx >= 0 && idx+1 < len(m) {
		m = m[idx+1:]
	}
	return m == "hy-mt2-dev" || m == "hy-mt2-general"
}

func isZhOrEnTargetLang(targetLang string) bool {
	base := strings.ToLower(strings.TrimSpace(targetLang))
	if idx := strings.IndexByte(base, '-'); idx > 0 {
		base = base[:idx]
	}
	return base == "zh" || base == "en"
}

func openAIMTLocalizedName(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.openai_compatible_mt")
}

func machineProviderCategory(mode string) string {
	switch mode {
	case engineBing, engineGoogle:
		return providerCategoryMachineFree
	case engineOpenAIMT:
		return providerCategoryDedicatedMT
	case engineDeepL, engineDeepLX, engineLibre, engineYoudao:
		return providerCategoryMachineAPI
	default:
		return providerCategoryLLM
	}
}

func machineProvider(mode, lang string) AIAssistProviderSpec {
	if mode == engineOpenAIMT {
		return AIAssistProviderSpec{
			ID:                 mode,
			Name:               openAIMTLocalizedName(lang),
			Category:           providerCategoryDedicatedMT,
			KeyPlaceholder:     "sk-...",
			RecommendedModels:  []string{"hy-mt2-dev", "HY-MT1.5-7B", "qwen-mt-turbo", "translategemma:4b"},
			SupportsModelFetch: true,
			RequiresAPIKey:     false,
			TranslationOnly:    new(true),
			UsesModel:          new(true),
			UsesBaseURL:        new(true),
			AcceptsAPIKey:      new(true),
			Notice:             i18n.CatFor(lang, "proxy.machine_translate_lang.note_dedicated_mt_routes_to_openai_c"),
		}
	}
	if mode == engineYoudao {
		return AIAssistProviderSpec{
			ID:               mode,
			Name:             youdaoLocalizedName(lang),
			Category:         providerCategoryMachineAPI,
			DefaultBaseURL:   machineBaseURL(mode, "", ""),
			KeyPlaceholder:   "AppKey:AppSecret",
			CredentialFormat: credentialFormatAppKeySecret,
			RequiresAPIKey:   true,
			TranslationOnly:  new(true),
			UsesModel:        new(false),
			UsesBaseURL:      new(true),
			AcceptsAPIKey:    new(true),
			Notice:           i18n.CatFor(lang, "proxy.machine_translate_lang.uses_youdao_cloud_text_translation_a"),
		}
	}
	spec := AIAssistProviderSpec{
		ID:              mode,
		Name:            machineNames[mode],
		Category:        machineProviderCategory(mode),
		TranslationOnly: new(true),
		UsesModel:       new(false),
		UsesBaseURL:     new(!isFreeMachine(mode)),
		AcceptsAPIKey:   new(!isFreeMachine(mode)),
		RequiresAPIKey:  mode == engineDeepL,
		DefaultBaseURL:  machineBaseURL(mode, "", ""),
	}
	if isFreeMachine(mode) {
		spec.Notice = i18n.CatFor(lang, "proxy.machine_translate_lang.note_free_machine_translation_requir")
	}
	return spec
}

func machineBaseURL(mode, base, key string) string {
	if isFreeMachine(mode) {
		return ""
	}
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base != "" {
		switch mode {
		case engineDeepL:
			if trimmed, ok := strings.CutSuffix(base, "/v2/translate"); ok {
				return trimmed
			}
			return strings.TrimSuffix(base, "/v2")
		case engineLibre:
			return strings.TrimSuffix(base, "/translate")
		}
		return base
	}
	switch mode {
	case engineDeepL:
		if strings.HasSuffix(key, ":fx") {
			return "https://api-free.deepl.com"
		}
		return "https://api.deepl.com"
	case engineLibre:
		return "https://libretranslate.com"
	case engineYoudao:
		return "https://openapi.youdao.com"
	}
	return ""
}

type translationSnapshot struct {
	mode, base, key, model, protocol, lang, langName string
	titleEnabled                                     bool
	version                                          uint64
}

func (p *Proxy) translationSnapshot() translationSnapshot {
	if p == nil {
		return translationSnapshot{}
	}
	store := &p.aiAssistPrefs
	store.mu.Lock()
	defer store.mu.Unlock()
	store.ensureLoadedLocked()
	trMode := normalizeTranslateEngineMode(store.prefs.TranslateEngineMode)
	var mode, base, model, key string
	if trMode == "" {
		mode = normalizeAIAssistEngineMode(store.prefs.EngineMode)
		base = store.prefs.CustomBaseURL
		model = store.prefs.CustomModel
		key = store.activePrimaryKeyLocked()
	} else {
		mode = trMode
		base = store.prefs.TranslateCustomBaseURL
		model = store.prefs.TranslateCustomModel
		key = store.activeTranslateKeyLocked()
	}
	protocol, _ := normalizeTranslationProtocol(store.prefs.TranslationProtocol)
	return translationSnapshot{
		mode: mode, base: base, key: key, model: model, protocol: protocol,
		lang: store.prefs.TitleTranslateLang, langName: store.prefs.TitleTranslateLangName,
		titleEnabled: store.prefs.TitleTranslateEnabled, version: store.translateVersion.Load(),
	}
}

func (snap translationSnapshot) current(p *Proxy) bool {
	return snap.version == p.aiAssistPrefs.translateVersion.Load()
}
func (snap translationSnapshot) IsMachine() bool { return isMachineMode(snap.mode) }

// effectiveOpenAIMTProtocol returns the wire protocol ("direct_mt" or "minimal_prompt")
// when this snapshot should execute via the dedicated OpenAI-compatible MT pipeline,
// or "" when it should remain on the standard chat/JSON LLM pipeline.
func (snap translationSnapshot) effectiveOpenAIMTProtocol(targetLang string) string {
	switch snap.mode {
	case engineOpenAIMT:
		switch snap.protocol {
		case translationProtocolDirectMT:
			return translationProtocolDirectMT
		case translationProtocolMinimalPrompt:
			return translationProtocolMinimalPrompt
		default:
			if isBuiltInDirectMTModelID(snap.model) && isZhOrEnTargetLang(targetLang) {
				return translationProtocolDirectMT
			}
			return translationProtocolMinimalPrompt
		}
	case AIAssistEngineOpenAI:
		switch snap.protocol {
		case translationProtocolChatJSON:
			return ""
		case translationProtocolDirectMT:
			return translationProtocolDirectMT
		case translationProtocolMinimalPrompt:
			return translationProtocolMinimalPrompt
		default:
			if isBuiltInDirectMTModelID(snap.model) && isZhOrEnTargetLang(targetLang) {
				return translationProtocolDirectMT
			}
			return ""
		}
	default:
		return ""
	}
}

// UsesMachineRoute reports whether this translation snapshot should execute through the
// unified machine-translation pipeline (native MT providers, dedicated openai_mt channel,
// or backwards-compatible direct_mt/minimal_prompt protocol overrides on OpenAI endpoints).
func (snap translationSnapshot) UsesMachineRoute(targetLang string) bool {
	return snap.IsMachine() || snap.effectiveOpenAIMTProtocol(targetLang) != ""
}

// machineRouteSnapshot returns a snapshot ready for p.translateMachine, preserving the
// resolved base URL, model, key, and OpenAI MT wire protocol for legacy OpenAI compat overrides.
func (snap translationSnapshot) machineRouteSnapshot(targetLang string) translationSnapshot {
	if snap.IsMachine() {
		return snap
	}
	if proto := snap.effectiveOpenAIMTProtocol(targetLang); proto != "" {
		routed := snap
		routed.mode = engineOpenAIMT
		routed.protocol = proto
		if strings.TrimSpace(routed.base) == "" {
			routed.base = defaultBaseURLForAIAssistMode(AIAssistEngineOpenAI)
		}
		if strings.TrimSpace(routed.model) == "" {
			routed.model = "gpt-6-luna"
		}
		return routed
	}
	return snap
}

func machineLanguage(mode, lang string) (string, error) {
	if isMachineMode(mode) {
		switch lang {
		case "zh-Hans", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms":
			switch mode {
			case engineOpenAIMT:
				return lang, nil
			case engineBing:
				if lang == "pt-BR" {
					return "pt", nil
				}
			case engineGoogle:
				if lang == "zh-Hans" {
					return "zh-CN", nil
				}
				if lang == "zh-Hant" {
					return "zh-TW", nil
				}
			case engineDeepL, engineDeepLX:
				if mode == engineDeepLX && lang == "th" {
					return "", mtUnsupportedLangError{provider: "DeepLX", lang: "th"}
				}
				if lang == "en" {
					return "EN-US", nil
				}
				return strings.ToUpper(lang), nil
			case engineLibre:
				switch lang {
				case "zh-Hans":
					return "zh", nil
				case "zh-Hant":
					return "zt", nil
				case "pt-BR":
					return "pb", nil
				}
			case engineYoudao:
				switch lang {
				case "zh-Hans":
					return "zh-CHS", nil
				case "zh-Hant":
					return "zh-CHT", nil
				case "pt-BR":
					return "pt", nil
				}
			}
			return lang, nil
		}
	}
	return "", fmt.Errorf("unsupported translation target %q for %s", lang, mode)
}

func openAIMTRequiresBaseURLError(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.openai_compatible_mt_requires_a_base")
}

func openAIMTRequiresModelIDError(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.openai_compatible_mt_requires_a_mode")
}

func deepLXRequiresBaseURLError(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.deeplx_requires_a_base_url")
}

func deepLRequiresAPIKeyError(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.deepl_requires_an_api_key")
}

func youdaoRequiresCredentialsError(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.youdao_translate_requires_both_app_i")
}

func machineTranslateOnlyError(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.machine_translation_engines_are_only")
}

func noTranslationReturnedError(lang string) string {
	return i18n.CatFor(lang, "proxy.machine_translate_lang.no_translation_returned")
}
