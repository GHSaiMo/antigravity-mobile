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
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

const (
	liveActivityMinRoutineInterval   = 60 * time.Second
	liveActivityFailBaseBackoff      = 15 * time.Second
	liveActivityFailMaxBackoff       = 5 * time.Minute
	liveActivityClientErrBaseBackoff = 2 * time.Minute
	liveActivityClientErrMaxBackoff  = 30 * time.Minute
	liveActivityStaleTTL             = 30 * time.Minute
	liveActivityEndDismissDelaySec   = 15
	maxLiveActivityCoalesceWorkers   = 4
	maxLiveActivitySendConcurrency   = 8
	// MaxLiveActivityCards caps concurrent Live Activity cards (WAITING_APPROVAL > most recently active).
	MaxLiveActivityCards  = 3
	liveActivityMemberTTL = 90 * time.Second
)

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

type liveActivityMember struct {
	pending  bool
	lastSeen time.Time
	title    string
	steps    int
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
	LastUpdated       float64                    `json:"lastUpdated"`
}

type liveActivityTrack struct {
	lastHashByDevice map[string]string // deviceID -> last pushed ContentState hash
	lastStatus       string
	lastPending      bool
	lastSentAt       time.Time
	startedAt        map[string]time.Time // deviceID -> last push-to-start time for this cascade
	retryAfter       map[string]time.Time // deviceID -> earliest retry timestamp after push failure
	failCount        map[string]int       // deviceID -> consecutive failure count
}

// LiveActivityDispatcher translates Antigravity trajectory states into throttled, budget-aware APNs Live Activity pushes.
type LiveActivityDispatcher struct {
	mu                  sync.Mutex
	client              *APNsRelayClient
	enabled             bool
	redact              bool
	gatewayID           string
	gatewayName         string
	nowFunc             func() time.Time
	tracks              map[string]*liveActivityTrack  // cascadeID -> tracking state
	endedAt             map[string]time.Time           // cascadeID -> recent EndSession timestamp
	cascadeStripes      [64]sync.Mutex                 // fixed striped locks for per-cascade send serialization
	members             map[string]*liveActivityMember // cascades admitted to hold a card (cap MaxLiveActivityCards)
	coalesceMu          sync.Mutex
	pendingLatest       map[string]*proxy.TrajectoryDetails
	detailsPreprocessor   func(ctx context.Context, details *proxy.TrajectoryDetails, fallbackLang string)
	activeStreamCheck     func(deviceID, cascadeID string) bool
	desktopMuteStartCheck func(cascadeID string, hasPendingAction bool) (bool, time.Duration, int)
	desktopMuteLoggedAt   map[string]time.Time
	coalesceInFlight      map[string]bool
	coalesceWorkers       int
}

// SetDesktopMuteStartChecker registers a callback reporting whether Push-to-Start Live Activities
// should be suppressed because the user is currently active at the desktop. Already-started Live
// Activities continue receiving update and end events so lock-screen cards never stall.
func (d *LiveActivityDispatcher) SetDesktopMuteStartChecker(fn func(cascadeID string, hasPendingAction bool) (bool, time.Duration, int)) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.desktopMuteStartCheck = fn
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

