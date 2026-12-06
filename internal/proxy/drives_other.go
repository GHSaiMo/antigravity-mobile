//go:build !windows

package proxy

func defaultListWindowsNonSystemDrives(home string) []string {
	return nil
}
