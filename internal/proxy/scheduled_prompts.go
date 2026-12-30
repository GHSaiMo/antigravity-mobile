package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

const (
	ScheduledStatusScheduled   = "scheduled"
	ScheduledStatusDispatching = "dispatching"
	ScheduledStatusMissed      = "missed"
	ScheduledStatusFailed      = "failed"

	ScheduledErrCodeMissed           = "scheduled_missed"
	ScheduledErrCodeConversationBusy = "conversation_busy"

	maxScheduledPromptsPerCascade = 20
	maxScheduledPromptsTotal      = 200
	minScheduledLeadTime          = 30 * time.Second
	maxScheduledHorizon           = 30 * 24 * time.Hour

	maxScheduledPromptBodyBytes       = 25 << 20
	maxScheduledPromptUpdateBodyBytes = 2 << 20
	maxScheduledPromptEntryBytes      = 512 << 10
	maxScheduledPromptsTotalBytes     = 16 << 20

	scheduledPromptRateLimitMaxRetries = 3
)

var allowedScheduledPayloadKeys = map[string]struct{}{
	"cascadeId":          {},
	"items":              {},
	"text":               {},
	"media":              {},
	"mediaAttachmentIds": {},
	"attachments":        {},
	"contextItems":       {},
	"metadata":           {},
	"cascadeConfig":      {},
	"model":              {},
	"artifactComments":   {},
	"clientType":         {},
	"agentSpec":          {},
}

func sanitizeScheduledPayloadMap(payload map[string]interface{}) map[string]interface{} {
	if payload == nil {
		return make(map[string]interface{})
	}
	clean := make(map[string]interface{}, len(payload))
	for k, v := range payload {
		if _, allowed := allowedScheduledPayloadKeys[k]; allowed {
			clean[k] = v
		}
	}
	return clean
}

func measureScheduledEntryBytes(e scheduledPromptEntry) int {
	b, err := json.Marshal(e)
	if err != nil {
		return 0
	}
	return len(b)
}

func totalScheduledBytesLocked() int {
	total := 0
	for _, list := range schedPromptsByCascade {
		for i := range list {
			if list[i].persistedBytes <= 0 {
				list[i].persistedBytes = measureScheduledEntryBytes(list[i])
			}
			total += list[i].persistedBytes
		}
	}
	return total
}

func mergeUniqueAttachmentIDs(base []string, extra []string) []string {
	if len(extra) == 0 {
		return base
	}
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, id := range base {
		clean := strings.ToLower(strings.TrimSpace(id))
		if clean == "" {
			continue
		}
		if _, dup := seen[clean]; !dup {
			seen[clean] = struct{}{}
			out = append(out, clean)
		}
	}
	for _, id := range extra {
		clean := strings.ToLower(strings.TrimSpace(id))
		if clean == "" {
			continue
		}
		if _, dup := seen[clean]; !dup {
			seen[clean] = struct{}{}
			out = append(out, clean)
		}
	}
	return out
}

// Overridable in tests (synchronized via schedClockMu).
var (
	schedClockMu                 sync.RWMutex
	scheduledPromptGraceWindow   = 20 * time.Minute
	scheduledPromptTickInterval  = 2 * time.Second
	scheduledPromptNow           = time.Now
	scheduledPromptRateBackoffs  = []time.Duration{1 * time.Minute, 2 * time.Minute, 5 * time.Minute}
	scheduledPromptTransBackoffs = []time.Duration{10 * time.Second, 30 * time.Second, 60 * time.Second, 2 * time.Minute}
)

func getScheduledPromptNow() time.Time {
	schedClockMu.RLock()
	fn := scheduledPromptNow
	schedClockMu.RUnlock()
	if fn == nil {
		return time.Now()
	}
	return fn()
}

func setScheduledPromptNow(fn func() time.Time) {
	schedClockMu.Lock()
	if fn == nil {
		scheduledPromptNow = time.Now
	} else {
		scheduledPromptNow = fn
	}
	schedClockMu.Unlock()
}

func getScheduledPromptGraceWindow() time.Duration {
	schedClockMu.RLock()
	d := scheduledPromptGraceWindow
	schedClockMu.RUnlock()
	return d
}

func setScheduledPromptGraceWindow(d time.Duration) {
	schedClockMu.Lock()
	scheduledPromptGraceWindow = d
	schedClockMu.Unlock()
}

func getScheduledPromptTickInterval() time.Duration {
	schedClockMu.RLock()
	d := scheduledPromptTickInterval
	schedClockMu.RUnlock()
	if d <= 0 {
		return 2 * time.Second
	}
	return d
}

// ScheduledPromptErrorSink is an optional extension of NotificationSink invoked when
// a scheduled prompt transitions into missed or failed status so mobile/webhook devices
// receive a single deduplicated error alert.
type ScheduledPromptErrorSink interface {
	OnScheduledPromptError(cascadeID, title, itemID, errorKind, errorCode, errorMessage string, deliverAtMs int64)
}

// ScheduledPromptItem is the client-facing wire representation of one scheduled prompt.
type ScheduledPromptItem struct {
	ID              string   `json:"id"`
	CascadeID       string   `json:"cascadeId"`
	ClientMessageID string   `json:"clientMessageId,omitempty"`
	Text            string   `json:"text"`
	DeliverAtMs     int64    `json:"deliverAtMs"`
	CreatedAtMs     int64    `json:"createdAtMs"`
	UpdatedAtMs     int64    `json:"updatedAtMs,omitempty"`
	TriggerKind     string   `json:"triggerKind,omitempty"` // custom | preset_15m | preset_1h | preset_3h | quota_reset_5h | tomorrow_morning
	Status          string   `json:"status"`                // scheduled | dispatching | missed | failed
	MissedAtMs      int64    `json:"missedAtMs,omitempty"`
	ErrorCode       string   `json:"errorCode,omitempty"`
	LastError       string   `json:"lastError,omitempty"`
	TargetModel     string   `json:"targetModel,omitempty"`
	TargetModelName string   `json:"targetModelName,omitempty"`
	Media           []string `json:"media,omitempty"`
	ImageURLs       []string `json:"imageUrls,omitempty"`
	AttachmentCount int      `json:"attachmentCount,omitempty"`
}

// ScheduledPromptsResponse is returned by GET /gateway/scheduled-prompts.
type ScheduledPromptsResponse struct {
	Items          []ScheduledPromptItem `json:"items"`
	GraceWindowSec int                   `json:"graceWindowSec"`
	ServerNowMs    int64                 `json:"serverNowMs"`
}

type scheduledPromptEntry struct {
	ID                 string                 `json:"id"`
	CascadeID          string                 `json:"cascadeId"`
	ClientMessageID    string                 `json:"clientMessageId,omitempty"`
	Text               string                 `json:"text"`
	DeliverAtMs        int64                  `json:"deliverAtMs"`
	CreatedAtMs        int64                  `json:"createdAtMs"`
	UpdatedAtMs        int64                  `json:"updatedAtMs,omitempty"`
	TriggerKind        string                 `json:"triggerKind,omitempty"`
	Status             string                 `json:"status"`
	MissedAtMs         int64                  `json:"missedAtMs,omitempty"`
	ErrorCode          string                 `json:"errorCode,omitempty"`
	LastError          string                 `json:"lastError,omitempty"`
	RawLastError       string                 `json:"rawLastError,omitempty"`
	TargetModel        string                 `json:"targetModel,omitempty"`
	TargetModelName    string                 `json:"targetModelName,omitempty"`
	UILang             string                 `json:"uiLang,omitempty"`
	Media              []string               `json:"media,omitempty"`
	ImageURLs          []string               `json:"imageUrls,omitempty"`
	MediaAttachmentIDs []string               `json:"mediaAttachmentIds,omitempty"`
	FileAttachmentIDs  []string               `json:"fileAttachmentIds,omitempty"`
	AttachmentCount    int                    `json:"attachmentCount,omitempty"`
	Payload            map[string]interface{}        `json:"payload"`
	CreateParams       *ScheduledCascadeCreateParams `json:"createParams,omitempty"`
	CreatedForSchedule bool                          `json:"createdForSchedule,omitempty"`
	RecreatedOnce      bool                          `json:"recreatedOnce,omitempty"`
	Attempts           int                           `json:"attempts,omitempty"`
	RateLimitAttempts  int                    `json:"rateLimitAttempts,omitempty"`
	NextRetryAtMs      int64                  `json:"nextRetryAtMs,omitempty"`
	ErrorNotifiedAtMs  int64                  `json:"errorNotifiedAtMs,omitempty"`
	LastBusyObserved   bool                   `json:"lastBusyObserved,omitempty"`
	persistedBytes     int                    `json:"-"`
}

type scheduledPromptsDiskSnapshot struct {
	Version int                               `json:"version"`
	Items   map[string][]scheduledPromptEntry `json:"items"`
}

type scheduledPersistWrite struct {
	path string
	seq  uint64
	snap *scheduledPromptsDiskSnapshot
}

var (
	schedPromptMu           sync.RWMutex
	schedPromptPersistMu    sync.Mutex
	schedPromptLoaded       bool
	schedPromptDir          string
	schedPromptsByCascade   = make(map[string][]scheduledPromptEntry)
	schedDispatchingIDs     = make(map[string]bool)
	schedPromptPersistSeq   uint64
	schedPromptPersistedSeq uint64
)

func scheduledPromptsFilePath(dir string) string {
	return filepath.Join(dir, "scheduled_prompts.json")
}

func resetScheduledPromptsStateForTest() {
	schedPromptMu.Lock()
	schedPromptLoaded = false
	schedPromptDir = ""
	schedPromptsByCascade = make(map[string][]scheduledPromptEntry)
	schedDispatchingIDs = make(map[string]bool)
	schedPromptPersistSeq = 0
	schedPromptMu.Unlock()
	schedPromptPersistMu.Lock()
	schedPromptPersistedSeq = 0
	schedPromptPersistMu.Unlock()
}

