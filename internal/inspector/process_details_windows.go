//go:build windows

package inspector

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/procutil"
)

var (
	winMissingPIDMu    sync.RWMutex
	winMissingPIDCache = make(map[int]time.Time)
)

func lookupProcessDetails(pid int) ProcessDetails {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	script := fmt.Sprintf(`Get-CimInstance Win32_Process -Filter "ProcessId=%d" | Select-Object ExecutablePath,CommandLine | ConvertTo-Json -Compress`, pid)
	out, err := procutil.HideWindow(exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)).Output()
	if err != nil {
		return ProcessDetails{}
	}
	var info struct {
		ExecutablePath string `json:"ExecutablePath"`
		CommandLine    string `json:"CommandLine"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(string(out))), &info) != nil {
		return ProcessDetails{}
	}
	cmd := strings.TrimSpace(info.CommandLine)
	return ProcessDetails{
		ExecutablePath: info.ExecutablePath,
		Version:        VersionFromCommandLine(cmd),
		CommandLine:    cmd,
	}
}

func lookupProcessCmdlinesBatch(pids []int) map[int]string {
	res := make(map[int]string, len(pids))
	if len(pids) == 0 {
		return res
	}

	now := time.Now()
	seen := make(map[int]struct{}, len(pids))
	var needQuery []int

	for _, pid := range pids {
		if pid <= 0 {
			continue
		}
		if _, dup := seen[pid]; dup {
			continue
		}
		seen[pid] = struct{}{}

		if cached, ok := getCachedCmdline(pid, now); ok {
			res[pid] = cached
			continue
		}
		if pid == os.Getpid() {
			if cmd := selfProcessCmdline(); cmd != "" {
				res[pid] = cmd
				continue
			}
		}
		winMissingPIDMu.RLock()
		exp, missing := winMissingPIDCache[pid]
		winMissingPIDMu.RUnlock()
		if missing && now.Before(exp) {
			continue
		}
		needQuery = append(needQuery, pid)
	}

	if len(needQuery) == 0 {
		return res
	}

	const chunkSize = 32
	for start := 0; start < len(needQuery); start += chunkSize {
		end := start + chunkSize
		if end > len(needQuery) {
			end = len(needQuery)
		}
		chunk := needQuery[start:end]

		clauses := make([]string, len(chunk))
		for idx, pid := range chunk {
			clauses[idx] = fmt.Sprintf("ProcessId=%d", pid)
		}
		script := fmt.Sprintf(`Get-CimInstance Win32_Process -Filter "%s" | Select-Object ProcessId,ExecutablePath,CommandLine | ConvertTo-Json -Compress`, strings.Join(clauses, " OR "))

		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		out, err := procutil.HideWindow(exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)).Output()
		cancel()
		if err != nil {
			continue
		}

		type winProcDetail struct {
			ProcessID      int    `json:"ProcessId"`
			ExecutablePath string `json:"ExecutablePath"`
			CommandLine    string `json:"CommandLine"`
		}
		var rows []winProcDetail
		trimmed := strings.TrimSpace(string(out))
		if strings.HasPrefix(trimmed, "[") {
			_ = json.Unmarshal([]byte(trimmed), &rows)
		} else if strings.HasPrefix(trimmed, "{") {
			var single winProcDetail
			if json.Unmarshal([]byte(trimmed), &single) == nil {
				rows = append(rows, single)
			}
		}

		found := make(map[int]bool, len(rows))
		cacheNow := time.Now()
		for _, r := range rows {
			if r.ProcessID <= 0 {
				continue
			}
			found[r.ProcessID] = true
			cmd := strings.TrimSpace(r.CommandLine)
			if cmd != "" {
				res[r.ProcessID] = cmd
				setCachedCmdline(r.ProcessID, cmd, 30*time.Second)
			}
			if r.ExecutablePath != "" || cmd != "" {
				d := ProcessDetails{
					ExecutablePath: r.ExecutablePath,
					Version:        VersionFromCommandLine(cmd),
					CommandLine:    cmd,
				}
				procDetailsCacheMu.Lock()
				if len(procDetailsCache) >= 64 {
					procDetailsCache = make(map[int]cachedProcessDetails)
				}
				procDetailsCache[r.ProcessID] = cachedProcessDetails{
					details:   d,
					expiresAt: cacheNow.Add(30 * time.Second),
				}
				procDetailsCacheMu.Unlock()
			}
		}

		// Briefly cache confirmed-absent PIDs (from stale daemon files) so 5s polls do not
		// repeatedly invoke PowerShell for exited processes.
		winMissingPIDMu.Lock()
		if len(winMissingPIDCache) >= 128 {
			winMissingPIDCache = make(map[int]time.Time)
		}
		for _, pid := range chunk {
			if !found[pid] {
				winMissingPIDCache[pid] = cacheNow.Add(15 * time.Second)
			}
		}
		winMissingPIDMu.Unlock()
	}

	return res
}
