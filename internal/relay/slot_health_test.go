package relay

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
)

// blackholeConn wraps a net.Conn and, once blackholed is enabled, silently swallows writes
// and blocks all reads until Close(), faithfully simulating a half-open zombie TCP/WSS tunnel.
type blackholeConn struct {
	net.Conn
	blackholed atomic.Bool
	closed     chan struct{}
	closeOnce  sync.Once
}

func newBlackholeConn(c net.Conn) *blackholeConn {
	return &blackholeConn{
		Conn:   c,
		closed: make(chan struct{}),
	}
}

func (b *blackholeConn) Read(p []byte) (int, error) {
	if b.blackholed.Load() {
		<-b.closed
		return 0, io.EOF
	}
	return b.Conn.Read(p)
}

func (b *blackholeConn) Write(p []byte) (int, error) {
	if b.blackholed.Load() {
		select {
		case <-b.closed:
			return 0, net.ErrClosed
		default:
			return len(p), nil
		}
	}
	return b.Conn.Write(p)
}

func (b *blackholeConn) Close() error {
	b.closeOnce.Do(func() {
		close(b.closed)
	})
	return b.Conn.Close()
}

func TestTunnelGroup_AvoidsSuspectZeroLoadZombieSlotAndClosesDeadSession(t *testing.T) {
	origStall := slotStallThreshold
	origCooldown := slotSuspectCooldown
	origProbe := slotProbeTimeout
	slotStallThreshold = 40 * time.Millisecond
	slotSuspectCooldown = 5 * time.Second
	slotProbeTimeout = 80 * time.Millisecond
	t.Cleanup(func() {
		slotStallThreshold = origStall
		slotSuspectCooldown = origCooldown
		slotProbeTimeout = origProbe
	})

	// Slot A: blackholed half-open zombie session (load == 0).
	srvPipeA, cliPipeA := net.Pipe()
	bhA := newBlackholeConn(srvPipeA)
	cfgA := defaultYamuxConfig()
	cfgA.EnableKeepAlive = false
	sessA, err := yamux.Server(bhA, cfgA)
	if err != nil {
		t.Fatalf("yamux server A: %v", err)
	}
	cliCfgA := defaultYamuxConfig()
	cliCfgA.EnableKeepAlive = false
	cliSessA, err := yamux.Client(cliPipeA, cliCfgA)
	if err != nil {
		t.Fatalf("yamux client A: %v", err)
	}
	defer sessA.Close()
	defer cliSessA.Close()

	// Slot B: healthy session answering streams AND yamux PINGs (simulated busy with load > 0).
	srvPipeB, cliPipeB := net.Pipe()
	cfgB := defaultYamuxConfig()
	cfgB.EnableKeepAlive = false
	sessB, err := yamux.Server(srvPipeB, cfgB)
	if err != nil {
		t.Fatalf("yamux server B: %v", err)
	}
	cliCfgB := defaultYamuxConfig()
	cliCfgB.EnableKeepAlive = false
	cliSessB, err := yamux.Client(cliPipeB, cliCfgB)
	if err != nil {
		t.Fatalf("yamux client B: %v", err)
	}
	defer sessB.Close()
	defer cliSessB.Close()

	// Echo server on healthy Slot B.
	go func() {
		for {
			st, err := cliSessB.AcceptStream()
			if err != nil {
				return
			}
			go func(s net.Conn) {
				defer s.Close()
				_, _ = s.Write([]byte("OK"))
			}(st)
		}
	}()

	tcA := &tunnelConn{slotID: "slot-zombie", session: sessA, connectedAt: time.Now()}
	tcB := &tunnelConn{slotID: "slot-healthy", session: sessB, connectedAt: time.Now()}
	// Give healthy Slot B higher load so naive least-loaded sorting would ALWAYS prefer 0-load Slot A.
	tcB.active.Store(3)

	g := &tunnelGroup{
		conns: []*tunnelConn{tcA, tcB},
	}

	// Blackhole Slot A now (half-open tunnel).
	bhA.blackholed.Store(true)

	// 1. First request lands on 0-load Slot A, writes bytes, gets zero response bytes, and aborts after >= slotStallThreshold.
	conn1, err := g.openStream(context.Background())
	if err != nil {
		t.Fatalf("openStream #1: %v", err)
	}
	tc1 := conn1.(*trackedStreamConn).tc
	if tc1 != tcA {
		t.Fatalf("expected initial 0-load stream to pick slot-zombie, got %s", tc1.slotID)
	}
	if _, err := conn1.Write([]byte("GET /gateway/cascade/messages HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatalf("write to zombie stream: %v", err)
	}
	time.Sleep(55 * time.Millisecond)
	_ = conn1.Close()

	if !tcA.isSuspect(time.Now().UnixNano()) {
		t.Fatal("expected stalled 0-byte slot-zombie to be marked suspect on Close")
	}

	// 2. Immediate retry MUST route to busy healthy Slot B instead of 0-load suspect Slot A!
	for i := 0; i < 4; i++ {
		connNext, err := g.openStream(context.Background())
		if err != nil {
			t.Fatalf("openStream retry #%d: %v", i, err)
		}
		gotTC := connNext.(*trackedStreamConn).tc
		if gotTC != tcB {
			_ = connNext.Close()
			t.Fatalf("retry #%d routed back to zombie slot %q instead of healthy slot-healthy", i, gotTC.slotID)
		}
		buf := make([]byte, 2)
		if _, err := io.ReadFull(connNext, buf); err != nil || string(buf) != "OK" {
			_ = connNext.Close()
			t.Fatalf("read from healthy slot failed: buf=%q err=%v", string(buf), err)
		}
		_ = connNext.Close()
	}

	// 3. Background yamux Ping probe must proactively close the dead half-open session after slotProbeTimeout.
	select {
	case <-sessA.CloseChan():
	case <-time.After(1 * time.Second):
		t.Fatal("expected liveness probe to proactively close half-open zombie yamux session")
	}
	if sessB.IsClosed() {
		t.Fatal("healthy session B must remain open")
	}
}

func TestTunnelGroup_HealthySlotPingClearsFalseSuspectPenalty(t *testing.T) {
	origStall := slotStallThreshold
	origCooldown := slotSuspectCooldown
	origProbe := slotProbeTimeout
	slotStallThreshold = 30 * time.Millisecond
	slotSuspectCooldown = 5 * time.Second
	slotProbeTimeout = 500 * time.Millisecond
	t.Cleanup(func() {
		slotStallThreshold = origStall
		slotSuspectCooldown = origCooldown
		slotProbeTimeout = origProbe
	})

	srvPipe, cliPipe := net.Pipe()
	cfg := defaultYamuxConfig()
	cfg.EnableKeepAlive = false
	sess, err := yamux.Server(srvPipe, cfg)
	if err != nil {
		t.Fatalf("yamux server: %v", err)
	}
	cliSess, err := yamux.Client(cliPipe, cfg)
	if err != nil {
		t.Fatalf("yamux client: %v", err)
	}
	defer sess.Close()
	defer cliSess.Close()

	// Accept stream on healthy client side, simulating a legitimately slow upstream HTTP RPC
	// (no HTTP response bytes yet, while yamux transport itself still answers PING immediately).
	go func() {
		for {
			st, err := cliSess.AcceptStream()
			if err != nil {
				return
			}
			go func(s net.Conn) {
				defer s.Close()
				buf := make([]byte, 256)
				_, _ = s.Read(buf)
				time.Sleep(200 * time.Millisecond)
			}(st)
		}
	}()

	tc := &tunnelConn{slotID: "slot-slow-rpc", session: sess, connectedAt: time.Now()}
	g := &tunnelGroup{conns: []*tunnelConn{tc}}

	conn, err := g.openStream(context.Background())
	if err != nil {
		t.Fatalf("openStream: %v", err)
	}
	if _, err := conn.Write([]byte("POST /slow-rpc HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	time.Sleep(45 * time.Millisecond)
	_ = conn.Close()

	// Healthy yamux PONG should clear suspect status rapidly without closing the session.
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if !tc.isSuspect(time.Now().UnixNano()) {
			if sess.IsClosed() {
				t.Fatal("healthy session must not be closed by liveness probe")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected healthy yamux Ping response to clear suspect penalty")
}
