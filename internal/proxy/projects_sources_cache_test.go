package proxy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func hookGeminiConfigReadFile(t *testing.T, fn func(path string, orig func(string) ([]byte, error)) ([]byte, error)) {
	t.Helper()
	wrapper := func(p string) ([]byte, error) {
		return fn(p, os.ReadFile)
	}
	prev := geminiCfgReadFileHook.Swap(&wrapper)
	t.Cleanup(func() {
		geminiCfgReadFileHook.Store(prev)
	})
}

func hookCodeWorkspaceReadFile(t *testing.T, fn func(path string, maxBytes int64, validate func(string) bool, orig func(string, int64, func(string) bool) ([]byte, error)) ([]byte, error)) {
	t.Helper()
	wrapper := func(p string, maxBytes int64, validate func(string) bool) ([]byte, error) {
		return fn(p, maxBytes, validate, readRegularFileLimitedNoFollowWithValidator)
	}
	prev := codeWSReadFileHook.Swap(&wrapper)
	t.Cleanup(func() {
		codeWSReadFileHook.Store(prev)
	})
}

func isolateGeminiConfigEnv(t *testing.T) (tmpHome, cfgDir, projDir, sidecarsDir string) {
	t.Helper()
	tmpHome = testutil.TempHome(t)
	t.Setenv("APPDATA", filepath.Join(tmpHome, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	invalidateGeminiConfigCaches()
	t.Cleanup(invalidateGeminiConfigCaches)

	cfgDir = filepath.Join(tmpHome, ".gemini", "config")
	projDir = filepath.Join(cfgDir, "projects")
	sidecarsDir = filepath.Join(cfgDir, "sidecars")
	if err := os.MkdirAll(projDir, 0o700); err != nil {
		t.Fatalf("mkdir projects: %v", err)
	}
	if err := os.MkdirAll(sidecarsDir, 0o700); err != nil {
		t.Fatalf("mkdir sidecars: %v", err)
	}
	return tmpHome, cfgDir, projDir, sidecarsDir
}

func fileURIForPath(p string) string {
	slashed := filepath.ToSlash(p)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return "file://" + slashed
}

func TestGeminiConfigCacheSharedZeroReadAcrossAllReaders(t *testing.T) {
	tmpHome, cfgDir, projDir, sidecarsDir := isolateGeminiConfigEnv(t)

	wsAlpha := filepath.Join(tmpHome, "ws-alpha")
	wsBeta1 := filepath.Join(tmpHome, "ws-beta-1")
	wsBeta2 := filepath.Join(tmpHome, "ws-beta-2")
	for _, d := range []string{wsAlpha, wsBeta1, wsBeta2} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	// config.json declares two sidecars: one automation (no sidecar.json) and one UI plugin (has_web_ui=true).
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(`{
		"sidecars": {
			"auto-daily": {"projectId": "proj-sc-auto"},
			"ui-panel": {"projectId": "proj-sc-ui"}
		}
	}`), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	uiSidecarDir := filepath.Join(sidecarsDir, "ui-panel")
	if err := os.MkdirAll(uiSidecarDir, 0o700); err != nil {
		t.Fatalf("mkdir ui sidecar: %v", err)
	}
	if err := os.WriteFile(filepath.Join(uiSidecarDir, "sidecar.json"), []byte(`{"has_web_ui": true}`), 0o600); err != nil {
		t.Fatalf("write ui sidecar.json: %v", err)
	}

	writeJSON := func(name, content string) {
		if err := os.WriteFile(filepath.Join(projDir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	writeJSON("alpha.json", fmt.Sprintf(`{
		"id": "proj-alpha",
		"name": "Alpha",
		"projectResources": {"resources": [{"folderUri": %q}]}
	}`, fileURIForPath(wsAlpha)))
	writeJSON("beta.json", fmt.Sprintf(`{
		"id": "proj-beta",
		"name": "Beta Multi",
		"projectResources": {"resources": [
			{"folderUri": %q},
			{"gitFolder": {"folderUri": %q}}
		]}
	}`, fileURIForPath(wsBeta1), fileURIForPath(wsBeta2)))
	writeJSON("virtual.json", `{
		"id": "proj-virtual",
		"name": "Quick Notes",
		"projectResources": {}
	}`)
	writeJSON("sc-auto.json", `{
		"id": "proj-sc-auto",
		"name": "Daily Digest",
		"sidecar": {"sidecarId": "auto-daily"}
	}`)
	writeJSON("outside-of-project.json", `{"id": "outside-of-project", "name": "Ignored"}`)

	var readCountsMu sync.Mutex
	readCounts := make(map[string]int)
	var totalReads atomic.Int64
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		totalReads.Add(1)
		readCountsMu.Lock()
		readCounts[filepath.Base(p)]++
		readCountsMu.Unlock()
		return orig(p)
	})

	// Cold pass via fetchProjectsFromGeminiConfig populates the unified snapshot in a single disk scan.
	items := fetchProjectsFromGeminiConfig()
	if len(items) != 3 {
		t.Fatalf("expected 3 non-sidecar projects (alpha, beta, virtual), got %d: %+v", len(items), items)
	}
	readCountsMu.Lock()
	for _, fname := range []string{"alpha.json", "beta.json", "virtual.json", "sc-auto.json"} {
		if readCounts[fname] != 1 {
			t.Errorf("expected cold pass to read %s exactly once, got %d", fname, readCounts[fname])
		}
	}
	readCountsMu.Unlock()

	// Subsequent calls across ALL Gemini config readers must incur zero os.ReadFile calls.
	totalReads.Store(0)
	for i := 0; i < 5; i++ {
		if got := fetchProjectsFromGeminiConfig(); len(got) != 3 {
			t.Fatalf("warm fetchProjectsFromGeminiConfig() len = %d, want 3", len(got))
		}
		byID, bySID := fetchSidecarProjectsInfo()
		if len(byID) != 2 || !byID["proj-sc-auto"].IsAutomation || byID["proj-sc-auto"].Name != "Daily Digest" {
			t.Fatalf("unexpected sidecar byID: %+v", byID)
		}
		if byID["proj-sc-ui"].IsAutomation || bySID["ui-panel"].ProjectID != "proj-sc-ui" {
			t.Fatalf("unexpected UI sidecar info: byID=%+v bySID=%+v", byID, bySID)
		}
		ids := fetchSidecarProjectIDs()
		if len(ids) != 2 || !ids["proj-sc-auto"] || !ids["proj-sc-ui"] {
			t.Fatalf("unexpected sidecar IDs: %+v", ids)
		}
		vNames := fetchGeminiConfigVirtualProjectNames()
		if vNames["proj-virtual"] != "Quick Notes" || len(vNames) != 1 {
			t.Fatalf("unexpected virtualNames: %+v", vNames)
		}
		roots := fetchAutoWorkspaceRootsFromGeminiConfig()
		if len(roots) != 3 {
			t.Fatalf("expected 3 auto workspace roots (wsAlpha, wsBeta1, wsBeta2), got %v", roots)
		}
	}
	if got := totalReads.Load(); got != 0 {
		t.Fatalf("expected 0 os.ReadFile calls across warm calls to all 5 readers, got %d", got)
	}
}

func TestGeminiConfigCacheDetectsInPlaceEditsAndOnlyReReadsChangedProjectFile(t *testing.T) {
	tmpHome, cfgDir, projDir, sidecarsDir := isolateGeminiConfigEnv(t)

	ws1 := filepath.Join(tmpHome, "ws-one")
	ws2 := filepath.Join(tmpHome, "ws-two")
	for _, d := range []string{ws1, ws2} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(`{
		"sidecars": {"task-1": {"projectId": "proj-task-1"}}
	}`), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	p1Path := filepath.Join(projDir, "p1.json")
	p2Path := filepath.Join(projDir, "p2.json")
	if err := os.WriteFile(p1Path, []byte(fmt.Sprintf(`{"id":"p1","name":"One","projectResources":{"resources":[{"folderUri":%q}]}}`, fileURIForPath(ws1))), 0o600); err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if err := os.WriteFile(p2Path, []byte(fmt.Sprintf(`{"id":"p2","name":"Two","projectResources":{"resources":[{"folderUri":%q}]}}`, fileURIForPath(ws2))), 0o600); err != nil {
		t.Fatalf("write p2: %v", err)
	}

	var readFilesMu sync.Mutex
	var readFiles []string
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		readFilesMu.Lock()
		readFiles = append(readFiles, filepath.Base(p))
		readFilesMu.Unlock()
		return orig(p)
	})

	// Initial load
	items := fetchProjectsFromGeminiConfig()
	if len(items) != 2 {
		t.Fatalf("initial items = %+v", items)
	}
	byID, _ := fetchSidecarProjectsInfo()
	if !byID["proj-task-1"].IsAutomation {
		t.Fatalf("expected task-1 initially IsAutomation=true")
	}

	// 1. In-place edit of p1.json only (parent dir mtime does not change):
	// must detect immediately AND must NOT re-read untouched p2.json.
	readFilesMu.Lock()
	readFiles = nil
	readFilesMu.Unlock()

	if err := os.WriteFile(p1Path, []byte(fmt.Sprintf(`{"id":"p1","name":"One Updated Long Name","projectResources":{"resources":[{"folderUri":%q}]}}`, fileURIForPath(ws1))), 0o600); err != nil {
		t.Fatalf("rewrite p1: %v", err)
	}
	items = fetchProjectsFromGeminiConfig()
	foundUpdated := false
	for _, it := range items {
		if it.ID == "p1" && it.Name == "One Updated Long Name" {
			foundUpdated = true
		}
	}
	if !foundUpdated {
		t.Fatalf("in-place edit to p1.json was not detected immediately: %+v", items)
	}
	readFilesMu.Lock()
	if !slices.Contains(readFiles, "p1.json") {
		t.Errorf("expected p1.json to be re-read, got %v", readFiles)
	}
	if slices.Contains(readFiles, "p2.json") {
		t.Errorf("expected untouched p2.json to reuse parsed cache, got reads=%v", readFiles)
	}
	readFilesMu.Unlock()

	// 2. Creating a previously missing sidecar.json with has_web_ui=true must immediately flip IsAutomation=false.
	taskSidecarDir := filepath.Join(sidecarsDir, "task-1")
	if err := os.MkdirAll(taskSidecarDir, 0o700); err != nil {
		t.Fatalf("mkdir task sidecar: %v", err)
	}
	taskSidecarJSON := filepath.Join(taskSidecarDir, "sidecar.json")
	if err := os.WriteFile(taskSidecarJSON, []byte(`{"has_web_ui": true}`), 0o600); err != nil {
		t.Fatalf("write sidecar.json: %v", err)
	}
	byID, _ = fetchSidecarProjectsInfo()
	if byID["proj-task-1"].IsAutomation {
		t.Fatalf("expected creating sidecar.json with has_web_ui=true to flip IsAutomation=false immediately")
	}

	// 3. In-place edit of sidecar.json back to has_web_ui=false flips IsAutomation back to true immediately.
	if err := os.WriteFile(taskSidecarJSON, []byte(`{"has_web_ui": false, "note": "automation"}`), 0o600); err != nil {
		t.Fatalf("rewrite sidecar.json: %v", err)
	}
	byID, _ = fetchSidecarProjectsInfo()
	if !byID["proj-task-1"].IsAutomation {
		t.Fatalf("expected in-place edit of sidecar.json to flip IsAutomation=true immediately")
	}

	// 4. Deleting p2.json removes it immediately and prunes cachedGeminiParsedProjFiles.
	if err := os.Remove(p2Path); err != nil {
		t.Fatalf("remove p2.json: %v", err)
	}
	items = fetchProjectsFromGeminiConfig()
	if len(items) != 1 || items[0].ID != "p1" {
		t.Fatalf("expected only p1 after deleting p2.json, got %+v", items)
	}
	geminiCfgCacheMu.RLock()
	_, stillCached := cachedGeminiParsedProjFiles[p2Path]
	geminiCfgCacheMu.RUnlock()
	if stillCached {
		t.Fatalf("expected deleted p2.json to be pruned from parsed file cache")
	}
}

func TestGeminiConfigCacheWorkspaceExistenceRecheckSkipsJSONReads(t *testing.T) {
	tmpHome, _, projDir, _ := isolateGeminiConfigEnv(t)

	wsDir := filepath.Join(tmpHome, "ephemeral-ws")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "eph.json"), []byte(fmt.Sprintf(
		`{"id":"eph-1","name":"Ephemeral","projectResources":{"resources":[{"folderUri":%q}]}}`,
		fileURIForPath(wsDir),
	)), 0o600); err != nil {
		t.Fatalf("write eph.json: %v", err)
	}

	var reads atomic.Int64
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		reads.Add(1)
		return orig(p)
	})

	if items := fetchProjectsFromGeminiConfig(); len(items) != 1 || items[0].ID != "eph-1" {
		t.Fatalf("initial fetchProjectsFromGeminiConfig = %+v, want eph-1", items)
	}

	// Remove workspace directory on disk without touching eph.json, and expire ONLY the
	// local-path stat window (not the config snapshot).
	if err := os.RemoveAll(wsDir); err != nil {
		t.Fatalf("remove wsDir: %v", err)
	}
	geminiCfgCacheMu.Lock()
	cachedGeminiCfgProjAt = time.Now().Add(-geminiCfgWorkspaceStatMaxAge - time.Second)
	geminiCfgCacheMu.Unlock()

	reads.Store(0)
	if items := fetchProjectsFromGeminiConfig(); len(items) != 0 {
		t.Fatalf("expected deleted workspace dir to be filtered out, got %+v", items)
	}
	if got := reads.Load(); got != 0 {
		t.Fatalf("expected 0 JSON file reads when re-checking workspace dir existence, got %d", got)
	}
}

