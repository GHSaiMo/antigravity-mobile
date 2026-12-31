package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	nextPromptTimeout       = 12 * time.Second
	nextPromptMaxCacheSize  = 48
	nextPromptStaleCutoff   = 30 * time.Minute
	nextPromptMaxUserRunes  = 600
	nextPromptMaxAsstRunes  = 1200
	nextPromptAsstTailRunes = 420
	nextPromptMaxSugRunes   = 110
)

const (
	SuggestionSourceNative    = "native"
	SuggestionSourcePredicted = "predicted"
)

type nextPromptCacheEntry struct {
	TurnKey    string
	Suggestion string
	Source     string // SuggestionSourceNative or SuggestionSourcePredicted
	Abstained  bool
	UpdatedAt  time.Time
}

type nextPromptEngine struct {
	mu          sync.RWMutex
	cache       map[string]nextPromptCacheEntry
	inFlight    map[string]string // cascadeID -> turnKey currently predicting
	lastSkipLog map[string]string // cascadeID -> "turnKey:reason" for once-per-turn skip logging
}

var (
	reNextPromptAbstain   = regexp.MustCompile(`(?i)^(?:no_suggestion|none|n/a|null|empty|skip|\(none\)|无建议|留空|なし|없음|제안 없음|aucune suggestion|keine vorschläge|sin sugerencias|öneri yok|yok|nessun suggerimento|brak sugestii|brak propozycji|لا يوجد اقتراح|بلا اقتراح|لا اقتراحات|немає пропозицій|без пропозицій|אין הצעה|אין הצעות|tiada cadangan)$`)
	reNextPromptFiller    = regexp.MustCompile(`(?i)^(?:继续|继续吧|请继续|好的|好|行|收到|谢谢|感谢|明白|没问题|ok|okay|continue|go ahead|proceed|thanks|thank you|looks good|sounds good|yes|no|done|got it|はい|了解|ありがとう|続けて|続行|네|알겠어요|감사합니다|계속|계속해|진행해|merci|d'accord|continuer|continuez|oui|non|danke|weiter|verstanden|ja|nein|gracias|vale|continuar|sí|entendido|devam|devam et|tamam|olur|anladım|teşekkürler|teşekkür ederim|sağ ol|evet|hayır|grazie|va bene|continua|procedi|capito|sì|perfetto|dziękuję|dzięki|dobrze|kontynuuj|dalej|rozumiem|tak|nie|حسناً|حسنا|تمام|ممتاز|استمر|واصل|تابع|شكراً|شكرا|نعم|لا|فهمت|موافق|дякую|добре|гаразд|продовжуй|продовжуйте|зрозуміло|так|ні|תודה|בסדר|אוקיי|המשך|תמשיך|הבנתי|כן|לא|מעולה|terima kasih|baik|okey|teruskan|faham|ya|tidak)\s*[。.!！?？؟]*$`)
	reNextPromptBullet    = regexp.MustCompile(`^[-*•\d.)]+\s+`)
	reTaskMdLine          = regexp.MustCompile(`^\s*[-*]\s*\[( |x|X|/)\]\s+(.+?)\s*$`)
	reBGNotifPrefix       = regexp.MustCompile(`(?i)^(?:\[(?:后台任务|cron|scheduled|background|system|notification|timer)\]|<system_message>|<task-notification>)`)
	rePunctNorm           = regexp.MustCompile(`[\s，。,.!！?？、:;：；"'` + "`" + `()（）\[\]]+`)
	reNextPromptCodeBlock = regexp.MustCompile("(?s)```.*?```")
	reNextPromptInline    = regexp.MustCompile("`[^`\\n]+`")
	reNextPromptURL       = regexp.MustCompile(`https?://[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+`)
	reNextPromptASCIIPath = regexp.MustCompile(`(?:~|\.\.?|/)?[A-Za-z0-9_.+-]+(?:/[A-Za-z0-9_.@+-]+)+|[A-Za-z]:\\[A-Za-z0-9_.@\\+-]+|[A-Za-z0-9_.+-]+(?:\\[A-Za-z0-9_.@+-]+)+`)
	reNextPromptCodeToken = regexp.MustCompile(`\b(?:[A-Za-z0-9]+(?:_[A-Za-z0-9]+)+|[A-Za-z]*[a-z][A-Z][A-Za-z0-9]*|[A-Za-z0-9_-]+\.(?:go|swift|kt|kts|java|js|mjs|cjs|ts|tsx|jsx|py|rb|rs|json|yaml|yml|md|xcstrings|plist|pbxproj|sh|ps1|css|html|xml|sql|db|log|txt|env|toml|lock|gz|png|jpg|jpeg|mp4))\b`)
	reNextPromptLeak      = regexp.MustCompile(`(?i)(?:^(?:confirmed recent user goals|earlier trimmed turns|task checklist state|already completed \[x\]|in progress \[/\]|remaining pending \[ \]|last user request|last assistant reply tail|strict selection priority|strict abstention rules|hard constraints)(?:\s*:|\s*$)|\[(?:REAL_USER|ASSISTANT|TOOL_SUMMARY|VERIFICATION_EVIDENCE|BACKGROUND_NOTIFICATION)\])`)
)

func (e *nextPromptEngine) clearAll() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	ids := make([]string, 0, len(e.cache))
	for id := range e.cache {
		ids = append(ids, id)
	}
	e.cache = make(map[string]nextPromptCacheEntry)
	e.inFlight = make(map[string]string)
	e.lastSkipLog = make(map[string]string)
	return ids
}

