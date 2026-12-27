package proxy

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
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
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
)

const (
	maxDraftsInStore             = 400
	maxDraftTextBytes            = 512 * 1024 // 512 KB canonical text
	maxDraftRichTextBytes        = 512 * 1024 // 512 KB Lexical JSON sidecar
	maxDraftAttachmentsPerDraft  = 24
	maxDraftRemovedAttachmentIDs = 64
	draftTombstoneTTL            = 7 * 24 * time.Hour
	cloudDraftInFlightTTL        = 3 * time.Minute
)

// ErrCloudDraftInFlight indicates another SendUserCascadeMessage for the same (scope, rev)
// cloud draft is currently in flight and callers must not blindly retry with a full payload.
var ErrCloudDraftInFlight = errors.New("cloud draft send already in flight")

type cloudDraftClaimKey struct {
	scope string
	rev   uint64
}

type cloudDraftSendClaim struct {
	token     uint64
	claimedAt time.Time
}

// DraftAttachment is a lightweight content-addressed reference to a file/image uploaded via POST /api/v1/attachments.
type DraftAttachment struct {
	AttachmentID    string `json:"attachmentId"`
	Kind            string `json:"kind"` // "image" | "file" | "audio" | "video"
	Filename        string `json:"filename"`
	MimeType        string `json:"mimeType,omitempty"`
	SizeBytes       int64  `json:"sizeBytes,omitempty"`
	SHA256          string `json:"sha256,omitempty"`
	GatewayPath     string `json:"gatewayPath,omitempty"`
	EstimatedTokens int    `json:"estimatedTokens,omitempty"`
	AddedAtMs       int64  `json:"addedAtMs,omitempty"`
	AddedByDeviceID string `json:"addedByDeviceId,omitempty"`
}

// DraftRichText stores an optional Desktop Web Lexical editor JSON sidecar bound to baseTextHash.
type DraftRichText struct {
	Format       string `json:"format"`                 // e.g. "lexical-v1"
	BaseTextHash string `json:"baseTextHash,omitempty"` // sha256 hex of canonical text
	PayloadJSON  string `json:"payloadJson"`            // serialized Lexical EditorState
}

// RoamingDraft represents one cross-device draft persisted on the Gateway/Hub.
type RoamingDraft struct {
	ScopeKey             string            `json:"scopeKey"`
	Rev                  uint64            `json:"rev"`
	GlobalRev            uint64            `json:"globalRev"`
	Text                 string            `json:"text"`
	TextHash             string            `json:"textHash"`
	RichText             *DraftRichText    `json:"richText,omitempty"`
	Attachments          []DraftAttachment `json:"attachments,omitempty"`
	RemovedAttachmentIDs []string          `json:"removedAttachmentIds,omitempty"`
	WorkspaceURI         string            `json:"workspaceUri,omitempty"`
	WorkspaceName        string            `json:"workspaceName,omitempty"`
	Title                string            `json:"title,omitempty"`
	UpdatedAtMs          int64             `json:"updatedAtMs"`
	UpdatedByDeviceID    string            `json:"updatedByDeviceId,omitempty"`
	UpdatedByDeviceLabel string            `json:"updatedByDeviceLabel,omitempty"`
	Deleted              bool              `json:"deleted"`
	DeletedReason        string            `json:"deletedReason,omitempty"` // "" | "cleared" | "sent" | "deleted"
	SentTextHash         string            `json:"sentTextHash,omitempty"`
	SentAttachmentIDs    []string          `json:"sentAttachmentIds,omitempty"`
}

// DraftChangeEvent is broadcast over /gateway/events WebSocket whenever a draft changes.
type DraftChangeEvent struct {
	ScopeKey             string   `json:"scopeKey"`
	Rev                  uint64   `json:"rev"`
	GlobalRev            uint64   `json:"globalRev"`
	UpdatedAtMs          int64    `json:"updatedAtMs"`
	UpdatedByDeviceID    string   `json:"updatedByDeviceId,omitempty"`
	UpdatedByDeviceLabel string   `json:"updatedByDeviceLabel,omitempty"`
	Deleted              bool     `json:"deleted"`
	DeletedReason        string   `json:"deletedReason,omitempty"`
	SentTextHash         string   `json:"sentTextHash,omitempty"`
	SentAttachmentIDs    []string `json:"sentAttachmentIds,omitempty"`
}

type draftPutRequest struct {
	ScopeKey             string            `json:"scopeKey"`
	BaseRev              uint64            `json:"baseRev"`
	DeviceID             string            `json:"deviceId,omitempty"`
	DeviceLabel          string            `json:"deviceLabel,omitempty"`
	Text                 string            `json:"text"`
	RichText             *DraftRichText    `json:"richText,omitempty"`
	Attachments          []DraftAttachment `json:"attachments,omitempty"`
	RemovedAttachmentIDs []string          `json:"removedAttachmentIds,omitempty"`
	WorkspaceURI         string            `json:"workspaceUri,omitempty"`
	WorkspaceName        string            `json:"workspaceName,omitempty"`
	Title                string            `json:"title,omitempty"`
	Force                bool              `json:"force,omitempty"`
	Clear                bool              `json:"clear,omitempty"`
	Reason               string            `json:"reason,omitempty"`
}

type draftsDiskSnapshot struct {
	Version   int                      `json:"version"`
	GlobalRev uint64                   `json:"globalRev"`
	Drafts    map[string]*RoamingDraft `json:"drafts"`
}

var (
	draftsMu            sync.Mutex
	draftsPersistMu     sync.Mutex
	draftsHistoryMu     sync.Mutex
	draftsLoaded        bool
	draftsPath          string
	draftsGlobalRev     uint64
	draftsPersistSeq    uint64
	draftsPersistedSeq  uint64
	draftsStore         = make(map[string]*RoamingDraft)
	draftsInFlightSends = make(map[cloudDraftClaimKey]cloudDraftSendClaim)
	draftsInFlightSeq   uint64
	draftsSinkMu        sync.RWMutex
	hubDraftSink        func(DraftChangeEvent)
)

// SetHubDraftChangeSink registers the Hub-level broadcaster notified on every draft mutation.
func SetHubDraftChangeSink(fn func(DraftChangeEvent)) {
	draftsSinkMu.Lock()
	hubDraftSink = fn
	draftsSinkMu.Unlock()
}

// CurrentDraftsGlobalRev returns the current monotonic global revision of the roaming drafts store.
func CurrentDraftsGlobalRev() uint64 {
	draftsMu.Lock()
	defer draftsMu.Unlock()
	ensureDraftsLoadedLocked()
	return draftsGlobalRev
}

func emitDraftChange(p *Proxy, d *RoamingDraft) {
	if d == nil {
		return
	}
	ev := DraftChangeEvent{
		ScopeKey:             d.ScopeKey,
		Rev:                  d.Rev,
		GlobalRev:            d.GlobalRev,
		UpdatedAtMs:          d.UpdatedAtMs,
		UpdatedByDeviceID:    d.UpdatedByDeviceID,
		UpdatedByDeviceLabel: d.UpdatedByDeviceLabel,
		Deleted:              d.Deleted,
		DeletedReason:        d.DeletedReason,
		SentTextHash:         d.SentTextHash,
		SentAttachmentIDs:    append([]string(nil), d.SentAttachmentIDs...),
	}
	if p != nil {
		p.BroadcastDraftEvent(ev)
	}
	draftsSinkMu.RLock()
	sink := hubDraftSink
	draftsSinkMu.RUnlock()
	if sink != nil {
		sink(ev)
	}
}

func draftsFilePath() string {
	return filepath.Join(config.GetDataDir(), "drafts.json")
}

func hashDraftText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

func normalizeDraftScopeKey(raw string) (string, bool) {
	k := strings.TrimSpace(raw)
	if k == "" || len(k) > 256 {
		return "", false
	}
	for _, r := range k {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	switch {
	case strings.HasPrefix(k, "conv:") && len(k) > len("conv:"):
		return k, true
	case k == "new:home":
		return k, true
	case strings.HasPrefix(k, "new:project:") && len(k) > len("new:project:"):
		return k, true
	case strings.HasPrefix(k, "session:") && len(k) > len("session:"):
		return k, true
	default:
		return "", false
	}
}

func normalizeDraftReason(raw string, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sent":
		return "sent"
	case "deleted":
		return "deleted"
	case "cleared":
		return "cleared"
	default:
		return fallback
	}
}

func attachmentDedupKey(a DraftAttachment) string {
	if sha := strings.ToLower(strings.TrimSpace(a.SHA256)); sha != "" {
		return "sha:" + sha
	}
	return "id:" + strings.ToLower(strings.TrimSpace(a.AttachmentID))
}

func sanitizeDraftAttachments(list []DraftAttachment) []DraftAttachment {
	if len(list) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(list))
	out := make([]DraftAttachment, 0, len(list))
	inbox, _ := AttachmentInboxDir()
	for _, raw := range list {
		id := strings.ToLower(strings.TrimSpace(raw.AttachmentID))
		if !attachmentIDPattern.MatchString(id) {
			continue
		}
		a := DraftAttachment{
			AttachmentID:    id,
			Kind:            strings.ToLower(strings.TrimSpace(raw.Kind)),
			Filename:        strings.TrimSpace(raw.Filename),
			MimeType:        strings.TrimSpace(raw.MimeType),
			SizeBytes:       raw.SizeBytes,
			SHA256:          strings.ToLower(strings.TrimSpace(raw.SHA256)),
			GatewayPath:     "", // Always derived server-side from AttachmentInboxDir; never trust client paths.
			EstimatedTokens: raw.EstimatedTokens,
			AddedAtMs:       raw.AddedAtMs,
			AddedByDeviceID: strings.TrimSpace(raw.AddedByDeviceID),
		}
		if inbox != "" {
			if resolved, ok := findAttachment(inbox, id); ok {
				if a.Filename == "" {
					a.Filename = resolved.Name
				}
				if a.MimeType == "" {
					a.MimeType = resolved.Mime
				}
				if a.Kind == "" {
					a.Kind = resolved.Kind
				}
				if a.SizeBytes <= 0 {
					a.SizeBytes = resolved.Size
				}
				a.GatewayPath = resolved.Path
			}
		}
		if a.Kind == "" {
			if strings.HasPrefix(strings.ToLower(a.MimeType), "image/") {
				a.Kind = "image"
			} else {
				a.Kind = attachmentKind(a.Filename)
			}
		}
		if a.Filename == "" {
			a.Filename = id
		}
		if a.AddedAtMs <= 0 {
			a.AddedAtMs = time.Now().UnixMilli()
		}
		key := attachmentDedupKey(a)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, a)
		if len(out) >= maxDraftAttachmentsPerDraft {
			break
		}
	}
	return out
}

func sanitizeRemovedIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.ToLower(strings.TrimSpace(raw))
		if !attachmentIDPattern.MatchString(id) {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) >= maxDraftRemovedAttachmentIDs {
			break
		}
	}
	return out
}

// mergeDraftAttachmentsORSet performs a deterministic OR-Set union of attachments from server & client:
// - Keeps server attachments not explicitly removed by client
// - Adds client attachments not explicitly removed on server
// - Deduplicates by content sha256 (or attachmentId)
func mergeDraftAttachmentsORSet(
	serverAtts []DraftAttachment,
	serverRemoved []string,
	clientAtts []DraftAttachment,
	clientRemoved []string,
) ([]DraftAttachment, []string) {
	clientRemSet := make(map[string]struct{}, len(clientRemoved))
	for _, id := range clientRemoved {
		clientRemSet[strings.ToLower(id)] = struct{}{}
	}
	serverRemSet := make(map[string]struct{}, len(serverRemoved))
	for _, id := range serverRemoved {
		serverRemSet[strings.ToLower(id)] = struct{}{}
	}

	seen := make(map[string]struct{}, len(serverAtts)+len(clientAtts))
	merged := make([]DraftAttachment, 0, len(serverAtts)+len(clientAtts))
	addIfAllowed := func(a DraftAttachment, blocked map[string]struct{}) {
		id := strings.ToLower(a.AttachmentID)
		if _, isBlocked := blocked[id]; isBlocked {
			return
		}
		key := attachmentDedupKey(a)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		merged = append(merged, a)
	}

	for _, a := range serverAtts {
		addIfAllowed(a, clientRemSet)
	}
	for _, a := range clientAtts {
		addIfAllowed(a, serverRemSet)
	}
	if len(merged) > maxDraftAttachmentsPerDraft {
		merged = merged[:maxDraftAttachmentsPerDraft]
	}

	// Retain removed IDs that are not currently active in merged.
	activeIDs := make(map[string]struct{}, len(merged))
	for _, a := range merged {
		activeIDs[strings.ToLower(a.AttachmentID)] = struct{}{}
	}
	remList := make([]string, 0, len(serverRemoved)+len(clientRemoved))
	for _, id := range append(append([]string{}, serverRemoved...), clientRemoved...) {
		low := strings.ToLower(id)
		if _, active := activeIDs[low]; active {
			continue
		}
		remList = append(remList, low)
	}
	return merged, sanitizeRemovedIDs(remList)
}

