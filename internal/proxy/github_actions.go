package proxy

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/procutil"
)

// ---------------------------------------------------------------------------
// GitHub Actions CI Run Data Models
// ---------------------------------------------------------------------------

// CIStepItem describes a single step inside a GitHub Actions job.
type CIStepItem struct {
	Number      int    `json:"number"`
	Name        string `json:"name"`
	Status      string `json:"status"`               // "queued" | "in_progress" | "completed"
	Conclusion  string `json:"conclusion,omitempty"` // "success" | "failure" | "skipped" | "cancelled" | ""
	StartedAt   string `json:"startedAt,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`
}

// CIJobItem describes one job within a GitHub Actions workflow run.
type CIJobItem struct {
	ID             int64        `json:"id"`
	Name           string       `json:"name"`
	Status         string       `json:"status"` // "queued" | "in_progress" | "completed"
	Conclusion     string       `json:"conclusion,omitempty"`
	URL            string       `json:"url,omitempty"`
	StartedAt      string       `json:"startedAt,omitempty"`
	CompletedAt    string       `json:"completedAt,omitempty"`
	CompletedSteps int          `json:"completedSteps"`
	TotalSteps     int          `json:"totalSteps"`
	CurrentStep    string       `json:"currentStep,omitempty"`
	Steps          []CIStepItem `json:"steps,omitempty"`
}

// CIRunItem is the normalized workflow run payload pushed to Web / iOS / Android clients.
type CIRunItem struct {
	Host            string      `json:"host,omitempty"`
	Owner           string      `json:"owner"`
	Repo            string      `json:"repo"`
	RunID           int64       `json:"runId"`
	RunAttempt      int         `json:"runAttempt,omitempty"`
	WorkflowName    string      `json:"workflowName"`
	DisplayTitle    string      `json:"displayTitle,omitempty"`
	Event           string      `json:"event,omitempty"`
	HeadBranch      string      `json:"headBranch"`
	HeadSHA         string      `json:"headSha,omitempty"`
	URL             string      `json:"url"`
	Status          string      `json:"status"` // "queued" | "in_progress" | "completed"
	Conclusion      string      `json:"conclusion,omitempty"`
	StartedAt       string      `json:"startedAt,omitempty"`
	UpdatedAt       string      `json:"updatedAt,omitempty"`
	PrimaryJobIndex int         `json:"primaryJobIndex"`
	CompletedJobs   int         `json:"completedJobs"`
	TotalJobs       int         `json:"totalJobs"`
	Jobs            []CIJobItem `json:"jobs,omitempty"`
	Watching        bool        `json:"watching"`
	AutoWatchRepo   bool        `json:"autoWatchRepo,omitempty"`
	Source          string      `json:"source,omitempty"` // "url" | "command" | "git_push" | "workspace_active"
	AnchorMessageID string      `json:"anchorMessageId,omitempty"`
	AnchorStepIndex *int        `json:"anchorStepIndex,omitempty"`
}

// CIRunRef uniquely identifies a GitHub Actions workflow run.
type CIRunRef struct {
	Host            string `json:"host,omitempty"`
	Owner           string `json:"owner"`
	Repo            string `json:"repo"`
	RunID           int64  `json:"runId"`
	AnchorMessageID string `json:"-"`
	AnchorStepIndex *int   `json:"-"`
}

// CIRunAlertSink is an optional extension of NotificationSink implemented by *notifier.Notifier
// to dispatch completion/failure alerts for watched GitHub Actions CI runs.
type CIRunAlertSink interface {
	OnCIRunCompleted(cascadeID string, run CIRunItem)
}

func (r CIRunRef) normalizedHost() string {
	h := strings.ToLower(strings.TrimSpace(r.Host))
	if h == "" {
		return "github.com"
	}
	return h
}

func (r CIRunRef) key() string {
	return fmt.Sprintf("%s/%s/%s#%d", r.normalizedHost(), strings.ToLower(strings.TrimSpace(r.Owner)), strings.ToLower(strings.TrimSpace(r.Repo)), r.RunID)
}

func ciRepoKey(host, owner, repo string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		h = "github.com"
	}
	return fmt.Sprintf("%s/%s/%s", h, strings.ToLower(strings.TrimSpace(owner)), strings.ToLower(strings.TrimSpace(repo)))
}

func isSafeCIHost(host string) bool {
	if !isAllowedGitHubPRHost(host) {
		return false
	}
	raw := strings.ToLower(strings.TrimSpace(host))
	if raw == "" || raw == "github.com" {
		return true
	}
	if strings.ContainsAny(raw, "/\\?#@ \t\r\n\x00") {
		return false
	}
	u, err := url.Parse("https://" + raw)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if pStr := u.Port(); pStr != "" {
		pn, pErr := strconv.Atoi(pStr)
		if pErr != nil || pn <= 0 || pn > 65535 {
			return false
		}
	}
	hostname := normalizeAIAssistHost(u.Hostname())
	if hostname == "" || isBlockedMetadataHost(hostname) || isReservedInvalidHost(hostname) ||
		isLoopbackAIAssistHost(hostname) || isNonCanonicalNumericIPv4Host(hostname) {
		return false
	}
	if ip, ok := parseAIAssistIP(hostname); ok {
		if ip.IsLoopback() || isBlockedAIAssistIP(ip) {
			return false
		}
	}
	return true
}

func sanitizeExternalHTTPURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 8192 || strings.ContainsAny(trimmed, "\r\n\x00") {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	if u.Hostname() == "" {
		return ""
	}
	return trimmed
}

func isValidCIRunRef(ref CIRunRef) bool {
	if ref.RunID <= 0 || !isSafeCIHost(ref.Host) {
		return false
	}
	if ref.Owner == "." || ref.Owner == ".." || ref.Repo == "." || ref.Repo == ".." {
		return false
	}
	return gitHubSlugSegmentRe.MatchString(ref.Owner) && gitHubSlugSegmentRe.MatchString(ref.Repo)
}

func isValidCIRepoTarget(host, owner, repo string) bool {
	if !isSafeCIHost(host) {
		return false
	}
	if owner == "." || owner == ".." || repo == "." || repo == ".." {
		return false
	}
	return gitHubSlugSegmentRe.MatchString(owner) && gitHubSlugSegmentRe.MatchString(repo)
}

func isActiveCIStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "queued", "in_progress", "waiting", "requested", "pending":
		return true
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// URL & Command Auto-Detection Patterns
// ---------------------------------------------------------------------------

var (
	reGitHubActionsRunURL = regexp.MustCompile(`https?://([A-Za-z0-9.-]+)/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)/actions/runs/(\d+)(?:/[^\s)\]` + "`" + `"'<>]*)?`)
	rePlainActionsRunID   = regexp.MustCompile(`(?i)\b(?:github\s+actions\s+run|actions\s+run|workflow\s+run)\s*(?:id\s*)?(?::|：|#)?\s*` + "`?" + `(\d{7,15})\b`)
	reGHRunCommandID      = regexp.MustCompile(`\bgh\s+run\s+(?:watch|view|rerun|cancel)\b[^\n;|&]*?\b(\d{6,15})\b`)
	reGitPushCmd          = regexp.MustCompile(`(?i)\bgit\b(?:\s+-C\s+\S+)?\s+push\b`)
	reGitPushExplicitRef  = regexp.MustCompile(`(?i)\bgit\b(?:\s+-C\s+\S+)?\s+push\b[^\n;|&]*?\s+origin\s+(?:refs/tags/|refs/heads/)?([A-Za-z0-9._/\-]+)`)
	reGitTagCmd           = regexp.MustCompile(`(?i)\bgit\b(?:\s+-C\s+\S+)?\s+tag\b(?:\s+-[a-zA-Z]+)*\s+(v?\d+\.\d+[^\s;|&]*)`)
	reGHTriggerCmd        = regexp.MustCompile(`(?i)\bgh\s+(?:run|workflow\s+run|release\s+create)\b`)
	reReleaseTagFlag      = regexp.MustCompile(`\b(v\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)\b`)
)

// ParseGitHubActionsRunURL extracts host, owner, repo, and run ID from a GitHub Actions run URL.
func ParseGitHubActionsRunURL(raw string) (CIRunRef, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return CIRunRef{}, false
	}
	host := strings.ToLower(u.Hostname())
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) < 5 || segs[2] != "actions" || segs[3] != "runs" {
		return CIRunRef{}, false
	}
	runID, err := strconv.ParseInt(segs[4], 10, 64)
	if err != nil || runID <= 0 || segs[0] == "" || segs[1] == "" {
		return CIRunRef{}, false
	}
	ref := CIRunRef{
		Host:  host,
		Owner: segs[0],
		Repo:  segs[1],
		RunID: runID,
	}
	if !isValidCIRunRef(ref) {
		return CIRunRef{}, false
	}
	return ref, true
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func extractActionsRunURLsFromText(text string, anchorMsgID string, anchorStep *int, out *[]CIRunRef, seenIdx map[string]int, seenRunIDs map[int64]bool) {
	if text == "" || !strings.Contains(text, "/actions/runs/") {
		return
	}
	matches := reGitHubActionsRunURL.FindAllStringSubmatch(text, 8)
	for _, m := range matches {
		if len(m) < 5 {
			continue
		}
		runID, err := strconv.ParseInt(m[4], 10, 64)
		if err != nil || runID <= 0 {
			continue
		}
		ref := CIRunRef{
			Host:            strings.ToLower(m[1]),
			Owner:           m[2],
			Repo:            m[3],
			RunID:           runID,
			AnchorMessageID: anchorMsgID,
			AnchorStepIndex: cloneIntPtr(anchorStep),
		}
		if !isValidCIRunRef(ref) {
			continue
		}
		if seenRunIDs != nil {
			seenRunIDs[runID] = true
		}
		k := ref.key()
		if idx, exists := seenIdx[k]; exists {
			// Scanning backwards (newest -> oldest): refine anchor to the earliest mention in the
			// scanned window so re-quoting a run URL in a later turn never pulls the card downward.
			if idx >= 0 && idx < len(*out) {
				if anchorMsgID != "" {
					(*out)[idx].AnchorMessageID = anchorMsgID
					(*out)[idx].AnchorStepIndex = cloneIntPtr(anchorStep)
				} else if (*out)[idx].AnchorMessageID == "" && anchorStep != nil {
					(*out)[idx].AnchorStepIndex = cloneIntPtr(anchorStep)
				}
			}
			continue
		}
		seenIdx[k] = len(*out)
		*out = append(*out, ref)
	}
}

func addRunIDForCascadeSignal(
	runID int64,
	anchorMsgID string,
	anchorStep *int,
	sig *detectedCascadeCISignals,
	seenRefIdx map[string]int,
	seenRunIDs map[int64]bool,
) {
	if runID <= 0 || sig == nil {
		return
	}
	if seenRunIDs != nil && seenRunIDs[runID] {
		// Refine existing anchor when scanning backwards (newest -> oldest) finds an earlier mention.
		if anchorMsgID != "" || anchorStep != nil {
			for i := range sig.ExplicitRefs {
				if sig.ExplicitRefs[i].RunID == runID {
					if anchorMsgID != "" {
						sig.ExplicitRefs[i].AnchorMessageID = anchorMsgID
						sig.ExplicitRefs[i].AnchorStepIndex = cloneIntPtr(anchorStep)
					} else if sig.ExplicitRefs[i].AnchorMessageID == "" && anchorStep != nil {
						sig.ExplicitRefs[i].AnchorStepIndex = cloneIntPtr(anchorStep)
					}
					return
				}
			}
			for i := range sig.PendingRunIDs {
				if sig.PendingRunIDs[i].RunID == runID {
					if anchorMsgID != "" {
						sig.PendingRunIDs[i].AnchorMessageID = anchorMsgID
						sig.PendingRunIDs[i].AnchorStepIndex = cloneIntPtr(anchorStep)
					} else if sig.PendingRunIDs[i].AnchorMessageID == "" && anchorStep != nil {
						sig.PendingRunIDs[i].AnchorStepIndex = cloneIntPtr(anchorStep)
					}
					return
				}
			}
		}
		return
	}
	if seenRunIDs != nil {
		seenRunIDs[runID] = true
	}
	if sig.Owner != "" && sig.Repo != "" {
		ref := CIRunRef{
			Host:            firstNonEmpty(sig.Host, "github.com"),
			Owner:           sig.Owner,
			Repo:            sig.Repo,
			RunID:           runID,
			AnchorMessageID: anchorMsgID,
			AnchorStepIndex: cloneIntPtr(anchorStep),
		}
		if isValidCIRunRef(ref) {
			k := ref.key()
			if idx, exists := seenRefIdx[k]; exists {
				if anchorMsgID != "" {
					sig.ExplicitRefs[idx].AnchorMessageID = anchorMsgID
					sig.ExplicitRefs[idx].AnchorStepIndex = cloneIntPtr(anchorStep)
				} else if sig.ExplicitRefs[idx].AnchorMessageID == "" && anchorStep != nil {
					sig.ExplicitRefs[idx].AnchorStepIndex = cloneIntPtr(anchorStep)
				}
			} else {
				seenRefIdx[k] = len(sig.ExplicitRefs)
				sig.ExplicitRefs = append(sig.ExplicitRefs, ref)
			}
		}
		return
	}
	sig.PendingRunIDs = append(sig.PendingRunIDs, pendingCIRunID{
		RunID:           runID,
		AnchorMessageID: anchorMsgID,
		AnchorStepIndex: cloneIntPtr(anchorStep),
	})
}

func extractPlainActionsRunIDsFromText(
	text string,
	anchorMsgID string,
	anchorStep *int,
	sig *detectedCascadeCISignals,
	seenRefIdx map[string]int,
	seenRunIDs map[int64]bool,
) {
	if text == "" || !strings.Contains(strings.ToLower(text), "run") {
		return
	}
	matches := rePlainActionsRunID.FindAllStringSubmatch(text, 8)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		runID, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || runID <= 0 {
			continue
		}
		addRunIDForCascadeSignal(runID, anchorMsgID, anchorStep, sig, seenRefIdx, seenRunIDs)
	}
}

func materializePendingCIRunIDs(sig *detectedCascadeCISignals) {
	if sig == nil || sig.Owner == "" || sig.Repo == "" || len(sig.PendingRunIDs) == 0 {
		return
	}
	seenRefs := make(map[string]bool, len(sig.ExplicitRefs)+len(sig.PendingRunIDs))
	for _, ref := range sig.ExplicitRefs {
		seenRefs[ref.key()] = true
	}
	for _, pending := range sig.PendingRunIDs {
		if len(sig.ExplicitRefs) >= ciMaxRunsPerCascade {
			break
		}
		ref := CIRunRef{
			Host:            firstNonEmpty(sig.Host, "github.com"),
			Owner:           sig.Owner,
			Repo:            sig.Repo,
			RunID:           pending.RunID,
			AnchorMessageID: pending.AnchorMessageID,
			AnchorStepIndex: pending.AnchorStepIndex,
		}
		if isValidCIRunRef(ref) && !seenRefs[ref.key()] {
			seenRefs[ref.key()] = true
			sig.ExplicitRefs = append(sig.ExplicitRefs, ref)
		}
	}
	sig.PendingRunIDs = nil
}

