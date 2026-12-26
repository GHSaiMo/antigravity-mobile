package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

const (
	liveTextCacheMaxEntries         = 4000
	liveTextFailBackoff             = 10 * time.Minute
	liveTextBatchTimeout            = 15 * time.Second
	liveTextSingleTimeout           = 12 * time.Second
	liveTextChapterTranslateTimeout = 6 * time.Second
	liveTextChapterFallbackTimeout  = 4 * time.Second
	liveTextLiveActivityWaitCap     = 1500 * time.Millisecond
	liveTextDiskFlushDebounce       = 2 * time.Second
	liveTextSummaryEventMinInterval = 5 * time.Second
	liveTextMaxStepBatchItems       = 24
	liveTextMaxTitleOverlayBatch    = 8
	liveTextMaxChapterBatchItems    = 32
	liveTextMaxStepOutputRunes      = 160
	liveTextMaxFocusOutputRunes     = 200
	liveTextMaxChapterOutputRunes   = 160
	liveTextMaxInputRunes           = 240
	liveTextRecentPlansToSchedule   = 2
	liveTextMaxCascadeVersions      = 2048
	liveTextMaxFailBackoffs         = 2048
)

// liveTextFocusDebounce coalesces rapid ephemeral update_focus transitions per cascade
// so transient phrases replaced within ~1.2s never burn an LLM call.
var liveTextFocusDebounce = 1200 * time.Millisecond

const (
	liveTextKindStep    = "step"
	liveTextKindFocus   = "focus"
	liveTextKindChapter = "chapter"
	liveTextKindSwarm   = "swarm"
)

type liveTextCacheEntry struct {
	Translated string `json:"translated"`
	UpdatedAt  string `json:"updatedAt"`
}

type focusDebounceEntry struct {
	timer *time.Timer
	gen   uint64
	text  string
}

type liveTextTranslatorState struct {
	mu                     sync.RWMutex
	flushMu                sync.Mutex
	loaded                 bool
	cachePath              string
	cache                  map[string]liveTextCacheEntry
	inFlight               map[string]chan struct{}
	failBackoff            map[string]time.Time
	cascadeVersion         map[string]uint64
	focusDebounceSeq       uint64
	focusDebounce          map[string]focusDebounceEntry
	lastSummaryEventNotify time.Time
	prefsVersion           uint64
	dirty                  bool
	flushSeq               uint64
	flushedSeq             uint64
	flushTimer             *time.Timer
	closed                 bool
	ctx                    context.Context
	cancel                 context.CancelFunc
	wg                     sync.WaitGroup
}

func (lt *liveTextTranslatorState) baseContextLocked() context.Context {
	if lt.ctx == nil {
		lt.ctx, lt.cancel = context.WithCancel(context.Background())
	}
	return lt.ctx
}

func (lt *liveTextTranslatorState) isClosed() bool {
	lt.mu.RLock()
	closed := lt.closed
	lt.mu.RUnlock()
	return closed
}

func liveTextCacheFilePath() string {
	return filepath.Join(config.GetDataDir(), "live_text_translations.json")
}

func (lt *liveTextTranslatorState) initMapsLocked() {
	if lt.cache == nil {
		lt.cache = make(map[string]liveTextCacheEntry)
	}
	if lt.inFlight == nil {
		lt.inFlight = make(map[string]chan struct{})
	}
	if lt.failBackoff == nil {
		lt.failBackoff = make(map[string]time.Time)
	}
	if lt.cascadeVersion == nil {
		lt.cascadeVersion = make(map[string]uint64)
	}
	if lt.focusDebounce == nil {
		lt.focusDebounce = make(map[string]focusDebounceEntry)
	}
}

// ensureLoaded performs cold disk read & JSON unmarshal OUTSIDE lt.mu so concurrent readers
// never stall behind filesystem I/O, using an RLock fast path when already warm.
func (lt *liveTextTranslatorState) ensureLoaded(want string) {
	lt.mu.RLock()
	if lt.loaded && lt.cachePath == want {
		lt.mu.RUnlock()
		return
	}
	lt.mu.RUnlock()

	var parsed map[string]liveTextCacheEntry
	if data, err := os.ReadFile(want); err == nil {
		if err := json.Unmarshal(data, &parsed); err != nil {
			slog.Warn("[LiveTextTranslate] Failed to parse live_text_translations.json, starting fresh", "err", err)
			parsed = nil
		}
	}

	lt.mu.Lock()
	defer lt.mu.Unlock()
	if lt.loaded && lt.cachePath == want {
		return
	}
	lt.cachePath = want
	if parsed != nil {
		lt.cache = parsed
	} else {
		lt.cache = make(map[string]liveTextCacheEntry)
	}
	lt.initMapsLocked()
	lt.loaded = true
}

func (lt *liveTextTranslatorState) ensureLoadedLocked() {
	want := liveTextCacheFilePath()
	if lt.loaded && lt.cachePath == want {
		return
	}
	lt.cachePath = want
	lt.cache = make(map[string]liveTextCacheEntry)
	lt.initMapsLocked()
	lt.loaded = true

	data, err := os.ReadFile(want)
	if err != nil {
		return
	}
	var parsed map[string]liveTextCacheEntry
	if err := json.Unmarshal(data, &parsed); err != nil {
		slog.Warn("[LiveTextTranslate] Failed to parse live_text_translations.json, starting fresh", "err", err)
		return
	}
	if parsed != nil {
		lt.cache = parsed
	}
}

func (lt *liveTextTranslatorState) scheduleDiskFlushLocked() {
	if lt.closed {
		return
	}
	lt.dirty = true
	if lt.flushTimer != nil {
		return
	}
	expectedPath := lt.cachePath
	if expectedPath == "" {
		expectedPath = liveTextCacheFilePath()
	}
	lt.flushTimer = time.AfterFunc(liveTextDiskFlushDebounce, func() {
		lt.flushToDiskIfPathMatches(expectedPath)
	})
}

func (lt *liveTextTranslatorState) stopTimers() {
	lt.mu.Lock()
	lt.closed = true
	lt.dirty = false
	if lt.flushTimer != nil {
		lt.flushTimer.Stop()
		lt.flushTimer = nil
	}
	for id, ent := range lt.focusDebounce {
		if ent.timer != nil {
			ent.timer.Stop()
		}
		delete(lt.focusDebounce, id)
	}
	cancel := lt.cancel
	lt.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	lt.wg.Wait()

	// Wait for any in-flight disk write to complete before shutdown returns.
	lt.flushMu.Lock()
	lt.flushMu.Unlock()
}

func (lt *liveTextTranslatorState) flushToDisk() {
	lt.flushToDiskIfPathMatches("")
}

func (lt *liveTextTranslatorState) flushToDiskIfPathMatches(expectedPath string) {
	lt.mu.Lock()
	if lt.flushTimer != nil {
		lt.flushTimer.Stop()
		lt.flushTimer = nil
	}
	if lt.closed || !lt.dirty || lt.cachePath == "" {
		lt.dirty = false
		lt.mu.Unlock()
		return
	}
	currentPath := liveTextCacheFilePath()
	if (expectedPath != "" && currentPath != expectedPath) || currentPath != lt.cachePath {
		lt.dirty = false
		lt.mu.Unlock()
		return
	}
	lt.dirty = false
	lt.flushSeq++
	seq := lt.flushSeq
	path := lt.cachePath
	snap := make(map[string]liveTextCacheEntry, len(lt.cache))
	for k, v := range lt.cache {
		snap[k] = v
	}
	lt.wg.Add(1)
	lt.mu.Unlock()
	defer lt.wg.Done()

	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	payload := append(data, '\n')

	lt.flushMu.Lock()
	if lt.isClosed() || seq <= lt.flushedSeq || liveTextCacheFilePath() != path {
		lt.flushMu.Unlock()
		return
	}
	writeErr := writeFileAtomic(path, payload, 0o600)
	if writeErr == nil {
		lt.flushedSeq = seq
	}
	lt.flushMu.Unlock()

	if writeErr != nil {
		lt.mu.Lock()
		if !lt.closed && lt.cachePath == path && liveTextCacheFilePath() == path {
			lt.scheduleDiskFlushLocked()
		}
		lt.mu.Unlock()
	}
}

func (lt *liveTextTranslatorState) putLocked(cacheKey, translated string) {
	lt.ensureLoadedLocked()
	if len(lt.cache) >= liveTextCacheMaxEntries {
		// Evict oldest ~10% entries to keep cache bounded cleanly.
		type kv struct {
			k  string
			ts string
		}
		all := make([]kv, 0, len(lt.cache))
		for k, v := range lt.cache {
			all = append(all, kv{k: k, ts: v.UpdatedAt})
		}
		sort.Slice(all, func(i, j int) bool {
			return all[i].ts < all[j].ts
		})
		evictCount := len(all) / 10
		if evictCount < 1 {
			evictCount = 1
		}
		for i := 0; i < evictCount && i < len(all); i++ {
			delete(lt.cache, all[i].k)
		}
	}
	lt.cache[cacheKey] = liveTextCacheEntry{
		Translated: translated,
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
	}
	delete(lt.failBackoff, cacheKey)
	lt.scheduleDiskFlushLocked()
}

func (lt *liveTextTranslatorState) BumpPrefsVersion() {
	lt.mu.Lock()
	lt.prefsVersion++
	lt.mu.Unlock()
}

func (p *Proxy) clearLiveTextTranslateBackoff() {
	if p == nil {
		return
	}
	lt := &p.liveTextTranslator
	lt.mu.Lock()
	lt.failBackoff = make(map[string]time.Time)
	lt.mu.Unlock()
}

func (lt *liveTextTranslatorState) pruneFailBackoffLocked(now time.Time) {
	if len(lt.failBackoff) == 0 {
		return
	}
	for k, retryAt := range lt.failBackoff {
		if !now.Before(retryAt) {
			delete(lt.failBackoff, k)
		}
	}
	if len(lt.failBackoff) > liveTextMaxFailBackoffs {
		for k := range lt.failBackoff {
			delete(lt.failBackoff, k)
			if len(lt.failBackoff) <= liveTextMaxFailBackoffs/2 {
				break
			}
		}
	}
}

