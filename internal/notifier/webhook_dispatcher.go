package notifier

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
)

var errorURLTokenRE = regexp.MustCompile(`https?://[^\s"'<>]+`)

const (
	webhookHTTPTimeout     = 10 * time.Second
	webhookMaxConcurrency  = 8
	webhookRetryBackoff    = 350 * time.Millisecond
	webhookMaxRespBodySize = 64 * 1024
	maxWebhookCandidateIPs = 6
)

// WebhookDispatcherOptions configures port guards and optional test hooks for WebhookDispatcher.
type WebhookDispatcherOptions struct {
	GatewayPort         func() int
	UpstreamLSPort      func() int
	ForbiddenLocalPorts func() []int
	NowFunc             func() time.Time
}

// WebhookDispatcher dispatches notifications across configured external push channels
// (Bark, Feishu, DingTalk, Telegram, Discord, Slack, Generic JSON Webhook) with SSRF protection,
// per-channel localization, event filtering, redaction, and bounded parallel fan-out.
type WebhookDispatcher struct {
	store           *WebhookChannelStore
	opts            WebhookDispatcherOptions
	client          *http.Client
	dialer          *net.Dialer
	directTransport *http.Transport
	sem             chan struct{}

	mu          sync.RWMutex
	redact      bool
	gatewayID   string
	gatewayName string
}

// NewWebhookDispatcher initializes a WebhookDispatcher backed by store with SSRF-guarded HTTP transport.
func NewWebhookDispatcher(store *WebhookChannelStore, opts WebhookDispatcherOptions) *WebhookDispatcher {
	if opts.NowFunc == nil {
		opts.NowFunc = time.Now
	}
	d := &WebhookDispatcher{
		store: store,
		opts:  opts,
		sem:   make(chan struct{}, webhookMaxConcurrency),
	}
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	baseTransport := &http.Transport{
		Proxy:               d.safeProxyFunc(),
		DialContext:         d.safeDialContext(dialer),
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
	}
	directTransport := &http.Transport{
		Proxy:               nil,
		DialContext:         d.safeDialContext(dialer),
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 5 * time.Second,
	}
	d.dialer = dialer
	d.directTransport = directTransport
	d.client = &http.Client{
		Timeout:   webhookHTTPTimeout,
		Transport: baseTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			// Match APNs/FCM redirect policy: never follow HTTP redirects on external push POSTs
			// so payloads, signing headers, and webhook tokens cannot be bounced cross-origin.
			return fmt.Errorf("blocked redirect: external push endpoints must not redirect")
		},
	}
	if store != nil {
		store.SetURLValidator(d.ValidateURL)
	}
	return d
}

// Store returns the underlying WebhookChannelStore.
func (d *WebhookDispatcher) Store() *WebhookChannelStore {
	if d == nil {
		return nil
	}
	return d.store
}

// SetRedact toggles strict push redaction on outgoing external push payloads.
func (d *WebhookDispatcher) SetRedact(enabled bool) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.redact = enabled
	d.mu.Unlock()
}

// Redact reports whether strict push redaction is enabled.
func (d *WebhookDispatcher) Redact() bool {
	if d == nil {
		return false
	}
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.redact
}

// SetGatewayIdentity configures the gateway ID and display name used in test notifications.
func (d *WebhookDispatcher) SetGatewayIdentity(gatewayID, gatewayName string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.gatewayID = strings.TrimSpace(gatewayID)
	d.gatewayName = strings.TrimSpace(gatewayName)
	d.mu.Unlock()
}

// HasEnabledChannels reports whether at least one external push channel is enabled.
func (d *WebhookDispatcher) HasEnabledChannels() bool {
	return d != nil && d.store != nil && d.store.HasEnabledChannels()
}

// HasEnabledChannelForPayload reports whether at least one enabled external push channel
// (store or env) matches payload under the exact same event-category filtering rules used
// during webhook dispatch (including MGY_PUSH_REDACT=1 proceed-category compatibility).
func (d *WebhookDispatcher) HasEnabledChannelForPayload(payload PushPayload) bool {
	if d == nil || d.store == nil {
		return false
	}
	return d.store.HasEnabledChannelMatching(func(ch PushChannel) bool {
		return matchesChannelEvents(ch, payload)
	})
}

// EnabledChannelCount returns the count of enabled external push channels (env + store).
func (d *WebhookDispatcher) EnabledChannelCount() int {
	if d == nil || d.store == nil {
		return 0
	}
	return len(d.store.ListEnabled())
}

// ValidateURL validates an external webhook URL against SSRF, metadata, scheme, and port rules.
func (d *WebhookDispatcher) ValidateURL(rawURL string) error {
	if d == nil {
		return ValidateWebhookURL(rawURL, nil)
	}
	return ValidateWebhookURL(rawURL, &d.opts)
}

func (d *WebhookDispatcher) now() time.Time {
	if d != nil && d.opts.NowFunc != nil {
		return d.opts.NowFunc()
	}
	return time.Now()
}

