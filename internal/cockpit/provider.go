package cockpit

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/securefile"
)

// QuotaMetric represents an individual quota dimension (percentage + reset time).
type QuotaMetric struct {
	RemainingFraction  float64 `json:"remaining_fraction"`
	RemainingPercent   float64 `json:"remaining_percent"`
	ResetTime          string  `json:"reset_time"`
	ResetFriendly      string  `json:"reset_friendly"`
	EstCycleUsedTokens int64   `json:"est_cycle_used_tokens,omitempty"`
	EstRemainingTokens int64   `json:"est_remaining_tokens,omitempty"`
	EstTotalTokens     int64   `json:"est_total_tokens,omitempty"`
	EstReliable        bool    `json:"est_reliable,omitempty"`
	// IsPlaceholder marks synthetic UI fallback defaults ("100% 就绪") created when a cache
	// snapshot omits a bucket; alert evaluation, calibration, and tier quota aggregation must ignore it.
	IsPlaceholder bool `json:"is_placeholder,omitempty"`
	// IsCachedFallback marks a metric retained from Cockpit's stale disk cache when the
	// live language-server overlay only succeeded partially (e.g. RetrieveUserQuotaSummary
	// failed so weekly buckets were not returned live). Alert evaluation, calibration, and
	// auto-switch must ignore it so stale disk values never impersonate live readings.
	IsCachedFallback bool `json:"-"`
	// IsStale is the client-visible JSON counterpart of IsCachedFallback so Web/iOS UI can
	// distinguish live language-server quota readings from stale disk-cache fallbacks.
	IsStale bool `json:"is_stale,omitempty"`
}

// BankedQuotaReset represents a banked quota reset entry reported by upstream
// RetrieveUserQuotaSummary. Claiming is only executed upon explicit user confirmation
// for the currently active account via POST /api/v1/cockpit/claim-banked-reset;
// backup accounts remain read-only.
type BankedQuotaReset struct {
	ResetID          string   `json:"reset_id"`
	DisplayLabel     string   `json:"display_label,omitempty"`
	ExpireTime       string   `json:"expire_time,omitempty"`
	Claimable        bool     `json:"claimable"`
	IneligibleReason string   `json:"ineligible_reason,omitempty"`
	RemainingCount   int32    `json:"remaining_count"`
	BucketIDs        []string `json:"bucket_ids,omitempty"`
}

// AccountQuota represents an Antigravity account and its quota dimensions.
type AccountQuota struct {
	ID                  string             `json:"id"`
	Email               string             `json:"email"`
	Name                string             `json:"name"`
	SubscriptionTier    string             `json:"subscription_tier,omitempty"`
	OrganizationName    string             `json:"organization_name,omitempty"`
	LicenseType         string             `json:"license_type,omitempty"`
	IsCurrent           bool               `json:"is_current"`
	Claude5h            *QuotaMetric       `json:"claude_5h"`
	ClaudeWeekly        *QuotaMetric       `json:"claude_weekly"`
	Gemini5h            *QuotaMetric       `json:"gemini_5h"`
	GeminiWeekly        *QuotaMetric       `json:"gemini_weekly"`
	Gemini4Argon        *QuotaMetric       `json:"gemini_4_argon,omitempty"`
	BankedResets        []BankedQuotaReset `json:"banked_resets,omitempty"`
	UpdatedAt           int64              `json:"updated_at"`
	hasLiveBankedResets bool               `json:"-"`
}

// CockpitQuotaResponse is the payload returned to mobile clients.
type CockpitQuotaResponse struct {
	CurrentAccount *AccountQuota  `json:"current_account"`
	Accounts       []AccountQuota `json:"accounts"`
	UpdatedAt      int64          `json:"updated_at"`

	// Source is "cockpit" (data from Cockpit Tools) or "live" (read from the Antigravity language server).
	Source           string `json:"source,omitempty"`
	CockpitInstalled bool   `json:"cockpit_installed"`
	CockpitHint      string `json:"cockpit_hint,omitempty"`
	// ProfileIsolated marks a strict-profile live-only snapshot whose JSON encoding omits
	// cockpit_installed so Web/iOS/Android clients neither show machine-wide Cockpit backup
	// accounts nor display the misleading "Install Cockpit Tools" guidance banner.
	ProfileIsolated bool `json:"-"`
	// BackendDisabled marks a live-only snapshot when MGY_ACCOUNT_BACKEND=none is explicitly
	// configured so clients hide backup accounts and omit the "Install Cockpit Tools" banner.
	BackendDisabled bool `json:"-"`

	// RefreshStatus reports the outcome of POST /api/v1/cockpit/refresh:
	// "refreshed" | "in_flight" | "cooldown" | "cockpit_offline" | "no_backups".
	RefreshStatus        string `json:"refresh_status,omitempty"`
	CooldownRemainingSec int    `json:"cooldown_remaining_sec,omitempty"`
	// AccountEpoch is a monotonic generation counter incremented on every account switch
	// so clients can discard out-of-order pre-switch quota snapshots.
	AccountEpoch uint64 `json:"account_epoch,omitempty"`
}

// MarshalJSON omits cockpit_installed in strict profile-isolated or explicitly disabled
// backend mode while keeping CockpitInstalled=false in Go memory (so internal fail-closed
// checks stay truthful).
func (r CockpitQuotaResponse) MarshalJSON() ([]byte, error) {
	type alias CockpitQuotaResponse
	if !r.ProfileIsolated && !r.BackendDisabled {
		return json.Marshal(alias(r))
	}
	return json.Marshal(struct {
		CurrentAccount       *AccountQuota  `json:"current_account"`
		Accounts             []AccountQuota `json:"accounts"`
		UpdatedAt            int64          `json:"updated_at"`
		Source               string         `json:"source,omitempty"`
		CockpitHint          string         `json:"cockpit_hint,omitempty"`
		RefreshStatus        string         `json:"refresh_status,omitempty"`
		CooldownRemainingSec int            `json:"cooldown_remaining_sec,omitempty"`
		AccountEpoch         uint64         `json:"account_epoch,omitempty"`
	}{
		CurrentAccount:       r.CurrentAccount,
		Accounts:             r.Accounts,
		UpdatedAt:            r.UpdatedAt,
		Source:               r.Source,
		CockpitHint:          r.CockpitHint,
		RefreshStatus:        r.RefreshStatus,
		CooldownRemainingSec: r.CooldownRemainingSec,
		AccountEpoch:         r.AccountEpoch,
	})
}

type accountsIndex struct {
	CurrentAccountID string `json:"current_account_id"`
	Accounts         []struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Name  string `json:"name"`
	} `json:"accounts"`
}

type cockpitConfig struct {
	WsEnabled          bool   `json:"ws_enabled"`
	WsPort             int    `json:"ws_port"`
	ReportEnabled      bool   `json:"report_enabled"`
	ReportPort         int    `json:"report_port"`
	ReportToken        string `json:"report_token"`
	AutoRefreshMinutes *int   `json:"auto_refresh_minutes"`
	GlobalProxyEnabled bool   `json:"global_proxy_enabled"`
	GlobalProxyURL     string `json:"global_proxy_url"`
	GlobalProxyNoProxy string `json:"global_proxy_no_proxy"`
}

type cockpitConfigCacheEntry struct {
	path    string
	modTime int64
	size    int64
	cfg     cockpitConfig
	valid   bool
}

var (
	cockpitConfigCacheMu sync.RWMutex
	cockpitConfigCache   cockpitConfigCacheEntry
)

func invalidateCockpitConfigCache() {
	cockpitConfigCacheMu.Lock()
	cockpitConfigCache = cockpitConfigCacheEntry{}
	cockpitConfigCacheMu.Unlock()
}

func cloneCockpitConfigWithEnv(base cockpitConfig) *cockpitConfig {
	cfg := base
	if base.AutoRefreshMinutes != nil {
		v := *base.AutoRefreshMinutes
		cfg.AutoRefreshMinutes = &v
	}
	// Environment variable overrides take precedence
	if envToken := strings.TrimSpace(os.Getenv("COCKPIT_REPORT_TOKEN")); envToken != "" {
		cfg.ReportToken = envToken
	}
	if envPort := strings.TrimSpace(os.Getenv("COCKPIT_REPORT_PORT")); envPort != "" {
		if p, convErr := strconv.Atoi(envPort); convErr == nil && p > 0 {
			cfg.ReportPort = p
		}
	}
	return &cfg
}

func getCockpitConfig() (*cockpitConfig, error) {
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return nil, err
	}
	configFile := filepath.Join(dataDir, "config.json")
	info, err := os.Stat(configFile)
	if err != nil {
		return nil, err
	}
	modTime := info.ModTime().UnixNano()
	size := info.Size()

	cockpitConfigCacheMu.RLock()
	if cockpitConfigCache.valid &&
		cockpitConfigCache.path == configFile &&
		cockpitConfigCache.modTime == modTime &&
		cockpitConfigCache.size == size {
		cached := cockpitConfigCache.cfg
		cockpitConfigCacheMu.RUnlock()
		return cloneCockpitConfigWithEnv(cached), nil
	}
	cockpitConfigCacheMu.RUnlock()

	cfgBytes, err := os.ReadFile(configFile)
	if err != nil {
		return nil, err
	}
	var cfg cockpitConfig
	if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
		return nil, err
	}
	if int64(len(cfgBytes)) == size {
		cockpitConfigCacheMu.Lock()
		cockpitConfigCache = cockpitConfigCacheEntry{
			path:    configFile,
			modTime: modTime,
			size:    size,
			cfg:     cfg,
			valid:   true,
		}
		cockpitConfigCacheMu.Unlock()
	}
	return cloneCockpitConfigWithEnv(cfg), nil
}

// SaveCockpitReportSettings updates report_enabled, report_port, and report_token in ~/.antigravity_cockpit/config.json
// preserving all existing fields.
func SaveCockpitReportSettings(enabled bool, port int, token string) error {
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return fmt.Errorf("failed to get cockpit data dir: %w", err)
	}
	configFile := filepath.Join(dataDir, "config.json")
	var rawMap map[string]any
	var existingBytes []byte

	if cfgBytes, err := os.ReadFile(configFile); err == nil {
		existingBytes = cfgBytes
		if err := json.Unmarshal(cfgBytes, &rawMap); err != nil || rawMap == nil {
			rawMap = make(map[string]any)
		}
	} else {
		rawMap = make(map[string]any)
	}

	rawMap["report_enabled"] = enabled
	if port > 0 {
		rawMap["report_port"] = port
	}
	if token != "" {
		rawMap["report_token"] = token
	}

	updatedBytes, err := json.MarshalIndent(rawMap, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	// Backup previous config (not updatedBytes) with restricted owner-only permissions
	if len(existingBytes) > 0 {
		_ = securefile.WriteFileAtomic(configFile+".bak", existingBytes)
	}

	if err := securefile.WriteFileAtomic(configFile, updatedBytes); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	invalidateCockpitConfigCache()
	InvalidatePortCache()
	return nil
}

// ResetCockpitIntegrationResult summarizes which mgy-managed fields in Cockpit Tools'
// config.json were (or would be, in dry-run mode) reverted while leaving third-party
// account storage and unrelated settings completely untouched.
type ResetCockpitIntegrationResult struct {
	DataDir            string
	ConfigPath         string
	ConfigFound        bool
	Changed            bool
	ChangedFields      []string
	ReportPort         int
	HasAutoRefresh     bool
	AutoRefreshMinutes int
	BackupPath         string
}

// CockpitDirEntry describes an existing local Cockpit Tools data path (real dir or symlink).
type CockpitDirEntry struct {
	Path      string
	IsSymlink bool
	Target    string
}

// peekCockpitDataDir resolves the existing Cockpit Tools data directory strictly read-only,
// without creating directories or bidirectional symlinks as a side effect.
func peekCockpitDataDir() (string, bool, error) {
	if override := strings.TrimSpace(os.Getenv("COCKPIT_TOOLS_DATA_DIR")); override != "" {
		fi, err := os.Stat(override)
		return override, err == nil && fi.IsDir(), nil
	}
	if override := strings.TrimSpace(os.Getenv("COCKPIT_DATA_DIR")); override != "" {
		fi, err := os.Stat(override)
		return override, err == nil && fi.IsDir(), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false, err
	}

	officialDir := filepath.Join(home, ".cockpit_tools")
	legacyDir := filepath.Join(home, ".antigravity_cockpit")

	if fi, sErr := os.Stat(officialDir); sErr == nil && fi.IsDir() {
		return officialDir, true, nil
	}
	if fi, sErr := os.Stat(legacyDir); sErr == nil && fi.IsDir() {
		return legacyDir, true, nil
	}
	return officialDir, false, nil
}

