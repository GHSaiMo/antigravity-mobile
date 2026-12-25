package auth

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"antigravity-mobile/internal/e2ee"
)

func TestExtractClientIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		expectedIP string
	}{
		{
			name:       "Direct Public RemoteAddr without headers",
			remoteAddr: "117.136.12.34:54321",
			headers:    nil,
			expectedIP: "117.136.12.34",
		},
		{
			name:       "Direct IPv6 RemoteAddr without headers",
			remoteAddr: "[2409:8a00:1234::56]:49152",
			headers:    nil,
			expectedIP: "2409:8a00:1234::56",
		},
		{
			name:       "Loopback with CF-Connecting-IP",
			remoteAddr: "127.0.0.1:58900",
			headers: map[string]string{
				"CF-Connecting-IP": "203.0.113.195",
			},
			expectedIP: "203.0.113.195",
		},
		{
			name:       "Loopback with X-Real-IP",
			remoteAddr: "127.0.0.1:58900",
			headers: map[string]string{
				"X-Real-IP": "198.51.100.5",
			},
			expectedIP: "198.51.100.5",
		},
		{
			// The last hop is appended by our own proxy; earlier entries are client-supplied.
			name:       "Loopback with X-Forwarded-For multi-hop",
			remoteAddr: "127.0.0.1:58900",
			headers: map[string]string{
				"X-Forwarded-For": "203.0.113.10, 198.51.100.1",
			},
			expectedIP: "198.51.100.1",
		},
		{
			name:       "Public RemoteAddr ignores spoofed X-Forwarded-For",
			remoteAddr: "117.136.12.34:54321",
			headers: map[string]string{
				"X-Forwarded-For": "1.2.3.4",
			},
			expectedIP: "117.136.12.34",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			req.RemoteAddr = tc.remoteAddr
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}

			ip := ExtractClientIP(req)
			if ip != tc.expectedIP {
				t.Errorf("expected %s, got %s", tc.expectedIP, ip)
			}
		})
	}
}

func TestRateLimitKeyIP(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"127.0.0.1:12345", "loopback"},
		{"[::1]:58900", "loopback"},
		{"192.168.1.50:8080", "192.168.1.50"},
		{"10.0.0.1", "10.0.0.1"},
		{"[2001:db8:abcd:0012:1:2:3:4]:1234", "2001:db8:abcd:12::/64"},
		{"2001:db8:abcd:0012:9:8:7:6", "2001:db8:abcd:12::/64"},
		{"invalid-host", "invalid-host"},
	}

	for _, tc := range tests {
		got := RateLimitKeyIP(tc.input)
		if got != tc.expected {
			t.Errorf("RateLimitKeyIP(%q) = %q; want %q", tc.input, got, tc.expected)
		}
	}
}


func TestExtractClientIP_ForwardedHeaderTrust(t *testing.T) {
	mk := func(remote string, h map[string]string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = remote
		for k, v := range h {
			r.Header.Set(k, v)
		}
		return r
	}
	// Non-loopback peers can never choose their IP.
	if got := ExtractClientIP(mk("192.168.1.9:1", map[string]string{"X-Forwarded-For": "1.2.3.4"})); got != "192.168.1.9" {
		t.Errorf("got %s", got)
	}
	// Cloudflare request: CF-Connecting-IP wins; client-supplied XFF/X-Real-IP are ignored.
	if got := ExtractClientIP(mk("127.0.0.1:1", map[string]string{"CF-Connecting-IP": "9.9.9.9", "CF-Ray": "x", "X-Real-IP": "6.6.6.6"})); got != "9.9.9.9" {
		t.Errorf("got %s", got)
	}
	if got := ExtractClientIP(mk("127.0.0.1:1", map[string]string{"CF-Ray": "x", "X-Forwarded-For": "6.6.6.6"})); got != "127.0.0.1" {
		t.Errorf("got %s", got)
	}
	// Local proxy: nearest hop (last XFF entry), not the client-supplied first one.
	if got := ExtractClientIP(mk("127.0.0.1:1", map[string]string{"X-Forwarded-For": "6.6.6.6, 8.8.8.8"})); got != "8.8.8.8" {
		t.Errorf("got %s", got)
	}
	// Local proxy (e.g. Caddy/Traefik) appending XFF must beat client-spoofed X-Real-IP and bare CF-Connecting-IP (MED-04).
	if got := ExtractClientIP(mk("127.0.0.1:1", map[string]string{
		"X-Forwarded-For":  "1.1.1.1, 198.51.100.77",
		"X-Real-IP":        "6.6.6.6",
		"CF-Connecting-IP": "7.7.7.7",
	})); got != "198.51.100.77" {
		t.Errorf("expected rightmost XFF 198.51.100.77, got %s", got)
	}
	if !IsProxiedRequest(mk("127.0.0.1:1", map[string]string{"X-Forwarded-Proto": "https"})) {
		t.Errorf("expected X-Forwarded-Proto to mark request as proxied")
	}
	if IsProxiedRequest(mk("127.0.0.1:1", nil)) {
		t.Errorf("plain loopback must not be marked as proxied")
	}
}

