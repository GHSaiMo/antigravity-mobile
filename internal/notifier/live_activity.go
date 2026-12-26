package notifier

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

const (
	liveActivityStartDelay             = 15 * time.Second
	liveActivityMaxStartDelay          = 120 * time.Second
	liveActivityMinRoutineInterval     = 60 * time.Second
	liveActivityRoutineIntervalMedium  = 180 * time.Second
	liveActivityRoutineIntervalLong    = 300 * time.Second
	liveActivityMediumBackoffAfter     = 2 * time.Minute
	liveActivityLongBackoffAfter       = 5 * time.Minute
	liveActivityFailBaseBackoff        = 15 * time.Second
	liveActivityFailMaxBackoff         = 5 * time.Minute
	liveActivityClientErrBaseBackoff   = 2 * time.Minute
	liveActivityClientErrMaxBackoff    = 30 * time.Minute
	liveActivityStaleTTL                   = 30 * time.Minute
	liveActivityEndDismissDelaySec         = 15
	defaultLiveActivityCompletedRetention  = 60 * time.Second
	liveActivityMaxCompletedRetention      = 5 * time.Minute
	liveActivityRetentionStaleGrace        = 15 * time.Second
	liveActivityReadSyncClockSkewTolerance = 2 * time.Second
	liveActivityEndMaxTransientRetries     = 3
	liveActivityReconcileLateTokenDelay = 2 * time.Second
	liveActivityLateEndHubFallbackTTL   = 10 * time.Minute
	maxLiveActivityCoalesceWorkers      = 4
	maxLiveActivityReconcileConcurrency = 16
	maxLiveActivitySendConcurrency      = 8
	// MaxLiveActivityCards caps concurrent Live Activity cards (WAITING_APPROVAL > most recently active).
	MaxLiveActivityCards  = 3
	liveActivityMemberTTL = 90 * time.Second
)

func defaultLiveActivityStartDelay() time.Duration {
	raw := strings.TrimSpace(os.Getenv("LIVE_ACTIVITY_START_DELAY_SEC"))
	if raw == "" {
		return liveActivityStartDelay
	}
	sec, err := strconv.Atoi(raw)
	if err != nil {
		return liveActivityStartDelay
	}
	if sec <= 0 {
		return 0
	}
	d := time.Duration(sec) * time.Second
	if d > liveActivityMaxStartDelay {
		return liveActivityMaxStartDelay
	}
	return d
}

func defaultLiveActivityCompletedRetentionDuration() time.Duration {
	raw := strings.TrimSpace(os.Getenv("LIVE_ACTIVITY_COMPLETED_RETENTION_SEC"))
	if raw == "" {
		return defaultLiveActivityCompletedRetention
	}
	sec, err := strconv.Atoi(raw)
	if err != nil {
		return defaultLiveActivityCompletedRetention
	}
	if sec <= 0 {
		return 0
	}
	d := time.Duration(sec) * time.Second
	if d > liveActivityMaxCompletedRetention {
		return liveActivityMaxCompletedRetention
	}
	return d
}

// shouldRetainCompletedStatus reports whether a terminal status should stay `.active` on
// Dynamic Island & Lock Screen during the completed retention window before auto-dismissing.
// User-initiated cancellations end immediately; completed & failed runs stay glanceable.
func shouldRetainCompletedStatus(finalStatus string) bool {
	switch strings.ToUpper(strings.TrimSpace(finalStatus)) {
	case "COMPLETED", "FAILED":
		return true
	default:
		return false
	}
}

// routineUpdateInterval computes the stepped routine APNs interval for a running Live Activity:
//   - ActivePlan progress milestone -> 60s floor (timely milestone refresh without spam)
//   - Antigravity Desktop active in foreground or runAge >= 5m -> 300s (5m)
//   - runAge >= 2m -> 180s (3m)
//   - otherwise -> 60s
func routineUpdateInterval(runAge time.Duration, planProgressed bool, antigravityForeground bool) time.Duration {
	if planProgressed {
		return liveActivityMinRoutineInterval
	}
	if antigravityForeground || runAge >= liveActivityLongBackoffAfter {
		return liveActivityRoutineIntervalLong
	}
	if runAge >= liveActivityMediumBackoffAfter {
		return liveActivityRoutineIntervalMedium
	}
	return liveActivityMinRoutineInterval
}

// isCriticalLiveActivityStatusTransition reports whether moving from prevStatus to nextStatus
// requires bypassing routine throttling and foreground suppression. Routine flips between
// active work states (RUNNING <-> TASK_RUNNING) are intentionally non-critical.
func isCriticalLiveActivityStatusTransition(prevStatus, nextStatus string) bool {
	if prevStatus == nextStatus {
		return false
	}
	isRoutineWork := func(s string) bool {
		return s == "RUNNING" || s == "TASK_RUNNING"
	}
	if isRoutineWork(prevStatus) && isRoutineWork(nextStatus) {
		return false
	}
	return true
}

func isTerminalLiveActivityStatus(status string) bool {
	switch status {
	case "COMPLETED", "FAILED", "CANCELLED":
		return true
	default:
		return false
	}
}

type liveActivityMember struct {
	pending           bool
	retainedCompleted bool
	lastSeen          time.Time
	title             string
	steps             int
}

type liveActivityRetainedEnd struct {
	token       uint64
	cascadeID   string
	title       string
	finalStatus string
	stepCount   int
	completedAt time.Time
	expiresAt   time.Time
	timer       *time.Timer
}

// LiveActivityAttributes mirrors Swift AgentActivityAttributes static fields for push-to-start.
type LiveActivityAttributes struct {
	ConversationTitle string `json:"conversationTitle"`
	CascadeID         string `json:"cascadeId"`
	GatewayID         string `json:"gatewayId,omitempty"`
	GatewayLabel      string `json:"gatewayLabel,omitempty"`
}

// LiveActivityTaskSnapshot mirrors Swift AgentTaskSnapshot inside AgentActivityAttributes.ContentState.
type LiveActivityTaskSnapshot struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Command   string `json:"command,omitempty"`
	IsWaiting bool   `json:"isWaiting"`
}

// LiveActivityContentState mirrors Swift AgentActivityAttributes.ContentState field-for-field.
// LastUpdated is encoded as Unix epoch seconds (1970); Swift ContentState.init(from:) decodes it safely.
type LiveActivityContentState struct {
	ConversationTitle string                     `json:"conversationTitle"`
	Status            string                     `json:"status"` // "RUNNING", "TASK_RUNNING", "WAITING_APPROVAL", "COMPLETED", "FAILED", "CANCELLED"
	StepCount         int                        `json:"stepCount"`
	LatestAction      string                     `json:"latestAction"`
	RunningTaskCount  int                        `json:"runningTaskCount"`
	RunningTasks      []LiveActivityTaskSnapshot `json:"runningTasks"`
	ActiveTaskTitle   string                     `json:"activeTaskTitle,omitempty"`
	ActiveTaskCommand string                     `json:"activeTaskCommand,omitempty"`
	HasPendingAction  bool                       `json:"hasPendingAction"`
	PendingStepIndex  *int                       `json:"pendingStepIndex,omitempty"`
	PendingActionKind string                     `json:"pendingActionKind,omitempty"`
	StartedAt         float64                    `json:"startedAt,omitempty"`
	LastUpdated       float64                    `json:"lastUpdated"`
}

type liveActivityTrack struct {
	firstSeenAt          time.Time            // when this working run was first observed (start debounce & startedAt timer)
	routineAnchorAt      time.Time            // anchor for stepped routine backoff (resets after leaving WAITING_APPROVAL)
	hasSentOnce          bool                 // true once at least one start/update push has actually been dispatched
	hasSentOnceByDevice  map[string]bool      // deviceID -> true once at least one push succeeded for this device
	lastStatusByDevice   map[string]string    // deviceID -> last successfully pushed status
	lastPendingByDevice  map[string]bool      // deviceID -> last successfully pushed HasPendingAction
	lastHashByDevice     map[string]string    // deviceID -> last pushed ContentState hash
	lastSentAtByDevice   map[string]time.Time // deviceID -> last successful/attempted send time
	deferredSyncByDevice map[string]bool      // deviceID -> skipped routine push while foreground/desktop-muted; resync on exit
	lastStatus           string
	lastPending          bool
	lastSentAt           time.Time
	lastPlanDone         int
	lastPlanTotal        int
	startedAt            map[string]time.Time // deviceID -> last push-to-start time for this cascade
	startedSteps         map[string]int       // deviceID -> TotalSteps at last successful push-to-start
	startedPendingKey    map[string]string    // deviceID -> approvalKey at last successful push-to-start
	retryAfter           map[string]time.Time // deviceID -> earliest retry timestamp after push failure
	failCount            map[string]int       // deviceID -> consecutive failure count
}

type liveActivityPendingSlot struct {
	snap       *proxy.TrajectoryDetails
	allowStart bool
}

type liveActivityEndedMeta struct {
	endedAt     time.Time
	title       string
	finalStatus string
	stepCount   int
}

// LiveActivityDispatcher translates Antigravity trajectory states into throttled, budget-aware APNs Live Activity pushes.
type LiveActivityDispatcher struct {
	mu                      sync.Mutex
	client                  *APNsRelayClient
	enabled                 bool
	redact                  bool
	startDelay              time.Duration
	completedRetention      time.Duration
	reconcileLateTokenDelay time.Duration
	gatewayID               string
	gatewayName             string
	remoteHostResolver      func(cascadeID string) string
	nowFunc                 func() time.Time
	afterFunc               func(d time.Duration, fn func()) *time.Timer
	tracks                  map[string]*liveActivityTrack      // cascadeID -> tracking state
	retainedEnds            map[string]*liveActivityRetainedEnd // cascadeID -> active completed/failed retention window
	retainedSeq             uint64
	retainedWG              sync.WaitGroup
	endedAt                 map[string]time.Time             // cascadeID -> recent EndSession timestamp
	endedMeta               map[string]liveActivityEndedMeta // cascadeID -> recent EndSession metadata for late-token reconciliation
	endSeq                  map[string]uint64                // cascadeID -> monotonic EndSession/eviction counter
	endRetryAfter           map[string]time.Time           // "deviceID\x00cascadeID" -> earliest retry timestamp after transient end failure
	endFailCount            map[string]int                 // "deviceID\x00cascadeID" -> consecutive transient end failure count
	cascadeStripes          [64]sync.Mutex                 // fixed striped locks for per-cascade send serialization
	members                 map[string]*liveActivityMember // cascades admitted to hold a card (cap MaxLiveActivityCards)
	coalesceMu              sync.Mutex
	pendingLatest           map[string]liveActivityPendingSlot
	detailsPreprocessor     func(ctx context.Context, details *proxy.TrajectoryDetails, fallbackLang string)
	activeStreamCheck       func(deviceID, cascadeID string) bool
	activeDeviceCheck       func(deviceID string) bool
	desktopMuteStartCheck   func(cascadeID string, hasPendingAction bool) (bool, time.Duration, int)
	desktopMuteRoutineCheck func() (muted bool, antigravityForeground bool, idle time.Duration, thresholdSec int)
	desktopMuteLoggedAt     map[string]time.Time
	coalesceInFlight        map[string]bool
	coalesceWorkers         int
	reconcileMu             sync.Mutex
	reconcileCancel         map[string]context.CancelFunc // "deviceID\x00cascadeID" -> cancel pending reconcile
	reconcileGen            map[string]uint64             // "deviceID\x00cascadeID" -> active monotonic generation
	reconcileSeq            uint64                        // global monotonic generation counter (prevents ABA on delete)
	reconcileSem            chan struct{}
}

// SetStartDelay overrides the Push-to-Start debounce duration for non-pending running tasks.
// Pending approvals/proceeds always bypass the start delay.
func (d *LiveActivityDispatcher) SetStartDelay(delay time.Duration) {
	if d == nil {
		return
	}
	if delay < 0 {
		delay = 0
	}
	if delay > liveActivityMaxStartDelay {
		delay = liveActivityMaxStartDelay
	}
	d.mu.Lock()
	d.startDelay = delay
	d.mu.Unlock()
}

