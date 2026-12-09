package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/i18n"
)

// AIAssistModelInfo describes the lightweight model used for stateless GetModelResponse calls.
type AIAssistModelInfo struct {
	ID          string `json:"id"`
	Enum        string `json:"enum"`
	Name        string `json:"name"`
	ServedModel string `json:"servedModel,omitempty"`
}

// preferredAIAssistModels orders candidate lightweight models from fastest/cheapest to heavier fallback.
var preferredAIAssistModels = []AIAssistModelInfo{
	{ID: "gemini-3.5-flash-lite", Enum: "MODEL_PLACEHOLDER_M198", Name: "Gemini 3.5 Flash Lite"},
	{ID: "gemini-3.1-flash-lite", Enum: "MODEL_PLACEHOLDER_M50", Name: "Gemini 3.1 Flash Lite"},
	{ID: "gemini-3-flash", Enum: "MODEL_PLACEHOLDER_M18", Name: "Gemini 3 Flash"},
	{ID: "gemini-3.8-flash-low", Enum: "MODEL_PLACEHOLDER_M320", Name: "Gemini 3.8 Flash (Low)"},
	{ID: "gemini-4-hydrogen-low", Enum: "MODEL_PLACEHOLDER_M527", Name: "Gemini 4 Hydrogen (Low)"},
}

// preferredAIAssistFallbackModels orders stronger non-Lite fallback models used when a Flash Lite
// model echoes untranslated source text or returns malformed batch JSON.
var preferredAIAssistFallbackModels = []AIAssistModelInfo{
	{ID: "gemini-4-hydrogen-low", Enum: "MODEL_PLACEHOLDER_M527", Name: "Gemini 4 Hydrogen (Low)"},
	{ID: "gemini-3.8-flash-low", Enum: "MODEL_PLACEHOLDER_M320", Name: "Gemini 3.8 Flash (Low)"},
	{ID: "gemini-3-flash", Enum: "MODEL_PLACEHOLDER_M18", Name: "Gemini 3 Flash"},
}

var (
	// Bound concurrent stateless GetModelResponse calls so bursts never saturate the local language_server.
	lsModelResponseSem   = make(chan struct{}, 2)
	customAIAssistSem    = make(chan struct{}, 4)
	customAIAssistClient = newGuardedAIAssistClient(nil)

	reBearerSecret = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._~+/=-]{12,}`)
	reTokenSecret  = regexp.MustCompile(`\b(?:ya29\.[A-Za-z0-9_-]{16,}|AIza[A-Za-z0-9_-]{20,}|sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{16,}|xox[baprs]-[A-Za-z0-9-]{12,}|1//[A-Za-z0-9_-]{16,})\b`)
	reEmailSecret  = regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`)
	reControlChars = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`)
	reThinkTag     = regexp.MustCompile(`(?is)<think>.*?</think>`)
)

// redactSensitiveForAI strips common credentials, tokens, emails, and control characters
// before sending prompt excerpts to GetModelResponse or custom AI Assist endpoints.
func redactSensitiveForAI(raw string) string {
	if raw == "" {
		return ""
	}
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = reControlChars.ReplaceAllString(s, " ")
	s = reBearerSecret.ReplaceAllString(s, "Bearer [REDACTED]")
	s = reTokenSecret.ReplaceAllString(s, "[REDACTED_SECRET]")
	s = reEmailSecret.ReplaceAllString(s, "[REDACTED_EMAIL]")
	return strings.TrimSpace(s)
}

func isLocalhostEndpointURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".local")
}

var (
	awsIPv6IMDS = net.ParseIP("fd00:ec2::254")
	aliIMDS     = net.ParseIP("100.100.100.200")
	oracleIMDS  = net.ParseIP("192.0.0.192")
)

func normalizeAIAssistHost(raw string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(raw), "."))
}

func isBlockedMetadataHost(host string) bool {
	switch normalizeAIAssistHost(host) {
	case "metadata.google.internal", "metadata.goog", "metadata", "instance-data",
		"metadata.aws.internal", "metadata.azure.internal":
		return true
	default:
		return false
	}
}

func isBlockedAIAssistIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		if ip4.Equal(aliIMDS) || ip4.Equal(oracleIMDS) {
			return true
		}
	} else if ip.Equal(awsIPv6IMDS) {
		return true
	}
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

func isLoopbackAIAssistHost(host string) bool {
	h := normalizeAIAssistHost(host)
	if h == "" {
		return false
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsUnspecified()
	}
	return false
}

func defaultPortForScheme(scheme string) int {
	if strings.EqualFold(scheme, "https") {
		return 443
	}
	return 80
}

func checkAIAssistResolvedIPs(ips []net.IPAddr, port int, isProtectedPort func(int) bool) error {
	for _, ipa := range ips {
		ip := ipa.IP
		if isBlockedAIAssistIP(ip) {
			return fmt.Errorf("access to blocked IP address %s is forbidden", ip.String())
		}
		if ip.IsLoopback() && isProtectedPort != nil && isProtectedPort(port) {
			return fmt.Errorf("access to protected internal service port %d is forbidden", port)
		}
	}
	return nil
}

