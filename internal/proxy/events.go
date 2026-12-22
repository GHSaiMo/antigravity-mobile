package proxy

import (
	"compress/flate"
	"context"
	"encoding/json"
	"hash/fnv"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/i18n"
	"github.com/gorilla/websocket"
)

// Conversation-list change events (GET /gateway/events, WebSocket).
//
// Clients used to poll GetAllCascadeTrajectories every 4-10s to notice status changes. This channel
// only tells them *when* to refetch: frames carry a revision number, never list data, so the list
// endpoint (filtering, title enrichment, tombstones) stays the single source of truth.
//
//	server -> client: {"type":"hello","rev":N}    on connect (client should fetch once)
//	                  {"type":"changed","rev":N}  the list changed since the last frame
//	                  {"type":"beat","rev":N,"ts":ms,"desktop":"ok|down|unknown"}  app-level heartbeat
//
// WebSocket Ping/Pong is invisible to client code, so "beat" (every eventsBeatInterval, and at once when
// the desktop state flips) lets clients show a live "connected to the computer" indicator.
//
// Change detection runs only while at least one client is subscribed, so an idle gateway does no
// extra work, and all subscribers share one detector.
// eventsPollInterval and eventsNudgeSpacing are variables only so tests can shorten them.
var (
	eventsPollInterval = 1500 * time.Millisecond
	// eventsNudgeSpacing bounds how often mutating RPCs (the desktop UI fires bursts of them) can force a re-check.
	eventsNudgeSpacing = 400 * time.Millisecond
	// eventsBeatInterval is how often a heartbeat frame is sent; clients treat 2 missed beats as unstable.
	eventsBeatInterval = 5 * time.Second
	// eventsDesktopCheckInterval is how often the desktop state is sampled to push flips immediately.
	eventsDesktopCheckInterval = 1 * time.Second
)

const (
	eventsPingInterval = 20 * time.Second // below typical tunnel/proxy idle timeouts
	eventsReadTimeout  = 45 * time.Second
	eventsWriteTimeout = 5 * time.Second
)

// EventsAlert carries a verified task-lifecycle notification from notifier.Watcher to Web clients.
type EventsAlert struct {
	Kind              string `json:"kind"` // "done" | "action" | "error"
	CascadeID         string `json:"cascadeId,omitempty"`
	Title             string `json:"title,omitempty"`
	Body              string `json:"body,omitempty"`
	ConversationTitle string `json:"conversationTitle,omitempty"`
	WorkspaceName     string `json:"workspaceName,omitempty"`
	Summary           string `json:"summary,omitempty"`
	StepCount         int    `json:"stepCount,omitempty"`
}

// SummariesDeltaPayload carries incremental conversation-list upserts and removals for
// /gateway/events?delta=1 clients so 500+ session lists update in O(|delta|) instead of full refetches.
type SummariesDeltaPayload struct {
	BaseRev       uint64                     `json:"baseRev"`
	Upserted      map[string]json.RawMessage `json:"upserted,omitempty"`
	Removed       []string                   `json:"removed,omitempty"`
	ArchivedCount *int                       `json:"archivedCount,omitempty"`
}

// AccountEventPayload carries real-time account switch or quota refresh signals across all clients.
type AccountEventPayload struct {
	Email  string `json:"email,omitempty"`
	Epoch  uint64 `json:"epoch"`
	Reason string `json:"reason,omitempty"`
}

type eventsFrame struct {
	Type           string                 `json:"type"`
	Rev            uint64                 `json:"rev"`
	TS             int64                  `json:"ts,omitempty"`        // server unix ms (beat/hello/alert/drafts_changed/ui_preferences_changed/conversation_order_changed/summaries_delta/account_switched/quota_changed)
	Desktop        string                 `json:"desktop,omitempty"`   // ok | down | unknown (beat/hello)
	Unchanged      bool                   `json:"unchanged,omitempty"` // true on hello when client's sinceRev matches current rev
	Alert          *EventsAlert           `json:"alert,omitempty"`     // present when Type == "alert"
	Draft          *DraftChangeEvent      `json:"draft,omitempty"`     // present when Type == "drafts_changed"
	BgTaskSig      string                 `json:"bgTaskSig,omitempty"` // short hash of active background tasks on beat/changed/summaries_delta frames
	SummariesDelta *SummariesDeltaPayload `json:"summariesDelta,omitempty"`
	Account        *AccountEventPayload   `json:"account,omitempty"`
	OrderRev       uint64                 `json:"orderRev,omitempty"`
	UIPrefsRev     uint64                 `json:"uiPrefsRev,omitempty"`
	DraftsRev      uint64                 `json:"draftsRev,omitempty"`
	AccountEpoch   uint64                 `json:"accountEpoch,omitempty"`
}

