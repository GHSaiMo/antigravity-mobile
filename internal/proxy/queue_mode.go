package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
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
	"antigravity-mobile/internal/i18n"
)

const (
	QueueModeMerge         = "merge"
	QueueModeSequential    = "sequential"
	maxManagedQueueRetries = 5
	maxQueueModeMapEntries = 1000

	MessageDeliveryStrategyQueue     = "queue"
	MessageDeliveryStrategyImmediate = "immediate"

	upstreamDeliveryStrategyUnspecified    = "MESSAGE_DELIVERY_STRATEGY_UNSPECIFIED"
	upstreamDeliveryStrategyNextInvocation = "MESSAGE_DELIVERY_STRATEGY_NEXT_INVOCATION"
	upstreamDeliveryStrategyWhenIdle       = "MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE"
)

type managedQueueEntry struct {
	ID                 string                 `json:"id"`
	CascadeID          string                 `json:"cascadeId"`
	ClientMessageID    string                 `json:"clientMessageId,omitempty"`
	Text               string                 `json:"text"`
	Media              []string               `json:"media,omitempty"`
	ImageURLs          []string               `json:"imageUrls,omitempty"`
	MediaAttachmentIDs []string               `json:"mediaAttachmentIds,omitempty"`
	Timestamp          int64                  `json:"timestamp"`
	TargetModel        string                 `json:"targetModel,omitempty"`
	UILang             string                 `json:"uiLang,omitempty"`
	Payload            map[string]interface{} `json:"payload"`
	InFlight           bool                   `json:"inFlight,omitempty"`
	Attempts           int                    `json:"attempts,omitempty"`
}

type queueModeDiskSnapshot struct {
	Enabled        bool              `json:"enabled"`
	Modes          map[string]string `json:"modes"`
	PausedByRevert map[string]bool   `json:"pausedByRevert,omitempty"`
}

type managedQueueDiskSnapshot struct {
	Queues map[string][]managedQueueEntry `json:"queues"`
}

type dispatchedQueueMarker struct {
	ID              string
	ClientMessageID string
	NormText        string
	DispatchedAt    time.Time
}

const (
	dispatchedQueueMarkerTTL      = 35 * time.Second
	maxManagedQueueItemsPerCascade = 50
)

var (
	queueCoordMu             sync.RWMutex
	queuePersistMu           sync.Mutex
	queueCoordLoaded         bool
	queueCoordDir            string
	managedQueueEnabled      bool // Global feature switch; defaults to false (classic upstream passthrough)
	queueModesByCascade      = make(map[string]string)
	pausedByRevert           = make(map[string]bool)
	managedQueues            = make(map[string][]managedQueueEntry)
	dispatchingCascades      = make(map[string]bool)
	dispatchBackoff          = make(map[string]time.Time)
	recentlyDispatchedMap    = make(map[string][]dispatchedQueueMarker)
	queueModesPersistSeq     uint64
	queueModesPersistedSeq   uint64
	managedQueuePersistSeq   uint64
	managedQueuePersistedSeq uint64

	desktopDeliveryMu                sync.RWMutex
	desktopDeliveryCachedPath        string
	desktopDeliveryCachedModTime     time.Time
	desktopDeliveryCachedSize        int64
	desktopDeliveryCachedCheckedAt   time.Time
	desktopDeliveryCachedStrategy    string
	desktopDeliveryCachedExplicit    bool
	desktopOrchestratorExecutorModel string
	desktopDeliveryCachedExists      bool
	mendelSendImmediatelyKnown       bool
	mendelSendImmediatelyByDefault   bool
)

func setMendelSendImmediatelyByDefault(enabled bool) {
	desktopDeliveryMu.Lock()
	mendelSendImmediatelyKnown = true
	mendelSendImmediatelyByDefault = enabled
	desktopDeliveryMu.Unlock()
}

func getMendelSendImmediatelyByDefault() (enabled, known bool) {
	desktopDeliveryMu.RLock()
	enabled = mendelSendImmediatelyByDefault
	known = mendelSendImmediatelyKnown
	desktopDeliveryMu.RUnlock()
	return enabled, known
}

// resetDesktopDeliveryStrategyStateForTest clears cached desktop delivery strategy and Mendel flags in tests.
func resetDesktopDeliveryStrategyStateForTest() {
	desktopDeliveryMu.Lock()
	desktopDeliveryCachedPath = ""
	desktopDeliveryCachedModTime = time.Time{}
	desktopDeliveryCachedSize = 0
	desktopDeliveryCachedCheckedAt = time.Time{}
	desktopDeliveryCachedStrategy = ""
	desktopDeliveryCachedExplicit = false
	desktopOrchestratorExecutorModel = ""
	desktopDeliveryCachedExists = false
	mendelSendImmediatelyKnown = false
	mendelSendImmediatelyByDefault = false
	desktopDeliveryMu.Unlock()
}

func invalidateDesktopDeliveryStrategyCache() {
	desktopDeliveryMu.Lock()
	desktopDeliveryCachedPath = ""
	desktopDeliveryCachedModTime = time.Time{}
	desktopDeliveryCachedSize = 0
	desktopDeliveryCachedCheckedAt = time.Time{}
	desktopOrchestratorExecutorModel = ""
	desktopDeliveryMu.Unlock()
}

// normalizeDesktopDeliveryStrategy converts user/API/upstream strategy strings into canonical
// "immediate" or "queue".
func normalizeDesktopDeliveryStrategy(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "immediate", "instant", "send_immediately", "send-immediately", "next_invocation",
		"message_delivery_strategy_next_invocation", "1":
		return MessageDeliveryStrategyImmediate, true
	case "queue", "queued", "when_idle", "when-idle", "message_delivery_strategy_when_idle", "2":
		return MessageDeliveryStrategyQueue, true
	default:
		return "", false
	}
}

func normalizeDesktopDeliveryStrategyValue(raw interface{}) (string, bool) {
	if raw == nil {
		return "", false
	}
	switch v := raw.(type) {
	case float64:
		switch int(v) {
		case 1:
			return MessageDeliveryStrategyImmediate, true
		case 2:
			return MessageDeliveryStrategyQueue, true
		default:
			return "", false
		}
	case int:
		switch v {
		case 1:
			return MessageDeliveryStrategyImmediate, true
		case 2:
			return MessageDeliveryStrategyQueue, true
		default:
			return "", false
		}
	case int64:
		switch v {
		case 1:
			return MessageDeliveryStrategyImmediate, true
		case 2:
			return MessageDeliveryStrategyQueue, true
		default:
			return "", false
		}
	case string:
		up := strings.ToUpper(strings.TrimSpace(v))
		if up == "" || up == "0" || up == upstreamDeliveryStrategyUnspecified {
			return "", false
		}
		return normalizeDesktopDeliveryStrategy(up)
	default:
		return "", false
	}
}

func upstreamEnumForDesktopDeliveryStrategy(strategy string) string {
	if strategy == MessageDeliveryStrategyImmediate {
		return upstreamDeliveryStrategyNextInvocation
	}
	return upstreamDeliveryStrategyWhenIdle
}

// readDesktopUserSettingsCached reads Antigravity Desktop's persisted userSettings fields
// (queuedMessageDeliveryStrategy and orchestratorExecutorModel) from ~/.gemini/config/config.json
// using a shared stat-validated cache (with a 50ms racy-mtime guard for coarse-clock filesystems).
// Empty/unreadable/malformed files are also cached against (modTime, size) to prevent per-tick disk storms.
func readDesktopUserSettingsCached() (strategy string, explicit bool, executorModel string) {
	cfgPath := resolveLocalGeminiConfigPath()
	if cfgPath == "" {
		return "", false, ""
	}
	now := time.Now()
	fi, statErr := os.Stat(cfgPath)
	exists := statErr == nil && fi != nil
	var modTime time.Time
	var size int64
	if exists {
		modTime = fi.ModTime()
		size = fi.Size()
	}
	racyFresh := exists && !modTime.IsZero() && now.Sub(modTime) < 50*time.Millisecond

	if !racyFresh {
		desktopDeliveryMu.RLock()
		if desktopDeliveryCachedPath == cfgPath && !desktopDeliveryCachedCheckedAt.IsZero() {
			if !exists && !desktopDeliveryCachedExists {
				s, ex, em := desktopDeliveryCachedStrategy, desktopDeliveryCachedExplicit, desktopOrchestratorExecutorModel
				desktopDeliveryMu.RUnlock()
				return s, ex, em
			}
			if exists && desktopDeliveryCachedExists &&
				desktopDeliveryCachedModTime.Equal(modTime) &&
				desktopDeliveryCachedSize == size {
				s, ex, em := desktopDeliveryCachedStrategy, desktopDeliveryCachedExplicit, desktopOrchestratorExecutorModel
				desktopDeliveryMu.RUnlock()
				return s, ex, em
			}
		}
		desktopDeliveryMu.RUnlock()
	}

	if !exists {
		desktopDeliveryMu.Lock()
		desktopDeliveryCachedPath = cfgPath
		desktopDeliveryCachedModTime = time.Time{}
		desktopDeliveryCachedSize = 0
		desktopDeliveryCachedCheckedAt = now
		desktopDeliveryCachedStrategy = ""
		desktopDeliveryCachedExplicit = false
		desktopOrchestratorExecutorModel = ""
		desktopDeliveryCachedExists = false
		desktopDeliveryMu.Unlock()
		return "", false, ""
	}

	raw, err := os.ReadFile(cfgPath)
	if err == nil && len(raw) > 0 {
		var doc struct {
			UserSettings map[string]interface{} `json:"userSettings"`
		}
		if json.Unmarshal(raw, &doc) == nil && doc.UserSettings != nil {
			strategy, explicit = normalizeDesktopDeliveryStrategyValue(doc.UserSettings["queuedMessageDeliveryStrategy"])
			if rawExec, ok := doc.UserSettings["orchestratorExecutorModel"].(string); ok {
				val := strings.TrimSpace(rawExec)
				if val != "" && !strings.EqualFold(val, "MODEL_UNSPECIFIED") {
					executorModel = val
				}
			}
		}
	}

	desktopDeliveryMu.Lock()
	desktopDeliveryCachedPath = cfgPath
	desktopDeliveryCachedModTime = modTime
	desktopDeliveryCachedSize = size
	desktopDeliveryCachedCheckedAt = now
	desktopDeliveryCachedStrategy = strategy
	desktopDeliveryCachedExplicit = explicit
	desktopOrchestratorExecutorModel = executorModel
	desktopDeliveryCachedExists = true
	desktopDeliveryMu.Unlock()
	return strategy, explicit, executorModel
}

// readDesktopQueuedMessageDeliveryStrategyCached reads Antigravity Desktop's persisted
// userSettings.queuedMessageDeliveryStrategy from ~/.gemini/config/config.json using a
// stat-validated cache so desktop toggles propagate to mobile streams within one tick.
func readDesktopQueuedMessageDeliveryStrategyCached() (strategy string, explicit bool) {
	strategy, explicit, _ = readDesktopUserSettingsCached()
	return strategy, explicit
}

