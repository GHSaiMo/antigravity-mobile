package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

// ErrAIAssistRateLimited is returned when the gateway's sliding-window quota guard trips
// to protect user subscription/API balances against runaway request bursts.
var ErrAIAssistRateLimited = errors.New("AI Assist rate limit reached (paused briefly to protect quota)")

type aiAssistBypassRateLimitKey struct{}

func withAIAssistBypassRateLimit(ctx context.Context) context.Context {
	return context.WithValue(ctx, aiAssistBypassRateLimitKey{}, true)
}

func isAIAssistBypassRateLimit(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(aiAssistBypassRateLimitKey{}).(bool)
	return v
}

// AIAssistTokenUsage records token consumption returned by custom LLM providers.
type AIAssistTokenUsage struct {
	PromptTokens     int `json:"promptTokens,omitempty"`
	CompletionTokens int `json:"completionTokens,omitempty"`
	ReasoningTokens  int `json:"reasoningTokens,omitempty"`
	CachedTokens     int `json:"cachedTokens,omitempty"`
	TotalTokens      int `json:"totalTokens,omitempty"`
}

func (u *AIAssistTokenUsage) Add(other AIAssistTokenUsage) {
	u.PromptTokens += other.PromptTokens
	u.CompletionTokens += other.CompletionTokens
	u.ReasoningTokens += other.ReasoningTokens
	u.CachedTokens += other.CachedTokens
	u.TotalTokens += other.TotalTokens
}

// AIAssistModelInfo describes the lightweight model used for stateless GetModelResponse calls.
type AIAssistModelInfo struct {
	ID          string             `json:"id"`
	Enum        string             `json:"enum"`
	Name        string             `json:"name"`
	ServedModel string             `json:"servedModel,omitempty"`
	Usage       AIAssistTokenUsage `json:"usage,omitempty"`
}

const (
	defaultAIAssistMaxCallsPerMin  = 60
	defaultAIAssistMaxCallsPerHour = 600
)

type aiAssistRateLimiter struct {
	mu            sync.Mutex
	timestamps    []time.Time
	lastWarnAt    time.Time
	maxPerMin     int  // optional test override; 0 uses env/default
	maxPerHour    int  // optional test override; 0 uses env/default
	enforceOnHook bool // test-only: enforce even when lsModelResponseHook is set
}

func resolveEnvPositiveInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	if n, err := strconv.Atoi(raw); err == nil && n > 0 {
		return n
	}
	return fallback
}

func (rl *aiAssistRateLimiter) allow(now time.Time) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	maxMin := rl.maxPerMin
	if maxMin <= 0 {
		maxMin = resolveEnvPositiveInt("MGY_AI_ASSIST_MAX_CALLS_PER_MIN", defaultAIAssistMaxCallsPerMin)
	}
	maxHour := rl.maxPerHour
	if maxHour <= 0 {
		maxHour = resolveEnvPositiveInt("MGY_AI_ASSIST_MAX_CALLS_PER_HOUR", defaultAIAssistMaxCallsPerHour)
	}

	hourCutoff := now.Add(-time.Hour)
	minCutoff := now.Add(-time.Minute)

	// Prune entries older than 1 hour in place.
	keep := rl.timestamps[:0]
	inLastMin := 0
	for _, ts := range rl.timestamps {
		if ts.After(hourCutoff) {
			keep = append(keep, ts)
			if ts.After(minCutoff) {
				inLastMin++
			}
		}
	}
	rl.timestamps = keep

	if inLastMin >= maxMin || len(rl.timestamps) >= maxHour {
		if rl.lastWarnAt.IsZero() || now.Sub(rl.lastWarnAt) >= time.Minute {
			rl.lastWarnAt = now
			slog.Warn("[AIAssist] Rate guard tripped to protect quota",
				"calls_last_min", inLastMin, "limit_min", maxMin,
				"calls_last_hour", len(rl.timestamps), "limit_hour", maxHour)
		}
		return false
	}

	rl.timestamps = append(rl.timestamps, now)
	return true
}

// preferredBuiltinFlashModels lists genuine lightweight Flash/Flash-Lite models tried BEFORE
// ever falling back to heavier Gemini 4 models (which consume primary subscription quota).
var preferredBuiltinFlashModels = []AIAssistModelInfo{
	{ID: "gemini-3.5-flash-lite", Enum: "MODEL_PLACEHOLDER_M198", Name: "Gemini 3.5 Flash Lite"},
	{ID: "gemini-3.1-flash-lite", Enum: "MODEL_PLACEHOLDER_M50", Name: "Gemini 3.1 Flash Lite"},
	{ID: "gemini-3-flash", Enum: "MODEL_PLACEHOLDER_M18", Name: "Gemini 3 Flash"},
}

// preferredAIAssistModels orders candidate lightweight models from fastest/cheapest to heavier fallback.
var preferredAIAssistModels = []AIAssistModelInfo{
	{ID: "gemini-3.5-flash-lite", Enum: "MODEL_PLACEHOLDER_M198", Name: "Gemini 3.5 Flash Lite"},
	{ID: "gemini-3.1-flash-lite", Enum: "MODEL_PLACEHOLDER_M50", Name: "Gemini 3.1 Flash Lite"},
	{ID: "gemini-3-flash", Enum: "MODEL_PLACEHOLDER_M18", Name: "Gemini 3 Flash"},
	{ID: "gemini-3.8-flash-low", Enum: "MODEL_PLACEHOLDER_M320", Name: "Gemini 3.8 Flash (Low)"},
	{ID: "gemini-4-hydrogen-low", Enum: "MODEL_PLACEHOLDER_M527", Name: "Gemini 4 Hydrogen (Low)"},
}

// customThinkingParamFallback caches per-(mode|host|model) HTTP-400 capability downgrades
// so we never repeat a failed thinking-disable parameter round-trip.
// Values: 1 = downgrade reasoning_effort minimal->low, 2 = omit thinking/reasoning disable param.
var customThinkingParamFallback sync.Map

// customTemperatureOmitFallback caches per-(mode|host|model) HTTP 400/422 downgrades
// when an OpenAI-compatible upstream rejects explicit temperature values (e.g. reasoning
// models or custom aliases that lock temperature to default/1).
var customTemperatureOmitFallback sync.Map

// preferredAIAssistFallbackModels orders stronger non-Lite fallback models used when a Flash Lite
// model echoes untranslated source text or returns malformed batch JSON.
var preferredAIAssistFallbackModels = []AIAssistModelInfo{
	{ID: "gemini-4-hydrogen-low", Enum: "MODEL_PLACEHOLDER_M527", Name: "Gemini 4 Hydrogen (Low)"},
	{ID: "gemini-3.8-flash-low", Enum: "MODEL_PLACEHOLDER_M320", Name: "Gemini 3.8 Flash (Low)"},
	{ID: "gemini-3-flash", Enum: "MODEL_PLACEHOLDER_M18", Name: "Gemini 3 Flash"},
}

var (
	// Bound concurrent stateless GetModelResponse calls so bursts never saturate the local language_server.
	lsModelResponseSem   = make(chan struct{}, 2)
	customAIAssistSem    = make(chan struct{}, 4)
	customAIAssistClient = newGuardedAIAssistClient(nil)

	rePrivateKey   = regexp.MustCompile(`(?s)-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----.*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\z)`)
	reCloudSecret  = regexp.MustCompile(`\b(?:A(?:KIA|SIA)[A-Z0-9]{16}\b|eyJ[A-Za-z0-9_-]*\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+|(?i:[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}:fx)\b)`)
	reBearerSecret = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{12,}`)
	reTokenSecret  = regexp.MustCompile(`\b(?:ya29\.[A-Za-z0-9_-]{16,}|AIza[A-Za-z0-9_-]{20,}|sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{16,}|xox[baprs]-[A-Za-z0-9-]{12,}|1//[A-Za-z0-9_-]{16,})\b`)
	reEmailSecret  = regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`)
	reControlChars = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`)
	reThinkTag     = regexp.MustCompile(`(?is)<think>.*?</think>`)
)

// redactSensitiveForAI strips common credentials, tokens, emails, and control characters
// before sending prompt excerpts to GetModelResponse or custom AI Assist endpoints.
func redactSensitiveForAI(raw string) string {
	if raw == "" {
		return ""
	}
	return strings.TrimSpace(redactAIText(strings.ReplaceAll(raw, "\r\n", "\n")))
}

func redactAIText(s string) string {
	s = reControlChars.ReplaceAllString(s, " ")
	s = rePrivateKey.ReplaceAllString(s, "[REDACTED_PRIVATE_KEY]")
	s = reBearerSecret.ReplaceAllString(s, "Bearer [REDACTED]")
	s = reCloudSecret.ReplaceAllString(s, "[REDACTED_SECRET]")
	s = reTokenSecret.ReplaceAllString(s, "[REDACTED_SECRET]")
	s = reEmailSecret.ReplaceAllString(s, "[REDACTED_EMAIL]")
	return s
}

func isLocalhostEndpointURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".local")
}

var (
	awsIPv6IMDS       = net.ParseIP("fd00:ec2::254")
	aliIMDS           = net.ParseIP("100.100.100.200")
	oracleIMDS        = net.ParseIP("192.0.0.192")
	singBoxFakeIPv6   = mustParseAIAssistCIDR("fc00::/18")
	mihomoFakeIPv6    = mustParseAIAssistCIDR("fdfe:dcba:9876::/64")
)

func mustParseAIAssistCIDR(cidr string) *net.IPNet {
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		panic(err)
	}
	return n
}

type aiAssistGuardError struct{ msg string }

func (e aiAssistGuardError) Error() string { return e.msg }

func newAIAssistGuardError(format string, args ...any) error {
	return aiAssistGuardError{msg: fmt.Sprintf(format, args...)}
}

func isAIAssistGuardError(err error) bool {
	var guardErr aiAssistGuardError
	return errors.As(err, &guardErr)
}

var errAIAssistDirectBypassNotAllowed = errors.New("fallback proxy skipped for local/private target")

func normalizeAIAssistHost(raw string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "."))
}

// isBuiltinPublicTranslateHost identifies gateway-hardcoded public HTTPS free-MT hosts
// (Bing Translate / Google Translate) that are never user-supplied Base URLs.
// Under an explicit or detected proxy, forwarding the original hostname lets the proxy perform
// remote DNS resolution (avoiding local DNS poisoning, 0.0.0.0 sinkholing, or 3s local DNS
// timeouts) while preserving strict TLS CA+SNI validation and disabled redirects.
func isBuiltinPublicTranslateHost(host string) bool {
	switch normalizeAIAssistHost(host) {
	case "edge.microsoft.com", "translate.googleapis.com":
		return true
	default:
		return false
	}
}

func isBlockedMetadataHost(host string) bool {
	switch normalizeAIAssistHost(host) {
	case "metadata.google.internal", "metadata.goog", "metadata", "instance-data",
		"metadata.aws.internal", "metadata.azure.internal":
		return true
	default:
		return false
	}
}

func isFakeIPv4(ip net.IP) bool {
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19)
}

func isProxyFakeIPv6ULA(ip net.IP) bool {
	if ip == nil || ip.To4() != nil {
		return false
	}
	ip16 := ip.To16()
	return ip16 != nil && (ip16[0]&0xfe) == 0xfc
}

func isKnownProxyFakeIPv6(ip net.IP) bool {
	if ip == nil || ip.To4() != nil {
		return false
	}
	return singBoxFakeIPv6.Contains(ip) || mihomoFakeIPv6.Contains(ip)
}

func isReservedInvalidHost(host string) bool {
	h := normalizeAIAssistHost(host)
	return h == "invalid" || strings.HasSuffix(h, ".invalid")
}

// allowResolvedAIAssistFakeIP reports whether a valid non-metadata hostname resolved via local
// DNS to RFC 2544 / TUN Fake-IP (198.18.0.0/15) may proceed.
//
// Default (unset / "https" / "auto"): allows HTTPS hostnames (strict TLS CA + SNI validation and
// disabled redirects prevent plain-HTTP cloud IMDS and local self-signed SSRF) while keeping plain
// HTTP hostnames and all literal 198.18.0.0/15 IP URLs fail-closed.
// MGY_AI_ASSIST_ALLOW_FAKE_IP overrides:
//   - "1" / "true" / "yes" / "on" / "all": allow both HTTPS and HTTP hostname-resolved Fake-IP.
//   - "0" / "false" / "no" / "off" / "none": block all 198.18.0.0/15 addresses fail-closed.
func allowResolvedAIAssistFakeIP(scheme string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MGY_AI_ASSIST_ALLOW_FAKE_IP"))) {
	case "1", "true", "yes", "on", "all":
		return true
	case "0", "false", "no", "off", "none":
		return false
	default:
		return strings.EqualFold(strings.TrimSpace(scheme), "https")
	}
}

// isResolvedProxyFakeIPSet reports whether ips represent a TUN/proxy Fake-IP resolver answer
// where an explicit upstream proxy should receive the original hostname instead of a pinned IP:
//   - at least one IPv4 in 198.18.0.0/15 (RFC 2544 Fake-IP), with remaining addresses limited to
//     198.18.0.0/15, IPv6 ULA fc00::/7, or public global unicast IPs (e.g. ISP IPv6 leaking
//     alongside IPv4-only TUN Fake-IP); OR
//   - IPv6-only answers belonging exclusively to known proxy Fake-IPv6 pools
//     (sing-box fc00::/18 or Mihomo fdfe:dcba:9876::/64).
// Any loopback, private IPv4, or blocked IP disqualifies the set.
func isResolvedProxyFakeIPSet(ips []net.IPAddr) bool {
	if len(ips) == 0 {
		return false
	}
	hasV4Fake := false
	allKnownV6Fake := true
	for _, ipa := range ips {
		ip := ipa.IP
		if ip == nil {
			return false
		}
		if isFakeIPv4(ip) {
			hasV4Fake = true
			allKnownV6Fake = false
			continue
		}
		if isKnownProxyFakeIPv6(ip) {
			continue
		}
		allKnownV6Fake = false
		if isProxyFakeIPv6ULA(ip) {
			continue
		}
		if ip.IsLoopback() || ip.IsPrivate() || isBlockedAIAssistIP(ip) {
			return false
		}
	}
	return hasV4Fake || allKnownV6Fake
}

func isBlockedAIAssistIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		// Block RFC 2544 benchmark / TUN proxy Fake-IP (198.18.0.0/15) by default (always blocked
		// for literal IP URLs; hostname-resolved Fake-IP is gated via allowResolvedAIAssistFakeIP).
		if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
			return true
		}
		if ip4.Equal(aliIMDS) || ip4.Equal(oracleIMDS) {
			return true
		}
	} else if ip.Equal(awsIPv6IMDS) {
		return true
	}
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// parseAIAssistIP parses canonical IPv4/IPv6 literals (including zoned IPv6 such as fe80::1%en0
// or ::1%lo0) and returns the zone-stripped net.IP.
func parseAIAssistIP(host string) (net.IP, bool) {
	h := normalizeAIAssistHost(host)
	if h == "" {
		return nil, false
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		clean := addr.WithZone("").Unmap()
		return net.IP(clean.AsSlice()), true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip, true
	}
	return nil, false
}

