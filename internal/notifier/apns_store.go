package notifier

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/securefile"
)

const (
	maxStoredPushDevices       = 32
	maxActivityTokensPerDevice = 20
	liveActivityStartRunTTL    = 2 * time.Hour
	liveActivityUpdateTokenTTL = 24 * time.Hour
	apnsEnvProduction          = "production"
	apnsEnvSandbox             = "sandbox"
)

// PushDeviceRecord persists APNs/FCM push tokens and preferences for a paired mobile device.
type PushDeviceRecord struct {
	DeviceID              string            `json:"device_id"`
	Platform              string            `json:"platform"` // "ios" | "watchos" | "android"
	APNSDeviceToken       string            `json:"apns_device_token,omitempty"`
	APNSEnv               string            `json:"apns_env,omitempty"` // "production" | "sandbox"
	FCMDeviceToken        string            `json:"fcm_device_token,omitempty"`
	PushToStartToken      string            `json:"push_to_start_token,omitempty"`
	ActivityTokens        map[string]string `json:"activity_tokens,omitempty"` // cascadeID -> update token
	ActivityUpdatedAt     map[string]int64  `json:"activity_updated_at,omitempty"`
	ActivityStartedAt     map[string]int64  `json:"activity_started_at,omitempty"` // cascadeID -> push-to-start unix ts for active working run
	NotificationsEnabled      bool              `json:"notifications_enabled"`
	LiveActivitiesEnabled     bool              `json:"live_activities_enabled"`
	FCMSilentLiveEndSupported bool              `json:"fcm_silent_live_end_supported,omitempty"`
	SoundComplete             string            `json:"sound_complete,omitempty"`
	SoundAction           string            `json:"sound_action,omitempty"`
	SoundError            string            `json:"sound_error,omitempty"`
	Lang                  string            `json:"lang,omitempty"`
	RawLocale             string            `json:"raw_locale,omitempty"`
	ShowGatewayLabel      bool              `json:"show_gateway_label,omitempty"`
	GatewayLabel          string            `json:"gateway_label,omitempty"`
	UpdatedAt             time.Time         `json:"updated_at"`
}

// APNsAlertTarget identifies a registered Apple device (iOS or watchOS) eligible for standard APNs alert notifications.
type APNsAlertTarget struct {
	DeviceID         string
	Platform         string
	TopicSuffix      string // "" for iOS main app, ".watchkitapp" for standalone watchOS app
	Token            string
	Env              string
	SoundComplete    string
	SoundAction      string
	SoundError       string
	Lang             string
	RawLocale        string
	ShowGatewayLabel bool
	GatewayLabel     string
}

func apnsTopicSuffixForPlatform(platform string) string {
	if strings.EqualFold(strings.TrimSpace(platform), "watchos") {
		return ".watchkitapp"
	}
	return ""
}

// FCMAlertTarget identifies a registered Android device eligible for FCM push notifications.
type FCMAlertTarget struct {
	DeviceID         string
	Token            string
	SoundComplete    string
	SoundAction      string
	SoundError       string
	Lang             string
	RawLocale        string
	ShowGatewayLabel bool
	GatewayLabel     string
}

// APNsLiveActivityTarget identifies a registered iOS device Live Activity token (update or push-to-start).
type APNsLiveActivityTarget struct {
	DeviceID         string
	CascadeID        string
	Token            string
	Env              string
	Lang             string
	RawLocale        string
	ShowGatewayLabel bool
	GatewayLabel     string
	IsStart          bool
}

// PushDeviceStore persists APNs push registrations to disk atomically (~/.multigravity/push_devices.json).
type PushDeviceStore struct {
	mu           sync.RWMutex
	persistMu    sync.Mutex
	filePath     string
	devices      map[string]*PushDeviceRecord
	nowFunc      func() time.Time
	saveSeq      uint64
	persistedSeq uint64
}

func (s *PushDeviceStore) now() time.Time {
	if s != nil && s.nowFunc != nil {
		return s.nowFunc()
	}
	return time.Now()
}

// NewPushDeviceStore initializes a PushDeviceStore and loads existing entries from filePath if present.
// An empty filePath runs in memory-only mode (useful for unit tests).
func NewPushDeviceStore(filePath string) (*PushDeviceStore, error) {
	s := &PushDeviceStore{
		filePath: strings.TrimSpace(filePath),
		devices:  make(map[string]*PushDeviceRecord),
		nowFunc:  time.Now,
	}
	if s.filePath != "" {
		if err := s.load(); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("load push device store %s: %w", s.filePath, err)
		}
		if err := securefile.Restrict(s.filePath); err != nil && !os.IsNotExist(err) {
			slog.Warn("[PushStore] failed to enforce private permissions", "path", s.filePath, "err", err)
		}
	}
	return s, nil
}

func normalizeAPNSEnv(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case apnsEnvSandbox, "dev", "development", "debug":
		return apnsEnvSandbox
	default:
		return apnsEnvProduction
	}
}

