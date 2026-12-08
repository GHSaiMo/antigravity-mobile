package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestBuildWorkspaceResolverResolvesVirtualProjectsWithEmptyResources(t *testing.T) {
	tmpHome := t.TempDir()
	projectsDir := filepath.Join(tmpHome, ".gemini", "config", "projects")
	if err := os.MkdirAll(projectsDir, 0o755); err != nil {
		t.Fatalf("mkdir projects dir: %v", err)
	}

	const virtualID = "proj-virtual-001"
	virtualJSON := `{
		"id": "proj-virtual-001",
		"name": "Personal Notes",
		"projectResources": {},
		"isWorkspaceOnly": false
	}`
	if err := os.WriteFile(filepath.Join(projectsDir, virtualID+".json"), []byte(virtualJSON), 0o644); err != nil {
		t.Fatalf("write virtual project json: %v", err)
	}

	testutil.SetHome(t, tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	invalidateGeminiConfigCaches()
	t.Cleanup(invalidateGeminiConfigCaches)

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	resolve := p.BuildWorkspaceResolver()

	res := resolve(virtualID, nil, nil)
	if res.ProjectID != virtualID {
		t.Fatalf("expected projectId preserved, got %q", res.ProjectID)
	}
	if res.WorkspaceName != "Personal Notes" {
		t.Fatalf("expected virtual project display name %q, got %q", "Personal Notes", res.WorkspaceName)
	}
	if res.IsScheduledTask {
		t.Fatalf("expected non-scheduled virtual project")
	}

	// Also verify ReadProjects cache with empty projectResources: {} registers display name.
	p.projectsCacheMu.Lock()
	p.lastReadProjectsResp = []byte(`{"projects":[{"id":"proj-cached-virtual","name":"Research","projectResources":{}}]}`)
	p.projectsCacheMu.Unlock()

	resolve2 := p.BuildWorkspaceResolver()
	res2 := resolve2("proj-cached-virtual", nil, nil)
	if res2.WorkspaceName != "Research" {
		t.Fatalf("expected cached virtual project name %q, got %q", "Research", res2.WorkspaceName)
	}
}

func TestVirtualProjectsListedAndStartCascadeSupported(t *testing.T) {
	tmpHome := t.TempDir()
	projectsDir := filepath.Join(tmpHome, ".gemini", "config", "projects")
	if err := os.MkdirAll(projectsDir, 0o755); err != nil {
		t.Fatalf("mkdir projects dir: %v", err)
	}

	const virtualID = "proj-virtual-001"
	virtualJSON := `{
		"id": "proj-virtual-001",
		"name": "Personal Notes",
		"projectResources": {},
		"isWorkspaceOnly": false
	}`
	if err := os.WriteFile(filepath.Join(projectsDir, virtualID+".json"), []byte(virtualJSON), 0o644); err != nil {
		t.Fatalf("write virtual project json: %v", err)
	}

	testutil.SetHome(t, tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	invalidateGeminiConfigCaches()
	t.Cleanup(invalidateGeminiConfigCaches)

	var capturedStart map[string]interface{}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{"cid-1":{"summary":"hello","lastModifiedTime":"2026-01-01T00:00:00Z","trajectoryMetadata":{"projectId":"proj-virtual-001"}}}}`))
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			_, _ = w.Write([]byte(`{"projects":[{"id":"proj-virtual-001","name":"Personal Notes","projectResources":{}}]}`))
		case strings.HasSuffix(r.URL.Path, "/StartCascade"):
			_ = json.NewDecoder(r.Body).Decode(&capturedStart)
			_, _ = w.Write([]byte(`{"cascadeId":"new-virtual-cascade-1"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.mu.Lock()
	p.activePort = port
	p.activeToken = "test-csrf"
	p.mu.Unlock()

	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects failed: %v", err)
	}
	var found *ProjectItem
	for i := range projects {
		if projects[i].ID == virtualID {
			found = &projects[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("expected virtual project %q in GetProjects(), got %+v", virtualID, projects)
	}
	if !found.IsVirtual || found.Name != "Personal Notes" || found.URI != "" || found.SessionCount != 1 {
		t.Fatalf("unexpected virtual ProjectItem: %+v", *found)
	}

	// Verify POST /gateway/cascade/new accepts empty workspaceUri with virtual projectId
	req := httptest.NewRequest(http.MethodPost, "/gateway/cascade/new", bytes.NewBufferString(`{"workspaceUri":"","projectId":"proj-virtual-001"}`))
	rec := httptest.NewRecorder()
	p.HandleCreateCascade(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleCreateCascade(virtual) status=%d body=%s", rec.Code, rec.Body.String())
	}
	envCfg, _ := capturedStart["projectEnvConfig"].(map[string]interface{})
	if envCfg == nil || envCfg["projectId"] != virtualID {
		t.Fatalf("expected StartCascade projectEnvConfig.projectId=%q, got %+v", virtualID, capturedStart)
	}
	if ws, ok := capturedStart["workspaceUris"].([]interface{}); !ok || len(ws) != 0 {
		t.Fatalf("expected empty workspaceUris for virtual project StartCascade, got %+v", capturedStart["workspaceUris"])
	}
}

func TestVirtualProjectAliasAppliedToProjectsAndResolver(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	invalidateGeminiConfigCaches()
	t.Cleanup(invalidateGeminiConfigCaches)

	projectsDir := filepath.Join(tmpHome, ".gemini", "config", "projects")
	if err := os.MkdirAll(projectsDir, 0o755); err != nil {
		t.Fatalf("mkdir projects dir: %v", err)
	}
	const virtualID = "proj-virtual-alias-001"
	if err := os.WriteFile(filepath.Join(projectsDir, virtualID+".json"), []byte(`{
		"id": "proj-virtual-alias-001",
		"name": "Personal Notes",
		"projectResources": {},
		"isWorkspaceOnly": false
	}`), 0o644); err != nil {
		t.Fatalf("write virtual project json: %v", err)
	}

	p := NewProxy(inspector.NewInspector(5 * time.Second))

	// Set alias using project:<id> key via POST /gateway/projects/alias
	setReq := httptest.NewRequest(http.MethodPost, "/gateway/projects/alias", bytes.NewBufferString(`{"path":"project:proj-virtual-alias-001","alias":"个人笔记"}`))
	setRec := httptest.NewRecorder()
	p.HandleProjectAlias(setRec, setReq)
	if setRec.Code != http.StatusOK {
		t.Fatalf("HandleProjectAlias set status=%d body=%s", setRec.Code, setRec.Body.String())
	}

	// 1. GetProjects must expose Alias
	projects, err := p.GetProjects()
	if err != nil {
		t.Fatalf("GetProjects failed: %v", err)
	}
	var found *ProjectItem
	for i := range projects {
		if projects[i].ID == virtualID {
			found = &projects[i]
			break
		}
	}
	if found == nil || found.Alias != "个人笔记" {
		t.Fatalf("expected virtual project alias %q in GetProjects(), got %+v", "个人笔记", found)
	}

	// 2. BuildWorkspaceResolver must also resolve conversations to the custom alias
	resolve := p.BuildWorkspaceResolver()
	if res := resolve(virtualID, nil, nil); res.WorkspaceName != "个人笔记" {
		t.Fatalf("expected BuildWorkspaceResolver to resolve alias %q, got %q", "个人笔记", res.WorkspaceName)
	}

	// 3. Clearing the alias must restore the original name
	clrReq := httptest.NewRequest(http.MethodPost, "/gateway/projects/alias", bytes.NewBufferString(`{"path":"project:proj-virtual-alias-001","alias":""}`))
	clrRec := httptest.NewRecorder()
	p.HandleProjectAlias(clrRec, clrReq)
	if clrRec.Code != http.StatusOK {
		t.Fatalf("HandleProjectAlias clear status=%d body=%s", clrRec.Code, clrRec.Body.String())
	}
	resolveAfterClear := p.BuildWorkspaceResolver()
	if res := resolveAfterClear(virtualID, nil, nil); res.WorkspaceName != "Personal Notes" {
		t.Fatalf("expected restored name %q after clearing alias, got %q", "Personal Notes", res.WorkspaceName)
	}
}
