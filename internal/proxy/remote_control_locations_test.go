package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseAndUnqualifyRemoteControlQualifiedID(t *testing.T) {
	tests := []struct {
		in      string
		wantOK  bool
		wantIns string
		wantRaw string
	}{
		{"rc~gb-inst-01~550e8400-e29b-41d4-a716-446655440000", true, "gb-inst-01", "550e8400-e29b-41d4-a716-446655440000"},
		{"rc~inst~sub~with~tildes", true, "inst", "sub~with~tildes"},
		{"550e8400-e29b-41d4-a716-446655440000", false, "", ""},
		{"rc~~uuid", false, "", ""},
		{"rc~inst~", false, "", ""},
		{"rc~inst~rc~nested~uuid", false, "", ""},
		{"rc~", false, "", ""},
		{"", false, "", ""},
	}
	for _, tc := range tests {
		ins, raw, ok := ParseRemoteControlQualifiedID(tc.in)
		if ok != tc.wantOK || ins != tc.wantIns || raw != tc.wantRaw {
			t.Errorf("ParseRemoteControlQualifiedID(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.in, ins, raw, ok, tc.wantIns, tc.wantRaw, tc.wantOK)
		}
		gotUnq := UnqualifyRemoteControlID(tc.in)
		wantUnq := tc.in
		if tc.wantOK {
			wantUnq = tc.wantRaw
		}
		if gotUnq != wantUnq {
			t.Errorf("UnqualifyRemoteControlID(%q) = %q, want %q", tc.in, gotUnq, wantUnq)
		}
	}
}

func TestRemoteControlLocationsStreamEnrichesHostMetadata(t *testing.T) {
	t.Setenv("MGY_INCLUDE_REMOTE_CONTROL", "1")
	t.Setenv("MULTIGRAVITY_INCLUDE_REMOTE_CONTROL", "")

	localID := "11111111-1111-4111-8111-111111111111"
	rcID := "rc~gb-inst-42~22222222-2222-4222-8222-222222222222"

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"projects":[]}`))
		case strings.HasSuffix(r.URL.Path, "/SubscribeToRemoteControlLocations"):
			w.Header().Set("Content-Type", "application/connect+json")
			_, _ = w.Write(encodeConnectEnvelope([]byte(`{"locations":[{"instanceId":"gb-inst-42","displayName":"Googlebook","status":"STATUS_CONNECTED","homeDirUri":"file:///home/user"}]}`)))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		case strings.HasSuffix(r.URL.Path, "/JetboxSubscribeToSummaries"):
			var req struct {
				Backend string `json:"backend"`
			}
			if _, body, err := readConnectEnvelope(r.Body); err == nil {
				_ = json.Unmarshal(body, &req)
			}
			w.Header().Set("Content-Type", "application/connect+json")
			if req.Backend == backendTypeRemoteControl {
				_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"` + rcID + `":{"summary":"Googlebook Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":5,"lastModifiedTime":"2026-12-17T08:00:00Z","workspaces":[{"workspaceFolderAbsoluteUri":"file:///home/user/Coding"}]}}}`)))
			} else if req.Backend == "" || req.Backend == backendTypeLocal {
				_, _ = w.Write(encodeConnectEnvelope([]byte(`{"updates":{"` + localID + `":{"summary":"Local Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"lastModifiedTime":"2026-12-17T08:00:00Z","workspaces":[{"workspaceFolderAbsoluteUri":"file:///Users/demo/Coding"}]}}}`)))
			}
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"` + localID + `":{"summary":"Local Task","status":"CASCADE_RUN_STATUS_IDLE","stepCount":3,"lastModifiedTime":"2026-12-17T08:00:00Z","workspaces":[{"workspaceFolderAbsoluteUri":"file:///Users/demo/Coding"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := &Proxy{
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		streamClient: func() *http.Client {
			cp := *srv.Client()
			cp.Timeout = 0
			return &cp
		}(),
		activePort:  port,
		activeToken: "tok",
	}
	t.Cleanup(p.Shutdown)

	p.summariesHub.EnsureStarted(p, port)

	deadline := time.Now().Add(3 * time.Second)
	for {
		snap, ok := p.summariesHub.SnapshotEntries(port)
		if ok && snap[rcID] != nil && p.RemoteControlHostForCascade(rcID) == "Googlebook" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for Remote Control location & summary sync (host=%q)", p.RemoteControlHostForCascade(rcID))
		}
		time.Sleep(15 * time.Millisecond)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories status = %d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		TrajectorySummaries map[string]map[string]interface{} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	rcSum := env.TrajectorySummaries[rcID]
	if rcSum == nil {
		t.Fatalf("expected %s in enriched summaries", rcID)
	}
	if rcSum["remoteControl"] != true {
		t.Fatalf("expected remoteControl=true, got %+v", rcSum["remoteControl"])
	}
	if rcSum["remoteControlHost"] != "Googlebook" {
		t.Fatalf("expected remoteControlHost=Googlebook, got %+v", rcSum["remoteControlHost"])
	}
	if rcSum["remoteControlInstanceId"] != "gb-inst-42" {
		t.Fatalf("expected remoteControlInstanceId=gb-inst-42, got %+v", rcSum["remoteControlInstanceId"])
	}
	if rcSum["repoName"] != "Coding" {
		t.Fatalf("expected clean repoName=Coding (for Style B pill rendering), got %+v", rcSum["repoName"])
	}
	if ws, _ := rcSum["workspaceName"].(string); ws != "" && ws != "Coding" {
		t.Fatalf("expected clean workspaceName without host concatenation, got %q", ws)
	}
	if rcSum["environmentKind"] != "remote_control" || rcSum["environmentName"] != "Googlebook" {
		t.Fatalf("expected environmentKind=remote_control, environmentName=Googlebook, got (%v, %v)",
			rcSum["environmentKind"], rcSum["environmentName"])
	}

	localSum := env.TrajectorySummaries[localID]
	if localSum == nil {
		t.Fatalf("expected local %s in enriched summaries", localID)
	}
	if _, hasRC := localSum["remoteControlHost"]; hasRC {
		t.Fatalf("local cascade must not carry remoteControlHost: %+v", localSum)
	}
}

func TestFetchWatcherCascadeSnapshotKeepsSideQuestionsAndSynthesizesRemoteSideStub(t *testing.T) {
	t.Setenv("MGY_INCLUDE_REMOTE_CONTROL", "1")

	sideLocalID := "side-local-1"
	sideRemoteID := "rc~gb-inst-42~side-remote-1"

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_, _ = w.Write([]byte(`{"trajectorySummaries":{
				"main-1":{"summary":"Main","status":"CASCADE_RUN_STATUS_IDLE","stepCount":4},
				"` + sideLocalID + `":{"summary":"Quick Question","status":"CASCADE_RUN_STATUS_RUNNING","stepCount":2,"trajectoryType":"CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"}
			}}`))
			return
		}
		http.NotFound(w, r)
	})
	p.NoteActiveSideQuestion(sideRemoteID)

	snap, err := p.FetchWatcherCascadeSnapshot(0, time.Now())
	if err != nil {
		t.Fatalf("FetchWatcherCascadeSnapshot failed: %v", err)
	}
	if snap.Summaries[sideLocalID] == nil || !snap.SideQuestionIDs[sideLocalID] {
		t.Fatalf("expected local /btw %s kept in WatcherCascadeSnapshot with SideQuestionIDs=true", sideLocalID)
	}
	if snap.Summaries[sideRemoteID] == nil || !snap.SideQuestionIDs[sideRemoteID] {
		t.Fatalf("expected remote /btw %s synthesized in WatcherCascadeSnapshot with SideQuestionIDs=true", sideRemoteID)
	}
	if !p.HasActiveLocalSideQuestions(time.Now()) {
		t.Fatalf("expected HasActiveLocalSideQuestions=true while %s is running", sideLocalID)
	}
}
