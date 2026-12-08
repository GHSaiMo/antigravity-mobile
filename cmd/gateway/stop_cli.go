package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/service"
)

const (
	adminShutdownEndpointPath = "/api/v1/admin/shutdown"
	defaultStopTimeoutSec     = 10
	maxStopTimeoutSec         = 120
)

// authorizeLocalAdminControl enforces the 4-layer local control boundary required for internal
// privileged endpoints such as POST /api/v1/admin/shutdown:
//  1. Loopback RemoteAddr only (127.0.0.0/8 or ::1)
//  2. No reverse-proxy / tunnel forwarding headers (!auth.IsProxiedRequest)
//  3. Never reachable over E2EE relay transport or decrypted E2EE RPC (!IsRelayTransport && !IsE2EEDecrypted)
//  4. Exact constant-time Bearer admin_token match (never implicit localhost/LAN trust or cookies)
func authorizeLocalAdminControl(r *http.Request) (status int, errCode, message string) {
	if r == nil || !auth.IsLoopbackAddr(r.RemoteAddr) {
		return http.StatusForbidden, "forbidden", "local control endpoint requires loopback source"
	}
	if auth.IsProxiedRequest(r) {
		return http.StatusForbidden, "forbidden", "local control endpoint rejects proxied requests"
	}
	if e2ee.IsRelayTransport(r.Context()) || e2ee.IsE2EEDecrypted(r.Context()) {
		return http.StatusForbidden, "forbidden", "local control endpoint is unavailable over relay or E2EE transport"
	}
	adminTok := strings.TrimSpace(auth.GetAdminToken())
	gotTok := auth.BearerToken(r)
	if adminTok == "" || !auth.ConstantTimeTokenEquals(gotTok, adminTok) {
		return http.StatusUnauthorized, "unauthorized", "valid admin bearer token required"
	}
	return http.StatusOK, "", ""
}

// newAdminShutdownHandler builds the internal POST /api/v1/admin/shutdown handler.
// It flushes the 202 response before triggering graceful shutdown so callers always observe the acknowledgement.
func newAdminShutdownHandler(triggerShutdown func()) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
				"ok":    false,
				"error": "method_not_allowed",
			})
			return
		}
		if status, code, msg := authorizeLocalAdminControl(r); status != http.StatusOK {
			writeJSON(w, status, map[string]any{
				"ok":      false,
				"error":   code,
				"message": msg,
			})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"status": "stopping",
			"pid":    os.Getpid(),
		})
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		if triggerShutdown != nil {
			go triggerShutdown()
		}
	}
}

type cliStopData struct {
	Stopped        bool            `json:"stopped"`
	WasRunning     bool            `json:"was_running"`
	AlreadyStopped bool            `json:"already_stopped"`
	PID            int             `json:"pid"`
	Listen         cliStatusListen `json:"listen"`
	ServiceStopped bool            `json:"service_stopped"`
	ServiceBackend string          `json:"service_backend,omitempty"`
	Warnings       []string        `json:"warnings"`
}

type matchedServiceTarget struct {
	DataDir string
	PID     int
}

type stopDeps struct {
	stdout          io.Writer
	stderr          io.Writer
	httpClient      *http.Client
	readAdminToken  func() string
	controlHost     func() string
	defaultPortFunc func() int
	getDataDir      func() string
	readRuntime     func(dataDir string) (*gatewayRuntimeMetadata, bool)
	readGatewayID   func(dataDir string) string
	probeLockHeld   func(dataDir string) (held bool, exists bool)
	isDefaultDir    func(dataDir string) bool
	stopOSService   func(ctx context.Context, target matchedServiceTarget) (stopped bool, backend string, err error)
	sleep           func(time.Duration)
}

func defaultStopDeps() stopDeps {
	return stopDeps{
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		httpClient:      newLocalStatusHTTPClient(2500 * time.Millisecond),
		readAdminToken:  readLocalAdminTokenReadOnly,
		controlHost:     localControlHost,
		defaultPortFunc: defaultPort,
		getDataDir:      config.GetDataDir,
		readRuntime:     readRuntimeMetadata,
		readGatewayID:   readLocalGatewayIDReadOnly,
		probeLockHeld:   probeInstanceLockHeld,
		isDefaultDir:    isDefaultGatewayDataDir,
		stopOSService:   stopMatchedOSServiceIfRunning,
		sleep:           time.Sleep,
	}
}

func defaultGatewayDataDirPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return absCleanPath(filepath.Join(home, ".multigravity"))
}

func isDefaultGatewayDataDir(dataDir string) bool {
	cur := absCleanPath(dataDir)
	if cur == "" {
		return true
	}
	def := defaultGatewayDataDirPath()
	if def == "" {
		return false
	}
	return strings.EqualFold(cur, def)
}

// inferServiceDataDir determines which data directory a registered native service manages.
// Checks manifest WorkingDirectory (Linux systemd / macOS LaunchAgent) first, then LogPath parent,
// falling back to the default ~/.multigravity directory.
func inferServiceDataDir(st service.Status) string {
	cfgPath := strings.TrimSpace(st.ConfigPath)
	if cfgPath != "" && !strings.HasPrefix(cfgPath, `\`) && !strings.HasPrefix(strings.ToUpper(cfgPath), "HKCU") {
		if raw, err := os.ReadFile(cfgPath); err == nil {
			text := string(raw)
			// systemd unit: WorkingDirectory=<dir>
			for _, line := range strings.Split(text, "\n") {
				trimmed := strings.TrimSpace(line)
				if val, ok := strings.CutPrefix(trimmed, "WorkingDirectory="); ok {
					val = strings.Trim(strings.TrimSpace(val), `"`)
					if val != "" {
						return absCleanPath(val)
					}
				}
			}
			// macOS LaunchAgent plist: <key>WorkingDirectory</key>\n<string>...</string>
			if idx := strings.Index(text, "<key>WorkingDirectory</key>"); idx >= 0 {
				rest := text[idx:]
				if sStart := strings.Index(rest, "<string>"); sStart >= 0 {
					rest = rest[sStart+len("<string>"):]
					if sEnd := strings.Index(rest, "</string>"); sEnd >= 0 {
						val := strings.TrimSpace(rest[:sEnd])
						if val != "" {
							return absCleanPath(val)
						}
					}
				}
			}
		}
	}
	if lp := strings.TrimSpace(st.LogPath); lp != "" {
		// Default log layout is <dataDir>/logs/service.log
		logsDir := filepath.Dir(absCleanPath(lp))
		if strings.EqualFold(filepath.Base(logsDir), "logs") {
			return absCleanPath(filepath.Dir(logsDir))
		}
	}
	return defaultGatewayDataDirPath()
}

// serviceOwnsTarget checks whether a running native service belongs to the selected gateway instance
// (matching either verified PID or configured data directory).
func serviceOwnsTarget(st service.Status, target matchedServiceTarget) bool {
	if st.PID > 0 && target.PID > 0 && st.PID == target.PID {
		return true
	}
	targetDir := absCleanPath(target.DataDir)
	svcDir := inferServiceDataDir(st)
	if targetDir != "" && svcDir != "" {
		return strings.EqualFold(targetDir, svcDir)
	}
	return false
}

// stopMatchedOSServiceIfRunning stops the native OS service ONLY when:
//  1. It uses a supervised keep-alive backend (windows-task-scheduler, macos-launchd, linux-systemd).
//     Windows HKCU Run fallback has no auto-respawn and its Stop() kills all matching mgy.exe processes
//     across profiles, so HKCU Run is intentionally skipped here in favor of authenticated HTTP shutdown.
//  2. The service matches the target gateway's verified PID or configured data directory.
func stopMatchedOSServiceIfRunning(ctx context.Context, target matchedServiceTarget) (stopped bool, backend string, err error) {
	mgr, err := service.NewManager()
	if err != nil {
		if errors.Is(err, service.ErrUnsupportedPlatform) {
			return false, "unsupported", nil
		}
		return false, "unknown", err
	}
	backend = normalizeServiceBackend(mgr.BackendName())

	qCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	st, stErr := mgr.Status(qCtx)
	cancel()
	if stErr != nil {
		return false, backend, stErr
	}
	backend = normalizeServiceBackend(st.Backend)
	if !st.Installed || !st.Running {
		return false, backend, nil
	}
	// HKCU Run is a one-shot logon entry (no keep-alive respawn) whose Stop() terminates all mgy.exe processes.
	if backend == "windows-hkcu-run" {
		return false, backend, nil
	}
	if !serviceOwnsTarget(st, target) {
		return false, backend, nil
	}

	sCtx, sCancel := context.WithTimeout(ctx, 15*time.Second)
	defer sCancel()
	if stopErr := mgr.Stop(sCtx); stopErr != nil {
		return false, backend, stopErr
	}
	return true, backend, nil
}

