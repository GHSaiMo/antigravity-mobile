package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/tunnel"
)

type gatewayAccessURLs struct {
	Port           int
	Online         bool
	LiveVersion    string
	PortalURL      string // Permanent official E2EE portal URL (https://<8hex>.multigravity.app)
	PublicURL      string // Non-portal public HTTPS URL (BYO-Relay / legacy CF tunnel / manual CF domain)
	PublicIsBYO    bool
	CustomHTTPSURL string // Custom DDNS / native HTTPS URL
	LANURL         string // LAN HTTP URL (http://<lan-ip>:<port>)
	LocalURL       string // Loopback URL (http://127.0.0.1:<port>)
	TunnelEnabled  bool
}

type liveGatewayProbeResult struct {
	Online   bool
	Version  string
	CloudURL string
	LANURL   string
}

type gatewayURLResolveDeps struct {
	Port           int
	CFConfig       config.CloudflareConfig
	CustomRelayCfg config.CustomRelayConfig
	DDNSHost       string
	TLSCert        string
	TLSKey         string
	TLSPort        int
	DetectLANIPv4  func() string
	LoadCachedCF   func() *tunnel.CFTunnelResult
	ProbeLive      func(port int) liveGatewayProbeResult
}

func sanitizeHTTPURLHeader(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, "\r\n\x00") {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil || u == nil || strings.TrimSpace(u.Host) == "" {
		return ""
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return s
}

func probeLiveGatewayHeaders(port int) liveGatewayProbeResult {
	if port <= 0 {
		port = defaultPort()
	}

	u := fmt.Sprintf("http://%s:%d/api/v1/version", localControlHost(), port)
	client := &http.Client{
		Timeout:   1500 * time.Millisecond,
		Transport: localtls.NewLoopbackTransport(),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// Step 1: Credential-free identity check so admin_token is NEVER disclosed to an unrelated
	// local listener or redirected cross-origin, and read-only CLI probes never mutate disk.
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return liveGatewayProbeResult{}
	}
	resp, err := client.Do(req)
	if err != nil {
		return liveGatewayProbeResult{}
	}
	var payload struct {
		Version   string `json:"version"`
		AppName   string `json:"app_name"`
		GatewayID string `json:"gateway_id"`
	}
	if resp.StatusCode == http.StatusOK {
		_ = json.NewDecoder(io.LimitReader(resp.Body, 16*1024)).Decode(&payload)
	}
	cloudURL := sanitizeHTTPURLHeader(resp.Header.Get("X-Antigravity-Cloud-URL"))
	lanURL := sanitizeHTTPURLHeader(resp.Header.Get("X-Antigravity-Lan-URL"))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.EqualFold(strings.TrimSpace(payload.AppName), "Multigravity") {
		return liveGatewayProbeResult{}
	}
	expectedGWID := readLocalGatewayIDReadOnly(config.GetDataDir())
	payloadGWID := strings.TrimSpace(payload.GatewayID)
	if expectedGWID != "" && payloadGWID != "" && !strings.EqualFold(expectedGWID, payloadGWID) {
		return liveGatewayProbeResult{}
	}

	// Step 2: Only after verifying this listener is our Multigravity gateway (and matching our
	// local gateway_id when one exists on disk), optionally re-query with the existing read-only
	// admin_token if URL headers were withheld for unauthenticated probes.
	gwIdentityVerified := expectedGWID == "" || strings.EqualFold(expectedGWID, payloadGWID)
	if cloudURL == "" && lanURL == "" && gwIdentityVerified {
		if adminToken := readLocalAdminTokenReadOnly(); adminToken != "" {
			if authReq, rErr := http.NewRequest(http.MethodGet, u, nil); rErr == nil {
				authReq.Header.Set("Authorization", "Bearer "+adminToken)
				if authResp, aErr := client.Do(authReq); aErr == nil {
					if authResp.StatusCode == http.StatusOK {
						cloudURL = sanitizeHTTPURLHeader(authResp.Header.Get("X-Antigravity-Cloud-URL"))
						lanURL = sanitizeHTTPURLHeader(authResp.Header.Get("X-Antigravity-Lan-URL"))
					}
					_, _ = io.Copy(io.Discard, io.LimitReader(authResp.Body, 16*1024))
					_ = authResp.Body.Close()
				}
			}
		}
	}

	return liveGatewayProbeResult{
		Online:   true,
		Version:  strings.TrimSpace(payload.Version),
		CloudURL: cloudURL,
		LANURL:   lanURL,
	}
}

func resolveCurrentGatewayAccessURLs(port int) gatewayAccessURLs {
	if port <= 0 {
		port = defaultPort()
	}
	tlsPort := 58943
	if v := strings.TrimSpace(os.Getenv("MGY_TLS_PORT")); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p <= 65535 {
			tlsPort = p
		}
	}
	return resolveGatewayAccessURLs(gatewayURLResolveDeps{
		Port:           port,
		CFConfig:       config.GetCloudflareConfig(),
		CustomRelayCfg: config.GetCustomRelayConfig(),
		DDNSHost:       strings.TrimSpace(os.Getenv("DDNS_HOST")),
		TLSCert:        strings.TrimSpace(os.Getenv("MGY_TLS_CERT")),
		TLSKey:         strings.TrimSpace(os.Getenv("MGY_TLS_KEY")),
		TLSPort:        tlsPort,
		DetectLANIPv4: func() string {
			return strings.TrimSpace(auth.DetectNetworkAddresses().LANIPv4)
		},
		LoadCachedCF: tunnel.LoadCachedTunnelResult,
		ProbeLive:    probeLiveGatewayHeaders,
	})
}

