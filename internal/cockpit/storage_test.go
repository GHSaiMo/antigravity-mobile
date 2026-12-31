package cockpit

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStorage_RoundtripEncryptionAndDecryption(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)

	// 1. Generate and save a 32-byte key
	rawKey := make([]byte, 32)
	_, _ = rand.Read(rawKey)
	keyB64 := base64.StdEncoding.EncodeToString(rawKey)
	if err := os.WriteFile(filepath.Join(tmpDir, storageKeyFile), []byte(keyB64), 0600); err != nil {
		t.Fatalf("failed to write key file: %v", err)
	}

	// 2. Write accounts.json index
	idx := accountsIndex{
		CurrentAccountID: "acc-1",
		Accounts: []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Name  string `json:"name"`
		}{
			{ID: "acc-1", Email: "test@example.com", Name: "Test User"},
		},
	}
	idxBytes, _ := json.Marshal(idx)
	_ = os.WriteFile(filepath.Join(tmpDir, "accounts.json"), idxBytes, 0644)

	// 3. Save account detail
	detail := &CockpitAccountDetail{
		ID:        "acc-1",
		Email:     "test@example.com",
		CreatedAt: 1234567,
		Token: CockpitTokenData{
			AccessToken:     "access-token-123",
			RefreshToken:    "refresh-token-456",
			ExpiryTimestamp: 9999999999,
		},
	}
	if err := SaveAccountDetail(detail); err != nil {
		t.Fatalf("SaveAccountDetail failed: %v", err)
	}

	// 4. Verify file on disk is an encrypted envelope
	content, err := os.ReadFile(filepath.Join(tmpDir, "accounts", "acc-1.json"))
	if err != nil {
		t.Fatalf("read saved account file: %v", err)
	}
	var env EncryptedAccountEnvelope
	if err := json.Unmarshal(content, &env); err != nil {
		t.Fatalf("account file is not a valid envelope: %v", err)
	}
	if env.Algorithm != "AES-256-GCM" || env.Ciphertext == "" {
		t.Fatalf("unexpected envelope content: %+v", env)
	}

	// 5. Decrypt by account ID
	decrypted, err := DecryptAccountDetail("acc-1")
	if err != nil {
		t.Fatalf("DecryptAccountDetail by ID failed: %v", err)
	}
	if decrypted.Token.AccessToken != "access-token-123" {
		t.Fatalf("access token mismatch: got %q", decrypted.Token.AccessToken)
	}
	if decrypted.Token.RefreshToken != "refresh-token-456" {
		t.Fatalf("refresh token mismatch: got %q", decrypted.Token.RefreshToken)
	}

	// 6. Decrypt by email (case insensitive)
	decryptedByEmail, err := DecryptAccountDetail("TEST@example.com")
	if err != nil {
		t.Fatalf("DecryptAccountDetail by Email failed: %v", err)
	}
	if decryptedByEmail.ID != "acc-1" {
		t.Fatalf("account ID mismatch: got %q", decryptedByEmail.ID)
	}
}

func TestStorage_SaveAccountDetailPreservesUnknownCockpitFields(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)

	rawKey := make([]byte, 32)
	_, _ = rand.Read(rawKey)
	if err := os.WriteFile(filepath.Join(tmpDir, storageKeyFile), []byte(base64.StdEncoding.EncodeToString(rawKey)), 0600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(tmpDir, "accounts"), 0700); err != nil {
		t.Fatalf("mkdir accounts: %v", err)
	}

	// Seed a plaintext account file containing rich Cockpit Tools v1.6 metadata.
	seed := `{
  "id": "acc-rich",
  "email": "rich@example.com",
  "name": "Rich User",
  "tags": ["pro", "work"],
  "notes": "primary account",
  "protected_models": ["gemini-4-neon"],
  "egress_proxy_url": "socks5://127.0.0.1:1080",
  "usage_updated_at": 1798000000,
  "disabled": false,
  "created_at": 1700000000,
  "last_used": 1797999999,
  "token": {
    "access_token": "old-access",
    "refresh_token": "1//old-refresh",
    "expiry_timestamp": 1700003600,
    "expires_in": 3600,
    "token_type": "Bearer",
    "email": "rich@example.com",
    "oauth_client_key": "antigravity_enterprise",
    "custom_vendor_field": "keep-me"
  }
}`
	accPath := filepath.Join(tmpDir, "accounts", "acc-rich.json")
	if err := os.WriteFile(accPath, []byte(seed), 0600); err != nil {
		t.Fatalf("seed account: %v", err)
	}

	detail, err := DecryptAccountByExactID("acc-rich")
	if err != nil {
		t.Fatalf("DecryptAccountByExactID: %v", err)
	}
	detail.Token.AccessToken = "new-access"
	detail.Token.ExpiryTimestamp = 2000000000
	if err := SaveAccountDetail(detail); err != nil {
		t.Fatalf("SaveAccountDetail: %v", err)
	}

	key, err := GetStorageKey()
	if err != nil {
		t.Fatalf("GetStorageKey: %v", err)
	}
	merged, ok := decryptRawAccountMap(accPath, key)
	if !ok {
		t.Fatalf("expected encrypted account file to decrypt back to JSON map")
	}
	if merged["notes"] != "primary account" {
		t.Fatalf("notes lost on save: %v", merged["notes"])
	}
	if merged["egress_proxy_url"] != "socks5://127.0.0.1:1080" {
		t.Fatalf("egress_proxy_url lost on save: %v", merged["egress_proxy_url"])
	}
	tags, _ := merged["tags"].([]any)
	if len(tags) != 2 || tags[0] != "pro" || tags[1] != "work" {
		t.Fatalf("tags lost on save: %#v", merged["tags"])
	}
	tokMap, _ := merged["token"].(map[string]any)
	if tokMap["access_token"] != "new-access" {
		t.Fatalf("access_token not updated: %v", tokMap["access_token"])
	}
	if tokMap["email"] != "rich@example.com" || tokMap["custom_vendor_field"] != "keep-me" {
		t.Fatalf("token extra fields lost on save: %#v", tokMap)
	}
	if tokMap["oauth_client_key"] != "antigravity_enterprise" {
		t.Fatalf("oauth_client_key lost on save: %v", tokMap["oauth_client_key"])
	}
}

