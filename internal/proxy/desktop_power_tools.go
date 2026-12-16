package proxy

import (
	"embed"
	"strings"
)

//go:embed desktop_power_tools/*.js
var desktopPowerToolsFS embed.FS

var desktopPowerToolsScriptRaw = joinEmbeddedJSFragments(desktopPowerToolsFS, "desktop_power_tools")

// desktopPowerToolsScript returns the Desktop Web Power Tools suite:
// 1. Turn navigator pill + floating jump stepper + chapter outline drawer
// 2. Active conversation context-window & token details capsule/popover
// 3. Multi-account cockpit quota switcher + token history/ROI modal
// 4. Next-prompt suggestion chips above the chat composer
// 5. Real-time browser notifications (OS Notification + WebAudio chime + tab title blink + toast)
func desktopPowerToolsScript(_ string) string {
	return strings.ReplaceAll(desktopPowerToolsScriptRaw, "</script>", `<\/script>`)
}
