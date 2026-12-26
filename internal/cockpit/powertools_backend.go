package cockpit

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"
)

// Sentinel errors specific to the Power Tools account switching backend.
var (
	ErrSwitchPowerToolsUnavailable = errors.New("power tools account storage unavailable")
	ErrSwitchPowerToolsPending     = errors.New("power tools account switch already in progress")
	ErrSwitchAccountDisabled       = errors.New("target account is disabled")
	ErrSwitchAccountQuarantined    = errors.New("target account credential is quarantined")
)

type powerToolsAccountBackend struct{}

func (powerToolsAccountBackend) Kind() AccountBackendKind { return BackendPowerTools }
func (powerToolsAccountBackend) DisplayName() string      { return "Power Tools" }
func (powerToolsAccountBackend) IsAvailable() bool        { return isPowerToolsInstalled() }

func (powerToolsAccountBackend) CurrentAccountEmailHint() string {
	dir, err := GetPowerToolsDataDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	state, err := loadPowerToolsAccountsState(dir)
	if err != nil || state == nil || state.ActiveID == "" {
		return ""
	}
	for _, acc := range state.Accounts {
		if acc.ID == state.ActiveID {
			return strings.ToLower(strings.TrimSpace(acc.Email))
		}
	}
	return ""
}

func (powerToolsAccountBackend) ResolveAccountEmail(accountID string) string {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return ""
	}
	if strings.Contains(accountID, "@") {
		return strings.ToLower(accountID)
	}
	dir, err := GetPowerToolsDataDir()
	if err != nil || strings.TrimSpace(dir) == "" {
		return ""
	}
	state, err := loadPowerToolsAccountsState(dir)
	if err != nil || state == nil {
		return ""
	}
	for _, acc := range state.Accounts {
		if strings.EqualFold(acc.ID, accountID) {
			return strings.ToLower(strings.TrimSpace(acc.Email))
		}
	}
	return ""
}

func (powerToolsAccountBackend) GetQuotas(activeEmails ...string) (*CockpitQuotaResponse, error) {
	return getPowerToolsQuotas(activeEmails...)
}

// RefreshBackups recalculates local reset expiries from agy-powertools' accounts.json
// without polling Google APIs directly (consistent with both mgy's and Power Tools'
// zero-background-polling anti-risk posture).
func (powerToolsAccountBackend) RefreshBackups(_ RefreshMode, activeEmails ...string) (*CockpitQuotaResponse, RefreshOutcome) {
	if config.StrictAntigravityDataDirEnabled() {
		return nil, RefreshOutcome{Status: RefreshStatusNoBackups}
	}
	InvalidateQuotaCache()
	quotas, err := getPowerToolsQuotas(activeEmails...)
	if err != nil {
		return nil, RefreshOutcome{Status: RefreshStatusCockpitOffline, Err: err}
	}
	if quotas == nil || len(quotas.Accounts) <= 1 {
		return quotas, RefreshOutcome{Status: RefreshStatusNoBackups}
	}
	return quotas, RefreshOutcome{Status: RefreshStatusRefreshed}
}

func (powerToolsAccountBackend) SwitchAccount(accountID string) error {
	return switchAccountViaPowerTools(accountID)
}

func powerToolsHashesCollide(aHash, aRefresh, bHash, bRefresh string) bool {
	if aHash != "" && bHash != "" && strings.EqualFold(aHash, bHash) {
		return true
	}
	if aRefresh != "" && bRefresh != "" && strings.EqualFold(aRefresh, bRefresh) {
		return true
	}
	return false
}

func powerToolsIsInvalidatedSlot(acc *powerToolsAccount, meta powerToolsCredentialMeta) bool {
	if acc == nil {
		return false
	}
	if acc.InvalidRefreshHash != "" && meta.RefreshHash != "" && strings.EqualFold(meta.RefreshHash, acc.InvalidRefreshHash) {
		return true
	}
	if acc.InvalidCredHash != "" && meta.Hash != "" && strings.EqualFold(meta.Hash, acc.InvalidCredHash) {
		return true
	}
	return false
}

