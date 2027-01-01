package relay

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

// ClientConfig configures the embedded mgy reverse-tunnel client.
type ClientConfig struct {
	RelayEndpoint       string // e.g. "wss://relay.jiuge.space/_mgy_tunnel"
	Token               string // signed mgyr1 token
	LocalAddr           string // local gateway address, e.g. "127.0.0.1:58900"
	PublicURL           string
	Subdomain           string
	EnableEcoProtocol   bool
	OnServerIdleStandby func(reason string) time.Duration
	Logger              *slog.Logger
	OnConnected         func()
}

// Client maintains a persistent multiplexed WSS reverse tunnel to mgy-relay
// and forwards incoming streams to the local mgy HTTP/WebSocket gateway.
type Client struct {
	cfg    ClientConfig
	logger *slog.Logger

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
	sess    *yamux.Session
}

// NewClient constructs a managed relay client.
func NewClient(cfg ClientConfig) (*Client, error) {
	cfg.RelayEndpoint = strings.TrimSpace(cfg.RelayEndpoint)
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.LocalAddr = strings.TrimSpace(cfg.LocalAddr)
	if cfg.RelayEndpoint == "" {
		return nil, fmt.Errorf("missing relay endpoint")
	}
	if cfg.Token == "" {
		return nil, fmt.Errorf("missing relay token")
	}
	if cfg.LocalAddr == "" {
		cfg.LocalAddr = "127.0.0.1:58900"
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		cfg:    cfg,
		logger: logger,
	}, nil
}

// Start launches the supervised background relay connection loop.
func (c *Client) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	c.cancel = cancel
	c.done = done
	c.running = true
	go c.runLoop(runCtx, done)
	return nil
}

// Stop terminates the active session and stops reconnection.
func (c *Client) Stop() {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return
	}
	cancel := c.cancel
	sess := c.sess
	done := c.done
	c.running = false
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if sess != nil {
		_ = sess.Close()
	}
	if done != nil {
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
		}
	}
}

func (c *Client) PublicURL() string { return c.cfg.PublicURL }
func (c *Client) Subdomain() string { return c.cfg.Subdomain }
func (c *Client) Mode() string      { return "relay_v1" }

