package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/i18n"
)

func writeAuthJSONError(w http.ResponseWriter, r *http.Request, status int, code, key string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"code":  code,
		"error": i18n.CatFor(resolveAuthRequestLang(r), key),
	})
}

// AuthPolicy controls loopback-trust, LAN trust, Hub inter-node auth, and AUTH_DISABLED.
// Zero value preserves historical local-dev behavior.
type AuthPolicy struct {
	TunnelEnabled     bool
	ListenLoopback    bool
	TrustLAN          bool
	HubTokenValidator func(token string) (string, bool)
}

type contextKey string

const (
	// DeviceContextKey is the context key for the authenticated PairedDevice.
	DeviceContextKey contextKey = "auth_device"
	// TokenSourceContextKey records which credential channel authenticated the request.
	TokenSourceContextKey contextKey = "auth_token_source"
)

// TokenSourceFromContext returns the TokenSource that authenticated the request, if any.
func TokenSourceFromContext(ctx context.Context) TokenSource {
	if ctx == nil {
		return TokenSourceNone
	}
	src, _ := ctx.Value(TokenSourceContextKey).(TokenSource)
	return src
}

// TokenSource identifies where an authentication token was extracted from.
type TokenSource int

const (
	TokenSourceNone TokenSource = iota
	TokenSourceBearer
	TokenSourceCookie
	TokenSourceQuery
)

// ExtractTokenWithSource retrieves the authentication token and its exact source,
// following strict precedence: Authorization Bearer > HttpOnly Cookie > deprecated URL query token.
func ExtractTokenWithSource(r *http.Request) (string, TokenSource) {
	if r == nil {
		return "", TokenSourceNone
	}
	// 1. Authorization: Bearer <token>
	if tok := BearerToken(r); tok != "" {
		return tok, TokenSourceBearer
	}

	// 2. Cookie (HttpOnly session cookie - C-1)
	if c, err := r.Cookie(DeviceCookieName); err == nil {
		if tok := strings.TrimSpace(c.Value); tok != "" {
			return tok, TokenSourceCookie
		}
	}

	// 3. [DEPRECATED / L-1] Query parameter (?auth_token=... or ?token=...)
	// Restricted strictly to:
	// - WebSocket upgrade requests (browsers cannot set headers on WebSocket connections)
	// - File/media raw download endpoints (e.g. <img> or file downloads where headers cannot be set)
	// Clients are strongly urged to migrate to short-lived WS tickets or HttpOnly Cookie.
	// Can be completely disabled via MULTIGRAVITY_DISABLE_QUERY_TOKEN=1 (M-4).
	if IsQueryTokenDisabled() {
		return "", TokenSourceNone
	}

	isWS := isWebSocketQueryAuthAllowed(r)
	isRawFile := isRawFileQueryAuthAllowed(r)
	if isWS || isRawFile {
		token := strings.TrimSpace(r.URL.Query().Get("auth_token"))
		if token == "" {
			token = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if token != "" {
			slog.Warn(fmt.Sprintf("⚠️  [Auth] 客户端 %s 在 URL Query 传递 Token (建议改用 Header 或 /ws-ticket)", ExtractClientIP(r)))
			return token, TokenSourceQuery
		}
	}

	return "", TokenSourceNone
}

// ExtractToken retrieves the bearer token from the Authorization header,
// or from query parameters for WebSocket upgrade and media download routes where custom headers cannot be set.
func ExtractToken(r *http.Request) string {
	tok, _ := ExtractTokenWithSource(r)
	return tok
}

// IsQueryTokenDisabled reports whether query string token authentication is disabled via environment variable (M-4).
func IsQueryTokenDisabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("MULTIGRAVITY_DISABLE_QUERY_TOKEN")))
	if v == "" {
		v = strings.ToLower(strings.TrimSpace(os.Getenv("DISABLE_QUERY_TOKEN")))
	}
	return v == "1" || v == "true" || v == "yes"
}

const (
	DeviceCookieName            = "agy_dt"
	SidecarSessionCookieName    = "agy_sidecar_st"
	DevPreviewSessionCookieName = "agy_devpreview_st"
)

// isDevPreviewProxyPath matches /gateway/dev-preview/<port> or /gateway/dev-preview/<port>/...
// strictly rejecting control endpoints such as /gateway/dev-preview/ports.
func isDevPreviewProxyPath(path string) bool {
	const prefix = "/gateway/dev-preview/"
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	rest := path[len(prefix):]
	if rest == "" {
		return false
	}
	portSeg := rest
	if idx := strings.IndexByte(rest, '/'); idx >= 0 {
		portSeg = rest[:idx]
	}
	if len(portSeg) == 0 || len(portSeg) > 5 {
		return false
	}
	for i := 0; i < len(portSeg); i++ {
		if portSeg[i] < '0' || portSeg[i] > '9' {
			return false
		}
	}
	return true
}

