package inspector

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

// CLISupervisorState describes the current lifecycle state of the managed Antigravity CLI daemon.
type CLISupervisorState string

const (
	CLISupervisorIdle          CLISupervisorState = "idle"
	CLISupervisorStandby       CLISupervisorState = "standby"
	CLISupervisorStarting      CLISupervisorState = "starting"
	CLISupervisorRunning       CLISupervisorState = "running"
	CLISupervisorBinaryMissing CLISupervisorState = "binary_missing"
	CLISupervisorPaused        CLISupervisorState = "paused"
	CLISupervisorStopped       CLISupervisorState = "stopped"
)

// CLISupervisorStatus is a snapshot of the managed CLI supervisor suitable for banners/diagnostics.
type CLISupervisorStatus struct {
	State                CLISupervisorState
	PID                  int
	BinaryPath           string
	LastError            string
	ExternalConflictPIDs []int
}

// CLISupervisorConfig configures a CLISupervisor.
type CLISupervisorConfig struct {
	// BinaryPath optionally overrides automatic lookup of `agy` / `antigravity-cli`.
	BinaryPath string
	// ServerMode selects the managed subprocess command:
	//   - "remote-control" (default): `agy --csrf_token=<uuid> remote-control serve`
	//   - "local": `agy --csrf_token=<uuid> server run` (agy v1.6.0+ shared local server without cloud tunnel)
	// When empty, falls back to MGY_CLI_SERVER_MODE (default "remote-control").
	ServerMode string
	// PreferCLI indicates the user explicitly requested CLI mode (e.g. `mgy -cli` or
	// MGY_PREFER_TARGET=cli). When true, CLISupervisor launches a managed CLI instance even if
	// a Desktop App instance is currently running (unless a healthy CLI instance is already active).
	PreferCLI bool
	// Inspector is the UpstreamDiscoverer to notify and coordinate with.
	Inspector UpstreamDiscoverer
}

type cliManagedProcess interface {
	PID() int
	Wait() error
	Stop(timeout time.Duration) error
	RecentOutput() string
}

// tailBuffer retains the most recent maxBytes written by a child process without blocking writes.
type tailBuffer struct {
	mu       sync.Mutex
	maxBytes int
	buf      []byte
}

func newTailBuffer(maxBytes int) *tailBuffer {
	if maxBytes <= 0 {
		maxBytes = 4096
	}
	return &tailBuffer{maxBytes: maxBytes}
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) >= b.maxBytes {
		b.buf = append(b.buf[:0], p[len(p)-b.maxBytes:]...)
		return len(p), nil
	}
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.maxBytes {
		drop := len(b.buf) - b.maxBytes
		copy(b.buf, b.buf[drop:])
		b.buf = b.buf[:b.maxBytes]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

type osCLIManagedProcess struct {
	cmd      *exec.Cmd
	output   *tailBuffer
	waitDone chan struct{}
	waitErr  error
	waitOnce sync.Once
}

func normalizeCLIServerMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "local", "server", "shared", "shared-server":
		return "local"
	case "remote-control", "remote_control", "rc":
		return "remote-control"
	default:
		return ""
	}
}

func startOSCLIProcess(binaryPath, csrfToken string) (cliManagedProcess, error) {
	return startOSCLIProcessWithMode(binaryPath, csrfToken, "remote-control")
}

func startOSCLIProcessWithMode(binaryPath, csrfToken, serverMode string) (cliManagedProcess, error) {
	var args []string
	if normalizeCLIServerMode(serverMode) == "local" {
		args = []string{"--csrf_token=" + csrfToken, "server", "run"}
	} else {
		args = []string{"--csrf_token=" + csrfToken, "remote-control", "serve"}
	}
	cmd := exec.Command(binaryPath, args...)
	prepareCLICommand(cmd)
	out := newTailBuffer(4096)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.Stdin = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &osCLIManagedProcess{
		cmd:      cmd,
		output:   out,
		waitDone: make(chan struct{}),
	}
	go p.runWait()
	return p, nil
}

func (p *osCLIManagedProcess) runWait() {
	p.waitOnce.Do(func() {
		p.waitErr = p.cmd.Wait()
		close(p.waitDone)
	})
}

