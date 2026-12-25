package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/service"
	"antigravity-mobile/internal/updater"
)

// cliVersionData is the payload returned by `mgy version --json`.
type cliVersionData struct {
	Version       string   `json:"version"`
	OS            string   `json:"os"`
	Arch          string   `json:"arch"`
	BinaryPath    string   `json:"binary_path"`
	InstallSource string   `json:"install_source"`
	Capabilities  []string `json:"capabilities"`
}

// cliStatusData is the aggregated payload returned by `mgy status --json`.
// Strictly redacted: never includes admin_token, device tokens, E2EE keys, tunnel tokens, or upstream CSRF tokens.
type cliStatusData struct {
	ObservedAt        string              `json:"observed_at"`
	State             string              `json:"state"` // "online" | "offline"
	RunningVersion    string              `json:"running_version"`
	GatewayID         string              `json:"gateway_id"`
	GatewayName       string              `json:"gateway_name"`
	E2EEEnabled       bool                `json:"e2ee_enabled"`
	Listen            cliStatusListen     `json:"listen"`
	Paths             cliStatusPaths      `json:"paths"`
	Service           *cliStatusService   `json:"service"`
	Upstream          cliStatusUpstream   `json:"upstream"`
	Endpoints         []auth.EndpointInfo `json:"endpoints"`
	PairedDeviceCount *int                `json:"paired_device_count"`
	LAN               cliStatusLAN        `json:"lan"`
	Warnings          []string            `json:"warnings"`
}

type cliStatusListen struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	ProbeURL string `json:"probe_url"`
}

type cliStatusPaths struct {
	DataDir    string `json:"data_dir"`
	EnvPath    string `json:"env_path"`
	LogPath    string `json:"log_path"`
	BinaryPath string `json:"binary_path"`
}

type cliStatusService struct {
	Backend    string `json:"backend"`
	Name       string `json:"name"`
	Installed  bool   `json:"installed"`
	Running    bool   `json:"running"`
	PID        int    `json:"pid"`
	State      string `json:"state"`
	BinaryPath string `json:"binary_path"`
	ConfigPath string `json:"config_path"`
	LogPath    string `json:"log_path"`
}

type cliStatusUpstream struct {
	State      string `json:"state"` // "connected" | "disconnected" | "unknown"
	ReasonCode string `json:"reason_code"`
	Port       int    `json:"port"`
	PID        int    `json:"pid"`
	Version    string `json:"version"`
}

type cliStatusLAN struct {
	TrustLAN bool   `json:"trust_lan"`
	Mode     string `json:"mode"`   // "trust" | "pair"
	Source   string `json:"source"` // "config"
}

type statusDeps struct {
	stdout           io.Writer
	stderr           io.Writer
	httpClient       *http.Client
	resolveExecPath  func() string
	queryService     func(ctx context.Context) (*cliStatusService, string)
	readAdminToken   func() string
	now              func() time.Time
	controlHost      func() string
	defaultPortFunc  func() int
	detectTrustLAN   func() bool
	getDataDir       func() string
	getActiveEnvPath func() string
	readRuntime      func(dataDir string) (*gatewayRuntimeMetadata, bool)
	readGatewayID    func(dataDir string) string
	probeLockHeld    func(dataDir string) (held bool, exists bool)
	isDefaultDir     func(dataDir string) bool
}

func defaultStatusDeps() statusDeps {
	return statusDeps{
		stdout:           os.Stdout,
		stderr:           os.Stderr,
		httpClient:       newLocalStatusHTTPClient(2500 * time.Millisecond),
		resolveExecPath:  resolveCurrentBinaryPath,
		queryService:     queryLocalServiceStatus,
		readAdminToken:   readLocalAdminTokenReadOnly,
		now:              time.Now,
		controlHost:      localControlHost,
		defaultPortFunc:  defaultPort,
		detectTrustLAN:   config.GetTrustLAN,
		getDataDir:       config.GetDataDir,
		getActiveEnvPath: config.GetActiveEnvPath,
		readRuntime:      readRuntimeMetadata,
		readGatewayID:    readLocalGatewayIDReadOnly,
		probeLockHeld:    probeInstanceLockHeld,
		isDefaultDir:     isDefaultGatewayDataDir,
	}
}

