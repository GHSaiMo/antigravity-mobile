package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/relay"
)

type relayTenantSpec struct {
	ID                  string   `json:"id"`
	ServiceName         string   `json:"service_name,omitempty"`
	TokenPrefix         string   `json:"token_prefix,omitempty"`
	UpgradePath         string   `json:"upgrade_path,omitempty"`
	PoolMaxHeader       string   `json:"pool_max_header,omitempty"`
	ProxyHeader         string   `json:"proxy_header,omitempty"`
	SigningSecret       string   `json:"signing_secret"`
	ExtraSigningSecrets []string `json:"extra_signing_secrets,omitempty"`
	ControlHosts        []string `json:"control_hosts"`
	AllowedSuffixes     []string `json:"allowed_suffixes"`
	ReservedHosts       []string `json:"reserved_hosts,omitempty"`
	MaxTunnels          int      `json:"max_tunnels,omitempty"`
	MaxStreamsPerTunnel int      `json:"max_streams_per_tunnel,omitempty"`
	TokenMaxAge         string   `json:"token_max_age,omitempty"`
	DisableOfflineHTML  *bool    `json:"disable_offline_html,omitempty"`
	TLSCert             string   `json:"tls_cert,omitempty"`
	TLSKey              string   `json:"tls_key,omitempty"`
	TLSNames            []string `json:"tls_names,omitempty"`
}

type sniCertSpec struct {
	Label      string
	CertPath   string
	KeyPath    string
	ExactHosts []string
	Suffixes   []string
}

type sniSuffixCert struct {
	suffix string
	cert   *tls.Certificate
}

type sniCertStore struct {
	defaultCert *tls.Certificate
	exact       map[string]*tls.Certificate
	suffixes    []sniSuffixCert
}

type sniCertManager struct {
	defaultCertPath string
	defaultKeyPath  string
	routes          []sniCertSpec
	store           atomic.Pointer[sniCertStore]
}

func loadRelayTenantSpecs(filePath, inlineJSON string) ([]relay.TenantConfig, []sniCertSpec, error) {
	filePath = strings.TrimSpace(filePath)
	inlineJSON = strings.TrimSpace(inlineJSON)
	if filePath != "" && inlineJSON != "" {
		return nil, nil, fmt.Errorf("cannot set both MGY_RELAY_TENANTS_FILE (-tenants-file) and MGY_RELAY_TENANTS (-tenants)")
	}
	var raw []byte
	if filePath != "" {
		b, err := os.ReadFile(filePath)
		if err != nil {
			return nil, nil, fmt.Errorf("read tenants file %q: %w", filePath, err)
		}
		raw = b
	} else if inlineJSON != "" {
		raw = []byte(inlineJSON)
	} else {
		return nil, nil, nil
	}

	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, nil, nil
	}

	var specs []relayTenantSpec
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &specs); err != nil {
			return nil, nil, fmt.Errorf("parse relay tenants JSON array: %w", err)
		}
	} else if strings.HasPrefix(trimmed, "{") {
		var wrapper struct {
			Tenants []relayTenantSpec `json:"tenants"`
		}
		if err := json.Unmarshal([]byte(trimmed), &wrapper); err != nil {
			return nil, nil, fmt.Errorf("parse relay tenants JSON object: %w", err)
		}
		specs = wrapper.Tenants
	} else {
		return nil, nil, fmt.Errorf("relay tenants config must be a JSON array or {\"tenants\": [...]}")
	}

	tenants := make([]relay.TenantConfig, 0, len(specs))
	tlsSpecs := make([]sniCertSpec, 0, len(specs))
	for i, sp := range specs {
		var tokenMaxAge time.Duration
		if rawAge := strings.TrimSpace(sp.TokenMaxAge); rawAge != "" && rawAge != "0" {
			d, err := time.ParseDuration(rawAge)
			if err != nil || d < 0 {
				return nil, nil, fmt.Errorf("tenant[%d] (%s): invalid token_max_age %q", i, sp.ID, sp.TokenMaxAge)
			}
			tokenMaxAge = d
		}

		// Secondary tenants default to JSON-only 503 responses unless explicitly opting into HTML.
		disableOfflineHTML := true
		if sp.DisableOfflineHTML != nil {
			disableOfflineHTML = *sp.DisableOfflineHTML
		}

		certPath := strings.TrimSpace(sp.TLSCert)
		keyPath := strings.TrimSpace(sp.TLSKey)
		if (certPath != "") != (keyPath != "") {
			return nil, nil, fmt.Errorf("tenant[%d] (%s): tls_cert and tls_key must both be set or both empty", i, sp.ID)
		}

		tenants = append(tenants, relay.TenantConfig{
			ID:                  sp.ID,
			ServiceName:         sp.ServiceName,
			TokenPrefix:         sp.TokenPrefix,
			UpgradePath:         sp.UpgradePath,
			PoolMaxHeader:       sp.PoolMaxHeader,
			ProxyHeader:         sp.ProxyHeader,
			SigningSecret:       sp.SigningSecret,
			ExtraSigningSecrets: sp.ExtraSigningSecrets,
			ControlHosts:        sp.ControlHosts,
			AllowedSuffixes:     sp.AllowedSuffixes,
			ReservedHosts:       sp.ReservedHosts,
			MaxTunnels:          sp.MaxTunnels,
			MaxStreamsPerTunnel: sp.MaxStreamsPerTunnel,
			TokenMaxAge:         tokenMaxAge,
			DisableOfflineHTML:  disableOfflineHTML,
		})

		if certPath != "" {
			exact, suffixes := deriveTenantTLSMatchers(sp)
			tlsSpecs = append(tlsSpecs, sniCertSpec{
				Label:      "tenant:" + strings.ToLower(strings.TrimSpace(sp.ID)),
				CertPath:   certPath,
				KeyPath:    keyPath,
				ExactHosts: exact,
				Suffixes:   suffixes,
			})
		}
	}

	return tenants, tlsSpecs, nil
}

