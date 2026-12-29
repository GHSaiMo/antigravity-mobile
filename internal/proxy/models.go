package proxy

import (
	"antigravity-mobile/internal/cockpit"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 动态模型列表。
//
// language_server 的 GetAvailableModels 返回当前账号可用的全部模型（含内部占位、已改名的旧 id）。
// 过去网关用两张手写表（modelEnumMap / enumToCanonicalMap）做 id ↔ 枚举映射，官方一换模型就过期。
// 这里把实时列表缓存成注册表：
//   - /gateway/models 给客户端「默认模型」选择用，只返回去重后的推荐模型，按 Gemini / Claude 分组；
//   - resolveModelEnum 优先用实时列表把 id 解析成枚举，canonicalModelName 在静态表未命中时用它反查，
//     所以新模型无需改代码即可被选择、发送和在界面上显示。

const (
	liveModelsTTL     = 5 * time.Minute
	liveModelsTimeout = 4 * time.Second
	liveModelsRetry   = 30 * time.Second // 失败后至少间隔多久再试，避免每条消息都等 4 秒超时
)

// ModelOption is one selectable model as exposed to clients.
type ModelOption struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Provider       string `json:"provider"`            // "gemini" | "claude" | "orchestrator" | "other"
	QuotaPool      string `json:"quotaPool,omitempty"` // optional underlying quota pool for orchestrator rows ("claude" | "gemini")
	Enum           string `json:"enum,omitempty"`
	SupportsImages bool   `json:"supportsImages,omitempty"`
	Thinking       bool   `json:"thinking,omitempty"`
	Tag            string `json:"tag,omitempty"`
	MaxTokens      int64  `json:"maxTokens,omitempty"`
}

// ModelsResponse is the response of /gateway/models.
type ModelsResponse struct {
	Models []ModelOption `json:"models"`
	// Defaults are the gateway's suggested defaults per provider; clients may override them in settings.
	Defaults map[string]string `json:"defaults"`
	// Live is false when the list is a built-in fallback because language_server could not be queried.
	Live bool `json:"live"`
	// DesktopActiveModel is the canonical model ID currently selected in the desktop Antigravity client.
	DesktopActiveModel     string `json:"desktopActiveModel,omitempty"`
	DesktopActiveModelName string `json:"desktopActiveModelName,omitempty"`
	// AccountEmail is the currently active Antigravity account email (normalized lowercase), when known.
	AccountEmail string `json:"accountEmail,omitempty"`
	// ModelPreferences carries the gateway-persisted favorite primary/secondary models for the active account.
	ModelPreferences *ModelPreferencesResponse `json:"modelPreferences,omitempty"`
	// OrchestratorExecutorModel is the canonical model ID mapped from Antigravity Desktop's
	// global userSettings.orchestratorExecutorModel in ~/.gemini/config/config.json ("" = Auto/Default).
	OrchestratorExecutorModel string `json:"orchestratorExecutorModel,omitempty"`
	// OrchestratorExecutorOptions lists all effort tiers of valid Orchestrator executor families
	// reported by Mendel ("orchestrator-model-roles") when the active account has Orchestrator access.
	OrchestratorExecutorOptions []ModelOption `json:"orchestratorExecutorOptions,omitempty"`
}

// 兜底默认值候选（按优先级排列）：实时列表里存在时才会被采用。
var preferredDefaults = map[string][]string{
	"gemini": {"gemini-4-neon-high", "gemini-helium-high", "gemini-4-hydrogen-high", "gemini-4-carbon-high", "gemini-3.8-flash-high", "gemini-4-argon-high"},
	"claude": {"claude-opus-4-6-thinking", "claude-opus-5-5-high"},
	"orchestrator": {
		"gemini-pro-orchestrator-neon-high",
		"gemini-pro-orchestrator-neon",
		"gemini-pro-orchestrator-carbon-high",
		"gemini-pro-orchestrator-high",
		"gemini-pro-orchestrator",
		"gemini-pro-orchestrator-argon-high",
		"gemini-pro-orchestrator-argon",
	},
}

// fallbackModels is used until the first successful query, or when language_server is unreachable.
var fallbackModels = []ModelOption{
	{ID: "gemini-4-neon-xhigh", Name: "Gemini 4 Neon (XHigh)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M535", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-neon-high", Name: "Gemini 4 Neon (High)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M532", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-neon-medium", Name: "Gemini 4 Neon (Medium)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M533", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-neon-low", Name: "Gemini 4 Neon (Low)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M534", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-hydrogen-xhigh", Name: "Gemini 4 Hydrogen (XHigh)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M528", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-hydrogen-high", Name: "Gemini 4 Hydrogen (High)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M525", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-hydrogen-medium", Name: "Gemini 4 Hydrogen (Medium)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M526", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (Low)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M527", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-carbon-high", Name: "Gemini 4 Carbon (High)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M427", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-carbon-medium", Name: "Gemini 4 Carbon (Medium)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M437", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-carbon-low", Name: "Gemini 4 Carbon (Low)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M438", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-argon-high", Name: "Gemini 4 Argon (High)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M417", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-argon-medium", Name: "Gemini 4 Argon (Medium)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M418", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-4-argon-low", Name: "Gemini 4 Argon (Low)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M419", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-3.8-flash-high", Name: "Gemini 3.8 Flash (High)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M318", SupportsImages: true, Thinking: true},
	{ID: "gemini-3.8-flash-medium", Name: "Gemini 3.8 Flash (Medium)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M319", SupportsImages: true, Thinking: true},
	{ID: "gemini-3.8-flash-low", Name: "Gemini 3.8 Flash (Low)", Provider: "gemini", Enum: "MODEL_PLACEHOLDER_M320", SupportsImages: true, Thinking: true},
	{ID: "claude-opus-5-5-high", Name: "Claude Opus 5.5 (High)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M402", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "claude-opus-5-5-medium", Name: "Claude Opus 5.5 (Medium)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M401", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "claude-opus-5-5-low", Name: "Claude Opus 5.5 (Low)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M400", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "claude-sonnet-5-5-high", Name: "Claude Sonnet 5.5 (High)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M405", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "claude-sonnet-5-5-medium", Name: "Claude Sonnet 5.5 (Medium)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M404", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "claude-sonnet-5-5-low", Name: "Claude Sonnet 5.5 (Low)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M403", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "claude-opus-4-6-thinking", Name: "Claude Opus 4.6 (Thinking)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M26", SupportsImages: true, Thinking: true},
	{ID: "claude-sonnet-4-6", Name: "Claude Sonnet 4.6 (Thinking)", Provider: "claude", Enum: "MODEL_PLACEHOLDER_M35", SupportsImages: true, Thinking: true},
	{ID: "gemini-pro-orchestrator-neon", Name: "Orchestrator (Neon)", Provider: "orchestrator", Enum: "MODEL_PLACEHOLDER_M537", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-pro-orchestrator", Name: "Orchestrator (Carbon)", Provider: "orchestrator", Enum: "MODEL_PLACEHOLDER_M667", SupportsImages: true, Thinking: true, Tag: "New"},
	{ID: "gemini-pro-orchestrator-argon", Name: "Orchestrator (Argon)", Provider: "orchestrator", Enum: "MODEL_PLACEHOLDER_M681", SupportsImages: true, Thinking: true, Tag: "New"},
}

// upstreamModel mirrors the fields of GetAvailableModels we care about.
type upstreamModel struct {
	DisplayName    string    `json:"displayName"`
	Model          string    `json:"model"`
	ModelProvider  string    `json:"modelProvider"`
	Recommended    bool      `json:"recommended"`
	IsInternal     bool      `json:"isInternal"`
	Disabled       bool      `json:"disabled"`
	SupportsImages bool      `json:"supportsImages"`
	Thinking       bool      `json:"supportsThinking"`
	TagTitle       string    `json:"tagTitle"`
	MaxTokens      flexInt64 `json:"maxTokens"`
}

// upstreamModelList is the whole GetAvailableModels payload: the model map plus the vendor's own
// picker curation (agentModelSorts) and default (defaultAgentModelId).
type upstreamModelList struct {
	Models         map[string]upstreamModel
	CuratedIDs     []string // ids of the vendor's "Recommended" agent picker, in display order
	DefaultAgentID string
}

// orchestratorRoles mirrors Antigravity's Mendel flags "enable-orchestrator-model-selection"
// and "orchestrator-model-roles".
type orchestratorRoles struct {
	Enabled       bool
	Orchestrators []string `json:"orchestrators"`
	Executors     []string `json:"executors"`
}

// orchestratorSpec binds a synthetic Orchestrator+effort model ID (such as
// "gemini-pro-orchestrator-neon-high") to the planner model enum, executor model enum,
// and anchor orchestrator enum expected by language_server.
type orchestratorSpec struct {
	ID               string
	PlannerModelID   string
	PlannerEnum      string
	ExecutionModelID string
	ExecutionEnum    string
	AnchorEnum       string
}

// modelRegistry caches the curated and the full model tables.
type modelRegistry struct {
	mu                  sync.RWMutex
	fetchedAt           time.Time     // last successful refresh
	lastAttempt         time.Time     // last refresh attempt, successful or not (failure back-off)
	inflightCh          chan struct{} // non-nil while a refresh is actively running; closed on endRefresh
	inflightStart       time.Time     // when the currently active refresh began
	generation          uint64        // incremented on invalidate() so stale refreshes never overwrite newer state
	options             []ModelOption // curated: the vendor's picker list (or a heuristic fallback)
	rawOptions          []ModelOption // pre-expansion curated options for instant in-memory orchestrator re-expansion
	officialDef         string        // vendor's defaultAgentModelId
	byID                map[string]ModelOption      // every named model, keyed by lower-case id
	byEnum              map[string]ModelOption      // enum -> preferred option (never overwritten by synthetic orchestrator specs)
	internalByID        map[string]ModelOption      // internal/non-picker models (e.g. Flash Lite) for stateless AI Assist
	unavailableIDs      map[string]bool             // lower-case IDs marked Unavailable or Disabled by upstream
	orchSpecs           map[string]orchestratorSpec // lower-case synthetic orchestrator id -> spec
	orchByPlannerEnum   map[string]string           // planner enum -> synthetic orchestrator id (for planExecute trajectory reverse-lookup)
	orchRoles           *orchestratorRoles          // Mendel orchestrator/executor roles from the last refresh
	orchExecutorOptions []ModelOption               // all effort tiers of valid executor models (empty when Orchestrator unavailable)
	lastPreferredExec   string                      // raw preferred executor enum/id used to build orchSpecs
}

var liveModels = &modelRegistry{generation: 1}

// isOrchestratorRowID matches Antigravity Desktop's tX() / language_server's isOrchestratorRowID():
// bare or prefixed Orchestrator/Coordinator anchor IDs reported in GetAvailableModels or
// GetUserStatus.userStatus.cascadeModelConfigData.clientModelConfigs.
func isOrchestratorRowID(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	return lower == "gemini-pro-coordinator" ||
		lower == "gemini-pro-orchestrator" ||
		strings.HasPrefix(lower, "gemini-pro-orchestrator-")
}

func providerOf(modelProvider, id, displayName string) string {
	lower := strings.ToLower(modelProvider + " " + id)
	nameLower := strings.ToLower(strings.TrimSpace(displayName))
	switch {
	case strings.Contains(lower, "orch") || isOrchestratorRowID(id) || strings.HasPrefix(nameLower, "orchestrator"):
		return "orchestrator"
	case strings.Contains(lower, "anthropic") || strings.Contains(lower, "claude"):
		return "claude"
	case strings.Contains(lower, "google") || strings.Contains(lower, "gemini"):
		return "gemini"
	default:
		return "other"
	}
}

func quotaPoolOf(modelProvider, id, displayName string) string {
	lower := strings.ToLower(modelProvider + " " + id + " " + displayName)
	switch {
	case strings.Contains(lower, "anthropic") ||
		strings.Contains(lower, "claude") ||
		strings.Contains(lower, "opus") ||
		strings.Contains(lower, "sonnet") ||
		strings.Contains(lower, "haiku"):
		return "claude"
	case strings.Contains(lower, "google") || strings.Contains(lower, "gemini"):
		return "gemini"
	default:
		return ""
	}
}

// isUnavailableModelTag reports the vendor's hard-unavailable label.
// Models with this tag stay resolvable by id/enum for old sessions, but are excluded from pickers.
func isUnavailableModelTag(tag string) bool {
	return strings.EqualFold(strings.TrimSpace(tag), "Unavailable")
}

// isLeavingSoon reports the vendor's deprecation warning badge ("Leaving Soon").
// Unlike "Unavailable", these models are still selectable in Antigravity Desktop until their
// sunset date (and may be the only Gemini models on Free/Jio tiers), so they stay selectable
// with the redundant badge stripped.
func isLeavingSoon(tag string) bool {
	return strings.EqualFold(strings.TrimSpace(tag), "Leaving Soon")
}

// isIgnoredModelTag reports redundant display badges (such as "Notice") that shouldn't appear in pickers.
func isIgnoredModelTag(tag string) bool {
	t := strings.TrimSpace(tag)
	return strings.EqualFold(t, "Notice") || strings.EqualFold(t, "提示") || t == "お知らせ"
}

// isRetiredEnum reports enums that language_server still lists but the gateway remaps elsewhere.
func isRetiredEnum(enum string) bool {
	return strings.HasPrefix(enum, "MODEL_GOOGLE_GEMINI_2_5_")
}

// legacyRank orders duplicate ids that share one display name: lower is preferred.
// Legacy 2.5 aliases and "-agent" aliases lose to the id that carries the real version.
func legacyRank(id string) int {
	switch {
	case strings.Contains(id, "2.5"):
		return 2
	case strings.HasSuffix(id, "-agent"):
		return 1
	default:
		return 0
	}
}

var (
	versionRe             = regexp.MustCompile(`\d+(?:\.\d+)*`)
	extraHighSuffixRe     = regexp.MustCompile(`(?i)(\(|[\s,\-·/|:]\s*)(xhigh|extra(?:[\s\-]+high)?)\)`)
	effortTokenInParen    = regexp.MustCompile(`(?i)(?:^|[\s,\-·/|:(])(ultra|max|extra[\s\-]+high|xhigh|extra|high|medium|med|low|minimal|min|none)\s*\)$`)
	trailingEffortIDRe    = regexp.MustCompile(`(?i)-(none|minimal|low|medium|high|xhigh|extra-high|max|ultra)(?:-effort)?$`)
	trailingParenEffortRe = regexp.MustCompile(`(?i)\s*\((ultra|max|extra[\s\-]+high|xhigh|extra|high|medium|med|low|minimal|min|none)\)\s*$`)
)

const (
	effortDescUltra   = 0
	effortDescMax     = 1
	effortDescXHigh   = 2
	effortDescHigh    = 3
	effortDescMedium  = 4
	effortDescLow     = 5
	effortDescMinimal = 6
	effortDescNone    = 7
)

// versionKey extracts the numeric version from a display name ("Gemini 3.8 Flash (High)" -> [3 8]).
func versionKey(name string) []int {
	m := versionRe.FindString(name)
	if m == "" {
		return nil
	}
	var out []int
	for _, part := range strings.Split(m, ".") {
		n, _ := strconv.Atoi(part)
		out = append(out, n)
	}
	return out
}

func effortOf(name string) int {
	lower := strings.ToLower(strings.TrimSpace(name))
	if m := effortTokenInParen.FindStringSubmatch(lower); len(m) == 2 {
		switch strings.ToLower(strings.TrimSpace(m[1])) {
		case "ultra":
			return effortDescUltra
		case "max":
			return effortDescMax
		case "xhigh", "extra", "extra high", "extra-high":
			return effortDescXHigh
		case "high":
			return effortDescHigh
		case "medium", "med":
			return effortDescMedium
		case "low":
			return effortDescLow
		case "minimal", "min":
			return effortDescMinimal
		case "none":
			return effortDescNone
		}
	}
	return effortDescLow
}

func isHighEffortOption(opt ModelOption) bool {
	if effortOf(opt.Name) == effortDescHigh {
		return true
	}
	lowerID := strings.ToLower(strings.TrimSpace(opt.ID))
	return strings.HasSuffix(lowerID, "-high") && !strings.HasSuffix(lowerID, "-extra-high")
}

func lessVersionDesc(a, b []int) (less, decided bool) {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] > b[i], true
		}
	}
	if len(a) != len(b) {
		return len(a) > len(b), true
	}
	return false, false
}

