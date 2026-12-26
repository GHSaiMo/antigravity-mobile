package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"antigravity-mobile/internal/i18n"
)

const (
	titleTranslateBatchSize        = 12
	titleTranslateFailBackoff      = 10 * time.Minute
	titleTranslateSingleTimeout    = 15 * time.Second
	titleTranslateBatchTimeout     = 25 * time.Second
	maxTranslatedTitleRunes        = 120
	maxTitleTranslatorTrackedIDs   = 4096
	maxTitleTranslatorFailBackoffs = 2048
)

var (
	titleTranslateDebounce = 2 * time.Second
	errTitleTargetNotFound = errors.New("title target trajectory not found")
)

type titleCandidate struct {
	CascadeID       string
	SourceTitle     string
	CurrentTitle    string
	LastModTime     time.Time
	IsSideQuestion  bool
	ParentCascadeID string
	AltSourceTitle  string // optional secondary original title (e.g. side cascade summary vs parent sideQuestionTitles)
}

type rawSummaryTitles struct {
	annTitle     string
	summaryTitle string
}

type titleTranslatorState struct {
	mu                 sync.Mutex
	baselineIDs        map[string]bool   // existing cascade IDs snapshot when enabled; never modified
	handled            map[string]bool   // cascade IDs already translated or explicitly renamed via RPC
	tentativeDiskEdits map[string]string // cascade ID -> Desktop .pbtxt title diverging from cached upstream summary; self-heals once upstream summary matches
	failBackoff        map[string]time.Time
	pendingAuto        map[string]titleCandidate
	inFlightAuto       map[string]bool
	debounceTmr        *time.Timer
	autoRunning        bool
	closed             bool
	ctx                context.Context
	cancel             context.CancelFunc
	wg                 sync.WaitGroup
}

func (ts *titleTranslatorState) baseContextLocked() context.Context {
	if ts.ctx == nil {
		ts.ctx, ts.cancel = context.WithCancel(context.Background())
	}
	return ts.ctx
}

func (ts *titleTranslatorState) ensureInitLocked() {
	if ts.baselineIDs == nil {
		ts.baselineIDs = make(map[string]bool)
	}
	if ts.handled == nil {
		ts.handled = make(map[string]bool)
	}
	if ts.tentativeDiskEdits == nil {
		ts.tentativeDiskEdits = make(map[string]string)
	}
	if ts.failBackoff == nil {
		ts.failBackoff = make(map[string]time.Time)
	}
	if ts.pendingAuto == nil {
		ts.pendingAuto = make(map[string]titleCandidate)
	}
	if ts.inFlightAuto == nil {
		ts.inFlightAuto = make(map[string]bool)
	}
}

func (ts *titleTranslatorState) stopTimers() {
	ts.mu.Lock()
	ts.closed = true
	if ts.debounceTmr != nil {
		ts.debounceTmr.Stop()
		ts.debounceTmr = nil
	}
	ts.pendingAuto = nil
	cancel := ts.cancel
	ts.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	ts.wg.Wait()
}

func pruneTitleBoolMapLocked(m map[string]bool, limit int) {
	if len(m) < limit {
		return
	}
	for id := range m {
		if IsDeletedCascade(id) {
			delete(m, id)
			if len(m) <= limit*3/4 {
				return
			}
		}
	}
	for id := range m {
		delete(m, id)
		if len(m) <= limit/2 {
			return
		}
	}
}

func pruneTitleStringMapLocked(m map[string]string, limit int) {
	if len(m) < limit {
		return
	}
	for id := range m {
		if IsDeletedCascade(id) {
			delete(m, id)
			if len(m) <= limit*3/4 {
				return
			}
		}
	}
	for id := range m {
		delete(m, id)
		if len(m) <= limit/2 {
			return
		}
	}
}

func (ts *titleTranslatorState) markHandledLocked(cascadeID string) {
	if cascadeID == "" {
		return
	}
	if _, exists := ts.handled[cascadeID]; !exists && len(ts.handled) >= maxTitleTranslatorTrackedIDs {
		pruneTitleBoolMapLocked(ts.handled, maxTitleTranslatorTrackedIDs)
	}
	ts.handled[cascadeID] = true
	delete(ts.tentativeDiskEdits, cascadeID)
}

func (ts *titleTranslatorState) markTentativeDiskEditLocked(cascadeID, diskTitle string) {
	cascadeID = strings.TrimSpace(cascadeID)
	diskTitle = strings.TrimSpace(diskTitle)
	if cascadeID == "" || diskTitle == "" || ts.handled[cascadeID] {
		return
	}
	if _, exists := ts.tentativeDiskEdits[cascadeID]; !exists && len(ts.tentativeDiskEdits) >= maxTitleTranslatorTrackedIDs {
		pruneTitleStringMapLocked(ts.tentativeDiskEdits, maxTitleTranslatorTrackedIDs)
	}
	ts.tentativeDiskEdits[cascadeID] = diskTitle
}

// isBlockedByTentativeDiskEditLocked reports whether cascadeID currently holds a tentative
// Desktop .pbtxt rename that still diverges from upstreamSummary. When upstreamSummary
// catches up and positively matches the recorded disk title (e.g. after a disk-ahead-of-Jetbox
// race), the tentative entry is cleared automatically and false is returned.
func (ts *titleTranslatorState) isBlockedByTentativeDiskEditLocked(cascadeID, upstreamSummary string) bool {
	tentativeTitle, ok := ts.tentativeDiskEdits[cascadeID]
	if !ok {
		return false
	}
	if diskTitleMatchesUpstreamSummary(tentativeTitle, upstreamSummary) {
		delete(ts.tentativeDiskEdits, cascadeID)
		return false
	}
	return true
}

func (ts *titleTranslatorState) setFailBackoffLocked(cascadeID string, retryAt time.Time) {
	if cascadeID == "" {
		return
	}
	if _, exists := ts.failBackoff[cascadeID]; !exists && len(ts.failBackoff) >= maxTitleTranslatorFailBackoffs {
		now := time.Now()
		for id, exp := range ts.failBackoff {
			if !now.Before(exp) {
				delete(ts.failBackoff, id)
			}
		}
		for len(ts.failBackoff) >= maxTitleTranslatorFailBackoffs {
			for id := range ts.failBackoff {
				delete(ts.failBackoff, id)
				if len(ts.failBackoff) <= maxTitleTranslatorFailBackoffs/2 {
					break
				}
			}
		}
	}
	ts.failBackoff[cascadeID] = retryAt
}

// onTitleTranslateEnabled snapshots currently known cascade IDs so previously existing
// conversations are never touched, and only future conversations get auto-translated.
func (p *Proxy) onTitleTranslateEnabled() {
	if p == nil {
		return
	}
	var existingIDs []string
	var rawForSideBaseline []json.RawMessage
	p.allTrajectories.mu.Lock()
	if p.allTrajectories.parsed != nil && len(p.allTrajectories.parsed.sortedIDs) > 0 {
		existingIDs = append(existingIDs, p.allTrajectories.parsed.sortedIDs...)
	} else if len(p.allTrajectories.entries) > 0 {
		existingIDs = make([]string, 0, len(p.allTrajectories.entries))
		for id := range p.allTrajectories.entries {
			existingIDs = append(existingIDs, id)
		}
	}
	for _, raw := range p.allTrajectories.entries {
		if len(raw) > 0 {
			rawForSideBaseline = append(rawForSideBaseline, raw)
		}
	}
	p.allTrajectories.mu.Unlock()
	if len(existingIDs) == 0 {
		if port, _ := p.ActiveUpstream(); port > 0 {
			if hubSnap, ok := p.summariesHub.SnapshotEntries(port); ok && len(hubSnap) > 0 {
				existingIDs = make([]string, 0, len(hubSnap))
				for id, raw := range hubSnap {
					existingIDs = append(existingIDs, id)
					if len(raw) > 0 {
						rawForSideBaseline = append(rawForSideBaseline, raw)
					}
				}
			}
		}
	}
	// Also baseline pre-existing /btw side questions referenced only via parent annotations.sideQuestionCascadeIds.
	for _, raw := range rawForSideBaseline {
		if sideIDs := extractSideQuestionIDsFromRawSummary(raw); len(sideIDs) > 0 {
			existingIDs = append(existingIDs, sideIDs...)
		}
	}

	ts := &p.titleTranslator
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.ensureInitLocked()
	capHint := len(existingIDs)
	if capHint > maxTitleTranslatorTrackedIDs {
		capHint = maxTitleTranslatorTrackedIDs
	}
	ts.baselineIDs = make(map[string]bool, capHint)
	for _, id := range existingIDs {
		if len(ts.baselineIDs) >= maxTitleTranslatorTrackedIDs {
			break
		}
		if IsDeletedCascade(id) {
			continue
		}
		ts.baselineIDs[id] = true
	}
	ts.tentativeDiskEdits = make(map[string]string)
	ts.pendingAuto = make(map[string]titleCandidate)
	ts.failBackoff = make(map[string]time.Time)
	if ts.debounceTmr != nil {
		ts.debounceTmr.Stop()
		ts.debounceTmr = nil
	}
}

func (p *Proxy) onTitleTranslateDisabled() {
	if p == nil {
		return
	}
	ts := &p.titleTranslator
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.pendingAuto = make(map[string]titleCandidate)
	if ts.debounceTmr != nil {
		ts.debounceTmr.Stop()
		ts.debounceTmr = nil
	}
}

func (p *Proxy) clearTitleTranslateBackoff() {
	if p == nil {
		return
	}
	ts := &p.titleTranslator
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.failBackoff = make(map[string]time.Time)
}

// MarkConversationTitleUserEdited records that the user explicitly renamed cascadeID
// (e.g. via UpdateConversationAnnotations RPC) so auto-translation will never overwrite
// their custom title.
func (p *Proxy) MarkConversationTitleUserEdited(cascadeID, _ string) {
	cascadeID = strings.TrimSpace(cascadeID)
	if p == nil || cascadeID == "" {
		return
	}
	ts := &p.titleTranslator
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.ensureInitLocked()
	ts.markHandledLocked(cascadeID)
	delete(ts.pendingAuto, cascadeID)
}

// MarkConversationTitleTentativeDiskEdit records that Desktop's local .pbtxt title
// currently diverges from the cached upstream summary. Auto-translation stays suppressed
// while this entry exists (protecting genuine Desktop manual renames), but unlike
// MarkConversationTitleUserEdited it self-heals automatically if a subsequent upstream
// summary arrives positively matching diskTitle (resolving disk-ahead-of-Jetbox races).
func (p *Proxy) MarkConversationTitleTentativeDiskEdit(cascadeID, diskTitle string) {
	cascadeID = strings.TrimSpace(cascadeID)
	diskTitle = strings.TrimSpace(diskTitle)
	if p == nil || cascadeID == "" || diskTitle == "" {
		return
	}
	ts := &p.titleTranslator
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.ensureInitLocked()
	ts.markTentativeDiskEditLocked(cascadeID, diskTitle)
	delete(ts.pendingAuto, cascadeID)
}

