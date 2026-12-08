package relay

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type discardNetConn struct {
	net.Conn
}

func (discardNetConn) Write(p []byte) (int, error)         { return len(p), nil }
func (discardNetConn) Read(p []byte) (int, error)          { return 0, io.EOF }
func (discardNetConn) Close() error                        { return nil }
func (discardNetConn) LocalAddr() net.Addr                 { return &net.TCPAddr{} }
func (discardNetConn) RemoteAddr() net.Addr                { return &net.TCPAddr{} }
func (discardNetConn) SetDeadline(time.Time) error         { return nil }
func (discardNetConn) SetReadDeadline(time.Time) error     { return nil }
func (discardNetConn) SetWriteDeadline(time.Time) error    { return nil }

func BenchmarkRelayThroughput(b *testing.B) {
	b.Run("YamuxCoalescedWSWrite_16KB", func(b *testing.B) {
		upgrader := websocket.Upgrader{
			ReadBufferSize:  64 << 10,
			WriteBufferSize: 64 << 10,
			CheckOrigin:     func(*http.Request) bool { return true },
		}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}))
		defer srv.Close()

		wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
		dialer := websocket.Dialer{
			ReadBufferSize:  64 << 10,
			WriteBufferSize: 64 << 10,
			WriteBufferPool: relayClientWSWriteBufferPool,
		}
		cliWS, _, err := dialer.Dial(wsURL, nil)
		if err != nil {
			b.Fatalf("dial ws: %v", err)
		}
		wsc := newWSNetConn(cliWS)
		defer wsc.Close()

		payload := bytes.Repeat([]byte("R"), 16<<10)
		hdr := buildYamuxHeader(yamuxTypeData, 0, 1, uint32(len(payload)))

		b.ReportAllocs()
		b.SetBytes(int64(len(hdr) + len(payload)))
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := wsc.Write(hdr); err != nil {
				b.Fatalf("write hdr: %v", err)
			}
			if _, err := wsc.Write(payload); err != nil {
				b.Fatalf("write payload: %v", err)
			}
		}
	})

	b.Run("TrackedStreamConnBatchedAccounting_4KB", func(b *testing.B) {
		cfg := sidQuotaConfig{
			normalRate:     0, // pure accounting overhead benchmark without artificial pacing sleep
			normalBurst:    0,
			dailySoftBytes: 1 << 50,
			dailyHardBytes: 2 << 50,
			throttledRate:  0,
			throttledBurst: 0,
		}
		q := newSIDQuotaState("sid-bench", cfg, nil, time.Now())
		tc := &tunnelConn{}
		tc.active.Store(1)
		stream := &trackedStreamConn{
			Conn:   discardNetConn{},
			tc:     tc,
			quota:  q,
			closed: make(chan struct{}),
		}
		defer stream.Close()

		chunk := bytes.Repeat([]byte("A"), 4<<10)
		b.ReportAllocs()
		b.SetBytes(int64(len(chunk)))
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := stream.Write(chunk); err != nil {
				b.Fatalf("write chunk: %v", err)
			}
		}
	})
}
