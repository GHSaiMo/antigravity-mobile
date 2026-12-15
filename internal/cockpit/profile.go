package cockpit

import (
	"log/slog"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/securefile"
)

var antigravityIdentityKeys = []string{
	"antigravityAuthStatus",
	"antigravityUnifiedStateSync.userStatus",
}

var validSQLiteKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

// validateSQLiteKey ensures a key string only contains standard alphanumeric, dot, underscore, or hyphen characters.
func validateSQLiteKey(key string) error {
	if !validSQLiteKeyPattern.MatchString(key) {
		return fmt.Errorf("invalid sqlite key: %q", key)
	}
	return nil
}

func antigravityUserDataDirs() []string {
	var dirs []string
	seen := make(map[string]bool)
	addDir := func(p string) {
		clean := filepath.Clean(p)
		if !seen[clean] {
			seen[clean] = true
			dirs = append(dirs, clean)
		}
	}

	if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
		addDir(filepath.Join(appData, "Antigravity"))
		addDir(filepath.Join(appData, "Antigravity IDE"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if runtime.GOOS == "darwin" {
			addDir(filepath.Join(home, "Library", "Application Support", "Antigravity"))
			addDir(filepath.Join(home, "Library", "Application Support", "Antigravity IDE"))
		} else if runtime.GOOS == "windows" {
			addDir(filepath.Join(home, "AppData", "Roaming", "Antigravity"))
			addDir(filepath.Join(home, "AppData", "Roaming", "Antigravity IDE"))
		} else {
			configDir := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
			if configDir == "" {
				configDir = filepath.Join(home, ".config")
			}
			addDir(filepath.Join(configDir, "Antigravity"))
			addDir(filepath.Join(configDir, "Antigravity IDE"))
		}
	}
	return dirs
}

func antigravityStateDBPaths() []string {
	dirs := antigravityUserDataDirs()
	paths := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		paths = append(paths, filepath.Join(dir, "User", "globalStorage", "state.vscdb"))
	}
	return paths
}

// antigravityAppStoragePaths returns existing, regular, symlink-deduplicated
// Antigravity 2.0 app_storage.json paths across platform userData directories.
func antigravityAppStoragePaths() []string {
	dirs := antigravityUserDataDirs()
	seen := make(map[string]struct{}, len(dirs))
	paths := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		p := filepath.Join(dir, "app_storage.json")
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		target := filepath.Clean(p)
		if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved != "" {
			target = filepath.Clean(resolved)
		}
		if _, dup := seen[target]; dup {
			continue
		}
		seen[target] = struct{}{}
		paths = append(paths, target)
	}
	return paths
}

// ensureAntigravityStateDBs initializes the directories and SQLite state.vscdb
// with ItemTable if missing, ensuring Cockpit Tools' profile injection succeeds.
func ensureAntigravityStateDBs() {
	home, homeErr := os.UserHomeDir()
	if homeErr == nil && runtime.GOOS == "darwin" {
		agDir := filepath.Join(home, "Library", "Application Support", "Antigravity")
		agIdeDir := filepath.Join(home, "Library", "Application Support", "Antigravity IDE")
		if _, statErr := os.Stat(agDir); statErr == nil {
			if _, ideErr := os.Lstat(agIdeDir); os.IsNotExist(ideErr) {
				_ = os.Symlink("Antigravity", agIdeDir)
			}
		}
	}

	for _, dbPath := range antigravityStateDBPaths() {
		parentDir := filepath.Dir(dbPath)
		if err := os.MkdirAll(parentDir, 0o700); err != nil {
			continue
		}
		if _, err := os.Stat(dbPath); os.IsNotExist(err) {
			const initSQL = "CREATE TABLE IF NOT EXISTS ItemTable (key TEXT PRIMARY KEY, value TEXT);"
			if err := execSQLite(dbPath, initSQL); err != nil {
				slog.Warn(fmt.Sprintf("[Cockpit] failed to initialize state.vscdb at %s", dbPath), "err", err)
			} else {
				enforceSQLiteDBPermissions(dbPath)
				slog.Info(fmt.Sprintf("[Cockpit] initialized state.vscdb at %s", dbPath))
			}
		} else {
			enforceSQLiteDBPermissions(dbPath)
		}
	}
}

