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
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

// cliPairedDevice is an explicitly sanitized DTO for `mgy list --json`.
// Secret fields (token_hash, device_key, e2ee_key_b64, raw tokens) are structurally excluded.
type cliPairedDevice struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
	CreatedAt  string `json:"created_at,omitempty"`
	LastSeenAt string `json:"last_seen_at,omitempty"`
	LastSeenIP string `json:"last_seen_ip,omitempty"`
	E2EEReady  bool   `json:"e2ee_ready"`
}

type cliListData struct {
	Source   string            `json:"source"` // "online" | "offline"
	Count    int               `json:"count"`
	Devices  []cliPairedDevice `json:"devices"`
	Listen   *cliStatusListen  `json:"listen,omitempty"`
	Warnings []string          `json:"warnings"`
}

type cliClearData struct {
	Source       string           `json:"source"` // "online" | "offline"
	All          bool             `json:"all"`
	DeviceID     string           `json:"device_id,omitempty"`
	ClearedCount int              `json:"cleared_count"`
	Listen       *cliStatusListen `json:"listen,omitempty"`
}

type devicesDeps struct {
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
	acquireLock     func(dataDir string) (*instanceLock, error)
	isDefaultDir    func(dataDir string) bool
	authStorePath   func() string
}

// resolveGatewayAuthStorePath matches gateway startup precedence (AUTH_STORE_PATH first, then
// MULTIGRAVITY_AUTH_STORE_PATH, then <dataDir>/auth_store.json) and anchors relative overrides
// to the active data directory so service startup and offline CLI invocations target the same file
// regardless of working directory. For seamless upgrades, if a relative override does not yet exist
// under dataDir but already exists relative to the current working directory, the existing file is used.
func resolveGatewayAuthStorePath() string {
	var raw string
	if custom := strings.TrimSpace(os.Getenv("AUTH_STORE_PATH")); custom != "" {
		raw = custom
	} else if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_AUTH_STORE_PATH")); custom != "" {
		raw = custom
	} else {
		return filepath.Join(absCleanPath(config.GetDataDir()), "auth_store.json")
	}
	resolved := auth.ResolvePath(raw)
	if !filepath.IsAbs(resolved) {
		base := absCleanPath(config.GetDataDir())
		anchored := resolved
		if base != "" {
			anchored = filepath.Join(base, resolved)
		}
		if _, err := os.Stat(anchored); os.IsNotExist(err) {
			if legacyAbs, absErr := filepath.Abs(resolved); absErr == nil {
				if _, legErr := os.Stat(legacyAbs); legErr == nil {
					return filepath.Clean(legacyAbs)
				}
			}
		}
		return filepath.Clean(anchored)
	}
	return filepath.Clean(resolved)
}

func canonicalPathForContainment(p string) string {
	clean := absCleanPath(p)
	if clean == "" {
		return ""
	}
	resolved := resolvePathSymlinksDepth(clean, 0)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(resolved)
	}
	return resolved
}

// resolvePathSymlinksDepth resolves symlinks for existing paths, dangling symlinks, or the nearest
// existing ancestor when the leaf file/subdirectories do not yet exist.
func resolvePathSymlinksDepth(cleanAbs string, depth int) string {
	if depth > 16 {
		return cleanAbs
	}
	if eval, err := filepath.EvalSymlinks(cleanAbs); err == nil && eval != "" {
		return filepath.Clean(eval)
	}
	if fi, err := os.Lstat(cleanAbs); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		if target, rErr := os.Readlink(cleanAbs); rErr == nil && target != "" {
			if !filepath.IsAbs(target) {
				target = filepath.Join(filepath.Dir(cleanAbs), target)
			}
			return resolvePathSymlinksDepth(filepath.Clean(target), depth+1)
		}
	}
	cur := cleanAbs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return cleanAbs
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if eval, err := filepath.EvalSymlinks(cur); err == nil && eval != "" {
			parts := make([]string, 0, 1+len(tail))
			parts = append(parts, filepath.Clean(eval))
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...))
		}
		if fi, err := os.Lstat(cur); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			if target, rErr := os.Readlink(cur); rErr == nil && target != "" {
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(cur), target)
				}
				parts := make([]string, 0, 1+len(tail))
				parts = append(parts, filepath.Clean(target))
				for i := len(tail) - 1; i >= 0; i-- {
					parts = append(parts, tail[i])
				}
				return resolvePathSymlinksDepth(filepath.Clean(filepath.Join(parts...)), depth+1)
			}
		}
	}
}

