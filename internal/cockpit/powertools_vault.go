package cockpit

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	powerToolsActiveService          = geminiKeyringService
	powerToolsActiveAccount          = geminiLegacyKeyringAccount
	powerToolsActiveUnifiedAccount   = geminiUnifiedKeyringAccount
	powerToolsActiveWinTarget        = geminiLegacyWinCredTarget
	powerToolsActiveUnifiedWinTarget = geminiUnifiedWinCredTarget
	powerToolsVaultService           = "agy-powertools-account"
	powerToolsWinVaultPrefix         = "agy-powertools:account:"
	powerToolsGoKeyringPrefix        = "go-keyring-base64:"
	powerToolsMaxUnwrapDepth         = 2
	powerToolsSecretToolLabel        = "Agy Powertools"
	powerToolsSecretToolTimout       = 8 * time.Second
)

// powerToolsVault abstracts OS credential storage (macOS Keychain, Windows Credential Manager,
// Linux Secret Service) for both active Antigravity credentials and Power Tools saved slots.
type powerToolsVault interface {
	Supported() bool
	ReadActive() (data []byte, exists bool, err error)
	WriteActive(data []byte) error
	ReadSaved(accountID string) (data []byte, exists bool, err error)
	WriteSaved(accountID string, data []byte) error
}

// powerToolsVaultFactory is a test seam allowing unit tests to inject an in-memory vault
// without touching the host OS keychain or credential manager.
var powerToolsVaultFactory = func() powerToolsVault {
	return osPowerToolsVault{}
}

func clearBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// powerToolsShortHash matches agy-powertools' shortHash(buffer):
// uppercase first 12 hex characters of SHA-256 over the raw credential bytes.
func powerToolsShortHash(blob []byte) string {
	if len(blob) == 0 {
		return ""
	}
	sum := sha256.Sum256(blob)
	return strings.ToUpper(hex.EncodeToString(sum[:])[:12])
}

// powerToolsRefreshHash matches agy-powertools' hashSecretLower(refreshToken):
// lowercase first 12 hex characters of SHA-256 over the trimmed refresh_token.
func powerToolsRefreshHash(refreshToken string) string {
	clean := strings.TrimSpace(refreshToken)
	if clean == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(clean))
	return strings.ToLower(hex.EncodeToString(sum[:])[:12])
}

type powerToolsCredentialMeta struct {
	Email         string
	EmailSource   string // "" or "unverified-jwt"
	EmailConflict bool
	Hash          string
	RefreshHash   string
	Unified       bool
	OAuth         *parsedOAuth
}

func decodeStrictPowerToolsBase64(encoded string) []byte {
	compact := compactBase64(encoded)
	if compact == "" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(compact)
	if err != nil || len(decoded) == 0 {
		return nil
	}
	return decoded
}

func parseFlexibleExpiry(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Time{}
}

func extractPowerToolsCredentialMeta(blob []byte) powerToolsCredentialMeta {
	meta := powerToolsCredentialMeta{
		Hash: powerToolsShortHash(blob),
	}
	if len(blob) == 0 {
		return meta
	}
	inner := extractPowerToolsCredentialMetaDepth(blob, 0, "")
	inner.Hash = meta.Hash
	return inner
}

