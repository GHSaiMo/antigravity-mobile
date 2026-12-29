package config

import (
	"net/url"
	"testing"
	"time"
)

func TestParseWindowsProxyServer(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "empty", raw: "", want: ""},
		{name: "whitespace", raw: "   ", want: ""},
		{name: "bare host port", raw: "127.0.0.1:7897", want: "http://127.0.0.1:7897"},
		{name: "explicit http", raw: "http://127.0.0.1:7897", want: "http://127.0.0.1:7897"},
		{name: "explicit https", raw: "https://proxy.corp.local:8443", want: "https://proxy.corp.local:8443"},
		{name: "explicit socks5", raw: "socks5://127.0.0.1:10808", want: "socks5://127.0.0.1:10808"},
		{name: "bare socks normalized to socks5", raw: "socks://127.0.0.1:10808", want: "socks5://127.0.0.1:10808"},
		{name: "ipv6 loopback", raw: "[::1]:7897", want: "http://[::1]:7897"},
		{
			name: "per-protocol prefers https as http CONNECT proxy",
			raw:  "http=127.0.0.1:8080;https=127.0.0.1:8443;ftp=127.0.0.1:2121;socks=127.0.0.1:10808",
			want: "http://127.0.0.1:8443",
		},
		{
			name: "per-protocol falls back to http before socks",
			raw:  "http=127.0.0.1:10809;socks=127.0.0.1:10808",
			want: "http://127.0.0.1:10809",
		},
		{
			name: "per-protocol socks only",
			raw:  "socks=127.0.0.1:10808",
			want: "socks5://127.0.0.1:10808",
		},
		{
			name: "per-protocol socks5h",
			raw:  "socks5h=127.0.0.1:10808",
			want: "socks5h://127.0.0.1:10808",
		},
		{
			name: "per-protocol with explicit scheme after equals",
			raw:  "https=http://127.0.0.1:7897",
			want: "http://127.0.0.1:7897",
		},
		{name: "ftp only ignored", raw: "ftp=127.0.0.1:2121", want: ""},
		{name: "invalid spaces", raw: "bad host:7890", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseWindowsProxyServer(tc.raw)
			gotStr := ""
			if got != nil {
				gotStr = got.String()
			}
			if gotStr != tc.want {
				t.Fatalf("parseWindowsProxyServer(%q) = %q, want %q", tc.raw, gotStr, tc.want)
			}
		})
	}
}

func clearProxyEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, "")
	}
}

func TestDetectLocalProxy_SystemProxyAndPortPriority(t *testing.T) {
	clearProxyEnv(t)

	origSys := systemProxyDetector
	origDial := proxyPortDialer
	t.Cleanup(func() {
		systemProxyDetector = origSys
		proxyPortDialer = origDial
		resetLocalProxyCacheForTest()
	})

	// 1. Reachable loopback system proxy is selected and preserves scheme across cache hits.
	resetLocalProxyCacheForTest()
	sysCalls := 0
	systemProxyDetector = func() *url.URL {
		sysCalls++
		return parseWindowsProxyServer("socks=127.0.0.1:10808")
	}
	proxyPortDialer = func(addr string, _ time.Duration) bool {
		return addr == "127.0.0.1:10808"
	}
	first := DetectLocalProxy()
	if first == nil || first.String() != "socks5://127.0.0.1:10808" {
		t.Fatalf("first DetectLocalProxy() = %v, want socks5://127.0.0.1:10808", first)
	}
	second := DetectLocalProxy()
	if second == nil || second.String() != "socks5://127.0.0.1:10808" || sysCalls != 1 {
		t.Fatalf("cached DetectLocalProxy() = %v (sysCalls=%d), want socks5://127.0.0.1:10808 (sysCalls=1)", second, sysCalls)
	}

	// 2. Stale unreachable loopback system proxy is skipped; port probe prefers 10809 (HTTP) ahead of 10808.
	resetLocalProxyCacheForTest()
	systemProxyDetector = func() *url.URL {
		return parseWindowsProxyServer("127.0.0.1:7897")
	}
	proxyPortDialer = func(addr string, _ time.Duration) bool {
		return addr == "127.0.0.1:10809" || addr == "127.0.0.1:10808"
	}
	got := DetectLocalProxy()
	if got == nil || got.String() != "http://127.0.0.1:10809" {
		t.Fatalf("stale loopback fallback = %v, want http://127.0.0.1:10809", got)
	}

	// 3. Clash Verge Rev default port 7897 is detected when 7890 is closed.
	resetLocalProxyCacheForTest()
	systemProxyDetector = func() *url.URL { return nil }
	proxyPortDialer = func(addr string, _ time.Duration) bool {
		return addr == "127.0.0.1:7897"
	}
	got = DetectLocalProxy()
	if got == nil || got.String() != "http://127.0.0.1:7897" {
		t.Fatalf("7897 port probe = %v, want http://127.0.0.1:7897", got)
	}

	// 4. Non-loopback corporate system proxy is trusted without loopback dial filtering.
	resetLocalProxyCacheForTest()
	systemProxyDetector = func() *url.URL {
		return parseWindowsProxyServer("10.0.0.8:3128")
	}
	proxyPortDialer = func(string, time.Duration) bool { return false }
	got = DetectLocalProxy()
	if got == nil || got.String() != "http://10.0.0.8:3128" {
		t.Fatalf("non-loopback system proxy = %v, want http://10.0.0.8:3128", got)
	}

	// 5. Explicit environment variable takes priority over cached proxy.
	t.Setenv("HTTPS_PROXY", "127.0.0.1:9999")
	got = DetectLocalProxy()
	if got == nil || got.String() != "http://127.0.0.1:9999" {
		t.Fatalf("env override = %v, want http://127.0.0.1:9999", got)
	}
}