// desktopState reports whether the desktop language_server is reachable: "ok", "down" or "unknown"
// (no inspector wired in).
func (p *Proxy) desktopState() string {
	if p.insp == nil {
		return "unknown"
	}
	if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
		return "ok"
	}
	return "down"
}

type summariesDeltaMsg struct {
	rev   uint64
	delta *SummariesDeltaPayload
}

type accountEventMsg struct {
	typ     string
	payload AccountEventPayload
}

type eventSub struct {
	wantDelta       bool
	excludeArchived bool
	langHint        string
	wake            chan struct{}          // capacity 1: bursts of changes coalesce into one frame
	deltas          chan summariesDeltaMsg // incremental summaries_delta frames for ?delta=1 clients
	accountEvents   chan accountEventMsg   // real-time account_switched / quota_changed broadcasts
	alerts          chan EventsAlert       // verified task completion/approval/error alerts
	drafts          chan DraftChangeEvent  // real-time cross-device roaming draft updates
	uiPrefs         chan int64             // capacity 1: coalesced ui_preferences_changed timestamp
	convOrder       chan int64             // capacity 1: coalesced conversation_order_changed timestamp
}

// eventsHub fans change notifications out to subscribers. The zero value is ready to use.
type eventsHub struct {
	mu                sync.Mutex
	subs              map[*eventSub]struct{}
	rev               uint64
	sig               uint64
	hasSig            bool
	lastKnownSig      uint64
	hasLastKnownSig   bool
	cancel            context.CancelFunc
	nudge             chan struct{}
	orderRev          uint64
	uiPrefsRev        uint64
	draftsRev          uint64
	accountEpoch       uint64
	syncedCockpitEpoch bool
	accountSwitchSink  func(email string, epoch uint64, reason string)
	quotaChangeSink    func(email string, epoch uint64, reason string)
}

func (h *eventsHub) watermarks() (rev, orderRev, uiPrefsRev, draftsRev, accountEpoch uint64) {
	h.mu.Lock()
	rev = h.rev
	orderRev = h.orderRev
	uiPrefsRev = h.uiPrefsRev
	draftsRev = h.draftsRev
	accountEpoch = h.accountEpoch
	syncedCockpit := h.syncedCockpitEpoch
	h.mu.Unlock()
	if accountEpoch == 0 {
		accountEpoch = cockpit.CurrentAccountEpoch()
	} else if syncedCockpit {
		if ep := cockpit.CurrentAccountEpoch(); ep > accountEpoch {
			accountEpoch = ep
		}
	}
	return rev, orderRev, uiPrefsRev, draftsRev, accountEpoch
}

func (h *eventsHub) currentRev() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rev
}

func (h *eventsHub) currentRevAndHasSig() (uint64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rev, h.hasSig
}

// subscribe registers a standard subscriber; the first one starts the detector via start.
func (h *eventsHub) subscribe(start func(ctx context.Context, nudge <-chan struct{})) (*eventSub, func()) {
	return h.subscribeWithOptions(start, false, false, "")
}

func (h *eventsHub) subscribeWithOptions(start func(ctx context.Context, nudge <-chan struct{}), wantDelta bool, excludeArchived bool, langHint string) (*eventSub, func()) {
	s := &eventSub{
		wantDelta:       wantDelta,
		excludeArchived: excludeArchived,
		langHint:        strings.TrimSpace(langHint),
		wake:            make(chan struct{}, 1),
		deltas:          make(chan summariesDeltaMsg, 8),
		accountEvents:   make(chan accountEventMsg, 8),
		alerts:          make(chan EventsAlert, 16),
		drafts:          make(chan DraftChangeEvent, 32),
		uiPrefs:         make(chan int64, 1),
		convOrder:       make(chan int64, 1),
	}
	h.mu.Lock()
	if h.subs == nil {
		h.subs = make(map[*eventSub]struct{})
	}
	h.subs[s] = struct{}{}
	if len(h.subs) == 1 {
		ctx, cancel := context.WithCancel(context.Background())
		h.cancel = cancel
		h.nudge = make(chan struct{}, 1)
		h.hasSig = false // re-baseline: do not report changes that happened while nobody listened
		nudgeCh := h.nudge
		safeGo("events.detector", func() {
			start(ctx, nudgeCh)
		})
	}
	h.mu.Unlock()

	return s, func() {
		h.mu.Lock()
		delete(h.subs, s)
		if len(h.subs) == 0 && h.cancel != nil {
			h.cancel()
			h.cancel = nil
			h.nudge = nil
		}
		h.mu.Unlock()
	}
}

