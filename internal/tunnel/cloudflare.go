package tunnel

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/procutil"
	"antigravity-mobile/internal/relay"
	"antigravity-mobile/internal/securefile"
)

func init() {
	relay.SetFallbackProxyResolver(config.ResolveFallbackProxyForURL)
}

// PinnedCloudflaredVersion is the verified official cloudflared release version.
const PinnedCloudflaredVersion = "2026.11.1"

const maxCloudflaredDownloadBytes = 128 << 20 // 128 MiB safety ceiling (HIGH-02)

// pinnedCloudflaredSHA256 maps official cloudflared release asset filenames for PinnedCloudflaredVersion
// to their authoritative SHA-256 digests published on github.com/cloudflare/cloudflared.
var pinnedCloudflaredSHA256 = map[string]string{
	"cloudflared-darwin-arm64.tgz":  "02fe4bcf08f2c09699cff30658228a739a0c47fb75f3653d1b8772a27ade4462",
	"cloudflared-darwin-amd64.tgz":  "5e0403b188dfee71fbd9b995e7dc9910d61b661c52371935ab6475d41185632f",
	"cloudflared-windows-amd64.exe": "341deda3db5ec498a0482254d6c38c0b7cf01a30c37bb5dd95d2216d08955e35",
	"cloudflared-linux-amd64":       "97bb3b02d23a5980fc9c15a1a270e692da1923f103f920d5b16d4931d5ab55e7",
	"cloudflared-linux-arm64":       "b155cec3e48e489cfb8e5c602769fb8c771083018d8881d68b4d18a791567c5a",
}

// CFTunnelResult contains the acquired public tunnel credentials and endpoint.
// Forward-compatible fields (Mode, Region, RelayEndpoint, ZoneDomain) allow the dispatcher
// to route traffic across multi-zone Cloudflare pools or future embedded relay nodes.
type CFTunnelResult struct {
	Success       bool               `json:"success"`
	Reused        bool               `json:"reused"`
	Mode          string             `json:"mode,omitempty"`
	Region        string             `json:"region,omitempty"`
	RelayEndpoint string             `json:"relay_endpoint,omitempty"`
	ZoneDomain    string             `json:"zone_domain,omitempty"`
	TunnelID      string             `json:"tunnel_id"`
	TunnelName    string             `json:"tunnel_name"`
	Subdomain     string             `json:"subdomain"`
	URL           string             `json:"url"`
	Token         string             `json:"token"`
	RelayNodes    []relay.NodeConfig `json:"relay_nodes,omitempty"`
}

// probeEdgeFn is a test seam for ProbeEdge.
var probeEdgeFn = ProbeEdge

// CloudflareTunnel manages the local cloudflared daemon child process.
type CloudflareTunnel struct {
	result     *CFTunnelResult
	cfg        *config.CloudflareConfig
	cmd        *exec.Cmd
	cmdDone    chan struct{}
	stderrPW   *io.PipeWriter
	stderrDone chan struct{}
	mu         sync.Mutex
	starting   bool
	running    bool
	stopping   bool
	cancel     context.CancelFunc

	locMu         sync.Mutex
	locations     map[string]string // connIndex -> edge colo, e.g. "0" -> "lax13"
	lastKickAt    time.Time
	lastRefreshAt time.Time
	needsRefresh  bool
	probeResult   EdgeProbe
}

// NewCloudflareTunnel creates a supervisor for a Cloudflare Tunnel.
func NewCloudflareTunnel(res *CFTunnelResult, cfCfg ...*config.CloudflareConfig) *CloudflareTunnel {
	var cfgCopy *config.CloudflareConfig
	if len(cfCfg) > 0 && cfCfg[0] != nil {
		cp := *cfCfg[0]
		cfgCopy = &cp
	}
	return &CloudflareTunnel{
		result: res,
		cfg:    cfgCopy,
	}
}

// PublicURL returns the HTTPS public URL.
func (t *CloudflareTunnel) PublicURL() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.result == nil {
		return ""
	}
	return t.result.URL
}

// Subdomain returns the allocated subdomain hostname.
func (t *CloudflareTunnel) Subdomain() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.result == nil {
		return ""
	}
	return t.result.Subdomain
}

// Mode returns the tunnel transport mode identifier.
func (t *CloudflareTunnel) Mode() string {
	return ModeCloudflare
}

// Start launches `cloudflared tunnel run --token ...` in the background with auto-recovery supervision.
func (t *CloudflareTunnel) Start(ctx context.Context, binPath string) error {
	t.mu.Lock()
	if t.running || t.starting {
		t.mu.Unlock()
		return nil
	}
	if t.result == nil || t.result.Token == "" {
		t.mu.Unlock()
		return fmt.Errorf("missing cloudflare tunnel token")
	}

	tunnelCtx, cancel := context.WithCancel(ctx)
	t.cancel = cancel
	t.stopping = false
	t.starting = true
	var cfgCopy *config.CloudflareConfig
	if t.cfg != nil {
		cp := *t.cfg
		cfgCopy = &cp
	}
	t.mu.Unlock()

	// Run edge probe completely outside t.mu so PublicURL()/Stop()/health probes never block.
	launchCfg := t.prepareLaunchConfig(tunnelCtx, cfgCopy)

	t.mu.Lock()
	t.starting = false
	if t.stopping || tunnelCtx.Err() != nil {
		t.mu.Unlock()
		cancel()
		return context.Canceled
	}
	if err := t.launchProcessLocked(tunnelCtx, binPath, launchCfg); err != nil {
		t.mu.Unlock()
		cancel()
		return err
	}
	t.mu.Unlock()

	go func() {
		defer cancel()
		t.supervise(tunnelCtx, binPath)
	}()
	return nil
}

func (t *CloudflareTunnel) prepareLaunchConfig(ctx context.Context, baseCfg *config.CloudflareConfig) *config.CloudflareConfig {
	if baseCfg == nil {
		return nil
	}
	cfg := *baseCfg
	if cfg.EdgeProbe && cfg.EdgeIPVersion == "auto" {
		p := probeEdgeFn(ctx, nil, nil)
		t.locMu.Lock()
		t.probeResult = p
		t.locMu.Unlock()
		slog.Info(fmt.Sprintf("🔎 [Cloudflare] 边缘探测: IPv4=%s IPv6=%s -> 选用 %s", fmtRTT(p.V4RTT), fmtRTT(p.V6RTT), p.Chosen))
		if len(p.Polluted) > 0 {
			slog.Warn(fmt.Sprintf("⚠️  [Cloudflare] 本机 DNS 解析 argotunnel.com 返回了非 Cloudflare 地址 %v (疑似 DNS 污染)，已自动规避；可设置 CF_DNS_RESOLVERS 指定可信 DNS", p.Polluted))
		}
		cfg.EdgeIPVersion = p.Chosen
	}
	return &cfg
}

