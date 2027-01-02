package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// Global Shared JetboxSubscribeToSummaries Reactive Hub
// ---------------------------------------------------------------------------

type summarySub struct {
	wake chan struct{}
}

const (
	summariesInitialChunkSize = 100

	backendTypeLocal            = "BACKEND_TYPE_LOCAL"
	backendTypeRemoteAICode     = "BACKEND_TYPE_REMOTE_AICODE"
	backendTypeRemoteEnterprise = "BACKEND_TYPE_REMOTE_ENTERPRISE"
	backendTypeRemoteControl    = "BACKEND_TYPE_REMOTE_CONTROL"
)

var (
	summariesBurstIdleDelay      = newAtomicDuration(350 * time.Millisecond)
	summariesReconnectEvictGrace = newAtomicDuration(2 * time.Second)
	// remoteSummaryBackends lists cloud conversation backends subscribed alongside BACKEND_TYPE_LOCAL.
	// BACKEND_TYPE_REMOTE_CONTROL is deliberately excluded: it mirrors conversations executing on
	// peer machines under the same Google account (Antigravity Remote Control). Multigravity monitors
	// each machine via its own gateway; merging peer Remote Control streams causes peer hosts to emit
	// duplicate notifications, false anti-sleep locks, and cross-host list pollution.
	remoteSummaryBackends = []string{
		backendTypeRemoteAICode,
		backendTypeRemoteEnterprise,
	}
	remoteCloudAvailableIdleDelay   = newAtomicDuration(250 * time.Millisecond)
	remoteProbePreconditionMaxDelay = newAtomicDuration(60 * time.Second)
	remoteProbeWakeMinInterval      = newAtomicDuration(3 * time.Second)
	remoteStreamHealthyMinDuration  = newAtomicDuration(15 * time.Second)
)

type remoteStreamOutcome int

const (
	remoteStreamRetry remoteStreamOutcome = iota
	remoteStreamPrecondition
	remoteStreamPermanentError
)

func isCloudBackendType(backend string) bool {
	return backend == backendTypeRemoteAICode || backend == backendTypeRemoteEnterprise
}

// includeRemoteControlSummariesEnabled reports whether the operator explicitly opted into
// subscribing to Antigravity's BACKEND_TYPE_REMOTE_CONTROL peer summary stream on this gateway
// (e.g. designating a single desktop gateway to relay notifications for a device that cannot
// run mgy locally, such as a Googlebook OS device). Default is false to avoid multi-host
// duplicate notifications when peers run their own mgy gateways.
func includeRemoteControlSummariesEnabled() bool {
	for _, key := range []string{"MGY_INCLUDE_REMOTE_CONTROL", "MULTIGRAVITY_INCLUDE_REMOTE_CONTROL"} {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
		case "1", "true", "yes", "on":
			return true
		}
	}
	return false
}

func activeRemoteSummaryBackends() []string {
	if !includeRemoteControlSummariesEnabled() {
		return remoteSummaryBackends
	}
	out := make([]string, 0, len(remoteSummaryBackends)+1)
	out = append(out, remoteSummaryBackends...)
	out = append(out, backendTypeRemoteControl)
	return out
}

// reactiveSummariesHub maintains the upstream JetboxSubscribeToSummaries Connect streams
// (primary local stream + optional cloud / remote-control companion streams).
// Once started via EnsureStarted (on upstream connect) or Acquire (events/watcher subscriber),
// it accumulates the full chunked initial summary burst atomically and streams incremental deltas
// so the gateway always has the complete conversation list (including cloud conversations).
type reactiveSummariesHub struct {
	mu                  sync.Mutex
	subs                map[*summarySub]struct{}
	keepAlive           bool
	live                bool
	runGen              uint64
	ready               bool
	unsupported         bool
	readyCh             chan struct{}
	port                int
	cancel              context.CancelFunc
	entries             map[string]json.RawMessage
	entriesByBackend    map[string]map[string]json.RawMessage
	gatOnlyIDs          map[string]struct{}
	cloudIDs            map[string]string
	remoteAvailable     map[string]bool
	remoteUnsupported   map[string]bool
	remoteProbeWakeCh   map[string]chan struct{}
	remoteProbeLastWake time.Time
	rcLocations         map[string]RemoteControlLocationInfo
	activeDone          []chan struct{}
}

// SubscribeSummaryUpdates registers a listener for real-time summary updates via JetboxSubscribeToSummaries.
func (p *Proxy) SubscribeSummaryUpdates() (<-chan struct{}, func()) {
	return p.summariesHub.Acquire(p)
}

// IsReactiveSummariesLive reports whether JetboxSubscribeToSummaries is actively connected.
func (p *Proxy) IsReactiveSummariesLive() bool {
	return p.summariesHub.IsLive()
}

// IsCloudCascade reports whether cascadeID is known to belong to a cloud backend.
func (p *Proxy) IsCloudCascade(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	if p.summariesHub.IsCloudCascade(cascadeID) {
		return true
	}
	if raw := p.LookupSummaryRaw(cascadeID); len(raw) > 0 && summaryJSONHasCloudFlag(raw) {
		return true
	}
	return false
}

