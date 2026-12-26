package cockpit

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

var (
	portCacheMutex     sync.RWMutex
	cachedReportPort   int
	cachedReportExpiry time.Time
	cachedWsPort       int
	cachedWsExpiry     time.Time

	// portCacheTTL is how long an auto-detected port remains valid before re-verifying.
	portCacheTTL = 5 * time.Minute

	// listenPortRegex matches TCP listening port numbers from lsof / netstat output.
	listenPortRegex = regexp.MustCompile(`(?i):([0-9]{4,5})\s+.*(?:LISTEN|LISTENING)`)
)

// InvalidatePortCache clears the in-memory cached active ports.
func InvalidatePortCache() {
	portCacheMutex.Lock()
	defer portCacheMutex.Unlock()
	cachedReportPort = 0
	cachedReportExpiry = time.Time{}
	cachedWsPort = 0
	cachedWsExpiry = time.Time{}
	invalidateCockpitConfigCache()
}

// VerifyReportPort tests whether a given TCP port responds to Cockpit's /report HTTP query.
// SEC (MED-08): Probes without sending the secret report token so blind port scans never leak credentials
// to arbitrary local listeners, and requires a Cockpit signature when HTTP 200 is returned.
func VerifyReportPort(port int, _ string, timeout time.Duration) bool {
	ok, _ := verifyReportPortDetailed(port, timeout)
	return ok
}

func verifyReportPortDetailed(port int, timeout time.Duration) (ok bool, hasSignature bool) {
	if port <= 0 {
		return false, false
	}
	if !IsCockpitListening(port, timeout) {
		return false, false
	}

	reqURL := fmt.Sprintf("http://127.0.0.1:%d/report?format=yaml", port)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return false, false
	}

	resp, err := cockpitLoopbackHTTPClient.Do(req)
	if err != nil {
		return false, false
	}
	defer resp.Body.Close()

	// Cockpit Tools responds with 401 Unauthorized when token is omitted/invalid
	if resp.StatusCode == http.StatusUnauthorized {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		return true, false
	}

	buf, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	content := string(buf)
	hasSig := strings.Contains(content, "service:") || strings.Contains(content, "metric:") || strings.Contains(content, "Cockpit")
	if resp.StatusCode == http.StatusOK && hasSig {
		return true, true
	}
	return false, false
}

// VerifyWsPort tests whether a given TCP port accepts WebSocket connections.
func VerifyWsPort(port int, timeout time.Duration) bool {
	if port <= 0 {
		return false
	}
	if !IsCockpitListening(port, timeout) {
		return false
	}

	wsURL := url.URL{Scheme: "ws", Host: fmt.Sprintf("127.0.0.1:%d", port), Path: "/"}
	dialer := websocket.Dialer{HandshakeTimeout: timeout}
	conn, resp, err := dialer.Dial(wsURL.String(), nil)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return false
	}
	_ = conn.Close()
	return true
}

// parseWindowsNetstatListeningPortsForPID parses `netstat -ano` output and returns
// unique TCP listening ports strictly owned by pid (exact field match on column 5).
func parseWindowsNetstatListeningPortsForPID(netstatOutput string, pid int) []int {
	if pid <= 0 {
		return nil
	}
	pidStr := strconv.Itoa(pid)
	var ports []int
	seen := make(map[int]bool)
	for _, line := range strings.Split(netstatOutput, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.EqualFold(fields[0], "TCP") || !strings.EqualFold(fields[3], "LISTENING") || fields[4] != pidStr {
			continue
		}
		localAddr := fields[1]
		idx := strings.LastIndex(localAddr, ":")
		if idx == -1 {
			continue
		}
		if p, convErr := strconv.Atoi(localAddr[idx+1:]); convErr == nil && p > 0 && p <= 65535 && !seen[p] {
			seen[p] = true
			ports = append(ports, p)
		}
	}
	return ports
}