func normalizeModelDisplayName(name string) string {
	// Align "(Extra)" / "(Extra High)" / "(XHigh)" (including combined parens like "(Neon, Extra High)") with "(XHigh)".
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return name
	}
	return extraHighSuffixRe.ReplaceAllString(trimmed, "${1}XHigh)")
}

func isExcludedPickerModel(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	return strings.Contains(lower, "gpt-oss") || strings.HasSuffix(lower, "-disabled")
}

// buildModelTables turns raw upstream models into client options plus lookup tables.
//
// When curatedIDs (the vendor's own "Recommended" picker list) is present it decides both membership
// and order, so the phone shows exactly what the desktop app offers. Otherwise a heuristic is used:
// recommended models, de-duplicated by display name, newest version first.
func buildModelTables(raw map[string]upstreamModel, curatedIDs []string) (options []ModelOption, byID, byEnum map[string]ModelOption) {
	byID = map[string]ModelOption{}
	byEnum = map[string]ModelOption{}

	// 稳定遍历顺序，保证去重结果可复现
	ids := make([]string, 0, len(raw))
	for id := range raw {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	curatedSet := make(map[string]bool, len(curatedIDs))
	for _, cid := range curatedIDs {
		if trimmed := strings.ToLower(strings.TrimSpace(cid)); trimmed != "" {
			curatedSet[trimmed] = true
		}
	}

	bestByName := map[string]ModelOption{}
	unavailable := map[string]bool{} // 厂商标了「Unavailable」或 disabled 的模型：仍可按 id 解析（旧会话还在用），但不再提供选择
	leavingSoon := map[string]bool{} // 厂商标了「Leaving Soon」的模型：下线前仍可选，但同名去重时让位于非 Leaving Soon 版本
	candidateRank := func(id string) int {
		r := legacyRank(id)
		if leavingSoon[id] {
			r += 10
		}
		if unavailable[id] {
			r += 100
		}
		return r
	}
	for _, id := range ids {
		m := raw[id]
		if strings.HasPrefix(id, "chat_") {
			continue
		}
		isCuratedOrch := isOrchestratorRowID(id) && curatedSet[strings.ToLower(id)]
		if !isCuratedOrch && (m.DisplayName == "" || m.IsInternal) {
			continue
		}
		displayName := m.DisplayName
		if strings.TrimSpace(displayName) == "" && isCuratedOrch {
			displayName = "Orchestrator"
		}
		tag := strings.TrimSpace(m.TagTitle)
		if isUnavailableModelTag(tag) || isLeavingSoon(tag) || isIgnoredModelTag(tag) {
			tag = ""
		}
		prov := providerOf(m.ModelProvider, id, displayName)
		quotaPool := ""
		if prov == "orchestrator" {
			quotaPool = quotaPoolOf(m.ModelProvider, id, displayName)
		}
		opt := ModelOption{
			ID:             id,
			Name:           normalizeModelDisplayName(displayName),
			Provider:       prov,
			QuotaPool:      quotaPool,
			Enum:           m.Model,
			SupportsImages: m.SupportsImages,
			Thinking:       m.Thinking,
			Tag:            tag,
			MaxTokens:      int64(m.MaxTokens),
		}
		byID[strings.ToLower(id)] = opt
		if isUnavailableModelTag(m.TagTitle) || m.Disabled || strings.HasSuffix(strings.ToLower(opt.ID), "-disabled") {
			unavailable[opt.ID] = true
		}
		if isLeavingSoon(m.TagTitle) {
			leavingSoon[opt.ID] = true
		}

		if prev, ok := byEnum[opt.Enum]; !ok || candidateRank(opt.ID) < candidateRank(prev.ID) {
			if opt.Enum != "" {
				byEnum[opt.Enum] = opt
			}
		}
		// 退役的 2.5 枚举会被 normalizeLegacyEnum 改映射到别的模型，列出来只会让用户选 A 跑 B
		if !m.Recommended || isRetiredEnum(opt.Enum) || unavailable[opt.ID] || isExcludedPickerModel(opt.ID) {
			continue
		}
		if prev, ok := bestByName[opt.Name]; !ok || candidateRank(opt.ID) < candidateRank(prev.ID) {
			bestByName[opt.Name] = opt
		}
	}

	if len(curatedIDs) > 0 {
		seen := map[string]bool{}
		for _, id := range curatedIDs {
			opt, ok := byID[strings.ToLower(id)]
			if !ok || seen[opt.ID] || isRetiredEnum(opt.Enum) || unavailable[opt.ID] || isExcludedPickerModel(opt.ID) {
				continue
			}
			seen[opt.ID] = true
			options = append(options, opt)
		}
		if len(options) > 0 {
			// 厂商分组（gemini / claude / orchestrator / other），组内保持官方顺序
			rank := map[string]int{"gemini": 0, "claude": 1, "orchestrator": 2, "other": 3}
			sort.SliceStable(options, func(i, j int) bool { return rank[options[i].Provider] < rank[options[j].Provider] })
			return options, byID, byEnum
		}
	}

	for _, opt := range bestByName {
		options = append(options, opt)
	}
	rank := map[string]int{"gemini": 0, "claude": 1, "orchestrator": 2, "other": 3}
	sort.SliceStable(options, func(i, j int) bool {
		a, b := options[i], options[j]
		if a.Provider != b.Provider {
			return rank[a.Provider] < rank[b.Provider]
		}
		if less, decided := lessVersionDesc(versionKey(a.Name), versionKey(b.Name)); decided {
			return less
		}
		if ea, eb := effortOf(a.Name), effortOf(b.Name); ea != eb {
			return ea < eb
		}
		return a.Name < b.Name
	})
	return options, byID, byEnum
}

// buildAuxiliaryModelTables captures internal lightweight models (e.g. Flash Lite) and
// hard-unavailable/disabled model IDs from GetAvailableModels so stateless AI Assist never
// skips internal Flash Lite models or accidentally selects a retired/unavailable model.
func buildAuxiliaryModelTables(raw map[string]upstreamModel) (internalByID map[string]ModelOption, unavailableIDs map[string]bool) {
	internalByID = make(map[string]ModelOption)
	unavailableIDs = make(map[string]bool)
	for id, m := range raw {
		lowerID := strings.ToLower(strings.TrimSpace(id))
		if lowerID == "" {
			continue
		}
		isUnavail := isUnavailableModelTag(m.TagTitle) || m.Disabled || strings.HasSuffix(lowerID, "-disabled")
		if isUnavail {
			unavailableIDs[lowerID] = true
			continue
		}
		if m.IsInternal && strings.TrimSpace(m.Model) != "" && !strings.HasPrefix(lowerID, "chat_") {
			name := normalizeModelDisplayName(m.DisplayName)
			if name == "" {
				name = id
			}
			internalByID[lowerID] = ModelOption{
				ID:        id,
				Name:      name,
				Provider:  providerOf(m.ModelProvider, id, m.DisplayName),
				Enum:      strings.TrimSpace(m.Model),
				Thinking:  m.Thinking,
				MaxTokens: int64(m.MaxTokens),
			}
		}
	}
	return internalByID, unavailableIDs
}

func (r *modelRegistry) setAuxiliaryTablesIfGen(gen uint64, internalByID map[string]ModelOption, unavailableIDs map[string]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.generation != gen {
		return
	}
	r.internalByID = internalByID
	r.unavailableIDs = unavailableIDs
}

func (r *modelRegistry) set(options []ModelOption, byID, byEnum map[string]ModelOption, officialDefault string) {
	r.setWithOrchestrator(options, byID, byEnum, officialDefault, nil, nil)
}

func (r *modelRegistry) setWithOrchestrator(
	options []ModelOption,
	byID, byEnum map[string]ModelOption,
	officialDefault string,
	orchSpecs map[string]orchestratorSpec,
	orchByPlannerEnum map[string]string,
) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.options, r.byID, r.byEnum, r.officialDef = options, byID, byEnum, officialDefault
	r.rawOptions = nil
	r.orchSpecs = orchSpecs
	r.orchByPlannerEnum = orchByPlannerEnum
	r.orchRoles = nil
	r.orchExecutorOptions = nil
	r.lastPreferredExec = ""
	r.fetchedAt = time.Now()
}