func isValidHexPushToken(tok string) bool {
	if len(tok) < 64 || len(tok) > 256 {
		return false
	}
	for i := 0; i < len(tok); i++ {
		c := tok[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (s *PushDeviceStore) getOrCreateLocked(deviceID, platform, apnsEnv string) *PushDeviceRecord {
	rec, ok := s.devices[deviceID]
	if !ok {
		rec = &PushDeviceRecord{
			DeviceID:              deviceID,
			Platform:              strings.ToLower(strings.TrimSpace(platform)),
			APNSEnv:               normalizeAPNSEnv(apnsEnv),
			ActivityTokens:        make(map[string]string),
			ActivityUpdatedAt:     make(map[string]int64),
			ActivityStartedAt:     make(map[string]int64),
			NotificationsEnabled:  true,
			LiveActivitiesEnabled: true,
		}
		if rec.Platform == "" {
			rec.Platform = "ios"
		}
		if len(s.devices) >= maxStoredPushDevices {
			var oldestID string
			var oldestAt time.Time
			for id, existing := range s.devices {
				if oldestID == "" || existing.UpdatedAt.Before(oldestAt) {
					oldestID = id
					oldestAt = existing.UpdatedAt
				}
			}
			if oldestID != "" {
				delete(s.devices, oldestID)
			}
		}
		s.devices[deviceID] = rec
	} else {
		if normalizedPlatform := strings.ToLower(strings.TrimSpace(platform)); normalizedPlatform != "" {
			rec.Platform = normalizedPlatform
		}
		if strings.TrimSpace(apnsEnv) != "" {
			rec.APNSEnv = normalizeAPNSEnv(apnsEnv)
		}
		if rec.ActivityTokens == nil {
			rec.ActivityTokens = make(map[string]string)
		}
		if rec.ActivityUpdatedAt == nil {
			rec.ActivityUpdatedAt = make(map[string]int64)
		}
		if rec.ActivityStartedAt == nil {
			rec.ActivityStartedAt = make(map[string]int64)
		}
	}
	return rec
}

// UpsertAlertToken registers or updates an iOS device's standard APNs alert token.
func (s *PushDeviceStore) UpsertAlertToken(deviceID, platform, token, apnsEnv string, notifEnabled, liveEnabled *bool) error {
	deviceID = strings.TrimSpace(deviceID)
	token = strings.TrimSpace(token)
	if deviceID == "" {
		return fmt.Errorf("device_id is required")
	}
	if !isValidHexPushToken(token) {
		return fmt.Errorf("invalid APNs hex device token")
	}

	s.mu.Lock()
	existing, existed := s.devices[deviceID]
	var oldPlatform, oldEnv, oldToken string
	var oldNotif, oldLive bool
	if existed {
		oldPlatform = existing.Platform
		oldEnv = existing.APNSEnv
		oldToken = existing.APNSDeviceToken
		oldNotif = existing.NotificationsEnabled
		oldLive = existing.LiveActivitiesEnabled
	}
	rec := s.getOrCreateLocked(deviceID, platform, apnsEnv)
	rec.APNSDeviceToken = token
	dedupChanged := false
	// Deduplicate across device records (e.g. re-pairing or switching between loopback and tunnel)
	for otherID, other := range s.devices {
		if otherID != deviceID && other.APNSDeviceToken == token {
			other.APNSDeviceToken = ""
			dedupChanged = true
			if other.PushToStartToken == "" && len(other.ActivityTokens) == 0 {
				delete(s.devices, otherID)
			}
		}
	}
	if notifEnabled != nil {
		rec.NotificationsEnabled = *notifEnabled
	}
	if liveEnabled != nil {
		rec.LiveActivitiesEnabled = *liveEnabled
	}
	if existed && !dedupChanged &&
		rec.Platform == oldPlatform &&
		rec.APNSEnv == oldEnv &&
		rec.APNSDeviceToken == oldToken &&
		rec.NotificationsEnabled == oldNotif &&
		rec.LiveActivitiesEnabled == oldLive {
		s.mu.Unlock()
		return nil
	}
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

// UpsertLiveActivityStartToken registers or updates an iOS device's ActivityKit push-to-start token.
func (s *PushDeviceStore) UpsertLiveActivityStartToken(deviceID, platform, token, apnsEnv string, liveEnabled *bool) error {
	deviceID = strings.TrimSpace(deviceID)
	token = strings.TrimSpace(token)
	if deviceID == "" {
		return fmt.Errorf("device_id is required")
	}
	if !isValidHexPushToken(token) {
		return fmt.Errorf("invalid Live Activity push-to-start token")
	}

	s.mu.Lock()
	existing, existed := s.devices[deviceID]
	var oldPlatform, oldEnv, oldToken string
	var oldLive bool
	if existed {
		oldPlatform = existing.Platform
		oldEnv = existing.APNSEnv
		oldToken = existing.PushToStartToken
		oldLive = existing.LiveActivitiesEnabled
	}
	rec := s.getOrCreateLocked(deviceID, platform, apnsEnv)
	rec.PushToStartToken = token
	dedupChanged := false
	for otherID, other := range s.devices {
		if otherID != deviceID && other.PushToStartToken == token {
			other.PushToStartToken = ""
			dedupChanged = true
			if other.APNSDeviceToken == "" && len(other.ActivityTokens) == 0 {
				delete(s.devices, otherID)
			}
		}
	}
	if liveEnabled != nil {
		rec.LiveActivitiesEnabled = *liveEnabled
	}
	if existed && !dedupChanged &&
		rec.Platform == oldPlatform &&
		rec.APNSEnv == oldEnv &&
		rec.PushToStartToken == oldToken &&
		rec.LiveActivitiesEnabled == oldLive {
		s.mu.Unlock()
		return nil
	}
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

// UpsertLiveActivityToken registers or updates an active Live Activity's per-cascade update token.
func (s *PushDeviceStore) UpsertLiveActivityToken(deviceID, platform, cascadeID, token, apnsEnv string) error {
	deviceID = strings.TrimSpace(deviceID)
	cascadeID = strings.TrimSpace(cascadeID)
	token = strings.TrimSpace(token)
	if deviceID == "" || cascadeID == "" {
		return fmt.Errorf("device_id and cascade_id are required")
	}
	if !isValidHexPushToken(token) {
		return fmt.Errorf("invalid Live Activity update token")
	}

	s.mu.Lock()
	now := s.now()
	rec := s.getOrCreateLocked(deviceID, platform, apnsEnv)
	rec.ActivityTokens[cascadeID] = token
	rec.ActivityUpdatedAt[cascadeID] = now.Unix()
	for otherID, other := range s.devices {
		if otherID != deviceID && other.ActivityTokens[cascadeID] == token {
			delete(other.ActivityTokens, cascadeID)
			delete(other.ActivityUpdatedAt, cascadeID)
			delete(other.ActivityStartedAt, cascadeID)
			if other.APNSDeviceToken == "" && other.PushToStartToken == "" && len(other.ActivityTokens) == 0 {
				delete(s.devices, otherID)
			}
		}
	}
	pruneActivityTokensLockedAt(rec, now)
	rec.UpdatedAt = now
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

func isActivityTokenExpired(rec *PushDeviceRecord, cascadeID string, now time.Time) bool {
	if rec == nil || rec.ActivityUpdatedAt == nil {
		return false
	}
	ts := rec.ActivityUpdatedAt[cascadeID]
	return ts > 0 && now.Sub(time.Unix(ts, 0)) >= liveActivityUpdateTokenTTL
}

func pruneActivityTokensLockedAt(rec *PushDeviceRecord, now time.Time) bool {
	if rec == nil {
		return false
	}
	pruned := false
	cutoff := now.Add(-liveActivityUpdateTokenTTL).Unix()
	if len(rec.ActivityStartedAt) > 0 {
		for cid, ts := range rec.ActivityStartedAt {
			if ts > 0 && ts < cutoff {
				delete(rec.ActivityStartedAt, cid)
				pruned = true
			}
		}
	}
	if len(rec.ActivityTokens) > 0 {
		for cid := range rec.ActivityTokens {
			if isActivityTokenExpired(rec, cid, now) {
				delete(rec.ActivityTokens, cid)
				delete(rec.ActivityUpdatedAt, cid)
				pruned = true
			}
		}
	}
	if len(rec.ActivityTokens) <= maxActivityTokensPerDevice {
		return pruned
	}
	type pair struct {
		cid string
		ts  int64
	}
	items := make([]pair, 0, len(rec.ActivityTokens))
	for cid := range rec.ActivityTokens {
		items = append(items, pair{cid: cid, ts: rec.ActivityUpdatedAt[cid]})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ts < items[j].ts })
	excess := len(items) - maxActivityTokensPerDevice
	for i := 0; i < excess; i++ {
		delete(rec.ActivityTokens, items[i].cid)
		delete(rec.ActivityUpdatedAt, items[i].cid)
		pruned = true
	}
	return pruned
}

func pruneActivityTokensLocked(rec *PushDeviceRecord) {
	pruneActivityTokensLockedAt(rec, time.Now())
}

// PruneExpiredActivityTokens removes expired Live Activity update tokens and start markers
// across all stored devices and persists the store if any entries were removed.
func (s *PushDeviceStore) PruneExpiredActivityTokens() int {
	s.mu.Lock()
	now := s.now()
	prunedCount := 0
	for _, rec := range s.devices {
		before := len(rec.ActivityTokens) + len(rec.ActivityStartedAt)
		if pruneActivityTokensLockedAt(rec, now) {
			after := len(rec.ActivityTokens) + len(rec.ActivityStartedAt)
			if diff := before - after; diff > 0 {
				prunedCount += diff
			} else {
				prunedCount++
			}
			rec.UpdatedAt = now
		}
	}
	if prunedCount == 0 {
		s.mu.Unlock()
		return 0
	}
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
	return prunedCount
}

func normalizeSoundPreference(raw string) string {
	clean := strings.ToLower(strings.TrimSpace(raw))
	clean = strings.TrimSuffix(clean, ".caf")
	clean = strings.TrimSuffix(clean, ".ogg")
	if clean == "" {
		return ""
	}
	for i := 0; i < len(clean); i++ {
		c := clean[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return ""
		}
	}
	return clean
}

// UpdatePreferences updates notification/live-activity opt-in toggles without requiring a new token.
func (s *PushDeviceStore) UpdatePreferences(deviceID string, notifEnabled, liveEnabled *bool) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil
	}
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return nil
	}
	changed := false
	if notifEnabled != nil && rec.NotificationsEnabled != *notifEnabled {
		rec.NotificationsEnabled = *notifEnabled
		changed = true
	}
	if liveEnabled != nil && rec.LiveActivitiesEnabled != *liveEnabled {
		rec.LiveActivitiesEnabled = *liveEnabled
		changed = true
	}
	if !changed {
		s.mu.Unlock()
		return nil
	}
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

// UpdateSoundPreferences updates per-device custom notification sound preferences.
func (s *PushDeviceStore) UpdateSoundPreferences(deviceID, soundComplete, soundAction, soundError string) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil
	}
	sc := normalizeSoundPreference(soundComplete)
	sa := normalizeSoundPreference(soundAction)
	se := normalizeSoundPreference(soundError)
	if sc == "" && sa == "" && se == "" {
		return nil
	}
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return nil
	}
	changed := false
	if sc != "" && rec.SoundComplete != sc {
		rec.SoundComplete = sc
		changed = true
	}
	if sa != "" && rec.SoundAction != sa {
		rec.SoundAction = sa
		changed = true
	}
	if se != "" && rec.SoundError != se {
		rec.SoundError = se
		changed = true
	}
	if !changed {
		s.mu.Unlock()
		return nil
	}
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

// UpdateLanguage records the preferred notification language ("zh", "zh-Hant", "en", "ja", or "tr") and raw BCP-47 locale
// (e.g. "fr-FR", "ko-KR", "zh-Hant", "tr-TR") for a paired mobile device.
// Any explicit non-empty locale other than supported UI languages is stored as "en" in Lang for UI chrome
// while preserving RawLocale for AI Assist Live Activity translation.
func (s *PushDeviceStore) UpdateLanguage(deviceID, lang string) error {
	deviceID = strings.TrimSpace(deviceID)
	rawLang := strings.TrimSpace(lang)
	if deviceID == "" || rawLang == "" {
		return nil
	}
	norm := i18n.NormalizeLang(rawLang)
	if norm == "" {
		norm = i18n.LangEn
	}
	rawLocale := i18n.CleanLocaleTag(rawLang)
	if rawLocale == "" {
		rawLocale = norm
	}
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return nil
	}
	if rec.Lang == norm && rec.RawLocale == rawLocale {
		s.mu.Unlock()
		return nil
	}
	rec.Lang = norm
	rec.RawLocale = rawLocale
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

// UpdateGatewayLabel updates whether notifications sent to deviceID should include a gateway label
// and optionally overrides the display label with the user's custom alias on that device.
func (s *PushDeviceStore) UpdateGatewayLabel(deviceID string, show *bool, label string) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil
	}
	cleanLabel := truncateString(SanitizePushText(label), 24)
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return nil
	}
	changed := false
	if show != nil && rec.ShowGatewayLabel != *show {
		rec.ShowGatewayLabel = *show
		changed = true
	}
	if strings.TrimSpace(label) != "" && rec.GatewayLabel != cleanLabel {
		rec.GatewayLabel = cleanLabel
		changed = true
	}
	if !changed {
		s.mu.Unlock()
		return nil
	}
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

