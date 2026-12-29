package inspector

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeManagedProc struct {
	pid      int
	output   string
	exitCh   chan error
	stopOnce sync.Once
	stopped  atomic.Int32
}

func newFakeManagedProc(pid int, output string) *fakeManagedProc {
	return &fakeManagedProc{
		pid:    pid,
		output: output,
		exitCh: make(chan error, 1),
	}
}

func (p *fakeManagedProc) PID() int { return p.pid }

func (p *fakeManagedProc) Wait() error {
	return <-p.exitCh
}

func (p *fakeManagedProc) Stop(time.Duration) error {
	p.stopOnce.Do(func() {
		p.stopped.Add(1)
		select {
		case p.exitCh <- nil:
		default:
		}
	})
	return nil
}

func (p *fakeManagedProc) RecentOutput() string { return p.output }

func TestGenerateRandomUUIDv4(t *testing.T) {
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	u1, err := generateRandomUUIDv4()
	if err != nil {
		t.Fatalf("generateRandomUUIDv4() error: %v", err)
	}
	u2, err := generateRandomUUIDv4()
	if err != nil {
		t.Fatalf("generateRandomUUIDv4() second call error: %v", err)
	}
	if !uuidRe.MatchString(u1) || !uuidRe.MatchString(u2) {
		t.Fatalf("invalid UUIDv4 format: u1=%q u2=%q", u1, u2)
	}
	if u1 == u2 {
		t.Fatalf("expected distinct random UUIDv4 tokens, both were %q", u1)
	}
}

func TestSanitizeCLIOutputRedactsCSRF(t *testing.T) {
	tok := "12345678-aaaa-4bbb-8ccc-1234567890ab"
	raw := "line1\nstarting with --csrf_token=" + tok + "\nraw token leak: " + tok + "\n"
	got := sanitizeCLIOutput(raw, tok)
	if strings.Contains(got, tok) {
		t.Fatalf("sanitizeCLIOutput leaked token: %q", got)
	}
	if !strings.Contains(got, "<REDACTED>") {
		t.Fatalf("expected <REDACTED> marker in %q", got)
	}
}

func TestResolveCLIBinaryExplicit(t *testing.T) {
	tmp := t.TempDir()
	fakeBin := filepath.Join(tmp, "agy")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\n"), 0755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
	got, err := ResolveCLIBinary(fakeBin)
	if err != nil || got != fakeBin {
		t.Fatalf("ResolveCLIBinary(%q) = (%q, %v), want (%q, nil)", fakeBin, got, err, fakeBin)
	}
	if _, err := ResolveCLIBinary(filepath.Join(tmp, "missing-agy")); err == nil {
		t.Fatalf("expected error for missing explicit binary")
	}
}

func TestInspectorCLIMissingCSRFReasonAndEnvFallback(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_UPSTREAM_CSRF_TOKEN", "")
	t.Setenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			Candidates: []processCandidate{
				{PID: 7701, CSRFToken: "", Priority: 3, IsCLI: true},
			},
		}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 7701 {
			return []int{54321}, nil
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool {
		return port == 54321 && token == "env-secret-token-1234"
	}

	// Without MGY_UPSTREAM_CSRF_TOKEN, a listening agy process without --csrf_token
	// must report ReasonCLIMissingCSRF rather than generic ReasonLSNotReady.
	if info := insp.Scan(); info != nil {
		t.Fatalf("expected Scan() = nil when token missing, got %+v", info)
	}
	if reason := insp.LastFailureReason(); reason != ReasonCLIMissingCSRF {
		t.Fatalf("LastFailureReason() = %q, want %q", reason, ReasonCLIMissingCSRF)
	}

	// Setting MGY_UPSTREAM_CSRF_TOKEN lets Inspector authenticate and tag ~/.gemini/antigravity-cli.
	t.Setenv("MGY_UPSTREAM_CSRF_TOKEN", "env-secret-token-1234")
	insp.ResetBackoff()
	info := insp.ForceScan()
	if info == nil || !info.IsHealthy || info.PID != 7701 || info.Port != 54321 {
		t.Fatalf("expected successful connect via MGY_UPSTREAM_CSRF_TOKEN, got %+v", info)
	}
	wantCLIDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if info.AppDataDir != wantCLIDir {
		t.Fatalf("AppDataDir = %q, want %q", info.AppDataDir, wantCLIDir)
	}
	if reason := insp.LastFailureReason(); reason != ReasonNone {
		t.Fatalf("expected ReasonNone after connect, got %q", reason)
	}
}