func isPathWithinDir(filePath, dirPath string) bool {
	f := canonicalPathForContainment(filePath)
	d := canonicalPathForContainment(dirPath)
	if f == "" || d == "" {
		return false
	}
	if f == d {
		return true
	}
	rel, err := filepath.Rel(d, f)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

func defaultDevicesDeps() devicesDeps {
	return devicesDeps{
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
		acquireLock:     acquireInstanceLock,
		isDefaultDir:    isDefaultGatewayDataDir,
		authStorePath:   resolveGatewayAuthStorePath,
	}
}

func toCLIPairedDevices(in []auth.PairedDevice) []cliPairedDevice {
	sorted := make([]auth.PairedDevice, len(in))
	copy(sorted, in)
	sort.Slice(sorted, func(i, j int) bool {
		if !sorted[i].LastSeenAt.Equal(sorted[j].LastSeenAt) {
			return sorted[i].LastSeenAt.After(sorted[j].LastSeenAt)
		}
		if !sorted[i].CreatedAt.Equal(sorted[j].CreatedAt) {
			return sorted[i].CreatedAt.After(sorted[j].CreatedAt)
		}
		return sorted[i].DeviceID < sorted[j].DeviceID
	})

	out := make([]cliPairedDevice, 0, len(sorted))
	for _, dev := range sorted {
		item := cliPairedDevice{
			DeviceID:   dev.DeviceID,
			DeviceName: dev.DeviceName,
			Platform:   dev.Platform,
			LastSeenIP: dev.LastSeenIP,
			E2EEReady:  dev.E2EEReady,
		}
		if !dev.CreatedAt.IsZero() {
			item.CreatedAt = dev.CreatedAt.UTC().Format(time.RFC3339)
		}
		if !dev.LastSeenAt.IsZero() {
			item.LastSeenAt = dev.LastSeenAt.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	return out
}

// readOfflinePairedDevicesReadOnly reads paired devices directly from auth_store.json without
// creating auth_salt, directories, or background workers when the file does not exist.
func readOfflinePairedDevicesReadOnly(storePath string) ([]auth.PairedDevice, error) {
	resolved := auth.ResolvePath(strings.TrimSpace(storePath))
	if resolved == "" {
		return []auth.PairedDevice{}, nil
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			return []auth.PairedDevice{}, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return []auth.PairedDevice{}, nil
	}
	var list []auth.PairedDevice
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", resolved, err)
	}
	for i := range list {
		list[i].TokenHash = ""
		list[i].DeviceKey = ""
		list[i].E2EEKeyB64 = ""
	}
	return list, nil
}

func runListCmd(args []string, opts globalCLIOptions) {
	code := executeListCmd(args, opts, defaultDevicesDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executeListCmd(args []string, opts globalCLIOptions, deps devicesDeps) int {
	if deps.stdout == nil {
		deps.stdout = os.Stdout
	}
	if deps.stderr == nil {
		deps.stderr = os.Stderr
	}

	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
	}

	portVal := 58900
	if deps.defaultPortFunc != nil {
		portVal = deps.defaultPortFunc()
	}
	portFlag := fs.Int("port", portVal, i18n.T20(
		"网关端口", "閘道連接埠", "Gateway port", "ゲートウェイポート", "Gateway portu",
		"Cổng Gateway", "게이트웨이 포트", "Porta do Gateway", "Порт шлюза", "Puerto del Gateway", "Gateway-Port",
		"Port de la passerelle", "Port Gateway", "พอร์ตเกตเวย์", "Porta del gateway", "Port bramy", "منفذ البوابة",
		"Порт шлюзу", "פורט השער", "Port get laluan",
	))

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		return emitDevicesError(opts, deps, "list", cliErrInvalidArgs, err.Error(), nil)
	}
	if fs.NArg() > 0 {
		return emitDevicesError(opts, deps, "list", cliErrInvalidArgs, fmt.Sprintf("unexpected arguments for list: %s", strings.Join(fs.Args(), " ")), nil)
	}
	if *portFlag < 1 || *portFlag > 65535 {
		return emitDevicesError(opts, deps, "list", cliErrInvalidArgs, fmt.Sprintf("invalid port %d (expected 1-65535)", *portFlag), nil)
	}

	portExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "port" {
			portExplicit = true
		}
	})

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
		if portExplicit && disc.Probe.ForeignProcess {
			return emitDevicesError(opts, deps, "list", cliErrConflict, fmt.Sprintf("port %d is occupied by a non-Multigravity process; refusing to send admin_token", disc.Probe.ForeignPort), map[string]any{"port": disc.Probe.ForeignPort})
		}
		if portExplicit && disc.Probe.ProfileMismatch {
			return emitDevicesError(opts, deps, "list", cliErrConflict, fmt.Sprintf("gateway on port %d belongs to a different data directory (gateway_id mismatch)", disc.Probe.MismatchPort), map[string]any{"port": disc.Probe.MismatchPort})
		}
	}

	adminToken := ""
	if deps.readAdminToken != nil {
		adminToken = strings.TrimSpace(deps.readAdminToken())
	}

	// Online path: gateway verified reachable on loopback. Errors here must NOT silently fall back to local files.
	if disc.Probe.Target != nil {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, disc.Listen.ProbeURL+"/api/v1/devices", nil)
		if err != nil {
			return emitDevicesError(opts, deps, "list", cliErrInternalError, fmt.Sprintf("failed to create devices request: %v", err), nil)
		}
		if adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+adminToken)
		}

		resp, err := client.Do(req)
		if err != nil {
			if opts.JSON {
				return emitDevicesError(opts, deps, "list", cliErrNetworkError, fmt.Sprintf("failed to query running gateway devices endpoint: %v", err), map[string]any{"port": disc.Listen.Port})
			}
		} else {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			_ = resp.Body.Close()

			switch resp.StatusCode {
			case http.StatusOK:
				var rawDevices []auth.PairedDevice
				if err := json.Unmarshal(body, &rawDevices); err != nil {
					if opts.JSON {
						return emitDevicesError(opts, deps, "list", cliErrInternalError, fmt.Sprintf("failed to decode gateway devices response: %v", err), nil)
					}
				} else {
					if opts.JSON {
						items := toCLIPairedDevices(rawDevices)
						listenCopy := disc.Listen
						data := cliListData{
							Source:   "online",
							Count:    len(items),
							Devices:  items,
							Listen:   &listenCopy,
							Warnings: []string{},
						}
						if err := writeCLIJSONOK(deps.stdout, "list", data); err != nil {
							return 1
						}
						return 0
					}
					mode := i18n.T20(
						"在线模式 (网关实时探测)",
						"線上模式 (閘道即時偵測)",
						"Online mode (connected to running gateway)",
						"オンラインモード (稼働中ゲートウェイに接続)",
						"Çevrimiçi mod (çalışan Gateway'e bağlı)",
						"Chế độ trực tuyến (đã kết nối Gateway đang chạy)",
						"온라인 모드 (실행 중인 게이트웨이에 연결됨)",
						"Modo online (conectado ao Gateway em execução)",
						"Онлайн-режим (подключено к работающему шлюзу)",
						"Modo en línea (conectado al Gateway en ejecución)",
						"Onlinemodus (mit laufendem Gateway verbunden)",
						"Mode en ligne (connecté à la passerelle active)",
						"Mode online (terhubung ke gateway yang berjalan)",
						"โหมดออนไลน์ (เชื่อมต่อกับเกตเวย์ที่ทำงานอยู่)",
						"Modalità online (connesso al gateway in esecuzione)",
						"Tryb online (połączono z działającą bramą)",
						"الوضع المتصل (متصل بالبوابة قيد التشغيل)",
						"Онлайн-режим (підключено до активного шлюзу)",
						"מצב מקוון (מחובר לשער פעיל)",
						"Mod dalam talian (disambungkan ke get laluan yang berjalan)",
					)
					printDeviceTableTo(deps.stdout, rawDevices, mode)
					return 0
				}
			case http.StatusUnauthorized, http.StatusForbidden:
				if opts.JSON {
					return emitDevicesError(opts, deps, "list", cliErrUnauthorized, "gateway rejected device list request: administrator token required", map[string]any{"http_status": resp.StatusCode})
				}
			default:
				if opts.JSON {
					return emitDevicesError(opts, deps, "list", cliErrInternalError, fmt.Sprintf("gateway device list endpoint returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), map[string]any{"http_status": resp.StatusCode})
				}
			}
		}
	}

	// Offline path: read local auth_store.json strictly read-only.
	storePath := ""
	if deps.authStorePath != nil {
		storePath = deps.authStorePath()
	}
	rawDevices, err := readOfflinePairedDevicesReadOnly(storePath)
	if err != nil {
		return emitDevicesError(opts, deps, "list", cliErrInternalError, fmt.Sprintf("failed to read offline device store: %v", err), nil)
	}

	if opts.JSON {
		warnings := []string{}
		if disc.Probe.ForeignProcess {
			warnings = append(warnings, "port_not_multigravity")
		}
		if disc.InterfaceOnlyLive || disc.LockHeld {
			warnings = append(warnings, "no_loopback_control_endpoint")
		}
		items := toCLIPairedDevices(rawDevices)
		data := cliListData{
			Source:   "offline",
			Count:    len(items),
			Devices:  items,
			Warnings: warnings,
		}
		if err := writeCLIJSONOK(deps.stdout, "list", data); err != nil {
			return 1
		}
		return 0
	}

	mode := i18n.T20(
		"离线模式 (直接读取本地凭据)",
		"離線模式 (直接讀取本機憑證)",
		"Offline mode (direct read from local credentials)",
		"オフラインモード (ローカル資格情報を直接読込)",
		"Çevrimdışı mod (yerel kimlik bilgileri doğrudan okundu)",
		"Chế độ ngoại tuyến (đọc trực tiếp từ thông tin xác thực cục bộ)",
		"오프라인 모드 (로컬 자격 증명 직접 읽기)",
		"Modo offline (leitura direta das credenciais locais)",
		"Офлайн-режим (чтение локальных учётных данных)",
		"Modo sin conexión (lectura directa de credenciales locales)",
		"Offlinemodus (direktes Lesen lokaler Zugangsdaten)",
		"Mode hors ligne (lecture directe des identifiants locaux)",
		"Mode offline (membaca langsung kredensial lokal)",
		"โหมดออฟไลน์ (อ่านข้อมูลรับรองจากเครื่องโดยตรง)",
		"Modalità offline (lettura diretta delle credenziali locali)",
		"Tryb offline (bezpośredni odczyt lokalnych poświadczeń)",
		"الوضع غير المتصل (قراءة مباشرة من بيانات الاعتماد المحلية)",
		"Офлайн-режим (пряме читання локальних облікових даних)",
		"מצב לא מקוון (קריאה ישירה מאישורים מקומיים)",
		"Mod luar talian (bacaan terus daripada kelayakan tempatan)",
	)
	printDeviceTableTo(deps.stdout, rawDevices, mode)
	return 0
}

type parsedClearArgs struct {
	port         int
	portExplicit bool
	allFlag      bool
	allFlagSet   bool
	yesFlag      bool
	positional   []string
	help         bool
}