// observe records a new list signature and notifies all subscribers when it differs from the last one.
func (h *eventsHub) observe(sig uint64) {
	changed, _, _, needFull, needActive := h.observeWithDelta(sig)
	if changed && (needFull || needActive) {
		h.wakeDeltaSubs()
	}
}

// observeWithDelta records a new list signature, wakes non-delta subscribers immediately,
// and tells the caller which ?delta=1 subscriber buckets are waiting for a summaries_delta frame.
func (h *eventsHub) observeWithDelta(sig uint64) (changed bool, prevRev uint64, newRev uint64, needFullDelta bool, needActiveDelta bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.hasSig {
		h.sig, h.hasSig = sig, true
		if h.hasLastKnownSig && h.lastKnownSig != sig {
			h.rev++
		}
		h.lastKnownSig, h.hasLastKnownSig = sig, true
		return false, h.rev, h.rev, false, false
	}
	if sig == h.sig {
		return false, h.rev, h.rev, false, false
	}
	h.sig = sig
	h.lastKnownSig, h.hasLastKnownSig = sig, true
	prevRev = h.rev
	h.rev++
	newRev = h.rev
	for s := range h.subs {
		if s.wantDelta {
			if s.excludeArchived {
				needActiveDelta = true
			} else {
				needFullDelta = true
			}
			continue
		}
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	return true, prevRev, newRev, needFullDelta, needActiveDelta
}

func (h *eventsHub) wakeDeltaSubs() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !s.wantDelta {
			continue
		}
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
}

func (h *eventsHub) publishSummariesDelta(rev uint64, delta *SummariesDeltaPayload) {
	h.publishSummariesDeltas(rev, delta, delta)
}

func (h *eventsHub) publishSummariesDeltas(rev uint64, fullDelta *SummariesDeltaPayload, activeDelta *SummariesDeltaPayload) {
	h.publishSummariesDeltasWithFilter(rev, fullDelta, activeDelta, nil)
}

func (h *eventsHub) publishSummariesDeltasWithFilter(rev uint64, fullDelta *SummariesDeltaPayload, activeDelta *SummariesDeltaPayload, allowDelta func(langHint string) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !s.wantDelta {
			continue
		}
		if allowDelta != nil && !allowDelta(s.langHint) {
			// Subscribers whose effective title translation locale differs from the shared delta
			// (e.g. English clients on a gateway with Chinese live title translation enabled)
			// wake with "changed" so they fetch their own locale-isolated list.
			select {
			case s.wake <- struct{}{}:
			default:
			}
			continue
		}
		delta := fullDelta
		if s.excludeArchived {
			delta = activeDelta
		}
		if delta == nil {
			select {
			case s.wake <- struct{}{}:
			default:
			}
			continue
		}
		select {
		case s.deltas <- summariesDeltaMsg{rev: rev, delta: delta}:
		default:
			// Slow delta client: drop queued deltas and fall back safely to full-list "changed".
			for {
				select {
				case <-s.deltas:
				default:
					goto wakeSlow
				}
			}
		wakeSlow:
			select {
			case s.wake <- struct{}{}:
			default:
			}
		}
	}
}

// BroadcastAccountEvent pushes account_switched or quota_changed to all connected /gateway/events clients.
func (h *eventsHub) broadcastAccountEvent(typ string, payload AccountEventPayload) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if typ == "account_switched" {
		if payload.Epoch > h.accountEpoch {
			h.accountEpoch = payload.Epoch
		} else {
			h.accountEpoch++
		}
	}
	msg := accountEventMsg{typ: typ, payload: payload}
	for s := range h.subs {
		select {
		case s.accountEvents <- msg:
		default:
			// Drop oldest queued account event so the newest epoch always wins.
			select {
			case <-s.accountEvents:
			default:
			}
			select {
			case s.accountEvents <- msg:
			default:
			}
		}
	}
}

// requestCheck asks a running detector to re-check immediately (e.g. right after a mutating RPC).
func (h *eventsHub) requestCheck() {
	h.mu.Lock()
	n := h.nudge
	h.mu.Unlock()
	if n == nil {
		return
	}
	select {
	case n <- struct{}{}:
	default:
	}
}

func (h *eventsHub) broadcastAlert(al EventsAlert) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		select {
		case s.alerts <- al:
		default:
		}
	}
}

func (h *eventsHub) broadcastDraft(ev DraftChangeEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.draftsRev++
	for s := range h.subs {
		select {
		case s.drafts <- ev:
		default:
		}
	}
}