// ValidateWebhookURL enforces SSRF boundaries for external push endpoints:
//   - Only http:// and https:// schemes are permitted; URL userinfo is forbidden.
//   - Public hosts MUST use https://; loopback, RFC1918 private, and Tailscale (100.64.0.0/10, fd7a:115c:a1e0::/48) may use http://.
//   - Cloud metadata hostnames (metadata.google.internal, metadata.goog, metadata, instance-data) and
//     reserved/link-local/multicast/unspecified/169.254.0.0/16 IPs are ALWAYS blocked.
//   - Loopback targets pointing at the gateway's own listening port or Antigravity language_server port are ALWAYS blocked.
func ValidateWebhookURL(rawURL string, opts *WebhookDispatcherOptions) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return fmt.Errorf("webhook URL is required")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid webhook URL format")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("webhook URL scheme %q is not supported (only http/https)", u.Scheme)
	}
	if u.User != nil {
		return fmt.Errorf("credentials must not be embedded in webhook URL")
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return fmt.Errorf("webhook URL is missing a host")
	}

	portNum := 80
	if scheme == "https" {
		portNum = 443
	}
	if portStr := u.Port(); portStr != "" {
		pn, perr := strconv.Atoi(portStr)
		if perr != nil || pn <= 0 || pn > 65535 {
			return fmt.Errorf("invalid port %q in webhook URL", portStr)
		}
		portNum = pn
	}

	if isBlockedMetadataHost(host) {
		return fmt.Errorf("access to cloud metadata host %q is forbidden", host)
	}

	if ip, ok := parseWebhookIP(host); ok {
		if isBlockedSSRFIP(ip) {
			return fmt.Errorf("access to link-local, metadata, or reserved IP %q is forbidden", host)
		}
		if scheme == "http" && !isPrivateOrTailscaleIP(ip) {
			return fmt.Errorf("public host %q must use https://", host)
		}
		if isSelfHostIP(ip) {
			if err := checkForbiddenLocalPort(portNum, opts); err != nil {
				return err
			}
		}
		return nil
	}

	isLocalHost := host == "localhost" || strings.HasSuffix(host, ".localhost")
	if scheme == "http" && !isLocalHost {
		return fmt.Errorf("public host %q must use https://", host)
	}
	if isLocalHost {
		if err := checkForbiddenLocalPort(portNum, opts); err != nil {
			return err
		}
	}
	return nil
}

func isBlockedMetadataHost(host string) bool {
	switch host {
	case "metadata.google.internal", "metadata.goog", "metadata", "instance-data", "metadata.aws.internal", "metadata.azure.internal":
		return true
	}
	return strings.HasSuffix(host, ".metadata.google.internal")
}

// parseWebhookIP parses IPv4, IPv6, IPv4-mapped IPv6, and IPv6 literals with
// RFC 6874 zone identifiers (e.g. "fe80::1%en0", "::1%lo0", "fd00:ec2::254%eth0"),
// which net.ParseIP rejects with nil.
func parseWebhookIP(host string) (net.IP, bool) {
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return nil, false
	}
	return net.IP(addr.Unmap().AsSlice()), true
}

func normalizeIP(ip net.IP) net.IP {
	if ip == nil {
		return nil
	}
	if ip4 := ip.To4(); ip4 != nil {
		return ip4
	}
	return ip
}

func isLoopbackIP(ip net.IP) bool {
	ip = normalizeIP(ip)
	return ip != nil && ip.IsLoopback()
}

var (
	awsIMDSv2IPv6  = net.ParseIP("fd00:ec2::254")
	proxyFromEnvFn = http.ProxyFromEnvironment
	lookupIPAddrFn = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return net.DefaultResolver.LookupIPAddr(ctx, host)
	}
)

// extractEmbeddedIPv4 extracts the embedded IPv4 address from NAT64 (RFC 6052 64:ff9b::/96,
// RFC 8215 64:ff9b:1::/48), SIIT (RFC 2765 ::ffff:0:0/96), or deprecated IPv4-compatible (::/96)
// IPv6 representations so SSRF/local-host policies cannot be bypassed via IPv6 translation prefixes.
func extractEmbeddedIPv4(ip net.IP) net.IP {
	if ip == nil || ip.To4() != nil || len(ip) != net.IPv6len {
		return nil
	}
	// RFC 6052 well-known NAT64 prefix 64:ff9b::/96
	if ip[0] == 0x00 && ip[1] == 0x64 && ip[2] == 0xff && ip[3] == 0x9b &&
		ip[4] == 0 && ip[5] == 0 && ip[6] == 0 && ip[7] == 0 &&
		ip[8] == 0 && ip[9] == 0 && ip[10] == 0 && ip[11] == 0 {
		return net.IPv4(ip[12], ip[13], ip[14], ip[15])
	}
	// RFC 8215 local-use NAT64 prefix 64:ff9b:1::/48 (RFC 6052 /96 suffix carries IPv4 in bytes 12..15)
	if ip[0] == 0x00 && ip[1] == 0x64 && ip[2] == 0xff && ip[3] == 0x9b &&
		ip[4] == 0x00 && ip[5] == 0x01 {
		return net.IPv4(ip[12], ip[13], ip[14], ip[15])
	}
	// RFC 2765 SIIT IPv4-translated prefix ::ffff:0:0/96
	if ip[0] == 0 && ip[1] == 0 && ip[2] == 0 && ip[3] == 0 &&
		ip[4] == 0 && ip[5] == 0 && ip[6] == 0 && ip[7] == 0 &&
		ip[8] == 0xff && ip[9] == 0xff && ip[10] == 0x00 && ip[11] == 0x00 {
		return net.IPv4(ip[12], ip[13], ip[14], ip[15])
	}
	// Deprecated IPv4-compatible ::/96 (excluding :: and ::1)
	if ip[0] == 0 && ip[1] == 0 && ip[2] == 0 && ip[3] == 0 &&
		ip[4] == 0 && ip[5] == 0 && ip[6] == 0 && ip[7] == 0 &&
		ip[8] == 0 && ip[9] == 0 && ip[10] == 0 && ip[11] == 0 &&
		(ip[12] != 0 || ip[13] != 0 || ip[14] != 0 || ip[15] > 1) {
		return net.IPv4(ip[12], ip[13], ip[14], ip[15])
	}
	return nil
}