func (d *LiveActivityDispatcher) isDeviceStreamingCascade(deviceID, cascadeID string) bool {
	if d == nil || deviceID == "" || cascadeID == "" {
		return false
	}
	fn := d.activeStreamCheck
	if fn == nil {
		return false
	}
	return fn(deviceID, cascadeID)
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
func (d *LiveActivityDispatcher) admitLocked(cascadeID string, pending bool, title string, steps int, now time.Time) (bool, string, *liveActivityMember) {
	for cid, m := range d.members {
		if cid != cascadeID && now.Sub(m.lastSeen) > liveActivityMemberTTL {
			delete(d.members, cid)
		}
	}
	if m, ok := d.members[cascadeID]; ok {
		m.pending, m.lastSeen, m.title, m.steps = pending, now, title, steps
		return true, "", nil
	}
	nm := &liveActivityMember{pending: pending, lastSeen: now, title: title, steps: steps}
	if len(d.members) < MaxLiveActivityCards {
		d.members[cascadeID] = nm
		return true, "", nil
	}
	if !pending {
		return false, "", nil
	}
	victim := ""
	for cid, m := range d.members {
		if m.pending {
			continue
		}
		if victim == "" || m.lastSeen.Before(d.members[victim].lastSeen) {
			victim = cid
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
		client:           client,
		enabled:          enabled,
		nowFunc:          time.Now,
		tracks:           make(map[string]*liveActivityTrack),
		endedAt:          make(map[string]time.Time),
		members:          make(map[string]*liveActivityMember),
		pendingLatest:    make(map[string]*proxy.TrajectoryDetails),
		coalesceInFlight: make(map[string]bool),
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
		d.pendingLatest = make(map[string]*proxy.TrajectoryDetails)
	}
	if d.coalesceInFlight == nil {
		d.coalesceInFlight = make(map[string]bool)
	}
	d.pendingLatest[snap.CascadeID] = &snap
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
		var pickedSnap *proxy.TrajectoryDetails
		for cid, s := range d.pendingLatest {
			if !d.coalesceInFlight[cid] {
				pickedID = cid
				pickedSnap = s
				delete(d.pendingLatest, cid)
				d.coalesceInFlight[cid] = true
				break
			}
		}
		if pickedSnap == nil {
			d.coalesceWorkers--
			d.coalesceMu.Unlock()
			return
		}
		d.coalesceMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		d.SyncFromDetails(ctx, pickedSnap)
		cancel()

		d.coalesceMu.Lock()
		delete(d.coalesceInFlight, pickedID)
		d.coalesceMu.Unlock()
	}
}

// HasStateForCascade reports whether any device holds a Live Activity update token or Push-to-Start marker for cascadeID.
func (d *LiveActivityDispatcher) HasStateForCascade(cascadeID string) bool {
	if !d.IsActive() || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	return d.client.Store().HasLiveActivityStateForCascade(cascadeID)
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
	} else if len(blockingTasks) > 0 && !isRunning {
		status = "TASK_RUNNING"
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
	} else if blockingCount > 0 && !isRunning {
		status = "TASK_RUNNING"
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
		return i18n.T14For(resolvedLang, "等待用户审批操作", "等待使用者審批操作", "Waiting for approval", "承認待ちです", "Onay bekleniyor", "Đang chờ phê duyệt", "승인 대기 중", "Aguardando aprovação", "Ожидание подтверждения", "Esperando aprobación", "Wartet auf Freigabe", "En attente d'approbation", "Menunggu persetujuan", "รอการอนุมัติ")
	}
	if hasActiveProceed(details) {
		return i18n.T14For(resolvedLang, "方案待确认，可点击 Proceed", "方案待確認，可點擊 Proceed", "Plan ready — tap Proceed", "計画を確認して Proceed", "Plan hazır — Proceed'e dokunun", "Kế hoạch sẵn sàng — nhấn Proceed", "계획 준비됨 — Proceed를 누르세요", "Plano pronto — toque em Proceed", "План готов — нажмите Proceed", "Plan listo — pulsa Proceed", "Plan bereit — auf Proceed tippen", "Plan prêt — appuyez sur Proceed", "Rencana siap — ketuk Proceed", "แผนพร้อมแล้ว — แตะ Proceed")
	}
	if details.ActivePlan != nil && details.ActivePlan.TotalCount > 0 {
		return fmt.Sprintf("%d/%d", details.ActivePlan.DoneCount, details.ActivePlan.TotalCount)
	}
	if blockingCount > 0 {
		return msgRedactedLiveActivityRunningTasksFor(resolvedLang, blockingCount)
	}
	if details.TotalSteps > 0 {
		return i18n.Sprintf14For(resolvedLang, "正在执行第 %d 步...", "正在執行第 %d 步...", "Running step %d...", "ステップ %d を実行中...", "Adım %d çalışıyor...", "Đang chạy bước %d...", "%d단계 실행 중...", "Executando passo %d...", "Выполняется шаг %d...", "Ejecutando paso %d...", "Schritt %d läuft...", "Étape %d en cours...", "Menjalankan langkah %d...", "กำลังรันขั้นตอนที่ %d...", details.TotalSteps)
	}
	return i18n.T14For(resolvedLang, "Agent 正在执行...", "Agent 正在執行...", "Agent is working...", "Agent が実行中...", "Agent çalışıyor...", "Agent đang xử lý...", "Agent 작업 중...", "O Agent está trabalhando...", "Агент работает...", "El agente está trabajando...", "Agent arbeitet...", "L'agent travaille...", "Agent sedang bekerja...", "Agent กำลังทำงาน...")
}