func switchAccountViaPowerTools(accountID string) error {
	if config.StrictAntigravityDataDirEnabled() {
		return ErrSwitchProfileIsolated
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return errors.New("account_id is required")
	}
	if !IsSafeAccountIdentifier(accountID) {
		return errors.New("invalid account_id")
	}

	switchMu.Lock()
	defer switchMu.Unlock()
	defer clearStoppedLinuxServices()
	clearSwitchRelaunchAppPath()
	defer clearSwitchRelaunchAppPath()

	dataDir, err := GetPowerToolsDataDir()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSwitchPowerToolsUnavailable, err)
	}
	invalidatePowerToolsStoreCache()
	state, err := loadPowerToolsAccountsState(dataDir)
	if err != nil || state == nil || len(state.Accounts) == 0 {
		return fmt.Errorf("%w: %v", ErrSwitchPowerToolsUnavailable, err)
	}

	nowMs := cockpitNowFunc().UnixMilli()
	if hasLivePowerToolsPendingSwitch(dataDir, state, nowMs) {
		return ErrSwitchPowerToolsPending
	}

	var target *powerToolsAccount
	for i := range state.Accounts {
		acc := &state.Accounts[i]
		if strings.EqualFold(acc.ID, accountID) || strings.EqualFold(acc.Email, accountID) {
			target = acc
			break
		}
	}
	if target == nil {
		return fmt.Errorf("ACCOUNT_NOT_FOUND: %s", logx.MaskEmail(accountID))
	}
	if target.Disabled {
		return fmt.Errorf("%w: %s", ErrSwitchAccountDisabled, logx.MaskEmail(target.Email))
	}
	if target.Quarantined {
		return fmt.Errorf("%w: %s", ErrSwitchAccountQuarantined, logx.MaskEmail(target.Email))
	}
	if !target.hasCredentialFlag() {
		return fmt.Errorf("%w: powertools account has no saved credential", ErrSwitchOAuthUnavailable)
	}

	vault := powerToolsVaultFactory()
	if vault == nil || !vault.Supported() {
		return fmt.Errorf("%w: OS credential vault unavailable", ErrSwitchKeychainWriteFailed)
	}

	// Pre-flight read and anti-chimera validation BEFORE quitting Antigravity so a missing,
	// mismatched, or locked vault entry aborts cleanly without killing the user's running IDE.
	targetBlob, exists, rErr := vault.ReadSaved(target.ID)
	defer clearBytes(targetBlob)
	if rErr != nil {
		return fmt.Errorf("%w: read powertools vault: %v", ErrSwitchKeychainWriteFailed, rErr)
	}
	if !exists || len(targetBlob) == 0 {
		return fmt.Errorf("%w: powertools saved credential missing for %s", ErrSwitchOAuthUnavailable, logx.MaskEmail(target.Email))
	}

	targetMeta := extractPowerToolsCredentialMeta(targetBlob)
	if targetMeta.EmailConflict || targetMeta.Email == "" || !strings.EqualFold(targetMeta.Email, target.Email) {
		return fmt.Errorf("%w: powertools credential identity mismatch (expected %s)", ErrSwitchOAuthUnavailable, logx.MaskEmail(target.Email))
	}
	if powerToolsIsInvalidatedSlot(target, targetMeta) {
		return fmt.Errorf("%w: powertools credential matches invalidated hash", ErrSwitchAccountQuarantined)
	}
	if target.CredHash != "" && !strings.EqualFold(targetMeta.Hash, target.CredHash) {
		return fmt.Errorf("%w: powertools credential fingerprint mismatch", ErrSwitchOAuthUnavailable)
	}
	for i := range state.Accounts {
		other := &state.Accounts[i]
		if other.ID == target.ID || other.Quarantined || !other.hasCredentialFlag() {
			continue
		}
		if powerToolsHashesCollide(other.CredHash, other.RefreshHash, targetMeta.Hash, targetMeta.RefreshHash) {
			return fmt.Errorf("%w: powertools credential collides with another account", ErrSwitchOAuthUnavailable)
		}
	}

	// Verify the host session can relaunch desktop windows BEFORE quitting Antigravity
	// or mutating OS credentials (e.g. avoid killing IDE when running in Windows Session 0).
	if err := preSwitchLaunchCheckFn(); err != nil {
		return fmt.Errorf("relaunch pre-flight check: %w", err)
	}

	slog.Info(fmt.Sprintf("[PowerTools] Switching account to %s (ID: %s)...", logx.MaskEmail(target.Email), target.ID))

	// 1. Stop Antigravity and language_server completely BEFORE mutating the active credential store.
	if err := quitAntigravityBeforeSwitch(); err != nil {
		if errors.Is(err, ErrAntigravityStillRunning) {
			return err
		}
		return fmt.Errorf("quit Antigravity before switch: %w", err)
	}
	if relaunchSettleDelay > 0 {
		time.Sleep(relaunchSettleDelay)
	}

	// 2. Best-effort backup of outgoing active credential (after Antigravity exited so any
	// rotated refresh token is preserved cleanly without chimera cross-account contamination).
	syncUpd := powerToolsStateSyncUpdate{
		TargetID:          target.ID,
		TargetCredHash:    targetMeta.Hash,
		TargetRefreshHash: targetMeta.RefreshHash,
		LastUsedAtMs:      cockpitNowFunc().UnixMilli(),
	}
	if outgoing := findPowerToolsOutgoingAccount(state, target.ID); outgoing != nil && !outgoing.Quarantined {
		activeBlob, activeExists, activeErr := vault.ReadActive()
		if activeErr == nil && activeExists && len(activeBlob) > 0 {
			activeMeta := extractPowerToolsCredentialMeta(activeBlob)
			if canSafelyBackupOutgoingPowerToolsAccount(state, outgoing, activeMeta) {
				if !strings.EqualFold(activeMeta.Hash, outgoing.CredHash) {
					if bErr := vault.WriteSaved(outgoing.ID, activeBlob); bErr != nil {
						slog.Warn("[PowerTools] Warning: failed to refresh outgoing account vault backup", "account_id", outgoing.ID, "err", bErr)
					} else {
						syncUpd.OutgoingID = outgoing.ID
						syncUpd.OutgoingCredHash = activeMeta.Hash
						syncUpd.OutgoingRefreshHash = activeMeta.RefreshHash
					}
				}
			}
		}
		clearBytes(activeBlob)
	}

	// 3. Restore target credential blob verbatim into gemini:antigravity and verify readback.
	if err := vault.WriteActive(targetBlob); err != nil {
		return fmt.Errorf("%w: write active credential: %v", ErrSwitchKeychainWriteFailed, err)
	}
	observedBlob, obsExists, obsErr := vault.ReadActive()
	defer clearBytes(observedBlob)
	if obsErr != nil || !obsExists || len(observedBlob) == 0 {
		return fmt.Errorf("%w: readback active credential failed: %v", ErrSwitchKeychainWriteFailed, obsErr)
	}
	if !strings.EqualFold(powerToolsShortHash(observedBlob), targetMeta.Hash) {
		return fmt.Errorf("%w: active credential readback hash mismatch", ErrSwitchKeychainWriteFailed)
	}

	// 4. Align desktop / CLI helper files and Power Tools accounts.json state.
	clearWindowsCredentialUserScope()
	if !targetMeta.Unified {
		if err := clearAntigravityUnifiedSessionFiles(); err != nil {
			slog.Warn("[PowerTools] failed to clear unified session files", "err", err)
		}
	}
	if targetMeta.OAuth != nil && targetMeta.OAuth.AccessToken != "" {
		oauthCopy := *targetMeta.OAuth
		oauthCopy.Unified = targetMeta.Unified
		if oauthCopy.Email == "" {
			oauthCopy.Email = strings.ToLower(strings.TrimSpace(target.Email))
		}
		if err := writeJetskiOAuthFile(&oauthCopy); err != nil {
			slog.Warn("[PowerTools] jetski oauth sync failed", "err", err)
		}
	} else {
		clearStandaloneJetskiOAuthFile()
	}
	syncGeminiGoogleAccounts(strings.ToLower(strings.TrimSpace(target.Email)))
	syncAntigravityAppStorageOnboarding(target.Email, target.IsGcpTos)

	if err := syncPowerToolsAccountsState(dataDir, syncUpd); err != nil {
		slog.Warn("[PowerTools] Warning: failed to sync powertools accounts.json state", "err", err)
	}

	// 5. Bump epoch & invalidate caches both BEFORE and AFTER relaunch.
	BumpAccountEpoch()
	InvalidateQuotaCache()

	slog.Info(fmt.Sprintf("[PowerTools] restored active credential for %s; relaunching Antigravity", logx.MaskEmail(target.Email)))
	if err := launchAntigravityFn(); err != nil {
		return err
	}
	invalidateLanguageServerCache()

	live, waitErr := waitLiveUserEmailFn(30 * time.Second)
	if waitErr != nil {
		if errors.Is(waitErr, ErrSwitchReauthRequired) || errors.Is(waitErr, ErrNoSignedInUser) {
			invalidateLanguageServerCache()
			BumpAccountEpoch()
			InvalidateQuotaCache()
			return fmt.Errorf("%w: Antigravity relaunched unauthenticated for %s", ErrSwitchReauthRequired, logx.MaskEmail(target.Email))
		}
		slog.Warn("[PowerTools] GetUserStatus timed out after relaunch; live account verification pending", "want", logx.MaskEmail(target.Email), "err", waitErr)
		invalidateLanguageServerCache()
		BumpAccountEpoch()
		InvalidateQuotaCache()
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(live), strings.TrimSpace(target.Email)) {
		return fmt.Errorf("%w: Antigravity still signed in as %s, expected %s", ErrSwitchVerificationMismatch, logx.MaskEmail(live), logx.MaskEmail(target.Email))
	}

	BumpAccountEpoch()
	InvalidateQuotaCache()
	slog.Info(fmt.Sprintf("[PowerTools] account switch completed and verified for %s", logx.MaskEmail(live)))
	return nil
}