func newGuardedAIAssistClient(isProtectedPort func(int) bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return &http.Client{
		Timeout: 25 * time.Second,
		// Strictly disable HTTP redirects so 302 responses can never bounce into internal/metadata hosts
		// or forward x-goog-api-key / x-api-key headers to third-party origins.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			Proxy: func(req *http.Request) (*url.URL, error) {
				if req == nil || req.URL == nil {
					return nil, nil
				}
				host := normalizeAIAssistHost(req.URL.Hostname())
				if isBlockedMetadataHost(host) {
					return nil, fmt.Errorf("access to cloud metadata host %q is forbidden", host)
				}
				port := defaultPortForScheme(req.URL.Scheme)
				if portStr := req.URL.Port(); portStr != "" {
					if pn, err := strconv.Atoi(portStr); err == nil && pn > 0 && pn <= 65535 {
						port = pn
					}
				}
				if ip := net.ParseIP(host); ip != nil {
					if isBlockedAIAssistIP(ip) {
						return nil, fmt.Errorf("access to blocked IP %q is forbidden", host)
					}
					if ip.IsLoopback() {
						if isProtectedPort != nil && isProtectedPort(port) {
							return nil, fmt.Errorf("access to protected internal service port %d is forbidden", port)
						}
						return nil, nil
					}
					if ip.IsPrivate() {
						return nil, nil
					}
				}
				if isLoopbackAIAssistHost(host) {
					if isProtectedPort != nil && isProtectedPort(port) {
						return nil, fmt.Errorf("access to protected internal service port %d is forbidden", port)
					}
					return nil, nil
				}
				proxyURL, err := http.ProxyFromEnvironment(req)
				if err != nil || proxyURL == nil {
					return proxyURL, err
				}
				// Before handing off to an upstream HTTP_PROXY, resolve the target hostname
				// locally so DNS names pointing to metadata or protected loopback ports cannot
				// bypass DialContext checks via the proxy.
				lookupCtx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
				ips, lookupErr := net.DefaultResolver.LookupIPAddr(lookupCtx, host)
				cancel()
				if lookupErr == nil && len(ips) > 0 {
					if chkErr := checkAIAssistResolvedIPs(ips, port, isProtectedPort); chkErr != nil {
						return nil, chkErr
					}
					for _, ipa := range ips {
						if ipa.IP.IsLoopback() {
							return nil, nil
						}
					}
				}
				return proxyURL, nil
			},
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, portStr, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				port, err := strconv.Atoi(portStr)
				if err != nil || port <= 0 || port > 65535 {
					return nil, fmt.Errorf("invalid target port %q", portStr)
				}
				normHost := normalizeAIAssistHost(host)
				if isBlockedMetadataHost(normHost) {
					return nil, fmt.Errorf("access to cloud metadata host %q is forbidden", normHost)
				}
				var ips []net.IPAddr
				if ip := net.ParseIP(normHost); ip != nil {
					ips = []net.IPAddr{{IP: ip}}
				} else {
					resolved, lookupErr := net.DefaultResolver.LookupIPAddr(ctx, normHost)
					if lookupErr != nil {
						return nil, lookupErr
					}
					if len(resolved) == 0 {
						return nil, fmt.Errorf("no IP addresses resolved for %q", normHost)
					}
					ips = resolved
				}
				if chkErr := checkAIAssistResolvedIPs(ips, port, isProtectedPort); chkErr != nil {
					return nil, chkErr
				}
				// Pin dial strictly to the already-validated IP literal(s) to prevent DNS rebinding.
				var lastErr error
				for _, ipa := range ips {
					conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ipa.IP.String(), portStr))
					if dialErr == nil {
						return conn, nil
					}
					lastErr = dialErr
				}
				return nil, lastErr
			},
			MaxIdleConns:        16,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     60 * time.Second,
		},
	}
}

func (p *Proxy) aiAssistHTTPClient() *http.Client {
	if p == nil {
		return customAIAssistClient
	}
	p.aiAssistClientOnce.Do(func() {
		p.aiAssistClient = newGuardedAIAssistClient(func(port int) bool {
			return p.isProtectedLocalPort(port, "")
		})
	})
	return p.aiAssistClient
}

