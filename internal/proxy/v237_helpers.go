package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
)

// truncateGraphemeSafe truncates s to at most maxClusters extended-grapheme-like clusters
// without splitting UTF-8 multi-byte sequences, Emoji ZWJ/skin-tone/flag clusters,
// or non-Latin combining marks (Persian/Urdu/Hindi/Malayalam vowel signs & ZWNJ).
func truncateGraphemeSafe(s string, maxClusters int, suffix string) string {
	if maxClusters <= 0 || s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxClusters {
		return s
	}

	isClusterExtender := func(r rune) bool {
		// Combining marks (Mn, Mc, Me): Devanagari/Malayalam/Arabic/Persian vowel signs, etc.
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Me, r) {
			return true
		}
		// Variation selectors, ZWJ, ZWNJ, skin tone modifiers, tag characters.
		switch {
		case r == 0x200C || r == 0x200D || r == 0xFE0E || r == 0xFE0F || r == 0x20E3:
			return true
		case r >= 0x1F3FB && r <= 0x1F3FF:
			return true
		case r >= 0xE0020 && r <= 0xE007F:
			return true
		}
		return false
	}
	isRegionalIndicator := func(r rune) bool {
		return r >= 0x1F1E6 && r <= 0x1F1FF
	}

	clusters := 0
	cutIdx := len(runes)
	i := 0
	for i < len(runes) {
		if clusters == maxClusters {
			cutIdx = i
			break
		}
		start := i
		i++
		// Pair up Regional Indicator flags (e.g. 🇨🇳).
		if isRegionalIndicator(runes[start]) && i < len(runes) && isRegionalIndicator(runes[i]) {
			i++
		}
		for i < len(runes) {
			r := runes[i]
			if r == 0x200D { // ZWJ joins the next base rune into the same emoji/ligature cluster.
				i++
				if i < len(runes) {
					i++
				}
				continue
			}
			if isClusterExtender(r) {
				i++
				continue
			}
			break
		}
		clusters++
	}
	if cutIdx >= len(runes) {
		return s
	}
	return strings.TrimRightFunc(string(runes[:cutIdx]), unicode.IsSpace) + suffix
}

// AdminControlsSnapshot mirrors the subset of Antigravity 2.37.0 FetchAdminControlsResponse
// enforced on mobile/web clients (marketplace/plugin availability & permission preset locks).
type AdminControlsSnapshot struct {
	Applicable                bool   `json:"applicable,omitempty"`
	PluginsDisabled           bool   `json:"pluginsDisabled,omitempty"`
	MarketplaceDisabled       bool   `json:"marketplaceDisabled,omitempty"`
	PermissionPresetLocked    bool   `json:"permissionPresetLocked,omitempty"`
	MaxPermissionPreset       string `json:"maxPermissionPreset,omitempty"`
	MaxRemotePermissionPreset string `json:"maxRemotePermissionPreset,omitempty"`
	RemoteControlEnabled      *bool  `json:"remoteControlEnabled,omitempty"`
	RemoteAgentsEnabled       *bool  `json:"remoteAgentsEnabled,omitempty"`
}

const adminControlsCacheTTL = 30 * time.Second

type adminControlsCacheEntry struct {
	fetchedAt time.Time
	port      int
	snapshot  AdminControlsSnapshot
}

var (
	adminControlsMu    sync.RWMutex
	adminControlsCache = make(map[*Proxy]adminControlsCacheEntry)
)

// fetchAdminControls queries Antigravity 2.37+ FetchAdminControls with a short per-Proxy cache.
// Failures fail open (zero snapshot) so older Antigravity versions without enterprise policies keep working.
func (p *Proxy) fetchAdminControls(ctx context.Context) AdminControlsSnapshot {
	if p == nil {
		return AdminControlsSnapshot{}
	}
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return AdminControlsSnapshot{}
	}

	adminControlsMu.RLock()
	priorEntry, hadPrior := adminControlsCache[p]
	if hadPrior && priorEntry.port == port && time.Since(priorEntry.fetchedAt) < adminControlsCacheTTL {
		snap := priorEntry.snapshot
		adminControlsMu.RUnlock()
		return snap
	}
	adminControlsMu.RUnlock()

	baseCtx := ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	// Detach caller cancellation so an aborted client request cannot poison the shared policy cache.
	qctx, cancel := context.WithTimeout(context.WithoutCancel(baseCtx), 1500*time.Millisecond)
	defer cancel()
	body, status, err := p.callUpstreamRPC(qctx, "FetchAdminControls", map[string]interface{}{})
	var snap AdminControlsSnapshot
	shouldCache := false
	if err == nil && status == http.StatusOK && len(body) > 0 {
		var raw struct {
			AdminControlsApplicable bool `json:"adminControlsApplicable"`
			PluginControls          *struct {
				PluginsDisabled     bool `json:"pluginsDisabled"`
				MarketplaceDisabled bool `json:"marketplaceDisabled"`
			} `json:"pluginControls"`
			AgentControls *struct {
				PermissionPresetLocked    bool   `json:"permissionPresetLocked"`
				MaxPermissionPreset       string `json:"maxPermissionPreset"`
				MaxRemotePermissionPreset string `json:"maxRemotePermissionPreset"`
			} `json:"agentControls"`
			FeatureControls *struct {
				RemoteControlEnabled *bool `json:"remoteControlEnabled"`
				RemoteAgentsEnabled  *bool `json:"remoteAgentsEnabled"`
			} `json:"featureControls"`
		}
		if json.Unmarshal(body, &raw) == nil {
			snap.Applicable = raw.AdminControlsApplicable
			if raw.PluginControls != nil {
				snap.PluginsDisabled = raw.PluginControls.PluginsDisabled
				snap.MarketplaceDisabled = raw.PluginControls.MarketplaceDisabled
			}
			if raw.AgentControls != nil {
				snap.PermissionPresetLocked = raw.AgentControls.PermissionPresetLocked
				snap.MaxPermissionPreset = strings.TrimSpace(raw.AgentControls.MaxPermissionPreset)
				snap.MaxRemotePermissionPreset = strings.TrimSpace(raw.AgentControls.MaxRemotePermissionPreset)
			}
			if raw.FeatureControls != nil {
				snap.RemoteControlEnabled = raw.FeatureControls.RemoteControlEnabled
				snap.RemoteAgentsEnabled = raw.FeatureControls.RemoteAgentsEnabled
			}
			shouldCache = true
		}
	} else if err == nil && isUnimplementedRPCResponse(status, body) {
		// Definitive older Antigravity version without enterprise FetchAdminControls.
		shouldCache = true
	}

	if !shouldCache {
		if hadPrior && priorEntry.port == port {
			return priorEntry.snapshot
		}
		return AdminControlsSnapshot{}
	}

	adminControlsMu.Lock()
	if len(adminControlsCache) > 32 {
		adminControlsCache = make(map[*Proxy]adminControlsCacheEntry)
	}
	adminControlsCache[p] = adminControlsCacheEntry{
		fetchedAt: time.Now(),
		port:      port,
		snapshot:  snap,
	}
	adminControlsMu.Unlock()
	return snap
}

