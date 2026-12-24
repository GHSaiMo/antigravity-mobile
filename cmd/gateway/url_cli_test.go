package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/tunnel"
)

func TestResolveGatewayAccessURLs_OfficialRelayFromLiveHeader(t *testing.T) {
	info := resolveGatewayAccessURLs(gatewayURLResolveDeps{
		Port: 58900,
		CFConfig: config.CloudflareConfig{
			Enabled:   true,
			WorkerURL: config.DefaultCloudflareWorkerURL,
		},
		DetectLANIPv4: func() string { return "192.168.50.10" },
		ProbeLive: func(port int) liveGatewayProbeResult {
			return liveGatewayProbeResult{
				Online:   true,
				Version:  "1.3.3",
				CloudURL: "https://r-825a5a50.tw2.multigravity.app",
				LANURL:   "http://192.168.50.10:58900/",
			}
		},
	})

	if !info.Online || info.LiveVersion != "1.3.3" {
		t.Fatalf("expected online v1.3.3, got online=%v ver=%q", info.Online, info.LiveVersion)
	}
	if info.PortalURL != "https://825a5a50.multigravity.app" {
		t.Fatalf("PortalURL = %q, want https://825a5a50.multigravity.app", info.PortalURL)
	}
	if info.LANURL != "http://192.168.50.10:58900" {
		t.Fatalf("LANURL = %q, want http://192.168.50.10:58900", info.LANURL)
	}
	if got := info.PrimaryShareURL(); got != "https://825a5a50.multigravity.app" {
		t.Fatalf("PrimaryShareURL = %q, want https://825a5a50.multigravity.app", got)
	}
	pub, isPortal := info.PrimaryPublicURL()
	if pub != "https://825a5a50.multigravity.app" || !isPortal {
		t.Fatalf("PrimaryPublicURL = (%q, %v), want permanent portal", pub, isPortal)
	}
}

func TestResolveGatewayAccessURLs_CachedRelayWhenOffline(t *testing.T) {
	info := resolveGatewayAccessURLs(gatewayURLResolveDeps{
		Port: 58900,
		CFConfig: config.CloudflareConfig{
			Enabled:   true,
			WorkerURL: config.DefaultCloudflareWorkerURL,
		},
		DetectLANIPv4: func() string { return "192.168.1.25" },
		LoadCachedCF: func() *tunnel.CFTunnelResult {
			return &tunnel.CFTunnelResult{
				Success:   true,
				Mode:      tunnel.ModeRelayV1,
				Subdomain: "r-abcd1234.hk1.multigravity.app",
				URL:       "https://r-abcd1234.hk1.multigravity.app",
			}
		},
		ProbeLive: func(port int) liveGatewayProbeResult {
			return liveGatewayProbeResult{Online: false}
		},
	})

	if info.Online {
		t.Fatal("expected offline status")
	}
	if info.PortalURL != "https://abcd1234.multigravity.app" {
		t.Fatalf("PortalURL = %q, want https://abcd1234.multigravity.app", info.PortalURL)
	}
	if info.LANURL != "http://192.168.1.25:58900" {
		t.Fatalf("LANURL = %q, want http://192.168.1.25:58900", info.LANURL)
	}
}

func TestResolveGatewayAccessURLs_BYORelayAndCustomDDNS(t *testing.T) {
	info := resolveGatewayAccessURLs(gatewayURLResolveDeps{
		Port: 58900,
		CFConfig: config.CloudflareConfig{
			Enabled:   true,
			WorkerURL: config.DefaultCloudflareWorkerURL,
		},
		CustomRelayCfg: config.CustomRelayConfig{
			Endpoint:  "wss://ctl.my-vps.example/_mgy_tunnel",
			Token:     "secret-tok",
			PublicURL: "https://r-deadbeef.my-vps.example",
		},
		DDNSHost:      "home.example.com",
		TLSCert:       "/tmp/cert.pem",
		TLSKey:        "/tmp/key.pem",
		TLSPort:       58943,
		DetectLANIPv4: func() string { return "10.0.0.8" },
	})

	if info.PortalURL != "" {
		t.Fatalf("BYO-Relay must not produce official portal URL, got %q", info.PortalURL)
	}
	if !info.PublicIsBYO || info.PublicURL != "https://r-deadbeef.my-vps.example" {
		t.Fatalf("BYO-Relay PublicURL = %q (isBYO=%v)", info.PublicURL, info.PublicIsBYO)
	}
	if info.CustomHTTPSURL != "https://home.example.com:58943" {
		t.Fatalf("CustomHTTPSURL = %q, want https://home.example.com:58943", info.CustomHTTPSURL)
	}
	if got := info.PrimaryShareURL(); got != "https://r-deadbeef.my-vps.example" {
		t.Fatalf("PrimaryShareURL = %q, want BYO-Relay URL", got)
	}
}