func (t *CloudflareTunnel) launchProcessLocked(ctx context.Context, binPath string, launchCfg *config.CloudflareConfig) error {
	cfg := launchCfg
	if cfg == nil {
		cfg = t.cfg
	}
	t.locMu.Lock()
	t.locations = map[string]string{}
	t.locMu.Unlock()
	args := buildTunnelArgs(cfg)
	token := t.result.Token
	var dnsResolvers []string
	if cfg != nil {
		dnsResolvers = parseValidDNSResolvers(cfg.DNSResolvers)
	}

	cmd := procutil.HideWindow(exec.CommandContext(ctx, binPath, args...))
	// SEC-AUDIT H-3: Pass TUNNEL_TOKEN via sanitized environment variable instead of CLI argument
	// to prevent leaking the token in process listings (e.g. ps aux / tasklist) and avoid
	// passing unrelated gateway secrets into the cloudflared subprocess.
	cmd.Env = buildCloudflaredEnv(os.Environ(), token, dnsResolvers)

	// Use an explicit io.Pipe instead of cmd.StderrPipe() so cmd.Wait() never races with the
	// reader goroutine; supervise() closes pw after cmd.Wait() and waits for stderrDone to drain.
	pr, pw := io.Pipe()
	cmd.Stderr = pw
	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		defer pr.Close()
		var readyOnce sync.Once
		reader := bufio.NewReader(pr)
		for {
			line, rErr := readBoundedLine(reader, maxCloudflaredStderrLineBytes)
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
				if strings.Contains(trimmed, "Registered tunnel connection") {
					readyOnce.Do(func() {
						slog.Info("✅ [Cloudflare] 专属隧道连接就绪")
					})
					if idx, colo, ok := parseRegisteredLine(trimmed); ok {
						t.recordLocation(idx, colo)
					}
				} else if ip, ok := parseFailedEdgeIP(trimmed); ok && !IsCloudflareEdgeIP(ip) && !IsProxyFakeIP(ip) {
					t.kickPolluted(cmd, ip)
				} else if strings.Contains(trimmed, "TLS handshake with edge error") && strings.Contains(trimmed, "EOF") {
					t.fallbackIPv6ToIPv4(cmd)
				} else if isRevokedOrDeletedTunnelLog(trimmed) {
					t.markStaleCredentials(cmd, trimmed)
				} else if strings.Contains(trimmed, "ERR") || strings.Contains(trimmed, "error") ||
					strings.Contains(trimmed, "Incorrect Usage") || strings.Contains(trimmed, "flag provided") {
					if !isBenignCloudflareLog(trimmed) {
						slog.Warn(fmt.Sprintf("⚠️  [Cloudflare] %s", sanitizeCloudflaredLogLine(trimmed, token)))
					}
				}
			}
			if rErr != nil {
				return
			}
		}
	}()

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		<-stderrDone
		return fmt.Errorf("start cloudflared: %w", err)
	}

	t.cmd = cmd
	t.cmdDone = make(chan struct{})
	t.stderrPW = pw
	t.stderrDone = stderrDone
	t.running = true
	return nil
}

func fmtRTT(d time.Duration) string {
	if d <= 0 {
		return "不可达"
	}
	return fmt.Sprintf("%dms", d.Milliseconds())
}

// recordLocation silently remembers which edge colo a tunnel connection landed on
// (exposed via Locations for diagnostics; intentionally not printed to the console).
func (t *CloudflareTunnel) recordLocation(idx, colo string) {
	t.locMu.Lock()
	defer t.locMu.Unlock()
	if t.locations == nil {
		t.locations = map[string]string{}
	}
	if _, exists := t.locations[idx]; !exists && len(t.locations) >= maxTrackedLocations {
		return
	}
	t.locations[idx] = colo
}

// Locations returns the distinct edge colos currently serving this tunnel, sorted.
func (t *CloudflareTunnel) Locations() []string {
	t.locMu.Lock()
	defer t.locMu.Unlock()
	seen := map[string]bool{}
	var out []string
	for _, c := range t.locations {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

// kickPolluted restarts cloudflared (at most once per 5 minutes) after it tried to dial a
// non-Cloudflare edge address, so the supervisor re-probes and pins a clean IP family.
func (t *CloudflareTunnel) kickPolluted(cmd *exec.Cmd, ip net.IP) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopping || t.cmd != cmd || cmd.Process == nil || time.Since(t.lastKickAt) < 5*time.Minute {
		return
	}
	t.lastKickAt = time.Now()
	slog.Warn(fmt.Sprintf("⚠️  [Cloudflare] 检测到边缘地址被污染 (%s)，重启隧道并重新选择可用线路", ip))
	_ = cmd.Process.Kill()
}

// fallbackIPv6ToIPv4 falls back to IPv4 when IPv6 edge TLS handshakes persistently fail (e.g. EOF caused by TUN proxy / ISP resets).
func (t *CloudflareTunnel) fallbackIPv6ToIPv4(cmd *exec.Cmd) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopping || t.cmd != cmd || cmd.Process == nil || time.Since(t.lastKickAt) < 2*time.Minute {
		return
	}
	if t.cfg != nil && t.cfg.EdgeIPVersion != "4" {
		t.lastKickAt = time.Now()
		t.cfg.EdgeIPVersion = "4"
		slog.Warn("⚠️  [Cloudflare] 边缘节点 IPv6 TLS 握手频繁失败 (EOF)，自动切换并锁定 IPv4 专线连接...")
		_ = cmd.Process.Kill()
	}
}

