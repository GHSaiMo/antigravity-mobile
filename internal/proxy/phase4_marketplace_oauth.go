package proxy

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/logx"
)

// Phase 4: Marketplace search/featured, plugin uninstall, plugin auth account lifecycle,
// MCP OAuth sign-in/complete/disconnect, and safe loopback OAuth callback forwarding.

// MarketplaceItem is a normalized Marketplace catalog entry for mobile clients.
type MarketplaceItem struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Author       string `json:"author,omitempty"`
	Version      string `json:"version,omitempty"`
	Kind         string `json:"kind,omitempty"` // "plugin" | "skill" | "bundle"
	InstallCount int64  `json:"installCount,omitempty"`
	UserCount    int64  `json:"userCount,omitempty"`
	Homepage     string `json:"homepage,omitempty"`
	Repository   string `json:"repository,omitempty"`
	Logo         string `json:"logo,omitempty"`
	Marketplace  string `json:"marketplace,omitempty"`
	Installed    bool   `json:"installed"`
}

func isAuthURLOptionalMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "silent", "completed", "local", "device_code", "device", "api_key":
		return true
	default:
		return false
	}
}

type oauthLoopbackKey struct {
	port int
	path string
}

type oauthLoopbackTargetWithState struct {
	key   oauthLoopbackKey
	state string
}

type oauthLoopbackStateBinding struct {
	requireState bool
	states       map[string]time.Time
}

const (
	oauthLoopbackTargetTTL       = 15 * time.Minute
	oauthLoopbackMaxTargets      = 64
	oauthLoopbackMaxStatesPerKey = 8
)

func normalizeOAuthCallbackPath(rawPath string) string {
	clean := path.Clean("/" + strings.TrimSpace(rawPath))
	if clean != "/" {
		clean = strings.TrimRight(clean, "/")
	}
	return clean
}

func isUnsafeOAuthCallbackPath(u *url.URL) bool {
	if u == nil {
		return true
	}
	lowerRawPath := strings.ToLower(u.RawPath)
	return strings.Contains(u.Path, "..") || strings.ContainsAny(u.Path, "\\\x00\r\n") ||
		strings.ContainsAny(u.RawPath, "\\\x00\r\n") ||
		strings.Contains(lowerRawPath, "%2e") || strings.Contains(lowerRawPath, "%2f") ||
		strings.Contains(lowerRawPath, "%5c") || strings.Contains(lowerRawPath, "%00")
}

