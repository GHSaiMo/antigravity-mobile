package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/procutil"
)

const (
	DefaultRepo          = "GHSaiMo/antigravity-mobile"
	DefaultGitHubBaseURL = "https://github.com"
	DefaultAPIBaseURL    = "https://api.github.com"
	BetaChannelTag       = "beta"

	maxBinarySizeBytes  = 256 * 1024 * 1024 // 256 MiB safety cap
	maxArchiveSizeBytes = 256 * 1024 * 1024 // 256 MiB safety cap
	userAgent           = "Multigravity-Updater/1.0"

	latestTagFetchTimeout         = 10 * time.Second
	checksumsPrimaryTimeout       = 12 * time.Second
	checksumsAPITimeout           = 12 * time.Second
	checksumsRetryTimeout         = 18 * time.Second
	defaultDownloadAttemptTimeout = 75 * time.Second
	defaultDownloadStallTimeout   = 12 * time.Second
	defaultDownloadMinSpeedBytes  = 24 * 1024 // 24 KiB/s
	defaultDownloadLowSpeedGrace  = 15 * time.Second
	defaultDownloadProgressPeriod = 500 * time.Millisecond
)

// DefaultMirrorPrefixes mirrors the download strategy used by scripts/install.sh and internal/tunnel/cloudflare.go.
var DefaultMirrorPrefixes = []string{
	"https://ghfast.top/",
	"https://ghproxy.net/",
}

var (
	// ErrInvalidVersion indicates a malformed version/tag argument passed to updater.Run or EnsureTag.
	ErrInvalidVersion = errors.New("invalid version")
	// ErrBinaryLocked indicates the target executable (or its Windows .old backup) is locked by a running process.
	ErrBinaryLocked = errors.New("binary locked")
	// ErrPermissionDenied indicates the target install directory cannot be written due to OS permissions.
	ErrPermissionDenied = errors.New("permission denied")
)

type sentinelWrappedError struct {
	sentinel error
	err      error
}

func (e *sentinelWrappedError) Error() string   { return e.err.Error() }
func (e *sentinelWrappedError) Unwrap() []error { return []error{e.sentinel, e.err} }

func wrapSentinelError(sentinel, err error) error {
	if err == nil {
		return nil
	}
	return &sentinelWrappedError{sentinel: sentinel, err: err}
}

var (
	repoPattern           = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	sha256HexRe           = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	releaseTagRe          = regexp.MustCompile(`/releases/tag/([^/?#]+)`)
	semverTagExtractRe    = regexp.MustCompile(`\bv?\d+\.\d+\.\d+(?:-[A-Za-z0-9._-]+)?\b`)
	errNotFound           = errors.New("not found")
	checksumsRetryBackoff = 500 * time.Millisecond
	latestTagHedgeDelay   = 2500 * time.Millisecond
	checksumsHedgeDelay   = 2500 * time.Millisecond

	preferredDownloadSourceMu     sync.RWMutex
	preferredDownloadSourceByBase = map[string]string{}
)

// Options configures an update check or self-update run.
type Options struct {
	CurrentVersion string
	TargetVersion  string // Optional specific version/tag (e.g. "v1.2.0"); empty means latest release (or rolling beta when Beta is true).
	Beta           bool   // Track the rolling Beta Pre-release channel ("beta"); automatically switches to Stable if Stable is newer.
	Repo           string // Defaults to MULTIGRAVITY_REPO or DefaultRepo.
	CheckOnly      bool   // Only check for updates without downloading or replacing.
	Force          bool   // Reinstall even if already on the target/latest version.
	TargetPath     string // Optional override for executable path (defaults to current binary).
	Out            io.Writer
	Lang           string                     // Optional UI language ("zh", "zh-Hant", "en", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"); empty falls back to gateway i18n.GetLang().
	OnProgress     func(stage, detail string) // Optional stage callback ("checking", "downloading", "verifying", "replacing").

	// Overridable fields for testing and platform simulation.
	GOOS                        string
	GOARCH                      string
	GitHubBaseURL               string
	APIBaseURL                  string
	MirrorPrefixes              []string
	HTTPClientFactory           func(rawURL string, timeout time.Duration) *http.Client
	SkipVerifyExec              bool
	SkipDarwinSign              bool
	DownloadAttemptTimeout      time.Duration // Per-source total timeout (default 75s).
	DownloadStallTimeout        time.Duration // Abort a source if no bytes arrive for this duration (default 12s).
	DownloadMinSpeedBytesPerSec int64         // Minimum sustained average speed after grace period (default 24 KiB/s).
	DownloadLowSpeedGrace       time.Duration // Warm-up window before enforcing DownloadMinSpeedBytesPerSec (default 15s).
	ProgressInterval            time.Duration // Minimum interval between live downloading OnProgress updates (default 500ms).
}

// Result describes the outcome of a Run invocation.
type Result struct {
	CurrentVersion   string
	LatestVersion    string
	Tag              string
	ReleaseTag       string // GitHub Release tag used for asset downloads (e.g. "beta" or "v1.3.3").
	AssetName        string
	DownloadURL      string
	TargetPath       string
	Updated          bool
	UpToDate         bool
	ChecksumVerified bool
	ChecksumSkipped  bool
}

// RepoFromEnv returns MULTIGRAVITY_REPO if valid, otherwise DefaultRepo.
func RepoFromEnv() string {
	raw := strings.TrimSpace(os.Getenv("MULTIGRAVITY_REPO"))
	if raw != "" && repoPattern.MatchString(raw) && !strings.Contains(raw, "..") {
		return raw
	}
	return DefaultRepo
}

func (o *Options) withDefaults() Options {
	cp := *o
	if cp.Repo == "" {
		cp.Repo = RepoFromEnv()
	}
	if cp.GOOS == "" {
		cp.GOOS = runtime.GOOS
	}
	if cp.GOARCH == "" {
		cp.GOARCH = runtime.GOARCH
	}
	if cp.GitHubBaseURL == "" {
		cp.GitHubBaseURL = DefaultGitHubBaseURL
	}
	cp.GitHubBaseURL = strings.TrimRight(cp.GitHubBaseURL, "/")
	if cp.APIBaseURL == "" {
		cp.APIBaseURL = DefaultAPIBaseURL
	}
	cp.APIBaseURL = strings.TrimRight(cp.APIBaseURL, "/")
	if cp.MirrorPrefixes == nil {
		cp.MirrorPrefixes = append([]string(nil), DefaultMirrorPrefixes...)
	}
	if cp.Out == nil {
		cp.Out = os.Stdout
	}
	if cp.DownloadAttemptTimeout <= 0 {
		cp.DownloadAttemptTimeout = defaultDownloadAttemptTimeout
	}
	if cp.DownloadStallTimeout <= 0 {
		cp.DownloadStallTimeout = defaultDownloadStallTimeout
	}
	if cp.DownloadMinSpeedBytesPerSec <= 0 {
		cp.DownloadMinSpeedBytesPerSec = defaultDownloadMinSpeedBytes
	}
	if cp.DownloadLowSpeedGrace <= 0 {
		cp.DownloadLowSpeedGrace = defaultDownloadLowSpeedGrace
	}
	if cp.ProgressInterval <= 0 {
		cp.ProgressInterval = defaultDownloadProgressPeriod
	}
	return cp
}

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
			return nil, fmt.Errorf(i18n.T20For(l,
				"暂不支持 Linux %s 架构的预编译包",
				"暫不支援 Linux %s 架構的預編譯套件",
				"prebuilt binary for Linux %s is not supported yet",
				"Linux %s 向けのビルド済みパッケージは未対応です",
				"Linux %s mimarisi için önceden derlenmiş paket henüz desteklenmiyor",
				"chưa hỗ trợ gói biên dịch sẵn cho Linux %s",
				"Linux %s 아키텍처용 사전 빌드 패키지는 아직 지원하지 않아요",
				"binário pré-compilado para Linux %s ainda não é suportado",
				"готовый бинарный файл для Linux %s пока не поддерживается",
				"el binario precompilado para Linux %s aún no es compatible",
				"vorkompilierte Binärdatei für Linux %s wird noch nicht unterstützt",
				"le binaire précompilé pour Linux %s n'est pas encore pris en charge",
				"biner pra-kompilasi untuk Linux %s belum didukung",
				"ยังไม่รองรับไบนารีที่คอมไพล์ล่วงหน้าสำหรับ Linux %s",
				"il binario precompilato per Linux %s non è ancora supportato",
				"gotowy plik binarny dla Linux %s nie jest jeszcze obsługiwany",
				"الملف التنفيذي الجاهز لـ Linux %s غير مدعوم بعد",
				"готовий бінарний файл для Linux %s поки не підтримується",
				"קובץ בינארי מוכן מראש עבור Linux %s אינו נתמך עדיין",
				"binari prabina untuk Linux %s belum disokong lagi",
			), goarch)
		}
	case "windows":
		switch goarch {
		case "amd64", "arm64":
			return []string{"multigravity-windows-amd64.zip"}, nil
		default:
			return nil, fmt.Errorf(i18n.T20For(l,
				"暂不支持 Windows %s 架构的预编译包",
				"暫不支援 Windows %s 架構的預編譯套件",
				"prebuilt binary for Windows %s is not supported yet",
				"Windows %s 向けのビルド済みパッケージは未対応です",
				"Windows %s mimarisi için önceden derlenmiş paket henüz desteklenmiyor",
				"chưa hỗ trợ gói biên dịch sẵn cho Windows %s",
				"Windows %s 아키텍처용 사전 빌드 패키지는 아직 지원하지 않아요",
				"binário pré-compilado para Windows %s ainda não é suportado",
				"готовый бинарный файл для Windows %s пока не поддерживается",
				"el binario precompilado para Windows %s aún no es compatible",
				"vorkompilierte Binärdatei für Windows %s wird noch nicht unterstützt",
				"le binaire précompilé pour Windows %s n'est pas encore pris en charge",
				"biner pra-kompilasi untuk Windows %s belum didukung",
				"ยังไม่รองรับไบนารีที่คอมไพล์ล่วงหน้าสำหรับ Windows %s",
				"il binario precompilato per Windows %s non è ancora supportato",
				"gotowy plik binarny dla Windows %s nie jest jeszcze obsługiwany",
				"الملف التنفيذي الجاهز لـ Windows %s غير مدعوم بعد",
				"готовий бінарний файл для Windows %s поки не підтримується",
				"קובץ בינארי מוכן מראש עבור Windows %s אינו נתמך עדיין",
				"binari prabina untuk Windows %s belum disokong lagi",
			), goarch)
		}
	default:
		return nil, fmt.Errorf(i18n.T20For(l,
			"暂不支持 %s/%s 平台的自动更新",
			"暫不支援 %s/%s 平台的自動更新",
			"auto-update is not supported on %s/%s",
			"%s/%s プラットフォームの自動更新は未対応です",
			"%s/%s platformunda otomatik güncelleme desteklenmiyor",
			"không hỗ trợ tự động cập nhật trên nền tảng %s/%s",
			"%s/%s 플랫폼에서는 자동 업데이트를 지원하지 않아요",
			"atualização automática não é suportada em %s/%s",
			"автообновление для платформы %s/%s не поддерживается",
			"la actualización automática no es compatible con %s/%s",
			"automatisches Update wird für %s/%s nicht unterstützt",
			"la mise à jour automatique n'est pas prise en charge sur %s/%s",
			"pembaruan otomatis tidak didukung pada %s/%s",
			"ไม่รองรับการอัปเดตอัตโนมัติบน %s/%s",
			"l'aggiornamento automatico non è supportato su %s/%s",
			"automatyczna aktualizacja nie jest obsługiwana na %s/%s",
			"التحديث التلقائي غير مدعوم على %s/%s",
			"автооновлення на платформі %s/%s не підтримується",
			"עדכון אוטומטי אינו נתמך ב-%s/%s",
			"kemas kini automatik tidak disokong pada %s/%s",
		), goos, goarch)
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
	return "", wrapNetworkError(fmt.Errorf(i18n.T20For(l,
		"无法获取最新版本信息 (%s)",
		"無法取得最新版本資訊 (%s)",
		"failed to fetch latest release info (%s)",
		"最新バージョン情報を取得できませんでした (%s)",
		"en son sürüm bilgisi alınamadı (%s)",
		"không thể lấy thông tin phiên bản mới nhất (%s)",
		"최신 버전 정보를 가져오지 못했어요 (%s)",
		"falha ao obter informações da versão mais recente (%s)",
		"не удалось получить сведения о последнем релизе (%s)",
		"no se pudo obtener información de la última versión (%s)",
		"Informationen zur neuesten Version konnten nicht abgerufen werden (%s)",
		"impossible de récupérer les informations de la dernière version (%s)",
		"gagal mengambil informasi rilis terbaru (%s)",
		"ดึงข้อมูลเวอร์ชันล่าสุดไม่สำเร็จ (%s)",
		"impossibile recuperare le informazioni sull'ultima versione (%s)",
		"nie udało się pobrać informacji o najnowszej wersji (%s)",
		"فشل جلب معلومات أحدث إصدار (%s)",
		"не вдалося отримати відомості про останній випуск (%s)",
		"שליפת פרטי הגרסה האחרונה נכשלה (%s)",
		"gagal mendapatkan maklumat keluaran terkini (%s)",
	), strings.Join(errs, "; ")))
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
	return "", wrapNetworkError(fmt.Errorf(i18n.T20For(l,
		"无法获取测试版通道信息 (%s)",
		"無法取得測試版通道資訊 (%s)",
		"failed to fetch beta channel info (%s)",
		"ベータチャンネル情報を取得できませんでした (%s)",
		"beta kanalı bilgisi alınamadı (%s)",
		"không thể lấy thông tin kênh thử nghiệm (%s)",
		"베타 채널 정보를 가져오지 못했어요 (%s)",
		"falha ao obter informações do canal beta (%s)",
		"не удалось получить сведения о бета-канале (%s)",
		"no se pudo obtener información del canal beta (%s)",
		"Informationen zum Beta-Kanal konnten nicht abgerufen werden (%s)",
		"impossible de récupérer les informations du canal bêta (%s)",
		"gagal mengambil informasi kanal beta (%s)",
		"ดึงข้อมูลช่องเบต้าไม่สำเร็จ (%s)",
		"impossibile recuperare le informazioni del canale beta (%s)",
		"nie udało się pobrać informacji o kanale beta (%s)",
		"فشل جلب معلومات قناة Beta (%s)",
		"не вдалося отримати відомості про бета-канал (%s)",
		"שליפת פרטי ערוץ ה-Beta נכשלה (%s)",
		"gagal mendapatkan maklumat saluran beta (%s)",
	), strings.Join(errs, "; ")))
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

func enforceHTTPSRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("refusing redirect to non-HTTPS URL: %s", req.URL.String())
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
	exePath := strings.TrimSpace(override)
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf(i18n.T20(
				"无法定位当前可执行文件路径: %w",
				"無法定位目前執行檔路徑: %w",
				"failed to locate current executable path: %w",
				"現在の実行ファイルパスを特定できませんでした: %w",
				"mevcut çalıştırılabilir dosya yolu bulunamadı: %w",
				"không thể xác định đường dẫn tệp thực thi hiện tại: %w",
				"현재 실행 파일 경로를 찾을 수 없어요: %w",
				"falha ao localizar o caminho do executável atual: %w",
				"не удалось определить путь к текущему исполняемому файлу: %w",
				"no se pudo localizar la ruta del ejecutable actual: %w",
				"aktueller Pfad der ausführbaren Datei konnte nicht ermittelt werden: %w",
				"impossible de localiser le chemin de l'exécutable actuel : %w",
				"gagal menemukan lokasi file eksekusi saat ini: %w",
				"ไม่พบเส้นทางไฟล์โปรแกรมปัจจุบัน: %w",
				"impossibile individuare il percorso dell'eseguibile corrente: %w",
				"nie udało się ustalić ścieżki bieżącego pliku wykonywalnego: %w",
				"فشل تحديد مسار الملف التنفيذي الحالي: %w",
				"не вдалося визначити шлях до поточного виконуваного файлу: %w",
				"איתור נתיב קובץ ההרצה הנוכחי נכשל: %w",
				"gagal mengesan laluan fail boleh laksana semasa: %w",
			), err)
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
// Windows Package Manager (WinGet) portable package or links directory.
func IsWinGetManagedPath(execPath string) bool {
	trimmed := strings.TrimSpace(execPath)
	if trimmed == "" {
		return false
	}
	norm := strings.ToLower(strings.ReplaceAll(trimmed, "\\", "/"))
	return strings.Contains(norm, "/microsoft/winget/packages/") ||
		strings.Contains(norm, "/microsoft/winget/links/")
}

// SelfUpdateCapability reports whether the running mgy binary can safely self-update in place.
type SelfUpdateCapability struct {
	CanUpdate     bool
	Reason        string
	TargetPath    string
	Dir           string
	InstallMethod string // "standalone" | "homebrew" | "winget" | "dev" | "go_run" | "readonly" | "unsupported"
}

// InspectSelfUpdateCapability checks platform support, binary path, and directory writability
// without performing any network request.
func InspectSelfUpdateCapability(targetPathOverride, currentVersion string) SelfUpdateCapability {
	return InspectSelfUpdateCapabilityForLang(targetPathOverride, currentVersion, i18n.GetLang())
}

// InspectSelfUpdateCapabilityForLang checks self-update capability and formats Reason for lang.
func InspectSelfUpdateCapabilityForLang(targetPathOverride, currentVersion, lang string) SelfUpdateCapability {
	l := i18n.ResolveLang(lang)
	if _, err := assetCandidatesForLang(runtime.GOOS, runtime.GOARCH, l); err != nil {
		return SelfUpdateCapability{
			CanUpdate:     false,
			Reason:        err.Error(),
			InstallMethod: "unsupported",
		}
	}
	targetPath, err := ResolveExecutablePath(targetPathOverride)
	if err != nil {
		return SelfUpdateCapability{
			CanUpdate:     false,
			Reason:        err.Error(),
			InstallMethod: "unsupported",
		}
	}
	targetDir := filepath.Dir(targetPath)
	cap := SelfUpdateCapability{
		CanUpdate:     true,
		TargetPath:    targetPath,
		Dir:           targetDir,
		InstallMethod: "standalone",
	}

	slashPath := filepath.ToSlash(targetPath)
	if strings.Contains(slashPath, "/go-build") {
		cap.CanUpdate = false
		cap.InstallMethod = "go_run"
		cap.Reason = i18n.T20For(l,
			"当前为临时编译运行实例（go run），请在电脑端手动更新",
			"目前為暫時編譯執行執行個體（go run），請在電腦端手動更新",
			"Running from a temporary build (go run). Please update manually on your computer.",
			"一時ビルド（go run）で実行中のため、PC側で手動更新してください。",
			"Geçici derleme (go run) üzerinden çalışıyor. Lütfen bilgisayarınızdan elle güncelleyin.",
			"Đang chạy từ bản build tạm thời (go run). Hãy cập nhật thủ công trên máy tính.",
			"임시 빌드(go run)로 실행 중이에요. 컴퓨터에서 직접 업데이트해 주세요.",
			"Executando a partir de um build temporário (go run). Atualize manualmente no computador.",
			"Запущено из временной сборки (go run). Обновите вручную на компьютере.",
			"Se ejecuta desde una compilación temporal (go run). Actualiza manualmente en tu equipo.",
			"Läuft über einen temporären Build (go run). Bitte manuell auf dem Computer aktualisieren.",
			"Exécuté depuis une compilation temporaire (go run). Veuillez mettre à jour manuellement sur votre ordinateur.",
			"Berjalan dari build sementara (go run). Silakan perbarui secara manual di komputer Anda.",
			"กำลังรันจากบิลด์ชั่วคราว (go run) โปรดอัปเดตด้วยตนเองบนคอมพิวเตอร์ของคุณ",
			"In esecuzione da una build temporanea (go run). Aggiorna manualmente sul computer.",
			"Uruchomiono z tymczasowej kompilacji (go run). Zaktualizuj ręcznie na komputerze.",
			"يعمل من بناء مؤقت (go run). يرجى التحديث يدوياً على حاسوبك.",
			"Запущено з тимчасової збірки (go run). Оновіть вручну на комп'ютері.",
			"פועל מבנייה זמנית (go run). נא לעדכן ידנית במחשב.",
			"Berjalan daripada binaan sementara (go run). Sila kemas kini secara manual di komputer anda.",
		)
		return cap
	}
	if strings.EqualFold(strings.TrimSpace(currentVersion), "dev") {
		cap.CanUpdate = false
		cap.InstallMethod = "dev"
		cap.Reason = i18n.T20For(l,
			"当前为开发版构建，请在电脑端手动更新",
			"目前為開發版建置，請在電腦端手動更新",
			"Running a development build. Please update manually on your computer.",
			"開発ビルドのため、PC側で手動更新してください。",
			"Geliştirme derlemesi çalışıyor. Lütfen bilgisayarınızdan elle güncelleyin.",
			"Đang chạy bản phát triển (dev). Hãy cập nhật thủ công trên máy tính.",
			"개발 빌드를 실행 중이에요. 컴퓨터에서 직접 업데이트해 주세요.",
			"Executando um build de desenvolvimento. Atualize manualmente no computador.",
			"Запущена сборка для разработки. Обновите вручную на компьютере.",
			"Se ejecuta una compilación de desarrollo. Actualiza manualmente en tu equipo.",
			"Entwicklungs-Build aktiv. Bitte manuell auf dem Computer aktualisieren.",
			"Compilation de développement active. Veuillez mettre à jour manuellement sur votre ordinateur.",
			"Menjalankan build pengembangan. Silakan perbarui secara manual di komputer Anda.",
			"กำลังรันบิลด์สำหรับนักพัฒนา โปรดอัปเดตด้วยตนเองบนคอมพิวเตอร์ของคุณ",
			"In esecuzione una build di sviluppo. Aggiorna manualmente sul computer.",
			"Uruchomiono kompilację deweloperską. Zaktualizuj ręcznie na komputerze.",
			"يعمل من بناء تطويري. يرجى التحديث يدوياً على حاسوبك.",
			"Запущено збірку для розробки. Оновіть вручну на комп'ютері.",
			"פועל מבניית פיתוח. נא לעדכן ידנית במחשב.",
			"Menjalankan binaan pembangunan. Sila kemas kini secara manual di komputer anda.",
		)
		return cap
	}
	if IsHomebrewManagedPath(targetPath) {
		cap.CanUpdate = false
		cap.InstallMethod = "homebrew"
		cap.Reason = i18n.T20For(l,
			"当前由 Homebrew 管理安装，请在电脑端执行 `brew upgrade mgy` 升级",
			"目前由 Homebrew 管理安裝，請在電腦端執行 `brew upgrade mgy` 升級",
			"Managed by Homebrew. Run `brew upgrade mgy` on your computer to upgrade.",
			"Homebrew で管理されているため、PC側で `brew upgrade mgy` を実行して更新してください。",
			"Homebrew tarafından yönetiliyor. Yükseltmek için bilgisayarınızda `brew upgrade mgy` çalıştırın.",
			"Được quản lý bởi Homebrew. Hãy chạy `brew upgrade mgy` trên máy tính để nâng cấp.",
			"Homebrew로 관리되고 있어요. 컴퓨터에서 `brew upgrade mgy`를 실행해 업그레이드해 주세요.",
			"Gerenciado pelo Homebrew. Execute `brew upgrade mgy` no computador para atualizar.",
			"Управляется Homebrew. Выполните `brew upgrade mgy` на компьютере для обновления.",
			"Gestionado por Homebrew. Ejecuta `brew upgrade mgy` en tu equipo para actualizar.",
			"Über Homebrew verwaltet. Führe `brew upgrade mgy` auf deinem Computer zum Aktualisieren aus.",
			"Géré par Homebrew. Exécutez `brew upgrade mgy` sur votre ordinateur pour mettre à jour.",
			"Dikelola oleh Homebrew. Jalankan `brew upgrade mgy` di komputer Anda untuk memperbarui.",
			"จัดการโดย Homebrew โปรดรัน `brew upgrade mgy` บนคอมพิวเตอร์ของคุณเพื่ออัปเกรด",
			"Gestito da Homebrew. Esegui `brew upgrade mgy` sul computer per aggiornare.",
			"Zarządzane przez Homebrew. Uruchom `brew upgrade mgy` na komputerze, aby zaktualizować.",
			"مُدار بواسطة Homebrew. نفّذ `brew upgrade mgy` على حاسوبك للترقية.",
			"Керується Homebrew. Запустіть `brew upgrade mgy` на комп'ютері для оновлення.",
			"מנוהל על ידי Homebrew. הריצו `brew upgrade mgy` במחשב כדי לשדרג.",
			"Diurus oleh Homebrew. Jalankan `brew upgrade mgy` di komputer anda untuk menaik taraf.",
		)
		return cap
	}
	if IsWinGetManagedPath(targetPath) {
		cap.CanUpdate = false
		cap.InstallMethod = "winget"
		cap.Reason = i18n.T20For(l,
			"当前由 WinGet 管理安装，请在电脑端执行 `winget upgrade GHSaiMo.Multigravity` 升级",
			"目前由 WinGet 管理安裝，請在電腦端執行 `winget upgrade GHSaiMo.Multigravity` 升級",
			"Managed by WinGet. Run `winget upgrade GHSaiMo.Multigravity` on your computer to upgrade.",
			"WinGet で管理されているため、PC側で `winget upgrade GHSaiMo.Multigravity` を実行して更新してください。",
			"WinGet tarafından yönetiliyor. Yükseltmek için bilgisayarınızda `winget upgrade GHSaiMo.Multigravity` çalıştırın.",
			"Được quản lý bởi WinGet. Hãy chạy `winget upgrade GHSaiMo.Multigravity` trên máy tính để nâng cấp.",
			"WinGet으로 관리되고 있어요. 컴퓨터에서 `winget upgrade GHSaiMo.Multigravity`를 실행해 업그레이드해 주세요.",
			"Gerenciado pelo WinGet. Execute `winget upgrade GHSaiMo.Multigravity` no computador para atualizar.",
			"Управляется WinGet. Выполните `winget upgrade GHSaiMo.Multigravity` на компьютере для обновления.",
			"Gestionado por WinGet. Ejecuta `winget upgrade GHSaiMo.Multigravity` en tu equipo para actualizar.",
			"Über WinGet verwaltet. Führe `winget upgrade GHSaiMo.Multigravity` auf deinem Computer zum Aktualisieren aus.",
			"Géré par WinGet. Exécutez `winget upgrade GHSaiMo.Multigravity` sur votre ordinateur pour mettre à jour.",
			"Dikelola oleh WinGet. Jalankan `winget upgrade GHSaiMo.Multigravity` di komputer Anda untuk memperbarui.",
			"จัดการโดย WinGet โปรดรัน `winget upgrade GHSaiMo.Multigravity` บนคอมพิวเตอร์ของคุณเพื่ออัปเกรด",
			"Gestito da WinGet. Esegui `winget upgrade GHSaiMo.Multigravity` sul computer per aggiornare.",
			"Zarządzane przez WinGet. Uruchom `winget upgrade GHSaiMo.Multigravity` na komputerze, aby zaktualizować.",
			"مُدار بواسطة WinGet. نفّذ `winget upgrade GHSaiMo.Multigravity` على حاسوبك للترقية.",
			"Керується WinGet. Запустіть `winget upgrade GHSaiMo.Multigravity` на комп'ютері для оновлення.",
			"מנוהל על ידי WinGet. הריצו `winget upgrade GHSaiMo.Multigravity` במחשב כדי לשדרג.",
			"Diurus oleh WinGet. Jalankan `winget upgrade GHSaiMo.Multigravity` di komputer anda untuk menaik taraf.",
		)
		return cap
	}
	if err := checkDirWritable(targetDir); err != nil {
		cap.CanUpdate = false
		cap.InstallMethod = "readonly"
		if runtime.GOOS != "windows" {
			cap.Reason = i18n.Sprintf20For(l,
				"目录 %s 无写入权限，请在电脑端执行 sudo mgy update",
				"目錄 %s 無寫入權限，請在電腦端執行 sudo mgy update",
				"Directory %s is not writable. Run `sudo mgy update` on your computer.",
				"ディレクトリ %s に書き込み権限がありません。PCで `sudo mgy update` を実行してください。",
				"%s dizini yazılabilir değil. Bilgisayarınızda `sudo mgy update` çalıştırın.",
				"Thư mục %s không có quyền ghi. Hãy chạy `sudo mgy update` trên máy tính.",
				"%s 디렉터리에 쓰기 권한이 없어요. 컴퓨터에서 `sudo mgy update`를 실행해 주세요.",
				"O diretório %s não tem permissão de gravação. Execute `sudo mgy update` no computador.",
				"Нет прав на запись в каталог %s. Выполните `sudo mgy update` на компьютере.",
				"El directorio %s no tiene permisos de escritura. Ejecuta `sudo mgy update` en tu equipo.",
				"Verzeichnis %s ist nicht beschreibbar. Führe `sudo mgy update` auf deinem Computer aus.",
				"Le répertoire %s n'est pas accessible en écriture. Exécutez `sudo mgy update` sur votre ordinateur.",
				"Direktori %s tidak dapat ditulis. Jalankan `sudo mgy update` di komputer Anda.",
				"ไม่สามารถเขียนลงโฟลเดอร์ %s ได้ โปรดรัน `sudo mgy update` บนคอมพิวเตอร์ของคุณ",
				"La directory %s non è scrivibile. Esegui `sudo mgy update` sul computer.",
				"Katalog %s nie ma uprawnień do zapisu. Uruchom `sudo mgy update` na komputerze.",
				"المجلد %s غير قابل للكتابة. نفّذ `sudo mgy update` على حاسوبك.",
				"Каталог %s недоступний для запису. Запустіть `sudo mgy update` на комп'ютері.",
				"התיקייה %s אינה ניתנת לכתיבה. הריצו `sudo mgy update` במחשב.",
				"Direktori %s tidak boleh ditulis. Jalankan `sudo mgy update` di komputer anda.",
				targetDir,
			)
		} else {
			cap.Reason = i18n.Sprintf20For(l,
				"目录 %s 无写入权限，请以管理员身份执行 mgy update",
				"目錄 %s 無寫入權限，請以管理員身分執行 mgy update",
				"Directory %s is not writable. Run `mgy update` as Administrator.",
				"ディレクトリ %s に書き込み権限がありません。管理者権限で `mgy update` を実行してください。",
				"%s dizini yazılabilir değil. Yönetici olarak `mgy update` çalıştırın.",
				"Thư mục %s không có quyền ghi. Hãy chạy `mgy update` với quyền Quản trị viên.",
				"%s 디렉터리에 쓰기 권한이 없어요. 관리자 권한으로 `mgy update`를 실행해 주세요.",
				"O diretório %s não tem permissão de gravação. Execute `mgy update` como Administrador.",
				"Нет прав на запись в каталог %s. Запустите `mgy update` от имени администратора.",
				"El directorio %s no tiene permisos de escritura. Ejecuta `mgy update` como administrador.",
				"Verzeichnis %s ist nicht beschreibbar. Führe `mgy update` als Administrator aus.",
				"Le répertoire %s n'est pas accessible en écriture. Exécutez `mgy update` en tant qu'administrateur.",
				"Direktori %s tidak dapat ditulis. Jalankan `mgy update` sebagai Administrator.",
				"ไม่สามารถเขียนลงโฟลเดอร์ %s ได้ โปรดรัน `mgy update` ในฐานะผู้ดูแลระบบ",
				"La directory %s non è scrivibile. Esegui `mgy update` come amministratore.",
				"Katalog %s nie ma uprawnień do zapisu. Uruchom `mgy update` jako administrator.",
				"المجلد %s غير قابل للكتابة. نفّذ `mgy update` كمسؤول.",
				"Каталог %s недоступний для запису. Запустіть `mgy update` від імені адміністратора.",
				"התיקייה %s אינה ניתנת לכתיבה. הריצו `mgy update` כמנהל מערכת.",
				"Direktori %s tidak boleh ditulis. Jalankan `mgy update` sebagai Pentadbir.",
				targetDir,
			)
		}
		return cap
	}
	return cap
}

