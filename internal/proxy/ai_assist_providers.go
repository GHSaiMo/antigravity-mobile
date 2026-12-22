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
			Name:           i18n.T20For(lang, "OpenAI 兼容接口", "OpenAI 相容介面", "OpenAI-Compatible API", "OpenAI 互換 API", "OpenAI Uyumlu API", "API tương thích OpenAI", "OpenAI 호환 API", "API compatível com OpenAI", "OpenAI-совместимый API", "API compatible con OpenAI", "OpenAI-kompatible API", "API compatible OpenAI", "API Kompatibel OpenAI", "API ที่เข้ากันได้กับ OpenAI", "API compatibile con OpenAI", "API zgodne z OpenAI", "واجهة API متوافقة مع OpenAI", "API, сумісний з OpenAI", "API תואם OpenAI", "API Serasi OpenAI"),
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
			Name:           i18n.T20For(lang, "Gemini 官方 API", "Gemini 官方 API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "API Google Gemini", "Google Gemini API", "Google Gemini API", "API Google Gemini", "Google Gemini API", "Google Gemini API", "Google Gemini API", "Google Gemini API", "API Google Gemini"),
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
			Name:               i18n.T20For(lang, "Antigravity 内置", "Antigravity 內建", "Antigravity Built-in", "Antigravity 内蔵", "Antigravity Dahili", "Antigravity tích hợp", "Antigravity 기본 내장", "Antigravity Integrado", "Встроенный Antigravity", "Antigravity integrado", "Antigravity (integriert)", "Antigravity intégré", "Antigravity Bawaan", "Antigravity ในตัว", "Antigravity integrato", "Antigravity (wbudowany)", "Antigravity المدمج", "Вбудований Antigravity", "Antigravity מובנה", "Antigravity Terbina Dalam"),
			Category:           providerCategoryLLM,
			DefaultModel:       "gemini-3.5-flash-lite",
			SupportsModelFetch: false,
			RequiresAPIKey:     false,
			Notice: i18n.T20For(lang,
				"说明：Antigravity 内置引擎通过本地 language_server 的 GetModelResponse RPC 调用轻量模型执行翻译/推理，会消耗少量 Antigravity 订阅额度。如果您担心额度或账号风控风险，建议选择 OpenAI 兼容、Gemini 或 Anthropic 等自定义推理/翻译引擎。",
				"說明：Antigravity 內建引擎透過本機 language_server 的 GetModelResponse RPC 呼叫輕量模型執行翻譯／推理，會消耗少量 Antigravity 訂閱額度。如果您擔心額度或帳號風控風險，建議選擇 OpenAI 相容、Gemini 或 Anthropic 等自訂推理／翻譯引擎。",
				"Note: Antigravity Built-in calls a lightweight model via the local language_server GetModelResponse RPC and consumes a small amount of your Antigravity subscription quota. If you are concerned about quota usage or account risk, choose a custom inference/translation engine (OpenAI-compatible, Gemini, or Anthropic).",
				"注意：Antigravity 内蔵エンジンはローカル language_server の GetModelResponse RPC を通じて軽量モデルを呼び出し、Antigravity サブスクリプション枠を少量消費します。枠消費やアカウントリスクが気になる場合は、OpenAI 互換・Gemini・Anthropic などのカスタム推論／翻訳エンジンをご利用ください。",
				"Not: Antigravity Dahili motoru, yerel language_server üzerindeki GetModelResponse RPC çağrısıyla hafif bir model kullanır ve Antigravity abonelik kotanızdan az miktarda tüketir. Kota tüketimi veya hesap riski konusunda endişeliyseniz OpenAI uyumlu, Gemini veya Anthropic gibi özel bir çıkarım/çeviri motoru seçebilirsiniz.",
				"Lưu ý: Antigravity tích hợp gọi mô hình gọn nhẹ qua RPC GetModelResponse của language_server cục bộ và tiêu thụ một phần nhỏ hạn mức gói Antigravity. Nếu bạn lo ngại mức tiêu thụ hạn mức hoặc rủi ro tài khoản, hãy chọn động cơ suy luận/dịch tùy chỉnh (tương thích OpenAI, Gemini hoặc Anthropic).",
				"안내: Antigravity 기본 내장 엔진은 로컬 language_server의 GetModelResponse RPC를 통해 경량 모델을 호출하며 Antigravity 구독 할당량을 소량 사용합니다. 할당량 소모나 계정 리스크가 우려되면 OpenAI 호환, Gemini 또는 Anthropic 등 사용자 지정 추론/번역 엔진을 선택하세요.",
				"Nota: O motor integrado do Antigravity chama um modelo leve via RPC GetModelResponse do language_server local e consome uma pequena parte da sua cota Antigravity. Se preferir evitar uso de cota ou risco à conta, escolha um motor personalizado (compatível com OpenAI, Gemini ou Anthropic).",
				"Примечание: встроенный движок Antigravity вызывает лёгкую модель через локальный RPC GetModelResponse процесса language_server и расходует небольшой объём квоты вашей подписки Antigravity. Если вы хотите избежать расхода квоты или дополнительных рисков для учётной записи, выберите собственный движок вывода/перевода (OpenAI-совместимый, Gemini или Anthropic).",
				"Nota: el motor integrado de Antigravity llama a un modelo ligero mediante el RPC GetModelResponse del language_server local y consume una pequeña parte de la cuota de tu suscripción de Antigravity. Si prefieres evitar consumo de cuota o riesgos para tu cuenta, elige un motor personalizado de inferencia/traducción (compatible con OpenAI, Gemini o Anthropic).",
				"Hinweis: Die integrierte Antigravity-Engine ruft über den lokalen GetModelResponse-RPC des language_server ein leichtgewichtiges Modell auf und verbraucht einen kleinen Teil deines Antigravity-Kontingents. Wenn du Kontingentverbrauch oder Kontorisiken vermeiden möchtest, wähle eine eigene Inferenz-/Übersetzungs-Engine (OpenAI-kompatibel, Gemini oder Anthropic).",
				"Remarque : le moteur intégré d'Antigravity appelle un modèle léger via le RPC local GetModelResponse du language_server et consomme une petite part de votre quota Antigravity. Pour préserver votre quota ou limiter les risques liés au compte, choisissez un moteur d'inférence/traduction personnalisé (compatible OpenAI, Gemini ou Anthropic).",
				"Catatan: Mesin bawaan Antigravity memanggil model ringan melalui RPC GetModelResponse pada language_server lokal dan memakai sedikit kuota langganan Antigravity Anda. Jika Anda khawatir soal pemakaian kuota atau risiko akun, pilih mesin inferensi/terjemahan kustom (kompatibel OpenAI, Gemini, atau Anthropic).",
				"หมายเหตุ: เอนจินในตัวของ Antigravity เรียกใช้โมเดลขนาดเล็กผ่าน GetModelResponse RPC ของ language_server ในเครื่อง ซึ่งจะใช้โควตาแผน Antigravity ของคุณเล็กน้อย หากกังวลเรื่องโควตาหรือความเสี่ยงบัญชี แนะนำให้เลือกเอนจินแปล/ประมวลผลแบบกำหนดเอง (ที่เข้ากันได้กับ OpenAI, Gemini หรือ Anthropic)",
				"Nota: il motore integrato di Antigravity richiama un modello leggero tramite la RPC locale GetModelResponse di language_server e consuma una piccola parte della tua quota Antigravity. Se desideri preservare la quota o limitare i rischi per l'account, scegli un motore di inferenza/traduzione personalizzato (compatibile con OpenAI, Gemini o Anthropic).",
				"Uwaga: wbudowany silnik Antigravity wywołuje lekki model przez lokalne RPC GetModelResponse w language_server i zużywa niewielką część limitu subskrypcji Antigravity. Jeśli wolisz oszczędzać limit lub ograniczyć ryzyko dla konta, wybierz własny silnik wnioskowania/tłumaczenia (zgodny z OpenAI, Gemini lub Anthropic).",
				"ملاحظة: يستدعي محرك Antigravity المدمج نموذجًا خفيفًا عبر GetModelResponse RPC في language_server المحلي ويستهلك قدرًا يسيرًا من حصة اشتراك Antigravity. إذا كنت تقلق بشأن استهلاك الحصة أو مخاطر الحساب، اختر محرك استدلال/ترجمة مخصصًا (متوافق مع OpenAI أو Gemini أو Anthropic).",
				"Примітка: вбудований рушій Antigravity викликає легку модель через локальний RPC GetModelResponse у language_server і витрачає невелику частину квоти підписки Antigravity. Якщо ви хочете заощадити квоту або зменшити ризик для облікового запису, виберіть власний рушій інференсу/перекладу (сумісний з OpenAI, Gemini або Anthropic).",
				"הערה: המנוע המובנה של Antigravity מפעיל מודל קל דרך ה-RPC המקומי GetModelResponse ב-language_server וצורך חלק קטן ממכסת המנוי שלך ב-Antigravity. אם ברצונך לשמור על המכסה או לצמצם סיכון לחשבון, בחר מנוע הסקה/תרגום מותאם אישית (תואם OpenAI, Gemini או Anthropic).",
				"Nota: Enjin Terbina Dalam Antigravity memanggil model ringan melalui RPC GetModelResponse setempat pada language_server dan menggunakan sedikit kuota langganan Antigravity anda. Jika anda ingin menjimatkan kuota atau mengurangkan risiko akaun, pilih enjin inferens/terjemahan tersuai (serasi OpenAI, Gemini atau Anthropic).",
			),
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
			Error:  i18n.T20For(uiLang, "请先选择外部 API 引擎", "請先選擇外部 API 引擎", "Please select an external API provider first", "先に外部 API プロバイダーを選択してください", "Lütfen önce harici bir API sağlayıcısı seçin", "Vui lòng chọn nhà cung cấp API bên ngoài trước", "먼저 외부 API 제공자를 선택하세요", "Selecione primeiro um provedor de API externo", "Сначала выберите внешнего поставщика API", "Primero selecciona un proveedor de API externo", "Bitte wähle zuerst einen externen API-Anbieter aus", "Veuillez d'abord sélectionner un fournisseur d'API externe", "Silakan pilih penyedia API eksternal terlebih dahulu", "โปรดเลือกผู้ให้บริการ API ภายนอกก่อน", "Seleziona prima un provider API esterno", "Najpierw wybierz zewnętrznego dostawcę API", "يرجى اختيار مزود API خارجي أولًا", "Спочатку виберіть зовнішнього постачальника API", "יש לבחור תחילה ספק API חיצוני", "Sila pilih pembekal API luaran terlebih dahulu"),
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
			Error:  i18n.T20For(uiLang, "该域名尚未保存 API Key，请先输入 API Key", "此網域尚未儲存 API Key，請先輸入 API Key", "No saved API key for this host. Please enter an API key first", "このホストには保存済み API Key がありません。先に API Key を入力してください", "Bu ana bilgisayar için kayıtlı API Key yok. Lütfen önce bir API Key girin", "Chưa có API Key được lưu cho máy chủ này. Vui lòng nhập API Key trước", "이 호스트에 저장된 API 키가 없습니다. 먼저 API 키를 입력하세요", "Nenhuma chave de API salva para este host. Digite uma chave de API primeiro", "Для этого хоста нет сохранённого API-ключа. Сначала введите API-ключ", "No hay ninguna clave de API guardada para este host. Ingresa una clave de API primero", "Für diesen Host ist kein API-Schlüssel gespeichert. Bitte gib zuerst einen API-Schlüssel ein", "Aucune clé API enregistrée pour cet hôte. Veuillez d'abord saisir une clé API", "Belum ada API Key tersimpan untuk host ini. Masukkan API Key terlebih dahulu", "ยังไม่มี API Key ที่บันทึกไว้สำหรับโฮสต์นี้ โปรดกรอก API Key ก่อน", "Nessuna chiave API salvata per questo host. Inserisci prima una chiave API", "Brak zapisanego klucza API dla tego hosta. Najpierw wpisz klucz API", "لا يوجد API Key محفوظ لهذا المضيف. يرجى إدخال API Key أولًا", "Для цього хоста немає збереженого API Key. Спочатку введіть API Key", "אין מפתח API שמור עבור מארח זה. יש להזין מפתח API תחילה", "Tiada kunci API disimpan untuk hos ini. Sila masukkan kunci API terlebih dahulu"),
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