// detectExistingCockpitDirs inspects standard and env-overridden Cockpit Tools paths via Lstat
// without creating symlinks or modifying disk.
func detectExistingCockpitDirs() []CockpitDirEntry {
	var candidates []string
	if override := strings.TrimSpace(os.Getenv("COCKPIT_TOOLS_DATA_DIR")); override != "" {
		candidates = append(candidates, override)
	}
	if override := strings.TrimSpace(os.Getenv("COCKPIT_DATA_DIR")); override != "" {
		candidates = append(candidates, override)
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		candidates = append(candidates,
			filepath.Join(home, ".cockpit_tools"),
			filepath.Join(home, ".antigravity_cockpit"),
		)
	}

	seen := make(map[string]bool, len(candidates))
	var entries []CockpitDirEntry
	for _, raw := range candidates {
		clean := filepath.Clean(raw)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		fi, err := os.Lstat(clean)
		if err != nil {
			continue
		}
		entry := CockpitDirEntry{
			Path:      clean,
			IsSymlink: fi.Mode()&os.ModeSymlink != 0,
		}
		if entry.IsSymlink {
			if target, rErr := os.Readlink(clean); rErr == nil {
				entry.Target = target
			}
		}
		entries = append(entries, entry)
	}
	return entries
}

// ResetCockpitIntegrationSettings reverts only the integration fields mgy writes inside
// Cockpit Tools' config.json (report_enabled, report_token, antigravity_launch_on_switch)
// while preserving auto_refresh_minutes, proxy settings, and all third-party account vaults.
func ResetCockpitIntegrationSettings(dryRun bool) (*ResetCockpitIntegrationResult, error) {
	dataDir, exists, err := peekCockpitDataDir()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve cockpit data dir: %w", err)
	}
	configFile := filepath.Join(dataDir, "config.json")
	res := &ResetCockpitIntegrationResult{
		DataDir:    dataDir,
		ConfigPath: configFile,
	}
	if !exists {
		return res, nil
	}

	cfgBytes, err := os.ReadFile(configFile)
	if err != nil {
		if os.IsNotExist(err) {
			return res, nil
		}
		return nil, fmt.Errorf("failed to read cockpit config.json: %w", err)
	}
	res.ConfigFound = true

	var rawMap map[string]any
	if err := json.Unmarshal(cfgBytes, &rawMap); err != nil {
		return nil, fmt.Errorf("failed to parse cockpit config.json: %w", err)
	}
	if rawMap == nil {
		return res, nil
	}

	if v, ok := rawMap["report_port"].(float64); ok && int(v) > 0 {
		res.ReportPort = int(v)
	}
	if v, ok := rawMap["auto_refresh_minutes"].(float64); ok {
		res.HasAutoRefresh = true
		res.AutoRefreshMinutes = int(v)
	}

	if enabled, ok := rawMap["report_enabled"].(bool); ok && enabled {
		rawMap["report_enabled"] = false
		res.ChangedFields = append(res.ChangedFields, "report_enabled: true -> false")
	}
	if tok, ok := rawMap["report_token"].(string); ok && strings.TrimSpace(tok) != "" {
		rawMap["report_token"] = ""
		res.ChangedFields = append(res.ChangedFields, "report_token: cleared")
	}
	if launchOnSwitch, ok := rawMap["antigravity_launch_on_switch"].(bool); ok && !launchOnSwitch {
		rawMap["antigravity_launch_on_switch"] = true
		res.ChangedFields = append(res.ChangedFields, "antigravity_launch_on_switch: false -> true")
	}

	res.Changed = len(res.ChangedFields) > 0
	if dryRun || !res.Changed {
		return res, nil
	}

	updatedBytes, err := json.MarshalIndent(rawMap, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal cockpit config.json: %w", err)
	}

	backupPath := configFile + ".bak"
	if len(cfgBytes) > 0 {
		_ = securefile.WriteFileAtomic(backupPath, cfgBytes)
		res.BackupPath = backupPath
	}
	if err := securefile.WriteFileAtomic(configFile, append(updatedBytes, '\n')); err != nil {
		return nil, fmt.Errorf("failed to write cockpit config.json: %w", err)
	}
	invalidateCockpitConfigCache()
	InvalidatePortCache()
	return res, nil
}

// SaveCockpitAutoRefreshMinutes updates auto_refresh_minutes in ~/.antigravity_cockpit/config.json
// while preserving all existing fields. Setting -1 disables Cockpit Tools' background auto-refresh.
func SaveCockpitAutoRefreshMinutes(minutes int) error {
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return fmt.Errorf("failed to get cockpit data dir: %w", err)
	}
	configFile := filepath.Join(dataDir, "config.json")
	var rawMap map[string]any
	var existingBytes []byte

	if cfgBytes, err := os.ReadFile(configFile); err == nil {
		existingBytes = cfgBytes
		if err := json.Unmarshal(cfgBytes, &rawMap); err != nil || rawMap == nil {
			rawMap = make(map[string]any)
		}
	} else {
		rawMap = make(map[string]any)
	}

	rawMap["auto_refresh_minutes"] = minutes

	updatedBytes, err := json.MarshalIndent(rawMap, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if len(existingBytes) > 0 {
		_ = securefile.WriteFileAtomic(configFile+".bak", existingBytes)
	}
	if err := securefile.WriteFileAtomic(configFile, append(updatedBytes, '\n')); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}
	invalidateCockpitConfigCache()
	return nil
}

// GenerateSecureToken creates a 32-character cryptographically secure token.
func GenerateSecureToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// CockpitConfigStatus summarizes the current readiness of Cockpit Tools HTTP service.
type CockpitConfigStatus struct {
	Configured    bool
	ReportEnabled bool
	ReportPort    int
	ReportToken   string
	IsDefault     bool
	Reason        string
}

// CheckCockpitConfigStatus inspects whether Cockpit Tools HTTP report service is properly configured.
func CheckCockpitConfigStatus() CockpitConfigStatus {
	cfg, err := getCockpitConfig()
	if err != nil {
		return CockpitConfigStatus{
			Configured: false,
			Reason:     i18n.Cat("api.cockpit.cockpit_config_file_not_found_antigrav"),
		}
	}
	token := strings.TrimSpace(cfg.ReportToken)
	isDefault := token == "change-this-token"
	port := cfg.ReportPort
	if port <= 0 {
		port = 18081
	}

	if !cfg.ReportEnabled {
		return CockpitConfigStatus{
			Configured:    false,
			ReportEnabled: false,
			ReportPort:    port,
			ReportToken:   token,
			IsDefault:     isDefault,
			Reason:        i18n.Cat("api.cockpit.http_report_service_is_disabled_report"),
		}
	}
	if token == "" || isDefault {
		return CockpitConfigStatus{
			Configured:    false,
			ReportEnabled: true,
			ReportPort:    port,
			ReportToken:   token,
			IsDefault:     isDefault,
			Reason:        i18n.Cat("api.cockpit.access_token_is_not_configured_still_u"),
		}
	}

	return CockpitConfigStatus{
		Configured:    true,
		ReportEnabled: true,
		ReportPort:    port,
		ReportToken:   token,
		IsDefault:     false,
	}
}

// GetAutoRefreshInterval reads the configured auto_refresh_minutes from ~/.antigravity_cockpit/config.json.
// When auto_refresh_minutes is explicitly configured to <= 0 (e.g. -1 to disable in Cockpit Tools),
// returns 0 to indicate disabled instead of falling back to defaultInterval.
// When the config file or field is missing, returns defaultInterval.
func GetAutoRefreshInterval(defaultInterval time.Duration) time.Duration {
	cfg, err := getCockpitConfig()
	if err == nil && cfg != nil && cfg.AutoRefreshMinutes != nil {
		if *cfg.AutoRefreshMinutes <= 0 {
			return 0
		}
		return time.Duration(*cfg.AutoRefreshMinutes) * time.Minute
	}
	return defaultInterval
}

// GetCockpitAutoRefreshMinutes returns the configured auto_refresh_minutes value and whether it was present.
func GetCockpitAutoRefreshMinutes() (int, bool) {
	cfg, err := getCockpitConfig()
	if err != nil || cfg == nil || cfg.AutoRefreshMinutes == nil {
		return 0, false
	}
	return *cfg.AutoRefreshMinutes, true
}

type quotaSummaryGroup struct {
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
	Buckets     []struct {
		BucketID          string   `json:"bucketId"`
		DisplayName       string   `json:"displayName"`
		RemainingFraction *float64 `json:"remainingFraction"`
		ResetTime         string   `json:"resetTime"`
	} `json:"buckets"`
}

type cachePayload struct {
	UpdatedAt int64 `json:"updatedAt"`
	Payload   struct {
		SubscriptionTier string `json:"subscription_tier,omitempty"`
		Models           map[string]struct {
			DisplayName string `json:"displayName"`
			QuotaInfo   struct {
				RemainingFraction *float64 `json:"remainingFraction"`
				ResetTime         string   `json:"resetTime"`
			} `json:"quotaInfo"`
		} `json:"models"`
		QuotaSummary struct {
			Groups            []quotaSummaryGroup       `json:"groups"`
			BankedResets      []quotaSummaryBankedReset `json:"bankedResets,omitempty"`
			BankedResetsSnake []quotaSummaryBankedReset `json:"banked_resets,omitempty"`
		} `json:"quota_summary"`
	} `json:"payload"`
}

type quotaSummaryBankedReset struct {
	ResetID          string   `json:"resetId"`
	ResetIDSnake     string   `json:"reset_id,omitempty"`
	DisplayLabel     string   `json:"displayLabel"`
	DisplayLabelSnk  string   `json:"display_label,omitempty"`
	ExpireTime       string   `json:"expireTime"`
	ExpireTimeSnake  string   `json:"expire_time,omitempty"`
	Claimable        bool     `json:"claimable"`
	IneligibleReason string   `json:"ineligibleReason"`
	IneligibleSnake  string   `json:"ineligible_reason,omitempty"`
	RemainingCount   int32    `json:"remainingCount"`
	RemainingSnake   int32    `json:"remaining_count,omitempty"`
	BucketIDs        []string `json:"bucketIds"`
	BucketIDsSnake   []string `json:"bucket_ids,omitempty"`
}

func normalizeBankedResetIneligibleReason(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "QUOTA_SUMMARY_BANKED_RESET_INELIGIBLE_REASON_")
	s = strings.TrimPrefix(s, "BANKED_QUOTA_RESET_INELIGIBLE_REASON_")
	if s == "" || s == "UNSPECIFIED" {
		return ""
	}
	return s
}

// normalizeLicenseType maps upstream HasAuthTokenResponse.licenseType enum strings
// (e.g. "LICENSE_TYPE_WORKSPACE", "LICENSE_TYPE_GE_SAAS", "LICENSE_TYPE_CLASSIC")
// to compact uppercase identifiers ("WORKSPACE", "GE_SAAS", "CLASSIC", or "").
func normalizeLicenseType(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "LICENSE_TYPE_")
	if s == "" || s == "UNSPECIFIED" {
		return ""
	}
	return s
}