// ReconcileConversationTitleTentativeDiskEdit clears a tentative Desktop .pbtxt edit if
// upstreamSummary now positively matches the recorded disk title.
func (p *Proxy) ReconcileConversationTitleTentativeDiskEdit(cascadeID, upstreamSummary string) {
	cascadeID = strings.TrimSpace(cascadeID)
	if p == nil || cascadeID == "" {
		return
	}
	ts := &p.titleTranslator
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if len(ts.tentativeDiskEdits) == 0 {
		return
	}
	_ = ts.isBlockedByTentativeDiskEditLocked(cascadeID, upstreamSummary)
}

var commonLangEnglishNames = map[string]string{
	"zh":      "Simplified Chinese",
	"zh-cn":   "Simplified Chinese",
	"zh-hans": "Simplified Chinese",
	"zh-sg":   "Simplified Chinese",
	"zh-tw":   "Traditional Chinese",
	"zh-hk":   "Traditional Chinese",
	"zh-mo":   "Traditional Chinese",
	"zh-hant": "Traditional Chinese",
	"ja":      "Japanese",
	"en":      "English",
	"ko":      "Korean",
	"pt":      "Portuguese",
	"es":      "Spanish",
	"fr":      "French",
	"de":      "German",
	"ru":      "Russian",
	"it":      "Italian",
	"nl":      "Dutch",
	"pl":      "Polish",
	"tr":      "Turkish",
	"vi":      "Vietnamese",
	"th":      "Thai",
	"id":      "Indonesian",
	"in":      "Indonesian",
	"ms":      "Malay",
	"ar":      "Arabic",
	"he":      "Hebrew",
	"hi":      "Hindi",
	"uk":      "Ukrainian",
	"sv":      "Swedish",
	"da":      "Danish",
	"fi":      "Finnish",
	"no":      "Norwegian",
	"nb":      "Norwegian",
	"cs":      "Czech",
	"el":      "Greek",
	"hu":      "Hungarian",
	"ro":      "Romanian",
}

// normalizeTitleTargetLang maps a BCP-47 locale tag and optional English display name into a clean pair.
func normalizeTitleTargetLang(rawCode, rawName string) (string, string) {
	code := strings.ReplaceAll(strings.TrimSpace(rawCode), "_", "-")
	name := strings.TrimSpace(rawName)
	if code == "" || strings.EqualFold(code, "auto") || strings.EqualFold(code, "system") {
		code = i18n.GetNativeLocale()
		name = ""
	}
	lower := strings.ToLower(code)
	switch {
	case strings.HasPrefix(lower, "zh-hant") || strings.HasPrefix(lower, "zh-tw") || strings.HasPrefix(lower, "zh-hk") || strings.HasPrefix(lower, "zh-mo") ||
		lower == "hant" || lower == "traditional" || lower == "cht" || lower == "zh-cht" || lower == "zh-traditional":
		return "zh-Hant", "Traditional Chinese"
	case lower == "zh" || strings.HasPrefix(lower, "zh-hans") || strings.HasPrefix(lower, "zh-cn") || strings.HasPrefix(lower, "zh-sg"):
		return "zh-Hans", "Simplified Chinese"
	case lower == "ja" || strings.HasPrefix(lower, "ja-"):
		return "ja", "Japanese"
	case lower == "tr" || strings.HasPrefix(lower, "tr-") || lower == "turkish" || lower == "türkçe" || lower == "turkce":
		return "tr", "Turkish"
	case lower == "vi" || strings.HasPrefix(lower, "vi-") || lower == "vn" || lower == "vietnamese":
		return "vi", "Vietnamese"
	case lower == "ko" || strings.HasPrefix(lower, "ko-") || lower == "kr" || lower == "korean":
		return "ko", "Korean"
	case lower == "pt-br" || strings.HasPrefix(lower, "pt-br-") || lower == "pt" || strings.HasPrefix(lower, "pt-") || lower == "portuguese":
		return "pt-BR", "Brazilian Portuguese"
	case lower == "ru" || strings.HasPrefix(lower, "ru-") || lower == "russian" || lower == "русский":
		return "ru", "Russian"
	case lower == "es" || strings.HasPrefix(lower, "es-") || lower == "spanish" || lower == "español" || lower == "espanol":
		return "es", "Spanish"
	case lower == "de" || strings.HasPrefix(lower, "de-") || lower == "german" || lower == "deutsch":
		return "de", "German"
	case lower == "fr" || strings.HasPrefix(lower, "fr-") || lower == "fra" || lower == "fre" || lower == "french" || lower == "français" || lower == "francais":
		return "fr", "French"
	case lower == "id" || strings.HasPrefix(lower, "id-") || lower == "in" || strings.HasPrefix(lower, "in-") || lower == "ind" || lower == "indonesian" || lower == "bahasa-indonesia" || lower == "bahasa indonesia":
		return "id", "Indonesian"
	case lower == "th" || strings.HasPrefix(lower, "th-") || lower == "tha" || lower == "thai" || lower == "ไทย" || lower == "ภาษาไทย":
		return "th", "Thai"
	case lower == "it" || strings.HasPrefix(lower, "it-") || lower == "ita" || lower == "italian" || lower == "italiano":
		return "it", "Italian"
	case lower == "pl" || strings.HasPrefix(lower, "pl-") || lower == "pol" || lower == "polish" || lower == "polski":
		return "pl", "Polish"
	case lower == "ar" || strings.HasPrefix(lower, "ar-") || lower == "ara" || lower == "arabic" || lower == "العربية":
		return "ar", "Arabic"
	case lower == "uk" || strings.HasPrefix(lower, "uk-") || lower == "ukr" || lower == "ukrainian" || lower == "українська":
		return "uk", "Ukrainian"
	case lower == "he" || strings.HasPrefix(lower, "he-") || lower == "iw" || strings.HasPrefix(lower, "iw-") || lower == "heb" || lower == "hebrew" || lower == "עברית":
		return "he", "Hebrew"
	case lower == "ms" || strings.HasPrefix(lower, "ms-") || lower == "msa" || lower == "may" || lower == "zsm" || lower == "malay" || lower == "melayu" || lower == "bahasa-melayu" || lower == "bahasa melayu" || lower == "bahasa-malaysia" || lower == "bahasa malaysia":
		return "ms", "Malay"
	case lower == "en" || strings.HasPrefix(lower, "en-"):
		return "en", "English"
	}

	if name == "" {
		if n, ok := commonLangEnglishNames[lower]; ok {
			name = n
		} else if idx := strings.IndexByte(lower, '-'); idx > 0 {
			if n, ok := commonLangEnglishNames[lower[:idx]]; ok {
				name = n
			}
		}
	}
	if name == "" {
		name = code
	}
	return code, name
}

func isEnglishLangTag(code string) bool {
	lower := strings.ToLower(strings.TrimSpace(code))
	return lower == "en" || strings.HasPrefix(lower, "en-")
}

func parseSummaryTimestamp(raw interface{}) (time.Time, bool) {
	s, ok := raw.(string)
	if !ok {
		return time.Time{}, false
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if parsed, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return parsed, true
	}
	if parsed, err := time.Parse(time.RFC3339, s); err == nil {
		return parsed, true
	}
	return time.Time{}, false
}

func isUntitledPlaceholderTitle(title string) bool {
	t := strings.TrimSpace(title)
	if t == "" ||
		t == "未命名会话" ||
		t == "当前会话" ||
		t == "当前对话" ||
		t == "未命名會話" ||
		t == "目前會話" ||
		t == "未命名對話" ||
		t == "目前對話" ||
		t == "無題のセッション" ||
		t == "現在のセッション" ||
		t == "現在の会話" ||
		t == "Adsız Sohbet" ||
		t == "Adsız Oturum" ||
		t == "Mevcut Sohbet" ||
		t == "Mevcut Oturum" ||
		t == "Yeni Sohbet" ||
		t == "Без названия" ||
		t == "Безымянная сессия" ||
		t == "Текущая сессия" ||
		t == "Текущий чат" ||
		t == "Новый чат" ||
		t == "Новый диалог" ||
		t == "Sin título" ||
		t == "Sesión sin título" ||
		t == "Sesión actual" ||
		t == "Chat actual" ||
		t == "Nuevo chat" ||
		t == "Nueva conversación" ||
		t == "Unbenannt" ||
		t == "Unbenannte Sitzung" ||
		t == "Aktuelle Sitzung" ||
		t == "Aktueller Chat" ||
		t == "Neuer Chat" ||
		t == "Neue Unterhaltung" ||
		t == "Senza titolo" ||
		t == "Sessione senza titolo" ||
		t == "Sessione corrente" ||
		t == "Chat corrente" ||
		t == "Nuova chat" ||
		t == "Nuova conversazione" ||
		t == "Bez tytułu" ||
		t == "Sesja bez tytułu" ||
		t == "Bieżąca sesja" ||
		t == "Bieżący czat" ||
		t == "Nowy czat" ||
		t == "Nowa rozmowa" ||
		t == "بدون عنوان" ||
		t == "جلسة بدون عنوان" ||
		t == "محادثة بدون عنوان" ||
		t == "الجلسة الحالية" ||
		t == "المحادثة الحالية" ||
		t == "دردشة جديدة" ||
		t == "محادثة جديدة" ||
		t == "Без назви" ||
		t == "Сесія без назви" ||
		t == "Чат без назви" ||
		t == "Поточна сесія" ||
		t == "Поточний чат" ||
		t == "Новий чат" ||
		t == "Нова розмова" ||
		t == "ללא כותרת" ||
		t == "הפעלה ללא כותרת" ||
		t == "שיחה ללא כותרת" ||
		t == "הפעלה נוכחית" ||
		t == "צ׳אט נוכחי" ||
		t == "צ'אט נוכחי" ||
		t == "צ׳אט חדש" ||
		t == "צ'אט חדש" ||
		t == "שיחה חדשה" ||
		t == "Tanpa tajuk" ||
		t == "Sesi tanpa tajuk" ||
		t == "Sembang tanpa tajuk" ||
		t == "Sesi semasa" ||
		t == "Sembang semasa" ||
		t == "Sembang baharu" ||
		t == "Perbualan baharu" ||
		strings.EqualFold(t, "Untitled") ||
		strings.EqualFold(t, "Untitled Session") ||
		strings.EqualFold(t, "Current Session") ||
		strings.EqualFold(t, "Current Chat") ||
		strings.EqualFold(t, "New Chat") {
		return true
	}
	return false
}

