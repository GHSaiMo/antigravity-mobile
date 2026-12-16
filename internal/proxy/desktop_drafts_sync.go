package proxy

import (
	"embed"
	"fmt"
	"strings"

	"antigravity-mobile/internal/i18n"
)

//go:embed desktop_drafts_sync/*.js
var desktopDraftsSyncFS embed.FS

var desktopDraftsSyncScriptRaw = joinEmbeddedJSFragments(desktopDraftsSyncFS, "desktop_drafts_sync")

// desktopDraftsSyncScript returns the self-contained Desktop Web Roaming Drafts sync bridge:
// 1. Cross-device scope mapping (conv:<id>, new:home, new:project:<pid>, session:*) + "跨端草稿箱" inbox popover
// 2. Canonical plain-text extraction + lossless Lexical RichText sidecar keyed by baseTextHash
// 3. Eager POST /api/v1/attachments upload (zero 200KB truncation loss) + Roaming Attachments Bar + SendUserCascadeMessage injection
// 4. 4-rule mature conflict resolution (sent tombstone, OR-Set attachments, auto-merge, focus-protected conflict banner)
func desktopDraftsSyncScript(lang string) string {
	norm := i18n.NormalizeLang(lang)
	if norm == "" {
		norm = i18n.LangZh
	}
	safeBody := strings.ReplaceAll(desktopDraftsSyncScriptRaw, "</script>", `<\/script>`)
	safeBody = strings.ReplaceAll(safeBody, "</SCRIPT>", `<\/SCRIPT>`)
	return fmt.Sprintf("if (!window.__MGY_DESKTOP_LANG__) window.__MGY_DESKTOP_LANG__ = %q;\n%s", norm, safeBody)
}
