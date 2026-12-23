package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
)

const (
	adminPairSessionsPrefix   = "/api/v1/admin/pair-sessions/"
	defaultPairWaitTimeoutSec = 60
	maxPairWaitTimeoutSec     = 300
)

type localDiscoveryDeps struct {
	httpClient    *http.Client
	controlHost   func() string
	getDataDir    func() string
	readRuntime   func(dataDir string) (*gatewayRuntimeMetadata, bool)
	readGatewayID func(dataDir string) string
	probeLockHeld func(dataDir string) (held bool, exists bool)
	isDefaultDir  func(dataDir string) bool
}

type localDiscoveryResult struct {
	Probe             targetProbeResult
	Listen            cliStatusListen
	DataDir           string
	LockHeld          bool
	LockExists        bool
	InterfaceOnlyLive bool
	RuntimeMeta       *gatewayRuntimeMetadata
}

func discoverLocalGateway(
	ctx context.Context,
	port int,
	portExplicit bool,
	deps localDiscoveryDeps,
) localDiscoveryResult {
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
	// Discard stale runtime.json when gateway.lock exists on disk but is no longer held.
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

	isDefault := deps.isDefaultDir == nil || deps.isDefaultDir(dataDir)
	allowFallback := !interfaceOnlyLive && (portExplicit || isDefault || lockHeld)
	targets := buildLocalProbeTargets(host, port, portExplicit, runtimeMeta, allowFallback)

	var probeRes targetProbeResult
	if len(targets) > 0 {
		probeRes = probeRunningMultigravityTarget(ctx, client, targets, expectedGatewayID, portExplicit)
	}

	listen := cliStatusListen{
		Host:     host,
		Port:     port,
		ProbeURL: formatLoopbackProbeURL(host, port),
	}
	if interfaceOnlyLive {
		listen = cliStatusListen{
			Host:     runtimeMeta.ListenHost,
			Port:     runtimeMeta.ListenPort,
			ProbeURL: "",
		}
	} else if len(targets) > 0 {
		listen = cliStatusListen{
			Host:     targets[0].Host,
			Port:     targets[0].Port,
			ProbeURL: formatLoopbackProbeURL(targets[0].Host, targets[0].Port),
		}
	}
	if probeRes.Target != nil {
		listen = cliStatusListen{
			Host:     probeRes.Target.Host,
			Port:     probeRes.Target.Port,
			ProbeURL: formatLoopbackProbeURL(probeRes.Target.Host, probeRes.Target.Port),
		}
	}

	return localDiscoveryResult{
		Probe:             probeRes,
		Listen:            listen,
		DataDir:           dataDir,
		LockHeld:          lockHeld,
		LockExists:        lockExists,
		InterfaceOnlyLive: interfaceOnlyLive,
		RuntimeMeta:       runtimeMeta,
	}
}

