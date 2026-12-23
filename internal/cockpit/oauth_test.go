package cockpit

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEnsureFreshToken_AlreadyFresh(t *testing.T) {
	tok := &CockpitTokenData{
		AccessToken:     "fresh-access-token",
		RefreshToken:    "valid-refresh-token",
		ExpiryTimestamp: time.Now().Unix() + 1000,
	}

	result, refreshed, err := EnsureFreshToken(tok)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if refreshed {
		t.Fatalf("expected refreshed=false, got true")
	}
	if result.AccessToken != "fresh-access-token" {
		t.Fatalf("access token altered: %s", result.AccessToken)
	}
}

func TestEnsureFreshToken_MockRefresh(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		_ = r.ParseForm()
		expectedClientID, _ := getGoogleOAuthCredentials()
		if r.FormValue("client_id") != expectedClientID {
			t.Errorf("unexpected client_id: %s", r.FormValue("client_id"))
		}
		if r.FormValue("refresh_token") != "test-refresh-token" {
			t.Errorf("unexpected refresh_token: %s", r.FormValue("refresh_token"))
		}

		resp := GoogleTokenResponse{
			AccessToken:  "new-fresh-access-token",
			RefreshToken: "rotated-refresh-token",
			ExpiresIn:    3600,
			TokenType:    "Bearer",
			IDToken:      "new-id-token",
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer mockServer.Close()

	origURL := googleOAuthTokenURL
	googleOAuthTokenURL = mockServer.URL
	defer func() { googleOAuthTokenURL = origURL }()

	tok := &CockpitTokenData{
		AccessToken:     "expired-token",
		RefreshToken:    "test-refresh-token",
		ExpiryTimestamp: time.Now().Unix() - 100, // Expired
	}

	result, refreshed, err := EnsureFreshToken(tok)
	if err != nil {
		t.Fatalf("EnsureFreshToken failed: %v", err)
	}
	if !refreshed {
		t.Fatalf("expected refreshed=true, got false")
	}
	if result.AccessToken != "new-fresh-access-token" {
		t.Fatalf("unexpected access token: %s", result.AccessToken)
	}
	if result.RefreshToken != "rotated-refresh-token" {
		t.Fatalf("expected rotated refresh token to be saved, got: %s", result.RefreshToken)
	}
	if result.IDToken != "new-id-token" {
		t.Fatalf("unexpected ID token: %s", result.IDToken)
	}
}

func makeTestJWTWithAud(email, aud string) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	payloadBytes, _ := json.Marshal(map[string]any{"email": email, "aud": aud, "exp": time.Now().Add(time.Hour).Unix()})
	pld := base64.RawURLEncoding.EncodeToString(payloadBytes)
	return hdr + "." + pld + ".sig"
}

func TestClassifyCockpitTokenAuth(t *testing.T) {
	consumerID, _ := getGoogleOAuthCredentials()
	cloudID, _ := getGoogleCloudOAuthCredentials()
	boolTrue := true
	boolFalse := false

	t.Run("legacy_personal_consumer", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("", makeTestJWTWithAud("a@example.com", consumerID), &boolFalse, nil, false)
		if meta.UseCloudClient || meta.Unified || meta.AuthMethod != "consumer" {
			t.Fatalf("unexpected meta: %+v", meta)
		}
	})

	t.Run("unified_via_flexible_api_scope", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("", makeTestJWTWithAud("u@example.com", cloudID), &boolFalse, []string{antigravityUnifiedScope}, false)
		if !meta.UseCloudClient || !meta.Unified || meta.AuthMethod != "consumer" || meta.Scope != antigravityUnifiedScope {
			t.Fatalf("unexpected meta: %+v", meta)
		}
	})

	t.Run("unified_via_cloud_id_token_non_gcp", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("", makeTestJWTWithAud("u@example.com", cloudID), nil, nil, false)
		if !meta.UseCloudClient || !meta.Unified || meta.AuthMethod != "consumer" || meta.Scope != antigravityUnifiedScope {
			t.Fatalf("unexpected meta: %+v", meta)
		}
	})

	t.Run("unified_via_oauth_client_key", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("unified", "", nil, nil, false)
		if !meta.UseCloudClient || !meta.Unified || meta.AuthMethod != "consumer" || meta.Scope != antigravityUnifiedScope {
			t.Fatalf("unexpected meta: %+v", meta)
		}
	})

	t.Run("business_legacy_gcp_tos", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("business", makeTestJWTWithAud("corp@example.com", cloudID), &boolTrue, nil, false)
		if !meta.UseCloudClient || meta.Unified || meta.AuthMethod != "business" {
			t.Fatalf("unexpected meta: %+v", meta)
		}
	})

	t.Run("unified_business_gcp_tos_with_flexible_scope", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("unified", makeTestJWTWithAud("corp@example.com", cloudID), &boolTrue, []string{antigravityUnifiedScope}, false)
		if !meta.UseCloudClient || !meta.Unified || meta.AuthMethod != "business" || meta.Scope != antigravityUnifiedScope {
			t.Fatalf("unexpected meta: %+v", meta)
		}
	})

	t.Run("conflict_guard_consumer_id_token_overrides_unified_key", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("unified", makeTestJWTWithAud("p@example.com", consumerID), nil, nil, true)
		if meta.UseCloudClient || meta.Unified || meta.AuthMethod != "consumer" {
			t.Fatalf("expected consumer id_token to block unified routing, got %+v", meta)
		}
	})

	t.Run("cockpit_default_antigravity_enterprise_key_without_id_token_is_consumer", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("antigravity_enterprise", "", nil, nil, false)
		if meta.UseCloudClient || meta.Unified || meta.AuthMethod != "consumer" {
			t.Fatalf("expected antigravity_enterprise without id_token to map to consumer client, got %+v", meta)
		}
	})

	t.Run("cockpit_default_antigravity_enterprise_with_gcp_tos_uses_consumer_client_business_method", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("antigravity_enterprise", "", &boolTrue, nil, false)
		if meta.UseCloudClient || meta.Unified || meta.AuthMethod != "business" {
			t.Fatalf("expected antigravity_enterprise + gcp_tos to refresh via consumer client with business auth_method, got %+v", meta)
		}
	})

	t.Run("cockpit_antigravity_unified_key_routes_to_unified_slot", func(t *testing.T) {
		meta := classifyCockpitTokenAuth("antigravity_unified", "", &boolFalse, nil, false)
		if !meta.UseCloudClient || !meta.Unified || meta.AuthMethod != "consumer" || meta.Scope != antigravityUnifiedScope {
			t.Fatalf("expected antigravity_unified to map to unified slot, got %+v", meta)
		}
	})
}

