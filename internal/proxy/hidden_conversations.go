package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
)

const (
	defaultCLIProjectID            = "default-cli-project"
	cortexTrajectorySourceCLI      = "CORTEX_TRAJECTORY_SOURCE_CLI"
	cortexTrajectorySourceSubagent = "CORTEX_TRAJECTORY_SOURCE_SUBAGENT"
	cliInvocationModePrint         = "CLI_INVOCATION_MODE_PRINT"
	cliInvocationModeStreamJSON    = "CLI_INVOCATION_MODE_STREAM_JSON"
	interactionModeNonInteractive  = "INTERACTION_MODE_NON_INTERACTIVE"
)

func isOneShotCLIInvocationModeValue(v interface{}) bool {
	switch x := v.(type) {
	case string:
		up := strings.ToUpper(strings.TrimSpace(x))
		return up == cliInvocationModePrint || up == cliInvocationModeStreamJSON || up == "PRINT" || up == "STREAM_JSON"
	case float64:
		return int(x) == 1 || int(x) == 2
	case int:
		return x == 1 || x == 2
	case int64:
		return x == 1 || x == 2
	case json.Number:
		n, err := x.Int64()
		return err == nil && (n == 1 || n == 2)
	default:
		return false
	}
}

func isCLISourceValue(v interface{}) bool {
	switch x := v.(type) {
	case string:
		up := strings.ToUpper(strings.TrimSpace(x))
		return up == cortexTrajectorySourceCLI || up == "CLI"
	case float64:
		return int(x) == 17
	case int:
		return x == 17
	case int64:
		return x == 17
	case json.Number:
		n, err := x.Int64()
		return err == nil && n == 17
	default:
		return false
	}
}

func isSubagentSourceValue(v interface{}) bool {
	switch x := v.(type) {
	case string:
		up := strings.ToUpper(strings.TrimSpace(x))
		return up == cortexTrajectorySourceSubagent || up == "SUBAGENT"
	case float64:
		return int(x) == 16
	case int:
		return x == 16
	case int64:
		return x == 16
	case json.Number:
		n, err := x.Int64()
		return err == nil && n == 16
	default:
		return false
	}
}

func isNonInteractiveModeValue(v interface{}) bool {
	switch x := v.(type) {
	case string:
		up := strings.ToUpper(strings.TrimSpace(x))
		return up == interactionModeNonInteractive || up == "NON_INTERACTIVE"
	case float64:
		return int(x) == 2
	case int:
		return x == 2
	case int64:
		return x == 2
	case json.Number:
		n, err := x.Int64()
		return err == nil && n == 2
	default:
		return false
	}
}

func mapBoolField(m map[string]interface{}, keys ...string) bool {
	for _, k := range keys {
		if b, ok := m[k].(bool); ok && b {
			return true
		}
	}
	return false
}

// isSubagentAgentScriptValue reports whether an agentScript field explicitly marks a
// subagent/hidden script (hidden=true or subagent=true).
// Antigravity 2.43+ omits mainAgent/subagent/hidden booleans in live GetAllCascadeTrajectories
// summaries and only serializes {"name": "..."} for top-level custom-agent conversations, so an
// agentScript object without explicit hidden/subagent flags must not hide the conversation here;
// SQLite raw_summary hints (hasSubagentOrScript) remain the ground-truth backstop for genuine
// subagent/hidden scripts.
func isSubagentAgentScriptValue(v interface{}) bool {
	if v == nil {
		return false
	}
	if m, ok := v.(map[string]interface{}); ok && m != nil {
		return mapBoolField(m, "hidden") || mapBoolField(m, "subagent")
	}
	return false
}

func isSubagentAgentScriptRaw(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return false
	}
	var parsed interface{}
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return false
	}
	return isSubagentAgentScriptValue(parsed)
}

// isSummaryInteractivelyResumed reports whether upstream ConversationAnnotations marked this
// conversation as interactively resumed in Desktop (annotations.interactivelyResumed == true).
func isSummaryInteractivelyResumed(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if mapBoolField(s, "interactivelyResumed", "interactively_resumed") {
		return true
	}
	if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
		if mapBoolField(ann, "interactivelyResumed", "interactively_resumed") {
			return true
		}
	}
	return false
}