func extractPowerToolsCredentialMetaDepth(raw []byte, depth int, outerEmail string) powerToolsCredentialMeta {
	if len(raw) == 0 || depth > powerToolsMaxUnwrapDepth {
		return powerToolsCredentialMeta{}
	}
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, powerToolsGoKeyringPrefix) {
		if depth >= powerToolsMaxUnwrapDepth {
			return powerToolsCredentialMeta{}
		}
		decoded := decodeStrictPowerToolsBase64(strings.TrimPrefix(trimmed, powerToolsGoKeyringPrefix))
		if len(decoded) == 0 {
			return powerToolsCredentialMeta{}
		}
		defer clearBytes(decoded)
		return extractPowerToolsCredentialMetaDepth(decoded, depth+1, outerEmail)
	}
	if !strings.HasPrefix(trimmed, "{") {
		return powerToolsCredentialMeta{}
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil || parsed == nil {
		return powerToolsCredentialMeta{}
	}

	normalizeValidEmail := func(v any) string {
		s, ok := v.(string)
		if !ok {
			return ""
		}
		norm := strings.ToLower(strings.TrimSpace(s))
		if isPowerToolsValidEmail(norm) {
			return norm
		}
		return ""
	}

	direct := normalizeValidEmail(parsed["id_token_email"])
	outerJWT, _ := parsed["id_token"].(string)
	var tokenMap map[string]any
	if tm, ok := parsed["token"].(map[string]any); ok {
		tokenMap = tm
	}
	var tokenJWT string
	if tokenMap != nil {
		tokenJWT, _ = tokenMap["id_token"].(string)
	}

	jwtEmail, jwtExp := jwtEmailAndExp(outerJWT)
	if !isPowerToolsValidEmail(jwtEmail) {
		jwtEmail = ""
	}
	tokenJWTEmail, tokenJWTExp := jwtEmailAndExp(tokenJWT)
	if !isPowerToolsValidEmail(tokenJWTEmail) {
		tokenJWTEmail = ""
	}

	emailConflict := false
	for _, claim := range []string{jwtEmail, tokenJWTEmail} {
		if claim == "" {
			continue
		}
		if (direct != "" && claim != direct) || (outerEmail != "" && claim != outerEmail) {
			emailConflict = true
		}
	}

	email := direct
	emailSource := ""
	if email == "" {
		rawEmailField, hasField := parsed["id_token_email"]
		emptyField := !hasField || rawEmailField == nil
		if s, ok := rawEmailField.(string); ok && strings.TrimSpace(s) == "" {
			emptyField = true
		}
		if emptyField {
			if strings.TrimSpace(outerJWT) != "" {
				email = jwtEmail
			} else {
				email = tokenJWTEmail
			}
			if email != "" {
				emailSource = "unverified-jwt"
			}
		}
	}

	var accessToken, refreshToken, tokenScope string
	var expiry time.Time
	var expiresIn int64
	if tokenMap != nil {
		accessToken, _ = tokenMap["access_token"].(string)
		refreshToken, _ = tokenMap["refresh_token"].(string)
		tokenScope, _ = tokenMap["scope"].(string)
		if expStr, ok := tokenMap["expiry"].(string); ok {
			expiry = parseFlexibleExpiry(expStr)
		}
		if expNum, ok := tokenMap["expires_in"].(float64); ok && expNum > 0 {
			expiresIn = int64(expNum)
		}
	}
	if refreshToken == "" {
		refreshToken, _ = parsed["refresh_token"].(string)
	}
	if accessToken == "" {
		accessToken, _ = parsed["access_token"].(string)
	}

	refreshHash := powerToolsRefreshHash(refreshToken)
	unified, _ := parsed["unified"].(bool)
	authMethod, _ := parsed["auth_method"].(string)

	var oauth *parsedOAuth
	if strings.TrimSpace(accessToken) != "" || strings.TrimSpace(refreshToken) != "" {
		idTok := strings.TrimSpace(outerJWT)
		if idTok == "" {
			idTok = strings.TrimSpace(tokenJWT)
		}
		exp := expiry
		if exp.IsZero() {
			if !jwtExp.IsZero() {
				exp = jwtExp
			} else if !tokenJWTExp.IsZero() {
				exp = tokenJWTExp
			} else if expiresIn > 0 {
				exp = time.Now().Add(time.Duration(expiresIn) * time.Second)
			} else {
				exp = time.Now().Add(50 * time.Minute)
			}
		}
		oauth = &parsedOAuth{
			AccessToken:  strings.TrimSpace(accessToken),
			RefreshToken: strings.TrimSpace(refreshToken),
			IDToken:      idTok,
			Email:        email,
			Expiry:       exp,
			ExpiresIn:    expiresIn,
			AuthMethod:   strings.TrimSpace(authMethod),
			Scope:        strings.TrimSpace(tokenScope),
			Unified:      unified,
		}
	}

	if nestedTokB64, ok := parsed["token"].(string); ok && strings.TrimSpace(nestedTokB64) != "" && depth < powerToolsMaxUnwrapDepth {
		if innerBytes := decodeStrictPowerToolsBase64(nestedTokB64); len(innerBytes) > 0 {
			defer clearBytes(innerBytes)
			nextOuter := outerEmail
			if direct != "" {
				nextOuter = direct
			}
			nested := extractPowerToolsCredentialMetaDepth(innerBytes, depth+1, nextOuter)
			if nested.EmailConflict {
				emailConflict = true
			}
			if nested.Unified {
				unified = true
			}
			if email == "" && nested.Email != "" {
				email = nested.Email
				emailSource = nested.EmailSource
			}
			if refreshHash == "" && nested.RefreshHash != "" {
				refreshHash = nested.RefreshHash
			}
			if oauth == nil && nested.OAuth != nil {
				oauth = nested.OAuth
			}
		}
	}

	if emailConflict {
		return powerToolsCredentialMeta{
			EmailConflict: true,
			RefreshHash:   refreshHash,
			Unified:       unified,
		}
	}
	if oauth != nil {
		if oauth.Email == "" && email != "" {
			oauth.Email = email
		}
		if unified {
			oauth.Unified = true
		}
	}
	return powerToolsCredentialMeta{
		Email:       email,
		EmailSource: emailSource,
		RefreshHash: refreshHash,
		Unified:     unified,
		OAuth:       oauth,
	}
}

