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
	"sort"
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
	ErrSwitchReauthRequired       = errors.New("antigravity requires manual sign-in on the host")
	ErrSwitchKeychainWriteFailed  = errors.New("failed to update system credential store")
	ErrSwitchOAuthUnavailable     = errors.New("account oauth credentials unavailable")
)

var (
	ya29RE     = regexp.MustCompile(`ya29\.[A-Za-z0-9._-]+`)
	refreshRE  = regexp.MustCompile(`1//[A-Za-z0-9_-]+`)
	jwtRE      = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)
	lsCSRFRE   = regexp.MustCompile(`--csrf_token[=\s]+([0-9a-fA-F-]+)`)
	lsListenRE = regexp.MustCompile(`(?:127\.0\.0\.1|\[::1\]|localhost|\*):(\d+)\s+\(LISTEN\)`)
)

type jetskiOAuthFile struct {
	Token struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		Expiry       string `json:"expiry"`
		ExpiresIn    int64  `json:"expires_in,omitempty"`
		Scope        string `json:"scope,omitempty"`
	} `json:"token"`
	AuthMethod   string `json:"auth_method"`
	IDToken      string `json:"id_token,omitempty"`
	IDTokenEmail string `json:"id_token_email,omitempty"`
	Unified      bool   `json:"unified,omitempty"`
}

type parsedOAuth struct {
	AccessToken            string
	RefreshToken           string
	IDToken                string
	Email                  string
	Expiry                 time.Time
	ExpiresIn              int64
	IsGCPToS               *bool
	AuthMethod             string
	Scope                  string
	Unified                bool
	AuthMetadataIncomplete bool
}

// applyLanguageServerOAuth is the post-Cockpit hook. Tests replace it.
var applyLanguageServerOAuth = applyJetskiOAuthAndRelaunch

// Test seams for applyJetskiOAuthAndRelaunch and pre-switch launch capability checks.
var (
	fetchAccountOAuthFn            = fetchAccountOAuth
	writeGeminiKeychainFn          = writeGeminiKeychainOAuth
	quitBeforeRelaunchFn           = quitRunningAntigravity
	relaunchSettleDelay            = 800 * time.Millisecond
	launchAntigravityFn            = launchAntigravityWithCockpitProxy
	waitLiveUserEmailFn            = waitLiveUserEmail
	probeDesktopLaunchCapabilityFn = inspector.ProbeDesktopLaunchCapabilityFresh
	preSwitchLaunchCheckFn         = defaultPreSwitchLaunchCheck
)

func checkSwitchDesktopLaunchCapabilityForOS(goos string, capInfo inspector.DesktopLaunchCapability) error {
	// Linux switches use launchLinuxAntigravity() (systemd user services or standalone
	// language_server) rather than requiring a graphical desktop session.
	if goos == "linux" {
		return nil
	}
	if capInfo.CanLaunch {
		return nil
	}
	switch capInfo.Reason {
	case inspector.LaunchReasonNonInteractiveSession:
		return inspector.ErrDesktopNonInteractiveSession
	case inspector.LaunchReasonGUISessionUnavailable:
		return inspector.ErrDesktopGUISessionUnavailable
	case inspector.LaunchReasonUnsupportedOS:
		return inspector.ErrDesktopUnsupportedOS
	case inspector.LaunchReasonProfileIsolated:
		return ErrSwitchProfileIsolated
	default:
		// LaunchReasonAppNotFound is intentionally not rejected before inspecting the
		// live Antigravity process: custom install locations are captured during quit
		// into switchRelaunchAppPath for PreferredAppPath relaunch.
		return nil
	}
}