func TestEnsureFreshToken_AntigravityEnterpriseKeyUsesConsumerClient(t *testing.T) {
	expectedConsumerID, expectedConsumerSecret := getGoogleOAuthCredentials()
	var gotClientID, gotClientSecret string

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotClientID = r.FormValue("client_id")
		gotClientSecret = r.FormValue("client_secret")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(GoogleTokenResponse{
			AccessToken: "new-consumer-access",
			ExpiresIn:   3600,
			TokenType:   "Bearer",
		})
	}))
	defer mockServer.Close()

	origURL := googleOAuthTokenURL
	googleOAuthTokenURL = mockServer.URL
	defer func() { googleOAuthTokenURL = origURL }()

	tok := &CockpitTokenData{
		AccessToken:     "expired-consumer",
		RefreshToken:    "1//consumer-refresh",
		OAuthClientKey:  "antigravity_enterprise",
		ExpiryTimestamp: time.Now().Unix() - 100,
	}
	res, refreshed, err := EnsureFreshToken(tok)
	if err != nil {
		t.Fatalf("EnsureFreshToken(antigravity_enterprise) failed: %v", err)
	}
	if !refreshed || res.AccessToken != "new-consumer-access" {
		t.Fatalf("unexpected refresh result: refreshed=%v tok=%+v", refreshed, res)
	}
	if gotClientID != expectedConsumerID || gotClientSecret != expectedConsumerSecret {
		t.Fatalf("used wrong OAuth client (%q), want consumer client %q", gotClientID, expectedConsumerID)
	}
}

func TestEnsureFreshToken_UsesCloudClientForUnifiedAccount(t *testing.T) {
	expectedCloudID, expectedCloudSecret := getGoogleCloudOAuthCredentials()
	var gotClientID, gotClientSecret string

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotClientID = r.FormValue("client_id")
		gotClientSecret = r.FormValue("client_secret")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(GoogleTokenResponse{
			AccessToken: "new-unified-access",
			ExpiresIn:   3600,
			TokenType:   "Bearer",
			Scope:       antigravityUnifiedScope,
		})
	}))
	defer mockServer.Close()

	origURL := googleOAuthTokenURL
	googleOAuthTokenURL = mockServer.URL
	defer func() { googleOAuthTokenURL = origURL }()

	tok := &CockpitTokenData{
		AccessToken:     "expired-unified",
		RefreshToken:    "1//unified-refresh",
		OAuthClientKey:  "unified",
		ExpiryTimestamp: time.Now().Unix() - 100,
	}
	res, refreshed, err := EnsureFreshToken(tok)
	if err != nil {
		t.Fatalf("EnsureFreshToken(unified) failed: %v", err)
	}
	if !refreshed {
		t.Fatalf("expected refreshed=true")
	}
	if gotClientID != expectedCloudID || gotClientSecret != expectedCloudSecret {
		t.Fatalf("used wrong OAuth client (%q), want cloud client %q", gotClientID, expectedCloudID)
	}
	if len(res.GrantedScopes) != 1 || res.GrantedScopes[0] != antigravityUnifiedScope {
		t.Fatalf("expected GrantedScopes=%q, got %v", antigravityUnifiedScope, res.GrantedScopes)
	}
}
