package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

type dismissedProceedStore struct {
	Version int            `json:"version"`
	Steps   map[string]int `json:"steps"`
}

// AttentionDismissEntry tracks step-watermarked user dismissals for a conversation's
// error, pending interaction (waiting/asking), and plan-proceed reminders.
// Any dismissal auto-expires as soon as the conversation advances past the recorded stepCount.
type AttentionDismissEntry struct {
	ErrorAtStep       *int  `json:"errorAtStep,omitempty"`
	InteractionAtStep *int  `json:"interactionAtStep,omitempty"`
	ProceedAtStep     *int  `json:"proceedAtStep,omitempty"`
	UpdatedAtMs       int64 `json:"updatedAtMs,omitempty"`
}

type dismissedAttentionStore struct {
	Version int                              `json:"version"`
	Entries map[string]AttentionDismissEntry `json:"entries"`
}

var (
	dismissedProceedMu       sync.RWMutex
	dismissedProceedLoaded   bool
	dismissedProceedFilePath string
	dismissedProceedSteps    map[string]int

	dismissedAttentionMu       sync.RWMutex
	dismissedAttentionLoaded   bool
	dismissedAttentionFilePath string
	dismissedAttentionEntries  map[string]AttentionDismissEntry
	dismissedAttentionRevs     map[string]int64
	dismissedAttentionRevClock int64
)

func nextAttentionRevLocked(cascadeID string) int64 {
	if dismissedAttentionRevs == nil {
		dismissedAttentionRevs = make(map[string]int64)
	}
	nowMs := time.Now().UnixMilli()
	if nowMs <= dismissedAttentionRevClock {
		nowMs = dismissedAttentionRevClock + 1
	}
	if prev := dismissedAttentionRevs[cascadeID]; nowMs <= prev {
		nowMs = prev + 1
	}
	dismissedAttentionRevClock = nowMs
	dismissedAttentionRevs[cascadeID] = nowMs
	return nowMs
}

// bumpAttentionRevision advances the monotonic attention revision for cascadeID.
// Must NOT be called while holding dismissedAttentionMu or dismissedProceedMu.
func bumpAttentionRevision(cascadeID string) int64 {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return 0
	}
	dismissedAttentionMu.Lock()
	ensureDismissedAttentionLoadedLocked()
	rev := nextAttentionRevLocked(cascadeID)
	dismissedAttentionMu.Unlock()
	return rev
}

// AttentionRevision returns the monotonic causal revision of attention dismissal mutations for cascadeID.
func AttentionRevision(cascadeID string) int64 {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return 0
	}
	path := getDismissedAttentionFilePath()
	dismissedAttentionMu.RLock()
	if dismissedAttentionLoaded && dismissedAttentionFilePath == path {
		rev := dismissedAttentionRevs[cascadeID]
		if rev == 0 {
			if entry, ok := dismissedAttentionEntries[cascadeID]; ok {
				rev = entry.UpdatedAtMs
			}
		}
		dismissedAttentionMu.RUnlock()
		return rev
	}
	dismissedAttentionMu.RUnlock()

	dismissedAttentionMu.Lock()
	ensureDismissedAttentionLoadedLocked()
	rev := dismissedAttentionRevs[cascadeID]
	if rev == 0 {
		if entry, ok := dismissedAttentionEntries[cascadeID]; ok {
			rev = entry.UpdatedAtMs
		}
	}
	dismissedAttentionMu.Unlock()
	return rev
}

// SnapshotAttentionDismiss atomically captures the attention dismissal watermarks and their
// causal attentionRev for cascadeID at currentTotalSteps. Because proceed mutations write
// dismissedProceedSteps BEFORE bumping attentionRev, reading (entry, rev) under
// dismissedAttentionMu first and then reading IsProceedDismissed guarantees that any frame
// carrying a newer attentionRev will never pair it with stale pre-mutation dismissal flags.
func SnapshotAttentionDismiss(cascadeID string, currentTotalSteps int) (proceedDismissed, errorDismissed, interactionDismissed bool, attentionRev int64) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return false, false, false, 0
	}
	path := getDismissedAttentionFilePath()
	var entry AttentionDismissEntry
	var ok bool

	dismissedAttentionMu.RLock()
	if dismissedAttentionLoaded && dismissedAttentionFilePath == path {
		entry, ok = dismissedAttentionEntries[cascadeID]
		attentionRev = dismissedAttentionRevs[cascadeID]
		if attentionRev == 0 && ok {
			attentionRev = entry.UpdatedAtMs
		}
		dismissedAttentionMu.RUnlock()
	} else {
		dismissedAttentionMu.RUnlock()
		dismissedAttentionMu.Lock()
		ensureDismissedAttentionLoadedLocked()
		entry, ok = dismissedAttentionEntries[cascadeID]
		attentionRev = dismissedAttentionRevs[cascadeID]
		if attentionRev == 0 && ok {
			attentionRev = entry.UpdatedAtMs
		}
		dismissedAttentionMu.Unlock()
	}

	if ok {
		errorDismissed = stepWatermarkActive(entry.ErrorAtStep, currentTotalSteps)
		interactionDismissed = stepWatermarkActive(entry.InteractionAtStep, currentTotalSteps)
	}
	proceedDismissed = IsProceedDismissed(cascadeID, currentTotalSteps)
	return proceedDismissed, errorDismissed, interactionDismissed, attentionRev
}