func (r *modelRegistry) setWithOrchestratorMetaIfGen(
	gen uint64,
	options []ModelOption,
	rawOptions []ModelOption,
	byID, byEnum map[string]ModelOption,
	officialDefault string,
	orchSpecs map[string]orchestratorSpec,
	orchByPlannerEnum map[string]string,
	roles *orchestratorRoles,
	execOptions []ModelOption,
	preferredExec string,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.generation != gen {
		return false
	}
	r.options, r.byID, r.byEnum, r.officialDef = options, byID, byEnum, officialDefault
	r.rawOptions = append([]ModelOption(nil), rawOptions...)
	r.orchSpecs = orchSpecs
	r.orchByPlannerEnum = orchByPlannerEnum
	r.orchRoles = cloneOrchestratorRoles(roles)
	r.orchExecutorOptions = append([]ModelOption(nil), execOptions...)
	r.lastPreferredExec = strings.TrimSpace(preferredExec)
	r.fetchedAt = time.Now()
	return true
}

func (r *modelRegistry) setWithOrchestratorMetaAndAuxIfGen(
	gen uint64,
	options []ModelOption,
	rawOptions []ModelOption,
	byID, byEnum map[string]ModelOption,
	officialDefault string,
	orchSpecs map[string]orchestratorSpec,
	orchByPlannerEnum map[string]string,
	roles *orchestratorRoles,
	execOptions []ModelOption,
	preferredExec string,
	internalByID map[string]ModelOption,
	unavailableIDs map[string]bool,
) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.generation != gen {
		return false
	}
	r.options, r.byID, r.byEnum, r.officialDef = options, byID, byEnum, officialDefault
	r.rawOptions = append([]ModelOption(nil), rawOptions...)
	r.orchSpecs = orchSpecs
	r.orchByPlannerEnum = orchByPlannerEnum
	r.orchRoles = cloneOrchestratorRoles(roles)
	r.orchExecutorOptions = append([]ModelOption(nil), execOptions...)
	r.lastPreferredExec = strings.TrimSpace(preferredExec)
	r.internalByID = internalByID
	r.unavailableIDs = unavailableIDs
	r.fetchedAt = time.Now()
	return true
}

func (r *modelRegistry) setWithOrchestratorIfGen(
	gen uint64,
	options []ModelOption,
	byID, byEnum map[string]ModelOption,
	officialDefault string,
	orchSpecs map[string]orchestratorSpec,
	orchByPlannerEnum map[string]string,
) bool {
	return r.setWithOrchestratorMetaIfGen(gen, options, nil, byID, byEnum, officialDefault, orchSpecs, orchByPlannerEnum, nil, nil, "")
}

func cloneOrchestratorRoles(roles *orchestratorRoles) *orchestratorRoles {
	if roles == nil {
		return nil
	}
	return &orchestratorRoles{
		Enabled:       roles.Enabled,
		Orchestrators: append([]string(nil), roles.Orchestrators...),
		Executors:     append([]string(nil), roles.Executors...),
	}
}

// invalidate drops cached picker options and freshness timestamps so the next query
// fetches the newly active account's models instead of serving a stale 5-minute cache.
// Existing byID/byEnum/orchSpecs entries remain as lookup fallback until the fresh fetch lands.
// Returns the new generation token used to reject obsolete in-flight writes.
func (r *modelRegistry) invalidate() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.options = nil
	r.rawOptions = nil
	r.officialDef = ""
	r.internalByID = nil
	r.unavailableIDs = nil
	r.orchRoles = nil
	r.orchExecutorOptions = nil
	r.lastPreferredExec = ""
	r.fetchedAt = time.Time{}
	r.lastAttempt = time.Time{}
	r.generation++
	return r.generation
}

func (r *modelRegistry) currentPreferredExec() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.lastPreferredExec
}

// reapplyOrchestratorExecutor recomputes orchSpecs in-memory using the cached rawOptions and
// Mendel roles whenever userSettings.orchestratorExecutorModel changes (via mobile Settings or
// desktop Antigravity). Returns false if rawOptions/roles are not yet cached.
func (r *modelRegistry) reapplyOrchestratorExecutor(preferredExec string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	trimmed := strings.TrimSpace(preferredExec)
	if len(r.rawOptions) == 0 || r.orchRoles == nil {
		r.lastPreferredExec = trimmed
		return false
	}
	rawCopy := append([]ModelOption(nil), r.rawOptions...)
	byIDCopy := make(map[string]ModelOption, len(r.byID))
	for k, v := range r.byID {
		if v.Provider == "orchestrator" && v.Enum == "" {
			continue
		}
		byIDCopy[k] = v
	}
	merged, orchSpecs, orchByPlannerEnum := expandOrchestratorOptions(rawCopy, byIDCopy, r.orchRoles, trimmed)
	r.options = merged
	r.byID = byIDCopy
	r.orchSpecs = orchSpecs
	r.orchByPlannerEnum = orchByPlannerEnum
	r.lastPreferredExec = trimmed
	return true
}

// resolveOrchestratorExecutorModelID converts a stored enum or model ID (e.g. from
// ~/.gemini/config/config.json userSettings.orchestratorExecutorModel) into a canonical model ID.
// Returns "" when unset or MODEL_UNSPECIFIED.
func (r *modelRegistry) resolveOrchestratorExecutorModelID(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" || strings.EqualFold(val, "MODEL_UNSPECIFIED") || strings.EqualFold(val, "auto") || strings.EqualFold(val, "default") {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.orchExecutorOptions) > 0 {
		for _, opt := range r.orchExecutorOptions {
			if strings.EqualFold(opt.ID, val) || (opt.Enum != "" && strings.EqualFold(opt.Enum, val)) {
				return opt.ID
			}
		}
		// Match Antigravity 2.42+ u_(): once live executor options are known, any stale or
		// retired executor enum persisted in config.json collapses back to Auto ("").
		return ""
	}
	if opt, ok := r.byID[strings.ToLower(val)]; ok && opt.Provider != "orchestrator" && opt.ID != "" {
		return opt.ID
	}
	if opt, ok := r.byEnum[val]; ok && opt.Provider != "orchestrator" && opt.ID != "" {
		return opt.ID
	}
	for _, opt := range fallbackModels {
		if opt.Provider != "orchestrator" && (strings.EqualFold(opt.ID, val) || (opt.Enum != "" && strings.EqualFold(opt.Enum, val))) {
			return opt.ID
		}
	}
	return ""
}

// pickLiveExecutor selects a live, sendable executor option distinct from plannerEnum
// when liveModels has been populated. Returns hasLive=false on cold start.
func (r *modelRegistry) pickLiveExecutor(plannerEnum string) (execID, execEnum string, hasLive bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.options) == 0 && len(r.rawOptions) == 0 {
		return "", "", false
	}
	normPlanner := normalizeLegacyEnum(strings.TrimSpace(plannerEnum))
	isUsable := func(opt ModelOption) bool {
		if opt.Provider == "orchestrator" || strings.TrimSpace(opt.Enum) == "" {
			return false
		}
		if r.unavailableIDs[strings.ToLower(strings.TrimSpace(opt.ID))] || isUnavailableModelTag(opt.Tag) {
			return false
		}
		return normalizeLegacyEnum(strings.TrimSpace(opt.Enum)) != normPlanner
	}
	// 1. Prefer live orchExecutorOptions in family priority order (preferring "high" effort).
	if len(r.orchExecutorOptions) > 0 {
		for _, opt := range r.orchExecutorOptions {
			if !isUsable(opt) {
				continue
			}
			if _, eff := splitModelBaseAndEffort(opt.ID); eff == "high" {
				return opt.ID, normalizeLegacyEnum(opt.Enum), true
			}
		}
		for _, opt := range r.orchExecutorOptions {
			if isUsable(opt) {
				return opt.ID, normalizeLegacyEnum(opt.Enum), true
			}
		}
	}
	// 2. Fallback to live selectable regular options (never retired byID entries).
	liveList := r.rawOptions
	if len(liveList) == 0 {
		liveList = r.options
	}
	for _, wantID := range []string{"gemini-helium-high", "gemini-4-hydrogen-high", "claude-sonnet-5-5-high", "gemini-4-neon-high"} {
		for _, opt := range liveList {
			if strings.EqualFold(opt.ID, wantID) && isUsable(opt) {
				return opt.ID, normalizeLegacyEnum(opt.Enum), true
			}
		}
	}
	for _, opt := range liveList {
		if isUsable(opt) {
			return opt.ID, normalizeLegacyEnum(opt.Enum), true
		}
	}
	return "", "", true
}