func (e *nextPromptEngine) shouldLogSkip(cascadeID, turnKey, reason string) bool {
	if reason == "" || reason == "running" || reason == "nil_details" || reason == "native_suggestions_present" || reason == "too_few_messages" {
		return false
	}
	sig := turnKey + ":" + reason
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lastSkipLog == nil {
		e.lastSkipLog = make(map[string]string)
	}
	if e.lastSkipLog[cascadeID] == sig {
		return false
	}
	if len(e.lastSkipLog) >= nextPromptMaxCacheSize {
		e.lastSkipLog = make(map[string]string)
	}
	e.lastSkipLog[cascadeID] = sig
	return true
}

func (e *nextPromptEngine) get(cascadeID, turnKey string) (nextPromptCacheEntry, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.cache == nil {
		return nextPromptCacheEntry{}, false
	}
	entry, ok := e.cache[cascadeID]
	if !ok || entry.TurnKey != turnKey {
		return nextPromptCacheEntry{}, false
	}
	return entry, true
}

func (e *nextPromptEngine) signature(cascadeID string) string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.cache == nil {
		return ""
	}
	entry, ok := e.cache[cascadeID]
	if !ok || entry.Suggestion == "" {
		return ""
	}
	return entry.TurnKey + ":" + entry.Suggestion
}

func (e *nextPromptEngine) put(cascadeID string, entry nextPromptCacheEntry) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cache == nil {
		e.cache = make(map[string]nextPromptCacheEntry)
	}
	if len(e.cache) >= nextPromptMaxCacheSize {
		var oldestID string
		var oldestAt time.Time
		for k, v := range e.cache {
			if oldestID == "" || v.UpdatedAt.Before(oldestAt) {
				oldestID = k
				oldestAt = v.UpdatedAt
			}
		}
		if oldestID != "" {
			delete(e.cache, oldestID)
		}
	}
	e.cache[cascadeID] = entry
}

func (p *Proxy) clearAllNextPromptCache() {
	ids := p.nextPrompt.clearAll()
	for _, id := range ids {
		p.notifyStreamTouch(id)
	}
}

func (p *Proxy) nextPromptSignature(cascadeID string) string {
	if p == nil || !p.AIAssistPrefs().NextPromptEnabled {
		return ""
	}
	return p.nextPrompt.signature(cascadeID)
}

func computeNextPromptTurnKey(details *TrajectoryDetails) string {
	if details == nil {
		return ""
	}
	lastID := ""
	lastLen := 0
	if n := len(details.AllMessages); n > 0 {
		last := details.AllMessages[n-1]
		lastID = last.ID
		lastLen = len(last.Text)
	}
	return fmt.Sprintf("%d:%d:%s:%d", details.TotalSteps, len(details.AllMessages), lastID, lastLen)
}

type nextPromptChecklist struct {
	Completed  []string
	InProgress []string
	Pending    []string
}

func collectNextPromptChecklist(cascadeID string, details *TrajectoryDetails) nextPromptChecklist {
	var out nextPromptChecklist
	seen := make(map[string]bool)
	add := func(dst *[]string, text string) {
		t := redactSensitiveForAI(text)
		if t == "" {
			return
		}
		t = truncateRunesTail(t, 120)
		key := strings.ToLower(t)
		if seen[key] {
			return
		}
		seen[key] = true
		*dst = append(*dst, t)
	}

	// 1. Primary source: structured ActivePlan parsed from update_steps.
	if details != nil && details.ActivePlan != nil {
		for _, item := range details.ActivePlan.Items {
			switch item.Status {
			case "done", "skipped":
				add(&out.Completed, item.Title)
			case "in_progress":
				add(&out.InProgress, item.Title)
			case "pending", "failed":
				add(&out.Pending, item.Title)
			}
		}
	}

	// 2. Secondary source: read-only brain/<cascadeId>/task.md checkboxes.
	if cascadeID != "" && cascadeIDRe.MatchString(cascadeID) {
		if taskPath := resolveAntigravitySubPath("brain", cascadeID, "task.md"); taskPath != "" {
			if raw, err := readRegularFileLimitedNoFollow(taskPath, 256*1024); err == nil && len(raw) > 0 {
				for _, line := range strings.Split(string(raw), "\n") {
					m := reTaskMdLine.FindStringSubmatch(line)
					if len(m) != 3 {
						continue
					}
					switch strings.ToLower(m[1]) {
					case "x":
						add(&out.Completed, m[2])
					case "/":
						add(&out.InProgress, m[2])
					default:
						add(&out.Pending, m[2])
					}
				}
			}
		}
	}
	return out
}

func truncateRunesHeadAndTail(s string, maxRunes, tailRunes int) string {
	clean := redactSensitiveForAI(s)
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	if tailRunes > maxRunes/2 {
		tailRunes = maxRunes / 2
	}
	if tailRunes < 60 {
		tailRunes = 60
	}
	headRunes := maxRunes - tailRunes - 8
	if headRunes < 40 {
		headRunes = 40
	}
	return strings.TrimSpace(string(runes[:headRunes])) + "\n…[omitted]…\n" + strings.TrimSpace(string(runes[len(runes)-tailRunes:]))
}

