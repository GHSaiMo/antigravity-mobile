package hub

import (
	"compress/flate"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/proxy"

	"github.com/gorilla/websocket"
)

const (
	hubEventsBeatInterval  = 5 * time.Second
	hubEventsStateInterval = 1 * time.Second
	hubEventsPingInterval  = 20 * time.Second
	hubEventsReadTimeout   = 45 * time.Second
	hubEventsWriteTimeout  = 5 * time.Second
)

type hubAlertPayload struct {
	Kind              string `json:"kind"`
	CascadeID         string `json:"cascadeId,omitempty"`
	Title             string `json:"title,omitempty"`
	Body              string `json:"body,omitempty"`
	ConversationTitle string `json:"conversationTitle,omitempty"`
	WorkspaceName     string `json:"workspaceName,omitempty"`
	Summary           string `json:"summary,omitempty"`
	StepCount         int    `json:"stepCount,omitempty"`
}

type hubEventsFrame struct {
	Type           string                       `json:"type"`
	Rev            uint64                       `json:"rev"`
	TS             int64                        `json:"ts,omitempty"`
	Desktop        string                       `json:"desktop,omitempty"`
	Unchanged      bool                         `json:"unchanged,omitempty"`
	Alert          *hubAlertPayload             `json:"alert,omitempty"`
	Draft          *proxy.DraftChangeEvent      `json:"draft,omitempty"`
	SummariesDelta *proxy.SummariesDeltaPayload `json:"summariesDelta,omitempty"`
	Account        *proxy.AccountEventPayload   `json:"account,omitempty"`
	OrderRev       uint64                       `json:"orderRev,omitempty"`
	UIPrefsRev     uint64                       `json:"uiPrefsRev,omitempty"`
	DraftsRev      uint64                       `json:"draftsRev,omitempty"`
	AccountEpoch   uint64                       `json:"accountEpoch,omitempty"`
}

type hubSummariesDeltaMsg struct {
	rev   uint64
	delta *proxy.SummariesDeltaPayload
}

type hubAccountEventMsg struct {
	typ     string
	payload proxy.AccountEventPayload
}

type hubEventSub struct {
	wantDelta       bool
	excludeArchived bool
	wake            chan struct{}
	deltas          chan hubSummariesDeltaMsg
	alerts          chan hubAlertPayload
	drafts          chan proxy.DraftChangeEvent
	uiPrefs         chan int64
	convOrder       chan int64
	accountEvents   chan hubAccountEventMsg
	stateBeats      chan *websocket.PreparedMessage
}

// hubEventsBroadcaster fans out unified cluster revision updates to Hub /gateway/events clients.
type hubEventsBroadcaster struct {
	mu               sync.Mutex
	rev              uint64
	orderRev         uint64
	uiPrefsRev       uint64
	draftsRev        uint64
	accountEpoch     uint64
	subs             map[*hubEventSub]struct{}
	stateLoopRunning bool
	stateLoopGen     uint64
	lastDesktop      string
}

func (b *hubEventsBroadcaster) watermarks() (rev, orderRev, uiPrefsRev, draftsRev, accountEpoch uint64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rev, b.orderRev, b.uiPrefsRev, b.draftsRev, b.accountEpoch
}

func (b *hubEventsBroadcaster) currentRev() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rev
}

func drainHubDeltaChan(ch chan hubSummariesDeltaMsg) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

