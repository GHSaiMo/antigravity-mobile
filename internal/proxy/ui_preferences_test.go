package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	if !initPrefs.ShowToolDetails || !initPrefs.GroupByWorkspace || initPrefs.ConfirmBeforeStop || initPrefs.ModelPickerQuotaWindow != "5h" || initPrefs.AppLanguage != "system" || initPrefs.UpdatedAtMs != 0 {
		t.Fatalf("unexpected default prefs: %+v", initPrefs)
	}

	// 2. Partial POST updates only supplied fields & normalizes enum strings
	body := []byte(`{"showToolDetails":false,"confirmBeforeStop":true,"modelPickerQuotaWindow":"weekly","selectedQuotaBucket":"claude_5h","cockpitEmailMasked":true,"shareCardSkinId":"nord","appLanguage":"zh_TW"}`)
	rec2 := httptest.NewRecorder()
	p.HandleUIPreferences(rec2, httptest.NewRequest(http.MethodPost, "/gateway/ui-preferences", bytes.NewReader(body)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST expected 200, got %d: %s", rec2.Code, rec2.Body.String())
	}
	var updated UIPreferences
	if err := json.Unmarshal(rec2.Body.Bytes(), &updated); err != nil {
		t.Fatalf("unmarshal POST: %v", err)
	}
	if updated.ShowToolDetails != false || !updated.ConfirmBeforeStop || updated.ShowRunningTasksExpanded != true || updated.ModelPickerQuotaWindow != "weekly" || updated.SelectedQuotaBucket != "claude_5h" || !updated.CockpitEmailMasked || updated.ShareCardSkinID != "nord" || updated.AppLanguage != "zh-Hant" || updated.UpdatedAtMs <= 0 {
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

	// 5. Turkish (tr) appLanguage is preserved (not reset to "system")
	if got := normalizeAppLanguage("tr-TR"); got != "tr" {
		t.Fatalf("normalizeAppLanguage(tr-TR) = %q, want tr", got)
	}
	recTr := httptest.NewRecorder()
	p.HandleUIPreferences(recTr, httptest.NewRequest(http.MethodPost, "/gateway/ui-preferences", bytes.NewReader([]byte(`{"appLanguage":"tr"}`))))
	if recTr.Code != http.StatusOK {
		t.Fatalf("POST tr status = %d", recTr.Code)
	}
	if got := GetActiveUIPreferences().AppLanguage; got != "tr" {
		t.Fatalf("expected persisted appLanguage tr, got %q", got)
	}
}