func isLocalUseNAT64IP(ip net.IP) bool {
	return ip != nil && ip.To4() == nil && len(ip) == net.IPv6len &&
		ip[0] == 0x00 && ip[1] == 0x64 && ip[2] == 0xff && ip[3] == 0x9b &&
		ip[4] == 0x00 && ip[5] == 0x01
}

func isBlockedSSRFIP(ip net.IP) bool {
	ip = normalizeIP(ip)
	if ip == nil {
		return true
	}
	if ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 169.254.0.0/16 cloud metadata / APIPA link-local
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		// 100.100.100.200 Alibaba Cloud metadata endpoint
		if ip4[0] == 100 && ip4[1] == 100 && ip4[2] == 100 && ip4[3] == 200 {
			return true
		}
		// 0.0.0.0/8 "this network"
		if ip4[0] == 0 {
			return true
		}
		return false
	}
	// fd00:ec2::254 AWS EC2 IMDSv2 IPv6 endpoint
	if awsIMDSv2IPv6 != nil && ip.Equal(awsIMDSv2IPv6) {
		return true
	}
	if embedded := extractEmbeddedIPv4(ip); embedded != nil {
		return isBlockedSSRFIP(embedded)
	}
	return false
}

func isPrivateOrTailscaleIP(ip net.IP) bool {
	ip = normalizeIP(ip)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// RFC 6598 CGNAT 100.64.0.0/10 (Tailscale IPv4)
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		return false
	}
	if isLocalUseNAT64IP(ip) {
		return true
	}
	if embedded := extractEmbeddedIPv4(ip); embedded != nil && isPrivateOrTailscaleIP(embedded) {
		return true
	}
	// Tailscale IPv6 ULA fd7a:115c:a1e0::/48
	if len(ip) == net.IPv6len &&
		ip[0] == 0xfd && ip[1] == 0x7a &&
		ip[2] == 0x11 && ip[3] == 0x5c &&
		ip[4] == 0xa1 && ip[5] == 0xe0 {
		return true
	}
	return false
}

const selfHostIPCacheTTL = 30 * time.Second

var (
	interfaceAddrsFn = net.InterfaceAddrs

	selfHostIPCacheMu sync.RWMutex
	selfHostIPsCached []net.IP
	selfHostIPsExpiry time.Time
)

func invalidateSelfHostIPCache() {
	selfHostIPCacheMu.Lock()
	selfHostIPsCached = nil
	selfHostIPsExpiry = time.Time{}
	selfHostIPCacheMu.Unlock()
}

func cachedSelfHostIPs(now time.Time) []net.IP {
	selfHostIPCacheMu.RLock()
	if !selfHostIPsExpiry.IsZero() && now.Before(selfHostIPsExpiry) {
		ips := selfHostIPsCached
		selfHostIPCacheMu.RUnlock()
		return ips
	}
	selfHostIPCacheMu.RUnlock()

	addrs, err := interfaceAddrsFn()
	if err != nil {
		return nil
	}
	parsed := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		var ifaceIP net.IP
		switch v := a.(type) {
		case *net.IPNet:
			ifaceIP = v.IP
		case *net.IPAddr:
			ifaceIP = v.IP
		}
		if ifaceIP = normalizeIP(ifaceIP); ifaceIP != nil {
			parsed = append(parsed, ifaceIP)
		}
	}

	selfHostIPCacheMu.Lock()
	selfHostIPsCached = parsed
	selfHostIPsExpiry = now.Add(selfHostIPCacheTTL)
	selfHostIPCacheMu.Unlock()
	return parsed
}

func isSelfHostIP(ip net.IP) bool {
	ip = normalizeIP(ip)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	if embedded := extractEmbeddedIPv4(ip); embedded != nil && isSelfHostIP(embedded) {
		return true
	}
	for _, ifaceIP := range cachedSelfHostIPs(time.Now()) {
		if ifaceIP.Equal(ip) {
			return true
		}
	}
	return false
}

func checkForbiddenLocalPort(portNum int, opts *WebhookDispatcherOptions) error {
	if opts == nil || portNum <= 0 {
		return nil
	}
	if opts.GatewayPort != nil {
		if gwPort := opts.GatewayPort(); gwPort > 0 && portNum == gwPort {
			return fmt.Errorf("pointing webhook URL to gateway's own port (%d) is forbidden", gwPort)
		}
	}
	if opts.UpstreamLSPort != nil {
		if lsPort := opts.UpstreamLSPort(); lsPort > 0 && portNum == lsPort {
			return fmt.Errorf("pointing webhook URL to protected language_server port (%d) is forbidden", lsPort)
		}
	}
	if opts.ForbiddenLocalPorts != nil {
		for _, fp := range opts.ForbiddenLocalPorts() {
			if fp > 0 && portNum == fp {
				return fmt.Errorf("pointing webhook URL to protected local service port (%d) is forbidden", fp)
			}
		}
	}
	return nil
}

