package cockpit

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

type dynamicFXCatalog struct {
	UpdatedAt int64              `json:"updated_at"`
	Source    string             `json:"source"`
	Rates     map[string]float64 `json:"rates"`
}

const (
	primaryFXRatesURL    = "https://open.er-api.com/v6/latest/USD"
	fallbackFXRatesURL   = "https://api.frankfurter.app/latest?from=USD"
	dynamicFXCacheTTL    = 24 * time.Hour
	dynamicFXRetryCool   = 10 * time.Minute
	dynamicFXFilename    = "fx_rates_cache.json"
	dynamicFXHTTPTimeout = 10 * time.Second
)

var supportedFXCurrencyOrder = []string{
	"USD", "CNY", "JPY", "EUR", "HKD", "TWD", "KRW", "GBP",
	"SGD", "THB", "VND", "TRY", "BRL", "IDR", "RUB", "CAD",
}

// builtInFallbackFXRates provides offline / first-boot USD reference exchange rates
// covering all 14 Multigravity UI languages plus major global currencies.
var builtInFallbackFXRates = map[string]float64{
	"USD": 1.0,
	"CNY": 7.25,
	"JPY": 154.0,
	"EUR": 0.92,
	"HKD": 7.78,
	"TWD": 32.5,
	"KRW": 1380.0,
	"GBP": 0.79,
	"SGD": 1.34,
	"THB": 34.5,
	"VND": 25400.0,
	"TRY": 35.0,
	"BRL": 5.80,
	"IDR": 16200.0,
	"RUB": 92.0,
	"CAD": 1.39,
}

var (
	fxMu               sync.RWMutex
	dynamicFXLoaded    bool
	dynamicFXCachePath string
	dynamicFXData      *dynamicFXCatalog
	dynamicFXLastTry   time.Time
	dynamicFXSyncing   bool
	dynamicFXFetcher   = defaultFetchFXRatesJSON
)

// SupportedFXCurrencies returns the ordered list of supported display currency codes.
func SupportedFXCurrencies() []string {
	out := make([]string, len(supportedFXCurrencyOrder))
	copy(out, supportedFXCurrencyOrder)
	return out
}

// IsSupportedFXCurrency reports whether code is a supported 3-letter ISO currency code.
func IsSupportedFXCurrency(code string) bool {
	_, ok := builtInFallbackFXRates[strings.ToUpper(strings.TrimSpace(code))]
	return ok
}

func fxCacheFilePath() string {
	dir := strings.TrimSpace(config.GetDataDir())
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, dynamicFXFilename)
}

// ResetDynamicFXCache clears in-memory dynamic FX state (used by tests).
func ResetDynamicFXCache() {
	fxMu.Lock()
	dynamicFXLoaded = false
	dynamicFXCachePath = ""
	dynamicFXData = nil
	dynamicFXLastTry = time.Time{}
	dynamicFXSyncing = false
	fxMu.Unlock()
}

func ensureDynamicFXLoadedLocked() {
	wantPath := fxCacheFilePath()
	if dynamicFXLoaded && dynamicFXCachePath == wantPath {
		return
	}
	dynamicFXLoaded = true
	dynamicFXCachePath = wantPath
	dynamicFXData = nil
	if wantPath == "" {
		return
	}
	raw, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var cat dynamicFXCatalog
	if err := json.Unmarshal(raw, &cat); err != nil || len(cat.Rates) == 0 {
		return
	}
	dynamicFXData = &cat
}

var (
	nonPublicRedirectPrefixes = []netip.Prefix{
		// IPv4 non-public / special-use ranges (beyond IsLoopback/IsPrivate/IsLinkLocal/IsMulticast/IsUnspecified)
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),   // RFC 6598 CGNAT
		netip.MustParsePrefix("192.0.0.0/24"),    // RFC 6890 IETF protocol assignments
		netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
		netip.MustParsePrefix("198.18.0.0/15"),   // RFC 2544 benchmark
		netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
		netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
		netip.MustParsePrefix("240.0.0.0/4"),     // RFC 1112 reserved / broadcast
		// IPv6 NAT64 / SIIT / tunneling / documentation / deprecated site-local ranges
		netip.MustParsePrefix("64:ff9b::/96"),    // RFC 6052 well-known NAT64
		netip.MustParsePrefix("64:ff9b:1::/48"),  // RFC 8215 local-use NAT64
		netip.MustParsePrefix("::ffff:0:0:0/96"), // RFC 2765 SIIT IPv4-translated
		netip.MustParsePrefix("100::/64"),        // RFC 6666 discard-only
		netip.MustParsePrefix("2001::/32"),      // RFC 4380 Teredo
		netip.MustParsePrefix("2001:db8::/32"),  // RFC 3849 documentation
		netip.MustParsePrefix("2002::/16"),      // RFC 3056 6to4
		netip.MustParsePrefix("fec0::/10"),      // RFC 3879 deprecated site-local
	}
	publicFXHTTPClient = newPublicHTTPSClient(dynamicFXHTTPTimeout)
)

