package updater

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

// AssetCandidates returns the ordered release asset filenames for the given OS/arch.
func AssetCandidates(goos, goarch string) ([]string, error) {
	return assetCandidatesForLang(goos, goarch, i18n.GetLang())
}

func assetCandidatesForLang(goos, goarch, lang string) ([]string, error) {
	l := i18n.ResolveLang(lang)
	switch goos {
	case "darwin":
		switch goarch {
		case "arm64":
			return []string{"multigravity-darwin-arm64.tar.gz", "multigravity-darwin-universal.tar.gz"}, nil
		case "amd64":
			return []string{"multigravity-darwin-amd64.tar.gz", "multigravity-darwin-universal.tar.gz"}, nil
		default:
			return []string{"multigravity-darwin-universal.tar.gz"}, nil
		}
	case "linux":
		switch goarch {
		case "amd64":
			return []string{"multigravity-linux-amd64.tar.gz"}, nil
		case "arm64":
			return []string{"multigravity-linux-arm64.tar.gz"}, nil
		default:
			return nil, fmt.Errorf(i18n.CatFor(l, "updater.updater_fetch.prebuilt_binary_for_linux_s_is_not_s"), goarch)
		}
	case "windows":
		switch goarch {
		case "amd64", "arm64":
			return []string{"multigravity-windows-amd64.zip"}, nil
		default:
			return nil, fmt.Errorf(i18n.CatFor(l, "updater.updater_fetch.prebuilt_binary_for_windows_s_is_not"), goarch)
		}
	default:
		return nil, fmt.Errorf(i18n.CatFor(l, "updater.updater_fetch.auto_update_is_not_supported_on_s_s"), goos, goarch)
	}
}

// detectLocalProxy checks environment variables and common local proxy ports (with 60s caching).
func detectLocalProxy() *url.URL {
	return config.DetectLocalProxy()
}

var detectLocalProxyFn = detectLocalProxy

func isOfficialGitHubURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || host == "api.github.com" || host == "objects.githubusercontent.com" || host == "release-assets.githubusercontent.com"
}

var (
	updaterCGNATPrefix = netip.MustParsePrefix("100.64.0.0/10")
	updaterLookupIPFn  = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return net.DefaultResolver.LookupIPAddr(ctx, host)
	}
)

func isNonPublicUpdaterAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	return !addr.IsValid() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		updaterCGNATPrefix.Contains(addr)
}

