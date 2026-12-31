package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// cascadeMessagesAuxBudget bounds how long GET /gateway/cascade/messages waits for secondary
// auxiliary RPCs (side questions hydration, pending queue, generator metadata) before returning
// cached/fast values and letting background warm-up push updates via WebSocket stream touch.
var cascadeMessagesAuxBudget = 500 * time.Millisecond

var (
	imgRegex     = regexp.MustCompile(`!\[.*?\]\((https?://[^\s\)]+|/static/[^\s\)]+)\)`)
	titleRegex   = regexp.MustCompile(`\btitle:\s*"((?:\\.|[^"\\])*)"`)
	xmlMetaRegex = regexp.MustCompile(`(?s)<(?:ADDITIONAL_METADATA|USER_SETTINGS_CHANGE)>.*?</(?:ADDITIONAL_METADATA|USER_SETTINGS_CHANGE)>`)
	xmlTagRegex  = regexp.MustCompile(`</?[a-zA-Z0-9_-]+(\s+[^>]*)?>`)
)

// unquotePbtxtString decodes the inner text of a protobuf text-format double-quoted string.
// Unlike Go string literals, protobuf text format permits escaped single quotes (\'), so we
// normalize unescaped \' before delegating to strconv.Unquote and fall back to the raw inner string.
func unquotePbtxtString(inner string) string {
	if !strings.ContainsRune(inner, '\\') {
		return inner
	}
	if unquoted, err := strconv.Unquote(`"` + inner + `"`); err == nil {
		return unquoted
	}
	var b strings.Builder
	b.Grow(len(inner))
	for i := 0; i < len(inner); i++ {
		if inner[i] == '\\' && i+1 < len(inner) {
			if inner[i+1] == '\'' {
				b.WriteByte('\'')
				i++
				continue
			}
			b.WriteByte(inner[i])
			b.WriteByte(inner[i+1])
			i++
			continue
		}
		b.WriteByte(inner[i])
	}
	if unquoted, err := strconv.Unquote(`"` + b.String() + `"`); err == nil {
		return unquoted
	}
	return inner
}

func isHorizontalSpaceByte(b byte) bool { return b == ' ' || b == '\t' }
func isNewlineByte(b byte) bool         { return b == '\n' || b == '\r' }
func isWhitespaceByte(b byte) bool      { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

func isEscapedAtByte(s string, idx int) bool {
	count := 0
	for k := idx - 1; k >= 0 && s[k] == '\\'; k-- {
		count++
	}
	return (count & 1) == 1
}

func scanMarkdownBracketText(s string, openIdx int) (int, bool) {
	n := len(s)
	if openIdx >= n || s[openIdx] != '[' {
		return 0, false
	}
	depth := 1
	for j := openIdx + 1; j < n; j++ {
		c := s[j]
		if isNewlineByte(c) {
			return 0, false
		}
		if c == '\\' && j+1 < n {
			if isNewlineByte(s[j+1]) {
				return 0, false
			}
			j++
			continue
		}
		if c == '[' {
			depth++
		} else if c == ']' {
			depth--
			if depth == 0 {
				return j, true
			}
		}
	}
	return 0, false
}

func tryScanQuotedTitleCloseParen(s string, quoteIdx int) (int, bool) {
	n := len(s)
	if quoteIdx >= n {
		return 0, false
	}
	quote := s[quoteIdx]
	for k := quoteIdx + 1; k < n; k++ {
		c := s[k]
		if isNewlineByte(c) {
			return 0, false
		}
		if c == '\\' && k+1 < n {
			if isNewlineByte(s[k+1]) {
				return 0, false
			}
			k++
			continue
		}
		if c == quote {
			after := k + 1
			for after < n && isHorizontalSpaceByte(s[after]) {
				after++
			}
			if after < n && s[after] == ')' {
				return after, true
			}
			return 0, false
		}
	}
	return 0, false
}

func scanMarkdownParenDestination(s string, openIdx int) (string, int, bool) {
	n := len(s)
	if openIdx >= n || s[openIdx] != '(' {
		return "", 0, false
	}
	j := openIdx + 1
	for j < n && isHorizontalSpaceByte(s[j]) {
		j++
	}
	if j >= n || isNewlineByte(s[j]) {
		return "", 0, false
	}

	// CommonMark angle-bracketed destination: (<...>)
	if s[j] == '<' {
		urlStart := j + 1
		for j = urlStart; j < n; j++ {
			c := s[j]
			if isNewlineByte(c) || c == '<' {
				return "", 0, false
			}
			if c == '\\' && j+1 < n {
				if isNewlineByte(s[j+1]) {
					return "", 0, false
				}
				j++
				continue
			}
			if c == '>' {
				rawURL := strings.TrimSpace(s[urlStart:j])
				if rawURL == "" {
					return "", 0, false
				}
				after := j + 1
				for after < n && isHorizontalSpaceByte(s[after]) {
					after++
				}
				if after >= n {
					return "", 0, false
				}
				if s[after] == ')' {
					return rawURL, after, true
				}
				if s[after] == '"' || s[after] == '\'' {
					if closeParen, ok := tryScanQuotedTitleCloseParen(s, after); ok {
						return rawURL, closeParen, true
					}
				}
				return "", 0, false
			}
		}
		return "", 0, false
	}

	// Single-line balanced parenthesis destination with spaces and optional trailing quoted title.
	rawStart := j
	parenDepth := 1
	for ; j < n; j++ {
		c := s[j]
		if isNewlineByte(c) {
			return "", 0, false
		}
		if parenDepth == 1 && (c == '"' || c == '\'') && j > rawStart && isHorizontalSpaceByte(s[j-1]) {
			if closeParen, ok := tryScanQuotedTitleCloseParen(s, j); ok {
				rawURL := strings.TrimSpace(s[rawStart:j])
				if rawURL == "" {
					return "", 0, false
				}
				return rawURL, closeParen, true
			}
		}
		if c == '(' {
			parenDepth++
		} else if c == ')' {
			parenDepth--
			if parenDepth == 0 {
				rawURL := strings.TrimSpace(s[rawStart:j])
				if rawURL == "" {
					return "", 0, false
				}
				return rawURL, j, true
			}
		}
	}
	return "", 0, false
}

func cleanExtractedMarkdownDest(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '<' && s[len(s)-1] == '>' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return strings.Trim(s, "`\"'")
}

func isExtractableImageTarget(raw string) bool {
	if raw == "" {
		return false
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "/static/") ||
		strings.HasPrefix(lower, "file://") ||
		strings.HasPrefix(raw, "/") {
		return true
	}
	// Windows drive path without leading slash (e.g. C:/Users/... or C:\Users\...)
	if len(raw) >= 3 &&
		((raw[0] >= 'A' && raw[0] <= 'Z') || (raw[0] >= 'a' && raw[0] <= 'z')) &&
		raw[1] == ':' && (raw[2] == '/' || raw[2] == '\\') {
		return true
	}
	return false
}

func hasExtractableLinkImageExt(raw string) bool {
	clean := strings.ToLower(strings.TrimSpace(raw))
	if idx := strings.IndexAny(clean, "?#"); idx >= 0 {
		clean = clean[:idx]
	}
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".heic", ".ico"} {
		if strings.HasSuffix(clean, ext) {
			return true
		}
	}
	return false
}

