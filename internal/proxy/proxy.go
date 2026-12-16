package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/updater"

	"github.com/gorilla/websocket"
)

// GatewaySummary provides lightweight cross-gateway conversation counters for multi-host status peek.
type GatewaySummary struct {
	RunningCount int `json:"running_count"`
	ActionCount  int `json:"action_count"`
	UnreadCount  int `json:"unread_count"`
	PendingCount int `json:"pending_count"`
	ErrorCount   int `json:"error_count"`
	QueuedCount  int `json:"queued_count"`
	TotalActive  int `json:"total_active"`
}

const (
	// HeaderMgyError distinguishes gateway-generated 503 errors (e.g. Antigravity not open)
	// from cloud relay / edge 503 errors (gateway_offline / relay_capacity_full).
	HeaderMgyError             = "X-Mgy-Error"
	ErrCodeUpstreamUnavailable = "upstream_not_connected"
)

// GatewayStatus represents the public status of the gateway.
type GatewayStatus struct {
	Status                string                  `json:"status"`
	OS                    string                  `json:"os,omitempty"`
	Platform              string                  `json:"platform,omitempty"`
	GatewayID             string                  `json:"gateway_id,omitempty"`
	GatewayName           string                  `json:"gateway_name,omitempty"`
	GatewayVersion        string                  `json:"gateway_version,omitempty"`
	GatewayArch           string                  `json:"gateway_arch,omitempty"`
	Summary               *GatewaySummary         `json:"summary,omitempty"`
	Upstream              *inspector.InstanceInfo `json:"upstream,omitempty"`
	UpstreamReason        string                  `json:"upstream_reason,omitempty"`
	CanLaunchUpstream     bool                    `json:"can_launch_upstream,omitempty"`
	LaunchTarget          string                  `json:"launch_target,omitempty"`
	LaunchState           string                  `json:"launch_state,omitempty"`
	ActiveStreamCascadeID string                  `json:"active_stream_cascade_id,omitempty"`
	ActiveStreamTitle     string                  `json:"active_stream_title,omitempty"`
	Timestamp             time.Time               `json:"timestamp"`
	UnifiedCursor         *UnifiedCursor          `json:"unified_cursor,omitempty"`
	// Compat tells the apps which features the running Antigravity still supports.
	Compat *Compatibility `json:"compat,omitempty"`
	// CloudConversations reports whether the connected upstream has an active cloud conversation backend.
	CloudConversations bool   `json:"cloud_conversations,omitempty"`
	CloudBackend       string `json:"cloud_backend,omitempty"`
}

// NotificationSink receives real-time trajectory status updates.
type NotificationSink interface {
	OnTrajectoryUpdate(details *TrajectoryDetails)
}

// CascadeAlertClearSink is an optional extension of NotificationSink invoked when
// a conversation is archived or a plan-proceed reminder is explicitly dismissed,
// allowing the notifier to clear delivered approval banners and Live Activities.
type CascadeAlertClearSink interface {
	OnCascadeAlertCleared(cascadeID, dismissKey, finalStatus string)
}

type flightCall[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// flightGroup is a zero-value-ready generic singleflight helper for coalescing concurrent cache misses.
type flightGroup[T any] struct {
	mu    sync.Mutex
	calls map[string]*flightCall[T]
}

type cachedRPCResponse struct {
	statusCode int
	body       []byte
	headers    http.Header
}

func (g *flightGroup[T]) do(key string, fn func() (T, error)) (T, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*flightCall[T])
	}
	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		<-c.done
		return c.val, c.err
	}
	c := &flightCall[T]{done: make(chan struct{})}
	g.calls[key] = c
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		close(c.done)
	}()

	c.val, c.err = fn()
	return c.val, c.err
}

// doCtx coalesces concurrent callers like do(), while letting cancelled callers stop waiting
// without aborting the shared leader work for sibling callers.
func (g *flightGroup[T]) doCtx(ctx context.Context, key string, fn func() (T, error)) (T, error) {
	g.mu.Lock()
	if g.calls == nil {
		g.calls = make(map[string]*flightCall[T])
	}
	if c, ok := g.calls[key]; ok {
		g.mu.Unlock()
		select {
		case <-c.done:
			return c.val, c.err
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
	}
	c := &flightCall[T]{done: make(chan struct{})}
	g.calls[key] = c
	g.mu.Unlock()

	safeGo("flightGroup:"+key, func() {
		completed := false
		defer func() {
			if !completed {
				c.err = errFlightPanicked
			}
			g.mu.Lock()
			if g.calls[key] == c {
				delete(g.calls, key)
			}
			g.mu.Unlock()
			close(c.done)
		}()
		c.val, c.err = fn()
		completed = true
	})

	select {
	case <-c.done:
		return c.val, c.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// Proxy routes and proxies HTTP/RPC requests to the Antigravity language_server.
type Proxy struct {
	insp      inspector.UpstreamDiscoverer
	transport *http.Transport
	startTime time.Time

	// Pre-built HTTP clients with different timeout tiers to avoid repeated construction (H-6)
	shortClient  *http.Client // 2-5s timeout, for quick status checks
	mediumClient *http.Client // 10s timeout, for standard RPC calls
	longClient   *http.Client // 60s timeout, for large data transfers
	streamClient *http.Client // 0 timeout, for long-lived ConnectRPC streaming subscriptions

	mu                  sync.RWMutex
	activeProxy         *httputil.ReverseProxy
	activePort          int
	activeScheme        string
	activeToken         string
	dataDirScope        inspector.TargetScope
	activeDataDir       string
	lastConnectedPID    int
	lastConnectedPort   int
	lastConnectedScheme string
	lastConnectedToken  string
	modelsWarmCancel   context.CancelFunc
	notifier           NotificationSink
	gatewayID          string
	gatewayName        string
	gatewayVersion     string
	selfRestartFn      func(binaryPath string)
	selfRestartMode    string

	// Gateway self-update job state & test hooks
	selfUpdate            gatewaySelfUpdateState
	selfUpdateCapFn       func(curVer string) updater.SelfUpdateCapability
	selfUpdateCheckFn     func(ctx context.Context, curVer string, force bool) (string, error)
	selfUpdateCheckBetaFn func(ctx context.Context, curVer string, force bool) (string, error)
	selfUpdateRunFn       func(ctx context.Context, opts updater.Options) (*updater.Result, error)
	selfRestartDelay      time.Duration

	// Desktop remote manifest update check cache & test hook
	desktopRemoteUpdate        desktopRemoteUpdateState
	desktopRemoteUpdateCheckFn func(ctx context.Context, curVer string, force bool) (string, error)

	slashCache slashCommandCache
	compat     compatState

	// allTrajectories shares one GetAllCascadeTrajectories response across Watcher, list polls and lookups.
	allTrajectories allTrajectoriesSnapshot

	// enrichedList caches enriched GetAllCascadeTrajectories responses (for ETag/304) and tracks
	// per-cascade baselines for /gateway/events?delta=1 incremental summaries_delta push.
	enrichedList enrichedListCache

	// rescanFlights coalesces concurrent on-demand upstream rescans when activePort == 0.
	rescanFlights flightGroup[*inspector.InstanceInfo]

	// Debounces background rescans triggered by upstream transport errors (e.g. freshly killed LS).
	upstreamErrRescanMu     sync.Mutex
	lastUpstreamErrRescanAt time.Time

	// upstreamLaunch manages remote/auto desktop & CLI launch coordination, singleflight, and cooldown.
	upstreamLaunch upstreamLaunchState

	// events fans conversation-list change notifications out to /gateway/events subscribers.
	events eventsHub

	// Reactive Antigravity 2.32+ Connect streaming hubs & WS cursor resume store.
	agentStateHub reactiveAgentStateHub
	summariesHub  reactiveSummariesHub
	streamResume  streamResumeStore
	streamHub     cascadeStreamHub

	activeStreamMu        sync.RWMutex
	activeStreamCascadeID string
	activeStreamTitle     string

	deviceIDResolver func(r *http.Request) string
	deviceValidator  func(deviceID string) bool
	deviceStreamsMu  sync.RWMutex
	deviceStreams    map[string]map[string]int // deviceID -> cascadeID -> active WS stream count

	streamListenersMu sync.Mutex
	streamListeners   map[string][]chan struct{}

	queueWatcherOnce sync.Once
	queueStopCh      chan struct{}
	queueStopOnce    sync.Once

	msgDedupMu            sync.Mutex
	msgDedup              map[string]time.Time
	supersededClientMsgMu sync.Mutex
	supersededClientMsgs  map[string]time.Time
	cascadeDedupMu        sync.Mutex
	cascadeDedup          map[string]cascadeDedupEntry

	cursorMu                  sync.RWMutex
	mobileCascadeID           string
	mobileTitle               string
	mobileFocusedAt           time.Time
	desktopCascadeID          string
	desktopTitle              string
	desktopFocusedAt          time.Time
	suppressDesktopFocusUntil time.Time
	mobileStickyDuration      time.Duration

	projectsCacheMu      sync.RWMutex
	lastReadProjectsResp []byte
	cachedProjectsKey    string
	cachedProjectsList   []ProjectItem
	cachedProjectsAt     time.Time
	projectsFlights      flightGroup[[]ProjectItem]

	cloneJobsMu        sync.Mutex
	cloneJobs          map[string]*cloneRepoJob
	activeCloneTargets map[string]string // canonical targetDir -> active jobID

	remoteJobsMu sync.Mutex
	remoteJobs   map[string]*remoteConnectJob

	// Post-switch global permission preset preservation & delayed verification state.
	permSwitchMu           sync.Mutex
	permMutationGen        uint64
	permSwitchVerifySeq    uint64
	permSwitchVerifyCancel context.CancelFunc

	// nuxCache caches GetCascadeNuxes responses for nuxCacheTTL to avoid
	// 300-900ms upstream latency on every desktop workbench initialization.
	nuxCacheMu      sync.RWMutex
	nuxCacheBody    []byte
	nuxCacheHeaders http.Header
	nuxCachedAt     time.Time
	nuxCacheGen     uint64
	nuxFlights      flightGroup[cachedRPCResponse]

	// authStatusCache caches GetAuthStatus responses for authStatusCacheTTL to avoid
	// 3-6s upstream Google Auth latency on every desktop workbench initialization.
	authStatusCacheMu      sync.RWMutex
	authStatusCacheBody    []byte
	authStatusCacheHeaders http.Header
	authStatusCachedAt     time.Time
	authStatusCacheGen     uint64
	authStatusFlights      flightGroup[cachedRPCResponse]

	// userStatusMu caches GetActiveUserStatus (email/name) for activeUserStatusTTL and tracks
	// the last observed live account email to detect external IDE/Cockpit account switches.
	userStatusMu             sync.RWMutex
	cachedUserEmail          string
	cachedUserName           string
	cachedUserPort           int
	cachedUserAt             time.Time
	lastObservedAccountEmail string
	ownedAccountSwitchDepth  int

	// Active WebSocket connection tracking for graceful shutdown and device revocation
	wsConnsMu     sync.Mutex
	wsConns       map[*websocket.Conn]struct{}
	wsConnDevices map[*websocket.Conn]string

	// Active /voice/ws sessions indexed by cascadeID for fallback task completion reporting
	voiceSessions voiceSessionRegistry

	// Serializes asynchronous reactive-hub upstream connect/disconnect transitions so a delayed
	// port=0 teardown cannot clobber a newer reconnect.
	hubTransitionMu        sync.Mutex
	hubTransitionGen       atomic.Uint64
	hubPendingForceRestart atomic.Bool

	// Gateway's own listening ports (HTTP + optional native TLS) so loopback OAuth forwarding
	// can never target the gateway itself even when r.Host omits an explicit port (Relay / CF / 443).
	gatewayListenPortsMu sync.RWMutex
	gatewayListenPorts   map[int]struct{}

	// Active OAuth loopback callback targets registered on /gateway/plugins/auth/start and
	// /gateway/mcp/oauth/start (bounded map with 15m TTL) + shared proxy-less loopback HTTP client.
	oauthLoopbackMu      sync.Mutex
	oauthLoopbackTargets map[oauthLoopbackKey]time.Time
	oauthLoopbackNow     func() time.Time
	oauthLoopbackClient  *http.Client

	// Guarded custom AI Assist HTTP client (bound to this Proxy's protected local ports) and
	// optional sibling proxies in dual-mode so neither proxy can SSRF the other's language_server.
	aiAssistClientOnce sync.Once
	aiAssistClient     *http.Client
	machineOrigins     sync.Map
	siblingProxiesMu   sync.RWMutex
	siblingProxies     []*Proxy

	// AI Assist (stateless GetModelResponse: conversation title, step-plan & focus translation, next-prompt suggestions)
	aiAssistPrefs          aiAssistPrefsStore
	conversationOrder      conversationOrderPrefsStore
	titleTranslator        titleTranslatorState
	liveTextTranslator     liveTextTranslatorState
	stepDetailTranslator   stepDetailTranslatorState
	translationLogs        translationLogStore
	nextPrompt             nextPromptEngine
	aiAssistRateGuard      aiAssistRateLimiter
	builtinPrimaryRejected atomic.Bool
	lsModelResponseHook    func(ctx context.Context, prompt, modelEnum string) (string, error)
	titleWriteHook         func(ctx context.Context, cascadeID, title string) error
}

const activeUserStatusTTL = 30 * time.Second

// nuxCacheTTL is the duration to cache GetCascadeNuxes responses.
// NUX (New User Experience) data changes at most once per feature release; 60s is safe.
const nuxCacheTTL = 60 * time.Second

// authStatusCacheTTL is the duration to cache GetAuthStatus responses.
// Auth state rarely fluctuates within a session; 10 minutes eliminates recurring 3-6s lags.
const authStatusCacheTTL = 10 * time.Minute

// desktopAssetVersion provides cache-busting versioning for localized desktop assets.
var desktopAssetVersion = fmt.Sprintf("1.0.7-%d", time.Now().Unix())

type cascadeDedupEntry struct {
	cascadeID string
	createdAt time.Time
}

// cascadeIDRe is a strict allowlist for cascade IDs used in filesystem operations.
// Cascade IDs are UUID-like strings: alphanumeric, hyphens, and underscores only.
var (
	cascadeIDRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)
	verboseRPC  = os.Getenv("MULTIGRAVITY_VERBOSE") != "" || os.Getenv("MULTIGRAVITY_LOG_RPC") != "" || os.Getenv("MULTIGRAVITY_VERBOSE_RPC") != "" || os.Getenv("GATEWAY_VERBOSE_RPC") != "" || os.Getenv("GATEWAY_LOG_RPC") != ""
)

// shortCascadeID truncates a cascade ID for log redaction/sanitization.
func shortCascadeID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) <= 12 {
		return id
	}
	return id[:8] + "..."
}

