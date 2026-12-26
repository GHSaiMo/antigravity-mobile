package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestArchivedProjectHidesConversationsFromActiveListAndSummary(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))

	sharedDir := filepath.Join(tmpHome, "shared-repo")
	activeDir := filepath.Join(tmpHome, "active-repo")
	for _, d := range []string{sharedDir, activeDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sharedURI := "file://" + filepath.ToSlash(sharedDir)
	activeURI := "file://" + filepath.ToSlash(activeDir)

	projArchived := false

	rawSummaries := map[string]interface{}{
		"conv-active-1": map[string]interface{}{
			"summary":          "Active Project Chat",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        3,
			"lastModifiedTime": "2026-12-26T10:00:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": activeURI}},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-active",
			},
			"annotations": map[string]interface{}{"title": "Active Project Chat"},
		},
		"conv-proj-arch-1": map[string]interface{}{
			"summary":          "Chat Inside Archived Project",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        4,
			"lastModifiedTime": "2026-12-26T10:05:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": sharedURI}},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-archived",
			},
			"annotations": map[string]interface{}{"title": "Chat Inside Archived Project"},
		},
		"conv-proj-arch-sideq": map[string]interface{}{
			"summary":          "Side Question Under Archived Project",
			"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"isSideQuestion":   true,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        2,
			"lastModifiedTime": "2026-12-26T10:06:00Z",
			"trajectoryMetadata": map[string]interface{}{
				"parentConversationId": "conv-proj-arch-1",
			},
			"annotations": map[string]interface{}{"title": "Side Question Under Archived Project"},
		},
		"conv-proj-arch-indiv": map[string]interface{}{
			"summary":          "Individually Archived Chat",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        2,
			"lastModifiedTime": "2026-12-26T09:00:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": sharedURI}},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-archived",
			},
			"annotations": map[string]interface{}{
				"title":    "Individually Archived Chat",
				"archived": true,
			},
		},
		"conv-moved-out": map[string]interface{}{
			"summary":          "Moved Outside Archived Project",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        3,
			"lastModifiedTime": "2026-12-26T10:07:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": sharedURI}},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-archived",
			},
			"annotations": map[string]interface{}{
				"title":     "Moved Outside Archived Project",
				"projectId": "outside-of-project",
			},
		},
		"conv-shared-active": map[string]interface{}{
			"summary":          "Active Project On Same Folder",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        3,
			"lastModifiedTime": "2026-12-26T10:08:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": sharedURI}},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-shared-active",
			},
			"annotations": map[string]interface{}{"title": "Active Project On Same Folder"},
		},
		"conv-shared-uri-unassigned": map[string]interface{}{
			"summary":          "Unassigned Shared Folder Chat",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        2,
			"lastModifiedTime": "2026-12-26T10:09:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": sharedURI}},
			"annotations":      map[string]interface{}{"title": "Unassigned Shared Folder Chat"},
		},
	}

	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			b, _ := json.Marshal(map[string]interface{}{"trajectorySummaries": rawSummaries})
			_, _ = w.Write(b)
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			_, _ = w.Write([]byte(`{"projectIds":["proj-archived","proj-shared-active","proj-active"]}`))
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			b, _ := json.Marshal(map[string]interface{}{
				"projects": []map[string]interface{}{
					{
						"id":       "proj-archived",
						"name":     "Archived Shared Project",
						"archived": projArchived,
						"projectResources": map[string]interface{}{
							"resources": []map[string]interface{}{{"folderUri": sharedURI}},
						},
					},
					{
						"id":       "proj-shared-active",
						"name":     "Active Shared Project",
						"archived": false,
						"projectResources": map[string]interface{}{
							"resources": []map[string]interface{}{{"folderUri": sharedURI}},
						},
					},
					{
						"id":       "proj-active",
						"name":     "Active Project",
						"archived": false,
						"projectResources": map[string]interface{}{
							"resources": []map[string]interface{}{{"folderUri": activeURI}},
						},
					},
				},
			})
			_, _ = w.Write(b)
		case strings.HasSuffix(r.URL.Path, "/SetProjectArchived"):
			var req map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if v, ok := req["archived"].(bool); ok {
				projArchived = v
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	fetchActiveList := func() (map[string]map[string]interface{}, int) {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("X-Exclude-Archived", "1")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GetAllCascadeTrajectories(excludeArchived=1) status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
			ArchivedCount       int                               `json:"archivedCount"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal active list: %v", err)
		}
		return out.TrajectorySummaries, out.ArchivedCount
	}

	// Warm /gateway/projects first so ReadProjects / cachedProjectsList are populated.
	recPrj := httptest.NewRecorder()
	p.ServeHTTP(recPrj, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if recPrj.Code != http.StatusOK {
		t.Fatalf("GET /gateway/projects = %d", recPrj.Code)
	}

	// 1. Before archiving proj-archived: conv-proj-arch-1 & sideq are visible; archivedCount == 1.
	beforeList, beforeArchCnt := fetchActiveList()
	if beforeArchCnt != 1 {
		t.Fatalf("before archive: archivedCount = %d, want 1", beforeArchCnt)
	}
	for _, want := range []string{"conv-active-1", "conv-proj-arch-1", "conv-proj-arch-sideq", "conv-moved-out", "conv-shared-active", "conv-shared-uri-unassigned"} {
		if _, ok := beforeList[want]; !ok {
			t.Fatalf("before archive: expected %s in active list, got keys=%v", want, keysOf(beforeList))
		}
	}

	// 2. Archive proj-archived via POST /gateway/projects/archive.
	recArch := httptest.NewRecorder()
	p.ServeHTTP(recArch, httptest.NewRequest(http.MethodPost, "/gateway/projects/archive", bytes.NewBufferString(`{"id":"proj-archived","archived":true}`)))
	if recArch.Code != http.StatusOK {
		t.Fatalf("POST /gateway/projects/archive = %d: %s", recArch.Code, recArch.Body.String())
	}

	// Re-warm active/archived projects list as clients do.
	recPrj2 := httptest.NewRecorder()
	p.ServeHTTP(recPrj2, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if recPrj2.Code != http.StatusOK {
		t.Fatalf("GET /gateway/projects after archive = %d", recPrj2.Code)
	}

	// 3. Active list (both cold & cached hit) must exclude conv-proj-arch-1 and its side-question,
	//    must NOT inflate archivedCount, and must keep moved-out + shared-folder active sessions!
	for attempt := 1; attempt <= 2; attempt++ {
		afterList, afterArchCnt := fetchActiveList()
		if afterArchCnt != 1 {
			t.Fatalf("attempt %d: archivedCount = %d, want 1 (must not count archived-project chats)", attempt, afterArchCnt)
		}
		if _, leaked := afterList["conv-proj-arch-1"]; leaked {
			t.Fatalf("attempt %d: archived project conversation conv-proj-arch-1 leaked into active list", attempt)
		}
		if _, leaked := afterList["conv-proj-arch-sideq"]; leaked {
			t.Fatalf("attempt %d: archived project side-question conv-proj-arch-sideq leaked into active list", attempt)
		}
		if _, leaked := afterList["conv-proj-arch-indiv"]; leaked {
			t.Fatalf("attempt %d: individually archived conv-proj-arch-indiv leaked into active list", attempt)
		}
		for _, want := range []string{"conv-active-1", "conv-moved-out", "conv-shared-active", "conv-shared-uri-unassigned"} {
			if _, ok := afterList[want]; !ok {
				t.Fatalf("attempt %d: expected %s to remain visible, got keys=%v", attempt, want, keysOf(afterList))
			}
		}
	}

	// 4. Widget-lite payload must also exclude archived-project conversations.
	wReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	wReq.Header.Set("X-Widget-Lite", "1")
	wRec := httptest.NewRecorder()
	p.ServeHTTP(wRec, wReq)
	if wRec.Code != http.StatusOK {
		t.Fatalf("widget-lite status=%d", wRec.Code)
	}
	var wOut struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(wRec.Body.Bytes(), &wOut); err != nil {
		t.Fatalf("unmarshal widget-lite: %v", err)
	}
	if _, leaked := wOut.TrajectorySummaries["conv-proj-arch-1"]; leaked {
		t.Fatalf("widget-lite leaked archived project conversation conv-proj-arch-1")
	}
	if _, ok := wOut.TrajectorySummaries["conv-active-1"]; !ok {
		t.Fatalf("widget-lite missing conv-active-1")
	}

	// 5. /gateway/conversations/archived must contain ONLY individually archived chats (not conv-proj-arch-1).
	archReq := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=50&offset=0", nil)
	archRec := httptest.NewRecorder()
	p.ServeHTTP(archRec, archReq)
	if archRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/conversations/archived = %d: %s", archRec.Code, archRec.Body.String())
	}
	var archPage struct {
		OrderedIDs []string `json:"orderedIds"`
		Total      int      `json:"total"`
	}
	if err := json.Unmarshal(archRec.Body.Bytes(), &archPage); err != nil {
		t.Fatalf("unmarshal archived page: %v", err)
	}
	if archPage.Total != 1 || len(archPage.OrderedIDs) != 1 || archPage.OrderedIDs[0] != "conv-proj-arch-indiv" {
		t.Fatalf("archived page = %+v, want only [conv-proj-arch-indiv]", archPage)
	}

	// 6. Full list (excludeArchived=false) + wantActiveSplit: marks projectArchived=true on fullPerID,
	//    excludes it from activePerID, and skips it in classifyPrewarmCandidate.
	port, token := p.ActiveUpstream()
	entries, idx, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), port, token, 0)
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesEntriesMaxAge: %v", err)
	}
	_, fullPerID, activePerID, splitArchCnt, err := p.enrichRawTrajectoriesEntries(
		context.Background(), entries, nil, idx, port, token, true, false, false, false, "", true,
	)
	if err != nil {
		t.Fatalf("enrichRawTrajectoriesEntries split: %v", err)
	}
	if splitArchCnt != 1 {
		t.Fatalf("splitArchCnt = %d, want 1", splitArchCnt)
	}
	rawArchProj, hasFull := fullPerID["conv-proj-arch-1"]
	if !hasFull {
		t.Fatalf("fullPerID missing conv-proj-arch-1 when excludeArchived=false")
	}
	var fullEntry map[string]interface{}
	_ = json.Unmarshal(rawArchProj, &fullEntry)
	if fullEntry["projectArchived"] != true {
		t.Fatalf("expected projectArchived=true on fullPerID entry, got %+v", fullEntry)
	}
	if ann, _ := fullEntry["annotations"].(map[string]interface{}); ann != nil && ann["archived"] == true {
		t.Fatalf("must not mutate annotations.archived=true for archived-project conversation: %+v", ann)
	}
	if _, leaked := activePerID["conv-proj-arch-1"]; leaked {
		t.Fatalf("activePerID leaked conv-proj-arch-1")
	}
	if _, leaked := activePerID["conv-proj-arch-sideq"]; leaked {
		t.Fatalf("activePerID leaked conv-proj-arch-sideq")
	}
	if _, eligible := classifyPrewarmCandidate("conv-proj-arch-1", rawArchProj); eligible {
		t.Fatalf("classifyPrewarmCandidate must skip projectArchived=true conversation")
	}

	// 7. computeGatewaySummary must exclude conv-proj-arch-1 from TotalActive.
	gwSummary := p.computeGatewaySummary(context.Background(), true)
	if gwSummary == nil {
		t.Fatalf("computeGatewaySummary returned nil")
	}
	// Active non-sideq, non-archived, non-archived-project conversations:
	// conv-active-1, conv-moved-out, conv-shared-active, conv-shared-uri-unassigned => 4
	if gwSummary.TotalActive != 4 {
		t.Fatalf("computeGatewaySummary.TotalActive = %d, want 4", gwSummary.TotalActive)
	}

	// 8. Unarchive proj-archived -> conv-proj-arch-1 & sideq immediately reappear, while conv-proj-arch-indiv stays archived.
	recUnarch := httptest.NewRecorder()
	p.ServeHTTP(recUnarch, httptest.NewRequest(http.MethodPost, "/gateway/projects/archive", bytes.NewBufferString(`{"id":"proj-archived","archived":false}`)))
	if recUnarch.Code != http.StatusOK {
		t.Fatalf("POST unarchive = %d: %s", recUnarch.Code, recUnarch.Body.String())
	}
	restoredList, restoredArchCnt := fetchActiveList()
	if restoredArchCnt != 1 {
		t.Fatalf("after unarchive: archivedCount = %d, want 1", restoredArchCnt)
	}
	if _, ok := restoredList["conv-proj-arch-1"]; !ok {
		t.Fatalf("after unarchive: conv-proj-arch-1 should be restored, got keys=%v", keysOf(restoredList))
	}
	if _, ok := restoredList["conv-proj-arch-sideq"]; !ok {
		t.Fatalf("after unarchive: conv-proj-arch-sideq should be restored, got keys=%v", keysOf(restoredList))
	}
	if _, leaked := restoredList["conv-proj-arch-indiv"]; leaked {
		t.Fatalf("after unarchive: individually archived conv-proj-arch-indiv must remain archived")
	}
}

func TestArchivedProjectDesktopDiskMutationInvalidatesCaches(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	projDir := filepath.Join(tmpHome, ".gemini", "config", "projects")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	repoDir := filepath.Join(tmpHome, "disk-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	repoURI := "file://" + filepath.ToSlash(repoDir)
	projJSONPath := filepath.Join(projDir, "proj-disk.json")

	writeProjJSON := func(archived bool, modTime time.Time) {
		b, _ := json.Marshal(map[string]interface{}{
			"id":       "proj-disk",
			"name":     "Disk Repo",
			"archived": archived,
			"projectResources": map[string]interface{}{
				"resources": []map[string]interface{}{{"folderUri": repoURI}},
			},
		})
		if err := os.WriteFile(projJSONPath, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(projJSONPath, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}

	t0 := time.Now().Add(-5 * time.Second)
	writeProjJSON(false, t0)
	invalidateGeminiConfigCaches()

	rawSummaries := map[string]interface{}{
		"conv-disk-1": map[string]interface{}{
			"summary":          "Disk Project Chat",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        3,
			"lastModifiedTime": "2026-12-26T11:00:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": repoURI}},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-disk",
			},
			"annotations": map[string]interface{}{"title": "Disk Project Chat"},
		},
	}

	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			b, _ := json.Marshal(map[string]interface{}{"trajectorySummaries": rawSummaries})
			_, _ = w.Write(b)
		case strings.HasSuffix(r.URL.Path, "/SetProjectArchived"):
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	fetchActive := func() map[string]map[string]interface{} {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("X-Exclude-Archived", "1")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return out.TrajectorySummaries
	}

	// 1. Warm GET /gateway/projects AND active list caches while proj-disk is active.
	recPrj := httptest.NewRecorder()
	p.ServeHTTP(recPrj, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if recPrj.Code != http.StatusOK {
		t.Fatalf("GET /gateway/projects = %d", recPrj.Code)
	}
	if list := fetchActive(); list["conv-disk-1"] == nil {
		t.Fatalf("expected conv-disk-1 active initially")
	}

	// 2. Simulate Antigravity Desktop archiving proj-disk directly on disk (and deleting the local folder),
	//    WITHOUT going through POST /gateway/projects/archive.
	if err := os.RemoveAll(repoDir); err != nil {
		t.Fatal(err)
	}
	t1 := time.Now().Add(2 * time.Second)
	writeProjJSON(true, t1)

	// Immediately calling GetAllCascadeTrajectories must bust enrichedListCache + perIDCache and hide conv-disk-1.
	if list := fetchActive(); list["conv-disk-1"] != nil {
		t.Fatalf("desktop disk archive did not hide conv-disk-1 from cached active list")
	}
	gwSummary := p.computeGatewaySummary(context.Background(), true)
	if gwSummary == nil {
		t.Fatalf("computeGatewaySummary returned nil")
	}
	if gwSummary.TotalActive != 0 {
		t.Fatalf("computeGatewaySummary.TotalActive = %d, want 0 after disk archive", gwSummary.TotalActive)
	}

	// 3. Simulate Desktop Web calling upstream SetProjectArchived(archived=false) through /api RPC proxy.
	//    Even before disk json updates, direct RPC interception must restore conv-disk-1 immediately.
	t2 := time.Now().Add(4 * time.Second)
	writeProjJSON(false, t2)
	rpcReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SetProjectArchived", bytes.NewBufferString(`{"id":"proj-disk","archived":false}`))
	rpcRec := httptest.NewRecorder()
	p.ServeHTTP(rpcRec, rpcReq)
	if rpcRec.Code != http.StatusOK {
		t.Fatalf("RPC SetProjectArchived status=%d body=%s", rpcRec.Code, rpcRec.Body.String())
	}
	if list := fetchActive(); list["conv-disk-1"] == nil {
		t.Fatalf("expected conv-disk-1 restored after SetProjectArchived(false) RPC")
	}
}

func TestArchivedProjectSharedFolderStaleReadProjectsKeepsUnassignedActive(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	sharedDir := filepath.Join(tmpHome, "shared-repo")
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sharedURI := "file://" + filepath.ToSlash(sharedDir)

	projArchived := false
	rawSummaries := map[string]interface{}{
		"conv-unassigned": map[string]interface{}{
			"summary":          "Unassigned Shared Folder Chat",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        3,
			"lastModifiedTime": "2026-12-26T10:00:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": sharedURI}},
			"annotations":      map[string]interface{}{"title": "Unassigned Shared Folder Chat"},
		},
	}

	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			b, _ := json.Marshal(map[string]interface{}{"trajectorySummaries": rawSummaries})
			_, _ = w.Write(b)
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			b, _ := json.Marshal(map[string]interface{}{
				"projects": []map[string]interface{}{
					{
						"id":       "proj-archived",
						"name":     "Archived Shared Project",
						"archived": projArchived,
						"projectResources": map[string]interface{}{
							"resources": []map[string]interface{}{{"folderUri": sharedURI}},
						},
					},
					{
						"id":       "proj-shared-active",
						"name":     "Active Shared Project",
						"archived": false,
						"projectResources": map[string]interface{}{
							"resources": []map[string]interface{}{{"folderUri": sharedURI}},
						},
					},
				},
			})
			_, _ = w.Write(b)
		case strings.HasSuffix(r.URL.Path, "/SetProjectArchived"):
			projArchived = true
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	// Populate p.lastReadProjectsResp while both projects are active.
	rpRec := httptest.NewRecorder()
	p.ServeHTTP(rpRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/ReadProjects", strings.NewReader(`{}`)))
	if rpRec.Code != http.StatusOK {
		t.Fatalf("ReadProjects status=%d", rpRec.Code)
	}

	// Archive proj-archived without refreshing ReadProjects; BuildWorkspaceResolver must consult
	// authoritative archivedProjectIDs so proj-shared-active wins sharedURI immediately.
	archRec := httptest.NewRecorder()
	p.ServeHTTP(archRec, httptest.NewRequest(http.MethodPost, "/gateway/projects/archive", bytes.NewBufferString(`{"id":"proj-archived","archived":true}`)))
	if archRec.Code != http.StatusOK {
		t.Fatalf("archive status=%d", archRec.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req.Header.Set("X-Exclude-Archived", "1")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	var out struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, ok := out.TrajectorySummaries["conv-unassigned"]; !ok {
		t.Fatalf("conv-unassigned wrongly hidden when active proj-shared-active shares folderUri")
	}
}

func TestArchivedProjectDeletedFolderUnassignedConversationHidden(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	projDir := filepath.Join(tmpHome, ".gemini", "config", "projects")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	deletedURI := "file://" + filepath.ToSlash(filepath.Join(tmpHome, "deleted-repo"))
	b, _ := json.Marshal(map[string]interface{}{
		"id":       "proj-deleted",
		"name":     "Deleted Archived Repo",
		"archived": true,
		"projectResources": map[string]interface{}{
			"resources": []map[string]interface{}{{"folderUri": deletedURI}},
		},
	})
	if err := os.WriteFile(filepath.Join(projDir, "proj-deleted.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	invalidateGeminiConfigCaches()

	rawSummaries := map[string]interface{}{
		"conv-legacy-unassigned": map[string]interface{}{
			"summary":          "Legacy Chat In Deleted Archived Project",
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"stepCount":        3,
			"lastModifiedTime": "2026-12-26T10:00:00Z",
			"workspaces":       []map[string]interface{}{{"workspaceFolderAbsoluteUri": deletedURI}},
			"annotations":      map[string]interface{}{"title": "Legacy Chat In Deleted Archived Project"},
		},
	}

	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			out, _ := json.Marshal(map[string]interface{}{"trajectorySummaries": rawSummaries})
			_, _ = w.Write(out)
			return
		}
		http.NotFound(w, r)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	req.Header.Set("X-Exclude-Archived", "1")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	var out struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, leaked := out.TrajectorySummaries["conv-legacy-unassigned"]; leaked {
		t.Fatalf("conv-legacy-unassigned leaked from deleted-folder archived project")
	}
	if gwSum := p.computeGatewaySummary(context.Background(), true); gwSum == nil || gwSum.TotalActive != 0 {
		t.Fatalf("computeGatewaySummary = %+v, want TotalActive=0", gwSum)
	}
}

func TestArchivedProjectSideQuestionOfIndividuallyArchivedParentHidden(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	projDir := filepath.Join(tmpHome, ".gemini", "config", "projects")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]interface{}{"id": "proj-arch", "name": "Arch", "archived": true})
	if err := os.WriteFile(filepath.Join(projDir, "proj-arch.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	invalidateGeminiConfigCaches()

	rawSummaries := map[string]interface{}{
		"conv-parent": map[string]interface{}{
			"summary":            "Indiv Archived Parent In Arch Project",
			"status":             "CASCADE_RUN_STATUS_IDLE",
			"stepCount":          4,
			"lastModifiedTime":   "2026-12-26T10:00:00Z",
			"trajectoryMetadata": map[string]interface{}{"projectId": "proj-arch"},
			"annotations":        map[string]interface{}{"title": "Parent", "archived": true},
		},
		"conv-sideq": map[string]interface{}{
			"summary":            "SideQ Of Indiv Archived Parent",
			"trajectoryType":     "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"isSideQuestion":     true,
			"status":             "CASCADE_RUN_STATUS_IDLE",
			"stepCount":          2,
			"lastModifiedTime":   "2026-12-26T10:01:00Z",
			"trajectoryMetadata": map[string]interface{}{"parentConversationId": "conv-parent"},
			"annotations":        map[string]interface{}{"title": "SideQ"},
		},
	}

	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			out, _ := json.Marshal(map[string]interface{}{"trajectorySummaries": rawSummaries})
			_, _ = w.Write(out)
			return
		}
		http.NotFound(w, r)
	})

	// Test both cold pass and warm perIDCache pass (busting only the outer response cache).
	for attempt := 1; attempt <= 2; attempt++ {
		if attempt == 2 {
			p.invalidateEnrichedListCache()
		}
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		req.Header.Set("X-Exclude-Archived", "1")
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		var out struct {
			TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
			ArchivedCount       int                               `json:"archivedCount"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("attempt %d unmarshal: %v", attempt, err)
		}
		if out.ArchivedCount != 1 {
			t.Fatalf("attempt %d archivedCount = %d, want 1", attempt, out.ArchivedCount)
		}
		if _, leaked := out.TrajectorySummaries["conv-sideq"]; leaked {
			t.Fatalf("attempt %d conv-sideq leaked when parent was individually archived inside archived project", attempt)
		}
	}
}

