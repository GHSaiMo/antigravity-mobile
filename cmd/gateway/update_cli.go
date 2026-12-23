package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/service"
	"antigravity-mobile/internal/updater"
)

const (
	updateStarHintCooldown = 30 * 24 * time.Hour
	updateStarRepoURL      = "https://github.com/GHSaiMo/antigravity-mobile"
	firstPairTelegramURL   = "https://t.me/mgyapp"
	firstPairWeChatURL     = "https://multigravity.app/wechat"
	cliHintsStateFilename  = "cli_hints.json"
)

var cliHintsMu sync.Mutex

type cliHintsState struct {
	UpdateStarHintAt      time.Time `json:"update_star_hint_at,omitempty"`
	UpdateStarHintVersion string    `json:"update_star_hint_version,omitempty"`
	FirstPairHintAt       time.Time `json:"first_pair_hint_at,omitempty"`
}

type cliUpdateData struct {
	CheckOnly        bool   `json:"check_only"`
	CurrentVersion   string `json:"current_version"`
	LatestVersion    string `json:"latest_version"`
	Tag              string `json:"tag"`
	ReleaseTag       string `json:"release_tag"`
	Channel          string `json:"channel"`
	UpToDate         bool   `json:"up_to_date"`
	Updated          bool   `json:"updated"`
	InstallSource    string `json:"install_source"`
	UpgradeCommand   string `json:"upgrade_command,omitempty"`
	TargetPath       string `json:"target_path,omitempty"`
	AssetName        string `json:"asset_name,omitempty"`
	DownloadURL      string `json:"download_url,omitempty"`
	ChecksumVerified bool   `json:"checksum_verified"`
	GatewayRunning   bool   `json:"gateway_running"`
	RunningVersion   string `json:"running_version,omitempty"`
	ServiceInstalled bool   `json:"service_installed"`
	RestartRequired  bool   `json:"restart_required"`
}

type updateDeps struct {
	stdout              io.Writer
	stderr              io.Writer
	currentVersion      string
	defaultPortFunc     func() int
	resolveExecPath     func() (string, error)
	runUpdater          func(ctx context.Context, o updater.Options) (*updater.Result, error)
	probeRunningGateway func(ctx context.Context, port int, portExplicit bool) (runningVer string, running bool)
	isServiceInstalled  func(ctx context.Context) bool
	repoFromEnv         func() string
	isTTY               func() bool
	now                 func() time.Time
	getDataDir          func() string
	getenv              func(string) string
}

func defaultUpdateDeps() updateDeps {
	return updateDeps{
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		currentVersion:  Version,
		defaultPortFunc: defaultPort,
		resolveExecPath: func() (string, error) { return updater.ResolveExecutablePath("") },
		runUpdater:      updater.Run,
		probeRunningGateway: func(ctx context.Context, port int, portExplicit bool) (string, bool) {
			disc := discoverLocalGateway(ctx, port, portExplicit, localDiscoveryDeps{
				httpClient:    newLocalStatusHTTPClient(1500 * time.Millisecond),
				controlHost:   localControlHost,
				getDataDir:    config.GetDataDir,
				readRuntime:   readRuntimeMetadata,
				readGatewayID: readLocalGatewayIDReadOnly,
				probeLockHeld: probeInstanceLockHeld,
				isDefaultDir:  isDefaultGatewayDataDir,
			})
			if disc.Probe.Target != nil {
				return disc.Probe.Version, true
			}
			if !portExplicit && disc.LockHeld {
				return "", true
			}
			return "", false
		},
		isServiceInstalled: service.IsInstalled,
		repoFromEnv:        updater.RepoFromEnv,
		isTTY:              isStdoutInteractiveTTY,
		now:                time.Now,
		getDataDir:         config.GetDataDir,
		getenv:             os.Getenv,
	}
}

