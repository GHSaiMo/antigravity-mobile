package cockpit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/securefile"
)

const (
	// PowerToolsInstallHint is shown when MGY_ACCOUNT_BACKEND=powertools is configured
	// but no Power Tools accounts.json with saved accounts is detected.
	PowerToolsInstallHint = "当前已配置 MGY_ACCOUNT_BACKEND=powertools，但未检测到 Power Tools 多账号数据（~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json），请先在 Antigravity 桌面端的 Power Tools 中登录并保存账号"

	powerToolsAccountsFileName = "accounts.json"
	powerToolsReceiptFileName  = "relaunch-ack.json"
	powerToolsPendingSwitchTTL = 5 * time.Minute
	maxPowerToolsAccountsBytes = 8 << 20 // 8 MiB sanity cap (matches agy-powertools)
)

var (
	powerToolsAccountIDRE = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	powerToolsEmailRE     = regexp.MustCompile(`^[^\s@"\\]+@[^\s@"\\]+\.[^\s@"\\]+$`)
)

type powerToolsTier struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Multiplier  int    `json:"multiplier,omitempty"`
}

type powerToolsBucket struct {
	BucketID          string   `json:"bucketId"`
	Window            string   `json:"window"`
	RemainingFraction *float64 `json:"remainingFraction"`
	ResetTimeMs       *int64   `json:"resetTimeMs"`
}

type powerToolsQuotaGroup struct {
	DisplayName string             `json:"displayName"`
	Buckets     []powerToolsBucket `json:"buckets"`
}

type powerToolsPendingSwitch struct {
	TargetID      string `json:"targetId"`
	TargetEmail   string `json:"targetEmail"`
	AtMs          int64  `json:"atMs"`
	SwitchID      string `json:"switchId,omitempty"`
	ProfileDir    string `json:"profileDir,omitempty"`
	FromLsAddress string `json:"fromLsAddress,omitempty"`
	Manual        bool   `json:"manual,omitempty"`
}

type powerToolsAccount struct {
	ID                 string                 `json:"id"`
	Email              string                 `json:"email"`
	Name               string                 `json:"name"`
	Alias              string                 `json:"alias"`
	Source             string                 `json:"source,omitempty"`
	Tier               powerToolsTier         `json:"tier"`
	Groups             []powerToolsQuotaGroup `json:"groups"`
	Disabled           bool                   `json:"disabled"`
	HasCredential      *bool                  `json:"hasCredential,omitempty"`
	CredHash           string                 `json:"credHash"`
	RefreshHash        string                 `json:"refreshHash"`
	InvalidCredHash    string                 `json:"invalidCredHash"`
	InvalidRefreshHash string                 `json:"invalidRefreshHash"`
	Quarantined        bool                   `json:"quarantined"`
	OnboardingAccepted bool                   `json:"onboardingAccepted"`
	IsGcpTos           *bool                  `json:"isGcpTos"`
	SyncedAtMs         *int64                 `json:"syncedAtMs"`
	QuotaObservedAtMs  *int64                 `json:"quotaObservedAtMs"`
	LastUsedAtMs       *int64                 `json:"lastUsedAtMs"`
}

func (a powerToolsAccount) hasCredentialFlag() bool {
	return a.HasCredential == nil || *a.HasCredential
}

func (a powerToolsAccount) isSwitchableBackup() bool {
	return !a.Disabled && !a.Quarantined && a.hasCredentialFlag()
}

func (a powerToolsAccount) displayName() string {
	if alias := strings.TrimSpace(a.Alias); alias != "" {
		return alias
	}
	return strings.TrimSpace(a.Name)
}

func (a powerToolsAccount) normalizedTier() string {
	if t := normalizeSubscriptionTier(a.Tier.Name); t != "" {
		return t
	}
	if t := normalizeSubscriptionTier(a.Tier.ID); t != "" {
		return t
	}
	switch a.Tier.Multiplier {
	case 20:
		return "ULTRA"
	case 5:
		return "PRO"
	}
	return ""
}

func (a powerToolsAccount) observedAtMs() int64 {
	if a.QuotaObservedAtMs != nil && *a.QuotaObservedAtMs > 0 {
		return *a.QuotaObservedAtMs
	}
	if a.SyncedAtMs != nil && *a.SyncedAtMs > 0 {
		return *a.SyncedAtMs
	}
	if a.LastUsedAtMs != nil && *a.LastUsedAtMs > 0 {
		return *a.LastUsedAtMs
	}
	return 0
}

