package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"antigravity-mobile/internal/testutil"
)

func TestVoiceSettings_GetPostAndConfigPersistence(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	invalidateDesktopVoiceNameCache()
	defer invalidateDesktopVoiceNameCache()

	p := &Proxy{}

	// 1. Missing config.json -> falls back to default Fola, explicit=false, supported=true.
	rec := httptest.NewRecorder()
	p.HandleVoiceSettings(rec, httptest.NewRequest(http.MethodGet, "/gateway/voice/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET default status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got VoiceSettingsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.VoiceName != "Fola" || got.Explicit || !got.Supported {
		t.Fatalf("unexpected default response: %+v", got)
	}
	if len(got.AvailableVoices) != len(defaultAntigravityVoices) {
		t.Fatalf("availableVoices len=%d want %d", len(got.AvailableVoices), len(defaultAntigravityVoices))
	}

	// 2. Seed config.json with unrelated userSettings + a future custom voiceName.
	cfgDir := filepath.Join(home, ".gemini", "config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"themeMode":"THEME_MODE_DARK","voiceName":"Nova-2"}}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	invalidateDesktopVoiceNameCache()

	rec2 := httptest.NewRecorder()
	p.HandleVoiceSettings(rec2, httptest.NewRequest(http.MethodGet, "/gateway/voice/settings", nil))
	var got2 VoiceSettingsResponse
	if err := json.Unmarshal(rec2.Body.Bytes(), &got2); err != nil {
		t.Fatalf("unmarshal 2: %v", err)
	}
	if got2.VoiceName != "Nova-2" || !got2.Explicit {
		t.Fatalf("expected custom voice Nova-2 explicit=true, got %+v", got2)
	}
	foundCustom := false
	for _, v := range got2.AvailableVoices {
		if v == "Nova-2" {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatalf("expected custom voice Nova-2 preserved in availableVoices: %v", got2.AvailableVoices)
	}

	// 3. POST canonicalizes case ("cleo" -> "Cleo") and preserves unrelated userSettings.
	postRec := httptest.NewRecorder()
	p.HandleVoiceSettings(postRec, httptest.NewRequest(http.MethodPost, "/gateway/voice/settings", strings.NewReader(`{"voiceName":"cleo"}`)))
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST status=%d body=%s", postRec.Code, postRec.Body.String())
	}
	var postGot VoiceSettingsResponse
	if err := json.Unmarshal(postRec.Body.Bytes(), &postGot); err != nil {
		t.Fatalf("unmarshal post: %v", err)
	}
	if postGot.VoiceName != "Cleo" || !postGot.Explicit {
		t.Fatalf("expected canonical Cleo, got %+v", postGot)
	}

	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	var cfgDoc map[string]interface{}
	if err := json.Unmarshal(rawCfg, &cfgDoc); err != nil {
		t.Fatalf("unmarshal config: %v", err)
	}
	us := cfgDoc["userSettings"].(map[string]interface{})
	if us["voiceName"] != "Cleo" || us["themeMode"] != "THEME_MODE_DARK" {
		t.Fatalf("unexpected persisted userSettings: %+v", us)
	}

	// 4. Invalid voice names return 400; unsupported HTTP methods return 405.
	for _, bad := range []string{`{"voiceName":""}`, `{"voiceName":"bad voice!"}`, `{"voiceName":"` + strings.Repeat("a", 65) + `"}`} {
		badRec := httptest.NewRecorder()
		p.HandleVoiceSettings(badRec, httptest.NewRequest(http.MethodPost, "/gateway/voice/settings", strings.NewReader(bad)))
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("payload %s status=%d want 400", bad, badRec.Code)
		}
	}
	delRec := httptest.NewRecorder()
	p.HandleVoiceSettings(delRec, httptest.NewRequest(http.MethodDelete, "/gateway/voice/settings", nil))
	if delRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE status=%d want 405", delRec.Code)
	}
}

func TestVoiceSettings_UpstreamJetboxWriteStateAndUnsupported(t *testing.T) {
	home := testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	invalidateDesktopVoiceNameCache()
	defer invalidateDesktopVoiceNameCache()

	var capturedVoice string
	rejectPolicy := false
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/JetboxWriteState") {
			if rejectPolicy {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"message":"managed by org policy"}`))
				return
			}
			var body struct {
				UserConfig struct {
					UserSettings struct {
						VoiceName string `json:"voiceName"`
					} `json:"userSettings"`
				} `json:"userConfig"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			capturedVoice = body.UserConfig.UserSettings.VoiceName
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	p := &Proxy{
		activePort:  port,
		activeToken: "tok",
		shortClient: srv.Client(),
	}

	// 1. Live push through JetboxWriteState succeeds and syncs local config.
	putRec := httptest.NewRecorder()
	p.HandleVoiceSettings(putRec, httptest.NewRequest(http.MethodPut, "/gateway/voice/settings", strings.NewReader(`{"voiceName":"Arlo"}`)))
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT status=%d body=%s", putRec.Code, putRec.Body.String())
	}
	if capturedVoice != "Arlo" {
		t.Fatalf("JetboxWriteState voiceName=%q want Arlo", capturedVoice)
	}
	cfgPath := filepath.Join(home, ".gemini", "config", "config.json")
	if raw, err := os.ReadFile(cfgPath); err != nil || !strings.Contains(string(raw), `"Arlo"`) {
		t.Fatalf("expected Arlo persisted locally, err=%v raw=%s", err, string(raw))
	}

	// 2. Policy rejection returns 403 and does NOT overwrite local config.
	rejectPolicy = true
	forbRec := httptest.NewRecorder()
	p.HandleVoiceSettings(forbRec, httptest.NewRequest(http.MethodPost, "/gateway/voice/settings", strings.NewReader(`{"voiceName":"Tari"}`)))
	if forbRec.Code != http.StatusForbidden {
		t.Fatalf("policy reject status=%d want 403", forbRec.Code)
	}
	if cur, _ := readDesktopVoiceNameCached(); cur != "Arlo" {
		t.Fatalf("local config mutated after policy rejection: got %q want Arlo", cur)
	}

	// 3. Voice relay disabled -> GET supported=false, POST returns 501.
	rejectPolicy = false
	p.markVoiceRelayDisabled()
	getRec := httptest.NewRecorder()
	p.HandleVoiceSettings(getRec, httptest.NewRequest(http.MethodGet, "/gateway/voice/settings", nil))
	var got VoiceSettingsResponse
	_ = json.Unmarshal(getRec.Body.Bytes(), &got)
	if got.Supported {
		t.Fatalf("expected supported=false when voice relay disabled, got %+v", got)
	}
	unRec := httptest.NewRecorder()
	p.HandleVoiceSettings(unRec, httptest.NewRequest(http.MethodPost, "/gateway/voice/settings", strings.NewReader(`{"voiceName":"Finn"}`)))
	if unRec.Code != http.StatusNotImplemented {
		t.Fatalf("disabled relay POST status=%d want 501", unRec.Code)
	}
}