func getDismissedProceedFilePath() string {
	return filepath.Join(config.GetDataDir(), "dismissed_proceed.json")
}

func getDismissedAttentionFilePath() string {
	return filepath.Join(config.GetDataDir(), "dismissed_attention.json")
}

func ensureDismissedAttentionLoadedLocked() {
	path := getDismissedAttentionFilePath()
	if dismissedAttentionLoaded && dismissedAttentionFilePath == path {
		return
	}
	dismissedAttentionFilePath = path
	dismissedAttentionEntries = make(map[string]AttentionDismissEntry)
	dismissedAttentionRevs = make(map[string]int64)
	dismissedAttentionLoaded = true

	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var store dismissedAttentionStore
	if err := json.Unmarshal(data, &store); err != nil || store.Entries == nil {
		return
	}
	for cid, entry := range store.Entries {
		if cid = strings.TrimSpace(cid); cid != "" {
			if entry.ErrorAtStep != nil || entry.InteractionAtStep != nil || entry.ProceedAtStep != nil {
				dismissedAttentionEntries[cid] = entry
			}
		}
	}
}

func saveDismissedAttentionLocked() {
	path := dismissedAttentionFilePath
	if path == "" {
		path = getDismissedAttentionFilePath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		slog.Warn("[Proxy] Failed to create data dir for dismissed_attention.json", "err", err)
		return
	}
	store := dismissedAttentionStore{
		Version: 1,
		Entries: dismissedAttentionEntries,
	}
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return
	}
	if err := writeFileAtomicSync(path, data, 0o600); err != nil {
		slog.Warn("[Proxy] Failed to atomically save dismissed_attention.json", "err", err)
	}
}

func stepWatermarkActive(dismissedAt *int, currentTotalSteps int) bool {
	if dismissedAt == nil {
		return false
	}
	if *dismissedAt <= 0 {
		return true
	}
	return currentTotalSteps <= *dismissedAt
}

func normalizeAttentionDismissKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "error":
		return "error"
	case "interaction", "waiting", "ask":
		return "interaction"
	case "proceed":
		return "proceed"
	default:
		return "all"
	}
}

// MarkAttentionDismissed records a cross-device step-watermarked dismissal for error, interaction
// (waiting/asking), proceed, or all attention states of cascadeID.
func MarkAttentionDismissed(cascadeID string, kind string, stepCount int) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	if stepCount < 0 {
		stepCount = 0
	}
	normKind := normalizeAttentionDismissKind(kind)
	stepVal := stepCount

	dismissedAttentionMu.Lock()
	ensureDismissedAttentionLoadedLocked()
	entry := dismissedAttentionEntries[cascadeID]
	changed := false
	setPtr := func(dst **int) {
		if *dst == nil || **dst != stepVal {
			v := stepVal
			*dst = &v
			changed = true
		}
	}
	switch normKind {
	case "error":
		setPtr(&entry.ErrorAtStep)
	case "interaction":
		setPtr(&entry.InteractionAtStep)
	case "proceed":
		setPtr(&entry.ProceedAtStep)
	default:
		setPtr(&entry.ErrorAtStep)
		setPtr(&entry.InteractionAtStep)
		setPtr(&entry.ProceedAtStep)
	}
	if changed {
		entry.UpdatedAtMs = nextAttentionRevLocked(cascadeID)
		dismissedAttentionEntries[cascadeID] = entry
		saveDismissedAttentionLocked()
	} else {
		_ = nextAttentionRevLocked(cascadeID)
	}
	dismissedAttentionMu.Unlock()

	if normKind == "proceed" || normKind == "all" {
		MarkProceedDismissed(cascadeID, stepCount)
	}
}

