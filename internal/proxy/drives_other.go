//go:build !windows

package proxy

func defaultWindowsDriveType(root string) uint32 {
	return 0
}

func defaultListWindowsNonSystemDrives(home string) []string {
	return nil
}