func TestStorage_GrantedScopesStringAndArrayCompatibility(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)

	rawKey := make([]byte, 32)
	_, _ = rand.Read(rawKey)
	if err := os.WriteFile(filepath.Join(tmpDir, storageKeyFile), []byte(base64.StdEncoding.EncodeToString(rawKey)), 0600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(tmpDir, "accounts"), 0700); err != nil {
		t.Fatalf("mkdir accounts: %v", err)
	}

	// Real Cockpit Tools v1.6 format: granted_scopes is a space-delimited JSON string (Rust Option<String>).
	unifiedSeed := `{
  "id": "antigravity_fb74798e739e5979cef685d79eb0e7cd",
  "email": "unified-user@gmail.com",
  "name": "Unified User",
  "disabled": false,
  "created_at": 1790000000,
  "last_used": 1798000000,
  "token": {
    "access_token": "ya29.unified-old",
    "refresh_token": "1//unified-refresh",
    "expiry_timestamp": 1798003600,
    "expires_in": 3600,
    "token_type": "Bearer",
    "email": null,
    "oauth_client_key": "antigravity_unified",
    "granted_scopes": "openid https://www.googleapis.com/auth/flexible-api https://www.googleapis.com/auth/userinfo.email"
  }
}`
	unifiedPath := filepath.Join(tmpDir, "accounts", "antigravity_fb74798e739e5979cef685d79eb0e7cd.json")
	if err := os.WriteFile(unifiedPath, []byte(unifiedSeed), 0600); err != nil {
		t.Fatalf("seed unified account: %v", err)
	}

	detail, err := DecryptAccountByExactID("antigravity_fb74798e739e5979cef685d79eb0e7cd")
	if err != nil {
		t.Fatalf("DecryptAccountByExactID failed for Cockpit Tools string granted_scopes: %v", err)
	}
	if len(detail.Token.GrantedScopes) != 3 {
		t.Fatalf("expected 3 parsed scopes, got %v", detail.Token.GrantedScopes)
	}
	authMeta := classifyCockpitTokenAuth(detail.Token.OAuthClientKey, detail.Token.IDToken, detail.Token.IsGCPToS, detail.Token.GrantedScopes, false)
	if !authMeta.Unified || !authMeta.UseCloudClient {
		t.Fatalf("expected unified classification for Cockpit Tools string granted_scopes, got %+v", authMeta)
	}

	// SaveAccountDetail must re-serialize granted_scopes as a space-delimited JSON string so Cockpit Tools (Rust serde) still parses it.
	detail.Token.AccessToken = "ya29.unified-new"
	if err := SaveAccountDetail(detail); err != nil {
		t.Fatalf("SaveAccountDetail: %v", err)
	}
	key, err := GetStorageKey()
	if err != nil {
		t.Fatalf("GetStorageKey: %v", err)
	}
	saved, ok := decryptRawAccountMap(unifiedPath, key)
	if !ok {
		t.Fatalf("decryptRawAccountMap failed after save")
	}
	tokMap, _ := saved["token"].(map[string]any)
	scopeStr, isString := tokMap["granted_scopes"].(string)
	if !isString || scopeStr != "openid https://www.googleapis.com/auth/flexible-api https://www.googleapis.com/auth/userinfo.email" {
		t.Fatalf("expected granted_scopes saved as canonical space-delimited string, got (%T) %#v", tokMap["granted_scopes"], tokMap["granted_scopes"])
	}

	// Also accept JSON array and null forms on unmarshal.
	var arrScopes CockpitScopeList
	if err := json.Unmarshal([]byte(`["openid", "https://www.googleapis.com/auth/aicode https://www.googleapis.com/auth/cclog"]`), &arrScopes); err != nil {
		t.Fatalf("unmarshal array scopes: %v", err)
	}
	if len(arrScopes) != 3 || arrScopes[1] != "https://www.googleapis.com/auth/aicode" {
		t.Fatalf("unexpected array scopes: %v", arrScopes)
	}
	var nullScopes CockpitScopeList
	if err := json.Unmarshal([]byte(`null`), &nullScopes); err != nil || nullScopes != nil {
		t.Fatalf("expected nil for null scopes, got err=%v val=%v", err, nullScopes)
	}
}