// IsRemoteControlCascade reports whether cascadeID came from BACKEND_TYPE_REMOTE_CONTROL
// (when MGY_INCLUDE_REMOTE_CONTROL=1 is enabled) and is not owned by this host's local store.
func (p *Proxy) IsRemoteControlCascade(cascadeID string) bool {
	if p == nil || cascadeID == "" {
		return false
	}
	return p.summariesHub.IsRemoteControlCascade(cascadeID)
}

// CloudBackend returns the active cloud backend type supported by the connected upstream
// (preferring BACKEND_TYPE_REMOTE_AICODE, falling back to BACKEND_TYPE_REMOTE_ENTERPRISE), or "".
func (p *Proxy) CloudBackend() string {
	return p.summariesHub.CloudBackend()
}

// NudgeRemoteProbe wakes any remote backend probe currently sleeping on a failed_precondition
// backoff (e.g. cold-start cloud warmup) so a user pull-to-refresh discovers newly ready cloud
// projects/conversations immediately without waiting for the slow backoff timer.
func (p *Proxy) NudgeRemoteProbe() {
	if p == nil {
		return
	}
	p.summariesHub.NudgeRemoteProbe()
}

// NoteCloudCascade records that cascadeID belongs to a cloud backend so immediate follow-up
// fetches use the cloud steps/metadata path before the next summary frame arrives.
func (p *Proxy) NoteCloudCascade(cascadeID, backend string) {
	p.summariesHub.NoteCloudCascade(cascadeID, backend)
}

// LookupSummaryRaw returns the raw JSON summary entry for cascadeID from the reactive summaries hub
// or shared allTrajectories cache, if available.
func (p *Proxy) LookupSummaryRaw(cascadeID string) json.RawMessage {
	if cascadeID == "" {
		return nil
	}
	if raw := p.summariesHub.LookupRaw(cascadeID); len(raw) > 0 {
		return raw
	}
	s := &p.allTrajectories
	s.mu.Lock()
	var raw json.RawMessage
	if s.entries != nil {
		raw = s.entries[cascadeID]
	}
	s.mu.Unlock()
	return raw
}

func summaryJSONHasCloudFlag(raw json.RawMessage) bool {
	if len(raw) == 0 || !bytes.Contains(raw, []byte(`"cloud"`)) {
		return false
	}
	var probe struct {
		Cloud bool `json:"cloud"`
	}
	return json.Unmarshal(raw, &probe) == nil && probe.Cloud
}

func (h *reactiveSummariesHub) IsLive() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.live
}

func (h *reactiveSummariesHub) IsLocalCascade(id string) bool {
	if id == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.entriesByBackend == nil {
		return false
	}
	if localMap := h.entriesByBackend[backendTypeLocal]; localMap != nil {
		_, ok := localMap[id]
		return ok
	}
	return false
}

func (h *reactiveSummariesHub) IsCloudCascade(id string) bool {
	if id == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cloudIDs != nil {
		if _, ok := h.cloudIDs[id]; ok {
			return true
		}
	}
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok && summaryJSONHasCloudFlag(raw) {
			return true
		}
	}
	return false
}

func (h *reactiveSummariesHub) IsRemoteControlCascade(id string) bool {
	if id == "" {
		return false
	}
	if _, _, ok := ParseRemoteControlQualifiedID(id); ok {
		return true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.entriesByBackend == nil {
		return false
	}
	if localMap := h.entriesByBackend[backendTypeLocal]; localMap != nil {
		if _, isLocal := localMap[id]; isLocal {
			return false
		}
	}
	if rcMap := h.entriesByBackend[backendTypeRemoteControl]; rcMap != nil {
		_, isRC := rcMap[id]
		return isRC
	}
	return false
}

func (h *reactiveSummariesHub) NoteCloudCascade(id, backend string) {
	if id == "" {
		return
	}
	if !isCloudBackendType(backend) {
		backend = backendTypeRemoteAICode
	}
	h.mu.Lock()
	if h.cloudIDs == nil {
		h.cloudIDs = make(map[string]string)
	}
	h.cloudIDs[id] = backend
	h.mu.Unlock()
}

func (h *reactiveSummariesHub) CloudBackend() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.remoteAvailable == nil {
		return ""
	}
	if h.remoteAvailable[backendTypeRemoteAICode] {
		return backendTypeRemoteAICode
	}
	if h.remoteAvailable[backendTypeRemoteEnterprise] {
		return backendTypeRemoteEnterprise
	}
	return ""
}

