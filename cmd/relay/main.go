package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"antigravity-mobile/internal/pushrelay"
	"antigravity-mobile/internal/relay"
)

// BuildVersion is optionally injected at build time via -ldflags "-X main.BuildVersion=...".
var BuildVersion = ""

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "token", "sign-token":
			if err := runTokenCmd(os.Args[2:], os.Stdout, os.Stderr); err != nil {
				fmt.Fprintf(os.Stderr, "error: %v\n", err)
				os.Exit(1)
			}
			return
		case "healthcheck":
			if err := runHealthcheckCmd(os.Args[2:], os.Stdout, os.Stderr); err != nil {
				fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
				os.Exit(1)
			}
			return
		case "version", "-v", "--version":
			printVersion(os.Stdout)
			return
		case "help", "-h", "--help":
			printUsage(os.Stdout)
			return
		}
	}

	defaultCert, defaultKey := resolveTLSPathsFromEnv()
	listenAddr := flag.String("listen", envOrDefault("MGY_RELAY_LISTEN", ":443"), "HTTPS listen address")
	tlsCert := flag.String("tls-cert", defaultCert, "TLS certificate path (empty for plain HTTP)")
	tlsKey := flag.String("tls-key", defaultKey, "TLS private key path")
	controlHosts := flag.String("control-hosts", envOrDefault("MGY_RELAY_CONTROL_HOSTS", "relay.jiuge.space"), "Comma-separated control hostnames")
	allowedSuffixes := flag.String("allowed-suffixes", envOrDefaultAllowEmpty("MGY_RELAY_ALLOWED_SUFFIXES", ".jiuge.space"), "Comma-separated allowed tunnel domain suffixes (empty allows any non-reserved domain)")
	reservedHosts := flag.String("reserved-hosts", strings.TrimSpace(os.Getenv("MGY_RELAY_RESERVED_HOSTS")), "Comma-separated additional reserved hostnames forbidden as user tunnels")
	extraSigningSecretsRaw := flag.String("extra-signing-secrets", strings.TrimSpace(os.Getenv("MGY_RELAY_EXTRA_SIGNING_SECRETS")), "Comma-separated additional HMAC signing secrets accepted for verify-only rotation/cutover")
	tenantsFile := flag.String("tenants-file", strings.TrimSpace(os.Getenv("MGY_RELAY_TENANTS_FILE")), "Optional path to JSON file configuring isolated secondary relay tenants")
	tenantsInline := flag.String("tenants", strings.TrimSpace(os.Getenv("MGY_RELAY_TENANTS")), "Optional inline JSON configuring isolated secondary relay tenants")
	trustedProxyCIDRsRaw := flag.String("trusted-proxy-cidrs", strings.TrimSpace(os.Getenv("MGY_RELAY_TRUSTED_PROXY_CIDRS")), "Comma-separated proxy/CDN CIDRs trusted to set CF-Connecting-IP and CF-Ray")
	maxTunnels := flag.Int("max-tunnels", envIntOrDefault("MGY_RELAY_MAX_TUNNELS", 10000), "Maximum concurrent gateway tunnels")
	maxStreams := flag.Int("max-streams", envIntOrDefault("MGY_RELAY_MAX_STREAMS_PER_TUNNEL", 64), "Maximum concurrent streams per tunnel")
	maxReqBodyMB := flag.Int("max-req-body-mb", envIntAllowDisable("MGY_RELAY_MAX_REQ_BODY_MB", 80), "Maximum HTTP request body size in MiB (<=0 disables)")
	perTunnelMbps := flag.Float64("per-tunnel-mbps", envFloatAllowDisable("MGY_RELAY_PER_TUNNEL_MBPS", 20), "Sustained per-tunnel bandwidth limit in Mbps (<=0 disables)")
	perTunnelBurstMB := flag.Int("per-tunnel-burst-mb", envIntAllowDisable("MGY_RELAY_PER_TUNNEL_BURST_MB", 16), "Per-tunnel bandwidth burst allowance in MiB")
	dailySoftGB := flag.Float64("daily-soft-gb", envFloatAllowDisable("MGY_RELAY_PER_TUNNEL_DAILY_SOFT_GB", 2), "Rolling 24h per-tunnel GiB triggering soft-throttle (<=0 disables)")
	dailyHardGB := flag.Float64("daily-hard-gb", envFloatAllowDisable("MGY_RELAY_PER_TUNNEL_DAILY_HARD_GB", 10), "Rolling 24h per-tunnel GiB triggering hard 429 cutoff (<=0 disables)")
	ipDailySoftGB := flag.Float64("ip-daily-soft-gb", envFloatAllowDisable("MGY_RELAY_PER_IP_DAILY_SOFT_GB", 6), "Rolling 24h per-gateway-IP GiB triggering soft-throttle across all SIDs (<=0 disables)")
	ipDailyHardGB := flag.Float64("ip-daily-hard-gb", envFloatAllowDisable("MGY_RELAY_PER_IP_DAILY_HARD_GB", 20), "Rolling 24h per-gateway-IP GiB triggering hard 429 cutoff across all SIDs (<=0 disables)")
	throttleKBps := flag.Int("throttle-kbps", envIntAllowDisable("MGY_RELAY_PER_TUNNEL_THROTTLE_KBPS", 256), "Downgraded per-tunnel rate in KiB/s when soft-throttled")
	perTunnelRPS := flag.Float64("per-tunnel-rps", envFloatAllowDisable("MGY_RELAY_PER_TUNNEL_RPS", 120), "Sustained per-tunnel HTTP requests per second (<=0 disables)")
	idleEvictAfter := flag.Duration("idle-evict-after", envDurationAllowDisable("MGY_RELAY_IDLE_EVICT_AFTER", 7*24*time.Hour), "Evict zero-business-stream eco tunnels with close code 4000 after this duration (<=0 disables)")
	idleEvictHighWaterPct := flag.Int("idle-evict-high-water-pct", envIntAllowDisable("MGY_RELAY_IDLE_EVICT_HIGH_WATER_PCT", 75), "Tenant max-tunnels percentage triggering LRU eviction of idle eco tunnels (<=0 disables)")
	pushHostsRaw := flag.String("push-hosts", strings.TrimSpace(os.Getenv("MGY_PUSH_HOSTS")), "Comma-separated hostnames serving the opt-in stateless APNs/FCM push relay (empty disables)")
	pushTLSCert := flag.String("push-tls-cert", strings.TrimSpace(os.Getenv("MGY_PUSH_TLS_CERT")), "Optional dedicated TLS certificate path for -push-hosts (served via SNI)")
	pushTLSKey := flag.String("push-tls-key", strings.TrimSpace(os.Getenv("MGY_PUSH_TLS_KEY")), "Optional dedicated TLS private key path for -push-hosts (served via SNI)")
	pushAuthToken := flag.String("push-auth-token", firstNonEmptyEnv("MGY_PUSH_AUTH_TOKEN", "APNS_RELAY_AUTH_TOKEN"), "Optional Bearer auth token required on -push-hosts")
	pushNodeName := flag.String("push-node-name", strings.TrimSpace(os.Getenv("MGY_PUSH_NODE_NAME")), "Optional node identifier returned by push relay /healthz")
	pushStatsInterval := flag.Duration("push-stats-interval", envDurationAllowDisable("MGY_PUSH_STATS_INTERVAL", time.Hour), "Periodic push relay summary log interval (<=0 disables)")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	secret := strings.TrimSpace(os.Getenv("MGY_RELAY_SIGNING_SECRET"))
	if secret == "" {
		logger.Error("MGY_RELAY_SIGNING_SECRET is required")
		os.Exit(1)
	}

	toBytesOrDisable := func(v float64, unit float64) int64 {
		if v <= 0 {
			return -1
		}
		return int64(v * unit)
	}
	rpsVal := *perTunnelRPS
	if rpsVal <= 0 {
		rpsVal = -1
	}
	idleEvictVal := *idleEvictAfter
	if idleEvictVal <= 0 {
		idleEvictVal = -1
	}
	highWaterVal := *idleEvictHighWaterPct
	if highWaterVal <= 0 {
		highWaterVal = -1
	}

	trustedProxyCIDRs, err := parseTrustedProxyCIDRs(*trustedProxyCIDRsRaw)
	if err != nil {
		logger.Error("invalid MGY_RELAY_TRUSTED_PROXY_CIDRS / -trusted-proxy-cidrs", "err", err)
		os.Exit(1)
	}

	pushHosts := normalizeHostList(splitCSV(*pushHostsRaw))
	reservedHostList := splitCSV(*reservedHosts)
	if len(pushHosts) > 0 {
		reservedHostList = append(reservedHostList, pushHosts...)
	}

	extraSigningSecrets := splitCSV(*extraSigningSecretsRaw)
	extraTenants, tenantTLSSpecs, err := loadRelayTenantSpecs(*tenantsFile, *tenantsInline)
	if err != nil {
		logger.Error("failed to load relay tenants", "err", err)
		os.Exit(1)
	}
	if err := validatePushTenantNoOverlap(pushHosts, extraTenants); err != nil {
		logger.Error("push/tenant configuration conflict", "err", err)
		os.Exit(1)
	}

	relaySrv, err := relay.NewServer(relay.ServerConfig{
		SigningSecret:                 secret,
		ExtraSigningSecrets:           extraSigningSecrets,
		ControlHosts:                  splitCSV(*controlHosts),
		AllowedSuffixes:               splitCSV(*allowedSuffixes),
		ReservedHosts:                 reservedHostList,
		TrustedProxyCIDRs:             trustedProxyCIDRs,
		Tenants:                       extraTenants,
		MaxTunnels:                    *maxTunnels,
		MaxStreamsPerTunnel:           *maxStreams,
		MaxRequestBodyBytes:           toBytesOrDisable(float64(*maxReqBodyMB), 1<<20),
		PerTunnelRateBytesPerSec:      toBytesOrDisable(*perTunnelMbps, 125_000),
		PerTunnelBurstBytes:           toBytesOrDisable(float64(*perTunnelBurstMB), 1<<20),
		PerTunnelDailySoftBytes:       toBytesOrDisable(*dailySoftGB, 1<<30),
		PerTunnelDailyHardBytes:       toBytesOrDisable(*dailyHardGB, 1<<30),
		PerIPDailySoftBytes:           toBytesOrDisable(*ipDailySoftGB, 1<<30),
		PerIPDailyHardBytes:           toBytesOrDisable(*ipDailyHardGB, 1<<30),
		PerTunnelThrottledBytesPerSec: toBytesOrDisable(float64(*throttleKBps), 1<<10),
		PerTunnelRPS:                  rpsVal,
		IdleEvictTimeout:              idleEvictVal,
		IdleEvictHighWaterPct:         highWaterVal,
		Logger:                        logger,
	})
	if err != nil {
		logger.Error("failed to initialize relay server", "err", err)
		os.Exit(1)
	}
	defer relaySrv.Close()

	var rootHandler http.Handler = relaySrv
	var pushSrv *pushrelay.Server
	if len(pushHosts) > 0 {
		apnsKeyPEM, err := loadInlineOrFileSecret("MGY_PUSH_APNS_PRIVATE_KEY", "MGY_PUSH_APNS_PRIVATE_KEY_FILE")
		if err != nil {
			logger.Error("failed to load MGY_PUSH_APNS_PRIVATE_KEY(_FILE)", "err", err)
			os.Exit(1)
		}
		fcmSAJSON, err := loadInlineOrFileSecret("MGY_PUSH_FCM_SERVICE_ACCOUNT_JSON", "MGY_PUSH_FCM_SERVICE_ACCOUNT_FILE")
		if err != nil {
			logger.Error("failed to load MGY_PUSH_FCM_SERVICE_ACCOUNT_JSON(_FILE)", "err", err)
			os.Exit(1)
		}
		pushSrv, err = pushrelay.NewServer(pushrelay.Config{
			NodeName:  *pushNodeName,
			AuthToken: *pushAuthToken,
			APNs: pushrelay.APNsConfig{
				PrivateKeyPEM: apnsKeyPEM,
				KeyID:         strings.TrimSpace(os.Getenv("MGY_PUSH_APNS_KEY_ID")),
				TeamID:        strings.TrimSpace(os.Getenv("MGY_PUSH_APNS_TEAM_ID")),
				BundleID:      strings.TrimSpace(os.Getenv("MGY_PUSH_APNS_BUNDLE_ID")),
			},
			FCM: pushrelay.FCMConfig{
				ServiceAccountJSON: fcmSAJSON,
			},
			TrustedProxyCIDRs: trustedProxyCIDRs,
			Logger:            logger,
			StatsInterval:     *pushStatsInterval,
		})
		if err != nil {
			logger.Error("failed to initialize push relay module", "err", err)
			os.Exit(1)
		}
		rootHandler = newHostDispatchHandler(relaySrv, pushSrv, pushHosts)
	}

	sniRoutes := make([]sniCertSpec, 0, len(tenantTLSSpecs)+1)
	if strings.TrimSpace(*pushTLSCert) != "" || strings.TrimSpace(*pushTLSKey) != "" {
		sniRoutes = append(sniRoutes, sniCertSpec{
			Label:      "push",
			CertPath:   strings.TrimSpace(*pushTLSCert),
			KeyPath:    strings.TrimSpace(*pushTLSKey),
			ExactHosts: pushHosts,
		})
	}
	sniRoutes = append(sniRoutes, tenantTLSSpecs...)

	certMgr, useTLS, err := newSNICertManager(strings.TrimSpace(*tlsCert), strings.TrimSpace(*tlsKey), sniRoutes)
	if err != nil {
		logger.Error("failed to load TLS certificates", "err", err)
		os.Exit(1)
	}
	var tlsConfig *tls.Config
	if certMgr != nil {
		tlsConfig = certMgr.TLSConfig()
	} else {
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}

	httpSrv := &http.Server{
		Addr:              *listenAddr,
		Handler:           rootHandler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       0, // intentionally 0 for long-lived WebSocket tunnels; non-WS requests enforce per-request ResponseController deadlines
		MaxHeaderBytes:    64 << 10,
		IdleTimeout:       120 * time.Second,
		TLSConfig:         tlsConfig,
	}

	stopCh := make(chan os.Signal, 1)
	signal.Notify(stopCh, os.Interrupt, syscall.SIGTERM)

	reloadStopCh := make(chan struct{})
	if useTLS && certMgr != nil {
		hupCh := make(chan os.Signal, 1)
		signal.Notify(hupCh, syscall.SIGHUP)
		go func() {
			defer signal.Stop(hupCh)
			for {
				select {
				case <-reloadStopCh:
					return
				case <-hupCh:
					if rerr := certMgr.Reload(); rerr != nil {
						logger.Error("TLS certificate reload on SIGHUP failed; keeping previous certs", "err", rerr)
					} else {
						logger.Info("TLS certificates reloaded via SIGHUP", "sni_routes", len(sniRoutes))
					}
				}
			}
		}()
	}

	go func() {
		var srvErr error
		if useTLS {
			logger.Info("mgy-relay starting (TLS)",
				"version", relay.RelayVersion,
				"listen", *listenAddr,
				"control_hosts", *controlHosts,
				"allowed_suffixes", *allowedSuffixes,
				"extra_signing_secrets_count", len(extraSigningSecrets),
				"extra_tenants_count", len(extraTenants),
				"sni_cert_routes", len(sniRoutes),
				"push_hosts", strings.Join(pushHosts, ","),
				"push_apns_ready", pushSrv != nil && pushSrv.APNsConfigured(),
				"push_fcm_ready", pushSrv != nil && pushSrv.FCMConfigured(),
				"push_stats_interval", pushStatsInterval.String(),
				"max_streams", *maxStreams,
				"max_req_body_mb", *maxReqBodyMB,
				"per_tunnel_mbps", *perTunnelMbps,
				"daily_soft_gb", *dailySoftGB,
				"daily_hard_gb", *dailyHardGB,
				"ip_daily_soft_gb", *ipDailySoftGB,
				"ip_daily_hard_gb", *ipDailyHardGB,
				"per_tunnel_rps", *perTunnelRPS,
				"idle_evict_after", idleEvictAfter.String(),
				"idle_evict_high_water_pct", *idleEvictHighWaterPct,
			)
			srvErr = httpSrv.ListenAndServeTLS("", "")
		} else {
			logger.Info("mgy-relay starting (plain HTTP)",
				"version", relay.RelayVersion,
				"listen", *listenAddr,
				"control_hosts", *controlHosts,
				"allowed_suffixes", *allowedSuffixes,
				"extra_signing_secrets_count", len(extraSigningSecrets),
				"push_hosts", strings.Join(pushHosts, ","),
				"push_apns_ready", pushSrv != nil && pushSrv.APNsConfigured(),
				"push_fcm_ready", pushSrv != nil && pushSrv.FCMConfigured(),
				"push_stats_interval", pushStatsInterval.String(),
				"max_streams", *maxStreams,
				"max_req_body_mb", *maxReqBodyMB,
				"per_tunnel_mbps", *perTunnelMbps,
				"daily_soft_gb", *dailySoftGB,
				"daily_hard_gb", *dailyHardGB,
				"ip_daily_soft_gb", *ipDailySoftGB,
				"ip_daily_hard_gb", *ipDailyHardGB,
				"per_tunnel_rps", *perTunnelRPS,
				"idle_evict_after", idleEvictAfter.String(),
				"idle_evict_high_water_pct", *idleEvictHighWaterPct,
			)
			srvErr = httpSrv.ListenAndServe()
		}
		if srvErr != nil && srvErr != http.ErrServerClosed {
			logger.Error("relay server failed", "err", srvErr)
			os.Exit(1)
		}
	}()

	<-stopCh
	close(reloadStopCh)
	logger.Info("mgy-relay shutting down...")
	relaySrv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	if pushSrv != nil {
		pushSrv.Close()
	}
	logger.Info("mgy-relay stopped cleanly")
}

