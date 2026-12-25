package inspector

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type winProcessInfo struct {
	ProcessID   int    `json:"ProcessId"`
	Name        string `json:"Name"`
	CommandLine string `json:"CommandLine"`
}

func parseWindowsProcessCandidates(out []byte) processScanResult {
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" || trimmed == "null" {
		return processScanResult{Err: fmt.Errorf("language_server process not found")}
	}

	var procs []winProcessInfo
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &procs); err != nil {
			return processScanResult{Err: fmt.Errorf("failed to parse process list JSON: %w", err)}
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var single winProcessInfo
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return processScanResult{Err: fmt.Errorf("failed to parse process JSON: %w", err)}
		}
		procs = append(procs, single)
	} else {
		return processScanResult{Err: fmt.Errorf("unexpected output from PowerShell: %s", trimmed)}
	}

	var res processScanResult
	seenPID := make(map[int]bool)

	for _, p := range procs {
		if p.ProcessID <= 0 {
			continue
		}
		nameLower := strings.ToLower(strings.TrimSpace(p.Name))
		if strings.HasPrefix(nameLower, "antigravity") && nameLower != "antigravity-cli.exe" {
			if !ShouldExcludeProcessCmdline(p.CommandLine) {
				res.AppRunning = true
			}
			continue
		}

		isLSName := strings.Contains(nameLower, "language_server") ||
			nameLower == "agy.exe" ||
			nameLower == "antigravity-cli.exe"
		if !isLSName {
			continue
		}

		cmdline := strings.TrimSpace(p.CommandLine)
		if cmdline == "" {
			// On Windows, querying a process started with Administrator privileges from a normal
			// user token yields an empty CommandLine. Record AccessDenied for clear diagnostics and
			// still try probing its listening ports at lowest priority in case CSRF is empty or
			// provided via MGY_UPSTREAM_CSRF_TOKEN.
			// Note: without CommandLine we cannot distinguish `agy.exe --hub` (IDE) from standalone
			// CLI, so IsAntigravityCLIProcess(nameLower, "") intentionally keeps the basename fallback.
			res.AccessDenied = true
			if !seenPID[p.ProcessID] {
				seenPID[p.ProcessID] = true
				res.Candidates = append(res.Candidates, processCandidate{
					PID:       p.ProcessID,
					CSRFToken: "",
					Priority:  0,
					IsCLI:     IsAntigravityCLIProcess(nameLower, ""),
				})
			}
			continue
		}

		ok, priority := ClassifyLanguageServerCmdline(cmdline)
		if !ok || seenPID[p.ProcessID] {
			continue
		}
		var csrfToken string
		matches := csrfRegex.FindStringSubmatch(cmdline)
		if len(matches) > 1 {
			csrfToken = matches[1]
		}
		seenPID[p.ProcessID] = true
		res.Candidates = append(res.Candidates, processCandidate{
			PID:       p.ProcessID,
			CSRFToken: csrfToken,
			Priority:  priority,
			IsCLI:     IsAntigravityCLIProcess(nameLower, cmdline),
		})
	}

	sort.Slice(res.Candidates, func(a, b int) bool {
		if res.Candidates[a].Priority != res.Candidates[b].Priority {
			return res.Candidates[a].Priority > res.Candidates[b].Priority
		}
		return res.Candidates[a].PID > res.Candidates[b].PID
	})

	if len(res.Candidates) == 0 {
		res.Err = fmt.Errorf("language_server process not found")
	}
	return res
}
