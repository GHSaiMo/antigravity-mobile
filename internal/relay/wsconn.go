package relay

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// relayClientWSWriteBufferPool is shared across client/pool WebSocket dialers so idle
// tunnel connections release their 32-64 KiB write buffers instead of pinning per-conn memory.
var relayClientWSWriteBufferPool = &sync.Pool{}

const (
	wsPingInterval            = 25 * time.Second // well below Cloudflare's 100s idle timeout
	wsPongWait                = 75 * time.Second
	wsWriteWait               = 15 * time.Second
	wsWakeCheckInterval       = 5 * time.Second  // lightweight clock-jump check cadence for client tunnels
	wsWakeJumpThreshold       = 25 * time.Second // forward jump beyond check interval signals OS sleep/wake
	wsWakeProbeTimeout        = 4 * time.Second  // fast ping/pong probe window right after wake
	wsDeadlineRefreshInterval = time.Second      // throttle SetReadDeadline/SetWriteDeadline syscalls on hot paths
	yamuxHeaderSize           = 12
	yamuxProtoVersion         = 0
	yamuxTypeData             = 0
	yamuxMaxValidFlags        = 0x0F
	yamuxMaxCoalesceBodyLen   = 4 << 20
	yamuxPendingHdrFlushDelay = 5 * time.Millisecond
	wsMaxWriteFrameBytes      = 64 << 10 // cap per-frame payload so Ping/Pong interleave and wsWriteWait refreshes on slow WAN uplinks
	wsMaxReadMessageBytes     = yamuxMaxCoalesceBodyLen + yamuxHeaderSize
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
// with automatic WebSocket Ping/Pong keepalives to survive Cloudflare Edge idle timeouts,
// yamux 12B data-header + body write coalescing, and throttled deadline updates.
type wsNetConn struct {
	ws *websocket.Conn

	opts wsConnOptions

	readMu sync.Mutex
	reader io.Reader

	writeStreamMu sync.Mutex // serializes multi-chunk Write() calls without blocking Ping/Pong control frames
	writeMu       sync.Mutex
	pendingHdr    [yamuxHeaderSize]byte
	hasPendingHdr bool
	pendingHdrAt  time.Time
	yamuxBodyRem  uint32
	hdrFlushTimer *time.Timer
	closed        atomic.Bool
	done          chan struct{}
	once          sync.Once

	readRefreshInterval  time.Duration
	writeRefreshInterval time.Duration
	lastReadDeadlineNs   atomic.Int64
	lastWriteDeadlineNs  atomic.Int64

	pingIntervalNs atomic.Int64
	closeCode      atomic.Int32
	closeText      atomic.Value // string
}

func deadlineThrottleInterval(timeout time.Duration) time.Duration {
	if timeout <= 0 {
		return wsDeadlineRefreshInterval
	}
	quarter := timeout / 4
	if quarter < wsDeadlineRefreshInterval {
		if quarter <= 0 {
			return 0
		}
		return quarter
	}
	return wsDeadlineRefreshInterval
}

func (c *wsNetConn) refreshReadDeadline(now time.Time) {
	nowNs := now.UnixNano()
	prev := c.lastReadDeadlineNs.Load()
	if c.readRefreshInterval > 0 && prev != 0 && nowNs-prev < int64(c.readRefreshInterval) {
		return
	}
	if c.lastReadDeadlineNs.CompareAndSwap(prev, nowNs) {
		_ = c.ws.SetReadDeadline(now.Add(c.opts.pongWait))
	}
}

func (c *wsNetConn) forceReadDeadline(deadline time.Time) error {
	c.lastReadDeadlineNs.Store(0)
	return c.ws.SetReadDeadline(deadline)
}

func (c *wsNetConn) refreshWriteDeadlineLocked(now time.Time, timeout time.Duration, force bool) {
	nowNs := now.UnixNano()
	prev := c.lastWriteDeadlineNs.Load()
	if !force && c.writeRefreshInterval > 0 && prev != 0 && nowNs-prev < int64(c.writeRefreshInterval) {
		return
	}
	if force {
		// Short/custom write deadline (e.g. wake probe): force next normal Write() to restore writeWait.
		c.lastWriteDeadlineNs.Store(0)
	} else {
		c.lastWriteDeadlineNs.Store(nowNs)
	}
	_ = c.ws.SetWriteDeadline(now.Add(timeout))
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
		ws:                   ws,
		opts:                 opts,
		done:                 make(chan struct{}),
		readRefreshInterval:  deadlineThrottleInterval(opts.pongWait),
		writeRefreshInterval: deadlineThrottleInterval(opts.writeWait),
	}
	c.pingIntervalNs.Store(int64(opts.pingInterval))
	now := time.Now()
	c.lastReadDeadlineNs.Store(now.UnixNano())
	ws.SetReadLimit(wsMaxReadMessageBytes)
	_ = ws.SetReadDeadline(now.Add(opts.pongWait))
	ws.SetPongHandler(func(string) error {
		c.refreshReadDeadline(time.Now())
		return nil
	})
	ws.SetPingHandler(func(appData string) error {
		now := time.Now()
		c.refreshReadDeadline(now)
		c.writeMu.Lock()
		defer c.writeMu.Unlock()
		if c.closed.Load() {
			return net.ErrClosed
		}
		c.refreshWriteDeadlineLocked(now, opts.writeWait, false)
		return ws.WriteMessage(websocket.PongMessage, []byte(appData))
	})
	initialNow := opts.nowFunc()
	go c.pingLoop(initialNow)
	return c
}