func truncateRunesTail(s string, maxRunes int) string {
	clean := redactSensitiveForAI(s)
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	return "…" + strings.TrimSpace(string(runes[len(runes)-maxRunes:]))
}

const (
	tradChineseMarkers = "為這說個會裡點體開關題機無時還後與實當應經嗎麼產設對圖區統發處動畫顯示連線請確認測試"
	simpChineseMarkers = "为这说个会里点体开关题机无时还后与实当应经吗么产设对图区统发处动画显示连线请确认测试"
)

func isQuoteWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func matchingClosingQuote(open rune) (rune, bool) {
	switch open {
	case '"':
		return '"', true
	case '\'':
		return '\'', true
	case '“':
		return '”', true
	case '‘':
		return '’', true
	case '「':
		return '」', true
	case '『':
		return '』', true
	default:
		return 0, false
	}
}

// stripQuotedLiteralsForLangDetect removes single-line quoted snippets (e.g. a quoted foreign UI
// string inside an English bug report) when meaningful prose remains outside the quotes.
func stripQuotedLiteralsForLangDetect(s string) string {
	runes := []rune(s)
	n := len(runes)
	var out strings.Builder
	out.Grow(len(s))
	strippedAny := false
	for i := 0; i < n; i++ {
		r := runes[i]
		closeQ, ok := matchingClosingQuote(r)
		if ok {
			// Never treat an apostrophe/elision inside a word (e.g. "don't", "user's", "l'erreur") as an opening quote.
			if (r == '\'' || r == '‘') && i > 0 && isQuoteWordRune(runes[i-1]) {
				out.WriteRune(r)
				continue
			}
			closeIdx := -1
			for j := i + 1; j < n && runes[j] != '\n'; j++ {
				if runes[j] == closeQ {
					if (closeQ == '\'' || closeQ == '’') && j+1 < n && isQuoteWordRune(runes[j+1]) && j > i+1 && isQuoteWordRune(runes[j-1]) {
						continue
					}
					closeIdx = j
					break
				}
			}
			if closeIdx > i+1 {
				out.WriteByte(' ')
				i = closeIdx
				strippedAny = true
				continue
			}
		}
		out.WriteRune(r)
	}
	if !strippedAny {
		return s
	}
	candidate := out.String()
	c := countScripts(candidate)
	if c.latin >= 3 || c.han >= 1 || c.kana >= 1 || c.hangul >= 1 || c.cyrillic >= 2 || c.arabic >= 2 || c.thai >= 2 || c.hebrew >= 2 {
		return candidate
	}
	return s
}

func extractProseForPromptLangDetect(text string) string {
	s := reNextPromptCodeBlock.ReplaceAllString(text, " ")
	s = reNextPromptInline.ReplaceAllString(s, " ")
	s = reNextPromptURL.ReplaceAllString(s, " ")
	s = reNextPromptASCIIPath.ReplaceAllString(s, " ")
	s = reNextPromptCodeToken.ReplaceAllString(s, " ")
	return stripQuotedLiteralsForLangDetect(s)
}

// detectPromptLanguageLabel identifies non-Latin conversation languages from text.
// Returns "" for Latin-script languages (English, French, German, Spanish, Portuguese, ...)
// or mixed messages dominated by Latin prose so the model mirrors the exact language of the
// user's messages instead of wrongly forcing a non-Latin language from quoted snippets.
func detectPromptLanguageLabel(text string) string {
	prose := extractProseForPromptLangDetect(text)
	c := countScripts(prose)
	if c.kana >= 2 && (c.kana+c.han)*2 >= c.latin {
		return "Japanese"
	}
	if c.hangul >= 2 && c.hangul*2 >= c.latin {
		return "Korean"
	}
	if (c.han >= 2 || (c.han == 1 && c.latin == 0)) && c.han*2 >= c.latin {
		var trad, simp int
		for _, r := range prose {
			if strings.ContainsRune(tradChineseMarkers, r) {
				trad++
			} else if strings.ContainsRune(simpChineseMarkers, r) {
				simp++
			}
		}
		if trad > simp {
			return "Traditional Chinese"
		}
		return "Simplified Chinese"
	}
	if c.cyrillic >= 3 && c.cyrillic >= c.latin {
		return "Cyrillic (matching the user's exact language)"
	}
	if c.arabic >= 3 && c.arabic >= c.latin {
		return "Arabic"
	}
	if c.thai >= 3 && c.thai >= c.latin {
		return "Thai"
	}
	if c.hebrew >= 3 && c.hebrew >= c.latin {
		return "Hebrew"
	}
	return ""
}

// detectPromptLanguageFromTexts weights the latest user turn first, but falls back to earlier
// recent user turns when the latest turn is a short code/CLI command (e.g. "git status", "/compact").
func detectPromptLanguageFromTexts(lastUser string, userTexts []string, lastAssistant string) string {
	if label := detectPromptLanguageLabel(lastUser); label != "" {
		return label
	}
	trimmedLast := strings.TrimSpace(lastUser)
	// When the last user turn is empty, a slash command, or very short ASCII/CLI text,
	// inspect recent prior user messages before assuming Latin script.
	if trimmedLast == "" || strings.HasPrefix(trimmedLast, "/") || utf8.RuneCountInString(trimmedLast) <= 28 {
		for i := len(userTexts) - 1; i >= 0; i-- {
			if label := detectPromptLanguageLabel(userTexts[i]); label != "" {
				return label
			}
		}
	}
	if trimmedLast == "" {
		return detectPromptLanguageLabel(lastAssistant)
	}
	return ""
}

