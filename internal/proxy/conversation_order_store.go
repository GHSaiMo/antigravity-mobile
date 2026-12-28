package proxy

import (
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
)

const (
	ConversationOrderModeActivity   = "activity"
	ConversationOrderModeLastPrompt = "last_prompt"
	ConversationOrderModeCreation   = "creation"
	conversationOrderFlatKey        = "__flat__"
)

// ConversationOrderPrefs holds the canonical cross-device conversation and workspace
// ordering state shared between Desktop/Web and iOS/Mobile clients.
type ConversationOrderPrefs struct {
	OrderMode               string              `json:"orderMode"`
	FolderOrderAnchored     bool                `json:"folderOrderAnchored,omitempty"`
	PinnedFolderIDs         []string            `json:"pinnedFolderIds,omitempty"`
	ExpandedFolderIDs       []string            `json:"expandedFolderIds,omitempty"`
	CollapsedFolderIDs      []string            `json:"collapsedFolderIds,omitempty"`
	CustomFolderOrder       []string            `json:"customFolderOrder,omitempty"`
	CustomConversationOrder map[string][]string `json:"customConversationOrder,omitempty"`
	PinnedConversationOrder []string            `json:"pinnedConversationOrder,omitempty"`
	Rev                     int64               `json:"rev"`
	UpdatedAtMs             int64               `json:"updatedAtMs"`
}

// ConversationOrderConflictError indicates a CAS failure where baseRev is older than current rev.
type ConversationOrderConflictError struct {
	BaseRev    int64
	CurrentRev int64
	Latest     ConversationOrderStatusResponse
}

func (e *ConversationOrderConflictError) Error() string {
	return fmt.Sprintf("conversation order conflict: baseRev=%d < currentRev=%d", e.BaseRev, e.CurrentRev)
}

var (
	convOrderSinkMu  sync.RWMutex
	hubConvOrderSink func(updatedAtMs int64)
)

// SetHubConversationOrderChangeSink registers the Hub-level broadcaster notified on every conversation-order mutation.
func SetHubConversationOrderChangeSink(fn func(updatedAtMs int64)) {
	convOrderSinkMu.Lock()
	hubConvOrderSink = fn
	convOrderSinkMu.Unlock()
}

func emitConversationOrderHubChange(updatedAtMs int64) {
	convOrderSinkMu.RLock()
	sink := hubConvOrderSink
	convOrderSinkMu.RUnlock()
	if sink != nil {
		sink(updatedAtMs)
	}
}

// ConversationOrderPatch accepts partial updates from either iOS (canonical folder IDs)
// or Desktop/Web (raw project IDs & flat conversation arrays).
type ConversationOrderPatch struct {
	OrderMode                    *string              `json:"orderMode,omitempty"`
	FolderOrderAnchored          *bool                `json:"folderOrderAnchored,omitempty"`
	PinnedFolderIDs              *[]string            `json:"pinnedFolderIds,omitempty"`
	ExpandedFolderIDs            *[]string            `json:"expandedFolderIds,omitempty"`
	CollapsedFolderIDs           *[]string            `json:"collapsedFolderIds,omitempty"`
	CustomFolderOrder            *[]string            `json:"customFolderOrder,omitempty"`
	CustomConversationOrder      *map[string][]string `json:"customConversationOrder,omitempty"`
	PinnedConversationOrder      *[]string            `json:"pinnedConversationOrder,omitempty"`
	WebPinnedProjectIDs          *[]string            `json:"webPinnedProjectIds,omitempty"`
	WebExpandedProjectIDs        *[]string            `json:"webExpandedProjectIds,omitempty"`
	WebCollapsedProjectIDs       *[]string            `json:"webCollapsedProjectIds,omitempty"`
	WebProjectsOrder             *[]string            `json:"webProjectsOrder,omitempty"`
	WebProjectsFolderSortBy      *string              `json:"webProjectsFolderSortBy,omitempty"`
	WebProjectsConversationOrder *[]string            `json:"webProjectsConversationOrder,omitempty"`
	BaseRev                      *int64               `json:"baseRev,omitempty"`
	IfUnsetOnly                  bool                 `json:"ifUnsetOnly,omitempty"`
}