func sendCoalescedTimestamp(ch chan int64, ts int64) {
	select {
	case ch <- ts:
	default:
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- ts:
		default:
		}
	}
}

// notifyEnrichedChange advances rev and wakes all subscribers when async trajectory enrichment
// populates fresh needsInput / hasError / title metadata into the summary enrichment store.
func (h *eventsHub) notifyEnrichedChange() {
	_, _, needFull, needActive := h.notifyEnrichedChangeWithDelta()
	if needFull || needActive {
		h.wakeDeltaSubs()
	}
}

func (h *eventsHub) notifyEnrichedChangeWithDelta() (prevRev uint64, newRev uint64, needFullDelta bool, needActiveDelta bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	prevRev = h.rev
	h.rev++
	newRev = h.rev
	if len(h.subs) == 0 {
		return prevRev, newRev, false, false
	}
	for s := range h.subs {
		if s.wantDelta {
			if s.excludeArchived {
				needActiveDelta = true
			} else {
				needFullDelta = true
			}
			continue
		}
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	return prevRev, newRev, needFullDelta, needActiveDelta
}

var (
	reAlertCodeFence    = regexp.MustCompile("(?s)```[a-zA-Z0-9_-]*\\n?(.*?)```")
	reAlertMarkdownLink = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]+\)`)
	reAlertInlineCode   = regexp.MustCompile("`([^`]+)`")
	reAlertHeading      = regexp.MustCompile(`(?m)^[ \t]*#{1,6}[ \t]+`)
	reAlertQuoteBullet  = regexp.MustCompile(`(?m)^[ \t]*(?:>+[ \t]*|[-*+][ \t]+|\d+\.[ \t]+)`)
	reAlertMultiSpace   = regexp.MustCompile(`\s+`)
)

func stripMarkdownForAlertSummary(raw string, maxRunes int) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = reAlertCodeFence.ReplaceAllString(s, " ")
	s = reAlertMarkdownLink.ReplaceAllString(s, "$1")
	s = reAlertInlineCode.ReplaceAllString(s, "$1")
	s = reAlertHeading.ReplaceAllString(s, "")
	s = reAlertQuoteBullet.ReplaceAllString(s, "")
	s = strings.NewReplacer("**", "", "__", "", "~~", "", "|", " ").Replace(s)
	s = reAlertMultiSpace.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	if maxRunes <= 0 {
		maxRunes = 140
	}
	runes := []rune(s)
	if len(runes) > maxRunes {
		return strings.TrimSpace(string(runes[:maxRunes-1])) + "…"
	}
	return s
}

func workspaceNameFromURI(rawURI string) string {
	s := strings.TrimSpace(rawURI)
	if s == "" {
		return ""
	}
	if u, err := url.Parse(s); err == nil && u.Path != "" {
		s = u.Path
	}
	s = strings.TrimRight(s, "/\\")
	if s == "" {
		return ""
	}
	base := path.Base(strings.ReplaceAll(s, "\\", "/"))
	if base == "." || base == "/" {
		return ""
	}
	return base
}

