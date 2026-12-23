package proxy

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func testEncodeProtoVarint(v uint64) []byte {
	var out []byte
	for {
		b := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b |= 0x80
		}
		out = append(out, b)
		if v == 0 {
			break
		}
	}
	return out
}

func testEncodeProtoVarintField(fn, v uint64) []byte {
	return append(testEncodeProtoVarint((fn<<3)|0), testEncodeProtoVarint(v)...)
}

func testEncodeProtoBytesField(fn uint64, data []byte) []byte {
	out := testEncodeProtoVarint((fn << 3) | 2)
	out = append(out, testEncodeProtoVarint(uint64(len(data)))...)
	return append(out, data...)
}

func TestIsHiddenConversationMap_RulesAndSafeAllowlist(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		s      map[string]interface{}
		hidden bool
	}{
		{
			name:   "normal desktop conversation",
			id:     "conv-normal",
			s:      map[string]interface{}{"summary": "Hello", "trajectoryMetadata": map[string]interface{}{"interactionMode": "INTERACTION_MODE_INTERACTIVE"}},
			hidden: false,
		},
		{
			name: "scheduled task automation stays visible",
			id:   "conv-sched",
			s: map[string]interface{}{
				"summary": "Hourly Scan",
				"trajectoryMetadata": map[string]interface{}{
					"interactionMode": "INTERACTION_MODE_INTERACTIVE",
					"sourceMetadata": map[string]interface{}{
						"sidecar": map[string]interface{}{"sidecarId": "daily-digest"},
					},
				},
			},
			hidden: false,
		},
		{
			name: "interactive agy CLI session stays visible",
			id:   "conv-cli-interactive",
			s: map[string]interface{}{
				"summary": "Interactive CLI chat",
				"source":  "CORTEX_TRAJECTORY_SOURCE_CLI",
				"trajectoryMetadata": map[string]interface{}{
					"interactionMode": "INTERACTION_MODE_INTERACTIVE",
					"projectId":       "default-cli-project",
				},
			},
			hidden: false,
		},
		{
			name: "side question /btw stays visible",
			id:   "conv-btw",
			s: map[string]interface{}{
				"summary":        "Side Q",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
				"trajectoryMetadata": map[string]interface{}{
					"sourceMetadata": map[string]interface{}{"hideFromConversationList": true},
				},
			},
			hidden: false,
		},
		{
			name: "hideFromConversationList camelCase",
			id:   "conv-hide-camel",
			s: map[string]interface{}{
				"trajectoryMetadata": map[string]interface{}{
					"sourceMetadata": map[string]interface{}{"hideFromConversationList": true},
				},
			},
			hidden: true,
		},
		{
			name: "hide_from_conversation_list snake_case in payload",
			id:   "conv-hide-snake",
			s: map[string]interface{}{
				"trajectoryMetadata": map[string]interface{}{
					"sourceMetadata": map[string]interface{}{
						"payload": map[string]interface{}{"hide_from_conversation_list": true},
					},
				},
			},
			hidden: true,
		},
		{
			name: "cliInvocationMode PRINT",
			id:   "conv-cli-print",
			s: map[string]interface{}{
				"source": "CORTEX_TRAJECTORY_SOURCE_CLI",
				"trajectoryMetadata": map[string]interface{}{
					"sourceMetadata": map[string]interface{}{"cliInvocationMode": "CLI_INVOCATION_MODE_PRINT"},
				},
			},
			hidden: true,
		},
		{
			name: "cliInvocationMode STREAM_JSON numeric",
			id:   "conv-cli-stream",
			s: map[string]interface{}{
				"source": "CORTEX_TRAJECTORY_SOURCE_CLI",
				"trajectoryMetadata": map[string]interface{}{
					"sourceMetadata": map[string]interface{}{"cliInvocationMode": float64(2)},
				},
			},
			hidden: true,
		},
		{
			name: "CLI non-interactive mode",
			id:   "conv-cli-nonint",
			s: map[string]interface{}{
				"source": "CORTEX_TRAJECTORY_SOURCE_CLI",
				"trajectoryMetadata": map[string]interface{}{
					"interactionMode": "INTERACTION_MODE_NON_INTERACTIVE",
				},
			},
			hidden: true,
		},
		{
			name:   "subagent source",
			id:     "conv-sub-src",
			s:      map[string]interface{}{"source": "CORTEX_TRAJECTORY_SOURCE_SUBAGENT"},
			hidden: true,
		},
		{
			name: "tool-spawned child with distinct rootConversationId",
			id:   "conv-tool-child",
			s: map[string]interface{}{
				"trajectoryMetadata": map[string]interface{}{
					"rootConversationId": "parent-root",
					"sourceMetadata":     map[string]interface{}{"tool": map[string]interface{}{"title": "batch"}},
				},
			},
			hidden: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isHiddenConversationMap(tc.s, tc.id); got != tc.hidden {
				t.Fatalf("isHiddenConversationMap(%s) = %v, want %v", tc.name, got, tc.hidden)
			}
		})
	}
}

