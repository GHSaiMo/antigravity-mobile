package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/e2ee"
)

func TestFileTransferPrefsAndStreamingDownloadLimits(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	ResetFileTransferPrefsCache()
	t.Cleanup(ResetFileTransferPrefsCache)

	p := &Proxy{}

	// 1. Default limits: MaxPreviewMB=20, MaxDownloadMB=0 (unlimited on LAN), MaxUploadMB=200 (Relay hard-capped at 64 MiB)
	getRec := httptest.NewRequest(http.MethodGet, "/gateway/file-limits", nil)
	w1 := httptest.NewRecorder()
	p.HandleFileLimits(w1, getRec)
	if w1.Code != http.StatusOK {
		t.Fatalf("GET /gateway/file-limits status = %d", w1.Code)
	}
	var prefs FileTransferPrefs
	if err := json.Unmarshal(w1.Body.Bytes(), &prefs); err != nil {
		t.Fatal(err)
	}
	if prefs.MaxPreviewMB != 20 || prefs.MaxDownloadMB != 0 || prefs.MaxUploadMB != 200 {
		t.Fatalf("unexpected default prefs: %+v", prefs)
	}

	// 2. Update limits via POST and verify preview clamps <= download when download > 0, while maxUploadMB persists independently
	postBody := []byte(`{"maxPreviewMB":100,"maxDownloadMB":32,"maxUploadMB":500}`)
	w2 := httptest.NewRecorder()
	p.HandleFileLimits(w2, httptest.NewRequest(http.MethodPost, "/gateway/file-limits", bytes.NewReader(postBody)))
	if w2.Code != http.StatusOK {
		t.Fatalf("POST /gateway/file-limits status = %d: %s", w2.Code, w2.Body.String())
	}
	if got := GetActiveFileTransferPrefs(); got.MaxPreviewMB != 32 || got.MaxDownloadMB != 32 || got.MaxUploadMB != 500 {
		t.Fatalf("clamped prefs = %+v, want 32 / 32 / 500", got)
	}

	postBody2 := []byte(`{"maxPreviewMB":20,"maxDownloadMB":200}`)
	w2b := httptest.NewRecorder()
	p.HandleFileLimits(w2b, httptest.NewRequest(http.MethodPost, "/gateway/file-limits", bytes.NewReader(postBody2)))
	if w2b.Code != http.StatusOK {
		t.Fatalf("POST /gateway/file-limits status = %d: %s", w2b.Code, w2b.Body.String())
	}
	if got := GetActiveFileTransferPrefs(); got.MaxPreviewMB != 20 || got.MaxDownloadMB != 200 || got.MaxUploadMB != 500 {
		t.Fatalf("updated prefs = %+v, want 20 / 200 / 500", got)
	}

	// Verify upload limit normalization (clamps <10 to 10, >4096 to 4096, <=0 to default 200)
	if got, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxUploadMB: intPtr(3)}); err != nil || got.MaxUploadMB != 10 {
		t.Fatalf("low upload clamp = (%+v, %v), want 10", got, err)
	}
	if got, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxUploadMB: intPtr(9999)}); err != nil || got.MaxUploadMB != 4096 {
		t.Fatalf("high upload clamp = (%+v, %v), want 4096", got, err)
	}
	if got, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxUploadMB: intPtr(200)}); err != nil || got.MaxUploadMB != 200 {
		t.Fatalf("reset upload = (%+v, %v), want 200", got, err)
	}

	// 3. Verify patchDesktopFileLimits replaces all 5 real Antigravity 2.37.0 signatures cleanly
	// (including renamed minified vars f5a and var pa=WE(ag(a)))
	real237Snippets := strings.Join([]string{
		`let g,h=f5a.test(a.path.split("#")[0].split("?")[0]),k=h?209715200:20971520;try{g=u5a(await v5a(b.stat(a.toString(),{...c,maxContentBytes:h?0:20971520})))}catch(e){}`,
		"if(g&&g.size>k)return{type:\"error\",error:`File exceeds the ${k/1048576}MB display limit (${Math.ceil(g.size/1048576)}MB), so it can't be opened or downloaded here.`};",
		`if(m+n.byteLength>209715200)throw Error("File exceeds the 200MB display limit, so it can't be opened or downloaded here.");`,
		"a.type===\"error\"&&a.error&&F.createElement(\"p\",{className:\" text-secondary-foreground mt-4 max-w-full px-16\"},\na.error)",
		`if(r?.type==="exists"&&r.data.kind==="binary"&&a){var pa=WE(ag(a));}`,
	}, "\n")
	patched := string(patchDesktopFileLimits([]byte(real237Snippets)))
	for _, want := range []string{
		"_mgyStatMax=Math.min(k,20971520)",
		"window.__mgyPreviewLimitBytes",
		"window.__mgyPreviewBlockedMsg",
		"_mgySrbCap=window.__mgyPreviewLimitBytes",
		"window.__mgyRenderDirectDownloadBtn(F,a.mgyDownloadUri,a.mgyConvId,a.mgyFileSize)",
		`window.__mgyTriggerDirectDownload(a,(typeof n!=="undefined"&&n!=null?n:(typeof p!=="undefined"?p:void 0)),r?.version?.size)`,
		"var pa=WE(ag(a))",
	} {
		if !strings.Contains(patched, want) {
			t.Fatalf("expected %q in patched 2.37.0 bundle, got:\n%s", want, patched)
		}
	}

	// 4. Verify HandleFileRaw ?download=1 forces attachment disposition & X-File-Size
	inboxDir := filepath.Join(tmpDir, "inbox")
	t.Setenv("MGY_INBOX_DIR", inboxDir)
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	samplePath := filepath.Join(inboxDir, "demo.mp4")
	if err := os.WriteFile(samplePath, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	wDl := httptest.NewRecorder()
	reqDl := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+samplePath+"&download=1", nil)
	p.HandleFileRaw(wDl, reqDl)
	if wDl.Code != http.StatusOK {
		t.Fatalf("HandleFileRaw status = %d: %s", wDl.Code, wDl.Body.String())
	}
	if !strings.HasPrefix(wDl.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("expected attachment Content-Disposition, got %q", wDl.Header().Get("Content-Disposition"))
	}
	if wDl.Header().Get("X-File-Size") != "10" {
		t.Fatalf("expected X-File-Size=10, got %q", wDl.Header().Get("X-File-Size"))
	}

	// 5. Verify localized 413 preview_limit_exceeded response honors lang=en
	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxPreviewMB: intPtr(5), MaxDownloadMB: intPtr(0)})
	bigPath := filepath.Join(inboxDir, "big6mb.bin")
	if err := os.WriteFile(bigPath, make([]byte, 6*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	w413 := httptest.NewRecorder()
	req413 := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+bigPath+"&inline_guard=1&lang=en", nil)
	p.HandleFileRaw(w413, req413)
	if w413.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for >5MB inline_guard, got %d: %s", w413.Code, w413.Body.String())
	}
	if w413.Header().Get("X-Mgy-Error") != "preview_limit_exceeded" {
		t.Fatalf("expected X-Mgy-Error=preview_limit_exceeded, got %q", w413.Header().Get("X-Mgy-Error"))
	}
	if !strings.Contains(w413.Body.String(), "exceeds the current inline preview limit") {
		t.Fatalf("expected localized EN preview_limit_exceeded message, got %s", w413.Body.String())
	}

	// 6. Verify text preview (readFileContentFromResolvedPath) stays capped at 10MB even when MaxPreviewMB=50
	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxPreviewMB: intPtr(50), MaxDownloadMB: intPtr(0)})
	bigTxtPath := filepath.Join(inboxDir, "big11mb.txt")
	if err := os.WriteFile(bigTxtPath, bytes.Repeat([]byte("a"), 11*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileContentFromResolvedPath(bigTxtPath); err == nil || !strings.Contains(err.Error(), "10MB preview limit") {
		t.Fatalf("expected 10MB cap for text JSON preview even when MaxPreviewMB=50, got err=%v", err)
	}

	// 7. Verify dual-channel contract: LAN honors user limit (>64 MiB allowed when configured),
	//    while Relay always enforces 64 MiB hard ceiling (even with Range headers) and honors tighter user caps (<64 MiB).
	hugePath := filepath.Join(inboxDir, "huge70mb.mp4")
	hf, err := os.Create(hugePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := hf.Truncate(70 << 20); err != nil {
		_ = hf.Close()
		t.Fatal(err)
	}
	_ = hf.Close()

	// 7a. LAN with MaxDownloadMB=200 allows a 70 MiB Range request (not capped by relay 64 MiB)
	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxPreviewMB: intPtr(20), MaxDownloadMB: intPtr(200)})
	wLan := httptest.NewRecorder()
	reqLan := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+hugePath+"&download=1", nil)
	reqLan.Header.Set("Range", "bytes=0-15")
	p.HandleFileRaw(wLan, reqLan)
	if wLan.Code != http.StatusPartialContent {
		t.Fatalf("LAN 70MiB Range with MaxDownloadMB=200: got %d (%s), want 206", wLan.Code, wLan.Body.String())
	}

	// 7b. Relay with MaxDownloadMB=200 rejects 70 MiB file even with small Range header
	wRelay := httptest.NewRecorder()
	reqRelay := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+hugePath+"&download=1&lang=en", nil)
	reqRelay = reqRelay.WithContext(e2ee.WithRelayTransport(reqRelay.Context()))
	reqRelay.Header.Set("Range", "bytes=0-15")
	p.HandleFileRaw(wRelay, reqRelay)
	if wRelay.Code != http.StatusRequestEntityTooLarge || wRelay.Header().Get("X-Mgy-Error") != "relay_response_too_large" {
		t.Fatalf("Relay 70MiB Range: got %d / %q (%s), want 413 relay_response_too_large",
			wRelay.Code, wRelay.Header().Get("X-Mgy-Error"), wRelay.Body.String())
	}

	// 7c. Relay with stricter user MaxDownloadMB=20 rejects a 25 MiB file with download_limit_exceeded
	medPath := filepath.Join(inboxDir, "med25mb.bin")
	mf, err := os.Create(medPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := mf.Truncate(25 << 20); err != nil {
		_ = mf.Close()
		t.Fatal(err)
	}
	_ = mf.Close()

	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxDownloadMB: intPtr(20)})
	wRelayStrict := httptest.NewRecorder()
	reqRelayStrict := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+medPath+"&download=1&lang=en", nil)
	reqRelayStrict = reqRelayStrict.WithContext(e2ee.WithRelayTransport(reqRelayStrict.Context()))
	p.HandleFileRaw(wRelayStrict, reqRelayStrict)
	if wRelayStrict.Code != http.StatusRequestEntityTooLarge || wRelayStrict.Header().Get("X-Mgy-Error") != "download_limit_exceeded" {
		t.Fatalf("Relay 25MiB with MaxDownloadMB=20: got %d / %q (%s), want 413 download_limit_exceeded",
			wRelayStrict.Code, wRelayStrict.Header().Get("X-Mgy-Error"), wRelayStrict.Body.String())
	}

	// 7d. LAN with MaxDownloadMB=20 also rejects 25 MiB file with download_limit_exceeded
	wLanStrict := httptest.NewRecorder()
	reqLanStrict := httptest.NewRequest(http.MethodGet, "/api/v1/files/raw?uri="+medPath+"&download=1&lang=zh-Hans", nil)
	p.HandleFileRaw(wLanStrict, reqLanStrict)
	if wLanStrict.Code != http.StatusRequestEntityTooLarge || wLanStrict.Header().Get("X-Mgy-Error") != "download_limit_exceeded" {
		t.Fatalf("LAN 25MiB with MaxDownloadMB=20: got %d / %q (%s), want 413 download_limit_exceeded",
			wLanStrict.Code, wLanStrict.Header().Get("X-Mgy-Error"), wLanStrict.Body.String())
	}
}

func intPtr(v int) *int { return &v }