func (b *hubEventsBroadcaster) bump() uint64 {
	b.mu.Lock()
	b.rev++
	rev := b.rev
	for s := range b.subs {
		if s.deltas != nil {
			drainHubDeltaChan(s.deltas)
		}
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	b.mu.Unlock()
	return rev
}

func (b *hubEventsBroadcaster) publishSummariesDelta(fullDelta, activeDelta *proxy.SummariesDeltaPayload) uint64 {
	b.mu.Lock()
	prevRev := b.rev
	b.rev++
	newRev := b.rev
	for s := range b.subs {
		if s.wantDelta && s.deltas != nil {
			chosen := fullDelta
			if s.excludeArchived {
				chosen = activeDelta
			}
			if chosen != nil {
				cp := *chosen
				cp.BaseRev = prevRev
				select {
				case s.deltas <- hubSummariesDeltaMsg{rev: newRev, delta: &cp}:
					continue
				default:
					// Slow subscriber overflowed delta queue -> fall back cleanly to coarse "changed".
					drainHubDeltaChan(s.deltas)
				}
			}
		}
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	b.mu.Unlock()
	return newRev
}

func (b *hubEventsBroadcaster) subscribe(wantDelta, excludeArchived bool) (*hubEventSub, func()) {
	s := &hubEventSub{
		wantDelta:       wantDelta,
		excludeArchived: excludeArchived,
		wake:            make(chan struct{}, 1),
		alerts:          make(chan hubAlertPayload, 16),
		drafts:          make(chan proxy.DraftChangeEvent, 32),
		uiPrefs:         make(chan int64, 1),
		convOrder:       make(chan int64, 1),
		accountEvents:   make(chan hubAccountEventMsg, 16),
		stateBeats:      make(chan *websocket.PreparedMessage, 1),
	}
	if wantDelta {
		s.deltas = make(chan hubSummariesDeltaMsg, 16)
	}
	b.mu.Lock()
	if b.subs == nil {
		b.subs = make(map[*hubEventSub]struct{})
	}
	b.subs[s] = struct{}{}
	b.mu.Unlock()
	return s, func() {
		b.mu.Lock()
		delete(b.subs, s)
		b.mu.Unlock()
	}
}

func (b *hubEventsBroadcaster) broadcastStateBeat(desktop string) {
	b.mu.Lock()
	if len(b.subs) == 0 || b.lastDesktop == desktop {
		b.lastDesktop = desktop
		b.mu.Unlock()
		return
	}
	b.lastDesktop = desktop
	rev := b.rev
	b.mu.Unlock()

	raw, err := json.Marshal(hubEventsFrame{
		Type:    "beat",
		Rev:     rev,
		TS:      time.Now().UnixMilli(),
		Desktop: desktop,
	})
	if err != nil {
		return
	}
	pm, err := websocket.NewPreparedMessage(websocket.TextMessage, raw)
	if err != nil {
		return
	}

	b.mu.Lock()
	for s := range b.subs {
		if s.stateBeats == nil {
			continue
		}
		select {
		case s.stateBeats <- pm:
		default:
			select {
			case <-s.stateBeats:
			default:
			}
			select {
			case s.stateBeats <- pm:
			default:
			}
		}
	}
	b.mu.Unlock()
}

// ensureDesktopStateBroadcaster runs a single hub-level 1s desktop-state watcher while any
// /gateway/events subscriber is connected, fanning out one shared websocket.PreparedMessage
// instead of running a per-client 1s ticker & JSON marshal loop.
func (h *Hub) ensureDesktopStateBroadcaster(initialDesktop string) {
	h.events.mu.Lock()
	if h.events.stateLoopRunning {
		if len(h.events.subs) == 1 {
			h.events.lastDesktop = initialDesktop
		}
		h.events.mu.Unlock()
		return
	}
	h.events.stateLoopRunning = true
	h.events.stateLoopGen++
	gen := h.events.stateLoopGen
	h.events.lastDesktop = initialDesktop
	h.events.mu.Unlock()

	var doneCh <-chan struct{}
	if h.rootCtx != nil {
		doneCh = h.rootCtx.Done()
	}

	go func() {
		ticker := time.NewTicker(hubEventsStateInterval)
		defer ticker.Stop()
		cleared := false
		defer func() {
			if !cleared {
				h.events.mu.Lock()
				if h.events.stateLoopGen == gen {
					h.events.stateLoopRunning = false
				}
				h.events.mu.Unlock()
			}
		}()
		for {
			select {
			case <-doneCh:
				return
			case <-ticker.C:
				h.events.mu.Lock()
				if len(h.events.subs) == 0 {
					if h.events.stateLoopGen == gen {
						h.events.stateLoopRunning = false
					}
					cleared = true
					h.events.mu.Unlock()
					return
				}
				h.events.mu.Unlock()
				h.events.broadcastStateBeat(h.desktopState())
			}
		}
	}()
}

// BroadcastAlertEvent fans a verified task alert out to all connected Hub /gateway/events WebSocket clients.
func (h *Hub) BroadcastAlertEvent(kind, cascadeID, title, body string) {
	h.BroadcastAlertEventWithMeta(kind, cascadeID, title, body, "", "", "", 0)
}

// BroadcastAlertEventWithMeta fans an enriched task alert (with title/workspace/summary) out to Hub Web clients.
func (h *Hub) BroadcastAlertEventWithMeta(kind, cascadeID, title, body, convTitle, workspaceName, summary string, stepCount int) {
	if h == nil || kind == "" {
		return
	}
	al := hubAlertPayload{
		Kind:              kind,
		CascadeID:         cascadeID,
		Title:             title,
		Body:              body,
		ConversationTitle: convTitle,
		WorkspaceName:     workspaceName,
		Summary:           summary,
		StepCount:         stepCount,
	}
	h.events.mu.Lock()
	for s := range h.events.subs {
		select {
		case s.alerts <- al:
		default:
		}
	}
	h.events.mu.Unlock()
}

// BroadcastDraftEvent fans a roaming draft change out to all connected Hub /gateway/events WebSocket clients.
func (h *Hub) BroadcastDraftEvent(ev proxy.DraftChangeEvent) {
	if h == nil || ev.ScopeKey == "" {
		return
	}
	h.events.mu.Lock()
	if ev.GlobalRev > 0 && uint64(ev.GlobalRev) > h.events.draftsRev {
		h.events.draftsRev = uint64(ev.GlobalRev)
	} else {
		h.events.draftsRev++
	}
	for s := range h.events.subs {
		select {
		case s.drafts <- ev:
		default:
		}
	}
	h.events.mu.Unlock()
}

// BroadcastConversationOrderChanged fans a roaming conversation-order update out to all
// connected Hub /gateway/events WebSocket clients (coalesced to the newest timestamp).
func (h *Hub) BroadcastConversationOrderChanged(updatedAtMs int64) {
	if h == nil {
		return
	}
	if updatedAtMs <= 0 {
		updatedAtMs = time.Now().UnixMilli()
	}
	h.events.mu.Lock()
	h.events.orderRev++
	for s := range h.events.subs {
		select {
		case s.convOrder <- updatedAtMs:
		default:
			select {
			case <-s.convOrder:
			default:
			}
			select {
			case s.convOrder <- updatedAtMs:
			default:
			}
		}
	}
	h.events.mu.Unlock()
}

// BroadcastUIPreferencesChanged fans a UI preferences revision bump out to all connected
// Hub /gateway/events WebSocket clients (coalesced to the newest timestamp).
func (h *Hub) BroadcastUIPreferencesChanged(updatedAtMs int64) {
	if h == nil {
		return
	}
	if updatedAtMs <= 0 {
		updatedAtMs = time.Now().UnixMilli()
	}
	h.events.mu.Lock()
	h.events.uiPrefsRev++
	for s := range h.events.subs {
		select {
		case s.uiPrefs <- updatedAtMs:
		default:
			select {
			case <-s.uiPrefs:
			default:
			}
			select {
			case s.uiPrefs <- updatedAtMs:
			default:
			}
		}
	}
	h.events.mu.Unlock()
}

// BroadcastAccountSwitched fans an account_switched event out to all connected Hub /gateway/events clients.
func (h *Hub) BroadcastAccountSwitched(email string, epoch uint64, reason string) {
	h.broadcastAccountEvent("account_switched", email, epoch, reason)
}

// BroadcastQuotaChanged fans a quota_changed event out to all connected Hub /gateway/events clients.
func (h *Hub) BroadcastQuotaChanged(email string, epoch uint64, reason string) {
	h.broadcastAccountEvent("quota_changed", email, epoch, reason)
}

func (h *Hub) broadcastAccountEvent(typ, email string, epoch uint64, reason string) {
	if h == nil || (typ != "account_switched" && typ != "quota_changed") {
		return
	}
	h.events.mu.Lock()
	if epoch > h.events.accountEpoch {
		h.events.accountEpoch = epoch
	} else if typ == "account_switched" {
		h.events.accountEpoch++
		epoch = h.events.accountEpoch
	} else if epoch == 0 {
		epoch = h.events.accountEpoch
	}
	msg := hubAccountEventMsg{
		typ: typ,
		payload: proxy.AccountEventPayload{
			Email:  strings.TrimSpace(email),
			Epoch:  epoch,
			Reason: strings.TrimSpace(reason),
		},
	}
	for s := range h.events.subs {
		select {
		case s.accountEvents <- msg:
		default:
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
	h.events.mu.Unlock()
}

// SetInitialEventWatermarks seeds initial watermark revisions on Hub /gateway/events hello frames.
func (h *Hub) SetInitialEventWatermarks(orderRev, uiPrefsRev, draftsRev, accountEpoch uint64) {
	if h == nil {
		return
	}
	h.events.mu.Lock()
	if orderRev > h.events.orderRev {
		h.events.orderRev = orderRev
	}
	if uiPrefsRev > h.events.uiPrefsRev {
		h.events.uiPrefsRev = uiPrefsRev
	}
	if draftsRev > h.events.draftsRev {
		h.events.draftsRev = draftsRev
	}
	if accountEpoch > h.events.accountEpoch {
		h.events.accountEpoch = accountEpoch
	}
	h.events.mu.Unlock()
}

// BumpEvents increments the Hub's unified conversation-list revision and notifies all connected clients.
func (h *Hub) BumpEvents() {
	h.events.bump()
}

// desktopState returns "ok" whenever either the local LS (if non-headless) or at least one remote node LS is healthy.
func (h *Hub) desktopState() string {
	if h.localLSHealthy() {
		return "ok"
	}
	h.stateMu.RLock()
	defer h.stateMu.RUnlock()
	for _, st := range h.nodeStates {
		if st.Enabled && st.Online && st.LSHealthy {
			return "ok"
		}
	}
	return "down"
}

// HandleEvents serves the unified Hub GET /gateway/events WebSocket stream.
// Wire format is 100% identical to single-host proxy.HandleEvents so mobile/web clients work unchanged.
func (h *Hub) HandleEvents(w http.ResponseWriter, r *http.Request) {
	hasSinceRev := r.URL.Query().Has("sinceRev")
	sinceRev, sinceRevErr := strconv.ParseUint(r.URL.Query().Get("sinceRev"), 10, 64)
	wantDelta := r.URL.Query().Get("delta") == "1"
	excludeArchived := r.URL.Query().Get("excludeArchived") == "1" || r.URL.Query().Get("includeArchived") == "0"
	stripIsUnread := proxy.ShouldStripSummaryIsUnreadForClient(r)

	deviceID := h.resolveDeviceID(r)
	conn, err := hubWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Warn("[HubEvents] WS upgrade failed", "err", err)
		return
	}
	_ = conn.SetCompressionLevel(flate.BestSpeed)
	defer conn.Close()
	defer h.trackWSForDevice(conn, deviceID)()
	if deviceID != "" && !h.isDeviceValid(deviceID) {
		return
	}

	sub, unsub := h.events.subscribe(wantDelta, excludeArchived)
	defer unsub()

	var writeMu sync.Mutex
	writeFrame := func(f hubEventsFrame) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(hubEventsWriteTimeout))
		return conn.WriteJSON(f)
	}

	closed := make(chan struct{})
	conn.SetReadLimit(64 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(hubEventsReadTimeout))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(hubEventsReadTimeout))
	})
	go func() {
		defer close(closed)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(hubEventsReadTimeout))
		}
	}()

	curRev, orderRev, uiPrefsRev, draftsRev, accountEpoch := h.events.watermarks()
	helloUnchanged := hasSinceRev && sinceRevErr == nil && curRev == sinceRev
	desktop := h.desktopState()
	h.ensureDesktopStateBroadcaster(desktop)
	sendBeat := func(typ string, unchanged bool) error {
		return writeFrame(hubEventsFrame{
			Type:      typ,
			Rev:       h.events.currentRev(),
			TS:        time.Now().UnixMilli(),
			Desktop:   desktop,
			Unchanged: unchanged,
		})
	}
	if err := writeFrame(hubEventsFrame{
		Type:         "hello",
		Rev:          curRev,
		TS:           time.Now().UnixMilli(),
		Desktop:      desktop,
		Unchanged:    helloUnchanged,
		OrderRev:     orderRev,
		UIPrefsRev:   uiPrefsRev,
		DraftsRev:    draftsRev,
		AccountEpoch: accountEpoch,
	}); err != nil {
		return
	}

	beatInterval := hubEventsBeatInterval
	if rawBeat := strings.TrimSpace(r.URL.Query().Get("beatSec")); rawBeat != "" {
		if sec, err := strconv.Atoi(rawBeat); err == nil {
			if sec < 5 {
				sec = 5
			} else if sec > 30 {
				sec = 30
			}
			beatInterval = time.Duration(sec) * time.Second
		}
	}

	beatTick := time.NewTicker(beatInterval)
	defer beatTick.Stop()
	pingTick := time.NewTicker(hubEventsPingInterval)
	defer pingTick.Stop()

	for {
		select {
		case <-closed:
			return
		case dm := <-sub.deltas:
			deltaPayload := dm.delta
			if stripIsUnread {
				deltaPayload = proxy.StripIsUnreadFromSummariesDelta(dm.delta)
			}
			if err := writeFrame(hubEventsFrame{
				Type:           "summaries_delta",
				Rev:            dm.rev,
				TS:             time.Now().UnixMilli(),
				SummariesDelta: deltaPayload,
			}); err != nil {
				return
			}
		case <-sub.wake:
			if err := writeFrame(hubEventsFrame{Type: "changed", Rev: h.events.currentRev()}); err != nil {
				return
			}
		case al := <-sub.alerts:
			alCopy := al
			if err := writeFrame(hubEventsFrame{Type: "alert", Rev: h.events.currentRev(), TS: time.Now().UnixMilli(), Alert: &alCopy}); err != nil {
				return
			}
		case ev := <-sub.drafts:
			evCopy := ev
			rev, _, _, dRev, _ := h.events.watermarks()
			if err := writeFrame(hubEventsFrame{Type: "drafts_changed", Rev: rev, TS: time.Now().UnixMilli(), Draft: &evCopy, DraftsRev: dRev}); err != nil {
				return
			}
		case ts := <-sub.uiPrefs:
			rev, _, uiRev, _, _ := h.events.watermarks()
			if err := writeFrame(hubEventsFrame{Type: "ui_preferences_changed", Rev: rev, TS: ts, UIPrefsRev: uiRev}); err != nil {
				return
			}
		case acc := <-sub.accountEvents:
			accCopy := acc.payload
			rev, _, _, _, accEpoch := h.events.watermarks()
			if err := writeFrame(hubEventsFrame{
				Type:         acc.typ,
				Rev:          rev,
				TS:           time.Now().UnixMilli(),
				Account:      &accCopy,
				AccountEpoch: accEpoch,
			}); err != nil {
				return
			}
		case ts := <-sub.convOrder:
			rev, ordRev, _, _, _ := h.events.watermarks()
			if err := writeFrame(hubEventsFrame{Type: "conversation_order_changed", Rev: rev, TS: ts, OrderRev: ordRev}); err != nil {
				return
			}
		case pm := <-sub.stateBeats:
			writeMu.Lock()
			_ = conn.SetWriteDeadline(time.Now().Add(hubEventsWriteTimeout))
			err := conn.WritePreparedMessage(pm)
			writeMu.Unlock()
			if err != nil {
				return
			}
		case <-beatTick.C:
			desktop = h.desktopState()
			if err := sendBeat("beat", false); err != nil {
				return
			}
		case <-pingTick.C:
			writeMu.Lock()
			_ = conn.SetWriteDeadline(time.Now().Add(hubEventsWriteTimeout))
			err := conn.WriteMessage(websocket.PingMessage, nil)
			writeMu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

// ensureRemoteEventWatcher ensures a background WS subscriber is listening to a remote node's /gateway/events.
func (h *Hub) ensureRemoteEventWatcher(node NodeConfig) {
	if !node.Enabled || node.BaseURL == "" {
		return
	}
	h.watchMu.Lock()
	if !h.isCurrentEnabledNode(node) {
		h.watchMu.Unlock()
		return
	}
	if h.nodeWatchers == nil {
		h.nodeWatchers = make(map[string]nodeWatcherEntry)
	}
	if existing, ok := h.nodeWatchers[node.ID]; ok && existing.baseURL == node.BaseURL && existing.token == node.Token {
		h.watchMu.Unlock()
		return
	} else if ok && existing.cancel != nil {
		existing.cancel()
	}

	ctx, cancel := context.WithCancel(h.rootCtx)
	h.nodeWatchers[node.ID] = nodeWatcherEntry{
		baseURL: node.BaseURL,
		token:   node.Token,
		cancel:  cancel,
	}
	h.watchMu.Unlock()

	go h.runRemoteEventWatcher(ctx, node)
}

func (h *Hub) stopRemoteEventWatcher(nodeID string) {
	h.watchMu.Lock()
	if existing, ok := h.nodeWatchers[nodeID]; ok {
		if existing.cancel != nil {
			existing.cancel()
		}
		delete(h.nodeWatchers, nodeID)
	}
	h.watchMu.Unlock()
}

func (h *Hub) runRemoteEventWatcher(ctx context.Context, node NodeConfig) {
	backoff := 1 * time.Second
	const maxBackoff = 15 * time.Second
	var lastRev uint64
	hasRev := false

	for {
		if ctx.Err() != nil || !h.isCurrentEnabledNode(node) {
			return
		}
		wsURL, err := buildNodeWSURL(node.BaseURL, "/gateway/events", "delta=1")
		if err != nil {
			return
		}
		header := make(http.Header)
		header.Set(HeaderHubForwarded, "1")
		if node.Token != "" {
			header.Set(HeaderHubToken, node.Token)
			header.Set("Authorization", "Bearer "+node.Token)
		}

		dialer := websocket.Dialer{
			Proxy:            nil,
			NetDialContext:   h.dialNodeContext,
			HandshakeTimeout: 3 * time.Second,
			WriteBufferPool:  hubWSWriteBufferPool,
		}
		conn, resp, err := dialer.DialContext(ctx, wsURL, header)
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err != nil {
			if !waitContextTimer(ctx, backoff) {
				return
			}
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			continue
		}

		backoff = 1 * time.Second
		conn.SetReadLimit(hubWSMaxMessageBytes)
		doneCh := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				_ = conn.Close()
			case <-doneCh:
			}
		}()

		for {
			_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
			_, msg, rErr := conn.ReadMessage()
			if rErr != nil {
				break
			}
			if !h.isCurrentEnabledNode(node) {
				break
			}
			var frame hubEventsFrame
			if json.Unmarshal(msg, &frame) != nil {
				continue
			}
			switch frame.Type {
			case "hello":
				if hasRev && frame.Rev != lastRev {
					h.BumpEvents()
				}
				lastRev = frame.Rev
				hasRev = true
			case "changed":
				lastRev = frame.Rev
				hasRev = true
				h.BumpEvents()
			case "summaries_delta":
				lastRev = frame.Rev
				hasRev = true
				if frame.SummariesDelta != nil {
					h.handleRemoteSummariesDelta(node, frame.SummariesDelta)
				} else {
					h.BumpEvents()
				}
			case "conversation_order_changed":
				h.BroadcastConversationOrderChanged(frame.TS)
			case "ui_preferences_changed":
				h.BroadcastUIPreferencesChanged(frame.TS)
			case "account_switched":
				if frame.Account != nil {
					h.BroadcastAccountSwitched(frame.Account.Email, frame.Account.Epoch, frame.Account.Reason)
				} else {
					h.BroadcastAccountSwitched("", frame.AccountEpoch, "")
				}
			case "quota_changed":
				if frame.Account != nil {
					h.BroadcastQuotaChanged(frame.Account.Email, frame.Account.Epoch, frame.Account.Reason)
				} else {
					h.BroadcastQuotaChanged("", frame.AccountEpoch, "")
				}
			case "beat":
				if hasRev && frame.Rev != lastRev {
					lastRev = frame.Rev
					h.BumpEvents()
				}
				if frame.Desktop != "" {
					h.updateNodeDesktopState(node.ID, frame.Desktop == "ok")
					h.events.broadcastStateBeat(h.desktopState())
				}
			}
		}
		close(doneCh)
		_ = conn.Close()

		if !waitContextTimer(ctx, backoff) {
			return
		}
	}
}