func TestIPv6AddressClassification(t *testing.T) {
	if !IsLoopbackAddr("[::1]:54321") || !IsLoopbackAddr("[::1]") || !IsLoopbackAddr("::1") {
		t.Fatalf("expected IPv6 loopback variants to be recognized")
	}
	if !IsPrivateLANAddr("[fd7a:115c:a1e0::1]:54321") || !IsPrivateLANAddr("[fd00::10]") || !IsPrivateLANAddr("[fe80::1]:1234") {
		t.Fatalf("expected private/ULA/Tailscale/link-local IPv6 to be recognized as private LAN")
	}
	if IsPrivateLANAddr("[2408:8207::1]:54321") || IsPrivateLANAddr("2408:8207::1") {
		t.Fatalf("public global unicast IPv6 must NOT be classified as private LAN")
	}
}

func TestExtractClientIP_RelayTransport(t *testing.T) {
	mkRelay := func(remote string, h map[string]string, relay bool) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/e2ee/rpc", nil)
		r.RemoteAddr = remote
		for k, v := range h {
			r.Header.Set(k, v)
		}
		if relay {
			r = r.WithContext(e2ee.WithRelayTransport(r.Context()))
		}
		return r
	}

	// Non-relay non-loopback peer ignores all forwarded headers.
	if got := ExtractClientIP(mkRelay("198.51.100.20:443", map[string]string{
		"CF-Connecting-IP": "203.0.113.50",
		"CF-Ray":           "abc123",
		"X-Forwarded-For":  "203.0.113.77",
	}, false)); got != "198.51.100.20" {
		t.Fatalf("non-relay non-loopback must ignore forwarded headers, got %s", got)
	}

	// Relay transport with CF-Ray + valid CF-Connecting-IP honors CF-Connecting-IP.
	if got := ExtractClientIP(mkRelay("198.51.100.20:443", map[string]string{
		"CF-Connecting-IP": "203.0.113.50",
		"CF-Ray":           "abc123",
		"X-Forwarded-For":  "1.2.3.4, 198.51.100.99",
	}, true)); got != "203.0.113.50" {
		t.Fatalf("relay with CF-Ray expected 203.0.113.50, got %s", got)
	}

	// Relay transport without CF-Ray ignores forged CF-Connecting-IP/X-Real-IP and takes rightmost valid XFF.
	if got := ExtractClientIP(mkRelay("198.51.100.20:443", map[string]string{
		"CF-Connecting-IP": "9.9.9.9",
		"X-Real-IP":        "8.8.8.8",
		"X-Forwarded-For":  "1.2.3.4, 203.0.113.77",
	}, true)); got != "203.0.113.77" {
		t.Fatalf("relay without CF-Ray expected rightmost XFF 203.0.113.77, got %s", got)
	}

	// Relay transport with bare CF-Connecting-IP (no CF-Ray, no XFF) falls back to remote peer IP.
	if got := ExtractClientIP(mkRelay("198.51.100.20:443", map[string]string{
		"CF-Connecting-IP": "9.9.9.9",
	}, true)); got != "198.51.100.20" {
		t.Fatalf("relay with bare CF-Connecting-IP must not trust it, got %s", got)
	}
}