func (p *osCLIManagedProcess) PID() int {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *osCLIManagedProcess) Wait() error {
	<-p.waitDone
	return p.waitErr
}

func (p *osCLIManagedProcess) Stop(timeout time.Duration) error {
	return stopCLIProcess(p.cmd, p.waitDone, timeout)
}

func (p *osCLIManagedProcess) RecentOutput() string {
	if p == nil || p.output == nil {
		return ""
	}
	return p.output.String()
}

// CLISupervisor manages a child `agy --csrf_token=<random-uuid> remote-control serve` process
// so Antigravity CLI users (especially on Windows where `agy remote-control start` may not write
// daemon/*.json and keeps its CSRF token in memory) can connect automatically without manual flags.
type CLISupervisor struct {
	cfg CLISupervisorConfig

	mu                   sync.Mutex
	state                CLISupervisorState
	activePID            int
	activeToken          string
	binaryPath           string
	lastErr              string
	externalConflictPIDs []int
	activeProc           cliManagedProcess
	loggedMiss           bool
	paused               bool

	startOnce sync.Once
	stopOnce  sync.Once
	cancel    context.CancelFunc
	doneCh    chan struct{}
	wakeupCh  chan struct{}
	reloadCh  chan struct{}
	pauseCh   chan struct{}

	// Optional test seams (nil in production).
	resolveBinaryFn   func(explicit string) (string, error)
	startProcessFn    func(binaryPath, csrfToken string) (cliManagedProcess, error)
	tokenGenFn        func() (string, error)
	lookupCmdlineFn   func(pid int) string
	cliLockPIDFn      func() int
	probeDelays       []time.Duration
	backoffSteps      []time.Duration
	stableWindow      time.Duration
	standbyTick       time.Duration
	missingTick       time.Duration
	stopTimeout       time.Duration
	externalBootGrace time.Duration
}

// NewCLISupervisor constructs a CLISupervisor. Call Start(ctx) to begin supervision and Stop() on shutdown.
func NewCLISupervisor(cfg CLISupervisorConfig) *CLISupervisor {
	return &CLISupervisor{
		cfg:               cfg,
		state:             CLISupervisorIdle,
		doneCh:            make(chan struct{}),
		wakeupCh:          make(chan struct{}, 1),
		reloadCh:          make(chan struct{}, 1),
		pauseCh:           make(chan struct{}, 1),
		probeDelays:       []time.Duration{250 * time.Millisecond, 600 * time.Millisecond, 1200 * time.Millisecond, 2200 * time.Millisecond, 3800 * time.Millisecond},
		backoffSteps:      []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second, 30 * time.Second, 60 * time.Second},
		stableWindow:      30 * time.Second,
		standbyTick:       10 * time.Second,
		missingTick:       60 * time.Second,
		stopTimeout:       3 * time.Second,
		externalBootGrace: 1500 * time.Millisecond,
	}
}

// ManagedCandidate returns the currently running managed CLI process metadata for Inspector,
// or nil when no managed process is active.
func (s *CLISupervisor) ManagedCandidate() *ManagedCandidate {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	pid := s.activePID
	tok := s.activeToken
	s.mu.Unlock()
	if pid <= 0 || tok == "" {
		return nil
	}
	return &ManagedCandidate{
		PID:        pid,
		CSRFToken:  tok,
		AppDataDir: defaultCLIDataDir(),
		IsCLI:      true,
	}
}

// Status returns a snapshot of the supervisor's state for startup banners and diagnostics.
func (s *CLISupervisor) Status() CLISupervisorStatus {
	if s == nil {
		return CLISupervisorStatus{State: CLISupervisorIdle}
	}
	s.mu.Lock()
	st := CLISupervisorStatus{
		State:                s.state,
		PID:                  s.activePID,
		BinaryPath:           s.binaryPath,
		LastError:            s.lastErr,
		ExternalConflictPIDs: cloneIntSlice(s.externalConflictPIDs),
	}
	s.mu.Unlock()

	if (st.State == CLISupervisorRunning || st.State == CLISupervisorStarting) && s.cfg.Inspector != nil {
		if rep, ok := s.cfg.Inspector.(ExternalCLIConflictReporter); ok {
			live := rep.ExternalCLIMissingCSRFPIDs()
			if st.PID > 0 && len(live) > 0 {
				filtered := make([]int, 0, len(live))
				for _, pid := range live {
					if pid != st.PID {
						filtered = append(filtered, pid)
					}
				}
				live = filtered
			}
			st.ExternalConflictPIDs = live
		}
	}
	return st
}

