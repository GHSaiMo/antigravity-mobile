package cockpit

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSQLiteQuote(t *testing.T) {
	if got := sqliteQuote("a'b"); got != "'a''b'" {
		t.Fatalf("sqliteQuote = %q", got)
	}
	if got := sqliteQuote("a\x00b'c"); got != "'ab''c'" {
		t.Fatalf("sqliteQuote with null byte = %q, want 'ab''c'", got)
	}
}

func TestIsSafeProxyURL(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:7890",
		"https://proxy.example.com:8080",
		"socks5://127.0.0.1:1080",
		"socks5h://localhost:1080",
	}
	for _, v := range valid {
		if !isSafeProxyURL(v) {
			t.Errorf("expected %q to be safe proxy URL", v)
		}
	}
	invalid := []string{
		"",
		"ftp://127.0.0.1",
		"javascript:alert(1)",
		"http://127.0.0.1\nmalicious",
		"http://127.0.0.1\r\nmalicious",
		"http://",
		"just-a-string",
	}
	for _, inv := range invalid {
		if isSafeProxyURL(inv) {
			t.Errorf("expected %q to be unsafe proxy URL", inv)
		}
	}
}

func TestValidateSQLiteKey(t *testing.T) {
	validKeys := []string{
		"antigravityAuthStatus",
		"antigravityUnifiedStateSync.userStatus",
		"history.recentlyOpenedPathsList",
		"item_123",
		"my-key",
	}
	for _, k := range validKeys {
		if err := validateSQLiteKey(k); err != nil {
			t.Errorf("expected valid key %q, got error: %v", k, err)
		}
	}

	invalidKeys := []string{
		"key'; DROP TABLE ItemTable; --",
		"key OR 1=1",
		"key\"--",
		"key with spaces",
		"key\nnewline",
	}
	for _, k := range invalidKeys {
		if err := validateSQLiteKey(k); err == nil {
			t.Errorf("expected error for malicious key %q, got nil", k)
		}
	}
}

func TestExecSQLiteDatabaseValidation(t *testing.T) {
	// Attempting to run on arbitrary file like /etc/passwd or script.sh must be rejected
	if err := execSQLite("/etc/passwd", "SELECT 1;"); err == nil {
		t.Errorf("expected error for non-sqlite db extension, got nil")
	}
	if err := execSQLite("/tmp/script.sh", "SELECT 1;"); err == nil {
		t.Errorf("expected error for non-sqlite db extension, got nil")
	}
}

func TestClearStaleAntigravityIdentity(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not available")
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", "")

	// Seed the first state.vscdb location the code under test will look at. The location is
	// platform-specific (macOS: Library/Application Support, Linux: ~/.config), so ask for it.
	paths := antigravityStateDBPaths()
	if len(paths) == 0 {
		t.Fatal("expected at least one state.vscdb path")
	}
	dbPath := paths[0]
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatal(err)
	}

	sql := `CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value BLOB);
INSERT INTO ItemTable(key, value) VALUES
 ('antigravityAuthStatus', '{"email":"old@example.com"}'),
 ('antigravityUnifiedStateSync.userStatus', 'stale-status'),
 ('history.recentlyOpenedPathsList', 'keep-me');`
	if out, err := exec.Command("sqlite3", dbPath, sql).CombinedOutput(); err != nil {
		t.Fatalf("seed sqlite: %v (%s)", err, out)
	}

	clearStaleAntigravityIdentity()

	out, err := exec.Command("sqlite3", dbPath, "SELECT key FROM ItemTable ORDER BY key;").Output()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.ReplaceAll(string(out), "\r\n", "\n")
	if got != "history.recentlyOpenedPathsList\n" {
		t.Fatalf("remaining keys = %q, want only history.recentlyOpenedPathsList", got)
	}
}

