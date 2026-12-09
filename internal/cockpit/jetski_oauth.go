package cockpit

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/securefile"
)

// Sentinel errors returned during account switching so HTTP handlers can map failures
// to safe, actionable diagnostics without leaking internal paths, tokens, or emails.
var (
	ErrSwitchVerificationMismatch = errors.New("antigravity still signed in as previous account")
	ErrSwitchKeychainWriteFailed  = errors.New("failed to update system credential store")
	ErrSwitchOAuthUnavailable     = errors.New("account oauth credentials unavailable")
)

var (
	ya29RE     = regexp.MustCompile(`ya29\.[A-Za-z0-9._-]+`)
	refreshRE  = regexp.MustCompile(`1//[A-Za-z0-9_-]+`)
	jwtRE      = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	lsCSRFRE   = regexp.MustCompile(`--csrf_token[=\s]+([0-9a-fA-F-]+)`)
	lsListenRE = regexp.MustCompile(`127\.0\.0\.1:(\d+)`)
)

type jetskiOAuthFile struct {
	Token struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		Expiry       string `json:"expiry"`
		ExpiresIn    int64  `json:"expires_in,omitempty"`
	} `json:"token"`
	AuthMethod   string `json:"auth_method"`
	IDToken      string `json:"id_token,omitempty"`
	IDTokenEmail string `json:"id_token_email,omitempty"`
}

type parsedOAuth struct {
	AccessToken  string
	RefreshToken string
	IDToken      string
	Email        string
	Expiry       time.Time
	ExpiresIn    int64
	IsGCPToS     *bool
}

// applyLanguageServerOAuth is the post-Cockpit hook. Tests replace it.
var applyLanguageServerOAuth = applyJetskiOAuthAndRelaunch

// Test seams for applyJetskiOAuthAndRelaunch.
var (
	fetchAccountOAuthFn   = fetchAccountOAuth
	writeGeminiKeychainFn = writeGeminiKeychainOAuth
	quitBeforeRelaunchFn  = quitRunningAntigravity
	relaunchSettleDelay   = 800 * time.Millisecond
	launchAntigravityFn   = launchAntigravityWithCockpitProxy
	waitLiveUserEmailFn   = waitLiveUserEmail
)

func jetskiOAuthPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gemini", "jetski-standalone-oauth-token")
}

func googleAccountsPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".gemini", "google_accounts.json")
}

func applyJetskiOAuthAndRelaunch(accountID string) error {
	want := resolveAccountEmail(accountID)
	tok, err := fetchAccountOAuthFn(accountID)
	usedVscdbFallback := false
	if err != nil {
		slog.Warn(fmt.Sprintf("[Cockpit] cockpit token fetch failed (%v); falling back to vscdb", err))
		invalidateVscdbOAuthCache()
		tok, err = loadOAuthFromVscdb()
		usedVscdbFallback = err == nil && tok != nil
	}
	if err != nil {
		return fmt.Errorf("%w (%s): %v", ErrSwitchOAuthUnavailable, logx.MaskEmail(accountID), err)
	}
	if strings.TrimSpace(tok.Email) == "" && tok.IDToken != "" {
		if jwtEmail, _ := jwtEmailAndExp(tok.IDToken); jwtEmail != "" {
			tok.Email = jwtEmail
		}
	}
	if usedVscdbFallback && want != "" && strings.TrimSpace(tok.Email) != "" && !strings.EqualFold(strings.TrimSpace(tok.Email), want) {
		return fmt.Errorf("%w: vscdb fallback token belongs to %s, expected %s", ErrSwitchOAuthUnavailable, logx.MaskEmail(tok.Email), logx.MaskEmail(want))
	}
	if strings.TrimSpace(tok.Email) == "" && want != "" {
		tok.Email = want
	}
	if want == "" {
		want = strings.ToLower(strings.TrimSpace(tok.Email))
	}

	// Ensure Antigravity and language_server are fully stopped BEFORE writing Keychain,
	// standalone OAuth token files, and app_storage.json so exiting processes cannot flush
	// stale credentials or onboarding keys back on shutdown.
	if err := quitBeforeRelaunchFn(); err != nil {
		if errors.Is(err, ErrAntigravityStillRunning) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrAntigravityStillRunning, err)
	}
	if relaunchSettleDelay > 0 {
		time.Sleep(relaunchSettleDelay)
	}

	if err := writeJetskiOAuthFile(tok); err != nil {
		slog.Warn("[Cockpit] jetski oauth write failed", "err", err)
	}
	if tok.Email != "" {
		syncGeminiGoogleAccounts(tok.Email)
	}
	if err := writeGeminiKeychainFn(tok); err != nil {
		return fmt.Errorf("%w: %v", ErrSwitchKeychainWriteFailed, err)
	}
	if want != "" {
		syncAntigravityAppStorageOnboarding(want, tok.IsGCPToS)
	}

	slog.Info(fmt.Sprintf("[Cockpit] wrote language-server oauth for %s; relaunching Antigravity.app with proxy", logx.MaskEmail(want)))
	if err := launchAntigravityFn(); err != nil {
		return err
	}
	invalidateLanguageServerCache()
	live, err := waitLiveUserEmailFn(30 * time.Second)
	if err != nil {
		slog.Warn("[Cockpit] GetUserStatus timed out after keychain relaunch; live account verification pending", "want", logx.MaskEmail(want), "err", err)
		invalidateLanguageServerCache()
		return nil
	}
	if want != "" && !strings.EqualFold(strings.TrimSpace(live), want) {
		return fmt.Errorf("%w: Antigravity still signed in as %s, expected %s", ErrSwitchVerificationMismatch, logx.MaskEmail(live), logx.MaskEmail(want))
	}
	slog.Info(fmt.Sprintf("[Cockpit] live Language Server is %s", logx.MaskEmail(live)))
	return nil
}

