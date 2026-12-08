package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	instanceLockFilename    = "gateway.lock"
	runtimeMetadataFilename = "runtime.json"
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

// acquireInstanceLock acquires a non-inheritable exclusive lock on <dataDir>/gateway.lock.
// If another gateway process already owns the lock, ErrInstanceAlreadyRunning is returned immediately.
func acquireInstanceLock(dataDir string) (*instanceLock, error) {
	dir := absCleanPath(dataDir)
	if dir == "" {
		return nil, fmt.Errorf("empty data directory for instance lock")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory %s: %w", dir, err)
	}
	lockPath := filepath.Join(dir, instanceLockFilename)
	handle, err := lockFileNonInheritable(lockPath)
	if err != nil {
		return nil, err
	}
	return &instanceLock{
		path:   lockPath,
		handle: handle,
	}, nil
}

// Release unlocks and closes the underlying OS file handle. Safe to call multiple times
// and must be called before performSelfRestart / syscall.Exec.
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

// resolveRuntimeControlHost determines the loopback address that local CLI subcommands should use
// to reach a gateway bound to listenHost (with optional IPv6 dual-stack).
func resolveRuntimeControlHost(listenHost string, ipv6Active bool) string {
	clean := strings.Trim(strings.TrimSpace(listenHost), "[]")
	if ip := net.ParseIP(clean); ip != nil && ip.IsLoopback() {
		if ip.To4() == nil {
			return "[" + ip.String() + "]"
		}
		return ip.String()
	}
	// Explicit non-loopback IPv6 literal (not wildcard "::") has no IPv4 loopback binding.
	if clean != "" && clean != "::" {
		if ip := net.ParseIP(clean); ip != nil && ip.To4() == nil && ipv6Active {
			return "[::1]"
		}
	}
	return "127.0.0.1"
}

func buildGatewayRuntimeMetadata(dataDir, mode, listenHost string, listenPort int, ipv6Active bool, now time.Time) gatewayRuntimeMetadata {
	ctrlHost := resolveRuntimeControlHost(listenHost, ipv6Active)
	return gatewayRuntimeMetadata{
		SchemaVersion: runtimeMetadataSchema,
		PID:           os.Getpid(),
		Version:       Version,
		Mode:          mode,
		ListenHost:    strings.TrimSpace(listenHost),
		ListenPort:    listenPort,
		ControlHost:   ctrlHost,
		ControlURL:    formatLoopbackProbeURL(ctrlHost, listenPort),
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
// Enforces loopback-only ControlHost and valid TCP port range (1..65535) to prevent tampered files
// from redirecting CLI probes or admin_token requests off-machine.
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
		cleanHost = "127.0.0.1"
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
	Host string
	Port int
}

// buildLocalProbeTargets orders candidate loopback probe targets:
//   - If portExplicit is true, only probes the requested port (with [::1] fallback for default 127.0.0.1).
//   - Otherwise, prioritizes validated <dataDir>/runtime.json (when present), then falls back to the
//     configured default (controlHost, defaultPort) so stale runtime.json files after SIGKILL never
//     blind CLI discovery.
func buildLocalProbeTargets(controlHost string, port int, portExplicit bool, meta *gatewayRuntimeMetadata) []loopbackProbeTarget {
	targets := make([]loopbackProbeTarget, 0, 4)
	seen := make(map[string]struct{}, 4)
	add := func(h string, p int) {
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
		targets = append(targets, loopbackProbeTarget{Host: display, Port: p})
	}

	if !portExplicit && meta != nil && meta.ListenPort >= 1 && meta.ListenPort <= 65535 {
		add(meta.ControlHost, meta.ListenPort)
		if strings.Trim(strings.TrimSpace(meta.ControlHost), "[]") == "127.0.0.1" {
			add("[::1]", meta.ListenPort)
		}
	}

	add(controlHost, port)
	if strings.Trim(strings.TrimSpace(controlHost), "[]") == "127.0.0.1" {
		add("[::1]", port)
	}
	return targets
}