// SetCompletedRetention overrides how long COMPLETED/FAILED Live Activities remain active
// (showing the completed/error badge in Dynamic Island & Lock Screen) before auto-dismissing.
// A zero duration disables retention and ends sessions immediately.
func (d *LiveActivityDispatcher) SetCompletedRetention(delay time.Duration) {
	if d == nil {
		return
	}
	if delay < 0 {
		delay = 0
	}
	if delay > liveActivityMaxCompletedRetention {
		delay = liveActivityMaxCompletedRetention
	}
	d.mu.Lock()
	d.completedRetention = delay
	d.mu.Unlock()
}

// CompletedRetention returns the active retention duration for COMPLETED/FAILED Live Activities.
func (d *LiveActivityDispatcher) CompletedRetention() time.Duration {
	if d == nil {
		return 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.completedRetention
}

// IsRetained reports whether cascadeID is currently in its completed/failed retention window.
func (d *LiveActivityDispatcher) IsRetained(cascadeID string) bool {
	if d == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.retainedEnds[strings.TrimSpace(cascadeID)]
	return ok
}

// RetainedCompletedAt returns the completion timestamp if cascadeID is currently retained.
func (d *LiveActivityDispatcher) RetainedCompletedAt(cascadeID string) (time.Time, bool) {
	if d == nil || strings.TrimSpace(cascadeID) == "" {
		return time.Time{}, false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	ret, ok := d.retainedEnds[strings.TrimSpace(cascadeID)]
	if !ok || ret == nil {
		return time.Time{}, false
	}
	return ret.completedAt, true
}

// StopRetainedTimers cancels all pending completed-retention timers cleanly (e.g. on shutdown).
func (d *LiveActivityDispatcher) StopRetainedTimers() {
	if d == nil {
		return
	}
	d.mu.Lock()
	for cid, ret := range d.retainedEnds {
		if ret != nil && ret.timer != nil {
			ret.timer.Stop()
		}
		delete(d.retainedEnds, cid)
		if m, ok := d.members[cid]; ok && m.retainedCompleted {
			delete(d.members, cid)
		}
	}
	client := d.client
	d.mu.Unlock()
	d.retainedWG.Wait()
	if client != nil {
		if st := client.Store(); st != nil {
			st.WaitPendingWrites()
		}
	}
}

// cancelRetainedLocked stops and removes any active completed-retention entry for cascadeID.
// Caller holds d.mu.
func (d *LiveActivityDispatcher) cancelRetainedLocked(cascadeID string) *liveActivityRetainedEnd {
	if d.retainedEnds == nil {
		return nil
	}
	ret, ok := d.retainedEnds[cascadeID]
	if !ok {
		return nil
	}
	if ret != nil && ret.timer != nil {
		ret.timer.Stop()
	}
	delete(d.retainedEnds, cascadeID)
	return ret
}

// SetDesktopMuteStartChecker registers a callback reporting whether Push-to-Start Live Activities
// should be suppressed because the user is currently active at the desktop.
func (d *LiveActivityDispatcher) SetDesktopMuteStartChecker(fn func(cascadeID string, hasPendingAction bool) (bool, time.Duration, int)) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.desktopMuteStartCheck = fn
	d.mu.Unlock()
}

// SetDesktopMuteRoutineChecker registers a callback reporting whether routine (priority=5) Live Activity
// updates should be muted while the user is actively using the desktop, or relaxed to the slow cadence
// when Antigravity Desktop itself is actively in the foreground.
func (d *LiveActivityDispatcher) SetDesktopMuteRoutineChecker(fn func() (muted bool, antigravityForeground bool, idle time.Duration, thresholdSec int)) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.desktopMuteRoutineCheck = fn
	d.mu.Unlock()
}

func (d *LiveActivityDispatcher) logDesktopMuteStart(cascadeID string, idle time.Duration, thresholdSec int, now time.Time) {
	if d == nil {
		return
	}
	d.mu.Lock()
	if d.desktopMuteLoggedAt == nil {
		d.desktopMuteLoggedAt = make(map[string]time.Time)
	}
	last, ok := d.desktopMuteLoggedAt[cascadeID]
	shouldLog := !ok || now.Sub(last) >= time.Minute
	if shouldLog {
		d.desktopMuteLoggedAt[cascadeID] = now
	}
	d.mu.Unlock()
	if shouldLog {
		slog.Info(
			"[LiveActivity] 🔇 Desktop active; suppressed Push-to-Start",
			"cascade_id", shortID(cascadeID),
			"idle_s", int(idle.Seconds()),
			"threshold_s", thresholdSec,
		)
	}
}

func (d *LiveActivityDispatcher) logDesktopMuteRoutine(cascadeID string, idle time.Duration, thresholdSec int, now time.Time) {
	if d == nil {
		return
	}
	d.mu.Lock()
	if d.desktopMuteLoggedAt == nil {
		d.desktopMuteLoggedAt = make(map[string]time.Time)
	}
	key := "routine:" + cascadeID
	last, ok := d.desktopMuteLoggedAt[key]
	shouldLog := !ok || now.Sub(last) >= 2*time.Minute
	if shouldLog {
		d.desktopMuteLoggedAt[key] = now
	}
	d.mu.Unlock()
	if shouldLog {
		slog.Debug(
			"[LiveActivity] 🔇 Desktop active; paused routine Live Activity update",
			"cascade_id", shortID(cascadeID),
			"idle_s", int(idle.Seconds()),
			"threshold_s", thresholdSec,
		)
	}
}

// SetActiveStreamChecker registers a callback reporting whether deviceID is actively streaming cascadeID
// over WebSocket. When true, routine (priority=5) APNs Live Activity updates for that device are skipped
// because the foreground app already updates ActivityKit locally from the live stream.
func (d *LiveActivityDispatcher) SetActiveStreamChecker(fn func(deviceID, cascadeID string) bool) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.activeStreamCheck = fn
	d.mu.Unlock()
}

// SetActiveDeviceChecker registers a device-level foreground presence callback reporting whether
// deviceID currently holds any live foreground WebSocket (e.g. /gateway/events or chat stream).
// When true, routine updates and non-pending Push-to-Start pushes are skipped because the foreground
// iOS app already manages ActivityKit cards locally.
func (d *LiveActivityDispatcher) SetActiveDeviceChecker(fn func(deviceID string) bool) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.activeDeviceCheck = fn
	d.mu.Unlock()
}

func (d *LiveActivityDispatcher) isDeviceForegroundActive(deviceID, cascadeID string) bool {
	if d == nil || deviceID == "" {
		return false
	}
	d.mu.Lock()
	streamFn := d.activeStreamCheck
	deviceFn := d.activeDeviceCheck
	d.mu.Unlock()
	if cascadeID != "" && streamFn != nil && streamFn(deviceID, cascadeID) {
		return true
	}
	if deviceFn != nil && deviceFn(deviceID) {
		return true
	}
	return false
}

// SetRedact enables or disables strict push redaction for Live Activity updates and Push-to-Start payloads.
func (d *LiveActivityDispatcher) SetRedact(enabled bool) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.redact = enabled
	d.mu.Unlock()
}

// Redact reports whether Live Activity redaction is active.
func (d *LiveActivityDispatcher) Redact() bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.redact
}

// admitLocked decides whether cascadeID may hold a card. Caller holds d.mu.
// Returns the evicted cascade (if any) that must be ended.
// Eviction priority (lowest evicted first):
//  1. retainedCompleted cards (completed/failed grace window) — yield to ANY active newcomer
//  2. non-pending running cards — yield only to WAITING_APPROVAL newcomers
func (d *LiveActivityDispatcher) admitLocked(cascadeID string, pending bool, title string, steps int, now time.Time) (bool, string, *liveActivityMember) {
	for cid, m := range d.members {
		if cid != cascadeID && !m.retainedCompleted && now.Sub(m.lastSeen) > liveActivityMemberTTL {
			delete(d.members, cid)
		}
	}
	if m, ok := d.members[cascadeID]; ok {
		m.pending, m.retainedCompleted, m.lastSeen, m.title, m.steps = pending, false, now, title, steps
		return true, "", nil
	}
	nm := &liveActivityMember{pending: pending, retainedCompleted: false, lastSeen: now, title: title, steps: steps}
	if len(d.members) < MaxLiveActivityCards {
		d.members[cascadeID] = nm
		return true, "", nil
	}
	// Always evict retained completed/failed cards first so finished sessions never block active work.
	victim := ""
	for cid, m := range d.members {
		if !m.retainedCompleted {
			continue
		}
		if victim == "" || m.lastSeen.Before(d.members[victim].lastSeen) {
			victim = cid
		}
	}
	if victim == "" {
		if !pending {
			return false, "", nil
		}
		for cid, m := range d.members {
			if m.pending {
				continue
			}
			if victim == "" || m.lastSeen.Before(d.members[victim].lastSeen) {
				victim = cid
			}
		}
	}
	if victim == "" {
		return false, "", nil
	}
	vm := d.members[victim]
	delete(d.members, victim)
	d.members[cascadeID] = nm
	return true, victim, vm
}

// NewLiveActivityDispatcher constructs a LiveActivityDispatcher backed by client.
func NewLiveActivityDispatcher(client *APNsRelayClient, enabled bool) *LiveActivityDispatcher {
	return &LiveActivityDispatcher{
		client:                  client,
		enabled:                 enabled,
		startDelay:              defaultLiveActivityStartDelay(),
		completedRetention:      defaultLiveActivityCompletedRetentionDuration(),
		reconcileLateTokenDelay: liveActivityReconcileLateTokenDelay,
		nowFunc:                 time.Now,
		afterFunc:               time.AfterFunc,
		tracks:                  make(map[string]*liveActivityTrack),
		retainedEnds:            make(map[string]*liveActivityRetainedEnd),
		endedAt:                 make(map[string]time.Time),
		endedMeta:               make(map[string]liveActivityEndedMeta),
		endSeq:                  make(map[string]uint64),
		endRetryAfter:           make(map[string]time.Time),
		endFailCount:            make(map[string]int),
		members:                 make(map[string]*liveActivityMember),
		pendingLatest:           make(map[string]liveActivityPendingSlot),
		coalesceInFlight:        make(map[string]bool),
		reconcileCancel:         make(map[string]context.CancelFunc),
		reconcileGen:            make(map[string]uint64),
		reconcileSem:            make(chan struct{}, maxLiveActivityReconcileConcurrency),
	}
}

// SetGatewayIdentity configures the stable gateway ID and display name embedded in Live Activity Push-to-Start attributes.
func (d *LiveActivityDispatcher) SetGatewayIdentity(gatewayID, gatewayName string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.gatewayID = strings.TrimSpace(gatewayID)
	d.gatewayName = strings.TrimSpace(gatewayName)
	d.mu.Unlock()
}

// SetRemoteHostResolver configures an optional callback resolving a Remote Control cascadeId
// to its peer machine display name for Live Activity GatewayLabel attribution.
func (d *LiveActivityDispatcher) SetRemoteHostResolver(fn func(cascadeID string) string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.remoteHostResolver = fn
	d.mu.Unlock()
}

func cascadeStripeIndex(cascadeID string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(cascadeID))
	return h.Sum32() & 63
}

func (d *LiveActivityDispatcher) lockCascade(cascadeID string) func() {
	idx := cascadeStripeIndex(cascadeID)
	d.cascadeStripes[idx].Lock()
	return d.cascadeStripes[idx].Unlock
}

// EnqueueLatest coalesces high-frequency trajectory updates per cascade (single-slot latest-wins)
// and dispatches them asynchronously using a bounded, self-draining worker pool.
func (d *LiveActivityDispatcher) EnqueueLatest(details *proxy.TrajectoryDetails) {
	d.enqueueLatest(details, true)
}

// EnqueueExistingLatest coalesces updates for already-active Live Activities without ever
// triggering a new Push-to-Start. If an unconsumed EnqueueLatest(allowStart=true) slot is already
// pending for the same cascade, allowStart remains true (monotonic merge).
func (d *LiveActivityDispatcher) EnqueueExistingLatest(details *proxy.TrajectoryDetails) {
	d.enqueueLatest(details, false)
}

