package config

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/securefile"
)

// DefaultAntigravityIcon is the public URL for the Antigravity icon in this repository.
const DefaultAntigravityIcon = "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/web/icons/icon-192.png"

// DefaultAPNSRelayURL is the default stateless push relay URL (APNs + FCM HTTP v1).
const DefaultAPNSRelayURL = "https://push.multigravity.app"

// DefaultPushRelayFallbackURL is the standby Cloudflare Worker push relay URL used only
// when the primary push relay is unreachable or returns a gateway/origin outage (502/503/504/52x).
const DefaultPushRelayFallbackURL = "https://push-cf.multigravity.app"

// LegacyDefaultFCMEndpoint is Google's deprecated legacy FCM HTTP endpoint, retained only
// for explicit legacy configurations.
const LegacyDefaultFCMEndpoint = "https://fcm.googleapis.com/fcm/send"

// NotificationConfig holds settings for push notifications (APNs / FCM / Webhook).
type NotificationConfig struct {
	Enabled       bool
	IconURL       string
	Group         string
	SoundAction   string
	SoundComplete string

	// APNs (iOS Native Push & Live Activity) fields
	APNSEnabled             bool
	APNSRelayURL            string // Stateless push relay endpoint (defaults to DefaultAPNSRelayURL)
	APNSRelayFallbackURL    string // Optional automatic failover relay (defaults to DefaultPushRelayFallbackURL only for official primary)
	APNSRelayAuthToken      string // Optional Bearer token for self-hosted/private push relays (APNS_RELAY_AUTH_TOKEN)
	LiveActivityPushEnabled bool   // Enable remote Dynamic Island / Live Activity updates via APNs
	PushStorePath           string // Persisted push token store path (defaults to ~/.multigravity/push_devices.json)
	PushRedact              bool   // Strip session titles, commands, paths, and text previews from outgoing push relays
	PushRichCompletion      bool   // Opt-in (MGY_PUSH_RICH_COMPLETION=1): show task title, subtitle, and cleaned final agent reply preview on completion pushes (suppressed when PushRedact is enabled)

	// FCM (Android Push) fields
	FCMEnabled          bool   // Eagerly instantiate FCM client on startup (auto-activates on Android registration unless FCMDisabled)
	FCMDisabled         bool   // Explicitly opted out via FCM_ENABLED=0 / FCM_ENABLE=0
	FCMRelayURL         string // Unified stateless push relay URL (defaults to FCM_RELAY_URL or APNSRelayURL)
	FCMRelayFallbackURL string // Automatic failover relay URL (defaults to DefaultPushRelayFallbackURL only for official primary)
	FCMRelayAuthToken   string // Optional Bearer token (defaults to FCM_RELAY_AUTH_TOKEN or APNSRelayAuthToken)
	FCMServerKey        string // Legacy FCM Server Key (only used when targeting custom/legacy FCMEndpoint directly)
	FCMDeviceToken      string // Optional static Android device registration token
	FCMEndpoint         string // Optional legacy direct FCM HTTP endpoint (empty means use stateless FCMRelayURL)

	// External Push Channels (Bark / Feishu / DingTalk / Telegram / Discord / Slack / Generic Webhook)
	PushChannelsPath string // Persisted external push channel store path (defaults to ~/.multigravity/push_channels.json)
	PushWebBaseURL   string // Optional explicit Web console base URL for push click buttons (MGY_PUSH_WEB_URL)
}

// EnvPushChannel holds an optional external push channel parsed from environment variables.
// All environment channels are default-OFF unless their required endpoint/token env vars are set.
type EnvPushChannel struct {
	ID            string
	Type          string // "bark" | "feishu" | "dingtalk" | "telegram" | "discord" | "slack" | "webhook"
	Name          string
	URL           string
	Secret        string
	BotToken      string
	ChatID        string
	EncryptionKey string
	Group         string
	IconURL       string
	AutoRecall    *bool
	WebBaseURL    string
}

// ValidateProfileName validates and normalizes an isolated gateway profile name.
// Profile names are restricted to safe single-segment identifiers ([A-Za-z0-9][A-Za-z0-9._-]{0,31})
// without trailing dots or Windows reserved device names so they can never escape or collide under
// ~/.multigravity/profiles/<name>.
func ValidateProfileName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("profile name cannot be empty")
	}
	if len(name) > 32 {
		return "", fmt.Errorf("profile name %q exceeds 32 characters", name)
	}
	if name == "." || name == ".." {
		return "", fmt.Errorf("invalid profile name %q", name)
	}
	if strings.HasSuffix(name, ".") {
		return "", fmt.Errorf("invalid profile name %q (cannot end with '.')", name)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		isAllowedPunct := i > 0 && (c == '-' || c == '_' || c == '.')
		if !isAlphaNum && !isAllowedPunct {
			return "", fmt.Errorf("invalid profile name %q (allowed: letters, digits, '.', '_', '-')", name)
		}
	}
	stem := strings.ToUpper(name)
	if dotIdx := strings.IndexByte(stem, '.'); dotIdx >= 0 {
		stem = stem[:dotIdx]
	}
	switch stem {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return "", fmt.Errorf("invalid profile name %q (reserved OS device name)", name)
	}
	return name, nil
}

func expandHomePrefix(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			if trimmed == "~" {
				return home
			}
			return filepath.Join(home, trimmed[2:])
		}
	}
	return trimmed
}

// ExplicitAntigravityDataDir returns the cleaned explicit Antigravity data directory from
// MGY_ANTIGRAVITY_DATA_DIR or MULTIGRAVITY_ANTIGRAVITY_DATA_DIR, or "" if unset.
func ExplicitAntigravityDataDir() string {
	for _, key := range []string{"MGY_ANTIGRAVITY_DATA_DIR", "MULTIGRAVITY_ANTIGRAVITY_DATA_DIR"} {
		if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
			return filepath.Clean(expandHomePrefix(raw))
		}
	}
	return ""
}

// StrictAntigravityDataDirEnabled reports whether upstream discovery and Antigravity data-dir
// resolution must operate strictly fail-closed (never falling back to ~/.gemini/antigravity or
// unscoped OS process scanning). Active whenever --profile / MGY_PROFILE is set (even if
// MGY_ANTIGRAVITY_DATA_DIR is empty) or when MGY_STRICT_DATA_DIR=1 is enabled.
func StrictAntigravityDataDirEnabled() bool {
	if strings.TrimSpace(os.Getenv("MGY_PROFILE")) != "" ||
		strings.TrimSpace(os.Getenv("MULTIGRAVITY_PROFILE")) != "" {
		return true
	}
	return envBoolAny("MGY_STRICT_DATA_DIR", "MULTIGRAVITY_STRICT_DATA_DIR")
}