func enforceSQLiteDBPermissions(dbPath string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		p := dbPath + suffix
		if _, err := os.Lstat(p); err == nil {
			_ = securefile.Restrict(p)
		}
	}
}

func sqliteQuote(s string) string {
	// SEC: Strip NULL bytes to prevent premature string truncation in SQLite,
	// and strip CR/LF so stdin-piped SQL lines cannot break out into sqlite3 dot-commands.
	cleaned := strings.NewReplacer("\x00", "", "\r", "", "\n", "").Replace(s)
	return "'" + strings.ReplaceAll(cleaned, "'", "''") + "'"
}

// prepareAntigravityProfileForSwitch runs after Antigravity has been quit and
// before Cockpit injects the new account. Do not wipe userStatus/authStatus:
// Cockpit's own UI switch leaves those keys in place, and deleting them leaves
// the workbench without a hydrated identity (black window). Only align the
// legacy Antigravity.app bind slot, which Cockpit otherwise leaves stale.
func prepareAntigravityProfileForSwitch(accountID string) (prevAccountID string) {
	prevAccountID = getLegacyBindAccount()
	syncLegacyBindAccount(accountID)
	return prevAccountID
}

func clearStaleAntigravityIdentity() {
	inList := make([]string, 0, len(antigravityIdentityKeys))
	for _, key := range antigravityIdentityKeys {
		if err := validateSQLiteKey(key); err != nil {
			slog.Info(fmt.Sprintf("[Cockpit] skipping invalid key %q", key), "err", err)
			continue
		}
		inList = append(inList, sqliteQuote(key))
	}
	if len(inList) == 0 {
		return
	}
	sql := "DELETE FROM ItemTable WHERE key IN (" + strings.Join(inList, ",") + ");"

	for _, dbPath := range antigravityStateDBPaths() {
		if _, err := os.Stat(dbPath); err != nil {
			continue
		}
		if err := execSQLite(dbPath, sql); err != nil {
			slog.Warn(fmt.Sprintf("[Cockpit] failed to clear identity keys in %s", dbPath), "err", err)
			continue
		}
		slog.Info(fmt.Sprintf("[Cockpit] cleared stale Antigravity identity keys in %s", dbPath))
	}
}

func pythonCandidates() []string {
	if runtime.GOOS == "windows" {
		return []string{"python", "py", "python3"}
	}
	return []string{"python3", "python"}
}

func isExecutableValid(path string) bool {
	resolved := path
	if !filepath.IsAbs(resolved) && !strings.ContainsRune(resolved, filepath.Separator) && !strings.ContainsRune(resolved, '/') {
		if p, err := exec.LookPath(resolved); err == nil {
			resolved = p
		}
	}
	if fi, err := os.Stat(resolved); err != nil || fi.Size() == 0 {
		return false
	}
	return true
}