// validateAIAssistBaseURL prevents SSRF against cloud metadata services, link-local addresses,
// the gateway's own loopback admin-local port(s), and Antigravity language_server ports,
// while still allowing legitimate local inference servers such as Ollama (11434) or LM Studio (1234).
func (p *Proxy) validateAIAssistBaseURL(rawURL, reqHost string, lang string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%s", i18n.T14For(lang, "Base URL 格式无效", "Base URL 格式無效", "Invalid Base URL format", "Base URL の形式が無効です", "Geçersiz Base URL biçimi", "Định dạng Base URL không hợp lệ", "유효하지 않은 Base URL 형식입니다", "Formato de Base URL inválido", "Некорректный формат Base URL", "Formato de URL base no válido", "Ungültiges Base-URL-Format", "Format de Base URL invalide", "Format Base URL tidak valid", "รูปแบบ Base URL ไม่ถูกต้อง"))
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("%s", i18n.T14For(lang, "Base URL 仅支持 http 或 https 协议", "Base URL 僅支援 http 或 https 協定", "Base URL must use http or https", "Base URL は http または https のみ対応しています", "Base URL yalnızca http veya https kullanmalıdır", "Base URL chỉ hỗ trợ giao thức http hoặc https", "Base URL은 http 또는 https 프로토콜만 지원합니다", "A Base URL deve usar o protocolo http ou https", "Base URL должен использовать протокол http или https", "La URL base debe usar http o https", "Die Base-URL muss http oder https verwenden", "La Base URL doit utiliser http ou https", "Base URL harus menggunakan http atau https", "Base URL ต้องใช้โปรโตคอล http หรือ https เท่านั้น"))
	}
	if u.User != nil {
		return fmt.Errorf("%s", i18n.T14For(lang, "Base URL 不允许内嵌用户名或密码", "Base URL 不允許內嵌使用者名稱或密碼", "Credentials must not be embedded in Base URL", "Base URL に認証情報を埋め込むことはできません", "Base URL içine kimlik bilgisi gömülemez", "Base URL không được chứa thông tin đăng nhập", "Base URL에는 사용자 이름이나 비밀번호를 포함할 수 없습니다", "Credenciais não podem ser incorporadas na Base URL", "Учётные данные нельзя встраивать в Base URL", "No se pueden incluir credenciales en la URL base", "Zugangsdaten dürfen nicht in der Base-URL eingebettet sein", "Les identifiants ne doivent pas être inclus dans la Base URL", "Kredensial tidak boleh disematkan dalam Base URL", "ไม่อนุญาตให้ฝังข้อมูลรับรองใน Base URL"))
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%s", i18n.T14For(lang, "Base URL 包含不受支持的路径片段", "Base URL 包含不受支援的路徑片段", "Base URL contains an unsupported path segment", "Base URL に無効なパスが含まれています", "Base URL desteklenmeyen bir yol parçası içeriyor", "Base URL chứa phân đoạn đường dẫn không được hỗ trợ", "Base URL에 지원되지 않는 경로 세그먼트가 포함되어 있습니다", "A Base URL contém um segmento de caminho não suportado", "Base URL содержит неподдерживаемый сегмент пути", "La URL base contiene un segmento de ruta no compatible", "Die Base-URL enthält ein nicht unterstütztes Pfadsegment", "La Base URL contient un segment de chemin non pris en charge", "Base URL berisi segmen jalur yang tidak didukung", "Base URL มีส่วนของเส้นทางที่ไม่รองรับ"))
	}
	host := normalizeAIAssistHost(u.Hostname())
	if host == "" {
		return fmt.Errorf("%s", i18n.T14For(lang, "Base URL 缺少主机名", "Base URL 缺少主機名稱", "Base URL is missing a host", "Base URL にホスト名がありません", "Base URL ana bilgisayar adı içermiyor", "Base URL thiếu tên máy chủ", "Base URL에 호스트 이름이 없습니다", "A Base URL não contém um nome de host", "В Base URL отсутствует имя хоста", "Falta el host en la URL base", "In der Base-URL fehlt ein Hostname", "La Base URL ne contient pas d'hôte", "Base URL tidak memiliki nama host", "Base URL ขาดชื่อโฮสต์"))
	}
	if strings.Contains(u.Path, "..") || strings.Contains(trimmed, ":generateContent") {
		return fmt.Errorf("%s", i18n.T14For(lang, "Base URL 包含不受支持的路径片段", "Base URL 包含不受支援的路徑片段", "Base URL contains an unsupported path segment", "Base URL に無効なパスが含まれています", "Base URL desteklenmeyen bir yol parçası içeriyor", "Base URL chứa phân đoạn đường dẫn không được hỗ trợ", "Base URL에 지원되지 않는 경로 세그먼트가 포함되어 있습니다", "A Base URL contém um segmento de caminho não suportado", "Base URL содержит неподдерживаемый сегмент пути", "La URL base contiene un segmento de ruta no compatible", "Die Base-URL enthält ein nicht unterstütztes Pfadsegment", "La Base URL contient un segment de chemin non pris en charge", "Base URL berisi segmen jalur yang tidak didukung", "Base URL มีส่วนของเส้นทางที่ไม่รองรับ"))
	}
	if isBlockedMetadataHost(host) {
		return fmt.Errorf("%s", i18n.T14For(lang, "出于安全限制，禁止访问云元数据地址", "出於安全限制，禁止存取雲端中繼資料位址", "Access to cloud metadata hosts is forbidden", "セキュリティ上の理由によりメタデータアドレスへのアクセスは禁止されています", "Bulut meta veri adreslerine erişim yasaktır", "Cấm truy cập máy chủ siêu dữ liệu đám mây", "보안상 클라우드 메타데이터 호스트 접근이 금지되어 있습니다", "O acesso a hosts de metadados de nuvem é proibido", "Доступ к хостам облачных метаданных запрещён", "El acceso a hosts de metadatos en la nube está prohibido", "Der Zugriff auf Cloud-Metadaten-Hosts ist nicht zulässig", "L'accès aux hôtes de métadonnées cloud est interdit", "Akses ke host metadata cloud dilarang", "ไม่อนุญาตให้เข้าถึงโฮสต์เมตาดาต้าของคลาวด์"))
	}
	if ip := net.ParseIP(host); ip != nil && isBlockedAIAssistIP(ip) {
		if ip4 := ip.To4(); ip4 != nil && ip4[0] == 169 && ip4[1] == 254 {
			return fmt.Errorf("%s", i18n.T14For(lang, "出于安全限制，禁止访问云元数据地址 (169.254.x.x)", "出於安全限制，禁止存取雲端中繼資料位址 (169.254.x.x)", "Access to cloud metadata range (169.254.x.x) is forbidden", "クラウドメタデータ範囲 (169.254.x.x) へのアクセスは禁止されています", "Bulut meta veri aralığına (169.254.x.x) erişim yasaktır", "Cấm truy cập dải địa chỉ siêu dữ liệu đám mây (169.254.x.x)", "보안상 클라우드 메타데이터 대역(169.254.x.x) 접근이 금지되어 있습니다", "O acesso à faixa de metadados de nuvem (169.254.x.x) é proibido", "Доступ к диапазону облачных метаданных (169.254.x.x) запрещён", "El acceso al rango de metadatos en la nube (169.254.x.x) está prohibido", "Der Zugriff auf den Cloud-Metadatenbereich (169.254.x.x) ist nicht zulässig", "L'accès à la plage de métadonnées cloud (169.254.x.x) est interdit", "Akses ke rentang metadata cloud (169.254.x.x) dilarang", "ไม่อนุญาตให้เข้าถึงช่วงเมตาดาต้าของคลาวด์ (169.254.x.x)"))
		}
		return fmt.Errorf("%s", i18n.T14For(lang, "出于安全限制，禁止访问链路本地或保留 IP 地址", "出於安全限制，禁止存取連結本地或保留 IP 位址", "Access to link-local or reserved IP addresses is forbidden", "リンクローカルまたは予約済み IP へのアクセスは禁止されています", "Bağlantı yerel veya ayrılmış IP adreslerine erişim yasaktır", "Cấm truy cập địa chỉ IP link-local hoặc địa chỉ dành riêng", "보안상 링크-로컬 또는 예약된 IP 주소 접근이 금지되어 있습니다", "O acesso a endereços IP link-local ou reservados é proibido", "Доступ к link-local и зарезервированным IP-адресам запрещён", "El acceso a direcciones IP link-local o reservadas está prohibido", "Der Zugriff auf Link-Local- oder reservierte IP-Adressen ist nicht zulässig", "L'accès aux adresses IP link-local ou réservées est interdit", "Akses ke alamat IP link-local atau cadangan dilarang", "ไม่อนุญาตให้เข้าถึงที่อยู่ IP แบบ link-local หรือ IP ที่สงวนไว้"))
	}

	portNum := defaultPortForScheme(scheme)
	if portStr := u.Port(); portStr != "" {
		pn, perr := strconv.Atoi(portStr)
		if perr != nil || pn <= 0 || pn > 65535 {
			return fmt.Errorf("%s", i18n.T14For(lang, "Base URL 端口号无效", "Base URL 連接埠號無效", "Invalid port in Base URL", "Base URL のポート番号が無効です", "Base URL içinde geçersiz port", "Số cổng trong Base URL không hợp lệ", "Base URL의 포트 번호가 올바르지 않습니다", "Porta inválida na Base URL", "Некорректный порт в Base URL", "Puerto no válido en la URL base", "Ungültiger Port in der Base-URL", "Port invalide dans la Base URL", "Port tidak valid dalam Base URL", "หมายเลขพอร์ตใน Base URL ไม่ถูกต้อง"))
		}
		portNum = pn
	}

	if isLoopbackAIAssistHost(host) {
		if _, reqPortStr, splitErr := net.SplitHostPort(reqHost); splitErr == nil {
			if gwPort, perr := strconv.Atoi(reqPortStr); perr == nil && gwPort > 0 && portNum == gwPort {
				return fmt.Errorf("%s", i18n.T14For(lang, "出于安全限制，禁止指向网关自身端口", "出於安全限制，禁止指向閘道自身連接埠", "Pointing Base URL to the gateway's own port is forbidden", "ゲートウェイ自身のポートを Base URL に指定することはできません", "Base URL'nin ağ geçidinin kendi portuna yönlendirilmesi yasaktır", "Cấm trỏ Base URL tới chính cổng của gateway", "보안상 게이트웨이 자체 포트로 Base URL을 지정할 수 없습니다", "Não é permitido apontar a Base URL para a própria porta do gateway", "Запрещено указывать собственный порт шлюза в Base URL", "No se permite apuntar la URL base al propio puerto del gateway", "Die Base-URL darf nicht auf den eigenen Port des Gateways verweisen", "Il est interdit de diriger la Base URL vers le propre port de la passerelle", "Dilarang mengarahkan Base URL ke port gateway itu sendiri", "ไม่อนุญาตให้ชี้ Base URL ไปยังพอร์ตของ Gateway เอง"))
			}
		}
		if p != nil && p.isGatewayListenPort(portNum) {
			return fmt.Errorf("%s", i18n.T14For(lang, "出于安全限制，禁止指向网关自身端口", "出於安全限制，禁止指向閘道自身連接埠", "Pointing Base URL to the gateway's own port is forbidden", "ゲートウェイ自身のポートを Base URL に指定することはできません", "Base URL'nin ağ geçidinin kendi portuna yönlendirilmesi yasaktır", "Cấm trỏ Base URL tới chính cổng của gateway", "보안상 게이트웨이 자체 포트로 Base URL을 지정할 수 없습니다", "Não é permitido apontar a Base URL para a própria porta do gateway", "Запрещено указывать собственный порт шлюза в Base URL", "No se permite apuntar la URL base al propio puerto del gateway", "Die Base-URL darf nicht auf den eigenen Port des Gateways verweisen", "Il est interdit de diriger la Base URL vers le propre port de la passerelle", "Dilarang mengarahkan Base URL ke port gateway itu sendiri", "ไม่อนุญาตให้ชี้ Base URL ไปยังพอร์ตของ Gateway เอง"))
		}
		if p != nil && p.isProtectedLocalPort(portNum, reqHost) {
			return fmt.Errorf("%s", i18n.T14For(lang, "出于安全限制，禁止指向受保护的内部服务端口", "出於安全限制，禁止指向受保護的內部服務連接埠", "Pointing Base URL to a protected internal service port is forbidden", "保護された内部サービスポートを Base URL に指定することはできません", "Base URL'nin korunan bir dahili hizmet portuna yönlendirilmesi yasaktır", "Cấm trỏ Base URL tới cổng dịch vụ nội bộ được bảo vệ", "보안상 보호된 내부 서비스 포트로 Base URL을 지정할 수 없습니다", "Não é permitido apontar a Base URL para uma porta de serviço interno protegida", "Запрещено указывать защищённый порт внутренней службы в Base URL", "No se permite apuntar la URL base a un puerto de servicio interno protegido", "Die Base-URL darf nicht auf einen geschützten internen Dienst-Port verweisen", "Il est interdit de diriger la Base URL vers un port de service interne protégé", "Dilarang mengarahkan Base URL ke port layanan internal yang dilindungi", "ไม่อนุญาตให้ชี้ Base URL ไปยังพอร์ตบริการภายในที่ได้รับการปกป้อง"))
		}
	}
	return nil
}

