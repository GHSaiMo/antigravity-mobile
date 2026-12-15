package cockpit

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/procutil"
)

// ModelTokenBreakdown represents per-model token usage, reference cost, and 7-day speed medians.
type ModelTokenBreakdown struct {
	Model        string  `json:"model"`
	Total        int64   `json:"total"`
	Input        int64   `json:"input"`
	Output       int64   `json:"output"`
	CacheRead    int64   `json:"cache_read"`
	Thinking     int64   `json:"thinking"`
	Steps        int     `json:"steps"`
	CostUSD      float64 `json:"cost_usd"`
	MedianTPS    float64 `json:"median_tps,omitempty"`
	MedianTTFT   float64 `json:"median_ttft_sec,omitempty"`
	SpeedSamples int     `json:"speed_samples,omitempty"`
}

// DailyTokenRecord represents the aggregated token usage and cost for a single calendar day.
type DailyTokenRecord struct {
	Date         string                          `json:"date"`
	Total        int64                           `json:"total"`
	Input        int64                           `json:"input"`
	Output       int64                           `json:"output"`
	CacheRead    int64                           `json:"cache_read"`
	Thinking     int64                           `json:"thinking"`
	Steps        int                             `json:"steps"`
	CostUSD      float64                         `json:"cost_usd"`
	Models       map[string]int64                `json:"models,omitempty"`
	ModelDetails map[string]*ModelTokenBreakdown `json:"model_details,omitempty"`
}

// TokenHistorySummary represents overall high-level statistics across all sessions.
type TokenHistorySummary struct {
	TotalTokens        int64   `json:"total_tokens"`
	TodayTokens        int64   `json:"today_tokens"`
	Last7dTokens       int64   `json:"last_7d_tokens"`
	ThisMonthTokens    int64   `json:"this_month_tokens,omitempty"`
	ThisMonthCostUSD   float64 `json:"this_month_cost_usd,omitempty"`
	DesktopTokens      int64   `json:"desktop_tokens"`
	CLITokens          int64   `json:"cli_tokens"`
	EstimatedCostUSD   float64 `json:"estimated_cost_usd"`
	EstimatedCostCNY   float64 `json:"estimated_cost_cny"`
	PlanTier           string  `json:"plan_tier,omitempty"`
	PlanMonthlyUSD     float64 `json:"plan_monthly_usd,omitempty"`
	MonthlyROIMultiple float64 `json:"monthly_roi_multiple,omitempty"`
	ActiveDays         int     `json:"active_days"`
	TotalSteps         int     `json:"total_steps"`
}

// TokenHistoryResponse is the full payload returned to the frontend.
type TokenHistoryResponse struct {
	UpdatedAt    int64                 `json:"updated_at"`
	Summary      TokenHistorySummary   `json:"summary"`
	DailyMatrix  []DailyTokenRecord    `json:"daily_matrix"`
	ModelSummary []ModelTokenBreakdown `json:"model_summary,omitempty"`
	FXRates      map[string]float64    `json:"fx_rates,omitempty"`
	FXUpdatedAt  int64                 `json:"fx_updated_at,omitempty"`
}

type ledgerSession struct {
	Source      string                      `json:"source"`
	Size        int64                       `json:"size"`
	ModTimeNano int64                       `json:"mod_time_nano"`
	Days        map[string]DailyTokenRecord `json:"days"`
}

type tokenHistoryLedger struct {
	Version  int                      `json:"version"`
	Sessions map[string]ledgerSession `json:"sessions"`
}

type transcriptJob struct {
	convID      string
	path        string
	source      string
	dbOnly      bool
	hasStat     bool
	size        int64
	modTimeNano int64
}

const currentTokenHistoryLedgerVersion = 5

type parsedTranscriptRecord struct {
	stepIndex int
	dateKey   string
	ts        time.Time
	input     int64
	output    int64
	cacheRead int64
	thinking  int64
	total     int64
	model     string
	source    string // "desktop" or "cli"
	callID    string
}

type tokenHistoryFlight struct {
	done       chan struct{}
	ledgerPath string
	resp       *TokenHistoryResponse
	err        error
}

var (
	historyMu             sync.RWMutex
	cachedHistoryResp     *TokenHistoryResponse
	cachedHistoryAt       time.Time
	cachedHistoryDayKey   string
	cachedHistoryPlanTier string
	cachedLedger          *tokenHistoryLedger
	cachedLedgerPath      string
	ledgerSeq             uint64

	ledgerSaveMu    sync.Mutex
	ledgerSavedSeq  uint64
	ledgerSavedPath string

	historyFlightMu sync.Mutex
	historyFlight   *tokenHistoryFlight
)

// CalculateCostUSD is defined in pricing.go using dynamic models.dev rates + built-in 2026 rate card.