// markStaleCredentials invalidates cached tunnel credentials when Cloudflare reports a GC'd or revoked tunnel,
// allowing supervise() to seamlessly re-provision the deterministic machine tunnel via the dispatcher Worker.
func (t *CloudflareTunnel) markStaleCredentials(cmd *exec.Cmd, reason string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopping || t.cfg == nil || t.cfg.Token != "" || strings.TrimSpace(t.cfg.WorkerURL) == "" {
		return
	}
	if time.Since(t.lastRefreshAt) < time.Minute {
		return
	}
	t.lastRefreshAt = time.Now()
	t.needsRefresh = true
	_ = InvalidateTunnelCache()
	var tok string
	if t.result != nil {
		tok = t.result.Token
	}
	slog.Warn(fmt.Sprintf("⚠️  [Cloudflare] 本地缓存的穿透凭据已失效或被回收 (%s)，正在自动重新申请专属隧道...", sanitizeCloudflaredLogLine(reason, tok)))
	if t.cmd == cmd && cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

var tunnelCacheMu sync.Mutex

// InvalidateTunnelCache removes the locally cached cf_tunnel.json file.
func InvalidateTunnelCache() error {
	tunnelCacheMu.Lock()
	defer tunnelCacheMu.Unlock()
	cachePath := filepath.Join(config.GetDataDir(), "cf_tunnel.json")
	if err := os.Remove(cachePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func writeTunnelCacheLocked(cachePath string, data []byte) error {
	return securefile.WriteFileAtomic(cachePath, data)
}

const (
	minReconnectBackoff  = 3 * time.Second
	maxReconnectBackoff  = 60 * time.Second
	healthyRunResetAfter = 30 * time.Second
)

// nextReconnectBackoff computes exponential backoff (3s -> 6s -> 12s -> 24s -> 48s -> max 60s)
// with ±20% jitter so offline networks neither busy-spin every 3s nor thunder-herd on recovery (P1-5).
func nextReconnectBackoff(failures int) time.Duration {
	if failures < 0 {
		failures = 0
	}
	if failures > 5 {
		failures = 5
	}
	base := minReconnectBackoff << failures
	if base > maxReconnectBackoff {
		base = maxReconnectBackoff
	}
	var jb [1]byte
	if _, err := rand.Read(jb[:]); err == nil {
		// Map 0..255 to -20%..+20%
		delta := (int64(jb[0]) - 128) * int64(base) / 640
		base = time.Duration(int64(base) + delta)
	}
	if base < time.Second {
		base = time.Second
	}
	return base
}

func (t *CloudflareTunnel) supervise(ctx context.Context, binPath string) {
	failures := 0
	for {
		t.mu.Lock()
		cmd := t.cmd
		doneCh := t.cmdDone
		stderrPW := t.stderrPW
		stderrDone := t.stderrDone
		t.mu.Unlock()

		startedAt := time.Now()
		if cmd != nil {
			_ = cmd.Wait()
			if stderrPW != nil {
				_ = stderrPW.Close()
			}
			if stderrDone != nil {
				<-stderrDone
			}
			if doneCh != nil {
				close(doneCh)
			}
		}
		if time.Since(startedAt) >= healthyRunResetAfter {
			failures = 0
		}

		t.mu.Lock()
		t.running = false
		if t.cmd == cmd {
			t.cmd = nil
		}
		if t.cmdDone == doneCh {
			t.cmdDone = nil
		}
		if t.stderrPW == stderrPW {
			t.stderrPW = nil
		}
		if t.stderrDone == stderrDone {
			t.stderrDone = nil
		}
		if t.stopping || ctx.Err() != nil {
			t.mu.Unlock()
			return
		}
		shouldRefresh := t.needsRefresh && t.cfg != nil && t.cfg.Token == "" && strings.TrimSpace(t.cfg.WorkerURL) != ""
		var workerURL, inviteCode string
		if shouldRefresh {
			workerURL = t.cfg.WorkerURL
			inviteCode = t.cfg.InviteCode
		}
		t.mu.Unlock()

		delay := nextReconnectBackoff(failures)
		failures++

		if shouldRefresh {
			refreshed, err := RegisterOrFetchTunnelWithOptions(ctx, workerURL, inviteCode, RegisterOptions{
				Capabilities: []string{ModeCloudflare},
				SkipCache:    true,
			})
			if err == nil && refreshed != nil && refreshed.Token != "" && refreshed.EffectiveMode() == ModeCloudflare {
				t.mu.Lock()
				t.result = refreshed
				t.needsRefresh = false
				t.mu.Unlock()
				failures = 0
				delay = minReconnectBackoff
				slog.Info(fmt.Sprintf("✅ [Cloudflare] 专属隧道凭据已自动刷新: %s", sanitizeURLForLog(refreshed.URL)))
			} else if err != nil && (strings.Contains(err.Error(), "HTTP 410") || strings.Contains(err.Error(), "cloudflare_tunnel_deprecated")) {
				slog.Warn("⚠️  [Cloudflare] 调度端已停用新 Cloudflare Tunnel 分配，停止 cloudflared 自动刷新", "err", err)
				t.mu.Lock()
				t.needsRefresh = false
				t.mu.Unlock()
				return
			} else {
				if err == nil && refreshed != nil && refreshed.EffectiveMode() != ModeCloudflare {
					err = fmt.Errorf("dispatcher returned incompatible mode %q for cloudflared refresh", refreshed.EffectiveMode())
				}
				slog.Warn("⚠️  [Cloudflare] 重新申请专属隧道凭据失败，稍后退避重试", "err", err, "retry_in", delay.Round(100*time.Millisecond))
			}
		} else {
			slog.Warn(fmt.Sprintf("⚠️  [Cloudflare] 穿透守护进程退出，将在 %s 后尝试自动恢复连接...", delay.Round(100*time.Millisecond)))
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		t.mu.Lock()
		if t.stopping || ctx.Err() != nil {
			t.mu.Unlock()
			return
		}
		var cfgCopy *config.CloudflareConfig
		if t.cfg != nil {
			cp := *t.cfg
			cfgCopy = &cp
		}
		t.mu.Unlock()

		launchCfg := t.prepareLaunchConfig(ctx, cfgCopy)

		t.mu.Lock()
		if t.stopping || ctx.Err() != nil {
			t.mu.Unlock()
			return
		}
		if err := t.launchProcessLocked(ctx, binPath, launchCfg); err != nil {
			slog.Warn("⚠️  [Cloudflare] 自动恢复穿透失败", "err", err)
		}
		t.mu.Unlock()
	}
}

// Stop terminates the running cloudflared process and waits briefly for it to exit so
// self-restart (Unix syscall.Exec or Windows Task Scheduler Job Object handoff) never leaves
// an orphaned cloudflared child holding the tunnel or blocking scheduled task completion.
func (t *CloudflareTunnel) Stop() {
	t.mu.Lock()
	t.stopping = true
	if t.cancel != nil {
		t.cancel()
	}
	if !t.running || t.cmd == nil || t.cmd.Process == nil {
		t.mu.Unlock()
		return
	}
	proc := t.cmd.Process
	doneCh := t.cmdDone
	t.running = false
	t.mu.Unlock()

	// Windows does not support os.Process.Signal(os.Interrupt) (returns EWINDOWS); terminate directly.
	if runtime.GOOS == "windows" {
		_ = proc.Kill()
		if doneCh != nil {
			timer := time.NewTimer(2 * time.Second)
			defer timer.Stop()
			select {
			case <-doneCh:
			case <-timer.C:
			}
		}
		return
	}

	if err := proc.Signal(os.Interrupt); err != nil {
		_ = proc.Kill()
	}
	if doneCh != nil {
		timer := time.NewTimer(2500 * time.Millisecond)
		select {
		case <-doneCh:
			timer.Stop()
			return
		case <-timer.C:
		}
		_ = proc.Kill()
		killTimer := time.NewTimer(500 * time.Millisecond)
		defer killTimer.Stop()
		select {
		case <-doneCh:
		case <-killTimer.C:
		}
		return
	}
	_ = proc.Kill()
}

// isValidCloudflared checks whether a cloudflared executable exists, is >= 5MB, and can execute `--version`.
func isValidCloudflared(binPath string) bool {
	if binPath == "" {
		return false
	}
	fi, err := os.Stat(binPath)
	if err != nil || fi.IsDir() || fi.Size() < 5*1024*1024 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(ctx, binPath, "--version"))
	cmd.Env = buildCloudflaredEnv(os.Environ(), "", nil)
	if err := cmd.Run(); err != nil {
		return false
	}
	return true
}

// FindCloudflaredBinary checks whether cloudflared exists in PATH or ~/.multigravity/bin.
func FindCloudflaredBinary() string {
	if bin, err := exec.LookPath("cloudflared"); err == nil {
		if isValidCloudflared(bin) {
			return bin
		}
		slog.Warn(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cf_corrupt_path", "path", bin)))
	}
	binDir := filepath.Join(config.GetDataDir(), "bin")
	binName := "cloudflared"
	if runtime.GOOS == "windows" {
		binName = "cloudflared.exe"
	}
	targetPath := filepath.Join(binDir, binName)
	if isValidCloudflared(targetPath) {
		return targetPath
	}
	return ""
}

// EnsureCloudflaredBinary checks for cloudflared in PATH or downloads it automatically.
func EnsureCloudflaredBinary(ctx context.Context) (string, error) {
	if bin := FindCloudflaredBinary(); bin != "" {
		return bin, nil
	}

	binDir := filepath.Join(config.GetDataDir(), "bin")
	binName := "cloudflared"
	if runtime.GOOS == "windows" {
		binName = "cloudflared.exe"
	}
	targetPath := filepath.Join(binDir, binName)


	// 3. Needs download
	// 0700: MkdirAll may create the data dir itself (fresh install), which also holds machine_id / cf_tunnel.json.
	_ = os.MkdirAll(binDir, 0o700)
	slog.Info(i18n.SanitizeCLI(i18n.Cat("cli.tunnel.cf_downloading")))

	downloadURLs := getCloudflaredDownloadURLs()
	if len(downloadURLs) == 0 {
		return "", fmt.Errorf("unsupported platform for auto-download: %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	var downloadErr error
	for _, rawURL := range downloadURLs {
		downloadErr = downloadAndInstallBinary(ctx, rawURL, targetPath)
		if downloadErr == nil {
			slog.Info(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cf_installed", "path", targetPath)))
			return targetPath, nil
		}
		slog.Warn(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cf_mirror_failed", "url", rawURL, "err", downloadErr)))
	}

	return "", fmt.Errorf("all download mirrors failed: %w", downloadErr)
}

func getCloudflaredDownloadURLs() []string {
	var baseNames []string
	switch runtime.GOOS {
	case "darwin":
		if runtime.GOARCH == "arm64" {
			baseNames = []string{"cloudflared-darwin-arm64.tgz"}
		} else {
			baseNames = []string{"cloudflared-darwin-amd64.tgz"}
		}
	case "windows":
		baseNames = []string{"cloudflared-windows-amd64.exe"}
	case "linux":
		if runtime.GOARCH == "arm64" {
			baseNames = []string{"cloudflared-linux-arm64"}
		} else {
			baseNames = []string{"cloudflared-linux-amd64"}
		}
	default:
		return nil
	}

	var urls []string
	for _, fn := range baseNames {
		ghURL := fmt.Sprintf("https://github.com/cloudflare/cloudflared/releases/download/%s/%s", PinnedCloudflaredVersion, fn)
		// 1. 优先使用国内知名加速镜像源（下载后强制校验官方 SHA-256 白名单，防篡改）
		urls = append(urls, "https://ghfast.top/"+ghURL)
		urls = append(urls, "https://ghproxy.net/"+ghURL)
		// 2. 官方直链兜底
		urls = append(urls, ghURL)
	}
	return urls
}

// detectLocalProxy checks environment variables and local proxy ports (with 60s caching).
func detectLocalProxy() *url.URL {
	return config.DetectLocalProxy()
}

var (
	cloudflaredCGNATPrefix = netip.MustParsePrefix("100.64.0.0/10")
	cloudflaredLookupIPFn  = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return net.DefaultResolver.LookupIPAddr(ctx, host)
	}
)

func isNonPublicCloudflaredAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	return !addr.IsValid() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		cloudflaredCGNATPrefix.Contains(addr)
}

func enforceCloudflaredHTTPSRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return fmt.Errorf("refusing cloudflared redirect to non-HTTPS URL: %s", sanitizeParsedURLForLog(req.URL))
	}
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(req.URL.Hostname())), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return fmt.Errorf("refusing cloudflared redirect to local host: %s", host)
	}
	if addr, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		if isNonPublicCloudflaredAddr(addr) {
			return fmt.Errorf("refusing cloudflared redirect to non-public IP: %s", addr.Unmap().String())
		}
	}
	return nil
}

func safePublicCloudflaredDialContext(base *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("invalid cloudflared dial address %q: %w", addr, err)
		}
		cleanHost := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
		if cleanHost == "" || cleanHost == "localhost" || strings.HasSuffix(cleanHost, ".localhost") || strings.HasSuffix(cleanHost, ".local") {
			return nil, fmt.Errorf("refusing cloudflared dial to local host: %s", cleanHost)
		}
		if parsed, parseErr := netip.ParseAddr(strings.Trim(cleanHost, "[]")); parseErr == nil {
			if isNonPublicCloudflaredAddr(parsed) {
				return nil, fmt.Errorf("refusing cloudflared dial to non-public IP: %s", parsed.Unmap().String())
			}
			return base.DialContext(ctx, network, net.JoinHostPort(parsed.Unmap().String(), port))
		}
		ips, err := cloudflaredLookupIPFn(ctx, cleanHost)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("no IP addresses resolved for %q", cleanHost)
		}
		publicIPs := make([]string, 0, len(ips))
		for _, ipAddr := range ips {
			parsed, ok := netip.AddrFromSlice(ipAddr.IP)
			if !ok || isNonPublicCloudflaredAddr(parsed) {
				return nil, fmt.Errorf("refusing cloudflared dial to host %q resolving to non-public IP %s", cleanHost, ipAddr.IP.String())
			}
			publicIPs = append(publicIPs, parsed.Unmap().String())
		}
		var lastErr error
		for _, ipStr := range publicIPs {
			conn, dialErr := base.DialContext(ctx, network, net.JoinHostPort(ipStr, port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func createDownloadHTTPClient(downloadURL string) *http.Client {
	isOfficialGitHub := strings.HasPrefix(downloadURL, "https://github.com/")

	dialer := &net.Dialer{
		Timeout:   15 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DisableKeepAlives:     true,
	}

	if isOfficialGitHub {
		// 官方源：尝试使用环境变量或本地探测到的代理
		if proxyURL := detectLocalProxy(); proxyURL != nil {
			slog.Info(i18n.SanitizeCLI(i18n.CatKV("cli.tunnel.cf_github_proxy", "proxy", proxyURL.Redacted())))
			transport.Proxy = http.ProxyURL(proxyURL)
		} else {
			transport.Proxy = http.ProxyFromEnvironment
		}
	} else {
		// 加速镜像站：强制直连，不走代理（避免代理节点干扰或限流），并校验解析结果仅为公网 IP 防 SSRF/DNS 重绑定
		transport.Proxy = nil
		transport.DialContext = safePublicCloudflaredDialContext(dialer)
	}

	// 总体超时放宽至 5 分钟，支持大文件在慢速网络下平稳下载
	return &http.Client{
		Transport:     transport,
		Timeout:       5 * time.Minute,
		CheckRedirect: enforceCloudflaredHTTPSRedirect,
	}
}

func expectedCloudflaredSHA256(downloadURL string) (string, error) {
	parsed, err := url.Parse(downloadURL)
	if err != nil {
		return "", fmt.Errorf("invalid download URL: %w", err)
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return "", fmt.Errorf("refusing non-HTTPS cloudflared URL: %s", sanitizeParsedURLForLog(parsed))
	}
	assetName := filepath.Base(parsed.Path)
	sum, ok := pinnedCloudflaredSHA256[assetName]
	if !ok || sum == "" {
		return "", fmt.Errorf("untrusted cloudflared asset %q (no pinned SHA-256)", assetName)
	}
	return sum, nil
}

func downloadAndInstallBinary(ctx context.Context, downloadURL, destPath string) error {
	expectedSHA, err := expectedCloudflaredSHA256(downloadURL)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "GET", downloadURL, nil)
	if err != nil {
		return sanitizeURLError(err)
	}
	req.Header.Set("User-Agent", "Multigravity-AutoInstaller/1.0")

	client := createDownloadHTTPClient(downloadURL)
	resp, err := client.Do(req)
	if err != nil {
		return sanitizeURLError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	destDir := filepath.Dir(destPath)
	destBase := filepath.Base(destPath)

	// HIGH-02: Stream into a unique non-executable staging file (O_EXCL, 0600) with 128 MiB cap
	// and verify official SHA-256 BEFORE extracting or marking executable.
	dlOut, err := os.CreateTemp(destDir, destBase+".download-*.tmp")
	if err != nil {
		return err
	}
	dlTmp := dlOut.Name()
	defer os.Remove(dlTmp)
	hasher := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(dlOut, hasher), io.LimitReader(resp.Body, maxCloudflaredDownloadBytes+1))
	closeErr := dlOut.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n > maxCloudflaredDownloadBytes {
		return fmt.Errorf("cloudflared download exceeds 128 MiB limit")
	}
	if n == 0 {
		return fmt.Errorf("cloudflared download is empty")
	}
	gotSHA := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(gotSHA, expectedSHA) {
		return fmt.Errorf("cloudflared SHA-256 mismatch (expected %s, got %s)", expectedSHA, gotSHA)
	}

	var stagedPath string
	if strings.HasSuffix(downloadURL, ".tgz") || strings.HasSuffix(downloadURL, ".tar.gz") {
		archiveFile, err := os.Open(dlTmp)
		if err != nil {
			return err
		}
		defer archiveFile.Close()

		gzr, err := gzip.NewReader(archiveFile)
		if err != nil {
			return fmt.Errorf("gzip reader: %w", err)
		}
		defer gzr.Close()

		tr := tar.NewReader(gzr)
		found := false
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("tar read: %w", err)
			}
			if (hdr.Typeflag == tar.TypeReg || hdr.Typeflag == tar.TypeRegA) &&
				(hdr.Name == "cloudflared" || strings.HasSuffix(hdr.Name, "/cloudflared")) {
				out, err := os.CreateTemp(destDir, destBase+".stage-*.tmp")
				if err != nil {
					return err
				}
				stagedPath = out.Name()
				defer os.Remove(stagedPath)
				written, err := io.Copy(out, io.LimitReader(tr, maxCloudflaredDownloadBytes+1))
				if err != nil {
					out.Close()
					return err
				}
				if written > maxCloudflaredDownloadBytes || written == 0 {
					out.Close()
					return fmt.Errorf("invalid extracted cloudflared size (%d bytes)", written)
				}
				if err := out.Close(); err != nil {
					return err
				}
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("binary 'cloudflared' not found inside archive")
		}
	} else {
		stagedPath = dlTmp
	}

	_ = os.Chmod(stagedPath, 0o700)
	if err := os.Rename(stagedPath, destPath); err != nil {
		return err
	}
	_ = os.Chmod(destPath, 0o700)

	if !isValidCloudflared(destPath) {
		_ = os.Remove(destPath)
		return fmt.Errorf("downloaded binary failed validation")
	}

	return nil
}

// GetStableMachineID retrieves an existing persistent machine credential or generates a new
// 256-bit cryptographically random secret on first launch (CRIT-02).
// Existing non-empty machine_id files are reused seamlessly to preserve allocated subdomains.
func GetStableMachineID() string {
	dataDir := config.GetDataDir()
	idFile := filepath.Join(dataDir, "machine_id")
	if data, err := os.ReadFile(idFile); err == nil {
		str := strings.TrimSpace(string(data))
		if len(str) >= 16 {
			_ = securefile.Restrict(idFile)
			return str
		}
	}

	raw := make([]byte, 32)
	var rawID string
	if _, err := rand.Read(raw); err == nil {
		rawID = hex.EncodeToString(raw)
	} else {
		// Emergency fallback only if OS CSPRNG fails
		h := sha256.New()
		if name, hErr := os.Hostname(); hErr == nil {
			h.Write([]byte(name))
		}
		fmt.Fprintf(h, ":%d", time.Now().UnixNano())
		rawID = hex.EncodeToString(h.Sum(nil))
	}

	_ = securefile.WriteFileAtomic(idFile, []byte(rawID+"\n"))
	return rawID
}

// LoadCachedTunnelResult reads locally cached Cloudflare Tunnel credentials without network I/O.
func LoadCachedTunnelResult() *CFTunnelResult {
	tunnelCacheMu.Lock()
	defer tunnelCacheMu.Unlock()
	return loadCachedTunnelResultLocked(filepath.Join(config.GetDataDir(), "cf_tunnel.json"))
}

func loadCachedTunnelResultLocked(cachePath string) *CFTunnelResult {
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return nil
	}
	var cached CFTunnelResult
	if err := json.Unmarshal(data, &cached); err != nil {
		return nil
	}
	if len(cached.RelayNodes) > 0 {
		first := cached.RelayNodes[0]
		if cached.Token == "" {
			cached.Token = first.Token
		}
		if cached.URL == "" {
			cached.URL = first.URL
		}
		if cached.Subdomain == "" {
			cached.Subdomain = first.Subdomain
		}
		if cached.RelayEndpoint == "" {
			cached.RelayEndpoint = first.Endpoint
		}
	}
	if cached.Token == "" || cached.URL == "" {
		return nil
	}
	cached.Mode = cached.EffectiveMode()
	_ = securefile.Restrict(cachePath)
	cached.Reused = true
	return &cached
}

