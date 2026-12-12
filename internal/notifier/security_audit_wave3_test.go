package notifier

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

func TestWebhookDispatcher_ProxiedHostnamePinsValidatedIPAndBlocksSSRF(t *testing.T) {
	store, err := NewWebhookChannelStore(filepath.Join(t.TempDir(), "webhooks.json"))
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}
	d := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	if _, ok := d.client.Transport.(*http.Transport); !ok {
		t.Fatalf("expected d.client.Transport to remain *http.Transport, got %T", d.client.Transport)
	}

	var proxyHitCount atomic.Int32
	var gotWireReq string
	var proxyMu sync.Mutex
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	t.Cleanup(func() { _ = proxyLn.Close() })
	go func() {
		for {
			conn, err := proxyLn.Accept()
			if err != nil {
				return
			}
			proxyHitCount.Add(1)
			buf := make([]byte, 4096)
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			n, _ := conn.Read(buf)
			raw := string(buf[:n])
			proxyMu.Lock()
			gotWireReq = raw
			proxyMu.Unlock()
			if strings.HasPrefix(raw, "CONNECT ") {
				_, _ = conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"))
			} else {
				_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 11\r\nConnection: close\r\n\r\n{\"ok\":true}"))
			}
			_ = conn.Close()
		}
	}()
	proxyURL, _ := url.Parse("http://" + proxyLn.Addr().String())

	origProxyFn := proxyFromEnvFn
	origLookupFn := lookupIPAddrFn
	t.Cleanup(func() {
		proxyFromEnvFn = origProxyFn
		lookupIPAddrFn = origLookupFn
	})

	proxyFromEnvFn = func(*http.Request) (*url.URL, error) {
		return proxyURL, nil
	}

	// 1. Public hostname resolves once and proxy receives pinned IP target + original Host header.
	var lookupCount atomic.Int32
	lookupIPAddrFn = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		lookupCount.Add(1)
		if host != "hooks.example.com" {
			t.Errorf("unexpected lookup host %q", host)
		}
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://hooks.example.com/notify", strings.NewReader(`{"hi":1}`))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := d.doWebhookHTTP(req)
	if err != nil {
		t.Fatalf("doWebhookHTTP(public via proxy): %v", err)
	}
	_ = resp.Body.Close()

	if lookupCount.Load() != 1 {
		t.Fatalf("expected exactly 1 DNS lookup (no TOCTOU double-resolve), got %d", lookupCount.Load())
	}
	proxyMu.Lock()
	wireHTTP := gotWireReq
	proxyMu.Unlock()
	if !strings.HasPrefix(wireHTTP, "POST http://93.184.216.34:80/notify HTTP/1.1\r\n") {
		t.Fatalf("plain HTTP proxy wire request line = %q, want pinned IP target", wireHTTP)
	}
	if !strings.Contains(wireHTTP, "\r\nHost: hooks.example.com\r\n") {
		t.Fatalf("plain HTTP proxy wire request missing preserved Host: hooks.example.com header: %q", wireHTTP)
	}

	// 1b. HTTPS webhook via HTTP proxy must send CONNECT to pinned IP literal (no proxy DNS lookup).
	httpsReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://hooks.example.com/notify", strings.NewReader(`{"hi":1}`))
	_, _ = d.doWebhookHTTP(httpsReq) // proxy returns 502 after capturing CONNECT line
	proxyMu.Lock()
	wireCONNECT := gotWireReq
	proxyMu.Unlock()
	if !strings.HasPrefix(wireCONNECT, "CONNECT 93.184.216.34:443 HTTP/1.1\r\n") {
		t.Fatalf("HTTPS proxy CONNECT wire line = %q, want CONNECT 93.184.216.34:443", wireCONNECT)
	}

	// 2. Hostname resolving to cloud metadata IP 169.254.169.254 is blocked BEFORE contacting proxy.
	hitsBefore := proxyHitCount.Load()
	lookupIPAddrFn = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("169.254.169.254")}}, nil
	}
	badReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://rebind.evil.example/notify", strings.NewReader(`{}`))
	if badResp, badErr := d.doWebhookHTTP(badReq); badErr == nil {
		_ = badResp.Body.Close()
		t.Fatal("expected proxied webhook resolving to 169.254.169.254 to be blocked")
	}
	if proxyHitCount.Load() != hitsBefore {
		t.Fatal("blocked SSRF destination must NOT contact upstream proxy")
	}
}

