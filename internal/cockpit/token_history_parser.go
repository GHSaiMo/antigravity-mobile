package cockpit

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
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
	"unicode"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/procutil"
)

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

const maxTranscriptLineBytes = 16 * 1024 * 1024

// forEachJSONLLineBounded streams newline-delimited lines from r using a capped per-line buffer.
// Unlike bufio.Scanner (which aborts the entire file on bufio.ErrTooLong), any single line
// exceeding maxLineBytes is cleanly drained and skipped so all subsequent lines are still parsed.
func forEachJSONLLineBounded(r io.Reader, maxLineBytes int, fn func(line []byte)) {
	if r == nil || maxLineBytes <= 0 || fn == nil {
		return
	}
	br := bufio.NewReaderSize(r, 64*1024)
	var lineBuf []byte
	for {
		frag, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			lineBuf = append(lineBuf[:0], frag...)
			oversized := len(lineBuf) > maxLineBytes
			for errors.Is(err, bufio.ErrBufferFull) {
				frag, err = br.ReadSlice('\n')
				if !oversized {
					if len(lineBuf)+len(frag) > maxLineBytes {
						oversized = true
						lineBuf = lineBuf[:0]
					} else {
						lineBuf = append(lineBuf, frag...)
					}
				}
			}
			if !oversized && len(lineBuf) > 0 {
				fn(bytes.TrimRight(lineBuf, "\r\n"))
			}
			lineBuf = lineBuf[:0]
			if err != nil {
				return
			}
			continue
		}
		if len(frag) > 0 {
			if len(frag) <= maxLineBytes {
				fn(bytes.TrimRight(frag, "\r\n"))
			}
		}
		if err != nil {
			return
		}
	}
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

	currentModel := ""
	parentConvID := ""
	fallbackDateKey := ""
	var stepDates map[int]string

	forEachJSONLLineBounded(f, maxTranscriptLineBytes, func(line []byte) {
		if len(line) == 0 {
			return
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
			return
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
				return
			}
		}

		var step transcriptStepLite
		if err := json.Unmarshal(line, &step); err != nil {
			return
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
	})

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
	"model_placeholder_m26":          "Claude Opus 4.6 (Thinking)",
	"claude-opus-4-6":                "Claude Opus 4.6 (Thinking)",
	"claude-opus-4-6-thinking":       "Claude Opus 4.6 (Thinking)",
	"model_placeholder_m35":          "Claude Sonnet 4.6 (Thinking)",
	"claude-sonnet-4-6":              "Claude Sonnet 4.6 (Thinking)",
	"claude-sonnet-4-6-thinking":     "Claude Sonnet 4.6 (Thinking)",
	"claude-opus-4-5":                "Claude Opus 4.5",
	"claude-sonnet-4-5":              "Claude Sonnet 4.5",
	"model_placeholder_m36":          "Gemini 3.1 Pro (Low)",
	"gemini-3.1-pro-low":             "Gemini 3.1 Pro (Low)",
	"model_placeholder_m37":          "Gemini 3.1 Pro (High)",
	"gemini-3.1-pro-high":            "Gemini 3.1 Pro (High)",
	"model_placeholder_m318":         "Gemini 3.8 Flash (High)",
	"gemini-3.8-flash-high":          "Gemini 3.8 Flash (High)",
	"model_placeholder_m319":         "Gemini 3.8 Flash (Medium)",
	"gemini-3.8-flash-medium":        "Gemini 3.8 Flash (Medium)",
	"model_placeholder_m320":         "Gemini 3.8 Flash (Low)",
	"gemini-3.8-flash-low":           "Gemini 3.8 Flash (Low)",
	"model_placeholder_m322":         "Gemini 3.8 Flash",
	"gemini-3.8-flash-tiered":        "Gemini 3.8 Flash",
	"gemini-3.5-flash-lite":          "Gemini 3.5 Flash Lite",
	"model_placeholder_m400":         "Claude Opus 5.5 (Low)",
	"claude-opus-5-5-low":            "Claude Opus 5.5 (Low)",
	"model_placeholder_m401":         "Claude Opus 5.5 (Medium)",
	"claude-opus-5-5-medium":         "Claude Opus 5.5 (Medium)",
	"model_placeholder_m402":         "Claude Opus 5.5 (High)",
	"claude-opus-5-5-high":           "Claude Opus 5.5 (High)",
	"claude-opus-5-5-xhigh":          "Claude Opus 5.5 (XHigh)",
	"model_placeholder_m403":         "Claude Sonnet 5.5 (Low)",
	"claude-sonnet-5-5-low":          "Claude Sonnet 5.5 (Low)",
	"model_placeholder_m404":         "Claude Sonnet 5.5 (Medium)",
	"claude-sonnet-5-5-medium":       "Claude Sonnet 5.5 (Medium)",
	"model_placeholder_m405":         "Claude Sonnet 5.5 (High)",
	"claude-sonnet-5-5-high":         "Claude Sonnet 5.5 (High)",
	"claude-sonnet-5-5-xhigh":        "Claude Sonnet 5.5 (XHigh)",
	"model_placeholder_m417":         "Gemini 4 Argon (High)",
	"gemini-4-argon-high":            "Gemini 4 Argon (High)",
	"model_placeholder_m418":         "Gemini 4 Argon (Medium)",
	"gemini-4-argon-medium":          "Gemini 4 Argon (Medium)",
	"model_placeholder_m419":         "Gemini 4 Argon (Low)",
	"gemini-4-argon-low":             "Gemini 4 Argon (Low)",
	"model_placeholder_m420":         "Gemini 4 Carbon (High)",
	"model_placeholder_m427":         "Gemini 4 Carbon (High)",
	"gemini-4-carbon-high":           "Gemini 4 Carbon (High)",
	"model_placeholder_m421":         "Gemini 4 Carbon (Medium)",
	"gemini-4-carbon-medium":         "Gemini 4 Carbon (Medium)",
	"model_placeholder_m422":         "Gemini 4 Carbon (Low)",
	"gemini-4-carbon-low":            "Gemini 4 Carbon (Low)",
	"model_placeholder_m525":         "Gemini 4 Hydrogen (High)",
	"gemini-4-hydrogen-high":         "Gemini 4 Hydrogen (High)",
	"gemini-4-hydrogen-tiered-high":  "Gemini 4 Hydrogen (High)",
	"model_placeholder_m526":         "Gemini 4 Hydrogen (Medium)",
	"gemini-4-hydrogen-medium":       "Gemini 4 Hydrogen (Medium)",
	"model_placeholder_m527":         "Gemini 4 Hydrogen (Low)",
	"gemini-4-hydrogen-low":          "Gemini 4 Hydrogen (Low)",
	"model_placeholder_m528":         "Gemini 4 Hydrogen (XHigh)",
	"gemini-4-hydrogen-xhigh":        "Gemini 4 Hydrogen (XHigh)",
	"gemini-4-hydrogen-tiered-xhigh": "Gemini 4 Hydrogen (XHigh)",
	"model_placeholder_m530":         "Gemini 4 Hydrogen (High)",
	"model_placeholder_m531":         "Gemini 4 Hydrogen (XHigh)",
	"model_placeholder_m532":         "Gemini 4 Neon (High)",
	"gemini-4-neon-high":             "Gemini 4 Neon (High)",
	"model_placeholder_m533":         "Gemini 4 Neon (Medium)",
	"gemini-4-neon-medium":           "Gemini 4 Neon (Medium)",
	"model_placeholder_m534":         "Gemini 4 Neon (Low)",
	"gemini-4-neon-low":              "Gemini 4 Neon (Low)",
	"model_placeholder_m535":         "Gemini 4 Neon (XHigh)",
	"gemini-4-neon-xhigh":            "Gemini 4 Neon (XHigh)",
	"model_placeholder_m537":         "Orchestrator (Neon)",
	"gemini-pro-orchestrator-neon":   "Orchestrator (Neon)",
	"model_placeholder_m667":         "Orchestrator (Carbon)",
	"gemini-pro-orchestrator":        "Orchestrator (Carbon)",
	"model_placeholder_m681":         "Orchestrator (Argon)",
	"gemini-pro-orchestrator-argon":  "Orchestrator (Argon)",
	"model_placeholder_m669":         "Gemini 4 Hydrogen (Orchestrator)",
	"gemini-flash-worker-agy":        "Gemini 4 Hydrogen (Orchestrator)",
	"gpt-oss-120b-medium":            "GPT-OSS 120B (Medium)",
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
		case "none":
			suffix = "None"
		case "minimal":
			suffix = "Minimal"
		case "low":
			suffix = "Low"
		case "medium":
			suffix = "Medium"
		case "high":
			suffix = "High"
		case "xhigh", "extra":
			suffix = "XHigh"
		case "max":
			suffix = "Max"
		case "ultra":
			suffix = "Ultra"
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
			r, size := utf8.DecodeRuneInString(p)
			if size > 0 && !(r == utf8.RuneError && size == 1) {
				out = append(out, string(unicode.ToUpper(r))+p[size:])
			} else {
				out = append(out, p)
			}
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