func printVersion(w io.Writer) {
	if v := strings.TrimSpace(BuildVersion); v != "" {
		fmt.Fprintf(w, "mgy-relay %s (relay-protocol %s)\n", v, relay.RelayVersion)
		return
	}
	fmt.Fprintf(w, "mgy-relay %s\n", relay.RelayVersion)
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `mgy-relay - Multigravity Zero-Knowledge E2EE Reverse Relay

Usage:
  mgy-relay [server flags]
  mgy-relay token --domain <host> [--secret <secret>] [--endpoint <wss-url>] [--json]
  mgy-relay healthcheck [--url <http(s)-url>] [--timeout <duration>]
  mgy-relay version

Subcommands:
  token (sign-token)  Issue an offline signed mgyr1 token for BYO-Relay self-hosting (no Worker needed)
  healthcheck         Probe local /healthz endpoint (for Docker/orchestrator HEALTHCHECK)
  version             Print relay build and protocol version

Server Flags:
  -listen            HTTPS/HTTP listen address (default ":443", env: MGY_RELAY_LISTEN)
  -tls-cert          TLS certificate path; empty for plain HTTP behind a TLS terminator (env: MGY_RELAY_TLS_CERT)
  -tls-key           TLS private key path (env: MGY_RELAY_TLS_KEY)
  -control-hosts     Comma-separated control hostnames (env: MGY_RELAY_CONTROL_HOSTS)
  -allowed-suffixes  Comma-separated allowed tunnel domain suffixes (env: MGY_RELAY_ALLOWED_SUFFIXES)
  -reserved-hosts    Comma-separated additional reserved hostnames (env: MGY_RELAY_RESERVED_HOSTS)
  -tenants-file      JSON file configuring isolated secondary relay tenants + SNI certs (env: MGY_RELAY_TENANTS_FILE)
  -tenants           Inline JSON configuring isolated secondary relay tenants (env: MGY_RELAY_TENANTS)
  -max-tunnels        Maximum concurrent gateway tunnels (default 10000, env: MGY_RELAY_MAX_TUNNELS)
  -max-streams        Maximum concurrent streams per tunnel (default 64, env: MGY_RELAY_MAX_STREAMS_PER_TUNNEL)
  -max-req-body-mb    Maximum HTTP request body size in MiB (default 80, env: MGY_RELAY_MAX_REQ_BODY_MB)
  -per-tunnel-mbps    Sustained per-tunnel bandwidth in Mbps (default 20, env: MGY_RELAY_PER_TUNNEL_MBPS)
  -per-tunnel-burst-mb Per-tunnel burst allowance in MiB (default 16, env: MGY_RELAY_PER_TUNNEL_BURST_MB)
  -daily-soft-gb      Rolling 24h GiB triggering soft-throttle (default 2, env: MGY_RELAY_PER_TUNNEL_DAILY_SOFT_GB)
  -daily-hard-gb      Rolling 24h GiB triggering hard 429 cutoff (default 10, env: MGY_RELAY_PER_TUNNEL_DAILY_HARD_GB)
  -ip-daily-soft-gb   Rolling 24h per-gateway-IP GiB triggering soft-throttle (default 6, env: MGY_RELAY_PER_IP_DAILY_SOFT_GB)
  -ip-daily-hard-gb   Rolling 24h per-gateway-IP GiB triggering hard 429 cutoff (default 20, env: MGY_RELAY_PER_IP_DAILY_HARD_GB)
  -throttle-kbps      Soft-throttled rate in KiB/s (default 256, env: MGY_RELAY_PER_TUNNEL_THROTTLE_KBPS)
  -per-tunnel-rps     Per-tunnel HTTP req/s limit (default 120, env: MGY_RELAY_PER_TUNNEL_RPS)
  -idle-evict-after   Evict idle eco tunnels with WS close 4000 after duration (default 168h, env: MGY_RELAY_IDLE_EVICT_AFTER)
  -idle-evict-high-water-pct  Tenant capacity % triggering LRU eviction of idle eco tunnels (default 75, env: MGY_RELAY_IDLE_EVICT_HIGH_WATER_PCT)
  -push-hosts         Comma-separated hostnames for opt-in stateless APNs/FCM push relay (env: MGY_PUSH_HOSTS)
  -push-tls-cert      Optional SNI TLS cert for -push-hosts (env: MGY_PUSH_TLS_CERT)
  -push-tls-key       Optional SNI TLS private key for -push-hosts (env: MGY_PUSH_TLS_KEY)
  -push-auth-token      Optional Bearer token for -push-hosts (env: MGY_PUSH_AUTH_TOKEN)
  -push-node-name       Optional node label in push /healthz (env: MGY_PUSH_NODE_NAME)
  -push-stats-interval  Periodic push summary log interval (default 1h, env: MGY_PUSH_STATS_INTERVAL)`)
}

func runTokenCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("token", flag.ContinueOnError)
	fs.SetOutput(stderr)

	domain := fs.String("domain", "", "Public tunnel hostname routed to this gateway (e.g. dev.example.com)")
	secret := fs.String("secret", strings.TrimSpace(os.Getenv("MGY_RELAY_SIGNING_SECRET")), "Relay HMAC signing secret (defaults to MGY_RELAY_SIGNING_SECRET)")
	prefix := fs.String("prefix", relay.DefaultTokenPrefix, "Bearer token prefix (e.g. mgyr1, mdxr1)")
	shortID := fs.String("short-id", "", "Optional 8-char hex short ID (auto-generated if empty)")
	ownerHash := fs.String("owner-hash", "", "Optional 16..64-char hex owner hash (auto-generated if empty)")
	region := fs.String("region", "self", "Optional region label (e.g. self, home, office)")
	endpoint := fs.String("endpoint", "", "Optional control endpoint URL for env snippet (e.g. wss://relay.example.com/_mgy_tunnel)")
	jsonOut := fs.Bool("json", false, "Emit machine-readable JSON only")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cleanDomain := strings.ToLower(strings.TrimSpace(*domain))
	cleanDomain = strings.TrimPrefix(cleanDomain, "https://")
	cleanDomain = strings.TrimPrefix(cleanDomain, "http://")
	cleanDomain = strings.TrimRight(cleanDomain, "/")
	if cleanDomain == "" {
		return fmt.Errorf("--domain is required (e.g. --domain dev.example.com)")
	}
	cleanSecret := strings.TrimSpace(*secret)
	if cleanSecret == "" {
		return fmt.Errorf("--secret or MGY_RELAY_SIGNING_SECRET is required")
	}

	sid := strings.ToLower(strings.TrimSpace(*shortID))
	if sid == "" {
		var err error
		sid, err = randomHexBytes(4)
		if err != nil {
			return fmt.Errorf("generate short-id: %w", err)
		}
	}
	oh := strings.ToLower(strings.TrimSpace(*ownerHash))
	if oh == "" {
		var err error
		oh, err = randomHexBytes(16)
		if err != nil {
			return fmt.Errorf("generate owner-hash: %w", err)
		}
	}

	claims := relay.TokenClaims{
		Version:   1,
		ShortID:   sid,
		OwnerHash: oh,
		Domain:    cleanDomain,
		Region:    strings.ToLower(strings.TrimSpace(*region)),
		IssuedAt:  time.Now().Unix(),
	}
	tok, err := relay.SignTokenWithPrefix(*prefix, cleanSecret, claims)
	if err != nil {
		return err
	}
	// Self-verify so invalid --domain / --short-id / --owner-hash / --prefix fail immediately.
	if _, err := relay.VerifyTokenWithPrefixAny(*prefix, cleanSecret, nil, tok, time.Now(), 0); err != nil {
		return fmt.Errorf("invalid token parameters: %w", err)
	}

	publicURL := "https://" + cleanDomain
	ep := strings.TrimSpace(*endpoint)
	if ep == "" {
		if ctrlHosts := splitCSV(os.Getenv("MGY_RELAY_CONTROL_HOSTS")); len(ctrlHosts) > 0 {
			ep = "wss://" + ctrlHosts[0] + relay.TunnelUpgradePath
		} else {
			ep = "wss://<your-relay-control-host>" + relay.TunnelUpgradePath
		}
	}

	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"token":      tok,
			"domain":     cleanDomain,
			"public_url": publicURL,
			"short_id":   sid,
			"owner_hash": oh,
			"region":     claims.Region,
			"env": map[string]string{
				"MGY_CUSTOM_RELAY_ENDPOINT":   ep,
				"MGY_CUSTOM_RELAY_TOKEN":      tok,
				"MGY_CUSTOM_RELAY_PUBLIC_URL": publicURL,
			},
		})
	}

	fmt.Fprintf(stdout, "%s\n", tok)
	fmt.Fprintf(stderr, "\n# Add to your gateway ~/.multigravity/.env (BYO-Relay self-hosted mode):\n")
	fmt.Fprintf(stderr, "MGY_CUSTOM_RELAY_ENDPOINT=%s\n", ep)
	fmt.Fprintf(stderr, "MGY_CUSTOM_RELAY_TOKEN=%s\n", tok)
	fmt.Fprintf(stderr, "MGY_CUSTOM_RELAY_PUBLIC_URL=%s\n", publicURL)
	return nil
}