func extractAlertMetaFromDetails(kind string, details *TrajectoryDetails) (convTitle, workspaceName, summary string, stepCount int) {
	if details == nil {
		return "", "", "", 0
	}
	if t := strings.TrimSpace(details.Title); t != "" && !isUntitledPlaceholderTitle(t) {
		convTitle = t
	}
	workspaceName = workspaceNameFromURI(details.WorkspaceURI)
	stepCount = details.TotalSteps

	switch kind {
	case "action":
		if pi := details.PendingInteraction; pi != nil && !details.InteractionDismissed {
			for _, cand := range []string{pi.Target, pi.Title, pi.Description} {
				if cleaned := stripMarkdownForAlertSummary(cand, 140); cleaned != "" {
					summary = cleaned
					break
				}
			}
			if summary == "" && len(pi.Questions) > 0 {
				summary = stripMarkdownForAlertSummary(pi.Questions[0].Question, 140)
			}
		} else if details.CanProceed && !details.ProceedDismissed {
			summary = i18n.T20(
				"方案已就绪，等待确认 Proceed 继续执行",
				"方案已就緒，等待確認 Proceed 繼續執行",
				"Plan is ready — waiting for Proceed confirmation",
				"プランの準備が完了しました。Proceed の確認待ちです",
				"Plan hazır — devam etmek için Proceed onayı bekleniyor",
				"Kế hoạch đã sẵn sàng — đang chờ xác nhận Tiếp tục",
				"계획이 준비되었습니다 — 계속 진행 확인 대기 중",
				"Plano pronto — aguardando confirmação para Prosseguir",
				"План готов — ожидается подтверждение Proceed для продолжения",
				"El plan está listo — esperando confirmación de Proceed para continuar",
				"Plan ist bereit — warte auf Proceed-Bestätigung zum Fortfahren",
				"Le plan est prêt — en attente de confirmation pour continuer",
				"Rencana siap — menunggu konfirmasi Lanjutkan",
				"แผนพร้อมแล้ว — รอการยืนยันเพื่อดำเนินการต่อ",
				"Il piano è pronto — in attesa della conferma Proceed per continuare",
				"Plan jest gotowy — oczekiwanie na potwierdzenie Proceed, aby kontynuować",
				"الخطة جاهزة — بانتظار تأكيد المتابعة",
				"План готовий — очікування підтвердження Proceed для продовження",
				"התוכנית מוכנה — ממתין לאישור Proceed כדי להמשיך",
				"Pelan sedia — menunggu pengesahan Proceed untuk diteruskan",
			)
		}
	case "error":
		if details.ErrorDismissed {
			return convTitle, workspaceName, "", stepCount
		}
		if cleaned := stripMarkdownForAlertSummary(details.ErrorMessage, 140); cleaned != "" {
			summary = cleaned
		}
		if summary == "" {
			for i := len(details.AllMessages) - 1; i >= 0; i-- {
				m := details.AllMessages[i]
				if m.Type == "error" {
					cand := strings.TrimSpace(m.Text)
					if cand == "" {
						cand = strings.TrimSpace(m.Content)
					}
					if cleaned := stripMarkdownForAlertSummary(cand, 140); cleaned != "" {
						summary = cleaned
						break
					}
				}
			}
		}
	}

	if summary == "" {
		for i := len(details.AllMessages) - 1; i >= 0; i-- {
			m := details.AllMessages[i]
			if m.Type != "agent" && m.Role != "assistant" {
				continue
			}
			cand := strings.TrimSpace(m.Text)
			if cand == "" {
				cand = strings.TrimSpace(m.Content)
			}
			if cleaned := stripMarkdownForAlertSummary(cand, 140); cleaned != "" {
				summary = cleaned
				break
			}
		}
	}
	if summary == "" && details.TaskProgress != nil {
		for _, cand := range []string{details.TaskProgress.TaskSummary, details.TaskProgress.TaskStatus} {
			if cleaned := stripMarkdownForAlertSummary(cand, 140); cleaned != "" {
				summary = cleaned
				break
			}
		}
	}
	if summary == "" {
		summary = stripMarkdownForAlertSummary(details.ActiveFocus, 140)
	}
	return convTitle, workspaceName, summary, stepCount
}

// EnrichAlert attaches conversation title, workspace name, step count, and a concise summary
// excerpt from the local trajectory cache for authenticated Web /gateway/events clients.
func (p *Proxy) EnrichAlert(kind, cascadeID, title, body string) EventsAlert {
	al := EventsAlert{
		Kind:      kind,
		CascadeID: cascadeID,
		Title:     title,
		Body:      body,
	}
	if p == nil || cascadeID == "" {
		return al
	}
	if details, err := p.FetchTrajectoryDetails(cascadeID, 30*time.Second); err == nil && details != nil {
		al.ConversationTitle, al.WorkspaceName, al.Summary, al.StepCount = extractAlertMetaFromDetails(kind, details)
	}
	if al.ConversationTitle == "" {
		if cachedTitle := strings.TrimSpace(getCachedCascadeTitleAny(cascadeID)); cachedTitle != "" && !isUntitledPlaceholderTitle(cachedTitle) {
			al.ConversationTitle = cachedTitle
		}
	}
	return al
}

// BroadcastAlertEvent fans a verified task alert out to all connected /gateway/events WebSocket clients.
func (p *Proxy) BroadcastAlertEvent(kind, cascadeID, title, body string) {
	if p == nil || kind == "" {
		return
	}
	p.events.broadcastAlert(p.EnrichAlert(kind, cascadeID, title, body))
}

// BroadcastAlertEventWithMeta fans an already-enriched EventsAlert out to /gateway/events subscribers.
func (p *Proxy) BroadcastAlertEventWithMeta(al EventsAlert) {
	if p == nil || al.Kind == "" {
		return
	}
	p.events.broadcastAlert(al)
}

// NotifyUIPreferencesChanged broadcasts a ui_preferences_changed frame to all connected /gateway/events subscribers.
func (h *eventsHub) NotifyUIPreferencesChanged() {
	ts := time.Now().UnixMilli()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.uiPrefsRev++
	for s := range h.subs {
		sendCoalescedTimestamp(s.uiPrefs, ts)
	}
}

