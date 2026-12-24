package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/securefile"
)

func setupWave7DataDir(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	dataDir := filepath.Join(home, ".multigravity")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	return dataDir
}

func TestRegisterOrFetchTunnel_ErrorsNeverEchoWorkerCredentials(t *testing.T) {
	setupWave7DataDir(t)
	machineID := GetStableMachineID()

	cases := []struct {
		name       string
		status     int
		inviteCode string
		body       string
		secrets    []string
		want       []string
	}{
		{
			name:    "200 with token but missing url",
			status:  http.StatusOK,
			body:    `{"success":true,"token":"cf-tunnel-secret-AAAA1111","url":""}`,
			secrets: []string{"cf-tunnel-secret-AAAA1111"},
			want:    []string{"missing token/url"},
		},
		{
			name:    "200 relay_nodes token but missing url",
			status:  http.StatusOK,
			body:    `{"mode":"relay_v1","relay_nodes":[{"id":"a","token":"mgyr1.nodesecretBBBB2222"}]}`,
			secrets: []string{"nodesecretBBBB2222"},
			want:    []string{"missing token/url"},
		},
		{
			name:       "non-200 echoing token invite_code and machine_id keeps error code",
			status:     http.StatusGone,
			inviteCode: "inv-topsecret-9988",
			body:       fmt.Sprintf(`{"error":"cloudflare_tunnel_deprecated","token":"leaked-secret-CCCC3333","echo":"inv-topsecret-9988","mid":"%s"}`, machineID),
			secrets:    []string{"leaked-secret-CCCC3333", "inv-topsecret-9988", machineID},
			want:       []string{"HTTP 410", "cloudflare_tunnel_deprecated"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			_, err := RegisterOrFetchTunnelWithOptions(context.Background(), srv.URL, tc.inviteCode, RegisterOptions{SkipCache: true})
			if err == nil {
				t.Fatal("expected error")
			}
			msg := err.Error()
			for _, sec := range tc.secrets {
				if strings.Contains(msg, sec) {
					t.Fatalf("error leaks worker credential %q: %s", sec, msg)
				}
			}
			for _, w := range tc.want {
				if !strings.Contains(msg, w) {
					t.Fatalf("error %q missing %q", msg, w)
				}
			}
		})
	}
}

func TestRegisterOrFetchTunnel_ErrorBodyIsBoundedSingleLine(t *testing.T) {
	setupWave7DataDir(t)

	huge := "cloudflare_tunnel_deprecated\nINJECTED-LOG-LINE " + strings.Repeat("x", 900<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(huge))
	}))
	defer srv.Close()

	start := time.Now()
	_, err := RegisterOrFetchTunnelWithOptions(context.Background(), srv.URL, "", RegisterOptions{SkipCache: true})
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected error")
	}
	if elapsed > 2*time.Second {
		t.Fatalf("workerErrorSnippet took too long on large body (ReDoS/CPU risk): %s", elapsed)
	}
	msg := err.Error()
	if len(msg) > 1024 {
		t.Fatalf("error message not bounded: %d bytes", len(msg))
	}
	if strings.ContainsAny(msg, "\r\n") {
		t.Fatalf("error message contains raw newline (log injection): %q", msg)
	}
	if !strings.Contains(msg, "cloudflare_tunnel_deprecated") || !strings.Contains(msg, "HTTP 503") {
		t.Fatalf("error lost status/error code: %q", msg)
	}
}