func isNonPublicRedirectAddr(addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("")
	if !addr.IsValid() {
		return true
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsUnspecified() || addr.IsMulticast() {
		return true
	}
	for _, pfx := range nonPublicRedirectPrefixes {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

func resolveValidatedPublicIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".internal") {
		return nil, fmt.Errorf("blocked non-public host %q", host)
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		clean := addr.Unmap().WithZone("")
		if isNonPublicRedirectAddr(clean) {
			return nil, fmt.Errorf("blocked non-public IP %q", host)
		}
		return []netip.Addr{clean}, nil
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, h)
	if err != nil || len(addrs) == 0 {
		return nil, fmt.Errorf("failed to resolve host %q", host)
	}
	var v4, v6 []netip.Addr
	for _, a := range addrs {
		addr, ok := netip.AddrFromSlice(a.IP)
		if !ok {
			return nil, fmt.Errorf("invalid resolved IP for %q", host)
		}
		clean := addr.Unmap().WithZone("")
		if isNonPublicRedirectAddr(clean) {
			return nil, fmt.Errorf("blocked non-public resolved IP %s for %q", clean.String(), host)
		}
		if clean.Is4() {
			v4 = append(v4, clean)
		} else {
			v6 = append(v6, clean)
		}
	}
	// Prefer IPv4 first for compatibility with IPv4-only proxies/networks, falling back to IPv6.
	return append(v4, v6...), nil
}

type publicHTTPSRoundTripper struct {
	directTransport *http.Transport
	dialer          *net.Dialer
}

func newPublicHTTPSClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	directTr := &http.Transport{
		Proxy:               nil,
		MaxIdleConns:        8,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     60 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := resolveValidatedPublicIPs(ctx, host)
			if err != nil {
				return nil, err
			}
			var lastErr error
			for _, ip := range ips {
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}
			return nil, lastErr
		},
	}
	return &http.Client{
		Timeout:       timeout,
		CheckRedirect: checkSafePublicHTTPSRedirect,
		Transport: &publicHTTPSRoundTripper{
			directTransport: directTr,
			dialer:          dialer,
		},
	}
}

func (rt *publicHTTPSRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("invalid request URL")
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return nil, fmt.Errorf("blocked non-HTTPS scheme %q", req.URL.Scheme)
	}
	proxyURL, err := http.ProxyFromEnvironment(req)
	if err != nil {
		return nil, err
	}
	if proxyURL == nil {
		return rt.directTransport.RoundTrip(req)
	}

	origHostname := req.URL.Hostname()
	ips, err := resolveValidatedPublicIPs(req.Context(), origHostname)
	if err != nil {
		return nil, err
	}
	portStr := req.URL.Port()
	if portStr == "" {
		portStr = "443"
	}
	origHostHeader := req.Host
	if origHostHeader == "" {
		origHostHeader = req.URL.Host
	}

	var lastErr error
	for _, ip := range ips {
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		pinnedReq := req.Clone(req.Context())
		pinnedReq.Host = origHostHeader
		pinnedReq.URL.Host = net.JoinHostPort(ip.String(), portStr)

		tr := &http.Transport{
			Proxy:             http.ProxyURL(proxyURL),
			DisableKeepAlives: true,
			TLSClientConfig: &tls.Config{
				ServerName: origHostname,
				MinVersion: tls.VersionTLS12,
			},
		}
		if strings.EqualFold(proxyURL.Scheme, "https") {
			proxyHost := proxyURL.Hostname()
			tr.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				rawConn, dErr := rt.dialer.DialContext(ctx, network, addr)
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

func checkSafePublicHTTPSRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("stopped after 5 redirects")
	}
	if req == nil || req.URL == nil {
		return errors.New("invalid redirect URL")
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("blocked non-HTTPS redirect scheme %q", req.URL.Scheme)
	}
	_, err := resolveValidatedPublicIPs(req.Context(), req.URL.Hostname())
	return err
}