func TestCLISupervisorLaunchesAndConnectsManagedCLI(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	var (
		mu          sync.Mutex
		launchedBin string
		launchedTok string
		fakeProc    *fakeManagedProc
	)

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 8801 {
			return []int{58801}, nil
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool {
		mu.Lock()
		wantTok := launchedTok
		mu.Unlock()
		return port == 58801 && wantTok != "" && token == wantTok
	}

	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
		Inspector: insp,
	})
	sup.probeDelays = []time.Duration{20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond}
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.startProcessFn = func(bin, tok string) (cliManagedProcess, error) {
		p := newFakeManagedProc(8801, "")
		mu.Lock()
		launchedBin = bin
		launchedTok = tok
		fakeProc = p
		mu.Unlock()
		return p, nil
	}

	insp.SetManagedCandidateProvider(sup.ManagedCandidate)
	sup.Start(context.Background())

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.PID == 8801 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	cur := insp.Current()
	if cur == nil || !cur.IsHealthy || cur.PID != 8801 || cur.Port != 58801 {
		t.Fatalf("expected Inspector to connect to managed CLI PID 8801, got %+v", cur)
	}
	mu.Lock()
	gotBin, gotTok, proc := launchedBin, launchedTok, fakeProc
	mu.Unlock()
	if gotBin != "/mock/bin/agy" || gotTok == "" || cur.CSRFToken != gotTok {
		t.Fatalf("unexpected launch details: bin=%q tok=%q connectedTok=%q", gotBin, gotTok, cur.CSRFToken)
	}
	if cur.AppDataDir != filepath.Join(tmpHome, ".gemini", "antigravity-cli") {
		t.Fatalf("AppDataDir = %q, want cli data dir", cur.AppDataDir)
	}

	sup.Stop()
	if proc.stopped.Load() != 1 {
		t.Fatalf("expected managed process Stop() called once, got %d", proc.stopped.Load())
	}
	if st := sup.Status(); st.State != CLISupervisorStopped || st.PID != 0 {
		t.Fatalf("unexpected status after Stop(): %+v", st)
	}
}

func TestCLISupervisorPreferCLIOverridesDesktopApp(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	desktopDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(desktopDaemonDir, 0700); err != nil {
		t.Fatalf("mkdir desktop daemon: %v", err)
	}
	raw, _ := json.Marshal(daemonDiscoveryInfo{
		PID:       9001,
		HTTPSPort: 59001,
		CSRFToken: "desktop-tok",
		LSVersion: "2.37.0",
	})
	if err := os.WriteFile(filepath.Join(desktopDaemonDir, "hub_59001.json"), raw, 0600); err != nil {
		t.Fatalf("write hub file: %v", err)
	}

	oldOverride := daemonDirOverride
	daemonDirOverride = ""
	defer func() { daemonDirOverride = oldOverride }()

	var managedTok atomic.Value
	managedTok.Store("")

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{}
	}
	insp.lookupCmdlinesFn = func(pids []int) map[int]string {
		out := map[int]string{}
		for _, pid := range pids {
			if pid == 9001 {
				out[pid] = `/Applications/Antigravity.app/Contents/Resources/bin/language_server --host_bridge_url=http://127.0.0.1:1234`
			}
		}
		return out
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 9002 {
			return []int{59002}, nil
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool {
		if port == 59001 && token == "desktop-tok" {
			return true
		}
		mt, _ := managedTok.Load().(string)
		return port == 59002 && mt != "" && token == mt
	}

	// Initial scan connects to running Desktop App before CLI supervisor launches.
	if info := insp.Scan(); info == nil || info.PID != 9001 {
		t.Fatalf("expected initial scan to connect Desktop PID 9001, got %+v", info)
	}

	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
		Inspector: insp,
	})
	sup.probeDelays = []time.Duration{20 * time.Millisecond, 50 * time.Millisecond}
	sup.lookupCmdlineFn = func(pid int) string {
		if pid == 9001 {
			return `/Applications/Antigravity.app/Contents/Resources/bin/language_server --host_bridge_url=http://127.0.0.1:1234`
		}
		return ""
	}
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.startProcessFn = func(_ string, tok string) (cliManagedProcess, error) {
		managedTok.Store(tok)
		return newFakeManagedProc(9002, ""), nil
	}

	insp.SetManagedCandidateProvider(sup.ManagedCandidate)
	sup.Start(context.Background())
	defer sup.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.PID == 9002 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	cur := insp.Current()
	if cur == nil || !cur.IsHealthy || cur.PID != 9002 {
		t.Fatalf("expected managed CLI PID 9002 to preempt Desktop App under MGY_PREFER_TARGET=cli, got %+v", cur)
	}

	// Subsequent periodic Scan must stay sticky on managed CLI and NOT bounce back to Desktop App.
	if again := insp.Scan(); again == nil || again.PID != 9002 {
		t.Fatalf("expected subsequent Scan() to keep managed CLI PID 9002, got %+v", again)
	}
}

