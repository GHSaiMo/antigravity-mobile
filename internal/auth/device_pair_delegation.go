package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/e2ee"
)

const (
	// EnvAllowMobilePairDelegation controls whether root paired mobile devices (iOS/Android)
	// may issue short-lived one-time pairing codes for additional devices. Enabled by default.
	EnvAllowMobilePairDelegation = "MGY_ALLOW_MOBILE_PAIR_DELEGATION"

	maxDelegatedWaitSeconds = 25
)

type pairingSessionArtifacts struct {
	URI       string
	WebURL    string
	HostName  string
	Endpoints []EndpointInfo
}

// IsMobilePairDelegationEnabled reports whether mobile-delegated pairing is enabled on this gateway.
func IsMobilePairDelegationEnabled() bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(EnvAllowMobilePairDelegation)))
	switch raw {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

func isAllowedDelegationPlatform(platform string) bool {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "ios", "ipados", "ipad", "android":
		return true
	default:
		return false
	}
}

// CanDeviceDelegatePairing reports whether dev is eligible to issue mobile-delegated
// pairing codes under current host policy (enabled, allowed mobile platform, root
// depth = 0, genuine paired device).
func CanDeviceDelegatePairing(dev *PairedDevice) bool {
	if dev == nil || !IsMobilePairDelegationEnabled() {
		return false
	}
	if dev.DeviceID == "" || strings.HasPrefix(dev.DeviceID, "lan-") ||
		strings.HasPrefix(dev.DeviceID, GuestDevicePrefix) || dev.DeviceID == "admin-local" {
		return false
	}
	if !isAllowedDelegationPlatform(dev.Platform) {
		return false
	}
	return strings.TrimSpace(dev.IssuedByDeviceID) == ""
}

// CanRequestDelegatePairing reports whether r is authenticated by a root mobile device
// eligible to issue delegated pairing sessions via /api/v1/auth/device-pair-session.
// It validates the explicit Bearer device token directly (mirroring authenticateDelegationIssuer),
// so paired mobile apps receive an accurate capability signal even under TrustLAN or localhost.
func (h *AuthHandler) CanRequestDelegatePairing(r *http.Request) bool {
	if h == nil || h.store == nil || r == nil || !IsMobilePairDelegationEnabled() {
		return false
	}
	tok := BearerToken(r)
	if tok == "" || strings.HasPrefix(tok, GuestTokenPrefix) {
		return false
	}
	if adminTok := strings.TrimSpace(GetAdminToken()); adminTok != "" && ConstantTimeTokenEquals(tok, adminTok) {
		return false
	}
	dev, ok := h.store.ValidateToken(tok)
	if !ok || dev == nil {
		return false
	}
	if e2eeDevID := e2ee.DecryptedDeviceID(r.Context()); e2eeDevID != "" && e2eeDevID != dev.DeviceID {
		return false
	}
	return CanDeviceDelegatePairing(dev)
}

