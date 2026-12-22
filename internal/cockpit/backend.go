package cockpit

import (
	"log/slog"
	"os"
	"strings"
	"sync"
)

// AccountBackendMode controls how Multigravity selects the local multi-account backend
// via MGY_ACCOUNT_BACKEND (or MULTIGRAVITY_ACCOUNT_BACKEND).
type AccountBackendMode string

const (
	AccountBackendModeAuto       AccountBackendMode = "auto"
	AccountBackendModeCockpit    AccountBackendMode = "cockpit"
	AccountBackendModePowerTools AccountBackendMode = "powertools"
	AccountBackendModeNone       AccountBackendMode = "none"
)

// AccountBackendKind identifies the active multi-account provider backing /api/v1/cockpit/*.
type AccountBackendKind string

const (
	BackendNone       AccountBackendKind = ""
	BackendCockpit    AccountBackendKind = "cockpit"
	BackendPowerTools AccountBackendKind = "powertools"
)

// AccountBackend abstracts local multi-account storage, quota caching, and account switching.
type AccountBackend interface {
	Kind() AccountBackendKind
	DisplayName() string
	IsAvailable() bool
	CurrentAccountEmailHint() string
	ResolveAccountEmail(accountID string) string
	GetQuotas(activeEmails ...string) (*CockpitQuotaResponse, error)
	RefreshBackups(mode RefreshMode, activeEmails ...string) (*CockpitQuotaResponse, RefreshOutcome)
	SwitchAccount(accountID string) error
}

// AccountBackendStatus describes the configured mode and local availability of each backend.
type AccountBackendStatus struct {
	Mode                AccountBackendMode
	ActiveKind          AccountBackendKind
	ActiveDisplayName   string
	CockpitInstalled    bool
	PowerToolsInstalled bool
}

var (
	warnedInvalidBackendMu  sync.Mutex
	warnedInvalidBackendVal string
)

// ConfiguredAccountBackendMode parses MGY_ACCOUNT_BACKEND (or MULTIGRAVITY_ACCOUNT_BACKEND).
// Supported values: "" / "auto" (default: fixed priority Cockpit > Power Tools),
// "cockpit", "powertools", and "none" ("off"/"disabled") to explicitly disconnect multi-account backends.
func ConfiguredAccountBackendMode() AccountBackendMode {
	raw := strings.TrimSpace(os.Getenv("MGY_ACCOUNT_BACKEND"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("MULTIGRAVITY_ACCOUNT_BACKEND"))
	}
	norm := strings.ToLower(raw)
	switch norm {
	case "", "auto":
		return AccountBackendModeAuto
	case "cockpit", "cockpit-tools", "cockpit_tools":
		return AccountBackendModeCockpit
	case "powertools", "power-tools", "power_tools", "agy-powertools", "agy_powertools":
		return AccountBackendModePowerTools
	case "none", "off", "disabled", "disable", "false":
		return AccountBackendModeNone
	default:
		warnedInvalidBackendMu.Lock()
		if warnedInvalidBackendVal != raw {
			warnedInvalidBackendVal = raw
			slog.Warn("[AccountBackend] Unrecognized MGY_ACCOUNT_BACKEND value; falling back to auto (Cockpit > Power Tools)", "value", raw)
		}
		warnedInvalidBackendMu.Unlock()
		return AccountBackendModeAuto
	}
}

// IsAccountBackendDisabled reports whether multi-account backends were explicitly disabled
// via MGY_ACCOUNT_BACKEND=none (or off/disabled).
func IsAccountBackendDisabled() bool {
	return ConfiguredAccountBackendMode() == AccountBackendModeNone
}

type cockpitAccountBackend struct{}