// UpdateCachedRelayPool atomically updates cf_tunnel.json with the active connected relay_v1
// node and/or refreshed relay_nodes pool so subsequent startups reuse the fastest active VPS
// instead of printing a stale initial relay_nodes[0] domain.
// Never overwrites an existing non-relay_v1 (Cloudflare) tunnel cache unless base is relay_v1.
func UpdateCachedRelayPool(active *relay.NodeConfig, nodes []relay.NodeConfig, base *CFTunnelResult) error {
	tunnelCacheMu.Lock()
	defer tunnelCacheMu.Unlock()

	cachePath := filepath.Join(config.GetDataDir(), "cf_tunnel.json")
	var res CFTunnelResult
	if base != nil {
		if base.EffectiveMode() != ModeRelayV1 {
			return nil
		}
		res = *base
		if len(base.RelayNodes) > 0 {
			res.RelayNodes = append([]relay.NodeConfig(nil), base.RelayNodes...)
		}
	} else if existing := loadCachedTunnelResultLocked(cachePath); existing != nil {
		if existing.EffectiveMode() != ModeRelayV1 {
			return nil
		}
		res = *existing
	} else {
		res = CFTunnelResult{
			Success: true,
			Mode:    ModeRelayV1,
		}
	}

	if len(nodes) > 0 {
		res.RelayNodes = append([]relay.NodeConfig(nil), nodes...)
	}

	applyNodeToTopLevel := func(n relay.NodeConfig) {
		u := strings.TrimSpace(n.URL)
		tok := strings.TrimSpace(n.Token)
		ep := strings.TrimSpace(n.Endpoint)
		if u == "" || tok == "" || ep == "" {
			return
		}
		res.Success = true
		res.Mode = ModeRelayV1
		res.URL = u
		res.Token = tok
		res.RelayEndpoint = ep
		sub := strings.TrimSpace(n.Subdomain)
		if sub == "" {
			if parsed, err := url.Parse(u); err == nil {
				sub = strings.TrimSpace(parsed.Hostname())
			}
		}
		res.Subdomain = sub
		if reg := strings.TrimSpace(n.Region); reg != "" {
			res.Region = reg
		}
	}

	if active != nil {
		applyNodeToTopLevel(*active)
		if len(res.RelayNodes) == 0 && strings.TrimSpace(res.URL) != "" && strings.TrimSpace(res.Token) != "" {
			res.RelayNodes = []relay.NodeConfig{*active}
		}
	} else if len(nodes) > 0 {
		// Reconcile top-level cached credentials against the refreshed pool:
		// keep the previously active node when still present (refreshing rotated tokens in place),
		// or fall back to the first healthy primary node when the cached node was retired.
		curURL := strings.TrimSpace(res.URL)
		curEP := strings.TrimSpace(res.RelayEndpoint)
		matched := false
		for _, n := range nodes {
			if strings.TrimSpace(n.URL) == "" || strings.TrimSpace(n.Token) == "" || strings.TrimSpace(n.Endpoint) == "" {
				continue
			}
			urlMatch := curURL != "" && strings.EqualFold(strings.TrimSpace(n.URL), curURL)
			epMatch := curEP == "" || strings.EqualFold(strings.TrimSpace(n.Endpoint), curEP)
			if urlMatch && epMatch {
				applyNodeToTopLevel(n)
				matched = true
				break
			}
		}
		if !matched {
			var fallback *relay.NodeConfig
			for i := range nodes {
				n := nodes[i]
				if strings.TrimSpace(n.URL) == "" || strings.TrimSpace(n.Token) == "" || strings.TrimSpace(n.Endpoint) == "" {
					continue
				}
				if fallback == nil {
					fallback = &nodes[i]
				}
				if n.Priority < 900 {
					fallback = &nodes[i]
					break
				}
			}
			if fallback != nil {
				applyNodeToTopLevel(*fallback)
			}
		}
	}

	if res.EffectiveMode() != ModeRelayV1 || strings.TrimSpace(res.Token) == "" || strings.TrimSpace(res.URL) == "" {
		return nil
	}
	res.Reused = false

	encoded, err := json.Marshal(&res)
	if err != nil {
		return err
	}
	return writeTunnelCacheLocked(cachePath, encoded)
}