func (lt *liveTextTranslatorState) setFailBackoffLocked(key string, until time.Time) {
	if key == "" {
		return
	}
	if lt.failBackoff == nil {
		lt.failBackoff = make(map[string]time.Time)
	}
	if len(lt.failBackoff) >= liveTextMaxFailBackoffs {
		lt.pruneFailBackoffLocked(time.Now())
	}
	lt.failBackoff[key] = until
}

// PurgeCascade removes per-cascade version tracking when a conversation is deleted.
func (lt *liveTextTranslatorState) PurgeCascade(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	lt.mu.Lock()
	delete(lt.cascadeVersion, cid)
	if ent, ok := lt.focusDebounce[cid]; ok {
		if ent.timer != nil {
			ent.timer.Stop()
		}
		delete(lt.focusDebounce, cid)
	}
	lt.mu.Unlock()
}

func (lt *liveTextTranslatorState) bumpCascadeVersionLocked(cascadeID string) {
	if cascadeID == "" {
		return
	}
	if lt.cascadeVersion == nil {
		lt.cascadeVersion = make(map[string]uint64)
	}
	if _, exists := lt.cascadeVersion[cascadeID]; !exists && len(lt.cascadeVersion) >= liveTextMaxCascadeVersions {
		for cid := range lt.cascadeVersion {
			if IsDeletedCascade(cid) {
				delete(lt.cascadeVersion, cid)
			}
		}
		if len(lt.cascadeVersion) >= liveTextMaxCascadeVersions {
			for cid := range lt.cascadeVersion {
				if cid == cascadeID {
					continue
				}
				delete(lt.cascadeVersion, cid)
				if len(lt.cascadeVersion) <= liveTextMaxCascadeVersions/2 {
					break
				}
			}
		}
	}
	lt.cascadeVersion[cascadeID]++
}

func (p *Proxy) liveTextTranslateSignature(cascadeID string) string {
	if p == nil {
		return ""
	}
	lt := &p.liveTextTranslator
	lt.mu.RLock()
	pv := lt.prefsVersion
	cv := lt.cascadeVersion[cascadeID]
	lt.mu.RUnlock()
	return fmt.Sprintf("%d:%d", pv, cv)
}

func normalizeLiveTextKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	needsCollapse := false
	prevSpace := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' {
			if prevSpace {
				needsCollapse = true
				break
			}
			prevSpace = true
		} else if c == '\t' || c == '\n' || c == '\r' || c == '\f' {
			needsCollapse = true
			break
		} else {
			prevSpace = false
		}
	}
	if !needsCollapse {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	inWS := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' {
			if !inWS {
				sb.WriteByte(' ')
				inWS = true
			}
			continue
		}
		inWS = false
		sb.WriteByte(c)
	}
	return sb.String()
}

func makeLiveTextCacheKey(kind, targetLang, original string) string {
	return kind + "|" + strings.ToLower(strings.TrimSpace(targetLang)) + "|" + normalizeLiveTextKey(original)
}

// extractRequestLangHint extracts an explicit client BCP-47 locale tag hint using precedence:
// ?lang= (!= auto/system) > mgy_lang cookie (!= auto/system) > RFC q-weighted Accept-Language.
func extractRequestLangHint(r *http.Request) string {
	return extractRequestNativeLocaleHint(r)
}

// resolveLiveTranslateTargetLang resolves the effective non-English target language for live
// step-plan and focus translation. Returns ok=false when the caller/device is explicitly English
// or when the resolved target language is English.
func resolveLiveTranslateTargetLang(prefs AIAssistPrefs, fallbackLang string) (string, string, bool) {
	// Explicit English client/device ALWAYS suppresses live translation even if another device
	// enabled a non-English translation target on the gateway.
	if fb := strings.TrimSpace(fallbackLang); fb != "" && isEnglishLangTag(fb) {
		return "", "", false
	}
	rawCode := strings.TrimSpace(prefs.TitleTranslateLang)
	rawName := strings.TrimSpace(prefs.TitleTranslateLangName)
	if rawCode == "" {
		rawCode = strings.TrimSpace(fallbackLang)
		rawName = ""
	}
	if rawCode == "" {
		rawCode = i18n.GetNativeLocale()
		rawName = ""
	}
	targetLang, targetLangName := normalizeTitleTargetLang(rawCode, rawName)
	if isEnglishLangTag(targetLang) {
		return "", "", false
	}
	return targetLang, targetLangName, true
}