func TestRegisterOrFetchTunnel_StripsURLQueryAndUserinfoFromErrors(t *testing.T) {
	setupWave7DataDir(t)

	// Redirect to another host with query secret; check error strips query & userinfo while preserving errors.Is.
	otherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer otherSrv.Close()

	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, otherSrv.URL+"/steal?sig=SUPERSECRETQUERY", http.StatusTemporaryRedirect)
	}))
	defer workerSrv.Close()

	parsed, err := url.Parse(workerSrv.URL)
	if err != nil {
		t.Fatalf("parse worker url: %v", err)
	}
	workerWithCreds := fmt.Sprintf("http://alice:TOPSECRETPASS@%s", parsed.Host)
	_, err = RegisterOrFetchTunnelWithOptions(context.Background(), workerWithCreds, "", RegisterOptions{SkipCache: true})
	if err == nil {
		t.Fatal("expected redirect error")
	}
	msg := err.Error()
	for _, leak := range []string{"TOPSECRETPASS", "alice@", "SUPERSECRETQUERY"} {
		if strings.Contains(msg, leak) {
			t.Fatalf("worker error leaked %q: %s", leak, msg)
		}
	}
	if !strings.Contains(msg, "cross-origin redirect") {
		t.Fatalf("expected cross-origin redirect reason preserved, got: %s", msg)
	}

	// Verify canceled context preserves errors.Is(err, context.Canceled) and strips query string.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = RegisterOrFetchTunnelWithOptions(ctx, workerSrv.URL+"?api_key=LEAKEDQUERYKEY", "", RegisterOptions{SkipCache: true})
	if err == nil {
		t.Fatal("expected canceled error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected errors.Is(err, context.Canceled), got %v", err)
	}
	if strings.Contains(err.Error(), "LEAKEDQUERYKEY") {
		t.Fatalf("canceled request error leaked query secret: %s", err.Error())
	}
}

func TestCloudflaredRedirectAndDownloadError_StripsQueryAndEnforcesTLS12(t *testing.T) {
	u, err := url.Parse("http://user:PASS123@evil.example/asset?X-Amz-Signature=SIGSECRET999")
	if err != nil {
		t.Fatal(err)
	}
	redirErr := enforceCloudflaredHTTPSRedirect(&http.Request{URL: u}, []*http.Request{{}})
	if redirErr == nil {
		t.Fatal("expected non-HTTPS redirect rejection")
	}
	for _, leak := range []string{"PASS123", "user@", "SIGSECRET999"} {
		if strings.Contains(redirErr.Error(), leak) {
			t.Fatalf("redirect error leaked %q: %s", leak, redirErr.Error())
		}
	}

	_, shaErr := expectedCloudflaredSHA256("http://user:PASS456@github.com/cloudflare/cloudflared/releases/download/2026.11.1/cloudflared-linux-amd64?token=TOKSECRET777")
	if shaErr == nil {
		t.Fatal("expected non-HTTPS URL rejection")
	}
	for _, leak := range []string{"PASS456", "TOKSECRET777"} {
		if strings.Contains(shaErr.Error(), leak) {
			t.Fatalf("expectedCloudflaredSHA256 error leaked %q: %s", leak, shaErr.Error())
		}
	}

	rawURLErr := &url.Error{
		Op:  "Get",
		URL: "https://objects.githubusercontent.com/blob/bin?X-Amz-Signature=AWSSECRET888&se=2026",
		Err: context.DeadlineExceeded,
	}
	sanitized := sanitizeURLError(rawURLErr)
	if !errors.Is(sanitized, context.DeadlineExceeded) {
		t.Fatalf("sanitizeURLError broke errors.Is: %v", sanitized)
	}
	if strings.Contains(sanitized.Error(), "AWSSECRET888") {
		t.Fatalf("sanitizeURLError leaked query param: %s", sanitized.Error())
	}

	for _, u := range []string{
		"https://ghfast.top/https://github.com/cloudflare/cloudflared/releases/download/2026.11.1/cloudflared-linux-amd64",
		"https://github.com/cloudflare/cloudflared/releases/download/2026.11.1/cloudflared-linux-amd64",
	} {
		tr, ok := createDownloadHTTPClient(u).Transport.(*http.Transport)
		if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion < tls.VersionTLS12 {
			t.Fatalf("download client for %s missing explicit TLS 1.2+ MinVersion", u)
		}
	}

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	dlErr := downloadAndInstallBinary(
		canceledCtx,
		"https://github.com/cloudflare/cloudflared/releases/download/2026.11.1/cloudflared-linux-amd64?X-Amz-Signature=DLSECRET123",
		filepath.Join(t.TempDir(), "cloudflared"),
	)
	if dlErr == nil {
		t.Fatal("expected downloadAndInstallBinary failure on canceled context")
	}
	if !errors.Is(dlErr, context.Canceled) {
		t.Fatalf("expected errors.Is(dlErr, context.Canceled), got %v", dlErr)
	}
	if strings.Contains(dlErr.Error(), "DLSECRET123") {
		t.Fatalf("downloadAndInstallBinary error leaked query param: %s", dlErr.Error())
	}
}