func deriveTenantTLSMatchers(sp relayTenantSpec) (exactHosts []string, suffixes []string) {
	exactSeen := make(map[string]struct{})
	sufSeen := make(map[string]struct{})
	addExact := func(raw string) {
		h := normalizeHostname(raw)
		if h == "" {
			return
		}
		if _, ok := exactSeen[h]; ok {
			return
		}
		exactSeen[h] = struct{}{}
		exactHosts = append(exactHosts, h)
	}
	addSuffix := func(raw string) {
		s := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
		s = strings.TrimPrefix(s, "*")
		if s == "" {
			return
		}
		if !strings.HasPrefix(s, ".") {
			s = "." + s
		}
		if _, ok := sufSeen[s]; ok {
			return
		}
		sufSeen[s] = struct{}{}
		suffixes = append(suffixes, s)
	}

	if len(sp.TLSNames) > 0 {
		for _, name := range sp.TLSNames {
			n := strings.TrimSpace(strings.ToLower(name))
			if n == "" {
				continue
			}
			if strings.HasPrefix(n, "*.") || strings.HasPrefix(n, ".") {
				addSuffix(n)
			} else {
				addExact(n)
			}
		}
		return exactHosts, suffixes
	}

	for _, h := range sp.ControlHosts {
		addExact(h)
	}
	for _, s := range sp.AllowedSuffixes {
		addSuffix(s)
		bare := strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "."), ".")
		if bare != "" {
			addExact(bare)
		}
	}
	return exactHosts, suffixes
}

func validatePushTenantNoOverlap(pushHosts []string, tenants []relay.TenantConfig) error {
	if len(pushHosts) == 0 || len(tenants) == 0 {
		return nil
	}
	pushSet := make(map[string]struct{}, len(pushHosts))
	for _, h := range normalizeHostList(pushHosts) {
		pushSet[h] = struct{}{}
	}
	for _, t := range tenants {
		for _, ch := range normalizeHostList(t.ControlHosts) {
			if _, clash := pushSet[ch]; clash {
				return fmt.Errorf("tenant %q control host %q collides with MGY_PUSH_HOSTS", t.ID, ch)
			}
		}
	}
	return nil
}

func newSNICertManager(defaultCertPath, defaultKeyPath string, routes []sniCertSpec) (*sniCertManager, bool, error) {
	defaultCertPath = strings.TrimSpace(defaultCertPath)
	defaultKeyPath = strings.TrimSpace(defaultKeyPath)
	if defaultCertPath == "" && defaultKeyPath == "" {
		if len(routes) > 0 {
			return nil, false, fmt.Errorf("default TLS cert/key must be set when SNI certificates (%s) are configured", routes[0].Label)
		}
		return nil, false, nil
	}
	if defaultCertPath == "" || defaultKeyPath == "" {
		return nil, false, fmt.Errorf("both MGY_RELAY_TLS_CERT and MGY_RELAY_TLS_KEY must be set together")
	}

	mgr := &sniCertManager{
		defaultCertPath: defaultCertPath,
		defaultKeyPath:  defaultKeyPath,
		routes:          append([]sniCertSpec(nil), routes...),
	}
	if err := mgr.Reload(); err != nil {
		return nil, false, err
	}
	return mgr, true, nil
}

func (m *sniCertManager) Reload() error {
	defCert, err := tls.LoadX509KeyPair(m.defaultCertPath, m.defaultKeyPath)
	if err != nil {
		return fmt.Errorf("load default TLS keypair: %w", err)
	}

	exact := make(map[string]*tls.Certificate)
	suffixes := make([]sniSuffixCert, 0)
	for _, r := range m.routes {
		if r.CertPath == "" || r.KeyPath == "" {
			return fmt.Errorf("both cert and key path must be set for %s", r.Label)
		}
		loaded, err := tls.LoadX509KeyPair(r.CertPath, r.KeyPath)
		if err != nil {
			return fmt.Errorf("load TLS keypair (%s): %w", r.Label, err)
		}
		certPtr := &loaded
		for _, h := range normalizeHostList(r.ExactHosts) {
			exact[h] = certPtr
		}
		for _, rawSuf := range r.Suffixes {
			s := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(rawSuf)), ".")
			if s == "" {
				continue
			}
			if !strings.HasPrefix(s, ".") {
				s = "." + s
			}
			suffixes = append(suffixes, sniSuffixCert{suffix: s, cert: certPtr})
		}
	}

	// Longest suffix wins (e.g. ".hk1.modex.page" matches before ".modex.page").
	sort.SliceStable(suffixes, func(i, j int) bool {
		return len(suffixes[i].suffix) > len(suffixes[j].suffix)
	})

	m.store.Store(&sniCertStore{
		defaultCert: &defCert,
		exact:       exact,
		suffixes:    suffixes,
	})
	return nil
}

func (m *sniCertManager) TLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			return m.getCertificate(hello)
		},
	}
}

func (m *sniCertManager) getCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	st := m.store.Load()
	if st == nil {
		return nil, fmt.Errorf("no TLS certificates loaded")
	}
	if hello != nil {
		if sni := normalizeHostname(hello.ServerName); sni != "" {
			if c, ok := st.exact[sni]; ok {
				return c, nil
			}
			for _, r := range st.suffixes {
				if strings.HasSuffix(sni, r.suffix) && len(sni) > len(r.suffix) {
					return r.cert, nil
				}
			}
		}
	}
	return st.defaultCert, nil
}
