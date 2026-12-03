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
)

func TestFileTransferPrefsAndStreamingDownloadLimits(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("USERPROFILE", tmpDir)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	ResetFileTransferPrefsCache()
	t.Cleanup(ResetFileTransferPrefsCache)

	p := &Proxy{}

	// 1. Default limits: MaxPreviewMB=50, MaxDownloadMB=0 (unlimited)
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
	if prefs.MaxPreviewMB != 50 || prefs.MaxDownloadMB != 0 {
		t.Fatalf("unexpected default prefs: %+v", prefs)
	}

	// 2. Update limits via POST
	postBody := []byte(`{"maxPreviewMB":20,"maxDownloadMB":200}`)
	w2 := httptest.NewRecorder()
	p.HandleFileLimits(w2, httptest.NewRequest(http.MethodPost, "/gateway/file-limits", bytes.NewReader(postBody)))
	if w2.Code != http.StatusOK {
		t.Fatalf("POST /gateway/file-limits status = %d: %s", w2.Code, w2.Body.String())
	}
	if got := GetActiveFileTransferPrefs(); got.MaxPreviewMB != 20 || got.MaxDownloadMB != 200 {
		t.Fatalf("updated prefs = %+v, want 20 / 200", got)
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

	// 5. Verify localized 413 preview_limit_exceeded response honors lang=en / lang=tr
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
	if !strings.Contains(w413.Body.String(), "exceeds the current inline preview limit") {
		t.Fatalf("expected localized EN preview_limit_exceeded message, got %s", w413.Body.String())
	}

	// 6. Verify text preview (readFileContentFromResolvedPath) stays capped at 10MB even when MaxPreviewMB=50
	_, _ = p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxPreviewMB: intPtr(50)})
	bigTxtPath := filepath.Join(inboxDir, "big11mb.txt")
	if err := os.WriteFile(bigTxtPath, bytes.Repeat([]byte("a"), 11*1024*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileContentFromResolvedPath(bigTxtPath); err == nil || !strings.Contains(err.Error(), "10MB preview limit") {
		t.Fatalf("expected 10MB cap for text JSON preview even when MaxPreviewMB=50, got err=%v", err)
	}
}

func intPtr(v int) *int { return &v }