// NormalizeAntigravityDataDir resolves a user-supplied --antigravity-data-dir path into the
// target Antigravity data directory, accepting direct data dirs (e.g. .../.gemini/antigravity),
// ParaGravity profile roots (<root>/home/.gemini/antigravity), or redirected HOME dirs (<home>/.gemini/antigravity).
func NormalizeAntigravityDataDir(raw string) string {
	expanded := expandHomePrefix(raw)
	if expanded == "" {
		return ""
	}
	cleaned := filepath.Clean(expanded)
	lowerBase := strings.ToLower(filepath.Base(cleaned))
	if lowerBase == "antigravity" || lowerBase == "antigravity-cli" {
		return cleaned
	}
	for _, marker := range []string{"daemon", "conversations", "brain"} {
		if fi, err := os.Stat(filepath.Join(cleaned, marker)); err == nil && fi.IsDir() {
			return cleaned
		}
	}
	pgNested := filepath.Join(cleaned, "home", ".gemini", "antigravity")
	if fi, err := os.Stat(pgNested); err == nil && fi.IsDir() {
		return pgNested
	}
	if fi, err := os.Stat(filepath.Join(cleaned, "home", ".gemini")); err == nil && fi.IsDir() {
		return pgNested
	}
	if fi, err := os.Stat(filepath.Join(cleaned, "home")); err == nil && fi.IsDir() {
		if _, err := os.Stat(filepath.Join(cleaned, "profile.json")); err == nil {
			return pgNested
		}
		parentBase := strings.ToLower(filepath.Base(filepath.Dir(cleaned)))
		pgBase := strings.TrimSpace(os.Getenv("PARAGRAVITY_PROFILES_DIR"))
		if pgBase != "" {
			pgBase = filepath.Clean(expandHomePrefix(pgBase))
		}
		if parentBase == ".antigravity-profiles" || (pgBase != "" && filepath.Clean(filepath.Dir(cleaned)) == pgBase) {
			return pgNested
		}
	}
	homeNested := filepath.Join(cleaned, ".gemini", "antigravity")
	if fi, err := os.Stat(homeNested); err == nil && fi.IsDir() {
		return homeNested
	}
	return cleaned
}

const profilePortFilename = "profile_port"

// ReadPersistedProfilePort reads a previously persisted auto-selected listen port for a profile
// from <dataDir>/profile_port. Returns 0 when absent, unreadable, or invalid.
func ReadPersistedProfilePort(dataDir string) int {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		return 0
	}
	raw, err := os.ReadFile(filepath.Join(dir, profilePortFilename))
	if err != nil {
		return 0
	}
	p, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || p < 1 || p > 65535 || p == 58900 || p == DefaultTLSPort {
		return 0
	}
	return p
}

// WritePersistedProfilePort atomically persists the chosen listen port for an isolated profile
// in <dataDir>/profile_port so subsequent restarts keep stable LAN endpoints.
func WritePersistedProfilePort(dataDir string, port int) error {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		return fmt.Errorf("empty data directory for profile port")
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid profile port %d", port)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return securefile.WriteFileAtomic(filepath.Join(dir, profilePortFilename), []byte(strconv.Itoa(port)+"\n"))
}

// ActiveProfile returns the validated active gateway profile from MGY_PROFILE or MULTIGRAVITY_PROFILE,
// or "" when running in default single-instance mode.
func ActiveProfile() string {
	raw := strings.TrimSpace(os.Getenv("MGY_PROFILE"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_PROFILE"))
	}
	if raw == "" {
		return ""
	}
	valid, err := ValidateProfileName(raw)
	if err != nil {
		return ""
	}
	return valid
}

// GetProfileDataDir returns the isolated gateway data directory (~/.multigravity/profiles/<profile>).
func GetProfileDataDir(profile string) (string, error) {
	valid, err := ValidateProfileName(profile)
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".multigravity", "profiles", valid), nil
	}
	return filepath.Join(home, ".multigravity", "profiles", valid), nil
}

// ResolveParaGravityAntigravityDataDir resolves the isolated Antigravity data directory for a
// ParaGravity profile (${PARAGRAVITY_PROFILES_DIR:-~/.antigravity-profiles}/<profile>/home/.gemini/antigravity)
// when that profile directory exists on disk. Returns "" when not found.
func ResolveParaGravityAntigravityDataDir(profile string) string {
	valid, err := ValidateProfileName(profile)
	if err != nil {
		return ""
	}
	base := ParaGravityProfilesRoot()
	if base == "" {
		return ""
	}
	profileRoot := filepath.Join(base, valid)
	if fi, err := os.Stat(profileRoot); err != nil || !fi.IsDir() {
		return ""
	}
	return filepath.Join(profileRoot, "home", ".gemini", "antigravity")
}

// GetDataDir returns the active configuration and data directory (~/.multigravity or MULTIGRAVITY_DATA_DIR).
func GetDataDir() string {
	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_DATA_DIR")); custom != "" {
		return custom
	}
	if profile := ActiveProfile(); profile != "" {
		if dir, err := GetProfileDataDir(profile); err == nil {
			return dir
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".multigravity"
	}
	return filepath.Join(home, ".multigravity")
}

type dotEnvScope struct {
	dataDir   string
	customEnv string
	cwdOptIn  bool
	cwd       string
}

type loadedDotEnvState struct {
	loaded bool
	scope  dotEnvScope
	values map[string]string
}

var (
	dotEnvMu    sync.RWMutex
	dotEnvState loadedDotEnvState
)

func currentDotEnvScope() dotEnvScope {
	cwdOptInRaw := strings.ToLower(strings.TrimSpace(os.Getenv("MULTIGRAVITY_LOAD_CWD_ENV")))
	cwdOptIn := cwdOptInRaw == "1" || cwdOptInRaw == "true"
	cwd := ""
	if cwdOptIn {
		if wd, err := os.Getwd(); err == nil {
			cwd = filepath.Clean(wd)
		}
	}
	dataDir := strings.TrimSpace(GetDataDir())
	if dataDir != "" {
		dataDir = filepath.Clean(dataDir)
	}
	customEnv := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ENV"))
	if customEnv != "" {
		customEnv = filepath.Clean(customEnv)
	}
	return dotEnvScope{
		dataDir:   dataDir,
		customEnv: customEnv,
		cwdOptIn:  cwdOptIn,
		cwd:       cwd,
	}
}

func dotEnvValue(key string) (string, bool) {
	scope := currentDotEnvScope()
	dotEnvMu.RLock()
	defer dotEnvMu.RUnlock()
	if !dotEnvState.loaded || dotEnvState.scope != scope {
		return "", false
	}
	val, ok := dotEnvState.values[key]
	return val, ok
}

func syncLoadedDotEnvUpdates(updates map[string]string) {
	if len(updates) == 0 {
		return
	}
	scope := currentDotEnvScope()
	dotEnvMu.Lock()
	defer dotEnvMu.Unlock()
	if !dotEnvState.loaded || dotEnvState.scope != scope {
		return
	}
	if dotEnvState.values == nil {
		dotEnvState.values = make(map[string]string, len(updates))
	}
	for k, v := range updates {
		dotEnvState.values[k] = v
	}
}

func syncLoadedDotEnvRemovals(keys []string) {
	if len(keys) == 0 {
		return
	}
	scope := currentDotEnvScope()
	dotEnvMu.Lock()
	defer dotEnvMu.Unlock()
	if !dotEnvState.loaded || dotEnvState.scope != scope || len(dotEnvState.values) == 0 {
		return
	}
	for _, k := range keys {
		delete(dotEnvState.values, k)
	}
}