func runStopCmd(args []string, opts globalCLIOptions) {
	code := executeStopCmd(args, opts, defaultStopDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executeStopCmd(args []string, opts globalCLIOptions, deps stopDeps) int {
	if !opts.JSON && hasHelpArg(args) {
		printStopHelp(deps.stdout)
		return 0
	}

	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
		fs.Usage = func() { printStopHelp(deps.stderr) }
	}

	defaultP := 58900
	if deps.defaultPortFunc != nil {
		defaultP = deps.defaultPortFunc()
	}
	portFlag := fs.Int("port", defaultP, "Gateway port to stop")
	timeoutSec := fs.Int("timeout", defaultStopTimeoutSec, "Seconds to wait for graceful shutdown")
	noServiceFlag := fs.Bool("no-service", false, "Do not stop the OS background service manager")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		return emitStopError(opts, deps, cliErrInvalidArgs, err.Error(), nil)
	}
	if fs.NArg() > 0 {
		return emitStopError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("unexpected arguments for stop: %s", strings.Join(fs.Args(), " ")), nil)
	}
	if *portFlag < 1 || *portFlag > 65535 {
		return emitStopError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid port %d (expected 1-65535)", *portFlag), nil)
	}
	if *timeoutSec < 1 || *timeoutSec > maxStopTimeoutSec {
		return emitStopError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid timeout %d (expected 1-%d seconds)", *timeoutSec, maxStopTimeoutSec), nil)
	}

	portExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portExplicit = true
		}
	})

	host := "127.0.0.1"
	if deps.controlHost != nil {
		host = deps.controlHost()
	}
	dataDir := ""
	if deps.getDataDir != nil {
		dataDir = absCleanPath(deps.getDataDir())
	}
	var runtimeMeta *gatewayRuntimeMetadata
	if deps.readRuntime != nil && dataDir != "" {
		if m, ok := deps.readRuntime(dataDir); ok {
			runtimeMeta = m
		}
	}
	lockHeld, lockExists := false, false
	if deps.probeLockHeld != nil && dataDir != "" {
		lockHeld, lockExists = deps.probeLockHeld(dataDir)
	}

	// Expected gateway_id for scoping fallback probes to the requested --data-dir.
	expectedGatewayID := ""
	if runtimeMeta != nil && strings.TrimSpace(runtimeMeta.GatewayID) != "" {
		expectedGatewayID = strings.TrimSpace(runtimeMeta.GatewayID)
	} else if deps.readGatewayID != nil && dataDir != "" {
		expectedGatewayID = strings.TrimSpace(deps.readGatewayID(dataDir))
	}

	// If this data directory's lock is actively held by a gateway bound to a specific non-loopback
	// interface (ControlHost == ""), report a conflict honestly rather than claiming already_stopped.
	if !portExplicit && lockHeld && runtimeMeta != nil && strings.TrimSpace(runtimeMeta.ControlHost) == "" {
		return emitStopError(
			opts,
			deps,
			cliErrConflict,
			fmt.Sprintf("running gateway (pid=%d) is bound to non-loopback address %s:%d and has no reachable loopback control endpoint", runtimeMeta.PID, runtimeMeta.ListenHost, runtimeMeta.ListenPort),
			map[string]any{
				"pid":         runtimeMeta.PID,
				"listen_host": runtimeMeta.ListenHost,
				"listen_port": runtimeMeta.ListenPort,
			},
		)
	}

	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(2500 * time.Millisecond)
	}
	sleepFn := deps.sleep
	if sleepFn == nil {
		sleepFn = time.Sleep
	}

	// Only fall back to the default port when targeting the default data directory (for legacy
	// gateways without runtime.json) or when an explicit --port was given. Non-default --data-dir
	// profiles without runtime.json/active lock must never probe another profile's default port.
	isDefault := deps.isDefaultDir == nil || deps.isDefaultDir(dataDir)
	allowFallback := portExplicit || isDefault || lockHeld
	targets := buildLocalProbeTargets(host, *portFlag, portExplicit, runtimeMeta, allowFallback)
	ctx := context.Background()

	// 1. Credential-free identity + capability probe (never sends admin_token to unrelated processes,
	//    wrong --data-dir profiles, or older gateways whose /api/ catch-all would forward the header).
	probeRes := probeRunningMultigravityTarget(ctx, client, targets, expectedGatewayID, portExplicit)
	if probeRes.Target == nil && probeRes.ForeignProcess {
		return emitStopError(
			opts,
			deps,
			cliErrConflict,
			fmt.Sprintf("port %d is occupied by a non-Multigravity process; refusing to send shutdown request", probeRes.ForeignPort),
			map[string]any{"port": probeRes.ForeignPort},
		)
	}
	if probeRes.Target == nil && probeRes.ProfileMismatch {
		return emitStopError(
			opts,
			deps,
			cliErrConflict,
			fmt.Sprintf("gateway on port %d belongs to a different data directory (gateway_id mismatch)", probeRes.MismatchPort),
			map[string]any{"port": probeRes.MismatchPort},
		)
	}

	listenInfo := cliStatusListen{
		Host:     host,
		Port:     *portFlag,
		ProbeURL: formatLoopbackProbeURL(host, *portFlag),
	}
	if len(targets) > 0 {
		listenInfo = cliStatusListen{
			Host:     targets[0].Host,
			Port:     targets[0].Port,
			ProbeURL: formatLoopbackProbeURL(targets[0].Host, targets[0].Port),
		}
	}
	if probeRes.Target != nil {
		listenInfo = cliStatusListen{
			Host:     probeRes.Target.Host,
			Port:     probeRes.Target.Port,
			ProbeURL: formatLoopbackProbeURL(probeRes.Target.Host, probeRes.Target.Port),
		}
	}

	data := cliStopData{
		Listen:   listenInfo,
		Warnings: []string{},
	}
	if runtimeMeta != nil && runtimeMeta.PID > 0 && probeRes.Target != nil && runtimeMeta.ListenPort == probeRes.Target.Port {
		data.PID = runtimeMeta.PID
	}

	// 2. If not opted out via --no-service, stop a matching supervised OS service (matched by PID or
	//    configured data directory; never HKCU Run) so keep-alive managers do not immediately respawn
	//    the gateway. Surface service stop failures strictly instead of masking them as warnings.
	if !*noServiceFlag && deps.stopOSService != nil {
		svcStopped, backend, svcErr := deps.stopOSService(ctx, matchedServiceTarget{
			DataDir: dataDir,
			PID:     data.PID,
		})
		data.ServiceBackend = backend
		if svcErr != nil {
			if errors.Is(svcErr, service.ErrElevationRequired) {
				return emitStopError(opts, deps, cliErrElevationRequired, svcErr.Error(), map[string]any{"backend": backend})
			}
			return emitStopError(
				opts,
				deps,
				cliErrInternalError,
				fmt.Sprintf("failed to stop OS background service (%s): %v", backend, svcErr),
				map[string]any{"backend": backend, "phase": "service_stop"},
			)
		}
		if svcStopped {
			data.ServiceStopped = true
			data.WasRunning = true
		}
	}

	expectLockRelease := lockHeld && lockExists && deps.probeLockHeld != nil
	waitDeadline := time.Now().Add(time.Duration(*timeoutSec) * time.Second)

	// Re-check whether the gateway is already offline after stopping its supervised OS service.
	if probeRes.Target != nil && data.ServiceStopped {
		svcWait := 2500 * time.Millisecond
		if rem := time.Until(waitDeadline); rem < svcWait {
			svcWait = rem
		}
		if svcWait > 0 && waitForGatewayOffline(ctx, client, listenInfo.ProbeURL, dataDir, expectLockRelease, deps.probeLockHeld, time.Now().Add(svcWait), sleepFn) {
			data.Stopped = true
			return emitStopSuccess(opts, deps, data)
		}
	}

	// 3. Gateway was already offline (and OS service wasn't running either): idempotent success.
	if probeRes.Target == nil {
		if data.ServiceStopped {
			data.Stopped = true
			return emitStopSuccess(opts, deps, data)
		}
		if lockHeld {
			return emitStopError(
				opts,
				deps,
				cliErrConflict,
				fmt.Sprintf("instance lock in %s is held by a running gateway with no reachable loopback control endpoint", dataDir),
				map[string]any{"data_dir": dataDir},
			)
		}
		data.WasRunning = false
		data.AlreadyStopped = true
		data.Stopped = false
		return emitStopSuccess(opts, deps, data)
	}

	data.WasRunning = true

	// 4. Verify credential-free local_shutdown capability BEFORE sending admin_token so older gateways
	//    do not route unknown POST /api/v1/admin/shutdown through their /api/ upstream catch-all.
	if !probeRes.SupportsLocalShutdown {
		return emitStopError(
			opts,
			deps,
			cliErrConflict,
			"running gateway version does not advertise local_shutdown capability; refusing to send admin_token",
			map[string]any{"running_version": probeRes.Version},
		)
	}

	// 5. Issue authenticated loopback POST /api/v1/admin/shutdown.
	adminToken := ""
	if deps.readAdminToken != nil {
		adminToken = strings.TrimSpace(deps.readAdminToken())
	}
	if adminToken == "" {
		return emitStopError(opts, deps, cliErrUnauthorized, "admin_token not found for this data directory; cannot authenticate shutdown request", nil)
	}

	reqCtx, reqCancel := context.WithDeadline(ctx, waitDeadline)
	pid, httpStatus, reqErr := postLocalAdminShutdown(reqCtx, client, listenInfo.ProbeURL, adminToken)
	reqCancel()
	if reqErr != nil {
		switch httpStatus {
		case http.StatusUnauthorized, http.StatusForbidden:
			return emitStopError(opts, deps, cliErrUnauthorized, "gateway rejected shutdown request: admin_token unauthorized or non-loopback", nil)
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			return emitStopError(opts, deps, cliErrConflict, "running gateway version does not support POST /api/v1/admin/shutdown", map[string]any{"http_status": httpStatus})
		default:
			if waitForGatewayOffline(ctx, client, listenInfo.ProbeURL, dataDir, expectLockRelease, deps.probeLockHeld, waitDeadline, sleepFn) {
				data.Stopped = true
				return emitStopSuccess(opts, deps, data)
			}
			return emitStopError(opts, deps, cliErrNetworkError, fmt.Sprintf("failed to contact local gateway shutdown endpoint: %v", reqErr), nil)
		}
	}
	if pid > 0 {
		data.PID = pid
	}

	// 6. Wait within the strict --timeout deadline until the listener closes AND (when present)
	//    the instance lock is released.
	if !waitForGatewayOffline(ctx, client, listenInfo.ProbeURL, dataDir, expectLockRelease, deps.probeLockHeld, waitDeadline, sleepFn) {
		return emitStopError(
			opts,
			deps,
			cliErrTimeout,
			fmt.Sprintf("gateway on %s did not stop within %ds", listenInfo.ProbeURL, *timeoutSec),
			map[string]any{"timeout_seconds": *timeoutSec},
		)
	}

	data.Stopped = true
	return emitStopSuccess(opts, deps, data)
}