// summaryMetaProjectID returns the live trajectoryMetadata.projectId (or top-level projectId) if set.
func summaryMetaProjectID(s map[string]interface{}) string {
	if s == nil {
		return ""
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if pid, ok := meta["projectId"].(string); ok && strings.TrimSpace(pid) != "" {
			return strings.TrimSpace(pid)
		}
		if pid, ok := meta["project_id"].(string); ok && strings.TrimSpace(pid) != "" {
			return strings.TrimSpace(pid)
		}
	}
	if pid, ok := s["projectId"].(string); ok && strings.TrimSpace(pid) != "" {
		return strings.TrimSpace(pid)
	}
	if pid, ok := s["project_id"].(string); ok && strings.TrimSpace(pid) != "" {
		return strings.TrimSpace(pid)
	}
	return ""
}

// isSourceMetadataHidden inspects trajectoryMetadata.sourceMetadata (Connect ProtoJSON,
// snake_case, or payload-wrapped) and reports whether upstream explicitly hid this
// conversation from the list or recorded a one-shot CLI invocation mode (`agy -p` / `stream-json`).
func isSourceMetadataHidden(sourceMeta map[string]interface{}) bool {
	if len(sourceMeta) == 0 {
		return false
	}
	if mapBoolField(sourceMeta, "hideFromConversationList", "hide_from_conversation_list") {
		return true
	}
	if isOneShotCLIInvocationModeValue(sourceMeta["cliInvocationMode"]) ||
		isOneShotCLIInvocationModeValue(sourceMeta["cli_invocation_mode"]) {
		return true
	}
	if payload, ok := sourceMeta["payload"].(map[string]interface{}); ok && payload != nil {
		if mapBoolField(payload, "hideFromConversationList", "hide_from_conversation_list") {
			return true
		}
		if isOneShotCLIInvocationModeValue(payload["cliInvocationMode"]) ||
			isOneShotCLIInvocationModeValue(payload["cli_invocation_mode"]) {
			return true
		}
	}
	return false
}

func sourceMetadataHasToolOrigin(sourceMeta map[string]interface{}) bool {
	if len(sourceMeta) == 0 {
		return false
	}
	if tool, ok := sourceMeta["tool"]; ok && tool != nil {
		return true
	}
	if payload, ok := sourceMeta["payload"].(map[string]interface{}); ok && payload != nil {
		if tool, ok := payload["tool"]; ok && tool != nil {
			return true
		}
		if c, _ := payload["case"].(string); c == "tool" && payload["value"] != nil {
			return true
		}
	}
	return false
}

func extractSummarySourceMeta(s map[string]interface{}) map[string]interface{} {
	if s == nil {
		return nil
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if sm, ok := meta["sourceMetadata"].(map[string]interface{}); ok && sm != nil {
			return sm
		}
		if sm, ok := meta["source_metadata"].(map[string]interface{}); ok && sm != nil {
			return sm
		}
	}
	if sm, ok := s["sourceMetadata"].(map[string]interface{}); ok && sm != nil {
		return sm
	}
	return nil
}

func isCLISourceSummaryMap(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if isCLISourceValue(s["source"]) {
		return true
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if isCLISourceValue(meta["source"]) {
			return true
		}
	}
	return false
}