func TestCLISupervisorStandbyWhenDesktopHealthyAndNotPreferringCLI(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "")
	t.Setenv("MULTIGRAVITY_PREFER_TARGET", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	var desktopAlive atomic.Bool
	desktopAlive.Store(true)

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	insp.findCandidatesFn = func(context.Context) processScanResult {
		if desktopAlive.Load() {
			return processScanResult{
				Candidates: []processCandidate{{PID: 7101, CSRFToken: "desk-tok", Priority: 10, IsCLI: false}},
			}
		}
		return processScanResult{}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		switch pid {
		case 7101:
			return []int{57101}, nil
		case 7102:
			return []int{57102}, nil
		}
		return nil, nil
	}
	var managedTok atomic.Value
	managedTok.Store("")
	insp.verifyPortFn = func(port int, token string) bool {
		if port == 57101 && token == "desk-tok" {
			return desktopAlive.Load()
		}
		mt, _ := managedTok.Load().(string)
		return port == 57102 && mt != "" && token == mt
	}

	if info := insp.Scan(); info == nil || info.PID != 7101 {
		t.Fatalf("expected initial connect to Desktop PID 7101, got %+v", info)
	}

	var starts atomic.Int32
	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: false,
		Inspector: insp,
	})
	sup.standbyTick = 200 * time.Millisecond
	sup.probeDelays = []time.Duration{20 * time.Millisecond, 50 * time.Millisecond}
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.startProcessFn = func(_ string, tok string) (cliManagedProcess, error) {
		starts.Add(1)
		managedTok.Store(tok)
		return newFakeManagedProc(7102, ""), nil
	}

	insp.SetManagedCandidateProvider(sup.ManagedCandidate)
	sup.Start(context.Background())
	defer sup.Stop()

	time.Sleep(100 * time.Millisecond)
	if starts.Load() != 0 {
		t.Fatalf("expected supervisor to stay in standby while Desktop App is healthy, got %d starts", starts.Load())
	}
	if st := sup.Status(); st.State != CLISupervisorStandby {
		t.Fatalf("Status().State = %q, want %q", st.State, CLISupervisorStandby)
	}

	// Desktop App shuts down -> next Scan marks unhealthy -> supervisor wakes up and launches CLI.
	desktopAlive.Store(false)
	insp.Scan()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.PID == 7102 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if cur := insp.Current(); cur == nil || !cur.IsHealthy || cur.PID != 7102 {
		t.Fatalf("expected supervisor to fail over to managed CLI PID 7102 after Desktop quit, got %+v", cur)
	}
}

