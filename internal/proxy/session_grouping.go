package proxy

import (
	"path/filepath"
	"strings"
)

func resolveSessionGroupingMetadata(s map[string]interface{}, wsURIs []string, isCloud bool, isScheduled bool) (repoName, envKind, envName string) {
	hasRemote := false
	remoteHost := ""
	hasWorktree := false

	for _, rawURI := range wsURIs {
		u := strings.TrimSpace(rawURI)
		if u == "" || isCloudSandboxHomeURI(u) {
			continue
		}
		norm := normalizeURI(u)
		if norm == "" {
			continue
		}
		if isRemoteURI(norm) {
			hasRemote = true
			if remoteHost == "" {
				remoteHost = extractRemoteHostLabel(norm)
			}
		}
		p := filepath.ToSlash(uriToPath(norm))
		if p != "" && !isDriveRoot(p) {
			lower := strings.ToLower(p)
			if strings.Contains(lower, "_worktrees/") || strings.Contains(lower, "/worktrees/") || strings.Contains(lower, "/.worktrees/") || strings.HasSuffix(lower, "_worktrees") {
				hasWorktree = true
			}
			if repoName == "" {
				repoName = extractRepoNameFromPath(p)
			}
		}
	}

	// Check explicit environmentId and Remote Control peer metadata when present.
	metaEnvID := ""
	isRemoteControl := false
	rcHostName := ""
	if s != nil {
		if rc, ok := s["remoteControl"].(bool); ok && rc {
			isRemoteControl = true
		}
		if rch, ok := s["remoteControlHost"].(string); ok {
			rcHostName = strings.TrimSpace(rch)
			if rcHostName != "" {
				isRemoteControl = true
			}
		}
		if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
			if eid, ok := meta["environmentId"].(string); ok {
				metaEnvID = strings.TrimSpace(eid)
			}
		}
	}

	switch {
	case isCloud:
		envKind = "cloud"
		envName = "Cloud"
	case isRemoteControl:
		envKind = "remote_control"
		if rcHostName != "" {
			envName = rcHostName
		} else {
			envName = "Remote"
		}
	case hasRemote:
		envKind = "remote"
		if remoteHost != "" {
			envName = remoteHost
		} else {
			envName = "Remote"
		}
	case hasWorktree:
		envKind = "worktree"
		envName = "Worktree"
	case isScheduled:
		envKind = "scheduled"
		envName = "Scheduled"
	case metaEnvID != "" && !strings.EqualFold(metaEnvID, "default") && !strings.EqualFold(metaEnvID, "local"):
		envKind = "custom"
		envName = metaEnvID
	default:
		envKind = "local"
		envName = "Local"
	}

	return repoName, envKind, envName
}

func extractRepoNameFromPath(slashPath string) string {
	clean := strings.TrimRight(slashPath, "/")
	if clean == "" || isDriveRoot(clean) {
		return ""
	}
	parts := strings.Split(clean, "/")
	// Collapse `<repo>_worktrees/<branch>` -> `<repo>`
	for i, seg := range parts {
		lower := strings.ToLower(seg)
		if strings.HasSuffix(lower, "_worktrees") && len(seg) > len("_worktrees") {
			return seg[:len(seg)-len("_worktrees")]
		}
		if (lower == "worktrees" || lower == ".worktrees") && i > 0 && parts[i-1] != "" {
			return parts[i-1]
		}
	}
	base := parts[len(parts)-1]
	if base == "" || base == "." || base == "/" {
		return ""
	}
	return base
}

func extractRemoteHostLabel(remoteURI string) string {
	lower := strings.ToLower(remoteURI)
	if strings.HasPrefix(lower, "ssh://") {
		rest := remoteURI[len("ssh://"):]
		if idx := strings.Index(rest, "/"); idx > 0 {
			rest = rest[:idx]
		}
		if at := strings.LastIndex(rest, "@"); at >= 0 && at+1 < len(rest) {
			rest = rest[at+1:]
		}
		return strings.TrimSpace(rest)
	}
	if strings.HasPrefix(lower, "vscode-remote://ssh-remote+") {
		rest := remoteURI[len("vscode-remote://ssh-remote+"):]
		if idx := strings.Index(rest, "/"); idx > 0 {
			rest = rest[:idx]
		}
		return strings.TrimSpace(rest)
	}
	return ""
}
