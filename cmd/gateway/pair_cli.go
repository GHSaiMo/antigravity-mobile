package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/hub"
	"antigravity-mobile/internal/i18n"
)

const (
	adminPairSessionsPrefix   = "/api/v1/admin/pair-sessions/"
	defaultPairWaitTimeoutSec = 60
	maxPairWaitTimeoutSec     = 300
)

type localDiscoveryDeps struct {
	httpClient    *http.Client
	controlHost   func() string
	getDataDir    func() string
	readRuntime   func(dataDir string) (*gatewayRuntimeMetadata, bool)
	readGatewayID func(dataDir string) string
	probeLockHeld func(dataDir string) (held bool, exists bool)
	isDefaultDir  func(dataDir string) bool
}

type localDiscoveryResult struct {
	Probe             targetProbeResult
	Listen            cliStatusListen
	DataDir           string
	LockHeld          bool
	LockExists        bool
	InterfaceOnlyLive bool
	RuntimeMeta       *gatewayRuntimeMetadata
}

func discoverLocalGateway(
	ctx context.Context,
	port int,
	portExplicit bool,
	deps localDiscoveryDeps,
) localDiscoveryResult {
	host := "127.0.0.1"
	if deps.controlHost != nil {
		host = deps.controlHost()
	}
	dataDir := ""
	if deps.getDataDir != nil {
		dataDir = absCleanPath(deps.getDataDir())
	}
	lockHeld, lockExists := false, false
	if deps.probeLockHeld != nil && dataDir != "" {
		lockHeld, lockExists = deps.probeLockHeld(dataDir)
	}
	var runtimeMeta *gatewayRuntimeMetadata
	// Discard stale runtime.json when gateway.lock exists on disk but is no longer held.
	if deps.readRuntime != nil && dataDir != "" && (!lockExists || lockHeld) {
		if m, ok := deps.readRuntime(dataDir); ok {
			runtimeMeta = m
		}
	}

	expectedGatewayID := ""
	if runtimeMeta != nil && strings.TrimSpace(runtimeMeta.GatewayID) != "" {
		expectedGatewayID = strings.TrimSpace(runtimeMeta.GatewayID)
	} else if deps.readGatewayID != nil && dataDir != "" {
		expectedGatewayID = strings.TrimSpace(deps.readGatewayID(dataDir))
	}

	interfaceOnlyLive := !portExplicit && lockHeld && runtimeMeta != nil && strings.TrimSpace(runtimeMeta.ControlHost) == ""

	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(2500 * time.Millisecond)
	}

	isDefault := deps.isDefaultDir == nil || deps.isDefaultDir(dataDir)
	allowFallback := !interfaceOnlyLive && (portExplicit || isDefault || lockHeld)
	targets := buildLocalProbeTargets(host, port, portExplicit, runtimeMeta, allowFallback)

	var probeRes targetProbeResult
	if len(targets) > 0 {
		probeRes = probeRunningMultigravityTarget(ctx, client, targets, expectedGatewayID, portExplicit)
	}

	listen := cliStatusListen{
		Host:     host,
		Port:     port,
		ProbeURL: formatLoopbackProbeURL(host, port),
	}
	if interfaceOnlyLive {
		listen = cliStatusListen{
			Host:     runtimeMeta.ListenHost,
			Port:     runtimeMeta.ListenPort,
			ProbeURL: "",
		}
	} else if len(targets) > 0 {
		listen = cliStatusListen{
			Host:     targets[0].Host,
			Port:     targets[0].Port,
			ProbeURL: formatLoopbackProbeURL(targets[0].Host, targets[0].Port),
		}
	}
	if probeRes.Target != nil {
		listen = cliStatusListen{
			Host:     probeRes.Target.Host,
			Port:     probeRes.Target.Port,
			ProbeURL: formatLoopbackProbeURL(probeRes.Target.Host, probeRes.Target.Port),
		}
	}

	return localDiscoveryResult{
		Probe:             probeRes,
		Listen:            listen,
		DataDir:           dataDir,
		LockHeld:          lockHeld,
		LockExists:        lockExists,
		InterfaceOnlyLive: interfaceOnlyLive,
		RuntimeMeta:       runtimeMeta,
	}
}

