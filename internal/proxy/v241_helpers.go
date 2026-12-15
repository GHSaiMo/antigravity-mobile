package proxy

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// readSwarmMemberConversationIDs returns the non-killed swarm member conversation IDs
// for a resolved swarm directory using the stat-cached members.json loader.
func readSwarmMemberConversationIDs(swarmDir string) []string {
	if swarmDir == "" {
		return nil
	}
	membersPath := filepath.Join(swarmDir, "members.json")
	fi, err := os.Stat(membersPath)
	if err != nil || fi.IsDir() {
		return nil
	}
	members, err := loadCachedSwarmMembers("ids\x00"+swarmDir, membersPath, fi)
	if err != nil || len(members) == 0 {
		return nil
	}
	ids := make([]string, 0, len(members))
	seen := make(map[string]bool, len(members))
	for _, m := range members {
		if m.Killed {
			continue
		}
		cid := strings.TrimSpace(m.ConversationID)
		if cid == "" || !cascadeIDRe.MatchString(cid) || seen[cid] {
			continue
		}
		seen[cid] = true
		ids = append(ids, cid)
	}
	return ids
}

var (
	// Matches partial or complete JSON string field values inside streaming ArgumentsJson
	// (e.g. `"Path": "/foo/bar.go"` or truncated `"CommandLine": "go test ./internal`).
	rePartialJSONStringArg = regexp.MustCompile(`"(?:Path|path|AbsolutePath|TargetFile|target_file|FilePath|file_path|DirectoryPath|CommandLine|command|Query|query|Pattern|pattern|Url|url|URI|uri|Description|description|ToolName|tool_name|ServerName|server_name)"\s*:\s*"((?:[^"\\]|\\.)*)(?:"|$)`)
)

func isSilentPreparingTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "update_focus", "update_steps", "swarm_wait", "task_boundary":
		return true
	}
	return false
}

func inferPreparingToolMeta(rawName string) (displayName, kind, prefix string) {
	name := strings.TrimSpace(rawName)
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "read_file") || strings.Contains(lower, "view_file") || strings.Contains(lower, "read_resource"):
		return name, "read", "Preparing"
	case strings.Contains(lower, "edit_file") || strings.Contains(lower, "write_file") || strings.Contains(lower, "write_to_file") || strings.Contains(lower, "replace_file") || strings.Contains(lower, "multi_replace"):
		return name, "edit", "Preparing"
	case strings.Contains(lower, "run_command") || strings.Contains(lower, "command") || strings.Contains(lower, "terminal"):
		return name, "terminal", "Preparing"
	case strings.Contains(lower, "grep") || strings.Contains(lower, "search") || strings.Contains(lower, "find_by_name"):
		return name, "search", "Preparing"
	case strings.Contains(lower, "list_dir") || strings.Contains(lower, "list_resources") || strings.Contains(lower, "ls"):
		return name, "list", "Preparing"
	case strings.Contains(lower, "mcp"):
		return name, "mcp", "Preparing"
	default:
		return name, "other", "Preparing"
	}
}

func extractPreparingToolTarget(rawName, argsJSON string) (title, fileURI, fileName, command string) {
	trimmed := strings.TrimSpace(argsJSON)
	if trimmed == "" {
		return rawName, "", "", ""
	}
	m := rePartialJSONStringArg.FindStringSubmatch(trimmed)
	if len(m) < 2 {
		return rawName, "", "", ""
	}
	val := strings.TrimSpace(m[1])
	// Unescape common JSON escapes lightly for readable preview.
	val = strings.ReplaceAll(val, `\"`, `"`)
	val = strings.ReplaceAll(val, `\\`, `\`)
	val = strings.ReplaceAll(val, `\n`, " ")
	val = strings.TrimSpace(val)
	if val == "" {
		return rawName, "", "", ""
	}
	lower := strings.ToLower(rawName)
	if strings.Contains(lower, "command") || strings.Contains(lower, "terminal") {
		if len(val) > 120 {
			val = truncateGraphemeSafe(val, 120, "…")
		}
		return val, "", "", val
	}
	if strings.HasPrefix(val, "/") || strings.HasPrefix(val, "file://") {
		cleanPath := strings.TrimPrefix(val, "file://")
		base := filepath.Base(cleanPath)
		if base != "" && base != "." && base != "/" {
			return base, val, base, ""
		}
	}
	if len(val) > 100 {
		val = truncateGraphemeSafe(val, 100, "…")
	}
	return val, "", "", ""
}

// buildPreparingToolDetails synthesizes live "Preparing" ToolDetailItem entries for toolCalls
// streaming inside an active CORTEX_STEP_TYPE_PLANNER_RESPONSE step, skipping silent tools
// and any tool call whose execution step has already materialized after plannerIdx.
func buildPreparingToolDetails(steps []TrajectoryStep, plannerIdx int, calls []TrajectoryPlannerToolCall) []ToolDetailItem {
	if len(calls) == 0 {
		return nil
	}
	materializedIDs := make(map[string]bool)
	materializedCount := 0
	for j := plannerIdx + 1; j < len(steps); j++ {
		st := steps[j].Type
		if st == "CORTEX_STEP_TYPE_USER_INPUT" || st == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" {
			break
		}
		if steps[j].Metadata.ToolCall != nil && strings.TrimSpace(steps[j].Metadata.ToolCall.ID) != "" {
			materializedIDs[strings.TrimSpace(steps[j].Metadata.ToolCall.ID)] = true
		}
		materializedCount++
	}

	out := make([]ToolDetailItem, 0, len(calls))
	for i, tc := range calls {
		rawName := strings.TrimSpace(tc.Name)
		if isSilentPreparingTool(rawName) {
			continue
		}
		tcID := strings.TrimSpace(tc.ID)
		if tcID != "" && materializedIDs[tcID] {
			continue
		}
		// Fallback dedup when neither side carries a toolCall ID: skip indices already materialized.
		if tcID == "" && i < materializedCount {
			continue
		}
		dispName, kind, prefix := inferPreparingToolMeta(rawName)
		title, fileURI, fileName, cmd := extractPreparingToolTarget(rawName, tc.ArgumentsJson)
		summary := prefix + " " + title
		if title == dispName {
			summary = prefix + " " + dispName
		}
		out = append(out, ToolDetailItem{
			Name:      dispName,
			Summary:   summary,
			Status:    "running",
			StepIndex: plannerIdx,
			Kind:      kind,
			Prefix:    prefix,
			Title:     title,
			FileURI:   fileURI,
			FileName:  fileName,
			Command:   cmd,
		})
	}
	return out
}