// NotifyConversationOrderChanged broadcasts a conversation_order_changed frame to all connected /gateway/events subscribers.
func (h *eventsHub) NotifyConversationOrderChanged() {
	ts := time.Now().UnixMilli()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.orderRev++
	for s := range h.subs {
		sendCoalescedTimestamp(s.convOrder, ts)
	}
}

// BroadcastDraftEvent fans a roaming draft change out to all connected /gateway/events WebSocket clients.
func (p *Proxy) BroadcastDraftEvent(ev DraftChangeEvent) {
	if p == nil || ev.ScopeKey == "" {
		return
	}
	p.events.broadcastDraft(ev)
}

// EventWatermarks returns the current roaming and account event watermarks tracked by this Proxy.
func (p *Proxy) EventWatermarks() (orderRev, uiPrefsRev, draftsRev, accountEpoch uint64) {
	if p == nil {
		return 0, 0, 0, 0
	}
	_, orderRev, uiPrefsRev, draftsRev, accountEpoch = p.events.watermarks()
	return orderRev, uiPrefsRev, draftsRev, accountEpoch
}

// SetHubAccountSwitchedSink registers a Hub-level broadcaster notified whenever this Proxy broadcasts account_switched.
func (p *Proxy) SetHubAccountSwitchedSink(fn func(email string, epoch uint64, reason string)) {
	if p == nil {
		return
	}
	p.events.mu.Lock()
	p.events.accountSwitchSink = fn
	p.events.mu.Unlock()
}

// SetHubQuotaChangedSink registers a Hub-level broadcaster notified whenever this Proxy broadcasts quota_changed.
func (p *Proxy) SetHubQuotaChangedSink(fn func(email string, epoch uint64, reason string)) {
	if p == nil {
		return
	}
	p.events.mu.Lock()
	p.events.quotaChangeSink = fn
	p.events.mu.Unlock()
}

// BroadcastAccountSwitched pushes an account_switched event to all connected /gateway/events clients.
func (p *Proxy) BroadcastAccountSwitched(email string, epoch uint64, reason string) {
	if p == nil {
		return
	}
	trimmedEmail := strings.TrimSpace(email)
	trimmedReason := strings.TrimSpace(reason)
	p.events.broadcastAccountEvent("account_switched", AccountEventPayload{
		Email:  trimmedEmail,
		Epoch:  epoch,
		Reason: trimmedReason,
	})
	p.events.mu.Lock()
	sink := p.events.accountSwitchSink
	p.events.mu.Unlock()
	if sink != nil {
		sink(trimmedEmail, epoch, trimmedReason)
	}
}

// BroadcastQuotaChanged pushes a quota_changed event to all connected /gateway/events clients.
func (p *Proxy) BroadcastQuotaChanged(email string, epoch uint64, reason string) {
	if p == nil {
		return
	}
	trimmedEmail := strings.TrimSpace(email)
	trimmedReason := strings.TrimSpace(reason)
	p.events.broadcastAccountEvent("quota_changed", AccountEventPayload{
		Email:  trimmedEmail,
		Epoch:  epoch,
		Reason: trimmedReason,
	})
	p.events.mu.Lock()
	sink := p.events.quotaChangeSink
	p.events.mu.Unlock()
	if sink != nil {
		sink(trimmedEmail, epoch, trimmedReason)
	}
}