func (h *reactiveSummariesHub) LookupRaw(id string) json.RawMessage {
	if id == "" {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.entries == nil {
		return nil
	}
	return h.entries[id]
}

func (h *reactiveSummariesHub) resetStateLocked() {
	h.live = false
	h.ready = false
	h.unsupported = false
	h.entries = nil
	h.entriesByBackend = nil
	h.gatOnlyIDs = nil
	h.cloudIDs = nil
	h.remoteAvailable = nil
	h.remoteUnsupported = nil
	h.remoteProbeWakeCh = nil
	h.remoteProbeLastWake = time.Time{}
	h.rcLocations = nil
	if h.readyCh != nil {
		select {
		case <-h.readyCh:
		default:
			close(h.readyCh)
		}
	}
	h.readyCh = make(chan struct{})
}

func (h *reactiveSummariesHub) rebuildMergedEntriesLocked() map[string]json.RawMessage {
	total := 0
	for _, m := range h.entriesByBackend {
		total += len(m)
	}
	merged := make(map[string]json.RawMessage, total)
	if localMap := h.entriesByBackend[backendTypeLocal]; len(localMap) > 0 {
		for id, raw := range localMap {
			merged[id] = raw
		}
	}
	for _, backend := range activeRemoteSummaryBackends() {
		rm := h.entriesByBackend[backend]
		if len(rm) == 0 {
			continue
		}
		for id, raw := range rm {
			if _, existsLocal := merged[id]; existsLocal && !summaryJSONHasCloudFlag(raw) {
				continue
			}
			merged[id] = raw
		}
	}
	h.entries = merged
	return merged
}

func (h *reactiveSummariesHub) signalReadyLocked(ready, unsupported bool) {
	if ready {
		h.ready = true
	}
	if unsupported {
		h.unsupported = true
	}
	if h.readyCh != nil {
		select {
		case <-h.readyCh:
		default:
			close(h.readyCh)
		}
	}
}

// EnsureStarted keeps the JetboxSubscribeToSummaries stream running permanently for the active upstream port.
func (h *reactiveSummariesHub) EnsureStarted(p *Proxy, port int) {
	if p == nil || port <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.keepAlive = true
	if h.cancel != nil && h.port == port {
		return
	}
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.resetStateLocked()
	h.startLocked(p, port)
}

// SnapshotEntries returns a shallow copy of the complete JetboxSubscribeToSummaries map for port.
func (h *reactiveSummariesHub) SnapshotEntries(port int) (map[string]json.RawMessage, bool) {
	if port <= 0 {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.port != port || !h.ready || len(h.entries) == 0 {
		return nil, false
	}
	cp := make(map[string]json.RawMessage, len(h.entries))
	for k, v := range h.entries {
		cp[k] = v
	}
	return cp, true
}

// WaitReady blocks until the initial chunked summary burst finishes for port, unsupported is detected,
// or timeout/ctx expires. Returns immediately if already ready.
func (h *reactiveSummariesHub) WaitReady(ctx context.Context, port int, timeout time.Duration) bool {
	if port <= 0 {
		return false
	}
	h.mu.Lock()
	if h.port != port {
		h.mu.Unlock()
		return false
	}
	if h.ready {
		h.mu.Unlock()
		return true
	}
	if h.unsupported || h.cancel == nil {
		h.mu.Unlock()
		return false
	}
	ch := h.readyCh
	h.mu.Unlock()
	if ch == nil || timeout <= 0 {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
		h.mu.Lock()
		ok := h.port == port && h.ready
		h.mu.Unlock()
		return ok
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

// IsUnsupportedForPort reports whether upstream explicitly rejected JetboxSubscribeToSummaries.
func (h *reactiveSummariesHub) IsUnsupportedForPort(port int) bool {
	if port <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.port == port && h.unsupported
}

// LookupEntry returns a copy of a single cached cascade summary JSON from the hub, if present.
func (h *reactiveSummariesHub) LookupEntry(id string) (json.RawMessage, bool) {
	if id == "" {
		return nil, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok && len(raw) > 0 {
			cp := make(json.RawMessage, len(raw))
			copy(cp, raw)
			return cp, true
		}
	}
	for _, m := range h.entriesByBackend {
		if raw, ok := m[id]; ok && len(raw) > 0 {
			cp := make(json.RawMessage, len(raw))
			copy(cp, raw)
			return cp, true
		}
	}
	return nil, false
}

// DeleteEntry proactively removes a deleted cascade from the cached summaries map so an immediate
// list refresh cannot resurrect it before the reactive null-tombstone frame arrives.
func (h *reactiveSummariesHub) DeleteEntry(id string) {
	_ = h.deleteEntryReported(id)
}

func (h *reactiveSummariesHub) deleteEntryReported(id string) bool {
	if id == "" {
		return false
	}
	removed := false
	h.mu.Lock()
	if h.entries != nil {
		if _, ok := h.entries[id]; ok {
			delete(h.entries, id)
			removed = true
		}
	}
	for _, m := range h.entriesByBackend {
		if _, ok := m[id]; ok {
			delete(m, id)
			removed = true
		}
	}
	if h.gatOnlyIDs != nil {
		delete(h.gatOnlyIDs, id)
	}
	if h.cloudIDs != nil {
		delete(h.cloudIDs, id)
	}
	h.mu.Unlock()
	return removed
}

// PatchEntryReadState updates an existing cached summary's annotations.lastUserViewTime
// (monotonically) and/or annotations.markedAsUnread in-place so read/unread transitions
// from UpdateConversationAnnotations or Desktop disk annotations propagate immediately
// without waiting for JetboxSubscribeToSummaries or a 20s reconciliation cycle.
func (h *reactiveSummariesHub) PatchEntryReadState(port int, id string, viewTime time.Time, markedAsUnread *bool) bool {
	if id == "" || (viewTime.IsZero() && markedAsUnread == nil) {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if port > 0 && h.port != 0 && h.port != port {
		return false
	}

	patchRaw := func(raw json.RawMessage) (json.RawMessage, bool) {
		if len(raw) == 0 {
			return nil, false
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			return nil, false
		}
		ann, _ := m["annotations"].(map[string]interface{})
		if ann == nil {
			ann = make(map[string]interface{})
		}
		changed := false
		var curView time.Time
		if uvStr, _ := ann["lastUserViewTime"].(string); strings.TrimSpace(uvStr) != "" {
			if parsed, err := parseTime(uvStr); err == nil {
				curView = parsed
			}
		}
		if !viewTime.IsZero() {
			if !curView.IsZero() && curView.After(viewTime) {
				// Never let a stale timestamp (e.g. lagging disk .pbtxt) regress newer state.
				return nil, false
			}
			if curView.IsZero() || viewTime.After(curView) {
				ann["lastUserViewTime"] = viewTime.UTC().Format("2006-01-02T15:04:05.999Z")
				changed = true
			}
		}
		if markedAsUnread != nil {
			curMarked, hasCur := ann["markedAsUnread"].(bool)
			if !hasCur || curMarked != *markedAsUnread {
				ann["markedAsUnread"] = *markedAsUnread
				changed = true
			}
		}
		if !changed {
			return nil, false
		}
		m["annotations"] = ann
		b, err := json.Marshal(m)
		if err != nil {
			return nil, false
		}
		return json.RawMessage(b), true
	}

	anyChanged := false
	for _, bm := range h.entriesByBackend {
		if raw, ok := bm[id]; ok {
			if updated, did := patchRaw(raw); did {
				bm[id] = updated
				anyChanged = true
			}
		}
	}
	if anyChanged {
		h.rebuildMergedEntriesLocked()
		return true
	}
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok {
			if updated, did := patchRaw(raw); did {
				h.entries[id] = updated
				return true
			}
		}
	}
	return false
}

// PatchEntryTitle updates an existing cached summary's annotations.title in-place so
// conversation renames from UpdateConversationAnnotations or Desktop disk annotations
// propagate immediately without waiting for JetboxSubscribeToSummaries or a 20s reconcile.
func (h *reactiveSummariesHub) PatchEntryTitle(port int, id, title string) bool {
	title = strings.TrimSpace(title)
	if id == "" || title == "" || title == "未命名会话" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if port > 0 && h.port != 0 && h.port != port {
		return false
	}

	patchRaw := func(raw json.RawMessage) (json.RawMessage, bool) {
		if len(raw) == 0 {
			return nil, false
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			return nil, false
		}
		ann, _ := m["annotations"].(map[string]interface{})
		if ann == nil {
			ann = make(map[string]interface{})
		}
		curTitle, _ := ann["title"].(string)
		if strings.TrimSpace(curTitle) == title {
			return nil, false
		}
		ann["title"] = title
		m["annotations"] = ann
		if sm, _ := m["summary"].(string); strings.TrimSpace(sm) == "" || strings.TrimSpace(sm) == "未命名会话" {
			m["summary"] = title
		}
		b, err := json.Marshal(m)
		if err != nil {
			return nil, false
		}
		return json.RawMessage(b), true
	}

	anyChanged := false
	for _, bm := range h.entriesByBackend {
		if raw, ok := bm[id]; ok {
			if updated, did := patchRaw(raw); did {
				bm[id] = updated
				anyChanged = true
			}
		}
	}
	if anyChanged {
		h.rebuildMergedEntriesLocked()
		return true
	}
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok {
			if updated, did := patchRaw(raw); did {
				h.entries[id] = updated
				return true
			}
		}
	}
	return false
}

// PatchEntryPinned updates an existing cached summary's annotations.pinned in-place so
// pin/unpin mutations from UpdateConversationAnnotations or Desktop disk annotations
// propagate immediately without waiting for JetboxSubscribeToSummaries or a 20s reconcile.
func (h *reactiveSummariesHub) PatchEntryPinned(port int, id string, pinned bool) bool {
	if id == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if port > 0 && h.port != 0 && h.port != port {
		return false
	}

	patchRaw := func(raw json.RawMessage) (json.RawMessage, bool) {
		if len(raw) == 0 {
			return nil, false
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			return nil, false
		}
		ann, _ := m["annotations"].(map[string]interface{})
		curPinned := false
		hasCur := false
		if ann != nil {
			curPinned, hasCur = ann["pinned"].(bool)
		}
		if (!hasCur && !pinned) || (hasCur && curPinned == pinned) {
			return nil, false
		}
		if ann == nil {
			ann = make(map[string]interface{})
		}
		ann["pinned"] = pinned
		m["annotations"] = ann
		b, err := json.Marshal(m)
		if err != nil {
			return nil, false
		}
		return json.RawMessage(b), true
	}

	anyChanged := false
	for _, bm := range h.entriesByBackend {
		if raw, ok := bm[id]; ok {
			if updated, did := patchRaw(raw); did {
				bm[id] = updated
				anyChanged = true
			}
		}
	}
	if anyChanged {
		h.rebuildMergedEntriesLocked()
		return true
	}
	if h.entries != nil {
		if raw, ok := h.entries[id]; ok {
			if updated, did := patchRaw(raw); did {
				h.entries[id] = updated
				return true
			}
		}
	}
	return false
}

// PatchEntrySideQuestionTitle patches annotations.sideQuestionTitles[sideID] on parentID in place
// (only when sideID is currently linked to parentID so deleted/promoted branches are never revived).
func (h *reactiveSummariesHub) PatchEntrySideQuestionTitle(port int, parentID, sideID, title string) bool {
	parentID = strings.TrimSpace(parentID)
	sideID = strings.TrimSpace(sideID)
	title = strings.TrimSpace(title)
	if parentID == "" || sideID == "" || title == "" || title == "未命名会话" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if port > 0 && h.port != 0 && h.port != port {
		return false
	}

	patchRaw := func(raw json.RawMessage) (json.RawMessage, bool) {
		if len(raw) == 0 {
			return nil, false
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			return nil, false
		}
		ann, _ := m["annotations"].(map[string]interface{})
		if ann == nil {
			return nil, false
		}
		linked := false
		if rawIDs, ok := ann["sideQuestionCascadeIds"].([]interface{}); ok {
			for _, v := range rawIDs {
				if s, ok := v.(string); ok && strings.TrimSpace(s) == sideID {
					linked = true
					break
				}
			}
		}
		titles, _ := ann["sideQuestionTitles"].(map[string]interface{})
		if !linked && titles != nil {
			if _, ok := titles[sideID]; ok {
				linked = true
			}
		}
		if !linked {
			return nil, false
		}
		if titles == nil {
			titles = make(map[string]interface{})
		}
		if cur, _ := titles[sideID].(string); strings.TrimSpace(cur) == title {
			return nil, false
		}
		titles[sideID] = title
		ann["sideQuestionTitles"] = titles
		m["annotations"] = ann
		b, err := json.Marshal(m)
		if err != nil {
			return nil, false
		}
		return json.RawMessage(b), true
	}

	anyChanged := false
	for _, bm := range h.entriesByBackend {
		if raw, ok := bm[parentID]; ok {
			if updated, did := patchRaw(raw); did {
				bm[parentID] = updated
				anyChanged = true
			}
		}
	}
	if anyChanged {
		h.rebuildMergedEntriesLocked()
		return true
	}
	if h.entries != nil {
		if raw, ok := h.entries[parentID]; ok {
			if updated, did := patchRaw(raw); did {
				h.entries[parentID] = updated
				return true
			}
		}
	}
	return false
}

// PromoteFresherLocalEntries merges strictly fresher GetAllCascadeTrajectories summaries back into
// the local backend map so LookupSummaryRaw and subsequent snapshots stay up to date when
// JetboxSubscribeToSummaries lags or misses an external update (e.g. scheduled tasks or /schedule).
// Entries inserted solely from GetAllCascadeTrajectories (absent from JetboxSubscribeToSummaries)
// are tracked in gatOnlyIDs so subsequent reconciles prune them once they disappear from GAT.
func (h *reactiveSummariesHub) PromoteFresherLocalEntries(port int, updates map[string]json.RawMessage) {
	if port <= 0 || len(updates) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.port != port || !h.ready {
		return
	}
	if h.entriesByBackend == nil {
		h.entriesByBackend = make(map[string]map[string]json.RawMessage)
	}
	localMap := h.entriesByBackend[backendTypeLocal]
	if localMap == nil {
		localMap = make(map[string]json.RawMessage, len(updates))
		h.entriesByBackend[backendTypeLocal] = localMap
	}
	changed := false
	for id, raw := range updates {
		if id == "" || len(raw) == 0 || IsCascadeDeletedOrEvicted(id) {
			continue
		}
		cur, exists := localMap[id]
		if !exists || isCascadeRecentlyMutated(id) || isRawSummaryFresher(raw, cur) {
			cp := make(json.RawMessage, len(raw))
			copy(cp, raw)
			localMap[id] = cp
			if !exists {
				if h.gatOnlyIDs == nil {
					h.gatOnlyIDs = make(map[string]struct{})
				}
				h.gatOnlyIDs[id] = struct{}{}
			}
			changed = true
		}
	}
	if changed {
		h.rebuildMergedEntriesLocked()
	}
}

// PruneMissingGATOnlyEntries removes local entries that were originally injected solely from
// GetAllCascadeTrajectories (never delivered by JetboxSubscribeToSummaries) once they are no
// longer present in a fresh GetAllCascadeTrajectories response (e.g. transient sessions created
// and deleted by external orchestrators like raft.build, or ephemeral /btw branches).
func (h *reactiveSummariesHub) PruneMissingGATOnlyEntries(port int, liveGAT map[string]json.RawMessage) []string {
	if port <= 0 {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.port != port || !h.ready || len(h.gatOnlyIDs) == 0 {
		return nil
	}
	localMap := h.entriesByBackend[backendTypeLocal]
	var pruned []string
	for id := range h.gatOnlyIDs {
		if _, alive := liveGAT[id]; alive {
			continue
		}
		delete(h.gatOnlyIDs, id)
		if localMap != nil {
			delete(localMap, id)
		}
		pruned = append(pruned, id)
	}
	if len(pruned) > 0 {
		h.rebuildMergedEntriesLocked()
	}
	return pruned
}

func (h *reactiveSummariesHub) Acquire(p *Proxy) (<-chan struct{}, func()) {
	sub := &summarySub{wake: make(chan struct{}, 1)}
	h.mu.Lock()
	if h.subs == nil {
		h.subs = make(map[*summarySub]struct{})
	}
	h.subs[sub] = struct{}{}
	port, _ := p.ActiveUpstream()
	if h.cancel == nil && len(h.subs) > 0 && port > 0 {
		h.resetStateLocked()
		h.startLocked(p, port)
	}
	h.mu.Unlock()

	var once sync.Once
	return sub.wake, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs, sub)
			if len(h.subs) == 0 && !h.keepAlive {
				h.runGen++
				if h.cancel != nil {
					h.cancel()
					h.cancel = nil
				}
				h.resetStateLocked()
			}
			h.mu.Unlock()
		})
	}
}

