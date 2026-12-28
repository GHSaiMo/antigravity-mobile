package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ProjectItem represents a discovered upstream project or workspace.
type ProjectItem struct {
	ID           string     `json:"id,omitempty"`
	Name         string     `json:"name"`
	Alias        string     `json:"alias,omitempty"`
	URI          string     `json:"uri"`
	Path         string     `json:"path"`
	IsWorkspace  bool       `json:"isWorkspace"`
	IsVirtual    bool       `json:"isVirtual,omitempty"`
	IsCloud      bool       `json:"isCloud,omitempty"`
	Archived     bool       `json:"archived,omitempty"`
	Backend      string     `json:"backend,omitempty"`
	SessionCount int        `json:"sessionCount"`
	LastActive   *time.Time `json:"lastActive,omitempty"`
}

const projectsListCacheTTL = 5 * time.Second

type projectArchiveOverride struct {
	archived bool
	at       time.Time
}

func cloneProjectItems(src []ProjectItem) []ProjectItem {
	if src == nil {
		return nil
	}
	out := make([]ProjectItem, len(src))
	copy(out, src)
	return out
}

// invalidateProjectsListCacheOnly clears the cached /api/projects list without
// bumping perIDGlobalGen. Used on hot reactive summary paths when only project
// activity order changed (which never alters per-conversation enriched payloads).
func (p *Proxy) invalidateProjectsListCacheOnly() {
	p.projectsCacheMu.Lock()
	p.cachedProjectsKey = ""
	p.cachedProjectsList = nil
	p.cachedProjectsAt = time.Time{}
	p.cachedProjectsDiskFP = ""
	p.projectsCacheMu.Unlock()
}

func (p *Proxy) invalidateProjectsListCache() {
	p.invalidateProjectsListCacheOnly()
	if p != nil {
		p.enrichedList.bumpPerIDGen()
	}
}

func (p *Proxy) invalidateProjectsCache() {
	p.invalidateProjectsListCache()
	invalidateGeminiConfigCaches()
	invalidateWorkspaceRootsCache()
}

// recordProjectArchiveOverride stores an immediate in-memory archived state override
// after a successful SetProjectArchived mutation so trajectory list and summary filtering
// reflect the change at 0ms latency even before the next ReadProjects/GetAllProjects call.
func (p *Proxy) recordProjectArchiveOverride(projectID string, archived bool) {
	if p == nil {
		return
	}
	pid := strings.TrimSpace(projectID)
	if pid == "" || pid == "outside-of-project" {
		return
	}
	now := time.Now()
	p.projectsCacheMu.Lock()
	if p.projectArchiveOverrides == nil {
		p.projectArchiveOverrides = make(map[string]projectArchiveOverride, 4)
	}
	p.projectArchiveOverrides[pid] = projectArchiveOverride{
		archived: archived,
		at:       now,
	}
	p.projectsCacheMu.Unlock()
}

