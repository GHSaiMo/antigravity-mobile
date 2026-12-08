//go:build unix

package main

import (
	"errors"
	"fmt"
	"syscall"
)

type osLockHandle int

func lockFileUnix(lockPath string, openFlags int, flockOp int) (osLockHandle, error) {
	fd, err := syscall.Open(lockPath, openFlags|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return -1, fmt.Errorf("open lock file %s: %w", lockPath, err)
	}
	// Reinforce FD_CLOEXEC so spawned child processes (cloudflared, agy) and syscall.Exec never inherit the lock.
	syscall.CloseOnExec(fd)

	if err := syscall.Flock(fd, flockOp|syscall.LOCK_NB); err != nil {
		_ = syscall.Close(fd)
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return -1, ErrInstanceAlreadyRunning
		}
		return -1, fmt.Errorf("flock %s: %w", lockPath, err)
	}
	return osLockHandle(fd), nil
}

func lockFileNonInheritable(lockPath string) (osLockHandle, error) {
	return lockFileUnix(lockPath, syscall.O_CREAT|syscall.O_RDWR, syscall.LOCK_EX)
}

func probeSharedLockNonInheritable(lockPath string) (osLockHandle, error) {
	return lockFileUnix(lockPath, syscall.O_RDONLY, syscall.LOCK_SH)
}

func unlockFileHandle(h osLockHandle) error {
	fd := int(h)
	if fd < 0 {
		return nil
	}
	_ = syscall.Flock(fd, syscall.LOCK_UN)
	return syscall.Close(fd)
}