func (h *reactiveSummariesHub) startLocked(p *Proxy, port int) {
	ctx, cancel := context.WithCancel(context.Background())
	h.runGen++
	gen := h.runGen
	h.cancel = cancel
	h.port = port
	h.live = false
	if h.readyCh == nil {
		h.readyCh = make(chan struct{})
	}
	runDone := make(chan struct{})
	remoteDone := make(chan struct{})
	h.activeDone = append(pruneClosedDoneChannels(h.activeDone), runDone, remoteDone)
	safeGo("reactiveSummaries.run", func() {
		defer close(runDone)
		h.run(ctx, p, port, gen)
	})
	safeGo("reactiveSummaries.remoteCoordinator", func() {
		defer close(remoteDone)
		h.runRemoteCoordinator(ctx, p, port, gen)
	})
}

func (h *reactiveSummariesHub) StopAll() {
	h.mu.Lock()
	h.runGen++
	h.keepAlive = false
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.port = 0
	h.resetStateLocked()
	waitChs := h.activeDone
	h.activeDone = nil
	h.mu.Unlock()
	waitDoneChannels(waitChs, 2*time.Second)
}

func (h *reactiveSummariesHub) OnUpstreamChanged(p *Proxy, newPort int, forceRestart bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !forceRestart && h.port == newPort && h.cancel != nil {
		return
	}
	h.runGen++
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.port = newPort
	h.resetStateLocked()
	if newPort > 0 && (h.keepAlive || len(h.subs) > 0) {
		h.startLocked(p, newPort)
	}
}

