package notifier

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

var (
	agentEmbedBlockRE  = regexp.MustCompile(`(?is)<agent-embed\b[^>]*>.*?</agent-embed>`)
	agentEmbedSelfRE   = regexp.MustCompile(`(?is)<agent-embed\b[^>]*/?>`)
	fencedCodeBlockRE  = regexp.MustCompile("(?s)```[^\\n]*\\n.*?```")
	tildeCodeBlockRE   = regexp.MustCompile(`(?s)~~~[^\n]*\n.*?~~~`)
	fencedCodeLineRE   = regexp.MustCompile("(?m)^[ \\t]*(?:`{3,}|~{3,})[^\\n]*\\n?")
	markdownImageRE    = regexp.MustCompile(`!\[([^\]]*)\]\([^)]+\)`)
	markdownLinkRE     = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	htmlInlineTagRE    = regexp.MustCompile(`(?i)</?(?:br|p|div|span|strong|em|b|i|u|code|pre|sub|sup|a|img|details|summary)(?:\s+[^>]*)?/?>`)
	headingPrefixRE    = regexp.MustCompile(`^#{1,6}\s+`)
	blockquotePrefixRE = regexp.MustCompile(`^(?:>\s*)+`)
	unorderedListRE    = regexp.MustCompile(`^[-*+]\s+(?:\[[ xX]\]\s+)?`)
	orderedListRE      = regexp.MustCompile(`^\d+[.)]\s+`)
	hrLineRE           = regexp.MustCompile(`^\s*(?:[-*_]\s*){3,}$`)
	tableSepLineRE     = regexp.MustCompile(`^\s*\|?(?:\s*:?-+:?\s*\|)+\s*:?-+:?\s*\|?\s*$`)
	multiSpaceRE       = regexp.MustCompile(`\s+`)
)

const maxCompletionPreviewRunes = 220

// extractLastAgentPreview scans the latest turn (after the final user message) in reverse
// and returns a cleaned plain-text preview of the last substantive Agent reply.
func extractLastAgentPreview(details *proxy.TrajectoryDetails) string {
	if details == nil || len(details.AllMessages) == 0 {
		return ""
	}
	lastUserIdx := -1
	for i := len(details.AllMessages) - 1; i >= 0; i-- {
		m := details.AllMessages[i]
		if m.Type == "user" || strings.EqualFold(m.Role, "user") {
			lastUserIdx = i
			break
		}
	}
	for i := len(details.AllMessages) - 1; i > lastUserIdx; i-- {
		m := details.AllMessages[i]
		if m.Type != "agent" && m.Type != "assistant" {
			continue
		}
		raw := strings.TrimSpace(m.Text)
		if raw == "" {
			raw = strings.TrimSpace(m.Content)
		}
		if raw == "" {
			continue
		}
		if clean := stripMarkdownForPush(raw); clean != "" {
			return clean
		}
	}
	return ""
}

// stripMarkdownForPush turns Markdown/rich agent output into concise lock-screen plain text
// while preserving natural punctuation and masking credentials via SanitizePushText.
func stripMarkdownForPush(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = agentEmbedBlockRE.ReplaceAllString(s, " ")
	s = agentEmbedSelfRE.ReplaceAllString(s, " ")
	// Sanitize before line-slicing so multi-line PEM private key blocks are redacted intact
	// rather than truncated mid-block by the 8-line preview cap.
	s = SanitizePushText(s)

	// Prefer natural prose outside fenced code blocks; only fall back to code text
	// if the entire reply consisted solely of fenced code blocks.
	withoutFences := fencedCodeBlockRE.ReplaceAllString(s, "\n")
	withoutFences = tildeCodeBlockRE.ReplaceAllString(withoutFences, "\n")
	if strings.TrimSpace(cleanMarkdownLines(withoutFences)) != "" {
		s = withoutFences
	} else {
		s = fencedCodeLineRE.ReplaceAllString(s, "")
		s = strings.ReplaceAll(s, "```", "")
		s = strings.ReplaceAll(s, "~~~", "")
	}

	cleaned := cleanMarkdownLines(s)
	if cleaned == "" {
		return ""
	}
	// Second pass catches credentials exposed after stripping inline Markdown markers
	// (e.g. `**token**: \`secret\`` -> `token: secret`).
	cleaned = SanitizePushText(cleaned)
	cleaned = strings.TrimSpace(multiSpaceRE.ReplaceAllString(cleaned, " "))
	return truncateString(cleaned, maxCompletionPreviewRunes)
}