// isHiddenConversationMap reports whether a trajectory summary is unconditionally hidden
// from conversation lists across both Desktop and CLI upstreams (e.g. hideFromConversationList,
// one-shot `agy -p` / `stream-json` CLI invocations, non-interactive CLI runs, subagent source,
// or tool-spawned child cascades such as run_workflow).
// Side questions (/btw) and standalone forked/promoted conversations are never treated as hidden;
// sessions marked interactivelyResumed in Desktop annotations are never hidden by CLI/list-hide flags.
func isHiddenConversationMap(s map[string]interface{}, id string) bool {
	if s == nil || isSideQuestionTrajectoryMap(s, id) || (id != "" && isKnownStandaloneCascade(id)) || isStandaloneForkSummaryMap(s) {
		return false
	}
	resumed := isSummaryInteractivelyResumed(s)
	if !resumed {
		if mapBoolField(s, "hideFromConversationList", "hide_from_conversation_list") {
			return true
		}
		if isOneShotCLIInvocationModeValue(s["cliInvocationMode"]) ||
			isOneShotCLIInvocationModeValue(s["cli_invocation_mode"]) {
			return true
		}
	}
	if isSubagentSourceValue(s["source"]) {
		return true
	}
	if sm := extractSummarySourceMeta(s); sm != nil {
		if !resumed && isSourceMetadataHidden(sm) {
			return true
		}
		if sourceMetadataHasToolOrigin(sm) {
			if rid := extractSummaryRootID(s); rid != "" && rid != id {
				return true
			}
		}
	}
	if !resumed && isCLISourceSummaryMap(s) {
		if isNonInteractiveModeValue(s["interactionMode"]) || isNonInteractiveModeValue(s["interaction_mode"]) {
			return true
		}
		if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
			if isNonInteractiveModeValue(meta["interactionMode"]) || isNonInteractiveModeValue(meta["interaction_mode"]) {
				return true
			}
		}
	}
	return false
}

// summaryAnnotationProjectID returns the explicit annotations.projectId on s if set.
func summaryAnnotationProjectID(s map[string]interface{}) string {
	if s == nil {
		return ""
	}
	if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
		if pid, ok := ann["projectId"].(string); ok {
			return strings.TrimSpace(pid)
		}
	}
	return ""
}

// isDefaultCLISessionMap reports whether s is a CLI-originated session
// (source == CORTEX_TRAJECTORY_SOURCE_CLI) belonging to Antigravity's synthetic CLI default project
// ("default-cli-project") that has not been explicitly moved to another project via
// annotations.projectId or resumed interactively in Desktop.
// Ordinary Desktop conversations (source == "" or non-CLI) may legitimately live in
// default-cli-project and remain visible in Desktop's sidebar, so they must never be flagged here.
// On Desktop upstreams, Antigravity Desktop hides these CLI-only sessions from the conversation list;
// on CLI upstreams (agy), interactive sessions in default-cli-project remain visible.
func isDefaultCLISessionMap(s map[string]interface{}, id string) bool {
	if s == nil || isSideQuestionTrajectoryMap(s, id) || isSummaryInteractivelyResumed(s) || !isCLISourceSummaryMap(s) {
		return false
	}
	if annPID := summaryAnnotationProjectID(s); annPID != "" {
		return annPID == defaultCLIProjectID
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if pid, ok := meta["projectId"].(string); ok && strings.TrimSpace(pid) == defaultCLIProjectID {
			return true
		}
		if pid, ok := meta["project_id"].(string); ok && strings.TrimSpace(pid) == defaultCLIProjectID {
			return true
		}
	}
	if pid, ok := s["projectId"].(string); ok && strings.TrimSpace(pid) == defaultCLIProjectID {
		return true
	}
	if pid, ok := s["project_id"].(string); ok && strings.TrimSpace(pid) == defaultCLIProjectID {
		return true
	}
	return false
}

// isDefaultCLISessionWithOverrides evaluates whether a CLI-originated session should still be
// treated as a default-cli-project entry after accounting for upstream annotations.projectId,
// disk .pbtxt project_id overrides, live upstream trajectoryMetadata.projectId, and SQLite hints.
// Overrides may only preserve or clear a CLI-sourced default-cli-project classification; they
// never manufacture one for ordinary non-CLI Desktop conversations.
func isDefaultCLISessionWithOverrides(summaryDefaultCLI, sqliteDefaultCLI bool, summaryAnnPID, diskAnnPID, summaryMetaPID string) bool {
	if !summaryDefaultCLI && !sqliteDefaultCLI {
		return false
	}
	if pid := strings.TrimSpace(summaryAnnPID); pid != "" {
		return pid == defaultCLIProjectID
	}
	if pid := strings.TrimSpace(diskAnnPID); pid != "" {
		return pid == defaultCLIProjectID
	}
	if pid := strings.TrimSpace(summaryMetaPID); pid != "" {
		return pid == defaultCLIProjectID
	}
	return true
}

func isHiddenForUpstreamMode(hiddenAlways, defaultCLISession, isCLIUpstream bool) bool {
	return hiddenAlways || (!isCLIUpstream && defaultCLISession)
}

