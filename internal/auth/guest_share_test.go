package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
)

func TestGuestShareStore_LifecycleTTLGraceRenewAndCaps(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	st := NewGuestShareStore()
	defer st.Close()

	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return now })

	var expiredEvents, revokedEvents int
	st.SetCallbacks(
		func(*GuestShare) { expiredEvents++ },
		func(*GuestShare) { revokedEvents++ },
		nil,
	)

	// 1. TTL clamped to 6h default hard cap
	sh, tok, keyB64, replaced, err := st.Create(CreateGuestShareParams{
		CascadeID:                "cas-1",
		FromStepIndex:            4,
		FromTurnNumber:           2,
		TTL:                      10 * time.Hour,
		OriginalPermissionPreset: "auto",
		PermissionMode:           "strict",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if replaced != nil {
		t.Fatalf("expected nil replaced")
	}
	if !strings.HasPrefix(tok, GuestTokenPrefix) || len(keyB64) < 40 {
		t.Fatalf("unexpected guest credentials: tok=%q keyLen=%d", tok, len(keyB64))
	}
	if sh.TTLSeconds != int(GuestShareMaxTTL.Seconds()) {
		t.Fatalf("expected TTL clamped to %ds, got %d", int(GuestShareMaxTTL.Seconds()), sh.TTLSeconds)
	}

	// 2. Single active share per cascade preserves original pre-share permission preset
	sh2, tok2, _, replaced2, err := st.Create(CreateGuestShareParams{
		CascadeID:                "cas-1",
		FromStepIndex:            6,
		FromTurnNumber:           3,
		TTL:                      30 * time.Minute,
		OriginalPermissionPreset: "strict",
		PermissionMode:           "strict",
	})
	if err != nil || replaced2 == nil || replaced2.ShareID != sh.ShareID {
		t.Fatalf("expected replacement of prior share, got replaced=%v err=%v", replaced2, err)
	}
	if sh2.OriginalPermissionPreset != "auto" {
		t.Fatalf("expected preserved original permission preset 'auto', got %q", sh2.OriginalPermissionPreset)
	}
	if got, reason := st.ValidateGuestToken(tok); got != nil || reason != "invalid" {
		t.Fatalf("old token should be invalidated after replacement, got=%v reason=%q", got, reason)
	}

	// 3. Message caps & rate limit (10/min) + length cap (4000)
	if err := st.CheckAndRecordGuestMessage(sh2.ShareID, GuestShareMaxMsgChars+1); err != ErrGuestShareMsgTooLong {
		t.Fatalf("expected ErrGuestShareMsgTooLong, got %v", err)
	}
	for i := 0; i < GuestShareRatePerMin; i++ {
		if err := st.CheckAndRecordGuestMessage(sh2.ShareID, 20); err != nil {
			t.Fatalf("msg %d failed unexpectedly: %v", i, err)
		}
	}
	if err := st.CheckAndRecordGuestMessage(sh2.ShareID, 20); err != ErrGuestShareRateLimited {
		t.Fatalf("expected ErrGuestShareRateLimited, got %v", err)
	}

	// 4. Read-only blocks messages
	if _, err := st.SetMode(sh2.ShareID, GuestShareModeReadOnly); err != nil {
		t.Fatalf("SetMode readonly failed: %v", err)
	}
	now = now.Add(2 * time.Minute)
	if err := st.CheckAndRecordGuestMessage(sh2.ShareID, 10); err != ErrGuestShareReadOnly {
		t.Fatalf("expected ErrGuestShareReadOnly, got %v", err)
	}

	// 5. Concurrent connection cap (5)
	if _, err := st.SetMode(sh2.ShareID, GuestShareModeCollaborate); err != nil {
		t.Fatalf("SetMode collaborate failed: %v", err)
	}
	var releases []func()
	for i := 0; i < GuestShareMaxConns; i++ {
		rel, err := st.AcquireConn(sh2.ShareID)
		if err != nil {
			t.Fatalf("AcquireConn %d failed: %v", i, err)
		}
		releases = append(releases, rel)
	}
	if _, err := st.AcquireConn(sh2.ShareID); err != ErrGuestShareTooManyConns {
		t.Fatalf("expected ErrGuestShareTooManyConns, got %v", err)
	}
	for _, rel := range releases {
		rel()
	}

	// 6. Expiry transitions to grace pause: token reports share_expired, E2EE key stays alive during 12h grace
	st.SetPermissionModeForCascade("cas-1", "auto")
	now = now.Add(35 * time.Minute)
	st.Sweep(now)
	if expiredEvents != 1 {
		t.Fatalf("expected 1 expired callback, got %d", expiredEvents)
	}
	gotExp, reason := st.ValidateGuestToken(tok2)
	if gotExp == nil || reason != "share_expired" || gotExp.Status != GuestShareStatusExpired {
		t.Fatalf("expected expired share in grace window, got=%+v reason=%q", gotExp, reason)
	}
	if _, ok := st.GetGuestE2EEKey(sh2.GuestDeviceID); !ok {
		t.Fatalf("expected E2EE key available during 12h grace pause so /gateway/guest/state stays encrypted")
	}

	// 7. Renew within grace reactivates same share, resets turns, falls PermissionMode back to strict (B1)
	renewed, err := st.Renew(sh2.ShareID, 2*time.Hour)
	if err != nil {
		t.Fatalf("Renew failed: %v", err)
	}
	if renewed.Status != GuestShareStatusActive || renewed.PermissionMode != "strict" || renewed.GuestTurnCount != 0 {
		t.Fatalf("unexpected renewed state: %+v", renewed)
	}

	// 8. Past 2h + 12h grace -> completely purged & E2EE key wiped
	now = now.Add(15 * time.Hour)
	st.Sweep(now)
	if revokedEvents != 1 {
		t.Fatalf("expected 1 purged/revoked callback after grace expiry, got %d", revokedEvents)
	}
	if _, ok := st.GetGuestE2EEKey(sh2.GuestDeviceID); ok {
		t.Fatalf("expected E2EE key purged after grace period")
	}
}

func TestAuthMiddleware_GuestScopeIsolationAndExpiredState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	store, err := NewAuthStore(filepath.Join(dir, "auth_store.json"))
	if err != nil {
		t.Fatalf("NewAuthStore failed: %v", err)
	}
	defer store.Close()

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	store.GuestShares().SetClock(func() time.Time { return now })

	sh, guestTok, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID:     "cas-allowed",
		FromStepIndex: 2,
		TTL:           30 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create guest share failed: %v", err)
	}

	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gs, ok := GuestShareFromContext(r.Context())
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":       true,
			"is_guest": ok,
			"share_id": func() string { if gs != nil { return gs.ShareID }; return "" }(),
		})
	})

	handler := AuthMiddlewareWithPolicy(store, inner, AuthPolicy{TrustLAN: true})

	call := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, nil)
		req.RemoteAddr = "127.0.0.1:54321" // Even from loopback, guest token MUST NOT escalate to admin-local!
		req.Header.Set("Authorization", "Bearer "+guestTok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Allowed routes for active collaborate guest
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/gateway/guest/state"},
		{http.MethodPost, "/gateway/guest/message"},
		{http.MethodGet, "/gateway/cascade/stream?cascadeId=cas-allowed"},
		{http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-allowed"},
		{http.MethodPost, "/gateway/cascade/interaction"},
	} {
		rec := call(tc.method, tc.path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s expected 200, got %d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["is_guest"] != true || body["share_id"] != sh.ShareID {
			t.Fatalf("%s %s did not preserve guest context: %+v", tc.method, tc.path, body)
		}
	}

	// Forbidden routes (wrong cascadeId or host-only endpoints)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/gateway/cascade/stream?cascadeId=cas-other"},
		{http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-other"},
		{http.MethodGet, "/api/v1/shares"},
		{http.MethodPost, "/api/v1/shares"},
		{http.MethodGet, "/api/v1/files/raw?path=/etc/passwd"},
		{http.MethodPost, "/gateway/permissions"},
		{http.MethodGet, "/gateway/events"},
		{http.MethodPost, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage"},
	} {
		rec := call(tc.method, tc.path)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s expected 403 for guest token, got %d body=%s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Switching to readonly immediately blocks POST /gateway/guest/message and POST /gateway/cascade/interaction
	_, _ = store.GuestShares().SetMode(sh.ShareID, GuestShareModeReadOnly)
	if rec := call(http.MethodPost, "/gateway/guest/message"); rec.Code != http.StatusForbidden {
		t.Fatalf("readonly guest message expected 403, got %d", rec.Code)
	}
	if rec := call(http.MethodPost, "/gateway/cascade/interaction"); rec.Code != http.StatusForbidden {
		t.Fatalf("readonly guest interaction expected 403, got %d", rec.Code)
	}

	// Expiring returns 410 share_expired on stream/steps/message, while GET /gateway/guest/state returns 200
	now = now.Add(31 * time.Minute)
	if rec := call(http.MethodGet, "/gateway/cascade/steps?cascadeId=cas-allowed"); rec.Code != http.StatusGone {
		t.Fatalf("expired guest steps expected 410, got %d", rec.Code)
	}
	if rec := call(http.MethodGet, "/gateway/guest/state"); rec.Code != http.StatusOK {
		t.Fatalf("expired guest state expected 200 during grace window, got %d", rec.Code)
	}

	// Static /share shell is whitelisted for GET/HEAD without auth
	reqShare := httptest.NewRequest(http.MethodGet, "http://example.com/share", nil)
	if !IsWhitelistedRequest(reqShare) {
		t.Fatalf("expected GET /share to be whitelisted static shell")
	}
	reqSharePost := httptest.NewRequest(http.MethodPost, "http://example.com/share", nil)
	if IsWhitelistedRequest(reqSharePost) {
		t.Fatalf("expected POST /share to NOT be whitelisted")
	}
}

func TestAuthHandler_ShareBaseURLForRequest(t *testing.T) {
	t.Setenv("MULTIGRAVITY_ALLOWED_ORIGINS", "")
	t.Setenv("ALLOWED_ORIGINS", "")
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	defer store.Close()

	h := NewAuthHandler(store, NewPairingManager(), "192.168.1.10", 58900, false)
	h.SetEndpoints("192.168.1.10", "my.example.com")
	h.SetCloudEndpoint("https://r-demo.tw2.multigravity.app", "relay_v1")

	// 1. Explicit MGY_SHARE_BASE_URL wins unconditionally (normalized origin).
	reqRelay := httptest.NewRequest(http.MethodPost, "http://r-demo.tw2.multigravity.app/api/v1/shares", nil)
	reqRelay.Host = "r-demo.tw2.multigravity.app"
	if got := h.ShareBaseURLForRequest(reqRelay, "https://share.example.com:8443/path#frag"); got != "https://share.example.com:8443" {
		t.Fatalf("explicit share base URL failed, got %q", got)
	}

	// 2. Host matching configured DDNS_HOST uses canonical https:// origin even when official relay is active
	// and even if the reverse proxy omitted X-Forwarded-Proto.
	reqDDNS := httptest.NewRequest(http.MethodPost, "http://my.example.com/api/v1/shares", nil)
	reqDDNS.Host = "my.example.com"
	if got := h.ShareBaseURLForRequest(reqDDNS, ""); got != "https://my.example.com" {
		t.Fatalf("matching DDNS_HOST failed, got %q", got)
	}

	// 3. Spoofed Host header is NEVER echoed back (falls through to managed relay URL).
	reqSpoof := httptest.NewRequest(http.MethodPost, "http://evil.attacker.com/api/v1/shares", nil)
	reqSpoof.Host = "evil.attacker.com"
	reqSpoof.Header.Set("X-Forwarded-Proto", "https")
	if got := h.ShareBaseURLForRequest(reqSpoof, ""); got != "https://r-demo.tw2.multigravity.app" {
		t.Fatalf("spoofed Host must fall through to relay URL, got %q", got)
	}

	// 4. Host matching MULTIGRAVITY_ALLOWED_ORIGINS HTTPS origin keeps custom domain.
	t.Setenv("MULTIGRAVITY_ALLOWED_ORIGINS", "https://proxy.example.org")
	reqAllowed := httptest.NewRequest(http.MethodPost, "http://proxy.example.org/api/v1/shares", nil)
	reqAllowed.Host = "proxy.example.org"
	if got := h.ShareBaseURLForRequest(reqAllowed, ""); got != "https://proxy.example.org" {
		t.Fatalf("matching ALLOWED_ORIGINS failed, got %q", got)
	}

	// 5. Dual-track mode: matching custom CF_DOMAIN keeps custom CF URL instead of switching to dual relayCloudURL.
	h.SetCloudEndpoint("https://cf-custom.example.net", "cloudflare")
	h.SetDualTrackRelayURL("https://r-dual.tw2.multigravity.app")
	reqCF := httptest.NewRequest(http.MethodPost, "http://cf-custom.example.net/api/v1/shares", nil)
	reqCF.Host = "cf-custom.example.net"
	if got := h.ShareBaseURLForRequest(reqCF, ""); got != "https://cf-custom.example.net" {
		t.Fatalf("matching dual-track cfURL failed, got %q", got)
	}

	// 6. No tunnel + DDNS_HOST configured: LAN request uses HTTPS DDNS_HOST instead of dead private LAN IP.
	hNoTunnel := NewAuthHandler(store, NewPairingManager(), "192.168.1.10", 58900, false)
	hNoTunnel.SetEndpoints("192.168.1.10", "home.example.com")
	reqLAN := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:58900/api/v1/shares", nil)
	reqLAN.Host = "192.168.1.10:58900"
	if got := hNoTunnel.ShareBaseURLForRequest(reqLAN, ""); got != "https://home.example.com" {
		t.Fatalf("no-tunnel DDNS fallback failed, got %q", got)
	}

	// 7. Native TLS port mismatch must NOT collapse bare host onto wrong port.
	hNativeTLS := NewAuthHandler(store, NewPairingManager(), "192.168.1.10", 58900, false)
	hNativeTLS.SetEndpoints("192.168.1.10", "tls.example.com")
	hNativeTLS.SetNativeTLSPort(58943)
	hNativeTLS.SetCloudEndpoint("https://r-demo.tw2.multigravity.app", "relay_v1")
	reqWrongPort := httptest.NewRequest(http.MethodPost, "http://tls.example.com/api/v1/shares", nil)
	reqWrongPort.Host = "tls.example.com"
	if got := hNativeTLS.ShareBaseURLForRequest(reqWrongPort, ""); got != "https://r-demo.tw2.multigravity.app" {
		t.Fatalf("bare host must not match native TLS port 58943, got %q", got)
	}
	reqRightPort := httptest.NewRequest(http.MethodPost, "http://tls.example.com:58943/api/v1/shares", nil)
	reqRightPort.Host = "tls.example.com:58943"
	if got := hNativeTLS.ShareBaseURLForRequest(reqRightPort, ""); got != "https://tls.example.com:58943" {
		t.Fatalf("matching native TLS port failed, got %q", got)
	}

	// 8. No explicit base, no custom domain, no tunnel -> LAN URL fallback preserved.
	hLANOnly := NewAuthHandler(store, NewPairingManager(), "192.168.1.10", 58900, false)
	hLANOnly.SetEndpoints("192.168.1.10", "")
	if got := hLANOnly.ShareBaseURLForRequest(reqLAN, ""); got != "http://192.168.1.10:58900" {
		t.Fatalf("LAN fallback failed, got %q", got)
	}
}

func TestGuestShare_DefaultTitleEmptyAndExpiredLocalized20Langs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	store, err := NewAuthStore(filepath.Join(dir, "auth_store.json"))
	if err != nil {
		t.Fatalf("NewAuthStore failed: %v", err)
	}
	defer store.Close()

	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	store.GuestShares().SetClock(func() time.Time { return now })

	// 1. Omitted Title stays empty (no hardcoded Chinese fallback); explicit Title is preserved.
	shEmpty, guestTok, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID:      "cas-untitled",
		FromStepIndex:  2,
		FromTurnNumber: 3,
		TTL:            10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create untitled failed: %v", err)
	}
	if shEmpty.Title != "" {
		t.Fatalf("expected empty Title when host omits title, got %q", shEmpty.Title)
	}
	if gvTitle, _ := shEmpty.GuestView()["title"].(string); gvTitle != "" {
		t.Fatalf("expected empty GuestView title, got %q", gvTitle)
	}

	shNamed, _, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID:     "cas-named",
		FromStepIndex: 0,
		Title:         "  Sprint Planning  ",
		TTL:           10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("Create named failed: %v", err)
	}
	if shNamed.Title != "Sprint Planning" {
		t.Fatalf("expected trimmed explicit title, got %q", shNamed.Title)
	}

	// 2. Expired guest requests return 410 + stable share_expired code + localized 20-lang message.
	now = now.Add(15 * time.Minute)
	handler := AuthMiddlewareWithPolicy(store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), AuthPolicy{TrustLAN: true})

	langs := []struct {
		header string
		want   string
	}{
		{"zh-CN", "一键延续"},
		{"zh-TW", "一鍵延續"},
		{"en-US", "Share paused after timeout"},
		{"ja-JP", "延長"},
		{"tr-TR", "Yenile"},
		{"vi-VN", "Gia hạn"},
		{"ko-KR", "연장"},
		{"pt-BR", "Renovar"},
		{"ru-RU", "Продлить"},
		{"es-ES", "Renovar"},
		{"de-DE", "Verlängern"},
		{"fr-FR", "Prolonger"},
		{"id-ID", "Perpanjang"},
		{"th-TH", "ต่ออายุ"},
		{"it-IT", "Rinnova"},
		{"pl-PL", "Odnów"},
		{"ar-SA", "مؤقتًا"},
		{"uk-UA", "Продовжити"},
		{"he-IL", "יש לבקש"},
		{"ms-MY", "Perbaharui"},
	}

	for _, tc := range langs {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/gateway/cascade/steps?cascadeId=cas-untitled", nil)
		req.Header.Set("Authorization", "Bearer "+guestTok)
		req.Header.Set("Accept-Language", tc.header)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusGone {
			t.Fatalf("%s: expected 410, got %d body=%s", tc.header, rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: decode body: %v", tc.header, err)
		}
		if body["error"] != "share_expired" || body["status"] != GuestShareStatusExpired {
			t.Fatalf("%s: contract mismatch: %+v", tc.header, body)
		}
		msg, _ := body["message"].(string)
		if !strings.Contains(msg, tc.want) {
			t.Errorf("%s: message = %q, want substring %q", tc.header, msg, tc.want)
		}
		if strings.Contains(msg, "اً") {
			t.Errorf("%s: Arabic tanwin after alef found in %q", tc.header, msg)
		}
	}

	// Ensure i18n helper covers all 20 canonical codes directly.
	if got := GuestShareExpiredMessage(i18n.LangHe); !strings.Contains(got, "יש לבקש") {
		t.Errorf("he message = %q", got)
	}
}

