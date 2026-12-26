package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestWave6_GitHubActionsFastGitMetaBlocksTraversalSymlinksAndNonHexSHA(t *testing.T) {
	root := t.TempDir()
	secretFile := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("SUPER_SECRET_CREDENTIAL_VALUE\n"), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	// 1. Malicious repo with .git/HEAD pointing outside .git via traversal
	repo := filepath.Join(root, "repo")
	gitDir := filepath.Join(repo, ".git")
	if err := os.MkdirAll(filepath.Join(gitDir, "refs", "heads"), 0o700); err != nil {
		t.Fatalf("mkdir git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: ../../secret.txt\n"), 0o600); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}
	if br, sha := readGitHeadRefAndSHAFast(gitDir, gitDir); br != "" || sha != "" {
		t.Fatalf("traversal ref in HEAD must be rejected, got branch=%q sha=%q", br, sha)
	}

	// 2. Non-hex contents inside refs/heads/main must NEVER be returned as SHA
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "refs", "heads", "main"), []byte("not-a-hex-sha-secret-value\n"), 0o600); err != nil {
		t.Fatalf("write non-hex ref: %v", err)
	}
	if br, sha := readGitHeadRefAndSHAFast(gitDir, gitDir); br != "main" || sha != "" {
		t.Fatalf("non-hex ref contents must not leak as SHA, got branch=%q sha=%q", br, sha)
	}

	// 3. Symlinked ref file must be rejected (no symlink follow)
	if runtime.GOOS != "windows" {
		linkRef := filepath.Join(gitDir, "refs", "heads", "symbranch")
		if err := os.Symlink(secretFile, linkRef); err != nil {
			t.Fatalf("symlink ref: %v", err)
		}
		if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/symbranch\n"), 0o600); err != nil {
			t.Fatalf("write HEAD: %v", err)
		}
		if _, sha := readGitHeadRefAndSHAFast(gitDir, gitDir); sha != "" {
			t.Fatalf("symlinked ref must not be read, got sha=%q", sha)
		}

		// Symlinked .git entry must be rejected by readGitDirFast
		symRepo := filepath.Join(root, "symrepo")
		if err := os.MkdirAll(symRepo, 0o700); err != nil {
			t.Fatalf("mkdir symrepo: %v", err)
		}
		if err := os.Symlink(gitDir, filepath.Join(symRepo, ".git")); err != nil {
			t.Fatalf("symlink .git: %v", err)
		}
		if got := readGitDirFast(symRepo); got != "" {
			t.Fatalf("symlinked .git must be rejected, got %q", got)
		}
	}

	// 4. Valid hex SHA + valid origin config continue working normally
	const validSHA = "0123456789abcdef0123456789abcdef01234567"
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "refs", "heads", "main"), []byte(validSHA+"\n"), 0o600); err != nil {
		t.Fatalf("write valid ref: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte("[remote \"origin\"]\n\turl = https://github.com/octo/demo.git\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if got := readGitDirFast(repo); got != gitDir {
		t.Fatalf("readGitDirFast = %q, want %q", got, gitDir)
	}
	br, sha := readGitHeadRefAndSHAFast(gitDir, gitDir)
	if br != "main" || sha != validSHA {
		t.Fatalf("valid git ref returned branch=%q sha=%q, want main / %s", br, sha, validSHA)
	}
	if u := readGitOriginURLFast(gitDir); u != "https://github.com/octo/demo.git" {
		t.Fatalf("readGitOriginURLFast = %q, want https://github.com/octo/demo.git", u)
	}

	// 5. fetchRepoRecentWorkflowRuns drops non-hex head_sha from outbound query params
	var gotQuery string
	apiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"workflow_runs":[]}`))
	}))
	defer apiSrv.Close()

	p := NewProxy(inspector.NewInspector(10 * time.Second))
	defer p.Shutdown()
	p.ciActions.apiBaseOverride = apiSrv.URL
	p.ciActions.httpClientOverride = apiSrv.Client()
	p.ciActions.tokenOverride = "tok"

	if _, err := p.fetchRepoRecentWorkflowRuns(context.Background(), "github.com", "octo", "demo", "SECRET_NOT_HEX", "main", true); err != nil {
		t.Fatalf("fetchRepoRecentWorkflowRuns: %v", err)
	}
	if strings.Contains(gotQuery, "head_sha") || strings.Contains(gotQuery, "SECRET_NOT_HEX") {
		t.Fatalf("non-hex head_sha leaked into outbound query: %q", gotQuery)
	}
	if !strings.Contains(gotQuery, "branch=main") {
		t.Fatalf("expected fallback to branch=main when head_sha invalid, got %q", gotQuery)
	}
}

func TestWave6_GitHubActionsBoundedCachesAndAutoWatchCap(t *testing.T) {
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	defer p.Shutdown()

	// 1. autoWatchRepos must be bounded at ciMaxAutoWatchRepos via POST /gateway/github/actions/watch
	for i := 0; i < ciMaxAutoWatchRepos+40; i++ {
		body := fmt.Sprintf(`{"owner":"org%d","repo":"repo%d","autoWatchRepo":true}`, i, i)
		req := httptest.NewRequest(http.MethodPost, "/gateway/github/actions/watch", strings.NewReader(body))
		rec := httptest.NewRecorder()
		p.HandleGitHubActionsWatch(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("watch #%d status = %d, body=%s", i, rec.Code, rec.Body.String())
		}
	}
	p.ciActions.mu.Lock()
	awLen := len(p.ciActions.autoWatchRepos)
	p.ciActions.mu.Unlock()
	if awLen > ciMaxAutoWatchRepos {
		t.Fatalf("autoWatchRepos grew unbounded: len=%d > cap=%d", awLen, ciMaxAutoWatchRepos)
	}

	// 2. Fresh-entry burst in cascadeCache & notifiedKeys must respect hard cap ciMaxCacheEntries
	now := time.Now()
	for i := 0; i < ciMaxCacheEntries+50; i++ {
		cid := fmt.Sprintf("cas-cap-%d", i)
		p.storeCascadeCIRuns(cid, nil, fmt.Sprintf("fp-%d", i), now)
		p.dispatchCIRunNotification(cid, CIRunItem{
			Host:       "github.com",
			Owner:      "octo",
			Repo:       "demo",
			RunID:      int64(i + 1),
			Status:     "completed",
			Conclusion: "success",
		})
	}
	p.ciActions.mu.Lock()
	ccLen := len(p.ciActions.cascadeCache)
	nkLen := len(p.ciActions.notifiedKeys)
	p.ciActions.mu.Unlock()
	if ccLen > ciMaxCacheEntries {
		t.Fatalf("cascadeCache exceeded hard cap: len=%d > %d", ccLen, ciMaxCacheEntries)
	}
	if nkLen > ciMaxCacheEntries {
		t.Fatalf("notifiedKeys exceeded hard cap: len=%d > %d", nkLen, ciMaxCacheEntries)
	}
}

func TestWave6_GuestShareCreateFailsClosedWhenElevatedDowngradeFails(t *testing.T) {
	testutil.TempHome(t)
	cid := "11111111-2222-3333-4444-555555555555"

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + cid + `":{"summary":"Elevated chat","status":"CASCADE_RUN_STATUS_IDLE","stepCount":2,"annotations":{"permissionPreset":"auto"}}}}`))
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			_, _ = w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"}]}}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			// Simulate upstream failure while trying to downgrade auto -> strict!
			http.Error(w, "upstream busy", http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	defer p.Shutdown()
	p.SetTestUpstream(port, "test-token")

	st := auth.NewGuestShareStore()
	defer st.Close()
	p.SetGuestShareHostConfig(GuestShareHostConfig{Store: st})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/shares", strings.NewReader(`{"cascadeId":"`+cid+`","fromStepIndex":0,"ttlSeconds":3600}`))
	rec := httptest.NewRecorder()
	p.HandleShares(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("POST /api/v1/shares on elevated downgrade failure = %d, want 502 (body=%s)", rec.Code, rec.Body.String())
	}
	if shares := st.ListAll(); len(shares) != 0 {
		t.Fatalf("expected 0 shares created on fail-closed downgrade error, got %d", len(shares))
	}
}

func TestWave6_UpdateApplyRejectsGuestAndUnpairedTrustLAN(t *testing.T) {
	p := NewProxy(inspector.NewInspector(10 * time.Second))
	defer p.Shutdown()

	guestShare := &auth.GuestShare{ShareID: "sh-1", CascadeID: "cas-1", GuestDeviceID: auth.GuestDevicePrefix + "1"}

	for _, endpoint := range []string{"/gateway/self/update/apply", "/gateway/desktop/update/apply"} {
		// 1. Unpaired TrustLAN synthetic identity (lan-*)
		p.SetDeviceIDResolver(func(*http.Request) string { return "lan-192.168.50.99" })
		req := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"confirm":true}`))
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s for lan-* status = %d, want 403 (body=%s)", endpoint, rec.Code, rec.Body.String())
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["code"] != "pairing_required" {
			t.Fatalf("%s for lan-* code = %v, want pairing_required", endpoint, body["code"])
		}

		// 2. Guest share context
		p.SetDeviceIDResolver(func(*http.Request) string { return "paired-host" })
		gReq := httptest.NewRequest(http.MethodPost, endpoint, strings.NewReader(`{"confirm":true}`))
		gReq = gReq.WithContext(context.WithValue(gReq.Context(), auth.GuestShareContextKey, guestShare))
		gRec := httptest.NewRecorder()
		p.ServeHTTP(gRec, gReq)
		if gRec.Code != http.StatusForbidden {
			t.Fatalf("%s for guest context status = %d, want 403 (body=%s)", endpoint, gRec.Code, gRec.Body.String())
		}
	}
}

func TestWave6_DarwinChangelogPathAllowsAntigravityAndBlocksSensitiveStorage(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("darwin-specific Application Support changelog path test")
	}
	home := testutil.TempHome(t)
	agChangelog := filepath.Join(home, "Library", "Application Support", "Antigravity", "changelogs", "2.44.0.md")
	agGlobalStorage := filepath.Join(home, "Library", "Application Support", "Antigravity", "User", "globalStorage", "notes.md")
	otherApp := filepath.Join(home, "Library", "Application Support", "OtherApp", "secret.md")

	for _, p := range []string{agChangelog, agGlobalStorage, otherApp} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", p, err)
		}
		if err := os.WriteFile(p, []byte("# changelog\n"), 0o600); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}

	if txt, err := readSafeChangelogFile(agChangelog); err != nil || !strings.Contains(txt, "changelog") {
		t.Fatalf("expected macOS Antigravity changelog to succeed, got txt=%q err=%v", txt, err)
	}
	if _, err := readSafeChangelogFile(agGlobalStorage); err == nil {
		t.Fatal("expected User/globalStorage file under Antigravity to be blocked")
	}
	if _, err := readSafeChangelogFile(otherApp); err == nil {
		t.Fatal("expected non-Antigravity Application Support file to be blocked")
	}
}

func TestWave6_AutomationsRejectsUnsafeSidecarIDAndSymlinkOrOversizedEvents(t *testing.T) {
	home := testutil.TempHome(t)
	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	eventsDir := filepath.Join(cliDir, "sidecar_data", "sched-safe", "events")
	if err := os.MkdirAll(eventsDir, 0o700); err != nil {
		t.Fatalf("mkdir eventsDir: %v", err)
	}

	// Valid small event JSON
	validEvent := `{"eventType":"EXECUTION_COMPLETED","timestamp":"2026-12-26T10:00:00Z","message":"ok"}`
	if err := os.WriteFile(filepath.Join(eventsDir, "20261226_100000.json"), []byte(validEvent), 0o600); err != nil {
		t.Fatalf("write valid event: %v", err)
	}
	// Oversized event (>256 KiB) must be skipped
	bigPayload := `{"eventType":"EXECUTION_COMPLETED","message":"` + strings.Repeat("A", maxSidecarEventFileBytes+1024) + `"}`
	if err := os.WriteFile(filepath.Join(eventsDir, "20261226_100100.json"), []byte(bigPayload), 0o600); err != nil {
		t.Fatalf("write oversized event: %v", err)
	}
	// Symlink event pointing outside eventsDir must be skipped
	if runtime.GOOS != "windows" {
		outside := filepath.Join(home, "outside.json")
		_ = os.WriteFile(outside, []byte(validEvent), 0o600)
		_ = os.Symlink(outside, filepath.Join(eventsDir, "20261226_100200.json"))
	}

	// matchingAntigravityAnchor must locate secondary antigravity-cli candidate root
	cands := []string{filepath.Join(home, ".gemini", "antigravity"), cliDir}
	if got := matchingAntigravityAnchor(cands, eventsDir); got != filepath.Clean(cliDir) {
		t.Fatalf("matchingAntigravityAnchor = %q, want %q", got, cliDir)
	}

	// Unsafe traversal sidecarID must be rejected cleanly
	if evs := readLocalSidecarEventRecordsForLang("../escape", "bad", 10, "en"); len(evs) != 0 {
		t.Fatalf("unsafe sidecarID returned %d events, want 0", len(evs))
	}
	if next := resolveNextRunAt("../escape", "", time.Now()); next != "" {
		t.Fatalf("unsafe sidecarID resolveNextRunAt = %q, want empty", next)
	}

	// Valid dir reader must return ONLY the 1 small non-symlink event
	gotEvents := readLocalSidecarEventRecordsInDirForLang(eventsDir, "sched-safe", "Safe", 10, "en")
	if len(gotEvents) != 1 {
		t.Fatalf("expected exactly 1 valid event (skipping symlink & oversized), got %d", len(gotEvents))
	}
}

func TestWave6_EnrichedListCacheVariantsBounded(t *testing.T) {
	var cache enrichedListCache
	for i := 0; i < maxEnrichedListVariants+30; i++ {
		key := enrichedListCacheKey{
			variant: fmt.Sprintf("api|tl:xx-%04d", i),
			port:    9000,
		}
		cache.put(key, []byte(`{}`), fmt.Sprintf(`W/"%d"`, i), 0)
	}
	cache.mu.Lock()
	n := len(cache.variants)
	cache.mu.Unlock()
	if n > maxEnrichedListVariants {
		t.Fatalf("enrichedListCache.variants grew unbounded: len=%d > cap=%d", n, maxEnrichedListVariants)
	}
}

func TestWave6_ProxyShutdownClearsGlobalProxyCaches(t *testing.T) {
	p := NewProxy(inspector.NewInspector(10 * time.Second))

	bgTasksCacheMu.Lock()
	bgTasksCache[p] = &bgTasksCacheEntry{port: 12345, fetchedAt: time.Now()}
	bgTasksCacheMu.Unlock()

	adminControlsMu.Lock()
	adminControlsCache[p] = adminControlsCacheEntry{port: 12345, fetchedAt: time.Now()}
	adminControlsMu.Unlock()

	p.Shutdown()

	bgTasksCacheMu.Lock()
	_, hasBG := bgTasksCache[p]
	bgTasksCacheMu.Unlock()
	if hasBG {
		t.Fatal("bgTasksCache entry leaked after Proxy.Shutdown()")
	}

	adminControlsMu.Lock()
	_, hasAdmin := adminControlsCache[p]
	adminControlsMu.Unlock()
	if hasAdmin {
		t.Fatal("adminControlsCache entry leaked after Proxy.Shutdown()")
	}
}

func TestWave6_TranslatorsConcurrentReadLockAndColdLoadSafety(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))

	p := NewProxy(inspector.NewInspector(10 * time.Second))
	defer p.Shutdown()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(3)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				_ = p.liveTextTranslateSignature(fmt.Sprintf("cas-%d", id))
			}
		}(i)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				p.liveTextTranslator.mu.Lock()
				p.liveTextTranslator.bumpCascadeVersionLocked(fmt.Sprintf("cas-%d", id))
				p.liveTextTranslator.mu.Unlock()
			}
		}(i)
		go func() {
			defer wg.Done()
			p.stepDetailTranslator.ensureLoaded(stepDetailCacheFilePath())
			_ = p.stepDetailTranslator.isClosed()
		}()
	}
	wg.Wait()
}
