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
		fmt.Fprintln(out, i18n.T20(
			"  Multigravity (mgy) 网页访问地址",
			"  Multigravity (mgy) 網頁存取位址",
			"  Multigravity (mgy) Web Access URLs",
			"  Multigravity (mgy) Web アクセス URL",
			"  Multigravity (mgy) Web Erişim Adresleri",
			"  Multigravity (mgy) Địa chỉ truy cập Web",
			"  Multigravity (mgy) 웹 접속 주소",
			"  Multigravity (mgy) URLs de acesso Web",
			"  Multigravity (mgy) Веб-адреса доступа",
			"  Multigravity (mgy) URLs de acceso web",
			"  Multigravity (mgy) Web-Zugriffs-URLs",
			"  Multigravity (mgy) URL d'accès Web",
			"  Multigravity (mgy) URL Akses Web",
			"  Multigravity (mgy) ลิงก์เข้าใช้งานผ่านเว็บ",
			"  URL di accesso Web Multigravity (mgy)",
			"  Adresy dostępu Web Multigravity (mgy)",
			"  روابط الوصول عبر الويب لـ Multigravity (mgy)",
			"  Вебадреси доступу Multigravity (mgy)",
			"  כתובות גישת אינטרנט של Multigravity (mgy)",
			"  URL Akses Web Multigravity (mgy)",
		))
		fmt.Fprintln(out, "  --------------------------------------------------")

		if info.PortalURL != "" {
			fmt.Fprint(out, i18n.Sprintf20(
				"  ➜  专属公网:   %s (PC 桌面 / 手机 PWA 固定入口，切节点免重配)\n",
				"  ➜  專屬公網:   %s (PC 桌面 / 手機 PWA 固定入口，切節點免重配)\n",
				"  ➜  Public Web:   %s (Fixed URL for PC Desktop & Mobile PWA, survives node switches)\n",
				"  ➜  専用 Web:     %s (PC デスクトップ / スマホ PWA 固定 URL・ノード切替時も再ペアリング不要)\n",
				"  ➜  Genel Web:    %s (PC Masaüstü ve Mobil PWA için kalıcı URL, düğüm değişiminde korunur)\n",
				"  ➜  Web công khai: %s (URL cố định cho PC Desktop & Mobile PWA, giữ nguyên khi đổi node)\n",
				"  ➜  전용 웹:      %s (PC 데스크톱 / 모바일 PWA 고정 주소, 노드 전환 시 재페어링 불필요)\n",
				"  ➜  Web pública:  %s (URL fixa para PC Desktop e Mobile PWA, mantém ao trocar de nó)\n",
				"  ➜  Веб-доступ:   %s (постоянный URL для ПК и PWA, сохраняется при смене узла)\n",
				"  ➜  Web pública:  %s (URL fija para PC Desktop y PWA móvil, persiste al cambiar de nodo)\n",
				"  ➜  Web-URL:      %s (Feste URL für Desktop & Mobile-PWA, bleibt bei Knotenwechsel erhalten)\n",
				"  ➜  Web public :  %s (URL fixe pour bureau PC et PWA mobile, persiste aux changements de nœud)\n",
				"  ➜  Web Publik:   %s (URL tetap untuk Desktop PC & PWA Seluler, tetap aktif saat ganti node)\n",
				"  ➜  เว็บสาธารณะ:  %s (ลิงก์ถาวรสำหรับ PC เดสก์ท็อปและ PWA มือถือ ไม่ต้องจับคู่ใหม่เมื่อสลับโหนด)\n",
				"  ➜  Web pubblico: %s (URL fisso per PC Desktop e PWA mobile, persiste al cambio nodo)\n",
				"  ➜  Publiczny Web: %s (stały URL dla komputera i PWA mobilnej, działa mimo zmiany węzła)\n",
				"  ➜  الويب العام:  %s (رابط ثابت لسطح المكتب وPWA للجوال، يستمر عبر تبديل العقد)\n",
				"  ➜  Публічний веб: %s (постійний URL для ПК і мобільної PWA, зберігається при зміні вузла)\n",
				"  ➜  אינטרנט ציבורי: %s (כתובת קבועה לשולחן עבודה ול-PWA בנייד, נשמרת בהחלפת צומת)\n",
				"  ➜  Web Awam:     %s (URL tetap untuk Desktop PC & PWA Mudah Alih, kekal apabila bertukar nod)\n",
				appendViewPath(info.PortalURL, opts.PWA, opts.Desktop),
			))
		} else if info.PublicURL != "" {
			if info.PublicIsBYO {
				fmt.Fprint(out, i18n.Sprintf20(
					"  ➜  自建中继:   %s (BYO-Relay E2EE 固定公网入口)\n",
					"  ➜  自建中繼:   %s (BYO-Relay E2EE 固定公網入口)\n",
					"  ➜  BYO-Relay:    %s (Self-hosted E2EE public URL)\n",
					"  ➜  自前リレー:   %s (BYO-Relay E2EE 公開 URL)\n",
					"  ➜  BYO-Relay:    %s (Kendi barındırdığınız E2EE genel URL)\n",
					"  ➜  BYO-Relay:    %s (URL công khai E2EE tự lưu trữ)\n",
					"  ➜  자체 릴레이:  %s (자체 호스팅 E2EE 공개 URL)\n",
					"  ➜  BYO-Relay:    %s (URL pública E2EE auto-hospedada)\n",
					"  ➜  BYO-Relay:    %s (собственный публичный E2EE URL)\n",
					"  ➜  BYO-Relay:    %s (URL pública E2EE autohospedada)\n",
					"  ➜  BYO-Relay:    %s (Eigenes E2EE-Relay)\n",
					"  ➜  BYO-Relay :   %s (URL publique E2EE auto-hébergée)\n",
					"  ➜  BYO-Relay:    %s (URL publik E2EE mandiri)\n",
					"  ➜  BYO-Relay:    %s (URL สาธารณะ E2EE แบบโฮสต์เอง)\n",
					"  ➜  BYO-Relay:    %s (URL pubblico E2EE self-hosted)\n",
					"  ➜  BYO-Relay:    %s (własny publiczny URL E2EE)\n",
					"  ➜  BYO-Relay:    %s (رابط عام مستضاف ذاتياً بتشفير E2EE)\n",
					"  ➜  BYO-Relay:    %s (власний публічний E2EE URL)\n",
					"  ➜  BYO-Relay:    %s (כתובת ציבורית מוצפנת E2EE באירוח עצמי)\n",
					"  ➜  BYO-Relay:    %s (URL awam E2EE hos sendiri)\n",
					appendViewPath(info.PublicURL, opts.PWA, opts.Desktop),
				))
			} else {
				fmt.Fprint(out, i18n.Sprintf20(
					"  ➜  公网地址:   %s\n",
					"  ➜  公網位址:   %s\n",
					"  ➜  Public URL:   %s\n",
					"  ➜  公開 URL:     %s\n",
					"  ➜  Genel URL:    %s\n",
					"  ➜  URL công khai: %s\n",
					"  ➜  공개 URL:     %s\n",
					"  ➜  URL pública:  %s\n",
					"  ➜  Публичный URL: %s\n",
					"  ➜  URL pública:  %s\n",
					"  ➜  Öffentliche URL: %s\n",
					"  ➜  URL publique : %s\n",
					"  ➜  URL Publik:   %s\n",
					"  ➜  URL สาธารณะ:  %s\n",
					"  ➜  URL pubblico: %s\n",
					"  ➜  Publiczny URL: %s\n",
					"  ➜  الرابط العام: %s\n",
					"  ➜  Публічний URL: %s\n",
					"  ➜  כתובת ציבורית: %s\n",
					"  ➜  URL Awam:     %s\n",
					appendViewPath(info.PublicURL, opts.PWA, opts.Desktop),
				))
			}
		} else if info.TunnelEnabled {
			fmt.Fprint(out, i18n.T20(
				"  ➜  专属公网:   (尚未分配，请先启动网关 mgy 或 mgy service start)\n",
				"  ➜  專屬公網:   (尚未分配，請先啟動閘道 mgy 或 mgy service start)\n",
				"  ➜  Public Web:   (Not assigned yet — start gateway via `mgy` or `mgy service start`)\n",
				"  ➜  専用 Web:     (未割り当て — `mgy` または `mgy service start` で起動してください)\n",
				"  ➜  Genel Web:    (Henüz atanmadı — `mgy` veya `mgy service start` ile başlatın)\n",
				"  ➜  Web công khai: (Chưa cấp phát — khởi động bằng `mgy` hoặc `mgy service start`)\n",
				"  ➜  전용 웹:      (아직 할당되지 않음 — `mgy` 또는 `mgy service start`로 시작하세요)\n",
				"  ➜  Web pública:  (Ainda não atribuída — inicie via `mgy` ou `mgy service start`)\n",
				"  ➜  Веб-доступ:   (Ещё не назначен — запустите `mgy` или `mgy service start`)\n",
				"  ➜  Web pública:  (Aún no asignada — inicia con `mgy` o `mgy service start`)\n",
				"  ➜  Web-URL:      (Noch nicht zugewiesen — starte mit `mgy` oder `mgy service start`)\n",
				"  ➜  Web public :  (Non attribuée — démarrez via `mgy` ou `mgy service start`)\n",
				"  ➜  Web Publik:   (Belum dialokasikan — jalankan `mgy` atau `mgy service start`)\n",
				"  ➜  เว็บสาธารณะ:  (ยังไม่ได้รับการจัดสรร — เริ่มด้วย `mgy` หรือ `mgy service start`)\n",
				"  ➜  Web pubblico: (Non ancora assegnato — avvia il gateway con `mgy` o `mgy service start`)\n",
				"  ➜  Publiczny Web: (Jeszcze nieprzypisany — uruchom bramę przez `mgy` lub `mgy service start`)\n",
				"  ➜  الويب العام:  (لم يُعيّن بعد — شغّل البوابة عبر `mgy` أو `mgy service start`)\n",
				"  ➜  Публічний веб: (ще не призначено — запустіть шлюз через `mgy` або `mgy service start`)\n",
				"  ➜  אינטרנט ציבורי: (טרם הוקצה — הפעל את השער באמצעות `mgy` או `mgy service start`)\n",
				"  ➜  Web Awam:     (Belum diperuntukkan — mulakan get laluan dengan `mgy` atau `mgy service start`)\n",
			))
		}

		if info.CustomHTTPSURL != "" {
			fmt.Fprint(out, i18n.Sprintf20(
				"  ➜  自定义 HTTPS: %s\n",
				"  ➜  自訂 HTTPS: %s\n",
				"  ➜  Custom HTTPS: %s\n",
				"  ➜  カスタム HTTPS: %s\n",
				"  ➜  Özel HTTPS:   %s\n",
				"  ➜  HTTPS tùy chỉnh: %s\n",
				"  ➜  사용자 HTTPS: %s\n",
				"  ➜  HTTPS próprio: %s\n",
				"  ➜  Свой HTTPS:   %s\n",
				"  ➜  HTTPS propio: %s\n",
				"  ➜  Eigenes HTTPS: %s\n",
				"  ➜  HTTPS perso : %s\n",
				"  ➜  HTTPS Kustom: %s\n",
				"  ➜  HTTPS กำหนดเอง: %s\n",
				"  ➜  HTTPS personalizzato: %s\n",
				"  ➜  Własny HTTPS: %s\n",
				"  ➜  HTTPS مخصص:   %s\n",
				"  ➜  Власний HTTPS: %s\n",
				"  ➜  HTTPS מותאם אישית: %s\n",
				"  ➜  HTTPS Tersuai: %s\n",
				appendViewPath(info.CustomHTTPSURL, opts.PWA, opts.Desktop),
			))
		}

		if info.LANURL != "" {
			fmt.Fprint(out, i18n.Sprintf20(
				"  ➜  局域网络:   %s\n",
				"  ➜  區域網路:   %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  Yerel Ağ:     %s\n",
				"  ➜  Mạng LAN:     %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN :         %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				"  ➜  LAN:          %s\n",
				appendViewPath(info.LANURL, opts.PWA, opts.Desktop),
			))
		}

		fmt.Fprint(out, i18n.Sprintf20(
			"  ➜  本地访问:   %s (免配对)\n",
			"  ➜  本機存取:   %s (免配對)\n",
			"  ➜  Local:        %s (No pairing needed)\n",
			"  ➜  ローカル:     %s (ペアリング不要)\n",
			"  ➜  Yerel:        %s (Eşleştirme gerekmez)\n",
			"  ➜  Cục bộ:       %s (Không cần ghép nối)\n",
			"  ➜  로컬:         %s (페어링 불필요)\n",
			"  ➜  Local:        %s (Sem pareamento)\n",
			"  ➜  Локально:     %s (без сопряжения)\n",
			"  ➜  Local:        %s (Sin vinculación)\n",
			"  ➜  Lokal:        %s (Ohne Kopplung)\n",
			"  ➜  Local :       %s (Sans appairage)\n",
			"  ➜  Lokal:        %s (Tanpa pemasangan)\n",
			"  ➜  ในเครื่อง:     %s (ไม่ต้องจับคู่)\n",
			"  ➜  Locale:       %s (Nessuna associazione richiesta)\n",
			"  ➜  Lokalnie:     %s (Bez parowania)\n",
			"  ➜  محلي:         %s (لا يتطلب إقراناً)\n",
			"  ➜  Локально:     %s (без сполучення)\n",
			"  ➜  מקומי:        %s (ללא צורך בצימוד)\n",
			"  ➜  Tempatan:     %s (Tiada pemadanan diperlukan)\n",
			appendViewPath(info.LocalURL, opts.PWA, opts.Desktop),
		))

		if info.Online {
			verSuffix := ""
			if info.LiveVersion != "" {
				verSuffix = " (v" + strings.TrimPrefix(info.LiveVersion, "v") + ")"
			}
			fmt.Fprint(out, i18n.Sprintf20(
				"  ➜  网关状态:   🟢 在线%s\n",
				"  ➜  閘道狀態:   🟢 線上%s\n",
				"  ➜  Gateway:      🟢 Online%s\n",
				"  ➜  ゲートウェイ: 🟢 オンライン%s\n",
				"  ➜  Gateway:      🟢 Çevrimiçi%s\n",
				"  ➜  Gateway:      🟢 Trực tuyến%s\n",
				"  ➜  게이트웨이:   🟢 온라인%s\n",
				"  ➜  Gateway:      🟢 Online%s\n",
				"  ➜  Шлюз:         🟢 В сети%s\n",
				"  ➜  Gateway:      🟢 En línea%s\n",
				"  ➜  Gateway:      🟢 Online%s\n",
				"  ➜  Passerelle :  🟢 En ligne%s\n",
				"  ➜  Gateway:      🟢 Online%s\n",
				"  ➜  เกตเวย์:       🟢 ออนไลน์%s\n",
				"  ➜  Gateway:      🟢 Online%s\n",
				"  ➜  Brama:        🟢 Online%s\n",
				"  ➜  البوابة:      🟢 متصل%s\n",
				"  ➜  Шлюз:         🟢 У мережі%s\n",
				"  ➜  שער:          🟢 מקוון%s\n",
				"  ➜  Get laluan:   🟢 Dalam talian%s\n",
				verSuffix,
			))
		} else {
			fmt.Fprint(out, i18n.T20(
				"  ➜  网关状态:   ⚪ 未运行 (执行 mgy 或 mgy service start 启动)\n",
				"  ➜  閘道狀態:   ⚪ 未執行 (執行 mgy 或 mgy service start 啟動)\n",
				"  ➜  Gateway:      ⚪ Not running (start with `mgy` or `mgy service start`)\n",
				"  ➜  ゲートウェイ: ⚪ 未起動 (`mgy` または `mgy service start` で起動)\n",
				"  ➜  Gateway:      ⚪ Çalışmıyor (`mgy` veya `mgy service start` ile başlatın)\n",
				"  ➜  Gateway:      ⚪ Chưa chạy (khởi động bằng `mgy` hoặc `mgy service start`)\n",
				"  ➜  게이트웨이:   ⚪ 실행 안 됨 (`mgy` 또는 `mgy service start`로 시작)\n",
				"  ➜  Gateway:      ⚪ Parado (inicie com `mgy` ou `mgy service start`)\n",
				"  ➜  Шлюз:         ⚪ Не запущен (запустите `mgy` или `mgy service start`)\n",
				"  ➜  Gateway:      ⚪ Detenido (inicia con `mgy` o `mgy service start`)\n",
				"  ➜  Gateway:      ⚪ Nicht aktiv (starte mit `mgy` oder `mgy service start`)\n",
				"  ➜  Passerelle :  ⚪ Arrêtée (démarrez avec `mgy` ou `mgy service start`)\n",
				"  ➜  Gateway:      ⚪ Tidak berjalan (mulai dengan `mgy` atau `mgy service start`)\n",
				"  ➜  เกตเวย์:       ⚪ ไม่ได้ทำงาน (เริ่มด้วย `mgy` หรือ `mgy service start`)\n",
				"  ➜  Gateway:      ⚪ Non attivo (avvia con `mgy` o `mgy service start`)\n",
				"  ➜  Brama:        ⚪ Nie działa (uruchom przez `mgy` lub `mgy service start`)\n",
				"  ➜  البوابة:      ⚪ غير قيد التشغيل (شغّلها عبر `mgy` أو `mgy service start`)\n",
				"  ➜  Шлюз:         ⚪ Не запущено (запустіть через `mgy` або `mgy service start`)\n",
				"  ➜  שער:          ⚪ לא פועל (הפעל באמצעות `mgy` או `mgy service start`)\n",
				"  ➜  Get laluan:   ⚪ Tidak berjalan (mulakan dengan `mgy` atau `mgy service start`)\n",
			))
		}

		fmt.Fprintln(out, "  --------------------------------------------------")
		fmt.Fprintln(out, i18n.T20(
			"  💡 同一个地址自动适配端型: PC 浏览器进入桌面工作台 (/desktop)，手机/平板浏览器进入 PWA (/pwa)。",
			"  💡 同一個網址自動適配裝置: PC 瀏覽器進入桌面工作台 (/desktop)，手機/平板瀏覽器進入 PWA (/pwa)。",
			"  💡 One URL adapts automatically: PC browsers open Desktop Workbench (/desktop); phones/tablets open PWA (/pwa).",
			"  💡 同一 URL で自動判別: PC ブラウザはデスクトップ (/desktop)、スマホ/タブレットは PWA (/pwa) を開きます。",
			"  💡 Tek URL otomatik uyum sağlar: PC tarayıcıları Masaüstü (/desktop), telefon/tabletler PWA (/pwa) açar.",
			"  💡 Một URL tự động thích ứng: trình duyệt PC mở Desktop (/desktop), điện thoại/máy tính bảng mở PWA (/pwa).",
			"  💡 하나의 주소로 자동 분기: PC 브라우저는 데스크톱(/desktop), 스마트폰/태블릿은 PWA(/pwa)로 열립니다.",
			"  💡 Uma URL se adapta automaticamente: PC abre Desktop (/desktop) e celular/tablet abre PWA (/pwa).",
			"  💡 Один адрес адаптируется автоматически: ПК открывает Desktop (/desktop), телефон/планшет — PWA (/pwa).",
			"  💡 Una URL se adapta automáticamente: PC abre Desktop (/desktop) y móvil/tablet abre PWA (/pwa).",
			"  💡 Eine URL passt sich automatisch an: PC öffnet Desktop (/desktop), Smartphone/Tablet öffnet PWA (/pwa).",
			"  💡 Une seule URL s'adapte : PC ouvre Desktop (/desktop), téléphone/tablette ouvre la PWA (/pwa).",
			"  💡 Satu URL otomatis menyesuaikan: browser PC membuka Desktop (/desktop), ponsel/tablet membuka PWA (/pwa).",
			"  💡 ลิงก์เดียวปรับตามอุปกรณ์อัตโนมัติ: เบราว์เซอร์ PC เปิดเดสก์ท็อป (/desktop) มือถือ/แท็บเล็ตเปิด PWA (/pwa)",
			"  💡 Un unico URL si adatta automaticamente: i browser PC aprono Desktop Workbench (/desktop); telefoni/tablet aprono PWA (/pwa).",
			"  💡 Jeden URL dopasowuje się automatycznie: przeglądarki PC otwierają Desktop Workbench (/desktop), a telefony/tablety PWA (/pwa).",
			"  💡 رابط واحد يتكيّف تلقائياً: متصفحات الحاسوب تفتح Desktop Workbench (/desktop)؛ والهواتف/الأجهزة اللوحية تفتح PWA (/pwa).",
			"  💡 Одна адреса адаптується автоматично: браузери ПК відкривають Desktop Workbench (/desktop), а телефони/планшети — PWA (/pwa).",
			"  💡 כתובת אחת מותאמת אוטומטית: דפדפני מחשב פותחים את Desktop Workbench (/desktop); טלפונים וטאבלטים פותחים את ה-PWA (/pwa).",
			"  💡 Satu URL menyesuaikan secara automatik: pelayar PC membuka Desktop Workbench (/desktop); telefon/tablet membuka PWA (/pwa).",
		))
		fmt.Fprintln(out, i18n.T20(
			"  💡 快捷操作: `mgy url -c` 复制链接 · `mgy url -open` 本机浏览器打开 · `mgy pair` 获取配对码",
			"  💡 快捷操作: `mgy url -c` 複製連結 · `mgy url -open` 本機瀏覽器開啟 · `mgy pair` 取得配對碼",
			"  💡 Quick tips: `mgy url -c` copy URL · `mgy url -open` open in browser · `mgy pair` get pairing code",
			"  💡 操作ヒント: `mgy url -c` URL コピー · `mgy url -open` ブラウザで開く · `mgy pair` ペアリングコード発行",
			"  💡 Hızlı ipuçları: `mgy url -c` kopyala · `mgy url -open` tarayıcıda aç · `mgy pair` eşleştirme kodu al",
			"  💡 Mẹo nhanh: `mgy url -c` sao chép · `mgy url -open` mở trình duyệt · `mgy pair` lấy mã ghép nối",
			"  💡 빠른 팁: `mgy url -c` 복사 · `mgy url -open` 브라우저 열기 · `mgy pair` 페어링 코드 발급",
			"  💡 Dicas rápidas: `mgy url -c` copiar · `mgy url -open` abrir no navegador · `mgy pair` código de pareamento",
			"  💡 Подсказка: `mgy url -c` скопировать · `mgy url -open` открыть в браузере · `mgy pair` код сопряжения",
			"  💡 Consejos: `mgy url -c` copiar · `mgy url -open` abrir en navegador · `mgy pair` obtener código",
			"  💡 Kurztipps: `mgy url -c` kopieren · `mgy url -open` im Browser öffnen · `mgy pair` Kopplungscode",
			"  💡 Astuces : `mgy url -c` copier · `mgy url -open` ouvrir · `mgy pair` code d'appairage",
			"  💡 Tip cepat: `mgy url -c` salin · `mgy url -open` buka di browser · `mgy pair` kode pemasangan",
			"  💡 เคล็ดลับ: `mgy url -c` คัดลอก · `mgy url -open` เปิดในเบราว์เซอร์ · `mgy pair` รับรหัสจับคู่",
			"  💡 Scorciatoie: `mgy url -c` copia URL · `mgy url -open` apri nel browser · `mgy pair` ottieni codice di associazione",
			"  💡 Szybkie wskazówki: `mgy url -c` kopiuj URL · `mgy url -open` otwórz w przeglądarce · `mgy pair` pobierz kod parowania",
			"  💡 تلميحات سريعة: `mgy url -c` نسخ الرابط · `mgy url -open` فتح في المتصفح · `mgy pair` الحصول على رمز الإقران",
			"  💡 Швидкі підказки: `mgy url -c` скопіювати URL · `mgy url -open` відкрити в браузері · `mgy pair` отримати код сполучення",
			"  💡 טיפים מהירים: `mgy url -c` העתקת כתובת · `mgy url -open` פתיחה בדפדפן · `mgy pair` קבלת קוד צימוד",
			"  💡 Tip pantas: `mgy url -c` salin URL · `mgy url -open` buka dalam pelayar · `mgy pair` dapatkan kod pemadanan",
		))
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
			fmt.Fprintf(errOut, i18n.T20(
				"  ⚠️  未能写入剪贴板: %v\n",
				"  ⚠️  無法寫入剪貼簿: %v\n",
				"  ⚠️  Could not copy to clipboard: %v\n",
				"  ⚠️  クリップボードにコピーできませんでした: %v\n",
				"  ⚠️  Panoya kopyalanamadı: %v\n",
				"  ⚠️  Không thể sao chép vào bảng nhớ tạm: %v\n",
				"  ⚠️  클립보드에 복사하지 못했습니다: %v\n",
				"  ⚠️  Não foi possível copiar para a área de transferência: %v\n",
				"  ⚠️  Не удалось скопировать в буфер обмена: %v\n",
				"  ⚠️  No se pudo copiar al portapapeles: %v\n",
				"  ⚠️  Konnte nicht in die Zwischenablage kopieren: %v\n",
				"  ⚠️  Impossible de copier dans le presse-papiers : %v\n",
				"  ⚠️  Tidak dapat menyalin ke papan klip: %v\n",
				"  ⚠️  ไม่สามารถคัดลอกไปยังคลิปบอร์ดได้: %v\n",
				"  ⚠️  Impossibile copiare negli appunti: %v\n",
				"  ⚠️  Nie udało się skopiować do schowka: %v\n",
				"  ⚠️  تعذّر النسخ إلى الحافظة: %v\n",
				"  ⚠️  Не вдалося скопіювати в буфер обміну: %v\n",
				"  ⚠️  ההעתקה ללוח נכשלה: %v\n",
				"  ⚠️  Tidak dapat menyalin ke papan keratan: %v\n",
			), err)
		} else {
			fmt.Fprintf(statusOut, i18n.T20(
				"  ✅ 已复制链接到剪贴板: %s\n",
				"  ✅ 已複製連結到剪貼簿: %s\n",
				"  ✅ Copied URL to clipboard: %s\n",
				"  ✅ URL をクリップボードにコピーしました: %s\n",
				"  ✅ URL panoya kopyalandı: %s\n",
				"  ✅ Đã sao chép URL vào bảng nhớ tạm: %s\n",
				"  ✅ URL을 클립보드에 복사했습니다: %s\n",
				"  ✅ URL copiada para a área de transferência: %s\n",
				"  ✅ URL скопирован в буфер обмена: %s\n",
				"  ✅ URL copiada al portapapeles: %s\n",
				"  ✅ URL in die Zwischenablage kopiert: %s\n",
				"  ✅ URL copiée dans le presse-papiers : %s\n",
				"  ✅ URL disalin ke papan klip: %s\n",
				"  ✅ คัดลอก URL ไปยังคลิปบอร์ดแล้ว: %s\n",
				"  ✅ URL copiato negli appunti: %s\n",
				"  ✅ Skopiowano URL do schowka: %s\n",
				"  ✅ تم نسخ الرابط إلى الحافظة: %s\n",
				"  ✅ URL скопійовано в буфер обміну: %s\n",
				"  ✅ הכתובת הועתקה ללוח: %s\n",
				"  ✅ URL disalin ke papan keratan: %s\n",
			), primaryURL)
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
			fmt.Fprintf(errOut, i18n.T20(
				"  ⚠️  未能自动打开浏览器 (%s): %v\n",
				"  ⚠️  無法自動開啟瀏覽器 (%s): %v\n",
				"  ⚠️  Could not open browser automatically (%s): %v\n",
				"  ⚠️  ブラウザを自動で開けませんでした (%s): %v\n",
				"  ⚠️  Tarayıcı otomatik açılamadı (%s): %v\n",
				"  ⚠️  Không thể tự mở trình duyệt (%s): %v\n",
				"  ⚠️  브라우저를 자동으로 열지 못했습니다 (%s): %v\n",
				"  ⚠️  Não foi possível abrir o navegador automaticamente (%s): %v\n",
				"  ⚠️  Не удалось автоматически открыть браузер (%s): %v\n",
				"  ⚠️  No se pudo abrir el navegador automáticamente (%s): %v\n",
				"  ⚠️  Browser konnte nicht automatisch geöffnet werden (%s): %v\n",
				"  ⚠️  Impossible d'ouvrir le navigateur automatiquement (%s) : %v\n",
				"  ⚠️  Tidak dapat membuka browser secara otomatis (%s): %v\n",
				"  ⚠️  ไม่สามารถเปิดเบราว์เซอร์อัตโนมัติได้ (%s): %v\n",
				"  ⚠️  Impossibile aprire automaticamente il browser (%s): %v\n",
				"  ⚠️  Nie udało się automatycznie otworzyć przeglądarki (%s): %v\n",
				"  ⚠️  تعذّر فتح المتصفح تلقائياً (%s): %v\n",
				"  ⚠️  Не вдалося автоматично відкрити браузер (%s): %v\n",
				"  ⚠️  לא ניתן לפתוח את הדפדפן באופן אוטומטי (%s): %v\n",
				"  ⚠️  Tidak dapat membuka pelayar secara automatik (%s): %v\n",
			), openTarget, err)
		} else {
			fmt.Fprintf(statusOut, i18n.T20(
				"  🌐 已在默认浏览器打开: %s\n",
				"  🌐 已在預設瀏覽器開啟: %s\n",
				"  🌐 Opened in default browser: %s\n",
				"  🌐 既定ブラウザで開きました: %s\n",
				"  🌐 Varsayılan tarayıcıda açıldı: %s\n",
				"  🌐 Đã mở trong trình duyệt mặc định: %s\n",
				"  🌐 기본 브라우저에서 열었습니다: %s\n",
				"  🌐 Aberto no navegador padrão: %s\n",
				"  🌐 Открыто в браузере по умолчанию: %s\n",
				"  🌐 Abierto en el navegador predeterminado: %s\n",
				"  🌐 Im Standardbrowser geöffnet: %s\n",
				"  🌐 Ouvert dans le navigateur par défaut : %s\n",
				"  🌐 Dibuka di browser bawaan: %s\n",
				"  🌐 เปิดในเบราว์เซอร์เริ่มต้นแล้ว: %s\n",
				"  🌐 Aperto nel browser predefinito: %s\n",
				"  🌐 Otwarto w domyślnej przeglądarce: %s\n",
				"  🌐 تم الفتح في المتصفح الافتراضي: %s\n",
				"  🌐 Відкрито в браузері за замовчуванням: %s\n",
				"  🌐 נפתח בדפדפן ברירת המחדל: %s\n",
				"  🌐 Dibuka dalam pelayar lalai: %s\n",
			), openTarget)
		}
	}
}