func cloneDraft(d *RoamingDraft) *RoamingDraft {
	if d == nil {
		return nil
	}
	cp := *d
	if d.RichText != nil {
		rt := *d.RichText
		cp.RichText = &rt
	}
	if len(d.Attachments) > 0 {
		cp.Attachments = append([]DraftAttachment(nil), d.Attachments...)
	}
	if len(d.RemovedAttachmentIDs) > 0 {
		cp.RemovedAttachmentIDs = append([]string(nil), d.RemovedAttachmentIDs...)
	}
	if len(d.SentAttachmentIDs) > 0 {
		cp.SentAttachmentIDs = append([]string(nil), d.SentAttachmentIDs...)
	}
	return &cp
}

func ensureDraftsLoadedLocked() {
	wantPath := draftsFilePath()
	if draftsLoaded && draftsPath == wantPath {
		return
	}
	draftsPath = wantPath
	draftsStore = make(map[string]*RoamingDraft)
	draftsInFlightSends = make(map[cloudDraftClaimKey]cloudDraftSendClaim)
	draftsGlobalRev = 0
	draftsLoaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var snap draftsDiskSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		slog.Warn("[Drafts] failed to decode drafts.json, starting fresh", "err", err)
		return
	}
	draftsGlobalRev = snap.GlobalRev
	repairedOnLoad := false
	for k, d := range snap.Drafts {
		if d == nil {
			continue
		}
		normKey, ok := normalizeDraftScopeKey(k)
		if !ok {
			continue
		}
		d.ScopeKey = normKey
		if d.TextHash == "" {
			d.TextHash = hashDraftText(d.Text)
		}
		if d.GlobalRev > draftsGlobalRev {
			draftsGlobalRev = d.GlobalRev
		}
		draftsStore[normKey] = d
	}
	nowMs := time.Now().UnixMilli()
	loadedKeys := make([]string, 0, len(draftsStore))
	for k := range draftsStore {
		loadedKeys = append(loadedKeys, k)
	}
	sort.Strings(loadedKeys)
	for _, k := range loadedKeys {
		d := draftsStore[k]
		if repaired, nowEmpty := repairCorruptedMentionDraft(d); repaired {
			repairedOnLoad = true
			d.Rev++
			draftsGlobalRev++
			d.GlobalRev = draftsGlobalRev
			d.UpdatedAtMs = nowMs
			if nowEmpty {
				d.Text = ""
				d.TextHash = hashDraftText("")
				d.RichText = nil
				d.Title = ""
				d.Deleted = true
				d.DeletedReason = "cleared"
			}
			slog.Info("[Drafts] self-healed legacy mention draft on load", "scope", d.ScopeKey, "rev", d.Rev, "deleted", d.Deleted)
		}
	}
	pruneDraftsLocked(time.Now())
	if repairedOnLoad {
		repairedSnap := draftsDiskSnapshot{
			Version:   1,
			GlobalRev: draftsGlobalRev,
			Drafts:    draftsStore,
		}
		if raw, merr := json.MarshalIndent(repairedSnap, "", "  "); merr == nil {
			_ = writeFileAtomic(wantPath, raw, 0o600)
		}
	}
}

func pruneDraftsLocked(now time.Time) {
	cutoffMs := now.Add(-draftTombstoneTTL).UnixMilli()
	for k, d := range draftsStore {
		if d == nil {
			delete(draftsStore, k)
			continue
		}
		if d.Deleted && d.UpdatedAtMs > 0 && d.UpdatedAtMs < cutoffMs {
			delete(draftsStore, k)
		}
	}
	if len(draftsStore) <= maxDraftsInStore {
		return
	}
	type pair struct {
		key     string
		deleted bool
		ts      int64
	}
	items := make([]pair, 0, len(draftsStore))
	for k, d := range draftsStore {
		items = append(items, pair{key: k, deleted: d.Deleted, ts: d.UpdatedAtMs})
	}
	// Evict deleted tombstones first, then oldest drafts.
	sort.Slice(items, func(i, j int) bool {
		if items[i].deleted != items[j].deleted {
			return items[i].deleted
		}
		return items[i].ts < items[j].ts
	})
	excess := len(draftsStore) - maxDraftsInStore
	for i := 0; i < excess && i < len(items); i++ {
		delete(draftsStore, items[i].key)
	}
}

type pendingDraftsWrite struct {
	path string
	raw  []byte
	seq  uint64
	err  error
}

func prepareDraftsPersistLocked() pendingDraftsWrite {
	pruneDraftsLocked(time.Now())
	path := draftsFilePath()
	snap := draftsDiskSnapshot{
		Version:   1,
		GlobalRev: draftsGlobalRev,
		Drafts:    draftsStore,
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return pendingDraftsWrite{err: err}
	}
	draftsPersistSeq++
	return pendingDraftsWrite{
		path: path,
		raw:  raw,
		seq:  draftsPersistSeq,
	}
}

func commitDraftsPersist(w pendingDraftsWrite) error {
	if w.err != nil {
		return w.err
	}
	if w.path == "" || len(w.raw) == 0 {
		return nil
	}
	draftsPersistMu.Lock()
	defer draftsPersistMu.Unlock()
	if w.seq <= draftsPersistedSeq {
		return nil
	}
	if err := writeFileAtomic(w.path, w.raw, 0o600); err != nil {
		return err
	}
	draftsPersistedSeq = w.seq
	return nil
}

const maxDraftHistoryEntries = 100

type draftHistoryEntry struct {
	SavedAtMs   int64             `json:"savedAtMs"`
	Event       string            `json:"event"` // "cleared" | "deleted" | "shrunk"
	ScopeKey    string            `json:"scopeKey"`
	Rev         uint64            `json:"rev"`
	PrevDevice  string            `json:"prevDevice,omitempty"`
	ByDevice    string            `json:"byDevice,omitempty"`
	Text        string            `json:"text"`
	Attachments []DraftAttachment `json:"attachments,omitempty"`
}

func draftsHistoryFilePath() string {
	return filepath.Join(filepath.Dir(draftsFilePath()), "drafts_history.jsonl")
}

type pendingDraftHistoryWrite struct {
	path string
	line []byte
}

// prepareDraftHistoryLocked snapshots a non-empty draft entry under draftsMu so disk I/O
// can execute after releasing draftsMu via commitDraftHistory.
func prepareDraftHistoryLocked(existing *RoamingDraft, event, byDevice string) pendingDraftHistoryWrite {
	if existing == nil || existing.Deleted {
		return pendingDraftHistoryWrite{}
	}
	if strings.TrimSpace(existing.Text) == "" && len(existing.Attachments) == 0 {
		return pendingDraftHistoryWrite{}
	}
	entry := draftHistoryEntry{
		SavedAtMs:   time.Now().UnixMilli(),
		Event:       event,
		ScopeKey:    existing.ScopeKey,
		Rev:         existing.Rev,
		PrevDevice:  existing.UpdatedByDeviceLabel,
		ByDevice:    byDevice,
		Text:        existing.Text,
		Attachments: existing.Attachments,
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return pendingDraftHistoryWrite{}
	}
	return pendingDraftHistoryWrite{
		path: draftsHistoryFilePath(),
		line: line,
	}
}

func commitDraftHistory(w pendingDraftHistoryWrite) {
	if w.path == "" || len(w.line) == 0 {
		return
	}
	draftsHistoryMu.Lock()
	defer draftsHistoryMu.Unlock()
	var lines [][]byte
	if raw, rerr := os.ReadFile(w.path); rerr == nil && len(raw) > 0 {
		for _, ln := range bytes.Split(raw, []byte("\n")) {
			if len(bytes.TrimSpace(ln)) > 0 {
				lines = append(lines, ln)
			}
		}
	}
	lines = append(lines, w.line)
	if len(lines) > maxDraftHistoryEntries {
		lines = lines[len(lines)-maxDraftHistoryEntries:]
	}
	var out bytes.Buffer
	for _, ln := range lines {
		out.Write(ln)
		out.WriteByte('\n')
	}
	_ = writeFileAtomic(w.path, out.Bytes(), 0o600)
}

func sanitizeRichText(rt *DraftRichText, textHash string) *DraftRichText {
	if rt == nil {
		return nil
	}
	payload := strings.TrimSpace(rt.PayloadJSON)
	if payload == "" || len(payload) > maxDraftRichTextBytes {
		return nil
	}
	format := strings.TrimSpace(rt.Format)
	if format == "" {
		format = "lexical-v1"
	}
	baseHash := strings.TrimSpace(rt.BaseTextHash)
	if baseHash != "" && baseHash != textHash {
		return nil
	}
	return &DraftRichText{
		Format:       format,
		BaseTextHash: textHash,
		PayloadJSON:  payload,
	}
}

func activeDraftAttachmentIDsLocked() map[string]struct{} {
	out := make(map[string]struct{})
	for _, d := range draftsStore {
		if d == nil || d.Deleted {
			continue
		}
		for _, a := range d.Attachments {
			if id := strings.ToLower(strings.TrimSpace(a.AttachmentID)); id != "" {
				out[id] = struct{}{}
			}
		}
	}
	return out
}

func collectUnreferencedAttachmentIDsLocked(candidates []string) []string {
	if len(candidates) == 0 {
		return nil
	}
	active := activeDraftAttachmentIDsLocked()
	seen := make(map[string]struct{}, len(candidates))
	var orphans []string
	for _, raw := range candidates {
		id := strings.ToLower(strings.TrimSpace(raw))
		if !attachmentIDPattern.MatchString(id) {
			continue
		}
		if _, stillActive := active[id]; stillActive {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		orphans = append(orphans, id)
	}
	return orphans
}

func attachmentIDsFromDraft(d *RoamingDraft) []string {
	if d == nil || d.Deleted || len(d.Attachments) == 0 {
		return nil
	}
	out := make([]string, 0, len(d.Attachments))
	for _, a := range d.Attachments {
		if id := strings.ToLower(strings.TrimSpace(a.AttachmentID)); attachmentIDPattern.MatchString(id) {
			out = append(out, id)
		}
	}
	return out
}

// ActiveDraftAttachmentIDs returns the set of attachment IDs currently referenced by non-deleted drafts
// so StartInboxJanitor never deletes media that still belongs to an unsent roaming draft.
func ActiveDraftAttachmentIDs() map[string]struct{} {
	draftsMu.Lock()
	defer draftsMu.Unlock()
	ensureDraftsLoadedLocked()
	return activeDraftAttachmentIDsLocked()
}

// ClearSentDraftTombstoneForCascade unlocks a "sent" tombstone right after cascade revert/undo
// succeeds so a restored prompt pushed into the composer is never rejected with "superseded_by_sent".
func (p *Proxy) ClearSentDraftTombstoneForCascade(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	scopeKey := "conv:" + cid
	nowMs := time.Now().UnixMilli()

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	existing := draftsStore[scopeKey]
	if existing == nil || !existing.Deleted || existing.DeletedReason != "sent" {
		draftsMu.Unlock()
		return
	}
	draftsGlobalRev++
	updated := &RoamingDraft{
		ScopeKey:             scopeKey,
		Rev:                  existing.Rev + 1,
		GlobalRev:            draftsGlobalRev,
		Text:                 "",
		TextHash:             hashDraftText(""),
		UpdatedAtMs:          nowMs,
		UpdatedByDeviceID:    "gateway",
		UpdatedByDeviceLabel: "Gateway",
		Deleted:              true,
		DeletedReason:        "reverted",
	}
	draftsStore[scopeKey] = updated
	pw := prepareDraftsPersistLocked()
	draftsMu.Unlock()
	if err := commitDraftsPersist(pw); err != nil {
		slog.Warn("[Drafts] failed to persist reverted tombstone unlock", "err", err)
	}
	slog.Info("[Drafts] unlocked sent tombstone after revert", "scope", scopeKey, "rev", updated.Rev)
}

// MarkDraftSent authoritatively marks a conversation (and optional source session draft) as sent,
// creating a high-revision tombstone so offline devices cannot resurrect pre-send drafts.
func (p *Proxy) MarkDraftSent(cascadeID string, extraScopeKeys ...string) {
	markDraftSentInternal(p, cascadeID, nil, nil, extraScopeKeys...)
}

// MarkDraftSentFromPayload marks a conversation draft as sent using a captured binary/WS payload
// prefix (up to 64 KB) to also identify and tombstone any matching new:home / new:project:* composer draft.
func (p *Proxy) MarkDraftSentFromPayload(cascadeID string, payload []byte, extraScopeKeys ...string) {
	p.MarkDraftSentFromPayloadWithMediaIDs(cascadeID, payload, nil, extraScopeKeys...)
}

func (p *Proxy) MarkDraftSentFromPayloadWithMediaIDs(cascadeID string, payload []byte, hydratedMediaIDs []string, extraScopeKeys ...string) {
	markDraftSentInternal(p, cascadeID, payload, hydratedMediaIDs, extraScopeKeys...)
}

// MarkDraftSent marks a conversation draft as sent from package-level callers (e.g. Hub forwarding).
func MarkDraftSent(cascadeID string, extraScopeKeys ...string) {
	markDraftSentInternal(nil, cascadeID, nil, nil, extraScopeKeys...)
}

// MarkDraftSentFromPayload marks a conversation draft as sent from package-level callers (e.g. Hub
// remote forwarding) while inspecting the JSON payload to filter non-draft commands (like /compact)
// and populate exact sent-tombstone fingerprints.
func MarkDraftSentFromPayload(cascadeID string, payload []byte, extraScopeKeys ...string) {
	markDraftSentInternal(nil, cascadeID, payload, nil, extraScopeKeys...)
}

// MarkDraftDeletedForCascade tombstones an active conv:<cascadeId> roaming draft after
// DeleteCascadeTrajectory succeeds so deleted conversations never linger as orphaned drafts
// in cross-device draft inboxes. Package-level helper for Hub remote forwarding.
func MarkDraftDeletedForCascade(cascadeID string) {
	markDraftDeletedForCascadeInternal(nil, cascadeID)
}

// MarkDraftDeletedForCascade tombstones an active conv:<cascadeId> roaming draft on this proxy
// after DeleteCascadeTrajectory succeeds and broadcasts the change over /gateway/events.
func (p *Proxy) MarkDraftDeletedForCascade(cascadeID string) {
	markDraftDeletedForCascadeInternal(p, cascadeID)
}

func markDraftDeletedForCascadeInternal(p *Proxy, cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	scopeKey, ok := normalizeDraftScopeKey("conv:" + cid)
	if !ok {
		return
	}

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	existing := draftsStore[scopeKey]
	if existing == nil || existing.Deleted {
		draftsMu.Unlock()
		return
	}
	prevAttIDs := attachmentIDsFromDraft(existing)
	hw := prepareDraftHistoryLocked(existing, "deleted", "Gateway")
	draftsGlobalRev++
	tomb := &RoamingDraft{
		ScopeKey:             scopeKey,
		Rev:                  existing.Rev + 1,
		GlobalRev:            draftsGlobalRev,
		Text:                 "",
		TextHash:             hashDraftText(""),
		UpdatedAtMs:          time.Now().UnixMilli(),
		UpdatedByDeviceID:    "gateway",
		UpdatedByDeviceLabel: "Gateway",
		Deleted:              true,
		DeletedReason:        "deleted",
	}
	draftsStore[scopeKey] = tomb
	for ck := range draftsInFlightSends {
		if ck.scope == scopeKey && ck.rev <= existing.Rev {
			delete(draftsInFlightSends, ck)
		}
	}
	orphanIDs := collectUnreferencedAttachmentIDsLocked(prevAttIDs)
	pw := prepareDraftsPersistLocked()
	snap := cloneDraft(tomb)
	draftsMu.Unlock()
	commitDraftHistory(hw)
	if err := commitDraftsPersist(pw); err != nil {
		slog.Warn("[Drafts] failed to persist cascade-deleted draft tombstone", "err", err)
	}

	if len(orphanIDs) > 0 {
		MarkAttachmentsOrphaned(orphanIDs, time.Now())
	}
	slog.Info("[Drafts] cascade deleted tombstone", "scope", scopeKey, "rev", snap.Rev, "globalRev", snap.GlobalRev)
	emitDraftChange(p, snap)
}

func utf8Prefix(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.ValidString(s[:cut]) {
		cut--
	}
	return s[:cut]
}

func normalizeDraftMatchSpaces(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "\r\n", "\n")), " ")
}

