package proxy

import (
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"strings"
)

const rawContextScopeMentionToken = "@contextScopeItemMention"

var (
	lexicalContextScopeMentionTypes = map[string]struct{}{
		"contextScopeItemMention":    {},
		"beautifulMention":           {},
		"context-scope-item-mention": {},
		"beautiful-mention":          {},
	}
	rawMentionSentinelNames = map[string]struct{}{
		"contextscopeitemmention":    {},
		"beautifulmention":           {},
		"context-scope-item-mention": {},
		"beautiful-mention":          {},
	}
)

func isWordASCII(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func containsRawMentionSentinel(s string) bool {
	if len(s) < len(rawContextScopeMentionToken) {
		return false
	}
	return strings.Contains(strings.ToLower(s), "contextscopeitemmention")
}

// stripRawMentionTokensFromLine removes standalone `@contextScopeItemMention` tokens
// (case-insensitive, bounded by non-identifier characters) while preserving surrounding text.
func stripRawMentionTokensFromLine(line string) string {
	if !containsRawMentionSentinel(line) {
		return strings.TrimSpace(line)
	}
	lower := strings.ToLower(line)
	needle := "@contextscopeitemmention"
	nLen := len(needle)

	var out strings.Builder
	out.Grow(len(line))
	pos := 0
	for pos < len(line) {
		rel := strings.Index(lower[pos:], needle)
		if rel < 0 {
			out.WriteString(line[pos:])
			break
		}
		start := pos + rel
		end := start + nLen
		leadOK := start == 0 || !isWordASCII(line[start-1])
		trailOK := end == len(line) || !(isWordASCII(line[end]) || line[end] == '-')
		if leadOK && trailOK {
			out.WriteString(line[pos:start])
			pos = end
		} else {
			out.WriteString(line[pos : start+1])
			pos = start + 1
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}

func stripRawMentionSentinelText(raw string) string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	if !containsRawMentionSentinel(norm) {
		return strings.TrimSpace(norm)
	}
	lines := strings.Split(norm, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, ln := range lines {
		cleaned = append(cleaned, stripRawMentionTokensFromLine(ln))
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}

func sanitizeDraftTitleLine(raw string) string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	for _, ln := range strings.Split(norm, "\n") {
		if cleaned := stripRawMentionTokensFromLine(ln); cleaned != "" {
			return cleaned
		}
	}
	return ""
}

func isLexicalContextScopeMentionNode(node map[string]any) bool {
	if node == nil {
		return false
	}
	if t, _ := node["type"].(string); t != "" {
		if _, ok := lexicalContextScopeMentionTypes[t]; ok {
			return true
		}
	}
	if v, _ := node["value"].(string); v != "" {
		norm := strings.TrimLeft(strings.ToLower(strings.TrimSpace(v)), "@/")
		if _, ok := rawMentionSentinelNames[norm]; ok {
			return true
		}
	}
	return false
}

func isLexicalAutoContextMentionNode(node map[string]any) bool {
	if !isLexicalContextScopeMentionNode(node) {
		return false
	}
	data, _ := node["data"].(map[string]any)
	if data == nil {
		return false
	}
	switch v := data["autoContext"].(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	default:
		return false
	}
}

func isLexicalRootEffectivelyEmpty(rootChildren []any) bool {
	if len(rootChildren) == 0 {
		return true
	}
	for _, rc := range rootChildren {
		b, ok := rc.(map[string]any)
		if !ok {
			return false
		}
		if t, _ := b["type"].(string); t != "paragraph" {
			return false
		}
		children, ok := b["children"].([]any)
		if !ok {
			return false
		}
		for _, ch := range children {
			c, ok := ch.(map[string]any)
			if !ok {
				continue
			}
			ct, _ := c["type"].(string)
			if ct == "ghost-text" || ct == "linebreak" || ct == "tab" {
				continue
			}
			if isLexicalAutoContextMentionNode(c) {
				continue
			}
			if ct == "text" || ct == "dictation-draft-text" {
				txt, _ := c["text"].(string)
				if strings.TrimSpace(txt) == "" {
					continue
				}
			}
			return false
		}
	}
	return true
}

func scopeURIBasename(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if q := strings.IndexByte(s, '?'); q >= 0 {
		s = s[:q]
	}
	if h := strings.IndexByte(s, '#'); h >= 0 {
		s = s[:h]
	}
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.TrimRight(s, "/")
	if s == "" {
		return ""
	}
	last := s
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		last = s[idx+1:]
	}
	if decoded, err := url.PathUnescape(last); err == nil && decoded != "" {
		return decoded
	}
	return last
}

func lexicalJSONInt(v any) int {
	switch n := v.(type) {
	case float64:
		if !math.IsNaN(n) && !math.IsInf(n, 0) {
			return int(n)
		}
	case int:
		return n
	case int64:
		return int(n)
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			return parsed
		}
	}
	return 0
}

func formatScopeLineRange(startRaw, endRaw any) string {
	s := lexicalJSONInt(startRaw)
	e := lexicalJSONInt(endRaw)
	if s > 0 && e > 0 && e != s {
		return strconv.Itoa(s) + "-" + strconv.Itoa(e)
	}
	if s > 0 {
		return strconv.Itoa(s)
	}
	if e > 0 {
		return strconv.Itoa(e)
	}
	return ""
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		if s, ok := m[k].(string); ok {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func pickChildMap(m map[string]any, keys ...string) map[string]any {
	if m == nil {
		return nil
	}
	for _, k := range keys {
		if sub, ok := m[k].(map[string]any); ok && sub != nil {
			return sub
		}
	}
	return nil
}

func extractContextScopeItemLabel(rawObj map[string]any) (label string, trigger string) {
	if rawObj == nil {
		return "", ""
	}
	s := rawObj
	if inner, ok := rawObj["scopeItem"].(map[string]any); ok && inner != nil {
		s = inner
	}

	if sub := pickChildMap(s, "file", "directory"); sub != nil {
		return scopeURIBasename(firstNonEmptyString(sub, "absoluteUri", "absolute_uri", "uri", "path")), "@"
	}
	if sub := pickChildMap(s, "fileLineRange", "file_line_range", "codeContext", "code_context"); sub != nil {
		base := scopeURIBasename(firstNonEmptyString(sub, "absoluteUri", "absolute_uri", "uri", "path"))
		if base == "" {
			return "", "@"
		}
		rng := formatScopeLineRange(
			firstPresent(sub, "startLine", "start_line"),
			firstPresent(sub, "endLine", "end_line"),
		)
		if rng != "" {
			return base + "#" + rng, "@"
		}
		return base, "@"
	}
	if sub := pickChildMap(s, "cciWithSubrange", "cci_with_subrange"); sub != nil {
		cci := pickChildMap(sub, "cci")
		if cci == nil {
			cci = sub
		}
		if name := firstNonEmptyString(cci, "nodeName", "node_name"); name != "" {
			return name, "@"
		}
		return scopeURIBasename(firstNonEmptyString(cci, "absoluteUri", "absolute_uri")), "@"
	}
	if sub := pickChildMap(s, "dynamicContext", "dynamic_context"); sub != nil {
		if lbl := firstNonEmptyString(sub, "itemLabel", "item_label", "itemValue", "item_value", "providerLabel", "provider_label"); lbl != "" {
			return lbl, "@"
		}
		return scopeURIBasename(firstNonEmptyString(sub, "uri")), "@"
	}
	if sub := pickChildMap(s, "textBlock", "text_block"); sub != nil {
		if flr := pickChildMap(sub, "fileLineRange", "file_line_range"); flr != nil {
			base := scopeURIBasename(firstNonEmptyString(flr, "absoluteUri", "absolute_uri"))
			if base == "" {
				return "", "@"
			}
			rng := formatScopeLineRange(
				firstPresent(flr, "startLine", "start_line"),
				firstPresent(flr, "endLine", "end_line"),
			)
			if rng != "" {
				return base + "#" + rng, "@"
			}
			return base, "@"
		}
		lbl := firstNonEmptyString(sub, "displayLabel", "display_label", "label")
		if lbl == "code_block" {
			return "Code snippet", "@"
		}
		return lbl, "@"
	}
	if sub := pickChildMap(s, "conversation"); sub != nil {
		return firstNonEmptyString(sub, "title"), "@"
	}
	if sub := pickChildMap(s, "rule"); sub != nil {
		if lbl := firstNonEmptyString(sub, "ruleName", "rule_name"); lbl != "" {
			return lbl, "@"
		}
		return scopeURIBasename(firstNonEmptyString(sub, "rulePath", "rule_path")), "@"
	}
	if sub := pickChildMap(s, "plugin"); sub != nil {
		return firstNonEmptyString(sub, "displayName", "display_name", "name"), "@"
	}
	if sub := pickChildMap(s, "recipe"); sub != nil {
		if lbl := firstNonEmptyString(sub, "title"); lbl != "" {
			return lbl, "@"
		}
		return scopeURIBasename(firstNonEmptyString(sub, "uri")), "@"
	}
	if sub := pickChildMap(s, "knowledge", "slack", "github", "jira", "googleDrive", "google_drive"); sub != nil {
		return firstNonEmptyString(sub, "displayName", "display_name", "title", "url"), "@"
	}
	if sub := pickChildMap(s, "terminal"); sub != nil {
		return firstNonEmptyString(sub, "name"), "@"
	}
	if sub := pickChildMap(s, "browserPage", "browser_page"); sub != nil {
		return firstNonEmptyString(sub, "title", "url"), "@"
	}
	if pickChildMap(s, "browserCodeBlock", "browser_code_block") != nil {
		return "browser:code-block", "@"
	}
	if pickChildMap(s, "browserText", "browser_text") != nil {
		return "browser:text", "@"
	}
	if sub := pickChildMap(s, "userActivity", "user_activity"); sub != nil {
		return firstNonEmptyString(sub, "branch"), "@"
	}
	if sub := pickChildMap(s, "repository"); sub != nil {
		info := pickChildMap(sub, "repoInfo", "repo_info")
		return scopeURIBasename(firstNonEmptyString(info, "repoName", "repo_name")), "@"
	}
	if sub := pickChildMap(s, "repositoryPath", "repository_path"); sub != nil {
		if rel := firstNonEmptyString(sub, "relativePath", "relative_path"); rel != "" {
			return rel, "@"
		}
		info := pickChildMap(sub, "repoInfo", "repo_info")
		return scopeURIBasename(firstNonEmptyString(info, "repoName", "repo_name")), "@"
	}
	if sub := pickChildMap(s, "mcpResource", "mcp_resource"); sub != nil {
		srv := firstNonEmptyString(sub, "serverName", "server_name")
		nm := firstNonEmptyString(sub, "name")
		if srv != "" && nm != "" {
			return srv + "/" + nm, "@"
		}
		if srv != "" {
			return srv, "@"
		}
		return nm, "@"
	}
	if sub := pickChildMap(s, "mcpPrompt", "mcp_prompt"); sub != nil {
		srv := firstNonEmptyString(sub, "serverName", "server_name")
		nm := firstNonEmptyString(sub, "name")
		if srv != "" && nm != "" {
			return srv + ":" + nm, "@"
		}
		if srv != "" {
			return srv, "@"
		}
		return nm, "@"
	}
	if sub := pickChildMap(s, "domElement", "dom_element"); sub != nil {
		return firstNonEmptyString(sub, "tagName", "tag_name"), "@"
	}
	if pickChildMap(s, "consoleLog", "console_log") != nil {
		return "console-logs", "@"
	}
	if sub := pickChildMap(s, "slashCommand", "slash_command"); sub != nil {
		info := pickChildMap(sub, "info")
		if nm := firstNonEmptyString(info, "name"); nm != "" {
			return nm, "/"
		}
		return firstNonEmptyString(sub, "name"), "/"
	}
	if sub := pickChildMap(s, "link"); sub != nil {
		return firstNonEmptyString(sub, "title", "displayLabel", "display_label", "url"), "@"
	}
	return "", ""
}

func firstPresent(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return nil
}

func extractLexicalContextScopeMentionText(node map[string]any) string {
	var parsedScope map[string]any
	if dataMap, ok := node["data"].(map[string]any); ok && dataMap != nil {
		switch raw := dataMap["data"].(type) {
		case string:
			if trimmed := strings.TrimSpace(raw); trimmed != "" {
				var obj map[string]any
				if err := json.Unmarshal([]byte(trimmed), &obj); err == nil && obj != nil {
					parsedScope = obj
				}
			}
		case map[string]any:
			parsedScope = raw
		}
	}

	nodeTrigger, _ := node["trigger"].(string)
	if parsedScope != nil {
		lbl, trig := extractContextScopeItemLabel(parsedScope)
		lbl = strings.Join(strings.Fields(strings.ReplaceAll(lbl, "\r", " ")), " ")
		if lbl != "" {
			if trig == "" {
				trig = nodeTrigger
			}
			if trig == "" {
				trig = "@"
			}
			if strings.HasPrefix(lbl, trig) || strings.HasPrefix(lbl, "@") || strings.HasPrefix(lbl, "/") {
				return lbl
			}
			return trig + lbl
		}
	}

	fallback := firstNonEmptyString(node, "value", "mentionName", "mentionText", "name")
	norm := strings.TrimLeft(strings.ToLower(fallback), "@/")
	if fallback == "" {
		return ""
	}
	if _, isSentinel := rawMentionSentinelNames[norm]; isSentinel {
		return ""
	}
	trig := nodeTrigger
	if trig == "" {
		trig = "@"
	}
	if strings.HasPrefix(fallback, trig) {
		return fallback
	}
	return trig + fallback
}

func extractLexicalNodeText(node any, hadScopeMention *bool) string {
	m, ok := node.(map[string]any)
	if !ok || m == nil {
		return ""
	}
	t, _ := m["type"].(string)
	if t == "ghost-text" {
		return ""
	}
	if t == "linebreak" {
		return "\n"
	}
	if t == "tab" {
		return "\t"
	}
	if isLexicalContextScopeMentionNode(m) {
		if hadScopeMention != nil {
			*hadScopeMention = true
		}
		return extractLexicalContextScopeMentionText(m)
	}
	_, hasChildren := m["children"].([]any)
	if txt, ok := m["text"].(string); ok && !hasChildren {
		return txt
	}
	if trig, ok := m["trigger"].(string); ok {
		val := firstNonEmptyString(m, "value", "mentionName", "mentionText", "name")
		if val != "" {
			norm := strings.TrimLeft(strings.ToLower(val), "@/")
			if _, isSentinel := rawMentionSentinelNames[norm]; isSentinel {
				if hadScopeMention != nil {
					*hadScopeMention = true
				}
				return ""
			}
			if strings.HasPrefix(val, trig) {
				return val
			}
			return trig + val
		}
	}
	if mt, ok := m["mentionText"].(string); ok && mt != "" {
		if _, isSentinel := rawMentionSentinelNames[strings.TrimLeft(strings.ToLower(strings.TrimSpace(mt)), "@/")]; isSentinel {
			return ""
		}
		return mt
	}
	if mn, ok := m["mentionName"].(string); ok && mn != "" {
		if _, isSentinel := rawMentionSentinelNames[strings.TrimLeft(strings.ToLower(strings.TrimSpace(mn)), "@/")]; isSentinel {
			return ""
		}
		return mn
	}
	if children, ok := m["children"].([]any); ok {
		parts := make([]string, 0, len(children))
		for _, ch := range children {
			parts = append(parts, extractLexicalNodeText(ch, hadScopeMention))
		}
		if t == "root" || t == "list" {
			return strings.Join(parts, "\n")
		}
		return strings.Join(parts, "")
	}
	if txt, ok := m["text"].(string); ok {
		return txt
	}
	return ""
}

func lexicalTreeHasScopeMention(node any) bool {
	m, ok := node.(map[string]any)
	if !ok || m == nil {
		return false
	}
	if isLexicalContextScopeMentionNode(m) {
		return true
	}
	if children, ok := m["children"].([]any); ok {
		for _, ch := range children {
			if lexicalTreeHasScopeMention(ch) {
				return true
			}
		}
	}
	return false
}

// extractPlainTextFromLexicalJSON mirrors Desktop Web extractPlainTextFromLexical in Go so the
// Gateway can self-heal persisted or legacy drafts carrying raw `@contextScopeItemMention` text.
func extractPlainTextFromLexicalJSON(payloadJSON string) (text string, hadScopeMention bool, ok bool) {
	trimmed := strings.TrimSpace(payloadJSON)
	if trimmed == "" {
		return "", false, false
	}
	var rootWrap map[string]any
	if err := json.Unmarshal([]byte(trimmed), &rootWrap); err != nil || rootWrap == nil {
		return "", false, false
	}
	root, okRoot := rootWrap["root"].(map[string]any)
	if !okRoot || root == nil {
		return "", false, false
	}
	children, okChildren := root["children"].([]any)
	if !okChildren {
		return "", false, false
	}
	hadScopeMention = lexicalTreeHasScopeMention(root)
	if isLexicalRootEffectivelyEmpty(children) {
		return "", hadScopeMention, true
	}
	parts := make([]string, 0, len(children))
	for _, ch := range children {
		parts = append(parts, extractLexicalNodeText(ch, &hadScopeMention))
	}
	out := strings.ReplaceAll(strings.Join(parts, "\n"), "\r\n", "\n")
	return out, hadScopeMention, true
}

func truncateDraftTitleRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

// repairCorruptedMentionDraft heals roaming drafts polluted by legacy Desktop Web Lexical mention
// extraction (`@contextScopeItemMention`) while avoiding false positives on literal user prose.
func repairCorruptedMentionDraft(d *RoamingDraft) (repaired bool, nowEmpty bool) {
	if d == nil || d.Deleted {
		return false, false
	}
	textHasSentinel := containsRawMentionSentinel(d.Text)
	titleHasSentinel := containsRawMentionSentinel(d.Title)
	if !textHasSentinel && !titleHasSentinel {
		return false, false
	}

	// Case A: Proven Lexical origin via richText sidecar — re-extract cleanly from Lexical JSON.
	if d.RichText != nil &&
		strings.EqualFold(strings.TrimSpace(d.RichText.Format), "lexical-v1") &&
		strings.TrimSpace(d.RichText.PayloadJSON) != "" {
		if extracted, hadMention, ok := extractPlainTextFromLexicalJSON(d.RichText.PayloadJSON); ok && hadMention {
			d.Text = extracted
			d.TextHash = hashDraftText(extracted)
			d.RichText.BaseTextHash = d.TextHash
			if titleHasSentinel {
				cleanTitle := sanitizeDraftTitleLine(d.Title)
				if cleanTitle == "" && strings.TrimSpace(extracted) != "" {
					cleanTitle = truncateDraftTitleRunes(sanitizeDraftTitleLine(extracted), 48)
				}
				d.Title = cleanTitle
			}
			empty := strings.TrimSpace(d.Text) == "" && len(d.Attachments) == 0
			return true, empty
		}
	}

	// Case B: Pure lone sentinel draft with no surrounding user prose (e.g. legacy Desktop autoContext push without richText).
	if textHasSentinel && strings.TrimSpace(stripRawMentionSentinelText(d.Text)) == "" {
		d.Text = ""
		d.TextHash = hashDraftText("")
		if titleHasSentinel {
			d.Title = sanitizeDraftTitleLine(d.Title)
		}
		empty := len(d.Attachments) == 0
		return true, empty
	}

	// Case C: Only title carries the raw sentinel (preserve literal user prose in d.Text).
	if titleHasSentinel {
		cleanedTitle := sanitizeDraftTitleLine(d.Title)
		if cleanedTitle != d.Title {
			d.Title = cleanedTitle
			return true, false
		}
	}

	return false, false
}