func TestSyncLegacyBindAccount(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmp)

	path := filepath.Join(tmp, "antigravity_legacy_instances.json")
	if err := os.WriteFile(path, []byte(`{
  "instances": [],
  "defaultSettings": {
    "bindAccountId": "old-id",
    "launchMode": "app"
  }
}`), 0644); err != nil {
		t.Fatal(err)
	}

	syncLegacyBindAccount("new-id")

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	ds := doc["defaultSettings"].(map[string]any)
	if ds["bindAccountId"] != "new-id" {
		t.Fatalf("bindAccountId = %v", ds["bindAccountId"])
	}
	if ds["launchMode"] != "app" {
		t.Fatalf("launchMode should be preserved, got %v", ds["launchMode"])
	}
}

func TestEnsureAntigravityStateDBs(t *testing.T) {
	// execSQLite shells out to sqlite3 or python; skip on machines that have neither.
	hasSQLite := false
	for _, bin := range []string{"sqlite3", "python", "python3"} {
		if _, err := exec.LookPath(bin); err == nil {
			hasSQLite = true
			break
		}
	}
	if !hasSQLite {
		t.Skip("neither sqlite3 nor python available")
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", "")

	// On macOS the IDE symlink is only created next to an existing Antigravity dir.
	macAgDir := filepath.Join(tmp, "Library", "Application Support", "Antigravity")
	if runtime.GOOS == "darwin" {
		_ = os.MkdirAll(macAgDir, 0755)
	}

	ensureAntigravityStateDBs()

	// Every platform-specific state.vscdb location must have been initialized.
	paths := antigravityStateDBPaths()
	if len(paths) == 0 {
		t.Fatal("expected at least one state.vscdb path")
	}
	for _, dbPath := range paths {
		if _, err := os.Stat(dbPath); err != nil {
			t.Fatalf("expected state.vscdb to be created at %s, got: %v", dbPath, err)
		}
	}

	// On macOS, verify Antigravity IDE symlink or dir is created
	if runtime.GOOS == "darwin" {
		ideDir := filepath.Join(tmp, "Library", "Application Support", "Antigravity IDE")
		if _, err := os.Stat(ideDir); err != nil {
			t.Fatalf("expected Antigravity IDE directory/symlink to exist at %s: %v", ideDir, err)
		}
	}
}

func TestInjectAccountToAntigravityStateDB_UpdatesExistingIdentityKeys(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not available")
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", "")

	paths := antigravityStateDBPaths()
	if len(paths) == 0 {
		t.Fatal("expected at least one state.vscdb path")
	}
	dbPath := paths[0]
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		t.Fatal(err)
	}

	oldOAuth := append(
		CreateUnifiedTopicEntry("oauthTokenInfoSentinelKey", CreateOAuthInfoWithMetadata("ya29.old-token", "1//old-refresh", 1900000000, false, "")),
		CreateUnifiedTopicEntry("otherOAuthKey", []byte("keep-oauth-meta"))...,
	)
	oldUserStatus := append(
		CreateUnifiedTopicEntry("userStatusSentinelKey", CreateMinimalUserStatusPayload("old@example.com")),
		CreateUnifiedTopicEntry("otherUserKey", []byte("keep-user-meta"))...,
	)
	oldAuthJSON := `{"email":"old@example.com","name":"Old Name","apiKey":"ya29.old-token","userStatusProtoBinaryBase64":"b2xk","extraFlag":true}`

	seedSQL := "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT);\n" +
		"INSERT INTO ItemTable(key, value) VALUES ('antigravityUnifiedStateSync.oauthToken', " + sqliteQuote(base64.StdEncoding.EncodeToString(oldOAuth)) + ");\n" +
		"INSERT INTO ItemTable(key, value) VALUES ('antigravityUnifiedStateSync.userStatus', " + sqliteQuote(base64.StdEncoding.EncodeToString(oldUserStatus)) + ");\n" +
		"INSERT INTO ItemTable(key, value) VALUES ('antigravityAuthStatus', " + sqliteQuote(oldAuthJSON) + ");\n"
	if out, err := exec.Command("sqlite3", dbPath, seedSQL).CombinedOutput(); err != nil {
		t.Fatalf("seed sqlite: %v (%s)", err, out)
	}

	newName := "New Account"
	newAcc := &CockpitAccountDetail{
		ID:    "acc-new",
		Email: "new@example.com",
		Name:  &newName,
		Token: CockpitTokenData{
			AccessToken:     "ya29.new-token",
			RefreshToken:    "1//new-refresh",
			ExpiryTimestamp: 2000000000,
		},
	}
	if err := InjectAccountToAntigravityStateDB(newAcc); err != nil {
		t.Fatalf("InjectAccountToAntigravityStateDB failed: %v", err)
	}

	// 1. Verify oauthToken updated and unrelated entry preserved
	oauthB64, err := querySQLite(dbPath, "SELECT value FROM ItemTable WHERE key = 'antigravityUnifiedStateSync.oauthToken';")
	if err != nil || oauthB64 == "" {
		t.Fatalf("query oauthToken: val=%q err=%v", oauthB64, err)
	}
	oauthBytes, err := base64.StdEncoding.DecodeString(oauthB64)
	if err != nil {
		t.Fatalf("decode oauthToken: %v", err)
	}
	if !bytes.Contains(oauthBytes, []byte("otherOAuthKey")) {
		t.Fatalf("expected unrelated oauth topic entry otherOAuthKey to be preserved")
	}
	if bytes.Contains(oauthBytes, []byte(base64.StdEncoding.EncodeToString(CreateOAuthInfoWithMetadata("ya29.old-token", "1//old-refresh", 1900000000, false, "")))) {
		t.Fatalf("expected old oauthToken payload to be replaced")
	}
	expectedNewOAuth := CreateOAuthInfoWithMetadata("ya29.new-token", "1//new-refresh", 2000000000, false, "")
	if !bytes.Contains(oauthBytes, []byte(base64.StdEncoding.EncodeToString(expectedNewOAuth))) {
		t.Fatalf("expected new oauthToken payload to be present")
	}

	// 2. Verify userStatus updated (even though row already existed) and unrelated entry preserved
	userB64, err := querySQLite(dbPath, "SELECT value FROM ItemTable WHERE key = 'antigravityUnifiedStateSync.userStatus';")
	if err != nil || userB64 == "" {
		t.Fatalf("query userStatus: val=%q err=%v", userB64, err)
	}
	userBytes, err := base64.StdEncoding.DecodeString(userB64)
	if err != nil {
		t.Fatalf("decode userStatus: %v", err)
	}
	if !bytes.Contains(userBytes, []byte("otherUserKey")) {
		t.Fatalf("expected unrelated userStatus entry otherUserKey to be preserved")
	}
	oldUserPayloadB64 := base64.StdEncoding.EncodeToString(CreateMinimalUserStatusPayload("old@example.com"))
	if bytes.Contains(userBytes, []byte(oldUserPayloadB64)) {
		t.Fatalf("expected stale old userStatusSentinelKey to be replaced")
	}
	newUserPayloadB64 := base64.StdEncoding.EncodeToString(CreateMinimalUserStatusPayload("new@example.com"))
	if !bytes.Contains(userBytes, []byte(newUserPayloadB64)) {
		t.Fatalf("expected new userStatusSentinelKey to be written")
	}

	// 3. Verify existing legacy antigravityAuthStatus updated in-place while preserving extra fields
	authRaw, err := querySQLite(dbPath, "SELECT value FROM ItemTable WHERE key = 'antigravityAuthStatus';")
	if err != nil || authRaw == "" {
		t.Fatalf("query antigravityAuthStatus: val=%q err=%v", authRaw, err)
	}
	var authDoc map[string]any
	if err := json.Unmarshal([]byte(authRaw), &authDoc); err != nil {
		t.Fatalf("unmarshal updated antigravityAuthStatus: %v (%s)", err, authRaw)
	}
	if authDoc["email"] != "new@example.com" || authDoc["apiKey"] != "ya29.new-token" || authDoc["name"] != "New Account" {
		t.Fatalf("unexpected updated antigravityAuthStatus: %+v", authDoc)
	}
	if authDoc["userStatusProtoBinaryBase64"] != newUserPayloadB64 {
		t.Fatalf("userStatusProtoBinaryBase64 = %v, want %s", authDoc["userStatusProtoBinaryBase64"], newUserPayloadB64)
	}
	if authDoc["extraFlag"] != true {
		t.Fatalf("expected extraFlag to be preserved, got %v", authDoc["extraFlag"])
	}

	// 4. Verify antigravityOnboarding flag is set
	onb, _ := querySQLite(dbPath, "SELECT value FROM ItemTable WHERE key = 'antigravityOnboarding';")
	if strings.TrimSpace(onb) != "true" {
		t.Fatalf("antigravityOnboarding = %q, want true", onb)
	}
}

