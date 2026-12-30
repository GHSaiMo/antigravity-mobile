package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/auth"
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
	CanStopUpstream       bool                    `json:"can_stop_upstream,omitempty"`
	StopTarget            string                  `json:"stop_target,omitempty"`
	StopState             string                  `json:"stop_state,omitempty"`
	ActiveStreamCascadeID string                  `json:"active_stream_cascade_id,omitempty"`
	ActiveStreamTitle     string                  `json:"active_stream_title,omitempty"`
	Timestamp             time.Time               `json:"timestamp"`
	UnifiedCursor         *UnifiedCursor          `json:"unified_cursor,omitempty"`
	// Compat tells the apps which features the running Antigravity still supports.
	Compat *Compatibility `json:"compat,omitempty"`
	// CloudConversations reports whether the connected upstream has an active cloud conversation backend.
	CloudConversations bool   `json:"cloud_conversations,omitempty"`
	CloudBackend       string `json:"cloud_backend,omitempty"`
	// CanDelegatePair reports whether the authenticated caller is a root mobile device allowed to
	// issue one-time delegated pairing codes for additional devices via /api/v1/auth/device-pair-session.
	CanDelegatePair bool `json:"can_delegate_pair,omitempty"`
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

// CascadeReadSyncSink is an optional extension of NotificationSink invoked when
// a conversation is opened or marked read (via UpdateConversationAnnotations,
// mobile focus, or Desktop .pbtxt annotations), allowing the notifier to
// immediately dismiss any retained completed/failed Live Activity.
type CascadeReadSyncSink interface {
	OnCascadeRead(cascadeID string, readAt time.Time)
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
	activeIsCLI         bool
	lastConnectedPID    int
	lastConnectedPort   int
	lastConnectedScheme string
	lastConnectedToken  string
	modelsWarmCancel    context.CancelFunc
	notifier            NotificationSink
	gatewayID           string
	gatewayName         string
	gatewayVersion      string
	canDelegatePairFn   func(*http.Request) bool
	selfRestartFn       func(binaryPath string)
	selfRestartMode     string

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

	slashCache         slashCommandCache
	compat             compatState
	autoCompact        autoCompactTracker
	ephemeralWarmupMu  sync.RWMutex
	ephemeralWarmupIDs map[string]time.Time

	// allTrajectories shares one GetAllCascadeTrajectories response across Watcher, list polls and lookups.
	allTrajectories allTrajectoriesSnapshot

	// enrichedList caches enriched GetAllCascadeTrajectories responses (for ETag/304) and tracks
	// per-cascade baselines for /gateway/events?delta=1 incremental summaries_delta push.
	enrichedList        enrichedListCache
	enrichedListFlights flightGroup[enrichedListFlightResult]

	bgProbeOverflowMu      sync.Mutex
	bgProbeOverflowRunning bool
	bgProbeOverflowPending []probeCandidate
	bgProbeOverflowPort    int
	bgProbeOverflowToken   string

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

	activeSideQuestionMu  sync.Mutex
	activeSideQuestionMap map[string]watchedSideQuestion

	deviceIDResolver func(r *http.Request) string
	deviceValidator  func(deviceID string) bool

	// Ephemeral single-conversation scoped guest share wiring.
	guestShares           *auth.GuestShareStore
	guestDisconnectE2EE   func(deviceID string)
	guestRevokeSessions   func(deviceID string)
	guestBaseURLForReq    func(r *http.Request) string
	guestRelayWebDisabled bool
	deviceStreamsMu  sync.RWMutex
	deviceStreams    map[string]map[string]int // deviceID -> cascadeID -> active WS stream count

	streamListenersMu sync.Mutex
	streamListeners   map[string][]chan struct{}

	queueWatcherOnce sync.Once
	queueStopCh      chan struct{}
	queueStopOnce    sync.Once
	queueStopped     bool
	queueWatcherDone chan struct{}

	schedWatcherOnce sync.Once
	schedStopCh      chan struct{}
	schedStopOnce    sync.Once
	schedStopped     bool
	schedWatcherDone chan struct{}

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

	projectsCacheMu          sync.RWMutex
	lastReadProjectsResp     []byte
	lastReadProjectsAt       time.Time
	lastReadProjectsDiskFP   string
	lastReadProjectsArchived map[string]bool
	cachedProjectsKey        string
	cachedProjectsList       []ProjectItem
	cachedProjectsAt         time.Time
	cachedProjectsDiskFP     string
	projectArchiveOverrides  map[string]projectArchiveOverride
	projectsFlights          flightGroup[[]ProjectItem]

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
	// the last observed live account email & subscription tier to detect external IDE/Cockpit
	// account switches and same-email subscription tier changes (e.g. Pro -> Free).
	userStatusMu             sync.RWMutex
	cachedUserEmail          string
	cachedUserName           string
	cachedUserPort           int
	cachedUserAt             time.Time
	lastObservedAccountEmail string
	lastObservedAccountTier  string
	lastModelTierRecheckAt   time.Time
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
	oauthLoopbackStates  map[oauthLoopbackKey]*oauthLoopbackStateBinding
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
	lsModelResponseHook        func(ctx context.Context, prompt, modelEnum string) (string, error)
	titleWriteHook             func(ctx context.Context, cascadeID, title string) error
	sideQuestionTitleWriteHook func(ctx context.Context, parentCascadeID, sideCascadeID, title string) error
	ciActions                  githubActionsState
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
		schedStopCh:          make(chan struct{}),
	}
	p.events.rev = uint64(time.Now().UnixNano()&0xfffffff) + 1
	p.events.accountEpoch = cockpit.CurrentAccountEpoch()
	p.events.syncedCockpitEpoch = true
	if scoped, ok := insp.(interface{ TargetScope() inspector.TargetScope }); ok {
		p.dataDirScope = scoped.TargetScope()
	}
	p.resumePersistedManagedQueues()
	p.resumePersistedScheduledPrompts()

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

