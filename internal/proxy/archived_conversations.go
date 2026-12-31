package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type archivedCandidate struct {
	id           string
	raw          json.RawMessage
	sortTime     time.Time
	title        string
	workspace    string
	projectID    string
	workspaceURI string
}

type archivedSummaryProbe struct {
	Summary                  string      `json:"summary"`
	Status                   string      `json:"status"`
	StepCount                int         `json:"stepCount"`
	CreatedTime              string      `json:"createdTime"`
	LastModified             string      `json:"lastModifiedTime"`
	LastUserInputTime        string      `json:"lastUserInputTime"`
	TrajectoryType           string      `json:"trajectoryType"`
	Source                   interface{} `json:"source"`
	ProjectID                string      `json:"projectId"`
	HideFromConversationList bool        `json:"hideFromConversationList"`
	CLIInvocationMode        interface{} `json:"cliInvocationMode"`
	InteractionMode          interface{} `json:"interactionMode"`
	Cloud                    bool        `json:"cloud"`
	Archived                 *bool       `json:"archived"`
	IsSideQuestion           bool        `json:"isSideQuestion"`
	ForkParentConversationID string      `json:"forkParentConversationId"`
	ParentConversationID     string      `json:"parentConversationId"`
	RootConversationID       string      `json:"rootConversationId"`
	NestingDepth             int         `json:"nestingDepth"`
	WorkspaceURIs            []string    `json:"workspaceUris"`
	Annotations              *struct {
		Title                string `json:"title"`
		Archived             *bool  `json:"archived"`
		ProjectID            string `json:"projectId"`
		InteractivelyResumed bool   `json:"interactivelyResumed"`
	} `json:"annotations"`
	Trajectory *struct {
		Annotations *struct {
			Title    string `json:"title"`
			Archived *bool  `json:"archived"`
		} `json:"annotations"`
	} `json:"trajectory"`
	Workspaces []struct {
		WorkspaceFolderAbsoluteURI string `json:"workspaceFolderAbsoluteUri"`
	} `json:"workspaces"`
	TrajectoryMetadata *struct {
		Source               interface{}            `json:"source"`
		ParentConversationID string                 `json:"parentConversationId"`
		RootConversationID   string                 `json:"rootConversationId"`
		IsBattleModeFork     bool                   `json:"isBattleModeFork"`
		SubagentSpec         json.RawMessage        `json:"subagentSpec"`
		AgentScript          json.RawMessage        `json:"agentScript"`
		NestingDepth         int                    `json:"nestingDepth"`
		TrajectoryType       string                 `json:"trajectoryType"`
		ProjectID            string                 `json:"projectId"`
		InteractionMode      interface{}            `json:"interactionMode"`
		WorkspaceURIs        []string               `json:"workspaceUris"`
		SourceMetadata       map[string]interface{} `json:"sourceMetadata"`
	} `json:"trajectoryMetadata"`
}

func (p *archivedSummaryProbe) isStandaloneFork(id string) bool {
	return strings.TrimSpace(p.ForkParentConversationID) != "" || (id != "" && isKnownStandaloneCascade(id))
}