func (d *LiveActivityDispatcher) enqueueLatest(details *proxy.TrajectoryDetails, allowStart bool) {
	if !d.IsActive() || details == nil || strings.TrimSpace(details.CascadeID) == "" {
		return
	}
	if strings.TrimSpace(details.ParentConversation) != "" {
		return
	}
	snap := *details
	if len(details.RunningTasks) > 0 {
		snap.RunningTasks = append([]proxy.RunningTaskItem(nil), details.RunningTasks...)
	}
	if hasActiveInteraction(details) {
		pi := *details.PendingInteraction
		snap.PendingInteraction = &pi
	}

	d.coalesceMu.Lock()
	if d.pendingLatest == nil {
		d.pendingLatest = make(map[string]liveActivityPendingSlot)
	}
	if d.coalesceInFlight == nil {
		d.coalesceInFlight = make(map[string]bool)
	}
	if prev, exists := d.pendingLatest[snap.CascadeID]; exists {
		allowStart = prev.allowStart || allowStart
	}
	d.pendingLatest[snap.CascadeID] = liveActivityPendingSlot{snap: &snap, allowStart: allowStart}
	if !d.coalesceInFlight[snap.CascadeID] && d.coalesceWorkers < maxLiveActivityCoalesceWorkers {
		d.coalesceWorkers++
		go d.runCoalesceWorker()
	}
	d.coalesceMu.Unlock()
}

func (d *LiveActivityDispatcher) runCoalesceWorker() {
	for {
		d.coalesceMu.Lock()
		var pickedID string
		var pickedSlot liveActivityPendingSlot
		for cid, s := range d.pendingLatest {
			if !d.coalesceInFlight[cid] {
				pickedID = cid
				pickedSlot = s
				delete(d.pendingLatest, cid)
				d.coalesceInFlight[cid] = true
				break
			}
		}
		if pickedSlot.snap == nil {
			d.coalesceWorkers--
			d.coalesceMu.Unlock()
			return
		}
		d.coalesceMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		d.syncFromDetails(ctx, pickedSlot.snap, pickedSlot.allowStart)
		cancel()

		d.coalesceMu.Lock()
		delete(d.coalesceInFlight, pickedID)
		d.coalesceMu.Unlock()
	}
}

// HasStateForCascade reports whether any device holds a Live Activity update token,
// Push-to-Start marker, or active in-memory track/member/pending update for cascadeID.
func (d *LiveActivityDispatcher) HasStateForCascade(cascadeID string) bool {
	if d == nil || !d.enabled || d.client == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	d.mu.Lock()
	_, hasTrack := d.tracks[cascadeID]
	_, hasMember := d.members[cascadeID]
	_, hasRetained := d.retainedEnds[cascadeID]
	d.mu.Unlock()
	if hasTrack || hasMember || hasRetained {
		return true
	}
	d.coalesceMu.Lock()
	_, hasPending := d.pendingLatest[cascadeID]
	d.coalesceMu.Unlock()
	if hasPending {
		return true
	}
	if store := d.client.Store(); store != nil {
		return store.HasLiveActivityStateForCascade(cascadeID)
	}
	return false
}

// IsActive reports whether Live Activity pushing is enabled and at least one iOS device is subscribed.
func (d *LiveActivityDispatcher) IsActive() bool {
	return d != nil && d.enabled && d.client != nil && d.client.HasLiveActivityTargets()
}

// SetDetailsPreprocessor registers an optional callback run asynchronously right before building
// non-redacted Live Activity ContentState (used to apply/wait briefly for AI Assist translations).
func (d *LiveActivityDispatcher) SetDetailsPreprocessor(fn func(ctx context.Context, details *proxy.TrajectoryDetails, fallbackLang string)) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.detailsPreprocessor = fn
	d.mu.Unlock()
}

// BuildContentState builds a compact (< 1.5 KB) LiveActivityContentState from TrajectoryDetails
// using the gateway's active language.
func BuildContentState(details *proxy.TrajectoryDetails, now time.Time) LiveActivityContentState {
	return BuildContentStateForLang(details, now, i18n.GetLang())
}

func isLiveActivityUntitledTitle(title string) bool {
	t := strings.TrimSpace(title)
	return t == "" ||
		t == MsgUntitledSession ||
		t == "当前会话" ||
		t == "未命名會話" ||
		t == "目前會話" ||
		t == "未命名對話" ||
		t == "目前對話" ||
		t == "無題のセッション" ||
		t == "現在のセッション" ||
		t == "Adsız Oturum" ||
		t == "Adsız Sohbet" ||
		t == "Mevcut Oturum" ||
		t == "Yeni Sohbet" ||
		t == "Phiên chưa đặt tên" ||
		t == "Cuộc trò chuyện chưa đặt tên" ||
		t == "Phiên hiện tại" ||
		t == "Hội thoại mới" ||
		t == "제목 없는 세션" ||
		t == "제목 없는 대화" ||
		t == "현재 세션" ||
		t == "새 대화" ||
		strings.EqualFold(t, "Sessão sem título") ||
		strings.EqualFold(t, "Conversa sem título") ||
		strings.EqualFold(t, "Sessão atual") ||
		strings.EqualFold(t, "Nova conversa") ||
		strings.EqualFold(t, "Безымянная сессия") ||
		strings.EqualFold(t, "Безымянный чат") ||
		strings.EqualFold(t, "Текущая сессия") ||
		strings.EqualFold(t, "Новый чат") ||
		strings.EqualFold(t, "Sesión sin título") ||
		strings.EqualFold(t, "Chat sin título") ||
		strings.EqualFold(t, "Sesión actual") ||
		strings.EqualFold(t, "Nuevo chat") ||
		strings.EqualFold(t, "Unbenannte Sitzung") ||
		strings.EqualFold(t, "Unbenannter Chat") ||
		strings.EqualFold(t, "Aktuelle Sitzung") ||
		strings.EqualFold(t, "Neuer Chat") ||
		strings.EqualFold(t, "Session sans titre") ||
		strings.EqualFold(t, "Chat sans titre") ||
		strings.EqualFold(t, "Session actuelle") ||
		strings.EqualFold(t, "Nouveau chat") ||
		strings.EqualFold(t, "Sesi tanpa judul") ||
		strings.EqualFold(t, "Obrolan tanpa judul") ||
		strings.EqualFold(t, "Sesi saat ini") ||
		strings.EqualFold(t, "Obrolan baru") ||
		t == "เซสชันไม่มีชื่อ" ||
		t == "แชทไม่มีชื่อ" ||
		t == "เซสชันปัจจุบัน" ||
		t == "แชทใหม่" ||
		strings.EqualFold(t, "Сесія без назви") ||
		strings.EqualFold(t, "Чат без назви") ||
		strings.EqualFold(t, "Поточна сесія") ||
		strings.EqualFold(t, "Новий чат") ||
		t == "הפעלה ללא כותרת" ||
		t == "צ'אט ללא כותרת" ||
		t == "הפעלה נוכחית" ||
		t == "צ'אט חדש" ||
		strings.EqualFold(t, "Sesi tanpa tajuk") ||
		strings.EqualFold(t, "Sembang tanpa tajuk") ||
		strings.EqualFold(t, "Sesi semasa") ||
		strings.EqualFold(t, "Sembang baharu") ||
		strings.EqualFold(t, "Untitled") ||
		strings.EqualFold(t, "Untitled Session") ||
		strings.EqualFold(t, "Current Session") ||
		strings.EqualFold(t, "New Chat")
}

func hasActiveProceed(details *proxy.TrajectoryDetails) bool {
	return details != nil && details.CanProceed && !details.ProceedDismissed
}

func hasActiveInteraction(details *proxy.TrajectoryDetails) bool {
	return details != nil && details.PendingInteraction != nil && !details.InteractionDismissed
}

func hasActiveError(details *proxy.TrajectoryDetails) bool {
	if details == nil || details.ErrorDismissed {
		return false
	}
	return details.Status == "CASCADE_RUN_STATUS_FAILED" || details.Status == "CASCADE_RUN_STATUS_ERROR" || details.HasError
}

// BuildContentStateForLang builds a compact (< 1.5 KB) LiveActivityContentState localized for lang.
func BuildContentStateForLang(details *proxy.TrajectoryDetails, now time.Time, lang string) LiveActivityContentState {
	resolvedLang := i18n.ResolveLang(lang)
	title := strings.TrimSpace(SanitizePushText(details.Title))
	if isLiveActivityUntitledTitle(title) {
		title = "Multigravity Agent"
	}
	title = truncateString(title, 40)

	var blockingTasks []proxy.RunningTaskItem
	for _, t := range details.RunningTasks {
		if !t.IsDaemon {
			blockingTasks = append(blockingTasks, t)
		}
	}

	hasPending := hasActiveProceed(details) || hasActiveInteraction(details)
	isRunning := details.Status == "CASCADE_RUN_STATUS_RUNNING"

	status := "RUNNING"
	if hasPending {
		status = "WAITING_APPROVAL"
	} else if (len(blockingTasks) > 0 || details.HasRunningSubagents) && !isRunning {
		status = "TASK_RUNNING"
	} else if isCanceledRunStatus(details.Status) {
		status = "CANCELLED"
	} else if hasActiveError(details) {
		status = "FAILED"
	} else if !isRunning {
		status = "COMPLETED"
	}

	var pendingStep *int
	var pendingKind string
	if hasActiveInteraction(details) {
		idx := details.PendingInteraction.StepIndex
		pendingStep = &idx
		pendingKind = details.PendingInteraction.Type
	} else if hasActiveProceed(details) {
		idx := details.TotalSteps
		pendingStep = &idx
		pendingKind = "proceed"
	}

	snapshots := make([]LiveActivityTaskSnapshot, 0, 2)
	var activeTaskTitle, activeTaskCmd string
	for i, t := range blockingTasks {
		tTitle := strings.TrimSpace(t.ToolSummary)
		if tTitle == "" {
			tTitle = strings.TrimSpace(t.ToolAction)
		}
		if tTitle == "" {
			tTitle = strings.TrimSpace(t.ToolName)
		}
		if tTitle == "" {
			tTitle = msgDefaultTaskFor(resolvedLang)
		}
		tTitle = truncateString(SanitizePushText(tTitle), 40)
		tCmd := truncateString(SanitizePushText(strings.TrimSpace(t.CommandLine)), 60)
		if i == 0 {
			activeTaskTitle = tTitle
			activeTaskCmd = tCmd
		}
		if i < 2 {
			snapshots = append(snapshots, LiveActivityTaskSnapshot{
				ID:        truncateString(t.ID, 32),
				Title:     tTitle,
				Command:   tCmd,
				IsWaiting: false,
			})
		}
	}

	latestAction := SanitizePushText(buildLatestActionSummaryForLang(details, activeTaskTitle, resolvedLang))

	stepCount := details.TotalSteps
	if stepCount < 1 {
		stepCount = 1
	}

	return LiveActivityContentState{
		ConversationTitle: title,
		Status:            status,
		StepCount:         stepCount,
		LatestAction:      truncateString(latestAction, 100),
		RunningTaskCount:  len(blockingTasks),
		RunningTasks:      snapshots,
		ActiveTaskTitle:   activeTaskTitle,
		ActiveTaskCommand: activeTaskCmd,
		HasPendingAction:  hasPending,
		PendingStepIndex:  pendingStep,
		PendingActionKind: pendingKind,
		LastUpdated:       float64(now.Unix()),
	}
}

