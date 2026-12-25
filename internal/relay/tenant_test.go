package relay

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

func TestMultiTenantValidation(t *testing.T) {
	baseCfg := func(tenants ...TenantConfig) ServerConfig {
		return ServerConfig{
			SigningSecret:   "mgy-secret-0123456789abcdef",
			ControlHosts:    []string{"ctl.hk4.multigravity.app"},
			AllowedSuffixes: []string{".hk4.multigravity.app"},
			Tenants:         tenants,
		}
	}

	validModex := func() TenantConfig {
		return TenantConfig{
			ID:                 "modex",
			ServiceName:        "modex-relay",
			TokenPrefix:        "mdxr1",
			UpgradePath:        "/_modex_tunnel",
			PoolMaxHeader:      "X-Modex-Relay-Pool-Max",
			ProxyHeader:        "X-Modex-Relay",
			SigningSecret:      "modex-secret-fedcba9876543210",
			ControlHosts:       []string{"ctl.hk1.modex.page"},
			AllowedSuffixes:    []string{".hk1.modex.page"},
			MaxTunnels:         300,
			DisableOfflineHTML: true,
		}
	}

	t.Run("accepts disjoint tenants and nested suffixes within same tenant", func(t *testing.T) {
		cfg := ServerConfig{
			SigningSecret:   "mgy-secret-0123456789abcdef",
			ControlHosts:    []string{"ctl.sg4.multigravity.app", "relay.multigravity.app", "relay.jiuge.space"},
			AllowedSuffixes: []string{".sg4.multigravity.app", ".jiuge.space", ".multigravity.app"},
			Tenants: []TenantConfig{{
				ID:                 "modex",
				TokenPrefix:        "mdxr1",
				UpgradePath:        "/_modex_tunnel",
				SigningSecret:      "modex-secret-fedcba9876543210",
				ControlHosts:       []string{"ctl.sg1.modex.page", "relay.modex.page"},
				AllowedSuffixes:    []string{".sg1.modex.page", ".modex.page"},
				MaxTunnels:         600,
				DisableOfflineHTML: true,
			}},
		}
		srv, err := NewServer(cfg)
		if err != nil {
			t.Fatalf("expected valid sg4+modex config, got err: %v", err)
		}
		srv.Close()
	})

	t.Run("rejects primary wildcard when secondary tenants configured", func(t *testing.T) {
		cfg := baseCfg(validModex())
		cfg.AllowedSuffixes = nil
		if _, err := NewServer(cfg); err == nil {
			t.Fatal("expected error when primary AllowedSuffixes is empty with Tenants set")
		}
	})

	t.Run("rejects reserved default id and duplicate ids", func(t *testing.T) {
		bad := validModex()
		bad.ID = "default"
		if _, err := NewServer(baseCfg(bad)); err == nil {
			t.Fatal("expected error for id=default")
		}
		a := validModex()
		b := validModex()
		b.ControlHosts = []string{"ctl.hk2.modex.page"}
		b.AllowedSuffixes = []string{".hk2.modex.page"}
		if _, err := NewServer(baseCfg(a, b)); err == nil {
			t.Fatal("expected error for duplicate tenant id")
		}
	})

	t.Run("rejects overlapping control hosts and suffixes across tenants", func(t *testing.T) {
		clashCtrl := validModex()
		clashCtrl.ControlHosts = []string{"ctl.hk4.multigravity.app"}
		if _, err := NewServer(baseCfg(clashCtrl)); err == nil {
			t.Fatal("expected error for colliding control host")
		}

		clashSuffix := validModex()
		clashSuffix.AllowedSuffixes = []string{".multigravity.app"}
		if _, err := NewServer(baseCfg(clashSuffix)); err == nil {
			t.Fatal("expected error for parent suffix overlapping primary")
		}

		childSuffix := validModex()
		childSuffix.AllowedSuffixes = []string{".sub.hk4.multigravity.app"}
		if _, err := NewServer(baseCfg(childSuffix)); err == nil {
			t.Fatal("expected error for child suffix overlapping primary")
		}
	})

	t.Run("rejects invalid prefix, upgrade path, or missing secret", func(t *testing.T) {
		noSec := validModex()
		noSec.SigningSecret = ""
		if _, err := NewServer(baseCfg(noSec)); err == nil {
			t.Fatal("expected error for missing SigningSecret")
		}

		badPrefix := validModex()
		badPrefix.TokenPrefix = "BAD PREFIX!"
		if _, err := NewServer(baseCfg(badPrefix)); err == nil {
			t.Fatal("expected error for invalid TokenPrefix")
		}

		badPath := validModex()
		badPath.UpgradePath = "/healthz"
		if _, err := NewServer(baseCfg(badPath)); err == nil {
			t.Fatal("expected error for UpgradePath=/healthz")
		}
	})
}