// isActiveUpstreamCLISnapshot reports whether the active upstream (or scoped data directory)
// is Antigravity CLI using only p.mu-protected fields. Safe for background goroutines such as
// syncHistoricalTrajectories without touching p.insp or OS process inspection hooks.
func (p *Proxy) isActiveUpstreamCLISnapshot() bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	isCLI := p.activeIsCLI ||
		p.dataDirScope == inspector.ScopeCLIOnly ||
		inspector.IsAntigravityCLIDataDir(p.activeDataDir)
	p.mu.RUnlock()
	return isCLI
}

// isCLIUpstreamForVisibility reports whether this proxy represents an Antigravity CLI upstream
// for conversation-list visibility decisions (preserving interactive default-cli-project sessions
// even during offline SQLite fallback on ScopeCLIOnly proxies).
func (p *Proxy) isCLIUpstreamForVisibility() bool {
	if p == nil {
		return false
	}
	if p.isActiveUpstreamCLISnapshot() {
		return true
	}
	return p.IsCLIUpstream()
}

func isHiddenTrajectoryMapForMode(s map[string]interface{}, id string, isCLIUpstream bool) bool {
	if isHiddenConversationMap(s, id) {
		return true
	}
	if !isCLIUpstream && isDefaultCLISessionMap(s, id) {
		return true
	}
	return false
}

func isHiddenRawSummaryForMode(id string, raw json.RawMessage, isCLIUpstream bool) bool {
	if len(raw) == 0 {
		return false
	}
	var m map[string]interface{}
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return false
	}
	return isHiddenTrajectoryMapForMode(m, id, isCLIUpstream)
}

func (p *Proxy) isHiddenRawSummaryForModeWithDisk(id string, raw json.RawMessage, isCLIUpstream bool, candidates []string, prefix string) bool {
	if len(raw) == 0 {
		return false
	}
	var m map[string]interface{}
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return false
	}
	if isHiddenConversationMap(m, id) {
		return true
	}
	if !isCLIUpstream && isDefaultCLISessionMap(m, id) {
		annPID := summaryAnnotationProjectID(m)
		if annPID == "" && len(candidates) > 0 && !isCloudSummaryMap(m) && (p == nil || (!p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id))) {
			diskPID := readAnnotationFieldsInDirsWithPrefix(candidates, prefix, id).projectID
			if !isDefaultCLISessionWithOverrides(true, false, annPID, diskPID, summaryMetaProjectID(m)) {
				return false
			}
		}
		return true
	}
	return false
}

// sanitizeVisibleSummaryForClients strips subagent-only hierarchy/script markers from visible
// conversations (standalone forks, promoted side questions, or main-agent scripts) before
// sending them to mobile/Web clients. Shipped clients (e.g. iOS v1.3.9 Conversation.isSubagent)
// unconditionally drop any non-side-question entry carrying parentConversationId, nestingDepth,
// isBattleModeFork, subagentSpec, or agentScript.
func sanitizeVisibleSummaryForClients(s map[string]interface{}, isNonSubBranch bool) {
	if s == nil {
		return
	}
	if isNonSubBranch {
		delete(s, "parentConversationId")
		delete(s, "nestingDepth")
	}
	meta, ok := s["trajectoryMetadata"].(map[string]interface{})
	if !ok || meta == nil {
		return
	}
	needCopy := false
	if isNonSubBranch {
		for _, k := range [...]string{"parentConversationId", "nestingDepth", "isBattleModeFork", "subagentSpec", "agentScript"} {
			if _, exists := meta[k]; exists {
				needCopy = true
				break
			}
		}
	} else {
		if script, exists := meta["agentScript"]; exists && !isSubagentAgentScriptValue(script) {
			needCopy = true
		} else if spec, exists := meta["subagentSpec"]; exists && spec == nil {
			needCopy = true
		}
	}
	if !needCopy {
		return
	}
	cpMeta := make(map[string]interface{}, len(meta))
	for k, v := range meta {
		cpMeta[k] = v
	}
	if isNonSubBranch {
		delete(cpMeta, "parentConversationId")
		delete(cpMeta, "nestingDepth")
		delete(cpMeta, "isBattleModeFork")
		delete(cpMeta, "subagentSpec")
		delete(cpMeta, "agentScript")
	} else {
		if script, exists := cpMeta["agentScript"]; exists && !isSubagentAgentScriptValue(script) {
			delete(cpMeta, "agentScript")
		}
		if spec, exists := cpMeta["subagentSpec"]; exists && spec == nil {
			delete(cpMeta, "subagentSpec")
		}
	}
	s["trajectoryMetadata"] = cpMeta
}

