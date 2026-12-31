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

func TestV139Regression_StandaloneForkMainConvAndMainAgentScriptStayVisibleAndSanitized(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}

	home := testutil.TempHome(t)
	agDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0o755); err != nil {
		t.Fatalf("mkdir antigravity: %v", err)
	}

	hierarchyMu.Lock()
	clear(hierarchyCache)
	hierarchyDBStamp = ""
	clear(hierarchyDBStampByPath)
	hierarchyMu.Unlock()
	rawSummaryParsedMu.Lock()
	clear(rawSummaryParsedCache)
	rawSummaryParsedMu.Unlock()
	subagentLinksMu.Lock()
	clear(subagentLinksByParent)
	subagentLinksMu.Unlock()
	defaultSummaryEnrichment.ResetForTest(filepath.Join(t.TempDir(), "summary_enrichment.json"))
	t.Cleanup(func() {
		hierarchyMu.Lock()
		clear(hierarchyCache)
		hierarchyDBStamp = ""
		clear(hierarchyDBStampByPath)
		hierarchyMu.Unlock()
		rawSummaryParsedMu.Lock()
		clear(rawSummaryParsedCache)
		rawSummaryParsedMu.Unlock()
		subagentLinksMu.Lock()
		clear(subagentLinksByParent)
		subagentLinksMu.Unlock()
		defaultSummaryEnrichment.ResetForTest("")
	})

	idMain1234 := "12341234-1234-1234-1234-123412341234"
	idSide456 := "45645645-4564-4564-4564-456456456456"
	idMainScript := "23452345-2345-2345-2345-234523452345"
	idCLIResumed := "34563456-3456-3456-3456-345634563456"
	idStaleSQLiteCLI := "56785678-5678-5678-5678-567856785678"
	idArchivedFork := "67896789-6789-6789-6789-678967896789"
	origRoot := "99999999-9999-9999-9999-999999999999"

	// Build raw_summary blobs matching Antigravity Desktop SQLite rows:
	// 1. Main 1234 is a standalone forked conversation whose raw_summary has parent/tool/script + fork_parent_conversation_id.
	srcMetaFork := append(testEncodeProtoBytesField(1, testEncodeProtoBytesField(1, []byte(origRoot))), testEncodeProtoVarintField(3, 1)...)
	trajMetaFork := append(testEncodeProtoBytesField(4, testEncodeProtoBytesField(1, []byte("helper"))),
		testEncodeProtoBytesField(5, []byte(origRoot))...)
	trajMetaFork = append(trajMetaFork, testEncodeProtoBytesField(6, []byte(origRoot))...)
	trajMetaFork = append(trajMetaFork, testEncodeProtoBytesField(12, srcMetaFork)...)
	trajMetaFork = append(trajMetaFork, testEncodeProtoVarintField(17, 1)...)
	rawMain1234 := append(testEncodeProtoBytesField(17, trajMetaFork), testEncodeProtoBytesField(24, []byte(origRoot))...)

	// 2. Main conversation with main_agent=true AgentScriptItem.
	mainScript := append(testEncodeProtoBytesField(1, []byte("desktop-main")), testEncodeProtoVarintField(13, 1)...)
	rawMainScript := testEncodeProtoBytesField(17, testEncodeProtoBytesField(4, mainScript))

	// 3. CLI session that SQLite still marks default-cli-project + PRINT, while live upstream has interactivelyResumed=true.
	rawCLIPrint := append(
		testEncodeProtoBytesField(17, append(
			testEncodeProtoBytesField(12, testEncodeProtoVarintField(11, 1)),
			testEncodeProtoBytesField(18, []byte("default-cli-project"))...,
		)),
		testEncodeProtoVarintField(20, 17)...,
	)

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
INSERT INTO conversation_summaries VALUES ('%s', '主对话1234', '主对话1234', 8, '2026-12-26T06:00:00Z', '[]', 'IDLE', '', 'proj-real', '', '%s', 1, X'%s');
INSERT INTO conversation_summaries VALUES ('%s', '分支456', '分支456', 4, '2026-12-26T06:01:00Z', '[]', 'IDLE', '', 'proj-real', '', '%s', 1, X'%s');
INSERT INTO conversation_summaries VALUES ('%s', 'Main Script Chat', 'ok', 6, '2026-12-26T06:02:00Z', '[]', 'IDLE', '', 'proj-real', 'desktop-main', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('%s', 'CLI Resumed Chat', 'ok', 5, '2026-12-26T06:03:00Z', '[]', 'IDLE', 'CORTEX_TRAJECTORY_SOURCE_CLI', 'default-cli-project', '', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('%s', 'Moved Out of CLI SQLite Stale', 'ok', 5, '2026-12-26T06:04:00Z', '[]', 'IDLE', 'CORTEX_TRAJECTORY_SOURCE_CLI', 'default-cli-project', '', '', 0, NULL);
INSERT INTO conversation_summaries VALUES ('%s', 'Archived Fork Main', 'ok', 5, '2026-12-26T06:05:00Z', '[]', 'IDLE', '', 'proj-real', '', '%s', 1, X'%s');
`,
		idMain1234, origRoot, hex.EncodeToString(rawMain1234),
		idSide456, idMain1234, hex.EncodeToString(testEncodeProtoVarintField(22, 22)),
		idMainScript, hex.EncodeToString(rawMainScript),
		idCLIResumed, hex.EncodeToString(rawCLIPrint),
		idStaleSQLiteCLI,
		idArchivedFork, origRoot, hex.EncodeToString(rawMain1234),
	)
	if out, err := exec.Command(sqliteBin, dbPath, sql).CombinedOutput(); err != nil {
		t.Fatalf("seed db: %v (%s)", err, string(out))
	}

	now := time.Now().UTC().Format(time.RFC3339)
	upstreamSummaries := map[string]interface{}{
		idMain1234: map[string]interface{}{
			"summary":                  "主对话1234",
			"stepCount":                8,
			"status":                   "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime":         now,
			"forkParentConversationId": origRoot,
			"parentConversationId":     origRoot,
			"nestingDepth":             1,
			"annotations": map[string]interface{}{
				"title":                  "主对话1234",
				"sideQuestionCascadeIds": []string{idSide456},
				"sideQuestionTitles":     map[string]string{idSide456: "分支456"},
			},
			"trajectoryMetadata": map[string]interface{}{
				"projectId":            "proj-real",
				"parentConversationId": origRoot,
				"nestingDepth":         1,
				"isBattleModeFork":     true,
				"subagentSpec":         map[string]interface{}{"role": "inherited"},
				"agentScript":          map[string]interface{}{"name": "helper"},
			},
		},
		idSide456: map[string]interface{}{
			"summary":          "分支456",
			"stepCount":        4,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-real",
			},
		},
		idMainScript: map[string]interface{}{
			"summary":          "Main Script Chat",
			"stepCount":        6,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"trajectoryMetadata": map[string]interface{}{
				"projectId":   "proj-real",
				"agentScript": map[string]interface{}{"name": "desktop-main", "mainAgent": true},
			},
		},
		idCLIResumed: map[string]interface{}{
			"summary":          "CLI Resumed Chat",
			"stepCount":        5,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
			"annotations": map[string]interface{}{
				"interactivelyResumed": true,
			},
			"trajectoryMetadata": map[string]interface{}{
				"projectId":       "default-cli-project",
				"interactionMode": "INTERACTION_MODE_NON_INTERACTIVE",
				"sourceMetadata": map[string]interface{}{
					"cliInvocationMode":        "CLI_INVOCATION_MODE_PRINT",
					"hideFromConversationList": true,
				},
			},
		},
		idStaleSQLiteCLI: map[string]interface{}{
			"summary":          "Moved Out of CLI SQLite Stale",
			"stepCount":        5,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "proj-real",
			},
		},
		idArchivedFork: map[string]interface{}{
			"summary":                  "Archived Fork Main",
			"stepCount":                5,
			"status":                   "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime":         now,
			"forkParentConversationId": origRoot,
			"annotations": map[string]interface{}{
				"archived": true,
			},
			"trajectoryMetadata": map[string]interface{}{
				"projectId":            "proj-real",
				"parentConversationId": origRoot,
			},
		},
	}

	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		IsCLI:      false,
		AppDataDir: agDir,
	}, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": upstreamSummaries})
		case strings.HasSuffix(r.URL.Path, "/SearchConversations"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ConversationSearchResponse{
				Results: []ConversationSearchResult{
					{CascadeID: idMain1234, Title: "主对话1234", Snippet: "hit"},
					{CascadeID: idMainScript, Title: "Main Script Chat", Snippet: "hit"},
					{CascadeID: idCLIResumed, Title: "CLI Resumed Chat", Snippet: "hit"},
					{CascadeID: idStaleSQLiteCLI, Title: "Moved Out of CLI SQLite Stale", Snippet: "hit"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	})

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode resp: %v", err)
	}

	// 1. All 4 active main conversations + side question 456 must stay visible.
	for _, wantID := range []string{idMain1234, idSide456, idMainScript, idCLIResumed, idStaleSQLiteCLI} {
		if _, ok := resp.TrajectorySummaries[wantID]; !ok {
			t.Fatalf("expected conversation %s to remain visible in GetAllCascadeTrajectories", wantID)
		}
	}

	// 2. Main 1234 must have ALL client-subagent-triggering fields stripped so shipped iOS v1.3.9
	//    (Conversation.isSubagent) cannot drop 1234 and orphan side question 456.
	main1234 := resp.TrajectorySummaries[idMain1234]
	if _, has := main1234["parentConversationId"]; has {
		t.Errorf("1234 leaked top-level parentConversationId to mobile clients: %+v", main1234)
	}
	if _, has := main1234["nestingDepth"]; has {
		t.Errorf("1234 leaked top-level nestingDepth to mobile clients: %+v", main1234)
	}
	if meta, _ := main1234["trajectoryMetadata"].(map[string]interface{}); meta != nil {
		for _, forbidden := range []string{"parentConversationId", "nestingDepth", "isBattleModeFork", "subagentSpec", "agentScript"} {
			if _, has := meta[forbidden]; has {
				t.Errorf("1234 leaked trajectoryMetadata.%s to mobile clients: %+v", forbidden, meta)
			}
		}
	}

	// 3. Main script chat must have non-subagent agentScript stripped so Swift container.contains(.agentScript) won't hide it.
	mainScriptSum := resp.TrajectorySummaries[idMainScript]
	if meta, _ := mainScriptSum["trajectoryMetadata"].(map[string]interface{}); meta != nil {
		if _, has := meta["agentScript"]; has {
			t.Errorf("main-script chat leaked agentScript to mobile clients: %+v", meta)
		}
	}

	// 4. Side question 456 remains properly paired with visible parent 1234.
	side456 := resp.TrajectorySummaries[idSide456]
	if side456["isSideQuestion"] != true || side456["branchParentId"] != idMain1234 || side456["branchParentTitle"] != "主对话1234" {
		t.Errorf("side question 456 pairing mismatch: %+v", side456)
	}

	// 5. subagentLinksByParent must not be polluted by standalone fork 1234 or side question 456.
	links := snapshotSubagentLinks()
	for pid, children := range links {
		for _, cid := range children {
			if cid == idMain1234 || cid == idSide456 || cid == idArchivedFork {
				t.Errorf("subagentLinksByParent[%s] unexpectedly polluted with non-subagent %s", pid, cid)
			}
		}
	}

	// 6. computeGatewaySummary must count all 4 active main conversations (not drop via hMeta).
	if gs := p.computeGatewaySummary(context.Background(), true); gs == nil || gs.TotalActive != 4 {
		t.Fatalf("computeGatewaySummary TotalActive = %+v, want 4", gs)
	}

	// 7. FetchWatcherCascadeSnapshot must retain all 4 active main conversations + side question 456.
	watcherSnap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot: %v", err)
	}
	for _, wantID := range []string{idMain1234, idSide456, idMainScript, idCLIResumed, idStaleSQLiteCLI} {
		if _, ok := watcherSnap.Summaries[wantID]; !ok {
			t.Errorf("FetchWatcherCascadeSnapshot unexpectedly dropped %s", wantID)
		}
	}

	// 8. Archived standalone fork must remain visible in /gateway/conversations/archived.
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
	if archResp.Total != 1 || len(archResp.OrderedIDs) != 1 || archResp.OrderedIDs[0] != idArchivedFork {
		t.Fatalf("archived standalone fork missing: %+v", archResp)
	}

	// 9. SearchConversations must keep all 4 visible main conversations.
	searchReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":"hit","limit":20}`))
	searchRec := httptest.NewRecorder()
	p.ServeHTTP(searchRec, searchReq)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", searchRec.Code, searchRec.Body.String())
	}
	var searchResp ConversationSearchResponse
	if err := json.Unmarshal(searchRec.Body.Bytes(), &searchResp); err != nil {
		t.Fatalf("decode search resp: %v", err)
	}
	if len(searchResp.Results) != 4 {
		t.Fatalf("search results = %+v, want all 4 visible main conversations", searchResp.Results)
	}
}

