//go:build unix

package main

import (
	"errors"
	"fmt"
	"syscall"
)

type osLockHandle int

func lockFileNonInheritable(lockPath string) (osLockHandle, error) {
	fd, err := syscall.Open(lockPath, syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return -1, fmt.Errorf("open lock file %s: %w", lockPath, err)
	}
	// Reinforce FD_CLOEXEC so spawned child processes (cloudflared, agy) and syscall.Exec never inherit the lock.
	syscall.CloseOnExec(fd)

	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = syscall.Close(fd)
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return -1, ErrInstanceAlreadyRunning
		}
		return -1, fmt.Errorf("flock %s: %w", lockPath, err)
	}
	return osLockHandle(fd), nil
}

func unlockFileHandle(h osLockHandle) error {
	fd := int(h)
	if fd < 0 {
		return nil
	}
	_ = syscall.Flock(fd, syscall.LOCK_UN)
	return syscall.Close(fd)
}