// OnAccountSwitched restarts active JetboxSubscribeToSummaries streams (including remote cloud
// backends) when the signed-in Google account changes on the same upstream port, clearing prior
// account cloud entries and re-probing remote cloud availability for the new account.
func (h *reactiveSummariesHub) OnAccountSwitched(p *Proxy) {
	if p == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	port := h.port
	if port <= 0 {
		port, _ = p.ActiveUpstream()
	}
	if h.cancel == nil && !h.keepAlive && len(h.subs) == 0 {
		if len(h.entries) > 0 || len(h.entriesByBackend) > 0 || len(h.cloudIDs) > 0 || len(h.remoteAvailable) > 0 {
			h.runGen++
			h.resetStateLocked()
		}
		return
	}
	h.runGen++
	if h.cancel != nil {
		h.cancel()
		h.cancel = nil
	}
	h.resetStateLocked()
	if port > 0 && (h.keepAlive || len(h.subs) > 0) {
		h.startLocked(p, port)
	}
}

func (h *reactiveSummariesHub) setLive(gen uint64, live bool) {
	h.mu.Lock()
	if h.runGen == gen {
		h.live = live
	}
	h.mu.Unlock()
}

func (h *reactiveSummariesHub) broadcast() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs {
		select {
		case sub.wake <- struct{}{}:
		default:
		}
	}
}

