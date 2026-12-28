package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 真实实验里从 language_server 读到的队列条目 stepPayload：消息「排队消息C」，tags=["mgy-client:test-C"]。
const realQueuedStepPayload = "CA4gAyoPCgsIxbqh1gYQ0LnsARgEmgGQARIN5o6S6Zif5raI5oGvQxoPCg3mjpLpmJ/mtojmga9DIgBiKwoaCKgK4gEUZ2VtaW5pLTMuOC1mbGFzaC1sb3cSDQjgxQgQASiA0A+4AQFqKwoaCKgK4gEUZ2VtaW5pLTMuOC1mbGFzaC1sb3cSDQjgxQgQASiA0A+4AQGCARFtZ3ktY2xpZW50OnRlc3QtQw=="

func TestApplyClientMessageID(t *testing.T) {
	m := map[string]interface{}{}
	if !applyClientMessageID(m, "abc-123_X") {
		t.Fatal("valid id must be applied")
	}
	if m["clientMessageId"] != "abc-123_X" {
		t.Fatalf("clientMessageId = %v", m["clientMessageId"])
	}
	if _, hasTags := m["tags"]; hasTags {
		t.Fatalf("applyClientMessageID must never inject tags, got %v", m["tags"])
	}
	if applyClientMessageID(m, "abc-123_X") {
		t.Error("applying twice must be a no-op")
	}
	if !applyClientMessageID(m, "other") || m["clientMessageId"] != "other" {
		t.Errorf("must update clientMessageId: %v", m["clientMessageId"])
	}
	for _, bad := range []string{"", "   ", "has space", "a:b", strings.Repeat("x", 65), "中文"} {
		fresh := map[string]interface{}{}
		if applyClientMessageID(fresh, bad) || len(fresh) != 0 {
			t.Errorf("invalid id %q must be ignored", bad)
		}
	}
}

func TestExtractQueuedClientMessageID_RealPayload(t *testing.T) {
	pam := upstreamAgentMessage{ID: "m1", StepPayload: json.RawMessage(`"` + realQueuedStepPayload + `"`)}
	if got := extractQueuedClientMessageID(pam); got != "test-C" {
		t.Fatalf("got %q, want test-C", got)
	}
	if got := extractQueuedMessageText(pam); got != "排队消息C" {
		t.Errorf("text extraction regressed: %q", got)
	}
	// 通过 Payload.Case 形式携带同样有效
	viaCase := upstreamAgentMessage{Payload: &struct {
		Case  string          `json:"case"`
		Value json.RawMessage `json:"value"`
	}{Case: "stepPayload", Value: json.RawMessage(`"` + realQueuedStepPayload + `"`)}}
	if got := extractQueuedClientMessageID(viaCase); got != "test-C" {
		t.Errorf("via payload case: %q", got)
	}
}

func TestExtractQueuedClientMessageID_NoTagAndGarbage(t *testing.T) {
	for _, raw := range []string{``, `""`, `"not base64!!"`, `"AAAA"`, `123`, `{"x":1}`} {
		pam := upstreamAgentMessage{}
		if raw != "" {
			pam.StepPayload = json.RawMessage(raw)
		}
		if got := extractQueuedClientMessageID(pam); got != "" {
			t.Errorf("payload %s => %q, want empty", raw, got)
		}
	}
}

func TestParseAgentStateQueuedMessages_ExposesClientMessageID(t *testing.T) {
	state := &upstreamAgentStateUpdate{}
	state.Update.PendingAgentMessages = []upstreamAgentMessage{{
		ID:               "server-id-1",
		Sender:           "user",
		StepPayload:      json.RawMessage(`"` + realQueuedStepPayload + `"`),
		DeliveryStrategy: "MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE",
	}}
	items := parseAgentStateQueuedMessages(state)
	if len(items) != 1 || items[0].ID != "server-id-1" || items[0].ClientMessageID != "test-C" || items[0].Text != "排队消息C" {
		t.Fatalf("items = %+v", items)
	}
	data, _ := json.Marshal(items[0])
	if !strings.Contains(string(data), `"clientMessageId":"test-C"`) {
		t.Errorf("json = %s", data)
	}
}

