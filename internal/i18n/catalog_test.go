package i18n

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode"
)

var (
	reNamedPlaceholder = regexp.MustCompile(`\{[a-zA-Z0-9_]+\}`)
	rePrintfVerb       = regexp.MustCompile(`%(?:\[\d+\])?[+#0 \-]*\d*(?:\.\d+)?[vTtbcdoOqxXUeEfFgGspw%]`)
)

func extractNamedPlaceholders(s string) []string {
	cleaned := strings.ReplaceAll(strings.ReplaceAll(s, "{{", ""), "}}", "")
	matches := reNamedPlaceholder.FindAllString(cleaned, -1)
	sort.Strings(matches)
	return matches
}

func extractPrintfVerbs(s string) []string {
	var verbs []string
	for _, m := range rePrintfVerb.FindAllString(s, -1) {
		if m == "%%" {
			continue
		}
		verbs = append(verbs, m)
	}
	return verbs
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestAll20CatalogsParityGzipAndQuality(t *testing.T) {
	locales := AllLocales()
	if len(locales) != 20 {
		t.Fatalf("AllLocales() len = %d, want 20", len(locales))
	}

	enCatalog := loadCatalog(LangEn)
	if len(enCatalog) < 1000 {
		t.Fatalf("expected >= 1000 catalog keys in en, got %d", len(enCatalog))
	}

	forbiddenWords := []string{"反代", "封号"}
	cjkAllowed := map[string]bool{
		LangZh:     true,
		LangZhHant: true,
		LangJa:     true,
	}

	for _, loc := range locales {
		loc := loc
		t.Run(loc, func(t *testing.T) {
			// 1. Embedded .json.gz must load and match on-disk .json byte-for-byte after gunzip.
			gzBytes, err := catalogFS.ReadFile("catalogs/" + loc + ".json.gz")
			if err != nil {
				t.Fatalf("missing embedded catalogs/%s.json.gz: %v", loc, err)
			}
			gr, err := gzip.NewReader(bytes.NewReader(gzBytes))
			if err != nil {
				t.Fatalf("gzip.NewReader(%s): %v", loc, err)
			}
			ungz, err := io.ReadAll(gr)
			_ = gr.Close()
			if err != nil {
				t.Fatalf("gunzip(%s): %v", loc, err)
			}

			diskJSON, err := os.ReadFile(filepath.Join("catalogs", loc+".json"))
			if err != nil {
				t.Fatalf("read catalogs/%s.json: %v", loc, err)
			}
			if !bytes.Equal(ungz, diskJSON) {
				t.Fatalf("catalogs/%s.json.gz does not match catalogs/%s.json — run python3 scripts/sync-gw-i18n-gz.py", loc, loc)
			}

			var parsed map[string]string
			if err := json.Unmarshal(diskJSON, &parsed); err != nil {
				t.Fatalf("json.Unmarshal(%s): %v", loc, err)
			}
			if len(parsed) != len(enCatalog) {
				t.Fatalf("%s key count = %d, want %d (en)", loc, len(parsed), len(enCatalog))
			}

			// 2. Key parity, placeholder parity, no empty strings, no forbidden words, no CJK leaks.
			for k, enVal := range enCatalog {
				val, ok := parsed[k]
				if !ok {
					t.Errorf("%s missing key %q", loc, k)
					continue
				}
				if strings.TrimSpace(val) == "" {
					t.Errorf("%s key %q is empty", loc, k)
				}
				enPH := extractNamedPlaceholders(enVal)
				locPH := extractNamedPlaceholders(val)
				if strings.Join(enPH, ",") != strings.Join(locPH, ",") {
					t.Errorf("%s key %q named placeholders %v != en %v", loc, k, locPH, enPH)
				}
				if strings.HasPrefix(k, "cli.") || strings.HasPrefix(k, "api.") || strings.HasPrefix(k, "desktop.") {
					enVerbs := extractPrintfVerbs(enVal)
					locVerbs := extractPrintfVerbs(val)
					if strings.Join(enVerbs, ",") != strings.Join(locVerbs, ",") {
						t.Errorf("%s key %q printf verbs %v != en %v", loc, k, locVerbs, enVerbs)
					}
				}
				for _, fw := range forbiddenWords {
					if strings.Contains(val, fw) {
						t.Errorf("%s key %q contains forbidden word %q", loc, k, fw)
					}
				}
				if !cjkAllowed[loc] && containsHan(val) {
					t.Errorf("%s key %q leaked Han character in %q", loc, k, val)
				}
				if loc == LangHe && (strings.Contains(val, "«") || strings.Contains(val, "»")) {
					t.Errorf("he key %q contains French guillemet in %q", k, val)
				}
			}
		})
	}
}

func TestInterpolateAndEscapes(t *testing.T) {
	got := Interpolate("Host {host}:{port} literal {{brace}} {missing}", map[string]any{
		"host": "127.0.0.1",
		"port": 58900,
	})
	want := "Host 127.0.0.1:58900 literal {brace} {missing}"
	if got != want {
		t.Fatalf("Interpolate = %q, want %q", got, want)
	}

	// Single-pass safety: a replacement value containing "{other}" must NOT be expanded again.
	singlePass := Interpolate("User: {a}, Next: {b}", map[string]any{
		"a": "{b}",
		"b": "SECRET",
	})
	if singlePass != "User: {b}, Next: SECRET" {
		t.Fatalf("Interpolate was not single-pass: %q", singlePass)
	}
}

func TestLocalePrecedenceGNUGettextAndMacOSList(t *testing.T) {
	// GNU gettext precedence: LC_ALL > LC_MESSAGES > LANGUAGE (colon list) > LANG
	t.Setenv("MGY_LANG", "")
	t.Setenv("MULTIGRAVITY_LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANGUAGE", "xx_XX:de_DE:fr_FR")
	t.Setenv("LANG", "ja_JP.UTF-8")

	if got, sawPosix := detectEnvLocale(); got != LangDe || sawPosix {
		t.Fatalf("detectEnvLocale() with LANGUAGE=xx_XX:de_DE:fr_FR, LANG=ja_JP = (%q, %v), want (de, false)", got, sawPosix)
	}

	// LC_ALL=C disables LANGUAGE per GNU gettext spec
	t.Setenv("LC_ALL", "C")
	if got, sawPosix := detectEnvLocale(); got != "" || !sawPosix {
		t.Fatalf("detectEnvLocale() with LC_ALL=C = (%q, %v), want ('', true)", got, sawPosix)
	}

	// LC_MESSAGES overrides LANGUAGE and LANG
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "pl_PL.UTF-8")
	if got, sawPosix := detectEnvLocale(); got != LangPl || sawPosix {
		t.Fatalf("detectEnvLocale() with LC_MESSAGES=pl_PL = (%q, %v), want (pl, false)", got, sawPosix)
	}

	// macOS AppleLanguages multi-entry scan picks first supported locale when entry #1 is unsupported (nl-NL)
	rawApple := "(\n    \"nl-NL\",\n    \"fr-FR\",\n    \"en-US\"\n)"
	all := parseMacOSDefaultsListAll(rawApple)
	if len(all) != 3 || all[0] != "nl-NL" || all[1] != "fr-FR" {
		t.Fatalf("parseMacOSDefaultsListAll = %v, want [nl-NL fr-FR en-US]", all)
	}
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANGUAGE", "")
	t.Setenv("LANG", "")
	if got := detectSystemLanguagePosix(true, func() string { return strings.Join(all, ":") }); got != LangFr {
		t.Fatalf("detectSystemLanguagePosix([nl-NL,fr-FR,en-US]) = %q, want fr", got)
	}
	if got := detectSystemNativeLocalePosix(true, func() string { return strings.Join(all, ":") }); got != "nl-NL" {
		t.Fatalf("detectSystemNativeLocalePosix([nl-NL,fr-FR,en-US]) = %q, want nl-NL", got)
	}
}