func TestResolveGatewayAccessURLs_LANOnly(t *testing.T) {
	info := resolveGatewayAccessURLs(gatewayURLResolveDeps{
		Port:          58900,
		CFConfig:      config.CloudflareConfig{Enabled: false},
		DetectLANIPv4: func() string { return "192.168.88.12" },
	})

	if info.PortalURL != "" || info.PublicURL != "" || info.CustomHTTPSURL != "" {
		t.Fatalf("unexpected public URLs in LAN-only mode: %+v", info)
	}
	if got := info.PrimaryShareURL(); got != "http://192.168.88.12:58900" {
		t.Fatalf("PrimaryShareURL = %q, want LAN URL", got)
	}
	if pub, _ := info.PrimaryPublicURL(); pub != "" {
		t.Fatalf("PrimaryPublicURL = %q, want empty", pub)
	}
}

func TestRenderURLCommand_PlainCopyOpenAndViewPaths(t *testing.T) {
	i18n.Init("en")
	info := gatewayAccessURLs{
		Port:          58900,
		Online:        true,
		LiveVersion:   "1.3.3",
		PortalURL:     "https://825a5a50.multigravity.app",
		LANURL:        "http://192.168.50.10:58900",
		LocalURL:      "http://127.0.0.1:58900",
		TunnelEnabled: true,
	}

	var stdout, stderr bytes.Buffer
	var copied, opened string
	renderURLCommand(&stdout, &stderr, urlCommandOptions{
		Info:        info,
		Plain:       true,
		CopyClip:    true,
		OpenBrowser: true,
		PWA:         true,
		CopyFn: func(s string) error {
			copied = s
			return nil
		},
		OpenFn: func(s string) error {
			opened = s
			return nil
		},
	})

	if got := strings.TrimSpace(stdout.String()); got != "https://825a5a50.multigravity.app/pwa" {
		t.Fatalf("plain stdout = %q, want https://825a5a50.multigravity.app/pwa", got)
	}
	if copied != "https://825a5a50.multigravity.app/pwa" {
		t.Fatalf("copied = %q, want https://825a5a50.multigravity.app/pwa", copied)
	}
	if opened != "http://127.0.0.1:58900/pwa" {
		t.Fatalf("opened = %q, want http://127.0.0.1:58900/pwa", opened)
	}
	if !strings.Contains(stderr.String(), "Copied URL") {
		t.Fatalf("expected copy confirmation on stderr in plain mode, got %q", stderr.String())
	}
}

func TestRenderURLCommand_BannerOutput(t *testing.T) {
	i18n.Init("zh")
	info := gatewayAccessURLs{
		Port:          58900,
		Online:        true,
		LiveVersion:   "1.3.3",
		PortalURL:     "https://825a5a50.multigravity.app",
		LANURL:        "http://192.168.50.10:58900",
		LocalURL:      "http://127.0.0.1:58900",
		TunnelEnabled: true,
	}

	var stdout, stderr bytes.Buffer
	renderURLCommand(&stdout, &stderr, urlCommandOptions{Info: info})

	out := stdout.String()
	for _, needle := range []string{
		"https://825a5a50.multigravity.app",
		"http://192.168.50.10:58900",
		"http://127.0.0.1:58900",
		"🟢 在线 (v1.3.3)",
		"/desktop",
		"/pwa",
	} {
		if !strings.Contains(out, needle) {
			t.Fatalf("expected %q in banner output:\n%s", needle, out)
		}
	}
}

func TestProbeLiveGatewayHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/version" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Antigravity-Cloud-URL", "https://r-1122aabb.tw2.multigravity.app")
		w.Header().Set("X-Antigravity-Lan-URL", "http://192.168.50.20:58900")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"app_name":"Multigravity","version":"1.3.3"}`))
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	got := probeLiveGatewayHeaders(port)
	if !got.Online || got.Version != "1.3.3" {
		t.Fatalf("unexpected probe status: %+v", got)
	}
	if got.CloudURL != "https://r-1122aabb.tw2.multigravity.app" {
		t.Fatalf("CloudURL = %q", got.CloudURL)
	}
	if got.LANURL != "http://192.168.50.20:58900" {
		t.Fatalf("LANURL = %q", got.LANURL)
	}
}

func TestResolveCurrentGatewayAccessURLs_HonorsMultigravityTLSEnv(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/version" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"app_name":"Multigravity","version":"1.9.9"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	t.Setenv("CF_TUNNEL_ENABLED", "false")
	t.Setenv("MGY_CUSTOM_RELAY_ENDPOINT", "")
	t.Setenv("MGY_CUSTOM_RELAY_TOKEN", "")
	t.Setenv("MGY_TLS_CERT", "")
	t.Setenv("MGY_TLS_KEY", "")
	t.Setenv("MGY_TLS_PORT", "")
	t.Setenv("MULTIGRAVITY_TLS_CERT", "/tmp/test-cert.pem")
	t.Setenv("MULTIGRAVITY_TLS_KEY", "/tmp/test-key.pem")
	t.Setenv("MULTIGRAVITY_TLS_PORT", "59443")
	t.Setenv("DDNS_HOST", "ddns.example.com")

	info := resolveCurrentGatewayAccessURLs(port)
	if info.CustomHTTPSURL != "https://ddns.example.com:59443" {
		t.Fatalf("CustomHTTPSURL = %q, want https://ddns.example.com:59443", info.CustomHTTPSURL)
	}
}