func newLocalStatusHTTPClient(timeout time.Duration) *http.Client {
	tr := localtls.NewLoopbackTransport()
	// Local loopback probes must bypass HTTP(S)_PROXY and never follow external redirects.
	tr.Proxy = nil
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func resolveCurrentBinaryPath() string {
	if resolved, err := updater.ResolveExecutablePath(""); err == nil && strings.TrimSpace(resolved) != "" {
		return absCleanPath(resolved)
	}
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		if eval, evalErr := filepath.EvalSymlinks(exe); evalErr == nil && strings.TrimSpace(eval) != "" {
			return absCleanPath(eval)
		}
		return absCleanPath(exe)
	}
	return ""
}

func detectInstallSource(execPath string) string {
	if strings.TrimSpace(execPath) == "" {
		return "standalone"
	}
	if updater.IsWinGetManagedPath(execPath) {
		return "winget"
	}
	if updater.IsHomebrewManagedPath(execPath) {
		return "homebrew"
	}
	return "standalone"
}

// readLocalAdminTokenReadOnly reads the configured admin token without creating or mutating files on disk.
func readLocalAdminTokenReadOnly() string {
	if tok := strings.TrimSpace(auth.GetAdminToken()); tok != "" {
		return tok
	}
	tokenPath := filepath.Join(expandHomePath(config.GetDataDir()), "admin_token")
	b, err := os.ReadFile(tokenPath)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func queryLocalServiceStatus(ctx context.Context) (*cliStatusService, string) {
	mgr, err := service.NewManager()
	if err != nil {
		return &cliStatusService{Backend: "unsupported", State: "unsupported"}, "service_manager_unavailable"
	}
	qCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	st, err := mgr.Status(qCtx)
	if err != nil {
		return &cliStatusService{
			Backend:    normalizeServiceBackend(mgr.BackendName()),
			Name:       mgr.ServiceName(),
			State:      "unknown",
			ConfigPath: mgr.ConfigPath(),
			LogPath:    absCleanPath(mgr.LogPath()),
		}, "service_status_error"
	}
	return &cliStatusService{
		Backend:    normalizeServiceBackend(st.Backend),
		Name:       st.Name,
		Installed:  st.Installed,
		Running:    st.Running,
		PID:        st.PID,
		State:      normalizeServiceState(st),
		BinaryPath: st.BinaryPath,
		ConfigPath: st.ConfigPath,
		LogPath:    absCleanPath(st.LogPath),
	}, ""
}

// normalizeServiceBackend maps OS service manager backend display names to the stable v1 enum.
func normalizeServiceBackend(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case lower == "":
		return "unknown"
	case lower == "windows-task-scheduler" || strings.Contains(lower, "task scheduler"):
		return "windows-task-scheduler"
	case lower == "windows-hkcu-run" || strings.Contains(lower, "hkcu run") || strings.Contains(lower, "startup registry"):
		return "windows-hkcu-run"
	case lower == "macos-launchd" || strings.Contains(lower, "launchd") || strings.Contains(lower, "launchagent"):
		return "macos-launchd"
	case lower == "linux-systemd" || strings.Contains(lower, "systemd"):
		return "linux-systemd"
	case lower == "unsupported":
		return "unsupported"
	default:
		return "unknown"
	}
}

// normalizeServiceState maps OS backend state labels (e.g., "not installed") to the stable v1 enum.
func normalizeServiceState(st service.Status) string {
	if !st.Installed {
		return "not_installed"
	}
	if st.Running {
		return "running"
	}
	lower := strings.ToLower(strings.TrimSpace(st.State))
	if strings.Contains(lower, "unknown") || strings.Contains(lower, "error") {
		return "unknown"
	}
	return "stopped"
}

