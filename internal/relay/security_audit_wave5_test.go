package relay

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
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

func TestWSNetConn_LargeWriteFragmentsIntoBoundedFrames(t *testing.T) {
	framesCh := make(chan []byte, 32)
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

	// 1. Yamux data header + 200 KiB body must split into <= (12 + 64 KiB) frames while preserving byte stream.
	body := bytes.Repeat([]byte("M"), 200*1024+37)
	hdr := buildYamuxHeader(yamuxTypeData, 0, 11, uint32(len(body)))
	if _, err := wsc.Write(hdr); err != nil {
		t.Fatalf("write header: %v", err)
	}
	if n, err := wsc.Write(body); err != nil || n != len(body) {
		t.Fatalf("write large body: n=%d err=%v", n, err)
	}

	var received []byte
	frameCount := 0
	maxAllowedFrame := yamuxHeaderSize + wsMaxWriteFrameBytes
	deadline := time.After(2 * time.Second)
	for len(received) < len(hdr)+len(body) {
		select {
		case f := <-framesCh:
			frameCount++
			if len(f) > maxAllowedFrame {
				t.Fatalf("frame %d len=%d exceeds cap %d", frameCount, len(f), maxAllowedFrame)
			}
			received = append(received, f...)
		case <-deadline:
			t.Fatalf("timed out reading fragmented frames: got %d want %d", len(received), len(hdr)+len(body))
		}
	}
	if frameCount < 4 {
		t.Fatalf("expected >= 4 fragmented WS frames for 200 KiB write, got %d", frameCount)
	}
	want := append(append([]byte(nil), hdr...), body...)
	if !bytes.Equal(received, want) {
		t.Fatalf("reassembled fragmented payload mismatch")
	}

	// 2. Raw write of (64 KiB + 12B) whose trailing 12 bytes mimic a yamux header must flush immediately.
	raw := make([]byte, wsMaxWriteFrameBytes+yamuxHeaderSize)
	copy(raw, bytes.Repeat([]byte("R"), wsMaxWriteFrameBytes))
	copy(raw[wsMaxWriteFrameBytes:], buildYamuxHeader(yamuxTypeData, 0, 99, 512))
	if n, err := wsc.Write(raw); err != nil || n != len(raw) {
		t.Fatalf("write raw 64K+12B: n=%d err=%v", n, err)
	}
	var gotRaw []byte
	deadline2 := time.After(500 * time.Millisecond)
	for len(gotRaw) < len(raw) {
		select {
		case f := <-framesCh:
			gotRaw = append(gotRaw, f...)
		case <-deadline2:
			t.Fatalf("64K+12B write tail stalled: got %d want %d", len(gotRaw), len(raw))
		}
	}
	if !bytes.Equal(gotRaw, raw) {
		t.Fatalf("64K+12B reassembled payload mismatch")
	}
}

type writeChunkRecorderConn struct {
	net.Conn
	mu     sync.Mutex
	chunks []int
	buf    bytes.Buffer
}

func (c *writeChunkRecorderConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	c.chunks = append(c.chunks, len(p))
	c.buf.Write(p)
	c.mu.Unlock()
	return len(p), nil
}

func TestChunkedWriteConn_CapsSingleWriteAndPreservesOrder(t *testing.T) {
	rec := &writeChunkRecorderConn{}
	wrapped := newChunkedWriteConn(rec, yamuxMaxWriteChunkBytes)

	payload := make([]byte, 260*1024+19)
	for i := range payload {
		payload[i] = byte((i*31 + 7) & 0xFF)
	}
	n, err := wrapped.Write(payload)
	if err != nil || n != len(payload) {
		t.Fatalf("Write returned n=%d err=%v, want n=%d nil", n, err, len(payload))
	}
	if len(rec.chunks) < 5 {
		t.Fatalf("expected >= 5 chunks for 260 KiB payload, got %d (%v)", len(rec.chunks), rec.chunks)
	}
	for i, sz := range rec.chunks {
		if sz > yamuxMaxWriteChunkBytes {
			t.Fatalf("chunk[%d] size=%d exceeds max %d", i, sz, yamuxMaxWriteChunkBytes)
		}
	}
	if !bytes.Equal(rec.buf.Bytes(), payload) {
		t.Fatalf("chunked payload mismatch")
	}
}