func (o Options) emitProgress(stage, detail string) {
	if o.OnProgress != nil {
		o.OnProgress(stage, detail)
	}
}

// Run checks for updates and optionally downloads and atomically replaces the mgy binary.
func Run(ctx context.Context, opts Options) (*Result, error) {
	o := opts.withDefaults()
	l := i18n.ResolveLang(o.Lang)
	curVer := NormalizeVersion(o.CurrentVersion)

	var tag string
	var downloadTag string
	var err error
	targetTrimmed := strings.TrimSpace(o.TargetVersion)
	if strings.EqualFold(targetTrimmed, BetaChannelTag) {
		o.Beta = true
		targetTrimmed = ""
	}
	explicitTarget := targetTrimmed != ""

	if explicitTarget {
		tag, err = EnsureTag(targetTrimmed)
		if err != nil {
			return nil, fmt.Errorf(i18n.T20For(l,
				"版本号格式无效: %w",
				"版本號格式無效: %w",
				"invalid version format: %w",
				"バージョン形式が無効です: %w",
				"geçersiz sürüm biçimi: %w",
				"định dạng phiên bản không hợp lệ: %w",
				"버전 형식이 올바르지 않아요: %w",
				"formato de versão inválido: %w",
				"неверный формат версии: %w",
				"formato de versión no válido: %w",
				"ungültiges Versionsformat: %w",
				"format de version invalide : %w",
				"format versi tidak valid: %w",
				"รูปแบบเวอร์ชันไม่ถูกต้อง: %w",
				"formato versione non valido: %w",
				"nieprawidłowy format wersji: %w",
				"تنسيق إصدار غير صالح: %w",
				"недійсний формат версії: %w",
				"פורמט גרסה לא תקין: %w",
				"format versi tidak sah: %w",
			), err)
		}
		downloadTag = tag
	} else if o.Beta {
		o.emitProgress("checking", i18n.T20For(l,
			"正在检查 mgy 测试版通道 (Beta)...",
			"正在檢查 mgy 測試版通道 (Beta)...",
			"Checking mgy Beta channel...",
			"mgy ベータチャンネルを確認中...",
			"mgy Beta kanalı denetleniyor...",
			"Đang kiểm tra kênh Beta của mgy...",
			"mgy 베타 채널을 확인 중이에요...",
			"Verificando o canal Beta do mgy...",
			"Проверка бета-канала mgy...",
			"Comprobando el canal Beta de mgy...",
			"Suche im mgy-Beta-Kanal...",
			"Vérification du canal bêta de mgy...",
			"Memeriksa kanal Beta mgy...",
			"กำลังตรวจสอบช่องเบต้าของ mgy...",
			"Controllo del canale Beta di mgy...",
			"Sprawdzanie kanału Beta mgy...",
			"جارٍ التحقق من قناة mgy Beta...",
			"Перевірка бета-каналу mgy...",
			"בודק את ערוץ ה-Beta של mgy...",
			"Menyemak saluran Beta mgy...",
		))
		fmt.Fprintf(o.Out, i18n.T20For(l,
			"🧪 正在检查 Multigravity 测试版通道 (当前: v%s)...\n",
			"🧪 正在檢查 Multigravity 測試版通道 (目前: v%s)...\n",
			"🧪 Checking Multigravity Beta channel (current: v%s)...\n",
			"🧪 Multigravity ベータチャンネルを確認中 (現在: v%s)...\n",
			"🧪 Multigravity Beta kanalı denetleniyor (mevcut: v%s)...\n",
			"🧪 Đang kiểm tra kênh Beta của Multigravity (hiện tại: v%s)...\n",
			"🧪 Multigravity 베타 채널 확인 중 (현재: v%s)...\n",
			"🧪 Verificando canal Beta do Multigravity (atual: v%s)...\n",
			"🧪 Проверка бета-канала Multigravity (текущая: v%s)...\n",
			"🧪 Comprobando canal Beta de Multigravity (actual: v%s)...\n",
			"🧪 Multigravity-Beta-Kanal wird geprüft (aktuell: v%s)...\n",
			"🧪 Vérification du canal bêta de Multigravity (actuelle : v%s)...\n",
			"🧪 Memeriksa kanal Beta Multigravity (saat ini: v%s)...\n",
			"🧪 กำลังตรวจสอบช่องเบต้าของ Multigravity (ปัจจุบัน: v%s)...\n",
			"🧪 Controllo del canale Beta di Multigravity (attuale: v%s)...\n",
			"🧪 Sprawdzanie kanału Beta Multigravity (obecna: v%s)...\n",
			"🧪 جارٍ التحقق من قناة Multigravity Beta (الحالي: v%s)...\n",
			"🧪 Перевірка бета-каналу Multigravity (поточна: v%s)...\n",
			"🧪 בודק את ערוץ ה-Beta של Multigravity (נוכחית: v%s)...\n",
			"🧪 Menyemak saluran Beta Multigravity (semasa: v%s)...\n",
		), curVer)
		betaTag, betaErr := FetchLatestBetaTag(ctx, o)
		stableTag, stableErr := FetchLatestTag(ctx, o)
		if betaErr != nil {
			if stableErr == nil {
				fmt.Fprintf(o.Out, i18n.T20For(l,
					"ℹ️ 当前未发现活跃测试版，将使用最新正式版 %s。\n",
					"ℹ️ 目前未發現活躍測試版，將使用最新正式版 %s。\n",
					"ℹ️ No active beta build found; using latest stable release %s.\n",
					"ℹ️ アクティブなベータ版が見つからないため、最新安定版 %s を使用します。\n",
					"ℹ️ Etkin beta derlemesi bulunamadı; en son kararlı sürüm %s kullanılıyor.\n",
					"ℹ️ Không tìm thấy bản beta đang hoạt động; sử dụng bản ổn định mới nhất %s.\n",
					"ℹ️ 활성 베타 빌드가 없어 최신 안정판 %s을(를) 사용합니다.\n",
					"ℹ️ Nenhuma versão beta ativa encontrada; usando a versão estável mais recente %s.\n",
					"ℹ️ Активная бета-сборка не найдена; используется последний стабильный релиз %s.\n",
					"ℹ️ No se encontró una compilación beta activa; se usará la versión estable %s.\n",
					"ℹ️ Kein aktiver Beta-Build gefunden; neueste stabile Version %s wird verwendet.\n",
					"ℹ️ Aucune version bêta active trouvée ; utilisation de la dernière version stable %s.\n",
					"ℹ️ Tidak ada build beta aktif; menggunakan rilis stabil terbaru %s.\n",
					"ℹ️ ไม่พบบิลด์เบต้าที่ใช้งานอยู่ จะใช้เวอร์ชันเสถียรล่าสุด %s แทน\n",
					"ℹ️ Nessuna build beta attiva trovata; verrà usata l'ultima versione stabile %s.\n",
					"ℹ️ Nie znaleziono aktywnej wersji beta; zostanie użyte najnowsze stabilne wydanie %s.\n",
					"ℹ️ لم يتم العثور على نسخة Beta نشطة؛ سيتم استخدام أحدث إصدار مستقر %s.\n",
					"ℹ️ Активної бета-збірки не знайдено; використовується останній стабільний випуск %s.\n",
					"ℹ️ לא נמצאה בניית Beta פעילה; נעשה שימוש בגרסה היציבה האחרונה %s.\n",
					"ℹ️ Tiada binaan beta aktif ditemui; menggunakan keluaran stabil terkini %s.\n",
				), stableTag)
				tag = stableTag
				downloadTag = stableTag
			} else {
				return nil, betaErr
			}
		} else if stableErr == nil && CompareVersions(stableTag, betaTag) >= 0 {
			fmt.Fprintf(o.Out, i18n.T20For(l,
				"ℹ️ 最新正式版 %s 已高于测试版 %s，自动切换至正式版。\n",
				"ℹ️ 最新正式版 %s 已高於測試版 %s，自動切換至正式版。\n",
				"ℹ️ Stable release %s is newer than beta %s; using Stable.\n",
				"ℹ️ 安定版 %s はベータ版 %s より新しいため、安定版を使用します。\n",
				"ℹ️ Kararlı sürüm %s, beta %s sürümünden daha yeni; kararlı sürüm kullanılıyor.\n",
				"ℹ️ Bản ổn định %s mới hơn bản beta %s; tự động dùng bản ổn định.\n",
				"ℹ️ 안정판 %s이(가) 베타 %s보다 최신이어서 안정판을 사용합니다.\n",
				"ℹ️ A versão estável %s é mais recente que a beta %s; usando a versão estável.\n",
				"ℹ️ Стабильный релиз %s новее беты %s; используется стабильная версия.\n",
				"ℹ️ La versión estable %s es más reciente que la beta %s; se usará la estable.\n",
				"ℹ️ Stabile Version %s ist neuer als Beta %s; stabile Version wird verwendet.\n",
				"ℹ️ La version stable %s est plus récente que la bêta %s ; passage sur Stable.\n",
				"ℹ️ Rilis stabil %s lebih baru daripada beta %s; menggunakan versi Stabil.\n",
				"ℹ️ เวอร์ชันเสถียร %s ใหม่กว่าเบต้า %s จะใช้เวอร์ชันเสถียรแทน\n",
				"ℹ️ La versione stabile %s è più recente della beta %s; verrà usata la versione stabile.\n",
				"ℹ️ Stabilne wydanie %s jest nowsze niż beta %s; zostanie użyta wersja stabilna.\n",
				"ℹ️ الإصدار المستقر %s أحدث من Beta %s؛ سيتم استخدام Stable.\n",
				"ℹ️ Стабільний випуск %s новіший за бету %s; використовується стабільна версія.\n",
				"ℹ️ הגרסה היציבה %s חדשה יותר מ-Beta %s; נעשה שימוש ב-Stable.\n",
				"ℹ️ Keluaran stabil %s lebih baharu daripada beta %s; menggunakan versi Stabil.\n",
			), stableTag, betaTag)
			tag = stableTag
			downloadTag = stableTag
		} else {
			tag = betaTag
			downloadTag = BetaChannelTag
		}
	} else {
		o.emitProgress("checking", i18n.T20For(l,
			"正在检查 mgy 最新版本...",
			"正在檢查 mgy 最新版本...",
			"Checking for latest mgy version...",
			"mgy の最新バージョンを確認中...",
			"En son mgy sürümü denetleniyor...",
			"Đang kiểm tra phiên bản mgy mới nhất...",
			"최신 mgy 버전을 확인 중이에요...",
			"Verificando a versão mais recente do mgy...",
			"Проверка последней версии mgy...",
			"Buscando la última versión de mgy...",
			"Suche nach der neuesten mgy-Version...",
			"Recherche de la dernière version de mgy...",
			"Memeriksa versi mgy terbaru...",
			"กำลังตรวจสอบเวอร์ชันล่าสุดของ mgy...",
			"Ricerca dell'ultima versione di mgy...",
			"Sprawdzanie najnowszej wersji mgy...",
			"جارٍ التحقق من أحدث إصدار لـ mgy...",
			"Перевірка останньої версії mgy...",
			"בודק את הגרסה האחרונה של mgy...",
			"Menyemak versi mgy terkini...",
		))
		fmt.Fprintf(o.Out, i18n.T20For(l,
			"🔍 正在检查 Multigravity 最新版本 (当前: v%s)...\n",
			"🔍 正在檢查 Multigravity 最新版本 (目前: v%s)...\n",
			"🔍 Checking for latest Multigravity version (current: v%s)...\n",
			"🔍 Multigravity の最新バージョンを確認中 (現在: v%s)...\n",
			"🔍 En son Multigravity sürümü denetleniyor (mevcut: v%s)...\n",
			"🔍 Đang kiểm tra phiên bản Multigravity mới nhất (hiện tại: v%s)...\n",
			"🔍 Multigravity 최신 버전 확인 중 (현재: v%s)...\n",
			"🔍 Verificando a versão mais recente do Multigravity (atual: v%s)...\n",
			"🔍 Проверка последней версии Multigravity (текущая: v%s)...\n",
			"🔍 Buscando la última versión de Multigravity (actual: v%s)...\n",
			"🔍 Suche nach der neuesten Multigravity-Version (aktuell: v%s)...\n",
			"🔍 Recherche de la dernière version de Multigravity (actuelle : v%s)...\n",
			"🔍 Memeriksa versi terbaru Multigravity (saat ini: v%s)...\n",
			"🔍 กำลังตรวจสอบเวอร์ชันล่าสุดของ Multigravity (ปัจจุบัน: v%s)...\n",
			"🔍 Ricerca dell'ultima versione di Multigravity (attuale: v%s)...\n",
			"🔍 Sprawdzanie najnowszej wersji Multigravity (obecna: v%s)...\n",
			"🔍 جارٍ التحقق من أحدث إصدار لـ Multigravity (الحالي: v%s)...\n",
			"🔍 Перевірка останньої версії Multigravity (поточна: v%s)...\n",
			"🔍 בודק את הגרסה האחרונה של Multigravity (נוכחית: v%s)...\n",
			"🔍 Menyemak versi Multigravity terkini (semasa: v%s)...\n",
		), curVer)
		tag, err = FetchLatestTag(ctx, o)
		if err != nil {
			return nil, err
		}
		downloadTag = tag
	}

	latestVer := NormalizeVersion(tag)
	res := &Result{
		CurrentVersion: curVer,
		LatestVersion:  latestVer,
		Tag:            tag,
		ReleaseTag:     downloadTag,
	}

	if !explicitTarget {
		res.UpToDate = !IsNewer(tag, curVer)
	} else {
		res.UpToDate = CompareVersions(tag, curVer) == 0
	}

	if o.CheckOnly {
		return res, nil
	}
	if res.UpToDate && !o.Force {
		return res, nil
	}

	targetPath, err := ResolveExecutablePath(o.TargetPath)
	if err != nil {
		return nil, err
	}
	res.TargetPath = targetPath
	targetDir := filepath.Dir(targetPath)

	// Fail fast before downloading if the install directory is not writable.
	if err := checkDirWritable(targetDir); err != nil {
		permDenied := isOSPermissionDeniedErrno(err)
		var outErr error
		if o.GOOS != "windows" {
			outErr = fmt.Errorf(i18n.T20For(l,
				"目标目录 %s 无写入权限 (%v)，请检查权限或使用 sudo mgy update 重试",
				"目標目錄 %s 無寫入權限 (%v)，請檢查權限或使用 sudo mgy update 重試",
				"target directory %s is not writable (%v); check permissions or retry with sudo mgy update",
				"対象ディレクトリ %s に書き込み権限がありません (%v)。権限を確認するか sudo mgy update を試してください",
				"hedef dizin %s yazılabilir değil (%v); izinleri kontrol edin veya sudo mgy update ile tekrar deneyin",
				"thư mục đích %s không có quyền ghi (%v); kiểm tra quyền hoặc thử lại với sudo mgy update",
				"대상 디렉터리 %s에 쓰기 권한이 없어요 (%v). 권한을 확인하거나 sudo mgy update로 다시 시도해 주세요",
				"o diretório de destino %s não tem permissão de gravação (%v); verifique as permissões ou tente com sudo mgy update",
				"нет прав на запись в каталог %s (%v); проверьте права или повторите с sudo mgy update",
				"el directorio de destino %s no tiene permisos de escritura (%v); comprueba los permisos o reintenta con sudo mgy update",
				"Zielverzeichnis %s ist nicht beschreibbar (%v); Berechtigungen prüfen oder mit sudo mgy update wiederholen",
				"le répertoire cible %s n'est pas accessible en écriture (%v) ; vérifiez les permissions ou réessayez avec sudo mgy update",
				"direktori tujuan %s tidak dapat ditulis (%v); periksa izin atau coba lagi dengan sudo mgy update",
				"โฟลเดอร์ปลายทาง %s ไม่มีสิทธิ์เขียน (%v) โปรดตรวจสอบสิทธิ์หรือลองใหม่ด้วย sudo mgy update",
				"la directory di destinazione %s non è scrivibile (%v); verifica i permessi o riprova con sudo mgy update",
				"katalog docelowy %s nie ma uprawnień do zapisu (%v); sprawdź uprawnienia lub ponów za pomocą sudo mgy update",
				"المجلد المستهدف %s غير قابل للكتابة (%v)؛ تحقق من الأذونات أو أعد المحاولة عبر sudo mgy update",
				"цільовий каталог %s недоступний для запису (%v); перевірте права або повторіть із sudo mgy update",
				"תיקיית היעד %s אינה ניתנת לכתיבה (%v); בדקו הרשאות או נסו שוב עם sudo mgy update",
				"direktori sasaran %s tidak boleh ditulis (%v); semak kebenaran atau cuba lagi dengan sudo mgy update",
			), targetDir, err)
		} else {
			outErr = fmt.Errorf(i18n.T20For(l,
				"目标目录 %s 无写入权限: %w",
				"目標目錄 %s 無寫入權限: %w",
				"target directory %s is not writable: %w",
				"対象ディレクトリ %s に書き込み権限がありません: %w",
				"hedef dizin %s yazılabilir değil: %w",
				"thư mục đích %s không có quyền ghi: %w",
				"대상 디렉터리 %s에 쓰기 권한이 없어요: %w",
				"o diretório de destino %s não tem permissão de gravação: %w",
				"нет прав на запись в каталог %s: %w",
				"el directorio de destino %s no tiene permisos de escritura: %w",
				"Zielverzeichnis %s ist nicht beschreibbar: %w",
				"le répertoire cible %s n'est pas accessible en écriture : %w",
				"direktori tujuan %s tidak dapat ditulis: %w",
				"โฟลเดอร์ปลายทาง %s ไม่มีสิทธิ์เขียน: %w",
				"la directory di destinazione %s non è scrivibile: %w",
				"katalog docelowy %s nie ma uprawnień do zapisu: %w",
				"المجلد المستهدف %s غير قابل للكتابة: %w",
				"цільовий каталог %s недоступний для запису: %w",
				"תיקיית היעד %s אינה ניתנת לכתיבה: %w",
				"direktori sasaran %s tidak boleh ditulis: %w",
			), targetDir, err)
		}
		if permDenied {
			return nil, wrapSentinelError(ErrPermissionDenied, outErr)
		}
		return nil, outErr
	}

	// Best-effort cleanup of leftover backup from a previous Windows self-update.
	_ = os.Remove(targetPath + ".old")

	assets, err := assetCandidatesForLang(o.GOOS, o.GOARCH, l)
	if err != nil {
		return nil, err
	}

	if explicitTarget {
		fmt.Fprintf(o.Out, i18n.T20For(l,
			"📦 准备安装目标版本: %s (当前: v%s)\n",
			"📦 準備安裝目標版本: %s (目前: v%s)\n",
			"📦 Preparing target version: %s (current: v%s)\n",
			"📦 対象バージョンをインストール準備中: %s (現在: v%s)\n",
			"📦 Hedef sürüm hazırlanıyor: %s (mevcut: v%s)\n",
			"📦 Đang chuẩn bị cài đặt phiên bản: %s (hiện tại: v%s)\n",
			"📦 대상 버전 설치 준비 중: %s (현재: v%s)\n",
			"📦 Preparando versão de destino: %s (atual: v%s)\n",
			"📦 Подготовка целевой версии: %s (текущая: v%s)\n",
			"📦 Preparando versión objetivo: %s (actual: v%s)\n",
			"📦 Zielversion wird vorbereitet: %s (aktuell: v%s)\n",
			"📦 Préparation de la version cible : %s (actuelle : v%s)\n",
			"📦 Menyiapkan versi target: %s (saat ini: v%s)\n",
			"📦 กำลังเตรียมเวอร์ชันเป้าหมาย: %s (ปัจจุบัน: v%s)\n",
			"📦 Preparazione della versione richiesta: %s (attuale: v%s)\n",
			"📦 Przygotowywanie docelowej wersji: %s (obecna: v%s)\n",
			"📦 جارٍ تجهيز الإصدار المستهدف: %s (الحالي: v%s)\n",
			"📦 Підготовка цільової версії: %s (поточна: v%s)\n",
			"📦 מכין את גרסת היעד: %s (נוכחית: v%s)\n",
			"📦 Menyediakan versi sasaran: %s (semasa: v%s)\n",
		), tag, curVer)
	} else if o.Force && res.UpToDate {
		fmt.Fprintf(o.Out, i18n.T20For(l,
			"🔄 强制重新安装当前版本: %s\n",
			"🔄 強制重新安裝目前版本: %s\n",
			"🔄 Reinstalling current version: %s\n",
			"🔄 現在のバージョンを強制再インストール: %s\n",
			"🔄 Mevcut sürüm yeniden yükleniyor: %s\n",
			"🔄 Đang cài đặt lại phiên bản hiện tại: %s\n",
			"🔄 현재 버전 재설치 중: %s\n",
			"🔄 Reinstalando a versão atual: %s\n",
			"🔄 Переустановка текущей версии: %s\n",
			"🔄 Reinstalando la versión actual: %s\n",
			"🔄 Aktuelle Version wird neu installiert: %s\n",
			"🔄 Réinstallation de la version actuelle : %s\n",
			"🔄 Memasang ulang versi saat ini: %s\n",
			"🔄 กำลังติดตั้งเวอร์ชันปัจจุบันใหม่: %s\n",
			"🔄 Reinstallazione della versione attuale: %s\n",
			"🔄 Ponowna instalacja bieżącej wersji: %s\n",
			"🔄 جارٍ إعادة تثبيت الإصدار الحالي: %s\n",
			"🔄 Повторне встановлення поточної версії: %s\n",
			"🔄 מתקין מחדש את הגרסה הנוכחית: %s\n",
			"🔄 Memasang semula versi semasa: %s\n",
		), tag)
	} else {
		fmt.Fprintf(o.Out, i18n.T20For(l,
			"🆕 发现新版本: %s (当前: v%s)\n",
			"🆕 發現新版本: %s (目前: v%s)\n",
			"🆕 New version available: %s (current: v%s)\n",
			"🆕 新しいバージョンが見つかりました: %s (現在: v%s)\n",
			"🆕 Yeni sürüm mevcut: %s (mevcut: v%s)\n",
			"🆕 Có phiên bản mới: %s (hiện tại: v%s)\n",
			"🆕 새 버전 발견: %s (현재: v%s)\n",
			"🆕 Nova versão disponível: %s (atual: v%s)\n",
			"🆕 Доступна новая версия: %s (текущая: v%s)\n",
			"🆕 Nueva versión disponible: %s (actual: v%s)\n",
			"🆕 Neue Version verfügbar: %s (aktuell: v%s)\n",
			"🆕 Nouvelle version disponible : %s (actuelle : v%s)\n",
			"🆕 Versi baru tersedia: %s (saat ini: v%s)\n",
			"🆕 พบเวอร์ชันใหม่: %s (ปัจจุบัน: v%s)\n",
			"🆕 Nuova versione disponibile: %s (attuale: v%s)\n",
			"🆕 Dostępna nowa wersja: %s (obecna: v%s)\n",
			"🆕 يتوفر إصدار جديد: %s (الحالي: v%s)\n",
			"🆕 Доступна нова версія: %s (поточна: v%s)\n",
			"🆕 גרסה חדשה זמינה: %s (נוכחית: v%s)\n",
			"🆕 Versi baharu tersedia: %s (semasa: v%s)\n",
		), tag, curVer)
	}

	o.emitProgress("checking", i18n.Sprintf20For(l,
		"正在获取 %s 安全校验清单...",
		"正在取得 %s 安全驗證清單...",
		"Fetching official SHA-256 checksums for %s...",
		"%s の公式チェックサムを取得中...",
		"%s için resmi SHA-256 sağlama toplamları alınıyor...",
		"Đang tải danh sách kiểm tra SHA-256 cho %s...",
		"%s의 공식 SHA-256 체크섬을 가져오는 중...",
		"Obtendo checksums SHA-256 oficiais de %s...",
		"Получение официальных контрольных сумм SHA-256 для %s...",
		"Obteniendo sumas SHA-256 oficiales para %s...",
		"Offizielle SHA-256-Prüfsummen für %s werden abgerufen...",
		"Récupération des sommes SHA-256 officielles pour %s...",
		"Mengambil checksum SHA-256 resmi untuk %s...",
		"กำลังดึงค่าตรวจสอบ SHA-256 อย่างเป็นทางการสำหรับ %s...",
		"Recupero dei checksum SHA-256 ufficiali per %s...",
		"Pobieranie oficjalnych sum kontrolnych SHA-256 dla %s...",
		"جارٍ جلب قيم SHA-256 الرسمية لـ %s...",
		"Отримання офіційних контрольних сум SHA-256 для %s...",
		"מביא סיכומי ביקורת SHA-256 רשמיים עבור %s...",
		"Mendapatkan jumlah semak SHA-256 rasmi untuk %s...",
		tag,
	))

	checksums, hasChecksums, checksumErr := FetchChecksums(ctx, downloadTag, o)
	if checksumErr != nil || !hasChecksums || len(checksums) == 0 {
		return nil, wrapNetworkError(fmt.Errorf(i18n.T20For(l,
			"安全校验失败: 无法从 GitHub 官方 HTTPS 源获取版本 %s 的 checksums.txt (%v)，已中止未校验更新",
			"安全驗證失敗: 無法從 GitHub 官方 HTTPS 來源取得版本 %s 的 checksums.txt (%v)，已中止未驗證更新",
			"security verification failed: unable to fetch official checksums.txt for %s (%v); unverified update aborted",
			"セキュリティ検証に失敗: GitHub 公式 HTTPS から %s の checksums.txt を取得できませんでした (%v)。更新を中止しました",
			"güvenlik doğrulaması başarısız: %s için resmi checksums.txt alınamadı (%v); doğrulanmamış güncelleme iptal edildi",
			"xác minh bảo mật thất bại: không thể tải checksums.txt chính thức từ GitHub cho %s (%v); đã hủy cập nhật",
			"보안 검증 실패: %s용 공식 checksums.txt를 가져올 수 없어요 (%v). 검증되지 않은 업데이트를 중단했어요",
			"falha na verificação de segurança: não foi possível obter checksums.txt oficial para %s (%v); atualização cancelada",
			"ошибка проверки безопасности: не удалось получить официальный checksums.txt для %s (%v); обновление отменено",
			"error de verificación de seguridad: no se pudo obtener checksums.txt oficial para %s (%v); actualización cancelada",
			"Sicherheitsprüfung fehlgeschlagen: Offizielle checksums.txt für %s nicht abrufbar (%v); ungeprüftes Update abgebrochen",
			"échec de la vérification de sécurité : impossible de récupérer le fichier checksums.txt officiel pour %s (%v) ; mise à jour non vérifiée annulée",
			"verifikasi keamanan gagal: tidak dapat mengambil checksums.txt resmi untuk %s (%v); pembaruan tanpa verifikasi dibatalkan",
			"การตรวจสอบความปลอดภัยล้มเหลว: ไม่สามารถดึง checksums.txt อย่างเป็นทางการสำหรับ %s (%v) ยกเลิกการอัปเดตที่ไม่ได้รับการยืนยันแล้ว",
			"verifica di sicurezza non riuscita: impossibile recuperare checksums.txt ufficiale per %s (%v); aggiornamento non verificato annullato",
			"weryfikacja bezpieczeństwa nie powiodła się: nie można pobrać oficjalnego pliku checksums.txt dla %s (%v); niezweryfikowana aktualizacja została przerwana",
			"فشل التحقق الأمني: تعذّر جلب checksums.txt الرسمي لـ %s (%v)؛ تم إلغاء التحديث غير المتحقق منه",
			"перевірка безпеки не вдалася: не вдалося отримати офіційний checksums.txt для %s (%v); неперевірене оновлення скасовано",
			"אימות האבטחה נכשל: לא ניתן להביא את קובץ checksums.txt הרשמי עבור %s (%v); העדכון שלא אומת בוטל",
			"pengesahan keselamatan gagal: tidak dapat mendapatkan checksums.txt rasmi untuk %s (%v); kemas kini tidak disahkan dibatalkan",
		), tag, checksumErr))
	}

	tmpDir, err := os.MkdirTemp("", "mgy-update-*")
	if err != nil {
		return nil, fmt.Errorf(i18n.T20For(l,
			"创建临时目录失败: %w",
			"建立暫存目錄失敗: %w",
			"failed to create temp directory: %w",
			"一時ディレクトリの作成に失敗しました: %w",
			"geçici dizin oluşturulamadı: %w",
			"không thể tạo thư mục tạm: %w",
			"임시 디렉터리를 생성하지 못했어요: %w",
			"falha ao criar diretório temporário: %w",
			"не удалось создать временный каталог: %w",
			"no se pudo crear el directorio temporal: %w",
			"temporäres Verzeichnis konnte nicht erstellt werden: %w",
			"impossible de créer le répertoire temporaire : %w",
			"gagal membuat direktori sementara: %w",
			"สร้างโฟลเดอร์ชั่วคราวไม่สำเร็จ: %w",
			"impossibile creare la directory temporanea: %w",
			"nie udało się utworzyć katalogu tymczasowego: %w",
			"فشل إنشاء مجلد مؤقت: %w",
			"не вдалося створити тимчасовий каталог: %w",
			"יצירת התיקייה הזמנית נכשלה: %w",
			"gagal mencipta direktori sementara: %w",
		), err)
	}
	defer os.RemoveAll(tmpDir)

	var lastErr error
	var sourceErrs []string
	for _, asset := range assets {
		expected, ok := checksums[asset]
		if !ok || expected == "" {
			lastErr = fmt.Errorf(i18n.T20For(l,
				"官方 checksums.txt 中缺少资产 %s 的 SHA-256 记录",
				"官方 checksums.txt 中缺少檔案 %s 的 SHA-256 紀錄",
				"official checksums.txt is missing SHA-256 entry for %s",
				"公式 checksums.txt に %s の SHA-256 エントリがありません",
				"resmi checksums.txt dosyasında %s için SHA-256 kaydı eksik",
				"checksums.txt chính thức thiếu mã SHA-256 cho %s",
				"공식 checksums.txt에 %s의 SHA-256 항목이 없어요",
				"o arquivo checksums.txt oficial não contém o SHA-256 de %s",
				"в официальном checksums.txt отсутствует SHA-256 для %s",
				"falta la entrada SHA-256 para %s en checksums.txt oficial",
				"offizielle checksums.txt enthält keinen SHA-256-Eintrag für %s",
				"le fichier checksums.txt officiel ne contient pas d'entrée SHA-256 pour %s",
				"checksums.txt resmi tidak memiliki entri SHA-256 untuk %s",
				"checksums.txt อย่างเป็นทางการไม่มีรายการ SHA-256 สำหรับ %s",
				"il file checksums.txt ufficiale non contiene la voce SHA-256 per %s",
				"oficjalny plik checksums.txt nie zawiera wpisu SHA-256 dla %s",
				"يفتقد ملف checksums.txt الرسمي إلى إدخال SHA-256 لـ %s",
				"в офіційному checksums.txt відсутній запис SHA-256 для %s",
				"קובץ checksums.txt הרשמי חסר רשומת SHA-256 עבור %s",
				"checksums.txt rasmi tidak mempunyai entri SHA-256 untuk %s",
			), asset)
			continue
		}

		ghURL := fmt.Sprintf("%s/%s/releases/download/%s/%s", o.GitHubBaseURL, o.Repo, url.PathEscape(downloadTag), asset)
		urls := prioritizeWorkingDownloadURLs(o.GitHubBaseURL, ghURL, buildDownloadURLs(ghURL, o.MirrorPrefixes, o.Lang))

		for idx, rawURL := range urls {
			if ctx.Err() != nil {
				lastErr = ctx.Err()
				break
			}
			if o.HTTPClientFactory == nil && !strings.HasPrefix(strings.ToLower(rawURL), "https://") {
				lastErr = fmt.Errorf(i18n.T20For(l,
					"拒绝非 HTTPS 下载源: %s",
					"拒絕非 HTTPS 下載來源: %s",
					"refusing non-HTTPS download source: %s",
					"非 HTTPS のダウンロード元を拒否しました: %s",
					"HTTPS olmayan indirme kaynağı reddedildi: %s",
					"từ chối nguồn tải không phải HTTPS: %s",
					"HTTPS가 아닌 다운로드 소스를 거부했어요: %s",
					"fonte de download sem HTTPS recusada: %s",
					"отклонён источник загрузки без HTTPS: %s",
					"se rechazó una fuente de descarga sin HTTPS: %s",
					"Nicht-HTTPS-Downloadquelle abgelehnt: %s",
					"source de téléchargement non HTTPS refusée : %s",
					"menolak sumber unduhan non-HTTPS: %s",
					"ปฏิเสธแหล่งดาวน์โหลดที่ไม่ใช่ HTTPS: %s",
					"sorgente di download non HTTPS rifiutata: %s",
					"odrzucono źródło pobierania bez HTTPS: %s",
					"تم رفض مصدر تنزيل لا يستخدم HTTPS: %s",
					"відхилено джерело завантаження без HTTPS: %s",
					"מסרב למקור הורדה שאינו HTTPS: %s",
					"menolak sumber muat turun bukan HTTPS: %s",
				), rawURL)
				continue
			}
			sourceDesc := i18n.T20For(l, "加速镜像站", "加速鏡像站", "mirror", "ミラー", "yansı", "máy chủ gương", "미러", "espelho", "зеркала", "espejo", "Mirror", "miroir", "mirror", "มิร์เรอร์", "mirror", "mirrora", "خادم مرآة", "дзеркала", "שרת מראה", "cermin")
			if rawURL == ghURL {
				sourceDesc = i18n.T20For(l, "GitHub 官方源", "GitHub 官方來源", "GitHub", "GitHub 公式", "GitHub", "GitHub", "GitHub 공식", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub", "GitHub")
			}
			fmt.Fprintf(o.Out, i18n.T20For(l,
				"📥 尝试从%s下载 %s...\n",
				"📥 嘗試從%s下載 %s...\n",
				"📥 Downloading %s from %s...\n",
				"📥 %s から %s をダウンロード中...\n",
				"📥 %s üzerinden %s indiriliyor...\n",
				"📥 Đang tải %s từ %s...\n",
				"📥 %s에서 %s 다운로드 중...\n",
				"📥 Baixando %s de %s...\n",
				"📥 Загрузка %s из %s...\n",
				"📥 Descargando %s desde %s...\n",
				"📥 Lade %s von %s herunter...\n",
				"📥 Téléchargement de %s depuis %s...\n",
				"📥 Mengunduh %s dari %s...\n",
				"📥 กำลังดาวน์โหลด %s จาก %s...\n",
				"📥 Download di %s da %s...\n",
				"📥 Pobieranie %s z %s...\n",
				"📥 جارٍ تنزيل %s من %s...\n",
				"📥 Завантаження %s із %s...\n",
				"📥 מוריד את %s מ-%s...\n",
				"📥 Memuat turun %s daripada %s...\n",
			), assetOrSourceFirst(l, sourceDesc, asset), assetOrSourceSecond(l, sourceDesc, asset))

			rawProgressMsg := i18n.Sprintf20For(l,
				"正在从%s下载 %s...",
				"正在從%s下載 %s...",
				"Downloading %s from %s...",
				"%s から %s をダウンロード中...",
				"%s üzerinden %s indiriliyor...",
				"Đang tải %s từ %s...",
				"%s에서 %s 다운로드 중...",
				"Baixando %s de %s...",
				"Загрузка %s из %s...",
				"Descargando %s desde %s...",
				"Lade %s von %s herunter...",
				"Téléchargement de %s depuis %s...",
				"Mengunduh %s dari %s...",
				"กำลังดาวน์โหลด %s จาก %s...",
				"Download di %s da %s...",
				"Pobieranie %s z %s...",
				"جارٍ تنزيل %s من %s...",
				"Завантаження %s із %s...",
				"מוריד את %s מ-%s...",
				"Memuat turun %s daripada %s...",
				assetOrSourceFirst(l, sourceDesc, tag), assetOrSourceSecond(l, sourceDesc, tag),
			)
			progressBase := strings.TrimSuffix(rawProgressMsg, "...")
			if len(urls) > 1 {
				progressBase = fmt.Sprintf("%s (%d/%d)", progressBase, idx+1, len(urls))
				o.emitProgress("downloading", progressBase+"...")
			} else {
				o.emitProgress("downloading", rawProgressMsg)
			}

			archivePath := filepath.Join(tmpDir, asset)
			_ = os.Remove(archivePath)

			gotHash, err := downloadFileWithSHA256(ctx, o, rawURL, archivePath, func(downloaded, total int64, bytesPerSec float64) {
				o.emitProgress("downloading", progressBase+formatDownloadProgressSuffix(downloaded, total, bytesPerSec))
			})
			if err != nil {
				fmt.Fprintf(o.Out, i18n.T20For(l,
					"⚠️  下载失败 (%v)，自动切换备用源...\n",
					"⚠️  下載失敗 (%v)，自動切換備用來源...\n",
					"⚠️  Download failed (%v), trying next source...\n",
					"⚠️  ダウンロード失敗 (%v)、次のソースへ切り替えます...\n",
					"⚠️  İndirme başarısız (%v), sonraki kaynak deneniyor...\n",
					"⚠️  Tải thất bại (%v), đang thử nguồn dự phòng...\n",
					"⚠️  다운로드 실패 (%v), 다음 소스로 전환 중...\n",
					"⚠️  Falha no download (%v), tentando próxima fonte...\n",
					"⚠️  Ошибка загрузки (%v), пробуем следующий источник...\n",
					"⚠️  Error de descarga (%v), probando siguiente fuente...\n",
					"⚠️  Download fehlgeschlagen (%v), nächste Quelle wird versucht...\n",
					"⚠️  Échec du téléchargement (%v), essai de la source suivante...\n",
					"⚠️  Unduhan gagal (%v), mencoba sumber berikutnya...\n",
					"⚠️  ดาวน์โหลดไม่สำเร็จ (%v) กำลังลองแหล่งถัดไป...\n",
					"⚠️  Download non riuscito (%v), passaggio alla sorgente successiva...\n",
					"⚠️  Pobieranie nie powiodło się (%v), próba kolejnego źródła...\n",
					"⚠️  فشل التنزيل (%v)، جارٍ تجربة المصدر التالي...\n",
					"⚠️  Помилка завантаження (%v), перехід до наступного джерела...\n",
					"⚠️  ההורדה נכשלה (%v), מנסה את המקור הבא...\n",
					"⚠️  Muat turun gagal (%v), mencuba sumber seterusnya...\n",
				), err)
				sourceErrs = append(sourceErrs, fmt.Sprintf("%s: %v", shortSourceHost(rawURL), sanitizeHTTPError(err)))
				lastErr = err
				if idx+1 < len(urls) && ctx.Err() == nil {
					o.emitProgress("downloading", i18n.Sprintf20For(l,
						"当前源连接超时或中断，正在切换备用源 (%d/%d)...",
						"目前來源連線逾時或中斷，正在切換備用來源 (%d/%d)...",
						"Source failed or stalled, switching to fallback (%d/%d)...",
						"ソース接続に失敗、予備ソースへ切り替え中 (%d/%d)...",
						"Kaynak başarısız oldu, yedek kaynağa geçiliyor (%d/%d)...",
						"Nguồn tải bị gián đoạn, đang chuyển nguồn dự phòng (%d/%d)...",
						"소스 연결 실패, 대체 소스로 전환 중 (%d/%d)...",
						"Fonte falhou ou travou, alternando para reserva (%d/%d)...",
						"Источник недоступен, переключение на резервный (%d/%d)...",
						"La fuente falló, cambiando a respaldo (%d/%d)...",
						"Quelle fehlgeschlagen, wechsle zu Ersatzquelle (%d/%d)...",
						"Source interrompue, bascule vers le secours (%d/%d)...",
						"Sumber gagal, beralih ke sumber cadangan (%d/%d)...",
						"แหล่งดาวน์โหลดขัดข้อง กำลังสลับแหล่งสำรอง (%d/%d)...",
						"Sorgente non riuscita o in stallo, passaggio al fallback (%d/%d)...",
						"Źródło zawiodło lub przerwało połączenie, przełączanie na zapasowe (%d/%d)...",
						"فشل المصدر أو توقف، جارٍ التحويل إلى البديل (%d/%d)...",
						"Джерело недоступне або зависло, перемикання на резервне (%d/%d)...",
						"המקור נכשל או נתקע, עובר למקור חלופי (%d/%d)...",
						"Sumber gagal atau tersekat, bertukar ke sumber sandaran (%d/%d)...",
						idx+2, len(urls),
					))
				}
				continue
			}

			o.emitProgress("verifying", i18n.T20For(l,
				"正在校验 SHA-256 与可执行文件...",
				"正在驗證 SHA-256 與執行檔...",
				"Verifying SHA-256 and binary...",
				"SHA-256 とバイナリを検証中...",
				"SHA-256 ve çalıştırılabilir dosya doğrulanıyor...",
				"Đang xác minh SHA-256 và tệp thực thi...",
				"SHA-256 및 실행 파일 검증 중...",
				"Verificando SHA-256 e binário...",
				"Проверка SHA-256 и исполняемого файла...",
				"Verificando SHA-256 y el binario...",
				"SHA-256 und Binärdatei werden geprüft...",
				"Vérification du SHA-256 et du binaire...",
				"Memverifikasi SHA-256 dan file biner...",
				"กำลังตรวจสอบ SHA-256 และไฟล์ไบนารี...",
				"Verifica di SHA-256 e del binario...",
				"Weryfikacja sumy SHA-256 i pliku binarnego...",
				"جارٍ التحقق من SHA-256 والملف التنفيذي...",
				"Перевірка SHA-256 і виконуваного файлу...",
				"מאמת SHA-256 וקובץ הרצה...",
				"Mengesahkan SHA-256 dan fail binari...",
			))
			if !strings.EqualFold(gotHash, expected) {
				_ = os.Remove(archivePath)
				lastErr = fmt.Errorf(i18n.T20For(l,
					"SHA-256 校验不匹配 (expected %s, got %s)",
					"SHA-256 驗證不符 (expected %s, got %s)",
					"SHA-256 mismatch (expected %s, got %s)",
					"SHA-256 不一致 (expected %s, got %s)",
					"SHA-256 uyuşmazlığı (beklenen %s, alınan %s)",
					"SHA-256 không khớp (mong đợi %s, thực tế %s)",
					"SHA-256 불일치 (예상 %s, 실제 %s)",
					"SHA-256 incompatível (esperado %s, obtido %s)",
					"несовпадение SHA-256 (ожидалось %s, получено %s)",
					"SHA-256 no coincide (esperado %s, obtenido %s)",
					"SHA-256 stimmt nicht überein (erwartet %s, erhalten %s)",
					"incohérence SHA-256 (attendu %s, obtenu %s)",
					"SHA-256 tidak cocok (diharapkan %s, didapat %s)",
					"ค่า SHA-256 ไม่ตรงกัน (คาดหวัง %s แต่ได้ %s)",
					"mancata corrispondenza SHA-256 (atteso %s, ottenuto %s)",
					"niezgodność SHA-256 (oczekiwano %s, otrzymano %s)",
					"عدم تطابق SHA-256 (المتوقع %s، الفعلي %s)",
					"невідповідність SHA-256 (очікувалося %s, отримано %s)",
					"אי-התאמה ב-SHA-256 (צפוי %s, התקבל %s)",
					"ketidakpadanan SHA-256 (dijangka %s, diterima %s)",
				), expected, gotHash)
				sourceErrs = append(sourceErrs, fmt.Sprintf("%s: SHA-256 mismatch", shortSourceHost(rawURL)))
				fmt.Fprintf(o.Out, i18n.T20For(l,
					"⚠️  %v，丢弃该文件并切换备用源...\n",
					"⚠️  %v，捨棄該檔案並切換備用來源...\n",
					"⚠️  %v, discarding file and trying next source...\n",
					"⚠️  %v、ファイルを破棄して次のソースを試します...\n",
					"⚠️  %v, dosya siliniyor ve sonraki kaynak deneniyor...\n",
					"⚠️  %v, hủy tệp này và thử nguồn khác...\n",
					"⚠️  %v, 파일을 삭제하고 다음 소스로 전환해요...\n",
					"⚠️  %v, descartando arquivo e tentando próxima fonte...\n",
					"⚠️  %v, удаляем файл и пробуем следующий источник...\n",
					"⚠️  %v, descartando archivo y probando siguiente fuente...\n",
					"⚠️  %v, Datei wird verworfen und nächste Quelle versucht...\n",
					"⚠️  %v, suppression du fichier et essai de la source suivante...\n",
					"⚠️  %v, membuang file dan mencoba sumber berikutnya...\n",
					"⚠️  %v กำลังลบไฟล์และลองแหล่งถัดไป...\n",
					"⚠️  %v, file scartato e passaggio alla sorgente successiva...\n",
					"⚠️  %v, odrzucanie pliku i próba kolejnego źródła...\n",
					"⚠️  %v، جارٍ تجاهل الملف وتجربة المصدر التالي...\n",
					"⚠️  %v, файл відкинуто, спроба наступного джерела...\n",
					"⚠️  %v, מוחק את הקובץ ומנסה את המקור הבא...\n",
					"⚠️  %v, membuang fail dan mencuba sumber seterusnya...\n",
				), lastErr)
				continue
			}
			checksumVerified := true
			checksumSkipped := false
			recordWorkingDownloadSource(o.GitHubBaseURL, rawURL, ghURL)
			fmt.Fprintf(o.Out, i18n.T20For(l,
				"🔒 SHA-256 完整性校验通过 (%s...)\n",
				"🔒 SHA-256 完整性驗證通過 (%s...)\n",
				"🔒 SHA-256 verified (%s...)\n",
				"🔒 SHA-256 検証完了 (%s...)\n",
				"🔒 SHA-256 doğrulandı (%s...)\n",
				"🔒 Đã xác minh SHA-256 (%s...)\n",
				"🔒 SHA-256 검증 완료 (%s...)\n",
				"🔒 SHA-256 verificado (%s...)\n",
				"🔒 SHA-256 подтверждён (%s...)\n",
				"🔒 SHA-256 verificado (%s...)\n",
				"🔒 SHA-256 verifiziert (%s...)\n",
				"🔒 SHA-256 vérifié (%s...)\n",
				"🔒 SHA-256 terverifikasi (%s...)\n",
				"🔒 ตรวจสอบ SHA-256 ผ่านแล้ว (%s...)\n",
				"🔒 SHA-256 verificato (%s...)\n",
				"🔒 Zweryfikowano SHA-256 (%s...)\n",
				"🔒 تم التحقق من SHA-256 (%s...)\n",
				"🔒 SHA-256 підтверджено (%s...)\n",
				"🔒 SHA-256 אומת (%s...)\n",
				"🔒 SHA-256 disahkan (%s...)\n",
			), gotHash[:12])

			stagedFile, err := os.CreateTemp(targetDir, ".mgy-update-*.tmp")
			if err != nil {
				return nil, fmt.Errorf(i18n.T20For(l,
					"创建暂存文件失败: %w",
					"建立暫存檔案失敗: %w",
					"failed to create staging file: %w",
					"一時ファイルの作成に失敗しました: %w",
					"geçici dosya oluşturulamadı: %w",
					"không thể tạo tệp tạm: %w",
					"임시 파일을 생성하지 못했어요: %w",
					"falha ao criar arquivo temporário: %w",
					"не удалось создать временный файл: %w",
					"no se pudo crear el archivo temporal: %w",
					"temporäre Datei konnte nicht erstellt werden: %w",
					"impossible de créer le fichier temporaire : %w",
					"gagal membuat file sementara: %w",
					"สร้างไฟล์พักชั่วคราวไม่สำเร็จ: %w",
					"impossibile creare il file temporaneo: %w",
					"nie udało się utworzyć pliku tymczasowego: %w",
					"فشل إنشاء ملف التجهيز المرحلي: %w",
					"не вдалося створити проміжний файл: %w",
					"יצירת קובץ הביניים נכשלה: %w",
					"gagal mencipta fail pementasan: %w",
				), err)
			}
			stagedPath := stagedFile.Name()
			_ = stagedFile.Close()
			if o.GOOS == "windows" {
				// Windows requires .exe extension to execute for self-verification.
				exeStagedPath := stagedPath + ".exe"
				if rErr := os.Rename(stagedPath, exeStagedPath); rErr == nil {
					stagedPath = exeStagedPath
				}
			}

			if err := extractBinary(archivePath, stagedPath, o.GOOS); err != nil {
				_ = os.Remove(stagedPath)
				fmt.Fprintf(o.Out, i18n.T20For(l,
					"⚠️  归档解压失败 (%v)，切换备用源...\n",
					"⚠️  封存檔解壓縮失敗 (%v)，切換備用來源...\n",
					"⚠️  Archive extraction failed (%v), trying next source...\n",
					"⚠️  アーカイブ展開に失敗 (%v)、次のソースを試します...\n",
					"⚠️  Arşiv çıkarılamadı (%v), sonraki kaynak deneniyor...\n",
					"⚠️  Giải nén thất bại (%v), thử nguồn khác...\n",
					"⚠️  압축 해제 실패 (%v), 다음 소스를 시도해요...\n",
					"⚠️  Falha ao extrair arquivo (%v), tentando próxima fonte...\n",
					"⚠️  Ошибка распаковки архива (%v), пробуем следующий источник...\n",
					"⚠️  Error al extraer el archivo (%v), probando siguiente fuente...\n",
					"⚠️  Entpacken des Archivs fehlgeschlagen (%v), nächste Quelle wird versucht...\n",
					"⚠️  Échec de l'extraction de l'archive (%v), essai de la source suivante...\n",
					"⚠️  Ekstraksi arsip gagal (%v), mencoba sumber berikutnya...\n",
					"⚠️  แตกไฟล์ไม่สำเร็จ (%v) กำลังลองแหล่งถัดไป...\n",
					"⚠️  Estrazione dell'archivio non riuscita (%v), passaggio alla sorgente successiva...\n",
					"⚠️  Rozpakowanie archiwum nie powiodło się (%v), próba kolejnego źródła...\n",
					"⚠️  فشل فك ضغط الأرشيف (%v)، جارٍ تجربة المصدر التالي...\n",
					"⚠️  Не вдалося розпакувати архів (%v), спроба наступного джерела...\n",
					"⚠️  חילוץ הארכיון נכשל (%v), מנסה את המקור הבא...\n",
					"⚠️  Pengekstrakan arkib gagal (%v), mencuba sumber seterusnya...\n",
				), err)
				lastErr = err
				continue
			}

			if o.GOOS == "darwin" && !o.SkipDarwinSign {
				prepareDarwinBinary(stagedPath)
			}

			if !o.SkipVerifyExec {
				if err := verifyBinaryExecutableForOS(ctx, stagedPath, o.GOOS); err != nil {
					_ = os.Remove(stagedPath)
					fmt.Fprintf(o.Out, i18n.T20For(l,
						"⚠️  新版本二进制自检失败 (%v)，切换备用源...\n",
						"⚠️  新版本執行檔自我檢查失敗 (%v)，切換備用來源...\n",
						"⚠️  Binary self-check failed (%v), trying next source...\n",
						"⚠️  バイナリ自己診断に失敗 (%v)、次のソースを試します...\n",
						"⚠️  Çalıştırılabilir dosya doğrulaması başarısız (%v), sonraki kaynak deneniyor...\n",
						"⚠️  Tự kiểm tra tệp thực thi mới thất bại (%v), thử nguồn khác...\n",
						"⚠️  새 바이너리 자체 점검 실패 (%v), 다음 소스를 시도해요...\n",
						"⚠️  Falha na autoverificação do binário (%v), tentando próxima fonte...\n",
						"⚠️  Самопроверка бинарного файла не прошла (%v), пробуем следующий источник...\n",
						"⚠️  Falló la autocomprobación del binario (%v), probando siguiente fuente...\n",
						"⚠️  Selbstprüfung der Binärdatei fehlgeschlagen (%v), nächste Quelle wird versucht...\n",
						"⚠️  Échec de l'auto-vérification du binaire (%v), essai de la source suivante...\n",
						"⚠️  Pemeriksaan mandiri biner gagal (%v), mencoba sumber berikutnya...\n",
						"⚠️  การตรวจสอบไบนารีด้วยตนเองล้มเหลว (%v) กำลังลองแหล่งถัดไป...\n",
						"⚠️  Verifica automatica del binario non riuscita (%v), passaggio alla sorgente successiva...\n",
						"⚠️  Autotest pliku binarnego nie powiódł się (%v), próba kolejnego źródła...\n",
						"⚠️  فشل الفحص الذاتي للملف التنفيذي (%v)، جارٍ تجربة المصدر التالي...\n",
						"⚠️  Самоперевірка бінарного файлу не вдалася (%v), спроба наступного джерела...\n",
						"⚠️  הבדיקה העצמית של הקובץ הבינארי נכשלה (%v), מנסה את המקור הבא...\n",
						"⚠️  Semakan kendiri binari gagal (%v), mencuba sumber seterusnya...\n",
					), err)
					lastErr = err
					continue
				}
			}

			o.emitProgress("replacing", i18n.T20For(l,
				"正在替换网关程序...",
				"正在替換閘道程式...",
				"Replacing gateway binary...",
				"ゲートウェイバイナリを置換中...",
				"Gateway ikili dosyası değiştiriliyor...",
				"Đang thay thế tệp thực thi Gateway...",
				"게이트웨이 바이너리를 교체하는 중...",
				"Substituindo o binário do gateway...",
				"Замена исполняемого файла шлюза...",
				"Reemplazando el binario del gateway...",
				"Gateway-Binärdatei wird ersetzt...",
				"Remplacement du binaire du Gateway...",
				"Mengganti file biner Gateway...",
				"กำลังแทนที่ไฟล์ไบนารีของ Gateway...",
				"Sostituzione del binario del gateway...",
				"Podmienianie pliku binarnego gatewaya...",
				"جارٍ استبدال ملف البوابة التنفيذي...",
				"Заміна бінарного файлу шлюзу...",
				"מחליף את קובץ ההרצה של השער...",
				"Menggantikan binari gateway...",
			))
			if err := replaceBinary(stagedPath, targetPath, o.GOOS); err != nil {
				_ = os.Remove(stagedPath)
				return nil, fmt.Errorf(i18n.T20For(l,
					"替换可执行文件失败: %w",
					"替換執行檔失敗: %w",
					"failed to replace binary: %w",
					"実行ファイルの置換に失敗しました: %w",
					"ikili dosya değiştirilemedi: %w",
					"không thể thay thế tệp thực thi: %w",
					"실행 파일 교체에 실패했어요: %w",
					"falha ao substituir o binário: %w",
					"не удалось заменить исполняемый файл: %w",
					"no se pudo reemplazar el binario: %w",
					"Binärdatei konnte nicht ersetzt werden: %w",
					"impossible de remplacer le binaire : %w",
					"gagal mengganti file biner: %w",
					"แทนที่ไฟล์ไบนารีไม่สำเร็จ: %w",
					"impossibile sostituire il binario: %w",
					"nie udało się podmienić pliku binarnego: %w",
					"فشل استبدال الملف التنفيذي: %w",
					"не вдалося замінити виконуваний файл: %w",
					"החלפת הקובץ הבינארי נכשלה: %w",
					"gagal menggantikan binari: %w",
				), err)
			}

			res.Updated = true
			res.AssetName = asset
			res.DownloadURL = rawURL
			res.ChecksumVerified = checksumVerified
			res.ChecksumSkipped = checksumSkipped
			return res, nil
		}
	}

	errSummary := interface{}(lastErr)
	if len(sourceErrs) > 0 {
		errSummary = strings.Join(sourceErrs, "; ")
	}
	return nil, wrapNetworkError(fmt.Errorf(i18n.T20For(l,
		"所有下载源均失败 (%v)\n请检查网络连接或手动前往下载: %s/%s/releases/tag/%s",
		"所有下載來源均失敗 (%v)\n請檢查網路連線或手動前往下載: %s/%s/releases/tag/%s",
		"all download sources failed (%v)\nCheck network connectivity or download manually: %s/%s/releases/tag/%s",
		"すべてのダウンロード元が失敗しました (%v)\nネットワークを確認するか手動でダウンロードしてください: %s/%s/releases/tag/%s",
		"tüm indirme kaynakları başarısız oldu (%v)\nAğ bağlantınızı kontrol edin veya elle indirin: %s/%s/releases/tag/%s",
		"tất cả nguồn tải đều thất bại (%v)\nHãy kiểm tra kết nối mạng hoặc tải thủ công tại: %s/%s/releases/tag/%s",
		"모든 다운로드 소스에서 실패했어요 (%v)\n네트워크 연결을 확인하거나 수동으로 다운로드해 주세요: %s/%s/releases/tag/%s",
		"todas as fontes de download falharam (%v)\nVerifique a conexão ou baixe manualmente: %s/%s/releases/tag/%s",
		"все источники загрузки недоступны (%v)\nПроверьте сеть или скачайте вручную: %s/%s/releases/tag/%s",
		"todas las fuentes de descarga fallaron (%v)\nComprueba tu conexión o descarga manualmente: %s/%s/releases/tag/%s",
		"alle Downloadquellen sind fehlgeschlagen (%v)\nNetzwerkverbindung prüfen oder manuell herunterladen: %s/%s/releases/tag/%s",
		"toutes les sources de téléchargement ont échoué (%v)\nVérifiez votre connexion réseau ou téléchargez manuellement : %s/%s/releases/tag/%s",
		"semua sumber unduhan gagal (%v)\nPeriksa koneksi jaringan atau unduh secara manual: %s/%s/releases/tag/%s",
		"แหล่งดาวน์โหลดทั้งหมดล้มเหลว (%v)\nโปรดตรวจสอบการเชื่อมต่อเครือข่ายหรือดาวน์โหลดด้วยตนเองที่: %s/%s/releases/tag/%s",
		"tutte le sorgenti di download non sono riuscite (%v)\nVerifica la connessione di rete o scarica manualmente: %s/%s/releases/tag/%s",
		"wszystkie źródła pobierania zawiodły (%v)\nSprawdź połączenie sieciowe lub pobierz ręcznie: %s/%s/releases/tag/%s",
		"فشلت جميع مصادر التنزيل (%v)\nتحقق من اتصال الشبكة أو نزّل يدوياً: %s/%s/releases/tag/%s",
		"усі джерела завантаження не спрацювали (%v)\nПеревірте з'єднання з мережею або завантажте вручну: %s/%s/releases/tag/%s",
		"כל מקורות ההורדה נכשלו (%v)\nבדקו את חיבור הרשת או הורידו ידנית: %s/%s/releases/tag/%s",
		"semua sumber muat turun gagal (%v)\nSemak sambungan rangkaian atau muat turun secara manual: %s/%s/releases/tag/%s",
	), errSummary, o.GitHubBaseURL, o.Repo, url.PathEscape(downloadTag)))
}

func assetOrSourceFirst(lang, sourceDesc, item string) string {
	switch i18n.ResolveLang(lang) {
	case i18n.LangEn, i18n.LangVi, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe, i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl, i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs:
		return item
	default:
		return sourceDesc
	}
}

func assetOrSourceSecond(lang, sourceDesc, item string) string {
	switch i18n.ResolveLang(lang) {
	case i18n.LangEn, i18n.LangVi, i18n.LangPtBR, i18n.LangRu, i18n.LangEs, i18n.LangDe, i18n.LangFr, i18n.LangId, i18n.LangTh, i18n.LangIt, i18n.LangPl, i18n.LangAr, i18n.LangUk, i18n.LangHe, i18n.LangMs:
		return sourceDesc
	default:
		return item
	}
}

func shouldPreferMirror(lang string, hasLocalProxy bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MGY_USE_MIRROR"))) {
	case "1", "true", "yes":
		return true
	case "0", "false", "no":
		return false
	}
	if hasLocalProxy {
		return false
	}
	return i18n.ResolveLang(lang) == i18n.LangZh
}