func runUpdateCmd(args []string, opts globalCLIOptions) {
	code := executeUpdateCmd(args, opts, defaultUpdateDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executeUpdateCmd(args []string, opts globalCLIOptions, deps updateDeps) int {
	if deps.stdout == nil {
		deps.stdout = os.Stdout
	}
	if deps.stderr == nil {
		deps.stderr = os.Stderr
	}
	curVer := strings.TrimSpace(deps.currentVersion)
	if curVer == "" {
		curVer = Version
	}

	if !opts.JSON && len(args) > 0 {
		switch strings.ToLower(strings.TrimSpace(args[0])) {
		case "help", "-h", "--help":
			runUpdateHelp()
			return 0
		}
	}

	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
		fs.Usage = runUpdateHelp
	}

	checkOnly := fs.Bool("check", false, i18n.Cat("gateway.update_cli.check_for_a_newer_version_without_do"))
	force := fs.Bool("force", false, i18n.Cat("gateway.update_cli.force_re_download_and_reinstall_even"))
	betaChannel := fs.Bool("beta", false, i18n.Cat("gateway.update_cli.track_the_rolling_beta_pre_release_c"))
	targetVersion := fs.String("version", "", i18n.Cat("gateway.update_cli.install_or_roll_back_to_a_specific_v"))
	defaultP := 58900
	if deps.defaultPortFunc != nil {
		defaultP = deps.defaultPortFunc()
	}
	port := fs.Int("port", defaultP, i18n.Cat("gateway.update_cli.port_used_to_probe_whether_the_local"))

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		return emitUpdateError(opts, deps, cliErrInvalidArgs, err.Error(), nil)
	}
	if *port < 1 || *port > 65535 {
		return emitUpdateError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid port %d (expected 1-65535)", *port), nil)
	}

	portExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portExplicit = true
		}
	})

	// Support optional positional arguments: `mgy update check`, `mgy update beta`, `mgy update beta check`, or `mgy update v1.2.0`
	for _, rawArg := range fs.Args() {
		arg := strings.TrimSpace(rawArg)
		if arg == "" {
			continue
		}
		switch strings.ToLower(arg) {
		case "check":
			*checkOnly = true
		case "beta":
			*betaChannel = true
		case "help":
			if opts.JSON {
				return emitUpdateError(opts, deps, cliErrInvalidArgs, "help is not supported with --json", nil)
			}
			runUpdateHelp()
			return 0
		default:
			if *targetVersion == "" {
				*targetVersion = arg
			} else if opts.JSON {
				return emitUpdateError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("unexpected argument for update: %s", arg), nil)
			}
		}
	}

	resolvedExec := ""
	if deps.resolveExecPath != nil {
		resolvedExec, _ = deps.resolveExecPath()
	}
	homebrewManaged := updater.IsHomebrewManagedPath(resolvedExec)
	wingetManaged := updater.IsWinGetManagedPath(resolvedExec)
	installSource := detectInstallSource(resolvedExec)
	trimmedTarget := strings.TrimSpace(*targetVersion)
	effectiveBeta := *betaChannel || strings.EqualFold(trimmedTarget, updater.BetaChannelTag)
	upgradeCmd := upgradeCommandForInstallSource(installSource, effectiveBeta)

	if (homebrewManaged || wingetManaged) && !*checkOnly && !*force {
		if opts.JSON {
			return emitUpdateError(
				opts,
				deps,
				cliErrPackageManaged,
				fmt.Sprintf("mgy is managed by %s; upgrade via `%s` (or pass --force to overwrite)", installSource, upgradeCmd),
				map[string]any{
					"install_source":  installSource,
					"binary_path":     resolvedExec,
					"upgrade_command": upgradeCmd,
				},
			)
		}
		if homebrewManaged {
			_, _ = fmt.Fprint(deps.stdout, formatHomebrewManagedNotice(resolvedExec))
		} else {
			_, _ = fmt.Fprint(deps.stdout, formatWinGetManagedNotice(resolvedExec))
		}
		return 0
	}

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()

	outWriter := deps.stdout
	if opts.JSON {
		outWriter = io.Discard
	}
	runFn := deps.runUpdater
	if runFn == nil {
		runFn = updater.Run
	}

	res, err := runFn(ctx, updater.Options{
		CurrentVersion: curVer,
		TargetVersion:  *targetVersion,
		Beta:           *betaChannel,
		CheckOnly:      *checkOnly,
		Force:          *force,
		Out:            outWriter,
	})
	if err != nil {
		if opts.JSON {
			errCode := classifyUpdateErrorCode(err)
			return emitUpdateError(opts, deps, errCode, err.Error(), map[string]any{
				"install_source": installSource,
			})
		}
		_, _ = i18n.CLIPrint(deps.stderr, i18n.CatKV("gateway.update_cli.update_failed_p1", "p1", err))
		if hint := formatUpdateNetworkHint(err, runtime.GOOS, config.DetectLocalProxy()); hint != "" {
			_, _ = fmt.Fprintln(deps.stderr, hint)
		}
		return 1
	}

	if opts.JSON {
		channel := "stable"
		if trimmedTarget != "" && !strings.EqualFold(trimmedTarget, updater.BetaChannelTag) {
			channel = "pinned"
		} else if effectiveBeta {
			channel = "beta"
		}

		var (
			gwRunning  bool
			runningVer string
			svcInst    bool
		)
		if res.Updated {
			if deps.probeRunningGateway != nil {
				runningVer, gwRunning = deps.probeRunningGateway(ctx, *port, portExplicit)
			}
			if deps.isServiceInstalled != nil {
				svcInst = deps.isServiceInstalled(ctx)
			}
		}

		targetPath := res.TargetPath
		if targetPath == "" {
			targetPath = resolvedExec
		}
		data := cliUpdateData{
			CheckOnly:        *checkOnly,
			CurrentVersion:   res.CurrentVersion,
			LatestVersion:    res.LatestVersion,
			Tag:              res.Tag,
			ReleaseTag:       res.ReleaseTag,
			Channel:          channel,
			UpToDate:         res.UpToDate,
			Updated:          res.Updated,
			InstallSource:    installSource,
			UpgradeCommand:   upgradeCmd,
			TargetPath:       targetPath,
			AssetName:        res.AssetName,
			DownloadURL:      res.DownloadURL,
			ChecksumVerified: res.ChecksumVerified,
			GatewayRunning:   gwRunning,
			RunningVersion:   updater.NormalizeVersion(runningVer),
			ServiceInstalled: svcInst,
			RestartRequired:  res.Updated && gwRunning,
		}
		if err := writeCLIJSONOK(deps.stdout, "update", data); err != nil {
			return 1
		}
		return 0
	}

	if *checkOnly {
		if res.UpToDate {
			_, _ = i18n.CLIPrint(deps.stdout, i18n.CatKV("gateway.update_cli.already_up_to_date_v_p1", "p1", res.CurrentVersion))
		} else {
			_, _ = i18n.CLIPrint(deps.stdout, i18n.CatKV("gateway.update_cli.new_version_available_v_p1_current_v", "p1", res.LatestVersion, "p2", res.CurrentVersion))
			if *betaChannel && res.ReleaseTag == updater.BetaChannelTag {
				_, _ = fmt.Fprintln(deps.stdout, i18n.Cat("gateway.update_cli.run_mgy_update_beta_to_install_the_l"))
			} else {
				_, _ = fmt.Fprintln(deps.stdout, formatUpdateCheckUpgradeHintForManager(homebrewManaged, wingetManaged))
			}
		}
		return 0
	}

	if !res.Updated && res.UpToDate {
		_, _ = i18n.CLIPrint(deps.stdout, i18n.CatKV("gateway.update_cli.already_up_to_date_v_p1_run_mgy_upda", "p1", res.CurrentVersion))
		return 0
	}

	_, _ = i18n.CLIPrint(deps.stdout, i18n.CatKV("gateway.update_cli.multigravity_mgy_updated_v_p1_v_p2", "p1", res.CurrentVersion, "p2", res.LatestVersion))
	_, _ = i18n.CLIPrint(deps.stdout, i18n.CatKV("gateway.update_cli.binary_p1", "p1", res.TargetPath))
	if res.ChecksumVerified {
		_, _ = fmt.Fprintln(deps.stdout, i18n.Cat("gateway.update_cli.verification_sha_256_verified_binary"))
	} else {
		_, _ = fmt.Fprintln(deps.stdout, i18n.Cat("gateway.update_cli.verification_archive_intact_binary_s"))
	}

	var runningVer string
	var gwRunning bool
	if deps.probeRunningGateway != nil {
		runningVer, gwRunning = deps.probeRunningGateway(ctx, *port, portExplicit)
	}
	if gwRunning {
		svcRestartHint := i18n.Cat("gateway.update_cli.please_restart_the_gateway_to_apply")
		if deps.isServiceInstalled != nil && deps.isServiceInstalled(ctx) {
			svcRestartHint = i18n.Cat("gateway.update_cli.run_mgy_service_restart_to_restart_t")
		}
		if runningVer != "" {
			_, _ = i18n.CLIPrint(deps.stdout, i18n.CatKV("gateway.update_cli.tip_local_gateway_is_still_running_v", "p1", updater.NormalizeVersion(runningVer), "p2", *port, "p3", svcRestartHint))
		} else {
			_, _ = i18n.CLIPrint(deps.stdout, i18n.CatKV("gateway.update_cli.tip_local_gateway_is_still_running_p", "p1", *port, "p2", svcRestartHint))
		}
	}

	repo := updater.DefaultRepo
	if deps.repoFromEnv != nil {
		repo = deps.repoFromEnv()
	}
	isTTY := false
	if deps.isTTY != nil {
		isTTY = deps.isTTY()
	}
	nowFn := deps.now
	if nowFn == nil {
		nowFn = time.Now
	}
	dataDir := ""
	if deps.getDataDir != nil {
		dataDir = deps.getDataDir()
	}
	getenvFn := deps.getenv
	if getenvFn == nil {
		getenvFn = os.Getenv
	}
	maybePrintUpdateStarHint(
		deps.stdout,
		res,
		repo,
		isTTY,
		nowFn(),
		filepath.Join(dataDir, cliHintsStateFilename),
		getenvFn,
	)
	return 0
}

