package proxy

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func setupIsolatedProjectActivityEnv(t *testing.T) (tmpHome string, cfgRoot string, projCfgDir string, dataDir string) {
	t.Helper()
	tmpHome = t.TempDir()
	dataDir = filepath.Join(tmpHome, ".multigravity")
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("APPDATA", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	t.Setenv("MGY_INCLUDE_WORKSPACE_CACHE", "")
	invalidateGeminiConfigCaches()
	defaultProjectActivity.ResetForTest("")
	t.Cleanup(func() {
		invalidateGeminiConfigCaches()
		defaultProjectActivity.ResetForTest("")
	})

	cfgRoot = filepath.Join(tmpHome, ".gemini", "config")
	projCfgDir = filepath.Join(cfgRoot, "projects")
	if err := os.MkdirAll(projCfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return tmpHome, cfgRoot, projCfgDir, dataDir
}

func writeTestProjectConfig(t *testing.T, projCfgDir, id, name, folderPath string, modTime time.Time) string {
	t.Helper()
	if err := os.MkdirAll(folderPath, 0o755); err != nil {
		t.Fatal(err)
	}
	uri := filePathToURI(folderPath)
	raw := fmt.Sprintf(`{"id":%q,"name":%q,"projectResources":{"resources":[{"folderUri":%q}]}}`, id, name, uri)
	fp := filepath.Join(projCfgDir, id+".json")
	if err := os.WriteFile(fp, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(fp, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	return uri
}

func TestProjectActivity_PersistsAcrossDeletionAndRestart(t *testing.T) {
	tmpHome, _, projCfgDir, dataDir := setupIsolatedProjectActivityEnv(t)

	const (
		activeID    = "11111111-1111-4111-8111-111111111111"
		deletedID   = "22222222-2222-4222-8222-222222222222"
		neverUsedID = "33333333-3333-4333-8333-333333333333"
	)

	activeURI := writeTestProjectConfig(t, projCfgDir, activeID, "ActiveNow", filepath.Join(tmpHome, "active"), time.Date(2026, 9, 24, 10, 0, 0, 0, time.UTC))
	deletedURI := writeTestProjectConfig(t, projCfgDir, deletedID, "OldUsed", filepath.Join(tmpHome, "old-used"), time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC))
	_ = writeTestProjectConfig(t, projCfgDir, neverUsedID, "NewUnused", filepath.Join(tmpHome, "new-unused"), time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))

	var deletedPhase atomic.Bool
	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			if deletedPhase.Load() {
				_, _ = w.Write([]byte(fmt.Sprintf(`{
					"trajectorySummaries": {
						"conv-active": {
							"lastModifiedTime": "2026-12-07T12:00:00Z",
							"trajectoryMetadata": {"projectId": %q, "workspaceUris": [%q]}
						}
					}
				}`, activeID, activeURI)))
				return
			}
			_, _ = w.Write([]byte(fmt.Sprintf(`{
				"trajectorySummaries": {
					"conv-active": {
						"lastModifiedTime": "2026-12-07T12:00:00Z",
						"trajectoryMetadata": {"projectId": %q, "workspaceUris": [%q]}
					},
					"conv-soon-deleted": {
						"lastModifiedTime": "2026-12-07T10:00:00Z",
						"trajectoryMetadata": {"projectId": %q, "workspaceUris": [%q]}
					}
				}
			}`, activeID, activeURI, deletedID, deletedURI)))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.activePort = port
	p.activeToken = "test-token"

	// Phase 1: Both ActiveNow and OldUsed have live sessions.
	initial, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects phase 1 failed: %v", err)
	}
	if len(initial) != 3 || initial[0].ID != activeID || initial[1].ID != deletedID || initial[2].ID != neverUsedID {
		t.Fatalf("phase 1 unexpected order: %+v", initial)
	}

	// Flush to disk and simulate a full gateway restart (new Proxy + cleared RAM store).
	if err := defaultProjectActivity.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, projectActivityFilename)); err != nil {
		t.Fatalf("expected project_activity.json on disk: %v", err)
	}
	defaultProjectActivity.ResetForTest("")

	// Phase 2: All sessions in OldUsed have been deleted upstream.
	deletedPhase.Store(true)
	pRestarted := NewProxy(inspector.NewInspector(5 * time.Second))
	pRestarted.activePort = port
	pRestarted.activeToken = "test-token"

	afterDelete, err := pRestarted.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects phase 2 failed: %v", err)
	}
	if len(afterDelete) != 3 {
		t.Fatalf("expected 3 projects, got %d", len(afterDelete))
	}
	if afterDelete[0].ID != activeID || afterDelete[1].ID != deletedID || afterDelete[2].ID != neverUsedID {
		t.Fatalf("expected OldUsed to stay #2 after session deletion + restart, got [%s, %s, %s]",
			afterDelete[0].Name, afterDelete[1].Name, afterDelete[2].Name)
	}
	if afterDelete[1].SessionCount != 0 {
		t.Errorf("expected OldUsed SessionCount=0 after deletion, got %d", afterDelete[1].SessionCount)
	}
	wantRemembered := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	if afterDelete[1].LastActive == nil || !afterDelete[1].LastActive.Equal(wantRemembered) {
		t.Errorf("expected OldUsed LastActive=%v, got %v", wantRemembered, afterDelete[1].LastActive)
	}
}

