package updater

import (
	"archive/zip"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWave8_EnforceHTTPSRedirectSanitizesSecretsInError(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "http://user:supersecret@mirror.example.com/release.tar.gz?jwt=eyJsecretToken&sig=abc123#frag", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	rErr := enforceHTTPSRedirect(req, nil)
	if rErr == nil {
		t.Fatal("expected non-HTTPS redirect error")
	}
	msg := rErr.Error()
	for _, secret := range []string{"supersecret", "eyJsecretToken", "sig=abc123", "#frag"} {
		if strings.Contains(msg, secret) {
			t.Fatalf("redirect error leaked sensitive URL component %q: %s", secret, msg)
		}
	}
	if !strings.Contains(msg, "http://mirror.example.com/release.tar.gz") {
		t.Fatalf("expected sanitized host+path in error, got: %s", msg)
	}
}

func TestWave8_ExtractBinaryFromZipSkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "symlink-and-bin.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("Create zip: %v", err)
	}
	zw := zip.NewWriter(f)

	// 1. Malicious symlink entry named "mgy" placed first in archive.
	symHdr := &zip.FileHeader{Name: "mgy", Method: zip.Deflate}
	symHdr.SetMode(os.ModeSymlink | 0o777)
	sw, err := zw.CreateHeader(symHdr)
	if err != nil {
		t.Fatalf("CreateHeader symlink: %v", err)
	}
	if _, err := sw.Write([]byte("/etc/passwd")); err != nil {
		t.Fatalf("write symlink target: %v", err)
	}

	// 2. Real regular file entry placed after symlink.
	binHdr := &zip.FileHeader{Name: "bin/mgy", Method: zip.Deflate}
	binHdr.SetMode(0o755)
	bw, err := zw.CreateHeader(binHdr)
	if err != nil {
		t.Fatalf("CreateHeader regular: %v", err)
	}
	wantPayload := "REAL_BINARY_PAYLOAD"
	if _, err := bw.Write([]byte(wantPayload)); err != nil {
		t.Fatalf("write binary payload: %v", err)
	}

	if err := zw.Close(); err != nil {
		t.Fatalf("zw.Close: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("f.Close: %v", err)
	}

	dest := filepath.Join(dir, "mgy-out")
	if err := extractBinaryFromZipForLang(zipPath, dest, "linux", "en"); err != nil {
		t.Fatalf("extractBinaryFromZipForLang: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != wantPayload {
		t.Fatalf("extracted payload = %q, want %q (symlink entry must be skipped)", string(got), wantPayload)
	}

	// Also verify symlink-only archive is rejected.
	onlySymZip := filepath.Join(dir, "symlink-only.zip")
	f2, err := os.Create(onlySymZip)
	if err != nil {
		t.Fatalf("Create zip2: %v", err)
	}
	zw2 := zip.NewWriter(f2)
	sh2 := &zip.FileHeader{Name: "mgy.exe", Method: zip.Deflate}
	sh2.SetMode(os.ModeSymlink | 0o777)
	w2, err := zw2.CreateHeader(sh2)
	if err != nil {
		t.Fatalf("CreateHeader symlink2: %v", err)
	}
	_, _ = w2.Write([]byte("C:\\Windows\\System32\\cmd.exe"))
	_ = zw2.Close()
	_ = f2.Close()

	if err := extractBinaryFromZipForLang(onlySymZip, filepath.Join(dir, "mgy-out.exe"), "windows", "en"); err == nil {
		t.Fatal("expected symlink-only zip archive to fail extraction")
	}
}
