package main

import (
	"strings"
	"testing"

	"antigravity-mobile/internal/i18n"
)

func TestPhase1_DesktopPairingAndRelayShellLocalization(t *testing.T) {
	// 1. Pairing page aria-label localized in Japanese
	pairJa := renderDesktopPairingHTML(i18n.LangJa)
	if strings.Contains(pairJa, `aria-label="Language"`) {
		t.Fatalf("expected Japanese aria-label on lang-bar, got English fallback")
	}

	// 2. Relay shell has localized boot error vars, permanent block codes, cooldown branch, and dynamic title
	shellDe := renderDesktopRelayShellHTML(i18n.LangDe)
	for _, want := range []string{
		"var PAIR_TITLE =",
		"var BOOT_TITLE =",
		"var WAIT_TITLE =",
		"var BOOT_ERR_OFFLINE =",
		"var BOOT_ERR_EMPTY =",
		"var BOOT_ERR_FAILED =",
		"headless_hub: true",
		"profile_remote_launch_disabled: true",
		"cli_binary_missing: true",
		"document.title = WAIT_TITLE;",
	} {
		if !strings.Contains(shellDe, want) {
			t.Errorf("relay shell (de) missing %q", want)
		}
	}
	if strings.Contains(shellDe, `aria-label="Language"`) {
		t.Errorf("relay shell (de) still has hardcoded English aria-label")
	}
}

func TestPhase1_EarlyLangFlagValidation(t *testing.T) {
	// Empty --lang= must fail with error
	if _, _, err := extractGlobalCLIFlags([]string{"status", "--lang="}); err == nil {
		t.Fatalf("expected error for empty --lang=")
	}
	// Unsupported --lang must fail with error listing supported locales
	if _, _, err := extractGlobalCLIFlags([]string{"status", "--lang=klingon"}); err == nil {
		t.Fatalf("expected error for unsupported --lang=klingon")
	} else if !strings.Contains(err.Error(), "zh-Hant") || !strings.Contains(err.Error(), "he") {
		t.Fatalf("expected supported locales in error, got %q", err.Error())
	}
	// Trailing --lang=ja localizes earlier flag error (--data-dir=)
	_, _, err := extractGlobalCLIFlags([]string{"--data-dir=", "--lang=ja"})
	if err == nil {
		t.Fatalf("expected error for empty --data-dir=")
	}
	if strings.Contains(err.Error(), "requires a non-empty directory path") {
		t.Fatalf("expected Japanese localized flag error, got English: %q", err.Error())
	}
	// Valid 20-locale codes accepted
	for _, loc := range i18n.AllLocales() {
		_, opts, err := extractGlobalCLIFlags([]string{"status", "--lang", loc})
		if err != nil {
			t.Errorf("expected valid locale %q accepted, got err: %v", loc, err)
		}
		if opts.Lang != loc {
			t.Errorf("opts.Lang = %q, want %q", opts.Lang, loc)
		}
	}
}