func extractSendItemFragment(im map[string]interface{}) (token string, plainText string, slashName string) {
	if im == nil {
		return "", "", ""
	}
	if t, ok := im["text"].(string); ok && t != "" {
		plainText = t
	}
	itemObj, ok := im["item"].(map[string]interface{})
	if !ok || itemObj == nil {
		return "", plainText, ""
	}
	if sc := pickChildMap(itemObj, "slashCommand", "slash_command"); sc != nil {
		info := pickChildMap(sc, "info")
		name := firstNonEmptyString(info, "name")
		if name == "" {
			name = firstNonEmptyString(sc, "name")
		}
		if name != "" {
			name = strings.TrimLeft(name, "/")
			slashName = strings.ToLower(name)
			token = "/" + name
			return token, plainText, slashName
		}
	}
	lbl, trig := extractContextScopeItemLabel(itemObj)
	lbl = strings.Join(strings.Fields(strings.ReplaceAll(lbl, "\r", " ")), " ")
	if lbl != "" {
		if trig == "" {
			trig = "@"
		}
		if strings.HasPrefix(lbl, trig) || strings.HasPrefix(lbl, "@") || strings.HasPrefix(lbl, "/") {
			token = lbl
		} else {
			token = trig + lbl
		}
	}
	return token, plainText, slashName
}

func joinOrderedItemFragments(parts []string) string {
	var b strings.Builder
	for _, raw := range parts {
		if raw == "" {
			continue
		}
		if b.Len() == 0 {
			b.WriteString(raw)
			continue
		}
		prev := b.String()
		prevLast := prev[len(prev)-1]
		curFirst := raw[0]
		prevIsSpace := prevLast == ' ' || prevLast == '\t' || prevLast == '\n' || prevLast == '\r'
		curIsSpace := curFirst == ' ' || curFirst == '\t' || curFirst == '\n' || curFirst == '\r'
		if !prevIsSpace && !curIsSpace {
			b.WriteByte(' ')
		}
		b.WriteString(raw)
	}
	return strings.TrimSpace(b.String())
}

type sendPayloadFragments struct {
	isJSON            bool
	combinedText      string
	reconstructedText string
	normReconstructed string
	normPlainText     string
	slashNames        map[string]struct{}
	rawScannedSlash   map[string]struct{}
	rawScannedText    string
}

func (f *sendPayloadFragments) hasSlash(cmd string) bool {
	low := strings.ToLower(strings.TrimSpace(cmd))
	if low == "" {
		return false
	}
	if _, ok := f.slashNames[low]; ok {
		return true
	}
	if _, ok := f.rawScannedSlash[low]; ok {
		return true
	}
	return false
}

// extractRawSlashAndTextHints provides truncated-JSON / binary-tolerant extraction for
// oversized SendUserCascadeMessage frames (e.g. >256 KB with inline images or huge skill prompts).
func extractRawSlashAndTextHints(payload []byte) (slashNames map[string]struct{}, normText string) {
	slashNames = make(map[string]struct{})
	for _, marker := range [][]byte{[]byte(`"slashCommand"`), []byte(`"slash_command"`)} {
		offset := 0
		for offset < len(payload) {
			rel := bytes.Index(payload[offset:], marker)
			if rel < 0 {
				break
			}
			pos := offset + rel + len(marker)
			winEnd := pos + 2048
			if winEnd > len(payload) {
				winEnd = len(payload)
			}
			if name := extractJSONStringField(payload[pos:winEnd], "name"); name != "" {
				slashNames[strings.ToLower(strings.TrimLeft(name, "/"))] = struct{}{}
			}
			offset = pos
		}
	}
	// Scan standalone "text":"..." fields (avoiding keys like "modelFacingText") after "items" if present.
	scan := payload
	if idx := bytes.Index(payload, []byte(`"items"`)); idx >= 0 {
		scan = payload[idx:]
	}
	var textParts []string
	needle := []byte(`"text"`)
	offset := 0
	for offset < len(scan) && len(textParts) < 32 {
		rel := bytes.Index(scan[offset:], needle)
		if rel < 0 {
			break
		}
		keyStart := offset + rel
		// Ensure keyStart is not inside a longer identifier.
		if keyStart > 0 && isWordASCII(scan[keyStart-1]) {
			offset = keyStart + len(needle)
			continue
		}
		pos := keyStart + len(needle)
		for pos < len(scan) && (scan[pos] == ' ' || scan[pos] == '\t' || scan[pos] == '\r' || scan[pos] == '\n') {
			pos++
		}
		if pos >= len(scan) || scan[pos] != ':' {
			offset = keyStart + len(needle)
			continue
		}
		pos++
		for pos < len(scan) && (scan[pos] == ' ' || scan[pos] == '\t' || scan[pos] == '\r' || scan[pos] == '\n') {
			pos++
		}
		if pos >= len(scan) || scan[pos] != '"' {
			offset = pos
			continue
		}
		// Decode JSON string literal cleanly up to 512 bytes.
		end := pos + 1
		escaped := false
		maxEnd := pos + 512
		if maxEnd > len(scan) {
			maxEnd = len(scan)
		}
		for end < maxEnd {
			ch := scan[end]
			if escaped {
				escaped = false
				end++
				continue
			}
			if ch == '\\' {
				escaped = true
				end++
				continue
			}
			if ch == '"' {
				var decoded string
				if err := json.Unmarshal(scan[pos:end+1], &decoded); err == nil {
					if strings.TrimSpace(decoded) != "" {
						textParts = append(textParts, decoded)
					}
				}
				break
			}
			end++
		}
		offset = end + 1
	}
	return slashNames, normalizeDraftMatchSpaces(strings.Join(textParts, " "))
}

func extractSendPayloadFragments(payload []byte) sendPayloadFragments {
	out := sendPayloadFragments{
		slashNames: make(map[string]struct{}),
	}
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 {
		return out
	}
	if trimmed[0] == '{' {
		var m map[string]interface{}
		if err := json.Unmarshal(trimmed, &m); err == nil && m != nil {
			// Support both direct ConnectRPC JSON body and Desktop /connect-websocket JSON envelope {"payload": {...}}.
			target := m
			if nested, ok := m["payload"].(map[string]interface{}); ok && len(nested) > 0 {
				target = nested
			} else if inner, ok := m["request"].(map[string]interface{}); ok && len(inner) > 0 {
				target = inner
			}
			hasStructured := false
			for _, k := range []string{"text", "items", "attachments", "mediaAttachmentIds", "media", "slashCommands", "contextItems"} {
				if _, exists := target[k]; exists {
					hasStructured = true
					break
				}
			}
			if hasStructured {
				out.isJSON = true
				var b strings.Builder
				var orderedParts []string
				var plainParts []string

				if scList, ok := target["slashCommands"].([]interface{}); ok {
					for _, rawSC := range scList {
						if name, ok := rawSC.(string); ok {
							clean := strings.TrimLeft(strings.TrimSpace(name), "/")
							if clean != "" {
								out.slashNames[strings.ToLower(clean)] = struct{}{}
								orderedParts = append(orderedParts, "/"+clean)
								b.WriteString("/" + clean)
								b.WriteByte('\n')
							}
						}
					}
				}
				topText, hasTopText := target["text"].(string)
				if hasTopText && topText != "" {
					b.WriteString(topText)
					b.WriteByte('\n')
				}
				items, hasItems := target["items"].([]interface{})
				if hasItems && len(items) > 0 {
					for _, it := range items {
						im, ok := it.(map[string]interface{})
						if !ok {
							continue
						}
						tok, txt, scName := extractSendItemFragment(im)
						if scName != "" {
							out.slashNames[scName] = struct{}{}
						}
						if tok != "" {
							orderedParts = append(orderedParts, tok)
							b.WriteString(tok)
							b.WriteByte('\n')
						}
						if txt != "" {
							orderedParts = append(orderedParts, txt)
							plainParts = append(plainParts, txt)
							b.WriteString(txt)
							b.WriteByte('\n')
						}
					}
				} else if hasTopText && topText != "" {
					orderedParts = append(orderedParts, topText)
					plainParts = append(plainParts, topText)
				}
				if atts, ok := target["attachments"].([]interface{}); ok {
					for _, it := range atts {
						switch v := it.(type) {
						case string:
							b.WriteString(v)
							b.WriteByte('\n')
						case map[string]interface{}:
							if id, ok := v["id"].(string); ok {
								b.WriteString(id)
								b.WriteByte('\n')
							}
						}
					}
				}
				if mids, ok := target["mediaAttachmentIds"].([]interface{}); ok {
					for _, it := range mids {
						if id, ok := it.(string); ok {
							b.WriteString(id)
							b.WriteByte('\n')
						}
					}
				}
				if media, ok := target["media"].([]interface{}); ok {
					for _, it := range media {
						if mm, ok := it.(map[string]interface{}); ok {
							if id, ok := mm["attachmentId"].(string); ok && id != "" {
								b.WriteString(id)
								b.WriteByte('\n')
							}
						}
					}
				}
				out.reconstructedText = joinOrderedItemFragments(orderedParts)
				if out.reconstructedText != "" {
					b.WriteString(out.reconstructedText)
					b.WriteByte('\n')
				}
				out.combinedText = b.String()
				out.normReconstructed = normalizeDraftMatchSpaces(out.reconstructedText)
				out.normPlainText = normalizeDraftMatchSpaces(strings.Join(plainParts, " "))
				return out
			}
		}
	}
	// Truncated JSON or binary fallback
	out.rawScannedSlash, out.rawScannedText = extractRawSlashAndTextHints(payload)
	return out
}

func extractTextAndIDsFromJSONPayload(payload []byte) (string, bool) {
	frag := extractSendPayloadFragments(payload)
	if !frag.isJSON {
		return "", false
	}
	return frag.combinedText, true
}

func stripMentionTokensForMatch(text string) (labels []string, normRest string) {
	fields := strings.Fields(strings.ReplaceAll(text, "\r\n", "\n"))
	var rest []string
	for _, f := range fields {
		if strings.HasPrefix(f, "@") && len(f) > 1 {
			lbl := strings.TrimLeft(f, "@")
			if hashIdx := strings.IndexByte(lbl, '#'); hashIdx > 0 {
				lbl = lbl[:hashIdx]
			}
			lbl = strings.TrimRight(lbl, ",.:;!?)]}")
			if len(lbl) >= 2 {
				labels = append(labels, lbl)
			}
			continue
		}
		rest = append(rest, f)
	}
	return labels, strings.Join(rest, " ")
}