func TestProjectActivity_RealSessionRanksAheadOfNewerConfigMtime(t *testing.T) {
	tmpHome, _, projCfgDir, _ := setupIsolatedProjectActivityEnv(t)

	const (
		realUsedID  = "44444444-4444-4444-8444-444444444444"
		neverUsedID = "55555555-5555-4555-8555-555555555555"
	)

	// RealUsed config was edited on Dec 06 (e.g. settings tweak), NeverUsed created on Dec 05.
	// RealUsed's remembered real session is from Nov 20 (older than both config mtimes).
	_ = writeTestProjectConfig(t, projCfgDir, realUsedID, "RealUsed", filepath.Join(tmpHome, "real-used"), time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC))
	_ = writeTestProjectConfig(t, projCfgDir, neverUsedID, "NeverUsed", filepath.Join(tmpHome, "never-used"), time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC))

	wantReal := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	defaultProjectActivity.RecordProject(realUsedID, nil, wantReal)

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects failed: %v", err)
	}
	if len(projects) != 2 {
		t.Fatalf("expected 2 projects, got %d", len(projects))
	}
	if projects[0].ID != realUsedID || projects[1].ID != neverUsedID {
		t.Fatalf("expected project with real session activity to outrank never-used project with newer config mtime, got [%s, %s]",
			projects[0].Name, projects[1].Name)
	}
	if projects[0].LastActive == nil || !projects[0].LastActive.Equal(wantReal) {
		t.Errorf("expected RealUsed LastActive=%v (real session time, not config mtime), got %v", wantReal, projects[0].LastActive)
	}
}

func TestProjectActivity_FiltersSubagentsAndSidecars(t *testing.T) {
	tmpHome, cfgRoot, projCfgDir, _ := setupIsolatedProjectActivityEnv(t)

	const (
		realID    = "66666666-6666-4666-8666-666666666666"
		sidecarID = "77777777-7777-4777-8777-777777777777"
		newerID   = "88888888-8888-4888-8888-888888888888"
	)

	realURI := writeTestProjectConfig(t, projCfgDir, realID, "RealRepo", filepath.Join(tmpHome, "real-repo"), time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC))
	_ = writeTestProjectConfig(t, projCfgDir, newerID, "NewerUnused", filepath.Join(tmpHome, "newer-unused"), time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))

	if err := os.WriteFile(filepath.Join(cfgRoot, "config.json"),
		[]byte(fmt.Sprintf(`{"sidecars":{"hourly-patrol":{"enabled":true,"projectId":%q}}}`, sidecarID)), 0o644); err != nil {
		t.Fatal(err)
	}

	rawDelta := map[string]json.RawMessage{
		"subagent-1": json.RawMessage(fmt.Sprintf(`{
			"lastModifiedTime": "2026-12-07T15:00:00Z",
			"trajectoryMetadata": {
				"projectId": %q,
				"workspaceUris": [%q],
				"parentConversationId": "parent-1",
				"nestingDepth": 1
			}
		}`, realID, realURI)),
		"sidecar-by-pid": json.RawMessage(fmt.Sprintf(`{
			"lastModifiedTime": "2026-12-07T16:00:00Z",
			"trajectoryMetadata": {
				"projectId": %q,
				"workspaceUris": [%q]
			}
		}`, sidecarID, realURI)),
		"sidecar-by-source": json.RawMessage(fmt.Sprintf(`{
			"lastModifiedTime": "2026-12-07T17:00:00Z",
			"trajectoryMetadata": {
				"workspaceUris": [%q],
				"sourceMetadata": {"sidecar": {"sidecarId": "hourly-patrol"}}
			}
		}`, realURI)),
	}

	if changed := defaultProjectActivity.RecordRawSummaries(rawDelta); changed {
		t.Fatalf("expected subagent and sidecar summaries to be ignored")
	}
	if ts, ok := defaultProjectActivity.Lookup(realID, realURI, true); ok {
		t.Fatalf("expected no activity recorded for RealRepo, got %v", ts)
	}

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects failed: %v", err)
	}
	if len(projects) != 2 || projects[0].ID != newerID || projects[1].ID != realID {
		t.Fatalf("expected NewerUnused ahead of untouched RealRepo, got [%s, %s]", projects[0].Name, projects[1].Name)
	}
}