// Start begins supervising the managed Antigravity CLI process in the background.
// Safe to call once; subsequent calls are no-ops.
func (s *CLISupervisor) Start(parentCtx context.Context) {
	if s == nil {
		return
	}
	s.startOnce.Do(func() {
		if parentCtx == nil {
			parentCtx = context.Background()
		}
		ctx, cancel := context.WithCancel(parentCtx)
		s.mu.Lock()
		s.cancel = cancel
		s.mu.Unlock()

		if s.cfg.Inspector != nil {
			s.cfg.Inspector.OnUpdate(func(info InstanceInfo) {
				if !info.IsHealthy {
					s.notifyWakeup()
				}
			})
		}

		go s.runLoop(ctx)
	})
}

// Stop terminates the supervision loop and cleanly shuts down any managed CLI child process.
// Safe to call multiple times, including if Start was never called.
func (s *CLISupervisor) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		s.mu.Lock()
		cancel := s.cancel
		started := cancel != nil
		s.mu.Unlock()

		if cancel != nil {
			cancel()
		}
		if started {
			<-s.doneCh
		}
		s.mu.Lock()
		s.state = CLISupervisorStopped
		s.activePID = 0
		s.activeToken = ""
		s.externalConflictPIDs = nil
		s.activeProc = nil
		s.mu.Unlock()
	})
}

// Wakeup immediately wakes the supervision loop from paused, standby, backoff, or missing-binary
// sleep so an on-demand launch request can start the managed CLI without waiting for the next tick.
func (s *CLISupervisor) Wakeup() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.paused = false
	if s.state == CLISupervisorPaused {
		s.state = CLISupervisorIdle
	}
	select {
	case <-s.pauseCh:
	default:
	}
	s.mu.Unlock()
	s.notifyWakeup()
}