// isNonCanonicalNumericIPv4Host detects alternative inet_aton IPv4 encodings (single decimal
// integer like 2852039166, hex 0x7f000001, octal 0177.0.0.1, or short forms like 127.1) that
// Go's net.ParseIP rejects as hostnames while OS resolvers/proxies may still resolve to IPs.
func isNonCanonicalNumericIPv4Host(host string) bool {
	h := normalizeAIAssistHost(host)
	if h == "" || strings.Contains(h, ":") {
		return false
	}
	if _, err := netip.ParseAddr(h); err == nil {
		return false
	}
	labels := strings.Split(h, ".")
	if len(labels) == 0 || len(labels) > 4 {
		return false
	}
	for _, lbl := range labels {
		if lbl == "" {
			return false
		}
		// Check base 10 / 0x hex / 0 octal numeric labels.
		if _, err := strconv.ParseUint(lbl, 0, 64); err != nil {
			return false
		}
	}
	return true
}

func isLoopbackAIAssistHost(host string) bool {
	h := normalizeAIAssistHost(host)
	if h == "" {
		return false
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip, ok := parseAIAssistIP(h); ok {
		return ip.IsLoopback() || ip.IsUnspecified()
	}
	return false
}

func defaultPortForScheme(scheme string) int {
	if strings.EqualFold(scheme, "https") {
		return 443
	}
	return 80
}

type aiAssistReqSchemeKey struct{}

func withAIAssistReqScheme(ctx context.Context, scheme string) context.Context {
	return context.WithValue(ctx, aiAssistReqSchemeKey{}, strings.ToLower(strings.TrimSpace(scheme)))
}

func aiAssistReqSchemeFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(aiAssistReqSchemeKey{}).(string)
	return v
}

type aiAssistDialBudgetKey struct{}

func withAIAssistDialBudget(ctx context.Context, d time.Duration) context.Context {
	if d <= 0 {
		return ctx
	}
	return context.WithValue(ctx, aiAssistDialBudgetKey{}, d)
}

func aiAssistDialBudgetFromContext(ctx context.Context) time.Duration {
	if ctx == nil {
		return 0
	}
	v, _ := ctx.Value(aiAssistDialBudgetKey{}).(time.Duration)
	return v
}

func isAIAssistNoProxy(host string, port int) bool {
	raw := strings.TrimSpace(os.Getenv("NO_PROXY"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("no_proxy"))
	}
	if raw == "" {
		return false
	}
	normHost := normalizeAIAssistHost(host)
	hostIP, isIP := parseAIAssistIP(normHost)
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if entry == "" {
			continue
		}
		if entry == "*" {
			return true
		}
		if strings.Contains(entry, "/") {
			if isIP {
				if _, cidr, err := net.ParseCIDR(entry); err == nil && cidr.Contains(hostIP) {
					return true
				}
			}
			continue
		}
		entryHost := entry
		entryPort := 0
		if h, pStr, err := net.SplitHostPort(entry); err == nil {
			if pn, pErr := strconv.Atoi(pStr); pErr == nil && pn > 0 {
				entryHost = h
				entryPort = pn
			}
		}
		if entryPort > 0 && port > 0 && entryPort != port {
			continue
		}
		entryHost = strings.TrimPrefix(entryHost, "*")
		entryHost = normalizeAIAssistHost(strings.TrimPrefix(entryHost, "."))
		if entryHost == "" {
			continue
		}
		if isIP {
			if eIP, ok := parseAIAssistIP(entryHost); ok && eIP.Equal(hostIP) {
				return true
			}
			continue
		}
		if normHost == entryHost || strings.HasSuffix(normHost, "."+entryHost) {
			return true
		}
	}
	return false
}

func parseAIAssistEnvProxyURL(raw string) *url.URL {
	val := strings.TrimSpace(raw)
	if val == "" || strings.ContainsAny(val, " \t\r\n") {
		return nil
	}
	if !strings.Contains(val, "://") {
		val = "http://" + val
	}
	u, err := url.Parse(val)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		u.Scheme = strings.ToLower(u.Scheme)
	case "socks":
		u.Scheme = "socks5"
	default:
		return nil
	}
	return u
}

// envProxyForAIAssist resolves standard HTTP_PROXY/HTTPS_PROXY via http.ProxyFromEnvironment
// and additionally honors ALL_PROXY/all_proxy (respecting NO_PROXY/no_proxy).
func envProxyForAIAssist(req *http.Request) (*url.URL, error) {
	if u, err := http.ProxyFromEnvironment(req); err != nil || u != nil {
		return u, err
	}
	if req == nil || req.URL == nil {
		return nil, nil
	}
	host := normalizeAIAssistHost(req.URL.Hostname())
	if host == "" || isLoopbackAIAssistHost(host) {
		return nil, nil
	}
	port := defaultPortForScheme(req.URL.Scheme)
	if portStr := req.URL.Port(); portStr != "" {
		if pn, err := strconv.Atoi(portStr); err == nil && pn > 0 && pn <= 65535 {
			port = pn
		}
	}
	if isAIAssistNoProxy(host, port) {
		return nil, nil
	}
	for _, key := range []string{"ALL_PROXY", "all_proxy"} {
		if u := parseAIAssistEnvProxyURL(os.Getenv(key)); u != nil {
			return u, nil
		}
	}
	return nil, nil
}

// defaultAIAssistFallbackProxy detects OS system proxy or common local proxy ports when
// direct egress fails and no explicit proxy environment variable is configured.
func defaultAIAssistFallbackProxy(req *http.Request) *url.URL {
	if req == nil || req.URL == nil {
		return nil
	}
	host := normalizeAIAssistHost(req.URL.Hostname())
	if host == "" || isLoopbackAIAssistHost(host) {
		return nil
	}
	if ip, ok := parseAIAssistIP(host); ok && (ip.IsLoopback() || ip.IsPrivate() || isBlockedAIAssistIP(ip)) {
		return nil
	}
	port := defaultPortForScheme(req.URL.Scheme)
	if portStr := req.URL.Port(); portStr != "" {
		if pn, err := strconv.Atoi(portStr); err == nil && pn > 0 && pn <= 65535 {
			port = pn
		}
	}
	if isAIAssistNoProxy(host, port) {
		return nil
	}
	return config.DetectLocalProxy()
}

func checkAIAssistResolvedIPs(ips []net.IPAddr, port int, isProtectedPort func(int) bool) error {
	return checkAIAssistResolvedIPsWithPolicy(ips, port, isProtectedPort, false)
}

func checkAIAssistResolvedIPsWithPolicy(ips []net.IPAddr, port int, isProtectedPort func(int) bool, allowFakeIP bool) error {
	for _, ipa := range ips {
		ip := ipa.IP
		if isBlockedAIAssistIP(ip) {
			if allowFakeIP && isFakeIPv4(ip) {
				continue
			}
			return newAIAssistGuardError("access to blocked IP address %s is forbidden", ip.String())
		}
		if ip.IsLoopback() && isProtectedPort != nil && isProtectedPort(port) {
			return newAIAssistGuardError("access to protected internal service port %d is forbidden", port)
		}
	}
	return nil
}

type guardedAIAssistRoundTripper struct {
	directTransport *http.Transport
	dialer          *net.Dialer
	isProtectedPort func(int) bool
	proxyFunc       func(*http.Request) (*url.URL, error)
	fallbackProxy   func(*http.Request) *url.URL
	lookupIP        func(ctx context.Context, host string) ([]net.IPAddr, error)
	dialContext     func(ctx context.Context, network, addr string) (net.Conn, error)
}

func (rt *guardedAIAssistRoundTripper) resolveIPs(ctx context.Context, host string) ([]net.IPAddr, error) {
	if rt != nil && rt.lookupIP != nil {
		return rt.lookupIP(ctx, host)
	}
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

func (rt *guardedAIAssistRoundTripper) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	if rt != nil && rt.dialContext != nil {
		return rt.dialContext(ctx, network, addr)
	}
	return rt.dialer.DialContext(ctx, network, addr)
}

func (rt *guardedAIAssistRoundTripper) roundTripDirect(req *http.Request) (*http.Response, error) {
	return rt.directTransport.RoundTrip(req.WithContext(withAIAssistReqScheme(req.Context(), req.URL.Scheme)))
}

func (rt *guardedAIAssistRoundTripper) roundTripDirectWithDialBudget(req *http.Request, dialBudget time.Duration) (*http.Response, error) {
	ctx := withAIAssistReqScheme(req.Context(), req.URL.Scheme)
	ctx = withAIAssistDialBudget(ctx, dialBudget)
	return rt.directTransport.RoundTrip(req.WithContext(ctx))
}

func (rt *guardedAIAssistRoundTripper) newProxyTransport(proxyURL *url.URL, reqScheme, origHostname string) *http.Transport {
	tr := &http.Transport{
		Proxy:               http.ProxyURL(proxyURL),
		TLSHandshakeTimeout: 8 * time.Second,
		DisableKeepAlives:   true,
	}
	if strings.EqualFold(reqScheme, "https") {
		tlsCfg := &tls.Config{
			ServerName: origHostname,
			MinVersion: tls.VersionTLS12,
		}
		if rt != nil && rt.directTransport != nil && rt.directTransport.TLSClientConfig != nil && rt.directTransport.TLSClientConfig.RootCAs != nil {
			tlsCfg.RootCAs = rt.directTransport.TLSClientConfig.RootCAs
		}
		tr.TLSClientConfig = tlsCfg
	}
	if strings.EqualFold(proxyURL.Scheme, "https") {
		proxyHost := proxyURL.Hostname()
		tr.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			rawConn, dErr := rt.dial(ctx, network, addr)
			if dErr != nil {
				return nil, dErr
			}
			tlsConn := tls.Client(rawConn, &tls.Config{
				ServerName: proxyHost,
				MinVersion: tls.VersionTLS12,
			})
			if hErr := tlsConn.HandshakeContext(ctx); hErr != nil {
				_ = rawConn.Close()
				return nil, hErr
			}
			return tlsConn, nil
		}
	}
	return tr
}

func orderIPsV4First(ips []net.IPAddr) []net.IPAddr {
	var v4, v6 []net.IPAddr
	for _, ipa := range ips {
		if ipa.IP.To4() != nil {
			v4 = append(v4, ipa)
		} else {
			v6 = append(v6, ipa)
		}
	}
	return append(v4, v6...)
}

