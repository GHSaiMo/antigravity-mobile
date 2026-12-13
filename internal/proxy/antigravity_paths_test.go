package proxy

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestResolveAntigravityPathsCLIFallback(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	cliRoot := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(filepath.Join(cliRoot, "brain", "cid-cli-1"), 0700); err != nil {
		t.Fatalf("mkdir cli brain: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(cliRoot, "annotations"), 0700); err != nil {
		t.Fatalf("mkdir cli annotations: %v", err)
	}
	cliDB := filepath.Join(cliRoot, "conversation_summaries.db")
	if err := os.WriteFile(cliDB, []byte("mock-db"), 0600); err != nil {
		t.Fatalf("write cli db: %v", err)
	}
	cliPlan := filepath.Join(cliRoot, "brain", "cid-cli-1", "implementation_plan.md")
	if err := os.WriteFile(cliPlan, []byte("# Plan"), 0600); err != nil {
		t.Fatalf("write cli plan: %v", err)
	}
	cliAnn := filepath.Join(cliRoot, "annotations", "cid-cli-1.pbtxt")
	if err := os.WriteFile(cliAnn, []byte("title: \"CLI Session\"\n"), 0600); err != nil {
		t.Fatalf("write cli annotation: %v", err)
	}

	// Only ~/.gemini/antigravity-cli exists -> all resolvers fall back to it.
	if got := resolveAntigravityHomeDir(); got != cliRoot {
		t.Fatalf("resolveAntigravityHomeDir() = %q, want %q", got, cliRoot)
	}
	if got := getAntigravityDBPath(); got != cliDB {
		t.Fatalf("getAntigravityDBPath() = %q, want %q", got, cliDB)
	}
	if got := readAnnotationTitle("cid-cli-1"); got != "CLI Session" {
		t.Fatalf("readAnnotationTitle(cid-cli-1) = %q, want %q", got, "CLI Session")
	}

	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)
	if got, err := resolveLocalFilePathExact("/static/artifacts/cid-cli-1/implementation_plan.md", "cid-cli-1"); err != nil || got != cliPlan {
		t.Fatalf("resolveLocalFilePathExact(static artifact) = (%q, %v), want (%q, nil)", got, err, cliPlan)
	}
	if got, err := resolveLocalFilePathExact("implementation_plan.md", "cid-cli-1"); err != nil || got != cliPlan {
		t.Fatalf("resolveLocalFilePathExact(bare filename) = (%q, %v), want (%q, nil)", got, err, cliPlan)
	}

	// When empty ~/.gemini/antigravity also exists, resolveAntigravityHomeDir prefers it,
	// while resolveAntigravitySubPath still finds existing CLI files seamlessly.
	desktopRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	if err := os.MkdirAll(desktopRoot, 0700); err != nil {
		t.Fatalf("mkdir desktop root: %v", err)
	}
	if got := resolveAntigravityHomeDir(); got != desktopRoot {
		t.Fatalf("resolveAntigravityHomeDir() with both dirs = %q, want %q", got, desktopRoot)
	}
	if got := getAntigravityDBPath(); got != cliDB {
		t.Fatalf("getAntigravityDBPath() with empty desktop dir = %q, want CLI fallback %q", got, cliDB)
	}

	// When both have conversation_summaries.db, active discovered AppDataDir takes precedence,
	// and MGY_PREFER_TARGET=cli prefers ~/.gemini/antigravity-cli even before an upstream connects.
	desktopDB := filepath.Join(desktopRoot, "conversation_summaries.db")
	if err := os.WriteFile(desktopDB, []byte("desktop-db"), 0600); err != nil {
		t.Fatalf("write desktop db: %v", err)
	}
	t.Setenv("MGY_PREFER_TARGET", "")
	t.Setenv("MULTIGRAVITY_PREFER_TARGET", "")
	if got := getAntigravityDBPath(); got != desktopDB {
		t.Fatalf("getAntigravityDBPath() with both dbs = %q, want desktop %q", got, desktopDB)
	}
	t.Setenv("MGY_PREFER_TARGET", "cli")
	if got := getAntigravityDBPath(); got != cliDB {
		t.Fatalf("getAntigravityDBPath() with MGY_PREFER_TARGET=cli = %q, want CLI %q", got, cliDB)
	}
	t.Setenv("MGY_PREFER_TARGET", "")
	setActiveAntigravityDataDir(cliRoot)
	if got := getAntigravityDBPath(); got != cliDB {
		t.Fatalf("getAntigravityDBPath() with active CLI upstream = %q, want CLI %q", got, cliDB)
	}

	// Explicit ANTIGRAVITY_APP_DATA_DIR under $HOME overrides desktop/CLI defaults,
	// while an inherited ANTIGRAVITY_APP_DATA_DIR outside $HOME is ignored.
	outsideRoot := t.TempDir()
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", outsideRoot)
	if got := resolveAntigravityHomeDir(); got != cliRoot {
		t.Fatalf("resolveAntigravityHomeDir() with outside ANTIGRAVITY_APP_DATA_DIR = %q, want active CLI %q", got, cliRoot)
	}
	customRoot := filepath.Join(tmpHome, "custom-agy-data")
	if err := os.MkdirAll(customRoot, 0700); err != nil {
		t.Fatalf("mkdir custom root: %v", err)
	}
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", customRoot)
	if got := resolveAntigravityHomeDir(); got != customRoot {
		t.Fatalf("resolveAntigravityHomeDir() with $HOME-scoped env = %q, want %q", got, customRoot)
	}

	// MGY_ANTIGRAVITY_DATA_DIR overrides unconditionally (even outside $HOME).
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", outsideRoot)
	if got := resolveAntigravityHomeDir(); got != outsideRoot {
		t.Fatalf("resolveAntigravityHomeDir() with MGY_ANTIGRAVITY_DATA_DIR = %q, want %q", got, outsideRoot)
	}
}