func isBackgroundNotificationMessage(text string) bool {
	t := strings.TrimSpace(text)
	return t == "" || reBGNotifPrefix.MatchString(t)
}

func isNextPromptSessionStale(rawResp *upstreamTrajectoryResp) bool {
	if rawResp == nil {
		return false
	}
	lastAct := extractLastActivityAt(rawResp.Trajectory.Steps)
	if lastAct == "" {
		return false
	}
	if parsed, err := time.Parse(time.RFC3339Nano, lastAct); err == nil {
		return time.Since(parsed) > nextPromptStaleCutoff
	}
	if parsed, err := time.Parse(time.RFC3339, lastAct); err == nil {
		return time.Since(parsed) > nextPromptStaleCutoff
	}
	return false
}

// shouldSkipNextPromptState checks turn/session state gates that must suppress
// both cached and newly scheduled predictions (e.g. running, error, proceed, interaction).
func shouldSkipNextPromptState(details *TrajectoryDetails) (bool, string) {
	if details == nil {
		return true, "nil_details"
	}
	if len(details.SuggestedResponses) > 0 {
		return true, "native_suggestions_present"
	}
	if details.Status == "CASCADE_RUN_STATUS_RUNNING" || details.HasRunningSubagents || hasActiveStepInCurrentTurn(details.Steps, LastUserInputIndex(details.Steps)) {
		return true, "running"
	}
	if details.HasError {
		return true, "has_error"
	}
	if details.CanProceed {
		return true, "can_proceed"
	}
	if details.PendingInteraction != nil {
		return true, "pending_interaction"
	}
	if len(details.QueuedMessages) > 0 {
		return true, "queued_messages"
	}
	if details.ParentConversation != "" {
		return true, "subagent"
	}
	if details.BranchOrigin != nil && details.BranchOrigin.IsSideQuestion {
		return true, "side_question"
	}
	if len(details.AllMessages) < 2 {
		return true, "too_few_messages"
	}

	// Verify last message is a completed assistant reply, and there is a real non-background user message.
	lastMsg := details.AllMessages[len(details.AllMessages)-1]
	if lastMsg.Role != "agent" && lastMsg.Role != "assistant" {
		return true, "last_not_assistant"
	}
	if strings.TrimSpace(lastMsg.Text) == "" {
		return true, "empty_assistant_reply"
	}

	// Check last user message is real (not a cron/background notification).
	var lastUserText string
	for i := len(details.AllMessages) - 2; i >= 0; i-- {
		m := details.AllMessages[i]
		if m.Role == "user" {
			lastUserText = strings.TrimSpace(m.Text)
			break
		}
	}
	if isBackgroundNotificationMessage(lastUserText) {
		return true, "background_or_missing_user"
	}
	return false, ""
}

func shouldSkipNextPromptPrediction(details *TrajectoryDetails, rawResp *upstreamTrajectoryResp) (bool, string) {
	if skip, reason := shouldSkipNextPromptState(details); skip {
		return true, reason
	}
	// Check staleness: avoid spending calls when browsing old historical sessions.
	if isNextPromptSessionStale(rawResp) {
		return true, "stale_session"
	}
	return false, ""
}