func newGuardedAIAssistClient(isProtectedPort func(int) bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	rt := &guardedAIAssistRoundTripper{
		dialer:          dialer,
		isProtectedPort: isProtectedPort,
	}
	rt.directTransport = &http.Transport{
		Proxy:               nil,
		TLSHandshakeTimeout: 8 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			port, err := strconv.Atoi(portStr)
			if err != nil || port <= 0 || port > 65535 {
				return nil, fmt.Errorf("invalid target port %q", portStr)
			}
			normHost := normalizeAIAssistHost(host)
			if isBlockedMetadataHost(normHost) {
				return nil, newAIAssistGuardError("access to cloud metadata host %q is forbidden", normHost)
			}
			if isReservedInvalidHost(normHost) {
				return nil, newAIAssistGuardError("access to reserved invalid host %q is forbidden", normHost)
			}
			if isNonCanonicalNumericIPv4Host(normHost) {
				return nil, newAIAssistGuardError("non-canonical numeric IP host %q is forbidden", normHost)
			}
			dialCtx := ctx
			var dialBudgetCancel context.CancelFunc
			if budget := aiAssistDialBudgetFromContext(ctx); budget > 0 {
				dialCtx, dialBudgetCancel = context.WithTimeout(ctx, budget)
				defer dialBudgetCancel()
			}
			var ips []net.IPAddr
			isLiteral := false
			if ip, ok := parseAIAssistIP(normHost); ok {
				isLiteral = true
				ips = []net.IPAddr{{IP: ip}}
			} else {
				resolved, lookupErr := rt.resolveIPs(dialCtx, normHost)
				if lookupErr != nil {
					return nil, lookupErr
				}
				if len(resolved) == 0 {
					return nil, fmt.Errorf("no IP addresses resolved for %q", normHost)
				}
				ips = resolved
			}
			allowFakeIP := !isLiteral && allowResolvedAIAssistFakeIP(aiAssistReqSchemeFromContext(ctx))
			if chkErr := checkAIAssistResolvedIPsWithPolicy(ips, port, isProtectedPort, allowFakeIP); chkErr != nil {
				return nil, chkErr
			}
			// Pin dial strictly to the already-validated IP literal(s) to prevent DNS rebinding.
			ordered := orderIPsV4First(ips)
			var lastErr error
			for idx, ipa := range ordered {
				if dialCtx.Err() != nil {
					if lastErr != nil {
						return nil, lastErr
					}
					return nil, dialCtx.Err()
				}
				attemptCtx := dialCtx
				var attemptCancel context.CancelFunc
				if len(ordered) > 1 {
					perIP := 4 * time.Second
					if deadline, ok := dialCtx.Deadline(); ok {
						remaining := time.Until(deadline)
						if remaining <= 0 {
							if lastErr != nil {
								return nil, lastErr
							}
							return nil, dialCtx.Err()
						}
						share := remaining / time.Duration(len(ordered)-idx)
						if share < perIP {
							perIP = max(share, time.Second)
						}
					}
					attemptCtx, attemptCancel = context.WithTimeout(dialCtx, perIP)
				}
				conn, dialErr := rt.dial(attemptCtx, network, net.JoinHostPort(ipa.IP.String(), portStr))
				if attemptCancel != nil {
					attemptCancel()
				}
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     60 * time.Second,
	}
	return &http.Client{
		Timeout: 25 * time.Second,
		// Strictly disable HTTP redirects so 302 responses can never bounce into internal/metadata hosts
		// or forward x-goog-api-key / x-api-key headers to third-party origins.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: rt,
	}
}

func (rt *guardedAIAssistRoundTripper) roundTripViaProxy(req *http.Request, proxyURL *url.URL, origHostname, host string, port int, allowDirectBypass bool) (*http.Response, error) {
	origHostHeader := req.Host
	if origHostHeader == "" {
		origHostHeader = req.URL.Host
	}

	// Gateway-hardcoded public free-MT HTTPS endpoints (Bing / Google Translate) are never
	// user-supplied URLs and rely on strict TLS CA+SNI verification with redirects disabled.
	// Hand off the original hostname directly to the explicit/detected proxy so local DNS
	// poisoning, sinkholing, or slow ISP resolvers never break proxied machine translation.
	if strings.EqualFold(req.URL.Scheme, "https") && isBuiltinPublicTranslateHost(host) {
		fwdReq := req.Clone(req.Context())
		fwdReq.Host = origHostHeader
		tr := rt.newProxyTransport(proxyURL, req.URL.Scheme, origHostname)
		return tr.RoundTrip(fwdReq)
	}

	// Resolve locally once and pin the validated IP literal when forwarding through HTTP_PROXY/HTTPS_PROXY
	// so the upstream proxy never re-resolves DNS (eliminating TTL=0 DNS-rebinding & split-horizon bypasses).
	// Exception: when local DNS returns TUN Fake-IP (198.18.0.0/15, optionally paired with IPv6 ULA or
	// ISP public IPv6, or known sing-box/Mihomo IPv6 Fake-IP pools) for an allowed hostname, hand off
	// the original hostname to the upstream proxy instead of pinning a synthetic or IPv6-only address.
	var ips []net.IPAddr
	isLiteral := false
	if ip, ok := parseAIAssistIP(host); ok {
		isLiteral = true
		ips = []net.IPAddr{{IP: ip}}
	} else {
		lookupCtx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
		resolved, lookupErr := rt.resolveIPs(lookupCtx, host)
		cancel()
		if lookupErr != nil || len(resolved) == 0 {
			if lookupErr != nil {
				return nil, fmt.Errorf("failed to resolve host %q before proxy handoff: %w", host, lookupErr)
			}
			return nil, fmt.Errorf("no IP addresses resolved for %q before proxy handoff", host)
		}
		ips = resolved
	}
	allowFakeIP := !isLiteral && allowResolvedAIAssistFakeIP(req.URL.Scheme)
	if chkErr := checkAIAssistResolvedIPsWithPolicy(ips, port, rt.isProtectedPort, allowFakeIP); chkErr != nil {
		return nil, chkErr
	}

	if allowFakeIP && isResolvedProxyFakeIPSet(ips) {
		fwdReq := req.Clone(req.Context())
		fwdReq.Host = origHostHeader
		tr := rt.newProxyTransport(proxyURL, req.URL.Scheme, origHostname)
		return tr.RoundTrip(fwdReq)
	}

	for _, ipa := range ips {
		if ipa.IP.IsLoopback() || ipa.IP.IsPrivate() {
			if !allowDirectBypass {
				return nil, errAIAssistDirectBypassNotAllowed
			}
			// Bypass upstream proxy for loopback/private targets so directTransport dials the validated IP.
			return rt.roundTripDirect(req)
		}
	}

	portStr := strconv.Itoa(port)
	var pinnable []net.IPAddr
	for _, ipa := range ips {
		if isFakeIPv4(ipa.IP) {
			continue
		}
		pinnable = append(pinnable, ipa)
	}
	ordered := orderIPsV4First(pinnable)
	var lastErr error
	for idx, ipa := range ordered {
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		pinnedReq := req.Clone(req.Context())
		if idx > 0 && req.GetBody != nil {
			b, gErr := req.GetBody()
			if gErr != nil {
				return nil, gErr
			}
			pinnedReq.Body = b
		}
		pinnedHostPort := net.JoinHostPort(ipa.IP.String(), portStr)
		pinnedReq.Host = origHostHeader
		pinnedReq.URL.Host = pinnedHostPort
		if strings.EqualFold(req.URL.Scheme, "http") && (strings.EqualFold(proxyURL.Scheme, "http") || strings.EqualFold(proxyURL.Scheme, "https")) {
			// Go's net/http replaces URL.Host with req.Host in plain-HTTP proxy request-lines unless URL.Opaque is set.
			// Use "//<ip>:<port><escapedPath>" so URL.String()/WriteProxy emits "http://<ip>:<port><path>?<rawQuery>" without duplicating RawQuery.
			escapedPath := pinnedReq.URL.EscapedPath()
			if escapedPath == "" {
				escapedPath = "/"
			}
			pinnedReq.URL.Opaque = "//" + pinnedHostPort + escapedPath
		}

		tr := rt.newProxyTransport(proxyURL, req.URL.Scheme, origHostname)
		resp, rErr := tr.RoundTrip(pinnedReq)
		if rErr == nil {
			return resp, nil
		}
		lastErr = rErr
		if req.Context().Err() != nil || (req.Body != nil && req.GetBody == nil) {
			break
		}
	}
	return nil, lastErr
}

func (rt *guardedAIAssistRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("invalid request URL")
	}
	origHostname := req.URL.Hostname()
	host := normalizeAIAssistHost(origHostname)
	if isBlockedMetadataHost(host) {
		return nil, newAIAssistGuardError("access to cloud metadata host %q is forbidden", host)
	}
	if isReservedInvalidHost(host) {
		return nil, newAIAssistGuardError("access to reserved invalid host %q is forbidden", host)
	}
	port := defaultPortForScheme(req.URL.Scheme)
	if portStr := req.URL.Port(); portStr != "" {
		if pn, err := strconv.Atoi(portStr); err == nil && pn > 0 && pn <= 65535 {
			port = pn
		}
	}
	if isNonCanonicalNumericIPv4Host(host) {
		return nil, newAIAssistGuardError("non-canonical numeric IP host %q is forbidden", host)
	}
	if ip, ok := parseAIAssistIP(host); ok {
		if isBlockedAIAssistIP(ip) {
			return nil, newAIAssistGuardError("access to blocked IP %q is forbidden", host)
		}
		if ip.IsLoopback() {
			if rt.isProtectedPort != nil && rt.isProtectedPort(port) {
				return nil, newAIAssistGuardError("access to protected internal service port %d is forbidden", port)
			}
			return rt.roundTripDirect(req)
		}
		if ip.IsPrivate() {
			return rt.roundTripDirect(req)
		}
	}
	if isLoopbackAIAssistHost(host) {
		if rt.isProtectedPort != nil && rt.isProtectedPort(port) {
			return nil, newAIAssistGuardError("access to protected internal service port %d is forbidden", port)
		}
		return rt.roundTripDirect(req)
	}

	hasExplicitProxyFunc := rt.proxyFunc != nil
	pfn := rt.proxyFunc
	if pfn == nil {
		pfn = envProxyForAIAssist
	}
	proxyURL, err := pfn(req)
	if err != nil {
		return nil, err
	}
	if proxyURL != nil {
		return rt.roundTripViaProxy(req, proxyURL, origHostname, host, port, true)
	}

	var fbProxy *url.URL
	if req.Body == nil || req.GetBody != nil {
		if rt.fallbackProxy != nil {
			fbProxy = rt.fallbackProxy(req)
		} else if !hasExplicitProxyFunc {
			fbProxy = defaultAIAssistFallbackProxy(req)
		}
	}
	if fbProxy == nil {
		return rt.roundTripDirect(req)
	}

	resp, directErr := rt.roundTripDirectWithDialBudget(req, 5*time.Second)
	if directErr == nil || isAIAssistGuardError(directErr) || req.Context().Err() != nil {
		return resp, directErr
	}

	retryReq := req.Clone(req.Context())
	if req.Body != nil && req.GetBody != nil {
		b, gErr := req.GetBody()
		if gErr != nil {
			return nil, directErr
		}
		retryReq.Body = b
	}
	resp, proxyErr := rt.roundTripViaProxy(retryReq, fbProxy, origHostname, host, port, false)
	if proxyErr == nil {
		return resp, nil
	}
	if errors.Is(proxyErr, errAIAssistDirectBypassNotAllowed) {
		return nil, directErr
	}
	return nil, fmt.Errorf("%v (fallback proxy %s: %w)", directErr, fbProxy.Host, proxyErr)
}

func (p *Proxy) aiAssistHTTPClient() *http.Client {
	if p == nil {
		return customAIAssistClient
	}
	p.aiAssistClientOnce.Do(func() {
		p.aiAssistClient = newGuardedAIAssistClient(func(port int) bool {
			return p.isProtectedLocalPort(port, "")
		})
	})
	return p.aiAssistClient
}