func resolveCustomProviderConfig(rawMode, secret, rawBaseURL, rawModelID string) (mode, apiKey, baseURL, modelID, displayName string, active bool) {
	mode = normalizeAIAssistEngineMode(rawMode)
	if mode == AIAssistEngineBuiltin {
		return AIAssistEngineBuiltin, "", "", "", "", false
	}
	apiKey = strings.TrimSpace(secret)
	baseURL = strings.TrimSpace(rawBaseURL)
	modelID = strings.TrimSpace(rawModelID)

	switch mode {
	case AIAssistEngineGemini:
		if baseURL == "" {
			baseURL = defaultBaseURLForAIAssistMode(mode)
		}
		if modelID == "" {
			modelID = "gemini-flash-lite-latest"
		}
		if apiKey == "" {
			return mode, "", baseURL, modelID, "Gemini API · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "Gemini API · " + modelID, true

	case AIAssistEngineOpenAI:
		if baseURL == "" {
			baseURL = defaultBaseURLForAIAssistMode(mode)
		}
		if modelID == "" {
			modelID = "gpt-6-luna"
		}
		if apiKey == "" && !isLocalhostEndpointURL(baseURL) {
			return mode, "", baseURL, modelID, "OpenAI · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "OpenAI · " + modelID, true

	case AIAssistEngineAnthropic:
		if baseURL == "" {
			baseURL = defaultBaseURLForAIAssistMode(mode)
		}
		if modelID == "" {
			modelID = "claude-haiku-5-5"
		}
		if apiKey == "" {
			return mode, "", baseURL, modelID, "Claude API · " + modelID, false
		}
		return mode, apiKey, baseURL, modelID, "Claude API · " + modelID, true
	}

	return AIAssistEngineBuiltin, "", "", "", "", false
}

// activeCustomAIAssistConfig resolves any user-configured custom API provider/key/endpoint/model.
func (p *Proxy) activeCustomAIAssistConfig() (mode, apiKey, baseURL, modelID, displayName string, active bool) {
	if p == nil {
		return "", "", "", "", "", false
	}
	prefs, secret, _ := p.aiAssistPrefsWithSecret()
	return resolveCustomProviderConfig(prefs.EngineMode, secret, prefs.CustomBaseURL, prefs.CustomModel)
}

// activeCustomNextPromptConfig resolves an independent custom API provider/key/endpoint/model for Next-Prompt suggestions.
func (p *Proxy) activeCustomNextPromptConfig() (mode, apiKey, baseURL, modelID, displayName string, active bool) {
	if p == nil {
		return "", "", "", "", "", false
	}
	prefs := p.AIAssistPrefs()
	npMode := normalizeNextPromptEngineMode(prefs.NextPromptEngineMode)
	if npMode == "" {
		return p.activeCustomAIAssistConfig()
	}
	if npMode == AIAssistEngineBuiltin {
		return AIAssistEngineBuiltin, "", "", "", "", false
	}
	secret := p.aiAssistPrefs.GetKeyForSlot(npMode, prefs.NextPromptCustomBaseURL)
	return resolveCustomProviderConfig(npMode, secret, prefs.NextPromptCustomBaseURL, prefs.NextPromptCustomModel)
}

func (p *Proxy) resolveBuiltinAIAssistModel(ctx context.Context) AIAssistModelInfo {
	// Ensure liveModels has had a chance to populate if an upstream is active.
	if p != nil {
		port, _ := p.ActiveUpstream()
		if port > 0 {
			liveModels.mu.RLock()
			hasCatalog := len(liveModels.byID) > 0
			liveModels.mu.RUnlock()
			if !hasCatalog {
				rCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
				p.ensureLiveModels(rCtx)
				cancel()
			}
		}
	}

	liveModels.mu.RLock()
	defer liveModels.mu.RUnlock()
	if len(liveModels.byID) > 0 {
		for _, cand := range preferredAIAssistModels {
			if opt, ok := liveModels.byID[strings.ToLower(cand.ID)]; ok && strings.TrimSpace(opt.Enum) != "" {
				if isUnavailableModelTag(opt.Tag) {
					continue
				}
				name := strings.TrimSpace(opt.Name)
				if name == "" {
					name = cand.Name
				}
				return AIAssistModelInfo{
					ID:   opt.ID,
					Enum: opt.Enum,
					Name: name,
				}
			}
		}
		// Secondary dynamic scan: any non-unavailable Gemini Flash Lite / Flash Low model in catalog.
		for _, opt := range liveModels.byID {
			if opt.Provider != "gemini" || strings.TrimSpace(opt.Enum) == "" || isUnavailableModelTag(opt.Tag) || isRetiredEnum(opt.Enum) {
				continue
			}
			lower := strings.ToLower(opt.ID)
			if strings.Contains(lower, "flash-lite") && !strings.Contains(lower, "tab_") && !strings.Contains(lower, "image") {
				name := strings.TrimSpace(opt.Name)
				if name == "" {
					name = opt.ID
				}
				return AIAssistModelInfo{ID: opt.ID, Enum: opt.Enum, Name: name}
			}
		}
	}
	return preferredAIAssistModels[0]
}

// ResolveAIAssistModel selects the custom model if a custom API Key is active, otherwise the lightest
// live Flash model available from GetAvailableModels.
func (p *Proxy) ResolveAIAssistModel(ctx context.Context) AIAssistModelInfo {
	if mode, _, _, modelID, displayName, active := p.activeCustomAIAssistConfig(); active {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_" + strings.ToUpper(mode),
			Name: displayName,
		}
	} else if mode != "" && mode != AIAssistEngineBuiltin {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_UNCONFIGURED",
			Name: displayName,
		}
	}
	return p.resolveBuiltinAIAssistModel(ctx)
}