func (c *wsNetConn) armPendingHdrFlushLocked() {
	if c.hdrFlushTimer == nil {
		c.hdrFlushTimer = time.AfterFunc(yamuxPendingHdrFlushDelay, c.flushPendingHdrAsync)
		return
	}
	c.hdrFlushTimer.Reset(yamuxPendingHdrFlushDelay)
}

func (c *wsNetConn) stopPendingHdrFlushLocked() {
	if c.hdrFlushTimer != nil {
		c.hdrFlushTimer.Stop()
	}
}

func (c *wsNetConn) flushPendingHdrAsync() {
	if c.closed.Load() {
		return
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed.Load() || !c.hasPendingHdr {
		return
	}
	now := time.Now()
	if rem := yamuxPendingHdrFlushDelay - now.Sub(c.pendingHdrAt); rem > 0 {
		// Re-arm for remaining delay (handles coarse timer ticks e.g. Windows or Reset jitter)
		// so a pending header can never stay stranded until pingLoop (25s).
		if c.hdrFlushTimer == nil {
			c.hdrFlushTimer = time.AfterFunc(rem, c.flushPendingHdrAsync)
		} else {
			c.hdrFlushTimer.Reset(rem)
		}
		return
	}
	if err := c.flushPendingHdrLocked(now); err != nil {
		go func() { _ = c.Close() }()
	}
}

func (c *wsNetConn) flushPendingHdrLocked(now time.Time) error {
	if !c.hasPendingHdr {
		return nil
	}
	c.hasPendingHdr = false
	// Idle fallback flush (from timer or sendPing): reset yamuxBodyRem too so a lone
	// non-yamux 12-byte write never causes subsequent real headers to skip coalescing.
	c.yamuxBodyRem = 0
	c.stopPendingHdrFlushLocked()
	c.refreshWriteDeadlineLocked(now, c.opts.writeWait, false)
	return c.ws.WriteMessage(websocket.BinaryMessage, c.pendingHdr[:])
}

func (c *wsNetConn) sendPing(writeTimeout time.Duration) error {
	c.writeMu.Lock()
	if c.closed.Load() {
		c.writeMu.Unlock()
		return net.ErrClosed
	}
	now := time.Now()
	if c.hasPendingHdr && now.Sub(c.pendingHdrAt) > 50*time.Millisecond {
		if err := c.flushPendingHdrLocked(now); err != nil {
			c.writeMu.Unlock()
			return err
		}
	}
	forceDeadline := writeTimeout != c.opts.writeWait
	c.refreshWriteDeadlineLocked(now, writeTimeout, forceDeadline)
	err := c.ws.WriteMessage(websocket.PingMessage, nil)
	c.writeMu.Unlock()
	return err
}

func (c *wsNetConn) pingLoop(initialNow time.Time) {
	curPingInterval := func() time.Duration {
		if ns := c.pingIntervalNs.Load(); ns > 0 {
			return time.Duration(ns)
		}
		return c.opts.pingInterval
	}

	if !c.opts.enableWakeDetect {
		interval := curPingInterval()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-c.done:
				return
			case <-ticker.C:
				if next := curPingInterval(); next != interval {
					interval = next
					ticker.Reset(interval)
				}
				if err := c.sendPing(c.opts.writeWait); err != nil {
					_ = c.Close()
					return
				}
			}
		}
	}

	checkInterval := c.opts.wakeCheckInterval
	if p := curPingInterval(); checkInterval > p {
		checkInterval = p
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
				_ = c.forceReadDeadline(time.Now().Add(c.opts.wakeProbeTimeout))
				if err := c.sendPing(c.opts.wakeProbeTimeout); err != nil {
					_ = c.Close()
					return
				}
				continue
			}

			lastMono = now
			lastWall = now.Round(0)
			if now.Sub(lastPingAt) >= curPingInterval() {
				lastPingAt = now
				if err := c.sendPing(c.opts.writeWait); err != nil {
					_ = c.Close()
					return
				}
			}
		}
	}
}

// SetPingInterval dynamically updates the WebSocket keepalive cadence on a live tunnel
// (used when transitioning between active and eco-standby modes).
func (c *wsNetConn) SetPingInterval(d time.Duration) {
	if c == nil || d <= 0 {
		return
	}
	c.pingIntervalNs.Store(int64(d))
}

// CloseCode returns the WebSocket close code and reason received from the peer (0 if none).
func (c *wsNetConn) CloseCode() (int, string) {
	if c == nil {
		return 0, ""
	}
	code := int(c.closeCode.Load())
	if code == 0 {
		return 0, ""
	}
	txt, _ := c.closeText.Load().(string)
	return code, txt
}

