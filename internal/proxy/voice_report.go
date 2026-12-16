package proxy

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

const (
	// voiceTaskReportFieldNumber is a gateway-originated VoiceServerMessage extension field (wire type 2).
	// Legacy iOS, Android, and Web clients skip unknown wireType=2 fields automatically, ensuring
	// 100% backward compatibility.
	voiceTaskReportFieldNumber = 15
)

var (
	// voiceTaskReportObserveWindow is the grace period after a task reaches a terminal/approval state
	// during which the gateway waits to see if upstream /voice/ws speaks proactively before sending
	// a fallback VoiceTaskReport frame. Overridable in tests.
	voiceTaskReportObserveWindow = 4 * time.Second

	// voiceTaskReportRecentAudioGrace treats upstream voice_audio received shortly before a task
	// completion transition as upstream already speaking about the result.
	voiceTaskReportRecentAudioGrace = 1500 * time.Millisecond

	voiceCodeFenceRe     = regexp.MustCompile("(?s)```.*?```")
	voiceMarkdownLinkRe  = regexp.MustCompile(`\[([^\]]+)\]\((?:https?://|file://)[^)]+\)`)
	voiceBareURLRe       = regexp.MustCompile(`https?://\S+`)
	voiceMarkdownNoiseRe = regexp.MustCompile(`(?m)^[\s>#*\-+]+|[*_~` + "`" + `]+`)
	voiceWhitespaceRe    = regexp.MustCompile(`\s+`)
)

// VoiceTaskReportEvent describes a verified task terminal/approval state change eligible for
// fallback spoken reporting on an active /voice/ws session.
type VoiceTaskReportEvent struct {
	CascadeID string
	EventType string // "completed" | "failed" | "action" | "proceed"
	Title     string
	Summary   string
	StepCount int
	DedupKey  string
}

type activeVoiceSession struct {
	id              uint64
	mu              sync.Mutex
	cascadeID       string
	writer          *wsConnWriter
	closed          bool
	lastServerAudio time.Time
	lastReportKey   string
	lastReportAt    time.Time
	pendingGen      uint64
	pendingTimer    *time.Timer
}

type voiceSessionRegistry struct {
	mu        sync.Mutex
	nextID    uint64
	byCascade map[string]map[uint64]*activeVoiceSession
}

func (r *voiceSessionRegistry) register(cascadeID string, writer *wsConnWriter) *activeVoiceSession {
	cid := strings.TrimSpace(cascadeID)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	sess := &activeVoiceSession{
		id:        r.nextID,
		cascadeID: cid,
		writer:    writer,
	}
	if cid != "" {
		if r.byCascade == nil {
			r.byCascade = make(map[string]map[uint64]*activeVoiceSession)
		}
		if r.byCascade[cid] == nil {
			r.byCascade[cid] = make(map[uint64]*activeVoiceSession)
		}
		r.byCascade[cid][sess.id] = sess
	}
	return sess
}

func (r *voiceSessionRegistry) rebind(sess *activeVoiceSession, newCascadeID string) {
	if sess == nil {
		return
	}
	nextCID := strings.TrimSpace(newCascadeID)
	r.mu.Lock()
	defer r.mu.Unlock()
	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		return
	}
	oldCID := sess.cascadeID
	if oldCID == nextCID {
		sess.mu.Unlock()
		return
	}
	sess.cascadeID = nextCID
	sess.mu.Unlock()

	if oldCID != "" {
		if group := r.byCascade[oldCID]; group != nil {
			delete(group, sess.id)
			if len(group) == 0 {
				delete(r.byCascade, oldCID)
			}
		}
	}
	if nextCID != "" {
		if r.byCascade == nil {
			r.byCascade = make(map[string]map[uint64]*activeVoiceSession)
		}
		if r.byCascade[nextCID] == nil {
			r.byCascade[nextCID] = make(map[uint64]*activeVoiceSession)
		}
		r.byCascade[nextCID][sess.id] = sess
	}
}