// ClearAttentionDismissed removes persisted dismissals for cascadeID (kind: "error", "interaction", "proceed", or "all"/"").
func ClearAttentionDismissed(cascadeID string, kind string) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	normKind := normalizeAttentionDismissKind(kind)

	dismissedAttentionMu.Lock()
	ensureDismissedAttentionLoadedLocked()
	if entry, ok := dismissedAttentionEntries[cascadeID]; ok {
		changed := false
		switch normKind {
		case "error":
			if entry.ErrorAtStep != nil {
				entry.ErrorAtStep = nil
				changed = true
			}
		case "interaction":
			if entry.InteractionAtStep != nil {
				entry.InteractionAtStep = nil
				changed = true
			}
		case "proceed":
			if entry.ProceedAtStep != nil {
				entry.ProceedAtStep = nil
				changed = true
			}
		default:
			delete(dismissedAttentionEntries, cascadeID)
			changed = true
		}
		if changed {
			rev := nextAttentionRevLocked(cascadeID)
			if normKind != "all" {
				if entry.ErrorAtStep == nil && entry.InteractionAtStep == nil && entry.ProceedAtStep == nil {
					delete(dismissedAttentionEntries, cascadeID)
				} else {
					entry.UpdatedAtMs = rev
					dismissedAttentionEntries[cascadeID] = entry
				}
			}
			saveDismissedAttentionLocked()
		}
	}
	dismissedAttentionMu.Unlock()

	if normKind == "proceed" || normKind == "all" {
		ClearProceedDismissed(cascadeID)
	}
}

func getAttentionDismissEntry(cascadeID string) (AttentionDismissEntry, bool) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return AttentionDismissEntry{}, false
	}
	dismissedAttentionMu.RLock()
	path := getDismissedAttentionFilePath()
	if dismissedAttentionLoaded && dismissedAttentionFilePath == path {
		entry, ok := dismissedAttentionEntries[cascadeID]
		dismissedAttentionMu.RUnlock()
		return entry, ok
	}
	dismissedAttentionMu.RUnlock()

	dismissedAttentionMu.Lock()
	ensureDismissedAttentionLoadedLocked()
	entry, ok := dismissedAttentionEntries[cascadeID]
	dismissedAttentionMu.Unlock()
	return entry, ok
}

// IsErrorDismissed reports whether an error state at currentTotalSteps was explicitly ignored by the user.
func IsErrorDismissed(cascadeID string, currentTotalSteps int) bool {
	entry, ok := getAttentionDismissEntry(cascadeID)
	if !ok {
		return false
	}
	return stepWatermarkActive(entry.ErrorAtStep, currentTotalSteps)
}

// IsInteractionDismissed reports whether a waiting/asking interaction at currentTotalSteps was ignored by the user.
func IsInteractionDismissed(cascadeID string, currentTotalSteps int) bool {
	entry, ok := getAttentionDismissEntry(cascadeID)
	if !ok {
		return false
	}
	return stepWatermarkActive(entry.InteractionAtStep, currentTotalSteps)
}

// IsAnyAttentionDismissed reports whether any dismissal (error, interaction, or proceed) is active for cascadeID at currentTotalSteps.
func IsAnyAttentionDismissed(cascadeID string, currentTotalSteps int) bool {
	if IsProceedDismissed(cascadeID, currentTotalSteps) {
		return true
	}
	entry, ok := getAttentionDismissEntry(cascadeID)
	if !ok {
		return false
	}
	return stepWatermarkActive(entry.ErrorAtStep, currentTotalSteps) ||
		stepWatermarkActive(entry.InteractionAtStep, currentTotalSteps) ||
		stepWatermarkActive(entry.ProceedAtStep, currentTotalSteps)
}

func ensureDismissedProceedLoadedLocked() {
	path := getDismissedProceedFilePath()
	if dismissedProceedLoaded && dismissedProceedFilePath == path {
		return
	}
	dismissedProceedFilePath = path
	dismissedProceedSteps = make(map[string]int)
	dismissedProceedLoaded = true

	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var store dismissedProceedStore
	if err := json.Unmarshal(data, &store); err != nil || store.Steps == nil {
		return
	}
	for cid, step := range store.Steps {
		if cid = strings.TrimSpace(cid); cid != "" {
			dismissedProceedSteps[cid] = step
		}
	}
}