func (p *archivedSummaryProbe) isHiddenForUpstream(id string, isCLIUpstream bool, diskAnnPID string, hMeta hierarchyMeta) bool {
	if p.isStandaloneFork(id) || hMeta.isStandaloneFork {
		return false
	}
	resumed := (p.Annotations != nil && p.Annotations.InteractivelyResumed) || hMeta.interactivelyResumed
	if (!resumed && (p.HideFromConversationList || isOneShotCLIInvocationModeValue(p.CLIInvocationMode) || hMeta.hiddenAlways)) ||
		isSubagentSourceValue(p.Source) || hMeta.hasSubagentOrScript {
		return true
	}
	isCLISrc := isCLISourceValue(p.Source) || (p.TrajectoryMetadata != nil && isCLISourceValue(p.TrajectoryMetadata.Source))
	if m := p.TrajectoryMetadata; m != nil {
		if !resumed && isSourceMetadataHidden(m.SourceMetadata) {
			return true
		}
		if sourceMetadataHasToolOrigin(m.SourceMetadata) {
			rid := strings.TrimSpace(m.RootConversationID)
			if rid == "" {
				rid = strings.TrimSpace(p.RootConversationID)
			}
			if rid != "" && rid != id {
				return true
			}
		}
		if !resumed && isCLISrc && (isNonInteractiveModeValue(m.InteractionMode) || isNonInteractiveModeValue(p.InteractionMode)) {
			return true
		}
	} else if !resumed && isCLISrc && isNonInteractiveModeValue(p.InteractionMode) {
		return true
	}
	if !isCLIUpstream && !resumed {
		summaryAnnPID := ""
		if p.Annotations != nil {
			summaryAnnPID = strings.TrimSpace(p.Annotations.ProjectID)
		}
		summaryMetaPID := ""
		if p.TrajectoryMetadata != nil {
			summaryMetaPID = strings.TrimSpace(p.TrajectoryMetadata.ProjectID)
		}
		if summaryMetaPID == "" {
			summaryMetaPID = strings.TrimSpace(p.ProjectID)
		}
		summaryDefCLI := false
		if isCLISrc {
			if summaryAnnPID != "" {
				summaryDefCLI = summaryAnnPID == defaultCLIProjectID
			} else if summaryMetaPID == defaultCLIProjectID {
				summaryDefCLI = true
			}
		}
		if isDefaultCLISessionWithOverrides(summaryDefCLI, hMeta.defaultCLIProject, summaryAnnPID, diskAnnPID, summaryMetaPID) {
			return true
		}
	}
	return false
}

func (p *archivedSummaryProbe) isSubagent(id string) bool {
	if p.isStandaloneFork(id) {
		return false
	}
	if strings.TrimSpace(p.ParentConversationID) != "" || p.NestingDepth > 0 {
		return true
	}
	m := p.TrajectoryMetadata
	if m == nil {
		return false
	}
	if strings.TrimSpace(m.ParentConversationID) != "" || m.IsBattleModeFork || m.NestingDepth > 0 {
		return true
	}
	if len(m.SubagentSpec) > 0 && string(bytes.TrimSpace(m.SubagentSpec)) != "null" {
		return true
	}
	if isSubagentAgentScriptRaw(m.AgentScript) {
		return true
	}
	return false
}

func (p *archivedSummaryProbe) isSideQuestion(id string) bool {
	if isKnownStandaloneCascade(id) {
		return false
	}
	if p.IsSideQuestion || defaultBtwTracker.isSideQuestion(id) {
		return true
	}
	if p.TrajectoryType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
		return true
	}
	if p.TrajectoryMetadata != nil && p.TrajectoryMetadata.TrajectoryType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
		return true
	}
	return false
}

func (p *archivedSummaryProbe) workspaceURIs() []string {
	var uris []string
	if p.TrajectoryMetadata != nil {
		for _, u := range p.TrajectoryMetadata.WorkspaceURIs {
			if strings.TrimSpace(u) != "" {
				uris = append(uris, u)
			}
		}
	}
	if len(uris) == 0 {
		for _, u := range p.WorkspaceURIs {
			if strings.TrimSpace(u) != "" {
				uris = append(uris, u)
			}
		}
	}
	if len(uris) == 0 {
		for _, w := range p.Workspaces {
			if strings.TrimSpace(w.WorkspaceFolderAbsoluteURI) != "" {
				uris = append(uris, w.WorkspaceFolderAbsoluteURI)
			}
		}
	}
	return uris
}