func execSQLite(dbPath, sql string) error {
	cleanDB, pathErr := safeSQLitePathArg(dbPath)
	if pathErr != nil || (!strings.HasSuffix(cleanDB, ".vscdb") && !strings.HasSuffix(cleanDB, ".db")) {
		return fmt.Errorf("invalid sqlite database path: %q", dbPath)
	}
	stdinSQL := sql
	if trimmed := strings.TrimSpace(stdinSQL); trimmed != "" && !strings.HasSuffix(trimmed, ";") {
		stdinSQL = trimmed + ";"
	}
	if !strings.HasSuffix(stdinSQL, "\n") {
		stdinSQL += "\n"
	}

	var lastErr error
	if p, lookErr := exec.LookPath("sqlite3"); lookErr == nil && isExecutableValid(p) {
		out, err := runCmdCombinedStdinTimeout(5*time.Second, stdinSQL, p, "-bail", "-batch", "-cmd", ".timeout 3000", cleanDB)
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("sqlite3: %w: %s", err, strings.TrimSpace(string(out)))
	}
	pyScript := "import sqlite3, sys; conn = sqlite3.connect(sys.argv[1], timeout=3.0); conn.executescript(sys.stdin.read()); conn.commit(); conn.close()"
	for _, py := range pythonCandidates() {
		p, lookErr := exec.LookPath(py)
		if lookErr != nil || !isExecutableValid(p) {
			continue
		}
		out, err := runCmdCombinedStdinTimeout(5*time.Second, stdinSQL, p, "-c", pyScript, cleanDB)
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("neither sqlite3 nor a functioning python runtime found to execute sqlite query")
}

func getLegacyBindAccount() string {
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(dataDir, "antigravity_legacy_instances.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ""
	}
	ds, _ := doc["defaultSettings"].(map[string]any)
	if ds == nil {
		return ""
	}
	val, _ := ds["bindAccountId"].(string)
	return strings.TrimSpace(val)
}

func syncLegacyBindAccount(accountID string) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return
	}
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return
	}
	path := filepath.Join(dataDir, "antigravity_legacy_instances.json")
	var doc map[string]any
	fileExists := false
	if raw, err := os.ReadFile(path); err == nil {
		fileExists = true
		if err := json.Unmarshal(raw, &doc); err != nil {
			slog.Warn(fmt.Sprintf("[Cockpit] failed to parse %s", path), "err", err)
			return
		}
	}
	if doc == nil {
		doc = map[string]any{
			"instances": []any{},
			"defaultSettings": map[string]any{
				"bindAccountId": accountID,
			},
		}
	}
	ds, _ := doc["defaultSettings"].(map[string]any)
	if ds == nil {
		ds = map[string]any{}
		doc["defaultSettings"] = ds
	}
	prev, _ := ds["bindAccountId"].(string)
	if fileExists && prev == accountID {
		return
	}
	ds["bindAccountId"] = accountID
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	if err := writeFileAtomic0600(path, append(out, '\n')); err != nil {
		slog.Warn(fmt.Sprintf("[Cockpit] failed to write %s", path), "err", err)
		return
	}
	slog.Info(fmt.Sprintf("[Cockpit] synced antigravity_legacy_instances bindAccountId %s -> %s", prev, accountID))
}

// wait is kept tiny so tests can override if needed.
var afterProfilePrepare = func() { time.Sleep(50 * time.Millisecond) }

func querySQLite(dbPath, sql string) (string, error) {
	cleanDB, pathErr := safeSQLitePathArg(dbPath)
	if pathErr != nil {
		return "", pathErr
	}
	var lastErr error
	if p, lookErr := exec.LookPath("sqlite3"); lookErr == nil && isExecutableValid(p) {
		out, err := runCmdCombinedTimeout(5*time.Second, p, "-readonly", "-batch", "-noheader", "-cmd", ".timeout 3000", cleanDB, sql)
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
		lastErr = fmt.Errorf("sqlite3: %w: %s", err, strings.TrimSpace(string(out)))
	}
	pyScript := "import pathlib, sqlite3, sys; uri = pathlib.Path(sys.argv[1]).resolve().as_uri() + '?mode=ro'; conn = sqlite3.connect(uri, uri=True, timeout=3.0); cur = conn.cursor(); cur.execute(sys.argv[2]); row = cur.fetchone(); conn.close(); sys.stdout.write(str(row[0]) if row and row[0] is not None else '')"
	for _, py := range pythonCandidates() {
		p, lookErr := exec.LookPath(py)
		if lookErr != nil || !isExecutableValid(p) {
			continue
		}
		out, err := runCmdCombinedTimeout(5*time.Second, p, "-c", pyScript, cleanDB, sql)
		if err == nil {
			return strings.TrimSpace(string(out)), nil
		}
		lastErr = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	if lastErr != nil {
		return "", lastErr
	}
	return "", fmt.Errorf("sqlite query runner not found")
}

func dedupExistingStateDBPaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, dbPath := range paths {
		fi, err := os.Stat(dbPath)
		if err != nil || fi.IsDir() {
			continue
		}
		target := filepath.Clean(dbPath)
		if resolved, err := filepath.EvalSymlinks(dbPath); err == nil && resolved != "" {
			target = filepath.Clean(resolved)
		}
		if _, dup := seen[target]; dup {
			continue
		}
		seen[target] = struct{}{}
		out = append(out, target)
	}
	return out
}