func TestCLISupervisorRestartsAfterCrashAndHandlesMissingBinary(t *testing.T) {
	// 1. Missing binary enters BinaryMissing without panicking.
	supMiss := NewCLISupervisor(CLISupervisorConfig{PreferCLI: true})
	supMiss.missingTick = 500 * time.Millisecond
	supMiss.resolveBinaryFn = func(string) (string, error) { return "", errors.New("not found") }
	supMiss.Start(context.Background())

	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if supMiss.Status().State == CLISupervisorBinaryMissing {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := supMiss.Status(); st.State != CLISupervisorBinaryMissing {
		t.Fatalf("Status().State = %q, want %q", st.State, CLISupervisorBinaryMissing)
	}
	supMiss.Stop()

	// 2. Crash recovery restarts subprocess after backoff.
	var starts atomic.Int32
	firstProc := newFakeManagedProc(6101, "fatal: temporary lock")
	secondProc := newFakeManagedProc(6102, "")

	sup := NewCLISupervisor(CLISupervisorConfig{PreferCLI: true})
	sup.backoffSteps = []time.Duration{25 * time.Millisecond}
	sup.probeDelays = nil
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.startProcessFn = func(string, string) (cliManagedProcess, error) {
		if starts.Add(1) == 1 {
			return firstProc, nil
		}
		return secondProc, nil
	}
	sup.Start(context.Background())
	defer sup.Stop()

	// Wait for first launch, then simulate crash.
	deadline = time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if sup.Status().PID == 6101 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	firstProc.exitCh <- errors.New("exit status 1")

	deadline = time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if sup.Status().PID == 6102 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := sup.Status(); st.PID != 6102 || st.State != CLISupervisorRunning {
		t.Fatalf("expected restart to PID 6102, got %+v", st)
	}
}

func TestCLISupervisorDoesNotDuplicateHealthyExternalCLI(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			Candidates: []processCandidate{{PID: 7501, CSRFToken: "ext-cli-tok", Priority: 24, IsCLI: true}},
		}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		if pid == 7501 {
			return []int{57501}, nil
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool {
		return port == 57501 && token == "ext-cli-tok"
	}

	if info := insp.Scan(); info == nil || info.PID != 7501 {
		t.Fatalf("expected initial connect to external CLI PID 7501, got %+v", info)
	}

	var starts atomic.Int32
	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
		Inspector: insp,
	})
	sup.standbyTick = 200 * time.Millisecond
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.startProcessFn = func(string, string) (cliManagedProcess, error) {
		starts.Add(1)
		return newFakeManagedProc(7502, ""), nil
	}
	sup.Start(context.Background())
	defer sup.Stop()

	time.Sleep(100 * time.Millisecond)
	if starts.Load() != 0 {
		t.Fatalf("expected supervisor not to duplicate an already healthy external CLI, got %d starts", starts.Load())
	}
	if st := sup.Status(); st.State != CLISupervisorStandby {
		t.Fatalf("Status().State = %q, want %q", st.State, CLISupervisorStandby)
	}
}

func TestCLISupervisorReportsExternalConflictAndAutoClearsWhenStopped(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_UPSTREAM_CSRF_TOKEN", "")
	t.Setenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	var externalAlive atomic.Bool
	externalAlive.Store(true)

	var managedTok atomic.Value
	managedTok.Store("")

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	insp.findCandidatesFn = func(context.Context) processScanResult {
		if externalAlive.Load() {
			return processScanResult{
				Candidates: []processCandidate{
					{PID: 7901, CSRFToken: "", Priority: 3, IsCLI: true},
				},
			}
		}
		return processScanResult{}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		switch pid {
		case 7901:
			return []int{57901}, nil
		case 7902:
			return []int{57902}, nil
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool {
		mt, _ := managedTok.Load().(string)
		return port == 57902 && mt != "" && token == mt
	}

	// 1. Initial scan detects the external tokenless agy process and records its PID.
	if info := insp.Scan(); info != nil {
		t.Fatalf("expected nil on initial scan with tokenless external agy, got %+v", info)
	}
	if reason := insp.LastFailureReason(); reason != ReasonCLIMissingCSRF {
		t.Fatalf("LastFailureReason() = %q, want %q", reason, ReasonCLIMissingCSRF)
	}
	if got := insp.ExternalCLIMissingCSRFPIDs(); len(got) != 1 || got[0] != 7901 {
		t.Fatalf("ExternalCLIMissingCSRFPIDs() = %v, want [7901]", got)
	}

	// 2. Starting CLISupervisor connects to managed PID 7902 while preserving the split-brain conflict PID 7901.
	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
		Inspector: insp,
	})
	sup.probeDelays = []time.Duration{20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond}
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.startProcessFn = func(_ string, tok string) (cliManagedProcess, error) {
		managedTok.Store(tok)
		return newFakeManagedProc(7902, ""), nil
	}

	insp.SetManagedCandidateProvider(sup.ManagedCandidate)
	sup.Start(context.Background())
	defer sup.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.PID == 7902 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	cur := insp.Current()
	if cur == nil || !cur.IsHealthy || cur.PID != 7902 {
		t.Fatalf("expected managed CLI PID 7902 connected, got %+v", cur)
	}

	st := sup.Status()
	if len(st.ExternalConflictPIDs) != 1 || st.ExternalConflictPIDs[0] != 7901 {
		t.Fatalf("sup.Status().ExternalConflictPIDs = %v, want [7901]", st.ExternalConflictPIDs)
	}

	// 3. Once the external tokenless agy exits, periodic healthy-path recheck clears the conflict automatically.
	externalAlive.Store(false)
	insp.mu.Lock()
	insp.lastExternalCLIRefreshAt = time.Now().Add(-35 * time.Second)
	insp.mu.Unlock()

	if again := insp.Scan(); again == nil || again.PID != 7902 {
		t.Fatalf("expected Scan() to stay connected on PID 7902, got %+v", again)
	}
	if got := insp.ExternalCLIMissingCSRFPIDs(); len(got) != 0 {
		t.Fatalf("expected ExternalCLIMissingCSRFPIDs() cleared after external exit, got %v", got)
	}
	if st2 := sup.Status(); len(st2.ExternalConflictPIDs) != 0 {
		t.Fatalf("expected sup.Status().ExternalConflictPIDs cleared, got %v", st2.ExternalConflictPIDs)
	}
}