func ciSignalsFingerprint(sig detectedCascadeCISignals) string {
	h := newFNV64()
	h.str(sig.Host)
	h.str(sig.Owner)
	h.str(sig.Repo)
	h.str(sig.Branch)
	h.str(sig.HeadSHA)
	h.flag(sig.HasPushOrCI)
	if !sig.PushAt.IsZero() {
		h.i64(sig.PushAt.Unix())
	} else {
		h.i64(0)
	}
	h.num(len(sig.ExplicitRefs))
	for _, ref := range sig.ExplicitRefs {
		h.str(ref.key())
	}
	h.num(len(sig.PendingRunIDs))
	for _, p := range sig.PendingRunIDs {
		h.i64(p.RunID)
	}
	h.num(len(sig.PushRefs))
	for _, pr := range sig.PushRefs {
		h.str(pr)
	}
	return fmt.Sprintf("%x", uint64(h))
}

type pendingCIRunID struct {
	RunID           int64
	AnchorMessageID string
	AnchorStepIndex *int
}

type ciPushCommandEvent struct {
	AnchorMessageID string
	AnchorStepIndex *int
	Timestamp       time.Time
	Refs            []string
}

type detectedCascadeCISignals struct {
	ExplicitRefs  []CIRunRef
	PendingRunIDs []pendingCIRunID
	HasPushOrCI   bool
	PushSource    string // "command" | "git_push" | ""
	PushRefs      []string
	PushAt        time.Time
	PushEvents    []ciPushCommandEvent
	RepoRoot      string
	Host          string
	Owner         string
	Repo          string
	Branch        string
	HeadSHA       string
}

type ciPushSignalEntry struct {
	RepoRoot string
	Host     string
	Owner    string
	Repo     string
	Branch   string
	HeadSHA  string
	PushedAt time.Time
}

type ciCachedHTTPResp struct {
	ETag      string
	Body      []byte
	FetchedAt time.Time
}

type ciCachedRunEntry struct {
	Run       CIRunItem
	FetchedAt time.Time
}

type ciCascadeRunsCacheEntry struct {
	Runs      []CIRunItem
	SignalFP  string
	FetchedAt time.Time
}

type ciPendingWarm struct {
	sig   detectedCascadeCISignals
	sigFP string
}

type ciInflightEntry struct {
	startedAt time.Time
	sigFP     string
	pending   *ciPendingWarm
}

type ciWatchEntry struct {
	Ref             CIRunRef
	CascadeID       string
	CreatedAt       time.Time
	UserWatched     bool
	LastStatus      string
	LastFingerprint string
	TerminalAt      time.Time
	NotifiedAttempt int
}

type ciRepoMetaFastEntry struct {
	Host      string
	Owner     string
	Repo      string
	Branch    string
	HeadSHA   string
	FetchedAt time.Time
}

type ciErrorBackoffEntry struct {
	until time.Time
	sigFP string
}

type githubActionsState struct {
	mu sync.Mutex

	// Short-lived in-memory caches (strictly bounded)
	etagCache       map[string]ciCachedHTTPResp
	runCache        map[string]ciCachedRunEntry
	cascadeCache    map[string]ciCascadeRunsCacheEntry
	pushSignals     map[string]ciPushSignalEntry
	watches         map[string]*ciWatchEntry // key: ref.key() + "|" + cascadeID
	autoWatchRepos  map[string]bool          // key: ciRepoKey
	notifiedKeys    map[string]time.Time     // dedup key -> sentAt
	inflightCascade map[string]*ciInflightEntry
	errorBackoff    map[string]ciErrorBackoffEntry
	retryProbes     map[string]time.Time // key: cascadeID + "|" + sigFP -> startedAt
	repoMetaCache   map[string]ciRepoMetaFastEntry
	tokenCache      map[string]struct {
		token     string
		fetchedAt time.Time
	}

	rateLimitUntil time.Time
	watcherRunning bool

	// Test hooks (nil in production)
	httpClientOverride  *http.Client
	apiBaseOverride     string
	tokenOverride       string
	nowFn               func() time.Time
	retryDelaysOverride []time.Duration
}

const (
	ciRunningCacheTTL         = 8 * time.Second
	ciCompletedCacheTTL       = 60 * time.Second
	ciWorkspaceProbeCacheTTL  = 18 * time.Second
	ciTokenCacheTTL           = 10 * time.Minute
	ciTokenNegativeCacheTTL   = 15 * time.Second
	ciAsyncWarmTimeout        = 12 * time.Second
	ciPostPushRetryWindow     = 2 * time.Minute
	ciRetryDedupTTL           = 5 * time.Minute
	ciMaxCacheEntries         = 256
	ciMaxWatches              = 32
	ciWatchMaxLifetime        = 4 * time.Hour
	ciPollInterval            = 10 * time.Second
	ciPushFreshWindow         = 6 * time.Hour
	ciWorkspaceCompletedGrace   = 10 * time.Minute
	ciMaxRunsPerCascade         = 3
	ciMaxExplicitRefsPerRequest = 8
)

var (
	ciDefaultPostSignalRetryDelays = []time.Duration{3 * time.Second, 5 * time.Second, 8 * time.Second, 12 * time.Second}
	ciDefaultErrorRetryDelays      = []time.Duration{4 * time.Second, 8 * time.Second}
)

func (p *Proxy) ciNow() time.Time {
	if p != nil && p.ciActions.nowFn != nil {
		return p.ciActions.nowFn()
	}
	return time.Now()
}

func (p *Proxy) ciHTTPClient() *http.Client {
	if p != nil && p.ciActions.httpClientOverride != nil {
		return p.ciActions.httpClientOverride
	}
	return ciDefaultHTTPClient
}

var ciDefaultHTTPClient = newGuardedCIHTTPClient()

type guardedCIRoundTripper struct {
	directTransport *http.Transport
	dialer          *net.Dialer
	proxyFunc       func(*http.Request) (*url.URL, error)
	lookupIP        func(ctx context.Context, host string) ([]net.IPAddr, error)
	dialContext     func(ctx context.Context, network, addr string) (net.Conn, error)
}

func (rt *guardedCIRoundTripper) resolveIPs(ctx context.Context, host string) ([]net.IPAddr, error) {
	if rt != nil && rt.lookupIP != nil {
		return rt.lookupIP(ctx, host)
	}
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

func (rt *guardedCIRoundTripper) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	if rt != nil && rt.dialContext != nil {
		return rt.dialContext(ctx, network, addr)
	}
	return rt.dialer.DialContext(ctx, network, addr)
}

func checkCIResolvedIPs(ips []net.IPAddr, allowFakeIP bool) error {
	for _, ipa := range ips {
		ip := ipa.IP
		if ip == nil {
			return fmt.Errorf("invalid resolved IP address")
		}
		if ip.IsLoopback() {
			return fmt.Errorf("access to loopback IP %s is forbidden", ip.String())
		}
		if isBlockedAIAssistIP(ip) {
			if allowFakeIP && isFakeIPv4(ip) {
				continue
			}
			return fmt.Errorf("access to blocked IP %s is forbidden", ip.String())
		}
	}
	return nil
}

func ciEffectivePort(u *url.URL) int {
	if u == nil {
		return 0
	}
	if pStr := u.Port(); pStr != "" {
		if pn, err := strconv.Atoi(pStr); err == nil && pn > 0 && pn <= 65535 {
			return pn
		}
		return -1
	}
	return defaultPortForScheme(u.Scheme)
}

func (rt *guardedCIRoundTripper) newProxyTransport(proxyURL *url.URL, origHostname string) *http.Transport {
	tr := &http.Transport{
		Proxy:               http.ProxyURL(proxyURL),
		TLSHandshakeTimeout: 8 * time.Second,
		DisableKeepAlives:   true,
		TLSClientConfig: &tls.Config{
			ServerName: origHostname,
			MinVersion: tls.VersionTLS12,
		},
	}
	if rt != nil && rt.directTransport != nil && rt.directTransport.TLSClientConfig != nil && rt.directTransport.TLSClientConfig.RootCAs != nil {
		tr.TLSClientConfig.RootCAs = rt.directTransport.TLSClientConfig.RootCAs
	}
	return tr
}

func (rt *guardedCIRoundTripper) roundTripViaProxy(req *http.Request, proxyURL *url.URL, origHostname, host string, port int) (*http.Response, error) {
	origHostHeader := req.Host
	if origHostHeader == "" {
		origHostHeader = req.URL.Host
	}
	var ips []net.IPAddr
	isLiteral := false
	if ip, ok := parseAIAssistIP(host); ok {
		isLiteral = true
		ips = []net.IPAddr{{IP: ip}}
	} else {
		lookupCtx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
		resolved, lookupErr := rt.resolveIPs(lookupCtx, host)
		cancel()
		if lookupErr != nil || len(resolved) == 0 {
			if lookupErr != nil {
				return nil, fmt.Errorf("failed to resolve host %q before proxy handoff: %w", host, lookupErr)
			}
			return nil, fmt.Errorf("no IP addresses resolved for %q before proxy handoff", host)
		}
		ips = resolved
	}
	allowFakeIP := !isLiteral && allowResolvedAIAssistFakeIP(req.URL.Scheme)
	if err := checkCIResolvedIPs(ips, allowFakeIP); err != nil {
		return nil, err
	}
	if allowFakeIP && isResolvedProxyFakeIPSet(ips) {
		fwdReq := req.Clone(req.Context())
		fwdReq.Host = origHostHeader
		return rt.newProxyTransport(proxyURL, origHostname).RoundTrip(fwdReq)
	}
	for _, ipa := range ips {
		if ipa.IP.IsPrivate() {
			return rt.directTransport.RoundTrip(req)
		}
	}
	portStr := strconv.Itoa(port)
	var pinnable []net.IPAddr
	for _, ipa := range ips {
		if isFakeIPv4(ipa.IP) {
			continue
		}
		pinnable = append(pinnable, ipa)
	}
	ordered := orderIPsV4First(pinnable)
	var lastErr error
	for _, ipa := range ordered {
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		pinnedReq := req.Clone(req.Context())
		pinnedReq.Host = origHostHeader
		pinnedReq.URL.Host = net.JoinHostPort(ipa.IP.String(), portStr)
		resp, err := rt.newProxyTransport(proxyURL, origHostname).RoundTrip(pinnedReq)
		if err == nil {
			return resp, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no routable IP addresses resolved for %q", host)
	}
	return nil, lastErr
}

func (rt *guardedCIRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("invalid request URL")
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return nil, fmt.Errorf("github api requests must use https")
	}
	if req.URL.User != nil {
		return nil, fmt.Errorf("credentials must not be embedded in github api URL")
	}
	origHostname := req.URL.Hostname()
	host := normalizeAIAssistHost(origHostname)
	if host == "" || isBlockedMetadataHost(host) || isReservedInvalidHost(host) ||
		isLoopbackAIAssistHost(host) || isNonCanonicalNumericIPv4Host(host) {
		return nil, fmt.Errorf("access to github api host %q is forbidden", host)
	}
	port := ciEffectivePort(req.URL)
	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid target port")
	}
	if ip, ok := parseAIAssistIP(host); ok {
		if ip.IsLoopback() || isBlockedAIAssistIP(ip) {
			return nil, fmt.Errorf("access to blocked IP %q is forbidden", host)
		}
		if ip.IsPrivate() {
			return rt.directTransport.RoundTrip(req)
		}
	}
	pfn := rt.proxyFunc
	if pfn == nil {
		pfn = envProxyForAIAssist
	}
	proxyURL, err := pfn(req)
	if err != nil {
		return nil, err
	}
	if proxyURL != nil {
		return rt.roundTripViaProxy(req, proxyURL, origHostname, host, port)
	}
	return rt.directTransport.RoundTrip(req)
}

func newGuardedCIHTTPClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	rt := &guardedCIRoundTripper{
		dialer: dialer,
	}
	rt.directTransport = &http.Transport{
		Proxy:               nil,
		TLSHandshakeTimeout: 6 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			port, err := strconv.Atoi(portStr)
			if err != nil || port <= 0 || port > 65535 {
				return nil, fmt.Errorf("invalid target port %q", portStr)
			}
			normHost := normalizeAIAssistHost(host)
			if normHost == "" || isBlockedMetadataHost(normHost) || isReservedInvalidHost(normHost) ||
				isLoopbackAIAssistHost(normHost) || isNonCanonicalNumericIPv4Host(normHost) {
				return nil, fmt.Errorf("access to github api host %q is forbidden", normHost)
			}
			var ips []net.IPAddr
			isLiteral := false
			if ip, ok := parseAIAssistIP(normHost); ok {
				isLiteral = true
				ips = []net.IPAddr{{IP: ip}}
			} else {
				resolved, lookupErr := rt.resolveIPs(ctx, normHost)
				if lookupErr != nil {
					return nil, lookupErr
				}
				if len(resolved) == 0 {
					return nil, fmt.Errorf("no IP addresses resolved for %q", normHost)
				}
				ips = resolved
			}
			allowFakeIP := !isLiteral && allowResolvedAIAssistFakeIP("https")
			if err := checkCIResolvedIPs(ips, allowFakeIP); err != nil {
				return nil, err
			}
			ordered := orderIPsV4First(ips)
			var lastErr error
			for _, ipa := range ordered {
				if ctx.Err() != nil {
					if lastErr != nil {
						return nil, lastErr
					}
					return nil, ctx.Err()
				}
				conn, dialErr := rt.dial(ctx, network, net.JoinHostPort(ipa.IP.String(), portStr))
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     60 * time.Second,
	}
	return &http.Client{
		Timeout:   8 * time.Second,
		Transport: rt,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			if !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("refusing non-HTTPS redirect")
			}
			if req.URL.User != nil {
				return fmt.Errorf("refusing redirect with embedded credentials")
			}
			if len(via) > 0 {
				orig := via[0].URL
				if !strings.EqualFold(req.URL.Hostname(), orig.Hostname()) || ciEffectivePort(req.URL) != ciEffectivePort(orig) {
					return fmt.Errorf("refusing cross-origin redirect")
				}
			}
			return nil
		},
	}
}

func isGitHubActionsDisabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("MGY_DISABLE_GITHUB_ACTIONS")))
	return v == "1" || v == "true" || v == "yes"
}

// ---------------------------------------------------------------------------
// Fast Local Git Metadata Extraction (Zero Process Spawns on Hot Path)
// ---------------------------------------------------------------------------

const (
	ciMaxGitMetaFileBytes   = 4 * 1024
	ciMaxGitConfigFileBytes = 256 * 1024
	ciMaxPackedRefsBytes    = 4 * 1024 * 1024
	ciMaxAutoWatchRepos     = 128
)

var ciValidHexSHARe = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)

