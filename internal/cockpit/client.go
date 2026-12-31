package cockpit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"

	"github.com/gorilla/websocket"
)

var switchMu sync.Mutex

// ErrSwitchCockpitWSUnavailable indicates local encrypted account storage was unavailable
// and the fallback Cockpit Tools WebSocket server could not be reached.
var ErrSwitchCockpitWSUnavailable = errors.New("cockpit tools websocket unavailable")

// ErrSwitchProfileIsolated indicates account switching is disabled in strict isolated profile /
// data-dir mode (--profile / --antigravity-data-dir / MGY_STRICT_DATA_DIR=1), because switching
// mutates machine-wide credentials and quits Antigravity processes across instances.
var ErrSwitchProfileIsolated = errors.New("account switching is disabled in isolated profile mode")

// ErrAccountBackendDisabled indicates multi-account integration was explicitly disabled
// (MGY_ACCOUNT_BACKEND=none) so mgy must not read or mutate Cockpit Tools / Power Tools data.
var ErrAccountBackendDisabled = errors.New("multi-account backend is disabled (MGY_ACCOUNT_BACKEND=none)")

// CockpitServerInfo contains runtime server details from ~/.antigravity_cockpit/server.json.
type CockpitServerInfo struct {
	WsPort            int    `json:"ws_port"`
	Version           string `json:"version"`
	PID               int    `json:"pid"`
	AuthToken         string `json:"auth_token"`
	AutomationVersion int    `json:"automation_version,omitempty"`
}

type wsMessage struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type switchAccountPayload struct {
	RequestID          string `json:"request_id"`
	AccountID          string `json:"account_id"`
	AuthToken          string `json:"auth_token,omitempty"`
	RuntimeTarget      string `json:"runtime_target,omitempty"`
	RuntimeTargetCamel string `json:"runtimeTarget,omitempty"`
}

type eventSwitchErrorPayload struct {
	Message string `json:"message"`
}

type responseErrorPayload struct {
	RequestID string `json:"request_id"`
	Error     string `json:"error"`
}

type responseSuccessPayload struct {
	RequestID string `json:"request_id"`
	Message   string `json:"message"`
}

type eventAccountSwitchedPayload struct {
	AccountID string `json:"account_id"`
	Email     string `json:"email"`
}

type accountsWithTokensPayload struct {
	RequestID string                `json:"request_id"`
	Accounts  []cockpitAccountToken `json:"accounts"`
}

type cockpitAccountToken struct {
	ID             string           `json:"id"`
	Email          string           `json:"email"`
	AccessToken    string           `json:"access_token"`
	RefreshToken   string           `json:"refresh_token"`
	IDToken        string           `json:"id_token,omitempty"`
	ExpiresAt      int64            `json:"expires_at"`
	IsGCPToS       *bool            `json:"is_gcp_tos,omitempty"`
	OAuthClientKey string           `json:"oauth_client_key,omitempty"`
	GrantedScopes  CockpitScopeList `json:"granted_scopes,omitempty"`
	Scope          string           `json:"scope,omitempty"`
	Unified        bool             `json:"unified,omitempty"`
}

// ReadRawCockpitServerInfo reads server.json directly without performing port probing or recursion.
func ReadRawCockpitServerInfo() (*CockpitServerInfo, error) {
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return nil, err
	}
	serverFile := filepath.Join(dataDir, "server.json")
	bytes, err := os.ReadFile(serverFile)
	if err != nil {
		return nil, fmt.Errorf("cockpit server.json not found: %w", err)
	}
	var info CockpitServerInfo
	if err := json.Unmarshal(bytes, &info); err != nil {
		return nil, fmt.Errorf("failed to parse server.json: %w", err)
	}
	if info.WsPort <= 0 {
		return nil, fmt.Errorf("invalid ws_port in server.json: %d", info.WsPort)
	}
	return &info, nil
}

const cockpitWSReadLimitBytes = 4 << 20

