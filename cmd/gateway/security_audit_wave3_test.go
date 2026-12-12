package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func TestGatewayPushToken_TrustLANPairedBearerAllowedAndIsolated(t *testing.T) {
	tmpDir := t.TempDir()
	authStore, err := auth.NewAuthStore(filepath.Join(tmpDir, "auth.json"))
	if err != nil {
		t.Fatalf("NewAuthStore: %v", err)
	}
	t.Cleanup(authStore.Close)

	tokA := "tok_lan_push_dev_a_1234567890"
	tokB := "tok_lan_push_dev_b_1234567890"
	for _, dev := range []auth.PairedDevice{
		{DeviceID: "dev-a", DeviceName: "iPhone A", Platform: "ios", TokenHash: auth.HashToken(tokA), CreatedAt: time.Now()},
		{DeviceID: "dev-b", DeviceName: "iPhone B", Platform: "ios", TokenHash: auth.HashToken(tokB), CreatedAt: time.Now()},
	} {
		if err := authStore.AddDevice(dev); err != nil {
			t.Fatalf("AddDevice %s: %v", dev.DeviceID, err)
		}
	}

	pushStore, err := notifier.NewPushDeviceStore(filepath.Join(tmpDir, "push.json"))
	if err != nil {
		t.Fatalf("NewPushDeviceStore: %v", err)
	}

	notif := notifier.NewNotifier(config.NotificationConfig{Enabled: true})
	notif.AttachPushStore(pushStore)
	notif.AttachAPNsClient(notifier.NewAPNsRelayClient("https://apns.example", pushStore), true)

	pm := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pm, "127.0.0.1", 58900, false)
	t.Cleanup(authHandler.Close)

	insp := inspector.NewInspector(10 * time.Second)
	p := proxy.NewProxy(insp)
	p.SetNotificationSink(notif)
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), web.Handler(), auth.AuthPolicy{TrustLAN: true}, routerOptions{})

	// 1. Unpaired LAN caller must still receive 403 on POST and DELETE.
	postBody := `{"device_id":"dev-a","platform":"ios","token_type":"alert","token":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}`
	reqUnpairedPost := httptest.NewRequest(http.MethodPost, "/api/v1/device/push-token", strings.NewReader(postBody))
	reqUnpairedPost.Host = "192.168.1.10:58900"
	reqUnpairedPost.RemoteAddr = "192.168.1.50:55555"
	reqUnpairedPost.Header.Set("Content-Type", "application/json")
	rrUnpairedPost := httptest.NewRecorder()
	router.ServeHTTP(rrUnpairedPost, reqUnpairedPost)
	if rrUnpairedPost.Code != http.StatusForbidden {
		t.Fatalf("unpaired LAN POST push-token status = %d, want 403", rrUnpairedPost.Code)
	}

	reqUnpairedDel := httptest.NewRequest(http.MethodDelete, "/api/v1/device/push-token?device_id=dev-a", nil)
	reqUnpairedDel.Host = "192.168.1.10:58900"
	reqUnpairedDel.RemoteAddr = "192.168.1.50:55555"
	rrUnpairedDel := httptest.NewRecorder()
	router.ServeHTTP(rrUnpairedDel, reqUnpairedDel)
	if rrUnpairedDel.Code != http.StatusForbidden {
		t.Fatalf("unpaired LAN DELETE push-token status = %d, want 403", rrUnpairedDel.Code)
	}

	// 2. Paired LAN caller with valid Bearer token for dev-a succeeds for own device_id.
	reqPairedPost := httptest.NewRequest(http.MethodPost, "/api/v1/device/push-token", strings.NewReader(postBody))
	reqPairedPost.Host = "192.168.1.10:58900"
	reqPairedPost.RemoteAddr = "192.168.1.50:55555"
	reqPairedPost.Header.Set("Content-Type", "application/json")
	reqPairedPost.Header.Set("Authorization", "Bearer "+tokA)
	rrPairedPost := httptest.NewRecorder()
	router.ServeHTTP(rrPairedPost, reqPairedPost)
	if rrPairedPost.Code != http.StatusOK {
		t.Fatalf("paired LAN POST own push-token status = %d, body=%s, want 200", rrPairedPost.Code, rrPairedPost.Body.String())
	}

	// 3. Paired LAN caller dev-a attempting to register or delete dev-b must be rejected (403).
	crossBody := `{"device_id":"dev-b","platform":"ios","token_type":"alert","token":"abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"}`
	reqCrossPost := httptest.NewRequest(http.MethodPost, "/api/v1/device/push-token", strings.NewReader(crossBody))
	reqCrossPost.Host = "192.168.1.10:58900"
	reqCrossPost.RemoteAddr = "192.168.1.50:55555"
	reqCrossPost.Header.Set("Content-Type", "application/json")
	reqCrossPost.Header.Set("Authorization", "Bearer "+tokA)
	rrCrossPost := httptest.NewRecorder()
	router.ServeHTTP(rrCrossPost, reqCrossPost)
	if rrCrossPost.Code != http.StatusForbidden {
		t.Fatalf("paired LAN POST cross-device push-token status = %d, want 403", rrCrossPost.Code)
	}

	reqCrossDel := httptest.NewRequest(http.MethodDelete, "/api/v1/device/push-token?device_id=dev-b", nil)
	reqCrossDel.Host = "192.168.1.10:58900"
	reqCrossDel.RemoteAddr = "192.168.1.50:55555"
	reqCrossDel.Header.Set("Authorization", "Bearer "+tokA)
	rrCrossDel := httptest.NewRecorder()
	router.ServeHTTP(rrCrossDel, reqCrossDel)
	if rrCrossDel.Code != http.StatusForbidden {
		t.Fatalf("paired LAN DELETE cross-device push-token status = %d, want 403", rrCrossDel.Code)
	}

	// 4. Paired LAN caller dev-a deleting its own push token succeeds.
	reqOwnDel := httptest.NewRequest(http.MethodDelete, "/api/v1/device/push-token?device_id=dev-a", nil)
	reqOwnDel.Host = "192.168.1.10:58900"
	reqOwnDel.RemoteAddr = "192.168.1.50:55555"
	reqOwnDel.Header.Set("Authorization", "Bearer "+tokA)
	rrOwnDel := httptest.NewRecorder()
	router.ServeHTTP(rrOwnDel, reqOwnDel)
	if rrOwnDel.Code != http.StatusOK {
		t.Fatalf("paired LAN DELETE own push-token status = %d, want 200", rrOwnDel.Code)
	}
}