func isValidPairingSessionID(id string) bool {
	if len(id) < 4 || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

// newAdminPairSessionWaitHandler builds the 4-layer loopback-authenticated wait handler:
// GET /api/v1/admin/pair-sessions/{id}/wait?timeout=60
// When shutdownCtx is canceled during gateway shutdown, active waits abort immediately with 503
// so http.Server.Shutdown does not stall for the full shutdown deadline.
func newAdminPairSessionWaitHandler(authHandler *auth.AuthHandler, shutdownCtx context.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
				"ok":    false,
				"error": "method_not_allowed",
			})
			return
		}
		if status, code, msg := authorizeLocalAdminControl(r); status != http.StatusOK {
			writeJSON(w, status, map[string]any{
				"ok":      false,
				"error":   code,
				"message": msg,
			})
			return
		}
		if shutdownCtx != nil && shutdownCtx.Err() != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok":      false,
				"error":   "gateway_shutting_down",
				"message": "gateway is shutting down",
			})
			return
		}

		rest := strings.TrimPrefix(r.URL.Path, adminPairSessionsPrefix)
		if !strings.HasSuffix(rest, "/wait") {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"ok":      false,
				"error":   "not_found",
				"message": "unknown pair session endpoint",
			})
			return
		}
		sessionID := strings.TrimSuffix(rest, "/wait")
		if !isValidPairingSessionID(sessionID) {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":      false,
				"error":   "invalid_args",
				"message": "invalid pairing session_id",
			})
			return
		}

		timeoutSec := 30
		if raw := strings.TrimSpace(r.URL.Query().Get("timeout")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > maxPairWaitTimeoutSec {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"ok":      false,
					"error":   "invalid_args",
					"message": fmt.Sprintf("invalid timeout %q (expected 1-%d seconds)", raw, maxPairWaitTimeoutSec),
				})
				return
			}
			timeoutSec = v
		}

		waitCtx, cancel := context.WithTimeout(r.Context(), time.Duration(timeoutSec)*time.Second)
		defer cancel()
		if shutdownCtx != nil {
			stopShutdownWatch := context.AfterFunc(shutdownCtx, cancel)
			defer stopShutdownWatch()
		}

		outcome, found := authHandler.WaitPairingSession(waitCtx, sessionID)
		if !found {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"ok":      false,
				"error":   "not_found",
				"message": "pairing session not found",
			})
			return
		}
		if outcome.Status == auth.PairingStatusPending && shutdownCtx != nil && shutdownCtx.Err() != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"ok":      false,
				"error":   "gateway_shutting_down",
				"message": "gateway is shutting down",
			})
			return
		}

		statusStr := string(outcome.Status)
		if outcome.Status == auth.PairingStatusPending {
			statusStr = "timeout"
		}
		resp := map[string]any{
			"ok":         true,
			"session_id": outcome.SessionID,
			"status":     statusStr,
			"expires_at": outcome.ExpiresAt.UTC().Format(time.RFC3339),
		}
		if outcome.Device != nil {
			resp["device"] = outcome.Device
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

type cliPairData struct {
	Mode             string              `json:"mode"`
	SessionID        string              `json:"session_id,omitempty"`
	Code             string              `json:"code"`
	URI              string              `json:"uri"`
	ExpiresAt        string              `json:"expires_at,omitempty"`
	ExpiresInSeconds int                 `json:"expires_in_seconds"`
	Endpoints        []auth.EndpointInfo `json:"endpoints"`
	GatewayID        string              `json:"gateway_id,omitempty"`
	Listen           cliStatusListen     `json:"listen"`
}

type cliHubPairData struct {
	Mode             string          `json:"mode"`
	Code             string          `json:"code"`
	FormattedCode    string          `json:"formatted_code"`
	NodeName         string          `json:"node_name"`
	LANURL           string          `json:"lan_url,omitempty"`
	ExpiresInSeconds int             `json:"expires_in_seconds"`
	Listen           cliStatusListen `json:"listen"`
}

type cliPairWaitData struct {
	Mode      string                    `json:"mode"`
	SessionID string                    `json:"session_id"`
	Status    string                    `json:"status"`
	Paired    bool                      `json:"paired"`
	Expired   bool                      `json:"expired"`
	ExpiresAt string                    `json:"expires_at,omitempty"`
	Device    *auth.PairedDeviceSummary `json:"device,omitempty"`
}

type pairDeps struct {
	stdout          io.Writer
	stderr          io.Writer
	httpClient      *http.Client
	readAdminToken  func() string
	controlHost     func() string
	defaultPortFunc func() int
	getDataDir      func() string
	readRuntime     func(dataDir string) (*gatewayRuntimeMetadata, bool)
	readGatewayID   func(dataDir string) string
	probeLockHeld   func(dataDir string) (held bool, exists bool)
	isDefaultDir    func(dataDir string) bool
	isTTY           func() bool
	copyFn          func(string) error
	openFn          func(string) error
	now             func() time.Time
}

func defaultPairDeps() pairDeps {
	return pairDeps{
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		httpClient:      newLocalStatusHTTPClient(3 * time.Second),
		readAdminToken:  readLocalAdminTokenReadOnly,
		controlHost:     localControlHost,
		defaultPortFunc: defaultPort,
		getDataDir:      config.GetDataDir,
		readRuntime:     readRuntimeMetadata,
		readGatewayID:   readLocalGatewayIDReadOnly,
		probeLockHeld:   probeInstanceLockHeld,
		isDefaultDir:    isDefaultGatewayDataDir,
		isTTY:           func() bool { return isInteractiveFile(os.Stdout) },
		copyFn:          copyTextToClipboard,
		openFn:          openLocalFileInBrowser,
		now:             time.Now,
	}
}

func runPairCmd(args []string, opts globalCLIOptions) {
	code := executePairCmd(args, opts, defaultPairDeps())
	if code != 0 {
		os.Exit(code)
	}
}

func executePairCmd(args []string, opts globalCLIOptions, deps pairDeps) int {
	if deps.stdout == nil {
		deps.stdout = os.Stdout
	}
	if deps.stderr == nil {
		deps.stderr = os.Stderr
	}
	nowFn := deps.now
	if nowFn == nil {
		nowFn = time.Now
	}

	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	if opts.JSON {
		fs.SetOutput(io.Discard)
	} else {
		fs.SetOutput(deps.stderr)
	}

	portVal := 58900
	if deps.defaultPortFunc != nil {
		portVal = deps.defaultPortFunc()
	}
	portFlag := fs.Int("port", portVal, i18n.T20(
		"网关端口", "閘道連接埠", "Gateway port", "ゲートウェイポート", "Gateway portu",
		"Cổng Gateway", "게이트웨이 포트", "Porta do Gateway", "Порт шлюза", "Puerto del Gateway", "Gateway-Port",
		"Port de la passerelle", "Port Gateway", "พอร์ตเกตเวย์", "Porta del gateway", "Port bramy", "منفذ البوابة",
		"Порт шлюзу", "פורט השער", "Port get laluan",
	))
	copyFlag := fs.Bool("copy", false, i18n.T20(
		"将生成的配对链接复制到系统剪贴板",
		"將產生的配對連結複製到系統剪貼簿",
		"Copy the generated pairing URI to the system clipboard",
		"生成したペアリング URI をクリップボードにコピー",
		"Oluşturulan eşleştirme URI'sini sistem panosuna kopyala",
		"Sao chép URI ghép nối vừa tạo vào bảng nhớ tạm",
		"생성된 페어링 URI를 시스템 클립보드에 복사",
		"Copiar o URI de pareamento gerado para a área de transferência",
		"Скопировать сгенерированный URI сопряжения в буфер обмена",
		"Copiar el URI de vinculación generado al portapapeles",
		"Erzeugten Kopplungs-URI in die Zwischenablage kopieren",
		"Copier l'URI d'appairage générée dans le presse-papiers",
		"Salin URI pemasangan yang dihasilkan ke papan klip sistem",
		"คัดลอก URI จับคู่ที่สร้างขึ้นไปยังคลิปบอร์ดของระบบ",
		"Copia l'URI di associazione generato negli appunti di sistema",
		"Skopiuj wygenerowany URI parowania do schowka systemowego",
		"نسخ رابط الإقران المُنشأ إلى حافظة النظام",
		"Скопіювати згенерований URI сполучення в системний буфер обміну",
		"העתקת קישור הצימוד (URI) שנוצר ללוח המערכת",
		"Salin URI pemadanan yang dijana ke papan keratan sistem",
	))
	copyShortFlag := fs.Bool("c", false, i18n.T20(
		"-copy 的简写", "-copy 的簡寫", "Shorthand for -copy", "-copy の省略形", "-copy kısaltması",
		"Viết tắt cho -copy", "-copy의 축약형", "Atalho para -copy", "Сокращение для -copy", "Abreviatura de -copy", "Kurzform für -copy",
		"Raccourci pour -copy", "Singkatan untuk -copy", "ตัวย่อของ -copy", "Abbreviazione di -copy", "Skrót dla -copy", "اختصار لـ -copy",
		"Скорочення для -copy", "קיצור עבור -copy", "Singkatan untuk -copy",
	))
	uriOnlyFlag := fs.Bool("uri", false, i18n.T20(
		"仅输出纯净单行配对 URI（不打印二维码）",
		"僅輸出純淨單行配對 URI（不列印 QR Code）",
		"Print only the raw single-line pairing URI without the QR code",
		"QR コードを出力せず 1 行のペアリング URI のみを表示",
		"QR kodu olmadan yalnızca tek satır eşleştirme URI'sini yazdır",
		"Chỉ in một dòng URI ghép nối thuần (không in mã QR)",
		"QR 코드 없이 한 줄 페어링 URI만 출력",
		"Imprimir apenas o URI de pareamento em linha única (sem QR code)",
		"Вывести только одну строку URI сопряжения без QR-кода",
		"Imprimir solo el URI de vinculación en una línea sin código QR",
		"Nur den einzeiligen Kopplungs-URI ohne QR-Code ausgeben",
		"Afficher uniquement l'URI d'appairage sur une ligne sans QR code",
		"Hanya cetak URI pemasangan satu baris tanpa kode QR",
		"แสดงเฉพาะ URI จับคู่บรรทัดเดียวโดยไม่แสดงคิวอาร์โค้ด",
		"Stampa solo l'URI di associazione su una singola riga senza codice QR",
		"Wypisz tylko jednoliniowy URI parowania bez kodu QR",
		"طباعة سطر Pairing URI الخام فقط دون رمز QR",
		"Вивести лише однорядковий URI сполучення без QR-коду",
		"הדפסת שורת ה-Pairing URI הגולמית בלבד ללא קוד QR",
		"Cetak hanya satu baris URI pemadanan mentah tanpa kod QR",
	))
	openFlag := fs.Bool("open", false, i18n.T20(
		"在本地默认浏览器打开离线高清矢量配对二维码页（免疫终端字体与行高失真）",
		"在本機預設瀏覽器開啟離線高畫質向量配對 QR Code 頁（不受終端機字型與行高失真影響）",
		"Generate a local offline vector QR card and open it in the default browser",
		"オフライン高精細ベクター QR カードを生成して既定ブラウザで開く",
		"Yerel çevrimdışı vektör QR kartı oluştur ve varsayılan tarayıcıda aç",
		"Tạo thẻ QR vector ngoại tuyến và mở trong trình duyệt mặc định",
		"오프라인 벡터 QR 카드를 생성해 기본 브라우저에서 열기",
		"Gerar um cartão QR vetorial offline e abrir no navegador padrão",
		"Создать локальную офлайн-страницу с векторным QR-кодом и открыть в браузере",
		"Generar una tarjeta QR vectorial sin conexión y abrirla en el navegador predeterminado",
		"Lokale Offline-Vektor-QR-Karte erzeugen und im Standardbrowser öffnen",
		"Générer une carte QR vectorielle hors ligne et l'ouvrir dans le navigateur par défaut",
		"Buat kartu QR vektor offline lokal dan buka di browser bawaan",
		"สร้างการ์ด QR เวกเตอร์ออฟไลน์และเปิดในเบราว์เซอร์เริ่มต้น",
		"Genera una scheda QR vettoriale offline locale e aprila nel browser predefinito",
		"Wygeneruj lokalną wektorową kartę QR offline i otwórz ją w domyślnej przeglądarce",
		"إنشاء بطاقة QR متجهة محلية تعمل دون اتصال وفتحها في المتصفح الافتراضي",
		"Створити локальну офлайн-картку з векторним QR-кодом і відкрити в браузері за замовчуванням",
		"יצירת כרטיס QR וקטורי מקומי ללא חיבור ופתיחתו בדפדפן ברירת המחדל",
		"Jana kad QR vektor luar talian tempatan dan buka dalam pelayar lalai",
	))
	pngFlag := fs.String("png", "", i18n.T20(
		"将高清配对二维码保存为本地 PNG 图片文件（如 ~/.multigravity/pair-qr.png）",
		"將高畫質配對 QR Code 儲存為本機 PNG 圖片檔案（如 ~/.multigravity/pair-qr.png）",
		"Save a crisp pairing QR code PNG image to the specified local path",
		"高精細なペアリング QR コード PNG 画像を指定パスに保存",
		"Net bir eşleştirme QR kodu PNG görselini belirtilen yerel yola kaydet",
		"Lưu hình ảnh PNG mã QR ghép nối rõ nét vào đường dẫn chỉ định",
		"선명한 페어링 QR 코드 PNG 이미지를 지정 경로에 저장",
		"Salvar uma imagem PNG nítida do QR code de pareamento no caminho indicado",
		"Сохранить чёткий PNG с QR-кодом сопряжения по указанному пути",
		"Guardar una imagen PNG nítida del código QR de vinculación en la ruta indicada",
		"Scharfes PNG des Kopplungs-QR-Codes unter dem angegebenen Pfad speichern",
		"Enregistrer une image PNG nette du QR code d'appairage à l'emplacement indiqué",
		"Simpan gambar PNG kode QR pemasangan yang tajam ke jalur lokal yang ditentukan",
		"บันทึกภาพ PNG คิวอาร์โค้ดจับคู่ความคมชัดสูงไปยังเส้นทางที่ระบุ",
		"Salva un'immagine PNG nitida del codice QR di associazione nel percorso locale specificato",
		"Zapisz wyraźny obraz PNG kodu QR parowania w podanej ścieżce lokalnej",
		"حفظ صورة PNG عالية الدقة لرمز QR للإقران في المسار المحلي المحدد",
		"Зберегти чітке PNG-зображення QR-коду сполучення за вказаним локальним шляхом",
		"שמירת תמונת PNG חדה של קוד ה-QR לצימוד בנתיב המקומי שצוין",
		"Simpan imej PNG kod QR pemadanan yang jelas ke laluan tempatan yang ditentukan",
	))
	hubFlag := fs.Bool("hub", false, i18n.T20(
		"签发 6 位局域网 Hub 二次确认码（用于将本机接入 mgy hub）",
		"簽發 6 位區域網路 Hub 二次確認碼（用於將本機接入 mgy hub）",
		"Issue a 6-char LAN Hub confirmation code to pair this host with mgy hub",
		"このホストを mgy hub に接続するための 6 文字 LAN Hub 確認コードを発行",
		"Bu ana bilgisayarı mgy hub ile eşleştirmek için 6 karakterli LAN Hub onay kodu üret",
		"Cấp mã xác nhận LAN Hub 6 ký tự để ghép máy này vào mgy hub",
		"이 호스트를 mgy hub에 페어링하기 위한 6자리 LAN Hub 확인 코드 발급",
		"Emitir um código de confirmação LAN Hub de 6 caracteres para parear este host ao mgy hub",
		"Выдать 6-значный код подтверждения LAN Hub для подключения этого хоста к mgy hub",
		"Emitir un código de confirmación LAN Hub de 6 caracteres para vincular este equipo con mgy hub",
		"6-stelligen LAN-Hub-Bestätigungscode zum Koppeln dieses Hosts mit mgy hub ausstellen",
		"Générer un code de confirmation LAN Hub à 6 caractères pour appairer cet hôte avec mgy hub",
		"Terbitkan kode konfirmasi LAN Hub 6 karakter untuk memasangkan host ini ke mgy hub",
		"ออกรหัสยืนยัน LAN Hub 6 หลักเพื่อจับคู่เครื่องนี้กับ mgy hub",
		"Genera un codice di conferma LAN Hub a 6 caratteri per associare questo host a mgy hub",
		"Wygeneruj 6-znakowy kod potwierdzenia LAN Hub, aby sparować ten host z mgy hub",
		"إصدار رمز تأكيد LAN Hub من 6 أحرف لإقران هذا المضيف مع mgy hub",
		"Видати 6-символьний код підтвердження LAN Hub для сполучення цього вузла з mgy hub",
		"הנפקת קוד אישור LAN Hub בן 6 תווים לצימוד מארח זה עם mgy hub",
		"Keluarkan kod pengesahan LAN Hub 6 aksara untuk memadankan hos ini dengan mgy hub",
	))
	waitFlag := fs.Bool("wait", false, "Wait for the generated pairing session to complete (interactive CLI)")
	waitSessionFlag := fs.String("wait-session", "", "Wait for an existing pairing session_id to complete")
	timeoutFlag := fs.Int("timeout", defaultPairWaitTimeoutSec, "Seconds to wait for pairing completion (1-300)")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp && !opts.JSON {
			return 0
		}
		return emitPairError(opts, deps, cliErrInvalidArgs, err.Error(), nil, nil)
	}
	if fs.NArg() > 0 {
		return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("unexpected arguments for pair: %s", strings.Join(fs.Args(), " ")), nil, nil)
	}
	if *portFlag < 1 || *portFlag > 65535 {
		return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid port %d (expected 1-65535)", *portFlag), nil, nil)
	}
	if *timeoutFlag < 1 || *timeoutFlag > maxPairWaitTimeoutSec {
		return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid timeout %d (expected 1-%d seconds)", *timeoutFlag, maxPairWaitTimeoutSec), nil, nil)
	}

	portExplicit := false
	waitSessionExplicit := false
	timeoutExplicit := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "port":
			portExplicit = true
		case "wait-session":
			waitSessionExplicit = true
		case "timeout":
			timeoutExplicit = true
		}
	})
	effectiveTimeout := *timeoutFlag
	if *waitFlag && !timeoutExplicit {
		effectiveTimeout = maxPairWaitTimeoutSec
	}

	shouldCopy := *copyFlag || *copyShortFlag
	uriOnly := *uriOnlyFlag
	shouldOpen := *openFlag
	pngPath := strings.TrimSpace(*pngFlag)
	waitSessionID := strings.TrimSpace(*waitSessionFlag)

	if waitSessionExplicit {
		if !isValidPairingSessionID(waitSessionID) {
			return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid --wait-session value %q", *waitSessionFlag), nil, nil)
		}
		if *hubFlag || *waitFlag || shouldCopy || uriOnly || shouldOpen || pngPath != "" {
			return emitPairError(opts, deps, cliErrInvalidArgs, "--wait-session cannot be combined with --hub, --wait, --open, --copy, --uri, or --png", nil, nil)
		}
	}
	if *hubFlag && *waitFlag {
		return emitPairError(opts, deps, cliErrInvalidArgs, "--hub cannot be combined with --wait", nil, nil)
	}
	if opts.JSON {
		if *waitFlag {
			return emitPairError(opts, deps, cliErrInvalidArgs, "--wait cannot be combined with --json; run 'mgy pair --json' first and then 'mgy pair --wait-session <session_id> --json'", nil, nil)
		}
		if shouldCopy || uriOnly || shouldOpen || pngPath != "" {
			return emitPairError(opts, deps, cliErrInvalidArgs, "interactive output flags (--open, --copy, --uri, --png) cannot be combined with --json", nil, nil)
		}
	}

	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(3 * time.Second)
	}
	ctx := context.Background()

	disc := discoverLocalGateway(ctx, *portFlag, portExplicit, localDiscoveryDeps{
		httpClient:    client,
		controlHost:   deps.controlHost,
		getDataDir:    deps.getDataDir,
		readRuntime:   deps.readRuntime,
		readGatewayID: deps.readGatewayID,
		probeLockHeld: deps.probeLockHeld,
		isDefaultDir:  deps.isDefaultDir,
	})

	if disc.Probe.Target == nil {
		if disc.Probe.ForeignProcess {
			return emitPairError(opts, deps, cliErrConflict, fmt.Sprintf("port %d is occupied by a non-Multigravity process; refusing to send pairing request", disc.Probe.ForeignPort), nil, map[string]any{"port": disc.Probe.ForeignPort})
		}
		if disc.Probe.ProfileMismatch {
			return emitPairError(opts, deps, cliErrConflict, fmt.Sprintf("gateway on port %d belongs to a different data directory (gateway_id mismatch)", disc.Probe.MismatchPort), nil, map[string]any{"port": disc.Probe.MismatchPort})
		}
		if disc.InterfaceOnlyLive {
			return emitPairError(opts, deps, cliErrConflict, fmt.Sprintf("running gateway (pid=%d) is bound to non-loopback address %s:%d and has no reachable loopback control endpoint", disc.RuntimeMeta.PID, disc.RuntimeMeta.ListenHost, disc.RuntimeMeta.ListenPort), nil, map[string]any{
				"pid":         disc.RuntimeMeta.PID,
				"listen_host": disc.RuntimeMeta.ListenHost,
				"listen_port": disc.RuntimeMeta.ListenPort,
			})
		}
		if disc.LockHeld {
			return emitPairError(opts, deps, cliErrConflict, fmt.Sprintf("instance lock in %s is held by a running gateway with no reachable loopback control endpoint", disc.DataDir), nil, map[string]any{"data_dir": disc.DataDir})
		}
		if opts.JSON {
			return emitPairError(opts, deps, cliErrGatewayOffline, fmt.Sprintf("unable to connect to local Multigravity gateway (port %d)", disc.Listen.Port), nil, map[string]any{"port": disc.Listen.Port})
		}
		printPairOfflineHuman(deps.stderr, disc.Listen.Port)
		return 1
	}

	adminToken := ""
	if deps.readAdminToken != nil {
		adminToken = strings.TrimSpace(deps.readAdminToken())
	}

	// Step 2 of two-step pairing: wait for an existing session_id to finish.
	if waitSessionID != "" {
		return executePairWaitSession(ctx, waitSessionID, effectiveTimeout, disc, adminToken, opts, deps)
	}

	if *hubFlag {
		return executeHubPairCmd(ctx, disc, adminToken, uriOnly, shouldCopy, opts, deps)
	}

	if *waitFlag && !disc.Probe.SupportsLocalPairWait {
		return emitPairError(
			opts,
			deps,
			cliErrConflict,
			"running gateway version does not support --wait pairing session tracking; restart the gateway to upgrade",
			nil,
			map[string]any{"running_version": disc.Probe.Version},
		)
	}

	sessionURL := disc.Listen.ProbeURL + "/api/v1/auth/session"
	if opts.JSON {
		if !disc.Probe.SupportsLocalPairQuiet {
			return emitPairError(
				opts,
				deps,
				cliErrConflict,
				"running gateway version does not advertise quiet pairing support; restart the gateway before running 'mgy pair --json'",
				nil,
				map[string]any{"running_version": disc.Probe.Version},
			)
		}
		sessionURL += "?quiet=1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sessionURL, nil)
	if err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to create pairing request: %v", err), nil, nil)
	}
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	resp, err := client.Do(req)
	if err != nil {
		return emitPairError(opts, deps, cliErrNetworkError, fmt.Sprintf("unable to connect to gateway (%s): %v", disc.Listen.ProbeURL, err), nil, map[string]any{"port": disc.Listen.Port})
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusTooManyRequests {
			retryAfter := parseRetryAfterSeconds(resp.Header.Get("Retry-After"), 60)
			return emitPairError(opts, deps, cliErrRateLimited, "too many pairing session requests; please retry later", &retryAfter, map[string]any{"http_status": resp.StatusCode})
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			if !opts.JSON {
				printPairRefusedHuman(deps.stderr, resp.StatusCode, strings.TrimSpace(string(body)))
				return 1
			}
			return emitPairError(opts, deps, cliErrUnauthorized, "gateway rejected pairing session request: administrator token required", nil, map[string]any{"http_status": resp.StatusCode})
		}
		if !opts.JSON {
			printPairRefusedHuman(deps.stderr, resp.StatusCode, strings.TrimSpace(string(body)))
			return 1
		}
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("gateway refused to issue pairing code (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body))), nil, map[string]any{"http_status": resp.StatusCode})
	}

	var sessionResp struct {
		SessionID string              `json:"session_id"`
		Code      string              `json:"code"`
		URI       string              `json:"uri"`
		ExpiresAt time.Time           `json:"expires_at"`
		Endpoints []auth.EndpointInfo `json:"endpoints"`
	}
	if err := json.Unmarshal(body, &sessionResp); err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to parse gateway pairing response: %v", err), nil, nil)
	}

	if opts.JSON {
		endpoints := sessionResp.Endpoints
		if endpoints == nil {
			endpoints = []auth.EndpointInfo{}
		}
		expiresAtStr := ""
		expiresInSec := 0
		if !sessionResp.ExpiresAt.IsZero() {
			expiresAtStr = sessionResp.ExpiresAt.UTC().Format(time.RFC3339)
			rem := int(sessionResp.ExpiresAt.Sub(nowFn()).Round(time.Second) / time.Second)
			if rem > 0 {
				expiresInSec = rem
			}
		}
		data := cliPairData{
			Mode:             "device",
			SessionID:        sessionResp.SessionID,
			Code:             sessionResp.Code,
			URI:              sessionResp.URI,
			ExpiresAt:        expiresAtStr,
			ExpiresInSeconds: expiresInSec,
			Endpoints:        endpoints,
			GatewayID:        disc.Probe.GatewayID,
			Listen:           disc.Listen,
		}
		if err := writeCLIJSONOK(deps.stdout, "pair", data); err != nil {
			return 1
		}
		return 0
	}

	isTTY := false
	if deps.isTTY != nil {
		isTTY = deps.isTTY()
	}
	outputPairingSessionWithOptions(deps.stdout, deps.stderr, pairingOutputOptions{
		Code:        sessionResp.Code,
		URI:         sessionResp.URI,
		ExpiresAt:   sessionResp.ExpiresAt,
		URIOnly:     uriOnly,
		CopyClip:    shouldCopy,
		OpenBrowser: shouldOpen,
		PNGPath:     pngPath,
		DataDir:     disc.DataDir,
		IsTTY:       isTTY,
		CopyFn:      deps.copyFn,
		OpenFn:      deps.openFn,
	})

	if *waitFlag {
		if strings.TrimSpace(sessionResp.SessionID) == "" || !disc.Probe.SupportsLocalPairWait {
			_, _ = fmt.Fprintln(deps.stderr, "⚠️  Running gateway does not support --wait session tracking.")
			return 1
		}
		return executePairWaitSession(ctx, sessionResp.SessionID, effectiveTimeout, disc, adminToken, opts, deps)
	}
	return 0
}