// resolveOrchestratorExecutorSelection validates a client-selected Orchestrator executor value
// (model ID, upstream enum, or empty/"auto"/"default" to clear) and returns both its canonical
// model ID (for client display) and upstream protobuf enum (for ~/.gemini/config/config.json).
func (r *modelRegistry) resolveOrchestratorExecutorSelection(raw string) (canonicalID, enumVal string, err error) {
	trimmed, sErr := sanitizeModelPreferenceID(raw)
	if sErr != nil {
		return "", "", fmt.Errorf("invalid orchestratorExecutorModel: %w", sErr)
	}
	if trimmed == "" || strings.EqualFold(trimmed, "MODEL_UNSPECIFIED") || strings.EqualFold(trimmed, "auto") || strings.EqualFold(trimmed, "default") {
		return "", "", nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.orchExecutorOptions) > 0 {
		for _, opt := range r.orchExecutorOptions {
			if strings.EqualFold(opt.ID, trimmed) || (opt.Enum != "" && strings.EqualFold(opt.Enum, trimmed)) {
				if opt.Enum == "" {
					return "", "", fmt.Errorf("executor model %q has no upstream enum", opt.ID)
				}
				return opt.ID, opt.Enum, nil
			}
		}
		return "", "", fmt.Errorf("orchestratorExecutorModel %q is not an allowed executor model", trimmed)
	}
	if opt, ok := r.byID[strings.ToLower(trimmed)]; ok && opt.Provider != "orchestrator" && opt.Enum != "" {
		return opt.ID, opt.Enum, nil
	}
	if opt, ok := r.byEnum[trimmed]; ok && opt.Provider != "orchestrator" && opt.Enum != "" {
		return opt.ID, opt.Enum, nil
	}
	for _, opt := range fallbackModels {
		if opt.Provider != "orchestrator" && opt.Enum != "" && (strings.EqualFold(opt.ID, trimmed) || strings.EqualFold(opt.Enum, trimmed)) {
			return opt.ID, opt.Enum, nil
		}
	}
	if strings.HasPrefix(strings.ToUpper(trimmed), "MODEL_") {
		return trimmed, strings.ToUpper(trimmed), nil
	}
	return "", "", fmt.Errorf("unknown orchestratorExecutorModel %q", trimmed)
}

func (r *modelRegistry) currentGen() uint64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.generation
}

func (r *modelRegistry) fetchedAfter(t time.Time) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.options) > 0 && !r.fetchedAt.IsZero() && !r.fetchedAt.Before(t)
}

func (r *modelRegistry) waitIdle(timeout time.Duration) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		r.mu.RLock()
		ch := r.inflightCh
		r.mu.RUnlock()
		if ch == nil {
			return
		}
		select {
		case <-ch:
		case <-timer.C:
			return
		}
	}
}

func (r *modelRegistry) orchestratorSpecForID(id string) (orchestratorSpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	spec, ok := r.orchSpecs[strings.ToLower(strings.TrimSpace(id))]
	return spec, ok
}

// defaultOrchestratorSpec returns a deterministic live orchestratorSpec, preferring
// preferredFamily (e.g. "neon", "carbon", "argon") with effort order high -> medium -> xhigh -> low,
// then falling back to the catalog's default orchestrator option when preferredFamily is empty.
func (r *modelRegistry) defaultOrchestratorSpec(preferredFamily string) (orchestratorSpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.orchSpecs) == 0 {
		return orchestratorSpec{}, false
	}
	if fam := strings.ToLower(strings.TrimSpace(preferredFamily)); fam != "" {
		for _, eff := range []string{"high", "medium", "xhigh", "low"} {
			if spec, ok := r.orchSpecs["gemini-pro-orchestrator-"+fam+"-"+eff]; ok {
				return spec, true
			}
		}
		return orchestratorSpec{}, false
	}
	for _, want := range preferredDefaults["orchestrator"] {
		if spec, ok := r.orchSpecs[strings.ToLower(want)]; ok {
			return spec, true
		}
	}
	for _, opt := range r.options {
		if opt.Provider == "orchestrator" && isHighEffortOption(opt) {
			if spec, ok := r.orchSpecs[strings.ToLower(opt.ID)]; ok {
				return spec, true
			}
		}
	}
	for _, opt := range r.options {
		if opt.Provider == "orchestrator" {
			if spec, ok := r.orchSpecs[strings.ToLower(opt.ID)]; ok {
				return spec, true
			}
		}
	}
	// Deterministic fallback if options were invalidated while orchSpecs stayed populated.
	keys := make([]string, 0, len(r.orchSpecs))
	for k := range r.orchSpecs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return r.orchSpecs[keys[0]], true
}

func (r *modelRegistry) orchestratorIDForPlannerEnum(enum string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.orchByPlannerEnum[strings.TrimSpace(enum)]
}

func (r *modelRegistry) enumForID(id string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := strings.ToLower(strings.TrimSpace(id))
	if spec, ok := r.orchSpecs[key]; ok && spec.PlannerEnum != "" {
		return spec.PlannerEnum
	}
	return r.byID[key].Enum
}

func (r *modelRegistry) idForEnum(enum string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byEnum[enum].ID
}

// selectableIDForEnum returns the live selectable model ID matching enum when present in
// r.options / r.rawOptions (and not marked unavailable). This lets live catalog IDs take
// precedence over static enumToCanonicalMap aliases without colliding with disabled/internal byEnum rows.
func (r *modelRegistry) selectableIDForEnum(enum string) string {
	norm := normalizeLegacyEnum(strings.TrimSpace(enum))
	if norm == "" {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, list := range [][]ModelOption{r.options, r.rawOptions} {
		for _, opt := range list {
			if opt.ID == "" || opt.Enum == "" {
				continue
			}
			if normalizeLegacyEnum(strings.TrimSpace(opt.Enum)) != norm {
				continue
			}
			if r.unavailableIDs[strings.ToLower(strings.TrimSpace(opt.ID))] || isUnavailableModelTag(opt.Tag) {
				continue
			}
			return opt.ID
		}
	}
	return ""
}

// displayName resolves an id or enum to its human-readable name ("" when unknown).
func (r *modelRegistry) displayName(idOrEnum string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := strings.TrimSpace(idOrEnum)
	if o, ok := r.byID[strings.ToLower(key)]; ok {
		return o.Name
	}
	if o, ok := r.byEnum[key]; ok {
		return o.Name
	}
	for _, o := range fallbackModels {
		if strings.EqualFold(o.ID, key) || o.Enum == key {
			return o.Name
		}
	}
	if known := cockpit.LookupKnownModelDisplayName(key); known != "" {
		return known
	}
	return ""
}

// maxTokensFor returns the live context window token limit reported by GetAvailableModels
// for the given model ID or enum (0 when unknown).
func (r *modelRegistry) maxTokensFor(idOrEnum string) int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := strings.TrimSpace(idOrEnum)
	if key == "" {
		return 0
	}
	if o, ok := r.byID[strings.ToLower(key)]; ok && o.MaxTokens > 0 {
		return o.MaxTokens
	}
	if o, ok := r.byEnum[key]; ok && o.MaxTokens > 0 {
		return o.MaxTokens
	}
	return 0
}

func (r *modelRegistry) allowsSyntheticOrchestrator() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.options) == 0 && len(r.rawOptions) == 0 {
		return true // cold-start Desktop safety net
	}
	return len(r.orchSpecs) > 0
}

// allowSyntheticOrchestrator reports whether this Proxy should expand Orchestrator entries
// into custom client-pinned planner/executor specs (planExecuteConfig).
// Antigravity CLI ("cli-hosted-session") explicitly disables client-side Orchestrator model
// selection in upstream Antigravity 2.41+, routing bare anchors (e.g. MODEL_PLACEHOLDER_M537)
// through server-managed profiles (e.g. MODEL_PLACEHOLDER_M669) instead.
func (p *Proxy) allowSyntheticOrchestrator() bool {
	if p != nil && p.IsCLIUpstream() {
		return false
	}
	return liveModels.allowsSyntheticOrchestrator()
}

func (r *modelRegistry) snapshot() (ModelsResponse, bool) {
	return r.snapshotForUpstream(false)
}

func (r *modelRegistry) snapshotForUpstream(isCLI bool) (ModelsResponse, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	options := r.options
	if isCLI && len(r.rawOptions) > 0 {
		options = r.rawOptions
	}
	live := len(options) > 0
	if !live {
		options = fallbackModels
	}
	var execOpts []ModelOption
	if !isCLI && len(r.orchExecutorOptions) > 0 {
		execOpts = append([]ModelOption(nil), r.orchExecutorOptions...)
	}
	out := ModelsResponse{
		Models:                      append([]ModelOption(nil), options...),
		Defaults:                    map[string]string{},
		Live:                        live,
		OrchestratorExecutorOptions: execOpts,
	}
	// 厂商给的默认 agent 模型优先，其次是网关内置的偏好候选列表，最后是该厂商列表里的第一个
	wanted := map[string][]string{}
	for provider, ids := range preferredDefaults {
		wanted[provider] = append([]string(nil), ids...)
	}
	if r.officialDef != "" {
		for _, o := range out.Models {
			if o.ID == r.officialDef && o.Provider != "other" {
				wanted[o.Provider] = append([]string{o.ID}, wanted[o.Provider]...)
			}
		}
	}
	for provider, candidates := range wanted {
		chosen := ""
		for _, want := range candidates {
			for _, o := range out.Models {
				if o.Provider == provider && o.ID == want {
					chosen = o.ID
					break
				}
			}
			if chosen != "" {
				break
			}
		}
		if chosen == "" && provider == "orchestrator" {
			for _, o := range out.Models {
				if o.Provider == provider && isHighEffortOption(o) {
					chosen = o.ID
					break
				}
			}
		}
		if chosen == "" {
			for _, o := range out.Models {
				if o.Provider == provider {
					chosen = o.ID
					break
				}
			}
		}
		if chosen != "" {
			out.Defaults[provider] = chosen
		}
	}
	return out, live
}