type powerToolsAccountsState struct {
	Version       int                      `json:"version"`
	ActiveID      string                   `json:"activeId"`
	PendingSwitch *powerToolsPendingSwitch `json:"pendingSwitch"`
	Accounts      []powerToolsAccount      `json:"accounts"`
}

type powerToolsStoreCacheEntry struct {
	path    string
	modTime int64
	size    int64
	state   *powerToolsAccountsState
}

var (
	powerToolsStoreCacheMu sync.RWMutex
	powerToolsStoreCache   powerToolsStoreCacheEntry
)

func invalidatePowerToolsStoreCache() {
	powerToolsStoreCacheMu.Lock()
	powerToolsStoreCache = powerToolsStoreCacheEntry{}
	powerToolsStoreCacheMu.Unlock()
}

// GetPowerToolsDataDir returns the local agy-powertools plugin_data directory.
// Resolution order:
//  1. AGY_POWERTOOLS_DATA_DIR environment override
//  2. ~/.gemini/antigravity/plugin_data/agy-powertools (official default in WhiteBr1ck/agy-powertools)
func GetPowerToolsDataDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("AGY_POWERTOOLS_DATA_DIR")); override != "" {
		return filepath.Clean(override), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".gemini", "antigravity", "plugin_data", "agy-powertools"), nil
}

func isPowerToolsValidAccountID(id string) bool {
	return powerToolsAccountIDRE.MatchString(strings.TrimSpace(id))
}

func isPowerToolsValidEmail(email string) bool {
	e := strings.TrimSpace(email)
	return len(e) > 0 && len(e) <= 254 && powerToolsEmailRE.MatchString(e)
}

func clonePowerToolsState(in *powerToolsAccountsState) *powerToolsAccountsState {
	if in == nil {
		return nil
	}
	out := *in
	if in.PendingSwitch != nil {
		p := *in.PendingSwitch
		out.PendingSwitch = &p
	}
	if len(in.Accounts) > 0 {
		out.Accounts = make([]powerToolsAccount, len(in.Accounts))
		for i, a := range in.Accounts {
			cp := a
			if a.HasCredential != nil {
				v := *a.HasCredential
				cp.HasCredential = &v
			}
			if a.IsGcpTos != nil {
				v := *a.IsGcpTos
				cp.IsGcpTos = &v
			}
			if a.SyncedAtMs != nil {
				v := *a.SyncedAtMs
				cp.SyncedAtMs = &v
			}
			if a.QuotaObservedAtMs != nil {
				v := *a.QuotaObservedAtMs
				cp.QuotaObservedAtMs = &v
			}
			if a.LastUsedAtMs != nil {
				v := *a.LastUsedAtMs
				cp.LastUsedAtMs = &v
			}
			if len(a.Groups) > 0 {
				cp.Groups = make([]powerToolsQuotaGroup, len(a.Groups))
				for gi, g := range a.Groups {
					gCopy := powerToolsQuotaGroup{DisplayName: g.DisplayName}
					if len(g.Buckets) > 0 {
						gCopy.Buckets = make([]powerToolsBucket, len(g.Buckets))
						for bi, b := range g.Buckets {
							bCopy := b
							if b.RemainingFraction != nil {
								f := *b.RemainingFraction
								bCopy.RemainingFraction = &f
							}
							if b.ResetTimeMs != nil {
								ms := *b.ResetTimeMs
								bCopy.ResetTimeMs = &ms
							}
							gCopy.Buckets[bi] = bCopy
						}
					}
					cp.Groups[gi] = gCopy
				}
			}
			out.Accounts[i] = cp
		}
	}
	return &out
}