func TestInjectAccountToAntigravityStateDB_DoesNotCreateLegacyAuthStatusWhenAbsent(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not available")
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", "")

	acc := &CockpitAccountDetail{
		ID:    "acc-v2",
		Email: "v2@example.com",
		Token: CockpitTokenData{
			AccessToken:     "ya29.v2-token",
			RefreshToken:    "1//v2-refresh",
			ExpiryTimestamp: 2000000000,
		},
	}
	if err := InjectAccountToAntigravityStateDB(acc); err != nil {
		t.Fatalf("InjectAccountToAntigravityStateDB failed: %v", err)
	}

	paths := antigravityStateDBPaths()
	authCount, err := querySQLite(paths[0], "SELECT COUNT(*) FROM ItemTable WHERE key = 'antigravityAuthStatus';")
	if err != nil {
		t.Fatalf("query antigravityAuthStatus count: %v", err)
	}
	if authCount != "0" {
		t.Fatalf("expected antigravityAuthStatus to remain absent on Antigravity 2.0 DB, got count=%q", authCount)
	}
}

func TestInjectAccountToAntigravityStateDB_ClearsIDEAuthSyncKey(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not available")
	}

	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", "")

	paths := antigravityStateDBPaths()
	dbPath := paths[0]
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		t.Fatal(err)
	}

	seedSQL := "CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT);\n" +
		"INSERT INTO ItemTable(key, value) VALUES (" + sqliteQuote(antigravityIDEAuthSyncKey) + ", 'encrypted-stale-auth-sync');\n" +
		"INSERT INTO ItemTable(key, value) VALUES ('unrelated.keep', 'yes');\n"
	if out, err := exec.Command("sqlite3", dbPath, seedSQL).CombinedOutput(); err != nil {
		t.Fatalf("seed sqlite: %v (%s)", err, out)
	}

	acc := &CockpitAccountDetail{
		ID:    "acc-ide",
		Email: "ide@example.com",
		Token: CockpitTokenData{
			AccessToken:     "ya29.ide-token",
			RefreshToken:    "1//ide-refresh",
			ExpiryTimestamp: 2000000000,
		},
	}
	if err := InjectAccountToAntigravityStateDB(acc); err != nil {
		t.Fatalf("InjectAccountToAntigravityStateDB failed: %v", err)
	}

	cnt, err := querySQLite(dbPath, "SELECT COUNT(*) FROM ItemTable WHERE key = "+sqliteQuote(antigravityIDEAuthSyncKey)+";")
	if err != nil {
		t.Fatalf("query authSync count: %v", err)
	}
	if cnt != "0" {
		t.Fatalf("expected antigravity.authSync key to be cleared, got count=%q", cnt)
	}
	keep, err := querySQLite(dbPath, "SELECT value FROM ItemTable WHERE key = 'unrelated.keep';")
	if err != nil || keep != "yes" {
		t.Fatalf("expected unrelated.keep to survive, got val=%q err=%v", keep, err)
	}
}

