//go:build !windows

package inspector

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func readProcCmdline(pid int) string {
	if pid <= 0 {
		return ""
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil || len(raw) == 0 {
		return ""
	}
	return strings.TrimSpace(string(bytes.ReplaceAll(raw, []byte{0}, []byte{' '})))
}

func lookupProcessDetails(pid int) ProcessDetails {
	if !pidAlive(pid) {
		return ProcessDetails{}
	}

	var d ProcessDetails

	// Linux: /proc/<pid>/exe and /proc/<pid>/cmdline are authoritative and require zero subprocesses.
	if p, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid)); err == nil && p != "" {
		d.ExecutablePath = strings.TrimSuffix(p, " (deleted)")
	}
	if cmd := readProcCmdline(pid); cmd != "" {
		d.CommandLine = cmd
		d.Version = VersionFromCommandLine(cmd)
	}

	if d.ExecutablePath != "" && d.CommandLine != "" {
		return d
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// macOS: `ps -o comm=` prints the full executable path (including spaces).
	if d.ExecutablePath == "" {
		if out, err := exec.CommandContext(ctx, "ps", "-p", fmt.Sprint(pid), "-o", "comm=").Output(); err == nil {
			if p := strings.TrimSpace(string(out)); strings.HasPrefix(p, "/") {
				d.ExecutablePath = p
			}
		}
	}

	if d.CommandLine == "" {
		if out, err := exec.CommandContext(ctx, "ps", "-ww", "-p", fmt.Sprint(pid), "-o", "command=").Output(); err == nil {
			d.CommandLine = strings.TrimSpace(string(out))
			d.Version = VersionFromCommandLine(d.CommandLine)
		}
	}
	return d
}

func parsePSPidCommandLines(out []byte) map[int]string {
	res := make(map[int]string)
	for _, rawLine := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		sp := strings.IndexAny(line, " \t")
		if sp <= 0 {
			continue
		}
		pid, err := strconv.Atoi(line[:sp])
		if err != nil || pid <= 0 {
			continue
		}
		cmd := strings.TrimSpace(line[sp+1:])
		if cmd != "" {
			res[pid] = cmd
		}
	}
	return res
}

func lookupProcessCmdlinesBatch(pids []int) map[int]string {
	res := make(map[int]string, len(pids))
	if len(pids) == 0 {
		return res
	}

	now := time.Now()
	seen := make(map[int]struct{}, len(pids))
	var needPS []string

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
		// Fast dead-PID check via kill(pid, 0) avoids spawning `ps` or returning stale cached
		// command lines for recently-exited daemon files (e.g. during account-switch restarts).
		if !pidAlive(pid) {
			continue
		}
		if cached, ok := getCachedCmdline(pid, now); ok {
			res[pid] = cached
			continue
		}
		if cmd := readProcCmdline(pid); cmd != "" {
			res[pid] = cmd
			setCachedCmdline(pid, cmd, 30*time.Second)
			continue
		}
		needPS = append(needPS, strconv.Itoa(pid))
	}

	if len(needPS) == 0 {
		return res
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// `ps -ww -p p1,p2,...` may exit non-zero if one PID exited mid-flight while still printing
	// remaining live PIDs to stdout, so parse any non-empty output defensively.
	out, _ := exec.CommandContext(ctx, "ps", "-ww", "-p", strings.Join(needPS, ","), "-o", "pid=,command=").Output()
	for pid, cmd := range parsePSPidCommandLines(out) {
		res[pid] = cmd
		setCachedCmdline(pid, cmd, 30*time.Second)
	}
	return res
}