// ResolveNextPromptModel resolves the model used specifically for Next-Prompt suggestions.
func (p *Proxy) ResolveNextPromptModel(ctx context.Context) AIAssistModelInfo {
	if p == nil {
		return preferredAIAssistModels[0]
	}
	prefs := p.AIAssistPrefs()
	npMode := normalizeNextPromptEngineMode(prefs.NextPromptEngineMode)
	if npMode == "" {
		return p.ResolveAIAssistModel(ctx)
	}
	if npMode == AIAssistEngineBuiltin {
		return p.resolveBuiltinAIAssistModel(ctx)
	}
	if mode, _, _, modelID, displayName, active := p.activeCustomNextPromptConfig(); active {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_" + strings.ToUpper(mode),
			Name: displayName,
		}
	} else if mode != "" && mode != AIAssistEngineBuiltin {
		return AIAssistModelInfo{
			ID:   modelID,
			Enum: "CUSTOM_API_UNCONFIGURED",
			Name: displayName,
		}
	}
	return p.resolveBuiltinAIAssistModel(ctx)
}

// ResolveAIAssistFallbackModel picks a stronger non-Lite model (distinct from excludeEnum) for
// automatic retry when the primary Flash Lite model echoes untranslated input or outputs bad JSON.
func (p *Proxy) ResolveAIAssistFallbackModel(ctx context.Context, excludeEnum string) *AIAssistModelInfo {
	if strings.HasPrefix(excludeEnum, "CUSTOM_API") {
		return nil
	}
	if mode, _, _, _, _, _ := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		return nil
	}

	liveModels.mu.RLock()
	defer liveModels.mu.RUnlock()
	if len(liveModels.byID) > 0 {
		for _, cand := range preferredAIAssistFallbackModels {
			if cand.Enum == excludeEnum {
				continue
			}
			if opt, ok := liveModels.byID[strings.ToLower(cand.ID)]; ok && strings.TrimSpace(opt.Enum) != "" {
				if isUnavailableModelTag(opt.Tag) || opt.Enum == excludeEnum {
					continue
				}
				name := strings.TrimSpace(opt.Name)
				if name == "" {
					name = cand.Name
				}
				return &AIAssistModelInfo{
					ID:   opt.ID,
					Enum: opt.Enum,
					Name: name,
				}
			}
		}
	}
	for _, cand := range preferredAIAssistFallbackModels {
		if cand.Enum != excludeEnum {
			cp := cand
			return &cp
		}
	}
	return nil
}

func (p *Proxy) isBuiltinAIAssistCompatible() bool {
	if p == nil {
		return false
	}
	c := p.currentCompatibility(nil)
	if c == nil || !c.Checked {
		return true
	}
	for _, u := range c.Unavailable {
		if u == "ai_assist" {
			return false
		}
	}
	return true
}

// IsAIAssistAvailable reports whether AI Assist can execute model calls (either via a configured
// custom API Key or the connected language_server's GetModelResponse RPC).
func (p *Proxy) IsAIAssistAvailable() bool {
	if p == nil {
		return false
	}
	if mode, _, _, _, _, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		return active
	}
	return p.isBuiltinAIAssistCompatible()
}

// IsNextPromptAvailable reports whether Next-Prompt suggestions can execute model calls.
func (p *Proxy) IsNextPromptAvailable() bool {
	if p == nil {
		return false
	}
	npMode := normalizeNextPromptEngineMode(p.AIAssistPrefs().NextPromptEngineMode)
	if npMode == "" {
		return p.IsAIAssistAvailable()
	}
	if npMode == AIAssistEngineBuiltin {
		return p.isBuiltinAIAssistCompatible()
	}
	_, _, _, _, _, active := p.activeCustomNextPromptConfig()
	return active
}

// TestAIAssistConnection sends a minimal verification prompt through the currently selected engine.
func (p *Proxy) TestAIAssistConnection(ctx context.Context) (string, AIAssistModelInfo, error) {
	return p.TestAIAssistConnectionForLang(ctx, "", i18n.LangZh)
}

func (p *Proxy) TestAIAssistConnectionForLang(ctx context.Context, reqHost string, lang string) (string, AIAssistModelInfo, error) {
	if mode, _, baseURL, _, displayName, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		if err := p.validateAIAssistBaseURL(baseURL, reqHost, lang); err != nil {
			return "", AIAssistModelInfo{Name: displayName}, err
		}
		if !active {
			return "", AIAssistModelInfo{Name: displayName}, fmt.Errorf("%s", i18n.T14For(lang, "该域名尚未保存 API Key，请先填写有效的 API Key", "此網域尚未儲存 API Key，請先填寫有效的 API Key", "No saved API key for this host. Please enter a valid API key", "このホストの API Key が未保存です。有効な API Key を入力してください", "Bu ana bilgisayar için kayıtlı API Key yok. Lütfen geçerli bir API Key girin", "Chưa lưu API Key cho máy chủ này. Vui lòng nhập API Key hợp lệ", "이 호스트에 저장된 API 키가 없습니다. 유효한 API 키를 입력하세요", "Nenhuma chave de API salva para este host. Informe uma chave de API válida", "Для этого хоста нет сохранённого API-ключа. Введите действительный API-ключ", "No hay ninguna clave de API guardada para este host. Ingresa una clave de API válida", "Für diesen Host ist kein API-Schlüssel gespeichert. Bitte gib einen gültigen API-Schlüssel ein", "Aucune clé API enregistrée pour cet hôte. Veuillez saisir une clé API valide", "Belum ada API Key tersimpan untuk host ini. Masukkan API Key yang valid", "ยังไม่มี API Key ที่บันทึกไว้สำหรับโฮสต์นี้ กรุณากรอก API Key ที่ถูกต้อง"))
		}
	}
	return p.CallLSModelResponse(ctx, "Reply with the single word OK.", nil)
}