func TestSendTagsQueuedMessagesWithClientID(t *testing.T) {
	var calls int32
	var sent map[string]interface{}
	p := newSlashTestProxy(t, &calls, &sent)

	rec := doSend(p, `{"cascadeId":"c1","items":[{"text":"排队"}],"deliveryStrategy":2}`, map[string]string{"X-Client-Message-Id": "0b8f-uuid"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if _, has := sent["tags"]; has {
		t.Fatalf("queued message must not inject mgy-client tags, got %v", sent["tags"])
	}
	if sent["clientMessageId"] != "0b8f-uuid" {
		t.Fatalf("message must carry native clientMessageId, got %v", sent["clientMessageId"])
	}

	// 普通非排队消息同样注入原生 clientMessageId（但不打 tags）
	sent = nil
	rec = doSend(p, `{"cascadeId":"c1","items":[{"text":"立即发送"}]}`, map[string]string{"X-Client-Message-Id": "immediate-uuid-1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if sent["clientMessageId"] != "immediate-uuid-1" {
		t.Fatalf("immediate message must carry native clientMessageId, got %v", sent["clientMessageId"])
	}
	if _, has := sent["tags"]; has {
		t.Errorf("immediate message must not carry queue tags, got %v", sent["tags"])
	}

	// 没有 client id：不打标签
	sent = nil
	doSend(p, `{"cascadeId":"c1","items":[{"text":"排队2"}],"deliveryStrategy":2}`, nil)
	if _, has := sent["tags"]; has {
		t.Errorf("no client id => no tag, got %v", sent["tags"])
	}
	if _, has := sent["clientMessageId"]; has {
		t.Errorf("no client id => no clientMessageId, got %v", sent["clientMessageId"])
	}
	// 非法 client id（例如带冒号）：忽略，消息照常发送
	sent = nil
	rec = doSend(p, `{"cascadeId":"c1","items":[{"text":"排队3"}],"deliveryStrategy":2}`, map[string]string{"X-Client-Message-Id": "bad:id"})
	if rec.Code != http.StatusOK {
		t.Fatalf("invalid id must not fail the send: %d", rec.Code)
	}
	if _, has := sent["tags"]; has {
		t.Errorf("invalid id must not be tagged, got %v", sent["tags"])
	}
	if _, has := sent["clientMessageId"]; has {
		t.Errorf("invalid id must not set clientMessageId, got %v", sent["clientMessageId"])
	}
}

func TestSanitizeUpstreamProxyHeaders_PreservesNativeAndStripsPrivate(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://127.0.0.1:43210/exa.language_server_pb.LanguageServerService/GetUserStatus", nil)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("X-Antigravity-Csrf-Token", "keep-native-csrf")
	req.Header.Set("X-Antigravity-Model", "strip-model")
	req.Header.Set("X-Mgy-Lang", "zh-CN")
	req.Header.Set("X-Hub-Node", "node-1")
	req.Header.Set("X-Forwarded-For", "198.51.100.2")
	req.Header.Set("CF-IPCountry", "US")
	req.Header.Set("Authorization", "Bearer gw-tok")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36")
	req.Header.Set("Origin", "https://r-test.multigravity.app")
	req.Header.Set("Referer", "https://r-test.multigravity.app/desk")
	req.AddCookie(&http.Cookie{Name: "agy_session", Value: "drop"})
	req.AddCookie(&http.Cookie{Name: "mgy_auth", Value: "drop"})
	req.AddCookie(&http.Cookie{Name: "csrfToken", Value: "keep"})

	sanitizeUpstreamProxyHeaders(req, "https://127.0.0.1:43210")

	if got := req.Header.Get("X-Antigravity-Csrf-Token"); got != "keep-native-csrf" {
		t.Errorf("X-Antigravity-Csrf-Token should be preserved, got %q", got)
	}
	if got := req.Header.Get("User-Agent"); !strings.HasPrefix(got, "Mozilla/5.0") {
		t.Errorf("standard desktop browser User-Agent should be preserved, got %q", got)
	}
	for _, k := range []string{"X-Antigravity-Model", "X-Mgy-Lang", "X-Hub-Node", "CF-IPCountry", "Authorization"} {
		if v := req.Header.Get(k); v != "" {
			t.Errorf("private header %s leaked: %q", k, v)
		}
	}
	xff, hasXFFKey := req.Header["X-Forwarded-For"]
	if !hasXFFKey || xff != nil {
		t.Errorf("X-Forwarded-For must be explicit nil entry to stop ReverseProxy re-injection, got exists=%v val=%v", hasXFFKey, xff)
	}
	if req.Header.Get("Origin") != "https://127.0.0.1:43210" {
		t.Errorf("Origin = %q", req.Header.Get("Origin"))
	}
	if req.Header.Get("Referer") != "https://127.0.0.1:43210/exa.language_server_pb.LanguageServerService/GetUserStatus" {
		t.Errorf("Referer = %q", req.Header.Get("Referer"))
	}
	if c := req.Header.Get("Cookie"); c != "csrfToken=keep" {
		t.Errorf("Cookie = %q, want csrfToken=keep", c)
	}

	// Mobile client UAs (okhttp / CFNetwork / Multigravity) must be suppressed cleanly.
	for _, mobileUA := range []string{"okhttp/4.12.0", "Multigravity/1.3.6", "App/1 CFNetwork/1400"} {
		mReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:43210/", nil)
		mReq.Header.Set("User-Agent", mobileUA)
		sanitizeUpstreamProxyHeaders(mReq, "http://127.0.0.1:43210")
		if got := mReq.Header.Get("User-Agent"); got != "" {
			t.Errorf("mobile UA %q was not suppressed: %q", mobileUA, got)
		}
	}
}

func TestManagedQueueDispatch_OmitsPrivateModelHeader(t *testing.T) {
	var seenModelHdr string
	var seenBody map[string]interface{}
	var calls int32
	p := newContractMockProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			seenModelHdr = r.Header.Get("X-Antigravity-Model")
			_ = json.NewDecoder(r.Body).Decode(&seenBody)
			calls++
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})
	defer p.stopManagedQueueWatcher()

	cid := "cid-mq-hdr-clean"
	defer ClearManagedQueueStateForCascade(cid)
	entry := p.EnqueueManagedQueueItem(cid, "cmid-mq-1", "MODEL_PLACEHOLDER_M532", map[string]interface{}{
		"cascadeId":       cid,
		"items":           []interface{}{map[string]interface{}{"text": "hello queue"}},
		"clientMessageId": "cmid-mq-1",
	})
	payloadMap, targetModel := buildMergedDispatchPayload([]managedQueueEntry{{
		ID:              entry.ID,
		ClientMessageID: entry.ClientMessageID,
		TargetModel:     "MODEL_PLACEHOLDER_M532",
		Payload: map[string]interface{}{
			"cascadeId":       cid,
			"items":           []interface{}{map[string]interface{}{"text": "hello queue"}},
			"clientMessageId": "cmid-mq-1",
		},
	}})
	p.dispatchEntriesToUpstream(cid, []managedQueueEntry{{ID: entry.ID}}, payloadMap, targetModel, QueueModeMerge)

	if calls != 1 {
		t.Fatalf("expected 1 upstream SendUserCascadeMessage call, got %d", calls)
	}
	if seenModelHdr != "" {
		t.Fatalf("managed queue dispatch must not send X-Antigravity-Model header, got %q", seenModelHdr)
	}
	if _, hasTags := seenBody["tags"]; hasTags {
		t.Fatalf("managed queue dispatch must not inject tags, got %v", seenBody["tags"])
	}
	if seenBody["clientMessageId"] != "cmid-mq-1" {
		t.Fatalf("expected native clientMessageId preserved, got %v", seenBody["clientMessageId"])
	}
}

func TestBuildTrajectoryMessages_DeduplicatesDuplicateClientMessageIDs(t *testing.T) {
	rawStepsJSON := `[
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"first prompt"}],"clientMessageId":"opt_1798439618500"}},
		{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"first reply"}},
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"duplicate cid prompt"}],"clientMessageId":"opt_1798439618500"}},
		{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"items":[{"text":"distinct prompt"}],"clientMessageId":"opt_1798439999999"}}
	]`
	var steps []TrajectoryStep
	if err := json.Unmarshal([]byte(rawStepsJSON), &steps); err != nil {
		t.Fatalf("unmarshal steps: %v", err)
	}

	msgs, _ := buildTrajectoryMessages(steps)
	if len(msgs) != 4 {
		t.Fatalf("expected 4 messages, got %d: %+v", len(msgs), msgs)
	}
	if msgs[0].ClientMessageID != "opt_1798439618500" {
		t.Fatalf("first user step must keep ClientMessageID, got %q", msgs[0].ClientMessageID)
	}
	if msgs[2].ClientMessageID != "" {
		t.Fatalf("duplicate user step must clear ClientMessageID so mobile LazyColumn keys cannot collide, got %q", msgs[2].ClientMessageID)
	}
	if msgs[2].ID != "step-2" {
		t.Fatalf("duplicate user step must retain unique step ID, got %q", msgs[2].ID)
	}
	if msgs[3].ClientMessageID != "opt_1798439999999" {
		t.Fatalf("distinct user step must keep ClientMessageID, got %q", msgs[3].ClientMessageID)
	}

	// Incremental re-parse from checkpoints must also keep the exact same deduplication invariant.
	hashes := computeStepHashesIncremental(steps[:3], nil, 0)
	_, _, cache := buildTrajectoryMessagesIncremental("cid-dup-check", steps[:3], hashes, nil)
	hashesFull := computeStepHashesIncremental(steps, hashes, 3)
	incMsgs, _, _ := buildTrajectoryMessagesIncremental("cid-dup-check", steps, hashesFull, cache)
	if len(incMsgs) != 4 {
		t.Fatalf("expected 4 incremental messages, got %d", len(incMsgs))
	}
	if incMsgs[0].ClientMessageID != "opt_1798439618500" || incMsgs[2].ClientMessageID != "" || incMsgs[3].ClientMessageID != "opt_1798439999999" {
		t.Fatalf("unexpected incremental ClientMessageIDs: [0]=%q [2]=%q [3]=%q", incMsgs[0].ClientMessageID, incMsgs[2].ClientMessageID, incMsgs[3].ClientMessageID)
	}
}
