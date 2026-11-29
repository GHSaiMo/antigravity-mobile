package relay

import (
	"io"
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	wsPingInterval      = 25 * time.Second // well below Cloudflare's 100s idle timeout
	wsPongWait          = 75 * time.Second
	wsWriteWait         = 15 * time.Second
	wsWakeCheckInterval = 5 * time.Second  // lightweight clock-jump check cadence for client tunnels
	wsWakeJumpThreshold = 25 * time.Second // forward jump beyond check interval signals OS sleep/wake
	wsWakeProbeTimeout  = 4 * time.Second  // fast ping/pong probe window right after wake
)

type wsConnOptions struct {
	enableWakeDetect  bool
	pingInterval      time.Duration
	pongWait          time.Duration
	writeWait         time.Duration
	wakeCheckInterval time.Duration
	wakeJumpThreshold time.Duration
	wakeProbeTimeout  time.Duration
	nowFunc           func() time.Time
	onWake            func(gap time.Duration)
}

// detectSleepWakeJump compares elapsed wall-clock and monotonic time between ticks.
// macOS/Linux pause the monotonic clock during sleep while wall clock jumps forward;
// some Windows sleep states advance both. Checking max(wallGap, monoGap) catches both
// while ignoring backward NTP clock adjustments.
func detectSleepWakeJump(lastWall, lastMono, now time.Time, tickInterval, threshold time.Duration) (time.Duration, bool) {
	if threshold <= 0 {
		return 0, false
	}
	wallGap := now.Round(0).Sub(lastWall)
	monoGap := now.Sub(lastMono)
	gap := wallGap
	if monoGap > gap {
		gap = monoGap
	}
	if gap >= tickInterval+threshold {
		return gap, true
	}
	return 0, false
}

// wsNetConn adapts a gorilla/websocket.Conn into a streaming net.Conn for yamux multiplexing,
// with automatic WebSocket Ping/Pong keepalives to survive Cloudflare Edge idle timeouts.
type wsNetConn struct {
	ws *websocket.Conn

	opts wsConnOptions

	readMu sync.Mutex
	reader io.Reader

	writeMu sync.Mutex
	closed  bool
	done    chan struct{}
	once    sync.Once
}

func newWSNetConn(ws *websocket.Conn) *wsNetConn {
	return newWSNetConnWithOptions(ws, wsConnOptions{})
}

func newWSNetConnWithOptions(ws *websocket.Conn, opts wsConnOptions) *wsNetConn {
	if opts.pingInterval <= 0 {
		opts.pingInterval = wsPingInterval
	}
	if opts.pongWait <= 0 {
		opts.pongWait = wsPongWait
	}
	if opts.writeWait <= 0 {
		opts.writeWait = wsWriteWait
	}
	if opts.wakeCheckInterval <= 0 {
		opts.wakeCheckInterval = wsWakeCheckInterval
	}
	if opts.wakeJumpThreshold <= 0 {
		opts.wakeJumpThreshold = wsWakeJumpThreshold
	}
	if opts.wakeProbeTimeout <= 0 {
		opts.wakeProbeTimeout = wsWakeProbeTimeout
	}
	if opts.nowFunc == nil {
		opts.nowFunc = time.Now
	}

	c := &wsNetConn{
		ws:   ws,
		opts: opts,
		done: make(chan struct{}),
	}
	_ = ws.SetReadDeadline(time.Now().Add(opts.pongWait))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(opts.pongWait))
	})
	ws.SetPingHandler(func(appData string) error {
		_ = ws.SetReadDeadline(time.Now().Add(opts.pongWait))
		c.writeMu.Lock()
		defer c.writeMu.Unlock()
		if c.closed {
			return net.ErrClosed
		}
		_ = ws.SetWriteDeadline(time.Now().Add(opts.writeWait))
		return ws.WriteMessage(websocket.PongMessage, []byte(appData))
	})
	initialNow := opts.nowFunc()
	go c.pingLoop(initialNow)
	return c
}

func (c *wsNetConn) sendPing(writeTimeout time.Duration) error {
	c.writeMu.Lock()
	if c.closed {
		c.writeMu.Unlock()
		return net.ErrClosed
	}
	_ = c.ws.SetWriteDeadline(time.Now().Add(writeTimeout))
	err := c.ws.WriteMessage(websocket.PingMessage, nil)
	c.writeMu.Unlock()
	return err
}

func (c *wsNetConn) pingLoop(initialNow time.Time) {
	if !c.opts.enableWakeDetect {
		ticker := time.NewTicker(c.opts.pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-c.done:
				return
			case <-ticker.C:
				if err := c.sendPing(c.opts.writeWait); err != nil {
					_ = c.Close()
					return
				}
			}
		}
	}

	checkInterval := c.opts.wakeCheckInterval
	if checkInterval > c.opts.pingInterval {
		checkInterval = c.opts.pingInterval
	}
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	lastMono := initialNow
	lastWall := initialNow.Round(0)
	lastPingAt := initialNow

	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			now := c.opts.nowFunc()
			if gap, jumped := detectSleepWakeJump(lastWall, lastMono, now, checkInterval, c.opts.wakeJumpThreshold); jumped {
				lastMono = now
				lastWall = now.Round(0)
				lastPingAt = now
				if c.opts.onWake != nil {
					c.opts.onWake(gap)
				}
				// Tighten read deadline and send an immediate probe ping:
				// - dead/half-open tunnel tears down within wakeProbeTimeout (~4s) instead of waiting wsPongWait (75s)
				// - healthy tunnel replies Pong and restores wsPongWait with zero dropped connection
				_ = c.ws.SetReadDeadline(time.Now().Add(c.opts.wakeProbeTimeout))
				if err := c.sendPing(c.opts.wakeProbeTimeout); err != nil {
					_ = c.Close()
					return
				}
				continue
			}

			lastMono = now
			lastWall = now.Round(0)
			if now.Sub(lastPingAt) >= c.opts.pingInterval {
				lastPingAt = now
				if err := c.sendPing(c.opts.writeWait); err != nil {
					_ = c.Close()
					return
				}
			}
		}
	}
}

func (c *wsNetConn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()

	for {
		if c.reader == nil {
			msgType, r, err := c.ws.NextReader()
			if err != nil {
				return 0, err
			}
			_ = c.ws.SetReadDeadline(time.Now().Add(c.opts.pongWait))
			if msgType != websocket.BinaryMessage {
				// Drain unexpected non-binary frames cleanly
				_, _ = io.Copy(io.Discard, r)
				continue
			}
			c.reader = r
		}

		n, err := c.reader.Read(p)
		if err == io.EOF {
			c.reader = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (c *wsNetConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if c.closed {
		return 0, net.ErrClosed
	}
	_ = c.ws.SetWriteDeadline(time.Now().Add(c.opts.writeWait))
	if err := c.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *wsNetConn) Close() error {
	var err error
	c.once.Do(func() {
		close(c.done)
		c.writeMu.Lock()
		c.closed = true
		c.writeMu.Unlock()
		err = c.ws.Close()
	})
	return err
}

func (c *wsNetConn) LocalAddr() net.Addr  { return c.ws.LocalAddr() }
func (c *wsNetConn) RemoteAddr() net.Addr { return c.ws.RemoteAddr() }

func (c *wsNetConn) SetDeadline(t time.Time) error {
	// Keepalive manages idle deadlines on the underlying WS; yamux handles per-stream deadlines.
	return nil
}

func (c *wsNetConn) SetReadDeadline(t time.Time) error  { return nil }
func (c *wsNetConn) SetWriteDeadline(t time.Time) error { return nil }
