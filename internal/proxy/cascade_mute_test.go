package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestCascadeMuteStoreAndHandler(t *testing.T) {
	testutil.TempHome(t)

	cid := "cid-mute-test-1"
	if IsCascadeMuted(cid) {
		t.Fatalf("expected %s to start unmuted", cid)
	}

	p := NewProxy(inspector.NewInspector(10 * time.Second))

	// 1. POST /gateway/cascade/mute -> muted: true
	req := httptest.NewRequest(http.MethodPost, "/gateway/cascade/mute", strings.NewReader(`{"cascadeId":"`+cid+`","muted":true}`))
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
	if !IsCascadeMuted(cid) {
		t.Fatalf("expected %s to be muted after POST", cid)
	}

	// 2. Force reload from disk to verify atomic persistence
	mutedCascadesMu.Lock()
	mutedCascadesLoaded = false
	mutedCascadesSet = nil
	mutedCascadesMu.Unlock()
	if !IsCascadeMuted(cid) {
		t.Fatalf("expected %s mute state to persist across reload", cid)
	}

	// 3. GET /gateway/cascade/mute lists muted ID
	getRec := httptest.NewRecorder()
	p.ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/gateway/cascade/mute", nil))
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), cid) {
		t.Fatalf("expected GET /gateway/cascade/mute to list %s, got %d %s", cid, getRec.Code, getRec.Body.String())
	}

	// 4. Verify GetAllCascadeTrajectories injects annotations.muted = true
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllCascadeTrajectories") {
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"trajectorySummaries": map[string]interface{}{
					cid: map[string]interface{}{
						"summary":          "Muted conversation",
						"status":           "CASCADE_RUN_STATUS_IDLE",
						"stepCount":        12,
						"lastModifiedTime": time.Now().UTC().Format(time.RFC3339),
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer upstream.Close()
	p.SetTestUpstream(upstream.Listener.Addr().(*net.TCPAddr).Port, "tok")

	listRec := httptest.NewRecorder()
	p.ServeHTTP(listRec, httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", strings.NewReader(`{}`)))
	if listRec.Code != http.StatusOK {
		t.Fatalf("GetAllCascadeTrajectories failed: %d %s", listRec.Code, listRec.Body.String())
	}
	var env struct {
		TrajectorySummaries map[string]struct {
			Annotations struct {
				Muted bool `json:"muted"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal list response failed: %v", err)
	}
	if !env.TrajectorySummaries[cid].Annotations.Muted {
		t.Fatalf("expected annotations.muted=true in GetAllCascadeTrajectories response")
	}

	// 5. POST muted: false unmutes cleanly
	unReq := httptest.NewRequest(http.MethodPost, "/gateway/cascade/mute", strings.NewReader(`{"cascadeId":"`+cid+`","muted":false}`))
	unRec := httptest.NewRecorder()
	p.ServeHTTP(unRec, unReq)
	if unRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on unmute, got %d: %s", unRec.Code, unRec.Body.String())
	}
	if IsCascadeMuted(cid) {
		t.Fatalf("expected %s to be unmuted", cid)
	}
}
