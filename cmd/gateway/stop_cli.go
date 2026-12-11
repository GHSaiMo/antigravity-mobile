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
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/procutil"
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
	DataDir        string
	PID            int
	Port           int
	RuntimePort    int
	PortExplicit   bool
	MatchedGateway bool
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
	return sameFilePath(cur, def)
}

// parseWindowsTaskXMLDataDir extracts the configured data directory from a Windows Task Scheduler XML
// definition (<Arguments> --data-dir or <WorkingDirectory>). Reuses service.ParseWindowsTaskXMLMetadata
// so real UTF-16LE / encoding="UTF-16" output from `schtasks.exe /query /xml` decodes cleanly.
// Returns ("", false) when XML is invalid or lacks an Exec action.
func parseWindowsTaskXMLDataDir(xmlBytes []byte) (string, bool) {
	meta, err := service.ParseWindowsTaskXMLMetadata(xmlBytes)
	if err != nil {
		return "", false
	}
	if dir := extractDataDirFromArgString(meta.Arguments); dir != "" {
		return absCleanPath(dir), true
	}
	if wd := strings.TrimSpace(meta.WorkingDirectory); wd != "" {
		return absCleanPath(wd), true
	}
	if strings.TrimSpace(meta.Command) != "" {
		// Task has an Exec action without explicit --data-dir or WorkingDirectory -> manages the default profile.
		return defaultGatewayDataDirPath(), true
	}
	return "", false
}

func extractDataDirFromArgString(argStr string) string {
	fields := splitCommandTokens(argStr)
	for i := 0; i < len(fields); i++ {
		tok := fields[i]
		if tok == "--data-dir" || tok == "-data-dir" {
			if i+1 < len(fields) && strings.TrimSpace(fields[i+1]) != "" {
				return strings.TrimSpace(fields[i+1])
			}
		}
		if v, ok := strings.CutPrefix(tok, "--data-dir="); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(tok, "-data-dir="); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func splitCommandTokens(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func queryWindowsTaskDataDir(ctx context.Context, taskName string) (string, bool) {
	if runtime.GOOS != "windows" || strings.TrimSpace(taskName) == "" {
		return "", false
	}
	qCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(qCtx, "schtasks.exe", "/query", "/tn", taskName, "/xml"))
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return "", false
	}
	return parseWindowsTaskXMLDataDir(out)
}

// inferServiceDataDir determines which data directory a registered native service manages.
// Never trusts manager-synthesized LogPath (derived from the current CLI invocation's data dir);
// instead reads the real Task Scheduler XML on Windows and the real unit/plist manifest on Linux/macOS,
// failing closed if no manifest directory can be verified.
func inferServiceDataDir(ctx context.Context, st service.Status, backend string) (string, bool) {
	if backend == "windows-task-scheduler" {
		return queryWindowsTaskDataDir(ctx, st.Name)
	}
	cfgPath := strings.TrimSpace(st.ConfigPath)
	if cfgPath != "" && !strings.HasPrefix(cfgPath, `\`) && !strings.HasPrefix(strings.ToUpper(cfgPath), "HKCU") {
		if raw, err := os.ReadFile(cfgPath); err == nil {
			text := string(raw)
			// systemd unit: WorkingDirectory=<dir> or ExecStart=... --data-dir <dir>
			for _, line := range strings.Split(text, "\n") {
				trimmed := strings.TrimSpace(line)
				if val, ok := strings.CutPrefix(trimmed, "ExecStart="); ok {
					if dd := extractDataDirFromArgString(val); dd != "" {
						return absCleanPath(dd), true
					}
				}
			}
			for _, line := range strings.Split(text, "\n") {
				trimmed := strings.TrimSpace(line)
				if val, ok := strings.CutPrefix(trimmed, "WorkingDirectory="); ok {
					val = strings.Trim(strings.TrimSpace(val), `"`)
					if val != "" {
						return absCleanPath(val), true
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
							return absCleanPath(val), true
						}
					}
				}
			}
		}
	}
	return "", false
}

