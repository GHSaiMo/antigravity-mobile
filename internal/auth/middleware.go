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
)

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
)

// ExtractToken retrieves the bearer token from the Authorization header,
// or from query parameters for WebSocket upgrade and media download routes where custom headers cannot be set.
func ExtractToken(r *http.Request) string {
	// 1. Authorization: Bearer <token>
	authHeader := r.Header.Get("Authorization")
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "bearer") {
			return strings.TrimSpace(parts[1])
		}
	}

	// 2. Cookie (HttpOnly session cookie - C-1)
	if c, err := r.Cookie(DeviceCookieName); err == nil {
		if tok := strings.TrimSpace(c.Value); tok != "" {
			return tok
		}
	}

	// 3. [DEPRECATED / L-1] Query parameter (?auth_token=... or ?token=...)
	// Restricted strictly to:
	// - WebSocket upgrade requests (browsers cannot set headers on WebSocket connections)
	// - File/media raw download endpoints (e.g. <img> or file downloads where headers cannot be set)
	// Clients are strongly urged to migrate to short-lived WS tickets or HttpOnly Cookie.
	// Can be completely disabled via MULTIGRAVITY_DISABLE_QUERY_TOKEN=1 (M-4).
	if IsQueryTokenDisabled() {
		return ""
	}

	isWS := strings.Contains(strings.ToLower(r.Header.Get("Upgrade")), "websocket") ||
		isWebSocketPath(r.URL.Path)
	isRawFile := strings.HasPrefix(r.URL.Path, "/api/v1/files/raw") || strings.HasPrefix(r.URL.Path, "/api/v1/files/zip-entry")
	if isWS || isRawFile {
		token := strings.TrimSpace(r.URL.Query().Get("auth_token"))
		if token == "" {
			token = strings.TrimSpace(r.URL.Query().Get("token"))
		}
		if token != "" {
			slog.Warn(fmt.Sprintf("⚠️  [Auth] 客户端 %s 在 URL Query 传递 Token (建议改用 Header 或 /ws-ticket)", ExtractClientIP(r)))
			return token
		}
	}

	return ""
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
	DeviceCookieName         = "agy_dt"
	SidecarSessionCookieName = "agy_sidecar_st"
)