// parseClearArgs parses flags anywhere before "--" so both `mgy clear --all --yes --json`
// and `mgy clear dev_123 --port 59000 --json` work uniformly.
func parseClearArgs(args []string, defaultP int) (parsedClearArgs, error) {
	out := parsedClearArgs{port: defaultP}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			out.positional = append(out.positional, args[i+1:]...)
			break
		}
		switch {
		case arg == "-h" || arg == "--help":
			out.help = true
		case arg == "--all" || arg == "-all":
			out.allFlag = true
			out.allFlagSet = true
		case arg == "--yes" || arg == "-yes" || arg == "-y":
			out.yesFlag = true
		case strings.HasPrefix(arg, "--all=") || strings.HasPrefix(arg, "-all="):
			val := arg[strings.IndexByte(arg, '=')+1:]
			b, err := strconv.ParseBool(strings.TrimSpace(val))
			if err != nil {
				return out, fmt.Errorf("invalid boolean value for --all: %q", val)
			}
			out.allFlag = b
			out.allFlagSet = true
		case strings.HasPrefix(arg, "--yes=") || strings.HasPrefix(arg, "-yes="):
			val := arg[strings.IndexByte(arg, '=')+1:]
			b, err := strconv.ParseBool(strings.TrimSpace(val))
			if err != nil {
				return out, fmt.Errorf("invalid boolean value for --yes: %q", val)
			}
			out.yesFlag = b
		case arg == "--port" || arg == "-port":
			if i+1 >= len(args) {
				return out, fmt.Errorf("flag %s requires a port number", arg)
			}
			i++
			v, err := strconv.Atoi(strings.TrimSpace(args[i]))
			if err != nil {
				return out, fmt.Errorf("invalid port value %q", args[i])
			}
			out.port = v
			out.portExplicit = true
		case strings.HasPrefix(arg, "--port=") || strings.HasPrefix(arg, "-port="):
			val := strings.TrimSpace(arg[strings.IndexByte(arg, '=')+1:])
			v, err := strconv.Atoi(val)
			if err != nil {
				return out, fmt.Errorf("invalid port value %q", val)
			}
			out.port = v
			out.portExplicit = true
		case strings.HasPrefix(arg, "-"):
			return out, fmt.Errorf("unknown flag for clear: %s", arg)
		default:
			out.positional = append(out.positional, arg)
		}
	}
	return out, nil
}

func isValidDeviceIDArg(id string) bool {
	if id == "" || id == "." || len(id) > 128 {
		return false
	}
	if strings.ContainsAny(id, "/\\ \t\r\n?#") || strings.Contains(id, "..") {
		return false
	}
	return true
}

