package relay

import (
	"errors"
	"io"
	"strings"
	"time"

	"github.com/hashicorp/yamux"
)

const (
	// CloseCodeIdleStandby is a private-use WebSocket close code (RFC 6455 4000-4999)
	// sent by mgy-relay when gently evicting a long-idle eco-capable gateway tunnel so
	// new clients transition into standby/dormant mode instead of churning failover or
	// activating Cloudflare fallback.
	CloseCodeIdleStandby = 4000

	// HeaderKeepAliveSec advertises the server-selected single-layer WebSocket keepalive
	// cadence (in seconds) to eco-capable default-tenant clients during handshake.
	HeaderKeepAliveSec = "X-Mgy-Relay-Keepalive-Sec"

	// ecoDirectWSPingInterval / ecoDirectWSPongWait keep direct VPS NAT mappings alive
	// safely below typical 60s consumer router UDP/TCP idle timeouts while eliminating
	// redundant dual-layer (12s yamux + 25s WS) keepalive churn.
	ecoDirectWSPingInterval = 45 * time.Second
	ecoDirectWSPongWait     = 115 * time.Second

	// ecoCFWSPingInterval / ecoCFWSPongWait stay safely under Cloudflare's 100s idle timeout.
	ecoCFWSPingInterval = 35 * time.Second
	ecoCFWSPongWait     = 90 * time.Second

	// Default server-side idle eviction policy (applies ONLY to eco-capable clients).
	defaultIdleEvictTimeout       = 7 * 24 * time.Hour
	defaultIdleEvictSweepInterval = 5 * time.Minute
	defaultIdleEvictHighWaterPct  = 75
	defaultHighWaterMinIdle       = 10 * time.Minute

	// Default client-side eco/idle parameters.
	defaultEcoRefreshInterval = 24 * time.Hour
	wsCloseControlTimeout     = 1 * time.Second
)

// ErrIdleStandby signals that the relay server gently closed the tunnel with
// CloseCodeIdleStandby (4000) because the tunnel had no business traffic.
var ErrIdleStandby = errors.New("relay_idle_standby")

// ecoYamuxConfig disables yamux's redundant periodic KeepAlive loop for eco-capable
// tunnels while keeping explicit on-demand yamux.Session.Ping() (used by slot liveness
// probes and congestion watchdog) fully functional. Transport keepalive is handled by
// wsNetConn's single-layer WebSocket Ping/Pong.
func ecoYamuxConfig() *yamux.Config {
	cfg := defaultYamuxConfig()
	cfg.LogOutput = io.Discard
	cfg.EnableKeepAlive = false
	return cfg
}

// isBusinessProxyPath returns true for real client/mobile/web traffic routed through a
// tunnel, excluding lightweight health probes so periodic monitoring or RelayPoolResolver
// health checks do not artificially keep otherwise abandoned tunnels marked "active".
func isBusinessProxyPath(rawPath string) bool {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return true
	}
	if idx := strings.IndexByte(p, '?'); idx >= 0 {
		p = p[:idx]
	}
	switch p {
	case "/healthz", "/readyz":
		return false
	default:
		return true
	}
}