func (c *Client) runLoop(ctx context.Context, done chan struct{}) {
	defer close(done)

	failures := 0
	for {
		if ctx.Err() != nil {
			return
		}
		startedAt := time.Now()
		err := c.connectAndServe(ctx)
		if ctx.Err() != nil {
			return
		}
		if reason, isStandby := isIdleStandbyErr(err); isStandby {
			failures = 0
			delay := 60 * time.Minute
			if c.cfg.OnServerIdleStandby != nil {
				if custom := c.cfg.OnServerIdleStandby(reason); custom > 0 {
					delay = custom
				}
			}
			c.logger.Info("🌙 [Relay] 服务端温和下线空闲隧道（4000），暂停重连", "reason", reason, "retry_in", delay.Round(time.Second))
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		if time.Since(startedAt) >= 30*time.Second {
			failures = 0
		}
		delay := nextClientBackoff(failures)
		failures++
		c.logger.Warn("⚠️  [Relay] 中继连接断开，准备自动重连", "err", err, "retry_in", delay.Round(100*time.Millisecond))

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (c *Client) connectAndServe(ctx context.Context) error {
	dialer := websocket.Dialer{
		Proxy:             http.ProxyFromEnvironment,
		TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
		HandshakeTimeout:  15 * time.Second,
		ReadBufferSize:    32 << 10,
		WriteBufferSize:   32 << 10,
		WriteBufferPool:   relayClientWSWriteBufferPool,
		EnableCompression: false,
	}
	hdr := http.Header{}
	hdr.Set("Authorization", "Bearer "+c.cfg.Token)
	if c.cfg.EnableEcoProtocol {
		hdr.Set("User-Agent", "Multigravity-RelayClient/1.1")
	} else {
		hdr.Set("User-Agent", "Multigravity-RelayClient/1.0")
	}

	dialURL := c.cfg.RelayEndpoint
	if c.cfg.EnableEcoProtocol {
		if u, uErr := url.Parse(dialURL); uErr == nil {
			q := u.Query()
			q.Set("eco", "1")
			u.RawQuery = q.Encode()
			dialURL = u.String()
		}
	}

	ws, resp, err := dialer.DialContext(ctx, dialURL, hdr)
	if err != nil && ctx.Err() == nil && (resp == nil || resp.StatusCode != http.StatusUnauthorized) && !hasEnvProxyForURL(dialURL) {
		if proxyURL := resolveRelayFallbackProxy(dialURL); proxyURL != nil {
			if resp != nil {
				_ = resp.Body.Close()
			}
			if c.logger != nil {
				c.logger.Info("🌐 [Relay] 直连中继失败，自动回退本地代理重试", "proxy", proxyURL.Redacted())
			}
			proxyDialer := websocket.Dialer{
				Proxy:             http.ProxyURL(proxyURL),
				TLSClientConfig:   &tls.Config{MinVersion: tls.VersionTLS12},
				HandshakeTimeout:  15 * time.Second,
				ReadBufferSize:    32 << 10,
				WriteBufferSize:   32 << 10,
				WriteBufferPool:   relayClientWSWriteBufferPool,
				EnableCompression: false,
			}
			ws, resp, err = proxyDialer.DialContext(ctx, dialURL, hdr)
		}
	}
	if err != nil {
		safeErr := redactDialErr(err)
		if resp != nil {
			defer resp.Body.Close()
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return fmt.Errorf("dial relay (HTTP %d): %w (%s)", resp.StatusCode, safeErr, strings.TrimSpace(string(body)))
		}
		return fmt.Errorf("dial relay: %w", safeErr)
	}
	serverKeepAliveSec := parseKeepAliveSecHeader(resp)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	wsOpts := wsConnOptions{
		enableWakeDetect: true,
		onWake: func(gap time.Duration) {
			if c.logger != nil {
				c.logger.Info("⏰ [Relay] 检测到主机休眠唤醒，立即探活中继隧道", "sleep_gap", gap.Round(time.Second))
			}
		},
	}
	var ycfg *yamux.Config
	if c.cfg.EnableEcoProtocol && serverKeepAliveSec > 0 {
		pingDur := time.Duration(serverKeepAliveSec) * time.Second
		pongWait := pingDur*2 + 25*time.Second
		if pongWait < 90*time.Second {
			pongWait = 90 * time.Second
		}
		wsOpts.pingInterval = pingDur
		wsOpts.pongWait = pongWait
		ycfg = ecoYamuxConfig()
	} else {
		ycfg = defaultYamuxConfig()
	}
	wsc := newWSNetConnWithOptions(ws, wsOpts)
	sess, err := yamux.Client(wsc, ycfg)
	if err != nil {
		_ = wsc.Close()
		return fmt.Errorf("init yamux client: %w", err)
	}

	c.mu.Lock()
	c.sess = sess
	c.mu.Unlock()
	defer func() {
		_ = sess.Close()
		_ = wsc.Close()
		c.mu.Lock()
		if c.sess == sess {
			c.sess = nil
		}
		c.mu.Unlock()
	}()

	sessionDone := make(chan struct{})
	defer close(sessionDone)
	go func() {
		select {
		case <-ctx.Done():
			_ = sess.Close()
		case <-sessionDone:
		}
	}()

	c.logger.Info("✅ [Relay] 专属中继隧道连接就绪", "url", c.cfg.PublicURL)
	if c.cfg.OnConnected != nil {
		c.cfg.OnConnected()
	}

	for {
		stream, err := sess.AcceptStream()
		if err != nil {
			if code, reason := wsc.CloseCode(); code == CloseCodeIdleStandby {
				return &idleStandbyError{Reason: reason}
			}
			return err
		}
		go c.pipeToLocal(ctx, stream)
	}
}

func (c *Client) pipeToLocal(ctx context.Context, stream *yamux.Stream) {
	pipeStreamToTCP(ctx, stream, c.cfg.LocalAddr)
}

func nextClientBackoff(failures int) time.Duration {
	if failures < 0 {
		failures = 0
	}
	if failures > 6 {
		failures = 6
	}
	base := 500 * time.Millisecond << failures
	if base > 30*time.Second {
		base = 30 * time.Second
	}
	var jb [1]byte
	if _, err := rand.Read(jb[:]); err == nil {
		delta := (int64(jb[0]) - 128) * int64(base) / 640
		base = time.Duration(int64(base) + delta)
	}
	if base < 300*time.Millisecond {
		base = 300 * time.Millisecond
	}
	return base
}
