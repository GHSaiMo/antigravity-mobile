package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"antigravity-mobile/internal/securefile"
	"antigravity-mobile/internal/testutil"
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

func TestGetDualUpstream(t *testing.T) {
	t.Setenv("MGY_DUAL_UPSTREAM", "")
	t.Setenv("MULTIGRAVITY_DUAL_UPSTREAM", "")

	if GetDualUpstream() {
		t.Fatalf("expected default GetDualUpstream() = false")
	}

	t.Setenv("MULTIGRAVITY_DUAL_UPSTREAM", "1")
	if !GetDualUpstream() {
		t.Fatalf("expected MULTIGRAVITY_DUAL_UPSTREAM=1 to enable dual upstream")
	}

	t.Setenv("MGY_DUAL_UPSTREAM", "0")
	if GetDualUpstream() {
		t.Fatalf("expected MGY_DUAL_UPSTREAM=0 to take precedence over MULTIGRAVITY_DUAL_UPSTREAM")
	}

	t.Setenv("MGY_DUAL_UPSTREAM", "true")
	if !GetDualUpstream() {
		t.Fatalf("expected MGY_DUAL_UPSTREAM=true to enable dual upstream")
	}
}

func TestLoadDotEnv_SecurityPrecedenceAndChmodBoundary(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	parentDir := filepath.Join(root, "parent")
	workDir := filepath.Join(parentDir, "child")
	for _, d := range []string{dataDir, workDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}

	// Write untrusted .env files in CWD and parent directory with 0644 permissions.
	cwdEnv := filepath.Join(workDir, ".env")
	parentEnv := filepath.Join(parentDir, ".env")
	dataEnv := filepath.Join(dataDir, ".env")
	if err := os.WriteFile(cwdEnv, []byte("TEST_SEC_CWD=from_cwd\nTEST_SEC_PRECEDENCE=from_cwd\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(parentEnv, []byte("TEST_SEC_PARENT=from_parent\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataEnv, []byte("TEST_SEC_DATA=from_data\nTEST_SEC_PRECEDENCE=from_data\n"), 0644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(workDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	// 1. Default LoadDotEnv(): MUST NOT load CWD ./.env or ../.env; MUST load GetDataDir()/.env and chmod it to 0600.
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	t.Setenv("MULTIGRAVITY_ENV", "")
	t.Setenv("MULTIGRAVITY_LOAD_CWD_ENV", "")
	t.Setenv("TEST_SEC_CWD", "")
	t.Setenv("TEST_SEC_PARENT", "")
	t.Setenv("TEST_SEC_DATA", "")
	t.Setenv("TEST_SEC_PRECEDENCE", "")

	LoadDotEnv()

	if got := os.Getenv("TEST_SEC_CWD"); got != "" {
		t.Fatalf("default LoadDotEnv must NOT load CWD ./.env, got %q", got)
	}
	if got := os.Getenv("TEST_SEC_PARENT"); got != "" {
		t.Fatalf("default LoadDotEnv must NOT load ../.env, got %q", got)
	}
	if got := os.Getenv("TEST_SEC_DATA"); got != "from_data" {
		t.Fatalf("default LoadDotEnv did not load dataDir/.env, got %q", got)
	}
	securefile.AssertPrivateFile(t, dataEnv)
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(cwdEnv); err != nil || fi.Mode().Perm() != 0644 {
			t.Fatalf("expected CWD .env permissions untouched (0644), got %v (err=%v)", fi.Mode().Perm(), err)
		}
	} else if err := securefile.VerifyPrivateFile(cwdEnv); err == nil {
		t.Fatalf("expected CWD .env ACL untouched on Windows")
	}

	// 2. Explicit opt-in MULTIGRAVITY_LOAD_CWD_ENV=true loads ./.env (still NEVER ../.env) and NEVER chmods ./.env.
	t.Setenv("MULTIGRAVITY_LOAD_CWD_ENV", "TRUE")
	t.Setenv("TEST_SEC_CWD", "")
	t.Setenv("TEST_SEC_PARENT", "")
	t.Setenv("TEST_SEC_PRECEDENCE", "")

	LoadDotEnv()

	if got := os.Getenv("TEST_SEC_CWD"); got != "from_cwd" {
		t.Fatalf("opt-in MULTIGRAVITY_LOAD_CWD_ENV=TRUE expected ./.env loaded, got %q", got)
	}
	if got := os.Getenv("TEST_SEC_PARENT"); got != "" {
		t.Fatalf("opt-in MULTIGRAVITY_LOAD_CWD_ENV must still NEVER load ../.env, got %q", got)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(cwdEnv); err != nil || fi.Mode().Perm() != 0644 {
			t.Fatalf("opt-in CWD .env must NOT be silently chmodded, got %v (err=%v)", fi.Mode().Perm(), err)
		}
	} else if err := securefile.VerifyPrivateFile(cwdEnv); err == nil {
		t.Fatalf("opt-in CWD .env must NOT have its Windows ACL silently restricted")
	}

	// 3. Explicit MULTIGRAVITY_ENV is loaded and chmodded to 0600, while symlink .env is skipped.
	explicitEnv := filepath.Join(root, "explicit.env")
	if err := os.WriteFile(explicitEnv, []byte("TEST_SEC_EXPLICIT=from_explicit\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MULTIGRAVITY_LOAD_CWD_ENV", "")
	t.Setenv("MULTIGRAVITY_ENV", explicitEnv)
	t.Setenv("TEST_SEC_EXPLICIT", "")

	LoadDotEnv()

	if got := os.Getenv("TEST_SEC_EXPLICIT"); got != "from_explicit" {
		t.Fatalf("expected explicit MULTIGRAVITY_ENV loaded, got %q", got)
	}
	securefile.AssertPrivateFile(t, explicitEnv)

	if runtime.GOOS != "windows" {
		targetFile := filepath.Join(root, "real_secret.env")
		symlinkFile := filepath.Join(root, "link.env")
		if err := os.WriteFile(targetFile, []byte("TEST_SEC_SYMLINK=from_symlink\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(targetFile, symlinkFile); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		t.Setenv("MULTIGRAVITY_ENV", symlinkFile)
		t.Setenv("TEST_SEC_SYMLINK", "")
		LoadDotEnv(symlinkFile)
		if got := os.Getenv("TEST_SEC_SYMLINK"); got != "" {
			t.Fatalf("expected symlink .env to be skipped, got %q", got)
		}
		if fi, err := os.Stat(targetFile); err != nil || fi.Mode().Perm() != 0644 {
			t.Fatalf("symlink target permissions must remain untouched (0644), got %v", fi.Mode().Perm())
		}
	}
}

func TestPushChannelsConfigAndEnvChannels(t *testing.T) {
	tmpHome := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_PUSH_CHANNELS_PATH", "")
	t.Setenv("MGY_PUSH_WEB_URL", "")
	t.Setenv("BARK_URL", "")
	t.Setenv("BARK_ENC_KEY", "")
	t.Setenv("BARK_GROUP", "")
	t.Setenv("BARK_ICON", "")
	t.Setenv("BARK_WEB_URL", "")
	t.Setenv("BARK_AUTO_RECALL", "")
	t.Setenv("FEISHU_WEBHOOK_URL", "")
	t.Setenv("FEISHU_WEBHOOK_SECRET", "")
	t.Setenv("DINGTALK_WEBHOOK_URL", "")
	t.Setenv("DINGTALK_WEBHOOK_SECRET", "")
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	t.Setenv("TELEGRAM_CHAT_ID", "")
	t.Setenv("TELEGRAM_API_BASE", "")
	t.Setenv("DISCORD_WEBHOOK_URL", "")
	t.Setenv("SLACK_WEBHOOK_URL", "")
	t.Setenv("WEBHOOK_URL", "")
	t.Setenv("WEBHOOK_SECRET", "")

	// 1. Default-OFF when unset; default PushChannelsPath under GetDataDir()
	cfg := GetNotificationConfig()
	wantPath := filepath.Join(GetDataDir(), "push_channels.json")
	if cfg.PushChannelsPath != wantPath {
		t.Fatalf("expected default PushChannelsPath=%q, got %q", wantPath, cfg.PushChannelsPath)
	}
	if got := GetEnvPushChannels(); len(got) != 0 {
		t.Fatalf("expected 0 env push channels when unset, got %d", len(got))
	}

	// 2. Custom path override + all 7 env providers populated
	customPath := filepath.Join(tmpHome, "custom_channels.json")
	t.Setenv("MULTIGRAVITY_PUSH_CHANNELS_PATH", customPath)
	t.Setenv("MGY_PUSH_WEB_URL", "https://web.example.com/")
	t.Setenv("BARK_URL", "https://api.day.app/TestKey123")
	t.Setenv("BARK_ENC_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("BARK_GROUP", "MyDev")
	t.Setenv("BARK_ICON", "https://cdn.example.com/icon.png")
	t.Setenv("BARK_WEB_URL", "https://bark-web.example.com/")
	t.Setenv("BARK_AUTO_RECALL", "0")
	t.Setenv("FEISHU_WEBHOOK_URL", "https://open.feishu.cn/open-apis/bot/v2/hook/abc")
	t.Setenv("FEISHU_WEBHOOK_SECRET", "feishu-sec")
	t.Setenv("DINGTALK_WEBHOOK_URL", "https://oapi.dingtalk.com/robot/send?access_token=abc")
	t.Setenv("DINGTALK_WEBHOOK_SECRET", "ding-sec")
	t.Setenv("TELEGRAM_BOT_TOKEN", "123456:ABCDEF")
	t.Setenv("TELEGRAM_CHAT_ID", "-100999")
	t.Setenv("TELEGRAM_API_BASE", "https://tg-proxy.example.com/")
	t.Setenv("DISCORD_WEBHOOK_URL", "https://discord.com/api/webhooks/123456789012345678/AbCdEfGhIjKlMnOpQrStUvWx")
	t.Setenv("SLACK_WEBHOOK_URL", "https://hooks.slack.com/services/example-team/example-bot/example-token")
	t.Setenv("WEBHOOK_URL", "https://hooks.example.com/notify")
	t.Setenv("WEBHOOK_SECRET", "wh-sec")

	cfg = GetNotificationConfig()
	if cfg.PushChannelsPath != customPath {
		t.Fatalf("expected custom PushChannelsPath=%q, got %q", customPath, cfg.PushChannelsPath)
	}
	if cfg.PushWebBaseURL != "https://web.example.com" {
		t.Fatalf("expected trimmed PushWebBaseURL, got %q", cfg.PushWebBaseURL)
	}

	envs := GetEnvPushChannels()
	if len(envs) != 7 {
		t.Fatalf("expected 7 env push channels, got %d: %+v", len(envs), envs)
	}
	byType := map[string]EnvPushChannel{}
	for _, ch := range envs {
		byType[ch.Type] = ch
	}
	bark := byType["bark"]
	if bark.Group != "MyDev" || bark.WebBaseURL != "https://bark-web.example.com" || bark.AutoRecall == nil || *bark.AutoRecall {
		t.Fatalf("unexpected bark env config: %+v", bark)
	}
	feishu := byType["feishu"]
	if feishu.Secret != "feishu-sec" || feishu.WebBaseURL != "https://web.example.com" {
		t.Fatalf("unexpected feishu env config: %+v", feishu)
	}
	tg := byType["telegram"]
	if tg.URL != "https://tg-proxy.example.com" || tg.BotToken != "123456:ABCDEF" || tg.ChatID != "-100999" {
		t.Fatalf("unexpected telegram env config: %+v", tg)
	}
	dc := byType["discord"]
	if dc.ID != "env-discord" || dc.Name != "Discord (ENV)" || dc.URL != "https://discord.com/api/webhooks/123456789012345678/AbCdEfGhIjKlMnOpQrStUvWx" || dc.WebBaseURL != "https://web.example.com" {
		t.Fatalf("unexpected discord env config: %+v", dc)
	}
	sl := byType["slack"]
	if sl.ID != "env-slack" || sl.Name != "Slack (ENV)" || sl.URL != "https://hooks.slack.com/services/example-team/example-bot/example-token" || sl.WebBaseURL != "https://web.example.com" {
		t.Fatalf("unexpected slack env config: %+v", sl)
	}
	wh := byType["webhook"]
	if wh.Secret != "wh-sec" || wh.WebBaseURL != "https://web.example.com" {
		t.Fatalf("unexpected webhook env config: %+v", wh)
	}
}

func TestPushRelayFallbackAndFCMDefaults(t *testing.T) {
	for _, k := range []string{
		"APNS_RELAY_URL", "PUSH_RELAY_URL", "APNS_RELAY_FALLBACK_URL", "PUSH_RELAY_FALLBACK_URL",
		"APNS_RELAY_AUTH_TOKEN", "FCM_RELAY_URL", "FCM_RELAY_FALLBACK_URL", "FCM_RELAY_AUTH_TOKEN",
		"FCM_ENABLE", "FCM_ENABLED", "FCM_SERVER_KEY", "FCM_DEVICE_TOKEN", "FCM_ENDPOINT",
	} {
		t.Setenv(k, "")
	}

	// 1. Official default primary gets automatic push-cf fallback for both APNs & FCM.
	cfg := GetNotificationConfig()
	if cfg.APNSRelayURL != DefaultAPNSRelayURL || cfg.APNSRelayFallbackURL != DefaultPushRelayFallbackURL {
		t.Fatalf("unexpected default APNs relay config: primary=%q fallback=%q", cfg.APNSRelayURL, cfg.APNSRelayFallbackURL)
	}
	if cfg.FCMRelayURL != DefaultAPNSRelayURL || cfg.FCMRelayFallbackURL != DefaultPushRelayFallbackURL {
		t.Fatalf("unexpected default FCM relay config: primary=%q fallback=%q", cfg.FCMRelayURL, cfg.FCMRelayFallbackURL)
	}
	if cfg.FCMEndpoint != "" || cfg.FCMDisabled {
		t.Fatalf("expected empty legacy FCMEndpoint and FCMDisabled=false by default, got endpoint=%q disabled=%v", cfg.FCMEndpoint, cfg.FCMDisabled)
	}

	// 2. Custom self-hosted primary MUST NOT leak traffic to official Cloudflare fallback.
	t.Setenv("APNS_RELAY_URL", "https://my-private-push.example.com/")
	t.Setenv("APNS_RELAY_AUTH_TOKEN", "priv-tok")
	cfgCustom := GetNotificationConfig()
	if cfgCustom.APNSRelayURL != "https://my-private-push.example.com" || cfgCustom.APNSRelayFallbackURL != "" {
		t.Fatalf("custom primary must disable default fallback: primary=%q fallback=%q", cfgCustom.APNSRelayURL, cfgCustom.APNSRelayFallbackURL)
	}
	if cfgCustom.FCMRelayURL != "https://my-private-push.example.com" || cfgCustom.FCMRelayFallbackURL != "" || cfgCustom.FCMRelayAuthToken != "priv-tok" {
		t.Fatalf("FCM should inherit custom relay + auth without fallback: %+v", cfgCustom)
	}

	// 3. Explicit PUSH_RELAY_FALLBACK_URL=off disables fallback even on official primary; FCM_ENABLED=0 marks FCMDisabled.
	t.Setenv("APNS_RELAY_URL", "https://push.jiuge.space")
	t.Setenv("PUSH_RELAY_FALLBACK_URL", "off")
	t.Setenv("FCM_ENABLED", "0")
	cfgOff := GetNotificationConfig()
	if cfgOff.APNSRelayFallbackURL != "" || cfgOff.FCMRelayFallbackURL != "" {
		t.Fatalf("expected fallback disabled when PUSH_RELAY_FALLBACK_URL=off, got apns=%q fcm=%q", cfgOff.APNSRelayFallbackURL, cfgOff.FCMRelayFallbackURL)
	}
	if !cfgOff.FCMDisabled || cfgOff.FCMEnabled {
		t.Fatalf("expected FCMDisabled=true when FCM_ENABLED=0, got %+v", cfgOff)
	}
}
