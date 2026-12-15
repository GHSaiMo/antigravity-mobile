//go:build !windows

package inspector

import (
	"os/exec"
	"syscall"
	"time"
)

func prepareCLICommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// Run in its own process group so graceful Stop() can terminate agy and any
	// child helper processes together without affecting mgy's own process group.
	cmd.SysProcAttr.Setpgid = true
}

func stopCLIProcess(cmd *exec.Cmd, waitDone <-chan struct{}, timeout time.Duration) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	pid := cmd.Process.Pid
	if pid <= 0 {
		return nil
	}
	// Do not signal a PID that cmd.Wait() has already reaped (avoids PID-reuse races).
	if waitDone != nil {
		select {
		case <-waitDone:
			return nil
		default:
		}
	}

	// Send SIGTERM to the entire process group first; fall back to the single PID.
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}

	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-waitDone:
		return nil
	case <-timer.C:
	}

	if waitDone != nil {
		select {
		case <-waitDone:
			return nil
		default:
		}
	}
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil {
		_ = cmd.Process.Kill()
	}

	killTimer := time.NewTimer(1 * time.Second)
	defer killTimer.Stop()
	select {
	case <-waitDone:
	case <-killTimer.C:
	}
	return nil
}
