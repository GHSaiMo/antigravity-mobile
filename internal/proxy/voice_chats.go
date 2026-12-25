package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// upstreamVoiceChatLineRole accepts both protojson enum strings ("ROLE_USER") and integer enum values (1).
type upstreamVoiceChatLineRole string

func (r *upstreamVoiceChatLineRole) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*r = ""
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*r = upstreamVoiceChatLineRole(strings.TrimSpace(s))
		return nil
	}
	var n int
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	switch n {
	case 1:
		*r = "ROLE_USER"
	case 2:
		*r = "ROLE_VOICE"
	case 3:
		*r = "ROLE_HANDOFF"
	default:
		*r = "ROLE_UNSPECIFIED"
	}
	return nil
}

type upstreamVoiceChatLine struct {
	Role        upstreamVoiceChatLineRole `json:"role"`
	Text        string                    `json:"text"`
	Time        string                    `json:"time"`
	SpokenChars int                       `json:"spokenChars,omitempty"`
}

type upstreamVoiceChat struct {
	StartedAt      string                  `json:"startedAt"`
	StoppedAt      string                  `json:"stoppedAt"`
	Lines          []upstreamVoiceChatLine `json:"lines"`
	Summary        string                  `json:"summary"`
	SummaryPoints  []string                `json:"summaryPoints"`
	SummaryPending bool                    `json:"summaryPending"`
}

type upstreamVoiceChatsResp struct {
	Chats []upstreamVoiceChat `json:"chats"`
}

type cachedVoiceChatsEntry struct {
	chats          []upstreamVoiceChat
	fetchedAt      time.Time
	sig            string
	summaryPending bool
}

type voiceChatsCacheStore struct {
	mu                   sync.RWMutex
	entries              map[string]cachedVoiceChatsEntry
	storageDisabledUntil map[int]time.Time
	activeCalls          map[string]int
	recentUntil          map[string]time.Time
}

const maxVoiceChatsCacheEntries = 256

var (
	defaultVoiceChatsCache = &voiceChatsCacheStore{
		entries:              make(map[string]cachedVoiceChatsEntry),
		storageDisabledUntil: make(map[int]time.Time),
		activeCalls:          make(map[string]int),
		recentUntil:          make(map[string]time.Time),
	}
	voiceChatsFlights flightGroup[[]upstreamVoiceChat]
)

func pruneExpiredVoiceChatMapsLocked(now time.Time) int {
	pruned := 0
	for cid, until := range defaultVoiceChatsCache.recentUntil {
		if !now.Before(until) {
			delete(defaultVoiceChatsCache.recentUntil, cid)
			pruned++
		}
	}
	for port, until := range defaultVoiceChatsCache.storageDisabledUntil {
		if !now.Before(until) {
			delete(defaultVoiceChatsCache.storageDisabledUntil, port)
			pruned++
		}
	}
	return pruned
}

// SweepVoiceChatsCache reclaims expired voice-call freshness markers and disabled-port tombstones.
func SweepVoiceChatsCache(now time.Time) int {
	if now.IsZero() {
		now = time.Now()
	}
	defaultVoiceChatsCache.mu.Lock()
	pruned := pruneExpiredVoiceChatMapsLocked(now)
	defaultVoiceChatsCache.mu.Unlock()
	return pruned
}

// ClearVoiceChatsCache invalidates the cached /voice/chats payload for cascadeID.
func ClearVoiceChatsCache(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	defaultVoiceChatsCache.mu.Lock()
	delete(defaultVoiceChatsCache.entries, cid)
	delete(defaultVoiceChatsCache.recentUntil, cid)
	defaultVoiceChatsCache.mu.Unlock()
}

// MarkVoiceCallActive tracks active live /voice/ws sessions for cascadeID and extends
// short-TTL freshness when a call starts or ends.
func MarkVoiceCallActive(cascadeID string, active bool) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	now := time.Now()
	defaultVoiceChatsCache.mu.Lock()
	if active {
		defaultVoiceChatsCache.activeCalls[cid]++
		defaultVoiceChatsCache.recentUntil[cid] = now.Add(30 * time.Second)
	} else {
		if cur := defaultVoiceChatsCache.activeCalls[cid]; cur <= 1 {
			delete(defaultVoiceChatsCache.activeCalls, cid)
		} else {
			defaultVoiceChatsCache.activeCalls[cid] = cur - 1
		}
		defaultVoiceChatsCache.recentUntil[cid] = now.Add(25 * time.Second)
	}
	if len(defaultVoiceChatsCache.recentUntil) > 64 {
		pruneExpiredVoiceChatMapsLocked(now)
	}
	defaultVoiceChatsCache.mu.Unlock()
}

