package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/relay"
	"antigravity-mobile/internal/securefile"
)

const (
	tunnelActivityFilename = "tunnel_activity.json"

	tunnelIdleModeAuto = "auto" // L0 active <-> L1 eco single-slot -> L2 dormant
	tunnelIdleModeEco  = "eco"  // L0 active <-> L1 eco single-slot (never auto-dormant)
	tunnelIdleModeOff  = "off"  // legacy full-speed behavior (still honors Close 4000 without failover storms)

	defaultRelayEcoIdleDelay     = 30 * time.Minute
	defaultUnpairedSleepAfter    = 24 * time.Hour
	defaultAbandonRemoteDays     = 14
	defaultAbandonLocalAGDays    = 7
	defaultMaxRemoteIdleDays     = 30
	defaultUpgradeGraceWindow    = 24 * time.Hour
	defaultLifecycleTickInterval = 5 * time.Minute
	defaultActivityPersistMinGap = 10 * time.Minute
	defaultServerStandbyRetry    = 60 * time.Minute
)

// tunnelLifecycleConfig controls the gateway's L0/L1/L2 public relay lifecycle policy.
type tunnelLifecycleConfig struct {
	Mode                string
	EcoIdleDelay        time.Duration
	EcoRefreshInterval  time.Duration
	UnpairedSleepAfter  time.Duration
	AbandonRemoteAfter  time.Duration
	AbandonLocalAGAfter time.Duration
	MaxRemoteIdleAfter  time.Duration
	UpgradeGraceWindow  time.Duration
	TickInterval        time.Duration
	Headless            bool
	CustomRelay         bool
}

func loadTunnelLifecycleConfig(headless, isCustomRelay bool) tunnelLifecycleConfig {
	cfg := tunnelLifecycleConfig{
		Mode:                tunnelIdleModeAuto,
		EcoIdleDelay:        defaultRelayEcoIdleDelay,
		EcoRefreshInterval:  24 * time.Hour,
		UnpairedSleepAfter:  defaultUnpairedSleepAfter,
		AbandonRemoteAfter:  time.Duration(defaultAbandonRemoteDays) * 24 * time.Hour,
		AbandonLocalAGAfter: time.Duration(defaultAbandonLocalAGDays) * 24 * time.Hour,
		MaxRemoteIdleAfter:  time.Duration(defaultMaxRemoteIdleDays) * 24 * time.Hour,
		UpgradeGraceWindow:  defaultUpgradeGraceWindow,
		TickInterval:        defaultLifecycleTickInterval,
		Headless:            headless,
		CustomRelay:         isCustomRelay,
	}
	if isCustomRelay {
		// Self-hosted BYO-Relay defaults to eco single-slot without auto-dormant unless opted in.
		cfg.Mode = tunnelIdleModeEco
	}

	if rawMode := strings.ToLower(strings.TrimSpace(os.Getenv("MGY_TUNNEL_IDLE_MODE"))); rawMode != "" {
		switch rawMode {
		case tunnelIdleModeAuto, tunnelIdleModeEco, tunnelIdleModeOff:
			cfg.Mode = rawMode
		case "0", "false", "disabled", "none":
			cfg.Mode = tunnelIdleModeOff
		case "1", "true", "on":
			cfg.Mode = tunnelIdleModeAuto
		}
	}

	if rawEco := strings.TrimSpace(os.Getenv("MGY_RELAY_ECO_IDLE")); rawEco != "" {
		lower := strings.ToLower(rawEco)
		if lower == "0" || lower == "off" || lower == "false" || lower == "none" {
			cfg.EcoIdleDelay = 0
		} else if d, err := time.ParseDuration(rawEco); err == nil {
			if d <= 0 {
				cfg.EcoIdleDelay = 0
			} else {
				cfg.EcoIdleDelay = d
			}
		}
	}

	if rawUnpaired := strings.TrimSpace(os.Getenv("MGY_TUNNEL_UNPAIRED_SLEEP")); rawUnpaired != "" {
		lower := strings.ToLower(rawUnpaired)
		if lower == "0" || lower == "off" || lower == "false" {
			cfg.UnpairedSleepAfter = 0
		} else if d, err := time.ParseDuration(rawUnpaired); err == nil {
			if d <= 0 {
				cfg.UnpairedSleepAfter = 0
			} else {
				cfg.UnpairedSleepAfter = d
			}
		}
	}

	if rawDays := strings.TrimSpace(os.Getenv("MGY_TUNNEL_ABANDON_REMOTE_DAYS")); rawDays != "" {
		if n, err := strconv.Atoi(rawDays); err == nil {
			if n <= 0 {
				cfg.AbandonRemoteAfter = 0
			} else {
				cfg.AbandonRemoteAfter = time.Duration(n) * 24 * time.Hour
			}
		}
	}

	if rawDays := strings.TrimSpace(os.Getenv("MGY_TUNNEL_ABANDON_LOCAL_DAYS")); rawDays != "" {
		if n, err := strconv.Atoi(rawDays); err == nil {
			if n <= 0 {
				cfg.AbandonLocalAGAfter = 0
			} else {
				cfg.AbandonLocalAGAfter = time.Duration(n) * 24 * time.Hour
			}
		}
	}

	if rawDays := strings.TrimSpace(os.Getenv("MGY_TUNNEL_MAX_IDLE_DAYS")); rawDays != "" {
		if n, err := strconv.Atoi(rawDays); err == nil {
			if n <= 0 {
				cfg.MaxRemoteIdleAfter = 0
			} else {
				cfg.MaxRemoteIdleAfter = time.Duration(n) * 24 * time.Hour
			}
		}
	}

	if rawGrace := strings.TrimSpace(os.Getenv("MGY_TUNNEL_UPGRADE_GRACE")); rawGrace != "" {
		if d, err := time.ParseDuration(rawGrace); err == nil && d >= 0 {
			cfg.UpgradeGraceWindow = d
		}
	}

	return cfg
}