func ensureScheduledPromptsLoadedLocked() {
	dir := config.GetDataDir()
	if schedPromptLoaded && schedPromptDir == dir {
		return
	}
	schedPromptLoaded = true
	schedPromptDir = dir
	schedPromptsByCascade = make(map[string][]scheduledPromptEntry)
	schedDispatchingIDs = make(map[string]bool)

	raw, err := os.ReadFile(scheduledPromptsFilePath(dir))
	if err != nil || len(raw) == 0 {
		return
	}
	var snap scheduledPromptsDiskSnapshot
	if json.Unmarshal(raw, &snap) != nil || snap.Items == nil {
		return
	}
	for cid, list := range snap.Items {
		cleanCID := strings.TrimSpace(cid)
		if cleanCID == "" || len(list) == 0 {
			continue
		}
		valid := make([]scheduledPromptEntry, 0, len(list))
		for _, item := range list {
			item.ID = strings.TrimSpace(item.ID)
			item.CascadeID = cleanCID
			if item.ID == "" || item.DeliverAtMs <= 0 {
				continue
			}
			// Recover mid-flight entries after process restart back to scheduled.
			if item.Status == ScheduledStatusDispatching || item.Status == "" {
				item.Status = ScheduledStatusScheduled
			}
			item.persistedBytes = measureScheduledEntryBytes(item)
			valid = append(valid, item)
		}
		if len(valid) > 0 {
			sortScheduledEntries(valid)
			schedPromptsByCascade[cleanCID] = valid
		}
	}
}

func prepareScheduledPromptsPersistLocked() scheduledPersistWrite {
	dir := schedPromptDir
	if dir == "" {
		dir = config.GetDataDir()
		schedPromptDir = dir
	}
	schedPromptPersistSeq++
	seq := schedPromptPersistSeq
	snap := &scheduledPromptsDiskSnapshot{
		Version: 1,
		Items:   make(map[string][]scheduledPromptEntry, len(schedPromptsByCascade)),
	}
	for cid, list := range schedPromptsByCascade {
		if len(list) == 0 {
			continue
		}
		cp := make([]scheduledPromptEntry, len(list))
		copy(cp, list)
		snap.Items[cid] = cp
	}
	return scheduledPersistWrite{
		path: scheduledPromptsFilePath(dir),
		seq:  seq,
		snap: snap,
	}
}

func commitScheduledPromptsPersist(w scheduledPersistWrite) {
	if w.path == "" || w.snap == nil {
		return
	}
	schedPromptPersistMu.Lock()
	defer schedPromptPersistMu.Unlock()
	if w.seq <= schedPromptPersistedSeq {
		return
	}
	data, err := json.Marshal(w.snap)
	if err != nil || len(data) == 0 {
		if err != nil {
			slog.Warn("[ScheduledPrompts] failed marshaling scheduled_prompts.json", "err", err)
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(w.path), 0o700); err != nil {
		slog.Warn("[ScheduledPrompts] failed creating data dir", "err", err)
		return
	}
	if err := writeFileAtomic(w.path, data, 0o600); err != nil {
		slog.Warn("[ScheduledPrompts] failed persisting scheduled_prompts.json", "err", err)
		return
	}
	schedPromptPersistedSeq = w.seq
}

func generateScheduledPromptID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "sched-" + hex.EncodeToString(b[:])
}

func isScheduledEntryErrorStatus(status string) bool {
	return status == ScheduledStatusMissed || status == ScheduledStatusFailed
}

func sortScheduledEntries(list []scheduledPromptEntry) {
	sort.SliceStable(list, func(i, j int) bool {
		errI := isScheduledEntryErrorStatus(list[i].Status)
		errJ := isScheduledEntryErrorStatus(list[j].Status)
		if errI != errJ {
			return errI // Missed / failed entries pinned to top
		}
		if list[i].DeliverAtMs != list[j].DeliverAtMs {
			return list[i].DeliverAtMs < list[j].DeliverAtMs
		}
		return list[i].CreatedAtMs < list[j].CreatedAtMs
	})
}

func scheduledEntryToWire(e scheduledPromptEntry) ScheduledPromptItem {
	return scheduledEntryToWireForLang(e, "")
}

func scheduledEntryToWireForLang(e scheduledPromptEntry, uiLang string) ScheduledPromptItem {
	attCount := e.AttachmentCount
	if attCount == 0 {
		attCount = len(e.MediaAttachmentIDs) + len(e.FileAttachmentIDs)
	}
	lastErr := e.LastError
	if isScheduledEntryErrorStatus(e.Status) {
		lang := strings.TrimSpace(uiLang)
		if lang == "" {
			lang = e.UILang
		}
		lastErr = FormatScheduledErrorSummary(lang, e.Status, e.ErrorCode, e.rawErrorForFormat(), e.DeliverAtMs)
	}
	return ScheduledPromptItem{
		ID:              e.ID,
		CascadeID:       e.CascadeID,
		ClientMessageID: e.ClientMessageID,
		Text:            e.Text,
		DeliverAtMs:     e.DeliverAtMs,
		CreatedAtMs:     e.CreatedAtMs,
		UpdatedAtMs:     e.UpdatedAtMs,
		TriggerKind:     e.TriggerKind,
		Status:          e.Status,
		MissedAtMs:      e.MissedAtMs,
		ErrorCode:       e.ErrorCode,
		LastError:       lastErr,
		TargetModel:     e.TargetModel,
		TargetModelName: e.TargetModelName,
		Media:           append([]string(nil), e.Media...),
		ImageURLs:       append([]string(nil), e.ImageURLs...),
		AttachmentCount: attCount,
	}
}

func extractAttachmentIDsFromRawMap(rawMap map[string]interface{}) (mediaIDs []string, fileIDs []string) {
	if rawMap == nil {
		return nil, nil
	}
	seenM := make(map[string]struct{})
	seenF := make(map[string]struct{})
	if list, ok := rawMap["mediaAttachmentIds"].([]interface{}); ok {
		for _, v := range list {
			if s, ok := v.(string); ok {
				clean := strings.ToLower(strings.TrimSpace(s))
				if attachmentIDPattern.MatchString(clean) {
					if _, dup := seenM[clean]; !dup {
						seenM[clean] = struct{}{}
						mediaIDs = append(mediaIDs, clean)
					}
				}
			}
		}
	}
	if list, ok := rawMap["attachments"].([]interface{}); ok {
		for _, item := range list {
			var rawID string
			switch v := item.(type) {
			case string:
				rawID = v
			case map[string]interface{}:
				if s, ok := v["id"].(string); ok {
					rawID = s
				} else if s, ok := v["attachmentId"].(string); ok {
					rawID = s
				}
			}
			clean := strings.ToLower(strings.TrimSpace(rawID))
			if attachmentIDPattern.MatchString(clean) {
				if _, dup := seenF[clean]; !dup {
					seenF[clean] = struct{}{}
					fileIDs = append(fileIDs, clean)
				}
			}
		}
	}
	return mediaIDs, fileIDs
}

// ActiveScheduledAttachmentIDs returns all inbox attachment IDs referenced by persisted
// scheduled prompts so CleanupInbox never garbage-collects files scheduled >24h ahead.
func ActiveScheduledAttachmentIDs() map[string]struct{} {
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	var out map[string]struct{}
	for _, list := range schedPromptsByCascade {
		for _, item := range list {
			for _, id := range item.MediaAttachmentIDs {
				clean := strings.ToLower(strings.TrimSpace(id))
				if clean != "" {
					if out == nil {
						out = make(map[string]struct{})
					}
					out[clean] = struct{}{}
				}
			}
			for _, id := range item.FileAttachmentIDs {
				clean := strings.ToLower(strings.TrimSpace(id))
				if clean != "" {
					if out == nil {
						out = make(map[string]struct{})
					}
					out[clean] = struct{}{}
				}
			}
		}
	}
	schedPromptMu.Unlock()
	return out
}

// GetScheduledPrompts returns the sorted wire list for cascadeID (or all cascades when empty).
func (p *Proxy) GetScheduledPrompts(cascadeID string) []ScheduledPromptItem {
	return p.GetScheduledPromptsForLang(cascadeID, "")
}

// GetScheduledPromptsForLang returns the sorted wire list for cascadeID (or all cascades when empty),
// dynamically localizing any missed/failed error summaries into uiLang across all 20 gateway locales.
func (p *Proxy) GetScheduledPromptsForLang(cascadeID, uiLang string) []ScheduledPromptItem {
	cid := strings.TrimSpace(cascadeID)
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	var out []ScheduledPromptItem
	if cid != "" {
		list := schedPromptsByCascade[cid]
		if len(list) > 0 {
			cp := make([]scheduledPromptEntry, len(list))
			copy(cp, list)
			sortScheduledEntries(cp)
			out = make([]ScheduledPromptItem, 0, len(cp))
			for _, e := range cp {
				out = append(out, scheduledEntryToWireForLang(e, uiLang))
			}
		}
	} else {
		var all []scheduledPromptEntry
		for _, list := range schedPromptsByCascade {
			all = append(all, list...)
		}
		sortScheduledEntries(all)
		out = make([]ScheduledPromptItem, 0, len(all))
		for _, e := range all {
			out = append(out, scheduledEntryToWireForLang(e, uiLang))
		}
	}
	schedPromptMu.Unlock()
	if out == nil {
		return []ScheduledPromptItem{}
	}
	return out
}

// RemoveScheduledPromptsForCascade deletes all scheduled prompts belonging to a deleted cascade.
func RemoveScheduledPromptsForCascade(cascadeID string) int {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return 0
	}
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	prev := len(schedPromptsByCascade[cid])
	if prev == 0 {
		schedPromptMu.Unlock()
		return 0
	}
	delete(schedPromptsByCascade, cid)
	w := prepareScheduledPromptsPersistLocked()
	schedPromptMu.Unlock()
	commitScheduledPromptsPersist(w)
	return prev
}

// HasScheduledPrompts reports whether cascadeID currently has any persisted scheduled prompts.
func (p *Proxy) HasScheduledPrompts(cascadeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return false
	}
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	has := len(schedPromptsByCascade[cid]) > 0
	schedPromptMu.Unlock()
	return has
}