func TestBuildTunnelArgs_RejectsFlagInjectionAndInvalidValues(t *testing.T) {
	cfg := &config.CloudflareConfig{
		EdgeIPVersion: "--config=/tmp/evil.yml",
		Region:        "-evil",
		Protocol:      "--url=http://127.0.0.1:8080",
		DNSResolvers:  "--token=leak,1.1.1.1,-f,127.0.0.1:5353,bad host:53,2606:4700:4700::1111,dns.example.com:53,bad:99999",
	}
	args := buildTunnelArgs(cfg)
	expected := []string{
		"tunnel",
		"run",
		"--dns-resolver-addrs", "1.1.1.1:53",
		"--dns-resolver-addrs", "127.0.0.1:5353",
		"--dns-resolver-addrs", "[2606:4700:4700::1111]:53",
		"--dns-resolver-addrs", "dns.example.com:53",
	}
	if len(args) != len(expected) {
		t.Fatalf("buildTunnelArgs got %v, want %v", args, expected)
	}
	for i := range expected {
		if args[i] != expected[i] {
			t.Fatalf("arg[%d] = %q, want %q (all=%v)", i, args[i], expected[i], args)
		}
	}
}

func TestBuildCloudflaredEnv_FiltersGatewaySecretsAndSetsToken(t *testing.T) {
	base := []string{
		"PATH=/usr/bin:/bin",
		"HOME=/Users/tester",
		"HTTPS_PROXY=http://127.0.0.1:7890",
		"NO_PROXY=localhost,127.0.0.1",
		"TUNNEL_LOGLEVEL=info",
		"TUNNEL_TOKEN=stale-old-token",
		"CF_TUNNEL_TOKEN=cf-secret-1",
		"CF_INVITE_CODE=inv-secret-2",
		"TELEGRAM_BOT_TOKEN=tg-secret-3",
		"APNS_RELAY_AUTH_TOKEN=apns-secret-4",
		"FCM_SERVER_KEY=fcm-secret-5",
		"OPENAI_API_KEY=sk-secret-6",
		"MULTIGRAVITY_ADMIN_TOKEN=mgy-secret-7",
		"MGY_HUB_SECRET=hub-secret-8",
		"CUSTOM_DB_PASSWORD=db-secret-9",
	}

	env := buildCloudflaredEnv(base, "active-tunnel-token", []string{"1.1.1.1:53", "8.8.8.8:53"})
	got := make(map[string]string, len(env))
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			t.Fatalf("malformed env entry: %q", kv)
		}
		got[k] = v
	}

	for _, keep := range []string{"PATH", "HOME", "HTTPS_PROXY", "NO_PROXY", "TUNNEL_LOGLEVEL"} {
		if _, ok := got[keep]; !ok {
			t.Errorf("expected non-secret env %q to be preserved", keep)
		}
	}
	for _, drop := range []string{
		"CF_TUNNEL_TOKEN", "CF_INVITE_CODE", "TELEGRAM_BOT_TOKEN",
		"APNS_RELAY_AUTH_TOKEN", "FCM_SERVER_KEY", "OPENAI_API_KEY",
		"MULTIGRAVITY_ADMIN_TOKEN", "MGY_HUB_SECRET", "CUSTOM_DB_PASSWORD",
	} {
		if v, ok := got[drop]; ok {
			t.Errorf("sensitive env %q=%q must not be forwarded to cloudflared", drop, v)
		}
	}
	if got["TUNNEL_TOKEN"] != "active-tunnel-token" {
		t.Fatalf("TUNNEL_TOKEN = %q, want %q", got["TUNNEL_TOKEN"], "active-tunnel-token")
	}
	if got["TUNNEL_DNS_RESOLVER_ADDRS"] != "1.1.1.1:53,8.8.8.8:53" {
		t.Fatalf("TUNNEL_DNS_RESOLVER_ADDRS = %q", got["TUNNEL_DNS_RESOLVER_ADDRS"])
	}

	// --version probe env must contain zero TUNNEL_TOKEN.
	versionEnv := buildCloudflaredEnv(base, "", nil)
	for _, kv := range versionEnv {
		if strings.HasPrefix(kv, "TUNNEL_TOKEN=") {
			t.Fatalf("version check env must not carry TUNNEL_TOKEN: %q", kv)
		}
	}
}

