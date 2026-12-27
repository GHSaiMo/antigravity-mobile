package notifier

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/proxy"
)

const (
	cacheMissAlertMinStreak       = 3
	cacheMissAlertMinTokens int64 = 120000
	cacheMissAlertCooldown        = 1 * time.Hour

	// ActionDismissApproval is the silent push action instructing mobile clients to dismiss approval banners.
	ActionDismissApproval = "dismiss_approval"
	// ActionEndLiveActivity is the silent FCM action instructing Android clients to clear/end stuck
	// Live Updates / Fluid Cloud notifications when a task reaches a terminal state while backgrounded or killed.
	ActionEndLiveActivity = "end_live_activity"
	// CategoryLiveActivityEnd is the category accompanying silent Android live-end pushes.
	CategoryLiveActivityEnd = "live_activity_end"

	liveEndFCMCooldown = 30 * time.Second
)

// PushMeta carries structured, provider-agnostic context for rich external push cards
// (Bark Markdown, Feishu Interactive Card, DingTalk ActionCard, Telegram HTML, Generic Webhook).
// Sensitive fields are scrubbed automatically when MGY_PUSH_REDACT=1 is active.
type PushMeta struct {
	EventType       string   `json:"event_type,omitempty"`
	SessionTitle    string   `json:"session_title,omitempty"`
	ActionLabel     string   `json:"action_label,omitempty"`
	CommandOrTarget string   `json:"command_or_target,omitempty"`
	RiskLevel       string   `json:"risk_level,omitempty"`
	RiskReasons     []string `json:"risk_reasons,omitempty"`
	TotalSteps      int      `json:"total_steps,omitempty"`
	StalledMinutes  int      `json:"stalled_minutes,omitempty"`
	QuotaLevel      string   `json:"quota_level,omitempty"`
}

// Clone returns a deep copy of PushMeta, or nil if m is nil.
func (m *PushMeta) Clone() *PushMeta {
	if m == nil {
		return nil
	}
	cp := *m
	if len(m.RiskReasons) > 0 {
		cp.RiskReasons = append([]string(nil), m.RiskReasons...)
	}
	return &cp
}

// sanitizePushMeta sanitizes credentials/emails in PushMeta and, when redacted is true,
// strips all session titles, commands/paths, action free-text, and risk reasons while
// preserving only safe categorical and numeric metadata.
func sanitizePushMeta(m *PushMeta, redacted bool) *PushMeta {
	if m == nil {
		return nil
	}
	if redacted {
		return &PushMeta{
			EventType:      strings.TrimSpace(m.EventType),
			RiskLevel:      strings.ToLower(strings.TrimSpace(m.RiskLevel)),
			TotalSteps:     m.TotalSteps,
			StalledMinutes: m.StalledMinutes,
			QuotaLevel:     strings.ToLower(strings.TrimSpace(m.QuotaLevel)),
		}
	}
	out := &PushMeta{
		EventType:       strings.TrimSpace(m.EventType),
		SessionTitle:    SanitizePushText(strings.TrimSpace(m.SessionTitle)),
		ActionLabel:     SanitizePushText(strings.TrimSpace(m.ActionLabel)),
		CommandOrTarget: SanitizePushText(strings.TrimSpace(m.CommandOrTarget)),
		RiskLevel:       strings.ToLower(strings.TrimSpace(m.RiskLevel)),
		TotalSteps:      m.TotalSteps,
		StalledMinutes:  m.StalledMinutes,
		QuotaLevel:      strings.ToLower(strings.TrimSpace(m.QuotaLevel)),
	}
	if len(m.RiskReasons) > 0 {
		reasons := make([]string, 0, len(m.RiskReasons))
		for _, r := range m.RiskReasons {
			if cleaned := SanitizePushText(strings.TrimSpace(r)); cleaned != "" {
				reasons = append(reasons, cleaned)
			}
		}
		if len(reasons) > 0 {
			out.RiskReasons = reasons
		}
	}
	return out
}

// PushPayload is the unified notification envelope dispatched across APNs, FCM, and external webhook channels.
type PushPayload struct {
	Title       string    `json:"title"`
	Subtitle    string    `json:"subtitle,omitempty"`
	Body        string    `json:"body"`
	Icon        string    `json:"icon,omitempty"`
	Group       string    `json:"group,omitempty"`
	URL         string    `json:"url,omitempty"`
	Level       string    `json:"level,omitempty"` // "active", "timeSensitive", "passive"
	Sound       string    `json:"sound,omitempty"`
	Badge       int       `json:"badge,omitempty"`
	Category    string    `json:"category,omitempty"`
	CascadeID   string    `json:"cascade_id,omitempty"`
	GatewayID   string    `json:"gateway_id,omitempty"`
	GatewayName string    `json:"gateway_name,omitempty"`
	RemoteHost  string    `json:"remote_host,omitempty"`
	Silent           bool      `json:"silent,omitempty"`
	Action           string    `json:"action,omitempty"`
	SkipTargetHashes []string  `json:"skip_target_hashes,omitempty"`
	Meta             *PushMeta `json:"meta,omitempty"`
	// Localize optionally renders Title and Body for a specific device language.
	// Ignored by JSON serialization and legacy senders that read Title/Body directly.
	Localize func(lang string) (title, body string) `json:"-"`
	// LocalizeSubtitle optionally renders Subtitle for a specific device language.
	// Ignored by JSON serialization and legacy senders that read Subtitle directly.
	LocalizeSubtitle func(lang string) string `json:"-"`
}

// NotificationSender defines the interface for dispatching notification payloads.
type NotificationSender interface {
	Send(ctx context.Context, payload PushPayload) error
}

// Notifier dispatches alerts to push notification channels (APNs, FCM, etc.).
type Notifier struct {
	mu               sync.RWMutex
	cfg              config.NotificationConfig
	senders          []NotificationSender
	pushStore        *PushDeviceStore
	apns             *APNsRelayClient
	liveActivity     *LiveActivityDispatcher
	webhook          *WebhookDispatcher
	dedup            *DedupCache
	alertPrefs       *AlertPreferencesStore
	desktopPresence  *DesktopPresenceDetector
	cacheMissAuditor *CacheMissShadowAuditor
	gatewayID        string
	gatewayName      string
	hubRelaySender        NotificationSender
	hubLiveUpdate         func(details *proxy.TrajectoryDetails)
	hubExistingLiveUpdate func(details *proxy.TrajectoryDetails)
	hubLiveEnd            func(cascadeID, title, state string, totalSteps int)
	hubLiveEndImmediate   func(cascadeID, title, state string, totalSteps int)
	hubCascadeRead        func(cascadeID string, readAt time.Time)
	webAlertSink       func(kind, cascadeID, title, body string)
	upstreamIsCLI      func() bool
	upstreamAppID      func() proxy.DesktopAppIdentity
	approvalVerifier        func(cascadeID, approvalKey string) (bool, *proxy.TrajectoryDetails)
	remoteHostResolver      func(cascadeID string) string
	activeGuestShareChecker func(cascadeID string) bool
	compactRunningChecker   func(details *proxy.TrajectoryDetails) bool
	trajectoryAlertGuard    func(details *proxy.TrajectoryDetails, approvalKey string) (suppressAlert, suppressLiveStart, skipLive bool)
	deferredMu           sync.Mutex
	deferredClosed       bool
	deferredApprovals    map[string]*deferredApproval
	inFlightApprovals    map[string]struct{}
	inFlightDeferredMeta map[string]*deferredApproval
	cancelledInFlight    map[string]struct{}
	escalatedApprovals   map[string]time.Time
	nowFunc            func() time.Time

	trajWorkMu          sync.Mutex
	trajCacheMissQueue  []string
	trajCacheMissLatest map[string]CacheMissObservation
	trajCacheMissActive int
	trajActionQueue     []string
	trajActionPending   map[string]pendingTrajectoryAction
	trajActionActive    int
}

const (
	maxTrajectoryCacheMissWorkers = 2
	maxTrajectoryActionWorkers    = 4
	maxTrajectoryPendingEntries   = 512
)

type pendingTrajectoryAction struct {
	dedupKey  string
	cascadeID string
	title     string
	pi        proxy.PendingInteraction
}

// NewNotifier creates an initialized Notifier instance with configured push senders (e.g. FCM).
// Native iOS APNs is attached via AttachAPNsClient.
func NewNotifier(cfg config.NotificationConfig) *Notifier {
	n := &Notifier{
		cfg:              cfg,
		dedup:            NewDedupCache(),
		alertPrefs:       NewAlertPreferencesStore(""),
		desktopPresence:  NewDesktopPresenceDetector(),
		cacheMissAuditor: NewCacheMissShadowAuditor("", ""),
	}
	if !cfg.FCMDisabled && (cfg.FCMEnabled || (cfg.FCMServerKey != "" && cfg.FCMDeviceToken != "")) {
		n.senders = append(n.senders, NewFCMClient(cfg))
	}
	return n
}

// NewNotifierWithSender creates an initialized Notifier instance with a custom sender.
func NewNotifierWithSender(cfg config.NotificationConfig, sender NotificationSender) *Notifier {
	return &Notifier{
		cfg:              cfg,
		senders:          []NotificationSender{sender},
		dedup:            NewDedupCache(),
		alertPrefs:       NewAlertPreferencesStore(""),
		desktopPresence:  NewDesktopPresenceDetector(),
		cacheMissAuditor: NewCacheMissShadowAuditor("", ""),
	}
}

// SetCacheMissAuditor attaches a persistent background shadow auditor for prompt cache miss monitoring.
func (n *Notifier) SetCacheMissAuditor(auditor *CacheMissShadowAuditor) {
	if n == nil || auditor == nil {
		return
	}
	n.mu.Lock()
	n.cacheMissAuditor = auditor
	n.mu.Unlock()
}

// CacheMissAuditor returns the active cache-miss shadow auditor, if any.
func (n *Notifier) CacheMissAuditor() *CacheMissShadowAuditor {
	if n == nil {
		return nil
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.cacheMissAuditor
}

// IsCacheMissMonitoringActive reports whether prompt cache miss monitoring (shadow audit or live alert) is active.
func (n *Notifier) IsCacheMissMonitoringActive() bool {
	if n == nil {
		return false
	}
	switch CacheMissAlertMode() {
	case CacheMissModeShadow:
		return true
	case CacheMissModeLive:
		return n.AlertPreferences().CacheMiss
	default:
		return false
	}
}

// SetAlertPreferencesStore attaches a persistent preference store to the notifier.
func (n *Notifier) SetAlertPreferencesStore(store *AlertPreferencesStore) {
	if n == nil || store == nil {
		return
	}
	n.mu.Lock()
	n.alertPrefs = store
	n.mu.Unlock()
}

// SetDesktopPresenceDetector overrides the desktop presence probe (primarily for testing).
func (n *Notifier) SetDesktopPresenceDetector(detector *DesktopPresenceDetector) {
	if n == nil || detector == nil {
		return
	}
	n.mu.Lock()
	n.desktopPresence = detector
	n.mu.Unlock()
}

func isApprovalPushCategory(category string) bool {
	switch category {
	case "antigravity_action", "antigravity_action_high", "antigravity_action_review", "antigravity_action_question", "antigravity_proceed":
		return true
	default:
		return false
	}
}

// isQuickReplyAskQuestionInteraction reports whether a pending interaction is a non-redacted
// single-question ask_question that can safely be answered via lock-screen text input
// (iOS UNTextInputNotificationAction / Android RemoteInput). Multi-question questionnaires,
// workflow approvals, elicitations, and redacted pushes remain strictly in-app review only.
func isQuickReplyAskQuestionInteraction(pi *proxy.PendingInteraction, redacted bool) bool {
	if redacted || pi == nil {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(pi.Type), "ask_question") {
		return false
	}
	return len(pi.Questions) <= 1
}

func requiresInAppReviewInteraction(pi *proxy.PendingInteraction) bool {
	if pi == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(pi.Type)) {
	case "ask_question", "workflow_approval", "elicitation":
		return true
	}
	return len(pi.Questions) > 0
}

func (n *Notifier) shouldSuppressForDesktopActive(payload PushPayload, forwardedFromNode bool) (bool, time.Duration, int) {
	if n == nil || payload.Silent {
		return false, 0, 0
	}
	return n.shouldSuppressDesktopPushForCascade(isApprovalPushCategory(payload.Category), forwardedFromNode, payload.CascadeID)
}

func (n *Notifier) shouldSuppressLiveActivityStart(cascadeID string, hasPendingAction bool) (bool, time.Duration, int) {
	if hasPendingAction {
		if n.isApprovalEscalated(cascadeID) {
			return false, 0, 0
		}
		dec := n.evaluateApprovalDesktopSuppressionForCascade(false, cascadeID)
		return dec.suppressed, dec.idle, dec.thresholdS
	}
	return n.shouldSuppressDesktopPushForCascade(false, false, cascadeID)
}

// evaluateLiveActivityDesktopRoutine reports whether routine (priority=5) Live Activity progress
// pushes should be paused (when DesktopActiveMute is enabled and desktop is active) or relaxed to
// the slow cadence (when Antigravity Desktop itself is actively in the foreground).
func (n *Notifier) evaluateLiveActivityDesktopRoutine() (muted bool, antigravityForeground bool, idle time.Duration, thresholdSec int) {
	if n == nil {
		return false, false, 0, 0
	}
	prefs := n.AlertPreferences()
	thresholdSec = clampDesktopIdleSeconds(prefs.DesktopIdleSeconds)
	n.mu.RLock()
	detector := n.desktopPresence
	n.mu.RUnlock()
	if detector == nil {
		return false, false, 0, thresholdSec
	}
	snap := detector.Snapshot()
	if !snap.Supported || snap.ScreenLocked {
		return false, false, snap.IdleDuration, thresholdSec
	}
	active := snap.IdleDuration < time.Duration(thresholdSec)*time.Second
	if !active {
		return false, false, snap.IdleDuration, thresholdSec
	}
	ownForeground := n.foregroundIsOwnAntigravity(snap)
	if prefs.DesktopActiveMute {
		return true, ownForeground, snap.IdleDuration, thresholdSec
	}
	return false, ownForeground, snap.IdleDuration, thresholdSec
}