// isLegacyUnprefixedPushEnvKey reports whether key is a legacy unprefixed external push
// channel variable name. These keys are accepted ONLY when explicitly declared inside a
// trusted Multigravity .env file (loaded via LoadDotEnv) and are kept out of os.Environ
// so host shell variables for unrelated tools never trigger Multigravity pushes and
// Multigravity's .env push credentials never leak to child processes or self-restart execs.
func isLegacyUnprefixedPushEnvKey(key string) bool {
	switch key {
	case "BARK_URL",
		"BARK_ENC_KEY",
		"BARK_GROUP",
		"BARK_ICON",
		"BARK_WEB_URL",
		"BARK_AUTO_RECALL",
		"FEISHU_WEBHOOK_URL",
		"FEISHU_WEBHOOK_SECRET",
		"DINGTALK_WEBHOOK_URL",
		"DINGTALK_WEBHOOK_SECRET",
		"TELEGRAM_BOT_TOKEN",
		"TELEGRAM_CHAT_ID",
		"TELEGRAM_API_BASE",
		"DISCORD_WEBHOOK_URL",
		"SLACK_WEBHOOK_URL",
		"WEBHOOK_URL",
		"WEBHOOK_SECRET":
		return true
	default:
		return false
	}
}

// LoadDotEnv searches for a .env file in trusted locations
// (explicit paths..., MULTIGRAVITY_ENV, optional CWD ./.env only when MULTIGRAVITY_LOAD_CWD_ENV=1|true,
// and ~/.multigravity/.env) and populates environment variables that are not already set.
// It also records a scope-bound snapshot of keys explicitly declared in loaded .env files so
// legacy unprefixed external push channel keys remain backward-compatible in .env while
// ambient host shell variables with generic names (e.g. BARK_URL, WEBHOOK_URL) are ignored.
func LoadDotEnv(paths ...string) {
	searchPaths := make([]string, 0, len(paths)+4)
	searchPaths = append(searchPaths, paths...)

	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ENV")); custom != "" {
		searchPaths = append(searchPaths, custom)
	}

	// Only load CWD ./.env when explicitly opted in via MULTIGRAVITY_LOAD_CWD_ENV=1|true (never ../.env).
	cwdOptIn := strings.ToLower(strings.TrimSpace(os.Getenv("MULTIGRAVITY_LOAD_CWD_ENV")))
	if cwdOptIn == "1" || cwdOptIn == "true" {
		searchPaths = append(searchPaths, ".env")
	}

	// Global user data directory (~/.multigravity/.env or MULTIGRAVITY_DATA_DIR/.env)
	if dataDir := strings.TrimSpace(GetDataDir()); dataDir != "" {
		searchPaths = append(searchPaths, filepath.Join(dataDir, ".env"))
	}

	loadedValues := make(map[string]string)
	for _, p := range searchPaths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if fi, err := os.Lstat(p); err == nil && !fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
			parseEnvFile(p, loadedValues)
		}
	}

	scope := currentDotEnvScope()
	dotEnvMu.Lock()
	dotEnvState = loadedDotEnvState{
		loaded: true,
		scope:  scope,
		values: loadedValues,
	}
	dotEnvMu.Unlock()
}

func resolveParentPath(absPath string) string {
	dir := filepath.Dir(absPath)
	if evalDir, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Join(filepath.Clean(evalDir), filepath.Base(absPath))
	}
	return absPath
}