func runClearCmd(args []string, opts globalCLIOptions) {
	code := executeClearCmd(args, opts, defaultDevicesDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executeClearCmd(args []string, opts globalCLIOptions, deps devicesDeps) int {
	if deps.stdout == nil {
		deps.stdout = os.Stdout
	}
	if deps.stderr == nil {
		deps.stderr = os.Stderr
	}

	defaultP := 58900
	if deps.defaultPortFunc != nil {
		defaultP = deps.defaultPortFunc()
	}

	parsed, err := parseClearArgs(args, defaultP)
	if err != nil {
		return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, err.Error(), nil)
	}
	if parsed.help {
		if opts.JSON {
			return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, "help is not supported with --json", nil)
		}
		_, _ = fmt.Fprintln(deps.stdout, "Usage: mgy clear <device-id> | mgy clear all [--yes] [--port <port>] [--json]")
		return 0
	}
	if parsed.port < 1 || parsed.port > 65535 {
		return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, fmt.Sprintf("invalid port %d (expected 1-65535)", parsed.port), nil)
	}

	clearAll := false
	deviceID := ""

	if opts.JSON {
		// In --json mode, destructive clear must be explicit: never allow bare `mgy clear --json`,
		// and require --yes whenever clearing all devices.
		switch len(parsed.positional) {
		case 0:
			if !parsed.allFlag {
				return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, "clear requires <device-id> or --all --yes in --json mode", nil)
			}
			clearAll = true
		case 1:
			arg := strings.TrimSpace(parsed.positional[0])
			if arg == "all" {
				if parsed.allFlagSet && !parsed.allFlag {
					return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, "cannot combine --all=false with 'all'", nil)
				}
				clearAll = true
			} else {
				if parsed.allFlag {
					return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, "cannot specify both --all and a device ID", nil)
				}
				if !isValidDeviceIDArg(arg) {
					return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, fmt.Sprintf("invalid device_id %q", arg), nil)
				}
				deviceID = arg
			}
		default:
			return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, fmt.Sprintf("unexpected arguments for clear: %s", strings.Join(parsed.positional, " ")), nil)
		}
		if clearAll && !parsed.yesFlag {
			return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, "clearing all devices in --json mode requires --yes", nil)
		}
	} else {
		// Preserve legacy human CLI ergonomics (`mgy clear`, `mgy clear all`, `mgy clear <id>`, `mgy clear --all`),
		// while rejecting explicit `--all=false` without a device ID or ambiguous `--all <id>` inputs.
		if parsed.allFlagSet && !parsed.allFlag && len(parsed.positional) == 0 {
			return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, "clear with --all=false requires a <device-id>", nil)
		}
		switch len(parsed.positional) {
		case 0:
			clearAll = true
		case 1:
			arg := strings.TrimSpace(parsed.positional[0])
			if arg == "all" {
				if parsed.allFlagSet && !parsed.allFlag {
					return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, "cannot combine --all=false with 'all'", nil)
				}
				clearAll = true
			} else {
				if parsed.allFlag {
					return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, "cannot specify both --all and a device ID", nil)
				}
				deviceID = arg
			}
		default:
			if parsed.allFlag {
				return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, fmt.Sprintf("unexpected arguments for clear: %s", strings.Join(parsed.positional, " ")), nil)
			}
			if len(parsed.positional) == 2 && parsed.positional[0] == "all" {
				deviceID = strings.TrimSpace(parsed.positional[1])
			} else {
				return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, fmt.Sprintf("unexpected arguments for clear: %s", strings.Join(parsed.positional, " ")), nil)
			}
		}
		if !clearAll && !isValidDeviceIDArg(deviceID) {
			return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, fmt.Sprintf("invalid device_id %q", deviceID), nil)
		}
	}

	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(3 * time.Second)
	}
	ctx := context.Background()

	disc := discoverLocalGateway(ctx, parsed.port, parsed.portExplicit, localDiscoveryDeps{
		httpClient:    client,
		controlHost:   deps.controlHost,
		getDataDir:    deps.getDataDir,
		readRuntime:   deps.readRuntime,
		readGatewayID: deps.readGatewayID,
		probeLockHeld: deps.probeLockHeld,
		isDefaultDir:  deps.isDefaultDir,
	})

	if disc.Probe.Target == nil {
		if parsed.portExplicit && disc.Probe.ForeignProcess {
			return emitDevicesError(opts, deps, "clear", cliErrConflict, fmt.Sprintf("port %d is occupied by a non-Multigravity process; refusing to send admin_token", disc.Probe.ForeignPort), map[string]any{"port": disc.Probe.ForeignPort})
		}
		if parsed.portExplicit && disc.Probe.ProfileMismatch {
			return emitDevicesError(opts, deps, "clear", cliErrConflict, fmt.Sprintf("gateway on port %d belongs to a different data directory (gateway_id mismatch)", disc.Probe.MismatchPort), map[string]any{"port": disc.Probe.MismatchPort})
		}
	}

	adminToken := ""
	if deps.readAdminToken != nil {
		adminToken = strings.TrimSpace(deps.readAdminToken())
	}

	// Online path: gateway verified reachable. Any failure here must NOT silently mutate local auth_store.json.
	if disc.Probe.Target != nil {
		pathSeg := "all"
		if !clearAll {
			pathSeg = url.PathEscape(deviceID)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodDelete, disc.Listen.ProbeURL+"/api/v1/devices/"+pathSeg, nil)
		if err != nil {
			return emitDevicesError(opts, deps, "clear", cliErrInternalError, fmt.Sprintf("failed to create clear request: %v", err), nil)
		}
		if adminToken != "" {
			req.Header.Set("Authorization", "Bearer "+adminToken)
		}

		resp, err := client.Do(req)
		if err != nil {
			return emitDevicesError(opts, deps, "clear", cliErrNetworkError, fmt.Sprintf("failed to contact running gateway devices endpoint: %v", err), map[string]any{"port": disc.Listen.Port})
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()

		switch resp.StatusCode {
		case http.StatusOK, http.StatusNoContent:
			clearedCount := 1
			if clearAll {
				var clearResp struct {
					Cleared int `json:"cleared"`
				}
				_ = json.Unmarshal(body, &clearResp)
				clearedCount = clearResp.Cleared
			}
			if opts.JSON {
				listenCopy := disc.Listen
				data := cliClearData{
					Source:       "online",
					All:          clearAll,
					DeviceID:     deviceID,
					ClearedCount: clearedCount,
					Listen:       &listenCopy,
				}
				if err := writeCLIJSONOK(deps.stdout, "clear", data); err != nil {
					return 1
				}
				return 0
			}
			if clearAll {
				_, _ = fmt.Fprintln(deps.stdout, i18n.T20(
					"✅ [在线网关] 已成功清除所有已配对设备授权。",
					"✅ [線上閘道] 已成功清除所有已配對裝置授權。",
					"✅ [Online Gateway] Successfully revoked all paired device authorizations.",
					"✅ [オンラインゲートウェイ] 全ペアリング済みデバイスの認可を取り消しました。",
					"✅ [Çevrimiçi Gateway] Tüm eşleştirilmiş cihaz yetkileri iptal edildi.",
					"✅ [Gateway trực tuyến] Đã thu hồi toàn bộ ủy quyền thiết bị đã ghép nối.",
					"✅ [온라인 게이트웨이] 모든 페어링된 기기의 인증을 해제했습니다.",
					"✅ [Gateway online] Todas as autorizações de dispositivos pareados foram revogadas.",
					"✅ [Онлайн-шлюз] Доступ всех сопряжённых устройств успешно отозван.",
					"✅ [Gateway en línea] Se revocaron todas las autorizaciones de dispositivos vinculados.",
					"✅ [Online-Gateway] Alle Berechtigungen gekoppelter Geräte wurden widerrufen.",
					"✅ [Passerelle en ligne] Toutes les autorisations d'appareils appairés ont été révoquées.",
					"✅ [Gateway Online] Semua otorisasi perangkat terpasang berhasil dicabut.",
					"✅ [เกตเวย์ออนไลน์] เพิกถอนสิทธิ์อุปกรณ์ที่จับคู่ทั้งหมดเรียบร้อยแล้ว",
					"✅ [Gateway online] Autorizzazioni di tutti i dispositivi associati revocate con successo.",
					"✅ [Brama online] Cofnięto autoryzacje wszystkich sparowanych urządzeń.",
					"✅ [البوابة المتصلة] تم إلغاء جميع تفويضات الأجهزة المقترنة بنجاح.",
					"✅ [Онлайн-шлюз] Доступ усіх сполучених пристроїв успішно відкликано.",
					"✅ [שער מקוון] ההרשאות של כל המכשירים המצומדים בוטלו בהצלחה.",
					"✅ [Get Laluan Dalam Talian] Semua kebenaran peranti yang dipadankan berjaya dibatalkan.",
				))
			} else {
				_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
					"✅ [在线网关] 已成功清除设备 [%s] 的授权。\n",
					"✅ [線上閘道] 已成功清除裝置 [%s] 的授權。\n",
					"✅ [Online Gateway] Successfully revoked authorization for device [%s].\n",
					"✅ [オンラインゲートウェイ] デバイス [%s] の認可を取り消しました。\n",
					"✅ [Çevrimiçi Gateway] [%s] cihazının yetkisi iptal edildi.\n",
					"✅ [Gateway trực tuyến] Đã thu hồi ủy quyền của thiết bị [%s].\n",
					"✅ [온라인 게이트웨이] 기기 [%s]의 인증을 해제했습니다.\n",
					"✅ [Gateway online] Autorização do dispositivo [%s] revogada com sucesso.\n",
					"✅ [Онлайн-шлюз] Доступ устройства [%s] успешно отозван.\n",
					"✅ [Gateway en línea] Se revocó la autorización del dispositivo [%s].\n",
					"✅ [Online-Gateway] Berechtigung für Gerät [%s] erfolgreich widerrufen.\n",
					"✅ [Passerelle en ligne] Autorisation révoquée pour l'appareil [%s].\n",
					"✅ [Gateway Online] Otorisasi untuk perangkat [%s] berhasil dicabut.\n",
					"✅ [เกตเวย์ออนไลน์] เพิกถอนสิทธิ์อุปกรณ์ [%s] เรียบร้อยแล้ว\n",
					"✅ [Gateway online] Autorizzazione revocata per il dispositivo [%s].\n",
					"✅ [Brama online] Cofnięto autoryzację urządzenia [%s].\n",
					"✅ [البوابة المتصلة] تم إلغاء تفويض الجهاز [%s] بنجاح.\n",
					"✅ [Онлайн-шлюз] Доступ пристрою [%s] успішно відкликано.\n",
					"✅ [שער מקוון] ההרשאה למכשיר [%s] בוטלה בהצלחה.\n",
					"✅ [Get Laluan Dalam Talian] Kebenaran untuk peranti [%s] berjaya dibatalkan.\n",
					deviceID,
				))
			}
			return 0

		case http.StatusUnauthorized, http.StatusForbidden:
			return emitDevicesError(opts, deps, "clear", cliErrUnauthorized, "gateway rejected device revocation request: administrator token required", map[string]any{"http_status": resp.StatusCode})
		case http.StatusNotFound:
			return emitDevicesError(opts, deps, "clear", cliErrNotFound, fmt.Sprintf("device %q not found", deviceID), map[string]any{"device_id": deviceID, "http_status": resp.StatusCode})
		case http.StatusBadRequest:
			return emitDevicesError(opts, deps, "clear", cliErrInvalidArgs, fmt.Sprintf("invalid clear request: %s", strings.TrimSpace(string(body))), map[string]any{"http_status": resp.StatusCode})
		default:
			return emitDevicesError(opts, deps, "clear", cliErrInternalError, fmt.Sprintf("gateway device revocation returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), map[string]any{"http_status": resp.StatusCode})
		}
	}

	// Refuse offline mutation while a gateway instance holds gateway.lock for this dataDir
	// (prevents split-brain revocation where the live process keeps old credentials in RAM).
	if disc.InterfaceOnlyLive || disc.LockHeld {
		return emitDevicesError(
			opts,
			deps,
			"clear",
			cliErrConflict,
			fmt.Sprintf("gateway is running for %s without a reachable loopback control endpoint; stop it first or pass its reachable --port before clearing devices", disc.DataDir),
			map[string]any{"data_dir": disc.DataDir},
		)
	}

	storePath := ""
	if deps.authStorePath != nil {
		storePath = auth.ResolvePath(strings.TrimSpace(deps.authStorePath()))
	}
	if storePath == "" {
		storePath = resolveGatewayAuthStorePath()
	}

	// Refuse offline mutation when the resolved store lives outside disc.DataDir (e.g. a shell-exported
	// external AUTH_STORE_PATH shared across profiles), because <disc.DataDir>/gateway.lock cannot
	// prove another profile's live gateway is not holding that store in memory.
	if disc.DataDir != "" && !isPathWithinDir(storePath, disc.DataDir) {
		return emitDevicesError(
			opts,
			deps,
			"clear",
			cliErrConflict,
			fmt.Sprintf("refusing offline credential mutation for external auth store %s outside data directory %s; target the running gateway instead", storePath, disc.DataDir),
			map[string]any{"data_dir": disc.DataDir, "auth_store_path": storePath},
		)
	}

	// Offline path: hold the exclusive gateway.lock throughout offline store inspection and
	// persistence whenever dataDir exists so a concurrently starting gateway or sibling clear
	// cannot observe stale credentials or race on auth_store.json.
	if disc.DataDir != "" && deps.acquireLock != nil {
		if _, dirStatErr := os.Stat(disc.DataDir); dirStatErr == nil {
			offlineLock, lockErr := deps.acquireLock(disc.DataDir)
			if lockErr != nil {
				return emitDevicesError(
					opts,
					deps,
					"clear",
					cliErrConflict,
					fmt.Sprintf("gateway or another operation holds the instance lock in %s; refusing offline credential mutation", disc.DataDir),
					map[string]any{"data_dir": disc.DataDir},
				)
			}
			defer offlineLock.Release()
		}
	}

	// Avoid creating auth_salt / auth_store.json when no local device store exists yet.
	if _, statErr := os.Stat(storePath); os.IsNotExist(statErr) {
		if clearAll {
			if opts.JSON {
				if err := writeCLIJSONOK(deps.stdout, "clear", cliClearData{
					Source:       "offline",
					All:          true,
					ClearedCount: 0,
				}); err != nil {
					return 1
				}
				return 0
			}
			if i18n.IsPl() {
				_, _ = fmt.Fprintf(deps.stdout, "✅ [Tryb offline] Cofnięto autoryzację (%d %s).\n", 0, i18n.PluralPl(0, "sparowane urządzenie", "sparowane urządzenia", "sparowanych urządzeń"))
			} else if i18n.IsAr() {
				_, _ = fmt.Fprintf(deps.stdout, "✅ [الوضع غير المتصل] تم إلغاء تفويضات جميع الأجهزة المقترنة (%s).\n", i18n.PluralAr(0, "0 أجهزة", "جهاز واحد", "جهازان", "0 أجهزة", "0 جهازاً", "0 جهاز"))
			} else if i18n.IsUk() {
				_, _ = fmt.Fprintf(deps.stdout, "✅ [Офлайн-режим] Відкликано авторизацію (%d %s).\n", 0, i18n.PluralUk(0, "сполучений пристрій", "сполучені пристрої", "сполучених пристроїв"))
			} else if i18n.IsHe() {
				_, _ = fmt.Fprintf(deps.stdout, "✅ [מצב לא מקוון] בוטלו ההרשאות של %s.\n", i18n.PluralHe(0, "מכשיר מצומד 1", "2 מכשירים מצומדים", "0 מכשירים מצומדים"))
			} else {
				_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
					"✅ [离线模式] 已清除全部 %d 台已配对设备授权。\n",
					"✅ [離線模式] 已清除全部 %d 台已配對裝置授權。\n",
					"✅ [Offline Mode] Revoked authorizations for all %d paired device(s).\n",
					"✅ [オフラインモード] 全 %d 台のペアリング済みデバイスの認可を取り消しました。\n",
					"✅ [Çevrimdışı Mod] Toplam %d eşleştirilmiş cihazın yetkisi iptal edildi.\n",
					"✅ [Chế độ ngoại tuyến] Đã thu hồi ủy quyền của tất cả %d thiết bị đã ghép nối.\n",
					"✅ [오프라인 모드] 총 %d대의 페어링된 기기 인증을 해제했습니다.\n",
					"✅ [Modo offline] Autorizações revogadas para todos os %d dispositivo(s) pareado(s).\n",
					"✅ [Офлайн-режим] Отозван доступ всех сопряжённых устройств (%d).\n",
					"✅ [Modo sin conexión] Se revocaron las autorizaciones de todos los %d dispositivo(s) vinculado(s).\n",
					"✅ [Offlinemodus] Berechtigungen für alle %d gekoppelten Geräte widerrufen.\n",
					"✅ [Mode hors ligne] Autorisations révoquées pour les %d appareil(s) appairé(s).\n",
					"✅ [Mode Offline] Otorisasi dicabut untuk semua %d perangkat terpasang.\n",
					"✅ [โหมดออฟไลน์] เพิกถอนสิทธิ์อุปกรณ์ที่จับคู่ทั้งหมด %d เครื่องเรียบร้อยแล้ว\n",
					"✅ [Modalità offline] Autorizzazioni revocate per tutti i %d dispositivi associati.\n",
					"✅ [Tryb offline] Cofnięto autoryzację (%d sparowanych urządzeń).\n",
					"✅ [الوضع غير المتصل] تم إلغاء تفويضات جميع الأجهزة المقترنة (%d).\n",
					"✅ [Офлайн-режим] Відкликано авторизацію (%d сполучених пристроїв).\n",
					"✅ [מצב לא מקוון] בוטלו ההרשאות של %d מכשירים מצומדים.\n",
					"✅ [Mod Luar Talian] Kebenaran untuk semua %d peranti yang dipadankan telah dibatalkan.\n",
					0,
				))
			}
			return 0
		}
		return emitDevicesError(opts, deps, "clear", cliErrNotFound, fmt.Sprintf("device %q not found", deviceID), map[string]any{"device_id": deviceID})
	}

	store, err := auth.NewAuthStore(storePath)
	if err != nil {
		if opts.JSON {
			return emitDevicesError(opts, deps, "clear", cliErrInternalError, fmt.Sprintf("failed to open device credentials store: %v", err), nil)
		}
		_, _ = fmt.Fprint(deps.stderr, i18n.Sprintf20(
			"❌ 无法打开设备凭据存储: %v\n",
			"❌ 無法開啟裝置憑證儲存: %v\n",
			"❌ Failed to open device credentials store: %v\n",
			"❌ デバイス資格情報ストアを開けませんでした: %v\n",
			"❌ Cihaz kimlik bilgisi deposu açılamadı: %v\n",
			"❌ Không thể mở kho thông tin xác thực thiết bị: %v\n",
			"❌ 기기 자격 증명 저장소를 열 수 없습니다: %v\n",
			"❌ Falha ao abrir o armazenamento de credenciais de dispositivos: %v\n",
			"❌ Не удалось открыть хранилище учётных данных устройств: %v\n",
			"❌ No se pudo abrir el almacén de credenciales de dispositivos: %v\n",
			"❌ Speicher für Geräte-Zugangsdaten konnte nicht geöffnet werden: %v\n",
			"❌ Impossible d'ouvrir le stockage d'identifiants d'appareils : %v\n",
			"❌ Gagal membuka penyimpanan kredensial perangkat: %v\n",
			"❌ ไม่สามารถเปิดคลังข้อมูลรับรองอุปกรณ์ได้: %v\n",
			"❌ Impossibile aprire l'archivio delle credenziali dei dispositivi: %v\n",
			"❌ Nie udało się otworzyć magazynu poświadczeń urządzeń: %v\n",
			"❌ فشل فتح مخزن بيانات اعتماد الأجهزة: %v\n",
			"❌ Не вдалося відкрити сховище облікових даних пристроїв: %v\n",
			"❌ פתיחת מאגר אישורי המכשירים נכשלה: %v\n",
			"❌ Gagal membuka stor kelayakan peranti: %v\n",
			err,
		))
		return 1
	}
	defer store.Close()

	if clearAll {
		count, clearErr := store.ClearAll()
		if clearErr != nil {
			return emitDevicesError(opts, deps, "clear", cliErrInternalError, fmt.Sprintf("failed to clear offline device store: %v", clearErr), nil)
		}
		if opts.JSON {
			if err := writeCLIJSONOK(deps.stdout, "clear", cliClearData{
				Source:       "offline",
				All:          true,
				ClearedCount: count,
			}); err != nil {
				return 1
			}
			return 0
		}
		if i18n.IsPl() {
			_, _ = fmt.Fprintf(deps.stdout, "✅ [Tryb offline] Cofnięto autoryzację (%d %s).\n", count, i18n.PluralPl(count, "sparowane urządzenie", "sparowane urządzenia", "sparowanych urządzeń"))
		} else if i18n.IsAr() {
			_, _ = fmt.Fprintf(deps.stdout, "✅ [الوضع غير المتصل] تم إلغاء تفويضات %s.\n", i18n.PluralAr(count, "0 أجهزة مقترنة", "جهاز مقترن واحد", "جهازين مقترنين", fmt.Sprintf("%d أجهزة مقترنة", count), fmt.Sprintf("%d جهازاً مقترناً", count), fmt.Sprintf("%d جهاز مقترن", count)))
		} else if i18n.IsUk() {
			_, _ = fmt.Fprintf(deps.stdout, "✅ [Офлайн-режим] Відкликано авторизацію (%d %s).\n", count, i18n.PluralUk(count, "сполучений пристрій", "сполучені пристрої", "сполучених пристроїв"))
		} else if i18n.IsHe() {
			_, _ = fmt.Fprintf(deps.stdout, "✅ [מצב לא מקוון] בוטלו ההרשאות של %s.\n", i18n.PluralHe(count, "מכשיר מצומד 1", "2 מכשירים מצומדים", fmt.Sprintf("%d מכשירים מצומדים", count)))
		} else {
			_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
				"✅ [离线模式] 已清除全部 %d 台已配对设备授权。\n",
				"✅ [離線模式] 已清除全部 %d 台已配對裝置授權。\n",
				"✅ [Offline Mode] Revoked authorizations for all %d paired device(s).\n",
				"✅ [オフラインモード] 全 %d 台のペアリング済みデバイスの認可を取り消しました。\n",
				"✅ [Çevrimdışı Mod] Toplam %d eşleştirilmiş cihazın yetkisi iptal edildi.\n",
				"✅ [Chế độ ngoại tuyến] Đã thu hồi ủy quyền của tất cả %d thiết bị đã ghép nối.\n",
				"✅ [오프라인 모드] 총 %d대의 페어링된 기기 인증을 해제했습니다.\n",
				"✅ [Modo offline] Autorizações revogadas para todos os %d dispositivo(s) pareado(s).\n",
				"✅ [Офлайн-режим] Отозван доступ всех сопряжённых устройств (%d).\n",
				"✅ [Modo sin conexión] Se revocaron las autorizaciones de todos los %d dispositivo(s) vinculado(s).\n",
				"✅ [Offlinemodus] Berechtigungen für alle %d gekoppelten Geräte widerrufen.\n",
				"✅ [Mode hors ligne] Autorisations révoquées pour les %d appareil(s) appairé(s).\n",
				"✅ [Mode Offline] Otorisasi dicabut untuk semua %d perangkat terpasang.\n",
				"✅ [โหมดออฟไลน์] เพิกถอนสิทธิ์อุปกรณ์ที่จับคู่ทั้งหมด %d เครื่องเรียบร้อยแล้ว\n",
				"✅ [Modalità offline] Autorizzazioni revocate per tutti i %d dispositivi associati.\n",
				"✅ [Tryb offline] Cofnięto autoryzację (%d sparowanych urządzeń).\n",
				"✅ [الوضع غير المتصل] تم إلغاء تفويضات جميع الأجهزة المقترنة (%d).\n",
				"✅ [Офлайн-режим] Відкликано авторизацію (%d сполучених пристроїв).\n",
				"✅ [מצב לא מקוון] בוטלו ההרשאות של %d מכשירים מצומדים.\n",
				"✅ [Mod Luar Talian] Kebenaran untuk semua %d peranti yang dipadankan telah dibatalkan.\n",
				count,
			))
		}
		return 0
	}

	if rmErr := store.RemoveDevice(deviceID); rmErr != nil {
		if errors.Is(rmErr, auth.ErrDeviceNotFound) {
			if opts.JSON {
				return emitDevicesError(opts, deps, "clear", cliErrNotFound, fmt.Sprintf("device %q not found", deviceID), map[string]any{"device_id": deviceID})
			}
			_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
				"⚠️  [离线模式] 清除设备失败: %v\n",
				"⚠️  [離線模式] 清除裝置失敗: %v\n",
				"⚠️  [Offline Mode] Failed to revoke device: %v\n",
				"⚠️  [オフラインモード] デバイスの認可取り消しに失敗しました: %v\n",
				"⚠️  [Çevrimdışı Mod] Cihaz yetkisi iptal edilemedi: %v\n",
				"⚠️  [Chế độ ngoại tuyến] Thu hồi thiết bị thất bại: %v\n",
				"⚠️  [오프라인 모드] 기기 인증 해제 실패: %v\n",
				"⚠️  [Modo offline] Falha ao revogar dispositivo: %v\n",
				"⚠️  [Офлайн-режим] Не удалось отозвать доступ устройства: %v\n",
				"⚠️  [Modo sin conexión] No se pudo revocar el dispositivo: %v\n",
				"⚠️  [Offlinemodus] Gerät konnte nicht widerrufen werden: %v\n",
				"⚠️  [Mode hors ligne] Échec de la révocation de l'appareil : %v\n",
				"⚠️  [Mode Offline] Gagal mencabut perangkat: %v\n",
				"⚠️  [โหมดออฟไลน์] เพิกถอนอุปกรณ์ไม่สำเร็จ: %v\n",
				"⚠️  [Modalità offline] Revoca del dispositivo non riuscita: %v\n",
				"⚠️  [Tryb offline] Nie udało się cofnąć autoryzacji urządzenia: %v\n",
				"⚠️  [الوضع غير المتصل] فشل إلغاء تفويض الجهاز: %v\n",
				"⚠️  [Офлайн-режим] Не вдалося відкликати доступ пристрою: %v\n",
				"⚠️  [מצב לא מקוון] ביטול הרשאת המכשיר נכשל: %v\n",
				"⚠️  [Mod Luar Talian] Gagal membatalkan kebenaran peranti: %v\n",
				rmErr,
			))
			return 1
		}
		return emitDevicesError(opts, deps, "clear", cliErrInternalError, fmt.Sprintf("failed to revoke device %q: %v", deviceID, rmErr), map[string]any{"device_id": deviceID})
	}

	if opts.JSON {
		if err := writeCLIJSONOK(deps.stdout, "clear", cliClearData{
			Source:       "offline",
			All:          false,
			DeviceID:     deviceID,
			ClearedCount: 1,
		}); err != nil {
			return 1
		}
		return 0
	}

	_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
		"✅ [离线模式] 已成功清除设备 [%s] 的授权。\n",
		"✅ [離線模式] 已成功清除裝置 [%s] 的授權。\n",
		"✅ [Offline Mode] Successfully revoked authorization for device [%s].\n",
		"✅ [オフラインモード] デバイス [%s] の認可を取り消しました。\n",
		"✅ [Çevrimdışı Mod] [%s] cihazının yetkisi iptal edildi.\n",
		"✅ [Chế độ ngoại tuyến] Đã thu hồi ủy quyền của thiết bị [%s].\n",
		"✅ [오프라인 모드] 기기 [%s]의 인증을 해제했습니다.\n",
		"✅ [Modo offline] Autorização do dispositivo [%s] revogada com sucesso.\n",
		"✅ [Офлайн-режим] Доступ устройства [%s] успешно отозван.\n",
		"✅ [Modo sin conexión] Se revocó la autorización del dispositivo [%s].\n",
		"✅ [Offlinemodus] Berechtigung für Gerät [%s] erfolgreich widerrufen.\n",
		"✅ [Mode hors ligne] Autorisation révoquée pour l'appareil [%s].\n",
		"✅ [Mode Offline] Otorisasi untuk perangkat [%s] berhasil dicabut.\n",
		"✅ [โหมดออฟไลน์] เพิกถอนสิทธิ์อุปกรณ์ [%s] เรียบร้อยแล้ว\n",
		"✅ [Modalità offline] Autorizzazione revocata per il dispositivo [%s].\n",
		"✅ [Tryb offline] Cofnięto autoryzację urządzenia [%s].\n",
		"✅ [الوضع غير المتصل] تم إلغاء تفويض الجهاز [%s] بنجاح.\n",
		"✅ [Офлайн-режим] Доступ пристрою [%s] успішно відкликано.\n",
		"✅ [מצב לא מקוון] ההרשאה למכשיר [%s] בוטלה בהצלחה.\n",
		"✅ [Mod Luar Talian] Kebenaran untuk peranti [%s] berjaya dibatalkan.\n",
		deviceID,
	))
	return 0
}