func normalizeDisplayBaseURL(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimRight(s, "/")
	return s
}

func resolveGatewayAccessURLs(deps gatewayURLResolveDeps) gatewayAccessURLs {
	port := deps.Port
	if port <= 0 {
		port = 58900
	}
	info := gatewayAccessURLs{
		Port:          port,
		LocalURL:      fmt.Sprintf("http://127.0.0.1:%d", port),
		TunnelEnabled: deps.CFConfig.Enabled || deps.CustomRelayCfg.Enabled(),
	}

	var live liveGatewayProbeResult
	if deps.ProbeLive != nil {
		live = deps.ProbeLive(port)
		info.Online = live.Online
		info.LiveVersion = live.Version
	}

	if liveLAN := normalizeDisplayBaseURL(live.LANURL); liveLAN != "" {
		info.LANURL = liveLAN
	} else if deps.DetectLANIPv4 != nil {
		if lanIP := strings.TrimSpace(deps.DetectLANIPv4()); lanIP != "" && lanIP != "127.0.0.1" && !strings.Contains(lanIP, ":") {
			info.LANURL = fmt.Sprintf("http://%s:%d", lanIP, port)
		}
	}

	nativeTLSPort := 0
	if strings.TrimSpace(deps.TLSCert) != "" && strings.TrimSpace(deps.TLSKey) != "" {
		if deps.TLSPort > 0 && deps.TLSPort <= 65535 {
			nativeTLSPort = deps.TLSPort
		} else {
			nativeTLSPort = 58943
		}
	}

	if deps.DDNSHost != "" {
		if _, _, dSSL, resolvedURL, ok := auth.ResolveCustomDomainEndpoint(deps.DDNSHost, port, false, nativeTLSPort); ok && dSSL && resolvedURL != "" {
			info.CustomHTTPSURL = normalizeDisplayBaseURL(resolvedURL)
		} else if nativeTLSPort > 0 {
			cleanHost := strings.Trim(strings.TrimSpace(deps.DDNSHost), "[]")
			if nativeTLSPort == 443 {
				if strings.Contains(cleanHost, ":") {
					info.CustomHTTPSURL = fmt.Sprintf("https://[%s]", cleanHost)
				} else {
					info.CustomHTTPSURL = "https://" + cleanHost
				}
			} else {
				info.CustomHTTPSURL = "https://" + net.JoinHostPort(cleanHost, strconv.Itoa(nativeTLSPort))
			}
		}
	}

	applyCloudCandidate := func(rawCloud string, isBYO bool) {
		rawCloud = normalizeDisplayBaseURL(rawCloud)
		if rawCloud == "" {
			return
		}
		if !isBYO {
			if portal := tunnel.OfficialRelayPortalURL(deps.CFConfig.WorkerURL, rawCloud); portal != "" {
				info.PortalURL = portal
				return
			}
		}
		if info.PublicURL == "" && !strings.EqualFold(rawCloud, info.CustomHTTPSURL) {
			info.PublicURL = rawCloud
			info.PublicIsBYO = isBYO
		}
	}

	if deps.CustomRelayCfg.Enabled() {
		if res, err := resolveCustomRelayResult(deps.CustomRelayCfg); err == nil && res != nil && strings.TrimSpace(res.URL) != "" {
			applyCloudCandidate(res.URL, true)
		}
	} else if live.CloudURL != "" {
		applyCloudCandidate(live.CloudURL, false)
	}

	if info.PortalURL == "" && info.PublicURL == "" && deps.CFConfig.Enabled && !deps.CustomRelayCfg.Enabled() {
		if strings.TrimSpace(deps.CFConfig.Token) != "" {
			customCFInput := strings.TrimSpace(deps.CFConfig.Domain)
			if customCFInput == "" {
				customCFInput = strings.TrimSpace(deps.DDNSHost)
			}
			if customCFInput != "" {
				if _, _, dSSL, dURL, ok := auth.ResolveCustomDomainEndpoint(customCFInput, 443, true, 0); ok && dSSL && dURL != "" {
					applyCloudCandidate(dURL, false)
				}
			}
		} else if deps.LoadCachedCF != nil {
			if cached := deps.LoadCachedCF(); cached != nil {
				candidate := strings.TrimSpace(cached.URL)
				if candidate == "" && strings.TrimSpace(cached.Subdomain) != "" {
					candidate = "https://" + strings.TrimSpace(cached.Subdomain)
				}
				applyCloudCandidate(candidate, false)
			}
		}
	}

	return info
}

