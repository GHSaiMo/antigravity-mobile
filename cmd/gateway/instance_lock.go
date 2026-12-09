package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/e2ee"
)

const (
	instanceLockFilename    = "gateway.lock"
	runtimeMetadataFilename = "runtime.json"
	profilePortFilename     = "profile_port"
	runtimeMetadataSchema   = 1
)

// ErrInstanceAlreadyRunning indicates another mgy gateway instance holds the exclusive lock for the same data directory.
var ErrInstanceAlreadyRunning = errors.New("another multigravity gateway instance is already running for this data directory")

// gatewayRuntimeMetadata is the internal, strictly secret-free runtime discovery file stored at
// <data_dir>/runtime.json so `mgy status` and `mgy stop` can automatically discover the active
// loopback control address (including custom `-port` or `-host ::1` launches).
type gatewayRuntimeMetadata struct {
	SchemaVersion int    `json:"schema_version"`
	PID           int    `json:"pid"`
	Version       string `json:"version"`
	GatewayID     string `json:"gateway_id,omitempty"`
	Mode          string `json:"mode"`
	ListenHost    string `json:"listen_host"`
	ListenPort    int    `json:"listen_port"`
	ControlHost   string `json:"control_host"`
	ControlURL    string `json:"control_url"`
	DataDir       string `json:"data_dir"`
	StartedAt     string `json:"started_at"`
}

// instanceLock holds a non-inheritable exclusive OS file lock scoped to a single data directory.
type instanceLock struct {
	mu       sync.Mutex
	path     string
	released bool
	handle   osLockHandle
}

// sameFilePath compares two cleaned filesystem paths using OS case-sensitivity semantics.
func sameFilePath(a, b string) bool {
	ca := absCleanPath(a)
	cb := absCleanPath(b)
	if ca == "" || cb == "" {
		return false
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// acquireInstanceLock acquires a non-inheritable exclusive lock on <dataDir>/gateway.lock.
// Retries briefly (up to 150ms) so transient microsecond probes from concurrent `mgy status`
// commands never cause a false startup rejection, while a genuinely running gateway still
// fails fast with ErrInstanceAlreadyRunning.
func acquireInstanceLock(dataDir string) (*instanceLock, error) {
	dir := absCleanPath(dataDir)
	if dir == "" {
		return nil, fmt.Errorf("empty data directory for instance lock")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory %s: %w", dir, err)
	}
	lockPath := filepath.Join(dir, instanceLockFilename)
	const (
		maxAttempts = 10
		retryDelay  = 15 * time.Millisecond
	)
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		handle, err := lockFileNonInheritable(lockPath)
		if err == nil {
			return &instanceLock{
				path:   lockPath,
				handle: handle,
			}, nil
		}
		lastErr = err
		if !errors.Is(err, ErrInstanceAlreadyRunning) {
			return nil, err
		}
		if attempt+1 < maxAttempts {
			time.Sleep(retryDelay)
		}
	}
	return nil, lastErr
}

// probeInstanceLockHeld checks without blocking whether <dataDir>/gateway.lock exists and is
// currently held by a running gateway process. Uses a non-blocking shared probe lock that is
// released immediately and never creates a new lock file on disk.
func probeInstanceLockHeld(dataDir string) (held bool, exists bool) {
	dir := absCleanPath(dataDir)
	if dir == "" {
		return false, false
	}
	lockPath := filepath.Join(dir, instanceLockFilename)
	if _, err := os.Stat(lockPath); err != nil {
		return false, false
	}
	h, err := probeSharedLockNonInheritable(lockPath)
	if err != nil {
		if errors.Is(err, ErrInstanceAlreadyRunning) {
			return true, true
		}
		return false, true
	}
	_ = unlockFileHandle(h)
	return false, true
}

// Release unlocks and closes the underlying OS file handle. Safe to call multiple times
// and runs via the outermost defer in runGatewayServerOnce (after data-store close defers
// and before performSelfRestart).
func (l *instanceLock) Release() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released {
		return nil
	}
	l.released = true
	return unlockFileHandle(l.handle)
}

func runtimeMetadataPath(dataDir string) string {
	dir := absCleanPath(dataDir)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, runtimeMetadataFilename)
}

// readPersistedProfilePort returns the previously persisted auto-selected port for a profile
// data directory (<dataDir>/profile_port), or 0 when absent or invalid.
func readPersistedProfilePort(dataDir string) int {
	dir := absCleanPath(dataDir)
	if dir == "" {
		return 0
	}
	raw, err := os.ReadFile(filepath.Join(dir, profilePortFilename))
	if err != nil {
		return 0
	}
	p, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || p < 1 || p > 65535 {
		return 0
	}
	return p
}