func TestProjectActivity_ReactiveDeltaAndDeleteHookCapture(t *testing.T) {
	tmpHome, _, projCfgDir, _ := setupIsolatedProjectActivityEnv(t)

	const (
		usedID   = "99999999-9999-4999-8999-999999999999"
		unusedID = "aaaaaaaa-1111-4111-8111-aaaaaaaaaaaa"
	)

	usedURI := writeTestProjectConfig(t, projCfgDir, usedID, "DesktopUsed", filepath.Join(tmpHome, "desktop-used"), time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC))
	_ = writeTestProjectConfig(t, projCfgDir, unusedID, "NewerUnused", filepath.Join(tmpHome, "newer-unused"), time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/DeleteCascadeTrajectory") {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1234,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})
	t.Cleanup(func() { p.Shutdown() })

	// 1. Desktop creates a session and JetboxSubscribeToSummaries pushes a single delta.
	const cid = "12345678-1234-4123-8123-123456789abc"
	t.Cleanup(func() { RemoveDeletedCascadeTombstone(cid) })
	p.applyReactiveSummaryUpdates(port, "test-token", map[string]json.RawMessage{
		cid: json.RawMessage(fmt.Sprintf(`{
			"lastModifiedTime": "2026-12-07T14:30:00Z",
			"trajectoryMetadata": {"projectId": %q, "workspaceUris": [%q]}
		}`, usedID, usedURI)),
	}, true)

	// 2. Delete the conversation through the proxy before GetProjects() was ever called.
	delRec := httptest.NewRecorder()
	delReq := httptest.NewRequest(http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory",
		strings.NewReader(fmt.Sprintf(`{"cascadeId":%q}`, cid)))
	delReq.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteCascadeTrajectory returned %d: %s", delRec.Code, delRec.Body.String())
	}

	// 3. Even with 0 remaining conversations, DesktopUsed stays ranked #1.
	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects failed: %v", err)
	}
	if len(projects) != 2 || projects[0].ID != usedID || projects[1].ID != unusedID {
		t.Fatalf("expected DesktopUsed #1 after reactive delta + delete, got [%s, %s]", projects[0].Name, projects[1].Name)
	}
	wantTS := time.Date(2026, 12, 7, 14, 30, 0, 0, time.UTC)
	if projects[0].LastActive == nil || !projects[0].LastActive.Equal(wantTS) {
		t.Errorf("expected LastActive=%v, got %v", wantTS, projects[0].LastActive)
	}

	// 4. Also verify pre-delete fallback capture directly from p.allTrajectories.entries
	// (covers older Antigravity builds without JetboxSubscribeToSummaries).
	const cid2 = "22345678-1234-4123-8123-123456789abc"
	t.Cleanup(func() { RemoveDeletedCascadeTombstone(cid2) })
	p.allTrajectories.mu.Lock()
	p.allTrajectories.entries = map[string]json.RawMessage{
		cid2: json.RawMessage(fmt.Sprintf(`{
			"lastModifiedTime": "2026-12-07T16:45:00Z",
			"trajectoryMetadata": {"projectId": %q, "workspaceUris": [%q]}
		}`, usedID, usedURI)),
	}
	p.allTrajectories.mu.Unlock()

	delRec2 := httptest.NewRecorder()
	delReq2 := httptest.NewRequest(http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/DeleteCascadeTrajectory",
		strings.NewReader(fmt.Sprintf(`{"cascadeId":%q}`, cid2)))
	delReq2.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(delRec2, delReq2)
	if delRec2.Code != http.StatusOK {
		t.Fatalf("DeleteCascadeTrajectory #2 returned %d: %s", delRec2.Code, delRec2.Body.String())
	}
	wantTS2 := time.Date(2026, 12, 7, 16, 45, 0, 0, time.UTC)
	if gotTS, ok := defaultProjectActivity.Lookup(usedID, usedURI, true); !ok || !gotTS.Equal(wantTS2) {
		t.Errorf("expected delete hook to capture %v, got %v (ok=%v)", wantTS2, gotTS, ok)
	}
}