func writeGeminiKeychainOAuth(tok *parsedOAuth) error {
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
		return err
	}
	secret := "go-keyring-base64:" + base64.StdEncoding.EncodeToString(raw)

	if runtime.GOOS == "windows" {
		if err := writeWindowsGenericCredential("gemini:antigravity", "antigravity", secret); err != nil {
			return fmt.Errorf("windows credential write: %w", err)
		}
		slog.Info(fmt.Sprintf("[Cockpit] updated Windows Credential Manager gemini/antigravity for %s", logx.MaskEmail(tok.Email)))
		return nil
	}

	if runtime.GOOS == "darwin" {
		if strings.ContainsAny(secret, " \t\r\n\"'\\") {
			return fmt.Errorf("invalid characters in encoded keychain secret")
		}
		stdinCmd := fmt.Sprintf("add-generic-password -U -s gemini -a antigravity -w \"%s\"\n", secret)
		out, err := runCmdCombinedStdinTimeout(5*time.Second, stdinCmd, "security", "-i")
		if err != nil {
			cleanOut := strings.ReplaceAll(strings.TrimSpace(string(out)), secret, "[REDACTED]")
			return fmt.Errorf("%w: %s", err, cleanOut)
		}
		slog.Info(fmt.Sprintf("[Cockpit] updated keychain gemini/antigravity for %s", logx.MaskEmail(tok.Email)))
		return nil
	}

	// Linux / Headless:
	// Secret Service (secret-tool) is optional.
	// Primary credential store for language_server is jetski-standalone-oauth-token and google_accounts.json.
	if _, err := exec.LookPath("secret-tool"); err == nil {
		_, _ = runCmdStdinTimeout(5*time.Second, secret, "secret-tool", "store", "--label=antigravity", "service", "gemini", "account", "antigravity")
		slog.Info(fmt.Sprintf("[Cockpit] updated secret-tool gemini/antigravity for %s", logx.MaskEmail(tok.Email)))
	}
	return nil
}

func isSafeProxyURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return scheme == "http" || scheme == "https" || scheme == "socks5" || scheme == "socks5h"
}

func redactProxyURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Redacted()
	}
	if idx := strings.Index(raw, "@"); idx != -1 {
		return "***@" + raw[idx+1:]
	}
	return raw
}

