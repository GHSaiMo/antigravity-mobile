package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
)

func TestHandleLifecycleHooks_ReadStrongRedactionAndSafeToggle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MULTIGRAVITY_DATA_DIR", filepath.Join(home, ".multigravity"))
	globalHooks := filepath.Join(home, ".gemini", "config", "hooks.json")
	t.Setenv("MGY_HOOKS_CONFIG_PATH", globalHooks)
	if err := os.MkdirAll(filepath.Dir(globalHooks), 0o700); err != nil {
		t.Fatal(err)
	}

	globalDoc := `{
  "mgy-post-compact-rehydrate": {
    "enabled": true,
    "PreInvocation": [
      {"type": "command", "command": "\"/usr/local/bin/mgy\" rehydrate-hook", "timeout": 10}
    ]
  },
  "audit-cmd": {
    "customMeta": "keep-me",
    "PreToolUse": [
      {
        "matcher": "run_command",
        "hooks": [
          {"type": "command", "command": "./audit.sh --token cliSecretVal123 --api-key spacedKey999 -H 'Basic dXNlcjpwYXNzMTIz' https://alice:urlPass456@hooks.example.com/cb", "timeout": 15}
        ]
      }
    ]
  }
}`
	if err := os.WriteFile(globalHooks, []byte(globalDoc), 0o600); err != nil {
		t.Fatal(err)
	}

	// Restrict ALLOWED_WORKSPACE_ROOTS strictly to wsDir: global ~/.gemini/config/hooks.json
	// MUST still load via openRegularNoFollowWithValidator (matching Windows #86 follow-up).
	wsDir := filepath.Join(home, "proj")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", wsDir)
	wsHooksDir := filepath.Join(wsDir, ".agents")
	if err := os.MkdirAll(wsHooksDir, 0o700); err != nil {
		t.Fatal(err)
	}
	wsHooks := filepath.Join(wsHooksDir, "hooks.json")
	wsDoc := `{
  "repo-lint": {
    "enabled": false,
    "PostToolUse": [
      {
        "matcher": "edit_file|write_file",
        "hooks": [{"command": "npm run lint && echo ok 2>&1 >/dev/null -- api_key=supersecret999999 Bearer bearerSecret888"}]
      }
    ],
    "Stop": [
      {"command": "./check-clean.sh --password \"quoted Pass 777\""}
    ]
  }
}`
	if err := os.WriteFile(wsHooks, []byte(wsDoc), 0o600); err != nil {
		t.Fatal(err)
	}

	p := NewProxy(inspector.NewInspector(time.Second))

	// 1. GET /gateway/hooks lists global + workspace hooks and masks all credential formats.
	getURL := "/gateway/hooks?workspacePath=" + url.QueryEscape(wsDir)
	rec := httptest.NewRecorder()
	p.HandleLifecycleHooks(rec, httptest.NewRequest(http.MethodGet, getURL, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/hooks failed: %d %s", rec.Code, rec.Body.String())
	}
	rawBody := rec.Body.String()
	for _, leaked := range []string{
		"cliSecretVal123",
		"spacedKey999",
		"dXNlcjpwYXNzMTIz",
		"urlPass456",
		"supersecret999999",
		"bearerSecret888",
		"quoted Pass 777",
	} {
		if strings.Contains(rawBody, leaked) {
			t.Fatalf("secret %q leaked in GET /gateway/hooks response:\n%s", leaked, rawBody)
		}
	}

	var listResp HooksListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Warnings) != 0 {
		t.Fatalf("unexpected warnings on valid files: %+v", listResp.Warnings)
	}
	if len(listResp.Hooks) != 3 {
		t.Fatalf("expected 3 hooks (2 global + 1 workspace), got %d: %+v", len(listResp.Hooks), listResp.Hooks)
	}

	// 2. Toggle existing workspace hook preserves original command string verbatim on disk.
	toggleBody, _ := json.Marshal(map[string]any{
		"scope":         "workspace",
		"workspacePath": wsDir,
		"sourceDir":     ".agents",
		"name":          "repo-lint",
		"enabled":       true,
	})
	rec2 := httptest.NewRecorder()
	p.HandleLifecycleHooks(rec2, httptest.NewRequest(http.MethodPost, "/gateway/hooks/toggle", bytes.NewReader(toggleBody)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST toggle failed: %d %s", rec2.Code, rec2.Body.String())
	}
	diskAfter, _ := os.ReadFile(wsHooks)
	if !strings.Contains(string(diskAfter), "supersecret999999") {
		t.Fatalf("toggle must preserve original unredacted command on disk: %s", string(diskAfter))
	}
	if !strings.Contains(string(diskAfter), "npm run lint && echo ok 2>&1 >/dev/null") {
		t.Fatalf("toggle must preserve shell operators without HTML escaping: %s", string(diskAfter))
	}
	if strings.Contains(string(diskAfter), `\u0026`) || strings.Contains(string(diskAfter), `\u003e`) || strings.Contains(string(diskAfter), `\u003c`) {
		t.Fatalf("toggle must not HTML-escape shell operators: %s", string(diskAfter))
	}
	if !strings.Contains(string(diskAfter), `"enabled": true`) {
		t.Fatalf("expected enabled:true persisted: %s", string(diskAfter))
	}

	// 3. Toggling global hook preserves unknown JSON fields; toggling managed rehydrate hook syncs pref.
	toggleGlobal, _ := json.Marshal(map[string]any{
		"scope":   "global",
		"name":    "audit-cmd",
		"enabled": false,
	})
	rec3 := httptest.NewRecorder()
	p.HandleLifecycleHooks(rec3, httptest.NewRequest(http.MethodPost, "/gateway/hooks/toggle", bytes.NewReader(toggleGlobal)))
	if rec3.Code != http.StatusOK {
		t.Fatalf("POST global toggle failed: %d %s", rec3.Code, rec3.Body.String())
	}
	globalDisk, _ := os.ReadFile(globalHooks)
	if !strings.Contains(string(globalDisk), `"customMeta": "keep-me"`) {
		t.Fatalf("unknown field lost on global toggle: %s", string(globalDisk))
	}

	toggleManagedOff, _ := json.Marshal(map[string]any{
		"scope":   "global",
		"name":    rehydrateHookKey,
		"enabled": false,
	})
	recManagedOff := httptest.NewRecorder()
	p.HandleLifecycleHooks(recManagedOff, httptest.NewRequest(http.MethodPost, "/gateway/hooks/toggle", bytes.NewReader(toggleManagedOff)))
	if recManagedOff.Code != http.StatusOK {
		t.Fatalf("POST managed toggle off failed: %d %s", recManagedOff.Code, recManagedOff.Body.String())
	}
	if p.AIAssistPrefs().PostCompactRehydrateEnabled {
		t.Fatalf("expected PostCompactRehydrateEnabled=false after toggling managed hook off")
	}
	if IsPostCompactRehydrateHookInstalled() {
		t.Fatalf("expected IsPostCompactRehydrateHookInstalled=false after toggling managed hook off")
	}

	toggleManagedOn, _ := json.Marshal(map[string]any{
		"scope":   "global",
		"name":    rehydrateHookKey,
		"enabled": true,
	})
	recManagedOn := httptest.NewRecorder()
	p.HandleLifecycleHooks(recManagedOn, httptest.NewRequest(http.MethodPost, "/gateway/hooks/toggle", bytes.NewReader(toggleManagedOn)))
	if recManagedOn.Code != http.StatusOK {
		t.Fatalf("POST managed toggle on failed: %d %s", recManagedOn.Code, recManagedOn.Body.String())
	}
	if !p.AIAssistPrefs().PostCompactRehydrateEnabled {
		t.Fatalf("expected PostCompactRehydrateEnabled=true after toggling managed hook on")
	}
	if !IsPostCompactRehydrateHookInstalled() {
		t.Fatalf("expected IsPostCompactRehydrateHookInstalled=true after toggling managed hook on")
	}

	// 4. Invalid toggle payloads are rejected with appropriate HTTP status codes.
	for _, tc := range []struct {
		name string
		body map[string]any
		want int
	}{
		{"missing hook", map[string]any{"scope": "global", "name": "does-not-exist", "enabled": true}, http.StatusNotFound},
		{"traversal sourceDir", map[string]any{"scope": "workspace", "workspacePath": wsDir, "sourceDir": "../escape", "name": "repo-lint", "enabled": false}, http.StatusBadRequest},
		{"outside allowed roots", map[string]any{"scope": "workspace", "workspacePath": filepath.Join(home, "outside"), "sourceDir": ".agents", "name": "repo-lint", "enabled": false}, http.StatusForbidden},
	} {
		b, _ := json.Marshal(tc.body)
		r := httptest.NewRecorder()
		p.HandleLifecycleHooks(r, httptest.NewRequest(http.MethodPost, "/gateway/hooks/toggle", bytes.NewReader(b)))
		if r.Code != tc.want {
			t.Fatalf("%s: got status %d want %d (%s)", tc.name, r.Code, tc.want, r.Body.String())
		}
	}
}

