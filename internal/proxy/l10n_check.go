package proxy

import (
	"bytes"
	"fmt"
	"log/slog"

	"antigravity-mobile/internal/i18n"
)

// localizeMainJSChecked runs LocalizeMainJS (Chinese) and warns when it changed nothing.
func localizeMainJSChecked(data []byte) []byte {
	return localizeMainJSCheckedForLang(data, i18n.LangZh)
}

// localizeMainJSCheckedForLang runs LocalizeMainJSForLang and warns on unexpected no-op localization.
func localizeMainJSCheckedForLang(data []byte, lang string) []byte {
	norm := i18n.NormalizeLang(lang)
	out := LocalizeMainJSForLang(data, norm)
	if (norm == i18n.LangZh || norm == i18n.LangZhHant || norm == i18n.LangJa || norm == i18n.LangTr || norm == i18n.LangVi || norm == i18n.LangKo || norm == i18n.LangPtBR || norm == i18n.LangRu || norm == i18n.LangEs || norm == i18n.LangDe || norm == i18n.LangFr || norm == i18n.LangId || norm == i18n.LangTh || norm == i18n.LangIt || norm == i18n.LangPl || norm == i18n.LangAr || norm == i18n.LangUk || norm == i18n.LangHe || norm == i18n.LangMs) && len(data) > 0 && bytes.Equal(out, data) {
		slog.Warn(fmt.Sprintf("[L10n] WARNING: no localization rule matched main.js (%d bytes, lang=%s); upstream IDE bundle may have changed and l10n rules need regeneration", len(data), norm))
	}
	return out
}