func isWhitelistedStaticOrProbePath(path string) bool {
	if !e2ee.IsCanonicalCleanPath(path) {
		return false
	}
	// Root and standard static web files
	if path == "/" || path == "/index.html" || path == "/share" || path == "/share.html" || path == "/desktop" || path == "/pwa" || path == "/onboarding" || path == "/manifest.json" || path == "/manifest-en.json" || path == "/manifest-ja.json" || path == "/manifest-zh-hant.json" || path == "/manifest-tr.json" || path == "/manifest-vi.json" || path == "/manifest-ko.json" || path == "/manifest-pt-br.json" || path == "/manifest-ru.json" || path == "/manifest-es.json" || path == "/manifest-de.json" || path == "/manifest-fr.json" || path == "/manifest-id.json" || path == "/manifest-th.json" || path == "/manifest-it.json" || path == "/manifest-pl.json" || path == "/manifest-ar.json" || path == "/manifest-uk.json" || path == "/manifest-he.json" || path == "/manifest-ms.json" ||
		path == "/sw.js" || path == "/style.css" || strings.HasPrefix(path, "/js/") || strings.HasPrefix(path, "/mgy-i18n/") || strings.HasPrefix(path, "/i18n/") ||
		path == "/mermaid.min.js" || path == "/favicon.ico" ||
		e2ee.IsSafeDesktopSPARoutePath(path) {
		return true
	}

	// Web directory and static assets (including read-only Desktop Workbench bundles so E2EE relay
	// browsers can load JS/CSS without plaintext auth cookies; HTML/CSRF/APIs remain authenticated)
	if strings.HasPrefix(path, "/web/") || strings.HasPrefix(path, "/icons/") ||
		strings.HasPrefix(path, "/symbols-icons/") || strings.HasPrefix(path, "/workers/") ||
		path == "/main.js" || path == "/jetbox.css" || path == "/compiled_tailwind.css" ||
		path == "/prism_bundle.js" || path == "/diff_worker.js" || path == "/audio_processor.js" ||
		path == "/icon.png" || path == "/antigravityCascadeDone.mp3" || path == "/antigravityActionRequired.mp3" ||
		path == "/gateway/desktop-bundle.js" {
		return true
	}

	// Public health probe and version info. /gateway/status, cascade touch/invalidate require a device token.
	if path == "/healthz" || path == "/readyz" || path == "/api/v1/version" {
		return true
	}

	return false
}

func isWhitelistedDevicePath(path string) bool {
	if !e2ee.IsCanonicalCleanPath(path) {
		return false
	}
	if path == "/api/v1/devices" || path == "/api/v1/devices/" {
		return true
	}
	if rest, ok := strings.CutPrefix(path, "/api/v1/devices/"); ok {
		return rest != "" && !strings.Contains(rest, "/")
	}
	return false
}

// IsWhitelistedPath checks if a request path may bypass authentication on its allowed HTTP methods.
// Callers in HTTP middleware should use IsWhitelistedRequest to enforce HTTP method restrictions.
func IsWhitelistedPath(path string) bool {
	if isWhitelistedStaticOrProbePath(path) {
		return true
	}

	// E2EE transport endpoints (authenticated cryptographically via AES-256-GCM + inner AuthMiddleware)
	if path == "/api/v1/e2ee/rpc" || path == "/api/v1/e2ee/pair" || path == "/api/v1/e2ee/ws" {
		return true
	}

	// Auth and device management endpoints (handled by AuthHandler / Hub / NodeAgent with their own strict permission & LAN checks)
	if path == "/api/v1/auth/pair" || path == "/api/v1/auth/unpair" || path == "/api/v1/auth/logout" || path == "/api/v1/auth/session" || path == "/api/v1/auth/ws-ticket" || path == "/api/v1/auth/endpoints" ||
		isWhitelistedDevicePath(path) ||
		path == "/api/v1/hub/register" ||
		path == "/api/v1/hub/pair-request" || path == "/api/v1/hub/pair-confirm" || path == "/api/v1/hub/verify" {
		return true
	}

	return false
}

// IsWhitelistedRequest checks if an incoming HTTP request (both method and path) should bypass authentication.
// Enforcing HTTP method restrictions prevents unauthenticated callers from smuggling POST/DELETE RPCs
// through read-only static asset prefixes (e.g., POST /c/GetAllCascadeTrajectories).
func IsWhitelistedRequest(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	method := r.Method
	path := r.URL.Path
	if !e2ee.IsCanonicalCleanPath(path) {
		return false
	}

	// 1. Static web assets and public probes: read-only GET/HEAD only.
	if isWhitelistedStaticOrProbePath(path) {
		return method == http.MethodGet || method == http.MethodHead
	}

	// 2. E2EE transport endpoints (authenticated cryptographically via AES-256-GCM + inner AuthMiddleware).
	switch path {
	case "/api/v1/e2ee/rpc", "/api/v1/e2ee/pair":
		return method == http.MethodPost || method == http.MethodOptions
	case "/api/v1/e2ee/ws":
		return method == http.MethodGet
	}

	// 3. Auth endpoints (handled by AuthHandler with its own strict permission, rate-limit, and CSRF checks).
	switch path {
	case "/api/v1/auth/pair", "/api/v1/auth/unpair", "/api/v1/auth/logout", "/api/v1/auth/session", "/api/v1/auth/ws-ticket":
		return method == http.MethodPost
	case "/api/v1/auth/endpoints":
		return method == http.MethodGet || method == http.MethodHead
	}

	// 4. Device management endpoints (handled by AuthHandler.HandleDevices with admin authorization).
	if path == "/api/v1/devices" || path == "/api/v1/devices/" {
		return method == http.MethodGet || method == http.MethodDelete
	}
	if rest, ok := strings.CutPrefix(path, "/api/v1/devices/"); ok && rest != "" && !strings.Contains(rest, "/") {
		return method == http.MethodDelete
	}

	// 5. Hub registration & LAN pairing endpoints (handled by Hub / NodeAgent with direct-LAN & secret/code checks).
	switch path {
	case "/api/v1/hub/register", "/api/v1/hub/pair-request", "/api/v1/hub/pair-confirm", "/api/v1/hub/verify":
		return method == http.MethodPost
	}

	return false
}

