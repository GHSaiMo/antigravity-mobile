package cockpit

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestParseJetskiOAuthFromEmbeddedJWT(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"new@example.com","exp":2000000000}`))
	jwt := "eyJhbGciOiJub25lIn0." + payload + ".sig"
	blob := "noise ya29.a0TEST_ACCESS_TOKEN more 1//0eREFRESHTOKEN " + jwt
	tok, err := parseJetskiOAuth(blob)
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "ya29.a0TEST_ACCESS_TOKEN" {
		t.Fatalf("access = %s", tok.AccessToken)
	}
	if tok.RefreshToken != "1//0eREFRESHTOKEN" {
		t.Fatalf("refresh = %s", tok.RefreshToken)
	}
	if tok.Email != "new@example.com" {
		t.Fatalf("email = %s", tok.Email)
	}
	if tok.Expiry.Unix() != 2000000000 {
		t.Fatalf("exp = %s", tok.Expiry)
	}
}

func TestParseJetskiOAuthStripsSQLiteWrap(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"wrap@example.com","exp":2000000000}`))
	jwt := "eyJhbGciOiJub25lIn0." + payload + ".sig"
	inner := "ya29.a0WRAPTOKEN and 1//0eWRAPREFRESH " + jwt
	outer := base64.StdEncoding.EncodeToString([]byte(inner))
	var wrapped strings.Builder
	for i := 0; i < len(outer); i += 80 {
		end := i + 80
		if end > len(outer) {
			end = len(outer)
		}
		wrapped.WriteString(outer[i:end])
		wrapped.WriteByte('\n')
	}
	tok, err := parseJetskiOAuth(wrapped.String())
	if err != nil {
		t.Fatal(err)
	}
	if tok.Email != "wrap@example.com" {
		t.Fatalf("email = %s", tok.Email)
	}
	if tok.AccessToken != "ya29.a0WRAPTOKEN" {
		t.Fatalf("access = %s", tok.AccessToken)
	}
}

func TestGeminiKeychainEnvelope(t *testing.T) {
	tok := &parsedOAuth{
		AccessToken:  "ya29.a0abc",
		RefreshToken: "1//0eref",
		Email:        "new@example.com",
		Expiry:       time.Unix(2000000000, 0).UTC(),
	}
	env := map[string]any{
		"token": map[string]any{
			"access_token":  tok.AccessToken,
			"token_type":    "Bearer",
			"refresh_token": tok.RefreshToken,
			"expiry":        tok.Expiry.UTC().Format("2006-01-02T15:04:05.000000Z"),
		},
		"auth_method": "consumer",
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	secret := "go-keyring-base64:" + base64.StdEncoding.EncodeToString(raw)
	if !strings.HasPrefix(secret, "go-keyring-base64:") {
		t.Fatal(secret)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "go-keyring-base64:"))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(decoded, &got); err != nil {
		t.Fatal(err)
	}
	if got["auth_method"] != "consumer" {
		t.Fatalf("%v", got)
	}
}

func TestWriteJetskiOAuthFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	tok := &parsedOAuth{
		AccessToken:  "ya29.a0abc",
		RefreshToken: "1//0eref",
		IDToken:      "eyJ.e30.sig",
		Email:        "New@Example.com",
		Expiry:       time.Unix(2000000000, 0),
	}
	if err := writeJetskiOAuthFile(tok); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(tmp, ".gemini", "jetski-standalone-oauth-token"))
	if err != nil {
		t.Fatal(err)
	}
	var doc jetskiOAuthFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Token.AccessToken != "ya29.a0abc" || doc.IDToken != "eyJ.e30.sig" || doc.AuthMethod != "consumer" {
		t.Fatalf("unexpected file: %+v", doc)
	}
	if doc.IDTokenEmail != "new@example.com" {
		t.Fatalf("id_token_email = %q, want new@example.com", doc.IDTokenEmail)
	}
	if doc.Token.ExpiresIn <= 0 {
		t.Fatalf("token.expires_in = %d, want > 0", doc.Token.ExpiresIn)
	}
	if !strings.Contains(doc.Token.Expiry, "2033") && !strings.Contains(doc.Token.Expiry, "2000000000") {
		// RFC3339 of unix 2000000000 is 2033-05-18
		if !strings.HasPrefix(doc.Token.Expiry, "2033-") {
			t.Fatalf("expiry = %s", doc.Token.Expiry)
		}
	}
	// Non-existent antigravity / antigravity-cli dirs must not be created implicitly.
	if _, err := os.Stat(filepath.Join(tmp, ".gemini", "antigravity-cli")); !os.IsNotExist(err) {
		t.Fatalf("expected ~/.gemini/antigravity-cli not to be created, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".gemini", "antigravity")); !os.IsNotExist(err) {
		t.Fatalf("expected ~/.gemini/antigravity not to be created, err=%v", err)
	}
}