func (p *Proxy) TestNextPromptConnectionForLang(ctx context.Context, reqHost string, lang string) (string, AIAssistModelInfo, error) {
	if p == nil {
		return "", preferredAIAssistModels[0], fmt.Errorf("proxy is nil")
	}
	npMode := normalizeNextPromptEngineMode(p.AIAssistPrefs().NextPromptEngineMode)
	if npMode == "" {
		return p.TestAIAssistConnectionForLang(ctx, reqHost, lang)
	}
	if npMode == AIAssistEngineBuiltin {
		return p.callBuiltinLSModelResponse(ctx, "Reply with the single word OK.", nil)
	}
	if mode, _, baseURL, _, displayName, active := p.activeCustomNextPromptConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		if err := p.validateAIAssistBaseURL(baseURL, reqHost, lang); err != nil {
			return "", AIAssistModelInfo{Name: displayName}, err
		}
		if !active {
			return "", AIAssistModelInfo{Name: displayName}, fmt.Errorf("%s", i18n.T14For(lang, "该域名尚未保存 API Key，请先填写有效的 API Key", "此網域尚未儲存 API Key，請先填寫有效的 API Key", "No saved API key for this host. Please enter a valid API key", "このホストの API Key が未保存です。有効な API Key を入力してください", "Bu alan adı için kayıtlı API anahtarı yok. Lütfen geçerli bir API anahtarı girin", "Chưa lưu API Key cho máy chủ này. Vui lòng nhập API Key hợp lệ", "이 호스트에 저장된 API 키가 없습니다. 유효한 API 키를 입력하세요", "Nenhuma chave de API salva para este host. Informe uma chave de API válida", "Для этого хоста нет сохранённого API-ключа. Введите действительный API-ключ", "No hay ninguna clave de API guardada para este host. Ingresa una clave de API válida", "Für diesen Host ist kein API-Schlüssel gespeichert. Bitte gib einen gültigen API-Schlüssel ein", "Aucune clé API enregistrée pour cet hôte. Veuillez saisir une clé API valide", "Belum ada API Key tersimpan untuk host ini. Masukkan API Key yang valid", "ยังไม่มี API Key ที่บันทึกไว้สำหรับโฮสต์นี้ กรุณากรอก API Key ที่ถูกต้อง"))
		}
	}
	return p.CallNextPromptModelResponse(ctx, "Reply with the single word OK.")
}

func (p *Proxy) callBuiltinLSModelResponse(ctx context.Context, prompt string, modelOverride *AIAssistModelInfo) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}
	model := preferredAIAssistModels[0]
	if modelOverride != nil && strings.TrimSpace(modelOverride.Enum) != "" {
		model = *modelOverride
	} else {
		model = p.resolveBuiltinAIAssistModel(ctx)
	}

	if p != nil && p.lsModelResponseHook != nil {
		text, err := p.lsModelResponseHook(ctx, prompt, model.Enum)
		return strings.TrimSpace(text), model, err
	}

	if p == nil {
		return "", model, fmt.Errorf("proxy is nil")
	}

	select {
	case lsModelResponseSem <- struct{}{}:
		defer func() { <-lsModelResponseSem }()
	case <-ctx.Done():
		return "", model, ctx.Err()
	}

	reqBody := map[string]interface{}{
		"prompt": prompt,
		"model":  model.Enum,
	}
	// Antigravity 2.38.0+ added thinkingLevel (MINIMAL) alongside StreamModelResponse;
	// request MINIMAL thinking for lightweight stateless AI Assist calls to cut latency & quota.
	_, supportsV238ModelResp := p.hasUpstreamLSRPC("StreamModelResponse")
	if supportsV238ModelResp {
		reqBody["thinkingLevel"] = "GET_MODEL_RESPONSE_THINKING_LEVEL_MINIMAL"
	}
	rawResp, status, err := p.callUpstreamRPCLong(ctx, "GetModelResponse", reqBody)
	if err == nil && status == http.StatusBadRequest && supportsV238ModelResp {
		delete(reqBody, "thinkingLevel")
		rawResp, status, err = p.callUpstreamRPCLong(ctx, "GetModelResponse", reqBody)
	}
	if err != nil {
		return "", model, err
	}
	if status != http.StatusOK {
		return "", model, fmt.Errorf("GetModelResponse HTTP %d: %s", status, strings.TrimSpace(string(rawResp)))
	}

	var parsed struct {
		Response    string `json:"response"`
		ServedModel string `json:"servedModel"`
	}
	if err := json.Unmarshal(rawResp, &parsed); err != nil {
		return "", model, fmt.Errorf("parse GetModelResponse: %w", err)
	}
	if sm := strings.TrimSpace(parsed.ServedModel); sm != "" {
		model.ServedModel = sm
	}
	return strings.TrimSpace(parsed.Response), model, nil
}