func makeSelfSignedCertForTest(t *testing.T, dnsName string, ip net.IP) (tls.Certificate, *x509.Certificate) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ecdsa.GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dnsName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if dnsName != "" {
		tmpl.DNSNames = []string{dnsName}
	}
	if ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("ParseCertificate: %v", err)
	}
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
	}, cert
}

func TestWebhookDispatcher_HTTPSProxySeparatesTLSAndFallsBackAcrossValidatedIPs(t *testing.T) {
	// Target cert is valid ONLY for hooks.example.com (NOT 127.0.0.1);
	// Proxy cert (from httptest.NewTLSServer) is valid ONLY for 127.0.0.1 (NOT hooks.example.com).
	targetTLSCert, targetX509 := makeSelfSignedCertForTest(t, "hooks.example.com", nil)

	var mu sync.Mutex
	var seenTargets []string
	var innerSNI, innerHost string

	httpsProxy := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			mu.Lock()
			seenTargets = append(seenTargets, "CONNECT "+r.Host)
			mu.Unlock()
			hj, ok := w.(http.Hijacker)
			if !ok {
				http.Error(w, "no hijack", http.StatusInternalServerError)
				return
			}
			conn, rw, err := hj.Hijack()
			if err != nil {
				return
			}
			defer conn.Close()
			_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
			_ = rw.Flush()
			// Perform inner TLS handshake for hooks.example.com inside the CONNECT tunnel!
			tlsConn := tls.Server(conn, &tls.Config{
				Certificates: []tls.Certificate{targetTLSCert},
			})
			if err := tlsConn.Handshake(); err != nil {
				return
			}
			defer tlsConn.Close()
			state := tlsConn.ConnectionState()
			innerReq, err := http.ReadRequest(bufio.NewReader(tlsConn))
			if err != nil {
				return
			}
			_, _ = io.Copy(io.Discard, innerReq.Body)
			_ = innerReq.Body.Close()
			mu.Lock()
			innerSNI = state.ServerName
			innerHost = innerReq.Host
			mu.Unlock()
			_, _ = tlsConn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok"))
			return
		}

		// Plain HTTP forwarded through HTTPS proxy: fail first IP (93.184.216.34) by closing
		// conn abruptly to exercise validated-IP fallback to 93.184.216.35!
		mu.Lock()
		seenTargets = append(seenTargets, r.Method+" "+r.RequestURI)
		mu.Unlock()
		if strings.Contains(r.RequestURI, "93.184.216.34") {
			if hj, ok := w.(http.Hijacker); ok {
				if c, _, err := hj.Hijack(); err == nil {
					_ = c.Close()
					return
				}
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(httpsProxy.Close)

	rootPool := x509.NewCertPool()
	rootPool.AddCert(httpsProxy.Certificate())
	rootPool.AddCert(targetX509)

	store, err := NewWebhookChannelStore(filepath.Join(t.TempDir(), "webhooks-https-proxy.json"))
	if err != nil {
		t.Fatalf("NewWebhookChannelStore: %v", err)
	}
	d := NewWebhookDispatcher(store, WebhookDispatcherOptions{})
	d.client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    rootPool,
	}

	origProxyFn := proxyFromEnvFn
	origLookupFn := lookupIPAddrFn
	t.Cleanup(func() {
		proxyFromEnvFn = origProxyFn
		lookupIPAddrFn = origLookupFn
	})
	proxyURL, _ := url.Parse(httpsProxy.URL)
	proxyFromEnvFn = func(*http.Request) (*url.URL, error) { return proxyURL, nil }

	// Return IPv6 first + two IPv4s: doWebhookHTTP must prioritize IPv4, fail on .34, and fall back to .35!
	lookupIPAddrFn = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return []net.IPAddr{
			{IP: net.ParseIP("2001:db8::1")},
			{IP: net.ParseIP("93.184.216.34")},
			{IP: net.ParseIP("93.184.216.35")},
		}, nil
	}

	// 1. Plain HTTP webhook over HTTPS proxy with IP fallback.
	reqHTTP, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://hooks.example.com/notify", bytes.NewReader([]byte(`{"ev":1}`)))
	if err != nil {
		t.Fatalf("NewRequest HTTP: %v", err)
	}
	respHTTP, err := d.doWebhookHTTP(reqHTTP)
	if err != nil {
		t.Fatalf("doWebhookHTTP(http via https proxy with IP fallback): %v", err)
	}
	_ = respHTTP.Body.Close()
	if respHTTP.StatusCode != http.StatusOK {
		t.Fatalf("HTTP via HTTPS proxy status = %d, want 200", respHTTP.StatusCode)
	}

	// 2. HTTPS webhook over HTTPS proxy: outer proxy TLS verifies 127.0.0.1 cert, CONNECT pins IP,
	// and inner target TLS verifies hooks.example.com cert with SNI=hooks.example.com + Host=hooks.example.com!
	lookupIPAddrFn = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.35")}}, nil
	}
	reqHTTPS, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://hooks.example.com/notify", bytes.NewReader([]byte(`{"ev":2}`)))
	if err != nil {
		t.Fatalf("NewRequest HTTPS: %v", err)
	}
	respHTTPS, err := d.doWebhookHTTP(reqHTTPS)
	if err != nil {
		t.Fatalf("doWebhookHTTP(https via https proxy): %v", err)
	}
	_ = respHTTPS.Body.Close()
	if respHTTPS.StatusCode != http.StatusOK {
		t.Fatalf("HTTPS via HTTPS proxy status = %d, want 200", respHTTPS.StatusCode)
	}

	mu.Lock()
	targets := append([]string(nil), seenTargets...)
	gotSNI, gotHost := innerSNI, innerHost
	mu.Unlock()
	if len(targets) < 3 ||
		!strings.Contains(targets[0], "93.184.216.34:80") ||
		!strings.Contains(targets[1], "93.184.216.35:80") ||
		targets[2] != "CONNECT 93.184.216.35:443" {
		t.Fatalf("unexpected proxy target sequence: %v", targets)
	}
	if gotSNI != "hooks.example.com" || gotHost != "hooks.example.com" {
		t.Fatalf("inner TLS SNI=%q Host=%q, want hooks.example.com for both", gotSNI, gotHost)
	}
}