func TestRelayServer_ProxiedPOSTClearsReadDeadlineAfterBodyEOF(t *testing.T) {
	// 1. Unit check: partial body read must NOT clear read deadline; full body read MUST clear it.
	recPartial := &deadlineRecordingResponseWriter{ResponseRecorder: *httptest.NewRecorder()}
	var partialEOF atomic.Bool
	partialBody := &eofDeadlineClearingBody{
		ReadCloser:    io.NopCloser(bytes.NewReader(bytes.Repeat([]byte("a"), 1024))),
		rc:            http.NewResponseController(recPartial),
		eof:           &partialEOF,
		contentLength: 1024,
	}
	buf := make([]byte, 100)
	if n, err := partialBody.Read(buf); err != nil || n != 100 {
		t.Fatalf("partial read: n=%d err=%v", n, err)
	}
	if partialEOF.Load() {
		t.Fatal("partial body read must not mark bodyEOF")
	}
	if len(recPartial.readDeadlines) != 0 {
		t.Fatalf("partial body read must not clear read deadline early, got %v", recPartial.readDeadlines)
	}

	// Reading remaining bytes reaches contentLength and clears read deadline immediately.
	if _, err := io.ReadAll(partialBody); err != nil {
		t.Fatalf("drain partialBody: %v", err)
	}
	if !partialEOF.Load() {
		t.Fatal("expected bodyEOF=true after draining full Content-Length")
	}
	if len(recPartial.readDeadlines) != 1 || !recPartial.readDeadlines[0].IsZero() {
		t.Fatalf("expected single zero SetReadDeadline after EOF, got %v", recPartial.readDeadlines)
	}

	// 2. End-to-end relay proxy POST /api/v1/e2ee/rpc (small request body, 256 KiB response body):
	// read deadline must be cleared once the request body finishes forwarding, before ServeHTTP's drain defer.
	secret := "wave5-post-eof-deadline-secret-0123456789"
	srv, err := NewServer(ServerConfig{
		SigningSecret:   secret,
		ControlHosts:    []string{"ctl.relay.example"},
		AllowedSuffixes: []string{".relay.example"},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(srv.Close)

	relayHTTP := httptest.NewServer(srv)
	t.Cleanup(relayHTTP.Close)

	domain := "r-beef5678.relay.example"
	tok, err := SignToken(secret, TokenClaims{
		ShortID:   "beef5678",
		OwnerHash: "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
		Domain:    domain,
		Region:    "ap",
	})
	if err != nil {
		t.Fatalf("SignToken: %v", err)
	}

	streamLn := NewStreamListener()
	t.Cleanup(func() { _ = streamLn.Close() })
	wantResp := bytes.Repeat([]byte("V"), 256*1024)
	gwSrv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(wantResp)
		}),
	}
	go func() { _ = gwSrv.Serve(streamLn) }()
	t.Cleanup(func() { _ = gwSrv.Close() })

	wsURL := "ws" + strings.TrimPrefix(relayHTTP.URL, "http") + TunnelUpgradePath
	pool, err := NewPoolProvider(PoolConfig{
		Nodes: []NodeConfig{{
			ID:        "node-1",
			Region:    "test",
			Endpoint:  wsURL,
			HealthURL: relayHTTP.URL + "/healthz",
			Subdomain: domain,
			URL:       "https://" + domain,
			Token:     tok,
		}},
		Listener:     streamLn,
		ConnsPerNode: 1,
	})
	if err != nil {
		t.Fatalf("NewPoolProvider: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := pool.Start(ctx); err != nil {
		t.Fatalf("pool.Start: %v", err)
	}
	defer pool.Stop()

	waitDeadline := time.Now().Add(4 * time.Second)
	for srv.ActiveConns() < 1 && time.Now().Before(waitDeadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if srv.ActiveConns() < 1 {
		t.Fatal("tunnel did not connect in time")
	}

	rec := &deadlineRecordingResponseWriter{ResponseRecorder: *httptest.NewRecorder()}
	req := httptest.NewRequest(http.MethodPost, "https://"+domain+"/api/v1/e2ee/rpc", bytes.NewReader([]byte("enc-get-file-req")))
	req.Host = domain
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/e2ee/rpc status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
	}
	if !bytes.Equal(rec.Body.Bytes(), wantResp) {
		t.Fatalf("response len=%d want %d", rec.Body.Len(), len(wantResp))
	}

	rec.mu.Lock()
	dls := append([]time.Time(nil), rec.readDeadlines...)
	rec.mu.Unlock()
	clearedIdx := -1
	for i, dl := range dls {
		if dl.IsZero() {
			clearedIdx = i
			break
		}
	}
	if clearedIdx <= 0 {
		t.Fatalf("expected finite read deadline followed by zero clear after POST body EOF, got %v", dls)
	}
}