func parsePowerToolsAccountsJSON(raw []byte) (*powerToolsAccountsState, error) {
	if len(raw) == 0 {
		return nil, errors.New("empty powertools accounts.json")
	}
	if len(raw) > maxPowerToolsAccountsBytes {
		return nil, fmt.Errorf("powertools accounts.json exceeds %d bytes", maxPowerToolsAccountsBytes)
	}
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(trimmed) {
		return nil, errors.New("powertools accounts.json is not valid UTF-8")
	}

	var parsed struct {
		Version       int                      `json:"version"`
		ActiveID      string                   `json:"activeId"`
		PendingSwitch *powerToolsPendingSwitch `json:"pendingSwitch"`
		Accounts      []powerToolsAccount      `json:"accounts"`
	}
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		return nil, fmt.Errorf("parse powertools accounts.json: %w", err)
	}
	if parsed.Accounts == nil {
		return nil, errors.New("powertools accounts.json missing accounts array")
	}

	seenIDs := make(map[string]struct{}, len(parsed.Accounts))
	seenEmails := make(map[string]struct{}, len(parsed.Accounts))
	validAccounts := make([]powerToolsAccount, 0, len(parsed.Accounts))
	for _, a := range parsed.Accounts {
		id := strings.TrimSpace(a.ID)
		email := strings.TrimSpace(a.Email)
		if a.Source == "preview" || strings.HasPrefix(id, "preview-") {
			continue
		}
		if !isPowerToolsValidAccountID(id) || !isPowerToolsValidEmail(email) {
			return nil, fmt.Errorf("invalid account id or email in powertools accounts.json")
		}
		idKey := strings.ToLower(id)
		emailKey := strings.ToLower(email)
		if _, dup := seenIDs[idKey]; dup {
			return nil, fmt.Errorf("duplicate account id in powertools accounts.json")
		}
		if _, dup := seenEmails[emailKey]; dup {
			return nil, fmt.Errorf("duplicate account email in powertools accounts.json")
		}
		seenIDs[idKey] = struct{}{}
		seenEmails[emailKey] = struct{}{}

		a.ID = id
		a.Email = email
		a.CredHash = strings.ToUpper(strings.TrimSpace(a.CredHash))
		a.RefreshHash = strings.ToLower(strings.TrimSpace(a.RefreshHash))
		a.InvalidCredHash = strings.ToUpper(strings.TrimSpace(a.InvalidCredHash))
		a.InvalidRefreshHash = strings.ToLower(strings.TrimSpace(a.InvalidRefreshHash))
		validAccounts = append(validAccounts, a)
	}

	activeID := strings.TrimSpace(parsed.ActiveID)
	activeValid := false
	for _, a := range validAccounts {
		if a.ID == activeID {
			activeValid = true
			break
		}
	}
	if !activeValid {
		activeID = ""
	}

	var pending *powerToolsPendingSwitch
	if parsed.PendingSwitch != nil &&
		strings.TrimSpace(parsed.PendingSwitch.TargetID) != "" &&
		strings.TrimSpace(parsed.PendingSwitch.TargetEmail) != "" &&
		parsed.PendingSwitch.AtMs > 0 {
		p := *parsed.PendingSwitch
		p.TargetID = strings.TrimSpace(p.TargetID)
		p.TargetEmail = strings.TrimSpace(p.TargetEmail)
		p.SwitchID = strings.TrimSpace(p.SwitchID)
		pending = &p
	}

	return &powerToolsAccountsState{
		Version:       parsed.Version,
		ActiveID:      activeID,
		PendingSwitch: pending,
		Accounts:      validAccounts,
	}, nil
}

// loadPowerToolsAccountsState reads and validates <dataDir>/accounts.json.
// Refuses symlinks and non-regular files (matching agy-powertools' lstat check).
func loadPowerToolsAccountsState(dataDir string) (*powerToolsAccountsState, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, os.ErrNotExist
	}
	accountsPath := filepath.Join(dataDir, powerToolsAccountsFileName)
	fi, err := os.Lstat(accountsPath)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("powertools accounts.json is not a regular file")
	}
	if fi.Size() > maxPowerToolsAccountsBytes {
		return nil, fmt.Errorf("powertools accounts.json exceeds %d bytes", maxPowerToolsAccountsBytes)
	}

	mtime := fi.ModTime().UnixNano()
	size := fi.Size()
	powerToolsStoreCacheMu.RLock()
	if powerToolsStoreCache.state != nil &&
		powerToolsStoreCache.path == accountsPath &&
		powerToolsStoreCache.modTime == mtime &&
		powerToolsStoreCache.size == size {
		cached := clonePowerToolsState(powerToolsStoreCache.state)
		powerToolsStoreCacheMu.RUnlock()
		return cached, nil
	}
	powerToolsStoreCacheMu.RUnlock()

	raw, err := os.ReadFile(accountsPath)
	if err != nil {
		return nil, err
	}
	state, err := parsePowerToolsAccountsJSON(raw)
	if err != nil {
		return nil, err
	}

	if int64(len(raw)) == size {
		powerToolsStoreCacheMu.Lock()
		powerToolsStoreCache = powerToolsStoreCacheEntry{
			path:    accountsPath,
			modTime: mtime,
			size:    size,
			state:   clonePowerToolsState(state),
		}
		powerToolsStoreCacheMu.Unlock()
	}
	return state, nil
}