// validateAIAssistBaseURL prevents SSRF against cloud metadata services, link-local addresses,
// the gateway's own loopback admin-local port(s), and Antigravity language_server ports,
// while still allowing legitimate local inference servers such as Ollama (11434) or LM Studio (1234).
func (p *Proxy) validateAIAssistBaseURL(rawURL, reqHost string, lang string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%s", i18n.T20For(lang, "Base URL 格式无效", "Base URL 格式無效", "Invalid Base URL format", "Base URL の形式が無効です", "Geçersiz Base URL biçimi", "Định dạng Base URL không hợp lệ", "유효하지 않은 Base URL 형식입니다", "Formato de Base URL inválido", "Некорректный формат Base URL", "Formato de URL base no válido", "Ungültiges Base-URL-Format", "Format de Base URL invalide", "Format Base URL tidak valid", "รูปแบบ Base URL ไม่ถูกต้อง", "Formato Base URL non valido", "Nieprawidłowy format Base URL", "تنسيق Base URL غير صالح", "Неприпустимий формат Base URL", "פורמט Base URL לא תקין", "Format Base URL tidak sah"))
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("%s", i18n.T20For(lang, "Base URL 仅支持 http 或 https 协议", "Base URL 僅支援 http 或 https 協定", "Base URL must use http or https", "Base URL は http または https のみ対応しています", "Base URL yalnızca http veya https kullanmalıdır", "Base URL chỉ hỗ trợ giao thức http hoặc https", "Base URL은 http 또는 https 프로토콜만 지원합니다", "A Base URL deve usar o protocolo http ou https", "Base URL должен использовать протокол http или https", "La URL base debe usar http o https", "Die Base-URL muss http oder https verwenden", "La Base URL doit utiliser http ou https", "Base URL harus menggunakan http atau https", "Base URL ต้องใช้โปรโตคอล http หรือ https เท่านั้น", "Base URL deve usare http o https", "Base URL musi używać protokołu http lub https", "يجب أن يستخدم Base URL بروتوكول http أو https", "Base URL має використовувати http або https", "על ה-Base URL להשתמש ב-http או ב-https", "Base URL mesti menggunakan http atau https"))
	}
	if u.User != nil {
		return fmt.Errorf("%s", i18n.T20For(lang, "Base URL 不允许内嵌用户名或密码", "Base URL 不允許內嵌使用者名稱或密碼", "Credentials must not be embedded in Base URL", "Base URL に認証情報を埋め込むことはできません", "Base URL içine kimlik bilgisi gömülemez", "Base URL không được chứa thông tin đăng nhập", "Base URL에는 사용자 이름이나 비밀번호를 포함할 수 없습니다", "Credenciais não podem ser incorporadas na Base URL", "Учётные данные нельзя встраивать в Base URL", "No se pueden incluir credenciales en la URL base", "Zugangsdaten dürfen nicht in der Base-URL eingebettet sein", "Les identifiants ne doivent pas être inclus dans la Base URL", "Kredensial tidak boleh disematkan dalam Base URL", "ไม่อนุญาตให้ฝังข้อมูลรับรองใน Base URL", "Le credenziali non possono essere incluse nel Base URL", "Base URL nie może zawierać wbudowanych danych logowania", "لا يُسمح بتضمين بيانات الاعتماد داخل Base URL", "Не дозволяється вбудовувати облікові дані в Base URL", "אין להטמיע פרטי התחברות ב-Base URL", "Bukti kelayakan tidak boleh dibenamkan dalam Base URL"))
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%s", i18n.T20For(lang, "Base URL 包含不受支持的路径片段", "Base URL 包含不受支援的路徑片段", "Base URL contains an unsupported path segment", "Base URL に無効なパスが含まれています", "Base URL desteklenmeyen bir yol parçası içeriyor", "Base URL chứa phân đoạn đường dẫn không được hỗ trợ", "Base URL에 지원되지 않는 경로 세그먼트가 포함되어 있습니다", "A Base URL contém um segmento de caminho não suportado", "Base URL содержит неподдерживаемый сегмент пути", "La URL base contiene un segmento de ruta no compatible", "Die Base-URL enthält ein nicht unterstütztes Pfadsegment", "La Base URL contient un segment de chemin non pris en charge", "Base URL berisi segmen jalur yang tidak didukung", "Base URL มีส่วนของเส้นทางที่ไม่รองรับ", "Base URL contiene un segmento di percorso non supportato", "Base URL zawiera nieobsługiwany segment ścieżki", "يحتوي Base URL على جزء مسار غير مدعوم", "Base URL містить непідтримуваний сегмент шляху", "ה-Base URL מכיל מקטע נתיב שאינו נתמך", "Base URL mengandungi segmen laluan yang tidak disokong"))
	}
	host := normalizeAIAssistHost(u.Hostname())
	if host == "" {
		return fmt.Errorf("%s", i18n.T20For(lang, "Base URL 缺少主机名", "Base URL 缺少主機名稱", "Base URL is missing a host", "Base URL にホスト名がありません", "Base URL ana bilgisayar adı içermiyor", "Base URL thiếu tên máy chủ", "Base URL에 호스트 이름이 없습니다", "A Base URL não contém um nome de host", "В Base URL отсутствует имя хоста", "Falta el host en la URL base", "In der Base-URL fehlt ein Hostname", "La Base URL ne contient pas d'hôte", "Base URL tidak memiliki nama host", "Base URL ขาดชื่อโฮสต์", "Base URL non contiene un host", "W Base URL brakuje nazwy hosta", "يفتقد Base URL إلى اسم المضيف", "У Base URL відсутнє ім'я хоста", "חסר שם מארח ב-Base URL", "Base URL tiada nama hos"))
	}
	if strings.Contains(u.Path, "..") || strings.Contains(trimmed, ":generateContent") {
		return fmt.Errorf("%s", i18n.T20For(lang, "Base URL 包含不受支持的路径片段", "Base URL 包含不受支援的路徑片段", "Base URL contains an unsupported path segment", "Base URL に無効なパスが含まれています", "Base URL desteklenmeyen bir yol parçası içeriyor", "Base URL chứa phân đoạn đường dẫn không được hỗ trợ", "Base URL에 지원되지 않는 경로 세그먼트가 포함되어 있습니다", "A Base URL contém um segmento de caminho não suportado", "Base URL содержит неподдерживаемый сегмент пути", "La URL base contiene un segmento de ruta no compatible", "Die Base-URL enthält ein nicht unterstütztes Pfadsegment", "La Base URL contient un segment de chemin non pris en charge", "Base URL berisi segmen jalur yang tidak didukung", "Base URL มีส่วนของเส้นทางที่ไม่รองรับ", "Base URL contiene un segmento di percorso non supportato", "Base URL zawiera nieobsługiwany segment ścieżki", "يحتوي Base URL على جزء مسار غير مدعوم", "Base URL містить непідтримуваний сегмент шляху", "ה-Base URL מכיל מקטע נתיב שאינו נתמך", "Base URL mengandungi segmen laluan yang tidak disokong"))
	}
	if isBlockedMetadataHost(host) {
		return fmt.Errorf("%s", i18n.T20For(lang, "出于安全限制，禁止访问云元数据地址", "出於安全限制，禁止存取雲端中繼資料位址", "Access to cloud metadata hosts is forbidden", "セキュリティ上の理由によりメタデータアドレスへのアクセスは禁止されています", "Bulut meta veri adreslerine erişim yasaktır", "Cấm truy cập máy chủ siêu dữ liệu đám mây", "보안상 클라우드 메타데이터 호스트 접근이 금지되어 있습니다", "O acesso a hosts de metadados de nuvem é proibido", "Доступ к хостам облачных метаданных запрещён", "El acceso a hosts de metadatos en la nube está prohibido", "Der Zugriff auf Cloud-Metadaten-Hosts ist nicht zulässig", "L'accès aux hôtes de métadonnées cloud est interdit", "Akses ke host metadata cloud dilarang", "ไม่อนุญาตให้เข้าถึงโฮสต์เมตาดาต้าของคลาวด์", "L'accesso agli host di metadati cloud non è consentito", "Dostęp do hostów metadanych chmury jest zabroniony", "غير مسموح بالوصول إلى مضيفي البيانات الوصفية السحابية", "Доступ до хостів хмарних метаданих заборонено", "הגישה למארחי מטא-דאטה בענן אסורה", "Akses ke hos metadata awan dilarang"))
	}
	if isNonCanonicalNumericIPv4Host(host) {
		return fmt.Errorf("%s", i18n.T20For(lang, "Base URL 不支持非标准数字 IP 地址格式", "Base URL 不支援非標準數字 IP 位址格式", "Non-canonical numeric IP hosts are not allowed in Base URL", "Base URL で非標準の数値 IP 形式は使用できません", "Base URL içinde standart dışı sayısal IP biçimi kullanılamaz", "Base URL không hỗ trợ địa chỉ IP dạng số không chuẩn", "Base URL에서는 비표준 숫자 IP 형식을 사용할 수 없습니다", "Endereços IP numéricos não canônicos não são permitidos na Base URL", "Неканонические числовые IP-адреса в Base URL запрещены", "No se permiten direcciones IP numéricas no canónicas en la URL base", "Nicht-kanonische numerische IP-Adressen sind in der Base-URL nicht zulässig", "Les adresses IP numériques non canoniques ne sont pas autorisées dans la Base URL", "Format IP numerik non-kanonik tidak diizinkan pada Base URL", "ไม่อนุญาตให้ใช้รูปแบบ IP ตัวเลขที่ไม่เป็นมาตรฐานใน Base URL", "Gli indirizzi IP numerici non canonici non sono consentiti nel Base URL", "Niekanoniczne numeryczne adresy IP nie są dozwolone w Base URL", "لا يُسمح بعناوين IP الرقمية غير القياسية في Base URL", "Неканонічні числові IP-адреси в Base URL заборонені", "כתובות IP מספריות לא תקניות אסורות ב-Base URL", "Hos IP berangka bukan kanonik tidak dibenarkan dalam Base URL"))
	}
	if ip, ok := parseAIAssistIP(host); ok && isBlockedAIAssistIP(ip) {
		if ip4 := ip.To4(); ip4 != nil && ip4[0] == 169 && ip4[1] == 254 {
			return fmt.Errorf("%s", i18n.T20For(lang, "出于安全限制，禁止访问云元数据地址 (169.254.x.x)", "出於安全限制，禁止存取雲端中繼資料位址 (169.254.x.x)", "Access to cloud metadata range (169.254.x.x) is forbidden", "クラウドメタデータ範囲 (169.254.x.x) へのアクセスは禁止されています", "Bulut meta veri aralığına (169.254.x.x) erişim yasaktır", "Cấm truy cập dải địa chỉ siêu dữ liệu đám mây (169.254.x.x)", "보안상 클라우드 메타데이터 대역(169.254.x.x) 접근이 금지되어 있습니다", "O acesso à faixa de metadados de nuvem (169.254.x.x) é proibido", "Доступ к диапазону облачных метаданных (169.254.x.x) запрещён", "El acceso al rango de metadatos en la nube (169.254.x.x) está prohibido", "Der Zugriff auf den Cloud-Metadatenbereich (169.254.x.x) ist nicht zulässig", "L'accès à la plage de métadonnées cloud (169.254.x.x) est interdit", "Akses ke rentang metadata cloud (169.254.x.x) dilarang", "ไม่อนุญาตให้เข้าถึงช่วงเมตาดาต้าของคลาวด์ (169.254.x.x)", "L'accesso all'intervallo di metadati cloud (169.254.x.x) non è consentito", "Dostęp do zakresu metadanych chmury (169.254.x.x) jest zabroniony", "غير مسموح بالوصول إلى نطاق البيانات الوصفية السحابية (169.254.x.x)", "Доступ до діапазону хмарних метаданих (169.254.x.x) заборонено", "הגישה לטווח המטא-דאטה בענן (169.254.x.x) אסורה", "Akses ke julat metadata awan (169.254.x.x) dilarang"))
		}
		return fmt.Errorf("%s", i18n.T20For(lang, "出于安全限制，禁止访问链路本地或保留 IP 地址", "出於安全限制，禁止存取連結本地或保留 IP 位址", "Access to link-local or reserved IP addresses is forbidden", "リンクローカルまたは予約済み IP へのアクセスは禁止されています", "Bağlantı yerel veya ayrılmış IP adreslerine erişim yasaktır", "Cấm truy cập địa chỉ IP link-local hoặc địa chỉ dành riêng", "보안상 링크-로컬 또는 예약된 IP 주소 접근이 금지되어 있습니다", "O acesso a endereços IP link-local ou reservados é proibido", "Доступ к link-local и зарезервированным IP-адресам запрещён", "El acceso a direcciones IP link-local o reservadas está prohibido", "Der Zugriff auf Link-Local- oder reservierte IP-Adressen ist nicht zulässig", "L'accès aux adresses IP link-local ou réservées est interdit", "Akses ke alamat IP link-local atau cadangan dilarang", "ไม่อนุญาตให้เข้าถึงที่อยู่ IP แบบ link-local หรือ IP ที่สงวนไว้", "L'accesso agli indirizzi IP link-local o riservati non è consentito", "Dostęp do adresów IP link-local lub zarezerwowanych jest zabroniony", "غير مسموح بالوصول إلى عناوين IP المحلية للرابط أو المحجوزة", "Доступ до link-local або зарезервованих IP-адрес заборонено", "הגישה לכתובות IP מקומיות לקישור או שמורות אסורה", "Akses ke alamat IP pautan-setempat atau terpelihara dilarang"))
	}

	portNum := defaultPortForScheme(scheme)
	if portStr := u.Port(); portStr != "" {
		pn, perr := strconv.Atoi(portStr)
		if perr != nil || pn <= 0 || pn > 65535 {
			return fmt.Errorf("%s", i18n.T20For(lang, "Base URL 端口号无效", "Base URL 連接埠號無效", "Invalid port in Base URL", "Base URL のポート番号が無効です", "Base URL içinde geçersiz port", "Số cổng trong Base URL không hợp lệ", "Base URL의 포트 번호가 올바르지 않습니다", "Porta inválida na Base URL", "Некорректный порт в Base URL", "Puerto no válido en la URL base", "Ungültiger Port in der Base-URL", "Port invalide dans la Base URL", "Port tidak valid dalam Base URL", "หมายเลขพอร์ตใน Base URL ไม่ถูกต้อง", "Porta non valida nel Base URL", "Nieprawidłowy port w Base URL", "رقم المنفذ في Base URL غير صالح", "Неприпустимий порт у Base URL", "פורט לא תקין ב-Base URL", "Port tidak sah dalam Base URL"))
		}
		portNum = pn
	}

	if isLoopbackAIAssistHost(host) {
		if _, reqPortStr, splitErr := net.SplitHostPort(reqHost); splitErr == nil {
			if gwPort, perr := strconv.Atoi(reqPortStr); perr == nil && gwPort > 0 && portNum == gwPort {
				return fmt.Errorf("%s", i18n.T20For(lang, "出于安全限制，禁止指向网关自身端口", "出於安全限制，禁止指向閘道自身連接埠", "Pointing Base URL to the gateway's own port is forbidden", "ゲートウェイ自身のポートを Base URL に指定することはできません", "Base URL'nin ağ geçidinin kendi portuna yönlendirilmesi yasaktır", "Cấm trỏ Base URL tới chính cổng của gateway", "보안상 게이트웨이 자체 포트로 Base URL을 지정할 수 없습니다", "Não é permitido apontar a Base URL para a própria porta do gateway", "Запрещено указывать собственный порт шлюза в Base URL", "No se permite apuntar la URL base al propio puerto del gateway", "Die Base-URL darf nicht auf den eigenen Port des Gateways verweisen", "Il est interdit de diriger la Base URL vers le propre port de la passerelle", "Dilarang mengarahkan Base URL ke port gateway itu sendiri", "ไม่อนุญาตให้ชี้ Base URL ไปยังพอร์ตของ Gateway เอง", "Non è consentito puntare il Base URL alla porta del gateway stesso", "Kierowanie Base URL na własny port bramy Gateway jest zabronione", "غير مسموح بتوجيه Base URL إلى منفذ البوابة نفسه", "Заборонено спрямовувати Base URL на власний порт шлюзу", "אסור להפנות את ה-Base URL לפורט של השער עצמו", "Mengarahkan Base URL ke port get laluan sendiri adalah dilarang"))
			}
		}
		if p != nil && p.isGatewayListenPort(portNum) {
			return fmt.Errorf("%s", i18n.T20For(lang, "出于安全限制，禁止指向网关自身端口", "出於安全限制，禁止指向閘道自身連接埠", "Pointing Base URL to the gateway's own port is forbidden", "ゲートウェイ自身のポートを Base URL に指定することはできません", "Base URL'nin ağ geçidinin kendi portuna yönlendirilmesi yasaktır", "Cấm trỏ Base URL tới chính cổng của gateway", "보안상 게이트웨이 자체 포트로 Base URL을 지정할 수 없습니다", "Não é permitido apontar a Base URL para a própria porta do gateway", "Запрещено указывать собственный порт шлюза в Base URL", "No se permite apuntar la URL base al propio puerto del gateway", "Die Base-URL darf nicht auf den eigenen Port des Gateways verweisen", "Il est interdit de diriger la Base URL vers le propre port de la passerelle", "Dilarang mengarahkan Base URL ke port gateway itu sendiri", "ไม่อนุญาตให้ชี้ Base URL ไปยังพอร์ตของ Gateway เอง", "Non è consentito puntare il Base URL alla porta del gateway stesso", "Kierowanie Base URL na własny port bramy Gateway jest zabronione", "غير مسموح بتوجيه Base URL إلى منفذ البوابة نفسه", "Заборонено спрямовувати Base URL на власний порт шлюзу", "אסור להפנות את ה-Base URL לפורט של השער עצמו", "Mengarahkan Base URL ke port get laluan sendiri adalah dilarang"))
		}
		if p != nil && p.isProtectedLocalPort(portNum, reqHost) {
			return fmt.Errorf("%s", i18n.T20For(lang, "出于安全限制，禁止指向受保护的内部服务端口", "出於安全限制，禁止指向受保護的內部服務連接埠", "Pointing Base URL to a protected internal service port is forbidden", "保護された内部サービスポートを Base URL に指定することはできません", "Base URL'nin korunan bir dahili hizmet portuna yönlendirilmesi yasaktır", "Cấm trỏ Base URL tới cổng dịch vụ nội bộ được bảo vệ", "보안상 보호된 내부 서비스 포트로 Base URL을 지정할 수 없습니다", "Não é permitido apontar a Base URL para uma porta de serviço interno protegida", "Запрещено указывать защищённый порт внутренней службы в Base URL", "No se permite apuntar la URL base a un puerto de servicio interno protegido", "Die Base-URL darf nicht auf einen geschützten internen Dienst-Port verweisen", "Il est interdit de diriger la Base URL vers un port de service interne protégé", "Dilarang mengarahkan Base URL ke port layanan internal yang dilindungi", "ไม่อนุญาตให้ชี้ Base URL ไปยังพอร์ตบริการภายในที่ได้รับการปกป้อง", "Non è consentito puntare il Base URL a una porta di servizio interno protetta", "Kierowanie Base URL na chroniony port usługi wewnętrznej jest zabronione", "غير مسموح بتوجيه Base URL إلى منفذ خدمة داخلية محمية", "Заборонено спрямовувати Base URL на захищений порт внутрішньої служби", "אסור להפנות את ה-Base URL לפורט של שירות פנימי מוגן", "Mengarahkan Base URL ke port perkhidmatan dalaman terlindung adalah dilarang"))
		}
	}
	return nil
}