func TestArchivedProjectSweepExpiredPreservesProjectArchivedTTL(t *testing.T) {
	c := &enrichedListCache{}
	t0 := time.Now()
	c.putPerIDBatch([]*perIDEnrichedSummaryEntry{{
		key:               perIDEnrichedSummaryKey{id: "c1", variant: "api", port: 1},
		isProjectArchived: true,
		cachedAt:          t0,
	}})
	if removed := c.sweepExpired(t0.Add(20 * time.Second)); removed != 0 {
		t.Fatalf("sweepExpired prematurely evicted isProjectArchived entry at 20s (removed=%d)", removed)
	}
	if removed := c.sweepExpired(t0.Add(perIDEnrichedArchivedTTL + time.Second)); removed != 1 {
		t.Fatalf("sweepExpired should evict expired isProjectArchived entry after archived TTL (removed=%d)", removed)
	}
}

func TestArchivedProjectCoarseMtimeDiskMutationBeatsStaleCache(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	projDir := filepath.Join(tmpHome, ".gemini", "config", "projects")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	repoDir := filepath.Join(tmpHome, "coarse-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	repoURI := "file://" + filepath.ToSlash(repoDir)
	projFile := filepath.Join(projDir, "proj-coarse.json")

	writeProj := func(arch bool, mt time.Time) {
		b, _ := json.Marshal(map[string]interface{}{
			"id": "proj-coarse", "name": "Coarse", "archived": arch,
			"projectResources": map[string]interface{}{"resources": []map[string]interface{}{{"folderUri": repoURI}}},
		})
		if err := os.WriteFile(projFile, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(projFile, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	writeProj(false, time.Now().Add(-5*time.Second))
	invalidateGeminiConfigCaches()

	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/projects = %d", rec.Code)
	}
	p.projectsCacheMu.RLock()
	cachedAt := p.cachedProjectsAt
	p.projectsCacheMu.RUnlock()

	// Simulate coarse OS mtime lagging slightly behind cachedProjectsAt when Desktop writes archived=true.
	writeProj(true, cachedAt.Add(-2*time.Millisecond))

	archSet, _ := p.archivedProjectIDsAndSig()
	if !archSet["proj-coarse"] {
		t.Fatalf("stale cachedProjectsList overwrote newer disk archive despite changed disk fingerprint")
	}
}

func TestArchivedProjectDirectRPCInvalidatesTrajectoriesAndWakesEvents(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/SetProjectArchived") {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	})

	p.allTrajectories.mu.Lock()
	genBefore := p.allTrajectories.invalGen
	p.allTrajectories.mu.Unlock()
	listGenBefore := p.enrichedList.currentGen()

	rpcReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SetProjectArchived", bytes.NewBufferString(`{"id":"proj-rpc","archived":true}`))
	rpcRec := httptest.NewRecorder()
	p.ServeHTTP(rpcRec, rpcReq)
	if rpcRec.Code != http.StatusOK {
		t.Fatalf("RPC SetProjectArchived status=%d body=%s", rpcRec.Code, rpcRec.Body.String())
	}

	p.allTrajectories.mu.Lock()
	genAfter := p.allTrajectories.invalGen
	p.allTrajectories.mu.Unlock()
	if genAfter <= genBefore {
		t.Fatalf("handleSetProjectArchivedRPC did not invalidate allTrajectories (invalGen before=%d after=%d)", genBefore, genAfter)
	}
	if p.enrichedList.currentGen() <= listGenBefore {
		t.Fatalf("handleSetProjectArchivedRPC did not invalidate enrichedList cache")
	}
}

func keysOf(m map[string]map[string]interface{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
