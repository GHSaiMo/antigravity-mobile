package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestIsTitleTargetNotFoundResponse(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   bool
	}{
		{
			name:   "connect not_found trajectory not found on disk",
			status: http.StatusNotFound,
			body:   `{"code":"not_found","message":"not_found: trajectory 19661c4b-380f-41f8-82f2-b23d3542dd1e not found on disk (error ID: 96bef74b63ed48a5a09c361bd05a16f5)"}`,
			want:   true,
		},
		{
			name:   "plain not found on disk message",
			status: http.StatusNotFound,
			body:   `trajectory abc not found on disk`,
			want:   true,
		},
		{
			name:   "plain 404 route missing must not permanently skip",
			status: http.StatusNotFound,
			body:   `404 page not found`,
			want:   false,
		},
		{
			name:   "unimplemented rpc must not permanently skip",
			status: http.StatusNotFound,
			body:   `{"code":"unimplemented","message":"method not implemented"}`,
			want:   false,
		},
		{
			name:   "500 internal error must not permanently skip",
			status: http.StatusInternalServerError,
			body:   `{"code":"internal","message":"transient failure"}`,
			want:   false,
		},
		{
			name:   "200 ok is not not_found",
			status: http.StatusOK,
			body:   `{}`,
			want:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := isTitleTargetNotFoundResponse(tc.status, []byte(tc.body))
			if got != tc.want {
				t.Fatalf("isTitleTargetNotFoundResponse(%d, %q) = %v, want %v", tc.status, tc.body, got, tc.want)
			}
		})
	}
}