// SetActiveGuestShareChecker registers a callback reporting whether a cascade currently has
// an active scoped guest share. Shared conversations always bypass desktop-active approval mute
// and approval delay so tool approvals immediately reach the host's mobile App.
func (n *Notifier) SetActiveGuestShareChecker(fn func(cascadeID string) bool) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.activeGuestShareChecker = fn
	n.mu.Unlock()
}

// SetCompactRunningChecker registers an optional callback reporting whether a RUNNING trajectory
// snapshot belongs to an active compaction turn so OnTrajectoryUpdate suppresses Live Activity starts/updates.
func (n *Notifier) SetCompactRunningChecker(fn func(details *proxy.TrajectoryDetails) bool) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.compactRunningChecker = fn
	n.mu.Unlock()
}

func (n *Notifier) isCompactTurnRunningForLiveUpdate(details *proxy.TrajectoryDetails) bool {
	if details == nil {
		return false
	}
	if n != nil {
		n.mu.RLock()
		fn := n.compactRunningChecker
		n.mu.RUnlock()
		if fn != nil && fn(details) {
			return true
		}
	}
	return proxy.IsCompactTurnRunning(details, 0)
}

// HasActiveLiveActivityForCascade reports whether the local Live Activity dispatcher
// currently tracks an active card for cascadeID.
func (n *Notifier) HasActiveLiveActivityForCascade(cascadeID string) bool {
	if n == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	la := n.LiveActivity()
	return la != nil && la.HasStateForCascade(cascadeID)
}

func (n *Notifier) hasActiveGuestShare(cascadeID string) bool {
	if n == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	n.mu.RLock()
	fn := n.activeGuestShareChecker
	n.mu.RUnlock()
	if fn == nil {
		return false
	}
	return fn(strings.TrimSpace(cascadeID))
}

func (n *Notifier) shouldSuppressDesktopPush(isApproval bool, forwardedFromNode bool) (bool, time.Duration, int) {
	return n.shouldSuppressDesktopPushForCascade(isApproval, forwardedFromNode, "")
}

func (n *Notifier) shouldSuppressDesktopPushForCascade(isApproval bool, forwardedFromNode bool, cascadeID string) (bool, time.Duration, int) {
	if n == nil {
		return false, 0, 0
	}
	if isApproval {
		dec := n.evaluateApprovalDesktopSuppressionForCascade(forwardedFromNode, cascadeID)
		return dec.suppressed, dec.idle, dec.thresholdS
	}
	prefs := n.AlertPreferences()
	if !prefs.DesktopActiveMute {
		return false, 0, 0
	}
	n.mu.RLock()
	detector := n.desktopPresence
	n.mu.RUnlock()
	if detector == nil {
		return false, 0, 0
	}
	thresholdSec := clampDesktopIdleSeconds(prefs.DesktopIdleSeconds)
	active, idle, supported := detector.IsDesktopActive(time.Duration(thresholdSec) * time.Second)
	if !supported || !active {
		return false, idle, thresholdSec
	}
	return true, idle, thresholdSec
}

// DesktopPresenceSupported reports whether the host OS currently supports desktop activity probing.
func (n *Notifier) DesktopPresenceSupported() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	detector := n.desktopPresence
	n.mu.RUnlock()
	if detector == nil {
		return false
	}
	return detector.IsSupported()
}

// DesktopForegroundSupported reports whether the host OS currently supports zero-prompt
// foreground application probing for Antigravity Desktop.
func (n *Notifier) DesktopForegroundSupported() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	detector := n.desktopPresence
	n.mu.RUnlock()
	if detector == nil {
		return false
	}
	return detector.IsForegroundSupported()
}

// AlertPreferencesWithCapabilities returns active preferences augmented with host capability flags
// for API responses without invoking OS presence probes on routine notification dispatch checks.
func (n *Notifier) AlertPreferencesWithCapabilities() AlertPreferences {
	prefs := n.AlertPreferences()
	supported := n.DesktopPresenceSupported()
	fgSupported := n.DesktopForegroundSupported()
	prefs.DesktopPresenceSupported = &supported
	prefs.DesktopForegroundSupported = &fgSupported
	return prefs
}

// AlertPreferences returns the active push alert category switches.
func (n *Notifier) AlertPreferences() AlertPreferences {
	if n == nil {
		return DefaultAlertPreferences()
	}
	n.mu.RLock()
	store := n.alertPrefs
	n.mu.RUnlock()
	if store == nil {
		return DefaultAlertPreferences()
	}
	return store.Get()
}

// UpdateAlertPreferences applies a partial preference update and persists it.
func (n *Notifier) UpdateAlertPreferences(patch AlertPreferencesPatch) (AlertPreferences, error) {
	if n == nil {
		return DefaultAlertPreferences(), nil
	}
	n.mu.Lock()
	if n.alertPrefs == nil {
		n.alertPrefs = NewAlertPreferencesStore("")
	}
	store := n.alertPrefs
	n.mu.Unlock()
	updated, err := store.Update(patch)
	if err == nil && n.HasDeferredApprovals() {
		go n.CheckDeferredApprovals()
	}
	return updated, err
}

// SetSender updates the notification sender (e.g. for testing or alternative channels).
func (n *Notifier) SetSender(sender NotificationSender) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.senders = []NotificationSender{sender}
}

// AddSender appends an additional notification sender to the dispatch chain.
func (n *Notifier) AddSender(sender NotificationSender) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.senders = append(n.senders, sender)
}

// Senders returns a snapshot of all active notification senders.
func (n *Notifier) Senders() []NotificationSender {
	n.mu.RLock()
	defer n.mu.RUnlock()
	cp := make([]NotificationSender, len(n.senders))
	copy(cp, n.senders)
	return cp
}

// UpdateFCMDeviceToken updates or registers an FCM client with the given Android registration token.
func (n *Notifier) UpdateFCMDeviceToken(token string) {
	n.UpdateFCMDeviceTokenWithLang(token, "")
}

// UpdateFCMDeviceTokenWithLang updates or registers an FCM client with the given Android registration token and language.
func (n *Notifier) UpdateFCMDeviceTokenWithLang(token, lang string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	token = strings.TrimSpace(token)
	if token == "" {
		return
	}
	if n.cfg.FCMDisabled {
		return
	}
	for _, s := range n.senders {
		if fcm, ok := s.(*FCMClient); ok {
			fcm.SetDeviceToken(token)
			fcm.SetDeviceLang(lang)
			return
		}
	}
	// No FCM client currently registered, create and register one dynamically
	fcmCfg := n.cfg
	fcmCfg.FCMDeviceToken = token
	fcmCfg.FCMEnabled = true
	n.cfg.Enabled = true
	client := NewFCMClient(fcmCfg)
	client.SetDeviceLang(lang)
	n.senders = append(n.senders, client)
}

// UpdateFCMDeviceLang updates the preferred notification language on all registered FCM clients.
func (n *Notifier) UpdateFCMDeviceLang(lang string) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, s := range n.senders {
		if fcm, ok := s.(*FCMClient); ok {
			fcm.SetDeviceLang(lang)
		}
	}
}

// SetGatewayIdentity configures the stable gateway_id and display gateway_name attached to all outgoing pushes.
func (n *Notifier) SetGatewayIdentity(gatewayID, gatewayName string) {
	if n == nil {
		return
	}
	n.mu.Lock()
	gid := strings.TrimSpace(gatewayID)
	gname := strings.TrimSpace(gatewayName)
	n.gatewayID = gid
	n.gatewayName = gname
	la := n.liveActivity
	wd := n.webhook
	n.mu.Unlock()
	if la != nil {
		la.SetGatewayIdentity(gid, gname)
	}
	if wd != nil {
		wd.SetGatewayIdentity(gid, gname)
	}
}

// SetRemoteHostResolver configures an optional callback mapping a Remote Control cascadeId
// (e.g. rc~<instanceId>~<rawId>) to its peer machine's display name for alert & Live Activity labels.
func (n *Notifier) SetRemoteHostResolver(fn func(cascadeID string) string) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.remoteHostResolver = fn
	la := n.liveActivity
	n.mu.Unlock()
	if la != nil {
		la.SetRemoteHostResolver(fn)
	}
}

// GatewayIdentity returns the configured (gatewayID, gatewayName).
func (n *Notifier) GatewayIdentity() (string, string) {
	if n == nil {
		return "", ""
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.gatewayID, n.gatewayName
}

// AttachPushStore attaches a persistent PushDeviceStore shared across APNs and multi-device FCM delivery.
func (n *Notifier) AttachPushStore(store *PushDeviceStore) {
	if n == nil || store == nil {
		return
	}
	n.mu.Lock()
	n.pushStore = store
	var fcmClient *FCMClient
	for _, s := range n.senders {
		if fc, ok := s.(*FCMClient); ok {
			fcmClient = fc
			break
		}
	}
	if fcmClient == nil && !n.cfg.FCMDisabled && (n.cfg.FCMEnabled || store.HasFCMTargets() || store.HasFCMLiveTargets()) {
		fcmCfg := n.cfg
		fcmCfg.FCMEnabled = true
		fcmClient = NewFCMClient(fcmCfg)
		n.senders = append(n.senders, fcmClient)
		if store.HasFCMTargets() {
			n.cfg.Enabled = true
		}
	}
	n.mu.Unlock()
	if fcmClient != nil {
		fcmClient.SetPushStore(store)
	}
}

// PushStore returns the attached persistent PushDeviceStore, if any.
func (n *Notifier) PushStore() *PushDeviceStore {
	if n == nil {
		return nil
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.pushStore != nil {
		return n.pushStore
	}
	if n.apns != nil {
		return n.apns.Store()
	}
	return nil
}

// UpsertFCMDevice registers or updates a paired Android device's FCM token and preferences in the multi-device store.
func (n *Notifier) UpsertFCMDevice(deviceID, token, lang string, notifEnabled *bool, showGatewayLabel *bool, gatewayLabel string) error {
	return n.UpsertFCMDeviceWithSounds(deviceID, token, lang, notifEnabled, showGatewayLabel, gatewayLabel, "", "", "")
}

// UpsertFCMDeviceWithSounds registers or updates a paired Android device's FCM token, notification
// opt-in/label preferences, and per-category sound preferences in the multi-device store.
// When token is empty (e.g. token_type == "preferences"), preferences for deviceID are updated
// in place without requiring a new FCM registration token.
func (n *Notifier) UpsertFCMDeviceWithSounds(
	deviceID, token, lang string,
	notifEnabled *bool,
	showGatewayLabel *bool,
	gatewayLabel string,
	soundComplete, soundAction, soundError string,
) error {
	cleanToken := strings.TrimSpace(token)

	n.mu.Lock()
	store := n.pushStore
	if store == nil && n.apns != nil {
		store = n.apns.Store()
		n.pushStore = store
	}
	if store == nil {
		store, _ = NewPushDeviceStore("")
		n.pushStore = store
	}
	n.mu.Unlock()

	if cleanToken != "" {
		if err := store.UpsertFCMToken(deviceID, cleanToken, lang, notifEnabled); err != nil {
			return err
		}
	} else {
		if notifEnabled != nil {
			if err := store.UpdatePreferences(deviceID, notifEnabled, nil); err != nil {
				return err
			}
		}
		if strings.TrimSpace(lang) != "" {
			if err := store.UpdateLanguage(deviceID, lang); err != nil {
				return err
			}
		}
	}
	if soundComplete != "" || soundAction != "" || soundError != "" {
		if err := store.UpdateSoundPreferences(deviceID, soundComplete, soundAction, soundError); err != nil {
			return err
		}
	}
	if showGatewayLabel != nil || strings.TrimSpace(gatewayLabel) != "" {
		if err := store.UpdateGatewayLabel(deviceID, showGatewayLabel, gatewayLabel); err != nil {
			return err
		}
	}

	hasTargets := store.HasFCMTargets()
	hasLiveTargets := store.HasFCMLiveTargets()
	fcmClient := n.ensureFCMClientAttached(store, cleanToken != "" || hasTargets || hasLiveTargets, hasTargets)

	if fcmClient != nil && cleanToken != "" {
		// Keep legacy single-token field updated as well for fallback diagnostics.
		fcmClient.SetDeviceToken(cleanToken)
		fcmClient.SetDeviceLang(lang)
	}
	return nil
}

func (n *Notifier) ensureFCMClientAttached(store *PushDeviceStore, shouldAttach, enableLoudNotifier bool) *FCMClient {
	if n == nil {
		return nil
	}
	var fcmClient *FCMClient
	n.mu.Lock()
	for _, s := range n.senders {
		if fc, ok := s.(*FCMClient); ok {
			fcmClient = fc
			break
		}
	}
	if fcmClient == nil && !n.cfg.FCMDisabled && shouldAttach {
		fcmCfg := n.cfg
		fcmCfg.FCMEnabled = true
		if enableLoudNotifier {
			n.cfg.Enabled = true
		}
		fcmClient = NewFCMClient(fcmCfg)
		n.senders = append(n.senders, fcmClient)
	} else if fcmClient != nil && !n.cfg.FCMDisabled && enableLoudNotifier {
		n.cfg.Enabled = true
	}
	n.mu.Unlock()

	if fcmClient != nil && store != nil {
		fcmClient.SetPushStore(store)
	}
	return fcmClient
}

// UpdateFCMLiveActivitiesPreference updates an Android device's Live Updates opt-in toggle in PushDeviceStore,
// marks the device as supporting silent live-end FCM payloads, and ensures an FCMClient is attached even when
// loud push notifications are disabled and the gateway restarted while Live Updates was off.
func (n *Notifier) UpdateFCMLiveActivitiesPreference(deviceID string, liveEnabled *bool) error {
	if n == nil || liveEnabled == nil {
		return nil
	}
	store := n.PushStore()
	if store == nil {
		return nil
	}
	if err := store.UpdateFCMLiveActivitiesPreference(deviceID, liveEnabled); err != nil {
		return err
	}
	if store.HasFCMLiveTargets() {
		n.ensureFCMClientAttached(store, true, store.HasFCMTargets())
	}
	return nil
}

// UpdateFCMSoundPreferences updates per-category notification sound preferences for an Android device
// without requiring a new FCM registration token.
func (n *Notifier) UpdateFCMSoundPreferences(deviceID, soundComplete, soundAction, soundError string) error {
	store := n.PushStore()
	if store == nil {
		return nil
	}
	return store.UpdateSoundPreferences(deviceID, soundComplete, soundAction, soundError)
}

// AttachAPNsClient attaches an APNs relay client (and Live Activity dispatcher) for native iOS push delivery.
func (n *Notifier) AttachAPNsClient(client *APNsRelayClient, liveActivityEnabled bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.apns = client
	if client != nil {
		client.SetRedact(n.cfg.PushRedact)
		if n.pushStore == nil && client.Store() != nil {
			n.pushStore = client.Store()
		}
		la := NewLiveActivityDispatcher(client, liveActivityEnabled)
		la.SetGatewayIdentity(n.gatewayID, n.gatewayName)
		la.SetRemoteHostResolver(n.remoteHostResolver)
		la.SetRedact(n.cfg.PushRedact)
		la.SetDesktopMuteStartChecker(n.shouldSuppressLiveActivityStart)
		la.SetDesktopMuteRoutineChecker(n.evaluateLiveActivityDesktopRoutine)
		n.liveActivity = la
	} else {
		n.liveActivity = nil
	}
}

// AttachWebhookDispatcher attaches an external push channel dispatcher (Bark / Feishu / DingTalk / Telegram / Discord / Slack / Webhook).
func (n *Notifier) AttachWebhookDispatcher(d *WebhookDispatcher) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.webhook = d
	redact := n.cfg.PushRedact
	gid := n.gatewayID
	gname := n.gatewayName
	n.mu.Unlock()
	if d != nil {
		d.SetRedact(redact)
		d.SetGatewayIdentity(gid, gname)
	}
}

// WebhookDispatcher returns the attached external push channel dispatcher, if any.
func (n *Notifier) WebhookDispatcher() *WebhookDispatcher {
	if n == nil {
		return nil
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.webhook
}

// Redacted reports whether strict push redaction (MGY_PUSH_REDACT / PUSH_REDACT / APNS_REDACT) is enabled.
func (n *Notifier) Redacted() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.cfg.PushRedact
}

// RichCompletionEnabled reports whether opt-in rich task completion previews
// (MGY_PUSH_RICH_COMPLETION / PUSH_RICH_COMPLETION) are active. Strict push redaction
// (MGY_PUSH_REDACT=1) always takes precedence so titles and reply text are never leaked.
func (n *Notifier) RichCompletionEnabled() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.cfg.PushRichCompletion && !n.cfg.PushRedact
}