func normalizeBankedResets(raw []quotaSummaryBankedReset) []BankedQuotaReset {
	if len(raw) == 0 {
		return nil
	}
	out := make([]BankedQuotaReset, 0, len(raw))
	for _, r := range raw {
		count := r.RemainingCount
		if count <= 0 && r.RemainingSnake > 0 {
			count = r.RemainingSnake
		}
		if count <= 0 {
			continue
		}
		resetID := strings.TrimSpace(r.ResetID)
		if resetID == "" {
			resetID = strings.TrimSpace(r.ResetIDSnake)
		}
		label := strings.TrimSpace(r.DisplayLabel)
		if label == "" {
			label = strings.TrimSpace(r.DisplayLabelSnk)
		}
		expire := strings.TrimSpace(r.ExpireTime)
		if expire == "" {
			expire = strings.TrimSpace(r.ExpireTimeSnake)
		}
		reasonRaw := strings.TrimSpace(r.IneligibleReason)
		if reasonRaw == "" {
			reasonRaw = strings.TrimSpace(r.IneligibleSnake)
		}
		reason := ""
		if !r.Claimable {
			reason = normalizeBankedResetIneligibleReason(reasonRaw)
		}
		rawBuckets := r.BucketIDs
		if len(rawBuckets) == 0 {
			rawBuckets = r.BucketIDsSnake
		}
		var buckets []string
		seen := make(map[string]struct{}, len(rawBuckets))
		for _, bid := range rawBuckets {
			bid = strings.TrimSpace(bid)
			if bid == "" {
				continue
			}
			if _, ok := seen[bid]; ok {
				continue
			}
			seen[bid] = struct{}{}
			buckets = append(buckets, bid)
		}
		if resetID == "" {
			resetID = fmt.Sprintf("reset-%d", len(out)+1)
		}
		out = append(out, BankedQuotaReset{
			ResetID:          resetID,
			DisplayLabel:     label,
			ExpireTime:       expire,
			Claimable:        r.Claimable,
			IneligibleReason: reason,
			RemainingCount:   count,
			BucketIDs:        buckets,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

type storedQuotaSummaryWindow struct {
	ID               string   `json:"id"`
	Period           string   `json:"period"`
	Percentage       *float64 `json:"percentage"`
	ResetTime        string   `json:"reset_time"`
	SummaryExhausted *bool    `json:"summary_exhausted,omitempty"`
}

type storedQuotaSummaryGroup struct {
	ID      string                     `json:"id"`
	Name    string                     `json:"name"`
	Models  []string                   `json:"models,omitempty"`
	Windows []storedQuotaSummaryWindow `json:"windows"`
}

type storedAccountModelQuota struct {
	Name             string   `json:"name"`
	DisplayName      string   `json:"display_name"`
	Percentage       *float64 `json:"percentage"`
	ResetTime        string   `json:"reset_time"`
	SummaryExhausted *bool    `json:"summary_exhausted,omitempty"`
}

type storedAccountQuota struct {
	SubscriptionTier      string                    `json:"subscription_tier"`
	TierID                string                    `json:"tier_id"`
	IsForbidden           bool                      `json:"is_forbidden"`
	LastUpdated           int64                     `json:"last_updated"`
	QuotaSummaryUpdatedAt int64                     `json:"quota_summary_updated_at"`
	QuotaSummaryStale     bool                      `json:"quota_summary_stale"`
	QuotaDataStale        bool                      `json:"quota_data_stale"`
	QueriedWithAgy        *bool                     `json:"queried_with_agy,omitempty"`
	QuotaSummaryGroups    []storedQuotaSummaryGroup `json:"quota_summary_groups,omitempty"`
	Models                []storedAccountModelQuota `json:"models"`
}

type quotaBucketKind uint8

const (
	bucketUnknown quotaBucketKind = iota
	bucketGemini5h
	bucketGeminiWeekly
	bucketClaude5h
	bucketClaudeWeekly
)

func classifyQuotaBucket(rawID, groupID, period string) quotaBucketKind {
	switch strings.ToLower(strings.TrimSpace(rawID)) {
	case "gemini-5h", "gemini_5h", "gemini:5h":
		return bucketGemini5h
	case "gemini-weekly", "gemini_weekly", "gemini:weekly":
		return bucketGeminiWeekly
	case "3p-5h", "3p_5h", "3p:5h", "claude-5h", "claude_5h", "claude:5h":
		return bucketClaude5h
	case "3p-weekly", "3p_weekly", "3p:weekly", "claude-weekly", "claude_weekly", "claude:weekly":
		return bucketClaudeWeekly
	}
	g := strings.ToLower(strings.TrimSpace(groupID))
	p := strings.ToLower(strings.TrimSpace(period))
	switch {
	case g == "gemini" && p == "5h":
		return bucketGemini5h
	case g == "gemini" && p == "weekly":
		return bucketGeminiWeekly
	case (g == "claude" || g == "3p") && p == "5h":
		return bucketClaude5h
	case (g == "claude" || g == "3p") && p == "weekly":
		return bucketClaudeWeekly
	}
	return bucketUnknown
}

func isDisabledModelKey(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return lower == "" || strings.HasSuffix(lower, "-disabled") || strings.HasSuffix(lower, "_disabled")
}

func storedPercentFraction(pct *float64, summaryExhausted *bool) *float64 {
	if pct != nil {
		f := *pct / 100.0
		return &f
	}
	if summaryExhausted != nil && *summaryExhausted {
		zero := 0.0
		return &zero
	}
	return nil
}

func storedQuotaUpdatedAt(sq *storedAccountQuota) time.Time {
	if sq == nil {
		return time.Time{}
	}
	tLast := parseCacheUpdatedAt(sq.LastUpdated)
	tSummary := parseCacheUpdatedAt(sq.QuotaSummaryUpdatedAt)
	if tSummary.After(tLast) {
		return tSummary
	}
	return tLast
}

func storedQuotaSubscriptionTier(sq *storedAccountQuota) string {
	if sq == nil {
		return ""
	}
	if tier := normalizeSubscriptionTier(sq.SubscriptionTier); tier != "" {
		return tier
	}
	return normalizeSubscriptionTier(sq.TierID)
}

func hasStoredQuotaData(sq *storedAccountQuota) bool {
	if sq == nil {
		return false
	}
	for _, g := range sq.QuotaSummaryGroups {
		for _, w := range g.Windows {
			if storedPercentFraction(w.Percentage, w.SummaryExhausted) != nil {
				return true
			}
		}
	}
	for _, m := range sq.Models {
		if storedPercentFraction(m.Percentage, m.SummaryExhausted) != nil {
			return true
		}
	}
	return false
}

type parsedQuotaSnapshot struct {
	updatedAt                time.Time
	updatedAtMs              int64
	gemini5h                 *QuotaMetric
	geminiWeekly             *QuotaMetric
	claude5h                 *QuotaMetric
	claudeWeekly             *QuotaMetric
	gemini4Argon             *QuotaMetric
	bankedResets             []BankedQuotaReset
	hasDedicatedArgonBucket  bool
	argonMergedInGeminiGroup bool
	hasModels                bool
	hasAnyQuotaData          bool
}

var (
	preferredClaudeModelKeys = []string{
		"claude-opus-5-5-high", "claude-sonnet-5-5-high",
		"claude-opus-5.5-(high)", "claude-sonnet-5.5-(high)",
		"claude-opus-4-6-thinking", "claude-sonnet-4-6",
	}
	preferredGeminiWeeklyModelKeys = []string{
		"gemini-4-hydrogen-high", "gemini-4-hydrogen-medium", "gemini-4-hydrogen-(high)",
		"gemini-4-carbon-high", "gemini-4-carbon-(high)",
		"gemini-3.8-flash-high", "gemini-3.8-flash-medium",
		"gemini-3-flash", "gemini-2.5-pro",
	}
	preferredGemini5hModelKeys = []string{
		"gemini-4-neon-high", "gemini-4-neon-(high)",
		"gemini-4-carbon-high", "gemini-4-carbon-(high)",
		"gemini-4-hydrogen-high", "gemini-4-hydrogen-(high)",
		"gemini-3.8-flash-high", "gemini-2.5-pro",
	}
	preferredArgonModelKeys = []string{
		"gemini-4-argon-high", "gemini-4-argon-medium", "gemini-4-argon-low", "gemini-4-argon",
		"gemini-4-argon-(high)", "gemini-4-argon-(medium)",
	}
)

func finalizeParsedQuotaSnapshot(snap *parsedQuotaSnapshot) {
	if snap == nil {
		return
	}
	tmp := AccountQuota{
		Gemini5h:     snap.gemini5h,
		GeminiWeekly: snap.geminiWeekly,
		Gemini4Argon: snap.gemini4Argon,
	}
	if isArgonMergedIntoGemini(&tmp, snap.hasDedicatedArgonBucket, snap.argonMergedInGeminiGroup) {
		snap.gemini4Argon = nil
	}
}

func parseCachePayloadSnapshot(cp cachePayload, isFree bool) parsedQuotaSnapshot {
	var snap parsedQuotaSnapshot
	if ts := parseCacheUpdatedAt(cp.UpdatedAt); !ts.IsZero() {
		snap.updatedAt = ts
		snap.updatedAtMs = ts.UnixMilli()
	}
	snap.hasModels = len(cp.Payload.Models) > 0

	// 1. Structured QuotaSummary buckets first.
	for _, g := range cp.Payload.QuotaSummary.Groups {
		groupHasGemini := false
		for _, b := range g.Buckets {
			switch classifyQuotaBucket(b.BucketID, "", "") {
			case bucketGemini5h:
				groupHasGemini = true
				if !isFree && b.RemainingFraction != nil {
					snap.gemini5h = makeMetric(b.RemainingFraction, b.ResetTime)
					snap.hasAnyQuotaData = true
				}
			case bucketGeminiWeekly:
				groupHasGemini = true
				if b.RemainingFraction != nil {
					snap.geminiWeekly = makeMetric(b.RemainingFraction, b.ResetTime)
					snap.hasAnyQuotaData = true
				}
			case bucketClaude5h:
				if !isFree && b.RemainingFraction != nil {
					snap.claude5h = makeMetric(b.RemainingFraction, b.ResetTime)
					snap.hasAnyQuotaData = true
				}
			case bucketClaudeWeekly:
				if b.RemainingFraction != nil {
					snap.claudeWeekly = makeMetric(b.RemainingFraction, b.ResetTime)
					snap.hasAnyQuotaData = true
				}
			default:
				if snap.gemini4Argon == nil && isArgonModelOrBucket(b.BucketID) && b.RemainingFraction != nil {
					snap.gemini4Argon = makeMetric(b.RemainingFraction, b.ResetTime)
					snap.hasDedicatedArgonBucket = true
					snap.hasAnyQuotaData = true
				}
			}
		}
		if groupHasGemini && groupMentionsArgon(g.DisplayName, g.Description) {
			snap.argonMergedInGeminiGroup = true
		}
	}
	if len(cp.Payload.QuotaSummary.BankedResets) > 0 {
		snap.bankedResets = normalizeBankedResets(cp.Payload.QuotaSummary.BankedResets)
	} else if len(cp.Payload.QuotaSummary.BankedResetsSnake) > 0 {
		snap.bankedResets = normalizeBankedResets(cp.Payload.QuotaSummary.BankedResetsSnake)
	}

	// 2. Fallback to model-level quotaInfo if base buckets were not populated.
	pickModelByKeys := func(keys []string) *QuotaMetric {
		for _, k := range keys {
			if m, ok := cp.Payload.Models[k]; ok && m.QuotaInfo.RemainingFraction != nil {
				return makeMetric(m.QuotaInfo.RemainingFraction, m.QuotaInfo.ResetTime)
			}
		}
		return nil
	}
	pickModelMatching := func(match func(lowerKey string) bool) *QuotaMetric {
		for k, m := range cp.Payload.Models {
			if m.QuotaInfo.RemainingFraction == nil || isDisabledModelKey(k) || classifyQuotaBucket(k, "", "") != bucketUnknown {
				continue
			}
			if match(strings.ToLower(k)) {
				return makeMetric(m.QuotaInfo.RemainingFraction, m.QuotaInfo.ResetTime)
			}
		}
		return nil
	}

	if isFree {
		// Free accounts strictly only have Weekly quotas, no 5h rolling window.
		snap.claude5h = nil
		snap.gemini5h = nil
		if snap.claudeWeekly == nil {
			if m := pickModelByKeys(preferredClaudeModelKeys); m != nil {
				snap.claudeWeekly = m
				snap.hasAnyQuotaData = true
			} else if m := pickModelMatching(func(lk string) bool { return strings.Contains(lk, "claude") || strings.Contains(lk, "gpt") }); m != nil {
				snap.claudeWeekly = m
				snap.hasAnyQuotaData = true
			}
		}
		if snap.geminiWeekly == nil {
			if m := pickModelByKeys(preferredGeminiWeeklyModelKeys); m != nil {
				snap.geminiWeekly = m
				snap.hasAnyQuotaData = true
			} else if m := pickModelMatching(func(lk string) bool { return strings.Contains(lk, "gemini") && !isArgonModelOrBucket(lk) }); m != nil {
				snap.geminiWeekly = m
				snap.hasAnyQuotaData = true
			}
		}
	} else {
		if snap.claude5h == nil {
			if m := pickModelByKeys(preferredClaudeModelKeys); m != nil {
				snap.claude5h = m
				snap.hasAnyQuotaData = true
			} else if m := pickModelMatching(func(lk string) bool { return strings.Contains(lk, "claude") || strings.Contains(lk, "gpt") }); m != nil {
				snap.claude5h = m
				snap.hasAnyQuotaData = true
			}
		}
		if snap.gemini5h == nil {
			if m := pickModelByKeys(preferredGemini5hModelKeys); m != nil {
				snap.gemini5h = m
				snap.hasAnyQuotaData = true
			} else if m := pickModelMatching(func(lk string) bool { return strings.Contains(lk, "gemini") && !isArgonModelOrBucket(lk) }); m != nil {
				snap.gemini5h = m
				snap.hasAnyQuotaData = true
			}
		}
	}

	if !snap.argonMergedInGeminiGroup && snap.gemini4Argon == nil && len(cp.Payload.Models) > 0 {
		if m := pickModelByKeys(preferredArgonModelKeys); m != nil {
			snap.gemini4Argon = m
			snap.hasAnyQuotaData = true
		} else if m := pickModelMatching(isArgonModelOrBucket); m != nil {
			snap.gemini4Argon = m
			snap.hasAnyQuotaData = true
		}
	}

	finalizeParsedQuotaSnapshot(&snap)
	return snap
}

func parseStoredQuotaSnapshot(sq *storedAccountQuota, isFree bool) parsedQuotaSnapshot {
	var snap parsedQuotaSnapshot
	if sq == nil {
		return snap
	}
	if ts := storedQuotaUpdatedAt(sq); !ts.IsZero() {
		snap.updatedAt = ts
		snap.updatedAtMs = ts.UnixMilli()
	}

	// 1. Cockpit Tools v1.5+ authoritative quota_summary_groups (covers both agy CLI and fallback API).
	for _, g := range sq.QuotaSummaryGroups {
		groupHasGemini := false
		for _, w := range g.Windows {
			frac := storedPercentFraction(w.Percentage, w.SummaryExhausted)
			if frac == nil {
				continue
			}
			switch classifyQuotaBucket(w.ID, g.ID, w.Period) {
			case bucketGemini5h:
				groupHasGemini = true
				if !isFree {
					snap.gemini5h = makeMetric(frac, w.ResetTime)
					snap.hasAnyQuotaData = true
				}
			case bucketGeminiWeekly:
				groupHasGemini = true
				snap.geminiWeekly = makeMetric(frac, w.ResetTime)
				snap.hasAnyQuotaData = true
			case bucketClaude5h:
				if !isFree {
					snap.claude5h = makeMetric(frac, w.ResetTime)
					snap.hasAnyQuotaData = true
				}
			case bucketClaudeWeekly:
				snap.claudeWeekly = makeMetric(frac, w.ResetTime)
				snap.hasAnyQuotaData = true
			default:
				if snap.gemini4Argon == nil && isArgonModelOrBucket(w.ID) {
					snap.gemini4Argon = makeMetric(frac, w.ResetTime)
					snap.hasDedicatedArgonBucket = true
					snap.hasAnyQuotaData = true
				}
			}
		}
		if groupHasGemini && groupMentionsArgon(g.Name, strings.Join(g.Models, ", ")) {
			snap.argonMergedInGeminiGroup = true
		}
	}

	// 2. Synthetic bucket entries in models[] (e.g. gemini-5h, gemini-weekly, 3p-5h, 3p-weekly)
	// plus index non-bucket models for fallback.
	modelByLower := make(map[string]storedAccountModelQuota, len(sq.Models))
	nonBucketModels := make([]storedAccountModelQuota, 0, len(sq.Models))
	for _, m := range sq.Models {
		frac := storedPercentFraction(m.Percentage, m.SummaryExhausted)
		if frac == nil {
			continue
		}
		if kind := classifyQuotaBucket(m.Name, "", ""); kind != bucketUnknown {
			switch kind {
			case bucketGemini5h:
				if !isFree && snap.gemini5h == nil {
					snap.gemini5h = makeMetric(frac, m.ResetTime)
					snap.hasAnyQuotaData = true
				}
			case bucketGeminiWeekly:
				if snap.geminiWeekly == nil {
					snap.geminiWeekly = makeMetric(frac, m.ResetTime)
					snap.hasAnyQuotaData = true
				}
			case bucketClaude5h:
				if !isFree && snap.claude5h == nil {
					snap.claude5h = makeMetric(frac, m.ResetTime)
					snap.hasAnyQuotaData = true
				}
			case bucketClaudeWeekly:
				if snap.claudeWeekly == nil {
					snap.claudeWeekly = makeMetric(frac, m.ResetTime)
					snap.hasAnyQuotaData = true
				}
			}
			continue
		}
		if isDisabledModelKey(m.Name) {
			continue
		}
		lk := strings.ToLower(strings.TrimSpace(m.Name))
		if _, exists := modelByLower[lk]; !exists {
			modelByLower[lk] = m
		}
		nonBucketModels = append(nonBucketModels, m)
		snap.hasModels = true
	}

	// 3. Model-level fallback (essential for FREE accounts where quota_summary_groups is absent).
	pickModelByKeys := func(keys []string) *QuotaMetric {
		for _, k := range keys {
			if m, ok := modelByLower[k]; ok {
				if frac := storedPercentFraction(m.Percentage, m.SummaryExhausted); frac != nil {
					return makeMetric(frac, m.ResetTime)
				}
			}
		}
		return nil
	}
	pickModelMatching := func(match func(lowerName string) bool) *QuotaMetric {
		for _, m := range nonBucketModels {
			lk := strings.ToLower(strings.TrimSpace(m.Name))
			if !match(lk) {
				continue
			}
			if frac := storedPercentFraction(m.Percentage, m.SummaryExhausted); frac != nil {
				return makeMetric(frac, m.ResetTime)
			}
		}
		return nil
	}

	if isFree {
		snap.claude5h = nil
		snap.gemini5h = nil
		if snap.claudeWeekly == nil {
			if m := pickModelByKeys(preferredClaudeModelKeys); m != nil {
				snap.claudeWeekly = m
				snap.hasAnyQuotaData = true
			} else if m := pickModelMatching(func(lk string) bool { return strings.Contains(lk, "claude") || strings.Contains(lk, "gpt") }); m != nil {
				snap.claudeWeekly = m
				snap.hasAnyQuotaData = true
			}
		}
		if snap.geminiWeekly == nil {
			if m := pickModelByKeys(preferredGeminiWeeklyModelKeys); m != nil {
				snap.geminiWeekly = m
				snap.hasAnyQuotaData = true
			} else if m := pickModelMatching(func(lk string) bool { return strings.Contains(lk, "gemini") && !isArgonModelOrBucket(lk) }); m != nil {
				snap.geminiWeekly = m
				snap.hasAnyQuotaData = true
			}
		}
	} else {
		if snap.claude5h == nil {
			if m := pickModelByKeys(preferredClaudeModelKeys); m != nil {
				snap.claude5h = m
				snap.hasAnyQuotaData = true
			} else if m := pickModelMatching(func(lk string) bool { return strings.Contains(lk, "claude") || strings.Contains(lk, "gpt") }); m != nil {
				snap.claude5h = m
				snap.hasAnyQuotaData = true
			}
		}
		if snap.gemini5h == nil {
			if m := pickModelByKeys(preferredGemini5hModelKeys); m != nil {
				snap.gemini5h = m
				snap.hasAnyQuotaData = true
			} else if m := pickModelMatching(func(lk string) bool { return strings.Contains(lk, "gemini") && !isArgonModelOrBucket(lk) }); m != nil {
				snap.gemini5h = m
				snap.hasAnyQuotaData = true
			}
		}
	}

	if !snap.argonMergedInGeminiGroup && snap.gemini4Argon == nil && len(nonBucketModels) > 0 {
		if m := pickModelByKeys(preferredArgonModelKeys); m != nil {
			snap.gemini4Argon = m
			snap.hasAnyQuotaData = true
		} else if m := pickModelMatching(isArgonModelOrBucket); m != nil {
			snap.gemini4Argon = m
			snap.hasAnyQuotaData = true
		}
	}

	finalizeParsedQuotaSnapshot(&snap)
	return snap
}

func extractStoredAccountQuota(raw any) *storedAccountQuota {
	if raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var sq storedAccountQuota
	if err := json.Unmarshal(b, &sq); err != nil {
		return nil
	}
	return &sq
}

// NormalizeSubscriptionTier maps raw Antigravity / Cockpit tier strings
// (e.g. "g1-ultra-tier", "g1-pro-tier", "enterprise-tier", "free-tier") to
// "ULTRA", "ENTERPRISE", "TEAMS", "PRO", "FREE", or "".
func NormalizeSubscriptionTier(raw string) string {
	return normalizeSubscriptionTier(raw)
}

// normalizeSubscriptionTier maps Cockpit Tools' raw subscription_tier string
// (e.g. "g1-ultra-tier", "g1-pro-tier", "enterprise-tier", "free-tier") to
// "ULTRA", "ENTERPRISE", "TEAMS", "PRO", "FREE", or "".
func normalizeSubscriptionTier(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" || t == "unknown" {
		return ""
	}
	if strings.Contains(t, "ultra") {
		return "ULTRA"
	}
	if strings.Contains(t, "enterprise") {
		return "ENTERPRISE"
	}
	if strings.Contains(t, "team") || strings.Contains(t, "workspace") || strings.Contains(t, "business") {
		return "TEAMS"
	}
	if strings.Contains(t, "pro") {
		return "PRO"
	}
	if strings.Contains(t, "free") || strings.Contains(t, "starter") || strings.Contains(t, "standard") || strings.Contains(t, "hobby") {
		return "FREE"
	}
	return ""
}

// accountTierSortRank orders backup accounts by subscription tier:
// ULTRA first (0), ENTERPRISE/TEAMS/PRO/other paid or unknown tiers in the middle (1), FREE last (2).
// Stable sorting preserves the original Cockpit index order within each tier group.
func accountTierSortRank(a AccountQuota) int {
	tier := strings.ToUpper(strings.TrimSpace(a.SubscriptionTier))
	switch {
	case strings.Contains(tier, "ULTRA"):
		return 0
	case strings.Contains(tier, "ENTERPRISE"), strings.Contains(tier, "TEAM"), strings.Contains(tier, "PRO"):
		return 1
	case strings.Contains(tier, "FREE"):
		return 2
	case a.Gemini5h == nil && a.Claude5h == nil:
		return 2
	default:
		return 1
	}
}

func isArgonModelOrBucket(id string) bool {
	lower := strings.ToLower(strings.TrimSpace(id))
	if lower == "" || strings.HasSuffix(lower, "-disabled") || strings.HasSuffix(lower, "_disabled") {
		return false
	}
	return strings.Contains(lower, "argon")
}

func groupMentionsArgon(displayName, description string) bool {
	return strings.Contains(strings.ToLower(displayName), "argon") ||
		strings.Contains(strings.ToLower(description), "argon")
}

// isQuotaMetricMirrored reports whether candidate (e.g. model-level Gemini 4 Argon) is
// simply mirroring another bucket (e.g. Gemini 5h / Gemini Weekly) after upstream folded
// the standalone Argon pool into the main Gemini pool. Allows ±0.5% fraction rounding and
// ±60s resetTime jitter between group-level and model-level fields.
func isQuotaMetricMirrored(candidate, ref *QuotaMetric) bool {
	if candidate == nil || ref == nil {
		return false
	}
	if math.Abs(candidate.RemainingFraction-ref.RemainingFraction) > 0.005 {
		return false
	}
	tA, errA := time.Parse(time.RFC3339, strings.TrimSpace(candidate.ResetTime))
	tB, errB := time.Parse(time.RFC3339, strings.TrimSpace(ref.ResetTime))
	if errA != nil || errB != nil {
		return false
	}
	diff := tA.Sub(tB)
	if diff < 0 {
		diff = -diff
	}
	return diff <= 60*time.Second
}

func isArgonMergedIntoGemini(acc *AccountQuota, hasDedicatedArgonBucket, argonMergedInGeminiGroup bool) bool {
	if acc == nil || acc.Gemini4Argon == nil || hasDedicatedArgonBucket {
		return false
	}
	if argonMergedInGeminiGroup {
		return true
	}
	return isQuotaMetricMirrored(acc.Gemini4Argon, acc.Gemini5h) ||
		isQuotaMetricMirrored(acc.Gemini4Argon, acc.GeminiWeekly)
}

// RefreshMode controls whether a backup quota refresh is triggered manually by user action
// or lazily when opening the quota sheet (subject to cooldown).
type RefreshMode string

const (
	RefreshModeManual RefreshMode = "manual"
	RefreshModeLazy   RefreshMode = "lazy"

	RefreshStatusRefreshed      = "refreshed"
	RefreshStatusInFlight       = "in_flight"
	RefreshStatusCooldown       = "cooldown"
	RefreshStatusCockpitOffline = "cockpit_offline"
	RefreshStatusNoBackups      = "no_backups"

	DefaultLazyRefreshCooldown = 10 * time.Minute
)

// RefreshOutcome summarizes the result of a backup quota refresh request.
type RefreshOutcome struct {
	Status               string
	CooldownRemainingSec int
	Err                  error
}

// ParseRefreshMode normalizes a query parameter into RefreshModeLazy or RefreshModeManual.
func ParseRefreshMode(raw string) RefreshMode {
	if strings.EqualFold(strings.TrimSpace(raw), string(RefreshModeLazy)) {
		return RefreshModeLazy
	}
	return RefreshModeManual
}

// GetLazyRefreshCooldown returns the cooldown interval for lazy quota sheet opens.
// Defaults to 10 minutes; override via COCKPIT_LAZY_REFRESH_COOLDOWN_SEC (0 disables cooldown).
func GetLazyRefreshCooldown() time.Duration {
	raw := strings.TrimSpace(os.Getenv("COCKPIT_LAZY_REFRESH_COOLDOWN_SEC"))
	if raw == "" {
		return DefaultLazyRefreshCooldown
	}
	sec, err := strconv.Atoi(raw)
	if err != nil || sec < 0 {
		return DefaultLazyRefreshCooldown
	}
	return time.Duration(sec) * time.Second
}

var (
	refreshMutex                     sync.Mutex
	isRefreshing                     bool
	refreshDone                      chan struct{}
	refreshEpoch                     uint64
	refreshFollowUpNeeded            bool
	refreshFollowUpEpoch             uint64
	refreshFollowUpEmail             string
	refreshFollowUpDone              chan struct{}
	lastRefreshStatus                string
	lastRefreshAttempt               time.Time
	lastBackupRefreshAt              time.Time
	refreshWaitTimeout               = 10 * time.Second
	manualRefreshDebounce            = 5 * time.Second
	cockpitNowFunc                   = time.Now
	selectBackupAccountsForRefreshFn = selectBackupAccountsForRefresh
)

// ResetRefreshStateForTest clears in-memory refresh/cooldown tracking for isolated unit tests.
func ResetRefreshStateForTest() {
	refreshMutex.Lock()
	isRefreshing = false
	refreshDone = nil
	refreshEpoch = 0
	refreshFollowUpNeeded = false
	refreshFollowUpEpoch = 0
	refreshFollowUpEmail = ""
	refreshFollowUpDone = nil
	lastRefreshStatus = ""
	lastRefreshAttempt = time.Time{}
	lastBackupRefreshAt = time.Time{}
	refreshMutex.Unlock()
	ResetRecentLiveQuotasForTest()
}

// GetCockpitDataDir returns the path to Cockpit Tools data directory.
// Resolution order aligns with official Cockpit Tools:
// 1. COCKPIT_TOOLS_DATA_DIR environment variable (official)
// 2. COCKPIT_DATA_DIR environment variable (legacy)
// 3. ~/.cockpit_tools directory (official primary default)
// 4. ~/.antigravity_cockpit directory (legacy default)
// If neither exists, defaults to ~/.cockpit_tools and ensures bidirectional symlink compatibility.
func GetCockpitDataDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("COCKPIT_TOOLS_DATA_DIR")); override != "" {
		return override, nil
	}
	if override := strings.TrimSpace(os.Getenv("COCKPIT_DATA_DIR")); override != "" {
		return override, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	officialDir := filepath.Join(home, ".cockpit_tools")
	legacyDir := filepath.Join(home, ".antigravity_cockpit")

	// 1. If official directory exists, prefer it
	if fi, sErr := os.Stat(officialDir); sErr == nil && fi.IsDir() {
		// Ensure legacy symlink exists for backward compatibility if missing
		if _, lErr := os.Lstat(legacyDir); os.IsNotExist(lErr) {
			_ = os.Symlink(officialDir, legacyDir)
		}
		return officialDir, nil
	}

	// 2. If legacy directory exists, use it and ensure official symlink exists
	if fi, sErr := os.Stat(legacyDir); sErr == nil && fi.IsDir() {
		if _, oErr := os.Lstat(officialDir); os.IsNotExist(oErr) {
			_ = os.Symlink(legacyDir, officialDir)
		}
		return legacyDir, nil
	}

	// 3. Default to official directory
	return officialDir, nil
}

// formatResetFriendly converts an ISO timestamp to "3d 11h 34m" (if >24h), "7h 3m" (if <24h), "<1m", or "已就绪".
func formatResetFriendly(isoStr string) string {
	return formatResetFriendlyAt(isoStr, cockpitNowFunc())
}

func formatResetFriendlyAt(isoStr string, now time.Time) string {
	if strings.TrimSpace(isoStr) == "" {
		return "未知"
	}
	t, err := time.Parse(time.RFC3339Nano, isoStr)
	if err != nil {
		t, err = time.Parse(time.RFC3339, isoStr)
		if err != nil {
			return isoStr
		}
	}
	diff := t.Sub(now)
	if diff <= 0 {
		return "已就绪"
	}

	totalMinutes := int(diff.Minutes())
	days := totalMinutes / (24 * 60)
	hours := (totalMinutes % (24 * 60)) / 60
	minutes := totalMinutes % 60

	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dd", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if minutes > 0 {
		parts = append(parts, fmt.Sprintf("%dm", minutes))
	}
	if len(parts) == 0 {
		return "<1m"
	}
	return strings.Join(parts, " ")
}

func makeMetric(fraction *float64, resetTime string) *QuotaMetric {
	if fraction == nil {
		return nil
	}
	val := *fraction
	if val < 0 {
		val = 0
	}
	if val > 1 {
		val = 1
	}
	resetTime = strings.TrimSpace(resetTime)
	friendly := formatResetFriendly(resetTime)
	// Upstream retrieveUserQuotaSummary omits resetTime for full (100%) rolling
	// windows when no active countdown has started (e.g. ULTRA 3p-5h replenished
	// to 100% while 3p-weekly is partially used). Treat full + empty resetTime
	// as ready rather than unknown.
	if resetTime == "" && val >= 1.0 {
		friendly = "已就绪"
	}
	return &QuotaMetric{
		RemainingFraction: val,
		RemainingPercent:  float64(int(val*1000+0.5)) / 10.0,
		ResetTime:         resetTime,
		ResetFriendly:     friendly,
	}
}

func placeholderReadyMetric() *QuotaMetric {
	return &QuotaMetric{
		RemainingFraction: 1.0,
		RemainingPercent:  100,
		ResetFriendly:     "就绪",
		IsPlaceholder:     true,
	}
}

// quotaMetricHasUnrefreshedExpiredReset reports whether a non-placeholder metric has a
// remaining fraction below 100% whose reset_time has already passed and whose snapshot
// was captured before that reset_time (or without a timestamp).
func quotaMetricHasUnrefreshedExpiredReset(m *QuotaMetric, snapshotUpdatedAt, now time.Time) bool {
	if m == nil || m.IsPlaceholder || m.RemainingFraction >= 1.0 {
		return false
	}
	resetAt, ok := parseQuotaResetTime(m.ResetTime)
	if !ok || now.Before(resetAt) {
		return false
	}
	if !snapshotUpdatedAt.IsZero() && !snapshotUpdatedAt.Before(resetAt) {
		return false
	}
	return true
}

// reconcileExpiredBackupMetric mirrors agy-powertools' local expiry replenishment for
// inactive Cockpit backup accounts: when a cached bucket snapshot was captured before its
// reset_time and that reset_time has already passed, the rolling window has replenished to
// 100% ready instead of showing stale pre-reset percentages alongside "Ready".
func reconcileExpiredBackupMetric(m *QuotaMetric, snapshotUpdatedAt, now time.Time) *QuotaMetric {
	if !quotaMetricHasUnrefreshedExpiredReset(m, snapshotUpdatedAt, now) {
		return m
	}
	full := 1.0
	return makeMetric(&full, "")
}

func snapshotHasUnrefreshedExpiredReset(snap parsedQuotaSnapshot, now time.Time) bool {
	for _, m := range []*QuotaMetric{snap.gemini5h, snap.geminiWeekly, snap.claude5h, snap.claudeWeekly, snap.gemini4Argon} {
		if quotaMetricHasUnrefreshedExpiredReset(m, snap.updatedAt, now) {
			return true
		}
	}
	return false
}

type quotaCacheEntry struct {
	data      *CockpitQuotaResponse
	epoch     uint64
	expiresAt time.Time
}

type storedAccountMeta struct {
	quota       *storedAccountQuota
	disabled    bool
	needsReauth bool
}

func (m storedAccountMeta) isForbidden() bool {
	return m.quota != nil && m.quota.IsForbidden
}

// isUnswitchableBackup reports whether a non-current Cockpit Tools account is
// pending OAuth / missing its refresh token, disabled, or marked forbidden.
// Such accounts cannot be switched into or queried for quota and must not be
// synthesized into fake "100% Ready" backup slots.
func (m storedAccountMeta) isUnswitchableBackup() bool {
	return m.needsReauth || m.disabled || m.isForbidden()
}

type decryptedQuotaCacheEntry struct {
	modTime     int64
	size        int64
	quota       *storedAccountQuota
	disabled    bool
	needsReauth bool
}

type rawQuotaFileCacheEntry struct {
	modTime int64
	size    int64
	payload cachePayload
}

var (
	accountEpoch        atomic.Uint64
	quotaCacheGen       atomic.Uint64
	quotaCacheMu        sync.RWMutex
	quotaCacheByEmail   = make(map[string]*quotaCacheEntry)
	decryptedQuotaCache = make(map[string]decryptedQuotaCacheEntry)
	rawQuotaFileCache   = make(map[string]rawQuotaFileCacheEntry)
	quotaCacheTTL       = 3 * time.Second
)

func initialAccountEpoch(now time.Time) uint64 {
	ms := now.UnixMilli()
	if ms < 1 {
		return 1
	}
	return uint64(ms)
}

func init() {
	// Seed accountEpoch from current Unix milliseconds (safe within JS Number.MAX_SAFE_INTEGER)
	// so every gateway restart starts strictly ahead of prior process lifetimes and never causes
	// long-lived clients to reject fresh snapshots as older out-of-order epochs.
	accountEpoch.Store(initialAccountEpoch(time.Now()))
	quotaCacheGen.Store(1)
}

// CurrentAccountEpoch returns the current monotonic account generation counter.
func CurrentAccountEpoch() uint64 {
	if v := accountEpoch.Load(); v > 0 {
		return v
	}
	return 1
}

// QuotaCacheGeneration returns a monotonic generation counter incremented whenever
// InvalidateQuotaCache or BumpAccountEpoch is called so external callers (such as
// gateway live-quota TTL caches) stay strictly coherent with cache invalidation.
func QuotaCacheGeneration() uint64 {
	if v := quotaCacheGen.Load(); v > 0 {
		return v
	}
	return 1
}

// resetBackupRefreshCooldown clears the in-memory lazy backup refresh timestamp so a
// newly inactive account (just switched away from) is not blocked by a pre-switch cooldown.
func resetBackupRefreshCooldown() {
	refreshMutex.Lock()
	lastBackupRefreshAt = time.Time{}
	refreshMutex.Unlock()
}

// BumpAccountEpoch increments the monotonic account generation counter so any in-flight
// quota reads from the previous account cannot write stale snapshots into quotaCacheByEmail,
// and resets lazy backup refresh cooldown for the newly inactive outgoing account.
func BumpAccountEpoch() uint64 {
	quotaCacheGen.Add(1)
	next := accountEpoch.Add(1)
	resetBackupRefreshCooldown()
	return next
}

// writeQuotaCacheIfEpoch stores resp into quotaCacheByEmail ONLY if the active AccountEpoch
// still matches startEpoch, preventing concurrent pre-switch reads from poisoning the new epoch.
func writeQuotaCacheIfEpoch(emailKey string, startEpoch uint64, resp *CockpitQuotaResponse, ttl time.Duration) bool {
	if resp == nil {
		return false
	}
	quotaCacheMu.Lock()
	defer quotaCacheMu.Unlock()
	if CurrentAccountEpoch() != startEpoch {
		return false
	}
	if len(quotaCacheByEmail) > 16 {
		quotaCacheByEmail = make(map[string]*quotaCacheEntry)
	}
	quotaCacheByEmail[emailKey] = &quotaCacheEntry{
		data:      resp,
		epoch:     startEpoch,
		expiresAt: time.Now().Add(ttl),
	}
	return true
}

// InvalidateQuotaCache clears the memory cache of quota information.
func InvalidateQuotaCache() {
	quotaCacheGen.Add(1)
	quotaCacheMu.Lock()
	quotaCacheByEmail = make(map[string]*quotaCacheEntry)
	decryptedQuotaCache = make(map[string]decryptedQuotaCacheEntry)
	rawQuotaFileCache = make(map[string]rawQuotaFileCacheEntry)
	quotaCacheMu.Unlock()
	invalidateCockpitConfigCache()
	invalidateModernAccountIndexCache()
	invalidatePowerToolsStoreCache()
	invalidateStorageKeyCache()
}

func loadCachedQuotaPayloadFile(cachePath string) (cachePayload, bool) {
	fi, err := os.Stat(cachePath)
	if err != nil || fi.IsDir() {
		return cachePayload{}, false
	}
	mtime := fi.ModTime().UnixNano()
	sz := fi.Size()

	quotaCacheMu.RLock()
	if cached, ok := rawQuotaFileCache[cachePath]; ok && cached.modTime == mtime && cached.size == sz {
		cp := cached.payload
		quotaCacheMu.RUnlock()
		return cp, true
	}
	quotaCacheMu.RUnlock()

	cBytes, err := os.ReadFile(cachePath)
	if err != nil {
		return cachePayload{}, false
	}
	var cp cachePayload
	if err := json.Unmarshal(cBytes, &cp); err != nil {
		return cachePayload{}, false
	}

	quotaCacheMu.Lock()
	if len(rawQuotaFileCache) > 64 {
		rawQuotaFileCache = make(map[string]rawQuotaFileCacheEntry)
	}
	rawQuotaFileCache[cachePath] = rawQuotaFileCacheEntry{
		modTime: mtime,
		size:    sz,
		payload: cp,
	}
	quotaCacheMu.Unlock()
	return cp, true
}

func getCachedStoredAccountMeta(dataDir, accountID string) (storedAccountMeta, bool) {
	if !isSafeAccountFileID(accountID) {
		return storedAccountMeta{}, false
	}
	accountFilePath := filepath.Join(dataDir, "accounts", accountID+".json")
	fi, err := os.Stat(accountFilePath)
	if err != nil || fi.IsDir() {
		return storedAccountMeta{}, false
	}
	mtime := fi.ModTime().UnixNano()
	sz := fi.Size()

	quotaCacheMu.RLock()
	if cached, ok := decryptedQuotaCache[accountFilePath]; ok && cached.modTime == mtime && cached.size == sz {
		quotaCacheMu.RUnlock()
		return storedAccountMeta{
			quota:       cached.quota,
			disabled:    cached.disabled,
			needsReauth: cached.needsReauth,
		}, true
	}
	quotaCacheMu.RUnlock()

	detail, dErr := DecryptAccountByExactID(accountID)
	if dErr != nil || detail == nil {
		return storedAccountMeta{}, false
	}
	sq := extractStoredAccountQuota(detail.Quota)
	needsReauth := detail.NeedsReauth()

	quotaCacheMu.Lock()
	if len(decryptedQuotaCache) > 64 {
		decryptedQuotaCache = make(map[string]decryptedQuotaCacheEntry)
	}
	decryptedQuotaCache[accountFilePath] = decryptedQuotaCacheEntry{
		modTime:     mtime,
		size:        sz,
		quota:       sq,
		disabled:    detail.Disabled,
		needsReauth: needsReauth,
	}
	quotaCacheMu.Unlock()
	return storedAccountMeta{
		quota:       sq,
		disabled:    detail.Disabled,
		needsReauth: needsReauth,
	}, true
}

// GetQuotas reads the active multi-account backend's local storage and cache to construct
// the full quota snapshot. Uses a short TTL in-memory cache to prevent disk I/O storms from
// high-frequency UI polling. An optional activeEmail (e.g. from live Language Server) can be
// passed to prioritize the true runtime account.
func GetQuotas(activeEmails ...string) (*CockpitQuotaResponse, error) {
	if IsAccountBackendDisabled() {
		return nil, ErrAccountBackendDisabled
	}
	if ConfiguredAccountBackendMode() == AccountBackendModePowerTools || ActiveAccountBackendKind() == BackendPowerTools {
		return getPowerToolsQuotas(activeEmails...)
	}
	return getCockpitQuotas(activeEmails...)
}

func getCockpitQuotas(activeEmails ...string) (*CockpitQuotaResponse, error) {
	emailKey := ""
	if len(activeEmails) > 0 {
		emailKey = strings.ToLower(strings.TrimSpace(activeEmails[0]))
	}

	startEpoch := CurrentAccountEpoch()
	quotaCacheMu.RLock()
	if entry := quotaCacheByEmail[emailKey]; entry != nil && entry.epoch == startEpoch && time.Now().Before(entry.expiresAt) {
		cached := entry.data
		quotaCacheMu.RUnlock()
		return cached, nil
	}
	quotaCacheMu.RUnlock()

	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get cockpit data dir: %w", err)
	}

	// The index lives in accounts.json on Cockpit Tools <= v1.3 and in
	// antigravity_accounts.sqlite on v1.4+. LoadAccountIndex hides the difference;
	// an absent index yields an empty account list rather than an error.
	idx, err := LoadAccountIndex(dataDir)
	if err != nil {
		return nil, err
	}
	if len(idx.Accounts) == 0 {
		emptyResp := &CockpitQuotaResponse{
			Accounts:     []AccountQuota{},
			UpdatedAt:    time.Now().UnixMilli(),
			AccountEpoch: startEpoch,
		}
		writeQuotaCacheIfEpoch(emailKey, startEpoch, emptyResp, 30*time.Second)
		return emptyResp, nil
	}

	resolvedCurrentID := ""

	// 1. Live Language Server email — this is the account Antigravity is actually
	// running as. Cockpit's current_account_id can be updated even when token
	// injection fails to change the runtime identity.
	if len(activeEmails) > 0 && strings.TrimSpace(activeEmails[0]) != "" {
		targetEmail := strings.ToLower(strings.TrimSpace(activeEmails[0]))
		for _, acc := range idx.Accounts {
			if strings.ToLower(strings.TrimSpace(acc.Email)) == targetEmail {
				resolvedCurrentID = acc.ID
				break
			}
		}
	}

	// 2. Cockpit accounts.json current_account_id (intended account, if live
	// identity is unavailable)
	if resolvedCurrentID == "" && strings.TrimSpace(idx.CurrentAccountID) != "" {
		for _, acc := range idx.Accounts {
			if acc.ID == strings.TrimSpace(idx.CurrentAccountID) {
				resolvedCurrentID = acc.ID
				break
			}
		}
	}

	// 3. Cockpit Legacy Desktop bound account (Priority 3 fallback)
	if resolvedCurrentID == "" {
		legacyInstFile := filepath.Join(dataDir, "antigravity_legacy_instances.json")
		if lBytes, err := os.ReadFile(legacyInstFile); err == nil {
			var leg struct {
				DefaultSettings struct {
					BindAccountId string `json:"bindAccountId"`
				} `json:"defaultSettings"`
			}
			if err := json.Unmarshal(lBytes, &leg); err == nil && leg.DefaultSettings.BindAccountId != "" {
				for _, acc := range idx.Accounts {
					if acc.ID == leg.DefaultSettings.BindAccountId {
						resolvedCurrentID = acc.ID
						break
					}
				}
			}
		}
	}

	cacheDir := filepath.Join(dataDir, "cache", "quota_api_v1_desktop", "authorized")
	now := cockpitNowFunc()
	var accountsList []AccountQuota
	var currentAcc *AccountQuota
	maxUpdatedAt := int64(0)

	for _, acc := range idx.Accounts {
		emailNorm := strings.ToLower(strings.TrimSpace(acc.Email))
		h := sha256.Sum256([]byte(emailNorm))
		hashHex := hex.EncodeToString(h[:])
		cachePath := filepath.Join(cacheDir, hashHex+".json")

		item := AccountQuota{
			ID:        acc.ID,
			Email:     acc.Email,
			Name:      acc.Name,
			IsCurrent: acc.ID == resolvedCurrentID,
		}

		// 1. Read both Cockpit Tools' encrypted account storage (~/.cockpit_tools/accounts/<id>.json,
		// authoritative on Cockpit Tools v1.5+ / agy CLI) and legacy desktop cache
		// (~/.cockpit_tools/cache/quota_api_v1_desktop/authorized/<sha256(email)>.json).
		meta, hasMeta := getCachedStoredAccountMeta(dataDir, acc.ID)
		// Exclude pending-OAuth, credential-less, disabled, or forbidden backup cards
		// (matching Power Tools' isSwitchableBackup filter) so mobile/web UI never
		// synthesizes fake "100% Ready" placeholders for unswitchable accounts.
		if !item.IsCurrent && hasMeta && meta.isUnswitchableBackup() {
			continue
		}
		sq := meta.quota
		if tier := storedQuotaSubscriptionTier(sq); tier != "" {
			item.SubscriptionTier = tier
		}
		cp, hasCache := loadCachedQuotaPayloadFile(cachePath)
		if hasCache && item.SubscriptionTier == "" && cp.Payload.SubscriptionTier != "" {
			item.SubscriptionTier = normalizeSubscriptionTier(cp.Payload.SubscriptionTier)
		}

		isFree := item.SubscriptionTier == "FREE"
		storedSnap := parseStoredQuotaSnapshot(sq, isFree)
		var cacheSnap parsedQuotaSnapshot
		if hasCache {
			cacheSnap = parseCachePayloadSnapshot(cp, isFree)
		}

		// Pick the fresher source as primary:
		// - Cockpit Tools v1.5+ (including agy CLI) writes fresh quota exclusively to accounts/<id>.json
		//   and leaves cache/quota_api_v1_desktop/authorized/ empty or frozen.
		// - Older Cockpit Tools / extension / direct fetcher may update the desktop cache with higher
		//   floating-point precision and banked_resets; prefer it whenever cache is >= accounts/<id>.json.
		useStoredPrimary := false
		switch {
		case !hasCache || !cacheSnap.hasAnyQuotaData:
			useStoredPrimary = storedSnap.hasAnyQuotaData
		case !storedSnap.hasAnyQuotaData:
			useStoredPrimary = false
		case !storedSnap.updatedAt.IsZero() && (cacheSnap.updatedAt.IsZero() || storedSnap.updatedAt.After(cacheSnap.updatedAt)):
			useStoredPrimary = true
		}

		if useStoredPrimary {
			item.UpdatedAt = storedSnap.updatedAtMs
			item.Gemini5h = storedSnap.gemini5h
			item.GeminiWeekly = storedSnap.geminiWeekly
			item.Claude5h = storedSnap.claude5h
			item.ClaudeWeekly = storedSnap.claudeWeekly
			item.Gemini4Argon = storedSnap.gemini4Argon
		} else if hasCache {
			item.UpdatedAt = cacheSnap.updatedAtMs
			item.Gemini5h = cacheSnap.gemini5h
			item.GeminiWeekly = cacheSnap.geminiWeekly
			item.Claude5h = cacheSnap.claude5h
			item.ClaudeWeekly = cacheSnap.claudeWeekly
			item.Gemini4Argon = cacheSnap.gemini4Argon
			item.BankedResets = cacheSnap.bankedResets

			// Fill missing base buckets from accounts/<id>.json when stored quota is not older than cache.
			if storedSnap.hasAnyQuotaData && (storedSnap.updatedAt.IsZero() || !storedSnap.updatedAt.Before(cacheSnap.updatedAt)) {
				if !isFree {
					if item.Gemini5h == nil {
						item.Gemini5h = storedSnap.gemini5h
					}
					if item.Claude5h == nil {
						item.Claude5h = storedSnap.claude5h
					}
				}
				if item.GeminiWeekly == nil {
					item.GeminiWeekly = storedSnap.geminiWeekly
				}
				if item.ClaudeWeekly == nil {
					item.ClaudeWeekly = storedSnap.claudeWeekly
				}
			}
			// Fallback Argon from sq only when desktop cache didn't already supply model quotas or confirm merge.
			if !cacheSnap.argonMergedInGeminiGroup && !cacheSnap.hasModels && item.Gemini4Argon == nil && storedSnap.gemini4Argon != nil {
				if !isQuotaMetricMirrored(storedSnap.gemini4Argon, item.Gemini5h) && !isQuotaMetricMirrored(storedSnap.gemini4Argon, item.GeminiWeekly) {
					item.Gemini4Argon = storedSnap.gemini4Argon
				}
			}
		} else if storedSnap.updatedAtMs > 0 {
			item.UpdatedAt = storedSnap.updatedAtMs
		}

		if item.UpdatedAt > maxUpdatedAt {
			maxUpdatedAt = item.UpdatedAt
		}

		// Reconcile expired rolling reset windows on inactive backup accounts locally
		// (matching Power Tools' refreshLocalQuotas behavior) so stale disk snapshots do not
		// display outdated pre-reset percentages alongside "Ready" when Cockpit is offline or
		// within cooldown.
		if !item.IsCurrent {
			snapTime := parseCacheUpdatedAt(item.UpdatedAt)
			item.Gemini5h = reconcileExpiredBackupMetric(item.Gemini5h, snapTime, now)
			item.GeminiWeekly = reconcileExpiredBackupMetric(item.GeminiWeekly, snapTime, now)
			item.Claude5h = reconcileExpiredBackupMetric(item.Claude5h, snapTime, now)
			item.ClaudeWeekly = reconcileExpiredBackupMetric(item.ClaudeWeekly, snapTime, now)
			item.Gemini4Argon = reconcileExpiredBackupMetric(item.Gemini4Argon, snapTime, now)
		}

		// Ensure fallback defaults for base buckets so UI doesn't crash if an account is brand new or unprobed.
		// Free accounts only have a Gemini weekly quota (no 5h window and no Claude quota), so never
		// synthesize a fake 100% Ready placeholder for a missing Free ClaudeWeekly bucket.
		if item.SubscriptionTier == "FREE" {
			item.Claude5h = nil
			item.Gemini5h = nil
			if item.GeminiWeekly == nil {
				item.GeminiWeekly = placeholderReadyMetric()
			}
		} else {
			if item.Gemini5h == nil {
				item.Gemini5h = placeholderReadyMetric()
			}
			if item.Claude5h == nil {
				item.Claude5h = placeholderReadyMetric()
			}
			if item.GeminiWeekly == nil {
				item.GeminiWeekly = placeholderReadyMetric()
			}
			if item.ClaudeWeekly == nil {
				item.ClaudeWeekly = placeholderReadyMetric()
			}
		}

		if item.IsCurrent {
			currentAcc = &item
		}
		accountsList = append(accountsList, item)
	}

	// Sort accounts so current active account is ALWAYS at the very top,
	// and backup accounts prioritize ULTRA first and FREE last while
	// preserving their original relative order within each tier group.
	ordered := make([]AccountQuota, 0, len(accountsList))
	if currentAcc != nil {
		ordered = append(ordered, *currentAcc)
	}
	backups := make([]AccountQuota, 0, len(accountsList))
	for _, a := range accountsList {
		if currentAcc != nil && a.ID == currentAcc.ID {
			continue
		}
		backups = append(backups, a)
	}
	sort.SliceStable(backups, func(i, j int) bool {
		return accountTierSortRank(backups[i]) < accountTierSortRank(backups[j])
	})
	ordered = append(ordered, backups...)

	if maxUpdatedAt == 0 {
		maxUpdatedAt = time.Now().UnixMilli()
	}

	resp := &CockpitQuotaResponse{
		CurrentAccount: currentAcc,
		Accounts:       ordered,
		UpdatedAt:      maxUpdatedAt,
		AccountEpoch:   startEpoch,
	}

	writeQuotaCacheIfEpoch(emailKey, startEpoch, resp, quotaCacheTTL)

	return resp, nil
}