func hasMediaLineExtension(raw string) bool {
	if hasExtractableLinkImageExt(raw) {
		return true
	}
	clean := strings.ToLower(strings.TrimSpace(raw))
	if idx := strings.IndexAny(clean, "?#"); idx >= 0 {
		clean = clean[:idx]
	}
	for _, ext := range []string{".heif", ".mp4", ".mov", ".webm", ".m4v", ".avi", ".mkv"} {
		if strings.HasSuffix(clean, ext) {
			return true
		}
	}
	return false
}

func hasValidMediaPrefixBoundary(s string, start int) bool {
	if start == 0 {
		return true
	}
	prev := s[start-1]
	if isWhitespaceByte(prev) {
		return true
	}
	if prev == '>' {
		for k, steps := start-2, 0; k >= 0 && steps < 8; k, steps = k-1, steps+1 {
			if s[k] == '<' {
				inner := strings.ToLower(strings.NewReplacer(" ", "", "\t", "", "/", "").Replace(s[k+1 : start-1]))
				return inner == "br"
			}
		}
	}
	return false
}

func isStartOfLineByte(s string, start int) bool {
	for k := start - 1; k >= 0; k-- {
		if isNewlineByte(s[k]) {
			return true
		}
		if !isHorizontalSpaceByte(s[k]) {
			return false
		}
	}
	return true
}

func scanMediaPrefixToken(s string, start int) (string, int, bool) {
	n := len(s)
	if start+6 > n || !strings.EqualFold(s[start:start+6], "MEDIA:") || !hasValidMediaPrefixBoundary(s, start) {
		return "", 0, false
	}
	pos := start + 6
	for pos < n && isHorizontalSpaceByte(s[pos]) {
		pos++
	}
	if pos >= n || isNewlineByte(s[pos]) {
		return "", 0, false
	}

	// 1. Angle-bracketed MEDIA:<path with spaces>
	if s[pos] == '<' {
		urlStart := pos + 1
		for j := urlStart; j < n; j++ {
			if isNewlineByte(s[j]) || s[j] == '<' {
				return "", 0, false
			}
			if s[j] == '>' {
				raw := cleanExtractedMarkdownDest(s[urlStart:j])
				if raw == "" {
					return "", 0, false
				}
				return raw, j + 1, true
			}
		}
		return "", 0, false
	}

	// 2. Standalone line MEDIA:/C:/Users/.../AGY Lab/demo.png
	if isStartOfLineByte(s, start) {
		lineEnd := pos
		for lineEnd < n && !isNewlineByte(s[lineEnd]) {
			lineEnd++
		}
		trimmedEnd := lineEnd
		for trimmedEnd > pos && isHorizontalSpaceByte(s[trimmedEnd-1]) {
			trimmedEnd--
		}
		if trimmedEnd > pos {
			hasSpace := false
			hasForbidden := false
			for idx := pos; idx < trimmedEnd; idx++ {
				ch := s[idx]
				if isHorizontalSpaceByte(ch) {
					hasSpace = true
				}
				if ch == '<' || ch == '>' || ch == '"' || ch == '\'' || ch == '`' {
					hasForbidden = true
					break
				}
			}
			if hasSpace && !hasForbidden {
				candidate := s[pos:trimmedEnd]
				if hasMediaLineExtension(candidate) {
					return candidate, trimmedEnd, true
				}
			}
		}
	}

	// 3. Inline bare MEDIA: token
	end := pos
	for end < n {
		ch := s[end]
		if isWhitespaceByte(ch) || ch == ')' || ch == '<' || ch == '>' || ch == '"' || ch == '\'' || ch == '`' {
			break
		}
		end++
	}
	if end <= pos {
		return "", 0, false
	}
	cleaned := strings.Trim(strings.TrimSpace(s[pos:end]), "`\"'()[]<>")
	if cleaned == "" {
		return "", 0, false
	}
	return cleaned, end, true
}

func containsMediaPrefixFold(s string) bool {
	if strings.Contains(s, "MEDIA:") {
		return true
	}
	for i := 0; i+6 <= len(s); i++ {
		if (s[i] == 'M' || s[i] == 'm') && strings.EqualFold(s[i:i+6], "MEDIA:") {
			return true
		}
	}
	return false
}