func (r *voiceSessionRegistry) unregister(sess *activeVoiceSession) {
	if sess == nil {
		return
	}
	r.mu.Lock()
	sess.mu.Lock()
	sess.closed = true
	cid := sess.cascadeID
	if sess.pendingTimer != nil {
		sess.pendingTimer.Stop()
		sess.pendingTimer = nil
	}
	sess.pendingGen++
	sess.mu.Unlock()

	if cid != "" {
		if group := r.byCascade[cid]; group != nil {
			delete(group, sess.id)
			if len(group) == 0 {
				delete(r.byCascade, cid)
			}
		}
	}
	r.mu.Unlock()
}

func (r *voiceSessionRegistry) noteServerAudio(sess *activeVoiceSession, at time.Time) {
	if sess == nil {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	sess.mu.Lock()
	if !sess.closed {
		if at.After(sess.lastServerAudio) {
			sess.lastServerAudio = at
		}
		if sess.pendingTimer != nil {
			sess.pendingTimer.Stop()
			sess.pendingTimer = nil
			sess.pendingGen++
		}
	}
	sess.mu.Unlock()
}

func (r *voiceSessionRegistry) snapshotForCascade(cascadeID string) []*activeVoiceSession {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	group := r.byCascade[cid]
	if len(group) == 0 {
		return nil
	}
	out := make([]*activeVoiceSession, 0, len(group))
	for _, s := range group {
		out = append(out, s)
	}
	return out
}

func (r *voiceSessionRegistry) notifyTaskEvent(ev VoiceTaskReportEvent) {
	cid := strings.TrimSpace(ev.CascadeID)
	if cid == "" {
		return
	}
	ev.CascadeID = cid
	ev.EventType = strings.ToLower(strings.TrimSpace(ev.EventType))
	if ev.EventType == "" {
		return
	}
	ev.Title = SanitizeVoiceSpokenSummary(ev.Title, 80)
	ev.Summary = SanitizeVoiceSpokenSummary(ev.Summary, 160)

	sessions := r.snapshotForCascade(cid)
	if len(sessions) == 0 {
		return
	}

	dedupKey := strings.TrimSpace(ev.DedupKey)
	if dedupKey == "" {
		dedupKey = fmt.Sprintf("%s:%d:%s", ev.EventType, ev.StepCount, ev.Title)
	}
	observeWindow := voiceTaskReportObserveWindow
	if observeWindow < 0 {
		observeWindow = 0
	}
	recentGrace := voiceTaskReportRecentAudioGrace
	if recentGrace < 0 {
		recentGrace = 0
	}
	eventAt := time.Now()
	frame := encodeVoiceTaskReportFrame(ev)

	for _, sess := range sessions {
		sess.mu.Lock()
		if sess.closed || sess.writer == nil {
			sess.mu.Unlock()
			continue
		}
		if sess.lastReportKey == dedupKey && !sess.lastReportAt.IsZero() && eventAt.Sub(sess.lastReportAt) < 10*time.Minute {
			sess.mu.Unlock()
			continue
		}
		if !sess.lastServerAudio.IsZero() && !sess.lastServerAudio.Before(eventAt.Add(-recentGrace)) {
			// Upstream already started speaking about this turn; avoid duplicate announcement.
			sess.mu.Unlock()
			continue
		}
		if sess.pendingTimer != nil {
			sess.pendingTimer.Stop()
			sess.pendingTimer = nil
		}
		sess.pendingGen++
		gen := sess.pendingGen
		targetSess := sess
		targetFrame := frame
		targetKey := dedupKey

		deliver := func() {
			targetSess.mu.Lock()
			if targetSess.closed || targetSess.pendingGen != gen || targetSess.writer == nil {
				targetSess.mu.Unlock()
				return
			}
			targetSess.pendingTimer = nil
			if !targetSess.lastServerAudio.IsZero() && !targetSess.lastServerAudio.Before(eventAt.Add(-recentGrace)) {
				targetSess.mu.Unlock()
				return
			}
			targetSess.lastReportKey = targetKey
			targetSess.lastReportAt = time.Now()
			writer := targetSess.writer
			targetSess.mu.Unlock()

			if err := writer.WriteMessage(websocket.BinaryMessage, targetFrame); err != nil {
				slog.Debug("[VoiceReport] Skipped fallback report write on closing voice socket", "cascadeId", shortCascadeID(cid), "err", err)
			}
		}

		if observeWindow == 0 {
			sess.mu.Unlock()
			deliver()
			continue
		}
		sess.pendingTimer = time.AfterFunc(observeWindow, deliver)
		sess.mu.Unlock()
	}
}

func (p *Proxy) registerVoiceSession(cascadeID string, writer *wsConnWriter) *activeVoiceSession {
	if p == nil {
		return nil
	}
	return p.voiceSessions.register(cascadeID, writer)
}

func (p *Proxy) rebindVoiceSession(sess *activeVoiceSession, newCascadeID string) {
	if p == nil || sess == nil {
		return
	}
	p.voiceSessions.rebind(sess, newCascadeID)
}

func (p *Proxy) unregisterVoiceSession(sess *activeVoiceSession) {
	if p == nil || sess == nil {
		return
	}
	p.voiceSessions.unregister(sess)
}

func (p *Proxy) noteVoiceSessionServerAudio(sess *activeVoiceSession, at time.Time) {
	if p == nil || sess == nil {
		return
	}
	p.voiceSessions.noteServerAudio(sess, at)
}

// NotifyVoiceTaskEvent schedules a fallback spoken report on any active /voice/ws session
// attached to ev.CascadeID if upstream /voice/ws does not speak proactively within the
// observation window.
func (p *Proxy) NotifyVoiceTaskEvent(ev VoiceTaskReportEvent) {
	if p == nil {
		return
	}
	p.voiceSessions.notifyTaskEvent(ev)
}

// SetVoiceTaskReportObserveWindowForTest overrides the observation grace window for tests
// and returns a restore callback.
func SetVoiceTaskReportObserveWindowForTest(observe, recentGrace time.Duration) func() {
	prevObs := voiceTaskReportObserveWindow
	prevGrace := voiceTaskReportRecentAudioGrace
	voiceTaskReportObserveWindow = observe
	voiceTaskReportRecentAudioGrace = recentGrace
	return func() {
		voiceTaskReportObserveWindow = prevObs
		voiceTaskReportRecentAudioGrace = prevGrace
	}
}

// encodeVoiceTaskReportFrame encodes a gateway-originated VoiceTaskReport into VoiceServerMessage
// field 15 (wireType 2, tag 0x7A):
//
//	message VoiceTaskReport {
//	  string event_type = 1;
//	  string title      = 2;
//	  string summary    = 3;
//	  int32  step_count = 4;
//	  string cascade_id = 5;
//	}
func encodeVoiceTaskReportFrame(ev VoiceTaskReportEvent) []byte {
	var inner []byte
	appendStringField := func(fieldNum byte, val string) {
		if val == "" {
			return
		}
		inner = append(inner, (fieldNum<<3)|2)
		inner = appendProtoVarint(inner, uint64(len(val)))
		inner = append(inner, val...)
	}
	appendStringField(1, ev.EventType)
	appendStringField(2, ev.Title)
	appendStringField(3, ev.Summary)
	if ev.StepCount > 0 {
		inner = append(inner, (4<<3)|0) // field 4, varint
		inner = appendProtoVarint(inner, uint64(ev.StepCount))
	}
	appendStringField(5, ev.CascadeID)

	outer := make([]byte, 0, len(inner)+4)
	outer = append(outer, (voiceTaskReportFieldNumber<<3)|2) // 0x7A
	outer = appendProtoVarint(outer, uint64(len(inner)))
	outer = append(outer, inner...)
	return outer
}

// decodeVoiceTaskReportFrame decodes a VoiceServerMessage frame containing field 15 (VoiceTaskReport).
func decodeVoiceTaskReportFrame(frame []byte) (VoiceTaskReportEvent, bool) {
	i := 0
	n := len(frame)
	for i < n {
		tag, next := readProtoVarint(frame, i)
		if next <= i {
			return VoiceTaskReportEvent{}, false
		}
		i = next
		fieldNum := tag >> 3
		wireType := tag & 0x07
		switch wireType {
		case 0:
			_, next = readProtoVarint(frame, i)
			if next <= i {
				return VoiceTaskReportEvent{}, false
			}
			i = next
		case 1:
			if i+8 > n {
				return VoiceTaskReportEvent{}, false
			}
			i += 8
		case 5:
			if i+4 > n {
				return VoiceTaskReportEvent{}, false
			}
			i += 4
		case 2:
			length, next := readProtoVarint(frame, i)
			if next <= i || length > uint64(n-next) {
				return VoiceTaskReportEvent{}, false
			}
			sub := frame[next : next+int(length)]
			i = next + int(length)
			if fieldNum == voiceTaskReportFieldNumber {
				return decodeVoiceTaskReportPayload(sub), true
			}
		default:
			return VoiceTaskReportEvent{}, false
		}
	}
	return VoiceTaskReportEvent{}, false
}

func decodeVoiceTaskReportPayload(sub []byte) VoiceTaskReportEvent {
	var ev VoiceTaskReportEvent
	i := 0
	n := len(sub)
	for i < n {
		tag, next := readProtoVarint(sub, i)
		if next <= i {
			break
		}
		i = next
		fieldNum := tag >> 3
		wireType := tag & 0x07
		switch wireType {
		case 0:
			v, next := readProtoVarint(sub, i)
			if next <= i {
				return ev
			}
			i = next
			if fieldNum == 4 {
				ev.StepCount = int(v)
			}
		case 1:
			if i+8 > n {
				return ev
			}
			i += 8
		case 5:
			if i+4 > n {
				return ev
			}
			i += 4
		case 2:
			length, next := readProtoVarint(sub, i)
			if next <= i || length > uint64(n-next) {
				return ev
			}
			val := string(sub[next : next+int(length)])
			i = next + int(length)
			switch fieldNum {
			case 1:
				ev.EventType = val
			case 2:
				ev.Title = val
			case 3:
				ev.Summary = val
			case 5:
				ev.CascadeID = val
			}
		default:
			return ev
		}
	}
	return ev
}

// SanitizeVoiceSpokenSummary strips code blocks, URLs, and Markdown punctuation from text so TTS
// produces natural, concise speech within maxRunes.
func SanitizeVoiceSpokenSummary(raw string, maxRunes int) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = voiceCodeFenceRe.ReplaceAllString(s, " ")
	s = voiceMarkdownLinkRe.ReplaceAllString(s, "$1")
	s = voiceBareURLRe.ReplaceAllString(s, "")
	s = voiceMarkdownNoiseRe.ReplaceAllString(s, "")
	s = voiceWhitespaceRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	if s == "" || maxRunes <= 0 {
		return s
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	cut := runes[:maxRunes]
	// Prefer a clean sentence boundary in the second half of the budget.
	minSentenceIdx := maxRunes / 3
	for idx := len(cut) - 1; idx >= minSentenceIdx; idx-- {
		switch cut[idx] {
		case '。', '！', '？', '.', '!', '?':
			return strings.TrimSpace(string(cut[:idx+1]))
		}
	}
	return strings.TrimSpace(string(cut)) + "…"
}

// ExtractVoiceCompletionSummary extracts a concise spoken summary from the final Agent reply
// in details.AllMessages.
func ExtractVoiceCompletionSummary(details *TrajectoryDetails) string {
	if details == nil {
		return ""
	}
	for i := len(details.AllMessages) - 1; i >= 0; i-- {
		m := details.AllMessages[i]
		if m.Type != "agent" && m.Type != "assistant" {
			continue
		}
		if summary := SanitizeVoiceSpokenSummary(m.Text, 120); summary != "" {
			return summary
		}
	}
	return ""
}

// ExtractVoiceActionSummary extracts a concise spoken prompt from a PendingInteraction.
func ExtractVoiceActionSummary(pi *PendingInteraction) string {
	if pi == nil {
		return ""
	}
	for _, candidate := range []string{
		pi.Title,
		pi.Description,
		pi.Target,
		pi.Action,
	} {
		if cleaned := SanitizeVoiceSpokenSummary(candidate, 80); cleaned != "" {
			return cleaned
		}
	}
	if len(pi.Questions) > 0 {
		if cleaned := SanitizeVoiceSpokenSummary(pi.Questions[0].Question, 80); cleaned != "" {
			return cleaned
		}
	}
	return ""
}