func runURLCmd(args []string) {
	fs := flag.NewFlagSet("url", flag.ExitOnError)
	port := defaultPort()
	portFlag := fs.Int("port", port, i18n.T20(
		"网关端口", "閘道連接埠", "Gateway port", "ゲートウェイポート", "Gateway portu",
		"Cổng Gateway", "게이트웨이 포트", "Porta do Gateway", "Порт шлюза", "Puerto del Gateway", "Gateway-Port",
		"Port de la passerelle", "Port Gateway", "พอร์ตเกตเวย์", "Porta del gateway", "Port bramy", "منفذ البوابة",
		"Порт шлюзу", "פורט השער", "Port get laluan",
	))
	copyFlag := fs.Bool("copy", false, i18n.T20(
		"将首选网页链接复制到系统剪贴板",
		"將首選網頁連結複製到系統剪貼簿",
		"Copy the primary web URL to the system clipboard",
		"優先 Web URL をクリップボードにコピー",
		"Birincil Web URL'sini sistem panosuna kopyala",
		"Sao chép URL Web chính vào bảng nhớ tạm",
		"기본 웹 URL을 시스템 클립보드에 복사",
		"Copiar a URL Web principal para a área de transferência",
		"Скопировать основной веб-URL в буфер обмена",
		"Copiar la URL web principal al portapapeles",
		"Primäre Web-URL in die Zwischenablage kopieren",
		"Copier l'URL Web principale dans le presse-papiers",
		"Salin URL Web utama ke papan klip sistem",
		"คัดลอก URL เว็บหลักไปยังคลิปบอร์ดของระบบ",
		"Copia l'URL Web principale negli appunti di sistema",
		"Skopiuj główny URL Web do schowka systemowego",
		"نسخ رابط الويب الرئيسي إلى حافظة النظام",
		"Скопіювати основний веб-URL у системний буфер обміну",
		"העתקת כתובת האינטרנט הראשית ללוח המערכת",
		"Salin URL web utama ke papan keratan sistem",
	))
	copyShortFlag := fs.Bool("c", false, i18n.T20(
		"-copy 的简写", "-copy 的簡寫", "Shorthand for -copy", "-copy の省略形", "-copy kısaltması",
		"Viết tắt cho -copy", "-copy의 축약형", "Atalho para -copy", "Сокращение для -copy", "Abreviatura de -copy", "Kurzform für -copy",
		"Raccourci pour -copy", "Singkatan untuk -copy", "ตัวย่อของ -copy", "Abbreviazione di -copy", "Skrót dla -copy", "اختصار لـ -copy",
		"Скорочення для -copy", "קיצור עבור -copy", "Singkatan untuk -copy",
	))
	openFlag := fs.Bool("open", false, i18n.T20(
		"在本机默认浏览器打开工作台",
		"在本機預設瀏覽器開啟工作台",
		"Open the web workbench in the local default browser",
		"ローカル既定ブラウザでワークベンチを開く",
		"Web çalışma alanını yerel varsayılan tarayıcıda aç",
		"Mở Workbench trên trình duyệt mặc định",
		"로컬 기본 브라우저에서 웹 워크벤치 열기",
		"Abrir o workbench web no navegador padrão",
		"Открыть веб-интерфейс в браузере по умолчанию",
		"Abrir el workbench web en el navegador predeterminado",
		"Web-Workbench im lokalen Standardbrowser öffnen",
		"Ouvrir le Workbench Web dans le navigateur par défaut",
		"Buka Workbench web di browser bawaan lokal",
		"เปิดเว็บเวิร์กเบนช์ในเบราว์เซอร์เริ่มต้น",
		"Apri il Workbench Web nel browser predefinito locale",
		"Otwórz Workbench Web w lokalnej domyślnej przeglądarce",
		"فتح مساحة عمل الويب في المتصفح المحلي الافتراضي",
		"Відкрити веб-Workbench у локальному браузері за замовчуванням",
		"פתיחת סביבת העבודה באינטרנט בדפדפן המקומי ברירת המחדל",
		"Buka Workbench web dalam pelayar lalai tempatan",
	))
	plainFlag := fs.Bool("plain", false, i18n.T20(
		"仅输出单行首选网页链接（便于脚本调用）",
		"僅輸出單行首選網頁連結（便於指令碼呼叫）",
		"Print only the single-line primary web URL (script-friendly)",
		"優先 Web URL のみを 1 行出力（スクリプト向け）",
		"Yalnızca tek satır birincil Web URL'sini yazdır",
		"Chỉ in một dòng URL Web chính",
		"한 줄 기본 웹 URL만 출력",
		"Imprimir apenas a URL Web principal em uma linha",
		"Вывести только одну строку основного веб-URL",
		"Imprimir solo una línea con la URL web principal",
		"Nur die einzeilige primäre Web-URL ausgeben",
		"Afficher uniquement l'URL Web principale sur une ligne",
		"Hanya cetak satu baris URL Web utama",
		"แสดงเฉพาะ URL เว็บหลักบรรทัดเดียว",
		"Stampa solo l'URL Web principale su una singola riga (adatto agli script)",
		"Wypisz tylko jednoliniowy główny URL Web (przyjazne dla skryptów)",
		"طباعة سطر واحد لرابط الويب الرئيسي فقط (مناسب للسكربتات)",
		"Вивести лише однорядковий основний веб-URL (зручно для скриптів)",
		"הדפסת שורה אחת בלבד של כתובת האינטרנט הראשית (ידידותי לסקריפטים)",
		"Cetak hanya satu baris URL web utama (mesra skrip)",
	))
	pwaFlag := fs.Bool("pwa", false, i18n.T20(
		"附加 /pwa 路径（移动 PWA 视图）",
		"附加 /pwa 路徑（行動 PWA 檢視）",
		"Append /pwa path (mobile PWA view)",
		"/pwa パスを付与（モバイル PWA ビュー）",
		"/pwa yolunu ekle (mobil PWA görünümü)",
		"Thêm đường dẫn /pwa (giao diện PWA di động)",
		"/pwa 경로 추가 (모바일 PWA 보기)",
		"Anexar caminho /pwa (visão PWA móvel)",
		"Добавить путь /pwa (мобильный вид PWA)",
		"Añadir ruta /pwa (vista PWA móvil)",
		"Pfad /pwa anhängen (Mobile-PWA-Ansicht)",
		"Ajouter le chemin /pwa (vue PWA mobile)",
		"Tambahkan jalur /pwa (tampilan PWA seluler)",
		"ต่อท้ายเส้นทาง /pwa (มุมมอง PWA มือถือ)",
		"Aggiungi il percorso /pwa (vista PWA mobile)",
		"Dodaj ścieżkę /pwa (widok mobilnej PWA)",
		"إلحاق المسار /pwa (عرض PWA للجوال)",
		"Додати шлях /pwa (мобільний вигляд PWA)",
		"צירוף הנתיב /pwa (תצוגת PWA לנייד)",
		"Tambahkan laluan /pwa (paparan PWA mudah alih)",
	))
	desktopFlag := fs.Bool("desktop", false, i18n.T20(
		"附加 /desktop 路径（桌面工作台视图）",
		"附加 /desktop 路徑（桌面工作台檢視）",
		"Append /desktop path (desktop workbench view)",
		"/desktop パスを付与（デスクトップワークベンチ）",
		"/desktop yolunu ekle (masaüstü çalışma alanı)",
		"Thêm đường dẫn /desktop (giao diện Desktop)",
		"/desktop 경로 추가 (데스크톱 워크벤치 보기)",
		"Anexar caminho /desktop (visão Desktop)",
		"Добавить путь /desktop (настольный вид)",
		"Añadir ruta /desktop (vista Desktop)",
		"Pfad /desktop anhängen (Desktop-Workbench)",
		"Ajouter le chemin /desktop (vue bureau)",
		"Tambahkan jalur /desktop (tampilan Desktop)",
		"ต่อท้ายเส้นทาง /desktop (มุมมองเดสก์ท็อป)",
		"Aggiungi il percorso /desktop (vista Workbench desktop)",
		"Dodaj ścieżkę /desktop (widok Workbench na komputer)",
		"إلحاق المسار /desktop (عرض Desktop Workbench)",
		"Додати шлях /desktop (вигляд настільного Workbench)",
		"צירוף הנתיב /desktop (תצוגת Desktop Workbench)",
		"Tambahkan laluan /desktop (paparan Workbench desktop)",
	))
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