func executePairWaitSession(
	ctx context.Context,
	sessionID string,
	timeoutSec int,
	disc localDiscoveryResult,
	adminToken string,
	opts globalCLIOptions,
	deps pairDeps,
) int {
	if !disc.Probe.SupportsLocalPairWait {
		return emitPairError(
			opts,
			deps,
			cliErrConflict,
			"running gateway version does not advertise local_pair_wait capability; refusing to send admin_token",
			nil,
			map[string]any{"running_version": disc.Probe.Version},
		)
	}
	if adminToken == "" {
		return emitPairError(opts, deps, cliErrUnauthorized, "admin_token not found for this data directory; cannot authenticate pair wait request", nil, nil)
	}

	waitClient := newWaitHTTPClient(deps.httpClient, time.Duration(timeoutSec)*time.Second+10*time.Second)
	waitCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second+8*time.Second)
	defer cancel()

	waitURL := fmt.Sprintf("%s%s%s/wait?timeout=%d", disc.Listen.ProbeURL, adminPairSessionsPrefix, url.PathEscape(sessionID), timeoutSec)
	req, err := http.NewRequestWithContext(waitCtx, http.MethodGet, waitURL, nil)
	if err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to create pair wait request: %v", err), nil, nil)
	}
	req.Header.Set("Authorization", "Bearer "+adminToken)

	resp, err := waitClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || waitCtx.Err() == context.DeadlineExceeded {
			return emitPairError(opts, deps, cliErrTimeout, fmt.Sprintf("timed out waiting for pairing session %s after %ds", sessionID, timeoutSec), nil, map[string]any{
				"session_id":      sessionID,
				"status":          "timeout",
				"expired":         false,
				"timeout_seconds": timeoutSec,
			})
		}
		return emitPairError(opts, deps, cliErrNetworkError, fmt.Sprintf("failed to contact gateway pair wait endpoint: %v", err), nil, map[string]any{"session_id": sessionID})
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return emitPairError(opts, deps, cliErrUnauthorized, "gateway rejected pair wait request: admin_token unauthorized or non-loopback", nil, map[string]any{"http_status": resp.StatusCode})
	case http.StatusNotFound:
		return emitPairError(opts, deps, cliErrNotFound, fmt.Sprintf("pairing session %s not found", sessionID), nil, map[string]any{"session_id": sessionID})
	case http.StatusBadRequest:
		return emitPairError(opts, deps, cliErrInvalidArgs, fmt.Sprintf("invalid pair wait request: %s", strings.TrimSpace(string(body))), nil, map[string]any{"session_id": sessionID})
	case http.StatusServiceUnavailable:
		return emitPairError(opts, deps, cliErrGatewayOffline, "gateway is shutting down while waiting for pairing session", nil, map[string]any{"session_id": sessionID, "http_status": resp.StatusCode})
	case http.StatusOK:
	default:
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("gateway pair wait endpoint returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))), nil, map[string]any{"http_status": resp.StatusCode})
	}

	var waitResp struct {
		OK        bool                      `json:"ok"`
		SessionID string                    `json:"session_id"`
		Status    string                    `json:"status"`
		ExpiresAt string                    `json:"expires_at"`
		Device    *auth.PairedDeviceSummary `json:"device"`
	}
	if err := json.Unmarshal(body, &waitResp); err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to parse gateway pair wait response: %v", err), nil, nil)
	}

	switch waitResp.Status {
	case "paired":
		if opts.JSON {
			data := cliPairWaitData{
				Mode:      "wait",
				SessionID: waitResp.SessionID,
				Status:    "paired",
				Paired:    true,
				Expired:   false,
				ExpiresAt: waitResp.ExpiresAt,
				Device:    waitResp.Device,
			}
			if err := writeCLIJSONOK(deps.stdout, "pair", data); err != nil {
				return 1
			}
			return 0
		}
		devLabel := ""
		if waitResp.Device != nil {
			devLabel = fmt.Sprintf("%s (%s, %s)", waitResp.Device.DeviceName, waitResp.Device.Platform, waitResp.Device.DeviceID)
		}
		_, _ = fmt.Fprintf(deps.stdout, "✅ Paired device: %s\n", devLabel)
		return 0

	case "failed":
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("pairing session %s failed on gateway while persisting device credentials", sessionID), nil, map[string]any{
			"session_id": sessionID,
			"status":     "failed",
			"expired":    false,
			"expires_at": waitResp.ExpiresAt,
		})

	case "expired":
		return emitPairError(opts, deps, cliErrTimeout, fmt.Sprintf("pairing session %s expired before a device paired", sessionID), nil, map[string]any{
			"session_id": sessionID,
			"status":     "expired",
			"expired":    true,
			"expires_at": waitResp.ExpiresAt,
		})

	default:
		return emitPairError(opts, deps, cliErrTimeout, fmt.Sprintf("timed out waiting for pairing session %s after %ds", sessionID, timeoutSec), nil, map[string]any{
			"session_id":      sessionID,
			"status":          "timeout",
			"expired":         false,
			"expires_at":      waitResp.ExpiresAt,
			"timeout_seconds": timeoutSec,
		})
	}
}