func TestResolveFallbackProxyForURL(t *testing.T) {
	clearProxyEnv(t)
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	origSys := systemProxyDetector
	origDial := proxyPortDialer
	t.Cleanup(func() {
		systemProxyDetector = origSys
		proxyPortDialer = origDial
		resetLocalProxyCacheForTest()
	})

	resetLocalProxyCacheForTest()
	systemProxyDetector = func() *url.URL {
		return parseWindowsProxyServer("127.0.0.1:7890")
	}
	proxyPortDialer = func(addr string, _ time.Duration) bool {
		return addr == "127.0.0.1:7890"
	}

	// 1. Public HTTPS and WSS URLs fall back to detected system/local proxy when no env proxy is set.
	for _, target := range []string{
		"https://dispatcher.multigravity.app/api/tunnel/register",
		"wss://r-a0eb7ed6.jp2.multigravity.app/_mgy_tunnel",
		"http://example.com/healthz",
	} {
		got := ResolveFallbackProxyForURL(target)
		if got == nil || got.String() != "http://127.0.0.1:7890" {
			t.Fatalf("ResolveFallbackProxyForURL(%q) = %v, want http://127.0.0.1:7890", target, got)
		}
	}

	// 2. Non-public targets (loopback, RFC 1918 LAN, link-local, Tailscale CGNAT, localhost, *.local) never use proxy.
	for _, target := range []string{
		"http://127.0.0.1:58900/api/tunnel/register",
		"http://localhost:58900/healthz",
		"ws://[::1]:58900/_mgy_tunnel",
		"http://192.168.50.9:58900",
		"http://10.0.0.5:58900",
		"http://172.16.1.8:58900",
		"http://100.127.136.64:58900",
		"http://169.254.1.1:58900",
		"http://nas.local:58900",
		"ftp://example.com/file",
	} {
		if got := ResolveFallbackProxyForURL(target); got != nil {
			t.Fatalf("ResolveFallbackProxyForURL(%q) = %v, want nil for non-public target", target, got)
		}
	}

	// 3. NO_PROXY exclusions are strictly honored (suffix, port-scoped, CIDR, and wildcard).
	t.Setenv("NO_PROXY", ".multigravity.app,203.0.113.0/24,example.org:8443")
	if got := ResolveFallbackProxyForURL("https://dispatcher.multigravity.app/api/tunnel/register"); got != nil {
		t.Fatalf("expected NO_PROXY suffix match to return nil, got %v", got)
	}
	if got := ResolveFallbackProxyForURL("https://203.0.113.42/healthz"); got != nil {
		t.Fatalf("expected NO_PROXY CIDR match to return nil, got %v", got)
	}
	if got := ResolveFallbackProxyForURL("https://example.org:8443/api"); got != nil {
		t.Fatalf("expected NO_PROXY port match to return nil, got %v", got)
	}
	if got := ResolveFallbackProxyForURL("https://example.org:443/api"); got == nil || got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("expected non-matching port to still use proxy, got %v", got)
	}

	t.Setenv("NO_PROXY", "*")
	if got := ResolveFallbackProxyForURL("https://example.com/api"); got != nil {
		t.Fatalf("expected NO_PROXY=* to return nil, got %v", got)
	}

	// 4. Explicit HTTPS_PROXY env takes priority over system/local proxy.
	t.Setenv("NO_PROXY", "")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:9999")
	got := ResolveFallbackProxyForURL("wss://r-a0eb7ed6.jp2.multigravity.app/_mgy_tunnel")
	if got == nil || got.String() != "http://127.0.0.1:9999" {
		t.Fatalf("env HTTPS_PROXY priority = %v, want http://127.0.0.1:9999", got)
	}
}
