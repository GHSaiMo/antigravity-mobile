package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/logx"
)

// PluginItem represents an installed or available plugin.
type PluginItem struct {
	ID                 string   `json:"id"`
	CatalogID          string   `json:"catalogId,omitempty"`
	Name               string   `json:"name"`
	Description        string   `json:"description,omitempty"`
	Version            string   `json:"version,omitempty"`
	Enabled                bool     `json:"enabled"`
	Installed              bool     `json:"installed"`
	NeedsReview            bool     `json:"needsReview,omitempty"`
	HasHooks               bool     `json:"hasHooks,omitempty"`
	HooksJSON              string   `json:"hooksJson,omitempty"`
	BlockedByOrgPolicy     bool     `json:"blockedByOrgPolicy,omitempty"`
	Kind               string   `json:"kind,omitempty"`
	Icon               string   `json:"icon,omitempty"`
	AuthStatus         string   `json:"authStatus,omitempty"`
	AuthAction         string   `json:"authAction,omitempty"`
	AuthPlugin         string   `json:"authPlugin,omitempty"`
	AuthProvider       string   `json:"authProvider,omitempty"`
	AuthMcpServer          string   `json:"authMcpServer,omitempty"`
	AuthReason             string   `json:"authReason,omitempty"`
	Accounts               []string `json:"accounts,omitempty"`
	UpdateAvailableVersion string   `json:"updateAvailableVersion,omitempty"`
	UpdateCatalogID        string   `json:"updateCatalogId,omitempty"`
	WebUISidecarID         string   `json:"webUiSidecarId,omitempty"`
	WebUILabel             string   `json:"webUiLabel,omitempty"`
}

// PluginUpdateItem represents an available Marketplace upgrade for an installed plugin (Antigravity 2.41+).
type PluginUpdateItem struct {
	ID                 string   `json:"id"`
	PluginID           string   `json:"pluginId"`
	CatalogID          string   `json:"catalogId,omitempty"`
	Name               string   `json:"name"`
	Description        string   `json:"description,omitempty"`
	InstalledVersion   string   `json:"installedVersion,omitempty"`
	AvailableVersion   string   `json:"availableVersion,omitempty"`
	Kind               string   `json:"kind,omitempty"`
	Logo               string   `json:"logo,omitempty"`
	OwningBundleNames  []string `json:"owningBundleNames,omitempty"`
	AddedMemberNames   []string `json:"addedMemberNames,omitempty"`
	RemovedMemberNames []string `json:"removedMemberNames,omitempty"`
}

// PluginAutoUpdateItem represents a recently auto-updated Marketplace plugin (Antigravity 2.41+).
type PluginAutoUpdateItem struct {
	ID              string   `json:"id"`
	PluginID        string   `json:"pluginId"`
	CustomizationID string   `json:"customizationId,omitempty"`
	DisplayName     string   `json:"displayName"`
	Logo            string   `json:"logo,omitempty"`
	PreviousVersion string   `json:"previousVersion,omitempty"`
	NewVersion      string   `json:"newVersion,omitempty"`
	Kind            string   `json:"kind,omitempty"`
	BundleNames     []string `json:"bundleNames,omitempty"`
	UpdatedAtUnixMs int64    `json:"updatedAtUnixMs,omitempty"`
	NeedsSetup      bool     `json:"needsSetup,omitempty"`
}

// PluginAuthAccountInfo represents one connected account under a plugin auth provider.
type PluginAuthAccountInfo struct {
	AccountID       string `json:"accountId"`
	Alias           string `json:"alias,omitempty"`
	Identity        string `json:"identity,omitempty"`
	Label           string `json:"label,omitempty"`
	IsDefault       bool   `json:"isDefault,omitempty"`
	NeedsAuth       bool   `json:"needsAuth,omitempty"`
	NeedsAuthReason string `json:"needsAuthReason,omitempty"`
}

// PluginAuthProvider represents a normalised plugin authentication provider entry.
type PluginAuthProvider struct {
	ID                string                  `json:"id"`
	Name              string                  `json:"name"`
	SignedIn          bool                    `json:"signedIn"`
	Plugin            string                  `json:"plugin,omitempty"`
	Provider          string                  `json:"provider,omitempty"`
	Identity          string                  `json:"identity,omitempty"`
	NeedsAuth         bool                    `json:"needsAuth,omitempty"`
	NeedsAuthReason   string                  `json:"needsAuthReason,omitempty"`
	LastSignInError   string                  `json:"lastSignInError,omitempty"`
	SetupURL          string                  `json:"setupUrl,omitempty"`
	SetupInstructions string                  `json:"setupInstructions,omitempty"`
	SignInPending     bool                    `json:"signInPending,omitempty"`
	Accounts          []PluginAuthAccountInfo `json:"accounts,omitempty"`
}

// PluginPermissionGrant represents one persisted plugin permission grant (Antigravity 2.35+).
type PluginPermissionGrant struct {
	Grant        string `json:"grant"`
	PluginID     string `json:"pluginId,omitempty"`
	Plugin       string `json:"plugin,omitempty"`
	Description  string `json:"description,omitempty"`
	Action       string `json:"action,omitempty"`
	ActionLabel  string `json:"actionLabel,omitempty"`
	ResourceName string `json:"resourceName,omitempty"`
	AnyResource  bool   `json:"anyResource,omitempty"`
	Scope        string `json:"scope,omitempty"`
	ProjectID    string `json:"projectId,omitempty"`
	ProjectName  string `json:"projectName,omitempty"`
}

// PluginUIEntrypoint represents a launchable UI plugin surface discovered from either
// an MCP App tool's `_meta["com.google.antigravity/ui"].entrypoints` (`global` and/or
// `aux_pane`) or an enabled Web UI sidecar plugin.
type PluginUIEntrypoint struct {
	ID                   string `json:"id"`
	Kind                 string `json:"kind"` // "mcp_app" | "sidecar_web_ui"
	PluginID             string `json:"pluginId,omitempty"`
	PluginName           string `json:"pluginName,omitempty"`
	ServerName           string `json:"serverName,omitempty"`
	ToolName             string `json:"toolName,omitempty"`
	ResourceURI          string `json:"resourceUri,omitempty"`
	SidecarID            string `json:"sidecarId,omitempty"`
	Title                string `json:"title"`
	Description          string `json:"description,omitempty"`
	HasGlobal            bool   `json:"hasGlobal"`
	HasAuxPane           bool   `json:"hasAuxPane"`
	GlobalTitle          string `json:"globalTitle,omitempty"`
	AuxPaneTitle         string `json:"auxPaneTitle,omitempty"`
	HideFloatingComposer bool   `json:"hideFloatingComposer,omitempty"`
}

// PluginListResponse is returned by GET /gateway/plugins.
type PluginListResponse struct {
	Plugins                 []PluginItem            `json:"plugins"`
	Providers               []PluginAuthProvider    `json:"providers,omitempty"`
	PermissionGrants        []PluginPermissionGrant `json:"permissionGrants,omitempty"`
	Updates                 []PluginUpdateItem      `json:"updates,omitempty"`
	RecentAutoUpdates       []PluginAutoUpdateItem  `json:"recentAutoUpdates,omitempty"`
	UIEntrypoints           []PluginUIEntrypoint    `json:"uiEntrypoints,omitempty"`
	AdminControlsApplicable bool                    `json:"adminControlsApplicable,omitempty"`
	MarketplaceDisabled     bool                    `json:"marketplaceDisabled,omitempty"`
	PluginsDisabled         bool                    `json:"pluginsDisabled,omitempty"`
	OrgPolicyBlockedPlugins []string                `json:"orgPolicyBlockedPlugins,omitempty"`
	OrgPolicyBlockedSkills  []string                `json:"orgPolicyBlockedSkills,omitempty"`
}