func isWithinDir(dir, target string) bool {
	rel, err := filepath.Rel(dir, target)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func shouldChmodEnvFile(filename string) bool {
	absFile, err := filepath.Abs(filename)
	if err != nil {
		return false
	}
	absFile = filepath.Clean(absFile)
	evalFile := resolveParentPath(absFile)

	if custom := strings.TrimSpace(os.Getenv("MULTIGRAVITY_ENV")); custom != "" {
		if absCustom, err := filepath.Abs(custom); err == nil {
			absCustom = filepath.Clean(absCustom)
			if absFile == absCustom || evalFile == resolveParentPath(absCustom) {
				return true
			}
		}
	}

	if dataDir := strings.TrimSpace(GetDataDir()); dataDir != "" {
		if absDataDir, err := filepath.Abs(dataDir); err == nil {
			absDataDir = filepath.Clean(absDataDir)
			if isWithinDir(absDataDir, absFile) {
				return true
			}
			if evalDataDir, err := filepath.EvalSymlinks(absDataDir); err == nil {
				if isWithinDir(filepath.Clean(evalDataDir), evalFile) {
					return true
				}
			}
		}
	}

	return false
}

func parseEnvFile(filename string, loadedValues map[string]string) {
	lfi, err := os.Lstat(filename)
	if err != nil || lfi.IsDir() || lfi.Mode()&os.ModeSymlink != 0 {
		return
	}

	file, err := os.Open(filename)
	if err != nil {
		return
	}
	defer file.Close()

	// SEC: Enforce restrictive permissions only on managed .env files (under GetDataDir()
	// or explicit MULTIGRAVITY_ENV), never silently chmodding unrelated workspace .env files.
	if lfi.Mode().Perm()&0077 != 0 && shouldChmodEnvFile(filename) {
		_ = securefile.Restrict(filename)
	}

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		if key == "" {
			continue
		}
		val := strings.TrimSpace(parts[1])

		// Strip surrounding quotes
		if (strings.HasPrefix(val, "\"") && strings.HasSuffix(val, "\"")) ||
			(strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'")) {
			if len(val) >= 2 {
				val = val[1 : len(val)-1]
			}
		}

		if loadedValues != nil {
			if _, exists := loadedValues[key]; !exists {
				loadedValues[key] = val
			}
		}

		if !isLegacyUnprefixedPushEnvKey(key) && os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}

// isOfficialPushRelayURL reports whether u points at an official Multigravity push relay
// that is eligible for automatic failover to DefaultPushRelayFallbackURL.
func isOfficialPushRelayURL(u string) bool {
	norm := strings.ToLower(strings.TrimRight(strings.TrimSpace(u), "/"))
	return norm == "https://push.multigravity.app"
}

func resolvePushRelayFallbackURL(primaryURL string, envKeys ...string) string {
	for _, k := range envKeys {
		if raw, ok := os.LookupEnv(k); ok {
			v := strings.TrimSpace(raw)
			if v == "" {
				continue
			}
			switch strings.ToLower(v) {
			case "0", "false", "no", "off", "none", "disabled":
				return ""
			default:
				return strings.TrimRight(v, "/")
			}
		}
	}
	if isOfficialPushRelayURL(primaryURL) {
		return DefaultPushRelayFallbackURL
	}
	return ""
}

// GetNotificationConfig parses environment variables and returns a NotificationConfig.
func GetNotificationConfig() NotificationConfig {
	fcmServerKey := strings.TrimSpace(os.Getenv("FCM_SERVER_KEY"))
	fcmDeviceToken := strings.TrimSpace(os.Getenv("FCM_DEVICE_TOKEN"))
	fcmEndpoint := strings.TrimSpace(os.Getenv("FCM_ENDPOINT"))
	if fcmEndpoint == "" && fcmServerKey != "" {
		fcmEndpoint = LegacyDefaultFCMEndpoint
	}

	fcmEnabled := fcmServerKey != "" && fcmDeviceToken != ""
	fcmDisabled := false
	fcmToggleRaw := strings.TrimSpace(os.Getenv("FCM_ENABLED"))
	if fcmToggleRaw == "" {
		fcmToggleRaw = strings.TrimSpace(os.Getenv("FCM_ENABLE"))
	}
	if fcmToggleRaw != "" {
		vLower := strings.ToLower(fcmToggleRaw)
		if vLower == "1" || vLower == "true" || vLower == "yes" || vLower == "on" {
			fcmEnabled = true
		} else if vLower == "0" || vLower == "false" || vLower == "no" || vLower == "off" {
			fcmEnabled = false
			fcmDisabled = true
		}
	}

	// Enabled if explicitly set or if static FCM is configured (APNs & Android FCM dynamically activate when devices register)
	enabled := fcmEnabled
	if v := os.Getenv("NOTIFICATION_ENABLE"); v != "" {
		vLower := strings.ToLower(v)
		enabled = (vLower == "1" || vLower == "true" || vLower == "yes")
	}

	icon := os.Getenv("NOTIFICATION_ICON")
	if icon == "" {
		icon = DefaultAntigravityIcon
	}

	group := os.Getenv("NOTIFICATION_GROUP")
	if group == "" {
		group = "Antigravity"
	}

	soundAction := "alarm"
	soundComplete := "glass"

	apnsRelayURL := strings.TrimRight(strings.TrimSpace(os.Getenv("APNS_RELAY_URL")), "/")
	if apnsRelayURL == "" {
		apnsRelayURL = strings.TrimRight(strings.TrimSpace(os.Getenv("PUSH_RELAY_URL")), "/")
	}
	if apnsRelayURL == "" {
		apnsRelayURL = DefaultAPNSRelayURL
	}
	apnsRelayFallbackURL := resolvePushRelayFallbackURL(apnsRelayURL, "APNS_RELAY_FALLBACK_URL", "PUSH_RELAY_FALLBACK_URL")
	apnsRelayAuthToken := strings.TrimSpace(os.Getenv("APNS_RELAY_AUTH_TOKEN"))

	fcmRelayURL := strings.TrimRight(strings.TrimSpace(os.Getenv("FCM_RELAY_URL")), "/")
	if fcmRelayURL == "" {
		fcmRelayURL = apnsRelayURL
	}
	fcmRelayFallbackURL := resolvePushRelayFallbackURL(fcmRelayURL, "FCM_RELAY_FALLBACK_URL", "PUSH_RELAY_FALLBACK_URL")
	fcmRelayAuthToken := strings.TrimSpace(os.Getenv("FCM_RELAY_AUTH_TOKEN"))
	if fcmRelayAuthToken == "" {
		fcmRelayAuthToken = apnsRelayAuthToken
	}

	apnsEnabled := true
	if v := strings.TrimSpace(os.Getenv("APNS_ENABLED")); v != "" {
		vLower := strings.ToLower(v)
		apnsEnabled = (vLower == "1" || vLower == "true" || vLower == "yes" || vLower == "on")
	} else if v := strings.TrimSpace(os.Getenv("APNS_ENABLE")); v != "" {
		vLower := strings.ToLower(v)
		apnsEnabled = (vLower == "1" || vLower == "true" || vLower == "yes" || vLower == "on")
	}

	liveActivityPushEnabled := apnsEnabled
	if v := strings.TrimSpace(os.Getenv("LIVE_ACTIVITY_PUSH_ENABLED")); v != "" {
		vLower := strings.ToLower(v)
		liveActivityPushEnabled = apnsEnabled && (vLower == "1" || vLower == "true" || vLower == "yes" || vLower == "on")
	}

	pushStorePath := strings.TrimSpace(os.Getenv("MULTIGRAVITY_PUSH_STORE_PATH"))
	if pushStorePath == "" {
		pushStorePath = filepath.Join(GetDataDir(), "push_devices.json")
	}

	pushChannelsPath := strings.TrimSpace(os.Getenv("MULTIGRAVITY_PUSH_CHANNELS_PATH"))
	if pushChannelsPath == "" {
		pushChannelsPath = filepath.Join(GetDataDir(), "push_channels.json")
	}
	pushWebBaseURL := strings.TrimRight(resolvePrefixedEnv("MGY_PUSH_WEB_URL", "MULTIGRAVITY_PUSH_WEB_URL"), "/")

	pushRedact := envBoolAny("MGY_PUSH_REDACT", "PUSH_REDACT", "APNS_REDACT")
	pushRichCompletion := envBoolAny("MGY_PUSH_RICH_COMPLETION", "PUSH_RICH_COMPLETION")

	return NotificationConfig{
		Enabled:                 enabled,
		IconURL:                 icon,
		Group:                   group,
		SoundAction:             soundAction,
		SoundComplete:           soundComplete,
		APNSEnabled:             apnsEnabled,
		APNSRelayURL:            apnsRelayURL,
		APNSRelayFallbackURL:    apnsRelayFallbackURL,
		APNSRelayAuthToken:      apnsRelayAuthToken,
		LiveActivityPushEnabled: liveActivityPushEnabled,
		PushStorePath:           pushStorePath,
		PushRedact:              pushRedact,
		PushRichCompletion:      pushRichCompletion,
		FCMEnabled:              fcmEnabled,
		FCMDisabled:             fcmDisabled,
		FCMRelayURL:             fcmRelayURL,
		FCMRelayFallbackURL:     fcmRelayFallbackURL,
		FCMRelayAuthToken:       fcmRelayAuthToken,
		FCMServerKey:            fcmServerKey,
		FCMDeviceToken:          fcmDeviceToken,
		FCMEndpoint:             fcmEndpoint,
		PushChannelsPath:        pushChannelsPath,
		PushWebBaseURL:          pushWebBaseURL,
	}
}

func resolvePrefixedEnv(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

// resolvePushEnv resolves an external push channel setting with strict host-shell isolation:
//  1. MGY_<legacyKey> from process env (including values loaded from Multigravity's .env)
//  2. MULTIGRAVITY_<legacyKey> from process env (including values loaded from Multigravity's .env)
//  3. <legacyKey> ONLY when explicitly declared in Multigravity's loaded .env file
//
// Ambient unprefixed host shell variables (e.g. BARK_URL, WEBHOOK_URL) are never read.
func resolvePushEnv(legacyKey string) string {
	if v := resolvePrefixedEnv("MGY_"+legacyKey, "MULTIGRAVITY_"+legacyKey); v != "" {
		return v
	}
	if v, ok := dotEnvValue(legacyKey); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// IgnoredAmbientPushEnvKeys returns the variable names (never values) of legacy unprefixed
// external push channel trigger variables that are currently set in the host process
// environment but ignored because neither MGY_/MULTIGRAVITY_ prefixed variables nor
// Multigravity's loaded .env file explicitly configured them.
func IgnoredAmbientPushEnvKeys() []string {
	var ignored []string
	checkSingle := func(legacyKey string) {
		if strings.TrimSpace(os.Getenv(legacyKey)) == "" {
			return
		}
		if resolvePrefixedEnv("MGY_"+legacyKey, "MULTIGRAVITY_"+legacyKey) != "" {
			return
		}
		if _, inDotEnv := dotEnvValue(legacyKey); inDotEnv {
			return
		}
		ignored = append(ignored, legacyKey)
	}

	checkSingle("BARK_URL")
	checkSingle("FEISHU_WEBHOOK_URL")
	checkSingle("DINGTALK_WEBHOOK_URL")
	if strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN")) != "" &&
		strings.TrimSpace(os.Getenv("TELEGRAM_CHAT_ID")) != "" {
		tokenConfigured := resolvePrefixedEnv("MGY_TELEGRAM_BOT_TOKEN", "MULTIGRAVITY_TELEGRAM_BOT_TOKEN") != ""
		if !tokenConfigured {
			_, tokenConfigured = dotEnvValue("TELEGRAM_BOT_TOKEN")
		}
		chatConfigured := resolvePrefixedEnv("MGY_TELEGRAM_CHAT_ID", "MULTIGRAVITY_TELEGRAM_CHAT_ID") != ""
		if !chatConfigured {
			_, chatConfigured = dotEnvValue("TELEGRAM_CHAT_ID")
		}
		if !tokenConfigured {
			ignored = append(ignored, "TELEGRAM_BOT_TOKEN")
		}
		if !chatConfigured {
			ignored = append(ignored, "TELEGRAM_CHAT_ID")
		}
	}
	checkSingle("DISCORD_WEBHOOK_URL")
	checkSingle("SLACK_WEBHOOK_URL")
	checkSingle("WEBHOOK_URL")
	return ignored
}

// GetEnvPushChannels parses optional external push channels from Multigravity-scoped
// environment variables (MGY_* / MULTIGRAVITY_*) and legacy unprefixed keys explicitly
// declared in Multigravity's .env file loaded via LoadDotEnv().
// Ambient unprefixed host shell variables (such as BARK_URL, FEISHU_WEBHOOK_URL,
// DINGTALK_WEBHOOK_URL, TELEGRAM_BOT_TOKEN, DISCORD_WEBHOOK_URL, SLACK_WEBHOOK_URL,
// or WEBHOOK_URL) are intentionally ignored so Multigravity never silently triggers
// unrelated external push services configured for other tools.
func GetEnvPushChannels() []EnvPushChannel {
	var channels []EnvPushChannel
	sharedWebURL := strings.TrimRight(resolvePrefixedEnv("MGY_PUSH_WEB_URL", "MULTIGRAVITY_PUSH_WEB_URL"), "/")
	defaultGroup := resolvePushEnv("NOTIFICATION_GROUP")
	if defaultGroup == "" {
		defaultGroup = "Antigravity"
	}

	if barkURL := resolvePushEnv("BARK_URL"); barkURL != "" {
		group := resolvePushEnv("BARK_GROUP")
		if group == "" {
			group = defaultGroup
		}
		webURL := strings.TrimRight(resolvePushEnv("BARK_WEB_URL"), "/")
		if webURL == "" {
			webURL = sharedWebURL
		}
		autoRecall := true
		if raw := strings.ToLower(resolvePushEnv("BARK_AUTO_RECALL")); raw != "" {
			switch raw {
			case "0", "false", "no", "off":
				autoRecall = false
			case "1", "true", "yes", "on":
				autoRecall = true
			}
		}
		channels = append(channels, EnvPushChannel{
			ID:            "env-bark",
			Type:          "bark",
			Name:          "Bark (ENV)",
			URL:           barkURL,
			EncryptionKey: resolvePushEnv("BARK_ENC_KEY"),
			Group:         group,
			IconURL:       resolvePushEnv("BARK_ICON"),
			AutoRecall:    &autoRecall,
			WebBaseURL:    webURL,
		})
	}

	if feishuURL := resolvePushEnv("FEISHU_WEBHOOK_URL"); feishuURL != "" {
		channels = append(channels, EnvPushChannel{
			ID:         "env-feishu",
			Type:       "feishu",
			Name:       "Feishu (ENV)",
			URL:        feishuURL,
			Secret:     resolvePushEnv("FEISHU_WEBHOOK_SECRET"),
			WebBaseURL: sharedWebURL,
		})
	}

	if dingURL := resolvePushEnv("DINGTALK_WEBHOOK_URL"); dingURL != "" {
		channels = append(channels, EnvPushChannel{
			ID:         "env-dingtalk",
			Type:       "dingtalk",
			Name:       "DingTalk (ENV)",
			URL:        dingURL,
			Secret:     resolvePushEnv("DINGTALK_WEBHOOK_SECRET"),
			WebBaseURL: sharedWebURL,
		})
	}

	tgToken := resolvePushEnv("TELEGRAM_BOT_TOKEN")
	tgChatID := resolvePushEnv("TELEGRAM_CHAT_ID")
	if tgToken != "" && tgChatID != "" {
		channels = append(channels, EnvPushChannel{
			ID:         "env-telegram",
			Type:       "telegram",
			Name:       "Telegram (ENV)",
			URL:        strings.TrimRight(resolvePushEnv("TELEGRAM_API_BASE"), "/"),
			BotToken:   tgToken,
			ChatID:     tgChatID,
			WebBaseURL: sharedWebURL,
		})
	}

	if discordURL := resolvePushEnv("DISCORD_WEBHOOK_URL"); discordURL != "" {
		channels = append(channels, EnvPushChannel{
			ID:         "env-discord",
			Type:       "discord",
			Name:       "Discord (ENV)",
			URL:        discordURL,
			WebBaseURL: sharedWebURL,
		})
	}

	if slackURL := resolvePushEnv("SLACK_WEBHOOK_URL"); slackURL != "" {
		channels = append(channels, EnvPushChannel{
			ID:         "env-slack",
			Type:       "slack",
			Name:       "Slack (ENV)",
			URL:        slackURL,
			WebBaseURL: sharedWebURL,
		})
	}

	if webhookURL := resolvePushEnv("WEBHOOK_URL"); webhookURL != "" {
		channels = append(channels, EnvPushChannel{
			ID:         "env-webhook",
			Type:       "webhook",
			Name:       "Webhook (ENV)",
			URL:        webhookURL,
			Secret:     resolvePushEnv("WEBHOOK_SECRET"),
			WebBaseURL: sharedWebURL,
		})
	}

	return channels
}

// RedactFCMKey masks sensitive FCM server keys or tokens for logs.
func RedactFCMKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if len(raw) <= 8 {
		return "***"
	}
	return raw[:4] + "..." + raw[len(raw)-4:]
}

// DefaultCloudflareWorkerURL is the default public dispatcher URL.
const DefaultCloudflareWorkerURL = "https://dispatcher.multigravity.app"

// CloudflareConfig holds settings for the automated Cloudflare Tunnel dispatcher.
type CloudflareConfig struct {
	Enabled       bool
	WorkerURL     string
	InviteCode    string
	Token         string // manual token override if desired
	Domain        string // optional custom public domain for manual CF_TUNNEL_TOKEN
	EdgeIPVersion string // "auto", "4", "6"
	Protocol      string // "quic", "http2"
	Region        string // optional region code
	DNSResolvers  string // optional custom DNS resolvers, e.g. "223.5.5.5:53,119.29.29.29:53"
	EdgeProbe     bool   // probe IPv4/IPv6 edge RTT before launch and pin the faster family (only when EdgeIPVersion is auto)
}

// GetCloudflareConfig extracts Cloudflare Tunnel settings from environment variables.
// Cloudflare Tunnel is ENABLED by default out of the box using DefaultCloudflareWorkerURL.
func GetCloudflareConfig() CloudflareConfig {
	workerURL := strings.TrimSpace(os.Getenv("CF_WORKER_URL"))
	if workerURL == "" {
		workerURL = strings.TrimSpace(os.Getenv("CLOUDFLARE_WORKER_URL"))
	}
	if workerURL == "" {
		workerURL = DefaultCloudflareWorkerURL
	}
	inviteCode := strings.TrimSpace(os.Getenv("CF_INVITE_CODE"))
	if inviteCode == "" {
		inviteCode = strings.TrimSpace(os.Getenv("CLOUDFLARE_INVITE_CODE"))
	}
	token := strings.TrimSpace(os.Getenv("CF_TUNNEL_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("CLOUDFLARE_TUNNEL_TOKEN"))
	}
	domain := strings.TrimSpace(os.Getenv("CF_TUNNEL_DOMAIN"))
	if domain == "" {
		domain = strings.TrimSpace(os.Getenv("CLOUDFLARE_TUNNEL_DOMAIN"))
	}

	edgeIPVersion := strings.TrimSpace(os.Getenv("CF_EDGE_IP_VERSION"))
	if edgeIPVersion == "" {
		edgeIPVersion = strings.TrimSpace(os.Getenv("TUNNEL_EDGE_IP_VERSION"))
	}
	if edgeIPVersion == "" {
		edgeIPVersion = "auto" // 默认双栈自适应 (auto)，有 IPv6 时优先/直连干净节点，避免纯 IPv4 遭遇国内 DNS 投毒
	}

	protocol := strings.TrimSpace(os.Getenv("CF_PROTOCOL"))
	if protocol == "" {
		protocol = strings.TrimSpace(os.Getenv("TUNNEL_TRANSPORT_PROTOCOL"))
	}
	if protocol == "" {
		protocol = "http2" // 默认走 TCP HTTP/2，避免国内运营商对 UDP/QUIC 丢包限速，且与代理兼容性极佳
	}

	region := strings.TrimSpace(os.Getenv("CF_REGION"))
	if region == "" {
		region = strings.TrimSpace(os.Getenv("TUNNEL_REGION"))
	}

	dnsResolvers := strings.TrimSpace(os.Getenv("CF_DNS_RESOLVERS"))
	if dnsResolvers == "" {
		dnsResolvers = strings.TrimSpace(os.Getenv("TUNNEL_DNS_RESOLVER_ADDRS"))
	}
	// 默认不强制注入境内公共 DNS，避免境内明文 UDP 递归解析 *.argotunnel.com 命中 GFW 假 IP 污染

	enabled := true
	if v := os.Getenv("CF_TUNNEL_ENABLED"); v != "" {
		vLower := strings.ToLower(v)
		enabled = (vLower == "1" || vLower == "true" || vLower == "yes")
	} else if v := os.Getenv("CLOUDFLARE_TUNNEL_ENABLED"); v != "" {
		vLower := strings.ToLower(v)
		enabled = (vLower == "1" || vLower == "true" || vLower == "yes")
	}

	edgeProbe := true
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CF_EDGE_PROBE"))) {
	case "0", "false", "no", "off":
		edgeProbe = false
	}

	return CloudflareConfig{
		EdgeProbe:     edgeProbe,
		Enabled:       enabled,
		WorkerURL:     workerURL,
		InviteCode:    inviteCode,
		Token:         token,
		Domain:        domain,
		EdgeIPVersion: edgeIPVersion,
		Protocol:      protocol,
		Region:        region,
		DNSResolvers:  dnsResolvers,
	}
}

// GetTrustLAN reports whether LAN clients are trusted without requiring pairing tokens.
// Controlled via MULTIGRAVITY_TRUST_LAN, TRUST_LAN, or ALLOW_LAN. Defaults to false (secure pairing required).
func GetTrustLAN() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("MULTIGRAVITY_TRUST_LAN")))
	if v == "" {
		v = strings.ToLower(strings.TrimSpace(os.Getenv("TRUST_LAN")))
	}
	if v == "" {
		v = strings.ToLower(strings.TrimSpace(os.Getenv("ALLOW_LAN")))
	}
	return v == "1" || v == "true" || v == "yes"
}