// serviceOwnsTarget checks whether a running native service belongs to the selected gateway instance.
//   - Windows Task Scheduler: never trusts st.PID (which comes from findOtherMgyPID() across all mgy.exe);
//     matches strictly on the task's actual registered data directory from Task Scheduler XML.
//   - Linux systemd / macOS launchd: matches on verified service PID or manifest data directory.
//   - When --port is explicitly supplied, requires a matched gateway on that port (and consistency with
//     any live runtime.json listen_port) so `mgy stop --port <other>` never stops a live service on another port.
func serviceOwnsTarget(ctx context.Context, st service.Status, backend string, target matchedServiceTarget) bool {
	if target.PortExplicit {
		if !target.MatchedGateway {
			return false
		}
		if target.RuntimePort > 0 && target.Port > 0 && target.RuntimePort != target.Port {
			return false
		}
	}
	if backend != "windows-task-scheduler" && backend != "windows-hkcu-run" {
		if st.PID > 0 && target.PID > 0 && st.PID == target.PID {
			return true
		}
	}
	svcDir, ok := inferServiceDataDir(ctx, st, backend)
	if !ok || svcDir == "" {
		return false
	}
	return sameFilePath(target.DataDir, svcDir)
}

// stopMatchedOSServiceIfRunning stops the native OS service ONLY when:
//  1. It uses a supervised keep-alive backend (windows-task-scheduler, macos-launchd, linux-systemd).
//     Windows HKCU Run fallback has no auto-respawn and its Stop() kills all matching mgy.exe processes
//     across profiles, so HKCU Run is intentionally skipped here in favor of authenticated HTTP shutdown.
//  2. The service demonstrably owns the target gateway instance.
//  3. After mgr.Stop(), re-verifies mgr.Status confirms the supervisor is no longer running.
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
	if backend == "windows-hkcu-run" {
		return false, backend, nil
	}
	if !serviceOwnsTarget(ctx, st, backend, target) {
		return false, backend, nil
	}

	sCtx, sCancel := context.WithTimeout(ctx, 15*time.Second)
	stopErr := mgr.Stop(sCtx)
	sCancel()
	if stopErr != nil {
		return false, backend, stopErr
	}

	// Re-verify service state so backends that return nil on best-effort stop (e.g. launchctl)
	// cannot report success while the supervisor is still running.
	verifyDeadline := time.Now().Add(3 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(verifyDeadline) {
		verifyDeadline = dl
	}
	for {
		vCtx, vCancel := context.WithTimeout(ctx, 2*time.Second)
		after, vErr := mgr.Status(vCtx)
		vCancel()
		if vErr == nil && !after.Running {
			return true, backend, nil
		}
		if ctx.Err() != nil {
			return false, backend, ctx.Err()
		}
		if time.Now().After(verifyDeadline) {
			if vErr != nil {
				return false, backend, fmt.Errorf("verify service stopped: %w", vErr)
			}
			return false, backend, fmt.Errorf("service %s is still running after stop", backend)
		}
		step := 200 * time.Millisecond
		if rem := time.Until(verifyDeadline); rem > 0 && rem < step {
			step = rem
		}
		time.Sleep(step)
	}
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
	lockHeld, lockExists := false, false
	if deps.probeLockHeld != nil && dataDir != "" {
		lockHeld, lockExists = deps.probeLockHeld(dataDir)
	}
	var runtimeMeta *gatewayRuntimeMetadata
	// When gateway.lock exists on disk but is NOT held, any leftover runtime.json came from a
	// crashed or hard-killed instance (e.g., SIGKILL or Windows schtasks /end) and is guaranteed stale.
	if deps.readRuntime != nil && dataDir != "" && (!lockExists || lockHeld) {
		if m, ok := deps.readRuntime(dataDir); ok {
			runtimeMeta = m
		}
	}

	expectedGatewayID := ""
	if runtimeMeta != nil && strings.TrimSpace(runtimeMeta.GatewayID) != "" {
		expectedGatewayID = strings.TrimSpace(runtimeMeta.GatewayID)
	} else if deps.readGatewayID != nil && dataDir != "" {
		expectedGatewayID = strings.TrimSpace(deps.readGatewayID(dataDir))
	}

	interfaceOnlyLive := !portExplicit && lockHeld && runtimeMeta != nil && strings.TrimSpace(runtimeMeta.ControlHost) == ""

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
	allowFallback := !interfaceOnlyLive && (portExplicit || isDefault || lockHeld)
	targets := buildLocalProbeTargets(host, *portFlag, portExplicit, runtimeMeta, allowFallback)
	ctx := context.Background()

	// 1. Credential-free identity + capability probe (never sends admin_token to unrelated processes,
	//    wrong --data-dir profiles, or older gateways whose /api/ catch-all would forward the header).
	var probeRes targetProbeResult
	if len(targets) > 0 {
		probeRes = probeRunningMultigravityTarget(ctx, client, targets, expectedGatewayID, portExplicit)
	}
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
	if interfaceOnlyLive {
		listenInfo = cliStatusListen{
			Host:     runtimeMeta.ListenHost,
			Port:     runtimeMeta.ListenPort,
			ProbeURL: "",
		}
	} else if len(targets) > 0 {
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
	if runtimeMeta != nil && runtimeMeta.PID > 0 {
		if interfaceOnlyLive || (probeRes.Target != nil && runtimeMeta.ListenPort == probeRes.Target.Port) {
			data.PID = runtimeMeta.PID
		}
	}

	waitDeadline := time.Now().Add(time.Duration(*timeoutSec) * time.Second)
	expectLockRelease := lockHeld && lockExists && deps.probeLockHeld != nil
	runtimePort := 0
	if runtimeMeta != nil && runtimeMeta.ListenPort > 0 {
		runtimePort = runtimeMeta.ListenPort
	}

	// 2. If not opted out via --no-service, stop a matching supervised OS service first.
	//    This also cleanly stops LAN-only gateways managed by systemd/launchd/Task Scheduler.
	if !*noServiceFlag && deps.stopOSService != nil {
		svcCtx, svcCancel := context.WithDeadline(ctx, waitDeadline)
		svcStopped, backend, svcErr := deps.stopOSService(svcCtx, matchedServiceTarget{
			DataDir:        dataDir,
			PID:            data.PID,
			Port:           listenInfo.Port,
			RuntimePort:    runtimePort,
			PortExplicit:   portExplicit,
			MatchedGateway: probeRes.Target != nil,
		})
		svcCancel()
		data.ServiceBackend = backend
		if svcErr != nil {
			if errors.Is(svcErr, service.ErrElevationRequired) {
				return emitStopError(opts, deps, cliErrElevationRequired, svcErr.Error(), map[string]any{"backend": backend})
			}
			if errors.Is(svcErr, context.DeadlineExceeded) {
				return emitStopError(
					opts,
					deps,
					cliErrTimeout,
					fmt.Sprintf("timed out stopping OS background service (%s) within %ds: %v", backend, *timeoutSec, svcErr),
					map[string]any{"backend": backend, "phase": "service_stop", "timeout_seconds": *timeoutSec},
				)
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

	// Re-check whether the gateway is already offline after stopping its supervised OS service.
	// Always perform at least one immediate liveness/lock probe even if waitDeadline just elapsed
	// so a completed service stop never falls through into an expired HTTP POST returning network_error.
	if probeRes.Target != nil && data.ServiceStopped {
		svcCheckDeadline := time.Now().Add(2500 * time.Millisecond)
		if waitDeadline.Before(svcCheckDeadline) {
			svcCheckDeadline = waitDeadline
		}
		if isGatewayOfflineOnce(ctx, client, listenInfo.ProbeURL, dataDir, expectLockRelease, deps.probeLockHeld, 500*time.Millisecond) ||
			(time.Until(svcCheckDeadline) > 0 && waitForGatewayOffline(ctx, client, listenInfo.ProbeURL, dataDir, expectLockRelease, deps.probeLockHeld, svcCheckDeadline, sleepFn)) {
			data.Stopped = true
			return emitStopSuccess(opts, deps, data)
		}
		if time.Until(waitDeadline) <= 0 {
			return emitStopError(
				opts,
				deps,
				cliErrTimeout,
				fmt.Sprintf("service %s stopped, but gateway on %s did not finish shutting down within %ds", data.ServiceBackend, listenInfo.ProbeURL, *timeoutSec),
				map[string]any{"timeout_seconds": *timeoutSec, "backend": data.ServiceBackend},
			)
		}
	}

	// 3. No reachable HTTP loopback target:
	//    - If a matching supervised OS service was stopped, verify any held instance lock has actually released.
	//    - If the instance lock is still held without a service path (e.g. foreground LAN-only bind), return conflict.
	//    - Otherwise report idempotent already_stopped=true.
	if probeRes.Target == nil {
		if data.ServiceStopped {
			if expectLockRelease {
				if !waitForLockRelease(dataDir, deps.probeLockHeld, waitDeadline, sleepFn) {
					return emitStopError(
						opts,
						deps,
						cliErrTimeout,
						fmt.Sprintf("service %s stopped, but gateway instance lock in %s was not released within %ds", data.ServiceBackend, dataDir, *timeoutSec),
						map[string]any{"timeout_seconds": *timeoutSec},
					)
				}
			}
			data.Stopped = true
			return emitStopSuccess(opts, deps, data)
		}
		if interfaceOnlyLive {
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
			if isGatewayOfflineOnce(ctx, client, listenInfo.ProbeURL, dataDir, expectLockRelease, deps.probeLockHeld, 500*time.Millisecond) ||
				waitForGatewayOffline(ctx, client, listenInfo.ProbeURL, dataDir, expectLockRelease, deps.probeLockHeld, waitDeadline, sleepFn) {
				data.Stopped = true
				return emitStopSuccess(opts, deps, data)
			}
			if errors.Is(reqErr, context.DeadlineExceeded) || time.Until(waitDeadline) <= 0 {
				return emitStopError(
					opts,
					deps,
					cliErrTimeout,
					fmt.Sprintf("gateway on %s did not stop within %ds", listenInfo.ProbeURL, *timeoutSec),
					map[string]any{"timeout_seconds": *timeoutSec},
				)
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
	Target                 *loopbackProbeTarget
	Version                string
	GatewayID              string
	SupportsLocalShutdown  bool
	SupportsLocalPairWait  bool
	SupportsLocalPairQuiet bool
	ForeignProcess         bool
	ForeignPort            int
	ProfileMismatch        bool
	MismatchPort           int
}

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
			Version        string `json:"version"`
			AppName        string `json:"app_name"`
			LocalShutdown  bool   `json:"local_shutdown"`
			LocalPairWait  bool   `json:"local_pair_wait"`
			LocalPairQuiet bool   `json:"local_pair_quiet"`
			GatewayID      string `json:"gateway_id"`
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
		res.SupportsLocalPairWait = verResp.LocalPairWait
		res.SupportsLocalPairQuiet = verResp.LocalPairQuiet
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

func waitForLockRelease(dataDir string, probeLockHeld func(string) (bool, bool), deadline time.Time, sleepFn func(time.Duration)) bool {
	if probeLockHeld == nil {
		return true
	}
	for {
		if held, _ := probeLockHeld(dataDir); !held {
			return true
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		step := 150 * time.Millisecond
		if remaining < step {
			step = remaining
		}
		sleepFn(step)
	}
}

func isGatewayOfflineOnce(
	ctx context.Context,
	client *http.Client,
	probeBase string,
	dataDir string,
	expectLockRelease bool,
	probeLockHeld func(string) (bool, bool),
	pollTimeout time.Duration,
) bool {
	if pollTimeout <= 0 {
		pollTimeout = 500 * time.Millisecond
	}
	pollCtx, cancel := context.WithTimeout(ctx, pollTimeout)
	defer cancel()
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
			listenerClosed = true
		}
	}
	if !listenerClosed {
		return false
	}
	if !expectLockRelease || probeLockHeld == nil {
		return true
	}
	held, _ := probeLockHeld(dataDir)
	return !held
}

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
		if isGatewayOfflineOnce(ctx, client, probeBase, dataDir, expectLockRelease, probeLockHeld, pollTimeout) {
			return true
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
		_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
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
			"ℹ️  Il gateway locale non è in esecuzione (%s).\n",
			"ℹ️  Lokalna brama nie jest uruchomiona (%s).\n",
			"ℹ️  البوابة المحلية غير قيد التشغيل (%s).\n",
			"ℹ️  Локальний шлюз зараз не запущено (%s).\n",
			"ℹ️  השער המקומי אינו פועל כרגע (%s).\n",
			"ℹ️  Get laluan tempatan tidak sedang berjalan (%s).\n",
			addr,
		))
		return 0
	}
	_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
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
		"✅ Gateway locale arrestato correttamente (%s).\n",
		"✅ Lokalna brama została bezpiecznie zatrzymana (%s).\n",
		"✅ تم إيقاف البوابة المحلية بأمان (%s).\n",
		"✅ Локальний шлюз коректно зупинено (%s).\n",
		"✅ השער המקומי נעצר בצורה מסודרת (%s).\n",
		"✅ Get laluan tempatan berjaya dihentikan dengan teratur (%s).\n",
		addr,
	))
	return 0
}

func printStopHelp(w io.Writer) {
	_, _ = fmt.Fprint(w, i18n.T20(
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
		"Uso: mgy stop [--port <porta>] [--timeout <secondi>] [--no-service] [--data-dir <dir>] [--json]\n\nArresta correttamente il gateway locale Multigravity tramite il canale di controllo loopback autenticato, arrestando anche il relativo servizio di sistema in background per evitare il riavvio automatico.\n",
		"Użycie: mgy stop [--port <port>] [--timeout <sekundy>] [--no-service] [--data-dir <katalog>] [--json]\n\nBezpiecznie zatrzymuje działającą lokalną bramę Multigravity przez uwierzytelniony lokalny kanał sterowania oraz zatrzymuje powiązaną usługę w tle systemu, aby zapobiec automatycznemu ponownemu uruchomieniu.\n",
		"الاستخدام: mgy stop [--port <port>] [--timeout <seconds>] [--no-service] [--data-dir <dir>] [--json]\n\nإيقاف بوابة Multigravity المحلية قيد التشغيل بأمان عبر قناة التحكم المحلية المصادَق عليها، مع إيقاف أي خدمة خلفية مطابقة في النظام لمنع إعادة التشغيل التلقائي.\n",
		"Використання: mgy stop [--port <порт>] [--timeout <сек>] [--no-service] [--data-dir <каталог>] [--json]\n\nКоректно зупиняє запущений локальний шлюз Multigravity через автентифікований локальний канал керування та зупиняє відповідну фонову службу ОС, щоб запобігти автоматичному перезапуску.\n",
		"שימוש: mgy stop [--port <פורט>] [--timeout <שניות>] [--no-service] [--data-dir <תיקייה>] [--json]\n\nעוצר בצורה מסודרת את שער Multigravity המקומי הפועל דרך ערוץ הבקרה המקומי המאומת, ועוצר גם את שירות הרקע התואם של מערכת ההפעלה כדי למנוע הפעלה מחדש אוטומטית.\n",
		"Penggunaan: mgy stop [--port <port>] [--timeout <saat>] [--no-service] [--data-dir <dir>] [--json]\n\nMenghentikan get laluan Multigravity tempatan yang sedang berjalan secara teratur melalui saluran kawalan gelung balik yang disahkan, sambil menghentikan perkhidmatan latar belakang OS yang sepadan untuk mengelakkan mula semula automatik.\n",
	))
}