// PauseManaged stops any currently running mgy-managed CLI child process and parks the supervision
// loop in CLISupervisorPaused so it will not auto-restart the CLI until Wakeup() is called.
// Returns (true, nil) when a managed CLI child was running and has been stopped, or (false, nil)
// when no managed CLI process was active (e.g. standby/idle while Desktop was running; the
// supervisor still enters paused state to avoid auto-spawning a fallback CLI right after Desktop quits).
func (s *CLISupervisor) PauseManaged(ctx context.Context) (bool, error) {
	if s == nil {
		return false, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.Lock()
	s.paused = true
	started := s.cancel != nil
	alreadyStopped := s.state == CLISupervisorStopped
	hadManaged := s.activeProc != nil || s.state == CLISupervisorRunning || s.state == CLISupervisorStarting
	if !started && !alreadyStopped {
		s.state = CLISupervisorPaused
	}
	if started && !alreadyStopped {
		select {
		case s.pauseCh <- struct{}{}:
		default:
		}
	}
	s.mu.Unlock()

	if !started || alreadyStopped {
		return false, nil
	}

	s.notifyWakeup()

	if !hadManaged {
		return false, nil
	}

	waitTimeout := s.stopTimeout + 2*time.Second
	if waitTimeout < 4*time.Second {
		waitTimeout = 4 * time.Second
	}
	deadline := time.NewTimer(waitTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()

	for {
		s.mu.Lock()
		done := s.activeProc == nil && (s.state == CLISupervisorPaused || s.state == CLISupervisorStopped)
		s.mu.Unlock()
		if done {
			s.forceScanInspector()
			return true, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-deadline.C:
			return false, ErrDesktopStopTimedOut
		case <-ticker.C:
		}
	}
}

func (s *CLISupervisor) isPaused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// RestartManaged gracefully restarts the currently running mgy-managed CLI child process
// (with zero backoff) so it reloads updated CLI configuration such as settings.json.
// Returns true if a managed running process was signaled to restart, or false if no managed
// process is currently active (e.g. standby/external daemon).
func (s *CLISupervisor) RestartManaged() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	running := s.state == CLISupervisorRunning && s.activePID > 0 && s.activeProc != nil
	if running {
		select {
		case s.reloadCh <- struct{}{}:
		default:
		}
	}
	s.mu.Unlock()
	return running
}

// PreferCLI reports whether this supervisor is configured to prefer Antigravity CLI over Desktop.
func (s *CLISupervisor) PreferCLI() bool {
	if s == nil {
		return false
	}
	return s.preferCLI()
}

func (s *CLISupervisor) notifyWakeup() {
	select {
	case s.wakeupCh <- struct{}{}:
	default:
	}
}

func (s *CLISupervisor) preferCLI() bool {
	return s.cfg.PreferCLI || preferredTarget() == "cli"
}

func (s *CLISupervisor) lookupCmdline(pid int) string {
	if pid <= 0 {
		return ""
	}
	if s.lookupCmdlineFn != nil {
		return s.lookupCmdlineFn(pid)
	}
	m := lookupProcessCmdlinesBatch([]int{pid})
	return strings.TrimSpace(m[pid])
}

func isCLIDataDirPath(dir string) bool {
	cleaned := strings.ToLower(filepath.ToSlash(filepath.Clean(strings.TrimSpace(dir))))
	return strings.HasSuffix(cleaned, "/antigravity-cli") || cleaned == "antigravity-cli"
}

func (s *CLISupervisor) hasSuitableExistingUpstream() bool {
	if s.cfg.Inspector == nil {
		return false
	}
	cur := s.cfg.Inspector.Current()
	if cur == nil || !cur.IsHealthy || cur.Port <= 0 {
		return false
	}
	if !s.preferCLI() {
		return true
	}
	s.mu.Lock()
	activePID := s.activePID
	s.mu.Unlock()
	if activePID > 0 && cur.PID == activePID {
		return true
	}
	if cur.IsCLI || cur.FromCLIServer {
		return true
	}
	if isCLIDataDirPath(cur.AppDataDir) {
		return true
	}
	if cmdline := s.lookupCmdline(cur.PID); cmdline != "" {
		if isAntigravityCLIBase(ExtractCmdExecutableBase(cmdline)) {
			return true
		}
	}
	return false
}

func (s *CLISupervisor) resolveBinary() (string, error) {
	if s.resolveBinaryFn != nil {
		return s.resolveBinaryFn(s.cfg.BinaryPath)
	}
	return ResolveCLIBinary(s.cfg.BinaryPath)
}

func (s *CLISupervisor) effectiveServerMode() string {
	if m := normalizeCLIServerMode(s.cfg.ServerMode); m != "" {
		return m
	}
	if m := normalizeCLIServerMode(config.GetCLIServerMode()); m != "" {
		return m
	}
	return "remote-control"
}

func (s *CLISupervisor) startProcess(binaryPath, token string) (cliManagedProcess, error) {
	if s.startProcessFn != nil {
		return s.startProcessFn(binaryPath, token)
	}
	return startOSCLIProcessWithMode(binaryPath, token, s.effectiveServerMode())
}

// readLiveCLIServerLockPID inspects <cliDataDir>/daemon/cli-server.lock (written by agy v1.6.0+
// while booting or running a shared local CLI server / remote-control daemon) and returns the
// owning PID if that process is still alive and is an Antigravity CLI process.
func (s *CLISupervisor) readLiveCLIServerLockPID() int {
	if s.cliLockPIDFn != nil {
		return s.cliLockPIDFn()
	}
	cliDir := defaultCLIDataDir()
	if cliDir == "" {
		return 0
	}
	lockPath := filepath.Join(cliDir, "daemon", "cli-server.lock")
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 || !pidAlive(pid) {
		return 0
	}
	if cmdline := s.lookupCmdline(pid); cmdline != "" && !IsAntigravityCLIProcess("", cmdline) {
		return 0
	}
	return pid
}

func (s *CLISupervisor) forceScanInspector() {
	if s.cfg.Inspector == nil {
		return
	}
	if br, ok := s.cfg.Inspector.(BackoffResetter); ok {
		br.ResetBackoff()
	}
	if fs, ok := s.cfg.Inspector.(ForceScanner); ok {
		fs.ForceScan()
		return
	}
	s.cfg.Inspector.Scan()
}

// waitForExternalCLIServerStartup checks whether an external agy v1.6.0+ server/daemon is
// already publishing or just about to publish daemon/cli-server.json so CLISupervisor can
// attach cleanly and enter standby instead of spawning a second split-brain agy process.
func (s *CLISupervisor) waitForExternalCLIServerStartup(ctx context.Context, conflictPIDs []int) bool {
	if s.cfg.Inspector == nil {
		return false
	}
	lockPID := s.readLiveCLIServerLockPID()
	cliDir := defaultCLIDataDir()
	hasCLIServerJSON := false
	if cliDir != "" {
		if st, err := os.Stat(filepath.Join(cliDir, "daemon", cliServerDiscoveryFilename)); err == nil && st.Mode().IsRegular() {
			hasCLIServerJSON = true
		}
	}
	if !hasCLIServerJSON && lockPID <= 0 && len(conflictPIDs) == 0 {
		return false
	}

	// First try an immediate scan in case cli-server.json was just written between poll ticks.
	s.forceScanInspector()
	if s.hasSuitableExistingUpstream() {
		return true
	}

	// If an external agy holds cli-server.lock (or is booting without cli-server.json yet),
	// wait briefly once for cli-server.json to finish publishing before deciding to spawn.
	if lockPID > 0 && s.externalBootGrace > 0 {
		if !sleepOrWake(ctx, s.externalBootGrace, s.wakeupCh) {
			return false
		}
		s.forceScanInspector()
		if s.hasSuitableExistingUpstream() {
			return true
		}
	}
	return false
}

func (s *CLISupervisor) generateToken() (string, error) {
	if s.tokenGenFn != nil {
		return s.tokenGenFn()
	}
	return generateRandomUUIDv4()
}

func (s *CLISupervisor) detectExternalCLIConflicts(excludePID int) []int {
	if s.cfg.Inspector == nil {
		return nil
	}
	rep, ok := s.cfg.Inspector.(ExternalCLIConflictReporter)
	if !ok {
		return nil
	}
	pids := rep.RefreshExternalCLIMissingCSRFPIDs(excludePID)
	s.mu.Lock()
	s.externalConflictPIDs = cloneIntSlice(pids)
	s.mu.Unlock()
	return pids
}

func (s *CLISupervisor) runLoop(ctx context.Context) {
	var probeWG sync.WaitGroup
	defer func() {
		probeWG.Wait()
		close(s.doneCh)
	}()

	failCount := 0
	skipExistingCheck := false
	for {
		if ctx.Err() != nil {
			return
		}

		if s.isPaused() {
			s.mu.Lock()
			if s.paused {
				s.state = CLISupervisorPaused
				s.lastErr = ""
				s.externalConflictPIDs = nil
			}
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-s.wakeupCh:
				continue
			}
		}

		if skipExistingCheck {
			skipExistingCheck = false
		} else if s.hasSuitableExistingUpstream() {
			s.mu.Lock()
			s.state = CLISupervisorStandby
			s.lastErr = ""
			s.externalConflictPIDs = nil
			s.mu.Unlock()

			if !sleepOrWake(ctx, s.standbyTick, s.wakeupCh) {
				return
			}
			continue
		}

		binPath, err := s.resolveBinary()
		if err != nil {
			s.mu.Lock()
			s.state = CLISupervisorBinaryMissing
			s.binaryPath = ""
			s.lastErr = err.Error()
			shouldLog := !s.loggedMiss
			s.loggedMiss = true
			s.mu.Unlock()

			if shouldLog {
				slog.Warn("[CLI-Supervisor] ⚠️  未找到 Antigravity CLI (agy / antigravity-cli)，无法自动托管启动；请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY", "err", err)
			}
			if !sleepOrWake(ctx, s.missingTick, s.wakeupCh) {
				return
			}
			continue
		}

		token, err := s.generateToken()
		if err != nil || strings.TrimSpace(token) == "" {
			slog.Warn("[CLI-Supervisor] ⚠️  生成随机 CSRF Token 失败", "err", err)
			if !sleepOrWake(ctx, s.backoffDelay(failCount), s.wakeupCh) {
				return
			}
			failCount++
			continue
		}

		conflictPIDs := s.detectExternalCLIConflicts(0)
		if s.waitForExternalCLIServerStartup(ctx, conflictPIDs) {
			s.mu.Lock()
			s.state = CLISupervisorStandby
			s.lastErr = ""
			s.externalConflictPIDs = nil
			s.mu.Unlock()
			failCount = 0
			if !sleepOrWake(ctx, s.standbyTick, s.wakeupCh) {
				return
			}
			continue
		}
		if ctx.Err() != nil {
			return
		}
		conflictPIDs = s.detectExternalCLIConflicts(0)

		s.mu.Lock()
		s.state = CLISupervisorStarting
		s.binaryPath = binPath
		s.lastErr = ""
		s.loggedMiss = false
		s.externalConflictPIDs = cloneIntSlice(conflictPIDs)
		s.mu.Unlock()

		proc, err := s.startProcess(binPath, token)
		if err != nil {
			s.mu.Lock()
			s.state = CLISupervisorIdle
			s.lastErr = err.Error()
			s.mu.Unlock()

			delay := s.backoffDelay(failCount)
			failCount++
			slog.Warn("[CLI-Supervisor] ⚠️  启动托管 Antigravity CLI 失败，稍后重试", "binary", binPath, "retry_in", delay, "err", err)
			if !sleepOrWake(ctx, delay, s.wakeupCh) {
				return
			}
			continue
		}

		pid := proc.PID()
		startedAt := time.Now()
		s.mu.Lock()
		if s.paused {
			s.mu.Unlock()
			_ = proc.Stop(s.stopTimeout)
			failCount = 0
			continue
		}
		// Discard any reload/pause tokens left over from an earlier process generation
		// before publishing the newly spawned process as CLISupervisorRunning.
		select {
		case <-s.reloadCh:
		default:
		}
		select {
		case <-s.pauseCh:
		default:
		}
		s.state = CLISupervisorRunning
		s.activePID = pid
		s.activeToken = token
		s.activeProc = proc
		s.externalConflictPIDs = cloneIntSlice(conflictPIDs)
		s.mu.Unlock()

		launchCmdLabel := "agy remote-control serve"
		if s.effectiveServerMode() == "local" {
			launchCmdLabel = "agy server run"
		}
		slog.Info(fmt.Sprintf("[CLI-Supervisor] 🚀 已自动托管启动 Antigravity CLI (%s)", launchCmdLabel), "pid", pid, "binary", filepath.Base(binPath))
		if len(conflictPIDs) > 0 {
			slog.Warn(
				"[CLI-Supervisor] ⚠️  [双进程分脑警告] 检测到外部已存在无 --csrf_token 的 agy remote-control serve，本次自动托管已启动第 2 个 agy 实例；两个进程共用 ~/.gemini/antigravity-cli/ 但内存状态隔离，可能导致移动端与官方 Remote Control 网页端会话不同步并额外占用内存。请按需二选一：方案 A（mgy 唯一托管）停掉外部旧 agy 服务（如 systemctl --user disable --now / agy remote-control stop），仅保留 mgy 托管进程；方案 B（外部独立托管，重启/升级 mgy 不中断任务）由外部服务传入随机 --csrf_token 运行唯一 agy，并在 ~/.multigravity/.env 配置 MGY_PREFER_TARGET=cli 与 MGY_AUTO_START_CLI=0（详见 docs/agy_cli_guide.md）",
				"external_pids", conflictPIDs,
				"managed_pid", pid,
			)
		}

		// Trigger fast initial probes so Inspector connects within ~1s instead of waiting for backoff.
		probeCtx, cancelProbe := context.WithCancel(ctx)
		probeWG.Add(1)
		go func(pCtx context.Context, pPID int) {
			defer probeWG.Done()
			s.probeUntilConnected(pCtx, pPID)
		}(probeCtx, pid)

		waitCh := make(chan error, 1)
		go func() {
			waitCh <- proc.Wait()
		}()

		var exitErr error
		select {
		case <-ctx.Done():
			cancelProbe()
			_ = proc.Stop(s.stopTimeout)
			waitTimer := time.NewTimer(500 * time.Millisecond)
			select {
			case <-waitCh:
			case <-waitTimer.C:
				slog.Warn("[CLI-Supervisor] Timed out waiting for child Wait() after Stop", "pid", pid)
			}
			waitTimer.Stop()
			s.clearActiveProcess(proc)
			slog.Info("[CLI-Supervisor] 🛑 已停止托管 Antigravity CLI 子进程", "pid", pid)
			return
		case <-s.pauseCh:
			cancelProbe()
			slog.Info("[CLI-Supervisor] ⏸️ 收到远程停止指令，正在优雅停止并暂停托管 Antigravity CLI", "pid", pid)
			_ = proc.Stop(s.stopTimeout)
			waitTimer := time.NewTimer(500 * time.Millisecond)
			select {
			case <-waitCh:
			case <-waitTimer.C:
				slog.Warn("[CLI-Supervisor] Timed out waiting for child Wait() after PauseManaged Stop", "pid", pid)
			}
			waitTimer.Stop()
			s.clearActiveProcess(proc)
			s.mu.Lock()
			if s.paused {
				s.state = CLISupervisorPaused
			}
			s.mu.Unlock()
			failCount = 0
			continue
		case <-s.reloadCh:
			cancelProbe()
			slog.Info("[CLI-Supervisor] 🔄 正在重启托管 Antigravity CLI 子进程以加载最新配置", "pid", pid)
			_ = proc.Stop(s.stopTimeout)
			waitTimer := time.NewTimer(500 * time.Millisecond)
			select {
			case <-waitCh:
			case <-waitTimer.C:
				slog.Warn("[CLI-Supervisor] Timed out waiting for child Wait() after config reload Stop", "pid", pid)
			}
			waitTimer.Stop()
			s.clearActiveProcess(proc)
			failCount = 0
			skipExistingCheck = true
			continue
		case exitErr = <-waitCh:
			cancelProbe()
		}

		uptime := time.Since(startedAt)
		recent := sanitizeCLIOutput(proc.RecentOutput(), token)
		s.clearActiveProcess(proc)

		if ctx.Err() != nil {
			return
		}

		if uptime >= s.stableWindow {
			failCount = 0
		}
		delay := s.backoffDelay(failCount)
		failCount++

		s.mu.Lock()
		if exitErr != nil {
			s.lastErr = exitErr.Error()
		} else {
			s.lastErr = "exited unexpectedly"
		}
		s.mu.Unlock()

		attrs := []any{
			"pid", pid,
			"uptime", uptime.Round(100 * time.Millisecond),
			"retry_in", delay,
		}
		if exitErr != nil {
			attrs = append(attrs, "err", exitErr)
		}
		if recent != "" {
			attrs = append(attrs, "output", recent)
		}
		slog.Warn("[CLI-Supervisor] ⚠️  托管 Antigravity CLI 子进程已退出，准备自动拉起", attrs...)

		if !sleepOrWake(ctx, delay, s.wakeupCh) {
			return
		}
	}
}