func (h *reactiveSummariesHub) run(ctx context.Context, p *Proxy, expectedPort int, gen uint64) {
	defer h.setLive(gen, false)

	backoff := reactiveRetryBaseDelay.Load()
	for {
		if ctx.Err() != nil {
			return
		}
		port, token := p.ActiveUpstream()
		if port <= 0 || (expectedPort > 0 && port != expectedPort) {
			if !sleepContext(ctx, backoff) {
				return
			}
			continue
		}

		attemptStart := time.Now()
		_, supported := h.streamSummariesOnce(ctx, p, port, token, gen)
		if ctx.Err() != nil {
			return
		}
		if !supported {
			h.mu.Lock()
			if h.port == port && h.runGen == gen {
				h.signalReadyLocked(false, true)
			}
			h.mu.Unlock()
			if !sleepContext(ctx, reactiveRetryMaxDelay.Load()) {
				return
			}
			continue
		}
		if time.Since(attemptStart) >= remoteStreamHealthyMinDuration.Load() {
			backoff = reactiveRetryBaseDelay.Load()
		} else {
			backoff *= 2
			if maxDelay := reactiveRetryMaxDelay.Load(); backoff > maxDelay {
				backoff = maxDelay
			}
		}
		if !sleepContext(ctx, backoff) {
			return
		}
	}
}

