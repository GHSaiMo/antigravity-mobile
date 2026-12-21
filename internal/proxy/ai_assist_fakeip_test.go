package proxy

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newSelfSignedHTTPSServerForHost starts an httptest TLS server whose leaf cert is valid for dnsName,
// returning the server and a root cert pool trusting that cert.
func newSelfSignedHTTPSServerForHost(t *testing.T, dnsName string, handler http.Handler) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: dnsName},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse cert: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)

	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{{
			Certificate: [][]byte{der},
			PrivateKey:  priv,
			Leaf:        leaf,
		}},
		MinVersion: tls.VersionTLS12,
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, pool
}

func TestAIAssistFakeIP_DirectTUNAndEnvPolicy(t *testing.T) {
	t.Setenv("MGY_AI_ASSIST_ALLOW_FAKE_IP", "")

	var gotSNI atomic.Value
	tlsSrv, pool := newSelfSignedHTTPSServerForHost(t, "api.groq.com", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			gotSNI.Store(r.TLS.ServerName)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	tlsAddr := tlsSrv.Listener.Addr().String()

	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":"plain"}`))
	}))
	t.Cleanup(plainSrv.Close)
	plainAddr := plainSrv.Listener.Addr().String()

	makeClient := func(lookup func(context.Context, string) ([]net.IPAddr, error), dialTarget string) (*http.Client, *atomic.Value) {
		var lastDialed atomic.Value
		c := newGuardedAIAssistClient(nil)
		rt := c.Transport.(*guardedAIAssistRoundTripper)
		rt.proxyFunc = func(*http.Request) (*url.URL, error) { return nil, nil }
		rt.lookupIP = lookup
		rt.directTransport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
		rt.dialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			lastDialed.Store(addr)
			var d net.Dialer
			return d.DialContext(ctx, network, dialTarget)
		}
		return c, &lastDialed
	}

	fakeIPv4Lookup := func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("198.18.0.55")}}, nil
	}
	dualStackFakeLookup := func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{
			{IP: net.ParseIP("fdfe:dcba:9876::5")},
			{IP: net.ParseIP("198.18.0.88")},
		}, nil
	}

	// 1. Default policy: HTTPS domain resolving to TUN Fake-IP (198.18.x.x) succeeds with strict SNI/CA validation.
	t.Run("default allows HTTPS domain resolved to Fake-IP", func(t *testing.T) {
		c, dialed := makeClient(fakeIPv4Lookup, tlsAddr)
		req, _ := http.NewRequest(http.MethodPost, "https://api.groq.com/openai/v1/chat/completions", strings.NewReader(`{}`))
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("expected HTTPS Fake-IP request to succeed by default, got: %v", err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status=%d, want 200", resp.StatusCode)
		}
		if got, _ := dialed.Load().(string); got != "198.18.0.55:443" {
			t.Fatalf("dialed=%q, want 198.18.0.55:443", got)
		}
		if sni, _ := gotSNI.Load().(string); sni != "api.groq.com" {
			t.Fatalf("TLS SNI=%q, want api.groq.com", sni)
		}
	})

	// 2. Default policy: dual-stack Fake-IP (198.18.0.0/15 + IPv6 ULA fc00::/7) prefers IPv4 Fake-IP and succeeds.
	t.Run("default allows dual-stack Fake-IP HTTPS", func(t *testing.T) {
		c, dialed := makeClient(dualStackFakeLookup, tlsAddr)
		req, _ := http.NewRequest(http.MethodGet, "https://api.groq.com/openai/v1/models", nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("expected dual-stack HTTPS Fake-IP request to succeed, got: %v", err)
		}
		_ = resp.Body.Close()
		if got, _ := dialed.Load().(string); got != "198.18.0.88:443" {
			t.Fatalf("dialed=%q, want 198.18.0.88:443", got)
		}
	})

	// 3. Default policy: plain HTTP domain resolving to Fake-IP fails closed (protects against HTTP IMDS bypasses).
	t.Run("default blocks plain HTTP domain resolved to Fake-IP", func(t *testing.T) {
		c, _ := makeClient(fakeIPv4Lookup, plainAddr)
		req, _ := http.NewRequest(http.MethodGet, "http://169-254-169-254.nip.io/latest/meta-data", nil)
		if resp, err := c.Do(req); err == nil {
			_ = resp.Body.Close()
			t.Fatal("expected plain HTTP Fake-IP request to be blocked by default")
		} else if !strings.Contains(err.Error(), "198.18.0.55") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// 4. MGY_AI_ASSIST_ALLOW_FAKE_IP=0 blocks even HTTPS Fake-IP fail-closed.
	t.Run("env=0 blocks HTTPS Fake-IP", func(t *testing.T) {
		t.Setenv("MGY_AI_ASSIST_ALLOW_FAKE_IP", "0")
		c, _ := makeClient(fakeIPv4Lookup, tlsAddr)
		req, _ := http.NewRequest(http.MethodGet, "https://api.groq.com/openai/v1/models", nil)
		if resp, err := c.Do(req); err == nil {
			_ = resp.Body.Close()
			t.Fatal("expected HTTPS Fake-IP request to fail closed when MGY_AI_ASSIST_ALLOW_FAKE_IP=0")
		}
	})

	// 5. MGY_AI_ASSIST_ALLOW_FAKE_IP=1 allows plain HTTP domain Fake-IP, while still rejecting literal IPs,
	// metadata hosts/IPs, and .invalid hosts.
	t.Run("env=1 allows HTTP domain Fake-IP but still blocks literals metadata and invalid", func(t *testing.T) {
		t.Setenv("MGY_AI_ASSIST_ALLOW_FAKE_IP", "1")
		c, dialed := makeClient(fakeIPv4Lookup, plainAddr)

		okReq, _ := http.NewRequest(http.MethodGet, "http://deeplx.custom.example/translate", nil)
		resp, err := c.Do(okReq)
		if err != nil {
			t.Fatalf("expected HTTP domain Fake-IP to succeed with MGY_AI_ASSIST_ALLOW_FAKE_IP=1, got: %v", err)
		}
		_ = resp.Body.Close()
		if got, _ := dialed.Load().(string); got != "198.18.0.55:80" {
			t.Fatalf("dialed=%q, want 198.18.0.55:80", got)
		}

		// Literal 198.18.x.x URL MUST remain blocked even with MGY_AI_ASSIST_ALLOW_FAKE_IP=1.
		for _, rawURL := range []string{
			"https://198.18.0.55/v1/models",
			"http://198.18.0.55/v1/models",
			"https://metadata.google.internal/computeMetadata/v1",
			"https://nonexistent.invalid/v1/models",
			"http://nonexistent.invalid/v1/models",
		} {
			req, _ := http.NewRequest(http.MethodGet, rawURL, nil)
			if r, e := c.Do(req); e == nil {
				_ = r.Body.Close()
				t.Fatalf("expected %q to remain blocked even with MGY_AI_ASSIST_ALLOW_FAKE_IP=1", rawURL)
			}
		}

		// Mixed DNS answer containing both Fake-IP and cloud IMDS IP MUST still fail closed.
		cMixed, _ := makeClient(func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{
				{IP: net.ParseIP("198.18.0.55")},
				{IP: net.ParseIP("169.254.169.254")},
			}, nil
		}, tlsAddr)
		mixedReq, _ := http.NewRequest(http.MethodGet, "https://api.groq.com/openai/v1/models", nil)
		if r, e := cMixed.Do(mixedReq); e == nil {
			_ = r.Body.Close()
			t.Fatal("expected mixed Fake-IP + IMDS DNS response to fail closed")
		}

		// Base URL validator MUST still reject literal 198.18.x.x.
		p := &Proxy{}
		if err := p.validateAIAssistBaseURL("https://198.18.0.55/v1", "", "en"); err == nil {
			t.Fatal("validateAIAssistBaseURL must still reject literal 198.18.0.55")
		}
	})
}