// isSafeConvID validates conversation/cascade identifiers before joining paths or querying SQLite.
func isSafeConvID(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 128 || strings.HasPrefix(s, "-") || !IsSafeAccountIdentifier(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

type transcriptChatModelUsageLite struct {
	InputTokens              float64 `json:"inputTokens"`
	OutputTokens             float64 `json:"outputTokens"`
	CacheCreationTokens      float64 `json:"cacheCreationTokens"`
	CacheCreationInputTokens float64 `json:"cacheCreationInputTokens"`
	CacheReadTokens          float64 `json:"cacheReadTokens"`
	ThinkingOutputTokens     float64 `json:"thinkingOutputTokens"`
	ResponseID               string  `json:"responseId"`
}

type transcriptChatModelLite struct {
	Model string                        `json:"model"`
	Usage *transcriptChatModelUsageLite `json:"usage"`
}

// transcriptStepLite decodes only token/model metadata fields and intentionally omits
// multi-MB "content", "thinking", and "tool_calls" payloads to avoid heap amplification (P1-3).
type transcriptStepLite struct {
	Type                     string                   `json:"type"`
	StepIndex                *float64                 `json:"step_index"`
	CreatedAt                string                   `json:"created_at"`
	Model                    string                   `json:"model"`
	InputTokens              float64                  `json:"input_tokens"`
	OutputTokens             float64                  `json:"output_tokens"`
	CacheCreationTokens      float64                  `json:"cache_creation_tokens"`
	CacheCreationInputTokens float64                  `json:"cache_creation_input_tokens"`
	CacheReadTokens          float64                  `json:"cache_read_tokens"`
	ThinkingOutputTokens     float64                  `json:"thinking_output_tokens"`
	CallID                   string                   `json:"callId"`
	ResponseID               string                   `json:"responseId"`
	ChatModel                *transcriptChatModelLite `json:"chatModel"`
}

type transcriptContentEnvelope struct {
	Type    string `json:"type"`
	Content string `json:"content"`
}

func parseTranscriptTimestamp(createdAt string) (time.Time, bool) {
	if len(createdAt) < 10 {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, createdAt); err == nil {
		return t, true
	} else if t, err := time.Parse(time.RFC3339, createdAt); err == nil {
		return t, true
	} else if t, err := time.Parse("2006-01-02T15:04:05Z07:00", createdAt); err == nil {
		return t, true
	} else if t, err := time.ParseInLocation("2006-01-02T15:04:05", createdAt, time.Local); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func parseTranscriptDateKey(createdAt string) string {
	if len(createdAt) < 10 {
		return ""
	}
	if t, ok := parseTranscriptTimestamp(createdAt); ok {
		return t.Local().Format("2006-01-02")
	}
	return createdAt[:10]
}

// parseModelFromUserSettings extracts the model display name from <USER_SETTINGS_CHANGE> in USER_INPUT steps.
func parseModelFromUserSettings(raw map[string]interface{}) string {
	rawType, _ := raw["type"].(string)
	content, _ := raw["content"].(string)
	return parseModelFromUserSettingsText(rawType, content)
}

func parseModelFromUserSettingsText(rawType, content string) string {
	if rawType != "USER_INPUT" {
		return ""
	}
	if !strings.Contains(content, "`Model Selection`") {
		return ""
	}

	startTag := "<USER_SETTINGS_CHANGE>"
	endTag := "</USER_SETTINGS_CHANGE>"
	sIdx := strings.Index(content, startTag)
	if sIdx == -1 {
		return ""
	}
	block := content[sIdx+len(startTag):]
	if eIdx := strings.Index(block, endTag); eIdx != -1 {
		block = block[:eIdx]
	}

	needle := "`Model Selection`"
	mIdx := strings.Index(block, needle)
	if mIdx == -1 {
		return ""
	}
	block = block[mIdx+len(needle):]

	toIdx := strings.Index(block, " to ")
	if toIdx == -1 {
		return ""
	}
	rem := strings.TrimSpace(block[toIdx+len(" to "):])

	for _, delim := range []string{". No need", ".\n", ".\r", "\n", "</"} {
		if idx := strings.Index(rem, delim); idx != -1 {
			rem = rem[:idx]
		}
	}
	rem = strings.TrimSuffix(rem, ".")
	model := strings.TrimSpace(rem)

	// Guard against code injection, excessive length, or malformed strings
	if len(model) == 0 || len(model) > 60 || strings.ContainsAny(model, "{};\"\n\r") {
		return ""
	}
	return normalizeModelDisplayName(model)
}

func parseTranscriptFile(filePath, source string) []parsedTranscriptRecord {
	return parseTranscriptFileWithConvID(filePath, "", source)
}

func parseTranscriptFileWithConvID(filePath, convID, source string) []parsedTranscriptRecord {
	var cache *tokenHistoryScanCache
	if isSafeConvID(convID) {
		cache = newTokenHistoryScanCache(false)
		cache.registerCandidateConvID(source, convID)
	}
	return parseTranscriptFileCached(filePath, convID, source, cache)
}

func parseTranscriptFileCached(filePath, convID, source string, cache *tokenHistoryScanCache) []parsedTranscriptRecord {
	if convID != "" && !isSafeConvID(convID) {
		return nil
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	var records []parsedTranscriptRecord
	scanner := bufio.NewScanner(f)
	// Allow JSONL lines up to 16MB so large turns with embedded tool output or thoughts
	// are never dropped during token history aggregation.
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	currentModel := ""
	parentConvID := ""
	fallbackDateKey := ""
	var stepDates map[int]string

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		// Tight field-name pre-filter before any JSON decoding so prose mentioning "token" or "Model"
		// never unmarshals multi-MB step content.
		hasUsageOrChatModel := bytes.Contains(line, []byte(`"input_tokens"`)) ||
			bytes.Contains(line, []byte(`"output_tokens"`)) ||
			bytes.Contains(line, []byte(`"cache_read_tokens"`)) ||
			bytes.Contains(line, []byte(`"cache_creation_tokens"`)) ||
			bytes.Contains(line, []byte(`"cache_creation_input_tokens"`)) ||
			bytes.Contains(line, []byte(`"thinking_output_tokens"`)) ||
			bytes.Contains(line, []byte(`"chatModel"`))
		maybeUserSettings := bytes.Contains(line, []byte(`"USER_INPUT"`)) && bytes.Contains(line, []byte("`Model Selection`"))
		maybeSubagentHeader := parentConvID == "" && bytes.Contains(line, []byte(`"SYSTEM_MESSAGE"`)) && bytes.Contains(line, []byte("sender="))
		maybePlannerStep := !hasUsageOrChatModel && bytes.Contains(line, []byte(`"PLANNER_RESPONSE"`))
		if !hasUsageOrChatModel && !maybeUserSettings && !maybeSubagentHeader && !maybePlannerStep {
			continue
		}

		if maybeSubagentHeader || maybeUserSettings {
			var env transcriptContentEnvelope
			if err := json.Unmarshal(line, &env); err == nil {
				if parentConvID == "" && maybeSubagentHeader {
					if p := parseParentConvIDFromSystemMessageText(env.Type, env.Content); p != "" {
						parentConvID = p
					}
				}
				if maybeUserSettings {
					if m := parseModelFromUserSettingsText(env.Type, env.Content); m != "" && !strings.EqualFold(m, "default") {
						currentModel = m
					}
				}
			}
			if !hasUsageOrChatModel && !maybePlannerStep {
				continue
			}
		}

		var step transcriptStepLite
		if err := json.Unmarshal(line, &step); err != nil {
			continue
		}

		var inp, outp, capTokens, cacheCreate, thinking int64
		var callID string
		stepIndex := -1
		if step.StepIndex != nil {
			stepIndex = int(*step.StepIndex)
		}
		dateKey := parseTranscriptDateKey(step.CreatedAt)
		if dateKey != "" {
			if fallbackDateKey == "" {
				fallbackDateKey = dateKey
			}
			if stepIndex >= 0 {
				if stepDates == nil {
					stepDates = make(map[int]string)
				}
				stepDates[stepIndex] = dateKey
			}
		}

		// Newer Antigravity builds write top-level "model" directly on PLANNER_RESPONSE steps.
		if rawModel := strings.TrimSpace(step.Model); rawModel != "" {
			if resolved := resolveGenMetadataModelName("", rawModel, rawModel); resolved != "" && !strings.EqualFold(resolved, "default") {
				currentModel = resolved
			}
		}

		inp = int64(step.InputTokens)
		outp = int64(step.OutputTokens)
		capTokens = int64(step.CacheReadTokens)
		cacheCreate = int64(step.CacheCreationTokens)
		if cacheCreate == 0 {
			cacheCreate = int64(step.CacheCreationInputTokens)
		}
		thinking = int64(step.ThinkingOutputTokens)

		// Check chatModel metadata (extract model even if top-level token fields are present)
		if cm := step.ChatModel; cm != nil {
			if cm.Model != "" {
				if resolved := resolveGenMetadataModelName("", cm.Model, cm.Model); resolved != "" && !strings.EqualFold(resolved, "default") {
					currentModel = resolved
				}
			}
			if inp == 0 && outp == 0 && capTokens == 0 && cacheCreate == 0 && cm.Usage != nil {
				inp = int64(cm.Usage.InputTokens)
				outp = int64(cm.Usage.OutputTokens)
				capTokens = int64(cm.Usage.CacheReadTokens)
				cacheCreate = int64(cm.Usage.CacheCreationTokens)
				if cacheCreate == 0 {
					cacheCreate = int64(cm.Usage.CacheCreationInputTokens)
				}
				thinking = int64(cm.Usage.ThinkingOutputTokens)
				callID = cm.Usage.ResponseID
			}
		}
		if cacheCreate > 0 {
			inp += cacheCreate
		}

		if step.CallID != "" {
			callID = step.CallID
		} else if step.ResponseID != "" {
			callID = step.ResponseID
		}

		tot := inp + outp + capTokens
		if tot > 0 && dateKey != "" {
			parsedTS, _ := parseTranscriptTimestamp(step.CreatedAt)
			records = append(records, parsedTranscriptRecord{
				stepIndex: stepIndex,
				dateKey:   dateKey,
				ts:        parsedTS,
				input:     inp,
				output:    outp,
				cacheRead: capTokens,
				thinking:  thinking,
				total:     tot,
				model:     currentModel,
				source:    source,
				callID:    callID,
			})
		}
	}

	if currentModel != "" {
		for i := range records {
			if records[i].model == "" {
				records[i].model = currentModel
			}
		}
	}

	if len(records) == 0 && convID != "" {
		if fallbackDateKey == "" {
			if st, statErr := os.Stat(filePath); statErr == nil {
				fallbackDateKey = st.ModTime().Local().Format("2006-01-02")
			}
		}
		records = synthesizeRecordsFromGenMetadata(convID, source, currentModel, stepDates, fallbackDateKey, cache)
	}

	if hasUnresolvedModel(records) && convID != "" {
		resolveMissingRecordModels(records, convID, parentConvID, source, cache)
	}

	if len(records) > 0 && convID != "" {
		backfillThinkingFromGenMetadata(records, convID, source, cache)
	}

	// Feed recent (<= 8d) timestamped records into the quota pool usage event log so
	// bucket token estimates calibrate even across restarts without extra disk scans.
	recentCutoff := time.Now().Add(-poolUsageRetention)
	for _, r := range records {
		if !r.ts.IsZero() && r.ts.After(recentCutoff) && r.model != "" {
			rid := r.callID
			if rid == "" && convID != "" && r.stepIndex >= 0 {
				rid = convID + ":" + strconv.Itoa(r.stepIndex)
			}
			RecordPoolUsageEvent(r.ts, r.model, r.input, r.cacheRead, r.output, rid)
		}
	}

	return records
}

func hasUnresolvedModel(records []parsedTranscriptRecord) bool {
	for _, r := range records {
		if r.model == "" {
			return true
		}
	}
	return false
}

// parseParentConvIDFromSystemMessage extracts sender=<uuid> from subagent SYSTEM_MESSAGE steps.
func parseParentConvIDFromSystemMessage(raw map[string]interface{}) string {
	rawType, _ := raw["type"].(string)
	content, _ := raw["content"].(string)
	return parseParentConvIDFromSystemMessageText(rawType, content)
}

func parseParentConvIDFromSystemMessageText(rawType, content string) string {
	if rawType != "SYSTEM_MESSAGE" || content == "" {
		return ""
	}
	const needle = "sender="
	idx := strings.Index(content, needle)
	if idx == -1 {
		return ""
	}
	rem := content[idx+len(needle):]
	end := strings.IndexAny(rem, " \t\r\n")
	if end != -1 {
		rem = rem[:end]
	}
	rem = strings.TrimSpace(rem)
	// Subagent parent senders are UUIDs/safe IDs (>=16 chars); reject non-UUID or traversal strings.
	if len(rem) < 16 || !isSafeConvID(rem) {
		return ""
	}
	return rem
}

type genMetadataModelEntry struct {
	lastStepIndex   int
	modelName       string
	inputTokens     int64
	outputTokens    int64
	cacheReadTokens int64
	thinkingTokens  int64
	responseID      string
}

var knownModelDisplayNames = map[string]string{
	"model_placeholder_m26":        "Claude Opus 4.6 (Thinking)",
	"claude-opus-4-6":              "Claude Opus 4.6 (Thinking)",
	"claude-opus-4-6-thinking":     "Claude Opus 4.6 (Thinking)",
	"model_placeholder_m35":        "Claude Sonnet 4.6 (Thinking)",
	"claude-sonnet-4-6":            "Claude Sonnet 4.6 (Thinking)",
	"claude-sonnet-4-6-thinking":   "Claude Sonnet 4.6 (Thinking)",
	"claude-opus-4-5":              "Claude Opus 4.5",
	"claude-sonnet-4-5":            "Claude Sonnet 4.5",
	"model_placeholder_m36":        "Gemini 3.1 Pro (Low)",
	"gemini-3.1-pro-low":           "Gemini 3.1 Pro (Low)",
	"model_placeholder_m37":        "Gemini 3.1 Pro (High)",
	"gemini-3.1-pro-high":          "Gemini 3.1 Pro (High)",
	"model_placeholder_m318":       "Gemini 3.8 Flash (High)",
	"gemini-3.8-flash-high":        "Gemini 3.8 Flash (High)",
	"model_placeholder_m319":       "Gemini 3.8 Flash (Medium)",
	"gemini-3.8-flash-medium":      "Gemini 3.8 Flash (Medium)",
	"model_placeholder_m320":       "Gemini 3.8 Flash (Low)",
	"gemini-3.8-flash-low":         "Gemini 3.8 Flash (Low)",
	"model_placeholder_m322":       "Gemini 3.8 Flash",
	"gemini-3.8-flash-tiered":      "Gemini 3.8 Flash",
	"gemini-3.5-flash-lite":        "Gemini 3.5 Flash Lite",
	"model_placeholder_m400":       "Claude Opus 5.5 (Low)",
	"claude-opus-5-5-low":          "Claude Opus 5.5 (Low)",
	"model_placeholder_m401":       "Claude Opus 5.5 (Medium)",
	"claude-opus-5-5-medium":       "Claude Opus 5.5 (Medium)",
	"model_placeholder_m402":       "Claude Opus 5.5 (High)",
	"claude-opus-5-5-high":         "Claude Opus 5.5 (High)",
	"claude-opus-5-5-xhigh":        "Claude Opus 5.5 (XHigh)",
	"model_placeholder_m403":       "Claude Sonnet 5.5 (Low)",
	"claude-sonnet-5-5-low":        "Claude Sonnet 5.5 (Low)",
	"model_placeholder_m404":       "Claude Sonnet 5.5 (Medium)",
	"claude-sonnet-5-5-medium":     "Claude Sonnet 5.5 (Medium)",
	"model_placeholder_m405":       "Claude Sonnet 5.5 (High)",
	"claude-sonnet-5-5-high":       "Claude Sonnet 5.5 (High)",
	"claude-sonnet-5-5-xhigh":      "Claude Sonnet 5.5 (XHigh)",
	"model_placeholder_m417":       "Gemini 4 Argon (High)",
	"gemini-4-argon-high":          "Gemini 4 Argon (High)",
	"model_placeholder_m418":       "Gemini 4 Argon (Medium)",
	"gemini-4-argon-medium":        "Gemini 4 Argon (Medium)",
	"model_placeholder_m419":       "Gemini 4 Argon (Low)",
	"gemini-4-argon-low":           "Gemini 4 Argon (Low)",
	"model_placeholder_m420":       "Gemini 4 Carbon (High)",
	"model_placeholder_m427":       "Gemini 4 Carbon (High)",
	"gemini-4-carbon-high":         "Gemini 4 Carbon (High)",
	"model_placeholder_m421":       "Gemini 4 Carbon (Medium)",
	"gemini-4-carbon-medium":       "Gemini 4 Carbon (Medium)",
	"model_placeholder_m422":       "Gemini 4 Carbon (Low)",
	"gemini-4-carbon-low":          "Gemini 4 Carbon (Low)",
	"model_placeholder_m525":       "Gemini 4 Hydrogen (High)",
	"gemini-4-hydrogen-high":       "Gemini 4 Hydrogen (High)",
	"gemini-4-hydrogen-tiered-high": "Gemini 4 Hydrogen (High)",
	"model_placeholder_m526":       "Gemini 4 Hydrogen (Medium)",
	"gemini-4-hydrogen-medium":     "Gemini 4 Hydrogen (Medium)",
	"model_placeholder_m527":       "Gemini 4 Hydrogen (Low)",
	"gemini-4-hydrogen-low":        "Gemini 4 Hydrogen (Low)",
	"model_placeholder_m528":       "Gemini 4 Hydrogen (XHigh)",
	"gemini-4-hydrogen-xhigh":      "Gemini 4 Hydrogen (XHigh)",
	"gemini-4-hydrogen-tiered-xhigh": "Gemini 4 Hydrogen (XHigh)",
	"model_placeholder_m530":       "Gemini 4 Hydrogen (High)",
	"model_placeholder_m531":       "Gemini 4 Hydrogen (XHigh)",
	"model_placeholder_m532":       "Gemini 4 Neon (High)",
	"gemini-4-neon-high":           "Gemini 4 Neon (High)",
	"model_placeholder_m533":       "Gemini 4 Neon (Medium)",
	"gemini-4-neon-medium":         "Gemini 4 Neon (Medium)",
	"model_placeholder_m534":       "Gemini 4 Neon (Low)",
	"gemini-4-neon-low":            "Gemini 4 Neon (Low)",
	"model_placeholder_m535":       "Gemini 4 Neon (XHigh)",
	"gemini-4-neon-xhigh":          "Gemini 4 Neon (XHigh)",
	"model_placeholder_m537":       "Orchestrator (Neon)",
	"gemini-pro-orchestrator-neon": "Orchestrator (Neon)",
	"model_placeholder_m667":       "Orchestrator (Carbon)",
	"gemini-pro-orchestrator":      "Orchestrator (Carbon)",
	"model_placeholder_m681":       "Orchestrator (Argon)",
	"gemini-pro-orchestrator-argon": "Orchestrator (Argon)",
	"model_placeholder_m669":       "Gemini 4 Hydrogen (Orchestrator)",
	"gemini-flash-worker-agy":      "Gemini 4 Hydrogen (Orchestrator)",
	"gpt-oss-120b-medium":          "GPT-OSS 120B (Medium)",
}

func normalizeModelDisplayName(name string) string {
	n := strings.TrimSpace(name)
	switch n {
	case "Gemini 4 Neon (Extra)":
		return "Gemini 4 Neon (XHigh)"
	case "Gemini 4 Hydrogen (Extra)":
		return "Gemini 4 Hydrogen (XHigh)"
	}
	return n
}

// LookupKnownModelDisplayName returns the canonical human-readable display name for a known
// model enum or slug (e.g. "MODEL_PLACEHOLDER_M669" / "gemini-flash-worker-agy" ->
// "Gemini 4 Hydrogen (Orchestrator)"), or "" when unknown.
func LookupKnownModelDisplayName(key string) string {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return ""
	}
	if mapped, ok := knownModelDisplayNames[k]; ok {
		return mapped
	}
	return ""
}

// ResolveModelDisplayName resolves a human-readable model display name from GeneratorMetadata
// displayName, responseModel slug, and model enum fields.
func ResolveModelDisplayName(displayName, slug, modelEnum string) string {
	return resolveGenMetadataModelName(displayName, slug, modelEnum)
}

func resolveGenMetadataModelName(displayName, slug, modelEnum string) string {
	if dn := strings.TrimSpace(displayName); dn != "" {
		return normalizeModelDisplayName(dn)
	}
	if enumKey := strings.ToLower(strings.TrimSpace(modelEnum)); enumKey != "" {
		if mapped, ok := knownModelDisplayNames[enumKey]; ok {
			return mapped
		}
	}
	if slugKey := strings.ToLower(strings.TrimSpace(slug)); slugKey != "" {
		if mapped, ok := knownModelDisplayNames[slugKey]; ok {
			return mapped
		}
		return prettifyModelSlug(slug)
	}
	return strings.TrimSpace(modelEnum)
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func prettifyModelSlug(slug string) string {
	s := strings.TrimSpace(slug)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "-") {
		return normalizeModelDisplayName(s)
	}
	rawParts := strings.Split(s, "-")
	var filtered []string
	for _, p := range rawParts {
		if p != "" {
			filtered = append(filtered, p)
		}
	}
	if len(filtered) == 0 {
		return s
	}

	// Extract trailing tier/mode suffix into parentheses (e.g. claude-opus-5-5-high -> Claude Opus 5.5 (High))
	suffix := ""
	if len(filtered) >= 2 {
		last := strings.ToLower(filtered[len(filtered)-1])
		switch last {
		case "low":
			suffix = "Low"
		case "medium":
			suffix = "Medium"
		case "high":
			suffix = "High"
		case "xhigh", "extra":
			suffix = "XHigh"
		case "thinking":
			suffix = "Thinking"
		}
		if suffix != "" {
			filtered = filtered[:len(filtered)-1]
		}
	}

	var out []string
	for i := 0; i < len(filtered); i++ {
		p := filtered[i]
		// Merge adjacent numeric major-minor segments (e.g. "5", "5" -> "5.5", "4", "6" -> "4.6").
		if isAllDigits(p) && i+1 < len(filtered) && isAllDigits(filtered[i+1]) && len(p) <= 2 && len(filtered[i+1]) <= 2 {
			out = append(out, p+"."+filtered[i+1])
			i++
			continue
		}
		switch strings.ToLower(p) {
		case "gpt":
			out = append(out, "GPT")
		case "oss":
			out = append(out, "OSS")
		default:
			out = append(out, strings.ToUpper(p[:1])+p[1:])
		}
	}
	res := strings.Join(out, " ")
	if suffix != "" {
		res += " (" + suffix + ")"
	}
	return normalizeModelDisplayName(res)
}

type antigravityDataRoot struct {
	dir    string
	source string
}

func antigravityDataRootsForHistory() []antigravityDataRoot {
	var roots []antigravityDataRoot
	seen := make(map[string]bool)
	addRoot := func(dir, source string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		if seen[clean] {
			return
		}
		seen[clean] = true
		roots = append(roots, antigravityDataRoot{dir: clean, source: source})
	}
	classifySource := func(dir string) string {
		if strings.EqualFold(filepath.Base(filepath.Clean(dir)), "antigravity-cli") {
			return "cli"
		}
		return "desktop"
	}

	if config.StrictAntigravityDataDirEnabled() {
		if customDir := config.ExplicitAntigravityDataDir(); customDir != "" {
			addRoot(customDir, classifySource(customDir))
		}
		return roots
	}
	if customDir := config.ExplicitAntigravityDataDir(); customDir != "" {
		addRoot(customDir, classifySource(customDir))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if envDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); envDir != "" && isPathWithinHomeDir(home, envDir) {
			addRoot(envDir, classifySource(envDir))
		}
		addRoot(filepath.Join(home, ".gemini", "antigravity"), "desktop")
		addRoot(filepath.Join(home, ".gemini", "antigravity-cli"), "cli")
	}
	return roots
}

func orderedAntigravityDataRootsForSource(source string) []antigravityDataRoot {
	roots := antigravityDataRootsForHistory()
	if len(roots) <= 1 {
		return roots
	}
	wantSrc := "desktop"
	if source == "cli" {
		wantSrc = "cli"
	}
	ordered := make([]antigravityDataRoot, 0, len(roots))
	for _, r := range roots {
		if r.source == wantSrc {
			ordered = append(ordered, r)
		}
	}
	for _, r := range roots {
		if r.source != wantSrc {
			ordered = append(ordered, r)
		}
	}
	return ordered
}

func conversationDBCandidates(convID, source string) []string {
	convID = strings.TrimSpace(convID)
	if !isSafeConvID(convID) {
		return nil
	}
	roots := orderedAntigravityDataRootsForSource(source)
	if len(roots) == 0 {
		return nil
	}
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		out = append(out, filepath.Join(r.dir, "conversations", convID+".db"))
	}
	return out
}