func saveDismissedProceedLocked() {
	path := dismissedProceedFilePath
	if path == "" {
		path = getDismissedProceedFilePath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		slog.Warn("[Proxy] Failed to create data dir for dismissed_proceed.json", "err", err)
		return
	}
	store := dismissedProceedStore{
		Version: 1,
		Steps:   dismissedProceedSteps,
	}
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return
	}
	if err := writeFileAtomicSync(path, data, 0o600); err != nil {
		slog.Warn("[Proxy] Failed to atomically save dismissed_proceed.json", "err", err)
	}
}

// MarkProceedDismissed records that the user explicitly dismissed the plan-proceed reminder
// for cascadeID at stepCount. It remains dismissed until the conversation advances past stepCount
// or ClearProceedDismissed is called (e.g. on new user message).
func MarkProceedDismissed(cascadeID string, stepCount int) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	if stepCount < 0 {
		stepCount = 0
	}
	dismissedProceedMu.Lock()
	ensureDismissedProceedLoadedLocked()
	if cur, ok := dismissedProceedSteps[cascadeID]; ok && cur == stepCount {
		dismissedProceedMu.Unlock()
		bumpAttentionRevision(cascadeID)
		return
	}
	dismissedProceedSteps[cascadeID] = stepCount
	saveDismissedProceedLocked()
	dismissedProceedMu.Unlock()
	bumpAttentionRevision(cascadeID)
}

// ClearProceedDismissed removes any persisted proceed dismissal for cascadeID.
func ClearProceedDismissed(cascadeID string) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	dismissedProceedMu.Lock()
	ensureDismissedProceedLoadedLocked()
	if _, ok := dismissedProceedSteps[cascadeID]; !ok {
		dismissedProceedMu.Unlock()
		return
	}
	delete(dismissedProceedSteps, cascadeID)
	saveDismissedProceedLocked()
	dismissedProceedMu.Unlock()
	bumpAttentionRevision(cascadeID)
}

// IsProceedDismissed reports whether the plan-proceed reminder at currentTotalSteps
// was previously dismissed by the user.
func IsProceedDismissed(cascadeID string, currentTotalSteps int) bool {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return false
	}
	dismissedProceedMu.RLock()
	path := getDismissedProceedFilePath()
	if dismissedProceedLoaded && dismissedProceedFilePath == path {
		dismissedAt, ok := dismissedProceedSteps[cascadeID]
		dismissedProceedMu.RUnlock()
		if !ok {
			return false
		}
		if dismissedAt <= 0 {
			return true
		}
		return currentTotalSteps <= dismissedAt
	}
	dismissedProceedMu.RUnlock()

	dismissedProceedMu.Lock()
	ensureDismissedProceedLoadedLocked()
	dismissedAt, ok := dismissedProceedSteps[cascadeID]
	dismissedProceedMu.Unlock()
	if !ok {
		return false
	}
	if dismissedAt <= 0 {
		return true
	}
	return currentTotalSteps <= dismissedAt
}

// IsProceedDismissed reports whether the plan-proceed reminder for cascadeID is currently dismissed.
func (p *Proxy) IsProceedDismissed(cascadeID string, currentTotalSteps int) bool {
	return IsProceedDismissed(cascadeID, currentTotalSteps)
}

// proceedDismissedSignature returns a compact state token for HandleCascadeStream's rawSig
// so dismissing or restoring Proceed/Error/Interaction immediately breaks rawSig short-circuit and pushes an update.
func (p *Proxy) proceedDismissedSignature(cascadeID string, currentTotalSteps int) string {
	pd := 0
	if IsProceedDismissed(cascadeID, currentTotalSteps) {
		pd = 1
	}
	ed := 0
	if IsErrorDismissed(cascadeID, currentTotalSteps) {
		ed = 1
	}
	id := 0
	if IsInteractionDismissed(cascadeID, currentTotalSteps) {
		id = 1
	}
	return fmt.Sprintf("ad:%d%d%d", pd, ed, id)
}

// isSummaryArchived reports whether a trajectory summary map is archived either via
// upstream annotations, top-level archived flag, or local disk annotation backfill.
func isSummaryArchived(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
		if archived, ok := ann["archived"].(bool); ok {
			return archived
		}
	}
	if archived, ok := s["archived"].(bool); ok && archived {
		return true
	}
	return false
}

// IsCascadeArchived reports whether cascadeID is marked archived in summary annotations
// or in the local annotation .pbtxt file on disk.
func IsCascadeArchived(cascadeID string, summary map[string]interface{}) bool {
	return isCascadeArchivedInDirs(nil, cascadeID, summary)
}