// GetMessageDeliveryStrategy resolves Antigravity Desktop's effective follow-up delivery strategy
// ("immediate" or "queue") following Desktop's exact precedence:
// 1. Explicit ~/.gemini/config/config.json userSettings.queuedMessageDeliveryStrategy
// 2. Upstream Mendel flag "enable-send-immediately-by-default"
// 3. Fallback default "queue" (MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE)
func (p *Proxy) GetMessageDeliveryStrategy() string {
	if strategy, explicit := readDesktopQueuedMessageDeliveryStrategyCached(); explicit {
		return strategy
	}
	if enabled, known := getMendelSendImmediatelyByDefault(); known {
		if enabled {
			return MessageDeliveryStrategyImmediate
		}
		return MessageDeliveryStrategyQueue
	}
	return MessageDeliveryStrategyQueue
}

// SetMessageDeliveryStrategy updates Antigravity Desktop's queuedMessageDeliveryStrategy via
// JetboxWriteState (so Desktop UI updates live without restart) and ensures ~/.gemini/config/config.json
// persists the canonical enum atomically, then wakes active mobile/web streams.
func (p *Proxy) SetMessageDeliveryStrategy(ctx context.Context, rawStrategy string) (string, error) {
	strategy, ok := normalizeDesktopDeliveryStrategy(rawStrategy)
	if !ok {
		return "", fmt.Errorf("invalid deliveryStrategy %q (expected immediate or queue)", rawStrategy)
	}
	enumVal := upstreamEnumForDesktopDeliveryStrategy(strategy)

	upstreamWrote := false
	if p != nil {
		if port, _ := p.ActiveUpstream(); port > 0 {
			rpcCtx := ctx
			if rpcCtx == nil {
				rpcCtx = context.Background()
			}
			rpcCtx, cancel := context.WithTimeout(rpcCtx, 2500*time.Millisecond)
			_, status, err := p.callUpstreamRPC(rpcCtx, "JetboxWriteState", map[string]interface{}{
				"userConfig": map[string]interface{}{
					"userSettings": map[string]interface{}{
						"queuedMessageDeliveryStrategy": enumVal,
					},
				},
			})
			cancel()
			if err == nil && status >= 200 && status < 300 {
				upstreamWrote = true
			} else if err != nil || status >= 400 {
				slog.Warn("[Queue] JetboxWriteState for queuedMessageDeliveryStrategy failed; falling back to local config.json", "strategy", strategy, "status", status, "err", err)
			}
		}
	}

	// Ensure local config.json reflects the exact value (even if LS is offline or flushes asynchronously).
	needLocalWrite := !upstreamWrote
	if upstreamWrote {
		invalidateDesktopDeliveryStrategyCache()
		if cur, explicit := readDesktopQueuedMessageDeliveryStrategyCached(); !explicit || cur != strategy {
			needLocalWrite = true
		}
	}
	if needLocalWrite {
		if err := mutateLocalGeminiConfig(true, func(doc map[string]interface{}) (bool, error) {
			us, _ := doc["userSettings"].(map[string]interface{})
			if us == nil {
				us = make(map[string]interface{})
			}
			if prev, ok := normalizeDesktopDeliveryStrategyValue(us["queuedMessageDeliveryStrategy"]); ok && prev == strategy {
				if prevStr, isStr := us["queuedMessageDeliveryStrategy"].(string); isStr && prevStr == enumVal {
					return false, nil
				}
			}
			us["queuedMessageDeliveryStrategy"] = enumVal
			doc["userSettings"] = us
			return true, nil
		}); err != nil {
			if !upstreamWrote {
				return "", err
			}
			slog.Warn("[Queue] failed to persist queuedMessageDeliveryStrategy locally after upstream write", "err", err)
		}
	}

	invalidateDesktopDeliveryStrategyCache()
	if p != nil {
		p.notifyAllStreamTouch()
		p.notifyEnrichedListChanged()
	}
	return strategy, nil
}

type pendingQueueFileWrite struct {
	path      string
	modeSnap  *queueModeDiskSnapshot
	queueSnap *managedQueueDiskSnapshot
	seq       uint64
}

func normalizeQueueMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "merge", "merged", "combine", "combined":
		return QueueModeMerge, true
	case "sequential", "single", "one_by_one", "fifo", "serial":
		return QueueModeSequential, true
	default:
		return QueueModeMerge, false
	}
}

func queueModeFilePath() string {
	return filepath.Join(config.GetDataDir(), "queue_mode_state.json")
}

func managedQueueFilePath() string {
	return filepath.Join(config.GetDataDir(), "managed_queue.json")
}

func loadQueueCoordFromDisk(dir string) (enabled bool, modes map[string]string, paused map[string]bool, queues map[string][]managedQueueEntry) {
	modes = make(map[string]string)
	paused = make(map[string]bool)
	queues = make(map[string][]managedQueueEntry)

	if raw, err := os.ReadFile(filepath.Join(dir, "queue_mode_state.json")); err == nil && len(raw) > 0 {
		var snap queueModeDiskSnapshot
		if json.Unmarshal(raw, &snap) == nil {
			enabled = snap.Enabled
			if snap.Modes != nil {
				for cid, mode := range snap.Modes {
					if norm, ok := normalizeQueueMode(mode); ok && strings.TrimSpace(cid) != "" {
						modes[strings.TrimSpace(cid)] = norm
					}
				}
			}
			for cid, p := range snap.PausedByRevert {
				if p && strings.TrimSpace(cid) != "" {
					paused[strings.TrimSpace(cid)] = true
				}
			}
		}
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "managed_queue.json")); err == nil && len(raw) > 0 {
		var snap managedQueueDiskSnapshot
		if json.Unmarshal(raw, &snap) == nil && snap.Queues != nil {
			for cid, items := range snap.Queues {
				cid = strings.TrimSpace(cid)
				if cid != "" && len(items) > 0 {
					// Recover any entries left inFlight from an unclean gateway restart.
					for i := range items {
						items[i].InFlight = false
					}
					queues[cid] = items
				}
			}
		}
	}
	return enabled, modes, paused, queues
}

// ensureQueueCoordLoaded uses an RLock fast path and performs cold disk reads outside queueCoordMu.
func ensureQueueCoordLoaded() {
	dir := config.GetDataDir()
	queueCoordMu.RLock()
	if queueCoordLoaded && queueCoordDir == dir {
		queueCoordMu.RUnlock()
		return
	}
	queueCoordMu.RUnlock()

	enabled, modes, paused, queues := loadQueueCoordFromDisk(dir)

	queueCoordMu.Lock()
	if queueCoordLoaded && queueCoordDir == dir {
		queueCoordMu.Unlock()
		return
	}
	queueCoordDir = dir
	queueCoordLoaded = true
	managedQueueEnabled = enabled
	queueModesByCascade = modes
	pausedByRevert = paused
	managedQueues = queues
	queueCoordMu.Unlock()
}

func ensureQueueCoordLoadedLocked() {
	dir := config.GetDataDir()
	if queueCoordLoaded && queueCoordDir == dir {
		return
	}
	enabled, modes, paused, queues := loadQueueCoordFromDisk(dir)
	queueCoordDir = dir
	queueCoordLoaded = true
	managedQueueEnabled = enabled
	queueModesByCascade = modes
	pausedByRevert = paused
	managedQueues = queues
}

func prepareQueueModesPersistLocked() pendingQueueFileWrite {
	if len(queueModesByCascade) > maxQueueModeMapEntries {
		// Trim arbitrary excess entries to keep disk state bounded.
		excess := len(queueModesByCascade) - maxQueueModeMapEntries
		for k := range queueModesByCascade {
			if excess <= 0 {
				break
			}
			delete(queueModesByCascade, k)
			excess--
		}
	}
	if len(pausedByRevert) > maxQueueModeMapEntries {
		// Evict entries without queued messages first, then arbitrary excess.
		excess := len(pausedByRevert) - maxQueueModeMapEntries
		for k := range pausedByRevert {
			if excess <= 0 {
				break
			}
			if len(managedQueues[k]) == 0 {
				delete(pausedByRevert, k)
				excess--
			}
		}
		for k := range pausedByRevert {
			if excess <= 0 {
				break
			}
			delete(pausedByRevert, k)
			excess--
		}
	}
	path := queueModeFilePath()
	modesCopy := make(map[string]string, len(queueModesByCascade))
	for k, v := range queueModesByCascade {
		modesCopy[k] = v
	}
	var pausedCopy map[string]bool
	if len(pausedByRevert) > 0 {
		pausedCopy = make(map[string]bool, len(pausedByRevert))
		for k, v := range pausedByRevert {
			pausedCopy[k] = v
		}
	}
	queueModesPersistSeq++
	return pendingQueueFileWrite{
		path: path,
		modeSnap: &queueModeDiskSnapshot{
			Enabled:        managedQueueEnabled,
			Modes:          modesCopy,
			PausedByRevert: pausedCopy,
		},
		seq: queueModesPersistSeq,
	}
}

func commitQueueModesPersist(w pendingQueueFileWrite) {
	if w.path == "" || w.modeSnap == nil {
		return
	}
	queuePersistMu.Lock()
	defer queuePersistMu.Unlock()
	if w.seq <= queueModesPersistedSeq {
		return
	}
	raw, err := json.Marshal(w.modeSnap)
	if err != nil || len(raw) == 0 {
		return
	}
	if err := writeFileAtomic(w.path, raw, 0o600); err == nil {
		queueModesPersistedSeq = w.seq
	}
}

// PurgeDeletedCascadeQueueState releases per-cascade queue state when a cascade is deleted.
func PurgeDeletedCascadeQueueState(cascadeID string) {
	ClearManagedQueueStateForCascade(cascadeID)
}

// PauseManagedQueueForRevert pauses automatic managed-queue dispatch for cascadeID when it has
// queued managed items, until the user explicitly sends a new message or removes all queued items.
// Returns true if this call newly transitioned cascadeID into the paused state.
func (p *Proxy) PauseManagedQueueForRevert(cascadeID string) bool {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return false
	}
	newlyPaused := false
	var modeWrite pendingQueueFileWrite
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	if len(managedQueues[cid]) > 0 && !pausedByRevert[cid] {
		pausedByRevert[cid] = true
		modeWrite = prepareQueueModesPersistLocked()
		newlyPaused = true
	}
	queueCoordMu.Unlock()
	commitQueueModesPersist(modeWrite)
	if newlyPaused && p != nil {
		p.notifyStreamTouch(cid)
	}
	return newlyPaused
}

// ResumeManagedQueueForRevert clears a revert-induced managed-queue pause for cascadeID.
func (p *Proxy) ResumeManagedQueueForRevert(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	changed := false
	var modeWrite pendingQueueFileWrite
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	if pausedByRevert[cid] {
		delete(pausedByRevert, cid)
		modeWrite = prepareQueueModesPersistLocked()
		changed = true
	}
	queueCoordMu.Unlock()
	commitQueueModesPersist(modeWrite)
	if changed && p != nil {
		p.notifyStreamTouch(cid)
	}
}