func (h *AuthHandler) buildPairingSessionArtifacts(session *PairingSession) pairingSessionArtifacts {
	lanHost := h.resolveLANHost()
	h.mu.RLock()
	primaryHost := h.host
	port := h.port
	localHTTPPort := h.localHTTPPort
	ssl := h.ssl
	cfURL := h.cfURL
	origDDNSHost := h.ddnsHost
	origRelayURL := h.relayURL
	relayCloudURL := h.relayCloudURL
	nativeTLSPort := h.nativeTLSPort
	gwName := h.gatewayName
	h.mu.RUnlock()
	if isPlaceholderCustomMgyURL(cfURL) {
		cfURL = ""
	}
	relayHost := parseRelayHostname(origRelayURL, cfURL)

	var ddnsHost string
	var lanPort int
	if cfURL != "" {
		if u, err := url.Parse(cfURL); err == nil && u.Hostname() != "" {
			if localHTTPPort > 0 {
				lanPort = localHTTPPort
			} else if !ssl && port > 0 {
				lanPort = port
			}
			primaryHost = u.Hostname()
			port = 443
			ssl = true
			if u.Port() != "" {
				if p, err := strconv.Atoi(u.Port()); err == nil {
					port = p
				}
			}
			// Retain LAN host for dual-routing URI so mobile can pair over Wi-Fi or cloud tunnel.
			relayHost = ""
			ddnsHost = ""
			if origDDNSHost != "" {
				if dHost, dPort, dSSL, _, ok := ResolveCustomDomainEndpoint(origDDNSHost, lanPort, false, nativeTLSPort); ok && dSSL && !strings.EqualFold(dHost, primaryHost) {
					ddnsHost = formatCustomDomainParam(dHost, dPort, dSSL)
				}
			}
		}
	} else if ssl {
		// Cert is issued for DDNS_HOST only; IP literals fail iOS ATS/trust.
		lanHost = ""
		ddnsHost = origDDNSHost
	} else if origDDNSHost != "" {
		// Custom domain / DDNS fronting local HTTP gateway (e.g. reverse proxy on 443 or native TLS on 58943):
		// promote the public HTTPS domain to primary host while keeping LAN as a fast Wi-Fi candidate.
		if dHost, dPort, dSSL, _, ok := ResolveCustomDomainEndpoint(origDDNSHost, port, ssl, nativeTLSPort); ok && dSSL {
			if localHTTPPort > 0 {
				lanPort = localHTTPPort
			} else {
				lanPort = port
			}
			primaryHost = dHost
			port = dPort
			ssl = true
			ddnsHost = ""
		} else {
			ddnsHost = origDDNSHost
		}
	}

	uri := GenerateMultiHostPairingURI(MultiHostPairingParams{
		PrimaryHost: primaryHost,
		Port:        port,
		Code:        session.Code,
		SSL:         ssl,
		LANHost:     lanHost,
		LANPort:     lanPort,
		DDNSHost:    ddnsHost,
		RelayHost:   relayHost,
		E2EEPubKey:  h.E2EEPubKey(),
	})

	webURL := resolveDelegatedWebURL(origRelayURL, relayCloudURL, cfURL, origDDNSHost, port, ssl, nativeTLSPort, lanHost, lanPort)
	return pairingSessionArtifacts{
		URI:       uri,
		WebURL:    webURL,
		HostName:  gwName,
		Endpoints: h.GetEndpointsForDevice(h.E2EEPubKey() != ""),
	}
}

func resolveDelegatedWebURL(origRelayURL, relayCloudURL, cfURL, origDDNSHost string, port int, ssl bool, nativeTLSPort int, lanHost string, lanPort int) string {
	// Prefer a public HTTPS relay/tunnel/custom-domain origin so remote desktop browsers can open it directly.
	for _, raw := range []string{origRelayURL, relayCloudURL, cfURL} {
		trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
		if trimmed == "" || isPlaceholderCustomMgyURL(trimmed) {
			continue
		}
		if u, err := url.Parse(trimmed); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" {
			return u.Scheme + "://" + u.Host
		}
	}
	if origDDNSHost != "" {
		if dHost, dPort, dSSL, _, ok := ResolveCustomDomainEndpoint(origDDNSHost, port, ssl, nativeTLSPort); ok && dHost != "" {
			scheme := "http"
			if dSSL {
				scheme = "https"
			}
			if (dSSL && dPort == 443) || (!dSSL && dPort == 80) || dPort <= 0 {
				return scheme + "://" + dHost
			}
			return scheme + "://" + dHost + ":" + strconv.Itoa(dPort)
		}
	}
	if lanHost != "" {
		p := lanPort
		if p <= 0 {
			p = port
		}
		if p > 0 && p != 80 {
			return "http://" + lanHost + ":" + strconv.Itoa(p)
		}
		return "http://" + lanHost
	}
	return ""
}

