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

func TestHandleUIPreferences_PartialPatchAndPersistence(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	ResetUIPreferencesCache()
	t.Cleanup(ResetUIPreferencesCache)

	p := &Proxy{}

	// 1. Default GET returns sensible defaults and UpdatedAtMs == 0
	rec := httptest.NewRecorder()
	p.HandleUIPreferences(rec, httptest.NewRequest(http.MethodGet, "/gateway/ui-preferences", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var initPrefs UIPreferences
	if err := json.Unmarshal(rec.Body.Bytes(), &initPrefs); err != nil {
		t.Fatalf("unmarshal GET: %v", err)
	}
	if !initPrefs.ShowToolDetails || !initPrefs.GroupByWorkspace || !initPrefs.ShowDesktopSidebarFilter || initPrefs.NewChatLaunchpadEnabled || initPrefs.ConfirmBeforeStop || initPrefs.ModelPickerQuotaWindow != "5h" || initPrefs.DisplayCurrency != "auto" || initPrefs.AppLanguage != "system" || initPrefs.UpdatedAtMs != 0 {
		t.Fatalf("unexpected default prefs: %+v", initPrefs)
	}

	// 2. Partial POST updates only supplied fields & normalizes enum strings
	body := []byte(`{"showToolDetails":false,"newChatLaunchpadEnabled":true,"confirmBeforeStop":true,"modelPickerQuotaWindow":"weekly","selectedQuotaBucket":"claude_5h","cockpitEmailMasked":true,"showDesktopSidebarFilter":false,"shareCardSkinId":"nord","displayCurrency":"jpy","appLanguage":"zh_TW"}`)
	rec2 := httptest.NewRecorder()
	p.HandleUIPreferences(rec2, httptest.NewRequest(http.MethodPost, "/gateway/ui-preferences", bytes.NewReader(body)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST expected 200, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var updated UIPreferences
	if err := json.Unmarshal(rec2.Body.Bytes(), &updated); err != nil {
		t.Fatalf("unmarshal POST: %v", err)
	}
	if updated.ShowToolDetails != false || !updated.NewChatLaunchpadEnabled || !updated.ConfirmBeforeStop || updated.ShowRunningTasksExpanded != true || updated.ShowDesktopSidebarFilter != false || updated.ModelPickerQuotaWindow != "weekly" || updated.SelectedQuotaBucket != "claude_5h" || !updated.CockpitEmailMasked || updated.ShareCardSkinID != "nord" || updated.DisplayCurrency != "JPY" || updated.AppLanguage != "zh-Hant" || updated.UpdatedAtMs <= 0 {
		t.Fatalf("unexpected updated prefs: %+v", updated)
	}

	// 3. IfUnsetOnly does NOT overwrite once persisted
	seedBody := []byte(`{"ifUnsetOnly":true,"showToolDetails":true,"appLanguage":"en"}`)
	rec3 := httptest.NewRecorder()
	p.HandleUIPreferences(rec3, httptest.NewRequest(http.MethodPost, "/gateway/ui-preferences", bytes.NewReader(seedBody)))
	var afterSeed UIPreferences
	if err := json.Unmarshal(rec3.Body.Bytes(), &afterSeed); err != nil {
		t.Fatalf("unmarshal seed: %v", err)
	}
	if afterSeed.ShowToolDetails != false || afterSeed.AppLanguage != "zh-Hant" {
		t.Fatalf("IfUnsetOnly should not overwrite existing prefs: %+v", afterSeed)
	}

	// 4. Reload from disk preserves persisted state
	ResetUIPreferencesCache()
	reloaded := GetActiveUIPreferences()
	if reloaded != updated {
		t.Fatalf("reloaded prefs mismatch:\ngot:  %+v\nwant: %+v", reloaded, updated)
	}

	// 5. Turkish (tr), Vietnamese (vi), Korean (ko), Brazilian Portuguese (pt-BR), Russian (ru), Spanish (es), and German (de) appLanguage values are preserved
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"tr-TR", "tr"},
		{"vi-VN", "vi"},
		{"ko-KR", "ko"},
		{"pt-BR", "pt-BR"},
		{"pt_PT", "pt-BR"},
		{"pt", "pt-BR"},
		{"ru", "ru"},
		{"ru-RU", "ru"},
		{"es", "es"},
		{"es-ES", "es"},
		{"es-MX", "es"},
		{"es_419", "es"},
		{"de", "de"},
		{"de-DE", "de"},
		{"de_AT", "de"},
		{"fr", "fr"},
		{"fr-FR", "fr"},
		{"fr_CA", "fr"},
		{"id", "id"},
		{"id-ID", "id"},
		{"in", "id"},
		{"in-ID", "id"},
		{"in_ID", "id"},
		{"th", "th"},
		{"th-TH", "th"},
		{"it", "it"},
		{"it-IT", "it"},
		{"it_CH", "it"},
		{"pl", "pl"},
		{"pl-PL", "pl"},
		{"ar", "ar"},
		{"ar-SA", "ar"},
		{"ar_EG", "ar"},
		{"uk", "uk"},
		{"uk-UA", "uk"},
		{"uk_UA", "uk"},
		{"he", "he"},
		{"he-IL", "he"},
		{"iw", "he"},
		{"iw-IL", "he"},
		{"ms", "ms"},
		{"ms-MY", "ms"},
		{"ms_SG", "ms"},
	} {
		if got := normalizeAppLanguage(tc.raw); got != tc.want {
			t.Fatalf("normalizeAppLanguage(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		recLang := httptest.NewRecorder()
		p.HandleUIPreferences(recLang, httptest.NewRequest(http.MethodPost, "/gateway/ui-preferences", bytes.NewReader([]byte(`{"appLanguage":"`+tc.raw+`"}`))))
		if recLang.Code != http.StatusOK {
			t.Fatalf("POST %s status = %d", tc.raw, recLang.Code)
		}
		if got := GetActiveUIPreferences().AppLanguage; got != tc.want {
			t.Fatalf("expected persisted appLanguage %q for %q, got %q", tc.want, tc.raw, got)
		}
	}
}

func TestHandleUIPreferences_LegacySnapshotInheritsShowDesktopSidebarFilterDefault(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", dataDir)
	ResetUIPreferencesCache()
	t.Cleanup(ResetUIPreferencesCache)

	// Simulate an older persisted ui_preferences.json snapshot that lacks showDesktopSidebarFilter.
	legacy := []byte(`{"showToolDetails":false,"updatedAtMs":1700000000000}`)
	if err := os.WriteFile(filepath.Join(dataDir, "ui_preferences.json"), legacy, 0o600); err != nil {
		t.Fatalf("write legacy snapshot: %v", err)
	}

	got := GetActiveUIPreferences()
	if !got.ShowDesktopSidebarFilter {
		t.Fatalf("legacy snapshot without showDesktopSidebarFilter should inherit default true: %+v", got)
	}
	if got.ShowToolDetails != false || got.UpdatedAtMs != 1700000000000 {
		t.Fatalf("unexpected legacy snapshot fields: %+v", got)
	}
}

func TestDesktopPowerToolsJS_SidebarScrollFixBeforeFilterGuard(t *testing.T) {
	fnStart := strings.Index(desktopPowerToolsScriptRaw, "function renderSidebarStatusUI()")
	if fnStart < 0 {
		t.Fatal("renderSidebarStatusUI not found in desktop_power_tools.js")
	}
	body := desktopPowerToolsScriptRaw[fnStart:]
	scrollFixIdx := strings.Index(body, "mgySidebarScrollFix")
	filterGuardIdx := strings.Index(body, "if (!cockpitState.showDesktopSidebarFilter)")
	if scrollFixIdx < 0 || filterGuardIdx < 0 {
		t.Fatalf("expected both mgySidebarScrollFix (%d) and filter guard (%d) in renderSidebarStatusUI", scrollFixIdx, filterGuardIdx)
	}
	if scrollFixIdx > filterGuardIdx {
		t.Fatalf("mgySidebarScrollFix (%d) must run before !cockpitState.showDesktopSidebarFilter early return (%d) so cold load with filter OFF preserves sidebar flex scroll containment", scrollFixIdx, filterGuardIdx)
	}
}

func TestDesktopPowerToolsJS_SidebarFilterSemanticColorAndGermanLabels(t *testing.T) {
	// Normalize CRLF for Windows checkout runners (core.autocrlf=true).
	src := strings.ReplaceAll(desktopPowerToolsScriptRaw, "\r\n", "\n")
	// Waiting/Attention indicator must align with iOS/Android/Web PWA blue accent (not legacy orange).
	for _, want := range []string{
		".mgy-sf-btn.sf-waiting.has-items .mgy-wait-core {\n        fill: var(--mgy-accent);",
		".mgy-sf-btn.sf-running.has-items .mgy-ico-4dot {\n        color: var(--mgy-green);",
		".mgy-sf-btn.sf-drafts.has-items svg {\n        color: var(--mgy-red);",
		".mgy-sf-btn.sf-running .mgy-sf-pin {\n        background: var(--mgy-green);",
		".mgy-sf-btn.sf-waiting .mgy-sf-pin {\n        background: var(--mgy-accent);",
		".mgy-sf-btn.sf-drafts .mgy-sf-pin {\n        background: var(--mgy-red);",
		`data-mgy-sf-cnt="running"></span><span class="mgy-sf-pin"`,
		`data-mgy-sf-cnt="waiting"></span><span class="mgy-sf-pin"`,
		`data-mgy-sf-cnt="drafts"></span><span class="mgy-sf-pin"`,
		"sbFilterAll: \"Alle\",\n    sbFilterRunning: \"Läuft\",\n    sbFilterWaiting: \"Offen\",\n    sbFilterDrafts: \"Fehler\",\n    sbFilterDone: \"Fertig\",",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("desktop_power_tools.js missing expected sidebar filter parity snippet: %q", want)
		}
	}
	if strings.Contains(src, ".mgy-sf-btn.sf-waiting.has-items .mgy-wait-core {\n        fill: var(--mgy-orange);") {
		t.Fatal("desktop_power_tools.js still uses legacy --mgy-orange for sf-waiting core")
	}
}