// DeviceFromContext retrieves the authenticated PairedDevice from request context.
func DeviceFromContext(ctx context.Context) (*PairedDevice, bool) {
	dev, ok := ctx.Value(DeviceContextKey).(*PairedDevice)
	return dev, ok
}

// BearerToken extracts the raw token from Authorization: Bearer only (never query).
func BearerToken(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return ""
	}
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}

// ConstantTimeTokenEquals compares two tokens in constant time without leaking token length (LOW-01).
func ConstantTimeTokenEquals(got, want string) bool {
	if want == "" || got == "" {
		return false
	}
	gotSum := sha256.Sum256([]byte(got))
	wantSum := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(gotSum[:], wantSum[:]) == 1
}

// AuthDisabledRequested reports whether MULTIGRAVITY_AUTH_DISABLED (or AUTH_DISABLED) is set in the environment.
func AuthDisabledRequested() bool {
	v := os.Getenv("MULTIGRAVITY_AUTH_DISABLED")
	if v == "" {
		v = os.Getenv("AUTH_DISABLED")
	}
	return v == "true" || v == "1"
}

// AuthMiddleware creates an HTTP middleware that verifies device authentication.
func AuthMiddleware(store *AuthStore, next http.Handler) http.Handler {
	return AuthMiddlewareWithPolicy(store, next, AuthPolicy{})
}

