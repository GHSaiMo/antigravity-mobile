package inspector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/localtls"
)

// InstanceInfo contains discovered runtime information about Antigravity language_server.
type InstanceInfo struct {
	PID          int       `json:"pid"`
	Port         int       `json:"port"`
	Scheme       string    `json:"scheme,omitempty"`
	CSRFToken    string    `json:"-"`
	DiscoveredAt time.Time `json:"discovered_at"`
	IsHealthy    bool      `json:"is_healthy"`
	// Version is the Antigravity version when the discovery source reports it (daemon files); otherwise
	// callers can look it up from the process with LookupProcessDetails.
	Version string `json:"version,omitempty"`
	// AppDataDir is the discovered Antigravity data directory (e.g. ~/.gemini/antigravity or
	// ~/.gemini/antigravity-cli) when known from daemon discovery files. Never serialized to JSON.
	AppDataDir string `json:"-"`
	// IsCLI reports whether this upstream instance is Antigravity CLI (`agy` / `antigravity-cli`)
	// rather than Antigravity Desktop. Never serialized to JSON.
	IsCLI bool `json:"-"`
	// FromCLIServer reports whether this instance was discovered via Antigravity CLI v1.6.0+
	// daemon/cli-server.json. Never serialized to JSON.
	FromCLIServer bool `json:"-"`
	// CLIServerMode records the optional "mode" field from daemon/cli-server.json
	// ("local" for `agy server start/run`, or "remote-control" for `agy remote-control start/serve`).
	// Never serialized to JSON.
	CLIServerMode string `json:"-"`
}

// NormalizeScheme canonicalizes an upstream transport scheme to "http" or "https" (default "https").
func NormalizeScheme(scheme string) string {
	if strings.EqualFold(strings.TrimSpace(scheme), "http") {
		return "http"
	}
	return "https"
}

// UpstreamScheme returns the canonical transport scheme ("https" or "http") for this instance.
func (info InstanceInfo) UpstreamScheme() string {
	return NormalizeScheme(info.Scheme)
}

// UpstreamBaseURL returns "https://127.0.0.1:<port>" or "http://127.0.0.1:<port>" for this instance.
func (info InstanceInfo) UpstreamBaseURL() string {
	return fmt.Sprintf("%s://127.0.0.1:%d", info.UpstreamScheme(), info.Port)
}

// Diagnostic failure reasons reported by Inspector when no healthy language_server is connected.
const (
	ReasonNone                  = ""
	ReasonAntigravityNotRunning = "antigravity_not_running"
	ReasonLSNotReady            = "ls_not_ready"
	ReasonLSAccessDenied        = "ls_access_denied"
	ReasonCLIMissingCSRF        = "cli_missing_csrf"
)

// UpstreamDiscoverer defines the contract for discovering and monitoring Antigravity language_server instances.
type UpstreamDiscoverer interface {
	Current() *InstanceInfo
	Scan() *InstanceInfo
	Start()
	Stop()
	OnUpdate(fn func(InstanceInfo))
}

// ForceScanner is optionally implemented by UpstreamDiscoverer to bypass exponential backoff
// on user-initiated rescan or on-demand request recovery.
type ForceScanner interface {
	ForceScan() *InstanceInfo
}

// BackoffResetter is optionally implemented by UpstreamDiscoverer to clear exponential
// failed-scan backoff and ForceScan cooldown (for example right after an account switch
// restarts the upstream daemon).
type BackoffResetter interface {
	ResetBackoff()
}

var (
	_ UpstreamDiscoverer          = (*Inspector)(nil)
	_ ForceScanner                = (*Inspector)(nil)
	_ BackoffResetter             = (*Inspector)(nil)
	_ FailureReasonReporter       = (*Inspector)(nil)
	_ InitialScanReporter         = (*Inspector)(nil)
	_ ExternalCLIConflictReporter = (*Inspector)(nil)
)

// FailureReasonReporter is optionally implemented by UpstreamDiscoverer to expose the latest
// sanitized discovery failure reason (never contains paths, PIDs, or tokens).
type FailureReasonReporter interface {
	LastFailureReason() string
}

// InitialScanReporter is optionally implemented by UpstreamDiscoverer to report whether
// Start() has completed its initial discovery scan.
type InitialScanReporter interface {
	HasCompletedInitialScan() bool
}

// ExternalCLIConflictReporter is optionally implemented by UpstreamDiscoverer to report
// external Antigravity CLI (`agy` / `antigravity-cli`) processes running without an accessible
// `--csrf_token` (or daemon discovery file), which would cause a split-brain dual-process conflict
// if a second managed CLI instance is started alongside them.
type ExternalCLIConflictReporter interface {
	ExternalCLIMissingCSRFPIDs() []int
	RefreshExternalCLIMissingCSRFPIDs(excludePID int) []int
}

// ManagedCandidate describes a gateway-managed local upstream process (for example an
// `agy --csrf_token=<uuid> remote-control serve` subprocess owned by CLISupervisor) whose
// PID and CSRF token are already known in-process without scanning the full OS process table.
type ManagedCandidate struct {
	PID        int
	CSRFToken  string
	AppDataDir string
	IsCLI      bool
}

type processCandidate struct {
	PID       int
	CSRFToken string
	Priority  int
	IsCLI     bool
}

type processScanResult struct {
	Candidates   []processCandidate
	AppRunning   bool
	AccessDenied bool
	Err          error
}

type instanceMeta struct {
	pid        int
	port       int
	scheme     string
	csrfToken  string
	fromDaemon bool
	sourceRank int
	priority   int
	isHub      bool
}

func (m instanceMeta) matches(info *InstanceInfo) bool {
	return info != nil &&
		m.pid == info.PID &&
		m.port == info.Port &&
		NormalizeScheme(m.scheme) == info.UpstreamScheme() &&
		m.csrfToken == info.CSRFToken
}

// TargetScope restricts an Inspector to discover only Antigravity Desktop, only Antigravity CLI, or either.
type TargetScope string

const (
	ScopeAny         TargetScope = ""
	ScopeDesktopOnly TargetScope = "desktop"
	ScopeCLIOnly     TargetScope = "cli"
)

func scopeMatches(scope TargetScope, isCLI bool) bool {
	switch scope {
	case ScopeDesktopOnly:
		return !isCLI
	case ScopeCLIOnly:
		return isCLI
	default:
		return true
	}
}

// Inspector monitors and discovers Antigravity language_server instances.
type Inspector struct {
	scanMu       sync.Mutex
	mu           sync.RWMutex
	scope        TargetScope
	current      *InstanceInfo
	currentMeta  instanceMeta
	pollInterval time.Duration
	httpClient   *http.Client
	stopCh       chan struct{}
	startOnce    sync.Once
	stopOnce     sync.Once
	listeners    []func(InstanceInfo)

	// PERF-3: exponential backoff for the expensive ps+lsof full-scan path.
	failedScanMu      sync.Mutex
	failedScanAt      time.Time     // time of last failed full-scan
	failedBackoff     time.Duration // current backoff duration
	lastForceScanAt   time.Time     // cooldown timestamp for ForceScan
	forceScanCooldown time.Duration // minimum gap between forced full-scans (default 1.5s)

	initialScanDone            bool
	lastFailureReason          string
	lastLoggedReason           string
	externalCLIMissingCSRFPIDs []int
	lastExternalCLIRefreshAt   time.Time

	managedCandidateFn func() *ManagedCandidate

	// Optional test seams; nil in production (falls back to OS implementations).
	findCandidatesFn func(context.Context) processScanResult
	findPortsFn      func(context.Context, int) ([]int, error)
	verifyPortFn     func(int, string) bool
	lookupCmdlinesFn func([]int) map[int]string
	pidAliveFn       func(int) bool
}

func (i *Inspector) daemonPIDAliveFunc() func(int) bool {
	if i.pidAliveFn != nil {
		return i.pidAliveFn
	}
	// Preserve synthetic PIDs in unit tests that mock lookupCmdlinesFn without injecting pidAliveFn.
	if i.lookupCmdlinesFn != nil {
		return nil
	}
	return pidAlive
}

// NewInspector creates a new instance inspector.
func NewInspector(pollInterval time.Duration) *Inspector {
	return NewScopedInspector(pollInterval, ScopeAny)
}

// NewScopedInspector creates an Inspector constrained to the given TargetScope
// (ScopeAny, ScopeDesktopOnly, or ScopeCLIOnly).
func NewScopedInspector(pollInterval time.Duration, scope TargetScope) *Inspector {
	if pollInterval <= 0 {
		pollInterval = 5 * time.Second
	}

	tr := &http.Transport{
		TLSClientConfig:     localtls.ClientConfig(),
		DialContext:         localtls.DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        50,
		MaxIdleConnsPerHost: 20,
		IdleConnTimeout:     30 * time.Second,
	}

	return &Inspector{
		scope:        scope,
		pollInterval: pollInterval,
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   2 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		stopCh:            make(chan struct{}),
		forceScanCooldown: 1500 * time.Millisecond,
	}
}