func TestResolveHTTPLangPrecedence(t *testing.T) {
	prev := GetLang()
	SetLang(LangZh)
	t.Cleanup(func() { SetLang(prev) })

	// X-Mgy-Lang > ?lang= > cookie > Accept-Language > gateway default
	if got := ResolveHTTPLang("ja", "de", "fr", "es-ES,es;q=0.9"); got != LangJa {
		t.Fatalf("ResolveHTTPLang X-Mgy-Lang priority = %q, want ja", got)
	}
	if got := ResolveHTTPLang("", "de", "fr", "es-ES,es;q=0.9"); got != LangDe {
		t.Fatalf("ResolveHTTPLang ?lang= priority = %q, want de", got)
	}
	if got := ResolveHTTPLang("", "", "fr", "es-ES,es;q=0.9"); got != LangFr {
		t.Fatalf("ResolveHTTPLang cookie priority = %q, want fr", got)
	}
	if got := ResolveHTTPLang("", "", "", "nl-NL;q=0.9,uk-UA;q=0.8"); got != LangUk {
		t.Fatalf("ResolveHTTPLang Accept-Language priority = %q, want uk", got)
	}
	if got := ResolveHTTPLang("", "auto", "fr", "he-IL,he;q=0.9"); got != LangHe {
		t.Fatalf("ResolveHTTPLang ?lang=auto bypass cookie = %q, want he", got)
	}
	if got := ResolveHTTPLang("", "", "", ""); got != LangZh {
		t.Fatalf("ResolveHTTPLang empty fallback = %q, want zh", got)
	}
}