// ConversationOrderStatusResponse returns both canonical (iOS) and Web-ready projections.
type ConversationOrderStatusResponse struct {
	OrderMode                    string              `json:"orderMode"`
	FolderOrderAnchored          bool                `json:"folderOrderAnchored"`
	PinnedFolderIDs              []string            `json:"pinnedFolderIds"`
	ExpandedFolderIDs            []string            `json:"expandedFolderIds"`
	CollapsedFolderIDs           []string            `json:"collapsedFolderIds"`
	CustomFolderOrder            []string            `json:"customFolderOrder"`
	CustomConversationOrder      map[string][]string `json:"customConversationOrder"`
	PinnedConversationOrder      []string            `json:"pinnedConversationOrder"`
	WebPinnedProjectIDs          []string            `json:"webPinnedProjectIds"`
	WebExpandedProjectIDs        []string            `json:"webExpandedProjectIds"`
	WebCollapsedProjectIDs       []string            `json:"webCollapsedProjectIds"`
	WebProjectsOrder             []string            `json:"webProjectsOrder"`
	WebProjectsFolderSortBy      string              `json:"webProjectsFolderSortBy"`
	WebProjectsConversationOrder []string            `json:"webProjectsConversationOrder"`
	Rev                          int64               `json:"rev"`
	UpdatedAtMs                  int64               `json:"updatedAtMs"`
}

type conversationOrderPrefsStore struct {
	mu     sync.Mutex
	loaded bool
	path   string
	prefs  ConversationOrderPrefs
}

func conversationOrderPrefsFilePath() string {
	return filepath.Join(config.GetDataDir(), "conversation_order_prefs.json")
}

func normalizeConversationOrderMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ConversationOrderModeCreation, "manual", "created", "creation_time", "custom":
		return ConversationOrderModeCreation
	case ConversationOrderModeLastPrompt, "last_user_prompt", "lastprompt", "prompt":
		return ConversationOrderModeLastPrompt
	default:
		return ConversationOrderModeActivity
	}
}

func isLeakedDemoFolderID(canonical string) bool {
	if !strings.HasPrefix(canonical, "folder:") {
		return false
	}
	path := strings.TrimSpace(strings.TrimPrefix(canonical, "folder:"))
	path = strings.TrimPrefix(path, "file://")
	path = strings.TrimRight(path, "/")
	switch path {
	case "/Users/demo/Projects/antigravity-mobile",
		"/Users/demo/Projects/risk-engine",
		"/Users/demo/Projects/data-analytics",
		"/Users/demo/Projects/deploy-scripts",
		"/Users/dev/Projects/edge-auth-proxy",
		"/Users/dev/Projects/realtime-sql-engine",
		"/Users/dev/Projects/multigravity":
		return true
	default:
		return false
	}
}

func containsLeakedDemoFolderID(prefs ConversationOrderPrefs) bool {
	checkList := func(items []string) bool {
		for _, raw := range items {
			trimmed := strings.TrimSpace(raw)
			if strings.HasPrefix(trimmed, "folder:") && isLeakedDemoFolderID(trimmed) {
				return true
			}
		}
		return false
	}
	if checkList(prefs.CustomFolderOrder) ||
		checkList(prefs.PinnedFolderIDs) ||
		checkList(prefs.ExpandedFolderIDs) ||
		checkList(prefs.CollapsedFolderIDs) {
		return true
	}
	for k := range prefs.CustomConversationOrder {
		trimmed := strings.TrimSpace(k)
		if strings.HasPrefix(trimmed, "folder:") && isLeakedDemoFolderID(trimmed) {
			return true
		}
	}
	return false
}

func canonicalizeFolderID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if trimmed == "chat" || trimmed == "outside-of-project" || trimmed == "standalone" {
		return "chat"
	}
	if strings.HasPrefix(trimmed, "project:") || strings.HasPrefix(trimmed, "folder:") || strings.HasPrefix(trimmed, "name:") {
		suffix := strings.TrimSpace(trimmed[strings.IndexByte(trimmed, ':')+1:])
		if suffix == "" {
			return ""
		}
		if strings.HasPrefix(trimmed, "project:") && (suffix == "outside-of-project" || suffix == "standalone") {
			return "chat"
		}
		canonical := trimmed[:strings.IndexByte(trimmed, ':')+1] + suffix
		if isLeakedDemoFolderID(canonical) {
			return ""
		}
		return canonical
	}
	return "project:" + trimmed
}