func hashInlineBase64MediaSHA256(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(s), "data:") {
		if comma := strings.IndexByte(s, ','); comma >= 0 {
			s = strings.TrimSpace(s[comma+1:])
		}
	}
	if s == "" {
		return "", false
	}
	// Strip ASCII whitespace only when present so clean single-line base64 stays zero-copy.
	if strings.ContainsAny(s, "\r\n \t") {
		var b strings.Builder
		b.Grow(len(s))
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '\r', '\n', ' ', '\t':
				continue
			default:
				b.WriteByte(s[i])
			}
		}
		s = b.String()
	}
	if s == "" {
		return "", false
	}
	enc := base64.StdEncoding
	if len(s)%4 != 0 && !strings.HasSuffix(s, "=") {
		enc = base64.RawStdEncoding
	}
	h := sha256.New()
	n, err := io.Copy(h, base64.NewDecoder(enc, strings.NewReader(s)))
	if err != nil || n == 0 {
		return "", false
	}
	return hex.EncodeToString(h.Sum(nil)), true
}

// extractInlineMediaFingerprintsFromJSONPayload hashes inline image payloads in
// SendUserCascadeMessage (media[].inlineData / images[].base64Data) without materializing
// decoded byte buffers, returning full SHA-256 hex digests and their canonical 16-hex attachment IDs.
func extractInlineMediaFingerprintsFromJSONPayload(payload []byte) (shaSet map[string]struct{}, derivedAttIDs []string) {
	if len(payload) == 0 {
		return nil, nil
	}
	if !bytes.Contains(payload, []byte("inlineData")) && !bytes.Contains(payload, []byte("base64Data")) {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, nil
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(trimmed, &raw); err != nil || raw == nil {
		return nil, nil
	}
	target := raw
	if nested, ok := raw["payload"].(map[string]interface{}); ok && len(nested) > 0 {
		target = nested
	} else if inner, ok := raw["request"].(map[string]interface{}); ok && len(inner) > 0 {
		target = inner
	}

	seenIDs := make(map[string]struct{})
	scanField := func(listKey, dataKey string) {
		items, ok := target[listKey].([]interface{})
		if !ok || len(items) == 0 {
			return
		}
		for _, item := range items {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			b64, _ := m[dataKey].(string)
			if b64 == "" {
				continue
			}
			shaHex, ok := hashInlineBase64MediaSHA256(b64)
			if !ok {
				continue
			}
			if shaSet == nil {
				shaSet = make(map[string]struct{})
			}
			shaSet[shaHex] = struct{}{}
			if len(shaHex) >= attachmentIDLen {
				attID := shaHex[:attachmentIDLen]
				if _, dup := seenIDs[attID]; !dup {
					seenIDs[attID] = struct{}{}
					derivedAttIDs = append(derivedAttIDs, attID)
				}
			}
		}
	}
	scanField("media", "inlineData")
	scanField("images", "base64Data")
	return shaSet, derivedAttIDs
}

func draftMatchesInlineMediaSHAs(d *RoamingDraft, shaSet map[string]struct{}) bool {
	if d == nil || d.Deleted || len(shaSet) == 0 || len(d.Attachments) == 0 {
		return false
	}
	for _, a := range d.Attachments {
		if sha := strings.ToLower(strings.TrimSpace(a.SHA256)); sha != "" {
			if _, ok := shaSet[sha]; ok {
				return true
			}
		}
		if id := strings.ToLower(strings.TrimSpace(a.AttachmentID)); len(id) == attachmentIDLen {
			for sha := range shaSet {
				if strings.HasPrefix(sha, id) {
					return true
				}
			}
		}
	}
	return false
}

func draftMatchesBinaryPayload(d *RoamingDraft, payload []byte) bool {
	return draftMatchesBinaryPayloadWithMediaSHAs(d, payload, nil)
}

func draftMatchesBinaryPayloadWithMediaSHAs(d *RoamingDraft, payload []byte, inlineMediaSHAs map[string]struct{}) bool {
	if d == nil || d.Deleted || len(payload) == 0 {
		return false
	}
	if draftMatchesInlineMediaSHAs(d, inlineMediaSHAs) {
		return true
	}
	frag := extractSendPayloadFragments(payload)
	trimmed := strings.TrimSpace(d.Text)
	if trimmed != "" {
		cmd, rawRest, isSlash := extractLeadingSlashCommand(trimmed)
		rest := strings.TrimSpace(rawRest)
		isBareSlash := isSlash && rest == ""

		if isBareSlash {
			// Pure slash-command draft (e.g. "/release"): require exact command match with NO extra
			// argument prose (ignoring any gateway-appended attachment block) so "/release 6.3.1"
			// never falsely clears a bare "/release" draft.
			if frag.isJSON {
				cleanPlain := frag.normPlainText
				if idx := strings.Index(cleanPlain, attachmentHeader); idx >= 0 {
					cleanPlain = strings.TrimSpace(cleanPlain[:idx])
				}
				cleanRecon := frag.normReconstructed
				if idx := strings.Index(cleanRecon, attachmentHeader); idx >= 0 {
					cleanRecon = strings.TrimSpace(cleanRecon[:idx])
				}
				if strings.EqualFold(cleanRecon, "/"+cmd) {
					return true
				}
				if frag.hasSlash(cmd) && cleanPlain == "" && len(frag.slashNames) == 1 {
					return true
				}
			} else if frag.hasSlash(cmd) && frag.rawScannedText == "" {
				return true
			}
		} else {
			needle := utf8Prefix(trimmed, 128)
			if len(needle) > 0 {
				if bytes.Contains(payload, []byte(needle)) {
					return true
				}
				if frag.isJSON && strings.Contains(frag.combinedText, needle) {
					return true
				}
				normNeedle := normalizeDraftMatchSpaces(needle)
				if normNeedle != "" && frag.normReconstructed != "" && strings.Contains(frag.normReconstructed, normNeedle) {
					return true
				}
			}

			// Structured slash-command matching with arguments (e.g. draft "/release 6.3.1" vs payload
			// items=[{item:{slashCommand:{info:{name:"release"}}}}, {text:" 6.3.1"}]),
			// covering full JSON, truncated >256KB JSON, and binary protobuf frames.
			if isSlash {
				hasCmd := frag.hasSlash(cmd)
				if !hasCmd && !frag.isJSON {
					// Binary protobuf fallback: command name bytes appear in payload alongside rest text.
					hasCmd = bytes.Contains(bytes.ToLower(payload), []byte(cmd))
				}
				if hasCmd {
					restNeedle := utf8Prefix(rest, 128)
					normRest := normalizeDraftMatchSpaces(restNeedle)
					if normRest != "" {
						if frag.normPlainText != "" && strings.Contains(frag.normPlainText, normRest) {
							return true
						}
						if frag.normReconstructed != "" && strings.Contains(frag.normReconstructed, normRest) {
							return true
						}
						if frag.rawScannedText != "" && strings.Contains(frag.rawScannedText, normRest) {
							return true
						}
						if len(restNeedle) > 0 && bytes.Contains(payload, []byte(restNeedle)) {
							return true
						}
					}
				}
			}

			// Context mention fallback (e.g. "@file.swift#10-20 fix the race" on truncated JSON or minor label diffs):
			// require BOTH at least one mention label present in payload AND matching non-mention prose (>=6 bytes).
			if strings.Contains(trimmed, "@") {
				labels, normRest := stripMentionTokensForMatch(trimmed)
				if len(labels) > 0 && len(normRest) >= 6 {
					restNeedle := utf8Prefix(normRest, 128)
					restMatched := (frag.normPlainText != "" && strings.Contains(frag.normPlainText, restNeedle)) ||
						(frag.rawScannedText != "" && strings.Contains(frag.rawScannedText, restNeedle)) ||
						bytes.Contains(payload, []byte(restNeedle))
					if restMatched {
						for _, lbl := range labels {
							if bytes.Contains(payload, []byte(lbl)) || (frag.normReconstructed != "" && strings.Contains(frag.normReconstructed, lbl)) {
								return true
							}
						}
					}
				}
			}
		}
	}
	for _, a := range d.Attachments {
		if id := strings.TrimSpace(a.AttachmentID); id != "" {
			if bytes.Contains(payload, []byte(id)) || (frag.isJSON && strings.Contains(frag.combinedText, id)) {
				return true
			}
		}
		if fn := strings.TrimSpace(a.Filename); len(fn) >= 4 {
			if bytes.Contains(payload, []byte(fn)) || (frag.isJSON && strings.Contains(frag.combinedText, fn)) {
				return true
			}
		}
	}
	return false
}

func cachedFirstUserTextForCascade(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	defaultTrajCache.trajCacheMu.RLock()
	entry := defaultTrajCache.trajCache[cascadeID]
	defaultTrajCache.trajCacheMu.RUnlock()
	if entry == nil || entry.data == nil {
		return ""
	}
	for _, st := range entry.data.Trajectory.Steps {
		if st.UserInput == nil {
			continue
		}
		if t := strings.TrimSpace(st.UserInput.UserResponse); t != "" {
			return t
		}
		for _, it := range st.UserInput.Items {
			if t := strings.TrimSpace(it.Text); t != "" {
				return t
			}
		}
	}
	return ""
}

func normalizeSortedAttachmentIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if clean == "" {
			continue
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	sort.Strings(out)
	return out
}

func extractSentFingerprintFromJSONPayload(payload []byte) (text string, attIDs []string, ok bool) {
	trimmed := bytes.TrimSpace(payload)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return "", nil, false
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(trimmed, &raw); err != nil || raw == nil {
		return "", nil, false
	}
	target := raw
	if nested, okP := raw["payload"].(map[string]interface{}); okP && len(nested) > 0 {
		target = nested
	} else if inner, okInner := raw["request"].(map[string]interface{}); okInner && len(inner) > 0 {
		target = inner
	}
	var itemOrderedParts []string
	if scList, okSC := target["slashCommands"].([]interface{}); okSC {
		for _, rawSC := range scList {
			if name, okS := rawSC.(string); okS {
				clean := strings.TrimLeft(strings.TrimSpace(name), "/")
				if clean != "" {
					itemOrderedParts = append(itemOrderedParts, "/"+clean)
				}
			}
		}
	}
	hasStructuredItems := false
	if items, okI := target["items"].([]interface{}); okI && len(items) > 0 {
		for _, it := range items {
			im, okM := it.(map[string]interface{})
			if !okM {
				continue
			}
			tok, txt, _ := extractSendItemFragment(im)
			if tok != "" {
				hasStructuredItems = true
				itemOrderedParts = append(itemOrderedParts, tok)
			}
			if txt != "" {
				itemOrderedParts = append(itemOrderedParts, txt)
			}
		}
	}
	var textParts []string
	if hasStructuredItems {
		if joinedItems := joinOrderedItemFragments(itemOrderedParts); joinedItems != "" {
			textParts = append(textParts, joinedItems)
		}
	} else {
		if t, okT := target["text"].(string); okT && strings.TrimSpace(t) != "" {
			textParts = append(textParts, strings.TrimSpace(t))
		}
		for _, p := range itemOrderedParts {
			trimmedText := strings.TrimSpace(p)
			if trimmedText == "" {
				continue
			}
			if len(textParts) == 0 || textParts[0] != trimmedText {
				textParts = append(textParts, trimmedText)
			}
		}
	}
	seenID := make(map[string]struct{})
	addID := func(rawID string) {
		clean := strings.ToLower(strings.TrimSpace(rawID))
		if attachmentIDPattern.MatchString(clean) {
			if _, dup := seenID[clean]; !dup {
				seenID[clean] = struct{}{}
				attIDs = append(attIDs, clean)
			}
		}
	}
	if atts, okA := target["attachments"].([]interface{}); okA {
		for _, it := range atts {
			switch v := it.(type) {
			case string:
				addID(v)
			case map[string]interface{}:
				if id, okID := v["id"].(string); okID {
					addID(id)
				}
			}
		}
	}
	if mids, okM := target["mediaAttachmentIds"].([]interface{}); okM {
		for _, it := range mids {
			if id, okID := it.(string); okID {
				addID(id)
			}
		}
	}
	if media, okM := target["media"].([]interface{}); okM {
		for _, it := range media {
			if mm, okMM := it.(map[string]interface{}); okMM {
				if id, okID := mm["attachmentId"].(string); okID {
					addID(id)
				}
			}
		}
	}
	joined := strings.TrimSpace(strings.Join(textParts, "\n"))
	for _, id := range extractAttachmentIDsFromText(joined) {
		addID(id)
	}
	if idx := strings.LastIndex(joined, attachmentHeader); idx >= 0 {
		joined = strings.TrimSpace(joined[:idx])
	}
	sort.Strings(attIDs)
	return joined, attIDs, true
}

func isNonDraftSystemCommandPayload(payloadSentText string, payloadSentAttIDs, hydratedMediaIDs []string) bool {
	if len(payloadSentAttIDs) > 0 || len(hydratedMediaIDs) > 0 {
		return false
	}
	t := strings.TrimSpace(payloadSentText)
	return t == "" || strings.EqualFold(t, "/compact")
}

func markDraftSentInternal(p *Proxy, cascadeID string, payload []byte, hydratedMediaIDs []string, extraScopeKeys ...string) {
	cid := strings.TrimSpace(cascadeID)
	keySet := make(map[string]struct{})
	explicitKeySet := make(map[string]struct{})
	var keys []string
	addKey := func(k string) {
		if _, dup := keySet[k]; dup {
			return
		}
		keySet[k] = struct{}{}
		keys = append(keys, k)
	}
	if cid != "" {
		addKey("conv:" + cid)
	}
	for _, raw := range extraScopeKeys {
		if norm, ok := normalizeDraftScopeKey(raw); ok {
			explicitKeySet[norm] = struct{}{}
			addKey(norm)
		}
	}
	if len(keys) == 0 {
		return
	}

	var changed []*RoamingDraft
	var sentAttachmentIDs []string
	nowMs := time.Now().UnixMilli()
	cachedUserText := ""
	if len(payload) == 0 && cid != "" {
		cachedUserText = cachedFirstUserTextForCascade(cid)
	}
	_, hasStructuredPayload := extractTextAndIDsFromJSONPayload(payload)
	payloadSentText, payloadSentAttIDs, _ := extractSentFingerprintFromJSONPayload(payload)
	inlineMediaSHAs, inlineDerivedAttIDs := extractInlineMediaFingerprintsFromJSONPayload(payload)

	draftsMu.Lock()
	ensureDraftsLoadedLocked()

	// Match active new:home / new:project:* drafts whose content corresponds to this sent message
	// so home-composer sends never leave ghost drafts behind on other devices.
	for scopeKey, d := range draftsStore {
		if d == nil || d.Deleted {
			continue
		}
		if scopeKey != "new:home" && !strings.HasPrefix(scopeKey, "new:project:") {
			continue
		}
		if _, already := keySet[scopeKey]; already {
			continue
		}
		matched := false
		if len(payload) > 0 && draftMatchesBinaryPayloadWithMediaSHAs(d, payload, inlineMediaSHAs) {
			matched = true
		} else if cid != "" && (strings.TrimSpace(d.Title) == cid || strings.Contains(d.WorkspaceURI, cid)) {
			matched = true
		} else if cachedUserText != "" {
			if dt := strings.TrimSpace(d.Text); dt != "" && (dt == cachedUserText || strings.Contains(cachedUserText, utf8Prefix(dt, 128))) {
				matched = true
			}
		}
		if matched {
			addKey(scopeKey)
		}
	}

	for _, key := range keys {
		existing := draftsStore[key]
		if existing != nil && existing.Deleted && existing.DeletedReason == "sent" {
			continue
		}
		_, isExplicitScope := explicitKeySet[key]
		// Do not manufacture a phantom "sent" tombstone on an empty or already-cleared conv:* scope
		// when a non-draft command (e.g. /compact or Proceed with empty text & attachments) completes;
		// otherwise a user typing a fresh message right after /compact gets wiped by superseded_by_sent.
		if strings.HasPrefix(key, "conv:") && !isExplicitScope && (existing == nil || existing.Deleted) {
			if hasStructuredPayload && len(inlineMediaSHAs) == 0 && isNonDraftSystemCommandPayload(payloadSentText, payloadSentAttIDs, hydratedMediaIDs) {
				continue
			}
		}
		// Protect a brand-new composer draft that the user started typing while a prior slow send
		// was still in flight: when the sent payload is structured JSON and the stored conv:<cid>
		// draft has diverged non-empty content that does not match the just-sent payload, keep the
		// user's new draft intact instead of wiping it.
		if hasStructuredPayload &&
			strings.HasPrefix(key, "conv:") && existing != nil && !existing.Deleted {
			hasExistingContent := strings.TrimSpace(existing.Text) != "" || len(existing.Attachments) > 0
			matchedHydratedMedia := draftMatchesAttachmentIDList(existing, hydratedMediaIDs)
			if hasExistingContent && !matchedHydratedMedia && !draftMatchesBinaryPayloadWithMediaSHAs(existing, payload, inlineMediaSHAs) {
				slog.Info("[Drafts] preserving newer diverged draft on slow send completion", "scope", key, "rev", existing.Rev)
				continue
			}
		}
		var tombSentText string
		var tombSentAttIDs []string
		if existing != nil && !existing.Deleted {
			tombSentText = strings.TrimSpace(existing.Text)
			tombSentAttIDs = attachmentIDsFromDraft(existing)
			sentAttachmentIDs = append(sentAttachmentIDs, tombSentAttIDs...)
		}
		if tombSentText == "" && payloadSentText != "" {
			tombSentText = payloadSentText
		}
		if len(tombSentAttIDs) == 0 && len(payloadSentAttIDs) > 0 {
			tombSentAttIDs = append(tombSentAttIDs, payloadSentAttIDs...)
		}
		if len(hydratedMediaIDs) > 0 {
			tombSentAttIDs = append(tombSentAttIDs, hydratedMediaIDs...)
		}
		if len(tombSentAttIDs) == 0 && len(inlineDerivedAttIDs) > 0 {
			tombSentAttIDs = append(tombSentAttIDs, inlineDerivedAttIDs...)
		}
		tombSentAttIDs = normalizeSortedAttachmentIDs(tombSentAttIDs)
		var tombSentHash string
		if tombSentText != "" {
			tombSentHash = hashDraftText(tombSentText)
		}
		var nextRev uint64 = 1
		if existing != nil {
			nextRev = existing.Rev + 1
		}
		draftsGlobalRev++
		tomb := &RoamingDraft{
			ScopeKey:             key,
			Rev:                  nextRev,
			GlobalRev:            draftsGlobalRev,
			Text:                 "",
			TextHash:             hashDraftText(""),
			UpdatedAtMs:          nowMs,
			UpdatedByDeviceID:    "gateway",
			UpdatedByDeviceLabel: "Gateway",
			Deleted:              true,
			DeletedReason:        "sent",
			SentTextHash:         tombSentHash,
			SentAttachmentIDs:    tombSentAttIDs,
		}
		draftsStore[key] = tomb
		for ck := range draftsInFlightSends {
			if ck.scope == key && (existing == nil || ck.rev <= existing.Rev) {
				delete(draftsInFlightSends, ck)
			}
		}
		changed = append(changed, cloneDraft(tomb))
	}
	var pw pendingDraftsWrite
	if len(changed) > 0 {
		pw = prepareDraftsPersistLocked()
	}
	draftsMu.Unlock()
	if len(changed) > 0 {
		if err := commitDraftsPersist(pw); err != nil {
			slog.Warn("[Drafts] failed to persist sent tombstone", "err", err)
		}
	}

	if len(sentAttachmentIDs) > 0 {
		MarkAttachmentsSent(sentAttachmentIDs)
	}
	for _, d := range changed {
		slog.Info("[Drafts] sent tombstone", "scope", d.ScopeKey, "rev", d.Rev, "globalRev", d.GlobalRev)
		emitDraftChange(p, d)
	}
}

func draftMatchesAttachmentIDList(d *RoamingDraft, ids []string) bool {
	if d == nil || d.Deleted || len(ids) == 0 || len(d.Attachments) == 0 {
		return false
	}
	idSet := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if clean := strings.ToLower(strings.TrimSpace(id)); clean != "" {
			idSet[clean] = struct{}{}
		}
	}
	for _, a := range d.Attachments {
		if clean := strings.ToLower(strings.TrimSpace(a.AttachmentID)); clean != "" {
			if _, ok := idSet[clean]; ok {
				return true
			}
		}
	}
	return false
}