// SetPushRedact updates strict push redaction dynamically across Notifier, APNs, Live Activity, and FCM senders.
func (n *Notifier) SetPushRedact(enabled bool) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.cfg.PushRedact = enabled
	apns := n.apns
	la := n.liveActivity
	wd := n.webhook
	senders := append([]NotificationSender(nil), n.senders...)
	n.mu.Unlock()
	if apns != nil {
		apns.SetRedact(enabled)
	}
	if la != nil {
		la.SetRedact(enabled)
	}
	if wd != nil {
		wd.SetRedact(enabled)
	}
	for _, s := range senders {
		if fc, ok := s.(*FCMClient); ok {
			fc.SetRedact(enabled)
		}
	}
}

// APNsClient returns the attached APNs relay client, if any.
func (n *Notifier) APNsClient() *APNsRelayClient {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.apns
}

// LiveActivity returns the Live Activity dispatcher, if any.
func (n *Notifier) LiveActivity() *LiveActivityDispatcher {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.liveActivity
}

// EnableHubRelay configures a node-side relay sink so alerts and Live Activity events
// generated by this node's Watcher are forwarded upstream to a Multigravity Hub.
func (n *Notifier) EnableHubRelay(
	sender NotificationSender,
	onLiveUpdate func(details *proxy.TrajectoryDetails),
	onLiveEnd func(cascadeID, title, state string, totalSteps int),
) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.hubRelaySender = sender
	n.hubLiveUpdate = onLiveUpdate
	n.hubLiveEnd = onLiveEnd
	n.mu.Unlock()
}

// SetHubExistingLiveUpdateHook registers an optional upstream Hub relay callback for
// existing-only Live Activity updates (allowStart=false) so the Hub calls EnqueueExistingLatest
// without promoting baseline-seeded or frozen updates back into Push-to-Start.
func (n *Notifier) SetHubExistingLiveUpdateHook(fn func(details *proxy.TrajectoryDetails)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.hubExistingLiveUpdate = fn
	n.mu.Unlock()
}

// SetHubLiveEndImmediateHook registers an optional upstream Hub relay callback for
// immediate Live Activity termination (e.g. archive, proceed dismiss, or stop) so the Hub
// bypasses completed retention and ends the card immediately.
func (n *Notifier) SetHubLiveEndImmediateHook(fn func(cascadeID, title, state string, totalSteps int)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.hubLiveEndImmediate = fn
	n.mu.Unlock()
}

// SetHubCascadeReadHook registers an optional upstream Hub relay callback invoked when a
// conversation is marked read on this node so the Hub can dismiss any retained completed
// Live Activity immediately.
func (n *Notifier) SetHubCascadeReadHook(fn func(cascadeID string, readAt time.Time)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.hubCascadeRead = fn
	n.mu.Unlock()
}

// HasHubCascadeReadHook reports whether a node-to-Hub read-sync hook is attached.
func (n *Notifier) HasHubCascadeReadHook() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.hubCascadeRead != nil
}

// SetTrajectoryAlertGuard registers an optional callback (wired by Watcher) that suppresses
// stale/already-notified approval alerts and Live Activity Push-to-Start on direct
// OnTrajectoryUpdate calls (WebSocket stream / polling) without affecting standalone Notifier tests.
func (n *Notifier) SetTrajectoryAlertGuard(fn func(details *proxy.TrajectoryDetails, approvalKey string) (suppressAlert, suppressLiveStart, skipLive bool)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.trajectoryAlertGuard = fn
	n.mu.Unlock()
}

// EmitLiveUpdate forwards a live trajectory snapshot to the local Live Activity dispatcher
// and, if configured, to the upstream Hub relay hook.
func (n *Notifier) EmitLiveUpdate(details *proxy.TrajectoryDetails) {
	if n == nil || details == nil {
		return
	}
	n.mu.RLock()
	la := n.liveActivity
	hook := n.hubLiveUpdate
	n.mu.RUnlock()
	if la != nil && la.IsActive() {
		la.EnqueueLatest(details)
	}
	if hook != nil {
		snap := *details
		hook(&snap)
	}
}

// EmitExistingLiveUpdate forwards a live trajectory snapshot only to already-active Live Activities
// (never issuing Push-to-Start), plus any attached existing-only upstream Hub relay hook.
func (n *Notifier) EmitExistingLiveUpdate(details *proxy.TrajectoryDetails) {
	if n == nil || details == nil {
		return
	}
	n.mu.RLock()
	la := n.liveActivity
	hook := n.hubExistingLiveUpdate
	n.mu.RUnlock()
	if la != nil && la.IsActive() {
		la.EnqueueExistingLatest(details)
	}
	if hook != nil {
		snap := *details
		hook(&snap)
	}
}

// EmitLiveEnd notifies the local Live Activity dispatcher, paired Android FCM devices,
// and any upstream Hub relay hook that a session has ended.
func (n *Notifier) EmitLiveEnd(ctx context.Context, cascadeID, title, state string, totalSteps int) {
	if n == nil {
		return
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	n.mu.RLock()
	la := n.liveActivity
	hook := n.hubLiveEnd
	n.mu.RUnlock()
	if la != nil && (la.IsActive() || la.HasStateForCascade(cascadeID)) {
		la.EndSession(ctx, cascadeID, title, state, totalSteps)
	}
	n.dispatchFCMLiveEnd(ctx, cascadeID, state, totalSteps)
	if hook != nil {
		hook(cascadeID, title, state, totalSteps)
	}
}

// EmitLiveEndImmediate immediately terminates any active iOS Live Activity (dismissal_date = now),
// sends a silent FCM live-end signal to paired Android devices, and forwards live-end to any Hub relay.
func (n *Notifier) EmitLiveEndImmediate(ctx context.Context, cascadeID, title, state string, totalSteps int) {
	if n == nil {
		return
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	n.mu.RLock()
	la := n.liveActivity
	immHook := n.hubLiveEndImmediate
	hook := n.hubLiveEnd
	n.mu.RUnlock()
	if la != nil && la.HasStateForCascade(cascadeID) {
		la.EndSessionImmediate(ctx, cascadeID, title, state, totalSteps)
	}
	n.dispatchFCMLiveEnd(ctx, cascadeID, state, totalSteps)
	if immHook != nil {
		immHook(cascadeID, title, state, totalSteps)
	} else if hook != nil {
		hook(cascadeID, title, state, totalSteps)
	}
}

func normalizeLiveEndState(state string) string {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "FAILED", "ERROR":
		return "FAILED"
	case "CANCELLED", "CANCELED":
		return "CANCELLED"
	default:
		return "COMPLETED"
	}
}

func (n *Notifier) dispatchFCMLiveEnd(ctx context.Context, cascadeID, state string, totalSteps int) {
	if n == nil {
		return
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}

	n.mu.RLock()
	if n.cfg.FCMDisabled {
		n.mu.RUnlock()
		return
	}
	gwID := n.gatewayID
	var fcmClients []*FCMClient
	for _, s := range n.senders {
		if fc, ok := s.(*FCMClient); ok {
			fcmClients = append(fcmClients, fc)
		}
	}
	n.mu.RUnlock()

	if len(fcmClients) == 0 {
		return
	}
	hasEligible := false
	for _, fc := range fcmClients {
		if fc.HasLiveTargets() {
			hasEligible = true
			break
		}
	}
	if !hasEligible {
		return
	}

	normState := normalizeLiveEndState(state)
	dedupKey := fmt.Sprintf("liveend:%s:%s:%d", cascadeID, normState, totalSteps)
	if !n.dedup.TryNotify(dedupKey, liveEndFCMCooldown) {
		return
	}

	targetURL := fmt.Sprintf("antigravity://cascade/%s", cascadeID)
	if gwID != "" {
		targetURL = appendGatewayQueryParam(targetURL, gwID)
	}
	payload := PushPayload{
		URL:       targetURL,
		Category:  CategoryLiveActivityEnd,
		CascadeID: cascadeID,
		GatewayID: gwID,
		Silent:    true,
		Action:    ActionEndLiveActivity,
		Meta: &PushMeta{
			EventType:   CategoryLiveActivityEnd,
			ActionLabel: normState,
			TotalSteps:  totalSteps,
		},
	}

	if ctx == nil {
		ctx = context.Background()
	}
	allFailed := true
	var firstErr error
	for _, fc := range fcmClients {
		if !fc.HasLiveTargets() {
			continue
		}
		if err := fc.Send(ctx, payload); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			allFailed = false
		}
	}
	if allFailed && firstErr != nil {
		n.dedup.Remove(dedupKey)
		slog.Warn("[Notifier] Silent FCM live-end dispatch failed",
			"cascade_id", shortID(cascadeID), "state", normState, "err", firstErr)
	}
}

// DispatchForwardedPush delivers a push notification relayed from a remote LAN node
// through this Hub's paired APNs/FCM senders, tagging it with the Hub's gateway identity.
func (n *Notifier) DispatchForwardedPush(ctx context.Context, payload PushPayload) error {
	if n == nil || !n.IsEnabled() {
		return nil
	}
	// Always attach the Hub's own gateway identity so tapping the push routes via Hub.
	n.mu.RLock()
	hubGWID := n.gatewayID
	hubGWName := n.gatewayName
	redacted := n.cfg.PushRedact
	n.mu.RUnlock()
	if hubGWID != "" {
		payload.GatewayID = hubGWID
		if payload.URL != "" {
			payload.URL = replaceGatewayQueryParam(payload.URL, hubGWID)
		}
	}
	if payload.GatewayName == "" {
		payload.GatewayName = hubGWName
	}
	if redacted && !payload.Silent {
		payload = redactForwardedPushPayload(payload)
	}
	return n.sendToAllWithOptions(ctx, payload, sendDispatchOptions{forwardedFromNode: true})
}