// UpsertFCMToken registers or updates an Android device's FCM registration token in the shared store.
func (s *PushDeviceStore) UpsertFCMToken(deviceID, token, lang string, notifEnabled *bool) error {
	deviceID = strings.TrimSpace(deviceID)
	token = strings.TrimSpace(token)
	if deviceID == "" {
		return fmt.Errorf("device_id is required")
	}
	if token == "" || len(token) > 4096 {
		return fmt.Errorf("invalid FCM device token")
	}

	s.mu.Lock()
	existing, existed := s.devices[deviceID]
	var oldPlatform, oldToken, oldLang, oldRawLocale string
	var oldNotif bool
	if existed {
		oldPlatform = existing.Platform
		oldToken = existing.FCMDeviceToken
		oldLang = existing.Lang
		oldRawLocale = existing.RawLocale
		oldNotif = existing.NotificationsEnabled
	}
	rec := s.getOrCreateLocked(deviceID, "android", "")
	rec.Platform = "android"
	rec.FCMDeviceToken = token
	dedupChanged := false
	for otherID, other := range s.devices {
		if otherID != deviceID && other.FCMDeviceToken == token {
			other.FCMDeviceToken = ""
			dedupChanged = true
			if other.APNSDeviceToken == "" && other.PushToStartToken == "" && len(other.ActivityTokens) == 0 {
				delete(s.devices, otherID)
			}
		}
	}
	if notifEnabled != nil {
		rec.NotificationsEnabled = *notifEnabled
	}
	if rawLang := strings.TrimSpace(lang); rawLang != "" {
		norm := i18n.NormalizeLang(rawLang)
		if norm == "" {
			norm = i18n.LangEn
		}
		rec.Lang = norm
		if rawLocale := i18n.CleanLocaleTag(rawLang); rawLocale != "" {
			rec.RawLocale = rawLocale
		} else {
			rec.RawLocale = norm
		}
	}
	if existed && !dedupChanged &&
		rec.Platform == oldPlatform &&
		rec.FCMDeviceToken == oldToken &&
		rec.NotificationsEnabled == oldNotif &&
		rec.Lang == oldLang &&
		rec.RawLocale == oldRawLocale {
		s.mu.Unlock()
		return nil
	}
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

// ClearFCMToken removes an invalid/unregistered FCM token for a device.
func (s *PushDeviceStore) ClearFCMToken(deviceID, badToken string) {
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok || rec.FCMDeviceToken == "" {
		s.mu.Unlock()
		return
	}
	if badToken != "" && rec.FCMDeviceToken != badToken {
		s.mu.Unlock()
		return
	}
	rec.FCMDeviceToken = ""
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// ListFCMTargets returns all Android devices with an active FCM token and notifications enabled.
func (s *PushDeviceStore) ListFCMTargets() []FCMAlertTarget {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []FCMAlertTarget
	for _, rec := range s.devices {
		if rec.NotificationsEnabled && rec.FCMDeviceToken != "" {
			out = append(out, FCMAlertTarget{
				DeviceID:         rec.DeviceID,
				Token:            rec.FCMDeviceToken,
				SoundComplete:    rec.SoundComplete,
				SoundAction:      rec.SoundAction,
				SoundError:       rec.SoundError,
				Lang:             i18n.NormalizeLang(rec.Lang),
				RawLocale:        rec.RawLocale,
				ShowGatewayLabel: rec.ShowGatewayLabel,
				GatewayLabel:     rec.GatewayLabel,
			})
		}
	}
	return out
}

// UpdateFCMLiveActivitiesPreference records an Android device's Live Updates opt-in toggle
// and marks the client as supporting silent end_live_activity FCM payloads (Android v1.4.0+).
// Older Android clients (<= v1.3.9) never send live_activities_enabled and do not recognize
// silent end_live_activity actions, so keeping FCMSilentLiveEndSupported=false prevents them
// from displaying blank fallback notification banners.
func (s *PushDeviceStore) UpdateFCMLiveActivitiesPreference(deviceID string, liveEnabled *bool) error {
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" || liveEnabled == nil {
		return nil
	}
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return nil
	}
	if rec.LiveActivitiesEnabled == *liveEnabled && rec.FCMSilentLiveEndSupported {
		s.mu.Unlock()
		return nil
	}
	rec.LiveActivitiesEnabled = *liveEnabled
	rec.FCMSilentLiveEndSupported = true
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	return s.commitSave(seq, data, marshalErr)
}