func buildDownloadURLs(ghURL string, mirrors []string, lang string) []string {
	return buildDownloadURLsWithPreference(ghURL, mirrors, shouldPreferMirror(lang, detectLocalProxyFn() != nil))
}

func buildDownloadURLsWithPreference(ghURL string, mirrors []string, preferMirror bool) []string {
	urls := make([]string, 0, len(mirrors)+1)
	if preferMirror {
		for _, prefix := range mirrors {
			if strings.TrimSpace(prefix) != "" {
				urls = append(urls, prefix+ghURL)
			}
		}
		urls = append(urls, ghURL)
		return urls
	}
	urls = append(urls, ghURL)
	for _, prefix := range mirrors {
		if strings.TrimSpace(prefix) != "" {
			urls = append(urls, prefix+ghURL)
		}
	}
	return urls
}

func downloadSourceKey(rawURL, ghURL string) string {
	if rawURL == ghURL {
		return "direct"
	}
	return strings.TrimSuffix(rawURL, ghURL)
}

func recordWorkingDownloadSource(baseURL, rawURL, ghURL string) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return
	}
	key := downloadSourceKey(rawURL, ghURL)
	if key == "" {
		return
	}
	preferredDownloadSourceMu.Lock()
	preferredDownloadSourceByBase[base] = key
	preferredDownloadSourceMu.Unlock()
}