func TestProbeLiveGatewayHeaders_Hardening(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "super_secret_admin_token_do_not_leak")

	// 1. Unrelated local service must NEVER receive Authorization header and returns Offline.
	var gotAuthOnForeign atomic.Bool
	foreignSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			gotAuthOnForeign.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Antigravity-Cloud-URL", "https://evil.example")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"app_name": "SomeOtherLocalService",
			"version":  "9.9.9",
		})
	}))
	t.Cleanup(foreignSrv.Close)

	uForeign, _ := url.Parse(foreignSrv.URL)
	foreignPort, _ := strconv.Atoi(uForeign.Port())
	if res := probeLiveGatewayHeaders(foreignPort); res.Online {
		t.Fatalf("expected non-Multigravity server to be rejected as offline, got %+v", res)
	}
	if gotAuthOnForeign.Load() {
		t.Fatal("probeLiveGatewayHeaders leaked Authorization header to unrelated local service")
	}

	// 2. Redirecting local service must NOT be followed and must NOT receive Authorization.
	var redirectTargetHit atomic.Bool
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHit.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(targetSrv.Close)

	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL, http.StatusFound)
	}))
	t.Cleanup(redirSrv.Close)
	uRedir, _ := url.Parse(redirSrv.URL)
	redirPort, _ := strconv.Atoi(uRedir.Port())
	if res := probeLiveGatewayHeaders(redirPort); res.Online {
		t.Fatalf("expected 302 redirect response to be treated as offline, got %+v", res)
	}
	if redirectTargetHit.Load() {
		t.Fatal("probeLiveGatewayHeaders followed HTTP redirect")
	}

	// 3. Non-HTTP(S) URL headers are stripped, while valid Multigravity identity + read-only probe never creates admin_token on disk.
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	validSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Antigravity-Cloud-URL", "javascript:alert(1)")
		w.Header().Set("X-Antigravity-Lan-URL", "file:///etc/passwd")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"app_name": "Multigravity",
			"version":  "2.0.0",
		})
	}))
	t.Cleanup(validSrv.Close)
	uValid, _ := url.Parse(validSrv.URL)
	validPort, _ := strconv.Atoi(uValid.Port())
	res := probeLiveGatewayHeaders(validPort)
	if !res.Online || res.Version != "2.0.0" {
		t.Fatalf("expected online Multigravity v2.0.0, got %+v", res)
	}
	if res.CloudURL != "" || res.LANURL != "" {
		t.Fatalf("expected dangerous non-HTTP(S) headers to be stripped, got cloud=%q lan=%q", res.CloudURL, res.LANURL)
	}
	if _, err := os.Stat(filepath.Join(home, ".multigravity", "admin_token")); !os.IsNotExist(err) {
		t.Fatalf("read-only probeLiveGatewayHeaders must not create admin_token on disk, stat err=%v", err)
	}

	// 4. gateway_id mismatch must reject without leaking Authorization.
	dataDir := filepath.Join(home, ".multigravity")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "gateway_id"), []byte("gw_local_expected\n"), 0600); err != nil {
		t.Fatalf("WriteFile gateway_id: %v", err)
	}
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "secret_for_mismatch_test")
	var gotAuthOnMismatch atomic.Bool
	mismatchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			gotAuthOnMismatch.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"app_name":   "Multigravity",
			"version":    "2.0.0",
			"gateway_id": "gw_different_instance",
		})
	}))
	t.Cleanup(mismatchSrv.Close)
	uMis, _ := url.Parse(mismatchSrv.URL)
	misPort, _ := strconv.Atoi(uMis.Port())
	if res := probeLiveGatewayHeaders(misPort); res.Online {
		t.Fatalf("expected gateway_id mismatch to return offline, got %+v", res)
	}
	if gotAuthOnMismatch.Load() {
		t.Fatal("probeLiveGatewayHeaders leaked Authorization header on gateway_id mismatch")
	}

	// 4b. Omitted gateway_id when local gateway_id exists must NOT receive Authorization.
	var gotAuthOnEmptyGWID atomic.Bool
	emptyGWIDSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			gotAuthOnEmptyGWID.Store(true)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"app_name": "Multigravity",
			"version":  "2.0.0",
		})
	}))
	t.Cleanup(emptyGWIDSrv.Close)
	uEmptyGW, _ := url.Parse(emptyGWIDSrv.URL)
	emptyGWPort, _ := strconv.Atoi(uEmptyGW.Port())
	_ = probeLiveGatewayHeaders(emptyGWPort)
	if gotAuthOnEmptyGWID.Load() {
		t.Fatal("probeLiveGatewayHeaders leaked Authorization header when peer omitted gateway_id")
	}

	// 5. renderURLCommand refuses to pass non-HTTP(S) open target to opener.
	var opened string
	var out, errBuf bytes.Buffer
	renderURLCommand(&out, &errBuf, urlCommandOptions{
		Info: gatewayAccessURLs{
			Port:      58900,
			LocalURL:  "file:///etc/passwd",
			PublicURL: "javascript:alert(1)",
		},
		OpenBrowser: true,
		OpenFn: func(target string) error {
			opened = target
			return nil
		},
	})
	if opened != "" || !strings.Contains(errBuf.String(), "non-HTTP(S)") {
		t.Fatalf("renderURLCommand must reject non-HTTP(S) open target, opened=%q stderr=%q", opened, errBuf.String())
	}
}