func resolveTLSPathsFromEnv() (string, string) {
	return envOrDefaultAllowEmpty("MGY_RELAY_TLS_CERT", "/etc/mgy-relay/origin.crt"),
		envOrDefaultAllowEmpty("MGY_RELAY_TLS_KEY", "/etc/mgy-relay/origin.key")
}

func defaultHealthcheckURL(listenAddr string, useTLS bool) (string, error) {
	addr := strings.TrimSpace(listenAddr)
	if addr == "" {
		addr = ":443"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	if port == "" {
		return "", fmt.Errorf("listen address %q missing port", addr)
	}
	probeHost := strings.TrimSpace(host)
	switch probeHost {
	case "", "0.0.0.0", "*", "::":
		probeHost = "127.0.0.1"
	}
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/healthz", scheme, net.JoinHostPort(probeHost, port)), nil
}

func runHealthcheckCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	fs.SetOutput(stderr)

	targetURL := fs.String("url", "", "Optional explicit /healthz URL to probe")
	timeout := fs.Duration("timeout", 3*time.Second, "Healthcheck request timeout")
	if err := fs.Parse(args); err != nil {
		return err
	}

	probeURL := strings.TrimSpace(*targetURL)
	autoDerived := false
	if probeURL == "" {
		certPath, keyPath := resolveTLSPathsFromEnv()
		useTLS := certPath != "" && keyPath != ""
		var err error
		probeURL, err = defaultHealthcheckURL(envOrDefault("MGY_RELAY_LISTEN", ":443"), useTLS)
		if err != nil {
			return err
		}
		autoDerived = true
	}

	tr := &http.Transport{
		Proxy: nil,
	}
	if strings.HasPrefix(strings.ToLower(probeURL), "https://") && autoDerived {
		// Local container healthcheck connects to loopback/IP while the server certificate covers public hostnames.
		tr.TLSClientConfig = &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true, //nolint:gosec // loopback self-probe only
		}
	}
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Timeout:   *timeout,
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(probeURL)
	if err != nil {
		return fmt.Errorf("GET %s: %w", probeURL, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s returned HTTP %d: %s", probeURL, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Status != "ok" {
		return fmt.Errorf("GET %s returned unexpected payload: %s", probeURL, strings.TrimSpace(string(body)))
	}
	fmt.Fprintf(stdout, "ok (%s)\n", probeURL)
	return nil
}