func TestWatcher_ClearsStuckBackgroundWaitAndDisappearedRunningSession(t *testing.T) {
	var mu sync.Mutex
	inSummaries := true
	summaryStatus := "CASCADE_RUN_STATUS_IDLE"
	failTrajectory := true

	mockUpstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		inc := inSummaries
		st := summaryStatus
		failTraj := failTrajectory
		mu.Unlock()

		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			if inc {
				_, _ = w.Write([]byte(`{"trajectorySummaries":{"cas_bg_1":{"summary":"BG test","status":"` + st + `","stepCount":5,"lastModifiedTime":"2026-12-12T00:00:00Z"}}}`))
			} else {
				_, _ = w.Write([]byte(`{"trajectorySummaries":{}}`))
			}
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			if failTraj {
				http.Error(w, "upstream error", http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(`{"status":"` + st + `","trajectory":{"trajectoryId":"cas_bg_1","cascadeId":"cas_bg_1","steps":[]}}`))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(mockUpstream.Close)

	port := mockUpstream.Listener.Addr().(*net.TCPAddr).Port
	p := proxy.NewProxy(inspector.NewInspector(10 * time.Second))
	p.SetTestUpstream(port, "test-token")

	sender := &mockSender{}
	notif := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	w := NewWatcher(p, notif)

	// Subtest 1: Stuck waitingForBackground clears after >3 failed trajectory fetches.
	w.mu.Lock()
	w.knownSessions["cas_bg_1"] = &sessionTrackingState{
		lastStatus:           "CASCADE_RUN_STATUS_IDLE",
		lastSteps:            5,
		waitingForBackground: true,
	}
	w.hasInitialSync = true
	w.mu.Unlock()

	for i := 1; i <= 3; i++ {
		if rc := w.scanOnce(); rc == 0 {
			t.Fatalf("scan %d: expected runningCount>0 while retries <= 3", i)
		}
	}
	if rc := w.scanOnce(); rc != 0 {
		t.Fatalf("scan 4: expected runningCount == 0 after background-wait retries exhausted, got %d", rc)
	}
	if _, idle := w.IdleSince(); !idle {
		t.Fatal("expected watcher.IdleSince() == true after clearing stuck waitingForBackground")
	}

	// Subtest 2: Disappeared RUNNING session clears after >3 failed orphan fetches.
	mu.Lock()
	inSummaries = false
	mu.Unlock()
	w.mu.Lock()
	w.knownSessions["cas_gone_1"] = &sessionTrackingState{
		lastStatus: "CASCADE_RUN_STATUS_RUNNING",
		lastSteps:  8,
	}
	w.mu.Unlock()

	for i := 1; i <= 3; i++ {
		if rc := w.scanOnce(); rc == 0 {
			t.Fatalf("orphan scan %d: expected runningCount>0 while retries <= 3", i)
		}
	}
	if rc := w.scanOnce(); rc != 0 {
		t.Fatalf("orphan scan 4: expected runningCount == 0 after disappeared RUNNING retries exhausted, got %d", rc)
	}
	w.mu.Lock()
	goneState := w.knownSessions["cas_gone_1"]
	w.mu.Unlock()
	if goneState == nil || goneState.lastStatus != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("expected disappeared RUNNING session to transition to IDLE, got %+v", goneState)
	}
	if _, idle := w.IdleSince(); !idle {
		t.Fatal("expected watcher.IdleSince() == true after clearing disappeared RUNNING session")
	}
}

