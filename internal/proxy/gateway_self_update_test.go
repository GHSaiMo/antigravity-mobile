package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
	"antigravity-mobile/internal/updater"
)

func TestGatewaySelfUpdate_StatusAndRefresh(t *testing.T) {
	p := &Proxy{}
	p.SetGatewayVersion("1.2.7")
	p.SetSelfRestartFunc(func(string) {}, "exec")
	p.selfUpdateCapFn = func(curVer string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{
			CanUpdate:  true,
			TargetPath: "/usr/local/bin/mgy",
			Dir:        "/usr/local/bin",
		}
	}
	var gotForce bool
	p.selfUpdateCheckFn = func(ctx context.Context, curVer string, force bool) (string, error) {
		gotForce = force
		return "v1.2.8", nil
	}

	// Normal status check
	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if gotForce {
		t.Fatalf("expected force=false without refresh param")
	}
	var st GatewaySelfUpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if !st.OK || st.CurrentVersion != "1.2.7" || st.LatestVersion != "1.2.8" || !st.UpdateAvailable || !st.CanSelfUpdate || st.RestartMode != "exec" || st.State != "idle" {
		t.Fatalf("unexpected status: %+v", st)
	}

	// Force refresh query parameter
	rec = httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update?refresh=1", nil))
	if rec.Code != http.StatusOK || !gotForce {
		t.Fatalf("expected refresh=1 to pass force=true, code=%d gotForce=%v", rec.Code, gotForce)
	}
}

func TestGatewaySelfUpdate_OfflineDegradesGracefully(t *testing.T) {
	p := &Proxy{}
	p.SetGatewayVersion("v1.2.7")
	p.selfUpdateCapFn = func(string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{CanUpdate: false, Reason: "目录无写入权限"}
	}
	p.selfUpdateCheckFn = func(context.Context, string, bool) (string, error) {
		return "", errors.New("network unreachable")
	}

	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 graceful degrade, got %d: %s", rec.Code, rec.Body.String())
	}
	var st GatewaySelfUpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !st.OK || st.CurrentVersion != "1.2.7" || st.UpdateAvailable || st.CanSelfUpdate || st.CannotUpdateReason == "" || st.CheckError == "" {
		t.Fatalf("unexpected degraded status: %+v", st)
	}
}

