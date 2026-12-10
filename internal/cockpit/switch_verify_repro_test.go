package cockpit

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLiveUserEmailSkipsNonHTTPSCandidateAndInvalidatesBadCache(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MGY_PREFER_TARGET", "")

	invalidateLanguageServerCache()
	t.Cleanup(invalidateLanguageServerCache)

	// Candidate 1 (newer mtime): plain TCP server (non-HTTPS, e.g. HTTP or LSP port).
	// IsCockpitListening returns true, so unpatched lookupLanguageServer() picks it and caches it,
	// causing liveUserEmail() to fail with a TLS error and never try Candidate 2!
	plainLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen plain tcp: %v", err)
	}
	defer plainLn.Close()
	go func() {
		for {
			c, acceptErr := plainLn.Accept()
			if acceptErr != nil {
				return
			}
			_, _ = c.Write([]byte("HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\n\r\n"))
			_ = c.Close()
		}
	}()
	plainPort := plainLn.Addr().(*net.TCPAddr).Port

	// Candidate 2 (older mtime): real HTTPS ConnectRPC server returning switched email.
	const wantCSRF = "good-csrf-token"
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-codeium-csrf-token") != wantCSRF {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetUserStatus") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"userStatus":{"email":"switched@example.com"}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer tlsSrv.Close()
	u, _ := url.Parse(tlsSrv.URL)
	httpsPort, _ := strconv.Atoi(u.Port())

	daemonDir := filepath.Join(tmpHome, ".gemini", "antigravity", "daemon")
	if err := os.MkdirAll(daemonDir, 0o700); err != nil {
		t.Fatalf("mkdir daemon dir: %v", err)
	}

	goodFile := filepath.Join(daemonDir, "hub_good.json")
	badFile := filepath.Join(daemonDir, "hub_bad.json")
	if err := os.WriteFile(goodFile, []byte(fmt.Sprintf(`{"pid": %d, "httpsPort": %d, "csrfToken": %q}`, os.Getpid(), httpsPort, wantCSRF)), 0o600); err != nil {
		t.Fatalf("write good daemon file: %v", err)
	}
	if err := os.WriteFile(badFile, []byte(fmt.Sprintf(`{"pid": %d, "httpsPort": %d, "csrfToken": "bad-csrf"}`, os.Getpid(), plainPort)), 0o600); err != nil {
		t.Fatalf("write bad daemon file: %v", err)
	}
	// Make badFile strictly newer so DiscoverDaemonCandidates ranks it first.
	now := time.Now()
	_ = os.Chtimes(goodFile, now.Add(-10*time.Second), now.Add(-10*time.Second))
	_ = os.Chtimes(badFile, now, now)

	// Poison the LS cache with plainPort first to also prove liveUserEmail() invalidates a bad cache entry.
	cacheFoundLS(plainPort, "bad-csrf")

	email, err := liveUserEmail()
	if err != nil {
		t.Fatalf("liveUserEmail() failed instead of probing next HTTPS candidate: %v", err)
	}
	if email != "switched@example.com" {
		t.Fatalf("liveUserEmail() = %q, want switched@example.com", email)
	}

	// Verify cache now holds the verified HTTPS port, not the plain TCP port.
	lsLookupMu.Lock()
	gotCachedPort := cachedLSPort
	lsLookupMu.Unlock()
	if gotCachedPort != httpsPort {
		t.Fatalf("cachedLSPort = %d, want verified httpsPort %d", gotCachedPort, httpsPort)
	}
}

func TestLiveUserEmailProcessFallbackProbesAllPorts(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")

	invalidateLanguageServerCache()
	t.Cleanup(invalidateLanguageServerCache)

	plainLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen plain tcp: %v", err)
	}
	defer plainLn.Close()
	go func() {
		for {
			c, aErr := plainLn.Accept()
			if aErr != nil {
				return
			}
			_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"))
			_ = c.Close()
		}
	}()
	plainPort := plainLn.Addr().(*net.TCPAddr).Port

	const wantCSRF = "proc-csrf"
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-codeium-csrf-token") != wantCSRF {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"userStatus":{"email":"multiport@example.com"}}`))
	}))
	defer tlsSrv.Close()
	u, _ := url.Parse(tlsSrv.URL)
	httpsPort, _ := strconv.Atoi(u.Port())

	origDiscover := discoverProcessLSCandidatesFn
	discoverProcessLSCandidatesFn = func() ([]lsEndpointCandidate, error) {
		return []lsEndpointCandidate{
			{Port: plainPort, CSRF: wantCSRF}, // ports[0] = plain HTTP/LSP port
			{Port: httpsPort, CSRF: wantCSRF}, // ports[1] = real HTTPS ConnectRPC port
		}, nil
	}
	t.Cleanup(func() { discoverProcessLSCandidatesFn = origDiscover })

	email, err := liveUserEmail()
	if err != nil {
		t.Fatalf("liveUserEmail() error = %v", err)
	}
	if email != "multiport@example.com" {
		t.Fatalf("liveUserEmail() = %q, want multiport@example.com", email)
	}

	lsLookupMu.Lock()
	gotCachedPort := cachedLSPort
	lsLookupMu.Unlock()
	if gotCachedPort != httpsPort {
		t.Fatalf("cachedLSPort = %d, want %d", gotCachedPort, httpsPort)
	}
}

