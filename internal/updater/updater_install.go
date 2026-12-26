package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/rand"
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
	"strconv"
	"strings"
	"sync"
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
	outClosed := false
	defer func() {
		if !outClosed {
			_ = out.Close()
		}
	}()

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
	outClosed = true
	if err := out.Close(); err != nil {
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
	return fmt.Errorf("%s", i18n.CatFor(l, "updater.updater_install.mgy_binary_not_found_in_archive"))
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
		mode := f.Mode()
		if f.FileInfo().IsDir() || mode&os.ModeSymlink != 0 || (mode.Type() != 0 && !mode.IsRegular()) {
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
	return fmt.Errorf("%s", i18n.CatFor(l, "updater.updater_install.mgy_exe_binary_not_found_in_zip_arch"))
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
		return fmt.Errorf(i18n.CatFor(l, "updater.updater_install.failed_to_execute_new_mgy_version_w"), err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), "Multigravity (mgy)") {
		return fmt.Errorf(i18n.CatFor(l, "updater.updater_install.unexpected_output_from_new_binary_q"), strings.TrimSpace(string(out)))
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

var (
	// replaceBinaryMu serializes end-to-end replaceBinaryForLang calls (including
	// post-replace Windows sibling sync) so one goroutine cannot rename targetPath
	// while another goroutine has targetPath open for reading via os.Open (which
	// omits FILE_SHARE_DELETE on Windows).
	replaceBinaryMu sync.Mutex
	// copyFileMu is a pure leaf lock that serializes in-process target replacement
	// renames/rollbacks in replaceBinaryTarget and replaceFileBestEffort.
	// Lock ordering is strictly replaceBinaryMu -> copyFileMu (never reversed),
	// and copyFileMu is never held while invoking another locking helper.
	copyFileMu    sync.Mutex
	backupPathSeq atomic.Uint64
)

const staleOldBackupMinAge = 10 * time.Minute

func uniqueBackupPath(targetPath string) string {
	var randBuf [4]byte
	var suffix string
	if _, err := rand.Read(randBuf[:]); err == nil {
		suffix = hex.EncodeToString(randBuf[:])
	} else {
		suffix = fmt.Sprintf("%016x", time.Now().UnixNano())
	}
	seq := backupPathSeq.Add(1)
	return fmt.Sprintf("%s.%d.%d.%d.%s.old", targetPath, os.Getpid(), time.Now().Unix(), seq, suffix)
}

func isASCIIHex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func parseBackupTimestamp(name, prefix, goos string) (time.Time, bool) {
	const suffix = ".old"
	if len(name) <= len(prefix)+len(suffix) {
		return time.Time{}, false
	}
	if goos == "windows" {
		if !strings.EqualFold(name[:len(prefix)], prefix) || !strings.EqualFold(name[len(name)-len(suffix):], suffix) {
			return time.Time{}, false
		}
	} else {
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			return time.Time{}, false
		}
	}
	middle := name[len(prefix) : len(name)-len(suffix)]
	parts := strings.Split(middle, ".")
	if len(parts) != 4 {
		return time.Time{}, false
	}
	if pid, err := strconv.Atoi(parts[0]); err != nil || pid <= 0 {
		return time.Time{}, false
	}
	unixSec, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || unixSec <= 0 {
		return time.Time{}, false
	}
	if seq, err := strconv.ParseUint(parts[2], 10, 64); err != nil || seq == 0 {
		return time.Time{}, false
	}
	if !isASCIIHex(parts[3]) {
		return time.Time{}, false
	}
	return time.Unix(unixSec, 0), true
}

// cleanupStaleOldBackups removes legacy targetPath+".old" and aged unique
// per-attempt backups left behind by previous Windows self-updates while the
// replaced binary was still running. Age is parsed from the filename creation
// timestamp (not file ModTime, which os.Rename preserves from the old binary)
// so an in-flight backup from a concurrent process is never deleted.
func cleanupStaleOldBackups(targetPath, goos string, now time.Time) {
	_ = os.Remove(targetPath + ".old")
	if goos != "windows" {
		return
	}

	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	prefix := base + "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		createdAt, ok := parseBackupTimestamp(entry.Name(), prefix, goos)
		if !ok {
			continue
		}
		if now.Sub(createdAt) < staleOldBackupMinAge {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}

func replaceBinary(stagedPath, targetPath, goos string) error {
	return replaceBinaryForLang(stagedPath, targetPath, goos, i18n.GetLang())
}

func replaceBinaryForLang(stagedPath, targetPath, goos, lang string) error {
	replaceBinaryMu.Lock()
	defer replaceBinaryMu.Unlock()

	if err := replaceBinaryTarget(stagedPath, targetPath, goos, lang); err != nil {
		return err
	}
	if goos == "windows" {
		// Keep WindowsApps and ~/.local/bin copies in sync when installed via scripts/install.ps1.
		// Runs after replaceBinaryTarget releases copyFileMu; lock order remains replaceBinaryMu -> copyFileMu.
		syncWindowsAppsCopy(targetPath)
	}
	return nil
}

func replaceBinaryTarget(stagedPath, targetPath, goos, lang string) error {
	copyFileMu.Lock()
	defer copyFileMu.Unlock()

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
	// Use a unique per-attempt backup path so concurrent callers (in-process or cross-process)
	// cannot delete or clobber each other's rollback copy, and stale locked .old files from
	// prior updates do not block subsequent updates.
	oldPath := uniqueBackupPath(targetPath)
	hadExisting := false
	if err := os.Rename(targetPath, oldPath); err == nil {
		hadExisting = true
	} else if !os.IsNotExist(err) {
		outErr := fmt.Errorf(i18n.CatFor(l, "updater.updater_install.failed_to_back_up_previous_binary_w"), err)
		if IsBinaryLockedError(err) || isWindowsFileLocked(oldPath) {
			return wrapSentinelError(ErrBinaryLocked, outErr)
		}
		if isOSPermissionDeniedErrno(err) {
			return wrapSentinelError(ErrPermissionDenied, outErr)
		}
		return outErr
	}

	if err := os.Rename(stagedPath, targetPath); err != nil {
		if hadExisting {
			if rbErr := os.Rename(oldPath, targetPath); rbErr != nil {
				if _, statErr := os.Stat(targetPath); statErr == nil {
					_ = os.Remove(oldPath)
				}
			}
		}
		if IsBinaryLockedError(err) {
			return wrapSentinelError(ErrBinaryLocked, err)
		}
		if isOSPermissionDeniedErrno(err) {
			return wrapSentinelError(ErrPermissionDenied, err)
		}
		return err
	}

	// Best-effort removal of old binary (may still be locked if mgy is running; cleaned up on a later update).
	_ = os.Remove(oldPath)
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
		cleanupStaleOldBackups(cleanSibling, "windows", time.Now())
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
	if err := in.Close(); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0755); err != nil {
		return err
	}
	if err := replaceFileBestEffort(tmp, dst, runtime.GOOS, os.Rename); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func replaceFileBestEffort(tmp, dst, goos string, renameFn func(oldpath, newpath string) error) error {
	copyFileMu.Lock()
	defer copyFileMu.Unlock()

	err := renameFn(tmp, dst)
	if err == nil {
		return nil
	}
	if goos != "windows" {
		return err
	}

	// Windows refuses to overwrite a mapped running .exe in place, but allows renaming it aside
	// to a unique per-attempt .old backup first (mirroring replaceBinaryTarget).
	// Using a unique backup path (never shared dst+".old") ensures concurrent processes cannot
	// delete or clobber each other's rollback copy.
	oldPath := uniqueBackupPath(dst)
	if mvErr := renameFn(dst, oldPath); mvErr != nil {
		if os.IsNotExist(mvErr) {
			if retryErr := renameFn(tmp, dst); retryErr == nil {
				return nil
			} else {
				return fmt.Errorf("install sibling after missing dst: %w (initial rename: %v)", retryErr, err)
			}
		}
		return fmt.Errorf("rename running sibling aside: %w (direct rename: %v)", mvErr, err)
	}
	if mvErr := renameFn(tmp, dst); mvErr != nil {
		if rbErr := renameFn(oldPath, dst); rbErr != nil {
			if _, statErr := os.Stat(dst); statErr == nil {
				_ = os.Remove(oldPath)
			}
		}
		return fmt.Errorf("install sibling after rename-aside: %w", mvErr)
	}
	_ = os.Remove(oldPath)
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
