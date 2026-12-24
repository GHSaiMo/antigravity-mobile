package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/relay"
)

func TestRunTokenCmd_OfflineSignAndVerify(t *testing.T) {
	secret := "byo-relay-test-secret-0123456789"

	var stdout, stderr bytes.Buffer
	err := runTokenCmd([]string{
		"--domain", "dev.example.com",
		"--secret", secret,
		"--endpoint", "wss://relay.example.com/_mgy_tunnel",
		"--region", "home",
		"--json",
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("runTokenCmd failed: %v", err)
	}

	var parsed struct {
		Token     string            `json:"token"`
		Domain    string            `json:"domain"`
		PublicURL string            `json:"public_url"`
		ShortID   string            `json:"short_id"`
		OwnerHash string            `json:"owner_hash"`
		Region    string            `json:"region"`
		Env       map[string]string `json:"env"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal json output: %v (raw=%s)", err, stdout.String())
	}
	if !strings.HasPrefix(parsed.Token, "mgyr1.") {
		t.Fatalf("expected mgyr1 token, got %q", parsed.Token)
	}
	if parsed.Domain != "dev.example.com" || parsed.PublicURL != "https://dev.example.com" {
		t.Fatalf("unexpected domain/url: %+v", parsed)
	}
	if parsed.Env["MGY_CUSTOM_RELAY_ENDPOINT"] != "wss://relay.example.com/_mgy_tunnel" {
		t.Fatalf("unexpected env endpoint: %+v", parsed.Env)
	}

	// Verify token against a self-hosted relay.Server configured for .example.com
	claims, err := relay.VerifyToken(secret, parsed.Token, time.Now(), 0)
	if err != nil {
		t.Fatalf("VerifyToken failed: %v", err)
	}
	if claims.Domain != "dev.example.com" || claims.Region != "home" {
		t.Fatalf("unexpected verified claims: %+v", claims)
	}

	peeked, err := relay.PeekTokenClaims(parsed.Token)
	if err != nil || peeked.Domain != "dev.example.com" {
		t.Fatalf("PeekTokenClaims failed: err=%v peeked=%+v", err, peeked)
	}
}

func TestRunTokenCmd_ValidationErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := runTokenCmd([]string{"--secret", "abc"}, &stdout, &stderr); err == nil {
		t.Fatal("expected error when --domain missing")
	}
	if err := runTokenCmd([]string{"--domain", "dev.example.com", "--secret", ""}, &stdout, &stderr); err == nil {
		t.Fatal("expected error when secret missing")
	}
	if err := runTokenCmd([]string{"--domain", "invalid_host", "--secret", "sec"}, &stdout, &stderr); err == nil {
		t.Fatal("expected error for invalid hostname")
	}
}

func TestParseTrustedProxyCIDRs(t *testing.T) {
	nets, err := parseTrustedProxyCIDRs("173.245.48.0/20, 10.0.0.5, 2400:cb00::/32")
	if err != nil {
		t.Fatalf("parseTrustedProxyCIDRs valid: %v", err)
	}
	if len(nets) != 3 {
		t.Fatalf("expected 3 parsed CIDRs, got %d", len(nets))
	}
	if _, err := parseTrustedProxyCIDRs("not-a-cidr"); err == nil {
		t.Fatal("expected error for invalid CIDR")
	}
}

func TestHostDispatchAndSNICertSelection(t *testing.T) {
	relayHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("relay"))
	})
	pushHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("push"))
	})

	h := newHostDispatchHandler(relayHandler, pushHandler, []string{"push.multigravity.app", "PUSH-ALT.EXAMPLE.COM."})

	for _, tc := range []struct {
		host string
		want string
	}{
		{"push.multigravity.app", "push"},
		{"push.multigravity.app:443", "push"},
		{"push-alt.example.com", "push"},
		{"usw1.multigravity.app", "relay"},
		{"abc12345.usw1.multigravity.app:443", "relay"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Host = tc.host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Body.String(); got != tc.want {
			t.Errorf("host %q routed to %q, want %q", tc.host, got, tc.want)
		}
	}

	defaultCert := &tls.Certificate{Certificate: [][]byte{[]byte("default-cert")}}
	pushCert := &tls.Certificate{Certificate: [][]byte{[]byte("push-cert")}}
	tlsCfg := buildSNITLSConfig(defaultCert, pushCert, []string{"push.multigravity.app", "push-alt.example.com"})

	gotPush, err := tlsCfg.GetCertificate(&tls.ClientHelloInfo{ServerName: "PUSH.MULTIGRAVITY.APP."})
	if err != nil || gotPush != pushCert {
		t.Fatalf("expected pushCert for push.multigravity.app, got %v (err=%v)", gotPush, err)
	}
	gotDefault, err := tlsCfg.GetCertificate(&tls.ClientHelloInfo{ServerName: "usw1.multigravity.app"})
	if err != nil || gotDefault != defaultCert {
		t.Fatalf("expected defaultCert for usw1.multigravity.app, got %v (err=%v)", gotDefault, err)
	}
}

type deadlineTrackingRW struct {
	*httptest.ResponseRecorder
	readDeadlines  []time.Time
	writeDeadlines []time.Time
}

func (d *deadlineTrackingRW) SetReadDeadline(t time.Time) error {
	d.readDeadlines = append(d.readDeadlines, t)
	return nil
}

func (d *deadlineTrackingRW) SetWriteDeadline(t time.Time) error {
	d.writeDeadlines = append(d.writeDeadlines, t)
	return nil
}

func TestHostDispatchResetsDeadlinesAfterPush(t *testing.T) {
	relayHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	pushHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := newHostDispatchHandler(relayHandler, pushHandler, []string{"push.multigravity.app"})

	// Bodyless request: read deadline cleared on return, write deadline stays bounded for finishRequest flush.
	rw := &deadlineTrackingRW{ResponseRecorder: httptest.NewRecorder()}
	req := httptest.NewRequest(http.MethodPost, "/api/push", nil)
	req.Host = "push.multigravity.app"
	h.ServeHTTP(rw, req)

	if len(rw.readDeadlines) == 0 || !rw.readDeadlines[len(rw.readDeadlines)-1].IsZero() {
		t.Fatalf("expected bodyless read deadline to be cleared on return, got %v", rw.readDeadlines)
	}
	if len(rw.writeDeadlines) < 2 || rw.writeDeadlines[len(rw.writeDeadlines)-1].IsZero() {
		t.Fatalf("expected bounded write drain deadline on return, got %v", rw.writeDeadlines)
	}

	// Body-bearing request: read deadline must stay bounded (non-zero) so net/http finishRequest()
	// cannot hang forever draining an unconsumed HTTP/1.1 request body.
	rwBody := &deadlineTrackingRW{ResponseRecorder: httptest.NewRecorder()}
	reqBody := httptest.NewRequest(http.MethodPost, "/api/push", strings.NewReader(`{"ok":true}`))
	reqBody.Host = "push.multigravity.app"
	h.ServeHTTP(rwBody, reqBody)

	if len(rwBody.readDeadlines) < 2 || rwBody.readDeadlines[len(rwBody.readDeadlines)-1].IsZero() {
		t.Fatalf("expected body-bearing read deadline to stay bounded for drain, got %v", rwBody.readDeadlines)
	}
}

func TestResolveTLSPathsFromEnv(t *testing.T) {
	t.Run("unset keeps legacy defaults", func(t *testing.T) {
		t.Setenv("MGY_RELAY_TLS_CERT", "")
		t.Setenv("MGY_RELAY_TLS_KEY", "")
		// t.Setenv sets the key; unset explicitly so LookupEnv returns false.
		if err := unsetEnvForTest(t, "MGY_RELAY_TLS_CERT"); err != nil {
			t.Fatal(err)
		}
		if err := unsetEnvForTest(t, "MGY_RELAY_TLS_KEY"); err != nil {
			t.Fatal(err)
		}
		cert, key := resolveTLSPathsFromEnv()
		if cert != "/etc/mgy-relay/origin.crt" || key != "/etc/mgy-relay/origin.key" {
			t.Fatalf("unset defaults = (%q, %q), want (/etc/mgy-relay/origin.crt, /etc/mgy-relay/origin.key)", cert, key)
		}
	})

	t.Run("explicit empty disables TLS for reverse proxy plain HTTP", func(t *testing.T) {
		t.Setenv("MGY_RELAY_TLS_CERT", "")
		t.Setenv("MGY_RELAY_TLS_KEY", "")
		cert, key := resolveTLSPathsFromEnv()
		if cert != "" || key != "" {
			t.Fatalf("explicit empty = (%q, %q), want empty strings", cert, key)
		}
		_, useTLS, err := buildServerTLSConfig(cert, key, "", "", nil)
		if err != nil {
			t.Fatalf("buildServerTLSConfig failed: %v", err)
		}
		if useTLS {
			t.Fatal("expected useTLS=false when MGY_RELAY_TLS_CERT/KEY are explicitly empty")
		}
	})

	t.Run("custom paths preserved", func(t *testing.T) {
		t.Setenv("MGY_RELAY_TLS_CERT", " /certs/fullchain.pem ")
		t.Setenv("MGY_RELAY_TLS_KEY", " /certs/privkey.pem ")
		cert, key := resolveTLSPathsFromEnv()
		if cert != "/certs/fullchain.pem" || key != "/certs/privkey.pem" {
			t.Fatalf("custom = (%q, %q)", cert, key)
		}
	})
}

func unsetEnvForTest(t *testing.T, key string) error {
	t.Helper()
	t.Setenv(key, "")
	return os.Unsetenv(key)
}

func TestDefaultHealthcheckURL(t *testing.T) {
	cases := []struct {
		listen  string
		useTLS  bool
		want    string
		wantErr bool
	}{
		{":8443", false, "http://127.0.0.1:8443/healthz", false},
		{"0.0.0.0:8443", false, "http://127.0.0.1:8443/healthz", false},
		{"127.0.0.1:9000", false, "http://127.0.0.1:9000/healthz", false},
		{"[::]:8443", false, "http://127.0.0.1:8443/healthz", false},
		{"[::1]:8443", false, "http://[::1]:8443/healthz", false},
		{":443", true, "https://127.0.0.1:443/healthz", false},
		{"", true, "https://127.0.0.1:443/healthz", false},
		{"not-a-hostport", false, "", true},
	}
	for _, tc := range cases {
		got, err := defaultHealthcheckURL(tc.listen, tc.useTLS)
		if tc.wantErr {
			if err == nil {
				t.Errorf("defaultHealthcheckURL(%q, %v) succeeded (%q), want error", tc.listen, tc.useTLS, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("defaultHealthcheckURL(%q, %v) error = %v", tc.listen, tc.useTLS, err)
			continue
		}
		if got != tc.want {
			t.Errorf("defaultHealthcheckURL(%q, %v) = %q, want %q", tc.listen, tc.useTLS, got, tc.want)
		}
	}
}

func TestRunHealthcheckCmd(t *testing.T) {
	t.Run("healthy plain HTTP via env listen", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/healthz" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","service":"mgy-relay"}`))
		}))
		defer srv.Close()

		t.Setenv("MGY_RELAY_LISTEN", srv.Listener.Addr().String())
		t.Setenv("MGY_RELAY_TLS_CERT", "")
		t.Setenv("MGY_RELAY_TLS_KEY", "")

		var out, errBuf bytes.Buffer
		if err := runHealthcheckCmd(nil, &out, &errBuf); err != nil {
			t.Fatalf("runHealthcheckCmd failed: %v", err)
		}
		if !strings.Contains(out.String(), "ok") {
			t.Fatalf("unexpected stdout: %q", out.String())
		}
	})

	t.Run("healthy self-signed TLS via env listen", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}))
		defer srv.Close()

		t.Setenv("MGY_RELAY_LISTEN", srv.Listener.Addr().String())
		t.Setenv("MGY_RELAY_TLS_CERT", "/dummy/cert.pem")
		t.Setenv("MGY_RELAY_TLS_KEY", "/dummy/key.pem")

		var out, errBuf bytes.Buffer
		if err := runHealthcheckCmd(nil, &out, &errBuf); err != nil {
			t.Fatalf("runHealthcheckCmd TLS failed: %v", err)
		}
	})

	t.Run("unhealthy non-200 fails", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"degraded"}`))
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		if err := runHealthcheckCmd([]string{"--url", srv.URL + "/healthz"}, &out, &errBuf); err == nil {
			t.Fatal("expected error for HTTP 503")
		}
	})
}

func TestPrintVersion(t *testing.T) {
	orig := BuildVersion
	t.Cleanup(func() { BuildVersion = orig })

	BuildVersion = ""
	var buf bytes.Buffer
	printVersion(&buf)
	if !strings.Contains(buf.String(), relay.RelayVersion) {
		t.Fatalf("default version output = %q, want %q", buf.String(), relay.RelayVersion)
	}

	buf.Reset()
	BuildVersion = "1.3.9"
	printVersion(&buf)
	if !strings.Contains(buf.String(), "1.3.9") || !strings.Contains(buf.String(), relay.RelayVersion) {
		t.Fatalf("injected version output = %q", buf.String())
	}
}

func TestBuildServerTLSConfig_RejectsHalfConfiguredTLS(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		defCert, defKey, pushCert, pKey string
	}{
		{"default cert without key", "/nonexistent/cert.pem", "", "", ""},
		{"default key without cert", "", "/nonexistent/key.pem", "", ""},
		{"push cert without default TLS", "", "", "/nonexistent/push.crt", "/nonexistent/push.key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, useTLS, err := buildServerTLSConfig(tc.defCert, tc.defKey, tc.pushCert, tc.pKey, []string{"push.example.com"})
			if err == nil {
				t.Fatalf("expected error for %s, got useTLS=%v err=nil", tc.name, useTLS)
			}
			if useTLS {
				t.Fatalf("expected useTLS=false on error for %s", tc.name)
			}
		})
	}
}

func TestRunHealthcheckCmd_DoesNotFollowRedirects(t *testing.T) {
	targetHits := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		targetHits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer target.Close()

	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/healthz", http.StatusFound)
	}))
	defer redir.Close()

	var out, errBuf bytes.Buffer
	if err := runHealthcheckCmd([]string{"--url", redir.URL + "/healthz"}, &out, &errBuf); err == nil {
		t.Fatal("expected error when /healthz returns 302 redirect")
	}
	if targetHits != 0 {
		t.Fatalf("healthcheck followed redirect %d times, want 0", targetHits)
	}
}