// CloseWithCode sends a best-effort WebSocket Close control frame with a custom RFC 6455
// status code (such as CloseCodeIdleStandby = 4000) before tearing down the socket.
func (c *wsNetConn) CloseWithCode(code int, reason string) error {
	if c == nil {
		return nil
	}
	if !c.closed.Load() {
		payload := websocket.FormatCloseMessage(code, reason)
		_ = c.ws.WriteControl(websocket.CloseMessage, payload, time.Now().Add(wsCloseControlTimeout))
	}
	return c.Close()
}

func (c *wsNetConn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()

	for {
		if c.reader == nil {
			msgType, r, err := c.ws.NextReader()
			if err != nil {
				var ce *websocket.CloseError
				if errors.As(err, &ce) && ce != nil && ce.Code > 0 {
					c.closeCode.Store(int32(ce.Code))
					c.closeText.Store(ce.Text)
				}
				return 0, err
			}
			if msgType != websocket.BinaryMessage {
				return 0, fmt.Errorf("unexpected non-binary websocket frame type %d", msgType)
			}
			c.refreshReadDeadline(time.Now())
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

func yamuxDataHeaderBodyLen(p []byte) (uint32, bool) {
	if len(p) != yamuxHeaderSize || p[0] != yamuxProtoVersion || p[1] != yamuxTypeData {
		return 0, false
	}
	if binary.BigEndian.Uint16(p[2:4]) > yamuxMaxValidFlags {
		return 0, false
	}
	bodyLen := binary.BigEndian.Uint32(p[8:12])
	if bodyLen == 0 || bodyLen > yamuxMaxCoalesceBodyLen {
		return 0, false
	}
	return bodyLen, true
}

func (c *wsNetConn) writeSingleChunk(p []byte, allowHeaderCoalesce bool) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if c.closed.Load() {
		return 0, net.ErrClosed
	}

	now := time.Now()
	if c.hasPendingHdr {
		c.hasPendingHdr = false
		c.stopPendingHdrFlushLocked()
		if uint64(len(p)) >= uint64(c.yamuxBodyRem) {
			c.yamuxBodyRem = 0
		} else {
			c.yamuxBodyRem -= uint32(len(p))
		}
		c.refreshWriteDeadlineLocked(now, c.opts.writeWait, false)
		w, err := c.ws.NextWriter(websocket.BinaryMessage)
		if err != nil {
			return 0, err
		}
		if _, err := w.Write(c.pendingHdr[:]); err != nil {
			_ = w.Close()
			return 0, err
		}
		if len(p) > 0 {
			if _, err := w.Write(p); err != nil {
				_ = w.Close()
				return 0, err
			}
		}
		if err := w.Close(); err != nil {
			return 0, err
		}
		return len(p), nil
	}

	if c.yamuxBodyRem > 0 {
		// Remaining chunk of an in-flight multi-chunk yamux data frame body (e.g. >32 KiB
		// payload whose trailing 12 bytes happen to look like a yamux header): write directly
		// so body tails are never buffered waiting for a non-existent follow-up write.
		if uint64(len(p)) >= uint64(c.yamuxBodyRem) {
			c.yamuxBodyRem = 0
		} else {
			c.yamuxBodyRem -= uint32(len(p))
		}
		c.refreshWriteDeadlineLocked(now, c.opts.writeWait, false)
		if err := c.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
			return 0, err
		}
		return len(p), nil
	}

	// Coalesce yamux 12-byte typeData headers that declare a non-empty payload with the
	// immediately following body Write() so 1 yamux data frame = 1 WS/TLS binary frame.
	// Control frames (WindowUpdate/Ping/GoAway) and zero-length data frames flush immediately.
	if allowHeaderCoalesce {
		if bodyLen, ok := yamuxDataHeaderBodyLen(p); ok {
			copy(c.pendingHdr[:], p)
			c.hasPendingHdr = true
			c.pendingHdrAt = now
			c.yamuxBodyRem = bodyLen
			c.armPendingHdrFlushLocked()
			return len(p), nil
		}
	}

	c.refreshWriteDeadlineLocked(now, c.opts.writeWait, false)
	if err := c.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *wsNetConn) Write(p []byte) (int, error) {
	c.writeStreamMu.Lock()
	defer c.writeStreamMu.Unlock()

	if len(p) <= wsMaxWriteFrameBytes {
		return c.writeSingleChunk(p, true)
	}

	written := 0
	for written < len(p) {
		end := written + wsMaxWriteFrameBytes
		if end > len(p) {
			end = len(p)
		}
		n, err := c.writeSingleChunk(p[written:end], false)
		written += n
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

func (c *wsNetConn) Close() error {
	var err error
	c.once.Do(func() {
		// Mark closed and interrupt the underlying socket immediately WITHOUT acquiring writeMu,
		// so an in-flight Write()/sendPing() stalled on a full send buffer unblocks right away
		// instead of hanging Server.Close() or PoolProvider.Stop() for up to wsWriteWait (15s).
		c.closed.Store(true)
		close(c.done)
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