func prioritizeWorkingDownloadURLs(baseURL, ghURL string, urls []string) []string {
	if len(urls) <= 1 {
		return urls
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MGY_USE_MIRROR"))) {
	case "1", "true", "yes", "0", "false", "no":
		return urls
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	preferredDownloadSourceMu.RLock()
	preferred := preferredDownloadSourceByBase[base]
	preferredDownloadSourceMu.RUnlock()
	if preferred == "" {
		return urls
	}
	matchIdx := -1
	for i, u := range urls {
		if downloadSourceKey(u, ghURL) == preferred {
			matchIdx = i
			break
		}
	}
	if matchIdx <= 0 {
		return urls
	}
	reordered := make([]string, 0, len(urls))
	reordered = append(reordered, urls[matchIdx])
	reordered = append(reordered, urls[:matchIdx]...)
	reordered = append(reordered, urls[matchIdx+1:]...)
	return reordered
}

func shortSourceHost(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return rawURL
}

func formatByteSize(b int64) string {
	if b < 0 {
		b = 0
	}
	const (
		kiB = 1024
		miB = 1024 * 1024
	)
	switch {
	case b >= miB:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(miB))
	case b >= 10*kiB:
		return fmt.Sprintf("%.0f KB", float64(b)/float64(kiB))
	case b >= kiB:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kiB))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func formatDownloadProgressSuffix(downloaded, total int64, bytesPerSec float64) string {
	speedPart := ""
	if bytesPerSec > 0 {
		speedPart = formatByteSize(int64(bytesPerSec)) + "/s"
	}
	if total > 0 {
		pct := int(downloaded * 100 / total)
		if pct < 0 {
			pct = 0
		} else if pct > 100 {
			pct = 100
		}
		if speedPart != "" {
			return fmt.Sprintf(" · %d%% (%s/%s · %s)", pct, formatByteSize(downloaded), formatByteSize(total), speedPart)
		}
		return fmt.Sprintf(" · %d%% (%s/%s)", pct, formatByteSize(downloaded), formatByteSize(total))
	}
	if speedPart != "" {
		return fmt.Sprintf(" · %s (%s)", formatByteSize(downloaded), speedPart)
	}
	return fmt.Sprintf(" · %s", formatByteSize(downloaded))
}

