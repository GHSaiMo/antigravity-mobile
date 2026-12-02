package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnv(t *testing.T) {
	tempDir := t.TempDir()
	envPath := filepath.Join(tempDir, ".env")
	content := `
# Comment line
APNS_RELAY_URL="https://custom-relay.example.com/"
NOTIFICATION_GROUP='MyAntigravity'
FCM_SERVER_KEY=test_fcm_key
FCM_DEVICE_TOKEN=test_fcm_token
`
	if err := os.WriteFile(envPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp .env: %v", err)
	}

	t.Setenv("APNS_RELAY_URL", "")
	t.Setenv("NOTIFICATION_GROUP", "")
	t.Setenv("FCM_SERVER_KEY", "")
	t.Setenv("FCM_DEVICE_TOKEN", "")
	t.Setenv("FCM_ENABLE", "")
	t.Setenv("NOTIFICATION_ENABLE", "")

	LoadDotEnv(envPath)

	cfg := GetNotificationConfig()
	if !cfg.Enabled {
		t.Errorf("expected cfg.Enabled = true, got false")
	}
	if cfg.APNSRelayURL != "https://custom-relay.example.com" {
		t.Errorf("unexpected APNSRelayURL: %s", cfg.APNSRelayURL)
	}
	if cfg.Group != "MyAntigravity" {
		t.Errorf("unexpected group: %s", cfg.Group)
	}
	if cfg.IconURL != DefaultAntigravityIcon {
		t.Errorf("unexpected icon: %s", cfg.IconURL)
	}
}

func TestGetCloudflareConfig(t *testing.T) {
	// 1. Test defaults
	t.Setenv("CF_EDGE_IP_VERSION", "")
	t.Setenv("TUNNEL_EDGE_IP_VERSION", "")
	t.Setenv("CF_PROTOCOL", "")
	t.Setenv("TUNNEL_TRANSPORT_PROTOCOL", "")
	t.Setenv("CF_REGION", "")
	t.Setenv("TUNNEL_REGION", "")
	t.Setenv("CF_DNS_RESOLVERS", "")
	t.Setenv("TUNNEL_DNS_RESOLVER_ADDRS", "")

	cfg := GetCloudflareConfig()
	if cfg.EdgeIPVersion != "auto" {
		t.Errorf("expected default EdgeIPVersion = auto, got %s", cfg.EdgeIPVersion)
	}
	if cfg.Protocol != "http2" {
		t.Errorf("expected default Protocol = http2, got %s", cfg.Protocol)
	}
	if !cfg.Enabled {
		t.Errorf("expected default Enabled = true")
	}
	if cfg.DNSResolvers != "" {
		t.Errorf("expected default DNSResolvers = '', got %s", cfg.DNSResolvers)
	}

	// 2. Test overrides
	t.Setenv("CF_EDGE_IP_VERSION", "4")
	t.Setenv("CF_PROTOCOL", "quic")
	t.Setenv("CF_REGION", "us")
	t.Setenv("CF_DNS_RESOLVERS", "1.1.1.1:53")

	cfgOverridden := GetCloudflareConfig()
	if cfgOverridden.EdgeIPVersion != "4" {
		t.Errorf("expected overridden EdgeIPVersion = 4, got %s", cfgOverridden.EdgeIPVersion)
	}
	if cfgOverridden.Protocol != "quic" {
		t.Errorf("expected overridden Protocol = quic, got %s", cfgOverridden.Protocol)
	}
	if cfgOverridden.Region != "us" {
		t.Errorf("expected overridden Region = us, got %s", cfgOverridden.Region)
	}
	if cfgOverridden.DNSResolvers != "1.1.1.1:53" {
		t.Errorf("expected overridden DNSResolvers = 1.1.1.1:53, got %s", cfgOverridden.DNSResolvers)
	}
}

func TestGetEnableIPv6(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ENABLE_IPV6", "")
	t.Setenv("MGY_ENABLE_IPV6", "")
	if GetEnableIPv6() {
		t.Fatalf("expected default GetEnableIPv6() = false")
	}

	t.Setenv("MGY_ENABLE_IPV6", "1")
	if !GetEnableIPv6() {
		t.Fatalf("expected MGY_ENABLE_IPV6=1 to enable IPv6")
	}

	t.Setenv("MULTIGRAVITY_ENABLE_IPV6", "false")
	if GetEnableIPv6() {
		t.Fatalf("expected MULTIGRAVITY_ENABLE_IPV6=false to take precedence over MGY_ENABLE_IPV6")
	}

	t.Setenv("MULTIGRAVITY_ENABLE_IPV6", "true")
	if !GetEnableIPv6() {
		t.Fatalf("expected MULTIGRAVITY_ENABLE_IPV6=true to enable IPv6")
	}
}

func TestGetTLSConfig(t *testing.T) {
	t.Setenv("MGY_TLS_CERT", "")
	t.Setenv("MULTIGRAVITY_TLS_CERT", "")
	t.Setenv("MGY_TLS_KEY", "")
	t.Setenv("MULTIGRAVITY_TLS_KEY", "")
	t.Setenv("MGY_TLS_PORT", "")
	t.Setenv("MULTIGRAVITY_TLS_PORT", "")

	def := GetTLSConfig()
	if def.Enabled() || def.Port != DefaultTLSPort {
		t.Fatalf("unexpected default TLSConfig: %+v", def)
	}

	t.Setenv("MULTIGRAVITY_TLS_CERT", "/etc/certs/fullchain.pem")
	t.Setenv("MULTIGRAVITY_TLS_KEY", "/etc/certs/privkey.pem")
	t.Setenv("MULTIGRAVITY_TLS_PORT", "59443")
	cfg := GetTLSConfig()
	if !cfg.Enabled() || cfg.CertFile != "/etc/certs/fullchain.pem" || cfg.KeyFile != "/etc/certs/privkey.pem" || cfg.Port != 59443 {
		t.Fatalf("unexpected TLSConfig from MULTIGRAVITY_*: %+v", cfg)
	}

	t.Setenv("MGY_TLS_CERT", "/tmp/a.crt")
	t.Setenv("MGY_TLS_KEY", "/tmp/a.key")
	t.Setenv("MGY_TLS_PORT", "443")
	cfg2 := GetTLSConfig()
	if cfg2.CertFile != "/tmp/a.crt" || cfg2.KeyFile != "/tmp/a.key" || cfg2.Port != 443 {
		t.Fatalf("expected MGY_TLS_* precedence, got: %+v", cfg2)
	}
}