// ScheduledSummarySignature returns a fast change hash of scheduled prompt state for cascadeID
// so per-ID summary caches invalidate whenever items are created, edited, missed, failed, or cleared.
func (p *Proxy) ScheduledSummarySignature(cascadeID string) uint64 {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return 0
	}
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	list := schedPromptsByCascade[cid]
	if len(list) == 0 {
		schedPromptMu.Unlock()
		return 0
	}
	h := newFNV64()
	h.num(len(list))
	for i := range list {
		e := &list[i]
		h.str(e.ID)
		h.str(e.Status)
		h.i64(e.DeliverAtMs)
		h.str(e.ErrorCode)
		h.str(e.LastError)
		h.str(e.RawLastError)
	}
	schedPromptMu.Unlock()
	return uint64(h)
}

func formatScheduledClockHHMM(ms int64) string {
	if ms <= 0 {
		return "--:--"
	}
	return time.UnixMilli(ms).Local().Format("15:04")
}

func isStructuredScheduledError(status, errorCode string) bool {
	if status == ScheduledStatusMissed {
		return true
	}
	switch errorCode {
	case ErrCodeUpstreamFiveHourLimit, ErrCodeUpstreamRateLimited,
		ErrCodeUpstreamAuthExpired, ErrCodeGeminiAPIKeyError,
		ErrCodeUpstreamContextOverflow, ErrCodePayloadTooLarge,
		ErrCodeUpstreamUnavailable, ErrCodeUpstreamProxyError:
		return true
	default:
		return false
	}
}

func (e scheduledPromptEntry) rawErrorForFormat() string {
	if raw := strings.TrimSpace(e.RawLastError); raw != "" {
		return raw
	}
	if isStructuredScheduledError(e.Status, e.ErrorCode) {
		return ""
	}
	return strings.TrimSpace(e.LastError)
}

// FormatScheduledErrorSummary renders a concise, 20-locale error or missed summary for
// conversation cards, scheduled-prompt lists, and per-device push alerts.
func FormatScheduledErrorSummary(lang, status, errorCode, lastError string, deliverAtMs int64) string {
	clock := formatScheduledClockHHMM(deliverAtMs)
	norm := i18n.ResolveLang(lang)

	if status == ScheduledStatusMissed {
		if errorCode == ScheduledErrCodeConversationBusy {
			return i18n.CatKVFor(norm, "proxy.scheduled.error.missed_busy", "clock", clock)
		}
		return i18n.CatKVFor(norm, "proxy.scheduled.error.missed", "clock", clock)
	}

	switch errorCode {
	case ErrCodeUpstreamFiveHourLimit, ErrCodeUpstreamRateLimited:
		return i18n.CatFor(norm, "proxy.scheduled.error.five_hour_limit")
	case ErrCodeUpstreamAuthExpired, ErrCodeGeminiAPIKeyError:
		return i18n.CatFor(norm, "proxy.scheduled.error.auth_expired")
	case ErrCodeUpstreamContextOverflow, ErrCodePayloadTooLarge:
		return i18n.CatFor(norm, "proxy.scheduled.error.context_overflow")
	case ErrCodeUpstreamUnavailable, ErrCodeUpstreamProxyError:
		return i18n.CatFor(norm, "proxy.scheduled.error.upstream_unavailable")
	default:
		if trimmed := strings.TrimSpace(lastError); trimmed != "" {
			if runes := []rune(trimmed); len(runes) > 64 {
				trimmed = string(runes[:61]) + "..."
			}
			return i18n.CatKVFor(norm, "proxy.scheduled.error.failed_detail", "detail", trimmed)
		}
		return i18n.CatFor(norm, "proxy.scheduled.error.failed_generic")
	}
}

// ApplyScheduledSummaryFields stamps lightweight scheduled-prompt counts and error descriptors
// onto a conversation summary map BEFORE ComputeCanonicalSummaryState evaluates triage buckets.
func (p *Proxy) ApplyScheduledSummaryFields(cascadeID string, s map[string]interface{}, uiLang string) {
	if s == nil {
		return
	}
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		delete(s, "scheduledCount")
		delete(s, "scheduledNextAtMs")
		delete(s, "scheduledErrorCount")
		delete(s, "scheduledErrorKind")
		delete(s, "scheduledErrorMessage")
		return
	}
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	list := schedPromptsByCascade[cid]
	if len(list) == 0 {
		schedPromptMu.Unlock()
		delete(s, "scheduledCount")
		delete(s, "scheduledNextAtMs")
		delete(s, "scheduledErrorCount")
		delete(s, "scheduledErrorKind")
		delete(s, "scheduledErrorMessage")
		return
	}
	total := len(list)
	var nextAtMs int64
	errCount := 0
	var primaryErr *scheduledPromptEntry
	var fallbackTitle string
	for i := range list {
		e := list[i]
		if fallbackTitle == "" {
			if cleanTxt := strings.Join(strings.Fields(strings.TrimSpace(e.Text)), " "); cleanTxt != "" {
				if runes := []rune(cleanTxt); len(runes) > 48 {
					fallbackTitle = string(runes[:45]) + "..."
				} else {
					fallbackTitle = cleanTxt
				}
			}
		}
		if isScheduledEntryErrorStatus(e.Status) {
			errCount++
			if primaryErr == nil ||
				(primaryErr.Status != ScheduledStatusMissed && e.Status == ScheduledStatusMissed) ||
				(primaryErr.Status == e.Status && e.DeliverAtMs < primaryErr.DeliverAtMs) {
				cp := e
				primaryErr = &cp
			}
		} else if e.DeliverAtMs > 0 && (nextAtMs == 0 || e.DeliverAtMs < nextAtMs) {
			nextAtMs = e.DeliverAtMs
		}
	}
	schedPromptMu.Unlock()

	s["scheduledCount"] = total
	if nextAtMs > 0 {
		s["scheduledNextAtMs"] = nextAtMs
	} else {
		delete(s, "scheduledNextAtMs")
	}
	if summaryStepCount(s["stepCount"]) == 0 && fallbackTitle != "" {
		hasTitle := false
		if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
			if t, ok := ann["title"].(string); ok && strings.TrimSpace(t) != "" {
				hasTitle = true
			}
		}
		if !hasTitle {
			if sm, ok := s["summary"].(string); ok && strings.TrimSpace(sm) != "" {
				hasTitle = true
			}
		}
		if !hasTitle {
			s["summary"] = fallbackTitle
		}
	}
	if errCount > 0 && primaryErr != nil {
		lang := strings.TrimSpace(uiLang)
		if lang == "" {
			lang = primaryErr.UILang
		}
		s["scheduledErrorCount"] = errCount
		s["scheduledErrorKind"] = primaryErr.Status
		s["scheduledErrorMessage"] = FormatScheduledErrorSummary(lang, primaryErr.Status, primaryErr.ErrorCode, primaryErr.rawErrorForFormat(), primaryErr.DeliverAtMs)
	} else {
		delete(s, "scheduledErrorCount")
		delete(s, "scheduledErrorKind")
		delete(s, "scheduledErrorMessage")
	}
}

func (p *Proxy) notifyScheduledStateChanged(cascadeID string) {
	if p == nil {
		return
	}
	p.invalidateAllTrajectories()
	p.events.notifyEnrichedChange()
	if cascadeID != "" {
		p.notifyStreamTouch(cascadeID)
	}
}

func (p *Proxy) emitScheduledPromptErrorOnce(entry scheduledPromptEntry) {
	if p == nil || !isScheduledEntryErrorStatus(entry.Status) {
		return
	}
	nowMs := getScheduledPromptNow().UnixMilli()
	// Atomically claim one-time notification so restarts or concurrent ticks never spam alerts.
	claimed := false
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	list := schedPromptsByCascade[entry.CascadeID]
	for i := range list {
		if list[i].ID == entry.ID {
			if list[i].ErrorNotifiedAtMs == 0 {
				list[i].ErrorNotifiedAtMs = nowMs
				claimed = true
			}
			break
		}
	}
	var w scheduledPersistWrite
	if claimed {
		w = prepareScheduledPromptsPersistLocked()
	}
	schedPromptMu.Unlock()
	if !claimed {
		return
	}
	commitScheduledPromptsPersist(w)

	title := strings.TrimSpace(getCachedCascadeTitleAny(entry.CascadeID))
	if title == "" {
		title = "Multigravity"
	}
	rawErr := entry.rawErrorForFormat()
	msg := FormatScheduledErrorSummary(entry.UILang, entry.Status, entry.ErrorCode, rawErr, entry.DeliverAtMs)
	p.BroadcastAlertEvent("error", entry.CascadeID, title, msg)

	if sink := p.NotificationSink(); sink != nil {
		if schedSink, ok := sink.(ScheduledPromptErrorSink); ok {
			schedSink.OnScheduledPromptError(entry.CascadeID, title, entry.ID, entry.Status, entry.ErrorCode, rawErr, entry.DeliverAtMs)
		}
	}
}

func normalizeScheduledTriggerKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "preset_15m", "preset_1h", "preset_3h", "quota_reset_5h", "tomorrow_morning", "custom":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "custom"
	}
}

func validateDeliverAtMs(deliverAtMs int64, now time.Time) error {
	if deliverAtMs <= 0 {
		return errors.New("deliverAtMs is required")
	}
	target := time.UnixMilli(deliverAtMs)
	if target.Before(now.Add(minScheduledLeadTime)) {
		return errors.New("scheduled time must be at least 30 seconds in the future")
	}
	if target.After(now.Add(maxScheduledHorizon)) {
		return errors.New("scheduled time cannot be more than 30 days in the future")
	}
	return nil
}