// BuildRedactedContentStateForLang builds a privacy-redacted LiveActivityContentState that strips
// conversation titles, commands, paths, focus text, and agent prose, retaining only status,
// risk/approval category, and numeric progress counts (e.g. "3/5" or step counts).
func BuildRedactedContentStateForLang(details *proxy.TrajectoryDetails, now time.Time, lang string) LiveActivityContentState {
	resolvedLang := i18n.ResolveLang(lang)

	var blockingCount int
	for _, t := range details.RunningTasks {
		if !t.IsDaemon {
			blockingCount++
		}
	}

	hasPending := hasActiveProceed(details) || hasActiveInteraction(details)
	isRunning := details.Status == "CASCADE_RUN_STATUS_RUNNING"

	status := "RUNNING"
	if hasPending {
		status = "WAITING_APPROVAL"
	} else if (blockingCount > 0 || details.HasRunningSubagents) && !isRunning {
		status = "TASK_RUNNING"
	} else if isCanceledRunStatus(details.Status) {
		status = "CANCELLED"
	} else if hasActiveError(details) {
		status = "FAILED"
	} else if !isRunning {
		status = "COMPLETED"
	}

	var pendingStep *int
	var pendingKind string
	if hasActiveInteraction(details) {
		idx := details.PendingInteraction.StepIndex
		pendingStep = &idx
		pendingKind = details.PendingInteraction.Type
	} else if hasActiveProceed(details) {
		idx := details.TotalSteps
		pendingStep = &idx
		pendingKind = "proceed"
	}

	latestAction := buildRedactedLatestActionForLang(details, blockingCount, resolvedLang)
	stepCount := details.TotalSteps
	if stepCount < 1 {
		stepCount = 1
	}

	return LiveActivityContentState{
		ConversationTitle: msgRedactedSessionTitleFor(resolvedLang),
		Status:            status,
		StepCount:         stepCount,
		LatestAction:      truncateString(latestAction, 100),
		RunningTaskCount:  blockingCount,
		RunningTasks:      []LiveActivityTaskSnapshot{},
		HasPendingAction:  hasPending,
		PendingStepIndex:  pendingStep,
		PendingActionKind: pendingKind,
		LastUpdated:       float64(now.Unix()),
	}
}

func buildRedactedLatestActionForLang(details *proxy.TrajectoryDetails, blockingCount int, lang string) string {
	resolvedLang := i18n.ResolveLang(lang)
	if hasActiveInteraction(details) {
		pi := details.PendingInteraction
		if pi.ApprovalPreview != nil && pi.ApprovalPreview.RiskLevel == "high" && pi.Type != "ask_question" {
			return msgRedactedLiveActivityHighRiskFor(resolvedLang)
		}
		return i18n.CatFor(resolvedLang, "notifier.live_activity.waiting_for_approval")
	}
	if hasActiveProceed(details) {
		return i18n.CatFor(resolvedLang, "notifier.live_activity.plan_ready_tap_proceed")
	}
	if details.ActivePlan != nil && details.ActivePlan.TotalCount > 0 {
		return fmt.Sprintf("%d/%d", details.ActivePlan.DoneCount, details.ActivePlan.TotalCount)
	}
	if blockingCount > 0 {
		return msgRedactedLiveActivityRunningTasksFor(resolvedLang, blockingCount)
	}
	if details.TotalSteps > 0 {
		return i18n.CatKVFor(resolvedLang, "notifier.live_activity.running_step_p1", "p1", details.TotalSteps)
	}
	return i18n.CatFor(resolvedLang, "notifier.live_activity.agent_is_working")
}

func buildLatestActionSummaryForLang(details *proxy.TrajectoryDetails, activeTaskTitle, lang string) string {
	resolvedLang := i18n.ResolveLang(lang)
	if hasActiveInteraction(details) {
		pi := proxy.LocalizePendingInteractionForLang(details.PendingInteraction, resolvedLang)
		target := strings.TrimSpace(SanitizePushText(pi.Target))
		summary := target
		if summary == "" {
			summary = strings.TrimSpace(SanitizePushText(pi.Title))
		}
		if summary == "" {
			return i18n.CatFor(resolvedLang, "notifier.live_activity.waiting_for_approval")
		}
		return i18n.CatKVFor(resolvedLang, "notifier.live_activity.approval_p1", "p1", truncateString(summary, 80))
	}
	if hasActiveProceed(details) {
		return i18n.CatFor(resolvedLang, "notifier.live_activity.plan_ready_tap_proceed")
	}
	if activeTaskTitle != "" {
		return activeTaskTitle
	}
	if summary := buildPlanOrFocusSummary(details); summary != "" {
		return summary
	}
	if details.TaskProgress != nil {
		if s := strings.TrimSpace(details.TaskProgress.TaskStatus); s != "" {
			return s
		}
		if s := strings.TrimSpace(details.TaskProgress.TaskName); s != "" {
			return s
		}
	}
	if latestText, _ := ExtractLatestAgentResponse(details.Steps); latestText != "" {
		// Use first non-empty line to keep Lock Screen / Dynamic Island crisp
		for _, line := range strings.Split(latestText, "\n") {
			clean := strings.TrimSpace(strings.TrimLeft(line, "#*- >`"))
			if clean != "" {
				return clean
			}
		}
	}
	if details.TotalSteps > 0 {
		return i18n.CatKVFor(resolvedLang, "notifier.live_activity.running_step_p1", "p1", details.TotalSteps)
	}
	return i18n.CatFor(resolvedLang, "notifier.live_activity.agent_is_working")
}

func buildPlanOrFocusSummary(details *proxy.TrajectoryDetails) string {
	if details == nil {
		return ""
	}
	focus := strings.TrimSpace(details.ActiveFocus)
	plan := details.ActivePlan
	if plan != nil && len(plan.Items) > 0 {
		prefix := ""
		if plan.TotalCount > 0 {
			prefix = fmt.Sprintf("%d/%d", plan.DoneCount, plan.TotalCount)
		}
		if focus != "" {
			if prefix != "" {
				return prefix + " · " + focus
			}
			return focus
		}
		for _, it := range plan.Items {
			if it.Status == "in_progress" && strings.TrimSpace(it.Title) != "" {
				if prefix != "" {
					return prefix + " · " + strings.TrimSpace(it.Title)
				}
				return strings.TrimSpace(it.Title)
			}
		}
	}
	return focus
}

// SyncFromDetails dispatches a Live Activity start or update push when warranted by state change and throttling rules.
func (d *LiveActivityDispatcher) SyncFromDetails(ctx context.Context, details *proxy.TrajectoryDetails) {
	d.syncFromDetails(ctx, details, true)
}

// SyncExistingFromDetails updates already-running Live Activities (those with an active update token)
// without ever emitting a brand-new Push-to-Start ("start") event. Used during gateway startup
// reconciliation so historical sessions never spontaneously resurrect on Dynamic Island after restarts.
func (d *LiveActivityDispatcher) SyncExistingFromDetails(ctx context.Context, details *proxy.TrajectoryDetails) {
	d.syncFromDetails(ctx, details, false)
}