// GetCockpitServerInfo retrieves server info including the dynamic ws_port.
// If server.json is missing or its port is not owned by an active Cockpit process, it attempts auto-detection.
func GetCockpitServerInfo() (*CockpitServerInfo, error) {
	rawInfo, err := ReadRawCockpitServerInfo()
	if err == nil && rawInfo != nil && rawInfo.WsPort > 0 {
		pids := FindCockpitPIDs()
		if checkPortOwnerFn(rawInfo.WsPort, pids) && IsCockpitListening(rawInfo.WsPort, 300*time.Millisecond) {
			return rawInfo, nil
		}
		// Port in server.json not owned by Cockpit or not listening: attempt auto-resolve
		if activePort, authToken, rErr := ResolveActiveWsPort(); rErr == nil && activePort > 0 {
			slog.Info(fmt.Sprintf("[Cockpit] Port %d in server.json not responding, auto-switched to active ws_port: %d", rawInfo.WsPort, activePort))
			rawInfo.WsPort = activePort
			if authToken != "" {
				rawInfo.AuthToken = authToken
			}
			return rawInfo, nil
		}
		return nil, fmt.Errorf("cockpit ws_port %d in server.json is not owned by an active Cockpit Tools process", rawInfo.WsPort)
	}

	// server.json missing or invalid: attempt auto-resolve
	if activePort, authToken, rErr := ResolveActiveWsPort(); rErr == nil && activePort > 0 {
		slog.Info(fmt.Sprintf("[Cockpit] server.json missing/invalid, auto-detected active ws_port: %d", activePort))
		return &CockpitServerInfo{
			WsPort:    activePort,
			AuthToken: authToken,
		}, nil
	}

	if err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("invalid ws_port in server.json")
}

func generateRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "req-" + hex.EncodeToString(b)
}

func switchAccountDirect(accountID string) (bool, error) {
	detail, err := DecryptAccountDetail(accountID)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Warn("[Cockpit] Local encrypted account decrypt unavailable for direct switch; falling back to Cockpit Tools WS", "account_id", logx.MaskEmail(accountID), "err", err)
		}
		return false, nil
	}
	if detail == nil {
		slog.Warn("[Cockpit] Local account missing detail for direct switch; falling back to Cockpit Tools WS", "account_id", logx.MaskEmail(accountID))
		return false, nil
	}
	if detail.Disabled {
		return true, fmt.Errorf("%w: account %s is disabled in Cockpit Tools", ErrSwitchOAuthUnavailable, logx.MaskEmail(detail.Email))
	}
	if detail.NeedsReauth() {
		return true, fmt.Errorf("%w: account %s requires OAuth authorization in Cockpit Tools", ErrSwitchOAuthUnavailable, logx.MaskEmail(detail.Email))
	}
	if sq := extractStoredAccountQuota(detail.Quota); sq != nil && sq.IsForbidden {
		return true, fmt.Errorf("%w: account %s is marked forbidden in Cockpit Tools", ErrSwitchOAuthUnavailable, logx.MaskEmail(detail.Email))
	}
	if strings.TrimSpace(detail.Token.RefreshToken) == "" {
		slog.Warn("[Cockpit] Local account missing refresh_token for direct switch; falling back to Cockpit Tools WS", "account_id", logx.MaskEmail(accountID))
		return false, nil
	}

	// Fail fast before refreshing tokens, quitting Antigravity, or mutating local stores
	// when this gateway session cannot relaunch desktop windows (e.g. Windows Session 0).
	if err := preSwitchLaunchCheckFn(); err != nil {
		return true, fmt.Errorf("relaunch pre-flight check: %w", err)
	}

	slog.Info(fmt.Sprintf("[Cockpit] Found local encrypted account for %s (ID: %s). Executing direct native switch...", logx.MaskEmail(detail.Email), detail.ID))

	// Ensure token is fresh before injection
	freshTok, refreshed, rErr := EnsureFreshToken(&detail.Token)
	if rErr != nil {
		slog.Warn(fmt.Sprintf("[Cockpit] Warning: token refresh failed (%v), proceeding with existing token", rErr))
	} else if refreshed {
		detail.Token = *freshTok
		if sErr := SaveAccountDetail(detail); sErr != nil {
			slog.Warn("[Cockpit] Warning: failed to save refreshed account", "err", sErr)
		}
	}

	if err := quitAntigravityBeforeSwitch(); err != nil {
		return true, fmt.Errorf("quit Antigravity before switch: %w", err)
	}

	// Sync Cockpit Tools local state
	if err := SyncCockpitLocalState(detail.ID, detail.Email); err != nil {
		slog.Warn("[Cockpit] Warning: sync Cockpit local state failed", "err", err)
	}
	afterProfilePrepare()

	// Inject unified OAuth token into Antigravity SQLite state.vscdb
	stateDBErr := InjectAccountToAntigravityStateDB(detail)
	if stateDBErr != nil {
		slog.Warn("[Cockpit] Warning: SQLite state.vscdb injection error", "err", stateDBErr)
	}

	// Apply Keychain, Jetski token file, relaunch IDE and verify with Language Server.
	// Bump AccountEpoch & invalidate quota cache both BEFORE and AFTER relaunch so concurrent
	// pre-switch reads during the 30s relaunch window cannot repopulate stale account data.
	BumpAccountEpoch()
	InvalidateQuotaCache()
	if err := applyLanguageServerOAuth(detail.ID); err != nil {
		if stateDBErr != nil && errors.Is(err, ErrSwitchVerificationMismatch) {
			slog.Warn("[Cockpit] Live verification mismatch after state.vscdb injection error", "state_db_err", stateDBErr)
		}
		return true, fmt.Errorf("apply language server oauth and relaunch: %w", err)
	}
	BumpAccountEpoch()
	InvalidateQuotaCache()

	slog.Info(fmt.Sprintf("[Cockpit] Direct native switch completed successfully for %s", logx.MaskEmail(detail.Email)))
	return true, nil
}

