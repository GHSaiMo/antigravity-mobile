package relay

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

func TestWSNetConn_MultiChunk32KiBPlus12ByteTailDoesNotStall(t *testing.T) {
	framesCh := make(chan []byte, 16)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			framesCh <- append([]byte(nil), data...)
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	cliWS, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	wsc := newWSNetConn(cliWS)
	defer wsc.Close()

	// 1. Yamux data frame of length 32768 + 12 where the trailing 12-byte body chunk happens to
	// match a valid yamux data header byte-for-byte. Must flush immediately (0ms stall), not wait 25s!
	chunk1 := bytes.Repeat([]byte("Z"), 32768)
	fakeHeaderTail := buildYamuxHeader(yamuxTypeData, 0, 99, 512)
	totalLen := uint32(len(chunk1) + len(fakeHeaderTail))
	realHdr := buildYamuxHeader(yamuxTypeData, 0, 7, totalLen)

	if _, err := wsc.Write(realHdr); err != nil {
		t.Fatalf("write real header: %v", err)
	}
	if _, err := wsc.Write(chunk1); err != nil {
		t.Fatalf("write chunk1: %v", err)
	}
	if _, err := wsc.Write(fakeHeaderTail); err != nil {
		t.Fatalf("write 12B tail: %v", err)
	}

	var received []byte
	deadline := time.After(500 * time.Millisecond)
	for len(received) < len(realHdr)+len(chunk1)+len(fakeHeaderTail) {
		select {
		case f := <-framesCh:
			received = append(received, f...)
		case <-deadline:
			t.Fatalf("multi-chunk 32KiB+12B yamux body tail stalled! received=%d want=%d",
				len(received), len(realHdr)+len(chunk1)+len(fakeHeaderTail))
		}
	}

	want := make([]byte, 0, len(realHdr)+len(chunk1)+len(fakeHeaderTail))
	want = append(want, realHdr...)
	want = append(want, chunk1...)
	want = append(want, fakeHeaderTail...)
	if !bytes.Equal(received, want) {
		t.Fatalf("reassembled payload mismatch (got len=%d want len=%d)", len(received), len(want))
	}

	// 2. Fallback timer: a lone 12-byte yamux-like write with no following body must flush in ~5ms,
	// never stalling for 25s pingInterval.
	lone := buildYamuxHeader(yamuxTypeData, 0, 42, 64)
	if _, err := wsc.Write(lone); err != nil {
		t.Fatalf("write lone 12B: %v", err)
	}
	select {
	case got := <-framesCh:
		if !bytes.Equal(got, lone) {
			t.Fatalf("lone 12B fallback mismatch: got %x want %x", got, lone)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("lone 12B yamux-like write stalled instead of flushing via 5ms timer")
	}

	// 3. Early wakeup of flushPendingHdrAsync (e.g. coarse clock tick or Reset jitter) MUST
	// re-arm the flush timer instead of leaving hasPendingHdr stranded until pingLoop (25s).
	early := buildYamuxHeader(yamuxTypeData, 0, 43, 128)
	wsc.writeMu.Lock()
	copy(wsc.pendingHdr[:], early)
	wsc.hasPendingHdr = true
	wsc.yamuxBodyRem = 128
	wsc.pendingHdrAt = time.Now()
	wsc.stopPendingHdrFlushLocked() // simulate timer already popped early before 5ms elapsed
	wsc.writeMu.Unlock()

	wsc.flushPendingHdrAsync() // must re-arm for remaining delay instead of dropping timer
	select {
	case got := <-framesCh:
		if !bytes.Equal(got, early) {
			t.Fatalf("early-rearm flush mismatch: got %x want %x", got, early)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("early flushPendingHdrAsync failed to re-arm timer")
	}
	wsc.writeMu.Lock()
	remAfterFlush := wsc.yamuxBodyRem
	wsc.writeMu.Unlock()
	if remAfterFlush != 0 {
		t.Fatalf("yamuxBodyRem after idle flush = %d, want 0", remAfterFlush)
	}

	// 4. sendPing idle flush path must also reset yamuxBodyRem.
	pingStale := buildYamuxHeader(yamuxTypeData, 0, 44, 256)
	wsc.writeMu.Lock()
	copy(wsc.pendingHdr[:], pingStale)
	wsc.hasPendingHdr = true
	wsc.yamuxBodyRem = 256
	wsc.pendingHdrAt = time.Now().Add(-100 * time.Millisecond)
	wsc.stopPendingHdrFlushLocked()
	wsc.writeMu.Unlock()
	if err := wsc.sendPing(wsWriteWait); err != nil {
		t.Fatalf("sendPing: %v", err)
	}
	select {
	case got := <-framesCh:
		if !bytes.Equal(got, pingStale) {
			t.Fatalf("sendPing flush mismatch: got %x want %x", got, pingStale)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("sendPing did not flush stale pendingHdr")
	}
	wsc.writeMu.Lock()
	remAfterPing := wsc.yamuxBodyRem
	wsc.writeMu.Unlock()
	if remAfterPing != 0 {
		t.Fatalf("yamuxBodyRem after sendPing flush = %d, want 0", remAfterPing)
	}
}

func TestPipeToLocal_UnblocksPromptlyOnContextCancel(t *testing.T) {
	// Start a local TCP listener that accepts connections and intentionally stalls forever.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			accepted <- conn
		}
	}()

	// Create an in-memory yamux pair so pipeToLocal gets a real *yamux.Stream.
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	srvSess, err := yamux.Server(c1, yamux.DefaultConfig())
	if err != nil {
		t.Fatalf("yamux.Server: %v", err)
	}
	defer srvSess.Close()
	cliSess, err := yamux.Client(c2, yamux.DefaultConfig())
	if err != nil {
		t.Fatalf("yamux.Client: %v", err)
	}
	defer cliSess.Close()

	acceptedStreamCh := make(chan *yamux.Stream, 1)
	go func() {
		if st, err := srvSess.AcceptStream(); err == nil {
			acceptedStreamCh <- st
		}
	}()

	stream, err := cliSess.OpenStream()
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	defer stream.Close()

	peerStream := <-acceptedStreamCh
	defer peerStream.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cli := &Client{cfg: ClientConfig{LocalAddr: ln.Addr().String()}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		cli.pipeToLocal(ctx, stream)
	}()

	// Wait until local TCP connection is established and stalled.
	var stalledConn net.Conn
	select {
	case stalledConn = <-accepted:
		defer stalledConn.Close()
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pipeToLocal to dial local TCP")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("pipeToLocal leaked goroutines after context cancellation")
	}
}
