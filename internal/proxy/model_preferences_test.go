package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func writeCockpitCurrentAccount(t *testing.T, homeDir, email string) {
	t.Helper()
	dir := filepath.Join(homeDir, ".antigravity_cockpit")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("mkdir cockpit dir: %v", err)
	}
	payload, _ := json.Marshal(map[string]string{"email": email})
	if err := os.WriteFile(filepath.Join(dir, "current_account.json"), payload, 0644); err != nil {
		t.Fatalf("write current_account.json: %v", err)
	}
}

func TestHandleModelPreferencesPerAccountAndLastWriteWins(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")

	writeCockpitCurrentAccount(t, tmpHome, "Alice@Example.com")
	p := &Proxy{}

	// 1. Initial GET returns uncustomized for Alice.
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/gateway/model-preferences", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET initial status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var initial ModelPreferencesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &initial); err != nil {
		t.Fatalf("unmarshal initial: %v", err)
	}
	if initial.Customized || initial.Account != "alice@example.com" {
		t.Fatalf("initial = %+v, want customized=false account=alice@example.com", initial)
	}

	// 2. Device A writes preferences for Alice.
	putBody := `{"favoriteModel1":"gemini-4-neon-xhigh","favoriteModel2":"gemini-4-neon-high"}`
	putRec := httptest.NewRecorder()
	p.ServeHTTP(putRec, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences", bytes.NewBufferString(putBody)))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT Alice status = %d, want 200; body=%s", putRec.Code, putRec.Body.String())
	}
	var savedA ModelPreferencesResponse
	if err := json.Unmarshal(putRec.Body.Bytes(), &savedA); err != nil {
		t.Fatalf("unmarshal savedA: %v", err)
	}
	if !savedA.Customized || savedA.Source != "account" || savedA.Account != "alice@example.com" ||
		savedA.FavoriteModel1 != "gemini-4-neon-xhigh" || savedA.FavoriteModel2 != "gemini-4-neon-high" || savedA.UpdatedAt == "" {
		t.Fatalf("savedA = %+v", savedA)
	}

	// 3. Reinstalled device / Device B checks /gateway/models -> gets Alice's saved preferences embedded.
	modelsRec := httptest.NewRecorder()
	p.ServeHTTP(modelsRec, httptest.NewRequest(http.MethodGet, "/gateway/models", nil))
	if modelsRec.Code != http.StatusOK {
		t.Fatalf("GET /gateway/models status = %d", modelsRec.Code)
	}
	var modelsResp ModelsResponse
	if err := json.Unmarshal(modelsRec.Body.Bytes(), &modelsResp); err != nil {
		t.Fatalf("unmarshal modelsResp: %v", err)
	}
	if modelsResp.AccountEmail != "alice@example.com" || modelsResp.ModelPreferences == nil ||
		!modelsResp.ModelPreferences.Customized ||
		modelsResp.ModelPreferences.FavoriteModel1 != "gemini-4-neon-xhigh" ||
		modelsResp.ModelPreferences.FavoriteModel2 != "gemini-4-neon-high" {
		t.Fatalf("modelsResp prefs = %+v (email=%q)", modelsResp.ModelPreferences, modelsResp.AccountEmail)
	}

	// 4. Device B updates only favoriteModel2 for Alice -> Last-Write-Wins merges favoriteModel1.
	putRec2 := httptest.NewRecorder()
	p.ServeHTTP(putRec2, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences", bytes.NewBufferString(`{"favoriteModel2":"claude-opus-5-5-high"}`)))
	if putRec2.Code != http.StatusOK {
		t.Fatalf("PUT partial status = %d", putRec2.Code)
	}
	var savedA2 ModelPreferencesResponse
	if err := json.Unmarshal(putRec2.Body.Bytes(), &savedA2); err != nil {
		t.Fatalf("unmarshal savedA2: %v", err)
	}
	if savedA2.FavoriteModel1 != "gemini-4-neon-xhigh" || savedA2.FavoriteModel2 != "claude-opus-5-5-high" {
		t.Fatalf("savedA2 = %+v, want merged fav1+fav2", savedA2)
	}

	// 5. Switch active account to Bob (unconfigured yet) -> inherits default fallback cleanly.
	writeCockpitCurrentAccount(t, tmpHome, "bob@example.com")
	bobGet := httptest.NewRecorder()
	p.ServeHTTP(bobGet, httptest.NewRequest(http.MethodGet, "/gateway/model-preferences", nil))
	var bobInitial ModelPreferencesResponse
	if err := json.Unmarshal(bobGet.Body.Bytes(), &bobInitial); err != nil {
		t.Fatalf("unmarshal bobInitial: %v", err)
	}
	if !bobInitial.Customized || bobInitial.Source != "default" || bobInitial.Account != "bob@example.com" ||
		bobInitial.FavoriteModel1 != "gemini-4-neon-xhigh" {
		t.Fatalf("bobInitial = %+v, want default inheritance", bobInitial)
	}

	// 6. Save Bob's own preferences -> stored separately under Bob without clobbering Alice.
	bobPut := httptest.NewRecorder()
	p.ServeHTTP(bobPut, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences", bytes.NewBufferString(`{"favoriteModel1":"gemini-4-carbon-high","favoriteModel2":"claude-sonnet-5-5-high"}`)))
	if bobPut.Code != http.StatusOK {
		t.Fatalf("PUT Bob status = %d", bobPut.Code)
	}

	// 7. Switch BACK to Alice -> Alice's exact saved settings are restored!
	writeCockpitCurrentAccount(t, tmpHome, "alice@example.com")
	aliceBack := httptest.NewRecorder()
	p.ServeHTTP(aliceBack, httptest.NewRequest(http.MethodGet, "/gateway/model-preferences", nil))
	var aliceRestored ModelPreferencesResponse
	if err := json.Unmarshal(aliceBack.Body.Bytes(), &aliceRestored); err != nil {
		t.Fatalf("unmarshal aliceRestored: %v", err)
	}
	if !aliceRestored.Customized || aliceRestored.Source != "account" ||
		aliceRestored.FavoriteModel1 != "gemini-4-neon-xhigh" ||
		aliceRestored.FavoriteModel2 != "claude-opus-5-5-high" {
		t.Fatalf("aliceRestored = %+v, want Alice's saved pair restored", aliceRestored)
	}

	// 8. DELETE resets Alice's account entry.
	delRec := httptest.NewRecorder()
	p.ServeHTTP(delRec, httptest.NewRequest(http.MethodDelete, "/gateway/model-preferences", nil))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE Alice status = %d", delRec.Code)
	}
}

