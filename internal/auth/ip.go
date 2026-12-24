package auth

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"antigravity-mobile/internal/e2ee"
)

var (
	trustedProxyMu    sync.RWMutex
	trustedProxyCIDRs []*net.IPNet
)

// ParseTrustedProxyCIDRs parses a comma- or whitespace-separated list of IP addresses
// and CIDR ranges (e.g. "192.168.50.10, 10.0.0.0/24, fd00::1"). Bare IPv4/IPv6 addresses
// are normalized to /32 and /128 masks respectively.
func ParseTrustedProxyCIDRs(raw string) ([]*net.IPNet, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	cidrs := make([]*net.IPNet, 0, len(tokens))
	for _, tok := range tokens {
		entry := strings.Trim(strings.TrimSpace(tok), "[]")
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			_, network, err := net.ParseCIDR(entry)
			if err != nil {
				return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", tok, err)
			}
			cidrs = append(cidrs, network)
			continue
		}
		ip := net.ParseIP(entry)
		if ip == nil {
			return nil, fmt.Errorf("invalid trusted proxy IP %q", tok)
		}
		if ip4 := ip.To4(); ip4 != nil {
			cidrs = append(cidrs, &net.IPNet{IP: ip4, Mask: net.CIDRMask(32, 32)})
		} else {
			cidrs = append(cidrs, &net.IPNet{IP: ip.To16(), Mask: net.CIDRMask(128, 128)})
		}
	}
	return cidrs, nil
}

// SetTrustedProxyCIDRs installs the list of proxy/connector CIDRs trusted to supply
// forwarded client IP headers (CF-Connecting-IP/CF-Ray, X-Forwarded-For, X-Real-IP).
func SetTrustedProxyCIDRs(cidrs []*net.IPNet) {
	cp := make([]*net.IPNet, 0, len(cidrs))
	for _, c := range cidrs {
		if c != nil {
			cp = append(cp, c)
		}
	}
	trustedProxyMu.Lock()
	trustedProxyCIDRs = cp
	trustedProxyMu.Unlock()
}

// IsTrustedProxyAddr reports whether remoteAddr (host:port or bare IP) matches any
// configured MGY_TRUSTED_PROXY_CIDRS entry.
func IsTrustedProxyAddr(remoteAddr string) bool {
	ip := net.ParseIP(CleanIP(remoteAddr))
	if ip == nil {
		return false
	}
	trustedProxyMu.RLock()
	cidrs := trustedProxyCIDRs
	trustedProxyMu.RUnlock()
	for _, cidr := range cidrs {
		if cidr != nil && cidr.Contains(ip) {
			return true
		}
	}
	return false
}

// NetworkAddresses holds detected network IPs suitable for pairing.
type NetworkAddresses struct {
	LANIPv4 string
}

type lanInterfaceCandidate struct {
	name  string
	flags net.Flags
	ips   []net.IP
}