// SwitchAccount switches active account via the active account backend
// (Cockpit Tools direct local storage / WS fallback, or Power Tools OS credential vault).
func SwitchAccount(accountID string) (err error) {
	if config.StrictAntigravityDataDirEnabled() {
		return ErrSwitchProfileIsolated
	}
	if IsAccountBackendDisabled() {
		return ErrAccountBackendDisabled
	}
	if ConfiguredAccountBackendMode() == AccountBackendModePowerTools || ActiveAccountBackendKind() == BackendPowerTools {
		return switchAccountViaPowerTools(accountID)
	}
	return switchAccountViaCockpit(accountID)
}

func switchAccountViaCockpit(accountID string) (err error) {
	if config.StrictAntigravityDataDirEnabled() {
		return ErrSwitchProfileIsolated
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return errors.New("account_id is required")
	}

	switchMu.Lock()
	defer switchMu.Unlock()
	defer clearStoppedLinuxServices()
	clearSwitchRelaunchAppPath()
	defer clearSwitchRelaunchAppPath()

	// If accountID is an email or alias, resolve it to canonical UUID in accounts.json
	if resolved, rErr := ResolveAccountID(accountID); rErr == nil && resolved != "" {
		accountID = resolved
	}

	// Verify the host session can relaunch desktop windows BEFORE quitting Antigravity,
	// mutating Cockpit Tools config, or writing credentials/SQLite registries.
	if err := preSwitchLaunchCheckFn(); err != nil {
		return fmt.Errorf("relaunch pre-flight check: %w", err)
	}

	prevBindID := getLegacyBindAccount()
	defer func() {
		if err != nil && prevBindID != "" && prevBindID != accountID {
			syncLegacyBindAccount(prevBindID)
			slog.Warn(fmt.Sprintf("[Cockpit] SwitchAccount failed; rolled back antigravity_legacy_instances bindAccountId to %s", prevBindID))
		}
	}()

	// Fast path: Direct local native switch without Cockpit Tools desktop process
	if handled, sErr := switchAccountDirect(accountID); handled {
		if sErr != nil {
			return sErr
		}
		return nil
	}

	// Fallback path: WebSocket switch via running Cockpit Tools desktop process.
	// Verify Cockpit WS availability BEFORE aligning config or quitting Antigravity,
	// then run EnsureCockpitAntigravityConfig BEFORE dialing the WS so any Cockpit Tools
	// restart reloads config cleanly without severing our switch socket after quitting the IDE.
	serverInfo, err := GetCockpitServerInfo()
	if err != nil {
		return fmt.Errorf("%w: cannot connect to Cockpit Tools: %v", ErrSwitchCockpitWSUnavailable, err)
	}

	// Auto-align Cockpit config only on the legacy WS fallback path to prevent APP_PATH_NOT_FOUND.
	if restarted, _ := ensureCockpitAntigravityConfigInternal(); restarted {
		InvalidatePortCache()
		deadline := time.Now().Add(6 * time.Second)
		for {
			if freshInfo, rErr := GetCockpitServerInfo(); rErr == nil && freshInfo != nil && freshInfo.WsPort > 0 {
				serverInfo = freshInfo
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("%w: Cockpit Tools did not recover after config reload restart", ErrSwitchCockpitWSUnavailable)
			}
			time.Sleep(250 * time.Millisecond)
		}
	}

	wsURL := url.URL{
		Scheme: "ws",
		Host:   fmt.Sprintf("127.0.0.1:%d", serverInfo.WsPort),
		Path:   "/",
	}

	dialer := websocket.Dialer{
		HandshakeTimeout: 3 * time.Second,
	}

	conn, _, err := dialer.Dial(wsURL.String(), nil)
	if err != nil {
		return fmt.Errorf("%w: failed to connect to Cockpit Tools ws (%s): %v", ErrSwitchCockpitWSUnavailable, wsURL.String(), err)
	}
	defer conn.Close()
	conn.SetReadLimit(cockpitWSReadLimitBytes)

	if err = quitAntigravityBeforeSwitch(); err != nil {
		return fmt.Errorf("quit Antigravity before switch: %w", err)
	}
	prepareAntigravityProfileForSwitch(accountID)
	afterProfilePrepare()

	reqID := generateRequestID()
	reqPayload, _ := json.Marshal(switchAccountPayload{
		RequestID:          reqID,
		AccountID:          accountID,
		AuthToken:          serverInfo.AuthToken,
		RuntimeTarget:      "antigravity",
		RuntimeTargetCamel: "antigravity",
	})

	switchReq := wsMessage{
		Type:    "request.switch_account",
		Payload: reqPayload,
	}

	reqBytes, err := json.Marshal(switchReq)
	if err != nil {
		return fmt.Errorf("failed to marshal switch request: %w", err)
	}

	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, reqBytes); err != nil {
		return fmt.Errorf("failed to send switch request: %w", err)
	}
	slog.Info(fmt.Sprintf("[Cockpit] Sent request.switch_account account_id=%s runtime_target=antigravity", accountID))

	// Token refresh + inject + relaunch commonly takes >6s.
	deadline := time.Now().Add(90 * time.Second)
	_ = conn.SetReadDeadline(deadline)

	var lastErr string
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			if lastErr != "" {
				return errors.New(lastErr)
			}
			return fmt.Errorf("read from Cockpit Tools timed out or failed: %w", err)
		}

		var msg wsMessage
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}

		switch msg.Type {
		case "event.account_switched":
			var p eventAccountSwitchedPayload
			_ = json.Unmarshal(msg.Payload, &p)
			if p.AccountID == accountID || (p.Email != "" && strings.EqualFold(p.Email, accountID)) {
				BumpAccountEpoch()
				InvalidateQuotaCache()
				err := applyLanguageServerOAuth(accountID)
				BumpAccountEpoch()
				InvalidateQuotaCache()
				return err
			}
		case "response.success":
			var p responseSuccessPayload
			_ = json.Unmarshal(msg.Payload, &p)
			if p.RequestID == reqID {
				BumpAccountEpoch()
				InvalidateQuotaCache()
				err := applyLanguageServerOAuth(accountID)
				BumpAccountEpoch()
				InvalidateQuotaCache()
				return err
			}
		case "event.switch_error":
			var p eventSwitchErrorPayload
			_ = json.Unmarshal(msg.Payload, &p)
			if p.Message != "" {
				lastErr = p.Message
			}
		case "response.error":
			var p responseErrorPayload
			_ = json.Unmarshal(msg.Payload, &p)
			if p.RequestID == reqID && p.Error != "" {
				return errors.New(p.Error)
			}
		}
	}
}