// ListFCMLiveTargets returns all Android devices with an active FCM token, Live Updates enabled,
// and explicit silent live-end capability (Android v1.4.0+), independent of the loud push toggle.
func (s *PushDeviceStore) ListFCMLiveTargets() []FCMAlertTarget {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []FCMAlertTarget
	for _, rec := range s.devices {
		if rec.LiveActivitiesEnabled && rec.FCMSilentLiveEndSupported && rec.FCMDeviceToken != "" {
			out = append(out, FCMAlertTarget{
				DeviceID:         rec.DeviceID,
				Token:            rec.FCMDeviceToken,
				SoundComplete:    rec.SoundComplete,
				SoundAction:      rec.SoundAction,
				SoundError:       rec.SoundError,
				Lang:             i18n.NormalizeLang(rec.Lang),
				RawLocale:        rec.RawLocale,
				ShowGatewayLabel: rec.ShowGatewayLabel,
				GatewayLabel:     rec.GatewayLabel,
			})
		}
	}
	return out
}

// HasFCMTargets reports whether at least one Android device is subscribed to FCM notifications.
func (s *PushDeviceStore) HasFCMTargets() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, rec := range s.devices {
		if rec.NotificationsEnabled && rec.FCMDeviceToken != "" {
			return true
		}
	}
	return false
}