// NormalizeGatewayName trims a gateway display name, strips common local mDNS suffixes,
// and caps it at 24 runes for Live Activities and mobile Multi-Host display.
func NormalizeGatewayName(raw string) string {
	raw = strings.TrimSpace(raw)
	lower := strings.ToLower(raw)
	for _, suffix := range []string{".localdomain", ".local", ".lan", ".home"} {
		if strings.HasSuffix(lower, suffix) && len(raw) > len(suffix) {
			raw = raw[:len(raw)-len(suffix)]
			break
		}
	}
	raw = strings.TrimSpace(raw)
	runes := []rune(raw)
	if len(runes) > 24 {
		raw = string(runes[:24])
	}
	return raw
}

// DefaultGatewayName returns a clean human-readable display name for this host gateway.
// Respects MGY_GATEWAY_NAME / MULTIGRAVITY_GATEWAY_NAME when explicitly set; otherwise derives from os.Hostname(),
// appending " · <profile>" when running under an isolated profile so multi-instance hosts and push notifications
// remain immediately distinguishable within the 24-rune display limit.
func DefaultGatewayName() string {
	explicit := strings.TrimSpace(os.Getenv("MGY_GATEWAY_NAME"))
	if explicit == "" {
		explicit = strings.TrimSpace(os.Getenv("MULTIGRAVITY_GATEWAY_NAME"))
	}
	raw := explicit
	if raw == "" {
		if h, err := os.Hostname(); err == nil {
			raw = strings.TrimSpace(h)
		}
	}
	lower := strings.ToLower(raw)
	for _, suffix := range []string{".localdomain", ".local", ".lan", ".home"} {
		if strings.HasSuffix(lower, suffix) && len(raw) > len(suffix) {
			raw = raw[:len(raw)-len(suffix)]
			break
		}
	}
	raw = strings.TrimSpace(raw)
	if explicit == "" {
		if profile := ActiveProfile(); profile != "" {
			return formatProfileGatewayName(raw, profile, 24)
		}
	}
	runes := []rune(raw)
	if len(runes) > 24 {
		raw = string(runes[:24])
	}
	return raw
}