func dialTenantTunnel(t *testing.T, baseURL, controlHost, upgradePath, token string, handler http.Handler) (*http.Response, func()) {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + upgradePath + "?conn=0&gen=testgen1"
	hdr := http.Header{
		"Authorization": []string{"Bearer " + token},
		"Host":          []string{controlHost},
	}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, resp, err := dialer.Dial(wsURL, hdr)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return resp, nil
	}
	wsc := newWSNetConn(conn)
	sess, err := yamux.Client(wsc, defaultYamuxConfig())
	if err != nil {
		_ = wsc.Close()
		t.Fatalf("yamux client: %v", err)
	}
	ln := NewStreamListener()
	httpSrv := &http.Server{Handler: handler}
	serveDone := make(chan struct{})
	acceptDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		_ = httpSrv.Serve(ln)
	}()
	go func() {
		defer close(acceptDone)
		for {
			stream, err := sess.AcceptStream()
			if err != nil {
				ln.Close()
				return
			}
			if !ln.Enqueue(stream) {
				_ = stream.Close()
			}
		}
	}()
	cleanup := func() {
		_ = sess.Close()
		_ = wsc.Close()
		ln.Close()
		_ = httpSrv.Close()
		<-acceptDone
		<-serveDone
	}
	return resp, cleanup
}

func waitForTenantTunnelReady(t *testing.T, srv *Server, tenantID, domain string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.waitForTenantTunnel(ctx, tenantID, domain); err != nil {
		t.Fatalf("timed out waiting for tenant %q tunnel %q registration: %v", tenantID, domain, err)
	}
}