func defaultPreSwitchLaunchCheck() error {
	if runtime.GOOS == "linux" {
		return nil
	}
	return checkSwitchDesktopLaunchCapabilityForOS(runtime.GOOS, probeDesktopLaunchCapabilityFn())
}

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

	// Fail fast before quitting Antigravity or mutating credential stores when this host
	// session cannot relaunch desktop windows (e.g. Windows Session 0).
	if err := preSwitchLaunchCheckFn(); err != nil {
		return err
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

	// Guard against WS fallback self-sabotage: Cockpit Tools' request.get_accounts_with_tokens
	// payload omits oauth_client_key, id_token, is_gcp_tos, granted_scopes, and unified.
	// If Cockpit Tools just completed request.switch_account and created the Antigravity 2.41+
	// unified session flag (~/.gemini/antigravity-unified-session), overwriting the legacy slot
	// and deleting unified files/keychain would destroy the exact session Cockpit Tools wrote.
	if tok.AuthMetadataIncomplete && !tok.Unified && isAntigravityUnifiedSessionActive() {
		if tok.Email != "" {
			syncGeminiGoogleAccounts(tok.Email)
		}
		clearAntigravityCredentialUserScope()
		if want != "" {
			syncAntigravityAppStorageOnboarding(want, tok.IsGCPToS)
		}
		slog.Info(fmt.Sprintf("[Cockpit] preserving active Antigravity unified session for %s (WS token payload omits OAuth metadata); relaunching Antigravity", logx.MaskEmail(want)))
	} else {
		if err := writeJetskiOAuthFile(tok); err != nil {
			slog.Warn("[Cockpit] jetski oauth write failed", "err", err)
		}
		if tok.Email != "" {
			syncGeminiGoogleAccounts(tok.Email)
		}
		if err := writeGeminiKeychainFn(tok); err != nil {
			return fmt.Errorf("%w: %v", ErrSwitchKeychainWriteFailed, err)
		}
		clearAntigravityCredentialUserScope()
		if want != "" {
			syncAntigravityAppStorageOnboarding(want, tok.IsGCPToS)
		}

		slog.Info(fmt.Sprintf("[Cockpit] wrote language-server oauth for %s (unified=%t, auth_method=%s); relaunching Antigravity with proxy", logx.MaskEmail(want), tok.Unified, effectiveAuthMethod(tok)))
	}
	if err := launchAntigravityFn(); err != nil {
		return err
	}
	invalidateLanguageServerCache()
	live, err := waitLiveUserEmailFn(30 * time.Second)
	if err != nil {
		if errors.Is(err, ErrSwitchReauthRequired) || errors.Is(err, ErrNoSignedInUser) {
			invalidateLanguageServerCache()
			return fmt.Errorf("%w: Antigravity relaunched unauthenticated for %s", ErrSwitchReauthRequired, logx.MaskEmail(want))
		}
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

const (
	windowsCredMaxBlobSize = 2560

	geminiKeyringService           = "gemini"
	geminiLegacyKeyringAccount     = "antigravity"
	geminiUnifiedKeyringAccount    = "antigravity-unified"
	geminiLegacyWinCredTarget      = "gemini:antigravity"
	geminiUnifiedWinCredTarget     = "gemini:antigravity-unified"
	antigravityUnifiedFlagFileName = "antigravity-unified-session"
	antigravityUnifiedFlagSuffix   = "-unified-session"
	antigravityUnifiedTokenSuffix  = "-unified"
)

// Platform credential seams so Windows, macOS, and Linux dual-slot credential flows
// can be unit-tested deterministically on any host OS without mutating real keychains.
var (
	winCredReadFn         = readWindowsGenericCredential
	winCredWriteFn        = writeWindowsGenericCredentialBytes
	winCredDeleteFn       = deleteWindowsGenericCredential
	linuxSecretToolLookFn = exec.LookPath
)

func antigravityUnifiedSessionFlagPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".gemini", antigravityUnifiedFlagFileName)
}

func isAntigravityUnifiedSessionActive() bool {
	flagPath := antigravityUnifiedSessionFlagPath()
	if flagPath == "" {
		return false
	}
	_, err := os.Stat(flagPath)
	return err == nil
}

func markAntigravityUnifiedSessionFlag(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode().IsRegular() {
			return nil
		}
		return fmt.Errorf("refusing to write non-regular unified session flag %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			if fi, statErr := os.Lstat(path); statErr == nil && fi.Mode().IsRegular() {
				return nil
			}
		}
		return err
	}
	return f.Close()
}