func isValidGitRefPath(refPath string) bool {
	if !strings.HasPrefix(refPath, "refs/") || len(refPath) > 512 {
		return false
	}
	if strings.ContainsRune(refPath, 0) || strings.ContainsRune(refPath, '\\') {
		return false
	}
	for _, seg := range strings.Split(refPath, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func isSafeGitMetaDir(dir string) bool {
	if dir == "" || strings.ContainsRune(dir, 0) {
		return false
	}
	fi, err := os.Lstat(dir)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return false
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved == "" {
		return false
	}
	return !isBlockedSensitiveResolvedPath(resolved)
}

func firstTrimmedLine(raw []byte) string {
	s := string(raw)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

// readGitDirFast resolves .git directory (handling worktrees where .git is a file)
// without following symlinks or reading unbounded files.
func readGitDirFast(repoRoot string) string {
	dotGit := filepath.Join(repoRoot, ".git")
	fi, err := os.Lstat(dotGit)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 {
		return ""
	}
	if fi.IsDir() {
		if !isSafeGitMetaDir(dotGit) {
			return ""
		}
		return dotGit
	}
	if !fi.Mode().IsRegular() {
		return ""
	}
	raw, err := readRegularFileLimitedNoFollowWithValidator(dotGit, ciMaxGitMetaFileBytes, nil)
	if err != nil {
		return ""
	}
	line := firstTrimmedLine(raw)
	if !strings.HasPrefix(line, "gitdir:") {
		return ""
	}
	target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
	if target == "" || strings.ContainsRune(target, 0) {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(repoRoot, target)
	}
	cleanTarget := filepath.Clean(target)
	if !isSafeGitMetaDir(cleanTarget) {
		return ""
	}
	return cleanTarget
}

func readGitCommonDirFast(gitDir string) string {
	if gitDir == "" {
		return ""
	}
	resolvedGitDir, err := filepath.EvalSymlinks(gitDir)
	if err != nil || resolvedGitDir == "" {
		resolvedGitDir = filepath.Clean(gitDir)
	}
	commonFile := filepath.Join(gitDir, "commondir")
	if raw, err := readRegularFileLimitedNoFollowWithValidator(commonFile, ciMaxGitMetaFileBytes, func(finalPath string) bool {
		return isPathUnderDirForOS(runtime.GOOS, finalPath, resolvedGitDir)
	}); err == nil {
		rel := firstTrimmedLine(raw)
		if rel != "" && !strings.ContainsRune(rel, 0) {
			target := rel
			if !filepath.IsAbs(target) {
				target = filepath.Join(gitDir, target)
			}
			cleanTarget := filepath.Clean(target)
			if isSafeGitMetaDir(cleanTarget) {
				return cleanTarget
			}
		}
	}
	return gitDir
}

func readGitHeadRefAndSHAFast(gitDir, commonDir string) (branch, sha string) {
	if gitDir == "" {
		return "", ""
	}
	resolvedGitDir, err := filepath.EvalSymlinks(gitDir)
	if err != nil || resolvedGitDir == "" {
		resolvedGitDir = filepath.Clean(gitDir)
	}
	headBytes, err := readRegularFileLimitedNoFollowWithValidator(filepath.Join(gitDir, "HEAD"), ciMaxGitMetaFileBytes, func(finalPath string) bool {
		return isPathUnderDirForOS(runtime.GOOS, finalPath, resolvedGitDir)
	})
	if err != nil {
		return "", ""
	}
	head := firstTrimmedLine(headBytes)
	if strings.HasPrefix(head, "ref: ") {
		refPath := strings.TrimSpace(strings.TrimPrefix(head, "ref: "))
		if !isValidGitRefPath(refPath) {
			return "", ""
		}
		if strings.HasPrefix(refPath, "refs/heads/") {
			branch = strings.TrimPrefix(refPath, "refs/heads/")
		}
		for _, base := range []string{gitDir, commonDir} {
			if base == "" {
				continue
			}
			refFile, jErr := joinUnder(base, filepath.FromSlash(refPath))
			if jErr != nil {
				continue
			}
			resolvedBase, rErr := filepath.EvalSymlinks(base)
			if rErr != nil || resolvedBase == "" {
				resolvedBase = filepath.Clean(base)
			}
			if b, err := readRegularFileLimitedNoFollowWithValidator(refFile, ciMaxGitMetaFileBytes, func(finalPath string) bool {
				return isPathUnderDirForOS(runtime.GOOS, finalPath, resolvedBase)
			}); err == nil {
				s := firstTrimmedLine(b)
				if ciValidHexSHARe.MatchString(s) {
					sha = s
					return branch, sha
				}
			}
		}
		// Fallback to packed-refs
		if commonDir != "" {
			resolvedCommon, rErr := filepath.EvalSymlinks(commonDir)
			if rErr != nil || resolvedCommon == "" {
				resolvedCommon = filepath.Clean(commonDir)
			}
			if packed, err := readRegularFileLimitedNoFollowWithValidator(filepath.Join(commonDir, "packed-refs"), ciMaxPackedRefsBytes, func(finalPath string) bool {
				return isPathUnderDirForOS(runtime.GOOS, finalPath, resolvedCommon)
			}); err == nil {
				for _, ln := range strings.Split(string(packed), "\n") {
					ln = strings.TrimSpace(ln)
					if ln == "" || strings.HasPrefix(ln, "#") || strings.HasPrefix(ln, "^") {
						continue
					}
					fields := strings.Fields(ln)
					if len(fields) == 2 && fields[1] == refPath && ciValidHexSHARe.MatchString(fields[0]) {
						sha = fields[0]
						return branch, sha
					}
				}
			}
		}
		return branch, ""
	}
	if ciValidHexSHARe.MatchString(head) {
		return "", head
	}
	return "", ""
}

func readGitOriginURLFast(commonDir string) string {
	if commonDir == "" {
		return ""
	}
	resolvedCommon, rErr := filepath.EvalSymlinks(commonDir)
	if rErr != nil || resolvedCommon == "" {
		resolvedCommon = filepath.Clean(commonDir)
	}
	raw, err := readRegularFileLimitedNoFollowWithValidator(filepath.Join(commonDir, "config"), ciMaxGitConfigFileBytes, func(finalPath string) bool {
		return isPathUnderDirForOS(runtime.GOOS, finalPath, resolvedCommon)
	})
	if err != nil {
		return ""
	}
	inOrigin := false
	for _, line := range strings.Split(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			inOrigin = strings.EqualFold(t, `[remote "origin"]`)
			continue
		}
		if inOrigin && strings.HasPrefix(strings.ToLower(t), "url") {
			if idx := strings.IndexByte(t, '='); idx > 0 {
				key := strings.TrimSpace(t[:idx])
				if strings.EqualFold(key, "url") {
					return strings.TrimSpace(t[idx+1:])
				}
			}
		}
	}
	return ""
}

// resolveRepoMetaFast reads GitHub host/owner/repo, current branch, and HEAD SHA directly
// from .git metadata with a 5s cache so stream snapshots never fork git processes.
func (p *Proxy) resolveRepoMetaFast(repoRoot string) (host, owner, repo, branch, sha string, ok bool) {
	clean := filepath.Clean(strings.TrimSpace(repoRoot))
	if clean == "" || clean == "." {
		return "", "", "", "", "", false
	}
	now := p.ciNow()
	p.ciActions.mu.Lock()
	if p.ciActions.repoMetaCache != nil {
		if e, exists := p.ciActions.repoMetaCache[clean]; exists && now.Sub(e.FetchedAt) < 5*time.Second {
			p.ciActions.mu.Unlock()
			return e.Host, e.Owner, e.Repo, e.Branch, e.HeadSHA, e.Owner != "" && e.Repo != ""
		}
	}
	p.ciActions.mu.Unlock()

	gitDir := readGitDirFast(clean)
	commonDir := readGitCommonDirFast(gitDir)
	br, headSHA := readGitHeadRefAndSHAFast(gitDir, commonDir)
	originURL := readGitOriginURLFast(commonDir)
	h, o, r, parsedOK := parseGitHubRemoteURL(originURL)
	if !parsedOK || !isValidCIRepoTarget(h, o, r) {
		h, o, r = "", "", ""
	}

	p.ciActions.mu.Lock()
	if p.ciActions.repoMetaCache == nil {
		p.ciActions.repoMetaCache = make(map[string]ciRepoMetaFastEntry)
	}
	if len(p.ciActions.repoMetaCache) >= ciMaxCacheEntries {
		p.ciActions.repoMetaCache = make(map[string]ciRepoMetaFastEntry)
	}
	p.ciActions.repoMetaCache[clean] = ciRepoMetaFastEntry{
		Host:      strings.ToLower(h),
		Owner:     o,
		Repo:      r,
		Branch:    br,
		HeadSHA:   headSHA,
		FetchedAt: now,
	}
	p.ciActions.mu.Unlock()

	return strings.ToLower(h), o, r, br, headSHA, o != "" && r != ""
}

// ---------------------------------------------------------------------------
// Signal Detection (4 Signals: URL / Command / Gateway Git Push / Workspace Active)
// ---------------------------------------------------------------------------

// RecordCascadeGitPush records a native mobile/gateway Git push or Worktree PR event
// and schedules staggered background probes so newly spawned CI runs appear automatically.
func (p *Proxy) RecordCascadeGitPush(cascadeID, repoRoot string) {
	if p == nil || isGitHubActionsDisabled() {
		return
	}
	cid := strings.TrimSpace(cascadeID)
	clean := filepath.Clean(strings.TrimSpace(repoRoot))
	if cid == "" || clean == "" || clean == "." {
		return
	}
	host, owner, repo, branch, sha, ok := p.resolveRepoMetaFast(clean)
	if !ok {
		return
	}
	now := p.ciNow()
	p.ciActions.mu.Lock()
	if p.ciActions.pushSignals == nil {
		p.ciActions.pushSignals = make(map[string]ciPushSignalEntry)
	}
	if len(p.ciActions.pushSignals) >= ciMaxCacheEntries {
		for k, v := range p.ciActions.pushSignals {
			if now.Sub(v.PushedAt) > ciPushFreshWindow {
				delete(p.ciActions.pushSignals, k)
			}
		}
		if len(p.ciActions.pushSignals) >= ciMaxCacheEntries {
			for k := range p.ciActions.pushSignals {
				delete(p.ciActions.pushSignals, k)
				if len(p.ciActions.pushSignals) <= ciMaxCacheEntries/2 {
					break
				}
			}
		}
	}
	p.ciActions.pushSignals[cid] = ciPushSignalEntry{
		RepoRoot: clean,
		Host:     host,
		Owner:    owner,
		Repo:     repo,
		Branch:   branch,
		HeadSHA:  sha,
		PushedAt: now,
	}
	if p.ciActions.cascadeCache != nil {
		delete(p.ciActions.cascadeCache, cid)
	}
	p.ciActions.mu.Unlock()

	// GitHub Actions typically spawns workflow runs 1–6s after a git push.
	safeGo("ci.postPushProbe", func() {
		sig := detectedCascadeCISignals{
			HasPushOrCI: true,
			PushSource:  "git_push",
			PushAt:      now,
			RepoRoot:    clean,
			Host:        host,
			Owner:       owner,
			Repo:        repo,
			Branch:      branch,
			HeadSHA:     sha,
		}
		if branch != "" {
			sig.PushRefs = []string{branch}
		}
		delays := p.ciRetryDelays([]time.Duration{2 * time.Second, 5 * time.Second, 8 * time.Second, 12 * time.Second})
		for _, delay := range delays {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-p.queueStopCh:
				timer.Stop()
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), ciAsyncWarmTimeout)
			res := p.resolveCIRunsForSignalsWithStatus(ctx, cid, sig, "", true)
			cancel()
			if len(res.runs) > 0 {
				p.notifyStreamTouch(cid)
				if anyActiveCIRuns(res.runs) {
					p.ensureCIWatcherLoop()
				}
				return
			}
		}
	})
}

func (p *Proxy) ciRetryDelays(defaults []time.Duration) []time.Duration {
	if p != nil && len(p.ciActions.retryDelaysOverride) > 0 {
		return p.ciActions.retryDelaysOverride
	}
	return defaults
}

func (p *Proxy) tryPopulateRepoMetaFromWorkspaceURI(wsURI string, sig *detectedCascadeCISignals) bool {
	ws := strings.TrimSpace(wsURI)
	if ws == "" || sig == nil {
		return false
	}
	dir, err := fileURIToLocalPath(ws)
	if err != nil || dir == "" {
		return false
	}
	root, _ := findGitRepoRootFast(dir)
	if root == "" {
		return false
	}
	h, o, r, br, sha, ok := p.resolveRepoMetaFast(root)
	if !ok {
		return false
	}
	sig.RepoRoot = root
	sig.Host = h
	sig.Owner = o
	sig.Repo = r
	sig.Branch = br
	sig.HeadSHA = sha
	return true
}

func (p *Proxy) tryPopulateRepoMetaFromSummaryCache(cascadeID string, sig *detectedCascadeCISignals) bool {
	if p == nil || cascadeID == "" || sig == nil {
		return false
	}
	rawSummary := p.LookupSummaryRaw(cascadeID)
	if len(rawSummary) == 0 {
		return false
	}
	var entry struct {
		Workspaces []struct {
			URI string `json:"workspaceFolderAbsoluteUri"`
		} `json:"workspaces"`
		TrajectoryMetadata *struct {
			WorkspaceUris []string `json:"workspaceUris"`
		} `json:"trajectoryMetadata"`
	}
	if err := json.Unmarshal(rawSummary, &entry); err != nil {
		return false
	}
	for _, w := range entry.Workspaces {
		if p.tryPopulateRepoMetaFromWorkspaceURI(w.URI, sig) {
			return true
		}
	}
	if entry.TrajectoryMetadata != nil {
		for _, u := range entry.TrajectoryMetadata.WorkspaceUris {
			if p.tryPopulateRepoMetaFromWorkspaceURI(u, sig) {
				return true
			}
		}
	}
	return false
}