func TestInspectorExternalConflictExcludesDaemonAndAccessDenied(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_UPSTREAM_CSRF_TOKEN", "")
	t.Setenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	cliDaemonDir := filepath.Join(tmpHome, ".gemini", "antigravity-cli", "daemon")
	if err := os.MkdirAll(cliDaemonDir, 0700); err != nil {
		t.Fatalf("mkdir cli daemon: %v", err)
	}
	raw, _ := json.Marshal(daemonDiscoveryInfo{
		PID:       9101,
		HTTPSPort: 59101,
		CSRFToken: "daemon-backed-token",
	})
	if err := os.WriteFile(filepath.Join(cliDaemonDir, "ls_59101.json"), raw, 0600); err != nil {
		t.Fatalf("write daemon file: %v", err)
	}

	oldOverride := daemonDirOverride
	daemonDirOverride = cliDaemonDir
	defer func() { daemonDirOverride = oldOverride }()

	insp := NewInspector(5 * time.Second)
	insp.lookupCmdlinesFn = func(pids []int) map[int]string {
		return map[int]string{
			9101: "/usr/local/bin/agy remote-control serve",
		}
	}
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{
			AccessDenied: true,
			Candidates: []processCandidate{
				{PID: 9101, CSRFToken: "", Priority: 3, IsCLI: true},              // daemon-backed -> excluded
				{PID: 9102, CSRFToken: "", Priority: 0, IsCLI: true},              // UAC access denied fallback -> excluded
				{PID: 9103, CSRFToken: "has-token", Priority: 4, IsCLI: true},     // has --csrf_token -> excluded
				{PID: 9104, CSRFToken: "", Priority: 3, IsCLI: false},             // Desktop LS -> excluded
				{PID: 9106, CSRFToken: "", Priority: 3, IsCLI: true},              // external tokenless CLI -> included
				{PID: 9105, CSRFToken: "", Priority: 3, IsCLI: true},              // external tokenless CLI -> included
				{PID: 9105, CSRFToken: "", Priority: 3, IsCLI: true},              // duplicate -> deduplicated
			},
		}
	}

	got := insp.RefreshExternalCLIMissingCSRFPIDs(0)
	if len(got) != 2 || got[0] != 9105 || got[1] != 9106 {
		t.Fatalf("RefreshExternalCLIMissingCSRFPIDs(0) = %v, want [9105 9106]", got)
	}
}