// IsWhitelistedPath checks if a request path should bypass authentication.
func IsWhitelistedPath(path string) bool {
	// Root and standard static web files
	if path == "/" || path == "/index.html" || path == "/desktop" || path == "/pwa" || path == "/onboarding" || path == "/manifest.json" || path == "/manifest-en.json" || path == "/manifest-ja.json" || path == "/manifest-zh-hant.json" || path == "/manifest-tr.json" || path == "/manifest-vi.json" || path == "/manifest-ko.json" || path == "/manifest-pt-br.json" || path == "/manifest-ru.json" || path == "/manifest-es.json" || path == "/manifest-de.json" || path == "/manifest-fr.json" || path == "/manifest-id.json" || path == "/manifest-th.json" ||
		path == "/sw.js" || path == "/style.css" || strings.HasPrefix(path, "/js/") || strings.HasPrefix(path, "/i18n/") ||
		path == "/mermaid.min.js" || path == "/favicon.ico" ||
		strings.HasPrefix(path, "/c/") || path == "/history" {
		return true
	}

	// Web directory and static assets (including read-only Desktop Workbench bundles so E2EE relay
	// browsers can load JS/CSS without plaintext auth cookies; HTML/CSRF/APIs remain authenticated)
	if strings.HasPrefix(path, "/web/") || strings.HasPrefix(path, "/icons/") ||
		strings.HasPrefix(path, "/symbols-icons/") ||
		path == "/main.js" || path == "/jetbox.css" || path == "/compiled_tailwind.css" ||
		path == "/prism_bundle.js" || path == "/diff_worker.js" || path == "/audio_processor.js" ||
		path == "/icon.png" || path == "/gateway/desktop-bundle.js" {
		return true
	}

	// E2EE transport endpoints (authenticated cryptographically via AES-256-GCM + inner AuthMiddleware)
	if path == "/api/v1/e2ee/rpc" || path == "/api/v1/e2ee/pair" || path == "/api/v1/e2ee/ws" {
		return true
	}

	// Auth and device management endpoints (handled by AuthHandler / Hub / NodeAgent with their own strict permission & LAN checks)
	if path == "/api/v1/auth/pair" || path == "/api/v1/auth/unpair" || path == "/api/v1/auth/logout" || path == "/api/v1/auth/session" || path == "/api/v1/auth/ws-ticket" || path == "/api/v1/auth/endpoints" ||
		path == "/api/v1/devices" || path == "/api/v1/devices/" || strings.HasPrefix(path, "/api/v1/devices/") ||
		path == "/api/v1/hub/register" ||
		path == "/api/v1/hub/pair-request" || path == "/api/v1/hub/pair-confirm" || path == "/api/v1/hub/verify" {
		return true
	}

	// Public health probe and version info. /gateway/status, cascade touch/invalidate require a device token.
	if path == "/healthz" || path == "/readyz" || path == "/api/v1/version" {
		return true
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
			next.ServeHTTP(w, r)
			return
		}

		path := r.URL.Path

		// Whitelisted paths bypass authentication
		if IsWhitelistedPath(path) {
			next.ServeHTTP(w, r)
			return
		}

		// 1. Genuine Localhost access (no pairing required)
		// Implicit (address-based) trust is only granted when Host/Origin look legitimate AND no
		// reverse-proxy forwarding headers are present (CRIT-01, HIGH-01).
		implicitOK := ImplicitTrustRequestOK(r)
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
							w.Header().Set("Content-Type", "application/json")
							w.WriteHeader(http.StatusForbidden)
							_ = json.NewEncoder(w).Encode(map[string]string{
								"error": "forbidden: hub node token is restricted to /api/v1/hub/internal/event",
							})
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
		isWS := strings.Contains(strings.ToLower(r.Header.Get("Upgrade")), "websocket") ||
			isWebSocketPath(r.URL.Path)
		isRawFile := strings.HasPrefix(r.URL.Path, "/api/v1/files/raw") || strings.HasPrefix(r.URL.Path, "/api/v1/files/zip-entry")
		isSidecarUI := strings.HasPrefix(r.URL.Path, "/gateway/sidecar-ui/")

		if (isWS || isRawFile || isSidecarUI) && r.URL.Query().Get("ticket") != "" {
			ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
			device, ok = store.ValidateWSTicket(ticket)
			if ok && device != nil && isSidecarUI {
				// Mint a short-lived cookie strictly scoped to /gateway/sidecar-ui/ so subsequent
				// CSS/JS/API sub-requests and refreshes inside SFSafariViewController / Custom Tabs succeed
				// after the one-time ticket is consumed, without exposing the permanent device token.
				if sidecarSess, err := store.IssueSidecarSession(device.DeviceID); err == nil && sidecarSess != "" {
					isSSL := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
					http.SetCookie(w, &http.Cookie{
						Name:     SidecarSessionCookieName,
						Value:    sidecarSess,
						Path:     "/gateway/sidecar-ui/",
						MaxAge:   int(SidecarSessionTTL.Seconds()),
						HttpOnly: true,
						Secure:   isSSL,
						SameSite: http.SameSiteLaxMode,
					})
				}
			}
		}

		if (!ok || device == nil) && isSidecarUI {
			if c, err := r.Cookie(SidecarSessionCookieName); err == nil {
				if sessTok := strings.TrimSpace(c.Value); sessTok != "" {
					if !CookieWriteCSRFOK(r) || (isWS && !CookieWSOriginOK(r)) {
						auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", r.URL.Path, "origin", r.Header.Get("Origin"))
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(http.StatusForbidden)
						json.NewEncoder(w).Encode(map[string]string{
							"error": "forbidden: cross-origin cookie request rejected",
						})
						return
					}
					device, ok = store.ValidateSidecarSession(sessTok)
				}
			}
		}

		if !ok || device == nil {
			token := ExtractToken(r)
			if token == "" {
				auditWarn("AUTH_FAILURE", "reason", "missing_token", "ip", ExtractClientIP(r), "path", r.URL.Path)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{
					"error": "unauthorized: missing authentication token",
				})
				return
			}

			// SEC-08 & HIGH-01: When authenticating via session cookie (no Authorization: Bearer header),
			// enforce same-origin checks on state-changing HTTP methods AND on WebSocket upgrades
			// (without query token) to block cross-site and sibling-subdomain (*.jiuge.space) CSWSH/CSRF.
			if BearerToken(r) == "" {
				hasQueryTok := !IsQueryTokenDisabled() &&
					(strings.TrimSpace(r.URL.Query().Get("auth_token")) != "" || strings.TrimSpace(r.URL.Query().Get("token")) != "")
				if isWS && !hasQueryTok && !CookieWSOriginOK(r) {
					auditWarn("CSRF_REJECTED", "ip", ExtractClientIP(r), "path", r.URL.Path, "origin", r.Header.Get("Origin"))
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					json.NewEncoder(w).Encode(map[string]string{
						"error": "forbidden: cross-origin websocket cookie request rejected",
					})
					return
				}
				if !isWS && !isRawFile && !CookieWriteCSRFOK(r) {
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
				device = &PairedDevice{
					DeviceID:   "admin-local",
					DeviceName: "Local Administrator",
					Platform:   "macos",
					CreatedAt:  time.Now(),
					LastSeenAt: time.Now(),
					LastSeenIP: ExtractClientIP(r),
				}
				ok = true
			} else {
				device, ok = store.ValidateToken(token)
			}
		}

		if !ok || device == nil {
			auditWarn("AUTH_FAILURE", "reason", "invalid_or_revoked_token", "ip", ExtractClientIP(r), "path", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "unauthorized: invalid or revoked token",
			})
			return
		}

		// P5: non-blocking channel send to background worker — no goroutine spawn per request
		store.EnqueueLastSeen(device.DeviceID, ExtractClientIP(r))

		// Attach authenticated device to request context
		ctx := context.WithValue(r.Context(), DeviceContextKey, device)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type staticHeaderItem struct {
	key string
	val string
}