type tunnelActivityRecord struct {
	FirstStartedAt time.Time `json:"first_started_at"`
	LastRemoteAt   time.Time `json:"last_remote_at,omitempty"`
	LastAGSeenAt   time.Time `json:"last_ag_seen_at,omitempty"`
	DormantReason  string    `json:"dormant_reason,omitempty"`
	DormantSince   time.Time `json:"dormant_since,omitempty"`
}

type tunnelLifecycleDeps struct {
	StatePath            string
	Config               tunnelLifecycleConfig
	AuthStore            *auth.AuthStore
	IsAGRunning          func() bool
	HasActivePushDevices func() bool
	HasOnlineHubNodes    func() bool
	NowFunc              func() time.Time
	Logger               *slog.Logger
}

type relayPoolLifecycleTarget interface {
	NoteBusinessActivity()
	EnterDormant(reason string) bool
	Wake(reason string) bool
	IsDormant() bool
	IsEcoStandby() bool
}

// tunnelLifecycleController coordinates L0 (full-speed), L1 (eco single-slot), and L2 (dormant)
// relay lifecycle transitions across gateway restarts using persistent activity watermarks.
type tunnelLifecycleController struct {
	cfg                  tunnelLifecycleConfig
	statePath            string
	authStore            *auth.AuthStore
	isAGRunning          func() bool
	hasActivePushDevices func() bool
	hasOnlineHubNodes    func() bool
	nowFunc              func() time.Time
	logger               *slog.Logger

	mu             sync.Mutex
	rec            tunnelActivityRecord
	newlyCreated   bool
	lastPersisted  time.Time
	wasAGRunning   bool
	provider       relayPoolLifecycleTarget
	pendingWake    bool
	pendingWakeWhy string
}