func buildNextPromptInput(cascadeID string, details *TrajectoryDetails) (string, nextPromptChecklist) {
	checklist := collectNextPromptChecklist(cascadeID, details)

	var userTexts []string
	var lastUser string
	var lastAssistant CascadeMessageItem
	msgs := details.AllMessages
	startIdx := len(msgs) - 8
	if startIdx < 0 {
		startIdx = 0
	}
	window := msgs[startIdx:]
	for _, m := range window {
		if m.Role == "user" && !isBackgroundNotificationMessage(m.Text) {
			userTexts = append(userTexts, m.Text)
			lastUser = m.Text
		} else if m.Role == "agent" || m.Role == "assistant" {
			lastAssistant = m
		}
	}

	langLabel := detectPromptLanguageFromTexts(lastUser, userTexts, lastAssistant.Text)

	maxHint := "max 65 characters"
	switch langLabel {
	case "Simplified Chinese", "Traditional Chinese", "Japanese":
		maxHint = "max 26 characters"
	case "Korean":
		maxHint = "max 36 characters"
	}

	var sb strings.Builder
	sb.WriteString("You predict the single most likely next short message the USER will type into a mobile chat box after a completed assistant turn.\n")
	if langLabel != "" {
		sb.WriteString(fmt.Sprintf("Output language MUST match the user's language (%s) in a concise, natural, direct tone.\n", langLabel))
	} else {
		sb.WriteString("Output language MUST match the exact language of the user's messages above (e.g. English, Turkish, French, German, Spanish, Portuguese, Italian, Polish, Arabic, Ukrainian, Hebrew, Malay — do NOT switch languages) in a concise, natural, direct tone.\n")
	}
	sb.WriteString("Strict selection priority:\n")
	sb.WriteString("1. First priority: the smallest concrete next step the user explicitly asked for in recent goals or remaining pending task items that has NOT been done yet.\n")
	sb.WriteString("2. Second priority: a concrete verification, test run, or follow-up check strictly grounded in current task evidence and not yet completed.\n")
	sb.WriteString("3. Third priority: a natural user answer to a question in the assistant reply ONLY when earlier user goals already provide clear clues.\n")
	sb.WriteString("Strict abstention rules (output ONLY the exact token NO_SUGGESTION in all these cases):\n")
	sb.WriteString("- The task and user goals are already verified/complete with no remaining pending items.\n")
	sb.WriteString("- The assistant asks an open-ended question or offers choices (e.g. A vs B) where the user gave no prior preference.\n")
	sb.WriteString("- Predicting would guess unstated requirements, expand scope, or produce generic filler like \"continue\", \"ok\", \"thanks\", \"继续\", or \"好的\".\n")
	sb.WriteString("Hard constraints:\n")
	sb.WriteString(fmt.Sprintf("- Output ONLY ONE short, directly sendable user-voiced sentence (%s, no quotes, no bullets, no markdown), OR the exact token NO_SUGGESTION.\n", maxHint))
	sb.WriteString("- Never repeat items already marked completed [x].\n\n")

	if len(userTexts) > 0 {
		goalStart := len(userTexts) - 3
		if goalStart < 0 {
			goalStart = 0
		}
		sb.WriteString("Confirmed recent user goals:\n")
		for _, g := range userTexts[goalStart:] {
			sb.WriteString("- ")
			sb.WriteString(truncateRunesHeadAndTail(g, 240, 100))
			sb.WriteByte('\n')
		}
		sb.WriteByte('\n')
	}

	if len(checklist.Completed) > 0 || len(checklist.InProgress) > 0 || len(checklist.Pending) > 0 {
		sb.WriteString("Task checklist state:\n")
		if len(checklist.Completed) > 0 {
			sb.WriteString("Already completed [x] (DO NOT suggest again): ")
			sb.WriteString(strings.Join(checklist.Completed, "; "))
			sb.WriteByte('\n')
		}
		if len(checklist.InProgress) > 0 {
			sb.WriteString("In progress [/]: ")
			sb.WriteString(strings.Join(checklist.InProgress, "; "))
			sb.WriteByte('\n')
		}
		if len(checklist.Pending) > 0 {
			sb.WriteString("Remaining pending [ ]: ")
			sb.WriteString(strings.Join(checklist.Pending, "; "))
			sb.WriteByte('\n')
		}
		sb.WriteByte('\n')
	}

	if len(window) > 2 {
		sb.WriteString("Earlier trimmed turns:\n")
		for _, m := range window[:len(window)-2] {
			tag := "[ASSISTANT]"
			if m.Role == "user" {
				if isBackgroundNotificationMessage(m.Text) {
					tag = "[BACKGROUND_NOTIFICATION]"
				} else {
					tag = "[REAL_USER]"
				}
			}
			sb.WriteString(tag)
			sb.WriteByte(' ')
			sb.WriteString(truncateRunesHeadAndTail(m.Text, 200, 80))
			sb.WriteByte('\n')
		}
		sb.WriteByte('\n')
	}

	sb.WriteString("[REAL_USER] Last user request:\n")
	sb.WriteString(truncateRunesTail(lastUser, nextPromptMaxUserRunes))
	sb.WriteString("\n\n")

	if len(lastAssistant.ToolDetails) > 0 {
		var toolLines []string
		startTool := len(lastAssistant.ToolDetails) - 6
		if startTool < 0 {
			startTool = 0
		}
		for _, td := range lastAssistant.ToolDetails[startTool:] {
			line := strings.TrimSpace(td.Name)
			if td.Summary != "" {
				line += ": " + truncateRunesTail(td.Summary, 100)
			}
			if td.Status != "" && strings.Contains(strings.ToLower(td.Status), "error") {
				line += " [ERROR]"
			}
			if line != "" {
				toolLines = append(toolLines, line)
			}
		}
		if len(toolLines) > 0 {
			sb.WriteString("[TOOL_SUMMARY]\n")
			sb.WriteString(strings.Join(toolLines, "\n"))
			sb.WriteString("\n\n")
		}
	}

	if evidence := collectNextPromptVerificationEvidence(window); evidence != "" {
		sb.WriteString("[VERIFICATION_EVIDENCE]\n")
		sb.WriteString(evidence)
		sb.WriteString("\n\n")
	}

	sb.WriteString("[ASSISTANT] Last assistant reply tail:\n")
	sb.WriteString(truncateRunesHeadAndTail(lastAssistant.Text, nextPromptMaxAsstRunes, nextPromptAsstTailRunes))

	return sb.String(), checklist
}