// HandleGetArchivedConversations serves GET /gateway/conversations/archived with on-demand
// filtering, sorting, and pagination so clients with thousands of archived sessions never
// download or enrich the full archive during normal active-list syncing.
//
// Query parameters:
//   - limit: page size (default 50, clamped to 1..200)
//   - offset: pagination offset (default 0, >= 0)
//   - q: optional case-insensitive substring search (title, summary, workspace, projectId, id)
//   - workspace: optional workspaceName or projectId filter
//   - sort: "created", "last_prompt", or "activity" (default "activity")
func (p *Proxy) HandleGetArchivedConversations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	q := r.URL.Query()
	limit := 50
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil {
			limit = n
		}
	}
	if limit < 1 {
		limit = 1
	} else if limit > 200 {
		limit = 200
	}

	offset := 0
	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		if n, err := strconv.Atoi(rawOffset); err == nil && n >= 0 {
			offset = n
		}
	}

	searchQuery := strings.ToLower(strings.TrimSpace(q.Get("q")))
	workspaceFilter := strings.ToLower(strings.TrimSpace(q.Get("workspace")))
	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	sortByCreated := sortMode == "created" || sortMode == "createdtime" || sortMode == "created_at" || sortMode == "creation" || sortMode == "manual"
	sortByLastPrompt := sortMode == "last_prompt" || sortMode == "last_user_prompt" || sortMode == "lastprompt" || sortMode == "prompt"

	listCtx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	var (
		entries      map[string]json.RawMessage
		port         int
		token        string
		usedFallback bool
	)

	if p.insp != nil {
		if info := p.insp.Current(); info != nil && info.Port > 0 {
			port, token = info.Port, info.CSRFToken
			if snapEntries, _, err := p.fetchAllTrajectoriesEntriesMaxAge(listCtx, port, token, 10*time.Second); err == nil && snapEntries != nil {
				entries = snapEntries
			}
		}
	}

	if entries == nil {
		if r.Context().Err() != nil {
			return
		}
		fbCtx, fbCancel := context.WithTimeout(r.Context(), getAllTrajectoriesSQLiteFallbackBudget)
		localSummaries, lerr := FetchLocalConversationSummariesForDB(fbCtx, p.getAntigravityDBPath())
		fbCancel()
		if lerr == nil && len(localSummaries) > 0 {
			entries = make(map[string]json.RawMessage, len(localSummaries))
			for id, s := range localSummaries {
				if b, merr := json.Marshal(s); merr == nil {
					entries[id] = b
				}
			}
			w.Header().Set("X-Gateway-Fallback", "sqlite")
			usedFallback = true
		} else {
			writeJSONOK(w, map[string]interface{}{
				"trajectorySummaries": map[string]json.RawMessage{},
				"orderedIds":          []string{},
				"total":               0,
				"offset":              offset,
				"limit":               limit,
				"hasMore":             false,
				"nextOffset":          offset,
			})
			return
		}
	}

	// Pre-check disk conversation IDs across all candidate data dirs so zombie filtering stays O(1) per entry.
	loadedConvDirs := loadExistingDiskConvDirs(p.antigravityHomeCandidates())
	hasMatchedDiskConv := false
	if len(loadedConvDirs) > 0 {
		for id := range entries {
			if diskConvDirsContain(loadedConvDirs, id) {
				hasMatchedDiskConv = true
				break
			}
		}
	}

	needWorkspaceResolve := searchQuery != "" || workspaceFilter != ""
	var resolveWorkspace func(string, []string, map[string]interface{}) resolvedWorkspaceInfo
	if needWorkspaceResolve {
		resolveWorkspace = p.BuildWorkspaceResolver()
	}

	isCLIUpstream := p.isCLIUpstreamForVisibility()
	annHomeCandidates := p.antigravityHomeCandidates()

	// Collect in-memory known subagent & hidden visibility metadata (matching enrichRawTrajectoriesEntries)
	// so archived subagents and hidden CLI tasks never inflate `total` and then vanish during page enrichment.
	knownSubagentIDs := make(map[string]struct{})
	for _, children := range snapshotSubagentLinks() {
		for _, cid := range children {
			knownSubagentIDs[cid] = struct{}{}
		}
	}
	localVisMeta := snapshotLocalVisibilityMetaCtx(listCtx, p.getAntigravityDBPath())
	if localVisMeta == nil {
		localVisMeta = snapshotHierarchyCacheReadOnly()
	}
	for cid, entry := range localVisMeta {
		if entry.isStandaloneFork || isKnownStandaloneCascade(cid) {
			continue
		}
		if entry.parentID != "" || entry.depth > 0 || entry.hasSubagentOrScript {
			knownSubagentIDs[cid] = struct{}{}
		}
	}

	candidates := make([]archivedCandidate, 0, 128)
	now := time.Now()

	for id, raw := range entries {
		if len(raw) == 0 || IsDeletedCascade(id) {
			continue
		}
		var probe archivedSummaryProbe
		if err := json.Unmarshal(raw, &probe); err != nil {
			continue
		}
		if probe.isSideQuestion(id) || probe.isSubagent(id) {
			continue
		}
		hMeta := localVisMeta[id]
		if _, isKnownSub := knownSubagentIDs[id]; isKnownSub && !probe.isStandaloneFork(id) && !hMeta.isStandaloneFork {
			continue
		}
		diskAnnPID := ""
		probeIsCLISrc := isCLISourceValue(probe.Source) || (probe.TrajectoryMetadata != nil && isCLISourceValue(probe.TrajectoryMetadata.Source))
		if !isCLIUpstream && (probe.Annotations == nil || strings.TrimSpace(probe.Annotations.ProjectID) == "") &&
			!probe.Cloud && !p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id) &&
			(hMeta.defaultCLIProject ||
				(probeIsCLISrc && ((probe.TrajectoryMetadata != nil && strings.TrimSpace(probe.TrajectoryMetadata.ProjectID) == defaultCLIProjectID) ||
					strings.TrimSpace(probe.ProjectID) == defaultCLIProjectID))) {
			diskAnnPID = readAnnotationFieldsInDirs(annHomeCandidates, id).projectID
		}
		if probe.isHiddenForUpstream(id, isCLIUpstream, diskAnnPID, hMeta) {
			continue
		}

		// Determine archived flag (upstream annotations first, then top-level archived, then disk .pbtxt fallback).
		isArchived := false
		if probe.Annotations != nil && probe.Annotations.Archived != nil {
			isArchived = *probe.Annotations.Archived
		} else if probe.Archived != nil {
			isArchived = *probe.Archived
		} else if diskArchived, found := readAnnotationArchived(id); found && diskArchived {
			isArchived = true
		}
		if !isArchived {
			continue
		}

		// Skip half-deleted zombies matching filterDeletedZombieSummaries invariants.
		// Cloud and opted-in Remote Control conversations do not have local conversations/<id>.db files and must never be treated as zombies.
		isRemote := probe.Cloud || p.IsCloudCascade(id) || p.IsRemoteControlCascade(id)
		if hasMatchedDiskConv && !isRemote {
			if !diskConvDirsContain(loadedConvDirs, id) && cascadeIDRe.MatchString(id) && probe.StepCount > 0 && probe.Status != "CASCADE_RUN_STATUS_RUNNING" {
				tsStr := firstNonEmpty(probe.LastModified, probe.CreatedTime)
				if tsStr != "" {
					if modT, perr := parseTime(tsStr); perr == nil && now.Sub(modT) > deletedZombieGracePeriod {
						if existsNow, hitDir := hasBackingConversationInAnyDir(loadedConvDirs, id); existsNow {
							invalidateCachedDiskConvIDs(hitDir)
						} else {
							continue
						}
					}
				}
			}
		}

		var title string
		if probe.Annotations != nil && strings.TrimSpace(probe.Annotations.Title) != "" {
			title = strings.TrimSpace(probe.Annotations.Title)
		} else if probe.Trajectory != nil && probe.Trajectory.Annotations != nil && strings.TrimSpace(probe.Trajectory.Annotations.Title) != "" {
			title = strings.TrimSpace(probe.Trajectory.Annotations.Title)
		} else {
			title = strings.TrimSpace(probe.Summary)
		}

		var wsName, projectID, wsURI string
		if needWorkspaceResolve {
			uris := probe.workspaceURIs()
			if len(uris) > 0 {
				wsURI = uris[0]
			}
			var sourceMeta map[string]interface{}
			if probe.TrajectoryMetadata != nil {
				projectID = strings.TrimSpace(probe.TrajectoryMetadata.ProjectID)
				sourceMeta = probe.TrajectoryMetadata.SourceMetadata
			}
			wsRes := resolveWorkspace(projectID, uris, sourceMeta)
			wsName = strings.TrimSpace(wsRes.WorkspaceName)
			if projectID == "" {
				projectID = strings.TrimSpace(wsRes.ProjectID)
			}
		}

		if workspaceFilter != "" {
			if strings.ToLower(wsName) != workspaceFilter && strings.ToLower(projectID) != workspaceFilter {
				continue
			}
		}

		if searchQuery != "" {
			haystack := strings.ToLower(title + "\n" + probe.Summary + "\n" + wsName + "\n" + projectID + "\n" + wsURI + "\n" + id)
			if !strings.Contains(haystack, searchQuery) {
				// Fallback to disk .pbtxt title or cached translated/sanitized title if present.
				diskTitle := readAnnotationTitle(id)
				cachedTitle := getCachedCascadeTitleAny(id)
				if (diskTitle == "" || !strings.Contains(strings.ToLower(diskTitle), searchQuery)) &&
					(cachedTitle == "" || !strings.Contains(strings.ToLower(cachedTitle), searchQuery)) {
					continue
				}
			}
		}

		var sortTime time.Time
		if sortByCreated {
			if probe.CreatedTime != "" {
				sortTime, _ = parseTime(probe.CreatedTime)
			}
			if sortTime.IsZero() && probe.LastModified != "" {
				sortTime, _ = parseTime(probe.LastModified)
			}
		} else if sortByLastPrompt {
			if probe.LastUserInputTime != "" {
				sortTime, _ = parseTime(probe.LastUserInputTime)
			}
			if sortTime.IsZero() && probe.LastModified != "" {
				sortTime, _ = parseTime(probe.LastModified)
			}
			if sortTime.IsZero() && probe.CreatedTime != "" {
				sortTime, _ = parseTime(probe.CreatedTime)
			}
		} else {
			if probe.LastModified != "" {
				sortTime, _ = parseTime(probe.LastModified)
			}
			if sortTime.IsZero() && probe.CreatedTime != "" {
				sortTime, _ = parseTime(probe.CreatedTime)
			}
		}

		candidates = append(candidates, archivedCandidate{
			id:           id,
			raw:          raw,
			sortTime:     sortTime,
			title:        title,
			workspace:    wsName,
			projectID:    projectID,
			workspaceURI: wsURI,
		})
	}

	sort.Slice(candidates, func(i, j int) bool {
		if !candidates[i].sortTime.Equal(candidates[j].sortTime) {
			return candidates[i].sortTime.After(candidates[j].sortTime)
		}
		return candidates[i].id < candidates[j].id
	})

	total := len(candidates)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := candidates[offset:end]

	orderedIDs := make([]string, 0, len(page))
	pageSummaries := make(map[string]json.RawMessage, len(page))

	if len(page) > 0 {
		subsetRaw := make(map[string]json.RawMessage, len(page))
		for _, c := range page {
			subsetRaw[c.id] = c.raw
		}
		subsetBytes, merr := json.Marshal(subsetRaw)
		if merr == nil {
			rawMap := map[string]json.RawMessage{
				"trajectorySummaries": subsetBytes,
			}
			if !usedFallback {
				_, perID, _, err := p.enrichRawTrajectoriesMap(listCtx, rawMap, port, token, true, false, false, false, extractRequestLangHint(r))
				if err == nil && perID != nil {
					for _, c := range page {
						if enriched, ok := perID[c.id]; ok {
							pageSummaries[c.id] = enriched
							orderedIDs = append(orderedIDs, c.id)
						}
					}
				}
			}
		}
		// Fallback to raw entries if enrichment skipped or sqlite fallback was used.
		if len(orderedIDs) == 0 {
			for _, c := range page {
				pageSummaries[c.id] = sanitizeVisibleRawSummaryForClients(c.raw)
				orderedIDs = append(orderedIDs, c.id)
			}
		}
	}

	hasMore := end < total
	nextOffset := end

	writeJSONOK(w, map[string]interface{}{
		"trajectorySummaries": pageSummaries,
		"orderedIds":          orderedIDs,
		"total":               total,
		"offset":              offset,
		"limit":               limit,
		"hasMore":             hasMore,
		"nextOffset":          nextOffset,
	})
}