func resolveCustomProviderConfig(rawMode, secret, rawBaseURL, rawModelID string) (mode, apiKey, baseURL, modelID, displayName string, active bool) {
	mode = normalizeAIAssistEngineMode(rawMode)
	if mode == AIAssistEngineBuiltin {
		return AIAssistEngineBuiltin, "", "", "", "", false
	}
	apiKey = strings.TrimSpace(secret)
	baseURL = strings.TrimSpace(rawBaseURL)
	modelID = strings.TrimSpace(rawModelID)

	switch mode {
	case AIAssistEngineGemini:
		if baseURL == "" {
			baseURL = defaultBaseURLForAIAssistMode(mode)
		}
		if modelID == "" {
			modelID = "gemini-flash-lite-latest"
		}
		if apiKey == "" {
			return mode, "", baseURL, modelID, "Gemini API · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "Gemini API · " + modelID, true

	case AIAssistEngineOpenAI:
		if baseURL == "" {
			baseURL = defaultBaseURLForAIAssistMode(mode)
		}
		if modelID == "" {
			modelID = "gpt-6-luna"
		}
		if apiKey == "" && !isLocalhostEndpointURL(baseURL) {
			return mode, "", baseURL, modelID, "OpenAI · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "OpenAI · " + modelID, true

	case AIAssistEngineAnthropic:
		if baseURL == "" {
			baseURL = defaultBaseURLForAIAssistMode(mode)
		}
		if modelID == "" {
			modelID = "claude-haiku-5-5"
		}
		if apiKey == "" {
			return mode, "", baseURL, modelID, "Claude API · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "Claude API · " + modelID, true
	}

	return AIAssistEngineBuiltin, "", "", "", "", false
}

// activeCustomAIAssistConfig resolves any user-configured custom API provider/key/endpoint/model.
func (p *Proxy) activeCustomAIAssistConfig() (mode, apiKey, baseURL, modelID, displayName string, active bool) {
	if p == nil {
		return "", "", "", "", "", false
	}
	prefs, secret, _ := p.aiAssistPrefsWithSecret()
	return resolveCustomProviderConfig(prefs.EngineMode, secret, prefs.CustomBaseURL, prefs.CustomModel)
}

// activeCustomTranslationConfig resolves the effective Smart Translation API provider/key/endpoint/model.
// When TranslateEngineMode is empty ("inherit"), it transparently follows the primary AI Assist engine.
func (p *Proxy) activeCustomTranslationConfig() (mode, apiKey, baseURL, modelID, displayName string, active bool) {
	if p == nil {
		return "", "", "", "", "", false
	}
	prefs := p.AIAssistPrefs()
	trMode := normalizeTranslateEngineMode(prefs.TranslateEngineMode)
	if trMode == "" {
		return p.activeCustomAIAssistConfig()
	}
	if trMode == AIAssistEngineBuiltin {
		return AIAssistEngineBuiltin, "", "", "", "", false
	}
	secret := p.aiAssistPrefs.GetKeyForSlot(trMode, prefs.TranslateCustomBaseURL)
	if isMachineMode(trMode) {
		baseURL := machineBaseURL(trMode, prefs.TranslateCustomBaseURL, secret)
		if isOpenAIMTMode(trMode) {
			modelID := strings.TrimSpace(prefs.TranslateCustomModel)
			active := baseURL != "" && modelID != ""
			displayName := machineNames[trMode]
			if modelID != "" {
				displayName = fmt.Sprintf("%s · %s", displayName, modelID)
			}
			return trMode, secret, baseURL, modelID, displayName, active
		}
		active := (trMode != engineDeepL || secret != "") && (trMode != engineDeepLX || baseURL != "")
		if trMode == engineYoudao {
			_, _, active = parseYoudaoCredentials(secret)
		}
		return trMode, secret, baseURL, "", machineNames[trMode], active
	}
	return resolveCustomProviderConfig(trMode, secret, prefs.TranslateCustomBaseURL, prefs.TranslateCustomModel)
}

// prefersDirectMTTranslation reports whether the effective translation backend should use
// bare-text direct machine translation instead of JSON/rule chat prompts.
// Explicit `AIAssistPrefs.TranslationProtocol` ("direct_mt" / "minimal_prompt" / "chat_json")
// always takes precedence over built-in model-name heuristics.
func (p *Proxy) prefersDirectMTTranslation(targetLang string) bool {
	if p == nil {
		return false
	}
	mode, _, _, _, _, active := p.activeCustomTranslationConfig()
	if !active || (mode != AIAssistEngineOpenAI && mode != engineOpenAIMT) {
		return false
	}
	return p.translationSnapshot().effectiveOpenAIMTProtocol(targetLang) == translationProtocolDirectMT
}

// activeCustomNextPromptConfig delegates directly to the primary AI Assist engine.
func (p *Proxy) activeCustomNextPromptConfig() (mode, apiKey, baseURL, modelID, displayName string, active bool) {
	return p.activeCustomAIAssistConfig()
}

func (p *Proxy) resolveBuiltinAIAssistModel(ctx context.Context) AIAssistModelInfo {
	// Ensure liveModels has had a chance to populate if an upstream is active.
	if p != nil {
		port, _ := p.ActiveUpstream()
		if port > 0 {
			liveModels.mu.RLock()
			hasCatalog := len(liveModels.byID) > 0
			liveModels.mu.RUnlock()
			if !hasCatalog {
				rCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
				p.ensureLiveModels(rCtx)
				cancel()
			}
		}
	}

	primaryRejected := p != nil && p.builtinPrimaryRejected.Load()

	liveModels.mu.RLock()
	defer liveModels.mu.RUnlock()
	isUsable := func(id string, opt ModelOption) bool {
		if strings.TrimSpace(opt.Enum) == "" || isUnavailableModelTag(opt.Tag) || isRetiredEnum(opt.Enum) {
			return false
		}
		if liveModels.unavailableIDs[strings.ToLower(strings.TrimSpace(id))] {
			return false
		}
		return true
	}

	// 1. Always prefer genuine lightweight Flash/Flash-Lite models (checking internalByID first
	// because Antigravity marks utility Flash Lite models as isInternal=true).
	if len(liveModels.internalByID) > 0 || len(liveModels.byID) > 0 {
		for _, cand := range preferredBuiltinFlashModels {
			key := strings.ToLower(cand.ID)
			if primaryRejected && cand.Enum == preferredAIAssistModels[0].Enum {
				continue
			}
			for _, tbl := range []map[string]ModelOption{liveModels.internalByID, liveModels.byID} {
				if opt, ok := tbl[key]; ok && isUsable(opt.ID, opt) {
					name := strings.TrimSpace(opt.Name)
					if name == "" {
						name = cand.Name
					}
					return AIAssistModelInfo{ID: opt.ID, Enum: opt.Enum, Name: name}
				}
			}
		}
		// 2. Secondary dynamic scan across BOTH internal and public catalogs for any flash-lite model.
		for _, tbl := range []map[string]ModelOption{liveModels.internalByID, liveModels.byID} {
			for _, opt := range tbl {
				if opt.Provider != "gemini" || !isUsable(opt.ID, opt) {
					continue
				}
				if primaryRejected && opt.Enum == preferredAIAssistModels[0].Enum {
					continue
				}
				lower := strings.ToLower(opt.ID)
				if strings.Contains(lower, "flash-lite") && !strings.Contains(lower, "tab_") && !strings.Contains(lower, "image") {
					name := strings.TrimSpace(opt.Name)
					if name == "" {
						name = opt.ID
					}
					return AIAssistModelInfo{ID: opt.ID, Enum: opt.Enum, Name: name}
				}
			}
		}
	}

	// 3. Keep the built-in Flash Lite enum (MODEL_PLACEHOLDER_M198) unless upstream explicitly
	// rejected it — never silently upgrade to Gemini 4 Hydrogen just because Hydrogen is in the
	// user's chat picker while Flash Lite is hidden/internal.
	if !primaryRejected {
		return preferredAIAssistModels[0]
	}

	// 4. Only after primary Flash Lite was explicitly rejected by upstream, pick the lightest
	// available non-unavailable fallback from the catalog.
	for _, cand := range preferredAIAssistModels[1:] {
		key := strings.ToLower(cand.ID)
		if opt, ok := liveModels.byID[key]; ok && isUsable(opt.ID, opt) {
			name := strings.TrimSpace(opt.Name)
			if name == "" {
				name = cand.Name
			}
			return AIAssistModelInfo{ID: opt.ID, Enum: opt.Enum, Name: name}
		}
	}
	return preferredAIAssistFallbackModels[0]
}

// ResolveAIAssistModel selects the custom model if a custom API Key is active, otherwise the lightest
// live Flash model available from GetAvailableModels.
func (p *Proxy) ResolveAIAssistModel(ctx context.Context) AIAssistModelInfo {
	if mode, _, _, modelID, displayName, active := p.activeCustomAIAssistConfig(); active {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_" + strings.ToUpper(mode),
			Name: displayName,
		}
	} else if mode != "" && mode != AIAssistEngineBuiltin {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_UNCONFIGURED",
			Name: displayName,
		}
	}
	return p.resolveBuiltinAIAssistModel(ctx)
}

// ResolveTranslationModel resolves the model used for Smart Translation (follows primary AI Assist engine by default).
func (p *Proxy) ResolveTranslationModel(ctx context.Context) AIAssistModelInfo {
	if p == nil {
		return preferredAIAssistModels[0]
	}
	prefs := p.AIAssistPrefs()
	trMode := normalizeTranslateEngineMode(prefs.TranslateEngineMode)
	if trMode == "" {
		return p.ResolveAIAssistModel(ctx)
	}
	if trMode == AIAssistEngineBuiltin {
		return p.resolveBuiltinAIAssistModel(ctx)
	}
	if isMachineMode(trMode) {
		if isOpenAIMTMode(trMode) {
			modelID := strings.TrimSpace(prefs.TranslateCustomModel)
			name := machineNames[trMode]
			if modelID != "" {
				name = fmt.Sprintf("%s · %s", name, modelID)
			}
			return AIAssistModelInfo{ID: modelID, Enum: "CUSTOM_API_OPENAI_MT", Name: name}
		}
		return AIAssistModelInfo{Name: machineNames[trMode]}
	}
	if mode, _, _, modelID, displayName, active := p.activeCustomTranslationConfig(); active {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_" + strings.ToUpper(mode),
			Name: displayName,
		}
	} else if mode != "" && mode != AIAssistEngineBuiltin {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_UNCONFIGURED",
			Name: displayName,
		}
	}
	return p.resolveBuiltinAIAssistModel(ctx)
}

// ResolveNextPromptModel resolves the model used for Next-Prompt suggestions (directly uses primary AI Assist engine).
func (p *Proxy) ResolveNextPromptModel(ctx context.Context) AIAssistModelInfo {
	if p == nil {
		return preferredAIAssistModels[0]
	}
	return p.ResolveAIAssistModel(ctx)
}

func (p *Proxy) resolveBuiltinFallbackModel(excludeEnum string) *AIAssistModelInfo {
	liveModels.mu.RLock()
	defer liveModels.mu.RUnlock()
	if len(liveModels.byID) > 0 {
		for _, cand := range preferredAIAssistFallbackModels {
			if cand.Enum == excludeEnum {
				continue
			}
			key := strings.ToLower(cand.ID)
			if liveModels.unavailableIDs[key] {
				continue
			}
			if opt, ok := liveModels.byID[key]; ok && strings.TrimSpace(opt.Enum) != "" {
				if isUnavailableModelTag(opt.Tag) || opt.Enum == excludeEnum {
					continue
				}
				name := strings.TrimSpace(opt.Name)
				if name == "" {
					name = cand.Name
				}
				return &AIAssistModelInfo{
					ID:   opt.ID,
					Enum: opt.Enum,
					Name: name,
				}
			}
		}
	}
	for _, cand := range preferredAIAssistFallbackModels {
		if cand.Enum != excludeEnum {
			cp := cand
			return &cp
		}
	}
	return nil
}

// ResolveAIAssistFallbackModel picks a stronger non-Lite model (distinct from excludeEnum) for
// automatic retry when the primary Flash Lite model echoes untranslated input or outputs bad JSON.
func (p *Proxy) ResolveAIAssistFallbackModel(ctx context.Context, excludeEnum string) *AIAssistModelInfo {
	if strings.HasPrefix(excludeEnum, "CUSTOM_API") {
		return nil
	}
	if mode, _, _, _, _, _ := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		return nil
	}
	return p.resolveBuiltinFallbackModel(excludeEnum)
}

// ResolveTranslationFallbackModel picks a stronger builtin non-Lite fallback model when Smart Translation
// is executing via Antigravity Built-in (either inherited or explicitly selected).
func (p *Proxy) ResolveTranslationFallbackModel(ctx context.Context, excludeEnum string) *AIAssistModelInfo {
	if strings.HasPrefix(excludeEnum, "CUSTOM_API") {
		return nil
	}
	if mode, _, _, _, _, _ := p.activeCustomTranslationConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		return nil
	}
	return p.resolveBuiltinFallbackModel(excludeEnum)
}

func (p *Proxy) isBuiltinAIAssistCompatible() bool {
	if p == nil {
		return false
	}
	c := p.currentCompatibility(nil)
	if c == nil || !c.Checked {
		return true
	}
	for _, u := range c.Unavailable {
		if u == "ai_assist" {
			return false
		}
	}
	return true
}

// IsAIAssistAvailable reports whether AI Assist can execute model calls (either via a configured
// custom API Key or the connected language_server's GetModelResponse RPC).
func (p *Proxy) IsAIAssistAvailable() bool {
	if p == nil {
		return false
	}
	if mode, _, _, _, _, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		return active
	}
	return p.isBuiltinAIAssistCompatible()
}

// IsTranslationAvailable reports whether Smart Translation can execute model calls
// (following the primary AI Assist engine by default, or via its own override engine).
func (p *Proxy) IsTranslationAvailable() bool {
	if p == nil {
		return false
	}
	trMode := normalizeTranslateEngineMode(p.AIAssistPrefs().TranslateEngineMode)
	if trMode == "" {
		return p.IsAIAssistAvailable()
	}
	if trMode == AIAssistEngineBuiltin {
		return p.isBuiltinAIAssistCompatible()
	}
	_, _, _, _, _, active := p.activeCustomTranslationConfig()
	return active
}

// isTranslationOnlyModelID reports whether modelID belongs to a dedicated machine-translation
// model family (e.g. Tencent HY-MT, Qwen-MT, OPUS-MT, NLLB, M2M100, TranslateGemma) that cannot
// follow general instruction prompts like next-prompt prediction.
func isTranslationOnlyModelID(modelID string) bool {
	m := strings.ToLower(strings.TrimSpace(modelID))
	if m == "" {
		return false
	}
	if idx := strings.LastIndexByte(m, '/'); idx >= 0 && idx+1 < len(m) {
		m = m[idx+1:]
	}
	return strings.HasPrefix(m, "hy-mt") ||
		strings.HasPrefix(m, "hunyuan-mt") ||
		strings.HasPrefix(m, "qwen-mt") ||
		strings.HasPrefix(m, "qwen3-mt") ||
		strings.HasPrefix(m, "opus-mt") ||
		strings.HasPrefix(m, "nllb-") ||
		strings.HasPrefix(m, "nllb:") ||
		m == "nllb" ||
		strings.HasPrefix(m, "m2m100") ||
		strings.HasPrefix(m, "translategemma")
}

// isNextPromptEngineTranslationOnly reports whether the primary AI Assist engine configured for
// Next-Prompt prediction is a dedicated machine-translation endpoint/model.
func (p *Proxy) isNextPromptEngineTranslationOnly() bool {
	if p == nil {
		return false
	}
	mode, _, _, modelID, _, active := p.activeCustomNextPromptConfig()
	if !active || mode == "" || mode == AIAssistEngineBuiltin {
		return false
	}
	if isMachineMode(mode) {
		return true
	}
	return isTranslationOnlyModelID(modelID)
}

// IsNextPromptAvailable reports whether Next-Prompt suggestions can execute model calls (uses primary AI Assist engine).
func (p *Proxy) IsNextPromptAvailable() bool {
	if !p.IsAIAssistAvailable() {
		return false
	}
	return !p.isNextPromptEngineTranslationOnly()
}

// TestAIAssistConnection sends a minimal verification prompt through the currently selected engine.
func (p *Proxy) TestAIAssistConnection(ctx context.Context) (string, AIAssistModelInfo, error) {
	return p.TestAIAssistConnectionForLang(ctx, "", i18n.LangZh)
}

func (p *Proxy) TestAIAssistConnectionForLang(ctx context.Context, reqHost string, lang string) (string, AIAssistModelInfo, error) {
	if mode, _, baseURL, _, displayName, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		if err := p.validateAIAssistBaseURL(baseURL, reqHost, lang); err != nil {
			return "", AIAssistModelInfo{Name: displayName}, err
		}
		if !active {
			return "", AIAssistModelInfo{Name: displayName}, fmt.Errorf("%s", i18n.T20For(lang, "该域名尚未保存 API Key，请先填写有效的 API Key", "此網域尚未儲存 API Key，請先填寫有效的 API Key", "No saved API key for this host. Please enter a valid API key", "このホストの API Key が未保存です。有効な API Key を入力してください", "Bu ana bilgisayar için kayıtlı API Key yok. Lütfen geçerli bir API Key girin", "Chưa lưu API Key cho máy chủ này. Vui lòng nhập API Key hợp lệ", "이 호스트에 저장된 API 키가 없습니다. 유효한 API 키를 입력하세요", "Nenhuma chave de API salva para este host. Informe uma chave de API válida", "Для этого хоста нет сохранённого API-ключа. Введите действительный API-ключ", "No hay ninguna clave de API guardada para este host. Ingresa una clave de API válida", "Für diesen Host ist kein API-Schlüssel gespeichert. Bitte gib einen gültigen API-Schlüssel ein", "Aucune clé API enregistrée pour cet hôte. Veuillez saisir une clé API valide", "Belum ada API Key tersimpan untuk host ini. Masukkan API Key yang valid", "ยังไม่มี API Key ที่บันทึกไว้สำหรับโฮสต์นี้ กรุณากรอก API Key ที่ถูกต้อง", "Nessuna chiave API salvata per questo host. Inserisci una chiave API valida", "Brak zapisanego klucza API dla tego hosta. Podaj prawidłowy klucz API", "لا يوجد API Key محفوظ لهذا المضيف. يرجى إدخال API Key صالح", "Для цього хоста немає збереженого API Key. Введіть дійсний API Key", "אין מפתח API שמור עבור מארח זה. יש להזין מפתח API תקין", "Tiada kunci API disimpan untuk hos ini. Sila masukkan kunci API yang sah"))
		}
	}
	return p.CallLSModelResponse(withAIAssistBypassRateLimit(ctx), "Reply with the single word OK.", nil)
}

