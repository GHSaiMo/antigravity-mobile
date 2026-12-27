package proxy

import (
	"embed"
	"fmt"
	"strings"

	"antigravity-mobile/internal/i18n"
)

//go:embed desktop_scheduled_prompts/*.js
var desktopScheduledPromptsFS embed.FS

var desktopScheduledPromptsScriptRaw = joinEmbeddedJSFragments(desktopScheduledPromptsFS, "desktop_scheduled_prompts")

// desktopScheduledPromptsScript returns the self-contained Desktop Web Scheduled Prompts
// overlay (composer footer trigger, upward-expanding scheduled messages card, and schedule/edit
// modal backed by /gateway/scheduled-prompts).
func desktopScheduledPromptsScript(lang string) string {
	norm := i18n.NormalizeLang(lang)
	if norm == "" {
		norm = i18n.LangZh
	}
	safeBody := strings.ReplaceAll(desktopScheduledPromptsScriptRaw, "</script>", `<\/script>`)
	safeBody = strings.ReplaceAll(safeBody, "</SCRIPT>", `<\/SCRIPT>`)
	return fmt.Sprintf("if (!window.__MGY_DESKTOP_LANG__) window.__MGY_DESKTOP_LANG__ = %q;\n%s", norm, safeBody)
}