func extractImageURLsFromText(text string) []string {
	if text == "" {
		return nil
	}
	if !strings.Contains(text, "![") && !strings.Contains(text, "](") && !containsMediaPrefixFold(text) {
		return nil
	}
	var imgURLs []string
	seen := make(map[string]bool)
	appendUnique := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			imgURLs = append(imgURLs, u)
		}
	}

	n := len(text)
	for i := 0; i < n; {
		c := text[i]

		// 1. Badge-style linked image: [![alt](thumb)](orig)
		if c == '[' && i+2 < n && text[i+1] == '!' && text[i+2] == '[' && !isEscapedAtByte(text, i) {
			if altClose, ok := scanMarkdownBracketText(text, i+2); ok && altClose+1 < n && text[altClose+1] == '(' {
				if _, thumbClose, ok := scanMarkdownParenDestination(text, altClose+1); ok &&
					thumbClose+2 < n && text[thumbClose+1] == ']' && text[thumbClose+2] == '(' {
					if orig, origClose, ok := scanMarkdownParenDestination(text, thumbClose+2); ok {
						cleaned := cleanExtractedMarkdownDest(orig)
						if isExtractableImageTarget(cleaned) {
							appendUnique(cleaned)
							i = origClose + 1
							continue
						}
					}
				}
			}
		}

		// 2. Standard markdown image: ![alt](url)
		if c == '!' && i+1 < n && text[i+1] == '[' && !isEscapedAtByte(text, i) {
			if altClose, ok := scanMarkdownBracketText(text, i+1); ok && altClose+1 < n && text[altClose+1] == '(' {
				if rawURL, urlClose, ok := scanMarkdownParenDestination(text, altClose+1); ok {
					cleaned := cleanExtractedMarkdownDest(rawURL)
					if isExtractableImageTarget(cleaned) {
						appendUnique(cleaned)
						i = urlClose + 1
						continue
					}
				}
			}
		}

		// 3. Markdown link pointing to an image extension: [label](url.png)
		if c == '[' && !(i > 0 && text[i-1] == '!') && !(i+2 < n && text[i+1] == '!' && text[i+2] == '[') && !isEscapedAtByte(text, i) {
			if labelClose, ok := scanMarkdownBracketText(text, i); ok && labelClose+1 < n && text[labelClose+1] == '(' {
				if rawURL, urlClose, ok := scanMarkdownParenDestination(text, labelClose+1); ok {
					cleaned := cleanExtractedMarkdownDest(rawURL)
					if isExtractableImageTarget(cleaned) && hasExtractableLinkImageExt(cleaned) {
						appendUnique(cleaned)
						i = urlClose + 1
						continue
					}
				}
			}
		}

		// 4. MEDIA: prefix
		if c == 'M' || c == 'm' {
			if mediaURL, nextIdx, ok := scanMediaPrefixToken(text, i); ok {
				appendUnique(mediaURL)
				i = nextIdx
				continue
			}
		}

		i++
	}
	return imgURLs
}

// isImageMedia determines whether a given URI or mimeType represents an image file.
func isImageMedia(uri, mimeType string) bool {
	mimeType = strings.ToLower(strings.TrimSpace(mimeType))
	if strings.HasPrefix(mimeType, "image/") {
		return true
	}
	clean := strings.ToLower(strings.TrimSpace(uri))
	if i := strings.IndexAny(clean, "?#"); i >= 0 {
		clean = clean[:i]
	}
	ext := filepath.Ext(clean)
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".bmp", ".heic", ".heif", ".ico", ".tiff", ".tif":
		return true
	}
	return false
}

func isArtifactApproval(status interface{}) bool {
	if status == nil {
		return false
	}
	switch v := status.(type) {
	case string:
		u := strings.ToUpper(v)
		return strings.Contains(u, "APPROVED") || u == "1"
	case float64:
		return int(v) == 1
	case int:
		return v == 1
	}
	return false
}

// CascadeMessagesMetaResponse is the slim response returned by GET /gateway/cascade/messages?fields=meta.
type CascadeMessagesMetaResponse struct {
	CascadeID               string            `json:"cascadeId"`
	Status                  string            `json:"status"`
	Title                   string            `json:"title,omitempty"`
	TurnOutline             []TurnOutlineItem `json:"turnOutline,omitempty"`
	ContextMeter            *ContextMeterItem `json:"contextMeter,omitempty"`
	SuggestedResponses      []string          `json:"suggestedResponses,omitempty"`
	SuggestedResponseSource string            `json:"suggestedResponseSource,omitempty"`
	TotalSteps              int                    `json:"totalSteps"`
	LastModifiedTime        string                 `json:"lastModifiedTime,omitempty"`
	MessageTimestamps       []MessageTimestampMeta `json:"messageTimestamps,omitempty"`
}

