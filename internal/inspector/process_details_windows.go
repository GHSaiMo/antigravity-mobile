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
	"syscall"
	"time"
	"unsafe"

	"antigravity-mobile/internal/procutil"
)

const (
	winProcessQueryLimitedInfo = 0x1000
	winStillActive             = 259
	winErrAccessDenied         = syscall.Errno(5)
)

var (
	modKernel32Proc        = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = modKernel32Proc.NewProc("OpenProcess")
	procGetExitCodeProcess = modKernel32Proc.NewProc("GetExitCodeProcess")
	procCloseHandle        = modKernel32Proc.NewProc("CloseHandle")

	winMissingPIDMu    sync.RWMutex
	winMissingPIDCache = make(map[int]time.Time)
)

// pidAlive reports whether pid currently refers to a running Windows process.
// Processes running under a higher UAC privilege token (ERROR_ACCESS_DENIED) are treated as alive
// so elevated Antigravity instances are never dropped.
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if pid == os.Getpid() {
		return true
	}
	if procOpenProcess.Find() != nil || procGetExitCodeProcess.Find() != nil || procCloseHandle.Find() != nil {
		return true
	}
	h, _, err := procOpenProcess.Call(winProcessQueryLimitedInfo, 0, uintptr(uint32(pid)))
	if h == 0 {
		return err == winErrAccessDenied
	}
	defer procCloseHandle.Call(h)
	var exitCode uint32
	r1, _, _ := procGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&exitCode)))
	if r1 == 0 {
		return true
	}
	return exitCode == winStillActive
}

func lookupProcessDetails(pid int) ProcessDetails {
	if !pidAlive(pid) {
		return ProcessDetails{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	script := fmt.Sprintf(`$ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-CimInstance Win32_Process -Filter "ProcessId=%d" | Select-Object ExecutablePath,CommandLine | ConvertTo-Json -Compress`, pid)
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

		if pid == os.Getpid() {
			if cmd := selfProcessCmdline(); cmd != "" {
				res[pid] = cmd
				continue
			}
		}
		// Fast dead-PID check via OpenProcess avoids spawning PowerShell or returning stale cached
		// command lines for recently-exited daemon files (e.g. during account-switch restarts).
		if !pidAlive(pid) {
			continue
		}
		if cached, ok := getCachedCmdline(pid, now); ok {
			res[pid] = cached
			continue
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
		script := fmt.Sprintf(`$ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-CimInstance Win32_Process -Filter "%s" | Select-Object ProcessId,ExecutablePath,CommandLine | ConvertTo-Json -Compress`, strings.Join(clauses, " OR "))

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