func TestWriteJetskiOAuthFileSyncsAntigravityDirsAndDedupesSymlinks(t *testing.T) {
	t.Run("cli_only_dir_synced_with_jwt_email_fallback", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
		t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
		t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

		cliDir := filepath.Join(tmp, ".gemini", "antigravity-cli")
		if err := os.MkdirAll(cliDir, 0o700); err != nil {
			t.Fatal(err)
		}

		payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"cli-user@example.com","exp":2000000000}`))
		tok := &parsedOAuth{
			AccessToken:  "ya29.a0cli",
			RefreshToken: "1//0ecli",
			IDToken:      "eyJhbGciOiJub25lIn0." + payload + ".sig",
			Expiry:       time.Now().Add(45 * time.Minute),
		}
		if err := writeJetskiOAuthFile(tok); err != nil {
			t.Fatal(err)
		}

		cliTokPath := filepath.Join(cliDir, "antigravity-oauth-token")
		raw, err := os.ReadFile(cliTokPath)
		if err != nil {
			t.Fatalf("expected %s to be written: %v", cliTokPath, err)
		}
		var doc jetskiOAuthFile
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.Token.AccessToken != "ya29.a0cli" || doc.IDTokenEmail != "cli-user@example.com" {
			t.Fatalf("unexpected cli oauth file: %+v", doc)
		}
		if doc.Token.ExpiresIn < 2000 || doc.Token.ExpiresIn > 3000 {
			t.Fatalf("token.expires_in = %d, want ~2700", doc.Token.ExpiresIn)
		}
		if _, err := os.Stat(filepath.Join(tmp, ".gemini", "antigravity")); !os.IsNotExist(err) {
			t.Fatalf("expected non-existent ~/.gemini/antigravity to stay absent, err=%v", err)
		}
	})

	t.Run("both_dirs_and_custom_override_synced", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		customDir := filepath.Join(tmp, "custom-agy")
		t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", customDir)
		t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
		t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

		dirs := []string{
			customDir,
			filepath.Join(tmp, ".gemini", "antigravity"),
			filepath.Join(tmp, ".gemini", "antigravity-cli"),
		}
		for _, d := range dirs {
			if err := os.MkdirAll(d, 0o700); err != nil {
				t.Fatal(err)
			}
		}

		tok := &parsedOAuth{
			AccessToken:  "ya29.a0both",
			RefreshToken: "1//0eboth",
			Email:        "both@example.com",
			Expiry:       time.Now().Add(30 * time.Minute),
		}
		if err := writeJetskiOAuthFile(tok); err != nil {
			t.Fatal(err)
		}

		for _, d := range dirs {
			p := filepath.Join(d, "antigravity-oauth-token")
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("missing synced token at %s: %v", p, err)
			}
			var doc jetskiOAuthFile
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("unmarshal %s: %v", p, err)
			}
			if doc.Token.AccessToken != "ya29.a0both" || doc.IDTokenEmail != "both@example.com" || doc.Token.ExpiresIn <= 0 {
				t.Fatalf("unexpected doc at %s: %+v", p, doc)
			}
		}
	})

	t.Run("symlinked_dirs_deduplicated", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
		t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
		t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

		desktopDir := filepath.Join(tmp, ".gemini", "antigravity")
		cliLink := filepath.Join(tmp, ".gemini", "antigravity-cli")
		if err := os.MkdirAll(desktopDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(desktopDir, cliLink); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}

		targets := antigravityOAuthTargetPaths()
		if len(targets) != 1 {
			t.Fatalf("expected 1 deduplicated target path, got %d: %v", len(targets), targets)
		}
	})
}

func TestInvalidateLanguageServerCache(t *testing.T) {
	cacheFoundLS(45678, "old-csrf")
	lsLookupMu.Lock()
	lastLSFailScan = time.Now()
	lsLookupMu.Unlock()

	invalidateLanguageServerCache()

	lsLookupMu.Lock()
	defer lsLookupMu.Unlock()
	if cachedLSPort != 0 || cachedLSCSRF != "" || !cachedLSUntil.IsZero() || !lastLSFailScan.IsZero() {
		t.Fatalf("expected LS cache cleared, got port=%d csrf=%q until=%v fail=%v", cachedLSPort, cachedLSCSRF, cachedLSUntil, lastLSFailScan)
	}
}

func boolPtr(v bool) *bool { return &v }

func TestSyncAntigravityAppStorageOnboarding(t *testing.T) {
	setupEnv := func(t *testing.T, tmp string) {
		t.Helper()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		t.Setenv("APPDATA", "")
		t.Setenv("XDG_CONFIG_HOME", "")
	}

	t.Run("updates_existing_file_preserves_other_keys_and_html_chars", func(t *testing.T) {
		tmp := t.TempDir()
		setupEnv(t, tmp)

		dirs := antigravityUserDataDirs()
		if len(dirs) == 0 {
			t.Fatal("expected at least one userData dir")
		}
		appDir := dirs[0]
		if err := os.MkdirAll(appDir, 0o700); err != nil {
			t.Fatal(err)
		}
		storagePath := filepath.Join(appDir, "app_storage.json")
		seed := "{\n" +
			"  \"ide-install-wizard-shown\": \"true\",\n" +
			"  \"snippet\": \"a < b && c > d\",\n" +
			"  \"bigNum\": 9007199254740993,\n" +
			"  \"agy.onboarding.lastLoginUsername\": \"old@example.com\",\n" +
			"  \"agy.onboarding.lastLoginIsGcpTos\": \"false\"\n" +
			"}"
		if err := os.WriteFile(storagePath, []byte(seed), 0o600); err != nil {
			t.Fatal(err)
		}

		syncAntigravityAppStorageOnboarding("  NewUser@Example.COM ", boolPtr(true))

		raw, err := os.ReadFile(storagePath)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `\u003c`) || strings.Contains(string(raw), `\u0026`) {
			t.Fatalf("expected HTML characters to remain unescaped, got:\n%s", string(raw))
		}
		if !strings.Contains(string(raw), `"bigNum": 9007199254740993`) {
			t.Fatalf("expected large integer precision to be preserved, got:\n%s", string(raw))
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc[appStorageOnboardingUsernameKey] != "newuser@example.com" {
			t.Fatalf("username = %v, want newuser@example.com", doc[appStorageOnboardingUsernameKey])
		}
		if doc[appStorageOnboardingGCPToSKey] != "true" {
			t.Fatalf("isGcpTos = %v, want true", doc[appStorageOnboardingGCPToSKey])
		}
		if doc["ide-install-wizard-shown"] != "true" || doc["snippet"] != "a < b && c > d" {
			t.Fatalf("existing keys were not preserved: %+v", doc)
		}
		// Must not create missing sibling Antigravity IDE app_storage.json
		if len(dirs) > 1 {
			if _, err := os.Stat(filepath.Join(dirs[1], "app_storage.json")); !os.IsNotExist(err) {
				t.Fatalf("expected missing sibling app_storage.json not to be created, err=%v", err)
			}
		}
	})

	t.Run("nil_is_gcp_tos_preserves_existing_valid_value_and_defaults_missing_to_false", func(t *testing.T) {
		tmp := t.TempDir()
		setupEnv(t, tmp)

		dirs := antigravityUserDataDirs()
		if len(dirs) == 0 {
			t.Fatal("expected at least one userData dir")
		}
		appDir := dirs[0]
		if err := os.MkdirAll(appDir, 0o700); err != nil {
			t.Fatal(err)
		}
		storagePath := filepath.Join(appDir, "app_storage.json")

		// 1. Existing "true" should be preserved when isGCPToS is unknown (nil)
		if err := os.WriteFile(storagePath, []byte(`{"agy.onboarding.lastLoginUsername":"a@corp.com","agy.onboarding.lastLoginIsGcpTos":"true"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		syncAntigravityAppStorageOnboarding("b@corp.com", nil)
		var doc map[string]any
		raw, _ := os.ReadFile(storagePath)
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc[appStorageOnboardingUsernameKey] != "b@corp.com" || doc[appStorageOnboardingGCPToSKey] != "true" {
			t.Fatalf("expected existing true preserved, got %+v", doc)
		}

		// 2. Explicit false overrides existing "true"
		syncAntigravityAppStorageOnboarding("consumer@gmail.com", boolPtr(false))
		doc = nil
		raw, _ = os.ReadFile(storagePath)
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc[appStorageOnboardingUsernameKey] != "consumer@gmail.com" || doc[appStorageOnboardingGCPToSKey] != "false" {
			t.Fatalf("expected explicit false to override true, got %+v", doc)
		}

		// 3. Missing key defaults to "false" when isGCPToS is nil
		if err := os.WriteFile(storagePath, []byte(`{"ide-install-wizard-shown":"true"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		syncAntigravityAppStorageOnboarding("fresh@gmail.com", nil)
		doc = nil
		raw, _ = os.ReadFile(storagePath)
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc[appStorageOnboardingUsernameKey] != "fresh@gmail.com" || doc[appStorageOnboardingGCPToSKey] != "false" {
			t.Fatalf("expected missing isGcpTos to default to false, got %+v", doc)
		}
	})

	t.Run("skips_rewrite_when_unchanged_and_ignores_missing_or_invalid_json", func(t *testing.T) {
		tmp := t.TempDir()
		setupEnv(t, tmp)

		// Missing file: must remain absent
		syncAntigravityAppStorageOnboarding("user@example.com", boolPtr(false))
		for _, dir := range antigravityUserDataDirs() {
			if _, err := os.Stat(filepath.Join(dir, "app_storage.json")); !os.IsNotExist(err) {
				t.Fatalf("expected no app_storage.json created in %s, err=%v", dir, err)
			}
		}

		appDir := antigravityUserDataDirs()[0]
		if err := os.MkdirAll(appDir, 0o700); err != nil {
			t.Fatal(err)
		}
		storagePath := filepath.Join(appDir, "app_storage.json")

		// Already matching: content bytes (including compact formatting) stay untouched
		exact := `{"agy.onboarding.lastLoginUsername":"same@example.com","agy.onboarding.lastLoginIsGcpTos":"false"}`
		if err := os.WriteFile(storagePath, []byte(exact), 0o600); err != nil {
			t.Fatal(err)
		}
		syncAntigravityAppStorageOnboarding("same@example.com", boolPtr(false))
		raw, _ := os.ReadFile(storagePath)
		if string(raw) != exact {
			t.Fatalf("expected unchanged file not to be rewritten, got %q", string(raw))
		}

		// Corrupted JSON: must not be clobbered
		broken := `{not valid json`
		if err := os.WriteFile(storagePath, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		syncAntigravityAppStorageOnboarding("other@example.com", boolPtr(false))
		raw, _ = os.ReadFile(storagePath)
		if string(raw) != broken {
			t.Fatalf("expected corrupted file to stay untouched, got %q", string(raw))
		}

		// JSON null / array / trailing garbage: must not be clobbered
		for _, bad := range []string{"null", `["a","b"]`, `{"a":"1"} trailing`} {
			if err := os.WriteFile(storagePath, []byte(bad), 0o600); err != nil {
				t.Fatal(err)
			}
			syncAntigravityAppStorageOnboarding("other@example.com", boolPtr(false))
			raw, _ = os.ReadFile(storagePath)
			if string(raw) != bad {
				t.Fatalf("expected non-object/trailing JSON %q to stay untouched, got %q", bad, string(raw))
			}
		}

		// Empty email: safe no-op
		valid := `{"agy.onboarding.lastLoginUsername":"keep@example.com","agy.onboarding.lastLoginIsGcpTos":"false"}`
		if err := os.WriteFile(storagePath, []byte(valid), 0o600); err != nil {
			t.Fatal(err)
		}
		syncAntigravityAppStorageOnboarding("   ", boolPtr(true))
		raw, _ = os.ReadFile(storagePath)
		if string(raw) != valid {
			t.Fatalf("expected empty email to be no-op, got %q", string(raw))
		}
	})

	t.Run("deduplicates_symlinked_user_data_dirs_and_supports_appdata_and_xdg", func(t *testing.T) {
		tmp := t.TempDir()
		setupEnv(t, tmp)

		// APPDATA path (Windows style, also honored cross-platform when set)
		appData := filepath.Join(tmp, "Roaming")
		t.Setenv("APPDATA", appData)
		winAppDir := filepath.Join(appData, "Antigravity")
		if err := os.MkdirAll(winAppDir, 0o700); err != nil {
			t.Fatal(err)
		}
		winStorage := filepath.Join(winAppDir, "app_storage.json")
		if err := os.WriteFile(winStorage, []byte("\xef\xbb\xbf"+`{"agy.onboarding.lastLoginUsername":"old@win.test"}`), 0o600); err != nil {
			t.Fatal(err)
		}

		// Symlinked Antigravity IDE -> Antigravity under native userData parent
		var realStorage, linkDir string
		if runtime.GOOS != "windows" {
			var parentDir string
			if runtime.GOOS == "darwin" {
				parentDir = filepath.Join(tmp, "Library", "Application Support")
			} else {
				parentDir = filepath.Join(tmp, "custom-xdg")
				t.Setenv("XDG_CONFIG_HOME", parentDir)
			}
			realDir := filepath.Join(parentDir, "Antigravity")
			linkDir = filepath.Join(parentDir, "Antigravity IDE")
			if err := os.MkdirAll(realDir, 0o700); err != nil {
				t.Fatal(err)
			}
			realStorage = filepath.Join(realDir, "app_storage.json")
			if err := os.WriteFile(realStorage, []byte(`{"agy.onboarding.lastLoginUsername":"old@native.test"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(realDir, linkDir); err != nil {
				t.Skipf("symlink unsupported: %v", err)
			}

			paths := antigravityAppStoragePaths()
			if len(paths) != 2 {
				t.Fatalf("expected 2 deduplicated app_storage.json paths (APPDATA + native), got %d: %v", len(paths), paths)
			}
		}

		syncAntigravityAppStorageOnboarding("synced@example.com", boolPtr(false))

		rawWin, err := os.ReadFile(winStorage)
		if err != nil {
			t.Fatal(err)
		}
		var winDoc map[string]any
		if err := json.Unmarshal(rawWin, &winDoc); err != nil {
			t.Fatal(err)
		}
		if winDoc[appStorageOnboardingUsernameKey] != "synced@example.com" || winDoc[appStorageOnboardingGCPToSKey] != "false" {
			t.Fatalf("unexpected APPDATA app_storage.json: %+v", winDoc)
		}
		if realStorage != "" {
			rawNative, err := os.ReadFile(realStorage)
			if err != nil {
				t.Fatal(err)
			}
			var nativeDoc map[string]any
			if err := json.Unmarshal(rawNative, &nativeDoc); err != nil {
				t.Fatal(err)
			}
			if nativeDoc[appStorageOnboardingUsernameKey] != "synced@example.com" || nativeDoc[appStorageOnboardingGCPToSKey] != "false" {
				t.Fatalf("unexpected native app_storage.json: %+v", nativeDoc)
			}
			fi, err := os.Lstat(linkDir)
			if err != nil || fi.Mode()&os.ModeSymlink == 0 {
				t.Fatalf("expected %s to remain a symlink, err=%v mode=%v", linkDir, err, fi.Mode())
			}
		}
	})
}

func TestApplyJetskiOAuthAndRelaunchSyncsAppStorageAfterQuitBeforeLaunch(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("APPDATA", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("COCKPIT_DATA_DIR", filepath.Join(tmp, ".antigravity_cockpit"))
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", filepath.Join(tmp, ".antigravity_cockpit"))
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	dirs := antigravityUserDataDirs()
	if len(dirs) == 0 {
		t.Fatal("expected at least one userData dir")
	}
	appDir := dirs[0]
	if err := os.MkdirAll(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	storagePath := filepath.Join(appDir, "app_storage.json")
	if err := os.WriteFile(storagePath, []byte(`{"agy.onboarding.lastLoginUsername":"before@example.com","agy.onboarding.lastLoginIsGcpTos":"false"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	origFetch := fetchAccountOAuthFn
	origKeychain := writeGeminiKeychainFn
	origQuit := quitBeforeRelaunchFn
	origDelay := relaunchSettleDelay
	origLaunch := launchAntigravityFn
	origWait := waitLiveUserEmailFn
	t.Cleanup(func() {
		fetchAccountOAuthFn = origFetch
		writeGeminiKeychainFn = origKeychain
		quitBeforeRelaunchFn = origQuit
		relaunchSettleDelay = origDelay
		launchAntigravityFn = origLaunch
		waitLiveUserEmailFn = origWait
	})

	fetchAccountOAuthFn = func(accountID string) (*parsedOAuth, error) {
		return &parsedOAuth{
			AccessToken:  "ya29.test-switch",
			RefreshToken: "1//test-refresh",
			Email:        "Target@Example.com",
			Expiry:       time.Now().Add(45 * time.Minute),
			IsGCPToS:     boolPtr(true),
		}, nil
	}
	writeGeminiKeychainFn = func(tok *parsedOAuth) error { return nil }
	relaunchSettleDelay = 0

	var steps []string
	quitBeforeRelaunchFn = func() error {
		steps = append(steps, "quit")
		// Simulate Antigravity flushing the OLD account to app_storage.json during shutdown.
		// Onboarding sync must run AFTER quit so this stale flush is overwritten before relaunch.
		return os.WriteFile(storagePath, []byte(`{"agy.onboarding.lastLoginUsername":"flushed-on-exit@example.com","agy.onboarding.lastLoginIsGcpTos":"false","keep":"yes"}`), 0o600)
	}

	var observedUser, observedGCP, observedKeep string
	launchAntigravityFn = func() error {
		steps = append(steps, "launch")
		raw, err := os.ReadFile(storagePath)
		if err != nil {
			t.Fatalf("read app_storage.json at launch: %v", err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("unmarshal app_storage.json at launch: %v", err)
		}
		observedUser, _ = doc[appStorageOnboardingUsernameKey].(string)
		observedGCP, _ = doc[appStorageOnboardingGCPToSKey].(string)
		observedKeep, _ = doc["keep"].(string)
		return nil
	}
	waitLiveUserEmailFn = func(time.Duration) (string, error) {
		steps = append(steps, "wait")
		return "target@example.com", nil
	}

	if err := applyJetskiOAuthAndRelaunch("Target@Example.com"); err != nil {
		t.Fatalf("applyJetskiOAuthAndRelaunch failed: %v", err)
	}
	if strings.Join(steps, ",") != "quit,launch,wait" {
		t.Fatalf("unexpected step order: %v", steps)
	}
	if observedUser != "target@example.com" || observedGCP != "true" || observedKeep != "yes" {
		t.Fatalf("app_storage.json at launch = (user=%q, gcp=%q, keep=%q), want (target@example.com, true, yes)", observedUser, observedGCP, observedKeep)
	}
}

func TestFetchAccountOAuthPropagatesIsGCPToS(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmp)
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", tmp)

	rawKey := make([]byte, 32)
	if _, err := rand.Read(rawKey); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, storageKeyFile), []byte(base64.StdEncoding.EncodeToString(rawKey)), 0o600); err != nil {
		t.Fatal(err)
	}

	idx := accountsIndex{
		CurrentAccountID: "acc-gcp",
		Accounts: []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Name  string `json:"name"`
		}{
			{ID: "acc-gcp", Email: "gcp@example.com", Name: "GCP"},
			{ID: "acc-consumer", Email: "consumer@example.com", Name: "Consumer"},
		},
	}
	idxBytes, _ := json.Marshal(idx)
	if err := os.WriteFile(filepath.Join(tmp, "accounts.json"), idxBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := SaveAccountDetail(&CockpitAccountDetail{
		ID:    "acc-gcp",
		Email: "gcp@example.com",
		Token: CockpitTokenData{
			AccessToken:     "ya29.gcp",
			RefreshToken:    "1//gcp",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			IsGCPToS:        boolPtr(true),
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := SaveAccountDetail(&CockpitAccountDetail{
		ID:    "acc-consumer",
		Email: "consumer@example.com",
		Token: CockpitTokenData{
			AccessToken:     "ya29.consumer",
			RefreshToken:    "1//consumer",
			ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			IsGCPToS:        nil,
		},
	}); err != nil {
		t.Fatal(err)
	}

	tokGCP, err := fetchAccountOAuth("acc-gcp")
	if err != nil {
		t.Fatalf("fetchAccountOAuth(acc-gcp): %v", err)
	}
	if tokGCP.IsGCPToS == nil || !*tokGCP.IsGCPToS {
		t.Fatalf("expected IsGCPToS=true, got %v", tokGCP.IsGCPToS)
	}

	tokConsumer, err := fetchAccountOAuth("acc-consumer")
	if err != nil {
		t.Fatalf("fetchAccountOAuth(acc-consumer): %v", err)
	}
	if tokConsumer.IsGCPToS == nil || *tokConsumer.IsGCPToS {
		t.Fatalf("expected IsGCPToS=false for nil consumer token, got %v", tokConsumer.IsGCPToS)
	}
}

func TestApplyJetskiOAuthAndRelaunch_QuitFailureAndVerificationErrors(t *testing.T) {
	setupSeams := func(t *testing.T) {
		t.Helper()
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		t.Setenv("APPDATA", "")
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("COCKPIT_DATA_DIR", filepath.Join(tmp, ".antigravity_cockpit"))
		t.Setenv("COCKPIT_TOOLS_DATA_DIR", filepath.Join(tmp, ".antigravity_cockpit"))

		origFetch := fetchAccountOAuthFn
		origKeychain := writeGeminiKeychainFn
		origQuit := quitBeforeRelaunchFn
		origDelay := relaunchSettleDelay
		origLaunch := launchAntigravityFn
		origWait := waitLiveUserEmailFn
		t.Cleanup(func() {
			fetchAccountOAuthFn = origFetch
			writeGeminiKeychainFn = origKeychain
			quitBeforeRelaunchFn = origQuit
			relaunchSettleDelay = origDelay
			launchAntigravityFn = origLaunch
			waitLiveUserEmailFn = origWait
		})

		fetchAccountOAuthFn = func(string) (*parsedOAuth, error) {
			return &parsedOAuth{
				AccessToken:  "ya29.test-switch",
				RefreshToken: "1//test-refresh",
				Email:        "target@example.com",
				Expiry:       time.Now().Add(45 * time.Minute),
			}, nil
		}
		relaunchSettleDelay = 0
	}

	t.Run("aborts_with_ErrAntigravityStillRunning_before_keychain_and_launch", func(t *testing.T) {
		setupSeams(t)
		keychainCalled := false
		launchCalled := false
		quitBeforeRelaunchFn = func() error { return ErrAntigravityStillRunning }
		writeGeminiKeychainFn = func(*parsedOAuth) error { keychainCalled = true; return nil }
		launchAntigravityFn = func() error { launchCalled = true; return nil }
		waitLiveUserEmailFn = func(time.Duration) (string, error) { return "target@example.com", nil }

		err := applyJetskiOAuthAndRelaunch("target@example.com")
		if !errors.Is(err, ErrAntigravityStillRunning) {
			t.Fatalf("expected ErrAntigravityStillRunning, got %v", err)
		}
		if keychainCalled || launchCalled {
			t.Fatalf("must not write keychain (%v) or launch (%v) when quit failed", keychainCalled, launchCalled)
		}
	})

	t.Run("writes_keychain_after_quit_and_returns_ErrSwitchVerificationMismatch", func(t *testing.T) {
		setupSeams(t)
		var order []string
		quitBeforeRelaunchFn = func() error { order = append(order, "quit"); return nil }
		writeGeminiKeychainFn = func(*parsedOAuth) error { order = append(order, "keychain"); return nil }
		launchAntigravityFn = func() error { order = append(order, "launch"); return nil }
		waitLiveUserEmailFn = func(time.Duration) (string, error) {
			order = append(order, "wait")
			return "old@example.com", nil
		}

		err := applyJetskiOAuthAndRelaunch("target@example.com")
		if !errors.Is(err, ErrSwitchVerificationMismatch) {
			t.Fatalf("expected ErrSwitchVerificationMismatch, got %v", err)
		}
		if strings.Join(order, ",") != "quit,keychain,launch,wait" {
			t.Fatalf("step order = %v, want quit,keychain,launch,wait", order)
		}
	})

	t.Run("preserves_ErrDesktopNonInteractiveSession_from_launcher", func(t *testing.T) {
		setupSeams(t)
		quitBeforeRelaunchFn = func() error { return nil }
		writeGeminiKeychainFn = func(*parsedOAuth) error { return nil }
		launchAntigravityFn = func() error { return inspector.ErrDesktopNonInteractiveSession }
		waitLiveUserEmailFn = func(time.Duration) (string, error) { return "", nil }

		err := applyJetskiOAuthAndRelaunch("target@example.com")
		if !errors.Is(err, inspector.ErrDesktopNonInteractiveSession) {
			t.Fatalf("expected ErrDesktopNonInteractiveSession, got %v", err)
		}
	})
}

func TestAntigravityOAuthTargetPathsStrictProfilePinning(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")

	primaryDir := filepath.Join(tmp, ".gemini", "antigravity")
	if err := os.MkdirAll(primaryDir, 0o700); err != nil {
		t.Fatal(err)
	}
	profileDir := filepath.Join(tmp, ".antigravity-profiles", "work", "home", ".gemini", "antigravity")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Strict profile without MGY_ANTIGRAVITY_DATA_DIR -> empty (fail-closed, never primary).
	t.Setenv("MGY_PROFILE", "work")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	if got := antigravityOAuthTargetPaths(); len(got) != 0 {
		t.Fatalf("antigravityOAuthTargetPaths() without explicit dir = %v, want empty", got)
	}

	// Strict profile with explicit MGY_ANTIGRAVITY_DATA_DIR -> ONLY that target (never primary).
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", profileDir)
	got := antigravityOAuthTargetPaths()
	want := filepath.Join(profileDir, "antigravity-oauth-token")
	if len(got) != 1 || got[0] != want {
		t.Fatalf("antigravityOAuthTargetPaths() = %v, want [%q]", got, want)
	}
}

func TestWriteGeminiKeychainOAuthForOS_ClearsUnifiedSlotAndFlags(t *testing.T) {
	seedUnifiedArtifacts := func(t *testing.T) (tmp string, paths []string) {
		t.Helper()
		tmp = t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		t.Setenv("MGY_PROFILE", "")
		t.Setenv("MULTIGRAVITY_PROFILE", "")
		t.Setenv("MGY_STRICT_DATA_DIR", "")
		t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")
		t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
		t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
		t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

		geminiDir := filepath.Join(tmp, ".gemini")
		agDir := filepath.Join(geminiDir, "antigravity")
		if err := os.MkdirAll(agDir, 0o700); err != nil {
			t.Fatal(err)
		}
		paths = []string{
			filepath.Join(geminiDir, "antigravity-unified-session"),
			filepath.Join(geminiDir, "jetski-standalone-oauth-token-unified"),
			filepath.Join(geminiDir, "jetski-standalone-oauth-token-unified-session"),
			filepath.Join(agDir, "antigravity-oauth-token-unified"),
			filepath.Join(agDir, "antigravity-oauth-token-unified-session"),
		}
		for _, p := range paths {
			if err := os.WriteFile(p, []byte("stale-unified"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return tmp, paths
	}

	tok := &parsedOAuth{
		AccessToken:  "ya29.switch-target",
		RefreshToken: "1//switch-refresh",
		Email:        "target@example.com",
		Expiry:       time.Now().Add(45 * time.Minute),
	}

	t.Run("windows_writes_legacy_deletes_unified_and_clears_flags", func(t *testing.T) {
		_, unifiedFiles := seedUnifiedArtifacts(t)
		origWrite := winCredWriteFn
		origDelete := winCredDeleteFn
		t.Cleanup(func() {
			winCredWriteFn = origWrite
			winCredDeleteFn = origDelete
		})

		var wroteTarget, wroteUser string
		var wroteBlob []byte
		var deletedTargets []string
		winCredWriteFn = func(target, user string, blob []byte) error {
			wroteTarget = target
			wroteUser = user
			wroteBlob = append([]byte(nil), blob...)
			return nil
		}
		winCredDeleteFn = func(target string) error {
			deletedTargets = append(deletedTargets, target)
			return nil
		}

		if err := writeGeminiKeychainOAuthForOS("windows", tok); err != nil {
			t.Fatalf("writeGeminiKeychainOAuthForOS(windows) failed: %v", err)
		}
		if wroteTarget != "gemini:antigravity" || wroteUser != "antigravity" {
			t.Fatalf("wrote target/user = (%q, %q), want (gemini:antigravity, antigravity)", wroteTarget, wroteUser)
		}
		if strings.HasPrefix(string(wroteBlob), "go-keyring-base64:") || len(wroteBlob) > windowsCredMaxBlobSize {
			t.Fatalf("windows credential blob must be raw JSON <= %dB (no go-keyring-base64 prefix), got len=%d preview=%q", windowsCredMaxBlobSize, len(wroteBlob), string(wroteBlob[:min(len(wroteBlob), 32)]))
		}
		var winDoc map[string]any
		if err := json.Unmarshal(wroteBlob, &winDoc); err != nil {
			t.Fatalf("windows credential blob is not valid raw JSON: %v", err)
		}
		if winDoc["auth_method"] != "consumer" || winDoc["id_token_email"] != "target@example.com" {
			t.Fatalf("unexpected windows credential JSON: %+v", winDoc)
		}
		if len(deletedTargets) != 1 || deletedTargets[0] != "gemini:antigravity-unified" {
			t.Fatalf("deletedTargets = %v, want [gemini:antigravity-unified]", deletedTargets)
		}
		for _, p := range unifiedFiles {
			if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected stale unified file %s to be removed, stat err=%v", p, err)
			}
		}
	})

	t.Run("darwin_writes_legacy_deletes_unified_and_clears_flags", func(t *testing.T) {
		_, unifiedFiles := seedUnifiedArtifacts(t)
		origExec := macKeychainExecFn
		t.Cleanup(func() { macKeychainExecFn = origExec })

		var sawWriteLegacy, sawDeleteUnified bool
		macKeychainExecFn = func(_ time.Duration, stdin, name string, args ...string) macKeychainCmdResult {
			if name == macKeychainSecurityBin && len(args) == 1 && args[0] == "-i" && strings.Contains(stdin, `-s "gemini" -a "antigravity"`) {
				sawWriteLegacy = true
				return macKeychainCmdResult{ExitCode: 0}
			}
			if name == macKeychainSecurityBin && strings.Join(args, " ") == "delete-generic-password -s gemini -a antigravity-unified" {
				sawDeleteUnified = true
				return macKeychainCmdResult{ExitCode: 0}
			}
			t.Fatalf("unexpected macOS keychain command: %s %v stdin=%q", name, args, stdin)
			return macKeychainCmdResult{ExitCode: 1}
		}

		if err := writeGeminiKeychainOAuthForOS("darwin", tok); err != nil {
			t.Fatalf("writeGeminiKeychainOAuthForOS(darwin) failed: %v", err)
		}
		if !sawWriteLegacy || !sawDeleteUnified {
			t.Fatalf("sawWriteLegacy=%v sawDeleteUnified=%v, want both true", sawWriteLegacy, sawDeleteUnified)
		}
		for _, p := range unifiedFiles {
			if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected stale unified file %s to be removed, stat err=%v", p, err)
			}
		}
	})

	t.Run("linux_writes_secret_tool_clears_unified_and_flags", func(t *testing.T) {
		_, unifiedFiles := seedUnifiedArtifacts(t)
		origLook := linuxSecretToolLookFn
		origExec := linuxSecretToolExecFn
		t.Cleanup(func() {
			linuxSecretToolLookFn = origLook
			linuxSecretToolExecFn = origExec
		})

		linuxSecretToolLookFn = func(file string) (string, error) {
			if file == "secret-tool" {
				return "/usr/bin/secret-tool", nil
			}
			return "", errors.New("not found")
		}
		var calls []string
		var storedStdins []string
		linuxSecretToolExecFn = func(_ time.Duration, stdin, name string, args ...string) macKeychainCmdResult {
			calls = append(calls, name+" "+strings.Join(args, " "))
			if len(args) > 0 && args[0] == "store" {
				storedStdins = append(storedStdins, stdin)
			}
			return macKeychainCmdResult{ExitCode: 0}
		}

		if err := writeGeminiKeychainOAuthForOS("linux", tok); err != nil {
			t.Fatalf("writeGeminiKeychainOAuthForOS(linux) failed: %v", err)
		}
		joined := strings.Join(calls, "\n")
		if !strings.Contains(joined, "secret-tool store") ||
			!strings.Contains(joined, "secret-tool clear service gemini username antigravity-unified") ||
			!strings.Contains(joined, "secret-tool clear service gemini account antigravity-unified") {
			t.Fatalf("unexpected secret-tool calls:\n%s", joined)
		}
		for _, payload := range storedStdins {
			if strings.HasPrefix(payload, "go-keyring-base64:") {
				t.Fatalf("linux secret-tool payload must be raw JSON (no macOS base64 prefix), got %q", payload)
			}
			var doc map[string]any
			if err := json.Unmarshal([]byte(payload), &doc); err != nil {
				t.Fatalf("linux secret-tool payload invalid JSON: %v", err)
			}
		}
		for _, p := range unifiedFiles {
			if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("expected stale unified file %s to be removed, stat err=%v", p, err)
			}
		}
	})

	t.Run("skips_symlink_unified_flag_without_deleting_target", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		geminiDir := filepath.Join(tmp, ".gemini")
		if err := os.MkdirAll(geminiDir, 0o700); err != nil {
			t.Fatal(err)
		}
		outsideTarget := filepath.Join(tmp, "keep-me.txt")
		if err := os.WriteFile(outsideTarget, []byte("precious"), 0o600); err != nil {
			t.Fatal(err)
		}
		flagLink := filepath.Join(geminiDir, "antigravity-unified-session")
		if err := os.Symlink(outsideTarget, flagLink); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}

		if err := clearAntigravityUnifiedSessionFiles(); err != nil {
			t.Fatalf("clearAntigravityUnifiedSessionFiles failed: %v", err)
		}
		if raw, err := os.ReadFile(outsideTarget); err != nil || string(raw) != "precious" {
			t.Fatalf("symlink target was modified or deleted: err=%v body=%q", err, string(raw))
		}
	})
}

func TestWriteJetskiOAuthFile_UnifiedWritesUnifiedSlotFiles(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("MGY_PROFILE", "")
	t.Setenv("MULTIGRAVITY_PROFILE", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MULTIGRAVITY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")

	agDir := filepath.Join(tmp, ".gemini", "antigravity")
	if err := os.MkdirAll(agDir, 0o700); err != nil {
		t.Fatal(err)
	}

	tok := &parsedOAuth{
		AccessToken:  "ya29.unified-access",
		RefreshToken: "1//unified-refresh",
		Email:        "unified@example.com",
		Expiry:       time.Now().Add(45 * time.Minute),
		Unified:      true,
	}
	if err := writeJetskiOAuthFile(tok); err != nil {
		t.Fatalf("writeJetskiOAuthFile(unified) failed: %v", err)
	}

	for _, p := range []string{
		filepath.Join(tmp, ".gemini", "jetski-standalone-oauth-token-unified"),
		filepath.Join(agDir, "antigravity-oauth-token-unified"),
	} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("expected unified token file %s: %v", p, err)
		}
		if !strings.Contains(string(raw), `"unified":true`) || !strings.Contains(string(raw), `"unified@example.com"`) {
			t.Fatalf("unexpected unified token payload in %s: %s", p, string(raw))
		}
	}
	for _, flag := range []string{
		filepath.Join(tmp, ".gemini", "jetski-standalone-oauth-token-unified-session"),
		filepath.Join(agDir, "antigravity-oauth-token-unified-session"),
	} {
		if _, err := os.Stat(flag); err != nil {
			t.Fatalf("expected unified session flag %s: %v", flag, err)
		}
	}
}

func TestWriteGeminiKeychainOAuthForOS_UnifiedSlotWritesAndMarksFlag(t *testing.T) {
	tok := &parsedOAuth{
		AccessToken:  "ya29.unified-access",
		RefreshToken: "1//unified-refresh",
		Email:        "unified@example.com",
		Expiry:       time.Now().Add(45 * time.Minute),
		AuthMethod:   "consumer",
		Scope:        antigravityUnifiedScope,
		Unified:      true,
	}

	t.Run("windows_writes_raw_json_to_unified_slot_and_marks_flag", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)

		origWrite := winCredWriteFn
		origDelete := winCredDeleteFn
		t.Cleanup(func() {
			winCredWriteFn = origWrite
			winCredDeleteFn = origDelete
		})

		var wroteTarget, wroteUser string
		var wroteBlob []byte
		var deletedTargets []string
		winCredWriteFn = func(target, user string, blob []byte) error {
			wroteTarget = target
			wroteUser = user
			wroteBlob = append([]byte(nil), blob...)
			return nil
		}
		winCredDeleteFn = func(target string) error {
			deletedTargets = append(deletedTargets, target)
			return nil
		}

		if err := writeGeminiKeychainOAuthForOS("windows", tok); err != nil {
			t.Fatalf("writeGeminiKeychainOAuthForOS(windows, unified) failed: %v", err)
		}
		if wroteTarget != "gemini:antigravity-unified" || wroteUser != "antigravity-unified" {
			t.Fatalf("wrote target/user = (%q, %q), want (gemini:antigravity-unified, antigravity-unified)", wroteTarget, wroteUser)
		}
		if len(deletedTargets) != 0 {
			t.Fatalf("did not expect deletions on unified write, got %v", deletedTargets)
		}
		if strings.HasPrefix(string(wroteBlob), "go-keyring-base64:") {
			t.Fatalf("windows unified blob must be raw JSON, got %q", string(wroteBlob))
		}
		var doc map[string]any
		if err := json.Unmarshal(wroteBlob, &doc); err != nil {
			t.Fatalf("windows unified blob invalid JSON: %v", err)
		}
		if doc["unified"] != true || doc["auth_method"] != "consumer" || doc["id_token_email"] != "unified@example.com" {
			t.Fatalf("unexpected unified doc: %+v", doc)
		}
		tokObj, _ := doc["token"].(map[string]any)
		if tokObj == nil || tokObj["scope"] != antigravityUnifiedScope {
			t.Fatalf("expected scope=%q in unified token, got %+v", antigravityUnifiedScope, tokObj)
		}
		if _, err := os.Stat(filepath.Join(tmp, ".gemini", "antigravity-unified-session")); err != nil {
			t.Fatalf("expected unified session flag file: %v", err)
		}
	})

	t.Run("windows_unified_flag_failure_rolls_back_credential", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		// Block flag creation by placing a directory at ~/.gemini/antigravity-unified-session.
		if err := os.MkdirAll(filepath.Join(tmp, ".gemini", "antigravity-unified-session"), 0o700); err != nil {
			t.Fatal(err)
		}

		origWrite := winCredWriteFn
		origDelete := winCredDeleteFn
		t.Cleanup(func() {
			winCredWriteFn = origWrite
			winCredDeleteFn = origDelete
		})

		var rolledBack []string
		winCredWriteFn = func(string, string, []byte) error { return nil }
		winCredDeleteFn = func(target string) error {
			rolledBack = append(rolledBack, target)
			return nil
		}

		if err := writeGeminiKeychainOAuthForOS("windows", tok); err == nil {
			t.Fatal("expected error when unified session flag cannot be created")
		}
		if len(rolledBack) != 1 || rolledBack[0] != "gemini:antigravity-unified" {
			t.Fatalf("expected rollback delete of gemini:antigravity-unified, got %v", rolledBack)
		}
	})

	t.Run("darwin_writes_base64_to_unified_slot_and_marks_flag", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)

		origExec := macKeychainExecFn
		t.Cleanup(func() { macKeychainExecFn = origExec })

		var sawWriteUnified bool
		macKeychainExecFn = func(_ time.Duration, stdin, name string, args ...string) macKeychainCmdResult {
			if name == macKeychainSecurityBin && len(args) == 1 && args[0] == "-i" && strings.Contains(stdin, `-s "gemini" -a "antigravity-unified"`) {
				sawWriteUnified = true
				return macKeychainCmdResult{ExitCode: 0}
			}
			t.Fatalf("unexpected macOS keychain command: %s %v stdin=%q", name, args, stdin)
			return macKeychainCmdResult{ExitCode: 1}
		}

		if err := writeGeminiKeychainOAuthForOS("darwin", tok); err != nil {
			t.Fatalf("writeGeminiKeychainOAuthForOS(darwin, unified) failed: %v", err)
		}
		if !sawWriteUnified {
			t.Fatal("expected write to gemini/antigravity-unified on darwin")
		}
		if _, err := os.Stat(filepath.Join(tmp, ".gemini", "antigravity-unified-session")); err != nil {
			t.Fatalf("expected unified session flag file: %v", err)
		}
	})
}

func TestWaitLiveUserEmail_DetectsSignedOutReauthRequired(t *testing.T) {
	origQuery := queryLiveUserEmailFn
	origDiscover := discoverProcessLSCandidatesFn
	origWindow := reauthConfirmWindow
	origInterval := waitLiveUserPollInterval
	t.Cleanup(func() {
		queryLiveUserEmailFn = origQuery
		discoverProcessLSCandidatesFn = origDiscover
		reauthConfirmWindow = origWindow
		waitLiveUserPollInterval = origInterval
		invalidateLanguageServerCache()
	})

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "")
	t.Setenv("MGY_ANTIGRAVITY_DATA_DIR", "")
	t.Setenv("MGY_STRICT_DATA_DIR", "")
	t.Setenv("MGY_PROFILE", "")

	reauthConfirmWindow = 30 * time.Millisecond
	waitLiveUserPollInterval = 10 * time.Millisecond

	t.Run("persistent_signed_out_returns_ErrSwitchReauthRequired_even_with_bad_sibling_port", func(t *testing.T) {
		invalidateLanguageServerCache()
		discoverProcessLSCandidatesFn = func() ([]lsEndpointCandidate, error) {
			return []lsEndpointCandidate{
				{Port: 51001, CSRF: "ok-csrf"},
				{Port: 51002, CSRF: "ok-csrf"},
			}, nil
		}
		queryLiveUserEmailFn = func(port int, _ string) (string, error) {
			if port == 51001 {
				return "", ErrNoSignedInUser
			}
			return "", errors.New("tls: first record does not look like a TLS handshake")
		}

		_, err := waitLiveUserEmail(300 * time.Millisecond)
		if !errors.Is(err, ErrSwitchReauthRequired) {
			t.Fatalf("waitLiveUserEmail() err = %v, want ErrSwitchReauthRequired", err)
		}
	})

	t.Run("transient_signed_out_during_boot_recovers_to_email", func(t *testing.T) {
		invalidateLanguageServerCache()
		reauthConfirmWindow = 120 * time.Millisecond
		discoverProcessLSCandidatesFn = func() ([]lsEndpointCandidate, error) {
			return []lsEndpointCandidate{{Port: 51003, CSRF: "ok-csrf"}}, nil
		}
		polls := 0
		queryLiveUserEmailFn = func(int, string) (string, error) {
			polls++
			if polls <= 2 {
				return "", ErrNoSignedInUser
			}
			return "recovered@example.com", nil
		}

		email, err := waitLiveUserEmail(300 * time.Millisecond)
		if err != nil {
			t.Fatalf("waitLiveUserEmail() unexpected err = %v", err)
		}
		if email != "recovered@example.com" {
			t.Fatalf("waitLiveUserEmail() = %q, want recovered@example.com", email)
		}
	})

	t.Run("applyJetskiOAuthAndRelaunch_propagates_ErrSwitchReauthRequired", func(t *testing.T) {
		origFetch := fetchAccountOAuthFn
		origQuit := quitBeforeRelaunchFn
		origWrite := writeGeminiKeychainFn
		origLaunch := launchAntigravityFn
		origWait := waitLiveUserEmailFn
		origSettle := relaunchSettleDelay
		t.Cleanup(func() {
			fetchAccountOAuthFn = origFetch
			quitBeforeRelaunchFn = origQuit
			writeGeminiKeychainFn = origWrite
			launchAntigravityFn = origLaunch
			waitLiveUserEmailFn = origWait
			relaunchSettleDelay = origSettle
		})

		relaunchSettleDelay = 0
		fetchAccountOAuthFn = func(string) (*parsedOAuth, error) {
			return &parsedOAuth{
				AccessToken:  "ya29.test",
				RefreshToken: "1//test",
				Email:        "target@example.com",
				Expiry:       time.Now().Add(time.Hour),
			}, nil
		}
		quitBeforeRelaunchFn = func() error { return nil }
		writeGeminiKeychainFn = func(*parsedOAuth) error { return nil }
		launchAntigravityFn = func() error { return nil }
		waitLiveUserEmailFn = func(time.Duration) (string, error) {
			return "", ErrSwitchReauthRequired
		}

		err := applyJetskiOAuthAndRelaunch("target@example.com")
		if !errors.Is(err, ErrSwitchReauthRequired) {
			t.Fatalf("applyJetskiOAuthAndRelaunch() err = %v, want ErrSwitchReauthRequired", err)
		}
	})
}

func TestApplyJetskiOAuthAndRelaunch_PreservesCockpitUnifiedOnMetadataIncompleteWSFallback(t *testing.T) {
	origFetch := fetchAccountOAuthFn
	origQuit := quitBeforeRelaunchFn
	origWrite := writeGeminiKeychainFn
	origLaunch := launchAntigravityFn
	origWait := waitLiveUserEmailFn
	origSettle := relaunchSettleDelay
	t.Cleanup(func() {
		fetchAccountOAuthFn = origFetch
		quitBeforeRelaunchFn = origQuit
		writeGeminiKeychainFn = origWrite
		launchAntigravityFn = origLaunch
		waitLiveUserEmailFn = origWait
		relaunchSettleDelay = origSettle
	})
	relaunchSettleDelay = 0
	quitBeforeRelaunchFn = func() error { return nil }
	launchAntigravityFn = func() error { return nil }

	t.Run("preserves_active_unified_session_when_ws_payload_lacks_metadata", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, ".config"))

		geminiDir := filepath.Join(tmp, ".gemini")
		cliDir := filepath.Join(geminiDir, "antigravity-cli")
		if err := os.MkdirAll(cliDir, 0o700); err != nil {
			t.Fatal(err)
		}
		unifiedFlag := filepath.Join(geminiDir, "antigravity-unified-session")
		cliUnifiedTok := filepath.Join(cliDir, "antigravity-oauth-token-unified")
		cliUnifiedFlag := filepath.Join(cliDir, "antigravity-oauth-token-unified-session")
		for _, p := range []string{unifiedFlag, cliUnifiedTok, cliUnifiedFlag} {
			if err := os.WriteFile(p, []byte("cockpit-unified"), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		keychainWriteCalls := 0
		writeGeminiKeychainFn = func(*parsedOAuth) error {
			keychainWriteCalls++
			return nil
		}
		fetchAccountOAuthFn = func(string) (*parsedOAuth, error) {
			return &parsedOAuth{
				AccessToken:            "ya29.ws-minimal",
				RefreshToken:           "1//ws-minimal",
				Email:                  "unified@gmail.com",
				Expiry:                 time.Now().Add(time.Hour),
				AuthMethod:             "consumer",
				Unified:                false,
				AuthMetadataIncomplete: true,
			}, nil
		}
		waitLiveUserEmailFn = func(time.Duration) (string, error) {
			return "unified@gmail.com", nil
		}

		if err := applyJetskiOAuthAndRelaunch("unified@gmail.com"); err != nil {
			t.Fatalf("applyJetskiOAuthAndRelaunch() error = %v", err)
		}
		if keychainWriteCalls != 0 {
			t.Fatalf("expected 0 keychain overwrites when preserving Cockpit unified session, got %d", keychainWriteCalls)
		}
		for _, p := range []string{unifiedFlag, cliUnifiedTok, cliUnifiedFlag} {
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("expected Cockpit-written unified artifact %s to remain intact, err=%v", p, err)
			}
		}
	})

	t.Run("writes_legacy_keychain_when_no_unified_session_flag_exists", func(t *testing.T) {
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, ".config"))

		keychainWriteCalls := 0
		writeGeminiKeychainFn = func(*parsedOAuth) error {
			keychainWriteCalls++
			return nil
		}
		fetchAccountOAuthFn = func(string) (*parsedOAuth, error) {
			return &parsedOAuth{
				AccessToken:            "ya29.ws-legacy",
				RefreshToken:           "1//ws-legacy",
				Email:                  "legacy@gmail.com",
				Expiry:                 time.Now().Add(time.Hour),
				AuthMethod:             "consumer",
				Unified:                false,
				AuthMetadataIncomplete: true,
			}, nil
		}
		waitLiveUserEmailFn = func(time.Duration) (string, error) {
			return "legacy@gmail.com", nil
		}

		if err := applyJetskiOAuthAndRelaunch("legacy@gmail.com"); err != nil {
			t.Fatalf("applyJetskiOAuthAndRelaunch() error = %v", err)
		}
		if keychainWriteCalls != 1 {
			t.Fatalf("expected 1 legacy keychain write when unified flag is absent, got %d", keychainWriteCalls)
		}
	})
}

func TestParseJetskiOAuth_ClassifiesUnifiedFromIDTokenAud(t *testing.T) {
	cloudID, _ := getGoogleCloudOAuthCredentials()
	consumerID, _ := getGoogleOAuthCredentials()

	unifiedJWT := makeTestJWTWithAud("unified@gmail.com", cloudID)
	tok, err := parseJetskiOAuth("ya29.u-access 1//u-refresh " + unifiedJWT)
	if err != nil {
		t.Fatalf("parseJetskiOAuth(unified) error = %v", err)
	}
	if !tok.Unified || tok.Scope != antigravityUnifiedScope || tok.AuthMethod != "consumer" {
		t.Fatalf("expected unified classification from cloud JWT aud, got %+v", tok)
	}

	consumerJWT := makeTestJWTWithAud("legacy@gmail.com", consumerID)
	tok2, err := parseJetskiOAuth("ya29.c-access 1//c-refresh " + consumerJWT)
	if err != nil {
		t.Fatalf("parseJetskiOAuth(consumer) error = %v", err)
	}
	if tok2.Unified || tok2.AuthMethod != "consumer" {
		t.Fatalf("expected consumer classification from consumer JWT aud, got %+v", tok2)
	}
}