func emitDevicesError(opts globalCLIOptions, deps devicesDeps, cmd, code, msg string, details map[string]any) int {
	if opts.JSON {
		_ = writeCLIJSONError(deps.stdout, cmd, code, msg, nil, details)
		return 1
	}
	_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
	return 1
}

func printDeviceTableTo(out io.Writer, devices []auth.PairedDevice, mode string) {
	_, _ = fmt.Fprintln(out, "========================================================================================================")
	if len(devices) == 0 {
		_, _ = fmt.Fprint(out, i18n.Sprintf20(
			"ℹ️  当前暂无已配对设备 (%s)\n",
			"ℹ️  目前尚無已配對裝置 (%s)\n",
			"ℹ️  No paired devices found (%s)\n",
			"ℹ️  ペアリング済みデバイスはありません (%s)\n",
			"ℹ️  Eşleştirilmiş cihaz bulunamadı (%s)\n",
			"ℹ️  Chưa có thiết bị nào được ghép nối (%s)\n",
			"ℹ️  페어링된 기기가 없습니다 (%s)\n",
			"ℹ️  Nenhum dispositivo pareado encontrado (%s)\n",
			"ℹ️  Сопряжённых устройств нет (%s)\n",
			"ℹ️  No se encontraron dispositivos vinculados (%s)\n",
			"ℹ️  Keine gekoppelten Geräte gefunden (%s)\n",
			"ℹ️  Aucun appareil appairé trouvé (%s)\n",
			"ℹ️  Tidak ada perangkat terpasang (%s)\n",
			"ℹ️  ไม่พบอุปกรณ์ที่จับคู่ไว้ (%s)\n",
			"ℹ️  Nessun dispositivo associato trovato (%s)\n",
			"ℹ️  Nie znaleziono sparowanych urządzeń (%s)\n",
			"ℹ️  لا توجد أجهزة مقترنة حالياً (%s)\n",
			"ℹ️  Сполучених пристроїв не знайдено (%s)\n",
			"ℹ️  לא נמצאו מכשירים מצומדים (%s)\n",
			"ℹ️  Tiada peranti yang dipadankan ditemui (%s)\n",
			mode,
		))
		_, _ = fmt.Fprintln(out, i18n.T20(
			"💡 提示: 执行 mgy pair 可生成配对二维码与扫码链接。",
			"💡 提示: 執行 mgy pair 可產生配對 QR Code 與掃碼連結。",
			"💡 Tip: Run 'mgy pair' to generate a pairing QR code and link.",
			"💡 ヒント: 'mgy pair' でペアリング QR コードとリンクを生成できます。",
			"💡 İpucu: Eşleştirme QR kodu ve bağlantısı oluşturmak için 'mgy pair' çalıştırın.",
			"💡 Mẹo: Chạy 'mgy pair' để tạo mã QR và liên kết ghép nối.",
			"💡 팁: 'mgy pair'를 실행해 페어링 QR 코드와 링크를 생성할 수 있습니다.",
			"💡 Dica: Execute 'mgy pair' para gerar um QR code e link de pareamento.",
			"💡 Совет: выполните 'mgy pair', чтобы создать QR-код и ссылку сопряжения.",
			"💡 Consejo: ejecuta 'mgy pair' para generar un código QR y enlace de vinculación.",
			"💡 Tipp: Führe 'mgy pair' aus, um einen Kopplungs-QR-Code und Link zu erzeugen.",
			"💡 Astuce : exécutez 'mgy pair' pour générer un QR code et un lien d'appairage.",
			"💡 Tip: Jalankan 'mgy pair' untuk membuat kode QR dan tautan pemasangan.",
			"💡 เคล็ดลับ: รัน 'mgy pair' เพื่อสร้างคิวอาร์โค้ดและลิงก์จับคู่",
			"💡 Suggerimento: esegui 'mgy pair' per generare un codice QR e un link di associazione.",
			"💡 Wskazówka: uruchom 'mgy pair', aby wygenerować kod QR i link parowania.",
			"💡 تلميح: نفّذ 'mgy pair' لإنشاء رمز QR ورابط للإقران.",
			"💡 Порада: виконайте 'mgy pair', щоб створити QR-код і посилання для сполучення.",
			"💡 טיפ: הרץ 'mgy pair' כדי ליצור קוד QR וקישור צימוד.",
			"💡 Tip: Jalankan 'mgy pair' untuk menjana kod QR dan pautan pemadanan.",
		))
		_, _ = fmt.Fprintln(out, "========================================================================================================")
		return
	}

	if i18n.IsPl() {
		_, _ = fmt.Fprintf(out, "📱 Sparowane urządzenia Multigravity (%d %s | %s)\n", len(devices), i18n.PluralPl(len(devices), "urządzenie", "urządzenia", "urządzeń"), mode)
	} else if i18n.IsAr() {
		_, _ = fmt.Fprintf(out, "📱 الأجهزة المقترنة في Multigravity (%s | %s)\n", i18n.PluralAr(len(devices), "0 أجهزة", "جهاز واحد", "جهازان", fmt.Sprintf("%d أجهزة", len(devices)), fmt.Sprintf("%d جهازاً", len(devices)), fmt.Sprintf("%d جهاز", len(devices))), mode)
	} else if i18n.IsUk() {
		_, _ = fmt.Fprintf(out, "📱 Сполучені пристрої Multigravity (%d %s | %s)\n", len(devices), i18n.PluralUk(len(devices), "пристрій", "пристрої", "пристроїв"), mode)
	} else if i18n.IsHe() {
		_, _ = fmt.Fprintf(out, "📱 מכשירים מצומדים ב-Multigravity (%s | %s)\n", i18n.PluralHe(len(devices), "מכשיר 1", "2 מכשירים", fmt.Sprintf("%d מכשירים", len(devices))), mode)
	} else {
		_, _ = fmt.Fprint(out, i18n.Sprintf20(
			"📱 Multigravity 已配对设备列表 (共 %d 台 | %s)\n",
			"📱 Multigravity 已配對裝置清單 (共 %d 台 | %s)\n",
			"📱 Multigravity Paired Devices (%d total | %s)\n",
			"📱 Multigravity ペアリング済みデバイス一覧 (計 %d 台 | %s)\n",
			"📱 Multigravity Eşleştirilmiş Cihazlar (Toplam %d | %s)\n",
			"📱 Thiết bị đã ghép nối Multigravity (Tổng %d | %s)\n",
			"📱 Multigravity 페어링된 기기 목록 (총 %d대 | %s)\n",
			"📱 Dispositivos pareados no Multigravity (Total: %d | %s)\n",
			"📱 Сопряжённые устройства Multigravity (всего %d | %s)\n",
			"📱 Dispositivos vinculados de Multigravity (total: %d | %s)\n",
			"📱 Gekoppelte Multigravity-Geräte (gesamt %d | %s)\n",
			"📱 Appareils appairés Multigravity (%d au total | %s)\n",
			"📱 Perangkat Terpasang Multigravity (total %d | %s)\n",
			"📱 อุปกรณ์ที่จับคู่กับ Multigravity (ทั้งหมด %d เครื่อง | %s)\n",
			"📱 Dispositivi associati a Multigravity (%d in totale | %s)\n",
			"📱 Sparowane urządzenia Multigravity (łącznie: %d | %s)\n",
			"📱 الأجهزة المقترنة في Multigravity (الإجمالي %d | %s)\n",
			"📱 Сполучені пристрої Multigravity (усього %d | %s)\n",
			"📱 מכשירים מצומדים ב-Multigravity (סה״כ %d | %s)\n",
			"📱 Peranti Dipadankan Multigravity (%d jumlah | %s)\n",
			len(devices), mode,
		))
	}
	_, _ = fmt.Fprintln(out, "========================================================================================================")

	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	_, _ = fmt.Fprintln(w, i18n.T20(
		"设备 ID\t设备名称\t平台\t首次配对时间\t最后活跃时间\t最后 IP",
		"裝置 ID\t裝置名稱\t平台\t首次配對時間\t最後活躍時間\t最後 IP",
		"DEVICE ID\tDEVICE NAME\tPLATFORM\tFIRST PAIRED\tLAST ACTIVE\tLAST IP",
		"デバイス ID\tデバイス名\tプラットフォーム\t初回ペアリング\t最終アクティブ\t最終 IP",
		"CİHAZ ID\tCİHAZ ADI\tPLATFORM\tİLK EŞLEŞTİRME\tSON AKTİF\tSON IP",
		"ID THIẾT BỊ\tTÊN THIẾT BỊ\tNỀN TẢNG\tGHÉP NỐI LẦN ĐẦU\tHOẠT ĐỘNG CUỐI\tIP CUỐI",
		"기기 ID\t기기 이름\t플랫폼\t최초 페어링\t최근 활동\t최근 IP",
		"ID DO DISPOSITIVO\tNOME\tPLATAFORMA\tPRIMEIRO PAREAMENTO\tÚLTIMA ATIVIDADE\tÚLTIMO IP",
		"ID УСТРОЙСТВА\tИМЯ\tПЛАТФОРМА\tПЕРВОЕ СОПРЯЖЕНИЕ\tПОСЛЕДНЯЯ АКТИВНОСТЬ\tПОСЛЕДНИЙ IP",
		"ID DE DISPOSITIVO\tNOMBRE\tPLATAFORMA\tPRIMERA VINCULACIÓN\tÚLTIMA ACTIVIDAD\tÚLTIMA IP",
		"GERÄTE-ID\tGERÄTENAME\tPLATTFORM\tERSTE KOPPLUNG\tZULETZT AKTIV\tLETZTE IP",
		"ID APPAREIL\tNOM APPAREIL\tPLATEFORME\tPREMIER APPAIRAGE\tDERNIÈRE ACTIVITÉ\tDERNIÈRE IP",
		"ID PERANGKAT\tNAMA PERANGKAT\tPLATFORM\tTERPASANG PERTAMA\tAKTIF TERAKHIR\tIP TERAKHIR",
		"รหัสอุปกรณ์\tชื่ออุปกรณ์\tแพลตฟอร์ม\tจับคู่ครั้งแรก\tใช้งานล่าสุด\tIP ล่าสุด",
		"ID DISPOSITIVO\tNOME DISPOSITIVO\tPIATTAFORMA\tPRIMA ASSOCIAZIONE\tULTIMA ATTIVITÀ\tULTIMO IP",
		"ID URZĄDZENIA\tNAZWA URZĄDZENIA\tPLATFORMA\tPIERWSZE PAROWANIE\tOSTATNIA AKTYWNOŚĆ\tOSTATNIE IP",
		"معرّف الجهاز\tاسم الجهاز\tالمنصة\tأول إقران\tآخر نشاط\tآخر IP",
		"ID ПРИСТРОЮ\tНАЗВА ПРИСТРОЮ\tПЛАТФОРМА\tПЕРШЕ СПОЛУЧЕННЯ\tОСТАННЯ АКТИВНІСТЬ\tОСТАННЯ IP",
		"מזהה מכשיר\tשם מכשיר\tפלטפורמה\tצימוד ראשון\tפעילות אחרונה\tIP אחרון",
		"ID PERANTI\tNAMA PERANTI\tPLATFORM\tPEMADANAN PERTAMA\tAKTIF TERAKHIR\tIP TERAKHIR",
	))
	_, _ = fmt.Fprintln(w, "-------\t-----------\t--------\t------------\t------------\t-------")
	for _, dev := range devices {
		created := "-"
		if !dev.CreatedAt.IsZero() {
			created = dev.CreatedAt.Format("2006-01-02 15:04:05")
		}
		lastSeen := "-"
		if !dev.LastSeenAt.IsZero() {
			lastSeen = dev.LastSeenAt.Format("2006-01-02 15:04:05")
		}
		lastIP := dev.LastSeenIP
		if lastIP == "" {
			lastIP = "-"
		}
		name := dev.DeviceName
		if name == "" {
			name = i18n.T20(
				"未知设备", "未知裝置", "Unknown Device", "不明なデバイス", "Bilinmeyen Cihaz",
				"Thiết bị không xác định", "알 수 없는 기기", "Dispositivo desconhecido", "Неизвестное устройство", "Dispositivo desconocido", "Unbekanntes Gerät",
				"Appareil inconnu", "Perangkat Tidak Dikenal", "อุปกรณ์ไม่ทราบชื่อ", "Dispositivo sconosciuto", "Nieznane urządzenie", "جهاز غير معروف",
				"Невідомий пристрій", "מכשיר לא ידוע", "Peranti Tidak Diketahui",
			)
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", dev.DeviceID, name, dev.Platform, created, lastSeen, lastIP)
	}
	_ = w.Flush()
	_, _ = fmt.Fprintln(out, "========================================================================================================")
	_, _ = fmt.Fprintln(out, i18n.T20(
		"💡 提示: 执行 mgy clear all 可清空所有设备授权；执行 mgy pair 可生成新配对二维码。",
		"💡 提示: 執行 mgy clear all 可清空所有裝置授權；執行 mgy pair 可產生新配對 QR Code。",
		"💡 Tip: Run 'mgy clear all' to revoke all device credentials; run 'mgy pair' to generate a new QR code.",
		"💡 ヒント: 'mgy clear all' で全端末の認可を取り消し、'mgy pair' で新しい QR コードを発行できます。",
		"💡 İpucu: Tüm cihaz yetkilerini iptal etmek için 'mgy clear all', yeni QR kod oluşturmak için 'mgy pair' çalıştırın.",
		"💡 Mẹo: Chạy 'mgy clear all' để thu hồi tất cả ủy quyền thiết bị; chạy 'mgy pair' để tạo mã QR mới.",
		"💡 팁: 'mgy clear all'로 모든 기기 인증을 해제하고, 'mgy pair'로 새 QR 코드를 생성할 수 있습니다.",
		"💡 Dica: Execute 'mgy clear all' para revogar todos os dispositivos; execute 'mgy pair' para gerar um novo QR code.",
		"💡 Совет: выполните 'mgy clear all', чтобы отозвать доступ всех устройств, или 'mgy pair' для нового QR-кода.",
		"💡 Consejo: ejecuta 'mgy clear all' para revocar todos los dispositivos; ejecuta 'mgy pair' para generar un nuevo código QR.",
		"💡 Tipp: Führe 'mgy clear all' aus, um alle Geräteberechtigungen zu widerrufen, oder 'mgy pair' für einen neuen QR-Code.",
		"💡 Astuce : exécutez 'mgy clear all' pour révoquer tous les appareils ; exécutez 'mgy pair' pour générer un nouveau QR code.",
		"💡 Tip: Jalankan 'mgy clear all' untuk mencabut semua kredensial perangkat; jalankan 'mgy pair' untuk membuat kode QR baru.",
		"💡 เคล็ดลับ: รัน 'mgy clear all' เพื่อเพิกถอนสิทธิ์อุปกรณ์ทั้งหมด หรือรัน 'mgy pair' เพื่อสร้างคิวอาร์โค้ดใหม่",
		"💡 Suggerimento: esegui 'mgy clear all' per revocare tutte le credenziali dei dispositivi; esegui 'mgy pair' per generare un nuovo codice QR.",
		"💡 Wskazówka: uruchom 'mgy clear all', aby cofnąć poświadczenia wszystkich urządzeń; uruchom 'mgy pair', aby wygenerować nowy kod QR.",
		"💡 تلميح: نفّذ 'mgy clear all' لإلغاء جميع تفويضات الأجهزة؛ ونفّذ 'mgy pair' لإنشاء رمز QR جديد.",
		"💡 Порада: виконайте 'mgy clear all', щоб відкликати доступ усіх пристроїв; виконайте 'mgy pair', щоб створити новий QR-код.",
		"💡 טיפ: הרץ 'mgy clear all' כדי לבטל את כל הרשאות המכשירים; הרץ 'mgy pair' כדי ליצור קוד QR חדש.",
		"💡 Tip: Jalankan 'mgy clear all' untuk membatalkan semua kelayakan peranti; jalankan 'mgy pair' untuk menjana kod QR baharu.",
	))
}