func safePublicDialContext(base *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid updater dial address %q: %w", addr, err)
		}
		cleanHost := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
		if cleanHost == "" || cleanHost == "localhost" || strings.HasSuffix(cleanHost, ".localhost") || strings.HasSuffix(cleanHost, ".local") {
			return nil, fmt.Errorf("refusing updater dial to local host: %s", cleanHost)
		}
		if parsed, parseErr := netip.ParseAddr(strings.Trim(cleanHost, "[]")); parseErr == nil {
			if isNonPublicUpdaterAddr(parsed) {
				return nil, fmt.Errorf("refusing updater dial to non-public IP: %s", parsed.Unmap().String())
			}
			return base.DialContext(ctx, network, net.JoinHostPort(parsed.Unmap().String(), port))
		}
		ips, err := updaterLookupIPFn(ctx, cleanHost)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %q", cleanHost)
		}
		publicIPs := make([]string, 0, len(ips))
		for _, ipAddr := range ips {
			parsed, ok := netip.AddrFromSlice(ipAddr.IP)
			if !ok || isNonPublicUpdaterAddr(parsed) {
				return nil, fmt.Errorf("refusing updater dial to host %q resolving to non-public IP %s", cleanHost, ipAddr.IP.String())
			}
			publicIPs = append(publicIPs, parsed.Unmap().String())
		}
		var lastErr error
		for _, ipStr := range publicIPs {
			conn, dialErr := base.DialContext(ctx, network, net.JoinHostPort(ipStr, port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func (o Options) newHTTPTransport(rawURL string, disableProxy bool) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DisableKeepAlives:     true, // ephemeral per-request transport: prevent idle socket/goroutine leaks
	}

	if !disableProxy && isOfficialGitHubURL(rawURL) {
		if proxyURL := detectLocalProxyFn(); proxyURL != nil {
			transport.Proxy = http.ProxyURL(proxyURL)
		} else {
			transport.Proxy = http.ProxyFromEnvironment
		}
	} else {
		// Domestic mirrors (and explicit direct fallback) connect directly to avoid proxy interference;
		// guard DNS resolution against redirects pointing to private/loopback/link-local/CGNAT IPs.
		transport.Proxy = nil
		transport.DialContext = safePublicDialContext(dialer)
	}
	return transport
}

func (o Options) newHTTPClient(rawURL string, timeout time.Duration) *http.Client {
	if o.HTTPClientFactory != nil {
		return o.HTTPClientFactory(rawURL, timeout)
	}
	return &http.Client{
		Transport: o.newHTTPTransport(rawURL, false),
		Timeout:   timeout,
	}
}

func (o Options) newHTTPClientDirect(rawURL string, timeout time.Duration) *http.Client {
	if o.HTTPClientFactory != nil {
		return o.HTTPClientFactory(rawURL, timeout)
	}
	return &http.Client{
		Transport: o.newHTTPTransport(rawURL, true),
		Timeout:   timeout,
	}
}

func (o Options) shouldTryDirectOnProxyErr(rawURL string) bool {
	return o.HTTPClientFactory == nil && isOfficialGitHubURL(rawURL) && detectLocalProxyFn() != nil
}

func isProxyFallbackStatus(code int) bool {
	return code == http.StatusProxyAuthRequired || code == http.StatusBadGateway || code == http.StatusGatewayTimeout
}

func doWithProxyDirectFallback(
	ctx context.Context,
	o Options,
	rawURL string,
	timeout time.Duration,
	decorate func(*http.Client) *http.Client,
	prepare func(*http.Request),
) (*http.Response, error) {
	doOnce := func(direct bool) (*http.Response, error) {
		var client *http.Client
		if direct {
			client = o.newHTTPClientDirect(rawURL, timeout)
		} else {
			client = o.newHTTPClient(rawURL, timeout)
		}
		if decorate != nil {
			client = decorate(client)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		if prepare != nil {
			prepare(req)
		}
		return client.Do(req)
	}

	resp, err := doOnce(false)
	if err == nil {
		if isProxyFallbackStatus(resp.StatusCode) && ctx.Err() == nil && o.shouldTryDirectOnProxyErr(rawURL) {
			if directResp, directErr := doOnce(true); directErr == nil {
				if !isProxyFallbackStatus(directResp.StatusCode) {
					_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
					_ = resp.Body.Close()
					return directResp, nil
				}
				_, _ = io.Copy(io.Discard, io.LimitReader(directResp.Body, 4096))
				_ = directResp.Body.Close()
			}
		}
		return resp, nil
	}

	// If an auto-detected local proxy fails at the transport layer (e.g. stale listening port or dead upstream),
	// retry once directly over official HTTPS so the proxy cannot deadlock version checks or downloads.
	if ctx.Err() == nil && o.shouldTryDirectOnProxyErr(rawURL) {
		if directResp, directErr := doOnce(true); directErr == nil {
			return directResp, nil
		}
	}
	return nil, err
}

type hedgedOutcome[T any] struct {
	idx int
	val T
	err error
}

// raceHedged launches primary immediately and starts secondary either as soon as primary
// fails or after hedgeDelay elapses while primary is still in flight. The first non-error
// response wins and cancels the sibling request immediately, avoiding GitHub API quota usage
// on healthy primary paths while preventing a hung primary from burning the whole timeout budget.
func raceHedged[T any](
	ctx context.Context,
	hedgeDelay time.Duration,
	primary func(context.Context) (T, error),
	secondary func(context.Context) (T, error),
) (T, error, error, bool) {
	var zero T
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	ch := make(chan hedgedOutcome[T], 2)
	go func() {
		v, err := primary(raceCtx)
		ch <- hedgedOutcome[T]{idx: 0, val: v, err: err}
	}()

	var (
		primaryDone   bool
		primaryErr    error
		secondaryRan  bool
		secondaryDone bool
		secondaryErr  error
	)

	startSecondary := func() {
		if secondaryRan {
			return
		}
		secondaryRan = true
		go func() {
			v, err := secondary(raceCtx)
			ch <- hedgedOutcome[T]{idx: 1, val: v, err: err}
		}()
	}

	if hedgeDelay > 0 {
		timer := time.NewTimer(hedgeDelay)
		select {
		case res := <-ch:
			timer.Stop()
			primaryDone = true
			if res.err == nil {
				return res.val, nil, nil, false
			}
			primaryErr = res.err
			if ctx.Err() != nil {
				return zero, primaryErr, nil, false
			}
			startSecondary()
		case <-timer.C:
			if ctx.Err() != nil {
				return zero, ctx.Err(), nil, false
			}
			startSecondary()
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err(), nil, false
		}
	} else {
		startSecondary()
	}

	for !(primaryDone && secondaryDone) {
		select {
		case res := <-ch:
			if res.idx == 0 {
				primaryDone = true
				if res.err == nil {
					return res.val, nil, nil, secondaryRan
				}
				primaryErr = res.err
			} else {
				secondaryDone = true
				if res.err == nil {
					return res.val, nil, nil, secondaryRan
				}
				secondaryErr = res.err
			}
		case <-ctx.Done():
			if primaryErr == nil {
				primaryErr = ctx.Err()
			}
			return zero, primaryErr, secondaryErr, secondaryRan
		}
	}
	return zero, primaryErr, secondaryErr, secondaryRan
}

func cloneClientWithoutRedirect(base *http.Client) *http.Client {
	cp := *base
	cp.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &cp
}

// FetchLatestTag discovers the latest release tag without hitting GitHub API rate limits when possible,
// hedging with the official GitHub Releases API if the primary redirect stalls or fails.
func FetchLatestTag(ctx context.Context, opts Options) (string, error) {
	o := opts.withDefaults()
	latestURL := fmt.Sprintf("%s/%s/releases/latest", o.GitHubBaseURL, o.Repo)
	apiURL := fmt.Sprintf("%s/repos/%s/releases/latest", o.APIBaseURL, o.Repo)

	tag, redirErr, apiErr, apiRan := raceHedged(
		ctx,
		latestTagHedgeDelay,
		func(rctx context.Context) (string, error) {
			return fetchTagViaRedirect(rctx, o, latestURL, latestTagFetchTimeout)
		},
		func(rctx context.Context) (string, error) {
			return fetchTagViaAPI(rctx, o, apiURL, latestTagFetchTimeout)
		},
	)
	if redirErr == nil && tag != "" {
		return tag, nil
	}
	if apiRan && apiErr == nil && tag != "" {
		return tag, nil
	}

	var errs []string
	if redirErr != nil {
		errs = append(errs, fmt.Sprintf("github redirect: %v", sanitizeHTTPError(redirErr)))
	}
	if apiErr != nil {
		errs = append(errs, fmt.Sprintf("github api: %v", sanitizeHTTPError(apiErr)))
	}

	l := i18n.ResolveLang(o.Lang)
	return "", wrapNetworkError(fmt.Errorf(i18n.CatFor(l, "updater.updater_fetch.failed_to_fetch_latest_release_info"), strings.Join(errs, "; ")))
}

func extractTagFromURL(rawURL string) (string, error) {
	m := releaseTagRe.FindStringSubmatch(rawURL)
	if len(m) < 2 {
		return "", fmt.Errorf("no /releases/tag/ segment in %q", rawURL)
	}
	unescaped, err := url.PathUnescape(m[1])
	if err != nil {
		unescaped = m[1]
	}
	return EnsureTag(unescaped)
}

func fetchTagViaRedirect(ctx context.Context, o Options, targetURL string, timeout time.Duration) (string, error) {
	resp, err := doWithProxyDirectFallback(ctx, o, targetURL, timeout, cloneClientWithoutRedirect, nil)
	if err != nil {
		return "", err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := resp.Header.Get("Location")
		if tag, err := extractTagFromURL(loc); err == nil {
			return tag, nil
		}
		return "", fmt.Errorf("unexpected redirect location: %q", loc)
	}
	if resp.StatusCode == http.StatusOK && resp.Request != nil && resp.Request.URL != nil {
		if tag, err := extractTagFromURL(resp.Request.URL.String()); err == nil {
			return tag, nil
		}
	}
	return "", fmt.Errorf("HTTP %d", resp.StatusCode)
}

func fetchTagViaAPI(ctx context.Context, o Options, apiURL string, timeout time.Duration) (string, error) {
	resp, err := doWithProxyDirectFallback(
		ctx, o, apiURL, timeout,
		func(c *http.Client) *http.Client { return withHTTPSRedirectGuard(c, o.HTTPClientFactory == nil) },
		func(req *http.Request) { req.Header.Set("Accept", "application/vnd.github+json") },
	)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var payload struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return "", err
	}
	return EnsureTag(payload.TagName)
}

// FetchLatestBetaTag discovers the active semantic version published in the rolling `beta`
// GitHub Pre-release channel exclusively via official GitHub HTTPS endpoints (HIGH-02):
//  1. Official `releases/download/beta/version.txt` (zero API quota cost),
//  2. Official GitHub Releases API `/repos/<repo>/releases/tags/beta` (release name / asset filenames).
func FetchLatestBetaTag(ctx context.Context, opts Options) (string, error) {
	o := opts.withDefaults()
	verURL := fmt.Sprintf("%s/%s/releases/download/%s/version.txt", o.GitHubBaseURL, o.Repo, url.PathEscape(BetaChannelTag))
	apiURL := fmt.Sprintf("%s/repos/%s/releases/tags/%s", o.APIBaseURL, o.Repo, url.PathEscape(BetaChannelTag))

	tag, verErr, apiErr, apiRan := raceHedged(
		ctx,
		latestTagHedgeDelay,
		func(rctx context.Context) (string, error) {
			if o.HTTPClientFactory == nil && !strings.HasPrefix(strings.ToLower(verURL), "https://") {
				return "", fmt.Errorf("refusing non-HTTPS beta version URL")
			}
			return fetchBetaVersionFile(rctx, o, verURL, latestTagFetchTimeout)
		},
		func(rctx context.Context) (string, error) {
			if o.HTTPClientFactory == nil && !strings.HasPrefix(strings.ToLower(apiURL), "https://") {
				return "", fmt.Errorf("refusing non-HTTPS beta API URL")
			}
			return fetchBetaTagViaAPI(rctx, o, apiURL, latestTagFetchTimeout)
		},
	)
	if verErr == nil && tag != "" {
		return tag, nil
	}
	if apiRan && apiErr == nil && tag != "" {
		return tag, nil
	}

	var errs []string
	if verErr != nil {
		errs = append(errs, fmt.Sprintf("beta version.txt: %v", sanitizeHTTPError(verErr)))
	}
	if apiErr != nil {
		errs = append(errs, fmt.Sprintf("beta release api: %v", sanitizeHTTPError(apiErr)))
	}

	l := i18n.ResolveLang(o.Lang)
	return "", wrapNetworkError(fmt.Errorf(i18n.CatFor(l, "updater.updater_fetch.failed_to_fetch_beta_channel_info_s"), strings.Join(errs, "; ")))
}

func fetchBetaVersionFile(ctx context.Context, o Options, rawURL string, timeout time.Duration) (string, error) {
	resp, err := doWithProxyDirectFallback(
		ctx, o, rawURL, timeout,
		func(c *http.Client) *http.Client { return withHTTPSRedirectGuard(c, o.HTTPClientFactory == nil) },
		nil,
	)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n")[0])
	return EnsureTag(line)
}

func extractSemVerTagFromText(text string) (string, bool) {
	cleaned := strings.TrimSpace(text)
	lower := strings.ToLower(cleaned)
	for _, suffix := range []string{"-unsigned.ipa", ".ipa", ".apk", ".tar.gz", ".zip"} {
		if strings.HasSuffix(lower, suffix) {
			cleaned = cleaned[:len(cleaned)-len(suffix)]
			break
		}
	}
	m := semverTagExtractRe.FindString(cleaned)
	if m == "" {
		return "", false
	}
	tag, err := EnsureTag(m)
	if err != nil {
		return "", false
	}
	return tag, true
}

func fetchBetaTagViaAPI(ctx context.Context, o Options, apiURL string, timeout time.Duration) (string, error) {
	resp, err := doWithProxyDirectFallback(
		ctx, o, apiURL, timeout,
		func(c *http.Client) *http.Client { return withHTTPSRedirectGuard(c, o.HTTPClientFactory == nil) },
		func(req *http.Request) {
			req.Header.Set("Accept", "application/vnd.github+json")
			req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		},
	)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Name   string `json:"name"`
		Assets []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return "", err
	}
	if tag, ok := extractSemVerTagFromText(payload.Name); ok {
		return tag, nil
	}
	for _, a := range payload.Assets {
		if tag, ok := extractSemVerTagFromText(a.Name); ok {
			return tag, nil
		}
	}
	return "", fmt.Errorf("beta release metadata missing semantic version")
}

