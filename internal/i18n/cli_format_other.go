//go:build !windows

package i18n

func isLegacyWindowsConsoleOS() bool {
	return false
}