func hasCapability(caps []string, mode string) bool {
	target := strings.ToLower(strings.TrimSpace(mode))
	if target == "" {
		target = ModeCloudflare
	}
	for _, c := range caps {
		if strings.EqualFold(strings.TrimSpace(c), target) {
			return true
		}
	}
	return false
}

// RegisterOrFetchTunnel requests a permanent tunnel from the Worker or loads from cache.
func RegisterOrFetchTunnel(ctx context.Context, workerURL, inviteCode string) (*CFTunnelResult, error) {
	return RegisterOrFetchTunnelWithOptions(ctx, workerURL, inviteCode, RegisterOptions{
		ClientVersion: GetClientVersion(),
		Capabilities:  SupportedCapabilities(),
	})
}

// RegisterOrFetchTunnelWithOptions requests a permanent tunnel from the dispatcher with explicit client metadata.
func RegisterOrFetchTunnelWithOptions(ctx context.Context, workerURL, inviteCode string, opts RegisterOptions) (*CFTunnelResult, error) {
	cachePath := filepath.Join(config.GetDataDir(), "cf_tunnel.json")
	caps := opts.Capabilities
	if len(caps) == 0 {
		caps = SupportedCapabilities()
	}

	// 1. Try reading from cache (only reuse if its mode is supported by this build)
	if !opts.SkipCache {
		tunnelCacheMu.Lock()
		cached := loadCachedTunnelResultLocked(cachePath)
		tunnelCacheMu.Unlock()
		if cached != nil && hasCapability(caps, cached.EffectiveMode()) {
			return cached, nil
		}
	}

	cleanWorker := strings.TrimRight(strings.TrimSpace(workerURL), "/")
	if cleanWorker == "" {
		return nil, fmt.Errorf("CF_WORKER_URL is empty")
	}

	machineID := GetStableMachineID()
	reqBody := map[string]any{
		"machine_id":   machineID,
		"platform":     fmt.Sprintf("%s-%s", runtime.GOOS, runtime.GOARCH),
		"invite_code":  inviteCode,
		"capabilities": caps,
	}
	if ver := strings.TrimSpace(opts.ClientVersion); ver != "" {
		reqBody["client_version"] = ver
	}
	bodyBytes, _ := json.Marshal(reqBody)

	registerURL := cleanWorker + "/api/tunnel/register"
	origURL, _ := url.Parse(registerURL)
	statusCode, respData, err := doRegisterWorkerRequest(ctx, registerURL, bodyBytes, inviteCode, origURL)
	if err != nil {
		return nil, err
	}

	if statusCode != http.StatusOK {
		return nil, fmt.Errorf("worker error (HTTP %d): %s", statusCode, workerErrorSnippet(respData, inviteCode, machineID))
	}

	var result CFTunnelResult
	if err := json.Unmarshal(respData, &result); err != nil {
		return nil, fmt.Errorf("parse worker response: %w", err)
	}

	if len(result.RelayNodes) > 0 {
		first := result.RelayNodes[0]
		if result.Token == "" {
			result.Token = first.Token
		}
		if result.URL == "" {
			result.URL = first.URL
		}
		if result.Subdomain == "" {
			result.Subdomain = first.Subdomain
		}
		if result.RelayEndpoint == "" {
			result.RelayEndpoint = first.Endpoint
		}
	}

	if result.Token == "" || result.URL == "" {
		// Never echo the body here: a partial 200 response may still carry tunnel/relay tokens.
		return nil, fmt.Errorf("invalid worker response, missing token/url (%d bytes)", len(respData))
	}
	result.Mode = result.EffectiveMode()

	// 2. Cache normalized result locally (unless SkipCache is set for dual-track or pool refresh calls)
	if !opts.SkipCache {
		cacheData := respData
		if normalized, mErr := json.Marshal(&result); mErr == nil {
			cacheData = normalized
		}
		tunnelCacheMu.Lock()
		_ = writeTunnelCacheLocked(cachePath, cacheData)
		tunnelCacheMu.Unlock()
	}
	return &result, nil
}