// HydrateCloudDraftForSend is exported for Hub remote-node forwarding before SendUserCascadeMessage
// and claims a short-lived in-flight send lock for (scopeKey, rev) so concurrent duplicate sends
// are rejected with ErrCloudDraftInFlight. Callers must always defer the returned release callback.
func HydrateCloudDraftForSend(rawMap map[string]interface{}, cascadeID, explicitScopeKey string) (hydrated bool, stripped bool, release func(), err error) {
	return hydrateCloudDraftForSend(rawMap, cascadeID, explicitScopeKey)
}

// hydrateCloudDraftForSend resolves a lightweight client send (`useCloudDraft: true` + `draftScopeKey`
// + optional `draftRev`) directly from the gateway's stored RoamingDraft so mobile/web clients do not
// re-transmit already-synced draft text or attachments on Send. Gateway-only fields (`useCloudDraft`,
// `draftRev`) are always stripped before upstream forwarding.
func hydrateCloudDraftForSend(rawMap map[string]interface{}, cascadeID, explicitScopeKey string) (hydrated bool, stripped bool, release func(), err error) {
	noopRelease := func() {}
	rawUse, hasUse := rawMap["useCloudDraft"]
	_, hasRev := rawMap["draftRev"]
	if hasUse {
		delete(rawMap, "useCloudDraft")
		stripped = true
	}
	var expectedRev uint64
	if hasRev {
		switch v := rawMap["draftRev"].(type) {
		case float64:
			if v > 0 {
				expectedRev = uint64(v)
			}
		case int:
			if v > 0 {
				expectedRev = uint64(v)
			}
		case int64:
			if v > 0 {
				expectedRev = uint64(v)
			}
		case uint64:
			expectedRev = v
		case string:
			if parsed, perr := strconv.ParseUint(strings.TrimSpace(v), 10, 64); perr == nil {
				expectedRev = parsed
			}
		}
		delete(rawMap, "draftRev")
		stripped = true
	}

	useCloud, _ := rawUse.(bool)
	if !useCloud {
		return false, stripped, noopRelease, nil
	}

	scopeCandidate := strings.TrimSpace(explicitScopeKey)
	if scopeCandidate == "" && strings.TrimSpace(cascadeID) != "" {
		scopeCandidate = "conv:" + strings.TrimSpace(cascadeID)
	}
	normScope, ok := normalizeDraftScopeKey(scopeCandidate)
	if !ok {
		return false, true, noopRelease, fmt.Errorf("invalid cloud draft scopeKey: %q", scopeCandidate)
	}
	// Prevent cross-conversation draft hydration if a stale conv:<other> scope key arrives on a different cascade.
	if strings.HasPrefix(normScope, "conv:") && strings.TrimSpace(cascadeID) != "" {
		wantScope := "conv:" + strings.TrimSpace(cascadeID)
		if normScope != wantScope {
			return false, true, noopRelease, fmt.Errorf("cloud draft scopeKey %q does not match target cascadeId %q", normScope, strings.TrimSpace(cascadeID))
		}
	}

	now := time.Now()
	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	for ck, claim := range draftsInFlightSends {
		if now.Sub(claim.claimedAt) > cloudDraftInFlightTTL {
			delete(draftsInFlightSends, ck)
		}
	}
	d := cloneDraft(draftsStore[normScope])
	if d == nil || d.Deleted {
		draftsMu.Unlock()
		return false, true, noopRelease, fmt.Errorf("cloud draft %q not found or already sent", normScope)
	}
	if expectedRev > 0 && d.Rev != expectedRev {
		draftsMu.Unlock()
		return false, true, noopRelease, fmt.Errorf("cloud draft %q rev mismatch (server=%d, expected=%d)", normScope, d.Rev, expectedRev)
	}
	claimKey := cloudDraftClaimKey{scope: normScope, rev: d.Rev}
	if existingClaim, busy := draftsInFlightSends[claimKey]; busy && now.Sub(existingClaim.claimedAt) <= cloudDraftInFlightTTL {
		draftsMu.Unlock()
		return false, true, noopRelease, fmt.Errorf("%w: %q rev=%d", ErrCloudDraftInFlight, normScope, d.Rev)
	}
	draftsInFlightSeq++
	claimToken := draftsInFlightSeq
	draftsInFlightSends[claimKey] = cloudDraftSendClaim{token: claimToken, claimedAt: now}
	draftsMu.Unlock()

	var releaseOnce sync.Once
	release = func() {
		releaseOnce.Do(func() {
			draftsMu.Lock()
			if cur, exists := draftsInFlightSends[claimKey]; exists && cur.token == claimToken {
				delete(draftsInFlightSends, claimKey)
			}
			draftsMu.Unlock()
		})
	}

	// Hydrate text into rawMap when the caller did not override text/items.
	existingText, _ := rawMap["text"].(string)
	hasExistingText := strings.TrimSpace(existingText) != ""
	hasExistingItems := false
	if items, ok := rawMap["items"].([]interface{}); ok && len(items) > 0 {
		for _, it := range items {
			if im, ok := it.(map[string]interface{}); ok {
				if t, _ := im["text"].(string); strings.TrimSpace(t) != "" {
					hasExistingItems = true
					break
				}
			}
		}
	}
	if !hasExistingText && !hasExistingItems && strings.TrimSpace(d.Text) != "" {
		rawMap["text"] = d.Text
		if existingItems, ok := rawMap["items"].([]interface{}); ok && len(existingItems) > 0 {
			// Prepend text before any slash/context items supplied by the client.
			rawMap["items"] = append([]interface{}{map[string]interface{}{"text": d.Text}}, existingItems...)
		} else {
			rawMap["items"] = []interface{}{map[string]interface{}{"text": d.Text}}
		}
	}

	// Hydrate synced draft attachments into mediaAttachmentIds (images) and attachments (files/videos/audio).
	removedSet := make(map[string]struct{}, len(d.RemovedAttachmentIDs))
	for _, rid := range d.RemovedAttachmentIDs {
		if clean := strings.ToLower(strings.TrimSpace(rid)); clean != "" {
			removedSet[clean] = struct{}{}
		}
	}

	var mediaIDs []interface{}
	seenMedia := make(map[string]struct{})
	if existing, ok := rawMap["mediaAttachmentIds"].([]interface{}); ok {
		for _, it := range existing {
			id := ""
			switch v := it.(type) {
			case string:
				id = v
			case map[string]interface{}:
				id, _ = v["id"].(string)
				if id == "" {
					id, _ = v["attachmentId"].(string)
				}
			}
			clean := strings.ToLower(strings.TrimSpace(id))
			if clean != "" {
				seenMedia[clean] = struct{}{}
				mediaIDs = append(mediaIDs, clean)
			}
		}
	}

	var fileRefs []interface{}
	seenFiles := make(map[string]struct{})
	if existing, ok := rawMap["attachments"].([]interface{}); ok {
		for _, it := range existing {
			id := ""
			switch v := it.(type) {
			case string:
				id = v
			case map[string]interface{}:
				id, _ = v["id"].(string)
			}
			clean := strings.ToLower(strings.TrimSpace(id))
			if clean != "" {
				seenFiles[clean] = struct{}{}
				fileRefs = append(fileRefs, it)
			}
		}
	}

	for _, a := range d.Attachments {
		id := strings.ToLower(strings.TrimSpace(a.AttachmentID))
		if id == "" {
			continue
		}
		if _, removed := removedSet[id]; removed {
			continue
		}
		isImage := strings.EqualFold(a.Kind, "image") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.MimeType)), "image/")
		if isImage {
			if _, dup := seenMedia[id]; dup {
				continue
			}
			if len(mediaIDs) < maxAttachmentsPerMsg {
				seenMedia[id] = struct{}{}
				mediaIDs = append(mediaIDs, id)
			}
		} else {
			if _, dup := seenFiles[id]; dup {
				continue
			}
			if len(fileRefs) < maxAttachmentsPerMsg {
				seenFiles[id] = struct{}{}
				fileRefs = append(fileRefs, map[string]interface{}{"id": id})
			}
		}
	}
	if len(mediaIDs) > 0 {
		rawMap["mediaAttachmentIds"] = mediaIDs
	}
	if len(fileRefs) > 0 {
		rawMap["attachments"] = fileRefs
	}

	// Ensure hydrated payload is non-empty (has text, attachments, media, slash commands, or context items).
	hasContent := strings.TrimSpace(d.Text) != "" || len(mediaIDs) > 0 || len(fileRefs) > 0 || hasExistingText || hasExistingItems
	if !hasContent {
		if m, ok := rawMap["media"].([]interface{}); ok && len(m) > 0 {
			hasContent = true
		}
		if sc, ok := rawMap["slashCommands"].([]interface{}); ok && len(sc) > 0 {
			hasContent = true
		}
		if ci, ok := rawMap["contextItems"].([]interface{}); ok && len(ci) > 0 {
			hasContent = true
		}
		if items, ok := rawMap["items"].([]interface{}); ok && len(items) > 0 {
			hasContent = true
		}
	}
	if !hasContent {
		release()
		return false, true, noopRelease, fmt.Errorf("cloud draft %q is empty", normScope)
	}
	return true, true, release, nil
}