// HasFCMLiveTargets reports whether at least one Android device has an FCM token with Live Updates
// enabled and supports silent live-end payloads.
func (s *PushDeviceStore) HasFCMLiveTargets() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, rec := range s.devices {
		if rec.LiveActivitiesEnabled && rec.FCMSilentLiveEndSupported && rec.FCMDeviceToken != "" {
			return true
		}
	}
	return false
}

// HasAnyFCMDevice reports whether at least one device record holds an FCM token regardless of opt-in toggle.
func (s *PushDeviceStore) HasAnyFCMDevice() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, rec := range s.devices {
		if rec.FCMDeviceToken != "" {
			return true
		}
	}
	return false
}

// RemoveLiveActivityToken deletes a specific cascade's Live Activity update token (e.g. after end or 410).
func (s *PushDeviceStore) RemoveLiveActivityToken(deviceID, cascadeID string) {
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok || rec.ActivityTokens == nil {
		s.mu.Unlock()
		return
	}
	if _, exists := rec.ActivityTokens[cascadeID]; !exists {
		s.mu.Unlock()
		return
	}
	delete(rec.ActivityTokens, cascadeID)
	delete(rec.ActivityUpdatedAt, cascadeID)
	rec.UpdatedAt = s.now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// GetLiveActivityToken returns the active, non-expired Live Activity update target for (deviceID, cascadeID).
func (s *PushDeviceStore) GetLiveActivityToken(deviceID, cascadeID string) (APNsLiveActivityTarget, bool) {
	deviceID = strings.TrimSpace(deviceID)
	cascadeID = strings.TrimSpace(cascadeID)
	if deviceID == "" || cascadeID == "" {
		return APNsLiveActivityTarget{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.devices[deviceID]
	if !ok || !rec.LiveActivitiesEnabled {
		return APNsLiveActivityTarget{}, false
	}
	tok := rec.ActivityTokens[cascadeID]
	if tok == "" || isActivityTokenExpired(rec, cascadeID, s.now()) {
		return APNsLiveActivityTarget{}, false
	}
	return APNsLiveActivityTarget{
		DeviceID:         rec.DeviceID,
		CascadeID:        cascadeID,
		Token:            tok,
		Env:              normalizeAPNSEnv(rec.APNSEnv),
		Lang:             i18n.NormalizeLang(rec.Lang),
		RawLocale:        rec.RawLocale,
		ShowGatewayLabel: rec.ShowGatewayLabel,
		GatewayLabel:     rec.GatewayLabel,
		IsStart:          false,
	}, true
}

// RemoveLiveActivityTokenIfMatch deletes the Live Activity update token for (deviceID, cascadeID)
// only if it still matches expectedToken, preventing races against a freshly rotated token.
func (s *PushDeviceStore) RemoveLiveActivityTokenIfMatch(deviceID, cascadeID, expectedToken string) bool {
	deviceID = strings.TrimSpace(deviceID)
	cascadeID = strings.TrimSpace(cascadeID)
	expectedToken = strings.TrimSpace(expectedToken)
	if deviceID == "" || cascadeID == "" || expectedToken == "" {
		return false
	}
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok || rec.ActivityTokens == nil {
		s.mu.Unlock()
		return false
	}
	if rec.ActivityTokens[cascadeID] != expectedToken {
		s.mu.Unlock()
		return false
	}
	delete(rec.ActivityTokens, cascadeID)
	delete(rec.ActivityUpdatedAt, cascadeID)
	rec.UpdatedAt = s.now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
	return true
}

// MarkLiveActivityStarted persists that a Push-to-Start was sent for (deviceID, cascadeID)
// so a gateway restart or cooldown lapse will not spawn duplicate Live Activities for the same working run.
func (s *PushDeviceStore) MarkLiveActivityStarted(deviceID, cascadeID string, at time.Time) {
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok {
		s.mu.Unlock()
		return
	}
	if rec.ActivityStartedAt == nil {
		rec.ActivityStartedAt = make(map[string]int64)
	}
	now := s.now()
	rec.ActivityStartedAt[cascadeID] = at.Unix()
	pruneActivityTokensLockedAt(rec, now)
	rec.UpdatedAt = now
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// ClearLiveActivityStarted clears the Push-to-Start guard for (deviceID, cascadeID).
func (s *PushDeviceStore) ClearLiveActivityStarted(deviceID, cascadeID string) {
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok || rec.ActivityStartedAt == nil {
		s.mu.Unlock()
		return
	}
	if _, exists := rec.ActivityStartedAt[cascadeID]; !exists {
		s.mu.Unlock()
		return
	}
	delete(rec.ActivityStartedAt, cascadeID)
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// ClearLiveActivityStartedForCascade clears the Push-to-Start guard for cascadeID across all devices
// once the working run terminates, allowing future runs in the same conversation to Push-to-Start again.
func (s *PushDeviceStore) ClearLiveActivityStartedForCascade(cascadeID string) {
	s.mu.Lock()
	changed := false
	for _, rec := range s.devices {
		if rec.ActivityStartedAt != nil {
			if _, exists := rec.ActivityStartedAt[cascadeID]; exists {
				delete(rec.ActivityStartedAt, cascadeID)
				rec.UpdatedAt = time.Now()
				changed = true
			}
		}
	}
	if !changed {
		s.mu.Unlock()
		return
	}
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// HasLiveActivityStateForCascade reports whether any device holds a non-expired update token or active Push-to-Start marker for cascadeID.
func (s *PushDeviceStore) HasLiveActivityStateForCascade(cascadeID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	storeNow := s.now()
	for _, rec := range s.devices {
		if tok := rec.ActivityTokens[cascadeID]; tok != "" && !isActivityTokenExpired(rec, cascadeID, storeNow) {
			return true
		}
		if startedTs := rec.ActivityStartedAt[cascadeID]; startedTs > 0 && storeNow.Sub(time.Unix(startedTs, 0)) < liveActivityUpdateTokenTTL {
			return true
		}
	}
	return false
}

// ClearAlertToken removes an invalid/unregistered alert token for a device (e.g. after 410 Unregistered).
func (s *PushDeviceStore) ClearAlertToken(deviceID, badToken string) {
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok || rec.APNSDeviceToken == "" {
		s.mu.Unlock()
		return
	}
	if badToken != "" && rec.APNSDeviceToken != badToken {
		s.mu.Unlock()
		return
	}
	rec.APNSDeviceToken = ""
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// ClearLiveActivityStartToken removes an invalid/unregistered push-to-start token.
func (s *PushDeviceStore) ClearLiveActivityStartToken(deviceID, badToken string) {
	s.mu.Lock()
	rec, ok := s.devices[deviceID]
	if !ok || rec.PushToStartToken == "" {
		s.mu.Unlock()
		return
	}
	if badToken != "" && rec.PushToStartToken != badToken {
		s.mu.Unlock()
		return
	}
	rec.PushToStartToken = ""
	rec.UpdatedAt = time.Now()
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// RemoveDevice purges all push tokens associated with a paired device.
func (s *PushDeviceStore) RemoveDevice(deviceID string) {
	s.mu.Lock()
	if _, ok := s.devices[deviceID]; !ok {
		s.mu.Unlock()
		return
	}
	delete(s.devices, deviceID)
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// ClearAll removes all push device records.
func (s *PushDeviceStore) ClearAll() {
	s.mu.Lock()
	if len(s.devices) == 0 {
		s.mu.Unlock()
		return
	}
	s.devices = make(map[string]*PushDeviceRecord)
	seq, data, marshalErr := s.prepareSaveLocked()
	s.mu.Unlock()
	_ = s.commitSave(seq, data, marshalErr)
}

// ListAlertTargets returns all Apple devices (iOS and watchOS) with an active alert device token and notifications enabled.
func (s *PushDeviceStore) ListAlertTargets() []APNsAlertTarget {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []APNsAlertTarget
	for _, rec := range s.devices {
		if rec.NotificationsEnabled && rec.APNSDeviceToken != "" {
			out = append(out, APNsAlertTarget{
				DeviceID:         rec.DeviceID,
				Platform:         rec.Platform,
				TopicSuffix:      apnsTopicSuffixForPlatform(rec.Platform),
				Token:            rec.APNSDeviceToken,
				Env:              normalizeAPNSEnv(rec.APNSEnv),
				SoundComplete:    rec.SoundComplete,
				SoundAction:      rec.SoundAction,
				SoundError:       rec.SoundError,
				Lang:             i18n.NormalizeLang(rec.Lang),
				RawLocale:        rec.RawLocale,
				ShowGatewayLabel: rec.ShowGatewayLabel,
				GatewayLabel:     rec.GatewayLabel,
			})
		}
	}
	return out
}

// ListLiveActivityTargets returns per-device targets for a cascade:
// if a device has an active update token for cascadeID, it returns that update target (IsStart=false);
// otherwise, if the device has a push-to-start token and includeStart is true (and no active run start was already sent),
// it returns the start target (IsStart=true).
func (s *PushDeviceStore) ListLiveActivityTargets(cascadeID string, includeStart bool) []APNsLiveActivityTarget {
	return s.ListLiveActivityTargetsAt(cascadeID, includeStart, s.now())
}

// ListLiveActivityTargetsAt behaves like ListLiveActivityTargets using an explicit reference clock
// for ActivityStartedAt (which callers stamp via MarkLiveActivityStarted), while evaluating
// ActivityTokens TTL against s.now() (the same clock UpsertLiveActivityToken uses to stamp ActivityUpdatedAt).
func (s *PushDeviceStore) ListLiveActivityTargetsAt(cascadeID string, includeStart bool, now time.Time) []APNsLiveActivityTarget {
	s.mu.RLock()
	defer s.mu.RUnlock()
	storeNow := s.now()
	refNow := now
	if refNow.IsZero() {
		refNow = storeNow
	}
	var out []APNsLiveActivityTarget
	for _, rec := range s.devices {
		if !rec.LiveActivitiesEnabled {
			continue
		}
		env := normalizeAPNSEnv(rec.APNSEnv)
		lang := i18n.NormalizeLang(rec.Lang)
		if tok := rec.ActivityTokens[cascadeID]; tok != "" && !isActivityTokenExpired(rec, cascadeID, storeNow) {
			out = append(out, APNsLiveActivityTarget{
				DeviceID:         rec.DeviceID,
				CascadeID:        cascadeID,
				Token:            tok,
				Env:              env,
				Lang:             lang,
				RawLocale:        rec.RawLocale,
				ShowGatewayLabel: rec.ShowGatewayLabel,
				GatewayLabel:     rec.GatewayLabel,
				IsStart:          false,
			})
		} else if includeStart && rec.PushToStartToken != "" {
			if startedTs := rec.ActivityStartedAt[cascadeID]; startedTs > 0 && refNow.Sub(time.Unix(startedTs, 0)) < liveActivityStartRunTTL {
				continue
			}
			out = append(out, APNsLiveActivityTarget{
				DeviceID:         rec.DeviceID,
				CascadeID:        cascadeID,
				Token:            rec.PushToStartToken,
				Env:              env,
				Lang:             lang,
				RawLocale:        rec.RawLocale,
				ShowGatewayLabel: rec.ShowGatewayLabel,
				GatewayLabel:     rec.GatewayLabel,
				IsStart:          true,
			})
		}
	}
	return out
}

// HasAlertTargets reports whether at least one iOS device is ready to receive alert pushes.
func (s *PushDeviceStore) HasAlertTargets() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, rec := range s.devices {
		if rec.NotificationsEnabled && rec.APNSDeviceToken != "" {
			return true
		}
	}
	return false
}

// HasLiveActivityTargets reports whether at least one iOS device can receive Live Activity updates or push-to-start.
func (s *PushDeviceStore) HasLiveActivityTargets() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	storeNow := s.now()
	for _, rec := range s.devices {
		if !rec.LiveActivitiesEnabled {
			continue
		}
		if rec.PushToStartToken != "" {
			return true
		}
		for cid, tok := range rec.ActivityTokens {
			if tok != "" && !isActivityTokenExpired(rec, cid, storeNow) {
				return true
			}
		}
	}
	return false
}

// ActiveDeviceCount returns the count of registered iOS devices holding at least one valid push token.
func (s *PushDeviceStore) ActiveDeviceCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for _, rec := range s.devices {
		if rec.APNSDeviceToken != "" || rec.PushToStartToken != "" || len(rec.ActivityTokens) > 0 {
			count++
		}
	}
	return count
}

func (s *PushDeviceStore) load() error {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	var list []*PushDeviceRecord
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	prunedAny := false
	s.devices = make(map[string]*PushDeviceRecord, len(list))
	for _, rec := range list {
		if rec == nil || rec.DeviceID == "" {
			continue
		}
		if rec.ActivityTokens == nil {
			rec.ActivityTokens = make(map[string]string)
		}
		if rec.ActivityUpdatedAt == nil {
			rec.ActivityUpdatedAt = make(map[string]int64)
		}
		if rec.ActivityStartedAt == nil {
			rec.ActivityStartedAt = make(map[string]int64)
		}
		if pruneActivityTokensLockedAt(rec, now) {
			rec.UpdatedAt = now
			prunedAny = true
		}
		s.devices[rec.DeviceID] = rec
	}
	if prunedAny && s.filePath != "" {
		if err := s.saveLocked(); err != nil {
			slog.Warn("[PushStore] failed to persist pruned expired activity tokens on load", "path", s.filePath, "err", err)
		}
	}
	return nil
}

func (s *PushDeviceStore) prepareSaveLocked() (uint64, []byte, error) {
	if s.filePath == "" {
		return 0, nil, nil
	}
	list := make([]*PushDeviceRecord, 0, len(s.devices))
	for _, rec := range s.devices {
		list = append(list, rec)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].DeviceID < list[j].DeviceID })
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return 0, nil, err
	}
	s.saveSeq++
	return s.saveSeq, data, nil
}

func (s *PushDeviceStore) commitSave(seq uint64, data []byte, marshalErr error) error {
	if marshalErr != nil {
		return marshalErr
	}
	if len(data) == 0 || s.filePath == "" {
		return nil
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	if seq <= s.persistedSeq {
		return nil
	}
	if err := securefile.WriteFileAtomic(s.filePath, data); err != nil {
		return err
	}
	s.persistedSeq = seq
	return nil
}

func (s *PushDeviceStore) saveLocked() error {
	seq, data, err := s.prepareSaveLocked()
	return s.commitSave(seq, data, err)
}

// WaitPendingWrites blocks until any in-flight atomic disk write completes.
func (s *PushDeviceStore) WaitPendingWrites() {
	if s == nil {
		return
	}
	s.persistMu.Lock()
	s.persistMu.Unlock()
}