const (
	registerHTTPTimeout        = 15 * time.Second
	registerDirectFirstTimeout = 8 * time.Second
)

// Test seams for deterministic register proxy fallback testing without external network access.
var (
	registerFallbackProxyFn   = config.ResolveFallbackProxyForURL
	registerDirectTransportFn func() *http.Transport
	registerProxyTransportFn  func(*url.URL) *http.Transport
)

func newRegisterTransport(proxyFn func(*http.Request) (*url.URL, error)) *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = proxyFn
	if tr.TLSClientConfig == nil {
		tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	} else if tr.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		tr.TLSClientConfig.MinVersion = tls.VersionTLS12
	}
	return tr
}

func envProxyForRegisterURL(rawURL string) *url.URL {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u == nil {
		return nil
	}
	p, err := http.ProxyFromEnvironment(&http.Request{URL: u})
	if err != nil {
		return nil
	}
	return p
}

func registerFirstAttemptTimeout(ctx context.Context, allowFallback bool) time.Duration {
	if !allowFallback {
		return registerHTTPTimeout
	}
	if deadline, ok := ctx.Deadline(); ok {
		rem := time.Until(deadline)
		if rem > 2*time.Second {
			half := rem / 2
			if half < registerDirectFirstTimeout {
				return half
			}
			return registerDirectFirstTimeout
		}
		if rem > 0 {
			return rem
		}
	}
	return registerDirectFirstTimeout
}

