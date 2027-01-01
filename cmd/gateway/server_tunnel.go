package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/relay"
	"antigravity-mobile/internal/tunnel"
)

type gatewayTunnelState struct {
	mu        sync.Mutex
	active    tunnel.Provider
	secondary tunnel.Provider
	domain    string
	mode      string
}

func (ts *gatewayTunnelState) stop(relayListener *relay.StreamListener) {
	ts.mu.Lock()
	tun1 := ts.active
	tun2 := ts.secondary
	ts.active = nil
	ts.secondary = nil
	ts.mu.Unlock()
	if tun1 != nil {
		tun1.Stop()
	}
	if tun2 != nil {
		tun2.Stop()
	}
	_ = relayListener.Close()
}

func (ts *gatewayTunnelState) replaceSecondary(ctx context.Context, next tunnel.Provider) bool {
	ts.mu.Lock()
	if ctx.Err() != nil {
		ts.mu.Unlock()
		if next != nil {
			next.Stop()
		}
		return false
	}
	prev := ts.secondary
	ts.secondary = next
	ts.mu.Unlock()
	if prev != nil {
		prev.Stop()
	}
	return true
}

// cfRetireCoordinator schedules a one-at-a-time delayed retirement of the legacy
// Cloudflare tunnel. Unlike sync.Once, if retirement is aborted during the drain
// grace window (e.g. a legacy device pairs in the meantime), subsequent triggers
// remain able to retry retirement once legacy devices are gone.
type cfRetireCoordinator struct {
	mu       sync.Mutex
	inFlight bool
	retired  bool
	delay    time.Duration
}

func (c *cfRetireCoordinator) Retired() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.retired
}

func (c *cfRetireCoordinator) Trigger(
	ctx context.Context,
	reason string,
	hasLegacy func() bool,
	onRetire func(reason string) bool,
) bool {
	c.mu.Lock()
	if c.retired || c.inFlight {
		c.mu.Unlock()
		return false
	}
	c.inFlight = true
	delay := c.delay
	c.mu.Unlock()

	go func() {
		defer func() {
			c.mu.Lock()
			c.inFlight = false
			c.mu.Unlock()
		}()
		if delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
		}
		if ctx.Err() != nil || (hasLegacy != nil && hasLegacy()) {
			return
		}
		if onRetire != nil && onRetire(reason) {
			c.mu.Lock()
			c.retired = true
			c.mu.Unlock()
		}
	}()
	return true
}

type gatewayTunnelAsyncParams struct {
	watcherCtx           context.Context
	state                *gatewayTunnelState
	authHandler          *auth.AuthHandler
	authStore            *auth.AuthStore
	pairingMgr           *auth.PairingManager
	cfCfg                config.CloudflareConfig
	cachedCFRes          *tunnel.CFTunnelResult
	customRelayRes       *tunnel.CFTunnelResult
	relayListener        *relay.StreamListener
	localWSAddr          string
	netAddrs             auth.NetworkAddresses
	qrExplicitlySet      bool
	bannerShownPortalURL string
	initialQRHost        string
	printedInitialQR     bool
	shouldPrintQR        bool
	lifecycle            *tunnelLifecycleController
}