func TestCLISupervisorRestartManaged(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	var (
		mu       sync.Mutex
		starts   int
		tokens   = map[int]string{}
		firstP   = newFakeManagedProc(8201, "")
		secondP  = newFakeManagedProc(8202, "")
		firstUp  atomic.Bool
		secondUp atomic.Bool
	)

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		switch pid {
		case 8201:
			if firstUp.Load() {
				return []int{58201}, nil
			}
		case 8202:
			if secondUp.Load() {
				return []int{58202}, nil
			}
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool {
		mu.Lock()
		defer mu.Unlock()
		switch port {
		case 58201:
			return firstUp.Load() && tokens[8201] != "" && token == tokens[8201]
		case 58202:
			return secondUp.Load() && tokens[8202] != "" && token == tokens[8202]
		default:
			return false
		}
	}

	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
		Inspector: insp,
	})
	// Deliberately long backoff & standby ticks to prove RestartManaged bypasses both.
	sup.backoffSteps = []time.Duration{30 * time.Second}
	sup.standbyTick = 30 * time.Second
	sup.probeDelays = []time.Duration{15 * time.Millisecond, 30 * time.Millisecond, 60 * time.Millisecond}
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.cliLockPIDFn = func() int { return 0 }
	sup.lookupCmdlineFn = func(int) string { return "" }
	sup.startProcessFn = func(_ string, tok string) (cliManagedProcess, error) {
		mu.Lock()
		starts++
		n := starts
		mu.Unlock()
		if n == 1 {
			mu.Lock()
			tokens[8201] = tok
			mu.Unlock()
			firstUp.Store(true)
			return firstP, nil
		}
		mu.Lock()
		tokens[8202] = tok
		mu.Unlock()
		firstUp.Store(false)
		secondUp.Store(true)
		return secondP, nil
	}

	// Before Start (idle), RestartManaged must return false.
	if sup.RestartManaged() {
		t.Fatalf("expected RestartManaged() == false before Start")
	}

	insp.SetManagedCandidateProvider(sup.ManagedCandidate)
	sup.Start(context.Background())
	defer sup.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.PID == 8201 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if cur := insp.Current(); cur == nil || cur.PID != 8201 {
		t.Fatalf("expected Inspector connected to initial managed CLI PID 8201, got %+v", cur)
	}

	// Trigger live reload while Inspector.Current() still points to PID 8201.
	// Supervisor must NOT enter standby or sleep for backoff; it must immediately stop 8201,
	// spawn 8202, and re-attach Inspector to 8202.
	if !sup.RestartManaged() {
		t.Fatalf("expected RestartManaged() == true while managed PID 8201 is running")
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.PID == 8202 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if firstP.stopped.Load() != 1 {
		t.Fatalf("expected initial managed proc PID 8201 to be stopped once, got %d", firstP.stopped.Load())
	}
	if st := sup.Status(); st.State != CLISupervisorRunning || st.PID != 8202 {
		t.Fatalf("expected supervisor running PID 8202 after RestartManaged, got %+v", st)
	}
	if cur := insp.Current(); cur == nil || !cur.IsHealthy || cur.PID != 8202 || cur.Port != 58202 {
		t.Fatalf("expected Inspector re-attached to PID 8202 after RestartManaged, got %+v", cur)
	}
}

func TestCLISupervisorPauseManagedAndWakeup(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	var (
		mu      sync.Mutex
		starts  int
		tokens  = map[int]string{}
		firstP  = newFakeManagedProc(8301, "")
		secondP = newFakeManagedProc(8302, "")
		firstUp atomic.Bool
		secUp   atomic.Bool
	)

	insp := NewInspector(5 * time.Second)
	insp.forceScanCooldown = 0
	insp.lookupCmdlinesFn = func([]int) map[int]string { return nil }
	insp.findCandidatesFn = func(context.Context) processScanResult {
		return processScanResult{}
	}
	insp.findPortsFn = func(_ context.Context, pid int) ([]int, error) {
		switch pid {
		case 8301:
			if firstUp.Load() {
				return []int{58301}, nil
			}
		case 8302:
			if secUp.Load() {
				return []int{58302}, nil
			}
		}
		return nil, nil
	}
	insp.verifyPortFn = func(port int, token string) bool {
		mu.Lock()
		defer mu.Unlock()
		switch port {
		case 58301:
			return firstUp.Load() && tokens[8301] != "" && token == tokens[8301]
		case 58302:
			return secUp.Load() && tokens[8302] != "" && token == tokens[8302]
		default:
			return false
		}
	}

	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
		Inspector: insp,
	})
	sup.backoffSteps = []time.Duration{20 * time.Millisecond}
	sup.standbyTick = 25 * time.Millisecond
	sup.probeDelays = []time.Duration{15 * time.Millisecond, 30 * time.Millisecond}
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.cliLockPIDFn = func() int { return 0 }
	sup.startProcessFn = func(_ string, tok string) (cliManagedProcess, error) {
		mu.Lock()
		starts++
		n := starts
		mu.Unlock()
		if n == 1 {
			mu.Lock()
			tokens[8301] = tok
			mu.Unlock()
			firstUp.Store(true)
			return firstP, nil
		}
		mu.Lock()
		tokens[8302] = tok
		mu.Unlock()
		secUp.Store(true)
		return secondP, nil
	}

	insp.SetManagedCandidateProvider(sup.ManagedCandidate)
	sup.Start(context.Background())
	defer sup.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := sup.Status(); st.State == CLISupervisorRunning && st.PID == 8301 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if st := sup.Status(); st.State != CLISupervisorRunning || st.PID != 8301 {
		t.Fatalf("expected running PID 8301 before PauseManaged, got %+v", st)
	}

	// PauseManaged stops the running child and prevents auto-restart across multiple ticks.
	firstUp.Store(false)
	stopped, err := sup.PauseManaged(context.Background())
	if err != nil || !stopped {
		t.Fatalf("PauseManaged() = (%v, %v), want (true, nil)", stopped, err)
	}
	if firstP.stopped.Load() != 1 {
		t.Fatalf("expected PID 8301 stopped once, got %d", firstP.stopped.Load())
	}
	time.Sleep(120 * time.Millisecond)
	mu.Lock()
	startsWhilePaused := starts
	mu.Unlock()
	if startsWhilePaused != 1 {
		t.Fatalf("CLISupervisor auto-restarted while paused: starts=%d, want 1", startsWhilePaused)
	}
	if st := sup.Status(); st.State != CLISupervisorPaused || st.PID != 0 {
		t.Fatalf("expected CLISupervisorPaused with PID 0, got %+v", st)
	}

	// Wakeup resumes supervision and starts PID 8302.
	sup.Wakeup()
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := sup.Status(); st.State == CLISupervisorRunning && st.PID == 8302 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if st := sup.Status(); st.State != CLISupervisorRunning || st.PID != 8302 {
		t.Fatalf("expected running PID 8302 after Wakeup, got %+v", st)
	}
}