func makeRegisterRedirectChecker(origURL *url.URL) func(*http.Request, []*http.Request) error {
	return func(nextReq *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many redirects")
		}
		if origURL == nil || nextReq == nil || nextReq.URL == nil {
			return fmt.Errorf("invalid redirect")
		}
		if strings.EqualFold(origURL.Scheme, "https") && !strings.EqualFold(nextReq.URL.Scheme, "https") {
			return fmt.Errorf("refusing HTTPS to %s redirect", nextReq.URL.Scheme)
		}
		if !strings.EqualFold(nextReq.URL.Host, origURL.Host) {
			return fmt.Errorf("refusing cross-origin redirect to %s", nextReq.URL.Host)
		}
		return nil
	}
}

func doSingleRegisterAttempt(
	ctx context.Context,
	registerURL string,
	bodyBytes []byte,
	inviteCode string,
	origURL *url.URL,
	tr *http.Transport,
	timeout time.Duration,
) (int, []byte, bool, error) {
	defer tr.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, registerURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, nil, false, sanitizeURLError(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if inviteCode != "" {
		req.Header.Set("X-Invite-Code", inviteCode)
	}

	client := &http.Client{
		Transport:     tr,
		Timeout:       timeout,
		CheckRedirect: makeRegisterRedirectChecker(origURL),
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, false, err
	}
	defer resp.Body.Close()

	respData, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return resp.StatusCode, nil, true, fmt.Errorf("read worker response: %w", readErr)
	}
	return resp.StatusCode, respData, true, nil
}

func doRegisterWorkerRequest(
	ctx context.Context,
	registerURL string,
	bodyBytes []byte,
	inviteCode string,
	origURL *url.URL,
) (int, []byte, error) {
	envProxy := envProxyForRegisterURL(registerURL)

	var firstTr *http.Transport
	firstTimeout := registerHTTPTimeout
	if envProxy != nil {
		firstTr = newRegisterTransport(http.ProxyFromEnvironment)
	} else {
		if registerDirectTransportFn != nil {
			firstTr = registerDirectTransportFn()
		} else {
			firstTr = newRegisterTransport(nil)
		}
		firstTimeout = registerFirstAttemptTimeout(ctx, true)
	}

	statusCode, respData, gotHTTP, err := doSingleRegisterAttempt(
		ctx, registerURL, bodyBytes, inviteCode, origURL, firstTr, firstTimeout,
	)
	if err == nil || gotHTTP || ctx.Err() != nil || envProxy != nil {
		if err != nil && !gotHTTP {
			return 0, nil, fmt.Errorf("request worker failed: %w", sanitizeURLError(err))
		}
		return statusCode, respData, err
	}

	var fallbackProxy *url.URL
	if registerFallbackProxyFn != nil {
		fallbackProxy = registerFallbackProxyFn(registerURL)
	}
	if fallbackProxy == nil {
		return 0, nil, fmt.Errorf("request worker failed: %w", sanitizeURLError(err))
	}

	slog.Info("🌐 [Tunnel] 直连调度器失败，自动回退本地代理重试", "proxy", fallbackProxy.Redacted(), "err", sanitizeURLError(err))

	var proxyTr *http.Transport
	if registerProxyTransportFn != nil {
		proxyTr = registerProxyTransportFn(fallbackProxy)
	} else {
		proxyTr = newRegisterTransport(http.ProxyURL(fallbackProxy))
	}
	retryStatus, retryData, retryGotHTTP, retryErr := doSingleRegisterAttempt(
		ctx, registerURL, bodyBytes, inviteCode, origURL, proxyTr, registerHTTPTimeout,
	)
	if retryErr != nil && !retryGotHTTP {
		return 0, nil, fmt.Errorf("request worker failed (via proxy %s): %w", fallbackProxy.Redacted(), sanitizeURLError(retryErr))
	}
	return retryStatus, retryData, retryErr
}

const (
	maxWorkerErrorRawBytes        = 2048
	maxWorkerErrorSnippetBytes    = 512
	maxCloudflaredStderrLineBytes = 16 << 10 // 16 KiB per stderr line ceiling
	maxCloudflaredLogBytes        = 1024
	maxTrackedLocations           = 64
)

// sanitizeParsedURLForLog removes credentials, query parameters, and fragments from a URL
// before placing it into error strings or logs.
func sanitizeParsedURLForLog(u *url.URL) string {
	if u == nil {
		return ""
	}
	clean := *u
	clean.User = nil
	clean.RawQuery = ""
	clean.ForceQuery = false
	clean.Fragment = ""
	clean.RawFragment = ""
	return clean.String()
}

func sanitizeURLForLog(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		if i := strings.IndexAny(trimmed, "?#"); i >= 0 {
			trimmed = trimmed[:i]
		}
		return logx.SanitizeDiagnosticLine(trimmed)
	}
	return sanitizeParsedURLForLog(u)
}