// ManagedQueueSignature returns a compact state signature for reactive stream change detection.
func (p *Proxy) ManagedQueueSignature(cascadeID string) string {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return ""
	}
	ensureQueueCoordLoaded()
	queueCoordMu.RLock()
	sig := managedQueueSignatureLocked(cid)
	queueCoordMu.RUnlock()
	return sig
}

func managedQueueSignatureLocked(cid string) string {
	entries := managedQueues[cid]
	paused := pausedByRevert[cid]
	if len(entries) == 0 && !paused {
		return ""
	}
	var b strings.Builder
	if paused {
		b.WriteString("P|")
	}
	for i, e := range entries {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(e.ID)
		if e.InFlight {
			b.WriteString(":F")
		}
	}
	return b.String()
}

// liveStreamQueueAuxSnapshot captures ManagedQueueSignature, ManagedQueueEnabled, and QueueMode
// under a single RLock for stream hot-path signature computation.
func (p *Proxy) liveStreamQueueAuxSnapshot(cascadeID string) (mqSig string, managedOn bool, qMode string) {
	cid := strings.TrimSpace(cascadeID)
	ensureQueueCoordLoaded()
	queueCoordMu.RLock()
	managedOn = managedQueueEnabled
	qMode = QueueModeMerge
	if cid != "" {
		mqSig = managedQueueSignatureLocked(cid)
		if m, ok := queueModesByCascade[cid]; ok && m != "" {
			qMode = m
		}
	}
	queueCoordMu.RUnlock()
	return mqSig, managedOn, qMode
}

// GetManagedQueueEnabled reports whether the global managed merge-queue feature is enabled.
// Defaults to false so classic upstream native queuing is preserved unless explicitly opted in.
func (p *Proxy) GetManagedQueueEnabled() bool {
	ensureQueueCoordLoaded()
	queueCoordMu.RLock()
	enabled := managedQueueEnabled
	queueCoordMu.RUnlock()
	return enabled
}

// SetManagedQueueEnabled toggles the global managed merge-queue feature and persists it.
func (p *Proxy) SetManagedQueueEnabled(enabled bool) bool {
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	managedQueueEnabled = enabled
	modeWrite := prepareQueueModesPersistLocked()
	queueCoordMu.Unlock()
	commitQueueModesPersist(modeWrite)
	if p != nil {
		if enabled {
			p.ensureManagedQueueWatcherStarted()
		}
		p.notifyAllStreamTouch()
		p.notifyEnrichedListChanged()
	}
	return enabled
}

// ClearManagedQueueStateForCascade drops all persisted and in-memory queue state for a deleted cascade.
func ClearManagedQueueStateForCascade(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	var modeWrite, queueWrite pendingQueueFileWrite
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	changedModes := false
	if _, ok := queueModesByCascade[cid]; ok {
		delete(queueModesByCascade, cid)
		changedModes = true
	}
	if pausedByRevert[cid] {
		delete(pausedByRevert, cid)
		changedModes = true
	}
	changedQueues := false
	if _, ok := managedQueues[cid]; ok {
		delete(managedQueues, cid)
		changedQueues = true
	}
	delete(dispatchingCascades, cid)
	delete(dispatchBackoff, cid)
	delete(recentlyDispatchedMap, cid)
	if changedModes {
		modeWrite = prepareQueueModesPersistLocked()
	}
	if changedQueues {
		queueWrite = prepareManagedQueuesPersistLocked()
	}
	queueCoordMu.Unlock()
	commitQueueModesPersist(modeWrite)
	commitManagedQueuesPersist(queueWrite)
}

func prepareManagedQueuesPersistLocked() pendingQueueFileWrite {
	path := managedQueueFilePath()
	queuesCopy := make(map[string][]managedQueueEntry, len(managedQueues))
	for k, items := range managedQueues {
		if len(items) > 0 {
			cp := make([]managedQueueEntry, len(items))
			copy(cp, items)
			queuesCopy[k] = cp
		}
	}
	managedQueuePersistSeq++
	return pendingQueueFileWrite{
		path:      path,
		queueSnap: &managedQueueDiskSnapshot{Queues: queuesCopy},
		seq:       managedQueuePersistSeq,
	}
}

func commitManagedQueuesPersist(w pendingQueueFileWrite) {
	if w.path == "" || w.queueSnap == nil {
		return
	}
	queuePersistMu.Lock()
	defer queuePersistMu.Unlock()
	if w.seq <= managedQueuePersistedSeq {
		return
	}
	raw, err := json.Marshal(w.queueSnap)
	if err != nil || len(raw) == 0 {
		return
	}
	if err := writeFileAtomic(w.path, raw, 0o600); err == nil {
		managedQueuePersistedSeq = w.seq
	}
}

// SweepManagedQueueMaps prunes expired dispatch backoff deadlines and recently-dispatched markers.
func SweepManagedQueueMaps(now time.Time) int {
	if now.IsZero() {
		now = time.Now()
	}
	pruned := 0
	queueCoordMu.Lock()
	for cid, until := range dispatchBackoff {
		if !now.Before(until) {
			delete(dispatchBackoff, cid)
			pruned++
		}
	}
	for cid := range recentlyDispatchedMap {
		before := len(recentlyDispatchedMap[cid])
		pruneDispatchedLocked(cid, now)
		if after := len(recentlyDispatchedMap[cid]); after < before {
			pruned += before - after
		}
	}
	queueCoordMu.Unlock()
	return pruned
}

// GetQueueMode returns the active queue dispatch mode ("merge" by default, or "sequential") for a cascade.
func (p *Proxy) GetQueueMode(cascadeID string) string {
	cid := strings.TrimSpace(cascadeID)
	ensureQueueCoordLoaded()
	queueCoordMu.RLock()
	mode := QueueModeMerge
	if cid != "" {
		if m, ok := queueModesByCascade[cid]; ok && m != "" {
			mode = m
		}
	}
	queueCoordMu.RUnlock()
	return mode
}

// SetQueueMode persists the queue dispatch mode for a cascade and wakes active streams.
func (p *Proxy) SetQueueMode(cascadeID, rawMode string) (string, error) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return "", fmt.Errorf("cascadeId is required")
	}
	mode, ok := normalizeQueueMode(rawMode)
	if !ok {
		return "", fmt.Errorf("invalid mode %q (expected merge or sequential)", rawMode)
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	queueModesByCascade[cid] = mode
	modeWrite := prepareQueueModesPersistLocked()
	queueCoordMu.Unlock()
	commitQueueModesPersist(modeWrite)

	if p != nil {
		p.notifyStreamTouch(cid)
	}
	return mode, nil
}