// safeProxyFunc ensures loopback, private/Tailscale, and self-host targets ALWAYS bypass
// HTTP_PROXY/HTTPS_PROXY so safeDialContext enforces local SSRF/port guards directly,
// while still allowing configured proxies for validated public HTTPS destinations.
func (d *WebhookDispatcher) safeProxyFunc() func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		if req == nil || req.URL == nil {
			return nil, nil
		}
		host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(req.URL.Hostname()), "."))
		if host == "" {
			return nil, nil
		}
		if isBlockedMetadataHost(host) {
			return nil, fmt.Errorf("blocked dial to cloud metadata host %q", host)
		}
		if host == "localhost" || strings.HasSuffix(host, ".localhost") {
			return nil, nil
		}
		if ip, ok := parseWebhookIP(host); ok {
			if isBlockedSSRFIP(ip) {
				return nil, fmt.Errorf("blocked dial to forbidden IP %q", ip.String())
			}
			if isPrivateOrTailscaleIP(ip) || isSelfHostIP(ip) {
				return nil, nil
			}
			return proxyFromEnvFn(req)
		}
		proxyURL, proxyErr := proxyFromEnvFn(req)
		if proxyErr != nil || proxyURL == nil {
			return proxyURL, proxyErr
		}
		// Before forwarding a hostname through HTTP_PROXY/HTTPS_PROXY, resolve it locally so
		// DNS names pointing at cloud metadata or loopback/private/self-host IPs cannot bypass
		// safeDialContext via an upstream proxy.
		lookupCtx := req.Context()
		if lookupCtx == nil {
			lookupCtx = context.Background()
		}
		if _, hasDeadline := lookupCtx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			lookupCtx, cancel = context.WithTimeout(lookupCtx, 5*time.Second)
			defer cancel()
		}
		ips, err := lookupIPAddrFn(lookupCtx, host)
		if err != nil {
			return nil, fmt.Errorf("blocked proxied webhook to unresolvable host %q: %w", host, err)
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %q", host)
		}
		for _, ipAddr := range ips {
			if isBlockedSSRFIP(ipAddr.IP) {
				return nil, fmt.Errorf("resolved host %q to forbidden IP %s", host, ipAddr.IP.String())
			}
		}
		for _, ipAddr := range ips {
			if isPrivateOrTailscaleIP(ipAddr.IP) || isSelfHostIP(ipAddr.IP) {
				// Bypass proxy so safeDialContext enforces local port & SSRF protections directly.
				return nil, nil
			}
		}
		return proxyURL, nil
	}
}