func sanitizeURLError(err error) error {
	if err == nil {
		return nil
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue != nil {
		clean := *ue
		clean.URL = sanitizeURLForLog(ue.URL)
		if clean.Err != nil {
			clean.Err = sanitizeURLError(clean.Err)
		}
		return &clean
	}
	return err
}

// workerErrorSnippet returns a single-line, credential-redacted, length-bounded excerpt of a
// dispatcher error body so errors (which callers log) never carry tokens or 1 MiB payloads.
func workerErrorSnippet(body []byte, secrets ...string) string {
	truncated := len(body) > maxWorkerErrorRawBytes
	raw := body
	if truncated {
		raw = body[:maxWorkerErrorRawBytes]
	}
	s := strings.ToValidUTF8(string(raw), "")
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	for _, sec := range secrets {
		if len(sec) >= 4 {
			s = strings.ReplaceAll(s, sec, "<redacted>")
		}
	}
	s = strings.TrimSpace(logx.SanitizeDiagnosticLine(s))
	if len(s) > maxWorkerErrorSnippetBytes {
		s = strings.ToValidUTF8(s[:maxWorkerErrorSnippetBytes], "")
		truncated = true
	}
	if truncated {
		s += "...(truncated)"
	}
	return s
}

func readBoundedLine(r *bufio.Reader, maxBytes int) (string, error) {
	var buf []byte
	for {
		frag, err := r.ReadSlice('\n')
		if len(buf) < maxBytes {
			rem := maxBytes - len(buf)
			if len(frag) <= rem {
				buf = append(buf, frag...)
			} else {
				buf = append(buf, frag[:rem]...)
			}
		}
		if err != bufio.ErrBufferFull {
			return string(buf), err
		}
	}
}

func sanitizeCloudflaredLogLine(line, token string) string {
	s := strings.NewReplacer("\r", " ", "\n", " ").Replace(line)
	if token != "" {
		s = strings.ReplaceAll(s, token, "<redacted>")
	}
	s = strings.TrimSpace(logx.SanitizeDiagnosticLine(s))
	if len(s) > maxCloudflaredLogBytes {
		s = strings.ToValidUTF8(s[:maxCloudflaredLogBytes], "") + "...(truncated)"
	}
	return s
}

func isSensitiveSubprocessEnvKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if upper == "" {
		return true
	}
	switch upper {
	case "TUNNEL_TOKEN", "TUNNEL_DNS_RESOLVER_ADDRS",
		"CF_TUNNEL_TOKEN", "CLOUDFLARE_TUNNEL_TOKEN",
		"CF_INVITE_CODE", "CLOUDFLARE_INVITE_CODE",
		"CF_API_TOKEN", "CLOUDFLARE_API_TOKEN", "CF_API_KEY", "CLOUDFLARE_API_KEY":
		return true
	}
	for _, suffix := range []string{
		"_TOKEN", "_SECRET", "_PASSWORD", "_PASSWD",
		"_API_KEY", "_APIKEY", "_PRIVATE_KEY", "_SERVER_KEY",
		"_AUTH_KEY", "_ACCESS_KEY", "_CREDENTIALS",
	} {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	for _, prefix := range []string{
		"MULTIGRAVITY_", "MGY_", "TELEGRAM_", "FCM_", "APNS_",
		"OPENAI_", "ANTHROPIC_", "GEMINI_", "DEEPSEEK_",
	} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

func buildCloudflaredEnv(baseEnv []string, token string, dnsResolvers []string) []string {
	env := make([]string, 0, len(baseEnv)+2)
	for _, entry := range baseEnv {
		k, _, ok := strings.Cut(entry, "=")
		if !ok || isSensitiveSubprocessEnvKey(k) {
			continue
		}
		env = append(env, entry)
	}
	if token != "" {
		env = append(env, "TUNNEL_TOKEN="+token)
	}
	if len(dnsResolvers) > 0 {
		env = append(env, "TUNNEL_DNS_RESOLVER_ADDRS="+strings.Join(dnsResolvers, ","))
	}
	return env
}

func isSafeCloudflaredRegion(v string) bool {
	if len(v) == 0 || len(v) > 32 {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if i == 0 && !isAlphaNum {
			return false
		}
		if !isAlphaNum && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func isSafeDNSResolverHost(host string) bool {
	if len(host) == 0 || len(host) > 253 || host[0] == '-' || host[0] == '.' {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		isValid := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-'
		if !isValid {
			return false
		}
	}
	return true
}

func isValidPortNumber(port string) bool {
	if len(port) == 0 || len(port) > 5 {
		return false
	}
	n := 0
	for i := 0; i < len(port); i++ {
		c := port[i]
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
	}
	return n >= 1 && n <= 65535
}

func parseValidDNSResolvers(raw string) []string {
	if raw == "" || isDNSOverrideDisabled(raw) {
		return nil
	}
	var out []string
	for _, entry := range strings.Split(raw, ",") {
		addr := strings.TrimSpace(entry)
		if addr == "" || strings.HasPrefix(addr, "-") || strings.ContainsAny(addr, " \t\r\n\x00") {
			continue
		}
		if ap, err := netip.ParseAddrPort(addr); err == nil {
			out = append(out, ap.String())
			continue
		}
		if ip, err := netip.ParseAddr(addr); err == nil {
			out = append(out, net.JoinHostPort(ip.Unmap().String(), "53"))
			continue
		}
		if host, port, err := net.SplitHostPort(addr); err == nil && isSafeDNSResolverHost(host) && isValidPortNumber(port) {
			out = append(out, net.JoinHostPort(host, port))
		}
	}
	return out
}

// buildTunnelArgs constructs the CLI arguments for running cloudflared.
// In cloudflared CLI:
//   - tunnel options (e.g. --edge-ip-version, --region) must appear before 'run'
//   - run options (e.g. --protocol, --dns-resolver-addrs) must appear after 'run'
func buildTunnelArgs(cfg *config.CloudflareConfig) []string {
	args := []string{"tunnel"}
	if cfg != nil {
		switch v := strings.ToLower(strings.TrimSpace(cfg.EdgeIPVersion)); v {
		case "auto", "4", "6":
			args = append(args, "--edge-ip-version", v)
		}
		if r := strings.TrimSpace(cfg.Region); isSafeCloudflaredRegion(r) {
			args = append(args, "--region", r)
		}
	}
	args = append(args, "run")
	if cfg != nil {
		switch p := strings.ToLower(strings.TrimSpace(cfg.Protocol)); p {
		case "auto", "http2", "quic":
			args = append(args, "--protocol", p)
		}
		for _, addr := range parseValidDNSResolvers(cfg.DNSResolvers) {
			args = append(args, "--dns-resolver-addrs", addr)
		}
	}
	return args
}

// isDNSOverrideDisabled reports whether DNS resolver override is explicitly disabled.
func isDNSOverrideDisabled(val string) bool {
	v := strings.ToLower(strings.TrimSpace(val))
	return v == "none" || v == "off" || v == "disable" || v == "disabled" || v == "system" || v == "0"
}

// isBenignCloudflareLog reports whether a log line is an expected non-fatal transient message.
func isBenignCloudflareLog(line string) bool {
	benignKeywords := []string{
		"context canceled",
		"already connected to this server",
		"Failed to initialize DNS local resolver",
		"Failed to refresh DNS local resolver",
		"ping_group_range",
		"ICMP proxy feature is disabled",
	}
	for _, kw := range benignKeywords {
		if strings.Contains(line, kw) {
			return true
		}
	}
	return false
}

// isRevokedOrDeletedTunnelLog reports whether a cloudflared stderr line indicates the tunnel or its token
// was deleted/revoked on Cloudflare (e.g., reclaimed by stale-tunnel GC after prolonged inactivity).
func isRevokedOrDeletedTunnelLog(line string) bool {
	lower := strings.ToLower(line)
	revokedKeywords := []string{
		"tunnel not found",
		"failed to authenticate",
		"failed to sufficiently authenticate",
		"unauthorized: invalid tunnel",
		"invalid tunnel secret",
		"tunnel has been deleted",
	}
	for _, kw := range revokedKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