func TestExtractClientIP_TrustedProxyCIDRsAndForceE2EE(t *testing.T) {
	t.Cleanup(func() { SetTrustedProxyCIDRs(nil) })

	if _, err := ParseTrustedProxyCIDRs("192.168.50.10, not-an-ip"); err == nil {
		t.Fatalf("expected error for invalid trusted proxy entry")
	}

	cidrs, err := ParseTrustedProxyCIDRs("192.168.50.10, 10.20.0.0/24, fd00::10")
	if err != nil {
		t.Fatalf("ParseTrustedProxyCIDRs failed: %v", err)
	}
	SetTrustedProxyCIDRs(cidrs)

	mk := func(remote string, h map[string]string, forcedE2EE bool) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", nil)
		r.RemoteAddr = remote
		for k, v := range h {
			r.Header.Set(k, v)
		}
		if forcedE2EE {
			ctx := e2ee.WithRelayTransport(r.Context())
			ctx = e2ee.WithForcedE2EEExternalTransport(ctx)
			r = r.WithContext(ctx)
		}
		return r
	}

	// Split-host LAN cloudflared connector listed in MGY_TRUSTED_PROXY_CIDRS honors CF-Connecting-IP + CF-Ray.
	reqCF := mk("192.168.50.10:51234", map[string]string{
		"CF-Connecting-IP": "203.0.113.88",
		"CF-Ray":           "8abc1234-LAX",
		"X-Forwarded-For":  "1.2.3.4, 203.0.113.88",
	}, false)
	if !IsProxiedRequest(reqCF) {
		t.Fatalf("expected IsProxiedRequest=true for split-host cloudflared request")
	}
	if got := ExtractClientIP(reqCF); got != "203.0.113.88" {
		t.Fatalf("expected real client IP 203.0.113.88 from trusted split-host cloudflared, got %s", got)
	}

	// Chained trusted proxies in X-Forwarded-For skip trusted intermediate hop and return first untrusted client IP.
	reqChain := mk("10.20.0.5:44321", map[string]string{
		"X-Forwarded-For": "198.51.100.7, 192.168.50.10",
	}, false)
	if got := ExtractClientIP(reqChain); got != "198.51.100.7" {
		t.Fatalf("expected chained XFF to skip trusted hop 192.168.50.10 and return 198.51.100.7, got %s", got)
	}

	// Trusted IPv6 proxy honors X-Real-IP when no CF-Ray / XFF is present.
	reqV6 := mk("[fd00::10]:54321", map[string]string{
		"X-Real-IP": "203.0.113.42",
	}, false)
	if got := ExtractClientIP(reqV6); got != "203.0.113.42" {
		t.Fatalf("expected IPv6 trusted proxy to extract X-Real-IP 203.0.113.42, got %s", got)
	}

	// Untrusted LAN peer spoofing CF-Ray/CF-Connecting-IP under MGY_FORCE_E2EE=1 must NOT be trusted for IP extraction.
	reqSpoof := mk("192.168.50.99:55555", map[string]string{
		"CF-Connecting-IP": "203.0.113.99",
		"CF-Ray":           "forged-ray",
		"X-Forwarded-For":  "203.0.113.99",
	}, true)
	if got := ExtractClientIP(reqSpoof); got != "192.168.50.99" {
		t.Fatalf("untrusted LAN peer under MGY_FORCE_E2EE=1 must ignore forged headers, got %s", got)
	}

	// Trusted split-host connector under MGY_FORCE_E2EE=1 still honors CF-Connecting-IP.
	reqTrustedForce := mk("192.168.50.10:51235", map[string]string{
		"CF-Connecting-IP": "203.0.113.77",
		"CF-Ray":           "8def5678-SJC",
	}, true)
	if got := ExtractClientIP(reqTrustedForce); got != "203.0.113.77" {
		t.Fatalf("trusted proxy under MGY_FORCE_E2EE=1 expected 203.0.113.77, got %s", got)
	}
}

