package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
)

const (
	stepDetailMaxBatchItems      = 16
	stepDetailMaxItemRunes       = 2400
	stepDetailMaxTotalBatchRunes = 8000
	stepDetailTranslateTimeout   = 20 * time.Second
	stepDetailFallbackTimeout    = 18 * time.Second
	stepDetailCacheMaxEntries    = 500
	stepDetailCacheMaxBytes      = 2 * 1024 * 1024 // 2 MiB hard budget for step_detail_translations.json
	stepDetailDiskFlushDebounce  = 3 * time.Second
	stepDetailFailBackoffTTL     = 90 * time.Second
)

type AIAssistTranslateItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind,omitempty"` // "thought", "tool_title", "tool_body"
	Text string `json:"text"`
}

type AIAssistTranslateRequest struct {
	Items      []AIAssistTranslateItem `json:"items"`
	TargetLang string                  `json:"targetLang,omitempty"`
	Force      bool                    `json:"force,omitempty"`
}

type AIAssistTranslateResponse struct {
	Translations map[string]string `json:"translations"`
	TargetLang   string            `json:"targetLang,omitempty"`
}

// stepDetailTranslatorState holds a dedicated on-demand translation cache isolated from
// live_text_translations.json so long thinking paragraphs cannot bloat or evict Live Activity phrases.
type stepDetailTranslatorState struct {
	mu          sync.Mutex
	loaded      bool
	cachePath   string
	cache       map[string]liveTextCacheEntry
	totalBytes  int
	inFlight    map[string]chan struct{}
	failBackoff map[string]time.Time
	dirty       bool
	flushTimer  *time.Timer
}

func stepDetailCacheFilePath() string {
	return filepath.Join(config.GetDataDir(), "step_detail_translations.json")
}

func (sd *stepDetailTranslatorState) ensureLoadedLocked() {
	want := stepDetailCacheFilePath()
	if sd.loaded && sd.cachePath == want {
		return
	}
	sd.cachePath = want
	sd.cache = make(map[string]liveTextCacheEntry)
	sd.totalBytes = 0
	if sd.inFlight == nil {
		sd.inFlight = make(map[string]chan struct{})
	}
	if sd.failBackoff == nil {
		sd.failBackoff = make(map[string]time.Time)
	}
	sd.loaded = true

	data, err := os.ReadFile(want)
	if err != nil {
		return
	}
	var parsed map[string]liveTextCacheEntry
	if err := json.Unmarshal(data, &parsed); err != nil {
		slog.Warn("[StepDetailTranslate] Failed to parse step_detail_translations.json, starting fresh", "err", err)
		return
	}
	if parsed != nil {
		sd.cache = parsed
		for k, v := range parsed {
			sd.totalBytes += len(k) + len(v.Translated) + 48
		}
		sd.evictIfNeededLocked()
	}
}

func (sd *stepDetailTranslatorState) scheduleDiskFlushLocked() {
	sd.dirty = true
	if sd.flushTimer != nil {
		return
	}
	sd.flushTimer = time.AfterFunc(stepDetailDiskFlushDebounce, func() {
		sd.flushToDisk()
	})
}

func (sd *stepDetailTranslatorState) flushToDisk() {
	sd.mu.Lock()
	sd.flushTimer = nil
	if !sd.dirty || sd.cachePath == "" {
		sd.mu.Unlock()
		return
	}
	sd.dirty = false
	path := sd.cachePath
	snap := make(map[string]liveTextCacheEntry, len(sd.cache))
	for k, v := range sd.cache {
		snap[k] = v
	}
	sd.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return
	}
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

func (sd *stepDetailTranslatorState) evictIfNeededLocked() {
	if len(sd.cache) <= stepDetailCacheMaxEntries && sd.totalBytes <= stepDetailCacheMaxBytes {
		return
	}
	type kv struct {
		k    string
		ts   string
		size int
	}
	all := make([]kv, 0, len(sd.cache))
	for k, v := range sd.cache {
		all = append(all, kv{k: k, ts: v.UpdatedAt, size: len(k) + len(v.Translated) + 48})
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].ts < all[j].ts
	})
	targetEntries := (stepDetailCacheMaxEntries * 9) / 10
	targetBytes := (stepDetailCacheMaxBytes * 9) / 10
	for _, entry := range all {
		if len(sd.cache) <= targetEntries && sd.totalBytes <= targetBytes {
			break
		}
		delete(sd.cache, entry.k)
		sd.totalBytes -= entry.size
		if sd.totalBytes < 0 {
			sd.totalBytes = 0
		}
	}
}