// ParseChecksums parses sha256sum output ("<64-hex>  <filename>" or "<64-hex> *<filename>").
func ParseChecksums(r io.Reader) map[string]string {
	result := make(map[string]string)
	scanner := bufio.NewScanner(io.LimitReader(r, 1<<20))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(fields[0]))
		if !sha256HexRe.MatchString(hash) {
			continue
		}
		name := strings.TrimSpace(fields[1])
		name = strings.TrimPrefix(name, "*")
		name = strings.TrimPrefix(name, "./")
		name = filepath.Base(name)
		if name != "" && name != "." {
			result[name] = hash
		}
	}
	return result
}

// FetchChecksums fetches SHA-256 verification digests exclusively from official GitHub HTTPS
// endpoints (HIGH-02):
//  1. Official `checksums.txt` on github.com (zero API quota cost, 12s timeout),
//  2. Hedged official GitHub Releases API `assets[].digest` on api.github.com (starts immediately
//     if checksums.txt fails, or concurrently after checksumsHedgeDelay if checksums.txt stalls),
//  3. One retry of official `checksums.txt` with a wider 18s timeout on transient errors
//     (e.g. shared NAT/VPN IP hitting API rate limits while the CDN was temporarily slow).
//
// Third-party mirrors are intentionally never queried for checksums so a compromised mirror cannot
// serve both a tampered archive and matching checksums.
func FetchChecksums(ctx context.Context, tag string, opts Options) (map[string]string, bool, error) {
	o := opts.withDefaults()
	ghURL := fmt.Sprintf("%s/%s/releases/download/%s/checksums.txt", o.GitHubBaseURL, o.Repo, url.PathEscape(tag))
	if o.HTTPClientFactory == nil && !strings.HasPrefix(strings.ToLower(ghURL), "https://") {
		return nil, false, fmt.Errorf("refusing non-HTTPS checksum URL: %s", ghURL)
	}

	// 1 & 2. Primary official checksums.txt hedged with official Release API `assets[].digest`.
	sums, firstErr, apiErr, apiRan := raceHedged(
		ctx,
		checksumsHedgeDelay,
		func(rctx context.Context) (map[string]string, error) {
			return fetchChecksumsFromURL(rctx, o, ghURL, checksumsPrimaryTimeout)
		},
		func(rctx context.Context) (map[string]string, error) {
			return fetchChecksumsFromReleaseAPI(rctx, o, tag, checksumsAPITimeout)
		},
	)
	if len(sums) > 0 && (firstErr == nil || (apiRan && apiErr == nil)) {
		return sums, true, nil
	}
	if ctx.Err() != nil {
		if firstErr == nil {
			firstErr = ctx.Err()
		}
		return nil, false, fmt.Errorf("official checksums.txt fetch failed: %w", sanitizeHTTPError(firstErr))
	}

	// 3. Retry official checksums.txt once with a wider timeout on transient errors.
	lastErr := firstErr
	if !errors.Is(firstErr, errNotFound) && waitWithContext(ctx, checksumsRetryBackoff) {
		retrySums, retryErr := fetchChecksumsFromURL(ctx, o, ghURL, checksumsRetryTimeout)
		if retryErr == nil && len(retrySums) > 0 {
			return retrySums, true, nil
		}
		if retryErr != nil {
			lastErr = retryErr
		}
	}

	if errors.Is(lastErr, errNotFound) && (apiErr == nil || errors.Is(apiErr, errNotFound)) {
		return nil, false, fmt.Errorf("official release %s is missing checksums.txt", tag)
	}
	if lastErr != nil && apiErr != nil {
		return nil, false, fmt.Errorf("official checksums.txt fetch failed: %w (github api fallback: %v)", sanitizeHTTPError(lastErr), sanitizeHTTPError(apiErr))
	}
	if lastErr != nil {
		return nil, false, fmt.Errorf("official checksums.txt fetch failed: %w", sanitizeHTTPError(lastErr))
	}
	return nil, false, fmt.Errorf("checksums.txt unavailable")
}