// LoadDesktopLaunchOptions returns host-configured Cockpit proxy options (when enabled and safe)
// for launching the local Antigravity Desktop app.
func LoadDesktopLaunchOptions() inspector.DesktopLaunchOptions {
	opts := inspector.DesktopLaunchOptions{
		Background: true,
	}
	if cfg, err := getCockpitConfig(); err == nil && cfg != nil && cfg.GlobalProxyEnabled && strings.TrimSpace(cfg.GlobalProxyURL) != "" {
		p := strings.TrimSpace(cfg.GlobalProxyURL)
		if !isSafeProxyURL(p) {
			slog.Warn(fmt.Sprintf("[Cockpit] ⚠️ rejected unsafe GlobalProxyURL %q; launching without proxy", redactProxyURL(p)))
		} else {
			noProxy := strings.TrimSpace(cfg.GlobalProxyNoProxy)
			if noProxy == "" || strings.ContainsAny(noProxy, "\r\n\x00") {
				noProxy = "127.0.0.1,localhost,::1"
			}
			opts.ProxyURL = p
			opts.NoProxy = noProxy
		}
	}
	return opts
}

func launchAntigravityWithCockpitProxy() error {
	if runtime.GOOS == "linux" {
		return launchLinuxAntigravity()
	}

	opts := LoadDesktopLaunchOptions()
	opts.Background = false
	if opts.ProxyURL != "" {
		slog.Info(fmt.Sprintf("[Cockpit] launching Antigravity with proxy %s", redactProxyURL(opts.ProxyURL)))
	} else {
		slog.Info("[Cockpit] launching Antigravity without global proxy")
	}
	return inspector.LaunchDesktopApp(opts)
}

func resolveAccountEmail(accountID string) string {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return ""
	}
	if strings.Contains(accountID, "@") {
		return strings.ToLower(accountID)
	}
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return ""
	}
	idx, err := LoadAccountIndex(dataDir)
	if err != nil {
		return ""
	}
	for _, acc := range idx.Accounts {
		if acc.ID == accountID {
			return strings.ToLower(strings.TrimSpace(acc.Email))
		}
	}
	return ""
}

var (
	cachedOAuthMu       sync.RWMutex
	cachedOAuthPath     string
	cachedOAuthSize     int64
	cachedOAuthModNano  int64
	cachedOAuthToken    *parsedOAuth
)

func invalidateVscdbOAuthCache() {
	cachedOAuthMu.Lock()
	cachedOAuthPath = ""
	cachedOAuthSize = 0
	cachedOAuthModNano = 0
	cachedOAuthToken = nil
	cachedOAuthMu.Unlock()
}