func resolveCurrentAccountIDForRefresh(dataDir string, idx *cockpitAccountIndex, activeEmail string) string {
	if idx == nil {
		return ""
	}
	if targetEmail := strings.ToLower(strings.TrimSpace(activeEmail)); targetEmail != "" {
		for _, acc := range idx.Accounts {
			if strings.ToLower(strings.TrimSpace(acc.Email)) == targetEmail {
				return acc.ID
			}
		}
	}
	if curID := strings.TrimSpace(idx.CurrentAccountID); curID != "" {
		for _, acc := range idx.Accounts {
			if acc.ID == curID {
				return acc.ID
			}
		}
	}
	legacyInstFile := filepath.Join(dataDir, "antigravity_legacy_instances.json")
	if lBytes, err := os.ReadFile(legacyInstFile); err == nil {
		var leg struct {
			DefaultSettings struct {
				BindAccountId string `json:"bindAccountId"`
			} `json:"defaultSettings"`
		}
		if err := json.Unmarshal(lBytes, &leg); err == nil && leg.DefaultSettings.BindAccountId != "" {
			for _, acc := range idx.Accounts {
				if acc.ID == leg.DefaultSettings.BindAccountId {
					return acc.ID
				}
			}
		}
	}
	return ""
}

func parseCacheUpdatedAt(ts int64) time.Time {
	if ts <= 0 {
		return time.Time{}
	}
	// Tolerate both unix milliseconds (current) and legacy unix seconds.
	if ts < 1_000_000_000_000 {
		return time.Unix(ts, 0)
	}
	return time.UnixMilli(ts)
}

