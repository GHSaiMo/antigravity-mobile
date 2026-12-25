package pushrelay

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func generateTestP8Key(t *testing.T) (*ecdsa.PrivateKey, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate P-256 key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal PKCS8 EC key: %v", err)
	}
	pemStr := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	return key, pemStr
}

func generateTestServiceAccount(t *testing.T, tokenURL string) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal PKCS8 RSA key: %v", err)
	}
	pemStr := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	sa := map[string]string{
		"type":         "service_account",
		"project_id":   "multigravity-test-proj",
		"client_email": "fcm-relay@multigravity-test-proj.iam.gserviceaccount.com",
		"private_key":  pemStr,
		"token_uri":    tokenURL,
	}
	b, _ := json.Marshal(sa)
	return key, string(b)
}

func sampleHexToken(seed string) string {
	return strings.Repeat(seed, (64+len(seed)-1)/len(seed))[:64]
}

func verifyES256JWT(t *testing.T, token string, pub *ecdsa.PublicKey) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT parts, got %d", len(parts))
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode ES256 sig: %v", err)
	}
	if len(sig) != 64 {
		t.Fatalf("expected 64-byte IEEE P1363 ES256 sig, got %d", len(sig))
	}
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(pub, digest[:], r, s) {
		t.Fatalf("ES256 JWT signature verification failed")
	}
}

func verifyRS256JWT(t *testing.T, token string, pub *rsa.PublicKey) {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT parts, got %d", len(parts))
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode RS256 sig: %v", err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig); err != nil {
		t.Fatalf("RS256 JWT signature verification failed: %v", err)
	}
}

func TestServer_HealthzAndAuth(t *testing.T) {
	_, p8PEM := generateTestP8Key(t)
	_, saJSON := generateTestServiceAccount(t, "https://oauth2.googleapis.com/token")

	srv, err := NewServer(Config{
		NodeName:  "usw1",
		AuthToken: "super-secret-relay-token",
		APNs: APNsConfig{
			PrivateKeyPEM: p8PEM,
			KeyID:         "KEY1234567",
			TeamID:        "TEAM123456",
			BundleID:      "com.ghsaimo.antigravity",
		},
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON,
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// GET /healthz does not require auth and reports both APNs + FCM configured
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", rec.Code)
	}
	var hz map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &hz); err != nil {
		t.Fatalf("decode healthz: %v", err)
	}
	if hz["status"] != "ok" || hz["configured"] != true || hz["apns_configured"] != true || hz["fcm_configured"] != true || hz["node"] != "usw1" {
		t.Fatalf("unexpected healthz payload: %+v", hz)
	}

	// POST without Bearer auth -> 401
	rec401 := httptest.NewRecorder()
	srv.ServeHTTP(rec401, httptest.NewRequest(http.MethodPost, "/v1/push/alert", strings.NewReader(`{}`)))
	if rec401.Code != http.StatusUnauthorized {
		t.Fatalf("missing auth status = %d, want 401", rec401.Code)
	}

	// POST with wrong Bearer auth -> 401
	reqWrong := httptest.NewRequest(http.MethodPost, "/v1/push/alert", strings.NewReader(`{}`))
	reqWrong.Header.Set("Authorization", "Bearer wrong-token")
	recWrong := httptest.NewRecorder()
	srv.ServeHTTP(recWrong, reqWrong)
	if recWrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong auth status = %d, want 401", recWrong.Code)
	}
}