// doWebhookHTTP executes req while preventing DNS-rebinding TOCTOU when HTTP_PROXY/HTTPS_PROXY
// is configured: for proxied hostname targets, it resolves DNS once, validates every returned IP,
// bypasses the proxy for private/Tailscale/self-host destinations, and pins a validated public IP
// on the proxied hop while preserving the original HTTP Host header and TLS SNI ServerName.
func (d *WebhookDispatcher) doWebhookHTTP(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return d.client.Do(req)
	}
	origHost := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(req.URL.Hostname()), "."))
	if origHost == "" || origHost == "localhost" || strings.HasSuffix(origHost, ".localhost") {
		return d.client.Do(req)
	}
	if isBlockedMetadataHost(origHost) {
		return nil, fmt.Errorf("blocked dial to cloud metadata host %q", origHost)
	}
	// Literal IP destinations cannot DNS-rebind; delegate to d.client (safeProxyFunc + safeDialContext).
	if _, isIP := parseWebhookIP(origHost); isIP {
		return d.client.Do(req)
	}

	proxyURL, proxyErr := proxyFromEnvFn(req)
	if proxyErr != nil {
		return nil, proxyErr
	}
	if proxyURL == nil {
		return d.client.Do(req)
	}

	lookupCtx := req.Context()
	if lookupCtx == nil {
		lookupCtx = context.Background()
	}
	if _, hasDeadline := lookupCtx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		lookupCtx, cancel = context.WithTimeout(lookupCtx, 5*time.Second)
		defer cancel()
	}
	ips, err := lookupIPAddrFn(lookupCtx, origHost)
	if err != nil {
		return nil, fmt.Errorf("blocked proxied webhook to unresolvable host %q: %w", origHost, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no IP addresses resolved for %q", origHost)
	}
	for _, ipAddr := range ips {
		if isBlockedSSRFIP(ipAddr.IP) {
			return nil, fmt.Errorf("resolved host %q to forbidden IP %s", origHost, ipAddr.IP.String())
		}
	}
	for _, ipAddr := range ips {
		if isPrivateOrTailscaleIP(ipAddr.IP) || isSelfHostIP(ipAddr.IP) {
			// Bypass proxy so safeDialContext enforces local port & SSRF protections directly.
			directClient := &http.Client{
				Timeout:       d.client.Timeout,
				Transport:     d.directTransport,
				CheckRedirect: d.client.CheckRedirect,
			}
			return directClient.Do(req)
		}
	}

	// Collect all validated public IPs (IPv4 first, then IPv6) so dual-stack targets behind
	// IPv4-only local/corporate proxies succeed and fall back cleanly on connect errors.
	candidateIPs := orderResolvedIPsIPv4First(ips)
	if len(candidateIPs) == 0 {
		return nil, fmt.Errorf("no valid IP addresses resolved for %q", origHost)
	}
	port := req.URL.Port()
	if port == "" {
		if strings.EqualFold(req.URL.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}

	dialer := d.dialer
	if dialer == nil {
		dialer = &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	}

	var baseTLSCfg *tls.Config
	if baseTr, ok := d.client.Transport.(*http.Transport); ok && baseTr != nil && baseTr.TLSClientConfig != nil {
		baseTLSCfg = baseTr.TLSClientConfig.Clone()
	} else {
		baseTLSCfg = &tls.Config{}
	}
	if baseTLSCfg.MinVersion < tls.VersionTLS12 {
		baseTLSCfg.MinVersion = tls.VersionTLS12
	}

	targetTLSCfg := baseTLSCfg.Clone()
	if strings.EqualFold(req.URL.Scheme, "https") {
		targetTLSCfg.ServerName = origHost
	} else {
		targetTLSCfg.ServerName = ""
	}

	proxiedTransport := &http.Transport{
		Proxy:               http.ProxyURL(proxyURL),
		DialContext:         dialer.DialContext,
		DisableKeepAlives:   true,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: 5 * time.Second,
		TLSClientConfig:     targetTLSCfg,
	}
	if strings.EqualFold(proxyURL.Scheme, "https") {
		// Separate the first-hop HTTPS proxy TLS handshake (SNI/cert verified against proxyURL.Hostname())
		// from proxiedTransport.TLSClientConfig (used for the inner target TLS hop after CONNECT).
		proxyTLSCfg := baseTLSCfg.Clone()
		proxyTLSCfg.ServerName = proxyURL.Hostname()
		proxyTLSCfg.NextProtos = []string{"http/1.1"}
		proxiedTransport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			rawConn, dialErr := dialer.DialContext(ctx, network, addr)
			if dialErr != nil {
				return nil, dialErr
			}
			tlsConn := tls.Client(rawConn, proxyTLSCfg.Clone())
			if hsErr := tlsConn.HandshakeContext(ctx); hsErr != nil {
				_ = rawConn.Close()
				return nil, hsErr
			}
			return tlsConn, nil
		}
	}
	defer proxiedTransport.CloseIdleConnections()
	proxiedClient := &http.Client{
		Timeout:       d.client.Timeout,
		Transport:     proxiedTransport,
		CheckRedirect: d.client.CheckRedirect,
	}

	totalTimeout := d.client.Timeout
	if totalTimeout <= 0 {
		totalTimeout = webhookHTTPTimeout
	}
	sharedCtx, sharedCancel := context.WithTimeout(req.Context(), totalTimeout)
	transferredCancel := false
	defer func() {
		if !transferredCancel {
			sharedCancel()
		}
	}()

	if len(candidateIPs) > maxWebhookCandidateIPs {
		candidateIPs = candidateIPs[:maxWebhookCandidateIPs]
	}

	isHTTPForwardProxy := strings.EqualFold(proxyURL.Scheme, "http") || strings.EqualFold(proxyURL.Scheme, "https")
	var lastErr error
	for idx, pinnedIP := range candidateIPs {
		if sharedCtx.Err() != nil {
			if lastErr == nil {
				lastErr = sharedCtx.Err()
			}
			break
		}
		attemptCtx := sharedCtx
		var attemptCancel context.CancelFunc
		if len(candidateIPs) > 1 {
			remaining := len(candidateIPs) - idx
			if deadline, ok := sharedCtx.Deadline(); ok {
				remDur := time.Until(deadline)
				if remDur <= 0 {
					if lastErr == nil {
						lastErr = context.DeadlineExceeded
					}
					break
				}
				perAttempt := remDur
				if remaining > 1 {
					perAttempt = remDur / time.Duration(remaining)
					if perAttempt < 2*time.Second && remDur > 2*time.Second {
						perAttempt = 2 * time.Second
					}
					if perAttempt > 4*time.Second {
						perAttempt = 4 * time.Second
					}
				}
				attemptCtx, attemptCancel = context.WithTimeout(sharedCtx, perAttempt)
			}
		}
		cloned := req.Clone(attemptCtx)
		if idx > 0 {
			if req.Body != nil && req.Body != http.NoBody {
				if req.GetBody == nil {
					if attemptCancel != nil {
						attemptCancel()
					}
					break
				}
				bodyCopy, bodyErr := req.GetBody()
				if bodyErr != nil {
					if attemptCancel != nil {
						attemptCancel()
					}
					return nil, bodyErr
				}
				cloned.Body = bodyCopy
			}
		}
		if cloned.Host == "" {
			cloned.Host = req.URL.Host
		}
		pinnedHostPort := net.JoinHostPort(pinnedIP.String(), port)
		cloned.URL.Host = pinnedHostPort
		// For plain HTTP via an HTTP/HTTPS forward proxy, net/http Request.write overwrites the
		// proxy request-URI authority with req.Host unless URL.Opaque is set. Setting Opaque pins
		// the forward proxy's upstream dial target to the validated IP while preserving Host:.
		if strings.EqualFold(cloned.URL.Scheme, "http") && isHTTPForwardProxy {
			escapedPath := cloned.URL.EscapedPath()
			if escapedPath == "" {
				escapedPath = "/"
			}
			cloned.URL.Opaque = "//" + pinnedHostPort + escapedPath
		}
		resp, doErr := proxiedClient.Do(cloned)
		if doErr == nil {
			transferredCancel = true
			resp.Body = &cancelOnCloseReadCloser{
				ReadCloser: resp.Body,
				cancel: func() {
					if attemptCancel != nil {
						attemptCancel()
					}
					sharedCancel()
				},
			}
			return resp, nil
		}
		if attemptCancel != nil {
			attemptCancel()
		}
		lastErr = doErr
		if sharedCtx.Err() != nil || strings.Contains(strings.ToLower(doErr.Error()), "redirect") {
			break
		}
	}
	return nil, lastErr
}

type cancelOnCloseReadCloser struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnCloseReadCloser) Close() error {
	err := c.ReadCloser.Close()
	if c.cancel != nil {
		c.cancel()
	}
	return err
}