func TestNotifier_FireDeferredApprovalDismissRace(t *testing.T) {
	sender := &mockSender{}
	n := NewNotifierWithSender(config.NotificationConfig{Enabled: true}, sender)
	n.desktopPresence = nil

	inVerify := make(chan struct{})
	releaseVerify := make(chan struct{})
	n.mu.Lock()
	n.approvalVerifier = func(cascadeID, approvalKey string) (bool, *proxy.TrajectoryDetails) {
		close(inVerify)
		<-releaseVerify
		return true, nil
	}
	n.mu.Unlock()

	dedupKey := "action:cas_race_1:cmd:1"
	n.deferredMu.Lock()
	if n.deferredApprovals == nil {
		n.deferredApprovals = make(map[string]*deferredApproval)
	}
	n.deferredApprovals[dedupKey] = &deferredApproval{
		dedupKey:    dedupKey,
		cascadeID:   "cas_race_1",
		approvalKey: "cmd:1",
		payload: PushPayload{
			Title:     "Approval Needed",
			Body:      "Run ls",
			CascadeID: "cas_race_1",
			Category:  "antigravity_action",
			Meta:      &PushMeta{EventType: "action"},
		},
	}
	n.deferredMu.Unlock()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		n.fireDeferredApproval(dedupKey, "timer")
	}()

	<-inVerify
	// Dismiss while fireDeferredApproval is blocked inside approvalVerifier.
	if err := n.NotifyDismissApproval("cas_race_1", "cmd:1"); err != nil {
		t.Fatalf("NotifyDismissApproval: %v", err)
	}
	close(releaseVerify)
	wg.Wait()

	if got := sender.count.Load(); got != 0 {
		t.Fatalf("expected dismissed in-flight deferred approval NOT to send, got %d sends", got)
	}

	// Verify in-flight tracking maps were cleaned up cleanly.
	n.deferredMu.Lock()
	inFlightLen := len(n.inFlightApprovals)
	metaLen := len(n.inFlightDeferredMeta)
	cancelledLen := len(n.cancelledInFlight)
	n.deferredMu.Unlock()
	if inFlightLen != 0 || metaLen != 0 || cancelledLen != 0 {
		t.Fatalf("expected in-flight maps empty after completion, got inFlight=%d meta=%d cancelled=%d", inFlightLen, metaLen, cancelledLen)
	}
}