func TestSyncCockpitLocalState_UpdatesModernSQLiteRegistriesAndRollback(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 not available")
	}

	tmp := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmp)
	invalidateModernAccountIndexCache()
	t.Cleanup(invalidateModernAccountIndexCache)

	// 1. Seed Cockpit Tools v1.4+ antigravity_accounts.sqlite
	accDB := filepath.Join(tmp, modernAccountsIndexName)
	accSQL := `
CREATE TABLE summaries (
	source INTEGER NOT NULL, position INTEGER NOT NULL,
	account_id TEXT NOT NULL, email TEXT NOT NULL, name TEXT,
	created_at INTEGER NOT NULL, last_used INTEGER NOT NULL,
	plan_type TEXT, subscription_active_until TEXT,
	provider_login TEXT, provider_user_id TEXT, payload TEXT,
	PRIMARY KEY(source,position)
);
CREATE TABLE account_index_state (
	singleton INTEGER PRIMARY KEY CHECK(singleton=1),
	state TEXT NOT NULL
);
INSERT INTO summaries(source, position, account_id, email, name, created_at, last_used) VALUES
 (0, 0, 'acc-1', 'one@example.com', 'One', 1000, 1000),
 (0, 1, 'acc-2', 'two@example.com', 'Two', 1000, 1000);
INSERT INTO account_index_state(singleton, state) VALUES (1, '{"source":0,"version":"2.0","current_id":"acc-1","complete":true}');
`
	if out, err := exec.Command("sqlite3", accDB, accSQL).CombinedOutput(); err != nil {
		t.Fatalf("seed antigravity_accounts.sqlite: %v (%s)", err, out)
	}

	// 2. Seed Cockpit Tools v1.6+ instance_registry.sqlite with both desktop and IDE registries
	instDB := filepath.Join(tmp, cockpitInstanceRegistryDBName)
	instSQL := `
CREATE TABLE instance_registry (
	registry TEXT PRIMARY KEY, active INTEGER NOT NULL, state TEXT NOT NULL
);
INSERT INTO instance_registry(registry, active, state) VALUES
 ('antigravity_legacy_instances.json', 1, '{"active":true,"revision":12,"defaults":{"bindAccountId":"acc-1","followLocalAccount":true,"launchMode":"app","extraArgs":"--foo"}}'),
 ('instances.json', 1, '{"active":true,"revision":4,"defaults":{"bindAccountId":"acc-1","followLocalAccount":false,"launchMode":"app"}}');
`
	if out, err := exec.Command("sqlite3", instDB, instSQL).CombinedOutput(); err != nil {
		t.Fatalf("seed instance_registry.sqlite: %v (%s)", err, out)
	}

	if prev := getLegacyBindAccount(); prev != "acc-1" {
		t.Fatalf("initial getLegacyBindAccount() = %q, want acc-1", prev)
	}

	if err := SyncCockpitLocalState("acc-2", "two@example.com"); err != nil {
		t.Fatalf("SyncCockpitLocalState failed: %v", err)
	}

	// Verify antigravity_accounts.sqlite current_id and summaries.last_used updated
	accStateRaw, err := querySQLite(accDB, accountIndexStateSQL)
	if err != nil {
		t.Fatalf("query account_index_state: %v", err)
	}
	accState, err := decodeJSONMapUseNumber(accStateRaw)
	if err != nil {
		t.Fatalf("decode account_index_state: %v (%s)", err, accStateRaw)
	}
	if accState["current_id"] != "acc-2" || accState["version"] != "2.0" {
		t.Fatalf("unexpected account_index_state: %+v", accState)
	}
	lastUsedRaw, err := querySQLite(accDB, "SELECT last_used FROM summaries WHERE source = 0 AND account_id = 'acc-2';")
	if err != nil || lastUsedRaw == "" || lastUsedRaw == "1000" {
		t.Fatalf("expected acc-2 summaries.last_used updated, got %q (err=%v)", lastUsedRaw, err)
	}

	// Verify instance_registry.sqlite updated both registries and preserved unrelated defaults
	for _, tc := range []struct {
		reg     string
		wantRev string
	}{
		{cockpitLegacyInstancesName, "13"},
		{cockpitIDEInstancesName, "5"},
	} {
		raw, err := querySQLite(instDB, "SELECT state FROM instance_registry WHERE registry = "+sqliteQuote(tc.reg)+";")
		if err != nil {
			t.Fatalf("query instance_registry %s: %v", tc.reg, err)
		}
		doc, err := decodeJSONMapUseNumber(raw)
		if err != nil {
			t.Fatalf("decode instance_registry %s: %v (%s)", tc.reg, err, raw)
		}
		if gotRev := doc["revision"].(json.Number).String(); gotRev != tc.wantRev {
			t.Fatalf("%s revision = %s, want %s", tc.reg, gotRev, tc.wantRev)
		}
		ds := doc["defaults"].(map[string]any)
		if ds["bindAccountId"] != "acc-2" || ds["followLocalAccount"] != false || ds["launchMode"] != "app" {
			t.Fatalf("%s unexpected defaults: %+v", tc.reg, ds)
		}
	}

	// Verify getLegacyBindAccount reads the updated SQLite binding and rollback restores it.
	if got := getLegacyBindAccount(); got != "acc-2" {
		t.Fatalf("getLegacyBindAccount() after sync = %q, want acc-2", got)
	}
	syncLegacyBindAccount("acc-1")
	if got := getLegacyBindAccount(); got != "acc-1" {
		t.Fatalf("getLegacyBindAccount() after rollback = %q, want acc-1", got)
	}
}