func parseTimestampBestEffort(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (p *Proxy) detectCascadeCISignals(details *TrajectoryDetails) detectedCascadeCISignals {
	var sig detectedCascadeCISignals
	if details == nil {
		return sig
	}
	now := p.ciNow()
	seenRefIdx := make(map[string]int)
	seenRunIDs := make(map[int64]bool)
	seenPushRefs := make(map[string]bool)
	addPushRef := func(r string) {
		r = strings.TrimSpace(strings.Trim(r, `"'`))
		if r == "" || strings.HasPrefix(r, "-") || strings.EqualFold(r, "HEAD") || seenPushRefs[r] {
			return
		}
		seenPushRefs[r] = true
		sig.PushRefs = append(sig.PushRefs, r)
	}

	// Resolve workspace GitHub repo metadata first (zero subprocess cost).
	if !p.tryPopulateRepoMetaFromWorkspaceURI(details.WorkspaceURI, &sig) && details.CascadeID != "" {
		p.tryPopulateRepoMetaFromSummaryCache(details.CascadeID, &sig)
	}

	// Signal 3: Recent native gateway git push / commit+push / PR on this cascade.
	p.ciActions.mu.Lock()
	if ps, ok := p.ciActions.pushSignals[details.CascadeID]; ok && now.Sub(ps.PushedAt) <= ciPushFreshWindow {
		sig.HasPushOrCI = true
		sig.PushSource = "git_push"
		if ps.PushedAt.After(sig.PushAt) {
			sig.PushAt = ps.PushedAt
		}
		if sig.Owner == "" && ps.Owner != "" {
			sig.RepoRoot = ps.RepoRoot
			sig.Host = ps.Host
			sig.Owner = ps.Owner
			sig.Repo = ps.Repo
			sig.Branch = ps.Branch
			sig.HeadSHA = ps.HeadSHA
		}
		addPushRef(ps.Branch)
	}
	p.ciActions.mu.Unlock()

	// Signal 1: Explicit GitHub Actions URLs & plain Actions Run IDs in recent messages (scan last 40 messages).
	msgStart := 0
	if len(details.AllMessages) > 40 {
		msgStart = len(details.AllMessages) - 40
	}
	for i := len(details.AllMessages) - 1; i >= msgStart; i-- {
		m := &details.AllMessages[i]
		msgStepPtr := effectiveMessageStepIndexPtr(m)
		msgTime := messageTimelineTimestamp(m)
		extractActionsRunURLsFromText(m.Text, m.ID, msgStepPtr, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
		extractPlainActionsRunIDsFromText(m.Text, m.ID, msgStepPtr, &sig, seenRefIdx, seenRunIDs)
		if m.Content != "" && m.Content != m.Text {
			extractActionsRunURLsFromText(m.Content, m.ID, msgStepPtr, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
			extractPlainActionsRunIDsFromText(m.Content, m.ID, msgStepPtr, &sig, seenRefIdx, seenRunIDs)
		}
		for j := len(m.ToolDetails) - 1; j >= 0; j-- {
			td := &m.ToolDetails[j]
			stepIdx := td.StepIndex
			var stepPtr *int
			if stepIdx > 0 {
				stepPtr = &stepIdx
			} else {
				stepPtr = msgStepPtr
			}
			extractActionsRunURLsFromText(td.Command, m.ID, stepPtr, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
			extractActionsRunURLsFromText(td.Output, m.ID, stepPtr, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
			extractActionsRunURLsFromText(td.Markdown, m.ID, stepPtr, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
			extractPlainActionsRunIDsFromText(td.Output, m.ID, stepPtr, &sig, seenRefIdx, seenRunIDs)
			extractPlainActionsRunIDsFromText(td.Markdown, m.ID, stepPtr, &sig, seenRefIdx, seenRunIDs)
			if td.Command != "" {
				inspectCommandForCISignal(td.Command, td.Status, msgTime, now, m.ID, stepPtr, &sig, seenRefIdx, seenRunIDs, addPushRef)
			}
		}
	}

	// Signal 2: Scan recent trajectory steps (last 80 steps) for git push / git tag / gh run commands.
	stepStart := 0
	if len(details.Steps) > 80 {
		stepStart = len(details.Steps) - 80
	}
	for i := len(details.Steps) - 1; i >= stepStart; i-- {
		st := &details.Steps[i]
		idx := i
		if st.RunCommand != nil {
			cmdLine := strings.TrimSpace(st.RunCommand.CommandLine)
			if cmdLine == "" {
				cmdLine = strings.TrimSpace(st.RunCommand.ProposedCommandLine)
			}
			ts := parseTimestampBestEffort(firstNonEmpty(st.Metadata.CompletedAt, st.Metadata.StartedAt, st.Metadata.CreatedAt))
			inspectCommandForCISignal(cmdLine, st.Status, ts, now, "", &idx, &sig, seenRefIdx, seenRunIDs, addPushRef)
			if st.RunCommand.CombinedOutput != nil {
				extractActionsRunURLsFromText(st.RunCommand.CombinedOutput.Full, "", &idx, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
				extractActionsRunURLsFromText(st.RunCommand.CombinedOutput.Truncated, "", &idx, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
				extractPlainActionsRunIDsFromText(st.RunCommand.CombinedOutput.Full, "", &idx, &sig, seenRefIdx, seenRunIDs)
				extractPlainActionsRunIDsFromText(st.RunCommand.CombinedOutput.Truncated, "", &idx, &sig, seenRefIdx, seenRunIDs)
			}
			if st.RunCommand.StdoutOutput != nil {
				extractActionsRunURLsFromText(st.RunCommand.StdoutOutput.Full, "", &idx, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
				extractActionsRunURLsFromText(st.RunCommand.StdoutOutput.Truncated, "", &idx, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
				extractPlainActionsRunIDsFromText(st.RunCommand.StdoutOutput.Full, "", &idx, &sig, seenRefIdx, seenRunIDs)
				extractPlainActionsRunIDsFromText(st.RunCommand.StdoutOutput.Truncated, "", &idx, &sig, seenRefIdx, seenRunIDs)
			}
			extractActionsRunURLsFromText(st.RunCommand.StdoutBuffer, "", &idx, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
			extractPlainActionsRunIDsFromText(st.RunCommand.StdoutBuffer, "", &idx, &sig, seenRefIdx, seenRunIDs)
		}
		if st.SystemMessage != nil {
			extractActionsRunURLsFromText(st.SystemMessage.Content, "", &idx, &sig.ExplicitRefs, seenRefIdx, seenRunIDs)
			extractPlainActionsRunIDsFromText(st.SystemMessage.Content, "", &idx, &sig, seenRefIdx, seenRunIDs)
		}
	}

	// Also check currently running background tasks (e.g. `gh run watch` / `git push`).
	for _, rt := range details.RunningTasks {
		ts := parseTimestampBestEffort(rt.StartedAt)
		inspectCommandForCISignal(rt.CommandLine, "running", ts, now, "", nil, &sig, seenRefIdx, seenRunIDs, addPushRef)
	}

	if len(sig.ExplicitRefs) > ciMaxRunsPerCascade {
		sig.ExplicitRefs = sig.ExplicitRefs[:ciMaxRunsPerCascade]
	}
	if len(sig.PendingRunIDs) > ciMaxRunsPerCascade {
		sig.PendingRunIDs = sig.PendingRunIDs[:ciMaxRunsPerCascade]
	}
	return sig
}

func inspectCommandForCISignal(
	cmdLine string,
	status string,
	stepTime time.Time,
	now time.Time,
	anchorMsgID string,
	anchorStep *int,
	sig *detectedCascadeCISignals,
	seenRefIdx map[string]int,
	seenRunIDs map[int64]bool,
	addPushRef func(string),
) {
	if cmdLine == "" {
		return
	}
	// Explicit `gh run watch/view <id>` resolves directly against workspace owner/repo
	// (or queues as PendingRunIDs if workspace repo metadata needs async fallback).
	if m := reGHRunCommandID.FindStringSubmatch(cmdLine); len(m) == 2 {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && id > 0 {
			addRunIDForCascadeSignal(id, anchorMsgID, anchorStep, sig, seenRefIdx, seenRunIDs)
		}
	}

	isPush := reGitPushCmd.MatchString(cmdLine)
	isGHCI := reGHTriggerCmd.MatchString(cmdLine)
	tagMatch := reGitTagCmd.FindStringSubmatch(cmdLine)
	isTag := len(tagMatch) >= 2

	if !isPush && !isGHCI && !isTag {
		return
	}
	// Skip commands that clearly failed/rejected before pushing.
	lowStatus := strings.ToLower(strings.TrimSpace(status))
	if lowStatus == "rejected" || lowStatus == "canceled" || lowStatus == "cancelled" {
		return
	}
	// Ignore ancient historical commands (> 6h old) so opening old conversations stays quiet.
	if !stepTime.IsZero() && now.Sub(stepTime) > ciPushFreshWindow {
		return
	}

	sig.HasPushOrCI = true
	if sig.PushSource == "" {
		sig.PushSource = "command"
	}
	if stepTime.After(sig.PushAt) {
		sig.PushAt = stepTime
	}
	var cmdRefs []string
	if m := reGitPushExplicitRef.FindStringSubmatch(cmdLine); len(m) == 2 {
		addPushRef(m[1])
		cmdRefs = append(cmdRefs, m[1])
	}
	if isTag {
		addPushRef(tagMatch[1])
		cmdRefs = append(cmdRefs, tagMatch[1])
	}
	for _, tm := range reReleaseTagFlag.FindAllStringSubmatch(cmdLine, 3) {
		if len(tm) == 2 {
			addPushRef(tm[1])
			cmdRefs = append(cmdRefs, tm[1])
		}
	}
	if anchorMsgID != "" || anchorStep != nil {
		sig.PushEvents = append(sig.PushEvents, ciPushCommandEvent{
			AnchorMessageID: anchorMsgID,
			AnchorStepIndex: cloneIntPtr(anchorStep),
			Timestamp:       stepTime,
			Refs:            cmdRefs,
		})
	}
}

// ---------------------------------------------------------------------------
// GitHub REST API Client (Auth Token + ETag 304 + Rate-Limit Guard)
// ---------------------------------------------------------------------------

func (p *Proxy) githubAPIBase(host string) string {
	if p != nil && strings.TrimSpace(p.ciActions.apiBaseOverride) != "" {
		return strings.TrimRight(strings.TrimSpace(p.ciActions.apiBaseOverride), "/")
	}
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || h == "github.com" {
		return "https://api.github.com"
	}
	return "https://" + h + "/api/v3"
}

func lookupGHBinary() string {
	if p, err := exec.LookPath("gh"); err == nil && p != "" {
		return p
	}
	for _, cand := range []string{"/opt/homebrew/bin/gh", "/usr/local/bin/gh"} {
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return cand
		}
	}
	return ""
}

func (p *Proxy) resolveGitHubAuthToken(ctx context.Context, host string) string {
	if p != nil && p.ciActions.tokenOverride != "" {
		return p.ciActions.tokenOverride
	}
	if tok := strings.TrimSpace(os.Getenv("MGY_GITHUB_TOKEN")); tok != "" {
		return tok
	}
	if tok := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); tok != "" {
		return tok
	}
	if os.Getenv("MGY_DISABLE_GH_CLI") == "1" {
		return ""
	}
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		h = "github.com"
	}
	now := p.ciNow()
	p.ciActions.mu.Lock()
	if p.ciActions.tokenCache != nil {
		if e, ok := p.ciActions.tokenCache[h]; ok {
			ttl := ciTokenCacheTTL
			if e.token == "" {
				ttl = ciTokenNegativeCacheTTL
			}
			if now.Sub(e.fetchedAt) < ttl {
				p.ciActions.mu.Unlock()
				return e.token
			}
		}
	}
	p.ciActions.mu.Unlock()

	ghBin := lookupGHBinary()
	if ghBin == "" {
		return ""
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	args := []string{"auth", "token"}
	if h != "github.com" {
		args = append(args, "--hostname", h)
	}
	out, err := procutil.HideWindow(exec.CommandContext(cmdCtx, ghBin, args...)).Output()
	tok := ""
	if err == nil {
		tok = strings.TrimSpace(string(out))
	}

	p.ciActions.mu.Lock()
	if p.ciActions.tokenCache == nil {
		p.ciActions.tokenCache = make(map[string]struct {
			token     string
			fetchedAt time.Time
		})
	}
	p.ciActions.tokenCache[h] = struct {
		token     string
		fetchedAt time.Time
	}{token: tok, fetchedAt: now}
	p.ciActions.mu.Unlock()
	return tok
}

func (p *Proxy) fetchGitHubJSONWithETag(ctx context.Context, apiURL, host string, minTTL time.Duration, forceRefresh bool) ([]byte, error) {
	if (p == nil || strings.TrimSpace(p.ciActions.apiBaseOverride) == "") && !isSafeCIHost(host) {
		return nil, fmt.Errorf("invalid github api host")
	}
	now := p.ciNow()

	p.ciActions.mu.Lock()
	if now.Before(p.ciActions.rateLimitUntil) {
		if cached, ok := p.ciActions.etagCache[apiURL]; ok && len(cached.Body) > 0 {
			bodyCopy := append([]byte(nil), cached.Body...)
			p.ciActions.mu.Unlock()
			return bodyCopy, nil
		}
		p.ciActions.mu.Unlock()
		return nil, fmt.Errorf("github api rate-limited until %s", p.ciActions.rateLimitUntil.Format(time.RFC3339))
	}
	var prevETag string
	var prevBody []byte
	if p.ciActions.etagCache != nil {
		if cached, ok := p.ciActions.etagCache[apiURL]; ok {
			if !forceRefresh && now.Sub(cached.FetchedAt) < minTTL && len(cached.Body) > 0 {
				bodyCopy := append([]byte(nil), cached.Body...)
				p.ciActions.mu.Unlock()
				return bodyCopy, nil
			}
			prevETag = cached.ETag
			prevBody = cached.Body
		}
	}
	p.ciActions.mu.Unlock()

	token := p.resolveGitHubAuthToken(ctx, host)
	if token == "" && !forceRefresh && len(prevBody) > 0 && minTTL < 30*time.Second {
		// Unauthenticated GitHub API limit is 60 req/hr; respect a wider 30s floor.
		p.ciActions.mu.Lock()
		if cached, ok := p.ciActions.etagCache[apiURL]; ok && now.Sub(cached.FetchedAt) < 30*time.Second {
			bodyCopy := append([]byte(nil), cached.Body...)
			p.ciActions.mu.Unlock()
			return bodyCopy, nil
		}
		p.ciActions.mu.Unlock()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Multigravity-Gateway")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if prevETag != "" && !forceRefresh {
		req.Header.Set("If-None-Match", prevETag)
	}

	resp, err := p.ciHTTPClient().Do(req)
	if err != nil {
		if len(prevBody) > 0 {
			return append([]byte(nil), prevBody...), nil
		}
		return nil, err
	}
	defer resp.Body.Close()

	// Honor GitHub rate-limit headers defensively.
	if remStr := strings.TrimSpace(resp.Header.Get("X-RateLimit-Remaining")); remStr != "" {
		if rem, convErr := strconv.Atoi(remStr); convErr == nil && rem <= 3 {
			resetAt := now.Add(60 * time.Second)
			if resetUnix, rErr := strconv.ParseInt(strings.TrimSpace(resp.Header.Get("X-RateLimit-Reset")), 10, 64); rErr == nil && resetUnix > 0 {
				if rt := time.Unix(resetUnix, 0); rt.After(now) && rt.Before(now.Add(15*time.Minute)) {
					resetAt = rt
				}
			}
			p.ciActions.mu.Lock()
			p.ciActions.rateLimitUntil = resetAt
			p.ciActions.mu.Unlock()
		}
	}

	if resp.StatusCode == http.StatusNotModified && len(prevBody) > 0 {
		p.ciActions.mu.Lock()
		if p.ciActions.etagCache != nil {
			if e, ok := p.ciActions.etagCache[apiURL]; ok {
				e.FetchedAt = now
				p.ciActions.etagCache[apiURL] = e
			}
		}
		p.ciActions.mu.Unlock()
		return append([]byte(nil), prevBody...), nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		p.ciActions.mu.Lock()
		if now.After(p.ciActions.rateLimitUntil) {
			p.ciActions.rateLimitUntil = now.Add(60 * time.Second)
		}
		p.ciActions.mu.Unlock()
		if len(prevBody) > 0 {
			return append([]byte(nil), prevBody...), nil
		}
		return nil, fmt.Errorf("github api status %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github api status %d", resp.StatusCode)
	}

	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	p.ciActions.mu.Lock()
	if p.ciActions.etagCache == nil {
		p.ciActions.etagCache = make(map[string]ciCachedHTTPResp)
	}
	if len(p.ciActions.etagCache) >= ciMaxCacheEntries {
		for k, v := range p.ciActions.etagCache {
			if now.Sub(v.FetchedAt) > 5*time.Minute {
				delete(p.ciActions.etagCache, k)
			}
		}
		if len(p.ciActions.etagCache) >= ciMaxCacheEntries {
			for k := range p.ciActions.etagCache {
				delete(p.ciActions.etagCache, k)
				if len(p.ciActions.etagCache) <= ciMaxCacheEntries/2 {
					break
				}
			}
		}
	}
	p.ciActions.etagCache[apiURL] = ciCachedHTTPResp{
		ETag:      etag,
		Body:      append([]byte(nil), body...),
		FetchedAt: now,
	}
	p.ciActions.mu.Unlock()

	return body, nil
}

// ---------------------------------------------------------------------------
// GitHub Actions REST Payload Parsing & Normalization
// ---------------------------------------------------------------------------

type ghWorkflowRunPayload struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	DisplayTitle string `json:"display_title"`
	Event        string `json:"event"`
	HeadBranch   string `json:"head_branch"`
	HeadSHA      string `json:"head_sha"`
	Status       string `json:"status"`
	Conclusion   string `json:"conclusion"`
	HTMLURL      string `json:"html_url"`
	RunAttempt   int    `json:"run_attempt"`
	RunStartedAt string `json:"run_started_at"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type ghWorkflowRunsListPayload struct {
	WorkflowRuns []ghWorkflowRunPayload `json:"workflow_runs"`
}

type ghWorkflowJobsPayload struct {
	Jobs []struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Status      string `json:"status"`
		Conclusion  string `json:"conclusion"`
		HTMLURL     string `json:"html_url"`
		StartedAt   string `json:"started_at"`
		CompletedAt string `json:"completed_at"`
		Steps       []struct {
			Name        string `json:"name"`
			Status      string `json:"status"`
			Conclusion  string `json:"conclusion"`
			Number      int    `json:"number"`
			StartedAt   string `json:"started_at"`
			CompletedAt string `json:"completed_at"`
		} `json:"steps"`
	} `json:"jobs"`
}

func selectPrimaryCIJobIndex(jobs []CIJobItem) int {
	if len(jobs) == 0 {
		return 0
	}
	// Priority 1: failed job
	for i, j := range jobs {
		c := strings.ToLower(j.Conclusion)
		if c == "failure" || c == "timed_out" {
			return i
		}
	}
	// Priority 2: currently running job (prefer the one with most steps)
	bestRunning := -1
	for i, j := range jobs {
		if strings.ToLower(j.Status) == "in_progress" {
			if bestRunning < 0 || j.TotalSteps > jobs[bestRunning].TotalSteps {
				bestRunning = i
			}
		}
	}
	if bestRunning >= 0 {
		return bestRunning
	}
	// Priority 3: queued/waiting job
	for i, j := range jobs {
		if isActiveCIStatus(j.Status) {
			return i
		}
	}
	// Priority 4: completed job with most steps
	best := 0
	for i := 1; i < len(jobs); i++ {
		if jobs[i].TotalSteps > jobs[best].TotalSteps {
			best = i
		}
	}
	return best
}

func buildCIRunItem(host, owner, repo string, raw ghWorkflowRunPayload, jobsRaw *ghWorkflowJobsPayload) CIRunItem {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		h = "github.com"
	}
	wfName := strings.TrimSpace(raw.Name)
	if wfName == "" {
		wfName = strings.TrimSpace(raw.DisplayTitle)
	}
	if wfName == "" {
		wfName = "GitHub Actions"
	}
	runURL := sanitizeExternalHTTPURL(raw.HTMLURL)
	if runURL == "" {
		runURL = fmt.Sprintf("https://%s/%s/%s/actions/runs/%d", h, owner, repo, raw.ID)
	}
	startedAt := firstNonEmpty(strings.TrimSpace(raw.RunStartedAt), strings.TrimSpace(raw.CreatedAt))

	var jobs []CIJobItem
	completedJobs := 0
	if jobsRaw != nil {
		jobs = make([]CIJobItem, 0, len(jobsRaw.Jobs))
		for _, j := range jobsRaw.Jobs {
			steps := make([]CIStepItem, 0, len(j.Steps))
			completedSteps := 0
			var currentStep string
			var failedStep string
			var lastCompletedStep string
			for _, s := range j.Steps {
				st := strings.ToLower(strings.TrimSpace(s.Status))
				conc := strings.ToLower(strings.TrimSpace(s.Conclusion))
				if st == "completed" {
					completedSteps++
					lastCompletedStep = strings.TrimSpace(s.Name)
					if conc == "failure" || conc == "timed_out" {
						failedStep = strings.TrimSpace(s.Name)
					}
				} else if st == "in_progress" && currentStep == "" {
					currentStep = strings.TrimSpace(s.Name)
				}
				steps = append(steps, CIStepItem{
					Number:      s.Number,
					Name:        strings.TrimSpace(s.Name),
					Status:      st,
					Conclusion:  conc,
					StartedAt:   strings.TrimSpace(s.StartedAt),
					CompletedAt: strings.TrimSpace(s.CompletedAt),
				})
			}
			if currentStep == "" {
				if failedStep != "" {
					currentStep = failedStep
				} else {
					currentStep = lastCompletedStep
				}
			}
			jobStatus := strings.ToLower(strings.TrimSpace(j.Status))
			if jobStatus == "completed" {
				completedJobs++
			}
			jobs = append(jobs, CIJobItem{
				ID:             j.ID,
				Name:           strings.TrimSpace(j.Name),
				Status:         jobStatus,
				Conclusion:     strings.ToLower(strings.TrimSpace(j.Conclusion)),
				URL:            sanitizeExternalHTTPURL(j.HTMLURL),
				StartedAt:      strings.TrimSpace(j.StartedAt),
				CompletedAt:    strings.TrimSpace(j.CompletedAt),
				CompletedSteps: completedSteps,
				TotalSteps:     len(steps),
				CurrentStep:    currentStep,
				Steps:          steps,
			})
		}
	}

	return CIRunItem{
		Host:            h,
		Owner:           owner,
		Repo:            repo,
		RunID:           raw.ID,
		RunAttempt:      raw.RunAttempt,
		WorkflowName:    wfName,
		DisplayTitle:    strings.TrimSpace(raw.DisplayTitle),
		Event:           strings.TrimSpace(raw.Event),
		HeadBranch:      strings.TrimSpace(raw.HeadBranch),
		HeadSHA:         strings.TrimSpace(raw.HeadSHA),
		URL:             runURL,
		Status:          strings.ToLower(strings.TrimSpace(raw.Status)),
		Conclusion:      strings.ToLower(strings.TrimSpace(raw.Conclusion)),
		StartedAt:       startedAt,
		UpdatedAt:       strings.TrimSpace(raw.UpdatedAt),
		PrimaryJobIndex: selectPrimaryCIJobIndex(jobs),
		CompletedJobs:   completedJobs,
		TotalJobs:       len(jobs),
		Jobs:            jobs,
	}
}

func (p *Proxy) fetchSingleCIRun(ctx context.Context, ref CIRunRef, forceRefresh bool) (CIRunItem, error) {
	if !isValidCIRunRef(ref) {
		return CIRunItem{}, fmt.Errorf("invalid GitHub Actions run ref")
	}
	cacheKey := ref.key()
	now := p.ciNow()

	if !forceRefresh {
		p.ciActions.mu.Lock()
		if p.ciActions.runCache != nil {
			if e, ok := p.ciActions.runCache[cacheKey]; ok {
				ttl := ciRunningCacheTTL
				if !isActiveCIStatus(e.Run.Status) {
					ttl = ciCompletedCacheTTL
				}
				if now.Sub(e.FetchedAt) < ttl {
					cp := cloneCIRunItem(e.Run)
					cp.AnchorMessageID = ref.AnchorMessageID
					cp.AnchorStepIndex = cloneIntPtr(ref.AnchorStepIndex)
					p.ciActions.mu.Unlock()
					return cp, nil
				}
			}
		}
		p.ciActions.mu.Unlock()
	}

	base := p.githubAPIBase(ref.normalizedHost())
	runURL := fmt.Sprintf("%s/repos/%s/%s/actions/runs/%d", base, url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), ref.RunID)
	runBody, err := p.fetchGitHubJSONWithETag(ctx, runURL, ref.normalizedHost(), ciRunningCacheTTL, forceRefresh)
	if err != nil {
		return CIRunItem{}, err
	}
	var rawRun ghWorkflowRunPayload
	if err := json.Unmarshal(runBody, &rawRun); err != nil || rawRun.ID <= 0 {
		return CIRunItem{}, fmt.Errorf("failed to parse workflow run payload")
	}

	jobsTTL := ciRunningCacheTTL
	if !isActiveCIStatus(rawRun.Status) {
		jobsTTL = ciCompletedCacheTTL
	}
	jobsURL := fmt.Sprintf("%s/repos/%s/%s/actions/runs/%d/jobs?per_page=100", base, url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), ref.RunID)
	var rawJobs ghWorkflowJobsPayload
	if jobsBody, jErr := p.fetchGitHubJSONWithETag(ctx, jobsURL, ref.normalizedHost(), jobsTTL, forceRefresh); jErr == nil {
		_ = json.Unmarshal(jobsBody, &rawJobs)
	}

	item := buildCIRunItem(ref.normalizedHost(), ref.Owner, ref.Repo, rawRun, &rawJobs)
	item.AnchorMessageID = ref.AnchorMessageID
	item.AnchorStepIndex = cloneIntPtr(ref.AnchorStepIndex)

	p.ciActions.mu.Lock()
	if p.ciActions.runCache == nil {
		p.ciActions.runCache = make(map[string]ciCachedRunEntry)
	}
	if len(p.ciActions.runCache) >= ciMaxCacheEntries {
		for k, v := range p.ciActions.runCache {
			if now.Sub(v.FetchedAt) > 10*time.Minute {
				delete(p.ciActions.runCache, k)
			}
		}
		if len(p.ciActions.runCache) >= ciMaxCacheEntries {
			for k := range p.ciActions.runCache {
				delete(p.ciActions.runCache, k)
				if len(p.ciActions.runCache) <= ciMaxCacheEntries/2 {
					break
				}
			}
		}
	}
	p.ciActions.runCache[cacheKey] = ciCachedRunEntry{Run: cloneCIRunItem(item), FetchedAt: now}
	p.ciActions.mu.Unlock()
	return item, nil
}

func (p *Proxy) fetchRepoRecentWorkflowRuns(ctx context.Context, host, owner, repo, headSHA, branch string, forceRefresh bool) ([]ghWorkflowRunPayload, error) {
	if !isValidCIRepoTarget(host, owner, repo) {
		return nil, fmt.Errorf("invalid github repo target")
	}
	base := p.githubAPIBase(host)
	q := url.Values{}
	q.Set("per_page", "10")
	if sha := strings.TrimSpace(headSHA); ciValidHexSHARe.MatchString(sha) {
		q.Set("head_sha", sha)
	} else if br := strings.TrimSpace(branch); br != "" {
		q.Set("branch", br)
	}
	listURL := fmt.Sprintf("%s/repos/%s/%s/actions/runs?%s", base, url.PathEscape(owner), url.PathEscape(repo), q.Encode())
	body, err := p.fetchGitHubJSONWithETag(ctx, listURL, host, ciWorkspaceProbeCacheTTL, forceRefresh)
	if err != nil {
		return nil, err
	}
	var parsed ghWorkflowRunsListPayload
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return parsed.WorkflowRuns, nil
}

func (p *Proxy) decorateCIRunWatchState(cascadeID string, item *CIRunItem) {
	if item == nil {
		return
	}
	ref := CIRunRef{Host: item.Host, Owner: item.Owner, Repo: item.Repo, RunID: item.RunID}
	watchKey := ref.key() + "|" + cascadeID
	repoKey := ciRepoKey(item.Host, item.Owner, item.Repo)

	p.ciActions.mu.Lock()
	if p.ciActions.watches != nil {
		if w, ok := p.ciActions.watches[watchKey]; ok && w.UserWatched {
			item.Watching = true
		}
	}
	if p.ciActions.autoWatchRepos != nil && p.ciActions.autoWatchRepos[repoKey] {
		item.AutoWatchRepo = true
		if isActiveCIStatus(item.Status) {
			item.Watching = true
		}
	}
	p.ciActions.mu.Unlock()
}

type ciResolveOutcome struct {
	runs       []CIRunItem
	hadError   bool
	anySuccess bool
}

func (p *Proxy) resolveCIRunsForSignals(ctx context.Context, cascadeID string, sig detectedCascadeCISignals, forceRefresh bool) []CIRunItem {
	return p.resolveCIRunsForSignalsWithStatus(ctx, cascadeID, sig, "", forceRefresh).runs
}

func (p *Proxy) resolveCIRunsForSignalsWithStatus(ctx context.Context, cascadeID string, sig detectedCascadeCISignals, cacheSigFP string, forceRefresh bool) ciResolveOutcome {
	if isGitHubActionsDisabled() {
		return ciResolveOutcome{}
	}
	now := p.ciNow()
	sigFP := cacheSigFP
	if sigFP == "" {
		sigFP = ciSignalsFingerprint(sig)
	}
	resultsByKey := make(map[string]CIRunItem)
	order := make([]string, 0, ciMaxRunsPerCascade)
	anyError := false
	anySuccess := false
	addRun := func(item CIRunItem) {
		ref := CIRunRef{Host: item.Host, Owner: item.Owner, Repo: item.Repo, RunID: item.RunID}
		k := ref.key()
		p.decorateCIRunWatchState(cascadeID, &item)
		if existing, exists := resultsByKey[k]; exists {
			if existing.AnchorMessageID != "" && item.AnchorMessageID == "" {
				item.AnchorMessageID = existing.AnchorMessageID
				item.AnchorStepIndex = existing.AnchorStepIndex
			}
			resultsByKey[k] = item
			return
		}
		resultsByKey[k] = item
		order = append(order, k)
	}

	// 1. Resolve explicit Actions run URLs / `gh run` / plain-text Run IDs first (concurrently when >1).
	if len(sig.ExplicitRefs) == 1 {
		if ctx.Err() == nil {
			item, err := p.fetchSingleCIRun(ctx, sig.ExplicitRefs[0], forceRefresh)
			if err != nil {
				anyError = true
			} else {
				anySuccess = true
				item.Source = "url"
				addRun(item)
			}
		} else {
			anyError = true
		}
	} else if len(sig.ExplicitRefs) > 1 {
		type explicitRes struct {
			item CIRunItem
			err  error
		}
		fetched := make([]explicitRes, len(sig.ExplicitRefs))
		var wg sync.WaitGroup
		for i, ref := range sig.ExplicitRefs {
			wg.Add(1)
			go func(idx int, r CIRunRef) {
				defer wg.Done()
				if ctx.Err() != nil {
					fetched[idx].err = ctx.Err()
					return
				}
				fetched[idx].item, fetched[idx].err = p.fetchSingleCIRun(ctx, r, forceRefresh)
			}(i, ref)
		}
		wg.Wait()
		for _, r := range fetched {
			if r.err != nil {
				anyError = true
				continue
			}
			anySuccess = true
			r.item.Source = "url"
			addRun(r.item)
		}
	}

	// 2. Auto-detect via workspace repo (push/tag command, gateway git push, or active HEAD CI).
	if sig.Owner != "" && sig.Repo != "" && len(order) < ciMaxRunsPerCascade {
		if ctx.Err() != nil {
			anyError = true
		} else {
			var rawRuns []ghWorkflowRunPayload
			if sig.HeadSHA != "" {
				if list, err := p.fetchRepoRecentWorkflowRuns(ctx, sig.Host, sig.Owner, sig.Repo, sig.HeadSHA, "", forceRefresh); err == nil {
					anySuccess = true
					rawRuns = list
				} else {
					anyError = true
				}
			}
			// If a push/tag targeted a specific ref (e.g. a tag) and head_sha query was empty, also check recent runs by branch/unfiltered.
			if len(rawRuns) == 0 && sig.HasPushOrCI && ctx.Err() == nil {
				branchFilter := ""
				if len(sig.PushRefs) > 0 {
					branchFilter = sig.PushRefs[0]
				} else if sig.Branch != "" {
					branchFilter = sig.Branch
				}
				if list, err := p.fetchRepoRecentWorkflowRuns(ctx, sig.Host, sig.Owner, sig.Repo, "", branchFilter, forceRefresh); err == nil {
					anySuccess = true
					rawRuns = list
				} else {
					anyError = true
				}
				if len(rawRuns) == 0 && branchFilter != "" && ctx.Err() == nil {
					if list, err := p.fetchRepoRecentWorkflowRuns(ctx, sig.Host, sig.Owner, sig.Repo, "", "", forceRefresh); err == nil {
						anySuccess = true
						rawRuns = list
					} else {
						anyError = true
					}
				}
			}

			// Filter candidates first (capped at remaining slots), then fetch /jobs concurrently.
			type jobCandidate struct {
				rr     ghWorkflowRunPayload
				ref    CIRunRef
				active bool
				jobs   ghWorkflowJobsPayload
			}
			remainingSlots := ciMaxRunsPerCascade - len(order)
			candidates := make([]jobCandidate, 0, remainingSlots)
			seenCand := make(map[string]bool, remainingSlots)
			for _, rr := range rawRuns {
				if len(candidates) >= remainingSlots {
					break
				}
				active := isActiveCIStatus(rr.Status)
				if !sig.HasPushOrCI {
					// Signal 4 (no push/tag/CI command in this chat): only surface actively running runs,
					// or runs that were recently watched/active in this chat within the grace window.
					if !active {
						ref := CIRunRef{Host: sig.Host, Owner: sig.Owner, Repo: sig.Repo, RunID: rr.ID}
						if !p.wasRecentlyActiveForCascade(cascadeID, ref.key(), now) {
							continue
						}
					}
				} else if !active && !sig.PushAt.IsZero() {
					// Filter out ancient runs older than the push window when matching push/tag signal.
					runCreated := parseTimestampBestEffort(firstNonEmpty(rr.RunStartedAt, rr.CreatedAt, rr.UpdatedAt))
					if !runCreated.IsZero() && runCreated.Before(sig.PushAt.Add(-2*time.Minute)) {
						continue
					}
				}
				ref := CIRunRef{Host: firstNonEmpty(sig.Host, "github.com"), Owner: sig.Owner, Repo: sig.Repo, RunID: rr.ID}
				rk := ref.key()
				if _, dup := resultsByKey[rk]; dup || seenCand[rk] {
					continue
				}
				seenCand[rk] = true
				candidates = append(candidates, jobCandidate{rr: rr, ref: ref, active: active})
			}

			if len(candidates) > 0 {
				var wg sync.WaitGroup
				for i := range candidates {
					wg.Add(1)
					go func(idx int) {
						defer wg.Done()
						c := &candidates[idx]
						if ctx.Err() != nil {
							return
						}
						jobsTTL := ciRunningCacheTTL
						if !c.active {
							jobsTTL = ciCompletedCacheTTL
						}
						base := p.githubAPIBase(c.ref.normalizedHost())
						jobsURL := fmt.Sprintf("%s/repos/%s/%s/actions/runs/%d/jobs?per_page=100", base, url.PathEscape(c.ref.Owner), url.PathEscape(c.ref.Repo), c.rr.ID)
						if jobsBody, jErr := p.fetchGitHubJSONWithETag(ctx, jobsURL, c.ref.normalizedHost(), jobsTTL, forceRefresh); jErr == nil {
							_ = json.Unmarshal(jobsBody, &c.jobs)
						}
					}(i)
				}
				wg.Wait()

				for i := range candidates {
					c := &candidates[i]
					item := buildCIRunItem(c.ref.normalizedHost(), c.ref.Owner, c.ref.Repo, c.rr, &c.jobs)
					if sig.HasPushOrCI {
						item.Source = firstNonEmpty(sig.PushSource, "command")
						if pe, matched := matchPushEventForCIRun(&item, sig.PushEvents); matched {
							item.AnchorMessageID = pe.AnchorMessageID
							item.AnchorStepIndex = cloneIntPtr(pe.AnchorStepIndex)
						}
					} else {
						item.Source = "workspace_active"
					}
					addRun(item)
				}
			}
		}
	}

	out := make([]CIRunItem, 0, len(order))
	for _, k := range order {
		out = append(out, resultsByKey[k])
	}
	// Active runs first, then newest RunID first.
	sort.SliceStable(out, func(i, j int) bool {
		ai := isActiveCIStatus(out[i].Status)
		aj := isActiveCIStatus(out[j].Status)
		if ai != aj {
			return ai
		}
		return out[i].RunID > out[j].RunID
	})
	if len(out) > ciMaxRunsPerCascade {
		out = out[:ciMaxRunsPerCascade]
	}

	// Only overwrite cascade cache when we found runs OR GitHub definitively responded without errors.
	// On transient timeout/network/API errors with empty results, preserve any existing cached cards
	// and avoid stamping a fresh empty cache entry that would block prompt recovery.
	if len(out) > 0 || !anyError {
		p.storeCascadeCIRuns(cascadeID, out, sigFP, now)
	}
	return ciResolveOutcome{
		runs:       out,
		hadError:   anyError,
		anySuccess: anySuccess,
	}
}

func (p *Proxy) wasRecentlyActiveForCascade(cascadeID, refKey string, now time.Time) bool {
	p.ciActions.mu.Lock()
	defer p.ciActions.mu.Unlock()
	if p.ciActions.watches == nil {
		return false
	}
	w, ok := p.ciActions.watches[refKey+"|"+cascadeID]
	if !ok {
		return false
	}
	if w.UserWatched {
		return true
	}
	if !w.TerminalAt.IsZero() && now.Sub(w.TerminalAt) <= ciWorkspaceCompletedGrace {
		return true
	}
	return isActiveCIStatus(w.LastStatus)
}

func (p *Proxy) storeCascadeCIRuns(cascadeID string, runs []CIRunItem, sigFP string, now time.Time) {
	if cascadeID == "" {
		return
	}
	needWatcher := false
	p.ciActions.mu.Lock()
	if p.ciActions.cascadeCache == nil {
		p.ciActions.cascadeCache = make(map[string]ciCascadeRunsCacheEntry)
	}
	if len(p.ciActions.cascadeCache) >= ciMaxCacheEntries {
		for k, v := range p.ciActions.cascadeCache {
			if now.Sub(v.FetchedAt) > 15*time.Minute {
				delete(p.ciActions.cascadeCache, k)
			}
		}
		if len(p.ciActions.cascadeCache) >= ciMaxCacheEntries {
			for k := range p.ciActions.cascadeCache {
				delete(p.ciActions.cascadeCache, k)
				if len(p.ciActions.cascadeCache) <= ciMaxCacheEntries/2 {
					break
				}
			}
		}
	}
	// Preserve previously resolved timeline anchors when refreshing runs in the same cascade,
	// so runner start latency or re-polls never shift an already-placed CI card.
	if prev, ok := p.ciActions.cascadeCache[cascadeID]; ok && len(prev.Runs) > 0 {
		prevAnchors := make(map[string]CIRunItem, len(prev.Runs))
		for _, pr := range prev.Runs {
			if pr.AnchorMessageID != "" || pr.AnchorStepIndex != nil {
				pk := (CIRunRef{Host: pr.Host, Owner: pr.Owner, Repo: pr.Repo, RunID: pr.RunID}).key()
				prevAnchors[pk] = pr
			}
		}
		for i := range runs {
			if runs[i].AnchorMessageID != "" || runs[i].AnchorStepIndex != nil {
				continue
			}
			rk := (CIRunRef{Host: runs[i].Host, Owner: runs[i].Owner, Repo: runs[i].Repo, RunID: runs[i].RunID}).key()
			if pr, exists := prevAnchors[rk]; exists {
				runs[i].AnchorMessageID = pr.AnchorMessageID
				runs[i].AnchorStepIndex = cloneIntPtr(pr.AnchorStepIndex)
			}
		}
	}
	p.ciActions.cascadeCache[cascadeID] = ciCascadeRunsCacheEntry{
		Runs:      cloneCIRunItems(runs),
		SignalFP:  sigFP,
		FetchedAt: now,
	}
	if p.ciActions.watches == nil {
		p.ciActions.watches = make(map[string]*ciWatchEntry)
	}
	for i := range runs {
		r := &runs[i]
		ref := CIRunRef{Host: r.Host, Owner: r.Owner, Repo: r.Repo, RunID: r.RunID}
		wKey := ref.key() + "|" + cascadeID
		repoKey := ciRepoKey(r.Host, r.Owner, r.Repo)
		autoWatch := p.ciActions.autoWatchRepos != nil && p.ciActions.autoWatchRepos[repoKey]
		if isActiveCIStatus(r.Status) {
			needWatcher = true
			if existing, ok := p.ciActions.watches[wKey]; ok {
				existing.LastStatus = r.Status
				if autoWatch {
					existing.UserWatched = true
				}
			} else if len(p.ciActions.watches) < ciMaxWatches*2 {
				p.ciActions.watches[wKey] = &ciWatchEntry{
					Ref:             ref,
					CascadeID:       cascadeID,
					CreatedAt:       now,
					UserWatched:     autoWatch,
					LastStatus:      r.Status,
					LastFingerprint: ciRunFingerprint(*r),
				}
			}
		} else if existing, ok := p.ciActions.watches[wKey]; ok && existing.TerminalAt.IsZero() {
			existing.TerminalAt = now
			existing.LastStatus = r.Status
		}
	}
	p.ciActions.mu.Unlock()

	if needWatcher {
		p.ensureCIWatcherLoop()
	}
}

func (p *Proxy) hydrateCISignalsRepoFallback(ctx context.Context, cascadeID string, sig *detectedCascadeCISignals) {
	if p == nil || cascadeID == "" || sig == nil || sig.Owner != "" {
		return
	}
	if !sig.HasPushOrCI && len(sig.PendingRunIDs) == 0 {
		return
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return
	}
	repoRoot, err := p.resolveCascadeRepo(ctx, cascadeID, port, token)
	if err != nil || repoRoot == "" {
		return
	}
	if h, o, repo, br, sha, ok := p.resolveRepoMetaFast(repoRoot); ok {
		sig.RepoRoot = repoRoot
		sig.Host = h
		sig.Owner = o
		sig.Repo = repo
		sig.Branch = br
		sig.HeadSHA = sha
		materializePendingCIRunIDs(sig)
	}
}

func (p *Proxy) scheduleCIRetryProbe(cid, sigFP string, sig detectedCascadeCISignals, defaultDelays []time.Duration, allowWhenBackgrounded bool) {
	if p == nil || cid == "" || isGitHubActionsDisabled() {
		return
	}
	now := p.ciNow()
	retryKey := cid + "|" + sigFP
	p.ciActions.mu.Lock()
	if p.ciActions.retryProbes == nil {
		p.ciActions.retryProbes = make(map[string]time.Time)
	}
	if len(p.ciActions.retryProbes) >= ciMaxCacheEntries {
		for k, ts := range p.ciActions.retryProbes {
			if now.Sub(ts) > ciRetryDedupTTL {
				delete(p.ciActions.retryProbes, k)
			}
		}
		if len(p.ciActions.retryProbes) >= ciMaxCacheEntries {
			for k := range p.ciActions.retryProbes {
				delete(p.ciActions.retryProbes, k)
				if len(p.ciActions.retryProbes) <= ciMaxCacheEntries/2 {
					break
				}
			}
		}
	}
	if prev, ok := p.ciActions.retryProbes[retryKey]; ok && now.Sub(prev) < ciRetryDedupTTL {
		p.ciActions.mu.Unlock()
		return
	}
	p.ciActions.retryProbes[retryKey] = now
	p.ciActions.mu.Unlock()

	delays := p.ciRetryDelays(defaultDelays)
	if len(delays) == 0 {
		return
	}
	safeGo("ci.retryProbe", func() {
		for _, delay := range delays {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-p.queueStopCh:
				timer.Stop()
				return
			}

			// Stop early if another path already populated runs or a newer signal superseded this retry.
			p.ciActions.mu.Lock()
			if ce, ok := p.ciActions.cascadeCache[cid]; ok {
				if len(ce.Runs) > 0 || (ce.SignalFP != "" && ce.SignalFP != sigFP) {
					p.ciActions.mu.Unlock()
					return
				}
			}
			p.ciActions.mu.Unlock()

			if !allowWhenBackgrounded && !p.hasStreamSubscribers(cid) {
				return
			}

			ctx, cancel := context.WithTimeout(context.Background(), ciAsyncWarmTimeout)
			probeSig := sig
			p.hydrateCISignalsRepoFallback(ctx, cid, &probeSig)
			res := p.resolveCIRunsForSignalsWithStatus(ctx, cid, probeSig, sigFP, true)
			cancel()

			if len(res.runs) > 0 {
				p.ciActions.mu.Lock()
				delete(p.ciActions.errorBackoff, cid)
				p.ciActions.mu.Unlock()
				p.notifyStreamTouch(cid)
				if anyActiveCIRuns(res.runs) {
					p.ensureCIWatcherLoop()
				}
				return
			}
		}
	})
}

// cachedCIRunsForCascade returns currently cached CI runs synchronously (zero latency)
// and triggers an asynchronous background refresh when signals exist and cache is stale or signals changed.
func (p *Proxy) cachedCIRunsForCascade(details *TrajectoryDetails) []CIRunItem {
	if p == nil || details == nil || details.CascadeID == "" || isGitHubActionsDisabled() {
		return nil
	}
	cid := details.CascadeID
	sig := p.detectCascadeCISignals(details)
	hasAnyProbe := len(sig.ExplicitRefs) > 0 || len(sig.PendingRunIDs) > 0 || sig.HasPushOrCI || (sig.Owner != "" && sig.Repo != "")
	sigFP := ciSignalsFingerprint(sig)

	now := p.ciNow()
	p.ciActions.mu.Lock()
	entry, hasCache := p.ciActions.cascadeCache[cid]
	var cached []CIRunItem
	if hasCache {
		cached = cloneCIRunItems(entry.Runs)
	}
	ttl := ciWorkspaceProbeCacheTTL
	if anyActiveCIRuns(cached) {
		ttl = ciRunningCacheTTL
	} else if len(sig.ExplicitRefs) > 0 || len(sig.PendingRunIDs) > 0 || sig.HasPushOrCI {
		ttl = 15 * time.Second
	}
	signalChanged := !hasCache || entry.SignalFP != sigFP
	stale := signalChanged || now.Sub(entry.FetchedAt) >= ttl
	inErrBackoff := false
	if p.ciActions.errorBackoff != nil {
		if eb, ok := p.ciActions.errorBackoff[cid]; ok && now.Before(eb.until) && eb.sigFP == sigFP {
			inErrBackoff = true
		}
	}

	if hasAnyProbe && stale && !inErrBackoff {
		if p.ciActions.inflightCascade == nil {
			p.ciActions.inflightCascade = make(map[string]*ciInflightEntry)
		}
		if inf, ok := p.ciActions.inflightCascade[cid]; ok && now.Sub(inf.startedAt) < 15*time.Second {
			// If a newer signal arrived while a previous probe is inflight (e.g. `gh run watch <id>`
			// appeared seconds after `git push`), queue it so the running goroutine drains it immediately.
			if sigFP != inf.sigFP && (inf.pending == nil || inf.pending.sigFP != sigFP) {
				inf.pending = &ciPendingWarm{sig: sig, sigFP: sigFP}
			}
			p.ciActions.mu.Unlock()
		} else {
			p.ciActions.inflightCascade[cid] = &ciInflightEntry{
				startedAt: now,
				sigFP:     sigFP,
			}
			p.ciActions.mu.Unlock()

			initSig := sig
			initSigFP := sigFP
			initForce := signalChanged && hasCache
			safeGo("ci.asyncWarmCascade", func() {
				curSig := initSig
				curSigFP := initSigFP
				curForce := initForce
				defer func() {
					p.ciActions.mu.Lock()
					delete(p.ciActions.inflightCascade, cid)
					p.ciActions.mu.Unlock()
				}()

				for iter := 0; iter < 3; iter++ {
					p.ciActions.mu.Lock()
					prevRuns := cloneCIRunItems(p.ciActions.cascadeCache[cid].Runs)
					p.ciActions.mu.Unlock()
					prevFP := ciRunsSliceFingerprint(prevRuns)

					ctx, cancel := context.WithTimeout(context.Background(), ciAsyncWarmTimeout)
					probeSig := curSig
					p.hydrateCISignalsRepoFallback(ctx, cid, &probeSig)
					res := p.resolveCIRunsForSignalsWithStatus(ctx, cid, probeSig, curSigFP, curForce)
					cancel()

					if len(res.runs) > 0 || !res.hadError {
						p.ciActions.mu.Lock()
						delete(p.ciActions.errorBackoff, cid)
						p.ciActions.mu.Unlock()
						if ciRunsSliceFingerprint(res.runs) != prevFP {
							p.notifyStreamTouch(cid)
						}
					} else {
						p.ciActions.mu.Lock()
						if p.ciActions.errorBackoff == nil {
							p.ciActions.errorBackoff = make(map[string]ciErrorBackoffEntry)
						}
						if len(p.ciActions.errorBackoff) >= ciMaxCacheEntries {
							nowB := p.ciNow()
							for k, v := range p.ciActions.errorBackoff {
								if nowB.After(v.until) {
									delete(p.ciActions.errorBackoff, k)
								}
							}
							if len(p.ciActions.errorBackoff) >= ciMaxCacheEntries {
								for k := range p.ciActions.errorBackoff {
									delete(p.ciActions.errorBackoff, k)
									if len(p.ciActions.errorBackoff) <= ciMaxCacheEntries/2 {
										break
									}
								}
							}
						}
						p.ciActions.errorBackoff[cid] = ciErrorBackoffEntry{
							until: p.ciNow().Add(4 * time.Second),
							sigFP: curSigFP,
						}
						p.ciActions.mu.Unlock()
					}

					// Check if a newer signal arrived while we were probing.
					p.ciActions.mu.Lock()
					var next *ciPendingWarm
					if inf := p.ciActions.inflightCascade[cid]; inf != nil && inf.pending != nil {
						next = inf.pending
						inf.pending = nil
						inf.sigFP = next.sigFP
						inf.startedAt = p.ciNow()
					}
					p.ciActions.mu.Unlock()
					if next != nil {
						curSig = next.sig
						curSigFP = next.sigFP
						curForce = true
						continue
					}

					// If probe returned empty, break the idle-stream deadlock with bounded staggered retries
					// when a recent push/CI command, explicit Run ID, or transient API error occurred.
					if len(res.runs) == 0 {
						nowAfter := p.ciNow()
						hasExplicit := len(curSig.ExplicitRefs) > 0 || len(curSig.PendingRunIDs) > 0
						recentPush := curSig.HasPushOrCI && (curSig.PushAt.IsZero() || nowAfter.Sub(curSig.PushAt) <= ciPostPushRetryWindow)
						if hasExplicit || recentPush {
							allowBG := !curSig.PushAt.IsZero() || hasExplicit
							p.scheduleCIRetryProbe(cid, curSigFP, curSig, ciDefaultPostSignalRetryDelays, allowBG)
						} else if res.hadError && p.hasStreamSubscribers(cid) {
							p.scheduleCIRetryProbe(cid, curSigFP, curSig, ciDefaultErrorRetryDelays, false)
						}
					}
					return
				}
			})
		}
	} else {
		p.ciActions.mu.Unlock()
	}

	// Re-apply latest watching flag in case user toggled watch since cache entry was stored,
	// and ensure every card has a deterministic conversation timeline anchor.
	for i := range cached {
		p.decorateCIRunWatchState(cid, &cached[i])
	}
	resolveCIRunTimelineAnchors(details, &sig, cached)
	return cached
}

func effectiveMessageStepIndexPtr(m *CascadeMessageItem) *int {
	if m == nil {
		return nil
	}
	if m.StepIndex != nil {
		v := *m.StepIndex
		return &v
	}
	bestToolStep := -1
	for i := range m.ToolDetails {
		if m.ToolDetails[i].StepIndex > bestToolStep {
			bestToolStep = m.ToolDetails[i].StepIndex
		}
	}
	if bestToolStep >= 0 {
		return &bestToolStep
	}
	if m.StepPlan != nil && m.StepPlan.AnchorStepIndex >= 0 {
		v := m.StepPlan.AnchorStepIndex
		return &v
	}
	return nil
}

func messageTimelineTimestamp(m *CascadeMessageItem) time.Time {
	if m == nil {
		return time.Time{}
	}
	if m.Type == "tools" {
		return parseTimestampBestEffort(firstNonEmpty(m.StartedAt, m.Timestamp))
	}
	return parseTimestampBestEffort(firstNonEmpty(m.Timestamp, m.StartedAt))
}

func matchPushEventForCIRun(run *CIRunItem, events []ciPushCommandEvent) (ciPushCommandEvent, bool) {
	if run == nil || len(events) == 0 {
		return ciPushCommandEvent{}, false
	}
	runTime := parseTimestampBestEffort(firstNonEmpty(run.StartedAt, run.UpdatedAt))
	branch := strings.TrimSpace(run.HeadBranch)
	bestIdx := -1
	bestScore := int64(1 << 62)
	for i, ev := range events {
		refMatched := false
		if branch != "" {
			for _, r := range ev.Refs {
				if strings.EqualFold(strings.TrimSpace(r), branch) {
					refMatched = true
					break
				}
			}
		}
		if !runTime.IsZero() && !ev.Timestamp.IsZero() {
			delta := runTime.Sub(ev.Timestamp)
			// Allow up to 20s local/GitHub clock skew before push and up to 3m queue delay after push.
			if delta < -20*time.Second || delta > 3*time.Minute {
				continue
			}
			absSec := int64(delta.Abs().Seconds())
			score := absSec
			if !refMatched {
				score += 1000
			}
			if score < bestScore {
				bestScore = score
				bestIdx = i
			}
		} else if refMatched && bestIdx < 0 {
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		return events[bestIdx], true
	}
	return ciPushCommandEvent{}, false
}

// resolveCIRunTimelineAnchors maps each CIRunItem onto a stable anchor message/step in
// details.AllMessages using (1) explicit URL/command anchor, (2) matching push command event,
// or (3) chronological startedAt timestamp placement so newer turns render below earlier CI cards.
func resolveCIRunTimelineAnchors(details *TrajectoryDetails, sig *detectedCascadeCISignals, runs []CIRunItem) {
	if details == nil || len(details.AllMessages) == 0 || len(runs) == 0 {
		return
	}
	msgByID := make(map[string]*CascadeMessageItem, len(details.AllMessages))
	msgTimes := make([]time.Time, len(details.AllMessages))
	msgSteps := make([]*int, len(details.AllMessages))
	for i := range details.AllMessages {
		m := &details.AllMessages[i]
		if m.ID != "" {
			msgByID[m.ID] = m
		}
		msgTimes[i] = messageTimelineTimestamp(m)
		msgSteps[i] = effectiveMessageStepIndexPtr(m)
	}

	resolveByStep := func(targetStep int) (*CascadeMessageItem, *int) {
		// Exact match against message StepIndex or ToolDetails stepIndex first.
		for i := range details.AllMessages {
			m := &details.AllMessages[i]
			if m.StepIndex != nil && *m.StepIndex == targetStep {
				return m, msgSteps[i]
			}
			for j := range m.ToolDetails {
				if m.ToolDetails[j].StepIndex == targetStep {
					return m, msgSteps[i]
				}
			}
		}
		// Otherwise pick the latest message at or before targetStep.
		for i := len(details.AllMessages) - 1; i >= 0; i-- {
			if msgSteps[i] != nil && *msgSteps[i] <= targetStep {
				return &details.AllMessages[i], msgSteps[i]
			}
		}
		return nil, nil
	}

	for i := range runs {
		r := &runs[i]
		// 1. Existing AnchorMessageID present in conversation.
		if r.AnchorMessageID != "" {
			if m, ok := msgByID[r.AnchorMessageID]; ok {
				if r.AnchorStepIndex == nil {
					r.AnchorStepIndex = cloneIntPtr(effectiveMessageStepIndexPtr(m))
				}
				continue
			}
		}
		// 2. Existing AnchorStepIndex resolved onto a conversation message.
		if r.AnchorStepIndex != nil {
			if m, stepPtr := resolveByStep(*r.AnchorStepIndex); m != nil {
				r.AnchorMessageID = m.ID
				if stepPtr != nil {
					r.AnchorStepIndex = cloneIntPtr(stepPtr)
				}
				continue
			}
		}
		// 3. Causal push command event match (immune to minor Mac/GitHub clock skew).
		if sig != nil && len(sig.PushEvents) > 0 && r.Source == "command" {
			if pe, matched := matchPushEventForCIRun(r, sig.PushEvents); matched {
				if pe.AnchorMessageID != "" {
					if m, ok := msgByID[pe.AnchorMessageID]; ok {
						r.AnchorMessageID = m.ID
						if pe.AnchorStepIndex != nil {
							r.AnchorStepIndex = cloneIntPtr(pe.AnchorStepIndex)
						} else {
							r.AnchorStepIndex = cloneIntPtr(effectiveMessageStepIndexPtr(m))
						}
						continue
					}
				}
				if pe.AnchorStepIndex != nil {
					if m, stepPtr := resolveByStep(*pe.AnchorStepIndex); m != nil {
						r.AnchorMessageID = m.ID
						if stepPtr != nil {
							r.AnchorStepIndex = cloneIntPtr(stepPtr)
						}
						continue
					}
				}
			}
		}
		// 4. Chronological timestamp match (last message with timestamp <= run.StartedAt).
		runTime := parseTimestampBestEffort(firstNonEmpty(r.StartedAt, r.UpdatedAt))
		if runTime.IsZero() {
			continue
		}
		matchedIdx := -1
		for idx, mt := range msgTimes {
			if !mt.IsZero() && !mt.After(runTime) {
				matchedIdx = idx
			}
		}
		if matchedIdx >= 0 {
			r.AnchorMessageID = details.AllMessages[matchedIdx].ID
			r.AnchorStepIndex = cloneIntPtr(msgSteps[matchedIdx])
		}
	}
}

// ciRunsSignature returns a fast, allocation-light fingerprint of the currently cached CI runs
// and watch flags for cascadeID so cascadeStreamSlot breaks out of its unchanged-trajectory fast
// path whenever CI step progress or watch state changes while a conversation is idle.
func (p *Proxy) ciRunsSignature(cascadeID string) string {
	if p == nil || cascadeID == "" || isGitHubActionsDisabled() {
		return ""
	}
	p.ciActions.mu.Lock()
	entry, ok := p.ciActions.cascadeCache[cascadeID]
	if !ok || len(entry.Runs) == 0 {
		p.ciActions.mu.Unlock()
		return ""
	}
	runs := cloneCIRunItems(entry.Runs)
	p.ciActions.mu.Unlock()

	for i := range runs {
		p.decorateCIRunWatchState(cascadeID, &runs[i])
	}
	return ciRunsSliceFingerprint(runs)
}

// ---------------------------------------------------------------------------
// Background Watcher Loop (Live Stream Step Push + Terminal Notifications)
// ---------------------------------------------------------------------------

func (p *Proxy) hasStreamSubscribers(cascadeID string) bool {
	if p == nil || cascadeID == "" {
		return false
	}
	p.streamListenersMu.Lock()
	defer p.streamListenersMu.Unlock()
	return len(p.streamListeners[cascadeID]) > 0
}

func (p *Proxy) ensureCIWatcherLoop() {
	if p == nil || isGitHubActionsDisabled() {
		return
	}
	p.ciActions.mu.Lock()
	if p.ciActions.watcherRunning {
		p.ciActions.mu.Unlock()
		return
	}
	p.ciActions.watcherRunning = true
	p.ciActions.mu.Unlock()

	safeGo("ci.watcherLoop", func() {
		defer func() {
			p.ciActions.mu.Lock()
			p.ciActions.watcherRunning = false
			p.ciActions.mu.Unlock()
		}()
		ticker := time.NewTicker(ciPollInterval)
		defer ticker.Stop()
		idleTicks := 0

		for {
			select {
			case <-p.queueStopCh:
				return
			case <-ticker.C:
				activeCount := p.pollWatchedCIRunsOnce(context.Background())
				if activeCount == 0 {
					idleTicks++
					if idleTicks >= 6 {
						return
					}
				} else {
					idleTicks = 0
				}
			}
		}
	})
}

func (p *Proxy) pollWatchedCIRunsOnce(parentCtx context.Context) int {
	now := p.ciNow()
	type pollTarget struct {
		wKey        string
		ref         CIRunRef
		cascadeID   string
		userWatched bool
		prevFP      string
		prevStatus  string
		notifiedAtt int
	}

	var targets []pollTarget
	p.ciActions.mu.Lock()
	for k, w := range p.ciActions.watches {
		if now.Sub(w.CreatedAt) > ciWatchMaxLifetime {
			delete(p.ciActions.watches, k)
			continue
		}
		if !isActiveCIStatus(w.LastStatus) {
			if !w.TerminalAt.IsZero() && now.Sub(w.TerminalAt) > ciWorkspaceCompletedGrace {
				delete(p.ciActions.watches, k)
			}
			continue
		}
		// Only poll when user explicitly enabled notifications OR a client is actively viewing the chat.
		if !w.UserWatched && !p.hasStreamSubscribers(w.CascadeID) {
			continue
		}
		targets = append(targets, pollTarget{
			wKey:        k,
			ref:         w.Ref,
			cascadeID:   w.CascadeID,
			userWatched: w.UserWatched,
			prevFP:      w.LastFingerprint,
			prevStatus:  w.LastStatus,
			notifiedAtt: w.NotifiedAttempt,
		})
	}
	p.ciActions.mu.Unlock()

	activeRemaining := 0
	for _, tgt := range targets {
		ctx, cancel := context.WithTimeout(parentCtx, 6*time.Second)
		run, err := p.fetchSingleCIRun(ctx, tgt.ref, true)
		cancel()
		if err != nil {
			activeRemaining++
			continue
		}
		p.decorateCIRunWatchState(tgt.cascadeID, &run)
		newFP := ciRunFingerprint(run)
		stillActive := isActiveCIStatus(run.Status)
		if stillActive {
			activeRemaining++
		}

		shouldNotify := false
		p.ciActions.mu.Lock()
		if w, ok := p.ciActions.watches[tgt.wKey]; ok {
			w.LastStatus = run.Status
			w.LastFingerprint = newFP
			if !stillActive {
				if w.TerminalAt.IsZero() {
					w.TerminalAt = now
				}
				att := run.RunAttempt
				if att <= 0 {
					att = 1
				}
				if w.UserWatched && w.NotifiedAttempt < att {
					w.NotifiedAttempt = att
					w.UserWatched = false
					shouldNotify = true
				}
			}
		}
		// Patch this run inside the cascade's cached slice so WebSocket stream immediately sees it.
		if p.ciActions.cascadeCache != nil {
			if ce, ok := p.ciActions.cascadeCache[tgt.cascadeID]; ok {
				updated := false
				for idx := range ce.Runs {
					if ce.Runs[idx].RunID == run.RunID && strings.EqualFold(ce.Runs[idx].Owner, run.Owner) && strings.EqualFold(ce.Runs[idx].Repo, run.Repo) {
						run.Source = ce.Runs[idx].Source
						run.AnchorMessageID = ce.Runs[idx].AnchorMessageID
						run.AnchorStepIndex = ce.Runs[idx].AnchorStepIndex
						ce.Runs[idx] = cloneCIRunItem(run)
						updated = true
						break
					}
				}
				if updated {
					ce.FetchedAt = now
					p.ciActions.cascadeCache[tgt.cascadeID] = ce
				}
			}
		}
		p.ciActions.mu.Unlock()

		if newFP != tgt.prevFP {
			p.notifyStreamTouch(tgt.cascadeID)
		}
		if shouldNotify {
			p.dispatchCIRunNotification(tgt.cascadeID, run)
		}
	}
	return activeRemaining
}

func (p *Proxy) dispatchCIRunNotification(cascadeID string, run CIRunItem) {
	if p == nil {
		return
	}
	att := run.RunAttempt
	if att <= 0 {
		att = 1
	}
	dedupKey := fmt.Sprintf("ci:%s:%d:%d:%s", ciRepoKey(run.Host, run.Owner, run.Repo), run.RunID, att, run.Conclusion)
	now := p.ciNow()
	p.ciActions.mu.Lock()
	if p.ciActions.notifiedKeys == nil {
		p.ciActions.notifiedKeys = make(map[string]time.Time)
	}
	if prev, ok := p.ciActions.notifiedKeys[dedupKey]; ok && now.Sub(prev) < 2*time.Hour {
		p.ciActions.mu.Unlock()
		return
	}
	p.ciActions.notifiedKeys[dedupKey] = now
	if len(p.ciActions.notifiedKeys) > ciMaxCacheEntries {
		for k, ts := range p.ciActions.notifiedKeys {
			if now.Sub(ts) > 2*time.Hour {
				delete(p.ciActions.notifiedKeys, k)
			}
		}
		if len(p.ciActions.notifiedKeys) > ciMaxCacheEntries {
			for k := range p.ciActions.notifiedKeys {
				if k == dedupKey {
					continue
				}
				delete(p.ciActions.notifiedKeys, k)
				if len(p.ciActions.notifiedKeys) <= ciMaxCacheEntries/2 {
					break
				}
			}
		}
	}
	p.ciActions.mu.Unlock()

	if sink, ok := p.NotificationSink().(CIRunAlertSink); ok && sink != nil {
		slog.Info("[CI] Dispatching CI run completion notification",
			"repo", run.Owner+"/"+run.Repo,
			"run_id", run.RunID,
			"workflow", run.WorkflowName,
			"conclusion", run.Conclusion,
			"cascade", shortCascadeID(cascadeID),
		)
		sink.OnCIRunCompleted(cascadeID, run)
	}
}

// ---------------------------------------------------------------------------
// HTTP Handlers: /gateway/github/actions/runs & /gateway/github/actions/watch
// ---------------------------------------------------------------------------

// HandleGitHubActionsRuns serves POST /gateway/github/actions/runs.
// Supports fetching/refreshing by cascadeId (auto-detection) and/or explicit GitHub Actions run URLs/refs.
func (p *Proxy) HandleGitHubActionsRuns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID string     `json:"cascadeId"`
		URLs      []string   `json:"urls"`
		Refs      []CIRunRef `json:"refs"`
		Refresh   bool       `json:"refresh"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if isGitHubActionsDisabled() {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"runs": []CIRunItem{}})
		return
	}

	cid := strings.TrimSpace(req.CascadeID)
	if cid != "" && !cascadeIDRe.MatchString(cid) {
		writeRPCError(w, http.StatusBadRequest, "invalid cascadeId")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var sig detectedCascadeCISignals
	seenRefIdx := make(map[string]int)

	// Add explicit refs / URLs from request body (bounded to prevent outbound request amplification).
	for _, ref := range req.Refs {
		if len(sig.ExplicitRefs) >= ciMaxExplicitRefsPerRequest {
			break
		}
		ref.Host = ref.normalizedHost()
		ref.Owner = strings.TrimSpace(ref.Owner)
		ref.Repo = strings.TrimSpace(ref.Repo)
		if isValidCIRunRef(ref) {
			k := ref.key()
			if _, exists := seenRefIdx[k]; !exists {
				seenRefIdx[k] = len(sig.ExplicitRefs)
				sig.ExplicitRefs = append(sig.ExplicitRefs, ref)
			}
		}
	}
	for _, rawURL := range req.URLs {
		if len(sig.ExplicitRefs) >= ciMaxExplicitRefsPerRequest {
			break
		}
		if ref, ok := ParseGitHubActionsRunURL(rawURL); ok {
			k := ref.key()
			if _, exists := seenRefIdx[k]; !exists {
				seenRefIdx[k] = len(sig.ExplicitRefs)
				sig.ExplicitRefs = append(sig.ExplicitRefs, ref)
			}
		}
	}

	// If cascadeId is provided, enrich with conversation signals & workspace GitHub repo.
	var loadedDetails *TrajectoryDetails
	if cid != "" {
		port, token := p.ActiveUpstream()
		if port > 0 {
			if rawResp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, cid, port, token, 5*time.Second); err == nil && rawResp != nil {
				details := p.ParseTrajectoryDetailsCached(rawResp)
				if details.CascadeID == "" {
					details.CascadeID = cid
				}
				loadedDetails = &details
				convSig := p.detectCascadeCISignals(loadedDetails)
				for _, ref := range convSig.ExplicitRefs {
					k := ref.key()
					if idx, exists := seenRefIdx[k]; exists {
						if sig.ExplicitRefs[idx].AnchorMessageID == "" && ref.AnchorMessageID != "" {
							sig.ExplicitRefs[idx].AnchorMessageID = ref.AnchorMessageID
						}
						if sig.ExplicitRefs[idx].AnchorStepIndex == nil && ref.AnchorStepIndex != nil {
							sig.ExplicitRefs[idx].AnchorStepIndex = cloneIntPtr(ref.AnchorStepIndex)
						}
					} else {
						seenRefIdx[k] = len(sig.ExplicitRefs)
						sig.ExplicitRefs = append(sig.ExplicitRefs, ref)
					}
				}
				sig.PendingRunIDs = append(sig.PendingRunIDs, convSig.PendingRunIDs...)
				sig.PushEvents = append(sig.PushEvents, convSig.PushEvents...)
				sig.HasPushOrCI = sig.HasPushOrCI || convSig.HasPushOrCI
				if sig.PushSource == "" {
					sig.PushSource = convSig.PushSource
				}
				if convSig.PushAt.After(sig.PushAt) {
					sig.PushAt = convSig.PushAt
				}
				sig.PushRefs = append(sig.PushRefs, convSig.PushRefs...)
				if sig.Owner == "" && convSig.Owner != "" {
					sig.RepoRoot = convSig.RepoRoot
					sig.Host = convSig.Host
					sig.Owner = convSig.Owner
					sig.Repo = convSig.Repo
					sig.Branch = convSig.Branch
					sig.HeadSHA = convSig.HeadSHA
				}
			}
			// Fallback repo lookup directly via resolveCascadeRepo if trajectory didn't carry workspace URI.
			if sig.Owner == "" {
				if repoRoot, err := p.resolveCascadeRepo(ctx, cid, port, token); err == nil && repoRoot != "" {
					if h, o, repo, br, sha, ok := p.resolveRepoMetaFast(repoRoot); ok {
						sig.RepoRoot = repoRoot
						sig.Host = h
						sig.Owner = o
						sig.Repo = repo
						sig.Branch = br
						sig.HeadSHA = sha
					}
				}
			}
			materializePendingCIRunIDs(&sig)
		}
	}

	if len(sig.ExplicitRefs) == 0 && sig.Owner == "" {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"runs": []CIRunItem{}})
		return
	}

	res := p.resolveCIRunsForSignalsWithStatus(ctx, cid, sig, "", req.Refresh)
	runs := res.runs
	if len(runs) == 0 && res.hadError && cid != "" {
		p.ciActions.mu.Lock()
		if ce, ok := p.ciActions.cascadeCache[cid]; ok && len(ce.Runs) > 0 {
			runs = cloneCIRunItems(ce.Runs)
		}
		p.ciActions.mu.Unlock()
	}
	resolveCIRunTimelineAnchors(loadedDetails, &sig, runs)
	if cid != "" && req.Refresh && (len(runs) > 0 || !res.hadError) {
		p.notifyStreamTouch(cid)
	}
	if runs == nil {
		runs = []CIRunItem{}
	}
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{"runs": runs})
}

// HandleGitHubActionsWatch serves POST /gateway/github/actions/watch to toggle
// per-run completion notifications and optional per-repo auto-watch preference.
func (p *Proxy) HandleGitHubActionsWatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Block scoped guest shares from mutating server-side notification watches.
	if _, isGuest := auth.GuestShareFromContext(r.Context()); isGuest {
		writeRPCError(w, http.StatusForbidden, "forbidden: guest share cannot modify CI notification watches")
		return
	}
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		if dev.Platform == "guest" || strings.HasPrefix(dev.DeviceID, auth.GuestDevicePrefix) {
			writeRPCError(w, http.StatusForbidden, "forbidden: guest share cannot modify CI notification watches")
			return
		}
	}

	var req struct {
		Host          string `json:"host"`
		Owner         string `json:"owner"`
		Repo          string `json:"repo"`
		RunID         int64  `json:"runId"`
		CascadeID     string `json:"cascadeId"`
		Enabled       *bool  `json:"enabled"`
		AutoWatchRepo *bool  `json:"autoWatchRepo"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	cid := strings.TrimSpace(req.CascadeID)
	if cid != "" && !cascadeIDRe.MatchString(cid) {
		writeRPCError(w, http.StatusBadRequest, "invalid cascadeId")
		return
	}
	host := strings.ToLower(strings.TrimSpace(req.Host))
	if host == "" {
		host = "github.com"
	}
	owner := strings.TrimSpace(req.Owner)
	repo := strings.TrimSpace(req.Repo)
	if !isValidCIRepoTarget(host, owner, repo) {
		writeRPCError(w, http.StatusBadRequest, "invalid GitHub repository")
		return
	}

	repoKey := ciRepoKey(host, owner, repo)
	now := p.ciNow()
	watching := false
	autoWatch := false

	p.ciActions.mu.Lock()
	if req.AutoWatchRepo != nil {
		if p.ciActions.autoWatchRepos == nil {
			p.ciActions.autoWatchRepos = make(map[string]bool)
		}
		if *req.AutoWatchRepo {
			if _, exists := p.ciActions.autoWatchRepos[repoKey]; !exists && len(p.ciActions.autoWatchRepos) >= ciMaxAutoWatchRepos {
				for k := range p.ciActions.autoWatchRepos {
					delete(p.ciActions.autoWatchRepos, k)
					if len(p.ciActions.autoWatchRepos) <= ciMaxAutoWatchRepos/2 {
						break
					}
				}
			}
			p.ciActions.autoWatchRepos[repoKey] = true
		} else {
			delete(p.ciActions.autoWatchRepos, repoKey)
		}
	}
	if p.ciActions.autoWatchRepos != nil {
		autoWatch = p.ciActions.autoWatchRepos[repoKey]
	}

	if req.RunID > 0 {
		ref := CIRunRef{Host: host, Owner: owner, Repo: repo, RunID: req.RunID}
		wKey := ref.key() + "|" + cid
		if p.ciActions.watches == nil {
			p.ciActions.watches = make(map[string]*ciWatchEntry)
		}
		wantWatch := true
		if req.Enabled != nil {
			wantWatch = *req.Enabled
		}
		if wantWatch {
			// Evict oldest watch if at capacity.
			if _, exists := p.ciActions.watches[wKey]; !exists && len(p.ciActions.watches) >= ciMaxWatches {
				var oldestKey string
				var oldestTime time.Time
				for k, v := range p.ciActions.watches {
					if oldestKey == "" || v.CreatedAt.Before(oldestTime) {
						oldestKey = k
						oldestTime = v.CreatedAt
					}
				}
				if oldestKey != "" {
					delete(p.ciActions.watches, oldestKey)
				}
			}
			if existing, ok := p.ciActions.watches[wKey]; ok {
				existing.UserWatched = true
				if existing.LastStatus == "" {
					existing.LastStatus = "in_progress"
				}
			} else {
				p.ciActions.watches[wKey] = &ciWatchEntry{
					Ref:         ref,
					CascadeID:   cid,
					CreatedAt:   now,
					UserWatched: true,
					LastStatus:  "in_progress",
				}
			}
			watching = true
		} else {
			if existing, ok := p.ciActions.watches[wKey]; ok {
				existing.UserWatched = false
			}
			watching = false
		}
	}
	p.ciActions.mu.Unlock()

	if watching || autoWatch {
		p.ensureCIWatcherLoop()
	}
	if cid != "" {
		p.notifyStreamTouch(cid)
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":            true,
		"watching":      watching,
		"autoWatchRepo": autoWatch,
		"runId":         req.RunID,
	})
}

// ---------------------------------------------------------------------------
// Clone & Fingerprint Helpers
// ---------------------------------------------------------------------------

func cloneCIRunItem(src CIRunItem) CIRunItem {
	cp := src
	if src.AnchorStepIndex != nil {
		v := *src.AnchorStepIndex
		cp.AnchorStepIndex = &v
	}
	if len(src.Jobs) > 0 {
		cp.Jobs = make([]CIJobItem, len(src.Jobs))
		for i := range src.Jobs {
			j := src.Jobs[i]
			if len(j.Steps) > 0 {
				j.Steps = append([]CIStepItem(nil), j.Steps...)
			}
			cp.Jobs[i] = j
		}
	}
	return cp
}

func cloneCIRunItems(src []CIRunItem) []CIRunItem {
	if len(src) == 0 {
		return nil
	}
	out := make([]CIRunItem, len(src))
	for i := range src {
		out[i] = cloneCIRunItem(src[i])
	}
	return out
}

func anyActiveCIRuns(runs []CIRunItem) bool {
	for i := range runs {
		if isActiveCIStatus(runs[i].Status) {
			return true
		}
	}
	return false
}

func hashCIRunItem(h *fnv64, r *CIRunItem) {
	if r == nil {
		h.u8(0)
		return
	}
	h.u8(1)
	h.str(r.Host)
	h.str(r.Owner)
	h.str(r.Repo)
	h.i64(r.RunID)
	h.num(r.RunAttempt)
	h.str(r.WorkflowName)
	h.str(r.HeadBranch)
	h.str(r.Status)
	h.str(r.Conclusion)
	h.str(r.StartedAt)
	h.str(r.UpdatedAt)
	h.num(r.PrimaryJobIndex)
	h.num(r.CompletedJobs)
	h.num(r.TotalJobs)
	h.flag(r.Watching)
	h.flag(r.AutoWatchRepo)
	h.str(r.Source)
	h.str(r.AnchorMessageID)
	if r.AnchorStepIndex != nil {
		h.u8(1)
		h.num(*r.AnchorStepIndex)
	} else {
		h.u8(0)
	}
	h.num(len(r.Jobs))
	for i := range r.Jobs {
		j := &r.Jobs[i]
		h.i64(j.ID)
		h.str(j.Name)
		h.str(j.Status)
		h.str(j.Conclusion)
		h.num(j.CompletedSteps)
		h.num(j.TotalSteps)
		h.str(j.CurrentStep)
		h.num(len(j.Steps))
		for k := range j.Steps {
			s := &j.Steps[k]
			h.num(s.Number)
			h.str(s.Status)
			h.str(s.Conclusion)
		}
	}
}

func ciRunFingerprint(r CIRunItem) string {
	h := newFNV64()
	hashCIRunItem(&h, &r)
	return fmt.Sprintf("%x", uint64(h))
}

func ciRunsSliceFingerprint(runs []CIRunItem) string {
	if len(runs) == 0 {
		return ""
	}
	h := newFNV64()
	h.num(len(runs))
	for i := range runs {
		hashCIRunItem(&h, &runs[i])
	}
	return fmt.Sprintf("%x", uint64(h))
}