func cleanMarkdownLines(s string) string {
	s = markdownImageRE.ReplaceAllString(s, "$1")
	s = markdownLinkRE.ReplaceAllString(s, "$1")
	s = htmlInlineTagRE.ReplaceAllString(s, " ")

	rawLines := strings.Split(s, "\n")
	type linePiece struct {
		text      string
		isHeading bool
	}
	pieces := make([]linePiece, 0, len(rawLines))
	for _, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || hrLineRE.MatchString(trimmed) || tableSepLineRE.MatchString(trimmed) {
			continue
		}
		// Strip GitHub callout markers like [!NOTE], [!IMPORTANT], [!WARNING]
		trimmed = blockquotePrefixRE.ReplaceAllString(trimmed, "")
		if strings.HasPrefix(trimmed, "[!") && strings.HasSuffix(trimmed, "]") {
			continue
		}
		isHeading := headingPrefixRE.MatchString(trimmed)
		trimmed = headingPrefixRE.ReplaceAllString(trimmed, "")
		trimmed = unorderedListRE.ReplaceAllString(trimmed, "")
		trimmed = orderedListRE.ReplaceAllString(trimmed, "")

		// Normalize Markdown table rows into compact dot-separated text.
		if strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|") && strings.Count(trimmed, "|") >= 2 {
			cols := strings.Split(strings.Trim(trimmed, "|"), "|")
			nonEmpty := make([]string, 0, len(cols))
			for _, col := range cols {
				if c := strings.TrimSpace(col); c != "" {
					nonEmpty = append(nonEmpty, c)
				}
			}
			trimmed = strings.Join(nonEmpty, " · ")
		}

		trimmed = stripInlineMarkdownMarkers(trimmed)
		trimmed = strings.TrimSpace(multiSpaceRE.ReplaceAllString(trimmed, " "))
		if trimmed == "" {
			continue
		}
		pieces = append(pieces, linePiece{text: trimmed, isHeading: isHeading})
		if len(pieces) >= 8 {
			break
		}
	}

	if len(pieces) == 0 {
		return ""
	}
	var b strings.Builder
	for i, p := range pieces {
		if i > 0 {
			prev := pieces[i-1]
			if prev.isHeading && !endsWithSentencePunct(prev.text) {
				if usesFullWidthColon(prev.text) {
					b.WriteString("：")
				} else {
					b.WriteString(": ")
				}
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteString(p.text)
	}
	return strings.TrimSpace(b.String())
}

func stripInlineMarkdownMarkers(s string) string {
	replacer := strings.NewReplacer(
		"***", "",
		"**", "",
		"___", "",
		"__", "",
		"~~", "",
		"`", "",
	)
	return replacer.Replace(s)
}

func usesFullWidthColon(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) {
			return true
		}
	}
	return false
}

func endsWithSentencePunct(s string) bool {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) == 0 {
		return false
	}
	last := runes[len(runes)-1]
	switch last {
	case '.', '!', '?', ':', ';', '。', '！', '？', '：', '；', '、', '—', '…', '؟', '؛', '،':
		return true
	default:
		return unicode.IsPunct(last) && (last == '，' || last == ',')
	}
}

func msgRichCompletedSubtitleFor(lang string, totalSteps int) string {
	resolved := i18n.ResolveLang(lang)
	if totalSteps > 0 {
		if resolved == i18n.LangPl {
			return fmt.Sprintf("Zadanie ukończone · %d %s", totalSteps, i18n.PluralPl(totalSteps, "krok", "kroki", "kroków"))
		}
		if resolved == i18n.LangAr {
			stepText := i18n.PluralAr(totalSteps, "0 خطوة", "خطوة واحدة", "خطوتان", fmt.Sprintf("%d خطوات", totalSteps), fmt.Sprintf("%d خطوة", totalSteps), fmt.Sprintf("%d خطوة", totalSteps))
			return fmt.Sprintf("اكتملت المهمة · %s", stepText)
		}
		if resolved == i18n.LangUk {
			return fmt.Sprintf("Завдання виконано · %d %s", totalSteps, i18n.PluralUk(totalSteps, "крок", "кроки", "кроків"))
		}
		if resolved == i18n.LangHe {
			stepText := i18n.PluralHe(totalSteps, "שלב אחד", "שני שלבים", fmt.Sprintf("%d שלבים", totalSteps))
			return fmt.Sprintf("המשימה הושלמה · %s", stepText)
		}
		return i18n.CatKVFor(resolved, "notifier.messages.rich_completed_subtitle_p1_steps", "p1", totalSteps)
	}
	return i18n.CatFor(resolved, "notifier.messages.rich_completed_subtitle")
}

func msgRichCompletedFallbackTitleFor(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "notifier.messages.rich_completed_fallback_title")
}
