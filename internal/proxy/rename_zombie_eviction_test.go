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
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestIssue207_RenameInDualDesktopAndCLIDirsDoesNotEvictConversation(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	desktopRoot := filepath.Join(home, ".gemini", "antigravity")
	cliRoot := filepath.Join(home, ".gemini", "antigravity-cli")

	// Both Desktop and CLI conversations/ directories exist; Desktop comes first in default
	// candidate order when activeDataDir is unset (e.g. MGY_DAEMON_DIR / manual port), while
	// all live agy sessions actually store their .db files under ~/.gemini/antigravity-cli.
	for _, dir := range []string{
		filepath.Join(desktopRoot, "conversations"),
		filepath.Join(desktopRoot, "annotations"),
		filepath.Join(cliRoot, "conversations"),
		filepath.Join(cliRoot, "annotations"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	const (
		convKeep   = "11111111-aaaa-4bbb-8ccc-000000000207"
		convRename = "22222222-aaaa-4bbb-8ccc-000000000207"
	)
	for _, id := range []string{convKeep, convRename} {
		if err := os.WriteFile(filepath.Join(cliRoot, "conversations", id+".db"), []byte("sqlite"), 0o644); err != nil {
			t.Fatalf("write cli db %s: %v", id, err)
		}
		ClearExternallyEvictedCascade(id)
		invalidateAnnotationCache(id)
	}
	// Seed a stale orphan .pbtxt in Desktop dir (simulating pre-fix v1.3.8 sidecar residue)
	// to verify dual-dir read preference selects the CLI dir that owns the .db file.
	orphanDesktopAnn := filepath.Join(desktopRoot, "annotations", convRename+".pbtxt")
	if err := os.WriteFile(orphanDesktopAnn, []byte("title: \"Stale Orphan Title\"\n"), 0o600); err != nil {
		t.Fatalf("write stale orphan pbtxt: %v", err)
	}
	invalidateCachedDiskConvIDs("")
	t.Cleanup(func() {
		for _, id := range []string{convKeep, convRename} {
			ClearExternallyEvictedCascade(id)
			invalidateAnnotationCache(id)
			clearCascadeMutated(id)
		}
		invalidateCachedDiskConvIDs("")
	})

	oldTime := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			// Simulate agy remote-control serve returning the original summary without
			// immediately mutating summary/annotations.title in GetAllCascadeTrajectories.
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					convKeep: map[string]interface{}{
						"summary":          "Keep Conversation",
						"stepCount":        12,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": oldTime,
						"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": "file:///workspace/dnse-web"}},
					},
					convRename: map[string]interface{}{
						"summary":          "Original DNSE Title",
						"stepCount":        18,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": oldTime,
						"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": "file:///workspace/dnse-web"}},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})
	port, token := p.ActiveUpstream()

	fetchSummaries := func() map[string]map[string]interface{} {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GetAllCascadeTrajectories status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode summaries: %v", err)
		}
		return out.TrajectorySummaries
	}

	before := fetchSummaries()
	if len(before) != 2 {
		t.Fatalf("expected 2 conversations before rename, got %d (%v)", len(before), before)
	}

	// Rename convRename via UpdateConversationAnnotations (exact iOS payload).
	renameBody := fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"title":"Renamed DNSE Web Task"},"mergeAnnotations":true}`, convRename)
	renameReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", strings.NewReader(renameBody))
	renameReq.Header.Set("Content-Type", "application/json")
	renameRec := httptest.NewRecorder()
	p.ServeHTTP(renameRec, renameReq)
	if renameRec.Code != http.StatusOK {
		t.Fatalf("rename status=%d body=%s", renameRec.Code, renameRec.Body.String())
	}

	if IsExternallyEvictedCascade(convRename) {
		t.Fatalf("renamed conversation %s was falsely marked externally evicted", convRename)
	}

	// The new title must be written into the CLI data dir owning convRename.db, not Desktop dir.
	cliAnnPath := filepath.Join(cliRoot, "annotations", convRename+".pbtxt")
	cliBytes, err := os.ReadFile(cliAnnPath)
	if err != nil {
		t.Fatalf("expected annotation sidecar in CLI dir %s: %v", cliAnnPath, err)
	}
	if !strings.Contains(string(cliBytes), "Renamed DNSE Web Task") {
		t.Fatalf("expected CLI .pbtxt to contain renamed title, got %q", string(cliBytes))
	}

	// Subsequent list refresh must keep BOTH conversations and show the renamed title.
	after := fetchSummaries()
	if len(after) != 2 {
		t.Fatalf("expected 2 conversations after rename, got %d (keys=%v)", len(after), after)
	}
	renamedEntry, ok := after[convRename]
	if !ok {
		t.Fatalf("renamed conversation %s disappeared from GetAllCascadeTrajectories", convRename)
	}
	ann, _ := renamedEntry["annotations"].(map[string]interface{})
	if got, _ := ann["title"].(string); got != "Renamed DNSE Web Task" {
		t.Fatalf("expected renamed title %q, got %q (entry=%v)", "Renamed DNSE Web Task", got, renamedEntry)
	}

	// Snapshot zombie sweep must also keep both live CLI conversations.
	if _, evicted := p.sweepDeletedZombiesFromSnapshot(port, token); evicted {
		t.Fatalf("expected sweepDeletedZombiesFromSnapshot to keep all live CLI conversations")
	}
}

func TestIssue207_ForeignDataDirRenamePbtxtDoesNotTriggerZombieEviction(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	agDir := filepath.Join(home, ".gemini", "antigravity")
	convDir := filepath.Join(agDir, "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}

	const (
		foreignRenamedID = "33333333-aaaa-4bbb-8ccc-000000000207"
		brainZombieID    = "44444444-aaaa-4bbb-8ccc-000000000207"
	)
	// Simulate a genuine Desktop half-delete zombie (brain/<id> left behind).
	if err := os.MkdirAll(filepath.Join(agDir, "brain", brainZombieID, ".user_uploaded"), 0o755); err != nil {
		t.Fatalf("mkdir brain residue: %v", err)
	}
	ClearExternallyEvictedCascade(foreignRenamedID)
	ClearExternallyEvictedCascade(brainZombieID)
	invalidateCachedDiskConvIDs("")
	t.Cleanup(func() {
		ClearExternallyEvictedCascade(foreignRenamedID)
		ClearExternallyEvictedCascade(brainZombieID)
		invalidateAnnotationCache(foreignRenamedID)
		clearCascadeMutated(foreignRenamedID)
		invalidateCachedDiskConvIDs("")
	})

	oldTime := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					foreignRenamedID: map[string]interface{}{
						"summary":          "Foreign Server Session",
						"stepCount":        25,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": oldTime,
					},
					brainZombieID: map[string]interface{}{
						"summary":          "Half Deleted Desktop Zombie",
						"stepCount":        30,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": oldTime,
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	// Rename foreignRenamedID — mgy writes ~/.gemini/antigravity/annotations/<id>.pbtxt even
	// though upstream's real .db lives in an external/foreign data dir (matchedOnDisk == false).
	renameBody := fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"title":"Renamed Foreign Chat"},"mergeAnnotations":true}`, foreignRenamedID)
	renameRec := httptest.NewRecorder()
	renameReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", strings.NewReader(renameBody))
	renameReq.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(renameRec, renameReq)
	if renameRec.Code != http.StatusOK {
		t.Fatalf("rename status=%d body=%s", renameRec.Code, renameRec.Body.String())
	}

	// Verify annotations/<id>.pbtxt exists locally, yet does NOT trigger zombie self-eviction.
	if _, err := os.Stat(filepath.Join(agDir, "annotations", foreignRenamedID+".pbtxt")); err != nil {
		t.Fatalf("expected annotations .pbtxt written after 200 OK: %v", err)
	}

	listRec := httptest.NewRecorder()
	listReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	listReq.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var out struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode list: %v", err)
	}

	entry, kept := out.TrajectorySummaries[foreignRenamedID]
	if !kept {
		t.Fatalf("foreign-store conversation %s was self-evicted after writing annotations/<id>.pbtxt", foreignRenamedID)
	}
	ann, _ := entry["annotations"].(map[string]interface{})
	if got, _ := ann["title"].(string); got != "Renamed Foreign Chat" {
		t.Fatalf("expected renamed title %q, got %q", "Renamed Foreign Chat", got)
	}
	if _, zombieKept := out.TrajectorySummaries[brainZombieID]; zombieKept {
		t.Fatalf("genuine half-deleted zombie %s with brain/<id> residue must still be filtered", brainZombieID)
	}
}

