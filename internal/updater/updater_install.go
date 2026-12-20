package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/procutil"
)

func downloadFileWithSHA256(
	ctx context.Context,
	o Options,
	rawURL, destPath string,
	onProgress func(downloaded, total int64, bytesPerSec float64),
) (string, error) {
	attemptTimeout := o.DownloadAttemptTimeout
	if attemptTimeout <= 0 {
		attemptTimeout = defaultDownloadAttemptTimeout
	}
	attemptCtx, attemptCancel := context.WithTimeout(ctx, attemptTimeout)
	defer attemptCancel()

	resp, err := doWithProxyDirectFallback(
		attemptCtx, o, rawURL, attemptTimeout,
		func(c *http.Client) *http.Client { return withHTTPSRedirectGuard(c, o.HTTPClientFactory == nil) },
		nil,
	)
	if err != nil {
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return "", fmt.Errorf("source timed out after %s", attemptTimeout)
		}
		return "", sanitizeHTTPError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return "", err
	}
	defer out.Close()

	startTime := time.Now()
	var (
		downloaded     atomic.Int64
		lastReadUnixNs atomic.Int64
		abortReason    atomic.Value
	)
	lastReadUnixNs.Store(startTime.UnixNano())

	stopWatchdog := make(chan struct{})
	watchdogDone := make(chan struct{})
	go func() {
		defer close(watchdogDone)
		tick := o.DownloadStallTimeout / 4
		if tick <= 0 || tick > 500*time.Millisecond {
			tick = 500 * time.Millisecond
		}
		if tick < 10*time.Millisecond {
			tick = 10 * time.Millisecond
		}
		ticker := time.NewTicker(tick)
		defer ticker.Stop()
		for {
			select {
			case <-stopWatchdog:
				return
			case <-attemptCtx.Done():
				return
			case now := <-ticker.C:
				lastRead := time.Unix(0, lastReadUnixNs.Load())
				stalledFor := now.Sub(lastRead)
				if o.DownloadStallTimeout > 0 && stalledFor >= o.DownloadStallTimeout {
					abortReason.Store(fmt.Errorf("download stalled (no data for %s)", stalledFor.Round(100*time.Millisecond)))
					attemptCancel()
					return
				}
				elapsed := now.Sub(startTime)
				if o.DownloadLowSpeedGrace > 0 && o.DownloadMinSpeedBytesPerSec > 0 && elapsed >= o.DownloadLowSpeedGrace {
					got := downloaded.Load()
					avgSpeed := float64(got) / elapsed.Seconds()
					if avgSpeed < float64(o.DownloadMinSpeedBytesPerSec) {
						abortReason.Store(fmt.Errorf("download too slow (%s/s < %s/s)", formatByteSize(int64(avgSpeed)), formatByteSize(o.DownloadMinSpeedBytesPerSec)))
						attemptCancel()
						return
					}
				}
			}
		}
	}()

	hasher := sha256.New()
	dst := io.MultiWriter(out, hasher)
	limited := io.LimitReader(resp.Body, maxArchiveSizeBytes+1)
	buf := make([]byte, 32*1024)
	var (
		totalWritten int64
		lastEmit     time.Time
		copyErr      error
	)
	for {
		nr, rerr := limited.Read(buf)
		if nr > 0 {
			now := time.Now()
			lastReadUnixNs.Store(now.UnixNano())
			nw, werr := dst.Write(buf[:nr])
			if nw > 0 {
				totalWritten += int64(nw)
				downloaded.Store(totalWritten)
				if onProgress != nil && (lastEmit.IsZero() || now.Sub(lastEmit) >= o.ProgressInterval) {
					elapsedSec := now.Sub(startTime).Seconds()
					var speed float64
					if elapsedSec > 0.05 {
						speed = float64(totalWritten) / elapsedSec
					}
					onProgress(totalWritten, resp.ContentLength, speed)
					lastEmit = now
				}
			}
			if werr != nil {
				copyErr = werr
				break
			}
			if nw != nr {
				copyErr = io.ErrShortWrite
				break
			}
		}
		if rerr != nil {
			if rerr != io.EOF {
				copyErr = rerr
			}
			break
		}
	}
	close(stopWatchdog)
	<-watchdogDone

	if copyErr != nil {
		if reason, ok := abortReason.Load().(error); ok && reason != nil {
			return "", reason
		}
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return "", fmt.Errorf("source timed out after %s", attemptTimeout)
		}
		return "", sanitizeHTTPError(copyErr)
	}
	if totalWritten > maxArchiveSizeBytes {
		return "", fmt.Errorf("archive exceeds safety size limit (%d bytes)", maxArchiveSizeBytes)
	}
	if totalWritten == 0 {
		return "", fmt.Errorf("downloaded archive is empty")
	}
	if resp.ContentLength > 0 && totalWritten < resp.ContentLength {
		return "", fmt.Errorf("incomplete download (%d/%d bytes)", totalWritten, resp.ContentLength)
	}
	if onProgress != nil {
		elapsedSec := time.Since(startTime).Seconds()
		var speed float64
		if elapsedSec > 0.05 {
			speed = float64(totalWritten) / elapsedSec
		}
		onProgress(totalWritten, resp.ContentLength, speed)
	}
	if err := out.Sync(); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func extractBinary(archivePath, destPath, goos string) error {
	return extractBinaryForLang(archivePath, destPath, goos, i18n.GetLang())
}