func TestServer_APNsAlertBackgroundLiveActivityAndCoalescing(t *testing.T) {
	ecKey, p8PEM := generateTestP8Key(t)

	var (
		mu       sync.Mutex
		requests []struct {
			Path    string
			Headers http.Header
			Body    map[string]any
		}
		nextStatus int
		nextBody   string
	)
	nextStatus = http.StatusOK

	mockAPNs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "bearer ") {
			http.Error(w, `{"reason":"MissingProviderToken"}`, http.StatusForbidden)
			return
		}
		verifyES256JWT(t, strings.TrimPrefix(auth, "bearer "), &ecKey.PublicKey)

		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		requests = append(requests, struct {
			Path    string
			Headers http.Header
			Body    map[string]any
		}{Path: r.URL.Path, Headers: r.Header.Clone(), Body: body})
		st := nextStatus
		bd := nextBody
		mu.Unlock()

		w.Header().Set("apns-id", "apns-id-1")
		w.WriteHeader(st)
		_, _ = w.Write([]byte(bd))
	}))
	defer mockAPNs.Close()

	fakeNow := time.Unix(1_800_000_000, 0)
	srv, err := NewServer(Config{
		NowFunc: func() time.Time { return fakeNow },
		APNs: APNsConfig{
			PrivateKeyPEM:  p8PEM,
			KeyID:          "KEY1234567",
			TeamID:         "TEAM123456",
			BundleID:       "com.ghsaimo.antigravity",
			ProdBaseURL:    mockAPNs.URL,
			SandboxBaseURL: mockAPNs.URL,
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	post := func(path string, payload any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req.RemoteAddr = "127.0.0.1:40000"
		req.Header.Set("CF-Connecting-IP", "198.51.100.20")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	tok := sampleHexToken("ab12")

	// 1. Disallowed URL scheme rejected with 400
	recBadURL := post("/v1/push/alert", map[string]any{
		"device_token": tok,
		"title":        "Alert",
		"body":         "Body",
		"url":          "https://evil.example.com/phish",
	})
	if recBadURL.Code != http.StatusBadRequest {
		t.Fatalf("evil url status = %d, want 400", recBadURL.Code)
	}

	// 2. Valid Alert with multigravity:// deep link succeeds
	recAlert := post("/v1/push/alert", map[string]any{
		"device_token":       tok,
		"env":                "production",
		"title":              "Approval Needed",
		"body":               "Run go test",
		"interruption_level": "time-sensitive",
		"collapse_id":        "cascade-c1",
		"cascade_id":         "c1",
		"gateway_id":         "gw_abcd1234",
		"url":                "multigravity://cascade/c1?action=review",
	})
	if recAlert.Code != http.StatusOK {
		t.Fatalf("alert status = %d, body=%s", recAlert.Code, recAlert.Body.String())
	}

	// 3. Routine Live Activity update -> forwarded, then <45s -> coalesced_interval, then >45s identical -> coalesced_unchanged
	laTok := sampleHexToken("cd34")
	r1 := post("/v1/push/live-activity", map[string]any{
		"push_token":    laTok,
		"event":         "update",
		"priority":      5,
		"collapse_id":   "la-c1",
		"content_state": map[string]any{"status": "RUNNING", "stepCount": 2, "lastUpdated": 100},
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("la r1 status = %d, body=%s", r1.Code, r1.Body.String())
	}
	fakeNow = fakeNow.Add(30 * time.Second)
	r2 := post("/v1/push/live-activity", map[string]any{
		"push_token":    laTok,
		"event":         "update",
		"priority":      5,
		"content_state": map[string]any{"status": "RUNNING", "stepCount": 3, "lastUpdated": 130},
	})
	var j2 map[string]any
	_ = json.Unmarshal(r2.Body.Bytes(), &j2)
	if j2["throttled"] != true || j2["reason"] != "coalesced_interval" {
		t.Fatalf("expected coalesced_interval, got %+v", j2)
	}
	fakeNow = fakeNow.Add(60 * time.Second)
	r3 := post("/v1/push/live-activity", map[string]any{
		"push_token":    laTok,
		"event":         "update",
		"priority":      5,
		"content_state": map[string]any{"status": "RUNNING", "stepCount": 2, "lastUpdated": 190},
	})
	var j3 map[string]any
	_ = json.Unmarshal(r3.Body.Bytes(), &j3)
	if j3["throttled"] != true || j3["reason"] != "coalesced_unchanged" {
		t.Fatalf("expected coalesced_unchanged, got %+v", j3)
	}

	// 4. Silent background dedup within 2s
	bg1 := post("/v1/push/background", map[string]any{
		"device_token": tok,
		"action":       "dismiss_approval",
		"cascade_id":   "c1",
		"collapse_id":  "dismiss-c1",
	})
	if bg1.Code != http.StatusOK {
		t.Fatalf("bg1 status = %d, body=%s", bg1.Code, bg1.Body.String())
	}
	bg2 := post("/v1/push/background", map[string]any{
		"device_token": tok,
		"action":       "dismiss_approval",
		"cascade_id":   "c1",
		"collapse_id":  "dismiss-c1",
	})
	var bg2JSON map[string]any
	_ = json.Unmarshal(bg2.Body.Bytes(), &bg2JSON)
	if bg2JSON["throttled"] != true || bg2JSON["reason"] != "coalesced_background" {
		t.Fatalf("expected coalesced_background, got %+v", bg2JSON)
	}

	// 5. Upstream 410 Unregistered maps unregistered=true
	mu.Lock()
	nextStatus = http.StatusGone
	nextBody = `{"reason":"Unregistered"}`
	mu.Unlock()
	recGone := post("/v1/push/alert", map[string]any{
		"device_token": sampleHexToken("dead"),
		"title":        "Gone",
		"body":         "Device uninstalled",
	})
	if recGone.Code != http.StatusGone {
		t.Fatalf("410 status = %d, want 410", recGone.Code)
	}
	var goneResp map[string]any
	_ = json.Unmarshal(recGone.Body.Bytes(), &goneResp)
	if goneResp["unregistered"] != true || goneResp["reason"] != "Unregistered" || goneResp["source"] != "apns" {
		t.Fatalf("unexpected 410 response: %+v", goneResp)
	}

	// Verify total upstream APNs calls: 1 alert + 1 LA + 1 bg + 1 gone = 4
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 4 {
		t.Fatalf("expected 4 upstream APNs calls, got %d", len(requests))
	}
	if requests[0].Headers.Get("apns-topic") != "com.ghsaimo.antigravity" {
		t.Errorf("alert apns-topic = %q", requests[0].Headers.Get("apns-topic"))
	}
	if requests[1].Headers.Get("apns-topic") != "com.ghsaimo.antigravity.push-type.liveactivity" {
		t.Errorf("la apns-topic = %q", requests[1].Headers.Get("apns-topic"))
	}
}

func TestServer_FCMv1DataOnlyOAuthCaching401RefreshAndUnregistered(t *testing.T) {
	var (
		oauthCalls  atomic.Int32
		fcmCalls    atomic.Int32
		failNext401 atomic.Bool
		returnUnreg atomic.Bool
		mu          sync.Mutex
		lastFCMReq  map[string]any
		lastAuth    string
	)

	var saPub *rsa.PublicKey
	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := oauthCalls.Add(1)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			http.Error(w, "bad grant_type", http.StatusBadRequest)
			return
		}
		verifyRS256JWT(t, r.Form.Get("assertion"), saPub)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "ya29.test-token-" + string(rune('0'+n)),
			"expires_in":   3600,
			"token_type":   "Bearer",
		})
	}))
	defer oauthSrv.Close()

	rsaKey, saJSON := generateTestServiceAccount(t, oauthSrv.URL)
	saPub = &rsaKey.PublicKey

	fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fcmCalls.Add(1)
		if r.URL.Path != "/v1/projects/multigravity-test-proj/messages:send" {
			http.Error(w, "wrong path: "+r.URL.Path, http.StatusNotFound)
			return
		}
		if failNext401.Swap(false) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":401,"message":"Invalid OAuth token","status":"UNAUTHENTICATED"}}`))
			return
		}
		if returnUnreg.Swap(false) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"Requested entity was not found.","status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`))
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		lastFCMReq = body
		lastAuth = r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/multigravity-test-proj/messages/0:1700000"}`))
	}))
	defer fcmSrv.Close()

	fakeNow := time.Unix(1_800_000_000, 0)
	srv, err := NewServer(Config{
		NowFunc: func() time.Time { return fakeNow },
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON,
			TokenURL:           oauthSrv.URL,
			APIBaseURL:         fcmSrv.URL,
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	postFCM := func(payload any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, "/v1/push/fcm", bytes.NewReader(b))
		req.RemoteAddr = "127.0.0.1:41000"
		req.Header.Set("CF-Connecting-IP", "198.51.100.30")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	fcmToken := "fcm_token_example_1234567890:APA91bF_valid_registration_token"

	// 1. Valid alert push -> strictly Data-only (no notification block), OAuth minted once
	r1 := postFCM(map[string]any{
		"device_token": fcmToken,
		"priority":     "high",
		"ttl_sec":      3600,
		"collapse_key": "cascade-c1",
		"data": map[string]string{
			"title":             "Approval Required",
			"body":              "Run npm test",
			"category":          "antigravity_action",
			"cascadeId":         "c1",
			"deeplink":          "antigravity://cascade/c1?action=review&step=4",
			"url":               "antigravity://cascade/c1?action=review&step=4",
			"expectedStepIndex": "4",
		},
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("fcm r1 status = %d, body=%s", r1.Code, r1.Body.String())
	}
	mu.Lock()
	msg, _ := lastFCMReq["message"].(map[string]any)
	if msg["notification"] != nil {
		mu.Unlock()
		t.Fatalf("FCM v1 payload MUST be Data-only (notification == nil), got %+v", msg["notification"])
	}
	androidCfg, _ := msg["android"].(map[string]any)
	if androidCfg["priority"] != "HIGH" || androidCfg["ttl"] != "3600s" || androidCfg["collapse_key"] != "cascade-c1" {
		mu.Unlock()
		t.Fatalf("unexpected android config: %+v", androidCfg)
	}
	if lastAuth != "Bearer ya29.test-token-1" {
		mu.Unlock()
		t.Fatalf("unexpected auth header: %q", lastAuth)
	}
	mu.Unlock()
	if oauthCalls.Load() != 1 {
		t.Fatalf("expected 1 oauth call, got %d", oauthCalls.Load())
	}

	// 2. Second push within 50m reuses cached OAuth token
	fakeNow = fakeNow.Add(10 * time.Minute)
	r2 := postFCM(map[string]any{
		"device_token": fcmToken,
		"priority":     "normal",
		"data": map[string]string{
			"title": "Done",
			"body":  "Finished",
		},
	})
	if r2.Code != http.StatusOK {
		t.Fatalf("fcm r2 status = %d", r2.Code)
	}
	if oauthCalls.Load() != 1 {
		t.Fatalf("expected cached oauth token (still 1 call), got %d", oauthCalls.Load())
	}

	// 3. HTTP 401 from FCM forces OAuth token refresh and retries cleanly
	failNext401.Store(true)
	r3 := postFCM(map[string]any{
		"device_token": fcmToken,
		"priority":     "high",
		"data": map[string]string{
			"title": "Retry After 401",
			"body":  "OK",
		},
	})
	if r3.Code != http.StatusOK {
		t.Fatalf("fcm 401 refresh status = %d, body=%s", r3.Code, r3.Body.String())
	}
	if oauthCalls.Load() != 2 {
		t.Fatalf("expected 2 oauth calls after 401 refresh, got %d", oauthCalls.Load())
	}
	mu.Lock()
	gotAuth := lastAuth
	mu.Unlock()
	if gotAuth != "Bearer ya29.test-token-2" {
		t.Fatalf("expected refreshed token Bearer ya29.test-token-2, got %q", gotAuth)
	}

	// 4. Upstream UNREGISTERED 404 maps unregistered=true + source=fcm
	returnUnreg.Store(true)
	r4 := postFCM(map[string]any{
		"device_token": fcmToken,
		"priority":     "high",
		"data": map[string]string{
			"title": "Stale",
			"body":  "Token",
		},
	})
	if r4.Code != http.StatusNotFound {
		t.Fatalf("unregistered status = %d, want 404", r4.Code)
	}
	var unregResp map[string]any
	_ = json.Unmarshal(r4.Body.Bytes(), &unregResp)
	if unregResp["unregistered"] != true || unregResp["reason"] != "UNREGISTERED" || unregResp["source"] != "fcm" {
		t.Fatalf("unexpected unregistered response: %+v", unregResp)
	}

	// 5. Reserved FCM data keys and disallowed deeplink schemes are rejected with 400
	rBadKey := postFCM(map[string]any{
		"device_token": fcmToken,
		"data": map[string]string{
			"title":       "Bad",
			"google.test": "nope",
		},
	})
	if rBadKey.Code != http.StatusBadRequest {
		t.Fatalf("reserved key status = %d, want 400", rBadKey.Code)
	}
	rBadLink := postFCM(map[string]any{
		"device_token": fcmToken,
		"data": map[string]string{
			"title":    "Bad",
			"deeplink": "javascript:alert(1)",
		},
	})
	if rBadLink.Code != http.StatusBadRequest {
		t.Fatalf("bad deeplink status = %d, want 400", rBadLink.Code)
	}

	// 6. Silent dismiss_approval dedup within 2s
	fcmCallsBefore := fcmCalls.Load()
	rs1 := postFCM(map[string]any{
		"device_token": fcmToken,
		"silent":       true,
		"collapse_key": "dismiss-c1",
		"data": map[string]string{
			"action":    "dismiss_approval",
			"cascadeId": "c1",
			"silent":    "true",
		},
	})
	if rs1.Code != http.StatusOK {
		t.Fatalf("silent 1 status = %d, body=%s", rs1.Code, rs1.Body.String())
	}
	rs2 := postFCM(map[string]any{
		"device_token": fcmToken,
		"silent":       true,
		"collapse_key": "dismiss-c1",
		"data": map[string]string{
			"action":    "dismiss_approval",
			"cascadeId": "c1",
			"silent":    "true",
		},
	})
	var rs2JSON map[string]any
	_ = json.Unmarshal(rs2.Body.Bytes(), &rs2JSON)
	if rs2JSON["throttled"] != true || rs2JSON["reason"] != "coalesced_background" {
		t.Fatalf("expected silent coalesced_background, got %+v", rs2JSON)
	}
	if fcmCalls.Load() != fcmCallsBefore+1 {
		t.Fatalf("expected only 1 upstream silent FCM call, got %d", fcmCalls.Load()-fcmCallsBefore)
	}
}

func TestServer_PeriodicPushStatsSummary(t *testing.T) {
	_, p8PEM := generateTestP8Key(t)

	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(15 * time.Millisecond)
		if strings.Contains(r.URL.Path, "deadbeef") {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"reason":"InternalServerError"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer apnsSrv.Close()

	oauthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "ya29.stats-token",
			"expires_in":   3600,
			"token_type":   "Bearer",
		})
	}))
	defer oauthSrv.Close()

	_, saJSON := generateTestServiceAccount(t, oauthSrv.URL)
	fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(25 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"projects/multigravity-test-proj/messages/0:1"}`))
	}))
	defer fcmSrv.Close()

	var (
		logMu  sync.Mutex
		logBuf bytes.Buffer
	)
	lockedWriter := &lockedBufferWriter{mu: &logMu, buf: &logBuf}
	logger := slog.New(slog.NewTextHandler(lockedWriter, &slog.HandlerOptions{Level: slog.LevelInfo}))

	srv, err := NewServer(Config{
		NodeName: "usw1",
		Logger:   logger,
		APNs: APNsConfig{
			PrivateKeyPEM:  p8PEM,
			KeyID:          "KEY1234567",
			TeamID:         "TEAM123456",
			BundleID:       "com.ghsaimo.antigravity",
			ProdBaseURL:    apnsSrv.URL,
			SandboxBaseURL: apnsSrv.URL,
		},
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON,
			TokenURL:           oauthSrv.URL,
			APIBaseURL:         fcmSrv.URL,
		},
		StatsInterval: 40 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	post := func(path string, payload any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req.RemoteAddr = "127.0.0.1:42000"
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	// Non-push endpoints must NOT inflate push counters
	healthRec := httptest.NewRecorder()
	srv.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	scanRec := httptest.NewRecorder()
	srv.ServeHTTP(scanRec, httptest.NewRequest(http.MethodPost, "/.env", bytes.NewReader([]byte(`{}`))))

	// 1) APNs alert 200
	if r := post("/v1/push/alert", map[string]any{
		"device_token": sampleHexToken("aa11"),
		"title":        "Done",
		"body":         "OK",
	}); r.Code != http.StatusOK {
		t.Fatalf("alert status = %d", r.Code)
	}
	// 2) APNs alert 500
	if r := post("/v1/push/alert", map[string]any{
		"device_token": sampleHexToken("deadbeef"),
		"title":        "Err",
		"body":         "500",
	}); r.Code != http.StatusInternalServerError {
		t.Fatalf("alert 500 status = %d", r.Code)
	}
	// 3) APNs alert 400 (invalid token)
	if r := post("/v1/push/alert", map[string]any{"device_token": "bad"}); r.Code != http.StatusBadRequest {
		t.Fatalf("alert 400 status = %d", r.Code)
	}
	// 4) APNs background 200 + coalesced 200
	bgTok := sampleHexToken("bb22")
	_ = post("/v1/push/background", map[string]any{"device_token": bgTok, "action": "dismiss_approval", "cascade_id": "c1"})
	_ = post("/v1/push/background", map[string]any{"device_token": bgTok, "action": "dismiss_approval", "cascade_id": "c1"})
	// 5) APNs live-activity 200
	if r := post("/v1/push/live-activity", map[string]any{
		"push_token":    sampleHexToken("cc33"),
		"event":         "update",
		"priority":      10,
		"content_state": map[string]any{"status": "RUNNING"},
	}); r.Code != http.StatusOK {
		t.Fatalf("la status = %d", r.Code)
	}
	// 6) FCM 200
	if r := post("/v1/push/fcm", map[string]any{
		"device_token": "fcm_stats_token_1234567890_abcdef",
		"data":         map[string]string{"title": "FCM", "body": "Hi"},
	}); r.Code != http.StatusOK {
		t.Fatalf("fcm status = %d", r.Code)
	}

	// Wait for at least one periodic tick, then close cleanly.
	time.Sleep(70 * time.Millisecond)
	srv.Close()
	// Idempotent second Close must not panic.
	srv.Close()

	logMu.Lock()
	logged := logBuf.String()
	logMu.Unlock()

	if !strings.Contains(logged, `msg="push relay stats"`) || !strings.Contains(logged, "node=usw1") {
		t.Fatalf("expected periodic push relay stats log, got:\n%s", logged)
	}
	if !strings.Contains(logged, "uptime_total=7") {
		t.Fatalf("expected uptime_total=7 in stats log, got:\n%s", logged)
	}

	// Deterministic window accounting check via FlushStats on a fresh non-ticker server.
	logMu.Lock()
	logBuf.Reset()
	logMu.Unlock()
	srv2, err := NewServer(Config{
		NodeName: "use2",
		Logger:   logger,
		APNs: APNsConfig{
			PrivateKeyPEM:  p8PEM,
			KeyID:          "KEY1234567",
			TeamID:         "TEAM123456",
			BundleID:       "com.ghsaimo.antigravity",
			ProdBaseURL:    apnsSrv.URL,
			SandboxBaseURL: apnsSrv.URL,
		},
		FCM: FCMConfig{
			ServiceAccountJSON: saJSON,
			TokenURL:           oauthSrv.URL,
			APIBaseURL:         fcmSrv.URL,
		},
	})
	if err != nil {
		t.Fatalf("NewServer srv2: %v", err)
	}
	post2 := func(path string, payload any) {
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req.RemoteAddr = "127.0.0.1:43000"
		srv2.ServeHTTP(httptest.NewRecorder(), req)
	}
	post2("/v1/push/alert", map[string]any{"device_token": sampleHexToken("aa11"), "title": "A", "body": "B"})
	post2("/v1/push/alert", map[string]any{"device_token": sampleHexToken("deadbeef"), "title": "E", "body": "F"})
	post2("/v1/push/alert", map[string]any{"device_token": "bad"})
	post2("/v1/push/background", map[string]any{"device_token": bgTok, "action": "dismiss_approval", "cascade_id": "c9"})
	post2("/v1/push/background", map[string]any{"device_token": bgTok, "action": "dismiss_approval", "cascade_id": "c9"})
	post2("/v1/push/live-activity", map[string]any{
		"push_token":    sampleHexToken("cc44"),
		"event":         "update",
		"priority":      10,
		"content_state": map[string]any{"status": "RUNNING"},
	})
	post2("/v1/push/fcm", map[string]any{
		"device_token": "fcm_stats_token_1234567890_xyz",
		"data":         map[string]string{"title": "FCM", "body": "Hi"},
	})

	snap := srv2.FlushStats(false, "manual")
	if snap.Total != 7 || snap.APNsAlert != 3 || snap.APNsBackground != 2 || snap.APNsLiveAct != 1 || snap.FCM != 1 {
		t.Fatalf("unexpected route counts: %+v", snap)
	}
	if snap.OK2xx != 4 || snap.Coalesced200 != 1 || snap.Err4xx != 1 || snap.Err4xxLocal != 1 || snap.Err4xxUpstream != 0 || snap.Err5xx != 1 || snap.RateLimited429 != 0 {
		t.Fatalf("unexpected outcome counts: %+v", snap)
	}
	if snap.Err4xxTop != "local:invalid_device_token:1" {
		t.Fatalf("err_4xx_top = %q, want %q", snap.Err4xxTop, "local:invalid_device_token:1")
	}
	logMu.Lock()
	snapLog := logBuf.String()
	logMu.Unlock()
	if !strings.Contains(snapLog, "err_4xx_local=1") || !strings.Contains(snapLog, "err_4xx_upstream=0") || !strings.Contains(snapLog, "err_4xx_top=local:invalid_device_token:1") {
		t.Fatalf("expected 4xx breakdown fields in stats log, got:\n%s", snapLog)
	}
	if snap.APNsUpstream != 4 || snap.FCMUpstream != 1 || snap.APNsAvgMs < 10 || snap.FCMMaxMs < 20 {
		t.Fatalf("unexpected upstream metrics: %+v", snap)
	}
	if snap.UptimeTotalReqs != 7 {
		t.Fatalf("uptime_total = %d, want 7", snap.UptimeTotalReqs)
	}

	// Verify malformed token responses mark unregistered=true so legacy gateways evict corrupted tokens immediately.
	badTokRec := httptest.NewRecorder()
	badTokReq := httptest.NewRequest(http.MethodPost, "/v1/push/live-activity", bytes.NewReader([]byte(`{"push_token":"not-hex","event":"end","content_state":{"status":"COMPLETED"}}`)))
	badTokReq.RemoteAddr = "127.0.0.1:43001"
	srv2.ServeHTTP(badTokRec, badTokReq)
	if badTokRec.Code != http.StatusBadRequest {
		t.Fatalf("bad push_token status = %d, want 400", badTokRec.Code)
	}
	var badTokBody map[string]any
	if err := json.Unmarshal(badTokRec.Body.Bytes(), &badTokBody); err != nil {
		t.Fatalf("unmarshal bad push_token response: %v", err)
	}
	if badTokBody["unregistered"] != true || badTokBody["reason"] != "BadDeviceToken" {
		t.Fatalf("expected unregistered=true reason=BadDeviceToken on invalid push_token, got %+v", badTokBody)
	}

	// Flush the badTokRec window and ensure subsequent immediate flush is empty while preserving uptime_total.
	_ = srv2.FlushStats(false, "drain")
	snap2 := srv2.FlushStats(true, "shutdown")
	if snap2.Total != 0 || snap2.UptimeTotalReqs != 8 {
		t.Fatalf("expected reset window and preserved uptime_total=8, got %+v", snap2)
	}
}

type lockedBufferWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w *lockedBufferWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func TestServerClose_ClosesOwnedTransportIdleConnections(t *testing.T) {
	srv, err := NewServer(Config{})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if srv.ownedTransport == nil {
		t.Fatal("expected NewServer with nil HTTPClient to own its http.Transport")
	}
	// Close must be safe and idempotent.
	srv.Close()
	srv.Close()

	// Caller-provided HTTPClient must NOT be claimed as ownedTransport.
	srvExternal, err := NewServer(Config{HTTPClient: &http.Client{}})
	if err != nil {
		t.Fatalf("NewServer(external client): %v", err)
	}
	if srvExternal.ownedTransport != nil {
		t.Fatal("expected caller-supplied HTTPClient not to be tracked as ownedTransport")
	}
	srvExternal.Close()
}