// sanitizeVisibleRawSummaryForClients applies sanitizeVisibleSummaryForClients to a raw JSON
// summary payload (used on raw fallback paths such as unenriched archived pages) so shipped
// mobile/Web clients never drop visible custom-agent conversations due to trajectoryMetadata.agentScript.
func sanitizeVisibleRawSummaryForClients(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || !bytes.Contains(raw, []byte("agentScript")) {
		return raw
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return raw
	}
	isNonSubBranch := isSideQuestionTrajectoryMap(m, "") || isStandaloneForkSummaryMap(m)
	sanitizeVisibleSummaryForClients(m, isNonSubBranch)
	cleaned, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return cleaned
}

func classifyPureSummaryRowVisibility(row cockpit.PureConversationSummaryRow) (hiddenAlways, defaultCLI, hasSubagentOrScript bool) {
	if row.IsSideQuestion || row.InteractivelyResumed {
		return false, false, false
	}
	isStandalone := strings.TrimSpace(row.ForkParentConversationID) != "" || isKnownStandaloneCascade(row.ConversationID)
	hasSubagentOrScript = !isStandalone && row.HasSubagentOrScript
	hiddenAlways = !isStandalone && (row.HideFromConversationList ||
		row.CLIInvocationMode == 1 ||
		row.CLIInvocationMode == 2 ||
		isSubagentSourceValue(row.Source) ||
		(isCLISourceValue(row.Source) && row.InteractionMode == 2))
	if isCLISourceValue(row.Source) {
		if annPID := strings.TrimSpace(row.AnnotationsProjectID); annPID != "" {
			defaultCLI = annPID == defaultCLIProjectID
		} else {
			defaultCLI = strings.TrimSpace(row.ProjectID) == defaultCLIProjectID
		}
	}
	return hiddenAlways, defaultCLI, hasSubagentOrScript
}

func isUpstreamSummaryItemHidden(cid string, sum upstreamTrajectorySummaryItem, isCLIUpstream bool) bool {
	if strings.TrimSpace(sum.ForkParentConversationID) != "" || (cid != "" && isKnownStandaloneCascade(cid)) {
		return false
	}
	resumed := sum.Annotations != nil && sum.Annotations.InteractivelyResumed
	if isSubagentSourceValue(sum.Source) {
		return true
	}
	isCLISrc := isCLISourceValue(sum.Source) || (sum.TrajectoryMetadata != nil && isCLISourceValue(sum.TrajectoryMetadata.Source))
	if sum.TrajectoryMetadata != nil {
		meta := sum.TrajectoryMetadata
		if meta.IsBattleModeFork {
			return true
		}
		if !resumed && isSourceMetadataHidden(meta.SourceMetadata) {
			return true
		}
		if sourceMetadataHasToolOrigin(meta.SourceMetadata) && meta.RootConversationID != "" && meta.RootConversationID != cid {
			return true
		}
		if !resumed && isCLISrc && isNonInteractiveModeValue(meta.InteractionMode) {
			return true
		}
	}
	if !isCLIUpstream && !resumed && isCLISrc {
		pid, movedOutside := effectiveSummaryProjectID(sum)
		if !movedOutside {
			if pid == defaultCLIProjectID || (pid == "" && strings.TrimSpace(sum.ProjectID) == defaultCLIProjectID) {
				return true
			}
		}
	}
	return false
}