func fetchChecksumsFromURL(ctx context.Context, o Options, rawURL string, timeout time.Duration) (map[string]string, error) {
	resp, err := doWithProxyDirectFallback(
		ctx, o, rawURL, timeout,
		func(c *http.Client) *http.Client { return withHTTPSRedirectGuard(c, o.HTTPClientFactory == nil) },
		nil,
	)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	sums := ParseChecksums(resp.Body)
	if len(sums) == 0 {
		return nil, fmt.Errorf("no valid checksum entries")
	}
	return sums, nil
}

func fetchChecksumsFromReleaseAPI(ctx context.Context, o Options, tag string, timeout time.Duration) (map[string]string, error) {
	apiURL := fmt.Sprintf("%s/repos/%s/releases/tags/%s", o.APIBaseURL, o.Repo, url.PathEscape(tag))
	if o.HTTPClientFactory == nil && !strings.HasPrefix(strings.ToLower(apiURL), "https://") {
		return nil, fmt.Errorf("refusing non-HTTPS release API URL: %s", apiURL)
	}
	resp, err := doWithProxyDirectFallback(
		ctx, o, apiURL, timeout,
		func(c *http.Client) *http.Client { return withHTTPSRedirectGuard(c, o.HTTPClientFactory == nil) },
		func(req *http.Request) {
			req.Header.Set("Accept", "application/vnd.github+json")
			req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		},
	)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var payload struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, err
	}
	if gotTag := strings.TrimSpace(payload.TagName); gotTag != "" && !strings.EqualFold(NormalizeVersion(gotTag), NormalizeVersion(tag)) {
		return nil, fmt.Errorf("release API tag mismatch: got %q, want %q", gotTag, tag)
	}

	sums := make(map[string]string, len(payload.Assets))
	for _, asset := range payload.Assets {
		name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(asset.Name), "\\", "/"))
		if name == "" || name == "." || name == "/" {
			continue
		}
		hash, ok := parseSHA256Digest(asset.Digest)
		if !ok {
			continue
		}
		sums[name] = hash
	}
	if len(sums) == 0 {
		return nil, fmt.Errorf("no valid sha256 asset digests in release API")
	}
	return sums, nil
}