// TargetScope returns the discovery scope of this Inspector.
func (i *Inspector) TargetScope() TargetScope {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.scope
}

// SetTargetScope updates the discovery scope of this Inspector.
func (i *Inspector) SetTargetScope(scope TargetScope) {
	i.mu.Lock()
	i.scope = scope
	i.mu.Unlock()
}

// LastFailureReason returns the latest sanitized failure reason when disconnected ("" when healthy).
func (i *Inspector) LastFailureReason() string {
	if i == nil {
		return ""
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.current != nil && i.current.IsHealthy && i.current.Port > 0 {
		return ReasonNone
	}
	return i.lastFailureReason
}

// HasCompletedInitialScan reports whether Start() has completed its initial discovery scan.
func (i *Inspector) HasCompletedInitialScan() bool {
	if i == nil {
		return false
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.initialScanDone
}

func cloneIntSlice(in []int) []int {
	if len(in) == 0 {
		return nil
	}
	out := make([]int, len(in))
	copy(out, in)
	return out
}

func intSlicesEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for idx := range a {
		if a[idx] != b[idx] {
			return false
		}
	}
	return true
}

func collectExternalCLIMissingCSRFPIDs(cands []processCandidate, excludePIDs map[int]struct{}) []int {
	if len(cands) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(cands))
	var out []int
	for _, cand := range cands {
		if !cand.IsCLI || cand.CSRFToken != "" || cand.Priority <= 0 || cand.PID <= 0 {
			continue
		}
		if _, excluded := excludePIDs[cand.PID]; excluded {
			continue
		}
		if _, dup := seen[cand.PID]; dup {
			continue
		}
		seen[cand.PID] = struct{}{}
		out = append(out, cand.PID)
	}
	sort.Ints(out)
	return out
}

// ExternalCLIMissingCSRFPIDs returns the most recently observed external `agy` / `antigravity-cli`
// PIDs running without an accessible `--csrf_token` (sorted ascending).
func (i *Inspector) ExternalCLIMissingCSRFPIDs() []int {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return cloneIntSlice(i.externalCLIMissingCSRFPIDs)
}

func (i *Inspector) setExternalCLIMissingCSRFPIDs(pids []int) {
	normalized := cloneIntSlice(pids)
	sort.Ints(normalized)

	i.mu.Lock()
	prev := i.externalCLIMissingCSRFPIDs
	changed := !intSlicesEqual(prev, normalized)
	i.externalCLIMissingCSRFPIDs = normalized
	i.lastExternalCLIRefreshAt = time.Now()
	isHealthyCLI := i.current != nil && i.current.IsHealthy && i.current.IsCLI
	curPID := 0
	if i.current != nil {
		curPID = i.current.PID
	}
	i.mu.Unlock()

	if changed && len(prev) > 0 && len(normalized) == 0 && isHealthyCLI {
		connectedPrevConflict := false
		for _, pid := range prev {
			if pid == curPID {
				connectedPrevConflict = true
				break
			}
		}
		if !connectedPrevConflict {
			slog.Info("[Inspector] ✅ 外部无 --csrf_token 的 agy 进程已退出，当前已恢复单进程模式")
		}
	}
}

// RefreshExternalCLIMissingCSRFPIDs performs a lightweight process-table check for external
// `agy remote-control serve` processes running without `--csrf_token` (or daemon discovery files),
// excluding excludePID, any currently connected healthy PID, any gateway-managed CLI PID, and any
// PID backed by a daemon discovery file. Safe to call concurrently with Scan().
func (i *Inspector) RefreshExternalCLIMissingCSRFPIDs(excludePID int) []int {
	if i.TargetScope() == ScopeDesktopOnly {
		return nil
	}
	if strictDataDirPinningEnabled() {
		i.setExternalCLIMissingCSRFPIDs(nil)
		return nil
	}
	if upstreamCSRFTokenOverride() != "" {
		return i.ExternalCLIMissingCSRFPIDs()
	}

	var procRes processScanResult
	if i.findCandidatesFn != nil {
		procRes = i.findCandidatesFn(context.Background())
	} else {
		procRes = i.findProcessCandidates(context.Background())
	}

	exclude := make(map[int]struct{})
	if excludePID > 0 {
		exclude[excludePID] = struct{}{}
	}
	if managed := i.getManagedCandidate(); managed != nil && managed.PID > 0 {
		exclude[managed.PID] = struct{}{}
	}
	i.mu.RLock()
	if i.current != nil && i.current.IsHealthy && i.current.PID > 0 {
		exclude[i.current.PID] = struct{}{}
	}
	i.mu.RUnlock()

	for _, dc := range discoverDaemonCandidatesForScope(i.TargetScope(), i.lookupCmdlines, i.daemonPIDAliveFunc()) {
		if dc.PID > 0 && strings.TrimSpace(dc.CSRFToken) != "" {
			exclude[dc.PID] = struct{}{}
		}
	}

	pids := collectExternalCLIMissingCSRFPIDs(procRes.Candidates, exclude)
	i.setExternalCLIMissingCSRFPIDs(pids)
	return cloneIntSlice(pids)
}

// OnUpdate registers a listener callback called when instance info changes.
func (i *Inspector) OnUpdate(fn func(InstanceInfo)) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.listeners = append(i.listeners, fn)
}

// Current returns the current instance info (copy).
func (i *Inspector) Current() *InstanceInfo {
	if i == nil {
		return nil
	}
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.current == nil {
		return nil
	}
	cp := *i.current
	return &cp
}

// Start begins periodic background discovery. Safe to call multiple times (only starts once).
func (i *Inspector) Start() {
	i.startOnce.Do(func() {
		// Immediate first discovery
		i.Scan()
		i.mu.Lock()
		i.initialScanDone = true
		i.mu.Unlock()

		go func() {
			ticker := time.NewTicker(i.pollInterval)
			defer ticker.Stop()

			for {
				select {
				case <-i.stopCh:
					return
				case <-ticker.C:
					i.Scan()
				}
			}
		}()
	})
}

// Stop halts the inspector polling loop. Safe to call multiple times.
func (i *Inspector) Stop() {
	i.stopOnce.Do(func() {
		close(i.stopCh)
	})
}

var (
	csrfRegex = regexp.MustCompile(`--csrf_token[=\s]+([0-9a-fA-F-]+)`)
	lsofRegex = regexp.MustCompile(`:(\d+)\s+\(LISTEN\)`)
)

// Scan performs one inspection pass to detect and verify the language_server instance.
// Daemon discovery files (~/.gemini/antigravity/daemon/{hub,ls}_*.json) are checked first so
// that an authoritative desktop/daemon instance under $HOME always takes precedence and can
// immediately preempt any fallback process discovered during a desktop restart window.
func (i *Inspector) Scan() *InstanceInfo {
	return i.scan(false)
}

// ForceScan performs an on-demand inspection pass that bypasses the exponential failed-scan
// backoff (subject to a short cooldown to prevent subprocess storms under request bursts).
func (i *Inspector) ForceScan() *InstanceInfo {
	return i.scan(true)
}

// ResetBackoff clears the exponential failed-scan backoff, ForceScan cooldown, and cached daemon
// discovery metadata so the next Scan() or ForceScan() immediately probes fresh state.
func (i *Inspector) ResetBackoff() {
	i.failedScanMu.Lock()
	i.failedBackoff = 0
	i.failedScanAt = time.Time{}
	i.lastForceScanAt = time.Time{}
	i.failedScanMu.Unlock()
	clearDaemonDiscoveryFileCache()
}

// SetManagedCandidateProvider registers an optional provider for a gateway-managed local
// upstream process (such as `agy --csrf_token=<uuid> remote-control serve` started by
// CLISupervisor). Passing nil clears the provider.
func (i *Inspector) SetManagedCandidateProvider(fn func() *ManagedCandidate) {
	i.mu.Lock()
	i.managedCandidateFn = fn
	i.mu.Unlock()
}

func (i *Inspector) getManagedCandidate() *ManagedCandidate {
	i.mu.RLock()
	fn := i.managedCandidateFn
	i.mu.RUnlock()
	if fn == nil {
		return nil
	}
	return fn()
}