// HandleGetPlugins serves GET /gateway/plugins.
func (p *Proxy) HandleGetPlugins(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}

	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}
	if port <= 0 {
		writeJSONError(w, "upstream language_server unavailable", http.StatusServiceUnavailable)
		return
	}

	resp := PayloadPluginsResp{
		Plugins: make([]PluginItem, 0),
	}

	// Query GetSidecars first (or concurrently) to resolve runtime enabled/running state
	// and live Web UI sidecar entrypoints for sidecar-backed plugins.
	type sidecarState struct {
		sidecarID    string
		displayName  string
		pluginPath   string
		status       string
		enabled      bool
		hasEnabled   bool
		hasLiveWebUI bool
	}
	fetchUpstreamJSON := func(method string) ([]byte, bool) {
		u := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/"+method)
		reqUp, err := http.NewRequestWithContext(r.Context(), http.MethodPost, u, strings.NewReader("{}"))
		if err != nil {
			return nil, false
		}
		reqUp.Header.Set("Content-Type", "application/json")
		reqUp.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			reqUp.Header.Set("x-codeium-csrf-token", token)
		}
		resUp, err := p.mediumClient.Do(reqUp)
		if err != nil {
			return nil, false
		}
		defer resUp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resUp.Body, 4<<20))
		return b, resUp.StatusCode >= 200 && resUp.StatusCode < 300
	}

	var (
		scBody, allPluginsBody, authProvidersBody, grantsBody, mcpStatesBody, updatesBody []byte
		okSc, okAll, okAuth, okGrants, okMcp, okUpdates                                   bool
		adminCtrl                                                                         AdminControlsSnapshot
		wg                                                                                sync.WaitGroup
	)
	updatesKnown, updatesSupported := p.hasUpstreamLSRPC("GetMarketplacePluginUpdates")
	fetchUpdates := !updatesKnown || updatesSupported
	wg.Add(6)
	if fetchUpdates {
		wg.Add(1)
	}
	safeGo("plugins.getSidecars", func() {
		defer wg.Done()
		scBody, okSc = fetchUpstreamJSON("GetSidecars")
	})
	safeGo("plugins.getAllPlugins", func() {
		defer wg.Done()
		allPluginsBody, okAll = fetchUpstreamJSON("GetAllPlugins")
	})
	safeGo("plugins.listAuthProviders", func() {
		defer wg.Done()
		authProvidersBody, okAuth = fetchUpstreamJSON("ListPluginAuthProviders")
	})
	safeGo("plugins.listPermissionGrants", func() {
		defer wg.Done()
		grantsBody, okGrants = fetchUpstreamJSON("ListPluginPermissionGrants")
	})
	safeGo("plugins.getMcpServerStates", func() {
		defer wg.Done()
		mcpStatesBody, okMcp = fetchUpstreamJSON("GetMcpServerStates")
	})
	safeGo("plugins.fetchAdminControls", func() {
		defer wg.Done()
		adminCtrl = p.fetchAdminControls(r.Context())
	})
	if fetchUpdates {
		safeGo("plugins.getMarketplacePluginUpdates", func() {
			defer wg.Done()
			updatesBody, okUpdates = fetchUpstreamJSON("GetMarketplacePluginUpdates")
		})
	}
	wg.Wait()
	resp.AdminControlsApplicable = adminCtrl.Applicable
	resp.MarketplaceDisabled = adminCtrl.MarketplaceDisabled
	resp.PluginsDisabled = adminCtrl.PluginsDisabled

	var sidecars []sidecarState
	if okSc {
		var rawSc struct {
			Sidecars []struct {
				SidecarID   string `json:"sidecarId"`
				ID          string `json:"id"`
				Name        string `json:"name"`
				DisplayName string `json:"displayName"`
				Status      string `json:"status"`
				PluginPath  string `json:"pluginPath"`
				WebPort     int    `json:"webPort"`
				WebUIPort   int    `json:"webUiPort"`
				BaseURL     string `json:"baseUrl"`
				WebUIURL    string `json:"webUiUrl"`
				UserConfig  *struct {
					Enabled *bool `json:"enabled"`
				} `json:"userConfig"`
			} `json:"sidecars"`
		}
		if json.Unmarshal(scBody, &rawSc) == nil {
			for _, sc := range rawSc.Sidecars {
				sid := strings.TrimSpace(firstNonEmpty(sc.SidecarID, sc.ID))
				st := sidecarState{
					sidecarID:   sid,
					displayName: strings.TrimSpace(firstNonEmpty(sc.DisplayName, sc.Name)),
					pluginPath:  strings.TrimSpace(sc.PluginPath),
					status:      strings.TrimSpace(sc.Status),
				}
				if sc.UserConfig != nil && sc.UserConfig.Enabled != nil {
					st.hasEnabled = true
					st.enabled = *sc.UserConfig.Enabled
				}
				st.hasLiveWebUI = isLiveWebUISidecar(sid, st.status, st.hasEnabled, st.enabled, sc.WebPort, sc.WebUIPort, sc.BaseURL, sc.WebUIURL)
				sidecars = append(sidecars, st)
			}
		}
	}

	// Parse GetAllPlugins
	var pluginExtraKeys []map[string]bool
	if okAll {
		body := allPluginsBody
		var raw struct {
			Plugins []struct {
				ID            string `json:"id"`
				CatalogID     string `json:"catalogId"`
				Name          string `json:"name"`
				DisplayName   string `json:"displayName"`
				Path          string `json:"path"`
				Description   string `json:"description"`
				Version       string `json:"version"`
				Enabled       *bool  `json:"enabled"`
				Disabled      bool   `json:"disabled"`
				IsGlobal      bool   `json:"isGlobal"`
				IsBuiltin     bool   `json:"isBuiltin"`
				Kind          string `json:"kind"`
				HooksJSON     string `json:"hooksJson"`
				UserConfig    *struct {
					DisabledForReview bool `json:"disabledForReview"`
				} `json:"userConfig"`
				InstalledFrom *struct {
					ID        string   `json:"id"`
					BundleIDs []string `json:"bundleIds"`
				} `json:"installedFrom"`
				Sidecars []struct {
					SidecarID string `json:"sidecarId"`
				} `json:"sidecars"`
			} `json:"plugins"`
			OrgPolicy *struct {
				BlockedPlugins []string `json:"blockedPlugins"`
				BlockedSkills  []string `json:"blockedSkills"`
			} `json:"orgPolicy"`
		}
		if json.Unmarshal(body, &raw) == nil {
			blockedPluginSet := make(map[string]bool)
			if raw.OrgPolicy != nil {
				for _, bp := range raw.OrgPolicy.BlockedPlugins {
					if trimmed := strings.TrimSpace(bp); trimmed != "" {
						resp.OrgPolicyBlockedPlugins = append(resp.OrgPolicyBlockedPlugins, trimmed)
						blockedPluginSet[strings.ToLower(trimmed)] = true
					}
				}
				for _, bs := range raw.OrgPolicy.BlockedSkills {
					if trimmed := strings.TrimSpace(bs); trimmed != "" {
						resp.OrgPolicyBlockedSkills = append(resp.OrgPolicyBlockedSkills, trimmed)
					}
				}
			}
			seenPlugins := make(map[string]bool, len(raw.Plugins))
			for idx, pl := range raw.Plugins {
				pid := strings.TrimSpace(pl.ID)
				if pid == "" {
					pid = strings.TrimSpace(pl.Name)
				}
				if pid == "" {
					pid = fmt.Sprintf("plugin-%d", idx)
				}
				if seenPlugins[pid] {
					base := pid
					for n := 2; seenPlugins[pid]; n++ {
						pid = fmt.Sprintf("%s-%d", base, n)
					}
				}
				seenPlugins[pid] = true

				displayName := strings.TrimSpace(pl.DisplayName)
				if displayName == "" {
					displayName = strings.TrimSpace(pl.Name)
				}
				if displayName == "" {
					displayName = pid
				}
				kind := strings.TrimSpace(pl.Kind)
				if kind == "" {
					if pl.IsBuiltin {
						kind = "builtin"
					} else if pl.IsGlobal {
						kind = "global"
					}
				}

				// Match sidecars belonging to this plugin to resolve both implicit enabled state
				// and any live Web UI sidecar entrypoint.
				var matchedSidecars []sidecarState
				if len(sidecars) > 0 {
					pluginSidecarIDs := make(map[string]bool, len(pl.Sidecars))
					for _, ps := range pl.Sidecars {
						if trimmed := strings.TrimSpace(ps.SidecarID); trimmed != "" {
							pluginSidecarIDs[trimmed] = true
						}
					}
					for _, sc := range sidecars {
						matches := pluginSidecarIDs[sc.sidecarID] ||
							(pl.Path != "" && sc.pluginPath == pl.Path) ||
							(pl.Name != "" && (sc.sidecarID == pl.Name || strings.HasPrefix(sc.sidecarID, pl.Name+"/")))
						if matches {
							matchedSidecars = append(matchedSidecars, sc)
						}
					}
				}

				// Determine enabled state: GetAllPlugins omits "enabled" when active
				// and exposes sidecar runtime/userConfig state via GetSidecars.
				enabled := !pl.Disabled
				if !pl.Disabled && pl.Enabled != nil {
					enabled = *pl.Enabled
				} else if !pl.Disabled && len(matchedSidecars) > 0 {
					anyActive := false
					for _, sc := range matchedSidecars {
						if (sc.hasEnabled && sc.enabled) || isActiveSidecarStatus(sc.status) {
							anyActive = true
							break
						}
					}
					enabled = anyActive
				}

				needsReview := pl.Disabled && pl.UserConfig != nil && pl.UserConfig.DisabledForReview
				hooksJSON := strings.TrimSpace(pl.HooksJSON)
				hasHooks := hooksJSON != "" && hooksJSON != "{}" && hooksJSON != "null"
				if len(hooksJSON) > 16*1024 {
					hooksJSON = truncateUTF8Head(hooksJSON, 16*1024)
				}

				catalogID := strings.TrimSpace(pl.CatalogID)
				if catalogID == "" && pl.InstalledFrom != nil {
					catalogID = strings.TrimSpace(pl.InstalledFrom.ID)
				}
				blockedByOrg := blockedPluginSet[strings.ToLower(pid)] ||
					(catalogID != "" && blockedPluginSet[strings.ToLower(catalogID)]) ||
					(pl.Name != "" && blockedPluginSet[strings.ToLower(strings.TrimSpace(pl.Name))])
				if blockedByOrg {
					enabled = false
				}

				// Expose first running Web UI sidecar for non-swarm enabled plugins so mobile/web
				// clients can generalize the Plugins tab "Open Board" button without extra RPCs.
				var webUISidecarID, webUILabel string
				isSwarmPlugin := strings.EqualFold(pid, "swarm") || strings.EqualFold(strings.TrimSpace(pl.Name), "swarm")
				if enabled && !blockedByOrg && !needsReview && !isSwarmPlugin {
					for _, sc := range matchedSidecars {
						if !sc.hasLiveWebUI {
							continue
						}
						firstSeg := sc.sidecarID
						if slash := strings.IndexByte(firstSeg, '/'); slash >= 0 {
							firstSeg = firstSeg[:slash]
						}
						if strings.EqualFold(firstSeg, "swarm") || strings.EqualFold(firstSeg, "swarm_board") {
							continue
						}
						webUISidecarID = sc.sidecarID
						webUILabel = sc.displayName
						break
					}
				}

				resp.Plugins = append(resp.Plugins, PluginItem{
					ID:                 pid,
					CatalogID:          catalogID,
					Name:               displayName,
					Description:        pl.Description,
					Version:            pl.Version,
					Enabled:            enabled,
					Installed:          true,
					NeedsReview:        needsReview,
					HasHooks:           hasHooks,
					HooksJSON:          hooksJSON,
					BlockedByOrgPolicy: blockedByOrg,
					Kind:               kind,
					WebUISidecarID:     webUISidecarID,
					WebUILabel:         webUILabel,
				})
				pluginExtraKeys = append(pluginExtraKeys, buildPluginKeySet(pid, catalogID, pl.Name, displayName, pl.Path))
			}
		}
	}

	// Parse ListPluginAuthProviders
	if okAuth {
		body := authProvidersBody
		// Antigravity 2.28.1+ returns {plugin, provider, connected, identity, accounts}.
		// Older builds used {id, name, signedIn}. Accept both shapes, then normalise:
		// the mobile clients treat the provider id as a list key (Android LazyColumn
		// keys must be unique), so it has to be non-empty and unique even if upstream
		// omits every identifying field.
		var rawAuth struct {
			Providers []struct {
				ID                string                  `json:"id"`
				Name              string                  `json:"name"`
				DisplayName       string                  `json:"displayName"`
				SignedIn          bool                    `json:"signedIn"`
				Plugin            string                  `json:"plugin"`
				PluginID          string                  `json:"pluginId"`
				PluginName        string                  `json:"pluginName"`
				Provider          string                  `json:"provider"`
				Connected         bool                    `json:"connected"`
				Identity          string                  `json:"identity"`
				NeedsAuth         bool                    `json:"needsAuth"`
				NeedsAuthReason   string                  `json:"needsAuthReason"`
				LastSignInError   string                  `json:"lastSignInError"`
				SetupURL          string                  `json:"setupUrl"`
				SetupInstructions string                  `json:"setupInstructions"`
				SignInPending     bool                    `json:"signInPending"`
				Accounts          []PluginAuthAccountInfo `json:"accounts"`
			} `json:"providers"`
		}
		if json.Unmarshal(body, &rawAuth) == nil {
			seen := make(map[string]bool, len(rawAuth.Providers))
			for i, pv := range rawAuth.Providers {
				plugin := strings.TrimSpace(pv.Plugin)
				if plugin == "" {
					plugin = strings.TrimSpace(pv.PluginID)
				}
				provider := strings.TrimSpace(pv.Provider)
				legacyID := strings.TrimSpace(pv.ID)
				legacyName := strings.TrimSpace(pv.Name)
				displayName := strings.TrimSpace(pv.DisplayName)
				pluginName := strings.TrimSpace(pv.PluginName)

				var id, display string
				if plugin != "" || provider != "" {
					if plugin != "" && provider != "" && !strings.EqualFold(plugin, provider) {
						id = plugin + ":" + provider
					} else if plugin != "" {
						id = plugin
					} else {
						id = provider
					}

					pluginLabel := pluginName
					if pluginLabel == "" {
						pluginLabel = plugin
					}
					if displayName != "" {
						display = displayName
					} else if pluginLabel != "" && provider != "" && !strings.EqualFold(pluginLabel, provider) {
						display = fmt.Sprintf("%s (%s)", pluginLabel, provider)
					} else if pluginLabel != "" {
						display = pluginLabel
					} else {
						display = provider
					}
				} else {
					id = legacyID
					if id == "" {
						id = legacyName
					}
					display = displayName
					if display == "" {
						display = legacyName
					}
					if display == "" {
						display = legacyID
					}
				}

				if id == "" {
					id = fmt.Sprintf("provider-%d", i)
				}
				if seen[id] {
					base := id
					for n := 2; seen[id]; n++ {
						id = fmt.Sprintf("%s-%d", base, n)
					}
				}
				seen[id] = true

				if display == "" {
					display = id
				}

				resp.Providers = append(resp.Providers, PluginAuthProvider{
					ID:                id,
					Name:              display,
					SignedIn:          pv.Connected || pv.SignedIn,
					Plugin:            plugin,
					Provider:          provider,
					Identity:          strings.TrimSpace(pv.Identity),
					NeedsAuth:         pv.NeedsAuth,
					NeedsAuthReason:   strings.TrimSpace(pv.NeedsAuthReason),
					LastSignInError:   strings.TrimSpace(pv.LastSignInError),
					SetupURL:          sanitizeExternalHTTPURL(pv.SetupURL),
					SetupInstructions: strings.TrimSpace(pv.SetupInstructions),
					SignInPending:     pv.SignInPending,
					Accounts:          pv.Accounts,
				})
			}
		}
	}

	// Parse ListPluginPermissionGrants (Antigravity 2.35+; absent on older servers)
	if okGrants && len(grantsBody) > 2 {
		var rawGrants struct {
			Grants []PluginPermissionGrant `json:"grants"`
		}
		if json.Unmarshal(grantsBody, &rawGrants) == nil && len(rawGrants.Grants) > 0 {
			for _, g := range rawGrants.Grants {
				g.Grant = strings.TrimSpace(g.Grant)
				if g.Grant == "" {
					continue
				}
				g.PluginID = strings.TrimSpace(g.PluginID)
				g.Plugin = strings.TrimSpace(g.Plugin)
				if g.Plugin == "" {
					g.Plugin = g.PluginID
				}
				g.Description = strings.TrimSpace(g.Description)
				g.Action = strings.TrimSpace(g.Action)
				g.ActionLabel = strings.TrimSpace(g.ActionLabel)
				g.ResourceName = strings.TrimSpace(g.ResourceName)
				g.Scope = strings.TrimSpace(g.Scope)
				g.ProjectID = strings.TrimSpace(g.ProjectID)
				g.ProjectName = strings.TrimSpace(g.ProjectName)
				resp.PermissionGrants = append(resp.PermissionGrants, g)
			}
		}
	}

	// Parse GetMarketplacePluginUpdates (Antigravity 2.41+; absent on older servers)
	if okUpdates && len(updatesBody) > 2 {
		resp.Updates, resp.RecentAutoUpdates = parseMarketplacePluginUpdates(updatesBody)
		if len(resp.Updates) > 0 && len(resp.Plugins) > 0 {
			enrichPluginUpdateStatus(resp.Plugins, pluginExtraKeys, resp.Updates)
		}
	}

	if len(resp.Plugins) > 0 {
		enrichPluginAuthStatus(resp.Plugins, pluginExtraKeys, resp.Providers, mcpStatesBody, okMcp)
	}
	resp.UIEntrypoints = collectPluginUIEntrypoints(resp.Plugins, pluginExtraKeys, mcpStatesBody, okMcp)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func parseMarketplacePluginUpdates(raw []byte) ([]PluginUpdateItem, []PluginAutoUpdateItem) {
	var doc struct {
		Updates []struct {
			PluginID         string `json:"pluginId"`
			InstalledVersion string `json:"installedVersion"`
			Customization    *struct {
				ID          string          `json:"id"`
				Name        string          `json:"name"`
				DisplayName string          `json:"displayName"`
				Description string          `json:"description"`
				Version     string          `json:"version"`
				Kind        string          `json:"kind"`
				Logo        string          `json:"logo"`
				Plugin      json.RawMessage `json:"plugin"`
				Skill       json.RawMessage `json:"skill"`
				Bundle      json.RawMessage `json:"bundle"`
			} `json:"customization"`
			OwningBundleNames  []string `json:"owningBundleNames"`
			AddedMemberNames   []string `json:"addedMemberNames"`
			RemovedMemberNames []string `json:"removedMemberNames"`
		} `json:"updates"`
		RecentAutoUpdates []struct {
			ID              string          `json:"id"`
			PluginID        string          `json:"pluginId"`
			CustomizationID string          `json:"customizationId"`
			DisplayName     string          `json:"displayName"`
			Logo            string          `json:"logo"`
			PreviousVersion string          `json:"previousVersion"`
			NewVersion      string          `json:"newVersion"`
			Kind            string          `json:"kind"`
			BundleNames     []string        `json:"bundleNames"`
			UpdatedAtUnixMs json.RawMessage `json:"updatedAtUnixMs"`
			NeedsSetup      bool            `json:"needsSetup"`
		} `json:"recentAutoUpdates"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil
	}
	var updates []PluginUpdateItem
	seenUpdate := make(map[string]bool, len(doc.Updates))
	for _, u := range doc.Updates {
		pluginID := strings.TrimSpace(u.PluginID)
		var catalogID, name, desc, availVer, kind, logo string
		if u.Customization != nil {
			catalogID = strings.TrimSpace(u.Customization.ID)
			name = firstNonEmpty(strings.TrimSpace(u.Customization.DisplayName), strings.TrimSpace(u.Customization.Name))
			desc = strings.TrimSpace(u.Customization.Description)
			availVer = strings.TrimSpace(u.Customization.Version)
			kind = detectMarketplaceKind(catalogID, u.Customization.Kind, u.Customization.Plugin, u.Customization.Skill, u.Customization.Bundle)
			logo = strings.TrimSpace(u.Customization.Logo)
		}
		itemID := firstNonEmpty(catalogID, pluginID)
		if itemID == "" || seenUpdate[itemID] {
			continue
		}
		seenUpdate[itemID] = true
		if name == "" {
			name = firstNonEmpty(pluginBaseSegment(pluginID), pluginBaseSegment(catalogID), itemID)
		}
		if pluginID == "" {
			pluginID = itemID
		}
		updates = append(updates, PluginUpdateItem{
			ID:                 itemID,
			PluginID:           pluginID,
			CatalogID:          catalogID,
			Name:               name,
			Description:        desc,
			InstalledVersion:   strings.TrimSpace(u.InstalledVersion),
			AvailableVersion:   availVer,
			Kind:               kind,
			Logo:               logo,
			OwningBundleNames:  u.OwningBundleNames,
			AddedMemberNames:   u.AddedMemberNames,
			RemovedMemberNames: u.RemovedMemberNames,
		})
	}
	var recent []PluginAutoUpdateItem
	for _, a := range doc.RecentAutoUpdates {
		id := firstNonEmpty(strings.TrimSpace(a.ID), strings.TrimSpace(a.CustomizationID), strings.TrimSpace(a.PluginID))
		if id == "" {
			continue
		}
		displayName := firstNonEmpty(strings.TrimSpace(a.DisplayName), pluginBaseSegment(a.PluginID), pluginBaseSegment(a.CustomizationID), id)
		recent = append(recent, PluginAutoUpdateItem{
			ID:              id,
			PluginID:        strings.TrimSpace(a.PluginID),
			CustomizationID: strings.TrimSpace(a.CustomizationID),
			DisplayName:     displayName,
			Logo:            strings.TrimSpace(a.Logo),
			PreviousVersion: strings.TrimSpace(a.PreviousVersion),
			NewVersion:      strings.TrimSpace(a.NewVersion),
			Kind:            strings.TrimSpace(a.Kind),
			BundleNames:     a.BundleNames,
			UpdatedAtUnixMs: parseFlexibleInt64(a.UpdatedAtUnixMs),
			NeedsSetup:      a.NeedsSetup,
		})
	}
	return updates, recent
}

func enrichPluginUpdateStatus(plugins []PluginItem, keySets []map[string]bool, updates []PluginUpdateItem) {
	if len(plugins) == 0 || len(updates) == 0 {
		return
	}
	if len(keySets) != len(plugins) {
		keySets = make([]map[string]bool, len(plugins))
		for i, pl := range plugins {
			keySets[i] = buildPluginKeySet(pl.ID, pl.CatalogID, pl.Name, pl.Name, "")
		}
	}
	for _, u := range updates {
		keys := buildPluginKeySet(u.PluginID, u.CatalogID, u.Name, u.Name, "")
		for i := range plugins {
			matched := false
			for k := range keys {
				if keySets[i][k] {
					matched = true
					break
				}
			}
			if matched {
				if u.AvailableVersion != "" {
					plugins[i].UpdateAvailableVersion = u.AvailableVersion
				}
				if u.CatalogID != "" {
					plugins[i].UpdateCatalogID = u.CatalogID
				} else if u.ID != "" {
					plugins[i].UpdateCatalogID = u.ID
				}
			}
		}
	}
}

func pluginBaseSegment(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/\\")
	if trimmed == "" {
		return ""
	}
	if idx := strings.LastIndexAny(trimmed, "/\\"); idx >= 0 {
		return strings.TrimSpace(trimmed[idx+1:])
	}
	return trimmed
}

func buildPluginKeySet(id, catalogID, rawName, displayName, pluginPath string) map[string]bool {
	keys := make(map[string]bool, 8)
	add := func(v string) {
		if k := strings.ToLower(strings.TrimSpace(v)); k != "" {
			keys[k] = true
		}
	}
	add(id)
	add(pluginBaseSegment(id))
	add(catalogID)
	add(pluginBaseSegment(catalogID))
	add(rawName)
	add(displayName)
	add(pluginBaseSegment(pluginPath))
	return keys
}

func appendUniqueString(dst []string, val string) []string {
	val = strings.TrimSpace(val)
	if val == "" {
		return dst
	}
	for _, existing := range dst {
		if strings.EqualFold(existing, val) {
			return dst
		}
	}
	return append(dst, val)
}

// enrichPluginAuthStatus aggregates plugin-level auth providers (ListPluginAuthProviders)
// and plugin-managed MCP OAuth states (GetMcpServerStates, e.g. Cloudflare MCP) onto each
// PluginItem so clients rendering <plugin-card> or plugin rows can distinguish installed+ready
// plugins from installed plugins awaiting OAuth sign-in.
func enrichPluginAuthStatus(plugins []PluginItem, keySets []map[string]bool, providers []PluginAuthProvider, mcpBody []byte, okMcp bool) {
	if len(plugins) == 0 {
		return
	}
	if len(keySets) != len(plugins) {
		keySets = make([]map[string]bool, len(plugins))
		for i, pl := range plugins {
			keySets[i] = buildPluginKeySet(pl.ID, pl.CatalogID, pl.Name, pl.Name, "")
		}
	}

	// 1. Fold ListPluginAuthProviders into matching plugins.
	for _, pv := range providers {
		pvPlugin := strings.ToLower(strings.TrimSpace(pv.Plugin))
		if pvPlugin == "" {
			if idx := strings.Index(pv.ID, ":"); idx > 0 {
				pvPlugin = strings.ToLower(strings.TrimSpace(pv.ID[:idx]))
			} else {
				pvPlugin = strings.ToLower(strings.TrimSpace(pv.ID))
			}
		}
		if pvPlugin == "" {
			continue
		}
		for i := range plugins {
			if !keySets[i][pvPlugin] {
				continue
			}
			if pv.Identity != "" {
				plugins[i].Accounts = appendUniqueString(plugins[i].Accounts, pv.Identity)
			}
			for _, acc := range pv.Accounts {
				if acc.Identity != "" {
					plugins[i].Accounts = appendUniqueString(plugins[i].Accounts, acc.Identity)
				}
			}
			needsAuth := pv.NeedsAuth || !pv.SignedIn
			if needsAuth {
				plugins[i].AuthStatus = "needs_auth"
				if plugins[i].AuthAction == "" {
					plugins[i].AuthAction = "plugin_auth"
					plugins[i].AuthPlugin = firstNonEmpty(strings.TrimSpace(pv.Plugin), plugins[i].ID)
					plugins[i].AuthProvider = firstNonEmpty(strings.TrimSpace(pv.Provider), strings.TrimSpace(pv.ID))
					plugins[i].AuthReason = firstNonEmpty(strings.TrimSpace(pv.NeedsAuthReason), strings.TrimSpace(pv.LastSignInError))
				}
			} else if plugins[i].AuthStatus == "" {
				plugins[i].AuthStatus = "signed_in"
			}
		}
	}

	// 2. Fold GetMcpServerStates for plugin-bundled MCP servers (e.g. cloudflare_cloudflare).
	if !okMcp || len(mcpBody) <= 2 {
		return
	}
	var rawMcp struct {
		States []struct {
			Spec struct {
				ServerName         string `json:"serverName"`
				Disabled           bool   `json:"disabled"`
				PluginName         string `json:"pluginName"`
				PluginAuthProvider string `json:"pluginAuthProvider"`
			} `json:"spec"`
			Status            string `json:"status"`
			Error             string `json:"error"`
			AuthURL           string `json:"authUrl"`
			HasAuthToken      bool   `json:"hasAuthToken"`
			NeedsPluginSignIn bool   `json:"needsPluginSignIn"`
		} `json:"states"`
	}
	if json.Unmarshal(mcpBody, &rawMcp) != nil {
		return
	}
	for _, s := range rawMcp.States {
		upperStatus := strings.ToUpper(strings.TrimSpace(s.Status))
		if s.Spec.Disabled || upperStatus == "MCP_SERVER_STATUS_DISABLED" || strings.Contains(upperStatus, "DISABLED_BY_ADMIN") {
			continue
		}
		pluginName := strings.ToLower(strings.TrimSpace(s.Spec.PluginName))
		serverName := strings.TrimSpace(s.Spec.ServerName)
		serverLower := strings.ToLower(serverName)
		if pluginName == "" && serverLower == "" {
			continue
		}

		matchedIdx := -1
		for i := range plugins {
			if pluginName != "" {
				if keySets[i][pluginName] {
					matchedIdx = i
					break
				}
			} else {
				for k := range keySets[i] {
					if serverLower == k+"_"+k {
						matchedIdx = i
						break
					}
				}
				if matchedIdx >= 0 {
					break
				}
			}
		}
		if matchedIdx < 0 {
			continue
		}

		mcpNeedsAuth := s.NeedsPluginSignIn || strings.TrimSpace(s.AuthURL) != "" || strings.Contains(upperStatus, "NEEDS_AUTH")
		if mcpNeedsAuth {
			plugins[matchedIdx].AuthStatus = "needs_auth"
			if plugins[matchedIdx].AuthAction == "" {
				if s.NeedsPluginSignIn {
					if prov := strings.TrimSpace(s.Spec.PluginAuthProvider); prov != "" {
						plugins[matchedIdx].AuthAction = "plugin_auth"
						plugins[matchedIdx].AuthPlugin = firstNonEmpty(strings.TrimSpace(s.Spec.PluginName), plugins[matchedIdx].ID)
						plugins[matchedIdx].AuthProvider = prov
						plugins[matchedIdx].AuthReason = strings.TrimSpace(s.Error)
					} else if strings.TrimSpace(s.AuthURL) != "" && serverName != "" {
						plugins[matchedIdx].AuthAction = "mcp_oauth"
						plugins[matchedIdx].AuthMcpServer = serverName
						plugins[matchedIdx].AuthReason = strings.TrimSpace(s.Error)
					} else if plugins[matchedIdx].AuthReason == "" {
						plugins[matchedIdx].AuthReason = strings.TrimSpace(s.Error)
					}
				} else if serverName != "" {
					plugins[matchedIdx].AuthAction = "mcp_oauth"
					plugins[matchedIdx].AuthMcpServer = serverName
					plugins[matchedIdx].AuthReason = strings.TrimSpace(s.Error)
				}
			}
		} else if s.HasAuthToken && plugins[matchedIdx].AuthStatus == "" {
			plugins[matchedIdx].AuthStatus = "signed_in"
		}
	}
}

type PayloadPluginsResp = PluginListResponse

// HandleInstallPlugin serves POST /gateway/plugins/install.
func (p *Proxy) HandleInstallPlugin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}

	var req struct {
		PluginID      string `json:"pluginId"`
		PluginIDAlt   string `json:"id"`
		BundleID      string `json:"bundleId"`
		BundleIDAlt   string `json:"bundle_id"`
		IsUpgrade     bool   `json:"isUpgrade"`
		IsUpgradeAlt  bool   `json:"is_upgrade"`
		CascadeID     string `json:"cascadeId"`
		CascadeIDAlt  string `json:"conversation_id"`
		CascadeIDAlt2 string `json:"conversationId"`
		AutoResume    *bool  `json:"autoResume"`
		AutoResumeAlt *bool  `json:"auto_resume"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	pluginID := strings.TrimSpace(req.PluginID)
	if pluginID == "" {
		pluginID = strings.TrimSpace(req.PluginIDAlt)
	}
	bundleID := strings.TrimSpace(req.BundleID)
	if bundleID == "" {
		bundleID = strings.TrimSpace(req.BundleIDAlt)
	}
	isUpgrade := req.IsUpgrade || req.IsUpgradeAlt
	if req.CascadeID == "" {
		if req.CascadeIDAlt2 != "" {
			req.CascadeID = req.CascadeIDAlt2
		} else {
			req.CascadeID = req.CascadeIDAlt
		}
	}
	autoResume := false
	if req.AutoResume != nil {
		autoResume = *req.AutoResume
	} else if req.AutoResumeAlt != nil {
		autoResume = *req.AutoResumeAlt
	}
	if pluginID == "" {
		writeJSONError(w, "pluginId cannot be empty", http.StatusBadRequest)
		return
	}

	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}
	if port <= 0 {
		writeJSONError(w, "upstream language_server unavailable", http.StatusServiceUnavailable)
		return
	}

	// Enforce enterprise AdminControls when applicable (personal/unavailable accounts fail open).
	if admin := p.fetchAdminControls(r.Context()); admin.Applicable && (admin.PluginsDisabled || admin.MarketplaceDisabled) {
		writeJSONError(w, "plugin installation is disabled by organization administrator", http.StatusForbidden)
		return
	}

	// Antigravity Marketplace installs use LanguageServerService/InstallCustomization.
	// Note: field 1 ("marketplace") is reserved/removed in InstallCustomizationRequest (2.39+),
	// so only send id, optional bundleId, and optional isUpgrade.
	installPayload := map[string]interface{}{
		"id": pluginID,
	}
	if bundleID != "" {
		installPayload["bundleId"] = bundleID
	}
	if isUpgrade {
		installPayload["isUpgrade"] = true
	}
	bodyBytes, _ := json.Marshal(installPayload)

	installURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/InstallCustomization")
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, installURL, bytes.NewReader(bodyBytes))
	if err != nil {
		slog.Warn("[Plugins] failed to build InstallCustomization request", "pluginId", pluginID, "err", logx.SanitizeDiagnosticLine(err.Error()))
		writeJSONError(w, "failed to build install request", http.StatusInternalServerError)
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		upReq.Header.Set("x-codeium-csrf-token", token)
	}

	// Downloading & unpacking a marketplace customization can exceed mediumClient's 10s timeout.
	resp, err := p.trajectoryHTTPClient().Do(upReq)
	if err != nil {
		slog.Warn("[Plugins] InstallCustomization request failed", "pluginId", pluginID, "err", logx.SanitizeDiagnosticLine(err.Error()))
		writeJSONError(w, "install request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode >= 400 {
		msg := extractConnectErrorMessage(respBody, fmt.Sprintf("install failed (%d)", resp.StatusCode))
		writeJSONError(w, msg, resp.StatusCode)
		return
	}

	var upResp struct {
		Success           bool     `json:"success"`
		Message           string   `json:"message"`
		InstallDir        string   `json:"installDir"`
		MemberInstallDirs []string `json:"memberInstallDirs"`
	}
	if err := json.Unmarshal(respBody, &upResp); err != nil {
		writeJSONError(w, "invalid install response from upstream", http.StatusBadGateway)
		return
	}
	uiLang := resolveRequestUILang(r)
	if !upResp.Success {
		errMsg := firstNonEmpty(strings.TrimSpace(upResp.Message), LocalizeAPITextForLang(uiLang, "插件安装失败"))
		writeJSONStatus(w, http.StatusUnprocessableEntity, map[string]interface{}{
			"status":    "error",
			"success":   false,
			"id":        pluginID,
			"pluginId":  pluginID,
			"installed": false,
			"message":   errMsg,
			"error":     errMsg,
		})
		return
	}

	resumed := false
	if autoResume && req.CascadeID != "" {
		time.Sleep(200 * time.Millisecond)
		resumeText := LocalizeAPITextForLang(uiLang, fmt.Sprintf("已成功安装插件 %s，请继续执行。", pluginID))
		if err := p.sendCascadeTextMessage(r.Context(), req.CascadeID, resumeText); err == nil {
			resumed = true
			slog.Info("[Plugins] Auto-resumed conversation after installing plugin", "cascadeId", shortCascadeID(req.CascadeID), "pluginId", pluginID)
		}
	}

	out := map[string]interface{}{
		"status":    "ok",
		"success":   true,
		"id":        pluginID,
		"pluginId":  pluginID,
		"installed": true,
		"resumed":   resumed,
		"message":   firstNonEmpty(strings.TrimSpace(upResp.Message), LocalizeAPITextForLang(uiLang, "插件安装成功")),
	}
	if dir := strings.TrimSpace(upResp.InstallDir); dir != "" {
		out["installDir"] = dir
	}
	if len(upResp.MemberInstallDirs) > 0 {
		out["memberInstallDirs"] = upResp.MemberInstallDirs
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// HandleRevokePluginPermissionGrant serves POST /gateway/plugins/grants/revoke (Antigravity 2.35+).
func (p *Proxy) HandleRevokePluginPermissionGrant(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}
	var req struct {
		Grant     string `json:"grant"`
		Scope     string `json:"scope"`
		ProjectID string `json:"projectId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	req.Grant = strings.TrimSpace(req.Grant)
	req.Scope = strings.TrimSpace(req.Scope)
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	if req.Grant == "" {
		writeJSONError(w, "grant cannot be empty", http.StatusBadRequest)
		return
	}

	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}
	if port <= 0 {
		writeJSONError(w, "upstream language_server unavailable", http.StatusServiceUnavailable)
		return
	}

	payload := map[string]interface{}{
		"grant": req.Grant,
	}
	if req.Scope != "" {
		payload["scope"] = req.Scope
	}
	if req.ProjectID != "" {
		payload["projectId"] = req.ProjectID
	}
	bodyBytes, _ := json.Marshal(payload)

	revokeURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/RevokePluginPermissionGrant")
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, revokeURL, bytes.NewReader(bodyBytes))
	if err != nil {
		slog.Warn("[Plugins] failed to build RevokePluginPermissionGrant request", "err", logx.SanitizeDiagnosticLine(err.Error()))
		writeJSONError(w, "failed to build revoke request", http.StatusInternalServerError)
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		upReq.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(upReq)
	if err != nil {
		slog.Warn("[Plugins] RevokePluginPermissionGrant request failed", "err", logx.SanitizeDiagnosticLine(err.Error()))
		writeJSONError(w, "revoke request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		msg := extractConnectErrorMessage(respBody, fmt.Sprintf("revoke failed (%d)", resp.StatusCode))
		writeJSONError(w, msg, resp.StatusCode)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":    true,
		"grant": req.Grant,
	})
}

// HandleDismissPluginUpdates serves POST /gateway/plugins/updates/dismiss (Antigravity 2.41+).
func (p *Proxy) HandleDismissPluginUpdates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}
	var req struct {
		IDs []string `json:"ids"`
		ID  string   `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	var ids []string
	seen := make(map[string]bool)
	for _, raw := range req.IDs {
		if trimmed := strings.TrimSpace(raw); trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			ids = append(ids, trimmed)
		}
	}
	if trimmed := strings.TrimSpace(req.ID); trimmed != "" && !seen[trimmed] {
		seen[trimmed] = true
		ids = append(ids, trimmed)
	}
	if len(ids) == 0 {
		writeJSONError(w, "ids cannot be empty", http.StatusBadRequest)
		return
	}

	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}
	if port <= 0 {
		writeJSONError(w, "upstream language_server unavailable", http.StatusServiceUnavailable)
		return
	}

	bodyBytes, _ := json.Marshal(map[string]interface{}{"ids": ids})
	dismissURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/DismissMarketplacePluginUpdates")
	upReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, dismissURL, bytes.NewReader(bodyBytes))
	if err != nil {
		slog.Warn("[Plugins] failed to build DismissMarketplacePluginUpdates request", "err", logx.SanitizeDiagnosticLine(err.Error()))
		writeJSONError(w, "failed to build dismiss updates request", http.StatusInternalServerError)
		return
	}
	upReq.Header.Set("Content-Type", "application/json")
	upReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		upReq.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(upReq)
	if err != nil {
		slog.Warn("[Plugins] DismissMarketplacePluginUpdates request failed", "err", logx.SanitizeDiagnosticLine(err.Error()))
		writeJSONError(w, "dismiss updates request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		msg := extractConnectErrorMessage(respBody, fmt.Sprintf("dismiss failed (%d)", resp.StatusCode))
		writeJSONError(w, msg, resp.StatusCode)
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":  true,
		"ids": ids,
	})
}

func isActiveSidecarStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "SIDECAR_STATUS_RUNNING", "RUNNING", "READY", "SIDECAR_STATUS_READY":
		return true
	default:
		return false
	}
}

func isSafeWebUISidecarID(id string) bool {
	if id == "" || len(id) > 128 || strings.HasPrefix(id, "/") || strings.HasSuffix(id, "/") {
		return false
	}
	if strings.ContainsAny(id, "\\\r\n\x00?#@") || strings.Contains(id, "//") {
		return false
	}
	segs := strings.Split(id, "/")
	for i, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
		if i == 0 && strings.HasPrefix(seg, ".") {
			return false
		}
		for _, ch := range seg {
			isValid := (ch >= 'a' && ch <= 'z') ||
				(ch >= 'A' && ch <= 'Z') ||
				(ch >= '0' && ch <= '9') ||
				ch == '.' || ch == '_' || ch == '-'
			if !isValid {
				return false
			}
		}
	}
	return true
}

func extractMcpToolUIResourceURI(meta map[string]interface{}) string {
	if len(meta) == 0 {
		return ""
	}
	if uiObj, ok := meta["ui"].(map[string]interface{}); ok {
		for _, k := range []string{"resourceUri", "resource_uri"} {
			if raw, ok := uiObj[k].(string); ok {
				if trimmed := strings.TrimSpace(raw); strings.HasPrefix(strings.ToLower(trimmed), "ui://") {
					return trimmed
				}
			}
		}
	}
	for _, k := range []string{"ui/resourceUri", "ui/resource_uri"} {
		if raw, ok := meta[k].(string); ok {
			if trimmed := strings.TrimSpace(raw); strings.HasPrefix(strings.ToLower(trimmed), "ui://") {
				return trimmed
			}
		}
	}
	return ""
}