func (sd *stepDetailTranslatorState) putLocked(cacheKey, translated string) {
	sd.ensureLoadedLocked()
	if old, existed := sd.cache[cacheKey]; existed {
		sd.totalBytes -= len(cacheKey) + len(old.Translated) + 48
		if sd.totalBytes < 0 {
			sd.totalBytes = 0
		}
	}
	sd.cache[cacheKey] = liveTextCacheEntry{
		Translated: translated,
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
	}
	sd.totalBytes += len(cacheKey) + len(translated) + 48
	delete(sd.failBackoff, cacheKey)
	sd.evictIfNeededLocked()
	sd.scheduleDiskFlushLocked()
}

func makeStepDetailCacheKey(kind, targetLang, normalizedText string) string {
	sum := sha256.Sum256([]byte(normalizedText))
	shortHash := hex.EncodeToString(sum[:16])
	cleanKind := strings.ToLower(strings.TrimSpace(kind))
	if cleanKind == "" {
		cleanKind = "detail"
	}
	return "detail:" + cleanKind + "|" + strings.ToLower(strings.TrimSpace(targetLang)) + "|" + shortHash
}

func truncateToMaxRunes(raw string, maxRunes int) string {
	if utf8.RuneCountInString(raw) <= maxRunes {
		return raw
	}
	runes := []rune(raw)
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

func looksLikeBareCodeToken(t string) bool {
	if strings.ContainsAny(t, " \t\r\n") {
		return false
	}
	lower := strings.ToLower(t)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "file://") {
		return true
	}
	if strings.HasPrefix(t, "/") || strings.Contains(t, "/Users/") || strings.Contains(t, "/home/") || strings.Contains(t, `C:\`) {
		return true
	}
	// Pure single-token identifier / symbol / flag / filename (e.g. "APIClient+Phase3.swift", "cascade_id", "--no-daemon")
	hasCodePunct := strings.ContainsAny(t, "_./\\:+-=()[]{}<>@#$%^&*~")
	if hasCodePunct {
		return true
	}
	// camelCase / PascalCase single word with internal uppercase (e.g. "handleCascadePermissions")
	hasLower := false
	hasInternalUpper := false
	for i, r := range t {
		if unicode.IsLower(r) {
			hasLower = true
		} else if i > 0 && unicode.IsUpper(r) {
			hasInternalUpper = true
		}
	}
	return hasLower && hasInternalUpper
}

func stepDetailNeedsTranslation(raw, targetLang string) bool {
	t := strings.TrimSpace(raw)
	if t == "" {
		return false
	}
	// Skip pure JSON payloads or bare code/path tokens
	if (strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}")) ||
		(strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")) {
		return false
	}
	if looksLikeBareCodeToken(t) {
		return false
	}

	c := countScripts(t)
	lower := strings.ToLower(strings.TrimSpace(targetLang))
	baseLang := lower
	if idx := strings.IndexByte(lower, '-'); idx > 0 {
		baseLang = lower[:idx]
	}

	switch baseLang {
	case "en":
		return false
	case "zh":
		// Check Japanese kana & other foreign scripts BEFORE the Han ratio check so
		// Japanese text containing Kanji (e.g. "設定ファイルを確認します") is translated.
		if c.kana >= 2 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.han > 0 && c.han*3 >= (c.han+c.latin) {
			return false
		}
		return c.latin >= 4
	case "ja":
		if c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.kana >= 2 && (c.kana+c.han)*3 >= (c.kana+c.han+c.latin) {
			return false
		}
		return c.latin >= 4 || c.han >= 2
	case "ko":
		if c.kana >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.hangul >= 2 && c.hangul*3 >= (c.hangul+c.latin) {
			return false
		}
		return c.latin >= 4 || c.han >= 2
	default:
		return c.latin >= 4 || c.han >= 2 || c.kana >= 2 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3
	}
}

// resolveStepDetailTargetLang honors an explicit client device locale first so multi-device
// sessions (e.g. ja iPhone + zh-Hans Web) receive translations in their own UI language without
// poisoning each other's cache, falling back to gateway prefs / Accept-Language when omitted.
func resolveStepDetailTargetLang(prefs AIAssistPrefs, reqTargetLang, headerHint string) (string, string, bool) {
	if explicit := strings.TrimSpace(reqTargetLang); explicit != "" {
		if isEnglishLangTag(explicit) {
			return "", "", false
		}
		lang, name := normalizeTitleTargetLang(explicit, "")
		if isEnglishLangTag(lang) {
			return "", "", false
		}
		return lang, name, true
	}
	return resolveLiveTranslateTargetLang(prefs, headerHint)
}

func buildStepDetailBatchPrompt(texts []string, targetLang, targetLangName string) string {
	type promptItem struct {
		I int    `json:"i"`
		T string `json:"t"`
	}
	arr := make([]promptItem, 0, len(texts))
	for i, txt := range texts {
		arr = append(arr, promptItem{I: i, T: redactSensitiveForAI(txt)})
	}
	encoded, _ := json.Marshal(arr)

	langSpec := targetLangName
	if langSpec == "" {
		langSpec = targetLang
	} else if targetLang != "" {
		langSpec = fmt.Sprintf("%s (%s)", targetLangName, targetLang)
	}

	var sb strings.Builder
	sb.WriteString("Translate each technical reasoning paragraph or tool summary in the JSON array into natural, accurate, concise ")
	sb.WriteString(langSpec)
	sb.WriteString(".\n")
	sb.WriteString("Rules:\n")
	sb.WriteString("1. Keep code identifiers, file names, CLI flags, API names, model names (e.g. Carbon, Turbo, Gemini, Claude), and paths in their original form.\n")
	sb.WriteString("2. Preserve paragraph tone and technical precision without adding commentary.\n")
	sb.WriteString("3. Output ONLY a valid JSON array of objects [{\"i\":0,\"t\":\"...\"}, ...] matching the exact input indices `i`. No markdown fences.\n\n")
	sb.WriteString("Input:\n")
	sb.Write(encoded)
	return sb.String()
}

func stripOuterMarkdownFence(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		s = s[nl+1:]
	}
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "```") {
		s = strings.TrimSpace(strings.TrimSuffix(s, "```"))
	}
	return s
}

