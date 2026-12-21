package pushrelay

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestAPNsWatchOSTopicSuffixWhitelist(t *testing.T) {
	_, pemStr := generateTestP8Key(t)

	var mu sync.Mutex
	var gotTopics []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotTopics = append(gotTopics, r.Header.Get("apns-topic"))
		mu.Unlock()
		w.Header().Set("apns-id", "watch-ok")
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	srv, err := NewServer(Config{
		APNs: APNsConfig{
			PrivateKeyPEM:  pemStr,
			KeyID:          "KEY1234567",
			TeamID:         "TEAM123456",
			BundleID:       "com.ghsaimo.antigravity",
			ProdBaseURL:    upstream.URL,
			SandboxBaseURL: upstream.URL,
		},
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	// 1. Allowed watchOS alert suffix -> com.ghsaimo.antigravity.watchkitapp
	watchAlertBody, _ := json.Marshal(map[string]any{
		"device_token": sampleHexToken("ab"),
		"env":          "production",
		"topic_suffix": ".watchkitapp",
		"title":        "Watch Approval",
		"body":         "Allow command?",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/push/alert", bytes.NewReader(watchAlertBody))
	req.RemoteAddr = "203.0.113.10:12345"
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("watchOS alert status = %d, want 200, body=%s", rec.Code, rec.Body.String())
	}

	// 2. Allowed watchOS background suffix
	watchBGBody, _ := json.Marshal(map[string]any{
		"device_token": sampleHexToken("cd"),
		"env":          "production",
		"topic_suffix": ".watchkitapp",
		"action":       "dismiss_approval",
		"cascade_id":   "cas-1",
	})
	recBG := httptest.NewRecorder()
	reqBG := httptest.NewRequest(http.MethodPost, "/v1/push/background", bytes.NewReader(watchBGBody))
	reqBG.RemoteAddr = "203.0.113.10:12345"
	srv.ServeHTTP(recBG, reqBG)
	if recBG.Code != http.StatusOK {
		t.Fatalf("watchOS background status = %d, want 200, body=%s", recBG.Code, recBG.Body.String())
	}

	// 3. Disallowed topic_suffix must be rejected with 400 (never allow arbitrary topic injection)
	for _, bad := range []string{".evil", "com.other.app", ".watchkitapp.extra", ".voip"} {
		badBody, _ := json.Marshal(map[string]any{
			"device_token": sampleHexToken("ef"),
			"env":          "production",
			"topic_suffix": bad,
			"title":        "Nope",
			"body":         "Nope",
		})
		recBad := httptest.NewRecorder()
		reqBad := httptest.NewRequest(http.MethodPost, "/v1/push/alert", bytes.NewReader(badBody))
		reqBad.RemoteAddr = "203.0.113.10:12345"
		srv.ServeHTTP(recBad, reqBad)
		if recBad.Code != http.StatusBadRequest {
			t.Errorf("bad suffix %q status = %d, want 400", bad, recBad.Code)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(gotTopics) != 2 {
		t.Fatalf("expected 2 upstream APNs calls, got %d", len(gotTopics))
	}
	for i, topic := range gotTopics {
		if topic != "com.ghsaimo.antigravity.watchkitapp" {
			t.Errorf("upstream[%d] apns-topic = %q, want com.ghsaimo.antigravity.watchkitapp", i, topic)
		}
	}
}