func invalidateAdminControlsCache(p *Proxy) {
	adminControlsMu.Lock()
	delete(adminControlsCache, p)
	adminControlsMu.Unlock()
}

// permissionPresetRank orders canonical presets from most restrictive (0) to most permissive (3).
func permissionPresetRank(mode string) int {
	switch normalizeCascadePermissionMode(mode) {
	case "strict":
		return 0
	case "default":
		return 1
	case "auto":
		return 2
	case "turbo":
		return 3
	default:
		return -1
	}
}

// isBrowserUploadPermissionTarget reports whether a custom permission target is an upstream
// built-in browser file upload approval ("browser_upload:<origin>:<files>").
// Upstream uploadPermissionRequester rejects any edited_target and any scope beyond ONCE (1).
func isBrowserUploadPermissionTarget(target string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(target)), "browser_upload:")
}

// isBrowserVenuePermissionTarget reports whether a custom permission target is an upstream
// browser venue approval ("browser_venue:<venue>").
// Upstream venuePermissionRequester rejects any edited_target and only accepts ONCE (1) or CONVERSATION (2).
func isBrowserVenuePermissionTarget(target string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(target)), "browser_venue:")
}

// isEditedTargetDisallowedPermission reports whether upstream explicitly rejects any
// edited_target field on PermissionInteraction for this permission target.
func isEditedTargetDisallowedPermission(target string) bool {
	return isBrowserUploadPermissionTarget(target) || isBrowserVenuePermissionTarget(target)
}

// parsePermissionScopeFilter maps upstream PermissionScope enum names (e.g. PERMISSION_SCOPE_ONCE)
// to Multigravity's integer scope levels (1=once, 2=conversation, 3=project/workspace, 4=global).
// In upstream language_server (resolveApprovalScope), one-time approval (scope=1) is always
// permitted when a non-empty filter restricts persistent scopes, and PERMISSION_SCOPE_UNSPECIFIED (0)
// is emitted for non-persistable prompts such as browser_upload (allow one-time only).
func parsePermissionScopeFilter(scopes []string) map[int]bool {
	if len(scopes) == 0 {
		return nil
	}
	allowed := make(map[int]bool, len(scopes)+1)
	recognized := false
	for _, raw := range scopes {
		s := strings.ToUpper(strings.TrimSpace(raw))
		switch {
		case s == "0", strings.Contains(s, "UNSPECIFIED"):
			allowed[1] = true
			recognized = true
		case s == "1", strings.Contains(s, "ONCE"), strings.Contains(s, "THIS_TIME"):
			allowed[1] = true
			recognized = true
		case s == "2", strings.Contains(s, "CONVERSATION"), strings.Contains(s, "SESSION"), strings.Contains(s, "CASCADE"):
			allowed[1] = true
			allowed[2] = true
			recognized = true
		case s == "3", s == "5", strings.Contains(s, "PROJECT"), strings.Contains(s, "WORKSPACE"):
			allowed[1] = true
			allowed[3] = true
			recognized = true
		case s == "4", strings.Contains(s, "GLOBAL"), strings.Contains(s, "ALWAYS"), strings.Contains(s, "USER"):
			allowed[1] = true
			allowed[4] = true
			recognized = true
		}
	}
	if !recognized {
		return nil
	}
	return allowed
}

// filterPermissionOptionsByScope enforces Antigravity 2.37.0 PermissionInteractionSpec.approvalScopeFilter
// so admin-blocked Always allow scopes are never shown or offered to mobile/web clients.
func filterPermissionOptionsByScope(pi *PendingInteraction, scopeFilter []string) {
	if pi == nil || len(pi.Options) == 0 {
		return
	}
	allowed := parsePermissionScopeFilter(scopeFilter)
	if len(allowed) == 0 {
		return
	}
	filtered := make([]InteractionOption, 0, len(pi.Options))
	nextID := 1
	for _, opt := range pi.Options {
		if opt.IsDeny || allowed[opt.Scope] {
			opt.ID = string(rune('0' + nextID))
			if nextID >= 10 {
				opt.ID = jsonNumberID(nextID)
			}
			nextID++
			filtered = append(filtered, opt)
		}
	}
	if len(filtered) > 0 {
		pi.Options = filtered
		pi.DefaultOptionID = filtered[0].ID
	}
}

func jsonNumberID(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