func downloadFileWithSHA256(
	ctx context.Context,
	o Options,
	rawURL, destPath string,
	onProgress func(downloaded, total int64, bytesPerSec float64),
) (string, error) {
	attemptTimeout := o.DownloadAttemptTimeout
	if attemptTimeout <= 0 {
		attemptTimeout = defaultDownloadAttemptTimeout
	}
	attemptCtx, attemptCancel := context.WithTimeout(ctx, attemptTimeout)
	defer attemptCancel()

	resp, err := doWithProxyDirectFallback(
		attemptCtx, o, rawURL, attemptTimeout,
		func(c *http.Client) *http.Client { return withHTTPSRedirectGuard(c, o.HTTPClientFactory == nil) },
		nil,
	)
	if err != nil {
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return "", fmt.Errorf("source timed out after %s", attemptTimeout)
		}
		return "", sanitizeHTTPError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return "", err
	}
	defer out.Close()

	startTime := time.Now()
	var (
		downloaded     atomic.Int64
		lastReadUnixNs atomic.Int64
		abortReason    atomic.Value
	)
	lastReadUnixNs.Store(startTime.UnixNano())

	stopWatchdog := make(chan struct{})
	watchdogDone := make(chan struct{})
	go func() {
		defer close(watchdogDone)
		tick := o.DownloadStallTimeout / 4
		if tick <= 0 || tick > 500*time.Millisecond {
			tick = 500 * time.Millisecond
		}
		if tick < 10*time.Millisecond {
			tick = 10 * time.Millisecond
		}
		ticker := time.NewTicker(tick)
		defer ticker.Stop()
		for {
			select {
			case <-stopWatchdog:
				return
			case <-attemptCtx.Done():
				return
			case now := <-ticker.C:
				lastRead := time.Unix(0, lastReadUnixNs.Load())
				stalledFor := now.Sub(lastRead)
				if o.DownloadStallTimeout > 0 && stalledFor >= o.DownloadStallTimeout {
					abortReason.Store(fmt.Errorf("download stalled (no data for %s)", stalledFor.Round(100*time.Millisecond)))
					attemptCancel()
					return
				}
				elapsed := now.Sub(startTime)
				if o.DownloadLowSpeedGrace > 0 && o.DownloadMinSpeedBytesPerSec > 0 && elapsed >= o.DownloadLowSpeedGrace {
					got := downloaded.Load()
					avgSpeed := float64(got) / elapsed.Seconds()
					if avgSpeed < float64(o.DownloadMinSpeedBytesPerSec) {
						abortReason.Store(fmt.Errorf("download too slow (%s/s < %s/s)", formatByteSize(int64(avgSpeed)), formatByteSize(o.DownloadMinSpeedBytesPerSec)))
						attemptCancel()
						return
					}
				}
			}
		}
	}()

	hasher := sha256.New()
	dst := io.MultiWriter(out, hasher)
	limited := io.LimitReader(resp.Body, maxArchiveSizeBytes+1)
	buf := make([]byte, 32*1024)
	var (
		totalWritten int64
		lastEmit     time.Time
		copyErr      error
	)
	for {
		nr, rerr := limited.Read(buf)
		if nr > 0 {
			now := time.Now()
			lastReadUnixNs.Store(now.UnixNano())
			nw, werr := dst.Write(buf[:nr])
			if nw > 0 {
				totalWritten += int64(nw)
				downloaded.Store(totalWritten)
				if onProgress != nil && (lastEmit.IsZero() || now.Sub(lastEmit) >= o.ProgressInterval) {
					elapsedSec := now.Sub(startTime).Seconds()
					var speed float64
					if elapsedSec > 0.05 {
						speed = float64(totalWritten) / elapsedSec
					}
					onProgress(totalWritten, resp.ContentLength, speed)
					lastEmit = now
				}
			}
			if werr != nil {
				copyErr = werr
				break
			}
			if nw != nr {
				copyErr = io.ErrShortWrite
				break
			}
		}
		if rerr != nil {
			if rerr != io.EOF {
				copyErr = rerr
			}
			break
		}
	}
	close(stopWatchdog)
	<-watchdogDone

	if copyErr != nil {
		if reason, ok := abortReason.Load().(error); ok && reason != nil {
			return "", reason
		}
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return "", fmt.Errorf("source timed out after %s", attemptTimeout)
		}
		return "", sanitizeHTTPError(copyErr)
	}
	if totalWritten > maxArchiveSizeBytes {
		return "", fmt.Errorf("archive exceeds safety size limit (%d bytes)", maxArchiveSizeBytes)
	}
	if totalWritten == 0 {
		return "", fmt.Errorf("downloaded archive is empty")
	}
	if resp.ContentLength > 0 && totalWritten < resp.ContentLength {
		return "", fmt.Errorf("incomplete download (%d/%d bytes)", totalWritten, resp.ContentLength)
	}
	if onProgress != nil {
		elapsedSec := time.Since(startTime).Seconds()
		var speed float64
		if elapsedSec > 0.05 {
			speed = float64(totalWritten) / elapsedSec
		}
		onProgress(totalWritten, resp.ContentLength, speed)
	}
	if err := out.Sync(); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func extractBinary(archivePath, destPath, goos string) error {
	if strings.HasSuffix(strings.ToLower(archivePath), ".zip") {
		return extractBinaryFromZip(archivePath, destPath, goos)
	}
	return extractBinaryFromTarGz(archivePath, destPath, goos)
}