func runVersionCmd(args []string, opts globalCLIOptions) {
	code := executeVersionCmd(args, opts, defaultStatusDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executeVersionCmd(args []string, opts globalCLIOptions, deps statusDeps) int {
	if len(args) > 0 {
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "version", cliErrInvalidArgs, fmt.Sprintf("unexpected arguments for version: %s", strings.Join(args, " ")), nil, nil)
			return 1
		}
	}
	if !opts.JSON {
		_, _ = fmt.Fprintf(deps.stdout, "Multigravity (mgy) %s\n", Version)
		return 0
	}

	execPath := ""
	if deps.resolveExecPath != nil {
		execPath = deps.resolveExecPath()
	}
	data := cliVersionData{
		Version:       Version,
		OS:            runtime.GOOS,
		Arch:          runtime.GOARCH,
		BinaryPath:    execPath,
		InstallSource: detectInstallSource(execPath),
		Capabilities:  cliJSONCapabilities(),
	}
	if err := writeCLIJSONOK(deps.stdout, "version", data); err != nil {
		return 1
	}
	return 0
}

func runStatusCmd(args []string, opts globalCLIOptions) {
	code := executeStatusCmd(args, opts, defaultStatusDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executeStatusCmd(args []string, opts globalCLIOptions, deps statusDeps) int {
	if !opts.JSON && hasHelpArg(args) {
		printStatusHelp(deps.stdout)
		return 0
	}

	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
		fs.Usage = func() { printStatusHelp(deps.stderr) }
	}

	portVal := 58900
	if deps.defaultPortFunc != nil {
		portVal = deps.defaultPortFunc()
	}
	portFlag := fs.Int("port", portVal, "Gateway port to probe")
	noServiceFlag := fs.Bool("no-service", false, "Skip OS background service status query")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "status", cliErrInvalidArgs, err.Error(), nil, nil)
			return 1
		}
		return 1
	}
	if fs.NArg() > 0 {
		msg := fmt.Sprintf("unexpected arguments for status: %s", strings.Join(fs.Args(), " "))
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "status", cliErrInvalidArgs, msg, nil, nil)
		} else {
			_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
		}
		return 1
	}
	if *portFlag < 1 || *portFlag > 65535 {
		msg := fmt.Sprintf("invalid port %d (expected 1-65535)", *portFlag)
		if opts.JSON {
			_ = writeCLIJSONError(deps.stdout, "status", cliErrInvalidArgs, msg, nil, nil)
		} else {
			_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
		}
		return 1
	}

	portExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portExplicit = true
		}
	})

	data := collectStatusDataWithOptions(context.Background(), *portFlag, portExplicit, *noServiceFlag, deps)

	if opts.JSON {
		if err := writeCLIJSONOK(deps.stdout, "status", data); err != nil {
			return 1
		}
		return 0
	}

	printStatusHuman(deps.stdout, data)
	return 0
}

func collectStatusData(ctx context.Context, port int, noService bool, deps statusDeps) cliStatusData {
	return collectStatusDataWithOptions(ctx, port, false, noService, deps)
}