func upgradeCommandForInstallSource(installSource string, beta bool) string {
	switch installSource {
	case "homebrew":
		return "brew upgrade mgy"
	case "winget":
		return "winget upgrade GHSaiMo.Multigravity"
	default:
		if beta {
			return "mgy update --beta"
		}
		return "mgy update"
	}
}

func classifyUpdateErrorCode(err error) string {
	if err == nil {
		return cliErrInternalError
	}
	if errors.Is(err, updater.ErrInvalidVersion) {
		return cliErrInvalidArgs
	}
	if updater.IsBinaryLockedError(err) {
		return cliErrBinaryLocked
	}
	if errors.Is(err, updater.ErrPermissionDenied) || errors.Is(err, os.ErrPermission) || os.IsPermission(err) {
		return cliErrElevationRequired
	}
	if updater.IsNetworkError(err) {
		return cliErrNetworkError
	}
	return cliErrInternalError
}

func emitUpdateError(opts globalCLIOptions, deps updateDeps, code, msg string, details map[string]any) int {
	if opts.JSON {
		_ = writeCLIJSONError(deps.stdout, "update", code, msg, nil, details)
		return 1
	}
	_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
	return 1
}

func isStdoutInteractiveTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func envFlagTruthy(getenv func(string) string, name string) bool {
	if getenv == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func isCLIHintEnvDisabled(getenv func(string) string) bool {
	return envFlagTruthy(getenv, "CI") ||
		envFlagTruthy(getenv, "MGY_NO_TIPS") ||
		envFlagTruthy(getenv, "MULTIGRAVITY_NO_TIPS")
}

func formatUpdateCheckUpgradeHint(homebrewManaged bool) string {
	return formatUpdateCheckUpgradeHintForManager(homebrewManaged, false)
}

func formatUpdateCheckUpgradeHintForManager(homebrewManaged, wingetManaged bool) string {
	if homebrewManaged {
		return i18n.Cat("gateway.update_cli.detected_homebrew_managed_mgy_run_br")
	}
	if wingetManaged {
		return i18n.Cat("gateway.update_cli.detected_winget_managed_mgy_run_wing")
	}
	return i18n.Cat("gateway.update_cli.run_mgy_update_to_upgrade")
}

func formatHomebrewManagedNotice(targetPath string) string {
	return i18n.CatKV("gateway.update_cli.detected_homebrew_managed_mgy_instal", "p1", targetPath)
}

func formatWinGetManagedNotice(targetPath string) string {
	return i18n.CatKV("gateway.update_cli.detected_winget_managed_mgy_installa", "p1", targetPath)
}

func formatUpdateNetworkHint(err error, goos string, proxyURL *url.URL) string {
	if !updater.IsNetworkError(err) {
		return ""
	}
	if proxyURL != nil && strings.TrimSpace(proxyURL.Host) != "" {
		scheme := strings.TrimSpace(proxyURL.Scheme)
		if scheme == "" {
			scheme = "http"
		}
		// Omit any embedded credentials before printing to stderr.
		proxyDisplay := scheme + "://" + proxyURL.Host
		return i18n.CatKV("gateway.update_cli.tip_check_your_network_and_proxy_set", "p1", proxyDisplay)
	}

	envExample := "HTTPS_PROXY=http://127.0.0.1:7890 mgy update"
	if strings.EqualFold(strings.TrimSpace(goos), "windows") {
		envExample = `$env:HTTPS_PROXY="http://127.0.0.1:7890"; mgy update`
	}
	return i18n.CatKV("gateway.update_cli.tip_check_your_network_connection_an", "p1", envExample)
}

func formatUpdateStarHint() string {
	return "\n" + i18n.Cat("gateway.update_cli.finding_multigravity_useful_a_github")
}

func formatFirstPairCommunityHint() string {
	return "\n" + i18n.Cat("gateway.update_cli.first_device_paired_star_on_github_o")
}

func loadCLIHintsState(path string) cliHintsState {
	if strings.TrimSpace(path) == "" {
		return cliHintsState{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cliHintsState{}
	}
	var st cliHintsState
	if err := json.Unmarshal(data, &st); err != nil {
		return cliHintsState{}
	}
	return st
}

func saveCLIHintsState(path string, st cliHintsState) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".cli_hints.*.tmp")
	if err != nil {
		return os.WriteFile(path, data, 0600)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return os.WriteFile(path, data, 0600)
	}
	cleanup = false
	return nil
}