// selectBackupAccountsForRefresh returns eligible backup account IDs (excluding the active
// account read via local LS, disabled accounts, and forbidden accounts) along with the oldest
// effective cache timestamp among those backup accounts (zero if any backup is unprobed, marked
// stale, or has an un-refreshed expired reset window so a single fresh backup cannot starve
// older ones during lazy refresh).
func selectBackupAccountsForRefresh(activeEmail string) ([]string, time.Time, error) {
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return nil, time.Time{}, err
	}
	idx, err := LoadAccountIndex(dataDir)
	if err != nil {
		return nil, time.Time{}, err
	}
	if len(idx.Accounts) == 0 {
		return nil, time.Time{}, nil
	}

	resolvedCurrentID := resolveCurrentAccountIDForRefresh(dataDir, idx, activeEmail)
	activeEmailNorm := strings.ToLower(strings.TrimSpace(activeEmail))
	cacheDir := filepath.Join(dataDir, "cache", "quota_api_v1_desktop", "authorized")
	now := cockpitNowFunc()

	var backupIDs []string
	var oldestCacheAt time.Time
	anyStaleOrUnprobed := false

	for _, acc := range idx.Accounts {
		emailNorm := strings.ToLower(strings.TrimSpace(acc.Email))
		if (resolvedCurrentID != "" && acc.ID == resolvedCurrentID) ||
			(activeEmailNorm != "" && emailNorm == activeEmailNorm) {
			continue
		}

		// Skip pending-OAuth, credential-less, disabled, or forbidden backup accounts
		// when detail file is readable so we neither send doomed WS refresh requests
		// nor zero out oldestCacheAt (bypassing lazy refresh cooldown).
		var (
			sq        *storedAccountQuota
			hasStored bool
		)
		if meta, ok := getCachedStoredAccountMeta(dataDir, acc.ID); ok {
			if meta.isUnswitchableBackup() {
				continue
			}
			sq = meta.quota
			hasStored = meta.quota != nil
		}

		backupIDs = append(backupIDs, acc.ID)

		if anyStaleOrUnprobed {
			continue
		}
		if hasStored && sq.QuotaDataStale {
			anyStaleOrUnprobed = true
			continue
		}

		tier := storedQuotaSubscriptionTier(sq)
		var (
			cp       cachePayload
			hasCache bool
		)
		if emailNorm != "" {
			h := sha256.Sum256([]byte(emailNorm))
			cachePath := filepath.Join(cacheDir, hex.EncodeToString(h[:])+".json")
			cp, hasCache = loadCachedQuotaPayloadFile(cachePath)
			if hasCache && tier == "" && cp.Payload.SubscriptionTier != "" {
				tier = normalizeSubscriptionTier(cp.Payload.SubscriptionTier)
			}
		}
		isFree := tier == "FREE"
		var storedSnap parsedQuotaSnapshot
		if hasStored {
			storedSnap = parseStoredQuotaSnapshot(sq, isFree)
		}
		var cacheSnap parsedQuotaSnapshot
		if hasCache {
			cacheSnap = parseCachePayloadSnapshot(cp, isFree)
		}

		useStoredPrimary := false
		switch {
		case !hasCache || !cacheSnap.hasAnyQuotaData:
			useStoredPrimary = storedSnap.hasAnyQuotaData
		case !storedSnap.hasAnyQuotaData:
			useStoredPrimary = false
		case !storedSnap.updatedAt.IsZero() && (cacheSnap.updatedAt.IsZero() || storedSnap.updatedAt.After(cacheSnap.updatedAt)):
			useStoredPrimary = true
		}

		var primarySnap parsedQuotaSnapshot
		if useStoredPrimary {
			primarySnap = storedSnap
		} else if hasCache && cacheSnap.hasAnyQuotaData {
			primarySnap = cacheSnap
		} else {
			primarySnap = storedSnap
		}

		if primarySnap.updatedAt.IsZero() || snapshotHasUnrefreshedExpiredReset(primarySnap, now) {
			anyStaleOrUnprobed = true
			continue
		}
		if oldestCacheAt.IsZero() || primarySnap.updatedAt.Before(oldestCacheAt) {
			oldestCacheAt = primarySnap.updatedAt
		}
	}

	if anyStaleOrUnprobed {
		return backupIDs, time.Time{}, nil
	}
	return backupIDs, oldestCacheAt, nil
}