func collectStatusDataWithOptions(ctx context.Context, port int, portExplicit, noService bool, deps statusDeps) cliStatusData {
	now := time.Now
	if deps.now != nil {
		now = deps.now
	}
	host := "127.0.0.1"
	if deps.controlHost != nil {
		host = deps.controlHost()
	}
	dataDir := ""
	if deps.getDataDir != nil {
		dataDir = absCleanPath(deps.getDataDir())
	}
	envPath := ""
	if deps.getActiveEnvPath != nil {
		envPath = absCleanPath(deps.getActiveEnvPath())
	}
	execPath := ""
	if deps.resolveExecPath != nil {
		execPath = deps.resolveExecPath()
	}
	trustLAN := false
	if deps.detectTrustLAN != nil {
		trustLAN = deps.detectTrustLAN()
	}
	lanMode := "pair"
	if trustLAN {
		lanMode = "trust"
	}

	probeBase := formatLoopbackProbeURL(host, port)
	data := cliStatusData{
		ObservedAt: now().UTC().Format(time.RFC3339),
		State:      "offline",
		Listen: cliStatusListen{
			Host:     host,
			Port:     port,
			ProbeURL: probeBase,
		},
		Paths: cliStatusPaths{
			DataDir:    dataDir,
			EnvPath:    envPath,
			LogPath:    absCleanPath(service.DefaultLogPath(dataDir)),
			BinaryPath: execPath,
		},
		Upstream: cliStatusUpstream{
			State: "unknown",
		},
		Endpoints: []auth.EndpointInfo{},
		LAN: cliStatusLAN{
			TrustLAN: trustLAN,
			Mode:     lanMode,
			Source:   "config",
		},
		Warnings: []string{},
	}

	if !noService && deps.queryService != nil {
		svcStatus, warn := deps.queryService(ctx)
		data.Service = svcStatus
		if warn != "" {
			data.Warnings = append(data.Warnings, warn)
		}
	}

	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(2500 * time.Millisecond)
	}

	// Build candidate loopback probe targets: when --port is not explicitly provided, prioritize
	// validated <dataDir>/runtime.json so custom `-port` or `-host ::1` instances are auto-discovered,
	// ignoring leftover runtime.json when gateway.lock exists on disk but is no longer held.
	lockHeld, lockExists := false, false
	if deps.probeLockHeld != nil && dataDir != "" {
		lockHeld, lockExists = deps.probeLockHeld(dataDir)
	}
	var runtimeMeta *gatewayRuntimeMetadata
	if !portExplicit && deps.readRuntime != nil && dataDir != "" && (!lockExists || lockHeld) {
		if m, ok := deps.readRuntime(dataDir); ok {
			runtimeMeta = m
		}
	}
	if !portExplicit && lockHeld && runtimeMeta != nil && strings.TrimSpace(runtimeMeta.ControlHost) == "" {
		data.Listen.Host = runtimeMeta.ListenHost
		data.Listen.Port = runtimeMeta.ListenPort
		data.Listen.ProbeURL = ""
		data.Warnings = append(data.Warnings, "no_loopback_control_endpoint")
		return data
	}

	expectedGatewayID := ""
	if runtimeMeta != nil && strings.TrimSpace(runtimeMeta.GatewayID) != "" {
		expectedGatewayID = strings.TrimSpace(runtimeMeta.GatewayID)
	} else if deps.readGatewayID != nil && dataDir != "" {
		expectedGatewayID = strings.TrimSpace(deps.readGatewayID(dataDir))
	}

	isDefault := deps.isDefaultDir == nil || deps.isDefaultDir(dataDir)
	allowFallback := portExplicit || isDefault || lockHeld
	probeTargets := buildLocalProbeTargets(host, port, portExplicit, runtimeMeta, allowFallback)
	if len(probeTargets) > 0 {
		data.Listen.Host = probeTargets[0].Host
		data.Listen.Port = probeTargets[0].Port
		data.Listen.ProbeURL = formatLoopbackProbeURL(probeTargets[0].Host, probeTargets[0].Port)
	}

	// 1. Credential-free identity + health probe: verify /api/v1/version reports app_name=="Multigravity"
	// AND /healthz reports status=="ok" BEFORE sending any admin_token to the listener.
	var healthResp struct {
		Status  string `json:"status"`
		Version string `json:"version"`
		E2EE    bool   `json:"e2ee"`
	}
	verifiedBase := ""
	verifiedGatewayID := ""
	nonMgyDetected := false
	for i, target := range probeTargets {
		candidateBase := formatLoopbackProbeURL(target.Host, target.Port)
		var verResp struct {
			Version   string `json:"version"`
			AppName   string `json:"app_name"`
			GatewayID string `json:"gateway_id"`
		}
		verCode, verErr := fetchLocalJSON(ctx, client, candidateBase+"/api/v1/version", "", &verResp)
		if verErr != nil || verCode != http.StatusOK {
			if i == 0 && verCode > 0 {
				nonMgyDetected = true
			}
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(verResp.AppName), "Multigravity") {
			nonMgyDetected = true
			continue
		}
		verGWID := strings.TrimSpace(verResp.GatewayID)
		if expectedGatewayID != "" && verGWID != "" && !strings.EqualFold(expectedGatewayID, verGWID) {
			continue
		}
		var hResp struct {
			Status  string `json:"status"`
			Version string `json:"version"`
			E2EE    bool   `json:"e2ee"`
		}
		hCode, hErr := fetchLocalJSON(ctx, client, candidateBase+"/healthz", "", &hResp)
		if hErr != nil || hCode != http.StatusOK || !strings.EqualFold(strings.TrimSpace(hResp.Status), "ok") {
			continue
		}
		healthResp = hResp
		if strings.TrimSpace(healthResp.Version) == "" {
			healthResp.Version = strings.TrimSpace(verResp.Version)
		}
		verifiedBase = candidateBase
		verifiedGatewayID = verGWID
		data.Listen.Host = target.Host
		data.Listen.Port = target.Port
		data.Listen.ProbeURL = candidateBase
		break
	}
	if verifiedBase == "" {
		if nonMgyDetected {
			data.Warnings = append(data.Warnings, "port_not_multigravity")
		}
		// Gateway offline or unreachable on this port: valid status query result.
		return data
	}
	probeBase = verifiedBase

	data.State = "online"
	data.RunningVersion = strings.TrimSpace(healthResp.Version)
	data.E2EEEnabled = healthResp.E2EE

	adminToken := ""
	// Only send admin_token when no local gateway_id exists yet OR the peer explicitly matched it.
	gwIdentityVerified := expectedGatewayID == "" || strings.EqualFold(expectedGatewayID, verifiedGatewayID)
	if gwIdentityVerified && deps.readAdminToken != nil {
		adminToken = strings.TrimSpace(deps.readAdminToken())
	}

	// 2. Query /gateway/status for upstream Antigravity state and gateway identity.
	var gwStatus struct {
		Status         string `json:"status"`
		GatewayID      string `json:"gateway_id"`
		GatewayName    string `json:"gateway_name"`
		UpstreamReason string `json:"upstream_reason"`
		Upstream       *struct {
			Port    int    `json:"port"`
			PID     int    `json:"pid"`
			Version string `json:"version"`
		} `json:"upstream"`
	}
	stCode, stErr := fetchLocalJSON(ctx, client, probeBase+"/gateway/status", adminToken, &gwStatus)
	if stErr == nil && stCode == http.StatusOK {
		data.GatewayID = strings.TrimSpace(gwStatus.GatewayID)
		data.GatewayName = strings.TrimSpace(gwStatus.GatewayName)
		switch strings.ToLower(strings.TrimSpace(gwStatus.Status)) {
		case "connected":
			data.Upstream.State = "connected"
		case "disconnected":
			data.Upstream.State = "disconnected"
		default:
			data.Upstream.State = "unknown"
		}
		data.Upstream.ReasonCode = strings.TrimSpace(gwStatus.UpstreamReason)
		if gwStatus.Upstream != nil {
			data.Upstream.Port = gwStatus.Upstream.Port
			data.Upstream.PID = gwStatus.Upstream.PID
			data.Upstream.Version = strings.TrimSpace(gwStatus.Upstream.Version)
		}
	} else if stCode == http.StatusUnauthorized || stCode == http.StatusForbidden {
		data.Warnings = append(data.Warnings, "status_unauthorized")
	} else {
		data.Warnings = append(data.Warnings, "gateway_status_unavailable")
	}

	// 3. Query /api/v1/auth/endpoints for ordered LAN/DDNS/Cloudflare/Relay URLs.
	var epResp struct {
		Endpoints []auth.EndpointInfo `json:"endpoints"`
	}
	epCode, epErr := fetchLocalJSON(ctx, client, probeBase+"/api/v1/auth/endpoints", adminToken, &epResp)
	if epErr == nil && epCode == http.StatusOK && epResp.Endpoints != nil {
		data.Endpoints = epResp.Endpoints
	} else if epCode == http.StatusTooManyRequests {
		data.Warnings = append(data.Warnings, "endpoints_rate_limited")
	} else if epErr != nil || epCode != http.StatusOK {
		data.Warnings = append(data.Warnings, "endpoints_unavailable")
	}

	// 4. Query /api/v1/devices for authoritative online paired device count (nil on auth/probe failure).
	var devices []auth.PairedDevice
	devCode, devErr := fetchLocalJSON(ctx, client, probeBase+"/api/v1/devices", adminToken, &devices)
	if devErr == nil && devCode == http.StatusOK {
		cnt := len(devices)
		data.PairedDeviceCount = &cnt
	} else if devCode == http.StatusUnauthorized || devCode == http.StatusForbidden {
		data.Warnings = append(data.Warnings, "devices_unauthorized")
	} else {
		data.Warnings = append(data.Warnings, "devices_unavailable")
	}

	return data
}

