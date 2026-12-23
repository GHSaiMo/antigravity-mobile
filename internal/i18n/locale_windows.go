//go:build windows

package i18n

import (
	"syscall"
	"unsafe"
)

var (
	modKernel32                      = syscall.NewLazyDLL("kernel32.dll")
	procGetUserDefaultUILanguage     = modKernel32.NewProc("GetUserDefaultUILanguage")
	procGetUserDefaultLocaleName     = modKernel32.NewProc("GetUserDefaultLocaleName")
	procGetUserPreferredUILanguages  = modKernel32.NewProc("GetUserPreferredUILanguages")
)

const muiLanguageName = 0x8

// readWindowsPreferredUILanguages queries Win32 GetUserPreferredUILanguages(MUI_LANGUAGE_NAME)
// and returns the user's ordered list of BCP-47 UI language tags (e.g. ["nl-NL", "de-DE", "en-US"]).
func readWindowsPreferredUILanguages() []string {
	if procGetUserPreferredUILanguages.Find() != nil {
		return nil
	}
	var numLangs uint32
	var bufSize uint32
	r, _, _ := procGetUserPreferredUILanguages.Call(
		uintptr(muiLanguageName),
		uintptr(unsafe.Pointer(&numLangs)),
		0,
		uintptr(unsafe.Pointer(&bufSize)),
	)
	if r == 0 || bufSize == 0 || bufSize > 4096 {
		return nil
	}
	buf := make([]uint16, bufSize)
	r, _, _ = procGetUserPreferredUILanguages.Call(
		uintptr(muiLanguageName),
		uintptr(unsafe.Pointer(&numLangs)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&bufSize)),
	)
	if r == 0 {
		return nil
	}
	var langs []string
	start := 0
	for i := 0; i < len(buf); i++ {
		if buf[i] == 0 {
			if i == start {
				break // double-null terminator
			}
			if tag := syscall.UTF16ToString(buf[start:i]); tag != "" {
				langs = append(langs, tag)
			}
			start = i + 1
		}
	}
	return langs
}

// DetectSystemNativeLocale detects the real system BCP-47 locale on Windows (e.g. "fr-FR", "ko-KR", "zh-TW", "tr-TR").
func DetectSystemNativeLocale() string {
	if native, _ := detectEnvNativeLocale(); native != "" {
		return native
	}
	for _, raw := range readWindowsPreferredUILanguages() {
		if tag := cleanNativeLocaleTag(raw); tag != "" {
			return tag
		}
	}
	if procGetUserDefaultLocaleName.Find() == nil {
		// LOCALE_NAME_MAX_LENGTH is 85 in WinNls.h.
		var buf [85]uint16
		r, _, _ := procGetUserDefaultLocaleName.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(len(buf)),
		)
		if r > 0 {
			if tag := cleanNativeLocaleTag(syscall.UTF16ToString(buf[:])); tag != "" {
				return tag
			}
		}
	}
	return DetectSystemLanguage()
}

// DetectSystemLanguage detects the system UI language on Windows systems.
// It checks explicit locale environment variables first, deferring neutral POSIX placeholders
// (such as LANG=C.UTF-8 injected by Git Bash / VS Code) to Win32 GetUserPreferredUILanguages
// (scanning the full ordered preference list) and then GetUserDefaultUILanguage.
func DetectSystemLanguage() string {
	lang, sawPosixFallback := detectEnvLocale()
	if lang != "" {
		return lang
	}

	if prefs := readWindowsPreferredUILanguages(); len(prefs) > 0 {
		for _, raw := range prefs {
			if norm := normalizeLang(raw); norm != "" {
				return norm
			}
		}
		return LangEn
	}

	if procGetUserDefaultUILanguage.Find() == nil {
		r, _, _ := procGetUserDefaultUILanguage.Call()
		return windowsLangIDToLang(uint16(r))
	}

	if sawPosixFallback {
		return LangEn
	}

	return LangEn
}