// HandleScheduledPrompts serves:
//   - GET    /gateway/scheduled-prompts[?cascadeId=...]
//   - POST   /gateway/scheduled-prompts
//   - PUT    /gateway/scheduled-prompts/{id}
//   - DELETE /gateway/scheduled-prompts/{id}
//   - POST   /gateway/scheduled-prompts/{id}/send-now
func (p *Proxy) HandleScheduledPrompts(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/gateway/scheduled-prompts" || path == "/gateway/scheduled-prompts/" {
		switch r.Method {
		case http.MethodGet:
			p.handleListScheduledPrompts(w, r)
		case http.MethodPost:
			p.handleCreateScheduledPrompt(w, r)
		default:
			writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		}
		return
	}

	const prefix = "/gateway/scheduled-prompts/"
	if !strings.HasPrefix(path, prefix) {
		writeJSONError(w, "not found", http.StatusNotFound)
		return
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeJSONError(w, "scheduled prompt id required", http.StatusBadRequest)
		return
	}
	itemID := strings.TrimSpace(parts[0])
	if len(parts) == 2 && parts[1] == "send-now" {
		if r.Method != http.MethodPost {
			writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
			return
		}
		p.handleSendScheduledPromptNow(w, r, itemID)
		return
	}
	if len(parts) > 1 {
		writeJSONError(w, "not found", http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodPut, http.MethodPatch:
		p.handleUpdateScheduledPrompt(w, r, itemID)
	case http.MethodDelete:
		p.handleDeleteScheduledPrompt(w, r, itemID)
	default:
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
	}
}

func (p *Proxy) handleListScheduledPrompts(w http.ResponseWriter, r *http.Request) {
	cid := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
	if cid == "" {
		cid = strings.TrimSpace(r.URL.Query().Get("cascade_id"))
	}
	items := p.GetScheduledPromptsForLang(cid, resolveRequestUILang(r))
	writeJSONStatus(w, http.StatusOK, ScheduledPromptsResponse{
		Items:          items,
		GraceWindowSec: int(getScheduledPromptGraceWindow() / time.Second),
		ServerNowMs:    getScheduledPromptNow().UnixMilli(),
	})
}

func (p *Proxy) handleCreateScheduledPrompt(w http.ResponseWriter, r *http.Request) {
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxScheduledPromptBodyBytes+1))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
			writeJSONError(w, "scheduled prompt payload too large", http.StatusRequestEntityTooLarge)
			return
		}
		writeJSONError(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	if len(bodyBytes) > maxScheduledPromptBodyBytes {
		w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
		writeJSONError(w, "scheduled prompt payload too large", http.StatusRequestEntityTooLarge)
		return
	}
	var rawMap map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &rawMap); err != nil || rawMap == nil {
		writeJSONError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	cascadeID, _ := rawMap["cascadeId"].(string)
	cascadeID = strings.TrimSpace(cascadeID)

	createNewFlag, _ := rawMap["createNew"].(bool)
	rawWS, hasWS := rawMap["workspaceUri"]
	rawPID, hasPID := rawMap["projectId"]
	rawEnvID, hasEnvID := rawMap["environmentId"]
	rawCloud, hasCloud := rawMap["cloud"]
	rawBackend, hasBackend := rawMap["backend"]

	isNewChat := cascadeID == "" && (createNewFlag || hasWS || hasPID || hasEnvID || hasCloud || hasBackend)
	if !isNewChat && (cascadeID == "" || !cascadeIDRe.MatchString(cascadeID)) {
		w.Header().Set(HeaderMgyError, ErrCodeInvalidCascadeID)
		writeJSONError(w, "valid existing cascadeId is required", http.StatusBadRequest)
		return
	}

	var createParams ScheduledCascadeCreateParams
	var resolvedCreateSpec resolvedCascadeCreateSpec
	if isNewChat {
		createParams.WorkspaceURI, _ = rawWS.(string)
		createParams.ProjectID, _ = rawPID.(string)
		createParams.EnvironmentID, _ = rawEnvID.(string)
		createParams.Cloud, _ = rawCloud.(bool)
		createParams.Backend, _ = rawBackend.(string)
	}

	var deliverAtMs int64
	if v, ok := rawMap["deliverAtMs"].(float64); ok {
		deliverAtMs = int64(v)
	}
	now := getScheduledPromptNow()
	if err := validateDeliverAtMs(deliverAtMs, now); err != nil {
		writeJSONError(w, err.Error(), http.StatusBadRequest)
		return
	}

	if isNewChat {
		spec, specStatus, specErr := p.validateAndResolveCascadeCreateParams(createParams)
		if specErr != nil {
			writeJSONError(w, specErr.Error(), specStatus)
			return
		}
		resolvedCreateSpec = spec
	}

	triggerKind, _ := rawMap["triggerKind"].(string)
	triggerKind = normalizeScheduledTriggerKind(triggerKind)
	targetModel, _ := rawMap["model"].(string)
	if targetModel == "" {
		targetModel, _ = rawMap["targetModel"].(string)
	}
	targetModel = strings.TrimSpace(targetModel)
	targetModelName, _ := rawMap["targetModelName"].(string)
	targetModelName = strings.TrimSpace(targetModelName)

	draftScopeKey, _ := rawMap["draftScopeKey"].(string)
	draftScopeKey = strings.TrimSpace(draftScopeKey)

	// Extract client message ID (or mint one for idempotent delivery tracking).
	clientMsgID := strings.TrimSpace(r.Header.Get("X-Client-Message-Id"))
	if clientMsgID == "" {
		if s, ok := rawMap["clientMessageId"].(string); ok {
			clientMsgID = strings.TrimSpace(s)
		}
	}
	if !clientMessageIDRe.MatchString(clientMsgID) {
		clientMsgID = "mgy-sched-" + generateScheduledPromptID()
	}

	// Build a clean upstream-ready payload map (stripping scheduling & new-chat wrapper fields).
	payload := cloneRawPayloadMap(rawMap)
	if payload == nil {
		payload = make(map[string]interface{})
	}
	delete(payload, "deliverAtMs")
	delete(payload, "triggerKind")
	delete(payload, "targetModel")
	delete(payload, "targetModelName")
	delete(payload, "clientMessageId")
	delete(payload, "createNew")
	delete(payload, "workspaceUri")
	delete(payload, "projectId")
	delete(payload, "environmentId")
	delete(payload, "cloud")
	delete(payload, "backend")
	delete(payload, "nodeId")
	if cascadeID != "" {
		payload["cascadeId"] = cascadeID
	} else {
		delete(payload, "cascadeId")
	}

	// Hydrate cloud draft if requested (keeps zero double-upload when client synced draft to gateway).
	_, _, releaseCloudDraft, cloudDraftErr := HydrateCloudDraftForSend(payload, cascadeID, draftScopeKey)
	if releaseCloudDraft != nil {
		defer releaseCloudDraft()
	}
	if cloudDraftErr != nil {
		errCode := ErrCodeDraftStale
		if errors.Is(cloudDraftErr, ErrCloudDraftInFlight) {
			errCode = ErrCodeDraftInFlight
		}
		w.Header().Set(HeaderMgyError, errCode)
		writeJSONStatus(w, http.StatusConflict, map[string]string{
			"code":  errCode,
			"error": cloudDraftErr.Error(),
		})
		return
	}

	// Enforce a strict allowlist of upstream SendUserCascadeMessage keys so legacy duplicate
	// images[] arrays and arbitrary unvalidated blobs can never bloat RAM, disk, or WS frames.
	payload = sanitizeScheduledPayloadMap(payload)

	mediaAttIDs, fileAttIDs := extractAttachmentIDsFromRawMap(payload)

	// Validate and normalize inline images if any are supplied directly.
	if _, imgErr := validateAndNormalizeInlineMediaImages(payload); imgErr != nil {
		w.Header().Set(HeaderMgyError, ErrCodeInvalidImage)
		writeJSONError(w, imgErr.Error(), http.StatusBadRequest)
		return
	}

	// Spill inline media[].inlineData blobs into the host Attachment Inbox and reference them
	// via mediaAttachmentIds so scheduled_prompts.json and WS frames never retain multi-MB base64.
	spilledMediaIDs, spillErr := spillInlineMediaToInbox(payload, 0)
	if spillErr != nil {
		status := http.StatusBadRequest
		errCode := ErrCodeInvalidImage
		if errors.Is(spillErr, errInboxQuotaExceeded) {
			status = http.StatusInsufficientStorage
			errCode = "quota_exceeded"
		}
		w.Header().Set(HeaderMgyError, errCode)
		writeJSONError(w, spillErr.Error(), status)
		return
	}
	mediaAttIDs = mergeUniqueAttachmentIDs(mediaAttIDs, spilledMediaIDs)

	// Synthesize items[] from "text" when missing.
	if items, ok := payload["items"].([]interface{}); !ok || len(items) == 0 {
		if txt, ok := payload["text"].(string); ok && strings.TrimSpace(txt) != "" {
			payload["items"] = []interface{}{map[string]interface{}{"text": strings.TrimSpace(txt)}}
		}
	}
	stripBlankTextItemsForMediaOnly(payload)

	// Validate `@` contextItems and raw scope items upfront so invalid paths fail fast at schedule time.
	if _, ctxErr := appendNormalizedContextItems(payload); ctxErr != nil {
		writeJSONError(w, ctxErr.Error(), http.StatusBadRequest)
		return
	}
	if _, scopeErr := validateRawScopeItemsWithChanged(payload); scopeErr != nil {
		writeJSONError(w, scopeErr.Error(), http.StatusBadRequest)
		return
	}

	uiLang := resolveRequestUILang(r)
	slashScope := slashCommandScope{
		CascadeID:     cascadeID,
		ProjectID:     resolvedCreateSpec.projectID,
		WorkspaceURIs: nonEmptyStrings(resolvedCreateSpec.wsURI),
	}
	if _, slashErr := p.expandSlashCommandsForScopeAndLang(r.Context(), payload, slashScope, uiLang); slashErr != nil {
		w.Header().Set(HeaderMgyError, ErrCodeInvalidSlashCommand)
		writeJSONError(w, slashErr.Error(), http.StatusBadRequest)
		return
	}
	applyClientMessageID(payload, clientMsgID)

	// Keep lightweight media/file IDs in payload for dispatch-time hydration (never embed huge images twice).
	if len(mediaAttIDs) > 0 {
		idsIface := make([]interface{}, len(mediaAttIDs))
		for i, id := range mediaAttIDs {
			idsIface[i] = id
		}
		payload["mediaAttachmentIds"] = idsIface
	}
	if targetModel != "" {
		payload["model"] = targetModel
	}

	displayText, displayMedia, displayImageURLs := extractDisplayFromRawMessage(payload)
	if displayText == "" {
		if t, ok := rawMap["text"].(string); ok {
			displayText = strings.TrimSpace(t)
		}
	}
	if displayText == "" && len(displayMedia) == 0 && len(displayImageURLs) == 0 && len(mediaAttIDs) == 0 && len(fileAttIDs) == 0 {
		writeJSONError(w, "prompt text or attachment is required", http.StatusBadRequest)
		return
	}

	// Derive display image URLs from mediaAttachmentIds so client thumbnails render across devices.
	if len(mediaAttIDs) > 0 {
		seenURL := make(map[string]struct{}, len(displayImageURLs)+len(mediaAttIDs))
		for _, u := range displayImageURLs {
			seenURL[u] = struct{}{}
		}
		for _, id := range mediaAttIDs {
			u := "/api/v1/attachments/" + id
			if _, dup := seenURL[u]; !dup {
				seenURL[u] = struct{}{}
				displayImageURLs = append(displayImageURLs, u)
			}
		}
	}

	// Resolve friendly model display name when omitted.
	if targetModelName == "" && targetModel != "" {
		p.ensureLiveModels(r.Context())
		resolved := liveModels.resolveSendableModelForUpstream(targetModel, p.IsCLIUpstream())
		if resolved.CanonicalName != "" {
			targetModelName = resolved.CanonicalName
		} else {
			targetModelName = targetModel
		}
	}

	attCount := len(mediaAttIDs) + len(fileAttIDs)
	if attCount == 0 {
		attCount = len(displayMedia)
	}

	var persistedCreateParams *ScheduledCascadeCreateParams
	if isNewChat {
		cp := resolvedCreateSpec.toParams()
		persistedCreateParams = &cp
	}

	entry := scheduledPromptEntry{
		ID:                 generateScheduledPromptID(),
		CascadeID:          cascadeID,
		ClientMessageID:    clientMsgID,
		Text:               displayText,
		DeliverAtMs:        deliverAtMs,
		CreatedAtMs:        now.UnixMilli(),
		UpdatedAtMs:        now.UnixMilli(),
		TriggerKind:        triggerKind,
		Status:             ScheduledStatusScheduled,
		TargetModel:        targetModel,
		TargetModelName:    targetModelName,
		UILang:             uiLang,
		Media:              displayMedia,
		ImageURLs:          displayImageURLs,
		MediaAttachmentIDs: mediaAttIDs,
		FileAttachmentIDs:  fileAttIDs,
		AttachmentCount:    attCount,
		Payload:            payload,
		CreateParams:       persistedCreateParams,
		CreatedForSchedule: isNewChat,
	}
	entry.persistedBytes = measureScheduledEntryBytes(entry)
	if entry.persistedBytes > maxScheduledPromptEntryBytes {
		w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
		writeJSONError(w, "scheduled prompt payload exceeds per-entry size limit", http.StatusRequestEntityTooLarge)
		return
	}

	// Pre-check global count & persisted byte capacity before calling upstream StartCascade
	// so failed validations never create orphaned empty conversations.
	if isNewChat {
		schedPromptMu.Lock()
		ensureScheduledPromptsLoadedLocked()
		preTotal := 0
		for _, list := range schedPromptsByCascade {
			preTotal += len(list)
		}
		preBytes := totalScheduledBytesLocked()
		schedPromptMu.Unlock()
		if preTotal >= maxScheduledPromptsTotal {
			writeJSONError(w, fmt.Sprintf("maximum %d total scheduled prompts reached", maxScheduledPromptsTotal), http.StatusConflict)
			return
		}
		if preBytes+entry.persistedBytes > maxScheduledPromptsTotalBytes {
			w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
			writeJSONError(w, "scheduled prompt store size limit reached", http.StatusRequestEntityTooLarge)
			return
		}

		newCID, createErrCode, createStatus, createErr := p.materializeEmptyCascade(r.Context(), resolvedCreateSpec, targetModel, clientMsgID)
		if createErr != nil {
			if createErrCode != "" {
				w.Header().Set(HeaderMgyError, createErrCode)
			}
			if createStatus < 400 {
				createStatus = http.StatusBadGateway
			}
			writeJSONError(w, createErr.Error(), createStatus)
			return
		}
		cascadeID = newCID
		payload["cascadeId"] = cascadeID
		entry.CascadeID = cascadeID
		entry.persistedBytes = measureScheduledEntryBytes(entry)
	}

	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	totalCount := 0
	for _, list := range schedPromptsByCascade {
		totalCount += len(list)
	}
	totalBytes := totalScheduledBytesLocked()
	if len(schedPromptsByCascade[cascadeID]) >= maxScheduledPromptsPerCascade {
		schedPromptMu.Unlock()
		writeJSONError(w, fmt.Sprintf("maximum %d scheduled prompts per conversation reached", maxScheduledPromptsPerCascade), http.StatusConflict)
		return
	}
	if totalCount >= maxScheduledPromptsTotal {
		schedPromptMu.Unlock()
		writeJSONError(w, fmt.Sprintf("maximum %d total scheduled prompts reached", maxScheduledPromptsTotal), http.StatusConflict)
		return
	}
	if totalBytes+entry.persistedBytes > maxScheduledPromptsTotalBytes {
		schedPromptMu.Unlock()
		w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
		writeJSONError(w, "scheduled prompt store size limit reached", http.StatusRequestEntityTooLarge)
		return
	}
	schedPromptsByCascade[cascadeID] = append(schedPromptsByCascade[cascadeID], entry)
	sortScheduledEntries(schedPromptsByCascade[cascadeID])
	persistWrite := prepareScheduledPromptsPersistLocked()
	schedPromptMu.Unlock()

	commitScheduledPromptsPersist(persistWrite)
	p.ensureScheduledPromptWatcherStarted()

	// Clear synchronized cloud draft if the caller scheduled directly from the composer draft.
	if draftScopeKey != "" {
		if sentBytes, mErr := json.Marshal(payload); mErr == nil {
			p.MarkDraftSentFromPayloadWithMediaIDs(cascadeID, sentBytes, mediaAttIDs, draftScopeKey)
		}
	}

	p.notifyScheduledStateChanged(cascadeID)

	writeJSONStatus(w, http.StatusCreated, map[string]interface{}{
		"ok":             true,
		"cascadeId":      cascadeID,
		"item":           scheduledEntryToWire(entry),
		"graceWindowSec": int(getScheduledPromptGraceWindow() / time.Second),
		"serverNowMs":    now.UnixMilli(),
	})
}