func TestWorkspaceStorageCacheFileFingerprintAndCodeWorkspaceEdits(t *testing.T) {
	tmpHome, _, _, _ := isolateGeminiConfigEnv(t)

	var wsStorageRoot string
	if runtime.GOOS == "windows" {
		wsStorageRoot = filepath.Join(tmpHome, "AppData", "Roaming", "Antigravity", "User", "workspaceStorage")
	} else if runtime.GOOS == "darwin" {
		wsStorageRoot = filepath.Join(tmpHome, "Library", "Application Support", "Antigravity", "User", "workspaceStorage")
	} else {
		wsStorageRoot = filepath.Join(tmpHome, ".config", "Antigravity", "User", "workspaceStorage")
	}
	slotDir := filepath.Join(wsStorageRoot, "slot-1")
	if err := os.MkdirAll(slotDir, 0o700); err != nil {
		t.Fatalf("mkdir slotDir: %v", err)
	}

	folderA := filepath.Join(tmpHome, "folder-a")
	folderB := filepath.Join(tmpHome, "folder-b")
	folderC := filepath.Join(tmpHome, "folder-c")
	for _, d := range []string{folderA, folderB, folderC} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	codeWSPath := filepath.Join(tmpHome, "multi.code-workspace")
	if err := os.WriteFile(codeWSPath, []byte(fmt.Sprintf(`{"folders":[{"path":%q}]}`, folderB)), 0o600); err != nil {
		t.Fatalf("write code-workspace: %v", err)
	}
	wsJSONPath := filepath.Join(slotDir, "workspace.json")
	if err := os.WriteFile(wsJSONPath, []byte(fmt.Sprintf(`{"folder":%q,"workspace":%q}`, fileURIForPath(folderA), fileURIForPath(codeWSPath))), 0o600); err != nil {
		t.Fatalf("write workspace.json: %v", err)
	}

	var reads atomic.Int64
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		reads.Add(1)
		return orig(p)
	})

	roots := fetchAutoWorkspaceRootsFromWorkspaceStorage()
	if len(roots) != 2 {
		t.Fatalf("initial workspaceStorage roots = %v, want 2 (%q, %q)", roots, folderA, folderB)
	}
	if reads.Load() == 0 {
		t.Fatalf("expected cold workspaceStorage load to read workspace.json")
	}

	// Warm hits incur zero workspace.json reads (no 5s hard TTL expiry).
	reads.Store(0)
	for i := 0; i < 5; i++ {
		if got := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(got) != 2 {
			t.Fatalf("warm workspaceStorage roots = %v, want 2", got)
		}
	}
	if got := reads.Load(); got != 0 {
		t.Fatalf("expected 0 reads on warm workspaceStorage cache hits, got %d", got)
	}

	// In-place edit to referenced .code-workspace file is detected immediately without touching workspace.json.
	if err := os.WriteFile(codeWSPath, []byte(fmt.Sprintf(`{"folders":[{"path":%q},{"path":%q}]}`, folderB, folderC)), 0o600); err != nil {
		t.Fatalf("rewrite code-workspace: %v", err)
	}
	roots = fetchAutoWorkspaceRootsFromWorkspaceStorage()
	if len(roots) != 3 {
		t.Fatalf("expected 3 roots after .code-workspace in-place edit, got %v", roots)
	}
}