// CallLSModelResponseStream streams deltas via Antigravity 2.38.0+ StreamModelResponse when available,
// falling back seamlessly to CallLSModelResponse on older versions or custom API Assist engines.
func (p *Proxy) CallLSModelResponseStream(
	ctx context.Context,
	prompt string,
	modelOverride *AIAssistModelInfo,
	onDelta func(textDelta, thinkingDelta string),
) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}

	// Custom API engines and test hooks use the non-streaming path and emit one delta.
	if p == nil || p.lsModelResponseHook != nil {
		text, info, err := p.CallLSModelResponse(ctx, prompt, modelOverride)
		if err == nil && text != "" && onDelta != nil {
			onDelta(text, "")
		}
		return text, info, err
	}
	if mode, _, _, _, _, _ := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
		text, info, err := p.CallLSModelResponse(ctx, prompt, modelOverride)
		if err == nil && text != "" && onDelta != nil {
			onDelta(text, "")
		}
		return text, info, err
	}
	if known, present := p.hasUpstreamLSRPC("StreamModelResponse"); known && !present {
		text, info, err := p.CallLSModelResponse(ctx, prompt, modelOverride)
		if err == nil && text != "" && onDelta != nil {
			onDelta(text, "")
		}
		return text, info, err
	}

	port, token := p.ActiveUpstream()
	if port <= 0 {
		return "", preferredAIAssistModels[0], fmt.Errorf("no active Antigravity upstream")
	}
	model := preferredAIAssistModels[0]
	if modelOverride != nil && strings.TrimSpace(modelOverride.Enum) != "" {
		model = *modelOverride
	} else {
		model = p.resolveBuiltinAIAssistModel(ctx)
	}

	var (
		fullText        strings.Builder
		fallbackToUnary bool
	)
	streamErr := func() error {
		select {
		case lsModelResponseSem <- struct{}{}:
			defer func() { <-lsModelResponseSem }()
		case <-ctx.Done():
			return ctx.Err()
		}

		payloadBytes, err := json.Marshal(map[string]interface{}{
			"prompt":        prompt,
			"model":         model.Enum,
			"thinkingLevel": "GET_MODEL_RESPONSE_THINKING_LEVEL_MINIMAL",
		})
		if err != nil {
			return err
		}

		// Frame as a Connect streaming request envelope (1-byte flags + 4-byte big-endian length + JSON).
		framed := make([]byte, 5+len(payloadBytes))
		framed[0] = 0
		binary.BigEndian.PutUint32(framed[1:5], uint32(len(payloadBytes)))
		copy(framed[5:], payloadBytes)

		streamURL := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/StreamModelResponse", port)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, streamURL, bytes.NewReader(framed))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/connect+json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
			req.Header.Set("x-antigravity-csrf-token", token)
		}

		client := p.longClient
		if client == nil {
			client = p.upstreamClient()
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotImplemented {
			fallbackToUnary = true
			return nil
		}
		if resp.StatusCode != http.StatusOK {
			errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return fmt.Errorf("StreamModelResponse HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
		}

		var hdr [5]byte
		for {
			_, rerr := io.ReadFull(resp.Body, hdr[:])
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return fmt.Errorf("read StreamModelResponse header: %w", rerr)
			}
			flags := hdr[0]
			frameLen := binary.BigEndian.Uint32(hdr[1:5])
			if frameLen > 16*1024*1024 {
				return fmt.Errorf("StreamModelResponse frame too large: %d", frameLen)
			}
			frame := make([]byte, frameLen)
			if frameLen > 0 {
				if _, rerr := io.ReadFull(resp.Body, frame); rerr != nil {
					return fmt.Errorf("read StreamModelResponse frame: %w", rerr)
				}
			}
			if flags&0x02 != 0 {
				// End-of-stream envelope; surface Connect error if present.
				var eos struct {
					Error *struct {
						Code    string `json:"code"`
						Message string `json:"message"`
					} `json:"error"`
				}
				if json.Unmarshal(frame, &eos) == nil && eos.Error != nil && (eos.Error.Message != "" || eos.Error.Code != "") {
					return fmt.Errorf("StreamModelResponse error (%s): %s", eos.Error.Code, eos.Error.Message)
				}
				break
			}
			var chunk struct {
				DeltaText     string `json:"deltaText"`
				DeltaThinking string `json:"deltaThinking"`
			}
			if json.Unmarshal(frame, &chunk) == nil {
				if chunk.DeltaText != "" {
					fullText.WriteString(chunk.DeltaText)
				}
				if (chunk.DeltaText != "" || chunk.DeltaThinking != "") && onDelta != nil {
					onDelta(chunk.DeltaText, chunk.DeltaThinking)
				}
			}
		}
		return nil
	}()
	if fallbackToUnary {
		// Older language_server without StreamModelResponse: fall back transparently after releasing semaphore.
		text, info, ferr := p.callBuiltinLSModelResponse(ctx, prompt, &model)
		if ferr == nil && text != "" && onDelta != nil {
			onDelta(text, "")
		}
		return text, info, ferr
	}
	return strings.TrimSpace(fullText.String()), model, streamErr
}

// CallLSModelResponse invokes either the configured custom AI Assist API (Gemini / OpenAI-compatible /
// Anthropic) or the local Antigravity language_server's stateless GetModelResponse RPC.
func (p *Proxy) CallLSModelResponse(ctx context.Context, prompt string, modelOverride *AIAssistModelInfo) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}

	if p != nil {
		if mode, apiKey, baseURL, modelID, displayName, active := p.activeCustomAIAssistConfig(); mode != "" && mode != AIAssistEngineBuiltin {
			customInfo := AIAssistModelInfo{
				ID:   modelID,
				Enum: "CUSTOM_API_" + strings.ToUpper(mode),
				Name: displayName,
			}
			if !active {
				return "", customInfo, fmt.Errorf("custom AI Assist API key is not configured")
			}
			if err := p.validateAIAssistBaseURL(baseURL, "", i18n.LangEn); err != nil {
				return "", customInfo, err
			}
			select {
			case customAIAssistSem <- struct{}{}:
				defer func() { <-customAIAssistSem }()
			case <-ctx.Done():
				return "", customInfo, ctx.Err()
			}
			reply, err := callCustomAIAssistEndpointWithClient(ctx, p.aiAssistHTTPClient(), mode, apiKey, baseURL, modelID, prompt)
			if err != nil {
				return "", customInfo, fmt.Errorf("%s", redactCustomAIAssistError(err, apiKey))
			}
			return strings.TrimSpace(reply), customInfo, nil
		}
	}

	return p.callBuiltinLSModelResponse(ctx, prompt, modelOverride)
}

// CallNextPromptModelResponse invokes the Next-Prompt suggestion model channel (which may inherit the
// translation engine, explicitly use Antigravity built-in Flash Lite, or use a dedicated custom API).
func (p *Proxy) CallNextPromptModelResponse(ctx context.Context, prompt string) (string, AIAssistModelInfo, error) {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "", preferredAIAssistModels[0], fmt.Errorf("empty prompt")
	}
	if p == nil {
		return "", preferredAIAssistModels[0], fmt.Errorf("proxy is nil")
	}
	npMode := normalizeNextPromptEngineMode(p.AIAssistPrefs().NextPromptEngineMode)
	if npMode == "" {
		return p.CallLSModelResponse(ctx, prompt, nil)
	}
	if npMode == AIAssistEngineBuiltin {
		return p.callBuiltinLSModelResponse(ctx, prompt, nil)
	}
	mode, apiKey, baseURL, modelID, displayName, active := p.activeCustomNextPromptConfig()
	customInfo := AIAssistModelInfo{
		ID:   modelID,
		Enum: "CUSTOM_API_" + strings.ToUpper(mode),
		Name: displayName,
	}
	if !active {
		return "", customInfo, fmt.Errorf("custom Next-Prompt API key is not configured")
	}
	if err := p.validateAIAssistBaseURL(baseURL, "", i18n.LangEn); err != nil {
		return "", customInfo, err
	}
	select {
	case customAIAssistSem <- struct{}{}:
		defer func() { <-customAIAssistSem }()
	case <-ctx.Done():
		return "", customInfo, ctx.Err()
	}
	reply, err := callCustomAIAssistEndpointWithClient(ctx, p.aiAssistHTTPClient(), mode, apiKey, baseURL, modelID, prompt)
	if err != nil {
		return "", customInfo, fmt.Errorf("%s", redactCustomAIAssistError(err, apiKey))
	}
	return strings.TrimSpace(reply), customInfo, nil
}

func resolveGeminiGenerateURL(baseURL, modelID string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://generativelanguage.googleapis.com"
	}
	cleanModel := strings.TrimPrefix(strings.TrimSpace(modelID), "models/")
	if strings.HasSuffix(trimmed, "/v1beta") || strings.HasSuffix(trimmed, "/v1") {
		return fmt.Sprintf("%s/models/%s:generateContent", trimmed, url.PathEscape(cleanModel))
	}
	return fmt.Sprintf("%s/v1beta/models/%s:generateContent", trimmed, url.PathEscape(cleanModel))
}

func resolveOpenAIChatCompletionsURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://api.openai.com/v1"
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/chat/completions") {
		return trimmed
	}
	// Providers like /v1, /v4 (Zhipu), /compatible-mode/v1 (DashScope), /api/paas/v4, /openai
	if trailingVersionRe.MatchString(lower) || strings.HasSuffix(lower, "/openai") {
		return trimmed + "/chat/completions"
	}
	return trimmed + "/v1/chat/completions"
}

func resolveAnthropicMessagesURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		trimmed = "https://api.anthropic.com"
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, "/messages") {
		return trimmed
	}
	if strings.HasSuffix(lower, "/v1") {
		return trimmed + "/messages"
	}
	return trimmed + "/v1/messages"
}

func truncateHTTPErrorSnippet(raw []byte, apiKey string) string {
	s := redactSensitiveForAI(string(raw))
	if k := strings.TrimSpace(apiKey); len(k) >= 6 {
		s = strings.ReplaceAll(s, k, "[REDACTED]")
	}
	runes := []rune(strings.TrimSpace(s))
	if len(runes) > 220 {
		return string(runes[:220]) + "..."
	}
	return string(runes)
}

func redactCustomAIAssistError(err error, apiKey string) string {
	if err == nil {
		return ""
	}
	msg := redactSensitiveForAI(err.Error())
	if k := strings.TrimSpace(apiKey); len(k) >= 6 {
		msg = strings.ReplaceAll(msg, k, "[REDACTED]")
	}
	runes := []rune(msg)
	if len(runes) > 300 {
		return string(runes[:300]) + "..."
	}
	return msg
}

func desiredAIAssistMaxTokens(prompt string) int {
	if len([]rune(prompt)) > 1500 {
		return 4096
	}
	return 2048
}

func isOpenAIReasoningFamily(modelID string) bool {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	// Strip vendor prefix if routed through OpenRouter (e.g. openai/o4-mini, openai/gpt-6-luna)
	if idx := strings.LastIndex(lower, "/"); idx >= 0 {
		lower = lower[idx+1:]
	}
	return strings.HasPrefix(lower, "o1") ||
		strings.HasPrefix(lower, "o3") ||
		strings.HasPrefix(lower, "o4") ||
		strings.HasPrefix(lower, "gpt-5") ||
		strings.HasPrefix(lower, "gpt-6") ||
		strings.Contains(lower, "reasoner")
}

func stripReasoningThinkTags(s string) string {
	if !strings.Contains(strings.ToLower(s), "<think>") {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(reThinkTag.ReplaceAllString(s, ""))
}

func extractOpenAIMessageText(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var asStr string
	if err := json.Unmarshal(trimmed, &asStr); err == nil {
		return stripReasoningThinkTags(asStr)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(trimmed, &parts); err == nil {
		var sb strings.Builder
		for _, part := range parts {
			if part.Type == "" || part.Type == "text" || part.Type == "output_text" {
				sb.WriteString(part.Text)
			}
		}
		return stripReasoningThinkTags(sb.String())
	}
	return ""
}

func callCustomAIAssistEndpoint(ctx context.Context, mode, apiKey, baseURL, modelID, prompt string) (string, error) {
	return callCustomAIAssistEndpointWithClient(ctx, customAIAssistClient, mode, apiKey, baseURL, modelID, prompt)
}

func callCustomAIAssistEndpointWithClient(ctx context.Context, client *http.Client, mode, apiKey, baseURL, modelID, prompt string) (string, error) {
	if client == nil {
		client = customAIAssistClient
	}
	maxTokens := desiredAIAssistMaxTokens(prompt)

	switch mode {
	case AIAssistEngineGemini:
		endpoint := resolveGeminiGenerateURL(baseURL, modelID)
		payload := map[string]interface{}{
			"contents": []map[string]interface{}{
				{
					"role": "user",
					"parts": []map[string]string{
						{"text": prompt},
					},
				},
			},
			"generationConfig": map[string]interface{}{
				"temperature":     0.2,
				"maxOutputTokens": maxTokens,
			},
		}
		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", apiKey)

		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return "", err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return "", fmt.Errorf("Gemini API HTTP %d: redirects are not allowed", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("Gemini API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes, apiKey))
		}
		var parsed struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("parse Gemini response: %w", err)
		}
		var sb strings.Builder
		if len(parsed.Candidates) > 0 {
			for _, part := range parsed.Candidates[0].Content.Parts {
				if part.Thought {
					continue
				}
				sb.WriteString(part.Text)
			}
		}
		out := strings.TrimSpace(sb.String())
		if out == "" {
			return "", fmt.Errorf("Gemini API returned empty content")
		}
		return out, nil

	case AIAssistEngineOpenAI:
		endpoint := resolveOpenAIChatCompletionsURL(baseURL)
		payload := map[string]interface{}{
			"model": modelID,
			"messages": []map[string]string{
				{"role": "user", "content": prompt},
			},
		}
		if isOpenAIReasoningFamily(modelID) {
			payload["max_completion_tokens"] = maxTokens
		} else {
			payload["temperature"] = 0.2
			payload["max_tokens"] = maxTokens
		}
		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}

		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return "", err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return "", fmt.Errorf("OpenAI API HTTP %d: redirects are not allowed", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("OpenAI API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes, apiKey))
		}
		var parsed struct {
			Choices []struct {
				Message struct {
					Content json.RawMessage `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("parse OpenAI response: %w", err)
		}
		if len(parsed.Choices) == 0 {
			return "", fmt.Errorf("OpenAI API returned empty choices")
		}
		out := extractOpenAIMessageText(parsed.Choices[0].Message.Content)
		if out == "" {
			return "", fmt.Errorf("OpenAI API returned empty content")
		}
		return out, nil

	case AIAssistEngineAnthropic:
		endpoint := resolveAnthropicMessagesURL(baseURL)
		payload := map[string]interface{}{
			"model":      modelID,
			"max_tokens": maxTokens,
			"messages": []map[string]string{
				{"role": "user", "content": prompt},
			},
		}
		bodyBytes, err := json.Marshal(payload)
		if err != nil {
			return "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")

		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		if err != nil {
			return "", err
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return "", fmt.Errorf("Anthropic API HTTP %d: redirects are not allowed", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("Anthropic API HTTP %d: %s", resp.StatusCode, truncateHTTPErrorSnippet(respBytes, apiKey))
		}
		var parsed struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("parse Anthropic response: %w", err)
		}
		var sb strings.Builder
		for _, block := range parsed.Content {
			if block.Type == "" || block.Type == "text" {
				sb.WriteString(block.Text)
			}
		}
		out := strings.TrimSpace(sb.String())
		if out == "" {
			return "", fmt.Errorf("Anthropic API returned empty content")
		}
		return out, nil
	}

	return "", fmt.Errorf("unsupported AI Assist engine mode: %s", mode)
}