func (h *reactiveSummariesHub) streamSummariesOnce(ctx context.Context, p *Proxy, port int, token string, gen uint64) (frames int, supported bool) {
	reqBytes := encodeConnectEnvelope([]byte("{}"))
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/JetboxSubscribeToSummaries")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBytes))
	if err != nil {
		return 0, true
	}
	req.Header.Set("Content-Type", "application/connect+json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.streamingHTTPClient()
	if client == nil {
		return 0, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, true
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || !strings.Contains(ct, "application/connect") {
		drainResponseBody(resp.Body)
		return 0, false
	}

	var (
		burstMu         sync.Mutex
		burstCommitted  bool
		burstTimer      *time.Timer
		evictTimer      *time.Timer
		staging         = make(map[string]json.RawMessage)
		explicitDeletes = make(map[string]struct{})
		pendingEvict    map[string]struct{}
		sawFullChunk    bool
	)
	hasPriorLocalBaseline := func() bool {
		h.mu.Lock()
		n := len(h.entriesByBackend[backendTypeLocal])
		h.mu.Unlock()
		return n > 0
	}
	finalizePendingEvict := func() {
		burstMu.Lock()
		if ctx.Err() != nil || len(pendingEvict) == 0 {
			evictTimer = nil
			burstMu.Unlock()
			return
		}
		candidates := make([]string, 0, len(pendingEvict))
		for id := range pendingEvict {
			candidates = append(candidates, id)
		}
		pendingEvict = nil
		evictTimer = nil
		burstMu.Unlock()

		var actualEvicted []string
		h.mu.Lock()
		if h.port == port && h.runGen == gen && h.entriesByBackend != nil {
			localMap := h.entriesByBackend[backendTypeLocal]
			for _, oldID := range candidates {
				oldRaw, stillPresent := localMap[oldID]
				if !stillPresent {
					continue
				}
				if h.gatOnlyIDs != nil {
					if _, isGATOnly := h.gatOnlyIDs[oldID]; isGATOnly && !IsCascadeDeletedOrEvicted(oldID) && isSideQuestionRawSummary(oldID, oldRaw) {
						continue
					}
					delete(h.gatOnlyIDs, oldID)
				}
				delete(localMap, oldID)
				actualEvicted = append(actualEvicted, oldID)
			}
			if len(actualEvicted) > 0 {
				h.rebuildMergedEntriesLocked()
			}
		}
		h.mu.Unlock()

		if len(actualEvicted) > 0 {
			p.purgeExternallyDeletedCascadeCaches(actualEvicted)
			if removedAny, observedSig, hasSig := p.removeCascadesFromAllTrajectories(port, token, actualEvicted); removedAny {
				p.invalidateEnrichedListCache()
				if hasSig {
					p.observeListSignature(context.Background(), observedSig)
				} else {
					p.events.requestCheck()
				}
			}
			h.broadcast()
		}
	}
	commitBurstLocked := func(fromEOF bool) {
		if burstCommitted {
			return
		}
		burstCommitted = true
		if burstTimer != nil {
			burstTimer.Stop()
			burstTimer = nil
		}
		var snapCopy map[string]json.RawMessage
		var prevLocalIDs []string
		var committedIDs []string
		var deferredMissing []string
		committed := false
		authoritativeLocal := true
		h.mu.Lock()
		if h.port == port && h.runGen == gen {
			if h.entriesByBackend == nil {
				h.entriesByBackend = make(map[string]map[string]json.RawMessage)
			}
			existing := h.entriesByBackend[backendTypeLocal]
			priorCount := len(existing)
			if priorCount > 0 && len(staging) == 0 && len(explicitDeletes) == 0 {
				// Empty reconnect frame / drop with an existing local baseline must never
				// wipe out previously known conversations.
				h.signalReadyLocked(true, false)
				h.mu.Unlock()
				return
			}
			if h.gatOnlyIDs != nil {
				for id := range staging {
					delete(h.gatOnlyIDs, id)
				}
			}
			evictNow := priorCount == 0 || (fromEOF && !sawFullChunk && len(staging) > 0 && priorCount < summariesInitialChunkSize)
			if evictNow {
				for oldID, oldRaw := range existing {
					if _, kept := staging[oldID]; kept {
						continue
					}
					if _, explicitDel := explicitDeletes[oldID]; !explicitDel && h.gatOnlyIDs != nil {
						if _, isGATOnly := h.gatOnlyIDs[oldID]; isGATOnly && !IsCascadeDeletedOrEvicted(oldID) && isSideQuestionRawSummary(oldID, oldRaw) {
							staging[oldID] = oldRaw
							continue
						}
						delete(h.gatOnlyIDs, oldID)
					}
					prevLocalIDs = append(prevLocalIDs, oldID)
				}
				h.entriesByBackend[backendTypeLocal] = staging
			} else {
				// Reconnect merge-first commit: apply received chunks + explicit tombstones immediately,
				// but preserve not-yet-seen sessions while later chunks may still be arriving.
				authoritativeLocal = false
				mergedLocal := make(map[string]json.RawMessage, priorCount+len(staging))
				for oldID, oldRaw := range existing {
					if _, explicitDel := explicitDeletes[oldID]; explicitDel {
						if h.gatOnlyIDs != nil {
							delete(h.gatOnlyIDs, oldID)
						}
						prevLocalIDs = append(prevLocalIDs, oldID)
						continue
					}
					mergedLocal[oldID] = oldRaw
					if _, kept := staging[oldID]; !kept && !fromEOF {
						isProtectedSideQ := false
						if h.gatOnlyIDs != nil {
							if _, isGATOnly := h.gatOnlyIDs[oldID]; isGATOnly && !IsCascadeDeletedOrEvicted(oldID) && isSideQuestionRawSummary(oldID, oldRaw) {
								isProtectedSideQ = true
							}
						}
						if !isProtectedSideQ {
							deferredMissing = append(deferredMissing, oldID)
						}
					}
				}
				for id, raw := range staging {
					mergedLocal[id] = raw
				}
				h.entriesByBackend[backendTypeLocal] = mergedLocal
			}
			committedIDs = make([]string, 0, len(staging))
			for id := range staging {
				committedIDs = append(committedIDs, id)
			}
			merged := h.rebuildMergedEntriesLocked()
			snapCopy = make(map[string]json.RawMessage, len(merged))
			for k, v := range merged {
				snapCopy[k] = v
			}
			h.signalReadyLocked(true, false)
			committed = true
		}
		h.mu.Unlock()
		if len(deferredMissing) > 0 && ctx.Err() == nil {
			pendingEvict = make(map[string]struct{}, len(deferredMissing))
			for _, id := range deferredMissing {
				pendingEvict[id] = struct{}{}
			}
			grace := summariesReconnectEvictGrace.Load()
			if grace <= 0 {
				grace = 2 * time.Second
			}
			evictTimer = time.AfterFunc(grace, finalizePendingEvict)
		}
		if committed {
			for _, id := range committedIDs {
				ClearExternallyEvictedCascade(id)
			}
			if len(prevLocalIDs) > 0 {
				p.purgeExternallyDeletedCascadeCaches(prevLocalIDs)
				if !authoritativeLocal {
					_, _, _ = p.removeCascadesFromAllTrajectories(port, token, prevLocalIDs)
				}
			}
			if len(snapCopy) > 0 {
				p.applyReactiveSummarySnapshotWithAuth(port, token, snapCopy, authoritativeLocal)
			} else if len(prevLocalIDs) > 0 {
				if removedAny, observedSig, hasSig := p.removeCascadesFromAllTrajectories(port, token, prevLocalIDs); removedAny {
					p.invalidateEnrichedListCache()
					if hasSig {
						p.observeListSignature(context.Background(), observedSig)
					} else {
						p.events.requestCheck()
					}
				}
			}
			h.broadcast()
		}
	}
	defer func() {
		burstMu.Lock()
		if burstTimer != nil {
			burstTimer.Stop()
			burstTimer = nil
		}
		if evictTimer != nil {
			evictTimer.Stop()
			evictTimer = nil
		}
		pendingEvict = nil
		if !burstCommitted && frames > 0 && ctx.Err() == nil {
			commitBurstLocked(true)
		}
		burstMu.Unlock()
	}()

	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			return frames, frames > 0
		}
		if flag != 0 {
			if bytes.Contains(body, []byte(`"unimplemented"`)) || bytes.Contains(body, []byte(`"deprecated"`)) {
				return frames, false
			}
			return frames, frames > 0
		}

		var env struct {
			Updates    map[string]json.RawMessage `json:"updates"`
			Deletes    []string                   `json:"deletes"`
			RemovedIDs []string                   `json:"removedIds"`
			DeletedIDs []string                   `json:"deletedIds"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			continue
		}
		for _, delList := range [][]string{env.Deletes, env.RemovedIDs, env.DeletedIDs} {
			for _, delID := range delList {
				if delID == "" {
					continue
				}
				if env.Updates == nil {
					env.Updates = make(map[string]json.RawMessage)
				}
				env.Updates[delID] = json.RawMessage("null")
			}
		}
		frames++
		if frames == 1 {
			h.setLive(gen, true)
		}

		burstMu.Lock()
		if !burstCommitted {
			hasPrior := hasPriorLocalBaseline()
			if len(env.Updates) == 0 && hasPrior {
				// Ignore empty keepalive / heartbeat frames during reconnect burst collection.
				burstMu.Unlock()
				continue
			}
			if len(env.Updates) >= summariesInitialChunkSize {
				sawFullChunk = true
			}
			for id, raw := range env.Updates {
				trimmed := bytes.TrimSpace(raw)
				if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
					delete(staging, id)
					explicitDeletes[id] = struct{}{}
					continue
				}
				delete(explicitDeletes, id)
				cp := make(json.RawMessage, len(trimmed))
				copy(cp, trimmed)
				staging[id] = cp
			}
			if !hasPrior && len(env.Updates) < summariesInitialChunkSize {
				commitBurstLocked(false)
			} else {
				delay := summariesBurstIdleDelay.Load()
				if delay <= 0 {
					delay = 350 * time.Millisecond
				}
				if burstTimer == nil {
					burstTimer = time.AfterFunc(delay, func() {
						burstMu.Lock()
						defer burstMu.Unlock()
						if !burstCommitted && ctx.Err() == nil {
							commitBurstLocked(false)
						}
					})
				} else {
					burstTimer.Reset(delay)
				}
			}
			burstMu.Unlock()
			continue
		}
		if len(pendingEvict) > 0 && len(env.Updates) > 0 {
			canceledAny := false
			for id, raw := range env.Updates {
				if _, waiting := pendingEvict[id]; !waiting {
					continue
				}
				delete(pendingEvict, id)
				trimmed := bytes.TrimSpace(raw)
				if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
					canceledAny = true
				}
			}
			if len(pendingEvict) == 0 {
				if evictTimer != nil {
					evictTimer.Stop()
					evictTimer = nil
				}
			} else if canceledAny && evictTimer != nil {
				grace := summariesReconnectEvictGrace.Load()
				if grace <= 0 {
					grace = 2 * time.Second
				}
				evictTimer.Reset(grace)
			}
		}
		burstMu.Unlock()

		if len(env.Updates) == 0 {
			continue
		}
		if ctx.Err() != nil {
			return frames, true
		}
		if p.applyReactiveSummaryUpdatesForBackendGen(port, token, backendTypeLocal, env.Updates, false, gen, true) {
			h.broadcast()
		}
	}
}