func extractMcpToolUIEntrypoints(meta map[string]interface{}) (hasGlobal bool, globalTitle string, hasAuxPane bool, auxPaneTitle string, hideFloatingComposer bool) {
	if len(meta) == 0 {
		return
	}
	agyUI, ok := meta["com.google.antigravity/ui"].(map[string]interface{})
	if !ok || len(agyUI) == 0 {
		return
	}
	var rawList []interface{}
	if list, ok := agyUI["entrypoints"].([]interface{}); ok {
		rawList = list
	} else if list, ok := agyUI["entryPoints"].([]interface{}); ok {
		rawList = list
	}
	for _, item := range rawList {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		rawType, _ := m["type"].(string)
		rawTitle, _ := m["title"].(string)
		epType := strings.ToLower(strings.TrimSpace(rawType))
		epTitle := strings.TrimSpace(rawTitle)
		switch epType {
		case "global":
			hasGlobal = true
			if epTitle != "" && globalTitle == "" {
				globalTitle = epTitle
			}
		case "aux_pane":
			hasAuxPane = true
			if epTitle != "" && auxPaneTitle == "" {
				auxPaneTitle = epTitle
			}
			if v, ok := m["hideFloatingComposer"].(bool); ok && v {
				hideFloatingComposer = true
			} else if v, ok := m["hide_floating_composer"].(bool); ok && v {
				hideFloatingComposer = true
			}
		}
	}
	return
}