func isPlaceholderOrRawPromptTitle(title string) bool {
	t := strings.TrimSpace(title)
	if isUntitledPlaceholderTitle(t) {
		return true
	}
	// Raw unsummarized prompt fragments often start with slash commands/paths or contain filesystem paths.
	if strings.HasPrefix(t, "/") || strings.Contains(t, "/Users/") || strings.Contains(t, "/home/") || strings.Contains(t, `C:\`) {
		return true
	}
	if utf8.RuneCountInString(t) > 90 {
		return true
	}
	return false
}

type scriptCounts struct {
	han      int
	kana     int
	hangul   int
	latin    int
	cyrillic int
	arabic   int
	thai     int
	hebrew   int
}

func countScripts(s string) scriptCounts {
	var c scriptCounts
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			c.han++
		case (r >= 0x3040 && r <= 0x30ff) || (r >= 0x31f0 && r <= 0x31ff):
			c.kana++
		case unicode.Is(unicode.Hangul, r):
			c.hangul++
		case unicode.Is(unicode.Cyrillic, r):
			c.cyrillic++
		case unicode.Is(unicode.Arabic, r):
			c.arabic++
		case unicode.Is(unicode.Thai, r):
			c.thai++
		case unicode.Is(unicode.Hebrew, r):
			c.hebrew++
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			c.latin++
		}
	}
	return c
}

func isTruncatedEcho(source, translated string) bool {
	src := strings.TrimSpace(source)
	tr := strings.TrimSpace(translated)
	if src == "" || tr == "" {
		return false
	}
	for _, suffix := range []string{"...", "…"} {
		if strings.HasSuffix(tr, suffix) && !strings.HasSuffix(src, suffix) {
			prefix := strings.TrimSpace(strings.TrimSuffix(tr, suffix))
			if utf8.RuneCountInString(prefix) >= 8 && strings.HasPrefix(strings.ToLower(src), strings.ToLower(prefix)) {
				return true
			}
		}
	}
	return false
}

func looksLikeEnglishPhrase(s string) bool {
	lower := " " + strings.ToLower(strings.TrimSpace(s)) + " "
	for _, w := range []string{
		" the ", " and ", " with ", " from ", " into ", " for ", " your ",
		" this ", " that ", " without ", " before ", " after ", " during ",
		" when ", " where ", " while ", " across ", " between ", " should ", " must ",
	} {
		if strings.Contains(lower, w) {
			return true
		}
	}
	trimmed := strings.TrimSpace(lower)
	for _, prefix := range []string{
		"updating ", "checking ", "inspecting ", "running ", "fixing ", "adding ",
		"building ", "testing ", "deploying ", "installing ", "refactoring ",
		"debugging ", "searching ", "reading ", "writing ", "creating ", "deleting ",
		"removing ", "verifying ", "analyzing ", "investigating ", "implementing ",
		"optimizing ", "reviewing ", "migrating ", "preparing ", "configuring ",
		"fetching ", "loading ", "syncing ", "waiting ",
		"fix ", "update ", "add ", "check ", "run ", "build ", "verify ", "inspect ",
		"debug ", "refactor ", "deploy ", "install ", "implement ", "optimize ",
		"remove ", "delete ", "create ", "review ", "migrate ", "draft ", "analyze ",
		"investigate ", "prepare ", "configure ",
	} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}

var (
	// External/self-hosted NMT wrappers occasionally emit leaked internal placeholders such as "@ @ XBT0@@".
	reLeakedXBTPlaceholder = regexp.MustCompile(`(?i)@\s*@\s*XBT\s*\d+\s*@`)
	reValidMGYPlaceholder  = regexp.MustCompile(`\[\[MGY_\d+\]\]`)
	reExtraBracketMGYToken = regexp.MustCompile(`(?i)(?:\[{3}\s*MG|MG(?:Y_?\d*)?\s*\]{3})`)
	reCorruptedMGYToken    = regexp.MustCompile(`(?i)(?:\[\s*\[\s*\[?\s*MG(?:Y(?:[_\s]+\d*)?|_\d*)?\s*\]|\[\s*MGY(?:[_\s]+\d+|_\d*)\s*\]\s*\])`)
)

// looksLikeCorruptedOrLeakedTranslation rejects model outputs that accidentally translated
// or echoed translation instructions (e.g. when a dedicated MT/NMT backend receives a chat
// prompt) or leaked broken placeholder tokens such as "@ @ XBT0@@", "[[[MG]]", "[MGY_0]]", or "[[MGY 0]]".
func looksLikeCorruptedOrLeakedTranslation(source, translated string) bool {
	trLower := strings.ToLower(strings.TrimSpace(translated))
	if trLower == "" {
		return true
	}
	srcLower := strings.ToLower(strings.TrimSpace(source))

	if !strings.Contains(srcLower, "xbt") && reLeakedXBTPlaceholder.MatchString(translated) {
		return true
	}

	if !reExtraBracketMGYToken.MatchString(source) && reExtraBracketMGYToken.MatchString(translated) {
		return true
	}
	if !reValidMGYPlaceholder.MatchString(source) && reValidMGYPlaceholder.MatchString(translated) {
		return true
	}
	strippedTr := reValidMGYPlaceholder.ReplaceAllString(translated, " ")
	strippedSrc := reValidMGYPlaceholder.ReplaceAllString(source, " ")
	if !reCorruptedMGYToken.MatchString(strippedSrc) && reCorruptedMGYToken.MatchString(strippedTr) {
		return true
	}

	// Only match high-specificity prompt-wrapper phrases so ordinary technical prose
	// discussing prompts, code identifiers, or placeholders is never false-positived.
	for _, marker := range []string{
		"将 json 数组中的每个",
		"将json数组中的每个",
		"将以下技术文本翻译",
		"将以下文本翻译为",
		"将以下文本翻译成",
		"将以下部分翻译成",
		"将以下片段翻译成",
		"你是一个精确的 ui 翻译",
		"你是一个精准的 ui 翻译",
		"保留任何占位符，如",
		"保留任何占位符,如",
		"translate each item in the json array",
		"translate each technical reasoning",
		"translate the following technical text",
		"translate the following text into",
		"translate the following segment",
		"preserve any placeholder tokens",
		"without translating, modifying, or dropping",
		"output only a valid json",
		"you are a precise ui translator",
	} {
		if strings.Contains(trLower, marker) && !strings.Contains(srcLower, marker) {
			return true
		}
	}
	hasRuleHeader := strings.Contains(trLower, "规则:") || strings.Contains(trLower, "规则：") || strings.Contains(trLower, "rules:")
	srcHasRuleHeader := strings.Contains(srcLower, "规则:") || strings.Contains(srcLower, "规则：") || strings.Contains(srcLower, "rules:")
	if hasRuleHeader && !srcHasRuleHeader {
		for _, ruleEcho := range []string{
			"保留代码标识符",
			"保持代码标识符",
			"保留任何占位符",
			"只输出译文",
			"keep code identifiers",
			"preserve code identifiers",
			"output only the translation",
		} {
			if strings.Contains(trLower, ruleEcho) && !strings.Contains(srcLower, ruleEcho) {
				return true
			}
		}
	}
	return false
}

// isTranslationAcceptable verifies that a model translation actually produced text in targetLang
// rather than echoing, leaking instructions, or truncating the untranslated source text.
func isTranslationAcceptable(source, translated, targetLang string) bool {
	src := strings.TrimSpace(source)
	tr := strings.TrimSpace(translated)
	if tr == "" {
		return false
	}
	if looksLikeCorruptedOrLeakedTranslation(src, tr) {
		return false
	}
	return isTranslationAcceptableCore(src, tr, targetLang)
}

func isTranslationAcceptableCore(src, tr, targetLang string) bool {
	if tr == "" {
		return false
	}
	if isTruncatedEcho(src, tr) {
		return false
	}

	lower := strings.ToLower(strings.TrimSpace(targetLang))
	baseLang := lower
	if idx := strings.IndexByte(lower, '-'); idx > 0 {
		baseLang = lower[:idx]
	}

	srcC := countScripts(src)
	trC := countScripts(tr)

	switch baseLang {
	case "en":
		nonLatinSrc := srcC.han + srcC.kana + srcC.hangul + srcC.cyrillic + srcC.arabic + srcC.thai + srcC.hebrew
		nonLatinTr := trC.han + trC.kana + trC.hangul + trC.cyrillic + trC.arabic + trC.thai + trC.hebrew
		if nonLatinSrc > 0 && trC.latin == 0 && nonLatinTr > 0 {
			return false
		}
		return true
	case "zh":
		if trC.kana > 0 || trC.han == 0 {
			return false
		}
		if strings.EqualFold(src, tr) && srcC.latin >= 3 {
			return false
		}
		if srcC.han > 0 && trC.han <= srcC.han && trC.latin >= srcC.latin && srcC.latin >= 4 {
			return false
		}
		return true
	case "ja":
		if trC.kana == 0 && trC.han < 2 {
			return false
		}
		if strings.EqualFold(src, tr) && ((srcC.han > 0 && srcC.kana == 0) || (srcC.latin >= 3 && (srcC.kana == 0 || hasCommonEnglishGlueWord(src)))) {
			return false
		}
		if (srcC.kana > 0 || srcC.han > 0) && trC.kana <= srcC.kana && trC.han <= srcC.han && trC.latin >= srcC.latin && srcC.latin >= 4 && hasCommonEnglishGlueWord(src) {
			return false
		}
		if trC.kana >= 1 {
			return true
		}
		// Allow Kanji-only Japanese translations (e.g. "API設計" or Chinese->Japanese kanji conversion) while rejecting echoes.
		return trC.han >= 2 && (srcC.han == 0 || !strings.EqualFold(src, tr))
	case "ko":
		if trC.hangul == 0 {
			return false
		}
		if strings.EqualFold(src, tr) && srcC.latin >= 3 && hasCommonEnglishGlueWord(src) {
			return false
		}
		if srcC.hangul > 0 && trC.hangul <= srcC.hangul && trC.latin >= srcC.latin && srcC.latin >= 4 && hasCommonEnglishGlueWord(src) {
			return false
		}
		return true
	case "ru", "uk", "bg", "sr":
		if trC.cyrillic == 0 {
			return false
		}
		if strings.EqualFold(src, tr) && srcC.latin >= 3 && hasCommonEnglishGlueWord(src) {
			return false
		}
		return true
	case "ar", "fa":
		return trC.arabic >= 1
	case "th":
		return trC.thai >= 1
	case "he", "iw":
		return trC.hebrew >= 1
	default:
		// Latin-script non-English targets (fr, de, es, pt, it, nl, vi, id, pl, tr, ...):
		// Reject untranslated non-Latin echoes and obvious verbatim English echoes,
		// while preserving already-localized Latin titles (e.g. "Configurar Docker" for pt-BR).
		nonLatinSrc := srcC.han + srcC.kana + srcC.hangul + srcC.cyrillic + srcC.arabic + srcC.thai + srcC.hebrew
		nonLatinTr := trC.han + trC.kana + trC.hangul + trC.cyrillic + trC.arabic + trC.thai + trC.hebrew
		if nonLatinSrc > 0 && trC.latin == 0 && nonLatinTr > 0 {
			return false
		}
		if strings.EqualFold(src, tr) && looksLikeEnglishPhrase(src) {
			return false
		}
		return true
	}
}

// titleNeedsTranslation determines whether title should be sent to the model for targetLang.
// For non-Latin scripts (Chinese, Japanese, Korean, Cyrillic, Arabic, Thai, Hebrew), fast Unicode script
// checks skip titles that are already in the target language with zero model calls.
func titleNeedsTranslation(title, targetLang string) bool {
	t := strings.TrimSpace(title)
	if isPlaceholderOrRawPromptTitle(t) {
		return false
	}

	c := countScripts(t)
	hanCount, kanaCount, hangulCount, latinCount := c.han, c.kana, c.hangul, c.latin
	cyrillicCount, arabicCount, thaiCount, hebrewCount := c.cyrillic, c.arabic, c.thai, c.hebrew

	lower := strings.ToLower(strings.TrimSpace(targetLang))
	baseLang := lower
	if idx := strings.IndexByte(lower, '-'); idx > 0 {
		baseLang = lower[:idx]
	}

	switch baseLang {
	case "en":
		return hanCount+kanaCount+hangulCount+cyrillicCount+arabicCount+thaiCount+hebrewCount > 0
	case "zh":
		// Already Chinese if it contains meaningful Han characters and no Japanese Kana.
		if kanaCount > 0 {
			return true
		}
		proseOnly := stripNonProseTokensForScriptCheck(t)
		pc := countScripts(proseOnly)
		if hanCount >= 2 && (pc.latin == 0 || hanCount*3 >= (hanCount+pc.latin) || (!hasCommonEnglishGlueWord(proseOnly) && !looksLikeEnglishPhrase(proseOnly))) {
			return false
		}
		return pc.latin >= 3 || hangulCount > 0 || cyrillicCount > 0 || arabicCount > 0 || thaiCount > 0
	case "ja":
		if kanaCount >= 1 {
			if latinCount >= 4 && hasCommonEnglishGlueWord(t) && (kanaCount+hanCount)*3 < (kanaCount+hanCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || hangulCount > 0 || cyrillicCount > 0
	case "ko":
		if hangulCount >= 2 {
			if latinCount >= 4 && hasCommonEnglishGlueWord(t) && hangulCount*3 < (hangulCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0
	case "ru", "uk", "bg", "sr":
		if cyrillicCount >= 2 {
			if latinCount >= 4 && hasCommonEnglishGlueWord(t) && cyrillicCount*3 < (cyrillicCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || arabicCount > 0 || thaiCount > 0 || hebrewCount > 0
	case "ar", "fa":
		if arabicCount >= 2 {
			if latinCount >= 4 && hasCommonEnglishGlueWord(t) && arabicCount*3 < (arabicCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || cyrillicCount > 0 || thaiCount > 0 || hebrewCount > 0
	case "th":
		if thaiCount >= 2 {
			if latinCount >= 4 && hasCommonEnglishGlueWord(t) && thaiCount*3 < (thaiCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || cyrillicCount > 0 || arabicCount > 0 || hebrewCount > 0
	case "he", "iw":
		if hebrewCount >= 2 {
			if latinCount >= 4 && hasCommonEnglishGlueWord(t) && hebrewCount*3 < (hebrewCount+latinCount) {
				return true
			}
			return false
		}
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || cyrillicCount > 0 || arabicCount > 0 || thaiCount > 0
	default:
		return latinCount >= 3 || hanCount >= 2 || kanaCount > 0 || hangulCount > 0 || cyrillicCount > 0 || arabicCount > 0 || thaiCount > 0 || hebrewCount > 0
	}
}

func isAutoTruncatedSummaryTitle(annTitle, summaryTitle string) bool {
	if annTitle == "" || summaryTitle == "" || annTitle == summaryTitle {
		return false
	}
	var prefix string
	if strings.HasSuffix(annTitle, "...") {
		prefix = strings.TrimSpace(strings.TrimSuffix(annTitle, "..."))
	} else if strings.HasSuffix(annTitle, "…") {
		prefix = strings.TrimSpace(strings.TrimSuffix(annTitle, "…"))
	} else {
		return false
	}
	return len(prefix) >= 8 && strings.HasPrefix(summaryTitle, prefix)
}

func isSummaryAfterEnabledAt(s map[string]interface{}, enabledAt time.Time) bool {
	if enabledAt.IsZero() {
		return true
	}
	if createdAt, hasCreated := parseSummaryTimestamp(s["createdTime"]); hasCreated {
		return !createdAt.Before(enabledAt)
	}
	if modTime, hasMod := parseSummaryTimestamp(s["lastModifiedTime"]); hasMod {
		return !modTime.Before(enabledAt)
	}
	return false
}

func extractFutureTitleCandidate(id string, s map[string]interface{}, raw *rawSummaryTitles, enabledAt time.Time, targetLang string) (titleCandidate, bool) {
	return extractFutureTitleCandidateInDirs(id, s, raw, enabledAt, targetLang, nil)
}

func collectSideQuestionRelationsFromSummaries(summaries map[string]map[string]interface{}) (parentByID map[string]string, titleByID map[string]string) {
	for pid, s := range summaries {
		if s == nil {
			continue
		}
		ann, _ := s["annotations"].(map[string]interface{})
		if ann == nil {
			continue
		}
		if rawIDs, ok := ann["sideQuestionCascadeIds"].([]interface{}); ok && len(rawIDs) > 0 {
			if parentByID == nil {
				parentByID = make(map[string]string)
			}
			for _, v := range rawIDs {
				if sid, ok := v.(string); ok {
					sid = strings.TrimSpace(sid)
					if sid != "" && sid != pid {
						parentByID[sid] = pid
					}
				}
			}
		}
		if rawTitles, ok := ann["sideQuestionTitles"].(map[string]interface{}); ok && len(rawTitles) > 0 {
			if titleByID == nil {
				titleByID = make(map[string]string)
			}
			if parentByID == nil {
				parentByID = make(map[string]string)
			}
			for rawSID, rawT := range rawTitles {
				sid := strings.TrimSpace(rawSID)
				if sid == "" || sid == pid {
					continue
				}
				if _, hasP := parentByID[sid]; !hasP {
					parentByID[sid] = pid
				}
				if st, ok := rawT.(string); ok && strings.TrimSpace(st) != "" {
					titleByID[sid] = strings.TrimSpace(st)
				}
			}
		}
	}
	return parentByID, titleByID
}

func extractFutureTitleCandidateInDirs(id string, s map[string]interface{}, raw *rawSummaryTitles, enabledAt time.Time, targetLang string, annHomeCandidates []string) (titleCandidate, bool) {
	if id == "" || !cascadeIDRe.MatchString(id) || IsCascadeDeletedOrEvicted(id) {
		return titleCandidate{}, false
	}
	if isSubagentTrajectoryMap(s, id) || isHiddenConversationMap(s, id) || isRemoteControlMirrorSummary(s) {
		return titleCandidate{}, false
	}
	if rc, ok := s["remoteControl"].(bool); ok && rc {
		return titleCandidate{}, false
	}
	isSideQ := isSideQuestionTrajectoryMap(s, id)

	hasExplicitArchived := false
	var annTitle string
	if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
		if a, ok := ann["archived"].(bool); ok {
			hasExplicitArchived = true
			if a {
				return titleCandidate{}, false
			}
		}
		if t, ok := ann["title"].(string); ok {
			annTitle = strings.TrimSpace(t)
		}
	}
	if !hasExplicitArchived {
		if topArch, ok := s["archived"].(bool); ok && topArch {
			return titleCandidate{}, false
		}
	}

	// Only translate conversations created AFTER title translation was enabled.
	// Never touch pre-existing conversations even if they receive new messages later.
	if !isSummaryAfterEnabledAt(s, enabledAt) {
		return titleCandidate{}, false
	}
	modTime, _ := parseSummaryTimestamp(s["lastModifiedTime"])

	annFields := readAnnotationFieldsInDirs(annHomeCandidates, id)
	if !hasExplicitArchived && annFields.hasArchived && annFields.archived {
		return titleCandidate{}, false
	}

	summaryTitle := ""
	if sm, ok := s["summary"].(string); ok {
		summaryTitle = strings.TrimSpace(sm)
	}
	if raw != nil {
		annTitle = strings.TrimSpace(raw.annTitle)
		summaryTitle = strings.TrimSpace(raw.summaryTitle)
	}
	if annTitle == "" && !isCloudSummaryMap(s) {
		if diskTitle := strings.TrimSpace(annFields.title); diskTitle != "" && diskTitle != "未命名会话" {
			annTitle = diskTitle
		}
	}
	// If annotations.title already differs from upstream summary, the title was either
	// manually renamed by the user or already overwritten by a prior translation.
	// Exception: callers that ran SanitizeTitle or upstream auto-truncated summary
	// into annotations.title with "..." / "…"; treat that as unedited and translate
	// the full untruncated summaryTitle.
	isTruncatedFromSummary := isAutoTruncatedSummaryTitle(annTitle, summaryTitle)
	if annTitle != "" && summaryTitle != "" && annTitle != summaryTitle {
		if annTitle != SanitizeTitle(summaryTitle) && !isTruncatedFromSummary {
			return titleCandidate{}, false
		}
		annTitle = summaryTitle
	}

	effectiveTitle := annTitle
	if effectiveTitle == "" || isTruncatedFromSummary {
		effectiveTitle = summaryTitle
	}
	if !titleNeedsTranslation(effectiveTitle, targetLang) {
		return titleCandidate{}, false
	}

	parentID := ""
	if isSideQ {
		if bp, _ := s["branchParentId"].(string); strings.TrimSpace(bp) != "" {
			parentID = strings.TrimSpace(bp)
		} else if entry, ok := defaultBtwTracker.getSide(id); ok {
			parentID = strings.TrimSpace(entry.ParentCascadeID)
		}
	}

	return titleCandidate{
		CascadeID:       id,
		SourceTitle:     effectiveTitle,
		CurrentTitle:    effectiveTitle,
		LastModTime:     modTime,
		IsSideQuestion:  isSideQ,
		ParentCascadeID: parentID,
	}, true
}

// MaybeAutoTranslateSummaries inspects conversation summaries from GetAllCascadeTrajectories
// and asynchronously overwrites English titles of newly created conversations (created after
// the option was enabled) with translated titles directly in Antigravity.
// collectAutoTitlePerIDBypass identifies the subset of conversations in zombieCheck that could
// still be queued by maybeAutoTranslateSummariesWithSideHints, so unchanged historical, baseline,
// handled, archived, or already-target-language conversations can keep hitting the O(1) perIDCache
// even when Smart Title Translation is enabled.
func (p *Proxy) collectAutoTitlePerIDBypass(
	zombieCheck map[string]map[string]interface{},
	parsedEntries map[string]*cachedRawSummary,
	now time.Time,
) (bypass map[string]bool, baselineIDs map[string]bool, enabledAt time.Time, hasEnabledAt bool, gwTitleLang string) {
	if p == nil {
		return nil, nil, time.Time{}, false, ""
	}
	prefs := p.AIAssistPrefs()
	gwTitleLang, _ = normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)
	enabledAt, hasEnabledAt = parseSummaryTimestamp(prefs.TitleTranslateEnabledAt)

	ts := &p.titleTranslator
	ts.mu.Lock()
	ts.ensureInitLocked()
	baselineIDs = ts.baselineIDs
	if !prefs.TitleTranslateEnabled || isEnglishLangTag(gwTitleLang) || !hasEnabledAt {
		ts.mu.Unlock()
		return nil, baselineIDs, enabledAt, hasEnabledAt, gwTitleLang
	}
	for id := range zombieCheck {
		cs := parsedEntries[id]
		if cs == nil || cs.isSideQuestion || cs.archived || cs.isHiddenAlways {
			continue
		}
		if ts.baselineIDs[id] || ts.handled[id] || ts.inFlightAuto[id] {
			continue
		}
		if retryAt, backedOff := ts.failBackoff[id]; backedOff && now.Before(retryAt) {
			continue
		}
		if _, queued := ts.pendingAuto[id]; queued {
			continue
		}
		if _, hasTentative := ts.tentativeDiskEdits[id]; !hasTentative {
			if !isSummaryAfterEnabledAt(cs.data, enabledAt) {
				continue
			}
			// If the raw summary already carries title text and none of it needs translation
			// into gwTitleLang, extractFutureTitleCandidateInDirs cannot mark it eligible.
			if cs.hasTitle {
				var annTitle, summaryTitle string
				if ann, ok := cs.data["annotations"].(map[string]interface{}); ok && ann != nil {
					if t, ok := ann["title"].(string); ok {
						annTitle = strings.TrimSpace(t)
					}
				}
				if sm, ok := cs.data["summary"].(string); ok {
					summaryTitle = strings.TrimSpace(sm)
				}
				if (annTitle != "" || summaryTitle != "") &&
					!titleNeedsTranslation(annTitle, gwTitleLang) &&
					!titleNeedsTranslation(summaryTitle, gwTitleLang) {
					continue
				}
			}
		}
		if bypass == nil {
			bypass = make(map[string]bool)
		}
		bypass[id] = true
	}
	ts.mu.Unlock()
	return bypass, baselineIDs, enabledAt, hasEnabledAt, gwTitleLang
}

func (p *Proxy) MaybeAutoTranslateSummaries(summaries map[string]map[string]interface{}) {
	p.maybeAutoTranslateSummaries(summaries, nil)
}

func (p *Proxy) maybeAutoTranslateSummaries(summaries map[string]map[string]interface{}, rawTitles map[string]rawSummaryTitles) {
	p.maybeAutoTranslateSummariesWithSideHints(summaries, rawTitles, nil, nil)
}

func (p *Proxy) maybeAutoTranslateSummariesWithSideHints(summaries map[string]map[string]interface{}, rawTitles map[string]rawSummaryTitles, hintParentByID, hintTitleByID map[string]string) {
	if p == nil || len(summaries) == 0 {
		return
	}
	prefs := p.AIAssistPrefs()
	if !prefs.TitleTranslateEnabled {
		return
	}
	targetLang, _ := normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)
	if isEnglishLangTag(targetLang) {
		return
	}
	if !p.IsTranslationAvailable() {
		return
	}
	enabledAt, ok := parseSummaryTimestamp(prefs.TitleTranslateEnabledAt)
	if !ok {
		return
	}

	sideParentByID, sideTitleByID := collectSideQuestionRelationsFromSummaries(summaries)
	for sid, pid := range hintParentByID {
		if sideParentByID == nil {
			sideParentByID = make(map[string]string, len(hintParentByID))
		}
		if _, has := sideParentByID[sid]; !has && pid != "" {
			sideParentByID[sid] = pid
		}
	}
	for sid, st := range hintTitleByID {
		if sideTitleByID == nil {
			sideTitleByID = make(map[string]string, len(hintTitleByID))
		}
		if _, has := sideTitleByID[sid]; !has && st != "" {
			sideTitleByID[sid] = st
		}
	}

	annHomeCandidates := p.antigravityHomeCandidates()
	now := time.Now()
	isCLIUpstream := p.isCLIUpstreamForVisibility()

	type evalItem struct {
		id         string
		evalMap    map[string]interface{}
		raw        *rawSummaryTitles
		altSource  string
		parentHint string
	}

	// Phase 1: pre-filter in-memory state under ts.mu without doing disk I/O.
	ts := &p.titleTranslator
	ts.mu.Lock()
	if ts.closed {
		ts.mu.Unlock()
		return
	}
	ts.ensureInitLocked()
	var toEval []evalItem
	for id, s := range summaries {
		if ts.baselineIDs[id] || ts.handled[id] || ts.inFlightAuto[id] {
			continue
		}
		if isHiddenConversationMap(s, id) || (!isCLIUpstream && isDefaultCLISessionMap(s, id)) {
			continue
		}
		var raw *rawSummaryTitles
		if rawTitles != nil {
			if rt, ok := rawTitles[id]; ok {
				rtCopy := rt
				raw = &rtCopy
			}
		}
		if _, hasTentative := ts.tentativeDiskEdits[id]; hasTentative {
			var upstreamSummary string
			if rawTitles != nil {
				// Use rawTitles[id].summaryTitle rather than s["summary"], because list enrichment
				// overwrites s["summary"] with disk annotations.title when upstream omits annotations.title.
				if raw != nil {
					upstreamSummary = raw.summaryTitle
				}
			} else if sm, ok := s["summary"].(string); ok {
				upstreamSummary = sm
			}
			if ts.isBlockedByTentativeDiskEditLocked(id, upstreamSummary) {
				continue
			}
		}
		if retryAt, backedOff := ts.failBackoff[id]; backedOff && now.Before(retryAt) {
			continue
		}
		if _, queued := ts.pendingAuto[id]; queued {
			continue
		}
		evalMap := s
		altSource := ""
		if isSideQuestionTrajectoryMap(s, id) {
			if pTitle := strings.TrimSpace(sideTitleByID[id]); pTitle != "" {
				origSum, _ := s["summary"].(string)
				origSum = strings.TrimSpace(origSum)
				if origSum != "" && origSum != pTitle {
					altSource = origSum
				}
				// Prefer parent annotations.sideQuestionTitles[id] (what Desktop renders) when it needs translation.
				if titleNeedsTranslation(pTitle, targetLang) {
					cp := shallowCopySummaryMap(s)
					cp["summary"] = pTitle
					if ann, ok := cp["annotations"].(map[string]interface{}); ok && ann != nil {
						annCopy := make(map[string]interface{}, len(ann)+1)
						for k, v := range ann {
							annCopy[k] = v
						}
						annCopy["title"] = pTitle
						cp["annotations"] = annCopy
					} else {
						cp["annotations"] = map[string]interface{}{"title": pTitle}
					}
					evalMap = cp
					raw = nil
				}
			}
		}
		toEval = append(toEval, evalItem{
			id:         id,
			evalMap:    evalMap,
			raw:        raw,
			altSource:  altSource,
			parentHint: sideParentByID[id],
		})
	}
	ts.mu.Unlock()

	if len(toEval) == 0 {
		return
	}

	// Phase 2: evaluate candidates (including disk annotation reads) outside ts.mu.
	var eligibleCands []titleCandidate
	for _, it := range toEval {
		cand, eligible := extractFutureTitleCandidateInDirs(it.id, it.evalMap, it.raw, enabledAt, targetLang, annHomeCandidates)
		if !eligible {
			continue
		}
		if cand.IsSideQuestion {
			if cand.ParentCascadeID == "" && it.parentHint != "" {
				cand.ParentCascadeID = it.parentHint
			}
			if it.altSource != "" && it.altSource != cand.SourceTitle {
				cand.AltSourceTitle = it.altSource
			}
		}
		eligibleCands = append(eligibleCands, cand)
	}
	if len(eligibleCands) == 0 {
		return
	}

	// Phase 3: re-verify state under ts.mu and enqueue.
	nowEnqueue := time.Now()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.closed {
		return
	}
	ts.ensureInitLocked()
	added := 0
	for _, cand := range eligibleCands {
		id := cand.CascadeID
		if ts.baselineIDs[id] || ts.handled[id] || ts.inFlightAuto[id] {
			continue
		}
		if retryAt, backedOff := ts.failBackoff[id]; backedOff && nowEnqueue.Before(retryAt) {
			continue
		}
		if _, queued := ts.pendingAuto[id]; queued {
			continue
		}
		ts.pendingAuto[id] = cand
		added++
	}

	if added > 0 && !ts.autoRunning {
		if ts.debounceTmr != nil {
			ts.debounceTmr.Stop()
		}
		ts.debounceTmr = time.AfterFunc(titleTranslateDebounce, p.drainAutoTitleQueue)
	}
}

// maybeAutoTranslateRawSummaries inspects raw JetboxSubscribeToSummaries frames (incremental
// deltas or full-burst snapshots) in the background so PC-created conversations get their
// titles auto-translated and written back even when no mobile or Web client is connected.
func (p *Proxy) maybeAutoTranslateRawSummaries(rawEntries map[string]json.RawMessage, sigByID map[string]uint64, backend string) {
	if p == nil || len(rawEntries) == 0 || backend == backendTypeRemoteControl {
		return
	}
	prefs := p.AIAssistPrefs()
	if !prefs.TitleTranslateEnabled {
		return
	}
	targetLang, _ := normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)
	if isEnglishLangTag(targetLang) || !p.IsTranslationAvailable() {
		return
	}
	enabledAt, ok := parseSummaryTimestamp(prefs.TitleTranslateEnabledAt)
	if !ok {
		return
	}

	now := time.Now()
	ts := &p.titleTranslator
	ts.mu.Lock()
	if ts.closed {
		ts.mu.Unlock()
		return
	}
	ts.ensureInitLocked()
	var candidateRaw map[string]json.RawMessage
	for id, raw := range rawEntries {
		if len(raw) == 0 || !cascadeIDRe.MatchString(id) || IsCascadeDeletedOrEvicted(id) {
			continue
		}
		if ts.baselineIDs[id] || ts.handled[id] || ts.inFlightAuto[id] {
			continue
		}
		if _, hasTentative := ts.tentativeDiskEdits[id]; hasTentative {
			if ts.isBlockedByTentativeDiskEditLocked(id, extractRawSummaryTitle(raw)) {
				continue
			}
		}
		if retryAt, backedOff := ts.failBackoff[id]; backedOff && now.Before(retryAt) {
			continue
		}
		if _, queued := ts.pendingAuto[id]; queued {
			continue
		}
		if candidateRaw == nil {
			candidateRaw = make(map[string]json.RawMessage)
		}
		candidateRaw[id] = raw
	}
	ts.mu.Unlock()
	if len(candidateRaw) == 0 {
		return
	}

	parsedEntries := decodeRawSummariesCached(candidateRaw, sigByID)
	if len(parsedEntries) == 0 {
		return
	}

	knownSubagents := make(map[string]struct{})
	for _, children := range snapshotSubagentLinks() {
		for _, cid := range children {
			knownSubagents[cid] = struct{}{}
		}
	}
	hierarchyMu.RLock()
	for id := range parsedEntries {
		if hm, ok := hierarchyCache[id]; ok && !hm.isStandaloneFork && (hm.parentID != "" || hm.depth > 0) {
			knownSubagents[id] = struct{}{}
		}
	}
	hierarchyMu.RUnlock()

	isCLIUpstream := p.isCLIUpstreamForVisibility()
	var eligible map[string]map[string]interface{}
	var needHierarchy map[string]map[string]interface{}
	for id, cs := range parsedEntries {
		if cs == nil || cs.data == nil || !cs.hasTitle || cs.isSubagent || cs.archived || cs.isHiddenAlways {
			continue
		}
		isNonSub := cs.isSideQuestion || isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(cs.data)
		if !isCLIUpstream && !isNonSub && !cs.isInteractivelyResumed && cs.isDefaultCLISession {
			continue
		}
		if _, isSub := knownSubagents[id]; isSub && !isNonSub {
			continue
		}
		hierarchyMu.RLock()
		hm, hasH := hierarchyCache[id]
		hierarchyMu.RUnlock()
		resumed := cs.isInteractivelyResumed || hm.interactivelyResumed
		if hasH && !isNonSub && !hm.isStandaloneFork && (hm.hasSubagentOrScript || (!resumed && hm.hiddenAlways) || (!isCLIUpstream && !resumed && hm.defaultCLIProject && cs.annProjectID == "" && (cs.metaProjectID == "" || cs.metaProjectID == defaultCLIProjectID))) {
			continue
		}
		if !isSummaryAfterEnabledAt(cs.data, enabledAt) {
			continue
		}
		if isRemoteControlMirrorSummary(cs.data) || p.IsRemoteControlCascade(id) {
			continue
		}
		if eligible == nil {
			eligible = make(map[string]map[string]interface{})
		}
		eligible[id] = cs.data
		if cs.parentID == "" {
			if needHierarchy == nil {
				needHierarchy = make(map[string]map[string]interface{})
			}
			needHierarchy[id] = shallowCopySummaryMap(cs.data)
		}
	}
	if len(eligible) == 0 {
		return
	}

	if len(needHierarchy) > 0 {
		annHomeCandidates := p.antigravityHomeCandidates()
		hCtx, hCancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		EnrichSummariesHierarchyForDB(hCtx, p.getAntigravityDBPathInDirs(annHomeCandidates), needHierarchy)
		hCancel()
		for id, enriched := range needHierarchy {
			if isSubagentTrajectoryMap(enriched, id) || isHiddenTrajectoryMapForMode(enriched, id, isCLIUpstream) {
				delete(eligible, id)
				continue
			}
			hierarchyMu.RLock()
			hm := hierarchyCache[id]
			hierarchyMu.RUnlock()
			isNonSub := isSideQuestionTrajectoryMap(enriched, id) || isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(enriched) || hm.isStandaloneFork
			resumed := isSummaryInteractivelyResumed(enriched) || hm.interactivelyResumed
			metaPID := summaryMetaProjectID(enriched)
			if !isNonSub && (hm.hasSubagentOrScript || (!resumed && hm.hiddenAlways) || (!isCLIUpstream && !resumed && hm.defaultCLIProject && summaryAnnotationProjectID(enriched) == "" && (metaPID == "" || metaPID == defaultCLIProjectID))) {
				delete(eligible, id)
			}
		}
		if len(eligible) == 0 {
			return
		}
	}

	p.maybeAutoTranslateSummaries(eligible, nil)
}

// maybeAutoTranslateWatcherSummaries serves as a background fallback for Watcher scans
// (covering older Antigravity builds without JetboxSubscribeToSummaries and GAT-reconciled updates).
func (p *Proxy) maybeAutoTranslateWatcherSummaries(summaries map[string]map[string]interface{}, archivedIDs, sideQuestionIDs map[string]bool) {
	if p == nil || len(summaries) == 0 {
		return
	}
	prefs := p.AIAssistPrefs()
	if !prefs.TitleTranslateEnabled {
		return
	}
	targetLang, _ := normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)
	if isEnglishLangTag(targetLang) || !p.IsTranslationAvailable() {
		return
	}
	enabledAt, ok := parseSummaryTimestamp(prefs.TitleTranslateEnabledAt)
	if !ok {
		return
	}

	now := time.Now()
	ts := &p.titleTranslator
	ts.mu.Lock()
	if ts.closed {
		ts.mu.Unlock()
		return
	}
	ts.ensureInitLocked()
	var postEnableIDs []string
	for id, s := range summaries {
		if s == nil || archivedIDs[id] {
			continue
		}
		if !cascadeIDRe.MatchString(id) || IsCascadeDeletedOrEvicted(id) {
			continue
		}
		if ts.baselineIDs[id] || ts.handled[id] || ts.inFlightAuto[id] {
			continue
		}
		if _, hasTentative := ts.tentativeDiskEdits[id]; hasTentative {
			upstreamSummary, _ := s["summary"].(string)
			if ts.isBlockedByTentativeDiskEditLocked(id, upstreamSummary) {
				continue
			}
		}
		if retryAt, backedOff := ts.failBackoff[id]; backedOff && now.Before(retryAt) {
			continue
		}
		if _, queued := ts.pendingAuto[id]; queued {
			continue
		}
		if !isSummaryAfterEnabledAt(s, enabledAt) {
			continue
		}
		postEnableIDs = append(postEnableIDs, id)
	}
	ts.mu.Unlock()
	if len(postEnableIDs) == 0 {
		return
	}

	var eligible map[string]map[string]interface{}
	for _, id := range postEnableIDs {
		s := summaries[id]
		if s == nil || isRemoteControlMirrorSummary(s) || p.IsRemoteControlCascade(id) {
			continue
		}
		if eligible == nil {
			eligible = make(map[string]map[string]interface{}, len(postEnableIDs))
		}
		eligible[id] = s
	}
	if len(eligible) == 0 {
		return
	}
	sideParentByID, sideTitleByID := collectSideQuestionRelationsFromSummaries(summaries)
	p.maybeAutoTranslateSummariesWithSideHints(eligible, nil, sideParentByID, sideTitleByID)
}

func (p *Proxy) drainAutoTitleQueue() {
	ts := &p.titleTranslator
	ts.mu.Lock()
	ts.ensureInitLocked()
	if ts.closed || ts.autoRunning || len(ts.pendingAuto) == 0 {
		ts.mu.Unlock()
		return
	}
	ts.autoRunning = true
	ts.wg.Add(1)
	baseCtx := ts.baseContextLocked()
	ts.mu.Unlock()

	defer func() {
		ts.mu.Lock()
		ts.autoRunning = false
		ts.mu.Unlock()
		ts.wg.Done()
	}()

	for {
		if baseCtx.Err() != nil {
			return
		}
		snap := p.translationSnapshot()
		targetLang, targetLangName := normalizeTitleTargetLang(snap.lang, snap.langName)
		available := snap.titleEnabled && !isEnglishLangTag(targetLang) && p.IsTranslationAvailable()

		ts.mu.Lock()
		if ts.closed || len(ts.pendingAuto) == 0 {
			ts.mu.Unlock()
			return
		}
		if !available {
			ts.pendingAuto = make(map[string]titleCandidate)
			ts.mu.Unlock()
			return
		}
		// 出队时按当前生效的目标语言重新过滤，避免防抖期间切换语言后仍按旧语言写回。
		batch := make([]titleCandidate, 0, len(ts.pendingAuto))
		for id, c := range ts.pendingAuto {
			if ts.handled[id] {
				delete(ts.pendingAuto, id)
				continue
			}
			if _, tentative := ts.tentativeDiskEdits[id]; tentative {
				delete(ts.pendingAuto, id)
				continue
			}
			if !titleNeedsTranslation(c.SourceTitle, targetLang) {
				delete(ts.pendingAuto, id)
				continue
			}
			batch = append(batch, c)
		}
		if len(batch) == 0 {
			ts.mu.Unlock()
			return
		}
		sort.Slice(batch, func(i, j int) bool {
			return batch[i].LastModTime.After(batch[j].LastModTime)
		})
		if len(batch) > titleTranslateBatchSize {
			batch = batch[:titleTranslateBatchSize]
		}
		for _, c := range batch {
			delete(ts.pendingAuto, c.CascadeID)
			ts.inFlightAuto[c.CascadeID] = true
		}
		ts.mu.Unlock()

		var (
			translated int
			err        error
		)
		func() {
			defer func() {
				ts.mu.Lock()
				for _, c := range batch {
					delete(ts.inFlightAuto, c.CascadeID)
				}
				ts.mu.Unlock()
			}()
			ctx, cancel := context.WithTimeout(baseCtx, titleTranslateBatchTimeout)
			defer cancel()
			translated, _, err = p.translateAndApplyCandidatesWithSnapshot(ctx, batch, targetLang, targetLangName, snap)
		}()

		ts.mu.Lock()
		closed := ts.closed
		hasMore := !closed && len(ts.pendingAuto) > 0
		ts.mu.Unlock()

		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("[TitleTranslate] Auto-translate batch failed", "err", err)
		}
		if translated > 0 && !closed {
			p.invalidateAllTrajectories()
		}
		if !hasMore {
			return
		}
	}
}

func buildBatchTitleTranslatePrompt(items []titleCandidate, targetLang, targetLangName string) string {
	type promptItem struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	arr := make([]promptItem, len(items))
	for i, it := range items {
		arr[i] = promptItem{
			ID:    strconv.Itoa(i + 1),
			Title: redactSensitiveForAI(it.SourceTitle),
		}
	}
	rawJSON, _ := json.Marshal(arr)
	return fmt.Sprintf(`You are a precise UI translator. Translate EVERY conversation title in the Input JSON into concise, natural %s (%s).
Rules:
- You MUST translate all non-%s words into %s. Do NOT leave English titles untranslated.
- Keep only specific proper nouns, product/project names, acronyms, and technical terms as-is (e.g. Antigravity, Multigravity, iOS, Android, Xcode, Git, Docker, RPC, API, CLI).
- Only return a title unchanged if it is ALREADY written in %s.
- Keep each translated title concise and clean for a chat sidebar list (no trailing period, no quotes).
- Return ONLY a valid JSON object mapping each id string to its translated title. No markdown code fences, no commentary.

Input JSON:
%s`, targetLangName, targetLang, targetLangName, targetLangName, targetLangName, string(rawJSON))
}

func buildSingleTitleTranslatePrompt(title, targetLang, targetLangName string) string {
	return fmt.Sprintf(`You are a precise UI translator. Translate this conversation title into concise, natural %s (%s).
Rules:
- You MUST translate all non-%s words into %s. Do NOT leave English titles untranslated.
- Keep only specific proper nouns, product/project names, acronyms, and technical terms as-is (e.g. Antigravity, Multigravity, iOS, Android, Xcode, Git, RPC, API).
- Only return the title unchanged if it is ALREADY written in %s.
- Output ONLY the translated title with no quotes, no markdown, no trailing period, and no explanation.

Title: %s`, targetLangName, targetLang, targetLangName, targetLangName, targetLangName, redactSensitiveForAI(title))
}

func cleanTranslatedTitleOutput(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	if strings.Contains(s, "<ADDITIONAL_METADATA>") || strings.Contains(s, "<USER_SETTINGS_CHANGE>") {
		s = xmlMetaRegex.ReplaceAllString(s, "")
		s = strings.TrimSpace(s)
	}
	if strings.IndexByte(s, '<') >= 0 {
		s = xmlTagRegex.ReplaceAllString(s, "")
		s = strings.TrimSpace(s)
	}
	s = reControlChars.ReplaceAllString(s, " ")
	for _, line := range strings.Split(s, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			s = trimmed
			break
		}
	}
	s = strings.Trim(s, "\"'`「」『』«»“”")
	s = strings.TrimRight(s, "。.")
	s = strings.TrimSpace(s)
	if isUntitledPlaceholderTitle(s) || utf8.RuneCountInString(s) > maxTranslatedTitleRunes {
		return ""
	}
	return s
}

func parseBatchTitleJSON(raw string) (map[string]string, error) {
	cleaned := stripOuterMarkdownFence(strings.TrimSpace(raw))
	if cleaned == "" {
		return nil, fmt.Errorf("empty response")
	}

	// 1. Standard JSON object {"1": "...", "2": "..."}
	if idx := strings.IndexByte(cleaned, '{'); idx >= 0 {
		if end := strings.LastIndexByte(cleaned, '}'); end > idx {
			objCandidate := cleaned[idx : end+1]
			var out map[string]string
			if err := json.Unmarshal([]byte(objCandidate), &out); err == nil && len(out) > 0 {
				return out, nil
			}
			// 2. Comma/newline-separated objects emitted by local MT models: {"1":"..."},{"2":"..."}
			wrapped := "[" + strings.ReplaceAll(objCandidate, "}\n{", "},{") + "]"
			var objList []map[string]interface{}
			if err2 := json.Unmarshal([]byte(wrapped), &objList); err2 == nil && len(objList) > 0 {
				merged := make(map[string]string, len(objList))
				for pos, m := range objList {
					if idVal, hasID := m["id"]; hasID {
						if txtVal, hasTxt := m["text"]; hasTxt {
							merged[fmt.Sprintf("%v", idVal)] = fmt.Sprintf("%v", txtVal)
							continue
						}
					}
					if iVal, hasI := m["i"]; hasI {
						if tVal, hasT := m["t"]; hasT {
							if idxNum, nErr := strconv.Atoi(fmt.Sprintf("%v", iVal)); nErr == nil {
								merged[strconv.Itoa(idxNum+1)] = fmt.Sprintf("%v", tVal)
								continue
							}
						}
					}
					for k, v := range m {
						if sVal, ok := v.(string); ok && strings.TrimSpace(sVal) != "" {
							merged[k] = sVal
						}
					}
					_ = pos
				}
				if len(merged) > 0 {
					return merged, nil
				}
			}
		}
	}

	// 3. JSON array: either [{"id":"1","text":"..."}] or flat ["...", "..."]
	if idx := strings.IndexByte(cleaned, '['); idx >= 0 {
		if end := strings.LastIndexByte(cleaned, ']'); end > idx {
			arrSlice := cleaned[idx : end+1]
			var itemArr []struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			}
			if err := json.Unmarshal([]byte(arrSlice), &itemArr); err == nil && len(itemArr) > 0 {
				merged := make(map[string]string, len(itemArr))
				for pos, it := range itemArr {
					if strings.TrimSpace(it.Text) != "" {
						key := strings.TrimSpace(it.ID)
						if key == "" {
							key = strconv.Itoa(pos + 1)
						}
						merged[key] = it.Text
					}
				}
				if len(merged) > 0 {
					return merged, nil
				}
			}
			var strArr []string
			if err := json.Unmarshal([]byte(arrSlice), &strArr); err == nil && len(strArr) > 0 {
				merged := make(map[string]string, len(strArr))
				for pos, sVal := range strArr {
					if strings.TrimSpace(sVal) != "" {
						merged[strconv.Itoa(pos+1)] = sVal
					}
				}
				if len(merged) > 0 {
					return merged, nil
				}
			}
		}
	}

	return nil, fmt.Errorf("unparseable batch JSON")
}

func (p *Proxy) translateAndApplyCandidates(ctx context.Context, candidates []titleCandidate, targetLang, targetLangName string) (translated int, failed int, firstErr error) {
	return p.translateAndApplyCandidatesWithSnapshot(ctx, candidates, targetLang, targetLangName, p.translationSnapshot())
}

func (p *Proxy) translateAndApplyCandidatesWithSnapshot(ctx context.Context, candidates []titleCandidate, targetLang, targetLangName string, snap translationSnapshot) (translated int, failed int, firstErr error) {
	if len(candidates) == 0 {
		return 0, 0, nil
	}

	startedAt := time.Now()
	results := make(map[int]string, len(candidates))
	var primaryModel AIAssistModelInfo
	var totalUsage AIAssistTokenUsage
	llmCalls := 0
	var retryIndices []int
	batchParseFailed := false

	useMachine := snap.UsesMachineRoute(targetLang)
	if useMachine {
		texts := make([]string, len(candidates))
		for idx, candidate := range candidates {
			texts[idx] = candidate.SourceTitle
		}
		rows, err := p.translateMachine(ctx, snap.machineRouteSnapshot(targetLang), targetLang, texts)
		firstErr = err
		for idx, row := range rows {
			cleaned := finalizeMachineOutput(row, maxTranslatedTitleRunes, true)
			if isUntitledPlaceholderTitle(cleaned) {
				cleaned = ""
			}
			results[idx] = cleaned
		}
	} else if len(candidates) == 1 {
		prompt := buildSingleTitleTranslatePrompt(candidates[0].SourceTitle, targetLang, targetLangName)
		resp, usedModel, err := p.CallTranslationModelResponse(ctx, prompt, nil)
		primaryModel = usedModel
		llmCalls++
		totalUsage.Add(usedModel.Usage)
		if err != nil {
			if !errors.Is(err, context.Canceled) && snap.current(p) {
				p.markTitleBackoff(candidates[0].CascadeID)
			}
			return 0, 1, err
		}
		if cleaned := cleanTranslatedTitleOutput(resp); isTranslationAcceptable(candidates[0].SourceTitle, cleaned, targetLang) {
			results[0] = cleaned
		} else {
			retryIndices = append(retryIndices, 0)
		}
	} else {
		prompt := buildBatchTitleTranslatePrompt(candidates, targetLang, targetLangName)
		resp, usedModel, err := p.CallTranslationModelResponse(ctx, prompt, nil)
		primaryModel = usedModel
		llmCalls++
		totalUsage.Add(usedModel.Usage)
		if err != nil {
			if !errors.Is(err, context.Canceled) && snap.current(p) {
				for _, c := range candidates {
					p.markTitleBackoff(c.CascadeID)
				}
			}
			return 0, len(candidates), err
		}
		parsed, parseErr := parseBatchTitleJSON(resp)
		if parseErr != nil {
			batchParseFailed = true
			slog.Warn("[TitleTranslate] Batch JSON malformed, scheduling retry", "model", usedModel.ID, "count", len(candidates), "err", parseErr)
			for i := range candidates {
				retryIndices = append(retryIndices, i)
			}
		} else {
			for i, c := range candidates {
				key := strconv.Itoa(i + 1)
				if val, ok := parsed[key]; ok {
					if cleaned := cleanTranslatedTitleOutput(val); isTranslationAcceptable(c.SourceTitle, cleaned, targetLang) {
						results[i] = cleaned
						continue
					}
				}
				retryIndices = append(retryIndices, i)
			}
		}
	}

	// Retry any missing, malformed, or untranslated-echo items using a stronger fallback model.
	// On custom APIs (fbModel == nil), NEVER explode into 1-by-1 retries for items the same model
	// already returned cleanly in valid JSON; only recover up to 3 items when batch JSON itself failed.
	if len(retryIndices) > 0 && !useMachine && ctx.Err() == nil && snap.current(p) {
		fbModel := p.ResolveTranslationFallbackModel(ctx, primaryModel.Enum)
		if ctx.Err() == nil && (fbModel != nil || (batchParseFailed && len(candidates) > 1)) {
			fbName := primaryModel.ID
			if fbModel != nil {
				fbName = fbModel.ID
			}
			slog.Warn("[TitleTranslate] Primary model returned untranslated/incomplete items, retrying with fallback",
				"primary_model", primaryModel.ID, "fallback_model", fbName, "retry_count", len(retryIndices), "total", len(candidates))

			var singleRetryIndices []int
			if len(retryIndices) >= 2 && fbModel != nil {
				sub := make([]titleCandidate, len(retryIndices))
				for j, origIdx := range retryIndices {
					sub[j] = candidates[origIdx]
				}
				fbCtx, cancel := context.WithTimeout(ctx, titleTranslateBatchTimeout)
				fbResp, fbUsed, fbErr := p.CallTranslationModelResponse(fbCtx, buildBatchTitleTranslatePrompt(sub, targetLang, targetLangName), fbModel)
				cancel()
				llmCalls++
				totalUsage.Add(fbUsed.Usage)
				if fbErr == nil {
					if parsed, pErr := parseBatchTitleJSON(fbResp); pErr == nil {
						for j, origIdx := range retryIndices {
							if val, ok := parsed[strconv.Itoa(j+1)]; ok {
								if cleaned := cleanTranslatedTitleOutput(val); isTranslationAcceptable(candidates[origIdx].SourceTitle, cleaned, targetLang) {
									results[origIdx] = cleaned
									continue
								}
							}
							singleRetryIndices = append(singleRetryIndices, origIdx)
						}
					} else {
						singleRetryIndices = retryIndices
					}
				} else {
					if firstErr == nil {
						firstErr = fbErr
					}
					if !errors.Is(fbErr, ErrAIAssistRateLimited) && !errors.Is(fbErr, context.Canceled) && ctx.Err() == nil {
						singleRetryIndices = retryIndices
					}
				}
			} else {
				singleRetryIndices = retryIndices
			}

			// Cap single-item recovery calls to prevent 1->12 retry storms.
			const maxSingleTitleRetries = 3
			if len(singleRetryIndices) > maxSingleTitleRetries {
				singleRetryIndices = singleRetryIndices[:maxSingleTitleRetries]
			}
			for _, origIdx := range singleRetryIndices {
				if ctx.Err() != nil || !snap.current(p) {
					break
				}
				c := candidates[origIdx]
				sCtx, cancel := context.WithTimeout(ctx, titleTranslateSingleTimeout)
				oneResp, oneUsed, oneErr := p.CallTranslationModelResponse(sCtx, buildSingleTitleTranslatePrompt(c.SourceTitle, targetLang, targetLangName), fbModel)
				cancel()
				llmCalls++
				totalUsage.Add(oneUsed.Usage)
				if oneErr != nil {
					if firstErr == nil {
						firstErr = oneErr
					}
					if errors.Is(oneErr, ErrAIAssistRateLimited) || errors.Is(oneErr, context.Canceled) || ctx.Err() != nil {
						break
					}
					continue
				}
				if cleaned := cleanTranslatedTitleOutput(oneResp); isTranslationAcceptable(c.SourceTitle, cleaned, targetLang) {
					results[origIdx] = cleaned
				}
			}
		}
	}

	var samples []TranslationLogSample
	skippedNotFound := 0
	for i, c := range candidates {
		if ctx.Err() != nil {
			return translated, failed, ctx.Err()
		}
		if !snap.current(p) {
			return translated, failed, context.Canceled
		}
		newTitle, ok := results[i]
		if !ok || !isTranslationAcceptable(c.SourceTitle, newTitle, targetLang) {
			if snap.current(p) {
				p.markTitleBackoff(c.CascadeID)
			}
			failed++
			if len(samples) < translationLogMaxSamples {
				samples = append(samples, TranslationLogSample{Source: c.SourceTitle})
			}
			continue
		}
		applied, err := p.applyTranslatedTitle(ctx, c, newTitle, targetLang, snap)
		if err != nil {
			if errors.Is(err, errTitleTargetNotFound) {
				if snap.current(p) {
					p.markTitleHandled(c.CascadeID)
				}
				skippedNotFound++
				continue
			}
			if !errors.Is(err, context.Canceled) && snap.current(p) {
				p.markTitleBackoff(c.CascadeID)
			}
			failed++
			if firstErr == nil {
				firstErr = err
			}
			if len(samples) < translationLogMaxSamples {
				samples = append(samples, TranslationLogSample{Source: c.SourceTitle})
			}
			continue
		}
		if applied {
			translated++
			if len(samples) < translationLogMaxSamples {
				samples = append(samples, TranslationLogSample{Source: c.SourceTitle, Translated: newTitle})
			}
		}
	}
	if ctx.Err() != nil {
		return translated, failed, ctx.Err()
	}
	engMode, prov, mdl := snap.logMeta(primaryModel)
	logStatus := "ok"
	errStr := ""
	if translated == 0 && failed > 0 {
		logStatus = "error"
		if firstErr != nil {
			errStr = firstErr.Error()
		} else {
			errStr = "title translation failed or rejected"
		}
	}
	p.recordTranslationLog(TranslationLogEntry{
		Client:           "gateway",
		Module:           "gateway.title_auto",
		Category:         "title",
		Kind:             "title",
		TargetLang:       targetLang,
		EngineMode:       engMode,
		Provider:         prov,
		Model:            mdl,
		Status:           logStatus,
		Requested:        len(candidates),
		Translated:       translated,
		DurationMs:       time.Since(startedAt).Milliseconds(),
		LLMCalls:         llmCalls,
		PromptTokens:     totalUsage.PromptTokens,
		CompletionTokens: totalUsage.CompletionTokens,
		ReasoningTokens:  totalUsage.ReasoningTokens,
		CachedTokens:     totalUsage.CachedTokens,
		Error:            errStr,
		Samples:          samples,
	})
	slog.Info("[TitleTranslate] Auto-translate batch processed",
		"model", primaryModel.ID, "target_lang", targetLang,
		"candidates", len(candidates), "translated", translated, "failed", failed,
		"skipped_not_found", skippedNotFound, "retried", len(retryIndices))
	return translated, failed, firstErr
}

func (p *Proxy) markTitleBackoff(cascadeID string) {
	ts := &p.titleTranslator
	ts.mu.Lock()
	ts.ensureInitLocked()
	ts.setFailBackoffLocked(cascadeID, time.Now().Add(titleTranslateFailBackoff))
	ts.mu.Unlock()
}

func (p *Proxy) markTitleHandled(cascadeID string) {
	ts := &p.titleTranslator
	ts.mu.Lock()
	ts.ensureInitLocked()
	ts.markHandledLocked(cascadeID)
	delete(ts.failBackoff, cascadeID)
	ts.mu.Unlock()
}

func isTitleTargetNotFoundResponse(statusCode int, body []byte) bool {
	if statusCode < 400 {
		return false
	}
	if isUpstreamNotFoundResponse(statusCode, body) {
		return true
	}
	return strings.Contains(strings.ToLower(string(body)), "not found on disk")
}

func (p *Proxy) applyTranslatedTitle(ctx context.Context, cand titleCandidate, translatedTitle, targetLang string, snap translationSnapshot) (bool, error) {
	ts := &p.titleTranslator
	ts.mu.Lock()
	ts.ensureInitLocked()
	if ts.handled[cand.CascadeID] {
		ts.mu.Unlock()
		return false, nil
	}
	if _, tentative := ts.tentativeDiskEdits[cand.CascadeID]; tentative {
		ts.mu.Unlock()
		return false, nil
	}
	ts.mu.Unlock()

	didUpdateTitle := translatedTitle != cand.CurrentTitle && translatedTitle != ""
	if didUpdateTitle {
		if !snap.current(p) {
			return false, context.Canceled
		}
		if cand.IsSideQuestion {
			if err := p.writeUpstreamSideQuestionTitle(ctx, cand.CascadeID, cand.ParentCascadeID, translatedTitle); err != nil {
				return false, err
			}
		} else {
			if err := p.writeUpstreamConversationTitle(ctx, cand.CascadeID, translatedTitle); err != nil {
				return false, err
			}
		}
		// Warm liveTextTranslator cache so ApplyLiveSummaryTitleTranslationsForLang & trajectory
		// overlays get instant 0-cost cache hits without ever translating the same title twice.
		if targetLang != "" && strings.TrimSpace(cand.SourceTitle) != "" {
			lt := &p.liveTextTranslator
			lt.mu.Lock()
			if !snap.current(p) {
				lt.mu.Unlock()
				return false, context.Canceled
			}
			lt.putLocked(makeLiveTextCacheKey(liveTextKindStep, targetLang, cand.SourceTitle), translatedTitle)
			if alt := strings.TrimSpace(cand.AltSourceTitle); alt != "" && alt != cand.SourceTitle {
				lt.putLocked(makeLiveTextCacheKey(liveTextKindStep, targetLang, alt), translatedTitle)
			}
			lt.mu.Unlock()
		}
	}

	ts.mu.Lock()
	ts.ensureInitLocked()
	if !snap.current(p) {
		ts.mu.Unlock()
		return false, context.Canceled
	}
	ts.markHandledLocked(cand.CascadeID)
	delete(ts.failBackoff, cand.CascadeID)
	ts.mu.Unlock()
	return didUpdateTitle, nil
}

func (p *Proxy) writeUpstreamConversationTitle(ctx context.Context, cascadeID, title string) error {
	title = strings.TrimSpace(title)
	if cascadeID == "" || isUntitledPlaceholderTitle(title) {
		return fmt.Errorf("invalid cascadeId or title")
	}
	if p.titleWriteHook != nil {
		return p.titleWriteHook(ctx, cascadeID, title)
	}
	p.SuppressDesktopFocus(AntiReflectionDuration)
	rpcCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	raw, status, err := p.callUpstreamRPC(rpcCtx, "UpdateConversationAnnotations", map[string]interface{}{
		"cascadeIds":       []string{cascadeID},
		"annotations":      map[string]interface{}{"title": title},
		"mergeAnnotations": true,
	})
	if err != nil {
		return err
	}
	if status >= 400 {
		if isTitleTargetNotFoundResponse(status, raw) {
			return fmt.Errorf("%w: UpdateConversationAnnotations HTTP %d: %s", errTitleTargetNotFound, status, strings.TrimSpace(string(raw)))
		}
		return fmt.Errorf("UpdateConversationAnnotations HTTP %d: %s", status, strings.TrimSpace(string(raw)))
	}
	setCachedCascadeTitle(cascadeID, title)
	p.SuppressDesktopFocus(AntiReflectionDuration)
	writeAnnotationTitleInDir(p.resolveAnnotationWriteDirForCascade(cascadeID), cascadeID, title)
	if port, _ := p.ActiveUpstream(); port > 0 {
		p.summariesHub.PatchEntryTitle(port, cascadeID, title)
	}
	MarkCascadeMutated(cascadeID, 4*time.Second)
	return nil
}

func (p *Proxy) findParentForSideQuestion(sideID string) string {
	sideID = strings.TrimSpace(sideID)
	if sideID == "" || p == nil {
		return ""
	}
	if entry, ok := defaultBtwTracker.getSide(sideID); ok && strings.TrimSpace(entry.ParentCascadeID) != "" {
		return strings.TrimSpace(entry.ParentCascadeID)
	}
	var rawEntries map[string]json.RawMessage
	p.allTrajectories.mu.Lock()
	if len(p.allTrajectories.entries) > 0 {
		rawEntries = make(map[string]json.RawMessage, len(p.allTrajectories.entries))
		for k, v := range p.allTrajectories.entries {
			rawEntries[k] = v
		}
	}
	p.allTrajectories.mu.Unlock()
	if len(rawEntries) == 0 {
		if port, _ := p.ActiveUpstream(); port > 0 {
			if snap, ok := p.summariesHub.SnapshotEntries(port); ok {
				rawEntries = snap
			}
		}
	}
	for pid, raw := range rawEntries {
		if pid == sideID || len(raw) == 0 {
			continue
		}
		for _, linked := range extractSideQuestionIDsFromRawSummary(raw) {
			if linked == sideID {
				return pid
			}
		}
	}
	return ""
}

// writeUpstreamSideQuestionTitle writes a translated side-question title back both to the side
// cascade itself and (merged with existing sibling side questions) to its parent conversation's
// annotations.sideQuestionTitles so Antigravity Desktop tabs, Overview, and mobile clients stay in sync.
func (p *Proxy) writeUpstreamSideQuestionTitle(ctx context.Context, sideID, parentID, title string) error {
	sideID = strings.TrimSpace(sideID)
	parentID = strings.TrimSpace(parentID)
	title = strings.TrimSpace(title)
	if sideID == "" || isUntitledPlaceholderTitle(title) {
		return fmt.Errorf("invalid side cascadeId or title")
	}
	if err := p.writeUpstreamConversationTitle(ctx, sideID, title); err != nil {
		return err
	}
	if parentID == "" {
		parentID = p.findParentForSideQuestion(sideID)
	}
	if entry, ok := defaultBtwTracker.getSide(sideID); ok {
		entry.Title = title
		if entry.ParentCascadeID == "" && parentID != "" {
			entry.ParentCascadeID = parentID
		}
		defaultBtwTracker.record(entry)
	}
	if parentID == "" || parentID == sideID || IsDeletedCascade(sideID) || isKnownStandaloneCascade(sideID) {
		return nil
	}
	if p.sideQuestionTitleWriteHook != nil {
		if err := p.sideQuestionTitleWriteHook(ctx, parentID, sideID, title); err != nil {
			slog.Debug("[TitleTranslate] sideQuestionTitleWriteHook failed", "parent_id", shortCascadeID(parentID), "side_id", shortCascadeID(sideID), "err", err)
		}
		return nil
	}
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return nil
	}
	rpcCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	keepIDs, tmap := p.collectMergedParentSideQuestions(rpcCtx, parentID, "", nil)
	stillLinked := false
	for _, kid := range keepIDs {
		if kid == sideID {
			stillLinked = true
			break
		}
	}
	if !stillLinked {
		if _, inMap := tmap[sideID]; inMap {
			stillLinked = true
		}
	}
	if !stillLinked {
		return nil
	}
	if tmap == nil {
		tmap = make(map[string]string, 1)
	}
	tmap[sideID] = title
	p.SuppressDesktopFocus(AntiReflectionDuration)
	raw, status, err := p.callUpstreamRPC(rpcCtx, "UpdateConversationAnnotations", map[string]interface{}{
		"cascadeIds":       []string{parentID},
		"mergeAnnotations": true,
		"annotations": map[string]interface{}{
			"sideQuestionTitles": tmap,
		},
	})
	if err != nil || status >= 400 {
		slog.Debug("[TitleTranslate] sync parent sideQuestionTitles failed",
			"parent_id", shortCascadeID(parentID), "side_id", shortCascadeID(sideID),
			"status", status, "err", err, "body", strings.TrimSpace(string(raw)))
		return nil
	}
	p.SuppressDesktopFocus(AntiReflectionDuration)
	p.summariesHub.PatchEntrySideQuestionTitle(port, parentID, sideID, title)
	p.notifyStreamTouch(parentID)
	p.notifyStreamTouch(sideID)
	return nil
}