func redactForwardedPushPayload(payload PushPayload) PushPayload {
	totalSteps := 0
	eventType := ""
	actionLabel := ""
	if payload.Meta != nil {
		totalSteps = payload.Meta.TotalSteps
		eventType = strings.ToLower(strings.TrimSpace(payload.Meta.EventType))
		actionLabel = strings.ToLower(strings.TrimSpace(payload.Meta.ActionLabel))
	}
	cat := strings.ToLower(strings.TrimSpace(payload.Category))
	buildCopy := func(lang string) (string, string) {
		switch {
		case cat == "antigravity_auto_compact" || eventType == "auto_compact":
			return msgTitleAutoCompactSuggestedFor(lang), msgRedactedAutoCompactBodyFor(lang)
		case eventType == "ci_complete":
			return msgTitleCIRunSuccessFor(lang), msgRedactedCIRunBodyFor(lang, actionLabel)
		case eventType == "ci_failed":
			return msgTitleCIRunFailedFor(lang), msgRedactedCIRunBodyFor(lang, actionLabel)
		case cat == "antigravity_complete" || eventType == "completed" || eventType == "done":
			return msgTitleCompletedFor(lang), msgRedactedCompletedBodyFor(lang, totalSteps)
		case cat == "antigravity_proceed" || eventType == "proceed":
			return msgTitleProceedFor(lang), msgRedactedProceedBodyFor(lang, totalSteps)
		case cat == "antigravity_error" || eventType == "error" || eventType == "failed":
			return msgTitleFailedFor(lang), msgRedactedFailedBodyFor(lang)
		case cat == "antigravity_stall" || cat == "task_stall_alert" || eventType == "stall":
			return msgTitleStallAlertFor(lang), msgRedactedFailedBodyFor(lang)
		case cat == "cache_miss_alert" || eventType == "cache_miss":
			return msgTitleCacheMissAlertFor(lang), msgRedactedCacheMissBodyFor(lang)
		case cat == "cockpit_alert" || eventType == "cockpit":
			return msgTitleCockpitOfflineFor(lang), msgRedactedCockpitBodyFor(lang)
		case strings.HasPrefix(cat, "quota_") || eventType == "quota":
			lvl := ""
			if payload.Meta != nil {
				lvl = strings.ToLower(strings.TrimSpace(payload.Meta.QuotaLevel))
			}
			if lvl == "" {
				if strings.EqualFold(payload.Level, "critical") || strings.EqualFold(payload.Level, "timeSensitive") || strings.Contains(cat, "critical") {
					lvl = "critical"
				} else {
					lvl = "warn"
				}
			}
			return msgRedactedQuotaCopyFor(lang, lvl)
		default:
			isHighRisk := isHighRiskPushPayload(payload)
			kind := "generic"
			switch {
			case strings.Contains(actionLabel, "command") || strings.Contains(actionLabel, "run"):
				kind = "command"
			case strings.Contains(actionLabel, "file") || strings.Contains(actionLabel, "write") || strings.Contains(actionLabel, "read"):
				kind = "file"
			case strings.Contains(actionLabel, "question"):
				kind = "ask_question"
			case strings.Contains(actionLabel, "workflow"):
				kind = "workflow_approval"
			}
			if isHighRisk {
				return msgTitleHighRiskApprovalFor(lang), msgRedactedActionBodyFor(lang, kind, true)
			}
			return msgTitleApprovalFor(lang), msgRedactedActionBodyFor(lang, kind, false)
		}
	}
	if payload.Localize == nil {
		payload.Localize = buildCopy
	} else {
		payload.Localize = buildCopy
	}
	payload.Title, payload.Body = buildCopy("")
	payload.Subtitle = ""
	payload.LocalizeSubtitle = nil
	if cat == "antigravity_action" || cat == "antigravity_proceed" {
		payload.Category = "antigravity_action_high"
	} else if cat == "antigravity_action_question" {
		payload.Category = "antigravity_action_review"
	}
	payload.GatewayName = ""
	if payload.URL != "" && !isAppDeepLinkURL(payload.URL) {
		payload.URL = ""
	}
	if payload.Meta != nil {
		payload.Meta = sanitizePushMeta(payload.Meta, true)
	}
	return payload
}

// HasLiveActivityTargets reports whether at least one iOS device is subscribed to Live Activity pushes
// or a Hub relay hook is active to forward Live Activity updates upstream.
func (n *Notifier) HasLiveActivityTargets() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	la := n.liveActivity
	hasHook := n.hubLiveUpdate != nil || n.hubExistingLiveUpdate != nil
	n.mu.RUnlock()
	return (la != nil && la.IsActive()) || hasHook
}

// HasFCMLiveEndTargets reports whether at least one Android FCM client/device can receive
// silent Live Updates end-state synchronization pushes.
func (n *Notifier) HasFCMLiveEndTargets() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	if n.cfg.FCMDisabled {
		n.mu.RUnlock()
		return false
	}
	store := n.pushStore
	if store == nil && n.apns != nil {
		store = n.apns.Store()
	}
	var fcmClients []*FCMClient
	for _, s := range n.senders {
		if fc, ok := s.(*FCMClient); ok {
			fcmClients = append(fcmClients, fc)
		}
	}
	n.mu.RUnlock()
	if len(fcmClients) == 0 {
		return false
	}
	if store != nil {
		if store.HasFCMLiveTargets() {
			return true
		}
		if store.HasAnyFCMDevice() {
			return false
		}
	}
	for _, fc := range fcmClients {
		if fc.HasLiveTargets() {
			return true
		}
	}
	return false
}

// HasLiveEndTargets reports whether any Live Activity / Live Updates target (iOS APNs Live Activity,
// Android FCM Live Updates sync, or upstream Hub relay) should receive terminal live-end signals.
func (n *Notifier) HasLiveEndTargets() bool {
	if n == nil {
		return false
	}
	if n.HasLiveActivityTargets() {
		return true
	}
	n.mu.RLock()
	hasEndHook := n.hubLiveEnd != nil
	n.mu.RUnlock()
	return hasEndHook || n.HasFCMLiveEndTargets()
}

// CanActivateDynamically reports whether this Notifier can receive device push registrations
// or external push channel additions at runtime.
func (n *Notifier) CanActivateDynamically() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.apns != nil || n.pushStore != nil || n.webhook != nil || n.hubRelaySender != nil
}

// SetWebAlertSink registers a callback invoked with verified non-silent task alerts
// ("done", "action", "error") for real-time Desktop Web browser notifications.
func (n *Notifier) SetWebAlertSink(fn func(kind, cascadeID, title, body string)) {
	if n == nil {
		return
	}
	n.mu.Lock()
	n.webAlertSink = fn
	n.mu.Unlock()
}

// IsEnabled reports whether notifications are actively configured and ready to send.
func (n *Notifier) IsEnabled() bool {
	if n == nil {
		return false
	}
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.hubRelaySender != nil || n.webAlertSink != nil {
		return true
	}
	if n.cfg.Enabled && len(n.senders) > 0 {
		return true
	}
	if n.pushStore != nil && n.pushStore.HasFCMTargets() && len(n.senders) > 0 {
		return true
	}
	if n.apns != nil && n.apns.HasAlertTargets() {
		return true
	}
	return n.webhook != nil && n.webhook.HasEnabledChannels()
}

// isAppDeepLinkURL reports whether rawURL is a safe app-internal deep link or relative path
// accepted by pushrelay (antigravity://, agy://, multigravity://, or relative "/" not "//").
func isAppDeepLinkURL(rawURL string) bool {
	u := strings.TrimSpace(rawURL)
	if u == "" || len(u) > 512 || strings.ContainsRune(u, '\\') || strings.Contains(u, "..") {
		return false
	}
	for _, r := range u {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	if strings.HasPrefix(u, "/") {
		return !strings.HasPrefix(u, "//")
	}
	lower := strings.ToLower(u)
	return strings.HasPrefix(lower, "antigravity://") ||
		strings.HasPrefix(lower, "agy://") ||
		strings.HasPrefix(lower, "multigravity://")
}

func appendGatewayQueryParam(rawURL, gatewayID string) string {
	rawURL = strings.TrimSpace(rawURL)
	gatewayID = strings.TrimSpace(gatewayID)
	if rawURL == "" || gatewayID == "" || !isAppDeepLinkURL(rawURL) {
		return rawURL
	}
	if strings.Contains(rawURL, "gw=") {
		return rawURL
	}
	if strings.Contains(rawURL, "?") {
		return rawURL + "&gw=" + gatewayID
	}
	return rawURL + "?gw=" + gatewayID
}

func replaceGatewayQueryParam(rawURL, gatewayID string) string {
	rawURL = strings.TrimSpace(rawURL)
	gatewayID = strings.TrimSpace(gatewayID)
	if rawURL == "" || gatewayID == "" || !isAppDeepLinkURL(rawURL) {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return appendGatewayQueryParam(rawURL, gatewayID)
	}
	q := u.Query()
	q.Set("gw", gatewayID)
	u.RawQuery = q.Encode()
	return u.String()
}

// sendToAll dispatches payload to all active notification senders in parallel.
func (n *Notifier) sendToAll(ctx context.Context, payload PushPayload) error {
	return n.sendToAllWithOptions(ctx, payload, sendDispatchOptions{})
}

func (n *Notifier) preparePayloadForDispatch(payload PushPayload) (
	PushPayload,
	[]NotificationSender,
	NotificationSender,
	func(kind, cascadeID, title, body string),
	bool,
) {
	payload.Title = SanitizePushText(payload.Title)
	payload.Subtitle = SanitizePushText(payload.Subtitle)
	payload.Body = SanitizePushText(payload.Body)

	n.mu.RLock()
	gwID := n.gatewayID
	gwName := n.gatewayName
	remoteHostFn := n.remoteHostResolver
	redacted := n.cfg.PushRedact
	webSink := n.webAlertSink
	includeAppSenders := n.cfg.Enabled || (n.pushStore != nil && n.pushStore.HasFCMTargets())
	var fcmSenders []NotificationSender
	if includeAppSenders && len(n.senders) > 0 {
		fcmSenders = append([]NotificationSender(nil), n.senders...)
	}
	var apnsSender *APNsRelayClient
	if n.apns != nil && n.apns.HasAlertTargets() {
		apnsSender = n.apns
	}
	webhook := n.webhook
	relaySender := n.hubRelaySender
	n.mu.RUnlock()

	if payload.GatewayID == "" {
		payload.GatewayID = gwID
	}
	if redacted {
		payload.GatewayName = ""
		payload.RemoteHost = ""
		payload.Subtitle = ""
		payload.LocalizeSubtitle = nil
	} else {
		if payload.RemoteHost == "" && remoteHostFn != nil && payload.CascadeID != "" {
			payload.RemoteHost = strings.TrimSpace(remoteHostFn(payload.CascadeID))
		}
		if payload.RemoteHost != "" {
			payload.GatewayName = payload.RemoteHost
		} else if payload.GatewayName == "" {
			payload.GatewayName = gwName
		}
	}
	if payload.Meta != nil {
		payload.Meta = sanitizePushMeta(payload.Meta, redacted)
	}
	if payload.GatewayID != "" && payload.URL != "" {
		payload.URL = appendGatewayQueryParam(payload.URL, payload.GatewayID)
	}

	externalMatchesPayload := webhook != nil && webhook.HasEnabledChannelForPayload(payload)
	muteAppPush := externalMatchesPayload &&
		!payload.Silent &&
		n.AlertPreferences().MuteAppPushWhenExternalActive

	mobileSenders := make([]NotificationSender, 0, len(fcmSenders)+2)
	if !muteAppPush {
		mobileSenders = append(mobileSenders, fcmSenders...)
		if apnsSender != nil {
			mobileSenders = append(mobileSenders, apnsSender)
		}
	}
	if externalMatchesPayload {
		mobileSenders = append(mobileSenders, webhook)
	}
	appPushMuted := muteAppPush && (len(fcmSenders) > 0 || apnsSender != nil)
	return payload, mobileSenders, relaySender, webSink, appPushMuted
}

func emitWebAlertIfNeeded(webSink func(kind, cascadeID, title, body string), payload PushPayload) {
	if webSink == nil || payload.Silent {
		return
	}
	var webKind string
	switch payload.Category {
	case "antigravity_complete", "antigravity_auto_compact":
		webKind = "done"
	case "antigravity_action", "antigravity_action_high", "antigravity_action_review", "antigravity_action_question", "antigravity_proceed":
		webKind = "action"
	case "antigravity_error", "antigravity_stall", "task_stall_alert":
		webKind = "error"
	}
	if webKind != "" {
		webSink(webKind, payload.CascadeID, payload.Title, payload.Body)
	}
}

func (n *Notifier) dispatchSideChannelsOnly(ctx context.Context, payload PushPayload) {
	prepared, _, relaySender, webSink, _ := n.preparePayloadForDispatch(payload)
	if quietSuppressed, _ := n.shouldSuppressForQuietHours(prepared); !quietSuppressed {
		emitWebAlertIfNeeded(webSink, prepared)
	}
	if relaySender != nil {
		if err := relaySender.Send(ctx, prepared); err != nil {
			slog.Warn("[Notifier] Hub relay forward failed during deferred approval", "cascade_id", shortID(prepared.CascadeID), "err", err)
		}
	}
}

func (n *Notifier) sendToAllWithOptions(ctx context.Context, payload PushPayload, opts sendDispatchOptions) error {
	payload, mobileSenders, relaySender, webSink, appPushMuted := n.preparePayloadForDispatch(payload)

	quietSuppressed, quietReason := n.shouldSuppressForQuietHours(payload)
	if !opts.skipSideChannels && !quietSuppressed {
		emitWebAlertIfNeeded(webSink, payload)
	}

	if len(mobileSenders) == 0 && (relaySender == nil || opts.skipSideChannels) {
		if !opts.skipSideChannels && webSink != nil {
			return nil
		}
		// If external webhook channels are configured but intentionally filtered out this event
		// (and no APNs/FCM senders are active), treat as a filtered no-op instead of an error.
		n.mu.RLock()
		wh := n.webhook
		n.mu.RUnlock()
		if wh != nil && wh.HasEnabledChannels() {
			return nil
		}
		return fmt.Errorf("no notification senders configured")
	}

	// Only suppress direct mobile/external push senders when Quiet Hours or desktop-active mute applies;
	// keep Hub relay forwarding intact so upstream Hub web sinks and cluster policies still evaluate centrally.
	localSenders := make([]NotificationSender, 0, len(mobileSenders))
	if len(mobileSenders) > 0 {
		if quietSuppressed {
			slog.Info(
				"[Notifier] 🌙 Quiet hours active; suppressed push",
				"category", payload.Category,
				"reason", quietReason,
				"cascade_id", shortID(payload.CascadeID),
			)
		} else if !opts.skipDesktopMute {
			if suppressed, idle, thresholdSec := n.shouldSuppressForDesktopActive(payload, opts.forwardedFromNode); suppressed {
				slog.Info(
					"[Notifier] 🔇 Desktop active; suppressed mobile push",
					"category", payload.Category,
					"cascade_id", payload.CascadeID,
					"idle_s", int(idle.Seconds()),
					"threshold_s", thresholdSec,
				)
			} else {
				if appPushMuted {
					slog.Info(
						"[Notifier] 🔕 External push channel active for event; muted App native push (APNs/FCM)",
						"category", payload.Category,
						"event_group", eventGroupForPayload(payload),
						"cascade_id", shortID(payload.CascadeID),
					)
				}
				localSenders = append(localSenders, mobileSenders...)
			}
		} else {
			if appPushMuted {
				slog.Info(
					"[Notifier] 🔕 External push channel active for event; muted App native push (APNs/FCM)",
					"category", payload.Category,
					"event_group", eventGroupForPayload(payload),
					"cascade_id", shortID(payload.CascadeID),
				)
			}
			localSenders = append(localSenders, mobileSenders...)
		}
	}

	includeRelay := relaySender != nil && !opts.skipSideChannels
	totalAttempted := len(localSenders)
	if includeRelay {
		totalAttempted++
	}
	if totalAttempted == 0 {
		return nil
	}

	// For non-silent pushes with both local senders and a Hub relay, dispatch local senders first
	// with a delivery recorder so the Hub receives SHA-256 fingerprints of already-delivered
	// devices/webhooks and skips duplicate notifications to phones paired with both Node and Hub.
	if includeRelay && len(localSenders) > 0 && !payload.Silent {
		localCtx, recorder := WithDeliveredTargetRecorder(ctx)
		var wg sync.WaitGroup
		errCh := make(chan error, len(localSenders))
		for _, s := range localSenders {
			wg.Add(1)
			go func(sender NotificationSender) {
				defer wg.Done()
				if err := sender.Send(localCtx, payload); err != nil {
					errCh <- err
				}
			}(s)
		}
		wg.Wait()
		close(errCh)

		var errs []error
		for err := range errCh {
			errs = append(errs, err)
		}

		hubPayload := payload
		hubPayload.SkipTargetHashes = mergeTargetHashes(payload.SkipTargetHashes, recorder.Hashes())
		if err := relaySender.Send(ctx, hubPayload); err != nil {
			errs = append(errs, err)
		}

		if len(errs) > 0 && len(errs) == totalAttempted {
			return fmt.Errorf("all notification senders failed: %w", errs[0])
		}
		return nil
	}

	dispatchSenders := make([]NotificationSender, 0, totalAttempted)
	dispatchSenders = append(dispatchSenders, localSenders...)
	if includeRelay {
		dispatchSenders = append(dispatchSenders, relaySender)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, len(dispatchSenders))

	for _, s := range dispatchSenders {
		wg.Add(1)
		go func(sender NotificationSender) {
			defer wg.Done()
			if err := sender.Send(ctx, payload); err != nil {
				errCh <- err
			}
		}(s)
	}

	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}

	if len(errs) > 0 && len(errs) == len(dispatchSenders) {
		return fmt.Errorf("all notification senders failed: %w", errs[0])
	}
	return nil
}