func maybePrintUpdateStarHint(
	out io.Writer,
	res *updater.Result,
	repo string,
	isTTY bool,
	now time.Time,
	statePath string,
	getenv func(string) string,
) bool {
	if out == nil || res == nil || !res.Updated {
		return false
	}
	if updater.CompareVersions(res.LatestVersion, res.CurrentVersion) <= 0 {
		return false
	}
	if strings.TrimSpace(repo) != updater.DefaultRepo {
		return false
	}
	if !isTTY || isCLIHintEnvDisabled(getenv) {
		return false
	}

	cliHintsMu.Lock()
	defer cliHintsMu.Unlock()

	st := loadCLIHintsState(statePath)
	if !st.UpdateStarHintAt.IsZero() && now.Sub(st.UpdateStarHintAt) < updateStarHintCooldown {
		return false
	}

	if _, err := io.WriteString(out, formatUpdateStarHint()); err != nil {
		return false
	}

	st.UpdateStarHintAt = now.UTC()
	st.UpdateStarHintVersion = updater.NormalizeVersion(res.LatestVersion)
	_ = saveCLIHintsState(statePath, st)
	return true
}

func maybePrintFirstPairCommunityHint(
	out io.Writer,
	repo string,
	isTTY bool,
	now time.Time,
	statePath string,
	getenv func(string) string,
) bool {
	if out == nil {
		return false
	}
	if strings.TrimSpace(repo) != updater.DefaultRepo {
		return false
	}
	if !isTTY || isCLIHintEnvDisabled(getenv) {
		return false
	}

	cliHintsMu.Lock()
	defer cliHintsMu.Unlock()

	st := loadCLIHintsState(statePath)
	if !st.FirstPairHintAt.IsZero() {
		return false
	}

	if _, err := io.WriteString(out, formatFirstPairCommunityHint()); err != nil {
		return false
	}

	st.FirstPairHintAt = now.UTC()
	_ = saveCLIHintsState(statePath, st)
	return true
}

func runUpdateHelp() {
	fmt.Print(i18n.SanitizeCLI(i18n.CatKV("gateway.update_cli.multigravity_mgy_p1_check_and_update", "p1", Version, "p2", defaultPort(), "p3", updater.DefaultRepo)))
}