func TestAIAssistFakeIP_ExplicitHTTPSProxyForwardsOriginalHost(t *testing.T) {
	t.Setenv("MGY_AI_ASSIST_ALLOW_FAKE_IP", "")

	var gotSNI atomic.Value
	tlsSrv, pool := newSelfSignedHTTPSServerForHost(t, "api.groq.com", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			gotSNI.Store(r.TLS.ServerName)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":"proxied"}`))
	}))
	tlsAddr := tlsSrv.Listener.Addr().String()

	// Start a minimal HTTP CONNECT proxy that records the requested CONNECT target
	// and tunnels traffic to tlsSrv.
	var connectTarget atomic.Value
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen proxy: %v", err)
	}
	t.Cleanup(func() { _ = proxyLn.Close() })

	go func() {
		for {
			clientConn, err := proxyLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				if req.Method != http.MethodConnect {
					_, _ = c.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\nContent-Length: 0\r\n\r\n"))
					return
				}
				connectTarget.Store(req.Host)
				up, err := net.DialTimeout("tcp", tlsAddr, 3*time.Second)
				if err != nil {
					_, _ = c.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
					return
				}
				defer up.Close()
				_, _ = c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(up, br); done <- struct{}{} }()
				go func() { _, _ = io.Copy(c, up); done <- struct{}{} }()
				<-done
			}(clientConn)
		}
	}()

	proxyURL, err := url.Parse("http://" + proxyLn.Addr().String())
	if err != nil {
		t.Fatalf("parse proxy URL: %v", err)
	}

	for _, tc := range []struct {
		name string
		ips  []net.IPAddr
	}{
		{
			name: "IPv4 Fake-IP only",
			ips:  []net.IPAddr{{IP: net.ParseIP("198.18.0.55")}},
		},
		{
			name: "dual-stack IPv4 Fake-IP + IPv6 ULA Fake-IP",
			ips: []net.IPAddr{
				{IP: net.ParseIP("198.18.0.55")},
				{IP: net.ParseIP("fdfe:dcba:9876::5")},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connectTarget.Store("")
			gotSNI.Store("")

			c := newGuardedAIAssistClient(nil)
			rt := c.Transport.(*guardedAIAssistRoundTripper)
			rt.proxyFunc = http.ProxyURL(proxyURL)
			rt.lookupIP = func(context.Context, string) ([]net.IPAddr, error) { return tc.ips, nil }
			rt.directTransport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}

			req, _ := http.NewRequest(http.MethodPost, "https://api.groq.com/openai/v1/chat/completions", strings.NewReader(`{}`))
			resp, err := c.Do(req)
			if err != nil {
				t.Fatalf("expected HTTPS_PROXY + Fake-IP request to succeed, got: %v", err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status=%d, want 200", resp.StatusCode)
			}
			if target, _ := connectTarget.Load().(string); target != "api.groq.com:443" {
				t.Fatalf("proxy received CONNECT %q, want original hostname api.groq.com:443 (must not pin Fake-IP)", target)
			}
			if sni, _ := gotSNI.Load().(string); sni != "api.groq.com" {
				t.Fatalf("TLS SNI=%q, want api.groq.com", sni)
			}
		})
	}

	// Strict override MGY_AI_ASSIST_ALLOW_FAKE_IP=0 must block HTTPS_PROXY + Fake-IP too.
	t.Run("env=0 blocks HTTPS_PROXY Fake-IP", func(t *testing.T) {
		t.Setenv("MGY_AI_ASSIST_ALLOW_FAKE_IP", "0")
		c := newGuardedAIAssistClient(nil)
		rt := c.Transport.(*guardedAIAssistRoundTripper)
		rt.proxyFunc = http.ProxyURL(proxyURL)
		rt.lookupIP = func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("198.18.0.55")}}, nil
		}
		req, _ := http.NewRequest(http.MethodGet, "https://api.groq.com/openai/v1/models", nil)
		if resp, err := c.Do(req); err == nil {
			_ = resp.Body.Close()
			t.Fatal("expected HTTPS_PROXY + Fake-IP to fail closed when MGY_AI_ASSIST_ALLOW_FAKE_IP=0")
		}
	})

	// Plain HTTP domain resolving to Fake-IP under HTTP_PROXY must stay blocked by default.
	t.Run("default blocks plain HTTP Fake-IP under HTTP_PROXY", func(t *testing.T) {
		c := newGuardedAIAssistClient(nil)
		rt := c.Transport.(*guardedAIAssistRoundTripper)
		rt.proxyFunc = http.ProxyURL(proxyURL)
		rt.lookupIP = func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("198.18.0.55")}}, nil
		}
		req, _ := http.NewRequest(http.MethodGet, "http://169-254-169-254.nip.io/latest/meta-data", nil)
		if resp, err := c.Do(req); err == nil {
			_ = resp.Body.Close()
			t.Fatal("expected plain HTTP Fake-IP under HTTP_PROXY to fail closed by default")
		}
	})

	// Explicit MGY_AI_ASSIST_ALLOW_FAKE_IP=1 forwards plain HTTP Fake-IP request using original hostname (not pinned Fake-IP).
	t.Run("env=1 forwards plain HTTP Fake-IP under HTTP_PROXY with original hostname", func(t *testing.T) {
		t.Setenv("MGY_AI_ASSIST_ALLOW_FAKE_IP", "1")
		var rawWire atomic.Value
		httpProxyLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen plain proxy: %v", err)
		}
		t.Cleanup(func() { _ = httpProxyLn.Close() })
		go func() {
			conn, err := httpProxyLn.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			buf := make([]byte, 4096)
			n, _ := conn.Read(buf)
			rawWire.Store(string(buf[:n]))
			_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 11\r\nConnection: close\r\n\r\n{\"ok\":true}"))
		}()
		plainProxyURL, _ := url.Parse("http://" + httpProxyLn.Addr().String())
		c := newGuardedAIAssistClient(nil)
		rt := c.Transport.(*guardedAIAssistRoundTripper)
		rt.proxyFunc = http.ProxyURL(plainProxyURL)
		rt.lookupIP = func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("198.18.0.55")}}, nil
		}
		req, _ := http.NewRequest(http.MethodGet, "http://deeplx.custom.example/translate?k=1", nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("expected plain HTTP Fake-IP under HTTP_PROXY with env=1 to succeed, got: %v", err)
		}
		_ = resp.Body.Close()
		wire, _ := rawWire.Load().(string)
		if !strings.Contains(wire, "GET http://deeplx.custom.example/translate?k=1 HTTP/1.1\r\n") {
			t.Fatalf("expected original hostname in HTTP proxy request-line, got:\n%s", wire)
		}
		if strings.Contains(wire, "198.18.0.55") {
			t.Fatalf("must not leak Fake-IP into HTTP proxy request-line:\n%s", wire)
		}
	})
}
