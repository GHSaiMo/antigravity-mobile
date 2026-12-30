package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"antigravity-mobile/internal/testutil"
)

func TestCustomSTTAndPlugins_UTF8SafeTruncation(t *testing.T) {
	// 1. extractSTTErrorDetail: multi-byte CJK error snippet > 200 bytes stays valid UTF-8.
	cjkBody := []byte(strings.Repeat("语音转写服务暂时不可用，请稍后重试。", 20))
	detail := extractSTTErrorDetail(cjkBody, http.StatusBadGateway)
	if !utf8.ValidString(detail) {
		t.Fatalf("extractSTTErrorDetail produced invalid UTF-8: %q", detail)
	}
	if !strings.HasPrefix(detail, "HTTP 502: ") {
		t.Fatalf("unexpected prefix: %q", detail)
	}
	if len(strings.TrimPrefix(detail, "HTTP 502: ")) > 200 {
		t.Fatalf("snippet exceeded 200 bytes: len=%d", len(strings.TrimPrefix(detail, "HTTP 502: ")))
	}

	// 2. HandlePlugins: multi-byte hooksJson > 16 KiB stays valid UTF-8 after truncation.
	testutil.TempHome(t)
	bigHooks := `{"note":"` + strings.Repeat("插件钩子配置测试", 1000) + `"}`
	if len(bigHooks) <= 16*1024 {
		t.Fatalf("test hooksJson too short: %d", len(bigHooks))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetAllPlugins") {
			resp := map[string]interface{}{
				"plugins": []map[string]interface{}{
					{
						"id":        "utf8-plugin",
						"name":      "UTF8 Plugin",
						"hooksJson": bigHooks,
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	p := &Proxy{
		activePort:   port,
		activeScheme: "http",
		activeToken:  "csrf-tok",
		shortClient:  srv.Client(),
		mediumClient: srv.Client(),
		longClient:   srv.Client(),
		streamClient: srv.Client(),
		queueStopCh:  make(chan struct{}),
		schedStopCh:  make(chan struct{}),
	}
	t.Cleanup(func() {
		p.stopManagedQueueWatcher()
		p.stopScheduledPromptWatcher()
	})

	rec := httptest.NewRecorder()
	p.HandleGetPlugins(rec, httptest.NewRequest(http.MethodGet, "/gateway/plugins", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("HandleGetPlugins status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !utf8.Valid(rec.Body.Bytes()) {
		t.Fatal("HandlePlugins returned invalid UTF-8 JSON")
	}
	var parsed struct {
		Plugins []struct {
			ID        string `json:"id"`
			HooksJSON string `json:"hooksJson"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal plugins response: %v", err)
	}
	if len(parsed.Plugins) != 1 {
		t.Fatalf("expected 1 plugin, got %d", len(parsed.Plugins))
	}
	gotHooks := parsed.Plugins[0].HooksJSON
	if !utf8.ValidString(gotHooks) {
		t.Fatalf("hooksJson contains invalid UTF-8: %q", gotHooks)
	}
	if len(gotHooks) > 16*1024 {
		t.Fatalf("hooksJson exceeded 16 KiB: %d", len(gotHooks))
	}
}
