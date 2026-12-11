package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/procutil"
	"antigravity-mobile/internal/securefile"
)

const (
	pairQRHTMLFilename     = "pair-qr.html"
	pairQRPNGFilename      = "pair-qr.png"
	openBrowserConfirmWait = 1500 * time.Millisecond
	wslPathTimeout         = 2 * time.Second
)

type openCmdSpec struct {
	name string
	args []string
}

func isInteractiveFile(f *os.File) bool {
	if f == nil {
		return false
	}
	return isInteractiveFileWithEnv(f, runtime.GOOS, os.Getenv)
}

func isInteractiveFileWithEnv(f *os.File, goos string, getenv func(string) string) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	if fi.Mode()&os.ModeCharDevice != 0 {
		return true
	}
	// On Windows, MSYS2 / Git Bash (mintty) exposes stdout as a named pipe rather than a console handle.
	if goos == "windows" && getenv != nil {
		msys := strings.TrimSpace(getenv("MSYSTEM"))
		term := strings.TrimSpace(getenv("TERM"))
		if msys != "" && term != "" && !strings.EqualFold(term, "dumb") {
			return true
		}
	}
	return false
}

func expandHomePath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			if trimmed == "~" {
				return home
			}
			return filepath.Join(home, trimmed[2:])
		}
	}
	return trimmed
}

