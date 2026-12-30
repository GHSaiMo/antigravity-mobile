package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/web"
)

func outputPairingSession(
	out io.Writer,
	errOut io.Writer,
	code string,
	uri string,
	uriOnly bool,
	copyClip bool,
	copyFn func(string) error,
) {
	outputPairingSessionWithOptions(out, errOut, pairingOutputOptions{
		Code:     code,
		URI:      uri,
		URIOnly:  uriOnly,
		CopyClip: copyClip,
		IsTTY:    out == os.Stdout && isInteractiveFile(os.Stdout),
		CopyFn:   copyFn,
	})
}

// buildRouter constructs and wraps the HTTP routing mux with middleware.
func buildRouter(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
) http.Handler {
	return buildRouterWithWSAddr(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, nil)
}

func buildRouterWithWSAddr(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	localWSAddr func() string,
) http.Handler {
	return buildRouterWithHub(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, localWSAddr, nil)
}

type routerOptions struct {
	LocalWSAddr     func() string
	HubMgr          *hub.Hub
	NodeAgent       *hub.NodeAgent
	CLIProxy        *proxy.Proxy
	CLIInsp         inspector.UpstreamDiscoverer
	RelayDisableWeb bool
	StrictReplay    bool
	QuotaAlerter    *cockpit.QuotaAlerterHandle
	GatewayID       string
	ShutdownCtx     context.Context
	OnE2EEHandler   func(*e2ee.Handler)
	OnAdminShutdown func()
}

func activeQuotaProxy(primary, fallback *proxy.Proxy) *proxy.Proxy {
	if primary != nil {
		if port, _ := primary.ActiveUpstream(); port > 0 {
			return primary
		}
	}
	if fallback != nil {
		if port, _ := fallback.ActiveUpstream(); port > 0 {
			return fallback
		}
	}
	return primary
}

func registerProxyRoutes(mux *http.ServeMux, p *proxy.Proxy) {
	// File / Artifact reading endpoints
	// Text previews (logs, source, JSON) compress well; images/PDF/video are skipped by GzipHandler.
	mux.Handle("GET /api/v1/files/content", web.GzipHandler(http.HandlerFunc(p.HandleFileContent)))
	mux.Handle("GET /api/v1/files/raw", web.GzipHandler(http.HandlerFunc(p.HandleFileRaw)))
	mux.Handle("GET /api/v1/files/wechat-chat", web.GzipHandler(http.HandlerFunc(p.HandleWeChatChatArchive)))
	mux.Handle("GET /api/v1/files/zip-entry", web.GzipHandler(http.HandlerFunc(p.HandleZipEntry)))
	// Chat file attachments (documents, archives, source files) uploaded from mobile clients
	mux.HandleFunc("POST /api/v1/attachments", p.HandleAttachmentUpload)
	mux.HandleFunc("GET /api/v1/attachments/", p.HandleAttachmentRead)
	mux.HandleFunc("HEAD /api/v1/attachments/", p.HandleAttachmentRead)

	// Proxy routes: APIs, WebSocket, Artifacts, Gateway status
	mux.Handle("/api/", web.GzipHandler(p))
	mux.Handle("GET /gateway/cascade/steps", web.GzipHandler(http.HandlerFunc(p.HandleCascadeSteps)))
	mux.Handle("GET /gateway/guest/state", web.GzipHandler(http.HandlerFunc(p.HandleGuestState)))
	mux.Handle("POST /gateway/guest/message", web.GzipHandler(http.HandlerFunc(p.HandleGuestMessage)))
	mux.Handle("/gateway/desktop-bundle.js", web.GzipHandler(http.HandlerFunc(p.HandleDesktopBundle)))
	mux.Handle("/gateway/", web.GzipHandler(p))
	mux.Handle("/static/artifacts/", web.GzipHandler(p))
	mux.Handle("/connect-websocket", p)       // WebSocket: must NOT wrap with GzipHandler
	mux.Handle("/voice/ws", p)                // Voice WebSocket: binary Protobuf PCM stream, must NOT wrap with GzipHandler
	mux.Handle("/voice/", web.GzipHandler(p)) // Voice REST routes (/voice/chats, /voice/health, etc.)
	mux.Handle("/exa.language_server_pb.", web.GzipHandler(p))
	mux.Handle("/exa.language_server_pb.LanguageServerService/", web.GzipHandler(p))
}

func wireHubEventSinks(hubMgr *hub.Hub, p *proxy.Proxy) func() {
	if hubMgr == nil {
		return func() {}
	}

	var orderRev, uiPrefsRev, draftsRev, accountEpoch uint64
	if p != nil {
		orderRev, uiPrefsRev, draftsRev, accountEpoch = p.EventWatermarks()
		if st := p.GetConversationOrderStatus(); st.Rev > 0 && uint64(st.Rev) > orderRev {
			orderRev = uint64(st.Rev)
		}
	}
	if prefs := proxy.GetActiveUIPreferences(); prefs.UpdatedAtMs > 0 && uint64(prefs.UpdatedAtMs) > uiPrefsRev {
		uiPrefsRev = uint64(prefs.UpdatedAtMs)
	}
	if gRev := proxy.CurrentDraftsGlobalRev(); gRev > draftsRev {
		draftsRev = gRev
	}
	if ep := cockpit.CurrentAccountEpoch(); ep > accountEpoch {
		accountEpoch = ep
	}
	hubMgr.SetInitialEventWatermarks(orderRev, uiPrefsRev, draftsRev, accountEpoch)

	proxy.SetHubDraftChangeSink(hubMgr.BroadcastDraftEvent)
	proxy.SetHubConversationOrderChangeSink(hubMgr.BroadcastConversationOrderChanged)
	proxy.SetHubUIPreferencesChangeSink(hubMgr.BroadcastUIPreferencesChanged)
	if p != nil {
		p.SetHubAccountSwitchedSink(hubMgr.BroadcastAccountSwitched)
		p.SetHubQuotaChangedSink(hubMgr.BroadcastQuotaChanged)
	}

	return func() {
		proxy.SetHubDraftChangeSink(nil)
		proxy.SetHubConversationOrderChangeSink(nil)
		proxy.SetHubUIPreferencesChangeSink(nil)
		if p != nil {
			p.SetHubAccountSwitchedSink(nil)
			p.SetHubQuotaChangedSink(nil)
		}
	}
}

func buildVirtualNodeHandler(p *proxy.Proxy, insp inspector.UpstreamDiscoverer) http.Handler {
	if isNilUpstreamDiscoverer(insp) {
		insp = nil
	}
	mux := http.NewServeMux()
	registerProxyRoutes(mux, p)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status":   "ok",
			"version":  Version,
			"os":       runtime.GOOS,
			"platform": runtime.GOOS,
		})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		var cur *inspector.InstanceInfo
		if insp != nil {
			cur = insp.Current()
		}
		if cur != nil && cur.IsHealthy && cur.Port > 0 {
			writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
			return
		}
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready"})
	})
	return mux
}

const liveQuotaCacheTTL = 2500 * time.Millisecond

func isTailscaleCGNATAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	// RFC 6598 CGNAT 100.64.0.0/10 (used by Tailscale)
	return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

func wrapForceE2EEHandler(router http.Handler, disableWeb bool) http.Handler {
	guarded := e2ee.RelayGuardMiddlewareWithOptions(router, e2ee.RelayGuardOptions{DisableWeb: disableWeb})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requiresE2EE := auth.IsProxiedRequest(r) ||
			(!auth.IsLoopbackAddr(r.RemoteAddr) && !auth.IsPrivateLANAddr(r.RemoteAddr) && !isTailscaleCGNATAddr(r.RemoteAddr))
		if requiresE2EE {
			ctx := e2ee.WithRelayTransport(r.Context())
			ctx = e2ee.WithForcedE2EEExternalTransport(ctx)
			r = r.WithContext(ctx)
			guarded.ServeHTTP(w, r)
			return
		}
		router.ServeHTTP(w, r)
	})
}