// beginRefresh reserves a refresh slot or returns the wait channel for an active refresh.
// When acquired is true, the caller owns the slot and MUST call endRefresh(ch) upon completion.
// When acquired is false and ch != nil, another refresh is already running; callers should wait
// on <-ch (respecting ctx) instead of immediately serving fallback models.
func (r *modelRegistry) beginRefresh(force bool, expectedGen uint64) (acquired bool, ch chan struct{}, gen uint64, startedAt time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if expectedGen != 0 && r.generation != expectedGen {
		return false, nil, r.generation, time.Time{}
	}
	if r.inflightCh != nil {
		return false, r.inflightCh, r.generation, r.inflightStart
	}
	fresh := len(r.options) > 0 && time.Since(r.fetchedAt) <= liveModelsTTL
	if fresh && !force {
		return false, nil, r.generation, time.Time{}
	}
	if !force && time.Since(r.lastAttempt) < liveModelsRetry {
		return false, nil, r.generation, time.Time{}
	}
	now := time.Now()
	ch = make(chan struct{})
	r.inflightCh = ch
	r.inflightStart = now
	r.lastAttempt = now
	return true, ch, r.generation, now
}

// needsRefresh is a cheap read-only check so hot paths can skip spawning a goroutine.
func (r *modelRegistry) needsRefresh() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.inflightCh != nil {
		return false
	}
	if len(r.options) > 0 && time.Since(r.fetchedAt) <= liveModelsTTL {
		return false
	}
	return time.Since(r.lastAttempt) >= liveModelsRetry
}

