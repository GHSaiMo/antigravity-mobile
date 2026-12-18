package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

	// 1. TTL clamped to 2h hard cap
	sh, tok, keyB64, replaced, err := st.Create(CreateGuestShareParams{
		CascadeID:                "cas-1",
		FromStepIndex:            4,
		FromTurnNumber:           2,
		TTL:                      5 * time.Hour,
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
		t.Fatalf("expected TTL clamped to 7200s, got %d", sh.TTLSeconds)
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