type blockingForceScanInspector struct {
	enteredOnce sync.Once
	entered     chan struct{}
	release     chan struct{}
}

func (b *blockingForceScanInspector) Current() *InstanceInfo      { return nil }
func (b *blockingForceScanInspector) Scan() *InstanceInfo         { return nil }
func (b *blockingForceScanInspector) Start()                      {}
func (b *blockingForceScanInspector) Stop()                       {}
func (b *blockingForceScanInspector) OnUpdate(func(InstanceInfo)) {}
func (b *blockingForceScanInspector) ForceScan() *InstanceInfo {
	b.enteredOnce.Do(func() { close(b.entered) })
	<-b.release
	return nil
}

func TestCLISupervisorStaleReloadSignalDoesNotDoubleRestart(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	var (
		mu      sync.Mutex
		starts  int
		firstP  = newFakeManagedProc(8401, "")
		secondP = newFakeManagedProc(8402, "")
		thirdP  = newFakeManagedProc(8403, "")
	)

	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
	})
	sup.backoffSteps = []time.Duration{15 * time.Millisecond}
	sup.standbyTick = 25 * time.Millisecond
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.cliLockPIDFn = func() int { return 0 }
	sup.startProcessFn = func(_ string, _ string) (cliManagedProcess, error) {
		mu.Lock()
		starts++
		n := starts
		mu.Unlock()
		switch n {
		case 1:
			return firstP, nil
		case 2:
			// Simulate a stale reload token left in reloadCh from an earlier RestartManaged()
			// call that raced with firstP exiting via waitCh.
			select {
			case sup.reloadCh <- struct{}{}:
			default:
			}
			return secondP, nil
		default:
			return thirdP, nil
		}
	}

	sup.Start(context.Background())
	defer sup.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := sup.Status(); st.State == CLISupervisorRunning && st.PID == 8401 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := sup.Status(); st.State != CLISupervisorRunning || st.PID != 8401 {
		t.Fatalf("expected initial PID 8401 running, got %+v", st)
	}

	// Crash firstP so runLoop starts secondP (while a stale reload token is buffered).
	firstP.exitCh <- errors.New("exit status 1")

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := sup.Status(); st.State == CLISupervisorRunning && st.PID == 8402 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := sup.Status(); st.State != CLISupervisorRunning || st.PID != 8402 {
		t.Fatalf("expected PID 8402 running after crash recovery, got %+v", st)
	}

	time.Sleep(80 * time.Millisecond)
	mu.Lock()
	gotStarts := starts
	mu.Unlock()
	if gotStarts != 2 || secondP.stopped.Load() != 0 {
		t.Fatalf("stale reloadCh token caused spurious double restart: starts=%d secondStopped=%d", gotStarts, secondP.stopped.Load())
	}
}