func TestGeminiConfigCacheStaleInFlightRebuildDoesNotOverwriteNewerCache(t *testing.T) {
	tmpHome, _, projDir, _ := isolateGeminiConfigEnv(t)

	wsDir := filepath.Join(tmpHome, "ws-race")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	projPath := filepath.Join(projDir, "race.json")
	if err := os.WriteFile(projPath, []byte(fmt.Sprintf(
		`{"id":"race-1","name":"OldName","projectResources":{"resources":[{"folderUri":%q}]}}`,
		fileURIForPath(wsDir),
	)), 0o600); err != nil {
		t.Fatalf("write old race.json: %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var blockedOnce atomic.Bool
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		if filepath.Clean(p) == filepath.Clean(projPath) && blockedOnce.CompareAndSwap(false, true) {
			data, err := orig(p)
			close(entered)
			<-release
			return data, err
		}
		return orig(p)
	})

	done := make(chan []ProjectItem, 1)
	go func() {
		done <- fetchProjectsFromGeminiConfig()
	}()
	<-entered

	// While goroutine 1 is paused holding OldName, update race.json to NewName and populate fresh cache.
	if err := os.WriteFile(projPath, []byte(fmt.Sprintf(
		`{"id":"race-1","name":"NewNameUpdated","projectResources":{"resources":[{"folderUri":%q}]}}`,
		fileURIForPath(wsDir),
	)), 0o600); err != nil {
		t.Fatalf("write new race.json: %v", err)
	}
	invalidateGeminiConfigCaches()
	fresh := fetchProjectsFromGeminiConfig()
	if len(fresh) != 1 || fresh[0].Name != "NewNameUpdated" {
		t.Fatalf("expected fresh load to see NewNameUpdated, got %+v", fresh)
	}

	// Release stale goroutine 1; it must NOT overwrite cached snapshot or parsed file cache.
	close(release)
	<-done

	// Inspect cache state directly under lock before any follow-up fetch could repair it.
	geminiCfgCacheMu.RLock()
	cachedSnap := cachedGeminiCfgSnap
	cachedParsed, hasParsed := cachedGeminiParsedProjFiles[projPath]
	cachedItems := cloneProjectItems(cachedGeminiCfgProjects)
	geminiCfgCacheMu.RUnlock()
	if cachedSnap == nil || len(cachedSnap.projectCandidates) != 1 || cachedSnap.projectCandidates[0].item.Name != "NewNameUpdated" {
		t.Fatalf("stale rebuild corrupted cachedGeminiCfgSnap: %+v", cachedSnap)
	}
	if !hasParsed || cachedParsed.prj.Name != "NewNameUpdated" {
		t.Fatalf("stale rebuild corrupted cachedGeminiParsedProjFiles: has=%v entry=%+v", hasParsed, cachedParsed)
	}
	if len(cachedItems) != 1 || cachedItems[0].Name != "NewNameUpdated" {
		t.Fatalf("stale rebuild corrupted cachedGeminiCfgProjects: %+v", cachedItems)
	}
}