// collectNextPromptVerificationEvidence extracts bounded, redacted terminal/test verification
// evidence (command, exit code, output tail) from the latest turn so next-prompt prediction knows
// whether builds/tests passed or failed without repeating completed checks.
func collectNextPromptVerificationEvidence(window []CascadeMessageItem) string {
	var parts []string
	// Walk backwards through recent messages since the last user prompt.
	for i := len(window) - 1; i >= 0; i-- {
		m := window[i]
		if m.Role == "user" && !isBackgroundNotificationMessage(m.Text) {
			break
		}
		for j := len(m.ToolDetails) - 1; j >= 0 && len(parts) < 3; j-- {
			td := m.ToolDetails[j]
			if td.Command == "" && td.ExitCode == nil && td.ErrorText == "" {
				continue
			}
			var seg strings.Builder
			cmd := strings.TrimSpace(redactSensitiveForAI(td.Command))
			if cmd == "" {
				cmd = strings.TrimSpace(td.Name)
			}
			seg.WriteString(truncateRunesTail(cmd, 90))
			if td.ExitCode != nil {
				seg.WriteString(fmt.Sprintf(" (exit=%d)", *td.ExitCode))
			} else if td.Status != "" {
				seg.WriteString(" (" + td.Status + ")")
			}
			outTail := strings.TrimSpace(td.ErrorText)
			if outTail == "" {
				outTail = strings.TrimSpace(td.Output)
			}
			if outTail != "" {
				seg.WriteString(": ")
				seg.WriteString(truncateRunesTail(strings.ReplaceAll(outTail, "\n", " "), 120))
			}
			parts = append(parts, seg.String())
		}
	}
	if len(parts) == 0 {
		return ""
	}
	// Reverse back to chronological order.
	for l, r := 0, len(parts)-1; l < r; l, r = l+1, r-1 {
		parts[l], parts[r] = parts[r], parts[l]
	}
	return truncateRunesTail(strings.Join(parts, "\n"), 360)
}

func isASCIILetterRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isLatin1SuppLetterRune(r rune) bool {
	return r >= 0x00C0 && r <= 0x00FF && unicode.IsLetter(r)
}

// detectGarbledNextPromptSuggestion catches corrupted decoding / token-collapse outputs
// (e.g. U+FFFD replacement runes, control/PUA chars, rare-plane mojibake, repeated-token loops,
// CJK+Latin-1 mojibake, or leaked internal prompt headers) before they can reach iOS/Web chips.
func detectGarbledNextPromptSuggestion(s string) (bool, string) {
	if s == "" {
		return false, ""
	}
	if !utf8.ValidString(s) || strings.ContainsRune(s, utf8.RuneError) {
		return true, "replacement_char"
	}
	if reNextPromptLeak.MatchString(s) {
		return true, "prompt_leak"
	}

	var hanCount, latin1SuppCount, rarePlaneCount int
	var suspiciousLatin1 bool
	runes := []rune(s)
	for i, r := range runes {
		if r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Co, r)) {
			return true, "control_or_pua"
		}
		if r >= 0x20000 && r <= 0x3FFFF {
			rarePlaneCount++
			if rarePlaneCount >= 2 {
				return true, "rare_plane_mojibake"
			}
		}
		if unicode.Is(unicode.Han, r) {
			hanCount++
		} else if isLatin1SuppLetterRune(r) {
			latin1SuppCount++
			if !suspiciousLatin1 {
				prevASCII := i > 0 && isASCIILetterRune(runes[i-1])
				nextASCII := i+1 < len(runes) && isASCIILetterRune(runes[i+1])
				adjHanOrLatin1 := (i > 0 && (unicode.Is(unicode.Han, runes[i-1]) || isLatin1SuppLetterRune(runes[i-1]))) ||
					(i+1 < len(runes) && (unicode.Is(unicode.Han, runes[i+1]) || isLatin1SuppLetterRune(runes[i+1])))
				if adjHanOrLatin1 || (!prevASCII && !nextASCII) {
					suspiciousLatin1 = true
				}
			}
		}
	}
	if hanCount > 0 && (latin1SuppCount >= 3 || (latin1SuppCount >= 2 && suspiciousLatin1)) {
		return true, "mojibake_latin1"
	}

	if hasCollapsedTokenRepetition(runes) {
		return true, "repeated_token_collapse"
	}
	return false, ""
}

// hasCollapsedTokenRepetition reports whether any short non-trivial token (2..10 runes)
// repeats contiguously >=4 times (e.g. "_Wà__Wà__Wà__Wà_" or "BT@BT@BT@BT@").
func hasCollapsedTokenRepetition(runes []rune) bool {
	const maxCollapsedScanRunes = 512
	if len(runes) > maxCollapsedScanRunes {
		runes = runes[:maxCollapsedScanRunes]
	}
	n := len(runes)
	if n < 8 {
		return false
	}
	maxUnit := 10
	if n/4 < maxUnit {
		maxUnit = n / 4
	}
	for unit := 2; unit <= maxUnit; unit++ {
		limit := n - unit*4
		for start := 0; start <= limit; start++ {
			// Skip pure-whitespace or pure-digit runs (e.g. numbers like "10000000").
			allSpace := true
			allDigit := true
			for k := 0; k < unit; k++ {
				r := runes[start+k]
				if !unicode.IsSpace(r) {
					allSpace = false
				}
				if !unicode.IsDigit(r) {
					allDigit = false
				}
			}
			if allSpace || allDigit {
				continue
			}
			reps := 1
			for pos := start + unit; pos+unit <= n; pos += unit {
				matched := true
				for k := 0; k < unit; k++ {
					if runes[start+k] != runes[pos+k] {
						matched = false
						break
					}
				}
				if !matched {
					break
				}
				reps++
				if reps >= 4 {
					return true
				}
			}
		}
	}
	return false
}

func hasUnexpectedControlRune(s string) bool {
	if !utf8.ValidString(s) {
		return true
	}
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Co, r) {
			return true
		}
	}
	return false
}

func sanitizeNextPromptSuggestion(raw string, checklist nextPromptChecklist) string {
	s, _ := sanitizeNextPromptSuggestionWithReason(raw, checklist)
	return s
}