func formatProfileGatewayName(host, profile string, maxRunes int) string {
	host = strings.TrimSpace(host)
	profile = strings.TrimSpace(profile)
	if profile == "" {
		runes := []rune(host)
		if len(runes) > maxRunes {
			return string(runes[:maxRunes])
		}
		return host
	}
	if host == "" {
		runes := []rune(profile)
		if len(runes) > maxRunes {
			return string(runes[:maxRunes])
		}
		return profile
	}
	sep := " · "
	suffix := sep + profile
	suffixRunes := []rune(suffix)
	if len(suffixRunes) >= maxRunes {
		pr := []rune(profile)
		if len(pr) > maxRunes {
			return string(pr[:maxRunes])
		}
		return profile
	}
	hostBudget := maxRunes - len(suffixRunes)
	hostRunes := []rune(host)
	if len(hostRunes) > hostBudget {
		host = strings.TrimSpace(string(hostRunes[:hostBudget]))
	}
	if host == "" {
		return profile
	}
	return host + suffix
}

func envBoolAny(keys ...string) bool {
	for _, key := range keys {
		raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if raw == "" {
			continue
		}
		return raw == "1" || raw == "true" || raw == "yes" || raw == "on"
	}
	return false
}

// CustomRelayConfig holds settings for a self-hosted mgy-relay instance (BYO-Relay),
// bypassing the centralized dispatcher Worker and cloudflared completely.
type CustomRelayConfig struct {
	Endpoint  string // e.g. "wss://relay.example.com/_mgy_tunnel"
	Token     string // offline-signed mgyr1.* token
	PublicURL string // optional override e.g. "https://dev.example.com" (auto-derived from token domain if empty)
}