func TestHandleModelPreferencesIfUnsetAndValidation(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", "")
	t.Setenv("COCKPIT_DATA_DIR", "")
	t.Setenv("COCKPIT_TOOLS_DATA_DIR", "")
	writeCockpitCurrentAccount(t, tmpHome, "user@example.com")

	p := &Proxy{}

	// ifUnset seeds when store is empty.
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences",
		bytes.NewBufferString(`{"favoriteModel1":"gemini-4-neon-xhigh","favoriteModel2":"gemini-4-neon-high","ifUnset":true}`)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("seed ifUnset status = %d, body=%s", rec1.Code, rec1.Body.String())
	}
	var seeded ModelPreferencesResponse
	_ = json.Unmarshal(rec1.Body.Bytes(), &seeded)
	if !seeded.Customized || seeded.FavoriteModel1 != "gemini-4-neon-xhigh" {
		t.Fatalf("seeded = %+v", seeded)
	}

	// Second ifUnset does NOT overwrite existing preference.
	rec2 := httptest.NewRecorder()
	p.ServeHTTP(rec2, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences",
		bytes.NewBufferString(`{"favoriteModel1":"gemini-3.8-flash-high","favoriteModel2":"claude-opus-4-6-thinking","ifUnset":true}`)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("second ifUnset status = %d", rec2.Code)
	}
	var kept ModelPreferencesResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &kept)
	if kept.FavoriteModel1 != "gemini-4-neon-xhigh" || kept.FavoriteModel2 != "gemini-4-neon-high" {
		t.Fatalf("second ifUnset overwrote existing prefs: %+v", kept)
	}

	// Validation checks.
	badCases := []struct {
		name string
		body string
	}{
		{"empty pair", `{}`},
		{"control char", `{"favoriteModel1":"gemini\n4"}`},
		{"bad account", `{"account":"../evil","favoriteModel1":"gemini-4-neon-high"}`},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/gateway/model-preferences", bytes.NewBufferString(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}
