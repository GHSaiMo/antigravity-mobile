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
	portFlag := fs.Int("port", portVal, i18n.Cat("gateway.devices_cli.gateway_port"))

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
					mode := i18n.Cat("gateway.devices_cli.online_mode_connected_to_running_gat")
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

	mode := i18n.Cat("gateway.devices_cli.offline_mode_direct_read_from_local")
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
				_, _ = fmt.Fprintln(deps.stdout, i18n.Cat("gateway.devices_cli.online_gateway_successfully_revoked"))
			} else {
				_, _ = fmt.Fprint(deps.stdout, i18n.CatKV("gateway.devices_cli.online_gateway_successfully_revoked_24c5a5", "p1", deviceID))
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
				_, _ = fmt.Fprint(deps.stdout, i18n.CatKV("gateway.devices_cli.offline_mode_revoked_authorizations", "p1", 0))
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
		_, _ = fmt.Fprint(deps.stderr, i18n.CatKV("gateway.devices_cli.failed_to_open_device_credentials_st", "p1", err))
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
			_, _ = fmt.Fprint(deps.stdout, i18n.CatKV("gateway.devices_cli.offline_mode_revoked_authorizations", "p1", count))
		}
		return 0
	}

	if rmErr := store.RemoveDevice(deviceID); rmErr != nil {
		if errors.Is(rmErr, auth.ErrDeviceNotFound) {
			if opts.JSON {
				return emitDevicesError(opts, deps, "clear", cliErrNotFound, fmt.Sprintf("device %q not found", deviceID), map[string]any{"device_id": deviceID})
			}
			_, _ = fmt.Fprint(deps.stdout, i18n.CatKV("gateway.devices_cli.offline_mode_failed_to_revoke_device", "p1", rmErr))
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

	_, _ = fmt.Fprint(deps.stdout, i18n.CatKV("gateway.devices_cli.offline_mode_successfully_revoked_au", "p1", deviceID))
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
		_, _ = fmt.Fprint(out, i18n.CatKV("gateway.devices_cli.no_paired_devices_found_p1", "p1", mode))
		_, _ = fmt.Fprintln(out, i18n.Cat("gateway.devices_cli.tip_run_mgy_pair_to_generate_a_pairi"))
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
		_, _ = fmt.Fprint(out, i18n.CatKV("gateway.devices_cli.multigravity_paired_devices_p1_total", "p1", len(devices), "p2", mode))
	}
	_, _ = fmt.Fprintln(out, "========================================================================================================")

	w := tabwriter.NewWriter(out, 0, 0, 3, ' ', 0)
	_, _ = fmt.Fprintln(w, i18n.Cat("gateway.devices_cli.device_id_device_name_platform_first"))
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
			name = i18n.Cat("gateway.devices_cli.unknown_device")
		}
		if dev.IssuedByDeviceID != "" {
			via := strings.TrimSpace(dev.IssuedByDeviceName)
			if via == "" {
				via = dev.IssuedByDeviceID
			}
			name = fmt.Sprintf("%s [via %s]", name, via)
		}
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", dev.DeviceID, name, dev.Platform, created, lastSeen, lastIP)
	}
	_ = w.Flush()
	_, _ = fmt.Fprintln(out, "========================================================================================================")
	_, _ = fmt.Fprintln(out, i18n.Cat("gateway.devices_cli.tip_run_mgy_clear_all_to_revoke_all"))
}