func TestGetAllCascadeTrajectories_FiltersOneShotCLIAndDefaultCLIProject(t *testing.T) {
	home := testutil.TempHome(t)
	desktopDir := filepath.Join(home, ".gemini", "antigravity")
	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	_ = os.MkdirAll(desktopDir, 0o755)
	_ = os.MkdirAll(cliDir, 0o755)

	// Reset shared caches so test is deterministic.
	hierarchyMu.Lock()
	clear(hierarchyCache)
	hierarchyDBStamp = ""
	clear(hierarchyDBStampByPath)
	hierarchyMu.Unlock()

	now := time.Now().UTC().Format(time.RFC3339)
	upstreamSummaries := map[string]interface{}{
		"11111111-1111-1111-1111-111111111111": map[string]interface{}{
			"summary":          "Regular Desktop Chat",
			"stepCount":        6,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"trajectoryMetadata": map[string]interface{}{
				"projectId":       "proj-real",
				"interactionMode": "INTERACTION_MODE_INTERACTIVE",
			},
		},
		"22222222-2222-2222-2222-222222222222": map[string]interface{}{
			"summary":          "Scheduled Sentinel Scan",
			"stepCount":        12,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"trajectoryMetadata": map[string]interface{}{
				"interactionMode": "INTERACTION_MODE_INTERACTIVE",
				"sourceMetadata": map[string]interface{}{
					"sidecar": map[string]interface{}{"sidecarId": "sentinel-hourly"},
				},
			},
		},
		"33333333-3333-3333-3333-333333333333": map[string]interface{}{
			"summary":          "One-shot CLI print task",
			"stepCount":        2,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "default-cli-project",
				"sourceMetadata": map[string]interface{}{
					"cliInvocationMode": "CLI_INVOCATION_MODE_PRINT",
				},
			},
		},
		"44444444-4444-4444-4444-444444444444": map[string]interface{}{
			"summary":          "agy -p without cliInvocationMode (Desktop default-cli-project)",
			"stepCount":        2,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "default-cli-project",
			},
		},
		"55555555-5555-5555-5555-555555555555": map[string]interface{}{
			"summary":          "Hidden workflow batch",
			"stepCount":        3,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-real",
				"sourceMetadata": map[string]interface{}{
					"hideFromConversationList": true,
				},
			},
		},
		"66666666-6666-6666-6666-666666666666": map[string]interface{}{
			"summary":          "CLI session explicitly moved to real project",
			"stepCount":        4,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
			"annotations": map[string]interface{}{
				"projectId": "proj-real",
			},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "default-cli-project",
			},
		},
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": upstreamSummaries})
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"projectIds": []string{"proj-real", "default-cli-project"}})
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"projects": []map[string]interface{}{
					{"id": "proj-real", "name": "Real Workspace"},
					{"id": "default-cli-project", "name": "CLI Project"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	})

	// 1. Desktop upstream: hides 3333 (PRINT), 4444 (default-cli-project), 5555 (hideFromConversationList);
	//    keeps 1111 (normal), 2222 (scheduled), 6666 (explicitly moved to real project).
	desktopProxy := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		IsCLI:      false,
		AppDataDir: desktopDir,
	}, handler)

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	desktopProxy.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("desktop GetAllCascadeTrajectories status=%d body=%s", rec.Code, rec.Body.String())
	}
	var deskResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &deskResp); err != nil {
		t.Fatalf("decode desktop resp: %v", err)
	}
	for _, wantKeep := range []string{
		"11111111-1111-1111-1111-111111111111",
		"22222222-2222-2222-2222-222222222222",
		"66666666-6666-6666-6666-666666666666",
	} {
		if _, ok := deskResp.TrajectorySummaries[wantKeep]; !ok {
			t.Errorf("desktop list unexpectedly hid %s", wantKeep)
		}
	}
	for _, wantHide := range []string{
		"33333333-3333-3333-3333-333333333333",
		"44444444-4444-4444-4444-444444444444",
		"55555555-5555-5555-5555-555555555555",
	} {
		if _, ok := deskResp.TrajectorySummaries[wantHide]; ok {
			t.Errorf("desktop list leaked hidden/one-shot CLI task %s", wantHide)
		}
	}

	// GatewaySummary must also report TotalActive == 3 (excluding hidden/one-shot CLI tasks).
	if gs := desktopProxy.computeGatewaySummary(context.Background(), true); gs == nil || gs.TotalActive != 3 {
		t.Fatalf("desktop GatewaySummary TotalActive = %+v, want 3", gs)
	}

	// Watcher snapshot must exclude hidden/one-shot CLI tasks too.
	watcherSnap, err := desktopProxy.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot: %v", err)
	}
	for _, wantHide := range []string{
		"33333333-3333-3333-3333-333333333333",
		"44444444-4444-4444-4444-444444444444",
		"55555555-5555-5555-5555-555555555555",
	} {
		if _, ok := watcherSnap.Summaries[wantHide]; ok {
			t.Errorf("watcher snapshot leaked hidden CLI task %s", wantHide)
		}
	}

	// Desktop GetProjects must hide empty synthetic "default-cli-project" ("CLI Project").
	deskProjects, err := desktopProxy.GetProjects()
	if err != nil {
		t.Fatalf("desktop GetProjects: %v", err)
	}
	for _, prj := range deskProjects {
		if prj.ID == "default-cli-project" {
			t.Errorf("desktop GetProjects leaked empty default-cli-project: %+v", prj)
		}
	}

	// 2. CLI upstream (IsCLI=true): interactive default-cli-project session (4444) MUST stay visible,
	//    while explicit PRINT (3333) and hideFromConversationList (5555) stay hidden.
	cliProxy := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		IsCLI:      true,
		AppDataDir: cliDir,
	}, handler)

	cliReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	cliRec := httptest.NewRecorder()
	cliProxy.ServeHTTP(cliRec, cliReq)
	if cliRec.Code != http.StatusOK {
		t.Fatalf("cli GetAllCascadeTrajectories status=%d body=%s", cliRec.Code, cliRec.Body.String())
	}
	var cliResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(cliRec.Body.Bytes(), &cliResp); err != nil {
		t.Fatalf("decode cli resp: %v", err)
	}
	if _, ok := cliResp.TrajectorySummaries["44444444-4444-4444-4444-444444444444"]; !ok {
		t.Errorf("CLI upstream must keep interactive default-cli-project session visible")
	}
	for _, wantHide := range []string{
		"33333333-3333-3333-3333-333333333333",
		"55555555-5555-5555-5555-555555555555",
	} {
		if _, ok := cliResp.TrajectorySummaries[wantHide]; ok {
			t.Errorf("CLI upstream leaked hidden/PRINT task %s", wantHide)
		}
	}

	cliProjects, err := cliProxy.GetProjects()
	if err != nil {
		t.Fatalf("cli GetProjects: %v", err)
	}
	foundCLIProj := false
	for _, prj := range cliProjects {
		if prj.ID == "default-cli-project" {
			foundCLIProj = true
		}
	}
	if !foundCLIProj {
		t.Errorf("CLI upstream GetProjects should retain default-cli-project, got %+v", cliProjects)
	}
}