// TouchVoiceCallRecent extends the post-call fast-refresh window for cascadeID.
func TouchVoiceCallRecent(cascadeID string, window time.Duration) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || window <= 0 {
		return
	}
	now := time.Now()
	until := now.Add(window)
	defaultVoiceChatsCache.mu.Lock()
	if prev, ok := defaultVoiceChatsCache.recentUntil[cid]; !ok || until.After(prev) {
		defaultVoiceChatsCache.recentUntil[cid] = until
	}
	if len(defaultVoiceChatsCache.recentUntil) > 64 {
		pruneExpiredVoiceChatMapsLocked(now)
	}
	defaultVoiceChatsCache.mu.Unlock()
}

// IsVoiceCallActive reports whether cascadeID currently has an active /voice/ws connection.
func IsVoiceCallActive(cascadeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return false
	}
	defaultVoiceChatsCache.mu.RLock()
	active := defaultVoiceChatsCache.activeCalls[cid] > 0
	defaultVoiceChatsCache.mu.RUnlock()
	return active
}

// IsCascadeRecentlyVoiceActive reports whether cascadeID is in a voice call or recently ended one.
func IsCascadeRecentlyVoiceActive(cascadeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return false
	}
	now := time.Now()
	defaultVoiceChatsCache.mu.RLock()
	active := defaultVoiceChatsCache.activeCalls[cid] > 0
	recentUntil := defaultVoiceChatsCache.recentUntil[cid]
	defaultVoiceChatsCache.mu.RUnlock()
	return active || now.Before(recentUntil)
}

// HasPendingVoiceSummary reports whether the latest cached /voice/chats for cascadeID
// still has an async AI call summary pending generation.
func HasPendingVoiceSummary(cascadeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return false
	}
	defaultVoiceChatsCache.mu.RLock()
	entry, ok := defaultVoiceChatsCache.entries[cid]
	defaultVoiceChatsCache.mu.RUnlock()
	return ok && entry.summaryPending
}

func (p *Proxy) voiceChatsSignature(cascadeID string) string {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return ""
	}
	defaultVoiceChatsCache.mu.RLock()
	entry, ok := defaultVoiceChatsCache.entries[cid]
	active := defaultVoiceChatsCache.activeCalls[cid] > 0
	defaultVoiceChatsCache.mu.RUnlock()
	if !ok {
		if active {
			return "v:active"
		}
		return ""
	}
	if active {
		return "v:active:" + entry.sig
	}
	return entry.sig
}

func computeVoiceChatsSignature(chats []upstreamVoiceChat) (string, bool) {
	if len(chats) == 0 {
		return "0", false
	}
	h := newFNV64()
	h.num(len(chats))
	pending := false
	for i := range chats {
		c := &chats[i]
		h.str(c.StartedAt)
		h.str(c.StoppedAt)
		h.str(c.Summary)
		h.flag(c.SummaryPending)
		if c.SummaryPending {
			pending = true
		}
		h.num(len(c.SummaryPoints))
		for _, pt := range c.SummaryPoints {
			h.str(pt)
		}
		h.num(len(c.Lines))
		for j := range c.Lines {
			ln := &c.Lines[j]
			h.str(string(ln.Role))
			h.str(ln.Text)
			h.str(ln.Time)
			h.num(ln.SpokenChars)
		}
	}
	return strconv.FormatUint(uint64(h), 36), pending
}

func peekCachedVoiceChats(cascadeID string, maxAge time.Duration) ([]upstreamVoiceChat, bool) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return nil, false
	}
	defaultVoiceChatsCache.mu.RLock()
	entry, ok := defaultVoiceChatsCache.entries[cid]
	defaultVoiceChatsCache.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if maxAge > 0 && time.Since(entry.fetchedAt) > maxAge {
		return nil, false
	}
	return entry.chats, true
}

func isVoiceChatsStorageDisabled(port int) bool {
	if port <= 0 {
		return true
	}
	defaultVoiceChatsCache.mu.RLock()
	until := defaultVoiceChatsCache.storageDisabledUntil[port]
	defaultVoiceChatsCache.mu.RUnlock()
	return time.Now().Before(until)
}

