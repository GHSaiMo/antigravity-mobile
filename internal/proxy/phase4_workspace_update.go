package proxy

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/updater"
)

// Phase 4: Desktop self-update & changelog, workspace code/file search,
// artifact version snapshots, worktree PR create/update, and conversation starring.

// ===========================================================================
// 1. Desktop Update Status, Changelog & Remote Hot-Update
// ===========================================================================

var safeChangelogVersionRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func isValidChangelogVersion(version string) bool {
	if version == "" || strings.Contains(version, "..") || strings.ContainsAny(version, `/\`) {
		return false
	}
	return safeChangelogVersionRe.MatchString(version)
}

func isAllowedChangelogResolvedPath(resolved string) bool {
	if resolved == "" || isBlockedSensitiveResolvedPath(resolved) || isDriveRoot(resolved) {
		return false
	}
	// Check Antigravity data dirs, system temp dirs, cache/config dirs, and standard app install dirs.
	var allowedRoots []string
	addRoot := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		if isDriveRoot(clean) {
			return
		}
		allowedRoots = append(allowedRoots, clean)
		if ev, err := filepath.EvalSymlinks(clean); err == nil && ev != "" && !isDriveRoot(ev) {
			allowedRoots = append(allowedRoots, filepath.Clean(ev))
		}
	}
	for _, agDir := range antigravityHomeCandidates() {
		addRoot(agDir)
	}
	if tmp := os.TempDir(); tmp != "" {
		addRoot(tmp)
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		addRoot("/tmp")
		addRoot("/private/tmp")
	}
	if cacheDir, err := os.UserCacheDir(); err == nil {
		addRoot(cacheDir)
	}
	if cfgDir, err := os.UserConfigDir(); err == nil {
		addRoot(cfgDir)
	}
	switch runtime.GOOS {
	case "darwin":
		addRoot(filepath.Join("/", "Applications"))
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			addRoot(filepath.Join(home, "Applications"))
			addRoot(filepath.Join(home, "Library", "Application Support"))
		}
	case "linux":
		addRoot("/opt")
		addRoot("/usr/share")
		addRoot("/usr/local/share")
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			addRoot(filepath.Join(home, ".local", "share"))
		}
	case "windows":
		for _, envKey := range []string{"LOCALAPPDATA", "APPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
			if v := os.Getenv(envKey); v != "" {
				addRoot(v)
			}
		}
	}
	for _, root := range allowedRoots {
		if isPathUnderDirForOS(runtime.GOOS, resolved, root) {
			return true
		}
	}
	return IsSafeReadableFilePath(resolved)
}

func readSafeChangelogFile(rawPath string) (string, error) {
	return readSafeChangelogFileForLang(rawPath, i18n.GetLang())
}

func readSafeChangelogFileForLang(rawPath, lang string) (string, error) {
	l := i18n.ResolveLang(lang)
	clean := filepath.Clean(strings.TrimSpace(rawPath))
	if clean == "" || !filepath.IsAbs(clean) || strings.ContainsRune(clean, 0) {
		return "", fmt.Errorf("%s", i18n.T20For(l, "无效的更新日志路径", "無效的更新日誌路徑", "Invalid changelog path", "無効な更新履歴パスです", "Geçersiz değişiklik günlüğü yolu", "Đường dẫn nhật ký thay đổi không hợp lệ", "유효하지 않은 변경 로그 경로입니다", "Caminho de changelog inválido", "Некорректный путь к журналу изменений", "Ruta del registro de cambios no válida", "Ungültiger Changelog-Pfad", "Chemin de journal des modifications invalide", "Jalur changelog tidak valid", "เส้นทางบันทึกการเปลี่ยนแปลงไม่ถูกต้อง", "Percorso del changelog non valido", "Nieprawidłowa ścieżka listy zmian", "مسار سجل التغييرات غير صالح", "Неприпустимий шлях до журналу змін", "נתיב יומן השינויים לא תקין", "Laluan log perubahan tidak sah"))
	}
	fi, err := os.Lstat(clean)
	if err != nil {
		return "", err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s", i18n.T20For(l, "更新日志路径不是常规文件", "更新日誌路徑不是一般檔案", "Changelog path is not a regular file", "更新履歴のパスは通常ファイルではありません", "Değişiklik günlüğü yolu normal bir dosya değil", "Đường dẫn nhật ký thay đổi không phải là tệp thông thường", "변경 로그 경로가 일반 파일이 아닙니다", "O caminho do changelog não é um arquivo regular", "Путь к журналу изменений не указывает на обычный файл", "La ruta del registro de cambios no es un archivo regular", "Der Changelog-Pfad ist keine reguläre Datei", "Le chemin du journal des modifications n'est pas un fichier standard", "Jalur changelog bukan file biasa", "เส้นทางบันทึกการเปลี่ยนแปลงไม่ใช่ไฟล์ปกติ", "Il percorso del changelog non è un file regolare", "Ścieżka listy zmian nie wskazuje na zwykły plik", "مسار سجل التغييرات ليس ملفاً عادياً", "Шлях до журналу змін не є звичайним файлом", "נתיב יומן השינויים אינו קובץ רגיל", "Laluan log perubahan bukan fail biasa"))
	}
	ext := strings.ToLower(filepath.Ext(clean))
	if ext != ".md" && ext != ".txt" && ext != ".markdown" {
		return "", fmt.Errorf("%s", i18n.T20For(l, "不支持的更新日志文件格式", "不支援的更新日誌檔案格式", "Unsupported changelog file format", "未対応の更新履歴ファイル形式です", "Desteklenmeyen değişiklik günlüğü dosya biçimi", "Định dạng tệp nhật ký thay đổi không được hỗ trợ", "지원되지 않는 변경 로그 파일 형식입니다", "Formato de arquivo de changelog não suportado", "Неподдерживаемый формат файла журнала изменений", "Formato de archivo de registro de cambios no compatible", "Nicht unterstütztes Changelog-Dateiformat", "Format de fichier de journal des modifications non pris en charge", "Format file changelog tidak didukung", "ไม่รองรับรูปแบบไฟล์บันทึกการเปลี่ยนแปลง", "Formato del file changelog non supportato", "Nieobsługiwany format pliku listy zmian", "تنسيق ملف سجل التغييرات غير مدعوم", "Непідтримуваний формат файлу журналу змін", "פורמט קובץ יומן השינויים אינו נתמך", "Format fail log perubahan tidak disokong"))
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil || !isAllowedChangelogResolvedPath(resolved) {
		return "", fmt.Errorf("%s", i18n.T20For(l, "无效的更新日志路径", "無效的更新日誌路徑", "Invalid changelog path", "無効な更新履歴パスです", "Geçersiz değişiklik günlüğü yolu", "Đường dẫn nhật ký thay đổi không hợp lệ", "유효하지 않은 변경 로그 경로입니다", "Caminho de changelog inválido", "Некорректный путь к журналу изменений", "Ruta del registro de cambios no válida", "Ungültiger Changelog-Pfad", "Chemin de journal des modifications invalide", "Jalur changelog tidak valid", "เส้นทางบันทึกการเปลี่ยนแปลงไม่ถูกต้อง", "Percorso del changelog non valido", "Nieprawidłowa ścieżka listy zmian", "مسار سجل التغييرات غير صالح", "Неприпустимий шлях до журналу змін", "נתיב יומן השינויים לא תקין", "Laluan log perubahan tidak sah"))
	}
	f, err := openRegularNoFollowWithValidator(clean, isAllowedChangelogResolvedPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 512*1024))
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func parseDesktopUpdateStatusBody(body []byte) (currentVersion, latestVersion string, updateAvailable bool, parsed bool) {
	var up struct {
		Status *struct {
			CurrentVersion  string `json:"currentVersion"`
			LatestVersion   string `json:"latestVersion"`
			UpdateAvailable bool   `json:"updateAvailable"`
		} `json:"status"`
		CurrentVersion  string `json:"currentVersion"`
		LatestVersion   string `json:"latestVersion"`
		UpdateAvailable bool   `json:"updateAvailable"`
	}
	if json.Unmarshal(body, &up) != nil {
		return "", "", false, false
	}
	if up.Status != nil {
		return updater.NormalizeVersion(up.Status.CurrentVersion),
			updater.NormalizeVersion(up.Status.LatestVersion),
			up.Status.UpdateAvailable,
			true
	}
	cur := updater.NormalizeVersion(up.CurrentVersion)
	lat := updater.NormalizeVersion(up.LatestVersion)
	if cur != "" || lat != "" || up.UpdateAvailable {
		return cur, lat, up.UpdateAvailable, true
	}
	return "", "", false, false
}

func (p *Proxy) resolveDesktopChangelogVersion(ctx context.Context) string {
	if p == nil {
		return ""
	}
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil {
			if v := updater.NormalizeVersion(cur.Version); v != "" {
				return v
			}
			if cur.PID > 0 {
				if details := lookupProcessDetails(cur.PID); details.Version != "" {
					if v := updater.NormalizeVersion(details.Version); v != "" {
						return v
					}
				}
			}
		}
	}
	p.mu.RLock()
	pid := p.lastConnectedPID
	p.mu.RUnlock()
	if pid > 0 {
		if details := lookupProcessDetails(pid); details.Version != "" {
			if v := updater.NormalizeVersion(details.Version); v != "" {
				return v
			}
		}
	}
	if port, _ := p.ActiveUpstream(); port > 0 {
		preCtx, preCancel := context.WithTimeout(ctx, 2*time.Second)
		defer preCancel()
		if upBody, upStatus, upErr := p.callUpstreamRPC(preCtx, "GetUpdateStatus", map[string]interface{}{}); upErr == nil && upStatus == http.StatusOK {
			if upCur, upLat, _, ok := parseDesktopUpdateStatusBody(upBody); ok {
				if v := firstNonEmpty(upCur, upLat); v != "" {
					return v
				}
			}
		}
	}
	return ""
}

// HandleDesktopUpdate serves /gateway/desktop/{update,update/apply,changelog}.
func (p *Proxy) HandleDesktopUpdate(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	switch r.URL.Path {
	case "/gateway/desktop/update":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		forceRefresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true") ||
			q.Get("force") == "1" || strings.EqualFold(q.Get("force"), "true")

		ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
		defer cancel()

		var currentVersion, latestVersion string
		var updateAvailable bool
		if p.insp != nil {
			if cur := p.insp.Current(); cur != nil && cur.Version != "" {
				currentVersion = updater.NormalizeVersion(cur.Version)
			}
		}

		body, status, err := p.callUpstreamRPC(ctx, "GetUpdateStatus", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "检查桌面端更新失败", "檢查桌面端更新失敗", "Failed to check desktop update", "デスクトップ版の更新確認に失敗しました", "Masaüstü güncellemesi denetlenemedi", "Kiểm tra bản cập nhật Desktop thất bại", "데스크톱 업데이트 확인에 실패했습니다", "Falha ao verificar atualização do Desktop", "Не удалось проверить обновления настольного приложения", "No se pudo comprobar la actualización de escritorio", "Prüfung auf Desktop-Update fehlgeschlagen", "Échec de la vérification des mises à jour Desktop", "Gagal memeriksa pembaruan Desktop", "ตรวจสอบการอัปเดตเดสก์ท็อปไม่สำเร็จ", "Impossibile verificare gli aggiornamenti Desktop", "Nie udało się sprawdzić aktualizacji Desktop", "فشل التحقق من تحديث سطح المكتب", "Не вдалося перевірити оновлення настільного застосунку", "בדיקת עדכון גרסת המחשב נכשלה", "Gagal menyemak kemas kini desktop")))
			return
		}
		if upCur, upLat, upAvail, ok := parseDesktopUpdateStatusBody(body); ok {
			currentVersion = firstNonEmpty(upCur, currentVersion)
			latestVersion = upLat
			updateAvailable = upAvail
		}

		var (
			remoteVersion string
			remoteErr     error
			runningCount  int
			wg            sync.WaitGroup
		)
		wg.Add(2)
		safeGo("desktopUpdate.checkRemoteVersion", func() {
			defer wg.Done()
			remoteVersion, remoteErr = p.checkDesktopRemoteVersion(ctx, currentVersion, forceRefresh)
		})
		safeGo("desktopUpdate.computeSummary", func() {
			defer wg.Done()
			if summary := p.computeGatewaySummary(ctx, false); summary != nil {
				runningCount = summary.RunningCount
			}
		})
		wg.Wait()

		if currentVersion != "" && latestVersion != "" && updater.IsNewer(latestVersion, currentVersion) {
			updateAvailable = true
		}
		if remoteErr != nil {
			slog.Warn("[DesktopUpdate] remote manifest check failed", "fallbackVersion", remoteVersion, "err", remoteErr)
		}
		if remoteVersion != "" {
			if latestVersion == "" || updater.IsNewer(remoteVersion, latestVersion) {
				latestVersion = remoteVersion
			}
			if currentVersion != "" && updater.IsNewer(remoteVersion, currentVersion) {
				updateAvailable = true
			}
		}

		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":              true,
			"currentVersion":  currentVersion,
			"latestVersion":   latestVersion,
			"updateAvailable": updateAvailable,
			"runningCount":    runningCount,
		})

	case "/gateway/desktop/changelog":
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rawVersion := strings.TrimSpace(r.URL.Query().Get("version"))
		if rawVersion == "" && r.Method == http.MethodPost && r.Body != nil {
			var req struct {
				Version string `json:"version"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req)
			rawVersion = strings.TrimSpace(req.Version)
		}
		version := updater.NormalizeVersion(rawVersion)
		if rawVersion != "" && !isValidChangelogVersion(version) {
			writeRPCError(w, http.StatusBadRequest, "invalid version")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
		defer cancel()
		if version == "" {
			version = p.resolveDesktopChangelogVersion(ctx)
		}
		if version == "" || !isValidChangelogVersion(version) {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          true,
				"version":     "",
				"markdown":    "",
				"path":        "",
				"unavailable": true,
			})
			return
		}
		payload := map[string]interface{}{
			"version": version,
		}
		body, status, err := p.callUpstreamRPC(ctx, "GetChangelog", payload)
		if err != nil || status != http.StatusOK {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          true,
				"version":     version,
				"markdown":    "",
				"path":        "",
				"unavailable": true,
			})
			return
		}
		var up struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal(body, &up)
		markdown := ""
		if pth := strings.TrimSpace(up.Path); pth != "" {
			if txt, rerr := readSafeChangelogFileForLang(pth, uiLang); rerr == nil {
				markdown = txt
			}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"version":  version,
			"path":     strings.TrimSpace(up.Path),
			"markdown": markdown,
		})

	case "/gateway/desktop/update/apply":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if config.GetDisableRemoteUpdate() {
			writeJSONError(w, "remote update disabled by host policy", http.StatusForbidden)
			return
		}
		var req struct {
			Confirm bool `json:"confirm"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		if !req.Confirm {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "请确认后再执行桌面端更新重启", "請確認後再執行桌面端更新與重新啟動", "Please confirm before updating and restarting Desktop", "デスクトップ版の更新と再起動の前に確認してください", "Masaüstü uygulamasını güncelleyip yeniden başlatmadan önce lütfen onaylayın", "Vui lòng xác nhận trước khi cập nhật và khởi động lại Desktop", "데스크톱을 업데이트하고 재시작하기 전에 확인해 주세요", "Confirme antes de atualizar e reiniciar o Desktop", "Подтвердите перед обновлением и перезапуском настольного приложения", "Confirma antes de actualizar y reiniciar la aplicación de escritorio", "Bitte bestätige vor dem Aktualisieren und Neustarten der Desktop-App", "Veuillez confirmer avant de mettre à jour et redémarrer Desktop", "Harap konfirmasi sebelum memperbarui dan memulai ulang Desktop", "กรุณายืนยันก่อนอัปเดตและรีสตาร์ทแอปเดสก์ท็อป", "Conferma prima di aggiornare e riavviare Desktop", "Potwierdź przed aktualizacją i ponownym uruchomieniem aplikacji Desktop", "يرجى التأكيد قبل تحديث سطح المكتب وإعادة تشغيله", "Підтвердьте перед оновленням і перезапуском настільного застосунку", "יש לאשר לפני עדכון והפעלה מחדש של גרסת המחשב", "Sila sahkan sebelum mengemas kini dan memulakan semula Desktop"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()

		// Check whether Desktop's local updater already has a downloaded/ready update.
		// When Desktop is Idle or still Downloading, ApplyUpdate starts/continues the background
		// download rather than restarting immediately.
		hostUpdatePending := true
		preCtx, preCancel := context.WithTimeout(ctx, 2*time.Second)
		if preBody, preStatus, preErr := p.callUpstreamRPC(preCtx, "GetUpdateStatus", map[string]interface{}{}); preErr == nil && preStatus == http.StatusOK {
			if _, _, avail, parsed := parseDesktopUpdateStatusBody(preBody); parsed {
				hostUpdatePending = avail
			}
		}
		preCancel()

		p.invalidateDesktopRemoteUpdateCache()
		body, status, err := p.callUpstreamRPC(ctx, "ApplyUpdate", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "触发桌面端更新失败", "觸發桌面端更新失敗", "Failed to trigger desktop update", "デスクトップ版の更新開始に失敗しました", "Masaüstü güncellemesi başlatılamadı", "Kích hoạt cập nhật Desktop thất bại", "데스크톱 업데이트 실행에 실패했습니다", "Falha ao acionar atualização do Desktop", "Не удалось запустить обновление настольного приложения", "No se pudo iniciar la actualización de escritorio", "Desktop-Update konnte nicht ausgelöst werden", "Échec du déclenchement de la mise à jour Desktop", "Gagal memicu pembaruan Desktop", "เริ่มการอัปเดตเดสก์ท็อปไม่สำเร็จ", "Impossibile avviare l'aggiornamento Desktop", "Nie udało się uruchomić aktualizacji Desktop", "فشل تشغيل تحديث سطح المكتب", "Не вдалося запустити оновлення настільного застосунку", "הפעלת עדכון גרסת המחשב נכשלה", "Gagal mencetuskan kemas kini desktop")))
			return
		}
		var up struct {
			NotifiedHost bool `json:"notifiedHost"`
			Accepted     bool `json:"accepted"`
		}
		_ = json.Unmarshal(body, &up)
		if p.insp != nil {
			if br, ok := p.insp.(inspector.BackoffResetter); ok {
				br.ResetBackoff()
			}
		}
		msg := i18n.T20For(
			uiLang,
			"已通知桌面端应用更新并重启",
			"已通知桌面端套用更新並重新啟動",
			"Notified Desktop to apply the update and restart",
			"デスクトップ版に更新の適用と再起動を通知しました",
			"Güncellemeyi uygulayıp yeniden başlatması için Masaüstü uygulamasına bildirim gönderildi",
			"Đã thông báo cho Desktop áp dụng bản cập nhật và khởi động lại",
			"데스크톱에 업데이트 적용 및 재시작을 요청했습니다",
			"Desktop notificado para aplicar a atualização e reiniciar",
			"Настольному приложению отправлено уведомление о применении обновления и перезапуске",
			"Se notificó a la aplicación de escritorio para aplicar la actualización y reiniciar",
			"Desktop-App wurde angewiesen, das Update anzuwenden und neu zu starten",
			"Desktop a été invité à appliquer la mise à jour et à redémarrer",
			"Desktop telah diberi tahu untuk menerapkan pembaruan dan memulai ulang",
			"แจ้งแอปเดสก์ท็อปให้ติดตั้งการอัปเดตและรีสตาร์ทแล้ว",
			"Desktop avvisato di applicare l'aggiornamento e riavviare",
			"Powiadomiono aplikację Desktop, aby zastosowała aktualizację i uruchomiła się ponownie",
			"تم إشعار سطح المكتب لتطبيق التحديث وإعادة التشغيل", "Настільний застосунок сповіщено про застосування оновлення та перезапуск", "נשלחה הודעה לגרסת המחשב להחיל את העדכון ולהפעיל מחדש", "Desktop telah dimaklumkan untuk menerapkan kemas kini dan memulakan semula",
		)
		if !hostUpdatePending {
			msg = i18n.T20For(
				uiLang,
				"已通知桌面端触发更新检查与后台下载；下载完成后再次点击即可重启安装",
				"已通知桌面端觸發更新檢查與背景下載；下載完成後再次點擊即可重新啟動並安裝",
				"Notified Desktop to check and download the update in the background; tap again once downloaded to restart and install",
				"デスクトップ版に更新の確認とバックグラウンドダウンロードを通知しました。完了後に再度タップすると再起動してインストールされます",
				"Arka planda güncellemeyi denetleyip indirmesi için Masaüstü uygulamasına bildirim gönderildi; indirme tamamlandığında yeniden başlatıp kurmak için tekrar dokunun",
				"Đã yêu cầu Desktop kiểm tra và tải bản cập nhật nền; chạm lại sau khi tải xong để khởi động lại và cài đặt",
				"데스크톱에 업데이트 확인 및 백그라운드 다운로드를 요청했습니다. 완료 후 다시 탭하여 재시작 및 설치하세요",
				"Desktop notificado para verificar e baixar a atualização em segundo plano; toque novamente quando concluir para reiniciar e instalar",
				"Настольному приложению отправлено уведомление о проверке и фоновой загрузке обновления; нажмите снова после завершения загрузки для перезапуска и установки",
				"Se notificó a la aplicación de escritorio para comprobar y descargar la actualización en segundo plano; vuelve a tocar al finalizar para reiniciar e instalar",
				"Desktop-App wurde angewiesen, das Update im Hintergrund zu prüfen und herunterzuladen; tippe nach Abschluss erneut, um neu zu starten und zu installieren",
				"Desktop a été invité à vérifier et télécharger la mise à jour en arrière-plan ; touchez de nouveau une fois téléchargée pour redémarrer et installer",
				"Desktop telah diberi tahu untuk memeriksa dan mengunduh pembaruan di latar belakang; ketuk lagi setelah selesai untuk memulai ulang dan memasang",
				"แจ้งแอปเดสก์ท็อปให้ตรวจสอบและดาวน์โหลดการอัปเดตในพื้นหลังแล้ว แตะอีกครั้งเมื่อดาวน์โหลดเสร็จเพื่อรีสตาร์ทและติดตั้ง",
				"Desktop avvisato di verificare e scaricare l'aggiornamento in background; tocca di nuovo al termine per riavviare e installare",
				"Powiadomiono aplikację Desktop o sprawdzeniu i pobraniu aktualizacji w tle; po pobraniu stuknij ponownie, aby uruchomić ponownie i zainstalować",
				"تم إشعار سطح المكتب للتحقق من التحديث وتنزيله في الخلفية؛ انقر مرة أخرى بعد اكتمال التنزيل لإعادة التشغيل والتثبيت", "Настільний застосунок сповіщено про перевірку й завантаження оновлення у фоні; натисніть ще раз після завантаження, щоб перезапустити та встановити", "נשלחה הודעה לגרסת המחשב לבדוק ולהוריד את העדכון ברקע; הקש שוב לאחר ההורדה כדי להפעיל מחדש ולהתקין", "Desktop dimaklumkan untuk menyemak dan memuat turun kemas kini di latar belakang; ketik sekali lagi selepas dimuat turun untuk memulakan semula dan memasang",
			)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":           true,
			"notifiedHost": up.NotifiedHost || up.Accepted,
			"message":      msg,
		})

	default:
		http.NotFound(w, r)
	}
}

// ===========================================================================
// 2. Project Code & File Search (SearchCode / SearchFiles + Safe Local Fallback)
// ===========================================================================

type CodeSearchHit struct {
	Path          string   `json:"path"`
	RelativePath  string   `json:"relativePath"`
	URI           string   `json:"uri"`
	LineNumber    int      `json:"lineNumber"`
	Snippet       string   `json:"snippet"`
	MatchStartCol int      `json:"matchStartCol,omitempty"`
	MatchEndCol   int      `json:"matchEndCol,omitempty"`
	ContextBefore []string `json:"contextBefore,omitempty"`
	ContextAfter  []string `json:"contextAfter,omitempty"`
}

type FileSearchHit struct {
	Path         string `json:"path"`
	RelativePath string `json:"relativePath"`
	URI          string `json:"uri"`
	IsDirectory  bool   `json:"isDirectory,omitempty"`
}

func (p *Proxy) resolveWorkspaceTarget(ctx context.Context, cascadeID, workspaceURI string) (wsURI string, localDir string, err error) {
	return p.resolveWorkspaceTargetForLang(ctx, cascadeID, workspaceURI, i18n.GetLang())
}

func (p *Proxy) resolveWorkspaceTargetForLang(ctx context.Context, cascadeID, workspaceURI, lang string) (wsURI string, localDir string, err error) {
	l := i18n.ResolveLang(lang)
	if raw := strings.TrimSpace(workspaceURI); raw != "" {
		if isRemoteURI(raw) {
			return raw, "", nil
		}
		dir, verr := validateWorkspaceDir(raw, false)
		if verr != nil {
			return "", "", verr
		}
		return filePathToURI(dir), dir, nil
	}
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		return "", "", fmt.Errorf("%s", i18n.T20For(l, "缺少有效的工作区或会话 ID", "缺少有效的工作區或對話 ID", "Missing valid workspace or conversation ID", "有効なワークスペースまたは会話 ID が指定されていません", "Geçerli çalışma alanı veya sohbet kimliği eksik", "Thiếu ID không gian làm việc hoặc cuộc trò chuyện hợp lệ", "유효한 워크스페이스 또는 대화 ID가 누락되었습니다", "ID de workspace ou conversa válido ausente", "Отсутствует корректный ID рабочей области или чата", "Falta un ID de espacio de trabajo o conversación válido", "Gültige Workspace- oder Unterhaltungs-ID fehlt", "ID de workspace ou de conversation valide manquant", "ID workspace atau percakapan yang valid tidak ada", "ขาด ID ของ Workspace หรือการสนทนาที่ถูกต้อง", "ID spazio di lavoro o conversazione valido mancante", "Brak prawidłowego ID przestrzeni roboczej lub rozmowy", "معرّف مساحة العمل أو المحادثة الصالح مفقود", "Відсутній дійсний ідентифікатор робочого простору або розмови", "חסר מזהה תקין של סביבת עבודה או שיחה", "ID ruang kerja atau perbualan yang sah tiada"))
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return "", "", fmt.Errorf("upstream language_server unavailable")
	}
	body, err := p.fetchAllTrajectoriesRaw(ctx, port, token)
	if err != nil {
		return "", "", err
	}
	uris := workspaceURIsFromSummaries(body, cid)
	for _, u := range uris {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if isRemoteURI(u) {
			return u, "", nil
		}
		if dir, perr := fileURIToLocalPath(u); perr == nil {
			if validDir, verr := validateWorkspaceDir(dir, true); verr == nil {
				return filePathToURI(validDir), validDir, nil
			}
		}
	}
	return "", "", fmt.Errorf("%s", i18n.T20For(l, "该会话没有关联本地工作区", "此對話未關聯本機工作區", "This conversation has no associated local workspace", "この会話にはローカルワークスペースが関連付けられていません", "Bu sohbetle ilişkili yerel çalışma alanı yok", "Cuộc trò chuyện này không gắn với không gian làm việc cục bộ nào", "이 대화에 연결된 로컬 워크스페이스가 없습니다", "Esta conversa não possui um workspace local associado", "С этим чатом не связана локальная рабочая область", "Esta conversación no tiene un espacio de trabajo local asociado", "Diese Unterhaltung ist mit keinem lokalen Workspace verknüpft", "Cette conversation n'est associée à aucun workspace local", "Percakapan ini tidak terhubung dengan workspace lokal", "การสนทนานี้ไม่มี Workspace ในเครื่องที่เชื่อมโยงไว้", "Questa conversazione non ha uno spazio di lavoro locale associato", "Ta rozmowa nie ma powiązanej lokalnej przestrzeni roboczej", "لا ترتبط هذه المحادثة بمساحة عمل محلية", "Ця розмова не пов'язана з локальним робочим простором", "לשיחה זו אין סביבת עבודה מקומית משויכת", "Perbualan ini tiada ruang kerja setempat yang berkaitan"))
}

func shouldSkipSearchDir(name string) bool {
	switch name {
	case ".git", "node_modules", "DerivedData", "build", "dist", ".next", ".gradle", "target", ".venv", "__pycache__", ".idea":
		return true
	}
	return false
}

var localFallbackSearchSem = make(chan struct{}, 4)

func acquireFallbackSearchSlot(ctx context.Context) (func(), bool) {
	select {
	case localFallbackSearchSem <- struct{}{}:
		return func() { <-localFallbackSearchSem }, true
	case <-ctx.Done():
		return nil, false
	}
}

func isSafeWalkEntryPath(entryPath, rootDir, resolvedRoot string, roots []string) bool {
	if strings.TrimSpace(entryPath) == "" || strings.ContainsRune(entryPath, 0) {
		return false
	}
	if hasUnsafeWindowsPathSyntax(entryPath, runtime.GOOS) || isWindowsDriveRelativePath(entryPath, runtime.GOOS) {
		return false
	}
	canonical := entryPath
	if resolvedRoot != "" {
		if rel, err := filepath.Rel(rootDir, entryPath); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			canonical = filepath.Join(resolvedRoot, rel)
		}
	}
	return isSafeResolvedPathUnderRoots(canonical, roots)
}

func isSafeSearchHitPath(pth string, isDir bool) bool {
	if strings.TrimSpace(pth) == "" {
		return true
	}
	checkPath := stripWindowsLeadingSlashForOS(runtime.GOOS, pth)
	if !IsSafeReadableFilePath(checkPath) {
		return false
	}
	if !isDir && isKeyExtensionPath(checkPath) {
		if f, err := openRegularNoFollow(checkPath); err == nil {
			isPrivKey := isPrivateKeyFileHeader(f)
			_ = f.Close()
			if isPrivKey {
				return false
			}
		}
	}
	return true
}

const (
	maxCodeSearchRegexLen   = 256
	maxCodeSearchRegexDepth = 16
	maxCodeSearchRegexCost  = 1000
)

func estimateRegexpASTCost(re *syntax.Regexp, depth, budget int) (int, error) {
	if re == nil {
		return 0, nil
	}
	if depth > maxCodeSearchRegexDepth {
		return 0, fmt.Errorf("regex nesting depth exceeds limit")
	}
	if budget <= 0 {
		return 0, fmt.Errorf("regex complexity exceeds limit")
	}
	switch re.Op {
	case syntax.OpRepeat:
		factor := re.Max
		if factor < 0 {
			factor = re.Min + 1
		}
		if factor < 1 {
			factor = 1
		}
		if factor > budget {
			return 0, fmt.Errorf("regex repetition exceeds limit")
		}
		subCost := 1
		if len(re.Sub) > 0 {
			var err error
			subCost, err = estimateRegexpASTCost(re.Sub[0], depth+1, budget/factor)
			if err != nil {
				return 0, err
			}
			if subCost < 1 {
				subCost = 1
			}
		}
		total := factor * subCost
		if total > budget {
			return 0, fmt.Errorf("regex repetition complexity exceeds limit")
		}
		return total, nil
	case syntax.OpLiteral:
		cost := 1 + len(re.Rune)
		if cost > budget {
			return 0, fmt.Errorf("regex literal exceeds complexity limit")
		}
		return cost, nil
	case syntax.OpCharClass:
		cost := 1 + len(re.Rune)/2
		if cost > budget {
			return 0, fmt.Errorf("regex character class exceeds complexity limit")
		}
		return cost, nil
	default:
		total := 1
		for _, sub := range re.Sub {
			subCost, err := estimateRegexpASTCost(sub, depth+1, budget-total)
			if err != nil {
				return 0, err
			}
			total += subCost
			if total > budget {
				return 0, fmt.Errorf("regex complexity exceeds limit")
			}
		}
		return total, nil
	}
}

func compileSafeSearchRegexp(query string, caseSensitive bool) (*regexp.Regexp, error) {
	if len(query) == 0 || len(query) > maxCodeSearchRegexLen {
		return nil, fmt.Errorf("regex pattern exceeds maximum length (%d)", maxCodeSearchRegexLen)
	}
	pat := query
	if !caseSensitive {
		pat = "(?i)" + pat
	}
	parsed, err := syntax.Parse(pat, syntax.Perl)
	if err != nil {
		return nil, err
	}
	if _, err := estimateRegexpASTCost(parsed, 0, maxCodeSearchRegexCost); err != nil {
		return nil, err
	}
	return regexp.Compile(pat)
}

func localFallbackCodeSearch(ctx context.Context, rootDir, query string, isRegex, caseSensitive bool, maxResults int) []CodeSearchHit {
	if rootDir == "" || query == "" {
		return nil
	}
	if !IsSafeReadableFilePath(rootDir) {
		return nil
	}
	if maxResults <= 0 || maxResults > 100 {
		maxResults = 60
	}
	var re *regexp.Regexp
	if isRegex {
		var err error
		re, err = compileSafeSearchRegexp(query, caseSensitive)
		if err != nil {
			return nil
		}
	}
	release, ok := acquireFallbackSearchSlot(ctx)
	if !ok {
		return nil
	}
	defer release()

	needle := query
	if !caseSensitive {
		needle = strings.ToLower(query)
	}
	roots := AllowedReadableFileRoots()
	resolvedRoot := evalSymlinksExistingPrefix(filepath.Clean(rootDir))
	hits := make([]CodeSearchHit, 0, 32)
	scanBuf := make([]byte, 32*1024)
	scannedFiles := 0
	const maxFiles = 2500

	_ = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil || len(hits) >= maxResults || scannedFiles >= maxFiles {
			return filepath.SkipAll
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if path != rootDir && (shouldSkipSearchDir(d.Name()) || hasSensitiveDirComponent(path) || isBlockedWindowsSystemPath(path)) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isSafeWalkEntryPath(path, rootDir, resolvedRoot, roots) {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 512*1024 {
			return nil
		}
		scannedFiles++
		f, ferr := openRegularNoFollow(path)
		if ferr != nil {
			return nil
		}
		defer f.Close()

		fi, serr := f.Stat()
		if serr != nil || !fi.Mode().IsRegular() || fi.Size() == 0 || fi.Size() > 512*1024 {
			return nil
		}
		if isKeyExtensionPath(path) {
			if isPrivateKeyFileHeader(f) {
				return nil
			}
			if _, serr := f.Seek(0, io.SeekStart); serr != nil {
				return nil
			}
		}

		// Quick binary check on first 512 bytes
		var head [512]byte
		n, _ := f.Read(head[:])
		for i := 0; i < n; i++ {
			if head[i] == 0 {
				return nil
			}
		}
		_, _ = f.Seek(0, io.SeekStart)

		rel, _ := filepath.Rel(rootDir, path)
		rel = filepath.ToSlash(rel)
		uri := filePathToURI(path)

		sc := bufio.NewScanner(f)
		sc.Buffer(scanBuf, 256*1024)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			line := sc.Text()
			startCol, endCol := -1, -1
			if re != nil {
				if loc := re.FindStringIndex(line); loc != nil {
					startCol, endCol = loc[0], loc[1]
				}
			} else {
				hay := line
				if !caseSensitive {
					hay = strings.ToLower(line)
				}
				if idx := strings.Index(hay, needle); idx >= 0 {
					startCol, endCol = idx, idx+len(needle)
				}
			}
			if startCol >= 0 {
				snip := truncateGraphemeSafe(line, 240, "")
				hits = append(hits, CodeSearchHit{
					Path:          path,
					RelativePath:  rel,
					URI:           uri,
					LineNumber:    lineNo,
					Snippet:       snip,
					MatchStartCol: startCol,
					MatchEndCol:   endCol,
				})
				if len(hits) >= maxResults {
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	return hits
}

func localFallbackFileSearch(ctx context.Context, rootDir, query string, includeDirs bool, maxResults int) []FileSearchHit {
	if rootDir == "" {
		return nil
	}
	if !IsSafeReadableFilePath(rootDir) {
		return nil
	}
	if maxResults <= 0 || maxResults > 100 {
		maxResults = 60
	}
	release, ok := acquireFallbackSearchSlot(ctx)
	if !ok {
		return nil
	}
	defer release()

	needle := strings.ToLower(strings.TrimSpace(query))
	roots := AllowedReadableFileRoots()
	resolvedRoot := evalSymlinksExistingPrefix(filepath.Clean(rootDir))
	hits := make([]FileSearchHit, 0, 32)
	scanned := 0
	const maxEntries = 8000

	_ = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil || len(hits) >= maxResults || scanned >= maxEntries {
			return filepath.SkipAll
		}
		if path == rootDir {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if shouldSkipSearchDir(d.Name()) || hasSensitiveDirComponent(path) || isBlockedWindowsSystemPath(path) {
				return filepath.SkipDir
			}
			if !includeDirs {
				return nil
			}
		}
		if !isSafeWalkEntryPath(path, rootDir, resolvedRoot, roots) {
			return nil
		}
		scanned++
		rel, _ := filepath.Rel(rootDir, path)
		rel = filepath.ToSlash(rel)
		if needle != "" && !strings.Contains(strings.ToLower(rel), needle) {
			return nil
		}
		hits = append(hits, FileSearchHit{
			Path:         path,
			RelativePath: rel,
			URI:          filePathToURI(path),
			IsDirectory:  d.IsDir(),
		})
		return nil
	})
	return hits
}

// HandleWorkspaceSearch serves POST /gateway/search/code and POST /gateway/search/files.
func (p *Proxy) HandleWorkspaceSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	switch r.URL.Path {
	case "/gateway/search/code":
		var req struct {
			CascadeID       string `json:"cascadeId"`
			WorkspaceURI    string `json:"workspaceUri"`
			Query           string `json:"query"`
			IsRegex         bool   `json:"isRegex"`
			CaseSensitive   bool   `json:"caseSensitive"`
			CaseSensitivity string `json:"caseSensitivity"`
			MaxResults      int    `json:"maxResults"`
			LinesContext    int    `json:"linesContext"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		query := strings.TrimSpace(req.Query)
		if query == "" {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "results": []CodeSearchHit{}})
			return
		}
		wsURI, localDir, err := p.resolveWorkspaceTargetForLang(ctx, req.CascadeID, req.WorkspaceURI, uiLang)
		if err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		maxRes := req.MaxResults
		if maxRes <= 0 || maxRes > 100 {
			maxRes = 60
		}
		cs := strings.TrimSpace(req.CaseSensitivity)
		if cs == "" {
			if req.CaseSensitive {
				cs = "CASE_SENSITIVITY_YES"
			} else {
				cs = "CASE_SENSITIVITY_AUTO"
			}
		}
		payload := map[string]interface{}{
			"workspaceUri":    wsURI,
			"query":           query,
			"isRegex":         req.IsRegex,
			"caseSensitivity": cs,
			"maxResults":      maxRes,
		}
		if req.LinesContext > 0 && req.LinesContext <= 5 {
			payload["linesContext"] = req.LinesContext
		}
		body, status, rpcErr := p.callUpstreamRPC(ctx, "SearchCode", payload)
		results := make([]CodeSearchHit, 0)
		source := "upstream"
		if rpcErr == nil && status == http.StatusOK {
			var up struct {
				Results []struct {
					AbsoluteURI                string            `json:"absoluteUri"`
					LineNumber                 int               `json:"lineNumber"`
					Snippet                    string            `json:"snippet"`
					MatchStartCol              int               `json:"matchStartCol"`
					MatchEndCol                int               `json:"matchEndCol"`
					ContextBefore              []string          `json:"contextBefore"`
					ContextAfter               []string          `json:"contextAfter"`
					WorkspaceUrisToRelativeMap map[string]string `json:"workspaceUrisToRelativePaths"`
				} `json:"results"`
			}
			if json.Unmarshal(body, &up) == nil {
				for _, r := range up.Results {
					uri := strings.TrimSpace(r.AbsoluteURI)
					pth := uriToFilePath(uri)
					rel := ""
					for _, v := range r.WorkspaceUrisToRelativeMap {
						if strings.TrimSpace(v) != "" {
							rel = filepath.ToSlash(strings.TrimSpace(v))
							break
						}
					}
					if pth == "" && localDir != "" && rel != "" {
						pth = filepath.Join(localDir, filepath.FromSlash(rel))
					}
					if pth != "" && !isRemoteURI(uri) && !isRemoteURI(pth) && !isSafeSearchHitPath(pth, false) {
						continue
					}
					if rel == "" && localDir != "" && pth != "" {
						if computed, rerr := filepath.Rel(localDir, pth); rerr == nil {
							rel = filepath.ToSlash(computed)
						}
					}
					if rel == "" {
						rel = filepath.Base(pth)
					}
					results = append(results, CodeSearchHit{
						Path:          pth,
						RelativePath:  rel,
						URI:           uri,
						LineNumber:    r.LineNumber,
						Snippet:       r.Snippet,
						MatchStartCol: r.MatchStartCol,
						MatchEndCol:   r.MatchEndCol,
						ContextBefore: r.ContextBefore,
						ContextAfter:  r.ContextAfter,
					})
				}
			}
		}
		if len(results) == 0 && localDir != "" {
			if fb := localFallbackCodeSearch(ctx, localDir, query, req.IsRegex, req.CaseSensitive, maxRes); len(fb) > 0 {
				results = fb
				source = "local"
			}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":           true,
			"workspaceUri": wsURI,
			"source":       source,
			"results":      results,
		})

	case "/gateway/search/files":
		var req struct {
			CascadeID          string `json:"cascadeId"`
			WorkspaceURI       string `json:"workspaceUri"`
			Query              string `json:"query"`
			MaxResults         int    `json:"maxResults"`
			IncludeDirectories bool   `json:"includeDirectories"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		wsURI, localDir, err := p.resolveWorkspaceTargetForLang(ctx, req.CascadeID, req.WorkspaceURI, uiLang)
		if err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		maxRes := req.MaxResults
		if maxRes <= 0 || maxRes > 100 {
			maxRes = 60
		}
		payload := map[string]interface{}{
			"workspaceUri":       wsURI,
			"query":              strings.TrimSpace(req.Query),
			"maxResults":         maxRes,
			"includeDirectories": req.IncludeDirectories,
		}
		if cid := strings.TrimSpace(req.CascadeID); cid != "" {
			payload["conversationId"] = cid
		}
		body, status, rpcErr := p.callUpstreamRPC(ctx, "SearchFiles", payload)
		results := make([]FileSearchHit, 0)
		source := "upstream"
		if rpcErr == nil && status == http.StatusOK {
			var up struct {
				Results []json.RawMessage `json:"results"`
				Matches []struct {
					Path         string `json:"path"`
					RelativePath string `json:"relativePath"`
					IsDirectory  bool   `json:"isDirectory"`
				} `json:"matches"`
			}
			if json.Unmarshal(body, &up) == nil {
				for _, m := range up.Matches {
					pth := strings.TrimSpace(m.Path)
					rel := filepath.ToSlash(strings.TrimSpace(m.RelativePath))
					if pth == "" && localDir != "" && rel != "" {
						pth = filepath.Join(localDir, filepath.FromSlash(rel))
					}
					if pth != "" && !isRemoteURI(pth) && !isSafeSearchHitPath(pth, m.IsDirectory) {
						continue
					}
					if rel == "" && localDir != "" && pth != "" {
						if r, rerr := filepath.Rel(localDir, pth); rerr == nil {
							rel = filepath.ToSlash(r)
						}
					}
					if pth != "" {
						results = append(results, FileSearchHit{
							Path:         pth,
							RelativePath: firstNonEmpty(rel, filepath.Base(pth)),
							URI:          filePathToURI(pth),
							IsDirectory:  m.IsDirectory,
						})
					}
				}
				for _, rawItem := range up.Results {
					var s string
					if json.Unmarshal(rawItem, &s) == nil && strings.TrimSpace(s) != "" {
						rawStr := strings.TrimSpace(s)
						pth := uriToFilePath(rawStr)
						if pth != "" && !isRemoteURI(rawStr) && !isRemoteURI(pth) && !isSafeSearchHitPath(pth, false) {
							continue
						}
						rel := pth
						if localDir != "" {
							if r, rerr := filepath.Rel(localDir, pth); rerr == nil {
								rel = filepath.ToSlash(r)
							}
						}
						results = append(results, FileSearchHit{
							Path:         pth,
							RelativePath: rel,
							URI:          filePathToURI(pth),
						})
						continue
					}
					var obj struct {
						AbsoluteURI  string `json:"absoluteUri"`
						URI          string `json:"uri"`
						Path         string `json:"path"`
						RelativePath string `json:"relativePath"`
						IsDirectory  bool   `json:"isDirectory"`
					}
					if json.Unmarshal(rawItem, &obj) == nil {
						uri := firstNonEmpty(strings.TrimSpace(obj.AbsoluteURI), strings.TrimSpace(obj.URI))
						pth := firstNonEmpty(strings.TrimSpace(obj.Path), uriToFilePath(uri))
						rel := filepath.ToSlash(strings.TrimSpace(obj.RelativePath))
						if pth == "" && localDir != "" && rel != "" {
							pth = filepath.Join(localDir, filepath.FromSlash(rel))
						}
						if pth != "" && !isRemoteURI(uri) && !isRemoteURI(pth) && !isSafeSearchHitPath(pth, obj.IsDirectory) {
							continue
						}
						if uri == "" && pth != "" {
							uri = filePathToURI(pth)
						}
						if rel == "" && localDir != "" && pth != "" {
							if r, rerr := filepath.Rel(localDir, pth); rerr == nil {
								rel = filepath.ToSlash(r)
							}
						}
						if pth != "" || uri != "" {
							results = append(results, FileSearchHit{
								Path:         pth,
								RelativePath: firstNonEmpty(rel, filepath.Base(pth)),
								URI:          uri,
								IsDirectory:  obj.IsDirectory,
							})
						}
					}
				}
			}
		}
		if len(results) == 0 && localDir != "" {
			if fb := localFallbackFileSearch(ctx, localDir, req.Query, req.IncludeDirectories, maxRes); len(fb) > 0 {
				results = fb
				source = "local"
			}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":           true,
			"workspaceUri": wsURI,
			"source":       source,
			"results":      results,
		})

	default:
		http.NotFound(w, r)
	}
}

// ===========================================================================
// 3. Artifact Version Snapshots (GetArtifactSnapshots)
// ===========================================================================

type ArtifactSnapshotItem struct {
	Index        int    `json:"index"`
	ArtifactName string `json:"artifactName"`
	ArtifactURI  string `json:"artifactUri"`
	Content      string `json:"content"`
	LastEdited   string `json:"lastEdited,omitempty"`
	ReviewState  string `json:"reviewState,omitempty"`
	Summary      string `json:"summary,omitempty"`
}

// HandleArtifactSnapshots serves GET/POST /gateway/artifacts/snapshots.
func (p *Proxy) HandleArtifactSnapshots(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	var cascadeID, filterURI, filterName string
	if r.Method == http.MethodPost && r.Body != nil {
		var req struct {
			CascadeID    string `json:"cascadeId"`
			URI          string `json:"uri"`
			ArtifactURI  string `json:"artifactUri"`
			ArtifactName string `json:"artifactName"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req)
		cascadeID = strings.TrimSpace(req.CascadeID)
		filterURI = firstNonEmpty(strings.TrimSpace(req.ArtifactURI), strings.TrimSpace(req.URI))
		filterName = strings.TrimSpace(req.ArtifactName)
	} else {
		q := r.URL.Query()
		cascadeID = strings.TrimSpace(q.Get("cascadeId"))
		filterURI = firstNonEmpty(strings.TrimSpace(q.Get("artifactUri")), strings.TrimSpace(q.Get("uri")))
		filterName = strings.TrimSpace(q.Get("artifactName"))
	}
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少有效的 cascadeId", "缺少有效的 cascadeId", "Missing valid cascadeId", "有効な cascadeId が指定されていません", "Geçerli cascadeId eksik", "Thiếu cascadeId hợp lệ", "유효한 cascadeId가 누락되었습니다", "cascadeId válido ausente", "Отсутствует корректный cascadeId", "Falta un cascadeId válido", "Gültige cascadeId fehlt", "cascadeId valide manquant", "cascadeId yang valid tidak ada", "ขาด cascadeId ที่ถูกต้อง", "cascadeId valido mancante", "Brak prawidłowego cascadeId", "معرّف cascadeId الصالح مفقود", "Відсутній дійсний cascadeId", "חסר cascadeId תקין", "cascadeId yang sah tiada"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	body, status, err := p.callUpstreamRPC(ctx, "GetArtifactSnapshots", map[string]interface{}{
		"cascadeId": cascadeID,
	})
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "获取文档历史版本失败", "取得文件歷史版本失敗", "Failed to load artifact history", "ドキュメント履歴の取得に失敗しました", "Artifact geçmişi yüklenemedi", "Tải lịch sử tài liệu thất bại", "아티팩트 기록을 불러오지 못했습니다", "Falha ao carregar o histórico de artefatos", "Не удалось загрузить историю артефактов", "No se pudo cargar el historial de artefactos", "Artefaktverlauf konnte nicht geladen werden", "Impossible de charger l'historique des artefacts", "Gagal memuat riwayat artefak", "ไม่สามารถโหลดประวัติอาร์ติแฟกต์ได้", "Impossibile caricare la cronologia degli artefatti", "Nie udało się wczytać historii artefaktów", "فشل تحميل سجل المخرجات", "Не вдалося завантажити історію артефактів", "טעינת היסטוריית התוצרים נכשלה", "Gagal memuatkan sejarah artifak")))
		return
	}

	var up struct {
		ArtifactSnapshots []struct {
			ArtifactName        string `json:"artifactName"`
			ArtifactAbsoluteURI string `json:"artifactAbsoluteUri"`
			Content             string `json:"content"`
			LastEdited          string `json:"lastEdited"`
			ReviewState         string `json:"reviewState"`
			ArtifactMetadata    *struct {
				Summary string `json:"summary"`
			} `json:"artifactMetadata"`
		} `json:"artifactSnapshots"`
	}
	if err := json.Unmarshal(body, &up); err != nil {
		writeRPCError(w, http.StatusBadGateway, i18n.T20For(uiLang, "解析文档快照失败", "解析文件快照失敗", "Failed to parse artifact snapshots", "ドキュメントスナップショットの解析に失敗しました", "Artifact anlık görüntüleri ayrıştırılamadı", "Phân tích bản chụp tài liệu thất bại", "아티팩트 스냅샷을 파싱하지 못했습니다", "Falha ao analisar snapshots de artefatos", "Не удалось разобрать снимки артефактов", "No se pudieron analizar las instantáneas de artefactos", "Artefakt-Snapshots konnten nicht verarbeitet werden", "Impossible d'analyser les instantanés d'artefacts", "Gagal mengurai snapshot artefak", "ไม่สามารถแยกวิเคราะห์สแนปช็อตอาร์ติแฟกต์ได้", "Impossibile analizzare gli snapshot degli artefatti", "Nie udało się przeanalizować migawek artefaktów", "فشل تحليل لقطات المخرجات", "Не вдалося розібрати знімки артефактів", "ניתוח תמונות המצב של התוצרים נכשל", "Gagal menghuraikan syot kilat artifak"))
		return
	}

	normPath := func(raw string) string {
		return strings.ToLower(filepath.ToSlash(filepath.Clean(uriToFilePath(raw))))
	}
	wantPath := ""
	if filterURI != "" {
		wantPath = normPath(filterURI)
	}
	wantBase := strings.ToLower(strings.TrimSpace(filterName))
	if wantBase == "" && filterURI != "" {
		wantBase = strings.ToLower(filepath.Base(uriToFilePath(filterURI)))
	}

	out := make([]ArtifactSnapshotItem, 0, len(up.ArtifactSnapshots))
	for i, s := range up.ArtifactSnapshots {
		itemURI := strings.TrimSpace(s.ArtifactAbsoluteURI)
		itemName := firstNonEmpty(strings.TrimSpace(s.ArtifactName), filepath.Base(uriToFilePath(itemURI)))
		if wantPath != "" {
			gotPath := normPath(itemURI)
			if gotPath != wantPath && !strings.EqualFold(filepath.Base(gotPath), wantBase) && !strings.EqualFold(itemName, wantBase) {
				continue
			}
		} else if wantBase != "" && !strings.EqualFold(itemName, wantBase) {
			continue
		}
		summary := ""
		if s.ArtifactMetadata != nil {
			summary = strings.TrimSpace(s.ArtifactMetadata.Summary)
		}
		out = append(out, ArtifactSnapshotItem{
			Index:        i + 1,
			ArtifactName: itemName,
			ArtifactURI:  itemURI,
			Content:      s.Content,
			LastEdited:   strings.TrimSpace(s.LastEdited),
			ReviewState:  strings.TrimSpace(s.ReviewState),
			Summary:      summary,
		})
	}
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"cascadeId": cascadeID,
		"snapshots": out,
	})
}