func startGatewayPublicTunnelAsync(tp gatewayTunnelAsyncParams) {
	watcherCtx := tp.watcherCtx
	ts := tp.state
	authHandler := tp.authHandler
	authStore := tp.authStore
	pairingMgr := tp.pairingMgr
	cfCfg := tp.cfCfg
	cachedCFRes := tp.cachedCFRes
	customRelayRes := tp.customRelayRes
	relayListener := tp.relayListener
	localWSAddr := tp.localWSAddr
	netAddrs := tp.netAddrs
	qrExplicitlySet := tp.qrExplicitlySet
	bannerShownPortalURL := tp.bannerShownPortalURL
	initialQRHost := tp.initialQRHost
	printedInitialQR := tp.printedInitialQR
	shouldPrintQR := tp.shouldPrintQR
	lifecycle := tp.lifecycle

	// Start public tunnel asynchronously after local HTTP server is already bound and serving (P1-5).
	// Supports:
	//   - Case 0 (BYO-Relay via MGY_CUSTOM_RELAY_*): connects directly to the user's self-hosted mgy-relay
	//     without contacting dispatcher.jiuge.space, touching cf_tunnel.json, or downloading cloudflared.
	//   - Case A (brand-new install or all paired devices E2EE-ready): directly uses dispatcher choice
	//     (relay_v1 E2EE pool without downloading cloudflared, with automatic Cloudflare fallback if all VPS nodes fail).
	//   - Case B (legacy non-E2EE paired devices exist): Dual-Track migration — keeps legacy Cloudflare Tunnel alive
	//     for un-upgraded Apps while spinning up parallel E2EE relay_v1 for upgraded Apps; once all devices upgrade
	//     to E2EE, automatically retires legacy Cloudflare Tunnel after a 30s drain grace window.
	if customRelayRes != nil {
		go func(res *tunnel.CFTunnelResult) {
			customOpts := tunnel.ProviderOptions{
				RelayListener: relayListener,
				LocalAddr:     localWSAddr,
			}
			if lifecycle != nil {
				customOpts.EnableEcoProtocol = lifecycle.EnableEcoProtocol()
				customOpts.IdleEcoDelay = lifecycle.EcoIdleDelay()
				customOpts.EcoRefreshInterval = lifecycle.EcoRefreshInterval()
				customOpts.OnServerIdleStandby = lifecycle.HandleServerIdleStandby
				if startDormant, _ := lifecycle.ShouldStartDormant(); startDormant {
					customOpts.StartDormant = true
				}
			}
			prov, err := tunnel.NewProviderWithOptions(watcherCtx, res, &cfCfg, customOpts)
			if err != nil {
				if watcherCtx.Err() == nil {
					slog.Warn(i18n.Cat("gateway.server_tunnel.failed_to_prepare_self_hosted_e2ee_r"), "err", err)
				}
				return
			}
			if err := prov.Start(watcherCtx); err != nil {
				slog.Warn(i18n.Cat("gateway.server_tunnel.failed_to_start_self_hosted_e2ee_rel"), "endpoint", res.RelayEndpoint, "err", err)
				return
			}
			ts.mu.Lock()
			if watcherCtx.Err() != nil {
				ts.mu.Unlock()
				prov.Stop()
				return
			}
			ts.active = prov
			ts.mu.Unlock()
			if lifecycle != nil {
				if poolProv, ok := prov.(*relay.PoolProvider); ok {
					lifecycle.AttachProvider(poolProv)
				}
			}
			slog.Info("✅ [BYO-Relay] 自建 E2EE 中继隧道已连接", "endpoint", res.RelayEndpoint, "url", res.URL)
		}(customRelayRes)
	} else if cfCfg.Enabled {
		hadCachedDomain := ts.domain != ""
		lanExtra := netAddrs.LANIPv4
		go func(cfgCopy config.CloudflareConfig, preloaded *tunnel.CFTunnelResult) {
			var fallbackOnce sync.Once
			retireCoord := &cfRetireCoordinator{delay: 30 * time.Second}
			var liveTunnelQROnce sync.Once
			var portalAnnounceMu sync.Mutex
			announcedPortalURL := bannerShownPortalURL

			announcePortalURLIfNew := func(subdomain string) {
				if watcherCtx.Err() != nil {
					return
				}
				portalURL := tunnel.OfficialRelayPortalURL(cfgCopy.WorkerURL, subdomain)
				if portalURL == "" {
					return
				}
				portalAnnounceMu.Lock()
				if announcedPortalURL == portalURL {
					portalAnnounceMu.Unlock()
					return
				}
				announcedPortalURL = portalURL
				portalAnnounceMu.Unlock()

				unlock := auth.ConsoleLock()
				fmt.Print(i18n.CatKV("gateway.server_tunnel.dedicated_public_subdomain_ready_p1", "p1", portalURL))
				unlock()
			}

			printLiveTunnelQRIfNeeded := func(subdomain string) {
				sub := strings.TrimSpace(subdomain)
				if sub == "" || !shouldPrintQR || watcherCtx.Err() != nil {
					return
				}
				if !qrExplicitlySet && len(authStore.ListDevices()) > 0 {
					return
				}
				// If startup already printed a cloud QR pointing to this exact same live node, avoid duplicating it.
				if printedInitialQR && hadCachedDomain && strings.EqualFold(sub, strings.TrimSpace(initialQRHost)) {
					return
				}
				liveTunnelQROnce.Do(func() {
					if sess, sErr := pairingMgr.GenerateSession(5 * time.Minute); sErr == nil {
						var extras []string
						if lanExtra != "" {
							extras = append(extras, lanExtra)
						}
						auth.PrintPairingQRCode(sub, 443, sess.Code, true, extras...)
					}
				})
			}

			var dualTrackRetired atomic.Bool
			startDormantBoot := false
			startDormantReason := ""
			if lifecycle != nil {
				startDormantBoot, startDormantReason = lifecycle.ShouldStartDormant()
			}
			makeRelayOpts := func(isDualTrack bool) tunnel.ProviderOptions {
				opts := tunnel.ProviderOptions{
					RelayListener: relayListener,
					LocalAddr:     localWSAddr,
					RefreshFunc: func(ctx context.Context) ([]relay.NodeConfig, error) {
						if cfgCopy.WorkerURL == "" {
							return nil, fmt.Errorf("worker url empty")
						}
						fresh, err := tunnel.RegisterOrFetchTunnelWithOptions(ctx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  []string{tunnel.ModeRelayV1},
							SkipCache:     true,
						})
						if err != nil {
							return nil, err
						}
						if len(fresh.RelayNodes) > 0 {
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(nil, fresh.RelayNodes, nil)
							}
							return fresh.RelayNodes, nil
						}
						if fresh.RelayEndpoint != "" && fresh.Token != "" && fresh.URL != "" {
							healthURL := strings.Replace(fresh.RelayEndpoint, "wss://", "https://", 1)
							healthURL = strings.Replace(healthURL, "ws://", "http://", 1)
							healthURL = strings.Replace(healthURL, "/_mgy_tunnel", "/healthz", 1)
							single := []relay.NodeConfig{{
								ID: "default", Region: fresh.Region, Priority: 10,
								Endpoint: fresh.RelayEndpoint, HealthURL: healthURL,
								Subdomain: fresh.Subdomain, URL: fresh.URL, Token: fresh.Token,
							}}
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(nil, single, nil)
							}
							return single, nil
						}
						return nil, fmt.Errorf("no relay nodes returned")
					},
					OnEndpointChanged: func(node relay.NodeConfig) {
						if isDualTrack && !dualTrackRetired.Load() {
							authHandler.SetDualTrackRelayURL(node.URL)
						} else {
							authHandler.SetCloudEndpoint(node.URL, tunnel.ModeRelayV1)
							authHandler.SetPrimary(node.Subdomain, 443, true)
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(&node, nil, nil)
							}
						}
					},
					OnConnected: func(node relay.NodeConfig) {
						if isDualTrack && !dualTrackRetired.Load() {
							authHandler.SetDualTrackRelayURL(node.URL)
						} else {
							// Tear down any active Cloudflare fallback tunnel once the primary E2EE relay pool recovers.
							ts.mu.Lock()
							var staleCF tunnel.Provider
							if ts.secondary != nil && ts.secondary.Mode() == tunnel.ModeCloudflare {
								staleCF = ts.secondary
								ts.secondary = nil
							}
							ts.mu.Unlock()
							if staleCF != nil {
								staleCF.Stop()
								slog.Info("✅ [RelayPool] 主 E2EE 中继节点池已恢复，已自动关闭 Cloudflare 兜底隧道")
							}
							authHandler.SetCloudEndpoint(node.URL, tunnel.ModeRelayV1)
							authHandler.SetPrimary(node.Subdomain, 443, true)
							if !isDualTrack && cfgCopy.Token == "" {
								_ = tunnel.UpdateCachedRelayPool(&node, nil, nil)
							}
							if portalURL := tunnel.OfficialRelayPortalURL(cfgCopy.WorkerURL, node.Subdomain); portalURL != "" {
								slog.Info("🌐 [RelayPool] E2EE 专属多池已连接", "node", node.ID, "portal_url", portalURL)
							}
							announcePortalURLIfNew(node.Subdomain)
							printLiveTunnelQRIfNeeded(node.Subdomain)
						}
					},
					OnAllFailed: func() {
						// Once running on the multi-VPS E2EE relay pool (which includes Cloudflare-proxied
						// E2EE fallback nodes), stay in relay_v1 and never re-provision Cloudflare Tunnels
						// unless explicitly opted-in via MGY_ALLOW_CF_FALLBACK=1.
						allowCFFallback := strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_ALLOW_CF_FALLBACK")), "1") ||
							strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_ALLOW_CF_FALLBACK")), "true")
						if !allowCFFallback || isDualTrack || cfgCopy.Token != "" || cfgCopy.WorkerURL == "" {
							slog.Warn("⚠️  [RelayPool] 当前所有中继节点暂时不可达，将持续自动退避重连 E2EE 节点池（不再回退 Cloudflare Tunnel）")
							return
						}
						fallbackOnce.Do(func() {
							slog.Warn("⚠️  [RelayPool] 所有中继节点持续不可用，正在自动回退至 Cloudflare 兜底隧道...")
							fbRes, fbErr := tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
								ClientVersion: Version,
								Capabilities:  []string{tunnel.ModeCloudflare},
								SkipCache:     true,
							})
							if fbErr != nil || fbRes == nil || watcherCtx.Err() != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道注册失败", "err", fbErr)
								return
							}
							if fbRes.EffectiveMode() != tunnel.ModeCloudflare {
								slog.Warn("⚠️  [Fallback] 调度器返回的模式不是 cloudflare，拒绝构造兜底隧道", "mode", fbRes.EffectiveMode())
								return
							}
							fbProv, pErr := tunnel.NewProvider(watcherCtx, fbRes, &cfgCopy)
							if pErr != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道初始化失败", "err", pErr)
								return
							}
							if sErr := fbProv.Start(watcherCtx); sErr != nil {
								slog.Warn("⚠️  [Fallback] Cloudflare 兜底隧道启动失败", "err", sErr)
								return
							}
							if !ts.replaceSecondary(watcherCtx, fbProv) {
								return
							}
							authHandler.SetCloudEndpoint(fbProv.PublicURL(), tunnel.ModeCloudflare)
							authHandler.SetPrimary(fbProv.Subdomain(), 443, true)
							slog.Info("✅ [Fallback] Cloudflare 兜底隧道已自动激活", "url", fbProv.PublicURL())
							printLiveTunnelQRIfNeeded(fbProv.Subdomain())
						})
					},
				}
				if lifecycle != nil {
					opts.EnableEcoProtocol = lifecycle.EnableEcoProtocol()
					opts.IdleEcoDelay = lifecycle.EcoIdleDelay()
					opts.EcoRefreshInterval = lifecycle.EcoRefreshInterval()
					opts.OnServerIdleStandby = lifecycle.HandleServerIdleStandby
					if !isDualTrack && startDormantBoot {
						opts.StartDormant = true
					}
				}
				return opts
			}

			hasLegacy := authStore.HasLegacyNonE2EEDevices()
			cfRes := preloaded
			if hasLegacy {
				// Case B: Dual-Track migration — keep existing legacy Cloudflare Tunnel running for un-upgraded
				// native mobile apps. If the dispatcher has sunset new CF tunnel provisioning (e.g. HTTP 410),
				// gracefully fall through to pure E2EE relay_v1 instead of leaving the gateway offline.
				if cfRes == nil {
					var err error
					cfRes, err = tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
						ClientVersion: Version,
						Capabilities:  []string{tunnel.ModeCloudflare},
					})
					if err != nil {
						if watcherCtx.Err() == nil {
							slog.Warn("⚠️  [DualTrack] 旧版 Cloudflare 隧道不可用（可能已停发新隧道），自动切换至纯 E2EE 中继节点池", "err", err)
						}
						hasLegacy = false
						cfRes = nil
					}
				}
			}
			if !hasLegacy {
				// Case A: Pure modern startup (brand-new install, all mobile devices E2EE-ready, or CF sunset fallback).
				if cfRes == nil {
					var err error
					cfRes, err = tunnel.RegisterOrFetchTunnel(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode)
					if err != nil {
						if watcherCtx.Err() == nil {
							slog.Warn(i18n.Cat("gateway.server_tunnel.cloud_tunnel_registration_failed"), "err", err)
						}
						return
					}
				} else if cfRes.EffectiveMode() == tunnel.ModeRelayV1 && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
					if startDormantBoot && len(cfRes.RelayNodes) > 0 {
						slog.Info("🌙 [TunnelLifecycle] 检测到休眠态冷启动，跳过开机 Worker 刷新与 VPS 探测", "reason", startDormantReason)
					} else {
						// Refresh RELAY_POOL dynamically on boot so newly added VPS nodes take effect immediately.
						refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 6*time.Second)
						freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  tunnel.SupportedCapabilities(),
							SkipCache:     true,
						})
						cancelRefresh()
						if rErr == nil && freshRes != nil && freshRes.EffectiveMode() == tunnel.ModeRelayV1 {
							cfRes = freshRes
							if len(freshRes.RelayNodes) > 0 {
								_ = tunnel.UpdateCachedRelayPool(nil, freshRes.RelayNodes, nil)
							} else {
								_ = tunnel.UpdateCachedRelayPool(nil, nil, freshRes)
							}
						}
					}
				} else if cfRes.EffectiveMode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
					// All active mobile devices are already E2EE-ready, but local cf_tunnel.json still caches a legacy CF tunnel:
					// proactively upgrade to the E2EE relay pool (2 quick attempts before falling back to cached CF).
					for attempt := 0; attempt < 2 && watcherCtx.Err() == nil; attempt++ {
						refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 8*time.Second)
						freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  tunnel.SupportedCapabilities(),
							SkipCache:     true,
						})
						cancelRefresh()
						if rErr == nil && freshRes != nil && freshRes.EffectiveMode() == tunnel.ModeRelayV1 {
							_ = tunnel.InvalidateTunnelCache()
							_ = tunnel.UpdateCachedRelayPool(nil, freshRes.RelayNodes, freshRes)
							cfRes = freshRes
							break
						}
						if attempt == 0 {
							select {
							case <-watcherCtx.Done():
							case <-time.After(3 * time.Second):
							}
						}
					}
				}
			}

			if cfRes == nil || watcherCtx.Err() != nil {
				return
			}

			prov, err := tunnel.NewProviderWithOptions(watcherCtx, cfRes, &cfgCopy, makeRelayOpts(false))
			if err != nil {
				if watcherCtx.Err() == nil {
					slog.Warn(i18n.Cat("gateway.server_tunnel.failed_to_prepare_tunnel_engine"), "mode", cfRes.EffectiveMode(), "err", err)
				}
				return
			}
			if err := prov.Start(watcherCtx); err != nil {
				slog.Warn(i18n.Cat("gateway.server_tunnel.failed_to_start_public_tunnel"), "mode", prov.Mode(), "err", err)
				return
			}
			ts.mu.Lock()
			if watcherCtx.Err() != nil {
				ts.mu.Unlock()
				prov.Stop()
				return
			}
			ts.active = prov
			ts.mu.Unlock()

			if pubURL := strings.TrimSpace(prov.PublicURL()); pubURL != "" {
				if sub := strings.TrimSpace(prov.Subdomain()); sub != "" {
					pubPort := 443
					if parsedPub, pErr := url.Parse(pubURL); pErr == nil && parsedPub.Port() != "" {
						if pNum, convErr := strconv.Atoi(parsedPub.Port()); convErr == nil && pNum > 0 {
							pubPort = pNum
						}
					}
					authHandler.SetCloudEndpoint(pubURL, prov.Mode())
					authHandler.SetPrimary(sub, pubPort, true)
				}
			}
			if poolProv, ok := prov.(*relay.PoolProvider); ok {
				if lifecycle != nil {
					lifecycle.AttachProvider(poolProv)
				}
				if cfgCopy.Token == "" && !poolProv.IsDormant() {
					activeNode := poolProv.ActiveNode()
					_ = tunnel.UpdateCachedRelayPool(&activeNode, cfRes.RelayNodes, cfRes)
				}
			}
			// For relay_v1, defer QR re-print until OnConnected fires so the scanned node actually has a live tunnel.
			if prov.Mode() != tunnel.ModeRelayV1 {
				printLiveTunnelQRIfNeeded(prov.Subdomain())
			}

			// If a transient boot-time network failure forced an E2EE-ready gateway to start with cached CF,
			// retry migrating to the E2EE relay pool in the background so legacy cloudflared retires without restart.
			if !hasLegacy && prov.Mode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" {
				go func(oldCF tunnel.Provider) {
					backoffs := []time.Duration{30 * time.Second, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}
					for attempt := 0; watcherCtx.Err() == nil; attempt++ {
						wait := backoffs[len(backoffs)-1]
						if attempt < len(backoffs) {
							wait = backoffs[attempt]
						}
						timer := time.NewTimer(wait)
						select {
						case <-watcherCtx.Done():
							timer.Stop()
							return
						case <-timer.C:
						}
						if authStore.HasLegacyNonE2EEDevices() || watcherCtx.Err() != nil {
							continue
						}
						refreshCtx, cancelRefresh := context.WithTimeout(watcherCtx, 10*time.Second)
						freshRes, rErr := tunnel.RegisterOrFetchTunnelWithOptions(refreshCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
							ClientVersion: Version,
							Capabilities:  tunnel.SupportedCapabilities(),
							SkipCache:     true,
						})
						cancelRefresh()
						if rErr != nil || freshRes == nil || freshRes.EffectiveMode() != tunnel.ModeRelayV1 {
							continue
						}
						relayProv, pErr := tunnel.NewProviderWithOptions(watcherCtx, freshRes, &cfgCopy, makeRelayOpts(false))
						if pErr != nil {
							continue
						}
						if sErr := relayProv.Start(watcherCtx); sErr != nil {
							continue
						}
						ts.mu.Lock()
						if watcherCtx.Err() != nil || ts.active != oldCF {
							ts.mu.Unlock()
							relayProv.Stop()
							return
						}
						ts.active = relayProv
						ts.mu.Unlock()

						authHandler.SetCloudEndpoint(relayProv.PublicURL(), tunnel.ModeRelayV1)
						authHandler.SetPrimary(relayProv.Subdomain(), 443, true)
						_ = tunnel.InvalidateTunnelCache()
						if poolProv, ok := relayProv.(*relay.PoolProvider); ok {
							if lifecycle != nil {
								lifecycle.AttachProvider(poolProv)
							}
							if cfgCopy.Token == "" {
								activeNode := poolProv.ActiveNode()
								_ = tunnel.UpdateCachedRelayPool(&activeNode, freshRes.RelayNodes, freshRes)
							}
						}
						announcePortalURLIfNew(relayProv.Subdomain())
						slog.Info("✅ [RelayPool] 后台重试成功：已从缓存 Cloudflare Tunnel 自动迁移至 E2EE 中继节点池", "url", relayProv.PublicURL())

						drain := time.NewTimer(15 * time.Second)
						select {
						case <-watcherCtx.Done():
							drain.Stop()
						case <-drain.C:
						}
						oldCF.Stop()
						return
					}
				}(prov)
			}

			// Dual-Track Step 2: While legacy Cloudflare Tunnel serves older Apps, attempt to launch parallel
			// E2EE relay_v1 pool so upgraded Apps silently switch over without re-scanning QR codes.
			if hasLegacy && prov.Mode() == tunnel.ModeCloudflare && cfgCopy.Token == "" && cfgCopy.WorkerURL != "" && authHandler.E2EEIdentity() != nil {
				var relayRes *tunnel.CFTunnelResult
				var rErr error
				for attempt := 0; attempt < 3 && watcherCtx.Err() == nil; attempt++ {
					relayRes, rErr = tunnel.RegisterOrFetchTunnelWithOptions(watcherCtx, cfgCopy.WorkerURL, cfgCopy.InviteCode, tunnel.RegisterOptions{
						ClientVersion: Version,
						Capabilities:  []string{tunnel.ModeRelayV1},
						SkipCache:     true,
					})
					if rErr == nil && relayRes != nil && relayRes.EffectiveMode() == tunnel.ModeRelayV1 {
						break
					}
					if attempt < 2 {
						select {
						case <-watcherCtx.Done():
						case <-time.After(2 * time.Second):
						}
					}
				}
				if rErr != nil {
					slog.Warn("⚠️  [DualTrack] 获取并行 E2EE 中继节点池失败，暂保持 Cloudflare 隧道", "err", rErr)
				} else if relayRes != nil && relayRes.EffectiveMode() == tunnel.ModeRelayV1 && watcherCtx.Err() == nil {
					relayProv, pErr := tunnel.NewProviderWithOptions(watcherCtx, relayRes, &cfgCopy, makeRelayOpts(true))
					if pErr != nil {
						slog.Warn("⚠️  [DualTrack] 初始化并行 E2EE 中继引擎失败", "err", pErr)
					} else if sErr := relayProv.Start(watcherCtx); sErr != nil {
						slog.Warn("⚠️  [DualTrack] 启动并行 E2EE 中继隧道失败", "err", sErr)
					} else {
						ts.mu.Lock()
						if watcherCtx.Err() != nil {
							ts.mu.Unlock()
							relayProv.Stop()
							return
						}
						ts.secondary = relayProv
						ts.mu.Unlock()

						authHandler.SetDualTrackRelayURL(relayProv.PublicURL())
						slog.Info("🚀 [DualTrack] 并行 E2EE 中继通道已就绪，旧版 App 继续走 Cloudflare，新版 App 自动无感切换",
							"relay_url", relayProv.PublicURL())
						announcePortalURLIfNew(relayProv.Subdomain())

						triggerRetireCF := func(reason string) {
							retireCoord.Trigger(watcherCtx, reason, authStore.HasLegacyNonE2EEDevices, func(r string) bool {
								ts.mu.Lock()
								oldCF := ts.active
								newPrimary := ts.secondary
								if newPrimary != nil && newPrimary.Mode() == tunnel.ModeRelayV1 {
									ts.active = newPrimary
									ts.secondary = nil
								} else {
									oldCF = nil
								}
								ts.mu.Unlock()
								if newPrimary == nil || oldCF == nil {
									return false
								}
								dualTrackRetired.Store(true)
								authHandler.SetCloudEndpoint(newPrimary.PublicURL(), tunnel.ModeRelayV1)
								authHandler.SetPrimary(newPrimary.Subdomain(), 443, true)
								authHandler.SetDualTrackRelayURL("")
								oldCF.Stop()
								_ = tunnel.InvalidateTunnelCache()
								if poolProv, ok := newPrimary.(*relay.PoolProvider); ok {
									if lifecycle != nil {
										lifecycle.AttachProvider(poolProv)
									}
									if cfgCopy.Token == "" {
										activeNode := poolProv.ActiveNode()
										_ = tunnel.UpdateCachedRelayPool(&activeNode, relayRes.RelayNodes, relayRes)
									}
								}
								slog.Info("✅ [DualTrack] 已平滑退役旧版 Cloudflare Tunnel，全面切换至 E2EE 中继节点池", "reason", r)
								return true
							})
						}

						authHandler.SetOnDeviceE2EEUpgraded(func(allUpgraded bool) {
							if !allUpgraded {
								return
							}
							triggerRetireCF("all_devices_e2ee_upgraded")
						})

						// Periodically check whether remaining legacy devices aged past LegacyNonE2EEActiveWindow
						// so long-running gateways also retire legacy Cloudflare Tunnels automatically without restart.
						go func() {
							ticker := time.NewTicker(6 * time.Hour)
							defer ticker.Stop()
							for {
								select {
								case <-watcherCtx.Done():
									return
								case <-ticker.C:
									if retireCoord.Retired() {
										return
									}
									if !authStore.HasLegacyNonE2EEDevices() {
										triggerRetireCF("legacy_devices_inactive_expired")
									}
								}
							}
						}()
					}
				}
			}
		}(cfCfg, cachedCFRes)
	}
}