func TestGatewaySelfUpdate_ApplyGuardsAndLifecycle(t *testing.T) {
	testutil.TempHome(t)

	p := &Proxy{}
	p.SetGatewayVersion("1.2.7")
	p.selfRestartDelay = 10 * time.Millisecond

	// 1. confirm=false rejected with 400
	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":false}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for confirm=false, got %d", rec.Code)
	}

	// 2. Non-writable binary dir rejected with 400
	p.selfUpdateCapFn = func(string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{CanUpdate: false, Reason: "目录 /usr/local/bin 无写入权限"}
	}
	rec = httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true}`)))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "无写入权限") {
		t.Fatalf("expected 400 for non-writable dir, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Successful update progresses and triggers selfRestartFn
	p.selfUpdateCapFn = func(string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{CanUpdate: true, TargetPath: "/tmp/fake-mgy", Dir: "/tmp"}
	}
	var (
		mu             sync.Mutex
		restartedPath  string
		restartDone    = make(chan struct{}, 1)
		releaseRunGate = make(chan struct{})
	)
	p.SetSelfRestartFunc(func(bin string) {
		mu.Lock()
		restartedPath = bin
		mu.Unlock()
		select {
		case restartDone <- struct{}{}:
		default:
		}
	}, "exec")

	p.selfUpdateRunFn = func(ctx context.Context, opts updater.Options) (*updater.Result, error) {
		if opts.OnProgress != nil {
			opts.OnProgress("downloading", "正在下载 v1.2.8...")
		}
		<-releaseRunGate
		if opts.OnProgress != nil {
			opts.OnProgress("replacing", "正在替换网关程序...")
		}
		return &updater.Result{
			CurrentVersion:   "1.2.7",
			LatestVersion:    "1.2.8",
			Tag:              "v1.2.8",
			TargetPath:       "/tmp/fake-mgy",
			Updated:          true,
			ChecksumVerified: true,
		}, nil
	}

	rec = httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("expected 200 accepted, got %d %s", rec.Code, rec.Body.String())
	}

	// Wait briefly for goroutine to enter downloading stage and verify GET reports active state without hitting checkFn
	p.selfUpdateCheckFn = func(context.Context, string, bool) (string, error) {
		t.Errorf("checkLatestSelfTag must not be called while update job is active")
		return "", nil
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rec = httptest.NewRecorder()
		p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
		var st GatewaySelfUpdateStatus
		_ = json.Unmarshal(rec.Body.Bytes(), &st)
		if st.State == "downloading" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Duplicate POST while active is idempotent (200 accepted, no double run)
	rec = httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("expected idempotent 200 for duplicate apply, got %d %s", rec.Code, rec.Body.String())
	}

	close(releaseRunGate)
	select {
	case <-restartDone:
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for selfRestartFn callback")
	}

	mu.Lock()
	gotBin := restartedPath
	mu.Unlock()
	if gotBin != "/tmp/fake-mgy" {
		t.Fatalf("expected restart binary /tmp/fake-mgy, got %q", gotBin)
	}
}

func TestGatewaySelfUpdate_FailureDoesNotRestart(t *testing.T) {
	p := &Proxy{}
	p.SetGatewayVersion("1.2.7")
	p.selfRestartDelay = 5 * time.Millisecond
	p.selfUpdateCapFn = func(string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{CanUpdate: true, TargetPath: "/tmp/fake-mgy", Dir: "/tmp"}
	}
	restarted := false
	p.SetSelfRestartFunc(func(string) { restarted = true }, "exec")
	p.selfUpdateRunFn = func(ctx context.Context, opts updater.Options) (*updater.Result, error) {
		return nil, errors.New("SHA-256 校验失败")
	}
	p.selfUpdateCheckFn = func(context.Context, string, bool) (string, error) {
		return "v1.2.8", nil
	}

	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 accepted, got %d", rec.Code)
	}

	deadline := time.Now().Add(2 * time.Second)
	var st GatewaySelfUpdateStatus
	for time.Now().Before(deadline) {
		rec = httptest.NewRecorder()
		p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
		_ = json.Unmarshal(rec.Body.Bytes(), &st)
		if st.State == "failed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.State != "failed" || !strings.Contains(st.Error, "SHA-256") {
		t.Fatalf("expected failed state with SHA-256 error, got %+v", st)
	}
	if restarted {
		t.Fatalf("selfRestartFn must not be invoked when update fails")
	}
}

func TestGatewaySelfUpdate_ApplyReusesFreshCheckedTag(t *testing.T) {
	testutil.TempHome(t)

	p := &Proxy{}
	p.SetGatewayVersion("1.2.7")
	p.selfUpdateCapFn = func(string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{CanUpdate: true, TargetPath: "/tmp/fake-mgy", Dir: "/tmp"}
	}
	p.selfUpdateCheckFn = func(context.Context, string, bool) (string, error) {
		return "v1.2.8", nil
	}

	gotTargetCh := make(chan string, 1)
	p.selfUpdateRunFn = func(ctx context.Context, opts updater.Options) (*updater.Result, error) {
		gotTargetCh <- opts.TargetVersion
		return &updater.Result{
			CurrentVersion:   "1.2.7",
			LatestVersion:    "1.2.8",
			Tag:              "v1.2.8",
			TargetPath:       "/tmp/fake-mgy",
			Updated:          true,
			ChecksumVerified: true,
		}, nil
	}

	// 1. Status check populates fresh checkedLatestTag.
	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 status check, got %d", rec.Code)
	}

	// 2. Apply should forward the freshly checked tag as TargetVersion to skip duplicate FetchLatestTag.
	rec = httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 apply, got %d %s", rec.Code, rec.Body.String())
	}

	select {
	case gotTarget := <-gotTargetCh:
		if gotTarget != "v1.2.8" {
			t.Fatalf("expected apply to reuse TargetVersion=v1.2.8, got %q", gotTarget)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for selfUpdateRunFn")
	}

	// Wait for the background selfUpdate.run goroutine (including SaveCachedLatestTag) to settle
	// so t.TempDir() cleanup never races with ~/.multigravity writes.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.selfUpdate.mu.Lock()
		st := p.selfUpdate.state
		p.selfUpdate.mu.Unlock()
		if st == "completed" || st == "failed" || st == "restarting" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestGatewaySelfUpdate_StaleActiveJobAutoRecovers(t *testing.T) {
	origTTL := selfUpdateStaleActiveTTL
	selfUpdateStaleActiveTTL = 40 * time.Millisecond
	t.Cleanup(func() { selfUpdateStaleActiveTTL = origTTL })

	p := &Proxy{}
	p.SetGatewayVersion("1.2.7")
	p.selfUpdateCapFn = func(string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{CanUpdate: true, TargetPath: "/tmp/fake-mgy", Dir: "/tmp"}
	}
	p.selfUpdateCheckFn = func(context.Context, string, bool) (string, error) {
		return "v1.2.8", nil
	}

	// Simulate a zombie downloading job that stopped emitting progress well past TTL.
	p.selfUpdate.mu.Lock()
	p.selfUpdate.state = "downloading"
	p.selfUpdate.stageMessage = "正在下载 v1.2.8..."
	p.selfUpdate.updatedAt = time.Now().Add(-200 * time.Millisecond)
	p.selfUpdate.mu.Unlock()

	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var st GatewaySelfUpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if st.State != "failed" || st.Error == "" {
		t.Fatalf("expected stale active job to auto-recover to failed state with error, got %+v", st)
	}

	// Also verify POST /apply auto-heals a zombie job and starts a fresh update run instead of re-attaching.
	p.selfUpdate.mu.Lock()
	p.selfUpdate.state = "downloading"
	p.selfUpdate.updatedAt = time.Now().Add(-200 * time.Millisecond)
	p.selfUpdate.mu.Unlock()

	ranFresh := make(chan struct{}, 1)
	p.selfUpdateRunFn = func(ctx context.Context, opts updater.Options) (*updater.Result, error) {
		ranFresh <- struct{}{}
		return &updater.Result{CurrentVersion: "1.2.7", LatestVersion: "1.2.7", UpToDate: true}, nil
	}
	rec = httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on retry after stale job, got %d %s", rec.Code, rec.Body.String())
	}
	select {
	case <-ranFresh:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected fresh selfUpdateRunFn to launch after stale active job auto-healed")
	}
}

func TestGatewaySelfUpdate_BetaChannelAndInstallMethod(t *testing.T) {
	testutil.TempHome(t)

	p := &Proxy{}
	p.SetGatewayVersion("1.3.3")
	p.selfUpdateCapFn = func(string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{
			CanUpdate:     true,
			TargetPath:    "/tmp/fake-mgy",
			Dir:           "/tmp",
			InstallMethod: "standalone",
		}
	}
	p.selfUpdateCheckFn = func(context.Context, string, bool) (string, error) {
		return "v1.3.3", nil
	}
	p.selfUpdateCheckBetaFn = func(context.Context, string, bool) (string, error) {
		return "v1.3.4-beta.3", nil
	}

	// 1. Default stable check reports up to date on 1.3.3
	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var stStable GatewaySelfUpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &stStable); err != nil {
		t.Fatalf("unmarshal stable: %v", err)
	}
	if stStable.Channel != "stable" || stStable.UpdateAvailable || stStable.InstallMethod != "standalone" {
		t.Fatalf("unexpected stable status: %+v", stStable)
	}

	// 2. Beta channel query detects v1.3.4-beta.3 and links to rolling beta release tag
	rec = httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update?channel=beta", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 beta, got %d: %s", rec.Code, rec.Body.String())
	}
	var stBeta GatewaySelfUpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &stBeta); err != nil {
		t.Fatalf("unmarshal beta: %v", err)
	}
	if stBeta.Channel != "beta" || !stBeta.UpdateAvailable || stBeta.LatestVersion != "1.3.4-beta.3" || !strings.HasSuffix(stBeta.ReleaseURL, "/releases/tag/beta") {
		t.Fatalf("unexpected beta status: %+v", stBeta)
	}

	// 3. Apply with channel=beta sets opts.Beta=true and leaves TargetVersion empty so updater downloads from rolling beta tag
	gotOptsCh := make(chan updater.Options, 1)
	p.selfUpdateRunFn = func(ctx context.Context, opts updater.Options) (*updater.Result, error) {
		gotOptsCh <- opts
		return &updater.Result{
			CurrentVersion:   "1.3.3",
			LatestVersion:    "1.3.4-beta.3",
			Tag:              "v1.3.4-beta.3",
			ReleaseTag:       updater.BetaChannelTag,
			TargetPath:       "/tmp/fake-mgy",
			Updated:          true,
			ChecksumVerified: true,
		}, nil
	}
	rec = httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true,"channel":"beta"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 beta apply, got %d %s", rec.Code, rec.Body.String())
	}
	select {
	case opts := <-gotOptsCh:
		if !opts.Beta || opts.TargetVersion != "" {
			t.Fatalf("expected Beta=true and empty TargetVersion for rolling beta apply, got %+v", opts)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for beta selfUpdateRunFn")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.selfUpdate.mu.Lock()
		st := p.selfUpdate.state
		p.selfUpdate.mu.Unlock()
		if st == "completed" || st == "failed" || st == "restarting" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// 4. GatewayStatus includes gateway_version
	stRec := httptest.NewRecorder()
	p.ServeHTTP(stRec, httptest.NewRequest(http.MethodGet, "/gateway/status", nil))
	if stRec.Code != http.StatusOK {
		t.Fatalf("expected 200 /gateway/status, got %d", stRec.Code)
	}
	var gwStatus GatewayStatus
	if err := json.Unmarshal(stRec.Body.Bytes(), &gwStatus); err != nil {
		t.Fatalf("unmarshal /gateway/status: %v", err)
	}
	if gwStatus.GatewayVersion != "1.3.3" || gwStatus.GatewayArch == "" {
		t.Fatalf("expected gateway_version=1.3.3 and non-empty gateway_arch, got %+v", gwStatus)
	}
}

func TestGatewaySelfUpdate_HubHeadlessAndContainer(t *testing.T) {
	p := &Proxy{}
	p.SetGatewayVersion("1.3.6")
	p.SetUpstreamLaunchConfig(UpstreamLaunchConfig{Headless: true})
	p.selfUpdateCapFn = func(string) updater.SelfUpdateCapability {
		return updater.SelfUpdateCapability{
			CanUpdate:     false,
			InstallMethod: "container",
			Reason:        "Running inside a container. Update the container image and restart.",
		}
	}
	p.selfUpdateCheckFn = func(context.Context, string, bool) (string, error) {
		return "v1.3.7", nil
	}

	rec := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/self/update", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	var st GatewaySelfUpdateStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !st.HubHeadless || st.CanSelfUpdate || st.InstallMethod != "container" || !st.UpdateAvailable {
		t.Fatalf("unexpected headless container status: %+v", st)
	}

	// POST /gateway/self/update/apply must fail closed with clear container guidance (400).
	recApply := httptest.NewRecorder()
	p.HandleGatewaySelfUpdate(recApply, httptest.NewRequest(http.MethodPost, "/gateway/self/update/apply", strings.NewReader(`{"confirm":true}`)))
	if recApply.Code != http.StatusBadRequest || !strings.Contains(recApply.Body.String(), "container") {
		t.Fatalf("expected 400 with container guidance, got %d %s", recApply.Code, recApply.Body.String())
	}
}