// HandleQueueMode serves GET/PUT/POST /gateway/queue-mode.
func (p *Proxy) HandleQueueMode(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cid := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		enabled := p.GetManagedQueueEnabled()
		mode := p.GetQueueMode(cid)
		deliveryStrategy := p.GetMessageDeliveryStrategy()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"deliveryStrategy": deliveryStrategy,
			"enabled":          enabled,
			"cascadeId":        cid,
			"mode":             mode,
		})
	case http.MethodPut, http.MethodPost:
		var req struct {
			DeliveryStrategy string `json:"deliveryStrategy,omitempty"`
			Enabled          *bool  `json:"enabled,omitempty"`
			CascadeID        string `json:"cascadeId"`
			Mode             string `json:"mode"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, "invalid json body", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(req.CascadeID) == "" {
			req.CascadeID = strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		}
		hasDeliveryStrategy := strings.TrimSpace(req.DeliveryStrategy) != ""
		if hasDeliveryStrategy {
			if _, err := p.SetMessageDeliveryStrategy(r.Context(), req.DeliveryStrategy); err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		if req.Enabled != nil {
			p.SetManagedQueueEnabled(*req.Enabled)
		}
		cid := strings.TrimSpace(req.CascadeID)
		mode := p.GetQueueMode(cid)
		if cid != "" && strings.TrimSpace(req.Mode) != "" {
			var err error
			mode, err = p.SetQueueMode(cid, req.Mode)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		} else if req.Enabled == nil && !hasDeliveryStrategy {
			// Backward-compatible validation when neither deliveryStrategy, enabled, nor valid cascadeId+mode supplied.
			var err error
			mode, err = p.SetQueueMode(cid, req.Mode)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":               true,
			"deliveryStrategy": p.GetMessageDeliveryStrategy(),
			"enabled":          p.GetManagedQueueEnabled(),
			"cascadeId":        cid,
			"mode":             mode,
		})
	default:
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
	}
}

func isWhenIdleStrategyValue(raw interface{}) bool {
	if raw == nil {
		return false
	}
	switch v := raw.(type) {
	case float64:
		return int(v) == 2
	case int:
		return v == 2
	case int64:
		return v == 2
	case string:
		up := strings.ToUpper(strings.TrimSpace(v))
		return up == "2" || strings.Contains(up, "WHEN_IDLE")
	default:
		return false
	}
}

func isForceImmediateStrategyValue(raw interface{}) bool {
	if raw == nil {
		return false
	}
	switch v := raw.(type) {
	case float64:
		return int(v) == 1
	case int:
		return v == 1
	case int64:
		return v == 1
	case string:
		up := strings.ToUpper(strings.TrimSpace(v))
		return up == "1" || strings.Contains(up, "NEXT_INVOCATION") || strings.Contains(up, "IMMEDIATE")
	default:
		return false
	}
}

// PauseManagedQueueDispatch delays automatic queue draining for cascadeID (e.g. after user clicks Stop).
func (p *Proxy) PauseManagedQueueDispatch(cascadeID string, d time.Duration) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || d <= 0 {
		return
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	nextAt := time.Now().Add(d)
	if cur, ok := dispatchBackoff[cid]; !ok || nextAt.After(cur) {
		dispatchBackoff[cid] = nextAt
	}
	queueCoordMu.Unlock()
}

func shouldHoldInManagedQueue(p *Proxy, cascadeID string, rawMap map[string]interface{}, queueAware bool) bool {
	if p == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	cid := strings.TrimSpace(cascadeID)
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	enabled := managedQueueEnabled
	_, hasExplicit := queueModesByCascade[cid]
	hasExisting := len(managedQueues[cid]) > 0
	isDispatching := dispatchingCascades[cid]
	queueCoordMu.Unlock()

	// When the global managed merge-queue switch is OFF (default) and no managed items are
	// draining, always preserve classic upstream native queuing with zero gateway interception.
	if !enabled && !hasExisting && !isDispatching {
		return false
	}

	// Strict FIFO guardrail: if earlier messages are already waiting (or actively dispatching)
	// in this cascade's managed queue, NEVER let a newer normal (non-force-immediate) message
	// jump ahead of them! Append it to the queue so it merges or runs strictly in FIFO order.
	if !isForceImmediateStrategyValue(rawMap["deliveryStrategy"]) && (hasExisting || isDispatching) {
		return true
	}

	if !isWhenIdleStrategyValue(rawMap["deliveryStrategy"]) {
		return false
	}

	// Hold BOTH "merge" and "sequential" WHEN_IDLE messages in the gateway's fast disk-backed
	// managed queue so clients never block 50-70s on upstream SendUserCascadeMessage while an
	// agent turn is actively running.
	if !queueAware && !hasExplicit && !hasExisting {
		return false
	}
	return true
}

// isQueuedImageMedia returns true only for genuine image MIME types or image file extensions,
// preventing video (.mp4/.mov/.webm) or document attachments from polluting imageUrls[].
func isQueuedImageMedia(mimeType, uri string) bool {
	mt := strings.ToLower(strings.TrimSpace(mimeType))
	if mt != "" {
		return strings.HasPrefix(mt, "image/")
	}
	clean := strings.ToLower(strings.TrimSpace(uri))
	if clean == "" {
		return false
	}
	if idx := strings.IndexAny(clean, "?#"); idx >= 0 {
		clean = clean[:idx]
	}
	switch filepath.Ext(clean) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".heic", ".heif", ".bmp", ".tiff", ".tif", ".svg", ".avif":
		return true
	default:
		return false
	}
}

func generateManagedQueueID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "mgyq-" + hex.EncodeToString(b[:])
}

func extractDisplayFromRawMessage(rawMap map[string]interface{}) (text string, media []string, imageURLs []string) {
	var parts []string
	var firstQuotePreview string
	if items, ok := rawMap["items"].([]interface{}); ok && len(items) > 0 {
		for _, it := range items {
			m, ok := it.(map[string]interface{})
			if !ok {
				continue
			}
			if t, ok := m["text"].(string); ok && strings.TrimSpace(t) != "" {
				parts = append(parts, t)
			} else if name, _, isSlash := slashCommandName(m); isSlash && name != "" {
				parts = append(parts, "/"+name)
			} else if firstQuotePreview == "" {
				if scopeObj, ok := m["item"].(map[string]interface{}); ok {
					if tb, ok := scopeObj["textBlock"].(map[string]interface{}); ok {
						if content, _ := tb["content"].(string); strings.TrimSpace(content) != "" {
							collapsed := strings.Join(strings.Fields(content), " ")
							runes := []rune(collapsed)
							if len(runes) > 64 {
								collapsed = string(runes[:64]) + "…"
							}
							firstQuotePreview = "“" + collapsed + "”"
						}
					}
				}
			}
		}
	}
	if len(parts) > 0 {
		text = strings.TrimSpace(strings.Join(parts, ""))
	} else if t, ok := rawMap["text"].(string); ok && strings.TrimSpace(t) != "" {
		text = strings.TrimSpace(t)
	} else if firstQuotePreview != "" {
		text = firstQuotePreview
	}

	if mediaList, ok := rawMap["media"].([]interface{}); ok {
		for _, item := range mediaList {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			mt, _ := m["mimeType"].(string)
			u, _ := m["uri"].(string)
			if b64, ok := m["inlineData"].(string); ok && b64 != "" {
				if mt == "" || strings.HasPrefix(strings.ToLower(strings.TrimSpace(mt)), "image/") {
					media = append(media, b64)
				}
			} else if u != "" && isQueuedImageMedia(mt, u) {
				imageURLs = append(imageURLs, u)
			}
		}
	}
	return text, media, imageURLs
}

func cloneRawPayloadMap(src map[string]interface{}) map[string]interface{} {
	if src == nil {
		return map[string]interface{}{}
	}
	raw, err := json.Marshal(src)
	if err != nil {
		return src
	}
	var out map[string]interface{}
	if json.Unmarshal(raw, &out) != nil || out == nil {
		return map[string]interface{}{}
	}
	return out
}

// EnqueueManagedQueueItem appends a WHEN_IDLE message to the gateway's disk-backed managed queue.
func (p *Proxy) EnqueueManagedQueueItem(cascadeID, clientMsgID, targetModel string, rawMap map[string]interface{}) QueuedMessageItem {
	return p.EnqueueManagedQueueItemWithMediaIDsAndLang(cascadeID, clientMsgID, targetModel, rawMap, nil, "")
}

// EnqueueManagedQueueItemWithMediaIDs avoids persisting duplicate multi-MB base64 payloads when
// Inbox attachment IDs exist, keeping lightweight attachmentId references on disk and in WS frames.
func (p *Proxy) EnqueueManagedQueueItemWithMediaIDs(cascadeID, clientMsgID, targetModel string, rawMap map[string]interface{}, hydratedMediaIDs []string) QueuedMessageItem {
	return p.EnqueueManagedQueueItemWithMediaIDsAndLang(cascadeID, clientMsgID, targetModel, rawMap, hydratedMediaIDs, "")
}

// EnqueueManagedQueueItemWithMediaIDsAndLang records the caller's resolved UI language alongside
// the queued message so merged dispatch attachment tags match the user's locale.
func (p *Proxy) EnqueueManagedQueueItemWithMediaIDsAndLang(cascadeID, clientMsgID, targetModel string, rawMap map[string]interface{}, hydratedMediaIDs []string, uiLang string) QueuedMessageItem {
	item, _ := p.enqueueManagedQueueItemInternal(cascadeID, clientMsgID, targetModel, rawMap, hydratedMediaIDs, uiLang, 0)
	return item
}

// tryEnqueueGuestManagedQueueItem atomically enforces maxGuestItems under queueCoordMu
// before appending a guest-originated queue entry, preventing concurrent guest requests
// from racing past the per-cascade guest queue limit.
func (p *Proxy) tryEnqueueGuestManagedQueueItem(cascadeID, clientMsgID string, rawMap map[string]interface{}, maxGuestItems int) (QueuedMessageItem, bool) {
	if maxGuestItems <= 0 {
		return QueuedMessageItem{}, false
	}
	return p.enqueueManagedQueueItemInternal(cascadeID, clientMsgID, "", rawMap, nil, "", maxGuestItems)
}

// ActiveManagedQueueAttachmentIDs returns all inbox attachment IDs referenced by persisted
// managed-queue entries so CleanupInbox never garbage-collects files awaiting dispatch.
func ActiveManagedQueueAttachmentIDs() map[string]struct{} {
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	var out map[string]struct{}
	for _, list := range managedQueues {
		for _, e := range list {
			for _, id := range e.MediaAttachmentIDs {
				if out == nil {
					out = make(map[string]struct{})
				}
				out[id] = struct{}{}
			}
		}
	}
	queueCoordMu.Unlock()
	return out
}

func (p *Proxy) enqueueManagedQueueItemInternal(cascadeID, clientMsgID, targetModel string, rawMap map[string]interface{}, hydratedMediaIDs []string, uiLang string, maxGuestItems int) (QueuedMessageItem, bool) {
	cid := strings.TrimSpace(cascadeID)
	cmid := strings.TrimSpace(clientMsgID)
	nowMs := time.Now().UnixMilli()
	payloadCopy := cloneRawPayloadMap(rawMap)
	delete(payloadCopy, "deliveryStrategy")
	delete(payloadCopy, "draftScopeKey")
	delete(payloadCopy, "useCloudDraft")
	delete(payloadCopy, "draftRev")
	if _, hasMedia := payloadCopy["media"]; hasMedia || len(hydratedMediaIDs) > 0 {
		delete(payloadCopy, "images")
	}

	var storedMediaIDs []string
	var extraImageURLs []string
	if len(hydratedMediaIDs) > 0 {
		for _, id := range hydratedMediaIDs {
			if clean := strings.ToLower(strings.TrimSpace(id)); clean != "" {
				storedMediaIDs = append(storedMediaIDs, clean)
				extraImageURLs = append(extraImageURLs, "/api/v1/attachments/"+clean)
			}
		}
		// Strip multi-MB inlineData copies from disk/WS when Inbox IDs can re-hydrate at dispatch time.
		if mList, ok := payloadCopy["media"].([]interface{}); ok {
			keptMedia := make([]interface{}, 0, len(mList))
			for _, it := range mList {
				m, ok := it.(map[string]interface{})
				if !ok {
					continue
				}
				if b64, _ := m["inlineData"].(string); strings.TrimSpace(b64) != "" {
					continue
				}
				keptMedia = append(keptMedia, m)
			}
			if len(keptMedia) > 0 {
				payloadCopy["media"] = keptMedia
			} else {
				delete(payloadCopy, "media")
			}
		}
	} else {
		// Spill large direct inline media (>32 KiB base64) to host Attachment Inbox instead of
		// duplicating multi-MB base64 blobs in RAM, managed_queue.json, and WS frames.
		if spilledIDs, err := spillInlineMediaToInbox(payloadCopy, maxManagedQueueInlineMediaB64Bytes); err == nil && len(spilledIDs) > 0 {
			for _, id := range spilledIDs {
				storedMediaIDs = append(storedMediaIDs, id)
				extraImageURLs = append(extraImageURLs, "/api/v1/attachments/"+id)
			}
		}
	}

	text, media, imageURLs := extractDisplayFromRawMessage(payloadCopy)
	if len(storedMediaIDs) > 0 {
		seenURL := make(map[string]struct{}, len(imageURLs)+len(extraImageURLs))
		for _, u := range imageURLs {
			seenURL[u] = struct{}{}
		}
		for _, u := range extraImageURLs {
			if _, dup := seenURL[u]; !dup {
				seenURL[u] = struct{}{}
				imageURLs = append(imageURLs, u)
			}
		}
	}
	// Never retain multi-MB base64 thumbnails inside QueuedMessageItem.Media / WS frames.
	if len(media) > 0 {
		filtered := media[:0]
		for _, b64 := range media {
			if len(b64) <= maxManagedQueueInlineMediaB64Bytes {
				filtered = append(filtered, b64)
			}
		}
		if len(filtered) > 0 {
			media = filtered
		} else {
			media = nil
		}
	}

	entry := managedQueueEntry{
		ID:                 generateManagedQueueID(),
		CascadeID:          cid,
		ClientMessageID:    cmid,
		Text:               text,
		Media:              media,
		ImageURLs:          imageURLs,
		MediaAttachmentIDs: storedMediaIDs,
		Timestamp:          nowMs,
		TargetModel:        strings.TrimSpace(targetModel),
		UILang:             i18n.NormalizeLang(uiLang),
		Payload:            payloadCopy,
	}

	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	// Deduplicate by clientMessageId if the client retried the same queued send.
	if cmid != "" {
		for _, existing := range managedQueues[cid] {
			if existing.ClientMessageID == cmid {
				queueCoordMu.Unlock()
				return managedEntryToQueuedItem(existing), true
			}
		}
	}
	curList := managedQueues[cid]
	if maxGuestItems > 0 {
		guestCount := 0
		for _, item := range curList {
			if !item.InFlight && strings.HasPrefix(item.ClientMessageID, guestQueueClientMsgPrefix) {
				guestCount++
			}
		}
		if guestCount >= maxGuestItems {
			queueCoordMu.Unlock()
			return QueuedMessageItem{}, false
		}
	}
	if len(curList) >= maxManagedQueueItemsPerCascade {
		// Evict oldest non-in-flight entries so a single cascade cannot grow unbounded in RAM/disk.
		trimmed := make([]managedQueueEntry, 0, len(curList))
		excess := len(curList) - maxManagedQueueItemsPerCascade + 1
		for _, item := range curList {
			if excess > 0 && !item.InFlight {
				excess--
				continue
			}
			trimmed = append(trimmed, item)
		}
		curList = trimmed
	}
	managedQueues[cid] = append(curList, entry)
	queueWrite := prepareManagedQueuesPersistLocked()
	queueCoordMu.Unlock()
	commitManagedQueuesPersist(queueWrite)

	if p != nil {
		p.ensureManagedQueueWatcherStarted()
		p.notifyStreamTouch(cid)
	}
	return managedEntryToQueuedItem(entry), true
}

func managedEntryToQueuedItem(e managedQueueEntry) QueuedMessageItem {
	return QueuedMessageItem{
		ID:              e.ID,
		Text:            e.Text,
		Media:           e.Media,
		ImageURLs:       e.ImageURLs,
		CreatedAt:       time.UnixMilli(e.Timestamp).UTC().Format(time.RFC3339),
		ClientMessageID: e.ClientMessageID,
	}
}

// GetManagedQueuedMessages returns all gateway-held queued items for cascadeID.
func (p *Proxy) GetManagedQueuedMessages(cascadeID string) []QueuedMessageItem {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return nil
	}
	ensureQueueCoordLoaded()
	queueCoordMu.RLock()
	out := collectManagedQueuedMessagesLocked(cid)
	queueCoordMu.RUnlock()
	return out
}

func collectManagedQueuedMessagesLocked(cid string) []QueuedMessageItem {
	entries := managedQueues[cid]
	if len(entries) == 0 {
		return nil
	}
	out := make([]QueuedMessageItem, 0, len(entries))
	for _, e := range entries {
		if e.InFlight {
			continue
		}
		out = append(out, managedEntryToQueuedItem(e))
	}
	return out
}

func recordDispatchedEntriesLocked(cascadeID string, entries []managedQueueEntry) {
	if cascadeID == "" || len(entries) == 0 {
		return
	}
	now := time.Now()
	pruneDispatchedLocked(cascadeID, now)
	cur := recentlyDispatchedMap[cascadeID]
	for _, e := range entries {
		body, _ := splitAttachmentBlockFromText(e.Text)
		cur = append(cur, dispatchedQueueMarker{
			ID:              e.ID,
			ClientMessageID: strings.TrimSpace(e.ClientMessageID),
			NormText:        normalizeTextForComparison(body),
			DispatchedAt:    now,
		})
	}
	recentlyDispatchedMap[cascadeID] = cur
}

func clearDispatchedEntriesLocked(cascadeID string, entries []managedQueueEntry) {
	if cascadeID == "" || len(entries) == 0 {
		return
	}
	cur := recentlyDispatchedMap[cascadeID]
	if len(cur) == 0 {
		return
	}
	dropIDs := make(map[string]bool, len(entries))
	dropCIDs := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.ID != "" {
			dropIDs[e.ID] = true
		}
		if cid := strings.TrimSpace(e.ClientMessageID); cid != "" {
			dropCIDs[cid] = true
		}
	}
	kept := cur[:0]
	for _, m := range cur {
		if (m.ID != "" && dropIDs[m.ID]) || (m.ClientMessageID != "" && dropCIDs[m.ClientMessageID]) {
			continue
		}
		kept = append(kept, m)
	}
	if len(kept) == 0 {
		delete(recentlyDispatchedMap, cascadeID)
	} else {
		recentlyDispatchedMap[cascadeID] = kept
	}
}

func pruneDispatchedLocked(cascadeID string, now time.Time) {
	cur := recentlyDispatchedMap[cascadeID]
	if len(cur) == 0 {
		return
	}
	kept := cur[:0]
	for _, m := range cur {
		if now.Sub(m.DispatchedAt) < dispatchedQueueMarkerTTL {
			kept = append(kept, m)
		}
	}
	if len(kept) == 0 {
		delete(recentlyDispatchedMap, cascadeID)
	} else {
		recentlyDispatchedMap[cascadeID] = kept
	}
}

func isRecentlyDispatchedLocked(cascadeID string, item QueuedMessageItem, now time.Time) bool {
	pruneDispatchedLocked(cascadeID, now)
	cur := recentlyDispatchedMap[cascadeID]
	if len(cur) == 0 {
		return false
	}
	itemCID := strings.TrimSpace(item.ClientMessageID)
	body, _ := splitAttachmentBlockFromText(item.Text)
	norm := normalizeTextForComparison(body)
	for _, m := range cur {
		if item.ID != "" && m.ID == item.ID {
			return true
		}
		if itemCID != "" && m.ClientMessageID != "" {
			if m.ClientMessageID == itemCID {
				return true
			}
			// Provably distinct client submissions: never hide a newly re-queued message
			// just because an earlier dispatched entry happened to share identical text.
			continue
		}
		if norm != "" && m.NormText != "" && norm == m.NormText {
			return true
		}
	}
	return false
}

// MergeWithManagedQueuedMessages appends gateway-held queue items onto upstream pending messages without duplicates,
// and strips items that were already popped & dispatched so the queue card vanishes immediately once sending starts.
func (p *Proxy) MergeWithManagedQueuedMessages(cascadeID string, upstream []QueuedMessageItem) []QueuedMessageItem {
	cid := strings.TrimSpace(cascadeID)
	ensureQueueCoordLoaded()

	var managed []QueuedMessageItem
	var filteredUpstream []QueuedMessageItem
	if len(upstream) == 0 {
		if cid != "" {
			queueCoordMu.RLock()
			managed = collectManagedQueuedMessagesLocked(cid)
			queueCoordMu.RUnlock()
		}
		if len(managed) == 0 {
			return []QueuedMessageItem{}
		}
		return managed
	}

	now := time.Now()
	queueCoordMu.Lock()
	if cid != "" {
		managed = collectManagedQueuedMessagesLocked(cid)
	}
	filteredUpstream = make([]QueuedMessageItem, 0, len(upstream))
	for _, u := range upstream {
		if cid != "" && isRecentlyDispatchedLocked(cid, u, now) {
			continue
		}
		filteredUpstream = append(filteredUpstream, u)
	}
	queueCoordMu.Unlock()

	if len(managed) == 0 {
		return filteredUpstream
	}
	out := make([]QueuedMessageItem, 0, len(filteredUpstream)+len(managed))
	seenID := make(map[string]bool, len(filteredUpstream))
	seenClient := make(map[string]bool, len(filteredUpstream))
	for _, u := range filteredUpstream {
		out = append(out, u)
		if u.ID != "" {
			seenID[u.ID] = true
		}
		if u.ClientMessageID != "" {
			seenClient[u.ClientMessageID] = true
		}
	}
	for _, m := range managed {
		if m.ID != "" && seenID[m.ID] {
			continue
		}
		if m.ClientMessageID != "" && seenClient[m.ClientMessageID] {
			continue
		}
		out = append(out, m)
	}
	return out
}

// RemoveManagedQueueItem removes a buffered queue item by ID or clientMessageId. Returns true if removed.
func (p *Proxy) RemoveManagedQueueItem(cascadeID, messageID, clientMsgID string) bool {
	cid := strings.TrimSpace(cascadeID)
	mid := strings.TrimSpace(messageID)
	cmid := strings.TrimSpace(clientMsgID)
	if cid == "" || (mid == "" && cmid == "") {
		return false
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	entries := managedQueues[cid]
	if len(entries) == 0 {
		queueCoordMu.Unlock()
		return false
	}
	kept := make([]managedQueueEntry, 0, len(entries))
	removed := false
	for _, e := range entries {
		if (mid != "" && e.ID == mid) || (cmid != "" && e.ClientMessageID == cmid) {
			removed = true
			continue
		}
		kept = append(kept, e)
	}
	var modeWrite, queueWrite pendingQueueFileWrite
	if removed {
		if len(kept) == 0 {
			delete(managedQueues, cid)
			if pausedByRevert[cid] {
				delete(pausedByRevert, cid)
				modeWrite = prepareQueueModesPersistLocked()
			}
		} else {
			managedQueues[cid] = kept
		}
		queueWrite = prepareManagedQueuesPersistLocked()
	}
	queueCoordMu.Unlock()
	commitQueueModesPersist(modeWrite)
	commitManagedQueuesPersist(queueWrite)

	if removed && p != nil {
		p.notifyStreamTouch(cid)
	}
	return removed
}

// splitAttachmentBlockFromText separates user prose from the gateway's trailing
// "📎 附件（已上传到本机，可直接读取）：\n- /path ..." block so merged messages consolidate
// all attachments cleanly at the end without breaking mid-message client parsing.
func splitAttachmentBlockFromText(raw string) (body string, attLines []string) {
	idx, end := findFirstAttachmentHeader(raw)
	if idx < 0 {
		return strings.TrimSpace(raw), nil
	}
	before := strings.TrimSpace(raw[:idx])
	after := raw[end:]
	var trailingProse []string
	inList := true
	for _, line := range strings.Split(after, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			if len(attLines) > 0 {
				inList = false
			}
			continue
		}
		if inList && strings.HasPrefix(trimmed, "- ") {
			attLines = append(attLines, trimmed)
		} else {
			inList = false
			trailingProse = append(trailingProse, line)
		}
	}
	if len(trailingProse) > 0 {
		tail := strings.TrimSpace(strings.Join(trailingProse, "\n"))
		if tail != "" {
			if before == "" {
				before = tail
			} else {
				before = before + "\n" + tail
			}
		}
	}
	return before, attLines
}

func stripInboxIDPrefix(baseName string) string {
	// Inbox files are stored as <16-hex>-<originalName>
	if len(baseName) > attachmentIDLen+1 && baseName[attachmentIDLen] == '-' {
		prefix := baseName[:attachmentIDLen]
		if attachmentIDPattern.MatchString(prefix) {
			return baseName[attachmentIDLen+1:]
		}
	}
	return baseName
}

func classifyMergedAssetCategory(mimeType, pathOrURI string) string {
	mt := strings.ToLower(strings.TrimSpace(mimeType))
	if strings.HasPrefix(mt, "image/") {
		return "image"
	}
	if strings.HasPrefix(mt, "video/") {
		return "video"
	}
	if strings.HasPrefix(mt, "audio/") {
		return "audio"
	}
	clean := strings.TrimSpace(pathOrURI)
	if idx := strings.IndexAny(clean, "?#"); idx >= 0 {
		clean = clean[:idx]
	}
	if isQueuedImageMedia("", clean) {
		return "image"
	}
	switch attachmentKind(filepath.Base(clean)) {
	case "video":
		return "video"
	case "audio":
		return "audio"
	default:
		return "file"
	}
}

func parseAttachmentLineMeta(line string) (category, displayName, canonicalBase string) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))
	pathPart := s
	if idx := strings.LastIndex(s, " ("); idx > 0 && strings.HasSuffix(s, ")") {
		pathPart = strings.TrimSpace(s[:idx])
	}
	base := filepath.Base(pathPart)
	displayName = stripInboxIDPrefix(base)
	canonicalBase = strings.ToLower(base)
	category = classifyMergedAssetCategory("", pathPart)
	return category, displayName, canonicalBase
}

type mergedAttachmentTagSpec struct {
	img    string
	vid    string
	aud    string
	doc    string
	sep    string
	numSep string
}

func mergedAttachmentTagsForLang(lang string) mergedAttachmentTagSpec {
	switch i18n.NormalizeLang(lang) {
	case i18n.LangZhHant:
		return mergedAttachmentTagSpec{img: "圖片", vid: "影片", aud: "音訊", doc: "文件", sep: "、"}
	case i18n.LangEn:
		return mergedAttachmentTagSpec{img: "Image", vid: "Video", aud: "Audio", doc: "Document", sep: ", "}
	case i18n.LangJa:
		return mergedAttachmentTagSpec{img: "画像", vid: "動画", aud: "音声", doc: "ドキュメント", sep: "、"}
	case i18n.LangTr:
		return mergedAttachmentTagSpec{img: "Görsel", vid: "Video", aud: "Ses", doc: "Belge", sep: ", "}
	case i18n.LangVi:
		return mergedAttachmentTagSpec{img: "Ảnh", vid: "Video", aud: "Âm thanh", doc: "Tài liệu", sep: ", "}
	case i18n.LangKo:
		return mergedAttachmentTagSpec{img: "이미지", vid: "동영상", aud: "오디오", doc: "문서", sep: ", "}
	case i18n.LangPtBR:
		return mergedAttachmentTagSpec{img: "Imagem", vid: "Vídeo", aud: "Áudio", doc: "Documento", sep: ", "}
	case i18n.LangRu:
		return mergedAttachmentTagSpec{img: "Изображение", vid: "Видео", aud: "Аудио", doc: "Документ", sep: ", ", numSep: " "}
	case i18n.LangEs:
		return mergedAttachmentTagSpec{img: "Imagen", vid: "Video", aud: "Audio", doc: "Documento", sep: ", ", numSep: " "}
	case i18n.LangDe:
		return mergedAttachmentTagSpec{img: "Bild", vid: "Video", aud: "Audio", doc: "Dokument", sep: ", ", numSep: " "}
	case i18n.LangFr:
		return mergedAttachmentTagSpec{img: "Image", vid: "Vidéo", aud: "Audio", doc: "Document", sep: ", ", numSep: " "}
	case i18n.LangId:
		return mergedAttachmentTagSpec{img: "Gambar", vid: "Video", aud: "Audio", doc: "Dokumen", sep: ", ", numSep: " "}
	case i18n.LangTh:
		return mergedAttachmentTagSpec{img: "รูปภาพ", vid: "วิดีโอ", aud: "เสียง", doc: "เอกสาร", sep: ", ", numSep: " "}
	case i18n.LangIt:
		return mergedAttachmentTagSpec{img: "Immagine", vid: "Video", aud: "Audio", doc: "Documento", sep: ", ", numSep: " "}
	case i18n.LangPl:
		return mergedAttachmentTagSpec{img: "Obraz", vid: "Wideo", aud: "Audio", doc: "Dokument", sep: ", ", numSep: " "}
	case i18n.LangAr:
		return mergedAttachmentTagSpec{img: "صورة", vid: "فيديو", aud: "صوت", doc: "مستند", sep: "، ", numSep: " "}
	case i18n.LangUk:
		return mergedAttachmentTagSpec{img: "Зображення", vid: "Відео", aud: "Аудіо", doc: "Документ", sep: ", ", numSep: " "}
	case i18n.LangHe:
		return mergedAttachmentTagSpec{img: "תמונה", vid: "וידאו", aud: "אודיו", doc: "מסמך", sep: ", ", numSep: " "}
	case i18n.LangMs:
		return mergedAttachmentTagSpec{img: "Imej", vid: "Video", aud: "Audio", doc: "Dokumen", sep: ", ", numSep: " "}
	default:
		return mergedAttachmentTagSpec{img: "图片", vid: "视频", aud: "音频", doc: "文档", sep: "、"}
	}
}

func formatCompactNumberedSeries(noun, sep, numSep string, nums []int) string {
	if len(nums) == 0 {
		return ""
	}
	if len(nums) == 1 {
		return fmt.Sprintf("%s%s%d", noun, numSep, nums[0])
	}
	if len(nums) == 2 {
		return fmt.Sprintf("%s%s%d%s%s%s%d", noun, numSep, nums[0], sep, noun, numSep, nums[1])
	}
	contiguous := true
	for i := 1; i < len(nums); i++ {
		if nums[i] != nums[i-1]+1 {
			contiguous = false
			break
		}
	}
	if contiguous {
		return fmt.Sprintf("%s%s%d-%d", noun, numSep, nums[0], nums[len(nums)-1])
	}
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = fmt.Sprintf("%s%s%d", noun, numSep, n)
	}
	return strings.Join(parts, sep)
}

func stripAttachmentBlockFromItems(items []interface{}) ([]interface{}, []string) {
	if len(items) == 0 {
		return nil, nil
	}
	out := make([]interface{}, 0, len(items))
	var extractedLines []string
	for _, rawIt := range items {
		m, ok := rawIt.(map[string]interface{})
		if !ok {
			out = append(out, rawIt)
			continue
		}
		if t, hasText := m["text"].(string); hasText {
			if hasAttachmentHeader(t) {
				body, lines := splitAttachmentBlockFromText(t)
				extractedLines = append(extractedLines, lines...)
				if strings.TrimSpace(body) != "" {
					cp := make(map[string]interface{}, len(m))
					for k, v := range m {
						cp[k] = v
					}
					cp["text"] = body
					out = append(out, cp)
				}
				continue
			}
			if len(m) == 1 && strings.TrimSpace(t) == "" {
				continue
			}
		}
		out = append(out, m)
	}
	return out, extractedLines
}

func buildMergedDispatchPayload(entries []managedQueueEntry) (map[string]interface{}, string) {
	if len(entries) == 0 {
		return nil, ""
	}
	if len(entries) == 1 {
		p := cloneRawPayloadMap(entries[0].Payload)
		delete(p, "deliveryStrategy")
		delete(p, "draftScopeKey")
		delete(p, "useCloudDraft")
		delete(p, "draftRev")
		return p, entries[0].TargetModel
	}

	// Base starts from the latest entry (carrying the newest cascadeConfig/model/agentSpec).
	latest := entries[len(entries)-1]
	merged := cloneRawPayloadMap(latest.Payload)
	delete(merged, "deliveryStrategy")
	delete(merged, "draftScopeKey")
	delete(merged, "useCloudDraft")
	delete(merged, "draftRev")
	delete(merged, "tags")
	delete(merged, "clientMessageId")

	var combinedItems []interface{}
	var combinedTexts []string
	var combinedMedia []interface{}
	var consolidatedAttLines []string
	seenAttLine := make(map[string]bool)

	// Merge contextItems across all queued entries (deduplicated) so @file mentions in earlier items survive.
	var mergedContextItems []interface{}
	seenCtxKey := make(map[string]bool)
	for _, e := range entries {
		if ctxList, ok := e.Payload["contextItems"].([]interface{}); ok {
			for _, ci := range ctxList {
				b, err := json.Marshal(ci)
				if err != nil {
					continue
				}
				key := string(b)
				if !seenCtxKey[key] {
					seenCtxKey[key] = true
					mergedContextItems = append(mergedContextItems, ci)
				}
			}
		}
	}

	resolvedLang := ""
	for i := len(entries) - 1; i >= 0; i-- {
		if l := i18n.NormalizeLang(entries[i].UILang); l != "" {
			resolvedLang = l
			break
		}
	}
	tagSpec := mergedAttachmentTagsForLang(resolvedLang)

	nextImgIdx := 1
	nextVidIdx := 1
	nextAudIdx := 1
	nextDocIdx := 1

	for idx, e := range entries {
		if idx > 0 && len(combinedItems) > 0 {
			combinedItems = append(combinedItems, map[string]interface{}{"text": "\n\n"})
		}

		bodyText, textAttLines := splitAttachmentBlockFromText(e.Text)
		rawItems, _ := e.Payload["items"].([]interface{})
		cleanItems, itemAttLines := stripAttachmentBlockFromItems(rawItems)

		// Collect unique attachment lines belonging to this entry
		entryAttLines := make([]string, 0, len(textAttLines)+len(itemAttLines))
		entrySeenLine := make(map[string]bool)
		for _, l := range append(itemAttLines, textAttLines...) {
			if !entrySeenLine[l] {
				entrySeenLine[l] = true
				entryAttLines = append(entryAttLines, l)
			}
			if !seenAttLine[l] {
				seenAttLine[l] = true
				consolidatedAttLines = append(consolidatedAttLines, l)
			}
		}

		// Classify assets for this entry: images, videos, audio, and documents/files.
		var imgNums []int
		var namedTags []string
		entryCountedBases := make(map[string]bool)

		// 1. Account for uploaded file attachments (videos, audio, docs, code, etc.)
		for _, line := range entryAttLines {
			cat, dispName, canonBase := parseAttachmentLineMeta(line)
			if canonBase != "" {
				entryCountedBases[canonBase] = true
			}
			switch cat {
			case "image":
				imgNums = append(imgNums, nextImgIdx)
				nextImgIdx++
			case "video":
				if dispName != "" {
					namedTags = append(namedTags, fmt.Sprintf("%s%s%d: %s", tagSpec.vid, tagSpec.numSep, nextVidIdx, dispName))
				} else {
					namedTags = append(namedTags, fmt.Sprintf("%s%s%d", tagSpec.vid, tagSpec.numSep, nextVidIdx))
				}
				nextVidIdx++
			case "audio":
				if dispName != "" {
					namedTags = append(namedTags, fmt.Sprintf("%s%s%d: %s", tagSpec.aud, tagSpec.numSep, nextAudIdx, dispName))
				} else {
					namedTags = append(namedTags, fmt.Sprintf("%s%s%d", tagSpec.aud, tagSpec.numSep, nextAudIdx))
				}
				nextAudIdx++
			default:
				if dispName != "" {
					namedTags = append(namedTags, fmt.Sprintf("%s%s%d: %s", tagSpec.doc, tagSpec.numSep, nextDocIdx, dispName))
				} else {
					namedTags = append(namedTags, fmt.Sprintf("%s%s%d", tagSpec.doc, tagSpec.numSep, nextDocIdx))
				}
				nextDocIdx++
			}
		}

		// 2. Account for Payload["media"] entries (deduplicating staged native media already counted via attLines)
		if mList, ok := e.Payload["media"].([]interface{}); ok && len(mList) > 0 {
			for _, rawMedia := range mList {
				combinedMedia = append(combinedMedia, rawMedia)
				m, ok := rawMedia.(map[string]interface{})
				if !ok {
					continue
				}
				mt, _ := m["mimeType"].(string)
				u, _ := m["uri"].(string)
				cleanURI := strings.TrimPrefix(strings.TrimSpace(u), "file://")
				base := strings.ToLower(filepath.Base(cleanURI))
				if base != "" && base != "." && entryCountedBases[base] {
					continue
				}
				cat := classifyMergedAssetCategory(mt, cleanURI)
				dispName := stripInboxIDPrefix(filepath.Base(cleanURI))
				if dispName == "." || dispName == "/" {
					dispName = ""
				}
				switch cat {
				case "image":
					imgNums = append(imgNums, nextImgIdx)
					nextImgIdx++
				case "video":
					if dispName != "" {
						namedTags = append(namedTags, fmt.Sprintf("%s%s%d: %s", tagSpec.vid, tagSpec.numSep, nextVidIdx, dispName))
					} else {
						namedTags = append(namedTags, fmt.Sprintf("%s%s%d", tagSpec.vid, tagSpec.numSep, nextVidIdx))
					}
					nextVidIdx++
				case "audio":
					if dispName != "" {
						namedTags = append(namedTags, fmt.Sprintf("%s%s%d: %s", tagSpec.aud, tagSpec.numSep, nextAudIdx, dispName))
					} else {
						namedTags = append(namedTags, fmt.Sprintf("%s%s%d", tagSpec.aud, tagSpec.numSep, nextAudIdx))
					}
					nextAudIdx++
				default:
					if dispName != "" {
						namedTags = append(namedTags, fmt.Sprintf("%s%s%d: %s", tagSpec.doc, tagSpec.numSep, nextDocIdx, dispName))
					} else {
						namedTags = append(namedTags, fmt.Sprintf("%s%s%d", tagSpec.doc, tagSpec.numSep, nextDocIdx))
					}
					nextDocIdx++
				}
			}
		}

		var badgeParts []string
		if imgPart := formatCompactNumberedSeries(tagSpec.img, tagSpec.sep, tagSpec.numSep, imgNums); imgPart != "" {
			badgeParts = append(badgeParts, imgPart)
		}
		badgeParts = append(badgeParts, namedTags...)
		assetPrefix := ""
		if len(badgeParts) > 0 {
			assetPrefix = "(" + strings.Join(badgeParts, tagSpec.sep) + ")"
		}

		prefix := fmt.Sprintf("[%d] ", idx+1)
		if assetPrefix != "" {
			if bodyText != "" || len(cleanItems) > 0 {
				prefix = fmt.Sprintf("[%d] %s ", idx+1, assetPrefix)
			} else {
				prefix = fmt.Sprintf("[%d] %s", idx+1, assetPrefix)
			}
		}
		combinedItems = append(combinedItems, map[string]interface{}{"text": prefix})

		if len(cleanItems) > 0 {
			combinedItems = append(combinedItems, cleanItems...)
		} else if bodyText != "" {
			combinedItems = append(combinedItems, map[string]interface{}{"text": bodyText})
		}

		displayLine := strings.TrimSpace(prefix + bodyText)
		if displayLine != "" {
			combinedTexts = append(combinedTexts, displayLine)
		}
	}

	// Emit ONE consolidated attachment block at the very end so client AttachmentRules.parseBlock
	// renders every video/document cleanly while inline [k] (视频1: ...) tags map each file to its prompt.
	if len(consolidatedAttLines) > 0 {
		block := attachmentHeaderForLang(resolvedLang) + "\n" + strings.Join(consolidatedAttLines, "\n")
		combinedItems = append(combinedItems, map[string]interface{}{"text": "\n\n" + block})
		combinedTexts = append(combinedTexts, block)
	}

	if len(combinedItems) > 0 {
		merged["items"] = combinedItems
	}
	if len(combinedTexts) > 0 {
		merged["text"] = strings.Join(combinedTexts, "\n\n")
	}
	if len(combinedMedia) > 0 {
		merged["media"] = combinedMedia
	}
	if len(mergedContextItems) > 0 {
		merged["contextItems"] = mergedContextItems
	}
	return merged, latest.TargetModel
}

// HandleQueueModeDispatch serves POST /gateway/queue-mode/dispatch for instant non-blocking
// manual dispatch of either all managed queued messages merged ("scope":"all") or a single
// queued item ("scope":"item").
func (p *Proxy) HandleQueueModeDispatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}
	var req struct {
		CascadeID       string `json:"cascadeId"`
		Scope           string `json:"scope"` // "all" (default) or "item"
		ItemID          string `json:"itemId,omitempty"`
		ClientMessageID string `json:"clientMessageId,omitempty"`
		DispatchClient  string `json:"dispatchClientMessageId,omitempty"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid json body", http.StatusBadRequest)
		return
	}
	cid := strings.TrimSpace(req.CascadeID)
	if cid == "" {
		writeJSONError(w, "cascadeId is required", http.StatusBadRequest)
		return
	}
	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	if scope == "" {
		scope = "all"
	}

	var popped []managedQueueEntry
	var queueWrite pendingQueueFileWrite
	alreadyDispatching := false
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	if dispatchingCascades[cid] {
		alreadyDispatching = true
	} else {
		entries := managedQueues[cid]
		if scope == "item" {
			targetID := strings.TrimSpace(req.ItemID)
			targetCID := strings.TrimSpace(req.ClientMessageID)
			for i := range entries {
				if entries[i].InFlight {
					continue
				}
				matched := (targetID != "" && entries[i].ID == targetID) || (targetCID != "" && entries[i].ClientMessageID == targetCID)
				if matched && len(popped) == 0 {
					entries[i].InFlight = true
					popped = append(popped, entries[i])
					break
				}
			}
		} else {
			for i := range entries {
				if entries[i].InFlight {
					continue
				}
				entries[i].InFlight = true
				popped = append(popped, entries[i])
			}
		}
		if len(popped) > 0 {
			managedQueues[cid] = entries
			dispatchingCascades[cid] = true
			recordDispatchedEntriesLocked(cid, popped)
			queueWrite = prepareManagedQueuesPersistLocked()
		}
	}
	queueCoordMu.Unlock()
	commitManagedQueuesPersist(queueWrite)

	if alreadyDispatching {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":    false,
			"found": true,
			"error": "managed queue dispatch already in progress",
		})
		return
	}

	if len(popped) == 0 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":    false,
			"found": false,
			"error": "no matching managed queue items",
		})
		return
	}

	dispatchHandedOff := false
	defer func() {
		if !dispatchHandedOff {
			queueCoordMu.Lock()
			delete(dispatchingCascades, cid)
			if cur := managedQueues[cid]; len(cur) > 0 {
				popIDs := make(map[string]bool, len(popped))
				for _, e := range popped {
					popIDs[e.ID] = true
				}
				for i := range cur {
					if popIDs[cur[i].ID] {
						cur[i].InFlight = false
					}
				}
				managedQueues[cid] = cur
			}
			clearDispatchedEntriesLocked(cid, popped)
			qw := prepareManagedQueuesPersistLocked()
			queueCoordMu.Unlock()
			commitManagedQueuesPersist(qw)
		}
	}()

	payloadMap, targetModel := buildMergedDispatchPayload(popped)
	dispatchCID := strings.TrimSpace(req.DispatchClient)
	if dispatchCID == "" {
		dispatchCID = generateManagedQueueID()
	}
	applyClientMessageID(payloadMap, dispatchCID)
	mergedText, _ := payloadMap["text"].(string)

	// Notify UI streams immediately so the queue empties on frame 1 without waiting 50-70s for upstream.
	ClearPendingMessagesCache(cid)
	p.notifyStreamTouch(cid)

	dispatchHandedOff = true
	safeGo("queue.dispatchManual", func() {
		defer func() {
			queueCoordMu.Lock()
			delete(dispatchingCascades, cid)
			queueCoordMu.Unlock()
		}()
		p.dispatchEntriesToUpstream(cid, popped, payloadMap, targetModel, scope)
	})

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":              true,
		"found":           true,
		"cascadeId":       cid,
		"scope":           scope,
		"dispatchedCount": len(popped),
		"mergedText":      mergedText,
		"clientMessageId": dispatchCID,
	})
}