// Enabled reports whether a custom self-hosted relay endpoint and token are both configured.
func (c CustomRelayConfig) Enabled() bool {
	return strings.TrimSpace(c.Endpoint) != "" && strings.TrimSpace(c.Token) != ""
}

// GetCustomRelayConfig parses BYO-Relay environment variables.
func GetCustomRelayConfig() CustomRelayConfig {
	endpoint := strings.TrimSpace(os.Getenv("MGY_CUSTOM_RELAY_ENDPOINT"))
	if endpoint != "" {
		lower := strings.ToLower(endpoint)
		switch {
		case strings.HasPrefix(lower, "https://"):
			endpoint = "wss://" + endpoint[len("https://"):]
		case strings.HasPrefix(lower, "http://"):
			endpoint = "ws://" + endpoint[len("http://"):]
		case !strings.HasPrefix(lower, "wss://") && !strings.HasPrefix(lower, "ws://"):
			endpoint = "wss://" + endpoint
		}
		trimmed := strings.TrimRight(endpoint, "/")
		// Append default tunnel upgrade path if caller passed only scheme://host[:port].
		if schemeIdx := strings.Index(trimmed, "://"); schemeIdx >= 0 {
			afterScheme := trimmed[schemeIdx+3:]
			if !strings.Contains(afterScheme, "/") {
				endpoint = trimmed + "/_mgy_tunnel"
			}
		}
	}
	publicURL := strings.TrimRight(strings.TrimSpace(os.Getenv("MGY_CUSTOM_RELAY_PUBLIC_URL")), "/")
	if publicURL != "" && !strings.Contains(publicURL, "://") {
		publicURL = "https://" + publicURL
	}
	return CustomRelayConfig{
		Endpoint:  endpoint,
		Token:     strings.TrimSpace(os.Getenv("MGY_CUSTOM_RELAY_TOKEN")),
		PublicURL: publicURL,
	}
}

// GetRelayDisableWeb reports whether static Web/PWA shell assets (and /healthz e2ee_pub)
// should be blocked on relay/E2EE-enforced transports (MGY_RELAY_DISABLE_WEB=1).
func GetRelayDisableWeb() bool {
	return envBoolAny("MGY_RELAY_DISABLE_WEB", "MULTIGRAVITY_RELAY_DISABLE_WEB")
}

// GetForceE2EE reports whether external/proxied requests on the main HTTP server
// must be strictly gated by RelayGuardMiddleware (MGY_FORCE_E2EE=1).
func GetForceE2EE() bool {
	return envBoolAny("MGY_FORCE_E2EE", "MULTIGRAVITY_FORCE_E2EE")
}

// GetShareBaseURL returns the optional explicit public origin for guest share links
// (MGY_SHARE_BASE_URL or MULTIGRAVITY_SHARE_BASE_URL), normalized to "scheme://host[:port]".
// Only valid http/https URLs without userinfo are accepted.
func GetShareBaseURL() string {
	for _, key := range []string{"MGY_SHARE_BASE_URL", "MULTIGRAVITY_SHARE_BASE_URL"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || strings.TrimSpace(u.Hostname()) == "" {
			continue
		}
		scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
		if scheme != "http" && scheme != "https" {
			continue
		}
		return scheme + "://" + u.Host
	}
	return ""
}

// GetShareMaxTTL returns the optional override for maximum guest share TTL
// (MGY_SHARE_MAX_TTL or MULTIGRAVITY_SHARE_MAX_TTL). Accepts Go duration strings
// (e.g. "6h", "12h", "90m") or positive integer seconds, clamped to [5m, 24h].
// Returns 0 when unset or invalid so GuestShareStore keeps its built-in default (6h).
func GetShareMaxTTL() time.Duration {
	const (
		minTTL = 5 * time.Minute
		maxTTL = 24 * time.Hour
	)
	for _, key := range []string{"MGY_SHARE_MAX_TTL", "MULTIGRAVITY_SHARE_MAX_TTL"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		var d time.Duration
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			d = parsed
		} else if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
			d = time.Duration(secs) * time.Second
		} else {
			continue
		}
		if d < minTTL {
			d = minTTL
		}
		if d > maxTTL {
			d = maxTTL
		}
		return d
	}
	return 0
}

// GetShareMaxTurns returns the optional override for the per-cycle guest message turn cap
// (MGY_SHARE_MAX_TURNS or MULTIGRAVITY_SHARE_MAX_TURNS), clamped to [5, 200].
// Returns 0 when unset or invalid so GuestShareStore keeps its built-in default (30).
func GetShareMaxTurns() int {
	const (
		minTurns = 5
		maxTurns = 200
	)
	for _, key := range []string{"MGY_SHARE_MAX_TURNS", "MULTIGRAVITY_SHARE_MAX_TURNS"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			continue
		}
		if n < minTurns {
			n = minTurns
		}
		if n > maxTurns {
			n = maxTurns
		}
		return n
	}
	return 0
}