// SetGatewayListenPort records the gateway's primary HTTP listening port so loopback OAuth
// callback forwarding always blocks self-targeting even when r.Host omits a port.
func (p *Proxy) SetGatewayListenPort(port int) {
	if p == nil {
		return
	}
	p.gatewayListenPortsMu.Lock()
	defer p.gatewayListenPortsMu.Unlock()
	p.gatewayListenPorts = make(map[int]struct{}, 2)
	if port > 0 && port <= 65535 {
		p.gatewayListenPorts[port] = struct{}{}
	}
}

// AddGatewayListenPort adds an additional gateway listening port (e.g. native TLS port)
// to the loopback OAuth self-targeting blocklist.
func (p *Proxy) AddGatewayListenPort(port int) {
	if p == nil || port <= 0 || port > 65535 {
		return
	}
	p.gatewayListenPortsMu.Lock()
	defer p.gatewayListenPortsMu.Unlock()
	if p.gatewayListenPorts == nil {
		p.gatewayListenPorts = make(map[int]struct{}, 2)
	}
	p.gatewayListenPorts[port] = struct{}{}
}

func (p *Proxy) isGatewayListenPort(port int) bool {
	if p == nil || port <= 0 {
		return false
	}
	p.gatewayListenPortsMu.RLock()
	defer p.gatewayListenPortsMu.RUnlock()
	_, ok := p.gatewayListenPorts[port]
	return ok
}

// AddSiblingProxy registers a peer Proxy instance (e.g. CLI proxy in dual-mode) so SSRF checks
// protect all active local language_server ports across both proxies.
func (p *Proxy) AddSiblingProxy(other *Proxy) {
	if p == nil || other == nil || other == p {
		return
	}
	p.siblingProxiesMu.Lock()
	defer p.siblingProxiesMu.Unlock()
	for _, existing := range p.siblingProxies {
		if existing == other {
			return
		}
	}
	p.siblingProxies = append(p.siblingProxies, other)
}

// isProtectedLocalPort reports whether port belongs to the gateway itself (HTTP or TLS) or any
// discovered/active Antigravity language_server instance. Legitimate local inference servers such
// as Ollama (11434) or LM Studio (1234) return false.
func (p *Proxy) isProtectedLocalPort(port int, reqHost string) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	if _, reqPortStr, splitErr := net.SplitHostPort(strings.TrimSpace(reqHost)); splitErr == nil {
		if gwPort, perr := strconv.Atoi(reqPortStr); perr == nil && gwPort > 0 && port == gwPort {
			return true
		}
	}
	if p == nil {
		return false
	}
	if p.isGatewayListenPort(port) {
		return true
	}
	if lsPort, _ := p.ActiveUpstream(); lsPort > 0 && port == lsPort {
		return true
	}
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.Port > 0 && port == cur.Port {
			return true
		}
	}
	p.siblingProxiesMu.RLock()
	siblings := p.siblingProxies
	p.siblingProxiesMu.RUnlock()
	for _, sib := range siblings {
		if sib == nil {
			continue
		}
		if sib.isGatewayListenPort(port) {
			return true
		}
		if lsPort, _ := sib.ActiveUpstream(); lsPort > 0 && port == lsPort {
			return true
		}
		if sib.insp != nil {
			if cur := sib.insp.Current(); cur != nil && cur.Port > 0 && port == cur.Port {
				return true
			}
		}
	}
	return false
}

// SetNotificationSink registers a sink to receive real-time trajectory updates.
func (p *Proxy) SetNotificationSink(sink NotificationSink) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.notifier = sink
}

// NotificationSink returns the registered notification sink, if any.
func (p *Proxy) NotificationSink() NotificationSink {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.notifier
}

// ActiveUpstream returns the current active upstream port and CSRF token.
func (p *Proxy) ActiveUpstream() (int, string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activePort, p.activeToken
}

// ActiveUpstreamScheme returns the negotiated transport scheme ("https" or "http") of the active upstream.
func (p *Proxy) ActiveUpstreamScheme() string {
	if p == nil {
		return "https"
	}
	p.mu.RLock()
	scheme := p.activeScheme
	if scheme == "" {
		scheme = p.lastConnectedScheme
	}
	p.mu.RUnlock()
	return inspector.NormalizeScheme(scheme)
}

func (p *Proxy) upstreamSchemeForPort(port int) string {
	if p == nil {
		return "https"
	}
	p.mu.RLock()
	activePort := p.activePort
	activeScheme := p.activeScheme
	lastPort := p.lastConnectedPort
	lastScheme := p.lastConnectedScheme
	p.mu.RUnlock()
	if port > 0 && port == activePort && activeScheme != "" {
		return inspector.NormalizeScheme(activeScheme)
	}
	if port > 0 && port == lastPort && lastScheme != "" {
		return inspector.NormalizeScheme(lastScheme)
	}
	if activeScheme != "" {
		return inspector.NormalizeScheme(activeScheme)
	}
	return "https"
}

// UpstreamBaseURL returns "https://127.0.0.1:<port>" or "http://127.0.0.1:<port>" matching the
// negotiated transport scheme of the upstream language_server.
func (p *Proxy) UpstreamBaseURL(port int) string {
	return fmt.Sprintf("%s://127.0.0.1:%d", p.upstreamSchemeForPort(port), port)
}

func (p *Proxy) upstreamURL(port int, path string) string {
	return p.UpstreamBaseURL(port) + path
}

func (p *Proxy) upstreamWSURL(port int, path string) string {
	wsScheme := "wss"
	if p.upstreamSchemeForPort(port) == "http" {
		wsScheme = "ws"
	}
	return fmt.Sprintf("%s://127.0.0.1:%d%s", wsScheme, port, path)
}