func extractBinaryForLang(archivePath, destPath, goos, lang string) error {
	if strings.HasSuffix(strings.ToLower(archivePath), ".zip") {
		return extractBinaryFromZipForLang(archivePath, destPath, goos, lang)
	}
	return extractBinaryFromTarGzForLang(archivePath, destPath, goos, lang)
}

func isCandidateBinaryName(name, goos string) bool {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if goos == "windows" {
		return strings.EqualFold(base, "mgy.exe") || strings.EqualFold(base, "gateway.exe")
	}
	return base == "mgy" || base == "gateway"
}

func extractBinaryFromTarGz(archivePath, destPath, goos string) error {
	return extractBinaryFromTarGzForLang(archivePath, destPath, goos, i18n.GetLang())
}

func extractBinaryFromTarGzForLang(archivePath, destPath, goos, lang string) error {
	l := i18n.ResolveLang(lang)
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("gzip reader: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("tar read: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		if !isCandidateBinaryName(hdr.Name, goos) {
			continue
		}
		return writeStagedBinary(destPath, tr)
	}
	return fmt.Errorf("%s", i18n.T20For(l,
		"归档中未找到 mgy 可执行文件",
		"封存檔中未找到 mgy 執行檔",
		"mgy binary not found in archive",
		"アーカイブ内に mgy バイナリが見つかりません",
		"arşivde mgy ikili dosyası bulunamadı",
		"không tìm thấy tệp thực thi mgy trong gói nén",
		"압축 파일에서 mgy 실행 파일을 찾을 수 없어요",
		"binário mgy não encontrado no arquivo compactado",
		"исполняемый файл mgy не найден в архиве",
		"no se encontró el binario mgy en el archivo",
		"mgy-Binärdatei im Archiv nicht gefunden",
		"binaire mgy introuvable dans l'archive",
		"file biner mgy tidak ditemukan dalam arsip",
		"ไม่พบไฟล์ไบนารี mgy ในไฟล์บีบอัด",
		"binario mgy non trovato nell'archivio",
		"nie znaleziono pliku binarnego mgy w archiwum",
		"لم يتم العثور على ملف mgy التنفيذي داخل الأرشيف",
		"бінарний файл mgy не знайдено в архіві",
		"קובץ ההרצה mgy לא נמצא בארכיון",
		"binari mgy tidak ditemui dalam arkib",
	))
}

func extractBinaryFromZip(archivePath, destPath, goos string) error {
	return extractBinaryFromZipForLang(archivePath, destPath, goos, i18n.GetLang())
}

