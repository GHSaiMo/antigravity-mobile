package updater

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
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
	InstallMethod string // "standalone" | "homebrew" | "winget" | "container" | "bind_mount" | "noexec" | "dev" | "go_run" | "readonly" | "unsupported"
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
	targetPath, err := resolveExecutablePathForLang(targetPathOverride, l)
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
		cap.Reason = i18n.CatFor(l, "updater.updater.running_from_a_temporary_build_go_ru")
		return cap
	}
	if strings.EqualFold(strings.TrimSpace(currentVersion), "dev") {
		cap.CanUpdate = false
		cap.InstallMethod = "dev"
		cap.Reason = i18n.CatFor(l, "updater.updater.running_a_development_build_please_u")
		return cap
	}
	if IsHomebrewManagedPath(targetPath) {
		cap.CanUpdate = false
		cap.InstallMethod = "homebrew"
		cap.Reason = i18n.CatFor(l, "updater.updater.managed_by_homebrew_run_brew_upgrade")
		return cap
	}
	if IsWinGetManagedPath(targetPath) {
		cap.CanUpdate = false
		cap.InstallMethod = "winget"
		cap.Reason = i18n.CatFor(l, "updater.updater.managed_by_winget_run_winget_upgrade")
		return cap
	}
	if (strings.TrimSpace(targetPathOverride) == "" || forceContainerCheckForTest) && !allowContainerSelfUpdate() && containerEnvDetector() {
		cap.CanUpdate = false
		cap.InstallMethod = "container"
		cap.Reason = i18n.CatFor(l, "updater.updater.running_inside_a_container_update_th")
		return cap
	}
	if mi := inspectLinuxMountInfo(mountInfoReader(), targetPath, targetDir); mi.SingleFileBindMount {
		cap.CanUpdate = false
		cap.InstallMethod = "bind_mount"
		cap.Reason = i18n.CatKVFor(l, "updater.updater.binary_p1_is_a_single_file_mount_poi", "p1", targetPath)
		return cap
	} else if mi.NoExec {
		cap.CanUpdate = false
		cap.InstallMethod = "noexec"
		cap.Reason = i18n.CatKVFor(l, "updater.updater.directory_p1_is_on_a_noexec_mount_an", "p1", targetDir)
		return cap
	}
	if err := checkDirWritable(targetDir); err != nil {
		cap.CanUpdate = false
		cap.InstallMethod = "readonly"
		if runtime.GOOS != "windows" {
			cap.Reason = i18n.CatKVFor(l, "updater.updater.directory_p1_is_not_writable_run_sud", "p1", targetDir)
		} else {
			cap.Reason = i18n.CatKVFor(l, "updater.updater.directory_p1_is_not_writable_run_mgy", "p1", targetDir)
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
			return nil, fmt.Errorf(i18n.CatFor(l, "updater.updater.invalid_version_format_w"), err)
		}
		downloadTag = tag
	} else if o.Beta {
		o.emitProgress("checking", i18n.CatFor(l, "updater.updater.checking_mgy_beta_channel"))
		i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.checking_multigravity_beta_channel_c", "p1", curVer))
		betaTag, betaErr := FetchLatestBetaTag(ctx, o)
		stableTag, stableErr := FetchLatestTag(ctx, o)
		if betaErr != nil {
			if stableErr == nil {
				i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.no_active_beta_build_found_using_lat", "p1", stableTag))
				tag = stableTag
				downloadTag = stableTag
			} else {
				return nil, betaErr
			}
		} else if stableErr == nil && CompareVersions(stableTag, betaTag) >= 0 {
			i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.stable_release_p1_is_newer_than_beta", "p1", stableTag, "p2", betaTag))
			tag = stableTag
			downloadTag = stableTag
		} else {
			tag = betaTag
			downloadTag = BetaChannelTag
		}
	} else {
		o.emitProgress("checking", i18n.CatFor(l, "updater.updater.checking_for_latest_mgy_version"))
		i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.checking_for_latest_multigravity_ver", "p1", curVer))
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

	targetPath, err := resolveExecutablePathForLang(o.TargetPath, l)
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
			outErr = fmt.Errorf(i18n.CatFor(l, "updater.updater.target_directory_s_is_not_writable_v"), targetDir, err)
		} else {
			outErr = fmt.Errorf(i18n.CatFor(l, "updater.updater.target_directory_s_is_not_writable_w"), targetDir, err)
		}
		if permDenied {
			return nil, wrapSentinelError(ErrPermissionDenied, outErr)
		}
		return nil, outErr
	}

	// Best-effort cleanup of leftover backups from previous Windows self-updates.
	cleanupStaleOldBackups(targetPath, o.GOOS, time.Now())

	assets, err := assetCandidatesForLang(o.GOOS, o.GOARCH, l)
	if err != nil {
		return nil, err
	}

	if explicitTarget {
		i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.preparing_target_version_p1_current", "p1", tag, "p2", curVer))
	} else if o.Force && res.UpToDate {
		i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.reinstalling_current_version_p1", "p1", tag))
	} else {
		i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.new_version_available_p1_current_v_p", "p1", tag, "p2", curVer))
	}

	o.emitProgress("checking", i18n.CatKVFor(l, "updater.updater.fetching_official_sha_256_checksums", "p1", tag))

	checksums, hasChecksums, checksumErr := FetchChecksums(ctx, downloadTag, o)
	if checksumErr != nil || !hasChecksums || len(checksums) == 0 {
		return nil, wrapNetworkError(fmt.Errorf(i18n.CatFor(l, "updater.updater.security_verification_failed_unable"), tag, checksumErr))
	}

	tmpDir, err := os.MkdirTemp("", "mgy-update-*")
	if err != nil {
		return nil, fmt.Errorf(i18n.CatFor(l, "updater.updater.failed_to_create_temp_directory_w"), err)
	}
	defer os.RemoveAll(tmpDir)

	var lastErr error
	var sourceErrs []string
	for _, asset := range assets {
		expected, ok := checksums[asset]
		if !ok || expected == "" {
			lastErr = fmt.Errorf(i18n.CatFor(l, "updater.updater.official_checksums_txt_is_missing_sh"), asset)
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
				lastErr = fmt.Errorf(i18n.CatFor(l, "updater.updater.refusing_non_https_download_source_s"), rawURL)
				continue
			}
			sourceDesc := i18n.CatFor(l, "updater.updater.mirror")
			if rawURL == ghURL {
				sourceDesc = i18n.CatFor(l, "updater.updater.github")
			}
			i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.downloading_p1_from_p2", "p1", assetOrSourceFirst(l, sourceDesc, asset), "p2", assetOrSourceSecond(l, sourceDesc, asset)))

			rawProgressMsg := i18n.CatKVFor(l, "updater.updater.downloading_p1_from_p2_d88379", "p1", assetOrSourceFirst(l, sourceDesc, tag), "p2", assetOrSourceSecond(l, sourceDesc, tag))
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
				i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.download_failed_p1_trying_next_sourc", "p1", err))
				sourceErrs = append(sourceErrs, fmt.Sprintf("%s: %v", shortSourceHost(rawURL), sanitizeHTTPError(err)))
				lastErr = err
				if idx+1 < len(urls) && ctx.Err() == nil {
					o.emitProgress("downloading", i18n.CatKVFor(l, "updater.updater.source_failed_or_stalled_switching_t", "p1", idx+2, "p2", len(urls)))
				}
				continue
			}

			o.emitProgress("verifying", i18n.CatFor(l, "updater.updater.verifying_sha_256_and_binary"))
			if !strings.EqualFold(gotHash, expected) {
				_ = os.Remove(archivePath)
				lastErr = fmt.Errorf(i18n.CatFor(l, "updater.updater.sha_256_mismatch_expected_s_got_s"), expected, gotHash)
				sourceErrs = append(sourceErrs, fmt.Sprintf("%s: SHA-256 mismatch", shortSourceHost(rawURL)))
				i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.p1_discarding_file_and_trying_next_s", "p1", lastErr))
				continue
			}
			checksumVerified := true
			checksumSkipped := false
			recordWorkingDownloadSource(o.GitHubBaseURL, rawURL, ghURL)
			i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.sha_256_verified_p1", "p1", gotHash[:12]))

			stagedFile, err := os.CreateTemp(targetDir, ".mgy-update-*.tmp")
			if err != nil {
				return nil, fmt.Errorf(i18n.CatFor(l, "updater.updater.failed_to_create_staging_file_w"), err)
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

			if err := extractBinaryForLang(archivePath, stagedPath, o.GOOS, l); err != nil {
				_ = os.Remove(stagedPath)
				i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.archive_extraction_failed_p1_trying", "p1", err))
				lastErr = err
				continue
			}

			if o.GOOS == "darwin" && !o.SkipDarwinSign {
				prepareDarwinBinary(stagedPath)
			}

			if !o.SkipVerifyExec {
				if err := verifyBinaryExecutableForOSLang(ctx, stagedPath, o.GOOS, l); err != nil {
					_ = os.Remove(stagedPath)
					if isFatalVerifyExecError(err) {
						return nil, err
					}
					i18n.CLIPrint(o.Out, i18n.CatKVFor(l, "updater.updater.binary_self_check_failed_p1_trying_n", "p1", err))
					lastErr = err
					continue
				}
			}

			o.emitProgress("replacing", i18n.CatFor(l, "updater.updater.replacing_gateway_binary"))
			if err := replaceBinaryForLang(stagedPath, targetPath, o.GOOS, l); err != nil {
				_ = os.Remove(stagedPath)
				return nil, fmt.Errorf(i18n.CatFor(l, "updater.updater.failed_to_replace_binary_w"), err)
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
	return nil, wrapNetworkError(fmt.Errorf(i18n.CatFor(l, "updater.updater.all_download_sources_failed_v_check"), errSummary, o.GitHubBaseURL, o.Repo, url.PathEscape(downloadTag)))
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
