package main

import (
	"bytes"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/securefile"
)

func TestSelectOpenFileCommand(t *testing.T) {
	mockLookPath := func(avail ...string) func(string) (string, error) {
		set := make(map[string]bool, len(avail))
		for _, a := range avail {
			set[a] = true
		}
		return func(bin string) (string, error) {
			if set[bin] {
				return "/usr/bin/" + bin, nil
			}
			return "", errors.New("not found")
		}
	}
	mockEnv := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}

	t.Run("darwin local desktop uses open", func(t *testing.T) {
		spec, err := selectOpenFileCommand("darwin", "/tmp/pair-qr.html", mockEnv(nil), mockLookPath("open"), nil)
		if err != nil || spec.name != "/usr/bin/open" || len(spec.args) != 1 || spec.args[0] != "/tmp/pair-qr.html" {
			t.Fatalf("unexpected darwin spec: err=%v spec=%+v", err, spec)
		}
	})

	t.Run("darwin remote SSH refuses to open local browser", func(t *testing.T) {
		if _, err := selectOpenFileCommand("darwin", "/tmp/pair-qr.html", mockEnv(map[string]string{"SSH_CONNECTION": "1.2.3.4 50000 5.6.7.8 22"}), mockLookPath("open"), nil); err == nil {
			t.Fatalf("expected SSH darwin session to fail cleanly")
		}
	})

	t.Run("windows uses rundll32 FileProtocolHandler", func(t *testing.T) {
		spec, err := selectOpenFileCommand("windows", `C:\Users\Test User\.multigravity\pair-qr.html`, mockEnv(nil), mockLookPath("rundll32.exe", "cmd.exe"), nil)
		if err != nil || spec.name != "/usr/bin/rundll32.exe" || len(spec.args) != 2 || spec.args[0] != "url.dll,FileProtocolHandler" {
			t.Fatalf("unexpected windows spec: err=%v spec=%+v", err, spec)
		}
	})

	t.Run("windows remote SSH refuses to open browser", func(t *testing.T) {
		if _, err := selectOpenFileCommand("windows", `C:\pair-qr.html`, mockEnv(map[string]string{"SSH_TTY": "pts/0"}), mockLookPath("rundll32.exe"), nil); err == nil {
			t.Fatalf("expected SSH windows session to fail cleanly")
		}
	})

	t.Run("linux desktop uses xdg-open then gio", func(t *testing.T) {
		spec, err := selectOpenFileCommand("linux", "/home/u/.multigravity/pair-qr.html", mockEnv(map[string]string{"DISPLAY": ":0"}), mockLookPath("xdg-open"), nil)
		if err != nil || spec.name != "/usr/bin/xdg-open" {
			t.Fatalf("unexpected linux xdg-open spec: err=%v spec=%+v", err, spec)
		}

		spec2, err2 := selectOpenFileCommand("linux", "/home/u/.multigravity/pair-qr.html", mockEnv(map[string]string{"WAYLAND_DISPLAY": "wayland-0"}), mockLookPath("gio"), nil)
		if err2 != nil || spec2.name != "/usr/bin/gio" || strings.Join(spec2.args, " ") != "open /home/u/.multigravity/pair-qr.html" {
			t.Fatalf("unexpected linux gio spec: err=%v spec=%+v", err2, spec2)
		}
	})

	t.Run("linux headless fails cleanly", func(t *testing.T) {
		if _, err := selectOpenFileCommand("linux", "/home/u/.multigravity/pair-qr.html", mockEnv(nil), mockLookPath("xdg-open", "gio"), nil); err == nil {
			t.Fatalf("expected headless linux session to fail")
		}
	})

	t.Run("wsl2 translates path and launches Windows browser", func(t *testing.T) {
		spec, err := selectOpenFileCommand(
			"linux",
			"/home/u/.multigravity/pair-qr.html",
			mockEnv(map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}),
			mockLookPath("rundll32.exe"),
			func(p string) (string, error) { return `\\wsl.localhost\Ubuntu` + strings.ReplaceAll(p, "/", `\`), nil },
		)
		if err != nil || spec.name != "/usr/bin/rundll32.exe" || len(spec.args) != 2 || !strings.HasPrefix(spec.args[1], `\\wsl.localhost\Ubuntu\`) {
			t.Fatalf("unexpected wsl2 spec: err=%v spec=%+v", err, spec)
		}
	})
}

func TestWritePrivateFile_AtomicAndRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sub", "pair-qr.html")

	if err := writePrivateFile(target, []byte("first")); err != nil {
		t.Fatalf("initial writePrivateFile failed: %v", err)
	}
	if err := writePrivateFile(target, []byte("second")); err != nil {
		t.Fatalf("overwrite writePrivateFile failed: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(got) != "second" {
		t.Fatalf("content = %q, want %q", string(got), "second")
	}
	securefile.AssertPrivateFile(t, target)

	// Refuse symlink overwrite.
	realFile := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(realFile, []byte("keep"), 0600); err != nil {
		t.Fatalf("WriteFile victim failed: %v", err)
	}
	linkPath := filepath.Join(dir, "evil-link.html")
	if err := os.Symlink(realFile, linkPath); err == nil {
		if err := writePrivateFile(linkPath, []byte("pwned")); err == nil {
			t.Fatalf("writePrivateFile must refuse to overwrite symlink target")
		}
		victimBytes, _ := os.ReadFile(realFile)
		if string(victimBytes) != "keep" {
			t.Fatalf("victim file was modified through symlink")
		}
	}
}

func TestIsInteractiveFileWithEnv(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}
	defer r.Close()
	defer w.Close()

	if isInteractiveFileWithEnv(w, "linux", func(string) string { return "" }) {
		t.Fatalf("pipe must not be detected as interactive TTY on linux")
	}
	if !isInteractiveFileWithEnv(w, "windows", func(k string) string {
		if k == "MSYSTEM" {
			return "MINGW64"
		}
		if k == "TERM" {
			return "xterm-256color"
		}
		return ""
	}) {
		t.Fatalf("Git Bash (MSYSTEM + xterm) pipe should be treated as interactive on windows")
	}
	if isInteractiveFileWithEnv(w, "windows", func(k string) string {
		if k == "MSYSTEM" {
			return "MINGW64"
		}
		if k == "TERM" {
			return "dumb"
		}
		return ""
	}) {
		t.Fatalf("TERM=dumb should not be treated as interactive even under MSYSTEM")
	}
}

func TestOutputPairingSessionWithOptions(t *testing.T) {
	const sampleURI = "agy://pair?code=deadbeef1234&host=r-e97c2daa.la1.jiuge.space&lan=192.168.50.9&platform=darwin&pk=abc123"
	expiresAt := time.Now().Add(5 * time.Minute)

	t.Run("open writes offline HTML card and suppresses ASCII block QR", func(t *testing.T) {
		dataDir := t.TempDir()
		var out, errOut bytes.Buffer
		var openedPath string
		outputPairingSessionWithOptions(&out, &errOut, pairingOutputOptions{
			Code:        "deadbeef1234",
			URI:         sampleURI,
			ExpiresAt:   expiresAt,
			OpenBrowser: true,
			DataDir:     dataDir,
			OpenFn: func(p string) error {
				openedPath = p
				return nil
			},
		})
		if errOut.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", errOut.String())
		}
		wantHTML := filepath.Join(dataDir, pairQRHTMLFilename)
		if openedPath != wantHTML {
			t.Fatalf("openedPath = %q, want %q", openedPath, wantHTML)
		}
		htmlBytes, err := os.ReadFile(wantHTML)
		if err != nil {
			t.Fatalf("ReadFile HTML failed: %v", err)
		}
		if !strings.Contains(string(htmlBytes), "<svg ") || !strings.Contains(string(htmlBytes), "deadbeef1234") {
			t.Fatalf("HTML pairing card missing expected SVG or code")
		}
		stdoutStr := out.String()
		if !strings.Contains(stdoutStr, sampleURI) || !strings.Contains(stdoutStr, "https://e97c2daa.multigravity.app") {
			t.Fatalf("stdout missing URI or dedicated portal URL: %q", stdoutStr)
		}
		for _, bad := range []string{"█", "▄", "▀", "\x1b["} {
			if strings.Contains(stdoutStr, bad) {
				t.Fatalf("stdout in -open mode must not contain terminal QR artifact %q: %q", bad, stdoutStr)
			}
		}
	})

	t.Run("open failure degrades cleanly to stderr warning while keeping HTML file and URI", func(t *testing.T) {
		dataDir := t.TempDir()
		var out, errOut bytes.Buffer
		outputPairingSessionWithOptions(&out, &errOut, pairingOutputOptions{
			Code:        "deadbeef1234",
			URI:         sampleURI,
			ExpiresAt:   expiresAt,
			OpenBrowser: true,
			DataDir:     dataDir,
			OpenFn: func(string) error {
				return errors.New("headless session")
			},
		})
		if !strings.Contains(errOut.String(), "headless session") {
			t.Fatalf("expected headless warning on stderr, got %q", errOut.String())
		}
		if !strings.Contains(out.String(), sampleURI) {
			t.Fatalf("expected URI fallback on stdout, got %q", out.String())
		}
	})

	t.Run("png writes valid 512x512 QR image to file or directory path", func(t *testing.T) {
		dir := t.TempDir()
		var out, errOut bytes.Buffer
		outputPairingSessionWithOptions(&out, &errOut, pairingOutputOptions{
			Code:    "deadbeef1234",
			URI:     sampleURI,
			PNGPath: dir, // directory path should auto-append pair-qr.png
		})
		if errOut.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", errOut.String())
		}
		wantPNG := filepath.Join(dir, pairQRPNGFilename)
		raw, err := os.ReadFile(wantPNG)
		if err != nil {
			t.Fatalf("expected PNG at %s: %v", wantPNG, err)
		}
		if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
			t.Fatalf("invalid PNG output: %v", err)
		}
		if !strings.Contains(out.String(), wantPNG) || !strings.Contains(out.String(), sampleURI) {
			t.Fatalf("expected saved PNG path and URI in stdout, got %q", out.String())
		}
	})

	t.Run("uri mode keeps stdout strictly single-line even with open png and copy", func(t *testing.T) {
		dataDir := t.TempDir()
		pngFile := filepath.Join(dataDir, "custom.png")
		var out, errOut bytes.Buffer
		var openedPath, copiedText string
		outputPairingSessionWithOptions(&out, &errOut, pairingOutputOptions{
			Code:        "deadbeef1234",
			URI:         sampleURI,
			ExpiresAt:   expiresAt,
			URIOnly:     true,
			OpenBrowser: true,
			PNGPath:     pngFile,
			CopyClip:    true,
			DataDir:     dataDir,
			OpenFn: func(p string) error {
				openedPath = p
				return nil
			},
			CopyFn: func(s string) error {
				copiedText = s
				return nil
			},
		})
		if out.String() != sampleURI+"\n" {
			t.Fatalf("stdout in -uri mode must be pure single line, got %q", out.String())
		}
		if openedPath == "" || copiedText != sampleURI {
			t.Fatalf("expected open and copy hooks to run: openedPath=%q copied=%q", openedPath, copiedText)
		}
		if _, err := os.Stat(pngFile); err != nil {
			t.Fatalf("expected custom PNG file to be created: %v", err)
		}
		if errOut.Len() == 0 {
			t.Fatalf("expected status confirmations on stderr in -uri mode")
		}
	})

	t.Run("turkish locale writes Turkish offline HTML card and Turkish CLI output", func(t *testing.T) {
		origLang := i18n.GetLang()
		t.Cleanup(func() { i18n.SetLang(origLang) })
		i18n.SetLang(i18n.LangTr)

		dataDir := t.TempDir()
		var out, errOut bytes.Buffer
		outputPairingSessionWithOptions(&out, &errOut, pairingOutputOptions{
			Code:        "deadbeef1234",
			URI:         sampleURI,
			ExpiresAt:   expiresAt,
			OpenBrowser: true,
			DataDir:     dataDir,
			OpenFn:      func(string) error { return nil },
		})
		if errOut.Len() != 0 {
			t.Fatalf("expected empty stderr, got %q", errOut.String())
		}
		htmlBytes, err := os.ReadFile(filepath.Join(dataDir, pairQRHTMLFilename))
		if err != nil {
			t.Fatalf("ReadFile HTML failed: %v", err)
		}
		if !strings.Contains(string(htmlBytes), `lang="tr"`) || !strings.Contains(string(htmlBytes), "Multigravity ile Eşleştir") {
			t.Fatalf("expected Turkish pairing HTML card, got %q", string(htmlBytes)[:min(200, len(htmlBytes))])
		}
		if !strings.Contains(out.String(), "Net eşleştirme QR kodu tarayıcıda açıldı") || !strings.Contains(out.String(), "Eşleştirme Kodu:") {
			t.Fatalf("expected Turkish CLI output, got %q", out.String())
		}
	})

	for _, tc := range []struct {
		name        string
		lang        string
		wantHTML    string
		wantHeading string
		wantOpened  string
		wantCode    string
	}{
		{
			name:        "french locale writes French offline HTML card and French CLI output",
			lang:        i18n.LangFr,
			wantHTML:    `lang="fr"`,
			wantHeading: "Scanner pour appairer Multigravity",
			wantOpened:  "QR code d'appairage ouvert dans le navigateur",
			wantCode:    "Code d'appairage :",
		},
		{
			name:        "indonesian locale writes Indonesian offline HTML card and Indonesian CLI output",
			lang:        i18n.LangId,
			wantHTML:    `lang="id"`,
			wantHeading: "Pindai untuk Memasang Multigravity",
			wantOpened:  "Kode QR pemasangan dibuka di browser",
			wantCode:    "Kode Pemasangan:",
		},
		{
			name:        "thai locale writes Thai offline HTML card and Thai CLI output",
			lang:        i18n.LangTh,
			wantHTML:    `lang="th"`,
			wantHeading: "สแกนเพื่อจับคู่ Multigravity",
			wantOpened:  "เปิดคิวอาร์โค้ดจับคู่ในเบราว์เซอร์แล้ว",
			wantCode:    "รหัสจับคู่:",
		},
		{
			name:        "italian locale writes Italian offline HTML card and Italian CLI output",
			lang:        i18n.LangIt,
			wantHTML:    `lang="it"`,
			wantHeading: "Scansiona per associare Multigravity",
			wantOpened:  "Codice QR di associazione aperto nel browser",
			wantCode:    "Codice di associazione:",
		},
		{
			name:        "polish locale writes Polish offline HTML card and Polish CLI output",
			lang:        i18n.LangPl,
			wantHTML:    `lang="pl"`,
			wantHeading: "Zeskanuj, aby sparować Multigravity",
			wantOpened:  "Otwarto wyraźny kod QR parowania w przeglądarce",
			wantCode:    "Kod parowania:",
		},
		{
			name:        "arabic locale writes Arabic RTL offline HTML card and Arabic CLI output",
			lang:        i18n.LangAr,
			wantHTML:    `lang="ar" dir="rtl"`,
			wantHeading: "امسح لإقران Multigravity",
			wantOpened:  "تم فتح رمز QR عالي الدقة للإقران في المتصفح",
			wantCode:    "رمز الإقران:",
		},
		{
			name:        "ukrainian locale writes Ukrainian offline HTML card and Ukrainian CLI output",
			lang:        i18n.LangUk,
			wantHTML:    `lang="uk"`,
			wantHeading: "Відскануйте для сполучення з Multigravity",
			wantOpened:  "Чіткий QR-код сполучення відкрито в браузері",
			wantCode:    "Код сполучення:",
		},
		{
			name:        "hebrew locale writes Hebrew RTL offline HTML card and Hebrew CLI output",
			lang:        i18n.LangHe,
			wantHTML:    `lang="he" dir="rtl"`,
			wantHeading: "סרוק לצימוד Multigravity",
			wantOpened:  "קוד ה-QR החד לצימוד נפתח בדפדפן",
			wantCode:    "קוד צימוד:",
		},
		{
			name:        "malay locale writes Malay offline HTML card and Malay CLI output",
			lang:        i18n.LangMs,
			wantHTML:    `lang="ms"`,
			wantHeading: "Imbas untuk Padankan Multigravity",
			wantOpened:  "Kod QR pemadanan jelas dibuka dalam pelayar",
			wantCode:    "Kod Pemadanan:",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			origLang := i18n.GetLang()
			t.Cleanup(func() { i18n.SetLang(origLang) })
			i18n.SetLang(tc.lang)

			dataDir := t.TempDir()
			var out, errOut bytes.Buffer
			outputPairingSessionWithOptions(&out, &errOut, pairingOutputOptions{
				Code:        "deadbeef1234",
				URI:         sampleURI,
				ExpiresAt:   expiresAt,
				OpenBrowser: true,
				DataDir:     dataDir,
				OpenFn:      func(string) error { return nil },
			})
			if errOut.Len() != 0 {
				t.Fatalf("expected empty stderr, got %q", errOut.String())
			}
			htmlBytes, err := os.ReadFile(filepath.Join(dataDir, pairQRHTMLFilename))
			if err != nil {
				t.Fatalf("ReadFile HTML failed: %v", err)
			}
			if !strings.Contains(string(htmlBytes), tc.wantHTML) || !strings.Contains(string(htmlBytes), tc.wantHeading) {
				t.Fatalf("expected %s pairing HTML card, got %q", tc.lang, string(htmlBytes)[:min(200, len(htmlBytes))])
			}
			if !strings.Contains(out.String(), tc.wantOpened) || !strings.Contains(out.String(), tc.wantCode) {
				t.Fatalf("expected %s CLI output, got %q", tc.lang, out.String())
			}
		})
	}
}