// GetTrustedProxyCIDRs returns the optional comma/whitespace-separated list of proxy/connector
// IPs or CIDRs (e.g. a split-host LAN cloudflared or reverse proxy) whose forwarding headers
// (CF-Connecting-IP/CF-Ray, X-Forwarded-For, X-Real-IP) may be trusted by ExtractClientIP.
func GetTrustedProxyCIDRs() string {
	for _, key := range []string{"MGY_TRUSTED_PROXY_CIDRS", "MULTIGRAVITY_TRUSTED_PROXY_CIDRS"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

// GetStrictE2EEReplay reports whether legacy E2EE requests without replay timestamps/IDs
// should be rejected (MGY_E2EE_STRICT_REPLAY=1).
func GetStrictE2EEReplay() bool {
	return envBoolAny("MGY_E2EE_STRICT_REPLAY", "MULTIGRAVITY_E2EE_STRICT_REPLAY")
}

// GetEnableIPv6 reports whether the gateway should bind a dual-stack IPv4/IPv6 TCP socket
// instead of the default IPv4-only ("tcp4") listener.
// Controlled via MULTIGRAVITY_ENABLE_IPV6 or MGY_ENABLE_IPV6. Defaults to false.
func GetEnableIPv6() bool {
	return envBoolAny("MULTIGRAVITY_ENABLE_IPV6", "MGY_ENABLE_IPV6")
}

// DefaultTLSPort is the default dedicated HTTPS listen port when native TLS cert/key are configured.
const DefaultTLSPort = 58943

// TLSConfig holds optional native HTTPS listener settings for direct DDNS / IPv6 access without a reverse proxy.
type TLSConfig struct {
	CertFile string
	KeyFile  string
	Port     int
}

// Enabled reports whether both certificate and private key paths are configured.
func (c TLSConfig) Enabled() bool {
	return strings.TrimSpace(c.CertFile) != "" && strings.TrimSpace(c.KeyFile) != ""
}

// GetTLSConfig parses optional native TLS listener settings from environment variables.
func GetTLSConfig() TLSConfig {
	certFile := strings.TrimSpace(os.Getenv("MGY_TLS_CERT"))
	if certFile == "" {
		certFile = strings.TrimSpace(os.Getenv("MULTIGRAVITY_TLS_CERT"))
	}
	keyFile := strings.TrimSpace(os.Getenv("MGY_TLS_KEY"))
	if keyFile == "" {
		keyFile = strings.TrimSpace(os.Getenv("MULTIGRAVITY_TLS_KEY"))
	}
	port := DefaultTLSPort
	for _, key := range []string{"MGY_TLS_PORT", "MULTIGRAVITY_TLS_PORT"} {
		if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
			if p, err := strconv.Atoi(raw); err == nil && p > 0 && p <= 65535 {
				port = p
				break
			}
		}
	}
	return TLSConfig{
		CertFile: certFile,
		KeyFile:  keyFile,
		Port:     port,
	}
}

// GetAutoStartCLI reports whether mgy should automatically spawn and supervise
// `agy --csrf_token=<random-uuid> remote-control serve` when no suitable upstream
// instance is available. Controlled via MGY_AUTO_START_CLI or MULTIGRAVITY_AUTO_START_CLI.
func GetAutoStartCLI() bool {
	return envBoolAny("MGY_AUTO_START_CLI", "MULTIGRAVITY_AUTO_START_CLI")
}

// GetDualUpstream reports whether mgy should connect to both Antigravity Desktop
// and Antigravity CLI (agy) simultaneously within a single gateway process.
// Controlled via MGY_DUAL_UPSTREAM or MULTIGRAVITY_DUAL_UPSTREAM (opt-in, default false).
func GetDualUpstream() bool {
	return envBoolAny("MGY_DUAL_UPSTREAM", "MULTIGRAVITY_DUAL_UPSTREAM")
}

// GetCLIBinaryPath returns an optional explicit path to the Antigravity CLI binary
// (agy / antigravity-cli) configured via MGY_CLI_BINARY or MULTIGRAVITY_CLI_BINARY.
func GetCLIBinaryPath() string {
	if v := strings.TrimSpace(os.Getenv("MGY_CLI_BINARY")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_CLI_BINARY"))
}

// GetCLIServerMode returns the managed Antigravity CLI subprocess mode configured via
// MGY_CLI_SERVER_MODE or MULTIGRAVITY_CLI_SERVER_MODE:
//   - "remote-control" (default): launches `agy --csrf_token=<uuid> remote-control serve`
//     (compatible with all agy versions; on agy 1.6.0+ also publishes cli-server.json so
//     terminal `agy agentview` and `agy --server` attach to the same single process).
//   - "local": launches `agy --csrf_token=<uuid> server run` (requires agy 1.6.0+; runs the
//     shared local CLI server without opening an outbound Google Remote Control tunnel).
func GetCLIServerMode() string {
	for _, key := range []string{"MGY_CLI_SERVER_MODE", "MULTIGRAVITY_CLI_SERVER_MODE"} {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
		case "local", "server", "shared", "shared-server":
			return "local"
		case "remote-control", "remote_control", "rc":
			return "remote-control"
		}
	}
	return "remote-control"
}

// GetUpstreamCSRFToken returns an optional explicit CSRF token fallback configured via
// MGY_UPSTREAM_CSRF_TOKEN or MULTIGRAVITY_UPSTREAM_CSRF_TOKEN. Useful when a user launches
// an external agy / language_server with --csrf_token but OS privilege isolation hides its
// command line from process-table inspection.
func GetUpstreamCSRFToken() string {
	if v := strings.TrimSpace(os.Getenv("MGY_UPSTREAM_CSRF_TOKEN")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_UPSTREAM_CSRF_TOKEN"))
}

// GetAllowRemoteLaunch reports whether paired clients may trigger POST /gateway/upstream/launch
// to wake the local Antigravity Desktop / CLI upstream. Defaults to true; set
// MGY_ALLOW_REMOTE_LAUNCH=0 (or false/no/off) to disable remote launching completely.
func GetAllowRemoteLaunch() bool {
	for _, key := range []string{"MGY_ALLOW_REMOTE_LAUNCH", "MULTIGRAVITY_ALLOW_REMOTE_LAUNCH"} {
		raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if raw == "" {
			continue
		}
		switch raw {
		case "0", "false", "no", "off":
			return false
		case "1", "true", "yes", "on":
			return true
		}
	}
	return true
}

// GetAllowRemoteStop reports whether paired clients may trigger POST /gateway/upstream/stop
// to gracefully quit the local Antigravity Desktop / CLI upstream. Defaults to false (opt-in);
// set MGY_ALLOW_REMOTE_STOP=1 (or true/yes/on) to enable remote graceful stopping.
func GetAllowRemoteStop() bool {
	for _, key := range []string{"MGY_ALLOW_REMOTE_STOP", "MULTIGRAVITY_ALLOW_REMOTE_STOP"} {
		raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if raw == "" {
			continue
		}
		switch raw {
		case "0", "false", "no", "off":
			return false
		case "1", "true", "yes", "on":
			return true
		}
	}
	return false
}

// GetAutoLaunchUpstream returns the opt-in automatic upstream launch policy when an active
// client RPC encounters antigravity_not_running. Returns "desktop", "cli", or "off" (default).
// Controlled via MGY_AUTO_LAUNCH_UPSTREAM or MULTIGRAVITY_AUTO_LAUNCH_UPSTREAM.
func GetAutoLaunchUpstream() string {
	for _, key := range []string{"MGY_AUTO_LAUNCH_UPSTREAM", "MULTIGRAVITY_AUTO_LAUNCH_UPSTREAM"} {
		raw := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if raw == "" {
			continue
		}
		switch raw {
		case "desktop", "app":
			return "desktop"
		case "cli":
			return "cli"
		case "0", "false", "no", "off":
			return "off"
		}
	}
	return "off"
}

// GetDesktopAppPath returns an optional host-configured path to the Antigravity Desktop
// bundle or executable via MGY_DESKTOP_APP_PATH or MULTIGRAVITY_DESKTOP_APP_PATH.
func GetDesktopAppPath() string {
	if v := strings.TrimSpace(os.Getenv("MGY_DESKTOP_APP_PATH")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("MULTIGRAVITY_DESKTOP_APP_PATH"))
}

// GetDisableTerminal reports whether host policy disables terminal HTTP/WS execution endpoints
// (MGY_DISABLE_TERMINAL=1 / MULTIGRAVITY_DISABLE_TERMINAL=1). Defaults to false.
func GetDisableTerminal() bool {
	return envBoolAny("MGY_DISABLE_TERMINAL", "MULTIGRAVITY_DISABLE_TERMINAL")
}

// GetDisableTurbo reports whether host policy disables switching to or enabling Turbo / Auto-Run
// permission modes via the gateway (MGY_DISABLE_TURBO=1 / MULTIGRAVITY_DISABLE_TURBO=1). Defaults to false.
func GetDisableTurbo() bool {
	return envBoolAny("MGY_DISABLE_TURBO", "MULTIGRAVITY_DISABLE_TURBO")
}

// GetDisableRemoteUpdate reports whether host policy disables remote update trigger endpoints
// (MGY_DISABLE_REMOTE_UPDATE=1 / MULTIGRAVITY_DISABLE_REMOTE_UPDATE=1). Defaults to false.
func GetDisableRemoteUpdate() bool {
	return envBoolAny("MGY_DISABLE_REMOTE_UPDATE", "MULTIGRAVITY_DISABLE_REMOTE_UPDATE")
}