// IsActiveUpstream reports whether (port, token) still matches the currently connected upstream.
func (p *Proxy) IsActiveUpstream(port int, token string) bool {
	if port <= 0 {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activePort == port && p.activeToken == token
}

// invalidateDesktopRPCCaches clears cached GetAuthStatus and GetCascadeNuxes responses
// so upstream disconnects, restarts, or account switches never serve stale account data.
func (p *Proxy) invalidateDesktopRPCCaches() {
	p.authStatusCacheMu.Lock()
	p.authStatusCacheBody = nil
	p.authStatusCacheHeaders = nil
	p.authStatusCachedAt = time.Time{}
	p.authStatusCacheGen++
	p.authStatusCacheMu.Unlock()

	p.nuxCacheMu.Lock()
	p.nuxCacheBody = nil
	p.nuxCacheHeaders = nil
	p.nuxCachedAt = time.Time{}
	p.nuxCacheGen++
	p.nuxCacheMu.Unlock()
}

func (p *Proxy) triggerForceScan() *inspector.InstanceInfo {
	if p.insp == nil {
		return nil
	}
	if fs, ok := p.insp.(inspector.ForceScanner); ok {
		return fs.ForceScan()
	}
	return p.insp.Scan()
}

func (p *Proxy) upstreamFailureReason() string {
	if p.insp != nil {
		if r, ok := p.insp.(inspector.FailureReasonReporter); ok {
			if reason := strings.TrimSpace(r.LastFailureReason()); reason != "" {
				return reason
			}
		}
	}
	return inspector.ReasonAntigravityNotRunning
}

// writeUpstreamUnavailable returns a structured HTTP 503 with X-Mgy-Error so mobile/web clients
// can distinguish "Antigravity not open/ready on computer" from "cloud relay gateway_offline"
// and show clear guidance instead of triggering unnecessary relay node failovers.
func (p *Proxy) writeUpstreamUnavailable(w http.ResponseWriter) {
	reason := p.upstreamFailureReason()
	body := map[string]any{
		"code":    ErrCodeUpstreamUnavailable,
		"reason":  reason,
		"error":   "Antigravity upstream not connected",
		"message": "Antigravity language_server is not connected",
	}
	if reason == inspector.ReasonAntigravityNotRunning {
		if capInfo := p.inspectUpstreamLaunchCapability(true); capInfo.CanLaunch {
			body["can_launch_upstream"] = true
			if capInfo.Target != "" {
				body["launch_target"] = capInfo.Target
			}
			if capInfo.State != "" && capInfo.State != "idle" {
				body["launch_state"] = capInfo.State
			}
		}
	}
	payload, _ := json.Marshal(body)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set(HeaderMgyError, ErrCodeUpstreamUnavailable)
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write(payload)
}

// ensureActiveUpstream returns the currently connected upstream, or performs a singleflight,
// bounded on-demand ForceScan when disconnected so users who just opened Antigravity recover
// immediately without waiting out the background 40s backoff.
func (p *Proxy) ensureActiveUpstream(ctx context.Context) (int, string, *httputil.ReverseProxy) {
	p.mu.RLock()
	port, token, rp := p.activePort, p.activeToken, p.activeProxy
	p.mu.RUnlock()
	if port > 0 || p.insp == nil {
		return port, token, rp
	}

	if ctx == nil {
		ctx = context.Background()
	}
	scanCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	done := make(chan *inspector.InstanceInfo, 1)
	safeGo("proxy.forceRescan", func() {
		defer close(done)
		info, _ := p.rescanFlights.do("force", func() (*inspector.InstanceInfo, error) {
			return p.triggerForceScan(), nil
		})
		done <- info
	})

	select {
	case info := <-done:
		if info != nil && info.IsHealthy && info.Port > 0 {
			p.mu.RLock()
			curPort := p.activePort
			p.mu.RUnlock()
			if curPort == 0 {
				p.updateUpstream(*info)
			}
		}
	case <-scanCtx.Done():
	}

	p.mu.RLock()
	port, token, rp = p.activePort, p.activeToken, p.activeProxy
	p.mu.RUnlock()
	if port == 0 {
		if autoMode := p.effectiveAutoLaunchMode(); autoMode != "off" && p.upstreamFailureReason() == inspector.ReasonAntigravityNotRunning {
			mode := autoMode
			safeGo("proxy.tryAutoLaunchUpstream", func() {
				p.tryAutoLaunchUpstream(mode)
			})
		}
	}
	return port, token, rp
}

// triggerBackgroundRescan kicks off a non-blocking singleflight ForceScan when disconnected
// (used by SQLite-backed list reads and status polls so clients recover immediately without
// waiting out exponential backoff, and without triggering auto-launch).
func (p *Proxy) triggerBackgroundRescan() {
	if p.insp == nil {
		return
	}
	p.mu.RLock()
	port := p.activePort
	p.mu.RUnlock()
	if port > 0 {
		return
	}
	safeGo("proxy.backgroundRescan", func() {
		info, _ := p.rescanFlights.do("force", func() (*inspector.InstanceInfo, error) {
			return p.triggerForceScan(), nil
		})
		if info != nil && info.IsHealthy && info.Port > 0 {
			p.mu.RLock()
			curPort := p.activePort
			p.mu.RUnlock()
			if curPort == 0 {
				p.updateUpstream(*info)
			}
		}
	})
}

// triggerBackgroundRescanOnUpstreamError triggers a debounced singleflight ForceScan when a
// proxied request or WebSocket dial encounters a dead/restarted upstream port (for example right
// after a computer-side account switch before the 5s Inspector poll notices the old process exited).
func (p *Proxy) triggerBackgroundRescanOnUpstreamError(failedPort int) {
	if p == nil || p.insp == nil {
		return
	}
	now := time.Now()
	p.upstreamErrRescanMu.Lock()
	if !p.lastUpstreamErrRescanAt.IsZero() && now.Sub(p.lastUpstreamErrRescanAt) < 1500*time.Millisecond {
		p.upstreamErrRescanMu.Unlock()
		return
	}
	p.lastUpstreamErrRescanAt = now
	p.upstreamErrRescanMu.Unlock()

	safeGo("proxy.errorRescan", func() {
		info, _ := p.rescanFlights.do("err-force", func() (*inspector.InstanceInfo, error) {
			if br, ok := p.insp.(inspector.BackoffResetter); ok {
				br.ResetBackoff()
			}
			return p.triggerForceScan(), nil
		})
		if info != nil && info.IsHealthy && info.Port > 0 {
			p.mu.RLock()
			curPort, curToken := p.activePort, p.activeToken
			p.mu.RUnlock()
			if curPort != info.Port || curToken != info.CSRFToken {
				p.updateUpstream(*info)
			}
			return
		}
		if failedPort > 0 {
			p.mu.RLock()
			stillSame := p.activePort == failedPort
			p.mu.RUnlock()
			if stillSame {
				p.updateUpstream(inspector.InstanceInfo{Port: failedPort, IsHealthy: false})
			}
		}
	})
}

// probeUserStatusAfterReconnect retries GetActiveUserStatus briefly after connecting to a new
// language_server instance so transient post-boot OAuth hydration errors do not suppress external
// account-switch detection and account_switched broadcasts.
func (p *Proxy) probeUserStatusAfterReconnect(ctx context.Context, port int, token string) {
	if p == nil || p.shortClient == nil || port <= 0 {
		return
	}
	delays := []time.Duration{
		0,
		250 * time.Millisecond,
		600 * time.Millisecond,
		1200 * time.Millisecond,
		2000 * time.Millisecond,
		2500 * time.Millisecond,
	}
	for _, d := range delays {
		if d > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(d):
			}
		}
		if ctx.Err() != nil {
			return
		}
		p.mu.RLock()
		curPort, curToken := p.activePort, p.activeToken
		p.mu.RUnlock()
		if curPort != port || curToken != token {
			return
		}
		email, _, err := p.GetActiveUserStatus()
		if err == nil && strings.TrimSpace(email) != "" {
			return
		}
	}
}

// SetTestUpstream configures active port and token for testing.
func (p *Proxy) SetTestUpstream(port int, token string) {
	p.updateUpstream(inspector.InstanceInfo{
		Port:      port,
		CSRFToken: token,
		IsHealthy: true,
	})
}

// invalidateUserStatusCache forces the next GetActiveUserStatus call to query upstream.
func (p *Proxy) invalidateUserStatusCache() {
	p.userStatusMu.Lock()
	p.cachedUserAt = time.Time{}
	p.userStatusMu.Unlock()
}

// drainResponseBody consumes up to 4 KiB of a discarded HTTP response body before Close()
// so Go's http.Transport can reuse the underlying HTTP/1.1 keep-alive / HTTP/2 connection
// during error bursts without risking unbounded reads.
func drainResponseBody(r io.Reader) {
	if r != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(r, 4096))
	}
}

// GetActiveUserStatus queries the running Antigravity instance for the currently logged-in user email and name.
func (p *Proxy) GetActiveUserStatus() (email string, name string, err error) {
	return p.GetActiveUserStatusContext(context.Background())
}

// GetActiveUserStatusContext queries the running Antigravity instance for the currently logged-in
// user email and name, respecting ctx cancellation.
func (p *Proxy) GetActiveUserStatusContext(ctx context.Context) (email string, name string, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return "", "", fmt.Errorf("no active Antigravity upstream")
	}

	p.userStatusMu.RLock()
	if p.cachedUserPort == port && p.cachedUserEmail != "" && time.Since(p.cachedUserAt) < activeUserStatusTTL {
		email, name = p.cachedUserEmail, p.cachedUserName
		p.userStatusMu.RUnlock()
		return email, name, nil
	}
	p.userStatusMu.RUnlock()

	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetUserStatus")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		return "", "", err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.shortClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		drainResponseBody(resp.Body)
		return "", "", fmt.Errorf("GetUserStatus returned status %d", resp.StatusCode)
	}

	var data struct {
		UserStatus struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"userStatus"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", "", err
	}

	email = strings.TrimSpace(data.UserStatus.Email)
	name = strings.TrimSpace(data.UserStatus.Name)
	if email != "" {
		lower := strings.ToLower(email)
		p.userStatusMu.Lock()
		prevObserved := p.lastObservedAccountEmail
		suppressExternal := p.ownedAccountSwitchDepth > 0
		p.lastObservedAccountEmail = lower
		p.cachedUserEmail = email
		p.cachedUserName = name
		p.cachedUserPort = port
		p.cachedUserAt = time.Now()
		p.userStatusMu.Unlock()
		if !suppressExternal && prevObserved != "" && prevObserved != lower {
			slog.Info("[Proxy] Detected external account switch via GetActiveUserStatus", "from", prevObserved, "to", lower)
			p.InvalidateAllAccountCaches(email, "external_switch")
			// Re-populate the fresh user email we just retrieved.
			p.userStatusMu.Lock()
			p.cachedUserEmail = email
			p.cachedUserName = name
			p.cachedUserPort = port
			p.cachedUserAt = time.Now()
			p.userStatusMu.Unlock()
		}
	}
	return email, name, nil
}

// BeginOwnedAccountSwitch suppresses spurious external_switch invalidations while a
// gateway-initiated account switch (SwitchAccount -> ForceScan -> FinalizeAccountSwitch) is active.
func (p *Proxy) BeginOwnedAccountSwitch() func() {
	if p == nil {
		return func() {}
	}
	p.userStatusMu.Lock()
	p.ownedAccountSwitchDepth++
	p.userStatusMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			p.userStatusMu.Lock()
			if p.ownedAccountSwitchDepth > 0 {
				p.ownedAccountSwitchDepth--
			}
			p.userStatusMu.Unlock()
		})
	}
}