// isVirtualNetworkInterface checks whether an interface is a virtual adapter
// (e.g. TUN/TAP, Clash, FlClash, sing-box, Tailscale, ZeroTier, VM, Docker/container bridges, etc.).
func isVirtualNetworkInterface(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	prefixes := []string{
		"br-", "veth", "virbr", "lxcbr", "incusbr", "cni", "flannel", "cali", "calico", "cilium", "podman",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	keywords := []string{
		"utun", "tun", "tap", "wintun", "bridge", "vmenet", "anpi", "awdl", "llw",
		"clash", "sing-box", "singbox", "tailscale", "zerotier", "vmware",
		"virtual", "vbox", "vethernet", "hyper-v", "bluetooth", "蓝牙", "藍牙",
		"docker", "wg", "wireguard", "npcap", "teredo",
	}
	for _, kw := range keywords {
		if strings.Contains(n, kw) {
			return true
		}
	}
	return false
}

// isWindowsICSOrDirectAdapter reports whether an interface name looks like a Windows
// Mobile Hotspot / Internet Connection Sharing (ICS) / Wi-Fi Direct virtual adapter.
// These adapters typically carry 192.168.137.1, which is unreachable from the main LAN
// router and should only be used as a last-resort fallback when no real LAN NIC exists.
func isWindowsICSOrDirectAdapter(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, kw := range []string{
		"local area connection*",
		"本地连接*",
		"区域连接*",
		"區域連線*",
		"ローカル エリア接続*",
		"wi-fi direct",
		"wifi direct",
	} {
		if strings.Contains(n, kw) {
			return true
		}
	}
	return false
}

// isWindowsICSDefaultIP reports whether ip4 is Windows' hardcoded ICS / Mobile Hotspot
// host gateway address (192.168.137.1).
func isWindowsICSDefaultIP(ip4 net.IP) bool {
	ip4 = ip4.To4()
	return ip4 != nil && ip4[0] == 192 && ip4[1] == 168 && ip4[2] == 137 && ip4[3] == 1
}

// isPhysicalNICName checks whether an interface looks like a primary physical network card.
func isPhysicalNICName(name string) bool {
	n := strings.ToLower(name)
	for _, kw := range []string{"wlan", "wi-fi", "wifi", "以太网", "乙太網路", "イーサネット", "ethernet", "en0", "en1", "eth0", "eth1"} {
		if strings.Contains(n, kw) {
			return true
		}
	}
	return false
}

// isPrivateOrLANIPv4 verifies that an IPv4 is a valid RFC 1918 private address:
// - 10.0.0.0/8
// - 172.16.0.0/12
// - 192.168.0.0/16
// Explicitly rejects APIPA (169.254.x.x) and Fake-IP / Benchmark (198.18.0.0/15).
func isPrivateOrLANIPv4(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	// Reject Loopback (127.0.0.0/8)
	if ip4[0] == 127 {
		return false
	}
	// Reject APIPA link-local (169.254.0.0/16)
	if ip4[0] == 169 && ip4[1] == 254 {
		return false
	}
	// Reject Benchmark / Proxy Fake-IP (198.18.0.0/15)
	if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
		return false
	}
	// 10.0.0.0/8
	if ip4[0] == 10 {
		return true
	}
	// 172.16.0.0/12
	if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
		return true
	}
	// 192.168.0.0/16
	if ip4[0] == 192 && ip4[1] == 168 {
		return true
	}
	return false
}

func selectLANIPv4(candidates []lanInterfaceCandidate) string {
	var physicalNICs []lanInterfaceCandidate
	var otherNICs []lanInterfaceCandidate
	var icsFallbackIP string

	for _, c := range candidates {
		if c.flags&net.FlagUp == 0 || c.flags&net.FlagRunning == 0 || c.flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualNetworkInterface(c.name) || len(c.ips) == 0 {
			continue
		}
		if isWindowsICSOrDirectAdapter(c.name) {
			if icsFallbackIP == "" {
				for _, ip := range c.ips {
					if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
						continue
					}
					if ip4 := ip.To4(); ip4 != nil && isPrivateOrLANIPv4(ip4) {
						icsFallbackIP = ip4.String()
						break
					}
				}
			}
			continue
		}
		if isPhysicalNICName(c.name) {
			physicalNICs = append(physicalNICs, c)
		} else {
			otherNICs = append(otherNICs, c)
		}
	}

	// Priority 1: Scan physical NICs (Wi-Fi, Ethernet, en0, eth0), deprioritizing Windows ICS 192.168.137.1
	// Priority 2: Scan other non-virtual running NICs, deprioritizing Windows ICS 192.168.137.1
	// Priority 3: Fall back to Windows ICS / Mobile Hotspot IP only if no regular LAN IPv4 exists
	for _, group := range [][]lanInterfaceCandidate{physicalNICs, otherNICs} {
		for _, item := range group {
			for _, ip := range item.ips {
				if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
					continue
				}
				if ip4 := ip.To4(); ip4 != nil && isPrivateOrLANIPv4(ip4) {
					if isWindowsICSDefaultIP(ip4) {
						if icsFallbackIP == "" {
							icsFallbackIP = ip4.String()
						}
						continue
					}
					return ip4.String()
				}
			}
		}
	}

	return icsFallbackIP
}

