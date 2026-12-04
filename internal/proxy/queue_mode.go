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
)

const (
	QueueModeMerge      = "merge"
	QueueModeSequential = "sequential"
)

type managedQueueEntry struct {
	ID              string                 `json:"id"`
	CascadeID       string                 `json:"cascadeId"`
	ClientMessageID string                 `json:"clientMessageId,omitempty"`
	Text            string                 `json:"text"`
	Media           []string               `json:"media,omitempty"`
	ImageURLs       []string               `json:"imageUrls,omitempty"`
	Timestamp       int64                  `json:"timestamp"`
	TargetModel     string                 `json:"targetModel,omitempty"`
	Payload         map[string]interface{} `json:"payload"`
}

type queueModeDiskSnapshot struct {
	Modes map[string]string `json:"modes"`
}

type managedQueueDiskSnapshot struct {
	Queues map[string][]managedQueueEntry `json:"queues"`
}

var (
	queueCoordMu        sync.Mutex
	queueCoordLoaded    bool
	queueCoordDir       string
	queueModesByCascade = make(map[string]string)
	managedQueues       = make(map[string][]managedQueueEntry)
	dispatchingCascades = make(map[string]bool)
	dispatchBackoff     = make(map[string]time.Time)
	queueWatcherOnce    sync.Once
)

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

func ensureQueueCoordLoadedLocked() {
	dir := config.GetDataDir()
	if queueCoordLoaded && queueCoordDir == dir {
		return
	}
	queueCoordDir = dir
	queueCoordLoaded = true
	queueModesByCascade = make(map[string]string)
	managedQueues = make(map[string][]managedQueueEntry)

	if raw, err := os.ReadFile(queueModeFilePath()); err == nil && len(raw) > 0 {
		var snap queueModeDiskSnapshot
		if json.Unmarshal(raw, &snap) == nil && snap.Modes != nil {
			for cid, mode := range snap.Modes {
				if norm, ok := normalizeQueueMode(mode); ok && strings.TrimSpace(cid) != "" {
					queueModesByCascade[strings.TrimSpace(cid)] = norm
				}
			}
		}
	}
	if raw, err := os.ReadFile(managedQueueFilePath()); err == nil && len(raw) > 0 {
		var snap managedQueueDiskSnapshot
		if json.Unmarshal(raw, &snap) == nil && snap.Queues != nil {
			for cid, items := range snap.Queues {
				cid = strings.TrimSpace(cid)
				if cid != "" && len(items) > 0 {
					managedQueues[cid] = items
				}
			}
		}
	}
}

func persistQueueModesLocked() {
	path := queueModeFilePath()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	snap := queueModeDiskSnapshot{Modes: queueModesByCascade}
	raw, err := json.Marshal(snap)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		_ = os.Rename(tmp, path)
	}
}

func persistManagedQueuesLocked() {
	path := managedQueueFilePath()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	snap := managedQueueDiskSnapshot{Queues: managedQueues}
	raw, err := json.Marshal(snap)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		_ = os.Rename(tmp, path)
	}
}