func hasActiveBlockingWorkForQueue(details *TrajectoryDetails) bool {
	if details == nil {
		return true
	}
	if strings.EqualFold(details.Status, "CASCADE_RUN_STATUS_RUNNING") || strings.EqualFold(details.Status, "RUNNING") {
		return true
	}
	if details.HasRunningSubagents {
		return true
	}
	for _, sa := range details.Subagents {
		if strings.EqualFold(sa.Status, "running") {
			return true
		}
	}
	for _, rt := range details.RunningTasks {
		if !rt.IsDaemon {
			return true
		}
	}
	if details.PendingInteraction != nil && !details.InteractionDismissed {
		return true
	}
	if details.HasError && !details.ErrorDismissed {
		return true
	}
	return false
}

// TryDispatchManagedQueueAsync inspects live cascade status and, when idle and unblocked,
// dispatches either all buffered entries merged (default) or the first entry (sequential mode).
func (p *Proxy) TryDispatchManagedQueueAsync(cascadeID string, knownDetails *TrajectoryDetails) {
	cid := strings.TrimSpace(cascadeID)
	if p == nil || cid == "" {
		return
	}
	if knownDetails != nil && hasActiveBlockingWorkForQueue(knownDetails) {
		return
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	if len(managedQueues[cid]) == 0 || dispatchingCascades[cid] || pausedByRevert[cid] {
		queueCoordMu.Unlock()
		return
	}
	if nextAt, ok := dispatchBackoff[cid]; ok && time.Now().Before(nextAt) {
		queueCoordMu.Unlock()
		return
	}
	dispatchingCascades[cid] = true
	queueCoordMu.Unlock()

	verifyStatus := knownDetails == nil
	safeGo("queue.dispatchAuto", func() {
		p.runManagedQueueDispatch(cid, verifyStatus)
	})
}

func (p *Proxy) runManagedQueueDispatch(cascadeID string, verifyStatus bool) {
	defer func() {
		queueCoordMu.Lock()
		delete(dispatchingCascades, cascadeID)
		queueCoordMu.Unlock()
	}()

	port, token, _ := p.ensureActiveUpstream(context.Background())
	if port <= 0 || token == "" {
		return
	}

	if verifyStatus {
		rawResp, err := p.fetchUpstreamTrajectory(cascadeID, port, token)
		if err != nil || rawResp == nil {
			return
		}
		details := p.ParseTrajectoryDetailsCached(rawResp)
		if hasActiveBlockingWorkForQueue(&details) {
			return
		}
	}

	// Mark entries inFlight under lock while keeping them persisted on disk until upstream 2xx
	// so a crash or restart mid-RPC never loses queued user messages.
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	if pausedByRevert[cascadeID] {
		queueCoordMu.Unlock()
		return
	}
	entries := managedQueues[cascadeID]
	if len(entries) == 0 {
		queueCoordMu.Unlock()
		return
	}
	mode := QueueModeMerge
	if m, ok := queueModesByCascade[cascadeID]; ok && m != "" {
		mode = m
	}
	var toSend []managedQueueEntry
	if mode == QueueModeSequential {
		for i := range entries {
			if !entries[i].InFlight {
				entries[i].InFlight = true
				toSend = []managedQueueEntry{entries[i]}
				break
			}
		}
	} else {
		for i := range entries {
			if !entries[i].InFlight {
				entries[i].InFlight = true
				toSend = append(toSend, entries[i])
			}
		}
	}
	if len(toSend) == 0 {
		queueCoordMu.Unlock()
		return
	}
	managedQueues[cascadeID] = entries
	recordDispatchedEntriesLocked(cascadeID, toSend)
	queueWrite := prepareManagedQueuesPersistLocked()
	queueCoordMu.Unlock()
	commitManagedQueuesPersist(queueWrite)

	// Immediately clear cached pending messages and wake streams BEFORE the slow upstream RPC
	// so the queue card disappears on frame 1 instead of lingering below while the message appears above.
	ClearPendingMessagesCache(cascadeID)
	p.notifyStreamTouch(cascadeID)

	payloadMap, targetModel := buildMergedDispatchPayload(toSend)
	p.dispatchEntriesToUpstream(cascadeID, toSend, payloadMap, targetModel, mode)
}

func isPermanentQueueHTTPStatus(code int) bool {
	switch code {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden,
		http.StatusNotFound, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return true
	default:
		return false
	}
}

func (p *Proxy) dispatchEntriesToUpstream(cascadeID string, toSend []managedQueueEntry, payloadMap map[string]interface{}, targetModel string, mode string) {
	if p == nil || len(toSend) == 0 {
		return
	}
	if payloadMap == nil {
		p.completeInFlightEntries(cascadeID, toSend)
		return
	}
	port, token, _ := p.ensureActiveUpstream(context.Background())
	if port <= 0 || token == "" {
		p.retryOrDropInFlightEntries(cascadeID, toSend, "upstream unavailable")
		return
	}

	// Re-hydrate lightweight Inbox mediaAttachmentIds and re-stage any expired .tmp/media-* URIs right before dispatch.
	var pendingMediaIDs []interface{}
	for _, e := range toSend {
		for _, id := range e.MediaAttachmentIDs {
			pendingMediaIDs = append(pendingMediaIDs, id)
		}
	}
	if len(pendingMediaIDs) > 0 {
		payloadMap["mediaAttachmentIds"] = pendingMediaIDs
	}
	dispatchLang := ""
	for i := len(toSend) - 1; i >= 0; i-- {
		if l := i18n.NormalizeLang(toSend[i].UILang); l != "" {
			dispatchLang = l
			break
		}
	}
	_, hydratedMediaIDs, attErr := applyAttachmentsToMessageDetailedForLang(payloadMap, false, dispatchLang)
	if attErr != nil {
		cleanupStagedMediaPaths(payloadMap)
		slog.Warn("[ManagedQueue] attachment re-hydration failed; dropping permanent failure", "cascadeId", shortCascadeID(cascadeID), "err", attErr)
		p.completeInFlightEntries(cascadeID, toSend)
		return
	}
	dispatchedOK := false
	var manualCompactToken uint64
	defer func() {
		if !dispatchedOK {
			if manualCompactToken != 0 {
				p.AbortManualCompactInFlight(cascadeID, manualCompactToken)
			}
			cleanupStagedMediaPaths(payloadMap)
		}
	}()

	// Re-validate cascadeConfig model against liveModels right before dispatch so items queued
	// across an account switch or language_server restart never forward an unavailable enum.
	p.ensureLiveModels(context.Background())
	if cfgObj, exists := payloadMap["cascadeConfig"]; exists && cfgObj != nil {
		if patchedCfg, recModel, changed := sanitizeCascadeConfigModelForSendMode(cfgObj, cascadeID, "ManagedQueueDispatch", p.IsCLIUpstream()); changed {
			payloadMap["cascadeConfig"] = patchedCfg
			applyOrchestratorAgentSpec(payloadMap, patchedCfg)
			if recModel != "" {
				targetModel = recModel
				if cfgBytes, mErr := json.Marshal(patchedCfg); mErr == nil {
					SetCascadeModel(cascadeID, recModel, cfgBytes)
				}
			}
		}
	}

	bodyBytes, err := json.Marshal(payloadMap)
	if err != nil {
		p.completeInFlightEntries(cascadeID, toSend)
		return
	}

	if isPureCompactRawPayload(payloadMap) {
		manualCompactToken = p.MarkManualCompactInFlight(cascadeID, p.cachedCascadeStepCount(cascadeID), time.Now())
	}

	// Match sendUserCascadeUpstreamTimeout (180s) and use streamClient (no 60s client cap)
	// so large video/media sends or yielding turns do not time out prematurely and double-deliver.
	ctx, cancel := context.WithTimeout(context.Background(), sendUserCascadeUpstreamTimeout)
	defer cancel()
	sendURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sendURL, bytes.NewReader(bodyBytes))
	if err != nil {
		p.retryOrDropInFlightEntries(cascadeID, toSend, err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("x-codeium-csrf-token", token)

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
	resp, err := client.Do(req)
	if err != nil {
		slog.Warn("[ManagedQueue] upstream dispatch failed; scheduling backoff retry", "cascadeId", shortCascadeID(cascadeID), "count", len(toSend), "err", err)
		p.retryOrDropInFlightEntries(cascadeID, toSend, err.Error())
		return
	}
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if isPermanentQueueHTTPStatus(resp.StatusCode) {
			slog.Warn("[ManagedQueue] upstream permanently rejected dispatch; dropping entries", "cascadeId", shortCascadeID(cascadeID), "status", resp.StatusCode, "body", strings.TrimSpace(string(respBody)))
			p.completeInFlightEntries(cascadeID, toSend)
			return
		}
		slog.Warn("[ManagedQueue] upstream temporary error; scheduling backoff retry", "cascadeId", shortCascadeID(cascadeID), "status", resp.StatusCode, "body", strings.TrimSpace(string(respBody)))
		p.retryOrDropInFlightEntries(cascadeID, toSend, fmt.Sprintf("HTTP %d", resp.StatusCode))
		return
	}

	dispatchedOK = true
	if len(hydratedMediaIDs) > 0 {
		if inbox, err := AttachmentInboxDir(); err == nil && inbox != "" {
			MarkAttachmentsSentInInbox(inbox, hydratedMediaIDs)
		}
	}
	p.completeInFlightEntries(cascadeID, toSend)
	slog.Info("[ManagedQueue] dispatched queued messages", "cascadeId", shortCascadeID(cascadeID), "mode", mode, "count", len(toSend))
	ClearAttentionDismissed(cascadeID, "all")
	ClearTrajectoryCache(cascadeID)
	ClearPendingMessagesCache(cascadeID)
	MarkCascadeMutated(cascadeID, 4*time.Second)
	p.notifyStreamTouch(cascadeID)
}

func (p *Proxy) completeInFlightEntries(cascadeID string, sent []managedQueueEntry) {
	if len(sent) == 0 {
		return
	}
	dropIDs := make(map[string]bool, len(sent))
	for _, e := range sent {
		dropIDs[e.ID] = true
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	cur := managedQueues[cascadeID]
	kept := make([]managedQueueEntry, 0, len(cur))
	for _, e := range cur {
		if !dropIDs[e.ID] {
			kept = append(kept, e)
		}
	}
	if len(kept) == 0 {
		delete(managedQueues, cascadeID)
	} else {
		managedQueues[cascadeID] = kept
	}
	queueWrite := prepareManagedQueuesPersistLocked()
	queueCoordMu.Unlock()
	commitManagedQueuesPersist(queueWrite)
	if p != nil {
		p.notifyStreamTouch(cascadeID)
	}
}

func (p *Proxy) retryOrDropInFlightEntries(cascadeID string, entries []managedQueueEntry, reason string) {
	if len(entries) == 0 {
		return
	}
	targetIDs := make(map[string]bool, len(entries))
	for _, e := range entries {
		targetIDs[e.ID] = true
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	clearDispatchedEntriesLocked(cascadeID, entries)
	cur := managedQueues[cascadeID]
	kept := make([]managedQueueEntry, 0, len(cur))
	maxAttempts := 1
	dropped := 0
	for _, e := range cur {
		if targetIDs[e.ID] {
			e.InFlight = false
			e.Attempts++
			if e.Attempts >= maxManagedQueueRetries {
				dropped++
				continue
			}
			if e.Attempts > maxAttempts {
				maxAttempts = e.Attempts
			}
		}
		kept = append(kept, e)
	}
	if dropped > 0 {
		slog.Warn("[ManagedQueue] dropped entries after max retries", "cascadeId", shortCascadeID(cascadeID), "dropped", dropped, "reason", reason)
	}
	if len(kept) == 0 {
		delete(managedQueues, cascadeID)
	} else {
		managedQueues[cascadeID] = kept
		backoff := time.Duration(4<<(maxAttempts-1)) * time.Second
		if backoff > 60*time.Second {
			backoff = 60 * time.Second
		}
		dispatchBackoff[cascadeID] = time.Now().Add(backoff)
	}
	queueWrite := prepareManagedQueuesPersistLocked()
	queueCoordMu.Unlock()
	commitManagedQueuesPersist(queueWrite)
	if p != nil {
		p.notifyStreamTouch(cascadeID)
	}
}

func (p *Proxy) resumePersistedManagedQueues() {
	if p == nil {
		return
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	hasPending := false
	for _, items := range managedQueues {
		if len(items) > 0 {
			hasPending = true
			break
		}
	}
	queueCoordMu.Unlock()
	if hasPending {
		p.ensureManagedQueueWatcherStarted()
	}
}

func (p *Proxy) stopManagedQueueWatcher() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.queueStopped = true
	stopCh := p.queueStopCh
	doneCh := p.queueWatcherDone
	p.mu.Unlock()
	if stopCh != nil {
		p.queueStopOnce.Do(func() {
			close(stopCh)
		})
	}
	if doneCh != nil {
		<-doneCh
	}
}

func (p *Proxy) ensureManagedQueueWatcherStarted() {
	if p == nil {
		return
	}
	p.queueWatcherOnce.Do(func() {
		p.mu.Lock()
		if p.queueStopped {
			p.mu.Unlock()
			return
		}
		if p.queueStopCh == nil {
			p.queueStopCh = make(chan struct{})
		}
		stopCh := p.queueStopCh
		doneCh := make(chan struct{})
		p.queueWatcherDone = doneCh
		p.mu.Unlock()

		safeGo("queue.managedWatcher", func() {
			defer close(doneCh)
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-stopCh:
					return
				case <-ticker.C:
				}
				queueCoordMu.Lock()
				ensureQueueCoordLoadedLocked()
				var cids []string
				for cid, items := range managedQueues {
					hasReady := false
					for _, it := range items {
						if !it.InFlight {
							hasReady = true
							break
						}
					}
					if hasReady && !dispatchingCascades[cid] {
						if nextAt, ok := dispatchBackoff[cid]; !ok || !time.Now().Before(nextAt) {
							cids = append(cids, cid)
						}
					}
				}
				queueCoordMu.Unlock()
				for _, cid := range cids {
					p.TryDispatchManagedQueueAsync(cid, nil)
				}
			}
		})
	})
}