func TestStorage_PendingOAuthAndNeedsReauthDetection(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmpDir)
	InvalidateQuotaCache()
	t.Cleanup(InvalidateQuotaCache)

	rawKey := make([]byte, 32)
	_, _ = rand.Read(rawKey)
	if err := os.WriteFile(filepath.Join(tmpDir, storageKeyFile), []byte(base64.StdEncoding.EncodeToString(rawKey)), 0o600); err != nil {
		t.Fatal(err)
	}
	accDir := filepath.Join(tmpDir, "accounts")
	if err := os.MkdirAll(accDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// 1. Encrypted pending_oauth card saved via SaveAccountDetail round-trips PendingOAuth & NeedsReauth.
	if err := SaveAccountDetail(&CockpitAccountDetail{
		ID:           "acc-enc-pending",
		Email:        "pending@example.com",
		PendingOAuth: true,
		Token:        CockpitTokenData{AccessToken: "", RefreshToken: ""},
	}); err != nil {
		t.Fatalf("SaveAccountDetail pending: %v", err)
	}
	encPending, err := DecryptAccountByExactID("acc-enc-pending")
	if err != nil {
		t.Fatalf("DecryptAccountByExactID enc pending: %v", err)
	}
	if !encPending.PendingOAuth || !encPending.NeedsReauth() {
		t.Fatalf("expected PendingOAuth=true & NeedsReauth=true, got %+v", encPending)
	}

	// 2. Plaintext with explicit token object + empty refresh_token -> NeedsReauth() == true.
	_ = os.WriteFile(filepath.Join(accDir, "acc-empty-tok.json"), []byte(`{"id":"acc-empty-tok","email":"empty@example.com","token":{"access_token":"x","refresh_token":""}}`), 0o600)
	emptyTok, err := DecryptAccountByExactID("acc-empty-tok")
	if err != nil {
		t.Fatalf("DecryptAccountByExactID empty tok: %v", err)
	}
	if emptyTok.PendingOAuth || !emptyTok.NeedsReauth() {
		t.Fatalf("expected NeedsReauth=true for explicit empty refresh_token, got %+v", emptyTok)
	}

	// 3. Minimal fixture omitting "token" key completely -> NeedsReauth() == false (backward compatible).
	_ = os.WriteFile(filepath.Join(accDir, "acc-no-tok-key.json"), []byte(`{"id":"acc-no-tok-key","email":"legacy@example.com"}`), 0o600)
	noTokKey, err := DecryptAccountByExactID("acc-no-tok-key")
	if err != nil {
		t.Fatalf("DecryptAccountByExactID no tok key: %v", err)
	}
	if noTokKey.NeedsReauth() {
		t.Fatalf("expected NeedsReauth=false when JSON omits token key, got %+v", noTokKey)
	}

	// 4. Healthy account with non-empty refresh_token -> NeedsReauth() == false.
	_ = os.WriteFile(filepath.Join(accDir, "acc-ok.json"), []byte(`{"id":"acc-ok","email":"ok@example.com","pending_oauth":false,"token":{"access_token":"ya29","refresh_token":"1//valid"}}`), 0o600)
	okAcc, err := DecryptAccountByExactID("acc-ok")
	if err != nil {
		t.Fatalf("DecryptAccountByExactID ok: %v", err)
	}
	if okAcc.NeedsReauth() {
		t.Fatalf("expected NeedsReauth=false for valid refresh_token, got %+v", okAcc)
	}
}