// buildUpdatedLegacyAuthStatus updates an existing Antigravity 1.x antigravityAuthStatus JSON
// value with the target account's identity and token while preserving unrelated fields.
func buildUpdatedLegacyAuthStatus(existingRaw string, acc *CockpitAccountDetail, minUserStatusPayload []byte) (string, error) {
	doc := make(map[string]any)
	trimmed := strings.TrimSpace(existingRaw)
	if trimmed != "" {
		_ = json.Unmarshal([]byte(trimmed), &doc)
	}
	email := strings.TrimSpace(acc.Email)
	name := email
	if acc.Name != nil && strings.TrimSpace(*acc.Name) != "" {
		name = strings.TrimSpace(*acc.Name)
	}
	if email != "" {
		doc["email"] = email
	}
	if name != "" {
		doc["name"] = name
	}
	if strings.TrimSpace(acc.Token.AccessToken) != "" {
		doc["apiKey"] = acc.Token.AccessToken
	}
	if len(minUserStatusPayload) > 0 {
		doc["userStatusProtoBinaryBase64"] = base64.StdEncoding.EncodeToString(minUserStatusPayload)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// InjectAccountToAntigravityStateDB writes unified OAuth token, userStatus, legacy authStatus
// (when already present), and onboarding flags into state.vscdb.
func InjectAccountToAntigravityStateDB(acc *CockpitAccountDetail) error {
	if acc == nil {
		return fmt.Errorf("cannot inject nil account")
	}

	ensureAntigravityStateDBs()

	isGCP := false
	if acc.Token.IsGCPToS != nil {
		isGCP = *acc.Token.IsGCPToS
	}

	expiry := acc.Token.ExpiryTimestamp
	if expiry <= 0 {
		expiry = time.Now().Unix() + 3600
	}

	oauthPayload := CreateOAuthInfoWithMetadata(
		acc.Token.AccessToken,
		acc.Token.RefreshToken,
		expiry,
		isGCP,
		acc.Token.IDToken,
	)
	minUserPayload := CreateMinimalUserStatusPayload(acc.Email)

	dbs := dedupExistingStateDBPaths(antigravityStateDBPaths())
	var firstErr error
	for _, dbPath := range dbs {
		var currentTopic []byte
		if val, err := querySQLite(dbPath, "SELECT value FROM ItemTable WHERE key = 'antigravityUnifiedStateSync.oauthToken';"); err == nil && val != "" {
			if b, bErr := base64.StdEncoding.DecodeString(val); bErr == nil {
				currentTopic = b
			}
		}

		topic, rErr := RemoveUnifiedTopicEntry(currentTopic, "oauthTokenInfoSentinelKey")
		if rErr != nil {
			topic = nil
		}
		topic, rErr = RemoveUnifiedTopicEntry(topic, "authStateWithContextSentinelKey")
		if rErr != nil {
			topic = nil
		}

		entry := CreateUnifiedTopicEntry("oauthTokenInfoSentinelKey", oauthPayload)
		topic = append(topic, entry...)
		topicB64 := base64.StdEncoding.EncodeToString(topic)

		// Always update userStatusSentinelKey inside antigravityUnifiedStateSync.userStatus
		// (preserving any unrelated entries in the topic and never deleting the key).
		var currentUserTopic []byte
		if val, err := querySQLite(dbPath, "SELECT value FROM ItemTable WHERE key = 'antigravityUnifiedStateSync.userStatus';"); err == nil && val != "" {
			if b, bErr := base64.StdEncoding.DecodeString(val); bErr == nil {
				currentUserTopic = b
			}
		}
		userTopic, uErr := RemoveUnifiedTopicEntry(currentUserTopic, "userStatusSentinelKey")
		if uErr != nil {
			userTopic = nil
		}
		userTopic = append(userTopic, CreateUnifiedTopicEntry("userStatusSentinelKey", minUserPayload)...)
		userTopicB64 := base64.StdEncoding.EncodeToString(userTopic)

		// If legacy antigravityAuthStatus already exists (Antigravity 1.x), update it in place
		// instead of leaving the previous account's email/apiKey/userStatus stale.
		existingAuthStatus, _ := querySQLite(dbPath, "SELECT value FROM ItemTable WHERE key = 'antigravityAuthStatus';")

		var batchSQL strings.Builder
		batchSQL.WriteString("BEGIN TRANSACTION;\n")
		fmt.Fprintf(&batchSQL, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES ('antigravityUnifiedStateSync.oauthToken', %s);\n", sqliteQuote(topicB64))
		fmt.Fprintf(&batchSQL, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES ('antigravityUnifiedStateSync.userStatus', %s);\n", sqliteQuote(userTopicB64))
		if strings.TrimSpace(existingAuthStatus) != "" {
			if updatedAuth, aErr := buildUpdatedLegacyAuthStatus(existingAuthStatus, acc, minUserPayload); aErr == nil && updatedAuth != "" {
				fmt.Fprintf(&batchSQL, "INSERT OR REPLACE INTO ItemTable (key, value) VALUES ('antigravityAuthStatus', %s);\n", sqliteQuote(updatedAuth))
			}
		}
		batchSQL.WriteString("INSERT OR REPLACE INTO ItemTable (key, value) VALUES ('antigravityOnboarding', 'true');\n")
		batchSQL.WriteString("COMMIT;\n")

		if err := execSQLite(dbPath, batchSQL.String()); err != nil {
			slog.Warn(fmt.Sprintf("[Cockpit] failed to write unified tokens to %s", dbPath), "err", err)
			if firstErr == nil {
				firstErr = fmt.Errorf("write state.vscdb (%s): %w", dbPath, err)
			}
		} else {
			enforceSQLiteDBPermissions(dbPath)
			slog.Info(fmt.Sprintf("[Cockpit] Injected account %s tokens into %s", logx.MaskEmail(acc.Email), dbPath))
		}
	}
	invalidateVscdbOAuthCache()
	return firstErr
}

// SyncCockpitLocalState updates accounts.json, current_account.json, and legacy instance binding.
func SyncCockpitLocalState(accountID, email string) error {
	accountID = strings.TrimSpace(accountID)
	email = strings.TrimSpace(email)
	if accountID == "" && email == "" {
		return nil
	}

	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return err
	}

	now := time.Now().Unix()

	// 1. Update current_account.json
	if email != "" {
		curDoc := map[string]any{
			"email":      email,
			"updated_at": now,
		}
		if raw, err := json.MarshalIndent(curDoc, "", "  "); err == nil {
			curPath := filepath.Join(dataDir, "current_account.json")
			_ = writeFileAtomic0600(curPath, append(raw, '\n'))
		}
	}

	// 2. Update accounts.json (current_account_id & last_used)
	accPath := filepath.Join(dataDir, "accounts.json")
	if raw, err := os.ReadFile(accPath); err == nil {
		var idx map[string]any
		if json.Unmarshal(raw, &idx) == nil && idx != nil {
			if accountID != "" {
				idx["current_account_id"] = accountID
			}
			if accList, ok := idx["accounts"].([]any); ok {
				for _, item := range accList {
					if m, ok := item.(map[string]any); ok {
						if (accountID != "" && m["id"] == accountID) || (email != "" && strings.EqualFold(fmt.Sprint(m["email"]), email)) {
							m["last_used"] = now
						}
					}
				}
			}
			if updated, err := json.MarshalIndent(idx, "", "  "); err == nil {
				_ = writeFileAtomic0600(accPath, append(updated, '\n'))
			}
		}
	}

	// 3. Update legacy bind account
	if accountID != "" {
		syncLegacyBindAccount(accountID)
	}
	invalidateModernAccountIndexCache()
	return nil
}