func newTunnelLifecycleController(deps tunnelLifecycleDeps) *tunnelLifecycleController {
	nowFn := deps.NowFunc
	if nowFn == nil {
		nowFn = time.Now
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	c := &tunnelLifecycleController{
		cfg:                  deps.Config,
		statePath:            strings.TrimSpace(deps.StatePath),
		authStore:            deps.AuthStore,
		isAGRunning:          deps.IsAGRunning,
		hasActivePushDevices: deps.HasActivePushDevices,
		hasOnlineHubNodes:    deps.HasOnlineHubNodes,
		nowFunc:              nowFn,
		logger:               logger,
	}
	c.loadOrInitLocked(nowFn())
	return c
}

func (c *tunnelLifecycleController) now() time.Time {
	if c != nil && c.nowFunc != nil {
		return c.nowFunc()
	}
	return time.Now()
}

func (c *tunnelLifecycleController) loadOrInitLocked(now time.Time) {
	loaded := false
	if c.statePath != "" {
		if raw, err := os.ReadFile(c.statePath); err == nil && len(raw) > 0 {
			var r tunnelActivityRecord
			if json.Unmarshal(raw, &r) == nil && !r.FirstStartedAt.IsZero() {
				c.rec = r
				loaded = true
			}
		}
	}
	if !loaded {
		c.newlyCreated = true
		c.rec = tunnelActivityRecord{
			FirstStartedAt: now.UTC(),
			LastAGSeenAt:   now.UTC(),
		}
		if latest := c.maxPairedDeviceLastSeen(); !latest.IsZero() {
			c.rec.LastRemoteAt = latest.UTC()
		}
		c.persistLocked(now, true)
	} else {
		if latest := c.maxPairedDeviceLastSeen(); latest.After(c.rec.LastRemoteAt) {
			c.rec.LastRemoteAt = latest.UTC()
		}
		if !c.cfg.Headless && c.isAGRunning != nil && c.isAGRunning() {
			c.wasAGRunning = true
			c.rec.LastAGSeenAt = now.UTC()
		}
	}
}

func (c *tunnelLifecycleController) persistLocked(now time.Time, force bool) {
	if c.statePath == "" {
		return
	}
	if !force && !c.lastPersisted.IsZero() && now.Sub(c.lastPersisted) < defaultActivityPersistMinGap {
		return
	}
	raw, err := json.MarshalIndent(c.rec, "", "  ")
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	if err := securefile.WriteFileAtomic(c.statePath, raw); err != nil {
		return
	}
	c.lastPersisted = now
}

func (c *tunnelLifecycleController) pairedDeviceCount() int {
	if c.authStore == nil {
		return 0
	}
	return len(c.authStore.ListDevices())
}

func (c *tunnelLifecycleController) maxPairedDeviceLastSeen() time.Time {
	if c.authStore == nil {
		return time.Time{}
	}
	var latest time.Time
	for _, dev := range c.authStore.ListDevices() {
		ts := dev.LastSeenAt
		if ts.IsZero() {
			ts = dev.CreatedAt
		}
		if ts.After(latest) {
			latest = ts
		}
	}
	return latest
}

func (c *tunnelLifecycleController) EnableEcoProtocol() bool {
	return c != nil && c.cfg.Mode != tunnelIdleModeOff
}

func (c *tunnelLifecycleController) EcoIdleDelay() time.Duration {
	if c == nil || c.cfg.Mode == tunnelIdleModeOff {
		return 0
	}
	return c.cfg.EcoIdleDelay
}

func (c *tunnelLifecycleController) EcoRefreshInterval() time.Duration {
	if c == nil {
		return 24 * time.Hour
	}
	return c.cfg.EcoRefreshInterval
}

// evaluateDormantReasonLocked checks whether the gateway meets high-confidence dormant criteria.
// Must be called with c.mu held.
func (c *tunnelLifecycleController) evaluateDormantReasonLocked(now time.Time, agRunning bool) string {
	if c.cfg.Mode != tunnelIdleModeAuto {
		return ""
	}
	// Never force dormant during the first UpgradeGraceWindow after state initialization
	// so freshly installed or freshly upgraded gateways have a clean observation window.
	if c.cfg.UpgradeGraceWindow > 0 && now.Sub(c.rec.FirstStartedAt) < c.cfg.UpgradeGraceWindow {
		return ""
	}

	devCount := c.pairedDeviceCount()
	if devCount == 0 {
		if c.cfg.UnpairedSleepAfter > 0 && now.Sub(c.rec.FirstStartedAt) >= c.cfg.UnpairedSleepAfter {
			return "unpaired_idle"
		}
		return ""
	}

	lastRemote := c.rec.LastRemoteAt
	if latest := c.maxPairedDeviceLastSeen(); latest.After(lastRemote) {
		lastRemote = latest.UTC()
		c.rec.LastRemoteAt = lastRemote
	}
	if lastRemote.IsZero() {
		lastRemote = c.rec.FirstStartedAt
	}
	remoteIdle := now.Sub(lastRemote)

	// Rule 2: Abandoned Antigravity + long-unused mobile client (non-headless only).
	if !c.cfg.Headless && !agRunning && c.cfg.AbandonRemoteAfter > 0 && c.cfg.AbandonLocalAGAfter > 0 {
		lastAG := c.rec.LastAGSeenAt
		if lastAG.IsZero() {
			lastAG = c.rec.FirstStartedAt
		}
		if remoteIdle >= c.cfg.AbandonRemoteAfter && now.Sub(lastAG) >= c.cfg.AbandonLocalAGAfter {
			return "abandoned_ag_and_remote"
		}
	}

	// Rule 3: Ultra-long remote inactivity (default 30d), exempted when active desktop push
	// approval flow or online Hub child nodes still require public reachability.
	if c.cfg.MaxRemoteIdleAfter > 0 && remoteIdle >= c.cfg.MaxRemoteIdleAfter {
		if c.cfg.Headless {
			if c.hasOnlineHubNodes != nil && c.hasOnlineHubNodes() {
				return ""
			}
			return "long_remote_idle"
		}
		hasPushProtection := agRunning && c.hasActivePushDevices != nil && c.hasActivePushDevices()
		if !hasPushProtection {
			return "long_remote_idle"
		}
	}

	return ""
}

// ShouldStartDormant returns true on boot when persistent activity history already satisfies
// L2 dormant rules, allowing cold startup to skip Worker registration refresh and VPS probing.
func (c *tunnelLifecycleController) ShouldStartDormant() (bool, string) {
	if c == nil || c.cfg.Mode != tunnelIdleModeAuto {
		return false, ""
	}
	now := c.now()
	agRunning := !c.cfg.Headless && c.isAGRunning != nil && c.isAGRunning()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.newlyCreated {
		return false, ""
	}
	if agRunning {
		c.wasAGRunning = true
		c.rec.LastAGSeenAt = now.UTC()
	}
	reason := c.evaluateDormantReasonLocked(now, agRunning)
	if reason == "" {
		return false, ""
	}
	if c.rec.DormantReason != reason {
		c.rec.DormantReason = reason
		c.rec.DormantSince = now.UTC()
		c.persistLocked(now, true)
	}
	return true, reason
}

// AttachProvider binds the active relay PoolProvider and flushes any wake triggered during startup.
func (c *tunnelLifecycleController) AttachProvider(prov relayPoolLifecycleTarget) {
	if c == nil || prov == nil {
		return
	}
	c.mu.Lock()
	c.provider = prov
	shouldWake := c.pendingWake
	wakeWhy := c.pendingWakeWhy
	c.pendingWake = false
	c.pendingWakeWhy = ""
	c.mu.Unlock()

	if shouldWake {
		prov.Wake(wakeWhy)
	}
}

// NoteRemoteActivity records real client/mobile/web traffic passing through the relay server
// (excluding /healthz and /readyz probes).
func (c *tunnelLifecycleController) NoteRemoteActivity() {
	if c == nil {
		return
	}
	now := c.now()
	c.mu.Lock()
	c.rec.LastRemoteAt = now.UTC()
	c.rec.DormantReason = ""
	c.rec.DormantSince = time.Time{}
	prov := c.provider
	c.persistLocked(now, false)
	c.mu.Unlock()

	if prov != nil {
		prov.NoteBusinessActivity()
	}
}

// NoteDeviceActivity records authenticated device traffic on any interface (including LAN),
// refreshing LastRemoteAt and waking a dormant cloud relay so roaming back outside works seamlessly.
func (c *tunnelLifecycleController) NoteDeviceActivity() {
	if c == nil {
		return
	}
	now := c.now()
	c.mu.Lock()
	c.rec.LastRemoteAt = now.UTC()
	wasDormant := c.rec.DormantReason != ""
	c.rec.DormantReason = ""
	c.rec.DormantSince = time.Time{}
	prov := c.provider
	if prov == nil {
		c.pendingWake = true
		c.pendingWakeWhy = "device_activity"
	}
	c.persistLocked(now, wasDormant)
	c.mu.Unlock()

	if prov != nil {
		if prov.IsDormant() {
			prov.Wake("device_activity")
		} else {
			prov.NoteBusinessActivity()
		}
	}
}

// Wake explicitly wakes the relay tunnel from L2 dormant (or L1 eco standby) mode,
// e.g. on `mgy pair`, pairing completion, or Antigravity restart.
func (c *tunnelLifecycleController) Wake(reason string) {
	if c == nil {
		return
	}
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "manual_wake"
	}
	now := c.now()

	c.mu.Lock()
	wasDormant := c.rec.DormantReason != ""
	c.rec.DormantReason = ""
	c.rec.DormantSince = time.Time{}
	switch cleanReason {
	case "pairing", "pair_session", "device_paired", "device_activity":
		c.rec.LastRemoteAt = now.UTC()
		// Reset FirstStartedAt grace when pairing is explicitly requested on an unpaired gateway
		// so the freshly woken tunnel stays online long enough for the user to scan.
		if c.pairedDeviceCount() == 0 {
			c.rec.FirstStartedAt = now.UTC()
		}
	case "antigravity_started":
		c.rec.LastAGSeenAt = now.UTC()
	}
	prov := c.provider
	if prov == nil {
		c.pendingWake = true
		c.pendingWakeWhy = cleanReason
	}
	c.persistLocked(now, wasDormant || cleanReason == "pairing" || cleanReason == "pair_session" || cleanReason == "device_paired")
	c.mu.Unlock()

	if prov != nil {
		prov.Wake(cleanReason)
	}
}