func isCandidateBinaryName(name, goos string) bool {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if goos == "windows" {
		return strings.EqualFold(base, "mgy.exe") || strings.EqualFold(base, "gateway.exe")
	}
	return base == "mgy" || base == "gateway"
}

func extractBinaryFromTarGz(archivePath, destPath, goos string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("gzip reader: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("tar read: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		if !isCandidateBinaryName(hdr.Name, goos) {
			continue
		}
		return writeStagedBinary(destPath, tr)
	}
	return fmt.Errorf("%s", i18n.T20(
		"归档中未找到 mgy 可执行文件",
		"封存檔中未找到 mgy 執行檔",
		"mgy binary not found in archive",
		"アーカイブ内に mgy バイナリが見つかりません",
		"arşivde mgy ikili dosyası bulunamadı",
		"không tìm thấy tệp thực thi mgy trong gói nén",
		"압축 파일에서 mgy 실행 파일을 찾을 수 없어요",
		"binário mgy não encontrado no arquivo compactado",
		"исполняемый файл mgy не найден в архиве",
		"no se encontró el binario mgy en el archivo",
		"mgy-Binärdatei im Archiv nicht gefunden",
		"binaire mgy introuvable dans l'archive",
		"file biner mgy tidak ditemukan dalam arsip",
		"ไม่พบไฟล์ไบนารี mgy ในไฟล์บีบอัด",
		"binario mgy non trovato nell'archivio",
		"nie znaleziono pliku binarnego mgy w archiwum",
		"لم يتم العثور على ملف mgy التنفيذي داخل الأرشيف",
		"бінарний файл mgy не знайдено в архіві",
		"קובץ ההרצה mgy לא נמצא בארכיון",
		"binari mgy tidak ditemui dalam arkib",
	))
}