func TestGeminiConfigCacheInvalidationReleaseBeforeFreshAndSameGenOutOfOrder(t *testing.T) {
	tmpHome, _, projDir, _ := isolateGeminiConfigEnv(t)

	wsDir := filepath.Join(tmpHome, "ws-oo")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	projPath := filepath.Join(projDir, "oo.json")
	if err := os.WriteFile(projPath, []byte(fmt.Sprintf(
		`{"id":"oo-1","name":"Initial","projectResources":{"resources":[{"folderUri":%q}]}}`,
		fileURIForPath(wsDir),
	)), 0o600); err != nil {
		t.Fatalf("write initial oo.json: %v", err)
	}

	// Case A: Invalidate while reader is in flight, release stale reader BEFORE starting any fresh reader.
	// Neither cachedGeminiCfgSnap nor cachedGeminiCfgProjects nor cachedGeminiParsedProjFiles may be repopulated.
	enteredA := make(chan struct{})
	releaseA := make(chan struct{})
	var blockedA atomic.Bool
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		if filepath.Clean(p) == filepath.Clean(projPath) && blockedA.CompareAndSwap(false, true) {
			data, err := orig(p)
			close(enteredA)
			<-releaseA
			return data, err
		}
		return orig(p)
	})

	doneA := make(chan []ProjectItem, 1)
	go func() { doneA <- fetchProjectsFromGeminiConfig() }()
	<-enteredA

	invalidateGeminiConfigCaches()
	close(releaseA)
	<-doneA

	geminiCfgCacheMu.RLock()
	snapAfterInv := cachedGeminiCfgSnap
	projAfterInv := cachedGeminiCfgProjects
	parsedLenAfterInv := len(cachedGeminiParsedProjFiles)
	geminiCfgCacheMu.RUnlock()
	if snapAfterInv != nil || projAfterInv != nil || parsedLenAfterInv != 0 {
		t.Fatalf("stale pre-invalidation reader repopulated cleared caches: snap=%v projs=%v parsedLen=%d",
			snapAfterInv != nil, projAfterInv != nil, parsedLenAfterInv)
	}

	// Case B: Same-generation out-of-order rebuilds (NO invalidation between goroutine 1 and goroutine 2).
	// Older buildSeq goroutine 1 must not overwrite newer buildSeq goroutine 2's snapshot or parsed-file cache.
	enteredB := make(chan struct{})
	releaseB := make(chan struct{})
	var blockedB atomic.Bool
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		if filepath.Clean(p) == filepath.Clean(projPath) && blockedB.CompareAndSwap(false, true) {
			data, err := orig(p)
			close(enteredB)
			<-releaseB
			return data, err
		}
		return orig(p)
	})

	doneB := make(chan []ProjectItem, 1)
	go func() { doneB <- fetchProjectsFromGeminiConfig() }()
	<-enteredB

	// Edit file WITHOUT calling invalidateGeminiConfigCaches() so both rebuilds share the same generation.
	if err := os.WriteFile(projPath, []byte(fmt.Sprintf(
		`{"id":"oo-1","name":"WinnerSameGen","projectResources":{"resources":[{"folderUri":%q}]}}`,
		fileURIForPath(wsDir),
	)), 0o600); err != nil {
		t.Fatalf("rewrite oo.json: %v", err)
	}
	if got := fetchProjectsFromGeminiConfig(); len(got) != 1 || got[0].Name != "WinnerSameGen" {
		t.Fatalf("same-gen winner fetch = %+v, want WinnerSameGen", got)
	}

	close(releaseB)
	<-doneB

	geminiCfgCacheMu.RLock()
	winSnap := cachedGeminiCfgSnap
	winParsed, hasWinParsed := cachedGeminiParsedProjFiles[projPath]
	winProjs := cloneProjectItems(cachedGeminiCfgProjects)
	geminiCfgCacheMu.RUnlock()
	if winSnap == nil || len(winSnap.projectCandidates) != 1 || winSnap.projectCandidates[0].item.Name != "WinnerSameGen" {
		t.Fatalf("older same-gen rebuild overwrote cachedGeminiCfgSnap: %+v", winSnap)
	}
	if !hasWinParsed || winParsed.prj.Name != "WinnerSameGen" {
		t.Fatalf("older same-gen rebuild mutated cachedGeminiParsedProjFiles: has=%v entry=%+v", hasWinParsed, winParsed)
	}
	if len(winProjs) != 1 || winProjs[0].Name != "WinnerSameGen" {
		t.Fatalf("older same-gen rebuild overwrote cachedGeminiCfgProjects: %+v", winProjs)
	}
}