func (s *CLISupervisor) clearActiveProcess(proc cliManagedProcess) {
	s.mu.Lock()
	if s.activeProc == proc {
		s.activeProc = nil
		s.activePID = 0
		s.activeToken = ""
		s.externalConflictPIDs = nil
		if s.state == CLISupervisorRunning || s.state == CLISupervisorStarting {
			s.state = CLISupervisorIdle
		}
	}
	s.mu.Unlock()
}

func (s *CLISupervisor) probeUntilConnected(ctx context.Context, pid int) {
	if s.cfg.Inspector == nil || pid <= 0 {
		return
	}
	for _, d := range s.probeDelays {
		timer := time.NewTimer(d)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if ctx.Err() != nil {
			return
		}
		if cur := s.cfg.Inspector.Current(); cur != nil && cur.IsHealthy && cur.PID == pid {
			return
		}
		if br, ok := s.cfg.Inspector.(BackoffResetter); ok {
			br.ResetBackoff()
		}
		if fs, ok := s.cfg.Inspector.(ForceScanner); ok {
			if info := fs.ForceScan(); info != nil && info.IsHealthy && info.PID == pid {
				return
			}
		} else if info := s.cfg.Inspector.Scan(); info != nil && info.IsHealthy && info.PID == pid {
			return
		}
	}
}