// writePersistedProfilePort atomically persists the chosen auto-selected port for a profile
// so mobile LAN endpoints remain stable across restarts.
func writePersistedProfilePort(dataDir string, port int) error {
	dir := absCleanPath(dataDir)
	if dir == "" || port < 1 || port > 65535 {
		return fmt.Errorf("invalid profile port persistence target")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	target := filepath.Join(dir, profilePortFilename)
	tmp := fmt.Sprintf("%s.tmp.%d", target, os.Getpid())
	if err := os.WriteFile(tmp, []byte(strconv.Itoa(port)+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// readLocalGatewayIDReadOnly reads the stable non-secret gateway_id for dataDir without
// creating or mutating any file on disk.
func readLocalGatewayIDReadOnly(dataDir string) string {
	dir := absCleanPath(dataDir)
	if dir == "" {
		return ""
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "e2ee_identity.json")); err == nil && len(raw) > 0 {
		var saved struct {
			PublicB64 string `json:"public_b64"`
		}
		if json.Unmarshal(raw, &saved) == nil {
			if id := e2ee.GatewayIDFromPubKeyB64(saved.PublicB64); id != "" {
				return id
			}
		}
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "gateway_id")); err == nil {
		if id := strings.TrimSpace(string(raw)); strings.HasPrefix(id, "gw_") && len(id) >= 8 {
			return id
		}
	}
	return ""
}

// resolveRuntimeControlHost determines the reachable loopback address from the actually bound
// net.Addr (falling back to listenHost when boundAddr is nil, e.g. in unit tests).
//   - Wildcard binds (0.0.0.0 / ::) -> "127.0.0.1" (or "[::1]" for IPv6-only "::")
//   - Explicit loopback binds (including hostnames like "localhost" resolved by net.Listen) -> actual bound loopback IP
//   - Specific non-loopback interface binds (e.g. "192.168.1.50") -> "" (honestly reports no loopback control endpoint)
func resolveRuntimeControlHost(listenHost string, boundAddr net.Addr, ipv6Active bool) string {
	if boundAddr != nil {
		var ip net.IP
		switch a := boundAddr.(type) {
		case *net.TCPAddr:
			ip = a.IP
		default:
			host, _, err := net.SplitHostPort(boundAddr.String())
			if err == nil {
				ip = net.ParseIP(strings.Trim(host, "[]"))
			}
		}
		if ip != nil {
			if ip.IsUnspecified() {
				// Dual-stack wildcard "::" accepts IPv4 loopback on Linux/macOS/Windows; if explicitly
				// bound to "::" on an IPv6-only socket, callers also probe [::1] fallback.
				if ip.To4() == nil && strings.Trim(strings.TrimSpace(listenHost), "[]") == "::" && ipv6Active {
					return "[::1]"
				}
				return "127.0.0.1"
			}
			if ip.IsLoopback() {
				if ip.To4() == nil {
					return "[" + ip.String() + "]"
				}
				return ip.String()
			}
			// Bound strictly to a specific non-loopback interface IP.
			return ""
		}
	}

	clean := strings.Trim(strings.TrimSpace(listenHost), "[]")
	switch strings.ToLower(clean) {
	case "", "0.0.0.0", "localhost":
		return "127.0.0.1"
	case "::":
		if ipv6Active {
			return "[::1]"
		}
		return "127.0.0.1"
	}
	if ip := net.ParseIP(clean); ip != nil && ip.IsLoopback() {
		if ip.To4() == nil {
			return "[" + ip.String() + "]"
		}
		return ip.String()
	}
	return ""
}

func buildGatewayRuntimeMetadata(dataDir, gatewayID, mode, listenHost string, listenPort int, boundAddr net.Addr, ipv6Active bool, now time.Time) gatewayRuntimeMetadata {
	ctrlHost := resolveRuntimeControlHost(listenHost, boundAddr, ipv6Active)
	ctrlURL := ""
	if ctrlHost != "" {
		ctrlURL = formatLoopbackProbeURL(ctrlHost, listenPort)
	}
	return gatewayRuntimeMetadata{
		SchemaVersion: runtimeMetadataSchema,
		PID:           os.Getpid(),
		Version:       Version,
		GatewayID:     strings.TrimSpace(gatewayID),
		Mode:          mode,
		ListenHost:    strings.TrimSpace(listenHost),
		ListenPort:    listenPort,
		ControlHost:   ctrlHost,
		ControlURL:    ctrlURL,
		DataDir:       absCleanPath(dataDir),
		StartedAt:     now.UTC().Format(time.RFC3339),
	}
}

// writeRuntimeMetadata atomically persists <dataDir>/runtime.json with 0600 permissions.
func writeRuntimeMetadata(dataDir string, meta gatewayRuntimeMetadata) error {
	dir := absCleanPath(dataDir)
	if dir == "" {
		return fmt.Errorf("empty data directory for runtime metadata")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')

	target := filepath.Join(dir, runtimeMetadataFilename)
	f, err := os.CreateTemp(dir, "."+runtimeMetadataFilename+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// removeRuntimeMetadataIfOwned removes <dataDir>/runtime.json only when its PID matches expectedPID,
// preventing a shutting-down process from clobbering a newer instance's metadata.
func removeRuntimeMetadataIfOwned(dataDir string, expectedPID int) {
	path := runtimeMetadataPath(dataDir)
	if path == "" {
		return
	}
	if expectedPID > 0 {
		if existing, ok := readRuntimeMetadata(dataDir); ok && existing.PID > 0 && existing.PID != expectedPID {
			return
		}
	}
	_ = os.Remove(path)
}

// readRuntimeMetadata reads and validates <dataDir>/runtime.json.
// Enforces loopback-only ControlHost (when non-empty) and valid TCP port range (1..65535) to prevent
// tampered files from redirecting CLI probes or admin_token requests off-machine.
func readRuntimeMetadata(dataDir string) (*gatewayRuntimeMetadata, bool) {
	path := runtimeMetadataPath(dataDir)
	if path == "" {
		return nil, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 || len(raw) > 64*1024 {
		return nil, false
	}
	var meta gatewayRuntimeMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, false
	}
	if meta.ListenPort < 1 || meta.ListenPort > 65535 {
		return nil, false
	}
	cleanHost := strings.Trim(strings.TrimSpace(meta.ControlHost), "[]")
	if cleanHost == "" {
		meta.ControlHost = ""
		meta.ControlURL = ""
		return &meta, true
	}
	ip := net.ParseIP(cleanHost)
	if ip == nil || !ip.IsLoopback() {
		return nil, false
	}
	if ip.To4() == nil {
		meta.ControlHost = "[" + ip.String() + "]"
	} else {
		meta.ControlHost = ip.String()
	}
	meta.ControlURL = formatLoopbackProbeURL(meta.ControlHost, meta.ListenPort)
	return &meta, true
}

func formatRunningInstanceDetail(dataDir string) string {
	meta, ok := readRuntimeMetadata(dataDir)
	if !ok {
		return ""
	}
	parts := make([]string, 0, 2)
	if meta.PID > 0 {
		parts = append(parts, "pid="+strconv.Itoa(meta.PID))
	}
	if meta.ListenPort > 0 {
		parts = append(parts, "port="+strconv.Itoa(meta.ListenPort))
	}
	return strings.Join(parts, ", ")
}

type loopbackProbeTarget struct {
	Host        string
	Port        int
	FromRuntime bool
}

// buildLocalProbeTargets orders candidate loopback probe targets:
//   - If portExplicit is true, only probes the requested port (with [::1] fallback for default 127.0.0.1).
//   - Otherwise, prioritizes validated <dataDir>/runtime.json (when it has a loopback ControlHost),
//     then optionally falls back to the configured default (controlHost, defaultPort) when allowFallback is true.
func buildLocalProbeTargets(controlHost string, port int, portExplicit bool, meta *gatewayRuntimeMetadata, allowFallback bool) []loopbackProbeTarget {
	targets := make([]loopbackProbeTarget, 0, 4)
	seen := make(map[string]struct{}, 4)
	add := func(h string, p int, fromRuntime bool) {
		if p < 1 || p > 65535 {
			return
		}
		clean := strings.Trim(strings.TrimSpace(h), "[]")
		if clean == "" {
			clean = "127.0.0.1"
		}
		display := clean
		if ip := net.ParseIP(clean); ip != nil && ip.To4() == nil {
			display = "[" + ip.String() + "]"
		}
		key := display + ":" + strconv.Itoa(p)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		targets = append(targets, loopbackProbeTarget{Host: display, Port: p, FromRuntime: fromRuntime})
	}

	if !portExplicit && meta != nil && meta.ListenPort >= 1 && meta.ListenPort <= 65535 && strings.TrimSpace(meta.ControlHost) != "" {
		add(meta.ControlHost, meta.ListenPort, true)
		if strings.Trim(strings.TrimSpace(meta.ControlHost), "[]") == "127.0.0.1" {
			add("[::1]", meta.ListenPort, true)
		}
	}

	if portExplicit || allowFallback {
		add(controlHost, port, false)
		if strings.Trim(strings.TrimSpace(controlHost), "[]") == "127.0.0.1" {
			add("[::1]", port, false)
		}
	}
	return targets
}