func TestHandleLifecycleHooks_WarningsAndAncestorSymlinkRejection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	globalHooks := filepath.Join(home, ".gemini", "config", "hooks.json")
	t.Setenv("MGY_HOOKS_CONFIG_PATH", globalHooks)
	if err := os.MkdirAll(filepath.Dir(globalHooks), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(globalHooks, []byte(`{"ok-hook":{"enabled":true,"Stop":[{"command":"echo hi"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	wsDir := filepath.Join(home, "proj")
	t.Setenv("ALLOWED_WORKSPACE_ROOTS", wsDir)
	// .agents -> invalid JSON
	if err := os.MkdirAll(filepath.Join(wsDir, ".agents"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, ".agents", "hooks.json"), []byte(`{broken`), 0o600); err != nil {
		t.Fatal(err)
	}
	// .agent -> oversized (> 512 KiB)
	if err := os.MkdirAll(filepath.Join(wsDir, ".agent"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, ".agent", "hooks.json"), bytes.Repeat([]byte(" "), hooksViewerMaxFileBytes+32), 0o600); err != nil {
		t.Fatal(err)
	}
	// _agents -> symlinked ancestor directory pointing outside workspace
	outsideDir := filepath.Join(home, "outside-agents")
	if err := os.MkdirAll(outsideDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "hooks.json"), []byte(`{"evil":{"enabled":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	symlinkCreated := os.Symlink(outsideDir, filepath.Join(wsDir, "_agents")) == nil

	resp := collectLifecycleHooks(wsDir)
	if len(resp.Hooks) != 1 || resp.Hooks[0].Name != "ok-hook" {
		t.Fatalf("valid global hook should still be returned alongside warnings, got: %+v", resp.Hooks)
	}
	codes := map[string]bool{}
	for _, w := range resp.Warnings {
		codes[w.Code] = true
	}
	if !codes["invalid_json"] {
		t.Fatalf("expected invalid_json warning, got: %+v", resp.Warnings)
	}
	if !codes["too_large"] {
		t.Fatalf("expected too_large warning, got: %+v", resp.Warnings)
	}
	if symlinkCreated {
		if !codes["symlink_rejected"] {
			t.Fatalf("expected symlink_rejected warning for symlinked ancestor dir, got: %+v", resp.Warnings)
		}
		if err := toggleExistingHookEnabled(wsDir, filepath.Join(wsDir, "_agents", "hooks.json"), "evil", false); err == nil {
			t.Fatalf("expected toggle under symlinked ancestor directory to fail")
		}
	}

	// Global ancestor symlink check: ~/.gemini/config symlinked to external dir.
	if symlinkCreated {
		symHome := t.TempDir()
		t.Setenv("HOME", symHome)
		t.Setenv("USERPROFILE", symHome)
		_ = os.MkdirAll(filepath.Join(symHome, ".gemini"), 0o700)
		if err := os.Symlink(outsideDir, filepath.Join(symHome, ".gemini", "config")); err == nil {
			symGlobal := filepath.Join(symHome, ".gemini", "config", "hooks.json")
			t.Setenv("MGY_HOOKS_CONFIG_PATH", symGlobal)
			if err := SyncPostCompactRehydrateHook(true); err == nil {
				t.Fatalf("expected SyncPostCompactRehydrateHook to reject symlinked ancestor dir")
			}
			if IsPostCompactRehydrateHookInstalled() {
				t.Fatalf("expected IsPostCompactRehydrateHookInstalled to reject symlinked ancestor dir")
			}
			if err := toggleExistingHookEnabled(resolveGlobalHooksAnchor(symGlobal), symGlobal, "evil", false); err == nil {
				t.Fatalf("expected toggleExistingHookEnabled to reject symlinked global ancestor dir")
			}
		}
	}
}

func TestSanitizeHookCommandPreview_HeadTruncationAndRehydrateHardening(t *testing.T) {
	// 1. Long shell commands must truncate from the tail, keeping the executable/script prefix intact.
	longCmd := "./scripts/verify-workspace.sh --strict --mode=ci " + strings.Repeat("--flag=value ", 30)
	preview := sanitizeHookCommandPreview(longCmd)
	if !strings.HasPrefix(preview, "./scripts/verify-workspace.sh --strict --mode=ci ") {
		t.Fatalf("expected head truncation preserving command prefix, got: %q", preview)
	}
	if !strings.HasSuffix(preview, "…") {
		t.Fatalf("expected trailing ellipsis on truncated preview, got: %q", preview)
	}
	if len([]rune(preview)) > 241 {
		t.Fatalf("preview exceeded rune cap: got %d runes (%q)", len([]rune(preview)), preview)
	}

	// 2. SyncPostCompactRehydrateHook rejects literal null JSON without panicking and preserves shell operators.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	globalHooks := filepath.Join(home, ".gemini", "config", "hooks.json")
	t.Setenv("MGY_HOOKS_CONFIG_PATH", globalHooks)
	if err := os.MkdirAll(filepath.Dir(globalHooks), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(globalHooks, []byte("null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SyncPostCompactRehydrateHook(true); err == nil {
		t.Fatalf("expected error on literal null hooks.json")
	}

	// Valid UTF-8 BOM + shell operators preserved unescaped after SyncPostCompactRehydrateHook.
	bomSeed := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"shell-hook":{"enabled":true,"Stop":[{"command":"make test && echo done 2>&1 >/dev/null"}]}}`)...)
	if err := os.WriteFile(globalHooks, bomSeed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SyncPostCompactRehydrateHook(true); err != nil {
		t.Fatalf("SyncPostCompactRehydrateHook(true) with BOM failed: %v", err)
	}
	if !IsPostCompactRehydrateHookInstalled() {
		t.Fatalf("expected IsPostCompactRehydrateHookInstalled=true after SyncPostCompactRehydrateHook(true)")
	}
	after, err := os.ReadFile(globalHooks)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(after), "make test && echo done 2>&1 >/dev/null") {
		t.Fatalf("SyncPostCompactRehydrateHook escaped or altered shell operators: %s", string(after))
	}
	if strings.Contains(string(after), `\u0026`) || strings.Contains(string(after), `\u003e`) {
		t.Fatalf("SyncPostCompactRehydrateHook must not HTML-escape shell operators: %s", string(after))
	}
}

func TestHooksJSONConcurrentMutationsSerialized(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	globalHooks := filepath.Join(home, ".gemini", "config", "hooks.json")
	t.Setenv("MGY_HOOKS_CONFIG_PATH", globalHooks)
	if err := os.MkdirAll(filepath.Dir(globalHooks), 0o700); err != nil {
		t.Fatal(err)
	}
	seed := `{"user-a":{"enabled":true,"Stop":[{"command":"echo a"}]},"user-b":{"enabled":false,"Stop":[{"command":"echo b"}]}}`
	if err := os.WriteFile(globalHooks, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	anchor := resolveGlobalHooksAnchor(globalHooks)
	var wg sync.WaitGroup
	errs := make(chan error, 60)
	for i := 0; i < 15; i++ {
		wg.Add(3)
		go func(b bool) {
			defer wg.Done()
			if err := SyncPostCompactRehydrateHook(b); err != nil {
				errs <- err
			}
		}(i%2 == 0)
		go func(b bool) {
			defer wg.Done()
			if err := toggleExistingHookEnabled(anchor, globalHooks, "user-a", b); err != nil {
				errs <- err
			}
		}(i%2 == 1)
		go func(b bool) {
			defer wg.Done()
			if err := toggleExistingHookEnabled(anchor, globalHooks, "user-b", b); err != nil {
				errs <- err
			}
		}(i%2 == 0)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent hooks.json mutation failed: %v", err)
	}

	finalRoot, err := readHooksJSONFile(anchor, globalHooks)
	if err != nil {
		t.Fatalf("final hooks.json corrupted: %v", err)
	}
	if _, ok := finalRoot["user-a"]; !ok {
		t.Fatalf("user-a lost during concurrent updates")
	}
	if _, ok := finalRoot["user-b"]; !ok {
		t.Fatalf("user-b lost during concurrent updates")
	}
}

func TestHandleLifecycleHooks_14LangWarningsAndErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	globalHooks := filepath.Join(home, ".gemini", "config", "hooks.json")
	t.Setenv("MGY_HOOKS_CONFIG_PATH", globalHooks)
	if err := os.MkdirAll(filepath.Dir(globalHooks), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(globalHooks, []byte(`{invalid`), 0o600); err != nil {
		t.Fatal(err)
	}

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	for _, tc := range []struct {
		al         string
		wantNoHan  bool
		wantWarn   string
		wantToggle string
	}{
		{"zh-CN", false, "解析 hooks.json 失败", "缺少必填参数"},
		{"zh-TW", false, "解析 hooks.json 失敗", "缺少必填參數"},
		{"en-US", true, "Failed to parse hooks.json", "name and enabled are required"},
		{"ja-JP", false, "hooks.json の解析に失敗しました", "name と enabled は必須です"},
		{"tr-TR", true, "hooks.json ayrıştırılamadı", "name ve enabled alanları zorunludur"},
		{"vi-VN", true, "Không thể phân tích hooks.json", "Cần cung cấp name và enabled"},
		{"ko-KR", true, "hooks.json 구문 분석에 실패했습니다", "name과 enabled는 필수입니다"},
		{"pt-BR", true, "Falha ao analisar hooks.json", "name e enabled são obrigatórios"},
		{"ru-RU", true, "Не удалось разобрать hooks.json", "Обязательны параметры name и enabled"},
		{"es-ES", true, "No se pudo analizar hooks.json", "Se requieren name y enabled"},
		{"de-DE", true, "hooks.json konnte nicht geparst werden", "name und enabled sind erforderlich"},
		{"fr-FR", true, "Impossible d'analyser hooks.json", "Les champs name et enabled sont requis"},
		{"id-ID", true, "Gagal mengurai hooks.json", "Parameter name dan enabled wajib diisi"},
		{"in-ID", true, "Gagal mengurai hooks.json", "Parameter name dan enabled wajib diisi"},
		{"th-TH", true, "แยกวิเคราะห์ hooks.json ไม่สำเร็จ", "ต้องระบุพารามิเตอร์ name และ enabled"},
		{"it-IT", true, "Impossibile analizzare hooks.json", "I parametri name ed enabled sono obbligatori"},
		{"pl-PL", true, "Nie udało się przeanalizować hooks.json", "Parametry name oraz enabled są wymagane"},
		{"ar-SA", true, "فشل تحليل hooks.json", "الحقلان name وenabled مطلوبان"},
		{"uk-UA", true, "Не вдалося розібрати hooks.json", "Обов'язкові параметри name та enabled"},
		{"he-IL", true, "ניתוח hooks.json נכשל", "השדות name ו-enabled נדרשים"},
		{"iw-IL", true, "ניתוח hooks.json נכשל", "השדות name ו-enabled נדרשים"},
		{"ms-MY", true, "Gagal menghuraikan hooks.json", "Parameter name dan enabled diperlukan"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/gateway/hooks", nil)
		req.Header.Set("Accept-Language", tc.al)
		rec := httptest.NewRecorder()
		p.HandleLifecycleHooks(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("[%s] GET /gateway/hooks status=%d body=%s", tc.al, rec.Code, rec.Body.String())
		}
		if tc.wantNoHan && containsHan(rec.Body.Bytes()) {
			t.Errorf("[%s] GET /gateway/hooks leaked Han: %s", tc.al, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), tc.wantWarn) {
			t.Errorf("[%s] GET /gateway/hooks missing %q in %s", tc.al, tc.wantWarn, rec.Body.String())
		}

		reqToggle := httptest.NewRequest(http.MethodPost, "/gateway/hooks/toggle", strings.NewReader(`{"scope":"global"}`))
		reqToggle.Header.Set("Accept-Language", tc.al)
		recToggle := httptest.NewRecorder()
		p.HandleLifecycleHooks(recToggle, reqToggle)
		if recToggle.Code != http.StatusBadRequest {
			t.Fatalf("[%s] POST /gateway/hooks/toggle status=%d", tc.al, recToggle.Code)
		}
		if tc.wantNoHan && containsHan(recToggle.Body.Bytes()) {
			t.Errorf("[%s] POST /gateway/hooks/toggle leaked Han: %s", tc.al, recToggle.Body.String())
		}
		if !strings.Contains(recToggle.Body.String(), tc.wantToggle) {
			t.Errorf("[%s] POST /gateway/hooks/toggle missing %q in %s", tc.al, tc.wantToggle, recToggle.Body.String())
		}
	}
}
