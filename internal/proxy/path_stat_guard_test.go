package proxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func hookLocalPathStatGuardForTest(
	t *testing.T,
	timeout time.Duration,
	goosOverride string,
	statFn func(string) (os.FileInfo, error),
	lstatFn func(string) (os.FileInfo, error),
) {
	t.Helper()
	g := defaultLocalPathStatGuard
	g.mu.Lock()
	prevStat := g.statFn
	prevLstat := g.lstatFn
	prevTimeout := g.timeout
	prevGOOS := g.goosOverride
	g.statFn = statFn
	g.lstatFn = lstatFn
	g.timeout = timeout
	g.goosOverride = goosOverride
	g.flights = nil
	g.stalledScopes = nil
	g.mu.Unlock()

	t.Cleanup(func() {
		g.mu.Lock()
		g.statFn = prevStat
		g.lstatFn = prevLstat
		g.timeout = prevTimeout
		g.goosOverride = prevGOOS
		g.flights = nil
		g.stalledScopes = nil
		g.mu.Unlock()
	})
}

func TestTCCProtectedScopeForOS(t *testing.T) {
	home := "/Users/alice"
	cases := []struct {
		name string
		goos string
		path string
		want string
	}{
		{
			name: "darwin documents child",
			goos: "darwin",
			path: "/Users/alice/Documents/my-repo",
			want: "tcc:documents:/users/alice/documents",
		},
		{
			name: "darwin documents root",
			goos: "darwin",
			path: "/Users/alice/Documents",
			want: "tcc:documents:/users/alice/documents",
		},
		{
			name: "darwin desktop child case insensitive",
			goos: "darwin",
			path: "/Users/alice/DESKTOP/app/.git",
			want: "tcc:desktop:/users/alice/desktop",
		},
		{
			name: "darwin downloads child",
			goos: "darwin",
			path: "/Users/alice/Downloads/sample",
			want: "tcc:downloads:/users/alice/downloads",
		},
		{
			name: "darwin icloud drive",
			goos: "darwin",
			path: "/Users/alice/Library/Mobile Documents/com~apple~CloudDocs/proj",
			want: "tcc:icloud:/users/alice/library/mobile documents",
		},
		{
			name: "darwin cloudstorage provider",
			goos: "darwin",
			path: "/Users/alice/Library/CloudStorage/OneDrive-Personal/work",
			want: "tcc:cloudstorage:/users/alice/library/cloudstorage/onedrive-personal",
		},
		{
			name: "darwin external volume",
			goos: "darwin",
			path: "/Volumes/WorkSSD/repo",
			want: "tcc:volume:/volumes/workssd",
		},
		{
			name: "darwin non-tcc prefix lookalike",
			goos: "darwin",
			path: "/Users/alice/DocumentsBackup/repo",
			want: "",
		},
		{
			name: "darwin normal projects folder",
			goos: "darwin",
			path: "/Users/alice/Projects/antigravity-mobile",
			want: "",
		},
		{
			name: "linux documents not darwin tcc",
			goos: "linux",
			path: "/Users/alice/Documents/my-repo",
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tccProtectedScopeForOS(tc.goos, home, tc.path); got != tc.want {
				t.Fatalf("tccProtectedScopeForOS(%q, %q, %q) = %q, want %q", tc.goos, home, tc.path, got, tc.want)
			}
		})
	}
}