func TestGuestShareStore_SixHourPresetAndConfigurableBounds(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	st := NewGuestShareStore()
	defer st.Close()

	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return now })

	// 1. Default omitted TTL stays 2h, while 6h is accepted verbatim.
	shDef, _, _, _, err := st.Create(CreateGuestShareParams{
		CascadeID:     "cas-def",
		FromStepIndex: 0,
	})
	if err != nil {
		t.Fatalf("Create default TTL failed: %v", err)
	}
	if shDef.TTLSeconds != int(GuestShareDefaultTTL.Seconds()) {
		t.Fatalf("expected default TTL 7200s, got %d", shDef.TTLSeconds)
	}

	sh6h, _, _, _, err := st.Create(CreateGuestShareParams{
		CascadeID:     "cas-6h",
		FromStepIndex: 0,
		TTL:           6 * time.Hour,
	})
	if err != nil {
		t.Fatalf("Create 6h TTL failed: %v", err)
	}
	if sh6h.TTLSeconds != 21600 {
		t.Fatalf("expected 6h TTL (21600s) accepted verbatim, got %d", sh6h.TTLSeconds)
	}

	// 2. Store-level SetMaxTTL can expand up to 24h hard ceiling or tighten below 2h.
	st.SetMaxTTL(48 * time.Hour)
	if st.MaxTTL() != GuestShareHardMaxTTL {
		t.Fatalf("expected MaxTTL clamped to 24h hard cap, got %v", st.MaxTTL())
	}
	sh12h, _, _, _, err := st.Create(CreateGuestShareParams{
		CascadeID:     "cas-12h",
		FromStepIndex: 0,
		TTL:           12 * time.Hour,
	})
	if err != nil {
		t.Fatalf("Create 12h TTL failed: %v", err)
	}
	if sh12h.TTLSeconds != 12*3600 {
		t.Fatalf("expected 12h TTL (43200s), got %d", sh12h.TTLSeconds)
	}

	// Tightening MaxTTL below GuestShareDefaultTTL (e.g. 30m) must also clamp omitted/default TTL.
	st.SetMaxTTL(30 * time.Minute)
	shTight, _, _, _, err := st.Create(CreateGuestShareParams{
		CascadeID:     "cas-tight",
		FromStepIndex: 0,
		TTL:           0,
	})
	if err != nil {
		t.Fatalf("Create tight TTL failed: %v", err)
	}
	if shTight.TTLSeconds != 1800 {
		t.Fatalf("expected omitted TTL clamped to configured MaxTTL 1800s, got %d", shTight.TTLSeconds)
	}

	// 3. Store-level SetMaxTurns bounds to [5, 200] and applies to created shares.
	st.SetMaxTurns(2)
	if st.MaxTurns() != GuestShareMinTurns {
		t.Fatalf("expected MaxTurns floored to %d, got %d", GuestShareMinTurns, st.MaxTurns())
	}
	st.SetMaxTurns(500)
	if st.MaxTurns() != GuestShareHardMaxTurns {
		t.Fatalf("expected MaxTurns capped to %d, got %d", GuestShareHardMaxTurns, st.MaxTurns())
	}
	st.SetMaxTurns(60)
	shTurns, _, _, _, err := st.Create(CreateGuestShareParams{
		CascadeID:     "cas-turns",
		FromStepIndex: 0,
		TTL:           time.Hour,
	})
	if err != nil {
		t.Fatalf("Create custom turns failed: %v", err)
	}
	if shTurns.MaxGuestTurns != 60 {
		t.Fatalf("expected MaxGuestTurns=60, got %d", shTurns.MaxGuestTurns)
	}
}