// HandleServerIdleStandby decides how the gateway reacts when mgy-relay gently evicts an
// idle tunnel with WebSocket close code 4000 (CloseCodeIdleStandby).
// Returning <= 0 transitions PoolProvider directly into L2 dormant; returning > 0 sleeps
// silently without failover before reconnecting in L1 eco single-slot mode.
func (c *tunnelLifecycleController) HandleServerIdleStandby(_ relay.NodeConfig, reason string) time.Duration {
	if c == nil {
		return defaultServerStandbyRetry
	}
	if c.cfg.Mode == tunnelIdleModeOff {
		return jitterStandbyDuration(15 * time.Minute)
	}
	now := c.now()
	agRunning := !c.cfg.Headless && c.isAGRunning != nil && c.isAGRunning()

	c.mu.Lock()
	if agRunning {
		c.rec.LastAGSeenAt = now.UTC()
	}
	devCount := c.pairedDeviceCount()
	dormantReason := c.evaluateDormantReasonLocked(now, agRunning)
	remoteIdle := time.Duration(0)
	if !c.rec.LastRemoteAt.IsZero() {
		remoteIdle = now.Sub(c.rec.LastRemoteAt)
	} else {
		remoteIdle = now.Sub(c.rec.FirstStartedAt)
	}

	enterDormant := false
	if c.cfg.Mode == tunnelIdleModeAuto {
		if dormantReason != "" || devCount == 0 {
			enterDormant = true
		} else if !c.cfg.Headless && !agRunning && remoteIdle >= 24*time.Hour {
			enterDormant = true
		}
	}
	if enterDormant {
		if dormantReason == "" {
			dormantReason = "server_idle_standby"
		}
		c.rec.DormantReason = dormantReason
		c.rec.DormantSince = now.UTC()
		c.persistLocked(now, true)
		c.mu.Unlock()
		c.logger.Info("🌙 [TunnelLifecycle] 收到服务端 4000 空闲下线指令，进入 L2 深度休眠等待本地唤醒",
			"server_reason", reason, "dormant_reason", dormantReason)
		return 0
	}
	c.mu.Unlock()

	return jitterStandbyDuration(defaultServerStandbyRetry)
}