var defaultSecurityHeaders = []staticHeaderItem{
	{"X-Content-Type-Options", "nosniff"},
	{"X-Frame-Options", "DENY"},
	{"Referrer-Policy", "strict-origin-when-cross-origin"},
	{"Permissions-Policy", "camera=(self), microphone=(self), geolocation=()"}, // camera 仅本站可用：Web 配对页扫码需要；microphone 仅本站可用：实时语音通话与录音需要
	// S4: Security policy supporting both desktop Monaco workbench and mobile PWA with WebSocket
	{"Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' https://www.gstatic.com https://fonts.googleapis.com; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' data: https://fonts.gstatic.com; img-src 'self' data: blob: https:; connect-src 'self' https: ws: wss:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'"},
}

const defaultHSTSValue = "max-age=31536000; includeSubDomains"

const sidecarSameOriginCSP = "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval' https://www.gstatic.com https://fonts.googleapis.com; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' data: https://fonts.gstatic.com; img-src 'self' data: blob: https:; connect-src 'self' https: ws: wss:; object-src 'none'; base-uri 'self'; frame-ancestors 'self'; form-action 'self'"

// SecurityHeadersMiddleware injects defensive HTTP security response headers.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		isSidecarUI := strings.HasPrefix(r.URL.Path, "/gateway/sidecar-ui/")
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
			}
			h.Set(item.key, item.val)
		}
		isSSL := r.TLS != nil ||
			strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
		if isSSL {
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

// isWebSocketPath reports whether path is a gateway WebSocket endpoint that may authenticate with a
// one-time ticket or query token (browsers cannot set headers on WebSocket connections).
func isWebSocketPath(path string) bool {
	return path == "/connect-websocket" ||
		path == "/voice/ws" ||
		path == "/gateway/events" ||
		path == "/gateway/rpc-mux" ||
		path == "/gateway/terminal/stream" ||
		path == "/gateway/audio/dictate" ||
		strings.HasPrefix(path, "/gateway/cascade/stream")
}
