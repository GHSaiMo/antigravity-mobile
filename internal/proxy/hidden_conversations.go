package proxy

import (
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
// Side questions (/btw) are never treated as hidden.
func isHiddenConversationMap(s map[string]interface{}, id string) bool {
	if s == nil || isSideQuestionTrajectoryMap(s, id) {
		return false
	}
	if mapBoolField(s, "hideFromConversationList", "hide_from_conversation_list") {
		return true
	}
	if isOneShotCLIInvocationModeValue(s["cliInvocationMode"]) ||
		isOneShotCLIInvocationModeValue(s["cli_invocation_mode"]) {
		return true
	}
	if isSubagentSourceValue(s["source"]) {
		return true
	}
	if sm := extractSummarySourceMeta(s); sm != nil {
		if isSourceMetadataHidden(sm) {
			return true
		}
		if sourceMetadataHasToolOrigin(sm) {
			if rid := extractSummaryRootID(s); rid != "" && rid != id {
				return true
			}
		}
	}
	if isCLISourceSummaryMap(s) {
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

// isDefaultCLISessionMap reports whether s belongs to Antigravity's synthetic CLI default project
// ("default-cli-project") and has not been explicitly moved to another project via annotations.projectId.
// On Desktop upstreams, Antigravity Desktop hides these CLI-only sessions from the conversation list;
// on CLI upstreams (agy), interactive sessions in default-cli-project remain visible.
func isDefaultCLISessionMap(s map[string]interface{}, id string) bool {
	if s == nil || isSideQuestionTrajectoryMap(s, id) {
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

// isDefaultCLISessionWithOverrides evaluates whether a session should be treated as a
// default-cli-project entry after accounting for both upstream summary fields, disk .pbtxt
// project_id overrides (user explicitly moved it out of default-cli-project), and SQLite hints.
func isDefaultCLISessionWithOverrides(summaryDefaultCLI, sqliteDefaultCLI bool, summaryAnnPID, diskAnnPID string) bool {
	if pid := strings.TrimSpace(summaryAnnPID); pid != "" {
		return pid == defaultCLIProjectID
	}
	if pid := strings.TrimSpace(diskAnnPID); pid != "" {
		return pid == defaultCLIProjectID
	}
	return summaryDefaultCLI || sqliteDefaultCLI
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

func classifyPureSummaryRowVisibility(row cockpit.PureConversationSummaryRow) (hiddenAlways, defaultCLI, hasSubagentOrScript bool) {
	if row.IsSideQuestion {
		return false, false, false
	}
	hasSubagentOrScript = row.HasSubagentOrScript
	hiddenAlways = row.HideFromConversationList ||
		row.CLIInvocationMode == 1 ||
		row.CLIInvocationMode == 2 ||
		isSubagentSourceValue(row.Source) ||
		(isCLISourceValue(row.Source) && row.InteractionMode == 2)
	defaultCLI = strings.TrimSpace(row.ProjectID) == defaultCLIProjectID
	return hiddenAlways, defaultCLI, hasSubagentOrScript
}

func isUpstreamSummaryItemHidden(cid string, sum upstreamTrajectorySummaryItem, isCLIUpstream bool) bool {
	if isSubagentSourceValue(sum.Source) {
		return true
	}
	if sum.TrajectoryMetadata != nil {
		meta := sum.TrajectoryMetadata
		if meta.IsBattleModeFork {
			return true
		}
		if isSourceMetadataHidden(meta.SourceMetadata) {
			return true
		}
		if sourceMetadataHasToolOrigin(meta.SourceMetadata) && meta.RootConversationID != "" && meta.RootConversationID != cid {
			return true
		}
		if isCLISourceValue(sum.Source) && isNonInteractiveModeValue(meta.InteractionMode) {
			return true
		}
	}
	if !isCLIUpstream {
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
	metaByID := snapshotLocalVisibilityMeta(dbPath)
	if len(metaByID) == 0 {
		return nil
	}
	candidates := p.antigravityHomeCandidates()
	hidden := make(map[string]bool)
	for cid, hm := range metaByID {
		if cid == "" {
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
			if isDefaultCLISessionWithOverrides(false, true, "", diskPID) {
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
		if localHidden[cid] {
			continue
		}
		if raw := p.LookupSummaryRaw(cid); len(raw) > 0 {
			var m map[string]interface{}
			if json.Unmarshal(raw, &m) == nil && m != nil {
				if isSubagentTrajectoryMap(m, cid) || isHiddenTrajectoryMapForMode(m, cid, isCLI) {
					continue
				}
			}
		} else {
			hierarchyMu.RLock()
			hm, hasH := hierarchyCache[cid]
			hierarchyMu.RUnlock()
			if hasH && (hm.parentID != "" || hm.depth > 0 || hm.hasSubagentOrScript || isHiddenForUpstreamMode(hm.hiddenAlways, hm.defaultCLIProject, isCLI)) {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}