// ObserveLiveAccountEmail compares a freshly retrieved live account email against the previously
// observed account email and triggers full account cache invalidation + account_switched broadcast
// if the account changed externally (e.g. inside Antigravity Desktop or Cockpit Tools).
func (p *Proxy) ObserveLiveAccountEmail(email string) {
	trimmed := strings.TrimSpace(email)
	if p == nil || trimmed == "" {
		return
	}
	lower := strings.ToLower(trimmed)
	p.userStatusMu.Lock()
	prev := p.lastObservedAccountEmail
	suppressExternal := p.ownedAccountSwitchDepth > 0
	p.lastObservedAccountEmail = lower
	p.userStatusMu.Unlock()
	if !suppressExternal && prev != "" && prev != lower {
		slog.Info("[Proxy] Detected external account switch", "from", prev, "to", lower)
		p.InvalidateAllAccountCaches(trimmed, "external_switch")
	}
}

// InvalidateAllAccountCaches atomically bumps AccountEpoch, clears all account/quota/auth/nux/
// model/desktop caches across the gateway, and broadcasts an account_switched event over
// /gateway/events so Desktop Web, Mobile Web, and iOS synchronize immediately.
func (p *Proxy) InvalidateAllAccountCaches(email, reason string) uint64 {
	epoch := cockpit.BumpAccountEpoch()
	cockpit.InvalidateQuotaCache()
	liveModels.invalidate()
	ClearDesktopStaticCache()
	if p == nil {
		return epoch
	}
	invalidateAdminControlsCache(p)
	p.builtinPrimaryRejected.Store(false)
	p.cancelPendingPermissionRestore()
	p.invalidateDesktopRPCCaches()
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	if trimmed := strings.TrimSpace(email); trimmed != "" {
		p.lastObservedAccountEmail = strings.ToLower(trimmed)
	}
	p.userStatusMu.Unlock()
	p.summariesHub.OnAccountSwitched(p)
	p.invalidateProjectsCache()
	p.invalidateAllTrajectories()
	p.BroadcastAccountSwitched(email, epoch, reason)
	return epoch
}

// FinalizeAccountSwitch runs after an explicit or automatic account switch: it invalidates all
// gateway/cockpit/desktop caches, refreshes the new account's live models, optionally restores
// the pre-switch global permission preset (respecting host DisableTurbo and new-account
// AdminControls), and pushes an account_switched event to all connected clients.
func (p *Proxy) FinalizeAccountSwitch(ctx context.Context, fallbackIdentifier, reason string, preservePermissionMode ...string) (string, uint64) {
	if p == nil {
		epoch := cockpit.BumpAccountEpoch()
		cockpit.InvalidateQuotaCache()
		ClearDesktopStaticCache()
		return strings.TrimSpace(fallbackIdentifier), epoch
	}
	// Mark this switch as gateway-owned and clear the prior observed email BEFORE bumping epoch
	// so GetActiveUserStatus() / concurrent updateUpstream probes never misclassify our own switch
	// as an external_switch (which would double-bump accountEpoch and cancel permission restore).
	doneOwned := p.BeginOwnedAccountSwitch()
	defer doneOwned()
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	p.lastObservedAccountEmail = ""
	p.userStatusMu.Unlock()

	epoch := cockpit.BumpAccountEpoch()
	cockpit.InvalidateQuotaCache()
	ClearDesktopStaticCache()
	invalidateAdminControlsCache(p)
	p.builtinPrimaryRejected.Store(false)
	p.cancelPendingPermissionRestore()
	startPermGen := p.currentPermissionMutationGen()
	p.RefreshLiveModelsAfterSwitch(ctx)
	resolvedEmail := strings.TrimSpace(fallbackIdentifier)
	liveResolved := false
	if liveEmail, _, err := p.GetActiveUserStatus(); err == nil && strings.TrimSpace(liveEmail) != "" {
		resolvedEmail = strings.TrimSpace(liveEmail)
		liveResolved = true
	}
	p.userStatusMu.Lock()
	// Never store a raw Cockpit account UUID into lastObservedAccountEmail when live lookup failed;
	// leaving it empty allows the first post-boot GetActiveUserStatus() to record the new email
	// without firing a false external_switch that cancels delayed permission verification.
	if liveResolved || strings.Contains(resolvedEmail, "@") {
		p.lastObservedAccountEmail = strings.ToLower(resolvedEmail)
	}
	p.userStatusMu.Unlock()
	p.summariesHub.OnAccountSwitched(p)
	p.invalidateProjectsCache()
	p.invalidateAllTrajectories()
	if len(preservePermissionMode) > 0 {
		if wantedMode := normalizeCascadePermissionMode(preservePermissionMode[0]); wantedMode != "" {
			if shouldVerify := p.restoreGlobalPermissionAfterSwitch(ctx, wantedMode, epoch, startPermGen, reason); shouldVerify {
				p.schedulePermissionRestoreVerification(wantedMode, epoch, startPermGen, reason)
			}
		}
	}
	p.BroadcastAccountSwitched(resolvedEmail, epoch, reason)
	return resolvedEmail, epoch
}

// SyncSiblingAccountSwitch synchronizes a sibling proxy (such as the local CLI proxy in -dual mode)
// after an account switch finalized on the primary proxy, clearing per-proxy caches and broadcasting
// account_switched with the exact same AccountEpoch without double-bumping the global epoch.
func (p *Proxy) SyncSiblingAccountSwitch(ctx context.Context, email string, epoch uint64, reason string) {
	if p == nil {
		return
	}
	doneOwned := p.BeginOwnedAccountSwitch()
	defer doneOwned()
	invalidateAdminControlsCache(p)
	p.builtinPrimaryRejected.Store(false)
	p.cancelPendingPermissionRestore()
	p.invalidateDesktopRPCCaches()
	trimmed := strings.TrimSpace(email)
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	if strings.Contains(trimmed, "@") {
		p.lastObservedAccountEmail = strings.ToLower(trimmed)
	} else {
		p.lastObservedAccountEmail = ""
	}
	p.userStatusMu.Unlock()
	if port, _ := p.ActiveUpstream(); port > 0 {
		p.RefreshLiveModelsAfterSwitch(ctx)
	}
	p.summariesHub.OnAccountSwitched(p)
	p.invalidateProjectsCache()
	p.invalidateAllTrajectories()
	p.BroadcastAccountSwitched(trimmed, epoch, reason)
}

// NewProxy creates a new reverse proxy backed by the inspector.
func NewProxy(insp inspector.UpstreamDiscoverer) *Proxy {
	tr := &http.Transport{
		TLSClientConfig:       localtls.ClientConfig(),
		DialContext:           localtls.DialContext,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,
		MaxIdleConns:          200,
		MaxIdleConnsPerHost:   100,
		MaxConnsPerHost:       200,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: 0, // 0 allows long-polling and streaming ConnectRPC endpoints without dropping
		ExpectContinueTimeout: 1 * time.Second,
	}

	p := &Proxy{
		insp:          insp,
		transport:     tr,
		startTime:     time.Now(),
		msgDedup:      make(map[string]time.Time),
		cascadeDedup:  make(map[string]cascadeDedupEntry),
		wsConns:       make(map[*websocket.Conn]struct{}),
		wsConnDevices: make(map[*websocket.Conn]string),
		shortClient: &http.Client{
			Timeout:   2 * time.Second,
			Transport: tr,
		},
		mediumClient: &http.Client{
			Timeout:   10 * time.Second,
			Transport: tr,
		},
		longClient: &http.Client{
			Timeout:   60 * time.Second,
			Transport: tr,
		},
		streamClient: &http.Client{
			Timeout:   0,
			Transport: tr,
		},
		mobileStickyDuration: DefaultMobileStickyDuration,
		queueStopCh:          make(chan struct{}),
	}
	p.events.rev = uint64(time.Now().UnixNano()&0xfffffff) + 1
	if scoped, ok := insp.(interface{ TargetScope() inspector.TargetScope }); ok {
		p.dataDirScope = scoped.TargetScope()
	}
	p.resumePersistedManagedQueues()

	insp.OnUpdate(func(info inspector.InstanceInfo) {
		p.updateUpstream(info)
	})

	if cur := insp.Current(); cur != nil && cur.IsHealthy {
		p.updateUpstream(*cur)
	}

	return p
}

// trackWSConn registers a WebSocket connection for lifecycle tracking.
// The returned cleanup function must be deferred by the caller.
func (p *Proxy) trackWSConn(conn *websocket.Conn) func() {
	return p.trackWSConnForDevice(conn, "")
}

// trackWSConnForDevice registers a WebSocket connection bound to deviceID for lifecycle
// tracking and targeted revocation disconnects. The returned cleanup function must be deferred.
func (p *Proxy) trackWSConnForDevice(conn *websocket.Conn, deviceID string) func() {
	if p == nil || conn == nil {
		return func() {}
	}
	deviceID = strings.TrimSpace(deviceID)
	p.wsConnsMu.Lock()
	if p.wsConns == nil {
		p.wsConns = make(map[*websocket.Conn]struct{})
	}
	p.wsConns[conn] = struct{}{}
	if deviceID != "" {
		if p.wsConnDevices == nil {
			p.wsConnDevices = make(map[*websocket.Conn]string)
		}
		p.wsConnDevices[conn] = deviceID
	}
	p.wsConnsMu.Unlock()
	return func() {
		p.wsConnsMu.Lock()
		delete(p.wsConns, conn)
		delete(p.wsConnDevices, conn)
		p.wsConnsMu.Unlock()
	}
}

func closeTrackedWSConns(conns []*websocket.Conn, code int, reason string) {
	for _, c := range conns {
		if c == nil {
			continue
		}
		_ = c.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(code, reason),
			time.Now().Add(500*time.Millisecond),
		)
		_ = c.Close()
	}
}

// SetDeviceValidator registers a callback that reports whether deviceID is still authorized
// without introducing an import cycle with internal/auth.
func (p *Proxy) SetDeviceValidator(fn func(deviceID string) bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.deviceValidator = fn
	p.mu.Unlock()
}

func (p *Proxy) isDeviceValid(deviceID string) bool {
	if p == nil {
		return true
	}
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return true
	}
	p.mu.RLock()
	fn := p.deviceValidator
	p.mu.RUnlock()
	if fn == nil {
		return true
	}
	return fn(deviceID)
}

// DisconnectDevice immediately closes all tracked WebSocket connections bound to deviceID.
func (p *Proxy) DisconnectDevice(deviceID string) {
	if p == nil {
		return
	}
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return
	}
	p.wsConnsMu.Lock()
	var conns []*websocket.Conn
	for c, dev := range p.wsConnDevices {
		if dev == deviceID {
			conns = append(conns, c)
		}
	}
	p.wsConnsMu.Unlock()
	closeTrackedWSConns(conns, websocket.ClosePolicyViolation, "device revoked")
}