func TestMultiTenantIsolationEndToEnd(t *testing.T) {
	mgySecret := "mgy-secret-11111111111111111111"
	modexSecret := "modex-secret-22222222222222222222"

	srv, err := NewServer(ServerConfig{
		SigningSecret:          mgySecret,
		ControlHosts:           []string{"ctl.hk4.multigravity.app"},
		AllowedSuffixes:        []string{".hk4.multigravity.app"},
		MaxTunnels:             2,
		MaxStreamsPerTunnel:    16,
		PerTunnelDailySoftBytes: 4096,
		PerTunnelDailyHardBytes: 8192,
		PerIPDailySoftBytes:    4096,
		PerIPDailyHardBytes:    8192,
		Tenants: []TenantConfig{{
			ID:                  "modex",
			ServiceName:         "modex-relay",
			TokenPrefix:         "mdxr1",
			UpgradePath:         "/_modex_tunnel",
			PoolMaxHeader:       "X-Modex-Relay-Pool-Max",
			ProxyHeader:         "X-Modex-Relay",
			SigningSecret:       modexSecret,
			ControlHosts:        []string{"ctl.hk1.modex.page"},
			AllowedSuffixes:     []string{".hk1.modex.page"},
			MaxTunnels:          1,
			MaxStreamsPerTunnel: 8,
			DisableOfflineHTML:  true,
		}},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	ts := httptest.NewServer(srv)
	defer ts.Close()

	const sameSID = "abcd1234"
	mgyTok1, err := SignToken(mgySecret, TokenClaims{
		ShortID:   sameSID,
		OwnerHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Domain:    "r-" + sameSID + ".hk4.multigravity.app",
		Region:    "ap",
	})
	if err != nil {
		t.Fatalf("SignToken mgy1: %v", err)
	}
	modexTok1, err := SignTokenWithPrefix("mdxr1", modexSecret, TokenClaims{
		ShortID:   sameSID,
		OwnerHash: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		Domain:    "r-" + sameSID + ".hk1.modex.page",
		Region:    "ap",
	})
	if err != nil {
		t.Fatalf("SignTokenWithPrefix modex1: %v", err)
	}

	// 1. Cross-tenant secret / prefix / domain / path rejection matrix
	t.Run("cross-tenant attacks rejected", func(t *testing.T) {
		// Modex token sent to mgy control host -> 401
		if resp, cleanup := dialTenantTunnel(t, ts.URL, "ctl.hk4.multigravity.app", "/_mgy_tunnel", modexTok1, nil); cleanup != nil {
			cleanup()
			t.Fatal("expected modex token to fail on mgy control host")
		} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("modex token on mgy control status = %v, want 401", resp)
		}

		// mgy token sent to modex control host -> 401
		if resp, cleanup := dialTenantTunnel(t, ts.URL, "ctl.hk1.modex.page", "/_modex_tunnel", mgyTok1, nil); cleanup != nil {
			cleanup()
			t.Fatal("expected mgy token to fail on modex control host")
		} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("mgy token on modex control status = %v, want 401", resp)
		}

		// Forged mdxr1 token signed with mgySecret -> 401
		forgedPrefixTok, _ := SignTokenWithPrefix("mdxr1", mgySecret, TokenClaims{
			ShortID:   sameSID,
			OwnerHash: "cccccccccccccccccccccccccccccccc",
			Domain:    "r-" + sameSID + ".hk1.modex.page",
		})
		if resp, cleanup := dialTenantTunnel(t, ts.URL, "ctl.hk1.modex.page", "/_modex_tunnel", forgedPrefixTok, nil); cleanup != nil {
			cleanup()
			t.Fatal("expected mdxr1 signed with mgy secret to fail")
		} else if resp == nil || resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("forged secret status = %v, want 401", resp)
		}

		// Valid modex secret claiming mgy domain -> 403 domain_not_allowed
		crossDomTok, _ := SignTokenWithPrefix("mdxr1", modexSecret, TokenClaims{
			ShortID:   "deadbeef",
			OwnerHash: "dddddddddddddddddddddddddddddddd",
			Domain:    "r-deadbeef.hk4.multigravity.app",
		})
		if resp, cleanup := dialTenantTunnel(t, ts.URL, "ctl.hk1.modex.page", "/_modex_tunnel", crossDomTok, nil); cleanup != nil {
			cleanup()
			t.Fatal("expected modex token claiming mgy domain to fail")
		} else if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Fatalf("cross-domain status = %v, want 403", resp)
		}

		// Valid modex secret claiming reserved modex control host -> 403
		reservedTok, _ := SignTokenWithPrefix("mdxr1", modexSecret, TokenClaims{
			ShortID:   "deadbeef",
			OwnerHash: "dddddddddddddddddddddddddddddddd",
			Domain:    "ctl.hk1.modex.page",
		})
		if resp, cleanup := dialTenantTunnel(t, ts.URL, "ctl.hk1.modex.page", "/_modex_tunnel", reservedTok, nil); cleanup != nil {
			cleanup()
			t.Fatal("expected reserved control host claim to fail")
		} else if resp == nil || resp.StatusCode != http.StatusForbidden {
			t.Fatalf("reserved control host status = %v, want 403", resp)
		}

		// Wrong upgrade path on modex control host -> 404
		if resp, cleanup := dialTenantTunnel(t, ts.URL, "ctl.hk1.modex.page", "/_mgy_tunnel", modexTok1, nil); cleanup != nil {
			cleanup()
			t.Fatal("expected /_mgy_tunnel on modex control host to fail")
		} else if resp == nil || resp.StatusCode != http.StatusNotFound {
			t.Fatalf("wrong upgrade path status = %v, want 404", resp)
		}
	})

	// 2. Connect SAME shortID on BOTH tenants simultaneously
	mgyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen-Proxy-Header", r.Header.Get("X-Mgy-Relay"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello-from-mgy"))
	})
	modexHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen-Proxy-Header", r.Header.Get("X-Modex-Relay"))
		w.WriteHeader(http.StatusOK)
		if r.URL.Path == "/big" {
			_, _ = w.Write([]byte(strings.Repeat("X", 9000)))
			return
		}
		_, _ = w.Write([]byte("hello-from-modex"))
	})

	mgyResp, cleanupMgy1 := dialTenantTunnel(t, ts.URL, "ctl.hk4.multigravity.app", "/_mgy_tunnel", mgyTok1, mgyHandler)
	if cleanupMgy1 == nil {
		t.Fatalf("mgy1 tunnel failed: %v", mgyResp)
	}
	defer cleanupMgy1()
	waitForTenantTunnelReady(t, srv, "default", "r-"+sameSID+".hk4.multigravity.app")
	if got := mgyResp.Header.Get("X-Mgy-Relay-Pool-Max"); got == "" {
		t.Fatalf("expected X-Mgy-Relay-Pool-Max header on mgy upgrade")
	}

	modexResp, cleanupModex1 := dialTenantTunnel(t, ts.URL, "ctl.hk1.modex.page", "/_modex_tunnel", modexTok1, modexHandler)
	if cleanupModex1 == nil {
		t.Fatalf("modex1 tunnel failed: %v", modexResp)
	}
	defer cleanupModex1()
	waitForTenantTunnelReady(t, srv, "modex", "r-"+sameSID+".hk1.modex.page")
	if got := modexResp.Header.Get("X-Modex-Relay-Pool-Max"); got == "" {
		t.Fatalf("expected X-Modex-Relay-Pool-Max header on modex upgrade")
	}
	if got := modexResp.Header.Get("X-Mgy-Relay-Pool-Max"); got != "" {
		t.Fatalf("unexpected X-Mgy-Relay-Pool-Max leaked on modex upgrade: %q", got)
	}

	// 3. Per-tenant capacity cap isolation:
	// Modex MaxTunnels=1 -> 2nd Modex gateway gets 503 relay_capacity_full,
	// while 2nd mgy gateway STILL connects (MaxTunnels=2)!
	modexTok2, _ := SignTokenWithPrefix("mdxr1", modexSecret, TokenClaims{
		ShortID:   "22223333",
		OwnerHash: "22222222222222222222222222222222",
		Domain:    "r-22223333.hk1.modex.page",
	})
	if resp, cleanup := dialTenantTunnel(t, ts.URL, "ctl.hk1.modex.page", "/_modex_tunnel", modexTok2, modexHandler); cleanup != nil {
		cleanup()
		t.Fatal("expected 2nd modex tunnel to hit modex MaxTunnels=1 cap")
	} else if resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("2nd modex tunnel status = %v, want 503", resp)
	}

	mgyTok2, _ := SignToken(mgySecret, TokenClaims{
		ShortID:   "44445555",
		OwnerHash: "44444444444444444444444444444444",
		Domain:    "r-44445555.hk4.multigravity.app",
	})
	_, cleanupMgy2 := dialTenantTunnel(t, ts.URL, "ctl.hk4.multigravity.app", "/_mgy_tunnel", mgyTok2, mgyHandler)
	if cleanupMgy2 == nil {
		t.Fatal("expected 2nd mgy tunnel to succeed independently of modex capacity cap")
	}
	defer cleanupMgy2()
	waitForTenantTunnelReady(t, srv, "default", "r-44445555.hk4.multigravity.app")

	if got := srv.TenantActiveTunnels("default"); got != 2 {
		t.Fatalf("default active tunnels = %d, want 2", got)
	}
	if got := srv.TenantActiveTunnels("modex"); got != 1 {
		t.Fatalf("modex active tunnels = %d, want 1", got)
	}

	// 4. Verify public proxy routing + proxy headers
	client := ts.Client()
	callPublic := func(host, path, accept string) (*http.Response, string) {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+path, nil)
		req.Host = host
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s%s: %v", host, path, err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(b)
	}

	rMgy, bMgy := callPublic("r-"+sameSID+".hk4.multigravity.app", "/ping", "")
	if rMgy.StatusCode != 200 || bMgy != "hello-from-mgy" || rMgy.Header.Get("X-Seen-Proxy-Header") != "1" {
		t.Fatalf("mgy proxy mismatch: code=%d body=%q hdr=%q", rMgy.StatusCode, bMgy, rMgy.Header.Get("X-Seen-Proxy-Header"))
	}

	rModex, bModex := callPublic("r-"+sameSID+".hk1.modex.page", "/ping", "")
	if rModex.StatusCode != 200 || bModex != "hello-from-modex" || rModex.Header.Get("X-Seen-Proxy-Header") != "1" {
		t.Fatalf("modex proxy mismatch: code=%d body=%q hdr=%q", rModex.StatusCode, bModex, rModex.Header.Get("X-Seen-Proxy-Header"))
	}

	// 5. Verify offline 503 HTML suppression on modex vs preserved HTML auto-heal on mgy
	rOffModex, bOffModex := callPublic("r-99998888.hk1.modex.page", "/", "text/html")
	if rOffModex.StatusCode != http.StatusServiceUnavailable || !strings.Contains(rOffModex.Header.Get("Content-Type"), "application/json") || strings.Contains(bOffModex, "mgy") {
		t.Fatalf("expected JSON 503 without mgy branding on offline modex host, got code=%d ct=%q body=%q", rOffModex.StatusCode, rOffModex.Header.Get("Content-Type"), bOffModex)
	}
	rOffMgy, bOffMgy := callPublic("r-99998888.hk4.multigravity.app", "/", "text/html")
	if rOffMgy.StatusCode != http.StatusServiceUnavailable || !strings.Contains(rOffMgy.Header.Get("Content-Type"), "text/html") || !strings.Contains(bOffMgy, "Multigravity") {
		t.Fatalf("expected HTML auto-heal page on offline mgy host, got code=%d ct=%q", rOffMgy.StatusCode, rOffMgy.Header.Get("Content-Type"))
	}

	// 6. Quota isolation: blow through modex 8 KiB hard daily cap on sameSID + same loopback IP;
	// mgy's sameSID on the SAME loopback IP must remain completely unthrottled!
	_, _ = callPublic("r-"+sameSID+".hk1.modex.page", "/big", "")
	rModexCapped, bModexCapped := callPublic("r-"+sameSID+".hk1.modex.page", "/ping", "")
	if rModexCapped.StatusCode != http.StatusTooManyRequests || !strings.Contains(bModexCapped, "tunnel_quota_exceeded") {
		t.Fatalf("expected modex sameSID to be hard-capped (429), got code=%d body=%q", rModexCapped.StatusCode, bModexCapped)
	}
	rMgyStillOK, bMgyStillOK := callPublic("r-"+sameSID+".hk4.multigravity.app", "/ping", "")
	if rMgyStillOK.StatusCode != http.StatusOK || bMgyStillOK != "hello-from-mgy" {
		t.Fatalf("expected mgy sameSID on same IP to remain unaffected by modex quota cap, got code=%d body=%q", rMgyStillOK.StatusCode, bMgyStillOK)
	}

	// 7. Tenant-scoped /healthz telemetry isolation
	fetchHealthz := func(host string) map[string]any {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/healthz", nil)
		req.Host = host
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s/healthz: %v", host, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
			t.Fatalf("decode %s/healthz: %v", host, err)
		}
		return out
	}

	// Wait past any 2s cache window or force generation bump before inspecting final quota metrics
	srv.defaultTenant.healthzGen.Add(1)
	srv.tenantByID("modex").healthzGen.Add(1)

	hzMgy := fetchHealthz("ctl.hk4.multigravity.app")
	if hzMgy["service"] != "mgy-relay" {
		t.Fatalf("mgy healthz service = %v", hzMgy["service"])
	}
	if int(hzMgy["active_tunnels"].(float64)) != 2 {
		t.Fatalf("mgy healthz active_tunnels = %v, want 2", hzMgy["active_tunnels"])
	}
	if _, hasTenant := hzMgy["tenant"]; hasTenant {
		t.Fatalf("mgy default healthz should not expose tenant key, got %v", hzMgy["tenant"])
	}
	if int(hzMgy["throttled_tunnels"].(float64)) != 0 || int(hzMgy["throttled_ips"].(float64)) != 0 {
		t.Fatalf("mgy healthz must not include modex throttled counts: %+v", hzMgy)
	}

	hzModex := fetchHealthz("ctl.hk1.modex.page")
	if hzModex["service"] != "modex-relay" || hzModex["tenant"] != "modex" {
		t.Fatalf("modex healthz identity mismatch: %+v", hzModex)
	}
	if int(hzModex["active_tunnels"].(float64)) != 1 || int(hzModex["max_tunnels"].(float64)) != 1 {
		t.Fatalf("modex healthz tunnels/max mismatch: %+v", hzModex)
	}
	if _, hasLegacy := hzModex["legacy_cf_tunnels"]; hasLegacy {
		t.Fatalf("modex healthz should not include legacy_cf_tunnels")
	}
	if int(hzModex["throttled_tunnels"].(float64)) < 1 || int(hzModex["throttled_ips"].(float64)) < 1 {
		t.Fatalf("expected modex healthz to reflect modex throttled counts, got %+v", hzModex)
	}
}