func parseSHA256Digest(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < 7 || !strings.EqualFold(trimmed[:7], "sha256:") {
		return "", false
	}
	hash := strings.ToLower(strings.TrimSpace(trimmed[7:]))
	if !sha256HexRe.MatchString(hash) {
		return "", false
	}
	return hash, true
}

func sanitizeRedirectURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	cp := *u
	cp.User = nil
	cp.RawQuery = ""
	cp.Fragment = ""
	return cp.String()
}

func enforceHTTPSRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("refusing redirect to non-HTTPS URL: %s", sanitizeRedirectURL(req.URL))
	}
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(req.URL.Hostname())), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return fmt.Errorf("refusing redirect to local host: %s", host)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if isNonPublicUpdaterAddr(addr) {
			return fmt.Errorf("refusing redirect to non-public IP: %s", addr.Unmap().String())
		}
	}
	return nil
}

func withHTTPSRedirectGuard(base *http.Client, enforce bool) *http.Client {
	if !enforce || base == nil {
		return base
	}
	cp := *base
	cp.CheckRedirect = enforceHTTPSRedirect
	return &cp
}

func sanitizeHTTPError(err error) error {
	if err == nil {
		return nil
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if u, parseErr := url.Parse(urlErr.URL); parseErr == nil && u.RawQuery != "" {
			u.RawQuery = ""
			return fmt.Errorf("%s %q: %w", urlErr.Op, u.String(), urlErr.Err)
		}
	}
	return err
}