func TestGeminiConfigCacheSameSizeEditWithChangedMtime(t *testing.T) {
	tmpHome, cfgDir, _, _ := isolateGeminiConfigEnv(t)

	cfgPath := filepath.Join(cfgDir, "config.json")
	cfgV1 := `{"sidecars":{"sc-a":{"projectId":"pid-1111"}}}`
	cfgV2 := `{"sidecars":{"sc-a":{"projectId":"pid-2222"}}}`
	if len(cfgV1) != len(cfgV2) {
		t.Fatalf("test setup error: expected equal length config payloads")
	}
	if err := os.WriteFile(cfgPath, []byte(cfgV1), 0o600); err != nil {
		t.Fatalf("write config.json v1: %v", err)
	}
	t1 := time.Now().Add(-10 * time.Second).Truncate(time.Second)
	_ = os.Chtimes(cfgPath, t1, t1)

	byID, _ := fetchSidecarProjectsInfo()
	if _, ok := byID["pid-1111"]; !ok {
		t.Fatalf("expected pid-1111 initially, got %+v", byID)
	}

	// Same-size in-place edit with bumped mtime must invalidate immediately.
	if err := os.WriteFile(cfgPath, []byte(cfgV2), 0o600); err != nil {
		t.Fatalf("write config.json v2: %v", err)
	}
	t2 := t1.Add(3 * time.Second)
	_ = os.Chtimes(cfgPath, t2, t2)

	byID, _ = fetchSidecarProjectsInfo()
	if _, ok := byID["pid-2222"]; !ok {
		t.Fatalf("same-size config.json edit with changed mtime was not detected: %+v", byID)
	}

	// Same-size in-place edit on workspace.json with changed mtime.
	var wsStorageRoot string
	if runtime.GOOS == "windows" {
		wsStorageRoot = filepath.Join(tmpHome, "AppData", "Roaming", "Antigravity", "User", "workspaceStorage")
	} else if runtime.GOOS == "darwin" {
		wsStorageRoot = filepath.Join(tmpHome, "Library", "Application Support", "Antigravity", "User", "workspaceStorage")
	} else {
		wsStorageRoot = filepath.Join(tmpHome, ".config", "Antigravity", "User", "workspaceStorage")
	}
	slotDir := filepath.Join(wsStorageRoot, "slot-same-size")
	if err := os.MkdirAll(slotDir, 0o700); err != nil {
		t.Fatalf("mkdir slotDir: %v", err)
	}
	dir1 := filepath.Join(tmpHome, "dir-1111")
	dir2 := filepath.Join(tmpHome, "dir-2222")
	_ = os.MkdirAll(dir1, 0o700)
	_ = os.MkdirAll(dir2, 0o700)
	wsPath := filepath.Join(slotDir, "workspace.json")
	wsV1 := fmt.Sprintf(`{"folder":%q}`, fileURIForPath(dir1))
	wsV2 := fmt.Sprintf(`{"folder":%q}`, fileURIForPath(dir2))
	if len(wsV1) != len(wsV2) {
		t.Fatalf("test setup error: expected equal length workspace.json payloads")
	}
	if err := os.WriteFile(wsPath, []byte(wsV1), 0o600); err != nil {
		t.Fatalf("write workspace.json v1: %v", err)
	}
	_ = os.Chtimes(wsPath, t1, t1)

	roots := fetchAutoWorkspaceRootsFromWorkspaceStorage()
	if len(roots) != 1 || !strings.EqualFold(roots[0], dir1) {
		t.Fatalf("initial workspaceStorage roots = %v, want [%q]", roots, dir1)
	}
	if err := os.WriteFile(wsPath, []byte(wsV2), 0o600); err != nil {
		t.Fatalf("write workspace.json v2: %v", err)
	}
	_ = os.Chtimes(wsPath, t2, t2)

	roots = fetchAutoWorkspaceRootsFromWorkspaceStorage()
	if len(roots) != 1 || !strings.EqualFold(roots[0], dir2) {
		t.Fatalf("same-size workspace.json edit with changed mtime not detected: %v", roots)
	}
}