func TestIssue207_UpdateConversationAnnotationsFailureDoesNotWriteOrphanPbtxt(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	agDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(filepath.Join(agDir, "conversations"), 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}

	const cid = "55555555-aaaa-4bbb-8ccc-000000000207"
	t.Cleanup(func() { invalidateAnnotationCache(cid) })

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"code":"internal","message":"upstream rejected"}`, http.StatusInternalServerError)
	})

	cases := []struct {
		name string
		body string
	}{
		{"title", fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"title":"Should Not Persist"},"mergeAnnotations":true}`, cid)},
		{"pinned", fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"pinned":true},"mergeAnnotations":true}`, cid)},
		{"archived", fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"archived":true},"mergeAnnotations":true}`, cid)},
		{"starred", fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"starred":true},"mergeAnnotations":true}`, cid)},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s: expected status 500, got %d body=%s", tc.name, rec.Code, rec.Body.String())
		}
		if _, err := os.Stat(filepath.Join(agDir, "annotations", cid+".pbtxt")); err == nil {
			t.Fatalf("%s: upstream 500 must NOT create orphan annotations/%s.pbtxt", tc.name, cid)
		}
	}

	// HandleArchiveCascade must also avoid writing .pbtxt on upstream failure.
	archRec := httptest.NewRecorder()
	archReq := httptest.NewRequest(http.MethodPost, "/gateway/cascade/archive", strings.NewReader(fmt.Sprintf(`{"cascadeId":%q,"archived":true}`, cid)))
	p.HandleArchiveCascade(archRec, archReq)
	if archRec.Code != http.StatusInternalServerError {
		t.Fatalf("HandleArchiveCascade: expected status 500, got %d body=%s", archRec.Code, archRec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(agDir, "annotations", cid+".pbtxt")); err == nil {
		t.Fatalf("HandleArchiveCascade upstream 500 must NOT create orphan annotations/%s.pbtxt", cid)
	}
}

func TestIssue207_MultiDirZombieFilterStillEvictsGenuineCLIZombie(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	desktopConv := filepath.Join(home, ".gemini", "antigravity", "conversations")
	cliConv := filepath.Join(home, ".gemini", "antigravity-cli", "conversations")
	for _, dir := range []string{desktopConv, cliConv} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	const (
		cliLiveID   = "66666666-aaaa-4bbb-8ccc-000000000207"
		cliZombieID = "77777777-aaaa-4bbb-8ccc-000000000207"
	)
	if err := os.WriteFile(filepath.Join(cliConv, cliLiveID+".db"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write cli live db: %v", err)
	}
	invalidateCachedDiskConvIDs("")
	t.Cleanup(func() { invalidateCachedDiskConvIDs("") })

	oldTime := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	summaries := map[string]map[string]interface{}{
		cliLiveID: {
			"stepCount":        10,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": oldTime,
		},
		cliZombieID: {
			"stepCount":        10,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": oldTime,
		},
	}

	p := &Proxy{}
	removed := p.filterDeletedZombieSummaries(summaries)
	if _, ok := summaries[cliLiveID]; !ok {
		t.Fatalf("live CLI session %s must be preserved across multi-dir zombie check", cliLiveID)
	}
	if _, ok := summaries[cliZombieID]; ok {
		t.Fatalf("genuinely deleted CLI zombie %s must still be evicted (removed=%v)", cliZombieID, removed)
	}
}

func TestIssue207_PreserveRicherStreamFieldsKeepsPatchedTitleOnLaggingGAT(t *testing.T) {
	tMod := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	existingPatched := json.RawMessage(fmt.Sprintf(
		`{"summary":"Original Auto Title","stepCount":7,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"title":"Renamed Mobile Title"}}`,
		tMod,
	))
	laggingGAT := json.RawMessage(fmt.Sprintf(
		`{"summary":"Original Auto Title","stepCount":7,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`,
		tMod,
	))

	merged := preserveRicherStreamFields(laggingGAT, existingPatched)
	var out map[string]interface{}
	if err := json.Unmarshal(merged, &out); err != nil {
		t.Fatalf("unmarshal merged: %v", err)
	}
	ann, _ := out["annotations"].(map[string]interface{})
	if got, _ := ann["title"].(string); got != "Renamed Mobile Title" {
		t.Fatalf("expected lagging GAT reconcile to preserve patched annotations.title, got %s", string(merged))
	}

	// Explicit new upstream title must still take precedence over existing patched title.
	upstreamNewerTitle := json.RawMessage(fmt.Sprintf(
		`{"summary":"Original Auto Title","stepCount":7,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q,"annotations":{"title":"Desktop Updated Title"}}`,
		tMod,
	))
	mergedNew := preserveRicherStreamFields(upstreamNewerTitle, existingPatched)
	var outNew map[string]interface{}
	if err := json.Unmarshal(mergedNew, &outNew); err != nil {
		t.Fatalf("unmarshal mergedNew: %v", err)
	}
	annNew, _ := outNew["annotations"].(map[string]interface{})
	if got, _ := annNew["title"].(string); got != "Desktop Updated Title" {
		t.Fatalf("expected explicit upstream annotations.title to override existing, got %s", string(mergedNew))
	}
}

func TestIssue207_LiveHubRenameDoesNotEmitRemovalOrRevertTitle(t *testing.T) {
	home := setupIsolatedProxyHome(t)
	cliRoot := filepath.Join(home, ".gemini", "antigravity-cli")
	desktopRoot := filepath.Join(home, ".gemini", "antigravity")
	for _, dir := range []string{
		filepath.Join(desktopRoot, "conversations"),
		filepath.Join(cliRoot, "conversations"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	const cid = "88888888-aaaa-4bbb-8ccc-000000000207"
	if err := os.WriteFile(filepath.Join(cliRoot, "conversations", cid+".db"), []byte("sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
	ClearExternallyEvictedCascade(cid)
	invalidateCachedDiskConvIDs("")
	t.Cleanup(func() {
		ClearExternallyEvictedCascade(cid)
		invalidateAnnotationCache(cid)
		clearCascadeMutated(cid)
		invalidateCachedDiskConvIDs("")
	})

	oldTime := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339Nano)
	rawEntry := fmt.Sprintf(`{"summary":"Original Hub Title","stepCount":9,"status":"CASCADE_RUN_STATUS_IDLE","lastModifiedTime":%q}`, oldTime)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + cid + `":` + rawEntry + `}}`))
		case strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations"):
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: upstream.Client(),
		activePort:   port,
		activeToken:  "tok",
	}

	_, hubCancel := context.WithCancel(context.Background())
	t.Cleanup(hubCancel)
	p.summariesHub.mu.Lock()
	p.summariesHub.port = port
	p.summariesHub.ready = true
	p.summariesHub.live = true
	p.summariesHub.keepAlive = true
	p.summariesHub.cancel = hubCancel
	p.summariesHub.entriesByBackend = map[string]map[string]json.RawMessage{
		backendTypeLocal: {cid: json.RawMessage(rawEntry)},
	}
	p.summariesHub.rebuildMergedEntriesLocked()
	p.summariesHub.mu.Unlock()

	renameBody := fmt.Sprintf(`{"cascadeIds":[%q],"annotations":{"title":"New Hub Title"},"mergeAnnotations":true}`, cid)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations", strings.NewReader(renameBody))
	req.Header.Set("Content-Type", "application/json")
	p.handleUpdateConversationAnnotations(rec, req, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}), "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Reconcile via fetchAllTrajectoriesComplete (triggered immediately because MarkCascadeMutated is set).
	entries, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesComplete failed: %v", err)
	}
	gotRaw, ok := entries[cid]
	if !ok {
		t.Fatalf("expected %s retained in summariesHub after rename + GAT reconcile", cid)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(gotRaw, &m); err != nil {
		t.Fatalf("unmarshal hub entry: %v", err)
	}
	ann, _ := m["annotations"].(map[string]interface{})
	if gotTitle, _ := ann["title"].(string); gotTitle != "New Hub Title" {
		t.Fatalf("expected hub entry to preserve patched title %q, got %s", "New Hub Title", string(gotRaw))
	}
}