func formatLoopbackProbeURL(host string, port int) string {
	clean := strings.Trim(strings.TrimSpace(host), "[]")
	if clean == "" {
		clean = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(clean, strconv.Itoa(port))
}

func fetchLocalJSON(ctx context.Context, client *http.Client, targetURL, bearerToken string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, err
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(out); err != nil {
		return resp.StatusCode, err
	}
	return resp.StatusCode, nil
}

func printStatusHelp(w io.Writer) {
	_, _ = fmt.Fprint(w, i18n.Cat("gateway.status_cli.usage_mgy_status_port_port_no_servic"))
}

func printStatusHuman(w io.Writer, d cliStatusData) {
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, i18n.Cat("gateway.status_cli.multigravity_mgy_gateway_status"))
	_, _ = fmt.Fprintln(w, "--------------------------------------------------")

	listenAddr := net.JoinHostPort(strings.Trim(strings.TrimSpace(d.Listen.Host), "[]"), strconv.Itoa(d.Listen.Port))
	if d.State == "online" {
		verText := ""
		if d.RunningVersion != "" {
			verText = " v" + strings.TrimPrefix(d.RunningVersion, "v")
		}
		_, _ = fmt.Fprintf(w, "  %-14s %s (%s%s)\n",
			i18n.Cat("gateway.status_cli.gateway"),
			i18n.Cat("gateway.status_cli.online"),
			listenAddr, verText,
		)
	} else {
		_, _ = fmt.Fprintf(w, "  %-14s %s (%s)\n",
			i18n.Cat("gateway.status_cli.gateway"),
			i18n.Cat("gateway.status_cli.offline"),
			listenAddr,
		)
	}

	// Upstream Antigravity state
	upText := i18n.Cat("gateway.status_cli.unknown")
	if d.Upstream.State == "connected" {
		detail := ""
		if d.Upstream.Version != "" {
			detail = " v" + strings.TrimPrefix(d.Upstream.Version, "v")
		}
		if d.Upstream.Port > 0 {
			detail += fmt.Sprintf(" (port %d)", d.Upstream.Port)
		}
		upText = i18n.Cat("gateway.status_cli.connected") + detail
	} else if d.Upstream.State == "disconnected" {
		reason := ""
		if d.Upstream.ReasonCode != "" {
			reason = " (" + d.Upstream.ReasonCode + ")"
		}
		upText = i18n.Cat("gateway.status_cli.disconnected") + reason
	}
	_, _ = fmt.Fprintf(w, "  %-14s %s\n",
		i18n.Cat("gateway.status_cli.upstream"),
		upText,
	)

	if d.Service != nil {
		svcLabel := d.Service.State
		if d.Service.Installed {
			if d.Service.Running {
				svcLabel = i18n.Cat("gateway.status_cli.installed_running")
			} else {
				svcLabel = i18n.Cat("gateway.status_cli.installed_stopped")
			}
		} else if d.Service.State == "not_installed" || strings.EqualFold(d.Service.State, "not installed") {
			svcLabel = i18n.Cat("gateway.status_cli.not_installed")
		}
		_, _ = fmt.Fprintf(w, "  %-14s %s\n",
			i18n.Cat("gateway.status_cli.service"),
			svcLabel,
		)
	}

	if d.PairedDeviceCount != nil {
		_, _ = fmt.Fprintf(w, "  %-14s %d\n",
			i18n.Cat("gateway.status_cli.paired_devices"),
			*d.PairedDeviceCount,
		)
	}
	if len(d.Endpoints) > 0 {
		for _, ep := range d.Endpoints {
			_, _ = fmt.Fprintf(w, "  %-14s [%s] %s\n",
				i18n.Cat("gateway.status_cli.endpoint"),
				ep.Type, ep.URL,
			)
		}
	}
	_, _ = fmt.Fprintf(w, "  %-14s %s\n",
		i18n.Cat("gateway.status_cli.lan_policy"),
		d.LAN.Mode,
	)
	_, _ = fmt.Fprintf(w, "  %-14s %s\n",
		i18n.Cat("gateway.status_cli.data_dir"),
		d.Paths.DataDir,
	)
	_, _ = fmt.Fprintln(w, "--------------------------------------------------")
	_, _ = fmt.Fprintln(w)
}
