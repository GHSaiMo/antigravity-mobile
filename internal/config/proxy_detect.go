package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	localProxyCacheTTL   = 60 * time.Second
	localProxyDialBudget = 150 * time.Millisecond
)

// commonLocalProxyPorts lists common local proxy HTTP/mixed ports in priority order.
// HTTP-capable ports (e.g. 7897 Clash Verge Rev, 10809 v2rayN HTTP, 2081 NekoBox HTTP)
// are prioritized ahead of ports that may be SOCKS5-only on older clients (10808, 1080).
var commonLocalProxyPorts = []int{7890, 7897, 10809, 10808, 2081, 6152, 1080}

var (
	localProxyMu        sync.Mutex
	cachedProxyRaw      string
	cachedPortCheckedAt time.Time

	// Overridable hooks for deterministic unit testing.
	systemProxyDetector = detectSystemProxy
	proxyPortDialer     = func(addr string, timeout time.Duration) bool {
		conn, err := net.DialTimeout("tcp", addr, timeout)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}
)

// DetectLocalProxy checks standard proxy environment variables first, then the OS system proxy
// (e.g. Windows Internet Settings registry), and finally probes common local proxy ports
// (Clash / Clash Verge Rev / v2rayN / NekoBox / Surge) with a 60s cache so repeated HTTP
// client constructions do not block on loopback dials.
func DetectLocalProxy() *url.URL {
	for _, envKey := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		if u := parseProxyURL(os.Getenv(envKey), "http"); u != nil {
			return u
		}
	}

	now := time.Now()
	localProxyMu.Lock()
	if !cachedPortCheckedAt.IsZero() && now.Sub(cachedPortCheckedAt) < localProxyCacheTTL {
		raw := cachedProxyRaw
		localProxyMu.Unlock()
		if raw == "" {
			return nil
		}
		if u, err := url.Parse(raw); err == nil {
			return u
		}
		return nil
	}
	localProxyMu.Unlock()

	detected := systemProxyDetector()
	if detected != nil && isLoopbackHost(detected.Hostname()) {
		if addr := proxyDialAddr(detected); addr == "" || !proxyPortDialer(addr, localProxyDialBudget) {
			// Ignore stale system proxy entries pointing to a loopback port that is not listening.
			detected = nil
		}
	}
	if detected == nil {
		detected = probeLocalProxyPorts(commonLocalProxyPorts)
	}

	var detectedRaw string
	if detected != nil {
		detectedRaw = detected.String()
	}

	localProxyMu.Lock()
	cachedProxyRaw = detectedRaw
	cachedPortCheckedAt = time.Now()
	localProxyMu.Unlock()

	return detected
}

func resetLocalProxyCacheForTest() {
	localProxyMu.Lock()
	cachedProxyRaw = ""
	cachedPortCheckedAt = time.Time{}
	localProxyMu.Unlock()
}

// probeLocalProxyPorts dials all candidate loopback ports concurrently so Windows TCP
// SYN retries on closed loopback ports are bounded to a single 150ms window while
// preserving deterministic port priority order.
func probeLocalProxyPorts(ports []int) *url.URL {
	if len(ports) == 0 {
		return nil
	}
	reachable := make([]bool, len(ports))
	var wg sync.WaitGroup
	for i, p := range ports {
		wg.Add(1)
		go func(idx, port int) {
			defer wg.Done()
			addr := fmt.Sprintf("127.0.0.1:%d", port)
			reachable[idx] = proxyPortDialer(addr, localProxyDialBudget)
		}(i, p)
	}
	wg.Wait()

	for i, ok := range reachable {
		if ok {
			return &url.URL{
				Scheme: "http",
				Host:   fmt.Sprintf("127.0.0.1:%d", ports[i]),
			}
		}
	}
	return nil
}

// parseWindowsProxyServer parses the Windows Registry `Internet Settings\ProxyServer` value.
// Supported forms:
//   - "127.0.0.1:7897" or "http://127.0.0.1:7897"
//   - "http=127.0.0.1:7890;https=127.0.0.1:7890;socks=127.0.0.1:7891"
//   - "socks=127.0.0.1:10808"
//
// Note that in Windows ProxyServer syntax, `https=host:port` specifies an HTTP CONNECT proxy
// used for HTTPS traffic (not TLS-to-proxy), so it defaults to the `http` scheme unless the
// value explicitly carries a scheme.
func parseWindowsProxyServer(raw string) *url.URL {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}

	if !strings.Contains(trimmed, "=") {
		cleaned := strings.TrimSpace(strings.Trim(trimmed, ";"))
		return parseProxyURL(cleaned, "http")
	}

	var httpsProxy, httpProxy, socksProxy *url.URL
	for _, entry := range strings.Split(trimmed, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(k))
		addr := strings.TrimSpace(v)
		switch proto {
		case "https":
			if httpsProxy == nil {
				httpsProxy = parseProxyURL(addr, "http")
			}
		case "http":
			if httpProxy == nil {
				httpProxy = parseProxyURL(addr, "http")
			}
		case "socks", "socks5", "socks5h":
			if socksProxy == nil {
				defaultScheme := "socks5"
				if proto == "socks5h" {
					defaultScheme = "socks5h"
				}
				socksProxy = parseProxyURL(addr, defaultScheme)
			}
		}
	}

	if httpsProxy != nil {
		return httpsProxy
	}
	if httpProxy != nil {
		return httpProxy
	}
	return socksProxy
}

func parseProxyURL(raw, defaultScheme string) *url.URL {
	val := strings.TrimSpace(raw)
	if val == "" || strings.ContainsAny(val, " \t\r\n") {
		return nil
	}
	if !strings.Contains(val, "://") {
		val = defaultScheme + "://" + val
	}
	u, err := url.Parse(val)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks5h":
		u.Scheme = scheme
	case "socks":
		// Go's net/http Transport recognizes socks5 / socks5h, not bare socks.
		u.Scheme = "socks5"
	default:
		return nil
	}
	return u
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func proxyDialAddr(u *url.URL) string {
	if u == nil {
		return ""
	}
	host := u.Hostname()
	if host == "" {
		return ""
	}
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = "443"
		case "socks5", "socks5h":
			port = "1080"
		default:
			port = "80"
		}
	}
	return net.JoinHostPort(host, port)
}
