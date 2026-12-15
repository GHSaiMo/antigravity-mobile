package proxy

import (
	"bytes"
	"encoding/binary"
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

	"github.com/gorilla/websocket"
)

type v240TestDiscoverer struct {
	info *inspector.InstanceInfo
}

func (d *v240TestDiscoverer) Current() *inspector.InstanceInfo     { return d.info }
func (d *v240TestDiscoverer) Scan() *inspector.InstanceInfo        { return d.info }
func (d *v240TestDiscoverer) Start()                               {}
func (d *v240TestDiscoverer) Stop()                                {}
func (d *v240TestDiscoverer) OnUpdate(fn func(inspector.InstanceInfo)) {}

func newV240TestProxy(t *testing.T, handler http.HandlerFunc) (*Proxy, *httptest.Server) {
	t.Helper()
	ts := httptest.NewTLSServer(handler)
	t.Cleanup(ts.Close)

	u, err := url.Parse(ts.URL)
	if err != nil {
		t.Fatalf("parse TLS server URL: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	insp := &v240TestDiscoverer{
		info: &inspector.InstanceInfo{
			PID:       4242,
			Port:      port,
			CSRFToken: "test-csrf",
			IsHealthy: true,
		},
	}
	p := NewProxy(insp)
	p.mu.Lock()
	p.activePort = port
	p.activeToken = "test-csrf"
	p.mu.Unlock()
	t.Cleanup(func() {
		invalidateAdminControlsCache(p)
		p.invalidateProjectsCache()
	})
	return p, ts
}

func TestV240DesktopFileLimitsPatch240Format(t *testing.T) {
	snippet240 := strings.Join([]string{
		`async function Rgb(a,b,c,d=""){var f=e,g=e;try{let h,k=iC(a.toString(),d),l=Feb.test(a.path.split("#")[0].split("?")[0]);d=l?209715200:20971520;try{h=g(await f(b.stat(k,{...c,maxContentBytes:l?0:20971520})))}catch(m){return null}`,
		`if(h&&h.size>d)return{type:"error",error:"File exceeds the "+String(d/1048576)+"MB display limit ("+`,
		`String(Math.ceil(h.size/1048576))+"MB), so it can't be opened or downloaded here."};`,
		`if(f+h.byteLength>209715200)throw Error("File exceeds the 200MB display limit, so it can't be opened or downloaded here.");`,
		`a.type==="error"&&a.error&&F.createElement("p",{className:" text-secondary-foreground mt-4 max-w-full px-16"},`,
		`a.error)`,
		`if(g?.type==="exists"&&g.data.kind==="binary"&&a){var h=WE(ag(a))`,
	}, "\n")

	patched := string(patchDesktopFileLimits([]byte(snippet240)))
	for _, want := range []string{
		"window.__mgyPreviewLimitBytes",
		"let _mgyStatMax=Math.min(d,20971520)",
		"b.stat(k,{...c,maxContentBytes:l?0:_mgyStatMax})",
		"window.__mgyPreviewBlockedMsg",
		"mgyDownloadUri:a.toString()",
		"_mgySrbCap",
		"window.__mgyRenderDirectDownloadBtn",
		"window.__mgyTriggerDirectDownload",
	} {
		if !strings.Contains(patched, want) {
			t.Errorf("patched 2.40.0 main.js missing expected token %q\ngot: %s", want, patched)
		}
	}
}

func TestV240DesktopConversationOrderNewlineWrappedSnippets(t *testing.T) {
	samples := map[string]string{
		"unindexed_folder_sort_lock":     `h==="last_updated"||h==="last_user_prompt"?G.sort((X,` + "\n" + `Y)=>X.lastUpdated!==Y.lastUpdated?Y.lastUpdated-X.lastUpdated:V(X,Y)):G.sort(V)`,
		"pinned_workspaces_sidebar_flag": `[Ea,Na]=b6c(),Sa=a==="sidebar"&&V,` + "\n" + `mb=(0,F.useMemo)(()=>{`,
		"pinned_workspace_context_flag":  `Q=M_()&&N&&n&&n!==` + "\n" + `"outside-of-project"?n:void 0`,
		"sortable_projects_hook_enable":  `new Map(Bl.map((Hb,` + "\n" + `lc)=>[Hb.id,lc])),[Bl]),Dl=z5(kl,Bb,V,rb)`,
		"pinned_row_indicator_indented":  `b==="sidebar"&&Xb&&U&&F.createElement(Px,{name:"keep",` + "\n" + `size:14,className:"text-muted-foreground shrink-0","data-testid":"conversation-pinned-indicator"})`,
	}
	byName := make(map[string]desktopOrderPatch, len(desktopConversationOrderPatches))
	for _, patch := range desktopConversationOrderPatches {
		byName[patch.name] = patch
	}
	for name, sample := range samples {
		patch, ok := byName[name]
		if !ok {
			t.Fatalf("missing patch %q", name)
		}
		if matches := patch.re.FindAllStringIndex(sample, -1); len(matches) != 1 {
			t.Errorf("patch %q matched %d times on 2.40.0 newline-wrapped snippet, want 1", name, len(matches))
		}
	}
}

func TestV240AdminControlsAndPluginOrgPolicy(t *testing.T) {
	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
			_, _ = w.Write([]byte(`{
				"adminControlsApplicable": true,
				"pluginControls": {"pluginsDisabled": false, "marketplaceDisabled": true},
				"agentControls": {
					"permissionPresetLocked": true,
					"maxPermissionPreset": "AGENT_PERMISSION_PRESET_DEFAULT",
					"maxRemotePermissionPreset": "AGENT_PERMISSION_PRESET_STRICT"
				},
				"featureControls": {
					"remoteControlEnabled": true,
					"remoteAgentsEnabled": false
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllPlugins"):
			_, _ = w.Write([]byte(`{
				"plugins": [
					{"id": "cloudflare", "name": "cloudflare", "description": "CF", "isGlobal": true},
					{"id": "blocked-one", "name": "blocked-one", "description": "Blocked", "isGlobal": true}
				],
				"orgPolicy": {
					"blockedPlugins": ["blocked-one"],
					"blockedSkills": ["risky-skill"]
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetSidecars"),
			strings.HasSuffix(r.URL.Path, "/ListPluginAuthProviders"),
			strings.HasSuffix(r.URL.Path, "/ListPluginPermissionGrants"):
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	snap := p.fetchAdminControls(t.Context())
	if !snap.Applicable || !snap.MarketplaceDisabled || snap.MaxRemotePermissionPreset != "AGENT_PERMISSION_PRESET_STRICT" {
		t.Fatalf("unexpected AdminControlsSnapshot: %+v", snap)
	}
	if snap.RemoteControlEnabled == nil || !*snap.RemoteControlEnabled {
		t.Fatalf("expected RemoteControlEnabled=true, got %+v", snap.RemoteControlEnabled)
	}
	if snap.RemoteAgentsEnabled == nil || *snap.RemoteAgentsEnabled {
		t.Fatalf("expected RemoteAgentsEnabled=false, got %+v", snap.RemoteAgentsEnabled)
	}

	rec := httptest.NewRecorder()
	p.HandleGetPlugins(rec, httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/plugins = %d: %s", rec.Code, rec.Body.String())
	}
	var out PluginListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode PluginListResponse: %v", err)
	}
	if len(out.OrgPolicyBlockedPlugins) != 1 || out.OrgPolicyBlockedPlugins[0] != "blocked-one" {
		t.Fatalf("expected OrgPolicyBlockedPlugins=[blocked-one], got %v", out.OrgPolicyBlockedPlugins)
	}
	if len(out.OrgPolicyBlockedSkills) != 1 || out.OrgPolicyBlockedSkills[0] != "risky-skill" {
		t.Fatalf("expected OrgPolicyBlockedSkills=[risky-skill], got %v", out.OrgPolicyBlockedSkills)
	}
	var foundBlocked bool
	for _, pl := range out.Plugins {
		if pl.ID == "blocked-one" {
			foundBlocked = true
			if !pl.BlockedByOrgPolicy || pl.Enabled {
				t.Fatalf("blocked plugin must have BlockedByOrgPolicy=true and Enabled=false, got %+v", pl)
			}
		}
	}
	if !foundBlocked {
		t.Fatalf("blocked-one plugin missing from response")
	}
}

func TestV240NativeMemoryMergeUpsertDelete(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))

	var storedContent string
	var storedEtag = "etag-v1"
	var deleted bool
	var lastPutPayload map[string]interface{}
	var lastDelPayload map[string]interface{}

	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllRules"):
			_, _ = w.Write([]byte(`{"rules":[]}`))
		case strings.HasSuffix(r.URL.Path, "/ListNativeMemories"):
			var req map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req["scope"] == nil || req["scope"] == "" {
				if deleted {
					_, _ = w.Write([]byte(`{"enabled":true,"memoryRoot":"` + filepath.ToSlash(filepath.Join(tmpHome, ".gemini", "antigravity", "memory")) + `"}`))
					return
				}
				_, _ = w.Write([]byte(`{"enabled":true,"scopes":["global"],"memoryRoot":"` + filepath.ToSlash(filepath.Join(tmpHome, ".gemini", "antigravity", "memory")) + `"}`))
				return
			}
			if deleted {
				_, _ = w.Write([]byte(`{"files":[]}`))
				return
			}
			content := storedContent
			if content == "" {
				content = "---\ndescription: User prefers concise Go tests\ntype: reference\n---\n\nKeep tests fast.\n"
			}
			b, _ := json.Marshal(map[string]interface{}{
				"files": []map[string]interface{}{
					{
						"scope":       "global",
						"path":        "topics/go-style.md",
						"content":     content,
						"etag":        storedEtag,
						"description": "User prefers concise Go tests",
						"type":        "reference",
					},
				},
			})
			_, _ = w.Write(b)
		case strings.HasSuffix(r.URL.Path, "/PutNativeMemory"):
			_ = json.NewDecoder(r.Body).Decode(&lastPutPayload)
			storedContent, _ = lastPutPayload["content"].(string)
			storedEtag = "etag-v2"
			deleted = false
			_, _ = w.Write([]byte(`{"file":{"scope":"global","path":"topics/go-style.md","etag":"etag-v2"}}`))
		case strings.HasSuffix(r.URL.Path, "/DeleteNativeMemory"):
			_ = json.NewDecoder(r.Body).Decode(&lastDelPayload)
			deleted = true
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	// 1. GET /gateway/memories merges Native Memory entry
	rec := httptest.NewRecorder()
	p.HandleMemories(rec, httptest.NewRequest(http.MethodGet, "/gateway/memories", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/memories = %d: %s", rec.Code, rec.Body.String())
	}
	var getRes struct {
		OK                  bool          `json:"ok"`
		NativeMemoryEnabled bool          `json:"nativeMemoryEnabled"`
		Items               []MemoryEntry `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &getRes); err != nil {
		t.Fatalf("decode GET /gateway/memories: %v", err)
	}
	if !getRes.NativeMemoryEnabled || len(getRes.Items) != 1 || getRes.Items[0].Source != "native" || getRes.Items[0].Etag != "etag-v1" {
		t.Fatalf("unexpected merged memories: %+v", getRes)
	}

	// 2. POST upsert without YAML frontmatter auto-wraps valid frontmatter & sends expectedEtag
	upsertBody := `{"action":"upsert","source":"native","nativeScope":"global","nativePath":"topics/go-style.md","etag":"etag-v1","title":"go-style","content":"Prefer table driven unit tests across packages."}`
	recPut := httptest.NewRecorder()
	p.HandleMemories(recPut, httptest.NewRequest(http.MethodPost, "/gateway/memories", strings.NewReader(upsertBody)))
	if recPut.Code != http.StatusOK {
		t.Fatalf("POST upsert = %d: %s", recPut.Code, recPut.Body.String())
	}
	if lastPutPayload["expectedEtag"] != "etag-v1" {
		t.Fatalf("expected expectedEtag=etag-v1, got %v", lastPutPayload["expectedEtag"])
	}
	if !strings.HasPrefix(storedContent, "---\ndescription:") {
		t.Fatalf("expected auto-synthesized frontmatter, got %q", storedContent)
	}

	// 3. POST delete routes to DeleteNativeMemory
	delBody := `{"action":"delete","id":"native:global:topics/go-style.md","etag":"etag-v2"}`
	recDel := httptest.NewRecorder()
	p.HandleMemories(recDel, httptest.NewRequest(http.MethodPost, "/gateway/memories", strings.NewReader(delBody)))
	if recDel.Code != http.StatusOK {
		t.Fatalf("POST delete = %d: %s", recDel.Code, recDel.Body.String())
	}
	if lastDelPayload["scope"] != "global" || lastDelPayload["path"] != "topics/go-style.md" || lastDelPayload["expectedEtag"] != "etag-v2" {
		t.Fatalf("unexpected DeleteNativeMemory payload: %+v", lastDelPayload)
	}
}

func TestV240ProjectArchiveAndFilter(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", filepath.Join(tmpHome, ".gemini", "antigravity"))
	wsDir := filepath.Join(tmpHome, "repo-alpha")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wsURI := "file://" + filepath.ToSlash(wsDir)

	projArchived := false
	var lastArchiveReq map[string]interface{}

	p, _ := newV240TestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories"):
			_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
		case strings.HasSuffix(r.URL.Path, "/ListProjects"):
			_, _ = w.Write([]byte(`{"projectIds":["proj-alpha"]}`))
		case strings.HasSuffix(r.URL.Path, "/ReadProjects"):
			b, _ := json.Marshal(map[string]interface{}{
				"projects": []map[string]interface{}{
					{
						"id":       "proj-alpha",
						"name":     "Repo Alpha",
						"archived": projArchived,
						"projectResources": map[string]interface{}{
							"resources": []map[string]interface{}{{"folderUri": wsURI}},
						},
					},
				},
			})
			_, _ = w.Write(b)
		case strings.HasSuffix(r.URL.Path, "/SetProjectArchived"):
			_ = json.NewDecoder(r.Body).Decode(&lastArchiveReq)
			if v, ok := lastArchiveReq["archived"].(bool); ok {
				projArchived = v
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	})

	// Active initially
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("GET /gateway/projects = %d: %s", rec1.Code, rec1.Body.String())
	}
	var list1 []ProjectItem
	_ = json.Unmarshal(rec1.Body.Bytes(), &list1)
	if len(list1) != 1 || list1[0].ID != "proj-alpha" || list1[0].Archived {
		t.Fatalf("expected 1 active project, got %+v", list1)
	}

	// Archive via POST /gateway/projects/archive
	recArch := httptest.NewRecorder()
	p.ServeHTTP(recArch, httptest.NewRequest(http.MethodPost, "/gateway/projects/archive", bytes.NewBufferString(`{"id":"proj-alpha","archived":true}`)))
	if recArch.Code != http.StatusOK {
		t.Fatalf("POST /gateway/projects/archive = %d: %s", recArch.Code, recArch.Body.String())
	}
	if lastArchiveReq["id"] != "proj-alpha" || lastArchiveReq["archived"] != true {
		t.Fatalf("unexpected SetProjectArchived request: %+v", lastArchiveReq)
	}

	// Default GET /gateway/projects now omits archived project
	recActive := httptest.NewRecorder()
	p.ServeHTTP(recActive, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	var activeList []ProjectItem
	_ = json.Unmarshal(recActive.Body.Bytes(), &activeList)
	if len(activeList) != 0 {
		t.Fatalf("expected 0 active projects after archive, got %+v", activeList)
	}

	// GET /gateway/projects?archived=only returns the archived project
	recOnly := httptest.NewRecorder()
	p.ServeHTTP(recOnly, httptest.NewRequest(http.MethodGet, "/gateway/projects?archived=only", nil))
	var archivedList []ProjectItem
	_ = json.Unmarshal(recOnly.Body.Bytes(), &archivedList)
	if len(archivedList) != 1 || !archivedList[0].Archived {
		t.Fatalf("expected 1 archived project, got %+v", archivedList)
	}

	// Unarchive restores it to default list
	recUnarch := httptest.NewRecorder()
	p.ServeHTTP(recUnarch, httptest.NewRequest(http.MethodPost, "/gateway/projects/archive", bytes.NewBufferString(`{"id":"proj-alpha","archived":false}`)))
	if recUnarch.Code != http.StatusOK {
		t.Fatalf("POST unarchive = %d: %s", recUnarch.Code, recUnarch.Body.String())
	}
	recAfter := httptest.NewRecorder()
	p.ServeHTTP(recAfter, httptest.NewRequest(http.MethodGet, "/gateway/projects", nil))
	var afterList []ProjectItem
	_ = json.Unmarshal(recAfter.Body.Bytes(), &afterList)
	if len(afterList) != 1 || afterList[0].Archived {
		t.Fatalf("expected 1 active project after unarchive, got %+v", afterList)
	}
}

func TestClassifyDictationErrorDistinguishesDailyAndTransientRateLimit(t *testing.T) {
	cases := []struct {
		name         string
		lang         string
		raw          string
		wantCode     string
		wantContains string
		notContains  string
	}{
		{
			name:         "explicit daily dictation limit",
			lang:         "zh-Hans",
			raw:          "resource_exhausted: daily voice dictation limit reached",
			wantCode:     "dictation_daily_limit",
			wantContains: "今日语音听写额度已达上限",
		},
		{
			name:         "resource_exhausted with today wording",
			lang:         "en",
			raw:          "resource_exhausted: quota exceeded for today",
			wantCode:     "dictation_daily_limit",
			wantContains: "Daily voice dictation limit",
		},
		{
			name:         "generic resource_exhausted is transient rate limit",
			lang:         "zh-Hans",
			raw:          "resource_exhausted: too many concurrent streams",
			wantCode:     "dictation_rate_limited",
			wantContains: "频率限制",
			notContains:  "今日语音听写额度已达上限",
		},
		{
			name:         "bare resource_exhausted code in English",
			lang:         "en",
			raw:          "resource_exhausted",
			wantCode:     "dictation_rate_limited",
			wantContains: "temporarily rate-limited",
			notContains:  "Daily voice dictation limit",
		},
		{
			name:         "unauthenticated",
			lang:         "zh-Hans",
			raw:          "unauthenticated: session expired",
			wantCode:     "dictation_unauthenticated",
			wantContains: "登录会话已过期",
		},
		{
			name:         "already exists concurrent session",
			lang:         "en",
			raw:          "already_exists: another session is active",
			wantCode:     "dictation_busy",
			wantContains: "another session is active",
		},
		{
			name:         "unknown error passes through",
			lang:         "zh-Hans",
			raw:          "internal: backend crashed",
			wantCode:     "",
			wantContains: "internal: backend crashed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotMsg, gotCode := classifyDictationError(tc.lang, tc.raw)
			if gotCode != tc.wantCode {
				t.Fatalf("code = %q, want %q (msg=%q)", gotCode, tc.wantCode, gotMsg)
			}
			if !strings.Contains(gotMsg, tc.wantContains) {
				t.Fatalf("msg = %q, want substring %q", gotMsg, tc.wantContains)
			}
			if tc.notContains != "" && strings.Contains(gotMsg, tc.notContains) {
				t.Fatalf("msg = %q, must not contain %q", gotMsg, tc.notContains)
			}
		})
	}
}

func TestHandleAudioDictateConnectEndStreamErrorIncludesCode(t *testing.T) {
	setupIsolatedProxyHome(t)

	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+json")
		w.WriteHeader(http.StatusOK)
		payload := []byte(`{"error":{"code":"resource_exhausted","message":"too many concurrent streams"}}`)
		var hdr [5]byte
		hdr[0] = 2 // Connect end-of-stream frame
		binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)))
		_, _ = w.Write(hdr[:])
		_, _ = w.Write(payload)
	})
	gwSrv := httptest.NewServer(http.HandlerFunc(p.HandleAudioDictate))
	defer gwSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(gwSrv.URL, "http") + "/gateway/audio/dictate"
	hdr := http.Header{}
	hdr.Set("Accept-Language", "zh-CN")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial dictate ws: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("expected error frame from dictate WS, got err=%v", err)
	}
	var frame struct {
		Type  string `json:"type"`
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(msg, &frame); err != nil {
		t.Fatalf("decode ws frame %q: %v", string(msg), err)
	}
	if frame.Type != "error" || frame.Code != "dictation_rate_limited" {
		t.Fatalf("unexpected frame: %+v (raw=%s)", frame, string(msg))
	}
	if !strings.Contains(frame.Error, "频率限制") || strings.Contains(frame.Error, "今日语音听写额度已达上限") {
		t.Fatalf("unexpected error text: %q", frame.Error)
	}
}