func (p *Proxy) handleUpdateScheduledPrompt(w http.ResponseWriter, r *http.Request, itemID string) {
	bodyBytes, readErr := io.ReadAll(io.LimitReader(r.Body, maxScheduledPromptUpdateBodyBytes+1))
	if readErr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(readErr, &maxErr) {
			w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
			writeJSONError(w, "scheduled prompt update payload too large", http.StatusRequestEntityTooLarge)
			return
		}
		writeJSONError(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	if len(bodyBytes) > maxScheduledPromptUpdateBodyBytes {
		w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
		writeJSONError(w, "scheduled prompt update payload too large", http.StatusRequestEntityTooLarge)
		return
	}
	var req struct {
		Text            *string `json:"text"`
		DeliverAtMs     *int64  `json:"deliverAtMs"`
		TriggerKind     *string `json:"triggerKind"`
		Model           *string `json:"model"`
		TargetModel     *string `json:"targetModel"`
		TargetModelName *string `json:"targetModelName"`
	}
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		writeJSONError(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	now := getScheduledPromptNow()
	if req.DeliverAtMs != nil {
		if err := validateDeliverAtMs(*req.DeliverAtMs, now); err != nil {
			writeJSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	var targetCID string
	var targetIdx = -1
	for cid, list := range schedPromptsByCascade {
		for i := range list {
			if list[i].ID == itemID {
				targetCID = cid
				targetIdx = i
				break
			}
		}
		if targetIdx >= 0 {
			break
		}
	}
	if targetIdx < 0 {
		schedPromptMu.Unlock()
		writeJSONError(w, "scheduled prompt not found", http.StatusNotFound)
		return
	}
	if schedDispatchingIDs[itemID] {
		schedPromptMu.Unlock()
		writeJSONError(w, "scheduled prompt is currently dispatching", http.StatusConflict)
		return
	}

	e := schedPromptsByCascade[targetCID][targetIdx]
	payloadCloned := false
	ensurePayloadWritable := func() {
		if !payloadCloned {
			if e.Payload == nil {
				e.Payload = map[string]interface{}{"cascadeId": targetCID}
			} else {
				e.Payload = cloneRawPayloadMap(e.Payload)
			}
			payloadCloned = true
		}
	}
	if req.Text != nil {
		trimmed := strings.TrimSpace(*req.Text)
		if trimmed == "" && len(e.Media) == 0 && len(e.MediaAttachmentIDs) == 0 && len(e.FileAttachmentIDs) == 0 {
			schedPromptMu.Unlock()
			writeJSONError(w, "prompt text cannot be empty without attachments", http.StatusBadRequest)
			return
		}
		e.Text = trimmed
		ensurePayloadWritable()
		// Replace the primary text item while preserving any non-text scope/slash items.
		var keptNonText []interface{}
		if items, ok := e.Payload["items"].([]interface{}); ok {
			for _, it := range items {
				if m, ok := it.(map[string]interface{}); ok {
					if _, hasText := m["text"]; hasText && len(m) == 1 {
						continue
					}
					keptNonText = append(keptNonText, it)
				}
			}
		}
		newItems := make([]interface{}, 0, len(keptNonText)+1)
		newItems = append(newItems, keptNonText...)
		if trimmed != "" {
			newItems = append(newItems, map[string]interface{}{"text": trimmed})
		}
		e.Payload["items"] = newItems
		delete(e.Payload, "text")
	}

	if req.DeliverAtMs != nil {
		e.DeliverAtMs = *req.DeliverAtMs
		// Rescheduling a missed/failed prompt to a valid future time reactivates it and clears Error state.
		e.Status = ScheduledStatusScheduled
		e.MissedAtMs = 0
		e.ErrorCode = ""
		e.LastError = ""
		e.RawLastError = ""
		e.Attempts = 0
		e.RateLimitAttempts = 0
		e.NextRetryAtMs = 0
		e.ErrorNotifiedAtMs = 0
		e.LastBusyObserved = false
	}
	if req.TriggerKind != nil {
		e.TriggerKind = normalizeScheduledTriggerKind(*req.TriggerKind)
	}
	modelPtr := req.Model
	if modelPtr == nil {
		modelPtr = req.TargetModel
	}
	if modelPtr != nil {
		m := strings.TrimSpace(*modelPtr)
		e.TargetModel = m
		if req.TargetModelName != nil {
			e.TargetModelName = strings.TrimSpace(*req.TargetModelName)
		} else if m == "" {
			e.TargetModelName = ""
		} else {
			e.TargetModelName = m
		}
		if e.Payload != nil {
			ensurePayloadWritable()
			if m != "" {
				e.Payload["model"] = m
			} else {
				delete(e.Payload, "model")
			}
		}
	}
	e.UpdatedAtMs = now.UnixMilli()
	oldSize := schedPromptsByCascade[targetCID][targetIdx].persistedBytes
	if oldSize <= 0 {
		oldSize = measureScheduledEntryBytes(schedPromptsByCascade[targetCID][targetIdx])
	}
	newSize := measureScheduledEntryBytes(e)
	if newSize > maxScheduledPromptEntryBytes {
		schedPromptMu.Unlock()
		w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
		writeJSONError(w, "scheduled prompt payload exceeds per-entry size limit", http.StatusRequestEntityTooLarge)
		return
	}
	if totalScheduledBytesLocked()-oldSize+newSize > maxScheduledPromptsTotalBytes {
		schedPromptMu.Unlock()
		w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
		writeJSONError(w, "scheduled prompt store size limit reached", http.StatusRequestEntityTooLarge)
		return
	}
	e.persistedBytes = newSize
	schedPromptsByCascade[targetCID][targetIdx] = e
	sortScheduledEntries(schedPromptsByCascade[targetCID])
	persistWrite := prepareScheduledPromptsPersistLocked()
	schedPromptMu.Unlock()

	commitScheduledPromptsPersist(persistWrite)
	p.ensureScheduledPromptWatcherStarted()
	p.notifyScheduledStateChanged(targetCID)

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":          true,
		"item":        scheduledEntryToWire(e),
		"serverNowMs": now.UnixMilli(),
	})
}

func (p *Proxy) handleDeleteScheduledPrompt(w http.ResponseWriter, r *http.Request, itemID string) {
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	var targetCID string
	found := false
	for cid, list := range schedPromptsByCascade {
		for i := range list {
			if list[i].ID == itemID {
				targetCID = cid
				found = true
				next := append(list[:i], list[i+1:]...)
				if len(next) == 0 {
					delete(schedPromptsByCascade, cid)
				} else {
					schedPromptsByCascade[cid] = next
				}
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		schedPromptMu.Unlock()
		writeJSONError(w, "scheduled prompt not found", http.StatusNotFound)
		return
	}
	persistWrite := prepareScheduledPromptsPersistLocked()
	schedPromptMu.Unlock()

	commitScheduledPromptsPersist(persistWrite)
	p.notifyScheduledStateChanged(targetCID)

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"id":        itemID,
		"cascadeId": targetCID,
	})
}

func (p *Proxy) handleSendScheduledPromptNow(w http.ResponseWriter, r *http.Request, itemID string) {
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	var entry scheduledPromptEntry
	found := false
	for cid, list := range schedPromptsByCascade {
		for i := range list {
			if list[i].ID == itemID {
				if schedDispatchingIDs[itemID] {
					schedPromptMu.Unlock()
					writeJSONError(w, "scheduled prompt is already dispatching", http.StatusConflict)
					return
				}
				schedDispatchingIDs[itemID] = true
				list[i].Status = ScheduledStatusDispatching
				entry = list[i]
				entry.CascadeID = cid
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	schedPromptMu.Unlock()

	if !found {
		writeJSONError(w, "scheduled prompt not found", http.StatusNotFound)
		return
	}
	if reqLang := resolveRequestUILang(r); reqLang != "" {
		entry.UILang = reqLang
	}

	finalCID, errCode, errMsg, statusCode := p.dispatchScheduledPromptEntry(r.Context(), entry, true)
	if errCode == "" {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":        true,
			"id":        entry.ID,
			"cascadeId": finalCID,
		})
		return
	}
	if statusCode < 400 {
		statusCode = http.StatusBadGateway
	}
	w.Header().Set(HeaderMgyError, errCode)
	writeJSONStatus(w, statusCode, map[string]interface{}{
		"ok":    false,
		"code":  errCode,
		"error": errMsg,
	})
}

func (p *Proxy) resumePersistedScheduledPrompts() {
	if p == nil {
		return
	}
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	hasScheduled := false
	for _, list := range schedPromptsByCascade {
		for _, e := range list {
			if e.Status == ScheduledStatusScheduled {
				hasScheduled = true
				break
			}
		}
		if hasScheduled {
			break
		}
	}
	schedPromptMu.Unlock()
	if hasScheduled {
		p.ensureScheduledPromptWatcherStarted()
	}
}

func (p *Proxy) stopScheduledPromptWatcher() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.schedStopped = true
	stopCh := p.schedStopCh
	doneCh := p.schedWatcherDone
	p.mu.Unlock()
	if stopCh != nil {
		p.schedStopOnce.Do(func() {
			close(stopCh)
		})
	}
	if doneCh != nil {
		<-doneCh
	}
}

func (p *Proxy) ensureScheduledPromptWatcherStarted() {
	if p == nil {
		return
	}
	p.schedWatcherOnce.Do(func() {
		p.mu.Lock()
		if p.schedStopped {
			p.mu.Unlock()
			return
		}
		if p.schedStopCh == nil {
			p.schedStopCh = make(chan struct{})
		}
		stopCh := p.schedStopCh
		doneCh := make(chan struct{})
		p.schedWatcherDone = doneCh
		p.mu.Unlock()

		safeGo("scheduledPrompts.watcher", func() {
			defer close(doneCh)
			ticker := time.NewTicker(getScheduledPromptTickInterval())
			defer ticker.Stop()
			select {
			case <-stopCh:
				return
			default:
			}
			// Run one immediate evaluation pass so persisted overdue items after wake/restart
			// are reconciled immediately instead of waiting a full tick.
			p.tickScheduledPrompts()
			for {
				select {
				case <-stopCh:
					return
				case <-ticker.C:
					p.tickScheduledPrompts()
				}
			}
		})
	})
}

// tickScheduledPrompts evaluates all persisted scheduled entries once.
// Exported internally for deterministic unit tests.
func (p *Proxy) tickScheduledPrompts() {
	if p == nil {
		return
	}
	now := getScheduledPromptNow()
	nowMs := now.UnixMilli()
	graceMs := getScheduledPromptGraceWindow().Milliseconds()

	var toMarkMissed []scheduledPromptEntry
	var toDispatch []scheduledPromptEntry
	dirty := false

	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	for cid, list := range schedPromptsByCascade {
		changedInCascade := false
		for i := range list {
			e := &list[i]
			if e.Status != ScheduledStatusScheduled || schedDispatchingIDs[e.ID] {
				continue
			}
			if nowMs < e.DeliverAtMs {
				continue
			}
			if nowMs-e.DeliverAtMs > graceMs {
				e.Status = ScheduledStatusMissed
				e.MissedAtMs = nowMs
				e.UpdatedAtMs = nowMs
				if e.LastBusyObserved {
					e.ErrorCode = ScheduledErrCodeConversationBusy
				} else if e.ErrorCode == "" {
					e.ErrorCode = ScheduledErrCodeMissed
				}
				e.RawLastError = ""
				e.LastError = FormatScheduledErrorSummary(e.UILang, e.Status, e.ErrorCode, "", e.DeliverAtMs)
				toMarkMissed = append(toMarkMissed, *e)
				changedInCascade = true
				dirty = true
				continue
			}
			if e.NextRetryAtMs > 0 && nowMs < e.NextRetryAtMs {
				continue
			}
			schedDispatchingIDs[e.ID] = true
			e.Status = ScheduledStatusDispatching
			cp := *e
			cp.CascadeID = cid
			toDispatch = append(toDispatch, cp)
		}
		if changedInCascade {
			sortScheduledEntries(list)
			schedPromptsByCascade[cid] = list
		}
	}
	var persistWrite scheduledPersistWrite
	if dirty {
		persistWrite = prepareScheduledPromptsPersistLocked()
	}
	schedPromptMu.Unlock()

	if dirty {
		commitScheduledPromptsPersist(persistWrite)
		notifiedCascades := make(map[string]struct{})
		for _, m := range toMarkMissed {
			p.emitScheduledPromptErrorOnce(m)
			notifiedCascades[m.CascadeID] = struct{}{}
		}
		for cid := range notifiedCascades {
			p.notifyScheduledStateChanged(cid)
		}
	}

	for _, entry := range toDispatch {
		item := entry
		safeGo("scheduledPrompts.dispatch", func() {
			p.dispatchScheduledPromptEntry(context.Background(), item, false)
		})
	}
}

func (p *Proxy) releaseScheduledDispatching(itemID string) {
	schedPromptMu.Lock()
	delete(schedDispatchingIDs, itemID)
	schedPromptMu.Unlock()
}

func (p *Proxy) removeScheduledEntry(cascadeID, itemID string) {
	defer p.releaseScheduledDispatching(itemID)
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	cur := schedPromptsByCascade[cascadeID]
	kept := make([]scheduledPromptEntry, 0, len(cur))
	for _, e := range cur {
		if e.ID != itemID {
			kept = append(kept, e)
		}
	}
	if len(kept) == 0 {
		delete(schedPromptsByCascade, cascadeID)
	} else {
		schedPromptsByCascade[cascadeID] = kept
	}
	w := prepareScheduledPromptsPersistLocked()
	schedPromptMu.Unlock()
	commitScheduledPromptsPersist(w)
	p.notifyScheduledStateChanged(cascadeID)
}

func (p *Proxy) failScheduledEntry(cascadeID, itemID, errorCode, lastError string) {
	defer p.releaseScheduledDispatching(itemID)
	nowMs := getScheduledPromptNow().UnixMilli()
	var updated scheduledPromptEntry
	found := false

	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	list := schedPromptsByCascade[cascadeID]
	for i := range list {
		if list[i].ID == itemID {
			list[i].Status = ScheduledStatusFailed
			list[i].ErrorCode = errorCode
			list[i].RawLastError = strings.TrimSpace(lastError)
			list[i].LastError = FormatScheduledErrorSummary(list[i].UILang, ScheduledStatusFailed, errorCode, lastError, list[i].DeliverAtMs)
			list[i].UpdatedAtMs = nowMs
			list[i].NextRetryAtMs = 0
			updated = list[i]
			found = true
			break
		}
	}
	var w scheduledPersistWrite
	if found {
		sortScheduledEntries(list)
		schedPromptsByCascade[cascadeID] = list
		w = prepareScheduledPromptsPersistLocked()
	}
	schedPromptMu.Unlock()

	if found {
		commitScheduledPromptsPersist(w)
		p.emitScheduledPromptErrorOnce(updated)
		p.notifyScheduledStateChanged(cascadeID)
	}
}

func (p *Proxy) deferScheduledEntry(cascadeID, itemID string, delay time.Duration, markBusy bool, isRateLimit bool, errorCode, lastError string) {
	defer p.releaseScheduledDispatching(itemID)
	now := getScheduledPromptNow()
	nowMs := now.UnixMilli()
	graceMs := getScheduledPromptGraceWindow().Milliseconds()

	var becameError *scheduledPromptEntry
	needsPersist := false

	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	list := schedPromptsByCascade[cascadeID]
	for i := range list {
		if list[i].ID != itemID {
			continue
		}
		e := &list[i]
		wasBusy := e.LastBusyObserved
		e.UpdatedAtMs = nowMs
		if markBusy {
			e.LastBusyObserved = true
			if !wasBusy {
				needsPersist = true
			}
		} else {
			e.Attempts++
			if isRateLimit {
				e.RateLimitAttempts++
			}
			needsPersist = true
		}
		if errorCode != "" {
			e.ErrorCode = errorCode
			needsPersist = true
		}
		if lastError != "" {
			e.RawLastError = strings.TrimSpace(lastError)
			e.LastError = lastError
			needsPersist = true
		}
		// If rate-limit retries exhausted or past grace window, settle deterministically into failed/missed.
		if isRateLimit && e.RateLimitAttempts >= scheduledPromptRateLimitMaxRetries {
			e.Status = ScheduledStatusFailed
			e.LastError = FormatScheduledErrorSummary(e.UILang, ScheduledStatusFailed, e.ErrorCode, e.RawLastError, e.DeliverAtMs)
			e.NextRetryAtMs = 0
			cp := *e
			becameError = &cp
			needsPersist = true
		} else if nowMs-e.DeliverAtMs > graceMs {
			if markBusy {
				e.Status = ScheduledStatusMissed
				e.MissedAtMs = nowMs
				e.ErrorCode = ScheduledErrCodeConversationBusy
				e.RawLastError = ""
				e.LastError = FormatScheduledErrorSummary(e.UILang, ScheduledStatusMissed, e.ErrorCode, "", e.DeliverAtMs)
			} else {
				e.Status = ScheduledStatusFailed
				if e.ErrorCode == "" {
					e.ErrorCode = ErrCodeUpstreamUnavailable
				}
				e.LastError = FormatScheduledErrorSummary(e.UILang, ScheduledStatusFailed, e.ErrorCode, e.RawLastError, e.DeliverAtMs)
			}
			e.NextRetryAtMs = 0
			cp := *e
			becameError = &cp
			needsPersist = true
		} else {
			e.Status = ScheduledStatusScheduled
			if delay > 0 {
				e.NextRetryAtMs = now.Add(delay).UnixMilli()
			} else {
				e.NextRetryAtMs = 0
			}
		}
		sortScheduledEntries(list)
		schedPromptsByCascade[cascadeID] = list
		break
	}
	var w scheduledPersistWrite
	if needsPersist {
		w = prepareScheduledPromptsPersistLocked()
	}
	schedPromptMu.Unlock()

	if needsPersist {
		commitScheduledPromptsPersist(w)
	}
	if becameError != nil {
		p.emitScheduledPromptErrorOnce(*becameError)
		p.notifyScheduledStateChanged(cascadeID)
	}
}

// rekeyScheduledCascade migrates all scheduled prompts belonging to oldCascadeID onto newCascadeID
// (used when a 0-step shell cascade created for scheduled send returns 404 after an upstream restart
// and is transparently recreated so sibling scheduled prompts stay bound to the same conversation).
func (p *Proxy) rekeyScheduledCascade(oldCascadeID, newCascadeID, triggeringItemID string) {
	oldCID := strings.TrimSpace(oldCascadeID)
	newCID := strings.TrimSpace(newCascadeID)
	if oldCID == "" || newCID == "" || oldCID == newCID {
		return
	}
	nowMs := getScheduledPromptNow().UnixMilli()
	schedPromptMu.Lock()
	ensureScheduledPromptsLoadedLocked()
	cur := schedPromptsByCascade[oldCID]
	if len(cur) == 0 {
		schedPromptMu.Unlock()
		return
	}
	migrated := make([]scheduledPromptEntry, 0, len(cur))
	for _, e := range cur {
		e.CascadeID = newCID
		e.UpdatedAtMs = nowMs
		if e.ID == triggeringItemID {
			e.RecreatedOnce = true
		}
		if e.Payload != nil {
			e.Payload = cloneRawPayloadMap(e.Payload)
			e.Payload["cascadeId"] = newCID
		}
		migrated = append(migrated, e)
	}
	delete(schedPromptsByCascade, oldCID)
	schedPromptsByCascade[newCID] = append(schedPromptsByCascade[newCID], migrated...)
	sortScheduledEntries(schedPromptsByCascade[newCID])
	w := prepareScheduledPromptsPersistLocked()
	schedPromptMu.Unlock()

	commitScheduledPromptsPersist(w)
	p.notifyScheduledStateChanged(oldCID)
	p.notifyScheduledStateChanged(newCID)
}

func (p *Proxy) dispatchScheduledPromptEntry(parentCtx context.Context, entry scheduledPromptEntry, manualSendNow bool) (finalCascadeID string, errCode string, errMsg string, httpStatus int) {
	finalCascadeID = entry.CascadeID
	if p == nil {
		p.releaseScheduledDispatching(entry.ID)
		return finalCascadeID, ErrCodeUpstreamUnavailable, "proxy unavailable", http.StatusServiceUnavailable
	}

	port, token, _ := p.ensureActiveUpstream(parentCtx)
	if port <= 0 || token == "" {
		if manualSendNow {
			p.failScheduledEntry(entry.CascadeID, entry.ID, ErrCodeUpstreamUnavailable, "desktop Antigravity unavailable")
			return finalCascadeID, ErrCodeUpstreamUnavailable, FormatScheduledErrorSummary(entry.UILang, ScheduledStatusFailed, ErrCodeUpstreamUnavailable, "", entry.DeliverAtMs), http.StatusServiceUnavailable
		}
		idx := entry.Attempts
		if idx >= len(scheduledPromptTransBackoffs) {
			idx = len(scheduledPromptTransBackoffs) - 1
		}
		p.deferScheduledEntry(entry.CascadeID, entry.ID, scheduledPromptTransBackoffs[idx], false, false, ErrCodeUpstreamUnavailable, "desktop Antigravity unavailable")
		return finalCascadeID, ErrCodeUpstreamUnavailable, "upstream unavailable", http.StatusServiceUnavailable
	}

	// For automatic scheduled fire (not manual Send Now), wait politely if the target conversation
	// is currently busy or waiting on user approval (within the 20m grace window).
	if !manualSendNow {
		rawResp, fetchErr := p.fetchUpstreamTrajectory(entry.CascadeID, port, token)
		if fetchErr == nil && rawResp != nil {
			details := p.ParseTrajectoryDetailsCached(rawResp)
			if hasActiveBlockingWorkForQueue(&details) {
				p.deferScheduledEntry(entry.CascadeID, entry.ID, 5*time.Second, true, false, "", "")
				return finalCascadeID, "", "", http.StatusAccepted
			}
		}
	}

	payloadMap := cloneRawPayloadMap(entry.Payload)
	if payloadMap == nil {
		payloadMap = map[string]interface{}{
			"cascadeId": entry.CascadeID,
			"items":     []interface{}{map[string]interface{}{"text": entry.Text}},
		}
	}
	payloadMap["cascadeId"] = entry.CascadeID
	if len(entry.MediaAttachmentIDs) > 0 {
		idsIface := make([]interface{}, len(entry.MediaAttachmentIDs))
		for i, id := range entry.MediaAttachmentIDs {
			idsIface[i] = id
		}
		payloadMap["mediaAttachmentIds"] = idsIface
	}
	if len(entry.FileAttachmentIDs) > 0 {
		if _, hasAtt := payloadMap["attachments"]; !hasAtt {
			atts := make([]interface{}, len(entry.FileAttachmentIDs))
			for i, id := range entry.FileAttachmentIDs {
				atts[i] = map[string]interface{}{"id": id}
			}
			payloadMap["attachments"] = atts
		}
	}

	_, hydratedMediaIDs, attErr := applyAttachmentsToMessageDetailedForLang(payloadMap, false, entry.UILang)
	if attErr != nil {
		cleanupStagedMediaPaths(payloadMap)
		p.failScheduledEntry(entry.CascadeID, entry.ID, ErrCodeInvalidAttachments, attErr.Error())
		return finalCascadeID, ErrCodeInvalidAttachments, attErr.Error(), http.StatusBadRequest
	}

	dispatchedOK := false
	defer func() {
		if !dispatchedOK {
			cleanupStagedMediaPaths(payloadMap)
		}
	}()

	// Re-validate model against current liveModels (survives account switches & Antigravity upgrades).
	p.ensureLiveModels(parentCtx)
	isCLI := p.IsCLIUpstream()
	allowSynth := p.allowSyntheticOrchestrator()
	targetModel := strings.TrimSpace(entry.TargetModel)
	if targetModel == "" {
		if m, ok := payloadMap["model"].(string); ok {
			targetModel = strings.TrimSpace(m)
		}
	}
	delete(payloadMap, "model")

	client := p.streamClient
	if client == nil {
		client = p.longClient
	}
	if client == nil {
		client = p.shortClient
	}
	if client == nil {
		client = fallbackUpstreamHTTPClient
	}

	for {
		finalCascadeID = entry.CascadeID
		payloadMap["cascadeId"] = entry.CascadeID

		var cfgObj interface{}
		if existingCfg, exists := payloadMap["cascadeConfig"]; exists && existingCfg != nil {
			cfgObj = existingCfg
		} else if rawCfg := p.GetCascadeConfig(entry.CascadeID, port, token); len(rawCfg) > 0 {
			_ = json.Unmarshal(rawCfg, &cfgObj)
		}
		if targetModel != "" {
			resolved := liveModels.resolveSendableModelForUpstream(targetModel, isCLI)
			if resolved.Enum != "" {
				canon := resolved.CanonicalName
				if canon == "" {
					canon = targetModel
				}
				cfgObj = applyModelToCascadeConfigForMode(cfgObj, resolved.Enum, canon, allowSynth)
			}
		}
		if cfgObj != nil {
			if patched, _, changed := sanitizeCascadeConfigModelForSendMode(cfgObj, entry.CascadeID, "ScheduledPromptDispatch", isCLI); changed {
				cfgObj = patched
			}
			cfgObj = stripPermissionFieldsFromCascadeConfig(cfgObj)
			payloadMap["cascadeConfig"] = cfgObj
			applyOrchestratorAgentSpec(payloadMap, cfgObj)
		}

		bodyBytes, err := json.Marshal(payloadMap)
		if err != nil {
			p.failScheduledEntry(entry.CascadeID, entry.ID, ErrCodeUpstreamInvalidArg, err.Error())
			return finalCascadeID, ErrCodeUpstreamInvalidArg, err.Error(), http.StatusBadRequest
		}

		ctx, cancel := context.WithTimeout(context.Background(), sendUserCascadeUpstreamTimeout)
		sendURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage")
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, sendURL, bytes.NewReader(bodyBytes))
		if err != nil {
			cancel()
			p.failScheduledEntry(entry.CascadeID, entry.ID, ErrCodeUpstreamProxyError, err.Error())
			return finalCascadeID, ErrCodeUpstreamProxyError, err.Error(), http.StatusInternalServerError
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("x-codeium-csrf-token", token)

		resp, doErr := client.Do(req)
		if doErr != nil {
			cancel()
			if manualSendNow {
				p.failScheduledEntry(entry.CascadeID, entry.ID, ErrCodeUpstreamProxyError, doErr.Error())
				return finalCascadeID, ErrCodeUpstreamProxyError, doErr.Error(), http.StatusBadGateway
			}
			idx := entry.Attempts
			if idx >= len(scheduledPromptTransBackoffs) {
				idx = len(scheduledPromptTransBackoffs) - 1
			}
			p.deferScheduledEntry(entry.CascadeID, entry.ID, scheduledPromptTransBackoffs[idx], false, false, ErrCodeUpstreamProxyError, doErr.Error())
			return finalCascadeID, ErrCodeUpstreamProxyError, doErr.Error(), http.StatusBadGateway
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		cancel()

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			dispatchedOK = true
			if len(hydratedMediaIDs) > 0 {
				if inbox, err := AttachmentInboxDir(); err == nil && inbox != "" {
					MarkAttachmentsSentInInbox(inbox, hydratedMediaIDs)
				}
			}
			p.removeScheduledEntry(entry.CascadeID, entry.ID)
			slog.Info("[ScheduledPrompts] dispatched scheduled prompt", "id", entry.ID, "cascadeId", shortCascadeID(entry.CascadeID), "manual", manualSendNow)
			ClearAttentionDismissed(entry.CascadeID, "all")
			ClearTrajectoryCache(entry.CascadeID)
			ClearPendingMessagesCache(entry.CascadeID)
			MarkCascadeMutated(entry.CascadeID, 4*time.Second)
			p.notifyStreamTouch(entry.CascadeID)
			return finalCascadeID, "", "", http.StatusOK
		}

		classified := classifyUpstreamErrorHeader(resp.StatusCode, respBody)
		rawErrText := strings.TrimSpace(extractConnectErrorMessage(respBody, fmt.Sprintf("HTTP %d", resp.StatusCode)))

		// 404: for a 0-step shell cascade created specifically for scheduled send (e.g. if upstream
		// restarted and pruned empty cascades), transparently recreate once using persisted CreateParams
		// instead of silently dropping the user's scheduled prompt.
		if resp.StatusCode == http.StatusNotFound || classified == ErrCodeUpstreamNotFound {
			if entry.CreatedForSchedule && entry.CreateParams != nil && !entry.RecreatedOnce {
				spec, _, specErr := p.validateAndResolveCascadeCreateParams(*entry.CreateParams)
				if specErr == nil {
					recreateCtx, rCancel := context.WithTimeout(context.Background(), 20*time.Second)
					newCID, recErrCode, recStatus, recErr := p.materializeEmptyCascade(recreateCtx, spec, targetModel, "")
					rCancel()
					if recErr == nil && newCID != "" {
						oldCID := entry.CascadeID
						p.rekeyScheduledCascade(oldCID, newCID, entry.ID)
						entry.CascadeID = newCID
						entry.RecreatedOnce = true
						delete(payloadMap, "cascadeConfig")
						slog.Info("[ScheduledPrompts] recreated dropped shell cascade on 404", "id", entry.ID, "oldCascadeId", shortCascadeID(oldCID), "newCascadeId", shortCascadeID(newCID))
						continue
					}
					if recErrCode == "" {
						recErrCode = ErrCodeUpstreamProxyError
					}
					recErrMsg := "failed to recreate scheduled conversation"
					if recErr != nil {
						recErrMsg = recErr.Error()
					}
					if manualSendNow {
						p.failScheduledEntry(entry.CascadeID, entry.ID, recErrCode, recErrMsg)
						return finalCascadeID, recErrCode, recErrMsg, recStatus
					}
					idx := entry.Attempts
					if idx >= len(scheduledPromptTransBackoffs) {
						idx = len(scheduledPromptTransBackoffs) - 1
					}
					p.deferScheduledEntry(entry.CascadeID, entry.ID, scheduledPromptTransBackoffs[idx], false, false, recErrCode, recErrMsg)
					return finalCascadeID, recErrCode, recErrMsg, recStatus
				}
			}

			slog.Info("[ScheduledPrompts] target cascade not found (404); cleaning orphan entry", "id", entry.ID, "cascadeId", shortCascadeID(entry.CascadeID))
			p.removeScheduledEntry(entry.CascadeID, entry.ID)
			return finalCascadeID, ErrCodeUpstreamNotFound, rawErrText, http.StatusNotFound
		}

		// 429 / 5h rolling quota limit: bounded 3-step backoff retry on auto dispatch; immediate fail on manual.
		if resp.StatusCode == http.StatusTooManyRequests || classified == ErrCodeUpstreamFiveHourLimit || classified == ErrCodeUpstreamRateLimited {
			if classified == "" {
				classified = ErrCodeUpstreamRateLimited
			}
			if manualSendNow {
				p.failScheduledEntry(entry.CascadeID, entry.ID, classified, rawErrText)
				return finalCascadeID, classified, rawErrText, resp.StatusCode
			}
			idx := entry.RateLimitAttempts
			if idx >= len(scheduledPromptRateBackoffs) {
				idx = len(scheduledPromptRateBackoffs) - 1
			}
			p.deferScheduledEntry(entry.CascadeID, entry.ID, scheduledPromptRateBackoffs[idx], false, true, classified, rawErrText)
			return finalCascadeID, classified, rawErrText, resp.StatusCode
		}

		// Permanent 4xx: zero retry, surface immediately in Errors.
		if isPermanentQueueHTTPStatus(resp.StatusCode) {
			if classified == "" {
				classified = ErrCodeUpstreamInvalidArg
			}
			p.failScheduledEntry(entry.CascadeID, entry.ID, classified, rawErrText)
			return finalCascadeID, classified, rawErrText, resp.StatusCode
		}

		// Transient 5xx: retry within grace window.
		if classified == "" {
			classified = ErrCodeUpstreamProxyError
		}
		if manualSendNow {
			p.failScheduledEntry(entry.CascadeID, entry.ID, classified, rawErrText)
			return finalCascadeID, classified, rawErrText, resp.StatusCode
		}
		idx := entry.Attempts
		if idx >= len(scheduledPromptTransBackoffs) {
			idx = len(scheduledPromptTransBackoffs) - 1
		}
		p.deferScheduledEntry(entry.CascadeID, entry.ID, scheduledPromptTransBackoffs[idx], false, false, classified, rawErrText)
		return finalCascadeID, classified, rawErrText, resp.StatusCode
	}
}