func (d *LiveActivityDispatcher) syncFromDetails(ctx context.Context, details *proxy.TrajectoryDetails, allowStart bool) {
	if !d.IsActive() || details == nil || strings.TrimSpace(details.CascadeID) == "" {
		return
	}
	// Subagents share the parent conversation's Live Activity and never spawn separate cards.
	if strings.TrimSpace(details.ParentConversation) != "" {
		return
	}

	cascadeID := details.CascadeID
	cascadeStripe := cascadeStripeIndex(cascadeID)
	d.cascadeStripes[cascadeStripe].Lock()
	cascadeLocked := true
	defer func() {
		if cascadeLocked {
			d.cascadeStripes[cascadeStripe].Unlock()
		}
	}()

	now := d.nowFunc()
	syncStartedAt := now
	d.mu.Lock()
	initialEndSeq := d.endSeq[cascadeID]
	if ended, ok := d.endedAt[cascadeID]; ok && now.Sub(ended) < 3*time.Second {
		d.mu.Unlock()
		return
	}
	d.mu.Unlock()

	redact := d.Redact()
	d.mu.Lock()
	preproc := d.detailsPreprocessor
	d.mu.Unlock()

	var baseState LiveActivityContentState
	if redact {
		baseState = BuildRedactedContentStateForLang(details, now, i18n.GetLang())
	} else {
		baseState = BuildContentState(details, now)
	}

	// Never Push-to-Start or emit non-end updates for terminal states (COMPLETED / FAILED / CANCELLED).
	// Terminal transitions are handled exclusively by EndSession / EndSessionImmediate.
	if isTerminalLiveActivityStatus(baseState.Status) {
		return
	}

	targets := d.client.Store().ListLiveActivityTargetsAt(cascadeID, allowStart, now)
	if len(targets) == 0 {
		return
	}

	hasStartTarget := false
	for _, t := range targets {
		if t.IsStart {
			hasStartTarget = true
			break
		}
	}
	// Ensure a track exists early (even if desktop-muted on the first tick) so firstSeenAt accurately
	// reflects true run duration: short <15s runs stay debounced, while a task that already ran >15s
	// at the desktop can Push-to-Start immediately the moment the user locks their computer.
	d.mu.Lock()
	delete(d.endedMeta, cascadeID)
	d.cancelRetainedLocked(cascadeID)
	tr, exists := d.tracks[cascadeID]
	if !exists {
		tr = &liveActivityTrack{
			firstSeenAt:          now,
			routineAnchorAt:      now,
			lastHashByDevice:     make(map[string]string),
			lastSentAtByDevice:   make(map[string]time.Time),
			deferredSyncByDevice: make(map[string]bool),
			startedAt:            make(map[string]time.Time),
			startedSteps:         make(map[string]int),
			startedPendingKey:    make(map[string]string),
			retryAfter:           make(map[string]time.Time),
			failCount:            make(map[string]int),
		}
		d.tracks[cascadeID] = tr
	} else {
		if tr.firstSeenAt.IsZero() {
			tr.firstSeenAt = now
		}
		if tr.routineAnchorAt.IsZero() {
			tr.routineAnchorAt = tr.firstSeenAt
		}
		if tr.lastHashByDevice == nil {
			tr.lastHashByDevice = make(map[string]string)
		}
		if tr.lastSentAtByDevice == nil {
			tr.lastSentAtByDevice = make(map[string]time.Time)
		}
		if tr.deferredSyncByDevice == nil {
			tr.deferredSyncByDevice = make(map[string]bool)
		}
		if tr.startedSteps == nil {
			tr.startedSteps = make(map[string]int)
		}
		if tr.startedPendingKey == nil {
			tr.startedPendingKey = make(map[string]string)
		}
	}
	startDelay := d.startDelay
	firstSeenAt := tr.firstSeenAt
	muteCheck := d.desktopMuteStartCheck
	activeDeviceCheck := d.activeDeviceCheck
	activeStreamCheck := d.activeStreamCheck
	routineMuteCheck := d.desktopMuteRoutineCheck
	d.mu.Unlock()

	if hasStartTarget && muteCheck != nil {
		if suppressed, idle, thresholdSec := muteCheck(cascadeID, baseState.HasPendingAction); suppressed {
			filtered := targets[:0]
			for _, t := range targets {
				if !t.IsStart {
					filtered = append(filtered, t)
				}
			}
			targets = filtered
			d.logDesktopMuteStart(cascadeID, idle, thresholdSec, now)
			if len(targets) == 0 {
				return
			}
		}
	}

	isForegroundDevice := func(devID string) bool {
		if devID == "" {
			return false
		}
		if activeStreamCheck != nil && activeStreamCheck(devID, cascadeID) {
			return true
		}
		if activeDeviceCheck != nil && activeDeviceCheck(devID) {
			return true
		}
		return false
	}

	// Filter non-pending Push-to-Start targets that are still inside the short-task debounce window
	// or belong to a device currently open in the foreground (which starts Live Activities locally).
	eligibleTargets := make([]APNsLiveActivityTarget, 0, len(targets))
	hasUpdateTarget := false
	for _, t := range targets {
		if t.IsStart && !baseState.HasPendingAction {
			if startDelay > 0 && now.Sub(firstSeenAt) < startDelay {
				continue
			}
			if isForegroundDevice(t.DeviceID) {
				continue
			}
		}
		if !t.IsStart {
			hasUpdateTarget = true
		}
		eligibleTargets = append(eligibleTargets, t)
	}
	if len(eligibleTargets) == 0 {
		return
	}

	d.mu.Lock()
	allowed, victim, vm := d.admitLocked(cascadeID, baseState.HasPendingAction, baseState.ConversationTitle, baseState.StepCount, now)
	if !allowed {
		d.mu.Unlock()
		return
	}
	victimFinalStatus := "COMPLETED"
	if victim != "" {
		if evictedRet := d.cancelRetainedLocked(victim); evictedRet != nil && strings.TrimSpace(evictedRet.finalStatus) != "" {
			victimFinalStatus = evictedRet.finalStatus
		}
		delete(d.tracks, victim)
		d.endedAt[victim] = now
		if d.endedMeta == nil {
			d.endedMeta = make(map[string]liveActivityEndedMeta)
		}
		d.endedMeta[victim] = liveActivityEndedMeta{
			endedAt:     now,
			title:       vm.title,
			finalStatus: victimFinalStatus,
			stepCount:   vm.steps,
		}
		if d.endSeq == nil {
			d.endSeq = make(map[string]uint64)
		}
		d.endSeq[victim]++
	}
	d.mu.Unlock()
	if victim != "" {
		victimStripe := cascadeStripeIndex(victim)
		if victimStripe == cascadeStripe {
			// Same stripe is already held: evict victim directly without self-deadlock.
			d.client.Store().ClearLiveActivityStartedForCascade(victim)
			d.sendEnd(ctx, victim, vm.title, victimFinalStatus, vm.steps, "", now, true)
		} else {
			// Hold at most one stripe lock at a time (eliminates AB-BA stripe lock deadlocks):
			// release cascadeID's stripe while serializing victim's eviction under victim's stripe,
			// then re-acquire cascadeID's stripe and re-check whether cascadeID ended while unlocked.
			d.cascadeStripes[cascadeStripe].Unlock()
			cascadeLocked = false

			func() {
				unlockVictim := d.lockCascade(victim)
				defer unlockVictim()
				d.client.Store().ClearLiveActivityStartedForCascade(victim)
				d.sendEnd(ctx, victim, vm.title, victimFinalStatus, vm.steps, "", now, true)
			}()

			d.cascadeStripes[cascadeStripe].Lock()
			cascadeLocked = true

			d.mu.Lock()
			endedDuringEviction := d.endSeq[cascadeID] != initialEndSeq
			if !endedDuringEviction {
				if ended, ok := d.endedAt[cascadeID]; ok && ended.After(syncStartedAt) {
					endedDuringEviction = true
				}
			}
			if endedDuringEviction {
				d.mu.Unlock()
				return
			}
			d.mu.Unlock()
		}
	}

	// Probe desktop presence outside d.mu when there are active update targets.
	var (
		desktopRoutineMuted      bool
		antigravityDesktopActive bool
		desktopRoutineIdle       time.Duration
		desktopRoutineThreshold  int
	)
	if hasUpdateTarget && routineMuteCheck != nil {
		desktopRoutineMuted, antigravityDesktopActive, desktopRoutineIdle, desktopRoutineThreshold = routineMuteCheck()
	}

	planDone, planTotal := 0, 0
	if details.ActivePlan != nil && details.ActivePlan.TotalCount > 0 {
		planDone = details.ActivePlan.DoneCount
		planTotal = details.ActivePlan.TotalCount
	}

	// Precompute foreground status outside d.mu so external callbacks never run under d.mu.
	var fgByDevice map[string]bool
	if hasUpdateTarget && isForegroundDevice != nil {
		fgByDevice = make(map[string]bool, len(eligibleTargets))
		for _, t := range eligibleTargets {
			if t.IsStart {
				continue
			}
			if _, seen := fgByDevice[t.DeviceID]; !seen {
				fgByDevice[t.DeviceID] = isForegroundDevice(t.DeviceID)
			}
		}
	}

	d.mu.Lock()
	delete(d.endedMeta, cascadeID)
	tr = d.tracks[cascadeID]
	if tr == nil {
		tr = &liveActivityTrack{
			firstSeenAt:          firstSeenAt,
			routineAnchorAt:      firstSeenAt,
			hasSentOnceByDevice:  make(map[string]bool),
			lastStatusByDevice:   make(map[string]string),
			lastPendingByDevice:  make(map[string]bool),
			lastHashByDevice:     make(map[string]string),
			lastSentAtByDevice:   make(map[string]time.Time),
			deferredSyncByDevice: make(map[string]bool),
			startedAt:            make(map[string]time.Time),
			startedSteps:         make(map[string]int),
			startedPendingKey:    make(map[string]string),
			retryAfter:           make(map[string]time.Time),
			failCount:            make(map[string]int),
		}
		d.tracks[cascadeID] = tr
	}

	curPendingKey := approvalKeyForDetails(details)
	planProgressed := tr.hasSentOnce && planTotal > 0 &&
		(planDone > tr.lastPlanDone || (tr.lastPlanTotal == 0 && planTotal > 0))
	runAge := now.Sub(tr.routineAnchorAt)
	baseRoutineInterval := routineUpdateInterval(runAge, planProgressed, antigravityDesktopActive)

	// Pre-filter targets by backoff, push-to-start TTL, foreground/desktop suppression,
	// and stepped routine throttle before running per-device translation.
	type candidateTarget struct {
		target   APNsLiveActivityTarget
		critical bool
	}
	var candidates []candidateTarget
	prevHashes := make(map[string]string, len(eligibleTargets))
	suppressedByDesktopRoutine := false
	for _, t := range eligibleTargets {
		if until, ok := tr.retryAfter[t.DeviceID]; ok && now.Before(until) {
			continue
		}
		devCritical := !tr.hasSentOnceByDevice[t.DeviceID] ||
			tr.lastPendingByDevice[t.DeviceID] != baseState.HasPendingAction ||
			isCriticalLiveActivityStatusTransition(tr.lastStatusByDevice[t.DeviceID], baseState.Status)
		if t.IsStart {
			// Only remote-start once per working run (backed by both in-memory track and persisted store).
			// Past liveActivityStartRunTTL (2h), keep suppressing Push-to-Start on the same unbroken
			// track while TotalSteps and the pending approval key remain unchanged (prevents 2h zombie
			// Dynamic Island repeats while still allowing new turns or same-step different-resource approvals).
			if lastStart, ok := tr.startedAt[t.DeviceID]; ok {
				if now.Sub(lastStart) < liveActivityStartRunTTL {
					continue
				}
				if prevSteps, hasSteps := tr.startedSteps[t.DeviceID]; hasSteps &&
					details.TotalSteps <= prevSteps &&
					curPendingKey == tr.startedPendingKey[t.DeviceID] {
					continue
				}
			}
			candidates = append(candidates, candidateTarget{target: t, critical: true})
		} else {
			if !devCritical {
				if fgByDevice[t.DeviceID] {
					// Foreground app is already connected over WS and managing ActivityKit locally;
					// mark deferredSync so locking the phone promptly resyncs missed progress.
					tr.deferredSyncByDevice[t.DeviceID] = true
					continue
				}
				if desktopRoutineMuted {
					// User is actively at the desktop with DesktopActiveMute enabled; pause routine
					// progress pushes while keeping critical WAITING_APPROVAL and EndSession active.
					tr.deferredSyncByDevice[t.DeviceID] = true
					suppressedByDesktopRoutine = true
					continue
				}
				devMinInterval := baseRoutineInterval
				if tr.deferredSyncByDevice[t.DeviceID] && devMinInterval > liveActivityMinRoutineInterval {
					// Device just returned from foreground or desktop mute; resync at the 60s floor.
					devMinInterval = liveActivityMinRoutineInterval
				}
				if devLastSent, ok := tr.lastSentAtByDevice[t.DeviceID]; ok && !devLastSent.IsZero() && now.Sub(devLastSent) < devMinInterval {
					continue
				}
			}
			prevHashes[t.DeviceID] = tr.lastHashByDevice[t.DeviceID]
			candidates = append(candidates, candidateTarget{target: t, critical: devCritical})
		}
	}
	runStartedAt := tr.firstSeenAt
	d.mu.Unlock()

	if suppressedByDesktopRoutine {
		d.logDesktopMuteRoutine(cascadeID, desktopRoutineIdle, desktopRoutineThreshold, now)
	}

	if len(candidates) == 0 {
		return
	}

	// Prepare per-device localized & translated ContentState outside d.mu, caching preprocessing by native locale.
	type preparedTarget struct {
		target   APNsLiveActivityTarget
		state    LiveActivityContentState
		hash     string
		critical bool
	}
	preprocCache := make(map[string]*proxy.TrajectoryDetails)
	prepared := make([]preparedTarget, 0, len(candidates))
	for _, cand := range candidates {
		target := cand.target
		eff := details
		if !redact && preproc != nil {
			devLocale := strings.TrimSpace(target.RawLocale)
			if devLocale == "" {
				devLocale = strings.TrimSpace(target.Lang)
			}
			cached, ok := preprocCache[devLocale]
			if !ok {
				work := *details
				preproc(ctx, &work, devLocale)
				cached = &work
				preprocCache[devLocale] = cached
			}
			eff = cached
		}

		uiLang := i18n.ResolveLang(target.Lang)
		var targetState LiveActivityContentState
		if redact {
			targetState = BuildRedactedContentStateForLang(eff, now, uiLang)
		} else {
			targetState = BuildContentStateForLang(eff, now, uiLang)
		}
		if !runStartedAt.IsZero() {
			targetState.StartedAt = float64(runStartedAt.Unix())
		}
		targetHash := hashContentState(targetState)
		if !target.IsStart && targetHash == prevHashes[target.DeviceID] {
			continue
		}
		prepared = append(prepared, preparedTarget{
			target:   target,
			state:    targetState,
			hash:     targetHash,
			critical: cand.critical,
		})
	}

	if len(prepared) == 0 {
		return
	}

	// Record in-flight attempt timestamps/hashes before send; commit per-device status/pending
	// state ONLY after SendLiveActivity succeeds so failed or backed-off devices never lose
	// critical-transition priority on retry.
	d.mu.Lock()
	if curTr := d.tracks[cascadeID]; curTr != nil {
		if curTr.lastHashByDevice == nil {
			curTr.lastHashByDevice = make(map[string]string)
		}
		if curTr.lastSentAtByDevice == nil {
			curTr.lastSentAtByDevice = make(map[string]time.Time)
		}
		for _, item := range prepared {
			if item.target.IsStart {
				curTr.startedAt[item.target.DeviceID] = now
			}
			curTr.lastHashByDevice[item.target.DeviceID] = item.hash
			curTr.lastSentAtByDevice[item.target.DeviceID] = now
			delete(curTr.deferredSyncByDevice, item.target.DeviceID)
		}
	}
	gwID := d.gatewayID
	gwName := d.gatewayName
	remoteHostFn := d.remoteHostResolver
	d.mu.Unlock()
	rcHost := ""
	if remoteHostFn != nil && cascadeID != "" {
		rcHost = strings.TrimSpace(remoteHostFn(cascadeID))
	}

	collapseID := liveActivityCollapseID(cascadeID)
	sendPrepared := func(item preparedTarget) {
		target := item.target
		targetState := item.state
		priority := 5
		if item.critical {
			priority = 10
		}
		req := APNsLiveActivityRequest{
			Event:        "update",
			Priority:     priority,
			Timestamp:    now.Unix(),
			StaleDate:    now.Add(liveActivityStaleTTL).Unix(),
			CollapseID:   collapseID,
			ContentState: targetState,
		}
		if target.IsStart {
			// Persist Push-to-Start guard before network send so a concurrent gateway restart never re-starts this run.
			d.client.Store().MarkLiveActivityStarted(target.DeviceID, cascadeID, now)
			req.Event = "start"
			req.Priority = 10
			req.CollapseID = ""
			req.AttributesType = "AgentActivityAttributes"
			gwLabel := ""
			if !redact {
				if rcHost != "" {
					gwLabel = truncateString(SanitizePushText(rcHost), 24)
				} else if target.ShowGatewayLabel {
					gwLabel = strings.TrimSpace(target.GatewayLabel)
					if gwLabel == "" {
						gwLabel = gwName
					}
					gwLabel = truncateString(SanitizePushText(gwLabel), 24)
				}
			}
			req.Attributes = &LiveActivityAttributes{
				ConversationTitle: targetState.ConversationTitle,
				CascadeID:         cascadeID,
				GatewayID:         gwID,
				GatewayLabel:      gwLabel,
			}
			// Apple liveactivitiesd strictly requires an aps.alert dictionary on event="start" (Push-to-Start);
			// omit Sound so starting a Live Activity stays silent and only completion/action alerts chime.
			req.Alert = &APNsLiveActivityAlert{
				Title: targetState.ConversationTitle,
				Body:  targetState.LatestAction,
			}
			req.InputPushToken = true
		}

		if err := d.client.SendLiveActivity(ctx, target, req); err != nil {
			if target.IsStart {
				d.client.Store().ClearLiveActivityStarted(target.DeviceID, cascadeID)
			}
			isUnregistered := errors.Is(err, errAPNsTokenUnregistered)
			d.mu.Lock()
			if curTr := d.tracks[cascadeID]; curTr != nil {
				if target.IsStart {
					delete(curTr.startedAt, target.DeviceID)
					delete(curTr.startedSteps, target.DeviceID)
					delete(curTr.startedPendingKey, target.DeviceID)
				}
				delete(curTr.lastHashByDevice, target.DeviceID)
				delete(curTr.lastSentAtByDevice, target.DeviceID)
				if isUnregistered {
					delete(curTr.hasSentOnceByDevice, target.DeviceID)
					delete(curTr.lastStatusByDevice, target.DeviceID)
					delete(curTr.lastPendingByDevice, target.DeviceID)
					delete(curTr.failCount, target.DeviceID)
					delete(curTr.retryAfter, target.DeviceID)
				} else {
					fc := curTr.failCount[target.DeviceID] + 1
					curTr.failCount[target.DeviceID] = fc
					shift := fc - 1
					if shift > 4 {
						shift = 4
					}
					baseBackoff := liveActivityFailBaseBackoff
					maxBackoff := liveActivityFailMaxBackoff
					var rej *apnsRejectedError
					if errors.As(err, &rej) && rej.IsNonRateLimitClientError() {
						baseBackoff = liveActivityClientErrBaseBackoff
						maxBackoff = liveActivityClientErrMaxBackoff
					}
					backoff := baseBackoff * time.Duration(1<<shift)
					if backoff > maxBackoff {
						backoff = maxBackoff
					}
					curTr.retryAfter[target.DeviceID] = now.Add(backoff)
				}
			}
			d.mu.Unlock()
			if !isUnregistered {
				slog.Warn("[APNs] Live Activity push failed",
					"event", req.Event,
					"device_id", target.DeviceID,
					"cascade_id", shortID(cascadeID),
					"err", err,
				)
			}
		} else {
			d.mu.Lock()
			if curTr := d.tracks[cascadeID]; curTr != nil {
				if target.IsStart {
					if curTr.startedSteps == nil {
						curTr.startedSteps = make(map[string]int)
					}
					if curTr.startedPendingKey == nil {
						curTr.startedPendingKey = make(map[string]string)
					}
					curTr.startedSteps[target.DeviceID] = details.TotalSteps
					curTr.startedPendingKey[target.DeviceID] = curPendingKey
				}
				if curTr.hasSentOnceByDevice == nil {
					curTr.hasSentOnceByDevice = make(map[string]bool)
				}
				if curTr.lastStatusByDevice == nil {
					curTr.lastStatusByDevice = make(map[string]string)
				}
				if curTr.lastPendingByDevice == nil {
					curTr.lastPendingByDevice = make(map[string]bool)
				}
				// Returning from WAITING_APPROVAL -> RUNNING means the user just interacted;
				// reset the stepped backoff anchor so updates stay responsive for the next 2 minutes.
				if curTr.lastPendingByDevice[target.DeviceID] && !baseState.HasPendingAction {
					curTr.routineAnchorAt = now
				}
				curTr.hasSentOnce = true
				curTr.hasSentOnceByDevice[target.DeviceID] = true
				curTr.lastStatusByDevice[target.DeviceID] = baseState.Status
				curTr.lastPendingByDevice[target.DeviceID] = baseState.HasPendingAction
				curTr.lastStatus = baseState.Status
				curTr.lastPending = baseState.HasPendingAction
				curTr.lastSentAt = now
				if planTotal > 0 {
					curTr.lastPlanDone = planDone
					curTr.lastPlanTotal = planTotal
				}
				delete(curTr.failCount, target.DeviceID)
				delete(curTr.retryAfter, target.DeviceID)
			}
			d.mu.Unlock()
		}
	}

	if len(prepared) == 1 {
		sendPrepared(prepared[0])
		return
	}
	sem := make(chan struct{}, maxLiveActivitySendConcurrency)
	var wg sync.WaitGroup
	for _, item := range prepared {
		wg.Add(1)
		go func(it preparedTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				d.mu.Lock()
				if curTr := d.tracks[cascadeID]; curTr != nil {
					if it.target.IsStart && curTr.startedAt[it.target.DeviceID].Equal(now) {
						delete(curTr.startedAt, it.target.DeviceID)
					}
					if curTr.lastSentAtByDevice[it.target.DeviceID].Equal(now) {
						delete(curTr.lastHashByDevice, it.target.DeviceID)
						delete(curTr.lastSentAtByDevice, it.target.DeviceID)
					}
				}
				d.mu.Unlock()
				return
			}
			sendPrepared(it)
		}(item)
	}
	wg.Wait()
}