type networkError struct {
	err error
}

func (e *networkError) Error() string { return e.err.Error() }
func (e *networkError) Unwrap() error { return e.err }

func wrapNetworkError(err error) error {
	if err == nil {
		return nil
	}
	return &networkError{err: err}
}

// IsNetworkError reports whether an updater error was caused by network connectivity,
// proxy routing, or reaching remote GitHub/mirror sources (as opposed to local
// permissions, invalid version syntax, or binary replacement errors).
func IsNetworkError(err error) bool {
	if err == nil {
		return false
	}
	var netWrap *networkError
	if errors.As(err, &netWrap) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

func waitWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// ResolveExecutablePath resolves the real on-disk executable path (following symlinks).
func ResolveExecutablePath(override string) (string, error) {
	return resolveExecutablePathForLang(override, i18n.GetLang())
}

func resolveExecutablePathForLang(override, lang string) (string, error) {
	l := i18n.ResolveLang(lang)
	exePath := strings.TrimSpace(override)
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf(i18n.CatFor(l, "updater.updater_fetch.failed_to_locate_current_executable"), err)
		}
	}
	resolved, err := filepath.EvalSymlinks(exePath)
	if err == nil && resolved != "" {
		exePath = resolved
	}
	abs, err := filepath.Abs(exePath)
	if err == nil {
		exePath = abs
	}
	return exePath, nil
}

func checkDirWritable(dir string) error {
	probe, err := os.CreateTemp(dir, ".mgy-write-check-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

// IsHomebrewManagedPath reports whether a resolved executable path lives inside a
// Homebrew Cellar or opt directory (macOS Apple Silicon/Intel or Linuxbrew).
// Callers should resolve symlinks (e.g. via ResolveExecutablePath) first so that
// standalone installs symlinked into /opt/homebrew/bin or /usr/local/bin by install.sh
// are not misclassified as Homebrew-managed.
func IsHomebrewManagedPath(execPath string) bool {
	trimmed := strings.TrimSpace(execPath)
	if trimmed == "" {
		return false
	}
	norm := strings.ToLower(filepath.ToSlash(filepath.Clean(trimmed)))
	return strings.Contains(norm, "/cellar/") ||
		strings.Contains(norm, "/homebrew/opt/") ||
		strings.Contains(norm, "/.linuxbrew/opt/") ||
		strings.Contains(norm, "/linuxbrew/opt/")
}

// IsWinGetManagedPath reports whether a resolved executable path lives inside a
