package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/proxy"
)

var (
	postSwitchRescanMaxWait  = 8 * time.Second
	postSwitchRescanInterval = 300 * time.Millisecond
)

// rescanInspectorAfterSwitch resets scan backoff and retries ForceScan up to maxWait until
// the newly restarted language_server is discovered and healthy, returning immediately on the
// first healthy hit. This prevents post-switch FinalizeAccountSwitch from running against
// activePort == 0 when Antigravity needs a few extra seconds to finish binding HTTPS.
func rescanInspectorAfterSwitch(ctx context.Context, insp inspector.UpstreamDiscoverer, maxWait, pollInterval time.Duration) *inspector.InstanceInfo {
	if isNilUpstreamDiscoverer(insp) {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if maxWait <= 0 {
		maxWait = 8 * time.Second
	}
	if pollInterval <= 0 {
		pollInterval = 300 * time.Millisecond
	}
	deadline := time.Now().Add(maxWait)
	for {
		if br, ok := insp.(inspector.BackoffResetter); ok {
			br.ResetBackoff()
		}
		var info *inspector.InstanceInfo
		if fs, ok := insp.(inspector.ForceScanner); ok {
			info = fs.ForceScan()
		} else {
			info = insp.Scan()
		}
		if info != nil && info.IsHealthy && info.Port > 0 {
			return info
		}
		if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			return cur
		}
		if time.Now().After(deadline) {
			return nil
		}
		wait := pollInterval
		if rem := time.Until(deadline); rem < wait {
			wait = rem
		}
		if wait <= 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// syncDualCLIProxyAfterSwitch clears scan backoff, triggers an immediate rescan, and synchronizes
// caches on the sibling CLI proxy in -dual mode using the same AccountEpoch.
func syncDualCLIProxyAfterSwitch(ctx context.Context, cliProxy *proxy.Proxy, cliInsp inspector.UpstreamDiscoverer, email string, epoch uint64, reason string) {
	if !isNilUpstreamDiscoverer(cliInsp) {
		if br, ok := cliInsp.(inspector.BackoffResetter); ok {
			br.ResetBackoff()
		}
		if fs, ok := cliInsp.(inspector.ForceScanner); ok {
			fs.ForceScan()
		} else {
			cliInsp.Scan()
		}
	}
	if cliProxy != nil {
		cliProxy.SyncSiblingAccountSwitch(ctx, email, epoch, reason)
	}
}

// classifyCockpitSwitchError maps an internal SwitchAccount failure into a safe HTTP status,
// machine-readable code, and localized user-facing message without leaking local paths, tokens,
// or unmasked account emails.
func classifyCockpitSwitchError(uiLang string, err error) (status int, code string, message string) {
	switch {
	case errors.Is(err, cockpit.ErrSwitchProfileIsolated):
		return http.StatusConflict, "COCKPIT_PROFILE_ISOLATED", i18n.CatFor(uiLang, "gateway.cockpit_switch.account_switching_is_disabled_in_iso")

	case errors.Is(err, cockpit.ErrAccountBackendDisabled):
		return http.StatusConflict, "ACCOUNT_BACKEND_DISABLED", i18n.CatFor(uiLang, "gateway.cockpit_switch.multi_account_integration_is_disable")

	case errors.Is(err, cockpit.ErrAntigravityStillRunning):
		return http.StatusConflict, "DESKTOP_STILL_RUNNING", i18n.CatFor(uiLang, "gateway.cockpit_switch.antigravity_on_your_computer_did_not")

	case errors.Is(err, inspector.ErrDesktopNonInteractiveSession):
		return http.StatusConflict, "NON_INTERACTIVE_SESSION", i18n.CatFor(uiLang, "gateway.cockpit_switch.the_windows_background_service_is_ru")

	case errors.Is(err, inspector.ErrDesktopGUISessionUnavailable):
		return http.StatusConflict, "GUI_SESSION_UNAVAILABLE", i18n.CatFor(uiLang, "gateway.cockpit_switch.no_active_graphical_desktop_session")

	case errors.Is(err, inspector.ErrDesktopAppNotFound):
		return http.StatusConflict, "DESKTOP_APP_NOT_FOUND", i18n.CatFor(uiLang, "gateway.cockpit_switch.antigravity_desktop_app_was_not_foun")

	case errors.Is(err, inspector.ErrDesktopUnsupportedOS):
		return http.StatusConflict, "DESKTOP_UNSUPPORTED_OS", i18n.CatFor(uiLang, "gateway.cockpit_switch.automatic_desktop_relaunch_is_not_su")

	case errors.Is(err, cockpit.ErrSwitchVerificationMismatch):
		return http.StatusConflict, "ACCOUNT_VERIFY_MISMATCH", i18n.CatFor(uiLang, "gateway.cockpit_switch.after_relaunch_antigravity_is_still")

	case errors.Is(err, cockpit.ErrSwitchReauthRequired):
		backendName := strings.TrimSpace(cockpit.ActiveAccountBackendDisplayName())
		if backendName == "" {
			backendName = "Cockpit Tools"
		}
		return http.StatusConflict, "ACCOUNT_REAUTH_REQUIRED", strings.ReplaceAll(i18n.CatFor(uiLang, "gateway.cockpit_switch.antigravity_opened_on_the_sign_in_sc"), "Cockpit Tools", backendName)

	case errors.Is(err, cockpit.ErrSwitchKeychainWriteFailed):
		return http.StatusInternalServerError, "KEYCHAIN_WRITE_FAILED", i18n.CatFor(uiLang, "gateway.cockpit_switch.failed_to_update_the_system_credenti")

	case errors.Is(err, cockpit.ErrSwitchPowerToolsUnavailable):
		return http.StatusConflict, "COCKPIT_REQUIRED", i18n.CatFor(uiLang, "gateway.cockpit_switch.cannot_read_local_power_tools_accoun")

	case errors.Is(err, cockpit.ErrSwitchPowerToolsPending):
		return http.StatusConflict, "SWITCH_FAILED", i18n.CatFor(uiLang, "gateway.cockpit_switch.power_tools_on_your_desktop_is_curre")

	case errors.Is(err, cockpit.ErrSwitchAccountDisabled):
		return http.StatusConflict, "SWITCH_FAILED", i18n.CatFor(uiLang, "gateway.cockpit_switch.the_target_account_is_disabled_in_po")

	case errors.Is(err, cockpit.ErrSwitchAccountQuarantined):
		return http.StatusConflict, "OAUTH_UNAVAILABLE", i18n.CatFor(uiLang, "gateway.cockpit_switch.the_target_account_s_local_credentia")

	case errors.Is(err, cockpit.ErrSwitchOAuthUnavailable):
		backendName := cockpit.ActiveAccountBackendDisplayName()
		return http.StatusConflict, "OAUTH_UNAVAILABLE", strings.ReplaceAll(i18n.CatFor(uiLang, "gateway.cockpit_switch.valid_oauth_credentials_for_the_targ"), "Cockpit Tools", backendName)

	case errors.Is(err, cockpit.ErrSwitchCockpitWSUnavailable):
		return http.StatusConflict, "COCKPIT_WS_UNAVAILABLE", i18n.CatFor(uiLang, "gateway.cockpit_switch.cannot_connect_to_local_cockpit_tool")

	case err != nil && strings.Contains(strings.ToUpper(err.Error()), "ACCOUNT_NOT_FOUND"):
		backendName := cockpit.ActiveAccountBackendDisplayName()
		return http.StatusConflict, "ACCOUNT_NOT_FOUND", strings.ReplaceAll(i18n.CatFor(uiLang, "gateway.cockpit_switch.target_account_was_not_found_in_cock"), "Cockpit Tools", backendName)

	default:
		return http.StatusInternalServerError, "SWITCH_FAILED", i18n.CatFor(uiLang, "gateway.cockpit_switch.failed_to_switch_account_check_the_m")
	}
}

func checkCockpitCLIProfileIsolated(args []string) (bool, string) {
	if len(args) > 0 {
		sub := strings.ToLower(strings.TrimSpace(args[0]))
		if sub == "help" || sub == "-h" || sub == "--help" {
			return false, ""
		}
	}
	if !config.StrictAntigravityDataDirEnabled() {
		return false, ""
	}
	if profile := config.ActiveProfile(); profile != "" {
		return true, fmt.Sprintf("mgy cockpit manages machine-wide Cockpit Tools configuration and is disabled under --profile %q; configure Cockpit Tools on the default instance without --profile", profile)
	}
	return true, "mgy cockpit manages machine-wide Cockpit Tools configuration and is disabled under strict --antigravity-data-dir isolation; run without --antigravity-data-dir"
}

// classifyBankedResetClaimError converts a ClaimBankedQuotaReset failure into a clean HTTP status,
// machine-readable code, and localized user-safe error message across all 20 locales.
func classifyBankedResetClaimError(uiLang string, err error) (status int, code string, message string) {
	var claimErr *cockpit.BankedResetClaimError
	if errors.As(err, &claimErr) {
		c := strings.ToLower(strings.TrimSpace(claimErr.Code))
		switch {
		case c == "invalid_argument" || claimErr.StatusCode == http.StatusBadRequest:
			return http.StatusBadRequest, "INVALID_ARGUMENT", i18n.CatFor(uiLang, "gateway.cockpit_switch.invalid_banked_reset_request")
		case c == "not_found" || claimErr.StatusCode == http.StatusNotFound:
			return http.StatusNotFound, "RESET_NOT_FOUND", i18n.CatFor(uiLang, "gateway.cockpit_switch.banked_reset_not_found_or_already_re")
		case c == "permission_denied" || claimErr.StatusCode == http.StatusForbidden:
			return http.StatusForbidden, "PERMISSION_DENIED", i18n.CatFor(uiLang, "gateway.cockpit_switch.only_the_plan_manager_can_redeem_thi")
		case c == "failed_precondition" || claimErr.StatusCode == http.StatusConflict:
			return http.StatusConflict, "NOT_CLAIMABLE", i18n.CatFor(uiLang, "gateway.cockpit_switch.this_banked_reset_cannot_be_redeemed")
		case c == "unimplemented" || claimErr.StatusCode == http.StatusNotImplemented:
			return http.StatusNotImplemented, "UNSUPPORTED_UPSTREAM", i18n.CatFor(uiLang, "gateway.cockpit_switch.current_antigravity_desktop_version")
		case c == "resource_exhausted" || claimErr.StatusCode == http.StatusTooManyRequests:
			return http.StatusTooManyRequests, "RATE_LIMITED", i18n.CatFor(uiLang, "gateway.cockpit_switch.too_many_reset_attempts_please_try_a")
		}
	}
	return http.StatusBadGateway, "CLAIM_FAILED", i18n.CatFor(uiLang, "gateway.cockpit_switch.could_not_reset_quota_right_now_plea")
}

func bankedResetUpstreamUnavailableMessage(uiLang string) string {
	return i18n.CatFor(uiLang, "gateway.cockpit_switch.antigravity_language_server_is_unava")
}

func bankedResetQuotaReloadFailedMessage(uiLang string) string {
	return i18n.CatFor(uiLang, "gateway.cockpit_switch.failed_to_load_updated_quotas")
}

func runCockpitCmd(args []string, opts globalCLIOptions) {
	if blocked, msg := checkCockpitCLIProfileIsolated(args); blocked {
		if opts.JSON {
			_ = writeCLIJSONError(os.Stdout, inferCommandName(append([]string{"cockpit"}, args...)), cliErrInvalidArgs, msg, nil, nil)
		} else {
			fmt.Fprintf(os.Stderr, "❌ %s\n", msg)
		}
		os.Exit(1)
	}
	cockpit.RunCockpitCmd(args)
}