// GetListeningPortsForPID extracts all TCP listening ports for a given process PID.
func GetListeningPortsForPID(pid int) []int {
	if pid <= 0 {
		return nil
	}

	if runtime.GOOS == "windows" {
		out, runErr := runCmdTimeout(5*time.Second, "netstat", "-ano")
		if runErr != nil || len(out) == 0 {
			return nil
		}
		return parseWindowsNetstatListeningPortsForPID(string(out), pid)
	}

	// macOS / Linux: use lsof
	output, err := runCmdTimeout(5*time.Second, "lsof", "-nP", "-a", "-iTCP", "-sTCP:LISTEN", "-p", strconv.Itoa(pid))
	if err != nil || len(output) == 0 {
		return nil
	}

	matches := listenPortRegex.FindAllStringSubmatch(string(output), -1)
	if len(matches) == 0 {
		return nil
	}

	var ports []int
	seen := make(map[int]bool)
	for _, m := range matches {
		if len(m) > 1 {
			if p, convErr := strconv.Atoi(m[1]); convErr == nil && p > 0 && !seen[p] {
				seen[p] = true
				ports = append(ports, p)
			}
		}
	}
	return ports
}

func isWindowsDrivePrefix(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	isLetter := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
	return isLetter && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

func hasWindowsSecondaryArg(prefix string) bool {
	if strings.Contains(prefix, "\t") ||
		strings.Contains(prefix, " /") ||
		strings.Contains(prefix, " -") ||
		strings.Contains(prefix, ` \\`) {
		return true
	}
	for i := 0; i+3 < len(prefix); i++ {
		if prefix[i] == ' ' && isWindowsDrivePrefix(prefix[i+1:]) {
			return true
		}
	}
	return false
}

func extractCommandExecutable(cmdline string) string {
	trimmed := strings.TrimSpace(cmdline)
	if trimmed == "" {
		return ""
	}
	if trimmed[0] == '"' || trimmed[0] == '\'' {
		quote := trimmed[0]
		if end := strings.IndexByte(trimmed[1:], quote); end >= 0 {
			return trimmed[1 : 1+end]
		}
		return trimmed[1:]
	}
	lower := strings.ToLower(trimmed)
	if idx := strings.Index(lower, ".app/contents/macos/"); idx > 0 {
		prefix := trimmed[:idx]
		// Only accept absolute macOS bundle paths whose parent directory contains no whitespace
		// (rejects spoofed arguments such as "python3 Applications/Cockpit Tools.app/..." or
		// "/usr/bin/vim Cockpit Tools.app/...").
		if strings.HasPrefix(trimmed, "/") {
			if lastSlash := strings.LastIndexByte(prefix, '/'); lastSlash >= 0 {
				parentDir := prefix[:lastSlash]
				bundleName := prefix[lastSlash+1:]
				parentClean := !strings.ContainsAny(parentDir, " \t")
				bundleOK := !strings.ContainsAny(bundleName, " \t") || strings.EqualFold(bundleName, "cockpit tools")
				if parentClean && bundleOK {
					restStart := idx + len(".app/contents/macos/")
					rest := trimmed[restStart:]
					if sp := strings.IndexAny(rest, " \t"); sp >= 0 {
						return trimmed[:restStart+sp]
					}
					return trimmed
				}
			}
		}
	}
	if idx := strings.Index(lower, ".exe"); idx > 0 {
		end := idx + len(".exe")
		if end == len(trimmed) || trimmed[end] == ' ' || trimmed[end] == '\t' {
			prefix := trimmed[:idx]
			if !strings.ContainsAny(prefix, " \t") {
				return trimmed[:end]
			}
			// Allow spaces inside an unquoted Windows executable path only when the command
			// begins with a drive letter or UNC root and contains no secondary path/flag arguments.
			if (isWindowsDrivePrefix(trimmed) || strings.HasPrefix(trimmed, `\\`)) && !hasWindowsSecondaryArg(prefix) {
				return trimmed[:end]
			}
		}
	}
	if fields := strings.Fields(trimmed); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

func isCockpitCommandLine(cmdline string) bool {
	lower := strings.ToLower(strings.TrimSpace(cmdline))
	if lower == "" || strings.Contains(lower, "<defunct>") {
		return false
	}
	exe := extractCommandExecutable(cmdline)
	if exe == "" {
		return false
	}
	exeNorm := strings.ReplaceAll(exe, `\`, "/")
	exeLower := strings.ToLower(exeNorm)
	base := strings.ToLower(filepath.Base(exeNorm))
	if base == "cockpit-tools" || base == "cockpit-tools.exe" {
		return true
	}
	return strings.Contains(exeLower, "/cockpit tools.app/contents/macos/") && base != "" && base != "." && base != "/"
}

// parseWindowsTasklistCockpitPIDs parses `tasklist /fo csv /nh` output and extracts PIDs
// whose exact executable image name is "cockpit-tools.exe" (case-insensitive).
func parseWindowsTasklistCockpitPIDs(csvOut []byte) []int {
	if len(csvOut) == 0 {
		return nil
	}
	r := csv.NewReader(bytes.NewReader(csvOut))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil
	}
	var pids []int
	seen := make(map[int]bool)
	for _, rec := range rows {
		if len(rec) < 2 {
			continue
		}
		img := strings.TrimSpace(rec[0])
		if !strings.EqualFold(img, "cockpit-tools.exe") {
			continue
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(rec[1]))
		if convErr != nil || pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		pids = append(pids, pid)
	}
	return pids
}

func isTrustedCockpitPID(pid int) bool {
	if pid <= 0 {
		return false
	}
	if testing.Testing() && pid == os.Getpid() {
		return true
	}
	if runtime.GOOS == "windows" {
		out, err := runCmdTimeout(3*time.Second, "tasklist", "/fi", fmt.Sprintf("PID eq %d", pid), "/fo", "csv", "/nh")
		if err != nil {
			return false
		}
		for _, matchedPID := range parseWindowsTasklistCockpitPIDs(out) {
			if matchedPID == pid {
				return true
			}
		}
		return false
	}
	args := []string{"-ww", "-p", strconv.Itoa(pid), "-o", "uid=,command="}
	out, err := runCmdTimeout(3*time.Second, "ps", args...)
	if err != nil {
		return false
	}
	line := strings.TrimSpace(string(out))
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return false
	}
	if uid, convErr := strconv.Atoi(fields[0]); convErr == nil && os.Getuid() >= 0 && uid != os.Getuid() {
		return false
	}
	cmdPart := strings.TrimSpace(line[len(fields[0]):])
	return isCockpitCommandLine(cmdPart)
}

var findCockpitPIDsFn = findCockpitPIDsImpl

// FindCockpitPIDs locates running Cockpit Tools PIDs owned by the current user.
func FindCockpitPIDs() []int {
	return findCockpitPIDsFn()
}

func findCockpitPIDsImpl() []int {
	var pids []int
	seen := make(map[int]bool)

	// Source 1: server.json (verified alive and owned by current user / Cockpit binary)
	if serverInfo, err := ReadRawCockpitServerInfo(); err == nil && serverInfo.PID > 0 {
		if isTrustedCockpitPID(serverInfo.PID) {
			seen[serverInfo.PID] = true
			pids = append(pids, serverInfo.PID)
		}
	}

	// Source 2: OS-scoped process table scan
	if runtime.GOOS == "windows" {
		if out, err := runCmdTimeout(3*time.Second, "tasklist", "/fi", "IMAGENAME eq cockpit-tools.exe", "/fo", "csv", "/nh"); err == nil {
			for _, p := range parseWindowsTasklistCockpitPIDs(out) {
				if p > 0 && !seen[p] {
					seen[p] = true
					pids = append(pids, p)
				}
			}
		}
	} else {
		var out []byte
		var err error
		if uid := os.Getuid(); uid >= 0 {
			out, err = runCmdTimeout(3*time.Second, "ps", "-ww", "-u", strconv.Itoa(uid), "-o", "pid=,command=")
		} else {
			out, err = runCmdTimeout(3*time.Second, "ps", "-ww", "-eo", "pid=,command=")
		}
		if err == nil {
			for _, rawLine := range strings.Split(string(out), "\n") {
				line := strings.TrimSpace(rawLine)
				fields := strings.Fields(line)
				if len(fields) < 2 {
					continue
				}
				p, convErr := strconv.Atoi(fields[0])
				if convErr != nil || p <= 0 || seen[p] {
					continue
				}
				cmdPart := strings.TrimSpace(line[len(fields[0]):])
				if isCockpitCommandLine(cmdPart) {
					seen[p] = true
					pids = append(pids, p)
				}
			}
		}
	}

	return pids
}

var checkPortOwnerFn = isCandidatePortOwnedByTrustedProcess

// isCandidatePortOwnedByTrustedProcess verifies that a port belongs to a verified
// Cockpit Tools process (in unit tests, in-process httptest listeners owned by os.Getpid() are also permitted).
func isCandidatePortOwnedByTrustedProcess(port int, trustedPIDs []int) bool {
	if port <= 0 {
		return false
	}
	trustedSet := make(map[int]bool, len(trustedPIDs)+1)
	if testing.Testing() {
		trustedSet[os.Getpid()] = true
		if runtime.GOOS == "windows" {
			for _, lp := range GetListeningPortsForPID(os.Getpid()) {
				if lp == port {
					return true
				}
			}
		}
	}
	for _, p := range trustedPIDs {
		trustedSet[p] = true
		for _, lp := range GetListeningPortsForPID(p) {
			if lp == port {
				return true
			}
		}
	}
	if runtime.GOOS == "windows" {
		return false
	}
	out, err := runCmdTimeout(3*time.Second, "lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-Fp")
	if err != nil || len(out) == 0 {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "p") {
			if pid, convErr := strconv.Atoi(line[1:]); convErr == nil && (trustedSet[pid] || isTrustedCockpitPID(pid)) {
				return true
			}
		}
	}
	return false
}

// candidateReportPorts constructs an ordered list of candidate ports to probe for Cockpit Report.
func candidateReportPorts(configuredPort int) []int {
	var candidates []int
	seen := make(map[int]bool)

	add := func(p int) {
		if p > 0 && !seen[p] {
			seen[p] = true
			candidates = append(candidates, p)
		}
	}

	// 1. Configured port
	add(configuredPort)

	// 2. Standard defaults
	add(18081)

	// 3. Sequential fallback ports if 18081 was in use
	for p := 18082; p <= 18086; p++ {
		add(p)
	}

	// 4. WebSocket ports in case user flipped them
	add(19528)
	add(19529)

	return candidates
}

// candidateWsPorts constructs an ordered list of candidate ports to probe for Cockpit WebSocket API.
func candidateWsPorts(configuredWsPort, serverJsonWsPort int) []int {
	var candidates []int
	seen := make(map[int]bool)

	add := func(p int) {
		if p > 0 && !seen[p] {
			seen[p] = true
			candidates = append(candidates, p)
		}
	}

	add(serverJsonWsPort)
	add(configuredWsPort)
	add(19528)
	add(18081)
	add(19529)
	add(19530)

	return candidates
}

// ResolveActiveReportPort detects the actual listening ReportPort for Cockpit Tools.
// It checks cache -> configuredPort -> OS-level process listening ports -> verified candidate port pool,
// using tokenless pre-probing and PID ownership verification to prevent token leakage.
func ResolveActiveReportPort(token string, configuredPort int) (int, error) {
	now := time.Now()

	// 1. Check in-memory cache
	portCacheMutex.RLock()
	cached := cachedReportPort
	expiry := cachedReportExpiry
	portCacheMutex.RUnlock()

	// 1. Check in-memory cache (still requires Cockpit signature or verified PID ownership)
	pids := FindCockpitPIDs()
	if cached > 0 && now.Before(expiry) {
		if checkPortOwnerFn(cached, pids) && VerifyReportPort(cached, token, 300*time.Millisecond) {
			return cached, nil
		}
	}

	// 2. Check configured port directly only when owned by a trusted Cockpit process
	// (prevents unprivileged local listeners from spoofing Cockpit signatures to steal ReportToken).
	if configuredPort > 0 && checkPortOwnerFn(configuredPort, pids) {
		if ok, _ := verifyReportPortDetailed(configuredPort, 400*time.Millisecond); ok {
			updateReportCache(configuredPort)
			return configuredPort, nil
		}
	}

	// 3. Process-level discovery: inspect ports listening by verified cockpit-tools PIDs
	for _, pid := range pids {
		ports := GetListeningPortsForPID(pid)
		for _, port := range ports {
			if VerifyReportPort(port, token, 400*time.Millisecond) {
				slog.Info(fmt.Sprintf("[Cockpit] 🎯 Auto-detected active Report port via process (PID %d): %d (configured was %d)", pid, port, configuredPort))
				updateReportCache(port)
				return port, nil
			}
		}
	}

	// 4. Scan candidate ports only when verified to belong to a trusted Cockpit process
	if len(pids) > 0 {
		candidates := candidateReportPorts(configuredPort)
		for _, port := range candidates {
			if port == configuredPort {
				continue
			}
			if !checkPortOwnerFn(port, pids) {
				continue
			}
			if VerifyReportPort(port, token, 250*time.Millisecond) {
				slog.Info(fmt.Sprintf("[Cockpit] 🎯 Auto-detected active Report port via verified candidate scan: %d (configured was %d)", port, configuredPort))
				updateReportCache(port)
				return port, nil
			}
		}
	}

	return 0, fmt.Errorf("cockpit report service not found on configured port %d or any verified candidate ports", configuredPort)
}

// ResolveActiveWsPort detects the actual listening WebSocket port for Cockpit Tools.
func ResolveActiveWsPort() (int, string, error) {
	now := time.Now()

	// 1. Check in-memory cache
	portCacheMutex.RLock()
	cached := cachedWsPort
	expiry := cachedWsExpiry
	portCacheMutex.RUnlock()

	serverInfo, serverErr := ReadRawCockpitServerInfo()
	authToken := ""
	serverJsonPort := 0
	if serverErr == nil && serverInfo != nil {
		authToken = serverInfo.AuthToken
		serverJsonPort = serverInfo.WsPort
	}

	pids := FindCockpitPIDs()
	if cached > 0 && now.Before(expiry) {
		if checkPortOwnerFn(cached, pids) && VerifyWsPort(cached, 300*time.Millisecond) {
			return cached, authToken, nil
		}
	}

	// 2. Check server.json port (requires verified PID ownership so stale server.json never leaks AuthToken)
	if serverJsonPort > 0 && checkPortOwnerFn(serverJsonPort, pids) && VerifyWsPort(serverJsonPort, 400*time.Millisecond) {
		updateWsCache(serverJsonPort)
		return serverJsonPort, authToken, nil
	}

	// 3. Process-level discovery (verified Cockpit PIDs only)
	for _, pid := range pids {
		ports := GetListeningPortsForPID(pid)
		for _, port := range ports {
			if VerifyWsPort(port, 400*time.Millisecond) {
				slog.Info(fmt.Sprintf("[Cockpit] 🎯 Auto-detected active WebSocket port via process (PID %d): %d (server.json was %d)", pid, port, serverJsonPort))
				updateWsCache(port)
				return port, authToken, nil
			}
		}
	}

	// 4. Candidate port pool (all candidate ports require trusted PID ownership)
	var configuredWsPort int
	if cfg, err := getCockpitConfig(); err == nil && cfg != nil && cfg.WsPort > 0 {
		configuredWsPort = cfg.WsPort
	}

	if configuredWsPort > 0 && len(pids) > 0 && checkPortOwnerFn(configuredWsPort, pids) && VerifyWsPort(configuredWsPort, 250*time.Millisecond) {
		slog.Info(fmt.Sprintf("[Cockpit] 🎯 Auto-detected active WebSocket port via verified configured ws_port: %d", configuredWsPort))
		updateWsCache(configuredWsPort)
		return configuredWsPort, authToken, nil
	}

	if len(pids) > 0 {
		candidates := candidateWsPorts(configuredWsPort, serverJsonPort)
		for _, port := range candidates {
			if port == serverJsonPort || port == configuredWsPort {
				continue
			}
			if !checkPortOwnerFn(port, pids) {
				continue
			}
			if VerifyWsPort(port, 250*time.Millisecond) {
				slog.Info(fmt.Sprintf("[Cockpit] 🎯 Auto-detected active WebSocket port via verified candidate scan: %d", port))
				updateWsCache(port)
				return port, authToken, nil
			}
		}
	}

	return 0, "", fmt.Errorf("cockpit websocket service not responding on any probed ports")
}

func updateReportCache(port int) {
	portCacheMutex.Lock()
	defer portCacheMutex.Unlock()
	cachedReportPort = port
	cachedReportExpiry = time.Now().Add(portCacheTTL)
}

func updateWsCache(port int) {
	portCacheMutex.Lock()
	defer portCacheMutex.Unlock()
	cachedWsPort = port
	cachedWsExpiry = time.Now().Add(portCacheTTL)
}
