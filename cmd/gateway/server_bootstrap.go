package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/logx"
	"antigravity-mobile/internal/netutil"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/power"
	"antigravity-mobile/internal/proxy"
	"antigravity-mobile/internal/relay"
	"antigravity-mobile/internal/tunnel"
	"antigravity-mobile/internal/updater"
	"antigravity-mobile/web"
)

func runGatewayServerOnce(mode gatewayMode, args []string) gatewayRunResult {
	configureGatewayMemoryPolicy()
	f := parseGatewayServerFlags(mode, args)
	host := f.host
	port := f.port
	enableIPv6 := f.enableIPv6
	tlsCertFlag := f.tlsCertFlag
	tlsKeyFlag := f.tlsKeyFlag
	tlsPortFlag := f.tlsPortFlag
	printQR := f.printQR
	pollSec := f.pollSec
	ddnsHost := f.ddnsHost
	trustLAN := f.trustLAN
	preventSleep := f.preventSleep
	logFileFlag := f.logFileFlag
	cliFlag := f.cliFlag
	hubCfg := f.hubCfg
	qrExplicitlySet := f.qrExplicitlySet
	portExplicitlySet := f.portExplicitlySet
	nameExplicitlySet := f.nameExplicitlySet
	dualActive := f.dualActive
	var rotLog *logx.RotatingFileWriter
	keepLogOpenForRestart := false
	if logFilePath := strings.TrimSpace(*logFileFlag); logFilePath != "" {
		rl, logErr := logx.NewRotatingFileWriter(logFilePath, logx.DefaultLogMaxBytes)
		if logErr != nil {
			fmt.Fprintf(os.Stderr, "⚠️  Failed to open log file %s: %v\n", logFilePath, logErr)
		} else {
			rotLog = rl
			defer func() {
				if rotLog != nil && !keepLogOpenForRestart {
					_ = rotLog.Close()
				}
			}()
			logx.Init(logx.SyncMultiWriter(os.Stderr, rotLog))
		}
	}

	activeDataDir := config.GetDataDir()
	activeProfile := config.ActiveProfile()
	if !hubCfg.Headless && activeProfile != "" && config.ExplicitAntigravityDataDir() == "" {
		log.Fatalf("❌ Profile %q has no Antigravity data directory configured (and no ParaGravity profile was found under ~/.antigravity-profiles/%s). Pass --antigravity-data-dir <path>, set MGY_ANTIGRAVITY_DATA_DIR in %s, or create the profile first.", activeProfile, activeProfile, filepath.Join(absCleanPath(activeDataDir), ".env"))
	}

	// Acquire a non-inheritable single-instance OS file lock for this data directory BEFORE
	// binding TCP listeners or touching admin_token, preventing duplicate gateways from competing
	// on credentials, SQLite stores, or tunnels. Released explicitly before performSelfRestart.
	instLock, lockErr := acquireInstanceLockWithRetry(activeDataDir, startupAcquireRetryWindow, startupAcquireRetryInterval)
	if lockErr != nil {
		if errors.Is(lockErr, ErrInstanceAlreadyRunning) {
			detail := formatRunningInstanceDetail(activeDataDir)
			if detail != "" {
				log.Fatalf("❌ Another Multigravity gateway instance is already running for %s (%s). Use `mgy stop` or a separate `--profile` / `--data-dir`.", absCleanPath(activeDataDir), detail)
			}
			log.Fatalf("❌ Another Multigravity gateway instance is already running for %s. Use `mgy stop` or a separate `--profile` / `--data-dir`.", absCleanPath(activeDataDir))
		}
		log.Fatalf("❌ Failed to acquire gateway instance lock in %s: %v", absCleanPath(activeDataDir), lockErr)
	}
	defer func() {
		removeRuntimeMetadataIfOwned(activeDataDir, os.Getpid())
		_ = instLock.Release()
	}()

	// Optional dedicated native HTTPS listener config (evaluated early so profile auto-port avoids colliding with -tls-port).
	tlsCertPath := strings.TrimSpace(*tlsCertFlag)
	tlsKeyPath := strings.TrimSpace(*tlsKeyFlag)
	avoidPort := config.DefaultTLSPort
	if tlsCertPath != "" && tlsKeyPath != "" && *tlsPortFlag > 0 {
		avoidPort = *tlsPortFlag
	}

	// Bind the TCP listener BEFORE touching ~/.multigravity/admin_token or starting background workers,
	// so a duplicate `mgy` launch fails fast without mutating or rotating credentials owned by the running instance.
	// Defaults to IPv4-only ("tcp4"); opt-in `-ipv6` / MULTIGRAVITY_ENABLE_IPV6=1 (or explicit IPv6 -host) binds dual-stack ("tcp").
	var (
		listenNet   string
		listenAddr  string
		ipv6Active  bool
		rawListener net.Listener
		err         error
	)
	if activeProfile != "" && !portExplicitlySet && strings.TrimSpace(os.Getenv("MULTIGRAVITY_PORT")) == "" {
		var boundPort int
		rawListener, boundPort, listenNet, listenAddr, ipv6Active, err = bindProfileGatewayListener(*host, *enableIPv6, activeDataDir, activeProfile, avoidPort)
		if err != nil {
			log.Fatalf("❌ Failed to bind isolated profile %q listener: %v", activeProfile, err)
		}
		*port = boundPort
	} else {
		listenNet, listenAddr, ipv6Active = resolveListenSpec(*host, *port, *enableIPv6)
		rawListener, err = listenWithTransientRetry(listenNet, listenAddr, startupAcquireRetryWindow, startupAcquireRetryInterval)
		if err != nil {
			log.Fatalf("❌ Failed to bind server address %s (%s): %v", listenAddr, listenNet, err)
		}
	}
	defer rawListener.Close()

	// Optional dedicated native HTTPS listener (when both -tls-cert and -tls-key are configured).
	// Kept on its own port (default 58943) so local CLI (`mgy pair/list/clear`), LAN HTTP, and tunnels remain untouched.
	var (
		rawTLSListener net.Listener
		nativeTLSConf  *tls.Config
		tlsListenAddr  string
	)
	if (tlsCertPath != "") != (tlsKeyPath != "") {
		log.Fatalf("❌ Both -tls-cert (MGY_TLS_CERT) and -tls-key (MGY_TLS_KEY) must be configured together")
	}
	if tlsCertPath != "" && tlsKeyPath != "" {
		if *tlsPortFlag <= 0 || *tlsPortFlag > 65535 {
			log.Fatalf("❌ Invalid -tls-port %d (must be 1..65535)", *tlsPortFlag)
		}
		if *tlsPortFlag == *port {
			log.Fatalf("❌ -tls-port (%d) must differ from HTTP -port (%d) so local CLI and LAN HTTP remain reachable", *tlsPortFlag, *port)
		}
		var tlsErr error
		nativeTLSConf, tlsErr = newReloadingTLSConfig(tlsCertPath, tlsKeyPath, tlsCertStatInterval)
		if tlsErr != nil {
			log.Fatalf("❌ Failed to initialize native TLS: %v", tlsErr)
		}
		var tlsNet string
		tlsNet, tlsListenAddr, _ = resolveListenSpec(*host, *tlsPortFlag, *enableIPv6)
		rawTLSListener, tlsErr = listenWithTransientRetry(tlsNet, tlsListenAddr, startupAcquireRetryWindow, startupAcquireRetryInterval)
		if tlsErr != nil {
			log.Fatalf("❌ Failed to bind native TLS address %s (%s): %v", tlsListenAddr, tlsNet, tlsErr)
		}
		defer rawTLSListener.Close()
	}

	if _, _, err := auth.EnsureAdminToken(true); err != nil {
		log.Fatalf("❌ Failed to initialize MULTIGRAVITY_ADMIN_TOKEN: %v", err)
	}

	// 1. Initialize Inspector (skipped polling in headless Hub mode where no local LS runs).
	// In dual-upstream mode (-dual / MGY_DUAL_UPSTREAM=1), Desktop and CLI each run their own
	// scoped Inspector + Proxy in the same process so both stay connected simultaneously.
	pollInterval := time.Duration(*pollSec) * time.Second
	var (
		insp    *inspector.Inspector
		cliInsp *inspector.Inspector
		cliSup  *inspector.CLISupervisor
	)
	if dualActive {
		insp = inspector.NewScopedInspector(pollInterval, inspector.ScopeDesktopOnly)
		cliInsp = inspector.NewScopedInspector(pollInterval, inspector.ScopeCLIOnly)
	} else {
		insp = inspector.NewInspector(pollInterval)
	}
	if !hubCfg.Headless {
		insp.Start()
		defer insp.Stop()
		if cliInsp != nil {
			cliInsp.Start()
			defer cliInsp.Stop()
		}
		if *cliFlag {
			if dualActive && cliInsp != nil {
				cliSup = inspector.NewCLISupervisor(inspector.CLISupervisorConfig{
					BinaryPath: config.GetCLIBinaryPath(),
					ServerMode: config.GetCLIServerMode(),
					PreferCLI:  true,
					Inspector:  cliInsp,
				})
				cliInsp.SetManagedCandidateProvider(cliSup.ManagedCandidate)
			} else {
				preferCLI := strings.EqualFold(firstNonEmptyEnv("MGY_PREFER_TARGET", "MULTIGRAVITY_PREFER_TARGET"), "cli")
				cliSup = inspector.NewCLISupervisor(inspector.CLISupervisorConfig{
					BinaryPath: config.GetCLIBinaryPath(),
					ServerMode: config.GetCLIServerMode(),
					PreferCLI:  preferCLI,
					Inspector:  insp,
				})
				insp.SetManagedCandidateProvider(cliSup.ManagedCandidate)
			}
			cliSup.Start(context.Background())
			defer cliSup.Stop()
		}
	}

	// 2. Initialize Reverse Proxy & WebSocket handler
	p := proxy.NewProxy(insp)
	p.SetGatewayVersion(Version)
	actualListenPort := *port
	if tcpAddr, ok := rawListener.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
		actualListenPort = tcpAddr.Port
	}
	p.SetGatewayListenPort(actualListenPort)
	actualTLSPort := 0
	if rawTLSListener != nil {
		tlsPort := *tlsPortFlag
		if tcpAddr, ok := rawTLSListener.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
			tlsPort = tcpAddr.Port
		}
		actualTLSPort = tlsPort
		p.AddGatewayListenPort(tlsPort)
	}
	var desktopCLISup proxy.UpstreamCLIWaker
	if !dualActive && cliSup != nil {
		desktopCLISup = cliSup
	}
	p.SetUpstreamLaunchConfig(proxy.UpstreamLaunchConfig{
		Headless:           hubCfg.Headless,
		CLISupervisor:      desktopCLISup,
		DesktopProxyLoader: cockpit.LoadDesktopLaunchOptions,
	})
	var cliProxy *proxy.Proxy
	if dualActive && cliInsp != nil {
		cliProxy = proxy.NewProxy(cliInsp)
		cliProxy.SetGatewayVersion(Version)
		cliProxy.SetGatewayListenPort(actualListenPort)
		if actualTLSPort > 0 {
			cliProxy.AddGatewayListenPort(actualTLSPort)
		}
		var managedCLISup proxy.UpstreamCLIWaker
		if cliSup != nil {
			managedCLISup = cliSup
		}
		cliProxy.SetUpstreamLaunchConfig(proxy.UpstreamLaunchConfig{
			Headless:           false,
			CLISupervisor:      managedCLISup,
			DesktopProxyLoader: cockpit.LoadDesktopLaunchOptions,
		})
		p.AddSiblingProxy(cliProxy)
		cliProxy.AddSiblingProxy(p)
	}
	restartCh := make(chan string, 1)
	p.SetSelfRestartFunc(func(binaryPath string) {
		select {
		case restartCh <- binaryPath:
		default:
		}
	}, detectSelfRestartMode(context.Background()))

	// 3. Initialize Auth Store & Pairing Manager
	authStorePath := resolveGatewayAuthStorePath()
	authStore, err := auth.NewAuthStore(authStorePath)
	if err != nil {
		log.Fatalf("❌ Failed to initialize auth store: %v", err)
	}
	defer authStore.Close()

	netAddrs := auth.DetectNetworkAddresses()
	qrHost := netAddrs.LANIPv4
	if qrHost == "" {
		qrHost = "127.0.0.1"
	}
	if *host != "" && *host != "0.0.0.0" && *host != "::" && *host != "[::]" {
		qrHost = *host
	}
	var extraHosts []string
	if netAddrs.LANIPv4 != "" && netAddrs.LANIPv4 != qrHost {
		extraHosts = append(extraHosts, netAddrs.LANIPv4)
	}

	pairingMgr := auth.NewPairingManager()
	authHandler := auth.NewAuthHandler(authStore, pairingMgr, qrHost, *port, false)
	defer authHandler.Close()
	authHandler.SetEndpoints(netAddrs.LANIPv4, *ddnsHost)
	if *host == "" || *host == "0.0.0.0" || *host == "::" || *host == "[::]" {
		authHandler.SetLANIPResolver(func() string {
			return auth.DetectNetworkAddresses().LANIPv4
		})
	}
	nativeTLSPort := 0
	if rawTLSListener != nil && *tlsPortFlag > 0 {
		nativeTLSPort = *tlsPortFlag
		authHandler.SetNativeTLSPort(nativeTLSPort)
	}
	authHandler.SetOnDevicePaired(func(_ auth.PairedDevice, _ int) {
		maybePrintFirstPairCommunityHint(
			os.Stdout,
			updater.RepoFromEnv(),
			isStdoutInteractiveTTY(),
			time.Now(),
			filepath.Join(config.GetDataDir(), cliHintsStateFilename),
			os.Getenv,
		)
	})

	gatewayName := config.DefaultGatewayName()
	if hubCfg.Mode == modeHub && hubCfg.HubName != "" {
		gatewayName = hubCfg.HubName
	} else if hubCfg.Mode == modeNode && hubCfg.NodeName != "" {
		gatewayName = hubCfg.NodeName
	} else if hubCfg.Mode == modeStandalone && nameExplicitlySet && hubCfg.HubName != "" &&
		strings.TrimSpace(os.Getenv("MGY_GATEWAY_NAME")) == "" &&
		strings.TrimSpace(os.Getenv("MULTIGRAVITY_GATEWAY_NAME")) == "" {
		gatewayName = config.NormalizeGatewayName(hubCfg.HubName)
	}
	var gatewayID string
	if e2eeID, eErr := e2ee.LoadOrCreateIdentity(config.GetDataDir()); eErr != nil {
		slog.Warn(i18n.T20(
			"⚠️  初始化 E2EE 密钥失败，中继加密将不可用",
			"⚠️  初始化 E2EE 金鑰失敗，中繼加密將無法使用",
			"⚠️  Failed to initialize E2EE identity",
			"⚠️  E2EE 鍵の初期化に失敗しました（リレー暗号化は利用不可）",
			"⚠️  E2EE kimliği başlatılamadı, Relay şifrelemesi kullanılamayacak",
			"⚠️  Khởi tạo danh tính E2EE thất bại, mã hóa Relay sẽ không khả dụng",
			"⚠️  E2EE 키 초기화 실패, Relay 암호화를 사용할 수 없습니다",
			"⚠️  Falha ao inicializar identidade E2EE; criptografia Relay indisponível",
			"⚠️  Не удалось инициализировать ключи E2EE, шифрование Relay недоступно",
			"⚠️  No se pudo inicializar la identidad E2EE; el cifrado de Relay no estará disponible",
			"⚠️  E2EE-Identität konnte nicht initialisiert werden, Relay-Verschlüsselung nicht verfügbar",
			"⚠️  Échec de l'initialisation de l'identité E2EE ; le chiffrement Relay sera indisponible",
			"⚠️  Gagal menginisialisasi identitas E2EE; enkripsi Relay tidak tersedia",
			"⚠️  เริ่มต้นข้อมูลประจำตัว E2EE ไม่สำเร็จ การเข้ารหัส Relay จะไม่สามารถใช้งานได้",
			"⚠️  Inizializzazione dell'identità E2EE non riuscita; la crittografia Relay non sarà disponibile",
			"⚠️  Nie udało się zainicjować tożsamości E2EE; szyfrowanie Relay nie będzie dostępne",
			"⚠️  فشل تهيئة هوية E2EE",
			"⚠️  Не вдалося ініціалізувати ідентифікатор E2EE; шифрування Relay буде недоступне",
			"⚠️  אתחול זהות ה-E2EE נכשל; הצפנת Relay לא תהיה זמינה",
			"⚠️  Gagal memulakan identiti E2EE; penyulitan Relay tidak akan tersedia",
		), "err", eErr)
		gatewayID = e2ee.LoadOrCreateFallbackGatewayID(config.GetDataDir())
	} else {
		auth.SetDefaultE2EEPubKey(e2eeID.PublicKeyB64())
		authHandler.SetE2EEIdentity(e2eeID)
		gatewayID = e2eeID.GatewayID()
	}
	authHandler.SetGatewayIdentity(gatewayID, gatewayName)
	p.SetGatewayIdentity(gatewayID, gatewayName)
	if cliProxy != nil {
		cliProxy.SetGatewayIdentity(gatewayID, gatewayName)
	}

	qrPort := *port
	qrSSL := false
	qrLANHost := netAddrs.LANIPv4
	qrDDNSParam := ""

	// 3.5. Prepare public tunnel configuration (fast disk cache read now; dispatch & transport init run async after port bind)
	tunnel.SetClientVersion(Version)
	cfCfg := config.GetCloudflareConfig()
	customRelayCfg := config.GetCustomRelayConfig()
	relayDisableWeb := config.GetRelayDisableWeb()
	forceE2EE := config.GetForceE2EE()
	strictReplay := config.GetStrictE2EEReplay()
	if rawTrustedProxies := config.GetTrustedProxyCIDRs(); rawTrustedProxies != "" {
		cidrs, parseErr := auth.ParseTrustedProxyCIDRs(rawTrustedProxies)
		if parseErr != nil {
			slog.Warn("[Auth] Invalid MGY_TRUSTED_PROXY_CIDRS; ignoring trusted proxy list", "err", parseErr)
		} else {
			auth.SetTrustedProxyCIDRs(cidrs)
			slog.Info("[Auth] Trusted proxy CIDRs enabled for client IP extraction", "count", len(cidrs), "cidrs", rawTrustedProxies)
		}
	}
	authHandler.SetForceE2EE(forceE2EE)

	if hubCfg.Mode == modeNode && os.Getenv("MGY_NODE_ENABLE_TUNNEL") != "1" {
		// In LAN node mode, the unified Hub owns public E2EE tunneling and mobile pairing.
		cfCfg.Enabled = false
		customRelayCfg = config.CustomRelayConfig{}
	}
	relayListener := relay.NewStreamListener()
	tunnelState := &gatewayTunnelState{}
	stopCFTunnel := func() {
		tunnelState.stop(relayListener)
	}
	defer stopCFTunnel()
	var (
		cachedCFRes    *tunnel.CFTunnelResult
		customRelayRes *tunnel.CFTunnelResult
	)
	if customRelayCfg.Enabled() {
		var cErr error
		customRelayRes, cErr = resolveCustomRelayResult(customRelayCfg)
		if cErr != nil {
			log.Fatalf("❌ Invalid MGY_CUSTOM_RELAY_* configuration: %v", cErr)
		}
		auth.RegisterRelayHost(customRelayRes.Subdomain)
		authHandler.SetCloudEndpoint(customRelayRes.URL, tunnel.ModeRelayV1)
		authHandler.SetPrimary(customRelayRes.Subdomain, 443, true)
		tunnelState.domain = customRelayRes.URL
		tunnelState.mode = tunnel.ModeRelayV1
		qrHost = customRelayRes.Subdomain
		qrPort = 443
		qrSSL = true
		extraHosts = nil
		if netAddrs.LANIPv4 != "" {
			extraHosts = append(extraHosts, netAddrs.LANIPv4)
		}
	} else if cfCfg.Enabled {
		if cfCfg.Token != "" {
			customCFInput := strings.TrimSpace(cfCfg.Domain)
			if customCFInput == "" {
				customCFInput = strings.TrimSpace(*ddnsHost)
			}
			customCFSub := ""
			customCFURL := ""
			customCFPort := 443
			if dHost, dPort, dSSL, dURL, ok := auth.ResolveCustomDomainEndpoint(customCFInput, 443, true, 0); ok && dSSL {
				customCFSub = dHost
				customCFURL = dURL
				customCFPort = dPort
			}
			cachedCFRes = &tunnel.CFTunnelResult{
				Success:   true,
				Mode:      tunnel.ModeCloudflare,
				Token:     cfCfg.Token,
				Subdomain: customCFSub,
				URL:       customCFURL,
			}
			if customCFSub != "" && customCFURL != "" {
				authHandler.SetCloudEndpoint(customCFURL, tunnel.ModeCloudflare)
				authHandler.SetPrimary(customCFSub, customCFPort, true)
				tunnelState.domain = customCFURL
				tunnelState.mode = tunnel.ModeCloudflare
				qrHost = customCFSub
				qrPort = customCFPort
				qrSSL = true
				extraHosts = nil
				if netAddrs.LANIPv4 != "" {
					extraHosts = append(extraHosts, netAddrs.LANIPv4)
				}
			}
		} else {
			cachedCFRes = tunnel.LoadCachedTunnelResult()
			if cachedCFRes != nil {
				// If legacy non-E2EE devices exist, ignore a relay_v1 cache entry for the primary slot
				// so legacy clients keep their Cloudflare URL during dual-track migration.
				if cachedCFRes.EffectiveMode() == tunnel.ModeRelayV1 && authStore.HasLegacyNonE2EEDevices() {
					cachedCFRes = nil
				}
			}
			if cachedCFRes != nil && strings.TrimSpace(cachedCFRes.Subdomain) != "" && strings.TrimSpace(cachedCFRes.URL) != "" {
				authHandler.SetCloudEndpoint(cachedCFRes.URL, cachedCFRes.EffectiveMode())
				authHandler.SetPrimary(cachedCFRes.Subdomain, 443, true)
				tunnelState.domain = cachedCFRes.URL
				tunnelState.mode = cachedCFRes.EffectiveMode()
				qrHost = cachedCFRes.Subdomain
				qrPort = 443
				qrSSL = true
				extraHosts = nil
				if netAddrs.LANIPv4 != "" {
					extraHosts = append(extraHosts, netAddrs.LANIPv4)
				}
			}
		}
	}
	if strings.TrimSpace(*ddnsHost) != "" {
		if dHost, dPort, dSSL, _, ok := auth.ResolveCustomDomainEndpoint(*ddnsHost, *port, false, nativeTLSPort); ok && dSSL {
			if tunnelState.domain == "" && customRelayRes == nil {
				// Promote configured custom HTTPS domain (reverse proxy 443 or native TLS) to startup QR primary
				// while retaining LAN IPv4 so both same-Wi-Fi and cellular pairing succeed out of the box.
				qrHost = dHost
				qrPort = dPort
				qrSSL = true
				extraHosts = nil
				if netAddrs.LANIPv4 != "" && netAddrs.LANIPv4 != qrHost {
					extraHosts = append(extraHosts, netAddrs.LANIPv4)
				}
			} else if !strings.EqualFold(dHost, qrHost) {
				if dPort != 443 {
					qrDDNSParam = fmt.Sprintf("%s:%d", dHost, dPort)
				} else {
					qrDDNSParam = dHost
				}
			}
		}
	}

	// 4. Initialize Push Notification & Background Watcher
	notifCfg := config.GetNotificationConfig()
	watcherCtx, cancelWatcher := context.WithCancel(context.Background())
	proxy.StartInboxJanitor(watcherCtx.Done())
	p.StartMemoryJanitor(watcherCtx.Done())
	defer cancelWatcher()

	// Start desktop focus watcher (annotations filesystem poller)
	if !hubCfg.Headless {
		go p.StartDesktopFocusWatcher(watcherCtx)
	}

	// Periodically cleanup expired pairing sessions
	go func() {
		ticker := time.NewTicker(2 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				pairingMgr.CleanupExpired()
			case <-watcherCtx.Done():
				return
			}
		}
	}()

	notif := notifier.NewNotifier(notifCfg)
	notif.SetGatewayIdentity(gatewayID, gatewayName)
	notif.SetUpstreamCLIChecker(p.IsCLIUpstream)
	notif.SetUpstreamAppIdentityResolver(p.UpstreamDesktopAppIdentity)
	notif.SetActiveGuestShareChecker(authStore.GuestShares().HasActiveShareForCascade)
	defer p.RestoreGuestSharesOnShutdown()
	alertPrefsStore := notifier.NewAlertPreferencesStore(filepath.Join(config.GetDataDir(), "notification_prefs.json"))
	notif.SetAlertPreferencesStore(alertPrefsStore)
	if cacheMode := notifier.CacheMissAlertMode(); cacheMode != notifier.CacheMissModeOff {
		cacheAuditStatePath := notifier.ResolveCacheMissAuditStatePath(config.GetDataDir())
		cacheAuditReportPath := notifier.ResolveCacheMissAuditReportPath(config.GetDataDir())
		cacheAuditor := notifier.NewCacheMissShadowAuditor(cacheAuditStatePath, cacheAuditReportPath)
		defer func() { _ = cacheAuditor.Close() }()
		notif.SetCacheMissAuditor(cacheAuditor)
		if err := cacheAuditor.EnsureReport(); err != nil {
			slog.Warn("[CacheMissShadow] Failed to initialize observation report", "path", cacheAuditReportPath, "err", err)
		} else if cacheMode == notifier.CacheMissModeShadow {
			slog.Info("[CacheMissShadow] 🕵️ 缓存连续未命中提醒已切入影子审计模式（仅后台审计并输出报告，不向用户推送）",
				"mode", cacheMode,
				"report", cacheAuditReportPath,
			)
		} else {
			slog.Info("[CacheMissShadow] 缓存连续未命中提醒已启用实推模式并同步审计",
				"mode", cacheMode,
				"report", cacheAuditReportPath,
			)
		}
	}
	deviceIDResolver := func(r *http.Request) string {
		return resolvePairedStreamDeviceID(r, authStore)
	}
	deviceValidator := func(deviceID string) bool {
		deviceID = strings.TrimSpace(deviceID)
		if deviceID == "" || deviceID == "admin-local" || strings.HasPrefix(deviceID, "lan-") {
			return true
		}
		if strings.HasPrefix(deviceID, auth.GuestDevicePrefix) {
			sh, ok := authStore.GuestShares().GetByDeviceID(deviceID)
			return ok && sh != nil && sh.Status == auth.GuestShareStatusActive
		}
		return authStore.HasDevice(deviceID)
	}
	p.SetDeviceIDResolver(deviceIDResolver)
	p.SetDeviceValidator(deviceValidator)
	if cliProxy != nil {
		cliProxy.SetDeviceIDResolver(deviceIDResolver)
		cliProxy.SetDeviceValidator(deviceValidator)
	}
	var e2eeHandlerRef atomic.Pointer[e2ee.Handler]
	var hubMgrRef atomic.Pointer[hub.Hub]
	var pushStore *notifier.PushDeviceStore
	if ps, storeErr := notifier.NewPushDeviceStore(notifCfg.PushStorePath); storeErr != nil {
		slog.Warn(i18n.T20(
			"⚠️  初始化设备推送存储失败",
			"⚠️  初始化裝置推播儲存失敗",
			"⚠️  Failed to initialize device push storage",
			"⚠️  デバイスプッシュストレージの初期化に失敗しました",
			"⚠️  Cihaz bildirim deposu başlatılamadı",
			"⚠️  Khởi tạo bộ lưu trữ thông báo đẩy thiết bị thất bại",
			"⚠️  기기 푸시 저장소 초기화 실패",
			"⚠️  Falha ao inicializar armazenamento de push dos dispositivos",
			"⚠️  Не удалось инициализировать хранилище push-устройств",
			"⚠️  No se pudo inicializar el almacenamiento de notificaciones push",
			"⚠️  Push-Gerätespeicher konnte nicht initialisiert werden",
			"⚠️  Échec de l'initialisation du stockage de notifications push",
			"⚠️  Gagal menginisialisasi penyimpanan push perangkat",
			"⚠️  เริ่มต้นพื้นที่จัดเก็บการแจ้งเตือนแบบพุชของอุปกรณ์ไม่สำเร็จ",
			"⚠️  Inizializzazione dell'archivio notifiche push dei dispositivi non riuscita",
			"⚠️  Nie udało się zainicjować magazynu powiadomień push dla urządzeń",
			"⚠️  فشل تهيئة مخزن إشعارات الأجهزة",
			"⚠️  Не вдалося ініціалізувати сховище push-сповіщень пристроїв",
			"⚠️  אתחול אחסון התראות ה-Push של המכשירים נכשל",
			"⚠️  Gagal memulakan storan pemberitahuan tolak peranti",
		), "err", storeErr)
	} else {
		pushStore = ps
		notif.AttachPushStore(pushStore)
		if notifCfg.APNSEnabled {
			apnsClient := notifier.NewAPNsRelayClient(notifCfg.APNSRelayURL, pushStore)
			if notifCfg.APNSRelayFallbackURL != "" {
				apnsClient.SetFallbackRelayURL(notifCfg.APNSRelayFallbackURL)
			}
			if notifCfg.APNSRelayAuthToken != "" {
				apnsClient.SetAuthToken(notifCfg.APNSRelayAuthToken)
			}
			notif.AttachAPNsClient(apnsClient, notifCfg.LiveActivityPushEnabled)
			if la := notif.LiveActivity(); la != nil {
				la.SetDetailsPreprocessor(func(ctx context.Context, details *proxy.TrajectoryDetails, fallbackLang string) {
					p.EnsureLiveTextTranslatedForLiveActivity(ctx, details, fallbackLang)
				})
				la.SetActiveStreamChecker(p.HasActiveDeviceStream)
				la.SetActiveDeviceChecker(func(deviceID string) bool {
					if p.HasActiveDeviceConnection(deviceID) {
						return true
					}
					if cliProxy != nil && cliProxy.HasActiveDeviceConnection(deviceID) {
						return true
					}
					if hm := hubMgrRef.Load(); hm != nil && hm.HasActiveDeviceConnection(deviceID) {
						return true
					}
					return false
				})
			}
		}
	}
	if ignoredPushKeys := config.IgnoredAmbientPushEnvKeys(); len(ignoredPushKeys) > 0 {
		slog.Info("[PushChannels] Ignored unprefixed host environment variables to avoid triggering unrelated push services; use MGY_* prefix or configure in ~/.multigravity/.env instead",
			"keys", ignoredPushKeys)
	}
	webhookStore, wsErr := notifier.NewWebhookChannelStore(notifCfg.PushChannelsPath)
	if wsErr != nil {
		slog.Warn("[WebhookStore] Failed to initialize external push channels store", "path", notifCfg.PushChannelsPath, "err", wsErr)
		webhookStore, _ = notifier.NewWebhookChannelStore("")
	}
	webhookDispatcher := notifier.NewWebhookDispatcher(webhookStore, notifier.WebhookDispatcherOptions{
		GatewayPort: func() int { return actualListenPort },
		UpstreamLSPort: func() int {
			lsPort, _ := p.ActiveUpstream()
			if lsPort == 0 && cliProxy != nil {
				lsPort, _ = cliProxy.ActiveUpstream()
			}
			return lsPort
		},
		ForbiddenLocalPorts: func() []int {
			ports := []int{actualListenPort, 18081}
			if actualTLSPort > 0 {
				ports = append(ports, actualTLSPort)
			}
			if cliProxy != nil {
				if cliPort, _ := cliProxy.ActiveUpstream(); cliPort > 0 {
					ports = append(ports, cliPort)
				}
			}
			return ports
		},
	})
	notif.AttachWebhookDispatcher(webhookDispatcher)
	disconnectDevice := func(deviceID string) {
		p.DisconnectDevice(deviceID)
		if cliProxy != nil {
			cliProxy.DisconnectDevice(deviceID)
		}
		if eh := e2eeHandlerRef.Load(); eh != nil {
			eh.DisconnectDevice(deviceID)
		}
		if hm := hubMgrRef.Load(); hm != nil {
			hm.DisconnectDevice(deviceID)
		}
	}
	authStore.SetOnDeviceRemoved(func(deviceID string) {
		if pushStore != nil {
			pushStore.RemoveDevice(deviceID)
		}
		disconnectDevice(deviceID)
	})
	authStore.SetOnDeviceRotated(func(deviceID string) {
		disconnectDevice(deviceID)
	})
	authStore.SetOnClearAll(func() {
		if pushStore != nil {
			pushStore.ClearAll()
		}
		p.DisconnectAllWS()
		if cliProxy != nil {
			cliProxy.DisconnectAllWS()
		}
		if eh := e2eeHandlerRef.Load(); eh != nil {
			eh.DisconnectAllWS()
		}
		if hm := hubMgrRef.Load(); hm != nil {
			hm.DisconnectAllWS()
		}
	})

	var powerGuard *power.Guard
	if *preventSleep {
		g := power.NewGuard(nil, power.DefaultReleaseGrace)
		if g.Available() {
			powerGuard = g
			powerGuard.WatchContext(watcherCtx)
			defer powerGuard.Close()
			slog.Info("[Power] 🔋 任务期自动防休眠已就绪（空闲 2m 自动释放，MGY_PREVENT_SLEEP=0 可关闭）", "backend", powerGuard.BackendName())
		}
	}

	// 4.5. Initialize Hub Manager (mgy hub or single-machine dual-upstream -dual) and/or Node Agent before Watcher & Router setup
	var (
		watcherMu         sync.Mutex
		watcher           *notifier.Watcher
		cliWatcher        *notifier.Watcher
		cliNotif          *notifier.Notifier
		activityMu        sync.Mutex
		desktopTaskActive bool
		cliTaskActive     bool
	)
	updatePowerActivity := func() {
		if powerGuard != nil {
			powerGuard.SetActive(desktopTaskActive || cliTaskActive)
		}
	}
	ensureWatcherStarted := func() {
		if hubCfg.Headless {
			return
		}
		watcherMu.Lock()
		defer watcherMu.Unlock()
		if watcher == nil {
			p.SetNotificationSink(notif)
			w := notifier.NewWatcher(p, notif)
			if powerGuard != nil {
				w.SetOnActivityChange(func(active bool) {
					activityMu.Lock()
					desktopTaskActive = active
					updatePowerActivity()
					activityMu.Unlock()
				})
			}
			w.Start(watcherCtx)
			watcher = w
		}
		if dualActive && cliProxy != nil && cliNotif != nil && cliWatcher == nil {
			cliProxy.SetNotificationSink(cliNotif)
			cw := notifier.NewWatcher(cliProxy, cliNotif)
			if powerGuard != nil {
				cw.SetOnActivityChange(func(active bool) {
					activityMu.Lock()
					cliTaskActive = active
					updatePowerActivity()
					activityMu.Unlock()
				})
			}
			cw.Start(watcherCtx)
			cliWatcher = cw
		}
	}

	lanAdvertiseURL := ""
	if netAddrs.LANIPv4 != "" {
		lanAdvertiseURL = fmt.Sprintf("http://%s", net.JoinHostPort(netAddrs.LANIPv4, strconv.Itoa(*port)))
	} else if h := strings.Trim(strings.TrimSpace(*host), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		lanAdvertiseURL = fmt.Sprintf("http://%s", net.JoinHostPort(h, strconv.Itoa(*port)))
	}

	listenLoopback := auth.IsListenAddrLoopback(*host)
	disableDiscovery := hubCfg.DisableDiscovery || envDisabled("MGY_DISCOVERY") || os.Getenv("MGY_DISABLE_DISCOVERY") == "1" || strings.EqualFold(os.Getenv("MGY_DISABLE_DISCOVERY"), "true")

	var virtualNodes []hub.VirtualNodeSpec
	if dualActive && cliProxy != nil {
		virtualNodes = append(virtualNodes, hub.VirtualNodeSpec{
			ID:        hub.LocalCLINodeID,
			Name:      "CLI",
			Version:   Version,
			Handler:   buildVirtualNodeHandler(cliProxy, cliInsp),
			Proxy:     cliProxy,
			Inspector: cliInsp,
		})
	}

	var hubMgr *hub.Hub
	var nodeAgent *hub.NodeAgent
	if hubCfg.Mode == modeHub {
		hm, hErr := hub.NewHub(hub.Options{
			HubID:            gatewayID,
			HubName:          gatewayName,
			Headless:         hubCfg.Headless,
			LocalPort:        *port,
			DataDir:          config.GetDataDir(),
			Secret:           hubCfg.Secret,
			StaticNodes:      hubCfg.StaticNodes,
			DiscoveryPort:    hubCfg.DiscoveryPort,
			DisableDiscovery: disableDiscovery,
			AdvertiseURL:     lanAdvertiseURL,
			Proxy:            p,
			Inspector:        insp,
			Notifier:         notif,
			VirtualNodes:     virtualNodes,
			DeviceIDResolver: deviceIDResolver,
			DeviceValidator:  deviceValidator,
		})
		if hErr != nil {
			log.Fatalf("❌ Failed to initialize Hub manager: %v", hErr)
		}
		hubMgr = hm
		hubMgrRef.Store(hubMgr)
		defer hubMgr.Stop()
	} else {
		passiveStandalone := hubCfg.Mode == modeStandalone
		na, nErr := hub.NewNodeAgent(hub.NodeAgentOptions{
			DataDir:           config.GetDataDir(),
			NodeName:          gatewayName,
			HTTPPort:          *port,
			AdvertiseBaseURL:  lanAdvertiseURL,
			Version:           Version,
			HubURL:            hubCfg.HubURL,
			HubSecret:         hubCfg.Secret,
			JoinCode:          hubCfg.JoinCode,
			DiscoveryPort:     hubCfg.DiscoveryPort,
			DisableDiscovery:  disableDiscovery,
			ListenLoopback:    listenLoopback,
			PassiveStandalone: passiveStandalone,
			IsLSHealthy: func() bool {
				if cur := insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
					return true
				}
				if cliInsp != nil {
					if cur := cliInsp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
						return true
					}
				}
				return false
			},
			Notifier:         notif,
			OnRelayActivated: ensureWatcherStarted,
		})
		if nErr != nil {
			log.Fatalf("❌ Failed to initialize Node agent: %v", nErr)
		}
		nodeAgent = na

		if dualActive && len(virtualNodes) > 0 {
			hm, hErr := hub.NewHub(hub.Options{
				HubID:            gatewayID,
				HubName:          gatewayName,
				LocalDualMode:    true,
				LocalPort:        *port,
				DisableDiscovery: true,
				Proxy:            p,
				Inspector:        insp,
				Notifier:         notif,
				VirtualNodes:     virtualNodes,
				DeviceIDResolver: deviceIDResolver,
				DeviceValidator:  deviceValidator,
			})
			if hErr != nil {
				log.Fatalf("❌ Failed to initialize dual-upstream aggregator: %v", hErr)
			}
			hubMgr = hm
			hubMgrRef.Store(hubMgr)
			defer hubMgr.Stop()
		}
	}
	if hubMgr != nil {
		defer wireHubEventSinks(hubMgr, p)()
	}

	if dualActive && hubMgr != nil && cliProxy != nil {
		cliNotif = notifier.NewNotifier(config.NotificationConfig{
			Enabled:    false,
			PushRedact: notifCfg.PushRedact,
		})
		cliNotif.SetGatewayIdentity(gatewayID, gatewayName)
		cliNotif.SetUpstreamCLIChecker(cliProxy.IsCLIUpstream)
		cliNotif.SetUpstreamAppIdentityResolver(cliProxy.UpstreamDesktopAppIdentity)
		cliNotif.SetActiveGuestShareChecker(authStore.GuestShares().HasActiveShareForCascade)
		cliNotif.SetAlertPreferencesStore(alertPrefsStore)
		hubMgr.AttachVirtualNodeNotifier(hub.LocalCLINodeID, cliProxy, cliNotif)
		cliProxy.SetNotificationSink(cliNotif)
	}

	var pushSummary string
	if !hubCfg.Headless {
		notif.SetWebAlertSink(func(kind, cascadeID, title, body string) {
			enriched := p.EnrichAlert(kind, cascadeID, title, body)
			p.BroadcastAlertEventWithMeta(enriched)
			if hubMgr != nil {
				hubMgr.BroadcastAlertEventWithMeta(
					enriched.Kind,
					enriched.CascadeID,
					enriched.Title,
					enriched.Body,
					enriched.ConversationTitle,
					enriched.WorkspaceName,
					enriched.Summary,
					enriched.StepCount,
				)
			}
		})
	}
	if !hubCfg.Headless && (notif.IsEnabled() || notif.CanActivateDynamically()) {
		ensureWatcherStarted()

		var pushes []string
		if apns := notif.APNsClient(); apns != nil {
			if cnt := apns.Store().ActiveDeviceCount(); cnt > 0 {
				if i18n.IsPl() {
					pushes = append(pushes, fmt.Sprintf("Natywne APNs (%d %s)", cnt, i18n.PluralPl(cnt, "urządzenie iOS", "urządzenia iOS", "urządzeń iOS")))
				} else if i18n.IsAr() {
					pushes = append(pushes, fmt.Sprintf("APNs الأصلي (%s)", i18n.PluralAr(cnt, "0 أجهزة iOS", "جهاز iOS واحد", "جهازا iOS", fmt.Sprintf("%d أجهزة iOS", cnt), fmt.Sprintf("%d جهاز iOS", cnt), fmt.Sprintf("%d جهاز iOS", cnt))))
				} else if i18n.IsUk() {
					pushes = append(pushes, fmt.Sprintf("Нативний APNs (%d %s)", cnt, i18n.PluralUk(cnt, "пристрій iOS", "пристрої iOS", "пристроїв iOS")))
				} else if i18n.IsHe() {
					pushes = append(pushes, fmt.Sprintf("APNs מובנה (%s)", i18n.PluralHe(cnt, "מכשיר iOS אחד", "2 מכשירי iOS", fmt.Sprintf("%d מכשירי iOS", cnt))))
				} else {
					pushes = append(pushes, i18n.Sprintf20(
						"APNs 原生 (%d 台 iOS)",
						"APNs 原生 (%d 台 iOS)",
						"APNs Native (%d iOS device(s))",
						"APNs ネイティブ (%d 台の iOS)",
						"Yerel APNs (%d iOS cihazı)",
						"APNs gốc (%d thiết bị iOS)",
						"기본 APNs (iOS 기기 %d대)",
						"APNs nativo (%d dispositivo(s) iOS)",
						"Нативный APNs (iOS: %d)",
						"APNs nativo (%d dispositivo(s) iOS)",
						"Natives APNs (%d iOS-Gerät(e))",
						"APNs natif (%d appareil(s) iOS)",
						"APNs Asli (%d perangkat iOS)",
						"APNs เนทีฟ (อุปกรณ์ iOS %d เครื่อง)",
						"APNs nativo (%d dispositivo/i iOS)",
						"Natywne APNs (%d urządzeń iOS)",
						"APNs الأصلي (%d أجهزة iOS)",
						"Нативний APNs (пристроїв iOS: %d)",
						"APNs מובנה (%d מכשירי iOS)",
						"APNs Natif (%d peranti iOS)",
						cnt,
					))
				}
			} else {
				pushes = append(pushes, i18n.T20(
					"APNs 原生 (等待 iOS 设备注册)",
					"APNs 原生 (等待 iOS 裝置註冊)",
					"APNs Native (Waiting for iOS device registration)",
					"APNs ネイティブ (iOS デバイス登録待ち)",
					"Yerel APNs (iOS cihaz kaydı bekleniyor)",
					"APNs gốc (Đang chờ thiết bị iOS đăng ký)",
					"기본 APNs (iOS 기기 등록 대기 중)",
					"APNs nativo (Aguardando registro de dispositivo iOS)",
					"Нативный APNs (ожидание регистрации iOS)",
					"APNs nativo (esperando registro de dispositivo iOS)",
					"Natives APNs (wartet auf iOS-Geräteregistrierung)",
					"APNs natif (en attente d'enregistrement d'appareil iOS)",
					"APNs Asli (Menunggu pendaftaran perangkat iOS)",
					"APNs เนทีฟ (กำลังรอการลงทะเบียนอุปกรณ์ iOS)",
					"APNs nativo (in attesa di registrazione dispositivo iOS)",
					"Natywne APNs (oczekiwanie na rejestrację urządzenia iOS)",
					"APNs الأصلي (بانتظار تسجيل جهاز iOS)",
					"Нативний APNs (очікування реєстрації пристрою iOS)",
					"APNs מובנה (ממתין לרישום מכשיר iOS)",
					"APNs Natif (Menunggu pendaftaran peranti iOS)",
				))
			}
		}
		if notifCfg.FCMEnabled {
			pushes = append(pushes, "FCM (Android)")
		}
		if wd := notif.WebhookDispatcher(); wd != nil {
			if cnt := wd.EnabledChannelCount(); cnt > 0 {
				if i18n.IsPl() {
					pushes = append(pushes, fmt.Sprintf("Zewnętrzny push (%d %s)", cnt, i18n.PluralPl(cnt, "kanał", "kanały", "kanałów")))
				} else if i18n.IsAr() {
					pushes = append(pushes, fmt.Sprintf("إشعارات خارجية (%s)", i18n.PluralAr(cnt, "0 قنوات", "قناة واحدة", "قناتان", fmt.Sprintf("%d قنوات", cnt), fmt.Sprintf("%d قناة", cnt), fmt.Sprintf("%d قناة", cnt))))
				} else if i18n.IsUk() {
					pushes = append(pushes, fmt.Sprintf("Зовнішній push (%d %s)", cnt, i18n.PluralUk(cnt, "канал", "канали", "каналів")))
				} else if i18n.IsHe() {
					pushes = append(pushes, fmt.Sprintf("Push חיצוני (%s)", i18n.PluralHe(cnt, "ערוץ אחד", "2 ערוצים", fmt.Sprintf("%d ערוצים", cnt))))
				} else {
					pushes = append(pushes, i18n.Sprintf20(
						"外部推送 (%d 渠道)",
						"外部推播 (%d 渠道)",
						"External Push (%d channel(s))",
						"外部プッシュ (%d チャネル)",
						"Harici Bildirim (%d kanal)",
						"Đẩy bên ngoài (%d kênh)",
						"외부 푸시 (%d개 채널)",
						"Push externo (%d canal(is))",
						"Внешние каналы (%d)",
						"Push externo (%d canal(es))",
						"Externer Push (%d Kanal/Kanäle)",
						"Push externe (%d canal/canaux)",
						"Push Eksternal (%d kanal)",
						"การแจ้งเตือนภายนอก (%d ช่องทาง)",
						"Push esterno (%d canale/i)",
						"Zewnętrzny push (%d kanałów)",
						"إشعارات خارجية (%d قنوات)",
						"Зовнішній push (каналів: %d)",
						"Push חיצוני (%d ערוצים)",
						"Push Luaran (%d saluran)",
						cnt,
					))
				}
			}
		}
		if len(pushes) > 0 {
			pushSummary = strings.Join(pushes, " + ")
		}
	} else if !hubCfg.Headless && (powerGuard != nil || notif.IsCacheMissMonitoringActive()) {
		// Notifications disabled, still run lightweight watcher to drive sleep guard and/or shadow cache-miss audit.
		ensureWatcherStarted()
	}
	if hubCfg.Headless {
		// Headless Hub still uses notif to dispatch pushes relayed from LAN nodes.
		p.SetNotificationSink(notif)
	}
	if pushSummary == "" {
		if hubCfg.Mode == modeNode {
			pushSummary = i18n.T20(
				"转发至统一 Hub 推送",
				"轉發至統一 Hub 推播",
				"Relayed via Multigravity Hub",
				"統合 Hub 経由でプッシュ通知",
				"Multigravity Hub üzerinden iletilir",
				"Chuyển tiếp qua Multigravity Hub",
				"통합 Multigravity Hub로 전달",
				"Encaminhado via Multigravity Hub",
				"Пересылка через Multigravity Hub",
				"Reenviado vía Multigravity Hub",
				"Weitergeleitet über Multigravity Hub",
				"Relayé via Multigravity Hub",
				"Diteruskan melalui Multigravity Hub",
				"ส่งต่อผ่าน Multigravity Hub",
				"Inoltrato tramite Multigravity Hub",
				"Przekazywane przez Multigravity Hub",
				"مرحّل عبر Multigravity Hub",
				"Передається через Multigravity Hub",
				"מועבר דרך Multigravity Hub",
				"Disampaikan melalui Multigravity Hub",
			)
		} else {
			pushSummary = i18n.T20(
				"未配置 (支持 APNs / FCM)",
				"未設定 (支援 APNs / FCM)",
				"Not configured (Supports APNs / FCM)",
				"未設定 (APNs / FCM 対応)",
				"Yapılandırılmadı (APNs / FCM destekler)",
				"Chưa cấu hình (Hỗ trợ APNs / FCM)",
				"미설정 (APNs / FCM 지원)",
				"Não configurado (Suporta APNs / FCM)",
				"Не настроено (поддерживает APNs / FCM)",
				"No configurado (compatible con APNs / FCM)",
				"Nicht konfiguriert (unterstützt APNs / FCM)",
				"Non configuré (compatible APNs / FCM)",
				"Belum dikonfigurasi (Mendukung APNs / FCM)",
				"ยังไม่ได้ตั้งค่า (รองรับ APNs / FCM)",
				"Non configurato (supporta APNs / FCM)",
				"Nie skonfigurowano (obsługuje APNs / FCM)",
				"غير مضبوط (يدعم APNs / FCM)",
				"Не налаштовано (підтримує APNs / FCM)",
				"לא מוגדר (תומך ב-APNs / FCM)",
				"Tidak dikonfigurasi (Menyokong APNs / FCM)",
			)
		}
	}
	if notifCfg.PushRedact {
		pushSummary += i18n.T20(
			" [隐私脱敏]",
			" [隱私去識別化]",
			" [Redacted]",
			" [プライバシー保護]",
			" [Gizlilik Maskeli]",
			" [Ẩn riêng tư]",
			" [개인정보 가림]",
			" [Privacidade ocultada]",
			" [Скрытие данных]",
			" [Datos ocultos]",
			" [Geschwärzt]",
			" [Masqué]",
			" [Disamarkan]",
			" [ปกปิดข้อมูลส่วนตัว]",
			" [Oscurato]",
			" [Zanonimizowano]",
			" [محجوب]",
			" [Приховано]",
			" [מושחר]",
			" [Disunting]",
		)
	}

	// 5. Web frontend handler
	webHandler := web.Handler()

	alignGatewayAccountBackend(hubCfg.Headless)
	quotaAlerter := startGatewayQuotaGuardian(gatewayQuotaGuardianParams{
		watcherCtx: watcherCtx,
		headless:   hubCfg.Headless,
		notif:      notif,
		p:          p,
		cliProxy:   cliProxy,
		insp:       insp,
		cliInsp:    cliInsp,
		getWatcher: func() (*notifier.Watcher, *notifier.Watcher) {
			watcherMu.Lock()
			w, cw := watcher, cliWatcher
			watcherMu.Unlock()
			return w, cw
		},
	})
	// P1-5 Guardrail: Always preset TunnelEnabled from cfCfg.Enabled / customRelayCfg.Enabled (never from async cfTunnel != nil)
	// so loopback admin/AUTH_DISABLED protections remain strictly enforced while the tunnel initializes.
	authPolicy := auth.AuthPolicy{
		TunnelEnabled:  cfCfg.Enabled || customRelayCfg.Enabled(),
		ListenLoopback: listenLoopback,
		TrustLAN:       *trustLAN,
	}
	if hubMgr != nil && !hubMgr.IsLocalDualMode() {
		authPolicy.HubTokenValidator = hubMgr.ValidateHubAuthToken
	} else if nodeAgent != nil {
		authPolicy.HubTokenValidator = nodeAgent.ValidateHubRequestToken
	}
	authHandler.SetAuthPolicy(authPolicy)

	if auth.AuthDisabledRequested() && (authPolicy.TunnelEnabled || !authPolicy.ListenLoopback) {
		log.Fatalf("❌ AUTH_DISABLED is not allowed when a tunnel is enabled or the gateway is not loopback-only")
	}

	// 6 & 7. Build combined Root Router with Middleware
	wsDialHost := "127.0.0.1"
	if h := strings.Trim(strings.TrimSpace(*host), "[]"); h != "" && h != "0.0.0.0" && h != "::" {
		wsDialHost = h
	}
	localWSAddr := net.JoinHostPort(wsDialHost, strconv.Itoa(*port))

	// When MGY_FORCE_E2EE=1 wraps the main HTTP server, bind an isolated loopback-only listener for
	// e2ee.HandleWS internal decrypted WS dialing so HandleWS's injected X-Forwarded-Proto header is
	// never rejected with 426 by ForceE2EE middleware.
	var (
		innerWSListener net.Listener
		innerWSServer   *http.Server
	)
	if forceE2EE {
		var lErr error
		innerWSListener, lErr = net.Listen("tcp4", "127.0.0.1:0")
		if lErr != nil {
			log.Fatalf("❌ Failed to bind internal E2EE WS loopback listener: %v", lErr)
		}
		defer innerWSListener.Close()
		localWSAddr = innerWSListener.Addr().String()
	}

	adminStopCh := make(chan struct{}, 1)
	shutdownCtx, cancelShutdown := context.WithCancel(context.Background())
	defer cancelShutdown()
	var cliDiscoverer inspector.UpstreamDiscoverer
	if cliInsp != nil {
		cliDiscoverer = cliInsp
	}
	router := buildRouterWithOptions(authStore, authHandler, p, insp, time.Now(), webHandler, authPolicy, routerOptions{
		LocalWSAddr:     func() string { return localWSAddr },
		HubMgr:          hubMgr,
		NodeAgent:       nodeAgent,
		CLIProxy:        cliProxy,
		CLIInsp:         cliDiscoverer,
		RelayDisableWeb: relayDisableWeb,
		StrictReplay:    strictReplay,
		QuotaAlerter:    quotaAlerter,
		GatewayID:       gatewayID,
		ShutdownCtx:     shutdownCtx,
		OnE2EEHandler: func(eh *e2ee.Handler) {
			e2eeHandlerRef.Store(eh)
		},
		OnAdminShutdown: func() {
			select {
			case adminStopCh <- struct{}{}:
			default:
			}
		},
	})

	mainHandler := router
	if forceE2EE {
		mainHandler = wrapForceE2EEHandler(router, relayDisableWeb)
	}

	server := &http.Server{
		Addr:    listenAddr,
		Handler: mainHandler,
		// SEC-6: ReadHeaderTimeout and MaxHeaderBytes prevent Slowloris & header memory amplification.
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    64 << 10,
		// ReadTimeout and WriteTimeout are intentionally 0 (disabled) to avoid cutting off
		// WebSocket and SSE long-lived connections. Non-streaming JSON handlers apply per-request
		// read deadlines via http.ResponseController.
		ReadTimeout:  0,
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	var (
		tlsServer   *http.Server
		tlsListener net.Listener
	)
	if rawTLSListener != nil && nativeTLSConf != nil {
		tlsServer = &http.Server{
			Addr:              tlsListenAddr,
			Handler:           mainHandler,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}
		tlsListener = tls.NewListener(netutil.NewAdaptiveListener(rawTLSListener), nativeTLSConf)
		defer tlsListener.Close()
	}

	if innerWSListener != nil {
		innerWSServer = &http.Server{
			Handler:           router,
			ReadHeaderTimeout: 10 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ReadTimeout:       0,
			WriteTimeout:      0,
			IdleTimeout:       120 * time.Second,
		}
	}

	// Dedicated in-process HTTP server for relay_v1 yamux streams: strictly enforces zero-knowledge E2EE
	// via RelayGuardMiddleware + unspoofable ConnContext tagging (never bypassable via HTTP headers).
	relayServer := &http.Server{
		Handler:           e2ee.RelayGuardMiddlewareWithOptions(router, e2ee.RelayGuardOptions{DisableWeb: relayDisableWeb}),
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    64 << 10,
		ReadTimeout:       0,
		WriteTimeout:      0,
		IdleTimeout:       120 * time.Second,
		ConnContext: func(ctx context.Context, _ net.Conn) context.Context {
			return e2ee.WithRelayTransport(ctx)
		},
	}

	// Wrap the early-bound TCP listener with AdaptiveListener to support transparent PROXY protocol v1/v2 extraction
	// while maintaining complete compatibility with local curl and direct LAN connections.
	listener := netutil.NewAdaptiveListener(rawListener)
	defer listener.Close()

	// Graceful shutdown channel
	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, os.Interrupt, syscall.SIGTERM)

	// Persist secret-free runtime discovery metadata (<dataDir>/runtime.json) once the listener is live
	// so `mgy status` and `mgy stop` automatically discover custom ports and loopback bind hosts.
	runtimeMode := "run"
	if hubCfg.Mode == modeHub {
		runtimeMode = "hub"
	} else if hubCfg.Mode == modeNode {
		runtimeMode = "node"
	}
	runtimeMeta := buildGatewayRuntimeMetadata(activeDataDir, gatewayID, runtimeMode, *host, actualListenPort, rawListener.Addr(), ipv6Active, time.Now())
	if metaErr := writeRuntimeMetadata(activeDataDir, runtimeMeta); metaErr != nil {
		slog.Warn("⚠️  Failed to write runtime discovery metadata", "err", metaErr)
	}

	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ Server error: %v", err)
		}
	}()
	if tlsServer != nil && tlsListener != nil {
		go func() {
			if err := tlsServer.Serve(tlsListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				log.Fatalf("❌ Native TLS server error: %v", err)
			}
		}()
	}
	if innerWSServer != nil {
		go func() {
			if err := innerWSServer.Serve(innerWSListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
				slog.Warn("[E2EE] Internal WS loopback server exited", "err", err)
			}
		}()
	}
	go func() {
		if err := relayServer.Serve(relayListener); err != nil && err != http.ErrServerClosed && err != net.ErrClosed {
			slog.Warn("[Relay] HTTP server exited", "err", err)
		}
	}()

	// Brief pause to allow initial upstream detection (give newly launched managed CLI a short warmup window)
	if cliSup != nil && !hubCfg.Headless {
		warmupInsp := insp
		if dualActive && cliInsp != nil {
			warmupInsp = cliInsp
		}
		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if cur := warmupInsp.Current(); cur != nil && cur.IsHealthy {
				break
			}
			st := cliSup.Status().State
			if st == inspector.CLISupervisorBinaryMissing || st == inspector.CLISupervisorStandby {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
	} else {
		time.Sleep(100 * time.Millisecond)
	}

	// Start Hub discovery/probing or Node LAN responder & registration after listener is live
	var startupDiscovered []hub.DiscoveredNode
	if hubMgr != nil {
		hubMgr.Start(watcherCtx)
		if !disableDiscovery && !hubMgr.IsLocalDualMode() {
			scanCtx, scanCancel := context.WithTimeout(watcherCtx, 1500*time.Millisecond)
			startupDiscovered = hubMgr.ScanLAN(scanCtx, 1200*time.Millisecond)
			scanCancel()
		}
	}
	if nodeAgent != nil {
		nodeAgent.Start(watcherCtx)
	}

	var cliStatus *inspector.CLISupervisorStatus
	if cliSup != nil {
		st := cliSup.Status()
		cliStatus = &st
	}
	var (
		upstreamDesc      string
		cliConflictNotice string
	)
	if dualActive && cliInsp != nil {
		upstreamDesc = formatDualUpstreamBannerDesc(insp.Current(), insp.LastFailureReason(), cliInsp.Current(), cliInsp.LastFailureReason(), cliStatus)
		cliConflictNotice = formatCLIConflictBanner(false, cliInsp.Current(), cliInsp.LastFailureReason(), cliStatus, cliInsp.ExternalCLIMissingCSRFPIDs())
	} else {
		externalCLIConflictPIDs := insp.ExternalCLIMissingCSRFPIDs()
		upstreamDesc = formatUpstreamBannerDesc(hubCfg.Headless, insp.Current(), insp.LastFailureReason(), cliStatus)
		cliConflictNotice = formatCLIConflictBanner(hubCfg.Headless, insp.Current(), insp.LastFailureReason(), cliStatus, externalCLIConflictPIDs)
	}

	lanDisplay := netAddrs.LANIPv4
	if lanDisplay == "" && qrHost != "127.0.0.1" && !strings.Contains(qrHost, ":") {
		lanDisplay = qrHost
	}
	bannerRes := printGatewayStartupBanner(gatewayStartupBannerParams{
		authPolicy:        authPolicy,
		authStore:         authStore,
		cfCfg:             cfCfg,
		cfDomain:          tunnelState.domain,
		cfDomainMode:      tunnelState.mode,
		cliConflictNotice: cliConflictNotice,
		customRelayRes:    customRelayRes,
		ddnsHost:          ddnsHost,
		disableDiscovery:  disableDiscovery,
		extraHosts:        extraHosts,
		forceE2EE:         forceE2EE,
		host:              host,
		hubCfg:            hubCfg,
		hubMgr:            hubMgr,
		ipv6Active:        ipv6Active,
		lanDisplay:        lanDisplay,
		listenAddr:        listenAddr,
		nativeTLSPort:     nativeTLSPort,
		nodeAgent:         nodeAgent,
		pairingMgr:        pairingMgr,
		port:              port,
		printQR:           printQR,
		pushSummary:       pushSummary,
		qrDDNSParam:       qrDDNSParam,
		qrExplicitlySet:   qrExplicitlySet,
		qrHost:            qrHost,
		qrLANHost:         qrLANHost,
		qrPort:            qrPort,
		qrSSL:             qrSSL,
		relayDisableWeb:   relayDisableWeb,
		startupDiscovered: startupDiscovered,
		strictReplay:      strictReplay,
		tlsListenAddr:     tlsListenAddr,
		tlsPortFlag:       tlsPortFlag,
		tlsServer:         tlsServer,
		upstreamDesc:      upstreamDesc,
	})

	startGatewayPublicTunnelAsync(gatewayTunnelAsyncParams{
		watcherCtx:           watcherCtx,
		state:                tunnelState,
		authHandler:          authHandler,
		authStore:            authStore,
		pairingMgr:           pairingMgr,
		cfCfg:                cfCfg,
		cachedCFRes:          cachedCFRes,
		customRelayRes:       customRelayRes,
		relayListener:        relayListener,
		localWSAddr:          localWSAddr,
		netAddrs:             netAddrs,
		qrExplicitlySet:      qrExplicitlySet,
		bannerShownPortalURL: bannerRes.bannerShownPortalURL,
		initialQRHost:        bannerRes.initialQRHost,
		printedInitialQR:     bannerRes.printedInitialQR,
		shouldPrintQR:        bannerRes.shouldPrintQR,
	})

	// Non-blocking background check for newer gateway releases (rate-limited to once per 12h)
	updater.StartBackgroundUpdateCheck(watcherCtx, Version)

	var restartBinaryPath string
	select {
	case <-stopCh:
		slog.Info(i18n.T20(
			"🛑 网关正在安全停止...",
			"🛑 閘道正在安全停止...",
			"🛑 Gateway is gracefully shutting down...",
			"🛑 ゲートウェイを安全に停止しています...",
			"🛑 Gateway güvenli şekilde durduruluyor...",
			"🛑 Gateway đang dừng an toàn...",
			"🛑 게이트웨이를 안전하게 종료하는 중...",
			"🛑 Encerrando o Gateway com segurança...",
			"🛑 Шлюз корректно останавливается...",
			"🛑 El Gateway se está deteniendo de forma segura...",
			"🛑 Gateway wird sauber heruntergefahren...",
			"🛑 Arrêt progressif de la passerelle en cours...",
			"🛑 Menghentikan Gateway dengan aman...",
			"🛑 กำลังปิดเกตเวย์อย่างปลอดภัย...",
			"🛑 Arresto sicuro del gateway in corso...",
			"🛑 Bezpieczne zatrzymywanie bramy...",
			"🛑 جارٍ إيقاف البوابة بأمان...",
			"🛑 Шлюз коректно зупиняється...",
			"🛑 השער נסגר בצורה מסודרת...",
			"🛑 Get laluan sedang ditutup dengan selamat...",
		))
	case <-adminStopCh:
		slog.Info(i18n.T20(
			"🛑 收到本机停止指令，网关正在安全停止...",
			"🛑 收到本機停止指令，閘道正在安全停止...",
			"🛑 Received local stop command, gracefully shutting down...",
			"🛑 ローカル停止要求を受信しました。ゲートウェイを安全に停止しています...",
			"🛑 Yerel durdurma komutu alındı, Gateway güvenli şekilde durduruluyor...",
			"🛑 Đã nhận lệnh dừng cục bộ, Gateway đang dừng an toàn...",
			"🛑 로컬 중지 명령을 수신하여 게이트웨이를 안전하게 종료하는 중...",
			"🛑 Comando local de parada recebido, encerrando o Gateway com segurança...",
			"🛑 Получена локальная команда остановки, шлюз корректно завершается...",
			"🛑 Comando local de parada recibido, deteniendo el Gateway de forma segura...",
			"🛑 Lokaler Stoppbefehl empfangen, Gateway wird sauber beendet...",
			"🛑 Commande d'arrêt local reçue, arrêt progressif de la passerelle...",
			"🛑 Perintah berhenti lokal diterima, menghentikan Gateway dengan aman...",
			"🛑 ได้รับคำสั่งหยุดจากเครื่องแล้ว กำลังปิดเกตเวย์อย่างปลอดภัย...",
			"🛑 Ricevuto comando di arresto locale, arresto sicuro del gateway in corso...",
			"🛑 Odebrano lokalne polecenie zatrzymania, bezpieczne zamykanie bramy...",
			"🛑 تم استلام أمر إيقاف محلي، جارٍ الإيقاف بأمان...",
			"🛑 Отримано локальну команду зупинки, шлюз коректно завершується...",
			"🛑 התקבלה פקודת עצירה מקומית, השער נסגר בצורה מסודרת...",
			"🛑 Perintah henti tempatan diterima, sedang menutup get laluan dengan selamat...",
		))
	case restartBinaryPath = <-restartCh:
		slog.Info(i18n.T20(
			"🔄 mgy 网关更新完成，正在优雅重启以加载新版本...",
			"🔄 mgy 閘道更新完成，正在優雅重啟以載入新版本...",
			"🔄 mgy gateway updated, gracefully restarting to load the new version...",
			"🔄 mgy ゲートウェイを更新しました。新バージョンを読み込むため再起動しています...",
			"🔄 mgy Gateway güncellendi, yeni sürümü yüklemek için yeniden başlatılıyor...",
			"🔄 Đã cập nhật mgy Gateway, đang khởi động lại an toàn để tải phiên bản mới...",
			"🔄 mgy 게이트웨이 업데이트 완료, 새 버전 로드를 위해 안전하게 재시작하는 중...",
			"🔄 Gateway mgy atualizado, reiniciando com segurança para carregar a nova versão...",
			"🔄 Шлюз mgy обновлён, плавный перезапуск для загрузки новой версии...",
			"🔄 Gateway mgy actualizado, reiniciando de forma segura para cargar la nueva versión...",
			"🔄 mgy-Gateway aktualisiert, starte sauber neu, um die neue Version zu laden...",
			"🔄 Passerelle mgy mise à jour, redémarrage en cours pour charger la nouvelle version...",
			"🔄 Gateway mgy diperbarui, memulai ulang dengan aman untuk memuat versi baru...",
			"🔄 อัปเดตเกตเวย์ mgy เสร็จสิ้น กำลังรีสตาร์ทอย่างนุ่มนวลเพื่อโหลดเวอร์ชันใหม่...",
			"🔄 Gateway mgy aggiornato, riavvio sicuro per caricare la nuova versione...",
			"🔄 Brama mgy zaktualizowana, bezpieczny restart w celu załadowania nowej wersji...",
			"🔄 تم تحديث بوابة mgy، جارٍ إعادة التشغيل بأمان لتحميل الإصدار الجديد...",
			"🔄 Шлюз mgy оновлено, виконується коректний перезапуск для завантаження нової версії...",
			"🔄 שער mgy עודכן, מופעל מחדש בצורה מסודרת לטעינת הגרסה החדשה...",
			"🔄 Get laluan mgy telah dikemas kini, sedang memulakan semula dengan selamat untuk memuatkan versi baharu...",
		), "binary", restartBinaryPath)
	}

	// 1. Cancel long-polling local admin handlers and stop background watchers before draining HTTP servers.
	cancelShutdown()
	cancelWatcher()
	if hubMgr != nil {
		hubMgr.Stop()
	}
	insp.Stop()
	if cliInsp != nil {
		cliInsp.Stop()
	}
	if cliSup != nil {
		cliSup.Stop()
	}
	stopCFTunnel()

	// 2. Gracefully close all tracked WebSocket connections (proxy + outer E2EE WS) so HTTP servers can drain
	p.Shutdown()
	if cliProxy != nil {
		cliProxy.Shutdown()
	}
	if eh := e2eeHandlerRef.Load(); eh != nil {
		eh.Shutdown()
	}

	// 3. Shutdown all HTTP servers concurrently with a bounded timeout, forcing Close() on any
	// server that still has non-WS streaming requests after the deadline so restart never stalls.
	shutdownTimeout := 10 * time.Second
	if restartBinaryPath != "" {
		shutdownTimeout = 6 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutdownHTTPServer := func(name string, srv *http.Server, warnOnErr bool) {
		if srv == nil {
			return
		}
		if err := srv.Shutdown(ctx); err != nil {
			if warnOnErr {
				slog.Warn(name+" shutdown error, forcing close", "err", err)
			}
			_ = srv.Close()
		}
	}
	var srvWG sync.WaitGroup
	for _, item := range []struct {
		name string
		srv  *http.Server
		warn bool
	}{
		{name: "Relay server", srv: relayServer, warn: false},
		{name: "Inner E2EE WS server", srv: innerWSServer, warn: false},
		{name: "Native TLS server", srv: tlsServer, warn: true},
		{name: "Server", srv: server, warn: true},
	} {
		if item.srv == nil {
			continue
		}
		srvWG.Add(1)
		go func(name string, srv *http.Server, warn bool) {
			defer srvWG.Done()
			shutdownHTTPServer(name, srv, warn)
		}(item.name, item.srv, item.warn)
	}
	srvWG.Wait()
	// Note: runtime metadata removal and instLock.Release() run in the outermost defer registered
	// at the top of runGatewayServerOnce — strictly AFTER deferred authStore/cacheAuditor/listener
	// cleanup completes and strictly BEFORE runGatewayServerWithMode invokes performSelfRestart.
	slog.Info(i18n.T20(
		"✅ 网关已完全退出。",
		"✅ 閘道已完全退出。",
		"✅ Gateway stopped cleanly.",
		"✅ ゲートウェイを正常に終了しました。",
		"✅ Gateway güvenli şekilde durduruldu.",
		"✅ Gateway đã dừng hoàn toàn.",
		"✅ 게이트웨이가 정상적으로 종료되었습니다.",
		"✅ Gateway encerrado com sucesso.",
		"✅ Шлюз корректно остановлен.",
		"✅ Gateway detenido correctamente.",
		"✅ Gateway sauber beendet.",
		"✅ Passerelle arrêtée proprement.",
		"✅ Gateway berhenti dengan bersih.",
		"✅ หยุดเกตเวย์เรียบร้อยแล้ว",
		"✅ Gateway arrestato correttamente.",
		"✅ Brama została poprawnie zatrzymana.",
		"✅ تم إيقاف البوابة بنجاح.",
		"✅ Шлюз коректно зупинено.",
		"✅ השער נעצר בצורה מסודרת.",
		"✅ Get laluan dihentikan dengan bersih.",
	))
	if restartBinaryPath != "" {
		keepLogOpenForRestart = true
		return gatewayRunResult{restartBinaryPath: restartBinaryPath, rotLog: rotLog}
	}
	return gatewayRunResult{}
}