func resolvePairingOutputPath(rawPath, defaultFilename string) (string, error) {
	cleaned := expandHomePath(rawPath)
	if cleaned == "" {
		return "", errors.New("output path is empty")
	}
	if strings.HasSuffix(rawPath, "/") || strings.HasSuffix(rawPath, `\`) {
		cleaned = filepath.Join(cleaned, defaultFilename)
	} else if fi, err := os.Stat(cleaned); err == nil && fi.IsDir() {
		cleaned = filepath.Join(cleaned, defaultFilename)
	}
	absPath, err := filepath.Abs(cleaned)
	if err != nil {
		return filepath.Clean(cleaned), nil
	}
	return absPath, nil
}

// writePrivateFile atomically writes data to targetPath with owner-only permissions
// (0600 on Unix; protected current-user-only DACL on Windows), refusing to overwrite symlinks.
func writePrivateFile(targetPath string, data []byte) error {
	return securefile.WriteFileAtomic(targetPath, data)
}

func isRemoteSSHSession(getenv func(string) string) bool {
	if getenv == nil {
		return false
	}
	return strings.TrimSpace(getenv("SSH_CONNECTION")) != "" ||
		strings.TrimSpace(getenv("SSH_TTY")) != ""
}

func isWSLSession(getenv func(string) string) bool {
	if getenv == nil {
		return false
	}
	return strings.TrimSpace(getenv("WSL_DISTRO_NAME")) != "" ||
		strings.TrimSpace(getenv("WSL_INTEROP")) != ""
}

func convertToWSLWindowsPath(linuxPath string) (string, error) {
	wslpathBin, err := exec.LookPath("wslpath")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), wslPathTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, wslpathBin, "-w", linuxPath).Output()
	if err != nil {
		return "", err
	}
	winPath := strings.TrimSpace(string(out))
	if winPath == "" {
		return "", errors.New("wslpath returned empty path")
	}
	return winPath, nil
}

func selectOpenFileCommand(
	goos string,
	targetPath string,
	getenv func(string) string,
	lookPath func(string) (string, error),
	wslPathFn func(string) (string, error),
) (openCmdSpec, error) {
	has := func(bin string) (string, bool) {
		p, err := lookPath(bin)
		if err != nil || strings.TrimSpace(p) == "" {
			return "", false
		}
		return p, true
	}

	switch goos {
	case "darwin":
		if isRemoteSSHSession(getenv) {
			return openCmdSpec{}, errors.New("remote SSH session detected; cannot open local browser")
		}
		if p, ok := has("open"); ok {
			return openCmdSpec{name: p, args: []string{targetPath}}, nil
		}
		return openCmdSpec{}, errors.New("macOS 'open' command not found")

	case "windows":
		if isRemoteSSHSession(getenv) {
			return openCmdSpec{}, errors.New("remote SSH session detected; cannot open local browser")
		}
		if p, ok := has("rundll32.exe"); ok {
			return openCmdSpec{name: p, args: []string{"url.dll,FileProtocolHandler", targetPath}}, nil
		}
		if p, ok := has("cmd.exe"); ok {
			return openCmdSpec{name: p, args: []string{"/c", "start", "", targetPath}}, nil
		}
		return openCmdSpec{}, errors.New("no Windows shell opener available")

	default:
		// WSL2 can hand off local HTML files directly to the host Windows browser.
		if isWSLSession(getenv) && !isRemoteSSHSession(getenv) {
			winPath := targetPath
			if wslPathFn != nil {
				if converted, err := wslPathFn(targetPath); err == nil && strings.TrimSpace(converted) != "" {
					winPath = converted
				}
			}
			if p, ok := has("rundll32.exe"); ok {
				return openCmdSpec{name: p, args: []string{"url.dll,FileProtocolHandler", winPath}}, nil
			}
			if p, ok := has("explorer.exe"); ok {
				return openCmdSpec{name: p, args: []string{winPath}}, nil
			}
		}

		hasGUI := getenv != nil && (strings.TrimSpace(getenv("WAYLAND_DISPLAY")) != "" || strings.TrimSpace(getenv("DISPLAY")) != "")
		if !hasGUI {
			return openCmdSpec{}, errors.New("headless session (no DISPLAY/WAYLAND_DISPLAY); cannot open local browser")
		}
		if p, ok := has("xdg-open"); ok {
			return openCmdSpec{name: p, args: []string{targetPath}}, nil
		}
		if p, ok := has("gio"); ok {
			return openCmdSpec{name: p, args: []string{"open", targetPath}}, nil
		}
		return openCmdSpec{}, errors.New("neither xdg-open nor gio found")
	}
}

func openLocalFileInBrowser(targetPath string) error {
	spec, err := selectOpenFileCommand(runtime.GOOS, targetPath, os.Getenv, exec.LookPath, convertToWSLWindowsPath)
	if err != nil {
		return err
	}

	cmd := procutil.HideWindow(exec.Command(spec.name, spec.args...))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: %w", spec.name, err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	timer := time.NewTimer(openBrowserConfirmWait)
	defer timer.Stop()

	select {
	case err := <-done:
		if err != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return fmt.Errorf("%s: %w (%s)", spec.name, err, msg)
			}
			return fmt.Errorf("%s: %w", spec.name, err)
		}
		return nil
	case <-timer.C:
		// Opener (e.g. xdg-open) stayed running to host the launched browser; treat as launched.
		return nil
	}
}

type pairingOutputOptions struct {
	Code        string
	URI         string
	ExpiresAt   time.Time
	URIOnly     bool
	CopyClip    bool
	OpenBrowser bool
	PNGPath     string
	DataDir     string
	IsTTY       bool
	CopyFn      func(string) error
	OpenFn      func(string) error
}

func outputPairingSessionWithOptions(out io.Writer, errOut io.Writer, opts pairingOutputOptions) {
	statusWriter := out
	if opts.URIOnly {
		// Keep stdout strictly pure single-line URI when -uri is requested.
		statusWriter = errOut
	}

	var savedPNGPath string
	if strings.TrimSpace(opts.PNGPath) != "" {
		resolvedPNG, err := resolvePairingOutputPath(opts.PNGPath, pairQRPNGFilename)
		if err != nil {
			fmt.Fprintf(errOut, i18n.T20(
				"  ⚠️  无法解析 PNG 输出路径: %v\n",
				"  ⚠️  無法解析 PNG 輸出路徑: %v\n",
				"  ⚠️  Invalid PNG output path: %v\n",
				"  ⚠️  PNG 出力パスが無効です: %v\n",
				"  ⚠️  Geçersiz PNG çıktı yolu: %v\n",
				"  ⚠️  Đường dẫn xuất PNG không hợp lệ: %v\n",
				"  ⚠️  PNG 출력 경로가 올바르지 않아요: %v\n",
				"  ⚠️  Caminho de saída PNG inválido: %v\n",
				"  ⚠️  Недопустимый путь для PNG: %v\n",
				"  ⚠️  Ruta de salida PNG no válida: %v\n",
				"  ⚠️  Ungültiger PNG-Ausgabepfad: %v\n",
				"  ⚠️  Chemin de sortie PNG invalide : %v\n",
				"  ⚠️  Jalur keluaran PNG tidak valid: %v\n",
				"  ⚠️  เส้นทางเอาต์พุต PNG ไม่ถูกต้อง: %v\n",
				"  ⚠️  Percorso di output PNG non valido: %v\n",
				"  ⚠️  Nieprawidłowa ścieżka wyjściowa PNG: %v\n",
				"  ⚠️  مسار إخراج PNG غير صالح: %v\n",
				"  ⚠️  Недійсний шлях виводу PNG: %v\n",
				"  ⚠️  נתיב פלט PNG לא תקין: %v\n",
				"  ⚠️  Laluan output PNG tidak sah: %v\n",
			), err)
		} else if pngBytes, err := auth.EncodePairingQRCodePNG(opts.URI, auth.DefaultPairingQRPNGSize); err != nil {
			fmt.Fprintf(errOut, i18n.T20(
				"  ⚠️  生成 PNG 二维码失败: %v\n",
				"  ⚠️  產生 PNG QR Code 失敗: %v\n",
				"  ⚠️  Failed to generate PNG QR code: %v\n",
				"  ⚠️  PNG QR コードの生成に失敗しました: %v\n",
				"  ⚠️  PNG QR kodu oluşturulamadı: %v\n",
				"  ⚠️  Không thể tạo mã QR PNG: %v\n",
				"  ⚠️  PNG QR 코드를 생성하지 못했어요: %v\n",
				"  ⚠️  Falha ao gerar o QR code PNG: %v\n",
				"  ⚠️  Не удалось создать PNG QR-код: %v\n",
				"  ⚠️  No se pudo generar el código QR PNG: %v\n",
				"  ⚠️  PNG-QR-Code konnte nicht erzeugt werden: %v\n",
				"  ⚠️  Échec de la génération du QR code PNG : %v\n",
				"  ⚠️  Gagal membuat kode QR PNG: %v\n",
				"  ⚠️  สร้างคิวอาร์โค้ด PNG ไม่สำเร็จ: %v\n",
				"  ⚠️  Impossibile generare il codice QR PNG: %v\n",
				"  ⚠️  Nie udało się wygenerować kodu QR PNG: %v\n",
				"  ⚠️  فشل إنشاء رمز QR بصيغة PNG: %v\n",
				"  ⚠️  Не вдалося згенерувати PNG QR-код: %v\n",
				"  ⚠️  יצירת קוד QR בפורמט PNG נכשלה: %v\n",
				"  ⚠️  Gagal menjana kod QR PNG: %v\n",
			), err)
		} else if err := writePrivateFile(resolvedPNG, pngBytes); err != nil {
			fmt.Fprintf(errOut, i18n.T20(
				"  ⚠️  写入 PNG 二维码失败 (%s): %v\n",
				"  ⚠️  寫入 PNG QR Code 失敗 (%s): %v\n",
				"  ⚠️  Failed to write PNG QR code (%s): %v\n",
				"  ⚠️  PNG QR コードの書き込みに失敗しました (%s): %v\n",
				"  ⚠️  PNG QR kodu yazılamadı (%s): %v\n",
				"  ⚠️  Không thể ghi mã QR PNG (%s): %v\n",
				"  ⚠️  PNG QR 코드를 저장하지 못했어요 (%s): %v\n",
				"  ⚠️  Falha ao gravar o QR code PNG (%s): %v\n",
				"  ⚠️  Не удалось сохранить PNG QR-код (%s): %v\n",
				"  ⚠️  No se pudo guardar el código QR PNG (%s): %v\n",
				"  ⚠️  PNG-QR-Code konnte nicht geschrieben werden (%s): %v\n",
				"  ⚠️  Échec de l'enregistrement du QR code PNG (%s) : %v\n",
				"  ⚠️  Gagal menyimpan kode QR PNG (%s): %v\n",
				"  ⚠️  บันทึกคิวอาร์โค้ด PNG ไม่สำเร็จ (%s): %v\n",
				"  ⚠️  Impossibile salvare il codice QR PNG (%s): %v\n",
				"  ⚠️  Nie udało się zapisać kodu QR PNG (%s): %v\n",
				"  ⚠️  فشل كتابة رمز QR بصيغة PNG (%s): %v\n",
				"  ⚠️  Не вдалося зберегти PNG QR-код (%s): %v\n",
				"  ⚠️  שמירת קוד ה-QR בפורמט PNG נכשלה (%s): %v\n",
				"  ⚠️  Gagal menulis kod QR PNG (%s): %v\n",
			), resolvedPNG, err)
		} else {
			savedPNGPath = resolvedPNG
		}
	}

	var savedHTMLPath string
	var openedBrowser bool
	if opts.OpenBrowser {
		dataDir := strings.TrimSpace(opts.DataDir)
		if dataDir == "" {
			dataDir = config.GetDataDir()
		}
		htmlPath := filepath.Join(dataDir, pairQRHTMLFilename)
		if htmlDoc, err := auth.RenderPairingCardHTML(opts.Code, opts.URI, opts.ExpiresAt); err != nil {
			fmt.Fprintf(errOut, i18n.T20(
				"  ⚠️  生成本地配对卡片失败: %v\n",
				"  ⚠️  產生本機配對卡片失敗: %v\n",
				"  ⚠️  Failed to render local pairing card: %v\n",
				"  ⚠️  ローカルペアリングカードの生成に失敗しました: %v\n",
				"  ⚠️  Yerel eşleştirme kartı oluşturulamadı: %v\n",
				"  ⚠️  Không thể tạo thẻ ghép nối cục bộ: %v\n",
				"  ⚠️  로컬 페어링 카드를 생성하지 못했어요: %v\n",
				"  ⚠️  Falha ao gerar o cartão de pareamento local: %v\n",
				"  ⚠️  Не удалось создать локальную карточку сопряжения: %v\n",
				"  ⚠️  No se pudo generar la tarjeta local de vinculación: %v\n",
				"  ⚠️  Lokale Kopplungskarte konnte nicht erstellt werden: %v\n",
				"  ⚠️  Échec de la génération de la carte d'appairage locale : %v\n",
				"  ⚠️  Gagal membuat kartu pemasangan lokal: %v\n",
				"  ⚠️  สร้างการ์ดจับคู่บนเครื่องไม่สำเร็จ: %v\n",
				"  ⚠️  Impossibile generare la scheda di associazione locale: %v\n",
				"  ⚠️  Nie udało się wygenerować lokalnej karty parowania: %v\n",
				"  ⚠️  فشل إنشاء بطاقة الإقران المحلية: %v\n",
				"  ⚠️  Не вдалося створити локальну картку сполучення: %v\n",
				"  ⚠️  יצירת כרטיס הצימוד המקומי נכשלה: %v\n",
				"  ⚠️  Gagal menjana kad pemadanan tempatan: %v\n",
			), err)
		} else if err := writePrivateFile(htmlPath, []byte(htmlDoc)); err != nil {
			fmt.Fprintf(errOut, i18n.T20(
				"  ⚠️  写入本地配对卡片失败 (%s): %v\n",
				"  ⚠️  寫入本機配對卡片失敗 (%s): %v\n",
				"  ⚠️  Failed to write local pairing card (%s): %v\n",
				"  ⚠️  ローカルペアリングカードの書き込みに失敗しました (%s): %v\n",
				"  ⚠️  Yerel eşleştirme kartı yazılamadı (%s): %v\n",
				"  ⚠️  Không thể ghi thẻ ghép nối cục bộ (%s): %v\n",
				"  ⚠️  로컬 페어링 카드를 저장하지 못했어요 (%s): %v\n",
				"  ⚠️  Falha ao gravar o cartão de pareamento local (%s): %v\n",
				"  ⚠️  Не удалось сохранить локальную карточку сопряжения (%s): %v\n",
				"  ⚠️  No se pudo guardar la tarjeta local de vinculación (%s): %v\n",
				"  ⚠️  Lokale Kopplungskarte konnte nicht geschrieben werden (%s): %v\n",
				"  ⚠️  Échec de l'enregistrement de la carte d'appairage locale (%s) : %v\n",
				"  ⚠️  Gagal menyimpan kartu pemasangan lokal (%s): %v\n",
				"  ⚠️  บันทึกการ์ดจับคู่บนเครื่องไม่สำเร็จ (%s): %v\n",
				"  ⚠️  Impossibile salvare la scheda di associazione locale (%s): %v\n",
				"  ⚠️  Nie udało się zapisać lokalnej karty parowania (%s): %v\n",
				"  ⚠️  فشل كتابة بطاقة الإقران المحلية (%s): %v\n",
				"  ⚠️  Не вдалося зберегти локальну картку сполучення (%s): %v\n",
				"  ⚠️  שמירת כרטיס הצימוד המקומי נכשלה (%s): %v\n",
				"  ⚠️  Gagal menulis kad pemadanan tempatan (%s): %v\n",
			), htmlPath, err)
		} else {
			savedHTMLPath = htmlPath
			openFn := opts.OpenFn
			if openFn == nil {
				openFn = openLocalFileInBrowser
			}
			if err := openFn(htmlPath); err != nil {
				fmt.Fprintf(errOut, i18n.T20(
					"  ⚠️  未能自动打开浏览器 (%v)。可手动打开 %s，或直接复制下方配对 URI 粘贴到手机 App。\n",
					"  ⚠️  未能自動開啟瀏覽器 (%v)。可手動開啟 %s，或直接複製下方配對 URI 貼上至手機 App。\n",
					"  ⚠️  Could not open browser automatically (%v). Open %s manually or paste the Pairing URI below in the mobile app.\n",
					"  ⚠️  ブラウザを自動で開けませんでした (%v)。%s を手動で開くか、下のペアリング URI をアプリに貼り付けてください。\n",
					"  ⚠️  Tarayıcı otomatik açılamadı (%v). %s dosyasını elle açın veya aşağıdaki Eşleştirme URI'sini mobil uygulamaya yapıştırın.\n",
					"  ⚠️  Không thể tự mở trình duyệt (%v). Hãy mở thủ công %s hoặc dán URI ghép nối bên dưới vào ứng dụng di động.\n",
					"  ⚠️  브라우저를 자동으로 열지 못했어요 (%v). %s 파일을 직접 열거나 아래 페어링 URI를 모바일 앱에 붙여넣으세요.\n",
					"  ⚠️  Não foi possível abrir o navegador automaticamente (%v). Abra %s manualmente ou cole a URI de pareamento abaixo no app móvel.\n",
					"  ⚠️  Не удалось автоматически открыть браузер (%v). Откройте %s вручную или вставьте URI сопряжения ниже в мобильном приложении.\n",
					"  ⚠️  No se pudo abrir el navegador automáticamente (%v). Abre %s manualmente o pega el URI de vinculación de abajo en la app móvil.\n",
					"  ⚠️  Browser konnte nicht automatisch geöffnet werden (%v). Öffne %s manuell oder füge die Kopplungs-URI unten in der App ein.\n",
					"  ⚠️  Impossible d'ouvrir le navigateur automatiquement (%v). Ouvrez %s manuellement ou collez l'URI d'appairage ci-dessous dans l'application mobile.\n",
					"  ⚠️  Tidak dapat membuka browser secara otomatis (%v). Buka %s secara manual atau tempel URI pemasangan di bawah ini ke aplikasi seluler.\n",
					"  ⚠️  ไม่สามารถเปิดเบราว์เซอร์อัตโนมัติได้ (%v) กรุณาเปิด %s ด้วยตนเอง หรือคัดลอก URI จับคู่ด้านล่างไปวางในแอปมือถือ\n",
					"  ⚠️  Impossibile aprire automaticamente il browser (%v). Apri %s manualmente oppure incolla l'URI di associazione qui sotto nell'app mobile.\n",
					"  ⚠️  Nie udało się automatycznie otworzyć przeglądarki (%v). Otwórz %s ręcznie lub wklej poniższy URI parowania w aplikacji mobilnej.\n",
					"  ⚠️  تعذّر فتح المتصفح تلقائياً (%v). افتح %s يدوياً أو الصق Pairing URI أدناه في تطبيق الجوال.\n",
					"  ⚠️  Не вдалося автоматично відкрити браузер (%v). Відкрийте %s вручну або вставте URI сполучення нижче в мобільному застосунку.\n",
					"  ⚠️  לא ניתן לפתוח את הדפדפן באופן אוטומטי (%v). פתח את %s ידנית או הדבק את ה-Pairing URI למטה באפליקציה הניידת.\n",
					"  ⚠️  Tidak dapat membuka pelayar secara automatik (%v). Buka %s secara manual atau tampal URI Pemadanan di bawah ke dalam apl mudah alih.\n",
				), err, htmlPath)
			} else {
				openedBrowser = true
			}
		}
	}

	portalURL := auth.PortalURLFromPairingURI(opts.URI)

	switch {
	case opts.URIOnly:
		fmt.Fprintln(out, opts.URI)
		if openedBrowser && savedHTMLPath != "" {
			fmt.Fprintf(statusWriter, i18n.T20(
				"  ✅ 已在浏览器打开高清配对二维码: %s\n",
				"  ✅ 已在瀏覽器開啟高解析度配對 QR Code: %s\n",
				"  ✅ Opened crisp pairing QR code in browser: %s\n",
				"  ✅ ブラウザで高精細ペアリング QR コードを開きました: %s\n",
				"  ✅ Net eşleştirme QR kodu tarayıcıda açıldı: %s\n",
				"  ✅ Đã mở mã QR ghép nối sắc nét trên trình duyệt: %s\n",
				"  ✅ 브라우저에서 선명한 페어링 QR 코드를 열었어요: %s\n",
				"  ✅ QR code de pareamento nítido aberto no navegador: %s\n",
				"  ✅ Чёткий QR-код сопряжения открыт в браузере: %s\n",
				"  ✅ Código QR de vinculación abierto en el navegador: %s\n",
				"  ✅ Scharfer Kopplungs-QR-Code im Browser geöffnet: %s\n",
				"  ✅ QR code d'appairage haute netteté ouvert dans le navigateur : %s\n",
				"  ✅ Kode QR pemasangan tajam dibuka di browser: %s\n",
				"  ✅ เปิดคิวอาร์โค้ดจับคู่ความคมชัดสูงในเบราว์เซอร์แล้ว: %s\n",
				"  ✅ Codice QR di associazione ad alta definizione aperto nel browser: %s\n",
				"  ✅ Otwarto wyraźny kod QR parowania w przeglądarce: %s\n",
				"  ✅ تم فتح رمز QR عالي الدقة للإقران في المتصفح: %s\n",
				"  ✅ Чіткий QR-код сполучення відкрито в браузері: %s\n",
				"  ✅ קוד ה-QR החד לצימוד נפתח בדפדפן: %s\n",
				"  ✅ Kod QR pemadanan jelas dibuka dalam pelayar: %s\n",
			), savedHTMLPath)
		}
		if savedPNGPath != "" {
			fmt.Fprintf(statusWriter, i18n.T20(
				"  🖼️  高清配对二维码 PNG 已保存: %s\n",
				"  🖼️  高解析度配對 QR Code PNG 已儲存: %s\n",
				"  🖼️  Crisp pairing QR PNG saved: %s\n",
				"  🖼️  高精細ペアリング QR PNG を保存しました: %s\n",
				"  🖼️  Eşleştirme QR PNG kaydedildi: %s\n",
				"  🖼️  Đã lưu mã QR ghép nối PNG: %s\n",
				"  🖼️  선명한 페어링 QR PNG를 저장했어요: %s\n",
				"  🖼️  PNG do QR code de pareamento salvo: %s\n",
				"  🖼️  PNG с QR-кодом сопряжения сохранён: %s\n",
				"  🖼️  PNG del código QR de vinculación guardado: %s\n",
				"  🖼️  Kopplungs-QR-Code als PNG gespeichert: %s\n",
				"  🖼️  QR code d'appairage PNG enregistré : %s\n",
				"  🖼️  PNG kode QR pemasangan tersimpan: %s\n",
				"  🖼️  บันทึกไฟล์ PNG คิวอาร์โค้ดจับคู่แล้ว: %s\n",
				"  🖼️  Codice QR di associazione PNG salvato: %s\n",
				"  🖼️  Zapisano kod QR parowania jako PNG: %s\n",
				"  🖼️  تم حفظ صورة PNG عالية الدقة لرمز QR للإقران: %s\n",
				"  🖼️  PNG із QR-кодом сполучення збережено: %s\n",
				"  🖼️  תמונת ה-PNG של קוד ה-QR לצימוד נשמרה: %s\n",
				"  🖼️  PNG kod QR pemadanan jelas disimpan: %s\n",
			), savedPNGPath)
		}

	case opts.OpenBrowser || strings.TrimSpace(opts.PNGPath) != "":
		fmt.Fprintln(out)
		if openedBrowser && savedHTMLPath != "" {
			fmt.Fprintf(out, i18n.T20(
				"  ✅ 已在浏览器打开高清配对二维码 (5分钟内有效): %s\n",
				"  ✅ 已在瀏覽器開啟高解析度配對 QR Code (5 分鐘內有效): %s\n",
				"  ✅ Opened crisp pairing QR code in browser (valid for 5 mins): %s\n",
				"  ✅ ブラウザで高精細ペアリング QR コードを開きました (5分間有効): %s\n",
				"  ✅ Net eşleştirme QR kodu tarayıcıda açıldı (5 dakika geçerli): %s\n",
				"  ✅ Đã mở mã QR ghép nối sắc nét trên trình duyệt (hiệu lực 5 phút): %s\n",
				"  ✅ 브라우저에서 선명한 페어링 QR 코드를 열었어요 (5분간 유효): %s\n",
				"  ✅ QR code de pareamento nítido aberto no navegador (válido por 5 min): %s\n",
				"  ✅ Чёткий QR-код сопряжения открыт в браузере (действует 5 мин): %s\n",
				"  ✅ Código QR de vinculación abierto en el navegador (válido por 5 min): %s\n",
				"  ✅ Scharfer Kopplungs-QR-Code im Browser geöffnet (5 Min. gültig): %s\n",
				"  ✅ QR code d'appairage ouvert dans le navigateur (valide 5 min) : %s\n",
				"  ✅ Kode QR pemasangan dibuka di browser (berlaku 5 menit): %s\n",
				"  ✅ เปิดคิวอาร์โค้ดจับคู่ในเบราว์เซอร์แล้ว (ใช้ได้ 5 นาที): %s\n",
				"  ✅ Codice QR di associazione aperto nel browser (valido per 5 min): %s\n",
				"  ✅ Otwarto wyraźny kod QR parowania w przeglądarce (ważny przez 5 min): %s\n",
				"  ✅ تم فتح رمز QR عالي الدقة للإقران في المتصفح (صالح لمدة 5 دقائق): %s\n",
				"  ✅ Чіткий QR-код сполучення відкрито в браузері (діє 5 хв): %s\n",
				"  ✅ קוד ה-QR החד לצימוד נפתח בדפדפן (תקף ל-5 דקות): %s\n",
				"  ✅ Kod QR pemadanan jelas dibuka dalam pelayar (sah selama 5 minit): %s\n",
			), savedHTMLPath)
		} else if savedHTMLPath != "" {
			fmt.Fprintf(out, i18n.T20(
				"  📄 本地高清配对卡片已生成 (5分钟内有效): %s\n",
				"  📄 本機高解析度配對卡片已產生 (5 分鐘內有效): %s\n",
				"  📄 Local crisp pairing card generated (valid for 5 mins): %s\n",
				"  📄 ローカル高精細ペアリングカードを生成しました (5分間有効): %s\n",
				"  📄 Yerel eşleştirme kartı oluşturuldu (5 dakika geçerli): %s\n",
				"  📄 Đã tạo thẻ ghép nối cục bộ sắc nét (hiệu lực 5 phút): %s\n",
				"  📄 로컬 고해상도 페어링 카드를 생성했어요 (5분간 유효): %s\n",
				"  📄 Cartão de pareamento local gerado (válido por 5 min): %s\n",
				"  📄 Локальная карточка сопряжения создана (действует 5 мин): %s\n",
				"  📄 Tarjeta local de vinculación generada (válida por 5 min): %s\n",
				"  📄 Lokale Kopplungskarte erstellt (5 Min. gültig): %s\n",
				"  📄 Carte d'appairage locale générée (valide 5 min) : %s\n",
				"  📄 Kartu pemasangan lokal dibuat (berlaku 5 menit): %s\n",
				"  📄 สร้างการ์ดจับคู่บนเครื่องแล้ว (ใช้ได้ 5 นาที): %s\n",
				"  📄 Scheda di associazione locale generata (valida per 5 min): %s\n",
				"  📄 Wygenerowano lokalną kartę parowania (ważna przez 5 min): %s\n",
				"  📄 تم إنشاء بطاقة إقران محلية عالية الدقة (صالحة لمدة 5 دقائق): %s\n",
				"  📄 Локальну картку сполучення створено (діє 5 хв): %s\n",
				"  📄 כרטיס הצימוד המקומי נוצר (תקף ל-5 דקות): %s\n",
				"  📄 Kad pemadanan tempatan dijana (sah selama 5 minit): %s\n",
			), savedHTMLPath)
		}
		if savedPNGPath != "" {
			fmt.Fprintf(out, i18n.T20(
				"  🖼️  高清配对二维码 PNG 已保存: %s\n",
				"  🖼️  高解析度配對 QR Code PNG 已儲存: %s\n",
				"  🖼️  Crisp pairing QR PNG saved: %s\n",
				"  🖼️  高精細ペアリング QR PNG を保存しました: %s\n",
				"  🖼️  Eşleştirme QR PNG kaydedildi: %s\n",
				"  🖼️  Đã lưu mã QR ghép nối PNG: %s\n",
				"  🖼️  선명한 페어링 QR PNG를 저장했어요: %s\n",
				"  🖼️  PNG do QR code de pareamento salvo: %s\n",
				"  🖼️  PNG с QR-кодом сопряжения сохранён: %s\n",
				"  🖼️  PNG del código QR de vinculación guardado: %s\n",
				"  🖼️  Kopplungs-QR-Code als PNG gespeichert: %s\n",
				"  🖼️  QR code d'appairage PNG enregistré : %s\n",
				"  🖼️  PNG kode QR pemasangan tersimpan: %s\n",
				"  🖼️  บันทึกไฟล์ PNG คิวอาร์โค้ดจับคู่แล้ว: %s\n",
				"  🖼️  Codice QR di associazione PNG salvato: %s\n",
				"  🖼️  Zapisano kod QR parowania jako PNG: %s\n",
				"  🖼️  تم حفظ صورة PNG عالية الدقة لرمز QR للإقران: %s\n",
				"  🖼️  PNG із QR-кодом сполучення збережено: %s\n",
				"  🖼️  תמונת ה-PNG של קוד ה-QR לצימוד נשמרה: %s\n",
				"  🖼️  PNG kod QR pemadanan jelas disimpan: %s\n",
			), savedPNGPath)
		}
		if strings.TrimSpace(opts.Code) != "" {
			fmt.Fprintf(out, i18n.T20(
				"  🔑 配对码: %s\n",
				"  🔑 配對碼: %s\n",
				"  🔑 Pairing Code: %s\n",
				"  🔑 ペアリングコード: %s\n",
				"  🔑 Eşleştirme Kodu: %s\n",
				"  🔑 Mã ghép nối: %s\n",
				"  🔑 페어링 코드: %s\n",
				"  🔑 Código de pareamento: %s\n",
				"  🔑 Код сопряжения: %s\n",
				"  🔑 Código de vinculación: %s\n",
				"  🔑 Kopplungscode: %s\n",
				"  🔑 Code d'appairage : %s\n",
				"  🔑 Kode Pemasangan: %s\n",
				"  🔑 รหัสจับคู่: %s\n",
				"  🔑 Codice di associazione: %s\n",
				"  🔑 Kod parowania: %s\n",
				"  🔑 رمز الإقران: %s\n",
				"  🔑 Код сполучення: %s\n",
				"  🔑 קוד צימוד: %s\n",
				"  🔑 Kod Pemadanan: %s\n",
			), opts.Code)
		}
		if portalURL != "" {
			fmt.Fprintf(out, i18n.T20(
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
				"  🌐 URL Web dédiée : %s (navigateur PC/mobile, persiste lors des changements de nœud)\n",
				"  🌐 URL Web Khusus: %s (browser PC/seluler, tetap aktif saat pindah node)\n",
				"  🌐 URL เว็บเฉพาะ: %s (เปิดผ่านเบราว์เซอร์ PC/มือถือได้ทันที ไม่ต้องจับคู่ใหม่เมื่อสลับโหนด)\n",
				"  🌐 URL Web dedicato: %s (browser PC/mobile, persiste al cambio nodo)\n",
				"  🌐 Dedykowany URL Web: %s (przeglądarka PC/mobilna, działa mimo zmiany węzła)\n",
				"  🌐 رابط الويب المخصص: %s (متصفح الحاسوب/الجوال، يستمر عبر تبديل العقد)\n",
				"  🌐 Виділений веб-URL: %s (браузер ПК/телефона, зберігається при зміні вузла)\n",
				"  🌐 כתובת אינטרנט ייעודית: %s (דפדפן במחשב/בנייד, נשמרת גם בהחלפת צומת)\n",
				"  🌐 URL Web Khusus: %s (pelayar PC/mudah alih, kekal apabila bertukar nod)\n",
			), portalURL)
		}
		fmt.Fprintf(out, i18n.T20(
			"  🔗 配对 URI: %s\n\n",
			"  🔗 配對 URI: %s\n\n",
			"  🔗 Pairing URI: %s\n\n",
			"  🔗 ペアリング URI: %s\n\n",
			"  🔗 Eşleştirme URI: %s\n\n",
			"  🔗 URI ghép nối: %s\n\n",
			"  🔗 페어링 URI: %s\n\n",
			"  🔗 URI de pareamento: %s\n\n",
			"  🔗 URI сопряжения: %s\n\n",
			"  🔗 URI de vinculación: %s\n\n",
			"  🔗 Kopplungs-URI: %s\n\n",
			"  🔗 URI d'appairage : %s\n\n",
			"  🔗 URI Pemasangan: %s\n\n",
			"  🔗 URI จับคู่: %s\n\n",
			"  🔗 URI di associazione: %s\n\n",
			"  🔗 URI parowania: %s\n\n",
			"  🔗 Pairing URI: %s\n\n",
			"  🔗 URI сполучення: %s\n\n",
			"  🔗 Pairing URI: %s\n\n",
			"  🔗 URI Pemadanan: %s\n\n",
		), opts.URI)

	case out == os.Stdout && opts.IsTTY:
		auth.PrintRawPairingQRCode(opts.Code, opts.URI)

	case out == os.Stdout && !opts.IsTTY:
		fmt.Fprintln(out)
		fmt.Fprint(out, i18n.T20(
			"  📱 Multigravity 配对会话已生成 (5分钟内有效)\n",
			"  📱 Multigravity 配對工作階段已產生 (5 分鐘內有效)\n",
			"  📱 Multigravity pairing session ready (valid for 5 mins)\n",
			"  📱 Multigravity ペアリングセッションを発行しました (5分間有効)\n",
			"  📱 Multigravity eşleştirme oturumu hazır (5 dakika geçerli)\n",
			"  📱 Phiên ghép nối Multigravity đã sẵn sàng (hiệu lực 5 phút)\n",
			"  📱 Multigravity 페어링 세션이 준비되었어요 (5분간 유효)\n",
			"  📱 Sessão de pareamento Multigravity pronta (válida por 5 min)\n",
			"  📱 Сессия сопряжения Multigravity готова (действует 5 мин)\n",
			"  📱 Sesión de vinculación de Multigravity lista (válida por 5 min)\n",
			"  📱 Multigravity-Kopplungssitzung bereit (5 Min. gültig)\n",
			"  📱 Session d'appairage Multigravity prête (valide 5 min)\n",
			"  📱 Sesi pemasangan Multigravity siap (berlaku 5 menit)\n",
			"  📱 เซสชันจับคู่ Multigravity พร้อมใช้งานแล้ว (ใช้ได้ 5 นาที)\n",
			"  📱 Sessione di associazione Multigravity pronta (valida per 5 min)\n",
			"  📱 Sesja parowania Multigravity gotowa (ważna przez 5 min)\n",
			"  📱 جلسة إقران Multigravity جاهزة (صالحة لمدة 5 دقائق)\n",
			"  📱 Сесію сполучення Multigravity створено (діє 5 хв)\n",
			"  📱 סשן הצימוד של Multigravity מוכן (תקף ל-5 דקות)\n",
			"  📱 Sesi pemadanan Multigravity sedia (sah selama 5 minit)\n",
		))
		if strings.TrimSpace(opts.Code) != "" {
			fmt.Fprintf(out, i18n.T20(
				"  🔑 配对码: %s\n",
				"  🔑 配對碼: %s\n",
				"  🔑 Pairing Code: %s\n",
				"  🔑 ペアリングコード: %s\n",
				"  🔑 Eşleştirme Kodu: %s\n",
				"  🔑 Mã ghép nối: %s\n",
				"  🔑 페어링 코드: %s\n",
				"  🔑 Código de pareamento: %s\n",
				"  🔑 Код сопряжения: %s\n",
				"  🔑 Código de vinculación: %s\n",
				"  🔑 Kopplungscode: %s\n",
				"  🔑 Code d'appairage : %s\n",
				"  🔑 Kode Pemasangan: %s\n",
				"  🔑 รหัสจับคู่: %s\n",
				"  🔑 Codice di associazione: %s\n",
				"  🔑 Kod parowania: %s\n",
				"  🔑 رمز الإقران: %s\n",
				"  🔑 Код сполучення: %s\n",
				"  🔑 קוד צימוד: %s\n",
				"  🔑 Kod Pemadanan: %s\n",
			), opts.Code)
		}
		if portalURL != "" {
			fmt.Fprintf(out, i18n.T20(
				"  🌐 专属公网域名: %s\n",
				"  🌐 專屬公網網域: %s\n",
				"  🌐 Dedicated Web URL: %s\n",
				"  🌐 専用 Web URL: %s\n",
				"  🌐 Özel Web URL: %s\n",
				"  🌐 URL Web riêng: %s\n",
				"  🌐 전용 웹 URL: %s\n",
				"  🌐 URL Web dedicada: %s\n",
				"  🌐 Выделенный веб-адрес: %s\n",
				"  🌐 URL web dedicada: %s\n",
				"  🌐 Dedizierte Web-URL: %s\n",
				"  🌐 URL Web dédiée : %s\n",
				"  🌐 URL Web Khusus: %s\n",
				"  🌐 URL เว็บเฉพาะ: %s\n",
				"  🌐 URL Web dedicato: %s\n",
				"  🌐 Dedykowany URL Web: %s\n",
				"  🌐 رابط الويب المخصص: %s\n",
				"  🌐 Виділений веб-URL: %s\n",
				"  🌐 כתובת אינטרנט ייעודית: %s\n",
				"  🌐 URL Web Khusus: %s\n",
			), portalURL)
		}
		fmt.Fprintf(out, i18n.T20(
			"  🔗 配对 URI: %s\n",
			"  🔗 配對 URI: %s\n",
			"  🔗 Pairing URI: %s\n",
			"  🔗 ペアリング URI: %s\n",
			"  🔗 Eşleştirme URI: %s\n",
			"  🔗 URI ghép nối: %s\n",
			"  🔗 페어링 URI: %s\n",
			"  🔗 URI de pareamento: %s\n",
			"  🔗 URI сопряжения: %s\n",
			"  🔗 URI de vinculación: %s\n",
			"  🔗 Kopplungs-URI: %s\n",
			"  🔗 URI d'appairage : %s\n",
			"  🔗 URI Pemasangan: %s\n",
			"  🔗 URI จับคู่: %s\n",
			"  🔗 URI di associazione: %s\n",
			"  🔗 URI parowania: %s\n",
			"  🔗 Pairing URI: %s\n",
			"  🔗 URI сполучення: %s\n",
			"  🔗 Pairing URI: %s\n",
			"  🔗 URI Pemadanan: %s\n",
		), opts.URI)
		fmt.Fprint(out, i18n.T20(
			"  💡 检测到非交互终端，已省略易失真的字符二维码；桌面端请运行 `mgy pair -open` 在浏览器打开高清二维码，或 `mgy pair -png <路径>` 导出 PNG。\n\n",
			"  💡 偵測到非互動式終端，已省略易失真的字元 QR Code；桌面端請執行 `mgy pair -open` 在瀏覽器開啟高解析度 QR Code，或 `mgy pair -png <路徑>` 匯出 PNG。\n\n",
			"  💡 Non-interactive terminal detected (omitted ASCII QR to avoid distortion). Run `mgy pair -open` to open a crisp QR in browser or `mgy pair -png <path>` to export PNG.\n\n",
			"  💡 非対話端末のため歪みやすいテキスト QR を省略しました。デスクトップでは `mgy pair -open` でブラウザ表示、または `mgy pair -png <パス>` で PNG 保存してください。\n\n",
			"  💡 Etkileşimli olmayan terminal algılandı (bozulmayı önlemek için ASCII QR atlandı). Tarayıcıda net QR açmak için `mgy pair -open`, PNG dışa aktarmak için `mgy pair -png <yol>` çalıştırın.\n\n",
			"  💡 Phát hiện terminal không tương tác (đã bỏ qua mã QR ASCII để tránh biến dạng). Chạy `mgy pair -open` để mở mã QR sắc nét trên trình duyệt hoặc `mgy pair -png <đường_dẫn>` để xuất PNG.\n\n",
			"  💡 비대화형 터미널이 감지되어 왜곡될 수 있는 문자 QR을 생략했어요. 데스크톱에서 `mgy pair -open`으로 브라우저에서 열거나 `mgy pair -png <경로>`로 PNG를 내보내세요.\n\n",
			"  💡 Terminal não interativo detectado (QR em ASCII omitido para evitar distorção). Execute `mgy pair -open` para abrir no navegador ou `mgy pair -png <caminho>` para exportar PNG.\n\n",
			"  💡 Обнаружен неинтерактивный терминал (ASCII QR-код пропущен во избежание искажений). Выполните `mgy pair -open` для открытия в браузере или `mgy pair -png <путь>` для экспорта PNG.\n\n",
			"  💡 Se detectó un terminal no interactivo (se omitió el QR ASCII para evitar distorsiones). Ejecuta `mgy pair -open` para abrirlo en el navegador o `mgy pair -png <ruta>` para exportar PNG.\n\n",
			"  💡 Nicht-interaktives Terminal erkannt (ASCII-QR zur Vermeidung von Verzerrungen ausgelassen). Führe `mgy pair -open` im Browser oder `mgy pair -png <Pfad>` für PNG-Export aus.\n\n",
			"  💡 Terminal non interactif détecté (QR ASCII omis pour éviter toute distorsion). Exécutez `mgy pair -open` pour ouvrir un QR net dans le navigateur ou `mgy pair -png <chemin>` pour l'exporter en PNG.\n\n",
			"  💡 Terminal non-interaktif terdeteksi (QR ASCII dilewati agar tidak terdistorsi). Jalankan `mgy pair -open` untuk membuka QR tajam di browser atau `mgy pair -png <jalur>` untuk mengekspor PNG.\n\n",
			"  💡 ตรวจพบเทอร์มินัลแบบไม่โต้ตอบ (ข้าม QR แบบข้อความเพื่อป้องกันภาพบิดเบี้ยว) รัน `mgy pair -open` เพื่อเปิดคิวอาร์โค้ดคมชัดในเบราว์เซอร์ หรือ `mgy pair -png <เส้นทาง>` เพื่อส่งออกเป็น PNG\n\n",
			"  💡 Rilevato terminale non interattivo (codice QR ASCII omesso per evitare distorsioni). Esegui `mgy pair -open` per aprire un QR nitido nel browser o `mgy pair -png <percorso>` per esportare in PNG.\n\n",
			"  💡 Wykryto terminal nieinteraktywny (pominięto kod QR ASCII, aby uniknąć zniekształceń). Uruchom `mgy pair -open`, aby otworzyć wyraźny kod QR w przeglądarce, lub `mgy pair -png <ścieżka>`, aby wyeksportować PNG.\n\n",
			"  💡 تم اكتشاف طرفية غير تفاعلية (تم إخفاء رمز QR النصي لتجنب التشوه). نفّذ `mgy pair -open` لفتح رمز QR واضح في المتصفح أو `mgy pair -png <path>` لتصدير PNG.\n\n",
			"  💡 Виявлено неінтерактивний термінал (ASCII QR-код пропущено, щоб уникнути спотворень). Виконайте `mgy pair -open` для відкриття чіткого QR-коду в браузері або `mgy pair -png <шлях>` для експорту PNG.\n\n",
			"  💡 זוהה מסוף לא אינטראקטיבי (קוד ה-QR הטקסטואלי הושמט כדי למנוע עיוות). הרץ `mgy pair -open` לפתיחת קוד QR חד בדפדפן או `mgy pair -png <נתיב>` לייצוא PNG.\n\n",
			"  💡 Terminal bukan interaktif dikesan (QR ASCII dilangkau untuk mengelakkan herotan). Jalankan `mgy pair -open` untuk membuka QR jelas dalam pelayar atau `mgy pair -png <laluan>` untuk mengeksport PNG.\n\n",
		))

	default:
		fmt.Fprintf(out, "code=%s\nuri=%s\n", opts.Code, opts.URI)
	}

	if !opts.CopyClip {
		return
	}
	copyFn := opts.CopyFn
	if copyFn == nil {
		copyFn = copyTextToClipboard
	}
	if err := copyFn(opts.URI); err != nil {
		fmt.Fprintf(errOut, i18n.T20(
			"  ⚠️  未能写入剪贴板: %v（请手动复制上方配对 URI）\n\n",
			"  ⚠️  無法寫入剪貼簿: %v（請手動複製上方配對 URI）\n\n",
			"  ⚠️  Could not copy to clipboard: %v (please copy the Pairing URI manually)\n\n",
			"  ⚠️  クリップボードにコピーできませんでした: %v（上のペアリング URI を手動でコピーしてください）\n\n",
			"  ⚠️  Panoya kopyalanamadı: %v (lütfen yukarıdaki Eşleştirme URI'sini elle kopyalayın)\n\n",
			"  ⚠️  Không thể sao chép vào bảng nhớ tạm: %v (hãy sao chép thủ công URI ghép nối ở trên)\n\n",
			"  ⚠️  클립보드에 복사하지 못했어요: %v (위 페어링 URI를 직접 복사해 주세요)\n\n",
			"  ⚠️  Não foi possível copiar para a área de transferência: %v (copie a URI de pareamento acima manualmente)\n\n",
			"  ⚠️  Не удалось скопировать в буфер обмена: %v (скопируйте URI сопряжения выше вручную)\n\n",
			"  ⚠️  No se pudo copiar al portapapeles: %v (copia el URI de vinculación manualmente)\n\n",
			"  ⚠️  Kopieren in die Zwischenablage fehlgeschlagen: %v (bitte die Kopplungs-URI oben manuell kopieren)\n\n",
			"  ⚠️  Impossible de copier dans le presse-papiers : %v (veuillez copier l'URI d'appairage ci-dessus manuellement)\n\n",
			"  ⚠️  Tidak dapat menyalin ke papan klip: %v (silakan salin URI pemasangan di atas secara manual)\n\n",
			"  ⚠️  ไม่สามารถคัดลอกไปยังคลิปบอร์ดได้: %v (กรุณาคัดลอก URI จับคู่ด้านบนด้วยตนเอง)\n\n",
			"  ⚠️  Impossibile copiare negli appunti: %v (copia manualmente l'URI di associazione qui sopra)\n\n",
			"  ⚠️  Nie udało się skopiować do schowka: %v (skopiuj powyższy URI parowania ręcznie)\n\n",
			"  ⚠️  تعذّر النسخ إلى الحافظة: %v (يرجى نسخ Pairing URI يدوياً)\n\n",
			"  ⚠️  Не вдалося скопіювати в буфер обміну: %v (скопіюйте URI сполучення вище вручну)\n\n",
			"  ⚠️  ההעתקה ללוח נכשלה: %v (אנא העתק את ה-Pairing URI למעלה ידנית)\n\n",
			"  ⚠️  Tidak dapat menyalin ke papan keratan: %v (sila salin URI Pemadanan di atas secara manual)\n\n",
		), err)
		return
	}
	fmt.Fprint(statusWriter, i18n.T20(
		"  ✅ 配对链接已复制到剪贴板（5分钟内有效，一次性使用）\n\n",
		"  ✅ 配對連結已複製到剪貼簿（5 分鐘內有效，一次性使用）\n\n",
		"  ✅ Pairing URI copied to clipboard (valid for 5 mins, single-use)\n\n",
		"  ✅ ペアリング URI をクリップボードにコピーしました（5分間有効・1回限り）\n\n",
		"  ✅ Eşleştirme URI'si panoya kopyalandı (5 dakika geçerli, tek kullanımlık)\n\n",
		"  ✅ Đã sao chép URI ghép nối vào bảng nhớ tạm (hiệu lực 5 phút, dùng một lần)\n\n",
		"  ✅ 페어링 URI를 클립보드에 복사했어요 (5분간 유효, 1회용)\n\n",
		"  ✅ URI de pareamento copiada para a área de transferência (válida por 5 min, uso único)\n\n",
		"  ✅ URI сопряжения скопирован в буфер обмена (действует 5 мин, одноразовый)\n\n",
		"  ✅ URI de vinculación copiado al portapapeles (válido por 5 min, un solo uso)\n\n",
		"  ✅ Kopplungs-URI in die Zwischenablage kopiert (5 Min. gültig, einmalig)\n\n",
		"  ✅ URI d'appairage copiée dans le presse-papiers (valide 5 min, usage unique)\n\n",
		"  ✅ URI pemasangan disalin ke papan klip (berlaku 5 menit, sekali pakai)\n\n",
		"  ✅ คัดลอก URI จับคู่ไปยังคลิปบอร์ดแล้ว (ใช้ได้ 5 นาที ใช้ได้ครั้งเดียว)\n\n",
		"  ✅ URI di associazione copiato negli appunti (valido per 5 min, monouso)\n\n",
		"  ✅ Skopiowano URI parowania do schowka (ważny przez 5 min, jednorazowy)\n\n",
		"  ✅ تم نسخ Pairing URI إلى الحافظة (صالح لمدة 5 دقائق، للاستخدام مرة واحدة)\n\n",
		"  ✅ URI сполучення скопійовано в буфер обміну (діє 5 хв, одноразовий)\n\n",
		"  ✅ קישור הצימוד (Pairing URI) הועתק ללוח (תקף ל-5 דקות, חד-פעמי)\n\n",
		"  ✅ URI Pemadanan disalin ke papan keratan (sah selama 5 minit, sekali guna)\n\n",
	))
}
