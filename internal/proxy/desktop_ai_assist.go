package proxy

import (
	"embed"
	"fmt"
	"strings"

	"antigravity-mobile/internal/i18n"
)

//go:embed desktop_ai_assist/*.js
var desktopAIAssistFS embed.FS

var desktopAIAssistScriptRaw = joinEmbeddedJSFragments(desktopAIAssistFS, "desktop_ai_assist")

// desktopAIAssistScript returns the self-contained Desktop Web AI Assist bridge and
// settings/logs UI script, parameterized with the resolved Desktop UI language.
func desktopAIAssistScript(lang string) string {
	norm := i18n.NormalizeLang(lang)
	if norm == "" {
		norm = i18n.LangEn
	}
	// Guard against accidental closing script tag in embedded source.
	safeBody := strings.ReplaceAll(desktopAIAssistScriptRaw, "</script>", `<\/script>`)
	return fmt.Sprintf("window.__MGY_DESKTOP_LANG__ = %q;\n%s", norm, safeBody)
}