func TestCrossLanguageModexWorkerTokenInterop(t *testing.T) {
	// Token generated by codex-mobile/relay-worker/worker.mjs signModexRelayToken()
	// using WebCrypto HMAC-SHA256 with secret "cross-lang-modex-secret-0123456789".
	const jsToken = "mdxr1.eyJ2IjoxLCJzaWQiOiIxYTJiM2M0ZCIsIm9oIjoiMDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWYiLCJkb20iOiJyLTFhMmIzYzRkLmhrMS5tb2RleC5wYWdlIiwicmVnIjoiYXAiLCJpYXQiOjE3OTgxMzIwOTV9.ul3R1LdGaiQb7qWETJeQJM02EAQvVbw7ugrSMz3ckew"
	const secret = "cross-lang-modex-secret-0123456789"

	claims, err := VerifyTokenWithPrefixAny("mdxr1", secret, nil, jsToken, time.Unix(1798132155, 0), time.Hour)
	if err != nil {
		t.Fatalf("cross-language JS modex-tunnel token failed Go VerifyTokenWithPrefixAny: %v", err)
	}
	if claims.ShortID != "1a2b3c4d" || claims.Domain != "r-1a2b3c4d.hk1.modex.page" || claims.Region != "ap" {
		t.Fatalf("unexpected verified claims: %+v", claims)
	}
	// Default mgyr1 verifier must reject the mdxr1 token even with the same secret.
	if _, err := VerifyToken(secret, jsToken, time.Unix(1798132155, 0), time.Hour); err == nil {
		t.Fatal("default mgyr1 verifier must reject mdxr1 token")
	}
}