func resolveCustomRelayResult(cfg config.CustomRelayConfig) (*tunnel.CFTunnelResult, error) {
	if !cfg.Enabled() {
		return nil, fmt.Errorf("both MGY_CUSTOM_RELAY_ENDPOINT and MGY_CUSTOM_RELAY_TOKEN are required")
	}
	publicURL := strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	subdomain := ""
	if publicURL != "" {
		parsed, err := url.Parse(publicURL)
		if err != nil || parsed.Hostname() == "" {
			return nil, fmt.Errorf("invalid MGY_CUSTOM_RELAY_PUBLIC_URL %q", cfg.PublicURL)
		}
		subdomain = strings.ToLower(strings.TrimSpace(parsed.Hostname()))
		publicURL = strings.TrimRight(parsed.String(), "/")
	} else {
		claims, err := relay.PeekTokenClaims(cfg.Token)
		if err != nil {
			return nil, fmt.Errorf("could not parse MGY_CUSTOM_RELAY_TOKEN (%w); set MGY_CUSTOM_RELAY_PUBLIC_URL explicitly", err)
		}
		subdomain = strings.ToLower(strings.TrimSpace(claims.Domain))
		if subdomain == "" {
			return nil, fmt.Errorf("token missing domain claim; set MGY_CUSTOM_RELAY_PUBLIC_URL explicitly")
		}
		publicURL = "https://" + subdomain
	}
	return &tunnel.CFTunnelResult{
		Success:       true,
		Mode:          tunnel.ModeRelayV1,
		RelayEndpoint: cfg.Endpoint,
		Subdomain:     subdomain,
		URL:           publicURL,
		Token:         cfg.Token,
		Region:        "custom",
	}, nil
}