func fetchAccountOAuth(accountID string) (*parsedOAuth, error) {
	// Fast path: direct from local storage without connecting to WebSocket
	detail, dErr := DecryptAccountDetail(accountID)
	if dErr == nil && detail != nil && detail.Token.RefreshToken != "" {
		freshTok, refreshed, _ := EnsureFreshToken(&detail.Token)
		if refreshed {
			detail.Token = *freshTok
			_ = SaveAccountDetail(detail)
		}
		exp := time.Now().Add(50 * time.Minute)
		if freshTok.ExpiryTimestamp > 0 {
			exp = time.Unix(freshTok.ExpiryTimestamp, 0)
		}
		isGCP := false
		if freshTok.IsGCPToS != nil {
			isGCP = *freshTok.IsGCPToS
		}
		authMeta := classifyCockpitTokenAuth(freshTok.OAuthClientKey, freshTok.IDToken, freshTok.IsGCPToS, freshTok.GrantedScopes, false)
		return &parsedOAuth{
			AccessToken:  freshTok.AccessToken,
			RefreshToken: freshTok.RefreshToken,
			IDToken:      freshTok.IDToken,
			Email:        strings.ToLower(strings.TrimSpace(detail.Email)),
			Expiry:       exp,
			ExpiresIn:    freshTok.ExpiresIn,
			IsGCPToS:     &isGCP,
			AuthMethod:   authMeta.AuthMethod,
			Scope:        authMeta.Scope,
			Unified:      authMeta.Unified,
		}, nil
	}
	if dErr != nil && !errors.Is(dErr, os.ErrNotExist) {
		slog.Warn("[Cockpit] Local encrypted account decrypt failed in fetchAccountOAuth; falling back to Cockpit Tools WS", "account_id", logx.MaskEmail(accountID), "err", dErr)
	}

	serverInfo, err := GetCockpitServerInfo()
	if err != nil {
		return nil, err
	}
	wsURL := url.URL{Scheme: "ws", Host: fmt.Sprintf("127.0.0.1:%d", serverInfo.WsPort), Path: "/"}
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	conn, _, err := dialer.Dial(wsURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("cockpit ws for tokens: %w", err)
	}
	defer conn.Close()
	conn.SetReadLimit(cockpitWSReadLimitBytes)
	reqID := generateRequestID()
	payload, _ := json.Marshal(map[string]string{
		"request_id": reqID,
		"auth_token": serverInfo.AuthToken,
	})
	msg, _ := json.Marshal(wsMessage{Type: "request.get_accounts_with_tokens", Payload: payload})
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return nil, fmt.Errorf("read accounts_with_tokens: %w", err)
		}
		var envelope wsMessage
		if json.Unmarshal(raw, &envelope) != nil {
			continue
		}
		if envelope.Type == "response.error" {
			var errPayload responseErrorPayload
			if json.Unmarshal(envelope.Payload, &errPayload) == nil && (errPayload.RequestID == "" || errPayload.RequestID == reqID) {
				errMsg := strings.TrimSpace(errPayload.Error)
				if errMsg == "" {
					errMsg = "cockpit tools rejected get_accounts_with_tokens"
				}
				return nil, errors.New(errMsg)
			}
			continue
		}
		if envelope.Type != "response.accounts_with_tokens" {
			continue
		}
		var p accountsWithTokensPayload
		if json.Unmarshal(envelope.Payload, &p) != nil {
			return nil, fmt.Errorf("parse accounts_with_tokens payload")
		}
		if p.RequestID != reqID {
			continue
		}
		want := strings.TrimSpace(accountID)
		for _, acc := range p.Accounts {
			if acc.ID != want && !strings.EqualFold(acc.Email, want) {
				continue
			}
			if acc.AccessToken == "" || acc.RefreshToken == "" {
				return nil, fmt.Errorf("account %s missing tokens", acc.Email)
			}
			exp := time.Now().Add(50 * time.Minute)
			if acc.ExpiresAt > 0 {
				exp = time.Unix(acc.ExpiresAt, 0)
			}
			var isGCP *bool
			if acc.IsGCPToS != nil {
				v := *acc.IsGCPToS
				isGCP = &v
			}
			scopes := []string(acc.GrantedScopes)
			if len(scopes) == 0 && strings.TrimSpace(acc.Scope) != "" {
				scopes = strings.Fields(acc.Scope)
			}
			// Cockpit Tools' WS response.accounts_with_tokens omits oauth_client_key, id_token,
			// is_gcp_tos, granted_scopes, and unified. Track when auth metadata is absent so
			// post-WS relaunch never blindly clobbers a Cockpit-written unified session slot.
			metadataIncomplete := strings.TrimSpace(acc.OAuthClientKey) == "" &&
				strings.TrimSpace(acc.IDToken) == "" &&
				acc.IsGCPToS == nil &&
				len(scopes) == 0 &&
				!acc.Unified
			authMeta := classifyCockpitTokenAuth(acc.OAuthClientKey, acc.IDToken, isGCP, scopes, acc.Unified)
			return &parsedOAuth{
				AccessToken:            acc.AccessToken,
				RefreshToken:           acc.RefreshToken,
				IDToken:                acc.IDToken,
				Email:                  strings.ToLower(strings.TrimSpace(acc.Email)),
				Expiry:                 exp,
				IsGCPToS:               isGCP,
				AuthMethod:             authMeta.AuthMethod,
				Scope:                  authMeta.Scope,
				Unified:                authMeta.Unified,
				AuthMetadataIncomplete: metadataIncomplete,
			}, nil
		}
		return nil, fmt.Errorf("account %s not in cockpit token list", accountID)
	}
}