func TestGetCLIConfig(t *testing.T) {
	t.Setenv("MGY_AUTO_START_CLI", "")
	t.Setenv("MULTIGRAVITY_AUTO_START_CLI", "")
	t.Setenv("MGY_CLI_BINARY", "")
	t.Setenv("MULTIGRAVITY_CLI_BINARY", "")
	t.Setenv("MGY_UPSTREAM_CSRF_TOKEN", "")
	t.Setenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN", "")

	if GetAutoStartCLI() {
		t.Fatalf("expected default GetAutoStartCLI() = false")
	}
	if GetCLIBinaryPath() != "" {
		t.Fatalf("expected default GetCLIBinaryPath() = ''")
	}
	if GetUpstreamCSRFToken() != "" {
		t.Fatalf("expected default GetUpstreamCSRFToken() = ''")
	}

	t.Setenv("MULTIGRAVITY_AUTO_START_CLI", "1")
	if !GetAutoStartCLI() {
		t.Fatalf("expected MULTIGRAVITY_AUTO_START_CLI=1 to enable auto-start CLI")
	}
	t.Setenv("MGY_AUTO_START_CLI", "false")
	if GetAutoStartCLI() {
		t.Fatalf("expected MGY_AUTO_START_CLI=false to take precedence over MULTIGRAVITY_AUTO_START_CLI")
	}

	t.Setenv("MULTIGRAVITY_CLI_BINARY", "/opt/bin/antigravity-cli")
	if got := GetCLIBinaryPath(); got != "/opt/bin/antigravity-cli" {
		t.Fatalf("GetCLIBinaryPath() = %q, want /opt/bin/antigravity-cli", got)
	}
	t.Setenv("MGY_CLI_BINARY", "/usr/local/bin/agy")
	if got := GetCLIBinaryPath(); got != "/usr/local/bin/agy" {
		t.Fatalf("GetCLIBinaryPath() = %q, want /usr/local/bin/agy", got)
	}

	t.Setenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN", "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee")
	if got := GetUpstreamCSRFToken(); got != "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee" {
		t.Fatalf("GetUpstreamCSRFToken() = %q", got)
	}
	t.Setenv("MGY_UPSTREAM_CSRF_TOKEN", "11111111-2222-4333-8444-555555555555")
	if got := GetUpstreamCSRFToken(); got != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("GetUpstreamCSRFToken() = %q, want MGY_ precedence", got)
	}
}

func TestGetUpstreamLaunchConfig(t *testing.T) {
	t.Setenv("MGY_ALLOW_REMOTE_LAUNCH", "")
	t.Setenv("MULTIGRAVITY_ALLOW_REMOTE_LAUNCH", "")
	t.Setenv("MGY_AUTO_LAUNCH_UPSTREAM", "")
	t.Setenv("MULTIGRAVITY_AUTO_LAUNCH_UPSTREAM", "")
	t.Setenv("MGY_DESKTOP_APP_PATH", "")
	t.Setenv("MULTIGRAVITY_DESKTOP_APP_PATH", "")

	if !GetAllowRemoteLaunch() {
		t.Fatalf("expected default GetAllowRemoteLaunch() = true")
	}
	if got := GetAutoLaunchUpstream(); got != "off" {
		t.Fatalf("expected default GetAutoLaunchUpstream() = off, got %q", got)
	}
	if got := GetDesktopAppPath(); got != "" {
		t.Fatalf("expected default GetDesktopAppPath() = '', got %q", got)
	}

	t.Setenv("MULTIGRAVITY_ALLOW_REMOTE_LAUNCH", "0")
	if GetAllowRemoteLaunch() {
		t.Fatalf("expected MULTIGRAVITY_ALLOW_REMOTE_LAUNCH=0 to disable remote launch")
	}
	t.Setenv("MGY_ALLOW_REMOTE_LAUNCH", "true")
	if !GetAllowRemoteLaunch() {
		t.Fatalf("expected MGY_ALLOW_REMOTE_LAUNCH=true precedence")
	}

	t.Setenv("MGY_AUTO_LAUNCH_UPSTREAM", "desktop")
	if got := GetAutoLaunchUpstream(); got != "desktop" {
		t.Fatalf("GetAutoLaunchUpstream() = %q, want desktop", got)
	}
	t.Setenv("MGY_AUTO_LAUNCH_UPSTREAM", "cli")
	if got := GetAutoLaunchUpstream(); got != "cli" {
		t.Fatalf("GetAutoLaunchUpstream() = %q, want cli", got)
	}

	t.Setenv("MGY_DESKTOP_APP_PATH", "/Applications/Antigravity.app")
	if got := GetDesktopAppPath(); got != "/Applications/Antigravity.app" {
		t.Fatalf("GetDesktopAppPath() = %q", got)
	}
}