func (r *modelRegistry) endRefresh(ch chan struct{}, clearAttemptOnCancel bool) {
	r.mu.Lock()
	if r.inflightCh == ch {
		r.inflightCh = nil
		r.inflightStart = time.Time{}
		if clearAttemptOnCancel {
			r.lastAttempt = time.Time{}
		}
	}
	r.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

// fetchUpstreamModels queries GetAvailableModels (cached upstream view).
func (p *Proxy) fetchUpstreamModels(ctx context.Context, port int, token string) (*upstreamModelList, error) {
	return p.fetchUpstreamModelsWithForce(ctx, port, token, false)
}

// fetchUpstreamModelsWithForce queries GetAvailableModels, forwarding {"forceRefresh":true}
// when explicitly requested (e.g. /gateway/models?refresh=1 or post-account-switch) so
// language_server refreshes stale pre-Mendel / pre-entitlement model caches just like Desktop.
func (p *Proxy) fetchUpstreamModelsWithForce(ctx context.Context, port int, token string, forceRefresh bool) (*upstreamModelList, error) {
	apiURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetAvailableModels")
	reqBody := "{}"
	if forceRefresh {
		reqBody = `{"forceRefresh":true}`
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	client := p.mediumClient
	if client == nil {
		client = p.shortClient
	}
	if client == nil {
		return nil, fmt.Errorf("upstream http client not initialized")
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		drainResponseBody(resp.Body)
		return nil, fmt.Errorf("GetAvailableModels returned HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Response struct {
			Models              map[string]upstreamModel `json:"models"`
			DefaultAgentModelID string                   `json:"defaultAgentModelId"`
			AgentModelSorts     []struct {
				DisplayName string `json:"displayName"`
				Groups      []struct {
					ModelIDs []string `json:"modelIds"`
				} `json:"groups"`
			} `json:"agentModelSorts"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	out := &upstreamModelList{Models: parsed.Response.Models, DefaultAgentID: parsed.Response.DefaultAgentModelID}
	// 取第一个排序方案（"Recommended"）作为选择器主列表；并兼容 Antigravity processModelSorts，
	// 补充扫描其余排序分组中的 Orchestrator 锚点，避免锚点位于次要分组时漏掉。
	if len(parsed.Response.AgentModelSorts) > 0 {
		seenCurated := map[string]bool{}
		for _, g := range parsed.Response.AgentModelSorts[0].Groups {
			for _, id := range g.ModelIDs {
				out.CuratedIDs = append(out.CuratedIDs, id)
				seenCurated[strings.ToLower(strings.TrimSpace(id))] = true
			}
		}
		for _, extraSort := range parsed.Response.AgentModelSorts[1:] {
			for _, g := range extraSort.Groups {
				for _, id := range g.ModelIDs {
					key := strings.ToLower(strings.TrimSpace(id))
					if key == "" || seenCurated[key] || !isOrchestratorRowID(id) {
						continue
					}
					seenCurated[key] = true
					out.CuratedIDs = append(out.CuratedIDs, id)
				}
			}
		}
	}
	return out, nil
}

// syncLiveModels ensures the live model registry is up to date, coalescing concurrent callers
// onto any in-flight refresh (respecting ctx cancellation) instead of returning fallback data.
// When expectedGen != 0 (background warmups spawned on upstream connect/switch), the refresh is
// aborted if the registry generation has already advanced.
func (p *Proxy) syncLiveModels(ctx context.Context, force bool, expectedGen uint64) error {
	if ctx == nil {
		ctx = context.Background()
	}
	reqStart := time.Now()
	const maxWaits = 4
	for attempt := 0; attempt < maxWaits; attempt++ {
		port, token := p.ActiveUpstream()
		if port == 0 {
			return nil
		}
		acquired, waitCh, gen, startedAt := liveModels.beginRefresh(force, expectedGen)
		if !acquired {
			if waitCh == nil {
				return nil
			}
			select {
			case <-waitCh:
			case <-ctx.Done():
				return ctx.Err()
			}
			if expectedGen != 0 && liveModels.currentGen() != expectedGen {
				return nil
			}
			if force {
				// If the waited refresh began at/after our forced request arrived and succeeded,
				// its snapshot already reflects the forced refresh; otherwise run our own refresh.
				if !startedAt.Before(reqStart) && liveModels.fetchedAfter(startedAt) {
					return nil
				}
				continue
			}
			// If the registry was invalidated while we waited (e.g. account/upstream switch),
			// retry once so we don't return fallback models after the switch.
			if liveModels.currentGen() != gen {
				continue
			}
			return nil
		}

		var err error
		func() {
			clearOnCancel := false
			defer func() {
				liveModels.endRefresh(waitCh, clearOnCancel)
			}()
			// Detach shared upstream refresh from a single caller's cancellation so one aborted
			// request cannot fail sibling waiters or trigger a 30s fallback lockout.
			rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), liveModelsTimeout)
			defer cancel()
			err = p.refreshLiveModelsForGenWithForce(rctx, port, token, gen, force)
			if errors.Is(err, context.Canceled) {
				clearOnCancel = true
			}
		}()
		return err
	}
	return nil
}

// ensureLiveModels refreshes the registry when it is stale, blocking for at most liveModelsTimeout.
// Cheap when the cache is fresh; concurrent callers wait for any in-flight refresh rather than
// falling back to hardcoded models. Call it before resolving a client-supplied model id.
func (p *Proxy) ensureLiveModels(ctx context.Context) {
	if err := p.syncLiveModels(ctx, false, 0); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("[Models] refresh failed, keeping previous list", "err", err)
	}
}

func (p *Proxy) ensureLiveModelsForGen(ctx context.Context, expectedGen uint64) {
	if err := p.syncLiveModels(ctx, false, expectedGen); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("[Models] refresh failed, keeping previous list", "err", err)
	}
}

// warmLiveModels refreshes in the background; used on hot paths that must not block.
func (p *Proxy) warmLiveModels() {
	if !liveModels.needsRefresh() {
		return
	}
	safeGo("models.ensureLiveModels", func() {
		p.ensureLiveModels(context.Background())
	})
}

func normalizeOrchestratorRoles(raw *orchestratorRoles, enabled bool) *orchestratorRoles {
	if raw == nil {
		return nil
	}
	var orchs, execs []string
	for _, s := range raw.Orchestrators {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			orchs = append(orchs, trimmed)
		}
	}
	for _, s := range raw.Executors {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			execs = append(execs, trimmed)
		}
	}
	if len(orchs) == 0 || len(execs) == 0 {
		return nil
	}
	return &orchestratorRoles{
		Enabled:       enabled,
		Orchestrators: orchs,
		Executors:     execs,
	}
}

type userStatusClientModelConfig struct {
	Label        string `json:"label"`
	ModelID      string `json:"modelId"`
	ModelOrAlias struct {
		Model string `json:"model"`
	} `json:"modelOrAlias"`
	Disabled       bool   `json:"disabled"`
	SupportsImages bool   `json:"supportsImages"`
	Provider       string `json:"provider"`
	TagTitle       string `json:"tagTitle"`
}

type userStatusModelMeta struct {
	Roles         *orchestratorRoles
	ClientConfigs []userStatusClientModelConfig
}

// fetchUserStatusModelMeta queries GetUserStatus once for Antigravity 2.42+/2.43+'s
// server-pushed userStatus.cascadeModelConfigData (both orchestratorModelRoles and
// clientModelConfigs), matching Desktop main.js (SAa/GOc/POc/QOc).
func (p *Proxy) fetchUserStatusModelMeta(ctx context.Context, port int, token string) *userStatusModelMeta {
	apiURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetUserStatus")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader("{}"))
	if err != nil {
		return nil
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	client := p.shortClient
	if client == nil {
		client = p.mediumClient
	}
	if client == nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		drainResponseBody(resp.Body)
		return nil
	}
	var parsed struct {
		UserStatus struct {
			CascadeModelConfigData struct {
				ClientModelConfigs     []userStatusClientModelConfig `json:"clientModelConfigs"`
				OrchestratorModelRoles *orchestratorRoles            `json:"orchestratorModelRoles"`
			} `json:"cascadeModelConfigData"`
		} `json:"userStatus"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil
	}
	roles := normalizeOrchestratorRoles(parsed.UserStatus.CascadeModelConfigData.OrchestratorModelRoles, true)
	configs := parsed.UserStatus.CascadeModelConfigData.ClientModelConfigs
	if roles == nil && len(configs) == 0 {
		return nil
	}
	return &userStatusModelMeta{
		Roles:         roles,
		ClientConfigs: configs,
	}
}

// rescueOrchestratorAnchorsFromUserStatus aligns with Antigravity Desktop's GOc/SAa picker gate:
// if GetAvailableModels + AgentModelSorts[0] omitted all Orchestrator anchors (e.g. anchor was
// flagged isInternal, placed outside AgentModelSorts[0], or served only in clientModelConfigs),
// rescue non-disabled Orchestrator/Coordinator rows from GetUserStatus.cascadeModelConfigData.
// Accounts with zero non-disabled Orchestrator rows in clientModelConfigs remain Orchestrator-free.
func rescueOrchestratorAnchorsFromUserStatus(
	options []ModelOption,
	byID, byEnum map[string]ModelOption,
	unavailableIDs map[string]bool,
	clientConfigs []userStatusClientModelConfig,
) []ModelOption {
	if len(clientConfigs) == 0 {
		return options
	}
	for _, opt := range options {
		if opt.Provider == "orchestrator" {
			return options
		}
	}

	var rescued []ModelOption
	seenID := map[string]bool{}
	for _, cfg := range clientConfigs {
		if cfg.Disabled || isUnavailableModelTag(cfg.TagTitle) {
			continue
		}
		enumVal := strings.TrimSpace(cfg.ModelOrAlias.Model)
		id := strings.TrimSpace(cfg.ModelID)
		if id == "" && enumVal != "" {
			if existing, ok := byEnum[enumVal]; ok && isOrchestratorRowID(existing.ID) {
				id = existing.ID
			} else if fam := bareOrchestratorAnchorFamily(enumVal); fam != "" {
				if anchorID, _, ok := bareOrchestratorAnchorOption(fam); ok {
					id = anchorID
				}
			}
		}
		if !isOrchestratorRowID(id) {
			continue
		}
		lowerID := strings.ToLower(id)
		if seenID[lowerID] {
			continue
		}
		seenID[lowerID] = true

		prev, hasPrev := byID[lowerID]
		if enumVal == "" && hasPrev {
			enumVal = prev.Enum
		}
		if enumVal == "" {
			if fam := bareOrchestratorAnchorFamily(id); fam != "" {
				if _, anchorEnum, ok := bareOrchestratorAnchorOption(fam); ok {
					enumVal = anchorEnum
				}
			}
		}
		name := normalizeModelDisplayName(cfg.Label)
		if strings.TrimSpace(name) == "" && hasPrev {
			name = prev.Name
		}
		if strings.TrimSpace(name) == "" {
			name = "Orchestrator"
		}
		tag := strings.TrimSpace(cfg.TagTitle)
		if isUnavailableModelTag(tag) || isLeavingSoon(tag) || isIgnoredModelTag(tag) {
			tag = ""
		}
		opt := ModelOption{
			ID:             id,
			Name:           name,
			Provider:       "orchestrator",
			QuotaPool:      quotaPoolOf(cfg.Provider, id, name),
			Enum:           enumVal,
			SupportsImages: cfg.SupportsImages || prev.SupportsImages,
			Thinking:       true,
			Tag:            tag,
			MaxTokens:      prev.MaxTokens,
		}
		rescued = append(rescued, opt)
		if !hasPrev || prev.Enum == "" {
			byID[lowerID] = opt
		}
		if enumVal != "" {
			if _, exists := byEnum[enumVal]; !exists {
				byEnum[enumVal] = opt
			}
		}
		if unavailableIDs != nil {
			delete(unavailableIDs, lowerID)
		}
	}
	if len(rescued) == 0 {
		return options
	}

	merged := make([]ModelOption, 0, len(options)+len(rescued))
	merged = append(merged, options...)
	merged = append(merged, rescued...)
	rank := map[string]int{"gemini": 0, "claude": 1, "orchestrator": 2, "other": 3}
	sort.SliceStable(merged, func(i, j int) bool { return rank[merged[i].Provider] < rank[merged[j].Provider] })
	return merged
}

// fetchUserStatusOrchestratorRoles queries GetUserStatus for Antigravity 2.42+'s
// server-pushed userStatus.cascadeModelConfigData.orchestratorModelRoles, which takes
// precedence over the bundled Mendel "orchestrator-model-roles" string (matching main.js HYc/IYc).
func (p *Proxy) fetchUserStatusOrchestratorRoles(ctx context.Context, port int, token string) *orchestratorRoles {
	meta := p.fetchUserStatusModelMeta(ctx, port, token)
	if meta == nil {
		return nil
	}
	return meta.Roles
}

// fetchOrchestratorRoles queries GetMendelFlags for Antigravity's Orchestrator gating flag
// ("enable-orchestrator-model-selection") and resolves planner/executor role lists from
// GetUserStatus.userStatus.cascadeModelConfigData.orchestratorModelRoles first, falling back
// to Mendel's "orchestrator-model-roles" JSON string when absent. Errors are non-fatal: older
// language_server versions or accounts without the flag keep the raw GetAvailableModels rows.
func (p *Proxy) fetchOrchestratorRoles(ctx context.Context, port int, token string) (*orchestratorRoles, error) {
	return p.fetchOrchestratorRolesWithUserMeta(ctx, port, token, nil)
}

func (p *Proxy) fetchOrchestratorRolesWithUserMeta(ctx context.Context, port int, token string, userMeta *userStatusModelMeta) (*orchestratorRoles, error) {
	apiURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetMendelFlags")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader("{}"))
	if err != nil {
		if userMeta != nil && userMeta.Roles != nil {
			return userMeta.Roles, nil
		}
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	client := p.mediumClient
	if client == nil {
		client = p.shortClient
	}
	if client == nil {
		if userMeta != nil && userMeta.Roles != nil {
			return userMeta.Roles, nil
		}
		return nil, fmt.Errorf("upstream http client not initialized")
	}
	resp, err := client.Do(req)
	if err != nil {
		if userMeta != nil && userMeta.Roles != nil {
			return userMeta.Roles, nil
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		drainResponseBody(resp.Body)
		if userMeta != nil && userMeta.Roles != nil {
			return userMeta.Roles, nil
		}
		return nil, fmt.Errorf("GetMendelFlags returned HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		ExperimentConfig struct {
			Experiments []struct {
				KeyString string `json:"keyString"`
				Disabled  bool   `json:"disabled"`
				StringVal string `json:"string"`
			} `json:"experiments"`
		} `json:"experimentConfig"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		if userMeta != nil && userMeta.Roles != nil {
			return userMeta.Roles, nil
		}
		return nil, err
	}
	roles := &orchestratorRoles{}
	var rawRolesJSON string
	sendImmediatelyByDefault := false
	mendelExplicitlyDisabled := false
	for _, exp := range parsed.ExperimentConfig.Experiments {
		if exp.KeyString == "enable-orchestrator-model-selection" {
			if exp.Disabled {
				mendelExplicitlyDisabled = true
			} else {
				roles.Enabled = true
			}
			continue
		}
		if exp.Disabled {
			continue
		}
		switch exp.KeyString {
		case "orchestrator-model-roles":
			rawRolesJSON = strings.TrimSpace(exp.StringVal)
		case "enable-send-immediately-by-default":
			sendImmediatelyByDefault = true
		}
	}
	setMendelSendImmediatelyByDefault(sendImmediatelyByDefault)
	if mendelExplicitlyDisabled {
		return nil, nil
	}
	if !roles.Enabled {
		// On Antigravity 2.42+/2.43+, language_server only populates
		// userStatus.cascadeModelConfigData.orchestratorModelRoles when its own
		// orchestrator selection state is active. Use it when Mendel omitted the flag.
		if userMeta != nil && userMeta.Roles != nil {
			return userMeta.Roles, nil
		}
		return nil, nil
	}
	if userMeta != nil && userMeta.Roles != nil {
		return userMeta.Roles, nil
	}
	if userMeta == nil {
		if userRoles := p.fetchUserStatusOrchestratorRoles(ctx, port, token); userRoles != nil {
			return userRoles, nil
		}
	}
	if rawRolesJSON == "" {
		return nil, nil
	}
	if err := json.Unmarshal([]byte(rawRolesJSON), roles); err != nil {
		return nil, err
	}
	return normalizeOrchestratorRoles(roles, true), nil
}

// readDesktopOrchestratorExecutorModel reads Antigravity Desktop's configured
// userSettings.orchestratorExecutorModel from ~/.gemini/config/config.json (if set),
// sharing the stat-validated cache with readDesktopQueuedMessageDeliveryStrategyCached.
func readDesktopOrchestratorExecutorModel() string {
	_, _, val := readDesktopUserSettingsCached()
	return val
}

// writeDesktopOrchestratorExecutorModel persists or clears Antigravity Desktop's global
// userSettings.orchestratorExecutorModel in ~/.gemini/config/config.json.
// enumVal must be an upstream exa.codeium_common_pb.Model enum string (e.g. "MODEL_PLACEHOLDER_M525"),
// or "" to clear back to automatic/default routing.
func writeDesktopOrchestratorExecutorModel(enumVal string) error {
	trimmed := strings.TrimSpace(enumVal)
	err := mutateLocalGeminiConfig(true, func(doc map[string]interface{}) (bool, error) {
		us, _ := doc["userSettings"].(map[string]interface{})
		if trimmed == "" {
			if us == nil {
				return false, nil
			}
			if _, exists := us["orchestratorExecutorModel"]; !exists {
				return false, nil
			}
			delete(us, "orchestratorExecutorModel")
			doc["userSettings"] = us
			return true, nil
		}
		if us == nil {
			us = make(map[string]interface{})
		}
		if prev, _ := us["orchestratorExecutorModel"].(string); strings.TrimSpace(prev) == trimmed {
			return false, nil
		}
		us["orchestratorExecutorModel"] = trimmed
		doc["userSettings"] = us
		return true, nil
	})
	if err == nil {
		invalidateDesktopDeliveryStrategyCache()
	}
	return err
}

func splitModelBaseAndEffort(id string) (base, effortSuffix string) {
	lower := strings.ToLower(strings.TrimSpace(id))
	m := trailingEffortIDRe.FindStringSubmatchIndex(lower)
	if len(m) != 4 {
		return lower, ""
	}
	return lower[:m[0]], lower[m[2]:m[3]]
}

func effortOrderScore(suffix string) int {
	switch strings.ToLower(strings.TrimSpace(suffix)) {
	case "none":
		return 0
	case "minimal", "min":
		return 1
	case "low":
		return 2
	case "medium":
		return 3
	case "high":
		return 4
	case "xhigh", "extra-high":
		return 5
	case "max":
		return 6
	case "ultra":
		return 7
	default:
		return -1
	}
}

func effortDisplayLabelFromSuffix(suffix string) string {
	switch strings.ToLower(strings.TrimSpace(suffix)) {
	case "none":
		return "None"
	case "minimal", "min":
		return "Minimal"
	case "low":
		return "Low"
	case "medium":
		return "Medium"
	case "high":
		return "High"
	case "xhigh", "extra-high":
		return "XHigh"
	case "max":
		return "Max"
	case "ultra":
		return "Ultra"
	default:
		return ""
	}
}

func orchestratorShortSlug(baseSlug string) string {
	s := strings.ToLower(strings.TrimSpace(baseSlug))
	for _, prefix := range []string{"gemini-4-", "gemini-", "claude-"} {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimPrefix(s, prefix)
			break
		}
	}
	// Never embed "claude" in a synthetic orchestrator ID so mobile/web clients'
	// isClaude(id) helper never misclassifies an Orchestrator entry into Claude.
	s = strings.ReplaceAll(s, "claude-", "")
	s = strings.ReplaceAll(s, "claude", "")
	s = strings.Trim(s, "- ")
	return s
}

func orchestratorBaseDisplayName(plannerOptionName, baseSlug string) string {
	name := strings.TrimSpace(trailingParenEffortRe.ReplaceAllString(strings.TrimSpace(plannerOptionName), ""))
	lower := strings.ToLower(name)
	for _, prefix := range []string{"gemini 4 ", "gemini ", "claude "} {
		if strings.HasPrefix(lower, prefix) {
			name = strings.TrimSpace(name[len(prefix):])
			break
		}
	}
	if name != "" {
		return name
	}
	short := orchestratorShortSlug(baseSlug)
	if short == "" {
		return "Pro"
	}
	parts := strings.Split(short, "-")
	for i, part := range parts {
		if len(part) > 0 && part[0] >= 'a' && part[0] <= 'z' {
			parts[i] = strings.ToUpper(part[:1]) + part[1:]
		}
	}
	return strings.Join(parts, " ")
}

// resolveOrchestratorExecutors picks candidate executor ModelOptions from roles.Executors
// matching Antigravity Desktop's t_()+o_() rules: only live, selectable, non-disabled picker
// options are eligible (never un-curated/retired historical entries in byID). For each executor
// family in priority order, pick its "high" variant if available, else the highest effort tier.
// If preferredExecutorEnum matches a live executor option in options, it is placed first.
func resolveOrchestratorExecutors(options []ModelOption, _ map[string]ModelOption, roles *orchestratorRoles, preferredExecutorEnum string) []ModelOption {
	if roles == nil || len(roles.Executors) == 0 {
		return nil
	}
	var out []ModelOption
	seenEnum := map[string]bool{}
	add := func(opt ModelOption) {
		if opt.Enum == "" || seenEnum[opt.Enum] {
			return
		}
		seenEnum[opt.Enum] = true
		out = append(out, opt)
	}

	if pref := strings.TrimSpace(preferredExecutorEnum); pref != "" {
		execBaseSet := map[string]bool{}
		for _, base := range roles.Executors {
			execBaseSet[strings.ToLower(strings.TrimSpace(base))] = true
		}
		for _, opt := range options {
			if opt.Provider == "orchestrator" || opt.Enum == "" || isUnavailableModelTag(opt.Tag) {
				continue
			}
			base, _ := splitModelBaseAndEffort(opt.ID)
			if !execBaseSet[base] {
				continue
			}
			if strings.EqualFold(opt.Enum, pref) || strings.EqualFold(opt.ID, pref) {
				add(opt)
				break
			}
		}
	}

	for _, rawBase := range roles.Executors {
		wantBase := strings.ToLower(strings.TrimSpace(rawBase))
		if wantBase == "" {
			continue
		}
		var best ModelOption
		bestFound := false
		bestScore := -1
		for _, opt := range options {
			if opt.Provider == "orchestrator" || opt.Enum == "" || isUnavailableModelTag(opt.Tag) {
				continue
			}
			base, effort := splitModelBaseAndEffort(opt.ID)
			if base != wantBase {
				continue
			}
			if effort == "high" {
				best = opt
				bestFound = true
				break
			}
			if sc := effortOrderScore(effort); !bestFound || sc > bestScore {
				best = opt
				bestFound = true
				bestScore = sc
			}
		}
		if bestFound {
			add(best)
		}
	}
	return out
}

// collectAllOrchestratorExecutorOptions expands all available effort tiers (XHigh/High/Medium/Low)
// for every valid executor family listed in roles.Executors from live selectable options only
// (never un-curated/retired byID entries), preserving family priority order and sorting effort
// tiers descending within each family. Returns nil when the account has no Orchestrator anchor
// or Orchestrator role selection is disabled.
func collectAllOrchestratorExecutorOptions(
	options []ModelOption,
	_ map[string]ModelOption,
	roles *orchestratorRoles,
) []ModelOption {
	if roles == nil || !roles.Enabled || len(roles.Executors) == 0 {
		return nil
	}
	hasOrchAnchor := false
	for _, opt := range options {
		if opt.Provider == "orchestrator" {
			hasOrchAnchor = true
			break
		}
	}
	if !hasOrchAnchor {
		return nil
	}

	var out []ModelOption
	seenEnum := map[string]bool{}
	seenID := map[string]bool{}
	for _, rawBase := range roles.Executors {
		wantBase := strings.ToLower(strings.TrimSpace(rawBase))
		if wantBase == "" {
			continue
		}
		var family []ModelOption
		for _, opt := range options {
			if opt.Provider == "orchestrator" || opt.Enum == "" || isUnavailableModelTag(opt.Tag) {
				continue
			}
			base, _ := splitModelBaseAndEffort(opt.ID)
			if base != wantBase {
				continue
			}
			family = append(family, opt)
		}
		sort.SliceStable(family, func(i, j int) bool {
			_, ei := splitModelBaseAndEffort(family[i].ID)
			_, ej := splitModelBaseAndEffort(family[j].ID)
			si, sj := effortOrderScore(ei), effortOrderScore(ej)
			if si != sj {
				return si > sj
			}
			return family[i].ID < family[j].ID
		})
		for _, opt := range family {
			idKey := strings.ToLower(opt.ID)
			if seenEnum[opt.Enum] || seenID[idKey] {
				continue
			}
			seenEnum[opt.Enum] = true
			seenID[idKey] = true
			out = append(out, opt)
		}
	}
	return out
}

// expandOrchestratorOptions mirrors Antigravity Desktop's dynamic Orchestrator model picker:
// when Mendel enables "enable-orchestrator-model-selection" and provides "orchestrator-model-roles"
// (and the account has at least one non-disabled Orchestrator anchor in options), the bare
// single-variant Orchestrator rows are expanded into per-family effort variants backed by the
// account's real planner models + executor model via planExecuteConfig.
func expandOrchestratorOptions(
	options []ModelOption,
	byID map[string]ModelOption,
	roles *orchestratorRoles,
	preferredExecutorEnum string,
) ([]ModelOption, map[string]orchestratorSpec, map[string]string) {
	if roles == nil || !roles.Enabled || len(roles.Orchestrators) == 0 || len(roles.Executors) == 0 {
		return options, nil, nil
	}

	hasOrchAnchor := false
	hasNativeEffortOrch := false
	anchorEnum := ""
	anchorTag := ""
	for _, opt := range options {
		if opt.Provider != "orchestrator" {
			continue
		}
		hasOrchAnchor = true
		if anchorEnum == "" && opt.Enum != "" {
			anchorEnum = opt.Enum
		}
		if anchorTag == "" && opt.Tag != "" {
			anchorTag = opt.Tag
		}
		if _, effort := splitModelBaseAndEffort(opt.ID); effort != "" {
			hasNativeEffortOrch = true
		} else if effortTokenInParen.MatchString(strings.ToLower(opt.Name)) {
			hasNativeEffortOrch = true
		}
	}
	// Non-Ultra accounts without an Orchestrator anchor must stay Orchestrator-free.
	// If upstream ever ships native multi-effort Orchestrator models directly, keep them as-is.
	if !hasOrchAnchor || hasNativeEffortOrch {
		return options, nil, nil
	}

	executors := resolveOrchestratorExecutors(options, byID, roles, preferredExecutorEnum)
	if len(executors) == 0 {
		return options, nil, nil
	}

	var expanded []ModelOption
	orchSpecs := map[string]orchestratorSpec{}
	orchByPlannerEnum := map[string]string{}
	seenSyntheticID := map[string]bool{}

	for _, rawBase := range roles.Orchestrators {
		wantBase := strings.ToLower(strings.TrimSpace(rawBase))
		if wantBase == "" {
			continue
		}
		shortSlug := orchestratorShortSlug(wantBase)
		if shortSlug == "" {
			continue
		}
		for _, opt := range options {
			if opt.Provider == "orchestrator" || opt.Enum == "" {
				continue
			}
			base, effort := splitModelBaseAndEffort(opt.ID)
			if base != wantBase || effort == "" {
				continue
			}
			effortLabel := effortDisplayLabelFromSuffix(effort)
			if effortLabel == "" {
				continue
			}
			// Match Antigravity Desktop qYb(): planner and executor must differ.
			var chosenExec ModelOption
			for _, ex := range executors {
				if ex.Enum != opt.Enum {
					chosenExec = ex
					break
				}
			}
			if chosenExec.Enum == "" {
				continue
			}

			normSuffix := effort
			if normSuffix == "extra-high" {
				normSuffix = "xhigh"
			}
			synthID := fmt.Sprintf("gemini-pro-orchestrator-%s-%s", shortSlug, normSuffix)
			if seenSyntheticID[synthID] {
				continue
			}
			seenSyntheticID[synthID] = true

			baseDisplay := orchestratorBaseDisplayName(opt.Name, wantBase)
			synthName := fmt.Sprintf("Orchestrator (%s) (%s)", baseDisplay, effortLabel)
			tag := anchorTag
			if tag == "" {
				tag = opt.Tag
			}
			quotaPool := ""
			switch opt.Provider {
			case "claude", "gemini":
				quotaPool = opt.Provider
			default:
				quotaPool = quotaPoolOf("", opt.ID, opt.Name)
			}
			// Intentionally leave Enum empty on the exported ModelOption so clients'
			// id(forEnum:) never collides with the underlying regular model (e.g.
			// MODEL_PLACEHOLDER_M532 still maps uniquely to gemini-4-neon-high).
			// The gateway resolves synthID -> PlannerEnum + ExecutionEnum via orchSpecs.
			synthOpt := ModelOption{
				ID:             synthID,
				Name:           synthName,
				Provider:       "orchestrator",
				QuotaPool:      quotaPool,
				Enum:           "",
				SupportsImages: opt.SupportsImages,
				Thinking:       opt.Thinking,
				Tag:            tag,
				MaxTokens:      opt.MaxTokens,
			}
			expanded = append(expanded, synthOpt)
			byID[strings.ToLower(synthID)] = synthOpt
			orchSpecs[strings.ToLower(synthID)] = orchestratorSpec{
				ID:               synthID,
				PlannerModelID:   opt.ID,
				PlannerEnum:      opt.Enum,
				ExecutionModelID: chosenExec.ID,
				ExecutionEnum:    chosenExec.Enum,
				AnchorEnum:       anchorEnum,
			}
			if _, exists := orchByPlannerEnum[opt.Enum]; !exists {
				orchByPlannerEnum[opt.Enum] = synthID
			}
		}
	}

	if len(expanded) == 0 {
		return options, nil, nil
	}

	// Replace the bare anchor orchestrator rows in-place with the expanded effort variants.
	merged := make([]ModelOption, 0, len(options)+len(expanded))
	inserted := false
	for _, opt := range options {
		if opt.Provider == "orchestrator" {
			if !inserted {
				merged = append(merged, expanded...)
				inserted = true
			}
			continue
		}
		merged = append(merged, opt)
	}
	return merged, orchSpecs, orchByPlannerEnum
}

// refreshLiveModels does the actual fetch + table build.
func (p *Proxy) refreshLiveModels(ctx context.Context, port int, token string) error {
	return p.refreshLiveModelsForGenWithForce(ctx, port, token, liveModels.currentGen(), false)
}

func (p *Proxy) refreshLiveModelsForGen(ctx context.Context, port int, token string, gen uint64) error {
	return p.refreshLiveModelsForGenWithForce(ctx, port, token, gen, false)
}

func (p *Proxy) refreshLiveModelsForGenWithForce(ctx context.Context, port int, token string, gen uint64, forceRefresh bool) error {
	list, err := p.fetchUpstreamModelsWithForce(ctx, port, token, forceRefresh)
	if err != nil {
		return err
	}
	options, byID, byEnum := buildModelTables(list.Models, list.CuratedIDs)
	if len(byID) == 0 {
		return fmt.Errorf("GetAvailableModels returned no named models")
	}
	internalByID, unavailableIDs := buildAuxiliaryModelTables(list.Models)
	userMeta := p.fetchUserStatusModelMeta(ctx, port, token)
	if userMeta != nil && len(userMeta.ClientConfigs) > 0 {
		options = rescueOrchestratorAnchorsFromUserStatus(options, byID, byEnum, unavailableIDs, userMeta.ClientConfigs)
	}
	rawOptions := append([]ModelOption(nil), options...)
	roles, _ := p.fetchOrchestratorRolesWithUserMeta(ctx, port, token, userMeta)
	preferredExec := readDesktopOrchestratorExecutorModel()
	execOptions := collectAllOrchestratorExecutorOptions(rawOptions, byID, roles)
	options, orchSpecs, orchByPlannerEnum := expandOrchestratorOptions(options, byID, roles, preferredExec)
	if !p.IsActiveUpstream(port, token) {
		return nil
	}
	liveModels.setWithOrchestratorMetaAndAuxIfGen(gen, options, rawOptions, byID, byEnum, list.DefaultAgentID, orchSpecs, orchByPlannerEnum, roles, execOptions, preferredExec, internalByID, unavailableIDs)
	return nil
}

// postSwitchModelRefreshRetryDelay controls the wait between failed post-switch model
// refresh attempts. Kept as a package-level var so unit tests can shorten it without
// altering production behavior.
var postSwitchModelRefreshRetryDelay = 500 * time.Millisecond

// RefreshLiveModelsAfterSwitch invalidates cached models and fetches the new account's
// available models once Antigravity has relaunched and signed in.
func (p *Proxy) RefreshLiveModelsAfterSwitch(ctx context.Context) {
	p.mu.Lock()
	prevWarmCancel := p.modelsWarmCancel
	p.modelsWarmCancel = nil
	p.mu.Unlock()
	if prevWarmCancel != nil {
		prevWarmCancel()
	}
	liveModels.invalidate()
	p.invalidateDesktopRPCCaches()
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	p.userStatusMu.Unlock()

	const maxAttempts = 3
	deadline := time.Now().Add(6 * time.Second)
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return
		}
		if port, _ := p.ActiveUpstream(); port != 0 {
			err := p.syncLiveModels(ctx, true, 0)
			if err == nil {
				if _, live := liveModels.snapshot(); live {
					return
				}
			} else {
				slog.Warn("[Models] post-switch refresh attempt failed", "attempt", attempt+1, "err", err)
			}
		}
		if attempt >= maxAttempts-1 || time.Now().After(deadline) {
			return
		}
		delay := postSwitchModelRefreshRetryDelay
		if delay <= 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

type desktopSelectedModelCacheEntry struct {
	checkedAt   time.Time
	exists      bool
	modTimeNano int64
	size        int64
	rawModel    string
}

type desktopSelectedModelCacheState struct {
	mu          sync.RWMutex
	entries     map[string]*desktopSelectedModelCacheEntry
	path        string
	checkedAt   time.Time
	exists      bool
	modTimeNano int64
	size        int64
	rawModel    string
}

var desktopSelectedModelCache desktopSelectedModelCacheState

func extractLastSelectedAgentModelBytes(data []byte) string {
	const needle = "last_selected_agent_model:"
	rem := data
	for len(rem) > 0 {
		idx := bytes.Index(rem, []byte(needle))
		if idx < 0 {
			return ""
		}
		// Ensure needle starts at beginning of line (ignoring leading spaces/tabs).
		validLineStart := true
		for i := idx - 1; i >= 0; i-- {
			b := rem[i]
			if b == '\n' || b == '\r' {
				break
			}
			if b != ' ' && b != '\t' {
				validLineStart = false
				break
			}
		}
		after := rem[idx+len(needle):]
		lineEnd := bytes.IndexAny(after, "\r\n")
		var valBytes []byte
		if lineEnd >= 0 {
			valBytes = after[:lineEnd]
			rem = after[lineEnd+1:]
		} else {
			valBytes = after
			rem = nil
		}
		if !validLineStart {
			continue
		}
		val := strings.TrimSpace(string(valBytes))
		val = strings.Trim(val, `"'`)
		if val == "" || strings.EqualFold(val, "MODEL_UNSPECIFIED") {
			return ""
		}
		return val
	}
	return ""
}

func resolveDesktopSelectedModelIDAndName(raw string) (id, displayName string) {
	if raw == "" {
		return "", ""
	}
	id = canonicalModelName(raw)
	if id == "" {
		id = raw
	}
	displayName = liveModels.displayName(id)
	if displayName == "" && id != raw {
		displayName = liveModels.displayName(raw)
	}
	return id, displayName
}

// readDesktopSelectedModelCached reads Antigravity Desktop's currently selected model
// with an optional statSkipTTL fast window (e.g. 1s on streaming hot paths) plus (mtime, size) caching
// and zero-allocation bytes.Index scanning on file change.
func readDesktopSelectedModelCached(statSkipTTL time.Duration) (id, displayName string) {
	return readDesktopSelectedModelCachedForPath(resolveAntigravitySubPath("antigravity_state.pbtxt"), statSkipTTL)
}

func readDesktopSelectedModelCachedForPath(statePath string, statSkipTTL time.Duration) (id, displayName string) {
	if statePath == "" {
		return "", ""
	}
	now := time.Now()

	if statSkipTTL > 0 {
		desktopSelectedModelCache.mu.RLock()
		if entry := desktopSelectedModelCache.entries[statePath]; entry != nil && now.Sub(entry.checkedAt) < statSkipTTL {
			raw := entry.rawModel
			desktopSelectedModelCache.mu.RUnlock()
			return resolveDesktopSelectedModelIDAndName(raw)
		}
		desktopSelectedModelCache.mu.RUnlock()
	}

	fi, statErr := os.Stat(statePath)
	exists := statErr == nil && !fi.IsDir()
	var modNano, size int64
	if exists {
		modNano = fi.ModTime().UnixNano()
		size = fi.Size()
	}

	desktopSelectedModelCache.mu.RLock()
	if entry := desktopSelectedModelCache.entries[statePath]; entry != nil &&
		entry.exists == exists &&
		entry.modTimeNano == modNano &&
		entry.size == size {
		raw := entry.rawModel
		desktopSelectedModelCache.mu.RUnlock()
		if statSkipTTL > 0 {
			desktopSelectedModelCache.mu.Lock()
			if entry2 := desktopSelectedModelCache.entries[statePath]; entry2 != nil &&
				entry2.exists == exists &&
				entry2.modTimeNano == modNano &&
				entry2.size == size {
				entry2.checkedAt = now
			}
			desktopSelectedModelCache.mu.Unlock()
		}
		return resolveDesktopSelectedModelIDAndName(raw)
	}
	desktopSelectedModelCache.mu.RUnlock()

	raw := ""
	if exists && size > 0 {
		if data, readErr := os.ReadFile(statePath); readErr == nil && len(data) > 0 {
			raw = extractLastSelectedAgentModelBytes(data)
		}
	}

	desktopSelectedModelCache.mu.Lock()
	if desktopSelectedModelCache.entries == nil || len(desktopSelectedModelCache.entries) >= 8 {
		desktopSelectedModelCache.entries = make(map[string]*desktopSelectedModelCacheEntry)
	}
	desktopSelectedModelCache.entries[statePath] = &desktopSelectedModelCacheEntry{
		checkedAt:   now,
		exists:      exists,
		modTimeNano: modNano,
		size:        size,
		rawModel:    raw,
	}
	desktopSelectedModelCache.path = statePath
	desktopSelectedModelCache.checkedAt = now
	desktopSelectedModelCache.exists = exists
	desktopSelectedModelCache.modTimeNano = modNano
	desktopSelectedModelCache.size = size
	desktopSelectedModelCache.rawModel = raw
	desktopSelectedModelCache.mu.Unlock()

	return resolveDesktopSelectedModelIDAndName(raw)
}

// readDesktopSelectedModel reads Antigravity Desktop's currently selected model
// from ~/.gemini/antigravity/antigravity_state.pbtxt (`last_selected_agent_model`).
func readDesktopSelectedModel() (id, displayName string) {
	return readDesktopSelectedModelCached(0)
}

// buildModelsPayload builds the /gateway/models response payload so both HandleModels
// and GET /gateway/bootstrap return identical model metadata without duplicating logic.
func (p *Proxy) buildModelsPayload(ctx context.Context, forceRefresh bool) ModelsResponse {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := p.syncLiveModels(ctx, forceRefresh, 0); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		slog.Warn("[Models] refresh failed, serving cached/fallback list", "err", err)
	}
	isCLI := p.IsCLIUpstream()
	var rawExec string
	if !isCLI {
		rawExec = readDesktopOrchestratorExecutorModel()
		if rawExec != liveModels.currentPreferredExec() {
			liveModels.reapplyOrchestratorExecutor(rawExec)
		}
	}
	res, _ := liveModels.snapshotForUpstream(isCLI)
	res.DesktopActiveModel, res.DesktopActiveModelName = readDesktopSelectedModel()
	if !isCLI {
		res.OrchestratorExecutorModel = liveModels.resolveOrchestratorExecutorModelID(rawExec)
	}
	activeEmail := p.resolveActiveAccountEmail(forceRefresh)
	res.AccountEmail = activeEmail
	if prefs, err := loadModelPreferencesForAccount(activeEmail); err == nil {
		if !isCLI {
			prefs.OrchestratorExecutorModel = res.OrchestratorExecutorModel
		}
		res.ModelPreferences = &prefs
	}
	return res
}

// HandleModels handles GET/POST /gateway/models.
func (p *Proxy) HandleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	forceRefresh := r.URL.Query().Get("refresh") == "1"
	res := p.buildModelsPayload(r.Context(), forceRefresh)
	data, err := json.Marshal(res)
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}