// GetQueueMode returns the active queue dispatch mode ("merge" by default, or "sequential") for a cascade.
func (p *Proxy) GetQueueMode(cascadeID string) string {
	cid := strings.TrimSpace(cascadeID)
	queueCoordMu.Lock()
	defer queueCoordMu.Unlock()
	ensureQueueCoordLoadedLocked()
	if cid != "" {
		if m, ok := queueModesByCascade[cid]; ok && m != "" {
			return m
		}
	}
	return QueueModeMerge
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
	persistQueueModesLocked()
	queueCoordMu.Unlock()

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
		mode := p.GetQueueMode(cid)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"cascadeId": cid,
			"mode":      mode,
		})
	case http.MethodPut, http.MethodPost:
		var req struct {
			CascadeID string `json:"cascadeId"`
			Mode      string `json:"mode"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, "invalid json body", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(req.CascadeID) == "" {
			req.CascadeID = strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		}
		mode, err := p.SetQueueMode(req.CascadeID, req.Mode)
		if err != nil {
			writeJSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":        true,
			"cascadeId": strings.TrimSpace(req.CascadeID),
			"mode":      mode,
		})
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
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

func shouldHoldInManagedQueue(p *Proxy, cascadeID string, rawMap map[string]interface{}, queueAware bool) bool {
	if p == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	if !isWhenIdleStrategyValue(rawMap["deliveryStrategy"]) {
		return false
	}
	cid := strings.TrimSpace(cascadeID)
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	_, hasExplicit := queueModesByCascade[cid]
	hasExisting := len(managedQueues[cid]) > 0
	queueCoordMu.Unlock()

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
			}
		}
	}
	if len(parts) > 0 {
		text = strings.TrimSpace(strings.Join(parts, ""))
	} else if t, ok := rawMap["text"].(string); ok {
		text = strings.TrimSpace(t)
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
	raw, err := json.Marshal(src)
	if err != nil {
		return src
	}
	var out map[string]interface{}
	if json.Unmarshal(raw, &out) != nil {
		return src
	}
	return out
}

// EnqueueManagedQueueItem appends a WHEN_IDLE message to the gateway's disk-backed managed queue.
func (p *Proxy) EnqueueManagedQueueItem(cascadeID, clientMsgID, targetModel string, rawMap map[string]interface{}) QueuedMessageItem {
	cid := strings.TrimSpace(cascadeID)
	cmid := strings.TrimSpace(clientMsgID)
	text, media, imageURLs := extractDisplayFromRawMessage(rawMap)
	nowMs := time.Now().UnixMilli()
	payloadCopy := cloneRawPayloadMap(rawMap)
	delete(payloadCopy, "deliveryStrategy")
	delete(payloadCopy, "draftScopeKey")

	entry := managedQueueEntry{
		ID:              generateManagedQueueID(),
		CascadeID:       cid,
		ClientMessageID: cmid,
		Text:            text,
		Media:           media,
		ImageURLs:       imageURLs,
		Timestamp:       nowMs,
		TargetModel:     strings.TrimSpace(targetModel),
		Payload:         payloadCopy,
	}

	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	// Deduplicate by clientMessageId if the client retried the same queued send.
	if cmid != "" {
		for _, existing := range managedQueues[cid] {
			if existing.ClientMessageID == cmid {
				queueCoordMu.Unlock()
				return managedEntryToQueuedItem(existing)
			}
		}
	}
	managedQueues[cid] = append(managedQueues[cid], entry)
	persistManagedQueuesLocked()
	queueCoordMu.Unlock()

	if p != nil {
		p.ensureManagedQueueWatcherStarted()
		p.notifyStreamTouch(cid)
	}
	return managedEntryToQueuedItem(entry)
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
	queueCoordMu.Lock()
	defer queueCoordMu.Unlock()
	ensureQueueCoordLoadedLocked()
	entries := managedQueues[cid]
	if len(entries) == 0 {
		return nil
	}
	out := make([]QueuedMessageItem, 0, len(entries))
	for _, e := range entries {
		out = append(out, managedEntryToQueuedItem(e))
	}
	return out
}

// MergeWithManagedQueuedMessages appends gateway-held queue items onto upstream pending messages without duplicates.
func (p *Proxy) MergeWithManagedQueuedMessages(cascadeID string, upstream []QueuedMessageItem) []QueuedMessageItem {
	managed := p.GetManagedQueuedMessages(cascadeID)
	if len(managed) == 0 {
		if upstream == nil {
			return []QueuedMessageItem{}
		}
		return upstream
	}
	out := make([]QueuedMessageItem, 0, len(upstream)+len(managed))
	seenID := make(map[string]bool, len(upstream))
	seenClient := make(map[string]bool, len(upstream))
	for _, u := range upstream {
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
	if removed {
		if len(kept) == 0 {
			delete(managedQueues, cid)
		} else {
			managedQueues[cid] = kept
		}
		persistManagedQueuesLocked()
	}
	queueCoordMu.Unlock()

	if removed && p != nil {
		p.notifyStreamTouch(cid)
	}
	return removed
}

func formatImageRangeTag(startIdx, count int) string {
	if count <= 0 {
		return ""
	}
	if count == 1 {
		return fmt.Sprintf("（对应附图：图%d）", startIdx)
	}
	if count == 2 {
		return fmt.Sprintf("（对应附图：图%d、图%d）", startIdx, startIdx+1)
	}
	return fmt.Sprintf("（对应附图：图%d–图%d）", startIdx, startIdx+count-1)
}

func buildMergedDispatchPayload(entries []managedQueueEntry) (map[string]interface{}, string) {
	if len(entries) == 0 {
		return nil, ""
	}
	if len(entries) == 1 {
		p := cloneRawPayloadMap(entries[0].Payload)
		delete(p, "deliveryStrategy")
		delete(p, "draftScopeKey")
		return p, entries[0].TargetModel
	}

	// Base starts from the latest entry (carrying the newest cascadeConfig/model/agentSpec).
	latest := entries[len(entries)-1]
	merged := cloneRawPayloadMap(latest.Payload)
	delete(merged, "deliveryStrategy")
	delete(merged, "draftScopeKey")
	delete(merged, "tags")
	delete(merged, "clientMessageId")

	var combinedItems []interface{}
	var combinedTexts []string
	var combinedMedia []interface{}

	// Count total media so we annotate each message with its exact 1-based image indices
	// whenever any entry carries images, ensuring the model maps every photo to its prompt.
	totalMediaCount := 0
	for _, e := range entries {
		if mList, ok := e.Payload["media"].([]interface{}); ok {
			totalMediaCount += len(mList)
		}
	}

	nextMediaIndex := 1
	for idx, e := range entries {
		if idx > 0 && len(combinedItems) > 0 {
			combinedItems = append(combinedItems, map[string]interface{}{"text": "\n\n"})
		}

		mList, _ := e.Payload["media"].([]interface{})
		entryMediaCount := len(mList)
		imgTag := ""
		if totalMediaCount > 0 && entryMediaCount > 0 {
			imgTag = formatImageRangeTag(nextMediaIndex, entryMediaCount)
		}
		if entryMediaCount > 0 {
			combinedMedia = append(combinedMedia, mList...)
			nextMediaIndex += entryMediaCount
		}

		prefix := fmt.Sprintf("[%d] ", idx+1)
		combinedItems = append(combinedItems, map[string]interface{}{"text": prefix})

		trimmedText := strings.TrimSpace(e.Text)
		if items, ok := e.Payload["items"].([]interface{}); ok && len(items) > 0 {
			combinedItems = append(combinedItems, items...)
		} else if trimmedText != "" {
			combinedItems = append(combinedItems, map[string]interface{}{"text": trimmedText})
		}

		if imgTag != "" {
			combinedItems = append(combinedItems, map[string]interface{}{"text": imgTag})
		}

		displayLine := prefix + trimmedText
		if imgTag != "" {
			displayLine += imgTag
		}
		if strings.TrimSpace(displayLine) != "" {
			combinedTexts = append(combinedTexts, strings.TrimSpace(displayLine))
		}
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
	return merged, latest.TargetModel
}

// HandleQueueModeDispatch serves POST /gateway/queue-mode/dispatch for instant non-blocking
// manual dispatch of either all managed queued messages merged ("scope":"all") or a single
// queued item ("scope":"item").
func (p *Proxy) HandleQueueModeDispatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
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
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	entries := managedQueues[cid]
	if scope == "item" {
		targetID := strings.TrimSpace(req.ItemID)
		targetCID := strings.TrimSpace(req.ClientMessageID)
		kept := make([]managedQueueEntry, 0, len(entries))
		for _, e := range entries {
			matched := (targetID != "" && e.ID == targetID) || (targetCID != "" && e.ClientMessageID == targetCID)
			if matched && len(popped) == 0 {
				popped = append(popped, e)
				continue
			}
			kept = append(kept, e)
		}
		if len(popped) > 0 {
			if len(kept) == 0 {
				delete(managedQueues, cid)
			} else {
				managedQueues[cid] = kept
			}
			persistManagedQueuesLocked()
		}
	} else {
		if len(entries) > 0 {
			popped = append([]managedQueueEntry(nil), entries...)
			delete(managedQueues, cid)
			persistManagedQueuesLocked()
		}
	}
	queueCoordMu.Unlock()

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

	go p.dispatchEntriesToUpstream(cid, popped, payloadMap, targetModel, scope)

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
	if len(managedQueues[cid]) == 0 || dispatchingCascades[cid] {
		queueCoordMu.Unlock()
		return
	}
	if nextAt, ok := dispatchBackoff[cid]; ok && time.Now().Before(nextAt) {
		queueCoordMu.Unlock()
		return
	}
	dispatchingCascades[cid] = true
	queueCoordMu.Unlock()

	go p.runManagedQueueDispatch(cid, knownDetails == nil)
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

	// Pop entries according to active queue mode right before dispatch.
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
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
		toSend = []managedQueueEntry{entries[0]}
		if len(entries) == 1 {
			delete(managedQueues, cascadeID)
		} else {
			managedQueues[cascadeID] = append([]managedQueueEntry(nil), entries[1:]...)
		}
	} else {
		toSend = append([]managedQueueEntry(nil), entries...)
		delete(managedQueues, cascadeID)
	}
	persistManagedQueuesLocked()
	queueCoordMu.Unlock()

	payloadMap, targetModel := buildMergedDispatchPayload(toSend)
	p.dispatchEntriesToUpstream(cascadeID, toSend, payloadMap, targetModel, mode)
}

func (p *Proxy) dispatchEntriesToUpstream(cascadeID string, toSend []managedQueueEntry, payloadMap map[string]interface{}, targetModel string, mode string) {
	if p == nil || len(toSend) == 0 || payloadMap == nil {
		return
	}
	port, token, _ := p.ensureActiveUpstream(context.Background())
	if port <= 0 || token == "" {
		p.requeueFrontEntries(cascadeID, toSend)
		return
	}
	bodyBytes, err := json.Marshal(payloadMap)
	if err != nil {
		p.requeueFrontEntries(cascadeID, toSend)
		return
	}

	// Upstream SendUserCascadeMessage can block up to ~70s while an active turn yields;
	// use a 90s budget on the gateway background goroutine so manual & automatic dispatches never time out prematurely.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	sendURL := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sendURL, bytes.NewReader(bodyBytes))
	if err != nil {
		p.requeueFrontEntries(cascadeID, toSend)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("x-codeium-csrf-token", token)
	if targetModel != "" {
		req.Header.Set("X-Antigravity-Model", targetModel)
	}

	client := p.longClient
	if client == nil {
		client = p.shortClient
	}
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		slog.Warn("[ManagedQueue] upstream dispatch failed; restoring queue", "cascadeId", shortCascadeID(cascadeID), "count", len(toSend), "err", err)
		p.requeueFrontEntries(cascadeID, toSend)
		return
	}
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slog.Warn("[ManagedQueue] upstream rejected dispatch; restoring queue", "cascadeId", shortCascadeID(cascadeID), "status", resp.StatusCode, "body", strings.TrimSpace(string(respBody)))
		p.requeueFrontEntries(cascadeID, toSend)
		return
	}

	slog.Info("[ManagedQueue] dispatched queued messages", "cascadeId", shortCascadeID(cascadeID), "mode", mode, "count", len(toSend))
	ClearAttentionDismissed(cascadeID, "all")
	ClearTrajectoryCache(cascadeID)
	ClearPendingMessagesCache(cascadeID)
	MarkCascadeMutated(cascadeID, 4*time.Second)
	p.notifyStreamTouch(cascadeID)
}

func (p *Proxy) requeueFrontEntries(cascadeID string, entries []managedQueueEntry) {
	if len(entries) == 0 {
		return
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	existing := managedQueues[cascadeID]
	restored := make([]managedQueueEntry, 0, len(entries)+len(existing))
	restored = append(restored, entries...)
	restored = append(restored, existing...)
	managedQueues[cascadeID] = restored
	dispatchBackoff[cascadeID] = time.Now().Add(4 * time.Second)
	persistManagedQueuesLocked()
	queueCoordMu.Unlock()
	if p != nil {
		p.notifyStreamTouch(cascadeID)
	}
}

func (p *Proxy) ensureManagedQueueWatcherStarted() {
	queueWatcherOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				queueCoordMu.Lock()
				ensureQueueCoordLoadedLocked()
				var cids []string
				for cid, items := range managedQueues {
					if len(items) > 0 && !dispatchingCascades[cid] {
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
		}()
	})
}
