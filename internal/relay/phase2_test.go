package relay

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func buildYamuxHeader(msgType byte, flags uint16, streamID, length uint32) []byte {
	var hdr [yamuxHeaderSize]byte
	hdr[0] = yamuxProtoVersion
	hdr[1] = msgType
	binary.BigEndian.PutUint16(hdr[2:4], flags)
	binary.BigEndian.PutUint32(hdr[4:8], streamID)
	binary.BigEndian.PutUint32(hdr[8:12], length)
	return hdr[:]
}

func TestWSNetConn_YamuxWriteCoalescingAndControlImmediateFlush(t *testing.T) {
	if relayClientWSWriteBufferPool == nil {
		t.Fatal("expected relayClientWSWriteBufferPool to be initialized")
	}

	type wsFrame struct {
		msgType int
		payload []byte
	}
	framesCh := make(chan wsFrame, 16)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			framesCh <- wsFrame{msgType: mt, payload: append([]byte(nil), data...)}
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	dialer := websocket.Dialer{WriteBufferPool: relayClientWSWriteBufferPool}
	cliWS, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial ws: %v", err)
	}
	wsc := newWSNetConn(cliWS)
	defer wsc.Close()

	readFrame := func(label string) wsFrame {
		t.Helper()
		select {
		case f := <-framesCh:
			return f
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for ws frame (%s)", label)
			return wsFrame{}
		}
	}

	// 1. Yamux typeData header with non-zero length + body must coalesce into ONE binary WS frame.
	body := bytes.Repeat([]byte("A"), 100)
	dataHdr := buildYamuxHeader(yamuxTypeData, 0, 7, uint32(len(body)))
	if n, err := wsc.Write(dataHdr); err != nil || n != len(dataHdr) {
		t.Fatalf("write data header: n=%d err=%v", n, err)
	}
	if n, err := wsc.Write(body); err != nil || n != len(body) {
		t.Fatalf("write data body: n=%d err=%v", n, err)
	}
	f1 := readFrame("coalesced yamux data")
	if f1.msgType != websocket.BinaryMessage {
		t.Fatalf("expected binary frame, got %d", f1.msgType)
	}
	want1 := append(append([]byte(nil), dataHdr...), body...)
	if !bytes.Equal(f1.payload, want1) {
		t.Fatalf("coalesced payload mismatch: got len=%d want len=%d", len(f1.payload), len(want1))
	}

	// 2. Yamux control frame (typeWindowUpdate = 1) must flush immediately as a single 12B frame.
	winHdr := buildYamuxHeader(1, 0, 7, 4096)
	if n, err := wsc.Write(winHdr); err != nil || n != len(winHdr) {
		t.Fatalf("write window update: n=%d err=%v", n, err)
	}
	f2 := readFrame("immediate control frame")
	if !bytes.Equal(f2.payload, winHdr) {
		t.Fatalf("control frame mismatch: got %x want %x", f2.payload, winHdr)
	}

	// 3. Zero-length yamux typeData (e.g. FIN-only) must also flush immediately without buffering.
	finHdr := buildYamuxHeader(yamuxTypeData, 0x04, 7, 0)
	if n, err := wsc.Write(finHdr); err != nil || n != len(finHdr) {
		t.Fatalf("write zero-len data header: n=%d err=%v", n, err)
	}
	f3 := readFrame("immediate zero-len data frame")
	if !bytes.Equal(f3.payload, finHdr) {
		t.Fatalf("zero-len data frame mismatch: got %x want %x", f3.payload, finHdr)
	}

	// 4. Write deadline throttling: rapid writes within 1s reuse lastWriteDeadlineNs without resetting.
	dlBefore := wsc.lastWriteDeadlineNs.Load()
	if dlBefore == 0 {
		t.Fatal("expected lastWriteDeadlineNs to be populated after writes")
	}
	rawMsg := []byte("hello-throttle")
	if _, err := wsc.Write(rawMsg); err != nil {
		t.Fatalf("write raw msg: %v", err)
	}
	_ = readFrame("raw msg")
	if dlAfter := wsc.lastWriteDeadlineNs.Load(); dlAfter != dlBefore {
		t.Fatalf("expected throttled write deadline timestamp to remain %d within 1s, got %d", dlBefore, dlAfter)
	}
}

