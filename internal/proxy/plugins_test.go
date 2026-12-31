package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleGetPluginsResolvesSidecarEnabledState(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllPlugins"):
			_, _ = w.Write([]byte(`{
				"plugins": [
					{
						"name": "swarm",
						"displayName": "Swarm",
						"path": "file:///builtin/plugins/swarm",
						"description": "Unlock the power of agent swarms.",
						"isGlobal": true,
						"isBuiltin": true,
						"sidecars": [{"sidecarId": "swarm/swarm_board"}]
					},
					{
						"name": "stopped-plugin",
						"displayName": "Stopped Plugin",
						"path": "file:///plugins/stopped",
						"sidecars": [{"sidecarId": "stopped-plugin/worker"}]
					},
					{
						"name": "disabled-plugin",
						"disabled": true
					}
				]
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetSidecars"):
			_, _ = w.Write([]byte(`{
				"sidecars": [
					{
						"sidecarId": "swarm/swarm_board",
						"status": "SIDECAR_STATUS_RUNNING",
						"pluginPath": "file:///builtin/plugins/swarm",
						"userConfig": {"enabled": true}
					},
					{
						"sidecarId": "stopped-plugin/worker",
						"status": "SIDECAR_STATUS_STOPPED",
						"pluginPath": "file:///plugins/stopped",
						"userConfig": {"enabled": false}
					}
				]
			}`))
		case strings.HasSuffix(r.URL.Path, "/ListPluginAuthProviders"):
			_, _ = w.Write([]byte(`{"providers":[]}`))
		default:
			http.NotFound(w, r)
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil)
	w := httptest.NewRecorder()
	p.HandleGetPlugins(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp PluginListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response failed: %v", err)
	}
	if len(resp.Plugins) != 3 {
		t.Fatalf("expected 3 plugins, got %d", len(resp.Plugins))
	}

	byID := map[string]PluginItem{}
	for _, pl := range resp.Plugins {
		byID[pl.ID] = pl
	}
	if !byID["swarm"].Enabled || byID["swarm"].Name != "Swarm" || byID["swarm"].Kind != "builtin" {
		t.Errorf("expected swarm enabled=true name=Swarm kind=builtin, got %+v", byID["swarm"])
	}
	if byID["stopped-plugin"].Enabled {
		t.Errorf("expected stopped-plugin enabled=false, got %+v", byID["stopped-plugin"])
	}
	if byID["disabled-plugin"].Enabled {
		t.Errorf("expected disabled-plugin enabled=false, got %+v", byID["disabled-plugin"])
	}
}

// TestHandleGetPluginsNormalisesAuthProviders guards the provider list contract that
// the mobile clients rely on: every provider id must be non-empty and unique, because
// Android uses it as a LazyColumn key (duplicates throw) and iOS uses it as ForEach id.
// Upstream (Antigravity 2.28.1+) sends {plugin, provider, connected}; older builds sent
// {id, name, signedIn}. The previous fixture returned an empty array, so neither shape
// was covered and empty ids shipped to clients.
func TestHandleGetPluginsNormalisesAuthProviders(t *testing.T) {
	cases := []struct {
		name         string
		upstream     string
		wantCount    int
		wantNames    map[string]string
		wantSignedIn map[string]bool
	}{
		{
			name: "antigravity 2.28.1 shape plugin/provider/connected",
			upstream: `{"providers":[
				{"plugin":"gdocs","provider":"google","type":"oauth2","connected":true},
				{"plugin":"gdrive","provider":"google","type":"oauth2"},
				{"plugin":"canva","provider":"canva","type":"oauth2","connected":true}
			]}`,
			wantCount: 3,
			wantNames: map[string]string{
				"gdocs:google":  "gdocs (google)",
				"gdrive:google": "gdrive (google)",
				"canva":         "canva",
			},
			wantSignedIn: map[string]bool{
				"gdocs:google":  true,
				"gdrive:google": false,
				"canva":         true,
			},
		},
		{
			name: "duplicate upstream entries and secondary suffix collisions still get unique ids",
			upstream: `{"providers":[
				{"plugin":"foo"},
				{"plugin":"foo-2"},
				{"plugin":"foo"},
				{"id":"provider-4"},
				{}
			]}`,
			wantCount: 5,
			wantNames: map[string]string{
				"foo":          "foo",
				"foo-2":        "foo-2",
				"foo-3":        "foo",
				"provider-4":   "provider-4",
				"provider-4-2": "provider-4-2",
			},
		},
		{
			name:      "fully empty provider objects still get non-empty unique ids and names",
			upstream:  `{"providers":[{},{},{}]}`,
			wantCount: 3,
			wantNames: map[string]string{
				"provider-0": "provider-0",
				"provider-1": "provider-1",
				"provider-2": "provider-2",
			},
		},
		{
			name:         "legacy id/name/signedIn shape preserves id and human-readable name",
			upstream:     `{"providers":[{"id":"legacy","name":"Legacy","signedIn":true}]}`,
			wantCount:    1,
			wantNames:    map[string]string{"legacy": "Legacy"},
			wantSignedIn: map[string]bool{"legacy": true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasSuffix(r.URL.Path, "/GetAllPlugins"):
					_, _ = w.Write([]byte(`{"plugins":[]}`))
				case strings.HasSuffix(r.URL.Path, "/GetSidecars"):
					_, _ = w.Write([]byte(`{"sidecars":[]}`))
				case strings.HasSuffix(r.URL.Path, "/ListPluginAuthProviders"):
					_, _ = w.Write([]byte(tc.upstream))
				default:
					http.NotFound(w, r)
				}
			})

			req := httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil)
			w := httptest.NewRecorder()
			p.HandleGetPlugins(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("expected HTTP 200, got %d: %s", w.Code, w.Body.String())
			}

			var resp PluginListResponse
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal response failed: %v", err)
			}
			if len(resp.Providers) != tc.wantCount {
				t.Fatalf("expected %d providers, got %d: %+v", tc.wantCount, len(resp.Providers), resp.Providers)
			}

			seen := map[string]bool{}
			for _, pv := range resp.Providers {
				if strings.TrimSpace(pv.ID) == "" {
					t.Fatalf("provider id must not be empty: %+v", resp.Providers)
				}
				if strings.TrimSpace(pv.Name) == "" {
					t.Fatalf("provider name must not be empty (would render blank row on iOS): %+v", resp.Providers)
				}
				if seen[pv.ID] {
					t.Fatalf("duplicate provider id %q would crash the Android list: %+v", pv.ID, resp.Providers)
				}
				seen[pv.ID] = true
			}

			for id, wantName := range tc.wantNames {
				found := false
				for _, pv := range resp.Providers {
					if pv.ID != id {
						continue
					}
					found = true
					if pv.Name != wantName {
						t.Errorf("provider %q name = %q, want %q", id, pv.Name, wantName)
					}
				}
				if !found {
					t.Errorf("expected provider id %q, got %+v", id, resp.Providers)
				}
			}

			for id, wantSignedIn := range tc.wantSignedIn {
				for _, pv := range resp.Providers {
					if pv.ID == id && pv.SignedIn != wantSignedIn {
						t.Errorf("provider %q signedIn = %v, want %v", id, pv.SignedIn, wantSignedIn)
					}
				}
			}
		})
	}
}

func TestHandleInstallPluginUsesInstallCustomizationAndValidatesResponse(t *testing.T) {
	t.Run("success forwards id/bundleId/isUpgrade and omits reserved marketplace field", func(t *testing.T) {
		var gotPath string
		var gotPayload map[string]interface{}
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
				_, _ = w.Write([]byte(`{"adminControlsApplicable":false}`))
			case strings.HasSuffix(r.URL.Path, "/InstallCustomization"):
				gotPath = r.URL.Path
				_ = json.NewDecoder(r.Body).Decode(&gotPayload)
				_, _ = w.Write([]byte(`{
					"success": true,
					"message": "Installed Elephant-Goldfish Model",
					"installDir": "/Users/test/.gemini/config/plugins/egm",
					"memberInstallDirs": ["/Users/test/.gemini/config/plugins/egm"]
				}`))
			default:
				http.NotFound(w, r)
			}
		})
		t.Cleanup(func() { invalidateAdminControlsCache(p) })

		req := httptest.NewRequest(http.MethodPost, "/gateway/plugins/install", strings.NewReader(`{
			"pluginId": "antigravity-plugins-official/plugin/egm",
			"bundleId": "bundle-1",
			"isUpgrade": true,
			"marketplace": "antigravity-plugins-official",
			"autoResume": false
		}`))
		w := httptest.NewRecorder()
		p.HandleInstallPlugin(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected HTTP 200, got %d: %s", w.Code, w.Body.String())
		}
		if gotPath != "/exa.language_server_pb.LanguageServerService/InstallCustomization" {
			t.Fatalf("expected InstallCustomization RPC, got %q", gotPath)
		}
		if gotPayload["id"] != "antigravity-plugins-official/plugin/egm" {
			t.Errorf("payload.id = %v, want catalog id", gotPayload["id"])
		}
		if gotPayload["bundleId"] != "bundle-1" {
			t.Errorf("payload.bundleId = %v, want bundle-1", gotPayload["bundleId"])
		}
		if gotPayload["isUpgrade"] != true {
			t.Errorf("payload.isUpgrade = %v, want true", gotPayload["isUpgrade"])
		}
		if _, hasReserved := gotPayload["marketplace"]; hasReserved {
			t.Errorf("payload must NOT include reserved field marketplace: %+v", gotPayload)
		}
		if _, hasLegacy := gotPayload["pluginId"]; hasLegacy {
			t.Errorf("payload must NOT include legacy InstallCascadePlugin field pluginId: %+v", gotPayload)
		}

		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal resp: %v", err)
		}
		if resp["success"] != true || resp["installed"] != true {
			t.Errorf("expected success=true installed=true, got %+v", resp)
		}
		if resp["installDir"] != "/Users/test/.gemini/config/plugins/egm" {
			t.Errorf("expected installDir in response, got %+v", resp)
		}
		if resp["message"] != "Installed Elephant-Goldfish Model" {
			t.Errorf("expected upstream message, got %+v", resp)
		}
	})

	t.Run("upstream success=false returns 422 with message and skips autoResume", func(t *testing.T) {
		sendCalled := false
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
				_, _ = w.Write([]byte(`{"adminControlsApplicable":false}`))
			case strings.HasSuffix(r.URL.Path, "/InstallCustomization"):
				_, _ = w.Write([]byte(`{"success":false,"message":"customization not found: __nonexistent_test__"}`))
			case strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage"):
				sendCalled = true
				_, _ = w.Write([]byte(`{}`))
			default:
				http.NotFound(w, r)
			}
		})
		t.Cleanup(func() { invalidateAdminControlsCache(p) })

		req := httptest.NewRequest(http.MethodPost, "/gateway/plugins/install", strings.NewReader(`{
			"pluginId": "__nonexistent_test__",
			"cascadeId": "cid-1",
			"autoResume": true
		}`))
		w := httptest.NewRecorder()
		p.HandleInstallPlugin(w, req)

		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected HTTP 422, got %d: %s", w.Code, w.Body.String())
		}
		if sendCalled {
			t.Errorf("must not auto-resume conversation when install fails")
		}
		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal error resp: %v", err)
		}
		if resp["error"] != "customization not found: __nonexistent_test__" {
			t.Errorf("expected upstream error message, got %+v", resp)
		}
		if resp["success"] != false || resp["installed"] != false {
			t.Errorf("expected success=false installed=false, got %+v", resp)
		}
	})

	t.Run("empty proto3 JSON object implies success=false and returns 422", func(t *testing.T) {
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
				_, _ = w.Write([]byte(`{"adminControlsApplicable":false}`))
			case strings.HasSuffix(r.URL.Path, "/InstallCustomization"):
				_, _ = w.Write([]byte(`{}`))
			default:
				http.NotFound(w, r)
			}
		})
		t.Cleanup(func() { invalidateAdminControlsCache(p) })

		req := httptest.NewRequest(http.MethodPost, "/gateway/plugins/install", strings.NewReader(`{"id":"__empty__"}`))
		w := httptest.NewRecorder()
		p.HandleInstallPlugin(w, req)

		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected HTTP 422 for empty InstallCustomizationResponse, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("upstream HTTP 404 connect error surfaces clean message", func(t *testing.T) {
		p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
				_, _ = w.Write([]byte(`{"adminControlsApplicable":false}`))
			case strings.HasSuffix(r.URL.Path, "/InstallCustomization"):
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"code":"not_found","message":"unknown customization id"}`))
			default:
				http.NotFound(w, r)
			}
		})
		t.Cleanup(func() { invalidateAdminControlsCache(p) })

		req := httptest.NewRequest(http.MethodPost, "/gateway/plugins/install", strings.NewReader(`{"pluginId":"bad/id"}`))
		w := httptest.NewRecorder()
		p.HandleInstallPlugin(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("expected HTTP 404, got %d: %s", w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), "unknown customization id") {
			t.Errorf("expected extracted Connect error message, got %s", w.Body.String())
		}
	})
}