func isValidPairingSessionID(id string) bool {
	if len(id) < 4 || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

// newAdminPairSessionWaitHandler builds the 4-layer loopback-authenticated wait handler:
// GET /api/v1/admin/pair-sessions/{id}/wait?timeout=60
// When shutdownCtx is canceled during gateway shutdown, active waits abort immediately with 503
// so http.Server.Shutdown does not stall for the full shutdown deadline.
func newAdminPairSessionWaitHandler(authHandler *auth.AuthHandler, shutdownCtx context.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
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
		if shutdownCtx != nil && shutdownCtx.Err() != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok":      false,
				"error":   "gateway_shutting_down",
				"message": "gateway is shutting down",
			})
			return
		}

		rest := strings.TrimPrefix(r.URL.Path, adminPairSessionsPrefix)
		if !strings.HasSuffix(rest, "/wait") {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"ok":      false,
				"error":   "not_found",
				"message": "unknown pair session endpoint",
			})
			return
		}
		sessionID := strings.TrimSuffix(rest, "/wait")
		if !isValidPairingSessionID(sessionID) {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   "invalid_args",
				"message": "invalid pairing session_id",
			})
			return
		}

		timeoutSec := 30
		if raw := strings.TrimSpace(r.URL.Query().Get("timeout")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > maxPairWaitTimeoutSec {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"ok":      false,
					"error":   "invalid_args",
					"message": fmt.Sprintf("invalid timeout %q (expected 1-%d seconds)", raw, maxPairWaitTimeoutSec),
				})
				return
			}
			timeoutSec = v
		}

		waitCtx, cancel := context.WithTimeout(r.Context(), time.Duration(timeoutSec)*time.Second)
		defer cancel()
		if shutdownCtx != nil {
			stopShutdownWatch := context.AfterFunc(shutdownCtx, cancel)
			defer stopShutdownWatch()
		}

		outcome, found := authHandler.WaitPairingSession(waitCtx, sessionID)
		if !found {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"ok":      false,
				"error":   "not_found",
				"message": "pairing session not found",
			})
			return
		}
		if outcome.Status == auth.PairingStatusPending && shutdownCtx != nil && shutdownCtx.Err() != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok":      false,
				"error":   "gateway_shutting_down",
				"message": "gateway is shutting down",
			})
			return
		}

		statusStr := string(outcome.Status)
		if outcome.Status == auth.PairingStatusPending {
			statusStr = "timeout"
		}
		resp := map[string]any{
			"ok":         true,
			"session_id": outcome.SessionID,
			"status":     statusStr,
			"expires_at": outcome.ExpiresAt.UTC().Format(time.RFC3339),
		}
		if outcome.Device != nil {
			resp["device"] = outcome.Device
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

type cliPairData struct {
	Mode             string              `json:"mode"`
	SessionID        string              `json:"session_id,omitempty"`
	Code             string              `json:"code"`
	URI              string              `json:"uri"`
	ExpiresAt        string              `json:"expires_at,omitempty"`
	ExpiresInSeconds int                 `json:"expires_in_seconds"`
	Endpoints        []auth.EndpointInfo `json:"endpoints"`
	GatewayID        string              `json:"gateway_id,omitempty"`
	Listen           cliStatusListen     `json:"listen"`
}

type cliHubPairData struct {
	Mode             string          `json:"mode"`
	Code             string          `json:"code"`
	FormattedCode    string          `json:"formatted_code"`
	NodeName         string          `json:"node_name"`
	LANURL           string          `json:"lan_url,omitempty"`
	ExpiresInSeconds int             `json:"expires_in_seconds"`
	Listen           cliStatusListen `json:"listen"`
}

type cliPairWaitData struct {
	Mode      string                    `json:"mode"`
	SessionID string                    `json:"session_id"`
	Status    string                    `json:"status"`
	Paired    bool                      `json:"paired"`
	Expired   bool                      `json:"expired"`
	ExpiresAt string                    `json:"expires_at,omitempty"`
	Device    *auth.PairedDeviceSummary `json:"device,omitempty"`
}

type pairDeps struct {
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
	isTTY           func() bool
	copyFn          func(string) error
	openFn          func(string) error
	now             func() time.Time
}

func defaultPairDeps() pairDeps {
	return pairDeps{
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		httpClient:      newLocalStatusHTTPClient(3 * time.Second),
		readAdminToken:  readLocalAdminTokenReadOnly,
		controlHost:     localControlHost,
		defaultPortFunc: defaultPort,
		getDataDir:      config.GetDataDir,
		readRuntime:     readRuntimeMetadata,
		readGatewayID:   readLocalGatewayIDReadOnly,
		probeLockHeld:   probeInstanceLockHeld,
		isDefaultDir:    isDefaultGatewayDataDir,
		isTTY:           func() bool { return isInteractiveFile(os.Stdout) },
		copyFn:          copyTextToClipboard,
		openFn:          openLocalFileInBrowser,
		now:             time.Now,
	}
}

func runPairCmd(args []string, opts globalCLIOptions) {
	code := executePairCmd(args, opts, defaultPairDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executePairCmd(args []string, opts globalCLIOptions, deps pairDeps) int {
	if deps.stdout == nil {
		deps.stdout = os.Stdout
	}
	if deps.stderr == nil {
		deps.stderr = os.Stderr
	}
	nowFn := deps.now
	if nowFn == nil {
		nowFn = time.Now
	}

	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
	}

	portVal := 58900
	if deps.defaultPortFunc != nil {
		portVal = deps.defaultPortFunc()
	}
	portFlag := fs.Int("port", portVal, i18n.Cat("gateway.devices_cli.gateway_port"))
	copyFlag := fs.Bool("copy", false, i18n.Cat("gateway.pair_cli.copy_the_generated_pairing_uri_to_th"))
	copyShortFlag := fs.Bool("c", false, i18n.Cat("gateway.pair_cli.shorthand_for_copy"))
	uriOnlyFlag := fs.Bool("uri", false, i18n.Cat("gateway.pair_cli.print_only_the_raw_single_line_pairi"))
	openFlag := fs.Bool("open", false, i18n.Cat("gateway.pair_cli.generate_a_local_offline_vector_qr_c"))
	pngFlag := fs.String("png", "", i18n.Cat("gateway.pair_cli.save_a_crisp_pairing_qr_code_png_ima"))
	hubFlag := fs.Bool("hub", false, i18n.Cat("gateway.pair_cli.issue_a_6_char_lan_hub_confirmation"))
	waitFlag := fs.Bool("wait", false, "Wait for the generated pairing session to complete (interactive CLI)")
	waitSessionFlag := fs.String("wait-session", "", "Wait for an existing pairing session_id to complete")
	timeoutFlag := fs.Int("timeout", defaultPairWaitTimeoutSec, "Seconds to wait for pairing completion (1-300)")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		return emitPairError(opts, deps, cliErrInvalidArgs, err.Error(), nil, nil)
	}
	if fs.NArg() > 0 {
		return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("unexpected arguments for pair: %s", strings.Join(fs.Args(), " ")), nil, nil)
	}
	if *portFlag < 1 || *portFlag > 65535 {
		return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid port %d (expected 1-65535)", *portFlag), nil, nil)
	}
	if *timeoutFlag < 1 || *timeoutFlag > maxPairWaitTimeoutSec {
		return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid timeout %d (expected 1-%d seconds)", *timeoutFlag, maxPairWaitTimeoutSec), nil, nil)
	}

	portExplicit := false
	waitSessionExplicit := false
	timeoutExplicit := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "port":
			portExplicit = true
		case "wait-session":
			waitSessionExplicit = true
		case "timeout":
			timeoutExplicit = true
		}
	})
	effectiveTimeout := *timeoutFlag
	if *waitFlag && !timeoutExplicit {
		effectiveTimeout = maxPairWaitTimeoutSec
	}

	shouldCopy := *copyFlag || *copyShortFlag
	uriOnly := *uriOnlyFlag
	shouldOpen := *openFlag
	pngPath := strings.TrimSpace(*pngFlag)
	waitSessionID := strings.TrimSpace(*waitSessionFlag)

	if waitSessionExplicit {
		if !isValidPairingSessionID(waitSessionID) {
			return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid --wait-session value %q", *waitSessionFlag), nil, nil)
		}
		if *hubFlag || *waitFlag || shouldCopy || uriOnly || shouldOpen || pngPath != "" {
			return emitPairError(opts, deps, cliErrInvalidArgs, "--wait-session cannot be combined with --hub, --wait, --open, --copy, --uri, or --png", nil, nil)
		}
	}
	if *hubFlag && *waitFlag {
		return emitPairError(opts, deps, cliErrInvalidArgs, "--hub cannot be combined with --wait", nil, nil)
	}
	if opts.JSON {
		if *waitFlag {
			return emitPairError(opts, deps, cliErrInvalidArgs, "--wait cannot be combined with --json; run 'mgy pair --json' first and then 'mgy pair --wait-session <session_id> --json'", nil, nil)
		}
		if shouldCopy || uriOnly || shouldOpen || pngPath != "" {
			return emitPairError(opts, deps, cliErrInvalidArgs, "interactive output flags (--open, --copy, --uri, --png) cannot be combined with --json", nil, nil)
		}
	}

	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(3 * time.Second)
	}
	ctx := context.Background()

	disc := discoverLocalGateway(ctx, *portFlag, portExplicit, localDiscoveryDeps{
		httpClient:    client,
		controlHost:   deps.controlHost,
		getDataDir:    deps.getDataDir,
		readRuntime:   deps.readRuntime,
		readGatewayID: deps.readGatewayID,
		probeLockHeld: deps.probeLockHeld,
		isDefaultDir:  deps.isDefaultDir,
	})

	if disc.Probe.Target == nil {
		if disc.Probe.ForeignProcess {
			return emitPairError(opts, deps, cliErrConflict, fmt.Sprintf("port %d is occupied by a non-Multigravity process; refusing to send pairing request", disc.Probe.ForeignPort), nil, map[string]any{"port": disc.Probe.ForeignPort})
		}
		if disc.Probe.ProfileMismatch {
			return emitPairError(opts, deps, cliErrConflict, fmt.Sprintf("gateway on port %d belongs to a different data directory (gateway_id mismatch)", disc.Probe.MismatchPort), nil, map[string]any{"port": disc.Probe.MismatchPort})
		}
		if disc.InterfaceOnlyLive {
			return emitPairError(opts, deps, cliErrConflict, fmt.Sprintf("running gateway (pid=%d) is bound to non-loopback address %s:%d and has no reachable loopback control endpoint", disc.RuntimeMeta.PID, disc.RuntimeMeta.ListenHost, disc.RuntimeMeta.ListenPort), nil, map[string]any{
				"pid":         disc.RuntimeMeta.PID,
				"listen_host": disc.RuntimeMeta.ListenHost,
				"listen_port": disc.RuntimeMeta.ListenPort,
			})
		}
		if disc.LockHeld {
			return emitPairError(opts, deps, cliErrConflict, fmt.Sprintf("instance lock in %s is held by a running gateway with no reachable loopback control endpoint", disc.DataDir), nil, map[string]any{"data_dir": disc.DataDir})
		}
		if opts.JSON {
			return emitPairError(opts, deps, cliErrGatewayOffline, fmt.Sprintf("unable to connect to local Multigravity gateway (port %d)", disc.Listen.Port), nil, map[string]any{"port": disc.Listen.Port})
		}
		printPairOfflineHuman(deps.stderr, disc.Listen.Port)
		return 1
	}

	adminToken := ""
	if deps.readAdminToken != nil {
		adminToken = strings.TrimSpace(deps.readAdminToken())
	}

	// Step 2 of two-step pairing: wait for an existing session_id to finish.
	if waitSessionID != "" {
		return executePairWaitSession(ctx, waitSessionID, effectiveTimeout, disc, adminToken, opts, deps)
	}

	if *hubFlag {
		return executeHubPairCmd(ctx, disc, adminToken, uriOnly, shouldCopy, opts, deps)
	}

	if *waitFlag && !disc.Probe.SupportsLocalPairWait {
		return emitPairError(
			opts,
			deps,
			cliErrConflict,
			"running gateway version does not support --wait pairing session tracking; restart the gateway to upgrade",
			nil,
			map[string]any{"running_version": disc.Probe.Version},
		)
	}

	sessionURL := disc.Listen.ProbeURL + "/api/v1/auth/session"
	if opts.JSON {
		if !disc.Probe.SupportsLocalPairQuiet {
			return emitPairError(
				opts,
				deps,
				cliErrConflict,
				"running gateway version does not advertise quiet pairing support; restart the gateway before running 'mgy pair --json'",
				nil,
				map[string]any{"running_version": disc.Probe.Version},
			)
		}
		sessionURL += "?quiet=1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sessionURL, nil)
	if err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to create pairing request: %v", err), nil, nil)
	}
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	resp, err := client.Do(req)
	if err != nil {
		return emitPairError(opts, deps, cliErrNetworkError, fmt.Sprintf("unable to connect to gateway (%s): %v", disc.Listen.ProbeURL, err), nil, map[string]any{"port": disc.Listen.Port})
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusTooManyRequests {
			retryAfter := parseRetryAfterSeconds(resp.Header.Get("Retry-After"), 60)
			return emitPairError(opts, deps, cliErrRateLimited, "too many pairing session requests; please retry later", &retryAfter, map[string]any{"http_status": resp.StatusCode})
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			if !opts.JSON {
				printPairRefusedHuman(deps.stderr, resp.StatusCode, strings.TrimSpace(string(body)))
				return 1
			}
			return emitPairError(opts, deps, cliErrUnauthorized, "gateway rejected pairing session request: administrator token required", nil, map[string]any{"http_status": resp.StatusCode})
		}
		if !opts.JSON {
			printPairRefusedHuman(deps.stderr, resp.StatusCode, strings.TrimSpace(string(body)))
			return 1
		}
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("gateway refused to issue pairing code (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body))), nil, map[string]any{"http_status": resp.StatusCode})
	}

	var sessionResp struct {
		SessionID string              `json:"session_id"`
		Code      string              `json:"code"`
		URI       string              `json:"uri"`
		ExpiresAt time.Time           `json:"expires_at"`
		Endpoints []auth.EndpointInfo `json:"endpoints"`
	}
	if err := json.Unmarshal(body, &sessionResp); err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to parse gateway pairing response: %v", err), nil, nil)
	}

	if opts.JSON {
		endpoints := sessionResp.Endpoints
		if endpoints == nil {
			endpoints = []auth.EndpointInfo{}
		}
		expiresAtStr := ""
		expiresInSec := 0
		if !sessionResp.ExpiresAt.IsZero() {
			expiresAtStr = sessionResp.ExpiresAt.UTC().Format(time.RFC3339)
			rem := int(sessionResp.ExpiresAt.Sub(nowFn()).Round(time.Second) / time.Second)
			if rem > 0 {
				expiresInSec = rem
			}
		}
		data := cliPairData{
			Mode:             "device",
			SessionID:        sessionResp.SessionID,
			Code:             sessionResp.Code,
			URI:              sessionResp.URI,
			ExpiresAt:        expiresAtStr,
			ExpiresInSeconds: expiresInSec,
			Endpoints:        endpoints,
			GatewayID:        disc.Probe.GatewayID,
			Listen:           disc.Listen,
		}
		if err := writeCLIJSONOK(deps.stdout, "pair", data); err != nil {
			return 1
		}
		return 0
	}

	isTTY := false
	if deps.isTTY != nil {
		isTTY = deps.isTTY()
	}
	outputPairingSessionWithOptions(deps.stdout, deps.stderr, pairingOutputOptions{
		Code:        sessionResp.Code,
		URI:         sessionResp.URI,
		ExpiresAt:   sessionResp.ExpiresAt,
		URIOnly:     uriOnly,
		CopyClip:    shouldCopy,
		OpenBrowser: shouldOpen,
		PNGPath:     pngPath,
		DataDir:     disc.DataDir,
		IsTTY:       isTTY,
		CopyFn:      deps.copyFn,
		OpenFn:      deps.openFn,
	})

	if *waitFlag {
		if strings.TrimSpace(sessionResp.SessionID) == "" || !disc.Probe.SupportsLocalPairWait {
			_, _ = fmt.Fprintln(deps.stderr, "⚠️  Running gateway does not support --wait session tracking.")
			return 1
		}
		return executePairWaitSession(ctx, sessionResp.SessionID, effectiveTimeout, disc, adminToken, opts, deps)
	}
	return 0
}