func runCockpitBackupRefresh(backupIDs []string) (string, error) {
	// 1. Preferred path: Cockpit Tools >= v1.5 local WebSocket automation protocol.
	// Refreshes only eligible backup accounts serially, works even when Cockpit's
	// auto_refresh_minutes is set to -1 (disabled), and never triggers other platforms.
	refreshed, supported, wsErr := refreshBackupAccountsViaWS(backupIDs)
	if supported {
		if refreshed > 0 || wsErr == nil {
			InvalidateQuotaCache()
			slog.Info("[Cockpit] Backup accounts refreshed via Cockpit Tools WS automation", "count", refreshed, "total_backups", len(backupIDs))
			return RefreshStatusRefreshed, nil
		}
		slog.Warn("[Cockpit] WS automation backup refresh failed", "err", wsErr)
		return RefreshStatusCockpitOffline, wsErr
	}

	// 2. Legacy fallback: Cockpit Tools < v1.5 without automation_version uses local HTTP /report
	// only when Cockpit Tools is already running and verified by tokenless ResolveActiveReportPort.
	cfg, cfgErr := getCockpitConfig()
	if cfgErr == nil && cfg != nil && cfg.ReportEnabled {
		token := strings.TrimSpace(cfg.ReportToken)
		if token != "" && token != "change-this-token" {
			if reportPort, rErr := ResolveActiveReportPort(token, cfg.ReportPort); rErr == nil && reportPort > 0 {
				if qErr := QueryReport(reportPort, token); qErr == nil {
					InvalidateQuotaCache()
					slog.Info("[Cockpit] Backup accounts refreshed via legacy Cockpit Tools HTTP /report", "port", reportPort)
					return RefreshStatusRefreshed, nil
				} else {
					slog.Warn("[Cockpit] Legacy Cockpit Tools HTTP /report failed", "port", reportPort, "err", qErr)
					return RefreshStatusCockpitOffline, qErr
				}
			}
		}
	}

	// 3. Cockpit Tools is not running/reachable: never fall back to direct Google API calls
	// from mgy (avoids stale UA / high-concurrency risk) and never force-launch Cockpit GUI.
	if wsErr != nil {
		slog.Info("[Cockpit] Cockpit Tools offline; skipping backup refresh and serving cached backup quotas", "err", wsErr)
	} else {
		slog.Info("[Cockpit] Cockpit Tools offline or legacy report disabled; skipping backup refresh")
	}
	return RefreshStatusCockpitOffline, nil
}