// authenticateDelegationIssuer enforces defense-in-depth identity, platform, and delegation-depth
// gates for /api/v1/auth/device-pair-session endpoints.
func (h *AuthHandler) authenticateDelegationIssuer(w http.ResponseWriter, r *http.Request) (*PairedDevice, bool) {
	// Require explicit Authorization: Bearer <device_token> — never cookies, query tokens,
	// TrustLAN implicit identities, admin_token, or guest share tokens.
	tok := BearerToken(r)
	if tok == "" {
		auditWarn("AUTH_FAILURE", "action", "mobile_pair_delegation", "reason", "bearer_token_required", "ip", CleanIP(r.RemoteAddr))
		writeAuthJSONError(w, r, http.StatusUnauthorized, "unauthorized", "api.err.unauthorized")
		return nil, false
	}
	if adminTok := strings.TrimSpace(GetAdminToken()); adminTok != "" && ConstantTimeTokenEquals(tok, adminTok) {
		auditWarn("AUTH_FAILURE", "action", "mobile_pair_delegation", "reason", "admin_token_not_allowed", "ip", CleanIP(r.RemoteAddr))
		w.Header().Set("X-Mgy-Error", "invalid_auth")
		writeAuthJSONError(w, r, http.StatusUnauthorized, "invalid_token", "api.err.invalid_token")
		return nil, false
	}
	if strings.HasPrefix(tok, GuestTokenPrefix) {
		auditWarn("AUTH_FAILURE", "action", "mobile_pair_delegation", "reason", "guest_token_rejected", "ip", CleanIP(r.RemoteAddr))
		writeAuthJSONError(w, r, http.StatusForbidden, "guest_token_restricted", "api.err.guest_token_restricted")
		return nil, false
	}

	dev, ok := h.store.ValidateToken(tok)
	if !ok || dev == nil {
		auditWarn("AUTH_FAILURE", "action", "mobile_pair_delegation", "reason", "invalid_token", "ip", CleanIP(r.RemoteAddr))
		w.Header().Set("X-Mgy-Error", "invalid_auth")
		writeAuthJSONError(w, r, http.StatusUnauthorized, "invalid_token", "api.err.invalid_token")
		return nil, false
	}

	if strings.HasPrefix(dev.DeviceID, "lan-") || strings.HasPrefix(dev.DeviceID, GuestDevicePrefix) || dev.DeviceID == "admin-local" {
		auditWarn("AUTH_FAILURE", "action", "mobile_pair_delegation", "reason", "non_paired_device_rejected", "device_id", dev.DeviceID, "ip", CleanIP(r.RemoteAddr))
		writeAuthJSONError(w, r, http.StatusForbidden, "delegation_platform_forbidden", "api.err.delegation_platform_forbidden")
		return nil, false
	}

	if e2eeDevID := e2ee.DecryptedDeviceID(r.Context()); e2eeDevID != "" && e2eeDevID != dev.DeviceID {
		auditWarn("AUTH_FAILURE", "action", "mobile_pair_delegation", "reason", "e2ee_device_mismatch", "e2ee_device", e2eeDevID, "auth_device", dev.DeviceID, "ip", CleanIP(r.RemoteAddr))
		w.Header().Set("X-Mgy-Error", "invalid_auth")
		writeAuthJSONError(w, r, http.StatusUnauthorized, "e2ee_device_mismatch", "api.err.e2ee_device_mismatch")
		return nil, false
	}

	if !IsMobilePairDelegationEnabled() {
		auditWarn("DELEGATION_DENIED", "reason", "disabled_by_host", "device_id", dev.DeviceID, "ip", CleanIP(r.RemoteAddr))
		writeAuthJSONError(w, r, http.StatusForbidden, "delegation_disabled", "api.err.delegation_disabled")
		return nil, false
	}

	if !isAllowedDelegationPlatform(dev.Platform) {
		auditWarn("DELEGATION_DENIED", "reason", "platform_forbidden", "device_id", dev.DeviceID, "platform", dev.Platform, "ip", CleanIP(r.RemoteAddr))
		writeAuthJSONError(w, r, http.StatusForbidden, "delegation_platform_forbidden", "api.err.delegation_platform_forbidden")
		return nil, false
	}

	// Enforce delegation depth = 1: only root mobile devices paired directly with the desktop host may issue codes.
	if strings.TrimSpace(dev.IssuedByDeviceID) != "" {
		auditWarn("DELEGATION_DENIED", "reason", "depth_exceeded", "device_id", dev.DeviceID, "issued_by", dev.IssuedByDeviceID, "ip", CleanIP(r.RemoteAddr))
		writeAuthJSONError(w, r, http.StatusForbidden, "delegation_depth_exceeded", "api.err.delegation_depth_exceeded")
		return nil, false
	}

	return dev, true
}