// DisconnectAllWS immediately closes all tracked WebSocket connections.
func (p *Proxy) DisconnectAllWS() {
	if p == nil {
		return
	}
	p.wsConnsMu.Lock()
	conns := make([]*websocket.Conn, 0, len(p.wsConns))
	for c := range p.wsConns {
		conns = append(conns, c)
	}
	p.wsConnsMu.Unlock()
	closeTrackedWSConns(conns, websocket.ClosePolicyViolation, "session invalidated")
}

// SetDeviceIDResolver registers a callback that extracts the authenticated device ID
// from an HTTP request without introducing an import cycle with internal/auth.
func (p *Proxy) SetDeviceIDResolver(fn func(r *http.Request) string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.deviceIDResolver = fn
	p.mu.Unlock()
}

func (p *Proxy) resolveDeviceID(r *http.Request) string {
	if p == nil || r == nil {
		return ""
	}
	p.mu.RLock()
	fn := p.deviceIDResolver
	p.mu.RUnlock()
	if fn == nil {
		return ""
	}
	return strings.TrimSpace(fn(r))
}

// trackDeviceStream increments the active WebSocket stream count for (deviceID, cascadeID)
// and returns a cleanup callback to decrement it on disconnect.
func (p *Proxy) trackDeviceStream(deviceID, cascadeID string) func() {
	deviceID = strings.TrimSpace(deviceID)
	cascadeID = strings.TrimSpace(cascadeID)
	if p == nil || deviceID == "" || cascadeID == "" {
		return func() {}
	}
	p.deviceStreamsMu.Lock()
	if p.deviceStreams == nil {
		p.deviceStreams = make(map[string]map[string]int)
	}
	byCascade := p.deviceStreams[deviceID]
	if byCascade == nil {
		byCascade = make(map[string]int)
		p.deviceStreams[deviceID] = byCascade
	}
	byCascade[cascadeID]++
	p.deviceStreamsMu.Unlock()

	return func() {
		p.deviceStreamsMu.Lock()
		if byCascade := p.deviceStreams[deviceID]; byCascade != nil {
			if byCascade[cascadeID] <= 1 {
				delete(byCascade, cascadeID)
			} else {
				byCascade[cascadeID]--
			}
			if len(byCascade) == 0 {
				delete(p.deviceStreams, deviceID)
			}
		}
		p.deviceStreamsMu.Unlock()
	}
}

// HasActiveDeviceStream reports whether deviceID currently holds an open live stream
// WebSocket for cascadeID (meaning the foreground app is already updating Live Activity locally).
func (p *Proxy) HasActiveDeviceStream(deviceID, cascadeID string) bool {
	deviceID = strings.TrimSpace(deviceID)
	cascadeID = strings.TrimSpace(cascadeID)
	if p == nil || deviceID == "" || cascadeID == "" {
		return false
	}
	p.deviceStreamsMu.RLock()
	defer p.deviceStreamsMu.RUnlock()
	return p.deviceStreams[deviceID][cascadeID] > 0
}

// HasActiveDeviceConnection reports whether deviceID currently holds any open foreground
// WebSocket connection (e.g. /gateway/events, chat stream, terminal, or RPC mux) to this proxy.
func (p *Proxy) HasActiveDeviceConnection(deviceID string) bool {
	deviceID = strings.TrimSpace(deviceID)
	if p == nil || deviceID == "" {
		return false
	}
	p.wsConnsMu.Lock()
	defer p.wsConnsMu.Unlock()
	for _, dev := range p.wsConnDevices {
		if dev == deviceID {
			return true
		}
	}
	return false
}

// streamingHTTPClient returns a timeout-free HTTP client suitable for long-lived Connect streams,
// falling back to a cloned mediumClient/shortClient transport in struct-literal unit tests.
func (p *Proxy) streamingHTTPClient() *http.Client {
	if p.streamClient != nil {
		return p.streamClient
	}
	if p.mediumClient != nil {
		cp := *p.mediumClient
		cp.Timeout = 0
		return &cp
	}
	if p.shortClient != nil {
		cp := *p.shortClient
		cp.Timeout = 0
		return &cp
	}
	return nil
}

// trajectoryHTTPClient returns an HTTP client with generous headroom (60s) for fetching
// potentially huge GetCascadeTrajectory responses (tens or hundreds of MiB), while preserving
// custom test transports when unit tests only initialize mediumClient or shortClient.
func (p *Proxy) trajectoryHTTPClient() *http.Client {
	if p.longClient != nil && (p.mediumClient == nil || p.longClient.Transport == p.mediumClient.Transport) {
		return p.longClient
	}
	if p.mediumClient != nil {
		cp := *p.mediumClient
		if cp.Timeout > 0 && cp.Timeout < 60*time.Second {
			cp.Timeout = 60 * time.Second
		}
		return &cp
	}
	if p.longClient != nil {
		return p.longClient
	}
	if p.shortClient != nil {
		return p.shortClient
	}
	return http.DefaultClient
}

// Shutdown gracefully closes all tracked WebSocket connections and releases upstream resources.
// Must be called before http.Server.Shutdown to allow hijacked connections to drain.
func (p *Proxy) Shutdown() {
	p.mu.Lock()
	warmCancel := p.modelsWarmCancel
	p.modelsWarmCancel = nil
	p.mu.Unlock()
	if warmCancel != nil {
		warmCancel()
	}
	p.stopManagedQueueWatcher()
	p.stopUpstreamLaunchProbes()
	p.cancelPendingPermissionRestore()
	p.streamHub.StopAll()
	p.agentStateHub.StopAll()
	p.summariesHub.StopAll()
	p.cancelAllCloneJobs()
	p.cancelAllRemoteJobs()
	_ = defaultProjectActivity.Flush()

	p.wsConnsMu.Lock()
	conns := make([]*websocket.Conn, 0, len(p.wsConns))
	for c := range p.wsConns {
		conns = append(conns, c)
	}
	p.wsConnsMu.Unlock()

	closeTrackedWSConns(conns, websocket.CloseGoingAway, "gateway shutting down")

	if p.transport != nil {
		p.transport.CloseIdleConnections()
	}
}

// fileTypeNormalizeLimitBytes bounds in-memory buffering in ReverseProxy.ModifyResponse
// for file-type enum normalization; larger responses fall back to streaming passthrough.
var fileTypeNormalizeLimitBytes int64 = 16 * 1024 * 1024

// scheduleUpstreamHubTransition serializes reactive hub connect/disconnect notifications with a
// monotonic generation guard so a stale disconnect goroutine can never tear down a newer upstream.
// If a disconnect or process change is coalesced before running, hubPendingForceRestart ensures the
// next connect forces full teardown + restart even when the new upstream reuses the same port.
func (p *Proxy) scheduleUpstreamHubTransition(port int, ensureStarted bool, forceRestart bool) {
	if port == 0 || forceRestart {
		p.hubPendingForceRestart.Store(true)
	}
	gen := p.hubTransitionGen.Add(1)
	safeGo("proxy.upstreamHubTransition", func() {
		p.hubTransitionMu.Lock()
		defer p.hubTransitionMu.Unlock()
		if p.hubTransitionGen.Load() != gen {
			return
		}
		force := forceRestart || p.hubPendingForceRestart.Swap(false)
		p.agentStateHub.OnUpstreamChanged(p, port, force)
		p.summariesHub.OnUpstreamChanged(p, port, force)
		if ensureStarted && port > 0 {
			p.summariesHub.EnsureStarted(p, port)
		}
	})
}

