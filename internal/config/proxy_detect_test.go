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
