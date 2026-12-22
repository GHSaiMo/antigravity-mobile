package e2ee

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestExtractClientIP_WalksChainedTrustedProxies(t *testing.T) {
	t.Cleanup(func() { SetTrustedProxyChecker(nil) })

	SetTrustedProxyChecker(func(remoteAddr string) bool {
		ip := outerPeerIP(remoteAddr)
		return ip == "192.168.50.10" || ip == "10.0.0.5"
	})

	cases := []struct {
		name       string
		remoteAddr string
		xff        string
		want       string
	}{
		{
			name:       "loopback_to_trusted_lan_proxy",
			remoteAddr: "127.0.0.1:45000",
			xff:        "203.0.113.5, 192.168.50.10",
			want:       "203.0.113.5",
		},
		{
			name:       "trusted_lan_proxy_to_loopback",
			remoteAddr: "192.168.50.10:45000",
			xff:        "198.51.100.7, 127.0.0.1",
			want:       "198.51.100.7",
		},
		{
			name:       "spoofed_leftmost_ignored_after_untrusted_client",
			remoteAddr: "192.168.50.10:45000",
			xff:        "198.51.100.1, 203.0.113.9, 10.0.0.5",
			want:       "203.0.113.9",
		},
		{
			name:       "all_trusted_falls_back_to_rightmost",
			remoteAddr: "127.0.0.1:45000",
			xff:        "127.0.0.1, 192.168.50.10",
			want:       "192.168.50.10",
		},
		{
			name:       "ipv6_client_normalized_to_64",
			remoteAddr: "192.168.50.10:45000",
			xff:        "2001:db8:abcd:0001::42, 10.0.0.5",
			want:       "2001:db8:abcd:1::/64",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/e2ee/pair", nil)
			req.RemoteAddr = tc.remoteAddr
			req.Header.Set("X-Forwarded-For", tc.xff)
			if got := extractClientIP(req); got != tc.want {
				t.Fatalf("extractClientIP(%q via %s) = %q, want %q", tc.xff, tc.remoteAddr, got, tc.want)
			}
		})
	}
}

func TestHandleWS_FailsClosedOnTicketWhenPeekTicketDeviceUnconfigured(t *testing.T) {
	keyA := make([]byte, KeySize)
	for i := range keyA {
		keyA[i] = byte(i + 91)
	}
	const (
		devA = "dev-ws-failclosed"
		tokA = "tok-ws-failclosed"
	)

	var innerDials atomic.Int32
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		innerDials.Add(1)
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _, _ = conn.ReadMessage()
	}))
	defer inner.Close()

	h := &Handler{
		LookupKey: func(id string) ([]byte, bool) {
			return keyA, id == devA
		},
		ValidateToken: func(tok string) (string, bool) {
			if tok == tokA {
				return devA, true
			}
			return "", false
		},
		// PeekTicketDevice intentionally nil: ?ticket= must fail closed rather than bypassing auth.
		LocalWSAddr: func() string { return strings.TrimPrefix(inner.URL, "http://") },
	}

	outerSrv := httptest.NewServer(http.HandlerFunc(h.HandleWS))
	defer outerSrv.Close()
	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devA

	expectClose := func(name string, frame WSOpenFrame) {
		t.Helper()
		c, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("%s: dial: %v", name, err)
		}
		defer c.Close()
		openRaw, _ := json.Marshal(frame)
		enc0, err := Encrypt(keyA, openRaw, FrameAAD(devA, "ws-open"))
		if err != nil {
			t.Fatalf("%s: encrypt: %v", name, err)
		}
		if err := c.WriteMessage(websocket.BinaryMessage, enc0); err != nil {
			t.Fatalf("%s: write: %v", name, err)
		}
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, _, err = c.ReadMessage()
		ce, ok := err.(*websocket.CloseError)
		if !ok || ce.Code != websocket.ClosePolicyViolation || ce.Text != "invalid_auth" {
			t.Fatalf("%s: got err=%v, want ClosePolicyViolation/invalid_auth", name, err)
		}
	}

	expectClose("ticket_only_without_peek", WSOpenFrame{
		Path: "/gateway/events?ticket=forged_ticket_123",
	})
	expectClose("bearer_plus_unverifiable_ticket", WSOpenFrame{
		Path:    "/gateway/events?ticket=other_device_ticket",
		Headers: map[string]string{"Authorization": "Bearer " + tokA},
	})

	if got := innerDials.Load(); got != 0 {
		t.Fatalf("inner loopback server dialed %d times for unverifiable tickets, want 0", got)
	}
}
