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
		if !portExplicit && expectedGatewayID != "" && strings.TrimSpace(verResp.GatewayID) != "" &&
			!strings.EqualFold(expectedGatewayID, strings.TrimSpace(verResp.GatewayID)) {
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
	if deps.readAdminToken != nil {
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
	_, _ = fmt.Fprint(w, i18n.T20(
		"用法: mgy status [--port <端口>] [--no-service] [--data-dir <目录>] [--json]\n\n查看本地网关在线状态、上游 Antigravity 连接、后台服务状态、端点与已配对设备概况。\n",
		"用法: mgy status [--port <連接埠>] [--no-service] [--data-dir <目錄>] [--json]\n\n檢視本機閘道線上狀態、上游 Antigravity 連線、背景服務狀態、端點與已配對裝置概況。\n",
		"Usage: mgy status [--port <port>] [--no-service] [--data-dir <dir>] [--json]\n\nInspect local gateway health, upstream Antigravity connection, background service status, endpoints, and paired devices.\n",
		"使い方: mgy status [--port <ポート>] [--no-service] [--data-dir <ディレクトリ>] [--json]\n\nローカルゲートウェイの状態、上流 Antigravity 接続、バックグラウンドサービス、エンドポイント、ペアリング済みデバイスを表示します。\n",
		"Kullanım: mgy status [--port <port>] [--no-service] [--data-dir <dizin>] [--json]\n\nYerel ağ geçidi durumunu, yukarı akış Antigravity bağlantısını, arka plan servisini, uç noktaları ve eşleştirilmiş cihazları görüntüler.\n",
		"Cách dùng: mgy status [--port <cổng>] [--no-service] [--data-dir <thư mục>] [--json]\n\nXem trạng thái gateway cục bộ, kết nối Antigravity, dịch vụ nền, điểm cuối và thiết bị đã ghép nối.\n",
		"사용법: mgy status [--port <포트>] [--no-service] [--data-dir <디렉터리>] [--json]\n\n로컬 게이트웨이 상태, 업스트림 Antigravity 연결, 백그라운드 서비스, 엔드포인트 및 페어링된 기기 현황을 확인합니다.\n",
		"Uso: mgy status [--port <porta>] [--no-service] [--data-dir <dir>] [--json]\n\nExibe o estado do gateway local, conexão upstream do Antigravity, serviço em segundo plano, endpoints e dispositivos pareados.\n",
		"Использование: mgy status [--port <порт>] [--no-service] [--data-dir <каталог>] [--json]\n\nПоказывает состояние локального шлюза, подключение Antigravity, фоновую службу, адреса и сопряжённые устройства.\n",
		"Uso: mgy status [--port <puerto>] [--no-service] [--data-dir <dir>] [--json]\n\nMuestra el estado del gateway local, la conexión con Antigravity, el servicio en segundo plano, los endpoints y los dispositivos vinculados.\n",
		"Verwendung: mgy status [--port <Port>] [--no-service] [--data-dir <Verzeichnis>] [--json]\n\nZeigt lokalen Gateway-Status, Antigravity-Upstream-Verbindung, Hintergrunddienst, Endpunkte und gekoppelte Geräte an.\n",
		"Utilisation : mgy status [--port <port>] [--no-service] [--data-dir <dossier>] [--json]\n\nAffiche l'état de la passerelle locale, la connexion Antigravity, le service d'arrière-plan, les points d'accès et les appareils appairés.\n",
		"Penggunaan: mgy status [--port <port>] [--no-service] [--data-dir <dir>] [--json]\n\nMenampilkan status gateway lokal, koneksi upstream Antigravity, layanan latar belakang, endpoint, dan perangkat terpasang.\n",
		"การใช้งาน: mgy status [--port <พอร์ต>] [--no-service] [--data-dir <โฟลเดอร์>] [--json]\n\nตรวจสอบสถานะเกตเวย์บนเครื่อง การเชื่อมต่อ Antigravity บริการพื้นหลัง เอนด์พอยต์ และอุปกรณ์ที่จับคู่ไว้\n",
		"Uso: mgy status [--port <porta>] [--no-service] [--data-dir <dir>] [--json]\n\nVerifica lo stato del gateway locale, la connessione upstream di Antigravity, il servizio in background, gli endpoint e i dispositivi associati.\n",
		"Użycie: mgy status [--port <port>] [--no-service] [--data-dir <katalog>] [--json]\n\nSprawdza stan lokalnej bramy, połączenie upstream Antigravity, usługę w tle, punkty końcowe oraz sparowane urządzenia.\n",
		"الاستخدام: mgy status [--port <port>] [--no-service] [--data-dir <dir>] [--json]\n\nفحص سلامة البوابة المحلية واتصال Antigravity وحالة الخدمة الخلفية ونقاط النهاية والأجهزة المقترنة.\n",
		"Використання: mgy status [--port <порт>] [--no-service] [--data-dir <каталог>] [--json]\n\nПеревіряє стан локального шлюзу, підключення до Antigravity, стан фонової служби, кінцеві точки та сполучені пристрої.\n",
		"שימוש: mgy status [--port <פורט>] [--no-service] [--data-dir <תיקייה>] [--json]\n\nבדיקת תקינות השער המקומי, חיבור ה-Antigravity, מצב שירות הרקע, נקודות קצה ומכשירים מצומדים.\n",
		"Penggunaan: mgy status [--port <port>] [--no-service] [--data-dir <dir>] [--json]\n\nSemak status get laluan tempatan, sambungan huluan Antigravity, status perkhidmatan latar belakang, titik hujung dan peranti yang dipadankan.\n",
	))
}

func printStatusHuman(w io.Writer, d cliStatusData) {
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, i18n.T20(
		"📡 Multigravity (mgy) 网关状态",
		"📡 Multigravity (mgy) 閘道狀態",
		"📡 Multigravity (mgy) Gateway Status",
		"📡 Multigravity (mgy) ゲートウェイ状態",
		"📡 Multigravity (mgy) Gateway Durumu",
		"📡 Trạng thái Gateway Multigravity (mgy)",
		"📡 Multigravity (mgy) 게이트웨이 상태",
		"📡 Status do Gateway Multigravity (mgy)",
		"📡 Статус шлюза Multigravity (mgy)",
		"📡 Estado del Gateway Multigravity (mgy)",
		"📡 Multigravity (mgy) Gateway-Status",
		"📡 État de la passerelle Multigravity (mgy)",
		"📡 Status Gateway Multigravity (mgy)",
		"📡 สถานะเกตเวย์ Multigravity (mgy)",
		"📡 Stato del gateway Multigravity (mgy)",
		"📡 Stan bramy Multigravity (mgy)",
		"📡 حالة بوابة Multigravity (mgy)",
		"📡 Стан шлюзу Multigravity (mgy)",
		"📡 מצב שער Multigravity (mgy)",
		"📡 Status Get Laluan Multigravity (mgy)",
	))
	_, _ = fmt.Fprintln(w, "--------------------------------------------------")

	listenAddr := net.JoinHostPort(strings.Trim(strings.TrimSpace(d.Listen.Host), "[]"), strconv.Itoa(d.Listen.Port))
	if d.State == "online" {
		verText := ""
		if d.RunningVersion != "" {
			verText = " v" + strings.TrimPrefix(d.RunningVersion, "v")
		}
		_, _ = fmt.Fprintf(w, "  %-14s %s (%s%s)\n",
			i18n.T20("网关状态:", "閘道狀態:", "Gateway:", "ゲートウェイ:", "Gateway:", "Gateway:", "게이트웨이:", "Gateway:", "Шлюз:", "Gateway:", "Gateway:", "Passerelle :", "Gateway:", "เกตเวย์:", "Gateway:", "Brama:", "البوابة:", "Шлюз:", "שער:", "Get laluan:"),
			i18n.T20("🟢 在线", "🟢 線上", "🟢 Online", "🟢 オンライン", "🟢 Çevrimiçi", "🟢 Trực tuyến", "🟢 온라인", "🟢 Online", "🟢 В сети", "🟢 En línea", "🟢 Online", "🟢 En ligne", "🟢 Online", "🟢 ออนไลน์", "🟢 Online", "🟢 Online", "🟢 متصل", "🟢 У мережі", "🟢 מקוון", "🟢 Dalam talian"),
			listenAddr, verText,
		)
	} else {
		_, _ = fmt.Fprintf(w, "  %-14s %s (%s)\n",
			i18n.T20("网关状态:", "閘道狀態:", "Gateway:", "ゲートウェイ:", "Gateway:", "Gateway:", "게이트웨이:", "Gateway:", "Шлюз:", "Gateway:", "Gateway:", "Passerelle :", "Gateway:", "เกตเวย์:", "Gateway:", "Brama:", "البوابة:", "Шлюз:", "שער:", "Get laluan:"),
			i18n.T20("⚪ 离线", "⚪ 離線", "⚪ Offline", "⚪ オフライン", "⚪ Çevrimdışı", "⚪ Ngoại tuyến", "⚪ 오프라인", "⚪ Offline", "⚪ Офлайн", "⚪ Sin conexión", "⚪ Offline", "⚪ Hors ligne", "⚪ Offline", "⚪ ออฟไลน์", "⚪ Offline", "⚪ Offline", "⚪ غير متصل", "⚪ Офлайн", "⚪ לא מקוון", "⚪ Luar talian"),
			listenAddr,
		)
	}

	// Upstream Antigravity state
	upText := i18n.T20("⚪ 未知", "⚪ 未知", "⚪ Unknown", "⚪ 不明", "⚪ Bilinmiyor", "⚪ Không rõ", "⚪ 알 수 없음", "⚪ Desconhecido", "⚪ Неизвестно", "⚪ Desconocido", "⚪ Unbekannt", "⚪ Inconnu", "⚪ Tidak diketahui", "⚪ ไม่ทราบ", "⚪ Sconosciuto", "⚪ Nieznany", "⚪ غير معروف", "⚪ Невідомо", "⚪ לא ידוע", "⚪ Tidak diketahui")
	if d.Upstream.State == "connected" {
		detail := ""
		if d.Upstream.Version != "" {
			detail = " v" + strings.TrimPrefix(d.Upstream.Version, "v")
		}
		if d.Upstream.Port > 0 {
			detail += fmt.Sprintf(" (port %d)", d.Upstream.Port)
		}
		upText = i18n.T20("🟢 已连接", "🟢 已連線", "🟢 Connected", "🟢 接続済み", "🟢 Bağlı", "🟢 Đã kết nối", "🟢 연결됨", "🟢 Conectado", "🟢 Подключено", "🟢 Conectado", "🟢 Verbunden", "🟢 Connecté", "🟢 Terhubung", "🟢 เชื่อมต่อแล้ว", "🟢 Connesso", "🟢 Połączono", "🟢 متصل", "🟢 Підключено", "🟢 מחובר", "🟢 Disambungkan") + detail
	} else if d.Upstream.State == "disconnected" {
		reason := ""
		if d.Upstream.ReasonCode != "" {
			reason = " (" + d.Upstream.ReasonCode + ")"
		}
		upText = i18n.T20("🟡 未连接", "🟡 未連線", "🟡 Disconnected", "🟡 未接続", "🟡 Bağlı değil", "🟡 Chưa kết nối", "🟡 연결 안 됨", "🟡 Desconectado", "🟡 Отключено", "🟡 Desconectado", "🟡 Getrennt", "🟡 Déconnecté", "🟡 Terputus", "🟡 ไม่ได้เชื่อมต่อ", "🟡 Disconnesso", "🟡 Rozłączono", "🟡 غير متصل", "🟡 Відключено", "🟡 מנותק", "🟡 Terputus") + reason
	}
	_, _ = fmt.Fprintf(w, "  %-14s %s\n",
		i18n.T20("上游状态:", "上游狀態:", "Upstream:", "上流状態:", "Yukarı akış:", "Upstream:", "업스트림:", "Upstream:", "Upstream:", "Upstream:", "Upstream:", "Upstream :", "Upstream:", "อัปสตรีม:", "Upstream:", "Upstream:", "المنبع:", "Upstream:", "מקור (Upstream):", "Huluan:"),
		upText,
	)

	if d.Service != nil {
		svcLabel := d.Service.State
		if d.Service.Installed {
			if d.Service.Running {
				svcLabel = i18n.T20("🟢 已安装且运行中", "🟢 已安裝且執行中", "🟢 Installed & running", "🟢 登録済み・稼働中", "🟢 Kurulu ve çalışıyor", "🟢 Đã cài & đang chạy", "🟢 설치 및 실행 중", "🟢 Instalado e em execução", "🟢 Установлен и запущен", "🟢 Instalado y activo", "🟢 Installiert & aktiv", "🟢 Installé et actif", "🟢 Terpasang & berjalan", "🟢 ติดตั้งและกำลังทำงาน", "🟢 Installato e attivo", "🟢 Zainstalowano i działa", "🟢 مثبّتة وقيد التشغيل", "🟢 Встановлено й працює", "🟢 מותקן ופועל", "🟢 Dipasang & berjalan")
			} else {
				svcLabel = i18n.T20("🟡 已安装（未运行）", "🟡 已安裝（未執行）", "🟡 Installed (stopped)", "🟡 登録済み（停止中）", "🟡 Kurulu (durduruldu)", "🟡 Đã cài (đã dừng)", "🟡 설치됨 (중지됨)", "🟡 Instalado (parado)", "🟡 Установлен (остановлен)", "🟡 Instalado (detenido)", "🟡 Installiert (gestoppt)", "🟡 Installé (arrêté)", "🟡 Terpasang (berhenti)", "🟡 ติดตั้งแล้ว (หยุดอยู่)", "🟡 Installato (fermo)", "🟡 Zainstalowano (zatrzymano)", "🟡 مثبّتة (متوقفة)", "🟡 Встановлено (зупинено)", "🟡 מותקן (נעצר)", "🟡 Dipasang (dihentikan)")
			}
		} else if d.Service.State == "not_installed" || strings.EqualFold(d.Service.State, "not installed") {
			svcLabel = i18n.T20("⚪ 未安装", "⚪ 未安裝", "⚪ Not installed", "⚪ 未登録", "⚪ Kurulu değil", "⚪ Chưa cài", "⚪ 미설치", "⚪ Não instalado", "⚪ Не установлен", "⚪ No instalado", "⚪ Nicht installiert", "⚪ Non installé", "⚪ Belum terpasang", "⚪ ยังไม่ติดตั้ง", "⚪ Non installato", "⚪ Niezainstalowano", "⚪ غير مثبّتة", "⚪ Не встановлено", "⚪ לא מותקן", "⚪ Belum dipasang")
		}
		_, _ = fmt.Fprintf(w, "  %-14s %s\n",
			i18n.T20("后台服务:", "背景服務:", "Service:", "サービス:", "Servis:", "Dịch vụ:", "서비스:", "Serviço:", "Служба:", "Servicio:", "Dienst:", "Service :", "Layanan:", "บริการ:", "Servizio:", "Usługa:", "الخدمة:", "Служба:", "שירות:", "Perkhidmatan:"),
			svcLabel,
		)
	}

	if d.PairedDeviceCount != nil {
		_, _ = fmt.Fprintf(w, "  %-14s %d\n",
			i18n.T20("已配对设备:", "已配對裝置:", "Paired devices:", "ペアリング済み:", "Eşleşen cihaz:", "Thiết bị ghép:", "페어링 기기:", "Dispositivos:", "Устройства:", "Dispositivos:", "Gekoppelt:", "Appareils :", "Perangkat:", "อุปกรณ์ที่จับคู่:", "Dispositivi:", "Urządzenia:", "الأجهزة المقترنة:", "Пристрої:", "מכשירים מצומדים:", "Peranti dipadankan:"),
			*d.PairedDeviceCount,
		)
	}
	if len(d.Endpoints) > 0 {
		for _, ep := range d.Endpoints {
			_, _ = fmt.Fprintf(w, "  %-14s [%s] %s\n",
				i18n.T20("访问端点:", "存取端點:", "Endpoint:", "エンドポイント:", "Uç nokta:", "Điểm cuối:", "엔드포인트:", "Endpoint:", "Адрес:", "Endpoint:", "Endpunkt:", "Point d'accès :", "Endpoint:", "เอนด์พอยต์:", "Endpoint:", "Punkt końcowy:", "نقطة النهاية:", "Кінцева точка:", "נקודת קצה:", "Titik hujung:"),
				ep.Type, ep.URL,
			)
		}
	}
	_, _ = fmt.Fprintf(w, "  %-14s %s\n",
		i18n.T20("局域网策略:", "區域網路原則:", "LAN policy:", "LAN ポリシー:", "LAN politikası:", "Chính sách LAN:", "LAN 정책:", "Política LAN:", "Политика LAN:", "Política LAN:", "LAN-Richtlinie:", "Politique LAN :", "Kebijakan LAN:", "นโยบาย LAN:", "Criterio LAN:", "Polityka LAN:", "سياسة LAN:", "Політика LAN:", "מדיניות LAN:", "Dasar LAN:"),
		d.LAN.Mode,
	)
	_, _ = fmt.Fprintf(w, "  %-14s %s\n",
		i18n.T20("数据目录:", "資料目錄:", "Data dir:", "データ領域:", "Veri dizini:", "Thư mục dữ liệu:", "데이터 경로:", "Diretório:", "Каталог:", "Directorio:", "Datenordner:", "Dossier :", "Direktori:", "โฟลเดอร์ข้อมูล:", "Directory dati:", "Katalog danych:", "مجلد البيانات:", "Каталог даних:", "תיקיית נתונים:", "Direktori data:"),
		d.Paths.DataDir,
	)
	_, _ = fmt.Fprintln(w, "--------------------------------------------------")
	_, _ = fmt.Fprintln(w)
}