func (s *CLISupervisor) backoffDelay(failCount int) time.Duration {
	if len(s.backoffSteps) == 0 {
		return 5 * time.Second
	}
	if failCount < 0 {
		failCount = 0
	}
	if failCount >= len(s.backoffSteps) {
		return s.backoffSteps[len(s.backoffSteps)-1]
	}
	return s.backoffSteps[failCount]
}

func sleepOrWake(ctx context.Context, d time.Duration, wakeup <-chan struct{}) bool {
	if d <= 0 {
		d = 100 * time.Millisecond
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	case <-wakeup:
		return ctx.Err() == nil
	}
}

// sanitizeCLIOutput strips any CSRF token occurrences and trims child stdout/stderr for safe logging.
func sanitizeCLIOutput(raw, token string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if token != "" {
		s = strings.ReplaceAll(s, token, "<REDACTED>")
	}
	s = csrfRegex.ReplaceAllString(s, "--csrf_token=<REDACTED>")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	var kept []string
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln != "" {
			kept = append(kept, ln)
		}
	}
	if len(kept) > 4 {
		kept = kept[len(kept)-4:]
	}
	joined := strings.Join(kept, " | ")
	if len(joined) > 400 {
		joined = "..." + joined[len(joined)-400:]
	}
	return joined
}