// EndSession transitions a finished Live Activity into its terminal state.
// For COMPLETED and FAILED sessions when completedRetention > 0 and at least one device
// holds an active update token, it keeps the Live Activity `.active` via a priority-10
// `event: "update"` so Dynamic Island (including narrow vertical pills) and Lock Screen
// display the checkmark/error state, then schedules an immediate `event: "end"` when the
// retention window expires (cancelled early by DismissRetainedSession on cross-device read,
// EndSessionImmediate, slot eviction, or a new turn in the same conversation).
// CANCELLED sessions (and sessions with retention disabled) end immediately.
func (d *LiveActivityDispatcher) EndSession(ctx context.Context, cascadeID, title, finalStatus string, stepCount int) {
	if d == nil || !d.enabled || d.client == nil || strings.TrimSpace(cascadeID) == "" {
		return
	}
	finalStatus = strings.ToUpper(strings.TrimSpace(finalStatus))
	if finalStatus == "" {
		finalStatus = "COMPLETED"
	}

	d.coalesceMu.Lock()
	delete(d.pendingLatest, cascadeID)
	d.coalesceMu.Unlock()

	defer d.lockCascade(cascadeID)()

	now := d.nowFunc()

	d.mu.Lock()
	d.cancelRetainedLocked(cascadeID)
	delete(d.tracks, cascadeID)
	delete(d.desktopMuteLoggedAt, cascadeID)
	delete(d.desktopMuteLoggedAt, "routine:"+cascadeID)
	d.endedAt[cascadeID] = now
	if d.endedMeta == nil {
		d.endedMeta = make(map[string]liveActivityEndedMeta)
	}
	d.endedMeta[cascadeID] = liveActivityEndedMeta{
		endedAt:     now,
		title:       title,
		finalStatus: finalStatus,
		stepCount:   stepCount,
	}
	if d.endSeq == nil {
		d.endSeq = make(map[string]uint64)
	}
	d.endSeq[cascadeID]++
	retention := d.completedRetention
	afterFn := d.afterFunc
	if afterFn == nil {
		afterFn = time.AfterFunc
	}
	d.mu.Unlock()

	// Clear persisted Push-to-Start run markers so a future working run in this conversation can Push-to-Start cleanly.
	store := d.client.Store()
	if store != nil {
		store.ClearLiveActivityStartedForCascade(cascadeID)
	}

	if retention > 0 && shouldRetainCompletedStatus(finalStatus) && store != nil {
		targets := store.ListLiveActivityTargetsAt(cascadeID, false, now)
		if len(targets) > 0 {
			// Register preliminary retention state BEFORE sending Stage-1 network pushes so a
			// concurrent cross-device read-sync (DismissRetainedSession) arriving mid-RTT sees
			// the entry on its fast path and waits cleanly on lockCascade(cascadeID).
			d.mu.Lock()
			if d.retainedEnds == nil {
				d.retainedEnds = make(map[string]*liveActivityRetainedEnd)
			}
			if d.members == nil {
				d.members = make(map[string]*liveActivityMember)
			}
			d.members[cascadeID] = &liveActivityMember{
				pending:           false,
				retainedCompleted: true,
				lastSeen:          now,
				title:             title,
				steps:             stepCount,
			}
			d.retainedSeq++
			tok := d.retainedSeq
			ret := &liveActivityRetainedEnd{
				token:       tok,
				cascadeID:   cascadeID,
				title:       title,
				finalStatus: finalStatus,
				stepCount:   stepCount,
				completedAt: now,
				expiresAt:   now.Add(retention),
			}
			d.retainedEnds[cascadeID] = ret
			d.mu.Unlock()

			staleAt := now.Add(retention + liveActivityRetentionStaleGrace)
			d.sendRetainedUpdateToTargets(ctx, targets, cascadeID, title, finalStatus, stepCount, now, staleAt)

			// Only arm the retention timer if at least one active update token survived Stage 1
			// (410 / deterministic 4xx tokens have already been evicted above).
			if remaining := store.ListLiveActivityTargetsAt(cascadeID, false, now); len(remaining) > 0 {
				d.mu.Lock()
				if cur, ok := d.retainedEnds[cascadeID]; ok && cur.token == tok {
					cur.timer = afterFn(retention, func() {
						d.finalizeRetainedEnd(cascadeID, tok)
					})
				}
				d.mu.Unlock()
				return
			}

			d.mu.Lock()
			if cur, ok := d.retainedEnds[cascadeID]; ok && cur.token == tok {
				delete(d.retainedEnds, cascadeID)
			}
			d.mu.Unlock()
		}
	}

	d.mu.Lock()
	delete(d.members, cascadeID)
	d.mu.Unlock()

	if finalStatus == "CANCELLED" {
		d.sendEndWithDismissDelay(ctx, cascadeID, title, finalStatus, stepCount, now, 0, false)
		return
	}
	summary := ""
	d.sendEnd(ctx, cascadeID, title, finalStatus, stepCount, summary, now, false)
}

// finalizeRetainedEnd fires when a completed/failed retention window expires and sends
// an immediate APNs "end" event (dismissal_date = now) unless already superseded or read-dismissed.
func (d *LiveActivityDispatcher) finalizeRetainedEnd(cascadeID string, token uint64) {
	if d == nil || !d.enabled || d.client == nil {
		return
	}
	d.mu.Lock()
	initialCur, initialOK := d.retainedEnds[cascadeID]
	if !initialOK || initialCur == nil || initialCur.token != token {
		d.mu.Unlock()
		return
	}
	d.retainedWG.Add(1)
	d.mu.Unlock()
	defer d.retainedWG.Done()

	defer d.lockCascade(cascadeID)()

	d.mu.Lock()
	cur, ok := d.retainedEnds[cascadeID]
	if !ok || cur == nil || cur.token != token {
		d.mu.Unlock()
		return
	}
	delete(d.retainedEnds, cascadeID)
	if m, exists := d.members[cascadeID]; exists && m.retainedCompleted {
		delete(d.members, cascadeID)
	}
	now := d.nowFunc()
	d.endedAt[cascadeID] = now
	if d.endSeq == nil {
		d.endSeq = make(map[string]uint64)
	}
	d.endSeq[cascadeID]++
	title := cur.title
	finalStatus := cur.finalStatus
	stepCount := cur.stepCount
	d.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	d.sendEndWithDismissDelay(ctx, cascadeID, title, finalStatus, stepCount, now, 0, false)
}