func TestProjectActivity_SiblingProjectsNoCrossBleed(t *testing.T) {
	tmpHome, _, projCfgDir, _ := setupIsolatedProjectActivityEnv(t)

	const (
		idA = "bbbbbbbb-1111-4111-8111-bbbbbbbbbbbb"
		idB = "bbbbbbbb-2222-4222-8222-bbbbbbbbbbbb"
	)

	sharedDir := filepath.Join(tmpHome, "shared-monorepo")
	_ = writeTestProjectConfig(t, projCfgDir, idA, "SiblingA", sharedDir, time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC))
	_ = writeTestProjectConfig(t, projCfgDir, idB, "SiblingB", sharedDir, time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC))

	wantB := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	defaultProjectActivity.RecordProject(idB, nil, wantB)

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects failed: %v", err)
	}
	if len(projects) != 2 || projects[0].ID != idB || projects[1].ID != idA {
		t.Fatalf("expected [SiblingB, SiblingA], got [%s, %s]", projects[0].Name, projects[1].Name)
	}
	if projects[0].LastActive == nil || !projects[0].LastActive.Equal(wantB) {
		t.Errorf("SiblingB LastActive=%v, want %v", projects[0].LastActive, wantB)
	}
	wantA := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	if projects[1].LastActive == nil || !projects[1].LastActive.Equal(wantA) {
		t.Errorf("SiblingA LastActive=%v, want untouched config mtime %v (must not bleed from SiblingB)", projects[1].LastActive, wantA)
	}
}

func TestProjectActivity_StartCascadeProxyHook(t *testing.T) {
	setupIsolatedProjectActivityEnv(t)

	const (
		okPID   = "cccccccc-1111-4111-8111-cccccccccccc"
		failPID = "cccccccc-2222-4222-8222-cccccccccccc"
	)

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		envCfg, _ := body["projectEnvConfig"].(map[string]interface{})
		if envCfg["projectId"] == failPID {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cascadeId":"new-cascade-1"}`))
	}))
	defer mockUpstream.Close()

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		PID:       1235,
		Port:      port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})
	t.Cleanup(func() { p.Shutdown() })

	// Failed StartCascade must NOT record activity.
	recFail := httptest.NewRecorder()
	reqFail := httptest.NewRequest(http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/StartCascade",
		strings.NewReader(fmt.Sprintf(`{"projectEnvConfig":{"projectId":%q}}`, failPID)))
	reqFail.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(recFail, reqFail)
	if recFail.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", recFail.Code)
	}
	if ts, ok := defaultProjectActivity.Lookup(failPID, "", false); ok {
		t.Fatalf("failed StartCascade must not record activity, got %v", ts)
	}

	// Successful StartCascade MUST record activity immediately.
	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost,
		"/api/exa.language_server_pb.LanguageServerService/StartCascade",
		strings.NewReader(fmt.Sprintf(`{"projectEnvConfig":{"projectId":%q}}`, okPID)))
	reqOK.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recOK.Code)
	}
	if ts, ok := defaultProjectActivity.Lookup(okPID, "", false); !ok || ts.IsZero() {
		t.Fatalf("expected StartCascade to record project activity for %s", okPID)
	}
}

func TestProjectActivity_PrunesToCapacity(t *testing.T) {
	_, _, _, dataDir := setupIsolatedProjectActivityEnv(t)

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	total := maxProjectActivityEntries + 25
	for i := 0; i < total; i++ {
		pid := fmt.Sprintf("proj-%04d", i)
		defaultProjectActivity.RecordProject(pid, nil, base.Add(time.Duration(i)*time.Minute))
	}
	if err := defaultProjectActivity.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dataDir, projectActivityFilename))
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	var snap projectActivityDiskSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if len(snap.ByProjectID) != maxProjectActivityEntries {
		t.Fatalf("expected pruned size %d, got %d", maxProjectActivityEntries, len(snap.ByProjectID))
	}
	// Oldest entry (proj-0000) should be evicted; newest entry should remain.
	if _, exists := snap.ByProjectID["proj-0000"]; exists {
		t.Errorf("expected oldest entry proj-0000 to be pruned")
	}
	newest := fmt.Sprintf("proj-%04d", total-1)
	if _, exists := snap.ByProjectID[newest]; !exists {
		t.Errorf("expected newest entry %s to remain", newest)
	}
}