type osPowerToolsVault struct {
	goos string
}

func (v osPowerToolsVault) effectiveGOOS() string {
	if v.goos != "" {
		return v.goos
	}
	return runtime.GOOS
}

func (v osPowerToolsVault) Supported() bool {
	switch v.effectiveGOOS() {
	case "darwin", "windows":
		return true
	case "linux":
		if _, err := linuxSecretToolLookFn("secret-tool"); err != nil {
			return false
		}
		return strings.TrimSpace(os.Getenv("DBUS_SESSION_BUS_ADDRESS")) != "" ||
			strings.TrimSpace(os.Getenv("DISPLAY")) != "" ||
			strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""
	default:
		return false
	}
}

func (v osPowerToolsVault) readActiveSlot(unified bool) ([]byte, bool, error) {
	account := powerToolsActiveAccount
	winTarget := powerToolsActiveWinTarget
	if unified {
		account = powerToolsActiveUnifiedAccount
		winTarget = powerToolsActiveUnifiedWinTarget
	}
	switch v.effectiveGOOS() {
	case "darwin":
		return readMacKeychainGenericPassword(powerToolsActiveService, account, false)
	case "windows":
		return winCredReadFn(winTarget)
	case "linux":
		return readLinuxSecretTool(powerToolsActiveService, account)
	default:
		return nil, false, fmt.Errorf("powertools credential vault unsupported on %s", v.effectiveGOOS())
	}
}

func (v osPowerToolsVault) writeActiveSlot(unified bool, data []byte) error {
	account := powerToolsActiveAccount
	winTarget := powerToolsActiveWinTarget
	if unified {
		account = powerToolsActiveUnifiedAccount
		winTarget = powerToolsActiveUnifiedWinTarget
	}
	switch v.effectiveGOOS() {
	case "darwin":
		return writeMacKeychainGenericPassword(powerToolsActiveService, account, string(data))
	case "windows":
		return winCredWriteFn(winTarget, account, data)
	case "linux":
		return writeLinuxSecretTool(powerToolsActiveService, account, data)
	default:
		return fmt.Errorf("powertools credential vault unsupported on %s", v.effectiveGOOS())
	}
}