func (d *WebhookDispatcher) safeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid dial address %q: %w", addr, err)
		}
		portNum, perr := strconv.Atoi(portStr)
		if perr != nil || portNum <= 0 || portNum > 65535 {
			return nil, fmt.Errorf("invalid dial port %q", portStr)
		}
		cleanHost := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
		if isBlockedMetadataHost(cleanHost) {
			return nil, fmt.Errorf("blocked dial to cloud metadata host %q", cleanHost)
		}

		if ip, ok := parseWebhookIP(cleanHost); ok {
			if isBlockedSSRFIP(ip) {
				return nil, fmt.Errorf("blocked dial to forbidden IP %q", ip.String())
			}
			if isSelfHostIP(ip) {
				if err := checkForbiddenLocalPort(portNum, &d.opts); err != nil {
					return nil, err
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
		}

		ips, err := lookupIPAddrFn(ctx, cleanHost)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %q", cleanHost)
		}
		// Reject the connection if any resolved address points to a forbidden IP or protected local port.
		for _, ipAddr := range ips {
			if isBlockedSSRFIP(ipAddr.IP) {
				return nil, fmt.Errorf("resolved host %q to forbidden IP %s", cleanHost, ipAddr.IP.String())
			}
			if isSelfHostIP(ipAddr.IP) {
				if err := checkForbiddenLocalPort(portNum, &d.opts); err != nil {
					return nil, err
				}
			}
		}

		orderedIPs := orderResolvedIPsIPv4First(ips)
		if len(orderedIPs) == 0 {
			return nil, fmt.Errorf("no valid IP addresses resolved for %q", cleanHost)
		}
		var lastErr error
		for idx, candidateIP := range orderedIPs {
			attemptCtx := ctx
			var cancelAttempt context.CancelFunc
			if len(orderedIPs) > 1 && idx < len(orderedIPs)-1 {
				perAttempt := 3 * time.Second
				if dialer.Timeout > 0 && dialer.Timeout < perAttempt {
					perAttempt = dialer.Timeout
				}
				attemptCtx, cancelAttempt = context.WithTimeout(ctx, perAttempt)
			}
			conn, dialErr := dialer.DialContext(attemptCtx, network, net.JoinHostPort(candidateIP.String(), portStr))
			if cancelAttempt != nil {
				cancelAttempt()
			}
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
			if ctx.Err() != nil {
				break
			}
		}
		return nil, lastErr
	}
}

func orderResolvedIPsIPv4First(ips []net.IPAddr) []net.IP {
	var ipv4s, ipv6s []net.IP
	seen := make(map[string]struct{}, len(ips))
	for _, ipAddr := range ips {
		norm := normalizeIP(ipAddr.IP)
		if norm == nil {
			continue
		}
		key := norm.String()
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if norm.To4() != nil {
			ipv4s = append(ipv4s, norm)
		} else {
			ipv6s = append(ipv6s, norm)
		}
	}
	return append(ipv4s, ipv6s...)
}

// Send implements NotificationSender, fanning out payload to all enabled matching external push channels.
func (d *WebhookDispatcher) Send(ctx context.Context, payload PushPayload) error {
	if d == nil || d.store == nil {
		return nil
	}
	channels := d.store.ListEnabled()
	if len(channels) == 0 {
		return nil
	}

	var skipSet map[string]struct{}
	if !payload.Silent {
		skipSet = targetHashSet(payload.SkipTargetHashes)
	}
	var matched []PushChannel
	skipped := 0
	for _, ch := range channels {
		if !matchesChannelEvents(ch, payload) {
			continue
		}
		if len(skipSet) > 0 {
			if _, skip := skipSet[HashWebhookChannelTarget(ch)]; skip {
				skipped++
				continue
			}
		}
		matched = append(matched, ch)
	}
	if skipped > 0 {
		slog.Info("[WebhookPush] ⏭️ Skipped duplicate Hub webhook channels already delivered directly by node",
			"skipped", skipped, "remaining", len(matched), "cascade_id", shortID(payload.CascadeID))
	}
	if len(matched) == 0 {
		return nil
	}

	var wg sync.WaitGroup
	errCh := make(chan error, len(matched))
	for _, ch := range matched {
		wg.Add(1)
		go func(channel PushChannel) {
			defer wg.Done()
			select {
			case d.sem <- struct{}{}:
				defer func() { <-d.sem }()
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}
			if err := d.sendToChannel(ctx, channel, payload); err != nil {
				sanitized := sanitizeChannelError(err, channel)
				slog.Warn("[WebhookPush] delivery failed",
					"channel_id", channel.ID,
					"type", channel.Type,
					"name", channel.Name,
					"category", payload.Category,
					"err", sanitized,
				)
				errCh <- errors.New(sanitized)
			} else if !payload.Silent {
				recordDeliveredTarget(ctx, HashWebhookChannelTarget(channel))
			}
		}(ch)
	}
	wg.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}
	if len(errs) > 0 && len(errs) == len(matched) {
		return fmt.Errorf("all external push channels failed: %w", errs[0])
	}
	return nil
}

// SendTest dispatches a realistic rich test notification synchronously to a single channel.
func (d *WebhookDispatcher) SendTest(ctx context.Context, ch PushChannel) error {
	if d == nil {
		return fmt.Errorf("webhook dispatcher unavailable")
	}
	d.mu.RLock()
	gid := d.gatewayID
	gname := d.gatewayName
	redacted := d.redact
	d.mu.RUnlock()

	if gname == "" && !redacted {
		gname = "Multigravity"
	}
	payload := buildTestPushPayload(gid, gname, redacted)
	if err := d.sendToChannel(ctx, ch, payload); err != nil {
		if errors.Is(err, ErrChannelNotFound) || errors.Is(err, ErrInvalidChannel) || errors.Is(err, ErrReadOnlyEnvChannel) {
			return err
		}
		return errors.New(sanitizeChannelError(err, ch))
	}
	return nil
}

// SendTestByID looks up a stored or env channel by ID and dispatches a synchronous test notification.
func (d *WebhookDispatcher) SendTestByID(ctx context.Context, id string) error {
	if d == nil || d.store == nil {
		return ErrChannelNotFound
	}
	ch, ok := d.store.Get(id)
	if !ok {
		return ErrChannelNotFound
	}
	return d.SendTest(ctx, ch)
}