func sanitizeNextPromptSuggestionWithReason(raw string, checklist nextPromptChecklist) (string, string) {
	if !utf8.ValidString(raw) {
		return "", "replacement_char"
	}
	if hasUnexpectedControlRune(raw) {
		return "", "control_or_pua"
	}
	s := strings.TrimSpace(redactSensitiveForAI(raw))
	if s == "" {
		return "", "empty"
	}
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.ReplaceAll(s, "\t", " ")
	s = reNextPromptBullet.ReplaceAllString(s, "")
	s = strings.Trim(s, "\"'`「」『』«»“”")
	s = strings.TrimSpace(s)

	if s == "" {
		return "", "empty"
	}
	if garbled, reason := detectGarbledNextPromptSuggestion(s); garbled {
		return "", reason
	}
	if reNextPromptAbstain.MatchString(s) {
		return "", "abstained"
	}
	if reNextPromptFiller.MatchString(s) {
		return "", "filler"
	}
	if utf8.RuneCountInString(s) > nextPromptMaxSugRunes {
		return "", "too_long"
	}

	// Reject suggestions that duplicate an already-completed checklist item.
	normSug := strings.ToLower(rePunctNorm.ReplaceAllString(s, ""))
	if normSug == "" {
		return "", "empty"
	}
	for _, done := range checklist.Completed {
		normDone := strings.ToLower(rePunctNorm.ReplaceAllString(done, ""))
		if utf8.RuneCountInString(normDone) >= 6 && (normSug == normDone || strings.Contains(normSug, normDone) || strings.Contains(normDone, normSug)) {
			return "", "duplicate_completed"
		}
	}
	return s, ""
}

// canUseUpstreamSuggestedUserInput reports whether the currently connected upstream
// can be queried for Antigravity 2.42+ native GetSuggestedUserInput suggestions.
func (p *Proxy) canUseUpstreamSuggestedUserInput() bool {
	if p == nil {
		return false
	}
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return false
	}
	known, supported := p.hasUpstreamLSRPC("GetSuggestedUserInput")
	return !known || supported
}