func (p *Proxy) TestTranslationConnectionForLang(ctx context.Context, reqHost string, lang string) (string, AIAssistModelInfo, error) {
	if p == nil {
		return "", preferredAIAssistModels[0], fmt.Errorf("proxy is nil")
	}
	snap := p.translationSnapshot()
	fallbackTarget := "zh-Hans"
	if trimmedLang := strings.TrimSpace(lang); trimmedLang != "" && !isEnglishLangTag(trimmedLang) {
		if normLang, _ := normalizeTitleTargetLang(trimmedLang, ""); normLang != "" && !isEnglishLangTag(normLang) {
			checkMode := snap.mode
			if !isMachineMode(checkMode) {
				checkMode = engineOpenAIMT
			}
			if _, mErr := machineLanguage(checkMode, normLang); mErr == nil {
				fallbackTarget = normLang
			}
		}
	}
	target, _, ok := resolveLiveTranslateTargetLang(AIAssistPrefs{TitleTranslateLang: snap.lang}, fallbackTarget)
	if !ok {
		target = fallbackTarget
	}
	if snap.UsesMachineRoute(target) {
		routed := snap.machineRouteSnapshot(target)
		info := AIAssistModelInfo{ID: routed.model, Name: machineNames[routed.mode]}
		if isYoudaoMode(routed.mode) {
			info.Name = youdaoLocalizedName(lang)
		} else if isOpenAIMTMode(routed.mode) {
			name := openAIMTLocalizedName(lang)
			if strings.TrimSpace(routed.model) != "" {
				name = fmt.Sprintf("%s · %s", name, strings.TrimSpace(routed.model))
			}
			info.Name = name
		}
		base := machineBaseURL(routed.mode, routed.base, routed.key)
		if routed.mode == engineDeepLX && base == "" {
			return "", info, errors.New(deepLXRequiresBaseURLError(lang))
		}
		if routed.mode == engineDeepL && routed.key == "" {
			return "", info, errors.New(deepLRequiresAPIKeyError(lang))
		}
		if routed.mode == engineYoudao {
			if _, _, ok := parseYoudaoCredentials(routed.key); !ok {
				return "", info, errors.New(youdaoRequiresCredentialsError(lang))
			}
		}
		if routed.mode == engineOpenAIMT && base == "" {
			return "", info, errors.New(openAIMTRequiresBaseURLError(lang))
		}
		if routed.mode == engineOpenAIMT && strings.TrimSpace(routed.model) == "" {
			return "", info, errors.New(openAIMTRequiresModelIDError(lang))
		}
		if err := p.validateAIAssistBaseURL(base, reqHost, lang); err != nil {
			return "", info, err
		}
		if !snap.IsMachine() {
			if _, _, _, _, displayName, active := p.activeCustomTranslationConfig(); !active {
				return "", AIAssistModelInfo{Name: displayName}, fmt.Errorf("%s", i18n.T20For(lang, "该域名尚未保存 API Key，请先填写有效的 API Key", "此網域尚未儲存 API Key，請先填寫有效的 API Key", "No saved API key for this host. Please enter a valid API key", "このホストの API Key が未保存です。有効な API Key を入力してください", "Bu alan adı için kayıtlı API anahtarı yok. Lütfen geçerli bir API anahtarı girin", "Chưa lưu API Key cho máy chủ này. Vui lòng nhập API Key hợp lệ", "이 호스트에 저장된 API 키가 없습니다. 유효한 API 키를 입력하세요", "Nenhuma chave de API salva para este host. Informe uma chave de API válida", "Для этого хоста нет сохранённого API-ключа. Введите действительный API-ключ", "No hay ninguna clave de API guardada para este host. Ingresa una clave de API válida", "Für diesen Host ist kein API-Schlüssel gespeichert. Bitte gib einen gültigen API-Schlüssel ein", "Aucune clé API enregistrée pour cet hôte. Veuillez saisir une clé API valide", "Belum ada API Key tersimpan untuk host ini. Masukkan API Key yang valid", "ยังไม่มี API Key ที่บันทึกไว้สำหรับโฮสต์นี้ กรุณากรอก API Key ที่ถูกต้อง", "Nessuna chiave API salvata per questo host. Inserisci una chiave API valida", "Brak zapisanego klucza API dla tego hosta. Podaj prawidłowy klucz API", "لا يوجد API Key محفوظ لهذا المضيف. يرجى إدخال API Key صالح", "Для цього хоста немає збереженого API Key. Введіть дійсний API Key", "אין מפתח API שמור עבור מארח זה. יש להזין מפתח API תקין", "Tiada kunci API disimpan untuk hos ini. Sila masukkan kunci API yang sah"))
			}
		}
		results, err := p.translateMachine(withAIAssistBypassRateLimit(ctx), routed, target, []string{"Hello world"})
		if err == nil && results[0] == "" {
			err = errors.New(noTranslationReturnedError(lang))
		}
		return results[0], info, err
	}
	trMode := normalizeTranslateEngineMode(p.AIAssistPrefs().TranslateEngineMode)
	if trMode == "" {
		return p.TestAIAssistConnectionForLang(ctx, reqHost, lang)
	}
	if trMode == AIAssistEngineBuiltin {
		return p.callBuiltinLSModelResponse(withAIAssistBypassRateLimit(ctx), "Reply with the single word OK.", nil)
	}
	if mode, _, baseURL, _, displayName, active := p.activeCustomTranslationConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		if err := p.validateAIAssistBaseURL(baseURL, reqHost, lang); err != nil {
			return "", AIAssistModelInfo{Name: displayName}, err
		}
		if !active {
			return "", AIAssistModelInfo{Name: displayName}, fmt.Errorf("%s", i18n.T20For(lang, "该域名尚未保存 API Key，请先填写有效的 API Key", "此網域尚未儲存 API Key，請先填寫有效的 API Key", "No saved API key for this host. Please enter a valid API key", "このホストの API Key が未保存です。有効な API Key を入力してください", "Bu alan adı için kayıtlı API anahtarı yok. Lütfen geçerli bir API anahtarı girin", "Chưa lưu API Key cho máy chủ này. Vui lòng nhập API Key hợp lệ", "이 호스트에 저장된 API 키가 없습니다. 유효한 API 키를 입력하세요", "Nenhuma chave de API salva para este host. Informe uma chave de API válida", "Для этого хоста нет сохранённого API-ключа. Введите действительный API-ключ", "No hay ninguna clave de API guardada para este host. Ingresa una clave de API válida", "Für diesen Host ist kein API-Schlüssel gespeichert. Bitte gib einen gültigen API-Schlüssel ein", "Aucune clé API enregistrée pour cet hôte. Veuillez saisir une clé API valide", "Belum ada API Key tersimpan untuk host ini. Masukkan API Key yang valid", "ยังไม่มี API Key ที่บันทึกไว้สำหรับโฮสต์นี้ กรุณากรอก API Key ที่ถูกต้อง", "Nessuna chiave API salvata per questo host. Inserisci una chiave API valida", "Brak zapisanego klucza API dla tego hosta. Podaj prawidłowy klucz API", "لا يوجد API Key محفوظ لهذا المضيف. يرجى إدخال API Key صالح", "Для цього хоста немає збереженого API Key. Введіть дійсний API Key", "אין מפתח API שמור עבור מארח זה. יש להזין מפתח API תקין", "Tiada kunci API disimpan untuk hos ini. Sila masukkan kunci API yang sah"))
		}
	}
	return p.CallTranslationModelResponse(withAIAssistBypassRateLimit(ctx), "Reply with the single word OK.", nil)
}

func (p *Proxy) TestNextPromptConnectionForLang(ctx context.Context, reqHost string, lang string) (string, AIAssistModelInfo, error) {
	return p.TestAIAssistConnectionForLang(ctx, reqHost, lang)
}

func (p *Proxy) checkAIAssistRateLimit(ctx context.Context) error {
	if p == nil || isAIAssistBypassRateLimit(ctx) {
		return nil
	}
	if p.lsModelResponseHook != nil && !p.aiAssistRateGuard.enforceOnHook {
		return nil
	}
	if !p.aiAssistRateGuard.allow(time.Now()) {
		return ErrAIAssistRateLimited
	}
	return nil
}

func (p *Proxy) callBuiltinLSModelResponse(ctx context.Context, prompt string, modelOverride *AIAssistModelInfo) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}
	model := preferredAIAssistModels[0]
	if modelOverride != nil && strings.TrimSpace(modelOverride.Enum) != "" {
		model = *modelOverride
	} else {
		model = p.resolveBuiltinAIAssistModel(ctx)
	}

	if err := p.checkAIAssistRateLimit(ctx); err != nil {
		return "", model, err
	}

	if p != nil && p.lsModelResponseHook != nil {
		text, err := p.lsModelResponseHook(ctx, prompt, model.Enum)
		return strings.TrimSpace(text), model, err
	}

	if p == nil {
		return "", model, fmt.Errorf("proxy is nil")
	}

	select {
	case lsModelResponseSem <- struct{}{}:
		defer func() { <-lsModelResponseSem }()
	case <-ctx.Done():
		return "", model, ctx.Err()
	}

	reqBody := map[string]interface{}{
		"prompt": prompt,
		"model":  model.Enum,
	}
	// Antigravity 2.38.0+ added thinkingLevel (MINIMAL) alongside StreamModelResponse;
	// request MINIMAL thinking for lightweight stateless AI Assist calls to cut latency & quota.
	_, supportsV238ModelResp := p.hasUpstreamLSRPC("StreamModelResponse")
	if supportsV238ModelResp {
		reqBody["thinkingLevel"] = "GET_MODEL_RESPONSE_THINKING_LEVEL_MINIMAL"
	}
	rawResp, status, err := p.callUpstreamRPCLong(ctx, "GetModelResponse", reqBody)
	if err == nil && status == http.StatusBadRequest && supportsV238ModelResp {
		delete(reqBody, "thinkingLevel")
		rawResp, status, err = p.callUpstreamRPCLong(ctx, "GetModelResponse", reqBody)
	}
	if err != nil {
		return "", model, err
	}
	// If upstream explicitly rejects the default internal Flash Lite enum (e.g. account/version
	// doesn't expose M198), remember the rejection for this upstream session and retry once with
	// the next available built-in model so translation keeps working seamlessly.
	if modelOverride == nil && model.Enum == preferredAIAssistModels[0].Enum &&
		(status == http.StatusBadRequest || status == http.StatusNotFound || status == http.StatusForbidden || status == http.StatusUnprocessableEntity) {
		p.builtinPrimaryRejected.Store(true)
		if fb := p.ResolveAIAssistFallbackModel(ctx, model.Enum); fb != nil {
			reqBody["model"] = fb.Enum
			if supportsV238ModelResp {
				reqBody["thinkingLevel"] = "GET_MODEL_RESPONSE_THINKING_LEVEL_MINIMAL"
			}
			fbRaw, fbStatus, fbErr := p.callUpstreamRPCLong(ctx, "GetModelResponse", reqBody)
			if fbErr == nil && fbStatus == http.StatusBadRequest && supportsV238ModelResp {
				delete(reqBody, "thinkingLevel")
				fbRaw, fbStatus, fbErr = p.callUpstreamRPCLong(ctx, "GetModelResponse", reqBody)
			}
			if fbErr == nil && fbStatus == http.StatusOK {
				model = *fb
				rawResp = fbRaw
				status = fbStatus
			}
		}
	}
	if status != http.StatusOK {
		return "", model, fmt.Errorf("GetModelResponse HTTP %d: %s", status, strings.TrimSpace(string(rawResp)))
	}

	var parsed struct {
		Response    string `json:"response"`
		ServedModel string `json:"servedModel"`
	}
	if err := json.Unmarshal(rawResp, &parsed); err != nil {
		return "", model, fmt.Errorf("parse GetModelResponse: %w", err)
	}
	if sm := strings.TrimSpace(parsed.ServedModel); sm != "" {
		model.ServedModel = sm
	}
	return strings.TrimSpace(parsed.Response), model, nil
}

// CallLSModelResponseStream streams deltas via Antigravity 2.38.0+ StreamModelResponse when available,
// falling back seamlessly to CallLSModelResponse on older versions or custom API Assist engines.
func (p *Proxy) CallLSModelResponseStream(
	ctx context.Context,
	prompt string,
	modelOverride *AIAssistModelInfo,
	onDelta func(textDelta, thinkingDelta string),
) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}

	// Custom API engines and test hooks use the non-streaming path and emit one delta.
	if p == nil || p.lsModelResponseHook != nil {
		text, info, err := p.CallLSModelResponse(ctx, prompt, modelOverride)
		if err == nil && text != "" && onDelta != nil {
			onDelta(text, "")
		}
		return text, info, err
	}
	if mode, _, _, _, _, _ := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		text, info, err := p.CallLSModelResponse(ctx, prompt, modelOverride)
		if err == nil && text != "" && onDelta != nil {
			onDelta(text, "")
		}
		return text, info, err
	}
	if known, present := p.hasUpstreamLSRPC("StreamModelResponse"); known && !present {
		text, info, err := p.CallLSModelResponse(ctx, prompt, modelOverride)
		if err == nil && text != "" && onDelta != nil {
			onDelta(text, "")
		}
		return text, info, err
	}

	port, token := p.ActiveUpstream()
	if port <= 0 {
		return "", preferredAIAssistModels[0], fmt.Errorf("no active Antigravity upstream")
	}
	model := preferredAIAssistModels[0]
	if modelOverride != nil && strings.TrimSpace(modelOverride.Enum) != "" {
		model = *modelOverride
	} else {
		model = p.resolveBuiltinAIAssistModel(ctx)
	}

	if err := p.checkAIAssistRateLimit(ctx); err != nil {
		return "", model, err
	}

	var (
		fullText             strings.Builder
		fallbackToUnary      bool
		fallbackModelRetried *AIAssistModelInfo
	)
	streamErr := func() error {
		select {
		case lsModelResponseSem <- struct{}{}:
			defer func() { <-lsModelResponseSem }()
		case <-ctx.Done():
			return ctx.Err()
		}

		payloadBytes, err := json.Marshal(map[string]interface{}{
			"prompt":        prompt,
			"model":         model.Enum,
			"thinkingLevel": "GET_MODEL_RESPONSE_THINKING_LEVEL_MINIMAL",
		})
		if err != nil {
			return err
		}

		// Frame as a Connect streaming request envelope (1-byte flags + 4-byte big-endian length + JSON).
		framed := make([]byte, 5+len(payloadBytes))
		framed[0] = 0
		binary.BigEndian.PutUint32(framed[1:5], uint32(len(payloadBytes)))
		copy(framed[5:], payloadBytes)

		streamURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/StreamModelResponse")
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, streamURL, bytes.NewReader(framed))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/connect+json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
			req.Header.Set("x-antigravity-csrf-token", token)
		}

		client := p.longClient
		if client == nil {
			client = p.upstreamClient()
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotImplemented {
			drainResponseBody(resp.Body)
			fallbackToUnary = true
			return nil
		}
		if resp.StatusCode != http.StatusOK {
			errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			if modelOverride == nil && model.Enum == preferredAIAssistModels[0].Enum &&
				(resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnprocessableEntity) {
				p.builtinPrimaryRejected.Store(true)
				if fb := p.ResolveAIAssistFallbackModel(ctx, model.Enum); fb != nil {
					fallbackModelRetried = fb
					fallbackToUnary = true
					return nil
				}
			}
			return fmt.Errorf("StreamModelResponse HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
		}

		var hdr [5]byte
		for {
			_, rerr := io.ReadFull(resp.Body, hdr[:])
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return fmt.Errorf("read StreamModelResponse header: %w", rerr)
			}
			flags := hdr[0]
			frameLen := binary.BigEndian.Uint32(hdr[1:5])
			if frameLen > 16*1024*1024 {
				return fmt.Errorf("StreamModelResponse frame too large: %d", frameLen)
			}
			frame := make([]byte, frameLen)
			if frameLen > 0 {
				if _, rerr := io.ReadFull(resp.Body, frame); rerr != nil {
					return fmt.Errorf("read StreamModelResponse frame: %w", rerr)
				}
			}
			if flags&0x02 != 0 {
				// End-of-stream envelope; surface Connect error if present.
				var eos struct {
					Error *struct {
						Code    string `json:"code"`
						Message string `json:"message"`
					} `json:"error"`
				}
				if json.Unmarshal(frame, &eos) == nil && eos.Error != nil && (eos.Error.Message != "" || eos.Error.Code != "") {
					return fmt.Errorf("StreamModelResponse error (%s): %s", eos.Error.Code, eos.Error.Message)
				}
				break
			}
			var chunk struct {
				DeltaText     string `json:"deltaText"`
				DeltaThinking string `json:"deltaThinking"`
			}
			if json.Unmarshal(frame, &chunk) == nil {
				if chunk.DeltaText != "" {
					fullText.WriteString(chunk.DeltaText)
				}
				if (chunk.DeltaText != "" || chunk.DeltaThinking != "") && onDelta != nil {
					onDelta(chunk.DeltaText, chunk.DeltaThinking)
				}
			}
		}
		return nil
	}()
	if fallbackToUnary {
		// Older language_server without StreamModelResponse or rejected default model:
		// fall back transparently after releasing semaphore without double-counting rate limits.
		targetModel := &model
		if fallbackModelRetried != nil {
			targetModel = fallbackModelRetried
		}
		text, info, ferr := p.callBuiltinLSModelResponse(withAIAssistBypassRateLimit(ctx), prompt, targetModel)
		if ferr == nil && text != "" && onDelta != nil {
			onDelta(text, "")
		}
		return text, info, ferr
	}
	return strings.TrimSpace(fullText.String()), model, streamErr
}

