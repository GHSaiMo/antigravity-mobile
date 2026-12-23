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
		if p, ok := has("explorer.exe"); ok {
			return openCmdSpec{name: p, args: []string{targetPath}}, nil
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
			i18n.CLIPrint(errOut, i18n.CatKV("gateway.pair_open.invalid_png_output_path_p1", "p1", err))
		} else if pngBytes, err := auth.EncodePairingQRCodePNG(opts.URI, auth.DefaultPairingQRPNGSize); err != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("gateway.pair_open.failed_to_generate_png_qr_code_p1", "p1", err))
		} else if err := writePrivateFile(resolvedPNG, pngBytes); err != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("gateway.pair_open.failed_to_write_png_qr_code_p1_p2", "p1", resolvedPNG, "p2", err))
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
			i18n.CLIPrint(errOut, i18n.CatKV("gateway.pair_open.failed_to_render_local_pairing_card", "p1", err))
		} else if err := writePrivateFile(htmlPath, []byte(htmlDoc)); err != nil {
			i18n.CLIPrint(errOut, i18n.CatKV("gateway.pair_open.failed_to_write_local_pairing_card_p", "p1", htmlPath, "p2", err))
		} else {
			savedHTMLPath = htmlPath
			openFn := opts.OpenFn
			if openFn == nil {
				openFn = openLocalFileInBrowser
			}
			if err := openFn(htmlPath); err != nil {
				i18n.CLIPrint(errOut, i18n.CatKV("gateway.pair_open.could_not_open_browser_automatically", "p1", err, "p2", htmlPath))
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
			i18n.CLIPrint(statusWriter, i18n.CatKV("gateway.pair_open.opened_crisp_pairing_qr_code_in_brow", "p1", savedHTMLPath))
		}
		if savedPNGPath != "" {
			i18n.CLIPrint(statusWriter, i18n.CatKV("gateway.pair_open.crisp_pairing_qr_png_saved_p1", "p1", savedPNGPath))
		}

	case opts.OpenBrowser || strings.TrimSpace(opts.PNGPath) != "":
		fmt.Fprintln(out)
		if openedBrowser && savedHTMLPath != "" {
			i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.opened_crisp_pairing_qr_code_in_brow_883c7f", "p1", savedHTMLPath))
		} else if savedHTMLPath != "" {
			i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.local_crisp_pairing_card_generated_v", "p1", savedHTMLPath))
		}
		if savedPNGPath != "" {
			i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.crisp_pairing_qr_png_saved_p1", "p1", savedPNGPath))
		}
		if strings.TrimSpace(opts.Code) != "" {
			i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.pairing_code_p1", "p1", opts.Code))
		}
		if portalURL != "" {
			i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.dedicated_web_url_p1_pc_mobile_brows", "p1", portalURL))
		}
		i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.pairing_uri_p1", "p1", opts.URI))

	case out == os.Stdout && opts.IsTTY:
		auth.PrintRawPairingQRCode(opts.Code, opts.URI)

	case out == os.Stdout && !opts.IsTTY:
		fmt.Fprintln(out)
		fmt.Fprint(out, i18n.Cat("gateway.pair_open.multigravity_pairing_session_ready_v"))
		if strings.TrimSpace(opts.Code) != "" {
			i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.pairing_code_p1", "p1", opts.Code))
		}
		if portalURL != "" {
			i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.dedicated_web_url_p1", "p1", portalURL))
		}
		i18n.CLIPrint(out, i18n.CatKV("gateway.pair_open.pairing_uri_p1_b8dbbc", "p1", opts.URI))
		fmt.Fprint(out, i18n.Cat("gateway.pair_open.non_interactive_terminal_detected_om"))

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
		i18n.CLIPrint(errOut, i18n.CatKV("gateway.pair_open.could_not_copy_to_clipboard_p1_pleas", "p1", err))
		return
	}
	fmt.Fprint(statusWriter, i18n.Cat("gateway.pair_open.pairing_uri_copied_to_clipboard_vali"))
}
