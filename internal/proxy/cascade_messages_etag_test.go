package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestCascadeMessagesETagAnd304(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cascade-etag-test"
	var version atomic.Int32
	version.Store(1)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		v := version.Load()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			steps := `{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"hello"}]}},` +
				`{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"world"}}`
			if v == 2 {
				steps += `,{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"updated"}}`
			}
			w.Write([]byte(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","summary":"etag","steps":[` + steps + `]}}`))
		default:
			w.Write([]byte("{}"))
		}
	}))
	defer upstream.Close()
	defer ClearTrajectoryCache(cid)

	port := upstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          1001,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	// 1. Initial GET returns 200 with strong ETag
	req1 := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=15", nil)
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 on initial fetch, got %d", rec1.Code)
	}
	etag1 := rec1.Header().Get("ETag")
	if !strings.HasPrefix(etag1, `"mgy-`) {
		t.Fatalf("expected quoted mgy ETag, got %q", etag1)
	}

	// 2. Subsequent GET with matching strong ETag OR Cloudflare weak W/"..." ETag returns 304 with 0-byte body
	for _, hdr := range []string{etag1, "W/" + etag1} {
		req2 := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=15", nil)
		req2.Header.Set("If-None-Match", hdr)
		rec2 := httptest.NewRecorder()
		p.ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusNotModified {
			t.Fatalf("expected 304 for If-None-Match %q, got %d", hdr, rec2.Code)
		}
		if rec2.Body.Len() != 0 {
			t.Fatalf("expected empty body on 304, got %d bytes", rec2.Body.Len())
		}
	}

	// 3. Trajectory advances -> must return 200 with updated ETag
	version.Store(2)
	ClearTrajectoryCache(cid)
	req3 := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=15", nil)
	req3.Header.Set("If-None-Match", "W/"+etag1)
	rec3 := httptest.NewRecorder()
	p.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 after trajectory update, got %d", rec3.Code)
	}
	etag2 := rec3.Header().Get("ETag")
	if etag2 == "" || etag2 == etag1 {
		t.Fatalf("expected changed ETag after trajectory update, got %q vs %q", etag2, etag1)
	}
}

func TestCascadeMessagesFieldsMetaAnd304(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cascade-meta-test"

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(`{
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectory": {
					"cascadeId": "` + cid + `",
					"summary": "Meta Test Session",
					"steps": [
						{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","metadata":{"createdAt":"2026-12-01T10:00:00Z"},"userInput":{"items":[{"text":"hello meta"}]}},
						{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","metadata":{"createdAt":"2026-12-01T10:01:00Z"},"plannerResponse":{"response":"very heavy response payload"}}
					]
				}
			}`))
			return
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer upstream.Close()
	defer ClearTrajectoryCache(cid)

	port := upstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          1002,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&fields=meta", nil)
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	bodyStr := rec.Body.String()
	for _, forbidden := range []string{`"messages"`, `"cascadeConfigRaw"`, `"runningTasks"`, `"subagents"`} {
		if strings.Contains(bodyStr, forbidden) {
			t.Errorf("fields=meta response must omit %s, got: %s", forbidden, bodyStr)
		}
	}
	var meta CascadeMessagesMetaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	if meta.Status != "CASCADE_RUN_STATUS_IDLE" || meta.Title != "Meta Test Session" || meta.TotalSteps != 2 || meta.LastModifiedTime == "" {
		t.Fatalf("unexpected meta fields: %+v", meta)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag on fields=meta")
	}

	req304 := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&fields=meta", nil)
	req304.Header.Set("If-None-Match", "W/"+etag)
	rec304 := httptest.NewRecorder()
	p.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("expected 304 empty body on fields=meta If-None-Match, got %d (%d bytes)", rec304.Code, rec304.Body.Len())
	}
}

func TestCascadeMessagesIncrementalLastMessageIDAnchorReset(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cascade-incremental-anchor-test"

	var sb strings.Builder
	sb.WriteString(`{"status":"CASCADE_RUN_STATUS_IDLE","trajectory":{"cascadeId":"` + cid + `","summary":"anchor","steps":[`)
	for i := 0; i < 20; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		if i%2 == 0 {
			sb.WriteString(`{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"msg-`)
			sb.WriteString(strings.Repeat("x", i+1))
			sb.WriteString(`"}]}}`)
		} else {
			sb.WriteString(`{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"reply-`)
			sb.WriteString(strings.Repeat("y", i+1))
			sb.WriteString(`"}}`)
		}
	}
	sb.WriteString(`]}}`)
	trajBody := sb.String()

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
			_, _ = w.Write([]byte(trajBody))
			return
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer upstream.Close()
	defer ClearTrajectoryCache(cid)

	port := upstream.Listener.Addr().(*net.TCPAddr).Port
	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          1003,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})

	// Seed full history epoch from initial fetch.
	initReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=50", nil)
	initRec := httptest.NewRecorder()
	p.ServeHTTP(initRec, initReq)
	if initRec.Code != http.StatusOK {
		t.Fatalf("init status=%d body=%s", initRec.Code, initRec.Body.String())
	}
	var initResp CascadeMessagesResponse
	if err := json.Unmarshal(initRec.Body.Bytes(), &initResp); err != nil {
		t.Fatalf("decode init: %v", err)
	}
	if initResp.TotalMessages != 20 || initResp.HistoryEpoch == "" {
		t.Fatalf("expected 20 messages and non-empty epoch, got total=%d epoch=%q", initResp.TotalMessages, initResp.HistoryEpoch)
	}

	// 1. Valid tail anchor (client holds [0..10), ending at AllMessages[9].ID == "step-9") -> incremental=true, truncated=false.
	okReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=5&afterOffset=10&knownEpoch="+initResp.HistoryEpoch+"&lastMessageId=step-9", nil)
	okRec := httptest.NewRecorder()
	p.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("okReq status=%d", okRec.Code)
	}
	var okResp CascadeMessagesResponse
	if err := json.Unmarshal(okRec.Body.Bytes(), &okResp); err != nil {
		t.Fatalf("decode okResp: %v", err)
	}
	if !okResp.Incremental || okResp.Truncated || okResp.DeltaFromOffset != 8 || len(okResp.Messages) != 12 {
		t.Fatalf("expected incremental delta from offset 8 (12 msgs), got inc=%v trunc=%v deltaFrom=%d len=%d", okResp.Incremental, okResp.Truncated, okResp.DeltaFromOffset, len(okResp.Messages))
	}

	// 2. Drifted/gapped client cache (claims 10 msgs ending at "step-19", while AllMessages[9] is "step-9") -> truncated=true clean tail reset!
	badReq := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cid+"&limit=5&afterOffset=10&knownEpoch="+initResp.HistoryEpoch+"&lastMessageId=step-19", nil)
	badRec := httptest.NewRecorder()
	p.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusOK {
		t.Fatalf("badReq status=%d", badRec.Code)
	}
	var badResp CascadeMessagesResponse
	if err := json.Unmarshal(badRec.Body.Bytes(), &badResp); err != nil {
		t.Fatalf("decode badResp: %v", err)
	}
	if !badResp.Truncated || badResp.Incremental || !badResp.HasMore || badResp.NextOffset != 15 || len(badResp.Messages) != 5 {
		t.Fatalf("expected truncated clean tail reset (5 msgs, nextOffset=15), got inc=%v trunc=%v hasMore=%v nextOffset=%d len=%d", badResp.Incremental, badResp.Truncated, badResp.HasMore, badResp.NextOffset, len(badResp.Messages))
	}
}