func TestCLISupervisorStopWaitsForProbeGoroutine(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_PREFER_TARGET", "cli")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "")

	oldOverride := daemonDirOverride
	daemonDirOverride = filepath.Join(tmpHome, "empty-daemon")
	defer func() { daemonDirOverride = oldOverride }()

	insp := &blockingForceScanInspector{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	t.Cleanup(func() {
		select {
		case <-insp.release:
		default:
			close(insp.release)
		}
	})

	proc := newFakeManagedProc(8501, "")
	sup := NewCLISupervisor(CLISupervisorConfig{
		PreferCLI: true,
		Inspector: insp,
	})
	sup.probeDelays = []time.Duration{5 * time.Millisecond}
	sup.resolveBinaryFn = func(string) (string, error) { return "/mock/bin/agy", nil }
	sup.cliLockPIDFn = func() int { return 0 }
	sup.startProcessFn = func(_ string, _ string) (cliManagedProcess, error) {
		return proc, nil
	}

	sup.Start(context.Background())

	select {
	case <-insp.entered:
	case <-time.After(2 * time.Second):
		sup.Stop()
		t.Fatal("probeUntilConnected never entered ForceScan")
	}

	stopDone := make(chan struct{})
	go func() {
		sup.Stop()
		close(stopDone)
	}()

	select {
	case <-stopDone:
		t.Fatal("Stop() returned while probeUntilConnected goroutine was still executing ForceScan")
	case <-time.After(60 * time.Millisecond):
	}

	close(insp.release)
	select {
	case <-stopDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop() did not finish after probeUntilConnected returned")
	}
}

func TestCLISupervisorHasSuitableExistingUpstream_AgyHubVsCLI(t *testing.T) {
	t.Setenv("MGY_PREFER_TARGET", "cli")

	cases := []struct {
		name    string
		info    *InstanceInfo
		cmdline string
		want    bool
	}{
		{
			name: "IDE agy --hub is not a suitable CLI upstream",
			info: &InstanceInfo{
				PID:        9101,
				Port:       59101,
				IsHealthy:  true,
				IsCLI:      false,
				AppDataDir: "/Users/alice/.gemini/antigravity",
			},
			cmdline: `/Users/alice/.gemini/bin/agy --hub --hub-port=59101 --app_data_dir=antigravity`,
			want:    false,
		},
		{
			name: "Windows IDE agy.exe --hub is not a suitable CLI upstream",
			info: &InstanceInfo{
				PID:        9102,
				Port:       59102,
				IsHealthy:  true,
				IsCLI:      false,
				AppDataDir: `C:\Users\alice\.gemini\antigravity`,
			},
			cmdline: `"C:\Users\alice\.gemini\bin\agy.exe" --hub --hub-port=59102 --app_data_dir=antigravity`,
			want:    false,
		},
		{
			name: "agy remote-control serve is suitable CLI upstream via cmdline",
			info: &InstanceInfo{
				PID:       9103,
				Port:      59103,
				IsHealthy: true,
				IsCLI:     false,
			},
			cmdline: `/usr/local/bin/agy --csrf_token=abc remote-control serve`,
			want:    true,
		},
		{
			name: "agy --csrf_token is suitable CLI upstream via cmdline",
			info: &InstanceInfo{
				PID:       9104,
				Port:      59104,
				IsHealthy: true,
				IsCLI:     false,
			},
			cmdline: `/usr/local/bin/agy --csrf_token=abc`,
			want:    true,
		},
		{
			name: "agy server run is suitable CLI upstream via cmdline",
			info: &InstanceInfo{
				PID:       9105,
				Port:      59105,
				IsHealthy: true,
				IsCLI:     false,
			},
			cmdline: `/usr/local/bin/agy server run`,
			want:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			insp := NewInspector(time.Hour)
			insp.update(tc.info)

			sup := NewCLISupervisor(CLISupervisorConfig{
				PreferCLI: true,
				Inspector: insp,
			})
			sup.lookupCmdlineFn = func(pid int) string {
				if pid == tc.info.PID {
					return tc.cmdline
				}
				return ""
			}
			if got := sup.hasSuitableExistingUpstream(); got != tc.want {
				t.Fatalf("hasSuitableExistingUpstream() = %v, want %v", got, tc.want)
			}
		})
	}
}