// listSignature hashes the visible-relevant state of every non-deleted cascade in a raw
// GetAllCascadeTrajectories body. Any change to an entry (status, step count, timestamps,
// title, ...) changes the signature; over-notifying is harmless, missing a change is not.
func listSignature(raw []byte) (uint64, bool) {
	var env struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return 0, false
	}
	ids := make([]string, 0, len(env.TrajectorySummaries))
	for id := range env.TrajectorySummaries {
		if IsCascadeDeletedOrEvicted(id) {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	h := fnv.New64a()
	for _, id := range ids {
		_, _ = h.Write([]byte(id))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write(env.TrajectorySummaries[id])
		_, _ = h.Write([]byte{1})
	}
	return h.Sum64(), true
}

// cascadeSummarySignature hashes one cascade's entry in the shared GetAllCascadeTrajectories snapshot.
// ok is false when the snapshot is unavailable or does not list the cascade.
func (p *Proxy) cascadeSummarySignature(cascadeID string, port int, token string) (uint64, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	idx, err := p.fetchAllTrajectoriesIndex(ctx, port, token)
	if err != nil || idx == nil {
		return 0, false
	}
	sig, ok := idx.sigByID[cascadeID]
	return sig, ok
}

func (p *Proxy) checkEventsOnce(ctx context.Context) {
	port, token := p.ActiveUpstream()
	if port == 0 {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// The snapshot's own TTL keeps this from adding upstream load beyond what list polls already cause.
	idx, err := p.fetchAllTrajectoriesIndex(cctx, port, token)
	if err != nil || idx == nil {
		return
	}
	if sweptIdx, swept := p.sweepDeletedZombiesFromSnapshot(port, token); swept && sweptIdx != nil {
		idx = sweptIdx
	}
	if sig, ok := idx.computeListSignature(); ok {
		p.observeListSignature(cctx, sig)
	}
}

// runEventsDetector subscribes to live JetboxSubscribeToSummaries updates and polls the shared
// list snapshot as fallback while subscribers exist.
func (p *Proxy) runEventsDetector(ctx context.Context, nudge <-chan struct{}) {
	sumWake, unsubSum := p.SubscribeSummaryUpdates()
	defer unsubSum()

	pollInterval := eventsPollInterval
	nudgeSpacing := eventsNudgeSpacing
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	lastCheck := time.Time{}
	run := func() {
		p.checkEventsOnce(ctx)
		lastCheck = time.Now()
		if pollInterval >= time.Second && p.IsReactiveSummariesLive() {
			ticker.Reset(4 * time.Second)
		} else {
			ticker.Reset(pollInterval)
		}
	}
	run()
	for {
		select {
		case <-ctx.Done():
			return
		case <-sumWake:
			if pollInterval >= time.Second && p.IsReactiveSummariesLive() {
				ticker.Reset(4 * time.Second)
			}
		case <-ticker.C:
			run()
		case <-nudge:
			if wait := nudgeSpacing - time.Since(lastCheck); wait > 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
				}
			}
			run()
		}
	}
}