func (p *Proxy) updateUpstream(info inspector.InstanceInfo) {
	if !info.IsHealthy || info.Port <= 0 {
		p.mu.Lock()
		wasConnected := p.activePort != 0
		prevWarmCancel := p.modelsWarmCancel
		p.modelsWarmCancel = nil
		p.activeProxy = nil
		p.activePort = 0
		p.activeScheme = ""
		p.activeToken = ""
		p.mu.Unlock()
		if prevWarmCancel != nil {
			prevWarmCancel()
		}
		if p.transport != nil {
			p.transport.CloseIdleConnections()
		}
		p.invalidateDesktopRPCCaches()
		if wasConnected {
			p.invalidateAllTrajectories()
			p.invalidateProjectsCache()
			p.invalidateDesktopRemoteUpdateCache()
			p.scheduleUpstreamHubTransition(0, false, true)
		}
		return
	}

	if info.AppDataDir != "" {
		cleanedDir := filepath.Clean(strings.TrimSpace(info.AppDataDir))
		p.mu.Lock()
		p.activeDataDir = cleanedDir
		scope := p.dataDirScope
		p.mu.Unlock()
		if scope == inspector.ScopeAny {
			setActiveAntigravityDataDir(cleanedDir)
		}
	}
	p.invalidateDesktopRemoteUpdateCache()

	p.mu.Lock()

	scheme := info.UpstreamScheme()
	targetURL, _ := url.Parse(fmt.Sprintf("%s://127.0.0.1:%d", scheme, info.Port))
	rp := httputil.NewSingleHostReverseProxy(targetURL)
	if p.transport != nil {
		rp.Transport = p.transport
	} else if p.mediumClient != nil && p.mediumClient.Transport != nil {
		rp.Transport = p.mediumClient.Transport
	}
	token := info.CSRFToken
	port := info.Port

	rp.FlushInterval = -1 // Flush immediately to deliver streaming responses without buffering
	rp.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, err error) {
		if errors.Is(err, context.Canceled) || errors.Is(req.Context().Err(), context.Canceled) {
			// Client disconnected or canceled the request (e.g. page navigation or switching tabs)
			return
		}
		slog.Warn(fmt.Sprintf("[Proxy] Upstream proxy error for %s %s", req.Method, req.URL.Path), "err", err)
		p.triggerBackgroundRescanOnUpstreamError(port)
		rw.Header().Set(HeaderMgyError, ErrCodeUpstreamProxyError)
		rw.WriteHeader(http.StatusBadGateway)
	}

	originalDirector := rp.Director

	rp.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = fmt.Sprintf("127.0.0.1:%d", port)
		req.Header.Set("x-codeium-csrf-token", token)
		if req.Header.Get("Connect-Protocol-Version") == "" {
			req.Header.Set("Connect-Protocol-Version", "1")
		}
		// Ask upstream not to compress (best-effort; HTTP/2 may ignore this)
		req.Header.Del("Accept-Encoding")
	}

	// Decompress gzip responses from upstream so browsers can parse JSON directly.
	// The Antigravity language_server (HTTP/2) may compress regardless of Accept-Encoding.
	rp.ModifyResponse = func(resp *http.Response) error {
		if resp.Request != nil && resp.Request.URL != nil {
			path := resp.Request.URL.Path

			needsModification := resp.StatusCode == http.StatusOK &&
				(strings.HasSuffix(path, "/ReadDir") || strings.HasSuffix(path, "/StatUri") ||
					strings.HasSuffix(path, "/GetFileDetails") || strings.HasSuffix(path, "/FindFiles"))

			if resp.StatusCode == http.StatusOK && isL10nRPCPath(path) &&
				strings.Contains(resp.Header.Get("Content-Type"), "json") {
				if err := localizeRPCResponse(resp); err != nil {
					return err
				}
			}

			if needsModification {
				maxFileTypeNormalizeBytes := fileTypeNormalizeLimitBytes
				if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
					gzReader, err := GetGzipReader(resp.Body)
					if err != nil {
						return err
					}
					resp.Body = &pooledGzipReadCloser{gz: gzReader, body: resp.Body}
					resp.Header.Del("Content-Encoding")
					resp.Header.Del("Content-Length")
					resp.ContentLength = -1
				}

				buf := GetHugeBuffer()
				_, readErr := buf.ReadFrom(io.LimitReader(resp.Body, maxFileTypeNormalizeBytes+1))
				if readErr != nil {
					PutHugeBuffer(buf)
					return readErr
				}
				if int64(buf.Len()) > maxFileTypeNormalizeBytes {
					// Exceeds 16 MiB normalize cap: stream already-read prefix + remaining body without unbounded buffering.
					prefix := make([]byte, buf.Len())
					copy(prefix, buf.Bytes())
					PutHugeBuffer(buf)
					origBody := resp.Body
					resp.Header.Del("Content-Length")
					resp.ContentLength = -1
					resp.Body = struct {
						io.Reader
						io.Closer
					}{
						Reader: io.MultiReader(bytes.NewReader(prefix), origBody),
						Closer: origBody,
					}
				} else {
					raw := make([]byte, buf.Len())
					copy(raw, buf.Bytes())
					PutHugeBuffer(buf)
					_ = resp.Body.Close()
					norm := normalizeFileTypes(raw)
					resp.Body = io.NopCloser(bytes.NewReader(norm))
					resp.ContentLength = int64(len(norm))
					resp.Header.Set("Content-Length", strconv.Itoa(len(norm)))
				}
			}
		}
		if resp.StatusCode >= 400 {
			peekAndAnnotateUpstreamError(resp)
		}
		return nil
	}

	prevPort, prevScheme, prevToken := p.activePort, p.activeScheme, p.activeToken
	wasEverConnected := p.lastConnectedPort != 0
	sameProcessInstance := p.lastConnectedPort == port &&
		inspector.NormalizeScheme(p.lastConnectedScheme) == scheme &&
		p.lastConnectedToken == token &&
		(info.PID == 0 || p.lastConnectedPID == 0 || p.lastConnectedPID == info.PID)
	upstreamSwitched := prevPort != 0 && (prevPort != port || inspector.NormalizeScheme(prevScheme) != scheme || prevToken != token)
	reconnectedNewInstance := wasEverConnected && !sameProcessInstance
	endpointChanged := prevPort != port || inspector.NormalizeScheme(prevScheme) != scheme || prevToken != token

	p.activeProxy = rp
	p.activePort = port
	p.activeScheme = scheme
	p.activeToken = token
	p.lastConnectedPID = info.PID
	p.lastConnectedPort = port
	p.lastConnectedScheme = scheme
	p.lastConnectedToken = token
	var (
		prevWarmCancel context.CancelFunc
		warmCtx        context.Context
	)
	if upstreamSwitched || !sameProcessInstance {
		prevWarmCancel = p.modelsWarmCancel
		var warmCancel context.CancelFunc
		warmCtx, warmCancel = context.WithCancel(context.Background())
		p.modelsWarmCancel = warmCancel
	}
	p.mu.Unlock()

	if prevWarmCancel != nil {
		prevWarmCancel()
	}
	p.userStatusMu.Lock()
	p.cachedUserEmail = ""
	p.cachedUserName = ""
	p.cachedUserPort = 0
	p.cachedUserAt = time.Time{}
	p.userStatusMu.Unlock()
	if endpointChanged || !sameProcessInstance {
		p.invalidateDesktopRPCCaches()
	}
	p.invalidateAllTrajectories()
	p.invalidateProjectsCache()
	p.onUpstreamConnectedResetLaunch()
	if upstreamSwitched || !sameProcessInstance {
		p.builtinPrimaryRejected.Store(false)
		gen := liveModels.invalidate()
		if p.mediumClient != nil {
			safeGo("proxy.ensureLiveModels", func() {
				p.ensureLiveModelsForGen(warmCtx, gen)
			})
		}
		if upstreamSwitched || reconnectedNewInstance {
			if p.transport != nil {
				p.transport.CloseIdleConnections()
			}
			ClearDesktopStaticCache()
			cockpit.InvalidateQuotaCache()
			if p.shortClient != nil {
				probePort, probeToken := port, token
				safeGo("proxy.refreshUserStatus", func() {
					p.probeUserStatusAfterReconnect(warmCtx, probePort, probeToken)
				})
			}
		}
	}
	if endpointChanged || !sameProcessInstance {
		p.events.requestCheck()
		p.scheduleUpstreamHubTransition(port, true, !sameProcessInstance)
	}
	if verboseRPC {
		slog.Info(fmt.Sprintf("[Proxy] Updated upstream proxy to %s://127.0.0.1:%d", scheme, port))
	}

	// 升级自检：读取这个实例的二进制方法清单，判断哪些功能可用（后台执行，不阻塞切换）
	if !sameProcessInstance {
		safeGo("proxy.refreshCompatibility", func() {
			p.refreshCompatibility(info)
		})
	}

	// Only reset eager historical trajectory sync state & desktop bundle cache when connecting
	// to a genuinely new language_server instance. Reconnecting to the exact same PID+Port+CSRFToken
	// after a transient timeout must NOT re-blast 200 LoadTrajectory RPCs into an overloaded server.
	if !sameProcessInstance {
		ResetHistoricalSyncState()
	}
	if port > 0 && p.shortClient != nil && (!sameProcessInstance || !HasSyncedHistoricalTrajectories(port)) {
		prt, tok := port, token
		safeGo("proxy.syncHistoricalTrajectories", func() {
			_ = p.SyncHistoricalTrajectories(prt, tok)
		})
	}

	if !sameProcessInstance {
		ClearDesktopStaticCache()
		if port > 0 && p.mediumClient != nil {
			prt, tok := port, token
			safeGo("proxy.warmupDesktopStatic", func() {
				p.WarmupDesktopStatic(prt, tok)
			})
		}
	}
}