func fetchFXURL(ctx context.Context, targetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Multigravity-Gateway/fx-sync")
	resp, err := publicFXHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, io.ErrUnexpectedEOF
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

func defaultFetchFXRatesJSON(ctx context.Context) ([]byte, string, error) {
	raw, err := fetchFXURL(ctx, primaryFXRatesURL)
	if err == nil && len(ParseFXRatesPayload(raw)) > 1 {
		return raw, "open.er-api.com", nil
	}
	raw2, err2 := fetchFXURL(ctx, fallbackFXRatesURL)
	if err2 == nil && len(ParseFXRatesPayload(raw2)) > 1 {
		return raw2, "frankfurter.app", nil
	}
	if err != nil {
		return nil, "", err
	}
	return nil, "", err2
}

// ParseFXRatesPayload extracts supported USD-based currency rates from open.er-api.com or frankfurter.app JSON.
func ParseFXRatesPayload(raw []byte) map[string]float64 {
	var payload struct {
		Rates           map[string]float64 `json:"rates"`
		ConversionRates map[string]float64 `json:"conversion_rates"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	src := payload.Rates
	if len(src) == 0 {
		src = payload.ConversionRates
	}
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]float64, len(supportedFXCurrencyOrder))
	out["USD"] = 1.0
	for _, code := range supportedFXCurrencyOrder {
		if code == "USD" {
			continue
		}
		v, ok := src[code]
		if !ok || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1e7 {
			continue
		}
		out[code] = roundFXRate(v)
	}
	if len(out) <= 1 {
		return nil
	}
	return out
}

func roundFXRate(v float64) float64 {
	if v >= 100 {
		return math.Round(v*100) / 100
	}
	return math.Round(v*10000) / 10000
}

// SyncDynamicFXRates fetches and persists the latest USD-based FX rates.
func SyncDynamicFXRates(ctx context.Context) error {
	return syncDynamicFXRatesForPath(ctx, fxCacheFilePath())
}

func syncDynamicFXRatesForPath(ctx context.Context, expectedPath string) error {
	fxMu.RLock()
	fetcher := dynamicFXFetcher
	fxMu.RUnlock()
	if fetcher == nil {
		return nil
	}
	raw, source, err := fetcher(ctx)
	if err != nil {
		return err
	}
	rates := ParseFXRatesPayload(raw)
	if len(rates) <= 1 {
		return nil
	}
	if strings.TrimSpace(source) == "" {
		source = "live"
	}
	cat := &dynamicFXCatalog{
		UpdatedAt: time.Now().UnixMilli(),
		Source:    source,
		Rates:     rates,
	}

	fxMu.Lock()
	curPath := fxCacheFilePath()
	if expectedPath != "" && curPath != expectedPath {
		fxMu.Unlock()
		return nil
	}
	dynamicFXData = cat
	dynamicFXLoaded = true
	dynamicFXCachePath = curPath
	fxMu.Unlock()

	if curPath != "" {
		if b, mErr := json.Marshal(cat); mErr == nil {
			_ = os.MkdirAll(filepath.Dir(curPath), 0700)
			_ = writeFileAtomic0600(curPath, b)
		}
	}
	return nil
}

// MaybeRefreshDynamicFXRatesAsync kicks off a non-blocking FX refresh if the cache is missing or > 24h old.
func MaybeRefreshDynamicFXRatesAsync() {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_DISABLE_FX_SYNC")), "1") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_DISABLE_FX_SYNC")), "true") {
		return
	}
	fxMu.Lock()
	ensureDynamicFXLoadedLocked()
	expectedPath := dynamicFXCachePath
	now := time.Now()
	stale := dynamicFXData == nil ||
		time.Since(time.UnixMilli(dynamicFXData.UpdatedAt)) >= dynamicFXCacheTTL
	if !stale || dynamicFXSyncing || (!dynamicFXLastTry.IsZero() && now.Sub(dynamicFXLastTry) < dynamicFXRetryCool) {
		fxMu.Unlock()
		return
	}
	dynamicFXSyncing = true
	dynamicFXLastTry = now
	fxMu.Unlock()

	go func(targetPath string) {
		defer func() {
			fxMu.Lock()
			dynamicFXSyncing = false
			fxMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), dynamicFXHTTPTimeout)
		defer cancel()
		if err := syncDynamicFXRatesForPath(ctx, targetPath); err != nil {
			slog.Debug("[FX] dynamic rates sync skipped/failed, keeping fallback rates", "err", err)
		}
	}(expectedPath)
}

// SnapshotFXRates returns a complete map of supported USD exchange rates,
// merging live cached rates over the built-in fallback table.
func SnapshotFXRates() (map[string]float64, int64, string) {
	wantPath := fxCacheFilePath()
	var cat *dynamicFXCatalog
	fxMu.RLock()
	if dynamicFXLoaded && dynamicFXCachePath == wantPath {
		cat = dynamicFXData
		fxMu.RUnlock()
	} else {
		fxMu.RUnlock()
		fxMu.Lock()
		ensureDynamicFXLoadedLocked()
		cat = dynamicFXData
		fxMu.Unlock()
	}

	out := make(map[string]float64, len(builtInFallbackFXRates))
	for k, v := range builtInFallbackFXRates {
		out[k] = v
	}
	var updatedAt int64
	source := "fallback"
	if cat != nil && len(cat.Rates) > 0 {
		updatedAt = cat.UpdatedAt
		if strings.TrimSpace(cat.Source) != "" {
			source = cat.Source
		}
		for _, code := range supportedFXCurrencyOrder {
			if code == "USD" {
				out["USD"] = 1.0
				continue
			}
			if v, ok := cat.Rates[code]; ok && !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 {
				out[code] = v
			}
		}
	}
	out["USD"] = 1.0
	return out, updatedAt, source
}

// ResolveCNYRate returns the current effective USD -> CNY rate (live cache or built-in fallback).
func ResolveCNYRate() float64 {
	rates, _, _ := SnapshotFXRates()
	if r := rates["CNY"]; r > 0 {
		return r
	}
	return builtInFallbackFXRates["CNY"]
}