// Dedup returns the deduplication cache.
func (n *Notifier) Dedup() *DedupCache {
	return n.dedup
}

// NotifyAction sends a high-priority alert when the agent requires user permission or answers.
// pendingInteractionResourceFingerprint returns a short, privacy-safe SHA-256 hex digest
// identifying the permission/action resource within a step so consecutive approval prompts
// on the same StepIndex targeting different resources (e.g. different files, commands, or MCP
// tools, matching Antigravity CLI 1.6.0+ notification keying) get distinct approval & dedup keys.
// Returns "" when no resource-identifying fields are populated so bare legacy keys remain unchanged.
func pendingInteractionResourceFingerprint(pi *proxy.PendingInteraction) string {
	if pi == nil {
		return ""
	}
	srcCascade := strings.TrimSpace(pi.SourceCascadeID)
	action := strings.TrimSpace(pi.Action)
	target := strings.TrimSpace(pi.Target)
	toolArgs := strings.TrimSpace(pi.ToolArguments)
	desc := ""
	if action == "" && target == "" && toolArgs == "" {
		if pi.WorkflowApproval != nil {
			if sp := strings.TrimSpace(pi.WorkflowApproval.ScriptPath); sp != "" {
				target = sp
			} else {
				desc = strings.TrimSpace(pi.WorkflowApproval.Description)
			}
		}
		if target == "" && desc == "" {
			desc = strings.TrimSpace(pi.Description)
		}
		if target == "" && desc == "" && pi.Type == "ask_question" {
			if len(pi.Questions) > 0 {
				desc = strings.TrimSpace(pi.Questions[0].Question)
			} else {
				desc = strings.TrimSpace(pi.Title)
			}
		}
	}
	if srcCascade == "" && action == "" && target == "" && toolArgs == "" && desc == "" {
		return ""
	}
	h := sha256.New()
	if srcCascade != "" {
		_, _ = h.Write([]byte(srcCascade))
		_, _ = h.Write([]byte{0})
	}
	_, _ = h.Write([]byte(action))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(target))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(toolArgs))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(desc))
	return hex.EncodeToString(h.Sum(nil)[:6])
}

func pendingInteractionApprovalKey(pi *proxy.PendingInteraction) string {
	if pi == nil {
		return ""
	}
	base := fmt.Sprintf("pi:%d:%s", pi.StepIndex, pi.Type)
	if fp := pendingInteractionResourceFingerprint(pi); fp != "" {
		return base + ":" + fp
	}
	return base
}

func pendingInteractionDedupKey(cascadeID string, pi *proxy.PendingInteraction) string {
	if pi == nil {
		return ""
	}
	base := fmt.Sprintf("action:%s:%d:%s", cascadeID, pi.StepIndex, pi.Type)
	if fp := pendingInteractionResourceFingerprint(pi); fp != "" {
		return base + ":" + fp
	}
	return base
}

func (n *Notifier) NotifyAction(cascadeID, title string, pi *proxy.PendingInteraction) error {
	if !n.IsEnabled() || !n.AlertPreferences().TaskApproval || pi == nil || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := pendingInteractionDedupKey(cascadeID, pi)
	approvalKey := pendingInteractionApprovalKey(pi)
	if n.dedup.IsNotified(dedupKey, 2*time.Hour) || n.isApprovalDeferred(dedupKey) {
		return nil
	}

	piCopy := *pi
	if pi.WorkflowApproval != nil {
		wa := *pi.WorkflowApproval
		piCopy.WorkflowApproval = &wa
	}
	if pi.ApprovalPreview != nil {
		ap := *pi.ApprovalPreview
		piCopy.ApprovalPreview = &ap
	}
	cleanSessionTitle := SanitizePushText(title)
	isHighRisk := piCopy.ApprovalPreview != nil && piCopy.ApprovalPreview.RiskLevel == "high" && piCopy.Type != "ask_question"
	redacted := n.Redacted()
	buildActionCopy := func(lang string) (string, string) {
		nt := msgTitleApprovalFor(lang)
		var nb string
		redactedKind := piCopy.Type
		switch piCopy.Type {
		case "workflow_approval":
			nt = msgTitleWorkflowApprovalFor(lang)
			if !redacted {
				if piCopy.WorkflowApproval != nil && piCopy.WorkflowApproval.Description != "" {
					nb = msgBodyWorkflowDescFor(lang, truncateString(SanitizePushText(piCopy.WorkflowApproval.Description), 90))
				} else {
					nb = msgBodyWorkflowTitleFor(lang, truncateString(SanitizePushText(piCopy.Title), 90))
				}
			}
		case "permission":
			actionLower := strings.ToLower(piCopy.Action)
			if strings.Contains(actionLower, "command") || strings.Contains(actionLower, "run") {
				redactedKind = "command"
				if !redacted {
					nb = msgBodyCommandFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
				}
			} else if strings.Contains(actionLower, "write") || strings.Contains(actionLower, "edit") {
				redactedKind = "file"
				if !redacted {
					nb = msgBodyWriteFileFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
				}
			} else if strings.Contains(actionLower, "read") {
				redactedKind = "file"
				if !redacted {
					nb = msgBodyReadFileFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
				}
			} else if !redacted {
				if piCopy.Description != "" {
					nb = msgBodyApprovalFor(lang, truncateString(SanitizePushText(piCopy.Description), 90))
				} else {
					nb = msgBodyGenericActionFor(lang, SanitizePushText(piCopy.Action), truncateString(SanitizePushText(piCopy.Target), 90))
				}
			}
		case "ask_question":
			nt = msgTitleQuestionFor(lang)
			if !redacted {
				nb = msgBodyQuestionFor(lang, truncateString(SanitizePushText(piCopy.Title), 90))
			}
		case "run_command", "send_command_input":
			nt = msgTitleRunCommandFor(lang)
			if !redacted {
				if strings.TrimSpace(piCopy.Target) != "" {
					nb = msgBodyCommandFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
				} else {
					nb = msgBodyWaitingFor(lang, truncateString(SanitizePushText(piCopy.Title), 90))
				}
			}
		case "file_permission":
			nt = msgTitleFileAccessFor(lang)
			if !redacted {
				nb = msgBodyAccessFileFor(lang, truncateString(SanitizePushText(piCopy.Target), 90))
			}
		default:
			if !redacted {
				nb = msgBodyWaitingFor(lang, truncateString(SanitizePushText(piCopy.Title), 90))
			}
		}
		if isHighRisk {
			nt = msgTitleHighRiskApprovalFor(lang)
		}
		if redacted {
			return nt, msgRedactedActionBodyFor(lang, redactedKind, isHighRisk)
		}
		if cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
			nb = formatSessionPrefixFor(lang, truncateString(cleanSessionTitle, 60), nb)
		}
		return nt, nb
	}

	requiresReview := requiresInAppReviewInteraction(&piCopy)
	category := "antigravity_action"
	if isHighRisk {
		category = "antigravity_action_high"
	} else if isQuickReplyAskQuestionInteraction(&piCopy, redacted) {
		// Single-question ask_question (non-redacted) exposes an authenticated lock-screen
		// text-reply action alongside "Review in App", with zero Allow/Deny buttons.
		category = "antigravity_action_question"
	} else if requiresReview {
		// Multi-question ask_question, workflow script reviews, elicitations, and redacted
		// questions must open the app and never expose lock-screen Allow/Deny or text inputs.
		category = "antigravity_action_review"
	} else if redacted {
		category = "antigravity_action_high"
	}
	notifTitle, notifBody := buildActionCopy("")

	eventType := strings.TrimSpace(piCopy.Type)
	if eventType == "" {
		eventType = "action"
	}
	actionLabel := eventType
	var cmdOrTarget string
	switch piCopy.Type {
	case "workflow_approval":
		actionLabel = "workflow_approval"
		if piCopy.WorkflowApproval != nil && strings.TrimSpace(piCopy.WorkflowApproval.Description) != "" {
			cmdOrTarget = piCopy.WorkflowApproval.Description
		} else if piCopy.WorkflowApproval != nil && strings.TrimSpace(piCopy.WorkflowApproval.ScriptPath) != "" {
			cmdOrTarget = piCopy.WorkflowApproval.ScriptPath
		} else {
			cmdOrTarget = piCopy.Title
		}
	case "permission":
		actionLower := strings.ToLower(piCopy.Action)
		if strings.Contains(actionLower, "command") || strings.Contains(actionLower, "run") {
			actionLabel = "run_command"
			cmdOrTarget = piCopy.Target
		} else if strings.Contains(actionLower, "write") || strings.Contains(actionLower, "edit") {
			actionLabel = "write_file"
			cmdOrTarget = piCopy.Target
		} else if strings.Contains(actionLower, "read") {
			actionLabel = "read_file"
			cmdOrTarget = piCopy.Target
		} else {
			if strings.TrimSpace(piCopy.Action) != "" {
				actionLabel = strings.TrimSpace(piCopy.Action)
			}
			if strings.TrimSpace(piCopy.Target) != "" {
				cmdOrTarget = piCopy.Target
			} else {
				cmdOrTarget = piCopy.Description
			}
		}
	case "ask_question":
		actionLabel = "ask_question"
		cmdOrTarget = piCopy.Title
	case "run_command":
		actionLabel = "run_command"
		cmdOrTarget = piCopy.Target
	case "file_permission":
		actionLabel = "file_permission"
		cmdOrTarget = piCopy.Target
	default:
		if strings.TrimSpace(piCopy.Action) != "" {
			actionLabel = strings.TrimSpace(piCopy.Action)
		}
		if strings.TrimSpace(piCopy.Target) != "" {
			cmdOrTarget = piCopy.Target
		} else {
			cmdOrTarget = piCopy.Title
		}
	}
	if strings.TrimSpace(cmdOrTarget) == "" && piCopy.ApprovalPreview != nil && strings.TrimSpace(piCopy.ApprovalPreview.DisplayPath) != "" {
		cmdOrTarget = piCopy.ApprovalPreview.DisplayPath
	}
	var riskLevel string
	var riskReasons []string
	if piCopy.ApprovalPreview != nil {
		riskLevel = strings.ToLower(strings.TrimSpace(piCopy.ApprovalPreview.RiskLevel))
		if len(piCopy.ApprovalPreview.RiskReasons) > 0 {
			riskReasons = append([]string(nil), piCopy.ApprovalPreview.RiskReasons...)
		}
	}
	metaSession := ""
	if cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
		metaSession = truncateString(cleanSessionTitle, 80)
	}
	actionMeta := sanitizePushMeta(&PushMeta{
		EventType:       eventType,
		SessionTitle:    metaSession,
		ActionLabel:     actionLabel,
		CommandOrTarget: truncateString(strings.TrimSpace(cmdOrTarget), 240),
		RiskLevel:       riskLevel,
		RiskReasons:     riskReasons,
	}, redacted)

	actionURL := fmt.Sprintf("antigravity://cascade/%s?action=review", cascadeID)
	if piCopy.StepIndex >= 0 {
		actionURL = fmt.Sprintf("antigravity://cascade/%s?action=review&step=%d", cascadeID, piCopy.StepIndex)
	}

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       actionURL,
		Level:     "timeSensitive",
		Sound:     n.cfg.SoundAction,
		Category:  category,
		CascadeID: cascadeID,
		Meta:      actionMeta,
		Localize:  buildActionCopy,
	}

	return n.dispatchApprovalPush(dedupKey, cascadeID, approvalKey, payload)
}