func (cockpitAccountBackend) Kind() AccountBackendKind { return BackendCockpit }
func (cockpitAccountBackend) DisplayName() string      { return "Cockpit Tools" }
func (cockpitAccountBackend) IsAvailable() bool        { return isCockpitToolsInstalled() }
func (cockpitAccountBackend) CurrentAccountEmailHint() string {
	dataDir, err := GetCockpitDataDir()
	if err != nil || strings.TrimSpace(dataDir) == "" {
		return ""
	}
	return readCurrentAccountEmail(dataDir)
}
func (cockpitAccountBackend) ResolveAccountEmail(accountID string) string {
	return resolveCockpitAccountEmail(accountID)
}
func (cockpitAccountBackend) GetQuotas(activeEmails ...string) (*CockpitQuotaResponse, error) {
	return getCockpitQuotas(activeEmails...)
}
func (cockpitAccountBackend) RefreshBackups(mode RefreshMode, activeEmails ...string) (*CockpitQuotaResponse, RefreshOutcome) {
	return refreshCockpitBackupQuotas(mode, activeEmails...)
}
func (cockpitAccountBackend) SwitchAccount(accountID string) error {
	return switchAccountViaCockpit(accountID)
}

var (
	defaultCockpitBackend    AccountBackend = cockpitAccountBackend{}
	defaultPowerToolsBackend AccountBackend = powerToolsAccountBackend{}
)

// ActiveAccountBackend resolves the active local multi-account backend installed on the host.
//
// Resolution rules:
//   - MGY_ACCOUNT_BACKEND=none (or off/disabled) disables all local multi-account backends.
//   - MGY_ACCOUNT_BACKEND=powertools strictly selects Power Tools (never silently falls back to Cockpit).
//   - MGY_ACCOUNT_BACKEND=cockpit strictly selects Cockpit Tools (never silently falls back to Power Tools).
//   - Default (auto): deterministic fixed priority Cockpit Tools > Power Tools.
//     When both are installed, Cockpit Tools stays active until the user sets MGY_ACCOUNT_BACKEND=powertools.
//
// Note: Strict profile isolation (--profile / MGY_STRICT_DATA_DIR=1) is enforced at every
// mutating/serving boundary (BuildQuotaResponse, RefreshBackupQuotas, SwitchAccount, AutoSwitch,
// EnsureCockpitAntigravityConfig) while IsCockpitInstalled() continues to reflect host presence.
func ActiveAccountBackend() AccountBackend {
	switch ConfiguredAccountBackendMode() {
	case AccountBackendModeNone:
		return nil
	case AccountBackendModePowerTools:
		if defaultPowerToolsBackend.IsAvailable() {
			return defaultPowerToolsBackend
		}
		return nil
	case AccountBackendModeCockpit:
		if defaultCockpitBackend.IsAvailable() {
			return defaultCockpitBackend
		}
		return nil
	default:
		if defaultCockpitBackend.IsAvailable() {
			return defaultCockpitBackend
		}
		if defaultPowerToolsBackend.IsAvailable() {
			return defaultPowerToolsBackend
		}
		return nil
	}
}

// ActiveAccountBackendKind returns the active backend kind (or BackendNone).
func ActiveAccountBackendKind() AccountBackendKind {
	if b := ActiveAccountBackend(); b != nil {
		return b.Kind()
	}
	return BackendNone
}

// ActiveAccountBackendDisplayName returns the human-readable name of the active (or explicitly
// configured) account backend for localized switch diagnostics and CLI output.
func ActiveAccountBackendDisplayName() string {
	if b := ActiveAccountBackend(); b != nil {
		return b.DisplayName()
	}
	switch ConfiguredAccountBackendMode() {
	case AccountBackendModeNone:
		return ""
	case AccountBackendModePowerTools:
		return defaultPowerToolsBackend.DisplayName()
	default:
		return defaultCockpitBackend.DisplayName()
	}
}

// AccountInstallHint returns the install/setup hint appropriate for the configured backend mode.
func AccountInstallHint() string {
	switch ConfiguredAccountBackendMode() {
	case AccountBackendModeNone:
		return ""
	case AccountBackendModePowerTools:
		return PowerToolsInstallHint
	default:
		return CockpitInstallHint
	}
}

// GetAccountBackendStatus inspects configured mode and local availability of all backends.
func GetAccountBackendStatus() AccountBackendStatus {
	mode := ConfiguredAccountBackendMode()
	cockpitOK := isCockpitToolsInstalled()
	ptOK := isPowerToolsInstalled()
	active := ActiveAccountBackend()
	status := AccountBackendStatus{
		Mode:                mode,
		CockpitInstalled:    cockpitOK,
		PowerToolsInstalled: ptOK,
	}
	if active != nil {
		status.ActiveKind = active.Kind()
		status.ActiveDisplayName = active.DisplayName()
	}
	return status
}