// DetectNetworkAddresses discovers local network IPv4 address.
func DetectNetworkAddresses() NetworkAddresses {
	var result NetworkAddresses

	if v := strings.TrimSpace(os.Getenv("MULTIGRAVITY_LAN_IPV4")); v != "" {
		result.LANIPv4 = v
	} else if v := strings.TrimSpace(os.Getenv("LAN_IPV4")); v != "" {
		result.LANIPv4 = v
	}

	if result.LANIPv4 != "" {
		return result
	}

	interfaces, err := net.Interfaces()
	if err != nil {
		return result
	}

	candidates := make([]lanInterfaceCandidate, 0, len(interfaces))
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagRunning == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualNetworkInterface(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		ips := make([]net.IP, 0, len(addrs))
		for _, addr := range addrs {
			switch v := addr.(type) {
			case *net.IPNet:
				ips = append(ips, v.IP)
			case *net.IPAddr:
				ips = append(ips, v.IP)
			}
		}
		candidates = append(candidates, lanInterfaceCandidate{
			name:  iface.Name,
			flags: iface.Flags,
			ips:   ips,
		})
	}

	result.LANIPv4 = selectLANIPv4(candidates)
	return result
}

// IsLoopbackAddr checks whether a remote address (host:port or bare IP) is from localhost.
func IsLoopbackAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// IsPrivateLANAddr checks whether a remote address belongs to an RFC 1918 private IPv4 or private IPv6 subnet.
func IsPrivateLANAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	// IPv4 RFC 1918
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 10 {
			return true
		}
		if ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31 {
			return true
		}
		if ip4[0] == 192 && ip4[1] == 168 {
			return true
		}
		return false
	}
	// IPv6 Private (ULA or link-local)
	return ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func hasNonEmptyHeaderValue(r *http.Request, name string) bool {
	if r == nil {
		return false
	}
	for _, v := range r.Header.Values(name) {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// singleNonEmptyHeaderValue returns the sole non-empty value for header name.
// If more than one non-empty value is present, multiple is true and val is "" (fail-closed).
func singleNonEmptyHeaderValue(r *http.Request, name string) (val string, multiple bool) {
	if r == nil {
		return "", false
	}
	for _, raw := range r.Header.Values(name) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if val != "" {
			return "", true
		}
		val = trimmed
	}
	return val, false
}

func joinedHeaderValues(r *http.Request, name string) string {
	if r == nil {
		return ""
	}
	vals := r.Header.Values(name)
	if len(vals) == 0 {
		return ""
	}
	if len(vals) == 1 {
		return strings.TrimSpace(vals[0])
	}
	var b strings.Builder
	for _, raw := range vals {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(trimmed)
	}
	return b.String()
}

// IsCloudflareRequest reports whether the request originated through a Cloudflare Tunnel.
func IsCloudflareRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	return hasNonEmptyHeaderValue(r, "CF-Connecting-IP") ||
		hasNonEmptyHeaderValue(r, "CF-Ray")
}

// IsProxiedRequest reports whether the request carries any reverse-proxy or tunnel forwarding header.
// Address-based implicit trust (loopback / TrustLAN) must always reject proxied requests so local
// reverse proxies (Nginx, Caddy, Traefik, FRP, NAS reverse proxy, Tailscale Serve) cannot grant
// unauthenticated access to external callers (CRIT-01).
func IsProxiedRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if IsCloudflareRequest(r) {
		return true
	}
	for _, hdr := range []string{
		"X-Forwarded-For",
		"X-Real-IP",
		"Forwarded",
		"X-Forwarded-Proto",
		"X-Forwarded-Host",
	} {
		if hasNonEmptyHeaderValue(r, hdr) {
			return true
		}
	}
	return false
}