// HandleDrafts serves GET, PUT, POST, and DELETE /gateway/drafts.
func (p *Proxy) HandleDrafts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p.handleDraftsGet(w, r)
	case http.MethodPut, http.MethodPost:
		p.handleDraftsPut(w, r)
	case http.MethodDelete:
		p.handleDraftsDelete(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func projectDisplayName(prj ProjectItem) string {
	if alias := strings.TrimSpace(prj.Alias); alias != "" {
		return alias
	}
	return strings.TrimSpace(prj.Name)
}

func isPlaceholderWorkspaceName(raw string) bool {
	s := strings.TrimSpace(raw)
	return s == "" || strings.EqualFold(s, "chat") || strings.EqualFold(s, "outside-of-project")
}

func (p *Proxy) resolveDraftProjectMetadata(scopeKey string, allowUpstreamFetch bool) (uri string, name string) {
	if p == nil || !strings.HasPrefix(scopeKey, "new:project:") {
		return "", ""
	}
	pid := strings.TrimSpace(strings.TrimPrefix(scopeKey, "new:project:"))
	if pid == "" || pid == "outside-of-project" {
		return "", ""
	}
	matchProjects := func(list []ProjectItem) (string, string, bool) {
		for _, prj := range list {
			if prj.ID != "" && prj.ID == pid {
				return strings.TrimSpace(prj.URI), projectDisplayName(prj), true
			}
		}
		for _, prj := range list {
			if (prj.URI != "" && prj.URI == pid) || (prj.Path != "" && prj.Path == pid) || (prj.Name != "" && prj.Name == pid) || (prj.Alias != "" && prj.Alias == pid) {
				return strings.TrimSpace(prj.URI), projectDisplayName(prj), true
			}
		}
		return "", "", false
	}

	p.projectsCacheMu.RLock()
	cached := p.cachedProjectsList
	p.projectsCacheMu.RUnlock()
	if u, n, ok := matchProjects(cached); ok {
		return u, n
	}
	if !allowUpstreamFetch {
		return "", ""
	}
	p.mu.RLock()
	hasUpstream := p.activePort > 0
	p.mu.RUnlock()
	if !hasUpstream {
		return "", ""
	}
	if all, err := p.GetAllProjects(); err == nil && len(all) > 0 {
		if u, n, ok := matchProjects(all); ok {
			return u, n
		}
	}
	return "", ""
}

func (p *Proxy) lookupCachedConversationDraftMeta(cascadeID string) (uri string, name string, title string) {
	cid := strings.TrimSpace(cascadeID)
	if p == nil || cid == "" {
		return "", "", ""
	}
	var raw json.RawMessage
	p.enrichedList.perIDMu.RLock()
	if len(p.enrichedList.perIDEntries) > 0 {
		for _, variant := range []string{"desktop", "api", "api-active"} {
			if entry := p.enrichedList.perIDEntries[perIDCacheMapKey(variant, cid)]; entry != nil && len(entry.marshaled) > 0 {
				raw = entry.marshaled
				break
			}
		}
	}
	p.enrichedList.perIDMu.RUnlock()
	if len(raw) == 0 {
		return "", "", ""
	}
	var item struct {
		Summary       string `json:"summary"`
		WorkspaceName string `json:"workspaceName"`
		Annotations   struct {
			Title     string `json:"title"`
			ProjectID string `json:"projectId"`
		} `json:"annotations"`
		TrajectoryMetadata struct {
			ProjectID     string   `json:"projectId"`
			WorkspaceUris []string `json:"workspaceUris"`
		} `json:"trajectoryMetadata"`
		Workspaces []struct {
			WorkspaceFolderAbsoluteUri string `json:"workspaceFolderAbsoluteUri"`
			GitRootAbsoluteUri         string `json:"gitRootAbsoluteUri"`
		} `json:"workspaces"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		return "", "", ""
	}
	title = strings.TrimSpace(item.Annotations.Title)
	if title == "" {
		title = strings.TrimSpace(item.Summary)
	}
	annPID := strings.TrimSpace(item.Annotations.ProjectID)
	if annPID == "outside-of-project" {
		return "", "", title
	}
	pid := annPID
	if pid == "" {
		pid = strings.TrimSpace(item.TrajectoryMetadata.ProjectID)
	}
	if pid == "outside-of-project" {
		return "", "", title
	}
	for _, u := range item.TrajectoryMetadata.WorkspaceUris {
		if clean := strings.TrimSpace(u); clean != "" {
			uri = clean
			break
		}
	}
	if uri == "" {
		for _, ws := range item.Workspaces {
			if clean := strings.TrimSpace(ws.WorkspaceFolderAbsoluteUri); clean != "" {
				uri = clean
				break
			}
			if clean := strings.TrimSpace(ws.GitRootAbsoluteUri); clean != "" {
				uri = clean
				break
			}
		}
	}
	if !isPlaceholderWorkspaceName(item.WorkspaceName) {
		name = strings.TrimSpace(item.WorkspaceName)
	}
	if pid != "" && (name == "" || uri == "") {
		resolvedURI, resolvedName := p.resolveDraftProjectMetadata("new:project:"+pid, false)
		if uri == "" && resolvedURI != "" {
			uri = resolvedURI
		}
		if name == "" && !isPlaceholderWorkspaceName(resolvedName) {
			name = strings.TrimSpace(resolvedName)
		}
	}
	return uri, name, title
}

func (p *Proxy) enrichDraftProjectMetadata(d *RoamingDraft, allowUpstreamFetch bool) {
	if d == nil || d.Deleted {
		return
	}
	if strings.HasPrefix(d.ScopeKey, "new:project:") {
		if strings.TrimSpace(d.WorkspaceURI) != "" && !isPlaceholderWorkspaceName(d.WorkspaceName) {
			return
		}
		uri, name := p.resolveDraftProjectMetadata(d.ScopeKey, allowUpstreamFetch)
		if strings.TrimSpace(d.WorkspaceURI) == "" && uri != "" {
			d.WorkspaceURI = uri
		}
		if isPlaceholderWorkspaceName(d.WorkspaceName) && !isPlaceholderWorkspaceName(name) {
			d.WorkspaceName = name
		}
		return
	}
	if strings.HasPrefix(d.ScopeKey, "conv:") {
		needURI := strings.TrimSpace(d.WorkspaceURI) == ""
		needName := isPlaceholderWorkspaceName(d.WorkspaceName)
		needTitle := strings.TrimSpace(d.Title) == ""
		if !needURI && !needName && !needTitle {
			return
		}
		uri, name, title := p.lookupCachedConversationDraftMeta(strings.TrimPrefix(d.ScopeKey, "conv:"))
		if needURI && uri != "" {
			d.WorkspaceURI = uri
		}
		if needName && !isPlaceholderWorkspaceName(name) {
			d.WorkspaceName = name
		}
		if needTitle && title != "" {
			d.Title = title
		}
	}
}

func (p *Proxy) handleDraftsGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scopeParam := strings.TrimSpace(q.Get("scopeKey"))
	sinceRevStr := strings.TrimSpace(q.Get("sinceRev"))
	includeDeleted := q.Get("includeDeleted") == "1" || q.Get("includeDeleted") == "true"

	var sinceRev uint64
	hasSinceRev := false
	if sinceRevStr != "" {
		if parsed, err := strconv.ParseUint(sinceRevStr, 10, 64); err == nil {
			sinceRev = parsed
			hasSinceRev = true
		}
	}

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	gRev := draftsGlobalRev

	if scopeParam != "" {
		normKey, ok := normalizeDraftScopeKey(scopeParam)
		if !ok {
			draftsMu.Unlock()
			http.Error(w, "invalid scopeKey", http.StatusBadRequest)
			return
		}
		d := cloneDraft(draftsStore[normKey])
		draftsMu.Unlock()
		p.enrichDraftProjectMetadata(d, true)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"globalRev":             gRev,
			"serverTimeMs":          time.Now().UnixMilli(),
			"cloudDraftSend":        true,
			"btwMediaAttachmentIds": true,
			"draft":                 d,
		})
		return
	}

	result := make(map[string]*RoamingDraft, len(draftsStore))
	for k, d := range draftsStore {
		if d == nil {
			continue
		}
		if hasSinceRev {
			if d.GlobalRev <= sinceRev {
				continue
			}
			// Incremental sync ALWAYS includes deleted tombstones so clients clear remote-deleted/sent drafts.
			result[k] = cloneDraft(d)
			continue
		}
		if d.Deleted && !includeDeleted {
			continue
		}
		result[k] = cloneDraft(d)
	}
	draftsMu.Unlock()
	for _, d := range result {
		p.enrichDraftProjectMetadata(d, true)
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"globalRev":             gRev,
		"serverTimeMs":          time.Now().UnixMilli(),
		"cloudDraftSend":        true,
		"btwMediaAttachmentIds": true,
		"drafts":                result,
	})
}

func (p *Proxy) handleDraftsPut(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
	if err != nil {
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	var req draftPutRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	scopeKey, ok := normalizeDraftScopeKey(req.ScopeKey)
	if !ok {
		http.Error(w, "invalid scopeKey", http.StatusBadRequest)
		return
	}
	if len(req.Text) > maxDraftTextBytes {
		http.Error(w, "draft text exceeds 512KB limit", http.StatusRequestEntityTooLarge)
		return
	}

	deviceID := strings.TrimSpace(req.DeviceID)
	deviceLabel := strings.TrimSpace(req.DeviceLabel)
	cleanAtts := sanitizeDraftAttachments(req.Attachments)
	cleanRemoved := sanitizeRemovedIDs(req.RemovedAttachmentIDs)
	if !req.Clear {
		var rtCopy *DraftRichText
		if req.RichText != nil {
			cp := *req.RichText
			rtCopy = &cp
		}
		probe := &RoamingDraft{
			Text:        req.Text,
			RichText:    rtCopy,
			Attachments: cleanAtts,
			Title:       req.Title,
		}
		if repaired, nowEmpty := repairCorruptedMentionDraft(probe); repaired {
			req.Text = probe.Text
			req.RichText = probe.RichText
			req.Title = probe.Title
			if nowEmpty {
				req.Clear = true
			}
		}
	}
	isEmpty := req.Clear || (strings.TrimSpace(req.Text) == "" && len(cleanAtts) == 0)
	if !isEmpty && strings.HasPrefix(scopeKey, "new:project:") &&
		(strings.TrimSpace(req.WorkspaceURI) == "" || isPlaceholderWorkspaceName(req.WorkspaceName)) {
		resolvedURI, resolvedName := p.resolveDraftProjectMetadata(scopeKey, true)
		if strings.TrimSpace(req.WorkspaceURI) == "" && resolvedURI != "" {
			req.WorkspaceURI = resolvedURI
		}
		if isPlaceholderWorkspaceName(req.WorkspaceName) && !isPlaceholderWorkspaceName(resolvedName) {
			req.WorkspaceName = resolvedName
		}
	} else if !isEmpty && strings.HasPrefix(scopeKey, "conv:") &&
		(strings.TrimSpace(req.WorkspaceURI) == "" || isPlaceholderWorkspaceName(req.WorkspaceName) || strings.TrimSpace(req.Title) == "") {
		resolvedURI, resolvedName, resolvedTitle := p.lookupCachedConversationDraftMeta(strings.TrimPrefix(scopeKey, "conv:"))
		if strings.TrimSpace(req.WorkspaceURI) == "" && resolvedURI != "" {
			req.WorkspaceURI = resolvedURI
		}
		if isPlaceholderWorkspaceName(req.WorkspaceName) && !isPlaceholderWorkspaceName(resolvedName) {
			req.WorkspaceName = resolvedName
		}
		if strings.TrimSpace(req.Title) == "" && resolvedTitle != "" {
			req.Title = resolvedTitle
		}
	}
	nowMs := time.Now().UnixMilli()

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	existing := draftsStore[scopeKey]

	// Rule 2: Authoritative Sent Tombstone protection (Telegram pattern).
	// Always reject stale-baseRev writes against a sent tombstone and return the tombstone
	// (including SentTextHash + SentAttachmentIDs) so actively-typing clients can verify divergence
	// and rebase cleanly onto existing.Rev without resurrecting stale offline/in-flight drafts.
	if existing != nil && existing.Deleted && existing.DeletedReason == "sent" && req.BaseRev < existing.Rev && !req.Force {
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":                "superseded_by_sent",
			"globalRev":             gRev,
			"cloudDraftSend":        true,
			"btwMediaAttachmentIds": true,
			"draft":                 snap,
		})
		return
	}

	// Never allow a stale empty clear or stale simultaneous text+attachment drop to bypass OCC,
	// even if it claims the same deviceId (e.g. F5 reload hydration race or out-of-order keepalive).
	dropsTextAndAtts := existing != nil && len(req.Text) < len(existing.Text) && len(cleanAtts) < len(existing.Attachments)
	sameDevice := existing != nil && deviceID != "" && existing.UpdatedByDeviceID == deviceID && !existing.Deleted && !isEmpty && !dropsTextAndAtts
	isConcurrentCrossDevice := existing != nil && !existing.Deleted && !req.Force && req.BaseRev < existing.Rev && !sameDevice

	if isConcurrentCrossDevice {
		// Rule 3: OR-Set attachment merge + smart text merge or non-destructive 409 Conflict.
		mergedAtts, mergedRem := mergeDraftAttachmentsORSet(existing.Attachments, existing.RemovedAttachmentIDs, cleanAtts, cleanRemoved)

		if isEmpty {
			// Stale empty/clear push must never wipe another device's newer non-empty draft!
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":            "conflict",
				"error":             "draft_conflict",
				"globalRev":         gRev,
				"serverDraft":       snap,
				"mergedAttachments": mergedAtts,
			})
			return
		}

		serverText := existing.Text
		clientText := req.Text
		var resolvedText string
		var resolvedRich *DraftRichText
		canAutoMerge := false

		switch {
		case serverText == clientText:
			resolvedText = serverText
			resolvedRich = existing.RichText
			if resolvedRich == nil {
				resolvedRich = sanitizeRichText(req.RichText, hashDraftText(resolvedText))
			}
			canAutoMerge = true
		case strings.TrimSpace(serverText) == "":
			resolvedText = clientText
			resolvedRich = sanitizeRichText(req.RichText, hashDraftText(resolvedText))
			canAutoMerge = true
		case strings.TrimSpace(clientText) == "":
			resolvedText = serverText
			resolvedRich = existing.RichText
			canAutoMerge = true
		case strings.HasPrefix(clientText, serverText):
			resolvedText = clientText
			resolvedRich = sanitizeRichText(req.RichText, hashDraftText(resolvedText))
			canAutoMerge = true
		case strings.HasPrefix(serverText, clientText):
			resolvedText = serverText
			resolvedRich = existing.RichText
			canAutoMerge = true
		}

		if !canAutoMerge {
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			slog.Info("[Drafts] 409 conflict", "scope", scopeKey, "baseRev", req.BaseRev, "serverRev", snap.Rev, "from", deviceLabel, "serverDev", snap.UpdatedByDeviceLabel)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":            "conflict",
				"error":             "draft_conflict",
				"globalRev":         gRev,
				"serverDraft":       snap,
				"mergedAttachments": mergedAtts,
			})
			return
		}

		// Auto-merged cleanly (prefix extension or attachment-only delta).
		draftsGlobalRev++
		wsURI := strings.TrimSpace(req.WorkspaceURI)
		if wsURI == "" {
			wsURI = existing.WorkspaceURI
		}
		wsName := strings.TrimSpace(req.WorkspaceName)
		if wsName == "" {
			wsName = existing.WorkspaceName
		}
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = existing.Title
		}
		nextHash := hashDraftText(resolvedText)
		saved := &RoamingDraft{
			ScopeKey:             scopeKey,
			Rev:                  existing.Rev + 1,
			GlobalRev:            draftsGlobalRev,
			Text:                 resolvedText,
			TextHash:             nextHash,
			RichText:             sanitizeRichText(resolvedRich, nextHash),
			Attachments:          mergedAtts,
			RemovedAttachmentIDs: mergedRem,
			WorkspaceURI:         wsURI,
			WorkspaceName:        wsName,
			Title:                title,
			UpdatedAtMs:          nowMs,
			UpdatedByDeviceID:    deviceID,
			UpdatedByDeviceLabel: deviceLabel,
			Deleted:              false,
			DeletedReason:        "",
		}
		prevAttIDs := attachmentIDsFromDraft(existing)
		draftsStore[scopeKey] = saved
		activeIDs := attachmentIDsFromDraft(saved)
		orphanIDs := collectUnreferencedAttachmentIDsLocked(append(prevAttIDs, mergedRem...))
		pw := prepareDraftsPersistLocked()
		snap := cloneDraft(saved)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		if err := commitDraftsPersist(pw); err != nil {
			slog.Warn("[Drafts] failed to persist auto-merged draft", "err", err)
		}

		if len(activeIDs) > 0 {
			ClearAttachmentsOrphaned(activeIDs)
		}
		if len(orphanIDs) > 0 {
			MarkAttachmentsOrphaned(orphanIDs, time.Now())
		}
		emitDraftChange(p, snap)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":                "merged",
			"globalRev":             gRev,
			"cloudDraftSend":        true,
			"btwMediaAttachmentIds": true,
			"draft":                 snap,
		})
		return
	}

	// Rule 1: Fast-path monotonic save or clear.
	if isEmpty {
		clearReason := normalizeDraftReason(req.Reason, "cleared")
		if existing == nil || (existing.Deleted && existing.DeletedReason == clearReason) {
			// Already absent or cleared with same reason; return current snapshot idempotently.
			snap := cloneDraft(existing)
			gRev := draftsGlobalRev
			draftsMu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":                "ok",
				"globalRev":             gRev,
				"cloudDraftSend":        true,
				"btwMediaAttachmentIds": true,
				"draft":                 snap,
			})
			return
		}
		prevAttIDs := append(attachmentIDsFromDraft(existing), cleanRemoved...)
		prevTextLen := len(existing.Text)
		prevAttCount := len(existing.Attachments)
		var hw pendingDraftHistoryWrite
		if clearReason != "sent" {
			hw = prepareDraftHistoryLocked(existing, clearReason, deviceLabel)
		}
		nextRev := existing.Rev + 1
		draftsGlobalRev++
		saved := &RoamingDraft{
			ScopeKey:             scopeKey,
			Rev:                  nextRev,
			GlobalRev:            draftsGlobalRev,
			Text:                 "",
			TextHash:             hashDraftText(""),
			UpdatedAtMs:          nowMs,
			UpdatedByDeviceID:    deviceID,
			UpdatedByDeviceLabel: deviceLabel,
			Deleted:              true,
			DeletedReason:        clearReason,
		}
		draftsStore[scopeKey] = saved
		var orphanIDs []string
		if clearReason != "sent" {
			orphanIDs = collectUnreferencedAttachmentIDsLocked(prevAttIDs)
		}
		pw := prepareDraftsPersistLocked()
		snap := cloneDraft(saved)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		commitDraftHistory(hw)
		if err := commitDraftsPersist(pw); err != nil {
			slog.Warn("[Drafts] failed to persist cleared draft", "err", err)
		}

		slog.Info("[Drafts] cleared", "scope", scopeKey, "rev", snap.Rev, "globalRev", gRev, "device", deviceLabel, "reason", clearReason, "prevTextLen", prevTextLen, "prevAtts", prevAttCount, "force", req.Force)

		if clearReason == "sent" {
			if len(prevAttIDs) > 0 {
				MarkAttachmentsSent(prevAttIDs)
			}
		} else if len(orphanIDs) > 0 {
			MarkAttachmentsOrphaned(orphanIDs, time.Now())
		}
		emitDraftChange(p, snap)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":                "ok",
			"globalRev":             gRev,
			"cloudDraftSend":        true,
			"btwMediaAttachmentIds": true,
			"draft":                 snap,
		})
		return
	}

	nextHash := hashDraftText(req.Text)
	// Preserve Desktop Web Lexical richText sidecar when a plain-text client (mobile/PWA)
	// saves the same canonical text with req.RichText == nil (T5-004 / T3-015).
	resolvedRich := sanitizeRichText(req.RichText, nextHash)
	if req.RichText == nil && existing != nil && !existing.Deleted && existing.TextHash == nextHash && existing.RichText != nil {
		resolvedRich = sanitizeRichText(existing.RichText, nextHash)
	}

	resolvedWSURI := strings.TrimSpace(req.WorkspaceURI)
	resolvedWSName := strings.TrimSpace(req.WorkspaceName)
	resolvedTitle := strings.TrimSpace(req.Title)
	if existing != nil && !existing.Deleted &&
		(strings.HasPrefix(scopeKey, "conv:") || strings.HasPrefix(scopeKey, "new:project:")) {
		if resolvedWSURI == "" {
			resolvedWSURI = existing.WorkspaceURI
		}
		if isPlaceholderWorkspaceName(resolvedWSName) && !isPlaceholderWorkspaceName(existing.WorkspaceName) {
			resolvedWSName = existing.WorkspaceName
		}
		if resolvedTitle == "" {
			resolvedTitle = existing.Title
		}
	}

	// No-op write deduplication: if text, attachments, and metadata are identical to active draft, avoid rev churn.
	if existing != nil && !existing.Deleted && existing.TextHash == nextHash &&
		draftAttachmentsEqual(existing.Attachments, cleanAtts) &&
		existing.WorkspaceURI == resolvedWSURI &&
		existing.WorkspaceName == resolvedWSName &&
		existing.Title == resolvedTitle &&
		draftRichTextEqual(existing.RichText, resolvedRich) {
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":                "ok",
			"globalRev":             gRev,
			"cloudDraftSend":        true,
			"btwMediaAttachmentIds": true,
			"draft":                 snap,
		})
		return
	}

	var nextRev uint64 = 1
	if existing != nil {
		nextRev = existing.Rev + 1
	}
	// Preserve previously recorded removed IDs not re-added in this save (capped).
	var combinedRemoved []string
	if existing != nil && !existing.Deleted {
		activeSet := make(map[string]struct{}, len(cleanAtts))
		for _, a := range cleanAtts {
			activeSet[a.AttachmentID] = struct{}{}
		}
		for _, id := range append(append([]string{}, existing.RemovedAttachmentIDs...), cleanRemoved...) {
			if _, ok := activeSet[id]; !ok {
				combinedRemoved = append(combinedRemoved, id)
			}
		}
		combinedRemoved = sanitizeRemovedIDs(combinedRemoved)
	} else {
		combinedRemoved = cleanRemoved
	}

	prevAttIDs := attachmentIDsFromDraft(existing)
	var hw pendingDraftHistoryWrite
	if existing != nil && !existing.Deleted {
		shrunkSignificantly := len(existing.Text)-len(req.Text) >= 32
		lostAttachments := len(existing.Attachments) > 0 && len(cleanAtts) < len(existing.Attachments)
		if shrunkSignificantly || lostAttachments {
			hw = prepareDraftHistoryLocked(existing, "shrunk", deviceLabel)
		}
	}
	draftsGlobalRev++
	saved := &RoamingDraft{
		ScopeKey:             scopeKey,
		Rev:                  nextRev,
		GlobalRev:            draftsGlobalRev,
		Text:                 req.Text,
		TextHash:             nextHash,
		RichText:             resolvedRich,
		Attachments:          cleanAtts,
		RemovedAttachmentIDs: combinedRemoved,
		WorkspaceURI:         resolvedWSURI,
		WorkspaceName:        resolvedWSName,
		Title:                resolvedTitle,
		UpdatedAtMs:          nowMs,
		UpdatedByDeviceID:    deviceID,
		UpdatedByDeviceLabel: deviceLabel,
		Deleted:              false,
		DeletedReason:        "",
	}
	draftsStore[scopeKey] = saved
	activeIDs := attachmentIDsFromDraft(saved)
	orphanIDs := collectUnreferencedAttachmentIDsLocked(append(prevAttIDs, combinedRemoved...))
	pw := prepareDraftsPersistLocked()
	snap := cloneDraft(saved)
	gRev := draftsGlobalRev
	draftsMu.Unlock()
	commitDraftHistory(hw)
	if err := commitDraftsPersist(pw); err != nil {
		slog.Warn("[Drafts] failed to persist draft", "err", err)
	}

	if len(activeIDs) > 0 {
		ClearAttachmentsOrphaned(activeIDs)
	}
	if len(orphanIDs) > 0 {
		MarkAttachmentsOrphaned(orphanIDs, time.Now())
	}
	slog.Info("[Drafts] saved", "scope", scopeKey, "rev", snap.Rev, "globalRev", gRev, "device", deviceLabel, "textLen", len(snap.Text), "atts", len(snap.Attachments), "force", req.Force)
	emitDraftChange(p, snap)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":                "ok",
		"globalRev":             gRev,
		"cloudDraftSend":        true,
		"btwMediaAttachmentIds": true,
		"draft":                 snap,
	})
}

func (p *Proxy) handleDraftsDelete(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scopeKey, ok := normalizeDraftScopeKey(q.Get("scopeKey"))
	if !ok {
		http.Error(w, "invalid scopeKey", http.StatusBadRequest)
		return
	}
	reason := normalizeDraftReason(q.Get("reason"), "cleared")
	deviceID := strings.TrimSpace(q.Get("deviceId"))
	deviceLabel := strings.TrimSpace(q.Get("deviceLabel"))
	var baseRev uint64
	hasBaseRev := false
	if raw := strings.TrimSpace(q.Get("baseRev")); raw != "" {
		if parsed, err := strconv.ParseUint(raw, 10, 64); err == nil {
			baseRev = parsed
			hasBaseRev = true
		}
	}
	force := q.Get("force") == "1" || q.Get("force") == "true"

	draftsMu.Lock()
	ensureDraftsLoadedLocked()
	existing := draftsStore[scopeKey]
	if existing != nil && existing.Deleted && existing.DeletedReason == "sent" && hasBaseRev && baseRev < existing.Rev && !force && reason != "sent" {
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":                "superseded_by_sent",
			"globalRev":             gRev,
			"cloudDraftSend":        true,
			"btwMediaAttachmentIds": true,
			"draft":                 snap,
		})
		return
	}
	if existing != nil && !existing.Deleted && hasBaseRev && baseRev < existing.Rev && !force && reason != "sent" {
		snap := cloneDraft(existing)
		gRev := draftsGlobalRev
		draftsMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":      "conflict",
			"error":       "draft_conflict",
			"globalRev":   gRev,
			"serverDraft": snap,
		})
		return
	}

	prevAttIDs := attachmentIDsFromDraft(existing)
	var hw pendingDraftHistoryWrite
	if reason != "sent" {
		hw = prepareDraftHistoryLocked(existing, reason, deviceLabel)
	}
	var nextRev uint64 = 1
	if existing != nil {
		nextRev = existing.Rev + 1
	}
	draftsGlobalRev++
	tomb := &RoamingDraft{
		ScopeKey:             scopeKey,
		Rev:                  nextRev,
		GlobalRev:            draftsGlobalRev,
		Text:                 "",
		TextHash:             hashDraftText(""),
		UpdatedAtMs:          time.Now().UnixMilli(),
		UpdatedByDeviceID:    deviceID,
		UpdatedByDeviceLabel: deviceLabel,
		Deleted:              true,
		DeletedReason:        reason,
	}
	draftsStore[scopeKey] = tomb
	var orphanIDs []string
	if reason != "sent" {
		orphanIDs = collectUnreferencedAttachmentIDsLocked(prevAttIDs)
	}
	pw := prepareDraftsPersistLocked()
	snap := cloneDraft(tomb)
	gRev := draftsGlobalRev
	draftsMu.Unlock()
	commitDraftHistory(hw)
	if err := commitDraftsPersist(pw); err != nil {
		slog.Warn("[Drafts] failed to persist deleted draft", "err", err)
	}

	if reason == "sent" {
		if len(prevAttIDs) > 0 {
			MarkAttachmentsSent(prevAttIDs)
		}
	} else if len(orphanIDs) > 0 {
		MarkAttachmentsOrphaned(orphanIDs, time.Now())
	}
	slog.Info("[Drafts] deleted", "scope", scopeKey, "rev", snap.Rev, "globalRev", gRev, "device", deviceLabel, "reason", reason)
	emitDraftChange(p, snap)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":                "ok",
		"globalRev":             gRev,
		"cloudDraftSend":        true,
		"btwMediaAttachmentIds": true,
		"draft":                 snap,
	})
}

func draftRichTextEqual(a, b *DraftRichText) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Format == b.Format && a.BaseTextHash == b.BaseTextHash && a.PayloadJSON == b.PayloadJSON
}

func draftAttachmentsEqual(a, b []DraftAttachment) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].AttachmentID != b[i].AttachmentID || a[i].SHA256 != b[i].SHA256 || a[i].Filename != b[i].Filename {
			return false
		}
	}
	return true
}

// isSafeInlineAttachment allows inline rendering only for safe raster images, audio, video, and PDF,
// forcing Content-Disposition: attachment + sandbox CSP for active documents (.html, .svg, .xml, .js, etc.).
func isSafeInlineAttachment(ext, mimeType string) bool {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".html", ".htm", ".svg", ".svgz", ".xml", ".xhtml", ".mhtml", ".js", ".mjs", ".cjs":
		return false
	}
	baseMime := strings.ToLower(strings.TrimSpace(mimeType))
	if idx := strings.IndexByte(baseMime, ';'); idx >= 0 {
		baseMime = strings.TrimSpace(baseMime[:idx])
	}
	switch baseMime {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/avif", "application/pdf":
		return true
	case "text/html", "image/svg+xml", "application/xhtml+xml", "text/xml", "application/xml",
		"application/javascript", "text/javascript", "application/x-javascript":
		return false
	}
	if strings.HasPrefix(baseMime, "audio/") || strings.HasPrefix(baseMime, "video/") {
		return true
	}
	return false
}

// HandleAttachmentRead serves GET /api/v1/attachments/{id} (with optional ?preview=thumb|1).
// Lets any client render draft image thumbnails or fetch full uploaded bytes without exposing host paths.
func (p *Proxy) HandleAttachmentRead(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/api/v1/attachments/")))
	if !attachmentIDPattern.MatchString(id) {
		http.Error(w, "invalid attachment id", http.StatusBadRequest)
		return
	}
	inbox, err := AttachmentInboxDir()
	if err != nil {
		http.Error(w, "inbox unavailable", http.StatusInternalServerError)
		return
	}
	att, ok := findAttachment(inbox, id)
	if !ok {
		http.Error(w, "attachment not found", http.StatusNotFound)
		return
	}
	resolvedInbox, inboxOK := evalSymlinksExistingPrefixChecked(inbox)
	f, err := openRegularNoFollowWithValidator(att.Path, func(p string) bool {
		if !inboxOK {
			return false
		}
		rp, rpOK := evalSymlinksExistingPrefixChecked(p)
		return rpOK && isPathWithinHome(resolvedInbox, rp) && !isBlockedSensitiveResolvedPath(rp)
	})
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			http.Error(w, "access to file is restricted", http.StatusForbidden)
			return
		}
		http.Error(w, "attachment not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		http.Error(w, "attachment not found", http.StatusNotFound)
		return
	}

	q := r.URL.Query()
	ext := strings.ToLower(filepath.Ext(att.Path))
	previewMode := parseImagePreviewMode(q.Get("preview"))
	if previewMode == imagePreviewNone && q.Get("thumb") == "1" {
		previewMode = imagePreviewThumb
	}
	forceDownload := q.Get("download") == "1"

	if previewMode != imagePreviewNone && isTranscodablePreviewExt(ext) {
		previewETag := buildFileRawETag(att.Path, fi, previewMode)
		if ifNoneMatchMatches(r.Header.Get("If-None-Match"), previewETag) {
			w.Header().Set("ETag", previewETag)
			w.Header().Set("Cache-Control", "private, max-age=172800, immutable")
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if previewBytes, ok := getOrBuildImagePreview(att.Path, ext, fi, f, previewMode); ok {
			previewName := att.Name + ".jpg"
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Content-Disposition", formatContentDisposition("inline", previewName))
			w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'none'; script-src 'none'; sandbox")
			w.Header().Set("ETag", previewETag)
			w.Header().Set("Cache-Control", "private, max-age=172800, immutable")
			w.Header().Set("X-Attachment-Id", id)
			http.ServeContent(w, r, previewName, fi.ModTime(), bytes.NewReader(previewBytes))
			return
		}
		_, _ = f.Seek(0, io.SeekStart)
	}

	w.Header().Set("X-File-Size", strconv.FormatInt(fi.Size(), 10))
	// Enforce configured single-file download limits and absolute 64 MiB relay ceiling (SEC-04 / T5-001).
	if enforceRawFileTransferLimits(w, r, fi.Size(), forceDownload, false) {
		return
	}

	etag := fmt.Sprintf(`"att-%s-%d"`, id, fi.Size())
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.Header().Set("ETag", etag)
		w.Header().Set("Cache-Control", "private, max-age=172800, immutable")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	contentType := strings.TrimSpace(att.Mime)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)

	disposition := "attachment"
	csp := safeSandboxCSP
	if !forceDownload && isSafeInlineAttachment(ext, contentType) {
		disposition = "inline"
		if baseContentType(contentType) == "application/pdf" {
			csp = safePDFCSP
		} else {
			csp = "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'none'; script-src 'none'; sandbox"
		}
	}
	w.Header().Set("Content-Disposition", formatContentDisposition(disposition, att.Name))
	w.Header().Set("Content-Security-Policy", csp)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, max-age=172800, immutable")
	w.Header().Set("X-Attachment-Id", id)
	http.ServeContent(w, r, att.Name, fi.ModTime(), f)
}

func isHexByte(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isUUID36(b []byte) bool {
	if len(b) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if b[i] != '-' {
				return false
			}
		} else if !isHexByte(b[i]) {
			return false
		}
	}
	return true
}

const maxBinaryCascadeIDScanBytes = 65536

// extractJSONStringField reads a simple JSON string field value (e.g. "cascadeId", "streamId", "type")
// from the leading bytes of a JSON / connect-websocket payload without allocating a full map.
func extractJSONStringField(body []byte, key string) string {
	limit := len(body)
	if limit > maxBinaryCascadeIDScanBytes {
		limit = maxBinaryCascadeIDScanBytes
	}
	if limit == 0 || key == "" {
		return ""
	}
	needle := []byte(`"` + key + `"`)
	scan := body[:limit]
	offset := 0
	for offset < len(scan) {
		idx := bytes.Index(scan[offset:], needle)
		if idx < 0 {
			return ""
		}
		pos := offset + idx + len(needle)
		for pos < len(scan) && (scan[pos] == ' ' || scan[pos] == '\t' || scan[pos] == '\r' || scan[pos] == '\n') {
			pos++
		}
		if pos >= len(scan) || scan[pos] != ':' {
			offset = offset + idx + len(needle)
			continue
		}
		pos++
		for pos < len(scan) && (scan[pos] == ' ' || scan[pos] == '\t' || scan[pos] == '\r' || scan[pos] == '\n') {
			pos++
		}
		if pos >= len(scan) || scan[pos] != '"' {
			offset = pos
			continue
		}
		pos++
		end := pos
		maxEnd := pos + 128
		if maxEnd > len(scan) {
			maxEnd = len(scan)
		}
		for end < maxEnd && scan[end] != '"' && scan[end] != '\\' {
			end++
		}
		if end < len(scan) && scan[end] == '"' && end > pos {
			return string(scan[pos:end])
		}
		offset = pos
	}
	return ""
}

// extractCascadeIDFromBinaryBody locates the cascadeId inside the leading 64 KB of a
// SendUserCascadeMessage request (JSON /connect-websocket envelope or binary protobuf).
// For JSON /connect-websocket envelopes, it strictly reads "cascadeId"/"cascade_id" so
// the outer RPC "streamId" UUID is never mistaken for the conversation cascadeId.
func extractCascadeIDFromBinaryBody(body []byte) string {
	limit := len(body)
	if limit > maxBinaryCascadeIDScanBytes {
		limit = maxBinaryCascadeIDScanBytes
	}
	if limit < 12 {
		return ""
	}
	scan := body[:limit]
	if cid := extractJSONStringField(scan, "cascadeId"); cid != "" {
		return cid
	}
	if cid := extractJSONStringField(scan, "cascade_id"); cid != "" {
		return cid
	}
	// If this is a JSON connect-websocket envelope (carries "streamId") and "cascadeId"
	// has not appeared yet in the scanned bytes, NEVER fall back to raw UUID scanning
	// because the first UUID in the envelope is the ephemeral streamId!
	if extractJSONStringField(scan, "streamId") != "" {
		return ""
	}
	if limit < 36 {
		return ""
	}
	for i := 0; i+36 <= limit; i++ {
		if scan[i+8] == '-' && scan[i+13] == '-' && scan[i+18] == '-' && scan[i+23] == '-' && isUUID36(scan[i:i+36]) {
			return string(scan[i : i+36])
		}
	}
	return ""
}