func jitterStandbyDuration(base time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	var b [1]byte
	if _, err := rand.Read(b[:]); err != nil {
		return base
	}
	// Add 0..15% positive jitter to prevent synchronized reconnect waves across evicted gateways.
	extra := time.Duration(int64(base) * int64(b[0]) / (255 * 7))
	return base + extra
}

// Step evaluates one lifecycle tick: tracks local Antigravity health, wakes on local IDE restart,
// and transitions long-idle abandoned gateways into L2 dormant mode.
func (c *tunnelLifecycleController) Step() {
	if c == nil {
		return
	}
	now := c.now()
	agRunning := !c.cfg.Headless && c.isAGRunning != nil && c.isAGRunning()

	c.mu.Lock()
	prevAG := c.wasAGRunning
	c.wasAGRunning = agRunning
	if agRunning {
		c.rec.LastAGSeenAt = now.UTC()
	}
	prov := c.provider
	dormantReason := c.rec.DormantReason

	// Auto-wake if Antigravity starts locally on a gateway that slept due to AG inactivity or server 4000.
	if agRunning && !prevAG && prov != nil && prov.IsDormant() {
		if dormantReason == "abandoned_ag_and_remote" || dormantReason == "server_idle_standby" {
			devCount := c.pairedDeviceCount()
			lastRemote := c.rec.LastRemoteAt
			if latest := c.maxPairedDeviceLastSeen(); latest.After(lastRemote) {
				lastRemote = latest.UTC()
				c.rec.LastRemoteAt = lastRemote
			}
			withinMaxIdle := c.cfg.MaxRemoteIdleAfter <= 0 || lastRemote.IsZero() || now.Sub(lastRemote) < c.cfg.MaxRemoteIdleAfter
			if devCount > 0 && withinMaxIdle {
				c.rec.DormantReason = ""
				c.rec.DormantSince = time.Time{}
				c.persistLocked(now, true)
				c.mu.Unlock()
				c.logger.Info("☀️  [TunnelLifecycle] 检测到本地 Antigravity 已启动，自动唤醒公网中继隧道")
				prov.Wake("antigravity_started")
				return
			}
		}
	}

	if prov != nil && !prov.IsDormant() {
		if reason := c.evaluateDormantReasonLocked(now, agRunning); reason != "" {
			c.rec.DormantReason = reason
			c.rec.DormantSince = now.UTC()
			c.persistLocked(now, true)
			c.mu.Unlock()
			prov.EnterDormant(reason)
			return
		}
	}

	c.persistLocked(now, false)
	c.mu.Unlock()
}

// Run supervises tunnel lifecycle transitions until ctx is canceled.
func (c *tunnelLifecycleController) Run(ctx context.Context) {
	if c == nil || c.cfg.Mode == tunnelIdleModeOff {
		return
	}
	interval := c.cfg.TickInterval
	if interval <= 0 {
		interval = defaultLifecycleTickInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.Step()
		}
	}
}

func isRelayBusinessRequestPath(rawPath string) bool {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return true
	}
	if idx := strings.IndexByte(p, '?'); idx >= 0 {
		p = p[:idx]
	}
	return p != "/healthz" && p != "/readyz"
}

func wrapRelayBusinessActivityHandler(next http.Handler, onActivity func()) http.Handler {
	if next == nil || onActivity == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isRelayBusinessRequestPath(r.URL.Path) {
			onActivity()
		}
		next.ServeHTTP(w, r)
	})
}