func TestCLIRTLStackedLayoutAndConhostASCIIFallback(t *testing.T) {
	// 1. RTL stacked layout wraps technical values in LRI/PDI isolates and avoids tabwriter columns.
	var rtlBuf bytes.Buffer
	FormatCLITableFor(LangAr, &rtlBuf,
		[]string{"المكوّن", "الحالة", "التفاصيل"},
		[][]string{
			{"WebSocket", "ws://127.0.0.1:19528", "متصل"},
		},
	)
	rtlOut := rtlBuf.String()
	if !strings.Contains(rtlOut, ": \u2066ws://127.0.0.1:19528\u2069") {
		t.Fatalf("RTL FormatCLITableFor missing stacked LRI-isolated URL:\n%s", rtlOut)
	}
	if strings.Contains(rtlOut, "\t") {
		t.Fatalf("RTL FormatCLITableFor must not emit raw tabs:\n%s", rtlOut)
	}

	// 2. LTR table uses aligned columns without LRI isolates.
	var ltrBuf bytes.Buffer
	FormatCLITableFor(LangEn, &ltrBuf,
		[]string{"Component", "Status", "Details"},
		[][]string{
			{"WebSocket", "Port: 19528", "Connected"},
		},
	)
	ltrOut := ltrBuf.String()
	if !strings.Contains(ltrOut, "Component") || !strings.Contains(ltrOut, "Port: 19528") {
		t.Fatalf("LTR FormatCLITableFor missing expected columns:\n%s", ltrOut)
	}
	if strings.Contains(ltrOut, "\u2066") {
		t.Fatalf("LTR FormatCLITableFor must not emit RTL LRI isolates:\n%s", ltrOut)
	}

	// 3. Conhost ASCII fallback via MGY_CLI_ASCII=1.
	t.Setenv("MGY_CLI_ASCII", "1")
	if !IsLegacyWindowsConsole() {
		t.Fatalf("expected IsLegacyWindowsConsole()=true when MGY_CLI_ASCII=1")
	}
	sanitized := SanitizeCLI("✅ Ready · ❌ Failed · ⚠️ Warning · 🔐 E2EE")
	if sanitized != "[OK] Ready - [ERR] Failed - [WARN] Warning - [E2EE] E2EE" {
		t.Fatalf("SanitizeCLI ASCII = %q", sanitized)
	}
}

func TestPluralCategories(t *testing.T) {
	// Arabic 6-form CLDR categories
	arCases := map[int]string{
		0: "zero", 1: "one", 2: "two", 3: "few", 10: "few", 11: "many", 99: "many", 100: "other",
	}
	for n, want := range arCases {
		if got := PluralCategory(LangAr, n); got != want {
			t.Errorf("PluralCategory(ar, %d) = %q, want %q", n, got, want)
		}
	}
	// Russian / Ukrainian East Slavic
	for _, lang := range []string{LangRu, LangUk} {
		if got := PluralCategory(lang, 1); got != "one" {
			t.Errorf("PluralCategory(%s, 1) = %q, want one", lang, got)
		}
		if got := PluralCategory(lang, 2); got != "few" {
			t.Errorf("PluralCategory(%s, 2) = %q, want few", lang, got)
		}
		if got := PluralCategory(lang, 5); got != "many" {
			t.Errorf("PluralCategory(%s, 5) = %q, want many", lang, got)
		}
		if got := PluralCategory(lang, 21); got != "one" {
			t.Errorf("PluralCategory(%s, 21) = %q, want one", lang, got)
		}
	}
	// Hebrew
	if got := PluralCategory(LangHe, 1); got != "one" {
		t.Errorf("PluralCategory(he, 1) = %q, want one", got)
	}
	if got := PluralCategory(LangHe, 2); got != "two" {
		t.Errorf("PluralCategory(he, 2) = %q, want two", got)
	}
	if got := PluralCategory(LangHe, 5); got != "other" {
		t.Errorf("PluralCategory(he, 5) = %q, want other", got)
	}
}