func dedupeNonEmptyStrings(items []string, transform func(string) string) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		v := raw
		if transform != nil {
			v = transform(raw)
		} else {
			v = strings.TrimSpace(raw)
		}
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func extractWebProjectIDs(canonicalIDs []string) []string {
	out := make([]string, 0, len(canonicalIDs))
	seen := make(map[string]struct{}, len(canonicalIDs))
	for _, id := range canonicalIDs {
		if strings.HasPrefix(id, "project:") {
			pid := strings.TrimSpace(strings.TrimPrefix(id, "project:"))
			if pid != "" && pid != "outside-of-project" {
				if _, exists := seen[pid]; !exists {
					seen[pid] = struct{}{}
					out = append(out, pid)
				}
			}
		}
	}
	return out
}

func mergeWebProjectIDsIntoCanonical(existingCanonical []string, webProjectIDs []string) []string {
	cleanWeb := dedupeNonEmptyStrings(webProjectIDs, func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" || s == "outside-of-project" || s == "standalone" {
			return ""
		}
		return "project:" + strings.TrimPrefix(s, "project:")
	})
	if len(existingCanonical) == 0 {
		return cleanWeb
	}
	// Preserve non-project canonical entries (e.g. "chat", "folder:...", "name:...")
	nonProjects := make([]string, 0)
	for _, item := range existingCanonical {
		if !strings.HasPrefix(item, "project:") {
			nonProjects = append(nonProjects, item)
		}
	}
	return dedupeNonEmptyStrings(append(cleanWeb, nonProjects...), nil)
}