func executeHubPairCmd(
	ctx context.Context,
	disc localDiscoveryResult,
	adminToken string,
	uriOnly bool,
	shouldCopy bool,
	opts globalCLIOptions,
	deps pairDeps,
) int {
	client := deps.httpClient
	if client == nil {
		client = newLocalStatusHTTPClient(3 * time.Second)
	}
	u := disc.Listen.ProbeURL + "/api/v1/hub/pair-code"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to create hub pair request: %v", err), nil, nil)
	}
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return emitPairError(opts, deps, cliErrNetworkError, fmt.Sprintf("unable to connect to gateway (%s): %v", disc.Listen.ProbeURL, err), nil, map[string]any{"port": disc.Listen.Port})
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusTooManyRequests {
			retryAfter := parseRetryAfterSeconds(resp.Header.Get("Retry-After"), 60)
			return emitPairError(opts, deps, cliErrRateLimited, "too many hub pairing requests; please retry later", &retryAfter, map[string]any{"http_status": resp.StatusCode})
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return emitPairError(opts, deps, cliErrUnauthorized, fmt.Sprintf("failed to issue Hub confirmation code (HTTP %d): unauthorized", resp.StatusCode), nil, map[string]any{"http_status": resp.StatusCode})
		}
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to issue Hub confirmation code (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body))), nil, map[string]any{"http_status": resp.StatusCode})
	}

	var codeResp hub.HubPairCodeResponse
	if err := json.Unmarshal(body, &codeResp); err != nil {
		return emitPairError(opts, deps, cliErrInternalError, fmt.Sprintf("failed to parse hub pair response: %v", err), nil, nil)
	}

	if opts.JSON {
		data := cliHubPairData{
			Mode:             "hub",
			Code:             codeResp.Code,
			FormattedCode:    codeResp.FormattedCode,
			NodeName:         codeResp.NodeName,
			LANURL:           codeResp.LANURL,
			ExpiresInSeconds: codeResp.ExpiresIn,
			Listen:           disc.Listen,
		}
		if err := writeCLIJSONOK(deps.stdout, "pair", data); err != nil {
			return 1
		}
		return 0
	}

	target := codeResp.LANURL
	if target == "" {
		target = codeResp.NodeName
	}
	if uriOnly {
		_, _ = fmt.Fprintln(deps.stdout, codeResp.Code)
	} else {
		_, _ = fmt.Fprintln(deps.stdout)
		_, _ = fmt.Fprintln(deps.stdout, "  ==================================================================")
		_, _ = fmt.Fprint(deps.stdout, i18n.Sprintf20(
			"    🔐 Hub 局域网接入确认码 (%s)\n    确认码:  %s   (%d 秒内有效，限试 3 次)\n    在 Hub 端运行:  mgy hub pair %s -code %s\n",
			"    🔐 Hub 區域網路連線確認碼 (%s)\n    確認碼:  %s   (%d 秒內有效，限試 3 次)\n    在 Hub 端執行:  mgy hub pair %s -code %s\n",
			"    🔐 LAN Hub Confirmation Code (%s)\n    Code:  %s   (Valid %ds, max 3 tries)\n    Run on Hub:  mgy hub pair %s -code %s\n",
			"    🔐 LAN Hub 確認コード (%s)\n    コード:  %s   (%d 秒間有効・最大 3 回)\n    Hub 側で実行:  mgy hub pair %s -code %s\n",
			"    🔐 Yerel Ağ Hub Onay Kodu (%s)\n    Kod:  %s   (%d sn geçerli, en fazla 3 deneme)\n    Hub üzerinde çalıştırın:  mgy hub pair %s -code %s\n",
			"    🔐 Mã xác nhận LAN Hub (%s)\n    Mã:  %s   (Hiệu lực %d giây, tối đa 3 lần thử)\n    Chạy trên Hub:  mgy hub pair %s -code %s\n",
			"    🔐 LAN Hub 확인 코드 (%s)\n    코드:  %s   (%d초 유효, 최대 3회 시도)\n    Hub에서 실행:  mgy hub pair %s -code %s\n",
			"    🔐 Código de confirmação LAN Hub (%s)\n    Código:  %s   (Válido por %ds, máx. 3 tentativas)\n    Execute no Hub:  mgy hub pair %s -code %s\n",
			"    🔐 Код подтверждения LAN Hub (%s)\n    Код:  %s   (действует %d с, макс. 3 попытки)\n    Выполните на Hub:  mgy hub pair %s -code %s\n",
			"    🔐 Código de confirmación LAN Hub (%s)\n    Código:  %s   (válido %d s, máx. 3 intentos)\n    Ejecuta en el Hub:  mgy hub pair %s -code %s\n",
			"    🔐 LAN-Hub-Bestätigungscode (%s)\n    Code:  %s   (gültig %d s, max. 3 Versuche)\n    Auf dem Hub ausführen:  mgy hub pair %s -code %s\n",
			"    🔐 Code de confirmation LAN Hub (%s)\n    Code :  %s   (valide %d s, 3 essais max)\n    Exécuter sur le Hub :  mgy hub pair %s -code %s\n",
			"    🔐 Kode Konfirmasi LAN Hub (%s)\n    Kode:  %s   (berlaku %d dtk, maks. 3 percobaan)\n    Jalankan di Hub:  mgy hub pair %s -code %s\n",
			"    🔐 รหัสยืนยัน LAN Hub (%s)\n    รหัส:  %s   (ใช้ได้ %d วินาที ลองได้สูงสุด 3 ครั้ง)\n    รันบน Hub:  mgy hub pair %s -code %s\n",
			"    🔐 Codice di conferma LAN Hub (%s)\n    Codice:  %s   (Valido %d s, max 3 tentativi)\n    Esegui sull'Hub:  mgy hub pair %s -code %s\n",
			"    🔐 Kod potwierdzenia LAN Hub (%s)\n    Kod:  %s   (Ważny %d s, maks. 3 próby)\n    Uruchom na Hub:  mgy hub pair %s -code %s\n",
			"    🔐 رمز تأكيد LAN Hub (%s)\n    الرمز:  %s   (صالح لمدة %ds، بحد أقصى 3 محاولات)\n    نفّذ على Hub:  mgy hub pair %s -code %s\n",
			"    🔐 Код підтвердження LAN Hub (%s)\n    Код:  %s   (діє %d с, макс. 3 спроби)\n    Виконайте на Hub:  mgy hub pair %s -code %s\n",
			"    🔐 קוד אישור LAN Hub (%s)\n    קוד:  %s   (תקף ל-%d שניות, עד 3 ניסיונות)\n    הרץ על ה-Hub:  mgy hub pair %s -code %s\n",
			"    🔐 Kod Pengesahan LAN Hub (%s)\n    Kod:  %s   (Sah %ds, maks. 3 cubaan)\n    Jalankan pada Hub:  mgy hub pair %s -code %s\n",
			codeResp.NodeName, codeResp.FormattedCode, codeResp.ExpiresIn, target, codeResp.Code,
		))
		_, _ = fmt.Fprintln(deps.stdout, "  ==================================================================")
		_, _ = fmt.Fprintln(deps.stdout)
	}
	if shouldCopy && deps.copyFn != nil {
		if err := deps.copyFn(codeResp.Code); err != nil {
			_, _ = fmt.Fprintf(deps.stderr, i18n.T20(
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
			_, _ = fmt.Fprint(deps.stdout, i18n.T20(
				"  ✅ Hub 确认码已复制到剪贴板。\n\n",
				"  ✅ Hub 確認碼已複製到剪貼簿。\n\n",
				"  ✅ Hub confirmation code copied to clipboard.\n\n",
				"  ✅ Hub 確認コードをクリップボードにコピーしました。\n\n",
				"  ✅ Hub onay kodu panoya kopyalandı.\n\n",
				"  ✅ Đã sao chép mã xác nhận Hub vào bảng nhớ tạm.\n\n",
				"  ✅ Hub 확인 코드를 클립보드에 복사했습니다.\n\n",
				"  ✅ Código de confirmação do Hub copiado para a área de transferência.\n\n",
				"  ✅ Код подтверждения Hub скопирован в буфер обмена.\n\n",
				"  ✅ Código de confirmación del Hub copiado al portapapeles.\n\n",
				"  ✅ Hub-Bestätigungscode in die Zwischenablage kopiert.\n\n",
				"  ✅ Code de confirmation Hub copié dans le presse-papiers.\n\n",
				"  ✅ Kode konfirmasi Hub disalin ke papan klip.\n\n",
				"  ✅ คัดลอกรหัสยืนยัน Hub ไปยังคลิปบอร์ดแล้ว\n\n",
				"  ✅ Codice di conferma Hub copiato negli appunti.\n\n",
				"  ✅ Kod potwierdzenia Hub skopiowano do schowka.\n\n",
				"  ✅ تم نسخ رمز تأكيد Hub إلى الحافظة.\n\n",
				"  ✅ Код підтвердження Hub скопійовано в буфер обміну.\n\n",
				"  ✅ קוד האישור של Hub הועתק ללוח.\n\n",
				"  ✅ Kod pengesahan Hub disalin ke papan keratan.\n\n",
			))
		}
	}
	return 0
}

func newWaitHTTPClient(base *http.Client, timeout time.Duration) *http.Client {
	if base == nil {
		return newLocalStatusHTTPClient(timeout)
	}
	cp := *base
	cp.Timeout = timeout
	return &cp
}

func parseRetryAfterSeconds(raw string, fallback int) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback
	}
	if sec, err := strconv.Atoi(trimmed); err == nil && sec > 0 {
		return sec
	}
	if t, err := http.ParseTime(trimmed); err == nil {
		sec := int(time.Until(t).Round(time.Second) / time.Second)
		if sec > 0 {
			return sec
		}
	}
	return fallback
}

