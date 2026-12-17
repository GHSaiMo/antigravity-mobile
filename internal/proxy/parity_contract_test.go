package proxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type parityManifestFile struct {
	SchemaVersion   int                         `json:"schema_version"`
	AllowedStatuses []string                    `json:"allowed_statuses"`
	Routes          map[string]parityRouteEntry `json:"routes"`
}

type parityRouteEntry struct {
	Category   string `json:"category"`
	DesktopWeb string `json:"desktop_web"`
	WebPWA     string `json:"web_pwa"`
	IOS        string `json:"ios"`
	Android    string `json:"android"`
	Note       string `json:"note"`
}

// TestGatewayRouteParityContract enforces that every /gateway/* and /api/v1/* route
// registered by the Go gateway is explicitly tracked in docs/parity_manifest.json
// with a valid parity status for all 4 client surfaces (Desktop Web, Web PWA, iOS, Android).
func TestGatewayRouteParityContract(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	manifestPath := filepath.Join(repoRoot, "docs", "parity_manifest.json")
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read parity manifest %s: %v", manifestPath, err)
	}
	var manifest parityManifestFile
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("parse parity manifest: %v", err)
	}
	if len(manifest.Routes) == 0 {
		t.Fatalf("parity manifest has no routes")
	}

	validStatus := map[string]bool{
		"supported":       true,
		"native_upstream": true,
		"exempt":          true,
		"planned":         true,
	}

	// Validate manifest entries themselves
	for route, entry := range manifest.Routes {
		if entry.Category == "" {
			t.Errorf("manifest route %s is missing category", route)
		}
		surfaces := map[string]string{
			"desktop_web": entry.DesktopWeb,
			"web_pwa":     entry.WebPWA,
			"ios":         entry.IOS,
			"android":     entry.Android,
		}
		needsNote := false
		for name, st := range surfaces {
			if !validStatus[st] {
				t.Errorf("manifest route %s has invalid %s status %q", route, name, st)
			}
			if st == "exempt" || st == "planned" {
				needsNote = true
			}
		}
		if needsNote && strings.TrimSpace(entry.Note) == "" {
			t.Errorf("manifest route %s has exempt/planned status without explanatory note", route)
		}
	}

	// Extract registered /gateway/* and /api/v1/* routes from gateway router sources
	sourceFiles := []string{
		filepath.Join(repoRoot, "internal", "hub", "pair_node.go"),
		filepath.Join(repoRoot, "cmd", "gateway", "main.go"),
		filepath.Join(repoRoot, "cmd", "gateway", "router.go"),
	}
	for _, pattern := range []string{
		filepath.Join(repoRoot, "internal", "proxy", "proxy*.go"),
		filepath.Join(repoRoot, "internal", "hub", "router*.go"),
	} {
		if matches, globErr := filepath.Glob(pattern); globErr == nil {
			for _, fp := range matches {
				if !strings.HasSuffix(fp, "_test.go") {
					sourceFiles = append(sourceFiles, fp)
				}
			}
		}
	}
	routePatterns := []*regexp.Regexp{
		regexp.MustCompile(`["` + "`" + `](/(?:gateway|api/v1)/[A-Za-z0-9_./{}-]*)["` + "`" + `]`),
		regexp.MustCompile(`"(?:GET|POST|PUT|DELETE|PATCH|HEAD)\s+(/(?:gateway|api/v1)/[A-Za-z0-9_./{}-]*)"`),
	}

	discovered := make(map[string]bool)
	for _, fp := range sourceFiles {
		data, readErr := os.ReadFile(fp)
		if readErr != nil {
			t.Fatalf("read router source %s: %v", fp, readErr)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(line, "HandleFunc") &&
				!strings.Contains(line, "Handle(") &&
				!strings.Contains(line, "case ") &&
				!strings.Contains(line, "HasPrefix(r.URL.Path") &&
				!strings.Contains(line, "HasPrefix(path") &&
				!strings.Contains(line, "r.URL.Path ==") {
				continue
			}
			for _, re := range routePatterns {
				for _, match := range re.FindAllStringSubmatch(line, -1) {
					if len(match) >= 2 {
						r := strings.TrimRight(match[1], "/")
						if r != "" {
							discovered[r] = true
						}
					}
				}
			}
		}
	}

	var missing []string
	for r := range discovered {
		if _, ok := manifest.Routes[r]; !ok {
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("registered gateway routes missing from docs/parity_manifest.json (%d):\n  %s",
			len(missing), strings.Join(missing, "\n  "))
	}

	// Verify canonical design/tokens.json exists and exposes all 7 curated share-card skins
	tokensPath := filepath.Join(repoRoot, "design", "tokens.json")
	rawTokens, err := os.ReadFile(tokensPath)
	if err != nil {
		t.Fatalf("read design/tokens.json: %v", err)
	}
	var tokensDoc struct {
		ShareCardSkins []any `json:"shareCardSkins"`
	}
	if err := json.Unmarshal(rawTokens, &tokensDoc); err != nil {
		t.Fatalf("parse design/tokens.json: %v", err)
	}
	if len(tokensDoc.ShareCardSkins) < 7 {
		t.Errorf("expected at least 7 shareCardSkins in design/tokens.json, got %d", len(tokensDoc.ShareCardSkins))
	}
}