func TestProjectActivity_DebouncedFlushIgnoresStalePath(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "data-a")
	dirB := filepath.Join(t.TempDir(), "data-b")
	pathA := filepath.Join(dirA, projectActivityFilename)
	pathB := filepath.Join(dirB, projectActivityFilename)

	store := newProjectActivityStore()
	store.ResetForTest(pathA)
	t.Cleanup(func() { store.ResetForTest("") })

	store.RecordProject("stale-proj-id", nil, time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC))
	// Simulate active path changing before the debounced flush runs.
	store.mu.Lock()
	store.customPath = pathB
	store.mu.Unlock()

	if err := store.flushIfPathMatches(pathA); err != nil {
		t.Fatalf("flushIfPathMatches returned error: %v", err)
	}
	if err := store.Flush(); err != nil {
		t.Fatalf("direct Flush after path switch returned error: %v", err)
	}
	if _, err := os.Stat(pathB); !os.IsNotExist(err) {
		t.Fatalf("stale debounced flush must not write into new path %s", pathB)
	}
	if _, err := os.Stat(pathA); !os.IsNotExist(err) {
		t.Fatalf("stale debounced flush must not write into old path %s after path switch", pathA)
	}
}

func TestSummaryEnrichment_DebouncedFlushIgnoresStalePath(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "data-a")
	dirB := filepath.Join(t.TempDir(), "data-b")
	pathA := filepath.Join(dirA, "summary_enrichment.json")
	pathB := filepath.Join(dirB, "summary_enrichment.json")

	store := newSummaryEnrichmentStore()
	store.ResetForTest(pathA)
	t.Cleanup(func() { store.ResetForTest("") })

	store.RecordFromDetails("stale-cid-1", 3, "2026-12-18T00:00:00Z", "CASCADE_RUN_STATUS_IDLE", TrajectoryDetails{
		HasError:     true,
		ErrorMessage: "boom",
	}, false)

	// Simulate active data dir switching before the 1.5s debounced timer or Shutdown() Flush runs.
	store.mu.Lock()
	store.customPath = pathB
	store.mu.Unlock()

	if err := store.flushIfPathMatches(pathA); err != nil {
		t.Fatalf("flushIfPathMatches returned error: %v", err)
	}
	if err := store.Flush(); err != nil {
		t.Fatalf("direct Flush after path switch returned error: %v", err)
	}
	if _, err := os.Stat(pathB); !os.IsNotExist(err) {
		t.Fatalf("stale summary enrichment flush must not write into new path %s", pathB)
	}
	if _, err := os.Stat(pathA); !os.IsNotExist(err) {
		t.Fatalf("stale summary enrichment flush must not resurrect old path %s after path switch", pathA)
	}
}

func TestTranslatorCaches_DebouncedFlushIgnoresStaleDataDir(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "data-a")
	dirB := filepath.Join(t.TempDir(), "data-b")
	t.Setenv("MULTIGRAVITY_DATA_DIR", dirA)

	var lt liveTextTranslatorState
	lt.mu.Lock()
	lt.putLocked("k1", "v1")
	oldLivePath := lt.cachePath
	lt.mu.Unlock()
	t.Cleanup(lt.stopTimers)

	var sd stepDetailTranslatorState
	sd.mu.Lock()
	sd.putLocked("s1", "sv1")
	oldStepPath := sd.cachePath
	sd.mu.Unlock()
	t.Cleanup(sd.stopTimers)

	// Switch active data dir before the debounced timer executes.
	t.Setenv("MULTIGRAVITY_DATA_DIR", dirB)

	lt.flushToDiskIfPathMatches(oldLivePath)
	lt.flushToDisk()
	sd.flushToDiskIfPathMatches(oldStepPath)
	sd.flushToDisk()

	for _, p := range []string{
		oldLivePath,
		filepath.Join(dirB, "live_text_translations.json"),
		oldStepPath,
		filepath.Join(dirB, "step_detail_translations.json"),
	} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("stale translator cache flush must not write %s", p)
		}
	}
}