func (p *Proxy) handleCascadeMessages(w http.ResponseWriter, r *http.Request) {
	cascadeID := r.URL.Query().Get("cascadeId")
	if cascadeID == "" {
		w.Header().Set(HeaderMgyError, ErrCodeInvalidCascadeID)
		http.Error(w, `{"error":"missing cascadeId"}`, http.StatusBadRequest)
		return
	}

	isMetaOnly := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("fields")), "meta")

	limit := 15
	if l := r.URL.Query().Get("limit"); l != "" {
		if val, err := strconv.Atoi(l); err == nil && val > 0 {
			limit = val
			if limit > 50 {
				limit = 50
			}
		}
	}

	offset := -1
	if o := r.URL.Query().Get("offset"); o != "" {
		if val, err := strconv.Atoi(o); err == nil && val >= 0 {
			offset = val
		}
	}

	fromOffset := -1
	if fo := r.URL.Query().Get("fromOffset"); fo != "" {
		if val, err := strconv.Atoi(fo); err == nil && val >= 0 {
			fromOffset = val
		}
	}

	afterOffset := -1
	if ao := r.URL.Query().Get("afterOffset"); ao != "" {
		if val, err := strconv.Atoi(ao); err == nil && val >= 0 {
			afterOffset = val
		}
	}
	knownEpoch := strings.TrimSpace(r.URL.Query().Get("knownEpoch"))
	lastMessageID := strings.TrimSpace(r.URL.Query().Get("lastMessageId"))

	if verboseRPC {
		slog.Info("[Proxy] CascadeMessages", "cascadeId", cascadeID, "limit", limit, "offset", offset, "fromOffset", fromOffset, "afterOffset", afterOffset, "lastMessageId", lastMessageID)
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	if IsDeletedCascade(cascadeID) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set(HeaderMgyError, ErrCodeUpstreamNotFound)
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"cascade trajectory has been deleted"}`))
		return
	}

	// Fetch or use cached trajectory, honoring request cancellation when the client leaves chat.
	rawResp, err := p.fetchUpstreamTrajectoryWithContext(r.Context(), cascadeID, port, token)
	if err != nil {
		statusCode := http.StatusBadGateway
		if errors.Is(err, ErrUpstreamCascadeNotFound) {
			statusCode = http.StatusNotFound
		}
		errBytes, _ := json.Marshal(map[string]string{"error": err.Error()})
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if statusCode == http.StatusNotFound {
			w.Header().Set(HeaderMgyError, ErrCodeUpstreamNotFound)
		} else {
			annotateUpstreamErrorHeader(w.Header(), statusCode, errBytes)
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(errBytes)))
		w.WriteHeader(statusCode)
		_, _ = w.Write(errBytes)
		return
	}

	details := p.ParseTrajectoryDetailsCached(rawResp)
	p.enrichDetailsWithVoiceChats(r.Context(), cascadeID, port, token, &details, false)
	if !isMetaOnly && !details.IsScheduledTask && details.ParentConversation == "" {
		parentBranchID := ""
		if details.BranchOrigin != nil {
			parentBranchID = details.BranchOrigin.ParentCascadeID
		}
		if p.resolveCascadeScheduledTask(r.Context(), cascadeID, rawResp, parentBranchID, port, token) {
			applyScheduledTaskFlag(&details, true)
		}
	}
	subFrame := p.newSubagentFrameView()
	details.Subagents = p.enrichSubagentsForCascadeWithView(cascadeID, details.Subagents, subFrame)
	for _, sa := range details.Subagents {
		if sa.Status == subagentStatusRunning {
			promoteDetailsForActiveSubagents(&details)
			break
		}
	}
	if !details.HasRunningSubagents && subFrame.hasRunningDescendant(cascadeID) {
		promoteDetailsForActiveSubagents(&details)
	}
	if !isMetaOnly && details.PendingInteraction == nil {
		p.attachWaitingSubagentPendingInteraction(r.Context(), cascadeID, &details, subFrame, port, token)
	}
	uiLang := resolveRequestUILang(r)
	wantSideQuestions := !isMetaOnly && (details.BranchOrigin == nil || !details.BranchOrigin.IsSideQuestion)
	if !isMetaOnly {
		details.AllMessages = p.enrichSubagentMessagesWithView(details.AllMessages, subFrame)
		registerTrajectorySubagentLinks(cascadeID, details.ParentConversation, details.Subagents, details.AllMessages)
		details.BranchOrigin = p.reconcileBranchOriginWithForkLineage(cascadeID, details.BranchOrigin, port, token)
		if details.BranchOrigin != nil && details.BranchOrigin.ParentCascadeID != "" && details.BranchOrigin.ParentTitle == "" {
			originCopy := *details.BranchOrigin
			if pt := p.lookupCascadeTitle(originCopy.ParentCascadeID, port, token); pt != "" {
				originCopy.ParentTitle = pt
			}
			details.BranchOrigin = &originCopy
		}
		wantSideQuestions = details.BranchOrigin == nil || !details.BranchOrigin.IsSideQuestion
	}
	if details.Title == "" || details.Title == "未命名会话" {
		if t := p.lookupCascadeTitle(cascadeID, port, token); t != "" {
			details.Title = t
		}
	}
	lastActivityAt := extractLastActivityAt(rawResp.Trajectory.Steps)

	var baseMeta *ContextMeterItem
	if isMetaOnly {
		baseMeta = p.fetchUpstreamGeneratorMetadataContext(r.Context(), cascadeID, port, token)
	} else {
		// Fetch auxiliary metadata (sideQuestions, queuedMessages, generatorMetadata) concurrently
		// within a tight fast-path budget so slow/busy upstream RPCs never stall chat re-entry.
		// Any task exceeding the budget keeps warming the cache in the background and notifies the stream.
		aux := p.fetchCascadeMessagesAuxConcurrently(r.Context(), cascadeID, details.AllMessages, port, token, uiLang, wantSideQuestions)
		if wantSideQuestions {
			details.SideQuestions = aux.sideQuestions
		}
		if aux.queuedMessages != nil {
			details.QueuedMessages = aux.queuedMessages
		} else if details.QueuedMessages == nil {
			details.QueuedMessages = []QueuedMessageItem{}
		}
		details.QueuedMessages = p.MergeWithManagedQueuedMessages(cascadeID, details.QueuedMessages)
		details.QueuedMessages = p.FilterQueuedMessagesAgainstTrajectory(cascadeID, details.QueuedMessages, rawResp.Trajectory.Steps, details.AllMessages)
		details.AllMessages = p.AppendPendingImmediateUserMessages(cascadeID, rawResp, rawResp.Trajectory.Steps, details.AllMessages)
		p.TryDispatchManagedQueueAsync(cascadeID, &details)
		details.ScheduledMessages = p.GetScheduledPrompts(cascadeID)
		baseMeta = aux.contextMeter
	}
	details.ContextMeter = applyTrajectoryContextEnrichmentForLang(
		withActivityTimestamps(
			baseMeta,
			lastActivityAt,
			extractLastModelCallAt(rawResp.Trajectory.Steps),
		),
		rawResp.Trajectory.Steps,
		details.AllMessages,
		uiLang,
	)

	if isMetaOnly {
		p.ApplyLiveTextTranslations(cascadeID, &details, extractRequestLangHint(r), false)
		sugResponses, sugSource := p.ResolveOrScheduleNextPrompt(cascadeID, &details, rawResp, false)
		lastMod := lastActivityAt
		if lastMod == "" {
			lastMod = details.StartedAt
		}
		msgTimestamps := make([]MessageTimestampMeta, 0, len(details.AllMessages))
		for _, m := range details.AllMessages {
			if m.StepIndex == nil || m.Timestamp == "" {
				continue
			}
			if m.Type != "user" && m.Type != "agent" {
				continue
			}
			msgTimestamps = append(msgTimestamps, MessageTimestampMeta{
				StepIndex:  *m.StepIndex,
				Role:       m.Role,
				Timestamp:  m.Timestamp,
				DurationMs: m.DurationMs,
			})
		}
		respBytes, err := json.Marshal(CascadeMessagesMetaResponse{
			CascadeID:               cascadeID,
			Status:                  details.Status,
			Title:                   details.Title,
			TurnOutline:             details.TurnOutline,
			ContextMeter:            sanitizeContextMeterForClient(details.ContextMeter),
			SuggestedResponses:      sugResponses,
			SuggestedResponseSource: sugSource,
			TotalSteps:              details.TotalSteps,
			LastModifiedTime:        lastMod,
			MessageTimestamps:       msgTimestamps,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		sum := sha256.Sum256(respBytes)
		etag := fmt.Sprintf(`"mgy-%x"`, sum[:12])
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, no-cache")
		if ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(respBytes)
		return
	}

	liveTranslations := p.ApplyLiveTextTranslations(cascadeID, &details, extractRequestLangHint(r), true)

	totalMsgs := len(details.AllMessages)
	historyEpoch := ComputeCascadeHistoryEpoch(cascadeID, details.AllMessages)
	sliced := make([]CascadeMessageItem, 0)
	hasMore := false
	nextOffset := 0
	isIncremental := false
	deltaFromOffset := 0
	isTruncated := false

	const maxRangeMessages = 500
	if afterOffset >= 0 {
		// Incremental tail catch-up: client already holds [0 .. afterOffset) cached on disk.
		// Verify epoch, message count, and optional tail anchor ID so reverts, shifted stage IDs,
		// or gapped client caches cleanly trigger a fresh tail reset.
		anchorMismatch := false
		if lastMessageID != "" && afterOffset > 0 && afterOffset <= totalMsgs {
			anchorMismatch = details.AllMessages[afterOffset-1].ID != lastMessageID
		}
		if (knownEpoch != "" && knownEpoch != historyEpoch) || afterOffset > totalMsgs || anchorMismatch {
			isTruncated = true
			start := totalMsgs - limit
			if start < 0 {
				start = 0
			}
			sliced = details.AllMessages[start:totalMsgs]
			hasMore = (start > 0)
			nextOffset = start
		} else {
			// Include up to 2 overlap tail messages so any in-progress last assistant/tool bubble
			// that settled after the user left gets seamlessly refreshed without re-fetching history.
			deltaStart := afterOffset - 2
			if deltaStart < 0 {
				deltaStart = 0
			}
			if totalMsgs-deltaStart > maxRangeMessages {
				// Gap exceeds max incremental window: signal truncation with a clean tail reset
				// instead of silently dropping mid-history messages [afterOffset .. deltaStart).
				isTruncated = true
				isIncremental = false
				start := totalMsgs - limit
				if start < 0 {
					start = 0
				}
				sliced = details.AllMessages[start:totalMsgs]
				hasMore = (start > 0)
				nextOffset = start
			} else {
				isIncremental = true
				deltaFromOffset = deltaStart
				sliced = details.AllMessages[deltaStart:totalMsgs]
				hasMore = (deltaStart > 0)
				nextOffset = deltaStart
			}
		}
	} else if fromOffset >= 0 {
		// Range catch-up fetch for jumping directly to an earlier turn in the outline:
		// returns [targetStart : targetEnd), capped at maxRangeMessages per request.
		targetEnd := offset
		if targetEnd < 0 || targetEnd > totalMsgs {
			targetEnd = totalMsgs
		}
		targetStart := fromOffset
		if targetStart > targetEnd {
			targetStart = targetEnd
		}
		if targetEnd-targetStart > maxRangeMessages {
			targetStart = targetEnd - maxRangeMessages
		}
		sliced = details.AllMessages[targetStart:targetEnd]
		hasMore = (targetStart > 0)
		nextOffset = targetStart
	} else if offset < 0 {
		// Initial fetch: return latest 'limit' messages
		start := totalMsgs - limit
		if start < 0 {
			start = 0
		}
		sliced = details.AllMessages[start:totalMsgs]
		hasMore = (start > 0)
		nextOffset = start
	} else {
		// Paging back: return 'limit' messages before 'offset'
		targetEnd := offset
		if targetEnd > totalMsgs {
			targetEnd = totalMsgs
		}
		targetStart := targetEnd - limit
		if targetStart < 0 {
			targetStart = 0
		}
		sliced = details.AllMessages[targetStart:targetEnd]
		hasMore = (targetStart > 0)
		nextOffset = targetStart
	}
	if sliced == nil {
		sliced = []CascadeMessageItem{}
	}
	sliced = localizeTrajectoryMessagesForLang(sliced, uiLang)
	sliced = compactMessagesForMobileWire(sliced, defaultMobileWireBudgetBytes)
	pendingInteraction := LocalizePendingInteractionForLang(details.PendingInteraction, uiLang)
	turnOutline := localizeTurnOutlineForLang(details.TurnOutline, uiLang)
	duration := localizeDurationTextForLang(details.Duration, uiLang)
	errorMessage := localizeErrorMessageForLang(details.ErrorMessage, uiLang)

	sugResponses, sugSource := p.ResolveOrScheduleNextPrompt(cascadeID, &details, rawResp, false)
	desktopModel, desktopModelName := readDesktopSelectedModelCachedForPath(p.resolveAntigravitySubPath("antigravity_state.pbtxt"), time.Second)
	respBytes, err := json.Marshal(CascadeMessagesResponse{
		CascadeID:               cascadeID,
		Title:                   details.Title,
		Status:                  details.Status,
		HasError:                details.HasError,
		ErrorMessage:            errorMessage,
		Duration:                duration,
		TotalSteps:              details.TotalSteps,
		TotalTools:              details.TotalTools,
		TotalMessages:           totalMsgs,
		HasMore:                 hasMore,
		NextOffset:              nextOffset,
		HistoryEpoch:            historyEpoch,
		Incremental:             isIncremental,
		DeltaFromOffset:         deltaFromOffset,
		Truncated:               isTruncated,
		Messages:                sliced,
		TurnOutline:             turnOutline,
		QueuedMessages:          details.QueuedMessages,
		ScheduledMessages:       details.ScheduledMessages,
		QueueMode:               p.GetQueueMode(cascadeID),
		ManagedQueueEnabled:     p.GetManagedQueueEnabled(),
		DeliveryStrategy:        p.GetMessageDeliveryStrategy(),
		RunningTasks:            details.RunningTasks,
		Subagents:               details.Subagents,
		ParentConversation:      details.ParentConversation,
		SubagentRole:            details.SubagentRole,
		SubagentModel:           resolveSubagentSessionModel(cascadeID, &details),
		BranchOrigin:            details.BranchOrigin,
		SideQuestions:           details.SideQuestions,
		ActiveModel:             details.ActiveModel,
		ActiveModelName:         details.ActiveModelName,
		ModelDisplayName:        details.ModelDisplayName,
		DesktopActiveModel:      desktopModel,
		DesktopActiveModelName:  desktopModelName,
		StartedAt:               details.StartedAt,
		CascadeConfig:           details.CascadeConfig,
		CascadeConfigRaw:        details.CascadeConfigRaw,
		CanProceed:              details.CanProceed,
		ProceedDismissed:        details.ProceedDismissed,
		ErrorDismissed:          details.ErrorDismissed,
		InteractionDismissed:    details.InteractionDismissed,
		AttentionDismissed:      details.AttentionDismissed,
		AttentionRev:            details.AttentionRev,
		ProceedArtifactURI:      details.ProceedArtifactURI,
		PendingInteraction:      pendingInteraction,
		Swarm:                   p.ApplySwarmBriefTranslation(cascadeID, GetSwarmBrief(cascadeID), extractRequestLangHint(r), true),
		ContextMeter:            sanitizeContextMeterForClient(details.ContextMeter),
		SuggestedResponses:      sugResponses,
		SuggestedResponseSource: sugSource,
		TaskProgress:            details.TaskProgress,
		ActiveFocus:             details.ActiveFocus,
		ActiveFocusStarted:      details.ActiveFocusStarted,
		ActivePlan:              details.ActivePlan,
		LiveTextTranslations:    liveTranslations,
		IsScheduledTask:         details.IsScheduledTask,
		IsCloud:                 p.IsCloudCascade(cascadeID),
		CIRuns:                  p.cachedCIRunsForCascade(&details),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(respBytes)
	etag := fmt.Sprintf(`"mgy-%x"`, sum[:12])

	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

// ifNoneMatchMatches implements weak ETag comparison (RFC 9110 §13.1.2) so Cloudflare's
// automatic W/"..." conversion under gzip/zstd edge compression still hits 304 Not Modified.
func ifNoneMatchMatches(headerVal, currentETag string) bool {
	headerVal = strings.TrimSpace(headerVal)
	if headerVal == "" || currentETag == "" {
		return false
	}
	if headerVal == "*" {
		return true
	}
	normTarget := normalizeWeakETag(currentETag)
	for _, part := range strings.Split(headerVal, ",") {
		if normalizeWeakETag(part) == normTarget {
			return true
		}
	}
	return false
}

func normalizeWeakETag(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "W/") || strings.HasPrefix(s, "w/") {
		s = strings.TrimSpace(s[2:])
	}
	return s
}

// extractErrorText retrieves the most descriptive error message from a trajectory step.
func extractErrorText(s TrajectoryStep) string {
	if s.ErrorMessage != nil {
		e := s.ErrorMessage.Error
		userMsg := strings.TrimSpace(e.UserErrorMessage)
		shortErr := strings.TrimSpace(e.ShortError)
		modelErr := strings.TrimSpace(e.ModelErrorMessage)
		fullErr := strings.TrimSpace(e.FullError)

		if userMsg != "" && shortErr != "" && userMsg != shortErr && !strings.Contains(shortErr, userMsg) {
			return fmt.Sprintf("%s\n%s", userMsg, shortErr)
		}
		if shortErr != "" {
			return shortErr
		}
		if userMsg != "" {
			return userMsg
		}
		if modelErr != "" {
			return modelErr
		}
		if fullErr != "" {
			return fullErr
		}
	}
	if s.Error != nil {
		if s.Error.ShortError != "" {
			return s.Error.ShortError
		}
		if s.Error.FullError != "" {
			return s.Error.FullError
		}
	}
	return "Agent execution terminated due to error."
}

// isUserVisibleError determines whether an error step should be shown to the user.
// In the official Antigravity IDE, only errors with shouldShowUser == true are rendered in normal mode.
// Internal stream interruption retries and continuation errors (shouldShowModel == true) are hidden.
func isUserVisibleError(s TrajectoryStep) bool {
	if s.ErrorMessage != nil {
		if s.ErrorMessage.ShouldShowUser {
			return true
		}
		if s.ErrorMessage.ShouldShowModel {
			return false
		}
		if s.ErrorMessage.Error.IsBenign {
			return false
		}
		// If neither flag was set, check for known transient retry errors
		short := strings.ToLower(s.ErrorMessage.Error.ShortError)
		userMsg := strings.ToLower(s.ErrorMessage.Error.UserErrorMessage)
		if strings.Contains(short, "stream was interrupted") || strings.Contains(userMsg, "stream was interrupted") ||
			strings.Contains(short, "model produced invalid output") || strings.Contains(userMsg, "model produced invalid output") ||
			isExplicitRetryBackoffText(s.ErrorMessage.Error.ShortError) ||
			isExplicitRetryBackoffText(s.ErrorMessage.Error.UserErrorMessage) {
			return false
		}
		return true
	}
	if s.Error != nil {
		short := strings.ToLower(s.Error.ShortError)
		if strings.Contains(short, "stream was interrupted") || strings.Contains(short, "model produced invalid output") ||
			isExplicitRetryBackoffText(s.Error.ShortError) {
			return false
		}
		return true
	}
	return false
}

// SanitizeTitle cleans and formats any raw prompt or title to a concise, single-line title (max 36 runes).
func SanitizeTitle(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "未命名会话" {
		return ""
	}

	// Fast-path: strip XML metadata blocks if present
	if strings.Contains(s, "<ADDITIONAL_METADATA>") || strings.Contains(s, "<USER_SETTINGS_CHANGE>") {
		s = xmlMetaRegex.ReplaceAllString(s, "")
		s = strings.TrimSpace(s)
	}

	// Bound input length before regex/line scanning since the maximum title is only 36 runes
	if len(s) > 512 {
		r := []rune(s)
		if len(r) > 150 {
			s = string(r[:150])
		}
	}

	// Fast-path: only execute tag-stripping regex if '<' character exists
	if strings.IndexByte(s, '<') >= 0 {
		s = xmlTagRegex.ReplaceAllString(s, "")
		s = strings.TrimSpace(s)
	}

	lines := strings.Split(s, "\n")
	for _, l := range lines {
		line := strings.TrimSpace(l)
		if line != "" {
			runes := []rune(line)
			if len(runes) > 36 {
				return string(runes[:36]) + "..."
			}
			return line
		}
	}
	return ""
}

func extractTitleFromUserInput(s TrajectoryStep) string {
	if s.UserInput == nil {
		return ""
	}
	prompt := strings.TrimSpace(s.UserInput.UserResponse)
	if prompt == "" {
		extracted, _ := s.UserInput.ExtractTextAndSlashCommands()
		prompt = strings.TrimSpace(extracted)
	}
	if prompt == "" {
		if quotes := s.UserInput.ExtractQuotes(); len(quotes) > 0 {
			prompt = strings.TrimSpace(quotes[0].Content)
		}
	}
	return SanitizeTitle(prompt)
}

// SetLastKnownCascadeConfig caches the latest known valid cascade config.
func SetLastKnownCascadeConfig(cfg json.RawMessage) {
	if len(cfg) == 0 || string(cfg) == "null" || string(cfg) == "{}" {
		return
	}
	cfg = stripPermissionFieldsFromCascadeConfigBytes(cfg)
	defaultTrajCache.lastKnownConfigMu.Lock()
	defaultTrajCache.lastKnownConfig = cfg
	defaultTrajCache.lastKnownConfigMu.Unlock()
}

// SetCascadeModel records the active model name and cascadeConfig explicitly chosen/applied for a cascade.
func SetCascadeModel(cascadeID, modelName string, cfg json.RawMessage) {
	if cascadeID == "" {
		return
	}
	var cleanedCfg json.RawMessage
	if len(cfg) > 0 && string(cfg) != "null" && string(cfg) != "{}" {
		cleanedCfg = stripPermissionFieldsFromCascadeConfigBytes(cfg)
	}
	// Hold cascadeModelsMu across both map updates (consistent order: cascadeModelsMu -> cascadeConfigsMu)
	// so concurrent refreshes always observe a matching model + cascadeConfig pair.
	defaultTrajCache.cascadeModelsMu.Lock()
	if modelName != "" {
		if defaultTrajCache.cascadeModels == nil {
			defaultTrajCache.cascadeModels = make(map[string]cascadeModelSelection)
		}
		if len(defaultTrajCache.cascadeModels) > maxMetadataMapSize {
			// Trim half of entries when bound is reached
			count := 0
			for k := range defaultTrajCache.cascadeModels {
				delete(defaultTrajCache.cascadeModels, k)
				count++
				if count >= maxMetadataMapSize/2 {
					break
				}
			}
		}
		defaultTrajCache.cascadeModels[cascadeID] = cascadeModelSelection{
			model: modelName,
			at:    time.Now(),
		}
	}
	if len(cleanedCfg) != 0 {
		defaultTrajCache.cascadeConfigsMu.Lock()
		if defaultTrajCache.cascadeConfigs == nil {
			defaultTrajCache.cascadeConfigs = make(map[string]json.RawMessage)
		}
		if len(defaultTrajCache.cascadeConfigs) > maxMetadataMapSize {
			count := 0
			for k := range defaultTrajCache.cascadeConfigs {
				delete(defaultTrajCache.cascadeConfigs, k)
				count++
				if count >= maxMetadataMapSize/2 {
					break
				}
			}
		}
		defaultTrajCache.cascadeConfigs[cascadeID] = cleanedCfg
		defaultTrajCache.cascadeConfigsMu.Unlock()
	}
	defaultTrajCache.cascadeModelsMu.Unlock()
	if len(cleanedCfg) != 0 {
		SetLastKnownCascadeConfig(cleanedCfg)
	}
}

// GetCascadeModel retrieves any explicitly recorded model name and config for a cascade.
func GetCascadeModel(cascadeID string) (string, json.RawMessage) {
	if cascadeID == "" {
		return "", nil
	}
	defaultTrajCache.cascadeModelsMu.RLock()
	defer defaultTrajCache.cascadeModelsMu.RUnlock()
	model := defaultTrajCache.cascadeModels[cascadeID].model

	defaultTrajCache.cascadeConfigsMu.RLock()
	var cfg json.RawMessage
	if defaultTrajCache.cascadeConfigs != nil {
		cfg = defaultTrajCache.cascadeConfigs[cascadeID]
	}
	defaultTrajCache.cascadeConfigsMu.RUnlock()

	return model, cfg
}

// SetCascadePlanExecute records whether a cascade is known to be running in Plan & Execute
// (Orchestrator) mode so switching back to a regular model reliably clears planExecute even
// if the client's cascadeConfigRaw omitted planExecuteConfig.
func SetCascadePlanExecute(cascadeID string, enabled bool) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.cascadeModelsMu.Lock()
	defer defaultTrajCache.cascadeModelsMu.Unlock()
	if !enabled {
		if defaultTrajCache.cascadePlanExecute != nil {
			delete(defaultTrajCache.cascadePlanExecute, cascadeID)
		}
		return
	}
	if defaultTrajCache.cascadePlanExecute == nil {
		defaultTrajCache.cascadePlanExecute = make(map[string]bool)
	}
	if len(defaultTrajCache.cascadePlanExecute) > maxMetadataMapSize {
		count := 0
		for k := range defaultTrajCache.cascadePlanExecute {
			delete(defaultTrajCache.cascadePlanExecute, k)
			count++
			if count >= maxMetadataMapSize/2 {
				break
			}
		}
	}
	defaultTrajCache.cascadePlanExecute[cascadeID] = true
}

// IsCascadePlanExecute reports whether cascadeID was observed in Plan & Execute mode.
func IsCascadePlanExecute(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	defaultTrajCache.cascadeModelsMu.RLock()
	defer defaultTrajCache.cascadeModelsMu.RUnlock()
	if defaultTrajCache.cascadePlanExecute == nil {
		return false
	}
	return defaultTrajCache.cascadePlanExecute[cascadeID]
}

// SetCascadePlanExecuteSynced records the upstream 2xx-confirmed annotations.planExecute state
// for cascadeID so transient 503/timeout failures during UpdateConversationAnnotations are
// automatically retried on subsequent turns.
func SetCascadePlanExecuteSynced(cascadeID string, enabled bool) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.cascadeModelsMu.Lock()
	defer defaultTrajCache.cascadeModelsMu.Unlock()
	if defaultTrajCache.cascadePlanExecuteSynced == nil {
		defaultTrajCache.cascadePlanExecuteSynced = make(map[string]bool)
	}
	if len(defaultTrajCache.cascadePlanExecuteSynced) > maxMetadataMapSize {
		count := 0
		for k := range defaultTrajCache.cascadePlanExecuteSynced {
			delete(defaultTrajCache.cascadePlanExecuteSynced, k)
			count++
			if count >= maxMetadataMapSize/2 {
				break
			}
		}
	}
	defaultTrajCache.cascadePlanExecuteSynced[cascadeID] = enabled
}

// GetCascadePlanExecuteSynced returns the last upstream 2xx-confirmed annotations.planExecute
// value and whether a confirmed state has been recorded for cascadeID.
func GetCascadePlanExecuteSynced(cascadeID string) (bool, bool) {
	if cascadeID == "" {
		return false, false
	}
	defaultTrajCache.cascadeModelsMu.RLock()
	defer defaultTrajCache.cascadeModelsMu.RUnlock()
	if defaultTrajCache.cascadePlanExecuteSynced == nil {
		return false, false
	}
	val, ok := defaultTrajCache.cascadePlanExecuteSynced[cascadeID]
	return val, ok
}

// GetCascadeConfig retrieves the cascade config for the given conversation or falls back to last known.
func (p *Proxy) GetCascadeConfig(cascadeID string, port int, token string) json.RawMessage {
	return p.GetCascadeConfigContext(context.Background(), cascadeID, port, token)
}

func (p *Proxy) GetCascadeConfigContext(ctx context.Context, cascadeID string, port int, token string) json.RawMessage {
	if ctx == nil {
		ctx = context.Background()
	}
	if cascadeID != "" {
		if _, recordedCfg := GetCascadeModel(cascadeID); len(recordedCfg) > 0 {
			return recordedCfg
		}
	}
	if cascadeID != "" && port > 0 {
		if rawResp, err := p.fetchUpstreamTrajectoryWithContext(ctx, cascadeID, port, token); err == nil && rawResp != nil {
			metas := rawResp.Trajectory.ExecutorMetadatas
			for i := len(metas) - 1; i >= 0; i-- {
				cfg := metas[i].CascadeConfig
				if len(cfg) > 0 && string(cfg) != "null" && string(cfg) != "{}" {
					cleaned := stripPermissionFieldsFromCascadeConfigBytes(cfg)
					SetLastKnownCascadeConfig(cleaned)
					return cleaned
				}
			}
		}
	}
	if cascadeID == "" {
		defaultTrajCache.lastKnownConfigMu.RLock()
		defer defaultTrajCache.lastKnownConfigMu.RUnlock()
		if len(defaultTrajCache.lastKnownConfig) > 0 {
			return defaultTrajCache.lastKnownConfig
		}
	}
	return nil
}

func parseTime(str string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, str); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, str)
}

type cascadeMessagesAuxResult struct {
	sideQuestions  []SideQuestionCardItem
	queuedMessages []QueuedMessageItem
	contextMeter   *ContextMeterItem
}

func (p *Proxy) fetchCascadeMessagesAuxConcurrently(
	ctx context.Context,
	cascadeID string,
	allMessages []CascadeMessageItem,
	port int,
	token string,
	uiLang string,
	wantSideQuestions bool,
) cascadeMessagesAuxResult {
	var out cascadeMessagesAuxResult
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		if wantSideQuestions {
			out.sideQuestions, _ = p.buildSideQuestionCardsForLangFast(cascadeID, allMessages, uiLang)
		}
		if qm, ok := p.PeekCachedPendingMessages(cascadeID); ok {
			out.queuedMessages = qm
		}
		if cm, ok := p.peekCachedUpstreamGeneratorMetadata(cascadeID); ok {
			out.contextMeter = cm
		}
		return out
	}

	var timedOut atomic.Bool
	remaining := 0

	var sideCh chan []BtwSideQuestionEntry
	if wantSideQuestions {
		sideCh = make(chan []BtwSideQuestionEntry, 1)
		remaining++
		cid, pPort, pTok := cascadeID, port, token
		safeGo("cascadeMessages.sideQuestions", func() {
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer bgCancel()
			entries := p.collectSideQuestionEntries(bgCtx, cid, pPort, pTok)
			sideCh <- entries
			if timedOut.Load() && len(entries) > 0 {
				p.notifyStreamTouch(cid)
			}
		})
	}

	queuedCh := make(chan []QueuedMessageItem, 1)
	remaining++
	{
		cid, pPort, pTok := cascadeID, port, token
		safeGo("cascadeMessages.pendingMessages", func() {
			qm := p.GetCachedOrFetchPendingMessages(cid, pPort, pTok)
			queuedCh <- qm
			if timedOut.Load() && len(qm) > 0 {
				p.notifyStreamTouch(cid)
			}
		})
	}

	metaCh := make(chan *ContextMeterItem, 1)
	remaining++
	{
		cid, pPort, pTok := cascadeID, port, token
		safeGo("cascadeMessages.generatorMetadata", func() {
			bgCtx, bgCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer bgCancel()
			m := p.fetchUpstreamGeneratorMetadataContext(bgCtx, cid, pPort, pTok)
			metaCh <- m
			if timedOut.Load() && m != nil {
				p.notifyStreamTouch(cid)
			}
		})
	}

	budget := cascadeMessagesAuxBudget
	if budget <= 0 {
		budget = 500 * time.Millisecond
	}
	timer := time.NewTimer(budget)
	defer timer.Stop()

	gotSide := !wantSideQuestions
	gotQueued := false
	gotMeta := false
	var sideEntries []BtwSideQuestionEntry

	for remaining > 0 {
		select {
		case entries := <-sideCh:
			sideEntries = entries
			gotSide = true
			sideCh = nil
			remaining--
		case qm := <-queuedCh:
			out.queuedMessages = qm
			gotQueued = true
			queuedCh = nil
			remaining--
		case m := <-metaCh:
			out.contextMeter = m
			gotMeta = true
			metaCh = nil
			remaining--
		case <-timer.C:
			timedOut.Store(true)
			remaining = 0
		case <-ctx.Done():
			remaining = 0
		}
	}

	if wantSideQuestions {
		if gotSide {
			out.sideQuestions = formatSideQuestionCards(cascadeID, sideEntries, allMessages, uiLang)
		} else {
			out.sideQuestions, _ = p.buildSideQuestionCardsForLangFast(cascadeID, allMessages, uiLang)
		}
	}
	if !gotQueued {
		if stale, ok := p.PeekCachedPendingMessages(cascadeID); ok {
			out.queuedMessages = stale
		}
	}
	if !gotMeta {
		if stale, ok := p.peekCachedUpstreamGeneratorMetadata(cascadeID); ok {
			out.contextMeter = stale
		}
	}
	return out
}

func formatDuration(sec int) string {
	if sec <= 0 {
		return "0秒"
	}
	hours := sec / 3600
	minutes := (sec % 3600) / 60
	seconds := sec % 60
	if hours > 0 {
		return fmt.Sprintf("%d小时%d分", hours, minutes)
	} else if minutes > 0 {
		return fmt.Sprintf("%d分%d秒", minutes, seconds)
	}
	return fmt.Sprintf("%d秒", seconds)
}
