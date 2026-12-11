package auth

import (
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"antigravity-mobile/internal/i18n"

	"github.com/skip2/go-qrcode"
)

var consoleMu sync.Mutex

type synchronizedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (sw *synchronizedWriter) Write(p []byte) (n int, err error) {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return sw.w.Write(p)
}

// InitConsoleSync configures the standard logger to synchronize with terminal QR code output,
// preventing concurrent background log messages from tearing or cutting into the QR code.
// On Windows, it also switches console code page to UTF-8 and enables virtual terminal processing.
func InitConsoleSync() {
	initConsoleOS()
	log.SetFlags(log.Ltime)
	cur := log.Writer()
	log.SetOutput(&synchronizedWriter{
		mu: &consoleMu,
		w:  cur,
	})
}

// ConsoleLock acquires the console lock to safely print uninterrupted text.
func ConsoleLock() func() {
	consoleMu.Lock()
	return consoleMu.Unlock
}

const DefaultDomainSuffix = ".jiuge.space"

var (
	defaultE2EEPubMu  sync.RWMutex
	defaultE2EEPubKey string

	customRelayHostsMu sync.RWMutex
	customRelayHosts   = map[string]bool{}
)

// RegisterRelayHost records a custom BYO-Relay hostname so QR banners render E2EE labels accurately.
func RegisterRelayHost(host string) {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return
	}
	customRelayHostsMu.Lock()
	customRelayHosts[h] = true
	customRelayHostsMu.Unlock()
}

// SetDefaultE2EEPubKey registers the gateway's P-256 public key so generated pairing QR URIs embed `&pk=...`.
func SetDefaultE2EEPubKey(pubB64 string) {
	defaultE2EEPubMu.Lock()
	defer defaultE2EEPubMu.Unlock()
	defaultE2EEPubKey = strings.TrimSpace(pubB64)
}

func getDefaultE2EEPubKey() string {
	defaultE2EEPubMu.RLock()
	defer defaultE2EEPubMu.RUnlock()
	return defaultE2EEPubKey
}

// CompressHost strips the default domain suffix (e.g. .jiuge.space) from the host if present,
// reducing QR code density and avoiding direct exposure of the apex domain in URIs.
func CompressHost(h string) string {
	clean := strings.TrimSpace(h)
	lower := strings.ToLower(clean)
	for _, suffix := range []string{DefaultDomainSuffix, ".mgy.jiuge.space"} {
		if strings.HasSuffix(lower, suffix) && len(clean) > len(suffix) {
			prefix := clean[:len(clean)-len(suffix)]
			// Only compress if the prefix does NOT contain any dots (i.e. single-level subdomain like "825a5a50").
			if !strings.Contains(prefix, ".") {
				return prefix
			}
		}
	}
	return clean
}

// ExpandHost restores the default domain suffix if host is a compressed subdomain without dots.
func ExpandHost(h string) string {
	clean := strings.TrimSpace(h)
	if clean != "" && !strings.Contains(clean, ".") && !strings.Contains(clean, ":") && strings.ToLower(clean) != "localhost" {
		return clean + DefaultDomainSuffix
	}
	return clean
}

// MultiHostPairingParams specifies parameters for generating multi-endpoint pairing URIs.
type MultiHostPairingParams struct {
	PrimaryHost string
	Port        int
	Code        string
	SSL         bool
	LANHost     string
	LANPort     int
	DDNSHost    string
	RelayHost   string
	E2EEPubKey  string
}

// GenerateMultiHostPairingURI formats the pairing URI according to the agy:// schema specification
// embedding candidate network endpoints in standardized order:
// code, host (public/primary), lan (local), platform, followed by port/ssl only if non-default.
func GenerateMultiHostPairingURI(p MultiHostPairingParams) string {
	cleanHost := strings.TrimSpace(p.PrimaryHost)
	if cleanHost == "" {
		cleanHost = "127.0.0.1"
	}

	displayHost := CompressHost(cleanHost)

	type paramItem struct {
		key   string
		value string
	}

	var items []paramItem
	// 1. code
	items = append(items, paramItem{"code", p.Code})
	// 2. host (public / primary)
	items = append(items, paramItem{"host", displayHost})
	// 3. lan (host局域网, if present and distinct from primary host)
	if lan := strings.TrimSpace(p.LANHost); lan != "" && (lan != cleanHost || strings.Contains(cleanHost, ":")) {
		items = append(items, paramItem{"lan", lan})
		if p.SSL && p.LANPort > 0 && p.LANPort != 58900 {
			items = append(items, paramItem{"lan_port", fmt.Sprintf("%d", p.LANPort)})
		}
	}
	// 4. port (omitted if default 443)
	if p.Port != 0 && p.Port != 443 {
		items = append(items, paramItem{"port", fmt.Sprintf("%d", p.Port)})
	}
	// 5. ssl (omitted if default: public 443 is SSL=1, non-443 is SSL=0)
	if !p.SSL && p.Port == 443 {
		items = append(items, paramItem{"ssl", "0"})
	} else if p.SSL && p.Port != 443 {
		items = append(items, paramItem{"ssl", "1"})
	}
	// 6. platform
	items = append(items, paramItem{"platform", runtime.GOOS})

	// Optional endpoints
	if ddns := strings.TrimSpace(p.DDNSHost); ddns != "" && ddns != cleanHost {
		items = append(items, paramItem{"ddns", ddns})
	}
	if relay := strings.TrimSpace(p.RelayHost); relay != "" && relay != cleanHost {
		items = append(items, paramItem{"relay", relay})
	}
	pk := strings.TrimSpace(p.E2EEPubKey)
	if pk == "" {
		pk = getDefaultE2EEPubKey()
	}
	if pk != "" {
		items = append(items, paramItem{"pk", pk})
	}

	var pairs []string
	for _, it := range items {
		pairs = append(pairs, fmt.Sprintf("%s=%s", url.QueryEscape(it.key), url.QueryEscape(it.value)))
	}

	return fmt.Sprintf("agy://pair?%s", strings.Join(pairs, "&"))
}

// GeneratePairingURI formats the pairing URI according to the agy:// schema specification.
// Format: agy://pair?code=<PAIRING_CODE>&host=<HOST>&port=<PORT>&ssl=1&platform=<PLATFORM>
func GeneratePairingURI(host string, port int, code string, ssl bool) string {
	return GenerateMultiHostPairingURI(MultiHostPairingParams{
		PrimaryHost: host,
		Port:        port,
		Code:        code,
		SSL:         ssl,
	})
}

// BuildMultiHostPairingParams constructs MultiHostPairingParams by automatically classifying
// candidate network endpoints (LAN IPv4, DDNS, Cloud Relay) from primaryHost and extraHosts.
func BuildMultiHostPairingParams(primaryHost string, port int, code string, ssl bool, extraHosts ...string) MultiHostPairingParams {
	var lanHost, ddnsHost, relayHost string

	isPrivateIPv4 := func(ipStr string) bool {
		if strings.HasPrefix(ipStr, "192.168.") || strings.HasPrefix(ipStr, "10.") {
			return true
		}
		if strings.HasPrefix(ipStr, "172.") {
			parts := strings.Split(ipStr, ".")
			if len(parts) >= 2 {
				if n, err := strconv.Atoi(parts[1]); err == nil && n >= 16 && n <= 31 {
					return true
				}
			}
		}
		return false
	}

	classifyHost := func(h string) {
		h = strings.TrimSpace(h)
		if h == "" || h == "127.0.0.1" || h == "localhost" || strings.Contains(h, ":") {
			return
		}
		if strings.Count(h, ".") == 3 && !strings.ContainsAny(h, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			if isPrivateIPv4(h) {
				if lanHost == "" {
					lanHost = h
				}
			} else {
				// Only treat routable public IPv4 as relayHost, skip Fake-IP (198.18.x.x) and APIPA (169.254.x.x)
				if !strings.HasPrefix(h, "198.18.") && !strings.HasPrefix(h, "198.19.") &&
					!strings.HasPrefix(h, "169.254.") && !strings.HasPrefix(h, "127.") {
					if relayHost == "" {
						relayHost = h
					}
				}
			}
		} else {
			if ddnsHost == "" {
				ddnsHost = h
			}
		}
	}

	classifyHost(primaryHost)
	for _, eh := range extraHosts {
		classifyHost(eh)
	}

	return MultiHostPairingParams{
		PrimaryHost: primaryHost,
		Port:        port,
		Code:        code,
		SSL:         ssl,
		LANHost:     lanHost,
		DDNSHost:    ddnsHost,
		RelayHost:   relayHost,
	}
}