func buildLatestActionSummaryForLang(details *proxy.TrajectoryDetails, activeTaskTitle, lang string) string {
	resolvedLang := i18n.ResolveLang(lang)
	if hasActiveInteraction(details) {
		pi := details.PendingInteraction
		target := strings.TrimSpace(SanitizePushText(pi.Target))
		summary := target
		if summary == "" {
			summary = strings.TrimSpace(SanitizePushText(pi.Title))
		}
		if summary == "" {
			return i18n.T14For(resolvedLang, "等待用户审批操作", "等待使用者審批操作", "Waiting for approval", "承認待ちです", "Onay bekleniyor", "Đang chờ phê duyệt", "승인 대기 중", "Aguardando aprovação", "Ожидание подтверждения", "Esperando aprobación", "Wartet auf Freigabe", "En attente d'approbation", "Menunggu persetujuan", "รอการอนุมัติ")
		}
		return i18n.Sprintf14For(resolvedLang, "待审批: %s", "待審批: %s", "Approval: %s", "承認待ち: %s", "Onay: %s", "Phê duyệt: %s", "승인 대기: %s", "Aprovação: %s", "Подтверждение: %s", "Aprobación: %s", "Freigabe: %s", "Approbation : %s", "Persetujuan: %s", "รอการอนุมัติ: %s", truncateString(summary, 80))
	}
	if hasActiveProceed(details) {
		return i18n.T14For(resolvedLang, "方案待确认，可点击 Proceed", "方案待確認，可點擊 Proceed", "Plan ready — tap Proceed", "計画を確認して Proceed", "Plan hazır — Proceed'e dokunun", "Kế hoạch sẵn sàng — nhấn Proceed", "계획 준비됨 — Proceed를 누르세요", "Plano pronto — toque em Proceed", "План готов — нажмите Proceed", "Plan listo — pulsa Proceed", "Plan bereit — auf Proceed tippen", "Plan prêt — appuyez sur Proceed", "Rencana siap — ketuk Proceed", "แผนพร้อมแล้ว — แตะ Proceed")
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
		return i18n.Sprintf14For(resolvedLang, "正在执行第 %d 步...", "正在執行第 %d 步...", "Running step %d...", "ステップ %d を実行中...", "Adım %d çalışıyor...", "Đang chạy bước %d...", "%d단계 실행 중...", "Executando passo %d...", "Выполняется шаг %d...", "Ejecutando paso %d...", "Schritt %d läuft...", "Étape %d en cours...", "Menjalankan langkah %d...", "กำลังรันขั้นตอนที่ %d...", details.TotalSteps)
	}
	return i18n.T14For(resolvedLang, "Agent 正在执行...", "Agent 正在執行...", "Agent is working...", "Agent が実行中...", "Agent çalışıyor...", "Agent đang xử lý...", "Agent 작업 중...", "O Agent está trabalhando...", "Агент работает...", "El agente está trabajando...", "Agent arbeitet...", "L'agent travaille...", "Agent sedang bekerja...", "Agent กำลังทำงาน...")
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
	d.mu.Lock()
	if ended, ok := d.endedAt[cascadeID]; ok && now.Sub(ended) < 3*time.Second {
		d.mu.Unlock()
		return
	}
	d.mu.Unlock()

	targets := d.client.Store().ListLiveActivityTargetsAt(cascadeID, true, now)
	if len(targets) == 0 {
		return
	}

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

	hasStartTarget := false
	for _, t := range targets {
		if t.IsStart {
			hasStartTarget = true
			break
		}
	}
	if hasStartTarget {
		d.mu.Lock()
		muteCheck := d.desktopMuteStartCheck
		d.mu.Unlock()
		if muteCheck != nil {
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
	}

	d.mu.Lock()
	allowed, victim, vm := d.admitLocked(cascadeID, baseState.HasPendingAction, baseState.ConversationTitle, baseState.StepCount, now)
	if !allowed {
		d.mu.Unlock()
		return
	}
	if victim != "" {
		delete(d.tracks, victim)
		d.endedAt[victim] = now
	}
	d.mu.Unlock()
	if victim != "" {
		victimStripe := cascadeStripeIndex(victim)
		if victimStripe == cascadeStripe {
			// Same stripe is already held: evict victim directly without self-deadlock.
			d.client.Store().ClearLiveActivityStartedForCascade(victim)
			d.sendEnd(ctx, victim, vm.title, "COMPLETED", vm.steps, "", now, true)
		} else {
			// Hold at most one stripe lock at a time (eliminates AB-BA stripe lock deadlocks):
			// release cascadeID's stripe while serializing victim's eviction under victim's stripe,
			// then re-acquire cascadeID's stripe and re-check endedAt before proceeding.
			d.cascadeStripes[cascadeStripe].Unlock()
			cascadeLocked = false

			func() {
				unlockVictim := d.lockCascade(victim)
				defer unlockVictim()
				d.client.Store().ClearLiveActivityStartedForCascade(victim)
				d.sendEnd(ctx, victim, vm.title, "COMPLETED", vm.steps, "", now, true)
			}()

			d.cascadeStripes[cascadeStripe].Lock()
			cascadeLocked = true

			d.mu.Lock()
			if ended, ok := d.endedAt[cascadeID]; ok && d.nowFunc().Sub(ended) < 3*time.Second {
				d.mu.Unlock()
				return
			}
			d.mu.Unlock()
		}
	}

	d.mu.Lock()
	tr, exists := d.tracks[cascadeID]
	if !exists {
		tr = &liveActivityTrack{
			lastHashByDevice: make(map[string]string),
			startedAt:        make(map[string]time.Time),
			retryAfter:       make(map[string]time.Time),
			failCount:        make(map[string]int),
		}
		d.tracks[cascadeID] = tr
	} else if tr.lastHashByDevice == nil {
		tr.lastHashByDevice = make(map[string]string)
	}

	isCriticalTransition := !exists ||
		tr.lastPending != baseState.HasPendingAction ||
		isCriticalLiveActivityStatusTransition(tr.lastStatus, baseState.Status)

	// Pre-filter targets by backoff, push-to-start TTL, and routine throttle before running per-device translation.
	var candidates []APNsLiveActivityTarget
	prevHashes := make(map[string]string, len(targets))
	for _, t := range targets {
		if until, ok := tr.retryAfter[t.DeviceID]; ok && now.Before(until) {
			continue
		}
		if t.IsStart {
			// Only remote-start once per working run (backed by both in-memory track and persisted store).
			if lastStart, ok := tr.startedAt[t.DeviceID]; ok && now.Sub(lastStart) < liveActivityStartRunTTL {
				continue
			}
			candidates = append(candidates, t)
		} else {
			if !isCriticalTransition {
				if d.isDeviceStreamingCascade(t.DeviceID, cascadeID) {
					// Foreground app is already receiving live WS frames for this cascade and
					// updating ActivityKit locally; skip redundant routine APNs pushes while
					// preserving lastHashByDevice so locking the phone syncs immediately.
					continue
				}
				if now.Sub(tr.lastSentAt) < liveActivityMinRoutineInterval {
					continue
				}
			}
			prevHashes[t.DeviceID] = tr.lastHashByDevice[t.DeviceID]
			candidates = append(candidates, t)
		}
	}
	d.mu.Unlock()

	if len(candidates) == 0 {
		return
	}

	// Prepare per-device localized & translated ContentState outside d.mu, caching preprocessing by native locale.
	type preparedTarget struct {
		target APNsLiveActivityTarget
		state  LiveActivityContentState
		hash   string
	}
	preprocCache := make(map[string]*proxy.TrajectoryDetails)
	prepared := make([]preparedTarget, 0, len(candidates))
	for _, target := range candidates {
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
		targetHash := hashContentState(targetState)
		if !target.IsStart && targetHash == prevHashes[target.DeviceID] {
			continue
		}
		prepared = append(prepared, preparedTarget{
			target: target,
			state:  targetState,
			hash:   targetHash,
		})
	}

	if len(prepared) == 0 {
		return
	}

	d.mu.Lock()
	if curTr := d.tracks[cascadeID]; curTr != nil {
		if curTr.lastHashByDevice == nil {
			curTr.lastHashByDevice = make(map[string]string)
		}
		for _, item := range prepared {
			if item.target.IsStart {
				curTr.startedAt[item.target.DeviceID] = now
			}
			curTr.lastHashByDevice[item.target.DeviceID] = item.hash
		}
		curTr.lastStatus = baseState.Status
		curTr.lastPending = baseState.HasPendingAction
		curTr.lastSentAt = now
	}
	d.mu.Unlock()

	priority := 5
	if isCriticalTransition {
		priority = 10
	}

	d.mu.Lock()
	gwID := d.gatewayID
	gwName := d.gatewayName
	d.mu.Unlock()

	collapseID := liveActivityCollapseID(cascadeID)
	sendPrepared := func(item preparedTarget) {
		target := item.target
		targetState := item.state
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
			if target.ShowGatewayLabel && !redact {
				gwLabel = strings.TrimSpace(target.GatewayLabel)
				if gwLabel == "" {
					gwLabel = gwName
				}
				gwLabel = truncateString(SanitizePushText(gwLabel), 24)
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
			d.mu.Lock()
			if curTr := d.tracks[cascadeID]; curTr != nil {
				if target.IsStart {
					delete(curTr.startedAt, target.DeviceID)
				}
				delete(curTr.lastHashByDevice, target.DeviceID)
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
			d.mu.Unlock()
			slog.Warn("[APNs] Live Activity push failed",
				"event", req.Event,
				"device_id", target.DeviceID,
				"cascade_id", shortID(cascadeID),
				"err", err,
			)
		} else {
			d.mu.Lock()
			if curTr := d.tracks[cascadeID]; curTr != nil {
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
				return
			}
			sendPrepared(it)
		}(item)
	}
	wg.Wait()
}

// EndSession sends an APNs Live Activity "end" event for all devices holding an active update token for cascadeID.
func (d *LiveActivityDispatcher) EndSession(ctx context.Context, cascadeID, title, finalStatus string, stepCount int) {
	if !d.IsActive() || strings.TrimSpace(cascadeID) == "" {
		return
	}

	d.coalesceMu.Lock()
	delete(d.pendingLatest, cascadeID)
	d.coalesceMu.Unlock()

	defer d.lockCascade(cascadeID)()

	now := d.nowFunc()

	d.mu.Lock()
	delete(d.tracks, cascadeID)
	delete(d.members, cascadeID)
	delete(d.desktopMuteLoggedAt, cascadeID)
	d.endedAt[cascadeID] = now
	d.mu.Unlock()

	// Clear persisted Push-to-Start run markers so a future working run in this conversation can Push-to-Start cleanly.
	d.client.Store().ClearLiveActivityStartedForCascade(cascadeID)

	summary := ""
	d.sendEnd(ctx, cascadeID, title, finalStatus, stepCount, summary, now, false)
}

// EndSessionImmediate ends an active Live Activity immediately (dismissal_date = now)
// without showing the cap-eviction message. Used when a conversation is archived or
// its plan-proceed reminder is explicitly dismissed by the user.
func (d *LiveActivityDispatcher) EndSessionImmediate(ctx context.Context, cascadeID, title, finalStatus string, stepCount int) {
	if !d.IsActive() || strings.TrimSpace(cascadeID) == "" {
		return
	}

	d.coalesceMu.Lock()
	delete(d.pendingLatest, cascadeID)
	d.coalesceMu.Unlock()

	defer d.lockCascade(cascadeID)()

	now := d.nowFunc()

	d.mu.Lock()
	delete(d.tracks, cascadeID)
	delete(d.members, cascadeID)
	delete(d.desktopMuteLoggedAt, cascadeID)
	d.endedAt[cascadeID] = now
	d.mu.Unlock()

	d.client.Store().ClearLiveActivityStartedForCascade(cascadeID)
	d.sendEndWithDismissDelay(ctx, cascadeID, title, finalStatus, stepCount, now, 0, false)
}

func liveActivityEndSummary(lang, finalStatus string, quiet bool) string {
	resolved := i18n.ResolveLang(lang)
	if quiet {
		return i18n.T14For(resolved, "已让位给需要处理的会话", "已讓位給需要處理的對話", "Yielded to a session needing attention", "対応が必要なセッションに切替え", "Dikkat gereken oturuma geçildi", "Đã nhường cho phiên cần chú ý", "확인이 필요한 세션으로 전환됨", "Substituída por uma sessão que precisa de atenção", "Уступило место более важной сессии", "Cedió lugar a una sesión que requiere atención", "Einer wichtigeren Sitzung gewichen", "Cédé la place à une session prioritaire", "Digantikan oleh sesi yang perlu perhatian", "สลับให้เซสชันที่ต้องตรวจสอบก่อน")
	}
	switch finalStatus {
	case "FAILED":
		return i18n.T14For(resolved, "执行遇到错误", "執行遇到錯誤", "Execution error", "実行エラー", "Çalıştırma hatası", "Lỗi thực thi", "실행 오류", "Erro de execução", "Ошибка выполнения", "Error de ejecución", "Ausführungsfehler", "Erreur d'exécution", "Error eksekusi", "ข้อผิดพลาดในการทำงาน")
	case "CANCELLED":
		return i18n.T14For(resolved, "任务已终止", "任務已終止", "Task stopped", "タスク停止", "Görev durduruldu", "Tác vụ đã dừng", "작업 중단됨", "Tarefa interrompida", "Задача остановлена", "Tarea detenida", "Aufgabe gestoppt", "Tâche arrêtée", "Tugas dihentikan", "หยุดงานแล้ว")
	default:
		return i18n.T14For(resolved, "任务已完成", "任務已完成", "Task completed", "タスク完了", "Görev tamamlandı", "Tác vụ đã hoàn tất", "작업 완료", "Tarefa concluída", "Задача выполнена", "Tarea completada", "Aufgabe abgeschlossen", "Tâche terminée", "Tugas selesai", "งานเสร็จสิ้น")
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
		req := APNsLiveActivityRequest{
			Event:         "end",
			Priority:      10,
			Timestamp:     now.Unix(),
			DismissalDate: now.Add(dismissDelay).Unix(),
			CollapseID:    collapseID,
			ContentState:  finalState,
		}
		if err := d.client.SendLiveActivity(ctx, target, req); err != nil {
			slog.Warn("[APNs] Live Activity end push failed",
				"device_id", target.DeviceID,
				"cascade_id", shortID(cascadeID),
				"err", err,
			)
		} else {
			d.client.Store().RemoveLiveActivityToken(target.DeviceID, cascadeID)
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

// CleanupStaleTracks evicts old in-memory throttle records.
func (d *LiveActivityDispatcher) CleanupStaleTracks(maxAge time.Duration) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.nowFunc()
	for cid, tr := range d.tracks {
		if now.Sub(tr.lastSentAt) > maxAge {
			delete(d.tracks, cid)
		}
	}
	for cid, ended := range d.endedAt {
		if now.Sub(ended) > maxAge {
			delete(d.endedAt, cid)
		}
	}
	for cid, loggedAt := range d.desktopMuteLoggedAt {
		if now.Sub(loggedAt) > maxAge {
			delete(d.desktopMuteLoggedAt, cid)
		}
	}
}

func liveActivityCollapseID(cascadeID string) string {
	clean := strings.TrimSpace(cascadeID)
	if clean == "" {
		return ""
	}
	id := "la-" + clean
	if len(id) > 64 {
		return id[:64]
	}
	return id
}

func hashContentState(s LiveActivityContentState) string {
	// Zero out LastUpdated so identical content states hash identically
	s.LastUpdated = 0
	b, _ := json.Marshal(s)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}