func buildFlatConversationOrder(byFolder map[string][]string) []string {
	if len(byFolder) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{})
	var out []string

	// Deterministic folder key iteration for any folders not yet in __flat__
	keys := make([]string, 0, len(byFolder))
	for k := range byFolder {
		if k != conversationOrderFlatKey {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	// Per-folder explicit ranks take precedence within each folder; merge them into __flat__
	baseFlat := byFolder[conversationOrderFlatKey]
	if len(keys) == 0 {
		return dedupeNonEmptyStrings(baseFlat, nil)
	}

	// Replace relative order of each folder's IDs inside baseFlat, then append any unseen IDs
	folderMembership := make(map[string]string)
	for _, k := range keys {
		for _, cid := range byFolder[k] {
			cid = strings.TrimSpace(cid)
			if cid != "" {
				folderMembership[cid] = k
			}
		}
	}
	cursors := make(map[string]int, len(keys))
	for _, cid := range baseFlat {
		cid = strings.TrimSpace(cid)
		if cid == "" {
			continue
		}
		if fk, grouped := folderMembership[cid]; grouped {
			list := byFolder[fk]
			for cursors[fk] < len(list) {
				cand := strings.TrimSpace(list[cursors[fk]])
				cursors[fk]++
				if cand == "" {
					continue
				}
				if _, ok := seen[cand]; !ok {
					seen[cand] = struct{}{}
					out = append(out, cand)
				}
				if cand == cid {
					break
				}
			}
			continue
		}
		if _, ok := seen[cid]; !ok {
			seen[cid] = struct{}{}
			out = append(out, cid)
		}
	}
	for _, k := range keys {
		for _, cid := range byFolder[k] {
			cid = strings.TrimSpace(cid)
			if cid == "" {
				continue
			}
			if _, ok := seen[cid]; !ok {
				seen[cid] = struct{}{}
				out = append(out, cid)
			}
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func applyFlatOrderToFolderMap(byFolder map[string][]string, flat []string) map[string][]string {
	cleanFlat := dedupeNonEmptyStrings(flat, nil)
	next := make(map[string][]string, len(byFolder)+1)
	rank := make(map[string]int, len(cleanFlat))
	for idx, cid := range cleanFlat {
		rank[cid] = idx
	}
	for k, list := range byFolder {
		if k == conversationOrderFlatKey {
			continue
		}
		cleanList := dedupeNonEmptyStrings(list, nil)
		if len(cleanList) == 0 {
			continue
		}
		sort.SliceStable(cleanList, func(i, j int) bool {
			ri, oki := rank[cleanList[i]]
			rj, okj := rank[cleanList[j]]
			if oki && okj {
				return ri < rj
			}
			if oki != okj {
				return oki
			}
			return i < j
		})
		next[k] = cleanList
	}
	if len(cleanFlat) > 0 {
		next[conversationOrderFlatKey] = cleanFlat
	}
	return next
}

func (s *conversationOrderPrefsStore) ensureLoadedLocked() {
	wantPath := conversationOrderPrefsFilePath()
	if s.loaded && s.path == wantPath {
		return
	}
	s.path = wantPath
	s.prefs = ConversationOrderPrefs{
		OrderMode:               ConversationOrderModeActivity,
		PinnedFolderIDs:         []string{},
		ExpandedFolderIDs:       []string{},
		CollapsedFolderIDs:      []string{},
		CustomFolderOrder:       []string{},
		CustomConversationOrder: map[string][]string{},
		PinnedConversationOrder: []string{},
	}
	s.loaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var disk ConversationOrderPrefs
	if err := json.Unmarshal(data, &disk); err != nil {
		slog.Warn("[ConversationOrder] Failed to parse conversation_order_prefs.json, using defaults", "err", err)
		return
	}
	s.prefs.OrderMode = normalizeConversationOrderMode(disk.OrderMode)
	s.prefs.FolderOrderAnchored = disk.FolderOrderAnchored
	s.prefs.PinnedFolderIDs = dedupeNonEmptyStrings(disk.PinnedFolderIDs, canonicalizeFolderID)
	s.prefs.ExpandedFolderIDs = dedupeNonEmptyStrings(disk.ExpandedFolderIDs, canonicalizeFolderID)
	s.prefs.CollapsedFolderIDs = dedupeNonEmptyStrings(disk.CollapsedFolderIDs, canonicalizeFolderID)
	if len(s.prefs.ExpandedFolderIDs) > 0 && len(s.prefs.CollapsedFolderIDs) > 0 {
		expSet := make(map[string]struct{}, len(s.prefs.ExpandedFolderIDs))
		for _, id := range s.prefs.ExpandedFolderIDs {
			expSet[id] = struct{}{}
		}
		filteredCollapsed := make([]string, 0, len(s.prefs.CollapsedFolderIDs))
		for _, id := range s.prefs.CollapsedFolderIDs {
			if _, overlap := expSet[id]; !overlap {
				filteredCollapsed = append(filteredCollapsed, id)
			}
		}
		s.prefs.CollapsedFolderIDs = filteredCollapsed
	}
	s.prefs.CustomFolderOrder = dedupeNonEmptyStrings(disk.CustomFolderOrder, canonicalizeFolderID)
	if len(s.prefs.CustomFolderOrder) == 0 {
		s.prefs.FolderOrderAnchored = false
	}
	s.prefs.PinnedConversationOrder = dedupeNonEmptyStrings(disk.PinnedConversationOrder, nil)
	s.prefs.CustomConversationOrder = make(map[string][]string, len(disk.CustomConversationOrder))
	for k, v := range disk.CustomConversationOrder {
		ck := k
		if k != conversationOrderFlatKey {
			ck = canonicalizeFolderID(k)
		}
		if ck == "" {
			continue
		}
		cleaned := dedupeNonEmptyStrings(v, nil)
		if len(cleaned) > 0 {
			s.prefs.CustomConversationOrder[ck] = cleaned
		}
	}
	if flat := buildFlatConversationOrder(s.prefs.CustomConversationOrder); len(flat) > 0 {
		s.prefs.CustomConversationOrder[conversationOrderFlatKey] = flat
	}
	s.prefs.Rev = disk.Rev
	s.prefs.UpdatedAtMs = disk.UpdatedAtMs
	if containsLeakedDemoFolderID(disk) {
		nowMs := time.Now().UnixMilli()
		if nowMs <= s.prefs.UpdatedAtMs {
			nowMs = s.prefs.UpdatedAtMs + 1
		}
		s.prefs.Rev++
		s.prefs.UpdatedAtMs = nowMs
		_ = s.saveLocked()
	}
}

func (s *conversationOrderPrefsStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.prefs, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o600)
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func orderPinnedFoldersByCustomOrder(pinnedFolders []string, customFolders []string) []string {
	cleanPinned := dedupeNonEmptyStrings(pinnedFolders, canonicalizeFolderID)
	if len(cleanPinned) <= 1 || len(customFolders) == 0 {
		return cleanPinned
	}
	rank := make(map[string]int, len(customFolders))
	for idx, id := range customFolders {
		if _, exists := rank[id]; !exists {
			rank[id] = idx
		}
	}
	out := append([]string(nil), cleanPinned...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, oki := rank[out[i]]
		if !oki {
			ri = -1
		}
		rj, okj := rank[out[j]]
		if !okj {
			rj = -1
		}
		return ri < rj
	})
	return out
}

func mergeRelativeOrderIntoCustomOrder(customOrder []string, orderedSubset []string) []string {
	cleanCustom := dedupeNonEmptyStrings(customOrder, canonicalizeFolderID)
	cleanSubset := dedupeNonEmptyStrings(orderedSubset, canonicalizeFolderID)
	if len(cleanSubset) == 0 {
		return cleanCustom
	}
	subsetSet := make(map[string]struct{}, len(cleanSubset))
	for _, id := range cleanSubset {
		subsetSet[id] = struct{}{}
	}
	cursor := 0
	out := make([]string, 0, len(cleanCustom)+len(cleanSubset))
	for _, id := range cleanCustom {
		if _, inSubset := subsetSet[id]; inSubset {
			if cursor < len(cleanSubset) {
				out = append(out, cleanSubset[cursor])
				cursor++
			}
		} else {
			out = append(out, id)
		}
	}
	for cursor < len(cleanSubset) {
		out = append(out, cleanSubset[cursor])
		cursor++
	}
	return dedupeNonEmptyStrings(out, canonicalizeFolderID)
}

func buildConversationOrderStatusResponse(prefs ConversationOrderPrefs) ConversationOrderStatusResponse {
	customFolders := dedupeNonEmptyStrings(prefs.CustomFolderOrder, canonicalizeFolderID)
	pinnedFolders := orderPinnedFoldersByCustomOrder(prefs.PinnedFolderIDs, customFolders)
	expandedFolders := dedupeNonEmptyStrings(prefs.ExpandedFolderIDs, canonicalizeFolderID)
	collapsedFolders := dedupeNonEmptyStrings(prefs.CollapsedFolderIDs, canonicalizeFolderID)
	pinnedConvos := dedupeNonEmptyStrings(prefs.PinnedConversationOrder, nil)

	convoMap := make(map[string][]string, len(prefs.CustomConversationOrder))
	for k, v := range prefs.CustomConversationOrder {
		cleaned := dedupeNonEmptyStrings(v, nil)
		if len(cleaned) > 0 {
			convoMap[k] = cleaned
		}
	}
	flatConvos := buildFlatConversationOrder(convoMap)
	if len(flatConvos) > 0 {
		convoMap[conversationOrderFlatKey] = flatConvos
	}

	webProjectsOrder := extractWebProjectIDs(customFolders)
	webFolderSortBy := "last_updated"
	if len(webProjectsOrder) > 0 {
		webFolderSortBy = "custom"
	}

	return ConversationOrderStatusResponse{
		OrderMode:                    normalizeConversationOrderMode(prefs.OrderMode),
		FolderOrderAnchored:          prefs.FolderOrderAnchored && len(customFolders) > 0,
		PinnedFolderIDs:              pinnedFolders,
		ExpandedFolderIDs:            expandedFolders,
		CollapsedFolderIDs:           collapsedFolders,
		CustomFolderOrder:            customFolders,
		CustomConversationOrder:      convoMap,
		PinnedConversationOrder:      pinnedConvos,
		WebPinnedProjectIDs:          extractWebProjectIDs(pinnedFolders),
		WebExpandedProjectIDs:        extractWebProjectIDs(expandedFolders),
		WebCollapsedProjectIDs:       extractWebProjectIDs(collapsedFolders),
		WebProjectsOrder:             webProjectsOrder,
		WebProjectsFolderSortBy:      webFolderSortBy,
		WebProjectsConversationOrder: flatConvos,
		Rev:                          prefs.Rev,
		UpdatedAtMs:                  prefs.UpdatedAtMs,
	}
}

func (p *Proxy) GetConversationOrderStatus() ConversationOrderStatusResponse {
	s := &p.conversationOrder
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return buildConversationOrderStatusResponse(s.prefs)
}

func (p *Proxy) ApplyConversationOrderPatch(patch ConversationOrderPatch) (ConversationOrderStatusResponse, bool, error) {
	s := &p.conversationOrder
	s.mu.Lock()
	s.ensureLoadedLocked()

	if patch.IfUnsetOnly && s.prefs.UpdatedAtMs > 0 {
		resp := buildConversationOrderStatusResponse(s.prefs)
		s.mu.Unlock()
		return resp, false, nil
	}
	if patch.BaseRev != nil && *patch.BaseRev >= 0 && *patch.BaseRev < s.prefs.Rev {
		latest := buildConversationOrderStatusResponse(s.prefs)
		curRev := s.prefs.Rev
		s.mu.Unlock()
		return latest, false, &ConversationOrderConflictError{
			BaseRev:    *patch.BaseRev,
			CurrentRev: curRev,
			Latest:     latest,
		}
	}

	beforeJSON, _ := json.Marshal(s.prefs)

	if patch.OrderMode != nil {
		s.prefs.OrderMode = normalizeConversationOrderMode(*patch.OrderMode)
	}
	if patch.FolderOrderAnchored != nil {
		s.prefs.FolderOrderAnchored = *patch.FolderOrderAnchored
	}
	if patch.PinnedFolderIDs != nil {
		s.prefs.PinnedFolderIDs = dedupeNonEmptyStrings(*patch.PinnedFolderIDs, canonicalizeFolderID)
	} else if patch.WebPinnedProjectIDs != nil {
		s.prefs.PinnedFolderIDs = mergeWebProjectIDsIntoCanonical(s.prefs.PinnedFolderIDs, *patch.WebPinnedProjectIDs)
	}

	if patch.ExpandedFolderIDs != nil {
		s.prefs.ExpandedFolderIDs = dedupeNonEmptyStrings(*patch.ExpandedFolderIDs, canonicalizeFolderID)
	} else if patch.WebExpandedProjectIDs != nil {
		s.prefs.ExpandedFolderIDs = mergeWebProjectIDsIntoCanonical(s.prefs.ExpandedFolderIDs, *patch.WebExpandedProjectIDs)
	}
	if patch.CollapsedFolderIDs != nil {
		s.prefs.CollapsedFolderIDs = dedupeNonEmptyStrings(*patch.CollapsedFolderIDs, canonicalizeFolderID)
	} else if patch.WebCollapsedProjectIDs != nil {
		s.prefs.CollapsedFolderIDs = mergeWebProjectIDsIntoCanonical(s.prefs.CollapsedFolderIDs, *patch.WebCollapsedProjectIDs)
	}
	// Keep expanded/collapsed sets strictly disjoint when either side is updated.
	if patch.ExpandedFolderIDs != nil || patch.WebExpandedProjectIDs != nil {
		expSet := make(map[string]struct{}, len(s.prefs.ExpandedFolderIDs))
		for _, id := range s.prefs.ExpandedFolderIDs {
			expSet[id] = struct{}{}
		}
		if len(expSet) > 0 && len(s.prefs.CollapsedFolderIDs) > 0 {
			filtered := make([]string, 0, len(s.prefs.CollapsedFolderIDs))
			for _, id := range s.prefs.CollapsedFolderIDs {
				if _, ok := expSet[id]; !ok {
					filtered = append(filtered, id)
				}
			}
			s.prefs.CollapsedFolderIDs = filtered
		}
	}
	if patch.CollapsedFolderIDs != nil || patch.WebCollapsedProjectIDs != nil {
		colSet := make(map[string]struct{}, len(s.prefs.CollapsedFolderIDs))
		for _, id := range s.prefs.CollapsedFolderIDs {
			colSet[id] = struct{}{}
		}
		if len(colSet) > 0 && len(s.prefs.ExpandedFolderIDs) > 0 {
			filtered := make([]string, 0, len(s.prefs.ExpandedFolderIDs))
			for _, id := range s.prefs.ExpandedFolderIDs {
				if _, ok := colSet[id]; !ok {
					filtered = append(filtered, id)
				}
			}
			s.prefs.ExpandedFolderIDs = filtered
		}
	}

	if patch.CustomFolderOrder != nil {
		s.prefs.CustomFolderOrder = dedupeNonEmptyStrings(*patch.CustomFolderOrder, canonicalizeFolderID)
		if len(s.prefs.CustomFolderOrder) == 0 {
			s.prefs.FolderOrderAnchored = false
		}
	} else if patch.WebProjectsFolderSortBy != nil && strings.TrimSpace(*patch.WebProjectsFolderSortBy) != "custom" {
		// Web explicitly switched folder sort back to automatic (last_updated / last_user_prompt):
		// clear all custom folder order entries (including non-project folder:/name:/chat entries)
		// and release anchoring so automatic sort does not snap back to custom.
		s.prefs.CustomFolderOrder = []string{}
		s.prefs.FolderOrderAnchored = false
	} else if patch.WebProjectsOrder != nil {
		if len(*patch.WebProjectsOrder) == 0 {
			s.prefs.CustomFolderOrder = []string{}
			s.prefs.FolderOrderAnchored = false
		} else {
			s.prefs.CustomFolderOrder = mergeWebProjectIDsIntoCanonical(s.prefs.CustomFolderOrder, *patch.WebProjectsOrder)
		}
	} else if patch.WebPinnedProjectIDs != nil && len(*patch.WebPinnedProjectIDs) > 1 && len(s.prefs.CustomFolderOrder) > 0 {
		// Desktop Web reordered pinned workspaces directly; reflect that relative order into CustomFolderOrder.
		canonicalWebPinned := dedupeNonEmptyStrings(*patch.WebPinnedProjectIDs, canonicalizeFolderID)
		s.prefs.CustomFolderOrder = mergeRelativeOrderIntoCustomOrder(s.prefs.CustomFolderOrder, canonicalWebPinned)
	}
	if len(s.prefs.CustomFolderOrder) == 0 {
		s.prefs.FolderOrderAnchored = false
	}
	s.prefs.PinnedFolderIDs = orderPinnedFoldersByCustomOrder(s.prefs.PinnedFolderIDs, s.prefs.CustomFolderOrder)

	if patch.CustomConversationOrder != nil {
		nextMap := make(map[string][]string, len(*patch.CustomConversationOrder)+1)
		// Preserve previous __flat__ as baseline when merging per-folder updates from iOS
		if prevFlat, ok := s.prefs.CustomConversationOrder[conversationOrderFlatKey]; ok && len(prevFlat) > 0 {
			nextMap[conversationOrderFlatKey] = dedupeNonEmptyStrings(prevFlat, nil)
		}
		for k, v := range *patch.CustomConversationOrder {
			ck := k
			if k != conversationOrderFlatKey {
				ck = canonicalizeFolderID(k)
			}
			if ck == "" {
				continue
			}
			cleaned := dedupeNonEmptyStrings(v, nil)
			if len(cleaned) > 0 {
				nextMap[ck] = cleaned
			}
		}
		// If iOS cleared all folders, clear __flat__ too
		hasNonFlat := false
		for k := range nextMap {
			if k != conversationOrderFlatKey {
				hasNonFlat = true
				break
			}
		}
		if !hasNonFlat && len(*patch.CustomConversationOrder) == 0 {
			delete(nextMap, conversationOrderFlatKey)
		} else if flat := buildFlatConversationOrder(nextMap); len(flat) > 0 {
			nextMap[conversationOrderFlatKey] = flat
		}
		s.prefs.CustomConversationOrder = nextMap
	} else if patch.WebProjectsConversationOrder != nil {
		s.prefs.CustomConversationOrder = applyFlatOrderToFolderMap(s.prefs.CustomConversationOrder, *patch.WebProjectsConversationOrder)
	}

	if patch.PinnedConversationOrder != nil {
		s.prefs.PinnedConversationOrder = dedupeNonEmptyStrings(*patch.PinnedConversationOrder, nil)
	}

	afterCompare := s.prefs
	afterCompare.UpdatedAtMs = s.prefs.UpdatedAtMs
	afterJSON, _ := json.Marshal(afterCompare)
	changed := string(beforeJSON) != string(afterJSON) || s.prefs.UpdatedAtMs == 0

	if changed {
		nowMs := time.Now().UnixMilli()
		if nowMs <= s.prefs.UpdatedAtMs {
			nowMs = s.prefs.UpdatedAtMs + 1
		}
		s.prefs.Rev++
		s.prefs.UpdatedAtMs = nowMs
		if err := s.saveLocked(); err != nil {
			var prev ConversationOrderPrefs
			if json.Unmarshal(beforeJSON, &prev) == nil {
				s.prefs = prev
			}
			s.mu.Unlock()
			return ConversationOrderStatusResponse{}, false, err
		}
	}

	resp := buildConversationOrderStatusResponse(s.prefs)
	s.mu.Unlock()

	if changed {
		p.events.NotifyConversationOrderChanged()
		p.events.requestCheck()
		emitConversationOrderHubChange(resp.UpdatedAtMs)
	}
	return resp, changed, nil
}

// SyncPinnedConversationFromAnnotation keeps PinnedConversationOrder aligned whenever any
// client (Desktop Web, Web PWA, iOS, or Android) pins or unpins a conversation via
// UpdateConversationAnnotations, and nudges /gateway/events so other clients refresh promptly.
func (p *Proxy) SyncPinnedConversationFromAnnotation(cascadeIDs []string, pinned bool) {
	cleanIDs := dedupeNonEmptyStrings(cascadeIDs, nil)
	if len(cleanIDs) == 0 {
		return
	}
	s := &p.conversationOrder
	s.mu.Lock()
	s.ensureLoadedLocked()

	cur := dedupeNonEmptyStrings(s.prefs.PinnedConversationOrder, nil)
	idSet := make(map[string]struct{}, len(cleanIDs))
	for _, cid := range cleanIDs {
		idSet[cid] = struct{}{}
	}
	var next []string
	if pinned {
		// Prepend newly pinned IDs that aren't already ranked while preserving existing order.
		existingSet := make(map[string]struct{}, len(cur))
		for _, cid := range cur {
			existingSet[cid] = struct{}{}
		}
		for _, cid := range cleanIDs {
			if _, ok := existingSet[cid]; !ok {
				next = append(next, cid)
			}
		}
		next = append(next, cur...)
	} else {
		for _, cid := range cur {
			if _, drop := idSet[cid]; !drop {
				next = append(next, cid)
			}
		}
	}
	if next == nil {
		next = []string{}
	}
	changed := len(next) != len(cur)
	if !changed {
		for i := range next {
			if next[i] != cur[i] {
				changed = true
				break
			}
		}
	}
	var updatedAtMs int64
	if changed {
		s.prefs.PinnedConversationOrder = next
		nowMs := time.Now().UnixMilli()
		if nowMs <= s.prefs.UpdatedAtMs {
			nowMs = s.prefs.UpdatedAtMs + 1
		}
		s.prefs.Rev++
		s.prefs.UpdatedAtMs = nowMs
		updatedAtMs = nowMs
		_ = s.saveLocked()
	}
	s.mu.Unlock()
	if changed {
		p.events.NotifyConversationOrderChanged()
		p.events.requestCheck()
		emitConversationOrderHubChange(updatedAtMs)
	}
}

// HandleConversationOrder serves GET and POST /gateway/conversation-order.
func (p *Proxy) HandleConversationOrder(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, p.GetConversationOrderStatus())
	case http.MethodPost:
		var patch ConversationOrderPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		resp, _, err := p.ApplyConversationOrderPatch(patch)
		if err != nil {
			var conflictErr *ConversationOrderConflictError
			if errors.As(err, &conflictErr) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error":      "conversation_order_conflict",
					"baseRev":    conflictErr.BaseRev,
					"currentRev": conflictErr.CurrentRev,
					"prefs":      conflictErr.Latest,
				})
				return
			}
			writeJSONError(w, "failed to persist conversation order: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONOK(w, resp)
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