func TestClearAntigravityCredentialUserScope_RemovesFileAndDirPreservesSymlink(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("APPDATA", filepath.Join(tmp, "AppData", "Roaming"))
	t.Setenv("XDG_CONFIG_HOME", "")

	dirs := antigravityUserDataDirs()
	if len(dirs) < 2 {
		t.Fatalf("expected at least 2 Antigravity user data dirs, got %v", dirs)
	}

	// Dir 0: regular file -> removed
	if err := os.MkdirAll(dirs[0], 0o700); err != nil {
		t.Fatal(err)
	}
	fileScope := filepath.Join(dirs[0], "credential-user-scope")
	if err := os.WriteFile(fileScope, []byte("scope-file"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Dir 1: directory -> removed
	dirScope := filepath.Join(dirs[1], "credential-user-scope")
	if err := os.MkdirAll(filepath.Join(dirScope, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirScope, "nested", "a"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	clearAntigravityCredentialUserScope()

	if _, err := os.Lstat(fileScope); !os.IsNotExist(err) {
		t.Fatalf("expected regular credential-user-scope file to be removed, err=%v", err)
	}
	if _, err := os.Lstat(dirScope); !os.IsNotExist(err) {
		t.Fatalf("expected credential-user-scope directory to be removed, err=%v", err)
	}

	// Symlink must NEVER be removed or traversed
	targetFile := filepath.Join(tmp, "do-not-delete")
	if err := os.WriteFile(targetFile, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(targetFile, fileScope); err == nil {
		clearAntigravityCredentialUserScope()
		if _, err := os.Lstat(fileScope); err != nil {
			t.Fatalf("expected symlink credential-user-scope to be refused/untouched, err=%v", err)
		}
		if _, err := os.Stat(targetFile); err != nil {
			t.Fatalf("symlink target should still exist, err=%v", err)
		}
	}
}