func parseStepDetailBatchResponse(raw string, expectedCount int) map[int]string {
	trimmedRaw := strings.TrimSpace(raw)
	cleaned := stripOuterMarkdownFence(trimmedRaw)
	jsonSlice := cleaned
	if idx := strings.Index(jsonSlice, "["); idx >= 0 {
		if end := strings.LastIndex(jsonSlice, "]"); end > idx {
			jsonSlice = jsonSlice[idx : end+1]
		}
	}
	var arr []struct {
		I int    `json:"i"`
		T string `json:"t"`
	}
	if err := json.Unmarshal([]byte(jsonSlice), &arr); err != nil {
		// Single-item plain-text fallback ONLY when output is genuine plain text (never truncated JSON / fenced code)
		if expectedCount == 1 &&
			!strings.HasPrefix(trimmedRaw, "```") &&
			!strings.HasPrefix(cleaned, "[") &&
			!strings.HasPrefix(cleaned, "{") &&
			!strings.Contains(cleaned, `"i":`) {
			if cleaned != "" {
				return map[int]string{0: cleaned}
			}
		}
		return nil
	}
	out := make(map[int]string, len(arr))
	for _, item := range arr {
		t := strings.TrimSpace(item.T)
		if item.I >= 0 && item.I < expectedCount && t != "" {
			out[item.I] = t
		}
	}
	return out
}