func qrSupportsANSI() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
		return false
	}
	return consoleSupportsANSI()
}

// isLegacyCJKConsoleFontName reports whether a Windows conhost.exe font face name
// is a legacy CJK or raster font (such as NSimSun / 新宋体) whose U+2584 ('▄') glyph
// is double-width or leaves a 1px descender hairline.
func isLegacyCJKConsoleFontName(face string) bool {
	trimmed := strings.TrimSpace(face)
	if trimmed == "" {
		// Legacy Raster Fonts report an empty face name in CONSOLE_FONT_INFOEX.
		return true
	}
	lower := strings.ToLower(trimmed)
	for _, needle := range []string{
		"nsimsun", "simsun", "新宋体", "宋体",
		"ms gothic", "ｍｓ ゴシック",
		"mingliu", "細明體", "细明体",
		"gulimche", "굴림체",
		"terminal",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// renderTerminalQRCode renders qr as compact half-height terminal output using only
// ASCII space (' ') and LOWER HALF BLOCK ('▄', U+2584) with explicit ANSI black/bright-white
// foreground and background colors.
//
// go-qrcode's ToSmallString emits UPPER HALF BLOCK ('▀', U+2580), which is absent from the
// GBK charset and therefore missing from Simplified Chinese Windows' legacy conhost.exe
// default font (NSimSun / 新宋体), turning ~25% of modules and the entire bottom border into
// hollow missing-glyph boxes ('▯') and making the QR code unscannable. Using '▄' (present
// in GBK / NSimSun) with inverted ANSI colors eliminates '▀' completely while also ensuring
// high-contrast black-on-white rendering on both dark and light terminal themes.
//
// Crucially, under UTF-8 (CP65001) on Windows conhost.exe with NSimSun, '▄' advances 1 cell
// logically while its GBK glyph paints 2 cells wide. If a trailing space cell (' ') shares
// the same TextAttribute (or background color) as the preceding '▄', GdiEngine merges them
// into one ExtTextOutW run and the wide '▄' bleeds 1 full module right, erasing the right
// edge of all three finder patterns and leaking black dots into the quiet zone. Giving WW/BB
// space cells strictly distinct foreground (and on Windows, 1/255-distinct TrueColor
// background) forces a new ExtTextOutW(ETO_OPAQUE) run so the adjacent cell cleanly clips
// any horizontal glyph overflow.
func renderTerminalQRCode(qr *qrcode.QRCode) string {
	if qr == nil {
		return ""
	}
	if !qrSupportsANSI() {
		return qr.ToSmallString(false)
	}
	return renderANSIHalfBlockQR(qr.Bitmap())
}

type qrANSIPalette struct {
	ww string // white top + white bottom (' ')
	bb string // black top + black bottom (' ')
	bw string // black top + white bottom ('▄')
	wb string // white top + black bottom ('▄')
}

var (
	// Standard 16-color palette (POSIX / macOS Terminal.app / Linux TTY safe):
	// explicit fg on space states prevents inheriting the preceding '▄' cell's fg.
	qrPalette16 = qrANSIPalette{
		ww: "\x1b[107;97m",
		bb: "\x1b[40;30m",
		bw: "\x1b[40;97m",
		wb: "\x1b[107;30m",
	}

	// Windows TrueColor distinct-background palette (Win10 1703+ / Win11 conhost.exe & WT):
	// space states use a 1/255-distinct background RGB (#FEFEFE vs #FFFFFF, #010101 vs #000000)
	// AND distinct foreground RGB, guaranteeing conhost GdiEngine splits ExtTextOutW runs
	// even under background-only blank-space coalescing while rendering uniform pure B/W.
	qrPaletteDistinctSpaceBG = qrANSIPalette{
		ww: "\x1b[48;2;254;254;254;38;2;255;255;255m",
		bb: "\x1b[48;2;1;1;1;38;2;0;0;0m",
		bw: "\x1b[48;2;0;0;0;38;2;255;255;255m",
		wb: "\x1b[48;2;255;255;255;38;2;0;0;0m",
	}
)

func renderANSIHalfBlockQR(bits [][]bool) string {
	return renderANSIHalfBlockQRWithPalette(bits, consoleUsesDistinctSpaceBG())
}

func renderANSIHalfBlockQRWithPalette(bits [][]bool, distinctSpaceBG bool) string {
	if len(bits) == 0 {
		return ""
	}
	const sgrReset = "\x1b[0m"
	pal := qrPalette16
	if distinctSpaceBG {
		pal = qrPaletteDistinctSpaceBG
	}

	var b strings.Builder
	for y := 0; y < len(bits); y += 2 {
		topRow := bits[y]
		var botRow []bool
		if y+1 < len(bits) {
			botRow = bits[y+1]
		}

		lastSGR := ""
		for x := range topRow {
			topBlack := topRow[x]
			botBlack := false // odd final row pairs with white quiet-zone padding
			if x < len(botRow) {
				botBlack = botRow[x]
			}

			var sgr, ch string
			switch {
			case !topBlack && !botBlack:
				sgr, ch = pal.ww, " "
			case topBlack && botBlack:
				sgr, ch = pal.bb, " "
			case topBlack && !botBlack:
				sgr, ch = pal.bw, "▄"
			default: // !topBlack && botBlack
				sgr, ch = pal.wb, "▄"
			}

			if sgr != lastSGR {
				b.WriteString(sgr)
				lastSGR = sgr
			}
			b.WriteString(ch)
		}
		if lastSGR != "" {
			b.WriteString(sgrReset)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// FormatPairingQRCode renders the complete pairing banner, ANSI QR code, and URI instructions
// into a single formatted string.
func FormatPairingQRCode(primaryHost string, port int, code string, ssl bool, extraHosts ...string) string {
	params := BuildMultiHostPairingParams(primaryHost, port, code, ssl, extraHosts...)
	uri := GenerateMultiHostPairingURI(params)

	var b strings.Builder

	qr, err := qrcode.New(uri, qrcode.Medium)
	if err != nil {
		fmt.Fprintf(&b, i18n.T20(
			"\n⚠️  无法生成配对二维码: %v\n🔗 配对链接: %s\n\n",
			"\n⚠️  無法產生配對 QR Code: %v\n🔗 配對連結: %s\n\n",
			"\n⚠️  Failed to generate pairing QR code: %v\n🔗 Pairing URL: %s\n\n",
			"\n⚠️  ペアリング QR コードの生成に失敗しました: %v\n🔗 ペアリング URL: %s\n\n",
			"\n⚠️  Eşleştirme QR kodu oluşturulamadı: %v\n🔗 Eşleştirme URL'si: %s\n\n",
			"\n⚠️  Không thể tạo mã QR ghép nối: %v\n🔗 Liên kết ghép nối: %s\n\n",
			"\n⚠️  페어링 QR 코드를 생성하지 못했어요: %v\n🔗 페어링 URL: %s\n\n",
			"\n⚠️  Não foi possível gerar o QR code de pareamento: %v\n🔗 URL de pareamento: %s\n\n",
			"\n⚠️  Не удалось создать QR-код для сопряжения: %v\n🔗 Ссылка сопряжения: %s\n\n",
			"\n⚠️  No se pudo generar el código QR de vinculación: %v\n🔗 URL de vinculación: %s\n\n",
			"\n⚠️  Kopplungs-QR-Code konnte nicht erstellt werden: %v\n🔗 Kopplungs-URL: %s\n\n",
			"\n⚠️  Impossible de générer le QR code d'appairage : %v\n🔗 Lien d'appairage : %s\n\n",
			"\n⚠️  Gagal membuat kode QR pemasangan: %v\n🔗 URL pemasangan: %s\n\n",
			"\n⚠️  สร้างคิวอาร์โค้ดสำหรับจับคู่ไม่สำเร็จ: %v\n🔗 ลิงก์จับคู่: %s\n\n",
			"\n⚠️  Impossibile generare il codice QR di associazione: %v\n🔗 URL di associazione: %s\n\n",
			"\n⚠️  Nie udało się wygenerować kodu QR parowania: %v\n🔗 Link parowania: %s\n\n",
			"\n⚠️  فشل إنشاء رمز QR للإقران: %v\n🔗 رابط الإقران: %s\n\n",
			"\n⚠️  Не вдалося згенерувати QR-код сполучення: %v\n🔗 Посилання сполучення: %s\n\n",
			"\n⚠️  יצירת קוד ה-QR לצימוד נכשלה: %v\n🔗 כתובת צימוד: %s\n\n",
			"\n⚠️  Gagal menjana kod QR padanan: %v\n🔗 URL Padanan: %s\n\n",
		), err, uri)
		return b.String()
	}

	b.WriteString(i18n.T20(
		"\n  📱 Multigravity 客户端扫码一键配对 (5分钟内有效)\n",
		"\n  📱 Multigravity 用戶端掃碼一鍵配對 (5 分鐘內有效)\n",
		"\n  📱 Multigravity Mobile One-Tap Pairing (Valid for 5 mins)\n",
		"\n  📱 Multigravity モバイルワンタップペアリング (5分間有効)\n",
		"\n  📱 Multigravity Mobil Tek Dokunuşla Eşleştirme (5 dakika geçerli)\n",
		"\n  📱 Ghép nối một chạm ứng dụng Multigravity (Có hiệu lực 5 phút)\n",
		"\n  📱 Multigravity 모바일 원탭 페어링 (5분간 유효)\n",
		"\n  📱 Pareamento com um toque no app Multigravity (Válido por 5 min)\n",
		"\n  📱 Быстрое сопряжение в приложении Multigravity (действует 5 мин)\n",
		"\n  📱 Vinculación rápida en la app Multigravity (válido por 5 min)\n",
		"\n  📱 Multigravity Mobile One-Tap-Kopplung (5 Min. gültig)\n",
		"\n  📱 Appairage mobile Multigravity en un scan (valide 5 min)\n",
		"\n  📱 Pemasangan sekali ketuk Multigravity Mobile (berlaku 5 menit)\n",
		"\n  📱 จับคู่แอป Multigravity บนมือถือทันที (ใช้ได้ 5 นาที)\n",
		"\n  📱 Associazione rapida mobile Multigravity (valido per 5 min)\n",
		"\n  📱 Szybkie parowanie mobilne Multigravity (ważne 5 min)\n",
		"\n  📱 إقران Multigravity السريع للجوال (صالح لمدة 5 دقائق)\n",
		"\n  📱 Швидке сполучення з мобільним застосунком Multigravity (діє 5 хв)\n",
		"\n  📱 צימוד מהיר לנייד של Multigravity (בתוקף ל-5 דקות)\n",
		"\n  📱 Padanan Sekali Ketik Mudah Alih Multigravity (Sah selama 5 min)\n",
	))
	qrStr := renderTerminalQRCode(qr)
	b.WriteString(qrStr)
	if !strings.HasSuffix(qrStr, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(i18n.T20(
		"  请使用 Multigravity 手机客户端扫描上方二维码\n",
		"  請使用 Multigravity 手機用戶端掃描上方 QR Code\n",
		"  Scan the QR code above using Multigravity mobile app\n",
		"  Multigravity モバイルアプリで上の QR コードをスキャンしてください\n",
		"  Multigravity mobil uygulamasıyla yukarıdaki QR kodu tarayın\n",
		"  Dùng ứng dụng di động Multigravity để quét mã QR ở trên\n",
		"  Multigravity 모바일 앱으로 위 QR 코드를 스캔해 주세요\n",
		"  Escaneie o QR code acima usando o app móvel Multigravity\n",
		"  Отсканируйте QR-код выше в мобильном приложении Multigravity\n",
		"  Escanea el código QR de arriba con la app móvil Multigravity\n",
		"  Scanne den QR-Code oben mit der Multigravity-App\n",
		"  Scannez le QR code ci-dessus avec l'application mobile Multigravity\n",
		"  Pindai kode QR di atas dengan aplikasi mobile Multigravity\n",
		"  สแกนคิวอาร์โค้ดด้านบนด้วยแอป Multigravity บนมือถือ\n",
		"  Scansiona il codice QR qui sopra con l'app mobile Multigravity\n",
		"  Zeskanuj powyższy kod QR w aplikacji mobilnej Multigravity\n",
		"  امسح رمز QR أعلاه باستخدام تطبيق Multigravity على الجوال\n",
		"  Відскануйте QR-код вище в мобільному застосунку Multigravity\n",
		"  סרוק את קוד ה-QR למעלה באמצעות אפליקציית Multigravity לנייד\n",
		"  Imbas kod QR di atas menggunakan apl mudah alih Multigravity\n",
	))
	b.WriteString(terminalQRRescueTip())

	if ssl || (strings.Contains(primaryHost, ".") && strings.ContainsAny(primaryHost, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")) {
		if isRelayDomainLabel(primaryHost) {
			b.WriteString(i18n.T20(
				"  🔐 E2EE 端到端加密专属通道已就绪\n",
				"  🔐 E2EE 端對端加密專屬通道已就緒\n",
				"  🔐 E2EE exclusive HTTPS relay ready\n",
				"  🔐 E2EE エンドツーエンド暗号化リレー準備完了\n",
				"  🔐 E2EE özel HTTPS Relay hazır\n",
				"  🔐 Kênh relay HTTPS mã hóa đầu cuối (E2EE) riêng đã sẵn sàng\n",
				"  🔐 E2EE 전용 HTTPS 릴레이가 준비되었어요\n",
				"  🔐 Relay HTTPS exclusivo com E2EE pronto\n",
				"  🔐 Выделенный E2EE HTTPS-релей готов\n",
				"  🔐 Relay HTTPS exclusivo con cifrado E2EE listo\n",
				"  🔐 Dediziertes E2EE-HTTPS-Relay bereit\n",
				"  🔐 Relay HTTPS dédié chiffré de bout en bout (E2EE) prêt\n",
				"  🔐 Relay HTTPS E2EE khusus siap digunakan\n",
				"  🔐 Relay HTTPS แบบเข้ารหัสต้นทางถึงปลายทาง (E2EE) พร้อมใช้งานแล้ว\n",
				"  🔐 Relay HTTPS dedicato con crittografia E2EE pronto\n",
				"  🔐 Dedykowany Relay HTTPS z szyfrowaniem E2EE jest gotowy\n",
				"  🔐 Relay مشفّر E2EE عبر HTTPS المخصص جاهز\n",
				"  🔐 Виділений HTTPS-релей із наскрізним шифруванням (E2EE) готовий\n",
				"  🔐 ממסר HTTPS ייעודי עם הצפנה מקצה לקצה (E2EE) מוכן\n",
				"  🔐 Relay HTTPS eksklusif E2EE sedia digunakan\n",
			))
			if portalURL := officialRelayPortalURLFromHost(primaryHost); portalURL != "" {
				fmt.Fprintf(&b, i18n.T20(
					"  🌐 专属公网域名: %s (PC/手机浏览器直达，切节点免重配)\n",
					"  🌐 專屬公網網域: %s (PC/手機瀏覽器直達，切節點免重配)\n",
					"  🌐 Dedicated Web URL: %s (PC/Mobile browser, survives node switches)\n",
					"  🌐 専用 Web URL: %s (PC/スマホブラウザ直通・ノード切替時も再ペアリング不要)\n",
					"  🌐 Özel Web URL: %s (PC/Mobil tarayıcı, düğüm değişiminde yeniden eşleştirme gerekmez)\n",
					"  🌐 URL Web riêng: %s (Trình duyệt PC/di động, giữ kết nối khi đổi node)\n",
					"  🌐 전용 웹 URL: %s (PC/모바일 브라우저 접속, 노드 전환 시 재페어링 불필요)\n",
					"  🌐 URL Web dedicada: %s (Navegador PC/móvel, mantém ao trocar de nó)\n",
					"  🌐 Выделенный веб-адрес: %s (браузер ПК/телефона, сохраняется при смене узла)\n",
					"  🌐 URL web dedicada: %s (navegador PC/móvil, persiste al cambiar de nodo)\n",
					"  🌐 Dedizierte Web-URL: %s (PC-/Mobilbrowser, bleibt bei Knotenwechsel erhalten)\n",
					"  🌐 URL Web dédiée : %s (navigateur PC/mobile, survit aux changements de nœud)\n",
					"  🌐 URL Web khusus: %s (browser PC/ponsel, tetap terhubung saat ganti node)\n",
					"  🌐 URL เว็บเฉพาะ: %s (เบราว์เซอร์ PC/มือถือ ไม่ต้องจับคู่ใหม่เมื่อสลับโหนด)\n",
					"  🌐 URL Web dedicato: %s (browser PC/mobile, resta valido al cambio nodo)\n",
					"  🌐 Dedykowany adres Web: %s (przeglądarka PC/mobilna, działa po zmianie węzła)\n",
					"  🌐 رابط الويب المخصص: %s (متصفح الحاسوب/الجوال، يستمر عبر تبديل العقد)\n",
					"  🌐 Виділений веб-URL: %s (браузер ПК/мобільного, працює після зміни вузла)\n",
					"  🌐 כתובת אינטרנט ייעודית: %s (דפדפן מחשב/נייד, נשמרת גם בהחלפת צמתים)\n",
					"  🌐 URL Web Khusus: %s (Pelayar PC/mudah alih, kekal aktif apabila nod bertukar)\n",
				), portalURL)
			}
		} else if isManagedCloudflareDomain(primaryHost) {
			b.WriteString(i18n.T20(
				"  ☁️  Cloudflare 专属域名已就绪\n",
				"  ☁️  Cloudflare 專屬網域已就緒\n",
				"  ☁️  Cloudflare exclusive HTTPS domain ready\n",
				"  ☁️  Cloudflare 専用 HTTPS ドメイン準備完了\n",
				"  ☁️  Cloudflare özel HTTPS alan adı hazır\n",
				"  ☁️  Tên miền HTTPS riêng của Cloudflare đã sẵn sàng\n",
				"  ☁️  Cloudflare 전용 HTTPS 도메인이 준비되었어요\n",
				"  ☁️  Domínio HTTPS exclusivo da Cloudflare pronto\n",
				"  ☁️  Выделенный HTTPS-домен Cloudflare готов\n",
				"  ☁️  Dominio HTTPS exclusivo de Cloudflare listo\n",
				"  ☁️  Dedizierte Cloudflare-HTTPS-Domain bereit\n",
				"  ☁️  Domaine HTTPS Cloudflare dédié prêt\n",
				"  ☁️  Domain HTTPS Cloudflare khusus siap digunakan\n",
				"  ☁️  โดเมน HTTPS เฉพาะของ Cloudflare พร้อมใช้งานแล้ว\n",
				"  ☁️  Dominio HTTPS Cloudflare dedicato pronto\n",
				"  ☁️  Dedykowana domena HTTPS Cloudflare jest gotowa\n",
				"  ☁️  نطاق Cloudflare HTTPS المخصص جاهز\n",
				"  ☁️  Виділений HTTPS-домен Cloudflare готовий\n",
				"  ☁️  דומיין HTTPS ייעודי של Cloudflare מוכן\n",
				"  ☁️  Domain HTTPS eksklusif Cloudflare sedia digunakan\n",
			))
		} else {
			customURL := formatPairingDisplayURL(primaryHost, port, true)
			fmt.Fprintf(&b, i18n.T20(
				"  🌐 自定义 HTTPS 域名已就绪: %s\n",
				"  🌐 自訂 HTTPS 網域已就緒: %s\n",
				"  🌐 Custom HTTPS domain ready: %s\n",
				"  🌐 カスタム HTTPS ドメイン準備完了: %s\n",
				"  🌐 Özel HTTPS alan adı hazır: %s\n",
				"  🌐 Tên miền HTTPS tùy chỉnh đã sẵn sàng: %s\n",
				"  🌐 사용자 지정 HTTPS 도메인이 준비되었어요: %s\n",
				"  🌐 Domínio HTTPS personalizado pronto: %s\n",
				"  🌐 Пользовательский HTTPS-домен готов: %s\n",
				"  🌐 Dominio HTTPS personalizado listo: %s\n",
				"  🌐 Benutzerdefinierte HTTPS-Domain bereit: %s\n",
				"  🌐 Domaine HTTPS personnalisé prêt : %s\n",
				"  🌐 Domain HTTPS kustom siap digunakan: %s\n",
				"  🌐 โดเมน HTTPS แบบกำหนดเองพร้อมใช้งานแล้ว: %s\n",
				"  🌐 Dominio HTTPS personalizzato pronto: %s\n",
				"  🌐 Własna domena HTTPS jest gotowa: %s\n",
				"  🌐 نطاق HTTPS المخصص جاهز: %s\n",
				"  🌐 Власний HTTPS-домен готовий: %s\n",
				"  🌐 דומיין HTTPS מותאם אישית מוכן: %s\n",
				"  🌐 Domain HTTPS tersuai sedia digunakan: %s\n",
			), customURL)
		}
	} else {
		scheme := "http://"
		if ssl {
			scheme = "https://"
		}
		if port != 80 && port != 443 && port != 0 {
			fmt.Fprintf(&b, i18n.T20("  🌐 访问地址: %s%s:%d\n", "  🌐 存取位址: %s%s:%d\n", "  🌐 Access URL: %s%s:%d\n", "  🌐 アクセス URL: %s%s:%d\n", "  🌐 Erişim URL'si: %s%s:%d\n", "  🌐 Địa chỉ truy cập: %s%s:%d\n", "  🌐 액세스 URL: %s%s:%d\n", "  🌐 URL de acesso: %s%s:%d\n", "  🌐 Адрес доступа: %s%s:%d\n", "  🌐 URL de acceso: %s%s:%d\n", "  🌐 Zugriffs-URL: %s%s:%d\n", "  🌐 URL d'accès : %s%s:%d\n", "  🌐 URL akses: %s%s:%d\n", "  🌐 URL เข้าถึง: %s%s:%d\n", "  🌐 URL di accesso: %s%s:%d\n", "  🌐 Adres dostępu: %s%s:%d\n", "  🌐 رابط الوصول: %s%s:%d\n", "  🌐 Адреса доступу: %s%s:%d\n", "  🌐 כתובת גישה: %s%s:%d\n", "  🌐 URL Akses: %s%s:%d\n"), scheme, primaryHost, port)
		} else {
			fmt.Fprintf(&b, i18n.T20("  🌐 访问地址: %s%s\n", "  🌐 存取位址: %s%s\n", "  🌐 Access URL: %s%s\n", "  🌐 アクセス URL: %s%s\n", "  🌐 Erişim URL'si: %s%s\n", "  🌐 Địa chỉ truy cập: %s%s\n", "  🌐 액세스 URL: %s%s\n", "  🌐 URL de acesso: %s%s\n", "  🌐 Адрес доступа: %s%s\n", "  🌐 URL de acceso: %s%s\n", "  🌐 Zugriffs-URL: %s%s\n", "  🌐 URL d'accès : %s%s\n", "  🌐 URL akses: %s%s\n", "  🌐 URL เข้าถึง: %s%s\n", "  🌐 URL di accesso: %s%s\n", "  🌐 Adres dostępu: %s%s\n", "  🌐 رابط الوصول: %s%s\n", "  🌐 Адреса доступу: %s%s\n", "  🌐 כתובת גישה: %s%s\n", "  🌐 URL Akses: %s%s\n"), scheme, primaryHost)
		}
	}

	fmt.Fprintf(&b, i18n.T20("  🔗 配对 URI: %s\n\n", "  🔗 配對 URI: %s\n\n", "  🔗 Pairing URI: %s\n\n", "  🔗 ペアリング URI: %s\n\n", "  🔗 Eşleştirme URI: %s\n\n", "  🔗 URI ghép nối: %s\n\n", "  🔗 페어링 URI: %s\n\n", "  🔗 URI de pareamento: %s\n\n", "  🔗 URI сопряжения: %s\n\n", "  🔗 URI de vinculación: %s\n\n", "  🔗 Kopplungs-URI: %s\n\n", "  🔗 URI d'appairage : %s\n\n", "  🔗 URI pemasangan: %s\n\n", "  🔗 URI จับคู่: %s\n\n", "  🔗 URI di associazione: %s\n\n", "  🔗 URI parowania: %s\n\n", "  🔗 Pairing URI: %s\n\n", "  🔗 URI сполучення: %s\n\n", "  🔗 URI לצימוד: %s\n\n", "  🔗 URI Padanan: %s\n\n"), uri)
	return b.String()
}

// PrintPairingQRCode generates and renders an ANSI QR code to stdout encoding all candidate
// network endpoints (e.g. Cloudflare, LAN IPv4), and displays informative pairing instructions.
// It executes atomically under console synchronization to prevent concurrent log statements from corrupting the QR code.
func PrintPairingQRCode(primaryHost string, port int, code string, ssl bool, extraHosts ...string) {
	output := FormatPairingQRCode(primaryHost, port, code, ssl, extraHosts...)

	consoleMu.Lock()
	defer consoleMu.Unlock()

	_, _ = os.Stdout.WriteString(output)
}

// GenerateMultiHostQRCodePNG generates a PNG byte slice for the given multi-host pairing parameters.
func GenerateMultiHostQRCodePNG(p MultiHostPairingParams, size int) ([]byte, error) {
	if size <= 0 {
		size = 256
	}
	uri := GenerateMultiHostPairingURI(p)
	return qrcode.Encode(uri, qrcode.Medium, size)
}

// GenerateQRCodePNG generates a PNG byte slice for the pairing URI, supporting multi-endpoint resolution via extraHosts.
func GenerateQRCodePNG(host string, port int, code string, ssl bool, size int, extraHosts ...string) ([]byte, error) {
	if size <= 0 {
		size = 256
	}
	params := BuildMultiHostPairingParams(host, port, code, ssl, extraHosts...)
	return GenerateMultiHostQRCodePNG(params, size)
}

func formatRawPairingQRCode(code string, uri string) string {
	var b strings.Builder
	qr, err := qrcode.New(uri, qrcode.Medium)
	if err != nil {
		fmt.Fprintf(&b, i18n.T20(
			"\n⚠️  无法生成配对二维码: %v\n🔗 配对链接: %s\n\n",
			"\n⚠️  無法產生配對 QR Code: %v\n🔗 配對連結: %s\n\n",
			"\n⚠️  Failed to generate pairing QR code: %v\n🔗 Pairing URL: %s\n\n",
			"\n⚠️  ペアリング QR コードの生成に失敗しました: %v\n🔗 ペアリング URL: %s\n\n",
			"\n⚠️  Eşleştirme QR kodu oluşturulamadı: %v\n🔗 Eşleştirme URL'si: %s\n\n",
			"\n⚠️  Không thể tạo mã QR ghép nối: %v\n🔗 Liên kết ghép nối: %s\n\n",
			"\n⚠️  페어링 QR 코드를 생성하지 못했어요: %v\n🔗 페어링 URL: %s\n\n",
			"\n⚠️  Não foi possível gerar o QR code de pareamento: %v\n🔗 URL de pareamento: %s\n\n",
			"\n⚠️  Не удалось создать QR-код для сопряжения: %v\n🔗 Ссылка сопряжения: %s\n\n",
			"\n⚠️  No se pudo generar el código QR de vinculación: %v\n🔗 URL de vinculación: %s\n\n",
			"\n⚠️  Kopplungs-QR-Code konnte nicht erstellt werden: %v\n🔗 Kopplungs-URL: %s\n\n",
			"\n⚠️  Impossible de générer le QR code d'appairage : %v\n🔗 Lien d'appairage : %s\n\n",
			"\n⚠️  Gagal membuat kode QR pemasangan: %v\n🔗 URL pemasangan: %s\n\n",
			"\n⚠️  สร้างคิวอาร์โค้ดสำหรับจับคู่ไม่สำเร็จ: %v\n🔗 ลิงก์จับคู่: %s\n\n",
			"\n⚠️  Impossibile generare il codice QR di associazione: %v\n🔗 URL di associazione: %s\n\n",
			"\n⚠️  Nie udało się wygenerować kodu QR parowania: %v\n🔗 Link parowania: %s\n\n",
			"\n⚠️  فشل إنشاء رمز QR للإقران: %v\n🔗 رابط الإقران: %s\n\n",
			"\n⚠️  Не вдалося згенерувати QR-код сполучення: %v\n🔗 Посилання сполучення: %s\n\n",
			"\n⚠️  יצירת קוד ה-QR לצימוד נכשלה: %v\n🔗 כתובת צימוד: %s\n\n",
			"\n⚠️  Gagal menjana kod QR padanan: %v\n🔗 URL Padanan: %s\n\n",
		), err, uri)
	} else {
		b.WriteString(i18n.T20(
			"\n  📱 Multigravity 客户端扫码一键配对 (5分钟内有效)\n",
			"\n  📱 Multigravity 用戶端掃碼一鍵配對 (5 分鐘內有效)\n",
			"\n  📱 Multigravity Mobile One-Tap Pairing (Valid for 5 mins)\n",
			"\n  📱 Multigravity モバイルワンタップペアリング (5分間有効)\n",
			"\n  📱 Multigravity Mobil Tek Dokunuşla Eşleştirme (5 dakika geçerli)\n",
			"\n  📱 Ghép nối một chạm ứng dụng Multigravity (Có hiệu lực 5 phút)\n",
			"\n  📱 Multigravity 모바일 원탭 페어링 (5분간 유효)\n",
			"\n  📱 Pareamento com um toque no app Multigravity (Válido por 5 min)\n",
			"\n  📱 Быстрое сопряжение в приложении Multigravity (действует 5 мин)\n",
			"\n  📱 Vinculación rápida en la app Multigravity (válido por 5 min)\n",
			"\n  📱 Multigravity Mobile One-Tap-Kopplung (5 Min. gültig)\n",
			"\n  📱 Appairage mobile Multigravity en un scan (valide 5 min)\n",
			"\n  📱 Pemasangan sekali ketuk Multigravity Mobile (berlaku 5 menit)\n",
			"\n  📱 จับคู่แอป Multigravity บนมือถือทันที (ใช้ได้ 5 นาที)\n",
			"\n  📱 Associazione rapida mobile Multigravity (valido per 5 min)\n",
			"\n  📱 Szybkie parowanie mobilne Multigravity (ważne 5 min)\n",
			"\n  📱 إقران Multigravity السريع للجوال (صالح لمدة 5 دقائق)\n",
			"\n  📱 Швидке сполучення з Multigravity Mobile (дійсно 5 хв)\n",
			"\n  📱 צימוד מהיר ב-Multigravity Mobile (תקף ל-5 דקות)\n",
			"\n  📱 Padanan Satu Ketikan Multigravity Mobile (Sah selama 5 min)\n",
		))
		if code != "" {
			fmt.Fprintf(&b, i18n.T20("  🔑 配对码: %s\n", "  🔑 配對碼: %s\n", "  🔑 Pairing Code: %s\n", "  🔑 ペアリングコード: %s\n", "  🔑 Eşleştirme Kodu: %s\n", "  🔑 Mã ghép nối: %s\n", "  🔑 페어링 코드: %s\n", "  🔑 Código de pareamento: %s\n", "  🔑 Код сопряжения: %s\n", "  🔑 Código de vinculación: %s\n", "  🔑 Kopplungscode: %s\n", "  🔑 Code d'appairage : %s\n", "  🔑 Kode pemasangan: %s\n", "  🔑 รหัสจับคู่: %s\n", "  🔑 Codice di associazione: %s\n", "  🔑 Kod parowania: %s\n", "  🔑 رمز الإقران: %s\n", "  🔑 Код сполучення: %s\n", "  🔑 קוד צימוד: %s\n", "  🔑 Kod Padanan: %s\n"), code)
		}
		qrStr := renderTerminalQRCode(qr)
		b.WriteString(qrStr)
		if !strings.HasSuffix(qrStr, "\n") {
			b.WriteString("\n")
		}
		b.WriteString(i18n.T20(
			"  请使用 Multigravity 手机客户端扫描上方二维码\n",
			"  請使用 Multigravity 手機用戶端掃描上方 QR Code\n",
			"  Scan the QR code above using Multigravity mobile app\n",
			"  Multigravity モバイルアプリで上の QR コードをスキャンしてください\n",
			"  Multigravity mobil uygulamasıyla yukarıdaki QR kodu tarayın\n",
			"  Dùng ứng dụng di động Multigravity để quét mã QR ở trên\n",
			"  Multigravity 모바일 앱으로 위 QR 코드를 스캔해 주세요\n",
			"  Escaneie o QR code acima usando o app móvel Multigravity\n",
			"  Отсканируйте QR-код выше в мобильном приложении Multigravity\n",
			"  Escanea el código QR de arriba con la app móvil Multigravity\n",
			"  Scanne den QR-Code oben mit der Multigravity-App\n",
			"  Scannez le QR code ci-dessus avec l'application mobile Multigravity\n",
			"  Pindai kode QR di atas dengan aplikasi mobile Multigravity\n",
			"  สแกนคิวอาร์โค้ดด้านบนด้วยแอป Multigravity บนมือถือ\n",
			"  Scansiona il codice QR qui sopra con l'app mobile Multigravity\n",
			"  Zeskanuj powyższy kod QR w aplikacji mobilnej Multigravity\n",
			"  امسح رمز QR أعلاه باستخدام تطبيق Multigravity على الجوال\n",
			"  Відскануйте QR-код вище в мобільному застосунку Multigravity\n",
			"  סרוק את קוד ה-QR למעלה באמצעות אפליקציית Multigravity בנייד\n",
			"  Imbas kod QR di atas menggunakan apl mudah alih Multigravity\n",
		))
		b.WriteString(terminalQRRescueTip())

		if u, err := url.Parse(uri); err == nil {
			q := u.Query()
			h := q.Get("host")
			pStr := q.Get("port")
			pVal, _ := strconv.Atoi(pStr)
			sVal := q.Get("ssl") == "1" || (q.Get("ssl") == "" && (pVal == 443 || pVal == 0))

			if sVal || (strings.Contains(h, ".") && strings.ContainsAny(h, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")) {
				if isRelayDomainLabel(h) {
					b.WriteString(i18n.T20(
						"  🔐 E2EE 端到端加密专属通道已就绪\n",
						"  🔐 E2EE 端對端加密專屬通道已就緒\n",
						"  🔐 E2EE exclusive HTTPS relay ready\n",
						"  🔐 E2EE エンドツーエンド暗号化リレー準備完了\n",
						"  🔐 E2EE özel HTTPS Relay hazır\n",
						"  🔐 Kênh relay HTTPS mã hóa đầu cuối (E2EE) riêng đã sẵn sàng\n",
						"  🔐 E2EE 전용 HTTPS 릴레이가 준비되었어요\n",
						"  🔐 Relay HTTPS exclusivo com E2EE pronto\n",
						"  🔐 Выделенный E2EE HTTPS-релей готов\n",
						"  🔐 Relay HTTPS exclusivo con cifrado E2EE listo\n",
						"  🔐 Dediziertes E2EE-HTTPS-Relay bereit\n",
						"  🔐 Relay HTTPS dédié chiffré de bout en bout (E2EE) prêt\n",
						"  🔐 Relay HTTPS E2EE khusus siap digunakan\n",
						"  🔐 Relay HTTPS แบบเข้ารหัสต้นทางถึงปลายทาง (E2EE) พร้อมใช้งานแล้ว\n",
						"  🔐 Relay HTTPS dedicato con crittografia E2EE pronto\n",
						"  🔐 Dedykowany Relay HTTPS z szyfrowaniem E2EE jest gotowy\n",
						"  🔐 Relay مشفّر E2EE عبر HTTPS المخصص جاهز\n",
						"  🔐 Виділений E2EE HTTPS Relay готовий\n",
						"  🔐 Relay HTTPS ייעודי מוצפן E2EE מוכן\n",
						"  🔐 Relay HTTPS eksklusif E2EE sedia\n",
					))
					if portalURL := officialRelayPortalURLFromHost(h); portalURL != "" {
						fmt.Fprintf(&b, i18n.T20(
							"  🌐 专属公网域名: %s (PC/手机浏览器直达，切节点免重配)\n",
							"  🌐 專屬公網網域: %s (PC/手機瀏覽器直達，切節點免重配)\n",
							"  🌐 Dedicated Web URL: %s (PC/Mobile browser, survives node switches)\n",
							"  🌐 専用 Web URL: %s (PC/スマホブラウザ直通・ノード切替時も再ペアリング不要)\n",
							"  🌐 Özel Web URL: %s (PC/Mobil tarayıcı, düğüm değişiminde yeniden eşleştirme gerekmez)\n",
							"  🌐 URL Web riêng: %s (Trình duyệt PC/di động, giữ kết nối khi đổi node)\n",
							"  🌐 전용 웹 URL: %s (PC/모바일 브라우저 접속, 노드 전환 시 재페어링 불필요)\n",
							"  🌐 URL Web dedicada: %s (Navegador PC/móvel, mantém ao trocar de nó)\n",
							"  🌐 Выделенный веб-адрес: %s (браузер ПК/телефона, сохраняется при смене узла)\n",
							"  🌐 URL web dedicada: %s (navegador PC/móvil, persiste al cambiar de nodo)\n",
							"  🌐 Dedizierte Web-URL: %s (PC-/Mobilbrowser, bleibt bei Knotenwechsel erhalten)\n",
							"  🌐 URL Web dédiée : %s (navigateur PC/mobile, survit aux changements de nœud)\n",
							"  🌐 URL Web khusus: %s (browser PC/ponsel, tetap terhubung saat ganti node)\n",
							"  🌐 URL เว็บเฉพาะ: %s (เบราว์เซอร์ PC/มือถือ ไม่ต้องจับคู่ใหม่เมื่อสลับโหนด)\n",
							"  🌐 URL Web dedicato: %s (browser PC/mobile, resta valido al cambio nodo)\n",
							"  🌐 Dedykowany adres Web: %s (przeglądarka PC/mobilna, działa po zmianie węzła)\n",
							"  🌐 رابط الويب المخصص: %s (متصفح الحاسوب/الجوال، يستمر عبر تبديل العقد)\n",
							"  🌐 Виділений веб-URL: %s (браузер ПК/телефона, зберігається при зміні вузла)\n",
							"  🌐 כתובת אינטרנט ייעודית: %s (דפדפן מחשב/נייד, נשמרת בהחלפת צמתים)\n",
							"  🌐 URL Web Khusus: %s (pelayar PC/mudah alih, kekal apabila bertukar nod)\n",
						), portalURL)
					}
				} else if isManagedCloudflareDomain(h) {
					b.WriteString(i18n.T20(
						"  ☁️  Cloudflare 专属域名已就绪\n",
						"  ☁️  Cloudflare 專屬網域已就緒\n",
						"  ☁️  Cloudflare exclusive HTTPS domain ready\n",
						"  ☁️  Cloudflare 専用 HTTPS ドメイン準備完了\n",
						"  ☁️  Cloudflare özel HTTPS alan adı hazır\n",
						"  ☁️  Tên miền HTTPS riêng của Cloudflare đã sẵn sàng\n",
						"  ☁️  Cloudflare 전용 HTTPS 도메인이 준비되었어요\n",
						"  ☁️  Domínio HTTPS exclusivo da Cloudflare pronto\n",
						"  ☁️  Выделенный HTTPS-домен Cloudflare готов\n",
						"  ☁️  Dominio HTTPS exclusivo de Cloudflare listo\n",
						"  ☁️  Dedizierte Cloudflare-HTTPS-Domain bereit\n",
						"  ☁️  Domaine HTTPS Cloudflare dédié prêt\n",
						"  ☁️  Domain HTTPS Cloudflare khusus siap digunakan\n",
						"  ☁️  โดเมน HTTPS เฉพาะของ Cloudflare พร้อมใช้งานแล้ว\n",
						"  ☁️  Dominio HTTPS Cloudflare dedicato pronto\n",
						"  ☁️  Dedykowana domena HTTPS Cloudflare jest gotowa\n",
						"  ☁️  نطاق Cloudflare HTTPS المخصص جاهز\n",
						"  ☁️  Виділений HTTPS-домен Cloudflare готовий\n",
						"  ☁️  דומיין HTTPS ייעודי של Cloudflare מוכן\n",
						"  ☁️  Domain HTTPS eksklusif Cloudflare sedia\n",
					))
				} else {
					customURL := formatPairingDisplayURL(h, pVal, true)
					fmt.Fprintf(&b, i18n.T20(
						"  🌐 自定义 HTTPS 域名已就绪: %s\n",
						"  🌐 自訂 HTTPS 網域已就緒: %s\n",
						"  🌐 Custom HTTPS domain ready: %s\n",
						"  🌐 カスタム HTTPS ドメイン準備完了: %s\n",
						"  🌐 Özel HTTPS alan adı hazır: %s\n",
						"  🌐 Tên miền HTTPS tùy chỉnh đã sẵn sàng: %s\n",
						"  🌐 사용자 지정 HTTPS 도메인이 준비되었어요: %s\n",
						"  🌐 Domínio HTTPS personalizado pronto: %s\n",
						"  🌐 Пользовательский HTTPS-домен готов: %s\n",
						"  🌐 Dominio HTTPS personalizado listo: %s\n",
						"  🌐 Benutzerdefinierte HTTPS-Domain bereit: %s\n",
						"  🌐 Domaine HTTPS personnalisé prêt : %s\n",
						"  🌐 Domain HTTPS kustom siap digunakan: %s\n",
						"  🌐 โดเมน HTTPS แบบกำหนดเองพร้อมใช้งานแล้ว: %s\n",
						"  🌐 Dominio HTTPS personalizzato pronto: %s\n",
						"  🌐 Własna domena HTTPS jest gotowa: %s\n",
						"  🌐 نطاق HTTPS المخصص جاهز: %s\n",
						"  🌐 Користувацький HTTPS-домен готовий: %s\n",
						"  🌐 דומיין HTTPS מותאם אישית מוכן: %s\n",
						"  🌐 Domain HTTPS tersuai sedia: %s\n",
					), customURL)
				}
			} else if h != "" {
				scheme := "http://"
				if sVal {
					scheme = "https://"
				}
				if pVal != 80 && pVal != 443 && pVal != 0 {
					fmt.Fprintf(&b, i18n.T20("  🌐 访问地址: %s%s:%d\n", "  🌐 存取位址: %s%s:%d\n", "  🌐 Access URL: %s%s:%d\n", "  🌐 アクセス URL: %s%s:%d\n", "  🌐 Erişim URL'si: %s%s:%d\n", "  🌐 Địa chỉ truy cập: %s%s:%d\n", "  🌐 액세스 URL: %s%s:%d\n", "  🌐 URL de acesso: %s%s:%d\n", "  🌐 Адрес доступа: %s%s:%d\n", "  🌐 URL de acceso: %s%s:%d\n", "  🌐 Zugriffs-URL: %s%s:%d\n", "  🌐 URL d'accès : %s%s:%d\n", "  🌐 URL akses: %s%s:%d\n", "  🌐 URL เข้าถึง: %s%s:%d\n", "  🌐 URL di accesso: %s%s:%d\n", "  🌐 Adres dostępu: %s%s:%d\n", "  🌐 رابط الوصول: %s%s:%d\n", "  🌐 Адреса доступу: %s%s:%d\n", "  🌐 כתובת גישה: %s%s:%d\n", "  🌐 URL Akses: %s%s:%d\n"), scheme, h, pVal)
				} else {
					fmt.Fprintf(&b, i18n.T20("  🌐 访问地址: %s%s\n", "  🌐 存取位址: %s%s\n", "  🌐 Access URL: %s%s\n", "  🌐 アクセス URL: %s%s\n", "  🌐 Erişim URL'si: %s%s\n", "  🌐 Địa chỉ truy cập: %s%s\n", "  🌐 액세스 URL: %s%s\n", "  🌐 URL de acesso: %s%s\n", "  🌐 Адрес доступа: %s%s\n", "  🌐 URL de acceso: %s%s\n", "  🌐 Zugriffs-URL: %s%s\n", "  🌐 URL d'accès : %s%s\n", "  🌐 URL akses: %s%s\n", "  🌐 URL เข้าถึง: %s%s\n", "  🌐 URL di accesso: %s%s\n", "  🌐 Adres dostępu: %s%s\n", "  🌐 رابط الوصول: %s%s\n", "  🌐 Адреса доступу: %s%s\n", "  🌐 כתובת גישה: %s%s\n", "  🌐 URL Akses: %s%s\n"), scheme, h)
				}
			}
		}
		fmt.Fprintf(&b, i18n.T20("  🔗 配对 URI: %s\n\n", "  🔗 配對 URI: %s\n\n", "  🔗 Pairing URI: %s\n\n", "  🔗 ペアリング URI: %s\n\n", "  🔗 Eşleştirme URI: %s\n\n", "  🔗 URI ghép nối: %s\n\n", "  🔗 페어링 URI: %s\n\n", "  🔗 URI de pareamento: %s\n\n", "  🔗 URI сопряжения: %s\n\n", "  🔗 URI de vinculación: %s\n\n", "  🔗 Kopplungs-URI: %s\n\n", "  🔗 URI d'appairage : %s\n\n", "  🔗 URI pemasangan: %s\n\n", "  🔗 URI จับคู่: %s\n\n", "  🔗 URI di associazione: %s\n\n", "  🔗 URI parowania: %s\n\n", "  🔗 Pairing URI: %s\n\n", "  🔗 URI сполучення: %s\n\n", "  🔗 URI לצימוד: %s\n\n", "  🔗 URI Padanan: %s\n\n"), uri)
	}
	return b.String()
}

// PrintRawPairingQRCode prints the pairing banner, QR code, and instructions for a given URI and code.
func PrintRawPairingQRCode(code string, uri string) {
	output := formatRawPairingQRCode(code, uri)

	consoleMu.Lock()
	defer consoleMu.Unlock()
	_, _ = os.Stdout.WriteString(output)
}

// isManagedCloudflareDomain reports whether host is a Multigravity-managed Cloudflare Tunnel
// hostname (including compressed 1-label subdomains such as "825a5a50" -> "825a5a50.jiuge.space").
func isManagedCloudflareDomain(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return false
	}
	if !strings.Contains(h, ".") && !strings.Contains(h, ":") && h != "localhost" {
		return true
	}
	return strings.HasSuffix(h, ".jiuge.space") ||
		strings.HasSuffix(h, ".trycloudflare.com") ||
		strings.HasSuffix(h, ".multigravity.app")
}

func formatPairingDisplayURL(host string, port int, ssl bool) string {
	scheme := "http://"
	if ssl {
		scheme = "https://"
	}
	h := strings.TrimSpace(host)
	if !strings.HasPrefix(h, "[") && strings.Count(h, ":") >= 2 {
		h = "[" + h + "]"
	}
	if (ssl && (port == 0 || port == 443)) || (!ssl && (port == 0 || port == 80)) {
		return scheme + h
	}
	return fmt.Sprintf("%s%s:%d", scheme, h, port)
}

// isRelayDomainLabel reports whether host (full FQDN or compressed subdomain)
// belongs to an E2EE VPS relay endpoint (e.g. "r-541ba9e5", "r-541ba9e5.jiuge.space",
// or "r-541ba9e5.tokyo.jiuge.space") rather than a legacy Cloudflare Tunnel subdomain.
func isRelayDomainLabel(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if strings.HasPrefix(h, "r-") || strings.Contains(h, ".relay.") {
		return true
	}
	customRelayHostsMu.RLock()
	matched := customRelayHosts[h]
	customRelayHostsMu.RUnlock()
	return matched
}

// officialRelayPortalURLFromHost derives the permanent dedicated portal URL
// ("https://<8hex>.multigravity.app") from an official Multigravity relay host or
// compressed "r-<8hex>" label, returning "" for self-hosted/non-official domains.
func officialRelayPortalURLFromHost(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if !strings.HasPrefix(h, "r-") {
		return ""
	}
	var label string
	if idx := strings.IndexByte(h, '.'); idx == -1 {
		label = h
	} else {
		domain := h[idx+1:]
		if domain != "multigravity.app" && !strings.HasSuffix(domain, ".multigravity.app") &&
			domain != "jiuge.space" && !strings.HasSuffix(domain, ".jiuge.space") {
			return ""
		}
		label = h[:idx]
	}
	sid := strings.TrimPrefix(label, "r-")
	if len(sid) != 8 {
		return ""
	}
	for i := 0; i < len(sid); i++ {
		c := sid[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return ""
		}
	}
	return "https://" + sid + ".multigravity.app"
}

func terminalQRRescueTip() string {
	if consoleHasLegacyCJKFont() {
		return i18n.T20(
			"  💡 扫码困难？执行 `mgy pair -open` 在浏览器打开高清二维码，或 `mgy pair -c` 复制链接（也建议改用 Windows Terminal）\n",
			"  💡 掃碼困難？執行 `mgy pair -open` 在瀏覽器開啟高解析度 QR Code，或 `mgy pair -c` 複製連結（亦建議改用 Windows Terminal）\n",
			"  💡 Hard to scan? Run `mgy pair -open` to open a crisp QR in browser, or `mgy pair -c` to copy the link (Windows Terminal recommended)\n",
			"  💡 読み取りにくい場合は `mgy pair -open` でブラウザに高精細 QR を表示、または `mgy pair -c` でコピーしてください（Windows Terminal 推奨）\n",
			"  💡 Taramakta zorlanıyor musunuz? Tarayıcıda net QR açmak için `mgy pair -open`, bağlantıyı kopyalamak için `mgy pair -c` çalıştırın (Windows Terminal önerilir)\n",
			"  💡 Khó quét? Chạy `mgy pair -open` để mở mã QR sắc nét trên trình duyệt hoặc `mgy pair -c` để sao chép liên kết (nên dùng Windows Terminal)\n",
			"  💡 스캔이 어렵나요? `mgy pair -open`으로 브라우저에서 선명한 QR을 열거나 `mgy pair -c`로 링크를 복사하세요 (Windows Terminal 권장)\n",
			"  💡 Difícil de escanear? Execute `mgy pair -open` para abrir um QR nítido no navegador ou `mgy pair -c` para copiar o link (Windows Terminal recomendado)\n",
			"  💡 Не сканируется? Выполните `mgy pair -open` для чёткого QR в браузере или `mgy pair -c` для копирования ссылки (рекомендуется Windows Terminal)\n",
			"  💡 ¿Cuesta escanearlo? Ejecuta `mgy pair -open` para abrir un QR nítido en el navegador o `mgy pair -c` para copiar el enlace (se recomienda Windows Terminal)\n",
			"  💡 Schwer zu scannen? Führe `mgy pair -open` für einen scharfen QR-Code im Browser oder `mgy pair -c` zum Kopieren des Links aus (Windows Terminal empfohlen)\n",
			"  💡 Difficile à scanner ? Lancez `mgy pair -open` pour afficher un QR code net dans le navigateur, ou `mgy pair -c` pour copier le lien (Windows Terminal recommandé)\n",
			"  💡 Sulit dipindai? Jalankan `mgy pair -open` untuk membuka QR tajam di browser, atau `mgy pair -c` untuk menyalin tautan (disarankan Windows Terminal)\n",
			"  💡 สแกนยากใช่ไหม? รัน `mgy pair -open` เพื่อเปิดคิวอาร์โค้ดคมชัดในเบราว์เซอร์ หรือ `mgy pair -c` เพื่อคัดลอกลิงก์ (แนะนำ Windows Terminal)\n",
			"  💡 Difficile da scansionare? Esegui `mgy pair -open` per aprire un QR nitido nel browser, oppure `mgy pair -c` per copiare il link (consigliato Windows Terminal)\n",
			"  💡 Trudno zeskanować? Uruchom `mgy pair -open`, aby otworzyć wyraźny kod QR w przeglądarce, lub `mgy pair -c`, aby skopiować link (zalecany Windows Terminal)\n",
			"  💡 صعوبة في المسح؟ نفّذ `mgy pair -open` لفتح رمز QR واضح في المتصفح، أو `mgy pair -c` لنسخ الرابط (يُوصى بـ Windows Terminal)\n",
			"  💡 Важко відсканувати? Запустіть `mgy pair -open` для чіткого QR-коду в браузері або `mgy pair -c`, щоб скопіювати посилання (рекомендовано Windows Terminal)\n",
			"  💡 קשה לסרוק? הריצו `mgy pair -open` לפתיחת קוד QR חד בדפדפן, או `mgy pair -c` להעתקת הקישור (מומלץ להשתמש ב-Windows Terminal)\n",
			"  💡 Sukar diimbas? Jalankan `mgy pair -open` untuk membuka QR jelas dalam pelayar, atau `mgy pair -c` untuk menyalin pautan (Windows Terminal disyorkan)\n",
		)
	}
	return i18n.T20(
		"  💡 扫码困难？执行 `mgy pair -open` 在浏览器打开高清二维码，或 `mgy pair -c` 复制链接\n",
		"  💡 掃碼困難？執行 `mgy pair -open` 在瀏覽器開啟高解析度 QR Code，或 `mgy pair -c` 複製連結\n",
		"  💡 Hard to scan? Run `mgy pair -open` to open a crisp QR in browser, or `mgy pair -c` to copy the link\n",
		"  💡 読み取りにくい場合は `mgy pair -open` でブラウザに高精細 QR を表示、または `mgy pair -c` でコピーしてください\n",
		"  💡 Taramakta zorlanıyor musunuz? Tarayıcıda net QR açmak için `mgy pair -open`, bağlantıyı kopyalamak için `mgy pair -c` çalıştırın\n",
		"  💡 Khó quét? Chạy `mgy pair -open` để mở mã QR sắc nét trên trình duyệt hoặc `mgy pair -c` để sao chép liên kết\n",
		"  💡 스캔이 어렵나요? `mgy pair -open`으로 브라우저에서 선명한 QR을 열거나 `mgy pair -c`로 링크를 복사하세요\n",
		"  💡 Difícil de escanear? Execute `mgy pair -open` para abrir um QR nítido no navegador ou `mgy pair -c` para copiar o link\n",
		"  💡 Не сканируется? Выполните `mgy pair -open` для чёткого QR в браузере или `mgy pair -c` для копирования ссылки\n",
		"  💡 ¿Cuesta escanearlo? Ejecuta `mgy pair -open` para abrir un QR nítido en el navegador o `mgy pair -c` para copiar el enlace\n",
		"  💡 Schwer zu scannen? Führe `mgy pair -open` für einen scharfen QR-Code im Browser oder `mgy pair -c` zum Kopieren des Links aus\n",
		"  💡 Difficile à scanner ? Lancez `mgy pair -open` pour afficher un QR code net dans le navigateur, ou `mgy pair -c` pour copier le lien\n",
		"  💡 Sulit dipindai? Jalankan `mgy pair -open` untuk membuka QR tajam di browser, atau `mgy pair -c` untuk menyalin tautan\n",
		"  💡 สแกนยากใช่ไหม? รัน `mgy pair -open` เพื่อเปิดคิวอาร์โค้ดคมชัดในเบราว์เซอร์ หรือ `mgy pair -c` เพื่อคัดลอกลิงก์\n",
		"  💡 Difficile da scansionare? Esegui `mgy pair -open` per aprire un QR nitido nel browser, oppure `mgy pair -c` per copiare il link\n",
		"  💡 Trudno zeskanować? Uruchom `mgy pair -open`, aby otworzyć wyraźny kod QR w przeglądarce, lub `mgy pair -c`, aby skopiować link\n",
		"  💡 صعوبة في المسح؟ نفّذ `mgy pair -open` لفتح رمز QR واضح في المتصفح، أو `mgy pair -c` لنسخ الرابط\n",
		"  💡 Важко відсканувати? Запустіть `mgy pair -open` для чіткого QR-коду в браузері або `mgy pair -c`, щоб скопіювати посилання\n",
		"  💡 קשה לסרוק? הריצו `mgy pair -open` לפתיחת קוד QR חד בדפדפן, או `mgy pair -c` להעתקת הקישור\n",
		"  💡 Sukar diimbas? Jalankan `mgy pair -open` untuk membuka QR jelas dalam pelayar, atau `mgy pair -c` untuk menyalin pautan\n",
	)
}
