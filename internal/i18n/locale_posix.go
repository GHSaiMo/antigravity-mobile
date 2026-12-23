//go:build !windows

package i18n

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// macOSLocaleReader can be overridden in unit tests to avoid reading host defaults.
var macOSLocaleReader = readMacOSLocale

// DetectSystemLanguage detects the system UI language on POSIX systems (macOS, Linux).
// It checks standard POSIX locale variables in order: LC_ALL -> LC_MESSAGES -> LANG -> LANGUAGE.
// Neutral POSIX placeholders (e.g. C, POSIX, C.UTF-8, UTF-8) are deferred so macOS can still
// resolve the real desktop UI language via AppleLanguages (important under VS Code / tmux / LaunchAgent);
// on Linux/minimal POSIX environments where no OS UI language is available, they fall back to English.
func DetectSystemLanguage() string {
	return detectSystemLanguagePosix(runtime.GOOS == "darwin", macOSLocaleReader)
}

// DetectSystemNativeLocale detects the real system BCP-47 locale (e.g. "fr-FR", "ko-KR", "zh-TW", "ja-JP", "tr-TR")
// without collapsing unsupported UI languages to "en".
func DetectSystemNativeLocale() string {
	return detectSystemNativeLocalePosix(runtime.GOOS == "darwin", macOSLocaleReader)
}

func detectSystemNativeLocalePosix(isDarwin bool, macReader func() string) string {
	if native, sawPosixFallback := detectEnvNativeLocale(); native != "" {
		return native
	} else {
		if isDarwin && macReader != nil {
			for _, candidate := range splitLocaleCandidates(macReader()) {
				if macLocale := cleanNativeLocaleTag(candidate); macLocale != "" {
					return macLocale
				}
			}
		}
		if sawPosixFallback {
			return LangEn
		}
	}
	return LangEn
}

func detectSystemLanguagePosix(isDarwin bool, macReader func() string) string {
	if lang, sawPosixFallback := detectEnvLocale(); lang != "" {
		return lang
	} else {
		if isDarwin && macReader != nil {
			candidates := splitLocaleCandidates(macReader())
			if len(candidates) > 0 {
				for _, candidate := range candidates {
					if norm := normalizeLang(candidate); norm != "" {
						return norm
					}
				}
				return LangEn
			}
		}
		if sawPosixFallback {
			return LangEn
		}
	}
	// When nothing is set in the environment and no OS UI language is available, default to English.
	return LangEn
}

func splitLocaleCandidates(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ':'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func readMacOSLocale() string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLanguages").Output()
	if err == nil {
		if all := parseMacOSDefaultsListAll(string(out)); len(all) > 0 {
			return strings.Join(all, ",")
		}
	}
	out, err = exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLocale").Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

func parseMacOSDefaultsListAll(out string) []string {
	var res []string
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.Trim(strings.TrimSpace(line), "\",()")
		if trimmed == "" {
			continue
		}
		res = append(res, trimmed)
	}
	return res
}

func parseMacOSDefaultsList(out string) string {
	if all := parseMacOSDefaultsListAll(out); len(all) > 0 {
		return all[0]
	}
	return ""
}