func joinInFlightRefreshLocked(curEpoch uint64, activeEmail string) (chan struct{}, bool) {
	if !isRefreshing {
		return nil, false
	}
	if !refreshFollowUpNeeded {
		if curEpoch <= refreshEpoch {
			return refreshDone, true
		}
		// An account switch bumped the epoch while a pre-switch backup refresh (which excluded
		// the outgoing account) was still in flight. Coalesce a follow-up pass for the new epoch
		// so the newly inactive outgoing account is refreshed as soon as the in-flight pass exits.
		refreshFollowUpNeeded = true
		refreshFollowUpEpoch = curEpoch
		refreshFollowUpEmail = activeEmail
		if refreshFollowUpDone == nil {
			refreshFollowUpDone = make(chan struct{})
		}
		return refreshFollowUpDone, true
	}
	// A follow-up pass is already queued: enforce monotonic epochs so a delayed pre-switch
	// caller can never downgrade refreshFollowUpEpoch or clobber refreshFollowUpEmail.
	if curEpoch <= refreshEpoch && refreshDone != nil {
		return refreshDone, true
	}
	if curEpoch < refreshFollowUpEpoch {
		return refreshFollowUpDone, true
	}
	if curEpoch == refreshFollowUpEpoch {
		if refreshFollowUpEmail == "" && activeEmail != "" {
			refreshFollowUpEmail = activeEmail
		}
		return refreshFollowUpDone, true
	}
	refreshFollowUpEpoch = curEpoch
	refreshFollowUpEmail = activeEmail
	if refreshFollowUpDone == nil {
		refreshFollowUpDone = make(chan struct{})
	}
	return refreshFollowUpDone, true
}

func runCockpitBackupRefreshSafe(ids []string) string {
	status := RefreshStatusCockpitOffline
	defer func() {
		if r := recover(); r != nil {
			slog.Error("[Cockpit] Backup quota refresh panicked", "recover", r)
		}
	}()
	var rErr error
	status, rErr = runCockpitBackupRefresh(ids)
	_ = rErr
	return status
}