func waitContextTimer(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (h *Hub) handleRemoteSummariesDelta(node NodeConfig, rawDelta *proxy.SummariesDeltaPayload) {
	if !h.isCurrentEnabledNode(node) {
		return
	}
	if rawDelta == nil || (len(rawDelta.Upserted) == 0 && len(rawDelta.Removed) == 0) {
		h.BumpEvents()
		return
	}

	multiNode := h.isMultiNode()
	parsedUpserted := make(map[string]map[string]any, len(rawDelta.Upserted))
	for cid, raw := range rawDelta.Upserted {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil && m != nil {
			parsedUpserted[cid] = m
		}
	}

	// Batch-update Hub routing indices under a single lock acquisition, filtering out
	// any spoofed upserts/removals for cascades owned by another active node (Issue #54).
	activeNodes := h.activeNodeSetSnapshot()
	acceptedUpserts := make(map[string]bool, len(parsedUpserted))
	acceptedRemoved := make([]string, 0, len(rawDelta.Removed))
	h.indexMu.Lock()
	for cid, summary := range parsedUpserted {
		if h.indexSummaryMetadataLocked(cid, summary, node.ID, activeNodes) {
			acceptedUpserts[cid] = true
		}
	}
	for _, cid := range rawDelta.Removed {
		trimmed := strings.TrimSpace(cid)
		if trimmed != "" && h.cascadeIndex[trimmed] == node.ID {
			delete(h.cascadeIndex, trimmed)
			delete(h.cascadeSeen, trimmed)
			acceptedRemoved = append(acceptedRemoved, trimmed)
		}
	}
	h.indexMu.Unlock()

	if len(acceptedUpserts) > 0 {
		acceptedSummaries := make(map[string]map[string]any, len(acceptedUpserts))
		for cid := range acceptedUpserts {
			acceptedSummaries[cid] = parsedUpserted[cid]
		}
		h.clearNegativeProbes(acceptedSummaries)
	}

	if len(acceptedUpserts) == 0 && len(acceptedRemoved) == 0 {
		return
	}

	// If Hub's active filter excludes this remote node, keep indices updated but skip client delta push.
	if !h.activeFilterMatches(node.ID, node.Name) {
		return
	}

	fullUpserted := make(map[string]json.RawMessage, len(acceptedUpserts))
	activeUpserted := make(map[string]json.RawMessage, len(acceptedUpserts))
	fullRemoved := append([]string(nil), acceptedRemoved...)
	activeRemoved := append([]string(nil), acceptedRemoved...)

	prefixThisNode := h.shouldPrefixNode(node.ID)
	for cid, raw := range rawDelta.Upserted {
		if !acceptedUpserts[cid] {
			continue
		}
		summary := parsedUpserted[cid]
		outRaw := raw
		if summary != nil && prefixThisNode {
			curWS, _ := summary["workspaceName"].(string)
			summary["workspaceName"] = prefixWorkspaceWithNode(node.Name, curWS)
			if encoded, err := json.Marshal(summary); err == nil {
				outRaw = encoded
			}
		}
		fullUpserted[cid] = outRaw
		if summary != nil && isHubSummaryArchived(summary) {
			activeRemoved = append(activeRemoved, cid)
		} else {
			activeUpserted[cid] = outRaw
		}
	}

	var archivedCount *int
	if !multiNode && rawDelta.ArchivedCount != nil {
		v := *rawDelta.ArchivedCount
		archivedCount = &v
	}

	fullDelta := &proxy.SummariesDeltaPayload{
		Upserted:      fullUpserted,
		Removed:       fullRemoved,
		ArchivedCount: archivedCount,
	}
	activeDelta := &proxy.SummariesDeltaPayload{
		Upserted:      activeUpserted,
		Removed:       activeRemoved,
		ArchivedCount: archivedCount,
	}
	h.events.publishSummariesDelta(fullDelta, activeDelta)
}