// IsListenAddrLoopback reports whether the gateway listen host is loopback-only.
// Empty host, 0.0.0.0, :: and [::] bind all interfaces and are not loopback.
func IsListenAddrLoopback(host string) bool {
	h := strings.TrimSpace(host)
	h = strings.Trim(h, "[]")
	if h == "" || h == "0.0.0.0" || h == "::" {
		return false
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// ExtractClientIP resolves the real client IP address from an incoming HTTP request.
// It prioritizes CleanIP(r.RemoteAddr) (which carries the true client IP
// when using AdaptiveListener with PROXY protocol or direct socket connections).
// If r.RemoteAddr is a loopback address, matches MGY_TRUSTED_PROXY_CIDRS, or the request arrived
// over an authenticated in-process relay_v1 transport, it honors trusted proxy headers
// (CF-Connecting-IP with CF-Ray, rightmost untrusted X-Forwarded-For, and X-Real-IP).
func ExtractClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	ip := CleanIP(r.RemoteAddr)
	isGenuineRelay := e2ee.IsRelayTransport(r.Context()) && !e2ee.IsForcedE2EEExternalTransport(r.Context())
	isTrustedProxy := IsTrustedProxyAddr(ip)

	// Forwarded-for headers are client-controlled unless a trusted hop wrote them, so they are only
	// honoured when the socket peer is loopback, an explicitly configured trusted proxy/connector
	// CIDR (MGY_TRUSTED_PROXY_CIDRS), or arrived over an authenticated in-process relay_v1 stream.
	isTrustedHop := IsLoopbackAddr(ip) || ip == "localhost" || ip == "" || isGenuineRelay || isTrustedProxy
	if isTrustedHop {
		rawCF, multiCF := singleNonEmptyHeaderValue(r, "CF-Connecting-IP")
		cfIP := CleanIP(rawCF)
		hasCFRay := hasNonEmptyHeaderValue(r, "CF-Ray")
		fwd := joinedHeaderValues(r, "X-Forwarded-For")
		realIP, multiRealIP := singleNonEmptyHeaderValue(r, "X-Real-IP")

		// Authoritative Cloudflare Tunnel / CF-fronted relay requests carry CF-Ray (or on loopback/trusted proxy have no competing XFF/X-Real-IP).
		// Behind a non-CF local reverse proxy or direct VPS relay (which appends X-Forwarded-For without CF-Ray), ignore client-forged CF-Connecting-IP.
		// Duplicate conflicting CF-Connecting-IP headers fail closed instead of trusting the attacker-controlled first header.
		if hasCFRay {
			if !multiCF && cfIP != "" && net.ParseIP(cfIP) != nil {
				return cfIP
			}
			if !isGenuineRelay {
				return ip
			}
		}
		if !isGenuineRelay && !multiCF && cfIP != "" && net.ParseIP(cfIP) != nil && fwd == "" && realIP == "" && !multiRealIP {
			return cfIP
		}

		// Walk X-Forwarded-For right-to-left across all combined header values: skip intermediate hops
		// that are themselves trusted proxies/loopback (chained reverse proxies), returning the first
		// untrusted client IP. Fall back to the rightmost valid IP if all entries are trusted hops.
		if fwd != "" {
			parts := strings.Split(fwd, ",")
			rightmostValid := ""
			for i := len(parts) - 1; i >= 0; i-- {
				candidate := CleanIP(strings.TrimSpace(parts[i]))
				if candidate == "" || net.ParseIP(candidate) == nil {
					continue
				}
				if rightmostValid == "" {
					rightmostValid = candidate
				}
				if !IsLoopbackAddr(candidate) && !IsTrustedProxyAddr(candidate) {
					return candidate
				}
			}
			if rightmostValid != "" {
				return rightmostValid
			}
		}
		if !isGenuineRelay && !multiRealIP && realIP != "" {
			c := CleanIP(realIP)
			if net.ParseIP(c) != nil {
				return c
			}
		}
	}

	return ip
}

// RateLimitKeyIP normalizes an IP for rate-limiting.
// For IPv6 addresses, it aggregates by the /64 subnet (standard ISP subscriber allocation)
// to prevent rate-limit evasion via SLAAC/privacy address rotation (M-4).
// Loopback and IPv4 addresses are returned as single IPs.
func RateLimitKeyIP(addr string) string {
	ipStr := CleanIP(addr)
	parsed := net.ParseIP(ipStr)
	if parsed == nil {
		return ipStr
	}
	if parsed.IsLoopback() {
		return "loopback"
	}
	if ip4 := parsed.To4(); ip4 != nil {
		return ip4.String()
	}
	// IPv6: aggregate by /64 prefix
	mask64 := net.CIDRMask(64, 128)
	masked := parsed.Mask(mask64)
	return masked.String() + "/64"
}