func extractBinaryFromZipForLang(archivePath, destPath, goos, lang string) error {
	l := i18n.ResolveLang(lang)
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("zip reader: %w", err)
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !isCandidateBinaryName(f.Name, goos) {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeStagedBinary(destPath, rc)
		_ = rc.Close()
		return err
	}
	return fmt.Errorf("%s", i18n.T20For(l,
		"zip 归档中未找到 mgy.exe 可执行文件",
		"zip 封存檔中未找到 mgy.exe 執行檔",
		"mgy.exe binary not found in zip archive",
		"zip アーカイブ内に mgy.exe が見つかりません",
		"zip arşivinde mgy.exe ikili dosyası bulunamadı",
		"không tìm thấy tệp thực thi mgy.exe trong gói zip",
		"zip 압축 파일에서 mgy.exe 실행 파일을 찾을 수 없어요",
		"binário mgy.exe não encontrado no arquivo zip",
		"исполняемый файл mgy.exe не найден в zip-архиве",
		"no se encontró el binario mgy.exe en el archivo zip",
		"mgy.exe-Binärdatei im ZIP-Archiv nicht gefunden",
		"binaire mgy.exe introuvable dans l'archive zip",
		"file biner mgy.exe tidak ditemukan dalam arsip zip",
		"ไม่พบไฟล์ไบนารี mgy.exe ในไฟล์ zip",
		"binario mgy.exe non trovato nell'archivio zip",
		"nie znaleziono pliku binarnego mgy.exe w archiwum zip",
		"لم يتم العثور على ملف mgy.exe التنفيذي داخل أرشيف zip",
		"бінарний файл mgy.exe не знайдено в zip-архіві",
		"קובץ ההרצה mgy.exe לא נמצא בארכיון ה-zip",
		"binari mgy.exe tidak ditemui dalam arkib zip",
	))
}

func writeStagedBinary(destPath string, src io.Reader) error {
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, maxBinarySizeBytes+1))
	if err != nil {
		_ = out.Close()
		return err
	}
	if n > maxBinarySizeBytes {
		_ = out.Close()
		return fmt.Errorf("binary exceeds safety size limit")
	}
	if n == 0 {
		_ = out.Close()
		return fmt.Errorf("extracted binary is empty")
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chmod(destPath, 0755)
	return nil
}

func prepareDarwinBinary(binPath string) {
	_ = exec.Command("xattr", "-d", "com.apple.quarantine", binPath).Run()
	_ = exec.Command("codesign", "-s", "-", "-f", binPath).Run()
}

var (
	verifyExecTimeoutUnix    = 10 * time.Second
	verifyExecTimeoutWindows = 20 * time.Second
)

func verifyBinaryTimeout(goos string) time.Duration {
	if goos == "windows" {
		return verifyExecTimeoutWindows
	}
	return verifyExecTimeoutUnix
}

func verifyBinaryExecutable(ctx context.Context, binPath string) error {
	return verifyBinaryExecutableForOS(ctx, binPath, runtime.GOOS)
}

func verifyBinaryExecutableForOS(ctx context.Context, binPath, goos string) error {
	return verifyBinaryExecutableForOSLang(ctx, binPath, goos, i18n.GetLang())
}

func verifyBinaryExecutableForOSLang(ctx context.Context, binPath, goos, lang string) error {
	l := i18n.ResolveLang(lang)
	timeout := verifyBinaryTimeout(goos)
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	vctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := procutil.HideWindow(exec.CommandContext(vctx, binPath, "version")).CombinedOutput()
	if err != nil {
		return fmt.Errorf(i18n.T20For(l,
			"执行新版本 `mgy version` 失败: %w (%s)",
			"執行新版本 `mgy version` 失敗: %w (%s)",
			"failed to execute new `mgy version`: %w (%s)",
			"新しい `mgy version` の実行に失敗しました: %w (%s)",
			"yeni `mgy version` çalıştırılamadı: %w (%s)",
			"không thể chạy `mgy version` mới: %w (%s)",
			"새 `mgy version` 실행에 실패했어요: %w (%s)",
			"falha ao executar o novo `mgy version`: %w (%s)",
			"не удалось выполнить новый `mgy version`: %w (%s)",
			"no se pudo ejecutar el nuevo `mgy version`: %w (%s)",
			"neues `mgy version` konnte nicht ausgeführt werden: %w (%s)",
			"impossible d'exécuter le nouveau `mgy version` : %w (%s)",
			"gagal menjalankan `mgy version` baru: %w (%s)",
			"รัน `mgy version` เวอร์ชันใหม่ไม่สำเร็จ: %w (%s)",
			"impossibile eseguire il nuovo `mgy version`: %w (%s)",
			"nie udało się uruchomić nowego `mgy version`: %w (%s)",
			"فشل تشغيل `mgy version` الجديد: %w (%s)",
			"не вдалося виконати новий `mgy version`: %w (%s)",
			"הרצת `mgy version` החדש נכשלה: %w (%s)",
			"gagal menjalankan `mgy version` baharu: %w (%s)",
		), err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), "Multigravity (mgy)") {
		return fmt.Errorf(i18n.T20For(l,
			"新版本输出异常: %q",
			"新版本輸出異常: %q",
			"unexpected output from new binary: %q",
			"新しいバイナリの出力が不正です: %q",
			"yeni ikili dosyadan beklenmeyen çıktı: %q",
			"đầu ra bất thường từ tệp thực thi mới: %q",
			"새 실행 파일의 출력이 올바르지 않아요: %q",
			"saída inesperada do novo binário: %q",
			"неожиданный вывод нового бинарного файла: %q",
			"salida inesperada del nuevo binario: %q",
			"unerwartete Ausgabe der neuen Binärdatei: %q",
			"sortie inattendue du nouveau binaire : %q",
			"output tak terduga dari file biner baru: %q",
			"เอาต์พุตจากไบนารีใหม่ไม่ถูกต้อง: %q",
			"output imprevisto dal nuovo binario: %q",
			"nieoczekiwane wyjście nowego pliku binarnego: %q",
			"مخرجات غير متوقعة من الملف التنفيذي الجديد: %q",
			"неочікуваний вивід нового бінарного файлу: %q",
			"פלט בלתי צפוי מהקובץ הבינארי החדש: %q",
			"output tidak dijangka daripada binari baharu: %q",
		), strings.TrimSpace(string(out)))
	}
	return nil
}