func isStepDetailTranslationAcceptable(orig, translated, targetLang string) bool {
	tr := strings.TrimSpace(translated)
	if tr == "" {
		return false
	}
	// Reject leaked JSON/fence garbage
	if strings.HasPrefix(tr, "```") || strings.Contains(tr, "```json") {
		return false
	}
	// Guard against hallucinated runaway expansions
	origRunes := utf8.RuneCountInString(orig)
	trRunes := utf8.RuneCountInString(tr)
	maxAllowed := origRunes*3 + 240
	if maxAllowed < 400 {
		maxAllowed = 400
	}
	if trRunes > maxAllowed {
		return false
	}
	return isTranslationAcceptable(orig, tr, targetLang)
}

// HandleAIAssistTranslate serves POST /gateway/ai-assist/translate for lazy, user-expanded
// step details and thinking paragraphs with dedicated SHA-256 disk caching and strict token caps.
func (p *Proxy) HandleAIAssistTranslate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req AIAssistTranslateRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}

	result := AIAssistTranslateResponse{
		Translations: make(map[string]string),
	}

	if p == nil || len(req.Items) == 0 || !p.IsAIAssistAvailable() {
		writeJSONOK(w, result)
		return
	}

	prefs := p.AIAssistPrefs()
	// Strict server-side gate: when the feature is disabled, perform zero model calls.
	// req.Force only bypasses temporary failBackoff when the feature is enabled.
	if !prefs.StepDetailTranslateEnabled {
		writeJSONOK(w, result)
		return
	}

	targetLang, targetLangName, ok := resolveStepDetailTargetLang(prefs, req.TargetLang, extractRequestLangHint(r))
	if !ok {
		writeJSONOK(w, result)
		return
	}
	result.TargetLang = targetLang

	type pendingSlot struct {
		cacheKey string
		text     string
		itemIDs  []string
	}

	sd := &p.stepDetailTranslator
	var pending []pendingSlot
	pendingByKey := make(map[string]int)
	var waitChans []chan struct{}
	var waitItems []struct {
		id       string
		cacheKey string
	}

	totalUncachedRunes := 0
	limit := len(req.Items)
	if limit > stepDetailMaxBatchItems {
		limit = stepDetailMaxBatchItems
	}

	sd.mu.Lock()
	sd.ensureLoadedLocked()
	now := time.Now()
	for idx := 0; idx < limit; idx++ {
		item := req.Items[idx]
		itemID := strings.TrimSpace(item.ID)
		if itemID == "" {
			continue
		}
		trimmed := truncateToMaxRunes(strings.TrimSpace(item.Text), stepDetailMaxItemRunes)
		if !stepDetailNeedsTranslation(trimmed, targetLang) {
			continue
		}
		cacheKey := makeStepDetailCacheKey(item.Kind, targetLang, trimmed)
		if cached, hit := sd.cache[cacheKey]; hit && strings.TrimSpace(cached.Translated) != "" {
			result.Translations[itemID] = cached.Translated
			continue
		}
		if until, backedOff := sd.failBackoff[cacheKey]; backedOff && now.Before(until) && !req.Force {
			continue
		}
		if existingIdx, exists := pendingByKey[cacheKey]; exists {
			pending[existingIdx].itemIDs = append(pending[existingIdx].itemIDs, itemID)
			continue
		}
		if ch, inflight := sd.inFlight[cacheKey]; inflight {
			waitChans = append(waitChans, ch)
			waitItems = append(waitItems, struct {
				id       string
				cacheKey string
			}{id: itemID, cacheKey: cacheKey})
			continue
		}

		runeLen := utf8.RuneCountInString(trimmed)
		if totalUncachedRunes+runeLen > stepDetailMaxTotalBatchRunes && len(pending) > 0 {
			break
		}
		totalUncachedRunes += runeLen

		ch := make(chan struct{})
		sd.inFlight[cacheKey] = ch
		pendingByKey[cacheKey] = len(pending)
		pending = append(pending, pendingSlot{
			cacheKey: cacheKey,
			text:     trimmed,
			itemIDs:  []string{itemID},
		})
	}
	sd.mu.Unlock()

	// Wait for any already-in-flight duplicate items
	for _, ch := range waitChans {
		select {
		case <-ch:
		case <-r.Context().Done():
		}
	}
	if len(waitItems) > 0 {
		sd.mu.Lock()
		for _, wi := range waitItems {
			if cached, hit := sd.cache[wi.cacheKey]; hit && strings.TrimSpace(cached.Translated) != "" {
				result.Translations[wi.id] = cached.Translated
			}
		}
		sd.mu.Unlock()
	}

	if len(pending) == 0 {
		writeJSONOK(w, result)
		return
	}

	defer func() {
		sd.mu.Lock()
		for _, slot := range pending {
			if ch, ok := sd.inFlight[slot.cacheKey]; ok {
				delete(sd.inFlight, slot.cacheKey)
				close(ch)
			}
		}
		sd.mu.Unlock()
	}()

	texts := make([]string, len(pending))
	for i, slot := range pending {
		texts[i] = slot.text
	}

	primaryCtx, primaryCancel := context.WithTimeout(r.Context(), stepDetailTranslateTimeout)
	defer primaryCancel()

	prompt := buildStepDetailBatchPrompt(texts, targetLang, targetLangName)
	rawResp, usedModel, primaryErr := p.CallLSModelResponse(primaryCtx, prompt, nil)

	// Never poison failBackoff when the client aborted/disconnected (e.g. collapse or route leave).
	if r.Context().Err() != nil || errors.Is(primaryErr, context.Canceled) {
		writeJSONOK(w, result)
		return
	}

	accepted := make(map[int]string, len(pending))
	if primaryErr == nil {
		for idx, tr := range parseStepDetailBatchResponse(rawResp, len(texts)) {
			if idx >= 0 && idx < len(pending) && isStepDetailTranslationAcceptable(pending[idx].text, tr, targetLang) {
				accepted[idx] = strings.TrimSpace(tr)
			}
		}
	}

	// Partial or full fallback retry ONLY for missing/rejected items using a fresh timeout context.
	if len(accepted) < len(pending) && r.Context().Err() == nil {
		missingIdx := make([]int, 0, len(pending)-len(accepted))
		missingTexts := make([]string, 0, len(pending)-len(accepted))
		for i, slot := range pending {
			if _, ok := accepted[i]; !ok {
				missingIdx = append(missingIdx, i)
				missingTexts = append(missingTexts, slot.text)
			}
		}
		if fb := p.ResolveAIAssistFallbackModel(r.Context(), usedModel.Enum); fb != nil {
			fbCtx, fbCancel := context.WithTimeout(r.Context(), stepDetailFallbackTimeout)
			fbPrompt := buildStepDetailBatchPrompt(missingTexts, targetLang, targetLangName)
			fbResp, _, fbErr := p.CallLSModelResponse(fbCtx, fbPrompt, fb)
			fbCancel()

			if r.Context().Err() != nil || errors.Is(fbErr, context.Canceled) {
				// Save any primary hits we already got, but do NOT poison backoff for cancelled fallback items.
				if len(accepted) > 0 {
					sd.mu.Lock()
					for idx, tr := range accepted {
						slot := pending[idx]
						sd.putLocked(slot.cacheKey, tr)
						for _, id := range slot.itemIDs {
							result.Translations[id] = tr
						}
					}
					sd.mu.Unlock()
				}
				writeJSONOK(w, result)
				return
			}
			if fbErr == nil {
				for subIdx, tr := range parseStepDetailBatchResponse(fbResp, len(missingTexts)) {
					if subIdx >= 0 && subIdx < len(missingIdx) {
						origIdx := missingIdx[subIdx]
						if isStepDetailTranslationAcceptable(pending[origIdx].text, tr, targetLang) {
							accepted[origIdx] = strings.TrimSpace(tr)
						}
					}
				}
			}
		}
	}

	sd.mu.Lock()
	failUntil := time.Now().Add(stepDetailFailBackoffTTL)
	for i, slot := range pending {
		if tr, ok := accepted[i]; ok && tr != "" {
			sd.putLocked(slot.cacheKey, tr)
			for _, id := range slot.itemIDs {
				result.Translations[id] = tr
			}
		} else {
			sd.failBackoff[slot.cacheKey] = failUntil
		}
	}
	sd.mu.Unlock()

	writeJSONOK(w, result)
}