// CallLSModelResponse invokes either the configured custom AI Assist API (Gemini / OpenAI-compatible /
// Anthropic) or the local Antigravity language_server's stateless GetModelResponse RPC.
func (p *Proxy) CallLSModelResponse(ctx context.Context, prompt string, modelOverride *AIAssistModelInfo) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}

	if p != nil {
		if mode, apiKey, baseURL, modelID, displayName, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
			customInfo := AIAssistModelInfo{
				ID:   modelID,
				Enum: "CUSTOM_API_" + strings.ToUpper(mode),
				Name: displayName,
			}
			if !active {
				return "", customInfo, fmt.Errorf("custom AI Assist API key is not configured")
			}
			if err := p.validateAIAssistBaseURL(baseURL, "", i18n.LangEn); err != nil {
				return "", customInfo, err
			}
			if err := p.checkAIAssistRateLimit(ctx); err != nil {
				return "", customInfo, err
			}
			select {
			case customAIAssistSem <- struct{}{}:
				defer func() { <-customAIAssistSem }()
			case <-ctx.Done():
				return "", customInfo, ctx.Err()
			}
			reply, usage, err := callCustomAIAssistEndpointWithUsage(ctx, p.aiAssistHTTPClient(), mode, apiKey, baseURL, modelID, prompt)
			customInfo.Usage = usage
			if err != nil {
				return "", customInfo, fmt.Errorf("%s", redactCustomAIAssistError(err, apiKey))
			}
			return strings.TrimSpace(reply), customInfo, nil
		}
	}

	return p.callBuiltinLSModelResponse(ctx, prompt, modelOverride)
}

// CallTranslationModelResponse invokes the Smart Translation model channel (which follows the
// primary AI Assist engine by default, or uses an explicit Antigravity built-in / custom API override).
func (p *Proxy) CallTranslationModelResponse(ctx context.Context, prompt string, modelOverride *AIAssistModelInfo) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}
	if p == nil {
		return "", preferredAIAssistModels[0], fmt.Errorf("proxy is nil")
	}
	trMode := normalizeTranslateEngineMode(p.AIAssistPrefs().TranslateEngineMode)
	if trMode == "" {
		return p.CallLSModelResponse(ctx, prompt, modelOverride)
	}
	if trMode == AIAssistEngineBuiltin {
		return p.callBuiltinLSModelResponse(ctx, prompt, modelOverride)
	}
	if isMachineMode(trMode) {
		return "", AIAssistModelInfo{Name: machineNames[trMode]}, errMachineLLM
	}
	mode, apiKey, baseURL, modelID, displayName, active := p.activeCustomTranslationConfig()
	customInfo := AIAssistModelInfo{
		ID:   modelID,
		Enum: "CUSTOM_API_" + strings.ToUpper(mode),
		Name: displayName,
	}
	if !active {
		return "", customInfo, fmt.Errorf("custom Smart Translation API key is not configured")
	}
	if err := p.validateAIAssistBaseURL(baseURL, "", i18n.LangEn); err != nil {
		return "", customInfo, err
	}
	if err := p.checkAIAssistRateLimit(ctx); err != nil {
		return "", customInfo, err
	}
	select {
	case customAIAssistSem <- struct{}{}:
		defer func() { <-customAIAssistSem }()
	case <-ctx.Done():
		return "", customInfo, ctx.Err()
	}
	reply, usage, err := callCustomAIAssistEndpointWithUsage(ctx, p.aiAssistHTTPClient(), mode, apiKey, baseURL, modelID, prompt)
	customInfo.Usage = usage
	if err != nil {
		return "", customInfo, fmt.Errorf("%s", redactCustomAIAssistError(err, apiKey))
	}
	return strings.TrimSpace(reply), customInfo, nil
}

// CallNextPromptModelResponse invokes the primary AI Assist engine for Next-Prompt suggestions.
func (p *Proxy) CallNextPromptModelResponse(ctx context.Context, prompt string) (string, AIAssistModelInfo, error) {
	return p.CallLSModelResponse(ctx, prompt, nil)
}

func resolveGeminiGenerateURL(baseURL, modelID string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://generativelanguage.googleapis.com"
	}
	cleanModel := strings.TrimPrefix(strings.TrimSpace(modelID), "models/")
	if strings.HasSuffix(trimmed, "/v1beta") || strings.HasSuffix(trimmed, "/v1") {
		return fmt.Sprintf("%s/models/%s:generateContent", trimmed, url.PathEscape(cleanModel))
	}
	return fmt.Sprintf("%s/v1beta/models/%s:generateContent", trimmed, url.PathEscape(cleanModel))
}

func resolveOpenAIChatCompletionsURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://api.openai.com/v1"
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/chat/completions") {
		return trimmed
	}
	// Providers like /v1, /v4 (Zhipu), /compatible-mode/v1 (DashScope), /api/paas/v4, /openai
	if trailingVersionRe.MatchString(lower) || strings.HasSuffix(lower, "/openai") {
		return trimmed + "/chat/completions"
	}
	return trimmed + "/v1/chat/completions"
}

func resolveAnthropicMessagesURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://api.anthropic.com"
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/messages") {
		return trimmed
	}
	if strings.HasSuffix(lower, "/v1") {
		return trimmed + "/messages"
	}
	return trimmed + "/v1/messages"
}

// extractUpstreamJSONErrorMessage unwraps common JSON error envelopes returned by
// OpenAI-compatible, Google Gemini, Anthropic, DeepL, and self-hosted gateways BEFORE
// truncation so pretty-printed JSON or long metadata arrays never crowd out the real message.
func extractUpstreamJSONErrorMessage(raw []byte) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) < 2 || trimmed[0] != '{' {
		return ""
	}
	var env struct {
		Error   interface{} `json:"error"`
		Message string      `json:"message"`
		Msg     string      `json:"msg"`
		Detail  interface{} `json:"detail"`
		Errors  []struct {
			Message string `json:"message"`
			Detail  string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return ""
	}
	cleanOneLine := func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return ""
		}
		return strings.Join(strings.Fields(s), " ")
	}
	switch e := env.Error.(type) {
	case string:
		if s := cleanOneLine(e); s != "" {
			return s
		}
	case map[string]interface{}:
		msg := ""
		if m, ok := e["message"].(string); ok {
			msg = cleanOneLine(m)
		}
		if msg == "" {
			if m, ok := e["msg"].(string); ok {
				msg = cleanOneLine(m)
			}
		}
		if msg == "" {
			if m, ok := e["detail"].(string); ok {
				msg = cleanOneLine(m)
			}
		}
		if msg != "" {
			return msg
		}
		for _, k := range []string{"status", "type", "code"} {
			if v, ok := e[k].(string); ok {
				if s := cleanOneLine(v); s != "" {
					return s
				}
			}
		}
	}
	if s := cleanOneLine(env.Message); s != "" {
		return s
	}
	if s := cleanOneLine(env.Msg); s != "" {
		return s
	}
	if d, ok := env.Detail.(string); ok {
		if s := cleanOneLine(d); s != "" {
			return s
		}
	}
	for _, item := range env.Errors {
		if s := cleanOneLine(item.Message); s != "" {
			return s
		}
		if s := cleanOneLine(item.Detail); s != "" {
			return s
		}
	}
	return ""
}

func truncateHTTPErrorSnippet(raw []byte, apiKey string) string {
	s := extractUpstreamJSONErrorMessage(raw)
	if s == "" {
		s = strings.Join(strings.Fields(strings.TrimSpace(string(raw))), " ")
	}
	s = redactSensitiveForAI(s)
	if k := strings.TrimSpace(apiKey); len(k) >= 6 {
		s = strings.ReplaceAll(s, k, "[REDACTED]")
	}
	runes := []rune(strings.TrimSpace(s))
	if len(runes) > 220 {
		return string(runes[:220]) + "..."
	}
	return string(runes)
}

func redactSecretString(msg, apiKey string) string {
	k := strings.TrimSpace(apiKey)
	if len(k) >= 6 {
		msg = strings.ReplaceAll(msg, k, "[REDACTED]")
	}
	if appKey, appSecret, ok := parseYoudaoCredentials(k); ok {
		if len(appSecret) >= 4 {
			msg = strings.ReplaceAll(msg, appSecret, "[REDACTED]")
		}
		if len(appKey) >= 4 {
			msg = strings.ReplaceAll(msg, appKey, "[REDACTED]")
		}
	}
	return msg
}

func redactCustomAIAssistError(err error, apiKey string) string {
	if err == nil {
		return ""
	}
	msg := redactSensitiveForAI(err.Error())
	msg = redactSecretString(msg, apiKey)
	runes := []rune(msg)
	if len(runes) > 300 {
		return string(runes[:300]) + "..."
	}
	return msg
}

// splitSystemAndUserPrompt separates static instruction prefixes from dynamic payloads so
// OpenAI, DeepSeek, Gemini, and Anthropic endpoints maximize automatic prompt/prefix caching.
func splitSystemAndUserPrompt(prompt string) (systemPrompt, userPayload string) {
	for _, sep := range []string{
		"\n\nInput JSON:\n",
		"\n\nInput:\n",
		"\n\nStatus: ",
		"\n\nTitle: ",
		"\n\nConfirmed recent user goals:\n",
		"\n\nTask checklist state:\n",
		"\n\nEarlier trimmed turns:\n",
		"\n\n[REAL_USER] Last user request:\n",
	} {
		if idx := strings.Index(prompt, sep); idx > 0 {
			sys := strings.TrimSpace(prompt[:idx])
			usr := strings.TrimSpace(prompt[idx+2:])
			if sys != "" && usr != "" {
				return sys, usr
			}
		}
	}
	if idx := strings.Index(prompt, ":\n\n"); idx > 0 {
		sys := strings.TrimSpace(prompt[:idx+1])
		usr := strings.TrimSpace(prompt[idx+3:])
		if sys != "" && usr != "" {
			return sys, usr
		}
	}
	return "", strings.TrimSpace(prompt)
}

// desiredAIAssistMaxTokens computes a tight output-token cap proportional to the dynamic user
// payload rather than blindly allocating 2048-4096 tokens for every 5-word phrase.
func desiredAIAssistMaxTokens(userPayload string, isReasoning bool) int {
	runes := utf8.RuneCountInString(userPayload)
	budget := runes*2 + 256
	if isReasoning && budget < 512 {
		budget = 512
	}
	if budget < 256 {
		budget = 256
	}
	if budget > 4096 {
		budget = 4096
	}
	return budget
}

func isOpenAIReasoningFamily(modelID string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	// Strip vendor prefix if routed through OpenRouter (e.g. openai/o4-mini, openai/gpt-6-luna)
	if idx := strings.LastIndex(lower, "/"); idx >= 0 {
		lower = lower[idx+1:]
	}
	return strings.HasPrefix(lower, "o1") ||
		strings.HasPrefix(lower, "o3") ||
		strings.HasPrefix(lower, "o4") ||
		strings.HasPrefix(lower, "gpt-5") ||
		strings.HasPrefix(lower, "gpt-6") ||
		strings.Contains(lower, "reasoner")
}

func isOpenAIMinimalEffortModel(modelID string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if idx := strings.LastIndex(lower, "/"); idx >= 0 {
		lower = lower[idx+1:]
	}
	return strings.HasPrefix(lower, "gpt-5") || strings.HasPrefix(lower, "gpt-6")
}

func isOpenAILowEffortOnlyModel(modelID string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	if idx := strings.LastIndex(lower, "/"); idx >= 0 {
		lower = lower[idx+1:]
	}
	return strings.HasPrefix(lower, "o1") || strings.HasPrefix(lower, "o3") || strings.HasPrefix(lower, "o4")
}

func thinkingFallbackCacheKey(mode, baseURL, modelID string) string {
	host := ""
	if u, err := url.Parse(strings.TrimSpace(baseURL)); err == nil {
		host = strings.ToLower(strings.TrimSpace(u.Host))
	}
	return strings.ToLower(mode) + "|" + host + "|" + strings.ToLower(strings.TrimSpace(modelID))
}

func getThinkingFallbackLevel(key string) int {
	if v, ok := customThinkingParamFallback.Load(key); ok {
		if n, ok := v.(int); ok {
			return n
		}
	}
	return 0
}

func shouldOmitOpenAITemperature(key string) bool {
	if v, ok := customTemperatureOmitFallback.Load(key); ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return false
}

func markOmitOpenAITemperature(key string) {
	if key != "" {
		customTemperatureOmitFallback.Store(key, true)
	}
}