type targetProbeResult struct {
	Target                *loopbackProbeTarget
	Version               string
	GatewayID             string
	SupportsLocalShutdown bool
	ForeignProcess        bool
	ForeignPort           int
	ProfileMismatch       bool
	MismatchPort          int
}

// probeRunningMultigravityTarget verifies /api/v1/version (app_name=="Multigravity", optional gateway_id
// match, and local_shutdown capability) and /healthz across candidate loopback targets without sending
// any credentials.
func probeRunningMultigravityTarget(
	ctx context.Context,
	client *http.Client,
	targets []loopbackProbeTarget,
	expectedGatewayID string,
	portExplicit bool,
) targetProbeResult {
	var res targetProbeResult
	for i, target := range targets {
		base := formatLoopbackProbeURL(target.Host, target.Port)
		var verResp struct {
			Version       string `json:"version"`
			AppName       string `json:"app_name"`
			LocalShutdown bool   `json:"local_shutdown"`
			GatewayID     string `json:"gateway_id"`
		}
		verCode, verErr := fetchLocalJSON(ctx, client, base+"/api/v1/version", "", &verResp)
		if verErr != nil || verCode != http.StatusOK {
			if i == 0 && verCode > 0 {
				res.ForeignProcess = true
				res.ForeignPort = target.Port
			}
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(verResp.AppName), "Multigravity") {
			res.ForeignProcess = true
			res.ForeignPort = target.Port
			continue
		}
		// Enforce data-dir scoping when both the local profile and the live gateway expose gateway_id.
		liveGWID := strings.TrimSpace(verResp.GatewayID)
		if expectedGatewayID != "" && liveGWID != "" && !strings.EqualFold(expectedGatewayID, liveGWID) {
			if portExplicit {
				res.ProfileMismatch = true
				res.MismatchPort = target.Port
			}
			continue
		}
		var hResp struct {
			Status string `json:"status"`
		}
		hCode, hErr := fetchLocalJSON(ctx, client, base+"/healthz", "", &hResp)
		if hErr != nil || hCode != http.StatusOK || !strings.EqualFold(strings.TrimSpace(hResp.Status), "ok") {
			continue
		}
		found := target
		res.Target = &found
		res.Version = strings.TrimSpace(verResp.Version)
		res.GatewayID = liveGWID
		res.SupportsLocalShutdown = verResp.LocalShutdown
		res.ForeignProcess = false
		res.ProfileMismatch = false
		return res
	}
	return res
}