func executePairWaitSession(
	ctx context.Context,
	sessionID string,
	timeoutSec int,
	disc localDiscoveryResult,
	adminToken string,
	opts globalCLIOptions,
	deps pairDeps,
) int {
	if !disc.Probe.SupportsLocalPairWait {
		return emitPairError(
			opts,
			deps,
			cliErrConflict,
			"running gateway version does not advertise local_pair_wait capability; refusing to send admin_token",
			nil,
			map[string]any{"running_version": disc.Probe.Version},
		)
	}
	if adminToken == "" {
		return emitPairError(opts, deps, cliErrUnauthorized, "admin_token not found for this data directory; cannot authenticate pair wait request", nil, nil)
	}

	waitClient := newWaitHTTPClient(deps.httpClient, time.Duration(timeoutSec)*time.Second+10*time.Second)
	waitCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second+8*time.Second)
	defer cancel()

	waitURL := fmt.Sprintf("%s%s%s/wait?timeout=%d", disc.Listen.ProbeURL, adminPairSessionsPrefix, url.PathEscape(sessionID), timeoutSec)
	req, err := http.NewRequestWithContext(waitCtx, http.MethodGet, waitURL, nil)
	if err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to create pair wait request: %v", err), nil, nil)
	}
	req.Header.Set("Authorization", "Bearer "+adminToken)

	resp, err := waitClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || waitCtx.Err() == context.DeadlineExceeded {
			return emitPairError(opts, deps, cliErrTimeout, fmt.Sprintf("timed out waiting for pairing session %s after %ds", sessionID, timeoutSec), nil, map[string]any{
				"session_id":      sessionID,
				"status":          "timeout",
				"expired":         false,
				"timeout_seconds": timeoutSec,
			})
		}
		return emitPairError(opts, deps, cliErrNetworkError, fmt.Sprintf("failed to contact gateway pair wait endpoint: %v", err), nil, map[string]any{"session_id": sessionID})
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return emitPairError(opts, deps, cliErrUnauthorized, "gateway rejected pair wait request: admin_token unauthorized or non-loopback", nil, map[string]any{"http_status": resp.StatusCode})
	case http.StatusNotFound:
		return emitPairError(opts, deps, cliErrNotFound, fmt.Sprintf("pairing session %s not found", sessionID), nil, map[string]any{"session_id": sessionID})
	case http.StatusBadRequest:
		return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid pair wait request: %s", strings.TrimSpace(string(body))), nil, map[string]any{"session_id": sessionID})
	case http.StatusServiceUnavailable:
		return emitPairError(opts, deps, cliErrGatewayOffline, "gateway is shutting down while waiting for pairing session", nil, map[string]any{"session_id": sessionID, "http_status": resp.StatusCode})
	case http.StatusOK:
	default:
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("gateway pair wait endpoint returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), nil, map[string]any{"http_status": resp.StatusCode})
	}

	var waitResp struct {
		OK        bool                      `json:"ok"`
		SessionID string                    `json:"session_id"`
		Status    string                    `json:"status"`
		ExpiresAt string                    `json:"expires_at"`
		Device    *auth.PairedDeviceSummary `json:"device"`
	}
	if err := json.Unmarshal(body, &waitResp); err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to parse gateway pair wait response: %v", err), nil, nil)
	}

	switch waitResp.Status {
	case "paired":
		if opts.JSON {
			data := cliPairWaitData{
				Mode:      "wait",
				SessionID: waitResp.SessionID,
				Status:    "paired",
				Paired:    true,
				Expired:   false,
				ExpiresAt: waitResp.ExpiresAt,
				Device:    waitResp.Device,
			}
			if err := writeCLIJSONOK(deps.stdout, "pair", data); err != nil {
				return 1
			}
			return 0
		}
		devLabel := ""
		if waitResp.Device != nil {
			devLabel = fmt.Sprintf("%s (%s, %s)", waitResp.Device.DeviceName, waitResp.Device.Platform, waitResp.Device.DeviceID)
		}
		_, _ = fmt.Fprintf(deps.stdout, "✅ Paired device: %s\n", devLabel)
		return 0

	case "failed":
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("pairing session %s failed on gateway while persisting device credentials", sessionID), nil, map[string]any{
			"session_id": sessionID,
			"status":     "failed",
			"expired":    false,
			"expires_at": waitResp.ExpiresAt,
		})

	case "expired":
		return emitPairError(opts, deps, cliErrTimeout, fmt.Sprintf("pairing session %s expired before a device paired", sessionID), nil, map[string]any{
			"session_id": sessionID,
			"status":     "expired",
			"expired":    true,
			"expires_at": waitResp.ExpiresAt,
		})

	default:
		return emitPairError(opts, deps, cliErrTimeout, fmt.Sprintf("timed out waiting for pairing session %s after %ds", sessionID, timeoutSec), nil, map[string]any{
			"session_id":      sessionID,
			"status":          "timeout",
			"expired":         false,
			"expires_at":      waitResp.ExpiresAt,
			"timeout_seconds": timeoutSec,
		})
	}
}