func hasCommonEnglishGlueWord(s string) bool {
	lower := " " + strings.ToLower(s) + " "
	for _, w := range []string{" to ", " and ", " for ", " with ", " from ", " into ", " the ", " in ", " on ", " of "} {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// liveTextNeedsTranslation checks whether a step-plan item or focus phrase needs translation
// into targetLang. Compared to titleNeedsTranslation, it handles mixed-language technical items
// such as "Install to 九仔 and restart mgy" or "Deploy to 九仔" cleanly without skipping them.
func liveTextNeedsTranslation(raw, targetLang string) bool {
	t := strings.TrimSpace(raw)
	if t == "" || utf8.RuneCountInString(t) > liveTextMaxInputRunes {
		return false
	}
	if strings.HasPrefix(t, "/") || strings.Contains(t, "/Users/") || strings.Contains(t, "/home/") || strings.Contains(t, `C:\`) {
		return false
	}
	if looksLikeBareCodeToken(t) || looksLikeShellCommand(t) || looksLikeLowercaseIdentifierSlug(t) {
		return false
	}

	var hanCount, kanaCount, hangulCount, latinCount, cyrillicCount, arabicCount, thaiCount, hebrewCount int
	var firstLetter rune
	for _, r := range t {
		isLatin := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		isHan := unicode.Is(unicode.Han, r)
		isKana := (r >= 0x3040 && r <= 0x30ff) || (r >= 0x31f0 && r <= 0x31ff)
		isHangul := unicode.Is(unicode.Hangul, r)
		isCyrillic := unicode.Is(unicode.Cyrillic, r)
		isArabic := unicode.Is(unicode.Arabic, r)
		isThai := unicode.Is(unicode.Thai, r)
		isHebrew := unicode.Is(unicode.Hebrew, r)
		if firstLetter == 0 && (isLatin || isHan || isKana || isHangul || isCyrillic || isArabic || isThai || isHebrew) {
			firstLetter = r
		}
		switch {
		case isHan:
			hanCount++
		case isKana:
			kanaCount++
		case isHangul:
			hangulCount++
		case isCyrillic:
			cyrillicCount++
		case isArabic:
			arabicCount++
		case isThai:
			thaiCount++
		case isHebrew:
			hebrewCount++
		case isLatin:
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
		if kanaCount > 0 {
			return true
		}
		if hanCount >= 2 {
			if latinCount == 0 {
				return false
			}
			// If the phrase begins with a Latin letter and contains English glue words ("to", "and", ...)
			// with sparse Han (e.g. "Deploy to 九仔", "Install to 九仔 and restart mgy"), translate it.
			startsLatin := (firstLetter >= 'a' && firstLetter <= 'z') || (firstLetter >= 'A' && firstLetter <= 'Z')
			if startsLatin && hasCommonEnglishGlueWord(t) && hanCount*3 < (hanCount+latinCount) {
				return true
			}
			// If it starts with Han or has meaningful Han ratio (e.g. "更新 iOS 与 Android 布局"), skip.
			if unicode.Is(unicode.Han, firstLetter) || hanCount*5 >= (hanCount+latinCount) {
				return false
			}
		}
		return latinCount >= 3 || hangulCount > 0 || cyrillicCount > 0 || arabicCount > 0 || thaiCount > 0
	case "ja":
		if kanaCount >= 1 {
			startsLatin := (firstLetter >= 'a' && firstLetter <= 'z') || (firstLetter >= 'A' && firstLetter <= 'Z')
			if startsLatin && hasCommonEnglishGlueWord(t) && (kanaCount+hanCount)*3 < (kanaCount+hanCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || hangulCount > 0 || cyrillicCount > 0
	case "ko":
		if hangulCount >= 2 {
			startsLatin := (firstLetter >= 'a' && firstLetter <= 'z') || (firstLetter >= 'A' && firstLetter <= 'Z')
			if startsLatin && hasCommonEnglishGlueWord(t) && hangulCount*3 < (hangulCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0
	case "ru", "uk", "bg", "sr":
		if cyrillicCount >= 2 {
			startsLatin := (firstLetter >= 'a' && firstLetter <= 'z') || (firstLetter >= 'A' && firstLetter <= 'Z')
			if startsLatin && hasCommonEnglishGlueWord(t) && cyrillicCount*3 < (cyrillicCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || arabicCount > 0 || thaiCount > 0 || hebrewCount > 0
	case "ar", "fa":
		if arabicCount >= 2 {
			startsLatin := (firstLetter >= 'a' && firstLetter <= 'z') || (firstLetter >= 'A' && firstLetter <= 'Z')
			if startsLatin && hasCommonEnglishGlueWord(t) && arabicCount*3 < (arabicCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || cyrillicCount > 0 || thaiCount > 0 || hebrewCount > 0
	case "th":
		if thaiCount >= 2 {
			startsLatin := (firstLetter >= 'a' && firstLetter <= 'z') || (firstLetter >= 'A' && firstLetter <= 'Z')
			if startsLatin && hasCommonEnglishGlueWord(t) && thaiCount*3 < (thaiCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || cyrillicCount > 0 || arabicCount > 0 || hebrewCount > 0
	case "he", "iw":
		if hebrewCount >= 2 {
			startsLatin := (firstLetter >= 'a' && firstLetter <= 'z') || (firstLetter >= 'A' && firstLetter <= 'Z')
			if startsLatin && hasCommonEnglishGlueWord(t) && hebrewCount*3 < (hebrewCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || cyrillicCount > 0 || arabicCount > 0 || thaiCount > 0
	default:
		// Latin-script non-English languages (pt, es, fr, de, it, nl, vi, id, ms, pl, tr, ...):
		// cache guarantees each unique phrase is evaluated once.
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || cyrillicCount > 0 || arabicCount > 0 || thaiCount > 0 || hebrewCount > 0
	}
}

func buildStepPlanBatchTranslatePrompt(items []string, targetLang, targetLangName string) string {
	type promptItem struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	arr := make([]promptItem, len(items))
	for i, text := range items {
		arr[i] = promptItem{
			ID:   strconv.Itoa(i + 1),
			Text: redactSensitiveForAI(text),
		}
	}
	rawJSON, _ := json.Marshal(arr)
	return fmt.Sprintf(`You are a precise UI translator. Translate EVERY short task checklist item in the Input JSON into concise, natural %s (%s) imperative phrasing for a mobile progress card.
Rules:
- You MUST translate all non-%s words into %s. Do NOT leave English items untranslated.
- Keep only specific proper nouns, code identifiers, filenames, model names, device/host names, acronyms, and technical terms as-is (e.g. iOS, Android, Web, HUD, API, RPC, Git, Xcode, Docker, mgy).
- Only return an item unchanged if it is ALREADY written in %s.
- Keep each item concise and clean (no numbering, no bullet prefix, no quotes, no trailing period).
- Return ONLY a valid JSON object mapping each id string to its translated text. No markdown code fences, no commentary.

Input JSON:
%s`, targetLangName, targetLang, targetLangName, targetLangName, targetLangName, string(rawJSON))
}

func buildFocusTranslatePrompt(focus, targetLang, targetLangName string) string {
	return fmt.Sprintf(`You are a precise UI translator. Translate this short live progress status phrase into concise, natural %s (%s) for a mobile status bar and Dynamic Island.
Rules:
- You MUST translate all non-%s words into %s. Do NOT leave English phrases untranslated.
- Keep only specific proper nouns, code identifiers, filenames, model names, device/host names, acronyms, and technical terms as-is (e.g. iOS, Android, Web, HUD, API, RPC, Git, Xcode, mgy).
- Only return the phrase unchanged if it is ALREADY written in %s.
- Output ONLY the translated status phrase with no quotes, no markdown, no trailing period, and no commentary.

Status: %s`, targetLangName, targetLang, targetLangName, targetLangName, targetLangName, redactSensitiveForAI(focus))
}

func cleanLiveTranslatedOutput(raw string, maxRunes int) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.Trim(s, "\"'`「」『』«»“”")
	s = strings.TrimRight(s, "。.")
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > maxRunes {
		return ""
	}
	return s
}

func (p *Proxy) lookupLiveTextTranslation(kind, targetLang, original string) (string, bool) {
	lt := &p.liveTextTranslator
	lt.ensureLoaded(liveTextCacheFilePath())
	return lt.lookupLoaded(kind, targetLang, original)
}

func (lt *liveTextTranslatorState) lookupLoaded(kind, targetLang, original string) (string, bool) {
	key := makeLiveTextCacheKey(kind, targetLang, original)
	lt.mu.RLock()
	entry, ok := lt.cache[key]
	lt.mu.RUnlock()
	if !ok || strings.TrimSpace(entry.Translated) == "" {
		return "", false
	}
	return entry.Translated, true
}

func cloneStepPlanWithTranslations(plan *StepPlanItem, lookup func(orig string) (string, bool), record func(orig, tr string)) (*StepPlanItem, bool) {
	if plan == nil || len(plan.Items) == 0 {
		return plan, false
	}
	changed := false
	var itemsCopy []StepPlanItemEntry
	for i, it := range plan.Items {
		if tr, ok := lookup(it.Title); ok && tr != "" {
			if record != nil {
				record(it.Title, tr)
			}
			if tr != it.Title {
				if !changed {
					itemsCopy = make([]StepPlanItemEntry, len(plan.Items))
					copy(itemsCopy, plan.Items)
					changed = true
				}
				itemsCopy[i].Title = tr
				// Preserve itemsCopy[i].Key untouched so SwiftUI/Compose/Web keep stable row identity.
			}
		}
	}
	if !changed {
		return plan, false
	}
	planCopy := *plan
	planCopy.Items = itemsCopy
	return &planCopy, true
}

// ApplyLiveTextTranslations overlays cached StepPlan (update_steps) and Focus (update_focus)
// translations onto a copy-on-write view of details (never mutating shared trajectory cache slices)
// and optionally schedules asynchronous GetModelResponse translations for uncached recent items.
// Returns a map of original -> translated texts applied (used by Web clients rendering raw Steps).
func (p *Proxy) ApplyLiveTextTranslations(cascadeID string, details *TrajectoryDetails, fallbackLang string, allowSchedule bool) map[string]string {
	if p == nil || details == nil {
		return nil
	}
	prefs := p.AIAssistPrefs()
	if !prefs.StepPlanTranslateEnabled && !prefs.FocusTranslateEnabled && !prefs.TitleTranslateEnabled {
		return nil
	}
	if !p.IsTranslationAvailable() {
		return nil
	}
	targetLang, targetLangName, ok := resolveLiveTranslateTargetLang(prefs, fallbackLang)
	if !ok {
		return nil
	}
	lt := &p.liveTextTranslator
	lt.ensureLoaded(liveTextCacheFilePath())
	normTargetLang := strings.ToLower(strings.TrimSpace(targetLang))
	lookupCached := func(kind, original string) (string, bool) {
		key := kind + "|" + normTargetLang + "|" + normalizeLiveTextKey(original)
		lt.mu.RLock()
		entry, hit := lt.cache[key]
		lt.mu.RUnlock()
		if !hit || strings.TrimSpace(entry.Translated) == "" {
			return "", false
		}
		return entry.Translated, true
	}

	applied := make(map[string]string)
	recordApplied := func(orig, tr string) {
		orig = strings.TrimSpace(orig)
		tr = strings.TrimSpace(tr)
		if orig != "" && tr != "" && tr != orig {
			applied[orig] = tr
		}
	}

	// 0. Collect uncached pre-translation originals BEFORE mutating `details` in place.
	// Without this, Latin-script target languages (es/de/fr/pt/tr/vi/id) would re-read the
	// already-translated fields in Step 3, miss the cache (which is keyed by original text),
	// and trigger an infinite double-translation loop on every poll.
	var missingSteps []string
	var missingFocus []string
	if allowSchedule {
		if prefs.StepPlanTranslateEnabled || prefs.FocusTranslateEnabled || prefs.TitleTranslateEnabled {
			seenStep := make(map[string]bool)
			addAuxStepPhrase := func(raw string) {
				orig := strings.TrimSpace(raw)
				if orig == "" || len(missingSteps) >= liveTextMaxStepBatchItems {
					return
				}
				norm := normalizeLiveTextKey(orig)
				if seenStep[norm] {
					return
				}
				seenStep[norm] = true
				if !liveTextNeedsTranslation(orig, targetLang) {
					return
				}
				if _, cached := lookupCached(liveTextKindStep, orig); cached {
					return
				}
				missingSteps = append(missingSteps, orig)
			}
			// Prioritize active blocking work names (RunningTasks & Subagents shown in the queue subtitle)
			// ahead of historical StepPlan items so they are never starved out of the batch cap.
			if prefs.StepPlanTranslateEnabled || prefs.FocusTranslateEnabled {
				for _, rt := range details.RunningTasks {
					addAuxStepPhrase(rt.ToolSummary)
				}
				for _, sa := range details.Subagents {
					addAuxStepPhrase(sa.Role)
				}
				addAuxStepPhrase(details.SubagentRole)
				for _, sq := range details.SideQuestions {
					addAuxStepPhrase(sq.Title)
				}
			}
			if prefs.TitleTranslateEnabled {
				if dt := strings.TrimSpace(details.Title); dt != "" && titleNeedsTranslation(dt, targetLang) {
					addAuxStepPhrase(dt)
				}
				if details.BranchOrigin != nil {
					if pt := strings.TrimSpace(details.BranchOrigin.ParentTitle); pt != "" && titleNeedsTranslation(pt, targetLang) {
						addAuxStepPhrase(pt)
					}
				}
				for _, sq := range details.SideQuestions {
					if st := strings.TrimSpace(sq.Title); st != "" && titleNeedsTranslation(st, targetLang) {
						addAuxStepPhrase(st)
					}
				}
			}
			if prefs.StepPlanTranslateEnabled {
				collectPlan := func(plan *StepPlanItem) {
					if plan == nil {
						return
					}
					for _, it := range plan.Items {
						addAuxStepPhrase(it.Title)
					}
				}
				collectPlan(details.ActivePlan)
				var origPlanIndices []int
				for i := range details.AllMessages {
					if details.AllMessages[i].StepPlan != nil {
						origPlanIndices = append(origPlanIndices, i)
					}
				}
				startIdx := len(origPlanIndices) - liveTextRecentPlansToSchedule
				if startIdx < 0 {
					startIdx = 0
				}
				for _, msgIdx := range origPlanIndices[startIdx:] {
					collectPlan(details.AllMessages[msgIdx].StepPlan)
				}
				for i := len(details.AllMessages) - 1; i >= 0 && len(missingSteps) < liveTextMaxStepBatchItems; i-- {
					if details.AllMessages[i].Subagent != nil {
						addAuxStepPhrase(details.AllMessages[i].Subagent.Role)
					}
				}
			}
		}

		if prefs.FocusTranslateEnabled {
			seenFocus := make(map[string]bool)
			addFocus := func(raw string) {
				orig := strings.TrimSpace(raw)
				if orig == "" {
					return
				}
				norm := normalizeLiveTextKey(orig)
				if seenFocus[norm] {
					return
				}
				seenFocus[norm] = true
				if !liveTextNeedsTranslation(orig, targetLang) {
					return
				}
				if _, cached := lookupCached(liveTextKindFocus, orig); cached {
					return
				}
				missingFocus = append(missingFocus, orig)
			}
			addFocus(details.ActiveFocus)
			// Only fall back to historical tools FocusText when the cascade is actively running
			// and has no ActiveFocus; never spend LLM calls translating stale focus lines when
			// simply opening an idle historical conversation.
			if strings.TrimSpace(details.ActiveFocus) == "" && details.Status == "CASCADE_RUN_STATUS_RUNNING" {
				origLastToolsFocus := ""
				for i := range details.AllMessages {
					if ft := strings.TrimSpace(details.AllMessages[i].FocusText); ft != "" {
						origLastToolsFocus = ft
					}
				}
				addFocus(origLastToolsFocus)
			}
		}
	}

	if prefs.TitleTranslateEnabled {
		if dt := strings.TrimSpace(details.Title); dt != "" {
			if tr, hit := lookupCached(liveTextKindStep, dt); hit && tr != "" {
				recordApplied(dt, tr)
				details.Title = tr
			}
		}
		if details.BranchOrigin != nil {
			if pt := strings.TrimSpace(details.BranchOrigin.ParentTitle); pt != "" {
				if tr, hit := lookupCached(liveTextKindStep, pt); hit && tr != "" {
					recordApplied(pt, tr)
					if tr != pt {
						originCopy := *details.BranchOrigin
						originCopy.ParentTitle = tr
						details.BranchOrigin = &originCopy
					}
				}
			}
		}
	}

	// Copy-on-write AllMessages slice so shared ParseTrajectoryDetailsCached buffers are never mutated.
	var msgsCopy []CascadeMessageItem
	ensureMsgsCopy := func() []CascadeMessageItem {
		if msgsCopy == nil {
			msgsCopy = make([]CascadeMessageItem, len(details.AllMessages))
			copy(msgsCopy, details.AllMessages)
		}
		return msgsCopy
	}

	// 1. Apply cached StepPlan translations.
	if prefs.StepPlanTranslateEnabled {
		stepLookup := func(orig string) (string, bool) {
			return lookupCached(liveTextKindStep, orig)
		}
		for i := range details.AllMessages {
			if details.AllMessages[i].StepPlan == nil {
				continue
			}
			if updatedPlan, changed := cloneStepPlanWithTranslations(details.AllMessages[i].StepPlan, stepLookup, recordApplied); changed {
				mc := ensureMsgsCopy()
				mc[i].StepPlan = updatedPlan
			}
		}
		if details.ActivePlan != nil {
			if updatedPlan, changed := cloneStepPlanWithTranslations(details.ActivePlan, stepLookup, recordApplied); changed {
				details.ActivePlan = updatedPlan
			}
		}
	}

	// 2. Apply cached Focus translations.
	if prefs.FocusTranslateEnabled {
		for i := range details.AllMessages {
			ft := strings.TrimSpace(details.AllMessages[i].FocusText)
			if ft == "" {
				continue
			}
			if tr, ok := lookupCached(liveTextKindFocus, ft); ok && tr != "" {
				recordApplied(ft, tr)
				if tr != ft {
					mc := ensureMsgsCopy()
					mc[i].FocusText = tr
				}
			}
		}
		if af := strings.TrimSpace(details.ActiveFocus); af != "" {
			if tr, ok := lookupCached(liveTextKindFocus, af); ok && tr != "" {
				recordApplied(af, tr)
				if tr != af {
					details.ActiveFocus = tr
				}
			}
		}
	}

	// Also apply cached translations to RunningTasks ToolSummary, Subagent Role, and SideQuestion Title
	// whenever either StepPlan or Focus translation is enabled (fixing mismatch where scheduling ran under
	// StepPlanTranslateEnabled while lookup previously required FocusTranslateEnabled).
	if prefs.StepPlanTranslateEnabled || prefs.FocusTranslateEnabled {
		if len(details.RunningTasks) > 0 {
			var rtCopy []RunningTaskItem
			for i, rt := range details.RunningTasks {
				ts := strings.TrimSpace(rt.ToolSummary)
				if ts == "" {
					continue
				}
				if tr, ok := p.lookupLiveTextTranslation(liveTextKindStep, targetLang, ts); ok && tr != "" {
					recordApplied(ts, tr)
					if tr != ts {
						if rtCopy == nil {
							rtCopy = make([]RunningTaskItem, len(details.RunningTasks))
							copy(rtCopy, details.RunningTasks)
						}
						rtCopy[i].ToolSummary = tr
					}
				}
			}
			if rtCopy != nil {
				details.RunningTasks = rtCopy
			}
		}

		if len(details.Subagents) > 0 {
			var saCopy []SubagentItem
			for i, sa := range details.Subagents {
				rl := strings.TrimSpace(sa.Role)
				if rl == "" {
					continue
				}
				if tr, ok := p.lookupLiveTextTranslation(liveTextKindStep, targetLang, rl); ok && tr != "" {
					recordApplied(rl, tr)
					if tr != rl {
						if saCopy == nil {
							saCopy = make([]SubagentItem, len(details.Subagents))
							copy(saCopy, details.Subagents)
						}
						saCopy[i].Role = tr
					}
				}
			}
			if saCopy != nil {
				details.Subagents = saCopy
			}
		}

		for i := range details.AllMessages {
			sa := details.AllMessages[i].Subagent
			if sa == nil {
				continue
			}
			rl := strings.TrimSpace(sa.Role)
			if rl == "" {
				continue
			}
			if tr, ok := p.lookupLiveTextTranslation(liveTextKindStep, targetLang, rl); ok && tr != "" {
				recordApplied(rl, tr)
				if tr != rl {
					mc := ensureMsgsCopy()
					saClone := *mc[i].Subagent
					saClone.Role = tr
					mc[i].Subagent = &saClone
				}
			}
		}

		if sr := strings.TrimSpace(details.SubagentRole); sr != "" {
			if tr, ok := p.lookupLiveTextTranslation(liveTextKindStep, targetLang, sr); ok && tr != "" && tr != sr {
				recordApplied(sr, tr)
				details.SubagentRole = tr
			}
		}
	}

	if (prefs.TitleTranslateEnabled || prefs.StepPlanTranslateEnabled || prefs.FocusTranslateEnabled) && len(details.SideQuestions) > 0 {
		var sqCopy []SideQuestionCardItem
		for i, sq := range details.SideQuestions {
			st := strings.TrimSpace(sq.Title)
			if st == "" {
				continue
			}
			if tr, ok := p.lookupLiveTextTranslation(liveTextKindStep, targetLang, st); ok && tr != "" {
				recordApplied(st, tr)
				if tr != st {
					if sqCopy == nil {
						sqCopy = make([]SideQuestionCardItem, len(details.SideQuestions))
						copy(sqCopy, details.SideQuestions)
					}
					sqCopy[i].Title = tr
				}
			}
		}
		if sqCopy != nil {
			details.SideQuestions = sqCopy
		}
	}

	if msgsCopy != nil {
		details.AllMessages = msgsCopy
	}

	// 3. Schedule asynchronous translations strictly from pre-mutation uncached originals.
	if allowSchedule {
		if len(missingSteps) > 0 {
			p.scheduleStepPlanTranslationBatch(cascadeID, missingSteps, targetLang, targetLangName)
		}
		for _, f := range missingFocus {
			p.scheduleFocusTranslationDebounced(cascadeID, f, targetLang, targetLangName)
		}
	}

	if len(applied) == 0 {
		return nil
	}
	return applied
}

// scheduleStepPlanTranslationBatch starts a single-flight batched GetModelResponse call for uncached step items
// and returns wait channels for all keys (both newly started and already in-flight).
func (p *Proxy) scheduleStepPlanTranslationBatch(cascadeID string, items []string, targetLang, targetLangName string) []chan struct{} {
	if len(items) == 0 {
		return nil
	}
	now := time.Now()
	lt := &p.liveTextTranslator
	lt.mu.Lock()
	if lt.closed {
		lt.mu.Unlock()
		return nil
	}
	lt.ensureLoadedLocked()

	var toTranslate []string
	var toKeys []string
	var waitChs []chan struct{}
	batchDone := make(chan struct{})

	for _, orig := range items {
		key := makeLiveTextCacheKey(liveTextKindStep, targetLang, orig)
		if _, cached := lt.cache[key]; cached {
			continue
		}
		if retryAt, backedOff := lt.failBackoff[key]; backedOff && now.Before(retryAt) {
			continue
		}
		if ch, busy := lt.inFlight[key]; busy {
			waitChs = append(waitChs, ch)
			continue
		}
		lt.inFlight[key] = batchDone
		toTranslate = append(toTranslate, orig)
		toKeys = append(toKeys, key)
	}
	if len(toTranslate) == 0 {
		lt.mu.Unlock()
		return waitChs
	}
	baseCtx := lt.baseContextLocked()
	lt.wg.Add(1)
	lt.mu.Unlock()

	waitChs = append(waitChs, batchDone)

	snap := p.translationSnapshot()
	safeGo("liveText.stepPlanBatch", func() {
		defer func() {
			lt.mu.Lock()
			for _, k := range toKeys {
				if lt.inFlight[k] == batchDone {
					delete(lt.inFlight, k)
				}
			}
			lt.mu.Unlock()
			close(batchDone)
			lt.wg.Done()
		}()

		startedAt := time.Now()
		accepted := make(map[int]string, len(toTranslate))
		extractBatch := func(resp string, indices []int) {
			parsed, parseErr := parseBatchTitleJSON(resp)
			if parseErr != nil {
				if len(indices) == 1 {
					idx := indices[0]
					if cleaned := cleanLiveTranslatedOutput(resp, liveTextMaxStepOutputRunes); isTranslationAcceptable(toTranslate[idx], cleaned, targetLang) {
						accepted[idx] = cleaned
					}
				}
				return
			}
			for pos, idx := range indices {
				val, ok := parsed[strconv.Itoa(pos+1)]
				if !ok {
					continue
				}
				if cleaned := cleanLiveTranslatedOutput(val, liveTextMaxStepOutputRunes); isTranslationAcceptable(toTranslate[idx], cleaned, targetLang) {
					accepted[idx] = cleaned
				}
			}
		}

		const maxLiveChunk = 12
		var usedModel AIAssistModelInfo
		var totalUsage AIAssistTokenUsage
		llmCalls := 0
		var lastCallErr error
		rateLimited := false
		useMachine := snap.UsesMachineRoute(targetLang)
		for start := 0; start < len(toTranslate); start += maxLiveChunk {
			if baseCtx.Err() != nil || !snap.current(p) {
				return
			}
			end := start + maxLiveChunk
			if end > len(toTranslate) {
				end = len(toTranslate)
			}
			chunkItems := toTranslate[start:end]
			chunkIdx := make([]int, len(chunkItems))
			for j := range chunkItems {
				chunkIdx[j] = start + j
			}
			ctx, cancel := context.WithTimeout(baseCtx, liveTextBatchTimeout)
			if useMachine {
				rows, err := p.translateMachine(ctx, snap.machineRouteSnapshot(targetLang), targetLang, chunkItems)
				cancel()
				for idx, row := range rows {
					row = finalizeMachineOutput(row, liveTextMaxStepOutputRunes, !strings.Contains(chunkItems[idx], "\n"))
					if isTranslationAcceptable(chunkItems[idx], row, targetLang) {
						accepted[start+idx] = row
					}
				}
				if err != nil {
					lastCallErr = err
					break
				}
				continue
			}
			prompt := buildStepPlanBatchTranslatePrompt(chunkItems, targetLang, targetLangName)
			rawResp, mdlSpec, err := p.CallTranslationModelResponse(ctx, prompt, nil)
			cancel()
			llmCalls++
			totalUsage.Add(mdlSpec.Usage)
			if mdlSpec.ID != "" {
				usedModel = mdlSpec
			}
			if err != nil {
				lastCallErr = err
				if errors.Is(err, ErrAIAssistRateLimited) {
					rateLimited = true
					break
				}
				continue
			}
			extractBatch(rawResp, chunkIdx)
		}

		if baseCtx.Err() != nil {
			return
		}
		if len(accepted) == 0 && lastCallErr != nil {
			slog.Debug("[LiveTextTranslate] step batch failed", "cascade_id", shortCascadeID(cascadeID), "count", len(toTranslate), "err", lastCallErr)
			engMode, prov, mdl := snap.logMeta(usedModel)
			var errSamples []TranslationLogSample
			for i := 0; i < len(toTranslate) && i < translationLogMaxSamples; i++ {
				errSamples = append(errSamples, TranslationLogSample{Source: toTranslate[i]})
			}
			p.recordTranslationLog(TranslationLogEntry{
				Client:           "gateway",
				Module:           "gateway.step_plan_live",
				Category:         "step_plan",
				Kind:             liveTextKindStep,
				CascadeID:        cascadeID,
				TargetLang:       targetLang,
				EngineMode:       engMode,
				Provider:         prov,
				Model:            mdl,
				Status:           "error",
				Requested:        len(toTranslate),
				DurationMs:       time.Since(startedAt).Milliseconds(),
				LLMCalls:         llmCalls,
				PromptTokens:     totalUsage.PromptTokens,
				CompletionTokens: totalUsage.CompletionTokens,
				ReasoningTokens:  totalUsage.ReasoningTokens,
				CachedTokens:     totalUsage.CachedTokens,
				Error:            lastCallErr.Error(),
				Samples:          errSamples,
			})
			lt.mu.Lock()
			if snap.current(p) {
				backoffDur := liveTextFailBackoff
				if rateLimited {
					backoffDur = time.Minute
				}
				backoffUntil := time.Now().Add(backoffDur)
				for _, k := range toKeys {
					lt.setFailBackoffLocked(k, backoffUntil)
				}
			}
			lt.mu.Unlock()
			return
		}

		var missingIdx []int
		for i := range toTranslate {
			if _, ok := accepted[i]; !ok {
				missingIdx = append(missingIdx, i)
			}
		}
		if !useMachine && baseCtx.Err() == nil && snap.current(p) && !rateLimited && len(missingIdx) > 0 && len(missingIdx) <= maxLiveChunk {
			fbCtx, fbCancel := context.WithTimeout(baseCtx, liveTextBatchTimeout)
			fbModel := p.ResolveTranslationFallbackModel(fbCtx, usedModel.Enum)
			if fbModel != nil {
				subItems := make([]string, len(missingIdx))
				for j, idx := range missingIdx {
					subItems[j] = toTranslate[idx]
				}
				fbResp, fbUsed, fbErr := p.CallTranslationModelResponse(fbCtx, buildStepPlanBatchTranslatePrompt(subItems, targetLang, targetLangName), fbModel)
				llmCalls++
				totalUsage.Add(fbUsed.Usage)
				if fbErr == nil {
					extractBatch(fbResp, missingIdx)
				}
			}
			fbCancel()
		}

		if baseCtx.Err() != nil {
			return
		}
		updated := false
		translatedCount := 0
		var samples []TranslationLogSample
		shouldNotifySummaryEvent := false
		lt.mu.Lock()
		if lt.closed || !snap.current(p) {
			lt.mu.Unlock()
			return
		}
		backoffUntil := time.Now().Add(liveTextFailBackoff)
		for i, k := range toKeys {
			if cleaned, ok := accepted[i]; ok && cleaned != "" {
				lt.putLocked(k, cleaned)
				updated = true
				translatedCount++
				if len(samples) < translationLogMaxSamples {
					samples = append(samples, TranslationLogSample{Source: toTranslate[i], Translated: cleaned})
				}
			} else {
				lt.setFailBackoffLocked(k, backoffUntil)
				if len(samples) < translationLogMaxSamples {
					samples = append(samples, TranslationLogSample{Source: toTranslate[i]})
				}
			}
		}
		if updated {
			lt.bumpCascadeVersionLocked(cascadeID)
			if cascadeID == "" {
				nowNotify := time.Now()
				if lt.lastSummaryEventNotify.IsZero() || nowNotify.Sub(lt.lastSummaryEventNotify) >= liveTextSummaryEventMinInterval {
					lt.lastSummaryEventNotify = nowNotify
					shouldNotifySummaryEvent = true
				}
			}
		}
		lt.mu.Unlock()

		engMode, prov, mdl := snap.logMeta(usedModel)
		st := "ok"
		errStr := ""
		if translatedCount == 0 {
			st = "error"
			errStr = "model returned 0 accepted step translations"
		}
		p.recordTranslationLog(TranslationLogEntry{
			Client:           "gateway",
			Module:           "gateway.step_plan_live",
			Category:         "step_plan",
			Kind:             liveTextKindStep,
			CascadeID:        cascadeID,
			TargetLang:       targetLang,
			EngineMode:       engMode,
			Provider:         prov,
			Model:            mdl,
			Status:           st,
			Requested:        len(toTranslate),
			Translated:       translatedCount,
			DurationMs:       time.Since(startedAt).Milliseconds(),
			LLMCalls:         llmCalls,
			PromptTokens:     totalUsage.PromptTokens,
			CompletionTokens: totalUsage.CompletionTokens,
			ReasoningTokens:  totalUsage.ReasoningTokens,
			CachedTokens:     totalUsage.CachedTokens,
			Error:            errStr,
			Samples:          samples,
		})

		if updated {
			if cascadeID != "" {
				p.notifyStreamTouch(cascadeID)
				p.events.requestCheck()
			} else if shouldNotifySummaryEvent {
				p.events.observe(uint64(time.Now().UnixNano()))
				p.events.requestCheck()
			}
		}
	})

	return waitChs
}

// resolveLiveSummaryTitleTargetLang resolves the effective live summary title translation target
// for a list request. Explicit English callers ALWAYS suppress live summary title translation even
// when another device enabled a non-English translation target on the shared gateway.
func (p *Proxy) resolveLiveSummaryTitleTargetLang(fallbackLang string) (string, string, bool) {
	if p == nil {
		return "", "", false
	}
	prefs := p.AIAssistPrefs()
	if !prefs.TitleTranslateEnabled || !p.IsTranslationAvailable() {
		return "", "", false
	}
	return resolveLiveTranslateTargetLang(prefs, fallbackLang)
}

// ApplyLiveSummaryTitleTranslations overlays read-only cached translations onto non-archived English
// conversation summaries (including /btw side-questions and auto-truncated titles) without mutating
// historical upstream .pbtxt files, and schedules uncached titles via liveTextTranslator.
func (p *Proxy) ApplyLiveSummaryTitleTranslations(summaries map[string]map[string]interface{}) {
	p.ApplyLiveSummaryTitleTranslationsForLang(summaries, "")
}

// ApplyLiveSummaryTitleTranslationsForLang behaves like ApplyLiveSummaryTitleTranslations while
// honoring the requesting client's locale hint (explicit English clients always stay untranslated).
// Overlay of already-cached titles is 0-cost; scheduling NEW LLM calls strictly obeys
// TitleTranslateEnabledAt & baselineIDs (never sweeping pre-existing historical titles) and never
// double-translates regular conversations already handled by gateway.title_auto.
func (p *Proxy) ApplyLiveSummaryTitleTranslationsForLang(summaries map[string]map[string]interface{}, fallbackLang string) {
	if p == nil || len(summaries) == 0 {
		return
	}
	targetLang, targetLangName, ok := p.resolveLiveSummaryTitleTargetLang(fallbackLang)
	if !ok {
		return
	}

	prefs := p.AIAssistPrefs()
	enabledAt, hasEnabledAt := parseSummaryTimestamp(prefs.TitleTranslateEnabledAt)
	gwTitleLang, _ := normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)

	ts := &p.titleTranslator
	ts.mu.Lock()
	ts.ensureInitLocked()
	// baselineIDs is an immutable map snapshot replaced only on re-enable, so reading
	// the map reference after releasing ts.mu avoids holding ts.mu across 500+ items and nested locks.
	baselineIDs := ts.baselineIDs
	ts.mu.Unlock()

	lt := &p.liveTextTranslator
	lt.ensureLoaded(liveTextCacheFilePath())
	var missing []string
	seen := make(map[string]bool)
	isCLIUpstream := p.isCLIUpstreamForVisibility()

	for id, s := range summaries {
		if s == nil || isSummaryArchived(s) {
			continue
		}
		var ann map[string]interface{}
		var annTitle string
		if a, ok := s["annotations"].(map[string]interface{}); ok && a != nil {
			ann = a
			if t, ok := a["title"].(string); ok {
				annTitle = strings.TrimSpace(t)
			}
			// 0-cost read-only overlay onto parent annotations.sideQuestionTitles when translations are cached.
			if rawSQTitles, ok := a["sideQuestionTitles"].(map[string]interface{}); ok && len(rawSQTitles) > 0 {
				var patchedSQ map[string]interface{}
				for sid, rawTitle := range rawSQTitles {
					st, _ := rawTitle.(string)
					st = strings.TrimSpace(st)
					if st == "" || !titleNeedsTranslation(st, targetLang) {
						continue
					}
					if tr, hit := lt.lookupLoaded(liveTextKindStep, targetLang, st); hit && tr != "" && tr != st {
						if patchedSQ == nil {
							patchedSQ = make(map[string]interface{}, len(rawSQTitles))
							for k, v := range rawSQTitles {
								patchedSQ[k] = v
							}
						}
						patchedSQ[sid] = tr
					}
				}
				if patchedSQ != nil {
					annCopy := make(map[string]interface{}, len(a))
					for k, v := range a {
						annCopy[k] = v
					}
					annCopy["sideQuestionTitles"] = patchedSQ
					s["annotations"] = annCopy
					ann = annCopy
				}
			}
		}
		summaryTitle, _ := s["summary"].(string)
		summaryTitle = strings.TrimSpace(summaryTitle)

		isSideQ, _ := s["isSideQuestion"].(bool)
		isTruncated := isAutoTruncatedSummaryTitle(annTitle, summaryTitle)

		// Respect explicit custom renames on regular conversations.
		if !isSideQ && annTitle != "" && summaryTitle != "" && annTitle != summaryTitle && !isTruncated {
			continue
		}

		effective := annTitle
		if effective == "" || isTruncated {
			effective = summaryTitle
		}
		if effective == "" || !titleNeedsTranslation(effective, targetLang) {
			continue
		}

		// 1. Always overlay already-cached translations with 0 LLM cost.
		if tr, hit := lt.lookupLoaded(liveTextKindStep, targetLang, effective); hit && tr != "" {
			if ann == nil {
				ann = make(map[string]interface{})
			}
			ann["title"] = tr
			s["annotations"] = ann
			s["summary"] = tr
			continue
		}

		// 2. Schedule new LLM calls ONLY for post-enablement conversations that are NOT already
		// owned by gateway.title_auto (i.e. /btw side-questions or secondary multi-device locales).
		if !hasEnabledAt || len(missing) >= liveTextMaxTitleOverlayBatch {
			continue
		}
		if baselineIDs[id] || isSubagentTrajectoryMap(s, id) || isHiddenTrajectoryMapForMode(s, id, isCLIUpstream) {
			continue
		}
		createdAt, hasCreated := parseSummaryTimestamp(s["createdTime"])
		modTime, hasMod := parseSummaryTimestamp(s["lastModifiedTime"])
		if hasCreated {
			if createdAt.Before(enabledAt) {
				continue
			}
		} else if hasMod {
			if modTime.Before(enabledAt) {
				continue
			}
		} else {
			continue
		}
		// Local conversations (including local /btw side-questions) in the gateway's primary target
		// language are translated once by gateway.title_auto (which writes back upstream and warms
		// liveTextTranslator); only schedule read-only live overlays here for secondary multi-device
		// locales or Remote Control mirrors that gateway.title_auto cannot write back to.
		isRC := isRemoteControlMirrorSummary(s) || p.IsRemoteControlCascade(id)
		if !isRC && strings.EqualFold(targetLang, gwTitleLang) {
			continue
		}

		norm := normalizeLiveTextKey(effective)
		if !seen[norm] {
			seen[norm] = true
			missing = append(missing, effective)
		}
	}

	if len(missing) > 0 {
		p.scheduleStepPlanTranslationBatch("", missing, targetLang, targetLangName)
	}
}

// ApplySideQuestionEntriesTranslations overlays cached translations onto /gateway/btw/list
// side-question titles (copy-on-write) and optionally schedules uncached titles when Smart Translation
// is enabled for titles, step plans, or focus status.
func (p *Proxy) ApplySideQuestionEntriesTranslations(entries []BtwSideQuestionEntry, fallbackLang string, allowSchedule bool) []BtwSideQuestionEntry {
	if p == nil || len(entries) == 0 {
		return entries
	}
	prefs := p.AIAssistPrefs()
	if !prefs.TitleTranslateEnabled && !prefs.StepPlanTranslateEnabled && !prefs.FocusTranslateEnabled {
		return entries
	}
	if !p.IsTranslationAvailable() {
		return entries
	}
	targetLang, targetLangName, ok := resolveLiveTranslateTargetLang(prefs, fallbackLang)
	if !ok {
		return entries
	}

	var copied []BtwSideQuestionEntry
	var missing []string
	seen := make(map[string]bool)
	for i, it := range entries {
		orig := strings.TrimSpace(it.Title)
		if orig == "" {
			continue
		}
		if tr, hit := p.lookupLiveTextTranslation(liveTextKindStep, targetLang, orig); hit && tr != "" {
			if tr != orig {
				if copied == nil {
					copied = make([]BtwSideQuestionEntry, len(entries))
					copy(copied, entries)
				}
				copied[i].Title = tr
			}
			continue
		}
		if !allowSchedule || len(missing) >= liveTextMaxTitleOverlayBatch {
			continue
		}
		needs := false
		if prefs.TitleTranslateEnabled && titleNeedsTranslation(orig, targetLang) {
			needs = true
		} else if (prefs.StepPlanTranslateEnabled || prefs.FocusTranslateEnabled) && liveTextNeedsTranslation(orig, targetLang) {
			needs = true
		}
		if !needs {
			continue
		}
		norm := normalizeLiveTextKey(orig)
		if !seen[norm] {
			seen[norm] = true
			missing = append(missing, orig)
		}
	}
	if len(missing) > 0 {
		p.scheduleStepPlanTranslationBatch("", missing, targetLang, targetLangName)
	}
	if copied != nil {
		return copied
	}
	return entries
}

// scheduleFocusTranslationDebounced coalesces rapid ephemeral update_focus changes per cascade
// before calling scheduleFocusTranslation, eliminating transient LLM churn during tool bursts.
func (p *Proxy) scheduleFocusTranslationDebounced(cascadeID, focus, targetLang, targetLangName string) {
	orig := strings.TrimSpace(focus)
	if orig == "" {
		return
	}
	if liveTextFocusDebounce <= 0 || strings.TrimSpace(cascadeID) == "" {
		p.scheduleFocusTranslation(cascadeID, orig, targetLang, targetLangName)
		return
	}
	key := makeLiveTextCacheKey(liveTextKindFocus, targetLang, orig)
	now := time.Now()
	lt := &p.liveTextTranslator
	lt.mu.Lock()
	if lt.closed {
		lt.mu.Unlock()
		return
	}
	lt.ensureLoadedLocked()
	if _, cached := lt.cache[key]; cached {
		lt.mu.Unlock()
		return
	}
	if retryAt, backedOff := lt.failBackoff[key]; backedOff && now.Before(retryAt) {
		lt.mu.Unlock()
		return
	}
	if _, busy := lt.inFlight[key]; busy {
		lt.mu.Unlock()
		return
	}
	if lt.focusDebounce == nil {
		lt.focusDebounce = make(map[string]focusDebounceEntry)
	}
	if prev, exists := lt.focusDebounce[cascadeID]; exists && prev.timer != nil {
		prev.timer.Stop()
	}
	lt.focusDebounceSeq++
	gen := lt.focusDebounceSeq
	cidCopy, langCopy, nameCopy := cascadeID, targetLang, targetLangName
	tmr := time.AfterFunc(liveTextFocusDebounce, func() {
		lt.mu.Lock()
		if lt.closed {
			lt.mu.Unlock()
			return
		}
		cur, ok := lt.focusDebounce[cidCopy]
		if !ok || cur.gen != gen {
			lt.mu.Unlock()
			return
		}
		pending := cur.text
		delete(lt.focusDebounce, cidCopy)
		lt.wg.Add(1)
		lt.mu.Unlock()
		defer lt.wg.Done()
		if strings.TrimSpace(pending) == "" {
			return
		}
		if !p.AIAssistPrefs().FocusTranslateEnabled || !p.IsTranslationAvailable() {
			return
		}
		p.scheduleFocusTranslation(cidCopy, pending, langCopy, nameCopy)
	})
	lt.focusDebounce[cascadeID] = focusDebounceEntry{
		timer: tmr,
		gen:   gen,
		text:  orig,
	}
	lt.mu.Unlock()
}

// scheduleFocusTranslation starts a single-flight GetModelResponse call for a single focus phrase
// and returns a channel that closes when the translation completes (or nil if already cached/backed-off).
func (p *Proxy) scheduleFocusTranslation(cascadeID, focus, targetLang, targetLangName string) chan struct{} {
	orig := strings.TrimSpace(focus)
	if orig == "" {
		return nil
	}
	key := makeLiveTextCacheKey(liveTextKindFocus, targetLang, orig)
	now := time.Now()
	lt := &p.liveTextTranslator
	lt.mu.Lock()
	if lt.closed {
		lt.mu.Unlock()
		return nil
	}
	lt.ensureLoadedLocked()
	if _, cached := lt.cache[key]; cached {
		lt.mu.Unlock()
		return nil
	}
	if retryAt, backedOff := lt.failBackoff[key]; backedOff && now.Before(retryAt) {
		lt.mu.Unlock()
		return nil
	}
	if ch, busy := lt.inFlight[key]; busy {
		lt.mu.Unlock()
		return ch
	}
	done := make(chan struct{})
	lt.inFlight[key] = done
	baseCtx := lt.baseContextLocked()
	lt.wg.Add(1)
	lt.mu.Unlock()

	snap := p.translationSnapshot()
	safeGo("liveText.focusTranslate", func() {
		defer func() {
			lt.mu.Lock()
			if lt.inFlight[key] == done {
				delete(lt.inFlight, key)
			}
			lt.mu.Unlock()
			close(done)
			lt.wg.Done()
		}()

		startedAt := time.Now()
		ctx, cancel := context.WithTimeout(baseCtx, liveTextSingleTimeout)
		defer cancel()

		var prompt, rawResp string
		var usedModel AIAssistModelInfo
		var err error
		llmCalls := 0
		if baseCtx.Err() != nil || !snap.current(p) {
			return
		}
		useMachine := snap.UsesMachineRoute(targetLang)
		if useMachine {
			var rows []string
			rows, err = p.translateMachine(ctx, snap.machineRouteSnapshot(targetLang), targetLang, []string{orig})
			rawResp = rows[0]
		} else {
			prompt = buildFocusTranslatePrompt(orig, targetLang, targetLangName)
			rawResp, usedModel, err = p.CallTranslationModelResponse(ctx, prompt, nil)
			llmCalls++
		}
		totalUsage := usedModel.Usage
		if err != nil {
			if baseCtx.Err() != nil {
				return
			}
			slog.Debug("[LiveTextTranslate] focus failed", "cascade_id", shortCascadeID(cascadeID), "err", err)
			engMode, prov, mdl := snap.logMeta(usedModel)
			p.recordTranslationLog(TranslationLogEntry{
				Client:           "gateway",
				Module:           "gateway.focus_live",
				Category:         "focus",
				Kind:             liveTextKindFocus,
				CascadeID:        cascadeID,
				TargetLang:       targetLang,
				EngineMode:       engMode,
				Provider:         prov,
				Model:            mdl,
				Status:           "error",
				Requested:        1,
				DurationMs:       time.Since(startedAt).Milliseconds(),
				LLMCalls:         llmCalls,
				PromptTokens:     totalUsage.PromptTokens,
				CompletionTokens: totalUsage.CompletionTokens,
				ReasoningTokens:  totalUsage.ReasoningTokens,
				CachedTokens:     totalUsage.CachedTokens,
				Error:            err.Error(),
				Samples:          []TranslationLogSample{{Source: orig}},
			})
			backoffDur := liveTextFailBackoff
			if errors.Is(err, ErrAIAssistRateLimited) {
				backoffDur = time.Minute
			}
			lt.mu.Lock()
			if snap.current(p) {
				lt.setFailBackoffLocked(key, time.Now().Add(backoffDur))
			}
			lt.mu.Unlock()
			return
		}
		usedFallback := false
		var cleaned string
		if useMachine {
			cleaned = finalizeMachineOutput(rawResp, liveTextMaxFocusOutputRunes, !strings.Contains(orig, "\n"))
		} else {
			cleaned = cleanLiveTranslatedOutput(rawResp, liveTextMaxFocusOutputRunes)
		}
		if !isTranslationAcceptable(orig, cleaned, targetLang) {
			cleaned = ""
		}
		if cleaned == "" && !useMachine && baseCtx.Err() == nil && snap.current(p) {
			if fbModel := p.ResolveTranslationFallbackModel(ctx, usedModel.Enum); fbModel != nil {
				fbCtx, fbCancel := context.WithTimeout(ctx, liveTextSingleTimeout)
				fbResp, fbUsed, fbErr := p.CallTranslationModelResponse(fbCtx, prompt, fbModel)
				fbCancel()
				llmCalls++
				totalUsage.Add(fbUsed.Usage)
				if fbErr == nil {
					if fbClean := cleanLiveTranslatedOutput(fbResp, liveTextMaxFocusOutputRunes); isTranslationAcceptable(orig, fbClean, targetLang) {
						cleaned = fbClean
						usedFallback = true
						usedModel = fbUsed
					}
				}
			}
		}
		if baseCtx.Err() != nil {
			return
		}
		lt.mu.Lock()
		if lt.closed || !snap.current(p) {
			lt.mu.Unlock()
			return
		}
		if cleaned != "" {
			lt.putLocked(key, cleaned)
			lt.bumpCascadeVersionLocked(cascadeID)
		} else {
			lt.setFailBackoffLocked(key, time.Now().Add(liveTextFailBackoff))
		}
		lt.mu.Unlock()

		engMode, prov, mdl := snap.logMeta(usedModel)
		st := "ok"
		trCount := 1
		errStr := ""
		if cleaned == "" {
			st = "error"
			trCount = 0
			errStr = "focus translation rejected or empty"
		} else if usedFallback {
			st = "fallback_ok"
		}
		p.recordTranslationLog(TranslationLogEntry{
			Client:           "gateway",
			Module:           "gateway.focus_live",
			Category:         "focus",
			Kind:             liveTextKindFocus,
			CascadeID:        cascadeID,
			TargetLang:       targetLang,
			EngineMode:       engMode,
			Provider:         prov,
			Model:            mdl,
			Status:           st,
			Requested:        1,
			Translated:       trCount,
			DurationMs:       time.Since(startedAt).Milliseconds(),
			LLMCalls:         llmCalls,
			PromptTokens:     totalUsage.PromptTokens,
			CompletionTokens: totalUsage.CompletionTokens,
			ReasoningTokens:  totalUsage.ReasoningTokens,
			CachedTokens:     totalUsage.CachedTokens,
			Error:            errStr,
			Samples:          []TranslationLogSample{{Source: orig, Translated: cleaned}},
		})

		if cleaned != "" && cascadeID != "" {
			p.notifyStreamTouch(cascadeID)
		}
	})

	return done
}

// EnsureLiveTextTranslatedForLiveActivity translates details.ActiveFocus and details.ActivePlan
// in-place (on the caller's snapshot copy) before an APNs Live Activity push is sent.
// Because Live Activity routine pushes are throttled (18s), this waits briefly (up to 1.5s)
// on any in-flight or newly scheduled Flash Lite call so the very first Dynamic Island / Lock Screen
// update already renders in the user's language, falling back seamlessly to original text on timeout.
func (p *Proxy) EnsureLiveTextTranslatedForLiveActivity(ctx context.Context, details *TrajectoryDetails, fallbackLang string) {
	if p == nil || details == nil {
		return
	}
	prefs := p.AIAssistPrefs()
	if !prefs.StepPlanTranslateEnabled && !prefs.FocusTranslateEnabled {
		return
	}
	if !p.IsTranslationAvailable() {
		return
	}
	targetLang, targetLangName, ok := resolveLiveTranslateTargetLang(prefs, fallbackLang)
	if !ok {
		return
	}

	var waitChs []chan struct{}
	if prefs.FocusTranslateEnabled {
		if af := strings.TrimSpace(details.ActiveFocus); af != "" && liveTextNeedsTranslation(af, targetLang) {
			if _, cached := p.lookupLiveTextTranslation(liveTextKindFocus, targetLang, af); !cached {
				if ch := p.scheduleFocusTranslation(details.CascadeID, af, targetLang, targetLangName); ch != nil {
					waitChs = append(waitChs, ch)
				}
			}
		}
	}
	if prefs.StepPlanTranslateEnabled && details.ActivePlan != nil {
		var missing []string
		seen := make(map[string]bool)
		for _, it := range details.ActivePlan.Items {
			orig := strings.TrimSpace(it.Title)
			if orig == "" || len(missing) >= liveTextMaxStepBatchItems {
				continue
			}
			norm := normalizeLiveTextKey(orig)
			if seen[norm] {
				continue
			}
			seen[norm] = true
			if !liveTextNeedsTranslation(orig, targetLang) {
				continue
			}
			if _, cached := p.lookupLiveTextTranslation(liveTextKindStep, targetLang, orig); !cached {
				missing = append(missing, orig)
			}
		}
		if len(missing) > 0 {
			waitChs = append(waitChs, p.scheduleStepPlanTranslationBatch(details.CascadeID, missing, targetLang, targetLangName)...)
		}
	}

	if len(waitChs) > 0 {
		waitCtx, cancel := context.WithTimeout(ctx, liveTextLiveActivityWaitCap)
	waitLoop:
		for _, ch := range waitChs {
			select {
			case <-ch:
			case <-waitCtx.Done():
				break waitLoop
			}
		}
		cancel()
	}

	// Overlay any newly populated cached translations onto ActiveFocus & ActivePlan.
	if prefs.FocusTranslateEnabled {
		if af := strings.TrimSpace(details.ActiveFocus); af != "" {
			if tr, ok := p.lookupLiveTextTranslation(liveTextKindFocus, targetLang, af); ok && tr != "" {
				details.ActiveFocus = tr
			}
		}
	}
	if prefs.StepPlanTranslateEnabled && details.ActivePlan != nil {
		stepLookup := func(orig string) (string, bool) {
			return p.lookupLiveTextTranslation(liveTextKindStep, targetLang, orig)
		}
		if updatedPlan, changed := cloneStepPlanWithTranslations(details.ActivePlan, stepLookup, nil); changed {
			details.ActivePlan = updatedPlan
		}
	}
}

func buildChapterTitleBatchTranslatePrompt(items []string, targetLang, targetLangName string) string {
	type promptItem struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	arr := make([]promptItem, len(items))
	for i, text := range items {
		arr[i] = promptItem{
			ID:   strconv.Itoa(i + 1),
			Text: redactSensitiveForAI(text),
		}
	}
	rawJSON, _ := json.Marshal(arr)
	return fmt.Sprintf(`You are a precise UI translator. Translate EVERY conversation outline chapter title in the Input JSON into concise, natural %s (%s) for a mobile outline navigator.
Rules:
- You MUST translate all non-%s words into %s. Do NOT leave English titles untranslated.
- Keep only specific proper nouns, code identifiers, filenames, model names, product/project names, acronyms, and technical terms as-is (e.g. Antigravity, Multigravity, iOS, Android, Web, API, RPC, Git, Xcode, Docker, mgy).
- Only return a title unchanged if it is ALREADY written in %s.
- Keep each translated title concise and clean (no numbering, no quotes, no trailing period).
- Return ONLY a valid JSON object mapping each id string to its translated title. No markdown code fences, no commentary.

Input JSON:
%s`, targetLangName, targetLang, targetLangName, targetLangName, targetLangName, string(rawJSON))
}

// TranslateChapterTitles translates AI-generated conversation outline chapter titles on demand
// when ChapterTitleTranslateEnabled is enabled and the resolved client language is non-English.
// Results are persisted in live_text_translations.json (kind="chapter") so subsequent opens
// return immediately with zero model calls. Any timeout or model error degrades seamlessly to
// the original chapter title without mutating desktop Antigravity state.
func (p *Proxy) TranslateChapterTitles(ctx context.Context, chapters []CascadeChapterTitle, fallbackLang string) []CascadeChapterTitle {
	if p == nil || len(chapters) == 0 {
		return chapters
	}
	prefs := p.AIAssistPrefs()
	if !prefs.ChapterTitleTranslateEnabled || !p.IsTranslationAvailable() {
		return chapters
	}
	targetLang, targetLangName, ok := resolveLiveTranslateTargetLang(prefs, fallbackLang)
	if !ok {
		return chapters
	}

	out := make([]CascadeChapterTitle, len(chapters))
	copy(out, chapters)

	type pendingChapterSlot struct {
		key     string
		orig    string
		indices []int
	}
	type waitChapterItem struct {
		chapIdx int
		key     string
	}

	var pending []pendingChapterSlot
	pendingByKey := make(map[string]int)
	var waitChs []chan struct{}
	var waitItems []waitChapterItem
	batchDone := make(chan struct{})

	now := time.Now()
	lt := &p.liveTextTranslator
	lt.mu.Lock()
	lt.ensureLoadedLocked()
	for i := range out {
		orig := strings.TrimSpace(out[i].Title)
		if !liveTextNeedsTranslation(orig, targetLang) {
			continue
		}
		key := makeLiveTextCacheKey(liveTextKindChapter, targetLang, orig)
		if entry, cached := lt.cache[key]; cached && strings.TrimSpace(entry.Translated) != "" {
			out[i].Title = entry.Translated
			continue
		}
		if retryAt, backedOff := lt.failBackoff[key]; backedOff && now.Before(retryAt) {
			continue
		}
		if existingPos, exists := pendingByKey[key]; exists {
			pending[existingPos].indices = append(pending[existingPos].indices, i)
			continue
		}
		if ch, busy := lt.inFlight[key]; busy {
			waitChs = append(waitChs, ch)
			waitItems = append(waitItems, waitChapterItem{chapIdx: i, key: key})
			continue
		}
		if len(pending) >= liveTextMaxChapterBatchItems {
			continue
		}
		lt.inFlight[key] = batchDone
		pendingByKey[key] = len(pending)
		pending = append(pending, pendingChapterSlot{
			key:     key,
			orig:    orig,
			indices: []int{i},
		})
	}
	lt.mu.Unlock()

	if len(pending) > 0 {
		snap := p.translationSnapshot()
		func() {
			defer func() {
				lt.mu.Lock()
				for _, slot := range pending {
					if lt.inFlight[slot.key] == batchDone {
						delete(lt.inFlight, slot.key)
					}
				}
				lt.mu.Unlock()
				close(batchDone)
			}()

			texts := make([]string, len(pending))
			for i, slot := range pending {
				texts[i] = slot.orig
			}

			startedAt := time.Now()
			primaryCtx, primaryCancel := context.WithTimeout(ctx, liveTextChapterTranslateTimeout)
			accepted := make(map[int]string, len(pending))
			var rawResp string
			var usedModel AIAssistModelInfo
			var primaryErr error
			llmCalls := 0
			useMachine := snap.UsesMachineRoute(targetLang)
			if useMachine {
				var rows []string
				rows, primaryErr = p.translateMachine(primaryCtx, snap.machineRouteSnapshot(targetLang), targetLang, texts)
				for idx, row := range rows {
					row = finalizeMachineOutput(row, liveTextMaxChapterOutputRunes, !strings.Contains(texts[idx], "\n"))
					if isTranslationAcceptable(texts[idx], row, targetLang) {
						accepted[idx] = row
					}
				}
			} else {
				rawResp, usedModel, primaryErr = p.CallTranslationModelResponse(primaryCtx, buildChapterTitleBatchTranslatePrompt(texts, targetLang, targetLangName), nil)
				llmCalls++
			}
			primaryCancel()
			totalUsage := usedModel.Usage

			// Never poison failBackoff when caller canceled/disconnected.
			if ctx.Err() != nil || errors.Is(primaryErr, context.Canceled) {
				return
			}

			extractBatch := func(resp string, indices []int) {
				parsed, parseErr := parseBatchTitleJSON(resp)
				if parseErr != nil {
					trimmedRaw := strings.TrimSpace(resp)
					if len(indices) == 1 && !strings.HasPrefix(trimmedRaw, "{") && !strings.HasPrefix(trimmedRaw, "[") {
						idx := indices[0]
						if cleaned := cleanLiveTranslatedOutput(resp, liveTextMaxChapterOutputRunes); isTranslationAcceptable(pending[idx].orig, cleaned, targetLang) {
							accepted[idx] = cleaned
						}
					}
					return
				}
				for pos, idx := range indices {
					val, ok := parsed[strconv.Itoa(pos+1)]
					if !ok {
						continue
					}
					if cleaned := cleanLiveTranslatedOutput(val, liveTextMaxChapterOutputRunes); isTranslationAcceptable(pending[idx].orig, cleaned, targetLang) {
						accepted[idx] = cleaned
					}
				}
			}

			if !useMachine {
				if primaryErr == nil {
					allIdx := make([]int, len(pending))
					for i := range pending {
						allIdx[i] = i
					}
					extractBatch(rawResp, allIdx)
				} else {
					slog.Debug("[LiveTextTranslate] chapter batch failed", "count", len(pending), "err", primaryErr)
				}
			} else if primaryErr != nil {
				slog.Debug("[LiveTextTranslate] chapter batch failed", "count", len(pending), "err", primaryErr)
			}

			if !useMachine && snap.current(p) && !errors.Is(primaryErr, ErrAIAssistRateLimited) && len(accepted) < len(pending) && ctx.Err() == nil {
				var missingIdx []int
				var missingTexts []string
				for i, slot := range pending {
					if _, ok := accepted[i]; !ok {
						missingIdx = append(missingIdx, i)
						missingTexts = append(missingTexts, slot.orig)
					}
				}
				if fbModel := p.ResolveTranslationFallbackModel(ctx, usedModel.Enum); fbModel != nil {
					fbCtx, fbCancel := context.WithTimeout(ctx, liveTextChapterFallbackTimeout)
					fbResp, fbUsed, fbErr := p.CallTranslationModelResponse(fbCtx, buildChapterTitleBatchTranslatePrompt(missingTexts, targetLang, targetLangName), fbModel)
					fbCancel()
					llmCalls++
					totalUsage.Add(fbUsed.Usage)

					if ctx.Err() != nil || errors.Is(fbErr, context.Canceled) {
						if len(accepted) > 0 {
							lt.mu.Lock()
							if snap.current(p) {
								for idx, tr := range accepted {
									slot := pending[idx]
									lt.putLocked(slot.key, tr)
									for _, chapIdx := range slot.indices {
										out[chapIdx].Title = tr
									}
								}
							}
							lt.mu.Unlock()
						}
						return
					}
					if fbErr == nil {
						extractBatch(fbResp, missingIdx)
					}
				}
			}

			translatedCount := 0
			var samples []TranslationLogSample
			lt.mu.Lock()
			if !snap.current(p) {
				lt.mu.Unlock()
				return
			}
			backoffUntil := time.Now().Add(liveTextFailBackoff)
			for i, slot := range pending {
				if cleaned, ok := accepted[i]; ok && cleaned != "" {
					lt.putLocked(slot.key, cleaned)
					translatedCount++
					if len(samples) < translationLogMaxSamples {
						samples = append(samples, TranslationLogSample{Source: slot.orig, Translated: cleaned})
					}
					for _, chapIdx := range slot.indices {
						out[chapIdx].Title = cleaned
					}
				} else {
					lt.setFailBackoffLocked(slot.key, backoffUntil)
					if len(samples) < translationLogMaxSamples {
						samples = append(samples, TranslationLogSample{Source: slot.orig})
					}
				}
			}
			lt.mu.Unlock()

			engMode, prov, mdl := snap.logMeta(usedModel)
			st := "ok"
			errStr := ""
			if translatedCount == 0 {
				st = "error"
				if primaryErr != nil {
					errStr = primaryErr.Error()
				} else {
					errStr = "chapter batch returned 0 accepted translations"
				}
			}
			p.recordTranslationLog(TranslationLogEntry{
				Client:           "gateway",
				Module:           "gateway.chapter_live",
				Category:         "chapter",
				Kind:             liveTextKindChapter,
				TargetLang:       targetLang,
				EngineMode:       engMode,
				Provider:         prov,
				Model:            mdl,
				Status:           st,
				Requested:        len(pending),
				Translated:       translatedCount,
				DurationMs:       time.Since(startedAt).Milliseconds(),
				LLMCalls:         llmCalls,
				PromptTokens:     totalUsage.PromptTokens,
				CompletionTokens: totalUsage.CompletionTokens,
				ReasoningTokens:  totalUsage.ReasoningTokens,
				CachedTokens:     totalUsage.CachedTokens,
				Error:            errStr,
				Samples:          samples,
			})
		}()
	}

	if len(waitChs) > 0 {
		waitCtx, waitCancel := context.WithTimeout(ctx, liveTextChapterTranslateTimeout)
	waitLoop:
		for _, ch := range waitChs {
			select {
			case <-ch:
			case <-waitCtx.Done():
				break waitLoop
			}
		}
		waitCancel()

		lt.mu.Lock()
		for _, wi := range waitItems {
			if entry, cached := lt.cache[wi.key]; cached && strings.TrimSpace(entry.Translated) != "" {
				out[wi.chapIdx].Title = entry.Translated
			}
		}
		lt.mu.Unlock()
	}

	return out
}