func (d *WebhookDispatcher) sendToChannel(ctx context.Context, ch PushChannel, payload PushPayload) error {
	localizedPayload, lang := d.prepareChannelPayload(ch, payload)
	switch ch.Type {
	case PushChannelTypeBark:
		return d.sendBark(ctx, ch, localizedPayload, lang)
	case PushChannelTypeFeishu:
		return d.sendFeishu(ctx, ch, localizedPayload, lang)
	case PushChannelTypeDingTalk:
		return d.sendDingTalk(ctx, ch, localizedPayload, lang)
	case PushChannelTypeTelegram:
		return d.sendTelegram(ctx, ch, localizedPayload, lang)
	case PushChannelTypeDiscord:
		return d.sendDiscord(ctx, ch, localizedPayload, lang)
	case PushChannelTypeSlack:
		return d.sendSlack(ctx, ch, localizedPayload, lang)
	case PushChannelTypeWebhook:
		return d.sendGenericWebhook(ctx, ch, localizedPayload, lang)
	default:
		return fmt.Errorf("unsupported push channel type %q", ch.Type)
	}
}

func (d *WebhookDispatcher) prepareChannelPayload(ch PushChannel, payload PushPayload) (PushPayload, string) {
	redacted := d.Redact()
	lang := i18n.GetLang()
	if strings.TrimSpace(ch.Lang) != "" {
		lang = i18n.ResolveLang(ch.Lang)
	}

	out := payload
	if payload.Meta != nil {
		out.Meta = sanitizePushMeta(payload.Meta, redacted)
	}
	if redacted {
		out.GatewayName = ""
		out.Subtitle = ""
	}
	if !out.Silent && out.Localize != nil && (strings.TrimSpace(ch.Lang) != "" || out.Title == "" || out.Category == "push_test") {
		lt, lb := out.Localize(lang)
		if lt != "" {
			out.Title = SanitizePushText(lt)
		}
		if lb != "" {
			out.Body = SanitizePushText(lb)
		}
	}
	if !out.Silent && !redacted && out.LocalizeSubtitle != nil && (strings.TrimSpace(ch.Lang) != "" || out.Subtitle == "") {
		if ls := strings.TrimSpace(out.LocalizeSubtitle(lang)); ls != "" {
			out.Subtitle = SanitizePushText(ls)
		}
	}
	return out, lang
}

func matchesChannelEvents(ch PushChannel, payload PushPayload) bool {
	if payload.Silent {
		if payload.Action == "dismiss_approval" {
			if ch.Type != PushChannelTypeBark || !ch.EffectiveAutoRecall() || strings.TrimSpace(payload.CascadeID) == "" {
				return false
			}
			if len(ch.Events) == 0 {
				return true
			}
			for _, ev := range ch.Events {
				if strings.EqualFold(ev, "action") ||
					strings.EqualFold(ev, "proceed") ||
					strings.EqualFold(ev, "antigravity_action") ||
					strings.EqualFold(ev, "antigravity_action_high") ||
					strings.EqualFold(ev, "antigravity_action_review") ||
					strings.EqualFold(ev, "antigravity_action_question") ||
					strings.EqualFold(ev, "antigravity_proceed") {
					return true
				}
			}
			return false
		}
		return false
	}
	if payload.Category == "push_test" {
		return true
	}
	if len(ch.Events) == 0 {
		return true
	}
	group := eventGroupForPayload(payload)
	for _, ev := range ch.Events {
		if strings.EqualFold(ev, group) || strings.EqualFold(ev, payload.Category) {
			return true
		}
	}
	return false
}

func eventGroupForPayload(payload PushPayload) string {
	// Under MGY_PUSH_REDACT=1, NotifyProceed uses category "antigravity_action_high" on mobile lock screens
	// while keeping Meta.EventType == "proceed". Preserve "proceed" filtering for external push channels.
	if payload.Meta != nil && strings.EqualFold(strings.TrimSpace(payload.Meta.EventType), "proceed") {
		return "proceed"
	}
	return eventGroupForCategory(payload.Category)
}

func eventGroupForCategory(category string) string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "antigravity_action", "antigravity_action_high", "antigravity_action_review", "antigravity_action_question":
		return "action"
	case "antigravity_proceed":
		return "proceed"
	case "antigravity_complete", "antigravity_error", "antigravity_auto_compact":
		return "complete"
	case "task_stall_alert", "antigravity_stall", "cache_miss_alert":
		return "stall"
	case "quota_alert":
		return "quota"
	case "cockpit_alert":
		return "cockpit"
	case "push_test":
		return "test"
	default:
		return strings.ToLower(strings.TrimSpace(category))
	}
}

// resolveWebURL builds an explicit Web Console link ONLY when ch.WebBaseURL is explicitly set
// and valid http(s). Never falls back to gateway tunnel URLs.
func resolveWebURL(ch PushChannel, payload PushPayload) string {
	base := strings.TrimRight(strings.TrimSpace(ch.WebBaseURL), "/")
	if base == "" {
		return ""
	}
	if err := validateDisplayHTTPURL(base, "web_base_url"); err != nil {
		return ""
	}
	cid := strings.TrimSpace(payload.CascadeID)
	if cid != "" &&
		payload.Category != "quota_alert" &&
		payload.Category != "cockpit_alert" &&
		payload.Category != "push_test" {
		return base + "/#c=" + url.PathEscape(cid)
	}
	return base
}

func resolveAppURL(payload PushPayload) string {
	raw := strings.TrimSpace(payload.URL)
	if strings.HasPrefix(strings.ToLower(raw), "antigravity://") {
		return raw
	}
	cid := strings.TrimSpace(payload.CascadeID)
	if cid != "" {
		return appendGatewayQueryParam("antigravity://cascade/"+cid, payload.GatewayID)
	}
	if payload.Category == "quota_alert" {
		return appendGatewayQueryParam("antigravity://quota", payload.GatewayID)
	}
	return ""
}

