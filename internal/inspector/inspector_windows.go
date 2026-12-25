//go:build windows

package inspector

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/procutil"
)

// findProcessCandidates uses PowerShell and Get-CimInstance to locate all matching language_server /
// agy processes on Windows (sorted by descending priority then PID), while also noting whether
// Antigravity.exe is running or whether UAC elevation hid CommandLine from a non-elevated gateway.
func (i *Inspector) findProcessCandidates(ctx context.Context) processScanResult {
	cmdCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	psScript := `$ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-CimInstance Win32_Process -Filter "Name LIKE '%language_server%' OR Name='agy.exe' OR Name='antigravity-cli.exe' OR Name LIKE 'Antigravity%'" | Select-Object ProcessId,Name,CommandLine | ConvertTo-Json -Compress`
	cmd := procutil.HideWindow(exec.CommandContext(cmdCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript))
	out, err := cmd.Output()
	if err != nil {
		return processScanResult{Err: fmt.Errorf("failed to query language_server via PowerShell: %w", err)}
	}
	return parseWindowsProcessCandidates(out)
}

func parseWindowsNetstatPorts(out []byte, pidStr string, seen map[int]bool, ports *[]int) {
	lines := bytes.Split(out, []byte("\n"))
	for _, rawLine := range lines {
		line := strings.TrimSpace(string(rawLine))
		if line == "" || !strings.HasPrefix(line, "TCP") {
			continue
		}

		fields := strings.Fields(line)
		// Expected netstat -ano output:
		// Proto  Local Address          Foreign Address        State           PID
		// TCP    127.0.0.1:57015        0.0.0.0:0              LISTENING       18788
		if len(fields) >= 5 {
			state := fields[3]
			rowPID := fields[4]
			if (strings.EqualFold(state, "LISTENING") || strings.Contains(strings.ToUpper(state), "LISTEN")) && rowPID == pidStr {
				localAddr := fields[1]
				if idx := strings.LastIndex(localAddr, ":"); idx != -1 {
					portStr := localAddr[idx+1:]
					if port, err := strconv.Atoi(portStr); err == nil && port > 0 && !seen[port] {
						seen[port] = true
						*ports = append(*ports, port)
					}
				}
			}
		}
	}
}

// findListeningPorts uses netstat -ano -p tcp (and tcpv6 fallback) to query TCP LISTEN ports for a given PID on Windows.
func (i *Inspector) findListeningPorts(ctx context.Context, pid int) ([]int, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	pidStr := strconv.Itoa(pid)
	var ports []int
	seen := make(map[int]bool)

	out, err := procutil.HideWindow(exec.CommandContext(cmdCtx, "netstat", "-ano", "-p", "tcp")).Output()
	if err == nil {
		parseWindowsNetstatPorts(out, pidStr, seen, &ports)
	}
	if len(ports) == 0 {
		if outV6, errV6 := procutil.HideWindow(exec.CommandContext(cmdCtx, "netstat", "-ano", "-p", "tcpv6")).Output(); errV6 == nil {
			parseWindowsNetstatPorts(outV6, pidStr, seen, &ports)
		} else if err != nil {
			return nil, fmt.Errorf("failed to run netstat: %w", err)
		}
	}

	return ports, nil
}