func emitPairError(opts globalCLIOptions, deps pairDeps, code, msg string, retryAfter *int, details map[string]any) int {
	if opts.JSON {
		_ = writeCLIJSONError(deps.stdout, "pair", code, msg, retryAfter, details)
		return 1
	}
	_, _ = fmt.Fprintf(deps.stderr, "❌ %s\n", msg)
	return 1
}

func printPairOfflineHuman(errOut io.Writer, targetPort int) {
	_, _ = fmt.Fprint(errOut, i18n.Sprintf20(
		"❌ 无法连接到网关 (端口 %d)\n",
		"❌ 無法連線到閘道 (連接埠 %d)\n",
		"❌ Unable to connect to gateway (port %d)\n",
		"❌ ゲートウェイ (ポート %d) に接続できません\n",
		"❌ Gateway'e bağlanılamadı (port %d)\n",
		"❌ Không thể kết nối tới Gateway (cổng %d)\n",
		"❌ 게이트웨이에 연결할 수 없습니다 (포트 %d)\n",
		"❌ Não foi possível conectar ao Gateway (porta %d)\n",
		"❌ Не удалось подключиться к шлюзу (порт %d)\n",
		"❌ No se pudo conectar al Gateway (puerto %d)\n",
		"❌ Verbindung zum Gateway fehlgeschlagen (Port %d)\n",
		"❌ Impossible de se connecter à la passerelle (port %d)\n",
		"❌ Tidak dapat terhubung ke gateway (port %d)\n",
		"❌ ไม่สามารถเชื่อมต่อเกตเวย์ได้ (พอร์ต %d)\n",
		"❌ Impossibile connettersi al gateway (porta %d)\n",
		"❌ Nie można połączyć się z bramą (port %d)\n",
		"❌ تعذّر الاتصال بالبوابة (المنفذ %d)\n",
		"❌ Не вдалося підключитися до шлюзу (порт %d)\n",
		"❌ לא ניתן להתחבר לשער (פורט %d)\n",
		"❌ Tidak dapat menyambung ke get laluan (port %d)\n",
		targetPort,
	))
	_, _ = fmt.Fprint(errOut, i18n.T20(
		"   请确认网关是否已在运行 (启动命令: mgy 或 mgy run)\n",
		"   請確認閘道是否已在執行 (啟動指令: mgy 或 mgy run)\n",
		"   Please make sure the gateway is running (start with: mgy or mgy run)\n",
		"   ゲートウェイが起動しているか確認してください (起動コマンド: mgy または mgy run)\n",
		"   Lütfen Gateway'in çalıştığından emin olun (başlatma komutu: mgy veya mgy run)\n",
		"   Hãy đảm bảo Gateway đang chạy (khởi động bằng: mgy hoặc mgy run)\n",
		"   게이트웨이가 실행 중인지 확인하세요 (시작 명령: mgy 또는 mgy run)\n",
		"   Verifique se o Gateway está em execução (inicie com: mgy ou mgy run)\n",
		"   Убедитесь, что шлюз запущен (команда запуска: mgy или mgy run)\n",
		"   Asegúrate de que el Gateway esté en ejecución (inicia con: mgy o mgy run)\n",
		"   Stelle sicher, dass das Gateway läuft (Startbefehl: mgy oder mgy run)\n",
		"   Assurez-vous que la passerelle est en cours d'exécution (lancez avec : mgy ou mgy run)\n",
		"   Pastikan gateway sedang berjalan (mulai dengan: mgy atau mgy run)\n",
		"   กรุณาตรวจสอบว่าเกตเวย์กำลังทำงานอยู่ (เริ่มด้วย: mgy หรือ mgy run)\n",
		"   Assicurati che il gateway sia in esecuzione (avvia con: mgy o mgy run)\n",
		"   Upewnij się, że brama jest uruchomiona (uruchom za pomocą: mgy lub mgy run)\n",
		"   يرجى التأكد من أن البوابة قيد التشغيل (شغّلها عبر: mgy أو mgy run)\n",
		"   Переконайтеся, що шлюз запущено (команда запуску: mgy або mgy run)\n",
		"   אנא ודא שהשער פועל (הפעל באמצעות: mgy או mgy run)\n",
		"   Sila pastikan get laluan sedang berjalan (mulakan dengan: mgy atau mgy run)\n",
	))
}