// ServeHTTP handles incoming HTTP requests.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w = wrapLangResponseWriter(w, r)
	// Gateway meta APIs
	if r.URL.Path == "/gateway/status" {
		p.handleStatus(w, r)
		return
	}
	if r.URL.Path == "/gateway/bootstrap" {
		p.handleBootstrap(w, r)
		return
	}
	if r.URL.Path == "/gateway/diagnostics/logs" {
		p.handleDiagnosticLogs(w, r)
		return
	}
	if r.URL.Path == "/gateway/diagnostics/client-reports" {
		p.handleClientDiagnosticReports(w, r)
		return
	}
	if r.URL.Path == "/gateway/rescan" {
		p.handleRescan(w, r)
		return
	}
	if r.URL.Path == "/gateway/upstream/launch" {
		p.HandleUpstreamLaunch(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/messages" {
		p.handleCascadeMessages(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/touch" || r.URL.Path == "/gateway/cascade/invalidate" {
		p.handleCascadeTouch(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/focus" {
		p.handleFocusSession(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/stream" {
		p.HandleCascadeStream(w, r)
		return
	}
	if r.URL.Path == "/gateway/events" {
		p.HandleEvents(w, r)
		return
	}
	if r.URL.Path == "/gateway/projects/alias" {
		p.HandleProjectAlias(w, r)
		return
	}
	if r.URL.Path == "/gateway/projects/archive" {
		p.HandleProjectArchive(w, r)
		return
	}
	if r.URL.Path == "/gateway/projects/create" {
		p.HandleCreateProject(w, r)
		return
	}
	if r.URL.Path == "/gateway/projects" {
		p.HandleProjects(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/new" {
		p.HandleCreateCascade(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/interaction" {
		p.HandleCascadeInteraction(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/task/stop" {
		p.handleCascadeTaskStop(w, r)
		return
	}
	if r.URL.Path == "/gateway/tasks/background" {
		p.HandleListBackgroundTasks(w, r)
		return
	}
	if r.URL.Path == "/gateway/tasks/background/log" {
		p.HandleBackgroundTaskLog(w, r)
		return
	}
	if r.URL.Path == "/gateway/subagent/stop" {
		p.HandleSubagentStop(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/revert/preview" {
		p.HandleCascadeRevertPreview(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/revert/execute" {
		p.HandleCascadeRevertExecute(w, r)
		return
	}
	if r.URL.Path == "/gateway/slash-commands" {
		p.HandleSlashCommands(w, r)
		return
	}
	if r.URL.Path == "/gateway/workflow-templates" {
		p.HandleWorkflowTemplates(w, r)
		return
	}
	if r.URL.Path == "/gateway/launchpad-shortcuts" {
		p.HandleLaunchpadShortcuts(w, r)
		return
	}
	if r.URL.Path == "/gateway/models" {
		p.HandleModels(w, r)
		return
	}
	if r.URL.Path == "/gateway/model-preferences" {
		p.HandleModelPreferences(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/changes" {
		p.HandleCascadeChanges(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/chapters" {
		p.HandleCascadeChapters(w, r)
		return
	}
	if r.URL.Path == "/gateway/git/status" {
		p.HandleGitStatus(w, r)
		return
	}
	if r.URL.Path == "/gateway/git/commit" {
		p.HandleGitCommit(w, r)
		return
	}
	if r.URL.Path == "/gateway/git/push" {
		p.HandleGitPush(w, r)
		return
	}

	// Swarm endpoints (Antigravity 2.31+)
	if r.URL.Path == "/gateway/swarm" {
		p.HandleGetSwarm(w, r)
		return
	}
	if r.URL.Path == "/gateway/swarm/feedback" {
		p.HandleSwarmFeedback(w, r)
		return
	}
	if r.URL.Path == "/gateway/swarm/nudge" {
		p.HandleSwarmNudge(w, r)
		return
	}

	// Plugins endpoints (Antigravity 2.31+ / 2.35+ permission grants)
	if r.URL.Path == "/gateway/plugins" {
		p.HandleGetPlugins(w, r)
		return
	}
	if r.URL.Path == "/gateway/plugins/install" {
		p.HandleInstallPlugin(w, r)
		return
	}
	if r.URL.Path == "/gateway/plugins/grants/revoke" {
		p.HandleRevokePluginPermissionGrant(w, r)
		return
	}
	if r.URL.Path == "/gateway/plugins/updates/dismiss" {
		p.HandleDismissPluginUpdates(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/archive" {
		p.HandleArchiveCascade(w, r)
		return
	}
	if r.URL.Path == "/gateway/conversations/archived" {
		p.HandleGetArchivedConversations(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/proceed/dismiss" {
		p.HandleDismissProceed(w, r)
		return
	}
	if r.URL.Path == "/gateway/cascade/attention/dismiss" {
		p.HandleDismissAttention(w, r)
		return
	}

	// Automations endpoints (GetSidecars / schedule)
	if r.URL.Path == "/gateway/automations" {
		p.HandleGetAutomations(w, r)
		return
	}
	if r.URL.Path == "/gateway/automations/manage" {
		p.HandleManageAutomation(w, r)
		return
	}
	if r.URL.Path == "/gateway/automations/update" {
		p.HandleUpdateAutomation(w, r)
		return
	}
	if r.URL.Path == "/gateway/automations/logs" {
		p.HandleGetAutomationLogs(w, r)
		return
	}

	if r.URL.Path == "/gateway/rpc-mux" {
		p.HandleRPCMux(w, r)
		return
	}

	// Phase 3 native feature routes
	switch {
	case r.URL.Path == "/gateway/context/mentions":
		p.HandleContextMentions(w, r)
		return
	case r.URL.Path == "/gateway/cascade/fork":
		p.HandleCascadeFork(w, r)
		return
	case r.URL.Path == "/gateway/worktree/pr":
		p.HandleWorktreePR(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/gateway/worktree/"):
		p.HandleWorktree(w, r)
		return
	case r.URL.Path == "/gateway/projects/clone":
		p.HandleCloneGitHubRepo(w, r)
		return
	case r.URL.Path == "/gateway/projects/clone/status":
		p.HandleCloneGitHubRepoStatus(w, r)
		return
	case r.URL.Path == "/gateway/projects/clone/cancel":
		p.HandleCloneGitHubRepoCancel(w, r)
		return
	case r.URL.Path == "/gateway/fs/dirs":
		p.HandleListLocalDirs(w, r)
		return
	case r.URL.Path == "/gateway/fs/mkdir":
		p.HandleCreateLocalDir(w, r)
		return
	case r.URL.Path == "/gateway/permissions":
		p.HandlePermissions(w, r)
		return
	case r.URL.Path == "/gateway/cascade/permissions":
		p.HandleCascadePermissions(w, r)
		return
	case r.URL.Path == "/gateway/memories":
		p.HandleMemories(w, r)
		return
	case r.URL.Path == "/gateway/hooks",
		r.URL.Path == "/gateway/hooks/toggle":
		p.HandleLifecycleHooks(w, r)
		return
	case r.URL.Path == "/gateway/terminals",
		r.URL.Path == "/gateway/terminal/create",
		r.URL.Path == "/gateway/terminal/input",
		r.URL.Path == "/gateway/terminal/close":
		p.HandleTerminals(w, r)
		return
	case r.URL.Path == "/gateway/terminal/stream":
		p.HandleTerminalStream(w, r)
		return
	case r.URL.Path == "/gateway/cascade/task/background":
		p.HandleSendStepsToBackground(w, r)
		return
	case r.URL.Path == "/gateway/subagent/message":
		p.HandleSubagentMessage(w, r)
		return
	case r.URL.Path == "/gateway/subagent/browser",
		r.URL.Path == "/gateway/subagent/browser/skip",
		r.URL.Path == "/gateway/subagent/browser/whitelist":
		p.HandleBrowserSubagent(w, r)
		return
	case r.URL.Path == "/gateway/audio/dictate":
		p.HandleAudioDictate(w, r)
		return
	case r.URL.Path == "/gateway/narration":
		p.HandleNarration(w, r)
		return
	case r.URL.Path == "/gateway/mcp/states",
		r.URL.Path == "/gateway/mcp/toggle",
		r.URL.Path == "/gateway/mcp/refresh":
		p.HandleMcpManage(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/gateway/mcp/app/"):
		p.HandleMcpApp(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/gateway/sidecar-ui/"):
		p.HandleSidecarUI(w, r)
		return
	case r.URL.Path == "/gateway/automations/create",
		r.URL.Path == "/gateway/automations/delete":
		p.HandleAutomationCreateDelete(w, r)
		return
	case r.URL.Path == "/gateway/git/branches",
		r.URL.Path == "/gateway/git/checkout",
		r.URL.Path == "/gateway/git/discard":
		p.HandleGitExtra(w, r)
		return
	case r.URL.Path == "/gateway/projects/trust":
		p.HandleProjectTrust(w, r)
		return
	case r.URL.Path == "/gateway/github/pull-requests":
		p.HandleGitHubPullRequests(w, r)
		return
	case r.URL.Path == "/gateway/btw/start",
		r.URL.Path == "/gateway/btw/reply",
		r.URL.Path == "/gateway/btw/cancel",
		r.URL.Path == "/gateway/btw/promote",
		r.URL.Path == "/gateway/btw/list",
		r.URL.Path == "/gateway/btw/status":
		p.HandleBtw(w, r)
		return
	case r.URL.Path == "/gateway/ai-assist/prefs":
		p.HandleAIAssistPrefs(w, r)
		return
	case r.URL.Path == "/gateway/ai-assist/translate":
		p.HandleAIAssistTranslate(w, r)
		return
	case r.URL.Path == "/gateway/ai-assist/models":
		p.HandleAIAssistModels(w, r)
		return
	case r.URL.Path == "/gateway/file-limits":
		p.HandleFileLimits(w, r)
		return
	case r.URL.Path == "/gateway/ai-assist/logs":
		p.HandleAIAssistLogs(w, r)
		return
	case r.URL.Path == "/gateway/conversation-order":
		p.HandleConversationOrder(w, r)
		return
	case r.URL.Path == "/gateway/ui-preferences":
		p.HandleUIPreferences(w, r)
		return
	case r.URL.Path == "/gateway/account/gemini-api-key":
		p.HandleGeminiApiKey(w, r)
		return
	case r.URL.Path == "/gateway/drafts":
		p.HandleDrafts(w, r)
		return
	case r.URL.Path == "/gateway/queue-mode":
		p.HandleQueueMode(w, r)
		return
	case r.URL.Path == "/gateway/queue-mode/dispatch":
		p.HandleQueueModeDispatch(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/api/v1/attachments/"):
		p.HandleAttachmentRead(w, r)
		return
	// Phase 4 native feature routes (BrowserViewer, Remoting/SSH, Marketplace, Plugin/MCP OAuth, Desktop Update, Code Search, Artifact Snapshots, Worktree PR, Star)
	case strings.HasPrefix(r.URL.Path, "/gateway/browser/"):
		p.HandleBrowserViewer(w, r)
		return
	case r.URL.Path == "/gateway/remotes",
		strings.HasPrefix(r.URL.Path, "/gateway/remotes/"),
		r.URL.Path == "/gateway/environments":
		p.HandleRemotes(w, r)
		return
	case r.URL.Path == "/gateway/remote/move-project":
		p.HandleRemoteMoveProject(w, r)
		return
	case r.URL.Path == "/gateway/remote/skills":
		p.HandleRemoteSkills(w, r)
		return
	case r.URL.Path == "/gateway/remote/plugins":
		p.HandleRemotePlugins(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/gateway/marketplace/"):
		p.HandleMarketplace(w, r)
		return
	case r.URL.Path == "/gateway/plugins/delete",
		strings.HasPrefix(r.URL.Path, "/gateway/plugins/auth/"):
		p.HandlePluginManageExtra(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/gateway/mcp/oauth/"),
		r.URL.Path == "/gateway/oauth/callback-forward":
		p.HandleMcpOAuth(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/gateway/desktop/"):
		p.HandleDesktopUpdate(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/gateway/self/"):
		p.HandleGatewaySelfUpdate(w, r)
		return
	case r.URL.Path == "/gateway/search/code",
		r.URL.Path == "/gateway/search/files":
		p.HandleWorkspaceSearch(w, r)
		return
	case r.URL.Path == "/gateway/artifacts/snapshots":
		p.HandleArtifactSnapshots(w, r)
		return
	case r.URL.Path == "/gateway/cascade/star":
		p.HandleStarCascade(w, r)
		return
	case r.URL.Path == "/gateway/cascade/mute":
		p.HandleMuteCascade(w, r)
		return
	}

	// WebSocket upgrade routes
	if r.URL.Path == "/connect-websocket" {
		p.HandleWebSocket(w, r)
		return
	}
	if r.URL.Path == "/voice/ws" {
		p.HandleVoiceWebSocket(w, r)
		return
	}
	if r.URL.Path == "/voice/health" {
		p.handleVoiceHealth(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/voice/") {
		p.handleVoiceHTTPProxy(w, r)
		return
	}

	// ConnectRPC proxy route (prefixed with /api/ or direct proto service prefix)
	if strings.HasPrefix(r.URL.Path, "/api/") ||
		strings.HasPrefix(r.URL.Path, "/exa.language_server_pb.") ||
		strings.HasPrefix(r.URL.Path, "/exa.browser_viewer_pb.") ||
		strings.HasPrefix(r.URL.Path, "/exa.remoting.") ||
		strings.HasPrefix(r.URL.Path, "/product.v1.") {
		p.handleRpcProxy(w, r)
		return
	}

	// Artifacts proxy route
	if strings.HasPrefix(r.URL.Path, "/static/artifacts/") {
		p.handleArtifactProxy(w, r)
		return
	}

	// Desktop static asset fallback
	if IsDesktopStaticPath(r.URL.Path) {
		p.HandleDesktopStatic(w, r)
		return
	}

	http.NotFound(w, r)
}

// validateUpstreamProxySubpath ensures reverse-proxied subpaths (such as /voice/* and
// /static/artifacts/*) stay strictly confined under prefix without traversal, raw-path
// percent-encoding tricks (%2e/%2f/%5c/%00), backslashes, or non-canonical segments.
func validateUpstreamProxySubpath(u *url.URL, prefix string) (string, bool) {
	if u == nil || prefix == "" || !strings.HasPrefix(prefix, "/") || !strings.HasSuffix(prefix, "/") {
		return "", false
	}
	rawPath := u.RawPath
	if rawPath != "" {
		if strings.ContainsAny(rawPath, "\x00\r\n\\") {
			return "", false
		}
		lowerRaw := strings.ToLower(rawPath)
		if strings.Contains(lowerRaw, "%2e") ||
			strings.Contains(lowerRaw, "%2f") ||
			strings.Contains(lowerRaw, "%5c") ||
			strings.Contains(lowerRaw, "%00") {
			return "", false
		}
	}
	p := u.Path
	if p == "" || strings.ContainsAny(p, "\x00\r\n\\") || strings.Contains(p, "//") {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "." || seg == ".." {
			return "", false
		}
	}
	if path.Clean(p) != p {
		return "", false
	}
	if !strings.HasPrefix(p, prefix) || len(p) <= len(prefix) {
		return "", false
	}
	return p, true
}

// handleVoiceHTTPProxy proxies non-WebSocket /voice/* HTTP endpoints (such as /voice/chats)
// directly to the active Antigravity language_server.
func (p *Proxy) handleVoiceHTTPProxy(w http.ResponseWriter, r *http.Request) {
	cleanPath, ok := validateUpstreamProxySubpath(r.URL, "/voice/")
	if !ok {
		http.Error(w, "Invalid voice path", http.StatusBadRequest)
		return
	}
	p.mu.RLock()
	rp := p.activeProxy
	p.mu.RUnlock()
	if rp == nil {
		_, _, rp = p.ensureActiveUpstream(r.Context())
	}
	if rp == nil {
		p.writeUpstreamUnavailable(w)
		return
	}
	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = cleanPath
	fwdReq.URL.RawPath = ""
	rp.ServeHTTP(w, fwdReq)
}

// SetActiveStream records the currently connected active cascade stream on mobile.
func (p *Proxy) SetActiveStream(cascadeID, title string) {
	p.activeStreamMu.Lock()
	defer p.activeStreamMu.Unlock()
	p.activeStreamCascadeID = cascadeID
	p.activeStreamTitle = title
}

// ClearActiveStream clears the active cascade stream if matching the disconnecting cascade.
func (p *Proxy) ClearActiveStream(cascadeID string) {
	p.activeStreamMu.Lock()
	defer p.activeStreamMu.Unlock()
	if p.activeStreamCascadeID == cascadeID {
		p.activeStreamCascadeID = ""
		p.activeStreamTitle = ""
	}
}

// ActiveStream returns the currently active cascade ID and title, if any.
func (p *Proxy) ActiveStream() (string, string) {
	p.activeStreamMu.RLock()
	defer p.activeStreamMu.RUnlock()
	return p.activeStreamCascadeID, p.activeStreamTitle
}

func (p *Proxy) registerStreamTouchListener(cascadeID string) (<-chan struct{}, func()) {
	p.streamListenersMu.Lock()
	defer p.streamListenersMu.Unlock()
	if p.streamListeners == nil {
		p.streamListeners = make(map[string][]chan struct{})
	}
	ch := make(chan struct{}, 1)
	p.streamListeners[cascadeID] = append(p.streamListeners[cascadeID], ch)
	cleanup := func() {
		p.streamListenersMu.Lock()
		defer p.streamListenersMu.Unlock()
		listeners := p.streamListeners[cascadeID]
		for i, l := range listeners {
			if l == ch {
				p.streamListeners[cascadeID] = append(listeners[:i], listeners[i+1:]...)
				break
			}
		}
		if len(p.streamListeners[cascadeID]) == 0 {
			delete(p.streamListeners, cascadeID)
		}
	}
	return ch, cleanup
}

func (p *Proxy) notifyStreamTouch(cascadeID string) {
	p.streamListenersMu.Lock()
	defer p.streamListenersMu.Unlock()
	if p.streamListeners == nil {
		return
	}
	for _, ch := range p.streamListeners[cascadeID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (p *Proxy) notifyAllStreamTouch() {
	p.streamListenersMu.Lock()
	defer p.streamListenersMu.Unlock()
	if p.streamListeners == nil {
		return
	}
	for _, listeners := range p.streamListeners {
		for _, ch := range listeners {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

func publicInstanceInfo(info *inspector.InstanceInfo) *inspector.InstanceInfo {
	if info == nil {
		return nil
	}
	cp := *info
	cp.CSRFToken = ""
	return &cp
}

// SetGatewayIdentity configures the stable gateway ID and display name exposed by /gateway/status.
func (p *Proxy) SetGatewayIdentity(id, name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gatewayID = strings.TrimSpace(id)
	p.gatewayName = strings.TrimSpace(name)
}

// GatewayIdentity returns the configured (gatewayID, gatewayName).
func (p *Proxy) GatewayIdentity() (string, string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.gatewayID, p.gatewayName
}

// GatewayBootstrapResponse aggregates the cold-boot handshake payloads
// (/gateway/status, /gateway/models, /gateway/file-limits) into a single RTT.
type GatewayBootstrapResponse struct {
	OK         bool              `json:"ok"`
	Status     GatewayStatus     `json:"status"`
	Models     ModelsResponse    `json:"models"`
	FileLimits FileTransferPrefs `json:"fileLimits"`
}

func (p *Proxy) buildStatusPayload(r *http.Request) GatewayStatus {
	var cur *inspector.InstanceInfo
	if p.insp != nil {
		cur = p.insp.Current()
	}
	status := "disconnected"
	upstreamReason := ""
	canLaunchUpstream := false
	launchTarget := ""
	launchState := ""
	if cur != nil && cur.IsHealthy {
		status = "connected"
	} else {
		upstreamReason = p.upstreamFailureReason()
		capInfo := p.inspectUpstreamLaunchCapability(true)
		if upstreamReason == inspector.ReasonAntigravityNotRunning && capInfo.CanLaunch {
			canLaunchUpstream = true
			launchTarget = capInfo.Target
			if capInfo.State != "" && capInfo.State != "idle" {
				launchState = capInfo.State
			}
		} else if upstreamReason == inspector.ReasonLSNotReady && capInfo.State == "launching" {
			launchTarget = capInfo.Target
			launchState = "launching"
		}
	}

	activeID, activeTitle := p.ActiveStream()
	gwID, gwName := p.GatewayIdentity()
	wantSummary := r != nil && (r.URL.Query().Get("summary") == "1" || strings.EqualFold(r.URL.Query().Get("summary"), "true"))
	var summary *GatewaySummary
	if status == "connected" {
		reqCtx := context.Background()
		if r != nil {
			reqCtx = r.Context()
		}
		summary = p.computeGatewaySummary(reqCtx, wantSummary)
	}

	cloudBackend := ""
	if status == "connected" {
		cloudBackend = p.CloudBackend()
	}

	return GatewayStatus{
		Status:                status,
		OS:                    runtime.GOOS,
		Platform:              runtime.GOOS,
		GatewayID:             gwID,
		GatewayName:           gwName,
		GatewayVersion:        p.GatewayVersion(),
		GatewayArch:           runtime.GOARCH,
		Summary:               summary,
		Upstream:              publicInstanceInfo(cur),
		UpstreamReason:        upstreamReason,
		CanLaunchUpstream:     canLaunchUpstream,
		LaunchTarget:          launchTarget,
		LaunchState:           launchState,
		ActiveStreamCascadeID: activeID,
		ActiveStreamTitle:     activeTitle,
		Timestamp:             time.Now(),
		UnifiedCursor:         p.ArbitrateCursor(),
		Compat:                p.currentCompatibility(cur),
		CloudConversations:    cloudBackend != "",
		CloudBackend:          cloudBackend,
	}
}

func (p *Proxy) maybeWakeStatusBackgroundRescan(status string) {
	if status == "connected" || p.insp == nil {
		return
	}
	if r, ok := p.insp.(inspector.InitialScanReporter); ok && !r.HasCompletedInitialScan() {
		return
	}
	// Wake a non-blocking singleflight ForceScan (never auto-launches Antigravity) so clients
	// polling /gateway/status or /gateway/bootstrap after a computer-side restart/account switch
	// recover immediately instead of waiting out Inspector's 40s exponential backoff.
	p.triggerBackgroundRescan()
}

func (p *Proxy) handleStatus(w http.ResponseWriter, r *http.Request) {
	payload := p.buildStatusPayload(r)
	p.maybeWakeStatusBackgroundRescan(payload.Status)
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// handleBootstrap serves GET /gateway/bootstrap, concurrently collecting the proxy-owned
// cold-boot handshake payloads (status, models, fileLimits) in-process in a single RTT.
func (p *Proxy) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	forceRefresh := r.URL.Query().Get("refresh") == "1"
	modelsCtx, cancelModels := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancelModels()

	var (
		statusResp GatewayStatus
		modelsResp ModelsResponse
		wg         sync.WaitGroup
	)
	wg.Add(2)
	safeGo("bootstrap.status", func() {
		defer wg.Done()
		statusResp = p.buildStatusPayload(r)
	})
	safeGo("bootstrap.models", func() {
		defer wg.Done()
		modelsResp = p.buildModelsPayload(modelsCtx, forceRefresh)
	})
	limitsResp := GetActiveFileTransferPrefs()
	wg.Wait()
	p.maybeWakeStatusBackgroundRescan(statusResp.Status)

	data, err := json.Marshal(GatewayBootstrapResponse{
		OK:         true,
		Status:     statusResp,
		Models:     modelsResp,
		FileLimits: limitsResp,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func (p *Proxy) handleCascadeTouch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cascadeID := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
	if cascadeID == "" && r.Body != nil {
		var body struct {
			CascadeID string `json:"cascadeId"`
		}
		// SEC-4: Limit body to prevent OOM (cascadeId is always short).
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
		cascadeID = strings.TrimSpace(body.CascadeID)
	}
	if cascadeID != "" {
		ClearTrajectoryCache(cascadeID)
		MarkCascadeMutated(cascadeID, 4*time.Second)
		ClearPendingMessagesCache(cascadeID)
		p.notifyStreamTouch(cascadeID)
		if verboseRPC {
			slog.Info(fmt.Sprintf("[Proxy] Cascade cache invalidated and stream notified via touch API: %s", shortCascadeID(cascadeID)))
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}

func (p *Proxy) handleRescan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	info := p.triggerForceScan()
	status := "failed"
	upstreamReason := ""
	if info != nil && info.IsHealthy && info.Port > 0 {
		status = "connected"
		p.mu.RLock()
		curPort := p.activePort
		sameInst := p.lastConnectedPort == info.Port &&
			p.lastConnectedToken == info.CSRFToken &&
			(info.PID == 0 || p.lastConnectedPID == 0 || p.lastConnectedPID == info.PID)
		p.mu.RUnlock()
		if curPort == 0 {
			p.updateUpstream(*info)
		} else if !sameInst {
			ResetHistoricalSyncState()
			prt, tok := info.Port, info.CSRFToken
			safeGo("proxy.statusSyncHistorical", func() {
				_ = p.SyncHistoricalTrajectories(prt, tok)
			})
		}
	} else {
		upstreamReason = p.upstreamFailureReason()
	}

	data, err := json.Marshal(GatewayStatus{
		Status:         status,
		Upstream:       publicInstanceInfo(info),
		UpstreamReason: upstreamReason,
		Timestamp:      time.Now(),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}