// AuthMiddlewareWithPolicy is AuthMiddleware with explicit loopback/tunnel policy.
func AuthMiddlewareWithPolicy(store *AuthStore, next http.Handler, policy AuthPolicy) http.Handler {
	// AUTH_DISABLED only bypasses auth for genuine loopback listeners with no tunnel.
	// RemoteAddr==127.0.0.1 is not sufficient: Tunnel/SSH -L makes internet clients look local.
	authDisabled := AuthDisabledRequested()
	effectiveDisabled := authDisabled && !policy.TunnelEnabled && policy.ListenLoopback
	if authDisabled && !effectiveDisabled {
		slog.Warn("⚠️  AUTH_DISABLED ignored: tunnel is enabled or gateway is not loopback-only")
	}
	if effectiveDisabled {
		slog.Warn("⚠️⚠️⚠️  WARNING: AUTH_DISABLED is set — authentication is bypassed for LOOPBACK requests only ⚠️⚠️⚠️")
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied := IsProxiedRequest(r)
		if effectiveDisabled && IsLoopbackAddr(r.RemoteAddr) && !proxied {
			autoDev := &PairedDevice{
				DeviceID:   "admin-local",
				DeviceName: "Local Administrator",
				Platform:   "local",
				CreatedAt:  time.Now(),
				LastSeenAt: time.Now(),
				LastSeenIP: "127.0.0.1",
			}
			ctx := context.WithValue(r.Context(), DeviceContextKey, autoDev)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// Method- and path-aware whitelisted requests bypass authentication
		if IsWhitelistedRequest(r) {
			next.ServeHTTP(w, r)
			return
		}

		e2eeDevID := e2ee.DecryptedDeviceID(r.Context())
		// Never grant implicit localhost/LAN admin trust when a scoped guest credential or guest route is used.
		explicitGuestReq := isExplicitGuestRequest(r, store)
		// 1. Genuine Localhost access (no pairing required)
		// Implicit (address-based) trust is only granted when Host/Origin look legitimate AND no
		// reverse-proxy forwarding headers or E2EE outer envelope are present (CRIT-01, HIGH-01).
		implicitOK := ImplicitTrustRequestOK(r) && e2eeDevID == "" && !explicitGuestReq
		isLocalhost := implicitOK && IsLoopbackAddr(r.RemoteAddr) && !proxied

		// 2. Genuine Private LAN access when policy.TrustLAN is enabled
		isTrustedLAN := implicitOK && policy.TrustLAN && IsPrivateLANAddr(r.RemoteAddr) && !proxied

		if isLocalhost || isTrustedLAN {
			var autoDev *PairedDevice
			if isLocalhost {
				autoDev = &PairedDevice{
					DeviceID:   "admin-local",
					DeviceName: "Local Administrator",
					Platform:   "local",
					CreatedAt:  time.Now(),
					LastSeenAt: time.Now(),
					LastSeenIP: "127.0.0.1",
				}
			} else {
				clientIP := ExtractClientIP(r)
				autoDev = &PairedDevice{
					DeviceID:   "lan-" + clientIP,
					DeviceName: "LAN (" + clientIP + ")",
					Platform:   "lan",
					CreatedAt:  time.Now(),
					LastSeenAt: time.Now(),
					LastSeenIP: clientIP,
				}
			}

			// CRIT-01: Never expose MULTIGRAVITY_ADMIN_TOKEN in browser cookies.
			ctx := context.WithValue(r.Context(), DeviceContextKey, autoDev)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		var device *PairedDevice
		var guestShare *GuestShare
		var guestStatusReason string
		var authTokenSource TokenSource
		var ok bool

		// Hub inter-node token authentication (validated in constant time via Hub/NodeAgent callback).
		if policy.HubTokenValidator != nil {
			hubTok := strings.TrimSpace(r.Header.Get("X-Mgy-Hub-Token"))
			if hubTok == "" {
				hubTok = BearerToken(r)
			}
			if hubTok != "" {
				if hubID, valid := policy.HubTokenValidator(hubTok); valid {
					// Subordinate Hub node tokens ("hub-node:*") may ONLY report internal
					// node events back to the Hub; they must NEVER access client APIs or
					// other nodes on the Hub. Controller tokens ("hub-controller:*", used
					// when a Hub proxies client requests to a remote node) retain full access.
					if strings.HasPrefix(hubID, "hub-node:") {
						if r.Method != http.MethodPost || r.URL.Path != "/api/v1/hub/internal/event" {
							auditWarn("HUB_NODE_TOKEN_SCOPE_DENIED", "ip", ExtractClientIP(r), "hub_id", hubID, "method", r.Method, "path", r.URL.Path)
							writeAuthJSONError(w, r, http.StatusForbidden, "hub_node_token_restricted", "api.err.hub_node_token_restricted")
							return
						}
					}
					device = &PairedDevice{
						DeviceID:   hubID,
						DeviceName: "Multigravity Hub",
						Platform:   "hub",
						CreatedAt:  time.Now(),
						LastSeenAt: time.Now(),
						LastSeenIP: ExtractClientIP(r),
					}
					ok = true
				}
			}
		}

		// S9: Support short-lived one-time ticket for WebSocket and raw file requests
		// to avoid putting long-lived device tokens into URLs/query strings.
		isCanonicalPath := e2ee.IsCanonicalCleanPath(r.URL.Path)
		// Broad signal used ONLY for restrictive WebSocket CSWSH Origin checks on cookies.
		isWSSignal := isWebSocketSignal(r)
		// Strict canonical/method/path allowlists for permissive query-credential (?ticket=) auth.
		isWSQueryAuth := isWebSocketQueryAuthAllowed(r)
		isRawFileQueryAuth := isRawFileQueryAuthAllowed(r)
		isSidecarUI := isCanonicalPath && strings.HasPrefix(r.URL.Path, "/gateway/sidecar-ui/")
		isSidecarTicketAllowed := isSidecarUI && (r.Method == http.MethodGet || r.Method == http.MethodHead)
		isDevPreview := isCanonicalPath && isDevPreviewProxyPath(r.URL.Path)
		isDevPreviewTicketAllowed := isDevPreview && (r.Method == http.MethodGet || r.Method == http.MethodHead)

		if (isWSQueryAuth || isRawFileQueryAuth || isSidecarTicketAllowed || isDevPreviewTicketAllowed) && r.URL.Query().Get("ticket") != "" {
			ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
			if e2eeDevID != "" {
				// Inside E2EE RPC, verify ticket ownership BEFORE consuming it so Device A
				// can neither hijack nor burn Device B's or admin-local's one-time ticket.
				if ticketDevID, peekOK := store.PeekWSTicketDevice(ticket); !peekOK || ticketDevID != e2eeDevID {
					auditWarn("AUTH_FAILURE", "reason", "e2ee_cross_device_ticket", "ip", ExtractClientIP(r), "path", r.URL.Path, "e2ee_device", e2eeDevID)
					w.Header().Set("X-Mgy-Error", "invalid_auth")
					writeAuthJSONError(w, r, http.StatusUnauthorized, "invalid_ticket", "api.err.invalid_ticket")
					return
				}
			}
			device, ok = store.ValidateWSTicket(ticket)
			if ok && device != nil && (isSidecarUI || isDevPreview) &&
				device.Platform != "guest" && !strings.HasPrefix(device.DeviceID, GuestDevicePrefix) {
				// Mint a short-lived cookie strictly scoped to the preview prefix so subsequent
				// CSS/JS/API sub-requests and refreshes inside SFSafariViewController / Custom Tabs /
				// iframes succeed after the one-time ticket is consumed, without exposing the permanent device token.
				sessionScope := sidecarSessionScopeSidecar
				cookieName := SidecarSessionCookieName
				cookiePath := "/gateway/sidecar-ui/"
				if isDevPreview {
					sessionScope = sidecarSessionScopeDevPreview
					cookieName = DevPreviewSessionCookieName
					cookiePath = "/gateway/dev-preview/"
				}
				if sidecarSess, err := store.IssueSidecarSessionScoped(device.DeviceID, sessionScope); err == nil && sidecarSess != "" {
					isSSL := IsRequestHTTPS(r)
					http.SetCookie(w, &http.Cookie{
						Name:     cookieName,
						Value:    sidecarSess,
						Path:     cookiePath,
						MaxAge:   int(SidecarSessionTTL.Seconds()),
						HttpOnly: true,
						Secure:   isSSL,
						SameSite: http.SameSiteLaxMode,
					})
				}
			}
		}

		if (!ok || device == nil) && (isSidecarUI || isDevPreview) {
			cookieName := SidecarSessionCookieName
			sessionScope := sidecarSessionScopeSidecar
			if isDevPreview {
				cookieName = DevPreviewSessionCookieName
				sessionScope = sidecarSessionScopeDevPreview
			}
			if c, err := r.Cookie(cookieName); err == nil {
				if sessTok := strings.TrimSpace(c.Value); sessTok != "" {
					if !CookieWriteCSRFOK(r) || (isWSSignal && !CookieWSOriginOK(r)) {
						auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", r.URL.Path, "origin", r.Header.Get("Origin"))
						writeAuthJSONError(w, r, http.StatusForbidden, "cross_origin_cookie", "api.err.cross_origin_cookie")
						return
					}
					device, ok = store.ValidateSidecarSessionScoped(sessTok, sessionScope)
				}
			}
		}

		if !ok || device == nil {
			token, source := ExtractTokenWithSource(r)
			authTokenSource = source
			if token == "" {
				auditWarn("AUTH_FAILURE", "reason", "missing_token", "ip", ExtractClientIP(r), "path", r.URL.Path)
				writeAuthJSONError(w, r, http.StatusUnauthorized, "missing_token", "api.err.missing_token")
				return
			}

			// SEC-08 & HIGH-01: Whenever the token actually selected for authentication came from
			// the session cookie, enforce same-origin checks on WebSocket upgrades AND state-changing
			// HTTP methods — even if a dummy ?token= query parameter is also attached.
			if source == TokenSourceCookie {
				if isWSSignal && !CookieWSOriginOK(r) {
					auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", r.URL.Path, "origin", r.Header.Get("Origin"))
					writeAuthJSONError(w, r, http.StatusForbidden, "cross_origin_ws", "api.err.cross_origin_ws")
					return
				}
				if !isWSSignal && !CookieWriteCSRFOK(r) {
					auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", r.URL.Path, "origin", r.Header.Get("Origin"))
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					json.NewEncoder(w).Encode(map[string]string{
						"error": "forbidden: cross-origin cookie request rejected",
					})
					return
				}
			}

			if adminTok := GetAdminToken(); adminTok != "" && ConstantTimeTokenEquals(token, adminTok) {
				if e2eeDevID != "" || e2ee.IsRelayTransport(r.Context()) {
					auditWarn("AUTH_FAILURE", "reason", "e2ee_admin_token_rejected", "ip", ExtractClientIP(r), "path", r.URL.Path, "e2ee_device", e2eeDevID)
					w.Header().Set("X-Mgy-Error", "invalid_auth")
					writeAuthJSONError(w, r, http.StatusUnauthorized, "e2ee_device_mismatch", "api.err.e2ee_device_mismatch")
					return
				}
				if source != TokenSourceBearer {
					auditWarn("AUTH_FAILURE", "reason", "admin_token_non_bearer_rejected", "ip", ExtractClientIP(r), "path", r.URL.Path)
					w.Header().Set("X-Mgy-Error", "invalid_auth")
					writeAuthJSONError(w, r, http.StatusUnauthorized, "invalid_token", "api.err.invalid_token")
					return
				}
				device = &PairedDevice{
					DeviceID:   "admin-local",
					DeviceName: "Local Administrator",
					Platform:   "macos",
					CreatedAt:  time.Now(),
					LastSeenAt: time.Now(),
					LastSeenIP: ExtractClientIP(r),
				}
				ok = true
			} else if strings.HasPrefix(token, GuestTokenPrefix) {
				sh, reason := store.GuestShares().ValidateGuestToken(token)
				if sh != nil {
					guestShare = sh
					guestStatusReason = reason
					device = &PairedDevice{
						DeviceID:   sh.GuestDeviceID,
						DeviceName: "Guest Share",
						Platform:   "guest",
						CreatedAt:  sh.CreatedAt,
						LastSeenAt: time.Now(),
						LastSeenIP: ExtractClientIP(r),
					}
					ok = true
				}
			} else {
				device, ok = store.ValidateToken(token)
			}
		}

		if !ok || device == nil {
			auditWarn("AUTH_FAILURE", "reason", "invalid_or_revoked_token", "ip", ExtractClientIP(r), "path", r.URL.Path)
			w.Header().Set("X-Mgy-Error", "invalid_auth")
			writeAuthJSONError(w, r, http.StatusUnauthorized, "invalid_token", "api.err.invalid_token")
			return
		}

		// Defense-in-depth: an inner E2EE request cryptographically bound to e2eeDevID must NEVER
		// authenticate as a different device, admin-local, or Hub controller via smuggled credentials.
		if e2eeDevID != "" && device.DeviceID != e2eeDevID {
			auditWarn("AUTH_FAILURE", "reason", "e2ee_device_mismatch", "ip", ExtractClientIP(r), "path", r.URL.Path, "e2ee_device", e2eeDevID, "auth_device", device.DeviceID)
			w.Header().Set("X-Mgy-Error", "invalid_auth")
			writeAuthJSONError(w, r, http.StatusUnauthorized, "e2ee_device_mismatch", "api.err.e2ee_device_mismatch")
			return
		}

		// Enforce strict single-conversation scope and lifecycle gates for guest share credentials.
		if device.Platform == "guest" || strings.HasPrefix(device.DeviceID, GuestDevicePrefix) {
			if guestShare == nil {
				sh, exists := store.GuestShares().GetByDeviceID(device.DeviceID)
				if !exists || sh == nil {
					auditWarn("AUTH_FAILURE", "reason", "guest_share_not_found", "ip", ExtractClientIP(r), "path", r.URL.Path)
					w.Header().Set("X-Mgy-Error", "invalid_auth")
					writeAuthJSONError(w, r, http.StatusUnauthorized, "share_revoked", "api.err.share_revoked")
					return
				}
				guestShare = sh
				if sh.Status == GuestShareStatusExpired {
					guestStatusReason = "share_expired"
				}
			}
			// Allow GET /gateway/guest/state even while in 12h grace pause so the guest browser
			// can show the "paused - ask host to renew" screen and auto-reconnect on renew.
			if guestStatusReason == "share_expired" || guestShare.Status == GuestShareStatusExpired {
				if !(r.Method == http.MethodGet && r.URL.Path == "/gateway/guest/state") {
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("X-Mgy-Error", "share_expired")
					w.WriteHeader(http.StatusGone)
					_ = json.NewEncoder(w).Encode(map[string]any{
						"error":   "share_expired",
						"status":  GuestShareStatusExpired,
						"message": GuestShareExpiredMessage(resolveAuthRequestLang(r)),
					})
					return
				}
			}
			if !isGuestShareAllowedRequest(r, guestShare) {
				auditWarn("GUEST_SCOPE_DENIED", "ip", ExtractClientIP(r), "share_id", guestShare.ShareID, "method", r.Method, "path", r.URL.Path)
				writeAuthJSONError(w, r, http.StatusForbidden, "guest_token_restricted", "api.err.guest_token_restricted")
				return
			}
			ctx := context.WithValue(r.Context(), DeviceContextKey, device)
			if authTokenSource != TokenSourceNone {
				ctx = context.WithValue(ctx, TokenSourceContextKey, authTokenSource)
			}
			ctx = context.WithValue(ctx, GuestShareContextKey, guestShare)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// P5: non-blocking channel send to background worker — no goroutine spawn per request
		store.EnqueueLastSeen(device.DeviceID, ExtractClientIP(r))

		// Attach authenticated device to request context
		ctx := context.WithValue(r.Context(), DeviceContextKey, device)
		if authTokenSource != TokenSourceNone {
			ctx = context.WithValue(ctx, TokenSourceContextKey, authTokenSource)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type staticHeaderItem struct {
	key string
	val string
}

const (
	// StrictPWACSP is the default Content-Security-Policy for the Web PWA, pairing, API, and
	// mobile/tablet routes. Script execution is locked to same-origin static files only (no
	// 'unsafe-inline' or 'unsafe-eval'). style-src retains 'unsafe-inline' for dynamic CSS vars,
	// KaTeX, and Mermaid; connect-src preserves http/ws/https/wss compatibility for LAN IPs,
	// custom domains, self-hosted relays, and Cloudflare tunnels.
	StrictPWACSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; img-src 'self' data: blob: https: http:; media-src 'self' data: blob:; connect-src 'self' https: wss: http: ws:; worker-src 'self' blob:; frame-src 'self' blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'"

	// DesktopWorkbenchCSP preserves Monaco editor and Antigravity Desktop Workbench requirements
	// (inline bootstrap scripts, Monaco workers/eval, upstream gstatic/fonts references).
	DesktopWorkbenchCSP = "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' https://www.gstatic.com https://fonts.googleapis.com; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' data: https://fonts.gstatic.com; img-src 'self' data: blob: https: http:; media-src 'self' data: blob:; connect-src 'self' https: wss: http: ws:; worker-src 'self' blob:; frame-src 'self' blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'"

	// EmbedSandboxCSP locks /js/embed_sandbox.html into an opaque sandboxed origin with no
	// network egress, enabling interactive <agent-embed> and HTML artifact previews (including
	// Wasm-backed MCP Apps via 'wasm-unsafe-eval', without enabling JS eval) inside an isolated
	// iframe without weakening the parent PWA's strict script-src 'self' policy.
	EmbedSandboxCSP = "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval' https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js; style-src 'unsafe-inline'; img-src data: blob: https:; font-src data:; media-src data: blob:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

	defaultHSTSValue = "max-age=31536000; includeSubDomains"

	sidecarSameOriginCSP = "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' https://www.gstatic.com https://fonts.googleapis.com; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' data: https://fonts.gstatic.com; img-src 'self' data: blob: https:; connect-src 'self' https: ws: wss:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'"

	// devPreviewSameOriginCSP applies to /gateway/dev-preview/<port>/... proxied local dev servers.
	// Local dev apps (Vite, Next.js, Storybook, SPAs, etc.) rely on inline scripts, eval/HMR,
	// blob workers, and external HTTPS CDN assets while framing remains restricted to same-origin.
	devPreviewSameOriginCSP = "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' 'wasm-unsafe-eval' blob: data: https:; style-src 'self' 'unsafe-inline' blob: https:; font-src 'self' data: blob: https:; img-src 'self' data: blob: https: http:; media-src 'self' data: blob: https: http:; connect-src 'self' https: wss: http: ws: data: blob:; worker-src 'self' blob:; frame-src 'self' blob: data: https:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'"
)

var defaultSecurityHeaders = []staticHeaderItem{
	{"X-Content-Type-Options", "nosniff"},
	{"X-Frame-Options", "DENY"},
	{"Referrer-Policy", "strict-origin-when-cross-origin"},
	{"Permissions-Policy", "camera=(self), microphone=(self), geolocation=()"}, // camera 仅本站可用：Web 配对页扫码需要；microphone 仅本站可用：实时语音通话与录音需要
	{"Content-Security-Policy", StrictPWACSP},
}

// isDesktopWorkbenchRequest reports whether the request targets the Desktop Workbench (or its
// Monaco/worker static bundles) rather than the strict Web PWA / API routes.
func isDesktopWorkbenchRequest(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	path := r.URL.Path
	if !e2ee.IsCanonicalCleanPath(path) {
		return false
	}

	// Explicit Desktop Workbench routes and JS/Worker bundles
	if path == "/desktop" || strings.HasPrefix(path, "/desktop/") ||
		path == "/main.js" || path == "/prism_bundle.js" ||
		path == "/diff_worker.js" || path == "/audio_processor.js" ||
		strings.HasPrefix(path, "/workers/") ||
		path == "/gateway/desktop-bundle.js" {
		return true
	}

	// Explicit PWA, pairing, API, and static web asset routes always receive strict CSP
	if path == "/pwa" || strings.HasPrefix(path, "/pwa/") ||
		path == "/share" || path == "/share.html" ||
		path == "/pair" || strings.HasPrefix(path, "/pair/") ||
		path == "/healthz" || path == "/readyz" ||
		path == "/sw.js" || path == "/style.css" ||
		path == "/mermaid.min.js" || path == "/favicon.ico" ||
		strings.HasPrefix(path, "/manifest") ||
		strings.HasPrefix(path, "/api/") ||
		strings.HasPrefix(path, "/gateway/") ||
		strings.HasPrefix(path, "/static/") ||
		strings.HasPrefix(path, "/js/") ||
		strings.HasPrefix(path, "/mgy-i18n/") ||
		strings.HasPrefix(path, "/i18n/") ||
		strings.HasPrefix(path, "/icons/") ||
		strings.HasPrefix(path, "/symbols-icons/") ||
		strings.HasPrefix(path, "/voice/") ||
		strings.HasPrefix(path, "/exa.language_server_pb.") {
		return false
	}

	// Adaptive web routes (/, /index.html, /c/*, /history, /onboarding): mirror cmd/gateway view-mode selection,
	// defaulting fail-closed to strict PWA CSP when no explicit Desktop browser UA / view override is present.
	qView := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("view")))
	if qView == "" {
		qView = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	}
	switch qView {
	case "desktop", "pc":
		return true
	case "pwa", "mobile", "phone", "tablet", "ipad":
		return false
	}

	if c, err := r.Cookie("agy_view_mode"); err == nil {
		switch strings.ToLower(strings.TrimSpace(c.Value)) {
		case "desktop":
			return true
		case "pwa", "mobile":
			return false
		}
	}

	ua := strings.ToLower(r.UserAgent())
	if ua == "" {
		return false
	}
	if strings.Contains(ua, "iphone") || strings.Contains(ua, "ipod") ||
		strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") ||
		strings.Contains(ua, "android") || strings.Contains(ua, "mobile") {
		return false
	}
	return strings.Contains(ua, "mozilla/") &&
		(strings.Contains(ua, "macintosh") || strings.Contains(ua, "windows") ||
			strings.Contains(ua, "linux") || strings.Contains(ua, "x11") || strings.Contains(ua, "cros"))
}

// SecurityHeadersMiddleware injects defensive HTTP security response headers.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		path := r.URL.Path
		isCanonical := e2ee.IsCanonicalCleanPath(path)
		isSidecarUI := isCanonical && strings.HasPrefix(path, "/gateway/sidecar-ui/")
		isDevPreview := isCanonical && isDevPreviewProxyPath(path)
		isEmbedSandbox := path == "/js/embed_sandbox.html"
		isDesktop := !isSidecarUI && !isDevPreview && !isEmbedSandbox && isDesktopWorkbenchRequest(r)

		for i := 0; i < len(defaultSecurityHeaders); i++ {
			item := defaultSecurityHeaders[i]
			if isSidecarUI {
				if item.key == "X-Frame-Options" {
					h.Set(item.key, "SAMEORIGIN")
					continue
				}
				if item.key == "Content-Security-Policy" {
					h.Set(item.key, sidecarSameOriginCSP)
					continue
				}
			} else if isDevPreview {
				if item.key == "X-Frame-Options" {
					h.Set(item.key, "SAMEORIGIN")
					continue
				}
				if item.key == "Content-Security-Policy" {
					h.Set(item.key, devPreviewSameOriginCSP)
					continue
				}
			} else if isEmbedSandbox {
				if item.key == "X-Frame-Options" {
					h.Set(item.key, "SAMEORIGIN")
					continue
				}
				if item.key == "Content-Security-Policy" {
					h.Set(item.key, EmbedSandboxCSP)
					continue
				}
			} else if isDesktop && item.key == "Content-Security-Policy" {
				h.Set(item.key, DesktopWorkbenchCSP)
				continue
			}
			h.Set(item.key, item.val)
		}
		if IsRequestHTTPS(r) {
			h.Set("Strict-Transport-Security", defaultHSTSValue)
		}
		next.ServeHTTP(w, r)
	})
}

// MaxBytesMiddleware wraps incoming request bodies with http.MaxBytesReader to mitigate OOM / body flooding attacks (L-4).
func MaxBytesMiddleware(maxBytes int64, next http.Handler) http.Handler {
	if maxBytes <= 0 {
		maxBytes = 64 * 1024 * 1024 // 64MB default safety limit
	}
	return MaxBytesMiddlewareFunc(func(*http.Request) int64 { return maxBytes }, next)
}

// MaxBytesMiddlewareFunc wraps incoming request bodies with a per-request http.MaxBytesReader ceiling.
// Returning a value <= 0 falls back to the 64 MiB default safety limit.
func MaxBytesMiddlewareFunc(limitForRequest func(*http.Request) int64, next http.Handler) http.Handler {
	const defaultLimit int64 = 64 * 1024 * 1024
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			limit := defaultLimit
			if limitForRequest != nil {
				if v := limitForRequest(r); v > 0 {
					limit = v
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

func hasWebSocketUpgradeHeader(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, v := range r.Header.Values("Upgrade") {
		if strings.Contains(strings.ToLower(v), "websocket") {
			return true
		}
	}
	return false
}

// isWebSocketSignal reports whether r looks like a WebSocket upgrade request or targets a
// gateway WebSocket route. Used ONLY for restrictive CSWSH Origin checks on cookie auth.
func isWebSocketSignal(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	return hasWebSocketUpgradeHeader(r) ||
		isWebSocketPath(r.URL.Path)
}

// isWebSocketQueryAuthAllowed reports whether r is a canonical GET WebSocket handshake on a
// known WebSocket route (or sidecar UI sub-route with Upgrade: websocket) where query credentials
// (?ticket= or deprecated ?token=/?auth_token=) are permitted.
func isWebSocketQueryAuthAllowed(r *http.Request) bool {
	if r == nil || r.URL == nil || r.Method != http.MethodGet {
		return false
	}
	path := r.URL.Path
	if !e2ee.IsCanonicalCleanPath(path) {
		return false
	}
	if isWebSocketPath(path) {
		return true
	}
	return (strings.HasPrefix(path, "/gateway/sidecar-ui/") || isDevPreviewProxyPath(path)) &&
		hasWebSocketUpgradeHeader(r)
}

// isRawFileQueryAuthAllowed reports whether r is a canonical GET/HEAD request to the raw file or
// zip-entry download endpoints where browsers cannot attach custom Authorization headers.
func isRawFileQueryAuthAllowed(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	path := r.URL.Path
	if !e2ee.IsCanonicalCleanPath(path) {
		return false
	}
	return path == "/api/v1/files/raw" || path == "/api/v1/files/zip-entry"
}

// isWebSocketPath reports whether path is a gateway WebSocket endpoint that may authenticate with a
// one-time ticket or query token (browsers cannot set headers on WebSocket connections).
func isWebSocketPath(path string) bool {
	if !e2ee.IsCanonicalCleanPath(path) {
		return false
	}
	return path == "/connect-websocket" ||
		path == "/voice/ws" ||
		path == "/gateway/events" ||
		path == "/gateway/rpc-mux" ||
		path == "/gateway/terminal/stream" ||
		path == "/gateway/audio/dictate" ||
		path == "/gateway/cascade/stream"
}

// isExplicitGuestRequest reports whether r carries any scoped guest share context,
// credential (Bearer, Cookie, query token, or WS ticket), or targets /gateway/guest/.
// Used to prevent scoped guest credentials from ever falling back to implicit localhost/LAN admin trust.
func isExplicitGuestRequest(r *http.Request, store *AuthStore) bool {
	if r == nil {
		return false
	}
	if _, isGuest := GuestShareFromContext(r.Context()); isGuest {
		return true
	}
	if dev, ok := DeviceFromContext(r.Context()); ok && dev != nil {
		if dev.Platform == "guest" || strings.HasPrefix(dev.DeviceID, GuestDevicePrefix) {
			return true
		}
	}
	if strings.HasPrefix(e2ee.DecryptedDeviceID(r.Context()), GuestDevicePrefix) {
		return true
	}
	if strings.HasPrefix(BearerToken(r), GuestTokenPrefix) {
		return true
	}
	if r.URL != nil && strings.HasPrefix(r.URL.Path, "/gateway/guest/") {
		return true
	}
	if c, err := r.Cookie(DeviceCookieName); err == nil && strings.HasPrefix(strings.TrimSpace(c.Value), GuestTokenPrefix) {
		return true
	}
	if r.URL != nil && r.URL.RawQuery != "" {
		q := r.URL.Query()
		if tok := strings.TrimSpace(q.Get("auth_token")); strings.HasPrefix(tok, GuestTokenPrefix) {
			return true
		}
		if tok := strings.TrimSpace(q.Get("token")); strings.HasPrefix(tok, GuestTokenPrefix) {
			return true
		}
		if tick := strings.TrimSpace(q.Get("ticket")); tick != "" {
			if strings.HasPrefix(tick, GuestWSTicketPrefix) {
				return true
			}
			if store != nil {
				if td, ok := store.PeekWSTicketDevice(tick); ok && strings.HasPrefix(td, GuestDevicePrefix) {
					return true
				}
			}
		}
	}
	return false
}

// isGuestShareAllowedRequest enforces the hard endpoint + cascade_id allowlist for scoped guest share tokens.
func isGuestShareAllowedRequest(r *http.Request, sh *GuestShare) bool {
	if r == nil || r.URL == nil || sh == nil {
		return false
	}
	path := r.URL.Path
	if !e2ee.IsCanonicalCleanPath(path) {
		return false
	}
	switch {
	case path == "/gateway/guest/state":
		return r.Method == http.MethodGet
	case path == "/gateway/guest/message":
		return r.Method == http.MethodPost && sh.Status == GuestShareStatusActive && sh.Mode == GuestShareModeCollaborate
	case path == "/gateway/cascade/stream":
		return r.Method == http.MethodGet && sh.Status == GuestShareStatusActive && strings.TrimSpace(r.URL.Query().Get("cascadeId")) == sh.CascadeID
	case path == "/gateway/cascade/steps":
		return r.Method == http.MethodGet && sh.Status == GuestShareStatusActive && strings.TrimSpace(r.URL.Query().Get("cascadeId")) == sh.CascadeID
	case path == "/gateway/cascade/interaction":
		// Handler additionally enforces body.cascadeId == sh.CascadeID and upstream step == ask_question.
		return r.Method == http.MethodPost && sh.Status == GuestShareStatusActive && sh.Mode == GuestShareModeCollaborate
	}
	return false
}