func conversationDBExists(convID, source string) bool {
	for _, p := range conversationDBCandidates(convID, source) {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

func loadGenMetadataModels(convID, source string) []genMetadataModelEntry {
	for _, dbPath := range conversationDBCandidates(convID, source) {
		st, err := os.Stat(dbPath)
		if err != nil || st.IsDir() {
			continue
		}
		blobs, err := queryGenMetadataBlobs(dbPath)
		if err != nil || len(blobs) == 0 {
			continue
		}
		var entries []genMetadataModelEntry
		for _, blob := range blobs {
			entry := parseGenMetadataBlobDetailed(blob)
			if entry.modelName != "" || entry.inputTokens+entry.outputTokens+entry.cacheReadTokens > 0 {
				entries = append(entries, entry)
			}
		}
		if len(entries) > 0 {
			return entries
		}
	}
	return nil
}

func loadGenMetadataModelsCached(convID, source string, cache *tokenHistoryScanCache) []genMetadataModelEntry {
	if cache == nil {
		return loadGenMetadataModels(convID, source)
	}
	cacheKey := source + ":" + convID
	cache.mu.Lock()
	if entries, ok := cache.genMetaBySession[cacheKey]; ok {
		cache.mu.Unlock()
		return entries
	}
	cache.mu.Unlock()

	entries := loadGenMetadataModels(convID, source)
	cache.mu.Lock()
	if existing, ok := cache.genMetaBySession[cacheKey]; ok {
		cache.mu.Unlock()
		return existing
	}
	cache.genMetaBySession[cacheKey] = entries
	cache.mu.Unlock()
	return entries
}

type runtimeModelCacheEntry struct {
	dbPath    string
	size      int64
	modTime   int64
	checkedAt time.Time
	model     string
}

var (
	runtimeModelCacheMu sync.Mutex
	runtimeModelCache   = make(map[string]runtimeModelCacheEntry)
)

const (
	runtimeModelCacheMaxEntries = 512
	runtimeModelNegativeTTL     = 5 * time.Second
)

// ClearRuntimeModelCache clears the in-memory conversation runtime model cache (used in tests).
func ClearRuntimeModelCache() {
	runtimeModelCacheMu.Lock()
	runtimeModelCache = make(map[string]runtimeModelCacheEntry)
	runtimeModelCacheMu.Unlock()
}

// ResolveConversationRuntimeModel reads the latest actual LLM display name recorded in a
// conversation's local SQLite gen_metadata table (pure Go, zero external deps, mtime-cached).
// Returns "" when the conversation has no local DB or has not yet recorded a non-default model.
func ResolveConversationRuntimeModel(convID string) string {
	convID = strings.TrimSpace(convID)
	if !isSafeConvID(convID) {
		return ""
	}
	now := time.Now()

	var dbPath string
	var fileSize, modTime int64
	for _, src := range []string{"desktop", "cli"} {
		for _, cand := range conversationDBCandidates(convID, src) {
			if s, m, ok := statSQLiteWithWAL(cand); ok {
				dbPath = cand
				fileSize = s
				modTime = m
				break
			}
		}
		if dbPath != "" {
			break
		}
	}

	runtimeModelCacheMu.Lock()
	if ent, ok := runtimeModelCache[convID]; ok {
		if dbPath == "" {
			if ent.dbPath == "" && now.Sub(ent.checkedAt) < runtimeModelNegativeTTL {
				runtimeModelCacheMu.Unlock()
				return ent.model
			}
		} else if ent.dbPath == dbPath && ent.size == fileSize && ent.modTime == modTime {
			if ent.model != "" || now.Sub(ent.checkedAt) < runtimeModelNegativeTTL {
				runtimeModelCacheMu.Unlock()
				return ent.model
			}
		}
	}
	runtimeModelCacheMu.Unlock()

	resolved := ""
	if dbPath != "" {
		if blobs, err := queryGenMetadataBlobs(dbPath); err == nil && len(blobs) > 0 {
			for i := len(blobs) - 1; i >= 0; i-- {
				entry := parseGenMetadataBlobDetailed(blobs[i])
				m := strings.TrimSpace(entry.modelName)
				if m != "" && !strings.EqualFold(m, "default") {
					resolved = normalizeModelDisplayName(m)
					break
				}
			}
		}
	}

	runtimeModelCacheMu.Lock()
	if len(runtimeModelCache) >= runtimeModelCacheMaxEntries {
		runtimeModelCache = make(map[string]runtimeModelCacheEntry)
	}
	runtimeModelCache[convID] = runtimeModelCacheEntry{
		dbPath:    dbPath,
		size:      fileSize,
		modTime:   modTime,
		checkedAt: now,
		model:     resolved,
	}
	runtimeModelCacheMu.Unlock()
	return resolved
}

// ConversationSessionUsage summarizes cumulative token consumption across all LLM calls in a single conversation.
type ConversationSessionUsage struct {
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	ThinkingTokens   int64
	Steps            int
	CacheHitRate     *float64
	EstimatedCostUSD float64
}

type sessionUsageCacheEntry struct {
	dbPath        string
	size          int64
	modTime       int64
	fallbackModel string
	checkedAt     time.Time
	usage         *ConversationSessionUsage
}

type subagentChildrenDBStamp struct {
	path    string
	size    int64
	modTime int64
}

var (
	sessionUsageCacheMu sync.Mutex
	sessionUsageCache   = make(map[string]sessionUsageCacheEntry)

	subagentChildrenCacheMu sync.Mutex
	subagentChildrenBySrc   = make(map[string]map[string][]string)
	subagentChildrenStamps  = make(map[string]subagentChildrenDBStamp)
	subagentChildrenChecked = make(map[string]time.Time)
)

// ClearSessionUsageCache clears the in-memory per-conversation session token usage cache (used in tests).
func ClearSessionUsageCache() {
	sessionUsageCacheMu.Lock()
	sessionUsageCache = make(map[string]sessionUsageCacheEntry)
	sessionUsageCacheMu.Unlock()
	ClearSubagentChildrenCache()
}

// ClearSubagentChildrenCache clears the cached parent->children map loaded from conversation_summaries.db.
func ClearSubagentChildrenCache() {
	subagentChildrenCacheMu.Lock()
	subagentChildrenBySrc = make(map[string]map[string][]string)
	subagentChildrenStamps = make(map[string]subagentChildrenDBStamp)
	subagentChildrenChecked = make(map[string]time.Time)
	subagentChildrenCacheMu.Unlock()
}

func statSQLiteWithWAL(dbPath string) (size int64, modTime int64, ok bool) {
	st, err := os.Stat(dbPath)
	if err != nil || st.IsDir() {
		return 0, 0, false
	}
	size = st.Size()
	modTime = st.ModTime().UnixNano()
	if walSt, walErr := os.Stat(dbPath + "-wal"); walErr == nil && !walSt.IsDir() {
		size += walSt.Size()
		if wm := walSt.ModTime().UnixNano(); wm > modTime {
			modTime = wm
		}
	}
	return size, modTime, true
}

// LookupDirectSubagentChildren returns direct child subagent conversation IDs whose parentConversationId
// matches parentID in local conversation_summaries.db (cached by DB + WAL mtime and size).
func LookupDirectSubagentChildren(parentID string) []string {
	parentID = strings.TrimSpace(parentID)
	if !isSafeConvID(parentID) {
		return nil
	}
	now := time.Now()
	var out []string
	seen := make(map[string]struct{})
	for _, src := range []string{"desktop", "cli"} {
		childrenMap := loadSubagentChildrenMapForSource(src, now)
		for _, cid := range childrenMap[parentID] {
			if _, dup := seen[cid]; !dup {
				seen[cid] = struct{}{}
				out = append(out, cid)
			}
		}
	}
	return out
}

func loadSubagentChildrenMapForSource(source string, now time.Time) map[string][]string {
	dbPath := summariesDBPathForSource(source)
	var size, modTime int64
	if dbPath != "" {
		if s, m, ok := statSQLiteWithWAL(dbPath); ok {
			size, modTime = s, m
		} else {
			dbPath = ""
		}
	}

	subagentChildrenCacheMu.Lock()
	lastChecked := subagentChildrenChecked[source]
	stamp, hasStamp := subagentChildrenStamps[source]
	if hasStamp && stamp.path == dbPath && stamp.size == size && stamp.modTime == modTime {
		if dbPath != "" || now.Sub(lastChecked) < runtimeModelNegativeTTL {
			cached := subagentChildrenBySrc[source]
			subagentChildrenCacheMu.Unlock()
			return cached
		}
	}
	subagentChildrenCacheMu.Unlock()

	var next map[string][]string
	if dbPath != "" {
		parentByChild := loadAllParentConvIDsFromSummariesDB(source)
		if len(parentByChild) > 0 {
			next = make(map[string][]string)
			for cid, pid := range parentByChild {
				if cid != "" && pid != "" && cid != pid {
					next[pid] = append(next[pid], cid)
				}
			}
			for pid := range next {
				sort.Strings(next[pid])
			}
		}
	}

	subagentChildrenCacheMu.Lock()
	subagentChildrenBySrc[source] = next
	subagentChildrenStamps[source] = subagentChildrenDBStamp{path: dbPath, size: size, modTime: modTime}
	subagentChildrenChecked[source] = now
	subagentChildrenCacheMu.Unlock()
	return next
}

func cloneConversationSessionUsage(u *ConversationSessionUsage) *ConversationSessionUsage {
	if u == nil {
		return nil
	}
	cp := *u
	if u.CacheHitRate != nil {
		rate := *u.CacheHitRate
		cp.CacheHitRate = &rate
	}
	return &cp
}

// ResolveConversationSessionUsage sums all deduplicated LLM usage rows in a conversation's local
// SQLite gen_metadata table (pure Go, zero external deps, mtime+size-cached).
// Returns nil when the conversation has no local DB or no recorded token usage yet.
func ResolveConversationSessionUsage(convID string) *ConversationSessionUsage {
	return ResolveConversationSessionUsageWithFallbackModel(convID, "")
}

// ResolveConversationSessionUsageWithFallbackModel behaves like ResolveConversationSessionUsage,
// using fallbackModel for cost calculation when a child subagent step inherited the parent model
// ("default" or empty model name).
func ResolveConversationSessionUsageWithFallbackModel(convID, fallbackModel string) *ConversationSessionUsage {
	convID = strings.TrimSpace(convID)
	if !isSafeConvID(convID) {
		return nil
	}
	normFallback := normalizeModelDisplayName(fallbackModel)
	if strings.EqualFold(normFallback, "default") {
		normFallback = ""
	}
	now := time.Now()

	var dbPath string
	var fileSize, modTime int64
	for _, src := range []string{"desktop", "cli"} {
		for _, cand := range conversationDBCandidates(convID, src) {
			if s, m, ok := statSQLiteWithWAL(cand); ok {
				dbPath = cand
				fileSize = s
				modTime = m
				break
			}
		}
		if dbPath != "" {
			break
		}
	}

	cacheKey := convID
	if normFallback != "" {
		cacheKey = convID + "|" + normFallback
	}

	sessionUsageCacheMu.Lock()
	if ent, ok := sessionUsageCache[cacheKey]; ok {
		if dbPath == "" {
			if ent.dbPath == "" && now.Sub(ent.checkedAt) < runtimeModelNegativeTTL {
				res := cloneConversationSessionUsage(ent.usage)
				sessionUsageCacheMu.Unlock()
				return res
			}
		} else if ent.dbPath == dbPath && ent.size == fileSize && ent.modTime == modTime && ent.fallbackModel == normFallback {
			if ent.usage != nil || now.Sub(ent.checkedAt) < runtimeModelNegativeTTL {
				res := cloneConversationSessionUsage(ent.usage)
				sessionUsageCacheMu.Unlock()
				return res
			}
		}
	}
	sessionUsageCacheMu.Unlock()

	var resolved *ConversationSessionUsage
	if dbPath != "" {
		if blobs, err := queryGenMetadataBlobs(dbPath); err == nil && len(blobs) > 0 {
			seenCalls := make(map[string]bool, len(blobs))
			var totalInp, totalOut, totalCacheRead, totalThinking int64
			var totalCost float64
			var steps int
			lastModel := normFallback

			for _, blob := range blobs {
				entry := parseGenMetadataBlobDetailed(blob)
				if m := normalizeModelDisplayName(entry.modelName); m != "" && !strings.EqualFold(m, "default") {
					lastModel = m
				}
				if entry.responseID != "" {
					if seenCalls[entry.responseID] {
						continue
					}
					seenCalls[entry.responseID] = true
				}
				if entry.inputTokens+entry.outputTokens+entry.cacheReadTokens <= 0 {
					continue
				}
				totalInp += entry.inputTokens
				totalOut += entry.outputTokens
				totalCacheRead += entry.cacheReadTokens
				totalThinking += entry.thinkingTokens
				steps++

				modelForCost := normalizeModelDisplayName(entry.modelName)
				if modelForCost == "" || strings.EqualFold(modelForCost, "default") {
					modelForCost = lastModel
				}
				totalCost += CalculateCostUSD(modelForCost, entry.inputTokens, entry.cacheReadTokens, entry.outputTokens)
			}

			if steps > 0 {
				var hitRate *float64
				if promptTotal := totalInp + totalCacheRead; promptTotal > 0 {
					r := math.Round((float64(totalCacheRead)/float64(promptTotal)*100.0)*10) / 10
					hitRate = &r
				}
				resolved = &ConversationSessionUsage{
					InputTokens:      totalInp,
					OutputTokens:     totalOut,
					CacheReadTokens:  totalCacheRead,
					ThinkingTokens:   totalThinking,
					Steps:            steps,
					CacheHitRate:     hitRate,
					EstimatedCostUSD: math.Round(totalCost*10000) / 10000,
				}
			}
		}
	}

	sessionUsageCacheMu.Lock()
	if len(sessionUsageCache) >= runtimeModelCacheMaxEntries {
		sessionUsageCache = make(map[string]sessionUsageCacheEntry)
	}
	sessionUsageCache[cacheKey] = sessionUsageCacheEntry{
		dbPath:        dbPath,
		size:          fileSize,
		modTime:       modTime,
		fallbackModel: normFallback,
		checkedAt:     now,
		usage:         cloneConversationSessionUsage(resolved),
	}
	sessionUsageCacheMu.Unlock()
	return resolved
}

func cockpitPythonCandidates() []string {
	if runtime.GOOS == "windows" {
		return []string{"python", "py", "python3"}
	}
	return []string{"python3", "python"}
}

func queryGenMetadataBlobs(dbPath string) ([][]byte, error) {
	cleanDB, err := safeSQLitePathArg(dbPath)
	if err != nil {
		return nil, err
	}

	// 1. Fast, zero-dependency pure Go SQLite3 reader (works on Windows/macOS/Linux without sqlite3/python).
	if blobs, pureErr := readGenMetadataBlobsPureGo(cleanDB); pureErr == nil {
		return blobs, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var out []byte
	var runErr error
	if sqliteBin, lookErr := exec.LookPath("sqlite3"); lookErr == nil && isExecutableValid(sqliteBin) {
		cmd := procutil.HideWindow(exec.CommandContext(ctx, sqliteBin, "-readonly", "-batch", "-noheader", "-cmd", ".timeout 2000", cleanDB, "SELECT hex(data) FROM gen_metadata ORDER BY idx;"))
		out, runErr = cmd.Output()
	} else {
		runErr = os.ErrNotExist
	}

	if runErr != nil {
		pyScript := `import pathlib, sqlite3, sys
p = pathlib.Path(sys.argv[1]).resolve()
try:
    conn = sqlite3.connect(p.as_uri() + '?mode=ro', uri=True, timeout=2.0)
except sqlite3.Error:
    conn = sqlite3.connect(str(p), timeout=2.0)
try:
    for (val,) in conn.execute('SELECT hex(data) FROM gen_metadata ORDER BY idx'):
        if val:
            print(val)
finally:
    conn.close()
`
		for _, candidate := range cockpitPythonCandidates() {
			pyBin, pErr := exec.LookPath(candidate)
			if pErr != nil || !isExecutableValid(pyBin) {
				continue
			}
			cmd := procutil.HideWindow(exec.CommandContext(ctx, pyBin, "-c", pyScript, cleanDB))
			if pyOut, pyErr := cmd.Output(); pyErr == nil {
				out = pyOut
				runErr = nil
				break
			} else {
				runErr = pyErr
			}
		}
	}
	if runErr != nil {
		return nil, runErr
	}

	var blobs [][]byte
	for _, line := range strings.Split(string(out), "\n") {
		h := strings.TrimSpace(line)
		if h == "" {
			continue
		}
		decoded, decErr := hex.DecodeString(h)
		if decErr != nil || len(decoded) == 0 {
			continue
		}
		blobs = append(blobs, decoded)
	}
	return blobs, nil
}

func readProtobufVarint(b []byte, pos int) (uint64, int, bool) {
	var v uint64
	var shift uint
	for pos < len(b) && shift < 64 {
		byt := b[pos]
		pos++
		v |= uint64(byt&0x7f) << shift
		if byt&0x80 == 0 {
			return v, pos, true
		}
		shift += 7
	}
	return 0, pos, false
}

func skipProtobufWireField(b []byte, pos int, wireType int) (int, bool) {
	switch wireType {
	case 0:
		_, next, ok := readProtobufVarint(b, pos)
		return next, ok
	case 1:
		if pos+8 > len(b) {
			return pos, false
		}
		return pos + 8, true
	case 2:
		ln, next, ok := readProtobufVarint(b, pos)
		if !ok || ln > uint64(len(b)-next) {
			return pos, false
		}
		return next + int(ln), true
	case 5:
		if pos+4 > len(b) {
			return pos, false
		}
		return pos + 4, true
	default:
		return pos, false
	}
}

// parseGenMetadataBlob decodes GeneratorMetadata protobuf bytes from conversations/*.db
// to extract last_step_index and the resolved human-readable model name.
func parseGenMetadataBlob(blob []byte) (int, string) {
	entry := parseGenMetadataBlobDetailed(blob)
	return entry.lastStepIndex, entry.modelName
}

// parseGenMetadataBlobDetailed decodes GeneratorMetadata protobuf bytes from conversations/*.db
// to extract model attribution and token usage metrics.
func parseGenMetadataBlobDetailed(blob []byte) genMetadataModelEntry {
	pos := 0
	for pos < len(blob) {
		tag, next, ok := readProtobufVarint(blob, pos)
		if !ok {
			break
		}
		pos = next
		fieldNum := int(tag >> 3)
		wireType := int(tag & 7)
		if fieldNum == 1 && wireType == 2 {
			ln, valStart, ok := readProtobufVarint(blob, pos)
			if !ok || ln > uint64(len(blob)-valStart) {
				break
			}
			return parseChatModelMetaFieldsDetailed(blob[valStart : valStart+int(ln)])
		}
		nextPos, ok := skipProtobufWireField(blob, pos, wireType)
		if !ok {
			break
		}
		pos = nextPos
	}
	return genMetadataModelEntry{lastStepIndex: -1}
}

func parseChatModelUsageFields(msg []byte) (inp, outp, cacheRead, thinking int64, responseID string) {
	var cacheCreate int64
	pos := 0
	for pos < len(msg) {
		tag, next, ok := readProtobufVarint(msg, pos)
		if !ok {
			break
		}
		pos = next
		fieldNum := int(tag >> 3)
		wireType := int(tag & 7)
		switch {
		case wireType == 0:
			v, nextPos, ok := readProtobufVarint(msg, pos)
			if !ok {
				return inp + cacheCreate, outp, cacheRead, thinking, responseID
			}
			pos = nextPos
			switch fieldNum {
			case 2:
				inp = int64(v)
			case 3:
				outp = int64(v)
			case 4:
				cacheCreate = int64(v)
			case 5:
				cacheRead = int64(v)
			case 9:
				thinking = int64(v)
			}
		case wireType == 2:
			ln, valStart, ok := readProtobufVarint(msg, pos)
			if !ok || ln > uint64(len(msg)-valStart) {
				return inp + cacheCreate, outp, cacheRead, thinking, responseID
			}
			chunk := msg[valStart : valStart+int(ln)]
			pos = valStart + int(ln)
			if fieldNum == 11 {
				responseID = string(chunk)
			}
		default:
			nextPos, ok := skipProtobufWireField(msg, pos, wireType)
			if !ok {
				return inp + cacheCreate, outp, cacheRead, thinking, responseID
			}
			pos = nextPos
		}
	}
	return inp + cacheCreate, outp, cacheRead, thinking, responseID
}

func parseChatModelMetaFieldsDetailed(msg []byte) genMetadataModelEntry {
	entry := genMetadataModelEntry{lastStepIndex: -1}
	var slug, displayName, modelEnum string
	usedClaude := false

	pos := 0
	for pos < len(msg) {
		tag, next, ok := readProtobufVarint(msg, pos)
		if !ok {
			break
		}
		pos = next
		fieldNum := int(tag >> 3)
		wireType := int(tag & 7)
		if wireType != 2 {
			nextPos, ok := skipProtobufWireField(msg, pos, wireType)
			if !ok {
				break
			}
			pos = nextPos
			continue
		}
		ln, valStart, ok := readProtobufVarint(msg, pos)
		if !ok || ln > uint64(len(msg)-valStart) {
			break
		}
		chunk := msg[valStart : valStart+int(ln)]
		pos = valStart + int(ln)

		switch fieldNum {
		case 4:
			entry.inputTokens, entry.outputTokens, entry.cacheReadTokens, entry.thinkingTokens, entry.responseID = parseChatModelUsageFields(chunk)
		case 19:
			slug = string(chunk)
		case 21:
			displayName = string(chunk)
		case 20:
			k, v := parseProtobufKV(chunk)
			switch k {
			case "model_enum":
				modelEnum = v
			case "last_step_index":
				if idx, convErr := strconv.Atoi(v); convErr == nil {
					entry.lastStepIndex = idx
				}
			case "used_claude":
				if strings.EqualFold(strings.TrimSpace(v), "true") {
					usedClaude = true
				}
			}
		}
	}
	entry.modelName = resolveGenMetadataModelName(displayName, slug, modelEnum)
	if entry.modelName == "" && usedClaude {
		entry.modelName = "Claude"
	}
	return entry
}

func synthesizeRecordsFromGenMetadata(convID, source, fallbackModel string, stepDates map[int]string, fallbackDateKey string, cache *tokenHistoryScanCache) []parsedTranscriptRecord {
	entries := loadGenMetadataModelsCached(convID, source, cache)
	if len(entries) == 0 {
		return nil
	}
	if fallbackDateKey == "" {
		for _, dbPath := range conversationDBCandidates(convID, source) {
			if st, err := os.Stat(dbPath); err == nil && !st.IsDir() {
				fallbackDateKey = st.ModTime().Local().Format("2006-01-02")
				break
			}
		}
	}
	if fallbackDateKey == "" {
		return nil
	}

	var records []parsedTranscriptRecord
	for _, e := range entries {
		tot := e.inputTokens + e.outputTokens + e.cacheReadTokens
		if tot <= 0 {
			continue
		}
		stepIdx := -1
		if e.lastStepIndex >= 0 {
			stepIdx = e.lastStepIndex + 1
		}
		dateKey := ""
		if stepDates != nil {
			if d := stepDates[stepIdx]; d != "" {
				dateKey = d
			} else if d := stepDates[e.lastStepIndex]; d != "" {
				dateKey = d
			}
		}
		if dateKey == "" {
			dateKey = fallbackDateKey
		}
		model := e.modelName
		if model == "" {
			model = fallbackModel
		}
		records = append(records, parsedTranscriptRecord{
			stepIndex: stepIdx,
			dateKey:   dateKey,
			input:     e.inputTokens,
			output:    e.outputTokens,
			cacheRead: e.cacheReadTokens,
			thinking:  e.thinkingTokens,
			total:     tot,
			model:     model,
			source:    source,
			callID:    e.responseID,
		})
	}
	return records
}

func backfillThinkingFromGenMetadata(records []parsedTranscriptRecord, convID, source string, cache *tokenHistoryScanCache) {
	needThinking := false
	for _, r := range records {
		if r.thinking == 0 {
			needThinking = true
			break
		}
	}
	if !needThinking || !conversationDBExists(convID, source) {
		return
	}
	entries := loadGenMetadataModelsCached(convID, source, cache)
	if len(entries) == 0 {
		return
	}
	byResp := make(map[string]int64, len(entries))
	byStep := make(map[int]genMetadataModelEntry, len(entries))
	for _, e := range entries {
		if e.thinkingTokens <= 0 {
			continue
		}
		if e.responseID != "" {
			byResp[e.responseID] = e.thinkingTokens
		}
		if e.lastStepIndex >= 0 {
			byStep[e.lastStepIndex+1] = e
		}
	}
	if len(byResp) == 0 && len(byStep) == 0 {
		return
	}
	for i := range records {
		if records[i].thinking > 0 {
			continue
		}
		if records[i].callID != "" {
			if th, ok := byResp[records[i].callID]; ok {
				records[i].thinking = th
				continue
			}
		}
		if records[i].stepIndex >= 0 {
			if e, ok := byStep[records[i].stepIndex]; ok && (e.outputTokens == 0 || e.outputTokens == records[i].output) {
				records[i].thinking = e.thinkingTokens
			}
		}
	}
}

func parseProtobufKV(msg []byte) (string, string) {
	var key, val string
	pos := 0
	for pos < len(msg) {
		tag, next, ok := readProtobufVarint(msg, pos)
		if !ok {
			break
		}
		pos = next
		fieldNum := int(tag >> 3)
		wireType := int(tag & 7)
		if wireType != 2 {
			nextPos, ok := skipProtobufWireField(msg, pos, wireType)
			if !ok {
				break
			}
			pos = nextPos
			continue
		}
		ln, valStart, ok := readProtobufVarint(msg, pos)
		if !ok || ln > uint64(len(msg)-valStart) {
			break
		}
		chunk := msg[valStart : valStart+int(ln)]
		pos = valStart + int(ln)
		switch fieldNum {
		case 1:
			key = string(chunk)
		case 2:
			val = string(chunk)
		}
	}
	return key, val
}

func matchGenMetadataModel(entries []genMetadataModelEntry, stepIndex int) string {
	if len(entries) == 0 {
		return ""
	}
	if stepIndex < 0 {
		return entries[0].modelName
	}
	bestIdx := -1
	bestStep := -1
	for i, e := range entries {
		if e.lastStepIndex >= 0 && e.lastStepIndex < stepIndex && e.lastStepIndex >= bestStep {
			bestStep = e.lastStepIndex
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		return entries[bestIdx].modelName
	}
	return entries[0].modelName
}

func backfillRecordsFromSiblings(records []parsedTranscriptRecord) {
	firstModel := ""
	for i := range records {
		if m := strings.TrimSpace(records[i].model); m != "" && !strings.EqualFold(m, "default") {
			firstModel = m
			break
		}
	}
	if firstModel == "" {
		return
	}
	lastSeen := firstModel
	for i := range records {
		m := strings.TrimSpace(records[i].model)
		if m == "" || strings.EqualFold(m, "default") {
			records[i].model = lastSeen
		} else {
			lastSeen = m
		}
	}
}

type parentTranscriptSummary struct {
	childOverrides map[string]string
	childSeen      map[string]bool
	fallbackModel  string
}

type tokenHistoryScanCache struct {
	mu                     sync.Mutex
	batchParentDB          bool
	genMetaBySession       map[string][]genMetadataModelEntry
	parentsLoaded          map[string]bool
	parentByChild          map[string]map[string]string
	parentSummaries        map[string]*parentTranscriptSummary
	parentTranscriptModels map[string]string
	candidateConvIDs       map[string][]string
	candidateConvIDSeen    map[string]bool
}

func newTokenHistoryScanCache(batchParentDB bool) *tokenHistoryScanCache {
	return &tokenHistoryScanCache{
		batchParentDB:          batchParentDB,
		genMetaBySession:       make(map[string][]genMetadataModelEntry),
		parentsLoaded:          make(map[string]bool),
		parentByChild:          make(map[string]map[string]string),
		parentSummaries:        make(map[string]*parentTranscriptSummary),
		parentTranscriptModels: make(map[string]string),
		candidateConvIDs:       make(map[string][]string),
		candidateConvIDSeen:    make(map[string]bool),
	}
}

func (c *tokenHistoryScanCache) registerCandidateConvID(source, convID string) {
	if c == nil || !isSafeConvID(convID) {
		return
	}
	if source != "cli" {
		source = "desktop"
	}
	key := source + ":" + convID
	c.mu.Lock()
	if c.candidateConvIDSeen[key] {
		c.mu.Unlock()
		return
	}
	c.candidateConvIDSeen[key] = true
	c.candidateConvIDs[source] = append(c.candidateConvIDs[source], convID)
	c.mu.Unlock()
}

func resolveMissingRecordModels(records []parsedTranscriptRecord, convID, parentConvID, source string, cache *tokenHistoryScanCache) {
	backfillRecordsFromSiblings(records)
	if !hasUnresolvedModel(records) {
		return
	}

	if entries := loadGenMetadataModelsCached(convID, source, cache); len(entries) > 0 {
		for i := range records {
			if records[i].model == "" {
				if m := matchGenMetadataModel(entries, records[i].stepIndex); m != "" && !strings.EqualFold(m, "default") {
					records[i].model = m
				}
			}
		}
	}
	if !hasUnresolvedModel(records) {
		return
	}

	if parentConvID == "" {
		parentConvID = lookupParentConvIDCached(convID, source, cache)
	}
	if parentConvID == "" {
		return
	}

	// Fallback if child .db is absent: check parent's gen_metadata / transcript when subagent inherited parent's model.
	if parentModel := resolveSubagentModelFromParentCached(convID, parentConvID, source, cache); parentModel != "" && !strings.EqualFold(parentModel, "default") {
		for i := range records {
			if records[i].model == "" {
				records[i].model = parentModel
			}
		}
	}
}

func summariesDBPathForSource(source string) string {
	for _, r := range orderedAntigravityDataRootsForSource(source) {
		dbPath := filepath.Join(r.dir, "conversation_summaries.db")
		if st, err := os.Stat(dbPath); err == nil && !st.IsDir() {
			return dbPath
		}
	}
	return ""
}

func lookupParentConvIDCached(convID, source string, cache *tokenHistoryScanCache) string {
	convID = strings.TrimSpace(convID)
	if !isSafeConvID(convID) {
		return ""
	}
	srcKey := "desktop"
	if source == "cli" {
		srcKey = "cli"
	}
	if cache == nil {
		return lookupParentConvIDFromSummariesDB(convID, srcKey)
	}
	if cache.batchParentDB {
		cache.mu.Lock()
		loaded := cache.parentsLoaded[srcKey]
		var parent string
		if loaded {
			parent = cache.parentByChild[srcKey][convID]
			cache.mu.Unlock()
			return parent
		}
		cache.mu.Unlock()

		loadedMap := loadAllParentConvIDsFromSummariesDB(srcKey)
		cache.mu.Lock()
		if !cache.parentsLoaded[srcKey] {
			cache.parentByChild[srcKey] = loadedMap
			cache.parentsLoaded[srcKey] = true
		}
		parent = cache.parentByChild[srcKey][convID]
		cache.mu.Unlock()
		return parent
	}
	cache.mu.Lock()
	if m, ok := cache.parentByChild[srcKey]; ok {
		if parent, exists := m[convID]; exists {
			cache.mu.Unlock()
			return parent
		}
	}
	cache.mu.Unlock()

	parent := lookupParentConvIDFromSummariesDB(convID, srcKey)
	cache.mu.Lock()
	if cache.parentByChild[srcKey] == nil {
		cache.parentByChild[srcKey] = make(map[string]string)
	}
	cache.parentByChild[srcKey][convID] = parent
	cache.mu.Unlock()
	return parent
}

func loadAllParentConvIDsFromSummariesDB(source string) map[string]string {
	result := make(map[string]string)
	dbPath := summariesDBPathForSource(source)
	if dbPath == "" {
		return result
	}
	cleanDB, err := safeSQLitePathArg(dbPath)
	if err != nil {
		return result
	}

	// 1. Pure Go zero-dependency SQLite3 reader first (no sqlite3/python needed on Windows).
	if pureMap, pureErr := readSummaryParentsPureGo(cleanDB); pureErr == nil {
		return pureMap
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var out []byte
	var runErr error
	if sqliteBin, lookErr := exec.LookPath("sqlite3"); lookErr == nil && isExecutableValid(sqliteBin) {
		sqlStdin := ".timeout 1500\n.mode list\n.separator \"\\t\"\n" +
			"SELECT conversation_id, parent_id FROM conversation_parents WHERE parent_id IS NOT NULL AND parent_id != '';\n" +
			"SELECT conversation_id, parent_conversation_id FROM conversation_summaries WHERE parent_conversation_id IS NOT NULL AND parent_conversation_id != '';\n"
		cmd := procutil.HideWindow(exec.CommandContext(ctx, sqliteBin, "-readonly", "-batch", "-noheader", cleanDB))
		cmd.Stdin = strings.NewReader(sqlStdin)
		out, runErr = cmd.Output()
	} else {
		runErr = os.ErrNotExist
	}
	if runErr != nil {
		pyScript := `import pathlib, sqlite3, sys
p = pathlib.Path(sys.argv[1]).resolve()
try:
    conn = sqlite3.connect(p.as_uri() + '?mode=ro', uri=True, timeout=1.5)
except sqlite3.Error:
    conn = sqlite3.connect(str(p), timeout=1.5)
try:
    for q in (
        "SELECT conversation_id, parent_id FROM conversation_parents WHERE parent_id IS NOT NULL AND parent_id != ''",
        "SELECT conversation_id, parent_conversation_id FROM conversation_summaries WHERE parent_conversation_id IS NOT NULL AND parent_conversation_id != ''",
    ):
        try:
            for cid, pid in conn.execute(q):
                if cid and pid:
                    print(f"{cid}\t{pid}")
        except sqlite3.Error:
            pass
finally:
    conn.close()
`
		for _, candidate := range cockpitPythonCandidates() {
			pyBin, pErr := exec.LookPath(candidate)
			if pErr != nil || !isExecutableValid(pyBin) {
				continue
			}
			cmd := procutil.HideWindow(exec.CommandContext(ctx, pyBin, "-c", pyScript, cleanDB))
			if pyOut, pyErr := cmd.Output(); pyErr == nil {
				out = pyOut
				break
			}
		}
	}

	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cid, pid, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		cid = strings.TrimSpace(cid)
		pid = strings.TrimSpace(pid)
		if !isSafeConvID(cid) || !isSafeConvID(pid) || cid == pid {
			continue
		}
		// Preserve COALESCE(conversation_parents, conversation_summaries) precedence.
		if _, exists := result[cid]; !exists {
			result[cid] = pid
		}
	}
	return result
}

func lookupParentConvIDFromSummariesDB(convID, source string) string {
	convID = strings.TrimSpace(convID)
	if !isSafeConvID(convID) {
		return ""
	}
	dbPath := summariesDBPathForSource(source)
	if dbPath == "" {
		return ""
	}
	cleanDB, err := safeSQLitePathArg(dbPath)
	if err != nil {
		return ""
	}
	if pureMap, pureErr := readSummaryParentsPureGo(cleanDB); pureErr == nil {
		return pureMap[convID]
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var out []byte
	var runErr error
	if sqliteBin, lookErr := exec.LookPath("sqlite3"); lookErr == nil && isExecutableValid(sqliteBin) {
		escaped := strings.ReplaceAll(convID, "'", "''")
		sqlStdin := ".timeout 1000\n" +
			"SELECT parent_id FROM conversation_parents WHERE conversation_id = '" + escaped + "' LIMIT 1;\n" +
			"SELECT parent_conversation_id FROM conversation_summaries WHERE conversation_id = '" + escaped + "' LIMIT 1;\n"
		cmd := procutil.HideWindow(exec.CommandContext(ctx, sqliteBin, "-readonly", "-batch", "-noheader", cleanDB))
		cmd.Stdin = strings.NewReader(sqlStdin)
		out, runErr = cmd.Output()
	} else {
		runErr = os.ErrNotExist
	}
	if runErr != nil {
		pyScript := `import pathlib, sqlite3, sys
p = pathlib.Path(sys.argv[1]).resolve()
try:
    conn = sqlite3.connect(p.as_uri() + '?mode=ro', uri=True, timeout=1.0)
except sqlite3.Error:
    conn = sqlite3.connect(str(p), timeout=1.0)
try:
    for q in (
        "SELECT parent_id FROM conversation_parents WHERE conversation_id = ?1 LIMIT 1",
        "SELECT parent_conversation_id FROM conversation_summaries WHERE conversation_id = ?1 LIMIT 1",
    ):
        try:
            row = conn.execute(q, (sys.argv[2],)).fetchone()
            if row and row[0]:
                print(row[0])
                break
        except sqlite3.Error:
            pass
finally:
    conn.close()
`
		for _, candidate := range cockpitPythonCandidates() {
			pyBin, pErr := exec.LookPath(candidate)
			if pErr != nil || !isExecutableValid(pyBin) {
				continue
			}
			cmd := procutil.HideWindow(exec.CommandContext(ctx, pyBin, "-c", pyScript, cleanDB, convID))
			if pyOut, pyErr := cmd.Output(); pyErr == nil {
				out = pyOut
				break
			}
		}
	}
	for _, line := range strings.Split(string(out), "\n") {
		parent := strings.TrimSpace(line)
		if parent == "" {
			continue
		}
		if !isSafeConvID(parent) || parent == convID {
			return ""
		}
		return parent
	}
	return ""
}

func mapInvokeSubagentOverrideModel(m string) string {
	m = strings.TrimSpace(m)
	if m == "" || m == "inherit" {
		return ""
	}
	switch m {
	case "flash":
		return "Gemini 3.8 Flash"
	case "flash_lite":
		return "Gemini 3.5 Flash Lite"
	default:
		return resolveGenMetadataModelName("", m, m)
	}
}

func parseInvokeSubagentLine(line []byte) (hasInvoke bool, overrideModel string) {
	if !bytes.Contains(line, []byte("invoke_subagent")) || !bytes.Contains(line, []byte(`"tool_calls"`)) {
		return false, ""
	}
	var step struct {
		ToolCalls []struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"args"`
		} `json:"tool_calls"`
	}
	if json.Unmarshal(line, &step) != nil {
		return false, ""
	}
	for _, tc := range step.ToolCalls {
		if tc.Name != "invoke_subagent" {
			continue
		}
		hasInvoke = true
		if len(tc.Args) == 0 {
			continue
		}
		var args struct {
			Model      string `json:"Model"`
			ModelLower string `json:"model"`
		}
		if json.Unmarshal(tc.Args, &args) == nil {
			m := args.Model
			if m == "" {
				m = args.ModelLower
			}
			if mapped := mapInvokeSubagentOverrideModel(m); mapped != "" {
				return true, mapped
			}
		}
	}
	return hasInvoke, ""
}

// scanConversationIDTokens extracts conversationId / conversation_id string values from raw or
// JSON-escaped JSONL lines without unmarshaling full step payloads.
func scanConversationIDTokens(line []byte) []string {
	var ids []string
	for _, key := range [][]byte{[]byte("conversationId"), []byte("conversation_id")} {
		search := line
		for {
			idx := bytes.Index(search, key)
			if idx < 0 {
				break
			}
			rest := search[idx+len(key):]
			search = rest

			pos := 0
			sawColon := false
			for pos < len(rest) && pos < 16 {
				c := rest[pos]
				if c == ':' {
					sawColon = true
					pos++
					break
				}
				if c == '\\' || c == '"' || c == '\'' || c == ' ' || c == '\t' {
					pos++
					continue
				}
				break
			}
			if !sawColon {
				continue
			}
			for pos < len(rest) && pos < 24 {
				c := rest[pos]
				if c == ' ' || c == '\t' || c == '\\' || c == '"' || c == '\'' {
					pos++
					continue
				}
				break
			}
			start := pos
			for pos < len(rest) && pos-start <= 128 {
				c := rest[pos]
				isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
				if !isAlphaNum && c != '-' && c != '_' && c != '.' {
					break
				}
				pos++
			}
			if pos-start >= 8 {
				candidate := string(rest[start:pos])
				if isSafeConvID(candidate) {
					ids = append(ids, candidate)
				}
			}
		}
	}
	return ids
}

type invokeWindowEntry struct {
	lineIdx       int
	hasInvoke     bool
	overrideModel string
}

// scanParentTranscriptFull streams parent transcript_full.jsonl once via bufio.Scanner (never os.ReadFile)
// and memoizes explicit invoke_subagent Model overrides for all spawned sibling subagents (P1-3).
func scanParentTranscriptFull(fullPath string, candidates []string) *parentTranscriptSummary {
	summary := &parentTranscriptSummary{
		childOverrides: make(map[string]string),
		childSeen:      make(map[string]bool),
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return summary
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	var ring [5]invokeWindowEntry
	for i := range ring {
		ring[i].lineIdx = -1
	}
	lastInvokeLine := -100
	lineIdx := -1

	for scanner.Scan() {
		line := scanner.Bytes()
		lineIdx++
		if len(line) == 0 {
			continue
		}

		// Track parent fallback model in the same streaming pass.
		if bytes.Contains(line, []byte(`"USER_INPUT"`)) && bytes.Contains(line, []byte("`Model Selection`")) {
			var env transcriptContentEnvelope
			if json.Unmarshal(line, &env) == nil {
				if m := parseModelFromUserSettingsText(env.Type, env.Content); m != "" && !strings.EqualFold(m, "default") {
					summary.fallbackModel = m
				}
			}
		} else if bytes.Contains(line, []byte(`"chatModel"`)) {
			var cmWrap struct {
				ChatModel *transcriptChatModelLite `json:"chatModel"`
			}
			if json.Unmarshal(line, &cmWrap) == nil && cmWrap.ChatModel != nil && cmWrap.ChatModel.Model != "" {
				if resolved := resolveGenMetadataModelName("", cmWrap.ChatModel.Model, cmWrap.ChatModel.Model); resolved != "" && !strings.EqualFold(resolved, "default") {
					summary.fallbackModel = resolved
				}
			}
		} else if bytes.Contains(line, []byte(`"PLANNER_RESPONSE"`)) && bytes.Contains(line, []byte(`"model"`)) {
			var mWrap struct {
				Type  string `json:"type"`
				Model string `json:"model"`
			}
			if json.Unmarshal(line, &mWrap) == nil && mWrap.Type == "PLANNER_RESPONSE" && strings.TrimSpace(mWrap.Model) != "" {
				if resolved := resolveGenMetadataModelName("", mWrap.Model, mWrap.Model); resolved != "" && !strings.EqualFold(resolved, "default") {
					summary.fallbackModel = resolved
				}
			}
		}

		// Match spawned subagent IDs against any invoke_subagent step in [lineIdx-5, lineIdx-1].
		if lineIdx > 0 && lineIdx-lastInvokeLine <= 5 {
			foundInvoke := false
			nearestOverride := ""
			for prevIdx := lineIdx - 1; prevIdx >= 0 && prevIdx >= lineIdx-5; prevIdx-- {
				slot := ring[prevIdx%len(ring)]
				if slot.lineIdx == prevIdx && slot.hasInvoke {
					foundInvoke = true
					nearestOverride = slot.overrideModel
					break
				}
			}
			if foundInvoke {
				matched := scanConversationIDTokens(line)
				if len(matched) == 0 {
					for _, cid := range candidates {
						if !summary.childSeen[cid] && bytes.Contains(line, []byte(cid)) {
							matched = append(matched, cid)
						}
					}
				}
				for _, cid := range matched {
					if summary.childSeen[cid] {
						continue
					}
					summary.childSeen[cid] = true
					if nearestOverride != "" {
						summary.childOverrides[cid] = nearestOverride
					}
				}
			}
		}

		hasInvoke, overrideModel := parseInvokeSubagentLine(line)
		ring[lineIdx%len(ring)] = invokeWindowEntry{
			lineIdx:       lineIdx,
			hasInvoke:     hasInvoke,
			overrideModel: overrideModel,
		}
		if hasInvoke {
			lastInvokeLine = lineIdx
		}
	}
	return summary
}

func resolveSubagentModelFromParent(convID, parentConvID, source string) string {
	cache := newTokenHistoryScanCache(false)
	cache.registerCandidateConvID(source, convID)
	return resolveSubagentModelFromParentCached(convID, parentConvID, source, cache)
}

func resolveSubagentModelFromParentCached(convID, parentConvID, source string, cache *tokenHistoryScanCache) string {
	convID = strings.TrimSpace(convID)
	parentConvID = strings.TrimSpace(parentConvID)
	if !isSafeConvID(convID) || !isSafeConvID(parentConvID) {
		return ""
	}
	srcKey := "desktop"
	if source == "cli" {
		srcKey = "cli"
	}
	roots := orderedAntigravityDataRootsForSource(source)
	if len(roots) == 0 {
		return ""
	}
	baseDir := filepath.Join(roots[0].dir, "brain")
	for _, r := range roots {
		candDir := filepath.Join(r.dir, "brain")
		if st, sErr := os.Stat(filepath.Join(candDir, parentConvID)); sErr == nil && st.IsDir() {
			baseDir = candDir
			break
		}
	}

	parentKey := srcKey + ":" + parentConvID
	var summary *parentTranscriptSummary
	var candidates []string
	if cache != nil {
		cache.registerCandidateConvID(srcKey, convID)
		cache.mu.Lock()
		summary = cache.parentSummaries[parentKey]
		if summary == nil {
			candidates = append([]string(nil), cache.candidateConvIDs[srcKey]...)
		}
		cache.mu.Unlock()
	} else {
		candidates = []string{convID}
	}
	if summary == nil {
		fullPath := filepath.Join(baseDir, parentConvID, ".system_generated", "logs", "transcript_full.jsonl")
		scanned := scanParentTranscriptFull(fullPath, candidates)
		if cache != nil {
			cache.mu.Lock()
			if existing := cache.parentSummaries[parentKey]; existing != nil {
				summary = existing
			} else {
				cache.parentSummaries[parentKey] = scanned
				summary = scanned
			}
			cache.mu.Unlock()
		} else {
			summary = scanned
		}
	}

	// 1. Explicit Model override in parent's invoke_subagent call.
	if override := summary.childOverrides[convID]; override != "" {
		return override
	}

	// 2. Inherited model from parent's conversation DB gen_metadata.
	if entries := loadGenMetadataModelsCached(parentConvID, srcKey, cache); len(entries) > 0 {
		return entries[len(entries)-1].modelName
	}

	// 3. Parent's own transcript.jsonl (memoized per parent within scanCache).
	if cache != nil {
		cache.mu.Lock()
		m, seen := cache.parentTranscriptModels[parentKey]
		cache.mu.Unlock()
		if seen {
			if m != "" {
				return m
			}
			return summary.fallbackModel
		}
	}
	resolvedParentTranscriptModel := ""
	for _, p := range []string{
		filepath.Join(baseDir, parentConvID, ".system_generated", "logs", "transcript.jsonl"),
		filepath.Join(baseDir, parentConvID, "transcript.jsonl"),
	} {
		parentRecs := parseTranscriptFileCached(p, "", srcKey, cache)
		for i := len(parentRecs) - 1; i >= 0; i-- {
			if m := strings.TrimSpace(parentRecs[i].model); m != "" && !strings.EqualFold(m, "default") {
				resolvedParentTranscriptModel = m
				break
			}
		}
		if resolvedParentTranscriptModel != "" {
			break
		}
	}
	if cache != nil {
		cache.mu.Lock()
		cache.parentTranscriptModels[parentKey] = resolvedParentTranscriptModel
		cache.mu.Unlock()
	}
	if resolvedParentTranscriptModel != "" {
		return resolvedParentTranscriptModel
	}
	return summary.fallbackModel
}

// collectTranscriptJobs scans configured Antigravity brain directories for transcript.jsonl files,
// and appends conversation DB-only jobs when a conversations/*.db exists without a transcript.jsonl.
func collectTranscriptJobs() []transcriptJob {
	roots := antigravityDataRootsForHistory()
	if len(roots) == 0 {
		return nil
	}

	type dirJob struct {
		brainDir string
		convDir  string
		source   string
	}

	dirs := make([]dirJob, 0, len(roots))
	for _, r := range roots {
		dirs = append(dirs, dirJob{
			brainDir: filepath.Join(r.dir, "brain"),
			convDir:  filepath.Join(r.dir, "conversations"),
			source:   r.source,
		})
	}

	var jobs []transcriptJob
	seen := make(map[string]bool)

	for _, dj := range dirs {
		if entries, err := os.ReadDir(dj.brainDir); err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				convID := entry.Name()
				if !isSafeConvID(convID) {
					continue
				}
				convDir := filepath.Join(dj.brainDir, convID)
				// 1. Direct standard log path: .system_generated/logs/transcript.jsonl
				stdPath := filepath.Join(convDir, ".system_generated", "logs", "transcript.jsonl")
				if st, err := os.Stat(stdPath); err == nil && !st.IsDir() {
					jobs = append(jobs, transcriptJob{
						convID:      convID,
						path:        stdPath,
						source:      dj.source,
						hasStat:     true,
						size:        st.Size(),
						modTimeNano: st.ModTime().UnixNano(),
					})
					seen[dj.source+":"+convID] = true
					continue
				}
				// 2. Fallback root transcript.jsonl
				rootPath := filepath.Join(convDir, "transcript.jsonl")
				if st, err := os.Stat(rootPath); err == nil && !st.IsDir() {
					jobs = append(jobs, transcriptJob{
						convID:      convID,
						path:        rootPath,
						source:      dj.source,
						hasStat:     true,
						size:        st.Size(),
						modTimeNano: st.ModTime().UnixNano(),
					})
					seen[dj.source+":"+convID] = true
				}
			}
		}

		// 3. Fallback: conversations/*.db without a transcript.jsonl (recover gen_metadata usage directly)
		if dbEntries, err := os.ReadDir(dj.convDir); err == nil {
			for _, entry := range dbEntries {
				if entry.IsDir() {
					continue
				}
				name := entry.Name()
				if !strings.HasSuffix(name, ".db") {
					continue
				}
				convID := strings.TrimSuffix(name, ".db")
				if !isSafeConvID(convID) {
					continue
				}
				key := dj.source + ":" + convID
				if seen[key] {
					continue
				}
				dbPath := filepath.Join(dj.convDir, name)
				if size, modNano, ok := statSQLiteWithWAL(dbPath); ok {
					jobs = append(jobs, transcriptJob{
						convID:      convID,
						path:        dbPath,
						source:      dj.source,
						dbOnly:      true,
						hasStat:     true,
						size:        size,
						modTimeNano: modNano,
					})
					seen[key] = true
				}
			}
		}
	}

	return jobs
}

func tokenLedgerFilePath() (string, error) {
	if config.StrictAntigravityDataDirEnabled() {
		return filepath.Join(config.GetDataDir(), "token_history_ledger.json"), nil
	}
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "token_history_ledger.json"), nil
}

func getOrLoadTokenLedgerLocked(ledgerPath string) *tokenHistoryLedger {
	if cachedLedger != nil && cachedLedgerPath == ledgerPath {
		return cachedLedger
	}

	ledger := &tokenHistoryLedger{
		Version:  currentTokenHistoryLedgerVersion,
		Sessions: make(map[string]ledgerSession),
	}
	if ledgerPath != "" {
		if data, err := os.ReadFile(ledgerPath); err == nil && len(data) > 0 {
			var parsed tokenHistoryLedger
			if err := json.Unmarshal(data, &parsed); err == nil && parsed.Sessions != nil {
				ledger = &parsed
				if ledger.Version == 0 {
					ledger.Version = 1
				}
			}
		}
	}
	cachedLedger = ledger
	cachedLedgerPath = ledgerPath
	return ledger
}

func persistTokenLedgerBytes(ledgerPath string, data []byte, seq uint64) error {
	if ledgerPath == "" || len(data) == 0 {
		return nil
	}
	ledgerSaveMu.Lock()
	defer ledgerSaveMu.Unlock()
	if seq > 0 && ledgerSavedPath == ledgerPath && seq <= ledgerSavedSeq {
		return nil
	}
	if err := writeFileAtomic0600(ledgerPath, data); err != nil {
		return err
	}
	if seq > 0 && (ledgerSavedPath != ledgerPath || seq > ledgerSavedSeq) {
		ledgerSavedPath = ledgerPath
		ledgerSavedSeq = seq
	}
	return nil
}

func saveTokenHistoryLedger(ledgerPath string, ledger *tokenHistoryLedger) error {
	if ledgerPath == "" || ledger == nil {
		return nil
	}
	data, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	return persistTokenLedgerBytes(ledgerPath, data, 0)
}

func mergeModelBreakdown(dst map[string]*ModelTokenBreakdown, modelKey string, total, input, output, cacheRead, thinking int64, steps int, costUSD float64) {
	if modelKey == "" || total <= 0 {
		return
	}
	b, ok := dst[modelKey]
	if !ok {
		b = &ModelTokenBreakdown{Model: modelKey}
		dst[modelKey] = b
	}
	b.Total += total
	b.Input += input
	b.Output += output
	b.CacheRead += cacheRead
	b.Thinking += thinking
	b.Steps += steps
	b.CostUSD += costUSD
}

func aggregateRecordsToDays(records []parsedTranscriptRecord) map[string]DailyTokenRecord {
	days := make(map[string]DailyTokenRecord)
	seenCalls := make(map[string]bool)

	for _, rec := range records {
		if rec.callID != "" {
			if seenCalls[rec.callID] {
				continue
			}
			seenCalls[rec.callID] = true
		}

		modelKey := normalizeModelDisplayName(rec.model)
		if modelKey == "" || strings.EqualFold(modelKey, "default") {
			// Never emit a synthetic "default" bucket; unattributable turns are omitted from stats.
			continue
		}

		day, ok := days[rec.dateKey]
		if !ok {
			day = DailyTokenRecord{
				Date:         rec.dateKey,
				Models:       make(map[string]int64),
				ModelDetails: make(map[string]*ModelTokenBreakdown),
			}
		} else if day.ModelDetails == nil {
			day.ModelDetails = make(map[string]*ModelTokenBreakdown)
		}

		stepCost := CalculateCostUSD(modelKey, rec.input, rec.cacheRead, rec.output)
		day.Total += rec.total
		day.Input += rec.input
		day.Output += rec.output
		day.CacheRead += rec.cacheRead
		day.Thinking += rec.thinking
		day.Steps++
		day.CostUSD += stepCost
		day.Models[modelKey] += rec.total
		mergeModelBreakdown(day.ModelDetails, modelKey, rec.total, rec.input, rec.output, rec.cacheRead, rec.thinking, 1, stepCost)
		days[rec.dateKey] = day
	}

	return days
}

func sessionHasDefaultModel(sess ledgerSession) bool {
	for _, day := range sess.Days {
		for k, cnt := range day.Models {
			if strings.EqualFold(k, "default") && cnt > 0 {
				return true
			}
		}
	}
	return false
}

func sessionNeedsV4Reparse(sess ledgerSession) bool {
	if len(sess.Days) == 0 {
		return true
	}
	for _, day := range sess.Days {
		if day.Total > 0 && len(day.ModelDetails) == 0 {
			return true
		}
		for k := range day.Models {
			if normalizeModelDisplayName(k) != k {
				return true
			}
		}
	}
	return false
}

func resolveLedgerSessionFallbackModel(convID, source string, cache *tokenHistoryScanCache) string {
	if !isSafeConvID(convID) {
		return ""
	}
	if entries := loadGenMetadataModelsCached(convID, source, cache); len(entries) > 0 {
		for i := len(entries) - 1; i >= 0; i-- {
			if m := strings.TrimSpace(entries[i].modelName); m != "" && !strings.EqualFold(m, "default") {
				return m
			}
		}
	}
	if parentConvID := lookupParentConvIDCached(convID, source, cache); parentConvID != "" {
		if m := resolveSubagentModelFromParentCached(convID, parentConvID, source, cache); m != "" && !strings.EqualFold(m, "default") {
			return m
		}
	}
	return ""
}

// sanitizeLedgerDefaultEntries reclassifies any legacy "default" entries when a concrete model
// can be recovered from local DB/parent metadata, or drops them if unrecoverable.
func sanitizeLedgerDefaultEntries(ledger *tokenHistoryLedger, cache *tokenHistoryScanCache) bool {
	return sanitizeLedgerDefaultEntriesWithResolved(ledger, cache, nil)
}

func sanitizeLedgerDefaultEntriesWithResolved(ledger *tokenHistoryLedger, cache *tokenHistoryScanCache, preResolved map[string]string) bool {
	if ledger == nil || len(ledger.Sessions) == 0 {
		return false
	}
	changed := false
	for key, sess := range ledger.Sessions {
		if !sessionHasDefaultModel(sess) {
			continue
		}
		source, convID, hasSep := strings.Cut(key, ":")
		if !hasSep {
			source = sess.Source
			convID = key
		}
		var resolvedModel string
		if preResolved != nil {
			val, ok := preResolved[key]
			if !ok {
				// Session was concurrently inserted after the pre-resolve snapshot; leave its
				// "default" entries intact so a subsequent pass resolves them without data loss.
				continue
			}
			resolvedModel = val
		} else {
			resolvedModel = resolveLedgerSessionFallbackModel(convID, source, cache)
		}

		for dateKey, day := range sess.Days {
			var defaultCnt int64
			var defaultDetail *ModelTokenBreakdown
			mergeDefaultDetail := func(md *ModelTokenBreakdown) {
				if md == nil {
					return
				}
				if defaultDetail == nil {
					cp := *md
					defaultDetail = &cp
					return
				}
				defaultDetail.Total += md.Total
				defaultDetail.Input += md.Input
				defaultDetail.Output += md.Output
				defaultDetail.CacheRead += md.CacheRead
				defaultDetail.Thinking += md.Thinking
				defaultDetail.Steps += md.Steps
				defaultDetail.CostUSD += md.CostUSD
			}
			for mKey, cnt := range day.Models {
				if strings.EqualFold(mKey, "default") {
					defaultCnt += cnt
					delete(day.Models, mKey)
					if day.ModelDetails != nil {
						mergeDefaultDetail(day.ModelDetails[mKey])
						delete(day.ModelDetails, mKey)
					}
					changed = true
				}
			}
			for mKey, md := range day.ModelDetails {
				if strings.EqualFold(mKey, "default") {
					mergeDefaultDetail(md)
					delete(day.ModelDetails, mKey)
					changed = true
				}
			}
			if defaultCnt <= 0 && defaultDetail == nil {
				sess.Days[dateKey] = day
				continue
			}
			if resolvedModel != "" {
				if defaultCnt > 0 {
					if day.Models == nil {
						day.Models = make(map[string]int64)
					}
					day.Models[resolvedModel] += defaultCnt
				}
				if defaultDetail != nil {
					if day.ModelDetails == nil {
						day.ModelDetails = make(map[string]*ModelTokenBreakdown)
					}
					dst := day.ModelDetails[resolvedModel]
					if dst == nil {
						dst = &ModelTokenBreakdown{Model: resolvedModel}
						day.ModelDetails[resolvedModel] = dst
					}
					dst.Total += defaultDetail.Total
					dst.Input += defaultDetail.Input
					dst.Output += defaultDetail.Output
					dst.CacheRead += defaultDetail.CacheRead
					dst.Thinking += defaultDetail.Thinking
					dst.Steps += defaultDetail.Steps
					dst.CostUSD = CalculateCostUSD(resolvedModel, dst.Input, dst.CacheRead, dst.Output)
					var dayCost float64
					for _, md := range day.ModelDetails {
						if md != nil {
							dayCost += md.CostUSD
						}
					}
					day.CostUSD = dayCost
				}
				sess.Days[dateKey] = day
				continue
			}
			if defaultCnt <= 0 {
				sess.Days[dateKey] = day
				continue
			}
			// Unrecoverable default tokens: remove them cleanly so totals match remaining models.
			if len(day.Models) == 0 || day.Total <= defaultCnt {
				delete(sess.Days, dateKey)
				changed = true
				continue
			}
			ratio := float64(day.Total-defaultCnt) / float64(day.Total)
			day.Total -= defaultCnt
			day.Input = int64(float64(day.Input) * ratio)
			day.Output = int64(float64(day.Output) * ratio)
			day.CacheRead = int64(float64(day.CacheRead) * ratio)
			day.Thinking = int64(float64(day.Thinking) * ratio)
			day.CostUSD *= ratio
			sess.Days[dateKey] = day
			changed = true
		}
		if len(sess.Days) == 0 {
			delete(ledger.Sessions, key)
		} else {
			ledger.Sessions[key] = sess
		}
	}
	return changed
}

func resolveTranscriptJobStat(job transcriptJob) (size int64, modNano int64, ok bool) {
	if job.hasStat {
		return job.size, job.modTimeNano, true
	}
	if job.dbOnly {
		return statSQLiteWithWAL(job.path)
	}
	st, err := os.Stat(job.path)
	if err != nil || st.IsDir() {
		return 0, 0, false
	}
	return st.Size(), st.ModTime().UnixNano(), true
}

func sessionNeedsReparse(ledgerVersion int, existing ledgerSession, job transcriptJob, size, modNano int64) bool {
	if existing.Size != size || existing.ModTimeNano != modNano {
		return true
	}
	return (sessionHasDefaultModel(existing) && (ledgerVersion < currentTokenHistoryLedgerVersion || conversationDBExists(job.convID, job.source))) ||
		(ledgerVersion < currentTokenHistoryLedgerVersion && sessionNeedsV4Reparse(existing))
}

func parseTranscriptJobToSession(job transcriptJob, size, modNano int64, cache *tokenHistoryScanCache) (ledgerSession, bool) {
	var records []parsedTranscriptRecord
	if job.dbOnly {
		fallbackDate := time.Unix(0, modNano).Local().Format("2006-01-02")
		records = synthesizeRecordsFromGenMetadata(job.convID, job.source, "", nil, fallbackDate, cache)
		if len(records) == 0 {
			// Do not overwrite an archived session when a DB-only probe has no embedded usage rows.
			return ledgerSession{}, false
		}
	} else {
		records = parseTranscriptFileCached(job.path, job.convID, job.source, cache)
	}
	days := aggregateRecordsToDays(records)
	return ledgerSession{
		Source:      job.source,
		Size:        size,
		ModTimeNano: modNano,
		Days:        days,
	}, true
}

func upsertSessionFromFile(ledger *tokenHistoryLedger, job transcriptJob, forceReparse bool, cache *tokenHistoryScanCache) bool {
	if !isSafeConvID(job.convID) {
		return false
	}
	size, modNano, ok := resolveTranscriptJobStat(job)
	if !ok {
		return false
	}

	key := job.source + ":" + job.convID
	if !forceReparse {
		if existing, exists := ledger.Sessions[key]; exists && !sessionNeedsReparse(ledger.Version, existing, job, size, modNano) {
			return false
		}
	}

	sess, updated := parseTranscriptJobToSession(job, size, modNano, cache)
	if !updated {
		return false
	}
	ledger.Sessions[key] = sess
	return true
}

// ArchiveConversationTokens persists a conversation's token usage into the local ledger
// before its brain directory is deleted, so historical stats remain intact.
func ArchiveConversationTokens(cascadeID string) {
	cascadeID = strings.TrimSpace(cascadeID)
	if !isSafeConvID(cascadeID) {
		return
	}
	roots := antigravityDataRootsForHistory()
	if len(roots) == 0 {
		return
	}

	var targetPath, targetSource string
	var targetSize, targetModNano int64
	dbOnly := false
	for _, src := range roots {
		convDir := filepath.Join(src.dir, "brain", cascadeID)
		for _, p := range []string{
			filepath.Join(convDir, ".system_generated", "logs", "transcript.jsonl"),
			filepath.Join(convDir, "transcript.jsonl"),
		} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				targetPath = p
				targetSource = src.source
				targetSize = st.Size()
				targetModNano = st.ModTime().UnixNano()
				break
			}
		}
		if targetPath != "" {
			break
		}
		dbPath := filepath.Join(src.dir, "conversations", cascadeID+".db")
		if s, m, ok := statSQLiteWithWAL(dbPath); ok {
			targetPath = dbPath
			targetSource = src.source
			targetSize = s
			targetModNano = m
			dbOnly = true
			break
		}
	}
	if targetPath == "" {
		return
	}

	var (
		ledgerPath   string
		archiveBytes []byte
		archiveSeq   uint64
	)

	job := transcriptJob{
		convID:      cascadeID,
		path:        targetPath,
		source:      targetSource,
		dbOnly:      dbOnly,
		hasStat:     true,
		size:        targetSize,
		modTimeNano: targetModNano,
	}
	sessionKey := targetSource + ":" + cascadeID

	// Fast check under lock whether reparse is needed, then run transcript/SQLite parsing lock-free.
	historyMu.Lock()
	var err error
	ledgerPath, err = tokenLedgerFilePath()
	if err != nil {
		historyMu.Unlock()
		return
	}
	ledger := getOrLoadTokenLedgerLocked(ledgerPath)
	ledgerVersion := ledger.Version
	existing, exists := ledger.Sessions[sessionKey]
	historyMu.Unlock()

	if exists && !sessionNeedsReparse(ledgerVersion, existing, job, targetSize, targetModNano) {
		return
	}

	scanCache := newTokenHistoryScanCache(false)
	scanCache.registerCandidateConvID(targetSource, cascadeID)
	parsedSess, ok := parseTranscriptJobToSession(job, targetSize, targetModNano, scanCache)
	if !ok {
		return
	}

	historyMu.Lock()
	ledger = getOrLoadTokenLedgerLocked(ledgerPath)
	if cur, hasCur := ledger.Sessions[sessionKey]; !hasCur ||
		ledger.Version < currentTokenHistoryLedgerVersion ||
		cur.ModTimeNano < parsedSess.ModTimeNano ||
		(cur.ModTimeNano == parsedSess.ModTimeNano && cur.Size <= parsedSess.Size) ||
		sessionNeedsReparse(ledger.Version, cur, job, targetSize, targetModNano) {
		ledger.Sessions[sessionKey] = parsedSess
		if b, mErr := json.Marshal(ledger); mErr == nil {
			ledgerSeq++
			archiveBytes = b
			archiveSeq = ledgerSeq
		} else {
			slog.Warn("[TokenLedger] failed to marshal archived session", "cascadeID", cascadeID, "err", mErr)
		}
		cachedHistoryResp = nil
	}
	historyMu.Unlock()

	if len(archiveBytes) > 0 && ledgerPath != "" {
		if err := persistTokenLedgerBytes(ledgerPath, archiveBytes, archiveSeq); err != nil {
			slog.Warn("[TokenLedger] failed to save archived session", "cascadeID", cascadeID, "err", err)
		}
	}
}

func roundCost4(v float64) float64 {
	return float64(int(v*10000+0.5)) / 10000
}

func repriceLedgerSessions(ledger *tokenHistoryLedger) bool {
	if ledger == nil {
		return false
	}
	changed := false
	for key, sess := range ledger.Sessions {
		for dateKey, day := range sess.Days {
			if len(day.ModelDetails) == 0 {
				continue
			}
			var dayCost float64
			for modelKey, md := range day.ModelDetails {
				if md == nil {
					continue
				}
				newCost := CalculateCostUSD(modelKey, md.Input, md.CacheRead, md.Output)
				if math.Abs(md.CostUSD-newCost) > 1e-6 {
					md.CostUSD = newCost
					changed = true
				}
				dayCost += newCost
			}
			if math.Abs(day.CostUSD-dayCost) > 1e-6 {
				day.CostUSD = dayCost
				sess.Days[dateKey] = day
				changed = true
			}
		}
		ledger.Sessions[key] = sess
	}
	return changed
}

func patchHistoryFXAndSpeed(base *TokenHistoryResponse, fxRates map[string]float64, fxUpdatedAt int64, speedByModel map[string]ModelSpeedSummary) (*TokenHistoryResponse, bool) {
	if base == nil {
		return nil, false
	}
	needFX := fxUpdatedAt != base.FXUpdatedAt || len(base.FXRates) == 0
	needSpeed := false
	if len(speedByModel) > 0 && len(base.ModelSummary) > 0 {
		for _, m := range base.ModelSummary {
			if sp, ok := speedByModel[m.Model]; ok && sp.Samples > 0 {
				if m.SpeedSamples != sp.Samples || m.MedianTPS != sp.MedianTPS || m.MedianTTFT != sp.MedianTTFT {
					needSpeed = true
					break
				}
			}
		}
	}
	if !needFX && !needSpeed {
		return base, false
	}
	cp := *base
	if needFX {
		cnyRate := fxRates["CNY"]
		if cnyRate <= 0 {
			cnyRate = builtInFallbackFXRates["CNY"]
		}
		cp.FXRates = fxRates
		cp.FXUpdatedAt = fxUpdatedAt
		cp.Summary.EstimatedCostCNY = float64(int(cp.Summary.EstimatedCostUSD*cnyRate*100+0.5)) / 100
	}
	if needSpeed {
		ms := make([]ModelTokenBreakdown, len(base.ModelSummary))
		copy(ms, base.ModelSummary)
		for i := range ms {
			if sp, ok := speedByModel[ms[i].Model]; ok && sp.Samples > 0 {
				ms[i].MedianTPS = sp.MedianTPS
				ms[i].MedianTTFT = sp.MedianTTFT
				ms[i].SpeedSamples = sp.Samples
			}
		}
		cp.ModelSummary = ms
	}
	return &cp, true
}

// GetTokenHistory collects and aggregates token history across all live and archived sessions.
func GetTokenHistory(forceRefresh bool) (*TokenHistoryResponse, error) {
	MaybeRefreshDynamicPricingAsync()
	MaybeRefreshDynamicFXRatesAsync()

	now := time.Now()
	todayKey := now.Format("2006-01-02")
	ledgerPath, _ := tokenLedgerFilePath()

	// Fast path: 15s response cache hit under RLock (zero contention with concurrent readers).
	if !forceRefresh {
		historyMu.RLock()
		resp := cachedHistoryResp
		fresh := resp != nil && cachedLedgerPath == ledgerPath && cachedHistoryDayKey == todayKey && now.Sub(cachedHistoryAt) < 15*time.Second
		historyMu.RUnlock()
		if fresh {
			fxRates, fxUpdatedAt, _ := SnapshotFXRates()
			if fxUpdatedAt == resp.FXUpdatedAt && len(resp.FXRates) > 0 {
				return resp, nil
			}
			historyMu.Lock()
			if cachedHistoryResp != nil && cachedLedgerPath == ledgerPath && cachedHistoryDayKey == todayKey && now.Sub(cachedHistoryAt) < 15*time.Second {
				if patched, changed := patchHistoryFXAndSpeed(cachedHistoryResp, fxRates, fxUpdatedAt, nil); changed {
					cachedHistoryResp = patched
				}
				res := cachedHistoryResp
				historyMu.Unlock()
				return res, nil
			}
			historyMu.Unlock()
		}
	}

	// Singleflight outside historyMu so concurrent refreshes/cold scans coalesce cleanly
	// without blocking RLock cache readers or duplicating filesystem parsing.
	historyFlightMu.Lock()
	if fl := historyFlight; fl != nil && fl.ledgerPath == ledgerPath {
		historyFlightMu.Unlock()
		<-fl.done
		return fl.resp, fl.err
	}
	fl := &tokenHistoryFlight{done: make(chan struct{}), ledgerPath: ledgerPath}
	historyFlight = fl
	historyFlightMu.Unlock()

	var resp *TokenHistoryResponse
	var retErr error
	defer func() {
		fl.resp = resp
		fl.err = retErr
		historyFlightMu.Lock()
		if historyFlight == fl {
			historyFlight = nil
		}
		historyFlightMu.Unlock()
		close(fl.done)
	}()

	// Re-check 15s cache after entering singleflight (another flight may have just populated it).
	now = time.Now()
	todayKey = now.Format("2006-01-02")
	if !forceRefresh {
		historyMu.RLock()
		if cachedHistoryResp != nil && cachedLedgerPath == ledgerPath && cachedHistoryDayKey == todayKey && now.Sub(cachedHistoryAt) < 15*time.Second {
			resp = cachedHistoryResp
			historyMu.RUnlock()
			fxRates, fxUpdatedAt, _ := SnapshotFXRates()
			if patched, changed := patchHistoryFXAndSpeed(resp, fxRates, fxUpdatedAt, nil); changed {
				historyMu.Lock()
				if cachedHistoryResp == resp {
					cachedHistoryResp = patched
				}
				historyMu.Unlock()
				resp = patched
			}
			return resp, nil
		}
		historyMu.RUnlock()
	}

	// Snapshot existing ledger metadata under lock so scanning & parsing run completely lock-free.
	type existingSessionSnap struct {
		size             int64
		modTimeNano      int64
		hasDefault       bool
		needsV4Reparse   bool
		source           string
	}
	historyMu.Lock()
	ledger := getOrLoadTokenLedgerLocked(ledgerPath)
	ledgerVersion := ledger.Version
	existingSnaps := make(map[string]existingSessionSnap, len(ledger.Sessions))
	for key, sess := range ledger.Sessions {
		existingSnaps[key] = existingSessionSnap{
			size:           sess.Size,
			modTimeNano:    sess.ModTimeNano,
			hasDefault:     sessionHasDefaultModel(sess),
			needsV4Reparse: ledgerVersion < currentTokenHistoryLedgerVersion && sessionNeedsV4Reparse(sess),
			source:         sess.Source,
		}
	}
	historyMu.Unlock()

	jobs := collectTranscriptJobs()
	scanCache := newTokenHistoryScanCache(true)
	for _, job := range jobs {
		scanCache.registerCandidateConvID(job.source, job.convID)
	}
	for key, snap := range existingSnaps {
		src, cid, hasSep := strings.Cut(key, ":")
		if !hasSep {
			src = snap.source
			cid = key
		}
		scanCache.registerCandidateConvID(src, cid)
	}

	// Filter to changed/new/backfill-needed jobs (forceRefresh bypasses only the 15s TTL,
	// preserving per-file mtime+size skip for 10x-50x faster steady-state refreshes).
	type parseTask struct {
		key     string
		job     transcriptJob
		size    int64
		modNano int64
	}
	var toParse []parseTask
	for _, job := range jobs {
		if !isSafeConvID(job.convID) {
			continue
		}
		size, modNano, ok := resolveTranscriptJobStat(job)
		if !ok {
			continue
		}
		key := job.source + ":" + job.convID
		if snap, exists := existingSnaps[key]; exists && snap.size == size && snap.modTimeNano == modNano {
			needsBackfill := (snap.hasDefault && (ledgerVersion < currentTokenHistoryLedgerVersion || conversationDBExists(job.convID, job.source))) ||
				snap.needsV4Reparse
			if !needsBackfill {
				continue
			}
		}
		toParse = append(toParse, parseTask{key: key, job: job, size: size, modNano: modNano})
	}

	type parsedSessionResult struct {
		key  string
		sess ledgerSession
		ok   bool
	}
	parsedResults := make([]parsedSessionResult, len(toParse))
	if len(toParse) == 1 {
		sess, ok := parseTranscriptJobToSession(toParse[0].job, toParse[0].size, toParse[0].modNano, scanCache)
		parsedResults[0] = parsedSessionResult{key: toParse[0].key, sess: sess, ok: ok}
	} else if len(toParse) > 1 {
		workers := runtime.GOMAXPROCS(0)
		if workers > 4 {
			workers = 4
		}
		if workers < 2 {
			workers = 2
		}
		if workers > len(toParse) {
			workers = len(toParse)
		}
		taskCh := make(chan int, len(toParse))
		for i := range toParse {
			taskCh <- i
		}
		close(taskCh)
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			go func() {
				defer wg.Done()
				for idx := range taskCh {
					t := toParse[idx]
					sess, ok := parseTranscriptJobToSession(t.job, t.size, t.modNano, scanCache)
					parsedResults[idx] = parsedSessionResult{key: t.key, sess: sess, ok: ok}
				}
			}()
		}
		wg.Wait()
	}

	// Pre-resolve fallback models for any sessions still carrying legacy "default" entries
	// outside historyMu so sanitizeLedgerDefaultEntries never performs SQLite/subprocess I/O under lock.
	preResolvedDefaults := make(map[string]string)
	for key, snap := range existingSnaps {
		if !snap.hasDefault {
			continue
		}
		src, cid, hasSep := strings.Cut(key, ":")
		if !hasSep {
			src = snap.source
			cid = key
		}
		preResolvedDefaults[key] = resolveLedgerSessionFallbackModel(cid, src, scanCache)
	}
	for _, res := range parsedResults {
		if !res.ok || !sessionHasDefaultModel(res.sess) {
			continue
		}
		if _, already := preResolvedDefaults[res.key]; already {
			continue
		}
		src, cid, hasSep := strings.Cut(res.key, ":")
		if !hasSep {
			src = res.sess.Source
			cid = res.key
		}
		preResolvedDefaults[res.key] = resolveLedgerSessionFallbackModel(cid, src, scanCache)
	}

	var ledgerDiskBytes []byte
	var ledgerDiskSeq uint64
	planTier, planMonthlyUSD := PlanMonthlyUSDForTier(LastKnownSubscriptionTier())
	fxRates, fxUpdatedAt, _ := SnapshotFXRates()
	speedByModel := SnapshotModelSpeedStats()

	historyMu.Lock()
	ledger = getOrLoadTokenLedgerLocked(ledgerPath)
	dirty := false
	upgradingVersion := ledger.Version < currentTokenHistoryLedgerVersion
	for _, res := range parsedResults {
		if !res.ok {
			continue
		}
		if existing, exists := ledger.Sessions[res.key]; exists && !upgradingVersion {
			// Do not clobber a newer session archived concurrently (e.g. ArchiveConversationTokens before delete).
			if existing.ModTimeNano > res.sess.ModTimeNano ||
				(existing.ModTimeNano == res.sess.ModTimeNano && existing.Size > res.sess.Size) {
				continue
			}
		}
		ledger.Sessions[res.key] = res.sess
		dirty = true
	}
	if sanitizeLedgerDefaultEntriesWithResolved(ledger, scanCache, preResolvedDefaults) {
		dirty = true
	}
	if ledger.Version < currentTokenHistoryLedgerVersion {
		if repriceLedgerSessions(ledger) {
			dirty = true
		}
		ledger.Version = currentTokenHistoryLedgerVersion
		dirty = true
	}

	if dirty && ledgerPath != "" {
		if b, mErr := json.Marshal(ledger); mErr == nil {
			ledgerSeq++
			ledgerDiskBytes = b
			ledgerDiskSeq = ledgerSeq
		} else {
			slog.Warn("[TokenLedger] failed to marshal token history ledger", "err", mErr)
		}
	}

	// Steady-state fast path: when no sessions changed and day/plan/ledgerPath match,
	// return cached aggregation immediately without re-scanning all ledger sessions.
	if !dirty && cachedHistoryResp != nil && cachedLedgerPath == ledgerPath &&
		cachedHistoryDayKey == todayKey && cachedHistoryPlanTier == planTier {
		if patched, changed := patchHistoryFXAndSpeed(cachedHistoryResp, fxRates, fxUpdatedAt, speedByModel); changed {
			cachedHistoryResp = patched
		}
		cachedHistoryAt = now
		resp = cachedHistoryResp
		historyMu.Unlock()
		return resp, nil
	}

	dailyMap := make(map[string]*DailyTokenRecord)
	modelTotals := make(map[string]*ModelTokenBreakdown)
	var totalTokens, desktopTokens, cliTokens int64
	var totalCostUSD, thisMonthCostUSD float64
	var totalSteps int

	sevenDaysAgo := now.AddDate(0, 0, -7).Format("2006-01-02")
	monthPrefix := now.Format("2006-01")
	var todayTokens, last7dTokens, thisMonthTokens int64

	for _, sess := range ledger.Sessions {
		for dateKey, dayRec := range sess.Days {
			day, ok := dailyMap[dateKey]
			if !ok {
				day = &DailyTokenRecord{
					Date:         dateKey,
					Models:       make(map[string]int64),
					ModelDetails: make(map[string]*ModelTokenBreakdown),
				}
				dailyMap[dateKey] = day
			}

			day.Total += dayRec.Total
			day.Input += dayRec.Input
			day.Output += dayRec.Output
			day.CacheRead += dayRec.CacheRead
			day.Thinking += dayRec.Thinking
			day.Steps += dayRec.Steps
			day.CostUSD += dayRec.CostUSD

			if len(dayRec.ModelDetails) > 0 {
				for rawKey, md := range dayRec.ModelDetails {
					if md == nil || md.Total <= 0 {
						continue
					}
					modelKey := normalizeModelDisplayName(rawKey)
					if modelKey == "" || strings.EqualFold(modelKey, "default") {
						continue
					}
					day.Models[modelKey] += md.Total
					mergeModelBreakdown(day.ModelDetails, modelKey, md.Total, md.Input, md.Output, md.CacheRead, md.Thinking, md.Steps, md.CostUSD)
					mergeModelBreakdown(modelTotals, modelKey, md.Total, md.Input, md.Output, md.CacheRead, md.Thinking, md.Steps, md.CostUSD)
				}
			} else {
				// Legacy archived session (pre-v4) without per-model breakdown: reconstruct cleanly from day totals.
				var validKeys []string
				var modelSum int64
				for rawKey, cnt := range dayRec.Models {
					modelKey := normalizeModelDisplayName(rawKey)
					if modelKey == "" || strings.EqualFold(modelKey, "default") || cnt <= 0 {
						continue
					}
					validKeys = append(validKeys, rawKey)
					modelSum += cnt
				}
				for _, rawKey := range validKeys {
					cnt := dayRec.Models[rawKey]
					modelKey := normalizeModelDisplayName(rawKey)
					day.Models[modelKey] += cnt
					var mIn, mOut, mCache, mThink int64
					var mSteps int
					var mCost float64
					if len(validKeys) == 1 {
						mIn = dayRec.Input
						mOut = dayRec.Output
						mCache = dayRec.CacheRead
						mThink = dayRec.Thinking
						mSteps = dayRec.Steps
						mCost = dayRec.CostUSD
					} else if modelSum > 0 {
						ratio := float64(cnt) / float64(modelSum)
						mIn = int64(float64(dayRec.Input) * ratio)
						mOut = int64(float64(dayRec.Output) * ratio)
						mCache = int64(float64(dayRec.CacheRead) * ratio)
						mThink = int64(float64(dayRec.Thinking) * ratio)
						mSteps = int(float64(dayRec.Steps)*ratio + 0.5)
						if mSteps < 1 && dayRec.Steps > 0 {
							mSteps = 1
						}
						mCost = dayRec.CostUSD * ratio
					}
					mergeModelBreakdown(day.ModelDetails, modelKey, cnt, mIn, mOut, mCache, mThink, mSteps, mCost)
					mergeModelBreakdown(modelTotals, modelKey, cnt, mIn, mOut, mCache, mThink, mSteps, mCost)
				}
			}

			totalTokens += dayRec.Total
			totalCostUSD += dayRec.CostUSD
			totalSteps += dayRec.Steps
			if sess.Source == "cli" {
				cliTokens += dayRec.Total
			} else {
				desktopTokens += dayRec.Total
			}

			if dateKey == todayKey {
				todayTokens += dayRec.Total
			}
			if dateKey >= sevenDaysAgo {
				last7dTokens += dayRec.Total
			}
			if strings.HasPrefix(dateKey, monthPrefix) {
				thisMonthTokens += dayRec.Total
				thisMonthCostUSD += dayRec.CostUSD
			}
		}
	}

	// Build sorted active days matrix
	var dates []string
	for d := range dailyMap {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	var dailyMatrix []DailyTokenRecord
	for _, d := range dates {
		rec := *dailyMap[d]
		rec.CostUSD = roundCost4(rec.CostUSD)
		if len(rec.ModelDetails) > 0 {
			rounded := make(map[string]*ModelTokenBreakdown, len(rec.ModelDetails))
			for k, v := range rec.ModelDetails {
				cp := *v
				cp.CostUSD = roundCost4(cp.CostUSD)
				rounded[k] = &cp
			}
			rec.ModelDetails = rounded
		}
		dailyMatrix = append(dailyMatrix, rec)
	}

	modelSummary := make([]ModelTokenBreakdown, 0, len(modelTotals))
	for _, v := range modelTotals {
		cp := *v
		cp.CostUSD = roundCost4(cp.CostUSD)
		if sp, ok := speedByModel[cp.Model]; ok && sp.Samples > 0 {
			cp.MedianTPS = sp.MedianTPS
			cp.MedianTTFT = sp.MedianTTFT
			cp.SpeedSamples = sp.Samples
		}
		modelSummary = append(modelSummary, cp)
	}
	sort.Slice(modelSummary, func(i, j int) bool {
		if modelSummary[i].Total != modelSummary[j].Total {
			return modelSummary[i].Total > modelSummary[j].Total
		}
		return modelSummary[i].Model < modelSummary[j].Model
	})

	var roiMultiple float64
	if planMonthlyUSD > 0 && thisMonthCostUSD > 0 {
		roiMultiple = math.Round((thisMonthCostUSD/planMonthlyUSD)*10) / 10
	}

	cnyRate := fxRates["CNY"]
	if cnyRate <= 0 {
		cnyRate = builtInFallbackFXRates["CNY"]
	}

	summary := TokenHistorySummary{
		TotalTokens:        totalTokens,
		TodayTokens:        todayTokens,
		Last7dTokens:       last7dTokens,
		ThisMonthTokens:    thisMonthTokens,
		ThisMonthCostUSD:   float64(int(thisMonthCostUSD*100+0.5)) / 100,
		DesktopTokens:      desktopTokens,
		CLITokens:          cliTokens,
		EstimatedCostUSD:   float64(int(totalCostUSD*100+0.5)) / 100,
		EstimatedCostCNY:   float64(int(totalCostUSD*cnyRate*100+0.5)) / 100,
		PlanTier:           planTier,
		PlanMonthlyUSD:     planMonthlyUSD,
		MonthlyROIMultiple: roiMultiple,
		ActiveDays:         len(dailyMatrix),
		TotalSteps:         totalSteps,
	}

	cachedHistoryResp = &TokenHistoryResponse{
		UpdatedAt:    now.UnixMilli(),
		Summary:      summary,
		DailyMatrix:  dailyMatrix,
		ModelSummary: modelSummary,
		FXRates:      fxRates,
		FXUpdatedAt:  fxUpdatedAt,
	}
	cachedHistoryAt = now
	cachedHistoryDayKey = todayKey
	cachedHistoryPlanTier = planTier
	resp = cachedHistoryResp
	historyMu.Unlock()

	if len(ledgerDiskBytes) > 0 && ledgerPath != "" {
		if err := persistTokenLedgerBytes(ledgerPath, ledgerDiskBytes, ledgerDiskSeq); err != nil {
			slog.Warn("[TokenLedger] failed to persist token history ledger", "err", err)
		}
	}

	return resp, nil
}