func markVoiceChatsStorageDisabled(port int, d time.Duration) {
	if port <= 0 {
		return
	}
	now := time.Now()
	defaultVoiceChatsCache.mu.Lock()
	defaultVoiceChatsCache.storageDisabledUntil[port] = now.Add(d)
	if len(defaultVoiceChatsCache.storageDisabledUntil) > 32 {
		pruneExpiredVoiceChatMapsLocked(now)
	}
	defaultVoiceChatsCache.mu.Unlock()
}

func (p *Proxy) fetchUpstreamVoiceChats(ctx context.Context, cascadeID string, port int, token string, maxAge time.Duration) []upstreamVoiceChat {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || port <= 0 || isVoiceChatsStorageDisabled(port) {
		return nil
	}
	if maxAge > 0 {
		if cached, ok := peekCachedVoiceChats(cid, maxAge); ok {
			return cached
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	chats, err := voiceChatsFlights.doCtx(ctx, fmt.Sprintf("%d:%s", port, cid), func() ([]upstreamVoiceChat, error) {
		reqCtx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
		defer cancel()

		endpoint := p.upstreamURL(port, "/voice/chats?conversation_id="+url.QueryEscape(cid))
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}
		req.Header.Set("Cache-Control", "no-store")

		client := p.shortClient
		if client == nil {
			client = &http.Client{Timeout: 1200 * time.Millisecond}
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound {
			drainResponseBody(resp.Body)
			markVoiceChatsStorageDisabled(port, 60*time.Second)
			return nil, nil
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			return nil, fmt.Errorf("/voice/chats HTTP %d", resp.StatusCode)
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
		if err != nil {
			return nil, err
		}
		var parsed upstreamVoiceChatsResp
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, err
		}

		sig, pending := computeVoiceChatsSignature(parsed.Chats)
		now := time.Now()
		defaultVoiceChatsCache.mu.Lock()
		if _, exists := defaultVoiceChatsCache.entries[cid]; !exists && len(defaultVoiceChatsCache.entries) >= maxVoiceChatsCacheEntries {
			oldestKey := ""
			var oldestAt time.Time
			for k, v := range defaultVoiceChatsCache.entries {
				if oldestKey == "" || v.fetchedAt.Before(oldestAt) {
					oldestKey = k
					oldestAt = v.fetchedAt
				}
			}
			if oldestKey != "" {
				delete(defaultVoiceChatsCache.entries, oldestKey)
			}
		}
		defaultVoiceChatsCache.entries[cid] = cachedVoiceChatsEntry{
			chats:          parsed.Chats,
			fetchedAt:      now,
			sig:            sig,
			summaryPending: pending,
		}
		defaultVoiceChatsCache.mu.Unlock()
		return parsed.Chats, nil
	})
	if err != nil {
		// Fall back to stale cached chats if available so UI never flickers on transient timeout.
		if stale, ok := peekCachedVoiceChats(cid, 0); ok {
			return stale
		}
		return nil
	}
	return chats
}

func hasVoiceTurnMessageInSlice(msgs []CascadeMessageItem) bool {
	for i := range msgs {
		m := &msgs[i]
		if m.isVoiceTurn || m.VoiceChat != nil {
			return true
		}
		if m.Type == "user" || m.Role == "user" {
			txt := m.Text
			if txt == "" {
				txt = m.Content
			}
			if isVoiceTurnMessage(txt, nil) {
				return true
			}
		}
	}
	return false
}

// enrichDetailsWithVoiceChats fetches (or peeks) /voice/chats for cascadeID and merges any
// persisted real-time voice call transcripts into details.AllMessages + TurnOutline.
func (p *Proxy) enrichDetailsWithVoiceChats(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	details *TrajectoryDetails,
	allowAsyncMiss bool,
) {
	if p == nil || details == nil || details.ParentConversation != "" {
		return
	}
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		cid = strings.TrimSpace(details.CascadeID)
	}
	if cid == "" || port <= 0 || isVoiceChatsStorageDisabled(port) {
		return
	}

	recentOrPending := IsCascadeRecentlyVoiceActive(cid) || HasPendingVoiceSummary(cid)
	maxAge := 25 * time.Second
	if recentOrPending {
		maxAge = 900 * time.Millisecond
	}

	var chats []upstreamVoiceChat
	if cached, ok := peekCachedVoiceChats(cid, maxAge); ok {
		chats = cached
	} else if allowAsyncMiss && !recentOrPending && !hasVoiceTurnMessageInSlice(details.AllMessages) {
		// Avoid adding cold latency to ordinary text conversations on first stream frame;
		// fetch /voice/chats in the background and wake the stream only if voice records exist.
		if stale, ok := peekCachedVoiceChats(cid, 0); ok {
			chats = stale
		}
		pPort, pTok := port, token
		safeGo("streamHub.voiceChats", func() {
			if fetched := p.fetchUpstreamVoiceChats(context.Background(), cid, pPort, pTok, 0); len(fetched) > 0 {
				p.notifyStreamTouch(cid)
			}
		})
	} else {
		chats = p.fetchUpstreamVoiceChats(ctx, cid, port, token, maxAge)
	}

	if len(chats) == 0 {
		return
	}
	mergeVoiceChatsIntoDetails(details, chats)
}

func normalizeVoiceChatLineRole(role upstreamVoiceChatLineRole) string {
	switch strings.ToUpper(strings.TrimSpace(string(role))) {
	case "ROLE_USER", "USER":
		return "user"
	case "ROLE_VOICE", "VOICE", "AI", "ASSISTANT", "TALKER":
		return "ai"
	case "ROLE_HANDOFF", "HANDOFF":
		return "handoff"
	default:
		return ""
	}
}

func formatVoiceChatFallbackText(vc *VoiceChatItem) string {
	if vc == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("<voice_call_context>\n")
	for _, ln := range vc.Lines {
		if ln.Role != "user" && ln.Role != "ai" {
			continue
		}
		text := strings.TrimSpace(ln.Text)
		if text == "" {
			continue
		}
		if ln.Role == "user" {
			sb.WriteString("user: ")
		} else {
			sb.WriteString("voice: ")
		}
		sb.WriteString(text)
		sb.WriteByte('\n')
	}
	sb.WriteString("</voice_call_context>")
	return sb.String()
}

type voiceWorkMilestone struct {
	at        time.Time
	toolCount int
	durSec    int
}

func collectWorkMilestonesInWindow(msgs []CascadeMessageItem, startT, endT time.Time) []voiceWorkMilestone {
	var out []voiceWorkMilestone
	for i := range msgs {
		m := &msgs[i]
		if m.Type != "tools" && m.Type != "agent" {
			continue
		}
		tsStr := m.Timestamp
		if tsStr == "" {
			tsStr = m.StartedAt
		}
		t, ok := parseStepTimestamp(tsStr)
		if !ok {
			continue
		}
		if !startT.IsZero() && t.Before(startT.Add(-2*time.Second)) {
			continue
		}
		if !endT.IsZero() && t.After(endT.Add(15*time.Second)) {
			continue
		}
		if m.Type == "tools" && m.ToolCount > 0 {
			durSec := 0
			if startAt, okS := parseStepTimestamp(m.StartedAt); okS && t.After(startAt) {
				durSec = int(t.Sub(startAt).Round(time.Second).Seconds())
			}
			out = append(out, voiceWorkMilestone{at: t, toolCount: m.ToolCount, durSec: durSec})
		} else if m.Type == "agent" && m.DurationMs >= 1000 {
			if len(out) > 0 && t.Sub(out[len(out)-1].at) >= 0 && t.Sub(out[len(out)-1].at) <= 60*time.Second && out[len(out)-1].durSec == 0 {
				out[len(out)-1].durSec = int((m.DurationMs + 500) / 1000)
			}
		}
	}
	return out
}

func formatWorkMilestoneText(toolCount, durSec int) string {
	switch {
	case toolCount > 0 && durSec > 0:
		return fmt.Sprintf("已执行 %d 项操作 · %ds", toolCount, durSec)
	case toolCount > 0:
		return fmt.Sprintf("已执行 %d 项操作", toolCount)
	case durSec > 0:
		return fmt.Sprintf("后台处理 · %ds", durSec)
	default:
		return ""
	}
}

func buildVoiceChatMessageItem(chat upstreamVoiceChat, idx int, existingMsgs []CascadeMessageItem) (CascadeMessageItem, time.Time, time.Time, bool) {
	startedAt := strings.TrimSpace(chat.StartedAt)
	stoppedAt := strings.TrimSpace(chat.StoppedAt)
	startT, hasStart := parseStepTimestamp(startedAt)
	stopT, hasStop := parseStepTimestamp(stoppedAt)

	lines := make([]VoiceChatLineItem, 0, len(chat.Lines))
	spokenCount := 0
	for _, raw := range chat.Lines {
		role := normalizeVoiceChatLineRole(raw.Role)
		text := strings.TrimSpace(raw.Text)
		if role == "" || role == "handoff" || text == "" {
			continue
		}
		if !hasStart && raw.Time != "" {
			if lt, ok := parseStepTimestamp(raw.Time); ok {
				startT, hasStart = lt, true
				startedAt = raw.Time
			}
		}
		if len(lines) > 0 && lines[len(lines)-1].Role == role && lines[len(lines)-1].Text == text {
			continue
		}
		lines = append(lines, VoiceChatLineItem{
			Role:        role,
			Text:        text,
			Time:        strings.TrimSpace(raw.Time),
			SpokenChars: raw.SpokenChars,
		})
		spokenCount++
	}

	summary := strings.TrimSpace(chat.Summary)
	var summaryPoints []string
	for _, pt := range chat.SummaryPoints {
		if s := strings.TrimSpace(pt); s != "" {
			summaryPoints = append(summaryPoints, s)
		}
	}
	if spokenCount == 0 && summary == "" && len(summaryPoints) == 0 {
		return CascadeMessageItem{}, time.Time{}, time.Time{}, false
	}

	// Interleave concise work-duration milestones inside lines when tool execution happened mid-call.
	if len(lines) >= 2 && hasStart {
		milestones := collectWorkMilestonesInWindow(existingMsgs, startT, stopT)
		if len(milestones) > 0 {
			mergedLines := make([]VoiceChatLineItem, 0, len(lines)+len(milestones))
			mIdx := 0
			for li, ln := range lines {
				if lt, ok := parseStepTimestamp(ln.Time); ok && li > 0 {
					for mIdx < len(milestones) && !milestones[mIdx].at.After(lt) {
						if label := formatWorkMilestoneText(milestones[mIdx].toolCount, milestones[mIdx].durSec); label != "" {
							mergedLines = append(mergedLines, VoiceChatLineItem{
								Role: "work",
								Text: label,
								Time: milestones[mIdx].at.UTC().Format(time.RFC3339),
							})
						}
						mIdx++
					}
				}
				mergedLines = append(mergedLines, ln)
			}
			lines = mergedLines
		}
	}

	durationSec := 0
	if hasStart && hasStop && stopT.After(startT) {
		durationSec = int(stopT.Sub(startT).Round(time.Second).Seconds())
	} else if hasStart && len(lines) >= 2 {
		if lastT, ok := parseStepTimestamp(lines[len(lines)-1].Time); ok && lastT.After(startT) {
			durationSec = int(lastT.Sub(startT).Round(time.Second).Seconds())
		}
	}

	vc := &VoiceChatItem{
		StartedAt:      startedAt,
		StoppedAt:      stoppedAt,
		DurationSec:    durationSec,
		Summary:        summary,
		SummaryPoints:  summaryPoints,
		SummaryPending: chat.SummaryPending,
		Lines:          lines,
	}

	idSuffix := strconv.Itoa(idx)
	if hasStart {
		idSuffix = strconv.FormatInt(startT.UnixMilli(), 10)
	}
	fallbackText := formatVoiceChatFallbackText(vc)
	if fallbackText == "" {
		fallbackText = summary
	}

	item := CascadeMessageItem{
		ID:        "voice-chat-" + idSuffix,
		Type:      "user",
		Role:      "user",
		Text:      fallbackText,
		Content:   fallbackText,
		Timestamp: startedAt,
		VoiceChat: vc,
	}
	return item, startT, stopT, true
}

// mergeVoiceChatsIntoDetails merges persisted /voice/chats records into details.AllMessages
// chronologically (copy-on-write, never mutating cached parse buffers) and converges duplicate
// trajectory voice_turn user bubbles in the same call window while preserving all executed
// tool batches and agent replies.
func mergeVoiceChatsIntoDetails(details *TrajectoryDetails, chats []upstreamVoiceChat) bool {
	if details == nil || len(chats) == 0 {
		return false
	}

	type preparedChat struct {
		item   CascadeMessageItem
		startT time.Time
		stopT  time.Time
		seq    int
	}
	prepared := make([]preparedChat, 0, len(chats))
	seenIDs := make(map[string]bool, len(chats))
	for i, c := range chats {
		item, startT, stopT, ok := buildVoiceChatMessageItem(c, i, details.AllMessages)
		if !ok {
			continue
		}
		if seenIDs[item.ID] {
			item.ID = fmt.Sprintf("%s-%d", item.ID, i)
		}
		seenIDs[item.ID] = true
		prepared = append(prepared, preparedChat{
			item:   item,
			startT: startT,
			stopT:  stopT,
			seq:    i,
		})
	}
	if len(prepared) == 0 {
		return false
	}
	sort.SliceStable(prepared, func(i, j int) bool {
		if !prepared[i].startT.IsZero() && !prepared[j].startT.IsZero() {
			if !prepared[i].startT.Equal(prepared[j].startT) {
				return prepared[i].startT.Before(prepared[j].startT)
			}
		}
		return prepared[i].seq < prepared[j].seq
	})

	// Clone AllMessages before mutating (shared ParseTrajectoryDetailsCached slice is immutable).
	msgs := make([]CascadeMessageItem, len(details.AllMessages))
	copy(msgs, details.AllMessages)

	isVoiceBubble := func(m *CascadeMessageItem) bool {
		if m.Type != "user" && m.Role != "user" {
			return false
		}
		if m.isVoiceTurn {
			return true
		}
		txt := m.Text
		if txt == "" {
			txt = m.Content
		}
		return isVoiceTurnMessage(txt, nil)
	}

	msgTime := func(m *CascadeMessageItem) (time.Time, bool) {
		if ts := strings.TrimSpace(m.Timestamp); ts != "" {
			if t, ok := parseStepTimestamp(ts); ok {
				return t, true
			}
		}
		if ts := strings.TrimSpace(m.StartedAt); ts != "" {
			if t, ok := parseStepTimestamp(ts); ok {
				return t, true
			}
		}
		return time.Time{}, false
	}

	dropIdx := make(map[int]bool)
	replaceAt := make(map[int]CascadeMessageItem)
	unmatched := make([]preparedChat, 0, len(prepared))

	for _, pc := range prepared {
		if pc.startT.IsZero() {
			unmatched = append(unmatched, pc)
			continue
		}
		winStart := pc.startT.Add(-15 * time.Second)
		winEnd := pc.stopT.Add(30 * time.Second)
		if pc.stopT.IsZero() {
			winEnd = time.Time{}
		}
		firstMatch := -1
		for i := range msgs {
			if dropIdx[i] {
				continue
			}
			if _, alreadyReplaced := replaceAt[i]; alreadyReplaced {
				continue
			}
			if !isVoiceBubble(&msgs[i]) {
				continue
			}
			t, ok := msgTime(&msgs[i])
			if !ok {
				continue
			}
			if t.Before(winStart) {
				continue
			}
			if !winEnd.IsZero() && t.After(winEnd) {
				continue
			}
			if firstMatch < 0 {
				firstMatch = i
			} else {
				// Hide subsequent redundant voice_turn injections belonging to the same call window.
				dropIdx[i] = true
			}
		}
		if firstMatch >= 0 {
			replaceAt[firstMatch] = pc.item
		} else {
			unmatched = append(unmatched, pc)
		}
	}

	result := make([]CascadeMessageItem, 0, len(msgs)+len(unmatched))
	for i := range msgs {
		if dropIdx[i] {
			continue
		}
		if repl, ok := replaceAt[i]; ok {
			result = append(result, repl)
		} else {
			result = append(result, msgs[i])
		}
	}

	// Insert unmatched voice chats chronologically by timestamp.
	for _, pc := range unmatched {
		if pc.startT.IsZero() || len(result) == 0 {
			result = append(result, pc.item)
			continue
		}
		insertPos := len(result)
		for i := range result {
			if t, ok := msgTime(&result[i]); ok && t.After(pc.startT) {
				insertPos = i
				break
			}
		}
		result = append(result, CascadeMessageItem{})
		copy(result[insertPos+1:], result[insertPos:])
		result[insertPos] = pc.item
	}

	details.AllMessages = result
	details.TurnOutline = buildTurnOutline(result)

	if details.Title == "" || isUntitledPlaceholderTitle(details.Title) {
		for _, pc := range prepared {
			if s := firstTwoLinesTruncated(pc.item.VoiceChat.Summary, 40); s != "" {
				details.Title = s
				break
			}
			for _, ln := range pc.item.VoiceChat.Lines {
				if ln.Role == "user" {
					if s := firstTwoLinesTruncated(ln.Text, 40); s != "" {
						details.Title = s
						break
					}
				}
			}
			if details.Title != "" && !isUntitledPlaceholderTitle(details.Title) {
				break
			}
		}
	}
	return true
}

// inspectVoiceServerFrame performs zero-allocation protobuf wire inspection on an upstream
// /voice/ws VoiceServerMessage binary frame. It extracts SessionStatus.cascade_id (field 2 -> field 6)
// and reports whether the frame carries dialogue/status activity (status, transcript, user speech,
// or ask_question_progress) so the gateway can wake subscribed cascade streams during an active call.
func inspectVoiceServerFrame(frame []byte) (cascadeID string, hasDialogueActivity bool) {
	cascadeID, hasDialogueActivity, _ = inspectVoiceServerFrameEx(frame)
	return cascadeID, hasDialogueActivity
}

// inspectVoiceServerFrameEx extends inspectVoiceServerFrame to also report whether the frame
// carries non-empty upstream voice_audio (field 1) PCM bytes.
func inspectVoiceServerFrameEx(frame []byte) (cascadeID string, hasDialogueActivity bool, hasAudio bool) {
	i := 0
	n := len(frame)
	for i < n {
		tag, next := readProtoVarint(frame, i)
		if next <= i {
			return cascadeID, hasDialogueActivity, hasAudio
		}
		i = next
		fieldNum := tag >> 3
		wireType := tag & 0x07
		switch wireType {
		case 0:
			_, next = readProtoVarint(frame, i)
			if next <= i {
				return cascadeID, hasDialogueActivity, hasAudio
			}
			i = next
		case 1:
			if i+8 > n {
				return cascadeID, hasDialogueActivity, hasAudio
			}
			i += 8
		case 5:
			if i+4 > n {
				return cascadeID, hasDialogueActivity, hasAudio
			}
			i += 4
		case 2:
			length, next := readProtoVarint(frame, i)
			if next <= i || length > uint64(n-next) {
				return cascadeID, hasDialogueActivity, hasAudio
			}
			sub := frame[next : next+int(length)]
			i = next + int(length)
			switch fieldNum {
			case 1: // voice_audio (24kHz PCM16LE)
				if len(sub) > 0 {
					hasAudio = true
				}
			case 2: // status (SessionStatus)
				hasDialogueActivity = true
				if cid := extractVoiceSessionStatusCascadeID(sub); cid != "" {
					cascadeID = cid
				}
			case 7, 8, 11: // voice_transcript, user_speech, ask_question_progress
				hasDialogueActivity = true
			}
		default:
			return cascadeID, hasDialogueActivity, hasAudio
		}
	}
	return cascadeID, hasDialogueActivity, hasAudio
}

func extractVoiceSessionStatusCascadeID(sub []byte) string {
	i := 0
	n := len(sub)
	for i < n {
		tag, next := readProtoVarint(sub, i)
		if next <= i {
			return ""
		}
		i = next
		fieldNum := tag >> 3
		wireType := tag & 0x07
		switch wireType {
		case 0:
			_, next = readProtoVarint(sub, i)
			if next <= i {
				return ""
			}
			i = next
		case 1:
			if i+8 > n {
				return ""
			}
			i += 8
		case 5:
			if i+4 > n {
				return ""
			}
			i += 4
		case 2:
			length, next := readProtoVarint(sub, i)
			if next <= i || length > uint64(n-next) {
				return ""
			}
			val := sub[next : next+int(length)]
			i = next + int(length)
			if fieldNum == 6 {
				return strings.TrimSpace(string(val))
			}
		default:
			return ""
		}
	}
	return ""
}

func readProtoVarint(b []byte, offset int) (uint64, int) {
	var x uint64
	var s uint
	for i := offset; i < len(b) && i < offset+10; i++ {
		c := b[i]
		if c < 0x80 {
			if i == offset+9 && c > 1 {
				return 0, offset
			}
			return x | uint64(c)<<s, i + 1
		}
		x |= uint64(c&0x7f) << s
		s += 7
	}
	return 0, offset
}