func printPairRefusedHuman(errOut io.Writer, statusCode int, body string) {
	_, _ = fmt.Fprint(errOut, i18n.Sprintf20(
		"❌ 网关拒绝签发配对码 (HTTP %d): %s\n",
		"❌ 閘道拒絕簽發配對碼 (HTTP %d): %s\n",
		"❌ Gateway refused to issue pairing code (HTTP %d): %s\n",
		"❌ ゲートウェイがペアリングコードの発行を拒否しました (HTTP %d): %s\n",
		"❌ Gateway eşleştirme kodu üretmeyi reddetti (HTTP %d): %s\n",
		"❌ Gateway từ chối cấp mã ghép nối (HTTP %d): %s\n",
		"❌ 게이트웨이가 페어링 코드 발급을 거부했습니다 (HTTP %d): %s\n",
		"❌ O Gateway recusou emitir o código de pareamento (HTTP %d): %s\n",
		"❌ Шлюз отклонил выдачу кода сопряжения (HTTP %d): %s\n",
		"❌ El Gateway rechazó emitir el código de vinculación (HTTP %d): %s\n",
		"❌ Gateway hat die Ausgabe des Kopplungscodes abgelehnt (HTTP %d): %s\n",
		"❌ La passerelle a refusé de générer un code d'appairage (HTTP %d) : %s\n",
		"❌ Gateway menolak menerbitkan kode pemasangan (HTTP %d): %s\n",
		"❌ เกตเวย์ปฏิเสธการออกรหัสจับคู่ (HTTP %d): %s\n",
		"❌ Il gateway ha rifiutato di emettere il codice di associazione (HTTP %d): %s\n",
		"❌ Brama odmówiła wygenerowania kodu parowania (HTTP %d): %s\n",
		"❌ رفضت البوابة إصدار رمز الإقران (HTTP %d): %s\n",
		"❌ Шлюз відхилив видачу коду сполучення (HTTP %d): %s\n",
		"❌ השער סירב להנפיק קוד צימוד (HTTP %d): %s\n",
		"❌ Get laluan menolak untuk mengeluarkan kod pemadanan (HTTP %d): %s\n",
		statusCode, body,
	))
	if statusCode == http.StatusUnauthorized {
		_, _ = fmt.Fprint(errOut, i18n.T20(
			"   提示: 请确认管理员令牌已配置在环境变量 MULTIGRAVITY_ADMIN_TOKEN 或 ~/.multigravity/admin_token。\n",
			"   提示: 請確認管理員權杖已設定在環境變數 MULTIGRAVITY_ADMIN_TOKEN 或 ~/.multigravity/admin_token。\n",
			"   Tip: Please ensure admin token is configured in MULTIGRAVITY_ADMIN_TOKEN or ~/.multigravity/admin_token.\n",
			"   ヒント: MULTIGRAVITY_ADMIN_TOKEN または ~/.multigravity/admin_token に管理者トークンが設定されているか確認してください。\n",
			"   İpucu: Yönetici Token'ının MULTIGRAVITY_ADMIN_TOKEN ortam değişkeninde veya ~/.multigravity/admin_token dosyasında tanımlı olduğundan emin olun.\n",
			"   Mẹo: Hãy kiểm tra token quản trị trong MULTIGRAVITY_ADMIN_TOKEN hoặc ~/.multigravity/admin_token.\n",
			"   팁: MULTIGRAVITY_ADMIN_TOKEN 환경 변수 또는 ~/.multigravity/admin_token에 관리자 토큰이 설정되어 있는지 확인하세요.\n",
			"   Dica: Verifique se o token de administrador está em MULTIGRAVITY_ADMIN_TOKEN ou ~/.multigravity/admin_token.\n",
			"   Совет: проверьте токен администратора в MULTIGRAVITY_ADMIN_TOKEN или ~/.multigravity/admin_token.\n",
			"   Consejo: verifica que el token de administrador esté en MULTIGRAVITY_ADMIN_TOKEN o ~/.multigravity/admin_token.\n",
			"   Tipp: Prüfe, ob das Admin-Token in MULTIGRAVITY_ADMIN_TOKEN oder ~/.multigravity/admin_token gesetzt ist.\n",
			"   Astuce : vérifiez que le jeton d'administration est défini dans MULTIGRAVITY_ADMIN_TOKEN ou ~/.multigravity/admin_token.\n",
			"   Tip: Pastikan token admin sudah diatur di MULTIGRAVITY_ADMIN_TOKEN atau ~/.multigravity/admin_token.\n",
			"   เคล็ดลับ: กรุณาตรวจสอบว่าได้ตั้งค่าโทเค็นผู้ดูแลใน MULTIGRAVITY_ADMIN_TOKEN หรือ ~/.multigravity/admin_token แล้ว\n",
			"   Suggerimento: verifica che il Token amministratore sia configurato in MULTIGRAVITY_ADMIN_TOKEN o ~/.multigravity/admin_token.\n",
			"   Wskazówka: upewnij się, że Token administratora jest skonfigurowany w MULTIGRAVITY_ADMIN_TOKEN lub ~/.multigravity/admin_token.\n",
			"   تلميح: تأكد من إعداد admin token في MULTIGRAVITY_ADMIN_TOKEN أو ~/.multigravity/admin_token.\n",
			"   Порада: переконайтеся, що токен адміністратора налаштовано в MULTIGRAVITY_ADMIN_TOKEN або ~/.multigravity/admin_token.\n",
			"   טיפ: ודא שטוקן הניהול מוגדר במשתנה הסביבה MULTIGRAVITY_ADMIN_TOKEN או ב-~/.multigravity/admin_token.\n",
			"   Tip: Sila pastikan token pentadbir dikonfigurasikan dalam MULTIGRAVITY_ADMIN_TOKEN atau ~/.multigravity/admin_token.\n",
		))
	}
}
