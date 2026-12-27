//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"antigravity-mobile/internal/service"
)

const (
	winTaskStateRunning = 4
	winSynchronize      = 0x00100000
)

func appendSelfRestartHelperLog(logPath, msg string) {
	p := strings.TrimSpace(logPath)
	if p == "" {
		return
	}
	line := fmt.Sprintf("%s [SelfRestartHelper] %s\r\n", time.Now().Format("15:04:05"), msg)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

func waitWindowsPIDExit(pid int, timeout time.Duration) bool {
	if pid <= 0 {
		return true
	}
	// Fast kernel wait via SYNCHRONIZE handle (zero polling CPU).
	h, err := syscall.OpenProcess(winSynchronize, false, uint32(pid))
	if err == nil {
		defer syscall.CloseHandle(h)
		ms := uint32(timeout.Milliseconds())
		if ms == 0 {
			ms = 1
		}
		event, wErr := syscall.WaitForSingleObject(h, ms)
		return wErr == nil && event == syscall.WAIT_OBJECT_0
	}
	if errno, ok := err.(syscall.Errno); ok && errno == winErrInvalidParameter {
		return true
	}

	// Fallback poll if SYNCHRONIZE was denied (e.g., cross-token boundary).
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if exited, _ := checkWindowsProcessExited(pid); exited {
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

func runHiddenSchtasks(timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "schtasks.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow,
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func spawnSelfGatewayDirect(selfExe string, gatewayArgs []string, workDir, logPath string) error {
	exe := strings.TrimSpace(selfExe)
	if exe == "" {
		return fmt.Errorf("empty gateway executable path")
	}
	cmd := exec.Command(exe, gatewayArgs...)
	if wd := strings.TrimSpace(workDir); wd != "" {
		if fi, err := os.Stat(wd); err == nil && fi.IsDir() {
			cmd.Dir = wd
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNewProcessGroup | winCreateNoWindow,
	}
	if err := cmd.Start(); err != nil {
		appendSelfRestartHelperLog(logPath, fmt.Sprintf("Direct spawn failed: %v", err))
		return err
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
		_ = cmd.Process.Release()
	}
	appendSelfRestartHelperLog(logPath, fmt.Sprintf("Direct spawn started pid=%d exe=%s", pid, exe))
	return nil
}

func restartWindowsScheduledTaskFromHelper(taskName, selfExe string, gatewayArgs []string, workDir, logPath string) {
	// 1. Wait up to 10s for Task Scheduler to transition task out of Running (4).
	state, stErr := service.WindowsTaskCOMGetState(taskName)
	if stErr != nil {
		appendSelfRestartHelperLog(logPath, fmt.Sprintf("COM GetTask(%s) failed: %v", taskName, stErr))
	} else {
		for i := 0; i < 40 && state == winTaskStateRunning; i++ {
			time.Sleep(250 * time.Millisecond)
			if next, err := service.WindowsTaskCOMGetState(taskName); err == nil {
				state = next
			} else {
				break
			}
		}
		if state == winTaskStateRunning {
			appendSelfRestartHelperLog(logPath, "Task still Running after old PID exit; calling Stop(0)")
			if err := service.WindowsTaskCOMStop(taskName); err != nil {
				_, _ = runHiddenSchtasks(8*time.Second, "/end", "/tn", taskName)
			}
			for j := 0; j < 20; j++ {
				time.Sleep(250 * time.Millisecond)
				if next, err := service.WindowsTaskCOMGetState(taskName); err == nil && next != winTaskStateRunning {
					state = next
					break
				}
			}
		}
	}

	time.Sleep(300 * time.Millisecond)

	restarted := false
	for attempt := 0; attempt < 4 && !restarted; attempt++ {
		if curState, err := service.WindowsTaskCOMGetState(taskName); err == nil && curState == winTaskStateRunning {
			if stopErr := service.WindowsTaskCOMStop(taskName); stopErr != nil {
				_, _ = runHiddenSchtasks(8*time.Second, "/end", "/tn", taskName)
			}
			time.Sleep(500 * time.Millisecond)
		}

		// Try COM task.Run($null) first (locale-independent, zero subprocesses).
		if err := service.WindowsTaskCOMRun(taskName); err == nil {
			for w := 0; w < 5; w++ {
				time.Sleep(300 * time.Millisecond)
				if st, sErr := service.WindowsTaskCOMGetState(taskName); sErr == nil && st == winTaskStateRunning {
					appendSelfRestartHelperLog(logPath, fmt.Sprintf("Task restarted via COM (try=%d)", attempt))
					restarted = true
					break
				}
			}
			if restarted {
				break
			}
			appendSelfRestartHelperLog(logPath, fmt.Sprintf("COM task.Run returned handle but task not Running yet (try=%d)", attempt))
		} else {
			appendSelfRestartHelperLog(logPath, fmt.Sprintf("COM task.Run failed (try=%d): %v", attempt, err))
		}

		// Fallback: schtasks.exe /run /tn <taskName>.
		out, err := runHiddenSchtasks(10*time.Second, "/run", "/tn", taskName)
		if err == nil {
			// Verify state via COM when readable; if COM GetTask was denied, trust schtasks rc=0.
			if _, checkErr := service.WindowsTaskCOMGetState(taskName); checkErr != nil {
				appendSelfRestartHelperLog(logPath, fmt.Sprintf("Task restarted via schtasks without COM (try=%d)", attempt))
				restarted = true
				break
			}
			for w := 0; w < 5; w++ {
				time.Sleep(300 * time.Millisecond)
				if st, sErr := service.WindowsTaskCOMGetState(taskName); sErr == nil && st == winTaskStateRunning {
					appendSelfRestartHelperLog(logPath, fmt.Sprintf("Task restarted via schtasks (try=%d)", attempt))
					restarted = true
					break
				}
			}
			if restarted {
				break
			}
			appendSelfRestartHelperLog(logPath, fmt.Sprintf("schtasks /run exited 0 but task not Running (try=%d)", attempt))
		} else {
			appendSelfRestartHelperLog(logPath, fmt.Sprintf("schtasks /run failed (try=%d): %v (%s)", attempt, err, out))
		}
		time.Sleep(600 * time.Millisecond)
	}

	if !restarted {
		appendSelfRestartHelperLog(logPath, "Scheduled task restart unsuccessful; falling back to direct spawn")
		_ = spawnSelfGatewayDirect(selfExe, gatewayArgs, workDir, logPath)
	}
}

func runSelfRestartHelperCmd(args []string) int {
	cfg, err := parseSelfRestartHelperArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "self-restart-helper: %v\n", err)
		return 1
	}
	if cfg.Probe {
		fmt.Fprintln(os.Stdout, selfRestartHelperProbeMark)
		return 0
	}

	appendSelfRestartHelperLog(cfg.LogPath, fmt.Sprintf(
		"Started native helper pid=%d in_job=%v wait_pid=%d task=%s",
		os.Getpid(), isCurrentProcessInJob(), cfg.WaitPID, cfg.TaskName,
	))

	// Immediately signal readiness BEFORE waiting for the old gateway PID to exit.
	// If the parent already timed out on this attempt and deleted readyPath, abort cleanly
	// so a late Explorer-spawned helper can never race with a fallback helper.
	if rp := strings.TrimSpace(cfg.ReadyPath); rp != "" {
		if wErr := signalWindowsHelperReadyMarker(rp); wErr != nil {
			if errors.Is(wErr, errSelfRestartReadyMarkerAborted) {
				appendSelfRestartHelperLog(cfg.LogPath, fmt.Sprintf("Ready marker %s already removed by parent; aborting stale helper", rp))
				return 0
			}
			appendSelfRestartHelperLog(cfg.LogPath, fmt.Sprintf("Failed writing ready marker %s: %v", rp, wErr))
		}
	}

	// Wait for the old gateway process to exit and release listening ports / instance lock.
	if cfg.WaitPID > 0 {
		if !waitWindowsPIDExit(cfg.WaitPID, 20*time.Second) {
			appendSelfRestartHelperLog(cfg.LogPath, fmt.Sprintf("Old process %d still alive after 20s wait", cfg.WaitPID))
		}
	}

	selfExe, _ := os.Executable()
	if cfg.TaskName != "" {
		restartWindowsScheduledTaskFromHelper(cfg.TaskName, selfExe, cfg.GatewayArgs, cfg.WorkDir, cfg.LogPath)
	} else {
		time.Sleep(450 * time.Millisecond)
		_ = spawnSelfGatewayDirect(selfExe, cfg.GatewayArgs, cfg.WorkDir, cfg.LogPath)
	}

	// Clean up any temporary one-shot task that launched this helper.
	if once := strings.TrimSpace(cfg.OnceTaskName); once != "" {
		if err := service.WindowsTaskCOMDelete(once); err != nil {
			_, _ = runHiddenSchtasks(8*time.Second, "/delete", "/tn", once, "/f")
		}
	}
	return 0
}