// resolveClickURL resolves the destination click URL according to provider safety rules and channel click_mode.
// Feishu, DingTalk, Telegram, Discord, and Slack strictly receive ONLY valid http(s):// Web URLs (never antigravity://).
func resolveClickURL(ch PushChannel, payload PushPayload) string {
	mode := ch.EffectiveClickMode()
	if mode == ClickModeNone {
		return ""
	}
	switch ch.Type {
	case PushChannelTypeBark:
		switch mode {
		case ClickModeWeb:
			return resolveWebURL(ch, payload)
		case ClickModeApp:
			return resolveAppURL(payload)
		default: // auto: prefer native app deep link unless no app URL is applicable
			if appURL := resolveAppURL(payload); appURL != "" {
				return appURL
			}
			return resolveWebURL(ch, payload)
		}
	case PushChannelTypeFeishu, PushChannelTypeDingTalk, PushChannelTypeTelegram, PushChannelTypeDiscord, PushChannelTypeSlack:
		// Action buttons and embed/message links in chat apps must only receive explicit http(s) Web URLs.
		return resolveWebURL(ch, payload)
	default: // generic webhook
		switch mode {
		case ClickModeWeb:
			return resolveWebURL(ch, payload)
		case ClickModeApp:
			return resolveAppURL(payload)
		default:
			if webURL := resolveWebURL(ch, payload); webURL != "" {
				return webURL
			}
			return resolveAppURL(payload)
		}
	}
}

type webhookDeliveryError struct {
	StatusCode int
	Message    string
	Retryable  bool
}

func (e *webhookDeliveryError) Error() string {
	return e.Message
}

func (d *WebhookDispatcher) doPostJSON(
	ctx context.Context,
	targetURL string,
	body []byte,
	headers map[string]string,
) (int, []byte, error) {
	if err := d.ValidateURL(targetURL); err != nil {
		return 0, nil, err
	}

	const maxAttempts = 2
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return 0, nil, ctx.Err()
			case <-time.After(webhookRetryBackoff):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("User-Agent", "Multigravity-Gateway")
		for k, v := range headers {
			req.Header.Set(k, v)
		}

		resp, err := d.doWebhookHTTP(req)
		if err != nil {
			lastErr = err
			// Never retry SSRF/redirect-blocked errors or context cancellation.
			if isNonRetryableTransportErr(ctx, err) {
				return 0, nil, err
			}
			continue
		}
		respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, webhookMaxRespBodySize))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}

		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
			lastErr = &webhookDeliveryError{
				StatusCode: resp.StatusCode,
				Message:    fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncateString(string(respBody), 180)),
				Retryable:  true,
			}
			continue
		}
		return resp.StatusCode, respBody, nil
	}
	return 0, nil, lastErr
}

func isNonRetryableTransportErr(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "forbidden") ||
		strings.Contains(msg, "blocked redirect") ||
		strings.Contains(msg, "blocked dial") ||
		strings.Contains(msg, "blocked https") ||
		strings.Contains(msg, "must use https")
}

func sanitizeChannelError(err error, ch PushChannel) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	for _, secret := range []string{ch.BotToken, ch.Secret, ch.EncryptionKey} {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "***")
		}
	}
	if rawURL := strings.TrimSpace(ch.URL); rawURL != "" {
		masked := MaskChannelURL(ch.Type, rawURL)
		if masked == "" {
			masked = "***"
		}
		s = strings.ReplaceAll(s, rawURL, masked)
		if ch.Type == PushChannelTypeBark {
			if eps, perr := parseBarkEndpoints(rawURL, ch.Secret); perr == nil {
				for _, ep := range eps {
					if ep.EndpointURL != "" {
						s = strings.ReplaceAll(s, ep.EndpointURL, MaskChannelURL(ch.Type, ep.EndpointURL))
					}
					if ep.DeviceKey != "" && len(ep.DeviceKey) >= 4 {
						s = strings.ReplaceAll(s, ep.DeviceKey, maskSecretSegment(ep.DeviceKey))
					}
				}
			}
		}
	}
	// Mask any embedded http(s) URLs in Go *url.Error strings (e.g. DingTalk ?access_token=...&sign=..., Feishu hook UUIDs).
	s = errorURLTokenRE.ReplaceAllStringFunc(s, func(raw string) string {
		trimmed := strings.TrimRight(raw, ".,;:)]}")
		suffix := raw[len(trimmed):]
		return MaskChannelURL(ch.Type, trimmed) + suffix
	})
	return SanitizePushText(s)
}

func buildTestPushPayload(gatewayID, gatewayName string, redacted bool) PushPayload {
	buildCopy := func(lang string) (string, string) {
		if redacted {
			return msgTestPushTitleFor(lang), msgTestPushRedactedBodyFor(lang)
		}
		return msgTestPushTitleFor(lang), msgTestPushBodyFor(lang)
	}
	title, body := buildCopy(i18n.GetLang())
	meta := sanitizePushMeta(&PushMeta{
		EventType:       "test",
		SessionTitle:    "Multigravity Push Diagnostics",
		ActionLabel:     "run_command",
		CommandOrTarget: "go test ./...",
		TotalSteps:      4,
	}, redacted)
	gwName := gatewayName
	if redacted {
		gwName = ""
	}
	return PushPayload{
		Title:       title,
		Body:        body,
		Group:       "Antigravity",
		Level:       "active",
		Sound:       "glass",
		Category:    "push_test",
		GatewayID:   gatewayID,
		GatewayName: gwName,
		Meta:        meta,
		Localize:    buildCopy,
	}
}