func removeRegularFileIfExists(path string) (bool, error) {
	if strings.TrimSpace(path) == "" {
		return false, nil
	}
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if !fi.Mode().IsRegular() {
		slog.Warn("[Cockpit] skipping non-regular file during unified session cleanup", "path", path)
		return false, nil
	}
	if err := os.Remove(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// clearAntigravityUnifiedSessionFiles removes Antigravity 2.41+'s unified-session routing
// flag (~/.gemini/antigravity-unified-session) as well as any file-fallback unified token
// and flag files (<tokenFilePath>-unified and <tokenFilePath>-unified-session) so legacy
// credential switches are not shadowed by a stale unified session slot.
func clearAntigravityUnifiedSessionFiles() error {
	var primaryErr error
	if flagPath := antigravityUnifiedSessionFlagPath(); flagPath != "" {
		removed, err := removeRegularFileIfExists(flagPath)
		if err != nil {
			primaryErr = err
		} else if removed {
			slog.Info("[Cockpit] removed Antigravity unified session flag", "path", flagPath)
		}
	}

	var tokenBasePaths []string
	if jp := jetskiOAuthPath(); jp != "" {
		tokenBasePaths = append(tokenBasePaths, jp)
	}
	tokenBasePaths = append(tokenBasePaths, antigravityOAuthTargetPaths()...)

	seen := make(map[string]struct{}, len(tokenBasePaths)*2)
	for _, base := range tokenBasePaths {
		for _, p := range []string{base + antigravityUnifiedFlagSuffix, base + antigravityUnifiedTokenSuffix} {
			clean := filepath.Clean(p)
			if _, dup := seen[clean]; dup {
				continue
			}
			seen[clean] = struct{}{}
			removed, err := removeRegularFileIfExists(clean)
			if err != nil {
				slog.Warn("[Cockpit] failed to remove unified fallback file", "path", clean, "err", err)
				if primaryErr == nil && strings.HasSuffix(clean, antigravityUnifiedFlagSuffix) {
					primaryErr = err
				}
				continue
			}
			if removed {
				slog.Info("[Cockpit] removed Antigravity unified fallback file", "path", clean)
			}
		}
	}
	return primaryErr
}

func deleteUnifiedGeminiKeyringForOS(goos string) error {
	switch goos {
	case "windows":
		return winCredDeleteFn(geminiUnifiedWinCredTarget)
	case "darwin":
		return deleteMacKeychainGenericPassword(geminiKeyringService, geminiUnifiedKeyringAccount)
	default:
		if _, err := linuxSecretToolLookFn("secret-tool"); err == nil {
			_ = deleteLinuxSecretTool(geminiKeyringService, geminiUnifiedKeyringAccount)
			_ = linuxSecretToolExecFn(5*time.Second, "", "secret-tool", "clear", "service", geminiKeyringService, "account", geminiUnifiedKeyringAccount)
		}
		return nil
	}
}

func effectiveAuthMethod(tok *parsedOAuth) string {
	if tok != nil {
		if m := strings.TrimSpace(tok.AuthMethod); m != "" {
			return m
		}
	}
	return "consumer"
}

// buildGeminiKeychainSecret encodes the Antigravity OAuth token for the current host OS.
func buildGeminiKeychainSecret(tok *parsedOAuth, maxBytes int) (string, error) {
	return buildGeminiKeychainSecretForOS(runtime.GOOS, tok, maxBytes)
}

// buildGeminiKeychainSecretForOS encodes the Antigravity OAuth token into the format expected
// by zalando/go-keyring on the target OS:
//   - macOS ("darwin"): wraps compact JSON in "go-keyring-base64:<base64>" (matching keyring_darwin.go).
//   - Windows & Linux: emits raw compact UTF-8 JSON (matching keyring_windows.go and keyring_linux.go,
//     which return CredentialBlob / Secret Service payloads verbatim without base64 decoding).
//
// When maxBytes > 0 (e.g. Windows CredWriteW 2560-byte cap), optional metadata fields are
// progressively trimmed (id_token -> expires_in -> id_token_email) so credential writes stay
// strictly within OS limits.
func buildGeminiKeychainSecretForOS(goos string, tok *parsedOAuth, maxBytes int) (string, error) {
	if tok == nil {
		return "", fmt.Errorf("nil oauth token")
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
	authMethod := effectiveAuthMethod(tok)
	scope := strings.TrimSpace(tok.Scope)
	idToken := strings.TrimSpace(tok.IDToken)

	encode := func(includeIDToken, includeEmail, includeExpiresIn bool) (string, error) {
		tokenObj := map[string]any{
			"access_token":  tok.AccessToken,
			"token_type":    "Bearer",
			"refresh_token": tok.RefreshToken,
			"expiry":        tok.Expiry.UTC().Format("2006-01-02T15:04:05.000000Z"),
		}
		if includeExpiresIn && expiresIn > 0 {
			tokenObj["expires_in"] = expiresIn
		}
		if scope != "" {
			tokenObj["scope"] = scope
		}
		env := map[string]any{
			"token":       tokenObj,
			"auth_method": authMethod,
		}
		if tok.Unified {
			env["unified"] = true
		}
		if includeIDToken && idToken != "" {
			env["id_token"] = idToken
		}
		if includeEmail && email != "" {
			env["id_token_email"] = email
		}
		raw, err := json.Marshal(env)
		if err != nil {
			return "", err
		}
		if goos == "darwin" {
			return "go-keyring-base64:" + base64.StdEncoding.EncodeToString(raw), nil
		}
		return string(raw), nil
	}

	secret, err := encode(true, true, true)
	if err != nil {
		return "", err
	}
	if maxBytes > 0 && len(secret) > maxBytes {
		if trimmed, tErr := encode(false, true, true); tErr == nil {
			secret = trimmed
		}
	}
	if maxBytes > 0 && len(secret) > maxBytes {
		if trimmed, tErr := encode(false, true, false); tErr == nil {
			secret = trimmed
		}
	}
	if maxBytes > 0 && len(secret) > maxBytes {
		if trimmed, tErr := encode(false, false, false); tErr == nil {
			secret = trimmed
		}
	}
	return secret, nil
}

func writeGeminiKeychainOAuth(tok *parsedOAuth) error {
	return writeGeminiKeychainOAuthForOS(runtime.GOOS, tok)
}

func writeGeminiKeychainOAuthForOS(goos string, tok *parsedOAuth) error {
	maxBytes := 0
	if goos == "windows" {
		maxBytes = windowsCredMaxBlobSize
	}
	secret, err := buildGeminiKeychainSecretForOS(goos, tok, maxBytes)
	if err != nil {
		return err
	}

	if tok.Unified {
		switch goos {
		case "windows":
			if err := winCredWriteFn(geminiUnifiedWinCredTarget, geminiUnifiedKeyringAccount, []byte(secret)); err != nil {
				return fmt.Errorf("windows unified credential write: %w", err)
			}
			if flagPath := antigravityUnifiedSessionFlagPath(); flagPath != "" {
				if err := markAntigravityUnifiedSessionFlag(flagPath); err != nil {
					_ = deleteUnifiedGeminiKeyringForOS(goos)
					return fmt.Errorf("mark unified session flag: %w", err)
				}
			}
			slog.Info(fmt.Sprintf("[Cockpit] updated Windows Credential Manager gemini/antigravity-unified for %s", logx.MaskEmail(tok.Email)))
			return nil

		case "darwin":
			if err := writeMacKeychainGenericPassword(geminiKeyringService, geminiUnifiedKeyringAccount, secret); err != nil {
				return err
			}
			if flagPath := antigravityUnifiedSessionFlagPath(); flagPath != "" {
				if err := markAntigravityUnifiedSessionFlag(flagPath); err != nil {
					_ = deleteUnifiedGeminiKeyringForOS(goos)
					return fmt.Errorf("mark unified session flag: %w", err)
				}
			}
			slog.Info(fmt.Sprintf("[Cockpit] updated keychain gemini/antigravity-unified for %s", logx.MaskEmail(tok.Email)))
			return nil

		default:
			if _, err := linuxSecretToolLookFn("secret-tool"); err == nil {
				_ = writeLinuxSecretTool(geminiKeyringService, geminiUnifiedKeyringAccount, []byte(secret))
				_ = linuxSecretToolExecFn(5*time.Second, secret, "secret-tool", "store", "--label=antigravity-unified", "service", geminiKeyringService, "account", geminiUnifiedKeyringAccount)
				slog.Info(fmt.Sprintf("[Cockpit] updated secret-tool gemini/antigravity-unified for %s", logx.MaskEmail(tok.Email)))
			}
			if flagPath := antigravityUnifiedSessionFlagPath(); flagPath != "" {
				if err := markAntigravityUnifiedSessionFlag(flagPath); err != nil {
					_ = deleteUnifiedGeminiKeyringForOS(goos)
					return fmt.Errorf("mark unified session flag: %w", err)
				}
			}
			return nil
		}
	}

	switch goos {
	case "windows":
		if err := winCredWriteFn(geminiLegacyWinCredTarget, geminiLegacyKeyringAccount, []byte(secret)); err != nil {
			return fmt.Errorf("windows credential write: %w", err)
		}
		if err := deleteUnifiedGeminiKeyringForOS(goos); err != nil {
			return fmt.Errorf("windows unified credential clear: %w", err)
		}
		if err := clearAntigravityUnifiedSessionFiles(); err != nil {
			return fmt.Errorf("clear unified session flag: %w", err)
		}
		slog.Info(fmt.Sprintf("[Cockpit] updated Windows Credential Manager gemini/antigravity (and cleared antigravity-unified) for %s", logx.MaskEmail(tok.Email)))
		return nil

	case "darwin":
		if err := writeMacKeychainGenericPassword(geminiKeyringService, geminiLegacyKeyringAccount, secret); err != nil {
			return err
		}
		if err := deleteUnifiedGeminiKeyringForOS(goos); err != nil {
			return fmt.Errorf("macOS unified keychain clear: %w", err)
		}
		if err := clearAntigravityUnifiedSessionFiles(); err != nil {
			return fmt.Errorf("clear unified session flag: %w", err)
		}
		slog.Info(fmt.Sprintf("[Cockpit] updated keychain gemini/antigravity (and cleared antigravity-unified) for %s", logx.MaskEmail(tok.Email)))
		return nil

	default:
		// Linux / Headless:
		// Secret Service (secret-tool) is optional.
		// Primary credential store for language_server is jetski-standalone-oauth-token and google_accounts.json.
		if _, err := linuxSecretToolLookFn("secret-tool"); err == nil {
			_ = writeLinuxSecretTool(geminiKeyringService, geminiLegacyKeyringAccount, []byte(secret))
			_ = linuxSecretToolExecFn(5*time.Second, secret, "secret-tool", "store", "--label=antigravity", "service", geminiKeyringService, "account", geminiLegacyKeyringAccount)
			_ = deleteUnifiedGeminiKeyringForOS(goos)
			slog.Info(fmt.Sprintf("[Cockpit] updated secret-tool gemini/antigravity (and cleared antigravity-unified) for %s", logx.MaskEmail(tok.Email)))
		}
		if err := clearAntigravityUnifiedSessionFiles(); err != nil {
			return fmt.Errorf("clear unified session flag: %w", err)
		}
		return nil
	}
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
	if preferred := getSwitchRelaunchAppPath(); preferred != "" {
		opts.PreferredAppPath = preferred
	}
	if extraArgs := getSwitchRelaunchExtraArgs(); len(extraArgs) > 0 {
		opts.ExtraArgs = extraArgs
	}
	if opts.ProxyURL != "" {
		slog.Info(fmt.Sprintf("[Cockpit] launching Antigravity with proxy %s", redactProxyURL(opts.ProxyURL)), "extra_args", opts.ExtraArgs)
	} else if len(opts.ExtraArgs) > 0 {
		slog.Info("[Cockpit] launching Antigravity without global proxy", "extra_args", opts.ExtraArgs)
	} else {
		slog.Info("[Cockpit] launching Antigravity without global proxy")
	}
	return inspector.LaunchDesktopApp(opts)
}

func resolveAccountEmail(accountID string) string {
	if IsAccountBackendDisabled() {
		return ""
	}
	if b := ActiveAccountBackend(); b != nil {
		if resolved := b.ResolveAccountEmail(accountID); resolved != "" {
			return resolved
		}
	}
	return resolveCockpitAccountEmail(accountID)
}

func resolveCockpitAccountEmail(accountID string) string {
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

func cloneParsedOAuth(src *parsedOAuth) *parsedOAuth {
	if src == nil {
		return nil
	}
	cp := *src
	if src.IsGCPToS != nil {
		v := *src.IsGCPToS
		cp.IsGCPToS = &v
	}
	return &cp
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
			tok := cloneParsedOAuth(cachedOAuthToken)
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

		return cloneParsedOAuth(tok), nil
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
	authMeta := classifyCockpitTokenAuth("", idToken, nil, nil, false)
	tok := &parsedOAuth{
		AccessToken:  access,
		RefreshToken: refresh,
		IDToken:      idToken,
		Email:        email,
		Expiry:       exp,
		AuthMethod:   authMeta.AuthMethod,
		Scope:        authMeta.Scope,
		Unified:      authMeta.Unified,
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
		AuthMethod:   effectiveAuthMethod(tok),
		IDToken:      tok.IDToken,
		IDTokenEmail: email,
		Unified:      tok.Unified,
	}
	doc.Token.AccessToken = tok.AccessToken
	doc.Token.TokenType = "Bearer"
	doc.Token.RefreshToken = tok.RefreshToken
	doc.Token.Expiry = tok.Expiry.In(time.Local).Format(time.RFC3339Nano)
	doc.Token.ExpiresIn = expiresIn
	doc.Token.Scope = strings.TrimSpace(tok.Scope)
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if tok.Unified {
		unifiedPath := path + antigravityUnifiedTokenSuffix
		if err := securefile.WriteFileAtomic(unifiedPath, raw); err != nil {
			return err
		}
		if err := markAntigravityUnifiedSessionFlag(path + antigravityUnifiedFlagSuffix); err != nil {
			slog.Warn("[Cockpit] failed to mark jetski unified session flag", "err", err)
		}
		slog.Info(fmt.Sprintf("[Cockpit] wrote jetski-standalone-oauth-token-unified for %s", logx.MaskEmail(email)))

		var syncErr error
		for _, target := range antigravityOAuthTargetPaths() {
			unifiedTarget := target + antigravityUnifiedTokenSuffix
			if err := securefile.WriteFileAtomic(unifiedTarget, raw); err != nil {
				slog.Warn("[Cockpit] failed to sync antigravity-oauth-token-unified", "path", unifiedTarget, "err", err)
				if syncErr == nil {
					syncErr = err
				}
				continue
			}
			if err := markAntigravityUnifiedSessionFlag(target + antigravityUnifiedFlagSuffix); err != nil {
				slog.Warn("[Cockpit] failed to mark antigravity unified session flag", "path", target+antigravityUnifiedFlagSuffix, "err", err)
			}
			slog.Info(fmt.Sprintf("[Cockpit] synced antigravity-oauth-token-unified to %s for %s", unifiedTarget, logx.MaskEmail(email)))
		}
		return syncErr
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
		slog.Info(fmt.Sprintf("[Cockpit] synced app_storage.json onboarding keys (%s, is_gcp_tos=%s) at %s", logx.MaskEmail(email), wantGCP, path))
	}
}

var (
	reauthConfirmWindow      = 8 * time.Second
	waitLiveUserPollInterval = 400 * time.Millisecond
)

func waitLiveUserEmail(d time.Duration) (string, error) {
	deadline := time.Now().Add(d)
	var lastErr error
	var signedOutSince time.Time
	for time.Now().Before(deadline) {
		email, err := liveUserEmail()
		if err == nil && strings.TrimSpace(email) != "" {
			return email, nil
		}
		if errors.Is(err, ErrNoSignedInUser) {
			if signedOutSince.IsZero() {
				signedOutSince = time.Now()
			} else if time.Since(signedOutSince) >= reauthConfirmWindow {
				return "", ErrSwitchReauthRequired
			}
		} else {
			signedOutSince = time.Time{}
		}
		lastErr = err
		time.Sleep(waitLiveUserPollInterval)
	}
	if errors.Is(lastErr, ErrNoSignedInUser) {
		return "", ErrSwitchReauthRequired
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("timed out waiting for GetUserStatus")
	}
	return "", lastErr
}

var liveUserHTTPClient = &http.Client{
	Timeout: 2 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
	Transport: &http.Transport{
		TLSClientConfig:     localtls.ClientConfig(),
		DialContext:         localtls.DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        10,
		MaxIdleConnsPerHost: 5,
		IdleConnTimeout:     30 * time.Second,
	},
}

type lsEndpointCandidate struct {
	Port int
	CSRF string
}

// Test seams for liveUserEmail / lookupLanguageServer.
var (
	discoverProcessLSCandidatesFn = discoverProcessLSCandidates
	queryLiveUserEmailFn          = queryLiveUserEmail
)

func queryLiveUserEmail(port int, csrf string) (string, error) {
	if port <= 0 {
		return "", fmt.Errorf("invalid language_server port %d", port)
	}
	var lastErr error
	for _, scheme := range []string{"https", "http"} {
		endpoint := fmt.Sprintf("%s://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetUserStatus", scheme, port)
		req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader("{}"))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if csrf != "" {
			req.Header.Set("x-codeium-csrf-token", csrf)
		}
		resp, err := liveUserHTTPClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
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
		email := strings.TrimSpace(data.UserStatus.Email)
		if email == "" {
			return "", ErrNoSignedInUser
		}
		return email, nil
	}
	return "", lastErr
}

func liveUserEmail() (string, error) {
	now := time.Now()
	lsLookupMu.Lock()
	cPort, cCSRF, cUntil, failAt := cachedLSPort, cachedLSCSRF, cachedLSUntil, lastLSFailScan
	lsLookupMu.Unlock()

	tried := make(map[int]bool, 8)
	var lastErr error
	sawSignedOut := false
	signedOutPort := 0
	signedOutCSRF := ""

	recordSignedOut := func(port int, csrf string) {
		sawSignedOut = true
		if signedOutPort == 0 {
			signedOutPort = port
			signedOutCSRF = csrf
		}
	}

	// 1. Try recently verified HTTPS endpoint cache first; immediately invalidate on transport/HTTP
	// errors so a restarted or non-HTTPS port never stalls waitLiveUserEmail() for 5 seconds.
	// If the cached port is alive and reports ErrNoSignedInUser, still probe daemon candidates in
	// case a newly launched LS already took over, without triggering expensive process scans.
	if cPort > 0 && now.Before(cUntil) {
		tried[cPort] = true
		email, err := queryLiveUserEmailFn(cPort, cCSRF)
		if err == nil && strings.TrimSpace(email) != "" {
			return email, nil
		}
		if errors.Is(err, ErrNoSignedInUser) {
			recordSignedOut(cPort, cCSRF)
		} else {
			lastErr = err
			invalidateLanguageServerCache()
			failAt = time.Time{}
		}
	}

	// 2. Probe live daemon discovery candidates ({hub,ls}_*.json; dead PIDs already filtered).
	for _, cand := range inspector.DiscoverDaemonCandidates() {
		port, _ := cand.EffectiveEndpoint()
		if port <= 0 || tried[port] {
			continue
		}
		tried[port] = true
		email, err := queryLiveUserEmailFn(port, cand.CSRFToken)
		if err == nil && strings.TrimSpace(email) != "" {
			cacheFoundLS(port, cand.CSRFToken)
			return email, nil
		}
		if errors.Is(err, ErrNoSignedInUser) {
			recordSignedOut(port, cand.CSRFToken)
		} else {
			lastErr = err
		}
	}

	if sawSignedOut {
		if signedOutPort > 0 {
			cacheFoundLS(signedOutPort, signedOutCSRF)
		}
		return "", ErrNoSignedInUser
	}

	// Strict --profile / MGY_STRICT_DATA_DIR isolation must never fall back to unscoped OS process scanning.
	if inspector.StrictDataDirPinningEnabled() {
		if lastErr != nil {
			return "", lastErr
		}
		return "", fmt.Errorf("language_server not found for pinned profile")
	}

	if !failAt.IsZero() && now.Sub(failAt) < 1500*time.Millisecond {
		if lastErr != nil {
			return "", lastErr
		}
		return "", fmt.Errorf("language_server scan backed off")
	}

	// 3. Fallback: probe ALL listening TCP/TCPv6 ports of candidate LS processes until one serves HTTPS GetUserStatus.
	// language_server binds multiple ports (HTTP, HTTPS ConnectRPC, LSP); probing all ports prevents getting stuck on ports[0].
	cands, err := discoverProcessLSCandidatesFn()
	if err != nil {
		recordLSFailScan()
		if lastErr != nil {
			return "", lastErr
		}
		return "", err
	}
	for _, cand := range cands {
		if cand.Port <= 0 || tried[cand.Port] {
			continue
		}
		tried[cand.Port] = true
		email, qErr := queryLiveUserEmailFn(cand.Port, cand.CSRF)
		if qErr == nil && strings.TrimSpace(email) != "" {
			cacheFoundLS(cand.Port, cand.CSRF)
			return email, nil
		}
		if errors.Is(qErr, ErrNoSignedInUser) {
			recordSignedOut(cand.Port, cand.CSRF)
		} else {
			lastErr = qErr
		}
	}

	if sawSignedOut {
		if signedOutPort > 0 {
			cacheFoundLS(signedOutPort, signedOutCSRF)
		}
		return "", ErrNoSignedInUser
	}

	recordLSFailScan()
	if lastErr != nil {
		return "", lastErr
	}
	return "", fmt.Errorf("language_server has no responsive HTTPS port")
}

var (
	lsLookupMu     sync.Mutex
	cachedLSPort   int
	cachedLSCSRF   string
	cachedLSUntil  time.Time
	lastLSFailScan time.Time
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
	// ~/.gemini/antigravity-cli/daemon (filtered by process exclusion rules, dead-PID check & prioritized).
	for _, cand := range inspector.DiscoverDaemonCandidates() {
		port, _ := cand.EffectiveEndpoint()
		if port > 0 && IsCockpitListening(port, 300*time.Millisecond) {
			cacheFoundLS(port, cand.CSRFToken)
			return port, cand.CSRFToken, nil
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
	if inspector.StrictDataDirPinningEnabled() {
		return 0, "", fmt.Errorf("language_server not found for pinned profile")
	}
	if !failAt.IsZero() && now.Sub(failAt) < 1500*time.Millisecond {
		return 0, "", fmt.Errorf("language_server scan backed off")
	}

	cands, err := discoverProcessLSCandidatesFn()
	if err != nil || len(cands) == 0 {
		recordLSFailScan()
		if err != nil {
			return 0, "", err
		}
		return 0, "", fmt.Errorf("language_server has no listen port")
	}
	cacheFoundLS(cands[0].Port, cands[0].CSRF)
	return cands[0].Port, cands[0].CSRF, nil
}

func parseWindowsNetstatPortsForPID(out []byte, pidStr string, seen map[int]bool, ports *[]int) {
	for _, rawLine := range bytes.Split(out, []byte("\n")) {
		line := strings.TrimSpace(string(rawLine))
		if !strings.HasPrefix(line, "TCP") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 5 && fields[4] == pidStr {
			state := fields[3]
			if strings.EqualFold(state, "LISTENING") || strings.Contains(strings.ToUpper(state), "LISTEN") {
				localAddr := fields[1]
				if idx := strings.LastIndex(localAddr, ":"); idx != -1 {
					if p, convErr := strconv.Atoi(localAddr[idx+1:]); convErr == nil && p > 0 && !seen[p] {
						seen[p] = true
						*ports = append(*ports, p)
					}
				}
			}
		}
	}
}

func discoverProcessLSCandidates() ([]lsEndpointCandidate, error) {
	type procCand struct {
		pid      int
		csrf     string
		priority int
	}

	if runtime.GOOS == "windows" {
		psScript := `$ProgressPreference='SilentlyContinue'; [Console]::OutputEncoding=[System.Text.Encoding]::UTF8; Get-CimInstance Win32_Process | Where-Object { $_.Name -like '*language_server*' -or $_.Name -eq 'agy.exe' -or $_.Name -eq 'antigravity-cli.exe' } | Select-Object ProcessId,CommandLine | ConvertTo-Json -Compress`
		out, err := runCmdTimeout(5*time.Second, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", psScript)
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(string(out))
		if trimmed == "" || trimmed == "null" {
			return nil, fmt.Errorf("language_server not found")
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
		var matched []procCand
		seenPID := make(map[int]bool)
		for _, p := range procs {
			ok, prio := inspector.ClassifyLanguageServerCmdline(p.CommandLine)
			if !ok || p.ProcessID <= 0 || seenPID[p.ProcessID] {
				continue
			}
			var candCSRF string
			if m := lsCSRFRE.FindStringSubmatch(p.CommandLine); len(m) > 1 {
				candCSRF = m[1]
			}
			seenPID[p.ProcessID] = true
			matched = append(matched, procCand{pid: p.ProcessID, csrf: candCSRF, priority: prio})
		}
		if len(matched) == 0 {
			return nil, fmt.Errorf("language_server not found")
		}
		sort.Slice(matched, func(a, b int) bool {
			if matched[a].priority != matched[b].priority {
				return matched[a].priority > matched[b].priority
			}
			return matched[a].pid > matched[b].pid
		})

		tcpOut, tcpErr := runCmdTimeout(5*time.Second, "netstat", "-ano", "-p", "tcp")
		tcpv6Out, _ := runCmdTimeout(5*time.Second, "netstat", "-ano", "-p", "tcpv6")
		if tcpErr != nil && len(tcpv6Out) == 0 {
			return nil, tcpErr
		}

		var outCands []lsEndpointCandidate
		limit := len(matched)
		if limit > 3 {
			limit = 3
		}
		for _, mc := range matched[:limit] {
			pidStr := strconv.Itoa(mc.pid)
			seenPorts := make(map[int]bool)
			var ports []int
			if len(tcpOut) > 0 {
				parseWindowsNetstatPortsForPID(tcpOut, pidStr, seenPorts, &ports)
			}
			if len(tcpv6Out) > 0 {
				parseWindowsNetstatPortsForPID(tcpv6Out, pidStr, seenPorts, &ports)
			}
			for _, port := range ports {
				outCands = append(outCands, lsEndpointCandidate{Port: port, CSRF: mc.csrf})
			}
		}
		if len(outCands) == 0 {
			return nil, fmt.Errorf("language_server has no listen port")
		}
		return outCands, nil
	}

	out, err := runCmdTimeout(5*time.Second, "ps", "-ww", "-axo", "pid=,command=")
	if err != nil {
		return nil, err
	}
	var matched []procCand
	seenPID := make(map[int]bool)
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
		if convErr != nil || pNum <= 0 || seenPID[pNum] {
			continue
		}
		if !inspector.IsAntigravityProcessBase(inspector.ExtractCmdExecutableBase(line)) {
			continue
		}
		var candCSRF string
		if m := lsCSRFRE.FindStringSubmatch(line); len(m) > 1 {
			candCSRF = m[1]
		}
		seenPID[pNum] = true
		matched = append(matched, procCand{pid: pNum, csrf: candCSRF, priority: prio})
	}
	if len(matched) == 0 {
		return nil, fmt.Errorf("language_server not found")
	}
	sort.Slice(matched, func(a, b int) bool {
		if matched[a].priority != matched[b].priority {
			return matched[a].priority > matched[b].priority
		}
		return matched[a].pid > matched[b].pid
	})

	var ssOut []byte
	var ssLoaded bool
	loadSS := func() []byte {
		if !ssLoaded {
			ssLoaded = true
			ssOut, _ = runCmdTimeout(5*time.Second, "ss", "-H", "-tlnp")
		}
		return ssOut
	}

	var outCands []lsEndpointCandidate
	var lastLsofErr error
	limit := len(matched)
	if limit > 3 {
		limit = 3
	}
	for _, mc := range matched[:limit] {
		pidStr := strconv.Itoa(mc.pid)
		var ports []int
		seenPorts := make(map[int]bool)
		tryLsof := func() error {
			lsof, err := runCmdTimeout(5*time.Second, "lsof", "-nP", "-p", pidStr, "-a", "-iTCP", "-sTCP:LISTEN")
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
			rawSS := loadSS()
			if len(rawSS) == 0 {
				return
			}
			pidMarkerComma := fmt.Sprintf("pid=%d,", mc.pid)
			pidMarkerClose := fmt.Sprintf("pid=%d)", mc.pid)
			for _, line := range strings.Split(string(rawSS), "\n") {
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
		if runtime.GOOS == "linux" {
			trySS()
			if len(ports) == 0 {
				if lErr := tryLsof(); lErr != nil {
					lastLsofErr = lErr
				}
			}
		} else {
			if lErr := tryLsof(); lErr != nil {
				lastLsofErr = lErr
			}
			if len(ports) == 0 {
				trySS()
			}
		}
		for _, port := range ports {
			outCands = append(outCands, lsEndpointCandidate{Port: port, CSRF: mc.csrf})
		}
	}
	if len(outCands) == 0 {
		if lastLsofErr != nil {
			return nil, fmt.Errorf("lsof language_server: %w", lastLsofErr)
		}
		return nil, fmt.Errorf("language_server has no listen port")
	}
	return outCands, nil
}