func TestLocalPathStatGuardDeduplicatesAndRecoversAfterUnblock(t *testing.T) {
	tmpDir := t.TempDir()
	blockedDir := filepath.Join(tmpDir, "blocked-dir")
	okDir := filepath.Join(tmpDir, "ok-dir")
	for _, d := range []string{blockedDir, okDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	release := make(chan struct{})
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	workerDone := make(chan struct{}, 1)
	var blockedCalls atomic.Int32
	var allowNow atomic.Bool

	hookLocalPathStatGuardForTest(t, 40*time.Millisecond, "linux", func(p string) (os.FileInfo, error) {
		if sameLocalPath(p, blockedDir) {
			n := blockedCalls.Add(1)
			if n == 1 && !allowNow.Load() {
				<-release
				defer func() {
					select {
					case workerDone <- struct{}{}:
					default:
					}
				}()
			}
		}
		return os.Stat(p)
	}, nil)

	// 1. Concurrent calls on the same blocked path coalesce onto 1 goroutine and time out quickly.
	start := time.Now()
	const callers = 6
	errs := make([]error, callers)
	var wg sync.WaitGroup
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = statLocalPathBounded(blockedDir)
		}(i)
	}
	wg.Wait()
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("concurrent blocked stats took too long: %v", elapsed)
	}
	for i, err := range errs {
		if !errors.Is(err, errLocalPathStatTimeout) {
			t.Fatalf("caller %d expected errLocalPathStatTimeout, got %v", i, err)
		}
	}
	if got := blockedCalls.Load(); got != 1 {
		t.Fatalf("expected exactly 1 underlying os.Stat call for coalesced blocked path, got %d", got)
	}

	// 2. Repeated polls while still stuck return immediately without spawning more goroutines.
	fastStart := time.Now()
	for i := 0; i < 10; i++ {
		if _, err := statLocalPathBounded(blockedDir); !errors.Is(err, errLocalPathStatTimeout) {
			t.Fatalf("repeat %d expected errLocalPathStatTimeout, got %v", i, err)
		}
	}
	if elapsed := time.Since(fastStart); elapsed > 40*time.Millisecond {
		t.Fatalf("already-stalled path should short-circuit immediately, took %v", elapsed)
	}
	if got := blockedCalls.Load(); got != 1 {
		t.Fatalf("repeat polls spawned extra goroutines: got %d calls, want 1", got)
	}

	// 3. Unrelated healthy path still succeeds immediately.
	if fi, err := statLocalPathBounded(okDir); err != nil || !fi.IsDir() {
		t.Fatalf("healthy sibling path failed: fi=%v err=%v", fi, err)
	}

	// 4. Simulate user clicking "Allow" on the macOS TCC prompt: probe unblocks and subsequent calls succeed.
	allowNow.Store(true)
	releaseOnce()
	select {
	case <-workerDone:
	case <-time.After(time.Second):
		t.Fatalf("blocked worker did not exit after release")
	}

	// Wait briefly for the worker's cleanup (close(fl.done)) to settle before re-statting.
	deadline := time.Now().Add(time.Second)
	for {
		fi, err := statLocalPathBounded(blockedDir)
		if err == nil && fi != nil && fi.IsDir() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected recovery after unblock, got fi=%v err=%v", fi, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLocalPathStatGuardDarwinTCCScopeShortCircuitsSiblings(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	docsA := filepath.Join(tmpHome, "Documents", "repo-a")
	docsB := filepath.Join(tmpHome, "Documents", "repo-b")
	docsAGit := filepath.Join(docsA, ".git")
	healthyProj := filepath.Join(tmpHome, "Projects", "healthy")
	for _, d := range []string{docsA, docsB, docsAGit, healthyProj} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	release := make(chan struct{})
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	var docsStatCalls atomic.Int32
	var docsLstatCalls atomic.Int32
	workerExited := make(chan struct{}, 1)

	hookLocalPathStatGuardForTest(t, 40*time.Millisecond, "darwin", func(p string) (os.FileInfo, error) {
		if sameLocalPath(p, docsA) || sameLocalPath(p, docsB) {
			docsStatCalls.Add(1)
			if sameLocalPath(p, docsA) {
				<-release
				defer func() {
					select {
					case workerExited <- struct{}{}:
					default:
					}
				}()
			}
		}
		return os.Stat(p)
	}, func(p string) (os.FileInfo, error) {
		if sameLocalPath(p, docsAGit) {
			docsLstatCalls.Add(1)
		}
		return os.Lstat(p)
	})

	// 1. First stat in ~/Documents stalls and registers the ~/Documents TCC scope.
	if _, err := statLocalPathBounded(docsA); !errors.Is(err, errLocalPathStatTimeout) {
		t.Fatalf("expected timeout on docsA, got %v", err)
	}
	if got := docsStatCalls.Load(); got != 1 {
		t.Fatalf("expected 1 stat call on docsA, got %d", got)
	}

	// 2. Sibling stat (~/Documents/repo-b) and lstat (~/Documents/repo-a/.git) short-circuit in 0ms with 0 extra syscalls.
	t0 := time.Now()
	if _, err := statLocalPathBounded(docsB); !errors.Is(err, errLocalPathStatTimeout) {
		t.Fatalf("expected TCC-scope short-circuit on docsB, got %v", err)
	}
	if _, err := lstatLocalPathBounded(docsAGit); !errors.Is(err, errLocalPathStatTimeout) {
		t.Fatalf("expected TCC-scope short-circuit on docsA/.git, got %v", err)
	}
	if elapsed := time.Since(t0); elapsed > 30*time.Millisecond {
		t.Fatalf("sibling TCC paths should degrade immediately, took %v", elapsed)
	}
	if docsStatCalls.Load() != 1 || docsLstatCalls.Load() != 0 {
		t.Fatalf("sibling TCC paths should not invoke syscalls while scope is stalled: stat=%d lstat=%d",
			docsStatCalls.Load(), docsLstatCalls.Load())
	}

	// 3. Path outside ~/Documents (~/Projects/healthy) still succeeds normally.
	if fi, err := statLocalPathBounded(healthyProj); err != nil || !fi.IsDir() {
		t.Fatalf("healthy project outside ~/Documents failed: fi=%v err=%v", fi, err)
	}

	// 4. Unblocking docsA clears the TCC scope so docsB immediately succeeds.
	releaseOnce()
	select {
	case <-workerExited:
	case <-time.After(time.Second):
		t.Fatalf("docsA worker did not exit after release")
	}

	deadline := time.Now().Add(time.Second)
	for {
		fi, err := statLocalPathBounded(docsB)
		if err == nil && fi != nil && fi.IsDir() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected docsB to succeed after TCC scope cleared, got fi=%v err=%v", fi, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestBuildWorkspaceResolverSkipsUserDirStatOnHotPath(t *testing.T) {
	tmpHome, _, projDir, _ := isolateGeminiConfigEnv(t)

	docsDir := filepath.Join(tmpHome, "Documents", "tcc-notes")
	docsURI := fileURIForPath(docsDir)
	if err := os.WriteFile(filepath.Join(projDir, "proj-tcc.json"), []byte(fmt.Sprintf(`{
		"id": "proj-tcc",
		"name": "TCC Notes",
		"projectResources": {"resources": [{"folderUri": %q}]}
	}`, docsURI)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "proj-virtual.json"), []byte(`{
		"id": "proj-virtual",
		"name": "Virtual Scratch",
		"projectResources": {}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var userDirStatCalls atomic.Int32
	hookLocalPathStatGuardForTest(t, 40*time.Millisecond, "darwin", func(p string) (os.FileInfo, error) {
		if sameLocalPath(p, docsDir) {
			userDirStatCalls.Add(1)
		}
		return os.Stat(p)
	}, nil)

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	resolve := p.BuildWorkspaceResolver()

	// Even when docsDir does not exist (or would block on TCC), BuildWorkspaceResolver resolves
	// directly from loadGeminiConfigSnapshot() metadata with zero user-directory stat calls.
	if res := resolve("proj-tcc", []string{docsURI}, nil); res.ProjectID != "proj-tcc" || res.WorkspaceName != "TCC Notes" {
		t.Fatalf("resolve by projectId = %+v, want (proj-tcc, TCC Notes)", res)
	}
	if res := resolve("", []string{docsURI}, nil); res.ProjectID != "proj-tcc" || res.WorkspaceName != "TCC Notes" {
		t.Fatalf("resolve by workspaceURI = %+v, want (proj-tcc, TCC Notes)", res)
	}
	if res := resolve("proj-virtual", nil, nil); res.ProjectID != "proj-virtual" || res.WorkspaceName != "Virtual Scratch" {
		t.Fatalf("resolve virtual = %+v, want (proj-virtual, Virtual Scratch)", res)
	}
	if got := userDirStatCalls.Load(); got != 0 {
		t.Fatalf("BuildWorkspaceResolver should not stat user project directories, got %d calls", got)
	}
}

func TestGetAllCascadeTrajectoriesAndProjectsSurviveBlockedTCCPath(t *testing.T) {
	tmpHome, _, projDir, _ := isolateGeminiConfigEnv(t)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	t.Setenv("MGY_INCLUDE_WORKSPACE_CACHE", "true")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	docsProjDir := filepath.Join(tmpHome, "Documents", "locked-project")
	docsWSOnlyDir := filepath.Join(tmpHome, "Documents", "locked-ws-cache")
	healthyProjDir := filepath.Join(tmpHome, "Projects", "healthy-project")
	unregDir := filepath.Join(tmpHome, "Projects", "unregistered-chat-dir")
	for _, d := range []string{docsProjDir, docsWSOnlyDir, healthyProjDir, unregDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	docsProjURI := fileURIForPath(docsProjDir)
	docsWSOnlyURI := fileURIForPath(docsWSOnlyDir)
	healthyProjURI := fileURIForPath(healthyProjDir)
	unregURI := fileURIForPath(unregDir)

	// Write Antigravity 2.0 project configs for both the TCC-blocked folder and the healthy folder.
	if err := os.WriteFile(filepath.Join(projDir, "proj-tcc.json"), []byte(fmt.Sprintf(`{
		"id": "proj-tcc",
		"name": "Locked Documents Project",
		"projectResources": {"resources": [{"folderUri": %q}]}
	}`, docsProjURI)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "proj-healthy.json"), []byte(fmt.Sprintf(`{
		"id": "proj-healthy",
		"name": "Healthy Project",
		"projectResources": {"resources": [{"folderUri": %q}]}
	}`, healthyProjURI)), 0o600); err != nil {
		t.Fatal(err)
	}

	// Also place a TCC-blocked folder in workspaceStorage so fetchProjectsFromWorkspaceStorage is exercised.
	wsSlot := filepath.Join(tmpHome, "AppData", "Roaming", "Antigravity", "User", "workspaceStorage", "slot-tcc")
	if err := os.MkdirAll(wsSlot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsSlot, "workspace.json"), []byte(fmt.Sprintf(`{"folder": %q}`, docsWSOnlyURI)), 0o600); err != nil {
		t.Fatal(err)
	}

	// Simulate an unattended macOS TCC prompt blocking ALL stat & lstat syscalls under ~/Documents.
	docsRoot := filepath.Join(tmpHome, "Documents")
	release := make(chan struct{})
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	var allowDocs atomic.Bool
	var docsBlockedCalls atomic.Int32
	isUnderDocs := func(p string) bool {
		return isPathUnderDirForOS("darwin", p, docsRoot)
	}
	hookLocalPathStatGuardForTest(t, 45*time.Millisecond, "darwin", func(p string) (os.FileInfo, error) {
		if isUnderDocs(p) && !allowDocs.Load() {
			docsBlockedCalls.Add(1)
			<-release
		}
		return os.Stat(p)
	}, func(p string) (os.FileInfo, error) {
		if isUnderDocs(p) && !allowDocs.Load() {
			docsBlockedCalls.Add(1)
			<-release
		}
		return os.Lstat(p)
	})

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			resp := fmt.Sprintf(`{
				"trajectorySummaries": {
					"conv-tcc-assigned": {
						"summary": "Working in Documents",
						"stepCount": 4,
						"status": "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-28T10:00:00Z",
						"trajectoryMetadata": {
							"projectId": "proj-tcc",
							"workspaceUris": [%q]
						}
					},
					"conv-tcc-unassigned": {
						"summary": "Legacy Documents Chat",
						"stepCount": 3,
						"status": "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-28T10:01:00Z",
						"trajectoryMetadata": {
							"workspaceUris": [%q]
						}
					},
					"conv-unregistered": {
						"summary": "Triggers lazyMatchProjectID fallback",
						"stepCount": 2,
						"status": "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-28T10:02:00Z",
						"trajectoryMetadata": {
							"workspaceUris": [%q]
						}
					},
					"conv-healthy": {
						"summary": "Healthy repo chat",
						"stepCount": 5,
						"status": "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-28T10:03:00Z",
						"trajectoryMetadata": {
							"projectId": "proj-healthy",
							"workspaceUris": [%q]
						}
					}
				}
			}`, docsProjURI, docsProjURI, unregURI, healthyProjURI)
			_, _ = w.Write([]byte(resp))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.activePort = port
	p.activeToken = "test-token"

	// 1. GetAllCascadeTrajectories (including concurrent singleflight callers) must complete rapidly
	//    and resolve workspace names for BOTH the TCC-blocked project and healthy project.
	listStart := time.Now()
	var listWG sync.WaitGroup
	listBodies := make([][]byte, 3)
	listCodes := make([]int, 3)
	listWG.Add(3)
	for i := 0; i < 3; i++ {
		go func(idx int) {
			defer listWG.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, req)
			listCodes[idx] = rec.Code
			listBodies[idx] = rec.Body.Bytes()
		}(i)
	}
	listWG.Wait()
	if elapsed := time.Since(listStart); elapsed > 1500*time.Millisecond {
		t.Fatalf("GetAllCascadeTrajectories stalled under TCC block: %v", elapsed)
	}
	for i, code := range listCodes {
		if code != http.StatusOK {
			t.Fatalf("caller %d got status %d: %s", i, code, string(listBodies[i]))
		}
		var out struct {
			TrajectorySummaries map[string]struct {
				WorkspaceName      string `json:"workspaceName"`
				TrajectoryMetadata struct {
					ProjectID string `json:"projectId"`
				} `json:"trajectoryMetadata"`
			} `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(listBodies[i], &out); err != nil {
			t.Fatalf("caller %d unmarshal: %v", i, err)
		}
		if got := out.TrajectorySummaries["conv-tcc-assigned"]; got.WorkspaceName != "Locked Documents Project" || got.TrajectoryMetadata.ProjectID != "proj-tcc" {
			t.Fatalf("caller %d conv-tcc-assigned = %+v, want (Locked Documents Project, proj-tcc)", i, got)
		}
		if got := out.TrajectorySummaries["conv-tcc-unassigned"]; got.WorkspaceName != "Locked Documents Project" || got.TrajectoryMetadata.ProjectID != "proj-tcc" {
			t.Fatalf("caller %d conv-tcc-unassigned = %+v, want (Locked Documents Project, proj-tcc)", i, got)
		}
		if got := out.TrajectorySummaries["conv-healthy"]; got.WorkspaceName != "Healthy Project" || got.TrajectoryMetadata.ProjectID != "proj-healthy" {
			t.Fatalf("caller %d conv-healthy = %+v, want (Healthy Project, proj-healthy)", i, got)
		}
	}

	// 2. GET /gateway/projects must also succeed rapidly, return Healthy Project, and not leak goroutines.
	p.invalidateProjectsListCache()
	projStart := time.Now()
	projRec := httptest.NewRecorder()
	p.ServeHTTP(projRec, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if elapsed := time.Since(projStart); elapsed > 1500*time.Millisecond {
		t.Fatalf("GET /gateway/projects stalled under TCC block: %v", elapsed)
	}
	if projRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/projects status=%d body=%s", projRec.Code, projRec.Body.String())
	}
	var gotProjects []ProjectItem
	if err := json.Unmarshal(projRec.Body.Bytes(), &gotProjects); err != nil {
		t.Fatalf("decode /gateway/projects: %v", err)
	}
	foundHealthy := false
	for _, prj := range gotProjects {
		if prj.ID == "proj-healthy" && prj.Name == "Healthy Project" {
			foundHealthy = true
		}
	}
	if !foundHealthy {
		t.Fatalf("expected Healthy Project in /gateway/projects while ~/Documents is blocked, got %+v", gotProjects)
	}

	// Verify syncDiscoveredWorkspaceRoots also does not stall on TCC-blocked paths.
	syncStart := time.Now()
	syncDiscoveredWorkspaceRoots([]string{docsProjURI, healthyProjURI})
	if elapsed := time.Since(syncStart); elapsed > 150*time.Millisecond {
		t.Fatalf("syncDiscoveredWorkspaceRoots stalled on TCC-blocked path: %v", elapsed)
	}

	// Repeated project refreshes while ~/Documents remains stuck must stay fast and bounded in syscall count.
	callsBeforeRepeat := docsBlockedCalls.Load()
	for i := 0; i < 3; i++ {
		geminiCfgCacheMu.Lock()
		cachedGeminiCfgProjAt = time.Time{}
		geminiCfgCacheMu.Unlock()
		p.invalidateProjectsListCache()
		repeatStart := time.Now()
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("repeat %d status=%d", i, rec.Code)
		}
		if elapsed := time.Since(repeatStart); elapsed > 150*time.Millisecond {
			t.Fatalf("repeat %d /gateway/projects should short-circuit stalled TCC scope, took %v", i, elapsed)
		}
	}
	if got := docsBlockedCalls.Load(); got != callsBeforeRepeat {
		t.Fatalf("repeat polls spawned extra blocked ~/Documents probes: before=%d after=%d", callsBeforeRepeat, got)
	}

	// 3. Simulate user clicking "Allow" on the macOS TCC dialog: late completion clears caches and
	//    fetchProjectsFromGeminiConfig immediately surfaces Locked Documents Project.
	allowDocs.Store(true)
	releaseOnce()
	deadline := time.Now().Add(time.Second)
	for {
		items := fetchProjectsFromGeminiConfig()
		foundDocs := false
		for _, it := range items {
			if it.ID == "proj-tcc" {
				foundDocs = true
				break
			}
		}
		if foundDocs {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected proj-tcc to reappear after TCC unblock, got %+v", items)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLocalStatBatchBoundsDistinctStallsAndPreservesHealthyPaths(t *testing.T) {
	tmpDir := t.TempDir()
	stalled := make([]string, 8)
	for i := range stalled {
		d := filepath.Join(tmpDir, fmt.Sprintf("stalled-%d", i))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		stalled[i] = d
	}
	healthy := make([]string, 3)
	for i := range healthy {
		d := filepath.Join(tmpDir, fmt.Sprintf("healthy-%d", i))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		healthy[i] = d
	}

	release := make(chan struct{})
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	stalledSet := make(map[string]bool, len(stalled))
	for _, s := range stalled {
		stalledSet[canonicalLocalPathKey(s)] = true
	}
	var blockedProbes atomic.Int32
	hookLocalPathStatGuardForTest(t, 35*time.Millisecond, "linux", func(p string) (os.FileInfo, error) {
		if stalledSet[canonicalLocalPathKey(p)] {
			blockedProbes.Add(1)
			<-release
		}
		return os.Stat(p)
	}, nil)

	// 1. 3 distinct non-TCC stalls followed by 3 healthy paths: healthy paths must still succeed.
	batch1 := newLocalStatBatch()
	for i := 0; i < 3; i++ {
		if _, err := batch1.Stat(stalled[i]); !errors.Is(err, errLocalPathStatTimeout) {
			t.Fatalf("stalled[%d] expected timeout, got %v", i, err)
		}
	}
	for i, h := range healthy {
		if fi, err := batch1.Stat(h); err != nil || !fi.IsDir() {
			t.Fatalf("healthy[%d] after 3 stalls failed: fi=%v err=%v", i, fi, err)
		}
	}

	// 2. Circuit breaker caps distinct new slow probes in a single batch once maxDistinctTimeoutsPerBatch is reached.
	batch2 := newLocalStatBatch()
	start := time.Now()
	for i := 3; i < len(stalled); i++ {
		if _, err := batch2.Stat(stalled[i]); !errors.Is(err, errLocalPathStatTimeout) {
			t.Fatalf("stalled[%d] expected timeout, got %v", i, err)
		}
	}
	if elapsed := time.Since(start); elapsed > 400*time.Millisecond {
		t.Fatalf("batch2 exceeded bounded stall budget: %v", elapsed)
	}
	if got := blockedProbes.Load(); got > int32(len(stalled)) {
		t.Fatalf("unexpected duplicate blocked probes: %d", got)
	}
}

func TestFindGitRepoRootFastDegradesAndRecoversOnBlockedLstat(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	blockedRepo := filepath.Join(tmpHome, "Documents", "git-blocked")
	okRepo := filepath.Join(tmpHome, "Projects", "git-ok")
	for _, pair := range []struct {
		dir    string
		branch string
	}{
		{blockedRepo, "feature/tcc"},
		{okRepo, "main"},
	} {
		gitDir := filepath.Join(pair.dir, ".git")
		if err := os.MkdirAll(gitDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/"+pair.branch+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	gitRepoRootFastMu.Lock()
	clear(gitRepoRootFastCache)
	gitRepoRootFastMu.Unlock()
	t.Cleanup(func() {
		gitRepoRootFastMu.Lock()
		clear(gitRepoRootFastCache)
		gitRepoRootFastMu.Unlock()
	})

	release := make(chan struct{})
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	var allow atomic.Bool
	docsRoot := filepath.Join(tmpHome, "Documents")
	hookLocalPathStatGuardForTest(t, 40*time.Millisecond, "darwin", nil, func(p string) (os.FileInfo, error) {
		if isPathUnderDirForOS("darwin", p, docsRoot) && !allow.Load() {
			<-release
		}
		return os.Lstat(p)
	})

	start := time.Now()
	if root, br := findGitRepoRootFast(blockedRepo); root != "" || br != "" {
		t.Fatalf("expected degraded empty git info while blocked, got (%q, %q)", root, br)
	}
	if elapsed := time.Since(start); elapsed > 300*time.Millisecond {
		t.Fatalf("findGitRepoRootFast stalled: %v", elapsed)
	}
	if root, br := findGitRepoRootFast(okRepo); !sameLocalPath(root, okRepo) || br != "main" {
		t.Fatalf("healthy git repo failed: got (%q, %q), want (%q, main)", root, br, okRepo)
	}

	// Unblock and verify late completion invalidates gitRepoRootFastCache so branch detection recovers.
	allow.Store(true)
	releaseOnce()
	deadline := time.Now().Add(time.Second)
	for {
		root, br := findGitRepoRootFast(blockedRepo)
		if sameLocalPath(root, blockedRepo) && br == "feature/tcc" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected git-blocked to recover after unblock, got (%q, %q)", root, br)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFetchProjectsFromStateDBSurvivesBlockedStatAndRecovers(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("APPDATA", filepath.Join(tmpHome, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))

	var dbPath string
	switch runtime.GOOS {
	case "darwin":
		dbPath = filepath.Join(tmpHome, "Library", "Application Support", "Antigravity", "User", "globalStorage", "state.vscdb")
	case "windows":
		dbPath = filepath.Join(tmpHome, "AppData", "Roaming", "Antigravity", "User", "globalStorage", "state.vscdb")
	default:
		dbPath = filepath.Join(tmpHome, ".config", "Antigravity", "User", "globalStorage", "state.vscdb")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}

	blockedDir := filepath.Join(tmpHome, "Documents", "statedb-blocked")
	healthyDir := filepath.Join(tmpHome, "Projects", "statedb-healthy")
	for _, d := range []string{blockedDir, healthyDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	histJSON, err := json.Marshal(map[string]interface{}{
		"entries": []map[string]string{
			{"folderUri": fileURIForPath(blockedDir)},
			{"folderUri": fileURIForPath(healthyDir)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	createdDB := false
	if bin, lookErr := exec.LookPath("sqlite3"); lookErr == nil {
		sqlStmt := fmt.Sprintf(
			"CREATE TABLE ItemTable (key TEXT UNIQUE, value TEXT); INSERT INTO ItemTable(key, value) VALUES('history.recentlyOpenedPathsList', '%s');",
			strings.ReplaceAll(string(histJSON), "'", "''"),
		)
		if out, runErr := exec.Command(bin, dbPath, sqlStmt).CombinedOutput(); runErr == nil {
			createdDB = true
		} else {
			t.Logf("sqlite3 init failed (%v): %s", runErr, string(out))
		}
	}
	if !createdDB {
		if py, lookErr := exec.LookPath("python3"); lookErr == nil {
			pyCode := "import sqlite3, sys; c = sqlite3.connect(sys.argv[1]); c.execute('CREATE TABLE ItemTable (key TEXT UNIQUE, value TEXT)'); c.execute('INSERT INTO ItemTable VALUES (?, ?)', ('history.recentlyOpenedPathsList', sys.argv[2])); c.commit(); c.close()"
			if out, runErr := exec.Command(py, "-c", pyCode, dbPath, string(histJSON)).CombinedOutput(); runErr == nil {
				createdDB = true
			} else {
				t.Logf("python3 sqlite3 init failed (%v): %s", runErr, string(out))
			}
		}
	}
	if !createdDB {
		t.Skip("neither sqlite3 nor python3 available to create test state.vscdb")
	}

	cachedStateDBMu.Lock()
	cachedStateDBPath = ""
	cachedStateDBMTime = time.Time{}
	cachedStateDBItems = nil
	cachedStateDBMu.Unlock()
	t.Cleanup(func() {
		cachedStateDBMu.Lock()
		cachedStateDBPath = ""
		cachedStateDBMTime = time.Time{}
		cachedStateDBItems = nil
		cachedStateDBMu.Unlock()
	})

	release := make(chan struct{})
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			close(release)
		}
	}
	t.Cleanup(releaseOnce)

	var allow atomic.Bool
	hookLocalPathStatGuardForTest(t, 40*time.Millisecond, "darwin", func(p string) (os.FileInfo, error) {
		if sameLocalPath(p, blockedDir) && !allow.Load() {
			<-release
		}
		return os.Stat(p)
	}, nil)

	start := time.Now()
	items := fetchProjectsFromStateDB()
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("fetchProjectsFromStateDB stalled: %v", elapsed)
	}
	if len(items) != 1 || items[0].Name != "statedb-healthy" {
		t.Fatalf("expected only statedb-healthy while blocked, got %+v", items)
	}

	// Unblock and verify cachedStateDBItems is invalidated on late completion.
	allow.Store(true)
	releaseOnce()
	deadline := time.Now().Add(2 * time.Second)
	for {
		items = fetchProjectsFromStateDB()
		if len(items) == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected statedb-blocked to reappear after unblock, got %+v", items)
		}
		time.Sleep(15 * time.Millisecond)
	}
}