// loadLocalHiddenCascadeIDsForMode returns a set of cascade IDs in dbPath that should be hidden
// from conversation lists and skipped during eager historical trajectory preloading for the given
// upstream mode (Desktop vs CLI).
func (p *Proxy) loadLocalHiddenCascadeIDsForMode(ctx context.Context, dbPath string, isCLI bool) map[string]bool {
	if strings.TrimSpace(dbPath) == "" {
		return nil
	}
	metaByID := snapshotLocalVisibilityMetaCtx(ctx, dbPath)
	if len(metaByID) == 0 {
		return nil
	}
	candidates := p.antigravityHomeCandidates()
	hidden := make(map[string]bool)
	for cid, hm := range metaByID {
		if cid == "" {
			continue
		}
		if hm.isStandaloneFork || hm.interactivelyResumed || isKnownStandaloneCascade(cid) {
			continue
		}
		if hm.parentID != "" || hm.depth > 0 || hm.hasSubagentOrScript || hm.hiddenAlways {
			hidden[cid] = true
			continue
		}
		if !isCLI && hm.defaultCLIProject {
			diskPID := ""
			if len(candidates) > 0 {
				diskPID = readAnnotationFieldsInDirs(candidates, cid).projectID
			}
			if isDefaultCLISessionWithOverrides(false, true, "", diskPID, "") {
				hidden[cid] = true
			}
		}
	}
	return hidden
}

// filterHiddenSearchResults strips subagents, hidden conversations, and Desktop-mode one-shot CLI
// sessions from FTS5 / upstream conversation search hits while preserving /btw side questions.
func (p *Proxy) filterHiddenSearchResults(ctx context.Context, results []ConversationSearchResult) []ConversationSearchResult {
	if p == nil || len(results) == 0 {
		return results
	}
	isCLI := p.isCLIUpstreamForVisibility()
	var localHidden map[string]bool
	if dbPath := p.getAntigravityDBPath(); dbPath != "" {
		localHidden = p.loadLocalHiddenCascadeIDsForMode(ctx, dbPath, isCLI)
	}
	out := make([]ConversationSearchResult, 0, len(results))
	for _, item := range results {
		cid := strings.TrimSpace(item.CascadeID)
		if cid == "" {
			continue
		}
		if item.IsSideQuestion {
			out = append(out, item)
			continue
		}
		if raw := p.LookupSummaryRaw(cid); len(raw) > 0 {
			var m map[string]interface{}
			if json.Unmarshal(raw, &m) == nil && m != nil {
				isNonSub := isSideQuestionTrajectoryMap(m, cid) || isKnownStandaloneCascade(cid) || isStandaloneForkSummaryMap(m)
				if !isNonSub && (isSubagentTrajectoryMap(m, cid) || isHiddenTrajectoryMapForMode(m, cid, isCLI)) {
					continue
				}
				if isNonSub || isSummaryInteractivelyResumed(m) {
					out = append(out, item)
					continue
				}
				if localHidden[cid] {
					// Respect live upstream projectId override if SQLite was stale default-cli-project.
					hierarchyMu.RLock()
					hm := hierarchyCache[cid]
					hierarchyMu.RUnlock()
					if hm.parentID != "" || hm.depth > 0 || hm.hasSubagentOrScript || hm.hiddenAlways {
						continue
					}
					if !isCLI && hm.defaultCLIProject {
						summaryAnnPID := summaryAnnotationProjectID(m)
						summaryMetaPID := summaryMetaProjectID(m)
						diskPID := ""
						if summaryAnnPID == "" {
							diskPID = readAnnotationFieldsInDirs(p.antigravityHomeCandidates(), cid).projectID
						}
						if isDefaultCLISessionWithOverrides(isDefaultCLISessionMap(m, cid), true, summaryAnnPID, diskPID, summaryMetaPID) {
							continue
						}
					}
				}
				out = append(out, item)
				continue
			}
		}
		if localHidden[cid] {
			continue
		}
		hierarchyMu.RLock()
		hm, hasH := hierarchyCache[cid]
		hierarchyMu.RUnlock()
		if hasH && !hm.isStandaloneFork && !hm.interactivelyResumed && !isKnownStandaloneCascade(cid) &&
			(hm.parentID != "" || hm.depth > 0 || hm.hasSubagentOrScript || isHiddenForUpstreamMode(hm.hiddenAlways, hm.defaultCLIProject, isCLI)) {
			continue
		}
		out = append(out, item)
	}
	return out
}