// isOpenAITemperatureUnsupportedError reports whether an upstream HTTP 400/422 error text
// indicates that explicit temperature values are unsupported, rejected, or locked to a fixed
// value (such as Moonshot/Kimi's "invalid temperature: only 1 is allowed for this model").
func isOpenAITemperatureUnsupportedError(errText string) bool {
	lower := strings.ToLower(strings.TrimSpace(errText))
	if !strings.Contains(lower, "temperature") {
		return false
	}
	for _, marker := range []string{
		"invalid temperature",
		"unsupported temperature",
		"temperature unsupported",
		"temperature not supported",
		"only 1 is allowed",
		"only 1.0 is allowed",
		"only default",
		"only the default",
		"not supported",
		"unsupported",
		"does not support",
		"doesn't support",
		"not allowed",
		"disallowed",
		"not permitted",
		"extra_forbidden",
		"cannot be set",
		"cannot be modified",
		"cannot be changed",
		"cannot set",
		"cannot specify",
		"cannot use",
		"must be 1",
		"must be set to 1",
		"should be 1",
		"can only be",
		"only supports",
		"only accepts",
		"only be set to",
		"fixed at",
		"fixed to",
		"locked to",
		"locked at",
		"out of range",
		"must be between",
		"unknown parameter",
		"unrecognized",
		"invalid parameter",
		"invalid value",
		"invalid_value",
		"unsupported_value",
		"unsupported_parameter",
		"不支持",
		"仅支持",
		"只支持",
		"只允许",
		"仅允许",
		"不允许",
		"无效",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func isOpenAITemperatureRejectionResponse(raw []byte) bool {
	if msg := extractUpstreamJSONErrorMessage(raw); msg != "" && isOpenAITemperatureUnsupportedError(msg) {
		return true
	}
	return isOpenAITemperatureUnsupportedError(string(raw))
}

const maxOpenAIChatFallbackAttempts = 4

type openAIParamAttempt struct {
	fbKey            string
	modelID          string
	fbLevel          int
	attachedTemp     bool
	attachedThinking bool
}

func applyOpenAIChatParams(payload map[string]interface{}, fbKey, baseURL, modelID string, maxTokens int, temp float64) openAIParamAttempt {
	isReasoning := isOpenAIReasoningFamily(modelID)
	fbLevel := getThinkingFallbackLevel(fbKey)
	omitTemp := isReasoning || shouldOmitOpenAITemperature(fbKey)
	att := openAIParamAttempt{
		fbKey:   fbKey,
		modelID: modelID,
		fbLevel: fbLevel,
	}
	if isReasoning {
		payload["max_completion_tokens"] = maxTokens
	} else {
		if !omitTemp {
			payload["temperature"] = temp
			att.attachedTemp = true
		}
		payload["max_tokens"] = maxTokens
	}
	att.attachedThinking = applyOpenAIThinkingDisable(payload, baseURL, modelID, fbLevel)
	return att
}

// handleRetry updates per-(mode|host|model) fallback caches after an HTTP 400/422 error and
// returns true when the request should be retried with downgraded parameters.
// Temperature rejection is handled before thinking-disable downgrade so temperature-locked
// models on thinking-suppression hosts strip only temperature without needlessly dropping
// thinking suppression.
func (a openAIParamAttempt) handleRetry(statusCode int, tempRejected bool) bool {
	if statusCode != http.StatusBadRequest && statusCode != http.StatusUnprocessableEntity {
		return false
	}
	if a.attachedTemp && tempRejected {
		markOmitOpenAITemperature(a.fbKey)
		return true
	}
	if a.attachedThinking {
		nextLevel := 2
		if isOpenAIMinimalEffortModel(a.modelID) && a.fbLevel == 0 {
			nextLevel = 1
		}
		if nextLevel > getThinkingFallbackLevel(a.fbKey) {
			customThinkingParamFallback.Store(a.fbKey, nextLevel)
		}
		return true
	}
	return false
}

func applyOpenAIThinkingDisable(payload map[string]interface{}, baseURL, modelID string, fallbackLevel int) bool {
	if fallbackLevel >= 2 {
		return false
	}
	host := ""
	if u, err := url.Parse(strings.TrimSpace(baseURL)); err == nil {
		host = strings.ToLower(strings.TrimSpace(u.Hostname()))
	}
	lowerModel := strings.ToLower(strings.TrimSpace(modelID))

	// OpenRouter supports standardized reasoning suppression across upstream models.
	if host == "openrouter.ai" || strings.HasSuffix(host, ".openrouter.ai") {
		payload["reasoning"] = map[string]interface{}{"effort": "none", "exclude": true}
		return true
	}
	// OpenAI GPT-5 / GPT-6 family (e.g. gpt-6-luna): use minimal effort first, downgrade to low on HTTP 400.
	if isOpenAIMinimalEffortModel(modelID) {
		if fallbackLevel == 0 {
			payload["reasoning_effort"] = "minimal"
		} else {
			payload["reasoning_effort"] = "low"
		}
		return true
	}
	// OpenAI o1 / o3 / o4 family: lowest supported reasoning_effort is "low".
	if isOpenAILowEffortOnlyModel(modelID) {
		payload["reasoning_effort"] = "low"
		return true
	}
	// DashScope (Alibaba Qwen3) & SiliconFlow: disable hidden thinking on hybrid thinking models.
	if strings.Contains(host, "dashscope.aliyuncs.com") || strings.Contains(host, "siliconflow.") {
		if !strings.Contains(lowerModel, "reasoner") && !strings.Contains(lowerModel, "-r1") {
			payload["enable_thinking"] = false
			return true
		}
	}
	// Zhipu GLM-4.5 / GLM-5+: disable hidden thinking mode for fast translation.
	if strings.Contains(host, "bigmodel.cn") {
		payload["thinking"] = map[string]interface{}{"type": "disabled"}
		return true
	}
	return false
}

func stripReasoningThinkTags(s string) string {
	if !strings.Contains(strings.ToLower(s), "<think>") {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(reThinkTag.ReplaceAllString(s, ""))
}

func extractOpenAIMessageText(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var asStr string
	if err := json.Unmarshal(trimmed, &asStr); err == nil {
		return stripReasoningThinkTags(asStr)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(trimmed, &parts); err == nil {
		var sb strings.Builder
		for _, part := range parts {
			if part.Type == "" || part.Type == "text" || part.Type == "output_text" {
				sb.WriteString(part.Text)
			}
		}
		return stripReasoningThinkTags(sb.String())
	}
	return ""
}

func callCustomAIAssistEndpoint(ctx context.Context, mode, apiKey, baseURL, modelID, prompt string) (string, error) {
	out, _, err := callCustomAIAssistEndpointWithUsage(ctx, customAIAssistClient, mode, apiKey, baseURL, modelID, prompt)
	return out, err
}

func callCustomAIAssistEndpointWithClient(ctx context.Context, client *http.Client, mode, apiKey, baseURL, modelID, prompt string) (string, error) {
	out, _, err := callCustomAIAssistEndpointWithUsage(ctx, client, mode, apiKey, baseURL, modelID, prompt)
	return out, err
}

func callCustomAIAssistEndpointWithUsage(ctx context.Context, client *http.Client, mode, apiKey, baseURL, modelID, prompt string) (string, AIAssistTokenUsage, error) {
	if client == nil {
		client = customAIAssistClient
	}
	sysPrompt, userPayload := splitSystemAndUserPrompt(prompt)
	isReasoning := mode == AIAssistEngineOpenAI && isOpenAIReasoningFamily(modelID)
	maxTokens := desiredAIAssistMaxTokens(userPayload, isReasoning)
	fbKey := thinkingFallbackCacheKey(mode, baseURL, modelID)

	switch mode {
	case AIAssistEngineGemini:
		endpoint := resolveGeminiGenerateURL(baseURL, modelID)
		for attempt := 0; attempt < 2; attempt++ {
			fbLevel := getThinkingFallbackLevel(fbKey)
			genCfg := map[string]interface{}{
				"temperature":     0.2,
				"maxOutputTokens": maxTokens,
			}
			attachedThinkingCfg := false
			if fbLevel < 2 {
				// Disable hidden thinking tokens (Gemini 2.5/3.x Flash/Flash-Lite bill thought tokens as output).
				genCfg["thinkingConfig"] = map[string]interface{}{"thinkingBudget": 0}
				attachedThinkingCfg = true
			}
			payload := map[string]interface{}{
				"contents": []map[string]interface{}{
					{
						"role": "user",
						"parts": []map[string]string{
							{"text": userPayload},
						},
					},
				},
				"generationConfig": genCfg,
			}
			if sysPrompt != "" {
				payload["systemInstruction"] = map[string]interface{}{
					"parts": []map[string]string{{"text": sysPrompt}},
				}
			}
			bodyBytes, err := json.Marshal(payload)
			if err != nil {
				return "", AIAssistTokenUsage{}, err
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
			if err != nil {
				return "", AIAssistTokenUsage{}, err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("x-goog-api-key", apiKey)

			resp, err := client.Do(req)
			if err != nil {
				return "", AIAssistTokenUsage{}, err
			}
			respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
			_ = resp.Body.Close()
			if readErr != nil {
				return "", AIAssistTokenUsage{}, readErr
			}
			if resp.StatusCode >= 300 && resp.StatusCode < 400 {
				return "", AIAssistTokenUsage{}, fmt.Errorf("Gemini API HTTP %d: redirects are not allowed", resp.StatusCode)
			}
			if (resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnprocessableEntity) && attachedThinkingCfg && attempt == 0 {
				customThinkingParamFallback.Store(fbKey, 2)
				continue
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return "", AIAssistTokenUsage{}, fmt.Errorf("Gemini API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes, apiKey))
			}
			var parsed struct {
				Candidates []struct {
					Content struct {
						Parts []struct {
							Text    string `json:"text"`
							Thought bool   `json:"thought"`
						} `json:"parts"`
					} `json:"content"`
				} `json:"candidates"`
				UsageMetadata struct {
					PromptTokenCount        int `json:"promptTokenCount"`
					CandidatesTokenCount    int `json:"candidatesTokenCount"`
					ThoughtsTokenCount      int `json:"thoughtsTokenCount"`
					CachedContentTokenCount int `json:"cachedContentTokenCount"`
					TotalTokenCount         int `json:"totalTokenCount"`
				} `json:"usageMetadata"`
			}
			if err := json.Unmarshal(respBytes, &parsed); err != nil {
				return "", AIAssistTokenUsage{}, fmt.Errorf("parse Gemini response: %w", err)
			}
			usage := AIAssistTokenUsage{
				PromptTokens:     parsed.UsageMetadata.PromptTokenCount,
				CompletionTokens: parsed.UsageMetadata.CandidatesTokenCount,
				ReasoningTokens:  parsed.UsageMetadata.ThoughtsTokenCount,
				CachedTokens:     parsed.UsageMetadata.CachedContentTokenCount,
				TotalTokens:      parsed.UsageMetadata.TotalTokenCount,
			}
			var sb strings.Builder
			if len(parsed.Candidates) > 0 {
				for _, part := range parsed.Candidates[0].Content.Parts {
					if part.Thought {
						continue
					}
					sb.WriteString(part.Text)
				}
			}
			out := strings.TrimSpace(sb.String())
			if out == "" {
				return "", usage, fmt.Errorf("Gemini API returned empty content")
			}
			return out, usage, nil
		}

	case AIAssistEngineOpenAI:
		endpoint := resolveOpenAIChatCompletionsURL(baseURL)
		msgs := make([]map[string]string, 0, 2)
		if sysPrompt != "" {
			msgs = append(msgs, map[string]string{"role": "system", "content": sysPrompt})
		}
		msgs = append(msgs, map[string]string{"role": "user", "content": userPayload})

		for attempt := 0; attempt < maxOpenAIChatFallbackAttempts; attempt++ {
			attemptMaxTokens := desiredAIAssistMaxTokens(userPayload, isReasoning || shouldOmitOpenAITemperature(fbKey))
			payload := map[string]interface{}{
				"model":    modelID,
				"messages": msgs,
			}
			paramAttempt := applyOpenAIChatParams(payload, fbKey, baseURL, modelID, attemptMaxTokens, 0.2)

			bodyBytes, err := json.Marshal(payload)
			if err != nil {
				return "", AIAssistTokenUsage{}, err
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
			if err != nil {
				return "", AIAssistTokenUsage{}, err
			}
			req.Header.Set("Content-Type", "application/json")
			if apiKey != "" {
				req.Header.Set("Authorization", "Bearer "+apiKey)
			}

			resp, err := client.Do(req)
			if err != nil {
				return "", AIAssistTokenUsage{}, err
			}
			respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
			_ = resp.Body.Close()
			if readErr != nil {
				return "", AIAssistTokenUsage{}, readErr
			}
			if resp.StatusCode >= 300 && resp.StatusCode < 400 {
				return "", AIAssistTokenUsage{}, fmt.Errorf("OpenAI API HTTP %d: redirects are not allowed", resp.StatusCode)
			}
			if attempt+1 < maxOpenAIChatFallbackAttempts &&
				paramAttempt.handleRetry(resp.StatusCode, isOpenAITemperatureRejectionResponse(respBytes)) {
				continue
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				return "", AIAssistTokenUsage{}, fmt.Errorf("OpenAI API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes, apiKey))
			}
			var parsed struct {
				Choices []struct {
					Message struct {
						Content json.RawMessage `json:"content"`
					} `json:"message"`
				} `json:"choices"`
				Usage struct {
					PromptTokens         int `json:"prompt_tokens"`
					CompletionTokens     int `json:"completion_tokens"`
					TotalTokens          int `json:"total_tokens"`
					PromptCacheHitTokens int `json:"prompt_cache_hit_tokens"`
					PromptTokensDetails  struct {
						CachedTokens int `json:"cached_tokens"`
					} `json:"prompt_tokens_details"`
					CompletionTokensDetails struct {
						ReasoningTokens int `json:"reasoning_tokens"`
					} `json:"completion_tokens_details"`
				} `json:"usage"`
			}
			if err := json.Unmarshal(respBytes, &parsed); err != nil {
				return "", AIAssistTokenUsage{}, fmt.Errorf("parse OpenAI response: %w", err)
			}
			cachedTok := parsed.Usage.PromptTokensDetails.CachedTokens
			if parsed.Usage.PromptCacheHitTokens > cachedTok {
				cachedTok = parsed.Usage.PromptCacheHitTokens
			}
			usage := AIAssistTokenUsage{
				PromptTokens:     parsed.Usage.PromptTokens,
				CompletionTokens: parsed.Usage.CompletionTokens,
				ReasoningTokens:  parsed.Usage.CompletionTokensDetails.ReasoningTokens,
				CachedTokens:     cachedTok,
				TotalTokens:      parsed.Usage.TotalTokens,
			}
			if len(parsed.Choices) == 0 {
				return "", usage, fmt.Errorf("OpenAI API returned empty choices")
			}
			out := extractOpenAIMessageText(parsed.Choices[0].Message.Content)
			if out == "" {
				return "", usage, fmt.Errorf("OpenAI API returned empty content")
			}
			return out, usage, nil
		}

	case AIAssistEngineAnthropic:
		endpoint := resolveAnthropicMessagesURL(baseURL)
		payload := map[string]interface{}{
			"model":      modelID,
			"max_tokens": maxTokens,
			"messages": []map[string]string{
				{"role": "user", "content": userPayload},
			},
		}
		if sysPrompt != "" {
			payload["system"] = sysPrompt
		}
		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return "", AIAssistTokenUsage{}, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", AIAssistTokenUsage{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")

		resp, err := client.Do(req)
		if err != nil {
			return "", AIAssistTokenUsage{}, err
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return "", AIAssistTokenUsage{}, err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return "", AIAssistTokenUsage{}, fmt.Errorf("Anthropic API HTTP %d: redirects are not allowed", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", AIAssistTokenUsage{}, fmt.Errorf("Anthropic API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes, apiKey))
		}
		var parsed struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			Usage struct {
				InputTokens          int `json:"input_tokens"`
				OutputTokens         int `json:"output_tokens"`
				CacheReadInputTokens int `json:"cache_read_input_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", AIAssistTokenUsage{}, fmt.Errorf("parse Anthropic response: %w", err)
		}
		usage := AIAssistTokenUsage{
			PromptTokens:     parsed.Usage.InputTokens,
			CompletionTokens: parsed.Usage.OutputTokens,
			CachedTokens:     parsed.Usage.CacheReadInputTokens,
			TotalTokens:      parsed.Usage.InputTokens + parsed.Usage.OutputTokens,
		}
		var sb strings.Builder
		for _, block := range parsed.Content {
			if block.Type == "" || block.Type == "text" {
				sb.WriteString(block.Text)
			}
		}
		out := strings.TrimSpace(sb.String())
		if out == "" {
			return "", usage, fmt.Errorf("Anthropic API returned empty content")
		}
		return out, usage, nil
	}

	return "", AIAssistTokenUsage{}, fmt.Errorf("unsupported AI Assist engine mode: %s", mode)
}