func TestFetchAllTrajectoriesComplete_DoesNotResurrectHiddenGATEntries(t *testing.T) {
	doneStream := make(chan struct{})
	t.Cleanup(func() { close(doneStream) })

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			w.Header().Set("Content-Type", "application/connect+json")
			w.WriteHeader(http.StatusOK)
			flusher, _ := w.(http.Flusher)
			payload, _ := json.Marshal(map[string]interface{}{
				"updates": map[string]interface{}{
					"visible-1": map[string]interface{}{
						"summary":          "Visible Task",
						"stepCount":        3,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-23T01:00:00Z",
					},
				},
			})
			_, _ = w.Write(encodeConnectEnvelope(payload))
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-doneStream:
			}
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					"visible-1": map[string]interface{}{
						"summary":          "Visible Task",
						"stepCount":        3,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-23T01:00:00Z",
					},
					"hidden-cli-1": map[string]interface{}{
						"summary":          "agy -p one-shot",
						"stepCount":        2,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-23T02:00:00Z",
						"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
						"trajectoryMetadata": map[string]interface{}{
							"projectId": "default-cli-project",
							"sourceMetadata": map[string]interface{}{
								"cliInvocationMode": "CLI_INVOCATION_MODE_PRINT",
							},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	p := &Proxy{
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(func() { p.summariesHub.StopAll() })

	entries, _, err := p.fetchAllTrajectoriesComplete(context.Background(), port, "tok")
	if err != nil {
		t.Fatalf("fetchAllTrajectoriesComplete: %v", err)
	}
	if _, ok := entries["visible-1"]; !ok {
		t.Fatalf("expected visible-1 to remain in merged snapshot")
	}
	if _, ok := entries["hidden-cli-1"]; ok {
		t.Fatalf("hidden-cli-1 from GAT must not be resurrected into summariesHub")
	}
}

func TestSyncHistoricalTrajectories_AndArchivedAndSearch_SkipHiddenCLI(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}

	home := testutil.TempHome(t)
	agDir := filepath.Join(home, ".gemini", "antigravity")
	convDir := filepath.Join(agDir, "conversations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}

	hierarchyMu.Lock()
	clear(hierarchyCache)
	hierarchyDBStamp = ""
	clear(hierarchyDBStampByPath)
	hierarchyMu.Unlock()

	idVisible := "aaaaaaaa-1111-1111-1111-111111111111"
	idCLI := "bbbbbbbb-2222-2222-2222-222222222222"
	idHidden := "cccccccc-3333-3333-3333-333333333333"

	// Create backing >48KB .db files so syncHistoricalTrajectories considers them non-empty.
	blob := make([]byte, 64*1024)
	for _, id := range []string{idVisible, idCLI, idHidden} {
		if err := os.WriteFile(filepath.Join(convDir, id+".db"), blob, 0o600); err != nil {
			t.Fatalf("write %s.db: %v", id, err)
		}
	}

	rawHidden := testEncodeProtoBytesField(17, testEncodeProtoBytesField(12, testEncodeProtoVarintField(3, 1)))
	dbPath := filepath.Join(agDir, "conversation_summaries.db")
	sql := fmt.Sprintf(`
CREATE TABLE conversation_summaries (
	conversation_id TEXT PRIMARY KEY,
	title TEXT NOT NULL DEFAULT '',
	preview TEXT NOT NULL DEFAULT '',
	step_count INTEGER NOT NULL DEFAULT 0,
	last_modified_time DATETIME NOT NULL,
	workspace_uris TEXT NOT NULL DEFAULT '[]',
	status TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT '',
	project_id TEXT NOT NULL DEFAULT '',
	agent_name TEXT NOT NULL DEFAULT '',
	parent_conversation_id TEXT NOT NULL DEFAULT '',
	nesting_depth INTEGER NOT NULL DEFAULT 0,
	raw_summary BLOB
);
INSERT INTO conversation_summaries VALUES ('%s', 'Real Deploy', 'needle match', 5, '2026-12-23T01:00:00Z', '[]', 'IDLE', '', 'proj-1', '', '', 0, NULL);
INSERT INTO conversation_summaries VALUES ('%s', 'CLI OneShot', 'needle match', 2, '2026-12-23T02:00:00Z', '[]', 'IDLE', 'CORTEX_TRAJECTORY_SOURCE_CLI', 'default-cli-project', '', '', 0, NULL);
INSERT INTO conversation_summaries VALUES ('%s', 'Hidden Batch', 'needle match', 3, '2026-12-23T03:00:00Z', '[]', 'IDLE', '', 'proj-1', 'self', '', 0, X'%s');
`, idVisible, idCLI, idHidden, hex.EncodeToString(rawHidden))
	if out, err := exec.Command(sqliteBin, dbPath, sql).CombinedOutput(); err != nil {
		t.Fatalf("seed db: %v (%s)", err, string(out))
	}

	var mu sync.Mutex
	var loadedIDs []string
	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		IsCLI:      false,
		AppDataDir: agDir,
	}, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/LoadTrajectory"):
			var body struct {
				CascadeID string `json:"cascadeId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			loadedIDs = append(loadedIDs, body.CascadeID)
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					idVisible: map[string]interface{}{
						"summary":          "Archived Real",
						"stepCount":        5,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-23T01:00:00Z",
						"annotations":      map[string]interface{}{"archived": true},
					},
					idCLI: map[string]interface{}{
						"summary":          "Archived CLI OneShot",
						"stepCount":        2,
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"lastModifiedTime": "2026-12-23T02:00:00Z",
						"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
						"annotations":      map[string]interface{}{"archived": true},
						"trajectoryMetadata": map[string]interface{}{
							"projectId": "default-cli-project",
						},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/SearchConversations"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ConversationSearchResponse{
				Results: []ConversationSearchResult{
					{CascadeID: idVisible, Title: "Real Deploy", Snippet: "needle match"},
					{CascadeID: idCLI, Title: "CLI OneShot", Snippet: "needle match"},
					{CascadeID: idHidden, Title: "Hidden Batch", Snippet: "needle match"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	})

	port, token := p.ActiveUpstream()
	if err := p.syncHistoricalTrajectories(port, token, false); err != nil {
		t.Fatalf("syncHistoricalTrajectories: %v", err)
	}
	mu.Lock()
	gotLoaded := append([]string(nil), loadedIDs...)
	mu.Unlock()
	if len(gotLoaded) != 1 || gotLoaded[0] != idVisible {
		t.Fatalf("syncHistoricalTrajectories loaded %v, want only [%s]", gotLoaded, idVisible)
	}

	// Verify /gateway/conversations/archived excludes the hidden default-cli-project entry.
	archReq := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=50&offset=0", nil)
	archRec := httptest.NewRecorder()
	p.HandleGetArchivedConversations(archRec, archReq)
	if archRec.Code != http.StatusOK {
		t.Fatalf("archived status=%d body=%s", archRec.Code, archRec.Body.String())
	}
	var archResp struct {
		Total      int      `json:"total"`
		OrderedIDs []string `json:"orderedIds"`
	}
	if err := json.Unmarshal(archRec.Body.Bytes(), &archResp); err != nil {
		t.Fatalf("decode archived resp: %v", err)
	}
	if archResp.Total != 1 || len(archResp.OrderedIDs) != 1 || archResp.OrderedIDs[0] != idVisible {
		t.Fatalf("archived resp = %+v, want only %s", archResp, idVisible)
	}

	// Verify SearchConversations excludes hidden CLI & hideFromConversationList entries (via upstream + local DB metadata).
	searchReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":"needle","limit":20}`))
	searchRec := httptest.NewRecorder()
	p.ServeHTTP(searchRec, searchReq)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", searchRec.Code, searchRec.Body.String())
	}
	var searchResp ConversationSearchResponse
	if err := json.Unmarshal(searchRec.Body.Bytes(), &searchResp); err != nil {
		t.Fatalf("decode search resp: %v", err)
	}
	if len(searchResp.Results) != 1 || searchResp.Results[0].CascadeID != idVisible {
		t.Fatalf("search results = %+v, want only %s", searchResp.Results, idVisible)
	}

	// Verify title auto-translation rejects hidden/one-shot CLI candidates.
	if _, ok := extractFutureTitleCandidate(idCLI, map[string]interface{}{
		"summary":          "One shot english title",
		"lastModifiedTime": time.Now().UTC().Format(time.RFC3339),
		"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
		"trajectoryMetadata": map[string]interface{}{
			"sourceMetadata": map[string]interface{}{"cliInvocationMode": "CLI_INVOCATION_MODE_PRINT"},
		},
	}, nil, time.Now().Add(-time.Hour), "zh-CN"); ok {
		t.Fatalf("extractFutureTitleCandidate must skip one-shot CLI PRINT tasks")
	}
}