func TestTitleTranslator_SkipsPermanentlyOnUpstreamNotFound(t *testing.T) {
	testutil.TempHome(t)
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())

	const (
		cidMissing   = "19661c4b-380f-41f8-82f2-b23d3542dd1e"
		cidValid     = "29661c4b-380f-41f8-82f2-b23d3542dd1f"
		cidTransient = "39661c4b-380f-41f8-82f2-b23d3542dd20"
	)

	var (
		mu             sync.Mutex
		updateCalls    = make(map[string]int)
		updatedTitles  = make(map[string]string)
		translateCalls int
	)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/UpdateConversationAnnotations") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
			return
		}
		var body struct {
			CascadeIDs  []string `json:"cascadeIds"`
			Annotations struct {
				Title string `json:"title"`
			} `json:"annotations"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		cid := ""
		if len(body.CascadeIDs) > 0 {
			cid = body.CascadeIDs[0]
		}
		mu.Lock()
		updateCalls[cid]++
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch cid {
		case cidMissing:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"not_found","message":"not_found: trajectory 19661c4b-380f-41f8-82f2-b23d3542dd1e not found on disk"}`))
			return
		case cidTransient:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"code":"internal","message":"temporary storage error"}`))
			return
		}
		mu.Lock()
		updatedTitles[cid] = body.Annotations.Title
		mu.Unlock()
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(upstream.Close)

	_, portStr, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	p := NewProxy(inspector.NewInspector(time.Second))
	p.shortClient = upstream.Client()
	p.mediumClient = upstream.Client()
	p.activePort = port
	p.activeToken = "tok"
	t.Cleanup(p.Shutdown)

	// Enable title translation via prefs handler with explicit builtin engine.
	enableReq := httptest.NewRequest(http.MethodPost, "/gateway/ai-assist/prefs",
		strings.NewReader(`{"engineMode":"builtin","titleTranslateEnabled":true,"titleTranslateLang":"zh-Hans","titleTranslateLangName":"Simplified Chinese"}`))
	enableRec := httptest.NewRecorder()
	p.HandleAIAssistPrefs(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("enable prefs status = %d: %s", enableRec.Code, enableRec.Body.String())
	}

	// Verify writeUpstreamConversationTitle wraps 404 not_found with errTitleTargetNotFound,
	// while HTTP 500 does not match errTitleTargetNotFound.
	if err := p.writeUpstreamConversationTitle(context.Background(), cidMissing, "缺失会话"); !errors.Is(err, errTitleTargetNotFound) {
		t.Fatalf("expected errTitleTargetNotFound for 404 not_found, got %v", err)
	}
	if err := p.writeUpstreamConversationTitle(context.Background(), cidTransient, "临时错误会话"); err == nil || errors.Is(err, errTitleTargetNotFound) {
		t.Fatalf("expected non-not_found error for 500, got %v", err)
	}
	mu.Lock()
	updateCalls[cidMissing] = 0
	updateCalls[cidTransient] = 0
	mu.Unlock()

	p.lsModelResponseHook = func(ctx context.Context, prompt, modelEnum string) (string, error) {
		mu.Lock()
		translateCalls++
		mu.Unlock()
		if strings.Contains(prompt, "Input JSON:") {
			return `{"1":"修复配额刷新","2":"优化本地缓存"}`, nil
		}
		return "临时错误重试标题", nil
	}

	oldDebounce := titleTranslateDebounce
	titleTranslateDebounce = 15 * time.Millisecond
	t.Cleanup(func() { titleTranslateDebounce = oldDebounce })

	// 1. Batch with missing (404 not_found) + valid (200 OK):
	//    missing must be permanently marked handled and NOT fail the batch.
	cands := []titleCandidate{
		{CascadeID: cidMissing, SourceTitle: "Fix Quota Refresh Issue", CurrentTitle: "Fix Quota Refresh Issue", LastModTime: time.Now()},
		{CascadeID: cidValid, SourceTitle: "Optimize Local Cache Layer", CurrentTitle: "Optimize Local Cache Layer", LastModTime: time.Now()},
	}
	translated, failed, err := p.translateAndApplyCandidatesWithSnapshot(context.Background(), cands, "zh-Hans", "Simplified Chinese", p.translationSnapshot())
	if err != nil {
		t.Fatalf("expected nil batch error when only not_found skipped, got %v", err)
	}
	if translated != 1 || failed != 0 {
		t.Fatalf("got translated=%d failed=%d, want translated=1 failed=0", translated, failed)
	}

	p.titleTranslator.mu.Lock()
	handledMissing := p.titleTranslator.handled[cidMissing]
	_, backedOffMissing := p.titleTranslator.failBackoff[cidMissing]
	p.titleTranslator.mu.Unlock()
	if !handledMissing {
		t.Fatalf("expected %s to be marked permanently handled after 404 not_found", cidMissing)
	}
	if backedOffMissing {
		t.Fatalf("expected %s not to sit in temporary failBackoff after 404 not_found", cidMissing)
	}

	// Re-observing the same summaries must NOT re-enqueue or call the LLM again.
	futureStr := time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339Nano)
	p.MaybeAutoTranslateSummaries(map[string]map[string]interface{}{
		cidMissing: {
			"summary":          "Fix Quota Refresh Issue",
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
		cidValid: {
			"summary":          "Optimize Local Cache Layer",
			"createdTime":      futureStr,
			"lastModifiedTime": futureStr,
		},
	})
	time.Sleep(60 * time.Millisecond)

	mu.Lock()
	gotTranslateCalls := translateCalls
	gotMissingUpdates := updateCalls[cidMissing]
	gotValidTitle := updatedTitles[cidValid]
	mu.Unlock()

	if gotTranslateCalls != 1 {
		t.Fatalf("expected exactly 1 translation LLM call (no re-enqueue), got %d", gotTranslateCalls)
	}
	if gotMissingUpdates != 1 {
		t.Fatalf("expected exactly 1 UpdateConversationAnnotations attempt for missing trajectory, got %d", gotMissingUpdates)
	}
	if gotValidTitle != "优化本地缓存" {
		t.Fatalf("expected valid trajectory title to be updated, got %q", gotValidTitle)
	}

	// 2. Transient HTTP 500 must still count as failed and enter failBackoff (NOT permanently handled).
	transCand := []titleCandidate{
		{CascadeID: cidTransient, SourceTitle: "Transient Failure Session", CurrentTitle: "Transient Failure Session", LastModTime: time.Now()},
	}
	trTranslated, trFailed, trErr := p.translateAndApplyCandidatesWithSnapshot(context.Background(), transCand, "zh-Hans", "Simplified Chinese", p.translationSnapshot())
	if trErr == nil || trTranslated != 0 || trFailed != 1 {
		t.Fatalf("transient 500: got translated=%d failed=%d err=%v, want 0/1/non-nil", trTranslated, trFailed, trErr)
	}
	p.titleTranslator.mu.Lock()
	handledTransient := p.titleTranslator.handled[cidTransient]
	_, backedOffTransient := p.titleTranslator.failBackoff[cidTransient]
	p.titleTranslator.mu.Unlock()
	if handledTransient || !backedOffTransient {
		t.Fatalf("transient 500: handled=%v backedOff=%v, want false/true", handledTransient, backedOffTransient)
	}
}