func TestFetchInstalledPluginIDSetMatchesInstalledFrom(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/FetchAdminControls"):
			_, _ = w.Write([]byte(`{"adminControlsApplicable":false}`))
		case strings.HasSuffix(r.URL.Path, "/GetAllPlugins"):
			_, _ = w.Write([]byte(`{
				"plugins": [
					{
						"name": "egm",
						"displayName": "EGM Local Name",
						"installedFrom": {
							"marketplace": "antigravity-plugins-official",
							"id": "antigravity-plugins-official/plugin/egm",
							"bundleIds": ["antigravity-plugins-official/bundle/science-pack"]
						}
					}
				]
			}`))
		case strings.HasSuffix(r.URL.Path, "/SearchMarketplace"):
			_, _ = w.Write([]byte(`{
				"customizations": [
					{
						"id": "antigravity-plugins-official/plugin/egm",
						"displayName": "Elephant-Goldfish Model",
						"description": "EGM plugin"
					},
					{
						"id": "antigravity-plugins-official/bundle/science-pack",
						"displayName": "Science Pack",
						"description": "Bundle"
					},
					{
						"id": "antigravity-plugins-official/plugin/uninstalled",
						"displayName": "Other Plugin",
						"description": "Not installed"
					}
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	})
	t.Cleanup(func() { invalidateAdminControlsCache(p) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/gateway/marketplace/search?q=egm", nil)
	p.HandleMarketplace(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		OK    bool              `json:"ok"`
		Items []MarketplaceItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal marketplace resp: %v", err)
	}
	got := map[string]bool{}
	for _, it := range resp.Items {
		got[it.ID] = it.Installed
	}
	if !got["antigravity-plugins-official/plugin/egm"] {
		t.Errorf("expected egm matched via installedFrom.id as installed=true, got %+v", got)
	}
	if !got["antigravity-plugins-official/bundle/science-pack"] {
		t.Errorf("expected science-pack matched via installedFrom.bundleIds as installed=true, got %+v", got)
	}
	if got["antigravity-plugins-official/plugin/uninstalled"] {
		t.Errorf("expected uninstalled item to remain installed=false, got %+v", got)
	}
}

func TestHandleGetPluginsEnrichesAuthStatusFromProvidersAndMcpStates(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllPlugins"):
			_, _ = w.Write([]byte(`{
				"plugins": [
					{
						"id": "cloudflare",
						"name": "cloudflare",
						"displayName": "Cloudflare",
						"path": "/Users/test/.gemini/config/plugins/cloudflare",
						"installedFrom": {"id": "antigravity-plugins-partners/plugin/cloudflare"}
					},
					{
						"id": "gmail",
						"name": "gmail",
						"displayName": "Gmail",
						"installedFrom": {"id": "antigravity-plugins-official/plugin/gmail"}
					},
					{
						"id": "notion",
						"name": "notion",
						"displayName": "Notion",
						"installedFrom": {"id": "antigravity-plugins-partners/plugin/notion"}
					},
					{
						"id": "linear",
						"name": "linear",
						"displayName": "Linear",
						"installedFrom": {"id": "antigravity-plugins-partners/plugin/linear"}
					}
				]
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetSidecars"):
			_, _ = w.Write([]byte(`{"sidecars":[]}`))
		case strings.HasSuffix(r.URL.Path, "/ListPluginAuthProviders"):
			_, _ = w.Write([]byte(`{
				"providers": [
					{
						"plugin": "gmail",
						"provider": "google",
						"connected": false,
						"needsAuth": true,
						"needsAuthReason": "Sign in to Google to use Gmail tools"
					},
					{
						"plugin": "notion",
						"provider": "notion",
						"connected": true,
						"identity": "alice@example.com"
					}
				]
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetMcpServerStates"):
			_, _ = w.Write([]byte(`{
				"states": [
					{
						"spec": {"serverName": "cloudflare_cloudflare", "pluginName": "cloudflare"},
						"status": "MCP_SERVER_STATUS_NEEDS_AUTH",
						"authUrl": "https://dash.cloudflare.com/oauth2/auth",
						"error": "OAuth authentication required"
					},
					{
						"spec": {"serverName": "linear_linear", "pluginName": "linear", "disabled": true},
						"status": "MCP_SERVER_STATUS_DISABLED",
						"authUrl": "https://linear.app/oauth/authorize"
					}
				]
			}`))
		default:
			http.NotFound(w, r)
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil)
	rec := httptest.NewRecorder()
	p.HandleGetPlugins(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp PluginListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response failed: %v", err)
	}
	byID := make(map[string]PluginItem, len(resp.Plugins))
	for _, pl := range resp.Plugins {
		byID[pl.ID] = pl
	}

	cf := byID["cloudflare"]
	if cf.AuthStatus != "needs_auth" || cf.AuthAction != "mcp_oauth" || cf.AuthMcpServer != "cloudflare_cloudflare" {
		t.Errorf("cloudflare auth enrichment mismatch: %+v", cf)
	}
	if cf.CatalogID != "antigravity-plugins-partners/plugin/cloudflare" {
		t.Errorf("cloudflare catalogId mismatch: %q", cf.CatalogID)
	}

	gm := byID["gmail"]
	if gm.AuthStatus != "needs_auth" || gm.AuthAction != "plugin_auth" || gm.AuthPlugin != "gmail" || gm.AuthProvider != "google" {
		t.Errorf("gmail auth enrichment mismatch: %+v", gm)
	}
	if gm.AuthReason != "Sign in to Google to use Gmail tools" {
		t.Errorf("gmail authReason mismatch: %q", gm.AuthReason)
	}

	nt := byID["notion"]
	if nt.AuthStatus != "signed_in" || nt.AuthAction != "" || len(nt.Accounts) != 1 || nt.Accounts[0] != "alice@example.com" {
		t.Errorf("notion signed-in enrichment mismatch: %+v", nt)
	}

	ln := byID["linear"]
	if ln.AuthStatus != "" || ln.AuthAction != "" {
		t.Errorf("disabled MCP server must not mark linear as needs_auth: %+v", ln)
	}
}

func TestHandleGetPluginsExposesLiveWebUISidecars(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllPlugins"):
			_, _ = w.Write([]byte(`{
				"plugins": [
					{
						"name": "swarm",
						"displayName": "Swarm",
						"path": "file:///builtin/plugins/swarm",
						"isBuiltin": true,
						"sidecars": [{"sidecarId": "swarm/swarm_board"}]
					},
					{
						"name": "openmotion",
						"displayName": "OpenMotion Studio",
						"path": "file:///plugins/openmotion",
						"enabled": true,
						"sidecars": [{"sidecarId": "openmotion/studio"}, {"sidecarId": "openmotion/secondary"}]
					},
					{
						"name": "quant-desk",
						"displayName": "Quant Desk",
						"path": "file:///plugins/quant-desk",
						"sidecars": [{"sidecarId": "quant-desk"}]
					},
					{
						"name": "stopped-ui",
						"displayName": "Stopped UI",
						"path": "file:///plugins/stopped-ui",
						"sidecars": [{"sidecarId": "stopped-ui/panel"}]
					},
					{
						"name": "blocked-ui",
						"displayName": "Blocked UI",
						"path": "file:///plugins/blocked-ui",
						"sidecars": [{"sidecarId": "blocked-ui/panel"}]
					},
					{
						"name": "evil-ui",
						"displayName": "Evil UI",
						"path": "file:///plugins/evil-ui",
						"enabled": true,
						"sidecars": [{"sidecarId": "../escape"}, {"sidecarId": "evil-remote/panel"}]
					}
				],
				"orgPolicy": {
					"blockedPlugins": ["blocked-ui"]
				}
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetSidecars"):
			_, _ = w.Write([]byte(`{
				"sidecars": [
					{
						"sidecarId": "swarm/swarm_board",
						"status": "SIDECAR_STATUS_RUNNING",
						"pluginPath": "file:///builtin/plugins/swarm",
						"webPort": 41001,
						"userConfig": {"enabled": true}
					},
					{
						"sidecarId": "openmotion/studio",
						"displayName": "OpenMotion 剪辑台",
						"status": "SIDECAR_STATUS_RUNNING",
						"pluginPath": "file:///plugins/openmotion",
						"webPort": 41002,
						"userConfig": {"enabled": true}
					},
					{
						"sidecarId": "openmotion/secondary",
						"displayName": "Secondary Panel",
						"status": "SIDECAR_STATUS_RUNNING",
						"pluginPath": "file:///plugins/openmotion",
						"webPort": 41003,
						"userConfig": {"enabled": true}
					},
					{
						"sidecarId": "quant-desk",
						"name": "Quant Panel",
						"status": "READY",
						"pluginPath": "file:///plugins/quant-desk",
						"baseUrl": "http://127.0.0.1:41004"
					},
					{
						"sidecarId": "stopped-ui/panel",
						"status": "SIDECAR_STATUS_STOPPED",
						"pluginPath": "file:///plugins/stopped-ui",
						"webPort": 41005
					},
					{
						"sidecarId": "blocked-ui/panel",
						"status": "SIDECAR_STATUS_RUNNING",
						"pluginPath": "file:///plugins/blocked-ui",
						"webPort": 41006
					},
					{
						"sidecarId": "../escape",
						"status": "SIDECAR_STATUS_RUNNING",
						"pluginPath": "file:///plugins/evil-ui",
						"webPort": 41007
					},
					{
						"sidecarId": "evil-remote/panel",
						"status": "SIDECAR_STATUS_RUNNING",
						"pluginPath": "file:///plugins/evil-ui",
						"baseUrl": "https://evil.example.com:41008"
					}
				]
			}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil)
	rec := httptest.NewRecorder()
	p.HandleGetPlugins(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp PluginListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	byID := make(map[string]PluginItem, len(resp.Plugins))
	for _, pl := range resp.Plugins {
		byID[pl.ID] = pl
	}

	if got := byID["swarm"].WebUISidecarID; got != "" {
		t.Errorf("built-in swarm must not expose webUiSidecarId, got %q", got)
	}
	if om := byID["openmotion"]; om.WebUISidecarID != "openmotion/studio" || om.WebUILabel != "OpenMotion 剪辑台" {
		t.Errorf("openmotion web UI sidecar mismatch: %+v", om)
	}
	if qd := byID["quant-desk"]; qd.WebUISidecarID != "quant-desk" || qd.WebUILabel != "Quant Panel" {
		t.Errorf("quant-desk web UI sidecar mismatch: %+v", qd)
	}
	if st := byID["stopped-ui"]; st.WebUISidecarID != "" {
		t.Errorf("stopped sidecar must not expose webUiSidecarId: %+v", st)
	}
	if bl := byID["blocked-ui"]; bl.WebUISidecarID != "" {
		t.Errorf("org-blocked plugin must not expose webUiSidecarId: %+v", bl)
	}
	if ev := byID["evil-ui"]; ev.WebUISidecarID != "" {
		t.Errorf("traversal or non-loopback sidecar must not expose webUiSidecarId: %+v", ev)
	}
}

func TestHandleGetPluginsExposesMcpAppAndSidecarUIEntrypoints(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetAllPlugins"):
			_, _ = w.Write([]byte(`{
				"plugins": [
					{
						"id": "tasks",
						"name": "tasks",
						"displayName": "Tasks Suite",
						"enabled": true
					},
					{
						"id": "ppt-master-app",
						"name": "ppt-master-app",
						"displayName": "PPT Master Panel",
						"enabled": true
					},
					{
						"id": "cloudflare",
						"name": "cloudflare",
						"displayName": "Cloudflare",
						"path": "file:///plugins/cloudflare",
						"enabled": true,
						"sidecars": [{"sidecarId": "cloudflare/d1-studio"}]
					},
					{
						"id": "disabled-plugin",
						"name": "disabled-plugin",
						"displayName": "Disabled Plugin",
						"disabled": true
					}
				]
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetSidecars"):
			_, _ = w.Write([]byte(`{
				"sidecars": [
					{
						"sidecarId": "cloudflare/d1-studio",
						"displayName": "Cloudflare D1 Studio",
						"status": "SIDECAR_STATUS_RUNNING",
						"pluginPath": "file:///plugins/cloudflare",
						"webPort": 41200
					}
				]
			}`))
		case strings.HasSuffix(r.URL.Path, "/GetMcpServerStates"):
			_, _ = w.Write([]byte(`{
				"states": [
					{
						"spec": {"serverName": "tasks_tasks", "pluginName": "tasks"},
						"status": "MCP_SERVER_STATUS_READY",
						"tools": [
							{
								"name": "open_tasks",
								"title": "Tasks",
								"description": "Manage tasks board",
								"_meta": {
									"ui": {"resourceUri": "ui://tasks/app.html"},
									"com.google.antigravity/ui": {
										"entrypoints": [
											{"type": "aux_pane", "title": "Tasks Pane", "hideFloatingComposer": true},
											{"type": "global", "title": "Tasks Board"},
											{"type": "unknown_kind", "title": "Ignored"}
										]
									}
								}
							},
							{
								"name": "inline_only_tool",
								"_meta": {
									"ui": {"resourceUri": "ui://tasks/inline.html"}
								}
							},
							{
								"name": "bad_uri_tool",
								"_meta": {
									"ui": {"resourceUri": "https://evil.example/app.html"},
									"com.google.antigravity/ui": {
										"entrypoints": [{"type": "global", "title": "Bad"}]
									}
								}
							}
						]
					},
					{
						"spec": {"serverName": "ppt-master-app_ppt-master-ui", "pluginName": "ppt-master-app"},
						"status": "MCP_SERVER_STATUS_READY",
						"tools": [
							{
								"name": "open_confirm_ui",
								"description": "Design confirmation panel",
								"_meta": {
									"ui/resourceUri": "ui://ppt-master/confirm.html",
									"com.google.antigravity/ui": {
										"entrypoints": [
											{"type": "aux_pane", "title": "PPT Master 方案确认"}
										]
									}
								}
							}
						]
					},
					{
						"spec": {"serverName": "disabled-plugin_srv", "pluginName": "disabled-plugin"},
						"status": "MCP_SERVER_STATUS_READY",
						"tools": [
							{
								"name": "open_disabled",
								"_meta": {
									"ui": {"resourceUri": "ui://disabled/app.html"},
									"com.google.antigravity/ui": {
										"entrypoints": [{"type": "global", "title": "Should Skip"}]
									}
								}
							}
						]
					},
					{
						"spec": {"serverName": "offline_srv", "disabled": true},
						"status": "MCP_SERVER_STATUS_DISABLED",
						"tools": [
							{
								"name": "open_offline",
								"_meta": {
									"ui": {"resourceUri": "ui://offline/app.html"},
									"com.google.antigravity/ui": {
										"entrypoints": [{"type": "global", "title": "Offline Skip"}]
									}
								}
							}
						]
					}
				]
			}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil)
	rec := httptest.NewRecorder()
	p.HandleGetPlugins(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp PluginListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if len(resp.UIEntrypoints) != 3 {
		t.Fatalf("expected 3 UI entrypoints (tasks global+aux, cloudflare sidecar, ppt-master aux-only), got %d: %+v", len(resp.UIEntrypoints), resp.UIEntrypoints)
	}

	// Global entrypoints must precede aux_pane-only entrypoints.
	if !resp.UIEntrypoints[0].HasGlobal || !resp.UIEntrypoints[1].HasGlobal || resp.UIEntrypoints[2].HasGlobal {
		t.Fatalf("expected global entrypoints sorted before aux_pane-only: %+v", resp.UIEntrypoints)
	}

	byID := make(map[string]PluginUIEntrypoint, len(resp.UIEntrypoints))
	for _, ep := range resp.UIEntrypoints {
		byID[ep.ID] = ep
	}

	tk, ok := byID["mcp:tasks_tasks:open_tasks"]
	if !ok {
		t.Fatalf("missing tasks MCP App entrypoint: %+v", resp.UIEntrypoints)
	}
	if tk.Kind != "mcp_app" || !tk.HasGlobal || !tk.HasAuxPane || tk.GlobalTitle != "Tasks Board" || tk.AuxPaneTitle != "Tasks Pane" || tk.Title != "Tasks Board" || !tk.HideFloatingComposer || tk.ResourceURI != "ui://tasks/app.html" {
		t.Errorf("tasks entrypoint mismatch: %+v", tk)
	}

	cf, ok := byID["sidecar:cloudflare/d1-studio"]
	if !ok {
		t.Fatalf("missing cloudflare sidecar UI entrypoint: %+v", resp.UIEntrypoints)
	}
	if cf.Kind != "sidecar_web_ui" || !cf.HasGlobal || cf.Title != "Cloudflare D1 Studio" || cf.SidecarID != "cloudflare/d1-studio" {
		t.Errorf("cloudflare sidecar entrypoint mismatch: %+v", cf)
	}

	ppt, ok := byID["mcp:ppt-master-app_ppt-master-ui:open_confirm_ui"]
	if !ok {
		t.Fatalf("missing ppt-master aux_pane-only entrypoint: %+v", resp.UIEntrypoints)
	}
	if ppt.HasGlobal || !ppt.HasAuxPane || ppt.Title != "PPT Master 方案确认" || ppt.ResourceURI != "ui://ppt-master/confirm.html" {
		t.Errorf("ppt-master aux_pane entrypoint mismatch: %+v", ppt)
	}
}
