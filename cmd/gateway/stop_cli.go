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

type stopDeps struct {
	stdout          io.Writer
	stderr          io.Writer
	httpClient      *http.Client
	readAdminToken  func() string
	controlHost     func() string
	defaultPortFunc func() int
	getDataDir      func() string
	readRuntime     func(dataDir string) (*gatewayRuntimeMetadata, bool)
	isDefaultDir    func(dataDir string) bool
	stopOSService   func(ctx context.Context) (stopped bool, backend string, err error)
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
		isDefaultDir:    isDefaultGatewayDataDir,
		stopOSService:   stopLocalOSServiceIfRunning,
		sleep:           time.Sleep,
	}
}

func isDefaultGatewayDataDir(dataDir string) bool {
	cur := absCleanPath(dataDir)
	if cur == "" {
		return true
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return false
	}
	def := absCleanPath(filepath.Join(home, ".multigravity"))
	return strings.EqualFold(cur, def)
}

func stopLocalOSServiceIfRunning(ctx context.Context) (stopped bool, backend string, err error) {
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
	if !st.Installed || !st.Running {
		return false, normalizeServiceBackend(st.Backend), nil
	}

	sCtx, sCancel := context.WithTimeout(ctx, 15*time.Second)
	defer sCancel()
	if stopErr := mgr.Stop(sCtx); stopErr != nil {
		return false, normalizeServiceBackend(st.Backend), stopErr
	}
	return true, normalizeServiceBackend(st.Backend), nil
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

	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(2500 * time.Millisecond)
	}
	sleepFn := deps.sleep
	if sleepFn == nil {
		sleepFn = time.Sleep
	}

	targets := buildLocalProbeTargets(host, *portFlag, portExplicit, runtimeMeta)
	ctx := context.Background()

	// 1. Credential-free identity probe so we never send admin_token to an unrelated process.
	activeTarget, nonMgy := probeRunningMultigravityTarget(ctx, client, targets)
	if activeTarget == nil && nonMgy {
		return emitStopError(
			opts,
			deps,
			cliErrConflict,
			fmt.Sprintf("port %d is occupied by a non-Multigravity process; refusing to send shutdown request", targets[0].Port),
			map[string]any{"port": targets[0].Port},
		)
	}

	listenInfo := cliStatusListen{
		Host:     targets[0].Host,
		Port:     targets[0].Port,
		ProbeURL: formatLoopbackProbeURL(targets[0].Host, targets[0].Port),
	}
	if activeTarget != nil {
		listenInfo = cliStatusListen{
			Host:     activeTarget.Host,
			Port:     activeTarget.Port,
			ProbeURL: formatLoopbackProbeURL(activeTarget.Host, activeTarget.Port),
		}
	}

	data := cliStopData{
		Listen:   listenInfo,
		Warnings: []string{},
	}
	if runtimeMeta != nil && runtimeMeta.PID > 0 && activeTarget != nil && runtimeMeta.ListenPort == activeTarget.Port {
		data.PID = runtimeMeta.PID
	}

	// 2. If targeting the default data directory and an OS service is running, stop the service first
	//    so keep-alive managers (macOS launchd KeepAlive=true, Linux systemd Restart=always) do not
	//    immediately respawn the gateway after graceful HTTP shutdown.
	shouldCheckService := !*noServiceFlag && !portExplicit && deps.stopOSService != nil &&
		(deps.isDefaultDir == nil || deps.isDefaultDir(dataDir))
	if shouldCheckService {
		svcStopped, backend, svcErr := deps.stopOSService(ctx)
		data.ServiceBackend = backend
		if svcErr != nil {
			if errors.Is(svcErr, service.ErrElevationRequired) {
				return emitStopError(opts, deps, cliErrElevationRequired, svcErr.Error(), map[string]any{"backend": backend})
			}
			data.Warnings = append(data.Warnings, "service_stop_error")
		} else if svcStopped {
			data.ServiceStopped = true
			data.WasRunning = true
		}
	}

	// Re-check whether the gateway is still alive after stopping the OS service.
	if activeTarget != nil && data.ServiceStopped {
		if waitForGatewayOffline(ctx, client, listenInfo.ProbeURL, 2500*time.Millisecond, sleepFn) {
			data.Stopped = true
			return emitStopSuccess(opts, deps, data)
		}
	}

	// 3. Gateway was already offline (and OS service wasn't running either): idempotent success.
	if activeTarget == nil {
		if data.ServiceStopped {
			data.Stopped = true
			return emitStopSuccess(opts, deps, data)
		}
		data.WasRunning = false
		data.AlreadyStopped = true
		data.Stopped = false
		return emitStopSuccess(opts, deps, data)
	}

	data.WasRunning = true

	// 4. Issue authenticated loopback POST /api/v1/admin/shutdown.
	adminToken := ""
	if deps.readAdminToken != nil {
		adminToken = strings.TrimSpace(deps.readAdminToken())
	}
	if adminToken == "" {
		return emitStopError(opts, deps, cliErrUnauthorized, "admin_token not found for this data directory; cannot authenticate shutdown request", nil)
	}

	pid, httpStatus, reqErr := postLocalAdminShutdown(ctx, client, listenInfo.ProbeURL, adminToken)
	if reqErr != nil {
		switch httpStatus {
		case http.StatusUnauthorized, http.StatusForbidden:
			return emitStopError(opts, deps, cliErrUnauthorized, "gateway rejected shutdown request: admin_token unauthorized or non-loopback", nil)
		case http.StatusNotFound, http.StatusMethodNotAllowed:
			return emitStopError(opts, deps, cliErrConflict, "running gateway version does not support POST /api/v1/admin/shutdown", map[string]any{"http_status": httpStatus})
		default:
			// If the server closed the connection mid-shutdown, double-check whether it actually exited.
			if waitForGatewayOffline(ctx, client, listenInfo.ProbeURL, 1500*time.Millisecond, sleepFn) {
				data.Stopped = true
				return emitStopSuccess(opts, deps, data)
			}
			return emitStopError(opts, deps, cliErrNetworkError, fmt.Sprintf("failed to contact local gateway shutdown endpoint: %v", reqErr), nil)
		}
	}
	if pid > 0 {
		data.PID = pid
	}

	// 5. Wait until the listener stops answering /healthz.
	waitTimeout := time.Duration(*timeoutSec) * time.Second
	if !waitForGatewayOffline(ctx, client, listenInfo.ProbeURL, waitTimeout, sleepFn) {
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

// probeRunningMultigravityTarget verifies /api/v1/version (app_name=="Multigravity") and /healthz
// across candidate loopback targets without sending any credentials.
func probeRunningMultigravityTarget(ctx context.Context, client *http.Client, targets []loopbackProbeTarget) (matched *loopbackProbeTarget, nonMgyDetected bool) {
	for i, target := range targets {
		base := formatLoopbackProbeURL(target.Host, target.Port)
		var verResp struct {
			Version string `json:"version"`
			AppName string `json:"app_name"`
		}
		verCode, verErr := fetchLocalJSON(ctx, client, base+"/api/v1/version", "", &verResp)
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
		var hResp struct {
			Status string `json:"status"`
		}
		hCode, hErr := fetchLocalJSON(ctx, client, base+"/healthz", "", &hResp)
		if hErr != nil || hCode != http.StatusOK || !strings.EqualFold(strings.TrimSpace(hResp.Status), "ok") {
			continue
		}
		found := target
		return &found, false
	}
	return nil, nonMgyDetected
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

func waitForGatewayOffline(ctx context.Context, client *http.Client, probeBase string, timeout time.Duration, sleepFn func(time.Duration)) bool {
	deadline := time.Now().Add(timeout)
	for {
		var hResp struct {
			Status string `json:"status"`
		}
		code, err := fetchLocalJSON(ctx, client, probeBase+"/healthz", "", &hResp)
		if err != nil || code == 0 {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		sleepFn(150 * time.Millisecond)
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
		"Usage: mgy stop [--port <port>] [--timeout <seconds>] [--no-service] [--data-dir <dir>] [--json]\n\nGracefully stop the running local Multigravity gateway via the authenticated loopback control channel, stopping any OS background service to prevent auto-respawn.\n",
		"使い方: mgy stop [--port <ポート>] [--timeout <秒>] [--no-service] [--data-dir <ディレクトリ>] [--json]\n\n認証済みローカル制御チャネルで稼働中の Multigravity ゲートウェイを安全に停止し、自動再起動を防ぐため OS バックグラウンドサービスも停止します。\n",
		"Kullanım: mgy stop [--port <port>] [--timeout <saniye>] [--no-service] [--data-dir <dizin>] [--json]\n\nÇalışan yerel Multigravity ağ geçidini güvenli yerel kontrol kanalıyla durdurur ve otomatik yeniden başlamayı önlemek için OS arka plan servisini de durdurur.\n",
		"Cách dùng: mgy stop [--port <cổng>] [--timeout <giây>] [--no-service] [--data-dir <thư mục>] [--json]\n\nDừng an toàn gateway Multigravity đang chạy qua kênh điều khiển cục bộ có xác thực và dừng dịch vụ nền để tránh tự khởi động lại.\n",
		"사용법: mgy stop [--port <포트>] [--timeout <초>] [--no-service] [--data-dir <디렉터리>] [--json]\n\n인증된 로컬 제어 채널을 통해 실행 중인 Multigravity 게이트웨이를 안전하게 중지하고 자동 재시작 방지를 위해 OS 백그라운드 서비스도 중지합니다.\n",
		"Uso: mgy stop [--port <porta>] [--timeout <segundos>] [--no-service] [--data-dir <dir>] [--json]\n\nPara com segurança o gateway Multigravity local via canal de controle autenticado, interrompendo também o serviço em segundo plano para evitar reinício automático.\n",
		"Использование: mgy stop [--port <порт>] [--timeout <сек>] [--no-service] [--data-dir <каталог>] [--json]\n\nКорректно останавливает локальный шлюз Multigravity через защищённый локальный канал управления и останавливает фоновую службу ОС для предотвращения автоперезапуска.\n",
		"Uso: mgy stop [--port <puerto>] [--timeout <segundos>] [--no-service] [--data-dir <dir>] [--json]\n\nDetiene de forma segura el gateway local de Multigravity mediante el canal de control local autenticado y detiene el servicio en segundo plano para evitar reinicios automáticos.\n",
		"Verwendung: mgy stop [--port <Port>] [--timeout <Sekunden>] [--no-service] [--data-dir <Verzeichnis>] [--json]\n\nStoppt das laufende lokale Multigravity-Gateway sauber über den authentifizierten Loopback-Steuerkanal und beendet ggf. den OS-Hintergrunddienst gegen automatischen Neustart.\n",
		"Utilisation : mgy stop [--port <port>] [--timeout <secondes>] [--no-service] [--data-dir <dossier>] [--json]\n\nArrête proprement la passerelle Multigravity locale via le canal de contrôle local authentifié et stoppe le service système pour éviter tout redémarrage automatique.\n",
		"Penggunaan: mgy stop [--port <port>] [--timeout <detik>] [--no-service] [--data-dir <dir>] [--json]\n\nMenghentikan gateway Multigravity lokal secara aman melalui kanal kontrol lokal terautentikasi dan menghentikan layanan latar belakang OS agar tidak menyala otomatis.\n",
		"การใช้งาน: mgy stop [--port <พอร์ต>] [--timeout <วินาที>] [--no-service] [--data-dir <โฟลเดอร์>] [--json]\n\nหยุดเกตเวย์ Multigravity ที่กำลังทำงานอยู่อย่างปลอดภัยผ่านช่องควบคุมบนเครื่องที่ยืนยันตัวตนแล้ว และหยุดบริการพื้นหลังของ OS เพื่อป้องกันการเริ่มใหม่อัตโนมัติ\n",
	))
}
