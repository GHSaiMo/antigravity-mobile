package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	stepDetailMaxBatchItems      = 16
	stepDetailMaxItemRunes       = 2400
	stepDetailMaxTotalBatchRunes = 8000
	stepDetailTranslateTimeout   = 22 * time.Second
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

func stepDetailNeedsTranslation(raw, targetLang string) bool {
	t := strings.TrimSpace(raw)
	if t == "" {
		return false
	}
	// Skip pure JSON payloads or raw file paths
	if (strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}")) ||
		(strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")) {
		return false
	}
	if !strings.Contains(t, " ") && (strings.HasPrefix(t, "/") || strings.Contains(t, "/Users/") || strings.Contains(t, `C:\`)) {
		return false
	}

	var hanCount, kanaCount, latinCount int
	for _, r := range t {
		switch {
		case unicode.Is(unicode.Han, r):
			hanCount++
		case (r >= 0x3040 && r <= 0x30ff) || (r >= 0x31f0 && r <= 0x31ff):
			kanaCount++
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			latinCount++
		}
	}

	lower := strings.ToLower(strings.TrimSpace(targetLang))
	baseLang := lower
	if idx := strings.IndexByte(lower, '-'); idx > 0 {
		baseLang = lower[:idx]
	}

	switch baseLang {
	case "en":
		return false
	case "zh":
		if hanCount > 0 && hanCount*3 >= (hanCount+latinCount) {
			return false
		}
		return latinCount >= 4 || kanaCount >= 2
	case "ja":
		if kanaCount >= 2 && (kanaCount+hanCount)*3 >= (kanaCount+hanCount+latinCount) {
			return false
		}
		return latinCount >= 4 || hanCount >= 2
	default:
		return latinCount >= 4 || hanCount >= 2 || kanaCount >= 2
	}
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

func parseStepDetailBatchResponse(raw string, expectedCount int) map[int]string {
	cleaned := strings.TrimSpace(raw)
	if idx := strings.Index(cleaned, "["); idx >= 0 {
		if end := strings.LastIndex(cleaned, "]"); end > idx {
			cleaned = cleaned[idx : end+1]
		}
	}
	var arr []struct {
		I int    `json:"i"`
		T string `json:"t"`
	}
	if err := json.Unmarshal([]byte(cleaned), &arr); err != nil {
		// Single-item plain-text fallback if model omitted JSON wrapper on 1-element input
		if expectedCount == 1 && !strings.HasPrefix(strings.TrimSpace(raw), "[") && !strings.HasPrefix(strings.TrimSpace(raw), "{") {
			plain := strings.TrimSpace(raw)
			plain = strings.TrimPrefix(plain, "```")
			plain = strings.TrimSuffix(plain, "```")
			plain = strings.TrimSpace(plain)
			if plain != "" {
				return map[int]string{0: plain}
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

// HandleAIAssistTranslate serves POST /gateway/ai-assist/translate for lazy, user-expanded
// step details and thinking paragraphs with SHA-256 disk caching and strict token caps.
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
	if !req.Force && !prefs.StepDetailTranslateEnabled {
		writeJSONOK(w, result)
		return
	}

	fallbackHint := strings.TrimSpace(req.TargetLang)
	if fallbackHint == "" {
		fallbackHint = extractRequestLangHint(r)
	}
	targetLang, targetLangName, ok := resolveLiveTranslateTargetLang(prefs, fallbackHint)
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

	lt := &p.liveTextTranslator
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

	lt.mu.Lock()
	lt.ensureLoadedLocked()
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
		if cached, hit := lt.cache[cacheKey]; hit && strings.TrimSpace(cached.Translated) != "" {
			result.Translations[itemID] = cached.Translated
			continue
		}
		if until, backedOff := lt.failBackoff[cacheKey]; backedOff && now.Before(until) && !req.Force {
			continue
		}
		if existingIdx, exists := pendingByKey[cacheKey]; exists {
			pending[existingIdx].itemIDs = append(pending[existingIdx].itemIDs, itemID)
			continue
		}
		if ch, inflight := lt.inFlight[cacheKey]; inflight {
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
		lt.inFlight[cacheKey] = ch
		pendingByKey[cacheKey] = len(pending)
		pending = append(pending, pendingSlot{
			cacheKey: cacheKey,
			text:     trimmed,
			itemIDs:  []string{itemID},
		})
	}
	lt.mu.Unlock()

	// Wait for any already-in-flight duplicate items
	for _, ch := range waitChans {
		select {
		case <-ch:
		case <-r.Context().Done():
		}
	}
	if len(waitItems) > 0 {
		lt.mu.Lock()
		for _, wi := range waitItems {
			if cached, hit := lt.cache[wi.cacheKey]; hit && strings.TrimSpace(cached.Translated) != "" {
				result.Translations[wi.id] = cached.Translated
			}
		}
		lt.mu.Unlock()
	}

	if len(pending) == 0 {
		writeJSONOK(w, result)
		return
	}

	defer func() {
		lt.mu.Lock()
		for _, slot := range pending {
			if ch, ok := lt.inFlight[slot.cacheKey]; ok {
				delete(lt.inFlight, slot.cacheKey)
				close(ch)
			}
		}
		lt.mu.Unlock()
	}()

	texts := make([]string, len(pending))
	for i, slot := range pending {
		texts[i] = slot.text
	}

	tCtx, cancel := context.WithTimeout(r.Context(), stepDetailTranslateTimeout)
	defer cancel()

	prompt := buildStepDetailBatchPrompt(texts, targetLang, targetLangName)
	rawResp, usedModel, err := p.CallLSModelResponse(tCtx, prompt, nil)
	parsed := map[int]string(nil)
	if err == nil {
		parsed = parseStepDetailBatchResponse(rawResp, len(texts))
	}
	if len(parsed) == 0 {
		if fb := p.ResolveAIAssistFallbackModel(tCtx, usedModel.Enum); fb != nil {
			if fbResp, _, fbErr := p.CallLSModelResponse(tCtx, prompt, fb); fbErr == nil {
				parsed = parseStepDetailBatchResponse(fbResp, len(texts))
			}
		}
	}

	lt.mu.Lock()
	failUntil := time.Now().Add(90 * time.Second)
	for i, slot := range pending {
		if tr, ok := parsed[i]; ok && strings.TrimSpace(tr) != "" {
			lt.putLocked(slot.cacheKey, tr)
			for _, id := range slot.itemIDs {
				result.Translations[id] = tr
			}
		} else {
			lt.failBackoff[slot.cacheKey] = failUntil
		}
	}
	lt.mu.Unlock()

	writeJSONOK(w, result)
}