// collectPluginUIEntrypoints aggregates launchable UI plugin entrypoints from:
//  1. Active MCP server tools declaring a valid `ui://` resourceUri and
//     `_meta["com.google.antigravity/ui"].entrypoints` (`global` and/or `aux_pane`);
//  2. Enabled, non-blocked Web UI sidecar plugins (excluding built-in Swarm).
//
// Global-capable entrypoints are ordered ahead of `aux_pane`-only entrypoints.
func collectPluginUIEntrypoints(plugins []PluginItem, keySets []map[string]bool, mcpBody []byte, okMcp bool) []PluginUIEntrypoint {
	if len(keySets) != len(plugins) {
		keySets = make([]map[string]bool, len(plugins))
		for i, pl := range plugins {
			keySets[i] = buildPluginKeySet(pl.ID, pl.CatalogID, pl.Name, pl.Name, "")
		}
	}

	var globalList []PluginUIEntrypoint
	var auxOnlyList []PluginUIEntrypoint
	seenIDs := make(map[string]bool)

	if okMcp && len(mcpBody) > 2 {
		var rawMcp struct {
			States []struct {
				Spec struct {
					ServerName string `json:"serverName"`
					Disabled   bool   `json:"disabled"`
					PluginName string `json:"pluginName"`
				} `json:"spec"`
				Status string `json:"status"`
				Tools  []struct {
					Name        string                 `json:"name"`
					Title       string                 `json:"title"`
					Description string                 `json:"description"`
					Underscore  map[string]interface{} `json:"_meta"`
					Meta        map[string]interface{} `json:"meta"`
				} `json:"tools"`
			} `json:"states"`
		}
		if json.Unmarshal(mcpBody, &rawMcp) == nil {
			for _, st := range rawMcp.States {
				upperStatus := strings.ToUpper(strings.TrimSpace(st.Status))
				if st.Spec.Disabled || upperStatus == "MCP_SERVER_STATUS_DISABLED" || strings.Contains(upperStatus, "DISABLED_BY_ADMIN") {
					continue
				}
				serverName := strings.TrimSpace(st.Spec.ServerName)
				if serverName == "" || len(st.Tools) == 0 {
					continue
				}
				pluginName := strings.TrimSpace(st.Spec.PluginName)
				pluginLower := strings.ToLower(pluginName)
				serverLower := strings.ToLower(serverName)

				matchedIdx := -1
				for i := range plugins {
					if pluginLower != "" {
						if keySets[i][pluginLower] {
							matchedIdx = i
							break
						}
					} else {
						for k := range keySets[i] {
							if serverLower == k+"_"+k || strings.HasPrefix(serverLower, k+"_") {
								matchedIdx = i
								break
							}
						}
						if matchedIdx >= 0 {
							break
						}
					}
				}
				var matchedPluginID, matchedPluginName string
				if matchedIdx >= 0 {
					pl := plugins[matchedIdx]
					if !pl.Enabled || pl.BlockedByOrgPolicy || pl.NeedsReview {
						continue
					}
					matchedPluginID = pl.ID
					matchedPluginName = pl.Name
				} else {
					matchedPluginID = pluginName
					matchedPluginName = pluginName
				}

				for _, tool := range st.Tools {
					toolName := strings.TrimSpace(tool.Name)
					if toolName == "" {
						continue
					}
					meta := tool.Underscore
					if len(meta) == 0 {
						meta = tool.Meta
					}
					resourceURI := extractMcpToolUIResourceURI(meta)
					if resourceURI == "" {
						continue
					}
					hasGlobal, globalTitle, hasAuxPane, auxPaneTitle, hideComposer := extractMcpToolUIEntrypoints(meta)
					if !hasGlobal && !hasAuxPane {
						continue
					}
					epID := "mcp:" + serverName + ":" + toolName
					if seenIDs[epID] {
						continue
					}
					seenIDs[epID] = true
					title := firstNonEmpty(globalTitle, auxPaneTitle, strings.TrimSpace(tool.Title), toolName)
					ep := PluginUIEntrypoint{
						ID:                   epID,
						Kind:                 "mcp_app",
						PluginID:             matchedPluginID,
						PluginName:           matchedPluginName,
						ServerName:           serverName,
						ToolName:             toolName,
						ResourceURI:          resourceURI,
						Title:                title,
						Description:          strings.TrimSpace(tool.Description),
						HasGlobal:            hasGlobal,
						HasAuxPane:           hasAuxPane,
						GlobalTitle:          globalTitle,
						AuxPaneTitle:         auxPaneTitle,
						HideFloatingComposer: hideComposer,
					}
					if hasGlobal {
						globalList = append(globalList, ep)
					} else {
						auxOnlyList = append(auxOnlyList, ep)
					}
				}
			}
		}
	}

	for _, pl := range plugins {
		if !pl.Enabled || pl.BlockedByOrgPolicy || pl.NeedsReview {
			continue
		}
		sid := strings.TrimSpace(pl.WebUISidecarID)
		if sid == "" {
			continue
		}
		epID := "sidecar:" + sid
		if seenIDs[epID] {
			continue
		}
		seenIDs[epID] = true
		title := firstNonEmpty(strings.TrimSpace(pl.WebUILabel), strings.TrimSpace(pl.Name), sid)
		globalList = append(globalList, PluginUIEntrypoint{
			ID:          epID,
			Kind:        "sidecar_web_ui",
			PluginID:    pl.ID,
			PluginName:  pl.Name,
			SidecarID:   sid,
			Title:       title,
			Description: strings.TrimSpace(pl.Description),
			HasGlobal:   true,
			HasAuxPane:  true,
			GlobalTitle: title,
		})
	}

	if len(globalList) == 0 && len(auxOnlyList) == 0 {
		return nil
	}
	out := make([]PluginUIEntrypoint, 0, len(globalList)+len(auxOnlyList))
	out = append(out, globalList...)
	out = append(out, auxOnlyList...)
	return out
}

func isLiveWebUISidecar(
	sidecarID, status string,
	hasEnabled, enabled bool,
	webPort, webUIPort int,
	baseURL, webUIURL string,
) bool {
	if !isSafeWebUISidecarID(sidecarID) {
		return false
	}
	if hasEnabled && !enabled {
		return false
	}
	if trimmedStatus := strings.TrimSpace(status); trimmedStatus != "" && !isActiveSidecarStatus(trimmedStatus) {
		return false
	}
	if (webPort >= 1 && webPort <= 65535) || (webUIPort >= 1 && webUIPort <= 65535) {
		return true
	}
	if rawURL := strings.TrimSpace(firstNonEmpty(baseURL, webUIURL)); rawURL != "" {
		if u, err := url.Parse(rawURL); err == nil &&
			(strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) &&
			isLoopbackHost(u.Hostname()) {
			return true
		}
	}
	return false
}