func TestV139Regression_OrphanDesktopPromotedSideQuestionClearsIsSideQuestionMonotonically(t *testing.T) {
	testutil.TempHome(t)

	defaultSummaryEnrichment.ResetForTest(filepath.Join(t.TempDir(), "summary_enrichment.json"))
	forkLineageMu.Lock()
	forkLineageCache = nil
	forkLineagePath = ""
	forkLineageMu.Unlock()
	rawSummaryParsedMu.Lock()
	clear(rawSummaryParsedCache)
	rawSummaryParsedMu.Unlock()
	t.Cleanup(func() {
		defaultSummaryEnrichment.ResetForTest("")
		rawSummaryParsedMu.Lock()
		clear(rawSummaryParsedCache)
		rawSummaryParsedMu.Unlock()
	})

	const orphanPromotedID = "45600000-0000-0000-0000-000000000456"
	const ephemeralSideID = "ephemeral-side-456"

	// Out-of-order parentReferences test: promoted cascade whose upstream trajectoryType stayed
	// SIDE_QUESTION and whose only parent reference is the deleted ephemeral side question.
	var steps []TrajectoryStep
	if err := json.Unmarshal([]byte(`[
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Parent Q1"}]}},
		{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Parent A1"}},
		{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"side_question_boundary","message":"Above is the conversation history from the parent conversation; what follows is a side question (/btw) branched from that conversation."}},
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Side Q 456"}]}},
		{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Side A 456"}},
		{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","systemMessage":{"eventType":"fork_notice","message":"<fork_notice>\nThis conversation was branched from a previous conversation (ID: ephemeral-side-456).\nThis conversation was promoted from a side question (/btw); the side-question guardrail above no longer applies.\n</fork_notice>"}},
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","userInput":{"items":[{"text":"Now standalone"}]}},
		{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","plannerResponse":{"response":"Confirmed standalone"}}
	]`), &steps); err != nil {
		t.Fatal(err)
	}

	rawTraj := &upstreamTrajectoryResp{}
	if err := json.Unmarshal([]byte(fmt.Sprintf(`{
		"status": "CASCADE_RUN_STATUS_IDLE",
		"trajectory": {
			"cascadeId": %q,
			"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
			"metadata": {"parentConversationId": %q}
		}
	}`, orphanPromotedID, ephemeralSideID)), rawTraj); err != nil {
		t.Fatal(err)
	}
	rawTraj.Trajectory.Steps = steps
	rawTraj.Trajectory.ParentReferences = []TrajectoryParentReference{
		{ConversationID: ephemeralSideID, TrajectoryType: "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION", StepIndex: 4, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
	}

	origin, standalonePromoted := extractBranchOriginDetailed(rawTraj, steps)
	if origin != nil {
		t.Fatalf("expected nil BranchOrigin when only ephemeral side ref exists, got %+v", origin)
	}
	if !standalonePromoted {
		t.Fatalf("expected standalonePromoted=true for orphan Desktop-promoted cascade")
	}

	// Out-of-order parentReferences (higher StepIndex ref first) must still detect own fork_notice.
	rawOutOfOrder := *rawTraj
	rawOutOfOrder.Trajectory.ParentReferences = []TrajectoryParentReference{
		{ConversationID: ephemeralSideID, TrajectoryType: "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION", StepIndex: 6, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
		{ConversationID: "older-main-1234", TrajectoryType: "CORTEX_TRAJECTORY_TYPE_CASCADE", StepIndex: 1, ReferenceType: "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK"},
	}
	if o2, sp2 := extractBranchOriginDetailed(&rawOutOfOrder, steps[:6]); !sp2 || o2 == nil || o2.IsSideQuestion || o2.ParentCascadeID != "older-main-1234" {
		t.Fatalf("out-of-order parentReferences failed: origin=%+v standalonePromoted=%v", o2, sp2)
	}

	// ParseTrajectoryDetails must not classify the promoted cascade as a subagent session even if metadata had parentConversationId.
	pParse := &Proxy{}
	details := pParse.ParseTrajectoryDetails(rawTraj)
	if !details.StandalonePromoted {
		t.Fatalf("ParseTrajectoryDetails expected StandalonePromoted=true")
	}
	if details.ParentConversation != "" {
		t.Fatalf("ParseTrajectoryDetails leaked subagent ParentConversation=%q for promoted cascade", details.ParentConversation)
	}

	// End-to-end list check: orphan promoted cascade is placed OUTSIDE Top-5 most recent,
	// yet P4 side-question reconciliation probes it, clears isSideQuestion, and preserves standalone state monotonically.
	var mu sync.Mutex
	stepCount := len(steps)
	modTime := time.Now().UTC().Add(-10 * time.Minute).Format(time.RFC3339)

	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{IsCLI: false}, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			mu.Lock()
			curSteps := stepCount
			curMod := modTime
			mu.Unlock()
			sums := map[string]interface{}{
				orphanPromotedID: map[string]interface{}{
					"summary":          "分支456",
					"stepCount":        curSteps,
					"status":           "CASCADE_RUN_STATUS_IDLE",
					"lastModifiedTime": curMod,
					"trajectoryType":   "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
				},
			}
			// Add 6 newer conversations so orphanPromotedID is strictly outside Top-5 recent.
			for i := 0; i < 6; i++ {
				id := fmt.Sprintf("00000000-0000-0000-0000-00000000000%d", i+1)
				sums[id] = map[string]interface{}{
					"summary":          fmt.Sprintf("Recent %d", i+1),
					"stepCount":        3,
					"status":           "CASCADE_RUN_STATUS_IDLE",
					"lastModifiedTime": time.Now().UTC().Add(-time.Duration(i+1) * time.Second).Format(time.RFC3339),
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": sums})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rawTraj)
		default:
			http.NotFound(w, r)
		}
	})

	// First request triggers P4 background probe (and fast-path wait) -> clears isSideQuestion.
	fetchSummaries := func() map[string]map[string]interface{} {
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out.TrajectorySummaries
	}

	// Wait briefly if async P4 probe completed just after fast-path wait window.
	deadline := time.Now().Add(2 * time.Second)
	for {
		sums := fetchSummaries()
		if item := sums[orphanPromotedID]; item != nil && item["isSideQuestion"] != true {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("orphan promoted cascade never cleared isSideQuestion: %+v", sums[orphanPromotedID])
		}
		time.Sleep(30 * time.Millisecond)
	}

	if !defaultSummaryEnrichment.HasKnownStandaloneOrigin(orphanPromotedID) {
		t.Fatalf("expected HasKnownStandaloneOrigin=true for orphan promoted cascade")
	}

	// Advance stepCount + lastModifiedTime (invalidating GetFresh) -> must NOT regress back to isSideQuestion=true.
	mu.Lock()
	stepCount += 2
	modTime = time.Now().UTC().Add(-1 * time.Minute).Format(time.RFC3339)
	mu.Unlock()
	p.invalidateAllTrajectories()

	sumsAfter := fetchSummaries()
	itemAfter := sumsAfter[orphanPromotedID]
	if itemAfter == nil {
		t.Fatalf("orphan promoted cascade disappeared after step advancement")
	}
	if itemAfter["isSideQuestion"] == true {
		t.Fatalf("orphan promoted cascade regressed back to isSideQuestion=true after step advancement: %+v", itemAfter)
	}
}

func TestDesktopNonCLISessionsInDefaultCLIProjectRemainVisible(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}

	// Unit matrix for isDefaultCLISessionWithOverrides: non-CLI sessions must never be fabricated into hidden CLI entries.
	if isDefaultCLISessionWithOverrides(false, false, "", "", defaultCLIProjectID) {
		t.Fatalf("isDefaultCLISessionWithOverrides(false, false, ..., default-cli-project) must be false")
	}
	if !isDefaultCLISessionWithOverrides(false, true, "", "", defaultCLIProjectID) {
		t.Fatalf("isDefaultCLISessionWithOverrides(false, true, ..., default-cli-project) must remain true")
	}
	if isDefaultCLISessionWithOverrides(false, true, "", "", "proj-real") {
		t.Fatalf("isDefaultCLISessionWithOverrides(false, true, ..., proj-real) must clear stale SQLite CLI flag")
	}
	if isDefaultCLISessionWithOverrides(true, true, "outside-of-project", "", defaultCLIProjectID) {
		t.Fatalf("isDefaultCLISessionWithOverrides with annotations.projectId=outside-of-project must be false")
	}

	home := testutil.TempHome(t)
	desktopDir := filepath.Join(home, ".gemini", "antigravity")
	convDir := filepath.Join(desktopDir, "conversations")
	annDir := filepath.Join(desktopDir, "annotations")
	if err := os.MkdirAll(convDir, 0o755); err != nil {
		t.Fatalf("mkdir conversations: %v", err)
	}
	if err := os.MkdirAll(annDir, 0o755); err != nil {
		t.Fatalf("mkdir annotations: %v", err)
	}

	hierarchyMu.Lock()
	clear(hierarchyCache)
	hierarchyDBStamp = ""
	clear(hierarchyDBStampByPath)
	hierarchyMu.Unlock()

	idDesktopPinned := "d2380001-1111-1111-1111-111111111111"
	idDesktopArchived := "d2380002-2222-2222-2222-222222222222"
	idCLIHidden := "d2380003-3333-3333-3333-333333333333"
	idOutsidePinned := "d2380004-4444-4444-4444-444444444444"

	blob := make([]byte, 64*1024)
	for _, id := range []string{idDesktopPinned, idDesktopArchived, idCLIHidden, idOutsidePinned} {
		if err := os.WriteFile(filepath.Join(convDir, id+".db"), blob, 0o600); err != nil {
			t.Fatalf("write %s.db: %v", id, err)
		}
	}
	// Single-line .pbtxt matching Windows Antigravity Desktop output (issue #238).
	if err := os.WriteFile(filepath.Join(annDir, idDesktopPinned+".pbtxt"), []byte(`title:"Desktop Pinned In Default" pinned:true`), 0o600); err != nil {
		t.Fatalf("write pbtxt: %v", err)
	}

	dbPath := filepath.Join(desktopDir, "conversation_summaries.db")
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
INSERT INTO conversation_summaries VALUES ('%s', 'Desktop Pinned In Default', 'needle238', 8, '2026-12-26T08:00:00Z', '', 'IDLE', '', 'default-cli-project', '', '', 0, NULL);
INSERT INTO conversation_summaries VALUES ('%s', 'Desktop Archived In Default', 'needle238', 5, '2026-12-26T07:00:00Z', '', 'IDLE', '', 'default-cli-project', '', '', 0, NULL);
INSERT INTO conversation_summaries VALUES ('%s', 'True CLI Task', 'needle238', 2, '2026-12-26T06:00:00Z', '', 'IDLE', 'CORTEX_TRAJECTORY_SOURCE_CLI', 'default-cli-project', '', '', 0, NULL);
INSERT INTO conversation_summaries VALUES ('%s', 'Outside Pinned', 'needle238', 4, '2026-12-26T05:00:00Z', '', 'IDLE', '', 'outside-of-project', '', '', 0, NULL);
`, idDesktopPinned, idDesktopArchived, idCLIHidden, idOutsidePinned)
	if out, err := exec.Command(sqliteBin, dbPath, sql).CombinedOutput(); err != nil {
		t.Fatalf("seed db: %v (%s)", err, string(out))
	}

	now := time.Now().UTC().Format(time.RFC3339)
	upstreamSummaries := map[string]interface{}{
		idDesktopPinned: map[string]interface{}{
			"summary":          "Desktop Pinned In Default",
			"stepCount":        8,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"annotations":      map[string]interface{}{"pinned": true},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "default-cli-project",
			},
		},
		idDesktopArchived: map[string]interface{}{
			"summary":          "Desktop Archived In Default",
			"stepCount":        5,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"annotations":      map[string]interface{}{"archived": true},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "default-cli-project",
			},
		},
		idCLIHidden: map[string]interface{}{
			"summary":          "True CLI Task",
			"stepCount":        2,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"source":           "CORTEX_TRAJECTORY_SOURCE_CLI",
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "default-cli-project",
			},
		},
		idOutsidePinned: map[string]interface{}{
			"summary":          "Outside Pinned",
			"stepCount":        4,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"annotations":      map[string]interface{}{"pinned": true},
			"trajectoryMetadata": map[string]interface{}{
				"projectId": "outside-of-project",
			},
		},
	}

	var mu sync.Mutex
	var loadedIDs []string
	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		IsCLI:      false,
		AppDataDir: desktopDir,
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
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": upstreamSummaries})
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"projectIds": []string{"default-cli-project"}})
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"projects": []map[string]interface{}{
					{"id": "default-cli-project", "name": "CLI Project"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	})

	// 1. Historical preload must include Desktop non-CLI default-cli-project sessions and still skip CLI-sourced ones.
	port, token := p.ActiveUpstream()
	if err := p.syncHistoricalTrajectories(port, token, false); err != nil {
		t.Fatalf("syncHistoricalTrajectories: %v", err)
	}
	mu.Lock()
	loadedSet := make(map[string]bool, len(loadedIDs))
	for _, cid := range loadedIDs {
		loadedSet[cid] = true
	}
	mu.Unlock()
	if !loadedSet[idDesktopPinned] || !loadedSet[idDesktopArchived] || !loadedSet[idOutsidePinned] {
		t.Fatalf("syncHistoricalTrajectories missed Desktop default-cli-project sessions, loaded=%v", loadedIDs)
	}
	if loadedSet[idCLIHidden] {
		t.Fatalf("syncHistoricalTrajectories unexpectedly loaded CLI-sourced default-cli-project task: %v", loadedIDs)
	}

	// 2. GetAllCascadeTrajectories must keep Desktop default-cli-project pinned session & hide CLI-sourced one.
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status=%d body=%s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode listResp: %v", err)
	}
	if _, ok := listResp.TrajectorySummaries[idDesktopPinned]; !ok {
		t.Fatalf("Desktop non-CLI pinned session in default-cli-project was hidden")
	}
	if _, ok := listResp.TrajectorySummaries[idOutsidePinned]; !ok {
		t.Fatalf("Outside pinned session was hidden")
	}
	if _, ok := listResp.TrajectorySummaries[idCLIHidden]; ok {
		t.Fatalf("CLI-sourced default-cli-project task leaked into Desktop list")
	}

	// 3. GatewaySummary & Watcher must count/preserve idDesktopPinned (2 active: idDesktopPinned + idOutsidePinned).
	if gs := p.computeGatewaySummary(context.Background(), true); gs == nil || gs.TotalActive != 2 {
		t.Fatalf("computeGatewaySummary TotalActive = %+v, want 2", gs)
	}
	watcherSnap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot: %v", err)
	}
	if _, ok := watcherSnap.Summaries[idDesktopPinned]; !ok {
		t.Fatalf("watcher snapshot dropped Desktop non-CLI default-cli-project session")
	}
	if _, ok := watcherSnap.Summaries[idCLIHidden]; ok {
		t.Fatalf("watcher snapshot leaked CLI-sourced default-cli-project session")
	}

	// 4. GetProjects must retain default-cli-project with count >= 2 (non-CLI visible sessions), not drop it.
	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects: %v", err)
	}
	foundDefaultProj := false
	for _, prj := range projects {
		if prj.ID == defaultCLIProjectID {
			foundDefaultProj = true
			if prj.SessionCount < 2 {
				t.Fatalf("default-cli-project SessionCount = %d, want >= 2", prj.SessionCount)
			}
		}
	}
	if !foundDefaultProj {
		t.Fatalf("GetProjects dropped default-cli-project despite visible Desktop non-CLI sessions: %+v", projects)
	}

	// 5. Search filtering must preserve Desktop non-CLI default-cli-project hits and still hide CLI-sourced hits.
	filteredSearch := p.filterHiddenSearchResults(context.Background(), []ConversationSearchResult{
		{CascadeID: idDesktopPinned, Title: "Desktop Pinned In Default"},
		{CascadeID: idCLIHidden, Title: "True CLI Task"},
		{CascadeID: idOutsidePinned, Title: "Outside Pinned"},
	})
	searchSet := make(map[string]bool, len(filteredSearch))
	for _, item := range filteredSearch {
		searchSet[item.CascadeID] = true
	}
	if !searchSet[idDesktopPinned] || !searchSet[idOutsidePinned] {
		t.Fatalf("filterHiddenSearchResults dropped Desktop non-CLI default-cli-project hit: %+v", filteredSearch)
	}
	if searchSet[idCLIHidden] {
		t.Fatalf("filterHiddenSearchResults leaked CLI-sourced default-cli-project hit: %+v", filteredSearch)
	}

	// 6. Archived endpoint must preserve archived Desktop non-CLI default-cli-project session.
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
		t.Fatalf("decode archResp: %v", err)
	}
	if archResp.Total != 1 || len(archResp.OrderedIDs) != 1 || archResp.OrderedIDs[0] != idDesktopArchived {
		t.Fatalf("archived endpoint resp = %+v, want only [%s]", archResp, idDesktopArchived)
	}

	// 7. Single-line .pbtxt (pinned:true) must parse cleanly for disk annotation reads.
	annFields := readAnnotationFieldsInDirs([]string{desktopDir}, idDesktopPinned)
	if !annFields.hasPinned || !annFields.pinned {
		t.Fatalf("readAnnotationFieldsInDirs failed on single-line pbtxt: %+v", annFields)
	}
}

func TestIssue308Regression_TopLevelCustomAgentWithoutMainAgentFlagStaysVisibleAndSanitized(t *testing.T) {
	sqliteBin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}
	home := testutil.TempHome(t)
	agDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0o755); err != nil {
		t.Fatalf("mkdir agDir: %v", err)
	}

	hierarchyMu.Lock()
	clear(hierarchyCache)
	hierarchyReadOnlySnap = nil
	hierarchyDBStamp = ""
	clear(hierarchyDBStampByPath)
	clear(hierarchyDBRefreshByPath)
	hierarchyMu.Unlock()
	rawSummaryParsedMu.Lock()
	clear(rawSummaryParsedCache)
	rawSummaryParsedMu.Unlock()
	subagentLinksMu.Lock()
	clear(subagentLinksByParent)
	subagentLinksMu.Unlock()
	defaultSummaryEnrichment.ResetForTest(filepath.Join(t.TempDir(), "summary_enrichment.json"))
	t.Cleanup(func() {
		hierarchyMu.Lock()
		clear(hierarchyCache)
		hierarchyReadOnlySnap = nil
		hierarchyDBStamp = ""
		clear(hierarchyDBStampByPath)
		clear(hierarchyDBRefreshByPath)
		hierarchyMu.Unlock()
		rawSummaryParsedMu.Lock()
		clear(rawSummaryParsedCache)
		rawSummaryParsedMu.Unlock()
		subagentLinksMu.Lock()
		clear(subagentLinksByParent)
		subagentLinksMu.Unlock()
		defaultSummaryEnrichment.ResetForTest("")
	})

	const (
		idCustomMain     = "30800001-0000-0000-0000-000000000001"
		idCustomArchived = "30800002-0000-0000-0000-000000000002"
		idSQLiteSub      = "30800003-0000-0000-0000-000000000003"
		idSQLiteImplicit = "30800004-0000-0000-0000-000000000004"
	)

	// SQLite raw_summary protobufs matching Antigravity 2.43.1:
	// 1. Top-level custom agent: agent_script { name="exp", subagent=false(12=0), main_agent=true(13=1) }
	customMainScript := append(testEncodeProtoBytesField(1, []byte("exp")), testEncodeProtoVarintField(12, 0)...)
	customMainScript = append(customMainScript, testEncodeProtoVarintField(13, 1)...)
	rawCustomMain := testEncodeProtoBytesField(17, append(
		testEncodeProtoBytesField(4, customMainScript),
		testEncodeProtoBytesField(18, []byte("proj-custom"))...,
	))

	// 2. Genuine subagent script in SQLite: agent_script { name="helper", subagent=true(12=1) }
	subScript := append(testEncodeProtoBytesField(1, []byte("helper")), testEncodeProtoVarintField(12, 1)...)
	rawSQLiteSub := testEncodeProtoBytesField(17, testEncodeProtoBytesField(4, subScript))

	// 3. Internal/legacy subagent script in SQLite without main_agent=true: agent_script { name="self" }
	implicitSubScript := testEncodeProtoBytesField(1, []byte("self"))
	rawSQLiteImplicit := testEncodeProtoBytesField(17, testEncodeProtoBytesField(4, implicitSubScript))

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
INSERT INTO conversation_summaries VALUES ('%s', 'Custom Agent Chat', 'hello', 6, '2026-12-31T06:00:00Z', '[]', 'IDLE', '', 'proj-custom', 'exp', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('%s', 'Archived Custom Agent', 'bye', 4, '2026-12-31T05:00:00Z', '[]', 'IDLE', '', 'proj-custom', 'exp', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('%s', 'SQLite Flagged Subagent', 'internal', 3, '2026-12-31T06:01:00Z', '[]', 'IDLE', '', 'proj-custom', 'helper', '', 0, X'%s');
INSERT INTO conversation_summaries VALUES ('%s', 'SQLite Non-Main Script', 'internal', 3, '2026-12-31T06:02:00Z', '[]', 'IDLE', '', 'proj-custom', 'self', '', 0, X'%s');
`,
		idCustomMain, hex.EncodeToString(rawCustomMain),
		idCustomArchived, hex.EncodeToString(rawCustomMain),
		idSQLiteSub, hex.EncodeToString(rawSQLiteSub),
		idSQLiteImplicit, hex.EncodeToString(rawSQLiteImplicit),
	)
	if out, err := exec.Command(sqliteBin, dbPath, sql).CombinedOutput(); err != nil {
		t.Fatalf("seed db: %v (%s)", err, string(out))
	}

	now := time.Now().UTC().Format(time.RFC3339)
	// Live Antigravity 2.43.1 GetAllCascadeTrajectories omits mainAgent/subagent/hidden and only
	// serializes {"name": "..."} on trajectoryMetadata.agentScript.
	upstreamSummaries := map[string]interface{}{
		idCustomMain: map[string]interface{}{
			"summary":          "Custom Agent Chat",
			"stepCount":        6,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"trajectoryMetadata": map[string]interface{}{
				"projectId":          "proj-custom",
				"rootConversationId": idCustomMain,
				"interactionMode":    "INTERACTION_MODE_INTERACTIVE",
				"agentScript":        map[string]interface{}{"name": "exp"},
			},
		},
		idCustomArchived: map[string]interface{}{
			"summary":          "Archived Custom Agent",
			"stepCount":        4,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"annotations": map[string]interface{}{
				"archived": true,
			},
			"trajectoryMetadata": map[string]interface{}{
				"projectId":          "proj-custom",
				"rootConversationId": idCustomArchived,
				"interactionMode":    "INTERACTION_MODE_INTERACTIVE",
				"agentScript":        map[string]interface{}{"name": "exp"},
			},
		},
		idSQLiteSub: map[string]interface{}{
			"summary":          "SQLite Flagged Subagent",
			"stepCount":        3,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"trajectoryMetadata": map[string]interface{}{
				"projectId":   "proj-custom",
				"agentScript": map[string]interface{}{"name": "helper"},
			},
		},
		idSQLiteImplicit: map[string]interface{}{
			"summary":          "SQLite Non-Main Script",
			"stepCount":        3,
			"status":           "CASCADE_RUN_STATUS_IDLE",
			"lastModifiedTime": now,
			"trajectoryMetadata": map[string]interface{}{
				"projectId":   "proj-custom",
				"agentScript": map[string]interface{}{"name": "self"},
			},
		},
	}

	p := newFakeTypedLSProxy(t, inspector.InstanceInfo{
		IsCLI:      false,
		AppDataDir: agDir,
	}, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"trajectorySummaries": upstreamSummaries})
		case strings.HasSuffix(r.URL.Path, "/SearchConversations"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ConversationSearchResponse{
				Results: []ConversationSearchResult{
					{CascadeID: idCustomMain, Title: "Custom Agent Chat", Snippet: "hit"},
					{CascadeID: idSQLiteSub, Title: "SQLite Flagged Subagent", Snippet: "hit"},
					{CascadeID: idSQLiteImplicit, Title: "SQLite Non-Main Script", Snippet: "hit"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	})

	// 1. Live /api/.../GetAllCascadeTrajectories keeps idCustomMain, strips agentScript for shipped
	//    iOS/Web clients, and still hides genuine SQLite-flagged subagent scripts.
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status=%d body=%s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode listResp: %v", err)
	}
	customSum, ok := listResp.TrajectorySummaries[idCustomMain]
	if !ok {
		t.Fatalf("top-level custom-agent conversation %s was hidden when live RPC omitted mainAgent", idCustomMain)
	}
	if meta, _ := customSum["trajectoryMetadata"].(map[string]interface{}); meta != nil {
		if _, leaked := meta["agentScript"]; leaked {
			t.Errorf("custom-agent summary leaked trajectoryMetadata.agentScript to clients: %+v", meta)
		}
	}
	if _, leaked := listResp.TrajectorySummaries[idSQLiteSub]; leaked {
		t.Errorf("SQLite subagent=true script %s leaked into conversation list", idSQLiteSub)
	}
	if _, leaked := listResp.TrajectorySummaries[idSQLiteImplicit]; leaked {
		t.Errorf("SQLite non-main_agent script %s leaked into conversation list", idSQLiteImplicit)
	}

	// 2. GatewaySummary & Watcher retain idCustomMain and exclude SQLite subagent scripts.
	if gs := p.computeGatewaySummary(context.Background(), true); gs == nil || gs.TotalActive != 1 {
		t.Fatalf("computeGatewaySummary TotalActive = %+v, want 1", gs)
	}
	watcherSnap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot: %v", err)
	}
	if _, ok := watcherSnap.Summaries[idCustomMain]; !ok {
		t.Fatalf("FetchWatcherCascadeSnapshot dropped top-level custom-agent conversation")
	}
	if _, leaked := watcherSnap.Summaries[idSQLiteSub]; leaked {
		t.Errorf("FetchWatcherCascadeSnapshot leaked SQLite subagent script %s", idSQLiteSub)
	}
	if _, leaked := watcherSnap.Summaries[idSQLiteImplicit]; leaked {
		t.Errorf("FetchWatcherCascadeSnapshot leaked SQLite non-main script %s", idSQLiteImplicit)
	}

	// 3. SearchConversations keeps idCustomMain and filters SQLite subagent scripts.
	searchReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SearchConversations", strings.NewReader(`{"query":"hit","limit":20}`))
	searchRec := httptest.NewRecorder()
	p.ServeHTTP(searchRec, searchReq)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search status=%d body=%s", searchRec.Code, searchRec.Body.String())
	}
	var searchResp ConversationSearchResponse
	if err := json.Unmarshal(searchRec.Body.Bytes(), &searchResp); err != nil {
		t.Fatalf("decode searchResp: %v", err)
	}
	if len(searchResp.Results) != 1 || searchResp.Results[0].CascadeID != idCustomMain {
		t.Fatalf("search results = %+v, want only [%s]", searchResp.Results, idCustomMain)
	}

	// 4. Archived custom-agent conversation remains visible and sanitized in /gateway/conversations/archived.
	archReq := httptest.NewRequest(http.MethodGet, "/gateway/conversations/archived?limit=50&offset=0", nil)
	archRec := httptest.NewRecorder()
	p.HandleGetArchivedConversations(archRec, archReq)
	if archRec.Code != http.StatusOK {
		t.Fatalf("archived status=%d body=%s", archRec.Code, archRec.Body.String())
	}
	var archResp struct {
		Total               int                               `json:"total"`
		OrderedIDs          []string                          `json:"orderedIds"`
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(archRec.Body.Bytes(), &archResp); err != nil {
		t.Fatalf("decode archResp: %v", err)
	}
	if archResp.Total != 1 || len(archResp.OrderedIDs) != 1 || archResp.OrderedIDs[0] != idCustomArchived {
		t.Fatalf("archived resp = %+v, want only [%s]", archResp, idCustomArchived)
	}
	if meta, _ := archResp.TrajectorySummaries[idCustomArchived]["trajectoryMetadata"].(map[string]interface{}); meta != nil {
		if _, leaked := meta["agentScript"]; leaked {
			t.Errorf("archived custom-agent summary leaked trajectoryMetadata.agentScript: %+v", meta)
		}
	}

	// 5. Raw fallback sanitization also strips bare agentScript for shipped clients.
	rawCleaned := sanitizeVisibleRawSummaryForClients(json.RawMessage(`{"summary":"Archived","trajectoryMetadata":{"projectId":"proj-custom","agentScript":{"name":"exp"}}}`))
	if strings.Contains(string(rawCleaned), "agentScript") {
		t.Errorf("sanitizeVisibleRawSummaryForClients leaked agentScript: %s", string(rawCleaned))
	}

	// 6. Offline SQLite fallback (fetchSummariesViaPureGo) keeps idCustomMain visible while marking
	//    HasSubagentOrScript rows with subagent:true so they remain filtered offline.
	localSummaries, err := fetchSummariesViaPureGo(dbPath)
	if err != nil {
		t.Fatalf("fetchSummariesViaPureGo: %v", err)
	}
	if isSubagentTrajectoryMap(localSummaries[idCustomMain], idCustomMain) {
		t.Errorf("offline SQLite fallback misclassified top-level custom-agent %s as subagent: %+v", idCustomMain, localSummaries[idCustomMain])
	}
	if !isSubagentTrajectoryMap(localSummaries[idSQLiteSub], idSQLiteSub) {
		t.Errorf("offline SQLite fallback failed to mark SQLite subagent %s as subagent: %+v", idSQLiteSub, localSummaries[idSQLiteSub])
	}
	if !isSubagentTrajectoryMap(localSummaries[idSQLiteImplicit], idSQLiteImplicit) {
		t.Errorf("offline SQLite fallback failed to mark SQLite non-main script %s as subagent: %+v", idSQLiteImplicit, localSummaries[idSQLiteImplicit])
	}
}