func TestCloudflaredStderr_BoundedLineRedactsTokenAndCapsLocations(t *testing.T) {
	// 1. readBoundedLine caps oversized line without OOM and still reads subsequent lines.
	hugeLine := strings.Repeat("A", 40<<10) + "\nnext-line\n"
	r := bufio.NewReader(strings.NewReader(hugeLine))
	first, err := readBoundedLine(r, maxCloudflaredStderrLineBytes)
	if err != nil {
		t.Fatalf("readBoundedLine first: %v", err)
	}
	if len(first) != maxCloudflaredStderrLineBytes {
		t.Fatalf("first line length = %d, want cap %d", len(first), maxCloudflaredStderrLineBytes)
	}
	second, err := readBoundedLine(r, maxCloudflaredStderrLineBytes)
	if err != nil {
		t.Fatalf("readBoundedLine second: %v", err)
	}
	if strings.TrimSpace(second) != "next-line" {
		t.Fatalf("second line = %q, want %q", second, "next-line")
	}

	// 2. sanitizeCloudflaredLogLine scrubs raw base64 Cloudflare tunnel tokens and query secrets.
	cfToken := "eyJhIjoiYWNjb3VudCIsInQiOiJ0dW5uZWwiLCJzIjoic2VjcmV0In0="
	rawLine := "ERR failed to authenticate with " + cfToken + " https://edge.example/cb?token=QUERYTOK999"
	cleaned := sanitizeCloudflaredLogLine(rawLine, cfToken)
	for _, leak := range []string{cfToken, "QUERYTOK999"} {
		if strings.Contains(cleaned, leak) {
			t.Fatalf("sanitizeCloudflaredLogLine leaked %q: %s", leak, cleaned)
		}
	}

	// 3. markStaleCredentials redacts token in logged reason.
	setupWave7DataDir(t)
	var logBuf bytes.Buffer
	origLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(origLogger) })

	tun := NewCloudflareTunnel(&CFTunnelResult{
		Token: cfToken,
		URL:   "https://demo.example.com",
	}, &config.CloudflareConfig{
		Enabled:   true,
		WorkerURL: "https://dispatcher.multigravity.app",
	})
	tun.markStaleCredentials(nil, "ERR Tunnel not found token="+cfToken)
	if strings.Contains(logBuf.String(), cfToken) {
		t.Fatalf("markStaleCredentials logged raw tunnel token: %s", logBuf.String())
	}

	// 4. recordLocation caps map growth at maxTrackedLocations while allowing updates to existing keys.
	for i := 0; i < maxTrackedLocations+50; i++ {
		tun.recordLocation(fmt.Sprintf("%d", i), fmt.Sprintf("colo%03d", i))
	}
	tun.locMu.Lock()
	locCount := len(tun.locations)
	tun.locMu.Unlock()
	if locCount != maxTrackedLocations {
		t.Fatalf("locations map size = %d, want cap %d", locCount, maxTrackedLocations)
	}
	tun.recordLocation("0", "updated0")
	tun.locMu.Lock()
	got0 := tun.locations["0"]
	tun.locMu.Unlock()
	if got0 != "updated0" {
		t.Fatalf("expected existing key update to succeed, got %q", got0)
	}
}

func TestEnsureCloudflaredBinary_CreatesPrivateDataAndBinDirs(t *testing.T) {
	dataDir := setupWave7DataDir(t)
	t.Setenv("PATH", "")

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // never touch the network; only exercise directory creation.
	if _, err := EnsureCloudflaredBinary(ctx); err == nil {
		t.Fatal("expected download failure with canceled context")
	}

	for _, dir := range []string{dataDir, filepath.Join(dataDir, "bin")} {
		fi, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
		if !fi.IsDir() {
			t.Fatalf("%s is not a directory", dir)
		}
		if runtime.GOOS != "windows" {
			if perm := fi.Mode().Perm(); perm != 0o700 {
				t.Fatalf("%s perm = %o, want 0700", dir, perm)
			}
		}
	}
}