func executeHubPairCmd(
	ctx context.Context,
	disc localDiscoveryResult,
	adminToken string,
	uriOnly bool,
	shouldCopy bool,
	opts globalCLIOptions,
	deps pairDeps,
) int {
	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(3 * time.Second)
	}
	u := disc.Listen.ProbeURL + "/api/v1/hub/pair-code"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to create hub pair request: %v", err), nil, nil)
	}
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return emitPairError(opts, deps, cliErrNetworkError, fmt.Sprintf("unable to connect to gateway (%s): %v", disc.Listen.ProbeURL, err), nil, map[string]any{"port": disc.Listen.Port})
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusTooManyRequests {
			retryAfter := parseRetryAfterSeconds(resp.Header.Get("Retry-After"), 60)
			return emitPairError(opts, deps, cliErrRateLimited, "too many hub pairing requests; please retry later", &retryAfter, map[string]any{"http_status": resp.StatusCode})
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return emitPairError(opts, deps, cliErrUnauthorized, fmt.Sprintf("failed to issue Hub confirmation code (HTTP %d): unauthorized", resp.StatusCode), nil, map[string]any{"http_status": resp.StatusCode})
		}
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to issue Hub confirmation code (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body))), nil, map[string]any{"http_status": resp.StatusCode})
	}

	var codeResp hub.HubPairCodeResponse
	if err := json.Unmarshal(body, &codeResp); err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to parse hub pair response: %v", err), nil, nil)
	}

	if opts.JSON {
		data := cliHubPairData{
			Mode:             "hub",
			Code:             codeResp.Code,
			FormattedCode:    codeResp.FormattedCode,
			NodeName:         codeResp.NodeName,
			LANURL:           codeResp.LANURL,
			ExpiresInSeconds: codeResp.ExpiresIn,
			Listen:           disc.Listen,
		}
		if err := writeCLIJSONOK(deps.stdout, "pair", data); err != nil {
			return 1
		}
		return 0
	}

	target := codeResp.LANURL
	if target == "" {
		target = codeResp.NodeName
	}
	if uriOnly {
		_, _ = fmt.Fprintln(deps.stdout, codeResp.Code)
	} else {
		_, _ = fmt.Fprintln(deps.stdout)
		_, _ = fmt.Fprintln(deps.stdout, "  ==================================================================")
		_, _ = fmt.Fprint(deps.stdout, i18n.CatKV("gateway.pair_cli.lan_hub_confirmation_code_p1_code_p2", "p1", codeResp.NodeName, "p2", codeResp.FormattedCode, "p3", codeResp.ExpiresIn, "p4", target, "p5", codeResp.Code))
		_, _ = fmt.Fprintln(deps.stdout, "  ==================================================================")
		_, _ = fmt.Fprintln(deps.stdout)
	}
	if shouldCopy && deps.copyFn != nil {
		if err := deps.copyFn(codeResp.Code); err != nil {
			_, _ = i18n.CLIPrint(deps.stderr, i18n.CatKV("gateway.pair_cli.could_not_copy_to_clipboard_p1", "p1", err))
		} else {
			_, _ = fmt.Fprint(deps.stdout, i18n.Cat("gateway.pair_cli.hub_confirmation_code_copied_to_clip"))
		}
	}
	return 0
}