// DismissRetainedSession immediately terminates a retained COMPLETED/FAILED Live Activity
// when the conversation is opened/read on another device. It is strictly a no-op if
// cascadeID is not currently retained (e.g. still RUNNING or already ended) or if readAt
// predates completion (preventing stale disk metadata from prematurely dismissing cards).
func (d *LiveActivityDispatcher) DismissRetainedSession(ctx context.Context, cascadeID string, readAt time.Time) bool {
	cascadeID = strings.TrimSpace(cascadeID)
	if d == nil || !d.enabled || d.client == nil || cascadeID == "" {
		return false
	}

	// Fast unlocked check before acquiring stripe lock so routine read calls on non-retained chats are near-zero cost.
	d.mu.Lock()
	ret, ok := d.retainedEnds[cascadeID]
	if !ok || ret == nil {
		d.mu.Unlock()
		return false
	}
	if !readAt.IsZero() && readAt.Before(ret.completedAt.Add(-liveActivityReadSyncClockSkewTolerance)) {
		d.mu.Unlock()
		return false
	}
	d.mu.Unlock()

	defer d.lockCascade(cascadeID)()

	d.mu.Lock()
	cur, ok := d.retainedEnds[cascadeID]
	if !ok || cur == nil {
		d.mu.Unlock()
		return false
	}
	if !readAt.IsZero() && readAt.Before(cur.completedAt.Add(-liveActivityReadSyncClockSkewTolerance)) {
		d.mu.Unlock()
		return false
	}
	if cur.timer != nil {
		cur.timer.Stop()
	}
	delete(d.retainedEnds, cascadeID)
	if m, exists := d.members[cascadeID]; exists && m.retainedCompleted {
		delete(d.members, cascadeID)
	}
	now := d.nowFunc()
	d.endedAt[cascadeID] = now
	if d.endSeq == nil {
		d.endSeq = make(map[string]uint64)
	}
	d.endSeq[cascadeID]++
	title := cur.title
	finalStatus := cur.finalStatus
	stepCount := cur.stepCount
	d.mu.Unlock()

	slog.Info("[APNs] Dismissing retained Live Activity on cross-device read sync",
		"cascade_id", shortID(cascadeID),
		"status", finalStatus,
	)
	d.sendEndWithDismissDelay(ctx, cascadeID, title, finalStatus, stepCount, now, 0, false)
	return true
}

func (d *LiveActivityDispatcher) sendRetainedUpdateToTargets(
	ctx context.Context,
	targets []APNsLiveActivityTarget,
	cascadeID, title, finalStatus string,
	stepCount int,
	now time.Time,
	staleAt time.Time,
) {
	if d == nil || d.client == nil || d.client.Store() == nil || len(targets) == 0 {
		return
	}
	title = SanitizePushText(title)
	if isLiveActivityUntitledTitle(title) {
		title = "Multigravity Agent"
	}
	if stepCount < 1 {
		stepCount = 1
	}

	redact := d.Redact()
	truncatedTitle := truncateString(title, 40)
	collapseID := liveActivityCollapseID(cascadeID)

	sendOne := func(target APNsLiveActivityTarget) {
		convTitle := truncatedTitle
		if redact {
			convTitle = msgRedactedSessionTitleFor(target.Lang)
		}
		finalState := LiveActivityContentState{
			ConversationTitle: convTitle,
			Status:            finalStatus,
			StepCount:         stepCount,
			LatestAction:      liveActivityEndSummary(target.Lang, finalStatus, false),
			RunningTaskCount:  0,
			RunningTasks:      []LiveActivityTaskSnapshot{},
			HasPendingAction:  false,
			LastUpdated:       float64(now.Unix()),
		}
		req := APNsLiveActivityRequest{
			Event:        "update",
			Priority:     10,
			Timestamp:    now.Unix(),
			StaleDate:    staleAt.Unix(),
			CollapseID:   collapseID,
			ContentState: finalState,
		}
		if err := d.client.SendLiveActivity(ctx, target, req); err != nil {
			if errors.Is(err, errAPNsTokenUnregistered) {
				return
			}
			var rej *apnsRejectedError
			if errors.As(err, &rej) && rej.IsNonRateLimitClientError() {
				slog.Warn("[APNs] Live Activity retained completion update permanently rejected; clearing stale token",
					"device_id", target.DeviceID,
					"cascade_id", shortID(cascadeID),
					"err", err,
				)
				d.client.Store().RemoveLiveActivityTokenIfMatch(target.DeviceID, cascadeID, target.Token)
				return
			}
			slog.Warn("[APNs] Live Activity retained completion update failed; keeping token for scheduled end",
				"device_id", target.DeviceID,
				"cascade_id", shortID(cascadeID),
				"err", err,
			)
		}
	}

	if len(targets) == 1 {
		sendOne(targets[0])
		return
	}
	sem := make(chan struct{}, maxLiveActivitySendConcurrency)
	var wg sync.WaitGroup
	for _, target := range targets {
		wg.Add(1)
		go func(t APNsLiveActivityTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			sendOne(t)
		}(target)
	}
	wg.Wait()
}

// EndSessionImmediate ends an active Live Activity immediately (dismissal_date = now)
// without showing the cap-eviction message. Used when a conversation is archived or
// its plan-proceed reminder is explicitly dismissed by the user.
func (d *LiveActivityDispatcher) EndSessionImmediate(ctx context.Context, cascadeID, title, finalStatus string, stepCount int) {
	if d == nil || !d.enabled || d.client == nil || strings.TrimSpace(cascadeID) == "" {
		return
	}

	d.coalesceMu.Lock()
	delete(d.pendingLatest, cascadeID)
	d.coalesceMu.Unlock()

	defer d.lockCascade(cascadeID)()

	now := d.nowFunc()

	d.mu.Lock()
	d.cancelRetainedLocked(cascadeID)
	delete(d.tracks, cascadeID)
	delete(d.members, cascadeID)
	delete(d.desktopMuteLoggedAt, cascadeID)
	delete(d.desktopMuteLoggedAt, "routine:"+cascadeID)
	d.endedAt[cascadeID] = now
	if d.endedMeta == nil {
		d.endedMeta = make(map[string]liveActivityEndedMeta)
	}
	d.endedMeta[cascadeID] = liveActivityEndedMeta{
		endedAt:     now,
		title:       title,
		finalStatus: finalStatus,
		stepCount:   stepCount,
	}
	if d.endSeq == nil {
		d.endSeq = make(map[string]uint64)
	}
	d.endSeq[cascadeID]++
	d.mu.Unlock()

	if store := d.client.Store(); store != nil {
		store.ClearLiveActivityStartedForCascade(cascadeID)
	}
	d.sendEndWithDismissDelay(ctx, cascadeID, title, finalStatus, stepCount, now, 0, false)
}

func liveActivityEndSummary(lang, finalStatus string, quiet bool) string {
	resolved := i18n.ResolveLang(lang)
	if quiet {
		return i18n.CatFor(resolved, "notifier.live_activity.yielded_to_a_session_needing_attenti")
	}
	switch finalStatus {
	case "FAILED":
		return i18n.CatFor(resolved, "notifier.live_activity.execution_error")
	case "CANCELLED":
		return i18n.CatFor(resolved, "notifier.live_activity.task_stopped")
	default:
		return i18n.CatFor(resolved, "notifier.live_activity.task_completed")
	}
}

// sendEnd pushes an "end" event to every device holding an update token for cascadeID.
// quiet=true dismisses immediately (used when a card is evicted by the cap).
func (d *LiveActivityDispatcher) sendEnd(ctx context.Context, cascadeID, title, finalStatus string, stepCount int, _ string, now time.Time, quiet bool) {
	dismissDelay := time.Duration(liveActivityEndDismissDelaySec) * time.Second
	if quiet {
		dismissDelay = 0
	}
	d.sendEndWithDismissDelay(ctx, cascadeID, title, finalStatus, stepCount, now, dismissDelay, quiet)
}

func (d *LiveActivityDispatcher) sendEndWithDismissDelay(ctx context.Context, cascadeID, title, finalStatus string, stepCount int, now time.Time, dismissDelay time.Duration, quiet bool) {
	if d == nil || d.client == nil || d.client.Store() == nil {
		return
	}
	targets := d.client.Store().ListLiveActivityTargetsAt(cascadeID, false, now)
	if len(targets) == 0 {
		return
	}

	title = SanitizePushText(title)
	if isLiveActivityUntitledTitle(title) {
		title = "Multigravity Agent"
	}
	if stepCount < 1 {
		stepCount = 1
	}

	redact := d.Redact()
	truncatedTitle := truncateString(title, 40)
	collapseID := liveActivityCollapseID(cascadeID)
	sendOneEnd := func(target APNsLiveActivityTarget) {
		convTitle := truncatedTitle
		if redact {
			convTitle = msgRedactedSessionTitleFor(target.Lang)
		}
		finalState := LiveActivityContentState{
			ConversationTitle: convTitle,
			Status:            finalStatus,
			StepCount:         stepCount,
			LatestAction:      liveActivityEndSummary(target.Lang, finalStatus, quiet),
			RunningTaskCount:  0,
			RunningTasks:      []LiveActivityTaskSnapshot{},
			HasPendingAction:  false,
			LastUpdated:       float64(now.Unix()),
		}
		endKey := target.DeviceID + "\x00" + cascadeID
		d.mu.Lock()
		if until, ok := d.endRetryAfter[endKey]; ok && now.Before(until) {
			d.mu.Unlock()
			return
		}
		d.mu.Unlock()

		req := APNsLiveActivityRequest{
			Event:         "end",
			Priority:      10,
			Timestamp:     now.Unix(),
			DismissalDate: now.Add(dismissDelay).Unix(),
			CollapseID:    collapseID,
			ContentState:  finalState,
		}
		if err := d.client.SendLiveActivity(ctx, target, req); err != nil {
			if errors.Is(err, errAPNsTokenUnregistered) {
				d.mu.Lock()
				delete(d.endRetryAfter, endKey)
				delete(d.endFailCount, endKey)
				d.mu.Unlock()
				return
			}
			var rej *apnsRejectedError
			if errors.As(err, &rej) && rej.IsNonRateLimitClientError() {
				// Deterministic 4xx (e.g. invalid push_token / collapse_id / payload) will never
				// succeed on retry; evict the stale activity token immediately so watcher ticks
				// cannot loop every 5 seconds forever.
				slog.Warn("[APNs] Live Activity end push permanently rejected; clearing stale token",
					"device_id", target.DeviceID,
					"cascade_id", shortID(cascadeID),
					"err", err,
				)
				d.client.Store().RemoveLiveActivityTokenIfMatch(target.DeviceID, cascadeID, target.Token)
				d.mu.Lock()
				delete(d.endRetryAfter, endKey)
				delete(d.endFailCount, endKey)
				d.mu.Unlock()
				return
			}
			d.mu.Lock()
			if d.endFailCount == nil {
				d.endFailCount = make(map[string]int)
			}
			if d.endRetryAfter == nil {
				d.endRetryAfter = make(map[string]time.Time)
			}
			fc := d.endFailCount[endKey] + 1
			if fc >= liveActivityEndMaxTransientRetries {
				delete(d.endFailCount, endKey)
				delete(d.endRetryAfter, endKey)
				d.mu.Unlock()
				slog.Warn("[APNs] Live Activity end push exhausted retries; clearing stale token",
					"device_id", target.DeviceID,
					"cascade_id", shortID(cascadeID),
					"attempts", fc,
					"err", err,
				)
				d.client.Store().RemoveLiveActivityTokenIfMatch(target.DeviceID, cascadeID, target.Token)
				return
			}
			d.endFailCount[endKey] = fc
			backoff := liveActivityFailBaseBackoff * time.Duration(1<<(fc-1))
			if backoff > liveActivityFailMaxBackoff {
				backoff = liveActivityFailMaxBackoff
			}
			d.endRetryAfter[endKey] = now.Add(backoff)
			d.mu.Unlock()
			slog.Warn("[APNs] Live Activity end push failed; backing off retry",
				"device_id", target.DeviceID,
				"cascade_id", shortID(cascadeID),
				"attempt", fc,
				"retry_after", backoff.String(),
				"err", err,
			)
		} else {
			d.client.Store().RemoveLiveActivityTokenIfMatch(target.DeviceID, cascadeID, target.Token)
			d.mu.Lock()
			delete(d.endRetryAfter, endKey)
			delete(d.endFailCount, endKey)
			d.mu.Unlock()
		}
	}

	if len(targets) == 1 {
		sendOneEnd(targets[0])
		return
	}
	sem := make(chan struct{}, maxLiveActivitySendConcurrency)
	var wg sync.WaitGroup
	for _, target := range targets {
		wg.Add(1)
		go func(t APNsLiveActivityTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			sendOneEnd(t)
		}(target)
	}
	wg.Wait()
}