func loadOAuthFromVscdb() (*parsedOAuth, error) {
	var lastErr error
	const oauthItemKey = "antigravityUnifiedStateSync.oauthToken"
	for _, dbPath := range antigravityStateDBPaths() {
		fileSize, modNano, ok := statSQLiteWithWAL(dbPath)
		if !ok {
			continue
		}

		cachedOAuthMu.RLock()
		if cachedOAuthPath == dbPath && cachedOAuthSize == fileSize && cachedOAuthModNano == modNano && cachedOAuthToken != nil {
			tok := cachedOAuthToken
			cachedOAuthMu.RUnlock()
			return tok, nil
		}
		cachedOAuthMu.RUnlock()

		cleanDB, pathErr := safeSQLitePathArg(dbPath)
		if pathErr != nil {
			continue
		}

		var out []byte
		var err error
		// Prefer zero-subprocess pure-Go SQLite B-tree/WAL reader with inline key filtering
		// & column projection; fall back to sqlite3 / python3 CLI only on reader error.
		pureVal, pureFound, pureErr := readItemTableValuePureGo(cleanDB, oauthItemKey)
		if pureErr == nil {
			if pureFound && len(pureVal) > 0 {
				out = pureVal
			} else {
				continue
			}
		} else {
			const oauthQuerySQL = "SELECT value FROM ItemTable WHERE key = 'antigravityUnifiedStateSync.oauthToken';"
			if p, lookErr := exec.LookPath("sqlite3"); lookErr == nil && isExecutableValid(p) {
				out, err = runCmdCombinedTimeout(5*time.Second, p, "-readonly", "-batch", "-noheader", "-cmd", ".timeout 3000", cleanDB, oauthQuerySQL)
				if err != nil {
					if msg := strings.TrimSpace(string(out)); msg != "" {
						err = fmt.Errorf("%w: %s", err, msg)
					}
					out = nil
				}
			}
			if err != nil || len(out) == 0 {
				pyScript := "import pathlib, sqlite3, sys; uri = pathlib.Path(sys.argv[1]).resolve().as_uri() + '?mode=ro'; conn = sqlite3.connect(uri, uri=True, timeout=3.0); cur = conn.cursor(); cur.execute('SELECT value FROM ItemTable WHERE key = ?', (sys.argv[2],)); row = cur.fetchone(); conn.close(); sys.stdout.write(row[0] if row and row[0] else '')"
				for _, pyExe := range pythonCandidates() {
					p, lookErr := exec.LookPath(pyExe)
					if lookErr != nil || !isExecutableValid(p) {
						continue
					}
					if pyOut, pyErr := runCmdTimeout(5*time.Second, p, "-c", pyScript, cleanDB, oauthItemKey); pyErr == nil && len(pyOut) > 0 {
						out = pyOut
						err = nil
						break
					}
				}
			}
		}
		if err != nil || len(out) == 0 {
			if err != nil {
				lastErr = fmt.Errorf("%s: %w (%s)", dbPath, err, strings.TrimSpace(string(out)))
			}
			continue
		}
		tok, err := parseJetskiOAuth(string(out))
		if err != nil {
			lastErr = err
			continue
		}

		cachedOAuthMu.Lock()
		cachedOAuthPath = dbPath
		cachedOAuthSize = fileSize
		cachedOAuthModNano = modNano
		cachedOAuthToken = tok
		cachedOAuthMu.Unlock()

		return tok, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("oauth token not found in state.vscdb")
	}
	return nil, lastErr
}

func parseJetskiOAuth(raw string) (*parsedOAuth, error) {
	blob := strings.Join(collectOAuthHaystacks(raw), "\n")
	access := ya29RE.FindString(blob)
	refresh := refreshRE.FindString(blob)
	idToken := jwtRE.FindString(blob)
	if access == "" || idToken == "" {
		return nil, fmt.Errorf("vscdb oauth missing access_token or id_token")
	}
	email, exp := jwtEmailAndExp(idToken)
	tok := &parsedOAuth{
		AccessToken:  access,
		RefreshToken: refresh,
		IDToken:      idToken,
		Email:        email,
		Expiry:       exp,
	}
	if tok.Expiry.IsZero() {
		tok.Expiry = time.Now().Add(50 * time.Minute)
	}
	return tok, nil
}

var innerB64RE = regexp.MustCompile(`[A-Za-z0-9+/]{48,}={0,2}`)

func compactBase64(s string) string {
	return strings.Map(func(r rune) rune {
		if r <= ' ' {
			return -1
		}
		return r
	}, s)
}

func collectOAuthHaystacks(raw string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	queue := []string{raw, compactBase64(raw)}
	for i := 0; i < len(queue) && i < 12; i++ {
		cur := queue[i]
		add(cur)
		if decoded := tryBase64(compactBase64(cur)); decoded != "" {
			if _, ok := seen[decoded]; !ok {
				queue = append(queue, decoded)
			}
			add(decoded)
			for _, m := range innerB64RE.FindAllString(decoded, 12) {
				if inner := tryBase64(m); inner != "" {
					if _, ok := seen[inner]; !ok {
						queue = append(queue, inner)
					}
					add(inner)
				}
			}
		}
	}
	return out
}

func tryBase64(s string) string {
	s = compactBase64(s)
	if len(s) < 16 {
		return ""
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil && len(b) > 16 {
			return string(b)
		}
	}
	return ""
}

func jwtEmailAndExp(idToken string) (string, time.Time) {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return "", time.Time{}
	}
	payload := parts[1]
	if pad := len(payload) % 4; pad != 0 {
		payload += strings.Repeat("=", 4-pad)
	}
	raw, err := base64.URLEncoding.DecodeString(payload)
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			return "", time.Time{}
		}
	}
	var claims struct {
		Email string `json:"email"`
		Exp   int64  `json:"exp"`
	}
	if json.Unmarshal(raw, &claims) != nil {
		return "", time.Time{}
	}
	var exp time.Time
	if claims.Exp > 0 {
		exp = time.Unix(claims.Exp, 0)
	}
	return strings.ToLower(strings.TrimSpace(claims.Email)), exp
}