func TestGuestShareStore_RenewPastGraceInvokesOnRevoked(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	st := NewGuestShareStore()
	defer st.Close()

	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	st.SetClock(func() time.Time { return now })

	var revoked []*GuestShare
	st.SetCallbacks(nil, func(sh *GuestShare) {
		revoked = append(revoked, sh)
	}, nil)

	sh, _, _, _, err := st.Create(CreateGuestShareParams{
		CascadeID:                "cas-grace-renew",
		FromStepIndex:            0,
		TTL:                      10 * time.Minute,
		OriginalPermissionPreset: "auto",
		PermissionMode:           "strict",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// Jump directly past ExpiresAt + GuestShareGracePeriod without calling Sweep first.
	now = now.Add(10*time.Minute + GuestShareGracePeriod + time.Second)
	if _, err := st.Renew(sh.ShareID, 30*time.Minute); err != ErrGuestShareNotFound {
		t.Fatalf("expected ErrGuestShareNotFound when renewing past grace, got %v", err)
	}
	if len(revoked) != 1 || revoked[0].ShareID != sh.ShareID || revoked[0].OriginalPermissionPreset != "auto" {
		t.Fatalf("expected onRevoked fired once with preserved preset, got %+v", revoked)
	}
	if _, ok := st.GetByID(sh.ShareID); ok {
		t.Fatalf("expected purged share to be removed from store")
	}
}

func TestGuestCredentialsCannotEscalateLoopbackAdminEndpoints(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MULTIGRAVITY_ADMIN_TOKEN", "")
	store, err := NewAuthStore(filepath.Join(t.TempDir(), "auth_store.json"))
	if err != nil {
		t.Fatalf("NewAuthStore failed: %v", err)
	}
	defer store.Close()

	victimID, victimTok, err := GenerateDeviceCredentials()
	if err != nil {
		t.Fatalf("GenerateDeviceCredentials: %v", err)
	}
	if err := store.AddDevice(PairedDevice{
		DeviceID:  victimID,
		TokenHash: HashToken(victimTok),
		Platform:  "ios",
	}); err != nil {
		t.Fatalf("AddDevice: %v", err)
	}

	pm := NewPairingManager()
	ah := NewAuthHandler(store, pm, "127.0.0.1", 58900, false)
	defer ah.Close()
	ah.SetAuthPolicy(AuthPolicy{ListenLoopback: true, TunnelEnabled: false})

	sh, guestTok, _, _, err := store.GuestShares().Create(CreateGuestShareParams{
		CascadeID:     "cas-guest-admin",
		FromStepIndex: 0,
		TTL:           time.Hour,
	})
	if err != nil {
		t.Fatalf("Create guest share: %v", err)
	}
	guestTicket, err := store.IssueWSTicket(sh.GuestDeviceID)
	if err != nil {
		t.Fatalf("IssueWSTicket: %v", err)
	}

	makeLoopbackReq := func(method, target string, authMode string) *http.Request {
		r := httptest.NewRequest(method, target, nil)
		r.Host = "127.0.0.1:58900"
		r.RemoteAddr = "127.0.0.1:54321"
		switch authMode {
		case "bearer":
			r.Header.Set("Authorization", "Bearer "+guestTok)
		case "cookie":
			r.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: guestTok})
		case "cookie_plus_dummy_bearer":
			r.Header.Set("Authorization", "Bearer not-a-real-token")
			r.AddCookie(&http.Cookie{Name: DeviceCookieName, Value: guestTok})
		case "ticket":
			if strings.Contains(target, "?") {
				r.URL.RawQuery += "&ticket=" + guestTicket
			} else {
				r.URL.RawQuery = "ticket=" + guestTicket
			}
		}
		return r
	}

	for _, mode := range []string{"bearer", "cookie", "cookie_plus_dummy_bearer", "ticket"} {
		t.Run(mode, func(t *testing.T) {
			if ah.isAuthorizedAdmin(makeLoopbackReq(http.MethodGet, "/api/v1/devices", mode)) {
				t.Fatalf("guest %s must NOT pass isAuthorizedAdmin on loopback", mode)
			}
			if ah.RequestAuthorized(makeLoopbackReq(http.MethodGet, "/", mode)) {
				t.Fatalf("guest %s must NOT pass RequestAuthorized on loopback", mode)
			}

			rec := httptest.NewRecorder()
			ah.HandleDevices(rec, makeLoopbackReq(http.MethodDelete, "/api/v1/devices/all", mode))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("DELETE /api/v1/devices/all with guest %s: got %d, want 401", mode, rec.Code)
			}

			recSess := httptest.NewRecorder()
			ah.HandleNewPairingSession(recSess, makeLoopbackReq(http.MethodPost, "/api/v1/auth/session", mode))
			if recSess.Code != http.StatusUnauthorized {
				t.Fatalf("POST /api/v1/auth/session with guest %s: got %d, want 401", mode, recSess.Code)
			}

			recUnpair := httptest.NewRecorder()
			ah.HandleUnpair(recUnpair, makeLoopbackReq(http.MethodPost, "/api/v1/auth/unpair?id="+victimID, mode))
			if recUnpair.Code != http.StatusUnauthorized {
				t.Fatalf("POST /api/v1/auth/unpair with guest %s: got %d, want 401", mode, recUnpair.Code)
			}
		})
	}

	if !store.HasDevice(victimID) {
		t.Fatalf("victim paired device was deleted by guest credential")
	}
}