func extractBinaryFromZip(archivePath, destPath, goos string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("zip reader: %w", err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !isCandidateBinaryName(f.Name, goos) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeStagedBinary(destPath, rc)
		_ = rc.Close()
		return err
	}
	return fmt.Errorf("%s", i18n.T20(
		"zip 归档中未找到 mgy.exe 可执行文件",
		"zip 封存檔中未找到 mgy.exe 執行檔",
		"mgy.exe binary not found in zip archive",
		"zip アーカイブ内に mgy.exe が見つかりません",
		"zip arşivinde mgy.exe ikili dosyası bulunamadı",
		"không tìm thấy tệp thực thi mgy.exe trong gói zip",
		"zip 압축 파일에서 mgy.exe 실행 파일을 찾을 수 없어요",
		"binário mgy.exe não encontrado no arquivo zip",
		"исполняемый файл mgy.exe не найден в zip-архиве",
		"no se encontró el binario mgy.exe en el archivo zip",
		"mgy.exe-Binärdatei im ZIP-Archiv nicht gefunden",
		"binaire mgy.exe introuvable dans l'archive zip",
		"file biner mgy.exe tidak ditemukan dalam arsip zip",
		"ไม่พบไฟล์ไบนารี mgy.exe ในไฟล์ zip",
		"binario mgy.exe non trovato nell'archivio zip",
		"nie znaleziono pliku binarnego mgy.exe w archiwum zip",
		"لم يتم العثور على ملف mgy.exe التنفيذي داخل أرشيف zip",
		"бінарний файл mgy.exe не знайдено в zip-архіві",
		"קובץ ההרצה mgy.exe לא נמצא בארכיון ה-zip",
		"binari mgy.exe tidak ditemui dalam arkib zip",
	))
}

func writeStagedBinary(destPath string, src io.Reader) error {
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, maxBinarySizeBytes+1))
	if err != nil {
		_ = out.Close()
		return err
	}
	if n > maxBinarySizeBytes {
		_ = out.Close()
		return fmt.Errorf("binary exceeds safety size limit")
	}
	if n == 0 {
		_ = out.Close()
		return fmt.Errorf("extracted binary is empty")
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chmod(destPath, 0755)
	return nil
}

func prepareDarwinBinary(binPath string) {
	_ = exec.Command("xattr", "-d", "com.apple.quarantine", binPath).Run()
	_ = exec.Command("codesign", "-s", "-", "-f", binPath).Run()
}

var (
	verifyExecTimeoutUnix    = 10 * time.Second
	verifyExecTimeoutWindows = 20 * time.Second
)

func verifyBinaryTimeout(goos string) time.Duration {
	if goos == "windows" {
		return verifyExecTimeoutWindows
	}
	return verifyExecTimeoutUnix
}

func verifyBinaryExecutable(ctx context.Context, binPath string) error {
	return verifyBinaryExecutableForOS(ctx, binPath, runtime.GOOS)
}

func verifyBinaryExecutableForOS(ctx context.Context, binPath, goos string) error {
	timeout := verifyBinaryTimeout(goos)
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	vctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := procutil.HideWindow(exec.CommandContext(vctx, binPath, "version")).CombinedOutput()
	if err != nil {
		return fmt.Errorf(i18n.T20(
			"执行新版本 `mgy version` 失败: %w (%s)",
			"執行新版本 `mgy version` 失敗: %w (%s)",
			"failed to execute new `mgy version`: %w (%s)",
			"新しい `mgy version` の実行に失敗しました: %w (%s)",
			"yeni `mgy version` çalıştırılamadı: %w (%s)",
			"không thể chạy `mgy version` mới: %w (%s)",
			"새 `mgy version` 실행에 실패했어요: %w (%s)",
			"falha ao executar o novo `mgy version`: %w (%s)",
			"не удалось выполнить новый `mgy version`: %w (%s)",
			"no se pudo ejecutar el nuevo `mgy version`: %w (%s)",
			"neues `mgy version` konnte nicht ausgeführt werden: %w (%s)",
			"impossible d'exécuter le nouveau `mgy version` : %w (%s)",
			"gagal menjalankan `mgy version` baru: %w (%s)",
			"รัน `mgy version` เวอร์ชันใหม่ไม่สำเร็จ: %w (%s)",
			"impossibile eseguire il nuovo `mgy version`: %w (%s)",
			"nie udało się uruchomić nowego `mgy version`: %w (%s)",
			"فشل تشغيل `mgy version` الجديد: %w (%s)",
			"не вдалося виконати новий `mgy version`: %w (%s)",
			"הרצת `mgy version` החדש נכשלה: %w (%s)",
			"gagal menjalankan `mgy version` baharu: %w (%s)",
		), err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), "Multigravity (mgy)") {
		return fmt.Errorf(i18n.T20(
			"新版本输出异常: %q",
			"新版本輸出異常: %q",
			"unexpected output from new binary: %q",
			"新しいバイナリの出力が不正です: %q",
			"yeni ikili dosyadan beklenmeyen çıktı: %q",
			"đầu ra bất thường từ tệp thực thi mới: %q",
			"새 실행 파일의 출력이 올바르지 않아요: %q",
			"saída inesperada do novo binário: %q",
			"неожиданный вывод нового бинарного файла: %q",
			"salida inesperada del nuevo binario: %q",
			"unerwartete Ausgabe der neuen Binärdatei: %q",
			"sortie inattendue du nouveau binaire : %q",
			"output tak terduga dari file biner baru: %q",
			"เอาต์พุตจากไบนารีใหม่ไม่ถูกต้อง: %q",
			"output imprevisto dal nuovo binario: %q",
			"nieoczekiwane wyjście nowego pliku binarnego: %q",
			"مخرجات غير متوقعة من الملف التنفيذي الجديد: %q",
			"неочікуваний вивід нового бінарного файлу: %q",
			"פלט בלתי צפוי מהקובץ הבינארי החדש: %q",
			"output tidak dijangka daripada binari baharu: %q",
		), strings.TrimSpace(string(out)))
	}
	return nil
}

// IsBinaryLockedError reports whether err indicates the target executable or its Windows
// .old backup is locked/busy by another running process.
func IsBinaryLockedError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrBinaryLocked) || isOSBinaryLockErrno(err) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "text file busy") ||
		strings.Contains(lower, "being used by another process") ||
		strings.Contains(lower, "sharing violation") ||
		strings.Contains(lower, "lock violation")
}

func replaceBinary(stagedPath, targetPath, goos string) error {
	if goos != "windows" {
		if err := os.Rename(stagedPath, targetPath); err != nil {
			if IsBinaryLockedError(err) {
				return wrapSentinelError(ErrBinaryLocked, err)
			}
			if isOSPermissionDeniedErrno(err) {
				return wrapSentinelError(ErrPermissionDenied, err)
			}
			return err
		}
		_ = os.Chmod(targetPath, 0755)
		return nil
	}

	// Windows: a running .exe cannot be overwritten directly, but it can be renamed away.
	oldPath := targetPath + ".old"
	oldRemoveErr := os.Remove(oldPath)
	oldStillExists := oldRemoveErr != nil && !os.IsNotExist(oldRemoveErr)
	oldLocked := oldStillExists && (IsBinaryLockedError(oldRemoveErr) || isWindowsFileLocked(oldPath))

	hadExisting := false
	if _, err := os.Stat(targetPath); err == nil {
		hadExisting = true
		if err := os.Rename(targetPath, oldPath); err != nil {
			outErr := fmt.Errorf(i18n.T20(
				"无法备份旧版可执行文件: %w",
				"無法備份舊版執行檔: %w",
				"failed to back up previous binary: %w",
				"旧バイナリのバックアップに失敗しました: %w",
				"önceki ikili dosya yedeklenemedi: %w",
				"không thể sao lưu tệp thực thi cũ: %w",
				"이전 실행 파일을 백업하지 못했어요: %w",
				"falha ao fazer backup do binário anterior: %w",
				"не удалось создать резервную копию прежнего бинарного файла: %w",
				"no se pudo hacer copia de seguridad del binario anterior: %w",
				"Sicherung der vorherigen Binärdatei fehlgeschlagen: %w",
				"impossible de sauvegarder l'ancien binaire : %w",
				"gagal mencadangkan file biner sebelumnya: %w",
				"สำรองไฟล์ไบนารีเดิมไม่สำเร็จ: %w",
				"impossibile eseguire il backup del binario precedente: %w",
				"nie udało się utworzyć kopii zapasowej poprzedniego pliku binarnego: %w",
				"فشل عمل نسخة احتياطية للملف التنفيذي السابق: %w",
				"не вдалося створити резервну копію попереднього бінарного файлу: %w",
				"גיבוי הקובץ הבינארי הקודם נכשל: %w",
				"gagal membuat sandaran binari sebelumnya: %w",
			), err)
			if oldLocked || IsBinaryLockedError(err) {
				return wrapSentinelError(ErrBinaryLocked, outErr)
			}
			if isOSPermissionDeniedErrno(err) || (oldStillExists && isOSPermissionDeniedErrno(oldRemoveErr)) {
				return wrapSentinelError(ErrPermissionDenied, outErr)
			}
			return outErr
		}
	}

	if err := os.Rename(stagedPath, targetPath); err != nil {
		if hadExisting {
			_ = os.Rename(oldPath, targetPath)
		}
		if IsBinaryLockedError(err) {
			return wrapSentinelError(ErrBinaryLocked, err)
		}
		if isOSPermissionDeniedErrno(err) {
			return wrapSentinelError(ErrPermissionDenied, err)
		}
		return err
	}

	// Best-effort removal of old binary (may still be locked if mgy is running; cleaned up next update).
	_ = os.Remove(oldPath)

	// Keep WindowsApps and ~/.local/bin copies in sync when installed via scripts/install.ps1.
	syncWindowsAppsCopy(targetPath)
	return nil
}

func syncWindowsAppsCopy(targetPath string) {
	syncWindowsSiblingCopy(targetPath, os.Getenv("LOCALAPPDATA"), func() string {
		h, _ := os.UserHomeDir()
		return h
	}())
}

func syncWindowsSiblingCopy(targetPath, localAppData, homeDir string) {
	cleanTarget := filepath.Clean(strings.TrimSpace(targetPath))
	if cleanTarget == "" {
		return
	}
	var candidates []string
	if la := strings.TrimSpace(localAppData); la != "" {
		candidates = append(candidates, filepath.Join(la, "Microsoft", "WindowsApps", "mgy.exe"))
	}
	if hd := strings.TrimSpace(homeDir); hd != "" {
		candidates = append(candidates, filepath.Join(hd, ".local", "bin", "mgy.exe"))
	}
	for _, sibling := range candidates {
		cleanSibling := filepath.Clean(sibling)
		if strings.EqualFold(cleanSibling, cleanTarget) {
			continue
		}
		fi, err := os.Stat(cleanSibling)
		if err != nil || fi.IsDir() {
			continue
		}
		if err := copyFileBestEffort(cleanTarget, cleanSibling); err != nil {
			slog.Warn("[Updater] failed to sync Windows sibling binary copy", "src", cleanTarget, "dst", cleanSibling, "err", err)
		}
	}
}

func copyFileBestEffort(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.CreateTemp(filepath.Dir(dst), ".mgy-sibling-*.tmp")
	if err != nil {
		return err
	}
	tmp := out.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0755); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		if runtime.GOOS != "windows" {
			return err
		}
		// Windows refuses to overwrite a mapped running .exe in place, but allows renaming it aside
		// to .old first (mirroring replaceBinary). Roll back .old -> dst if the second rename fails.
		oldPath := dst + ".old"
		_ = os.Remove(oldPath)
		if mvErr := os.Rename(dst, oldPath); mvErr != nil {
			return fmt.Errorf("rename running sibling aside: %w (direct rename: %v)", mvErr, err)
		}
		if mvErr := os.Rename(tmp, dst); mvErr != nil {
			_ = os.Rename(oldPath, dst)
			return fmt.Errorf("install sibling after rename-aside: %w", mvErr)
		}
		_ = os.Remove(oldPath)
	}
	cleanup = false
	return nil
}

// ProbeRunningGatewayVersion checks whether a local gateway is listening on the given port.
func ProbeRunningGatewayVersion(port int) (string, bool) {
	if port <= 0 {
		return "", false
	}
	client := &http.Client{
		Timeout:   1500 * time.Millisecond,
		Transport: localtls.NewLoopbackTransport(),
	}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var payload struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&payload); err != nil {
		return "", false
	}
	if payload.Status != "ok" {
		return "", false
	}
	return payload.Version, true
}