func isPathWithinHomeDir(home, target string) bool {
	if home == "" || target == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(home), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// antigravityOAuthTargetPaths returns symlink-deduplicated antigravity-oauth-token paths
// under existing Antigravity data directories (such as ~/.gemini/antigravity-cli and
// ~/.gemini/antigravity, plus optional explicit env overrides).
func antigravityOAuthTargetPaths() []string {
	home, _ := os.UserHomeDir()
	var candidateDirs []string
	if config.StrictAntigravityDataDirEnabled() {
		if customDir := config.ExplicitAntigravityDataDir(); customDir != "" {
			candidateDirs = append(candidateDirs, customDir)
		}
	} else {
		if customDir := config.ExplicitAntigravityDataDir(); customDir != "" {
			candidateDirs = append(candidateDirs, customDir)
		}
		if envDir := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); envDir != "" && (home == "" || isPathWithinHomeDir(home, envDir)) {
			candidateDirs = append(candidateDirs, filepath.Clean(envDir))
		}
		if home != "" {
			candidateDirs = append(candidateDirs,
				filepath.Join(home, ".gemini", "antigravity"),
				filepath.Join(home, ".gemini", "antigravity-cli"),
			)
		}
	}

	seen := make(map[string]struct{}, len(candidateDirs))
	targets := make([]string, 0, len(candidateDirs))
	for _, dir := range candidateDirs {
		fi, err := os.Stat(dir)
		if err != nil || !fi.IsDir() {
			continue
		}
		key := filepath.Clean(dir)
		if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != "" {
			key = filepath.Clean(resolved)
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		targets = append(targets, filepath.Join(dir, "antigravity-oauth-token"))
	}
	return targets
}

func writeJetskiOAuthFile(tok *parsedOAuth) error {
	path := jetskiOAuthPath()
	if path == "" {
		return fmt.Errorf("cannot resolve home for jetski oauth file")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(tok.Email))
	if email == "" && tok.IDToken != "" {
		email, _ = jwtEmailAndExp(tok.IDToken)
	}
	var expiresIn int64
	if !tok.Expiry.IsZero() {
		if rem := int64(time.Until(tok.Expiry).Seconds()); rem > 0 {
			expiresIn = rem
		}
	} else if tok.ExpiresIn > 0 {
		expiresIn = tok.ExpiresIn
	}
	doc := jetskiOAuthFile{
		AuthMethod:   "consumer",
		IDToken:      tok.IDToken,
		IDTokenEmail: email,
	}
	doc.Token.AccessToken = tok.AccessToken
	doc.Token.TokenType = "Bearer"
	doc.Token.RefreshToken = tok.RefreshToken
	doc.Token.Expiry = tok.Expiry.In(time.Local).Format(time.RFC3339Nano)
	doc.Token.ExpiresIn = expiresIn
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if err := securefile.WriteFileAtomic(path, raw); err != nil {
		return err
	}
	slog.Info(fmt.Sprintf("[Cockpit] wrote jetski-standalone-oauth-token for %s", logx.MaskEmail(email)))

	var syncErr error
	for _, target := range antigravityOAuthTargetPaths() {
		if err := securefile.WriteFileAtomic(target, raw); err != nil {
			slog.Warn("[Cockpit] failed to sync antigravity-oauth-token", "path", target, "err", err)
			if syncErr == nil {
				syncErr = err
			}
			continue
		}
		slog.Info(fmt.Sprintf("[Cockpit] synced antigravity-oauth-token to %s for %s", target, logx.MaskEmail(email)))
	}
	return syncErr
}

func syncGeminiGoogleAccounts(email string) {
	path := googleAccountsPath()
	if path == "" || email == "" {
		return
	}
	doc := map[string]any{"active": email, "old": []any{}}
	if raw, err := os.ReadFile(path); err == nil {
		var existing map[string]any
		if json.Unmarshal(raw, &existing) == nil {
			if old, ok := existing["old"]; ok {
				doc["old"] = old
			}
		}
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return
	}
	_ = writeFileAtomic0600(path, append(raw, '\n'))
}

const (
	appStorageOnboardingUsernameKey = "agy.onboarding.lastLoginUsername"
	appStorageOnboardingGCPToSKey   = "agy.onboarding.lastLoginIsGcpTos"
)

// syncAntigravityAppStorageOnboarding updates Antigravity 2.0's onboarding login keys
// in any existing <userData>/app_storage.json file so switching between already-onboarded
// accounts from mobile does not re-trigger the blocking desktop onboarding modal
// ("One last thing before getting started...", reason: "account_changed").
func syncAntigravityAppStorageOnboarding(email string, isGCPToS *bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return
	}

	for _, path := range antigravityAppStoragePaths() {
		raw, err := os.ReadFile(path)
		if err != nil {
			slog.Warn("[Cockpit] failed to read app_storage.json for onboarding sync", "path", path, "err", err)
			continue
		}
		trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
		var doc map[string]any
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber()
		if err := dec.Decode(&doc); err != nil || doc == nil {
			slog.Warn("[Cockpit] skipping invalid app_storage.json during onboarding sync", "path", path, "err", err)
			continue
		}
		var trailing any
		if err := dec.Decode(&trailing); err != io.EOF {
			slog.Warn("[Cockpit] skipping app_storage.json with trailing data during onboarding sync", "path", path, "err", err)
			continue
		}

		wantGCP := "false"
		if isGCPToS != nil {
			if *isGCPToS {
				wantGCP = "true"
			}
		} else if existingGCP, ok := doc[appStorageOnboardingGCPToSKey].(string); ok && (existingGCP == "true" || existingGCP == "false") {
			wantGCP = existingGCP
		}

		curUser, userOK := doc[appStorageOnboardingUsernameKey].(string)
		curGCP, gcpOK := doc[appStorageOnboardingGCPToSKey].(string)
		if userOK && gcpOK && curUser == email && curGCP == wantGCP {
			continue
		}

		doc[appStorageOnboardingUsernameKey] = email
		doc[appStorageOnboardingGCPToSKey] = wantGCP

		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(doc); err != nil {
			slog.Warn("[Cockpit] failed to encode app_storage.json for onboarding sync", "path", path, "err", err)
			continue
		}
		if err := writeFileAtomic0600(path, buf.Bytes()); err != nil {
			slog.Warn("[Cockpit] failed to write app_storage.json for onboarding sync", "path", path, "err", err)
			continue
		}
		slog.Info(fmt.Sprintf("[Cockpit] synced app_storage.json onboarding keys (%s, is_gcp_tos=%s) at %s", email, wantGCP, path))
	}
}