// PrimaryShareURL returns the best fixed URL for sharing or opening from another device
// (permanent official portal > custom HTTPS/DDNS > BYO-Relay/legacy public > LAN > local).
func (u gatewayAccessURLs) PrimaryShareURL() string {
	switch {
	case u.PortalURL != "":
		return u.PortalURL
	case u.PublicURL != "":
		return u.PublicURL
	case u.CustomHTTPSURL != "":
		return u.CustomHTTPSURL
	case u.LANURL != "":
		return u.LANURL
	default:
		return u.LocalURL
	}
}

// PrimaryPublicURL returns the fixed remote/public web URL if any is available (empty for LAN-only setups).
func (u gatewayAccessURLs) PrimaryPublicURL() (urlStr string, isPermanentPortal bool) {
	if u.PortalURL != "" {
		return u.PortalURL, true
	}
	if u.PublicURL != "" {
		return u.PublicURL, false
	}
	if u.CustomHTTPSURL != "" {
		return u.CustomHTTPSURL, false
	}
	return "", false
}

func appendViewPath(baseURL string, pwa, desktop bool) string {
	clean := normalizeDisplayBaseURL(baseURL)
	if clean == "" {
		return ""
	}
	if pwa {
		return clean + "/pwa"
	}
	if desktop {
		return clean + "/desktop"
	}
	return clean
}

type urlCommandOptions struct {
	Info        gatewayAccessURLs
	Plain       bool
	CopyClip    bool
	OpenBrowser bool
	PWA         bool
	Desktop     bool
	CopyFn      func(string) error
	OpenFn      func(string) error
}