// fallbackUpstreamHTTPClient is used only when a Proxy instance was constructed without
// explicit timeout-tiered clients (e.g. partial test structs). Unlike http.DefaultClient,
// it bypasses HTTP_PROXY via localtls.DialContext, trusts loopback self-signed TLS, refuses
// non-loopback dials, and enforces a bounded timeout so upstream calls cannot hang forever.
var fallbackUpstreamHTTPClient = &http.Client{
	Timeout: 60 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig:     localtls.ClientConfig(),
		DialContext:         localtls.DialContext,
		ForceAttemptHTTP2:   true,
		DisableCompression:  true,
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
	},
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
	return fallbackUpstreamHTTPClient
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
	p.stopScheduledPromptWatcher()
	p.stopUpstreamLaunchProbes()
	p.cancelPendingPermissionRestore()
	p.streamHub.StopAll()
	p.agentStateHub.StopAll()
	p.summariesHub.StopAll()
	p.cancelAllCloneJobs()
	p.cancelAllRemoteJobs()
	p.titleTranslator.stopTimers()
	p.stepDetailTranslator.stopTimers()
	p.liveTextTranslator.stopTimers()
	p.translationLogs.close()
	clearBackgroundTasksCache(p)
	invalidateAdminControlsCache(p)
	_ = defaultProjectActivity.Flush()
	_ = defaultSummaryEnrichment.Flush()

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
	if r.URL.Path == "/gateway/upstream/stop" {
		p.HandleUpstreamStop(w, r)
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
	case r.URL.Path == "/gateway/dev-preview/ports":
		p.HandleDevPreviewPorts(w, r)
		return
	case strings.HasPrefix(r.URL.Path, "/gateway/dev-preview/"):
		p.HandleDevPreviewProxy(w, r)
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
	case r.URL.Path == "/gateway/github/actions/runs":
		p.HandleGitHubActionsRuns(w, r)
		return
	case r.URL.Path == "/gateway/github/actions/watch":
		p.HandleGitHubActionsWatch(w, r)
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
	case r.URL.Path == "/gateway/auto-compact/trigger":
		p.HandleAutoCompactTrigger(w, r)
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
	case r.URL.Path == "/gateway/scheduled-prompts",
		strings.HasPrefix(r.URL.Path, "/gateway/scheduled-prompts/"):
		p.HandleScheduledPrompts(w, r)
		return
	case r.URL.Path == "/gateway/voice/settings":
		p.HandleVoiceSettings(w, r)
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

// SetDelegatePairChecker configures the per-request capability predicate reported as
// `can_delegate_pair` in /gateway/status responses.
func (p *Proxy) SetDelegatePairChecker(fn func(*http.Request) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.canDelegatePairFn = fn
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
	canStopUpstream := false
	stopTarget := ""
	stopState := ""
	if cur != nil && cur.IsHealthy {
		status = "connected"
		stopCap := p.inspectUpstreamStopCapability(cur, true)
		if stopCap.CanStop {
			canStopUpstream = true
			stopTarget = stopCap.Target
			if stopCap.State != "" && stopCap.State != "idle" {
				stopState = stopCap.State
			}
		}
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
	if status == "connected" && wantSummary {
		reqCtx := context.Background()
		if r != nil {
			reqCtx = r.Context()
		}
		summary = p.computeGatewaySummary(reqCtx, true)
	}

	cloudBackend := ""
	if status == "connected" {
		cloudBackend = p.CloudBackend()
	}

	p.mu.RLock()
	delegateCheck := p.canDelegatePairFn
	p.mu.RUnlock()
	canDelegatePair := false
	if r != nil && delegateCheck != nil {
		canDelegatePair = delegateCheck(r)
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
		CanStopUpstream:       canStopUpstream,
		StopTarget:            stopTarget,
		StopState:             stopState,
		ActiveStreamCascadeID: activeID,
		ActiveStreamTitle:     activeTitle,
		Timestamp:             time.Now(),
		UnifiedCursor:         p.ArbitrateCursor(),
		Compat:                p.currentCompatibility(cur),
		CloudConversations:    cloudBackend != "",
		CloudBackend:          cloudBackend,
		CanDelegatePair:       canDelegatePair,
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
			prt, tok := info.Port, info.CSRFToken
			if p.resetHistoricalSyncStateIfActive(prt, tok) {
				safeGo("proxy.statusSyncHistorical", func() {
					_ = p.syncHistoricalTrajectories(prt, tok, true)
				})
			}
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