func waitLiveUserEmail(d time.Duration) (string, error) {
	deadline := time.Now().Add(d)
	var lastErr error
	for time.Now().Before(deadline) {
		email, err := liveUserEmail()
		if err == nil && strings.TrimSpace(email) != "" {
			return email, nil
		}
		lastErr = err
		time.Sleep(400 * time.Millisecond)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("timed out waiting for GetUserStatus")
	}
	return "", lastErr
}

var liveUserHTTPClient = &http.Client{
	Timeout: 2 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig:     localtls.ClientConfig(),
		DialContext:         localtls.DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        10,
		MaxIdleConnsPerHost: 5,
		IdleConnTimeout:     30 * time.Second,
	},
}

func liveUserEmail() (string, error) {
	port, csrf, err := lookupLanguageServer()
	if err != nil {
		return "", err
	}
	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetUserStatus", port)
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrf != "" {
		req.Header.Set("x-codeium-csrf-token", csrf)
	}
	resp, err := liveUserHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GetUserStatus status %d", resp.StatusCode)
	}
	var data struct {
		UserStatus struct {
			Email string `json:"email"`
		} `json:"userStatus"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return "", err
	}
	return strings.TrimSpace(data.UserStatus.Email), nil
}

var (
	lsLookupMu      sync.Mutex
	cachedLSPort    int
	cachedLSCSRF    string
	cachedLSUntil   time.Time
	lastLSFailScan  time.Time
)

func cacheFoundLS(port int, csrf string) {
	lsLookupMu.Lock()
	cachedLSPort = port
	cachedLSCSRF = csrf
	cachedLSUntil = time.Now().Add(5 * time.Second)
	lastLSFailScan = time.Time{}
	lsLookupMu.Unlock()
}

func recordLSFailScan() {
	lsLookupMu.Lock()
	lastLSFailScan = time.Now()
	lsLookupMu.Unlock()
}

func invalidateLanguageServerCache() {
	lsLookupMu.Lock()
	cachedLSPort = 0
	cachedLSCSRF = ""
	cachedLSUntil = time.Time{}
	lastLSFailScan = time.Time{}
	lsLookupMu.Unlock()
}

func lookupLanguageServer() (int, string, error) {
	// Fast path 1: check daemon discovery files across ~/.gemini/antigravity/daemon and
	// ~/.gemini/antigravity-cli/daemon (filtered by process exclusion rules & prioritized).
	for _, cand := range inspector.DiscoverDaemonCandidates() {
		if IsCockpitListening(cand.HTTPSPort, 300*time.Millisecond) {
			cacheFoundLS(cand.HTTPSPort, cand.CSRFToken)
			return cand.HTTPSPort, cand.CSRFToken, nil
		}
	}

	// Fast path 2: short TTL positive cache & 1.5s negative backoff to prevent 400ms ps+lsof storms
	now := time.Now()
	lsLookupMu.Lock()
	cPort, cCSRF, cUntil, failAt := cachedLSPort, cachedLSCSRF, cachedLSUntil, lastLSFailScan
	lsLookupMu.Unlock()

	if cPort > 0 && now.Before(cUntil) && IsCockpitListening(cPort, 200*time.Millisecond) {
		return cPort, cCSRF, nil
	}
	if !failAt.IsZero() && now.Sub(failAt) < 1500*time.Millisecond {
		return 0, "", fmt.Errorf("language_server scan backed off")
	}

	if runtime.GOOS == "windows" {
		psScript := `Get-CimInstance Win32_Process | Where-Object { $_.Name -like '*language_server*' -or $_.Name -eq 'agy.exe' -or $_.Name -eq 'antigravity-cli.exe' } | Select-Object ProcessId,CommandLine | ConvertTo-Json -Compress`
		out, err := runCmdTimeout(5*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript)
		if err != nil {
			recordLSFailScan()
			return 0, "", err
		}
		trimmed := strings.TrimSpace(string(out))
		if trimmed == "" || trimmed == "null" {
			recordLSFailScan()
			return 0, "", fmt.Errorf("language_server not found")
		}
		type winProc struct {
			ProcessID   int    `json:"ProcessId"`
			CommandLine string `json:"CommandLine"`
		}
		var procs []winProc
		if strings.HasPrefix(trimmed, "[") {
			_ = json.Unmarshal([]byte(trimmed), &procs)
		} else if strings.HasPrefix(trimmed, "{") {
			var s winProc
			if json.Unmarshal([]byte(trimmed), &s) == nil {
				procs = append(procs, s)
			}
		}
		var pid, bestPriority int
		var csrf string
		for _, p := range procs {
			ok, prio := inspector.ClassifyLanguageServerCmdline(p.CommandLine)
			if !ok || p.ProcessID <= 0 {
				continue
			}
			var candCSRF string
			if m := lsCSRFRE.FindStringSubmatch(p.CommandLine); len(m) > 1 {
				candCSRF = m[1]
			}
			if prio > bestPriority || (prio == bestPriority && p.ProcessID > pid) {
				pid = p.ProcessID
				csrf = candCSRF
				bestPriority = prio
			}
		}
		if pid == 0 {
			recordLSFailScan()
			return 0, "", fmt.Errorf("language_server not found")
		}
		netstatOut, err := runCmdTimeout(5*time.Second, "netstat", "-ano", "-p", "tcp")
		if err != nil {
			recordLSFailScan()
			return 0, "", err
		}
		pidStr := strconv.Itoa(pid)
		for _, rawLine := range bytes.Split(netstatOut, []byte("\n")) {
			line := strings.TrimSpace(string(rawLine))
			if !strings.HasPrefix(line, "TCP") {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 5 && strings.EqualFold(fields[3], "LISTENING") && fields[4] == pidStr {
				localAddr := fields[1]
				if idx := strings.LastIndex(localAddr, ":"); idx != -1 {
					if p, convErr := strconv.Atoi(localAddr[idx+1:]); convErr == nil && p > 0 {
						cacheFoundLS(p, csrf)
						return p, csrf, nil
					}
				}
			}
		}
		recordLSFailScan()
		return 0, "", fmt.Errorf("language_server has no listen port")
	}

	out, err := runCmdTimeout(5*time.Second, "ps", "-axo", "pid=,command=")
	if err != nil {
		lsLookupMu.Lock()
		lastLSFailScan = time.Now()
		lsLookupMu.Unlock()
		return 0, "", err
	}
	var bestPID, bestPriority int
	var csrf string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		ok, prio := inspector.ClassifyLanguageServerCmdline(line)
		if !ok {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pNum, convErr := strconv.Atoi(fields[0])
		if convErr != nil || pNum <= 0 {
			continue
		}
		if !inspector.IsAntigravityProcessBase(inspector.ExtractCmdExecutableBase(line)) {
			continue
		}
		var candCSRF string
		if m := lsCSRFRE.FindStringSubmatch(line); len(m) > 1 {
			candCSRF = m[1]
		}
		if prio > bestPriority || (prio == bestPriority && pNum > bestPID) {
			bestPID = pNum
			csrf = candCSRF
			bestPriority = prio
		}
	}
	if bestPID == 0 {
		lsLookupMu.Lock()
		lastLSFailScan = time.Now()
		lsLookupMu.Unlock()
		return 0, "", fmt.Errorf("language_server not found")
	}
	pid := strconv.Itoa(bestPID)
	var ports []int
	seenPorts := make(map[int]bool)
	tryLsof := func() error {
		lsof, err := runCmdTimeout(5*time.Second, "lsof", "-nP", "-p", pid, "-a", "-iTCP", "-sTCP:LISTEN")
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(lsof), "\n") {
			m := lsListenRE.FindStringSubmatch(line)
			if len(m) < 2 {
				continue
			}
			if p, convErr := strconv.Atoi(m[1]); convErr == nil && p > 0 && !seenPorts[p] {
				seenPorts[p] = true
				ports = append(ports, p)
			}
		}
		return nil
	}
	trySS := func() {
		ssOut, ssErr := runCmdTimeout(5*time.Second, "ss", "-H", "-tlnp")
		if ssErr != nil {
			return
		}
		pidMarkerComma := fmt.Sprintf("pid=%d,", bestPID)
		pidMarkerClose := fmt.Sprintf("pid=%d)", bestPID)
		for _, line := range strings.Split(string(ssOut), "\n") {
			if !strings.Contains(line, pidMarkerComma) && !strings.Contains(line, pidMarkerClose) {
				continue
			}
			for _, f := range strings.Fields(line) {
				if idx := strings.LastIndex(f, ":"); idx != -1 {
					if p, convErr := strconv.Atoi(f[idx+1:]); convErr == nil && p > 0 && !seenPorts[p] {
						seenPorts[p] = true
						ports = append(ports, p)
					}
				}
			}
		}
	}
	var lsofErr error
	if runtime.GOOS == "linux" {
		trySS()
		if len(ports) == 0 {
			lsofErr = tryLsof()
		}
	} else {
		lsofErr = tryLsof()
		if len(ports) == 0 {
			trySS()
		}
	}
	if len(ports) == 0 {
		lsLookupMu.Lock()
		lastLSFailScan = time.Now()
		lsLookupMu.Unlock()
		if lsofErr != nil {
			return 0, "", fmt.Errorf("lsof language_server: %w", lsofErr)
		}
		return 0, "", fmt.Errorf("language_server has no listen port")
	}
	cacheFoundLS(ports[0], csrf)
	return ports[0], csrf, nil
}