func postLocalAdminShutdown(ctx context.Context, client *http.Client, probeBase, adminToken string) (pid int, httpStatus int, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, probeBase+adminShutdownEndpointPath, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+adminToken)
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return 0, resp.StatusCode, fmt.Errorf("shutdown endpoint returned HTTP %d", resp.StatusCode)
	}
	var payload struct {
		OK  bool `json:"ok"`
		PID int  `json:"pid"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 16*1024)).Decode(&payload)
	return payload.PID, resp.StatusCode, nil
}

// waitForGatewayOffline polls until the target listener stops accepting connections (not merely
// returning HTTP 5xx or timing out) AND, when an instance lock was observed before shutdown, until
// that OS file lock is released. Never exceeds deadline.
func waitForGatewayOffline(
	ctx context.Context,
	client *http.Client,
	probeBase string,
	dataDir string,
	expectLockRelease bool,
	probeLockHeld func(string) (bool, bool),
	deadline time.Time,
	sleepFn func(time.Duration),
) bool {
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		pollTimeout := 500 * time.Millisecond
		if remaining < pollTimeout {
			pollTimeout = remaining
		}
		pollCtx, cancel := context.WithTimeout(ctx, pollTimeout)
		req, reqErr := http.NewRequestWithContext(pollCtx, http.MethodGet, probeBase+"/healthz", nil)
		listenerClosed := false
		if reqErr == nil {
			resp, doErr := client.Do(req)
			if resp != nil {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
				_ = resp.Body.Close()
				// Any HTTP response (including 503/500) means the listener is still alive.
				listenerClosed = false
			} else if doErr != nil && !errors.Is(doErr, context.DeadlineExceeded) && !errors.Is(pollCtx.Err(), context.DeadlineExceeded) {
				// Non-timeout transport failure (e.g., ECONNREFUSED / EOF) indicates the listener closed.
				listenerClosed = true
			}
		}
		cancel()

		if listenerClosed {
			if !expectLockRelease || probeLockHeld == nil {
				return true
			}
			if held, _ := probeLockHeld(dataDir); !held {
				return true
			}
		}

		remaining = time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		waitStep := 150 * time.Millisecond
		if remaining < waitStep {
			waitStep = remaining
		}
		sleepFn(waitStep)
	}
}

func emitStopError(opts globalCLIOptions, deps stopDeps, code, message string, details map[string]any) int {
	if opts.JSON {
		_ = writeCLIJSONError(deps.stdout, "stop", code, message, nil, details)
		return 1
	}
	_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", message)
	return 1
}

func emitStopSuccess(opts globalCLIOptions, deps stopDeps, data cliStopData) int {
	if opts.JSON {
		if err := writeCLIJSONOK(deps.stdout, "stop", data); err != nil {
			return 1
		}
		return 0
	}
	addr := net.JoinHostPort(strings.Trim(strings.TrimSpace(data.Listen.Host), "[]"), strconv.Itoa(data.Listen.Port))
	if data.AlreadyStopped {
		_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf14(
			"ℹ️  本地网关当前未运行 (%s)。\n",
			"ℹ️  本機閘道目前未執行 (%s)。\n",
			"ℹ️  Local gateway is not running (%s).\n",
			"ℹ️  ローカルゲートウェイは現在停止しています (%s)。\n",
			"ℹ️  Yerel ağ geçidi şu anda çalışmıyor (%s).\n",
			"ℹ️  Gateway cục bộ hiện không chạy (%s).\n",
			"ℹ️  로컬 게이트웨이가 현재 실행 중이 아닙니다 (%s).\n",
			"ℹ️  O gateway local não está em execução (%s).\n",
			"ℹ️  Локальный шлюз сейчас не запущен (%s).\n",
			"ℹ️  El gateway local no está en ejecución (%s).\n",
			"ℹ️  Lokales Gateway läuft derzeit nicht (%s).\n",
			"ℹ️  La passerelle locale n'est pas en cours d'exécution (%s).\n",
			"ℹ️  Gateway lokal saat ini tidak berjalan (%s).\n",
			"ℹ️  เกตเวย์บนเครื่องไม่ได้กำลังทำงานอยู่ (%s)\n",
			addr,
		))
		return 0
	}
	_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf14(
		"✅ 已优雅停止本地网关 (%s)。\n",
		"✅ 已優雅停止本機閘道 (%s)。\n",
		"✅ Stopped local gateway gracefully (%s).\n",
		"✅ ローカルゲートウェイを正常に停止しました (%s)。\n",
		"✅ Yerel ağ geçidi güvenli şekilde durduruldu (%s).\n",
		"✅ Đã dừng gateway cục bộ an toàn (%s).\n",
		"✅ 로컬 게이트웨이를 안전하게 중지했습니다 (%s).\n",
		"✅ Gateway local parado com segurança (%s).\n",
		"✅ Локальный шлюз корректно остановлен (%s).\n",
		"✅ Gateway local detenido correctamente (%s).\n",
		"✅ Lokales Gateway sauber gestoppt (%s).\n",
		"✅ Passerelle locale arrêtée proprement (%s).\n",
		"✅ Gateway lokal berhasil dihentikan dengan aman (%s).\n",
		"✅ หยุดเกตเวย์บนเครื่องอย่างปลอดภัยแล้ว (%s)\n",
		addr,
	))
	return 0
}

func printStopHelp(w io.Writer) {
	_, _ = fmt.Fprint(w, i18n.T14(
		"用法: mgy stop [--port <端口>] [--timeout <秒>] [--no-service] [--data-dir <目录>] [--json]\n\n通过本机安全控制通道优雅停止运行中的 Multigravity 网关，并在托管于系统后台服务时同步停止服务防止自动拉起。\n",
		"用法: mgy stop [--port <連接埠>] [--timeout <秒>] [--no-service] [--data-dir <目錄>] [--json]\n\n透過本機安全控制通道優雅停止執行中的 Multigravity 閘道，並在託管於系統背景服務時同步停止服務防止自動拉起。\n",
		"Usage: mgy stop [--port <port>] [--timeout <seconds>] [--no-service] [--data-dir <dir>] [--json]\n\nGracefully stop the running local Multigravity gateway via the authenticated loopback control channel, stopping any matching OS background service to prevent auto-respawn.\n",
		"使い方: mgy stop [--port <ポート>] [--timeout <秒>] [--no-service] [--data-dir <ディレクトリ>] [--json]\n\n認証済みローカル制御チャネルで稼働中の Multigravity ゲートウェイを安全に停止し、自動再起動を防ぐため該当 OS バックグラウンドサービスも停止します。\n",
		"Kullanım: mgy stop [--port <port>] [--timeout <saniye>] [--no-service] [--data-dir <dizin>] [--json]\n\nÇalışan yerel Multigravity ağ geçidini güvenli yerel kontrol kanalıyla durdurur ve otomatik yeniden başlamayı önlemek için eşleşen OS arka plan servisini de durdurur.\n",
		"Cách dùng: mgy stop [--port <cổng>] [--timeout <giây>] [--no-service] [--data-dir <thư mục>] [--json]\n\nDừng an toàn gateway Multigravity đang chạy qua kênh điều khiển cục bộ có xác thực và dừng dịch vụ nền tương ứng để tránh tự khởi động lại.\n",
		"사용법: mgy stop [--port <포트>] [--timeout <초>] [--no-service] [--data-dir <디렉터리>] [--json]\n\n인증된 로컬 제어 채널을 통해 실행 중인 Multigravity 게이트웨이를 안전하게 중지하고 자동 재시작 방지를 위해 일치하는 OS 백그라운드 서비스도 중지합니다.\n",
		"Uso: mgy stop [--port <porta>] [--timeout <segundos>] [--no-service] [--data-dir <dir>] [--json]\n\nPara com segurança o gateway Multigravity local via canal de controle autenticado, interrompendo também o serviço correspondente em segundo plano para evitar reinício automático.\n",
		"Использование: mgy stop [--port <порт>] [--timeout <сек>] [--no-service] [--data-dir <каталог>] [--json]\n\nКорректно останавливает локальный шлюз Multigravity через защищённый локальный канал управления и останавливает соответствующую фоновую службу ОС для предотвращения автоперезапуска.\n",
		"Uso: mgy stop [--port <puerto>] [--timeout <segundos>] [--no-service] [--data-dir <dir>] [--json]\n\nDetiene de forma segura el gateway local de Multigravity mediante el canal de control local autenticado y detiene el servicio correspondiente en segundo plano para evitar reinicios automáticos.\n",
		"Verwendung: mgy stop [--port <Port>] [--timeout <Sekunden>] [--no-service] [--data-dir <Verzeichnis>] [--json]\n\nStoppt das laufende lokale Multigravity-Gateway sauber über den authentifizierten Loopback-Steuerkanal und beendet ggf. den zugehörigen OS-Hintergrunddienst gegen automatischen Neustart.\n",
		"Utilisation : mgy stop [--port <port>] [--timeout <secondes>] [--no-service] [--data-dir <dossier>] [--json]\n\nArrête proprement la passerelle Multigravity locale via le canal de contrôle local authentifié et stoppe le service système correspondant pour éviter tout redémarrage automatique.\n",
		"Penggunaan: mgy stop [--port <port>] [--timeout <detik>] [--no-service] [--data-dir <dir>] [--json]\n\nMenghentikan gateway Multigravity lokal secara aman melalui kanal kontrol lokal terautentikasi dan menghentikan layanan latar belakang OS yang cocok agar tidak menyala otomatis.\n",
		"การใช้งาน: mgy stop [--port <พอร์ต>] [--timeout <วินาที>] [--no-service] [--data-dir <โฟลเดอร์>] [--json]\n\nหยุดเกตเวย์ Multigravity ที่กำลังทำงานอยู่อย่างปลอดภัยผ่านช่องควบคุมบนเครื่องที่ยืนยันตัวตนแล้ว และหยุดบริการพื้นหลังของ OS ที่ตรงกันเพื่อป้องกันการเริ่มใหม่อัตโนมัติ\n",
	))
}