func renderURLCommand(out io.Writer, errOut io.Writer, opts urlCommandOptions) {
	info := opts.Info
	primaryURL := appendViewPath(info.PrimaryShareURL(), opts.PWA, opts.Desktop)
	openTarget := appendViewPath(info.LocalURL, opts.PWA, opts.Desktop)
	if !info.Online && primaryURL != "" {
		openTarget = primaryURL
	}

	if opts.Plain {
		fmt.Fprintln(out, primaryURL)
	} else {
		fmt.Fprintln(out)
		fmt.Fprintln(out, i18n.Cat("gateway.url_cli.multigravity_mgy_web_access_urls"))
		fmt.Fprintln(out, "  --------------------------------------------------")

		if info.PortalURL != "" {
			fmt.Fprint(out, i18n.CatKV("gateway.url_cli.public_web_p1_fixed_url_for_pc_deskt", "p1", appendViewPath(info.PortalURL, opts.PWA, opts.Desktop)))
		} else if info.PublicURL != "" {
			if info.PublicIsBYO {
				fmt.Fprint(out, i18n.CatKV("gateway.url_cli.byo_relay_p1_self_hosted_e2ee_public", "p1", appendViewPath(info.PublicURL, opts.PWA, opts.Desktop)))
			} else {
				fmt.Fprint(out, i18n.CatKV("gateway.url_cli.public_url_p1", "p1", appendViewPath(info.PublicURL, opts.PWA, opts.Desktop)))
			}
		} else if info.TunnelEnabled {
			fmt.Fprint(out, i18n.Cat("gateway.url_cli.public_web_not_assigned_yet_start_ga"))
		}

		if info.CustomHTTPSURL != "" {
			fmt.Fprint(out, i18n.CatKV("gateway.url_cli.custom_https_p1", "p1", appendViewPath(info.CustomHTTPSURL, opts.PWA, opts.Desktop)))
		}

		if info.LANURL != "" {
			fmt.Fprint(out, i18n.CatKV("gateway.url_cli.lan_p1", "p1", appendViewPath(info.LANURL, opts.PWA, opts.Desktop)))
		}

		fmt.Fprint(out, i18n.CatKV("gateway.url_cli.local_p1_no_pairing_needed", "p1", appendViewPath(info.LocalURL, opts.PWA, opts.Desktop)))

		if info.Online {
			verSuffix := ""
			if info.LiveVersion != "" {
				verSuffix = " (v" + strings.TrimPrefix(info.LiveVersion, "v") + ")"
			}
			fmt.Fprint(out, i18n.CatKV("gateway.url_cli.gateway_online_p1", "p1", verSuffix))
		} else {
			fmt.Fprint(out, i18n.Cat("gateway.url_cli.gateway_not_running_start_with_mgy_o"))
		}

		fmt.Fprintln(out, "  --------------------------------------------------")
		fmt.Fprintln(out, i18n.Cat("gateway.url_cli.one_url_adapts_automatically_pc_brow"))
		fmt.Fprintln(out, i18n.Cat("gateway.url_cli.quick_tips_mgy_url_c_copy_url_mgy_ur"))
		fmt.Fprintln(out)
	}

	statusOut := out
	if opts.Plain {
		statusOut = errOut
	}

	if opts.CopyClip && primaryURL != "" {
		copyFn := opts.CopyFn
		if copyFn == nil {
			copyFn = copyTextToClipboard
		}
		if err := copyFn(primaryURL); err != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("gateway.pair_cli.could_not_copy_to_clipboard_p1", "p1", err))
		} else {
			i18n.CLIPrint(statusOut, i18n.CatKV("gateway.url_cli.copied_url_to_clipboard_p1", "p1", primaryURL))
		}
	}

	if opts.OpenBrowser && openTarget != "" {
		openFn := opts.OpenFn
		if openFn == nil {
			openFn = openLocalFileInBrowser
		}
		var err error
		if sanitizeHTTPURLHeader(openTarget) == "" {
			err = fmt.Errorf("refusing to open non-HTTP(S) URL")
		} else {
			err = openFn(openTarget)
		}
		if err != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("gateway.url_cli.could_not_open_browser_automatically", "p1", openTarget, "p2", err))
		} else {
			i18n.CLIPrint(statusOut, i18n.CatKV("gateway.url_cli.opened_in_default_browser_p1", "p1", openTarget))
		}
	}
}

func runURLCmd(args []string) {
	fs := flag.NewFlagSet("url", flag.ExitOnError)
	port := defaultPort()
	portFlag := fs.Int("port", port, i18n.Cat("gateway.devices_cli.gateway_port"))
	copyFlag := fs.Bool("copy", false, i18n.Cat("gateway.url_cli.copy_the_primary_web_url_to_the_syst"))
	copyShortFlag := fs.Bool("c", false, i18n.Cat("gateway.pair_cli.shorthand_for_copy"))
	openFlag := fs.Bool("open", false, i18n.Cat("gateway.url_cli.open_the_web_workbench_in_the_local"))
	plainFlag := fs.Bool("plain", false, i18n.Cat("gateway.url_cli.print_only_the_single_line_primary_w"))
	pwaFlag := fs.Bool("pwa", false, i18n.Cat("gateway.url_cli.append_pwa_path_mobile_pwa_view"))
	desktopFlag := fs.Bool("desktop", false, i18n.Cat("gateway.url_cli.append_desktop_path_desktop_workbenc"))
	_ = fs.Parse(args)

	info := resolveCurrentGatewayAccessURLs(*portFlag)
	renderURLCommand(os.Stdout, os.Stderr, urlCommandOptions{
		Info:        info,
		Plain:       *plainFlag,
		CopyClip:    *copyFlag || *copyShortFlag,
		OpenBrowser: *openFlag,
		PWA:         *pwaFlag,
		Desktop:     *desktopFlag,
	})
}