func runBackupRefreshWorker(ids []string, epoch uint64, done chan struct{}) {
	doneClosed := false
	defer func() {
		if r := recover(); r != nil {
			slog.Error("[Cockpit] Backup quota refresh worker panicked", "recover", r)
		}
		refreshMutex.Lock()
		if !doneClosed && done != nil {
			close(done)
			doneClosed = true
		}
		if refreshFollowUpDone != nil {
			close(refreshFollowUpDone)
			refreshFollowUpDone = nil
		}
		refreshFollowUpNeeded = false
		refreshFollowUpEpoch = 0
		refreshFollowUpEmail = ""
		isRefreshing = false
		refreshEpoch = 0
		refreshDone = nil
		refreshMutex.Unlock()
	}()

	var selErr error
	for {
		status := RefreshStatusCockpitOffline
		switch {
		case selErr != nil:
			status = RefreshStatusCockpitOffline
		case len(ids) == 0:
			status = RefreshStatusNoBackups
		default:
			status = runCockpitBackupRefreshSafe(ids)
		}

		refreshMutex.Lock()
		lastRefreshStatus = status
		if status == RefreshStatusRefreshed && CurrentAccountEpoch() == epoch {
			lastBackupRefreshAt = cockpitNowFunc()
		}
		close(done)
		doneClosed = true

		if !refreshFollowUpNeeded {
			isRefreshing = false
			refreshEpoch = 0
			if refreshDone == done {
				refreshDone = nil
			}
			refreshMutex.Unlock()
			return
		}

		nextEpoch := refreshFollowUpEpoch
		if nextEpoch == 0 {
			nextEpoch = CurrentAccountEpoch()
		}
		nextEmail := refreshFollowUpEmail
		nextDone := refreshFollowUpDone
		refreshFollowUpNeeded = false
		refreshFollowUpEpoch = 0
		refreshFollowUpEmail = ""
		refreshFollowUpDone = nil
		refreshDone = nextDone
		refreshEpoch = nextEpoch
		done = nextDone
		doneClosed = false
		refreshMutex.Unlock()

		ids, _, selErr = selectBackupAccountsForRefreshFn(nextEmail)
		epoch = nextEpoch
	}
}

func triggerBackupRefresh(mode RefreshMode, activeEmail string) (<-chan struct{}, RefreshOutcome) {
	// Fast-path short-circuit when a refresh is already in flight to avoid redundant account index
	// and encrypted detail reads on concurrent quota-sheet opens. If an account switch occurred
	// mid-flight (epoch changed), queue a follow-up pass so the outgoing account is not skipped.
	// Capture startEpoch BEFORE selecting backup accounts so backupIDs and refreshEpoch always
	// describe the same account generation even if a switch occurs during disk reads/decryption.
	startEpoch := CurrentAccountEpoch()
	refreshMutex.Lock()
	if ch, ok := joinInFlightRefreshLocked(startEpoch, activeEmail); ok {
		refreshMutex.Unlock()
		return ch, RefreshOutcome{Status: RefreshStatusInFlight}
	}
	refreshMutex.Unlock()

	backupIDs, oldestCacheAt, err := selectBackupAccountsForRefreshFn(activeEmail)
	if err != nil {
		return nil, RefreshOutcome{Status: RefreshStatusCockpitOffline, Err: err}
	}
	if len(backupIDs) == 0 {
		return nil, RefreshOutcome{Status: RefreshStatusNoBackups}
	}

	now := cockpitNowFunc()
	refreshMutex.Lock()
	if ch, ok := joinInFlightRefreshLocked(startEpoch, activeEmail); ok {
		refreshMutex.Unlock()
		return ch, RefreshOutcome{Status: RefreshStatusInFlight}
	}

	if mode == RefreshModeLazy {
		cooldown := GetLazyRefreshCooldown()
		if cooldown > 0 {
			lastTime := lastBackupRefreshAt
			if oldestCacheAt.After(lastTime) {
				lastTime = oldestCacheAt
			}
			if !lastTime.IsZero() {
				elapsed := now.Sub(lastTime)
				if elapsed >= 0 && elapsed < cooldown {
					remSec := int(math.Ceil((cooldown - elapsed).Seconds()))
					if remSec < 1 {
						remSec = 1
					}
					refreshMutex.Unlock()
					return nil, RefreshOutcome{
						Status:               RefreshStatusCooldown,
						CooldownRemainingSec: remSec,
					}
				}
			}
		}
	} else if manualRefreshDebounce > 0 && !lastBackupRefreshAt.IsZero() {
		elapsed := now.Sub(lastBackupRefreshAt)
		if elapsed >= 0 && elapsed < manualRefreshDebounce {
			refreshMutex.Unlock()
			return nil, RefreshOutcome{Status: RefreshStatusRefreshed}
		}
	}

	lastRefreshAttempt = now
	isRefreshing = true
	refreshEpoch = startEpoch
	done := make(chan struct{})
	refreshDone = done
	refreshMutex.Unlock()

	go runBackupRefreshWorker(append([]string(nil), backupIDs...), startEpoch, done)

	return done, RefreshOutcome{Status: RefreshStatusInFlight}
}

// TriggerRefresh triggers a backup quota refresh via Cockpit Tools (no direct Google fallback).
// Optional force parameter selects manual mode (true) vs lazy mode (false).
func TriggerRefresh(force ...bool) error {
	mode := RefreshModeLazy
	if len(force) > 0 && force[0] {
		mode = RefreshModeManual
	}
	_, outcome := triggerBackupRefresh(mode, "")
	return outcome.Err
}

func buildReportURL(port int, token string) string {
	q := url.Values{}
	if token != "" {
		q.Set("token", token)
	}
	q.Set("format", "yaml")
	return fmt.Sprintf("http://127.0.0.1:%d/report?%s", port, q.Encode())
}

func sanitizeReportError(err error, port int) error {
	if err == nil {
		return nil
	}
	var uErr *url.Error
	if errors.As(err, &uErr) {
		return fmt.Errorf("%s http://127.0.0.1:%d/report: %w", uErr.Op, port, uErr.Err)
	}
	return err
}

// cockpitLoopbackHTTPClient talks strictly to 127.0.0.1 without honoring HTTP_PROXY
// environment variables and without following redirects, preventing report_token leakage
// to external proxies or redirect targets.
var cockpitLoopbackHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy:               nil,
		MaxIdleConns:        8,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     30 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// QueryReport sends an HTTP GET request to the local Cockpit Tools report endpoint to trigger fresh quota collection.
func QueryReport(port int, token string) error {
	reqURL := buildReportURL(port, token)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return sanitizeReportError(err, port)
	}
	resp, err := cockpitLoopbackHTTPClient.Do(req)
	if err != nil {
		return sanitizeReportError(err, port)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusUnauthorized {
			return fmt.Errorf("%s", i18n.Cat("api.cockpit.http_401_unauthorized_invalid_or_misma"))
		}
		return fmt.Errorf("HTTP %d %s", resp.StatusCode, resp.Status)
	}

	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return nil
}

// RefreshBackupQuotas triggers a backup-account-only refresh via the active account backend
// according to mode ("lazy" respects the 10-minute cooldown; "manual" triggers immediately)
// and waits up to refreshWaitTimeout (10s) for completion before returning the latest snapshot.
func RefreshBackupQuotas(mode RefreshMode, activeEmails ...string) (*CockpitQuotaResponse, RefreshOutcome) {
	if config.StrictAntigravityDataDirEnabled() || IsAccountBackendDisabled() {
		return nil, RefreshOutcome{Status: RefreshStatusNoBackups}
	}
	if ConfiguredAccountBackendMode() == AccountBackendModePowerTools || ActiveAccountBackendKind() == BackendPowerTools {
		return defaultPowerToolsBackend.RefreshBackups(mode, activeEmails...)
	}
	return refreshCockpitBackupQuotas(mode, activeEmails...)
}

func refreshCockpitBackupQuotas(mode RefreshMode, activeEmails ...string) (*CockpitQuotaResponse, RefreshOutcome) {
	activeEmail := ""
	if len(activeEmails) > 0 {
		activeEmail = strings.TrimSpace(activeEmails[0])
	}
	if mode == RefreshModeManual {
		ResetAutoRefreshCooldown()
	}

	doneCh, outcome := triggerBackupRefresh(mode, activeEmail)
	if doneCh != nil {
		timer := time.NewTimer(refreshWaitTimeout)
		select {
		case <-doneCh:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			refreshMutex.Lock()
			if lastRefreshStatus != "" {
				outcome.Status = lastRefreshStatus
			} else {
				outcome.Status = RefreshStatusRefreshed
			}
			refreshMutex.Unlock()
		case <-timer.C:
			outcome.Status = RefreshStatusInFlight
		}
	}

	quotas, qErr := GetQuotas(activeEmails...)
	if qErr != nil && outcome.Err == nil {
		outcome.Err = qErr
	}
	return quotas, outcome
}

// RefreshQuotas triggers a manual backup refresh and awaits completion (bounded at 10 seconds).
func RefreshQuotas(activeEmails ...string) (*CockpitQuotaResponse, error) {
	quotas, outcome := RefreshBackupQuotas(RefreshModeManual, activeEmails...)
	return quotas, outcome.Err
}

// DetectAntigravityAppPath locates the installed Antigravity application path on the current system.
func DetectAntigravityAppPath() string {
	return inspector.DetectDesktopAppPath()
}

// detectAntigravityAppPathFn is a test seam for DetectAntigravityAppPath.
var detectAntigravityAppPathFn = DetectAntigravityAppPath

// restartCockpitAppFn is a test seam for RestartCockpitApp.
var restartCockpitAppFn = RestartCockpitApp

// EnsureCockpitAntigravityConfig checks and aligns ~/.cockpit_tools/config.json
// (or legacy ~/.antigravity_cockpit/config.json):
//  1. Sets antigravity_launch_on_switch to false so that Cockpit does not abort switch requests
//     with APP_PATH_NOT_FOUND when Antigravity is not currently running (gateway manages graceful quit & relaunch).
//  2. Sets antigravity_app_path to the detected local Antigravity installation if missing or invalid.
//  3. Ensures state.vscdb SQLite databases and Antigravity IDE paths exist.
//
// Note: Intentionally never writes inside third-party macOS .app bundles (e.g. legacy
// Contents/MacOS/Electron symlinks). Mutating Antigravity.app triggers repeated macOS
// App Management TCC prompts, invalidates the bundle's code signature, and is unnecessary
// because gateway manages relaunch via `open -a Antigravity` with antigravity_launch_on_switch=false.
func EnsureCockpitAntigravityConfig() error {
	_, err := ensureCockpitAntigravityConfigInternal()
	return err
}

func ensureCockpitAntigravityConfigInternal() (restarted bool, err error) {
	if config.StrictAntigravityDataDirEnabled() || IsAccountBackendDisabled() {
		return false, nil
	}
	if ConfiguredAccountBackendMode() == AccountBackendModePowerTools || ActiveAccountBackendKind() == BackendPowerTools {
		return false, nil
	}
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return false, err
	}
	configFile := filepath.Join(dataDir, "config.json")
	cfgBytes, err := os.ReadFile(configFile)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil // Cockpit not configured yet
		}
		return false, err
	}

	var rawMap map[string]any
	if err := json.Unmarshal(cfgBytes, &rawMap); err != nil {
		return false, fmt.Errorf("parse config.json: %w", err)
	}
	if rawMap == nil {
		rawMap = make(map[string]any)
	}

	changed := false

	// 1. Ensure antigravity_launch_on_switch is false
	if val, ok := rawMap["antigravity_launch_on_switch"].(bool); !ok || val {
		rawMap["antigravity_launch_on_switch"] = false
		changed = true
	}

	// 2. Detect and ensure antigravity_app_path
	detected := detectAntigravityAppPathFn()
	if detected != "" {
		currPath, _ := rawMap["antigravity_app_path"].(string)
		currPath = strings.TrimSpace(currPath)
		needUpdatePath := false
		if currPath == "" {
			needUpdatePath = true
		} else if _, statErr := os.Stat(currPath); statErr != nil {
			needUpdatePath = true
		}
		if needUpdatePath {
			rawMap["antigravity_app_path"] = detected
			changed = true
		}
	}

	// 3. Ensure state.vscdb SQLite databases and Antigravity IDE paths exist
	ensureAntigravityStateDBs()

	if !changed {
		return false, nil
	}

	updatedBytes, err := json.MarshalIndent(rawMap, "", "  ")
	if err != nil {
		return false, fmt.Errorf("marshal updated config: %w", err)
	}

	// Backup existing config with restricted owner-only permissions
	_ = securefile.WriteFileAtomic(configFile+".bak", cfgBytes)

	if err := securefile.WriteFileAtomic(configFile, append(updatedBytes, '\n')); err != nil {
		return false, fmt.Errorf("write config: %w", err)
	}
	invalidateCockpitConfigCache()

	slog.Info("[Cockpit] Auto-aligned config.json: antigravity_launch_on_switch=false", "antigravity_app_path", rawMap["antigravity_app_path"])

	// 4. If Cockpit Tools process is running, restart it so the in-memory config is reloaded
	if cockpitProcessChecker() {
		slog.Info("[Cockpit] Restarting Cockpit Tools to reload updated configuration into memory...")
		if rErr := restartCockpitAppFn(); rErr != nil {
			slog.Warn("[Cockpit] Warning: failed to restart Cockpit Tools", "err", rErr)
		} else {
			restarted = true
			InvalidatePortCache()
			time.Sleep(1 * time.Second)
		}
	}

	return restarted, nil
}