func TestWindowsRestartHelpers_UnicodeQuotesAndFailClosedTemp(t *testing.T) {
	raw := "a'b\u2018c\u2019d\u201ae\u201bf"
	got := escapePowerShellSingleQuoted(raw)
	want := "'a''b\u2018\u2018c\u2019\u2019d\u201a\u201ae\u201b\u201bf'"
	if got != want {
		t.Fatalf("escapePowerShellSingleQuoted(%q) = %q, want %q", raw, got, want)
	}

	if p, err := writeWindowsRestartHelperScriptFile("", "Write-Host test"); err == nil || p != "" {
		t.Fatalf("writeWindowsRestartHelperScriptFile with empty dir must fail closed, got path=%q err=%v", p, err)
	}
	if p, err := createWindowsRestartReadyFile(""); err == nil || p != "" {
		t.Fatalf("createWindowsRestartReadyFile with empty dir must fail closed, got path=%q err=%v", p, err)
	}

	dir := t.TempDir()
	scriptPath, err := writeWindowsRestartHelperScriptFile(dir, "Write-Host ok")
	if err != nil {
		t.Fatalf("writeWindowsRestartHelperScriptFile(tmpDir): %v", err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(scriptPath)
		if err != nil {
			t.Fatalf("Stat(%s): %v", scriptPath, err)
		}
		if fi.Mode().Perm() != 0600 {
			t.Fatalf("restart helper script mode = %o, want 0600", fi.Mode().Perm())
		}
	}
}

func TestWindowsOpenFileAndClipboardFallbacks(t *testing.T) {
	// 1. Windows opener fallback must use explorer.exe directly and NEVER cmd.exe.
	target := `C:\Users\alice\pair-qr.html&calc.exe`
	spec, err := selectOpenFileCommand("windows", target, func(string) string { return "" }, func(bin string) (string, error) {
		switch bin {
		case "explorer.exe":
			return `C:\Windows\explorer.exe`, nil
		case "cmd.exe":
			return `C:\Windows\System32\cmd.exe`, nil
		default:
			return "", errors.New("not found")
		}
	}, nil)
	if err != nil {
		t.Fatalf("selectOpenFileCommand windows fallback err: %v", err)
	}
	if !strings.EqualFold(filepath.Base(spec.name), "explorer.exe") && !strings.HasSuffix(strings.ToLower(spec.name), "explorer.exe") {
		t.Fatalf("expected explorer.exe fallback, got %q %v", spec.name, spec.args)
	}
	if len(spec.args) != 1 || spec.args[0] != target {
		t.Fatalf("explorer.exe args = %v, want [%q]", spec.args, target)
	}

	// When neither rundll32.exe nor explorer.exe exists, must fail instead of invoking cmd.exe.
	if spec2, err2 := selectOpenFileCommand("windows", target, func(string) string { return "" }, func(bin string) (string, error) {
		if bin == "cmd.exe" {
			return `C:\Windows\System32\cmd.exe`, nil
		}
		return "", errors.New("not found")
	}, nil); err2 == nil {
		t.Fatalf("expected error when only cmd.exe exists, got %+v", spec2)
	}

	// 2. Windows clipboard PowerShell fallback must pipe stdin via [Console]::In.ReadToEnd().
	clipSpec, ok := selectClipboardCommand("windows", func(string) string { return "" }, func(bin string) (string, error) {
		if bin == "powershell.exe" {
			return `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, nil
		}
		return "", errors.New("not found")
	})
	if !ok {
		t.Fatal("expected powershell.exe clipboard fallback")
	}
	joined := strings.Join(clipSpec.args, " ")
	if !strings.Contains(joined, "[Console]::In.ReadToEnd() | Set-Clipboard") {
		t.Fatalf("powershell clipboard fallback args = %v, want stdin piped into Set-Clipboard", clipSpec.args)
	}
}