func TestIsVirtualNetworkInterface(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{name: "br-a1b2c3d4e5f6", want: true},
		{name: "veth8a91c0f", want: true},
		{name: "virbr0", want: true},
		{name: "lxcbr0", want: true},
		{name: "incusbr0", want: true},
		{name: "cni0", want: true},
		{name: "flannel.1", want: true},
		{name: "cali1a2b3c4d", want: true},
		{name: "calico123", want: true},
		{name: "cilium_host", want: true},
		{name: "podman0", want: true},
		{name: "docker0", want: true},
		{name: "tailscale0", want: true},
		{name: "utun4", want: true},
		{name: "eth0", want: false},
		{name: "en0", want: false},
		{name: "wlan0", want: false},
		{name: "enp0s18", want: false},
	}

	for _, tc := range tests {
		if got := isVirtualNetworkInterface(tc.name); got != tc.want {
			t.Errorf("isVirtualNetworkInterface(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSelectLANIPv4(t *testing.T) {
	upRunning := net.FlagUp | net.FlagRunning | net.FlagBroadcast
	upNoCarrier := net.FlagUp | net.FlagBroadcast

	tests := []struct {
		name       string
		candidates []lanInterfaceCandidate
		want       string
	}{
		{
			name: "public VPS with docker compose bridges returns empty",
			candidates: []lanInterfaceCandidate{
				{name: "lo", flags: net.FlagUp | net.FlagRunning | net.FlagLoopback, ips: []net.IP{net.ParseIP("127.0.0.1")}},
				{name: "eth0", flags: upRunning, ips: []net.IP{net.ParseIP("203.0.113.10")}},
				{name: "br-a1b2c3d4e5f6", flags: upNoCarrier, ips: []net.IP{net.ParseIP("192.168.96.1")}},
				{name: "br-112233445566", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.64.1")}},
				{name: "docker0", flags: upNoCarrier, ips: []net.IP{net.ParseIP("172.17.0.1")}},
				{name: "tailscale0", flags: upRunning, ips: []net.IP{net.ParseIP("100.64.0.43")}},
			},
			want: "",
		},
		{
			name: "skips NO-CARRIER physical NIC in favor of running Wi-Fi",
			candidates: []lanInterfaceCandidate{
				{name: "eth0", flags: upNoCarrier, ips: []net.IP{net.ParseIP("192.168.1.10")}},
				{name: "wlan0", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.50.22")}},
			},
			want: "192.168.50.22",
		},
		{
			name: "prefers running physical NIC over non-physical NIC",
			candidates: []lanInterfaceCandidate{
				{name: "enp0s18", flags: upRunning, ips: []net.IP{net.ParseIP("10.0.0.5")}},
				{name: "en0", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.1.88")}},
			},
			want: "192.168.1.88",
		},
		{
			name: "ignores APIPA and proxy fake-IP addresses",
			candidates: []lanInterfaceCandidate{
				{name: "en0", flags: upRunning, ips: []net.IP{net.ParseIP("169.254.1.2"), net.ParseIP("198.18.0.1"), net.ParseIP("192.168.2.9")}},
			},
			want: "192.168.2.9",
		},
		{
			name: "deprioritizes Windows Mobile Hotspot ICS 192.168.137.1 in favor of real WLAN",
			candidates: []lanInterfaceCandidate{
				{name: "本地连接* 10", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.137.1")}},
				{name: "Local Area Connection* 1", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.137.1")}},
				{name: "WLAN", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.50.88")}},
			},
			want: "192.168.50.88",
		},
		{
			name: "deprioritizes 192.168.137.1 even on Ethernet when real LAN NIC exists",
			candidates: []lanInterfaceCandidate{
				{name: "Ethernet", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.137.1")}},
				{name: "Wi-Fi", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.1.42")}},
			},
			want: "192.168.1.42",
		},
		{
			name: "falls back to Windows Mobile Hotspot 192.168.137.1 when no other LAN IP exists",
			candidates: []lanInterfaceCandidate{
				{name: "本地连接* 10", flags: upRunning, ips: []net.IP{net.ParseIP("192.168.137.1")}},
			},
			want: "192.168.137.1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := selectLANIPv4(tc.candidates); got != tc.want {
				t.Errorf("selectLANIPv4() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDetectNetworkAddresses_EnvOverride(t *testing.T) {
	t.Setenv("MULTIGRAVITY_LAN_IPV4", "100.64.0.10")
	t.Setenv("LAN_IPV4", "192.168.1.5")
	if got := DetectNetworkAddresses().LANIPv4; got != "100.64.0.10" {
		t.Fatalf("expected MULTIGRAVITY_LAN_IPV4 override, got %q", got)
	}

	t.Setenv("MULTIGRAVITY_LAN_IPV4", "")
	if got := DetectNetworkAddresses().LANIPv4; got != "192.168.1.5" {
		t.Fatalf("expected LAN_IPV4 fallback override, got %q", got)
	}
}

func TestCleanIPAndRateLimitKeyIP_BracketedBareIPv6(t *testing.T) {
	if got := CleanIP("[2001:db8:abcd:0012:1:2:3:4]"); got != "2001:db8:abcd:0012:1:2:3:4" {
		t.Fatalf("CleanIP bracketed bare IPv6 = %q, want stripped IPv6", got)
	}
	if got := RateLimitKeyIP("[2001:db8:abcd:0012:1:2:3:4]"); got != "2001:db8:abcd:12::/64" {
		t.Fatalf("RateLimitKeyIP bracketed bare IPv6 = %q, want 2001:db8:abcd:12::/64", got)
	}
	if got := RateLimitKeyIP("[::1]"); got != "loopback" {
		t.Fatalf("RateLimitKeyIP bracketed bare loopback = %q, want loopback", got)
	}

	t.Cleanup(func() { SetTrustedProxyCIDRs(nil) })
	cidrs, err := ParseTrustedProxyCIDRs("fd00::10")
	if err != nil {
		t.Fatalf("ParseTrustedProxyCIDRs: %v", err)
	}
	SetTrustedProxyCIDRs(cidrs)
	if !IsTrustedProxyAddr("[fd00::10]") {
		t.Fatalf("expected IsTrustedProxyAddr to match bracketed bare IPv6")
	}
}