// isPowerToolsInstalled reports whether agy-powertools has a readable, valid accounts.json
// containing at least one non-preview account.
func isPowerToolsInstalled() bool {
	dir, err := GetPowerToolsDataDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return false
	}
	state, err := loadPowerToolsAccountsState(dir)
	if err != nil || state == nil {
		return false
	}
	return len(state.Accounts) > 0
}

// hasLivePowerToolsPendingSwitch checks whether Power Tools Desktop currently holds an
// unfinished switch lock (mirroring agy-powertools' PENDING_SWITCH_TTL_MS + relaunch-ack.json).
func hasLivePowerToolsPendingSwitch(dataDir string, state *powerToolsAccountsState, nowMs int64) bool {
	if state == nil || state.PendingSwitch == nil {
		return false
	}
	pending := state.PendingSwitch
	if pending.AtMs <= 0 || nowMs-pending.AtMs >= powerToolsPendingSwitchTTL.Milliseconds() {
		return false
	}
	if pending.SwitchID == "" {
		return true
	}

	receiptPath := filepath.Join(dataDir, powerToolsReceiptFileName)
	fi, err := os.Lstat(receiptPath)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 64*1024 {
		return true
	}
	raw, err := os.ReadFile(receiptPath)
	if err != nil {
		return true
	}
	var receipt struct {
		SwitchID       string `json:"switchId"`
		FailedSwitchID string `json:"failedSwitchId"`
		OK             *bool  `json:"ok"`
	}
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}), &receipt) != nil {
		return true
	}
	if receipt.FailedSwitchID == pending.SwitchID {
		return false
	}
	if receipt.SwitchID == pending.SwitchID && receipt.OK != nil && !*receipt.OK {
		return false
	}
	return true
}

func inferPowerToolsGroupFamily(displayName string) string {
	lower := strings.ToLower(strings.TrimSpace(displayName))
	switch {
	case strings.Contains(lower, "argon"):
		return "argon"
	case strings.Contains(lower, "claude") || strings.Contains(lower, "gpt") || strings.Contains(lower, "openai") || strings.Contains(lower, "3p"):
		return "claude"
	case strings.Contains(lower, "gemini"):
		return "gemini"
	default:
		return ""
	}
}