func upstreamCSRFTokenOverride() string {
	if v := strings.TrimSpace(os.Getenv("MGY_UPSTREAM_CSRF_TOKEN")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN"))
}

func sameCleanDataDir(a, b string) bool {
	ca := strings.TrimSpace(a)
	cb := strings.TrimSpace(b)
	if ca == "" || cb == "" {
		return false
	}
	ca = filepath.Clean(ca)
	cb = filepath.Clean(cb)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		if strings.EqualFold(ca, cb) {
			return true
		}
	} else if ca == cb {
		return true
	}
	ra, errA := filepath.EvalSymlinks(ca)
	rb, errB := filepath.EvalSymlinks(cb)
	if errA == nil && errB == nil && ra != "" && rb != "" {
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			return strings.EqualFold(filepath.Clean(ra), filepath.Clean(rb))
		}
		return filepath.Clean(ra) == filepath.Clean(rb)
	}
	return false
}

func defaultDesktopDataDir() string {
	if customDir := explicitAntigravityDataDir(); customDir != "" {
		if !IsAntigravityCLIDataDir(customDir) {
			return customDir
		}
		if strictDataDirPinningEnabled() {
			return ""
		}
	}
	if strictDataDirPinningEnabled() {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity")
}

func defaultCLIDataDir() string {
	if customDir := explicitAntigravityDataDir(); customDir != "" {
		if IsAntigravityCLIDataDir(customDir) {
			return customDir
		}
		if strictDataDirPinningEnabled() {
			return ""
		}
	}
	if strictDataDirPinningEnabled() {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", "antigravity-cli")
}

func managedCandidatePriority(mc *ManagedCandidate) (bool, int) {
	if mc == nil || mc.PID <= 0 || strings.TrimSpace(mc.CSRFToken) == "" {
		return false, 0
	}
	if mc.IsCLI {
		return ClassifyLanguageServerCmdline("agy --csrf_token=00000000-0000-4000-8000-000000000000 remote-control serve")
	}
	return true, 4
}

func (i *Inspector) probeManagedCandidate(mc *ManagedCandidate, prio int, daemonCands []DaemonCandidate) (*InstanceInfo, instanceMeta) {
	if mc == nil || mc.PID <= 0 || strings.TrimSpace(mc.CSRFToken) == "" {
		return nil, instanceMeta{}
	}
	findPorts := i.findListeningPorts
	if i.findPortsFn != nil {
		findPorts = i.findPortsFn
	}
	ports, err := findPorts(context.Background(), mc.PID)
	if err != nil || len(ports) == 0 {
		return nil, instanceMeta{}
	}
	token := strings.TrimSpace(mc.CSRFToken)
	appDataDir := strings.TrimSpace(mc.AppDataDir)
	if appDataDir == "" && mc.IsCLI {
		appDataDir = defaultCLIDataDir()
	}
	var (
		matchedVersion       string
		matchedFromCLIServer bool
		matchedCLIServerMode string
	)
	for _, dc := range daemonCands {
		if dc.PID == mc.PID && (dc.CSRFToken == "" || dc.CSRFToken == token) {
			if dc.LSVersion != "" {
				matchedVersion = dc.LSVersion
			}
			if dc.IsCLIServer {
				matchedFromCLIServer = true
				matchedCLIServerMode = dc.CLIServerMode
			}
			break
		}
	}
	for _, port := range ports {
		if scheme, ok := i.verifyEndpoint(port, token, ""); ok {
			return &InstanceInfo{
				PID:           mc.PID,
				Port:          port,
				Scheme:        scheme,
				CSRFToken:     token,
				DiscoveredAt:  time.Now(),
				IsHealthy:     true,
				Version:       matchedVersion,
				AppDataDir:    appDataDir,
				IsCLI:         mc.IsCLI || matchedFromCLIServer || IsAntigravityCLIDataDir(appDataDir),
				FromCLIServer: matchedFromCLIServer,
				CLIServerMode: matchedCLIServerMode,
			}, instanceMeta{
				pid:        mc.PID,
				port:       port,
				scheme:     scheme,
				csrfToken:  token,
				fromDaemon: false,
				priority:   prio,
			}
		}
	}
	return nil, instanceMeta{}
}

func (i *Inspector) verify(port int, csrfToken string) bool {
	_, ok := i.verifyEndpoint(port, csrfToken, "")
	return ok
}

// verifyEndpoint probes GetStatus on port with csrfToken. When preferredScheme is non-empty ("https"
// or "http"), only that scheme is probed; when empty (raw port scan), HTTPS is attempted first and
// plain HTTP is tried as fallback for Antigravity CLI v1.5.32+ / 2.41.1+ HTTP-only upstreams.
func (i *Inspector) verifyEndpoint(port int, csrfToken, preferredScheme string) (string, bool) {
	if i.verifyPortFn != nil {
		if i.verifyPortFn(port, csrfToken) {
			return NormalizeScheme(preferredScheme), true
		}
		return "", false
	}
	if strings.TrimSpace(preferredScheme) != "" {
		scheme := NormalizeScheme(preferredScheme)
		if i.verifyPortWithScheme(port, csrfToken, scheme) {
			return scheme, true
		}
		return "", false
	}
	if i.verifyPortWithScheme(port, csrfToken, "https") {
		return "https", true
	}
	if i.verifyPortWithScheme(port, csrfToken, "http") {
		return "http", true
	}
	return "", false
}

func (i *Inspector) lookupCmdlines(pids []int) map[int]string {
	if i.lookupCmdlinesFn != nil {
		return i.lookupCmdlinesFn(pids)
	}
	return lookupProcessCmdlinesBatch(pids)
}

func (i *Inspector) scan(force bool) *InstanceInfo {
	i.scanMu.Lock()
	defer i.scanMu.Unlock()

	i.mu.RLock()
	scope := i.scope
	var curr *InstanceInfo
	if i.current != nil {
		cp := *i.current
		curr = &cp
	}
	currMeta := i.currentMeta
	i.mu.RUnlock()

	strictPin := strictDataDirPinningEnabled()
	explicitDir := explicitAntigravityDataDir()

	managed := i.getManagedCandidate()
	if managed != nil && !scopeMatches(scope, managed.IsCLI || IsAntigravityCLIDataDir(managed.AppDataDir)) {
		managed = nil
	}
	if managed != nil && strictPin {
		if explicitDir == "" || !sameCleanDataDir(managed.AppDataDir, explicitDir) {
			managed = nil
		}
	}
	managedOK, managedPrio := managedCandidatePriority(managed)

	// Evaluate whether the currently connected instance is still healthy and not excluded.
	// Verify the fast loopback endpoint before invoking lookupCmdlines (which may run WMI/PowerShell
	// on Windows) so a stopped or restarted upstream never stalls reconnection on dead-PID lookups.
	currHealthy := false
	currValidMeta := false
	if curr != nil && curr.IsHealthy && curr.Port > 0 {
		currExcluded := !scopeMatches(scope, curr.IsCLI || IsAntigravityCLIDataDir(curr.AppDataDir))
		if !currExcluded && strictPin {
			if explicitDir == "" || !sameCleanDataDir(curr.AppDataDir, explicitDir) {
				currExcluded = true
			}
		}
		endpointOK := false
		if !currExcluded {
			_, endpointOK = i.verifyEndpoint(curr.Port, curr.CSRFToken, curr.UpstreamScheme())
		}
		if !currExcluded && endpointOK {
			currCmdline := ""
			if curr.PID > 0 {
				cmdlines := i.lookupCmdlines([]int{curr.PID})
				currCmdline = strings.TrimSpace(cmdlines[curr.PID])
			}
			if currCmdline != "" {
				ok, prio := ClassifyDaemonProcessCmdline(currCmdline)
				if !ok {
					currExcluded = true
				} else if !scopeMatches(scope, IsAntigravityCLIProcess("", currCmdline) || IsAntigravityCLIDataDir(curr.AppDataDir)) {
					currExcluded = true
				} else if currMeta.matches(curr) {
					currMeta.priority = prio
					currValidMeta = true
				} else {
					currMeta = instanceMeta{
						pid:        curr.PID,
						port:       curr.Port,
						scheme:     curr.UpstreamScheme(),
						csrfToken:  curr.CSRFToken,
						fromDaemon: false,
						priority:   prio,
					}
					currValidMeta = true
				}
			} else if managedOK && curr.PID == managed.PID && curr.CSRFToken == strings.TrimSpace(managed.CSRFToken) {
				currMeta = instanceMeta{
					pid:        curr.PID,
					port:       curr.Port,
					scheme:     curr.UpstreamScheme(),
					csrfToken:  curr.CSRFToken,
					fromDaemon: false,
					priority:   managedPrio,
				}
				currValidMeta = true
			} else if currMeta.matches(curr) {
				currValidMeta = true
			}
			if !currExcluded {
				currHealthy = true
			}
		}
	}
	if !currValidMeta && curr != nil {
		currMeta = instanceMeta{
			pid:        curr.PID,
			port:       curr.Port,
			scheme:     curr.UpstreamScheme(),
			csrfToken:  curr.CSRFToken,
			fromDaemon: false,
		}
	}

	// 1. Collect daemon discovery candidates ({hub,ls}_*.json and CLI v1.6.0+ cli-server.json) once
	// for this scan pass. ForceScan bypasses the parsed-file cache so in-place overwrites with
	// identical size/mtime are always observed immediately.
	daemonCands := discoverDaemonCandidatesWithOptions(scope, i.lookupCmdlines, i.daemonPIDAliveFunc(), force)

	// 1a. If a gateway-managed CLI candidate (e.g. `agy --csrf_token=<uuid> remote-control serve`)
	// strictly outranks both any daemon candidate and the current instance (for example under
	// MGY_PREFER_TARGET=cli when Desktop App is also running), probe its known PID directly first.
	probedManaged := false
	if managedOK {
		sameAsManaged := currHealthy && curr != nil &&
			curr.PID == managed.PID &&
			curr.CSRFToken == strings.TrimSpace(managed.CSRFToken)
		higherOrEqualDaemon := len(daemonCands) > 0 && daemonCands[0].Priority >= managedPrio
		shouldTryManagedFirst := !sameAsManaged && !higherOrEqualDaemon && (!currHealthy || managedPrio > currMeta.priority)
		if shouldTryManagedFirst {
			probedManaged = true
			if mInfo, mMeta := i.probeManagedCandidate(managed, managedPrio, daemonCands); mInfo != nil {
				i.failedScanMu.Lock()
				i.failedBackoff = 0
				i.failedScanMu.Unlock()

				i.updateWithMeta(mInfo, mMeta)
				return mInfo
			}
		}
	}

	// 1b. Authoritative fast path: check daemon discovery files ({hub,ls}_*.json, cli-server.json),
	// respecting process exclusions, priority ordering, and stickiness for a healthy current instance.
	if dInfo, dMeta := i.findFromDaemonWithCandidates(daemonCands, curr, currMeta, currHealthy); dInfo != nil {
		i.failedScanMu.Lock()
		i.failedBackoff = 0
		i.failedScanMu.Unlock()

		i.updateWithMeta(dInfo, dMeta)
		return dInfo
	}

	// Stick with the current healthy, non-excluded instance when no strictly higher-precedence
	// daemon or managed candidate superseded it.
	if currHealthy {
		// If an external conflicting CLI process was previously recorded, periodically re-check
		// so the split-brain warning clears automatically once the user stops the external process.
		i.mu.RLock()
		hasConflict := len(i.externalCLIMissingCSRFPIDs) > 0
		lastRefresh := i.lastExternalCLIRefreshAt
		i.mu.RUnlock()
		if hasConflict && time.Since(lastRefresh) >= 30*time.Second {
			i.RefreshExternalCLIMissingCSRFPIDs(curr.PID)
		}
		return curr
	}

	// 1c. If daemon files were absent or stale and we have not yet probed the active managed
	// candidate (for example because a higher-priority daemon file turned out to be stale), probe
	// the managed PID directly before entering the expensive process-table fallback scan.
	if managedOK && !probedManaged {
		if mInfo, mMeta := i.probeManagedCandidate(managed, managedPrio, daemonCands); mInfo != nil {
			i.failedScanMu.Lock()
			i.failedBackoff = 0
			i.failedScanMu.Unlock()

			i.updateWithMeta(mInfo, mMeta)
			return mInfo
		}
	}

	// When strict data-dir pinning is active (--profile / MGY_PROFILE or MGY_STRICT_DATA_DIR=1),
	// fail closed and never fall through to the unscoped OS process-table scan: doing so could
	// silently attach to another account's language_server while the target profile is stopped,
	// restarting, or missing an explicit data directory.
	if strictPin {
		i.setExternalCLIMissingCSRFPIDs(nil)
		i.markUnhealthyWithReason(ReasonAntigravityNotRunning)
		return nil
	}

	// PERF-3: exponential backoff for periodic scans; ForceScan bypasses the long 40s backoff
	// while still enforcing a short cooldown to prevent concurrent request storms.
	skipProcessScan := false
	i.failedScanMu.Lock()
	if force {
		cooldown := i.forceScanCooldown
		if cooldown <= 0 {
			cooldown = 1500 * time.Millisecond
		}
		if !i.lastForceScanAt.IsZero() && time.Since(i.lastForceScanAt) < cooldown {
			skipProcessScan = true
		} else {
			i.lastForceScanAt = time.Now()
		}
	} else if i.failedBackoff > 0 && time.Since(i.failedScanAt) < i.failedBackoff {
		skipProcessScan = true
	}
	i.failedScanMu.Unlock()
	if skipProcessScan {
		// curr was already verified unhealthy (or excluded) above and neither managed
		// nor daemon fast paths found a replacement; clear zombie healthy state and
		// emit the disconnect notification even while skipping the OS process scan.
		if curr != nil && curr.IsHealthy {
			i.markUnhealthyWithReason(ReasonAntigravityNotRunning)
		}
		return nil
	}

	var procRes processScanResult
	if i.findCandidatesFn != nil {
		procRes = i.findCandidatesFn(context.Background())
	} else {
		procRes = i.findProcessCandidates(context.Background())
	}

	findPorts := i.findListeningPorts
	if i.findPortsFn != nil {
		findPorts = i.findPortsFn
	}

	envCSRF := upstreamCSRFTokenOverride()
	cliMissingCSRF := false
	desktopMissingCSRF := false
	daemonPIDs := make(map[int]struct{}, len(daemonCands))
	for _, dc := range daemonCands {
		if dc.PID > 0 && strings.TrimSpace(dc.CSRFToken) != "" {
			daemonPIDs[dc.PID] = struct{}{}
		}
	}
	var observedMissingCSRFPIDs []int
	matchedScopedCandidates := 0

	for _, cand := range procRes.Candidates {
		if !scopeMatches(scope, cand.IsCLI) {
			continue
		}
		matchedScopedCandidates++
		ports, err := findPorts(context.Background(), cand.PID)
		if err != nil || len(ports) == 0 {
			continue
		}

		tokensToTry := []string{cand.CSRFToken}
		if cand.CSRFToken == "" && envCSRF != "" {
			tokensToTry = []string{envCSRF, ""}
		}

		for _, port := range ports {
			for _, token := range tokensToTry {
				if scheme, ok := i.verifyEndpoint(port, token, ""); ok {
					i.failedScanMu.Lock()
					i.failedBackoff = 0
					i.failedScanMu.Unlock()

					appDataDir := ""
					if cand.IsCLI {
						appDataDir = defaultCLIDataDir()
					} else if scope == ScopeDesktopOnly {
						appDataDir = defaultDesktopDataDir()
					}
					info := &InstanceInfo{
						PID:          cand.PID,
						Port:         port,
						Scheme:       scheme,
						CSRFToken:    token,
						DiscoveredAt: time.Now(),
						IsHealthy:    true,
						AppDataDir:   appDataDir,
						IsCLI:        cand.IsCLI || IsAntigravityCLIDataDir(appDataDir),
					}
					i.updateWithMeta(info, instanceMeta{
						pid:        cand.PID,
						port:       port,
						scheme:     scheme,
						csrfToken:  token,
						fromDaemon: false,
						priority:   cand.Priority,
					})
					if envCSRF == "" && scope != ScopeDesktopOnly {
						exclude := make(map[int]struct{}, len(daemonPIDs)+2)
						for pid := range daemonPIDs {
							exclude[pid] = struct{}{}
						}
						exclude[cand.PID] = struct{}{}
						if managed != nil && managed.PID > 0 {
							exclude[managed.PID] = struct{}{}
						}
						i.setExternalCLIMissingCSRFPIDs(collectExternalCLIMissingCSRFPIDs(procRes.Candidates, exclude))
					} else {
						i.setExternalCLIMissingCSRFPIDs(nil)
					}
					return info
				}
			}
		}

		// A running agy/antigravity-cli process listening on a local TCP port with no daemon
		// discovery file and no --csrf_token (nor MGY_UPSTREAM_CSRF_TOKEN) generates its CSRF
		// token only in memory, so verification cannot succeed until started with --csrf_token
		// or managed by mgy (`mgy -cli` / MGY_AUTO_START_CLI=1).
		if cand.IsCLI && cand.CSRFToken == "" && envCSRF == "" && scope != ScopeDesktopOnly {
			cliMissingCSRF = true
			if cand.Priority > 0 && cand.PID > 0 {
				if _, isDaemon := daemonPIDs[cand.PID]; !isDaemon && (managed == nil || cand.PID != managed.PID) {
					observedMissingCSRFPIDs = append(observedMissingCSRFPIDs, cand.PID)
				}
			}
		} else if !cand.IsCLI && cand.CSRFToken == "" && envCSRF == "" && cand.Priority > 0 && cand.PID > 0 {
			if _, isDaemon := daemonPIDs[cand.PID]; !isDaemon {
				desktopMissingCSRF = true
			}
		}
	}

	if scope != ScopeDesktopOnly {
		i.setExternalCLIMissingCSRFPIDs(observedMissingCSRFPIDs)
	} else {
		i.setExternalCLIMissingCSRFPIDs(nil)
	}

	reason := ReasonAntigravityNotRunning
	switch {
	case procRes.AccessDenied:
		reason = ReasonLSAccessDenied
	case cliMissingCSRF:
		reason = ReasonCLIMissingCSRF
	case matchedScopedCandidates > 0 || (scope != ScopeCLIOnly && procRes.AppRunning):
		reason = ReasonLSNotReady
	}
	if desktopMissingCSRF && reason == ReasonLSNotReady {
		i.mu.RLock()
		alreadyLogged := i.lastLoggedReason == ReasonLSNotReady
		i.mu.RUnlock()
		if !alreadyLogged {
			slog.Warn("[Inspector] ⚠️  检测到 Antigravity 2.42+ Desktop language_server 已监听本地端口，但未找到对应的 daemon/hub_*.json 且命令行不再携带 --csrf_token（Token 已迁至进程环境变量）；请确认 ~/.gemini/antigravity/daemon 目录可读或通过 MGY_ANTIGRAVITY_DATA_DIR 指定实际数据目录")
		}
	}
	i.markUnhealthyWithReason(reason)
	i.recordFailedScan()
	return nil
}

// recordFailedScan advances the exponential backoff after a full-scan failure.
// Backoff sequence: 5s → 10s → 20s → 40s (capped).
func (i *Inspector) recordFailedScan() {
	const maxBackoff = 40 * time.Second
	i.failedScanMu.Lock()
	defer i.failedScanMu.Unlock()
	i.failedScanAt = time.Now()
	if i.failedBackoff == 0 {
		i.failedBackoff = 5 * time.Second
	} else {
		i.failedBackoff *= 2
		if i.failedBackoff > maxBackoff {
			i.failedBackoff = maxBackoff
		}
	}
}

func (i *Inspector) markUnhealthy() {
	i.markUnhealthyWithReason(ReasonAntigravityNotRunning)
}

func (i *Inspector) markUnhealthyWithReason(reason string) {
	i.mu.Lock()
	var notify bool
	var listeners []func(InstanceInfo)
	var disconnected InstanceInfo

	if i.current != nil && i.current.IsHealthy {
		i.current.IsHealthy = false
		disconnected = *i.current
		notify = true
		listeners = append([]func(InstanceInfo){}, i.listeners...)
		slog.Warn("[Inspector] ⚠️  Antigravity 实例已断开")
	}

	if reason != "" {
		i.lastFailureReason = reason
		if reason != i.lastLoggedReason {
			i.lastLoggedReason = reason
			switch reason {
			case ReasonLSAccessDenied:
				slog.Warn("[Inspector] ⚠️  检测到 language_server 进程但无权读取命令行（Windows 管理员权限隔离）；请以管理员身份运行 mgy 或普通权限启动 Antigravity")
			case ReasonCLIMissingCSRF:
				conflictPIDs := cloneIntSlice(i.externalCLIMissingCSRFPIDs)
				slog.Warn("[Inspector] ⚠️  检测到外部 Antigravity CLI 正在运行，但未生成 daemon/{hub,ls}_*.json 或 daemon/cli-server.json 且启动参数缺少 --csrf_token（Token 仅在内存中，mgy 无法直接复用）；若升级至 agy 1.6.0+ 并使用 `agy server start` / `agy agentview` / `agy remote-control start` 会自动生成 cli-server.json 供零配置复用；旧版 agy 请二选一避免双进程分脑：方案 A（mgy 唯一托管）先停掉外部旧 agy 服务再运行 `mgy -cli` 或在 ~/.multigravity/.env 配置 MGY_AUTO_START_CLI=1；方案 B（外部独立托管，重启/升级 mgy 不中断任务）为外部 agy 传入随机 --csrf_token 启动并配置 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0（详见 docs/agy_cli_guide.md）", "external_pids", conflictPIDs)
			case ReasonLSNotReady:
				slog.Info("[Inspector] ⏳ 检测到 Antigravity 已启动，等待 language_server 本地服务就绪...")
			case ReasonAntigravityNotRunning:
				if StrictDataDirPinningEnabled() {
					if targetDir := explicitAntigravityDataDir(); targetDir != "" {
						slog.Info("[Inspector] ⏳ 严格隔离模式已启用，等待目标实例写入 daemon 发现文件（不回退到默认账号）", "target_data_dir", targetDir)
					} else {
						slog.Warn("[Inspector] ⚠️  已启用 --profile 严格隔离模式，但未找到对应的 Antigravity 数据目录；请启动对应 ParaGravity 分身或传入 --antigravity-data-dir")
					}
				}
			}
		}
	}
	i.mu.Unlock()

	if notify {
		for _, fn := range listeners {
			fn(disconnected)
		}
	}
}

func (i *Inspector) update(newInfo *InstanceInfo) {
	i.updateWithMeta(newInfo, instanceMeta{})
}

func (i *Inspector) updateWithMeta(newInfo *InstanceInfo, meta instanceMeta) {
	i.mu.Lock()
	var notify bool
	var listeners []func(InstanceInfo)

	if i.current == nil ||
		i.current.PID != newInfo.PID ||
		i.current.Port != newInfo.Port ||
		i.current.UpstreamScheme() != newInfo.UpstreamScheme() ||
		i.current.CSRFToken != newInfo.CSRFToken ||
		!i.current.IsHealthy {
		if i.current != nil || i.initialScanDone {
			slog.Info(fmt.Sprintf("[Inspector] ✅ 已连接 Antigravity 实例 (PID %d, %s://127.0.0.1:%d)", newInfo.PID, newInfo.UpstreamScheme(), newInfo.Port))
		}
		notify = true
		listeners = append([]func(InstanceInfo){}, i.listeners...)
	}
	i.current = newInfo
	i.currentMeta = meta
	i.lastFailureReason = ReasonNone
	i.lastLoggedReason = ReasonNone
	i.mu.Unlock()

	if notify {
		for _, fn := range listeners {
			fn(*newInfo)
		}
	}
}

// verifyPort checks if the port responds positively to HTTPS GetStatus RPC with the CSRF token.
func (i *Inspector) verifyPort(port int, csrfToken string) bool {
	return i.verifyPortWithScheme(port, csrfToken, "https")
}

// verifyPortWithScheme checks if the port responds positively to GetStatus RPC over the given scheme
// ("https" or "http") with the CSRF token.
func (i *Inspector) verifyPortWithScheme(port int, csrfToken, scheme string) bool {
	url := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetStatus", NormalizeScheme(scheme), port)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, bytes.NewBufferString("{}"))
	if err != nil {
		return false
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrfToken != "" {
		req.Header.Set("x-codeium-csrf-token", csrfToken)
	}

	resp, err := i.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	return resp.StatusCode == http.StatusOK
}

const cliServerDiscoveryFilename = "cli-server.json"

type daemonDiscoveryInfo struct {
	PID           int    `json:"pid"`
	HTTPSPort     int    `json:"httpsPort"`
	HTTPPort      int    `json:"httpPort"`
	Port          int    `json:"port"` // Antigravity CLI v1.6.0+ daemon/cli-server.json plain HTTP port
	LSPPort       int    `json:"lspPort"`
	LSVersion     string `json:"lsVersion"`
	Version       string `json:"version"` // Antigravity CLI v1.6.0+ daemon/cli-server.json version (e.g. "1.6.0")
	CSRFToken     string `json:"csrfToken"`
	SubclientType string `json:"subclientType,omitempty"`
	Mode          string `json:"mode,omitempty"` // Antigravity CLI v1.6.0+ daemon/cli-server.json mode ("local" | "remote-control")
}

func isCLIServerDiscoveryFilename(name string) bool {
	return name == cliServerDiscoveryFilename
}

// normalizeDaemonDiscoveryInfo validates port bounds and maps Antigravity CLI v1.6.0+
// cli-server.json fields ("port", "version", "mode") onto the canonical daemonDiscoveryInfo fields.
func normalizeDaemonDiscoveryInfo(d *daemonDiscoveryInfo, isCLIServer bool) bool {
	if d == nil {
		return false
	}
	if isCLIServer && d.PID <= 0 {
		return false
	}
	if d.HTTPSPort < 0 || d.HTTPSPort > 65535 ||
		d.HTTPPort < 0 || d.HTTPPort > 65535 ||
		d.Port < 0 || d.Port > 65535 {
		return false
	}
	if d.HTTPSPort == 0 && d.HTTPPort == 0 && d.Port > 0 {
		d.HTTPPort = d.Port
	}
	if d.HTTPSPort == 0 && d.HTTPPort == 0 {
		return false
	}
	d.LSVersion = strings.TrimSpace(d.LSVersion)
	d.Version = strings.TrimSpace(d.Version)
	if d.LSVersion == "" && d.Version != "" {
		d.LSVersion = d.Version
	}
	d.CSRFToken = strings.TrimSpace(d.CSRFToken)
	d.Mode = strings.TrimSpace(d.Mode)
	return true
}

var daemonDirOverride string

func isPathWithinDir(parent, child string) bool {
	if parent == "" || child == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(child))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// DaemonDiscoveryDirs returns the ordered, symlink-deduplicated list of daemon discovery directories
// to scan for {hub,ls}_*.json files. Precedence:
//  1. MGY_ANTIGRAVITY_DATA_DIR / MULTIGRAVITY_ANTIGRAVITY_DATA_DIR (explicit user override)
//  2. ANTIGRAVITY_APP_DATA_DIR/daemon (when within the current $HOME)
//  3. ~/.gemini/antigravity/daemon (Desktop / primary)
//  4. ~/.gemini/antigravity-cli/daemon (Antigravity CLI / agy fallback)
func DaemonDiscoveryDirs() []string {
	return DaemonDiscoveryDirsForScope(ScopeAny)
}

func explicitAntigravityDataDir() string {
	return config.ExplicitAntigravityDataDir()
}

// StrictDataDirPinningEnabled reports whether upstream discovery and Antigravity data-dir
// resolution must stay strictly fail-closed to the explicitly pinned profile / data directory.
func StrictDataDirPinningEnabled() bool {
	return config.StrictAntigravityDataDirEnabled()
}

func strictDataDirPinningEnabled() bool {
	return StrictDataDirPinningEnabled()
}

// DaemonDiscoveryDirsForScope returns the ordered, symlink-deduplicated list of daemon discovery
// directories filtered by scope (ScopeAny, ScopeDesktopOnly, or ScopeCLIOnly).
func DaemonDiscoveryDirsForScope(scope TargetScope) []string {
	if daemonDirOverride != "" {
		if !scopeMatches(scope, IsAntigravityCLIDataDir(daemonDirOverride)) {
			return nil
		}
		return []string{daemonDirOverride}
	}

	if strictDataDirPinningEnabled() {
		explicitDir := explicitAntigravityDataDir()
		if explicitDir == "" {
			return nil
		}
		if !scopeMatches(scope, IsAntigravityCLIDataDir(explicitDir)) {
			return nil
		}
		return []string{filepath.Join(explicitDir, "daemon")}
	}

	home, _ := os.UserHomeDir()
	var candidates []string
	if customDir := explicitAntigravityDataDir(); customDir != "" {
		if scopeMatches(scope, IsAntigravityCLIDataDir(customDir)) {
			candidates = append(candidates, filepath.Join(customDir, "daemon"))
		}
	}
	if envDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); envDir != "" && (home == "" || isPathWithinDir(home, envDir)) {
		if scopeMatches(scope, IsAntigravityCLIDataDir(envDir)) {
			candidates = append(candidates, filepath.Join(filepath.Clean(envDir), "daemon"))
		}
	}
	if home != "" {
		desktopDir := filepath.Join(home, ".gemini", "antigravity", "daemon")
		cliDir := filepath.Join(home, ".gemini", "antigravity-cli", "daemon")
		switch scope {
		case ScopeDesktopOnly:
			candidates = append(candidates, desktopDir)
		case ScopeCLIOnly:
			candidates = append(candidates, cliDir)
		default:
			if preferredTarget() == "cli" {
				candidates = append(candidates, cliDir, desktopDir)
			} else {
				candidates = append(candidates, desktopDir, cliDir)
			}
		}
	}

	if len(candidates) <= 1 {
		return candidates
	}

	seen := make(map[string]struct{}, len(candidates))
	dirs := make([]string, 0, len(candidates))
	for _, dir := range candidates {
		key := filepath.Clean(dir)
		if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != "" {
			key = filepath.Clean(resolved)
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		dirs = append(dirs, dir)
	}
	return dirs
}

// DaemonCandidate represents a parsed, exclusion-filtered, and prioritized daemon discovery file
// entry from {hub,ls}_*.json or CLI v1.6.0+ cli-server.json under DaemonDiscoveryDirs().
type DaemonCandidate struct {
	Path          string
	AppDataDir    string
	SourceRank    int
	IsHub         bool
	IsCLIServer   bool
	CLIServerMode string
	ModTime       time.Time
	PID           int
	HTTPSPort     int
	HTTPPort      int
	CSRFToken     string
	LSVersion     string
	CommandLine   string
	Priority      int
}

type daemonEndpoint struct {
	port   int
	scheme string
}

// EffectiveEndpoint returns the primary listening port and transport scheme ("https" or "http")
// for this daemon candidate, preferring HTTPS when available and falling back to plain HTTP
// (Antigravity CLI v1.5.32+ / 2.41.1+ writes httpsPort=0, httpPort=<port>).
func (c DaemonCandidate) EffectiveEndpoint() (int, string) {
	if c.HTTPSPort > 0 && c.HTTPSPort <= 65535 {
		return c.HTTPSPort, "https"
	}
	if c.HTTPPort > 0 && c.HTTPPort <= 65535 {
		return c.HTTPPort, "http"
	}
	return 0, ""
}

func (c DaemonCandidate) endpoints() []daemonEndpoint {
	eps := make([]daemonEndpoint, 0, 2)
	if c.HTTPSPort > 0 && c.HTTPSPort <= 65535 {
		eps = append(eps, daemonEndpoint{port: c.HTTPSPort, scheme: "https"})
	}
	if c.HTTPPort > 0 && c.HTTPPort <= 65535 && c.HTTPPort != c.HTTPSPort {
		eps = append(eps, daemonEndpoint{port: c.HTTPPort, scheme: "http"})
	}
	return eps
}

func (c DaemonCandidate) matchesInstance(curr *InstanceInfo) bool {
	if curr == nil || c.PID != curr.PID || c.CSRFToken != curr.CSRFToken {
		return false
	}
	currScheme := curr.UpstreamScheme()
	for _, ep := range c.endpoints() {
		if ep.port == curr.Port && ep.scheme == currScheme {
			return true
		}
	}
	return false
}

// DiscoverDaemonCandidates reads all {hub,ls}_*.json discovery files under DaemonDiscoveryDirs(),
// resolves their owning process command lines, excludes entries matching ShouldExcludeProcessCmdline
// (MGY_EXCLUDE_PROCESS_PATTERNS / MGY_EXCLUDE_HEADLESS), and sorts the remaining candidates by:
//  1. SourceRank ascending (explicit data dir > primary desktop dir > cli dir, or cli first under MGY_PREFER_TARGET=cli)
//  2. Process priority descending (Desktop GUI language_server > generic language_server > agy --hub/CLI > headless > unknown)
//  3. hub_*.json ahead of ls_*.json
//  4. File modTime descending
func DiscoverDaemonCandidates() []DaemonCandidate {
	return discoverDaemonCandidatesForScope(ScopeAny, lookupProcessCmdlinesBatch, pidAlive)
}

func discoverDaemonCandidates(lookupCmdlines func([]int) map[int]string) []DaemonCandidate {
	return discoverDaemonCandidatesForScope(ScopeAny, lookupCmdlines, nil)
}

const (
	maxDaemonDiscoveryFileBytes = 64 * 1024
	maxDaemonFileCacheEntries   = 512
	daemonFileCacheMaxAge       = 5 * time.Minute
)

type daemonFileFingerprint struct {
	size        int64
	modTimeNano int64
}

type daemonFileCacheEntry struct {
	fp         daemonFileFingerprint
	info       daemonDiscoveryInfo
	cachedAt   time.Time
	writtenSeq uint64
}

var (
	daemonFileCacheMu       sync.RWMutex
	daemonFileCache         = make(map[string]daemonFileCacheEntry)
	daemonFileCacheSeq      atomic.Uint64
	daemonFileCacheClearSeq uint64

	// Test seams for deterministic TTL and disk-read verification.
	daemonFileCacheNow = time.Now
	daemonFileReadHook func(path string)
)

func clearDaemonDiscoveryFileCache() {
	seq := daemonFileCacheSeq.Add(1)
	daemonFileCacheMu.Lock()
	if seq > daemonFileCacheClearSeq {
		daemonFileCacheClearSeq = seq
	}
	clear(daemonFileCache)
	daemonFileCacheMu.Unlock()
}

func isDaemonDiscoveryFilename(name string) bool {
	if !strings.HasSuffix(name, ".json") {
		return false
	}
	return isCLIServerDiscoveryFilename(name) ||
		(strings.HasPrefix(name, "hub_") && len(name) >= len("hub_.json")) ||
		(strings.HasPrefix(name, "ls_") && len(name) >= len("ls_.json"))
}

func readDaemonDiscoveryFile(path string, hook func(string)) (daemonDiscoveryInfo, daemonFileFingerprint, bool) {
	if hook != nil {
		hook(path)
	}
	fh, err := os.Open(path)
	if err != nil {
		return daemonDiscoveryInfo{}, daemonFileFingerprint{}, false
	}
	defer fh.Close()
	st, statErr := fh.Stat()
	if statErr != nil || !st.Mode().IsRegular() || st.Size() > maxDaemonDiscoveryFileBytes {
		return daemonDiscoveryInfo{}, daemonFileFingerprint{}, false
	}
	data, readErr := io.ReadAll(io.LimitReader(fh, maxDaemonDiscoveryFileBytes+1))
	if readErr != nil || len(data) > maxDaemonDiscoveryFileBytes {
		return daemonDiscoveryInfo{}, daemonFileFingerprint{}, false
	}
	var d daemonDiscoveryInfo
	if err := json.Unmarshal(data, &d); err != nil {
		return daemonDiscoveryInfo{}, daemonFileFingerprint{}, false
	}
	if !normalizeDaemonDiscoveryInfo(&d, isCLIServerDiscoveryFilename(filepath.Base(path))) {
		return daemonDiscoveryInfo{}, daemonFileFingerprint{}, false
	}
	return d, daemonFileFingerprint{
		size:        st.Size(),
		modTimeNano: st.ModTime().UnixNano(),
	}, true
}

func pruneDaemonFileCacheLocked(now time.Time) {
	if len(daemonFileCache) <= maxDaemonFileCacheEntries {
		return
	}
	for k, v := range daemonFileCache {
		if now.Sub(v.cachedAt) >= daemonFileCacheMaxAge {
			delete(daemonFileCache, k)
		}
	}
	if len(daemonFileCache) <= maxDaemonFileCacheEntries {
		return
	}
	type agedKey struct {
		key string
		at  time.Time
	}
	items := make([]agedKey, 0, len(daemonFileCache))
	for k, v := range daemonFileCache {
		items = append(items, agedKey{key: k, at: v.cachedAt})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].at.Before(items[j].at)
	})
	drop := len(daemonFileCache) - maxDaemonFileCacheEntries/2
	for i := 0; i < drop && i < len(items); i++ {
		delete(daemonFileCache, items[i].key)
	}
}

func discoverDaemonCandidatesForScope(scope TargetScope, lookupCmdlines func([]int) map[int]string, isPIDAlive func(int) bool) []DaemonCandidate {
	return discoverDaemonCandidatesWithOptions(scope, lookupCmdlines, isPIDAlive, false)
}

func discoverDaemonCandidatesWithOptions(scope TargetScope, lookupCmdlines func([]int) map[int]string, isPIDAlive func(int) bool, bypassCache bool) []DaemonCandidate {
	daemonDirs := DaemonDiscoveryDirsForScope(scope)
	if len(daemonDirs) == 0 {
		return nil
	}

	// Bypass the shared file cache when daemonDirOverride is active (test isolation) so rapid
	// same-path/same-mtime overwrites in tests never observe stale cached metadata.
	useCache := daemonDirOverride == ""
	var scanSeq uint64
	if useCache {
		scanSeq = daemonFileCacheSeq.Add(1)
	}

	type rawEntry struct {
		path        string
		dir         string
		sourceRank  int
		isHub       bool
		isCLIServer bool
		modTime     time.Time
		info        daemonDiscoveryInfo
	}

	type fileCandidateMeta struct {
		path        string
		cacheKey    string
		dir         string
		sourceRank  int
		isHub       bool
		isCLIServer bool
		modTime     time.Time
		fp          daemonFileFingerprint
	}

	seenFiles := make(map[string]struct{})
	scannedDirs := make(map[string]map[string]struct{}, len(daemonDirs))
	var metas []fileCandidateMeta

	for rank, daemonDir := range daemonDirs {
		cleanDir := filepath.Clean(daemonDir)
		entries, err := os.ReadDir(daemonDir)
		if err != nil {
			if os.IsNotExist(err) {
				scannedDirs[cleanDir] = nil
			}
			continue
		}
		present := make(map[string]struct{}, len(entries))
		scannedDirs[cleanDir] = present

		for _, e := range entries {
			name := e.Name()
			if !isDaemonDiscoveryFilename(name) {
				continue
			}
			// Fast-path rejection for directories, symlinks, and special files before e.Info().
			if typ := e.Type(); typ != 0 && !typ.IsRegular() {
				continue
			}
			st, err := e.Info()
			if err != nil || !st.Mode().IsRegular() || st.Size() > maxDaemonDiscoveryFileBytes {
				continue
			}

			fullPath := filepath.Join(daemonDir, name)
			cacheKey := filepath.Clean(fullPath)
			if _, dup := seenFiles[cacheKey]; dup {
				continue
			}
			seenFiles[cacheKey] = struct{}{}
			present[cacheKey] = struct{}{}

			metas = append(metas, fileCandidateMeta{
				path:        fullPath,
				cacheKey:    cacheKey,
				dir:         daemonDir,
				sourceRank:  rank,
				isHub:       strings.HasPrefix(name, "hub_"),
				isCLIServer: isCLIServerDiscoveryFilename(name),
				modTime:     st.ModTime(),
				fp: daemonFileFingerprint{
					size:        st.Size(),
					modTimeNano: st.ModTime().UnixNano(),
				},
			})
		}
	}

	type cacheUpdate struct {
		key   string
		entry daemonFileCacheEntry
	}

	daemonFileCacheMu.RLock()
	nowFn := daemonFileCacheNow
	readHook := daemonFileReadHook
	now := nowFn()
	var cachedByKey map[string]daemonDiscoveryInfo
	if useCache && !bypassCache && len(metas) > 0 {
		cachedByKey = make(map[string]daemonDiscoveryInfo, len(metas))
		for _, m := range metas {
			if ent, ok := daemonFileCache[m.cacheKey]; ok && ent.fp == m.fp && now.Sub(ent.cachedAt) < daemonFileCacheMaxAge {
				cachedByKey[m.cacheKey] = ent.info
			}
		}
	}
	needsPrune := false
	if useCache && len(scannedDirs) > 0 && len(daemonFileCache) > 0 {
		for k, ent := range daemonFileCache {
			if ent.writtenSeq >= scanSeq {
				continue
			}
			if present, scanned := scannedDirs[filepath.Dir(k)]; scanned {
				if _, exists := present[k]; !exists {
					needsPrune = true
					break
				}
			}
		}
	}
	daemonFileCacheMu.RUnlock()

	var (
		rawEntries []rawEntry
		pids       []int
		seenPIDs   = make(map[int]struct{})
		toStore    []cacheUpdate
		toDelete   []string
	)

	for _, m := range metas {
		d, hit := cachedByKey[m.cacheKey]
		if !hit {
			parsed, parsedFP, ok := readDaemonDiscoveryFile(m.path, readHook)
			if !ok {
				if useCache {
					toDelete = append(toDelete, m.cacheKey)
				}
				continue
			}
			d = parsed
			if useCache {
				toStore = append(toStore, cacheUpdate{
					key: m.cacheKey,
					entry: daemonFileCacheEntry{
						fp:         parsedFP,
						info:       d,
						cachedAt:   now,
						writtenSeq: scanSeq,
					},
				})
			}
		}

		// Always check live PID liveness (cheap OpenProcess / kill(0) without disk I/O) so exited
		// daemons drop immediately and recycled PIDs still go through cmdline verification below.
		// Legacy discovery files without a PID (d.PID == 0) are still allowed.
		if d.PID > 0 && isPIDAlive != nil && !isPIDAlive(d.PID) {
			continue
		}
		rawEntries = append(rawEntries, rawEntry{
			path:        m.path,
			dir:         m.dir,
			sourceRank:  m.sourceRank,
			isHub:       m.isHub,
			isCLIServer: m.isCLIServer,
			modTime:     m.modTime,
			info:        d,
		})
		if d.PID > 0 {
			if _, seen := seenPIDs[d.PID]; !seen {
				seenPIDs[d.PID] = struct{}{}
				pids = append(pids, d.PID)
			}
		}
	}

	if useCache && (len(toStore) > 0 || len(toDelete) > 0 || needsPrune) {
		daemonFileCacheMu.Lock()
		if scanSeq > daemonFileCacheClearSeq {
			for _, delKey := range toDelete {
				if cur, ok := daemonFileCache[delKey]; ok && cur.writtenSeq < scanSeq {
					delete(daemonFileCache, delKey)
				}
			}
			for _, upd := range toStore {
				if cur, ok := daemonFileCache[upd.key]; !ok || cur.writtenSeq < scanSeq {
					daemonFileCache[upd.key] = upd.entry
				}
			}
			if needsPrune {
				for k, cur := range daemonFileCache {
					if cur.writtenSeq >= scanSeq {
						continue
					}
					if present, scanned := scannedDirs[filepath.Dir(k)]; scanned {
						if _, exists := present[k]; !exists {
							delete(daemonFileCache, k)
						}
					}
				}
			}
			pruneDaemonFileCacheLocked(now)
		}
		daemonFileCacheMu.Unlock()
	}

	if len(rawEntries) == 0 {
		return nil
	}

	var cmdlines map[int]string
	if len(pids) > 0 && lookupCmdlines != nil {
		cmdlines = lookupCmdlines(pids)
	}

	candidates := make([]DaemonCandidate, 0, len(rawEntries))
	for _, entry := range rawEntries {
		cmdline := strings.TrimSpace(cmdlines[entry.info.PID])
		ok, prio := ClassifyDaemonProcessCmdline(cmdline)
		if !ok {
			continue
		}
		appDataDir := ""
		if daemonDirOverride == "" {
			appDataDir = filepath.Dir(entry.dir)
		}
		candIsCLI := entry.isCLIServer || IsAntigravityCLIProcess("", cmdline) || IsAntigravityCLIDataDir(appDataDir)
		if !scopeMatches(scope, candIsCLI) {
			continue
		}
		candidates = append(candidates, DaemonCandidate{
			Path:          entry.path,
			AppDataDir:    appDataDir,
			SourceRank:    entry.sourceRank,
			IsHub:         entry.isHub,
			IsCLIServer:   entry.isCLIServer,
			CLIServerMode: entry.info.Mode,
			ModTime:       entry.modTime,
			PID:           entry.info.PID,
			HTTPSPort:     entry.info.HTTPSPort,
			HTTPPort:      entry.info.HTTPPort,
			CSRFToken:     entry.info.CSRFToken,
			LSVersion:     entry.info.LSVersion,
			CommandLine:   cmdline,
			Priority:      prio,
		})
	}
	if len(candidates) == 0 {
		return nil
	}

	sort.Slice(candidates, func(a, b int) bool {
		if candidates[a].SourceRank != candidates[b].SourceRank {
			return candidates[a].SourceRank < candidates[b].SourceRank
		}
		if candidates[a].Priority != candidates[b].Priority {
			return candidates[a].Priority > candidates[b].Priority
		}
		if candidates[a].IsHub != candidates[b].IsHub {
			return candidates[a].IsHub
		}
		if !candidates[a].ModTime.Equal(candidates[b].ModTime) {
			return candidates[a].ModTime.After(candidates[b].ModTime)
		}
		return candidates[a].Path < candidates[b].Path
	})

	return candidates
}

// daemonCandidatePreemptsCurrent reports whether cand has strictly higher precedence than a
// currently healthy, non-excluded instance. File modTime alone never preempts a healthy instance.
func daemonCandidatePreemptsCurrent(cand DaemonCandidate, currMeta instanceMeta) bool {
	if !currMeta.fromDaemon {
		return cand.Priority >= currMeta.priority
	}
	if cand.SourceRank != currMeta.sourceRank {
		return cand.SourceRank < currMeta.sourceRank
	}
	if cand.Priority != currMeta.priority {
		return cand.Priority > currMeta.priority
	}
	return cand.IsHub && !currMeta.isHub
}

// findFromDaemon inspects {hub,ls}_*.json written under ~/.gemini/antigravity/daemon and
// ~/.gemini/antigravity-cli/daemon by Antigravity Desktop, daemon, or CLI (agy) modes.
// When currHealthy is true, it preserves stickiness and only returns a candidate that strictly
// outranks currMeta (or upgrades a fallback connection to its authoritative daemon metadata).
func (i *Inspector) findFromDaemon(curr *InstanceInfo, currMeta instanceMeta, currHealthy bool) (*InstanceInfo, instanceMeta) {
	return i.findFromDaemonWithCandidates(discoverDaemonCandidatesForScope(i.TargetScope(), i.lookupCmdlines, i.daemonPIDAliveFunc()), curr, currMeta, currHealthy)
}

func (i *Inspector) findFromDaemonWithCandidates(candidates []DaemonCandidate, curr *InstanceInfo, currMeta instanceMeta, currHealthy bool) (*InstanceInfo, instanceMeta) {
	if len(candidates) == 0 {
		return nil, instanceMeta{}
	}

	// If the currently healthy daemon instance is present in this snapshot, refresh its live
	// sourceRank/priority/isHub so runtime env changes (e.g. MGY_PREFER_TARGET) take effect cleanly.
	if currHealthy && curr != nil && currMeta.fromDaemon {
		for _, cand := range candidates {
			if cand.matchesInstance(curr) {
				currMeta.sourceRank = cand.SourceRank
				currMeta.priority = cand.Priority
				currMeta.isHub = cand.IsHub
				break
			}
		}
	}

	for _, cand := range candidates {
		sameAsCurrent := currHealthy && cand.matchesInstance(curr)

		if currHealthy {
			if sameAsCurrent {
				if currMeta.fromDaemon {
					// Already connected to this instance and no higher-precedence candidate verified.
					return nil, instanceMeta{}
				}
				if !daemonCandidatePreemptsCurrent(cand, currMeta) {
					return nil, instanceMeta{}
				}
				// Upgrade fallback connection metadata in place (already verified healthy).
				return &InstanceInfo{
					PID:           cand.PID,
					Port:          curr.Port,
					Scheme:        curr.UpstreamScheme(),
					CSRFToken:     cand.CSRFToken,
					DiscoveredAt:  curr.DiscoveredAt,
					IsHealthy:     true,
					Version:       cand.LSVersion,
					AppDataDir:    cand.AppDataDir,
					IsCLI:         cand.IsCLIServer || IsAntigravityCLIProcess("", cand.CommandLine) || IsAntigravityCLIDataDir(cand.AppDataDir),
					FromCLIServer: cand.IsCLIServer,
					CLIServerMode: cand.CLIServerMode,
				}, instanceMeta{
					pid:        cand.PID,
					port:       curr.Port,
					scheme:     curr.UpstreamScheme(),
					csrfToken:  cand.CSRFToken,
					fromDaemon: true,
					sourceRank: cand.SourceRank,
					priority:   cand.Priority,
					isHub:      cand.IsHub,
				}
			}

			if !daemonCandidatePreemptsCurrent(cand, currMeta) {
				if currMeta.fromDaemon {
					// Candidates are sorted in non-increasing order of (SourceRank, Priority, IsHub),
					// so no later candidate can preempt currMeta either.
					return nil, instanceMeta{}
				}
				continue
			}
		}

		for _, ep := range cand.endpoints() {
			if scheme, ok := i.verifyEndpoint(ep.port, cand.CSRFToken, ep.scheme); ok {
				return &InstanceInfo{
					PID:           cand.PID,
					Port:          ep.port,
					Scheme:        scheme,
					CSRFToken:     cand.CSRFToken,
					DiscoveredAt:  time.Now(),
					IsHealthy:     true,
					Version:       cand.LSVersion,
					AppDataDir:    cand.AppDataDir,
					IsCLI:         cand.IsCLIServer || IsAntigravityCLIProcess("", cand.CommandLine) || IsAntigravityCLIDataDir(cand.AppDataDir),
					FromCLIServer: cand.IsCLIServer,
					CLIServerMode: cand.CLIServerMode,
				}, instanceMeta{
					pid:        cand.PID,
					port:       ep.port,
					scheme:     scheme,
					csrfToken:  cand.CSRFToken,
					fromDaemon: true,
					sourceRank: cand.SourceRank,
					priority:   cand.Priority,
					isHub:      cand.IsHub,
				}
			}
		}
	}
	return nil, instanceMeta{}
}
