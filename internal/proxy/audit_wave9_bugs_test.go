package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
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

func TestScheduledPrompts_BusyDeferSkipsRedundantPersistAndConcurrentUpdateRaceFree(t *testing.T) {
	p, _ := newScheduledTestProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	})
	baseNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	setScheduledPromptNow(func() time.Time { return baseNow })

	cid := "33333333-4444-5555-6666-777777777701"
	createRaw, _ := json.Marshal(map[string]interface{}{
		"cascadeId":   cid,
		"deliverAtMs": baseNow.Add(10 * time.Minute).UnixMilli(),
		"text":        "Initial scheduled text",
	})
	rec := httptest.NewRecorder()
	p.HandleScheduledPrompts(rec, httptest.NewRequest(http.MethodPost, "/gateway/scheduled-prompts", bytes.NewReader(createRaw)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Item ScheduledPromptItem `json:"item"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// First busy defer persists LastBusyObserved=true (advances seq by 1).
	setScheduledPromptNow(func() time.Time { return baseNow.Add(11 * time.Minute) })
	p.deferScheduledEntry(cid, created.Item.ID, 5*time.Second, true, false, "", "")
	schedPromptMu.RLock()
	seqAfterFirstBusy := schedPromptPersistSeq
	schedPromptMu.RUnlock()

	// Subsequent routine busy defers within grace window must NOT bump persist seq or rewrite disk.
	setScheduledPromptNow(func() time.Time { return baseNow.Add(11*time.Minute + 5*time.Second) })
	p.deferScheduledEntry(cid, created.Item.ID, 5*time.Second, true, false, "", "")
	p.deferScheduledEntry(cid, created.Item.ID, 5*time.Second, true, false, "", "")
	schedPromptMu.RLock()
	seqAfterRepeatBusy := schedPromptPersistSeq
	schedPromptMu.RUnlock()
	if seqAfterRepeatBusy != seqAfterFirstBusy {
		t.Fatalf("routine repeat busy defer persisted unnecessarily: seq %d -> %d", seqAfterFirstBusy, seqAfterRepeatBusy)
	}

	// Concurrent PUT updates while off-lock persistence marshals snapshots must be data-race free.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			upd, _ := json.Marshal(map[string]interface{}{
				"text":  "Concurrent update " + strconv.Itoa(idx),
				"model": "gemini-4-neon-high",
			})
			rr := httptest.NewRecorder()
			p.HandleScheduledPrompts(rr, httptest.NewRequest(http.MethodPut, "/gateway/scheduled-prompts/"+created.Item.ID, bytes.NewReader(upd)))
		}()
	}
	wg.Wait()
}

func TestFallbackUpstreamHTTPClient_LoopbackOnlyAndBoundedTimeout(t *testing.T) {
	if fallbackUpstreamHTTPClient == nil || fallbackUpstreamHTTPClient.Timeout <= 0 {
		t.Fatalf("expected bounded fallbackUpstreamHTTPClient timeout, got %+v", fallbackUpstreamHTTPClient)
	}
	p := &Proxy{}
	if c := p.trajectoryHTTPClient(); c != fallbackUpstreamHTTPClient {
		t.Fatalf("expected zero-value Proxy.trajectoryHTTPClient to use fallbackUpstreamHTTPClient, got %p", c)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://198.51.100.1:80/", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := fallbackUpstreamHTTPClient.Do(req)
	if resp != nil {
		resp.Body.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "refusing loopback-only") {
		t.Fatalf("expected fallbackUpstreamHTTPClient to refuse non-loopback dial, got err=%v", err)
	}
}