func parsePowerToolsAccountSnapshot(acc powerToolsAccount, isCurrent bool, isFree bool, nowMs int64) parsedQuotaSnapshot {
	var snap parsedQuotaSnapshot
	if obs := acc.observedAtMs(); obs > 0 {
		snap.updatedAt = time.UnixMilli(obs)
		snap.updatedAtMs = obs
	}
	var syncedAtMs int64
	if acc.SyncedAtMs != nil {
		syncedAtMs = *acc.SyncedAtMs
	}

	for _, g := range acc.Groups {
		groupFamily := inferPowerToolsGroupFamily(g.DisplayName)
		groupHasGemini := groupFamily == "gemini"
		for _, b := range g.Buckets {
			if b.RemainingFraction == nil {
				continue
			}
			frac := *b.RemainingFraction
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}

			window := strings.ToLower(strings.TrimSpace(b.Window))
			if window == "" {
				if strings.Contains(strings.ToLower(b.BucketID), "weekly") {
					window = "weekly"
				} else {
					window = "5h"
				}
			}

			var resetISO string
			if b.ResetTimeMs != nil && *b.ResetTimeMs > 0 {
				resetMs := *b.ResetTimeMs
				snapshotAfterReset := syncedAtMs > 0 && syncedAtMs >= resetMs
				if !isCurrent && !snapshotAfterReset && nowMs >= resetMs && frac < 1.0 {
					// Mirror agy-powertools refreshLocalQuotas(): expired backup window has replenished.
					frac = 1.0
					resetISO = ""
				} else {
					resetISO = time.UnixMilli(resetMs).UTC().Format(time.RFC3339)
				}
			}

			kind := classifyQuotaBucket(b.BucketID, groupFamily, window)
			switch kind {
			case bucketGemini5h:
				groupHasGemini = true
				if !isFree {
					snap.gemini5h = makeMetric(&frac, resetISO)
					snap.hasAnyQuotaData = true
				}
			case bucketGeminiWeekly:
				groupHasGemini = true
				snap.geminiWeekly = makeMetric(&frac, resetISO)
				snap.hasAnyQuotaData = true
			case bucketClaude5h:
				if !isFree {
					snap.claude5h = makeMetric(&frac, resetISO)
					snap.hasAnyQuotaData = true
				}
			case bucketClaudeWeekly:
				snap.claudeWeekly = makeMetric(&frac, resetISO)
				snap.hasAnyQuotaData = true
			default:
				if snap.gemini4Argon == nil && (groupFamily == "argon" || isArgonModelOrBucket(b.BucketID)) {
					snap.gemini4Argon = makeMetric(&frac, resetISO)
					snap.hasDedicatedArgonBucket = true
					snap.hasAnyQuotaData = true
				}
			}
		}
		if groupHasGemini && groupMentionsArgon(g.DisplayName, "") {
			snap.argonMergedInGeminiGroup = true
		}
	}

	finalizeParsedQuotaSnapshot(&snap)
	return snap
}

func getPowerToolsQuotas(activeEmails ...string) (*CockpitQuotaResponse, error) {
	emailKey := ""
	if len(activeEmails) > 0 {
		emailKey = strings.ToLower(strings.TrimSpace(activeEmails[0]))
	}
	cacheKey := "powertools:" + emailKey

	startEpoch := CurrentAccountEpoch()
	quotaCacheMu.RLock()
	if entry := quotaCacheByEmail[cacheKey]; entry != nil && entry.epoch == startEpoch && time.Now().Before(entry.expiresAt) {
		cached := entry.data
		quotaCacheMu.RUnlock()
		return cached, nil
	}
	quotaCacheMu.RUnlock()

	dataDir, err := GetPowerToolsDataDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get powertools data dir: %w", err)
	}
	state, err := loadPowerToolsAccountsState(dataDir)
	if err != nil {
		if os.IsNotExist(err) {
			emptyResp := &CockpitQuotaResponse{
				Accounts:     []AccountQuota{},
				UpdatedAt:    time.Now().UnixMilli(),
				AccountEpoch: startEpoch,
			}
			writeQuotaCacheIfEpoch(cacheKey, startEpoch, emptyResp, 30*time.Second)
			return emptyResp, nil
		}
		return nil, err
	}
	if len(state.Accounts) == 0 {
		emptyResp := &CockpitQuotaResponse{
			Accounts:     []AccountQuota{},
			UpdatedAt:    time.Now().UnixMilli(),
			AccountEpoch: startEpoch,
		}
		writeQuotaCacheIfEpoch(cacheKey, startEpoch, emptyResp, 30*time.Second)
		return emptyResp, nil
	}

	resolvedCurrentID := ""
	if emailKey != "" {
		for _, acc := range state.Accounts {
			if strings.EqualFold(strings.TrimSpace(acc.Email), emailKey) {
				resolvedCurrentID = acc.ID
				break
			}
		}
	}
	if resolvedCurrentID == "" && state.ActiveID != "" {
		for _, acc := range state.Accounts {
			if acc.ID == state.ActiveID {
				resolvedCurrentID = acc.ID
				break
			}
		}
	}

	nowMs := cockpitNowFunc().UnixMilli()
	var accountsList []AccountQuota
	var currentAcc *AccountQuota
	maxUpdatedAt := int64(0)

	for _, acc := range state.Accounts {
		isCurrent := acc.ID == resolvedCurrentID
		// Exclude disabled, quarantined, or credential-less backup slots so neither UI nor
		// AutoSwitch attempts to switch into an unswitchable Power Tools account.
		if !isCurrent && !acc.isSwitchableBackup() {
			continue
		}

		item := AccountQuota{
			ID:               acc.ID,
			Email:            acc.Email,
			Name:             acc.displayName(),
			SubscriptionTier: acc.normalizedTier(),
			IsCurrent:        isCurrent,
		}
		isFree := item.SubscriptionTier == "FREE"
		snap := parsePowerToolsAccountSnapshot(acc, isCurrent, isFree, nowMs)
		item.UpdatedAt = snap.updatedAtMs
		item.Gemini5h = snap.gemini5h
		item.GeminiWeekly = snap.geminiWeekly
		item.Claude5h = snap.claude5h
		item.ClaudeWeekly = snap.claudeWeekly
		item.Gemini4Argon = snap.gemini4Argon

		if item.UpdatedAt > maxUpdatedAt {
			maxUpdatedAt = item.UpdatedAt
		}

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
			cp := item
			currentAcc = &cp
		}
		accountsList = append(accountsList, item)
	}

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
		maxUpdatedAt = nowMs
	}

	resp := &CockpitQuotaResponse{
		CurrentAccount: currentAcc,
		Accounts:       ordered,
		UpdatedAt:      maxUpdatedAt,
		AccountEpoch:   startEpoch,
	}
	writeQuotaCacheIfEpoch(cacheKey, startEpoch, resp, quotaCacheTTL)
	return resp, nil
}

