package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"antigravity-mobile/internal/updater"
)

var (
	semverFallbackPattern     = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
	gatewayDefaultVersionLine = regexp.MustCompile(`(?m)^[ \t]*var[ \t]+Version[ \t]*=[ \t]*"([^"]+)"`)
	androidVersionNameLine    = regexp.MustCompile(`(?m)^[ \t]*versionName[ \t]*=[ \t]*"([^"]+)"`)
	makefileGitDescribeMatch  = regexp.MustCompile(`git describe\s+[^\n]*--match\s+['"]v\[0-9\]\*['"]`)
)

func extractGatewayDefaultVersion(src string) (string, bool) {
	m := gatewayDefaultVersionLine.FindStringSubmatch(src)
	if len(m) < 2 {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

func extractAndroidVersionName(src string) (string, bool) {
	m := androidVersionNameLine.FindStringSubmatch(src)
	if len(m) < 2 {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// gatewayAndAndroidVersionsSynced reports whether cmd/gateway/main.go's fallback Version and
// android/app/build.gradle.kts's versionName are in sync. Exact equality is required except
// during the store-review submission window where Android/iOS strip the prerelease suffix to
// stable "X.Y.Z" while the gateway stays on "X.Y.Z-<prerelease>" until the formal vX.Y.Z tag.
func gatewayAndAndroidVersionsSynced(gwVer, androidVer string) bool {
	if gwVer == "" || androidVer == "" {
		return false
	}
	if gwVer == androidVer {
		return true
	}
	if strings.Contains(androidVer, "-") {
		return false
	}
	return strings.HasPrefix(gwVer, androidVer+"-")
}

func TestDefaultVersionIsValidSemVer(t *testing.T) {
	if !semverFallbackPattern.MatchString(Version) {
		t.Fatalf("cmd/gateway/main.go Version = %q, want valid SemVer without leading 'v' (e.g. 1.3.6 or 1.3.6-beta.2)", Version)
	}
	if norm := updater.NormalizeVersion(Version); norm != Version {
		t.Fatalf("cmd/gateway/main.go Version = %q is not normalized (NormalizeVersion=%q)", Version, norm)
	}

	raw, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read cmd/gateway/main.go: %v", err)
	}
	parsed, ok := extractGatewayDefaultVersion(string(raw))
	if !ok {
		t.Fatalf("could not find `var Version = \"...\"` declaration in cmd/gateway/main.go")
	}
	if !semverFallbackPattern.MatchString(parsed) {
		t.Fatalf("cmd/gateway/main.go source literal Version = %q, want valid SemVer without leading 'v'", parsed)
	}
	if parsed != Version {
		t.Fatalf("runtime Version = %q does not match cmd/gateway/main.go fallback literal %q", Version, parsed)
	}
}

func TestGatewayDefaultVersionMatchesAndroidVersionName(t *testing.T) {
	mainBytes, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read cmd/gateway/main.go: %v", err)
	}
	gwVer, ok := extractGatewayDefaultVersion(string(mainBytes))
	if !ok {
		t.Fatalf("could not parse default var Version from cmd/gateway/main.go")
	}

	gradlePath := filepath.Join("..", "..", "android", "app", "build.gradle.kts")
	gradleBytes, err := os.ReadFile(gradlePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && os.Getenv("GITHUB_ACTIONS") != "true" {
			t.Skipf("skipping cross-platform version sync check: %s not present in partial workspace (e.g. scripts/test-on-nas.sh)", gradlePath)
		}
		t.Fatalf("read %s: %v", gradlePath, err)
	}

	androidVer, ok := extractAndroidVersionName(string(gradleBytes))
	if !ok {
		t.Fatalf("could not parse versionName from %s", gradlePath)
	}
	if !gatewayAndAndroidVersionsSynced(gwVer, androidVer) {
		t.Fatalf("cmd/gateway/main.go default Version (%q) is out of sync with android/app/build.gradle.kts versionName (%q); update both together on release bumps", gwVer, androidVer)
	}
}

func TestMakefileVersionUsesSemVerTagMatch(t *testing.T) {
	makefilePath := filepath.Join("..", "..", "Makefile")
	raw, err := os.ReadFile(makefilePath)
	if err != nil {
		t.Fatalf("read %s: %v", makefilePath, err)
	}
	if !makefileGitDescribeMatch.Match(raw) {
		t.Fatalf("Makefile git describe must include --match 'v[0-9]*' so the rolling 'beta' tag cannot override vX.Y.Z tags")
	}
}

func TestVersionSyncParsers(t *testing.T) {
	t.Run("extractGatewayDefaultVersion", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
			ok   bool
		}{
			{
				name: "stable version",
				src:  "package main\n// var Version = \"0.0.0\"\nvar Version = \"1.3.6\"\n",
				want: "1.3.6",
				ok:   true,
			},
			{
				name: "prerelease version",
				src:  "package main\n\tvar Version = \"1.3.6-beta.2\"\n",
				want: "1.3.6-beta.2",
				ok:   true,
			},
			{
				name: "missing",
				src:  "package main\n// var Version = \"1.3.6\"\n",
				want: "",
				ok:   false,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, ok := extractGatewayDefaultVersion(tc.src)
				if ok != tc.ok || got != tc.want {
					t.Fatalf("extractGatewayDefaultVersion() = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.ok)
				}
			})
		}
	})

	t.Run("extractAndroidVersionName", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
			ok   bool
		}{
			{
				name: "gradle defaultConfig prerelease",
				src:  "defaultConfig {\n        versionCode = 85\n        versionName = \"1.3.6-beta.2\"\n    }\n",
				want: "1.3.6-beta.2",
				ok:   true,
			},
			{
				name: "gradle defaultConfig stable ignoring comment",
				src:  "// versionName = \"0.0.1\"\n        versionName = \"1.3.6\"\n",
				want: "1.3.6",
				ok:   true,
			},
			{
				name: "missing",
				src:  "defaultConfig {\n        versionCode = 85\n    }\n",
				want: "",
				ok:   false,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, ok := extractAndroidVersionName(tc.src)
				if ok != tc.ok || got != tc.want {
					t.Fatalf("extractAndroidVersionName() = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.ok)
				}
			})
		}
	})

	t.Run("gatewayAndAndroidVersionsSynced", func(t *testing.T) {
		cases := []struct {
			name       string
			gwVer      string
			androidVer string
			want       bool
		}{
			{"exact stable match", "1.4.0", "1.4.0", true},
			{"exact prerelease match", "1.4.0-beta.5", "1.4.0-beta.5", true},
			{"store submission window same base", "1.4.0-beta.5", "1.4.0", true},
			{"different minor", "1.3.9", "1.4.0", false},
			{"stale prerelease of older minor", "1.3.9-beta.5", "1.4.0", false},
			{"mismatched prerelease number", "1.4.0-beta.4", "1.4.0-beta.5", false},
			{"android lagging behind stable gateway", "1.4.0", "1.4.0-beta.5", false},
			{"empty", "", "1.4.0", false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if got := gatewayAndAndroidVersionsSynced(tc.gwVer, tc.androidVer); got != tc.want {
					t.Fatalf("gatewayAndAndroidVersionsSynced(%q, %q) = %v, want %v", tc.gwVer, tc.androidVer, got, tc.want)
				}
			})
		}
	})
}