// validateExternalOAuthAuthURL verifies that an upstream-supplied OAuth authorization URL
// uses http/https with a valid non-metadata host and no embedded credentials or control chars,
// blocking javascript:/data:/file: XSS or arbitrary URI scheme launches from untrusted MCP/plugin metadata.
func validateExternalOAuthAuthURL(rawAuthURL string) error {
	trimmed := strings.TrimSpace(rawAuthURL)
	if trimmed == "" || len(trimmed) > 8192 || strings.ContainsAny(trimmed, "\r\n\x00") {
		return errors.New("invalid OAuth authorization URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return errors.New("invalid OAuth authorization URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return errors.New("OAuth authorization URL must use http or https")
	}
	if u.User != nil {
		return errors.New("OAuth authorization URL must not contain embedded credentials")
	}
	host := normalizeAIAssistHost(u.Hostname())
	if host == "" || isBlockedMetadataHost(host) || isReservedInvalidHost(host) || isNonCanonicalNumericIPv4Host(host) {
		return errors.New("OAuth authorization URL host is not allowed")
	}
	if ip, ok := parseAIAssistIP(host); ok && isBlockedAIAssistIP(ip) {
		return errors.New("OAuth authorization URL target IP is not allowed")
	}
	return nil
}

func extractLoopbackOAuthTargetsWithState(rawAuthURL string) []oauthLoopbackTargetWithState {
	if validateExternalOAuthAuthURL(rawAuthURL) != nil {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(rawAuthURL))
	if err != nil {
		return nil
	}
	q := u.Query()
	outerState := strings.TrimSpace(q.Get("state"))
	var targets []oauthLoopbackTargetWithState
	for _, key := range []string{"redirect_uri", "redirect_url", "callback", "return_to"} {
		val := strings.TrimSpace(q.Get(key))
		if val == "" {
			continue
		}
		ru, rerr := url.Parse(val)
		if rerr != nil {
			continue
		}
		if !strings.EqualFold(ru.Scheme, "http") || ru.User != nil || isUnsafeOAuthCallbackPath(ru) {
			continue
		}
		h := strings.ToLower(ru.Hostname())
		if h != "127.0.0.1" && h != "localhost" && h != "::1" {
			continue
		}
		portNum, perr := strconv.Atoi(ru.Port())
		if perr != nil || portNum < 1024 || portNum > 65535 {
			continue
		}
		boundState := ""
		if key == "redirect_uri" && outerState != "" && strings.TrimSpace(ru.Query().Get("state")) == "" {
			boundState = outerState
		}
		targets = append(targets, oauthLoopbackTargetWithState{
			key: oauthLoopbackKey{
				port: portNum,
				path: normalizeOAuthCallbackPath(ru.Path),
			},
			state: boundState,
		})
	}
	return targets
}

func extractLoopbackOAuthTargets(rawAuthURL string) []oauthLoopbackKey {
	withState := extractLoopbackOAuthTargetsWithState(rawAuthURL)
	if len(withState) == 0 {
		return nil
	}
	out := make([]oauthLoopbackKey, 0, len(withState))
	for _, t := range withState {
		out = append(out, t.key)
	}
	return out
}

func (p *Proxy) oauthNow() time.Time {
	if p != nil && p.oauthLoopbackNow != nil {
		return p.oauthLoopbackNow()
	}
	return time.Now()
}

func (p *Proxy) registerLoopbackOAuthTargetsFromAuthURL(rawAuthURL string) {
	if p == nil {
		return
	}
	targets := extractLoopbackOAuthTargetsWithState(rawAuthURL)
	if len(targets) == 0 {
		return
	}
	now := p.oauthNow()
	expiresAt := now.Add(oauthLoopbackTargetTTL)

	p.oauthLoopbackMu.Lock()
	defer p.oauthLoopbackMu.Unlock()
	if p.oauthLoopbackTargets == nil {
		p.oauthLoopbackTargets = make(map[oauthLoopbackKey]time.Time)
	}
	if p.oauthLoopbackStates == nil {
		p.oauthLoopbackStates = make(map[oauthLoopbackKey]*oauthLoopbackStateBinding)
	}
	for k, exp := range p.oauthLoopbackTargets {
		if !now.Before(exp) {
			delete(p.oauthLoopbackTargets, k)
			delete(p.oauthLoopbackStates, k)
		}
	}
	for k := range p.oauthLoopbackStates {
		if _, ok := p.oauthLoopbackTargets[k]; !ok {
			delete(p.oauthLoopbackStates, k)
		}
	}
	for _, target := range targets {
		if p.isProtectedLocalPort(target.key.port, "") {
			continue
		}
		if _, exists := p.oauthLoopbackTargets[target.key]; !exists && len(p.oauthLoopbackTargets) >= oauthLoopbackMaxTargets {
			var oldestKey oauthLoopbackKey
			var oldestExp time.Time
			for k, exp := range p.oauthLoopbackTargets {
				if oldestExp.IsZero() || exp.Before(oldestExp) {
					oldestExp = exp
					oldestKey = k
				}
			}
			delete(p.oauthLoopbackTargets, oldestKey)
			delete(p.oauthLoopbackStates, oldestKey)
		}
		p.oauthLoopbackTargets[target.key] = expiresAt

		if target.state == "" {
			// Do not downgrade an existing active state-bound target to state-less.
			if binding := p.oauthLoopbackStates[target.key]; binding != nil && binding.requireState {
				hasActive := false
				for st, exp := range binding.states {
					if !now.Before(exp) {
						delete(binding.states, st)
					} else {
						hasActive = true
					}
				}
				if hasActive {
					continue
				}
			}
			delete(p.oauthLoopbackStates, target.key)
			continue
		}
		binding := p.oauthLoopbackStates[target.key]
		if binding == nil {
			binding = &oauthLoopbackStateBinding{
				requireState: true,
				states:       make(map[string]time.Time),
			}
			p.oauthLoopbackStates[target.key] = binding
		} else {
			binding.requireState = true
			if binding.states == nil {
				binding.states = make(map[string]time.Time)
			}
			for st, exp := range binding.states {
				if !now.Before(exp) {
					delete(binding.states, st)
				}
			}
		}
		if _, exists := binding.states[target.state]; !exists && len(binding.states) >= oauthLoopbackMaxStatesPerKey {
			var oldestSt string
			var oldestExp time.Time
			for st, exp := range binding.states {
				if oldestExp.IsZero() || exp.Before(oldestExp) {
					oldestExp = exp
					oldestSt = st
				}
			}
			delete(binding.states, oldestSt)
		}
		binding.states[target.state] = expiresAt
	}
}

func (p *Proxy) isRegisteredLoopbackOAuthTarget(port int, rawPath string) bool {
	if p == nil || port <= 0 {
		return false
	}
	key := oauthLoopbackKey{
		port: port,
		path: normalizeOAuthCallbackPath(rawPath),
	}
	now := p.oauthNow()
	p.oauthLoopbackMu.Lock()
	defer p.oauthLoopbackMu.Unlock()
	if p.oauthLoopbackTargets == nil {
		return false
	}
	exp, exists := p.oauthLoopbackTargets[key]
	if !exists {
		return false
	}
	if !now.Before(exp) {
		delete(p.oauthLoopbackTargets, key)
		delete(p.oauthLoopbackStates, key)
		return false
	}
	return true
}

func (p *Proxy) verifyLoopbackOAuthState(port int, rawPath, callbackState string) bool {
	if p == nil {
		return false
	}
	key := oauthLoopbackKey{
		port: port,
		path: normalizeOAuthCallbackPath(rawPath),
	}
	now := p.oauthNow()
	p.oauthLoopbackMu.Lock()
	defer p.oauthLoopbackMu.Unlock()
	if p.oauthLoopbackTargets == nil {
		return false
	}
	exp, targetExists := p.oauthLoopbackTargets[key]
	if !targetExists || !now.Before(exp) {
		delete(p.oauthLoopbackTargets, key)
		delete(p.oauthLoopbackStates, key)
		return false
	}
	binding := p.oauthLoopbackStates[key]
	if binding == nil || !binding.requireState {
		return true
	}
	activeCount := 0
	matched := false
	got := []byte(strings.TrimSpace(callbackState))
	for st, stExp := range binding.states {
		if !now.Before(stExp) {
			delete(binding.states, st)
			continue
		}
		activeCount++
		if len(got) > 0 && subtle.ConstantTimeCompare(got, []byte(st)) == 1 {
			matched = true
		}
	}
	if activeCount == 0 {
		// Fail closed: a state-bound target whose states have all expired must never fall back to state-less.
		delete(p.oauthLoopbackTargets, key)
		delete(p.oauthLoopbackStates, key)
		return false
	}
	return matched
}

func (p *Proxy) getOAuthLoopbackClient() *http.Client {
	p.oauthLoopbackMu.Lock()
	defer p.oauthLoopbackMu.Unlock()
	if p.oauthLoopbackClient == nil {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		p.oauthLoopbackClient = &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				Proxy:                 nil, // Never route loopback OAuth callbacks through HTTP_PROXY/HTTPS_PROXY
				MaxIdleConns:          4,
				IdleConnTimeout:       30 * time.Second,
				ResponseHeaderTimeout: 10 * time.Second,
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					host, portStr, err := net.SplitHostPort(addr)
					if err != nil {
						return nil, err
					}
					ip, ok := parseAIAssistIP(host)
					if !ok || !ip.IsLoopback() {
						return nil, fmt.Errorf("loopback OAuth client refused non-loopback target")
					}
					portNum, pErr := strconv.Atoi(portStr)
					if pErr != nil || portNum < 1024 || portNum > 65535 {
						return nil, fmt.Errorf("loopback OAuth client refused out-of-range port")
					}
					if p != nil && p.isProtectedLocalPort(portNum, "") {
						return nil, fmt.Errorf("loopback OAuth client refused protected local port")
					}
					return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
				},
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return p.oauthLoopbackClient
}

func isLoopbackOAuthURL(rawAuthURL string) bool {
	return len(extractLoopbackOAuthTargetsWithState(rawAuthURL)) > 0
}

func hasNonNullJSON(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null"
}

func extractMarketplaceAuthor(raw json.RawMessage) string {
	if !hasNonNullJSON(raw) {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
		URL         string `json:"url"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return firstNonEmpty(strings.TrimSpace(obj.Name), strings.TrimSpace(obj.DisplayName), strings.TrimSpace(obj.URL))
	}
	return ""
}

func parseFlexibleInt64(raw json.RawMessage) int64 {
	if !hasNonNullJSON(raw) {
		return 0
	}
	var n int64
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if parsed, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
			return parsed
		}
	}
	return 0
}

func detectMarketplaceKind(id, rawKind string, pluginRaw, skillRaw, bundleRaw json.RawMessage) string {
	if k := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(rawKind), "CUSTOMIZATION_KIND_")); k != "" {
		return k
	}
	switch {
	case hasNonNullJSON(skillRaw):
		return "skill"
	case hasNonNullJSON(bundleRaw):
		return "bundle"
	case hasNonNullJSON(pluginRaw):
		return "plugin"
	case strings.Contains(id, "/skill/"):
		return "skill"
	case strings.Contains(id, "/bundle/"):
		return "bundle"
	default:
		return "plugin"
	}
}

type rawMarketplaceCustomization struct {
	ID           string          `json:"id"`
	DisplayName  string          `json:"displayName"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Author       json.RawMessage `json:"author"`
	Version      string          `json:"version"`
	Kind         string          `json:"kind"`
	Plugin       json.RawMessage `json:"plugin"`
	Skill        json.RawMessage `json:"skill"`
	Bundle       json.RawMessage `json:"bundle"`
	InstallCount json.RawMessage `json:"installCount"`
	UserCount    json.RawMessage `json:"userCount"`
	Homepage     string          `json:"homepage"`
	Repository   string          `json:"repository"`
	Logo         string          `json:"logo"`
	Marketplace  string          `json:"marketplace"`
}

type rawMarketplaceBundle struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Repository  string `json:"repository"`
	Logo        string `json:"logo"`
	Marketplace string `json:"marketplace"`
}

type rawMarketplaceFeatured struct {
	ID               string          `json:"id"`
	Eyebrow          string          `json:"eyebrow"`
	MemberIDs        []string        `json:"memberIds"`
	CustomizationIDs []string        `json:"customizationIds"`
	DisplayName      string          `json:"displayName"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	Author           json.RawMessage `json:"author"`
	Version          string          `json:"version"`
	Kind             string          `json:"kind"`
	Plugin           json.RawMessage `json:"plugin"`
	Skill            json.RawMessage `json:"skill"`
	Bundle           json.RawMessage `json:"bundle"`
	Homepage         string          `json:"homepage"`
	Repository       string          `json:"repository"`
	Logo             string          `json:"logo"`
	Marketplace      string          `json:"marketplace"`
}

type rawMarketplaceDoc struct {
	Response             json.RawMessage               `json:"response"`
	Customizations       []rawMarketplaceCustomization `json:"customizations"`
	BundleCustomizations []rawMarketplaceCustomization `json:"bundleCustomizations"`
	Bundles              []rawMarketplaceBundle        `json:"bundles"`
	Featured             []rawMarketplaceFeatured      `json:"featured"`
	NextPageToken        string                        `json:"nextPageToken"`
	Code                 string                        `json:"code"`
	Message              string                        `json:"message"`
	Error                string                        `json:"error"`
}

func buildMarketplaceItemFromRaw(c rawMarketplaceCustomization, installedIDs map[string]bool) (MarketplaceItem, bool) {
	id := strings.TrimSpace(c.ID)
	if id == "" {
		return MarketplaceItem{}, false
	}
	name := firstNonEmpty(strings.TrimSpace(c.DisplayName), strings.TrimSpace(c.Name), id)
	kind := detectMarketplaceKind(id, c.Kind, c.Plugin, c.Skill, c.Bundle)
	return MarketplaceItem{
		ID:           id,
		Name:         name,
		Description:  strings.TrimSpace(c.Description),
		Author:       extractMarketplaceAuthor(c.Author),
		Version:      strings.TrimSpace(c.Version),
		Kind:         kind,
		InstallCount: parseFlexibleInt64(c.InstallCount),
		UserCount:    parseFlexibleInt64(c.UserCount),
		Homepage:     sanitizeExternalHTTPURL(c.Homepage),
		Repository:   sanitizeExternalHTTPURL(c.Repository),
		Logo:         strings.TrimSpace(c.Logo),
		Marketplace:  strings.TrimSpace(c.Marketplace),
		Installed:    installedIDs[id] || installedIDs[name],
	}, true
}

func parseMarketplaceCustomizationsDetailed(raw []byte, installedIDs map[string]bool) ([]MarketplaceItem, string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, "", errors.New("empty marketplace response")
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, "", errors.New("null marketplace response")
	}

	var doc rawMarketplaceDoc
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		slog.Warn("[Marketplace] failed to decode upstream response", "err", err)
		return nil, "", err
	}

	// Support wrapped proto payloads (`{"response":{"featured":[...],"customizations":[...]}}`).
	if len(doc.Customizations) == 0 && len(doc.BundleCustomizations) == 0 && len(doc.Bundles) == 0 && len(doc.Featured) == 0 && hasNonNullJSON(doc.Response) {
		var nested rawMarketplaceDoc
		if err := json.Unmarshal(doc.Response, &nested); err != nil {
			slog.Warn("[Marketplace] failed to decode wrapped upstream response", "err", err)
			return nil, "", err
		}
		if nested.Code == "" {
			nested.Code = doc.Code
		}
		if nested.Message == "" {
			nested.Message = doc.Message
		}
		if nested.Error == "" {
			nested.Error = doc.Error
		}
		doc = nested
	}

	byID := make(map[string]MarketplaceItem, len(doc.Customizations))
	customOrder := make([]string, 0, len(doc.Customizations))
	for _, c := range doc.Customizations {
		item, ok := buildMarketplaceItemFromRaw(c, installedIDs)
		if !ok {
			continue
		}
		if _, exists := byID[item.ID]; exists {
			continue
		}
		byID[item.ID] = item
		customOrder = append(customOrder, item.ID)
	}

	bundleCustomByID := make(map[string]MarketplaceItem, len(doc.BundleCustomizations))
	bundleCustomOrder := make([]string, 0, len(doc.BundleCustomizations))
	for _, c := range doc.BundleCustomizations {
		item, ok := buildMarketplaceItemFromRaw(c, installedIDs)
		if !ok {
			continue
		}
		if _, exists := bundleCustomByID[item.ID]; exists {
			continue
		}
		bundleCustomByID[item.ID] = item
		bundleCustomOrder = append(bundleCustomOrder, item.ID)
	}

	// Upstream GetMarketplaceFeatured encodes `featured` as shelf descriptors
	// (`{"id":"featured","eyebrow":"...","memberIds":[...]}`) alongside full entries in `customizations`.
	// Respect memberIds / customizationIds ordering without turning shelf headers into bogus plugin items,
	// while retaining fallback support for legacy flat featured item payloads.
	featuredOrder := make([]string, 0, len(doc.Customizations))
	legacyFeatured := make([]MarketplaceItem, 0)
	for _, f := range doc.Featured {
		if len(f.MemberIDs) > 0 || len(f.CustomizationIDs) > 0 {
			for _, mid := range f.MemberIDs {
				if mid = strings.TrimSpace(mid); mid != "" {
					featuredOrder = append(featuredOrder, mid)
				}
			}
			for _, cid := range f.CustomizationIDs {
				if cid = strings.TrimSpace(cid); cid != "" {
					featuredOrder = append(featuredOrder, cid)
				}
			}
			continue
		}
		id := strings.TrimSpace(f.ID)
		disp := firstNonEmpty(strings.TrimSpace(f.DisplayName), strings.TrimSpace(f.Name))
		desc := strings.TrimSpace(f.Description)
		isEmptyShelfCard := strings.TrimSpace(f.Eyebrow) != "" ||
			(strings.EqualFold(id, "featured") && !hasNonNullJSON(f.Plugin) && !hasNonNullJSON(f.Skill) && !hasNonNullJSON(f.Bundle) && strings.TrimSpace(f.Version) == "" && !hasNonNullJSON(f.Author))
		if isEmptyShelfCard || id == "" || (disp == "" && desc == "") {
			continue
		}
		name := firstNonEmpty(disp, id)
		kind := detectMarketplaceKind(id, f.Kind, f.Plugin, f.Skill, f.Bundle)
		legacyFeatured = append(legacyFeatured, MarketplaceItem{
			ID:          id,
			Name:        name,
			Description: desc,
			Author:      extractMarketplaceAuthor(f.Author),
			Version:     strings.TrimSpace(f.Version),
			Kind:        kind,
			Homepage:    sanitizeExternalHTTPURL(f.Homepage),
			Repository:  sanitizeExternalHTTPURL(f.Repository),
			Logo:        strings.TrimSpace(f.Logo),
			Marketplace: strings.TrimSpace(f.Marketplace),
			Installed:   installedIDs[id] || installedIDs[name],
		})
	}

	out := make([]MarketplaceItem, 0, len(byID)+len(legacyFeatured))
	seen := make(map[string]bool, len(byID)+len(legacyFeatured))
	for _, id := range featuredOrder {
		if seen[id] {
			continue
		}
		if item, ok := byID[id]; ok {
			seen[id] = true
			out = append(out, item)
		} else if item, ok := bundleCustomByID[id]; ok {
			seen[id] = true
			out = append(out, item)
		}
	}
	for _, id := range customOrder {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, byID[id])
	}
	for _, item := range legacyFeatured {
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		out = append(out, item)
	}
	if len(out) == 0 {
		for _, id := range bundleCustomOrder {
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, bundleCustomByID[id])
		}
	}
	if len(out) == 0 {
		for _, b := range doc.Bundles {
			id := strings.TrimSpace(b.ID)
			if id == "" || seen[id] {
				continue
			}
			name := firstNonEmpty(strings.TrimSpace(b.DisplayName), strings.TrimSpace(b.Name), id)
			seen[id] = true
			out = append(out, MarketplaceItem{
				ID:          id,
				Name:        name,
				Description: strings.TrimSpace(b.Description),
				Kind:        "bundle",
				Repository:  sanitizeExternalHTTPURL(b.Repository),
				Logo:        strings.TrimSpace(b.Logo),
				Marketplace: strings.TrimSpace(b.Marketplace),
				Installed:   installedIDs[id] || installedIDs[name],
			})
		}
	}

	if len(out) == 0 {
		if errMsg := firstNonEmpty(strings.TrimSpace(doc.Error), strings.TrimSpace(doc.Message)); errMsg != "" && (strings.TrimSpace(doc.Error) != "" || strings.TrimSpace(doc.Code) != "") {
			return nil, "", errors.New(errMsg)
		}
	}

	return out, strings.TrimSpace(doc.NextPageToken), nil
}

func parseMarketplaceCustomizations(raw []byte, installedIDs map[string]bool) ([]MarketplaceItem, string) {
	items, nextToken, _ := parseMarketplaceCustomizationsDetailed(raw, installedIDs)
	return items, nextToken
}

func (p *Proxy) fetchInstalledPluginIDSet(ctx context.Context) map[string]bool {
	res := make(map[string]bool)
	body, status, err := p.callUpstreamRPC(ctx, "GetAllPlugins", map[string]interface{}{})
	if err != nil || status != http.StatusOK {
		return res
	}
	var raw struct {
		Plugins []struct {
			ID            string `json:"id"`
			CatalogID     string `json:"catalogId"`
			Name          string `json:"name"`
			DisplayName   string `json:"displayName"`
			InstalledFrom *struct {
				ID        string   `json:"id"`
				BundleIDs []string `json:"bundleIds"`
			} `json:"installedFrom"`
		} `json:"plugins"`
	}
	if json.Unmarshal(body, &raw) == nil {
		for _, pl := range raw.Plugins {
			for _, candidate := range []string{pl.ID, pl.CatalogID, pl.Name, pl.DisplayName} {
				if s := strings.TrimSpace(candidate); s != "" {
					res[s] = true
				}
			}
			if pl.InstalledFrom != nil {
				if s := strings.TrimSpace(pl.InstalledFrom.ID); s != "" {
					res[s] = true
				}
				for _, bid := range pl.InstalledFrom.BundleIDs {
					if s := strings.TrimSpace(bid); s != "" {
						res[s] = true
					}
				}
			}
		}
	}
	return res
}

// HandleMarketplace serves /gateway/marketplace/{search,featured,bundles}.
func (p *Proxy) HandleMarketplace(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	// Antigravity 2.37.0 parity: surface org-disabled Marketplace clearly instead of falling back or hiding.
	if admin := p.fetchAdminControls(ctx); admin.Applicable && admin.MarketplaceDisabled {
		writeJSONStatus(w, http.StatusForbidden, map[string]interface{}{
			"ok":                  false,
			"code":                "MARKETPLACE_DISABLED_BY_ADMIN",
			"marketplaceDisabled": true,
			"error":               i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.marketplace_is_disabled_by_your_orga"),
		})
		return
	}

	switch r.URL.Path {
	case "/gateway/marketplace/search", "/gateway/marketplace/featured":
		var query, groupID, sortBy, pageToken string
		if r.Method == http.MethodPost && r.Body != nil {
			var req struct {
				Query     string `json:"query"`
				GroupID   string `json:"groupId"`
				Sort      string `json:"sort"`
				PageToken string `json:"pageToken"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req)
			query = strings.TrimSpace(req.Query)
			groupID = strings.TrimSpace(req.GroupID)
			sortBy = strings.TrimSpace(req.Sort)
			pageToken = strings.TrimSpace(req.PageToken)
		} else {
			q := r.URL.Query()
			query = strings.TrimSpace(firstNonEmpty(q.Get("q"), q.Get("query")))
			groupID = strings.TrimSpace(q.Get("groupId"))
			sortBy = strings.TrimSpace(q.Get("sort"))
			pageToken = strings.TrimSpace(q.Get("pageToken"))
		}

		wantFeatured := r.URL.Path == "/gateway/marketplace/featured" || (query == "" && groupID == "" && pageToken == "")

		var (
			installed         map[string]bool
			items             []MarketplaceItem
			nextToken         string
			finalBody         []byte
			finalStatus       int
			finalRPCErr       error
			finalDecodeErr    error
			featuredSucceeded bool
			wg                sync.WaitGroup
		)
		wg.Add(2)
		safeGo("marketplace.fetchInstalledPlugins", func() {
			defer wg.Done()
			installed = p.fetchInstalledPluginIDSet(ctx)
		})
		safeGo("marketplace.searchCatalog", func() {
			defer wg.Done()
			if wantFeatured {
				featBody, featStatus, featErr := p.callUpstreamRPC(ctx, "GetMarketplaceFeatured", map[string]interface{}{})
				if featStatus == http.StatusForbidden {
					finalBody, finalStatus, finalRPCErr = featBody, featStatus, featErr
					return
				}
				if featErr == nil && featStatus == http.StatusOK {
					parsedItems, parsedNext, decodeErr := parseMarketplaceCustomizationsDetailed(featBody, nil)
					if decodeErr == nil && len(parsedItems) > 0 {
						items = parsedItems
						nextToken = parsedNext
						finalStatus = featStatus
						featuredSucceeded = true
						return
					}
					slog.Warn("[Marketplace] GetMarketplaceFeatured returned empty or undecodable payload; falling back to SearchMarketplace",
						"bytes", len(featBody),
						"decodeErr", decodeErr,
					)
				} else {
					slog.Warn("[Marketplace] GetMarketplaceFeatured failed; falling back to SearchMarketplace",
						"status", featStatus,
						"err", featErr,
					)
				}
			}
			payload := map[string]interface{}{}
			if query != "" {
				payload["query"] = query
			}
			if groupID != "" {
				payload["groupId"] = groupID
			}
			if sortBy != "" {
				payload["sort"] = sortBy
			}
			if pageToken != "" {
				payload["pageToken"] = pageToken
			}
			finalBody, finalStatus, finalRPCErr = p.callUpstreamRPC(ctx, "SearchMarketplace", payload)
			if finalRPCErr == nil && finalStatus == http.StatusOK {
				items, nextToken, finalDecodeErr = parseMarketplaceCustomizationsDetailed(finalBody, nil)
			}
		})
		wg.Wait()

		if !featuredSucceeded {
			if finalRPCErr != nil {
				writeRPCError(w, finalStatus, finalRPCErr.Error())
				return
			}
			if finalStatus != http.StatusOK {
				writeRPCError(w, finalStatus, extractConnectErrorMessage(finalBody, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_search_marketplace")))
				return
			}
			if finalDecodeErr != nil {
				slog.Warn("[Marketplace] failed to decode SearchMarketplace response", "err", finalDecodeErr, "bytes", len(finalBody))
				writeRPCError(w, http.StatusBadGateway, fmt.Sprintf("%s: %v", i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_search_marketplace"), finalDecodeErr))
				return
			}
		}

		if items == nil {
			items = []MarketplaceItem{}
		}
		for i := range items {
			items[i].Installed = installed[items[i].ID] || installed[items[i].Name]
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":            true,
			"items":         items,
			"nextPageToken": nextToken,
		})

	case "/gateway/marketplace/bundles":
		var ids []string
		if r.Method == http.MethodPost && r.Body != nil {
			var req struct {
				IDs []string `json:"ids"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req)
			ids = req.IDs
		}
		body, status, err := p.callUpstreamRPC(ctx, "GetMarketplaceBundles", map[string]interface{}{"ids": ids})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_load_plugin_bundles")))
			return
		}
		var up map[string]interface{}
		if json.Unmarshal(body, &up) != nil {
			up = map[string]interface{}{}
		}
		up["ok"] = true
		writeJSONStatus(w, http.StatusOK, up)

	default:
		http.NotFound(w, r)
	}
}

// HandlePluginManageExtra handles plugin uninstall and plugin auth account actions.
func (p *Proxy) HandlePluginManageExtra(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch r.URL.Path {
	case "/gateway/plugins/delete":
		var req struct {
			PluginID string `json:"pluginId"`
			ID       string `json:"id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
			return
		}
		pid := firstNonEmpty(strings.TrimSpace(req.PluginID), strings.TrimSpace(req.ID))
		if pid == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.missing_pluginid"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "DeletePlugin", map[string]interface{}{
			"pluginId": pid,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_uninstall_plugin")))
			return
		}
		var up struct {
			Success bool   `json:"success"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &up)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"pluginId": pid,
			"message":  firstNonEmpty(up.Message, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.plugin_uninstalled")),
		})

	case "/gateway/plugins/auth/start":
		var req struct {
			Plugin     string `json:"plugin"`
			Provider   string `json:"provider"`
			AccountID  string `json:"accountId"`
			AddAccount bool   `json:"addAccount"`
			Mode       string `json:"mode"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
			return
		}
		if strings.TrimSpace(req.Plugin) == "" && strings.TrimSpace(req.Provider) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.missing_plugin_or_provider"))
			return
		}
		payload := map[string]interface{}{
			"plugin":   strings.TrimSpace(req.Plugin),
			"provider": strings.TrimSpace(req.Provider),
		}
		if aid := strings.TrimSpace(req.AccountID); aid != "" {
			payload["accountId"] = aid
		}
		if req.AddAccount {
			payload["addAccount"] = true
		}
		if m := strings.TrimSpace(req.Mode); m != "" {
			payload["mode"] = m
		}
		body, status, err := p.callUpstreamRPC(ctx, "StartPluginAuthSignIn", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_start_plugin_sign_in")))
			return
		}
		var up struct {
			AuthURL   string `json:"authUrl"`
			AccountID string `json:"accountId"`
			Mode      string `json:"mode"`
		}
		if uErr := json.Unmarshal(body, &up); uErr != nil {
			slog.Warn("[PluginsAuth] failed to decode StartPluginAuthSignIn response", "err", uErr)
		}
		authURL := strings.TrimSpace(up.AuthURL)
		mode := strings.TrimSpace(up.Mode)
		if authURL == "" && !isAuthURLOptionalMode(mode) {
			writeJSONStatus(w, http.StatusBadGateway, map[string]interface{}{
				"ok":        false,
				"code":      "MISSING_AUTH_URL",
				"retryable": true,
				"error":     i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.authorization_link_is_unavailable_pl"),
			})
			return
		}
		if authURL != "" {
			if err := validateExternalOAuthAuthURL(authURL); err != nil {
				slog.Warn("[PluginsAuth] rejected unsafe upstream authUrl", "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeRPCError(w, http.StatusBadGateway, "upstream returned an invalid authorization URL")
				return
			}
			p.registerLoopbackOAuthTargetsFromAuthURL(authURL)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":                 true,
			"authUrl":            authURL,
			"accountId":          strings.TrimSpace(up.AccountID),
			"mode":               mode,
			"isLoopbackCallback": isLoopbackOAuthURL(authURL),
		})

	case "/gateway/plugins/auth/signout":
		var req struct {
			Plugin    string `json:"plugin"`
			Provider  string `json:"provider"`
			AccountID string `json:"accountId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
			return
		}
		payload := map[string]interface{}{
			"plugin":   strings.TrimSpace(req.Plugin),
			"provider": strings.TrimSpace(req.Provider),
		}
		if aid := strings.TrimSpace(req.AccountID); aid != "" {
			payload["accountId"] = aid
		}
		body, status, err := p.callUpstreamRPC(ctx, "SignOutPluginAuthProvider", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_sign_out_plugin_account")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/plugins/auth/default":
		var req struct {
			Plugin    string `json:"plugin"`
			Provider  string `json:"provider"`
			AccountID string `json:"accountId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
			return
		}
		if strings.TrimSpace(req.AccountID) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.missing_accountid"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "SetDefaultPluginAuthAccount", map[string]interface{}{
			"plugin":    strings.TrimSpace(req.Plugin),
			"provider":  strings.TrimSpace(req.Provider),
			"accountId": strings.TrimSpace(req.AccountID),
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_set_default_account")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/plugins/auth/label":
		var req struct {
			Plugin    string `json:"plugin"`
			Provider  string `json:"provider"`
			AccountID string `json:"accountId"`
			Label     string `json:"label"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "SetPluginAuthAccountLabel", map[string]interface{}{
			"plugin":    strings.TrimSpace(req.Plugin),
			"provider":  strings.TrimSpace(req.Provider),
			"accountId": strings.TrimSpace(req.AccountID),
			"label":     strings.TrimSpace(req.Label),
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_update_account_label")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	default:
		http.NotFound(w, r)
	}
}

// HandleMcpOAuth handles /gateway/mcp/oauth/{start,complete,disconnect} and /gateway/oauth/callback-forward.
func (p *Proxy) HandleMcpOAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch r.URL.Path {
	case "/gateway/mcp/oauth/start":
		var req struct {
			ServerName string `json:"serverName"`
			Mode       string `json:"mode"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
			return
		}
		srv := strings.TrimSpace(req.ServerName)
		if srv == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.missing_servername"))
			return
		}
		payload := map[string]interface{}{"serverName": srv}
		if m := strings.TrimSpace(req.Mode); m != "" {
			payload["mode"] = m
		}
		body, status, err := p.callUpstreamRPC(ctx, "StartMcpOAuthSignIn", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_start_mcp_oauth_sign_in")))
			return
		}
		var up struct {
			AuthURL string `json:"authUrl"`
			Mode    string `json:"mode"`
		}
		if uErr := json.Unmarshal(body, &up); uErr != nil {
			slog.Warn("[McpOAuth] failed to decode StartMcpOAuthSignIn response", "err", uErr)
		}
		authURL := strings.TrimSpace(up.AuthURL)
		mode := strings.TrimSpace(up.Mode)
		if authURL == "" && !isAuthURLOptionalMode(mode) {
			writeJSONStatus(w, http.StatusBadGateway, map[string]interface{}{
				"ok":        false,
				"code":      "MISSING_AUTH_URL",
				"retryable": true,
				"error":     i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.authorization_link_is_unavailable_pl_b4b8c6"),
			})
			return
		}
		if authURL != "" {
			if err := validateExternalOAuthAuthURL(authURL); err != nil {
				slog.Warn("[McpOAuth] rejected unsafe upstream authUrl", "err", logx.SanitizeDiagnosticLine(err.Error()))
				writeRPCError(w, http.StatusBadGateway, "upstream returned an invalid authorization URL")
				return
			}
			p.registerLoopbackOAuthTargetsFromAuthURL(authURL)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":                 true,
			"authUrl":            authURL,
			"mode":               mode,
			"isLoopbackCallback": isLoopbackOAuthURL(authURL),
		})

	case "/gateway/mcp/oauth/complete":
		var req struct {
			ServerName        string `json:"serverName"`
			AuthorizationCode string `json:"authorizationCode"`
			Code              string `json:"code"` // legacy fallback for older mobile builds
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
			return
		}
		authCode := firstNonEmpty(strings.TrimSpace(req.AuthorizationCode), strings.TrimSpace(req.Code))
		if strings.TrimSpace(req.ServerName) == "" || authCode == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.missing_servername_or_authorizationc"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "CompleteMcpOAuth", map[string]interface{}{
			"serverName":        strings.TrimSpace(req.ServerName),
			"authorizationCode": authCode,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_submit_mcp_oauth_code")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/mcp/oauth/disconnect":
		var req struct {
			ServerName string `json:"serverName"`
			Account    string `json:"account"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
			return
		}
		if strings.TrimSpace(req.ServerName) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.missing_servername"))
			return
		}
		payload := map[string]interface{}{"serverName": strings.TrimSpace(req.ServerName)}
		if acc := strings.TrimSpace(req.Account); acc != "" {
			payload["account"] = acc
		}
		body, status, err := p.callUpstreamRPC(ctx, "DisconnectMcpOAuth", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_disconnect_mcp_oauth")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/oauth/callback-forward":
		p.handleLoopbackOAuthCallbackForward(w, r)

	default:
		http.NotFound(w, r)
	}
}

// validateLoopbackCallbackURL enforces strict SSRF bounds for forwarding a pasted OAuth callback URL
// from a remote mobile browser to a local OAuth callback listener on the host machine.
func (p *Proxy) validateLoopbackCallbackURL(rawURL string, reqHost string) (*url.URL, error) {
	return p.validateLoopbackCallbackURLForLang(rawURL, reqHost, i18n.GetLang())
}

func (p *Proxy) validateLoopbackCallbackURLForLang(rawURL string, reqHost string, lang string) (*url.URL, error) {
	l := i18n.ResolveLang(lang)
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || len(trimmed) > 8192 {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.callback_url_is_empty_or_too_long"))
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf(i18n.CatFor(l, "proxy.phase4_marketplace_oauth.failed_to_parse_callback_url_v"), err)
	}
	if u.Scheme != "http" {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.only_http_127_0_0_1_or_http_localhos"))
	}
	if u.User != nil {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.credentials_are_not_allowed_in_callb"))
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.for_security_only_oauth_callbacks_to"))
	}
	portStr := u.Port()
	if portStr == "" {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.callback_url_must_specify_an_explici"))
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil || portNum < 1024 || portNum > 65535 {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.callback_port_out_of_allowed_range_1"))
	}
	// Block forwarding to Antigravity language_server (including sibling dual-mode proxies),
	// discovered inspector ports, or the gateway's own listening ports.
	if p.isGatewayListenPort(portNum) {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.forwarding_to_the_gateway_s_own_port"))
	}
	if _, reqPortStr, splitErr := net.SplitHostPort(reqHost); splitErr == nil {
		if gwPort, perr := strconv.Atoi(reqPortStr); perr == nil && gwPort > 0 && portNum == gwPort {
			return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.forwarding_to_the_gateway_s_own_port"))
		}
	}
	if p.isProtectedLocalPort(portNum, reqHost) {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.forwarding_to_protected_internal_ser"))
	}
	if isUnsafeOAuthCallbackPath(u) {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.invalid_callback_path"))
	}
	u.RawPath = ""
	u.Fragment = ""
	if !p.isRegisteredLoopbackOAuthTarget(portNum, u.Path) {
		return nil, fmt.Errorf("%s", i18n.CatFor(l, "proxy.phase4_marketplace_oauth.no_active_oauth_callback_target_matc"))
	}
	stateVals := u.Query()["state"]
	if len(stateVals) > 1 {
		return nil, fmt.Errorf("OAuth callback state mismatch or missing")
	}
	cbState := ""
	if len(stateVals) == 1 {
		cbState = stateVals[0]
	}
	if !p.verifyLoopbackOAuthState(portNum, u.Path, cbState) {
		return nil, fmt.Errorf("OAuth callback state mismatch or missing")
	}
	// Normalize host to 127.0.0.1 so DNS cannot be abused.
	if host == "localhost" {
		u.Host = net.JoinHostPort("127.0.0.1", portStr)
	}
	return u, nil
}

func sanitizeOAuthForwardError(err error) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err.Error()
	}
	return "connection failed"
}

func (p *Proxy) handleLoopbackOAuthCallbackForward(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	var req struct {
		CallbackURL string `json:"callbackUrl"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"))
		return
	}
	target, err := p.validateLoopbackCallbackURLForLang(req.CallbackURL, r.Host, uiLang)
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	fwdReq, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, "failed to construct OAuth callback request")
		return
	}
	resp, err := p.getOAuthLoopbackClient().Do(fwdReq)
	if err != nil {
		safeErr := sanitizeOAuthForwardError(err)
		slog.Warn("[OAuthForward] local OAuth callback forward failed", "target", target.Host+target.Path, "err", logx.SanitizeDiagnosticLine(safeErr))
		writeRPCError(w, http.StatusBadGateway, i18n.CatKVFor(uiLang, "proxy.phase4_marketplace_oauth.failed_to_forward_to_local_oauth_lis", "p1", safeErr))
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32*1024))
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":         resp.StatusCode >= 200 && resp.StatusCode < 400,
		"statusCode": resp.StatusCode,
		"message":    i18n.CatFor(uiLang, "proxy.phase4_marketplace_oauth.forwarded_oauth_callback_to_local_li"),
	})
}