// HandleEvents serves GET /gateway/events.
func (p *Proxy) HandleEvents(w http.ResponseWriter, r *http.Request) {
	hasSinceRev := r.URL.Query().Has("sinceRev")
	sinceRev, sinceRevErr := strconv.ParseUint(r.URL.Query().Get("sinceRev"), 10, 64)
	wantDelta := r.URL.Query().Get("delta") == "1" || r.URL.Query().Get("delta") == "true"
	excludeArchived := r.URL.Query().Get("excludeArchived") == "1" || r.URL.Query().Get("excludeArchived") == "true"
	beatInterval := eventsBeatInterval
	if rawBeat := strings.TrimSpace(r.URL.Query().Get("beatSec")); rawBeat != "" {
		if sec, berr := strconv.Atoi(rawBeat); berr == nil {
			if sec < 5 {
				sec = 5
			} else if sec > 30 {
				sec = 30
			}
			beatInterval = time.Duration(sec) * time.Second
		}
	}

	reqLangHint := extractRequestLangHint(r)
	stripIsUnread := ShouldStripSummaryIsUnreadForClient(r)
	deviceID := p.resolveDeviceID(r)
	sanitizeWebSocketHeaders(r)
	conn, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[Events] WS upgrade failed", "err", err)
		return
	}
	_ = conn.SetCompressionLevel(flate.BestSpeed)
	defer conn.Close()
	defer p.trackWSConnForDevice(conn, deviceID)()
	if deviceID != "" && !p.isDeviceValid(deviceID) {
		return
	}

	sub, unsubscribe := p.events.subscribeWithOptions(p.runEventsDetector, wantDelta, excludeArchived, reqLangHint)
	defer unsubscribe()

	var writeMu sync.Mutex
	write := func(f eventsFrame) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(eventsWriteTimeout))
		return conn.WriteJSON(f)
	}

	closed := make(chan struct{})
	conn.SetReadLimit(64 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(eventsReadTimeout))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(eventsReadTimeout))
	})
	safeGo("events.readPump", func() {
		defer close(closed)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(eventsReadTimeout))
		}
	})

	helloUnchanged := false
	if hasSinceRev && sinceRevErr == nil {
		if _, hasSig := p.events.currentRevAndHasSig(); !hasSig {
			p.checkEventsOnce(r.Context())
		}
		select {
		case <-sub.wake:
		default:
		}
		if curRev, hasSig := p.events.currentRevAndHasSig(); hasSig && curRev == sinceRev {
			helloUnchanged = true
		}
	}

	desktop := p.desktopState()
	lastBgTaskSig := ""
	resolveBgTaskSig := func() string {
		cur := p.BackgroundTasksSignature()
		if cur != "" {
			lastBgTaskSig = cur
			return cur
		}
		if lastBgTaskSig != "" {
			lastBgTaskSig = ""
			return "0"
		}
		return ""
	}
	beat := func(typ string, unchanged bool) error {
		return write(eventsFrame{
			Type:      typ,
			Rev:       p.events.currentRev(),
			TS:        time.Now().UnixMilli(),
			Desktop:   desktop,
			Unchanged: unchanged,
			BgTaskSig: resolveBgTaskSig(),
		})
	}
	clientRev, orderRev, uiPrefsRev, draftsRev, accountEpoch := p.events.watermarks()
	if err := write(eventsFrame{
		Type:         "hello",
		Rev:          clientRev,
		TS:           time.Now().UnixMilli(),
		Desktop:      desktop,
		Unchanged:    helloUnchanged,
		BgTaskSig:    resolveBgTaskSig(),
		OrderRev:     orderRev,
		UIPrefsRev:   uiPrefsRev,
		DraftsRev:    draftsRev,
		AccountEpoch: accountEpoch,
	}); err != nil {
		return
	}
	beatTick := time.NewTicker(beatInterval)
	defer beatTick.Stop()
	desktopTick := time.NewTicker(eventsDesktopCheckInterval)
	defer desktopTick.Stop()

	ping := time.NewTicker(eventsPingInterval)
	defer ping.Stop()
	for {
		select {
		case <-closed:
			return
		case <-sub.wake:
			// Drain any superseded deltas before falling back to full-list "changed".
			for {
				select {
				case <-sub.deltas:
				default:
					goto sendChanged
				}
			}
		sendChanged:
			clientRev = p.events.currentRev()
			if err := write(eventsFrame{Type: "changed", Rev: clientRev, BgTaskSig: resolveBgTaskSig()}); err != nil {
				return
			}
		case d := <-sub.deltas:
			if d.delta != nil && d.delta.BaseRev == clientRev && d.rev > clientRev {
				clientRev = d.rev
				deltaPayload := d.delta
				if stripIsUnread {
					deltaPayload = StripIsUnreadFromSummariesDelta(d.delta)
				}
				if err := write(eventsFrame{
					Type:           "summaries_delta",
					Rev:            d.rev,
					TS:             time.Now().UnixMilli(),
					BgTaskSig:      resolveBgTaskSig(),
					SummariesDelta: deltaPayload,
				}); err != nil {
					return
				}
			} else {
				clientRev = p.events.currentRev()
				if err := write(eventsFrame{Type: "changed", Rev: clientRev, BgTaskSig: resolveBgTaskSig()}); err != nil {
					return
				}
			}
		case acc := <-sub.accountEvents:
			accCopy := acc.payload
			rev, _, _, _, accEpoch := p.events.watermarks()
			if err := write(eventsFrame{
				Type:         acc.typ,
				Rev:          rev,
				TS:           time.Now().UnixMilli(),
				Account:      &accCopy,
				AccountEpoch: accEpoch,
			}); err != nil {
				return
			}
		case al := <-sub.alerts:
			alCopy := al
			if err := write(eventsFrame{Type: "alert", Rev: p.events.currentRev(), TS: time.Now().UnixMilli(), Alert: &alCopy}); err != nil {
				return
			}
		case ts := <-sub.uiPrefs:
			rev, _, uiRev, _, _ := p.events.watermarks()
			if err := write(eventsFrame{Type: "ui_preferences_changed", Rev: rev, TS: ts, UIPrefsRev: uiRev}); err != nil {
				return
			}
		case ts := <-sub.convOrder:
			rev, ordRev, _, _, _ := p.events.watermarks()
			if err := write(eventsFrame{Type: "conversation_order_changed", Rev: rev, TS: ts, OrderRev: ordRev}); err != nil {
				return
			}
		case ev := <-sub.drafts:
			evCopy := ev
			rev, _, _, drRev, _ := p.events.watermarks()
			if err := write(eventsFrame{Type: "drafts_changed", Rev: rev, TS: time.Now().UnixMilli(), Draft: &evCopy, DraftsRev: drRev}); err != nil {
				return
			}
		case <-beatTick.C:
			desktop = p.desktopState()
			if err := beat("beat", false); err != nil {
				return
			}
		case <-desktopTick.C:
			if now := p.desktopState(); now != desktop {
				desktop = now
				if err := beat("beat", false); err != nil {
					return
				}
			}
		case <-ping.C:
			writeMu.Lock()
			_ = conn.SetWriteDeadline(time.Now().Add(eventsWriteTimeout))
			err := conn.WriteMessage(websocket.PingMessage, nil)
			writeMu.Unlock()
			if err != nil {
				return
			}
		}
	}
}