func TestAntigravityCLISensitivePathsAndAllowlist(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", filepath.Join(tmpHome, "only-this-workspace"))
	t.Setenv("MULTIGRAVITY_ALLOWED_WORKSPACE_ROOTS", "")
	resetWorkspaceRootsForTest()
	t.Cleanup(resetWorkspaceRootsForTest)

	// Artifact under ~/.gemini/antigravity-cli/brain must remain readable even with explicit ALLOWED_WORKSPACE_ROOTS.
	safeArtifact := filepath.Join(tmpHome, ".gemini", "antigravity-cli", "brain", "cid-1", "walkthrough.md")
	if err := os.MkdirAll(filepath.Dir(safeArtifact), 0700); err != nil {
		t.Fatalf("mkdir safe artifact: %v", err)
	}
	if err := os.WriteFile(safeArtifact, []byte("ok"), 0600); err != nil {
		t.Fatalf("write safe artifact: %v", err)
	}
	if !IsSafeReadableFilePath(safeArtifact) {
		t.Fatalf("expected %q to be readable under ~/.gemini/antigravity-cli", safeArtifact)
	}

	// Sensitive CLI files and directories must always be blocked.
	blocked := []string{
		filepath.Join(tmpHome, ".gemini", "antigravity-cli", "daemon", "ls_123.json"),
		filepath.Join(tmpHome, ".gemini", "antigravity-cli", "presence", "session.lock"),
		filepath.Join(tmpHome, ".gemini", "antigravity-cli", "mcp_config.json"),
		filepath.Join(tmpHome, ".gemini", "antigravity-cli", "settings.json"),
		filepath.Join(tmpHome, ".gemini", "antigravity-cli", "antigravity_state.pbtxt"),
		filepath.Join(tmpHome, ".gemini", "antigravity-cli", "agyhub_summaries_proto.pb"),
		filepath.Join(tmpHome, ".gemini", "antigravity-cli", "antigravity-oauth-token"),
		filepath.Join(tmpHome, ".gemini", "antigravity-oauth-token"),
	}
	for _, p := range blocked {
		if IsSafeFilePath(p) || IsSafeReadableFilePath(p) {
			t.Errorf("expected sensitive CLI path %q to be blocked", p)
		}
	}
}

func clearAntigravityPathEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"ANTIGRAVITY_APP_DATA_DIR",
		"MGY_ANTIGRAVITY_DATA_DIR",
		"MULTIGRAVITY_ANTIGRAVITY_DATA_DIR",
		"MGY_PREFER_TARGET",
		"MULTIGRAVITY_PREFER_TARGET",
		"MGY_STRICT_DATA_DIR",
		"MULTIGRAVITY_STRICT_DATA_DIR",
		"MGY_PROFILE",
		"MULTIGRAVITY_PROFILE",
	} {
		t.Setenv(k, "")
	}
}

func hookAntigravityPathStat(t *testing.T, fn func(name string, orig func(string) (os.FileInfo, error)) (os.FileInfo, error)) {
	t.Helper()
	prev := antigravityPathStat.Load()
	orig := os.Stat
	if prev != nil && *prev != nil {
		orig = *prev
	}
	wrapped := func(name string) (os.FileInfo, error) {
		return fn(name, orig)
	}
	antigravityPathStat.Store(&wrapped)
	t.Cleanup(func() { antigravityPathStat.Store(prev) })
}