func TestNotifier_RedactionAndWebAlertForCacheMissStallAndQuotaLevels(t *testing.T) {
	// 1. cache_miss_alert must redact sensitive session title & token numbers.
	cmRedacted := redactForwardedPushPayload(PushPayload{
		Title:    "Secret Repo Cache Miss",
		Body:     "SecretProject dropped 987654 cached tokens",
		Category: "cache_miss_alert",
		Meta:     &PushMeta{EventType: "cache_miss"},
	})
	if strings.Contains(cmRedacted.Body, "SecretProject") || strings.Contains(cmRedacted.Body, "987654") {
		t.Fatalf("cache_miss_alert leaked sensitive payload in redacted body: %q", cmRedacted.Body)
	}
	if cmRedacted.Title == "" || cmRedacted.Body == "" {
		t.Fatalf("cache_miss_alert redacted title/body must be non-empty: %+v", cmRedacted)
	}
	if cmRedacted.Localize != nil {
		enT, enB := cmRedacted.Localize("en")
		if strings.Contains(enB, "SecretProject") || enT == "" || enB == "" {
			t.Fatalf("cache_miss_alert localized redaction invalid: title=%q body=%q", enT, enB)
		}
	}

	// 2. task_stall_alert must redact sensitive details and map to web kind "error".
	stallPayload := PushPayload{
		Title:     "Stalled: SecretDeployment",
		Body:      "Waiting on prod-db migration",
		CascadeID: "cas_stall_1",
		Category:  "task_stall_alert",
		Meta:      &PushMeta{EventType: "stall"},
	}
	stallRedacted := redactForwardedPushPayload(stallPayload)
	if strings.Contains(stallRedacted.Body, "prod-db") || strings.Contains(stallRedacted.Title, "SecretDeployment") {
		t.Fatalf("task_stall_alert leaked sensitive details: %+v", stallRedacted)
	}

	var gotWebKind string
	emitWebAlertIfNeeded(func(kind, cascadeID, title, body string) {
		gotWebKind = kind
	}, stallPayload)
	if gotWebKind != "error" {
		t.Fatalf("emitWebAlertIfNeeded(task_stall_alert) kind = %q, want error", gotWebKind)
	}

	// 3. Quota levels in Meta.QuotaLevel are respected when redacting without leaking account info.
	qCrit := redactForwardedPushPayload(PushPayload{
		Title:    "alice@corp.com quota 2%",
		Body:     "Claude Sonnet 2% remaining",
		Category: "quota_alert",
		Meta:     &PushMeta{EventType: "quota", QuotaLevel: "critical"},
	})
	qBonus := redactForwardedPushPayload(PushPayload{
		Title:    "alice@corp.com bonus reset",
		Body:     "Bonus pool restored",
		Category: "quota_alert",
		Meta:     &PushMeta{EventType: "quota", QuotaLevel: "bonus_reset"},
	})
	if strings.Contains(qCrit.Body, "alice@corp.com") || strings.Contains(qBonus.Body, "alice@corp.com") {
		t.Fatalf("quota redaction leaked account email: crit=%+v bonus=%+v", qCrit, qBonus)
	}
	if qCrit.Title == qBonus.Title && qCrit.Body == qBonus.Body {
		t.Fatalf("expected Meta.QuotaLevel critical vs bonus_reset to produce distinct redacted copy: crit=%+v bonus=%+v", qCrit, qBonus)
	}
}

func TestCacheMissShadowAuditor_BoundsMapsAndWritesOwnerOnlyFiles(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "audit.json")
	reportPath := filepath.Join(dir, "audit.md")
	a := NewCacheMissShadowAuditor(statePath, reportPath)
	t.Cleanup(func() { _ = a.Close() })

	baseNow := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	hitRate := 5.0
	for i := 0; i < cacheMissAuditMaxSessions+25; i++ {
		cid := fmt.Sprintf("cas_evict_%04d", i)
		a.Observe(CacheMissObservation{
			CascadeID:    cid,
			SessionTitle: "Session",
			Source:       "watcher",
			Mode:         CacheMissModeShadow,
			StepCount:    3,
			Streak:       1,
			CacheHitRate: &hitRate,
			Now:          baseNow.Add(time.Duration(i) * time.Second),
		})
	}

	a.mu.Lock()
	sampleCountAfterEvict := len(a.lastSample)
	a.state.LastNotifiedAt["cas_old_notif"] = baseNow.Add(-cacheMissAlertCooldown - time.Minute)
	a.state.LastNotifiedAt["cas_fresh_notif"] = baseNow.Add(time.Duration(cacheMissAuditMaxSessions) * time.Second)
	a.mu.Unlock()

	if sampleCountAfterEvict > cacheMissAuditMaxSessions {
		t.Fatalf("lastSample exceeded cacheMissAuditMaxSessions (%d): got %d", cacheMissAuditMaxSessions, sampleCountAfterEvict)
	}

	// ExpireStale prunes both stale lastSample entries and expired LastNotifiedAt entries.
	later := baseNow.Add(cacheMissAuditStaleAge + 3*time.Hour)
	a.ExpireStale(cacheMissAuditStaleAge, later)

	a.mu.Lock()
	remainingSamples := len(a.lastSample)
	_, oldNotifStillPresent := a.state.LastNotifiedAt["cas_old_notif"]
	a.mu.Unlock()
	if remainingSamples != 0 {
		t.Fatalf("expected ExpireStale to clear stale lastSample entries, remaining=%d", remainingSamples)
	}
	if oldNotifStillPresent {
		t.Fatal("expected ExpireStale to prune expired LastNotifiedAt entry")
	}

	if err := a.flushSnapshot(true); err != nil {
		t.Fatalf("flushSnapshot(true): %v", err)
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{statePath, reportPath} {
			fi, err := os.Stat(p)
			if err != nil {
				t.Fatalf("Stat(%s): %v", p, err)
			}
			if fi.Mode().Perm() != 0600 {
				t.Fatalf("%s mode = %o, want 0600", p, fi.Mode().Perm())
			}
		}
	}
}