// IsBinaryLockedError reports whether err indicates the target executable or its Windows
// .old backup is locked/busy by another running process.
func IsBinaryLockedError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrBinaryLocked) || isOSBinaryLockErrno(err) {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "text file busy") ||
		strings.Contains(lower, "being used by another process") ||
		strings.Contains(lower, "sharing violation") ||
		strings.Contains(lower, "lock violation")
}

func replaceBinary(stagedPath, targetPath, goos string) error {
	return replaceBinaryForLang(stagedPath, targetPath, goos, i18n.GetLang())
}

func replaceBinaryForLang(stagedPath, targetPath, goos, lang string) error {
	l := i18n.ResolveLang(lang)
	if goos != "windows" {
		if err := os.Rename(stagedPath, targetPath); err != nil {
			if IsBinaryLockedError(err) {
				return wrapSentinelError(ErrBinaryLocked, err)
			}
			if isOSPermissionDeniedErrno(err) {
				return wrapSentinelError(ErrPermissionDenied, err)
			}
			return err
		}
		_ = os.Chmod(targetPath, 0755)
		return nil
	}

	// Windows: a running .exe cannot be overwritten directly, but it can be renamed away.
	oldPath := targetPath + ".old"
	oldRemoveErr := os.Remove(oldPath)
	oldStillExists := oldRemoveErr != nil && !os.IsNotExist(oldRemoveErr)
	oldLocked := oldStillExists && (IsBinaryLockedError(oldRemoveErr) || isWindowsFileLocked(oldPath))

	hadExisting := false
	if _, err := os.Stat(targetPath); err == nil {
		hadExisting = true
		if err := os.Rename(targetPath, oldPath); err != nil {
			outErr := fmt.Errorf(i18n.T20For(l,
				"无法备份旧版可执行文件: %w",
				"無法備份舊版執行檔: %w",
				"failed to back up previous binary: %w",
				"旧バイナリのバックアップに失敗しました: %w",
				"önceki ikili dosya yedeklenemedi: %w",
				"không thể sao lưu tệp thực thi cũ: %w",
				"이전 실행 파일을 백업하지 못했어요: %w",
				"falha ao fazer backup do binário anterior: %w",
				"не удалось создать резервную копию прежнего бинарного файла: %w",
				"no se pudo hacer copia de seguridad del binario anterior: %w",
				"Sicherung der vorherigen Binärdatei fehlgeschlagen: %w",
				"impossible de sauvegarder l'ancien binaire : %w",
				"gagal mencadangkan file biner sebelumnya: %w",
				"สำรองไฟล์ไบนารีเดิมไม่สำเร็จ: %w",
				"impossibile eseguire il backup del binario precedente: %w",
				"nie udało się utworzyć kopii zapasowej poprzedniego pliku binarnego: %w",
				"فشل عمل نسخة احتياطية للملف التنفيذي السابق: %w",
				"не вдалося створити резервну копію попереднього бінарного файлу: %w",
				"גיבוי הקובץ הבינארי הקודם נכשל: %w",
				"gagal membuat sandaran binari sebelumnya: %w",
			), err)
			if oldLocked || IsBinaryLockedError(err) {
				return wrapSentinelError(ErrBinaryLocked, outErr)
			}
			if isOSPermissionDeniedErrno(err) || (oldStillExists && isOSPermissionDeniedErrno(oldRemoveErr)) {
				return wrapSentinelError(ErrPermissionDenied, outErr)
			}
			return outErr
		}
	}

	if err := os.Rename(stagedPath, targetPath); err != nil {
		if hadExisting {
			_ = os.Rename(oldPath, targetPath)
		}
		if IsBinaryLockedError(err) {
			return wrapSentinelError(ErrBinaryLocked, err)
		}
		if isOSPermissionDeniedErrno(err) {
			return wrapSentinelError(ErrPermissionDenied, err)
		}
		return err
	}

	// Best-effort removal of old binary (may still be locked if mgy is running; cleaned up next update).
	_ = os.Remove(oldPath)

	// Keep WindowsApps and ~/.local/bin copies in sync when installed via scripts/install.ps1.
	syncWindowsAppsCopy(targetPath)
	return nil
}