// HandleDevicePairSession handles:
//   - POST   /api/v1/auth/device-pair-session
//   - GET    /api/v1/auth/device-pair-session/{session_id}[?wait=0..25]
//   - DELETE /api/v1/auth/device-pair-session/{session_id}
//   - POST   /api/v1/auth/device-pair-session/{session_id}/revoke-device
func (h *AuthHandler) HandleDevicePairSession(w http.ResponseWriter, r *http.Request) {
	setJSONReadDeadline(w)
	w.Header().Set("Cache-Control", "no-store")

	issuer, ok := h.authenticateDelegationIssuer(w, r)
	if !ok {
		return
	}

	path := r.URL.Path
	const basePath = "/api/v1/auth/device-pair-session"
	if path == basePath || path == basePath+"/" {
		if r.Method != http.MethodPost {
			writeAuthJSONError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
			return
		}
		h.handleCreateDelegatedPairSession(w, r, issuer)
		return
	}

	rest, hasPrefix := strings.CutPrefix(path, basePath+"/")
	if !hasPrefix || rest == "" {
		writeAuthJSONError(w, r, http.StatusNotFound, "session_not_found", "api.err.session_not_found")
		return
	}
	parts := strings.Split(strings.TrimSuffix(rest, "/"), "/")
	sessionID := strings.TrimSpace(parts[0])
	if sessionID == "" || strings.ContainsAny(sessionID, "/\\") {
		writeAuthJSONError(w, r, http.StatusNotFound, "session_not_found", "api.err.session_not_found")
		return
	}

	if len(parts) == 2 && parts[1] == "revoke-device" {
		if r.Method != http.MethodPost {
			writeAuthJSONError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
			return
		}
		h.handleRevokeDelegatedDevice(w, r, issuer, sessionID)
		return
	}

	if len(parts) != 1 {
		writeAuthJSONError(w, r, http.StatusNotFound, "session_not_found", "api.err.session_not_found")
		return
	}

	switch r.Method {
	case http.MethodGet:
		h.handleGetDelegatedPairSession(w, r, issuer, sessionID)
	case http.MethodDelete:
		h.handleCancelDelegatedPairSession(w, r, issuer, sessionID)
	default:
		writeAuthJSONError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
	}
}

func (h *AuthHandler) handleCreateDelegatedPairSession(w http.ResponseWriter, r *http.Request, issuer *PairedDevice) {
	if h.delegatedSessionLimiter != nil {
		if !h.delegatedSessionLimiter.Allow("delegpair:min:"+issuer.DeviceID, 3, time.Minute) ||
			!h.delegatedSessionLimiter.Allow("delegpair:hr:"+issuer.DeviceID, 10, time.Hour) {
			auditWarn("RATE_LIMIT", "action", "mobile_pair_session", "device_id", issuer.DeviceID, "ip", CleanIP(r.RemoteAddr))
			w.Header().Set("Retry-After", "60")
			writeAuthJSONError(w, r, http.StatusTooManyRequests, "too_many_pairing_sessions", "api.err.too_many_pairing_sessions")
			return
		}
	}

	session, err := h.pairingMgr.GenerateDelegatedSession(DelegatedPairingTTL, issuer.DeviceID, issuer.DeviceName)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	artifacts := h.buildPairingSessionArtifacts(session)
	auditInfo("MOBILE_PAIR_SESSION_CREATED",
		"session_id", session.SessionID,
		"issuer_device_id", issuer.DeviceID,
		"issuer_device_name", issuer.DeviceName,
		"issuer_platform", issuer.Platform,
		"expires_at", session.ExpiresAt.UTC().Format(time.RFC3339),
		"ip", CleanIP(r.RemoteAddr))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"session_id":  session.SessionID,
		"code":        session.Code,
		"uri":         artifacts.URI,
		"web_url":     artifacts.WebURL,
		"host_name":   artifacts.HostName,
		"expires_at":  session.ExpiresAt.UTC(),
		"ttl_seconds": int(DelegatedPairingTTL.Seconds()),
		"endpoints":   artifacts.Endpoints,
	})
}