func (v osPowerToolsVault) deleteActiveSlot(unified bool) error {
	account := powerToolsActiveAccount
	winTarget := powerToolsActiveWinTarget
	if unified {
		account = powerToolsActiveUnifiedAccount
		winTarget = powerToolsActiveUnifiedWinTarget
	}
	switch v.effectiveGOOS() {
	case "darwin":
		return deleteMacKeychainGenericPassword(powerToolsActiveService, account)
	case "windows":
		return winCredDeleteFn(winTarget)
	case "linux":
		return deleteLinuxSecretTool(powerToolsActiveService, account)
	default:
		return fmt.Errorf("powertools credential vault unsupported on %s", v.effectiveGOOS())
	}
}

func (v osPowerToolsVault) ReadActive() ([]byte, bool, error) {
	if isAntigravityUnifiedSessionActive() {
		data, exists, err := v.readActiveSlot(true)
		if err != nil || exists {
			return data, exists, err
		}
	}
	return v.readActiveSlot(false)
}

func (v osPowerToolsVault) WriteActive(data []byte) error {
	if len(data) == 0 {
		return errors.New("empty credential payload")
	}
	meta := extractPowerToolsCredentialMeta(data)
	if meta.Unified {
		if err := v.writeActiveSlot(true, data); err != nil {
			return err
		}
		if flagPath := antigravityUnifiedSessionFlagPath(); flagPath != "" {
			if err := markAntigravityUnifiedSessionFlag(flagPath); err != nil {
				_ = v.deleteActiveSlot(true)
				return fmt.Errorf("mark unified session flag: %w", err)
			}
		}
		return nil
	}
	if err := v.writeActiveSlot(false, data); err != nil {
		return err
	}
	if err := v.deleteActiveSlot(true); err != nil {
		return fmt.Errorf("clear unified active credential: %w", err)
	}
	if err := clearAntigravityUnifiedSessionFiles(); err != nil {
		return fmt.Errorf("clear unified session flag: %w", err)
	}
	return nil
}

func (v osPowerToolsVault) ReadSaved(accountID string) ([]byte, bool, error) {
	accountID = strings.TrimSpace(accountID)
	if !isPowerToolsValidAccountID(accountID) {
		return nil, false, errors.New("invalid powertools account id")
	}
	switch v.effectiveGOOS() {
	case "darwin":
		return readMacKeychainGenericPassword(powerToolsVaultService, accountID, true)
	case "windows":
		return winCredReadFn(powerToolsWinVaultPrefix + accountID)
	case "linux":
		return readLinuxSecretTool(powerToolsVaultService, accountID)
	default:
		return nil, false, fmt.Errorf("powertools credential vault unsupported on %s", v.effectiveGOOS())
	}
}

func (v osPowerToolsVault) WriteSaved(accountID string, data []byte) error {
	accountID = strings.TrimSpace(accountID)
	if !isPowerToolsValidAccountID(accountID) {
		return errors.New("invalid powertools account id")
	}
	if len(data) == 0 {
		return errors.New("empty credential payload")
	}
	switch v.effectiveGOOS() {
	case "darwin":
		return writeMacKeychainGenericPassword(powerToolsVaultService, accountID, string(data))
	case "windows":
		return winCredWriteFn(powerToolsWinVaultPrefix+accountID, powerToolsActiveAccount, data)
	case "linux":
		return writeLinuxSecretTool(powerToolsVaultService, accountID, data)
	default:
		return fmt.Errorf("powertools credential vault unsupported on %s", v.effectiveGOOS())
	}
}

var linuxSecretToolExecFn = runMacKeychainCmd