// NotifyProceed sends an alert when an implementation plan has completed and waits for Proceed.
func (n *Notifier) NotifyProceed(cascadeID, title string, totalSteps int) error {
	if !n.IsEnabled() || !n.AlertPreferences().TaskApproval || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("proceed:%s:%d", cascadeID, totalSteps)
	approvalKey := fmt.Sprintf("proceed:%d", totalSteps)
	if n.dedup.IsNotified(dedupKey, 2*time.Hour) || n.isApprovalDeferred(dedupKey) {
		return nil
	}

	redacted := n.Redacted()
	buildProceedCopy := func(lang string) (string, string) {
		if redacted {
			return msgTitleProceedFor(lang), msgRedactedProceedBodyFor(lang, totalSteps)
		}
		displayTitle := title
		if displayTitle == "" || displayTitle == MsgUntitledSession {
			displayTitle = msgDefaultPlanFor(lang)
		}
		return msgTitleProceedFor(lang), msgBodyProceedFor(lang, displayTitle)
	}
	notifTitle, notifBody := buildProceedCopy("")
	proceedSession := ""
	if clean := SanitizePushText(strings.TrimSpace(title)); clean != "" && clean != MsgUntitledSession {
		proceedSession = truncateString(clean, 80)
	}

	category := "antigravity_proceed"
	if redacted {
		category = "antigravity_action_high"
	}

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     n.cfg.SoundAction,
		Category:  category,
		CascadeID: cascadeID,
		Meta: sanitizePushMeta(&PushMeta{
			EventType:    "proceed",
			SessionTitle: proceedSession,
			ActionLabel:  "proceed",
			TotalSteps:   totalSteps,
		}, redacted),
		Localize: buildProceedCopy,
	}

	return n.dispatchApprovalPush(dedupKey, cascadeID, approvalKey, payload)
}

// NotifyDismissApproval sends a silent background push instructing paired mobile clients
// to clear already-delivered approval/proceed banners for cascadeID after resolution on desktop or another device.
func (n *Notifier) NotifyDismissApproval(cascadeID, dismissKey string) error {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return nil
	}
	_, skipSilentPush := n.cancelDeferredApprovalsForCascade(cascadeID, dismissKey)
	n.clearEscalatedApproval(cascadeID)
	if !n.IsEnabled() {
		return nil
	}

	keySuffix := strings.TrimSpace(dismissKey)
	if keySuffix == "" {
		keySuffix = "latest"
	}
	dedupKey := fmt.Sprintf("dismiss:%s:%s", cascadeID, keySuffix)

	payload := PushPayload{
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Category:  "dismiss_approval",
		CascadeID: cascadeID,
		Silent:    true,
		Action:    "dismiss_approval",
	}

	if skipSilentPush {
		// Even when local mobile approval push was deferred and never sent, forward
		// dismiss_approval upstream to any attached Hub relay because the Hub received
		// the approval immediately via dispatchSideChannelsOnly.
		n.mu.RLock()
		hasHubRelay := n.hubRelaySender != nil
		n.mu.RUnlock()
		if !hasHubRelay {
			return nil
		}
		if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
			return nil
		}
		n.dispatchSideChannelsOnly(context.Background(), payload)
		return nil
	}

	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyCompleted sends a notification when a cascade completes all steps successfully.
func (n *Notifier) NotifyCompleted(cascadeID, title string, totalSteps int) error {
	return n.NotifyCompletedWithPreview(cascadeID, title, totalSteps, "")
}

// NotifyCompletedWithPreview sends a completion notification. When opt-in rich completion
// previews (MGY_PUSH_RICH_COMPLETION=1) are enabled and strict redaction (MGY_PUSH_REDACT)
// is not active, the notification uses the sanitized task title as Title, localized completion
// status + step count as Subtitle, and a cleaned plain-text snippet of the final agent reply as Body.
func (n *Notifier) NotifyCompletedWithPreview(cascadeID, title string, totalSteps int, replyPreview string) error {
	return n.notifyCompletedWithPreview(cascadeID, title, totalSteps, replyPreview, false)
}

func (n *Notifier) notifyCompletedWithPreview(cascadeID, title string, totalSteps int, replyPreview string, previewAlreadyCleaned bool) error {
	if !n.IsEnabled() || !n.AlertPreferences().TaskCompletion || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("done:%s:%d", cascadeID, totalSteps)
	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	redacted := n.Redacted()
	rich := n.RichCompletionEnabled() && !redacted

	var (
		buildCompletedCopy     func(lang string) (string, string)
		buildCompletedSubtitle func(lang string) string
	)
	if rich {
		cleanPreview := ""
		if previewAlreadyCleaned {
			cleanPreview = truncateString(strings.TrimSpace(SanitizePushText(replyPreview)), maxCompletionPreviewRunes)
		} else {
			cleanPreview = stripMarkdownForPush(replyPreview)
		}
		cleanTitle := strings.TrimSpace(SanitizePushText(title))
		buildCompletedCopy = func(lang string) (string, string) {
			nt := cleanTitle
			if nt == "" || nt == MsgUntitledSession {
				nt = msgRichCompletedFallbackTitleFor(lang)
			}
			nb := cleanPreview
			if nb == "" {
				nb = msgRedactedCompletedBodyFor(lang, totalSteps)
			}
			return nt, nb
		}
		buildCompletedSubtitle = func(lang string) string {
			return msgRichCompletedSubtitleFor(lang, totalSteps)
		}
	} else {
		buildCompletedCopy = func(lang string) (string, string) {
			if redacted {
				return msgTitleCompletedFor(lang), msgRedactedCompletedBodyFor(lang, totalSteps)
			}
			displayTitle := title
			if displayTitle == "" || displayTitle == MsgUntitledSession {
				displayTitle = msgDefaultTaskFor(lang)
			}
			return msgTitleCompletedFor(lang), msgBodyCompletedFor(lang, displayTitle, totalSteps)
		}
	}

	notifTitle, notifBody := buildCompletedCopy("")
	notifSubtitle := ""
	if buildCompletedSubtitle != nil {
		notifSubtitle = buildCompletedSubtitle("")
	}
	completedSession := ""
	if clean := SanitizePushText(strings.TrimSpace(title)); clean != "" && clean != MsgUntitledSession {
		completedSession = truncateString(clean, 80)
	}

	payload := PushPayload{
		Title:     notifTitle,
		Subtitle:  notifSubtitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "active",
		Sound:     n.cfg.SoundComplete,
		Category:  "antigravity_complete",
		CascadeID: cascadeID,
		Meta: sanitizePushMeta(&PushMeta{
			EventType:    "complete",
			SessionTitle: completedSession,
			ActionLabel:  "complete",
			TotalSteps:   totalSteps,
		}, redacted),
		Localize:         buildCompletedCopy,
		LocalizeSubtitle: buildCompletedSubtitle,
	}

	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyFailed sends a notification when a cascade fails or terminates abnormally.
func (n *Notifier) NotifyFailed(cascadeID, title string, totalSteps int) error {
	if !n.IsEnabled() || !n.AlertPreferences().TaskError || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("fail:%s:%d", cascadeID, totalSteps)
	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	redacted := n.Redacted()
	buildFailedCopy := func(lang string) (string, string) {
		if redacted {
			return msgTitleFailedFor(lang), msgRedactedFailedBodyFor(lang)
		}
		displayTitle := title
		if displayTitle == "" || displayTitle == MsgUntitledSession {
			displayTitle = msgDefaultTaskFor(lang)
		}
		return msgTitleFailedFor(lang), msgBodyFailedFor(lang, displayTitle)
	}
	notifTitle, notifBody := buildFailedCopy("")
	failedSession := ""
	if clean := SanitizePushText(strings.TrimSpace(title)); clean != "" && clean != MsgUntitledSession {
		failedSession = truncateString(clean, 80)
	}

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     "failure",
		Category:  "antigravity_error",
		CascadeID: cascadeID,
		Meta: sanitizePushMeta(&PushMeta{
			EventType:    "error",
			SessionTitle: failedSession,
			ActionLabel:  "error",
			TotalSteps:   totalSteps,
		}, redacted),
		Localize: buildFailedCopy,
	}

	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// OnScheduledPromptError implements proxy.ScheduledPromptErrorSink to deliver a single
// deduplicated push alert when a gateway-scheduled prompt is missed or fails to dispatch.
func (n *Notifier) OnScheduledPromptError(cascadeID, title, itemID, errorKind, errorCode, errorMessage string, deliverAtMs int64) {
	if !n.IsEnabled() || !n.AlertPreferences().TaskError || proxy.IsCascadeMuted(cascadeID) {
		return
	}
	dedupKey := fmt.Sprintf("sched_err:%s:%s:%s", cascadeID, itemID, errorKind)
	if !n.dedup.TryNotify(dedupKey, 24*time.Hour) {
		return
	}

	redacted := n.Redacted()
	clock := ""
	if deliverAtMs > 0 {
		clock = time.UnixMilli(deliverAtMs).Local().Format("15:04")
	}
	buildCopy := func(lang string) (string, string) {
		if redacted {
			return msgTitleFailedFor(lang), msgRedactedFailedBodyFor(lang)
		}
		norm := i18n.ResolveLang(lang)
		displayTitle := strings.TrimSpace(title)
		if displayTitle == "" || displayTitle == MsgUntitledSession {
			displayTitle = msgDefaultTaskFor(lang)
		}
		var heading string
		if errorKind == proxy.ScheduledStatusMissed {
			switch norm {
			case i18n.LangZh:
				heading = "定时发送已错过"
			case i18n.LangZhHant:
				heading = "定時發送已錯過"
			case i18n.LangJa:
				heading = "予約送信が未実行です"
			case i18n.LangKo:
				heading = "예약 전송을 놓쳤습니다"
			default:
				heading = "Scheduled Prompt Missed"
			}
		} else {
			switch norm {
			case i18n.LangZh:
				heading = "定时发送失败"
			case i18n.LangZhHant:
				heading = "定時發送失敗"
			case i18n.LangJa:
				heading = "予約送信に失敗しました"
			case i18n.LangKo:
				heading = "예약 전송 실패"
			default:
				heading = "Scheduled Prompt Failed"
			}
		}
		body := strings.TrimSpace(errorMessage)
		if body == "" {
			if clock != "" {
				body = fmt.Sprintf("%s (%s)", displayTitle, clock)
			} else {
				body = displayTitle
			}
		} else if !strings.Contains(body, displayTitle) {
			body = fmt.Sprintf("%s · %s", displayTitle, body)
		}
		return heading, body
	}

	notifTitle, notifBody := buildCopy("")
	sessionTitle := ""
	if clean := SanitizePushText(strings.TrimSpace(title)); clean != "" && clean != MsgUntitledSession {
		sessionTitle = truncateString(clean, 80)
	}
	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     "failure",
		Category:  "antigravity_error",
		CascadeID: cascadeID,
		Meta: sanitizePushMeta(&PushMeta{
			EventType:    "error",
			SessionTitle: sessionTitle,
			ActionLabel:  errorKind,
		}, redacted),
		Localize: buildCopy,
	}
	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
	}
}

// NotifyCockpitAlert sends a notification when Cockpit Tools fails to respond after launch retries.
func (n *Notifier) NotifyCockpitAlert(title, message string) error {
	rawTitle, rawMessage := title, message
	return n.notifyCockpitAlert("offline", func(lang string, redacted bool) (string, string) {
		if redacted {
			return msgTitleCockpitOfflineFor(lang), msgRedactedCockpitBodyFor(lang)
		}
		t := rawTitle
		if t == "" {
			t = msgTitleCockpitOfflineFor(lang)
		}
		m := rawMessage
		if m == "" {
			m = msgBodyCockpitOfflineFor(lang)
		}
		return t, m
	})
}

// NotifyCockpitStatus sends a per-device localized notification when Cockpit Tools is offline or timing out.
func (n *Notifier) NotifyCockpitStatus(port int, timedOut bool) error {
	if port <= 0 {
		port = 18081
	}
	actionLabel := "offline"
	if timedOut {
		actionLabel = "timeout"
	}
	return n.notifyCockpitAlert(actionLabel, func(lang string, redacted bool) (string, string) {
		if redacted {
			if timedOut {
				return msgTitleCockpitTimeoutFor(lang), msgRedactedCockpitBodyFor(lang)
			}
			return msgTitleCockpitOfflineFor(lang), msgRedactedCockpitBodyFor(lang)
		}
		if timedOut {
			return msgTitleCockpitTimeoutFor(lang), msgBodyCockpitTimeoutPortFor(lang, port)
		}
		return msgTitleCockpitOfflineFor(lang), msgBodyCockpitOfflinePortFor(lang, port)
	})
}