func randomHexBytes(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envOrDefaultAllowEmpty(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return fallback
}

func envIntOrDefault(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func envIntAllowDisable(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envFloatAllowDisable(key string, fallback float64) float64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

func envDurationAllowDisable(key string, fallback time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if v == "0" {
			return 0
		}
		if d, err := time.ParseDuration(v); err == nil {
			if d <= 0 {
				return 0
			}
			return d
		}
	}
	return fallback
}

func splitCSV(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(item); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func parseTrustedProxyCIDRs(raw string) ([]*net.IPNet, error) {
	items := splitCSV(raw)
	if len(items) == 0 {
		return nil, nil
	}
	out := make([]*net.IPNet, 0, len(items))
	for _, item := range items {
		if !strings.Contains(item, "/") {
			ip := net.ParseIP(item)
			if ip == nil {
				return nil, fmt.Errorf("invalid IP or CIDR %q", item)
			}
			if ip4 := ip.To4(); ip4 != nil {
				item = ip4.String() + "/32"
			} else {
				item = ip.String() + "/128"
			}
		}
		_, ipNet, err := net.ParseCIDR(item)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q: %w", item, err)
		}
		out = append(out, ipNet)
	}
	return out, nil
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func loadInlineOrFileSecret(inlineEnv, fileEnv string) (string, error) {
	if p := strings.TrimSpace(os.Getenv(fileEnv)); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return "", fmt.Errorf("read %s (%s): %w", fileEnv, p, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return strings.TrimSpace(os.Getenv(inlineEnv)), nil
}

func normalizeHostname(raw string) string {
	h := strings.TrimSpace(strings.ToLower(raw))
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	return strings.TrimSuffix(h, ".")
}

func normalizeHostList(hosts []string) []string {
	out := make([]string, 0, len(hosts))
	seen := make(map[string]struct{}, len(hosts))
	for _, h := range hosts {
		norm := normalizeHostname(h)
		if norm == "" {
			continue
		}
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}

func newHostDispatchHandler(relayHandler, pushHandler http.Handler, pushHosts []string) http.Handler {
	hostSet := make(map[string]struct{}, len(pushHosts))
	for _, h := range normalizeHostList(pushHosts) {
		hostSet[h] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if pushHandler != nil {
			if _, ok := hostSet[normalizeHostname(r.Host)]; ok {
				rc := http.NewResponseController(w)
				now := time.Now()
				hasBody := r.Body != nil && r.Body != http.NoBody
				if hasBody {
					_ = rc.SetReadDeadline(now.Add(15 * time.Second))
				}
				_ = rc.SetWriteDeadline(now.Add(15 * time.Second))
				defer func() {
					// Keep a short bounded drain deadline when a request carries a body so
					// net/http finishRequest() draining up to 256 KiB cannot pin a goroutine forever.
					if hasBody {
						_ = rc.SetReadDeadline(time.Now().Add(5 * time.Second))
					} else {
						_ = rc.SetReadDeadline(time.Time{})
					}
					_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
				}()
				pushHandler.ServeHTTP(w, r)
				return
			}
		}
		relayHandler.ServeHTTP(w, r)
	})
}

func buildServerTLSConfig(defaultCertPath, defaultKeyPath, pushCertPath, pushKeyPath string, pushHosts []string) (*tls.Config, bool, error) {
	if defaultCertPath == "" && defaultKeyPath == "" {
		if pushCertPath != "" || pushKeyPath != "" {
			return nil, false, fmt.Errorf("default TLS cert/key must be set when MGY_PUSH_TLS_CERT/KEY is configured")
		}
		return &tls.Config{MinVersion: tls.VersionTLS12}, false, nil
	}
	if defaultCertPath == "" || defaultKeyPath == "" {
		return nil, false, fmt.Errorf("both MGY_RELAY_TLS_CERT and MGY_RELAY_TLS_KEY must be set together")
	}
	defaultCert, err := tls.LoadX509KeyPair(defaultCertPath, defaultKeyPath)
	if err != nil {
		return nil, false, fmt.Errorf("load default TLS keypair: %w", err)
	}

	var pushCert *tls.Certificate
	if pushCertPath != "" || pushKeyPath != "" {
		if pushCertPath == "" || pushKeyPath == "" {
			return nil, false, fmt.Errorf("both MGY_PUSH_TLS_CERT and MGY_PUSH_TLS_KEY must be set together")
		}
		loaded, err := tls.LoadX509KeyPair(pushCertPath, pushKeyPath)
		if err != nil {
			return nil, false, fmt.Errorf("load push TLS keypair: %w", err)
		}
		pushCert = &loaded
	}

	return buildSNITLSConfig(&defaultCert, pushCert, pushHosts), true, nil
}

func buildSNITLSConfig(defaultCert, pushCert *tls.Certificate, pushHosts []string) *tls.Config {
	hostSet := make(map[string]struct{}, len(pushHosts))
	for _, h := range normalizeHostList(pushHosts) {
		hostSet[h] = struct{}{}
	}
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}
	if defaultCert != nil {
		cfg.Certificates = []tls.Certificate{*defaultCert}
	}
	cfg.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		if pushCert != nil && hello != nil {
			if _, ok := hostSet[normalizeHostname(hello.ServerName)]; ok {
				return pushCert, nil
			}
		}
		return defaultCert, nil
	}
	return cfg
}