// ===========================================================================
// 4. Worktree Create / Update Pull Request (UpdatePRForWorktree)
// ===========================================================================

// HandleWorktreePR serves POST /gateway/worktree/pr.
func (p *Proxy) HandleWorktreePR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	var req struct {
		CascadeID     string `json:"cascadeId"`
		Title         string `json:"title"`
		Body          string `json:"body"`
		CommitMessage string `json:"commitMessage"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
		return
	}
	cid := strings.TrimSpace(req.CascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少有效的 cascadeId", "缺少有效的 cascadeId", "Missing valid cascadeId", "有効な cascadeId が指定されていません", "Geçerli cascadeId eksik", "Thiếu cascadeId hợp lệ", "유효한 cascadeId가 누락되었습니다", "cascadeId válido ausente", "Отсутствует корректный cascadeId", "Falta un cascadeId válido", "Gültige cascadeId fehlt", "cascadeId valide manquant", "cascadeId yang valid tidak ada", "ขาด cascadeId ที่ถูกต้อง", "cascadeId valido mancante", "Brak prawidłowego cascadeId", "معرّف cascadeId الصالح مفقود", "Відсутній дійсний cascadeId", "חסר cascadeId תקין", "cascadeId yang sah tiada"))
		return
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		writeRPCError(w, http.StatusServiceUnavailable, "no active Antigravity upstream")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	repoRoot, err := p.resolveCascadeRepo(ctx, cid, port, token)
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, err.Error())
		return
	}
	payload := map[string]interface{}{
		"worktreeFsPath": repoRoot,
	}
	if t := strings.TrimSpace(req.Title); t != "" {
		payload["title"] = t
	}
	if b := strings.TrimSpace(req.Body); b != "" {
		payload["body"] = b
	}
	if cm := strings.TrimSpace(req.CommitMessage); cm != "" {
		payload["commitMessage"] = cm
	}
	body, status, rpcErr := p.callUpstreamRPCLong(ctx, "UpdatePRForWorktree", payload)
	if rpcErr != nil {
		writeRPCError(w, status, rpcErr.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "创建或更新 Worktree PR 失败", "建立或更新 Worktree PR 失敗", "Failed to create or update Worktree PR", "Worktree PR の作成・更新に失敗しました", "Worktree PR oluşturulamadı veya güncellenemedi", "Tạo hoặc cập nhật Worktree PR thất bại", "Worktree PR 생성 또는 업데이트에 실패했습니다", "Falha ao criar ou atualizar o Worktree PR", "Не удалось создать или обновить Worktree PR", "No se pudo crear o actualizar el PR del worktree", "Worktree-PR konnte nicht erstellt oder aktualisiert werden", "Impossible de créer ou mettre à jour la PR du Worktree", "Gagal membuat atau memperbarui Worktree PR", "ไม่สามารถสร้างหรืออัปเดต Worktree PR ได้", "Impossibile creare o aggiornare la PR del Worktree", "Nie udało się utworzyć ani zaktualizować PR dla Worktree", "فشل إنشاء أو تحديث Worktree PR", "Не вдалося створити або оновити Worktree PR", "יצירה או עדכון של Worktree PR נכשלו", "Gagal mencipta atau mengemas kini Worktree PR")))
		return
	}
	var up struct {
		PrURL string `json:"prUrl"`
	}
	_ = json.Unmarshal(body, &up)
	invalidateGitStatusCache(repoRoot)
	p.RecordCascadeGitPush(cid, repoRoot)
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":    true,
		"prUrl": strings.TrimSpace(up.PrURL),
	})
}

// ===========================================================================
// 5. Conversation Starring (UpdateConversationAnnotations + local .pbtxt mirror)
// ===========================================================================

// HandleStarCascade serves POST /gateway/cascade/star.
func (p *Proxy) HandleStarCascade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	var req struct {
		CascadeID string `json:"cascadeId"`
		Starred   *bool  `json:"starred"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
		return
	}
	cid := strings.TrimSpace(req.CascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		writeRPCError(w, http.StatusBadRequest, "invalid cascadeId")
		return
	}
	starred := true
	if req.Starred != nil {
		starred = *req.Starred
	}
	if port, _ := p.ActiveUpstream(); port > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		_, status, err := p.callUpstreamRPC(ctx, "UpdateConversationAnnotations", map[string]interface{}{
			"cascadeIds":       []string{cid},
			"annotations":      map[string]interface{}{"starred": starred},
			"mergeAnnotations": true,
		})
		if err != nil {
			writeRPCError(w, http.StatusBadGateway, "upstream star failed: "+err.Error())
			return
		}
		if status >= 400 {
			writeRPCError(w, status, fmt.Sprintf("upstream star returned HTTP %d", status))
			return
		}
	}

	writeAnnotationStarredInDir(p.resolveAnnotationWriteDirForCascade(cid), cid, starred)

	p.SuppressDesktopFocus(AntiReflectionDuration)
	p.invalidateAllTrajectories()
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"cascadeId": cid,
		"starred":   starred,
	})
}
