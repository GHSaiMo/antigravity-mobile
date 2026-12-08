//go:build !unix && !windows

package main

type osLockHandle struct{}

func lockFileNonInheritable(_ string) (osLockHandle, error) {
	return osLockHandle{}, nil
}

func probeSharedLockNonInheritable(_ string) (osLockHandle, error) {
	return osLockHandle{}, nil
}

func unlockFileHandle(_ osLockHandle) error {
	return nil
}