func (n *Notifier) notifyCockpitAlert(actionLabel string, build func(lang string, redacted bool) (string, string)) error {
	if !n.IsEnabled() {
		return nil
	}

	dedupKey := "cockpit:offline"
	if !n.dedup.TryNotify(dedupKey, 1*time.Hour) {
		return nil
	}

	redacted := n.Redacted()
	buildCockpitCopy := func(lang string) (string, string) {
		return build(lang, redacted)
	}
	notifTitle, notifBody := buildCockpitCopy("")

	payload := PushPayload{
		Title:    notifTitle,
		Body:     notifBody,
		Icon:     n.cfg.IconURL,
		Group:    n.cfg.Group,
		Level:    "timeSensitive",
		Sound:    "failure",
		Category: "cockpit_alert",
		Meta: sanitizePushMeta(&PushMeta{
			EventType:   "cockpit",
			ActionLabel: actionLabel,
		}, redacted),
		Localize: buildCockpitCopy,
	}

	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyQuotaAlert pushes a low-quota alert. key identifies the (account, reset cycle) so a flaky sender retry
// cannot double-send; the alerter itself already guarantees one push per level per cycle.
func (n *Notifier) NotifyQuotaAlert(key, title, body string, critical bool) error {
	level := "warn"
	if critical {
		level = "critical"
	}
	return n.notifyQuotaAlertWithLevel(level, key, title, body, critical, nil)
}

func (n *Notifier) notifyQuotaAlert(key, title, body string, critical bool, localize func(lang string) (string, string)) error {
	level := "warn"
	if critical {
		level = "critical"
	}
	return n.notifyQuotaAlertWithLevel(level, key, title, body, critical, localize)
}

func (n *Notifier) notifyQuotaAlertWithLevel(level, key, title, body string, critical bool, localize func(lang string) (string, string)) error {
	if !n.IsEnabled() {
		return nil
	}
	dedupKey := "quota:" + key
	if critical {
		dedupKey += ":critical"
	}
	if !n.dedup.TryNotify(dedupKey, 6*time.Hour) {
		return nil
	}
	redacted := n.Redacted()
	normLevel := strings.ToLower(strings.TrimSpace(level))
	if normLevel == "" {
		if critical {
			normLevel = "critical"
		} else {
			normLevel = "warn"
		}
	}
	if redacted {
		title, body = msgRedactedQuotaCopyFor("", normLevel)
		localize = func(lang string) (string, string) {
			return msgRedactedQuotaCopyFor(lang, normLevel)
		}
	}

	payload := PushPayload{
		Title:    title,
		Body:     body,
		Icon:     n.cfg.IconURL,
		Group:    n.cfg.Group,
		URL:      "antigravity://quota",
		Level:    "active",
		Category: "quota_alert",
		Meta: sanitizePushMeta(&PushMeta{
			EventType:   "quota",
			ActionLabel: "quota",
			QuotaLevel:  normLevel,
		}, redacted),
		Localize: localize,
	}
	if critical {
		// 紧急一档：时效性通知 + 告警音，能穿透专注模式（但不用 critical，那会无视静音开关）
		payload.Level = "timeSensitive"
		payload.Sound = n.cfg.SoundAction
	}
	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyQuotaAlertWithLevel filters a quota alert against user-configured category preferences
// ("warn"/"critical" -> quota_low, "bonus_reset" -> quota_bonus_reset, "anomaly" -> quota_anomaly).
func (n *Notifier) NotifyQuotaAlertWithLevel(level, key, title, body string) error {
	return n.NotifyQuotaAlertLocalized(level, key, title, body, nil)
}

// NotifyQuotaAlertLocalized behaves like NotifyQuotaAlertWithLevel and optionally localizes title/body per recipient device.
func (n *Notifier) NotifyQuotaAlertLocalized(level, key, title, body string, localize func(lang string) (string, string)) error {
	prefs := n.AlertPreferences()
	normLevel := strings.ToLower(strings.TrimSpace(level))
	switch normLevel {
	case "bonus_reset":
		if !prefs.QuotaBonusReset {
			return nil
		}
	case "anomaly":
		if !prefs.QuotaAnomaly {
			return nil
		}
	default:
		if !prefs.QuotaLow {
			return nil
		}
	}
	return n.notifyQuotaAlertWithLevel(normLevel, key, title, body, normLevel == "critical", localize)
}

func pickModelName(details *proxy.TrajectoryDetails, meter *proxy.ContextMeterItem) string {
	if meter != nil && strings.TrimSpace(meter.ModelName) != "" {
		return strings.TrimSpace(meter.ModelName)
	}
	if details != nil {
		for _, candidate := range []string{details.ActiveModelName, details.ModelDisplayName, details.ActiveModel} {
			if s := strings.TrimSpace(candidate); s != "" {
				return s
			}
		}
	}
	return ""
}

func buildCacheMissObservation(
	cascadeID, title, model, source string,
	stepCount int,
	meter *proxy.ContextMeterItem,
	now time.Time,
) CacheMissObservation {
	obs := CacheMissObservation{
		CascadeID:    strings.TrimSpace(cascadeID),
		SessionTitle: title,
		Model:        model,
		Source:       source,
		StepCount:    stepCount,
		Now:          now,
	}
	if meter != nil {
		obs.Streak = meter.CacheMissStreak
		obs.MissTokens = meter.CacheMissTokens
		obs.UsedTokens = meter.UsedTokens
		obs.MaxTokens = meter.MaxTokens
		obs.ContextPct = meter.Percentage
		obs.InputTokens = meter.InputTokens
		obs.CacheReadTokens = meter.CacheReadTokens
		obs.TTFTSeconds = meter.TimeToFirstToken
		if meter.CacheHitRate != nil {
			hr := *meter.CacheHitRate
			obs.CacheHitRate = &hr
		}
	}
	return obs
}

// ObserveCacheMiss feeds a real-time prompt-cache telemetry sample into the shadow auditor.
// In default "shadow" mode, it records triggers, peak miss metrics, and self-recovery outcomes
// to background storage & the Private Docs report without sending any user-facing push notification.
// In explicit "live" mode (CACHE_MISS_ALERT_MODE=live), it also dispatches deduplicated push alerts.
func (n *Notifier) ObserveCacheMiss(obs CacheMissObservation) error {
	if n == nil {
		return nil
	}
	obs.CascadeID = strings.TrimSpace(obs.CascadeID)
	mode := CacheMissAlertMode()
	if mode == CacheMissModeOff || obs.CascadeID == "" {
		return nil
	}
	if mode == CacheMissModeLive && !n.AlertPreferences().CacheMiss {
		return nil
	}
	obs.Mode = mode

	if aud := n.CacheMissAuditor(); aud != nil {
		isNew, wouldNotify := aud.Observe(obs)
		if isNew && mode == CacheMissModeShadow {
			slog.Info("[CacheMissShadow] 🕵️ 影子审计命中（仅后台记录，不向用户推送）",
				"cascade", shortID(obs.CascadeID),
				"title", truncateString(SanitizePushText(obs.SessionTitle), 40),
				"model", normalizeAuditModel(obs.Model),
				"streak", obs.Streak,
				"miss_tokens", formatCompactTokens(obs.MissTokens),
				"would_have_notified", wouldNotify,
				"report", aud.ReportPath(),
			)
		}
	}

	if mode != CacheMissModeLive {
		return nil
	}
	if obs.Streak < cacheMissAlertMinStreak || obs.MissTokens < cacheMissAlertMinTokens {
		return nil
	}
	return n.sendCacheMissPush(obs.CascadeID, obs.SessionTitle, obs.Streak, obs.MissTokens)
}

// FinalizeCacheMissSession closes any active shadow audit episode when a session leaves RUNNING.
func (n *Notifier) FinalizeCacheMissSession(cascadeID, terminalStatus string, totalSteps int, now time.Time) {
	if n == nil {
		return
	}
	if aud := n.CacheMissAuditor(); aud != nil {
		aud.FinalizeSession(cascadeID, terminalStatus, totalSteps, now)
	}
}

// NotifyCacheMissAlert handles a cache-miss alert trigger.
// Under the default "shadow" mode, it records the trigger in the background shadow auditor
// and suppresses all user-facing push notifications. Real pushes only fire in explicit "live" mode.
func (n *Notifier) NotifyCacheMissAlert(cascadeID, title string, streak int, missTokens int64) error {
	cascadeID = strings.TrimSpace(cascadeID)
	mode := CacheMissAlertMode()
	if mode == CacheMissModeOff || cascadeID == "" {
		return nil
	}
	if mode == CacheMissModeLive && !n.AlertPreferences().CacheMiss {
		return nil
	}
	if streak < cacheMissAlertMinStreak || missTokens < cacheMissAlertMinTokens {
		return nil
	}

	return n.ObserveCacheMiss(CacheMissObservation{
		CascadeID:    cascadeID,
		SessionTitle: title,
		Source:       "direct",
		Mode:         mode,
		Streak:       streak,
		MissTokens:   missTokens,
	})
}

func (n *Notifier) sendCacheMissPush(cascadeID, title string, streak int, missTokens int64) error {
	if !n.IsEnabled() || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("cache_miss:%s", cascadeID)
	if !n.dedup.TryNotify(dedupKey, cacheMissAlertCooldown) {
		return nil
	}

	compactTokens := formatCompactTokens(missTokens)
	cleanSessionTitle := SanitizePushText(title)
	redacted := n.Redacted()
	buildCacheMissCopy := func(lang string) (string, string) {
		if redacted {
			return msgTitleCacheMissAlertFor(lang), msgRedactedCacheMissBodyFor(lang)
		}
		nb := msgBodyCacheMissAlertFor(lang, streak, compactTokens)
		if cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
			nb = formatSessionPrefixFor(lang, truncateString(cleanSessionTitle, 60), nb)
		}
		return msgTitleCacheMissAlertFor(lang), nb
	}
	notifTitle, notifBody := buildCacheMissCopy("")
	cmSession := ""
	if cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
		cmSession = truncateString(cleanSessionTitle, 80)
	}

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     n.cfg.SoundAction,
		Category:  "cache_miss_alert",
		CascadeID: cascadeID,
		Meta: sanitizePushMeta(&PushMeta{
			EventType:    "cache_miss",
			SessionTitle: cmSession,
			ActionLabel:  "cache_miss",
			TotalSteps:   streak,
		}, redacted),
		Localize: buildCacheMissCopy,
	}

	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyAutoCompactSuggested sends a gentle actionable notification when Auto-Compact is
// configured in "notify" mode and a session meets the high-watermark or cold-cache idle rule.
func (n *Notifier) NotifyAutoCompactSuggested(cascadeID, title string, usedTokens, maxTokens int64, percentage float64, reason string, idleMinutes int, totalSteps int) error {
	cascadeID = strings.TrimSpace(cascadeID)
	if !n.IsEnabled() || cascadeID == "" || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("auto_compact:%s:%d:%s", cascadeID, totalSteps, reason)
	if !n.dedup.TryNotify(dedupKey, proxy.AutoCompactSessionCooldown) {
		return nil
	}

	compactTokens := formatCompactTokens(usedTokens)
	pctInt := int(percentage + 0.5)
	if pctInt <= 0 && maxTokens > 0 && usedTokens > 0 {
		pctInt = int(float64(usedTokens)/float64(maxTokens)*100.0 + 0.5)
	}
	if pctInt > 100 {
		pctInt = 100
	}
	cleanSessionTitle := SanitizePushText(title)
	redacted := n.Redacted()
	buildCompactCopy := func(lang string) (string, string) {
		nt := msgTitleAutoCompactSuggestedFor(lang)
		if redacted {
			return nt, msgRedactedAutoCompactBodyFor(lang)
		}
		var nb string
		if reason == proxy.AutoCompactReasonIdle {
			if idleMinutes < 1 {
				idleMinutes = proxy.DefaultAutoCompactIdleMinutes
			}
			nb = msgBodyAutoCompactIdleFor(lang, compactTokens, idleMinutes)
		} else {
			nb = msgBodyAutoCompactThresholdFor(lang, pctInt, compactTokens)
		}
		if cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
			nb = formatSessionPrefixFor(lang, truncateString(cleanSessionTitle, 60), nb)
		}
		return nt, nb
	}
	notifTitle, notifBody := buildCompactCopy("")
	sessionName := ""
	if cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
		sessionName = truncateString(cleanSessionTitle, 80)
	}

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "active",
		Sound:     n.cfg.SoundComplete,
		Category:  "antigravity_auto_compact",
		CascadeID: cascadeID,
		Meta: sanitizePushMeta(&PushMeta{
			EventType:    "auto_compact",
			SessionTitle: sessionName,
			ActionLabel:  reason,
			TotalSteps:   totalSteps,
		}, redacted),
		Localize: buildCompactCopy,
	}

	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// NotifyStallAlert sends a deduplicated alert when a running session has produced no step,