type wsAutomationRequest struct {
	Version   uint32              `json:"version"`
	RequestID string              `json:"requestId"`
	AuthToken string              `json:"authToken"`
	Command   wsAutomationCommand `json:"command"`
}

type wsAutomationCommand struct {
	Operation string `json:"operation"`
	Platform  string `json:"platform"`
	AccountID string `json:"accountId"`
	Refresh   bool   `json:"refresh"`
}

type wsAutomationEnvelope struct {
	Type    string              `json:"type"`
	Payload wsAutomationRequest `json:"payload"`
}

type wsAutomationReply struct {
	Version   uint32          `json:"version"`
	RequestID string          `json:"requestId"`
	Status    string          `json:"status"`
	Code      string          `json:"code,omitempty"`
	Message   string          `json:"message,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
}

// RefreshBackupAccountsViaWS asks the running Cockpit Tools desktop process (v1.5+)
// to serially refresh quota only for eligible backup accounts via its local WebSocket
// automation protocol (`request.automation` -> `operation: "quota", refresh: true`).
//
// Benefits:
//   - Works even when the user sets Cockpit Tools `auto_refresh_minutes = -1` (disabled).
//   - Never touches the current active account (mgy reads the active account directly from local LS).
//   - Never triggers refreshes for unrelated platforms (Codex/Kiro/etc.).
//   - Reuses Cockpit Tools' own up-to-date Antigravity request stack instead of direct mgy calls.
//
// Returns (refreshedCount, automationSupported, err).
var (
	refreshBackupAccountsViaWS    = refreshBackupAccountsViaWSImpl
	wsAutomationPerAccountTimeout = 40 * time.Second
)

func dialCockpitAutomationWS(wsURL string) (*websocket.Conn, error) {
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	conn.SetReadLimit(cockpitWSReadLimitBytes)
	return conn, nil
}

func refreshBackupAccountsViaWSImpl(backupIDs []string) (int, bool, error) {
	if len(backupIDs) == 0 {
		return 0, true, nil
	}
	serverInfo, err := GetCockpitServerInfo()
	if err != nil || serverInfo == nil || serverInfo.WsPort <= 0 {
		return 0, false, fmt.Errorf("cockpit ws unavailable: %w", err)
	}
	if serverInfo.AutomationVersion < 1 {
		return 0, false, nil
	}
	if strings.TrimSpace(serverInfo.AuthToken) == "" {
		return 0, true, fmt.Errorf("cockpit server.json missing auth_token for automation")
	}

	wsURL := url.URL{
		Scheme: "ws",
		Host:   fmt.Sprintf("127.0.0.1:%d", serverInfo.WsPort),
		Path:   "/",
	}
	conn, err := dialCockpitAutomationWS(wsURL.String())
	if err != nil {
		return 0, false, fmt.Errorf("connect cockpit ws (%s): %w", wsURL.String(), err)
	}
	defer func() {
		if conn != nil {
			_ = conn.Close()
		}
	}()

	refreshed := 0
	var lastErr error
	for _, accountID := range backupIDs {
		if conn == nil {
			reconn, dErr := dialCockpitAutomationWS(wsURL.String())
			if dErr != nil {
				lastErr = fmt.Errorf("reconnect cockpit ws (%s): %w", wsURL.String(), dErr)
				break
			}
			conn = reconn
		}

		reqID := generateRequestID()
		env := wsAutomationEnvelope{
			Type: "request.automation",
			Payload: wsAutomationRequest{
				Version:   1,
				RequestID: reqID,
				AuthToken: serverInfo.AuthToken,
				Command: wsAutomationCommand{
					Operation: "quota",
					Platform:  "antigravity",
					AccountID: accountID,
					Refresh:   true,
				},
			},
		}
		rawReq, mErr := json.Marshal(env)
		if mErr != nil {
			lastErr = mErr
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if wErr := conn.WriteMessage(websocket.TextMessage, rawReq); wErr != nil {
			_ = conn.Close()
			conn = nil
			reconn, dErr := dialCockpitAutomationWS(wsURL.String())
			if dErr != nil {
				lastErr = fmt.Errorf("write automation quota request: %w", wErr)
				break
			}
			conn = reconn
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if wErr2 := conn.WriteMessage(websocket.TextMessage, rawReq); wErr2 != nil {
				_ = conn.Close()
				conn = nil
				lastErr = fmt.Errorf("write automation quota request for %s: %w", accountID, wErr2)
				continue
			}
		}

		timeout := wsAutomationPerAccountTimeout
		if timeout <= 0 {
			timeout = 40 * time.Second
		}
		deadline := time.Now().Add(timeout)
		_ = conn.SetReadDeadline(deadline)
		gotReply := false
		for !gotReply {
			_, rawMsg, rErr := conn.ReadMessage()
			if rErr != nil {
				// Single-account timeout or socket reset: close this connection so late replies
				// cannot bleed into the next account, then continue refreshing remaining backups.
				lastErr = fmt.Errorf("read automation quota reply for %s: %w", accountID, rErr)
				slog.Warn("[Cockpit] Backup account refresh timed out or disconnected via WS automation; continuing remaining backups", "account_id", accountID, "err", rErr)
				_ = conn.Close()
				conn = nil
				break
			}
			var msg wsMessage
			if json.Unmarshal(rawMsg, &msg) != nil || msg.Type != "response.automation" {
				continue
			}
			var reply wsAutomationReply
			if json.Unmarshal(msg.Payload, &reply) != nil || reply.RequestID != reqID {
				continue
			}
			gotReply = true
			if reply.Status == "ok" {
				refreshed++
				break
			}
			if reply.Code == "unauthorized" || reply.Code == "version_mismatch" {
				return refreshed, true, fmt.Errorf("cockpit automation %s: %s", reply.Code, reply.Message)
			}
			lastErr = fmt.Errorf("cockpit automation quota refresh failed for %s (%s): %s", accountID, reply.Code, reply.Message)
			slog.Warn("[Cockpit] Backup account refresh failed via WS automation", "account_id", accountID, "code", reply.Code, "msg", reply.Message)
		}
	}

	if refreshed == 0 && lastErr != nil {
		return 0, true, lastErr
	}
	return refreshed, true, nil
}
