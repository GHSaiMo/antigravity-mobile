package relay

import (
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var reTenantID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// TenantConfig defines an isolated secondary relay tenant sharing the same
// relay process/port while keeping signing secrets, token prefixes, control hosts,
// allowed domain suffixes, tunnel capacity ceilings, and /healthz telemetry strictly separate.
type TenantConfig struct {
	ID                  string        `json:"id"`
	ServiceName         string        `json:"service_name,omitempty"`
	TokenPrefix         string        `json:"token_prefix,omitempty"`
	UpgradePath         string        `json:"upgrade_path,omitempty"`
	PoolMaxHeader       string        `json:"pool_max_header,omitempty"`
	ProxyHeader         string        `json:"proxy_header,omitempty"`
	SigningSecret       string        `json:"signing_secret"`
	ExtraSigningSecrets []string      `json:"extra_signing_secrets,omitempty"`
	ControlHosts        []string      `json:"control_hosts"`
	AllowedSuffixes     []string      `json:"allowed_suffixes"`
	ReservedHosts       []string      `json:"reserved_hosts,omitempty"`
	MaxTunnels          int           `json:"max_tunnels,omitempty"`
	MaxStreamsPerTunnel int           `json:"max_streams_per_tunnel,omitempty"`
	TokenMaxAge         time.Duration `json:"-"`
	DisableOfflineHTML  bool          `json:"disable_offline_html,omitempty"`
}

type relayTenant struct {
	id                  string
	isDefault           bool
	serviceName         string
	tokenPrefix         string
	upgradePath         string
	poolMaxHeader       string
	proxyHeader         string
	signingSecret       string
	extraSigningSecrets []string
	controlHosts        map[string]bool
	suffixes            []string
	maxTunnels          int
	maxStreamsPerTunnel int
	tokenMaxAge         time.Duration
	disableOfflineHTML  bool

	activeStreams    atomic.Int64
	totalStreams     atomic.Int64
	idleEvictedTotal atomic.Int64

	healthzMu        sync.Mutex
	healthzCachedAt  time.Time
	healthzCachedGen uint64
	healthzBody      []byte
	healthzGen       atomic.Uint64
}

func (t *relayTenant) matchesSuffix(domain string) bool {
	if len(t.suffixes) == 0 {
		return t.isDefault
	}
	for _, suf := range t.suffixes {
		if strings.HasSuffix(domain, suf) && len(domain) > len(suf) {
			return true
		}
	}
	return false
}

func cleanSecretList(primary string, extras []string) []string {
	if len(extras) == 0 {
		return nil
	}
	out := make([]string, 0, len(extras))
	seen := map[string]struct{}{primary: {}}
	for _, raw := range extras {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func normalizeSuffixList(raws []string) []string {
	out := make([]string, 0, len(raws))
	seen := make(map[string]struct{}, len(raws))
	for _, raw := range raws {
		s := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
		if s == "" {
			continue
		}
		if !strings.HasPrefix(s, ".") {
			s = "." + s
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func suffixesOverlap(a, b string) bool {
	return a == b || strings.HasSuffix(a, b) || strings.HasSuffix(b, a)
}

func quotaKeyForTenant(tenant *relayTenant, rawKey string) string {
	if tenant == nil || tenant.isDefault {
		return rawKey
	}
	return tenant.id + "|" + rawKey
}

func quotaKeyBelongsToTenant(key string, tenant *relayTenant) bool {
	if tenant == nil || tenant.isDefault {
		return !strings.Contains(key, "|")
	}
	return strings.HasPrefix(key, tenant.id+"|")
}

func buildRelayTenants(cfg ServerConfig) (*relayTenant, []*relayTenant, map[string]*relayTenant, map[string]bool, error) {
	defaultCtrl := make(map[string]bool, len(cfg.ControlHosts))
	for _, h := range cfg.ControlHosts {
		h = normalizeHost(h)
		if h != "" {
			defaultCtrl[h] = true
		}
	}
	defaultSuffixes := normalizeSuffixList(cfg.AllowedSuffixes)

	if len(cfg.Tenants) > 0 && len(defaultSuffixes) == 0 {
		return nil, nil, nil, nil, fmt.Errorf("AllowedSuffixes is required on the primary tenant when Tenants are configured")
	}

	defaultTenant := &relayTenant{
		id:                  "default",
		isDefault:           true,
		serviceName:         "mgy-relay",
		tokenPrefix:         DefaultTokenPrefix,
		upgradePath:         TunnelUpgradePath,
		poolMaxHeader:       HeaderPoolMaxConns,
		proxyHeader:         "X-Mgy-Relay",
		signingSecret:       cfg.SigningSecret,
		extraSigningSecrets: cleanSecretList(cfg.SigningSecret, cfg.ExtraSigningSecrets),
		controlHosts:        defaultCtrl,
		suffixes:            defaultSuffixes,
		maxTunnels:          cfg.MaxTunnels,
		maxStreamsPerTunnel: cfg.MaxStreamsPerTunnel,
		tokenMaxAge:         cfg.TokenMaxAge,
		disableOfflineHTML:  false,
	}

	tenants := []*relayTenant{defaultTenant}
	seenIDs := map[string]struct{}{"default": {}}
	ctrlToTenant := make(map[string]*relayTenant, len(defaultCtrl)+len(cfg.Tenants)*2)
	for h := range defaultCtrl {
		ctrlToTenant[h] = defaultTenant
	}

	reserved := make(map[string]bool)
	for _, h := range cfg.ReservedHosts {
		if nh := normalizeHost(h); nh != "" {
			reserved[nh] = true
		}
	}

	for i, tc := range cfg.Tenants {
		id := strings.ToLower(strings.TrimSpace(tc.ID))
		if !reTenantID.MatchString(id) || id == "default" {
			return nil, nil, nil, nil, fmt.Errorf("tenant[%d]: invalid id %q", i, tc.ID)
		}
		if _, dup := seenIDs[id]; dup {
			return nil, nil, nil, nil, fmt.Errorf("tenant[%d]: duplicate id %q", i, id)
		}
		seenIDs[id] = struct{}{}

		secret := strings.TrimSpace(tc.SigningSecret)
		if secret == "" {
			return nil, nil, nil, nil, fmt.Errorf("tenant %q: SigningSecret is required", id)
		}

		prefix, err := ValidateTokenPrefix(tc.TokenPrefix)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("tenant %q: %w", id, err)
		}

		upgradePath := strings.TrimSpace(tc.UpgradePath)
		if upgradePath == "" {
			upgradePath = TunnelUpgradePath
		}
		if !strings.HasPrefix(upgradePath, "/") || upgradePath == "/" || upgradePath == "/healthz" {
			return nil, nil, nil, nil, fmt.Errorf("tenant %q: invalid upgrade_path %q", id, upgradePath)
		}

		serviceName := strings.TrimSpace(tc.ServiceName)
		if serviceName == "" {
			serviceName = id + "-relay"
		}
		poolMaxHeader := strings.TrimSpace(tc.PoolMaxHeader)
		if poolMaxHeader == "" {
			poolMaxHeader = HeaderPoolMaxConns
		}
		proxyHeader := strings.TrimSpace(tc.ProxyHeader)
		if proxyHeader == "" {
			proxyHeader = "X-Mgy-Relay"
		}

		tCtrl := make(map[string]bool, len(tc.ControlHosts))
		for _, raw := range tc.ControlHosts {
			h := normalizeHost(raw)
			if h == "" {
				continue
			}
			if prev, exists := ctrlToTenant[h]; exists {
				return nil, nil, nil, nil, fmt.Errorf("tenant %q: control host %q collides with tenant %q", id, h, prev.id)
			}
			tCtrl[h] = true
		}
		if len(tCtrl) == 0 {
			return nil, nil, nil, nil, fmt.Errorf("tenant %q: at least one control_host is required", id)
		}

		tSuffixes := normalizeSuffixList(tc.AllowedSuffixes)
		if len(tSuffixes) == 0 {
			return nil, nil, nil, nil, fmt.Errorf("tenant %q: at least one allowed_suffix is required", id)
		}
		for _, prev := range tenants {
			for _, ps := range prev.suffixes {
				for _, ns := range tSuffixes {
					if suffixesOverlap(ps, ns) {
						return nil, nil, nil, nil, fmt.Errorf("tenant %q: allowed suffix %q overlaps with tenant %q suffix %q", id, ns, prev.id, ps)
					}
				}
			}
		}

		maxTunnels := tc.MaxTunnels
		if maxTunnels <= 0 {
			maxTunnels = cfg.MaxTunnels
		}
		maxStreams := tc.MaxStreamsPerTunnel
		if maxStreams <= 0 {
			maxStreams = cfg.MaxStreamsPerTunnel
		}
		tokenMaxAge := tc.TokenMaxAge
		if tokenMaxAge == 0 {
			tokenMaxAge = cfg.TokenMaxAge
		}

		rt := &relayTenant{
			id:                  id,
			isDefault:           false,
			serviceName:         serviceName,
			tokenPrefix:         prefix,
			upgradePath:         upgradePath,
			poolMaxHeader:       poolMaxHeader,
			proxyHeader:         proxyHeader,
			signingSecret:       secret,
			extraSigningSecrets: cleanSecretList(secret, tc.ExtraSigningSecrets),
			controlHosts:        tCtrl,
			suffixes:            tSuffixes,
			maxTunnels:          maxTunnels,
			maxStreamsPerTunnel: maxStreams,
			tokenMaxAge:         tokenMaxAge,
			disableOfflineHTML:  tc.DisableOfflineHTML,
		}
		for h := range tCtrl {
			ctrlToTenant[h] = rt
		}
		for _, rh := range tc.ReservedHosts {
			if nh := normalizeHost(rh); nh != "" {
				reserved[nh] = true
			}
		}
		tenants = append(tenants, rt)
	}

	usesOfficialSpace := false
	usesOfficialApp := false
	usesOfficialModex := false
	for _, t := range tenants {
		for _, s := range t.suffixes {
			if s == ".jiuge.space" || strings.HasSuffix(s, ".jiuge.space") {
				usesOfficialSpace = true
			}
			if s == ".multigravity.app" || strings.HasSuffix(s, ".multigravity.app") {
				usesOfficialApp = true
			}
			if s == ".modex.page" || strings.HasSuffix(s, ".modex.page") {
				usesOfficialModex = true
			}
		}
		for h := range t.controlHosts {
			reserved[h] = true
			if h == "jiuge.space" || strings.HasSuffix(h, ".jiuge.space") {
				usesOfficialSpace = true
			}
			if h == "multigravity.app" || strings.HasSuffix(h, ".multigravity.app") {
				usesOfficialApp = true
			}
			if h == "modex.page" || strings.HasSuffix(h, ".modex.page") {
				usesOfficialModex = true
			}
		}
	}

	if usesOfficialSpace {
		for _, official := range []string{
			"jiuge.space",
			"www.jiuge.space",
			"mgy.jiuge.space",
			"dispatcher.jiuge.space",
			"push.jiuge.space",
			"relay.jiuge.space",
			"hal9000.jiuge.space",
		} {
			reserved[official] = true
		}
	}
	if usesOfficialApp {
		for _, official := range []string{
			"multigravity.app",
			"www.multigravity.app",
			"dispatcher.multigravity.app",
			"push.multigravity.app",
			"relay.multigravity.app",
		} {
			reserved[official] = true
		}
	}
	if usesOfficialModex {
		for _, official := range []string{
			"modex.page",
			"www.modex.page",
			"dispatcher.modex.page",
			"push.modex.page",
			"relay.modex.page",
		} {
			reserved[official] = true
		}
	}

	return defaultTenant, tenants, ctrlToTenant, reserved, nil
}

func (s *Server) controlTenantForHealthz(host string) *relayTenant {
	if t, ok := s.controlHostToTenant[host]; ok {
		return t
	}
	if host == "" || host == "localhost" || net.ParseIP(host) != nil {
		return s.defaultTenant
	}
	return nil
}

func (s *Server) controlTenantForUpgrade(host, path string) *relayTenant {
	if t, ok := s.controlHostToTenant[host]; ok {
		if path == t.upgradePath {
			return t
		}
		return nil
	}
	if host == "" || host == "localhost" || net.ParseIP(host) != nil {
		if path == s.defaultTenant.upgradePath {
			return s.defaultTenant
		}
		return nil
	}
	if len(s.tenants) == 1 && len(s.defaultTenant.controlHosts) == 0 && path == s.defaultTenant.upgradePath {
		return s.defaultTenant
	}
	return nil
}

func (s *Server) publicTenantForHost(host string) *relayTenant {
	if host == "" || s.reservedHosts[host] {
		return nil
	}
	if len(s.tenants) == 1 && len(s.defaultTenant.suffixes) == 0 {
		return s.defaultTenant
	}
	for _, t := range s.tenants {
		if t.matchesSuffix(host) {
			return t
		}
	}
	return nil
}

func (s *Server) isDomainAllowedForTenant(tenant *relayTenant, domain string) bool {
	if tenant == nil || domain == "" || s.reservedHosts[domain] {
		return false
	}
	return tenant.matchesSuffix(domain)
}

func hasValidTokenFormatWithPrefix(prefix, token string) bool {
	if !strings.HasPrefix(token, prefix+".") || len(token) > 4096 {
		return false
	}
	parts := strings.Split(token, ".")
	return len(parts) == 3 && parts[0] == prefix && len(parts[1]) > 0 && len(parts[2]) > 0
}
