//go:build windows

package inspector

import (
	"context"
	"os/exec"
	"strconv"
	"time"

	"antigravity-mobile/internal/procutil"
)

func prepareCLICommand(cmd *exec.Cmd) {
	procutil.HideWindow(cmd)
}

func stopCLIProcess(cmd *exec.Cmd, waitDone <-chan struct{}, timeout time.Duration) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	pid := cmd.Process.Pid
	if pid <= 0 {
		return nil
	}
	// Do not taskkill a PID that cmd.Wait() has already reaped (avoids PID-reuse races).
	if waitDone != nil {
		select {
		case <-waitDone:
			return nil
		default:
		}
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	// Terminate the managed agy process tree silently so child helpers are not orphaned.
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	_ = procutil.HideWindow(exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")).Run()

	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-waitDone:
		return nil
	case <-timer.C:
	}

	_ = cmd.Process.Kill()

	killTimer := time.NewTimer(1 * time.Second)
	defer killTimer.Stop()
	select {
	case <-waitDone:
	case <-killTimer.C:
	}
	return nil
}