type powerToolsStateSyncUpdate struct {
	TargetID            string
	TargetCredHash      string
	TargetRefreshHash   string
	LastUsedAtMs        int64
	OutgoingID          string
	OutgoingCredHash    string
	OutgoingRefreshHash string
}

// syncPowerToolsAccountsState atomically updates activeId, lastUsedAtMs, hashes, and clears
// pendingSwitch in <dataDir>/accounts.json while preserving all unknown fields (aliases, notes,
// groups, tags, WebDAV metadata, recoverySlot, etc.).
func syncPowerToolsAccountsState(dataDir string, upd powerToolsStateSyncUpdate) error {
	if strings.TrimSpace(dataDir) == "" || strings.TrimSpace(upd.TargetID) == "" {
		return nil
	}
	accountsPath := filepath.Join(dataDir, powerToolsAccountsFileName)
	fi, err := os.Lstat(accountsPath)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("powertools accounts.json is not a regular file")
	}
	if fi.Size() > maxPowerToolsAccountsBytes {
		return fmt.Errorf("powertools accounts.json exceeds %d bytes", maxPowerToolsAccountsBytes)
	}

	raw, err := os.ReadFile(accountsPath)
	if err != nil {
		return err
	}
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})

	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil || doc == nil {
		return fmt.Errorf("decode powertools accounts.json: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("powertools accounts.json has trailing data")
	}

	doc["activeId"] = upd.TargetID
	doc["pendingSwitch"] = nil

	if accs, ok := doc["accounts"].([]any); ok {
		for _, item := range accs {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, _ := m["id"].(string)
			switch id {
			case upd.TargetID:
				if upd.LastUsedAtMs > 0 {
					m["lastUsedAtMs"] = upd.LastUsedAtMs
				}
				m["hasCredential"] = true
				if upd.TargetCredHash != "" {
					m["credHash"] = strings.ToUpper(upd.TargetCredHash)
				}
				if upd.TargetRefreshHash != "" {
					m["refreshHash"] = strings.ToLower(upd.TargetRefreshHash)
				}
			case upd.OutgoingID:
				if upd.OutgoingID != "" && upd.OutgoingID != upd.TargetID {
					m["hasCredential"] = true
					if upd.OutgoingCredHash != "" {
						m["credHash"] = strings.ToUpper(upd.OutgoingCredHash)
					}
					if upd.OutgoingRefreshHash != "" {
						m["refreshHash"] = strings.ToLower(upd.OutgoingRefreshHash)
					}
				}
			}
		}
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("encode powertools accounts.json: %w", err)
	}
	if err := securefile.WriteFileAtomic(accountsPath, buf.Bytes()); err != nil {
		return fmt.Errorf("write powertools accounts.json: %w", err)
	}
	invalidatePowerToolsStoreCache()
	return nil
}
