package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"antigravity-mobile/internal/inspector"
)

func TestHandleDesktopChangelog_AutoVersionAndGracefulFallback(t *testing.T) {
	tmpDir := t.TempDir()
	clPath := filepath.Join(tmpDir, "changelog.md")
	if err := os.WriteFile(clPath, []byte("# v2.37.0\n- Reliable changelog fallback\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var gotVersion string
	var failChangelog bool
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetChangelog":
			var req struct {
				Version string `json:"version"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			gotVersion = req.Version
			if failChangelog || req.Version == "" {
				http.Error(w, `{"code":"internal","message":"failed to parse version : must have exactly major.minor.patch"}`, http.StatusInternalServerError)
				return
			}
			raw, _ := json.Marshal(map[string]string{"path": clPath})
			_, _ = w.Write(raw)
		default:
			http.NotFound(w, r)
		}
	})
	t.Cleanup(p.Shutdown)

	// 1. Empty ?version= auto-fills from p.insp.Current().Version.
	p.insp = &stubDiscoverer{info: &inspector.InstanceInfo{
		PID:       12345,
		Version:   "v2.37.0",
		IsHealthy: true,
	}}
	rec := httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodGet, "/gateway/desktop/changelog", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("auto-version status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if gotVersion != "2.37.0" {
		t.Fatalf("upstream GetChangelog received version=%q, want 2.37.0", gotVersion)
	}
	if !strings.Contains(rec.Body.String(), "Reliable changelog fallback") {
		t.Fatalf("expected changelog markdown in body: %s", rec.Body.String())
	}

	// 2. Empty ?version= and empty Current().Version falls back to lookupProcessDetails(PID).
	origLookup := lookupProcessDetails
	t.Cleanup(func() { lookupProcessDetails = origLookup })
	lookupProcessDetails = func(pid int) inspector.ProcessDetails {
		if pid == 98765 {
			return inspector.ProcessDetails{Version: "2.38.1"}
		}
		return inspector.ProcessDetails{}
	}
	gotVersion = ""
	p.insp = &stubDiscoverer{info: &inspector.InstanceInfo{
		PID:       98765,
		Version:   "",
		IsHealthy: true,
	}}
	rec2 := httptest.NewRecorder()
	p.HandleDesktopUpdate(rec2, httptest.NewRequest(http.MethodGet, "/gateway/desktop/changelog", nil))
	if rec2.Code != http.StatusOK || gotVersion != "2.38.1" {
		t.Fatalf("process-details fallback failed: code=%d gotVersion=%q body=%s", rec2.Code, gotVersion, rec2.Body.String())
	}

	// 3. Upstream GetChangelog rejection returns graceful HTTP 200 with unavailable:true (never 500).
	failChangelog = true
	rec3 := httptest.NewRecorder()
	p.HandleDesktopUpdate(rec3, httptest.NewRequest(http.MethodGet, "/gateway/desktop/changelog?version=2.37.0", nil))
	if rec3.Code != http.StatusOK {
		t.Fatalf("upstream rejection status = %d, want 200; body=%s", rec3.Code, rec3.Body.String())
	}
	var resp3 struct {
		OK          bool   `json:"ok"`
		Version     string `json:"version"`
		Markdown    string `json:"markdown"`
		Path        string `json:"path"`
		Unavailable bool   `json:"unavailable"`
	}
	if err := json.Unmarshal(rec3.Body.Bytes(), &resp3); err != nil {
		t.Fatalf("decode resp3: %v", err)
	}
	if !resp3.OK || !resp3.Unavailable || resp3.Markdown != "" || resp3.Path != "" {
		t.Fatalf("unexpected graceful fallback response: %+v", resp3)
	}

	// 4. Completely unavailable version (no inspector, no PID, no GetUpdateStatus) returns HTTP 200 unavailable:true.
	p.insp = nil
	p.mu.Lock()
	p.lastConnectedPID = 0
	p.mu.Unlock()
	rec4 := httptest.NewRecorder()
	p.HandleDesktopUpdate(rec4, httptest.NewRequest(http.MethodGet, "/gateway/desktop/changelog", nil))
	if rec4.Code != http.StatusOK {
		t.Fatalf("missing version status = %d, want 200; body=%s", rec4.Code, rec4.Body.String())
	}
	var resp4 struct {
		OK          bool   `json:"ok"`
		Version     string `json:"version"`
		Markdown    string `json:"markdown"`
		Path        string `json:"path"`
		Unavailable bool   `json:"unavailable"`
	}
	if err := json.Unmarshal(rec4.Body.Bytes(), &resp4); err != nil {
		t.Fatalf("decode resp4: %v", err)
	}
	if !resp4.OK || !resp4.Unavailable || resp4.Version != "" || resp4.Markdown != "" || resp4.Path != "" {
		t.Fatalf("unexpected unavailable response: %+v", resp4)
	}
}

type stubBackoffResetDiscoverer struct {
	stubDiscoverer
	resetCount int
}

func (s *stubBackoffResetDiscoverer) ResetBackoff() {
	s.resetCount++
}

func TestHandleDesktopUpdateApply_ResetsInspectorBackoff(t *testing.T) {
	p := newFakeLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/exa.language_server_pb.LanguageServerService/GetUpdateStatus":
			_, _ = w.Write([]byte(`{"status":{"currentVersion":"2.38.0","latestVersion":"2.39.0","updateAvailable":true}}`))
		case "/exa.language_server_pb.LanguageServerService/ApplyUpdate":
			_, _ = w.Write([]byte(`{"notifiedHost":true,"accepted":true}`))
		default:
			http.NotFound(w, r)
		}
	})
	t.Cleanup(p.Shutdown)

	resetter := &stubBackoffResetDiscoverer{
		stubDiscoverer: stubDiscoverer{info: &inspector.InstanceInfo{PID: 1001, IsHealthy: true}},
	}
	p.insp = resetter

	rec := httptest.NewRecorder()
	p.HandleDesktopUpdate(rec, httptest.NewRequest(http.MethodPost, "/gateway/desktop/update/apply", strings.NewReader(`{"confirm":true}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("ApplyUpdate status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if resetter.resetCount != 1 {
		t.Fatalf("expected ResetBackoff to be called once after ApplyUpdate, got %d", resetter.resetCount)
	}
}