func TestLoadCachedTunnelResult_TightensLooseCachePermissions(t *testing.T) {
	dataDir := setupWave7DataDir(t)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cachePath := filepath.Join(dataDir, "cf_tunnel.json")
	if err := os.WriteFile(cachePath, []byte(`{"mode":"cloudflare","url":"https://a.example.com","token":"secret-tok"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	loaded := LoadCachedTunnelResult()
	if loaded == nil || loaded.Token != "secret-tok" {
		t.Fatalf("unexpected loaded cache: %+v", loaded)
	}
	securefile.AssertPrivateFile(t, cachePath)
}

func TestCloudflareCLIWizardAndStatus_MaskInviteCodeAndSanitizeWorkerURL(t *testing.T) {
	setTunnelTestLang(t, i18n.LangEn)
	setupWave7DataDir(t)
	t.Setenv("CF_TUNNEL_ENABLED", "1")
	t.Setenv("CF_WORKER_URL", "https://admin:WORKERPASS99@dispatcher.example.com?api_key=WORKERQUERY88")
	t.Setenv("CF_INVITE_CODE", "SUPER-SECRET-INVITE-77")
	t.Setenv("CF_TUNNEL_TOKEN", "")

	var statusBuf bytes.Buffer
	runCloudflareStatusIO(&statusBuf)
	statusOut := statusBuf.String()
	for _, leak := range []string{"WORKERPASS99", "WORKERQUERY88", "SUPER-SECRET-INVITE-77"} {
		if strings.Contains(statusOut, leak) {
			t.Fatalf("status output leaked %q:\n%s", leak, statusOut)
		}
	}

	var wizOut, wizErr bytes.Buffer
	runCloudflareInteractiveWizardIO(strings.NewReader("y\n\n\n"), &wizOut, &wizErr)
	if wizErr.Len() != 0 {
		t.Fatalf("unexpected wizard stderr: %s", wizErr.String())
	}
	out := wizOut.String()
	for _, leak := range []string{"SUPER-SECRET-INVITE-77", "WORKERPASS99", "WORKERQUERY88"} {
		if strings.Contains(out, leak) {
			t.Fatalf("wizard output leaked %q:\n%s", leak, out)
		}
	}
	if !strings.Contains(out, "********") {
		t.Fatalf("expected masked invite code placeholder in wizard output:\n%s", out)
	}
	// Keeping existing invite code via empty Enter must still preserve the real value in config.
	if got := config.GetCloudflareConfig().InviteCode; got != "SUPER-SECRET-INVITE-77" {
		t.Fatalf("wizard corrupted kept invite code: got %q", got)
	}
}

func TestOfficialRelayPortalURL_RejectsHostSubstringSpoofing(t *testing.T) {
	spoofedWorkers := []string{
		"https://evil.example/dispatcher.multigravity.app",
		"https://dispatcher.multigravity.app.evil.example",
		"https://evil.example?next=dispatcher.jiuge.space",
		"https://dispatcher.jiuge.space.attacker.test/api",
	}
	for _, worker := range spoofedWorkers {
		if got := OfficialRelayPortalURL(worker, "r-825a5a50.tw2.multigravity.app"); got != "" {
			t.Errorf("OfficialRelayPortalURL(%q, ...) = %q, want empty string", worker, got)
		}
	}
	// Official hosts (including with port or path) still work.
	if got := OfficialRelayPortalURL("https://dispatcher.multigravity.app:443/v1", "r-825a5a50.tw2.multigravity.app"); got != "https://825a5a50.multigravity.app" {
		t.Errorf("expected official host with port to succeed, got %q", got)
	}
}

func TestProbeEdge_CapsPollutedIPMap(t *testing.T) {
	resolve := func(_ context.Context, _ string) ([]net.IP, error) {
		ips := make([]net.IP, 0, 100)
		for i := 1; i <= 100; i++ {
			ips = append(ips, net.IPv4(203, 0, 113, byte(i)))
		}
		return ips, nil
	}
	dial := func(_ context.Context, _ string) (time.Duration, error) {
		return 0, errors.New("should not dial polluted")
	}
	p := ProbeEdge(context.Background(), resolve, dial)
	if len(p.Polluted) != maxPollutedEdgeIPs {
		t.Fatalf("Polluted length = %d, want cap %d", len(p.Polluted), maxPollutedEdgeIPs)
	}
}