func findPowerToolsOutgoingAccount(state *powerToolsAccountsState, targetID string) *powerToolsAccount {
	if state == nil || state.ActiveID == "" || state.ActiveID == targetID {
		return nil
	}
	for i := range state.Accounts {
		if state.Accounts[i].ID == state.ActiveID {
			return &state.Accounts[i]
		}
	}
	return nil
}

func canSafelyBackupOutgoingPowerToolsAccount(state *powerToolsAccountsState, outgoing *powerToolsAccount, activeMeta powerToolsCredentialMeta) bool {
	if state == nil || outgoing == nil || outgoing.Quarantined {
		return false
	}
	if activeMeta.EmailConflict || activeMeta.EmailSource == "unverified-jwt" || activeMeta.Email == "" {
		return false
	}
	if !strings.EqualFold(activeMeta.Email, outgoing.Email) {
		return false
	}
	if powerToolsIsInvalidatedSlot(outgoing, activeMeta) {
		return false
	}
	for i := range state.Accounts {
		other := &state.Accounts[i]
		if other.ID == outgoing.ID || other.Quarantined || !other.hasCredentialFlag() {
			continue
		}
		if powerToolsHashesCollide(other.CredHash, other.RefreshHash, activeMeta.Hash, activeMeta.RefreshHash) {
			return false
		}
	}
	return true
}