func TestGeminiConfigCacheTransientReadFailureDoesNotPoisonCache(t *testing.T) {
	tmpHome, cfgDir, projDir, sidecarsDir := isolateGeminiConfigEnv(t)

	wsDir := filepath.Join(tmpHome, "ws-transient")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"sidecars":{"ui-1":{"projectId":"proj-ui-1"}}}`), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	scPath := filepath.Join(sidecarsDir, "ui-1", "sidecar.json")
	if err := os.MkdirAll(filepath.Dir(scPath), 0o700); err != nil {
		t.Fatalf("mkdir sidecar dir: %v", err)
	}
	if err := os.WriteFile(scPath, []byte(`{"has_web_ui":true}`), 0o600); err != nil {
		t.Fatalf("write sidecar.json: %v", err)
	}
	projPath := filepath.Join(projDir, "app.json")
	if err := os.WriteFile(projPath, []byte(fmt.Sprintf(
		`{"id":"app-1","name":"App","projectResources":{"resources":[{"folderUri":%q}]}}`,
		fileURIForPath(wsDir),
	)), 0o600); err != nil {
		t.Fatalf("write app.json: %v", err)
	}

	var failTarget atomic.Pointer[string]
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		if tgt := failTarget.Load(); tgt != nil && filepath.Clean(p) == filepath.Clean(*tgt) {
			return nil, errors.New("simulated transient sharing violation")
		}
		return orig(p)
	})

	for _, target := range []string{cfgPath, projPath, scPath} {
		invalidateGeminiConfigCaches()
		tgt := target
		failTarget.Store(&tgt)

		_ = fetchProjectsFromGeminiConfig()
		geminiCfgCacheMu.RLock()
		published := cachedGeminiCfgSnap != nil
		geminiCfgCacheMu.RUnlock()
		if published {
			t.Fatalf("transient read failure on %s poisoned cachedGeminiCfgSnap", filepath.Base(target))
		}

		// Recover WITHOUT changing any file metadata on disk.
		failTarget.Store(nil)
		items := fetchProjectsFromGeminiConfig()
		byID, _ := fetchSidecarProjectsInfo()
		if len(items) != 1 || items[0].ID != "app-1" {
			t.Fatalf("recovery after transient failure on %s returned items=%+v", filepath.Base(target), items)
		}
		if info, ok := byID["proj-ui-1"]; !ok || info.IsAutomation {
			t.Fatalf("recovery after transient failure on %s returned sidecar=%+v", filepath.Base(target), info)
		}
	}

	// Same transient-read recovery check for workspaceStorage/*/workspace.json.
	var wsStorageRoot string
	if runtime.GOOS == "windows" {
		wsStorageRoot = filepath.Join(tmpHome, "AppData", "Roaming", "Antigravity", "User", "workspaceStorage")
	} else if runtime.GOOS == "darwin" {
		wsStorageRoot = filepath.Join(tmpHome, "Library", "Application Support", "Antigravity", "User", "workspaceStorage")
	} else {
		wsStorageRoot = filepath.Join(tmpHome, ".config", "Antigravity", "User", "workspaceStorage")
	}
	wsJSON := filepath.Join(wsStorageRoot, "slot-err", "workspace.json")
	if err := os.MkdirAll(filepath.Dir(wsJSON), 0o700); err != nil {
		t.Fatalf("mkdir wsStorage slot: %v", err)
	}
	if err := os.WriteFile(wsJSON, []byte(fmt.Sprintf(`{"folder":%q}`, fileURIForPath(wsDir))), 0o600); err != nil {
		t.Fatalf("write workspace.json: %v", err)
	}
	invalidateGeminiConfigCaches()
	failTarget.Store(&wsJSON)
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 0 {
		t.Fatalf("expected empty roots during transient workspace.json read failure, got %v", roots)
	}
	geminiCfgCacheMu.RLock()
	wsPublished := cachedWSStorageSnap != nil
	geminiCfgCacheMu.RUnlock()
	if wsPublished {
		t.Fatalf("transient read failure poisoned cachedWSStorageSnap")
	}
	failTarget.Store(nil)
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 1 || !strings.EqualFold(roots[0], wsDir) {
		t.Fatalf("workspaceStorage did not recover after transient read failure: %v", roots)
	}

	// Same transient-read recovery check for a referenced .code-workspace descriptor.
	codeWS := filepath.Join(tmpHome, "transient.code-workspace")
	if err := os.WriteFile(codeWS, []byte(fmt.Sprintf(`{"folders":[{"path":%q}]}`, wsDir)), 0o600); err != nil {
		t.Fatalf("write transient.code-workspace: %v", err)
	}
	if err := os.WriteFile(wsJSON, []byte(fmt.Sprintf(`{"workspace":%q}`, fileURIForPath(codeWS))), 0o600); err != nil {
		t.Fatalf("update workspace.json with code-workspace: %v", err)
	}
	var failCodeWS atomic.Bool
	hookCodeWorkspaceReadFile(t, func(p string, maxBytes int64, validate func(string) bool, orig func(string, int64, func(string) bool) ([]byte, error)) ([]byte, error) {
		if failCodeWS.Load() {
			return nil, errors.New("simulated transient code-workspace read error")
		}
		return orig(p, maxBytes, validate)
	})

	invalidateGeminiConfigCaches()
	failCodeWS.Store(true)
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 0 {
		t.Fatalf("expected empty roots during transient .code-workspace read failure, got %v", roots)
	}
	geminiCfgCacheMu.RLock()
	wsCodePublished := cachedWSStorageSnap != nil
	geminiCfgCacheMu.RUnlock()
	if wsCodePublished {
		t.Fatalf("transient .code-workspace read failure poisoned cachedWSStorageSnap")
	}
	failCodeWS.Store(false)
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 1 || !strings.EqualFold(roots[0], wsDir) {
		t.Fatalf("workspaceStorage did not recover after transient .code-workspace read failure: %v", roots)
	}
}

func TestWorkspaceStorageCacheDescriptorCreationAndSymlinkTransitions(t *testing.T) {
	tmpHome, _, _, _ := isolateGeminiConfigEnv(t)

	var wsStorageRoot string
	if runtime.GOOS == "windows" {
		wsStorageRoot = filepath.Join(tmpHome, "AppData", "Roaming", "Antigravity", "User", "workspaceStorage")
	} else if runtime.GOOS == "darwin" {
		wsStorageRoot = filepath.Join(tmpHome, "Library", "Application Support", "Antigravity", "User", "workspaceStorage")
	} else {
		wsStorageRoot = filepath.Join(tmpHome, ".config", "Antigravity", "User", "workspaceStorage")
	}
	slotDir := filepath.Join(wsStorageRoot, "slot-sym")
	if err := os.MkdirAll(slotDir, 0o700); err != nil {
		t.Fatalf("mkdir slotDir: %v", err)
	}

	dir1 := filepath.Join(tmpHome, "sym-dir-1")
	dir2 := filepath.Join(tmpHome, "sym-dir-2")
	_ = os.MkdirAll(dir1, 0o700)
	_ = os.MkdirAll(dir2, 0o700)

	// 1. Previously missing .code-workspace descriptor created later must be picked up immediately.
	lateWS := filepath.Join(tmpHome, "late.code-workspace")
	wsJSON := filepath.Join(slotDir, "workspace.json")
	if err := os.WriteFile(wsJSON, []byte(fmt.Sprintf(`{"workspace":%q}`, fileURIForPath(lateWS))), 0o600); err != nil {
		t.Fatalf("write workspace.json: %v", err)
	}
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 0 {
		t.Fatalf("expected 0 roots while descriptor missing, got %v", roots)
	}
	if err := os.WriteFile(lateWS, []byte(fmt.Sprintf(`{"folders":[{"path":%q}]}`, dir1)), 0o600); err != nil {
		t.Fatalf("create late.code-workspace: %v", err)
	}
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 1 || !strings.EqualFold(roots[0], dir1) {
		t.Fatalf("expected newly created .code-workspace to be detected immediately, got %v", roots)
	}

	// 2. Symlink retargeting and deletion while old targets remain unchanged.
	target1 := filepath.Join(tmpHome, "target1.code-workspace")
	target2 := filepath.Join(tmpHome, "target2.code-workspace")
	_ = os.WriteFile(target1, []byte(fmt.Sprintf(`{"folders":[{"path":%q}]}`, dir1)), 0o600)
	_ = os.WriteFile(target2, []byte(fmt.Sprintf(`{"folders":[{"path":%q}]}`, dir2)), 0o600)
	aliasPath := filepath.Join(tmpHome, "alias.code-workspace")
	if err := os.Symlink(target1, aliasPath); err != nil {
		t.Skipf("skipping symlink retarget assertions (os.Symlink unavailable: %v)", err)
	}
	if err := os.WriteFile(wsJSON, []byte(fmt.Sprintf(`{"workspace":%q}`, fileURIForPath(aliasPath))), 0o600); err != nil {
		t.Fatalf("write symlink workspace.json: %v", err)
	}
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 1 || !strings.EqualFold(roots[0], dir1) {
		t.Fatalf("initial symlink workspaceStorage roots = %v, want [%q]", roots, dir1)
	}

	// Retarget alias -> target2 without modifying target1.
	if err := os.Remove(aliasPath); err != nil {
		t.Fatalf("remove old symlink: %v", err)
	}
	if err := os.Symlink(target2, aliasPath); err != nil {
		t.Fatalf("retarget symlink: %v", err)
	}
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 1 || !strings.EqualFold(roots[0], dir2) {
		t.Fatalf("retargeted symlink was not detected: got %v, want [%q]", roots, dir2)
	}

	// Delete alias while target2 remains unchanged.
	if err := os.Remove(aliasPath); err != nil {
		t.Fatalf("delete symlink: %v", err)
	}
	if roots := fetchAutoWorkspaceRootsFromWorkspaceStorage(); len(roots) != 0 {
		t.Fatalf("deleted symlink left stale roots: %v", roots)
	}
}

func TestGeminiConfigCacheParsedFileCapBoundaries(t *testing.T) {
	tmpHome, _, projDir, _ := isolateGeminiConfigEnv(t)

	wsDir := filepath.Join(tmpHome, "ws-cap")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	wsURI := fileURIForPath(wsDir)

	writeProj := func(idx int, name string) string {
		p := filepath.Join(projDir, fmt.Sprintf("p-%03d.json", idx))
		body := fmt.Sprintf(`{"id":"cap-%03d","name":%q,"projectResources":{"resources":[{"folderUri":%q}]}}`, idx, name, wsURI)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatalf("write p-%03d.json: %v", idx, err)
		}
		return p
	}

	// 1. Populate exact cap (256 files): editing 1 file must NOT wipe the other 255 cached parsed entries.
	var firstPath string
	for i := 0; i < geminiCfgParsedFileCacheCap; i++ {
		p := writeProj(i, fmt.Sprintf("Proj-%03d", i))
		if i == 0 {
			firstPath = p
		}
	}
	var reads atomic.Int64
	hookGeminiConfigReadFile(t, func(p string, orig func(string) ([]byte, error)) ([]byte, error) {
		reads.Add(1)
		return orig(p)
	})

	if items := fetchProjectsFromGeminiConfig(); len(items) != geminiCfgParsedFileCacheCap {
		t.Fatalf("expected %d projects, got %d", geminiCfgParsedFileCacheCap, len(items))
	}
	geminiCfgCacheMu.RLock()
	capLen := len(cachedGeminiParsedProjFiles)
	geminiCfgCacheMu.RUnlock()
	if capLen != geminiCfgParsedFileCacheCap {
		t.Fatalf("expected parsed file cache len=%d, got %d", geminiCfgParsedFileCacheCap, capLen)
	}

	// Edit 1 file at cap=256: only that 1 file may be re-read; the other 255 must stay cached.
	reads.Store(0)
	_ = os.WriteFile(firstPath, []byte(fmt.Sprintf(`{"id":"cap-000","name":"Proj-000-Edited","projectResources":{"resources":[{"folderUri":%q}]}}`, wsURI)), 0o600)
	if items := fetchProjectsFromGeminiConfig(); len(items) != geminiCfgParsedFileCacheCap {
		t.Fatalf("expected %d projects after 1 edit, got %d", geminiCfgParsedFileCacheCap, len(items))
	}
	if got := reads.Load(); got != 1 {
		t.Fatalf("expected exactly 1 file read when editing 1 of 256 cached projects, got %d", got)
	}
	geminiCfgCacheMu.RLock()
	postEditLen := len(cachedGeminiParsedProjFiles)
	editedEntry, hasEdited := cachedGeminiParsedProjFiles[firstPath]
	untouchedSurviving := 0
	for i := 1; i < geminiCfgParsedFileCacheCap; i++ {
		p := filepath.Join(projDir, fmt.Sprintf("p-%03d.json", i))
		if e, ok := cachedGeminiParsedProjFiles[p]; ok && e.prj.Name == fmt.Sprintf("Proj-%03d", i) {
			untouchedSurviving++
		}
	}
	geminiCfgCacheMu.RUnlock()
	if postEditLen != geminiCfgParsedFileCacheCap || !hasEdited || editedEntry.prj.Name != "Proj-000-Edited" || untouchedSurviving != geminiCfgParsedFileCacheCap-1 {
		t.Fatalf("unexpected parsed cache after 1-of-256 edit: len=%d hasEdited=%v editedName=%q untouched=%d",
			postEditLen, hasEdited, editedEntry.prj.Name, untouchedSurviving)
	}

	// 2. Cold load of 257 files must stay bounded at <= 256 parsed entries while returning all 257 projects.
	writeProj(geminiCfgParsedFileCacheCap, "Proj-256")
	invalidateGeminiConfigCaches()
	if items := fetchProjectsFromGeminiConfig(); len(items) != geminiCfgParsedFileCacheCap+1 {
		t.Fatalf("expected %d projects on 257-file cold load, got %d", geminiCfgParsedFileCacheCap+1, len(items))
	}
	geminiCfgCacheMu.RLock()
	boundedLen := len(cachedGeminiParsedProjFiles)
	geminiCfgCacheMu.RUnlock()
	if boundedLen > geminiCfgParsedFileCacheCap {
		t.Fatalf("parsed file cache exceeded cap %d: got %d", geminiCfgParsedFileCacheCap, boundedLen)
	}
	// Steady state still serves all 257 projects from snapshot with 0 file reads.
	reads.Store(0)
	if items := fetchProjectsFromGeminiConfig(); len(items) != geminiCfgParsedFileCacheCap+1 {
		t.Fatalf("warm 257-file fetch returned %d", len(items))
	}
	if got := reads.Load(); got != 0 {
		t.Fatalf("expected 0 reads on warm 257-file snapshot hit, got %d", got)
	}
}

func TestGeminiConfigCacheVirtualProjectPrecedence(t *testing.T) {
	tmpHome, _, projDir, _ := isolateGeminiConfigEnv(t)

	wsDir := filepath.Join(tmpHome, "ws-precedence")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	// a.json (local) sorts before b.json (virtual) and both share ID "dup-proj".
	if err := os.WriteFile(filepath.Join(projDir, "a.json"), []byte(fmt.Sprintf(
		`{"id":"dup-proj","name":"LocalWinner","projectResources":{"resources":[{"folderUri":%q}]}}`,
		fileURIForPath(wsDir),
	)), 0o600); err != nil {
		t.Fatalf("write a.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "b.json"), []byte(
		`{"id":"dup-proj","name":"VirtualFallback","projectResources":{}}`,
	), 0o600); err != nil {
		t.Fatalf("write b.json: %v", err)
	}

	// While wsDir exists, a.json wins -> dup-proj is NOT virtual and must not appear in virtualNames.
	items := fetchProjectsFromGeminiConfig()
	if len(items) != 1 || items[0].IsVirtual || items[0].Name != "LocalWinner" {
		t.Fatalf("expected LocalWinner to win while wsDir exists, got %+v", items)
	}
	if vNames := fetchGeminiConfigVirtualProjectNames(); vNames["dup-proj"] != "" {
		t.Fatalf("expected dup-proj excluded from virtual names while local project exists, got %+v", vNames)
	}

	// Once wsDir is removed, a.json is filtered out and b.json wins as virtual.
	if err := os.RemoveAll(wsDir); err != nil {
		t.Fatalf("remove wsDir: %v", err)
	}
	invalidateGeminiConfigCaches()
	items = fetchProjectsFromGeminiConfig()
	if len(items) != 1 || !items[0].IsVirtual || items[0].Name != "VirtualFallback" {
		t.Fatalf("expected VirtualFallback to win once wsDir is missing, got %+v", items)
	}
	if vNames := fetchGeminiConfigVirtualProjectNames(); vNames["dup-proj"] != "VirtualFallback" {
		t.Fatalf("expected dup-proj=VirtualFallback in virtual names once local dir removed, got %+v", vNames)
	}
}

func TestGeminiConfigCacheParsedEntryExpiryRefreshesSameSizeSameMtimeEdit(t *testing.T) {
	tmpHome, _, projDir, _ := isolateGeminiConfigEnv(t)

	wsDir := filepath.Join(tmpHome, "ws-ttl")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	wsURI := fileURIForPath(wsDir)
	projPath := filepath.Join(projDir, "ttl.json")

	bodyV1 := fmt.Sprintf(`{"id":"ttl-1","name":"NameAAAA","projectResources":{"resources":[{"folderUri":%q}]}}`, wsURI)
	bodyV2 := fmt.Sprintf(`{"id":"ttl-1","name":"NameBBBB","projectResources":{"resources":[{"folderUri":%q}]}}`, wsURI)
	if len(bodyV1) != len(bodyV2) {
		t.Fatalf("expected equal length payloads")
	}
	if err := os.WriteFile(projPath, []byte(bodyV1), 0o600); err != nil {
		t.Fatalf("write v1: %v", err)
	}
	fi, err := os.Stat(projPath)
	if err != nil {
		t.Fatalf("stat v1: %v", err)
	}
	origMod := fi.ModTime()

	if items := fetchProjectsFromGeminiConfig(); len(items) != 1 || items[0].Name != "NameAAAA" {
		t.Fatalf("initial fetch = %+v, want NameAAAA", items)
	}

	// Overwrite with exact same size and restore exact original mtime.
	if err := os.WriteFile(projPath, []byte(bodyV2), 0o600); err != nil {
		t.Fatalf("write v2: %v", err)
	}
	if err := os.Chtimes(projPath, origMod, origMod); err != nil {
		t.Fatalf("chtimes v2: %v", err)
	}

	// Simulate 5-minute safety-net TTL expiration on BOTH snapshot and parsed-file entry
	// WITHOUT calling invalidateGeminiConfigCaches() and WITHOUT expiring cachedGeminiCfgProjAt.
	// Pointer identity (cachedGeminiCfgProjSnap == snap) must refresh immediately without a 2s lag.
	expired := time.Now().Add(-geminiCfgSnapshotMaxAge - time.Second)
	geminiCfgCacheMu.Lock()
	if cachedGeminiCfgSnap != nil {
		cachedGeminiCfgSnap.builtAt = expired
	}
	if entry, ok := cachedGeminiParsedProjFiles[projPath]; ok {
		entry.cachedAt = expired
		cachedGeminiParsedProjFiles[projPath] = entry
	}
	geminiCfgCacheMu.Unlock()

	if items := fetchProjectsFromGeminiConfig(); len(items) != 1 || items[0].Name != "NameBBBB" {
		t.Fatalf("expected expired parsed-file cache to re-read same-size/same-mtime edit immediately, got %+v", items)
	}

	// Editing a previously valid project JSON into invalid or empty content must evict
	// its stale parsed-file cache entry so it no longer consumes the 256-entry budget.
	if err := os.WriteFile(projPath, []byte("{corrupt-json"), 0o600); err != nil {
		t.Fatalf("write corrupt json: %v", err)
	}
	if items := fetchProjectsFromGeminiConfig(); len(items) != 0 {
		t.Fatalf("expected corrupt project json to be excluded, got %+v", items)
	}
	geminiCfgCacheMu.RLock()
	_, stillCachedCorrupt := cachedGeminiParsedProjFiles[projPath]
	geminiCfgCacheMu.RUnlock()
	if stillCachedCorrupt {
		t.Fatalf("expected corrupt project json to be evicted from cachedGeminiParsedProjFiles")
	}

	// Restore valid content, verify cached, then truncate to empty and verify evicted again.
	if err := os.WriteFile(projPath, []byte(bodyV2), 0o600); err != nil {
		t.Fatalf("restore valid json: %v", err)
	}
	if items := fetchProjectsFromGeminiConfig(); len(items) != 1 {
		t.Fatalf("expected restored valid json to load, got %+v", items)
	}
	if err := os.WriteFile(projPath, nil, 0o600); err != nil {
		t.Fatalf("truncate json: %v", err)
	}
	if items := fetchProjectsFromGeminiConfig(); len(items) != 0 {
		t.Fatalf("expected empty project json to be excluded, got %+v", items)
	}
	geminiCfgCacheMu.RLock()
	_, stillCachedEmpty := cachedGeminiParsedProjFiles[projPath]
	geminiCfgCacheMu.RUnlock()
	if stillCachedEmpty {
		t.Fatalf("expected empty project json to be evicted from cachedGeminiParsedProjFiles")
	}
}

func TestGeminiConfigCacheConcurrentRaceStress(t *testing.T) {
	tmpHome, cfgDir, projDir, _ := isolateGeminiConfigEnv(t)

	wsDir := filepath.Join(tmpHome, "ws-stress")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(`{"sidecars":{"s1":{"projectId":"ps1"}}}`), 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "stress.json"), []byte(fmt.Sprintf(
		`{"id":"stress-1","name":"Stress","projectResources":{"resources":[{"folderUri":%q}]}}`,
		fileURIForPath(wsDir),
	)), 0o600); err != nil {
		t.Fatalf("write stress.json: %v", err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 30; i++ {
				if id == 0 && i%7 == 0 {
					invalidateGeminiConfigCaches()
				}
				_ = fetchProjectsFromGeminiConfig()
				_, _ = fetchSidecarProjectsInfo()
				_ = fetchSidecarProjectIDs()
				_ = fetchGeminiConfigVirtualProjectNames()
				_ = fetchAutoWorkspaceRootsFromGeminiConfig()
				_ = fetchAutoWorkspaceRootsFromWorkspaceStorage()
			}
		}(g)
	}
	wg.Wait()
}
