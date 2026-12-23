package i18n

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

const (
	unicodeLRI = "\u2066" // LEFT-TO-RIGHT ISOLATE
	unicodePDI = "\u2069" // POP DIRECTIONAL ISOLATE
)

var legacyCLIAsciiReplacer = strings.NewReplacer(
	"✅", "[OK]",
	"❌", "[ERR]",
	"⚠️ ", "[WARN] ",
	"⚠️", "[WARN]",
	"⚠", "[WARN]",
	"ℹ️ ", "[INFO] ",
	"ℹ️", "[INFO]",
	"ℹ", "[INFO]",
	"💡", "[TIP]",
	"🔑", "[KEY]",
	"🔄", "[SYNC]",
	"⏳", "[WAIT]",
	"🎉", "[DONE]",
	"🛸", "[MGY]",
	"☁️", "[CF]",
	"☁", "[CF]",
	"📁", "[DIR]",
	"📄", "[FILE]",
	"📋", "[STATUS]",
	"🔎", "[CHECK]",
	"🔍", "[CHECK]",
	"🛑", "[STOP]",
	"⏸️ ", "[PAUSED] ",
	"⏸️", "[PAUSED]",
	"⏸", "[PAUSED]",
	"🔀", "[MODE]",
	"🛡️ ", "[SAFE] ",
	"🛡️", "[SAFE]",
	"🛡", "[SAFE]",
	"🧹", "[CLEAN]",
	"🚀", "[GO]",
	"💾", "[SAVE]",
	"🧪", "[TEST]",
	"📱", "[MOBILE]",
	"🔐", "[E2EE]",
	"⏬", "[DL]",
	"⚡", "[FAST]",
	"🌐", "[NET]",
	"•", "-",
	"·", "-",
	"→", "->",
)

// IsLegacyWindowsConsole reports whether CLI output should fall back to ASCII status glyphs
// (true on legacy Windows conhost.exe without WT_SESSION/TERM_PROGRAM/ConEmuPID/ANSICON,
// or whenever MGY_CLI_ASCII=1 is set).
func IsLegacyWindowsConsole() bool {
	if strings.TrimSpace(os.Getenv("MGY_CLI_ASCII")) == "1" {
		return true
	}
	return isLegacyWindowsConsoleOS()
}

// SanitizeCLI replaces emoji and fragile Unicode symbols with clean ASCII equivalents
// on legacy Windows conhost.exe (or when MGY_CLI_ASCII=1). On modern terminals it returns s unchanged.
func SanitizeCLI(s string) string {
	if !IsLegacyWindowsConsole() {
		return s
	}
	return SanitizeCLIASCII(s)
}

// SanitizeCLIASCII unconditionally converts emoji/Unicode CLI badges to plain ASCII equivalents.
func SanitizeCLIASCII(s string) string {
	return legacyCLIAsciiReplacer.Replace(s)
}

// LRI wraps technical LTR tokens (URLs, paths, flags, env vars, numbers) in Unicode
// Left-to-Right Isolate markers (\u2066...\u2069) when the active language is RTL (ar/he).
func LRI(s string) string {
	return LRIFor(GetLang(), s)
}

// LRIFor wraps s in \u2066...\u2069 when lang is RTL (ar/he).
func LRIFor(lang, s string) string {
	if s == "" || !IsRTL(lang) {
		return s
	}
	return unicodeLRI + s + unicodePDI
}

// FormatCLIKeyValue formats a CLI label/value pair:
// - LTR locales: single-line "   • <label>: <value>"
// - RTL locales (ar/he): stacked "   • <label>:\n     \u2066<value>\u2069" to prevent terminal BiDi corruption.
func FormatCLIKeyValue(label, value string) string {
	return FormatCLIKeyValueFor(GetLang(), label, value)
}

// FormatCLIKeyValueFor formats a CLI label/value pair for an explicit language.
func FormatCLIKeyValueFor(lang, label, value string) string {
	var out string
	if IsRTL(lang) {
		out = fmt.Sprintf("   • %s:\n     %s", label, LRIFor(lang, value))
	} else {
		out = fmt.Sprintf("   • %s: %s", label, value)
	}
	return SanitizeCLI(out)
}

// FormatCLITable writes a structured CLI table:
// - LTR locales: aligned columns via text/tabwriter.
// - RTL locales (ar/he): stacked "Label:\n  Value" blocks with LTR isolates so non-BiDi terminals
//   never break column alignment or reverse embedded flags/URLs.
func FormatCLITable(out io.Writer, headers []string, rows [][]string) {
	FormatCLITableFor(GetLang(), out, headers, rows)
}

// FormatCLITableFor writes a structured CLI table for an explicit language.
func FormatCLITableFor(lang string, out io.Writer, headers []string, rows [][]string) {
	if IsRTL(lang) {
		for idx, row := range rows {
			if idx > 0 {
				fmt.Fprintln(out)
			}
			for col, cell := range row {
				if col == 0 {
					fmt.Fprintln(out, SanitizeCLI(fmt.Sprintf("%s:", cell)))
					continue
				}
				hdr := ""
				if col < len(headers) {
					hdr = headers[col]
				}
				if hdr != "" {
					fmt.Fprintln(out, SanitizeCLI(fmt.Sprintf("  %s: %s", hdr, LRIFor(lang, cell))))
				} else {
					fmt.Fprintln(out, SanitizeCLI(fmt.Sprintf("  %s", LRIFor(lang, cell))))
				}
			}
		}
		return
	}

	tw := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	if len(headers) > 0 {
		fmt.Fprintln(tw, SanitizeCLI(strings.Join(headers, "\t")))
		seps := make([]string, len(headers))
		for i, h := range headers {
			n := len([]rune(h))
			if n < 4 {
				n = 4
			}
			if n > 16 {
				n = 16
			}
			seps[i] = strings.Repeat("-", n)
		}
		fmt.Fprintln(tw, strings.Join(seps, "\t"))
	}
	for _, row := range rows {
		fmt.Fprintln(tw, SanitizeCLI(strings.Join(row, "\t")))
	}
	_ = tw.Flush()
}

// CLIPrint writes s to out with legacy Windows ASCII sanitization applied when needed.
func CLIPrint(out io.Writer, s string) (int, error) {
	return fmt.Fprint(out, SanitizeCLI(s))
}

// CLIPrintln writes s + newline to out with legacy Windows ASCII sanitization applied when needed.
func CLIPrintln(out io.Writer, s string) (int, error) {
	return fmt.Fprintln(out, SanitizeCLI(s))
}
