package proxy

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/updater"
)

const (
	// defaultAntigravityManifestBaseURL is the fallback generic auto-updater manifest endpoint
	// shipped in Antigravity Desktop's app-update.yml when the config file cannot be located.
	defaultAntigravityManifestBaseURL = "https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/manifest/"

	desktopRemoteUpdateCacheTTL     = 15 * time.Second
	desktopRemoteUpdateStaleTTL     = 1 * time.Hour
	desktopRemoteUpdateFetchTimeout = 6 * time.Second
	desktopRemoteUpdateMaxBytes     = 64 * 1024
)

var (
	antigravityStagingIDRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	safeDesktopVersionRe   = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?([-.][0-9A-Za-z._-]+)?$`)
)

type desktopRemoteUpdateState struct {
	mu             sync.Mutex
	checkedAt      time.Time
	currentVersion string
	latestVersion  string
	flights        flightGroup[string]
	httpClient     *http.Client
	clientProxyKey string
}

type desktopUpdateConfig struct {
	BaseURL       string
	Channel       string
	StagingUserID string
}

// parseSimpleYAMLKeyValues extracts top-level "key: value" scalar entries from a flat YAML document
// (such as electron-updater's app-update.yml and latest-*-mac.yml manifests).
func parseSimpleYAMLKeyValues(content string) map[string]string {
	out := make(map[string]string)
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		raw := sc.Text()
		// Ignore indented nested structures (e.g. files list items) and comments/blank lines.
		if raw == "" || raw[0] == ' ' || raw[0] == '\t' {
			continue
		}
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:colon])
		if key == "" {
			continue
		}
		val := strings.TrimSpace(line[colon+1:])
		if val == "" {
			continue
		}
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		} else if idx := strings.Index(val, " #"); idx >= 0 {
			val = strings.TrimSpace(val[:idx])
		}
		if val != "" {
			out[key] = val
		}
	}
	return out
}

func electronNodeArch(goarch string) string {
	switch strings.ToLower(strings.TrimSpace(goarch)) {
	case "amd64":
		return "x64"
	case "arm64":
		return "arm64"
	case "386":
		return "ia32"
	default:
		return strings.ToLower(strings.TrimSpace(goarch))
	}
}

// antigravityManifestFilename computes the exact electron-updater manifest filename requested by
// Antigravity Desktop (updater.js channel setup + electron-updater Provider.getChannelFilePrefix).
func antigravityManifestFilename(goos, goarch, customChannel string) string {
	osName := strings.ToLower(strings.TrimSpace(goos))
	arch := electronNodeArch(goarch)
	channel := strings.TrimSpace(customChannel)
	if channel == "" {
		if osName == "windows" {
			channel = "latest-" + arch + "-win"
		} else {
			channel = "latest-" + arch
		}
	}
	switch osName {
	case "darwin":
		return channel + "-mac.yml"
	case "windows":
		return channel + ".yml"
	case "linux":
		if arch == "" || arch == "x64" {
			return channel + "-linux.yml"
		}
		return channel + "-linux-" + arch + ".yml"
	default:
		return channel + ".yml"
	}
}

func isRegularFile(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// discoverAntigravityAppUpdateYML locates Antigravity Desktop's app-update.yml, preferring the
// bundle/install directory of the running language_server executable before checking OS defaults.
func discoverAntigravityAppUpdateYML(lsExePath, goos string) string {
	var candidates []string
	if clean := strings.TrimSpace(lsExePath); clean != "" {
		dir := filepath.Dir(clean)
		parent := filepath.Dir(dir)
		grandParent := filepath.Dir(parent)
		candidates = append(candidates,
			filepath.Join(parent, "app-update.yml"),
			filepath.Join(dir, "app-update.yml"),
			filepath.Join(grandParent, "Resources", "app-update.yml"),
			filepath.Join(grandParent, "resources", "app-update.yml"),
		)
	}

	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "darwin":
		candidates = append(candidates, "/Applications/Antigravity.app/Contents/Resources/app-update.yml")
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			candidates = append(candidates, filepath.Join(home, "Applications", "Antigravity.app", "Contents", "Resources", "app-update.yml"))
		}
	case "windows":
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			candidates = append(candidates, filepath.Join(localAppData, "Programs", "Antigravity", "resources", "app-update.yml"))
		}
		if progFiles := strings.TrimSpace(os.Getenv("ProgramFiles")); progFiles != "" {
			candidates = append(candidates, filepath.Join(progFiles, "Antigravity", "resources", "app-update.yml"))
		}
	case "linux":
		candidates = append(candidates,
			"/opt/Antigravity/resources/app-update.yml",
			"/usr/share/antigravity/resources/app-update.yml",
			"/usr/share/antigravity-app/resources/app-update.yml",
		)
	}

	for _, c := range candidates {
		if isRegularFile(c) {
			return c
		}
	}
	return ""
}

// readAntigravityStagingUserID reads electron-updater's persisted .updaterId UUID from Antigravity's
// userData directory so staged rollout queries match the host desktop's exact rollout bucket.
func readAntigravityStagingUserID() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(cfgDir) == "" {
		return ""
	}
	for _, appDir := range []string{"Antigravity", "antigravity"} {
		raw, err := os.ReadFile(filepath.Join(cfgDir, appDir, ".updaterId"))
		if err != nil {
			continue
		}
		id := strings.TrimSpace(string(raw))
		if antigravityStagingIDRe.MatchString(id) {
			return id
		}
	}
	return ""
}

func validateManifestBaseURL(raw string, allowHTTP bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("empty manifest base url")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid manifest base url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(allowHTTP && scheme == "http") {
		return "", fmt.Errorf("unsupported manifest url scheme: %s", u.Scheme)
	}
	if u.Host == "" || u.User != nil {
		return "", fmt.Errorf("invalid manifest url host")
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u.String(), nil
}

func resolveDesktopUpdateConfig(lsExePath, goos string) desktopUpdateConfig {
	cfg := desktopUpdateConfig{
		BaseURL:       defaultAntigravityManifestBaseURL,
		StagingUserID: readAntigravityStagingUserID(),
	}
	ymlPath := discoverAntigravityAppUpdateYML(lsExePath, goos)
	if ymlPath == "" {
		return cfg
	}
	raw, err := os.ReadFile(ymlPath)
	if err != nil {
		return cfg
	}
	kv := parseSimpleYAMLKeyValues(string(raw))
	if prov := strings.ToLower(strings.TrimSpace(kv["provider"])); prov != "" && prov != "generic" {
		return cfg
	}
	if validURL, err := validateManifestBaseURL(kv["url"], false); err == nil {
		cfg.BaseURL = validURL
	}
	if ch := strings.TrimSpace(kv["channel"]); ch != "" {
		cfg.Channel = ch
	}
	return cfg
}

func buildDesktopManifestURL(baseURL, filename string, allowHTTP bool) (string, error) {
	cleanBase, err := validateManifestBaseURL(baseURL, allowHTTP)
	if err != nil {
		return "", err
	}
	name := strings.TrimLeft(strings.TrimSpace(filename), "/")
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid manifest filename: %q", filename)
	}
	return cleanBase + name, nil
}

func (s *desktopRemoteUpdateState) getHTTPClient() *http.Client {
	proxyURL := config.DetectLocalProxy()
	proxyKey := ""
	if proxyURL != nil {
		proxyKey = proxyURL.String()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.httpClient != nil && s.clientProxyKey == proxyKey {
		return s.httpClient
	}

	proxyFunc := func(req *http.Request) (*url.URL, error) {
		if req != nil && req.URL != nil && isLoopbackHost(req.URL.Hostname()) {
			return nil, nil
		}
		if proxyURL != nil {
			return proxyURL, nil
		}
		return http.ProxyFromEnvironment(req)
	}
	tr := &http.Transport{
		Proxy: proxyFunc,
		DialContext: (&net.Dialer{
			Timeout:   desktopRemoteUpdateFetchTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   desktopRemoteUpdateFetchTimeout,
		ResponseHeaderTimeout: desktopRemoteUpdateFetchTimeout,
		IdleConnTimeout:       60 * time.Second,
		MaxIdleConns:          4,
		MaxIdleConnsPerHost:   2,
	}
	client := &http.Client{
		Transport: tr,
		Timeout:   desktopRemoteUpdateFetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			if !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("refusing non-HTTPS redirect")
			}
			if len(via) > 0 && !strings.EqualFold(req.URL.Hostname(), via[0].URL.Hostname()) {
				return fmt.Errorf("refusing cross-host redirect")
			}
			return nil
		},
	}
	oldClient := s.httpClient
	s.httpClient = client
	s.clientProxyKey = proxyKey
	if oldClient != nil {
		if oldTr, ok := oldClient.Transport.(*http.Transport); ok {
			oldTr.CloseIdleConnections()
		}
	}
	return client
}

func fetchDesktopRemoteVersion(
	ctx context.Context,
	client *http.Client,
	cfg desktopUpdateConfig,
	currentVersion string,
	goos string,
	goarch string,
	allowHTTP bool,
) (string, error) {
	filename := antigravityManifestFilename(goos, goarch, cfg.Channel)
	manifestURL, err := buildDesktopManifestURL(cfg.BaseURL, filename, allowHTTP)
	if err != nil {
		return "", err
	}
	var ver string
	for attempt := 0; attempt < 2; attempt++ {
		var retryable bool
		ver, retryable, err = doFetchDesktopRemoteVersion(ctx, client, manifestURL, cfg.StagingUserID, currentVersion)
		if err == nil {
			return ver, nil
		}
		if !retryable || ctx.Err() != nil {
			break
		}
		if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < 1500*time.Millisecond {
			break
		}
	}
	return "", err
}

func doFetchDesktopRemoteVersion(
	ctx context.Context,
	client *http.Client,
	manifestURL string,
	stagingUserID string,
	currentVersion string,
) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("User-Agent", "Multigravity/1.0")
	if normCur := updater.NormalizeVersion(currentVersion); normCur != "" {
		req.Header.Set("x-app-version", normCur)
	}
	if id := strings.TrimSpace(stagingUserID); antigravityStagingIDRe.MatchString(id) {
		req.Header.Set("x-user-staging-id", id)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", true, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests, fmt.Errorf("manifest server returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, desktopRemoteUpdateMaxBytes))
	if err != nil {
		return "", true, err
	}
	kv := parseSimpleYAMLKeyValues(string(body))
	ver := updater.NormalizeVersion(kv["version"])
	if ver == "" || !safeDesktopVersionRe.MatchString(ver) {
		return "", false, fmt.Errorf("invalid or missing version in remote manifest")
	}
	return ver, false, nil
}

func (p *Proxy) invalidateDesktopRemoteUpdateCache() {
	p.desktopRemoteUpdate.mu.Lock()
	p.desktopRemoteUpdate.checkedAt = time.Time{}
	p.desktopRemoteUpdate.latestVersion = ""
	p.desktopRemoteUpdate.currentVersion = ""
	p.desktopRemoteUpdate.mu.Unlock()
}

// IsCLIUpstream reports whether the currently connected upstream instance is Antigravity CLI
// (`agy` / `antigravity-cli`) rather than Antigravity Desktop or IDE.
func (p *Proxy) IsCLIUpstream() bool {
	isCLI, _, _ := p.inspectUpstreamUpdateTarget()
	return isCLI
}

// inspectUpstreamUpdateTarget classifies the currently connected upstream process:
//   - isCLI: true only for standalone Antigravity CLI (`agy` / `antigravity-cli`, excluding
//     Antigravity IDE's `agy --hub`).
//   - skipDesktopManifest: true when the Electron Desktop App remote auto-updater manifest
//     (`app-update.yml` / `antigravity-hub-auto-updater`) does not apply to this upstream
//     (standalone CLI or IDE's `agy --hub`, which uses a separate update channel/version line).
//   - lsExePath: resolved executable path when available.
func (p *Proxy) inspectUpstreamUpdateTarget() (isCLI bool, skipDesktopManifest bool, lsExePath string) {
	if p == nil || p.insp == nil {
		return false, false, ""
	}
	cur := p.insp.Current()
	if cur == nil {
		return false, false, ""
	}
	if cur.IsCLI || inspector.IsAntigravityCLIDataDir(cur.AppDataDir) {
		return true, true, ""
	}
	if cur.PID > 0 {
		details := lookupProcessDetails(cur.PID)
		if inspector.IsAntigravityCLIProcess(details.ExecutablePath, details.CommandLine) {
			return true, true, details.ExecutablePath
		}
		if inspector.IsAntigravityIDEHubProcess(details.ExecutablePath, details.CommandLine) {
			return false, true, details.ExecutablePath
		}
		return false, false, details.ExecutablePath
	}
	return false, false, ""
}

// checkDesktopRemoteVersion verifies the latest Antigravity Desktop version directly against the
// remote auto-updater manifest (using the host's .updaterId for staged rollout parity).
//
// Antigravity Desktop's GetUpdateStatus RPC only returns cached in-memory state from its hourly
// check and drops the pending version during download-progress or transient download errors, so
// checking the remote manifest ensures mobile/web clients see the real latest version immediately.
//
// When connected to Antigravity CLI (`agy` / `antigravity-cli`) or Antigravity IDE's `agy --hub`,
// the Desktop App manifest check is skipped because they use a separate update channel/version line
// from Electron `Antigravity.app` (falling back to upstream GetUpdateStatus RPC only).
func (p *Proxy) checkDesktopRemoteVersion(ctx context.Context, currentVersion string, force bool) (string, error) {
	normCur := updater.NormalizeVersion(currentVersion)
	_, skipDesktopManifest, lsExePath := p.inspectUpstreamUpdateTarget()
	if skipDesktopManifest {
		return "", nil
	}
	if p.desktopRemoteUpdateCheckFn != nil {
		return p.desktopRemoteUpdateCheckFn(ctx, normCur, force)
	}
	// Skip real internet checks in unit tests that construct a mock Proxy without an inspector.
	if p.insp == nil {
		return "", nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	var staleVer string
	now := time.Now()
	p.desktopRemoteUpdate.mu.Lock()
	if p.desktopRemoteUpdate.latestVersion != "" &&
		p.desktopRemoteUpdate.currentVersion == normCur &&
		!p.desktopRemoteUpdate.checkedAt.IsZero() {
		age := now.Sub(p.desktopRemoteUpdate.checkedAt)
		if !force && age < desktopRemoteUpdateCacheTTL {
			ver := p.desktopRemoteUpdate.latestVersion
			p.desktopRemoteUpdate.mu.Unlock()
			return ver, nil
		}
		if age < desktopRemoteUpdateStaleTTL {
			staleVer = p.desktopRemoteUpdate.latestVersion
		}
	}
	p.desktopRemoteUpdate.mu.Unlock()

	flightKey := normCur
	if force {
		flightKey = "force:" + normCur
	}
	ver, err := p.desktopRemoteUpdate.flights.do(flightKey, func() (string, error) {
		cfg := resolveDesktopUpdateConfig(lsExePath, runtime.GOOS)
		fctx, cancel := context.WithTimeout(context.Background(), desktopRemoteUpdateFetchTimeout)
		defer cancel()
		client := p.desktopRemoteUpdate.getHTTPClient()
		v, ferr := fetchDesktopRemoteVersion(fctx, client, cfg, normCur, runtime.GOOS, runtime.GOARCH, false)
		if ferr != nil {
			return "", ferr
		}
		p.desktopRemoteUpdate.mu.Lock()
		p.desktopRemoteUpdate.checkedAt = time.Now()
		p.desktopRemoteUpdate.currentVersion = normCur
		p.desktopRemoteUpdate.latestVersion = v
		p.desktopRemoteUpdate.mu.Unlock()
		return v, nil
	})
	if err != nil && staleVer != "" {
		return staleVer, err
	}
	return ver, err
}

// DesktopAppIdentity identifies the desktop app instance that owns the connected upstream
// language_server, so per-instance features (such as foreground detection) can tell this gateway's
// Antigravity window apart from another instance running side by side. Zero values mean unknown.
type DesktopAppIdentity struct {
	// BundlePath is the macOS .app bundle containing the upstream language_server.
	BundlePath string
	// AncestorPIDs are the language_server's ancestor PIDs, nearest first (the desktop app's main
	// process is normally the first entry).
	AncestorPIDs []int
}

// lookupProcessAncestors is a seam for tests.
var lookupProcessAncestors = inspector.LookupProcessAncestors

// UpstreamDesktopAppIdentity reports the desktop app instance behind the current upstream. It is
// empty when no upstream is connected, when the upstream is Antigravity CLI, or when the OS does not
// expose the information.
func (p *Proxy) UpstreamDesktopAppIdentity() DesktopAppIdentity {
	if p == nil || p.insp == nil {
		return DesktopAppIdentity{}
	}
	cur := p.insp.Current()
	if cur == nil || cur.PID <= 0 || cur.IsCLI || inspector.IsAntigravityCLIDataDir(cur.AppDataDir) {
		return DesktopAppIdentity{}
	}
	details := lookupProcessDetails(cur.PID)
	if inspector.IsAntigravityCLIProcess(details.ExecutablePath, details.CommandLine) {
		return DesktopAppIdentity{}
	}
	return DesktopAppIdentity{
		BundlePath:   inspector.AppBundleFromExecutable(details.ExecutablePath),
		AncestorPIDs: lookupProcessAncestors(cur.PID, 4),
	}
}