func newWaitHTTPClient(base *http.Client, timeout time.Duration) *http.Client {
	if base == nil {
		return newLocalStatusHTTPClient(timeout)
	}
	cp := *base
	cp.Timeout = timeout
	return &cp
}

func parseRetryAfterSeconds(raw string, fallback int) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback
	}
	if sec, err := strconv.Atoi(trimmed); err == nil && sec > 0 {
		return sec
	}
	if t, err := http.ParseTime(trimmed); err == nil {
		sec := int(time.Until(t).Round(time.Second) / time.Second)
		if sec > 0 {
			return sec
		}
	}
	return fallback
}

func emitPairError(opts globalCLIOptions, deps pairDeps, code, msg string, retryAfter *int, details map[string]any) int {
	if opts.JSON {
		_ = writeCLIJSONError(deps.stdout, "pair", code, msg, retryAfter, details)
		return 1
	}
	_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
	return 1
}

func printPairOfflineHuman(errOut io.Writer, targetPort int) {
	_, _ = fmt.Fprint(errOut, i18n.CatKV("gateway.pair_cli.unable_to_connect_to_gateway_port_p1", "p1", targetPort))
	_, _ = fmt.Fprint(errOut, i18n.Cat("gateway.pair_cli.please_make_sure_the_gateway_is_runn"))
}

func printPairRefusedHuman(errOut io.Writer, statusCode int, body string) {
	_, _ = fmt.Fprint(errOut, i18n.CatKV("gateway.pair_cli.gateway_refused_to_issue_pairing_cod", "p1", statusCode, "p2", body))
	if statusCode == http.StatusUnauthorized {
		_, _ = fmt.Fprint(errOut, i18n.Cat("gateway.pair_cli.tip_please_ensure_admin_token_is_con"))
	}
}