func buildRouterWithHub(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	localWSAddr func() string,
	hubMgr *hub.Hub,
) http.Handler {
	return buildRouterWithOptions(authStore, authHandler, p, insp, startTime, webHandler, authPolicy, routerOptions{
		LocalWSAddr:     localWSAddr,
		HubMgr:          hubMgr,
		RelayDisableWeb: config.GetRelayDisableWeb(),
		StrictReplay:    config.GetStrictE2EEReplay(),
	})
}

func isNilUpstreamDiscoverer(d inspector.UpstreamDiscoverer) bool {
	if d == nil {
		return true
	}
	rv := reflect.ValueOf(d)
	return rv.Kind() == reflect.Ptr && rv.IsNil()
}

func buildRouterWithOptions(
	authStore *auth.AuthStore,
	authHandler *auth.AuthHandler,
	p *proxy.Proxy,
	insp inspector.UpstreamDiscoverer,
	startTime time.Time,
	webHandler http.Handler,
	authPolicy auth.AuthPolicy,
	opts routerOptions,
) http.Handler {
	if isNilUpstreamDiscoverer(insp) {
		insp = nil
	}
	if isNilUpstreamDiscoverer(opts.CLIInsp) {
		opts.CLIInsp = nil
	}
	localWSAddr := opts.LocalWSAddr
	hubMgr := opts.HubMgr
	relayDisableWeb := opts.RelayDisableWeb
	quotaAlerter := opts.QuotaAlerter

	rootMux := http.NewServeMux()
	// Wire auth's MGY_TRUSTED_PROXY_CIDRS predicate into E2EE outer-hop detection so
	// LAN reverse proxies configured via MGY_TRUSTED_PROXY_CIDRS preserve per-client rate buckets.
	e2ee.SetTrustedProxyChecker(auth.IsTrustedProxyAddr)

	// E2EE transport handler (zero-knowledge relay envelope termination)
	e2eeHandler := &e2ee.Handler{
		Identity: authHandler.E2EEIdentity(),
		LookupKey: func(deviceID string) ([]byte, bool) {
			return authStore.GetDeviceE2EEKey(deviceID)
		},
		LookupAEAD: authStore.GetDeviceE2EEAEAD,
		ValidateToken: func(rawToken string) (string, bool) {
			if adminTok := strings.TrimSpace(auth.GetAdminToken()); adminTok != "" && auth.ConstantTimeTokenEquals(rawToken, adminTok) {
				return "admin-local", true
			}
			if strings.HasPrefix(rawToken, auth.GuestTokenPrefix) {
				if sh, _ := authStore.GuestShares().ValidateGuestToken(rawToken); sh != nil {
					return sh.GuestDeviceID, true
				}
				return "", false
			}
			dev, ok := authStore.ValidateToken(rawToken)
			if !ok || dev == nil {
				return "", false
			}
			return dev.DeviceID, true
		},
		PeekTicketDevice: authStore.PeekWSTicketDevice,
		LocalWSAddr:      localWSAddr,
		PairDispatcher:   authHandler.PairFromEncryptedPayload,
		StrictReplay:     opts.StrictReplay,
	}
	if opts.OnE2EEHandler != nil {
		opts.OnE2EEHandler(e2eeHandler)
	}

	// Wire ephemeral single-conversation guest share store into Proxy (and CLIProxy if present).
	if maxTTL := config.GetShareMaxTTL(); maxTTL > 0 {
		authStore.GuestShares().SetMaxTTL(maxTTL)
	}
	if maxTurns := config.GetShareMaxTurns(); maxTurns > 0 {
		authStore.GuestShares().SetMaxTurns(maxTurns)
	}
	explicitShareBaseURL := config.GetShareBaseURL()
	shareBaseURLFn := func(r *http.Request) string {
		if explicitShareBaseURL != "" {
			return explicitShareBaseURL
		}
		if authHandler != nil {
			return authHandler.ShareBaseURLForRequest(r, "")
		}
		return ""
	}
	guestShareCfg := proxy.GuestShareHostConfig{
		Store:            authStore.GuestShares(),
		DisconnectE2EE:   e2eeHandler.DisconnectDevice,
		RevokeSessions:   authStore.RevokeDeviceSessions,
		BaseURLForReq:    shareBaseURLFn,
		RelayWebDisabled: relayDisableWeb,
	}
	if p != nil {
		p.SetGuestShareHostConfig(guestShareCfg)
		if authHandler != nil {
			p.SetDelegatePairChecker(authHandler.CanRequestDelegatePairing)
		}
	}
	if opts.CLIProxy != nil {
		opts.CLIProxy.SetGuestShareHostConfig(guestShareCfg)
		if authHandler != nil {
			opts.CLIProxy.SetDelegatePairChecker(authHandler.CanRequestDelegatePairing)
		}
	}

	// Auth & E2EE endpoints
	rootMux.HandleFunc("/api/v1/auth/pair", authHandler.HandlePair)
	rootMux.HandleFunc("/api/v1/auth/unpair", authHandler.HandleUnpair)
	rootMux.HandleFunc("/api/v1/auth/logout", authHandler.HandleLogout)
	rootMux.HandleFunc("/api/v1/auth/session", authHandler.HandleNewPairingSession)
	rootMux.HandleFunc("/api/v1/auth/device-pair-session", authHandler.HandleDevicePairSession)
	rootMux.HandleFunc("/api/v1/auth/device-pair-session/", authHandler.HandleDevicePairSession)
	rootMux.HandleFunc("/api/v1/auth/endpoints", authHandler.HandleEndpoints)
	rootMux.HandleFunc("POST /api/v1/auth/e2ee/upgrade", authHandler.HandleE2EEUpgrade)
	rootMux.HandleFunc("POST /api/v1/auth/ws-ticket", authHandler.HandleWSTicket)
	rootMux.HandleFunc(adminShutdownEndpointPath, newAdminShutdownHandler(opts.OnAdminShutdown))
	rootMux.HandleFunc(adminPairSessionsPrefix, newAdminPairSessionWaitHandler(authHandler, opts.ShutdownCtx))
	rootMux.HandleFunc(adminSendEndpointPath, newAdminSendHandler(p, opts.CLIProxy))
	rootMux.HandleFunc("/api/v1/e2ee/rpc", e2eeHandler.HandleRPC)
	rootMux.HandleFunc("/api/v1/e2ee/pair", e2eeHandler.HandleEncryptedPair)
	rootMux.HandleFunc("/api/v1/e2ee/ws", e2eeHandler.HandleWS)
	rootMux.HandleFunc("/api/v1/devices/", authHandler.HandleDevices)
	rootMux.HandleFunc("/api/v1/devices", authHandler.HandleDevices)
	rootMux.HandleFunc("/api/v1/shares", p.HandleShares)
	rootMux.HandleFunc("/api/v1/shares/", p.HandleShareByID)

	// Mobile push token registration endpoint (supports iOS APNs Alert/LiveActivity & Android FCM)
	setJSONDeadline := func(w http.ResponseWriter) {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(30 * time.Second))
	}

	rootMux.HandleFunc("POST /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		var req struct {
			Platform              string `json:"platform"`
			TokenType             string `json:"token_type"` // "alert" | "live_activity_start" | "live_activity_update" | "preferences"
			Token                 string `json:"token"`
			FCMToken              string `json:"fcm_token"`
			DeviceToken           string `json:"device_token"`
			APNSEnv               string `json:"apns_env"` // "production" | "sandbox"
			CascadeID             string `json:"cascade_id"`
			DeviceID              string `json:"device_id"`
			NotificationsEnabled  *bool  `json:"notifications_enabled"`
			LiveActivitiesEnabled *bool  `json:"live_activities_enabled"`
			SoundComplete         string `json:"sound_complete"`
			SoundAction           string `json:"sound_action"`
			SoundError            string `json:"sound_error"`
			Lang                  string `json:"lang"`
			ShowGatewayLabel      *bool  `json:"show_gateway_label"`
			GatewayLabel          string `json:"gateway_label"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "invalid_json", "api.err.invalid_json")
			return
		}

		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			// Under TrustLAN, still allow genuinely paired clients carrying a valid Bearer/Cookie device token
			// while promoting authedDev so per-device ownership checks remain strictly enforced.
			var pairedDev *auth.PairedDevice
			if tok := auth.ExtractToken(r); tok != "" && authStore != nil {
				if dev, ok := authStore.ValidateToken(tok); ok && dev != nil {
					pairedDev = dev
				}
			}
			if pairedDev == nil {
				writeGatewayAPIError(w, r, http.StatusForbidden, "pairing_required_push", "api.err.pairing_required_push")
				return
			}
			authedDev = pairedDev
		}

		platform := strings.ToLower(strings.TrimSpace(req.Platform))
		tokenType := strings.ToLower(strings.TrimSpace(req.TokenType))
		pushToken := strings.TrimSpace(req.Token)
		if pushToken == "" {
			pushToken = strings.TrimSpace(req.FCMToken)
		}
		if pushToken == "" {
			pushToken = strings.TrimSpace(req.DeviceToken)
		}

		requestedID := strings.TrimSpace(req.DeviceID)
		deviceID := requestedID
		if authedDev != nil && authedDev.DeviceID != "" {
			if authedDev.DeviceID != "admin-local" {
				// LOW-01: Non-admin paired devices may only register/modify their own device_id.
				if requestedID != "" && requestedID != authedDev.DeviceID {
					writeGatewayAPIError(w, r, http.StatusForbidden, "cannot_modify_other_push", "api.err.cannot_modify_other_push")
					return
				}
				deviceID = authedDev.DeviceID
			} else if deviceID == "" {
				deviceID = authedDev.DeviceID
			}
		}

		// Apple APNs native push & Live Activity registration path (iOS + standalone watchOS)
		if platform == "ios" || platform == "watchos" || (platform != "android" && (tokenType == "alert" || tokenType == "live_activity_start" || tokenType == "live_activity_update" || tokenType == "preferences")) {
			apnsPlatform := "ios"
			if platform == "watchos" {
				apnsPlatform = "watchos"
			}
			if deviceID == "" {
				if apnsPlatform == "watchos" {
					deviceID = "watchos-default"
				} else {
					deviceID = "ios-default"
				}
			}

			sink, _ := p.NotificationSink().(*notifier.Notifier)
			if sink == nil || sink.APNsClient() == nil {
				writeGatewayAPIError(w, r, http.StatusServiceUnavailable, "apns_disabled", "api.err.apns_disabled")
				return
			}
			store := sink.APNsClient().Store()
			if tokenType == "" {
				tokenType = "alert"
			}

			var err error
			switch tokenType {
			case "alert":
				err = store.UpsertAlertToken(deviceID, apnsPlatform, pushToken, req.APNSEnv, req.NotificationsEnabled, req.LiveActivitiesEnabled)
				if err == nil && (req.SoundComplete != "" || req.SoundAction != "" || req.SoundError != "") {
					err = store.UpdateSoundPreferences(deviceID, req.SoundComplete, req.SoundAction, req.SoundError)
				}
			case "live_activity_start":
				err = store.UpsertLiveActivityStartToken(deviceID, apnsPlatform, pushToken, req.APNSEnv, req.LiveActivitiesEnabled)
			case "live_activity_update":
				err = store.UpsertLiveActivityToken(deviceID, apnsPlatform, req.CascadeID, pushToken, req.APNSEnv)
			case "preferences":
				err = store.UpdatePreferences(deviceID, req.NotificationsEnabled, req.LiveActivitiesEnabled)
				if err == nil && (req.SoundComplete != "" || req.SoundAction != "" || req.SoundError != "") {
					err = store.UpdateSoundPreferences(deviceID, req.SoundComplete, req.SoundAction, req.SoundError)
				}
			default:
				writeGatewayAPIError(w, r, http.StatusBadRequest, "unsupported_token_type", "api.err.unsupported_token_type")
				return
			}
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if strings.TrimSpace(req.Lang) != "" {
				_ = store.UpdateLanguage(deviceID, req.Lang)
			}
			if req.ShowGatewayLabel != nil || strings.TrimSpace(req.GatewayLabel) != "" {
				_ = store.UpdateGatewayLabel(deviceID, req.ShowGatewayLabel, req.GatewayLabel)
			}

			if tokenType == "live_activity_update" {
				if la := sink.LiveActivity(); la != nil && strings.TrimSpace(req.CascadeID) != "" {
					cid := strings.TrimSpace(req.CascadeID)
					devID := deviceID
					tok := pushToken
					cliP := opts.CLIProxy
					la.ScheduleReconcileLateUpdateToken(
						opts.ShutdownCtx,
						devID,
						cid,
						tok,
						func(reconcileCtx context.Context, id string) (*proxy.TrajectoryDetails, error) {
							var (
								owner   *proxy.Proxy
								details *proxy.TrajectoryDetails
								err     error
							)
							if p != nil {
								details, err = p.FetchTrajectoryDetailsContext(reconcileCtx, id, 250*time.Millisecond)
								if err == nil && details != nil {
									owner = p
								}
							}
							if owner == nil && cliP != nil {
								details, err = cliP.FetchTrajectoryDetailsContext(reconcileCtx, id, 250*time.Millisecond)
								if err == nil && details != nil {
									owner = cliP
								}
							}
							if owner == nil || details == nil {
								return details, err
							}
							if !details.HasRunningSubagents && owner.HasActiveSubagentOrSwarm(id, 2*time.Second) {
								details.HasRunningSubagents = true
							}
							return details, nil
						},
						func(id string) bool {
							if p != nil && len(p.PeekCachedPendingImmediateMessages(id)) > 0 {
								return true
							}
							if cliP != nil && len(cliP.PeekCachedPendingImmediateMessages(id)) > 0 {
								return true
							}
							return false
						},
					)
				}
			}

			slog.Info(fmt.Sprintf("[PushToken] 📱 Registered %s %s token (%s)", apnsPlatform, tokenType, config.RedactFCMKey(pushToken)),
				"device_id", deviceID, "env", req.APNSEnv)
			writeJSON(w, http.StatusOK, map[string]any{
				"status":     "ok",
				"platform":   apnsPlatform,
				"token_type": tokenType,
				"device_id":  deviceID,
			})
			return
		}

		// Multi-device Android FCM registration & preferences path
		if tokenType != "preferences" && pushToken == "" {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "token_required", "api.err.token_required")
			return
		}
		if deviceID == "" {
			deviceID = "android-default"
		}

		sink, ok := p.NotificationSink().(*notifier.Notifier)
		if !ok || sink == nil {
			cfg := config.GetNotificationConfig()
			if tokenType != "preferences" {
				cfg.FCMDeviceToken = pushToken
				cfg.FCMEnabled = true
				if req.NotificationsEnabled == nil || *req.NotificationsEnabled {
					cfg.Enabled = true
				}
			}
			newNotif := notifier.NewNotifier(cfg)
			gwID, gwName := p.GatewayIdentity()
			newNotif.SetGatewayIdentity(gwID, gwName)
			newNotif.SetUpstreamCLIChecker(p.IsCLIUpstream)
			newNotif.SetUpstreamAppIdentityResolver(p.UpstreamDesktopAppIdentity)
			p.SetNotificationSink(newNotif)
			sink = newNotif
		}
		fcmToken := pushToken
		if tokenType == "preferences" {
			fcmToken = ""
		}
		if err := sink.UpsertFCMDeviceWithSounds(
			deviceID,
			fcmToken,
			req.Lang,
			req.NotificationsEnabled,
			req.ShowGatewayLabel,
			req.GatewayLabel,
			req.SoundComplete,
			req.SoundAction,
			req.SoundError,
		); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if req.LiveActivitiesEnabled != nil {
			if err := sink.UpdateFCMLiveActivitiesPreference(deviceID, req.LiveActivitiesEnabled); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
		}

		respPlatform := strings.TrimSpace(req.Platform)
		if respPlatform == "" {
			respPlatform = "android"
		}
		if tokenType == "preferences" {
			slog.Info("[PushToken] 🔔 Updated Android push preferences",
				"device_id", deviceID,
				"sound_complete", req.SoundComplete,
				"sound_action", req.SoundAction,
				"sound_error", req.SoundError,
			)
			writeJSON(w, http.StatusOK, map[string]string{
				"status":     "ok",
				"platform":   respPlatform,
				"token_type": "preferences",
				"device_id":  deviceID,
				"message":    "push preferences updated successfully",
			})
			return
		}

		slog.Info(fmt.Sprintf("[PushToken] 📱 Registered %s push token: %s", respPlatform, config.RedactFCMKey(pushToken)), "device_id", deviceID)
		writeJSON(w, http.StatusOK, map[string]string{
			"status":    "ok",
			"platform":  respPlatform,
			"device_id": deviceID,
			"message":   "push token registered successfully",
		})
	})

	// Smart notification alert preferences (task completion, stall, cache miss, quota alerts)
	rootMux.HandleFunc("GET /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			writeJSON(w, http.StatusOK, sink.AlertPreferencesWithCapabilities())
			return
		}
		writeJSON(w, http.StatusOK, notifier.DefaultAlertPreferences())
	})

	rootMux.HandleFunc("POST /api/v1/push/preferences", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			// Under TrustLAN, still allow genuinely paired clients carrying a valid Bearer/Cookie device token.
			pairedOverLAN := false
			if tok := auth.ExtractToken(r); tok != "" && authStore != nil {
				if dev, ok := authStore.ValidateToken(tok); ok && dev != nil {
					pairedOverLAN = true
				}
			}
			if !pairedOverLAN {
				writeGatewayAPIError(w, r, http.StatusForbidden, "pairing_required_prefs", "api.err.pairing_required_prefs")
				return
			}
		}
		var patch notifier.AlertPreferencesPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&patch); err != nil {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "invalid_json", "api.err.invalid_json")
			return
		}
		sink, ok := p.NotificationSink().(*notifier.Notifier)
		if !ok || sink == nil {
			writeGatewayAPIError(w, r, http.StatusServiceUnavailable, "notifier_unavailable", "api.err.notifier_unavailable")
			return
		}
		updated, err := sink.UpdateAlertPreferences(patch)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		supported := sink.DesktopPresenceSupported()
		fgSupported := sink.DesktopForegroundSupported()
		updated.DesktopPresenceSupported = &supported
		updated.DesktopForegroundSupported = &fgSupported
		slog.Info("[PushPrefs] Updated notification alert preferences",
			"task_approval", updated.TaskApproval,
			"task_completion", updated.TaskCompletion,
			"task_error", updated.TaskError,
			"task_stall", updated.TaskStall,
			"cache_miss", updated.CacheMiss,
			"cache_miss_mode", updated.CacheMissMode,
			"quota_low", updated.QuotaLow,
			"quota_bonus_reset", updated.QuotaBonusReset,
			"quota_anomaly", updated.QuotaAnomaly,
			"desktop_active_mute", updated.DesktopActiveMute,
			"desktop_idle_seconds", updated.DesktopIdleSeconds,
			"desktop_active_mute_approvals", updated.DesktopActiveMuteApprovals,
			"desktop_approval_delay_seconds", updated.DesktopApprovalDelaySeconds,
			"mute_app_push_when_external_active", updated.MuteAppPushWhenExternalActive,
			"quiet_hours_enabled", updated.QuietHoursEnabled,
			"quiet_hours_start", updated.QuietHoursStart,
			"quiet_hours_end", updated.QuietHoursEnd,
			"quiet_hours_allow", updated.QuietHoursAllow,
			"quiet_hours_tz", updated.QuietHoursTZ,
			"desktop_presence_supported", supported,
			"desktop_foreground_supported", fgSupported,
		)
		writeJSON(w, http.StatusOK, updated)
	})

	// External push channels management (Bark / Feishu / DingTalk / Telegram / Generic Webhook)
	registerPushChannelRoutes(rootMux, authStore, p, setJSONDeadline)

	// Read-only background shadow audit summary for prompt cache miss monitoring
	rootMux.HandleFunc("GET /api/v1/audit/cache-miss", func(w http.ResponseWriter, r *http.Request) {
		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			if aud := sink.CacheMissAuditor(); aud != nil {
				writeJSON(w, http.StatusOK, aud.Summary())
				return
			}
		}
		writeJSON(w, http.StatusOK, notifier.CacheMissAuditSummary{Mode: notifier.CacheMissAlertMode()})
	})

	// Mobile push token removal endpoint (called when unpairing or disabling notifications/Live Activities)
	rootMux.HandleFunc("DELETE /api/v1/device/push-token", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			var pairedDev *auth.PairedDevice
			if tok := auth.ExtractToken(r); tok != "" && authStore != nil {
				if dev, ok := authStore.ValidateToken(tok); ok && dev != nil {
					pairedDev = dev
				}
			}
			if pairedDev == nil {
				writeGatewayAPIError(w, r, http.StatusForbidden, "pairing_required_push_remove", "api.err.pairing_required_push_remove")
				return
			}
			authedDev = pairedDev
		}
		requestedID := strings.TrimSpace(r.URL.Query().Get("device_id"))
		deviceID := requestedID
		if authedDev != nil && authedDev.DeviceID != "" {
			if authedDev.DeviceID != "admin-local" {
				if requestedID != "" && requestedID != authedDev.DeviceID {
					writeGatewayAPIError(w, r, http.StatusForbidden, "cannot_remove_other_push", "api.err.cannot_remove_other_push")
					return
				}
				deviceID = authedDev.DeviceID
			} else if deviceID == "" {
				deviceID = authedDev.DeviceID
			}
		}
		if deviceID == "" {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "device_id_required", "api.err.device_id_required")
			return
		}
		tokenType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("token_type")))
		cascadeID := strings.TrimSpace(r.URL.Query().Get("cascade_id"))

		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			if store := sink.PushStore(); store != nil {
				switch tokenType {
				case "live_activity_update":
					if cascadeID != "" {
						store.RemoveLiveActivityToken(deviceID, cascadeID)
					}
				case "alert":
					store.ClearAlertToken(deviceID, "")
				case "fcm":
					store.ClearFCMToken(deviceID, "")
				case "live_activity_start":
					store.ClearLiveActivityStartToken(deviceID, "")
				default:
					store.RemoveDevice(deviceID)
				}
			}
		}

		writeJSON(w, http.StatusOK, map[string]string{
			"status":    "ok",
			"device_id": deviceID,
		})
	})

	// Cockpit endpoints (using the same live quota snapshot helpers as the quota guardian)
	rootMux.Handle("GET /api/v1/cockpit/quotas", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		qp := activeQuotaProxy(p, opts.CLIProxy)
		quotas, liveEmail, hasLive, err := fetchQuotaPanelSnapshot(qp, true)
		if err != nil {
			slog.Warn("[Cockpit] GetQuotas failed", "err", err)
			writeGatewayAPIError(w, r, http.StatusInternalServerError, "load_quotas_failed", "api.err.load_quotas_failed")
			return
		}
		if liveEmail != "" {
			liveTier := ""
			if hasLive && quotas != nil && quotas.CurrentAccount != nil && strings.EqualFold(quotas.CurrentAccount.Email, liveEmail) {
				liveTier = quotas.CurrentAccount.SubscriptionTier
			}
			p.ObserveLiveAccountStatus(liveEmail, liveTier)
		}
		writeJSON(w, http.StatusOK, localizeQuotaResponseForLang(quotas, proxy.ResolveDesktopLang(r)))
		if hasLive && quotaAlerter != nil {
			go quotaAlerter.ObserveSnapshot(quotas, liveEmail)
		}
	})))
	rootMux.Handle("GET /api/v1/cockpit/tokens/history", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("force") == "true"
		history, err := cockpit.GetTokenHistory(force)
		if err != nil {
			slog.Warn("[Cockpit] GetTokenHistory failed", "err", err)
			writeGatewayAPIError(w, r, http.StatusInternalServerError, "load_token_history_failed", "api.err.load_token_history_failed")
			return
		}
		writeJSON(w, http.StatusOK, history)
	})))
	rootMux.Handle("POST /api/v1/cockpit/refresh", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		mode := cockpit.ParseRefreshMode(r.URL.Query().Get("mode"))
		cockpit.InvalidateQuotaCache()
		qp := activeQuotaProxy(p, opts.CLIProxy)
		var port int
		var token string
		if qp != nil {
			port, token = qp.ActiveUpstream()
		}
		epoch := cockpit.CurrentAccountEpoch()
		live, liveEmail, upstreamProbed, signedOut, usedStaleBuckets := fetchLiveQuotaDetailed(qp, true)
		if liveEmail == "" && !upstreamProbed && !signedOut && qp != nil {
			liveEmail, _, _ = qp.GetActiveUserStatus()
		}

		var outcome cockpit.RefreshOutcome
		if !config.StrictAntigravityDataDirEnabled() && cockpit.IsCockpitInstalled() {
			slog.Info("[Cockpit] Triggering backup quota refresh...", "mode", mode)
			_, outcome = cockpit.RefreshBackupQuotas(mode, liveEmail)
			if outcome.Err != nil {
				slog.Warn("[Cockpit] Backup quota refresh warning", "mode", mode, "status", outcome.Status, "err", outcome.Err)
			}
		} else {
			outcome.Status = cockpit.RefreshStatusNoBackups
		}

		quotas, err := cockpit.BuildQuotaResponse(live, liveEmail)
		if err != nil {
			writeGatewayAPIError(w, r, http.StatusInternalServerError, "load_quotas_failed", "api.err.load_quotas_failed")
			return
		}
		usedStaleFallback := usedStaleBuckets
		if quotas != nil && quotas.CurrentAccount == nil && !signedOut {
			if applyLastGoodLiveQuotaFallback(qp, port, token, epoch, quotas, signedOut) {
				usedStaleFallback = true
			}
		}
		quotas.RefreshStatus = outcome.Status
		quotas.CooldownRemainingSec = outcome.CooldownRemainingSec
		slog.Info("[Cockpit] Quota refresh handled", "mode", mode, "status", outcome.Status, "cooldown_remaining_sec", outcome.CooldownRemainingSec)
		if liveEmail != "" {
			liveTier := ""
			if live != nil {
				liveTier = live.SubscriptionTier
			}
			p.ObserveLiveAccountStatus(liveEmail, liveTier)
		}
		if outcome.Status == cockpit.RefreshStatusRefreshed {
			p.BroadcastQuotaChanged(liveEmail, cockpit.CurrentAccountEpoch(), "manual_refresh")
		}
		writeJSON(w, http.StatusOK, localizeQuotaResponseForLang(quotas, proxy.ResolveDesktopLang(r)))
		if live != nil && !usedStaleFallback && quotaAlerter != nil {
			go quotaAlerter.ObserveSnapshot(quotas, liveEmail)
		}
	})))
	rejectUnpairedLAN := func(w http.ResponseWriter, r *http.Request, msg string) bool {
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			if tok := auth.ExtractToken(r); tok != "" {
				if adminTok := strings.TrimSpace(auth.GetAdminToken()); adminTok != "" && auth.ConstantTimeTokenEquals(tok, adminTok) {
					return false
				}
				if authStore != nil {
					if dev, ok := authStore.ValidateToken(tok); ok && dev != nil {
						return false
					}
				}
			}
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": msg,
				"code":  "PAIRING_REQUIRED",
			})
			return true
		}
		return false
	}
	rootMux.HandleFunc("POST /api/v1/cockpit/switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectUnpairedLAN(w, r, "forbidden: pairing required to switch host account") {
			return
		}
		var req struct {
			AccountID string `json:"account_id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil || strings.TrimSpace(req.AccountID) == "" {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "account_id_required", "api.err.account_id_required")
			return
		}
		targetID := strings.TrimSpace(req.AccountID)
		if !cockpit.IsSafeAccountIdentifier(targetID) {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "invalid_account_id", "api.err.invalid_account_id")
			return
		}
		if config.StrictAntigravityDataDirEnabled() {
			status, code, msg := classifyCockpitSwitchError(proxy.ResolveDesktopLang(r), cockpit.ErrSwitchProfileIsolated)
			writeJSON(w, status, map[string]string{"error": msg, "code": code})
			return
		}
		if cockpit.IsAccountBackendDisabled() {
			status, code, msg := classifyCockpitSwitchError(proxy.ResolveDesktopLang(r), cockpit.ErrAccountBackendDisabled)
			writeJSON(w, status, map[string]string{"error": msg, "code": code})
			return
		}
		if !cockpit.IsCockpitInstalled() {
			msg := proxy.LocalizeAPITextForLang(proxy.ResolveDesktopLang(r), cockpit.AccountInstallHint())
			writeJSON(w, http.StatusConflict, map[string]string{"error": msg, "code": "COCKPIT_REQUIRED"})
			return
		}
		savedPermMode := p.CaptureGlobalPermissionForSwitch(r.Context())
		doneSwitch := p.BeginOwnedAccountSwitch()
		defer doneSwitch()
		if opts.CLIProxy != nil {
			doneCLISwitch := opts.CLIProxy.BeginOwnedAccountSwitch()
			defer doneCLISwitch()
		}
		slog.Info(fmt.Sprintf("[Cockpit] Switching account to: %s (quit Antigravity first, then Cockpit inject+relaunch)", logx.MaskEmail(targetID)))
		if err := cockpit.SwitchAccount(targetID); err != nil {
			status, code, msg := classifyCockpitSwitchError(proxy.ResolveDesktopLang(r), err)
			slog.Warn("[Cockpit] SwitchAccount failed", "code", code, "err", err)
			writeJSON(w, status, map[string]string{"error": msg, "code": code})
			return
		}
		rescanInspectorAfterSwitch(r.Context(), insp, postSwitchRescanMaxWait, postSwitchRescanInterval)
		switchedEmail, epoch := p.FinalizeAccountSwitch(r.Context(), targetID, "manual_switch", savedPermMode)
		syncDualCLIProxyAfterSwitch(r.Context(), opts.CLIProxy, opts.CLIInsp, switchedEmail, epoch, "manual_switch")
		slog.Info(fmt.Sprintf("[Cockpit] Account switched successfully to: %s (epoch=%d)", logx.MaskEmail(switchedEmail), epoch))
		writeJSON(w, http.StatusOK, map[string]any{
			"status":        "ok",
			"message":       "account switched successfully",
			"account_id":    targetID,
			"email":         switchedEmail,
			"account_epoch": epoch,
		})
	})
	rootMux.Handle("POST /api/v1/cockpit/claim-banked-reset", web.GzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectUnpairedLAN(w, r, "forbidden: pairing required to claim banked quota reset") {
			return
		}
		var req struct {
			ResetID        string `json:"reset_id"`
			ResetIDCamel   string `json:"resetId"`
			RequestID      string `json:"request_id"`
			RequestIDCamel string `json:"requestId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "api.err.invalid_request")
			return
		}
		resetID := strings.TrimSpace(req.ResetID)
		if resetID == "" {
			resetID = strings.TrimSpace(req.ResetIDCamel)
		}
		if !cockpit.IsSafeResetID(resetID) {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "INVALID_RESET_ID", "api.err.reset_id_required")
			return
		}
		requestID := strings.TrimSpace(req.RequestID)
		if requestID == "" {
			requestID = strings.TrimSpace(req.RequestIDCamel)
		}

		uiLang := proxy.ResolveDesktopLang(r)
		qp := activeQuotaProxy(p, opts.CLIProxy)
		if qp == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": bankedResetUpstreamUnavailableMessage(uiLang), "code": "UPSTREAM_UNAVAILABLE"})
			return
		}
		port, token := qp.ActiveUpstream()
		if port == 0 {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": bankedResetUpstreamUnavailableMessage(uiLang), "code": "UPSTREAM_UNAVAILABLE"})
			return
		}

		claimRes, err := claimBankedQuotaResetFn(r.Context(), nil, qp.UpstreamBaseURL(port), token, resetID, requestID)
		if err != nil {
			status, code, msg := classifyBankedResetClaimError(uiLang, err)
			slog.Warn("[Cockpit] ClaimBankedQuotaReset failed", "code", code, "status", status, "err", err)
			writeJSON(w, status, map[string]string{"error": msg, "code": code})
			return
		}

		cockpit.InvalidateQuotaCache()
		epoch := cockpit.CurrentAccountEpoch()
		live, liveEmail, upstreamProbed, signedOut, usedStaleBuckets := fetchLiveQuotaDetailed(qp, true)
		if liveEmail == "" && !upstreamProbed && !signedOut {
			liveEmail, _, _ = qp.GetActiveUserStatus()
		}
		if claimRes != nil && claimRes.HasSummary() && live != nil {
			claimRes.ApplyTo(live)
			// Refresh in-memory live cache with the authoritative post-claim snapshot
			// so concurrent GET /api/v1/cockpit/quotas immediately sees 100% limits.
			updateLiveQuotaCacheAfterClaim(qp, live)
		}

		quotas, err := cockpit.BuildQuotaResponse(live, liveEmail)
		if err != nil {
			slog.Warn("[Cockpit] BuildQuotaResponse after claim failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": bankedResetQuotaReloadFailedMessage(uiLang), "code": "QUOTA_RELOAD_FAILED"})
			return
		}
		usedStaleFallback := usedStaleBuckets
		if quotas != nil && quotas.CurrentAccount == nil && !signedOut {
			if applyLastGoodLiveQuotaFallback(qp, port, token, epoch, quotas, signedOut) {
				if claimRes != nil && claimRes.HasSummary() && quotas.CurrentAccount != nil {
					claimRes.ApplyTo(quotas.CurrentAccount)
					cockpit.ApplyQuotaTokenEstimatesReadOnly(quotas, time.Now())
					updateLiveQuotaCacheAfterClaim(qp, quotas.CurrentAccount)
				}
				usedStaleFallback = true
			}
		}
		if liveEmail != "" {
			liveTier := ""
			if live != nil {
				liveTier = live.SubscriptionTier
			}
			p.ObserveLiveAccountStatus(liveEmail, liveTier)
		}
		p.BroadcastQuotaChanged(liveEmail, cockpit.CurrentAccountEpoch(), "banked_reset_claimed")
		writeJSON(w, http.StatusOK, localizeQuotaResponseForLang(quotas, proxy.ResolveDesktopLang(r)))
		if live != nil && !usedStaleFallback && quotaAlerter != nil {
			go quotaAlerter.ObserveSnapshot(quotas, liveEmail)
		}
	})))
	rootMux.HandleFunc("GET /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		writeJSON(w, http.StatusOK, cockpit.GetAutoSwitchResponse())
	})
	rootMux.HandleFunc("POST /api/v1/cockpit/auto-switch", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectUnpairedLAN(w, r, "forbidden: pairing required to modify auto-switch settings") {
			return
		}
		if config.StrictAntigravityDataDirEnabled() {
			status, code, msg := classifyCockpitSwitchError(proxy.ResolveDesktopLang(r), cockpit.ErrSwitchProfileIsolated)
			writeJSON(w, status, map[string]string{"error": msg, "code": code})
			return
		}
		if cockpit.IsAccountBackendDisabled() {
			status, code, msg := classifyCockpitSwitchError(proxy.ResolveDesktopLang(r), cockpit.ErrAccountBackendDisabled)
			writeJSON(w, status, map[string]string{"error": msg, "code": code})
			return
		}
		var patch cockpit.AutoSwitchConfigPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&patch); err != nil {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "invalid_request", "api.err.invalid_request")
			return
		}
		resp, err := cockpit.UpdateAutoSwitchConfig(patch)
		if err != nil {
			if errors.Is(err, cockpit.ErrSwitchProfileIsolated) || errors.Is(err, cockpit.ErrAccountBackendDisabled) {
				status, code, msg := classifyCockpitSwitchError(proxy.ResolveDesktopLang(r), err)
				writeJSON(w, status, map[string]string{"error": msg, "code": code})
				return
			}
			slog.Warn("[AutoSwitch] failed to update config", "err", err)
			writeGatewayAPIError(w, r, http.StatusInternalServerError, "save_auto_switch_failed", "api.err.save_auto_switch_failed")
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})
	rootMux.HandleFunc("GET /api/v1/cockpit/quota-warmup", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		writeJSON(w, http.StatusOK, cockpit.GetQuotaWarmupResponse())
	})
	rootMux.HandleFunc("POST /api/v1/cockpit/quota-warmup", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectUnpairedLAN(w, r, "forbidden: pairing required to modify quota warmup settings") {
			return
		}
		var patch cockpit.QuotaWarmupConfigPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&patch); err != nil {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "invalid_request", "api.err.invalid_request")
			return
		}
		resp, err := cockpit.UpdateQuotaWarmupConfig(patch)
		if err != nil {
			slog.Warn("[QuotaWarmup] failed to update config", "err", err)
			writeGatewayAPIError(w, r, http.StatusInternalServerError, "save_quota_warmup_failed", "api.err.save_auto_switch_failed")
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})
	rootMux.HandleFunc("POST /api/v1/cockpit/quota-warmup/trigger", func(w http.ResponseWriter, r *http.Request) {
		if rejectUnpairedLAN(w, r, "forbidden: pairing required to trigger quota warmup") {
			return
		}
		qp := activeQuotaProxy(p, opts.CLIProxy)
		if qp == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"error": "Antigravity language server unavailable",
				"code":  "UPSTREAM_UNAVAILABLE",
			})
			return
		}
		liveEmail, _, _ := qp.GetActiveUserStatus()
		resp, err := cockpit.TriggerQuotaWarmupNow(r.Context(), cockpit.QuotaWarmupRuntime{
			ExecuteWarmup: func(ctx context.Context, modelID string) (cockpit.QuotaWarmupExecResult, error) {
				return qp.RunQuotaWarmup(ctx, modelID)
			},
			RefreshAfter: func(ctx context.Context) {
				cockpit.InvalidateQuotaCache()
				_, _, _, _ = fetchQuotaPanelSnapshot(qp, false)
				qp.BroadcastQuotaChanged(liveEmail, cockpit.CurrentAccountEpoch(), "quota_warmup_manual")
			},
		})
		if err != nil {
			if errors.Is(err, cockpit.ErrQuotaWarmupAlreadyRunning) {
				writeJSON(w, http.StatusConflict, map[string]string{
					"error": err.Error(),
					"code":  "WARMUP_ALREADY_RUNNING",
				})
				return
			}
			if errors.Is(err, cockpit.ErrQuotaWarmupUnavailable) {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{
					"error": err.Error(),
					"code":  "UPSTREAM_UNAVAILABLE",
				})
				return
			}
			writeJSON(w, http.StatusBadGateway, resp)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// Shared proxy, file, attachment, WebSocket, and ConnectRPC routes
	registerProxyRoutes(rootMux, p)
	// Standalone fallback for /gateway/hub/status (Hub mode intercepts this in hubMgr.WrapHandler before rootMux).
	rootMux.HandleFunc("GET /gateway/hub/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": false,
			"mode":    "standalone",
			"nodes":   []any{},
		})
	})

	// Version, health and readiness probes
	rootMux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"version":  Version,
			"app_name": "Multigravity",
			"os":       runtime.GOOS,
		}
		// Advertise local_shutdown / local_pair_wait capabilities & gateway_id strictly to direct loopback probes
		// so remote, proxied, or E2EE relay callers observe zero extra surface.
		if auth.IsLoopbackAddr(r.RemoteAddr) && !auth.IsProxiedRequest(r) && !e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			resp["local_shutdown"] = opts.OnAdminShutdown != nil
			resp["local_pair_wait"] = authHandler != nil
			resp["local_pair_quiet"] = authHandler != nil
			resp["local_send"] = p != nil || opts.CLIProxy != nil
			if strings.TrimSpace(opts.GatewayID) != "" {
				resp["gateway_id"] = strings.TrimSpace(opts.GatewayID)
			}
		}
		writeJSON(w, http.StatusOK, resp)
	})
	rootMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		pk := authHandler.E2EEPubKey()
		if e2ee.IsRelayTransport(r.Context()) && relayDisableWeb {
			if pk != "" {
				w.Header().Set(e2ee.HeaderE2EECaps, e2ee.SupportedCaps)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"status":        "ok",
				"e2ee":          pk != "",
				"e2ee_required": true,
				"e2ee_caps":     e2ee.SupportedCapsList(),
			})
			return
		}
		resp := map[string]any{
			"status":   "ok",
			"version":  Version,
			"os":       runtime.GOOS,
			"platform": runtime.GOOS,
		}
		if pk != "" {
			w.Header().Set(e2ee.HeaderE2EECaps, e2ee.SupportedCaps)
			resp["e2ee"] = true
			resp["e2ee_pub"] = pk
			resp["e2ee_caps"] = e2ee.SupportedCapsList()
		}
		if e2ee.IsRelayTransport(r.Context()) {
			resp["e2ee_required"] = true
		}
		writeJSON(w, http.StatusOK, resp)
	})
	rootMux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		var cur *inspector.InstanceInfo
		if insp != nil {
			cur = insp.Current()
		}
		isReady := cur != nil && cur.IsHealthy && cur.Port > 0
		status := "ready"
		httpCode := http.StatusOK
		if !isReady {
			status = "not_ready"
			httpCode = http.StatusServiceUnavailable
		}
		writeJSON(w, httpCode, map[string]any{
			"status":         status,
			"version":        Version,
			"os":             runtime.GOOS,
			"platform":       runtime.GOOS,
			"uptime_seconds": int(time.Since(startTime).Seconds()),
		})
	})

	// Desktop static assets (direct endpoints)
	rootMux.HandleFunc("GET /main.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /jetbox.css", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /compiled_tailwind.css", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /prism_bundle.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /diff_worker.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /audio_processor.js", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /icon.png", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /antigravityCascadeDone.mp3", p.HandleDesktopStatic)
	rootMux.HandleFunc("GET /antigravityActionRequired.mp3", p.HandleDesktopStatic)
	rootMux.Handle("/workers/", http.HandlerFunc(p.HandleDesktopStatic))
	rootMux.Handle("/symbols-icons/", http.HandlerFunc(p.HandleDesktopStatic))
	rootMux.Handle("/i18n/", http.HandlerFunc(p.HandleDesktopStatic))

	// Dedicated direct endpoints for Desktop and PWA
	desktopIndexGzipHandler := web.GzipHandler(http.HandlerFunc(p.HandleDesktopIndex))
	rootMux.HandleFunc("GET /desktop", func(w http.ResponseWriter, r *http.Request) {
		if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
			serveDesktopRelayShellPage(w, r)
			return
		}
		if !authHandler.RequestAuthorized(r) {
			if e2ee.IsE2EEDecrypted(r.Context()) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			serveDesktopPairingPage(w, r)
			return
		}
		desktopIndexGzipHandler.ServeHTTP(w, r)
	})
	rootMux.HandleFunc("GET /pwa", webHandler.ServeHTTP)
	serveShareShell := func(w http.ResponseWriter, r *http.Request) {
		clone := r.Clone(r.Context())
		clone.URL.Path = "/share.html"
		webHandler.ServeHTTP(w, clone)
	}
	rootMux.HandleFunc("GET /share", serveShareShell)
	rootMux.HandleFunc("GET /share.html", serveShareShell)

	// Proactively redirect /onboarding to root to prevent web clients getting trapped
	rootMux.HandleFunc("GET /onboarding", func(w http.ResponseWriter, r *http.Request) {
		redirectURL := sanitizeLocalRedirect(r.URL.Query().Get("redirect"))
		http.Redirect(w, r, redirectURL, http.StatusTemporaryRedirect)
	})

	// Adaptive Web frontend:
	// - PC / Computers (Mac, Windows, Linux) -> Desktop Workbench
	// - iPhone or Tablet (iPad, Android, Mobile) -> Mobile PWA
	// - Explicit ?view=desktop or ?view=pwa / cookie override
	adaptiveWebHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		// ConnectRPC direct proto calls
		if strings.HasPrefix(path, "/exa.language_server_pb.") {
			web.GzipHandler(p).ServeHTTP(w, r)
			return
		}

		// Embedded web files for mobile PWA
		if path == "/style.css" || strings.HasPrefix(path, "/js/") || strings.HasPrefix(path, "/mgy-i18n/") || path == "/mermaid.min.js" ||
			path == "/manifest.json" || path == "/manifest-en.json" || path == "/manifest-ja.json" || path == "/manifest-zh-hant.json" || path == "/manifest-tr.json" || path == "/manifest-vi.json" || path == "/manifest-ko.json" || path == "/manifest-pt-br.json" || path == "/manifest-ru.json" || path == "/manifest-es.json" || path == "/manifest-de.json" || path == "/manifest-fr.json" || path == "/manifest-id.json" || path == "/manifest-th.json" || path == "/manifest-it.json" || path == "/manifest-pl.json" || path == "/manifest-ar.json" || path == "/manifest-uk.json" || path == "/manifest-he.json" || path == "/manifest-ms.json" || path == "/sw.js" || path == "/favicon.ico" || strings.HasPrefix(path, "/icons/") {
			webHandler.ServeHTTP(w, r)
			return
		}

		// Desktop static asset fallback
		if proxy.IsDesktopStaticPath(path) {
			web.GzipHandler(http.HandlerFunc(p.HandleDesktopStatic)).ServeHTTP(w, r)
			return
		}

		// Determine view mode (desktop vs pwa).
		// When connected to agy CLI without an explicit ?view= or cookie override (or in -dual mode
		// when Desktop is stopped and only CLI is online), default PC browsers to PWA so CLI-originated
		// history conversations remain immediately visible.
		cliOnlyView := p.IsCLIUpstream()
		if !cliOnlyView && !isNilUpstreamDiscoverer(opts.CLIInsp) {
			var desktopCur *inspector.InstanceInfo
			if !isNilUpstreamDiscoverer(insp) {
				desktopCur = insp.Current()
			}
			cliCur := opts.CLIInsp.Current()
			if (desktopCur == nil || !desktopCur.IsHealthy) && cliCur != nil && cliCur.IsHealthy {
				cliOnlyView = true
			}
		}
		viewMode := determineViewModeForUpstream(r, cliOnlyView)
		qv := r.URL.Query().Get("view")
		if qv == "" {
			qv = r.URL.Query().Get("mode")
		}

		// Explicit ?view query parameter overrides viewMode and sets cookie
		if qv != "" {
			http.SetCookie(w, &http.Cookie{
				Name:     "agy_view_mode",
				Value:    viewMode,
				Path:     "/",
				MaxAge:   86400 * 365,
				Secure:   auth.IsRequestHTTPS(r),
				SameSite: http.SameSiteLaxMode,
			})
		}

		if viewMode == "desktop" {
			if e2ee.IsCanonicalCleanPath(path) {
				w.Header().Set("Content-Security-Policy", auth.DesktopWorkbenchCSP)
			}
			if e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
				serveDesktopRelayShellPage(w, r)
				return
			}
			if !authHandler.RequestAuthorized(r) {
				if e2ee.IsE2EEDecrypted(r.Context()) {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				serveDesktopPairingPage(w, r)
				return
			}
			desktopIndexGzipHandler.ServeHTTP(w, r)
			return
		}

		// Mobile / tablet view (or CLI-only PWA view on desktop browsers): ensure strict PWA CSP.
		w.Header().Set("Content-Security-Policy", auth.StrictPWACSP)
		webHandler.ServeHTTP(w, r)
	})

	rootMux.Handle("/", adaptiveWebHandler)

	// Inject managed cloud tunnel domain in response headers for authenticated client auto-discovery and healing
	var innerHandler http.Handler = rootMux
	if hubMgr != nil {
		innerHandler = hubMgr.WrapHandler(rootMux)
	}
	if opts.NodeAgent != nil {
		innerHandler = opts.NodeAgent.WrapHandler(innerHandler)
	}
	endpointHeadersMiddleware := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/pair" && r.URL.Path != "/api/v1/e2ee/pair" && authHandler.RequestAuthorized(r) {
			if cloudURL := authHandler.CloudURLForRequest(r); cloudURL != "" {
				w.Header().Set("X-Antigravity-Cloud-URL", cloudURL)
			}
			if lanURL := authHandler.LANURL(); lanURL != "" {
				w.Header().Set("X-Antigravity-Lan-URL", lanURL)
			}
		}
		innerHandler.ServeHTTP(w, r)
	})

	// Wrap with security headers, authentication policy, and route/transport-aware body ceiling:
	// - Direct (non-relay) authenticated POST /api/v1/attachments: up to 200 MB (streamed to disk)
	// - Outer POST /api/v1/e2ee/rpc: 64 MiB + 64 KiB envelope headroom
	// - All other routes (and relay inner requests): 64 MiB default safety ceiling
	routeBodyLimit := func(r *http.Request) int64 {
		if r.Method == http.MethodPost {
			switch r.URL.Path {
			case "/api/v1/attachments":
				if !e2ee.IsRelayTransport(r.Context()) && !e2ee.IsE2EEDecrypted(r.Context()) {
					return proxy.DirectAttachmentRouteMaxBytes()
				}
				return e2ee.MaxRelayPayloadBytes
			case "/api/v1/e2ee/rpc":
				return e2ee.MaxEncryptedRPCBytes
			}
		}
		return 64 * 1024 * 1024
	}
	bodyLimitedHandler := auth.MaxBytesMiddlewareFunc(routeBodyLimit, endpointHeadersMiddleware)
	finalRouter := auth.SecurityHeadersMiddleware(auth.AuthMiddlewareWithPolicy(authStore, bodyLimitedHandler, authPolicy))
	e2eeHandler.InnerHandler = finalRouter
	return finalRouter
}

// sanitizeLocalRedirect restricts ?redirect= targets to safe local paths (SEC-06),
// preventing open redirects to external hosts or protocol-relative URLs.
func sanitizeLocalRedirect(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" || !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") || strings.ContainsAny(u, "\\\r\n\t") {
		return "/"
	}
	if u == "/onboarding" || strings.HasPrefix(u, "/onboarding?") || strings.HasPrefix(u, "/onboarding/") {
		return "/"
	}
	return u
}

func writeGatewayAPIError(w http.ResponseWriter, r *http.Request, status int, code, key string) {
	writeJSON(w, status, map[string]string{
		"code":  code,
		"error": i18n.CatFor(proxy.ResolveDesktopLang(r), key),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		slog.Warn("[HTTP] Failed to encode JSON response", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	w.Write(data)
}

// determineViewMode detects whether the client should receive the desktop workbench or mobile PWA.
// - Computers/PC (Mac, Windows, Linux) -> "desktop"
// - iPhone or Tablets (iPad, Android, Mobile, Tablet) -> "pwa"
// - Explicit ?view=desktop or ?view=pwa (or cookie) overrides default.
func determineViewMode(r *http.Request) string {
	return determineViewModeForUpstream(r, false)
}

// determineViewModeForUpstream extends determineViewMode with upstream-mode awareness:
// when connected to Antigravity CLI (`agy`), the official Desktop Workbench UI hides CLI-source
// history conversations, so default PC browsers on `/` land on PWA unless explicitly overridden
// via `?view=desktop` or the `agy_view_mode` cookie.
func determineViewModeForUpstream(r *http.Request, isCLIUpstream bool) string {
	// 1. Explicit query parameter (?view=desktop / ?view=pwa / ?view=mobile)
	qView := strings.ToLower(r.URL.Query().Get("view"))
	if qView == "" {
		qView = strings.ToLower(r.URL.Query().Get("mode"))
	}
	if qView == "desktop" || qView == "pc" {
		return "desktop"
	}
	if qView == "pwa" || qView == "mobile" || qView == "phone" || qView == "tablet" || qView == "ipad" {
		return "pwa"
	}

	// 2. Explicit cookie (agy_view_mode)
	if c, err := r.Cookie("agy_view_mode"); err == nil {
		val := strings.ToLower(c.Value)
		if val == "desktop" {
			return "desktop"
		}
		if val == "pwa" || val == "mobile" {
			return "pwa"
		}
	}

	// 3. User-Agent detection:
	// iPhone or Tablet (iPad, Android, Mobile, Tablet) -> PWA
	ua := strings.ToLower(r.UserAgent())
	isPhoneOrTablet := strings.Contains(ua, "iphone") || strings.Contains(ua, "ipod") ||
		strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") ||
		strings.Contains(ua, "android") || strings.Contains(ua, "mobile")

	if isPhoneOrTablet {
		return "pwa"
	}

	// 4. agy CLI upstream: default PC browsers to PWA so CLI history conversations are visible.
	if isCLIUpstream {
		return "pwa"
	}

	// Default to desktop for PC / Computer (Mac, Windows, Linux)
	return "desktop"
}

// resolvePairedStreamDeviceID extracts the real paired device_id for active WebSocket
// stream tracking (used to suppress redundant foreground Live Activity APNs pushes).
// Under TrustLAN or loopback access, AuthMiddleware injects synthetic IDs ("lan-<ip>"
// or "admin-local") without inspecting Bearer/Cookie/ticket credentials; resolve the
// real paired device_id first so LAN/Wi-Fi foreground suppression matches PushDeviceStore.
func resolvePairedStreamDeviceID(r *http.Request, store *auth.AuthStore) string {
	if r == nil {
		return ""
	}
	var ctxID string
	if dev, ok := auth.DeviceFromContext(r.Context()); ok && dev != nil {
		ctxID = strings.TrimSpace(dev.DeviceID)
		if ctxID != "" && ctxID != "admin-local" && !strings.HasPrefix(ctxID, "lan-") {
			return ctxID
		}
	}
	if store != nil {
		if tok := auth.ExtractToken(r); tok != "" {
			if dev, ok := store.ValidateToken(tok); ok && dev != nil && strings.TrimSpace(dev.DeviceID) != "" {
				return strings.TrimSpace(dev.DeviceID)
			}
		}
		if r.URL != nil {
			if ticket := strings.TrimSpace(r.URL.Query().Get("ticket")); ticket != "" {
				// Use non-destructive PeekWSTicketDevice instead of ValidateWSTicket:
				// resolvePairedStreamDeviceID may be called multiple times for the same request
				// (e.g., Hub.WrapHandler's LAN-restriction check followed by HandleEvents/bridgeWSToNode),
				// and consuming the one-time ticket on the first call breaks WS device tracking
				// and instant revocation teardown (DisconnectDevice).
				if devID, ok := store.PeekWSTicketDevice(ticket); ok && strings.TrimSpace(devID) != "" {
					return strings.TrimSpace(devID)
				}
			}
		}
	}
	return ctxID
}
