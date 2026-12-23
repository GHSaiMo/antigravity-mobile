//go:build windows

package i18n

import (
	"os"
	"strings"
)

func isLegacyWindowsConsoleOS() bool {
	for _, key := range []string{"WT_SESSION", "TERM_PROGRAM", "ConEmuPID", "ANSICON"} {
		if strings.TrimSpace(os.Getenv(key)) != "" {
			return false
		}
	}
	return true
}
