//go:build windows

package proxy

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	modKernel32Drives    = syscall.NewLazyDLL("kernel32.dll")
	procGetLogicalDrives = modKernel32Drives.NewProc("GetLogicalDrives")
	procGetDriveTypeW    = modKernel32Drives.NewProc("GetDriveTypeW")
)

func defaultWindowsDriveType(root string) uint32 {
	rootPtr, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return 0
	}
	dtype, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(rootPtr)))
	return uint32(dtype)
}

// defaultListWindowsNonSystemDrives returns accessible Windows non-system drive roots
// (e.g. ["D:\\", "E:\\"]) for local fixed disks, RAM disks, and ready removable drives
// (excluding legacy A:/B: floppy slots and the OS system drive).
// Uses GetLogicalDrives + GetDriveTypeW so disconnected network drives and empty optical
// drives are never touched and cannot stall requests.
func defaultListWindowsNonSystemDrives(home string) []string {
	sysDrive := windowsSystemDriveLetter(home)

	mask, _, _ := procGetLogicalDrives.Call()
	if mask == 0 {
		return nil
	}

	var drives []string
	for i := 0; i < 26; i++ {
		if (mask & (1 << uint(i))) == 0 {
			continue
		}
		letter := byte('A' + i)
		if letter == sysDrive {
			continue
		}
		root := string([]byte{letter, ':', '\\'})
		dtype := defaultWindowsDriveType(root)
		switch dtype {
		case winDriveFixed, winDriveRAMDisk:
			drives = append(drives, root)
		case winDriveRemovable:
			if letter == 'A' || letter == 'B' {
				continue
			}
			if fi, err := os.Stat(root); err == nil && fi.IsDir() {
				drives = append(drives, root)
			}
		}
	}
	return drives
}