func (h *AuthHandler) handleGetDelegatedPairSession(w http.ResponseWriter, r *http.Request, issuer *PairedDevice, sessionID string) {
	waitSec := 0
	if rawWait := strings.TrimSpace(r.URL.Query().Get("wait")); rawWait != "" {
		if parsed, err := strconv.Atoi(rawWait); err == nil && parsed > 0 {
			if parsed > maxDelegatedWaitSeconds {
				parsed = maxDelegatedWaitSeconds
			}
			waitSec = parsed
		}
	}

	var outcome PairingSessionOutcome
	var found bool
	if waitSec > 0 {
		waitCtx, cancel := context.WithTimeout(r.Context(), time.Duration(waitSec)*time.Second)
		defer cancel()
		outcome, found = h.pairingMgr.WaitDelegatedSession(waitCtx, sessionID, issuer.DeviceID)
	} else {
		outcome, found = h.pairingMgr.GetDelegatedSessionOutcome(sessionID, issuer.DeviceID)
	}
	if !found {
		writeAuthJSONError(w, r, http.StatusNotFound, "session_not_found", "api.err.session_not_found")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(outcome)
}

func (h *AuthHandler) handleCancelDelegatedPairSession(w http.ResponseWriter, r *http.Request, issuer *PairedDevice, sessionID string) {
	found, canceled := h.pairingMgr.CancelDelegatedSession(sessionID, issuer.DeviceID)
	if !found {
		writeAuthJSONError(w, r, http.StatusNotFound, "session_not_found", "api.err.session_not_found")
		return
	}
	if canceled {
		auditInfo("MOBILE_PAIR_SESSION_CANCELED",
			"session_id", sessionID,
			"issuer_device_id", issuer.DeviceID,
			"ip", CleanIP(r.RemoteAddr))
	}
	outcome, _ := h.pairingMgr.GetDelegatedSessionOutcome(sessionID, issuer.DeviceID)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"session_id": sessionID,
		"canceled":   canceled,
		"status":     outcome.Status,
	})
}

func (h *AuthHandler) handleRevokeDelegatedDevice(w http.ResponseWriter, r *http.Request, issuer *PairedDevice, sessionID string) {
	targetDeviceID, errCode := h.pairingMgr.LookupDelegatedPairedDeviceForRevoke(sessionID, issuer.DeviceID, DelegatedRevokeWindow)
	switch errCode {
	case "not_found":
		writeAuthJSONError(w, r, http.StatusNotFound, "session_not_found", "api.err.session_not_found")
		return
	case "not_paired":
		writeAuthJSONError(w, r, http.StatusConflict, "session_not_paired", "api.err.session_not_found")
		return
	case "window_expired":
		writeAuthJSONError(w, r, http.StatusForbidden, "revoke_window_expired", "api.err.revoke_window_expired")
		return
	case "already_revoked":
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":     "revoked",
			"session_id": sessionID,
			"device_id":  targetDeviceID,
		})
		return
	}

	// Never allow self-revocation through the delegated revoke route.
	if targetDeviceID == "" || targetDeviceID == issuer.DeviceID {
		writeAuthJSONError(w, r, http.StatusForbidden, "cannot_unpair_other", "api.err.cannot_unpair_other")
		return
	}

	if err := h.store.RemoveDevice(targetDeviceID); err != nil && !errors.Is(err, ErrDeviceNotFound) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	h.pairingMgr.MarkSessionRevoked(sessionID)

	auditInfo("MOBILE_DELEGATED_DEVICE_REVOKED",
		"session_id", sessionID,
		"issuer_device_id", issuer.DeviceID,
		"revoked_device_id", targetDeviceID,
		"ip", CleanIP(r.RemoteAddr))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":     "revoked",
		"session_id": sessionID,
		"device_id":  targetDeviceID,
	})
}