func readLinuxSecretTool(service, username string) ([]byte, bool, error) {
	if _, err := linuxSecretToolLookFn("secret-tool"); err != nil {
		return nil, false, fmt.Errorf("secret-tool not installed: %w", err)
	}
	res := linuxSecretToolExecFn(powerToolsSecretToolTimout, "", "secret-tool", "lookup", "service", service, "username", username)
	if res.Err == nil && res.ExitCode == 0 {
		if len(res.Stdout) == 0 {
			return nil, false, nil
		}
		out := make([]byte, len(res.Stdout))
		copy(out, res.Stdout)
		return out, true, nil
	}
	stderr := strings.TrimSpace(string(res.Stderr))
	if res.ExitCode == 1 && stderr == "" {
		return nil, false, nil
	}
	if stderr != "" {
		return nil, false, fmt.Errorf("secret-tool lookup failed: %s", stderr)
	}
	return nil, false, fmt.Errorf("secret-tool lookup failed: %w", res.Err)
}

func writeLinuxSecretTool(service, username string, data []byte) error {
	if _, err := linuxSecretToolLookFn("secret-tool"); err != nil {
		return fmt.Errorf("secret-tool not installed: %w", err)
	}
	res := linuxSecretToolExecFn(
		powerToolsSecretToolTimout,
		string(data),
		"secret-tool",
		"store",
		"--label="+powerToolsSecretToolLabel,
		"service", service,
		"username", username,
	)
	if res.Err == nil && res.ExitCode == 0 {
		return nil
	}
	stderr := redactMacKeychainSecret(strings.TrimSpace(string(res.Stderr)), string(data))
	if stderr != "" {
		return fmt.Errorf("secret-tool store failed: %s", stderr)
	}
	if res.Err != nil {
		return fmt.Errorf("secret-tool store failed: %w", res.Err)
	}
	return fmt.Errorf("secret-tool store failed (exit %d)", res.ExitCode)
}

func deleteLinuxSecretTool(service, username string) error {
	if _, err := linuxSecretToolLookFn("secret-tool"); err != nil {
		return fmt.Errorf("secret-tool not installed: %w", err)
	}
	res := linuxSecretToolExecFn(
		powerToolsSecretToolTimout,
		"",
		"secret-tool",
		"clear",
		"service", service,
		"username", username,
	)
	if res.Err == nil && res.ExitCode == 0 {
		return nil
	}
	stderr := strings.TrimSpace(string(res.Stderr))
	if res.ExitCode == 1 && stderr == "" {
		return nil
	}
	if stderr != "" {
		return fmt.Errorf("secret-tool clear failed: %s", stderr)
	}
	if res.Err != nil {
		return fmt.Errorf("secret-tool clear failed: %w", res.Err)
	}
	return fmt.Errorf("secret-tool clear failed (exit %d)", res.ExitCode)
}

// clearAntigravityCredentialUserScope removes <userData>/credential-user-scope across all OSes
// whether it is a regular file or directory (refusing symlinks), matching agy-powertools and
// Cockpit Tools cleanup to avoid stale user scope caches after switching accounts.
func clearAntigravityCredentialUserScope() {
	for _, dir := range antigravityUserDataDirs() {
		scopePath := filepath.Join(dir, "credential-user-scope")
		fi, err := os.Lstat(scopePath)
		if err != nil {
			continue
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if fi.IsDir() {
			_ = os.RemoveAll(scopePath)
		} else if fi.Mode().IsRegular() {
			_ = os.Remove(scopePath)
		}
	}
}

// clearWindowsCredentialUserScope is retained as a helper alias delegating to cross-platform cleanup.
func clearWindowsCredentialUserScope() {
	clearAntigravityCredentialUserScope()
}

// clearStandaloneJetskiOAuthFile removes ~/.gemini/jetski-standalone-oauth-token and any
// antigravity-oauth-token helper files if they are regular non-symlink files so stale
// standalone OAuth tokens cannot conflict with a switched Power Tools credential whose
// envelope format omits direct OAuth JSON fields.
func clearStandaloneJetskiOAuthFile() {
	paths := make([]string, 0, 4)
	if p := jetskiOAuthPath(); p != "" {
		paths = append(paths, p)
	}
	paths = append(paths, antigravityOAuthTargetPaths()...)
	for _, path := range paths {
		if path == "" {
			continue
		}
		fi, err := os.Lstat(path)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		_ = os.Remove(path)
	}
}