// generateRandomUUIDv4 generates a cryptographically random RFC 4122 v4 UUID string.
func generateRandomUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// ResolveCLIBinary locates the Antigravity CLI binary (`agy` or `antigravity-cli`).
// Precedence:
//  1. Explicit path argument (from MGY_CLI_BINARY / MULTIGRAVITY_CLI_BINARY)
//  2. PATH lookup for `agy`, then `antigravity-cli`
//  3. Standard user/system installation paths (helps background services with minimal PATH)
func ResolveCLIBinary(explicit string) (string, error) {
	explicit = strings.Trim(strings.TrimSpace(explicit), `"'`)
	if explicit != "" {
		if strings.ContainsAny(explicit, `/\`) {
			if fi, err := os.Stat(explicit); err == nil && !fi.IsDir() {
				return explicit, nil
			}
			return "", fmt.Errorf("configured CLI binary %q not found", explicit)
		}
		if p, err := exec.LookPath(explicit); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("configured CLI binary %q not found in PATH", explicit)
	}

	for _, name := range []string{"agy", "antigravity-cli"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}

	home, _ := os.UserHomeDir()
	var fallbacks []string
	if runtime.GOOS == "windows" {
		localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
		if home != "" {
			fallbacks = append(fallbacks,
				filepath.Join(home, ".local", "bin", "agy.exe"),
				filepath.Join(home, ".local", "bin", "antigravity-cli.exe"),
				filepath.Join(home, ".antigravity", "bin", "agy.exe"),
			)
		}
		if localAppData != "" {
			fallbacks = append(fallbacks,
				filepath.Join(localAppData, "Microsoft", "WindowsApps", "agy.exe"),
				filepath.Join(localAppData, "Microsoft", "WindowsApps", "antigravity-cli.exe"),
				filepath.Join(localAppData, "Programs", "antigravity-cli", "agy.exe"),
				filepath.Join(localAppData, "Programs", "antigravity-cli", "antigravity-cli.exe"),
			)
		}
	} else {
		if home != "" {
			fallbacks = append(fallbacks,
				filepath.Join(home, ".local", "bin", "agy"),
				filepath.Join(home, ".local", "bin", "antigravity-cli"),
				filepath.Join(home, ".antigravity", "bin", "agy"),
			)
		}
		fallbacks = append(fallbacks,
			"/opt/homebrew/bin/agy",
			"/usr/local/bin/agy",
			"/opt/homebrew/bin/antigravity-cli",
			"/usr/local/bin/antigravity-cli",
		)
	}

	for _, candidate := range fallbacks {
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("agy / antigravity-cli executable not found in PATH or standard directories")
}