func TestLiveUserEmailRespectsStrictDataDirPinning(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", filepath.Join(tmpHome, "pinned-empty"))
	t.Setenv("MGY_STRICT_DATA_DIR", "1")
	t.Setenv("MGY_PROFILE", "")

	invalidateLanguageServerCache()
	t.Cleanup(invalidateLanguageServerCache)

	calledFallback := false
	origDiscover := discoverProcessLSCandidatesFn
	discoverProcessLSCandidatesFn = func() ([]lsEndpointCandidate, error) {
		calledFallback = true
		return nil, fmt.Errorf("should not be called")
	}
	t.Cleanup(func() { discoverProcessLSCandidatesFn = origDiscover })

	if _, err := liveUserEmail(); err == nil {
		t.Fatalf("expected error when strict pinned profile has no daemon file")
	}
	if calledFallback {
		t.Fatalf("strict data-dir pinning must not fall back to unscoped OS process scan")
	}
}

func TestBuildGeminiKeychainSecretIncludesEmailAndCapsWindowsSize(t *testing.T) {
	tok := &parsedOAuth{
		AccessToken:  "ya29.test-access",
		RefreshToken: "1//test-refresh",
		Email:        "User@Example.com",
		Expiry:       time.Now().Add(45 * time.Minute),
	}

	secret, err := buildGeminiKeychainSecret(tok, windowsCredMaxBlobSize)
	if err != nil {
		t.Fatalf("buildGeminiKeychainSecret() error = %v", err)
	}
	if !strings.HasPrefix(secret, "go-keyring-base64:") {
		t.Fatalf("missing go-keyring-base64 prefix: %q", secret)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "go-keyring-base64:"))
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("json unmarshal: %v", err)
	}
	if doc["id_token_email"] != "user@example.com" {
		t.Fatalf("id_token_email = %v, want user@example.com", doc["id_token_email"])
	}
	if doc["auth_method"] != "consumer" {
		t.Fatalf("auth_method = %v, want consumer", doc["auth_method"])
	}
	tokObj, _ := doc["token"].(map[string]any)
	if tokObj == nil || tokObj["access_token"] != "ya29.test-access" || tokObj["refresh_token"] != "1//test-refresh" {
		t.Fatalf("unexpected token object: %+v", tokObj)
	}
	if expIn, _ := tokObj["expires_in"].(float64); expIn <= 0 {
		t.Fatalf("expected positive expires_in, got %v", tokObj["expires_in"])
	}

	// Verify Windows 2560-byte cap triggers graceful trimming of optional fields when token is near ceiling.
	tightSecret, err := buildGeminiKeychainSecret(tok, len(secret)-10)
	if err != nil {
		t.Fatalf("buildGeminiKeychainSecret(tight) error = %v", err)
	}
	if len(tightSecret) >= len(secret) {
		t.Fatalf("expected tight secret (%d bytes) to be shorter than full secret (%d bytes)", len(tightSecret), len(secret))
	}
}

func TestParseWindowsNetstatPortsForPID(t *testing.T) {
	sample := []byte(`
  Proto  Local Address          Foreign Address        State           PID
  TCP    127.0.0.1:50001        0.0.0.0:0              LISTENING       4242
  TCP    127.0.0.1:50002        0.0.0.0:0              ESTABLISHED     4242
  TCP    [::1]:50003            [::]:0                 LISTENING       4242
  TCP    127.0.0.1:50004        0.0.0.0:0              LISTENING       9999
`)
	seen := make(map[int]bool)
	var ports []int
	parseWindowsNetstatPortsForPID(sample, "4242", seen, &ports)
	if len(ports) != 2 || ports[0] != 50001 || ports[1] != 50003 {
		t.Fatalf("ports = %v, want [50001 50003]", ports)
	}
}