// text, thinking, or plan progress for an extended period.
func (n *Notifier) NotifyStallAlert(cascadeID, title string, stalledMinutes, totalSteps int) error {
	cascadeID = strings.TrimSpace(cascadeID)
	if !n.IsEnabled() || !n.AlertPreferences().TaskStall || cascadeID == "" || stalledMinutes <= 0 || proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	dedupKey := fmt.Sprintf("stall:%s:%d", cascadeID, totalSteps)
	if !n.dedup.TryNotify(dedupKey, stallAlertCooldown) {
		return nil
	}

	cleanSessionTitle := SanitizePushText(title)
	redacted := n.Redacted()
	buildStallCopy := func(lang string) (string, string) {
		nb := msgBodyStallAlertFor(lang, stalledMinutes)
		if !redacted && cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
			nb = formatSessionPrefixFor(lang, truncateString(cleanSessionTitle, 60), nb)
		}
		return msgTitleStallAlertFor(lang), nb
	}
	notifTitle, notifBody := buildStallCopy("")
	stallSession := ""
	if cleanSessionTitle != "" && cleanSessionTitle != MsgUntitledSession {
		stallSession = truncateString(cleanSessionTitle, 80)
	}

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       fmt.Sprintf("antigravity://cascade/%s", cascadeID),
		Level:     "timeSensitive",
		Sound:     n.cfg.SoundAction,
		Category:  "task_stall_alert",
		CascadeID: cascadeID,
		Meta: sanitizePushMeta(&PushMeta{
			EventType:      "stall",
			SessionTitle:   stallSession,
			ActionLabel:    "stall",
			TotalSteps:     totalSteps,
			StalledMinutes: stalledMinutes,
		}, redacted),
		Localize: buildStallCopy,
	}

	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// OnTrajectoryUpdate handles a real-time trajectory snapshot from WebSocket or polling asynchronously
// to prevent blocking streaming connections if the push server experiences latency.
func (n *Notifier) OnTrajectoryUpdate(details *proxy.TrajectoryDetails) {
	if details == nil || details.CascadeID == "" {
		return
	}

	n.mu.RLock()
	guard := n.trajectoryAlertGuard
	n.mu.RUnlock()
	var suppressAlert, suppressLiveStart, skipLive bool
	if guard != nil {
		suppressAlert, suppressLiveStart, skipLive = guard(details, approvalKeyForDetails(details))
	}

	// Sync Live Activity state via per-cascade single-slot latest-wins coalescer (excluding subagents
	// and pure /compact compaction runs).
	if !skipLive && n.HasLiveActivityTargets() &&
		details.Status == "CASCADE_RUN_STATUS_RUNNING" &&
		strings.TrimSpace(details.ParentConversation) == "" &&
		!n.isCompactTurnRunningForLiveUpdate(details) {
		if suppressLiveStart {
			n.EmitExistingLiveUpdate(details)
		} else {
			n.EmitLiveUpdate(details)
		}
	}

	// 2. Shadow-audit (or live-alert when explicitly opted in) repeated large-context prompt cache misses.
	// Runs even when push delivery is inactive so background shadow reports remain complete.
	if details.Status == "CASCADE_RUN_STATUS_RUNNING" &&
		strings.TrimSpace(details.ParentConversation) == "" &&
		details.ContextMeter != nil &&
		n.IsCacheMissMonitoringActive() {
		meetsTrigger := details.ContextMeter.CacheMissStreak >= cacheMissAlertMinStreak &&
			details.ContextMeter.CacheMissTokens >= cacheMissAlertMinTokens
		aud := n.CacheMissAuditor()
		hasOngoing := aud != nil && aud.HasOngoingEpisode(details.CascadeID)
		if meetsTrigger || hasOngoing {
			obs := buildCacheMissObservation(
				details.CascadeID,
				details.Title,
				pickModelName(details, details.ContextMeter),
				"trajectory_update",
				details.TotalSteps,
				details.ContextMeter,
				time.Now(),
			)
			n.enqueueTrajectoryCacheMiss(obs)
		}
	}

	if !n.IsEnabled() || suppressAlert {
		return
	}

	// 1. Check for Pending Interaction (only while the cascade is actively RUNNING and not dismissed)
	if details.Status == "CASCADE_RUN_STATUS_RUNNING" && hasActiveInteraction(details) {
		dedupKey := pendingInteractionDedupKey(details.CascadeID, details.PendingInteraction)
		if !n.dedup.IsNotified(dedupKey, 2*time.Hour) && !n.isApprovalDeferredOrInFlight(dedupKey) {
			n.enqueueTrajectoryAction(dedupKey, details.CascadeID, details.Title, *details.PendingInteraction)
		}
	}

	// Terminal completion (Completed/Failed) and Plan Proceed notifications are handled
	// strictly by the background Watcher's state transition engine (detecting RUNNING -> IDLE/COMPLETED).
	// This avoids spurious notifications when users open or view historical/idle conversations.
}

func (n *Notifier) enqueueTrajectoryCacheMiss(obs CacheMissObservation) {
	if n == nil || obs.CascadeID == "" {
		return
	}
	n.trajWorkMu.Lock()
	if n.trajCacheMissLatest == nil {
		n.trajCacheMissLatest = make(map[string]CacheMissObservation)
	}
	if _, queued := n.trajCacheMissLatest[obs.CascadeID]; !queued {
		if len(n.trajCacheMissQueue) >= maxTrajectoryPendingEntries {
			evict := n.trajCacheMissQueue[0]
			n.trajCacheMissQueue = n.trajCacheMissQueue[1:]
			delete(n.trajCacheMissLatest, evict)
		}
		n.trajCacheMissQueue = append(n.trajCacheMissQueue, obs.CascadeID)
	}
	n.trajCacheMissLatest[obs.CascadeID] = obs
	spawn := n.trajCacheMissActive < maxTrajectoryCacheMissWorkers
	if spawn {
		n.trajCacheMissActive++
	}
	n.trajWorkMu.Unlock()

	if spawn {
		go n.runTrajectoryCacheMissWorker()
	}
}

func (n *Notifier) runTrajectoryCacheMissWorker() {
	for {
		n.trajWorkMu.Lock()
		if len(n.trajCacheMissQueue) == 0 {
			n.trajCacheMissActive--
			n.trajWorkMu.Unlock()
			return
		}
		cid := n.trajCacheMissQueue[0]
		n.trajCacheMissQueue = n.trajCacheMissQueue[1:]
		if len(n.trajCacheMissQueue) == 0 {
			n.trajCacheMissQueue = nil
		}
		obs, ok := n.trajCacheMissLatest[cid]
		delete(n.trajCacheMissLatest, cid)
		n.trajWorkMu.Unlock()

		if !ok {
			continue
		}
		if err := n.ObserveCacheMiss(obs); err != nil {
			slog.Warn(fmt.Sprintf("[Notifier] Async ObserveCacheMiss error for cascade %s", obs.CascadeID), "err", err)
		}
	}
}

func (n *Notifier) enqueueTrajectoryAction(dedupKey, cascadeID, title string, pi proxy.PendingInteraction) {
	if n == nil || dedupKey == "" {
		return
	}
	n.trajWorkMu.Lock()
	if n.trajActionPending == nil {
		n.trajActionPending = make(map[string]pendingTrajectoryAction)
	}
	if _, queued := n.trajActionPending[dedupKey]; queued {
		n.trajWorkMu.Unlock()
		return
	}
	if len(n.trajActionQueue) >= maxTrajectoryPendingEntries {
		evict := n.trajActionQueue[0]
		n.trajActionQueue = n.trajActionQueue[1:]
		delete(n.trajActionPending, evict)
	}
	n.trajActionPending[dedupKey] = pendingTrajectoryAction{
		dedupKey:  dedupKey,
		cascadeID: cascadeID,
		title:     title,
		pi:        pi,
	}
	n.trajActionQueue = append(n.trajActionQueue, dedupKey)
	spawn := n.trajActionActive < maxTrajectoryActionWorkers
	if spawn {
		n.trajActionActive++
	}
	n.trajWorkMu.Unlock()

	if spawn {
		go n.runTrajectoryActionWorker()
	}
}

func (n *Notifier) runTrajectoryActionWorker() {
	for {
		n.trajWorkMu.Lock()
		if len(n.trajActionQueue) == 0 {
			n.trajActionActive--
			n.trajWorkMu.Unlock()
			return
		}
		dk := n.trajActionQueue[0]
		n.trajActionQueue = n.trajActionQueue[1:]
		if len(n.trajActionQueue) == 0 {
			n.trajActionQueue = nil
		}
		item, ok := n.trajActionPending[dk]
		delete(n.trajActionPending, dk)
		n.trajWorkMu.Unlock()

		if !ok {
			continue
		}
		pi := item.pi
		if err := n.NotifyAction(item.cascadeID, item.title, &pi); err != nil {
			slog.Warn(fmt.Sprintf("[Notifier] Async NotifyAction error for cascade %s", item.cascadeID), "err", err)
		}
	}
}

// OnCIRunCompleted implements proxy.CIRunAlertSink to notify all registered channels
// when a user-watched GitHub Actions workflow run finishes.
func (n *Notifier) OnCIRunCompleted(cascadeID string, run proxy.CIRunItem) {
	if n == nil {
		return
	}
	if err := n.NotifyCIRunCompleted(cascadeID, run); err != nil {
		slog.Warn("[Notifier] NotifyCIRunCompleted failed", "run_id", run.RunID, "err", err)
	}
}

// NotifyCIRunCompleted sends a completion/failure alert for a watched GitHub Actions run.
func (n *Notifier) NotifyCIRunCompleted(cascadeID string, run proxy.CIRunItem) error {
	if n == nil || !n.IsEnabled() {
		return nil
	}
	if cascadeID != "" && proxy.IsCascadeMuted(cascadeID) {
		return nil
	}

	att := run.RunAttempt
	if att <= 0 {
		att = 1
	}
	conc := strings.ToLower(strings.TrimSpace(run.Conclusion))
	dedupKey := fmt.Sprintf("ci:%s/%s#%d:%d:%s", strings.ToLower(run.Owner), strings.ToLower(run.Repo), run.RunID, att, conc)
	if !n.dedup.TryNotify(dedupKey, 2*time.Hour) {
		return nil
	}

	isFailure := conc == "failure" || conc == "timed_out"
	isSuccess := conc == "success"
	redacted := n.Redacted()

	wfName := SanitizePushText(strings.TrimSpace(run.WorkflowName))
	if wfName == "" {
		wfName = "GitHub Actions"
	}
	repoLabel := SanitizePushText(strings.TrimSpace(run.Owner + "/" + run.Repo))
	branchLabel := SanitizePushText(strings.TrimSpace(run.HeadBranch))
	detail := ""
	if run.PrimaryJobIndex >= 0 && run.PrimaryJobIndex < len(run.Jobs) {
		pj := run.Jobs[run.PrimaryJobIndex]
		if isFailure && pj.CurrentStep != "" {
			detail = fmt.Sprintf("%s · %s", SanitizePushText(pj.Name), SanitizePushText(pj.CurrentStep))
		} else if pj.TotalSteps > 0 {
			detail = fmt.Sprintf("%s (%d/%d)", SanitizePushText(pj.Name), pj.CompletedSteps, pj.TotalSteps)
		}
	}

	buildCopy := func(lang string) (string, string) {
		var title string
		switch {
		case isSuccess:
			title = msgTitleCIRunSuccessFor(lang)
		case isFailure:
			title = msgTitleCIRunFailedFor(lang)
		default:
			title = msgTitleCIRunCompletedFor(lang)
		}
		if redacted {
			return title, msgRedactedCIRunBodyFor(lang, conc)
		}
		return title, msgBodyCIRunFor(lang, wfName, repoLabel, branchLabel, detail)
	}
	notifTitle, notifBody := buildCopy("")

	level := "active"
	sound := n.cfg.SoundComplete
	category := "antigravity_complete"
	eventType := "ci_complete"
	if isFailure {
		level = "timeSensitive"
		sound = "failure"
		category = "antigravity_error"
		eventType = "ci_failed"
	}
	targetURL := ""
	if cascadeID != "" {
		targetURL = fmt.Sprintf("antigravity://cascade/%s", cascadeID)
	} else if !redacted {
		targetURL = strings.TrimSpace(run.URL)
	}

	payload := PushPayload{
		Title:     notifTitle,
		Body:      notifBody,
		Icon:      n.cfg.IconURL,
		Group:     n.cfg.Group,
		URL:       targetURL,
		Level:     level,
		Sound:     sound,
		Category:  category,
		CascadeID: cascadeID,
		Meta: sanitizePushMeta(&PushMeta{
			EventType:       eventType,
			SessionTitle:    truncateString(wfName, 80),
			ActionLabel:     conc,
			CommandOrTarget: truncateString(repoLabel+" · "+branchLabel, 120),
			TotalSteps:      run.TotalJobs,
		}, redacted),
		Localize: buildCopy,
	}

	if err := n.sendToAll(context.Background(), payload); err != nil {
		n.dedup.Remove(dedupKey)
		return err
	}
	return nil
}

// OnCascadeAlertCleared implements proxy.CascadeAlertClearSink to immediately dismiss
// delivered approval banners and end active Live Activities when a conversation is archived
// or its plan-proceed reminder is explicitly dismissed.
func (n *Notifier) OnCascadeAlertCleared(cascadeID, dismissKey, finalStatus string) {
	if n == nil || strings.TrimSpace(cascadeID) == "" {
		return
	}
	_ = n.NotifyDismissApproval(cascadeID, dismissKey)
	if strings.TrimSpace(finalStatus) == "" {
		finalStatus = "COMPLETED"
	}
	n.EmitLiveEndImmediate(context.Background(), cascadeID, "", finalStatus, 0)
}

// OnCascadeRead implements proxy.CascadeReadSyncSink to immediately dismiss any retained
// COMPLETED/FAILED Live Activity when the conversation is opened/read on another device.
// Active/running Live Activities are untouched.
func (n *Notifier) OnCascadeRead(cascadeID string, readAt time.Time) {
	if n == nil {
		return
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	n.mu.RLock()
	la := n.liveActivity
	readHook := n.hubCascadeRead
	n.mu.RUnlock()
	if la != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		la.DismissRetainedSession(ctx, cascadeID, readAt)
		cancel()
	}
	if readHook != nil {
		readHook(cascadeID, readAt)
	}
}

func truncateString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}