func syncWindowsAppsCopy(targetPath string) {
	syncWindowsSiblingCopy(targetPath, os.Getenv("LOCALAPPDATA"), func() string {
		h, _ := os.UserHomeDir()
		return h
	}())
}

func syncWindowsSiblingCopy(targetPath, localAppData, homeDir string) {
	cleanTarget := filepath.Clean(strings.TrimSpace(targetPath))
	if cleanTarget == "" {
		return
	}
	var candidates []string
	if la := strings.TrimSpace(localAppData); la != "" {
		candidates = append(candidates, filepath.Join(la, "Microsoft", "WindowsApps", "mgy.exe"))
	}
	if hd := strings.TrimSpace(homeDir); hd != "" {
		candidates = append(candidates, filepath.Join(hd, ".local", "bin", "mgy.exe"))
	}
	for _, sibling := range candidates {
		cleanSibling := filepath.Clean(sibling)
		if strings.EqualFold(cleanSibling, cleanTarget) {
			continue
		}
		fi, err := os.Stat(cleanSibling)
		if err != nil || fi.IsDir() {
			continue
		}
		if err := copyFileBestEffort(cleanTarget, cleanSibling); err != nil {
			slog.Warn("[Updater] failed to sync Windows sibling binary copy", "src", cleanTarget, "dst", cleanSibling, "err", err)
		}
	}
}

func copyFileBestEffort(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.CreateTemp(filepath.Dir(dst), ".mgy-sibling-*.tmp")
	if err != nil {
		return err
	}
	tmp := out.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0755); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		if runtime.GOOS != "windows" {
			return err
		}
		// Windows refuses to overwrite a mapped running .exe in place, but allows renaming it aside
		// to .old first (mirroring replaceBinary). Roll back .old -> dst if the second rename fails.
		oldPath := dst + ".old"
		_ = os.Remove(oldPath)
		if mvErr := os.Rename(dst, oldPath); mvErr != nil {
			return fmt.Errorf("rename running sibling aside: %w (direct rename: %v)", mvErr, err)
		}
		if mvErr := os.Rename(tmp, dst); mvErr != nil {
			_ = os.Rename(oldPath, dst)
			return fmt.Errorf("install sibling after rename-aside: %w", mvErr)
		}
		_ = os.Remove(oldPath)
	}
	cleanup = false
	return nil
}

// ProbeRunningGatewayVersion checks whether a local gateway is listening on the given port.
func ProbeRunningGatewayVersion(port int) (string, bool) {
	if port <= 0 {
		return "", false
	}
	tr := localtls.NewLoopbackTransport()
	tr.DisableKeepAlives = true
	client := &http.Client{
		Timeout:   1500 * time.Millisecond,
		Transport: tr,
	}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var payload struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&payload); err != nil {
		return "", false
	}
	if payload.Status != "ok" {
		return "", false
	}
	return payload.Version, true
}