// callUpstreamSuggestedUserInput invokes Antigravity 2.42+ GetSuggestedUserInput(cascadeId).
// Returns empty string (with nil or non-nil err) when upstream has no suggestion or does not support the RPC.
func (p *Proxy) callUpstreamSuggestedUserInput(ctx context.Context, cascadeID string) (string, error) {
	if p == nil || cascadeID == "" {
		return "", nil
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return "", fmt.Errorf("upstream unavailable")
	}
	client := p.shortClient
	if client == nil {
		client = p.mediumClient
	}
	if client == nil {
		return "", fmt.Errorf("http client unavailable")
	}
	body, err := json.Marshal(map[string]string{"cascadeId": cascadeID})
	if err != nil {
		return "", err
	}
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	u := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetSuggestedUserInput")
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("GetSuggestedUserInput HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	var out struct {
		SuggestedUserInput string `json:"suggestedUserInput"`
		StepIndex          int    `json:"stepIndex"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if !utf8.ValidString(out.SuggestedUserInput) || hasUnexpectedControlRune(out.SuggestedUserInput) {
		return "", nil
	}
	text := strings.TrimSpace(redactSensitiveForAI(out.SuggestedUserInput))
	if text == "" {
		return "", nil
	}
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		text = strings.TrimSpace(text[:idx])
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\t", " "))
	if text == "" {
		return "", nil
	}
	if garbled, _ := detectGarbledNextPromptSuggestion(text); garbled {
		return "", nil
	}
	if utf8.RuneCountInString(text) > nextPromptMaxSugRunes {
		text = truncateRunesTail(text, nextPromptMaxSugRunes)
	}
	return text, nil
}

// ResolveOrScheduleNextPrompt returns effective (suggestedResponses, source) for an active stream frame.
// When native step suggestions exist, they are returned untouched ("native").
// Otherwise, if NextPromptEnabled is on, cached suggestions are returned immediately ("native" or "predicted") or
// an asynchronous lookup is scheduled once per turnKey — preferring Antigravity 2.42+ native GetSuggestedUserInput
// before falling back to MGY's LLM next-prompt predictor — and pushes back via notifyStreamTouch.
func (p *Proxy) ResolveOrScheduleNextPrompt(cascadeID string, details *TrajectoryDetails, rawResp *upstreamTrajectoryResp, allowSchedule bool) ([]string, string) {
	if details == nil {
		return nil, ""
	}
	if len(details.SuggestedResponses) > 0 {
		return details.SuggestedResponses, SuggestionSourceNative
	}
	if p == nil || !p.AIAssistPrefs().NextPromptEnabled {
		return nil, ""
	}
	canNative := p.canUseUpstreamSuggestedUserInput()
	canPredict := p.IsNextPromptAvailable()
	if !canNative && !canPredict {
		if allowSchedule && p.isNextPromptEngineTranslationOnly() {
			if skip, _ := shouldSkipNextPromptState(details); !skip && !isNextPromptSessionStale(rawResp) {
				if p.nextPrompt.shouldLogSkip(cascadeID, computeNextPromptTurnKey(details), "translation_only_model") {
					slog.Info("[NextPrompt] skipped",
						"cascade_id", shortCascadeID(cascadeID),
						"reason", "translation_only_model",
					)
				}
			}
		}
		return nil, ""
	}

	turnKey := computeNextPromptTurnKey(details)
	if skip, reason := shouldSkipNextPromptState(details); skip {
		if allowSchedule && p.nextPrompt.shouldLogSkip(cascadeID, turnKey, reason) {
			slog.Info("[NextPrompt] skipped",
				"cascade_id", shortCascadeID(cascadeID),
				"reason", reason,
			)
		}
		return nil, ""
	}

	// Serve already-computed predictions for the exact same turn regardless of session age:
	// staleness only guards spending a new LLM call when opening old historical sessions,
	// never discarding an already-cached suggestion that is still valid for the current turn.
	if entry, ok := p.nextPrompt.get(cascadeID, turnKey); ok {
		if entry.Abstained || entry.Suggestion == "" {
			return nil, ""
		}
		src := entry.Source
		if src == "" {
			src = SuggestionSourcePredicted
		}
		return []string{entry.Suggestion}, src
	}

	if !allowSchedule {
		return nil, ""
	}

	if isNextPromptSessionStale(rawResp) {
		if p.nextPrompt.shouldLogSkip(cascadeID, turnKey, "stale_session") {
			slog.Info("[NextPrompt] skipped",
				"cascade_id", shortCascadeID(cascadeID),
				"reason", "stale_session",
			)
		}
		return nil, ""
	}

	// Single-flight guard per (cascadeID, turnKey).
	p.nextPrompt.mu.Lock()
	if p.nextPrompt.inFlight == nil {
		p.nextPrompt.inFlight = make(map[string]string)
	}
	if p.nextPrompt.inFlight[cascadeID] == turnKey {
		p.nextPrompt.mu.Unlock()
		return nil, ""
	}
	p.nextPrompt.inFlight[cascadeID] = turnKey
	p.nextPrompt.mu.Unlock()

	var prompt string
	var checklist nextPromptChecklist
	if canPredict {
		prompt, checklist = buildNextPromptInput(cascadeID, details)
	}

	safeGo("nextPrompt.predict", func() {
		defer func() {
			p.nextPrompt.mu.Lock()
			if p.nextPrompt.inFlight[cascadeID] == turnKey {
				delete(p.nextPrompt.inFlight, cascadeID)
			}
			p.nextPrompt.mu.Unlock()
		}()

		startedAt := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), nextPromptTimeout)
		defer cancel()

		// 1. Prefer Antigravity 2.42+ native GetSuggestedUserInput RPC (zero extra LLM token cost).
		if canNative {
			nativeText, nativeErr := p.callUpstreamSuggestedUserInput(ctx, cascadeID)
			if nativeErr == nil && nativeText != "" {
				p.nextPrompt.put(cascadeID, nextPromptCacheEntry{
					TurnKey:    turnKey,
					Suggestion: nativeText,
					Source:     SuggestionSourceNative,
					Abstained:  false,
					UpdatedAt:  time.Now(),
				})
				slog.Info("[NextPrompt] ✨ native GetSuggestedUserInput",
					"cascade_id", shortCascadeID(cascadeID),
					"took_ms", time.Since(startedAt).Milliseconds(),
					"suggestion", nativeText,
				)
				p.notifyStreamTouch(cascadeID)
				return
			}
			if !canPredict {
				if p.isNextPromptEngineTranslationOnly() && p.nextPrompt.shouldLogSkip(cascadeID, turnKey, "translation_only_model") {
					slog.Info("[NextPrompt] skipped",
						"cascade_id", shortCascadeID(cascadeID),
						"reason", "translation_only_model",
					)
				}
				p.nextPrompt.put(cascadeID, nextPromptCacheEntry{
					TurnKey:   turnKey,
					Abstained: true,
					UpdatedAt: time.Now(),
				})
				return
			}
		}

		// 2. Fallback to MGY's configured AI Assist predictor.
		rawText, usedModel, err := p.CallNextPromptModelResponse(ctx, prompt)
		tookMs := time.Since(startedAt).Milliseconds()
		if err != nil {
			slog.Warn("[NextPrompt] prediction failed",
				"cascade_id", shortCascadeID(cascadeID),
				"model", usedModel.ID,
				"took_ms", tookMs,
				"err", err,
			)
			p.nextPrompt.put(cascadeID, nextPromptCacheEntry{
				TurnKey:   turnKey,
				Abstained: true,
				UpdatedAt: time.Now(),
			})
			return
		}

		cleaned, reason := sanitizeNextPromptSuggestionWithReason(rawText, checklist)
		p.nextPrompt.put(cascadeID, nextPromptCacheEntry{
			TurnKey:    turnKey,
			Suggestion: cleaned,
			Source:     SuggestionSourcePredicted,
			Abstained:  cleaned == "",
			UpdatedAt:  time.Now(),
		})
		if cleaned != "" {
			slog.Info("[NextPrompt] ✨ generated",
				"cascade_id", shortCascadeID(cascadeID),
				"model", usedModel.ID,
				"took_ms", tookMs,
				"suggestion", cleaned,
			)
			p.notifyStreamTouch(cascadeID)
		} else {
			rawPreview := truncateRunesTail(strings.ReplaceAll(strings.TrimSpace(redactSensitiveForAI(rawText)), "\n", " "), 60)
			slog.Info("[NextPrompt] abstained",
				"cascade_id", shortCascadeID(cascadeID),
				"model", usedModel.ID,
				"reason", reason,
				"raw", rawPreview,
				"took_ms", tookMs,
			)
		}
	})

	return nil, ""
}