func countAntigravityPathStats(t *testing.T, home string) *atomic.Int64 {
	t.Helper()
	var statCalls atomic.Int64
	hookAntigravityPathStat(t, func(name string, orig func(string) (os.FileInfo, error)) (os.FileInfo, error) {
		if home == "" || isPathWithinHome(home, name) {
			statCalls.Add(1)
		}
		return orig(name)
	})
	return &statCalls
}

func TestAntigravityPathCacheZeroStatOnHitWithActiveDir(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearAntigravityPathEnv(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	desktopRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	cliRoot := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(desktopRoot, 0o700); err != nil {
		t.Fatalf("mkdir desktop: %v", err)
	}
	if err := os.MkdirAll(cliRoot, 0o700); err != nil {
		t.Fatalf("mkdir cli: %v", err)
	}
	setActiveAntigravityDataDir(desktopRoot)

	statCalls := countAntigravityPathStats(t, tmpHome)

	// Cold call populates cache and validates activeDir on miss.
	cands := antigravityHomeCandidates()
	if len(cands) == 0 || cands[0] != desktopRoot {
		t.Fatalf("cold antigravityHomeCandidates() = %v, want first=%q", cands, desktopRoot)
	}
	if statCalls.Load() == 0 {
		t.Fatalf("expected cold miss to stat activeDir")
	}

	// Warm candidate-list hits must perform zero os.Stat calls for both package-level and Proxy-scoped callers.
	p := NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.mu.Lock()
	p.activeDataDir = desktopRoot
	p.mu.Unlock()

	statCalls.Store(0)
	for i := 0; i < 10; i++ {
		if got := antigravityHomeCandidates(); len(got) == 0 || got[0] != desktopRoot {
			t.Fatalf("warm antigravityHomeCandidates() = %v, want first=%q", got, desktopRoot)
		}
		if got := p.antigravityHomeCandidates(); len(got) == 0 || got[0] != desktopRoot {
			t.Fatalf("warm p.antigravityHomeCandidates() = %v, want first=%q", got, desktopRoot)
		}
	}
	if got := statCalls.Load(); got != 0 {
		t.Fatalf("expected 0 os.Stat calls on warm candidate-list cache hits, got %d", got)
	}

	// Non-existent activeDir is ignored on miss; candidate-list hits remain zero-stat.
	missingDir := filepath.Join(tmpHome, ".gemini", "antigravity-missing")
	setActiveAntigravityDataDir(missingDir)
	statCalls.Store(0)
	cands = antigravityHomeCandidates()
	if len(cands) == 0 || cands[0] != desktopRoot {
		t.Fatalf("missing activeDir antigravityHomeCandidates() = %v, want first=%q", cands, desktopRoot)
	}
	if statCalls.Load() == 0 {
		t.Fatalf("expected cache miss after setActiveAntigravityDataDir to stat")
	}
	statCalls.Store(0)
	for i := 0; i < 5; i++ {
		if got := antigravityHomeCandidates(); len(got) == 0 || got[0] != desktopRoot {
			t.Fatalf("cached missing activeDir antigravityHomeCandidates() = %v", got)
		}
	}
	if got := statCalls.Load(); got != 0 {
		t.Fatalf("expected 0 os.Stat calls on cached missing activeDir candidate hits, got %d", got)
	}

	// Transition 1 (missing -> created): resolveAntigravityHomeDir, antigravityHomeCandidatesFresh,
	// and resolveAntigravitySubPath detect creation immediately without calling setActiveAntigravityDataDir again.
	const testCID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	desktopBrain := filepath.Join(desktopRoot, "brain", testCID)
	if err := os.MkdirAll(desktopBrain, 0o700); err != nil {
		t.Fatalf("mkdir desktop brain: %v", err)
	}
	if got := resolveAntigravityHomeDir(); got != desktopRoot {
		t.Fatalf("resolveAntigravityHomeDir() before creating activeDir = %q, want %q", got, desktopRoot)
	}
	p.mu.Lock()
	p.activeDataDir = missingDir
	p.mu.Unlock()
	if got := p.resolveAntigravitySubPath("brain", testCID); got != desktopBrain {
		t.Fatalf("p.resolveAntigravitySubPath() before creating activeDir = %q, want %q", got, desktopBrain)
	}

	missingBrain := filepath.Join(missingDir, "brain", testCID)
	if err := os.MkdirAll(missingBrain, 0o700); err != nil {
		t.Fatalf("mkdir missingDir brain: %v", err)
	}
	if got := p.resolveAntigravitySubPath("brain", testCID); got != missingBrain {
		t.Fatalf("p.resolveAntigravitySubPath() after restoring activeDir = %q, want %q (must not target fallback copy)", got, missingBrain)
	}
	if fresh := p.antigravityHomeCandidatesFresh(); len(fresh) == 0 || fresh[0] != missingDir {
		t.Fatalf("p.antigravityHomeCandidatesFresh() after restoring activeDir = %v, want first=%q", fresh, missingDir)
	}
	if got := resolveAntigravityHomeDir(); got != missingDir {
		t.Fatalf("resolveAntigravityHomeDir() after creating activeDir = %q, want %q", got, missingDir)
	}

	// Transition 2 (existed -> removed): resolveAntigravityHomeDir and antigravityHomeCandidatesFresh
	// immediately fall back to desktopRoot without calling setActiveAntigravityDataDir again.
	if err := os.RemoveAll(missingDir); err != nil {
		t.Fatalf("remove missingDir: %v", err)
	}
	if got := resolveAntigravityHomeDir(); got != desktopRoot {
		t.Fatalf("resolveAntigravityHomeDir() after removing activeDir = %q, want %q", got, desktopRoot)
	}
	if fresh := p.antigravityHomeCandidatesFresh(); len(fresh) == 0 || fresh[0] != desktopRoot {
		t.Fatalf("p.antigravityHomeCandidatesFresh() after removing activeDir = %v, want first=%q", fresh, desktopRoot)
	}

	// Non-strict mode with an explicit/scoped env override: restoring a missing activeDir must still
	// revalidate immediately for antigravityHomeCandidatesFresh() and resolveAntigravitySubPath().
	overrideRoot := filepath.Join(tmpHome, "custom-env-override")
	if err := os.MkdirAll(overrideRoot, 0o700); err != nil {
		t.Fatalf("mkdir overrideRoot: %v", err)
	}
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", overrideRoot)
	if got := p.resolveAntigravitySubPath("brain", testCID); got != desktopBrain {
		t.Fatalf("resolveAntigravitySubPath with override + missing activeDir = %q, want fallback %q", got, desktopBrain)
	}
	if err := os.MkdirAll(missingBrain, 0o700); err != nil {
		t.Fatalf("recreate missingDir brain: %v", err)
	}
	if got := p.resolveAntigravitySubPath("brain", testCID); got != missingBrain {
		t.Fatalf("resolveAntigravitySubPath with override + restored activeDir = %q, want %q", got, missingBrain)
	}
	if fresh := p.antigravityHomeCandidatesFresh(); len(fresh) < 2 || fresh[0] != overrideRoot || fresh[1] != missingDir {
		t.Fatalf("antigravityHomeCandidatesFresh with override + restored activeDir = %v, want [%q %q ...]", fresh, overrideRoot, missingDir)
	}

	// Single-lookup revalidation check: falling back to primaryDir for a non-existent subpath
	// must revalidate activeDir only once (not twice across candidates + primaryDir).
	statCalls.Store(0)
	wantMissingSub := filepath.Join(overrideRoot, "does-not-exist")
	if got := p.resolveAntigravitySubPath("does-not-exist"); got != wantMissingSub {
		t.Fatalf("p.resolveAntigravitySubPath(nonexistent) = %q, want %q", got, wantMissingSub)
	}
	if got := statCalls.Load(); got != 1 {
		t.Fatalf("expected 1 activeDir revalidation stat for missing subpath fallback, got %d", got)
	}
}

func TestAntigravityPathCacheZeroStatOnHitPureCLIFallback(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearAntigravityPathEnv(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	desktopRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	cliRoot := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(cliRoot, 0o700); err != nil {
		t.Fatalf("mkdir cli: %v", err)
	}

	statCalls := countAntigravityPathStats(t, tmpHome)

	// Pure CLI setup: primaryDir falls back past candidates[0] (desktopRoot) to cliRoot.
	if got := resolveAntigravityHomeDir(); got != cliRoot {
		t.Fatalf("initial pure-CLI resolveAntigravityHomeDir() = %q, want %q", got, cliRoot)
	}

	// Candidate-list callers must NOT re-stat missing desktopRoot on every cache hit.
	statCalls.Store(0)
	for i := 0; i < 10; i++ {
		cands := antigravityHomeCandidates()
		if len(cands) != 2 || cands[0] != desktopRoot || cands[1] != cliRoot {
			t.Fatalf("pure-CLI antigravityHomeCandidates() = %v, want [%q %q]", cands, desktopRoot, cliRoot)
		}
	}
	if got := statCalls.Load(); got != 0 {
		t.Fatalf("expected 0 os.Stat calls for pure-CLI antigravityHomeCandidates() cache hits, got %d", got)
	}

	// Creating desktopRoot must still be detected immediately by resolveAntigravityHomeDir().
	if err := os.MkdirAll(desktopRoot, 0o700); err != nil {
		t.Fatalf("mkdir desktop: %v", err)
	}
	if got := resolveAntigravityHomeDir(); got != desktopRoot {
		t.Fatalf("resolveAntigravityHomeDir() after desktop creation = %q, want %q", got, desktopRoot)
	}

	// Once primaryDir == candidates[0] (and no activeDir), resolveAntigravityHomeDir() is also zero-stat on hit.
	statCalls.Store(0)
	for i := 0; i < 5; i++ {
		if got := resolveAntigravityHomeDir(); got != desktopRoot {
			t.Fatalf("steady resolveAntigravityHomeDir() = %q, want %q", got, desktopRoot)
		}
	}
	if got := statCalls.Load(); got != 0 {
		t.Fatalf("expected 0 os.Stat calls once primaryDir matches candidates[0], got %d", got)
	}
}

func TestAntigravityPathCacheStaleInFlightRebuildDoesNotOverwriteInvalidatedCache(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearAntigravityPathEnv(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	desktopRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	customActive := filepath.Join(tmpHome, ".gemini", "antigravity-custom")
	if err := os.MkdirAll(desktopRoot, 0o700); err != nil {
		t.Fatalf("mkdir desktop: %v", err)
	}

	// Set customActive before it exists on disk.
	setActiveAntigravityDataDir(customActive)

	entered := make(chan struct{})
	release := make(chan struct{})
	var blockedOnce atomic.Bool
	hookAntigravityPathStat(t, func(name string, orig func(string) (os.FileInfo, error)) (os.FileInfo, error) {
		if name == customActive && blockedOnce.CompareAndSwap(false, true) {
			// Observe non-existence before pausing so this rebuild computes a stale entry.
			fi, err := orig(name)
			close(entered)
			<-release
			return fi, err
		}
		return orig(name)
	})

	done := make(chan []string, 1)
	go func() {
		done <- antigravityHomeCandidates()
	}()
	<-entered

	// While goroutine 1 is paused mid-rebuild with stale missing customActive,
	// create customActive, invalidate cache for the SAME key, and populate fresh cache.
	if err := os.MkdirAll(customActive, 0o700); err != nil {
		t.Fatalf("mkdir customActive: %v", err)
	}
	setActiveAntigravityDataDir(customActive)
	if got := antigravityHomeCandidates(); len(got) == 0 || got[0] != customActive {
		t.Fatalf("fresh antigravityHomeCandidates() = %v, want first=%q", got, customActive)
	}

	// Release stale goroutine 1; its stale rebuild must NOT overwrite the newer cache entry.
	close(release)
	<-done

	// Verify WITHOUT calling setActiveAntigravityDataDir again.
	if got := antigravityHomeCandidates(); len(got) == 0 || got[0] != customActive {
		t.Fatalf("cached antigravityHomeCandidates() after stale rebuild = %v, want first=%q", got, customActive)
	}
	if got := resolveAntigravityHomeDir(); got != customActive {
		t.Fatalf("cached resolveAntigravityHomeDir() after stale rebuild = %q, want %q", got, customActive)
	}
}

func TestAntigravityPathCacheConcurrentAccessAndInvalidation(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearAntigravityPathEnv(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	desktopRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	cliRoot := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(desktopRoot, 0o700); err != nil {
		t.Fatalf("mkdir desktop: %v", err)
	}
	if err := os.MkdirAll(cliRoot, 0o700); err != nil {
		t.Fatalf("mkdir cli: %v", err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				if id == 0 && i%5 == 0 {
					if i%10 == 0 {
						setActiveAntigravityDataDir(cliRoot)
					} else {
						setActiveAntigravityDataDir(desktopRoot)
					}
				}
				_ = antigravityHomeCandidates()
				_ = resolveAntigravityHomeDir()
			}
		}(g)
	}
	wg.Wait()
}

func TestFetchWatcherCascadeSnapshotPopulatesArchivedIDsAndSharesCandidates(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearAntigravityPathEnv(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	desktopRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	if err := os.MkdirAll(filepath.Join(desktopRoot, "annotations"), 0o700); err != nil {
		t.Fatalf("mkdir annotations: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(desktopRoot, "conversations"), 0o700); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}

	const (
		cidActive   = "11111111-1111-4111-8111-111111111111"
		cidUpArch   = "22222222-2222-4222-8222-222222222222"
		cidDiskArch = "33333333-3333-4333-8333-333333333333"
	)
	for _, cid := range []string{cidActive, cidUpArch, cidDiskArch} {
		if err := os.WriteFile(filepath.Join(desktopRoot, "conversations", cid+".db"), []byte("db"), 0o600); err != nil {
			t.Fatalf("write conv db: %v", err)
		}
	}
	writeAnnotationArchivedInDir(desktopRoot, cidDiskArch, true)

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + cidActive + `": {
						"summary": "Active chat",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 3,
						"lastModifiedTime": "2026-12-13T10:00:00Z"
					},
					"` + cidUpArch + `": {
						"summary": "Upstream archived",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 2,
						"annotations": {"archived": true},
						"lastModifiedTime": "2026-12-13T09:00:00Z"
					},
					"` + cidDiskArch + `": {
						"summary": "Disk archived",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 4,
						"lastModifiedTime": "2026-12-13T08:00:00Z"
					}
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()

	// Disable SetTestUpstream's async SyncHistoricalTrajectories warmup so its
	// resolveAntigravitySubPath("conversations") call cannot race with the warm zero-stat assertion.
	t.Setenv("MGY_MAX_HISTORICAL_SYNC", "0")

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(time.Hour))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")
	p.mu.Lock()
	p.activeDataDir = desktopRoot
	p.mu.Unlock()
	setActiveAntigravityDataDir(desktopRoot)

	statCalls := countAntigravityPathStats(t, tmpHome)

	// Warm path cache once before snapshot pass.
	_ = p.antigravityHomeCandidates()
	statCalls.Store(0)

	snap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot() error = %v", err)
	}
	if snap.ArchivedIDs == nil {
		t.Fatalf("expected non-nil snap.ArchivedIDs")
	}
	if snap.ArchivedIDs[cidActive] {
		t.Fatalf("expected active session %s not archived", cidActive)
	}
	if !snap.ArchivedIDs[cidUpArch] {
		t.Fatalf("expected upstream-archived session %s in ArchivedIDs", cidUpArch)
	}
	if !snap.ArchivedIDs[cidDiskArch] {
		t.Fatalf("expected disk-archived session %s in ArchivedIDs", cidDiskArch)
	}
	if got := statCalls.Load(); got != 0 {
		t.Fatalf("expected 0 antigravityPathStat calls during warm FetchWatcherCascadeSnapshot, got %d", got)
	}
}

func TestReadAnnotationAndSwarmCacheKeysIsolateDualScopeCandidates(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearAntigravityPathEnv(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	desktopRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	cliRoot := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(filepath.Join(desktopRoot, "annotations"), 0o700); err != nil {
		t.Fatalf("mkdir desktop annotations: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(cliRoot, "annotations"), 0o700); err != nil {
		t.Fatalf("mkdir cli annotations: %v", err)
	}

	const cid = "44444444-4444-4444-8444-444444444444"
	writeAnnotationArchivedInDir(cliRoot, cid, true)

	// ScopeAny candidate list [desktopRoot, cliRoot] finds the CLI annotation.
	if archived, found := readAnnotationArchivedInDirs([]string{desktopRoot, cliRoot}, cid); !found || !archived {
		t.Fatalf("ScopeAny readAnnotationArchivedInDirs = (%v, %v), want (true, true)", archived, found)
	}
	// Desktop-only candidate list [desktopRoot] must NOT inherit the ScopeAny cached result.
	if archived, found := readAnnotationArchivedInDirs([]string{desktopRoot}, cid); found || archived {
		t.Fatalf("DesktopOnly readAnnotationArchivedInDirs leaked CLI cache: (%v, %v)", archived, found)
	}

	// Same isolation check for Swarm miss cache across both watcher and list helpers:
	// a DesktopOnly miss must NOT suppress ScopeAny lookup via either helper.
	swarmDir := filepath.Join(cliRoot, "brain", cid, ".system_generated", "swarm")
	if err := os.MkdirAll(swarmDir, 0o700); err != nil {
		t.Fatalf("mkdir cli swarm dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(swarmDir, "swarm.json"), []byte(`{"title":"cli swarm"}`), 0o600); err != nil {
		t.Fatalf("write cli swarm.json: %v", err)
	}
	now := time.Now()
	modTimes := map[string]time.Time{cid: now}
	if st := inspectSwarmActivityForWatcherInDirs([]string{desktopRoot}, cid, nil, nil, modTimes, now); st != nil {
		t.Fatalf("DesktopOnly swarm lookup unexpectedly saw CLI swarm: %+v", st)
	}
	if st := inspectSwarmActivityForWatcherInDirs([]string{desktopRoot, cliRoot}, cid, nil, nil, modTimes, now); st == nil || !st.HasSwarm {
		t.Fatalf("ScopeAny watcher swarm lookup missed CLI swarm due to DesktopOnly cache collision: %+v", st)
	}
	if ls := InspectSwarmCoordinatorForList(cid, nil, modTimes); ls == nil {
		t.Fatalf("ScopeAny list swarm lookup missed CLI swarm due to DesktopOnly cache collision")
	}
}

func TestDualScopeProxySnapshotAndGatewaySummaryIsolation(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	clearAntigravityPathEnv(t)
	setActiveAntigravityDataDir("")
	t.Cleanup(func() { setActiveAntigravityDataDir("") })

	desktopRoot := filepath.Join(tmpHome, ".gemini", "antigravity")
	cliRoot := filepath.Join(tmpHome, ".gemini", "antigravity-cli")
	// Intentionally omit conversation_summaries.db and conversations/ so read-only lookups
	// exercise the missing-subpath path without triggering primary-dir fallback stats.
	for _, dir := range []string{
		filepath.Join(desktopRoot, "annotations"),
		filepath.Join(cliRoot, "annotations"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	const (
		cidA = "66666666-6666-4666-8666-666666666666"
		cidB = "77777777-7777-4777-8777-777777777777"
		cidC = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		wA   = "88888888-8888-4888-8888-888888888888"
		wB   = "99999999-9999-4999-8999-999999999999"
		wC   = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	)
	// Conflicting annotations: cidA archived in CLI only; cidB archived in Desktop only.
	writeAnnotationArchivedInDir(cliRoot, cidA, true)
	writeAnnotationArchivedInDir(desktopRoot, cidB, true)

	// Conflicting Swarms using valid map-based members.json schema (snake_case fields):
	// - Desktop: only cidA has an active swarm (1 running root: cidA; cidC is idle)
	// - CLI: both cidB and cidC have active swarms (2 running roots: cidB and cidC)
	// Worker sessions carry no parentConversationId and are IDLE + notFullyIdle with 0 steps/no title,
	// so RunningCount / IsActivelyWorking() depend strictly on scoped Swarm members.json parsing.
	writeSwarmMembers := func(rootDir, coordID, workerName, workerID string) {
		swarmDir := filepath.Join(rootDir, "brain", coordID, ".system_generated", "swarm")
		if err := os.MkdirAll(swarmDir, 0o700); err != nil {
			t.Fatalf("mkdir swarm %s: %v", swarmDir, err)
		}
		payload := `{
			"title": "Scoped Swarm",
			"members": {
				"coordinator": {"conversation_id": "` + coordID + `", "role": "coordinator", "wake_mode": "mentions", "last_read_seq": 1, "killed": false},
				"` + workerName + `": {"conversation_id": "` + workerID + `", "role": "worker", "wake_mode": "mentions", "last_read_seq": 1, "killed": false}
			}
		}`
		if err := os.WriteFile(filepath.Join(swarmDir, "members.json"), []byte(payload), 0o600); err != nil {
			t.Fatalf("write members.json: %v", err)
		}
	}
	writeSwarmMembers(desktopRoot, cidA, "worker-a", wA)
	writeSwarmMembers(cliRoot, cidB, "worker-b", wB)
	writeSwarmMembers(cliRoot, cidC, "worker-c", wC)

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(`{
				"trajectorySummaries": {
					"` + cidA + `": {
						"summary": "Session A",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 3,
						"lastModifiedTime": "2026-12-13T10:00:00Z"
					},
					"` + cidB + `": {
						"summary": "Session B",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 3,
						"lastModifiedTime": "2026-12-13T10:00:00Z"
					},
					"` + cidC + `": {
						"summary": "Session C",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"stepCount": 3,
						"lastModifiedTime": "2026-12-13T10:00:00Z"
					},
					"` + wA + `": {
						"summary": "",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"notFullyIdle": true,
						"stepCount": 0,
						"lastModifiedTime": "2026-12-13T10:00:00Z"
					},
					"` + wB + `": {
						"summary": "",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"notFullyIdle": true,
						"stepCount": 0,
						"lastModifiedTime": "2026-12-13T10:00:00Z"
					},
					"` + wC + `": {
						"summary": "",
						"status": "CASCADE_RUN_STATUS_IDLE",
						"notFullyIdle": true,
						"stepCount": 0,
						"lastModifiedTime": "2026-12-13T10:00:00Z"
					}
				}
			}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer mockUpstream.Close()
	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port

	// Disable SetTestUpstream's async SyncHistoricalTrajectories warmup so background
	// resolveAntigravitySubPath("conversations") calls cannot race with the warm zero-stat assertion.
	t.Setenv("MGY_MAX_HISTORICAL_SYNC", "0")

	desktopProxy := NewProxy(inspector.NewScopedInspector(time.Hour, inspector.ScopeDesktopOnly))
	defer desktopProxy.Shutdown()
	desktopProxy.SetTestUpstream(port, "desk-tok")
	desktopProxy.mu.Lock()
	desktopProxy.activeDataDir = desktopRoot
	desktopProxy.mu.Unlock()

	cliProxy := NewProxy(inspector.NewScopedInspector(time.Hour, inspector.ScopeCLIOnly))
	defer cliProxy.Shutdown()
	cliProxy.SetTestUpstream(port, "cli-tok")
	cliProxy.mu.Lock()
	cliProxy.activeDataDir = cliRoot
	cliProxy.mu.Unlock()

	statCalls := countAntigravityPathStats(t, tmpHome)
	_ = desktopProxy.antigravityHomeCandidates()
	_ = cliProxy.antigravityHomeCandidates()
	statCalls.Store(0)

	now := time.Now()
	deskSnap, err := desktopProxy.FetchWatcherCascadeSnapshot(0, now)
	if err != nil {
		t.Fatalf("desktop FetchWatcherCascadeSnapshot: %v", err)
	}
	cliSnap, err := cliProxy.FetchWatcherCascadeSnapshot(0, now)
	if err != nil {
		t.Fatalf("cli FetchWatcherCascadeSnapshot: %v", err)
	}

	if deskSnap.ArchivedIDs[cidA] || !deskSnap.ArchivedIDs[cidB] || deskSnap.ArchivedIDs[cidC] {
		t.Fatalf("desktop ArchivedIDs = %+v, want only %s archived", deskSnap.ArchivedIDs, cidB)
	}
	if !cliSnap.ArchivedIDs[cidA] || cliSnap.ArchivedIDs[cidB] || cliSnap.ArchivedIDs[cidC] {
		t.Fatalf("cli ArchivedIDs = %+v, want only %s archived", cliSnap.ArchivedIDs, cidA)
	}
	if sw := deskSnap.SwarmStates[cidA]; sw == nil || !sw.HasSwarm || !sw.IsActivelyWorking() || sw.LiveWorkerCount != 1 || sw.BusyWorkerCount != 1 {
		t.Fatalf("desktop SwarmStates[cidA] = %+v, want active working swarm", sw)
	}
	if deskSnap.SwarmStates[cidB] != nil || deskSnap.SwarmStates[cidC] != nil {
		t.Fatalf("desktop SwarmStates leaked CLI swarm: %+v", deskSnap.SwarmStates)
	}
	if sw := cliSnap.SwarmStates[cidB]; sw == nil || !sw.HasSwarm || !sw.IsActivelyWorking() || sw.LiveWorkerCount != 1 || sw.BusyWorkerCount != 1 {
		t.Fatalf("cli SwarmStates[cidB] = %+v, want active working swarm", sw)
	}
	if sw := cliSnap.SwarmStates[cidC]; sw == nil || !sw.HasSwarm || !sw.IsActivelyWorking() || sw.LiveWorkerCount != 1 || sw.BusyWorkerCount != 1 {
		t.Fatalf("cli SwarmStates[cidC] = %+v, want active working swarm", sw)
	}
	if cliSnap.SwarmStates[cidA] != nil {
		t.Fatalf("cli SwarmStates leaked Desktop swarm: %+v", cliSnap.SwarmStates)
	}

	// Verify computeGatewaySummary reflects distinct scope-specific RunningCount driven purely by Swarm.
	deskSum := desktopProxy.computeGatewaySummary(context.Background(), true)
	cliSum := cliProxy.computeGatewaySummary(context.Background(), true)
	if deskSum == nil || deskSum.TotalActive != 2 || deskSum.RunningCount != 1 {
		t.Fatalf("desktop computeGatewaySummary = %+v, want TotalActive=2 RunningCount=1", deskSum)
	}
	if cliSum == nil || cliSum.TotalActive != 2 || cliSum.RunningCount != 2 {
		t.Fatalf("cli computeGatewaySummary = %+v, want TotalActive=2 RunningCount=2", cliSum)
	}
	if got := statCalls.Load(); got != 0 {
		t.Fatalf("expected 0 antigravityPathStat calls across warm dual-scope snapshot & summary passes (even with missing DB/conversations), got %d", got)
	}
}