// ScheduleReconcileLateUpdateToken coalesces asynchronous late-token reconciliation per (deviceID, cascadeID)
// under a bounded concurrency cap so repeated POST /api/v1/device/push-token bursts cannot fan out unbounded goroutines.
func (d *LiveActivityDispatcher) ScheduleReconcileLateUpdateToken(
	baseCtx context.Context,
	deviceID, cascadeID, token string,
	fetchDetails func(context.Context, string) (*proxy.TrajectoryDetails, error),
	hasPendingImmediate func(string) bool,
) {
	deviceID = strings.TrimSpace(deviceID)
	cascadeID = strings.TrimSpace(cascadeID)
	token = strings.TrimSpace(token)
	if !d.IsActive() || deviceID == "" || cascadeID == "" || token == "" {
		return
	}
	if baseCtx == nil {
		baseCtx = context.Background()
	}

	key := deviceID + "\x00" + cascadeID
	reconcileCtx, cancel := context.WithTimeout(baseCtx, 15*time.Second)

	d.reconcileMu.Lock()
	if d.reconcileCancel == nil {
		d.reconcileCancel = make(map[string]context.CancelFunc)
	}
	if d.reconcileGen == nil {
		d.reconcileGen = make(map[string]uint64)
	}
	if d.reconcileSem == nil {
		d.reconcileSem = make(chan struct{}, maxLiveActivityReconcileConcurrency)
	}
	if prevCancel := d.reconcileCancel[key]; prevCancel != nil {
		prevCancel()
	}
	d.reconcileSeq++
	gen := d.reconcileSeq
	d.reconcileGen[key] = gen
	d.reconcileCancel[key] = cancel
	sem := d.reconcileSem
	d.reconcileMu.Unlock()

	go func() {
		defer func() {
			cancel()
			d.reconcileMu.Lock()
			if d.reconcileGen[key] == gen {
				delete(d.reconcileCancel, key)
				delete(d.reconcileGen, key)
			}
			d.reconcileMu.Unlock()
		}()

		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		case <-reconcileCtx.Done():
			return
		}

		var wrappedFetch func(string) (*proxy.TrajectoryDetails, error)
		if fetchDetails != nil {
			wrappedFetch = func(id string) (*proxy.TrajectoryDetails, error) {
				return fetchDetails(reconcileCtx, id)
			}
		}
		d.ReconcileLateUpdateToken(reconcileCtx, deviceID, cascadeID, token, wrappedFetch, hasPendingImmediate)
	}()
}

// ReconcileLateUpdateToken checks whether a newly registered live_activity_update token
// belongs to a cascade that already finished (e.g. a delayed Push-to-Start token uploaded
// after EndSession already skipped it). When confirmed terminal/idle for a non-foreground
// device, it immediately sends an APNs "end" push to that single target and removes the stale token.
func (d *LiveActivityDispatcher) ReconcileLateUpdateToken(
	ctx context.Context,
	deviceID, cascadeID, token string,
	fetchDetails func(string) (*proxy.TrajectoryDetails, error),
	hasPendingImmediate func(string) bool,
) {
	deviceID = strings.TrimSpace(deviceID)
	cascadeID = strings.TrimSpace(cascadeID)
	token = strings.TrimSpace(token)
	if !d.IsActive() || deviceID == "" || cascadeID == "" || token == "" {
		return
	}

	d.mu.Lock()
	delay := d.reconcileLateTokenDelay
	d.mu.Unlock()
	if delay > 0 {
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	} else if ctx.Err() != nil {
		return
	}

	// Fast pre-check before touching upstream RPC or acquiring the cascade stripe lock:
	// skip rotated/removed tokens, actively tracked cascades, foreground devices (which
	// already reconcile Live Activities locally via syncWithConversations), and queued Turn-2 sends.
	target, ok := d.client.Store().GetLiveActivityToken(deviceID, cascadeID)
	if !ok || target.Token != token {
		return
	}

	d.mu.Lock()
	if _, active := d.tracks[cascadeID]; active {
		d.mu.Unlock()
		return
	}
	_, hasRetainedPre := d.retainedEnds[cascadeID]
	activeDevCheck := d.activeDeviceCheck
	d.mu.Unlock()

	if activeDevCheck != nil && activeDevCheck(deviceID) {
		return
	}
	if hasPendingImmediate != nil && hasPendingImmediate(cascadeID) {
		return
	}

	// Fetch upstream trajectory details outside cascadeStripes so a slow upstream RPC
	// never blocks SyncFromDetails / EndSession for other cascades sharing this stripe.
	var (
		details  *proxy.TrajectoryDetails
		fetchErr error
	)
	if !hasRetainedPre && fetchDetails != nil {
		details, fetchErr = fetchDetails(cascadeID)
	}
	if ctx.Err() != nil {
		return
	}

	defer d.lockCascade(cascadeID)()

	curTarget, curOK := d.client.Store().GetLiveActivityToken(deviceID, cascadeID)
	if !curOK || curTarget.Token != token {
		return
	}

	d.mu.Lock()
	if _, active := d.tracks[cascadeID]; active {
		d.mu.Unlock()
		return
	}
	ret, hasRetained := d.retainedEnds[cascadeID]
	meta, hasEndedMeta := d.endedMeta[cascadeID]
	activeDevCheck = d.activeDeviceCheck
	now := d.nowFunc()
	d.mu.Unlock()

	if activeDevCheck != nil && activeDevCheck(deviceID) {
		return
	}
	if hasPendingImmediate != nil && hasPendingImmediate(cascadeID) {
		return
	}

	// If this cascade is actively inside its completed/failed retention window, join the
	// remaining window by pushing Stage-1 COMPLETED/FAILED update to this late-reporting device
	// instead of ending it prematurely; the shared retention timer or read-sync will end it.
	if hasRetained && ret != nil && now.Before(ret.expiresAt) {
		staleAt := ret.expiresAt.Add(liveActivityRetentionStaleGrace)
		d.sendRetainedUpdateToTargets(ctx, []APNsLiveActivityTarget{curTarget}, cascadeID, ret.title, ret.finalStatus, ret.stepCount, now, staleAt)
		return
	}

	var (
		shouldEnd   bool
		title       string
		finalStatus string
		stepCount   int
	)

	if fetchErr == nil && details != nil {
		st := BuildContentState(details, now)
		inProg, _ := IsCascadeInProgressWithSignals(details, CascadeProgressSignals{
			HasRunningSubagents: details.HasRunningSubagents,
		})
		if !isTerminalLiveActivityStatus(st.Status) || inProg {
			return
		}
		shouldEnd = true
		title = details.Title
		finalStatus = st.Status
		stepCount = details.TotalSteps
	} else {
		if hasEndedMeta &&
			!meta.endedAt.IsZero() &&
			now.Sub(meta.endedAt) >= 0 &&
			now.Sub(meta.endedAt) < liveActivityLateEndHubFallbackTTL {
			shouldEnd = true
			title = meta.title
			finalStatus = meta.finalStatus
			stepCount = meta.stepCount
		} else {
			return
		}
	}

	if !shouldEnd {
		return
	}

	slog.Info("[APNs] Reconciling late Live Activity update token for completed cascade",
		"device_id", deviceID,
		"cascade_id", shortID(cascadeID),
		"status", finalStatus,
	)
	d.sendEndToSingleTarget(ctx, curTarget, cascadeID, title, finalStatus, stepCount, now, 0, false)
}

func (d *LiveActivityDispatcher) sendEndToSingleTarget(
	ctx context.Context,
	target APNsLiveActivityTarget,
	cascadeID, title, finalStatus string,
	stepCount int,
	now time.Time,
	dismissDelay time.Duration,
	quiet bool,
) {
	title = SanitizePushText(title)
	if isLiveActivityUntitledTitle(title) {
		title = "Multigravity Agent"
	}
	if stepCount < 1 {
		stepCount = 1
	}
	if strings.TrimSpace(finalStatus) == "" {
		finalStatus = "COMPLETED"
	}

	convTitle := truncateString(title, 40)
	if d.Redact() {
		convTitle = msgRedactedSessionTitleFor(target.Lang)
	}
	finalState := LiveActivityContentState{
		ConversationTitle: convTitle,
		Status:            finalStatus,
		StepCount:         stepCount,
		LatestAction:      liveActivityEndSummary(target.Lang, finalStatus, quiet),
		RunningTaskCount:  0,
		RunningTasks:      []LiveActivityTaskSnapshot{},
		HasPendingAction:  false,
		LastUpdated:       float64(now.Unix()),
	}
	req := APNsLiveActivityRequest{
		Event:         "end",
		Priority:      10,
		Timestamp:     now.Unix(),
		DismissalDate: now.Add(dismissDelay).Unix(),
		CollapseID:    liveActivityCollapseID(cascadeID),
		ContentState:  finalState,
	}
	if err := d.client.SendLiveActivity(ctx, target, req); err != nil {
		if errors.Is(err, errAPNsTokenUnregistered) {
			d.client.Store().RemoveLiveActivityTokenIfMatch(target.DeviceID, cascadeID, target.Token)
			return
		}
		var rej *apnsRejectedError
		if errors.As(err, &rej) && rej.IsNonRateLimitClientError() {
			slog.Warn("[APNs] Late Live Activity end push permanently rejected; clearing stale token",
				"device_id", target.DeviceID,
				"cascade_id", shortID(cascadeID),
				"err", err,
			)
			d.client.Store().RemoveLiveActivityTokenIfMatch(target.DeviceID, cascadeID, target.Token)
			return
		}
		slog.Warn("[APNs] Late Live Activity end push failed; keeping token for later cleanup",
			"device_id", target.DeviceID,
			"cascade_id", shortID(cascadeID),
			"err", err,
		)
		return
	}
	d.client.Store().RemoveLiveActivityTokenIfMatch(target.DeviceID, cascadeID, target.Token)
}

// CleanupStaleTracks evicts old in-memory throttle records and prunes expired persisted activity tokens.
func (d *LiveActivityDispatcher) CleanupStaleTracks(maxAge time.Duration) {
	if d == nil {
		return
	}
	d.mu.Lock()
	now := d.nowFunc()
	for cid, tr := range d.tracks {
		ref := tr.lastSentAt
		if ref.IsZero() {
			ref = tr.firstSeenAt
		}
		if now.Sub(ref) > maxAge {
			delete(d.tracks, cid)
		}
	}
	for cid, ret := range d.retainedEnds {
		if ret == nil || now.Sub(ret.expiresAt) > maxAge {
			if ret != nil && ret.timer != nil {
				ret.timer.Stop()
			}
			delete(d.retainedEnds, cid)
			if m, exists := d.members[cid]; exists && m.retainedCompleted {
				delete(d.members, cid)
			}
		}
	}
	for cid, ended := range d.endedAt {
		if now.Sub(ended) > maxAge {
			delete(d.endedAt, cid)
			delete(d.endSeq, cid)
			delete(d.endedMeta, cid)
		}
	}
	for cid, meta := range d.endedMeta {
		if now.Sub(meta.endedAt) > maxAge {
			delete(d.endedMeta, cid)
		}
	}
	for cid, loggedAt := range d.desktopMuteLoggedAt {
		if now.Sub(loggedAt) > maxAge {
			delete(d.desktopMuteLoggedAt, cid)
		}
	}
	for k, until := range d.endRetryAfter {
		if now.Sub(until) > maxAge {
			delete(d.endRetryAfter, k)
			delete(d.endFailCount, k)
		}
	}
	client := d.client
	d.mu.Unlock()

	if client != nil && client.Store() != nil {
		client.Store().PruneExpiredActivityTokens()
	}
}

func sanitizeAPNsCollapseID(prefix, raw string) string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return ""
	}
	var b strings.Builder
	maxLen := len(prefix) + len(clean)
	if maxLen > 64 {
		maxLen = 64
	}
	b.Grow(maxLen)
	b.WriteString(prefix)
	for i := 0; i < len(clean) && b.Len() < 64; i++ {
		c := clean[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == ':' || c == '-' {
			b.WriteByte(c)
		}
	}
	if b.Len() <= len(prefix) {
		sum := sha256.Sum256([]byte(clean))
		out := prefix + hex.EncodeToString(sum[:16])
		if len(out) > 64 {
			return out[:64]
		}
		return out
	}
	return b.String()
}

func liveActivityCollapseID(cascadeID string) string {
	return sanitizeAPNsCollapseID("la-", cascadeID)
}

func hashContentState(s LiveActivityContentState) string {
	// Zero out volatile/run-start timestamps so identical content states hash identically
	s.LastUpdated = 0
	s.StartedAt = 0
	b, _ := json.Marshal(s)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}