func parseReadProjectsArchivedMap(raw []byte) map[string]bool {
	if len(raw) == 0 {
		return nil
	}
	var readResp struct {
		Projects []struct {
			ID       string `json:"id"`
			Archived bool   `json:"archived"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(raw, &readResp); err != nil || len(readResp.Projects) == 0 {
		return nil
	}
	out := make(map[string]bool, len(readResp.Projects))
	for _, prj := range readResp.Projects {
		pid := strings.TrimSpace(prj.ID)
		if pid == "" || pid == "outside-of-project" {
			continue
		}
		out[pid] = prj.Archived
	}
	return out
}

func archivedProjectSetFromList(items []ProjectItem) map[string]bool {
	var out map[string]bool
	for _, prj := range items {
		pid := strings.TrimSpace(prj.ID)
		if pid == "" || pid == "outside-of-project" || !prj.Archived {
			continue
		}
		if out == nil {
			out = make(map[string]bool, 4)
		}
		out[pid] = true
	}
	return out
}

func equalArchivedProjectSets(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func currentGeminiConfigDiskFP() string {
	if snap := loadGeminiConfigSnapshot(); snap != nil {
		return snap.baseFingerprint
	}
	return ""
}

// archivedProjectIDsAndSig returns the authoritative set of currently archived project IDs
// together with a stable FNV-64a fingerprint (0 when no projects are archived).
// It reconciles local ~/.gemini/config/projects/*.json, cached ReadProjects responses,
// cached GetAllProjects snapshots, and immediate SetProjectArchived overrides without issuing
// upstream RPCs or re-parsing unchanged project JSON files (performing only a lightweight
// directory stat check via loadGeminiConfigSnapshot so external Desktop writes take effect immediately).
func (p *Proxy) archivedProjectIDsAndSig() (map[string]bool, uint64) {
	return p.archivedProjectIDsAndSigWithSnap(loadGeminiConfigSnapshot())
}

func (p *Proxy) archivedProjectIDsAndSigWithSnap(snap *geminiConfigSnapshot) (map[string]bool, uint64) {
	type archivedEntry struct {
		archived bool
		at       time.Time
	}
	stateByID := make(map[string]archivedEntry, 16)
	var diskIDs map[string]bool
	diskFP := ""

	// 1. Local disk project configs (includes archived projects even if their folder was moved/deleted).
	if snap != nil {
		diskFP = snap.baseFingerprint
		if len(snap.projectCandidates) > 0 {
			diskIDs = make(map[string]bool, len(snap.projectCandidates))
		}
		for _, cand := range snap.projectCandidates {
			pid := strings.TrimSpace(cand.item.ID)
			if pid == "" || pid == "outside-of-project" {
				continue
			}
			diskIDs[pid] = true
			var modAt time.Time
			if cand.item.LastActive != nil {
				modAt = *cand.item.LastActive
			}
			if cur, exists := stateByID[pid]; !exists || (!modAt.IsZero() && modAt.After(cur.at)) || (modAt.Equal(cur.at) && cand.item.Archived) {
				stateByID[pid] = archivedEntry{archived: cand.item.Archived, at: modAt}
			}
		}
	}

	if p != nil {
		p.projectsCacheMu.RLock()
		readArchived := p.lastReadProjectsArchived
		readRaw := p.lastReadProjectsResp
		readAt := p.lastReadProjectsAt
		readDiskFP := p.lastReadProjectsDiskFP
		cachedList := p.cachedProjectsList
		cachedAt := p.cachedProjectsAt
		cachedDiskFP := p.cachedProjectsDiskFP
		var overrides map[string]projectArchiveOverride
		if len(p.projectArchiveOverrides) > 0 {
			overrides = make(map[string]projectArchiveOverride, len(p.projectArchiveOverrides))
			for k, v := range p.projectArchiveOverrides {
				overrides[k] = v
			}
		}
		p.projectsCacheMu.RUnlock()

		// Handle tests or callers that populate lastReadProjectsResp directly without setting lastReadProjectsArchived.
		if readArchived == nil && len(readRaw) > 0 {
			readArchived = parseReadProjectsArchivedMap(readRaw)
		}
		diskChangedSinceRead := readDiskFP != "" && diskFP != "" && readDiskFP != diskFP
		for pid, arch := range readArchived {
			if diskIDs[pid] && diskChangedSinceRead {
				continue
			}
			cur, exists := stateByID[pid]
			if !exists || readAt.IsZero() || !readAt.Before(cur.at) {
				at := readAt
				if at.IsZero() {
					at = cur.at
				}
				stateByID[pid] = archivedEntry{archived: arch, at: at}
			}
		}

		diskChangedSinceCache := cachedDiskFP != "" && diskFP != "" && cachedDiskFP != diskFP
		for _, prj := range cachedList {
			pid := strings.TrimSpace(prj.ID)
			if pid == "" || pid == "outside-of-project" {
				continue
			}
			if diskIDs[pid] && diskChangedSinceCache {
				continue
			}
			cur, exists := stateByID[pid]
			if !exists || cachedAt.IsZero() || !cachedAt.Before(cur.at) {
				at := cachedAt
				if at.IsZero() {
					at = cur.at
				}
				stateByID[pid] = archivedEntry{archived: prj.Archived, at: at}
			}
		}

		for pid, ov := range overrides {
			cur, exists := stateByID[pid]
			if !exists || !ov.at.Before(cur.at) {
				stateByID[pid] = archivedEntry{archived: ov.archived, at: ov.at}
			}
		}
	}

	var archivedIDs map[string]bool
	for pid, st := range stateByID {
		if !st.archived {
			continue
		}
		if archivedIDs == nil {
			archivedIDs = make(map[string]bool, 4)
		}
		archivedIDs[pid] = true
	}
	if len(archivedIDs) == 0 {
		return nil, 0
	}

	keys := make([]string, 0, len(archivedIDs))
	for pid := range archivedIDs {
		keys = append(keys, pid)
	}
	sort.Strings(keys)
	h := newFNV64()
	h.num(len(keys))
	for _, k := range keys {
		h.str(k)
	}
	sig := uint64(h)
	if sig == 0 {
		sig = 1
	}
	return archivedIDs, sig
}

// GetAllProjects discovers all projects (both active and archived) from local IDE database,
// upstream ReadProjects/ListProjects, and trajectory history.
func (p *Proxy) GetAllProjects() ([]ProjectItem, error) {
	return p.getAllProjectsCtx(context.Background())
}

func (p *Proxy) getAllProjectsCtx(ctx context.Context) ([]ProjectItem, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	p.mu.RLock()
	port := p.activePort
	token := p.activeToken
	p.mu.RUnlock()

	cacheKey := fmt.Sprintf("%d|%t|%s|%s|%s|%s|%s|%s|%s|%s",
		port,
		p.isCLIUpstreamForVisibility(),
		os.Getenv("MGY_INCLUDE_WORKSPACE_CACHE"),
		os.Getenv("HOME"),
		os.Getenv("APPDATA"),
		os.Getenv("ANTIGRAVITY_APP_DATA_DIR"),
		os.Getenv("MULTIGRAVITY_DATA_DIR"),
		os.Getenv("MGY_ANTIGRAVITY_DATA_DIR"),
		os.Getenv("MGY_PROFILE"),
		os.Getenv("MGY_STRICT_DATA_DIR"),
	)

	p.projectsCacheMu.RLock()
	if p.cachedProjectsList != nil && p.cachedProjectsKey == cacheKey && time.Since(p.cachedProjectsAt) < projectsListCacheTTL {
		cp := cloneProjectItems(p.cachedProjectsList)
		p.projectsCacheMu.RUnlock()
		overlayCachedProjectActivity(cp)
		return cp, nil
	}
	p.projectsCacheMu.RUnlock()

	items, err := p.projectsFlights.doCtx(ctx, cacheKey, func() ([]ProjectItem, error) {
		buildStart := time.Now()
		diskFPAtStart := currentGeminiConfigDiskFP()
		res, buildErr := p.buildProjectsList(port, token)
		if buildErr != nil {
			return nil, buildErr
		}
		p.projectsCacheMu.Lock()
		prevArchived := archivedProjectSetFromList(p.cachedProjectsList)
		nextArchived := archivedProjectSetFromList(res)
		p.cachedProjectsKey = cacheKey
		p.cachedProjectsList = cloneProjectItems(res)
		p.cachedProjectsAt = time.Now()
		p.cachedProjectsDiskFP = diskFPAtStart
		for pid, ov := range p.projectArchiveOverrides {
			if ov.at.Before(buildStart) {
				delete(p.projectArchiveOverrides, pid)
			}
		}
		p.projectsCacheMu.Unlock()
		if !equalArchivedProjectSets(prevArchived, nextArchived) {
			p.enrichedList.bumpPerIDGen()
		}
		return res, nil
	})
	if err != nil {
		return nil, err
	}
	return cloneProjectItems(items), nil
}

// GetProjects discovers all active (non-archived) projects from local IDE database and trajectory history.
func (p *Proxy) GetProjects() ([]ProjectItem, error) {
	return p.getProjectsCtx(context.Background())
}

func (p *Proxy) getProjectsCtx(ctx context.Context) ([]ProjectItem, error) {
	all, err := p.getAllProjectsCtx(ctx)
	if err != nil {
		return nil, err
	}
	active := make([]ProjectItem, 0, len(all))
	for _, prj := range all {
		if !prj.Archived {
			active = append(active, prj)
		}
	}
	return active, nil
}

type projectSessionStat struct {
	count      int
	lastActive time.Time
}

func (p *Proxy) buildProjectsList(port int, token string) ([]ProjectItem, error) {

	// 1. Fetch active/historical sessions statistics if upstream is connected
	isCLIUpstream := p.isCLIUpstreamForVisibility()
	sessionStats := make(map[string]projectSessionStat)
	unassignedURIStats := make(map[string]projectSessionStat)
	projectIDStats := make(map[string]projectSessionStat)
	sidecarIDs := fetchSidecarProjectIDs()

	if port > 0 {
		trajectories, err := p.fetchTrajectoriesSummary(port, token)
		if err == nil {
			for cid, sum := range trajectories {
				// Exclude internal subagents, hidden/one-shot CLI tasks, and sidecar/automation tasks from project statistics
				if isUpstreamSummaryItemHidden(cid, sum, isCLIUpstream) {
					continue
				}
				isStandalone := strings.TrimSpace(sum.ForkParentConversationID) != "" || isKnownStandaloneCascade(cid)
				if sum.TrajectoryMetadata != nil {
					meta := sum.TrajectoryMetadata
					if !isStandalone && (meta.ParentConversationID != "" ||
						meta.SubagentSpec != nil ||
						isSubagentAgentScriptValue(meta.AgentScript) ||
						meta.NestingDepth > 0 ||
						(meta.RootConversationID != "" && meta.RootConversationID != cid)) {
						continue
					}
					if _, _, isSidecar := extractSidecarSourceInfo(meta.SourceMetadata); isSidecar {
						continue
					}
				}

				var uris []string
				if sum.TrajectoryMetadata != nil && len(sum.TrajectoryMetadata.WorkspaceUris) > 0 {
					uris = sum.TrajectoryMetadata.WorkspaceUris
				} else if len(sum.Workspaces) > 0 {
					for _, w := range sum.Workspaces {
						if w.WorkspaceFolderAbsoluteUri != "" {
							uris = append(uris, w.WorkspaceFolderAbsoluteUri)
						}
					}
				}

				var activeTime time.Time
				if sum.LastModifiedTime != "" {
					if t, err := parseTime(sum.LastModifiedTime); err == nil {
						activeTime = t
					}
				}

				pid, movedOutside := effectiveSummaryProjectID(sum)
				if movedOutside {
					continue
				}
				if pid != "" {
					if sidecarIDs[pid] {
						continue
					}
					pstat := projectIDStats[pid]
					pstat.count++
					if activeTime.After(pstat.lastActive) {
						pstat.lastActive = activeTime
					}
					projectIDStats[pid] = pstat
				}
				if sum.Annotations != nil && strings.TrimSpace(sum.Annotations.ProjectID) != "" {
					continue
				}

				seenNormURIs := make(map[string]bool, len(uris))
				for _, u := range uris {
					if isCloudSandboxHomeURI(u) {
						continue
					}
					normalized := normalizeURI(u)
					if normalized == "" || seenNormURIs[normalized] {
						continue
					}
					seenNormURIs[normalized] = true
					stat := sessionStats[normalized]
					stat.count++
					if activeTime.After(stat.lastActive) {
						stat.lastActive = activeTime
					}
					sessionStats[normalized] = stat
					if pid == "" {
						ustat := unassignedURIStats[normalized]
						ustat.count++
						if activeTime.After(ustat.lastActive) {
							ustat.lastActive = activeTime
						}
						unassignedURIStats[normalized] = ustat
					}
				}
			}
			defaultProjectActivity.RecordStatsBatch(projectIDStats, unassignedURIStats)
		}
	}

	collected := make([]*ProjectItem, 0, 16)
	byID := make(map[string]*ProjectItem)
	unnamedByURI := make(map[string]*ProjectItem)
	uriItems := make(map[string][]*ProjectItem)

	mergeProject := func(prj ProjectItem, authoritativeArchive bool) {
		pid := strings.TrimSpace(prj.ID)
		if pid == "outside-of-project" {
			pid = ""
		}
		norm := normalizeURI(prj.URI)
		if norm == "" && prj.IsCloud && pid != "" {
			norm = "cloud://project/" + pid
		}
		isVirtual := prj.IsVirtual || (norm == "" && !prj.IsCloud && pid != "")
		if norm == "" && !isVirtual {
			return
		}
		if !prj.IsCloud && !isVirtual && prj.Path != "" && isDriveRoot(prj.Path) {
			return
		}
		if prj.Name == "" || prj.Name == "/" || prj.Name == "\\" || prj.Name == "." {
			return
		}

		if pid != "" {
			// Antigravity 2.0 projects carry an explicit projectId and may legitimately share
			// the same folderUri (or have no folderUri at all for virtual projects); deduplicate
			// strictly by projectId rather than URI.
			if existing, exists := byID[pid]; exists {
				if prj.Name != "" {
					existing.Name = prj.Name
				}
				if prj.IsWorkspace {
					existing.IsWorkspace = true
				}
				if prj.IsCloud {
					existing.IsCloud = true
					existing.IsVirtual = false
				}
				if prj.Backend != "" {
					existing.Backend = prj.Backend
				}
				if authoritativeArchive {
					existing.Archived = prj.Archived
				} else if prj.Archived {
					existing.Archived = true
				}
				if norm != "" && (existing.URI == "" || (prj.IsCloud && isCloudSandboxHomeURI(existing.URI))) {
					if existing.URI != "" && existing.URI != norm {
						if list := uriItems[existing.URI]; len(list) > 0 {
							filtered := list[:0]
							for _, item := range list {
								if item != existing {
									filtered = append(filtered, item)
								}
							}
							if len(filtered) == 0 {
								delete(uriItems, existing.URI)
							} else {
								uriItems[existing.URI] = filtered
							}
						}
					}
					existing.URI = norm
					existing.IsVirtual = false
					uriItems[norm] = append(uriItems[norm], existing)
				}
				if prj.Path != "" && (existing.Path == "" || !filepath.IsAbs(existing.Path) || (prj.IsCloud && isCloudSandboxHomeURI(existing.Path))) {
					existing.Path = prj.Path
				}
				if prj.LastActive != nil && (existing.LastActive == nil || prj.LastActive.After(*existing.LastActive)) {
					t := *prj.LastActive
					existing.LastActive = &t
				}
				if prj.SessionCount > existing.SessionCount {
					existing.SessionCount = prj.SessionCount
				}
				return
			}
			if norm != "" {
				if existing, exists := unnamedByURI[norm]; exists {
					existing.ID = pid
					if prj.Name != "" {
						existing.Name = prj.Name
					}
					if prj.IsWorkspace {
						existing.IsWorkspace = true
					}
					if prj.IsCloud {
						existing.IsCloud = true
						existing.IsVirtual = false
					}
					if prj.Backend != "" {
						existing.Backend = prj.Backend
					}
					if authoritativeArchive {
						existing.Archived = prj.Archived
					} else if prj.Archived {
						existing.Archived = true
					}
					if prj.Path != "" && (existing.Path == "" || !filepath.IsAbs(existing.Path) || (prj.IsCloud && isCloudSandboxHomeURI(existing.Path))) {
						existing.Path = prj.Path
					}
					if prj.LastActive != nil && (existing.LastActive == nil || prj.LastActive.After(*existing.LastActive)) {
						t := *prj.LastActive
						existing.LastActive = &t
					}
					delete(unnamedByURI, norm)
					byID[pid] = existing
					return
				}
			}

			itemCopy := prj
			itemCopy.ID = pid
			itemCopy.URI = norm
			itemCopy.IsVirtual = isVirtual
			if itemCopy.Path == "" && norm != "" {
				itemCopy.Path = uriToPath(norm)
			}
			ptr := &itemCopy
			collected = append(collected, ptr)
			byID[pid] = ptr
			if norm != "" {
				uriItems[norm] = append(uriItems[norm], ptr)
			}
			return
		}

		// Legacy/unidentified workspace source (workspaceStorage / state.vscdb / trajectories):
		// deduplicate by normalized URI and avoid duplicating folders already covered by ID'd projects.
		if existing, exists := unnamedByURI[norm]; exists {
			if existing.Name == "" && prj.Name != "" {
				existing.Name = prj.Name
			}
			if prj.IsWorkspace {
				existing.IsWorkspace = true
			}
			if prj.Path != "" && (existing.Path == "" || !filepath.IsAbs(existing.Path)) {
				existing.Path = prj.Path
			}
			if prj.LastActive != nil && (existing.LastActive == nil || prj.LastActive.After(*existing.LastActive)) {
				t := *prj.LastActive
				existing.LastActive = &t
			}
			if prj.SessionCount > existing.SessionCount {
				existing.SessionCount = prj.SessionCount
			}
			return
		}
		if existingList := uriItems[norm]; len(existingList) > 0 {
			if len(existingList) == 1 {
				existing := existingList[0]
				if prj.IsWorkspace {
					existing.IsWorkspace = true
				}
				if prj.Path != "" && (existing.Path == "" || !filepath.IsAbs(existing.Path)) {
					existing.Path = prj.Path
				}
			}
			return
		}

		itemCopy := prj
		itemCopy.ID = ""
		itemCopy.URI = norm
		if itemCopy.Path == "" {
			itemCopy.Path = uriToPath(norm)
		}
		ptr := &itemCopy
		collected = append(collected, ptr)
		unnamedByURI[norm] = ptr
		uriItems[norm] = append(uriItems[norm], ptr)
	}

	// 2. Load Antigravity 2.0 projects directly from ~/.gemini/config/projects/
	for _, prj := range fetchProjectsFromGeminiConfig() {
		mergeProject(prj, false)
	}

	// 3. Load official ordered Projects from app_storage.json + ListProjects + ReadProjects RPC
	if officialProjects, err := p.fetchOfficialProjects(port, token, sessionStats); err == nil {
		for _, prj := range officialProjects {
			mergeProject(prj, true)
		}
	}

	// 3b. Load cloud projects from upstream ListProjects(backend) + ReadProjects when cloud is available
	if cloudProjects := p.fetchCloudProjects(port, token); len(cloudProjects) > 0 {
		for _, prj := range cloudProjects {
			mergeProject(prj, true)
		}
	}

	// Strictly align with official Projects managed in the Windows/macOS Antigravity client.
	// Only fall back to local workspace caches (workspaceStorage / stateDB / trajectories)
	// when no official projects are configured at all, or if MGY_INCLUDE_WORKSPACE_CACHE is explicitly enabled.
	includeWorkspaceCache := strings.EqualFold(os.Getenv("MGY_INCLUDE_WORKSPACE_CACHE"), "true")
	if len(collected) == 0 || includeWorkspaceCache {
		// 4. Load workspace projects from workspaceStorage (plain JSON, works on all OSes without SQLite/Python)
		for _, prj := range fetchProjectsFromWorkspaceStorage() {
			mergeProject(prj, false)
		}

		// 5. Load from state.vscdb (history.recentlyOpenedPathsList)
		for _, prj := range fetchProjectsFromStateDB() {
			mergeProject(prj, false)
		}

		// 6. Load any remaining active workspace URIs from trajectories
		trajStatBatch := newLocalStatBatch()
		for norm, stat := range sessionStats {
			if len(uriItems[norm]) == 0 {
				parsedPath := uriToPath(norm)
				if parsedPath == "" || isDriveRoot(parsedPath) {
					continue
				}
				if !isRemoteURI(norm) {
					if _, err := trajStatBatch.Stat(parsedPath); err != nil {
						continue
					}
				}

				isWs := strings.HasSuffix(parsedPath, ".code-workspace")
				name := filepath.Base(parsedPath)
				if isWs {
					name = strings.TrimSuffix(name, ".code-workspace")
				}
				if name == "" || name == "/" || name == "\\" || name == "." {
					continue
				}

				var lastActive *time.Time
				if !stat.lastActive.IsZero() {
					t := stat.lastActive
					lastActive = &t
				}

				mergeProject(ProjectItem{
					Name:         name,
					URI:          norm,
					Path:         parsedPath,
					IsWorkspace:  isWs,
					SessionCount: stat.count,
					LastActive:   lastActive,
				}, false)
			}
		}
	}

	// 7. Apply session counts & lastActive once the full project set (and per-URI multiplicity) is known.
	// When multiple Antigravity 2.0 projects share the same folderUri, aggregate strictly by projectId
	// to avoid cross-project count/timestamp bleed. Persisted real-session timestamps keep recently used
	// projects ranked near the top even after all their conversations are deleted, and always rank ahead
	// of never-used projects whose LastActive only reflects config file creation/edit mtime.
	type sortableProject struct {
		item            ProjectItem
		hasRealActivity bool
	}
	sortable := make([]sortableProject, 0, len(collected))
	discoveredPaths := make([]string, 0, len(collected))

	for _, prj := range collected {
		// On Desktop upstreams, hide Antigravity CLI's synthetic "default-cli-project" ("CLI Project")
		// unless there are visible non-CLI-hidden sessions assigned to it, matching Desktop's native sidebar.
		if !isCLIUpstream && prj.ID == defaultCLIProjectID && projectIDStats[defaultCLIProjectID].count == 0 {
			continue
		}
		var realActive time.Time
		if prj.ID != "" {
			pstat := projectIDStats[prj.ID]
			count := pstat.count
			realActive = pstat.lastActive

			foldUnassigned := prj.URI != "" && len(uriItems[prj.URI]) == 1
			if foldUnassigned {
				if ustat, ok := unassignedURIStats[prj.URI]; ok {
					count += ustat.count
					if ustat.lastActive.After(realActive) {
						realActive = ustat.lastActive
					}
				}
			}
			if remembered, ok := defaultProjectActivity.Lookup(prj.ID, prj.URI, foldUnassigned); ok && remembered.After(realActive) {
				realActive = remembered
			}

			if count > prj.SessionCount {
				prj.SessionCount = count
			}
		} else {
			if stat, ok := sessionStats[prj.URI]; ok {
				if stat.count > prj.SessionCount {
					prj.SessionCount = stat.count
				}
				realActive = stat.lastActive
			}
			if remembered, ok := defaultProjectActivity.Lookup("", prj.URI, true); ok && remembered.After(realActive) {
				realActive = remembered
			}
		}

		hasReal := !realActive.IsZero()
		if hasReal {
			t := realActive
			prj.LastActive = &t
		}

		sortable = append(sortable, sortableProject{
			item:            *prj,
			hasRealActivity: hasReal,
		})
		if !prj.IsCloud && !prj.IsVirtual && !isRemoteURI(prj.URI) {
			if prj.Path != "" {
				discoveredPaths = append(discoveredPaths, prj.Path)
			} else if prj.URI != "" {
				discoveredPaths = append(discoveredPaths, prj.URI)
			}
		}
	}
	syncDiscoveredWorkspaceRoots(discoveredPaths)

	sort.Slice(sortable, func(i, j int) bool {
		if sortable[i].hasRealActivity != sortable[j].hasRealActivity {
			return sortable[i].hasRealActivity
		}
		ai, aj := sortable[i].item, sortable[j].item
		if ai.LastActive != nil && aj.LastActive != nil {
			if !ai.LastActive.Equal(*aj.LastActive) {
				return ai.LastActive.After(*aj.LastActive)
			}
		}
		if ai.LastActive != nil && aj.LastActive == nil {
			return true
		}
		if ai.LastActive == nil && aj.LastActive != nil {
			return false
		}
		if ai.SessionCount != aj.SessionCount {
			return ai.SessionCount > aj.SessionCount
		}
		li, lj := strings.ToLower(ai.Name), strings.ToLower(aj.Name)
		if li != lj {
			return li < lj
		}
		return ai.ID < aj.ID
	})

	result := make([]ProjectItem, len(sortable))
	for i, sp := range sortable {
		result[i] = sp.item
	}

	aliases := loadWorkspaceAliases()
	if len(aliases) > 0 {
		for i := range result {
			normPath := normalizeWorkspaceKey(result[i].Path)
			normURI := normalizeWorkspaceKey(result[i].URI)
			if normPath != "" {
				if a, ok := aliases[normPath]; ok && a != "" {
					result[i].Alias = a
					continue
				}
			}
			if normURI != "" {
				if a, ok := aliases[normURI]; ok && a != "" {
					result[i].Alias = a
					continue
				}
			}
			if result[i].ID != "" {
				if a, ok := aliases[normalizeWorkspaceKey("project:"+result[i].ID)]; ok && a != "" {
					result[i].Alias = a
				}
			}
		}
	}

	return result, nil
}

// resolvedWorkspaceInfo holds the resolved project ID, display name, and scheduled-task flag
// for a conversation trajectory.
type resolvedWorkspaceInfo struct {
	ProjectID       string
	WorkspaceName   string
	IsScheduledTask bool
}

// extractSidecarSourceInfo inspects trajectoryMetadata.sourceMetadata (Connect ProtoJSON or
// JS-style payload wrapper) and mirrors Antigravity desktop's eS() classification:
// an automation / scheduled task is a sidecar with !hasWebUi and no "/" in its sidecarId.
func extractSidecarSourceInfo(sourceMeta map[string]interface{}) (sidecarID string, isAutomation bool, isSidecar bool) {
	if len(sourceMeta) == 0 {
		return "", false, false
	}
	var sc map[string]interface{}
	if direct, ok := sourceMeta["sidecar"].(map[string]interface{}); ok && direct != nil {
		sc = direct
	} else if payload, ok := sourceMeta["payload"].(map[string]interface{}); ok && payload != nil {
		if nested, ok := payload["sidecar"].(map[string]interface{}); ok && nested != nil {
			sc = nested
		} else if c, _ := payload["case"].(string); c == "sidecar" {
			if val, ok := payload["value"].(map[string]interface{}); ok && val != nil {
				sc = val
			}
		}
	}
	if sc == nil {
		return "", false, false
	}
	if s, ok := sc["sidecarId"].(string); ok {
		sidecarID = strings.TrimSpace(s)
	}
	if sidecarID == "" {
		if s, ok := sc["sidecar_id"].(string); ok {
			sidecarID = strings.TrimSpace(s)
		}
	}
	if sidecarID == "" {
		return "", false, false
	}
	hasWebUI := false
	if cfg, ok := sc["config"].(map[string]interface{}); ok && cfg != nil {
		if v, ok := cfg["hasWebUi"].(bool); ok && v {
			hasWebUI = true
		}
		if v, ok := cfg["has_web_ui"].(bool); ok && v {
			hasWebUI = true
		}
		if uiCfg, ok := cfg["uiConfig"].(map[string]interface{}); ok && len(uiCfg) > 0 {
			hasWebUI = true
		}
		if uiCfg, ok := cfg["ui_config"].(map[string]interface{}); ok && len(uiCfg) > 0 {
			hasWebUI = true
		}
	}
	isAutomation = !hasWebUI && !strings.Contains(sidecarID, "/")
	return sidecarID, isAutomation, true
}

// BuildWorkspaceResolver returns a fast lookup closure that resolves a trajectory's projectID,
// display name (official project Alias/Name or scheduled-task name), and IsScheduledTask flag
// without per-trajectory RPC calls.
//
// Sidecar shadow projects are never registered into URI/path reverse indexes, so ordinary
// conversations with a missing or outside-of-project ID will never be assigned to a sidecar.
// Conversations that explicitly belong to a scheduled-task sidecar (via projectId or
// trajectoryMetadata.sourceMetadata) retain their independent task folder name and projectId
// (matching Antigravity desktop) with IsScheduledTask=true so mobile clients can filter them
// independently and display a trailing alarm indicator.
func (p *Proxy) BuildWorkspaceResolver() func(projectID string, workspaceURIs []string, sourceMetadata map[string]interface{}) resolvedWorkspaceInfo {
	// Reuse the unified Gemini config snapshot directly without os.Stat on user project
	// directories: BuildWorkspaceResolver runs on the GetAllCascadeTrajectories hot path
	// and only maps projectId/workspaceURI -> project display name, so an unattended macOS
	// TCC permission prompt on ~/Documents, ~/Desktop, or ~/Downloads must never block it.
	snap := loadGeminiConfigSnapshot()
	cfgProjects := geminiConfigProjectItemsFromSnapshot(snap)
	aliases := loadWorkspaceAliases()
	sidecarByID := make(map[string]sidecarProjectInfo)
	sidecarBySID := make(map[string]sidecarProjectInfo)
	if snap != nil {
		sidecarByID = make(map[string]sidecarProjectInfo, len(snap.sidecarByID))
		for k, v := range snap.sidecarByID {
			sidecarByID[k] = v
		}
		sidecarBySID = make(map[string]sidecarProjectInfo, len(snap.sidecarBySID))
		for k, v := range snap.sidecarBySID {
			sidecarBySID[k] = v
		}
	}
	sidecarIDs := make(map[string]bool, len(sidecarByID))
	for pid := range sidecarByID {
		sidecarIDs[pid] = true
	}
	archivedIDs, _ := p.archivedProjectIDsAndSigWithSnap(snap)

	p.projectsCacheMu.RLock()
	cachedReadResp := p.lastReadProjectsResp
	cachedProjects := cloneProjectItems(p.cachedProjectsList)
	p.projectsCacheMu.RUnlock()

	var readProjects []geminiProjectConfigFile
	if len(cachedReadResp) > 0 {
		var readResp struct {
			Projects []geminiProjectConfigFile `json:"projects"`
		}
		if err := json.Unmarshal(cachedReadResp, &readResp); err == nil {
			readProjects = readResp.Projects
		}
	}

	// Enrich sidecar shadow project names from ReadProjects cache (and catch any sidecars
	// not yet present on disk).
	for _, prj := range readProjects {
		pid := strings.TrimSpace(prj.ID)
		if pid == "" || pid == "outside-of-project" {
			continue
		}
		scIDFromPrj := ""
		if prj.Sidecar != nil {
			scIDFromPrj = strings.TrimSpace(prj.Sidecar.SidecarID)
		}
		info, known := sidecarByID[pid]
		if !known && scIDFromPrj == "" {
			continue
		}
		if !known {
			info = sidecarProjectInfo{
				ProjectID:    pid,
				SidecarID:    scIDFromPrj,
				IsAutomation: !strings.Contains(scIDFromPrj, "/"),
			}
		} else if info.SidecarID == "" && scIDFromPrj != "" {
			info.SidecarID = scIDFromPrj
		}
		if name := strings.TrimSpace(prj.Name); name != "" {
			info.Name = name
		} else if info.Name == "" {
			info.Name = info.SidecarID
		}
		sidecarByID[pid] = info
		sidecarIDs[pid] = true
		if info.SidecarID != "" {
			sidecarBySID[info.SidecarID] = info
		}
	}

	isPlaceholderID := func(id string) bool {
		return id == "" || id == "outside-of-project" || sidecarIDs[id]
	}

	byID := make(map[string]string, len(cfgProjects))
	type uriEntry struct {
		id       string
		name     string
		archived bool
	}
	byURI := make(map[string]uriEntry, len(cfgProjects))
	byPath := make(map[string]uriEntry, len(cfgProjects))

	register := func(id, name, uri, path string, archived bool) {
		id = strings.TrimSpace(id)
		if isPlaceholderID(id) {
			return
		}
		// Reconcile against authoritative archived project state so immediate SetProjectArchived
		// overrides or newer disk configs always govern active-vs-archived priority on shared folderUris.
		effArchived := archivedIDs[id]
		disp := strings.TrimSpace(name)
		normURI := normalizeURI(uri)
		cleanPath := ""
		if path != "" {
			cleanPath = canonicalLocalPathKey(path)
		} else if normURI != "" {
			if parsed := uriToPath(normURI); parsed != "" {
				cleanPath = canonicalLocalPathKey(parsed)
			}
		}
		if len(aliases) > 0 {
			if cleanPath != "" {
				if a, ok := aliases[normalizeWorkspaceKey(cleanPath)]; ok && a != "" {
					disp = a
				}
			}
			if normURI != "" {
				if a, ok := aliases[normalizeWorkspaceKey(normURI)]; ok && a != "" {
					disp = a
				}
			}
			if id != "" {
				if a, ok := aliases[normalizeWorkspaceKey("project:"+id)]; ok && a != "" {
					disp = a
				}
			}
		}
		if id != "" && disp != "" {
			if _, exists := byID[id]; !exists {
				byID[id] = disp
			}
		}
		if normURI != "" && disp != "" {
			if cur, exists := byURI[normURI]; !exists || (cur.archived && !effArchived) {
				byURI[normURI] = uriEntry{id: id, name: disp, archived: effArchived}
			}
		}
		if cleanPath != "" && disp != "" {
			if cur, exists := byPath[cleanPath]; !exists || (cur.archived && !effArchived) {
				byPath[cleanPath] = uriEntry{id: id, name: disp, archived: effArchived}
			}
		}
	}

	for _, prj := range cfgProjects {
		register(prj.ID, prj.Name, prj.URI, prj.Path, prj.Archived)
	}
	// Register Antigravity 2.0 virtual projects (URI-less custom projects with projectResources: {})
	// directly from snap without triggering local directory os.Stat.
	if snap != nil {
		for pid, vName := range snap.virtualNamesByID {
			register(pid, vName, "", "", false)
		}
	}

	for _, prj := range readProjects {
		if isPlaceholderID(prj.ID) {
			continue
		}
		hasResources := false
		if prj.ProjectResources != nil {
			for _, r := range prj.ProjectResources.Resources {
				u := r.FolderURI
				if u == "" && r.GitFolder != nil {
					u = r.GitFolder.FolderURI
				}
				if u != "" {
					hasResources = true
					register(prj.ID, prj.Name, u, "", prj.Archived)
				}
			}
		}
		if !hasResources && prj.Name != "" {
			register(prj.ID, prj.Name, "", "", prj.Archived)
		}
	}
	for _, prj := range cachedProjects {
		if prj.ID != "" && prj.Name != "" && (prj.IsCloud || prj.IsVirtual || prj.URI != "" || prj.Path != "") {
			register(prj.ID, prj.Name, prj.URI, prj.Path, prj.Archived)
		}
	}

	return func(projectID string, workspaceURIs []string, sourceMetadata map[string]interface{}) resolvedWorkspaceInfo {
		rawPID := strings.TrimSpace(projectID)
		srcSID, srcIsAuto, srcIsSidecar := extractSidecarSourceInfo(sourceMetadata)
		scByPID, hasSCByPID := sidecarByID[rawPID]

		// Scheduled task / automation trajectory: keep its independent task name & projectId
		// instead of collapsing it into the underlying repository's regular project name.
		isScheduled := srcIsAuto || (hasSCByPID && scByPID.IsAutomation && !(srcIsSidecar && !srcIsAuto))
		if isScheduled {
			resolvedPID := rawPID
			if resolvedPID == "outside-of-project" {
				resolvedPID = ""
			}
			var scBySID sidecarProjectInfo
			var hasSCBySID bool
			if srcSID != "" {
				scBySID, hasSCBySID = sidecarBySID[srcSID]
			}
			if resolvedPID == "" && hasSCBySID && scBySID.ProjectID != "" {
				resolvedPID = scBySID.ProjectID
			}
			resolvedName := ""
			if hasSCByPID && scByPID.Name != "" {
				resolvedName = scByPID.Name
			} else if resolvedPID != "" {
				if info, ok := sidecarByID[resolvedPID]; ok && info.Name != "" {
					resolvedName = info.Name
				}
			}
			if resolvedName == "" && hasSCBySID && scBySID.Name != "" {
				resolvedName = scBySID.Name
			}
			if resolvedName == "" && srcSID != "" {
				resolvedName = srcSID
			}
			if resolvedName == "" && hasSCByPID && scByPID.SidecarID != "" {
				resolvedName = scByPID.SidecarID
			}
			return resolvedWorkspaceInfo{
				ProjectID:       resolvedPID,
				WorkspaceName:   resolvedName,
				IsScheduledTask: true,
			}
		}

		resolvedID := rawPID
		if isPlaceholderID(resolvedID) {
			resolvedID = ""
		}
		hasKnownID := resolvedID != ""
		if hasKnownID {
			if disp, ok := byID[resolvedID]; ok && disp != "" {
				return resolvedWorkspaceInfo{ProjectID: resolvedID, WorkspaceName: disp}
			}
		}
		// accept reports whether a URI/path match may be used for this trajectory.
		accept := func(e uriEntry) bool {
			return !hasKnownID || e.id == "" || e.id == resolvedID
		}
		for _, wsURI := range workspaceURIs {
			if wsURI == "" {
				continue
			}
			norm := normalizeURI(wsURI)
			if e, ok := byURI[norm]; ok && accept(e) {
				if resolvedID == "" {
					resolvedID = e.id
				}
				return resolvedWorkspaceInfo{ProjectID: resolvedID, WorkspaceName: e.name}
			}
			if tPath := uriToPath(norm); tPath != "" {
				cleanT := canonicalLocalPathKey(tPath)
				if e, ok := byPath[cleanT]; ok && accept(e) {
					if resolvedID == "" {
						resolvedID = e.id
					}
					return resolvedWorkspaceInfo{ProjectID: resolvedID, WorkspaceName: e.name}
				}
				if len(aliases) > 0 {
					if a, ok := aliases[normalizeWorkspaceKey(tPath)]; ok && a != "" {
						return resolvedWorkspaceInfo{ProjectID: resolvedID, WorkspaceName: a}
					}
				}
			}
			if len(aliases) > 0 && norm != "" {
				if a, ok := aliases[normalizeWorkspaceKey(norm)]; ok && a != "" {
					return resolvedWorkspaceInfo{ProjectID: resolvedID, WorkspaceName: a}
				}
			}
		}
		return resolvedWorkspaceInfo{ProjectID: resolvedID}
	}
}

// BuildWorkspaceDisplayNameResolver returns a fast lookup closure that resolves
// a trajectory's projectID and official project display name (Alias or Name)
// from its projectId and/or workspaceURIs without per-trajectory RPC calls.
func (p *Proxy) BuildWorkspaceDisplayNameResolver() func(projectID string, workspaceURIs []string) (string, string) {
	resolve := p.BuildWorkspaceResolver()
	return func(projectID string, workspaceURIs []string) (string, string) {
		res := resolve(projectID, workspaceURIs, nil)
		return res.ProjectID, res.WorkspaceName
	}
}

// FindProjectIDForWorkspaces matches workspace URIs against known projects and returns the project ID.
func (p *Proxy) FindProjectIDForWorkspaces(workspaceURIs []string) string {
	if len(workspaceURIs) == 0 {
		return ""
	}
	cfgProjects := geminiConfigProjectItemsFromSnapshot(loadGeminiConfigSnapshot())
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	projects, err := p.getProjectsCtx(ctx)
	cancel()
	if err != nil || len(projects) == 0 {
		projects = cfgProjects
	}
	return matchProjectIDFromProjects(workspaceURIs, projects, cfgProjects)
}

func parseRemoteURIAuthorityAndPath(raw string) (scheme, authority, pathPart string, ok bool) {
	s := strings.TrimSpace(raw)
	idx := strings.Index(s, "://")
	if idx <= 0 {
		return "", "", "", false
	}
	scheme = strings.ToLower(s[:idx])
	if scheme != "vscode-remote" && scheme != "ssh" {
		return "", "", "", false
	}
	rest := s[idx+3:]
	slash := strings.IndexByte(rest, '/')
	if slash <= 0 {
		return "", "", "", false
	}
	authority = rest[:slash]
	pathPart = rest[slash:]
	if authority == "" || pathPart == "" {
		return "", "", "", false
	}
	return scheme, authority, pathPart, true
}

func sameRemoteURI(a, b string) bool {
	if !isRemoteURI(a) || !isRemoteURI(b) {
		return false
	}
	normA := normalizeURI(a)
	normB := normalizeURI(b)
	if normA == normB {
		return true
	}
	schemeA, authA, pathA, okA := parseRemoteURIAuthorityAndPath(normA)
	schemeB, authB, pathB, okB := parseRemoteURIAuthorityAndPath(normB)
	if !okA || !okB || schemeA != schemeB {
		return false
	}
	unescape := func(s string) string {
		if u, err := url.PathUnescape(s); err == nil {
			return u
		}
		return s
	}
	splitAuth := func(auth string) (user, host string) {
		if at := strings.LastIndexByte(auth, '@'); at >= 0 {
			return unescape(auth[:at]), strings.ToLower(unescape(auth[at+1:]))
		}
		return "", strings.ToLower(unescape(auth))
	}
	userA, hostA := splitAuth(authA)
	userB, hostB := splitAuth(authB)
	if userA != userB || hostA != hostB {
		return false
	}
	return strings.TrimSuffix(unescape(pathA), "/") == strings.TrimSuffix(unescape(pathB), "/")
}

func matchProjectIDFromProjects(workspaceURIs []string, projects []ProjectItem, cfgProjects []ProjectItem) string {
	matchList := func(wsURI string, targetNorm, targetPath, cleanTarget string, targetRemote bool, list []ProjectItem) string {
		for _, prj := range list {
			if prj.ID == "" {
				continue
			}
			if targetRemote {
				if sameRemoteURI(prj.URI, wsURI) {
					return prj.ID
				}
				continue
			}
			if isRemoteURI(prj.URI) {
				continue
			}
			if normalizeURI(prj.URI) == targetNorm || sameLocalPath(uriToPath(prj.URI), targetPath) || (prj.Path != "" && canonicalLocalPathKey(prj.Path) == cleanTarget) {
				return prj.ID
			}
		}
		return ""
	}
	for _, wsURI := range workspaceURIs {
		if wsURI == "" {
			continue
		}
		targetRemote := isRemoteURI(wsURI)
		targetNorm := normalizeURI(wsURI)
		targetPath := uriToPath(targetNorm)
		cleanTarget := canonicalLocalPathKey(targetPath)
		if id := matchList(wsURI, targetNorm, targetPath, cleanTarget, targetRemote, projects); id != "" {
			return id
		}
		if id := matchList(wsURI, targetNorm, targetPath, cleanTarget, targetRemote, cfgProjects); id != "" {
			return id
		}
	}
	return ""
}

// HandleProjects handles GET /gateway/projects.
// Query options:
//   - default: active (non-archived) projects only
//   - ?include_archived=1 (or true): both active and archived projects
//   - ?archived=only (or 1/true): archived projects only
func (p *Proxy) HandleProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if p.CloudBackend() == "" {
		p.NudgeRemoteProbe()
	}

	q := r.URL.Query()
	includeArchived := q.Get("include_archived") == "1" || strings.EqualFold(q.Get("include_archived"), "true")
	archivedParam := strings.TrimSpace(q.Get("archived"))
	archivedOnly := strings.EqualFold(archivedParam, "only") || archivedParam == "1" || strings.EqualFold(archivedParam, "true")

	var (
		projects []ProjectItem
		err      error
	)
	if includeArchived || archivedOnly {
		all, allErr := p.getAllProjectsCtx(r.Context())
		err = allErr
		if err == nil {
			if archivedOnly {
				projects = make([]ProjectItem, 0)
				for _, prj := range all {
					if prj.Archived {
						projects = append(projects, prj)
					}
				}
			} else {
				projects = all
			}
		}
	} else {
		projects, err = p.getProjectsCtx(r.Context())
	}
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		errBytes, _ := json.Marshal(map[string]string{"error": err.Error()})
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(errBytes)))
		w.WriteHeader(http.StatusInternalServerError)
		w.Write(errBytes)
		return
	}

	data, err := json.Marshal(projects)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

var (
	workspaceAliasesMu sync.RWMutex
)

// modelEnumMap maps friendly model IDs or aliases to upstream Protobuf enum names.
var modelEnumMap = map[string]string{
	"gemini":                        "MODEL_PLACEHOLDER_M318",
	"gemini-flash":                  "MODEL_PLACEHOLDER_M318",
	"gemini-4-carbon":               "MODEL_PLACEHOLDER_M427",
	"gemini-4-carbon-high":          "MODEL_PLACEHOLDER_M427",
	"gemini-4-carbon-medium":        "MODEL_PLACEHOLDER_M437",
	"gemini-4-carbon-low":           "MODEL_PLACEHOLDER_M438",
	"gemini-4-argon":                "MODEL_PLACEHOLDER_M417",
	"gemini-4-argon-high":           "MODEL_PLACEHOLDER_M417",
	"gemini-4-argon-medium":         "MODEL_PLACEHOLDER_M418",
	"gemini-4-argon-low":            "MODEL_PLACEHOLDER_M419",
	"gemini-4-neon":                 "MODEL_PLACEHOLDER_M532",
	"gemini-4-neon-xhigh":           "MODEL_PLACEHOLDER_M535",
	"gemini-4-neon-high":            "MODEL_PLACEHOLDER_M532",
	"gemini-4-neon-medium":          "MODEL_PLACEHOLDER_M533",
	"gemini-4-neon-low":             "MODEL_PLACEHOLDER_M534",
	"gemini-4-hydrogen-xhigh":       "MODEL_PLACEHOLDER_M528",
	"gemini-4-hydrogen-high":        "MODEL_PLACEHOLDER_M525",
	"gemini-4-hydrogen-medium":      "MODEL_PLACEHOLDER_M526",
	"gemini-4-hydrogen-low":         "MODEL_PLACEHOLDER_M527",
	"gemini-4-hydrogen-tiered-high": "MODEL_PLACEHOLDER_M530",
	"gemini-4-hydrogen-tiered-xhigh": "MODEL_PLACEHOLDER_M531",
	"gemini-pro-orchestrator-neon":  "MODEL_PLACEHOLDER_M537",
	"gemini-pro-orchestrator":       "MODEL_PLACEHOLDER_M667",
	"gemini-pro-orchestrator-argon": "MODEL_PLACEHOLDER_M681",
	"orchestrator-neon":             "MODEL_PLACEHOLDER_M537",
	"orchestrator-carbon":           "MODEL_PLACEHOLDER_M667",
	"orchestrator-argon":            "MODEL_PLACEHOLDER_M681",
	"gemini-flash-worker-agy":       "MODEL_PLACEHOLDER_M669",
	"gemini-3.8-flash":         "MODEL_PLACEHOLDER_M318",
	"gemini-3.8-flash-high":    "MODEL_PLACEHOLDER_M318",
	"gemini-3.8-flash-medium":  "MODEL_PLACEHOLDER_M319",
	"gemini-3.8-flash-low":     "MODEL_PLACEHOLDER_M320",
	"gemini-3.7-flash-high":    "MODEL_PLACEHOLDER_M298",
	"gemini-3.7-flash-medium":  "MODEL_PLACEHOLDER_M299",
	"gemini-3.7-flash-low":     "MODEL_PLACEHOLDER_M300",
	"gemini-3.6-flash-high":    "MODEL_PLACEHOLDER_M71",
	"gemini-3.6-flash-medium":  "MODEL_PLACEHOLDER_M72",
	"gemini-3.6-flash-low":     "MODEL_PLACEHOLDER_M73",
	"gemini-pro-agent":         "MODEL_PLACEHOLDER_M16",
	"gemini-3.1-pro-low":       "MODEL_PLACEHOLDER_M36",
	"gemini-3.1-pro-high":      "MODEL_PLACEHOLDER_M37",
	"gemini-2.5-pro":           "MODEL_PLACEHOLDER_M318",
	"gemini-2.5-flash":         "MODEL_PLACEHOLDER_M318",
	"claude":                   "MODEL_PLACEHOLDER_M26",
	"claude-opus":              "MODEL_PLACEHOLDER_M26",
	"claude-opus-5-5":          "MODEL_PLACEHOLDER_M402",
	"claude-opus-5-5-high":     "MODEL_PLACEHOLDER_M402",
	"claude-opus-5-5-medium":   "MODEL_PLACEHOLDER_M401",
	"claude-opus-5-5-low":      "MODEL_PLACEHOLDER_M400",
	"claude-sonnet-5-5":        "MODEL_PLACEHOLDER_M405",
	"claude-sonnet-5-5-high":   "MODEL_PLACEHOLDER_M405",
	"claude-sonnet-5-5-medium": "MODEL_PLACEHOLDER_M404",
	"claude-sonnet-5-5-low":    "MODEL_PLACEHOLDER_M403",
	"claude-opus-4-6-thinking": "MODEL_PLACEHOLDER_M26",
	"claude-sonnet-4-6":        "MODEL_PLACEHOLDER_M35",
	"claude-3-7-sonnet":        "MODEL_PLACEHOLDER_M26",
	"claude-3-5-sonnet":        "MODEL_PLACEHOLDER_M26",
	"gpt-oss-120b-medium":      "MODEL_OPENAI_GPT_OSS_120B_MEDIUM",
}

// enumToCanonicalMap maps upstream Protobuf enum names to canonical model identifiers.
var enumToCanonicalMap = map[string]string{
	"MODEL_PLACEHOLDER_M402":           "claude-opus-5-5-high",
	"MODEL_PLACEHOLDER_M401":           "claude-opus-5-5-medium",
	"MODEL_PLACEHOLDER_M400":           "claude-opus-5-5-low",
	"MODEL_PLACEHOLDER_M405":           "claude-sonnet-5-5-high",
	"MODEL_PLACEHOLDER_M404":           "claude-sonnet-5-5-medium",
	"MODEL_PLACEHOLDER_M403":           "claude-sonnet-5-5-low",
	"MODEL_PLACEHOLDER_M26":            "claude-opus-4-6-thinking",
	"MODEL_PLACEHOLDER_M35":            "claude-sonnet-4-6",
	"MODEL_PLACEHOLDER_M537":           "gemini-pro-orchestrator-neon",
	"MODEL_PLACEHOLDER_M667":           "gemini-pro-orchestrator",
	"MODEL_PLACEHOLDER_M681":           "gemini-pro-orchestrator-argon",
	"MODEL_PLACEHOLDER_M669":           "gemini-flash-worker-agy",
	"MODEL_PLACEHOLDER_M535":           "gemini-4-neon-xhigh",
	"MODEL_PLACEHOLDER_M532":           "gemini-4-neon-high",
	"MODEL_PLACEHOLDER_M533":           "gemini-4-neon-medium",
	"MODEL_PLACEHOLDER_M534":           "gemini-4-neon-low",
	"MODEL_PLACEHOLDER_M531":           "gemini-4-hydrogen-xhigh",
	"MODEL_PLACEHOLDER_M530":           "gemini-4-hydrogen-high",
	"MODEL_PLACEHOLDER_M528":           "gemini-4-hydrogen-xhigh",
	"MODEL_PLACEHOLDER_M525":           "gemini-4-hydrogen-high",
	"MODEL_PLACEHOLDER_M526":           "gemini-4-hydrogen-medium",
	"MODEL_PLACEHOLDER_M527":           "gemini-4-hydrogen-low",
	"MODEL_PLACEHOLDER_M427":           "gemini-4-carbon-high",
	"MODEL_PLACEHOLDER_M437":           "gemini-4-carbon-medium",
	"MODEL_PLACEHOLDER_M438":           "gemini-4-carbon-low",
	"MODEL_PLACEHOLDER_M420":           "gemini-4-carbon-high",
	"MODEL_PLACEHOLDER_M421":           "gemini-4-carbon-medium",
	"MODEL_PLACEHOLDER_M422":           "gemini-4-carbon-low",
	"MODEL_PLACEHOLDER_M417":           "gemini-4-argon-high",
	"MODEL_PLACEHOLDER_M418":           "gemini-4-argon-medium",
	"MODEL_PLACEHOLDER_M419":           "gemini-4-argon-low",
	"MODEL_PLACEHOLDER_M318":           "gemini-3.8-flash-high",
	"MODEL_PLACEHOLDER_M319":           "gemini-3.8-flash-medium",
	"MODEL_PLACEHOLDER_M320":           "gemini-3.8-flash-low",
	"MODEL_PLACEHOLDER_M298":           "gemini-3.7-flash-high",
	"MODEL_PLACEHOLDER_M299":           "gemini-3.7-flash-medium",
	"MODEL_PLACEHOLDER_M300":           "gemini-3.7-flash-low",
	"MODEL_PLACEHOLDER_M71":            "gemini-3.6-flash-high",
	"MODEL_PLACEHOLDER_M72":            "gemini-3.6-flash-medium",
	"MODEL_PLACEHOLDER_M73":            "gemini-3.6-flash-low",
	"MODEL_PLACEHOLDER_M16":            "gemini-pro-agent",
	"MODEL_PLACEHOLDER_M36":            "gemini-3.1-pro-low",
	"MODEL_PLACEHOLDER_M37":            "gemini-3.1-pro-high",
	"MODEL_GOOGLE_GEMINI_2_5_PRO":      "gemini-3.8-flash-high",
	"MODEL_GOOGLE_GEMINI_2_5_FLASH":    "gemini-3.8-flash-high",
	"MODEL_OPENAI_GPT_OSS_120B_MEDIUM": "gpt-oss-120b-medium",
}