func isCascadeArchivedInDirs(candidates []string, cascadeID string, summary map[string]interface{}) bool {
	if isSummaryArchived(summary) {
		return true
	}
	if cascadeID != "" {
		if diskArchived, found := readAnnotationArchivedInDirs(candidates, cascadeID); found && diskArchived {
			return true
		}
	}
	return false
}

func (p *Proxy) notifyCascadeAlertCleared(cascadeID, dismissKey, finalStatus string) {
	if p == nil || cascadeID == "" {
		return
	}
	p.mu.RLock()
	sink := p.notifier
	p.mu.RUnlock()
	if clearer, ok := sink.(CascadeAlertClearSink); ok && clearer != nil {
		safeGo("proceed.onCascadeAlertCleared", func() {
			clearer.OnCascadeAlertCleared(cascadeID, dismissKey, finalStatus)
		})
	}
}

func (p *Proxy) notifyCascadeRead(cascadeID string, readAt time.Time) {
	if p == nil {
		return
	}
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return
	}
	p.mu.RLock()
	sink := p.notifier
	p.mu.RUnlock()
	if reader, ok := sink.(CascadeReadSyncSink); ok && reader != nil {
		safeGo("proxy.onCascadeRead", func() {
			reader.OnCascadeRead(cascadeID, readAt)
		})
	}
}

// HandleDismissProceed serves POST /gateway/cascade/proceed/dismiss.
// It suppresses recurring Lock Screen / Dynamic Island / list-badge "Action Needed" reminders
// for an implementation plan awaiting Proceed without destroying the in-chat Proceed button.
func (p *Proxy) HandleDismissProceed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID  string `json:"cascadeId"`
		TotalSteps int    `json:"totalSteps"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	cascadeID := strings.TrimSpace(req.CascadeID)
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
		return
	}

	stepCount := req.TotalSteps
	if stepCount <= 0 {
		if details, err := p.FetchTrajectoryDetails(cascadeID, 500*time.Millisecond); err == nil && details != nil && details.TotalSteps > 0 {
			stepCount = details.TotalSteps
		}
	}

	MarkProceedDismissed(cascadeID, stepCount)
	ClearTrajectoryCache(cascadeID)
	p.invalidateAllTrajectories()
	p.notifyEnrichedListChanged()
	p.notifyStreamTouch(cascadeID)
	p.notifyCascadeAlertCleared(cascadeID, fmt.Sprintf("proceed:%d", stepCount), "COMPLETED")

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":              true,
		"cascadeId":       cascadeID,
		"dismissedAtStep": stepCount,
		"attentionRev":    AttentionRevision(cascadeID),
	})
}

// HandleDismissAttention serves POST /gateway/cascade/attention/dismiss.
// It allows any client (iOS, Android, Web PWA, Desktop Web) to ignore (or restore)
// error, waiting/asking interaction, and plan-proceed reminders with step-watermarked auto-revival.
func (p *Proxy) HandleDismissAttention(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID  string `json:"cascadeId"`
		Kind       string `json:"kind"` // "error" | "interaction" | "waiting" | "proceed" | "all"
		TotalSteps int    `json:"totalSteps"`
		Restore    bool   `json:"restore"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	cascadeID := strings.TrimSpace(req.CascadeID)
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = "all"
	}

	stepCount := req.TotalSteps
	if !req.Restore && stepCount <= 0 {
		if details, err := p.FetchTrajectoryDetails(cascadeID, 500*time.Millisecond); err == nil && details != nil && details.TotalSteps > 0 {
			stepCount = details.TotalSteps
		}
	}

	if req.Restore {
		prevRev := AttentionRevision(cascadeID)
		ClearAttentionDismissed(cascadeID, kind)
		if AttentionRevision(cascadeID) == prevRev {
			bumpAttentionRevision(cascadeID)
		}
	} else {
		MarkAttentionDismissed(cascadeID, kind, stepCount)
	}

	ClearTrajectoryCache(cascadeID)
	p.invalidateAllTrajectories()
	p.notifyEnrichedListChanged()
	p.notifyStreamTouch(cascadeID)
	if !req.Restore {
		p.notifyCascadeAlertCleared(cascadeID, fmt.Sprintf("attention:%s:%d", kind, stepCount), "COMPLETED")
	}
	p.events.requestCheck()

	rev := AttentionRevision(cascadeID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":              true,
		"cascadeId":       cascadeID,
		"kind":            kind,
		"restored":        req.Restore,
		"dismissedAtStep": stepCount,
		"attentionRev":    rev,
	})
}