func TestTrackedStreamConn_BatchedByteAccountingAndCloseFlush(t *testing.T) {
	now := time.Now()
	cfg := sidQuotaConfig{
		normalRate:     100 << 20,
		normalBurst:    100 << 20,
		dailySoftBytes: 1 << 30,
		dailyHardBytes: 2 << 30,
		throttledRate:  1 << 20,
		throttledBurst: 1 << 20,
	}
	q := newSIDQuotaState("sid-batch", cfg, nil, now)
	if got := q.batchThresholdBytes(); got != streamAccountBatchBytes {
		t.Fatalf("expected batch threshold %d, got %d", streamAccountBatchBytes, got)
	}

	c1, c2 := net.Pipe()
	drainDone := make(chan struct{})
	go func() {
		defer close(drainDone)
		_, _ = io.Copy(io.Discard, c2)
	}()

	tc := &tunnelConn{}
	tc.active.Store(1)
	stream := &trackedStreamConn{
		Conn:   c1,
		tc:     tc,
		quota:  q,
		closed: make(chan struct{}),
	}

	// 1. Sub-threshold writes stay batched in pendingBytes without locking daily counter.
	chunk := bytes.Repeat([]byte("x"), 1000)
	for i := 0; i < 5; i++ {
		if n, err := stream.Write(chunk); err != nil || n != len(chunk) {
			t.Fatalf("small write %d failed: n=%d err=%v", i, n, err)
		}
	}
	if got := stream.pendingBytes.Load(); got != 5000 {
		t.Fatalf("expected 5000 pending bytes, got %d", got)
	}
	if got := q.daily.sum(time.Now()); got != 0 {
		t.Fatalf("expected 0 flushed daily bytes before 16 KiB threshold, got %d", got)
	}

	// 2. Crossing >= 16 KiB flushes the accumulated batch to daily counter.
	more := bytes.Repeat([]byte("y"), 12000)
	if n, err := stream.Write(more); err != nil || n != len(more) {
		t.Fatalf("threshold-crossing write failed: n=%d err=%v", n, err)
	}
	if got := stream.pendingBytes.Load(); got != 0 {
		t.Fatalf("expected 0 pending bytes after flush, got %d", got)
	}
	if got := q.daily.sum(time.Now()); got != 17000 {
		t.Fatalf("expected 17000 daily bytes after flush, got %d", got)
	}

	// 3. Residual bytes (< 16 KiB) flush cleanly on Close() without loss.
	tail := bytes.Repeat([]byte("z"), 350)
	if n, err := stream.Write(tail); err != nil || n != len(tail) {
		t.Fatalf("residual write failed: n=%d err=%v", n, err)
	}
	if got := stream.pendingBytes.Load(); got != 350 {
		t.Fatalf("expected 350 pending bytes before close, got %d", got)
	}
	_ = stream.Close()
	_ = c2.Close()
	<-drainDone

	if got := q.daily.sum(time.Now()); got != 17350 {
		t.Fatalf("expected exact 17350 daily bytes after Close(), got %d", got)
	}
	if got := tc.active.Load(); got != 0 {
		t.Fatalf("expected active stream count 0 after Close(), got %d", got)
	}

	// 4. Concurrent Read/Write/Close safety under -race.
	q2 := newSIDQuotaState("sid-race", cfg, nil, time.Now())
	p1, p2 := net.Pipe()
	tc2 := &tunnelConn{}
	tc2.active.Store(1)
	s1 := &trackedStreamConn{Conn: p1, tc: tc2, quota: q2, closed: make(chan struct{})}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		buf := make([]byte, 2048)
		for {
			if _, err := s1.Read(buf); err != nil {
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		payload := bytes.Repeat([]byte("r"), 512)
		for i := 0; i < 40; i++ {
			if _, err := p2.Write(payload); err != nil {
				return
			}
		}
		_ = p2.Close()
	}()
	wg.Wait()
	_ = s1.Close()
	if got := q2.daily.sum(time.Now()); got != 40*512 {
		t.Fatalf("expected exact %d accounted read bytes, got %d", 40*512, got)
	}
}
