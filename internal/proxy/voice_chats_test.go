package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMergeVoiceChatsIntoDetails_PureSpokenCallNoTrajectorySteps(t *testing.T) {
	details := &TrajectoryDetails{
		CascadeID:   "cid-pure-voice",
		Title:       "未命名会话",
		AllMessages: nil,
	}
	chats := []upstreamVoiceChat{
		{
			StartedAt: "2026-12-10T08:18:00Z",
			StoppedAt: "2026-12-10T08:19:28Z",
			Summary:   "讨论登录接口超时排查思路，确认需要增加退避重试。",
			SummaryPoints: []string{
				"超时阈值建议从 3s 调至 15s",
				"补充 2 次指数退避重试",
			},
			SummaryPending: false,
			Lines: []upstreamVoiceChatLine{
				{Role: "ROLE_USER", Text: "登录接口偶尔超时怎么处理比较稳妥", Time: "2026-12-10T08:18:05Z"},
				{Role: "ROLE_VOICE", Text: "建议先把超时放到 15 秒，再加两次指数退避重试。", Time: "2026-12-10T08:18:18Z"},
			},
		},
	}

	merged := mergeVoiceChatsIntoDetails(details, chats)
	if !merged {
		t.Fatalf("expected mergeVoiceChatsIntoDetails to report change")
	}
	if len(details.AllMessages) != 1 {
		t.Fatalf("expected 1 synthesized voice message, got %d", len(details.AllMessages))
	}
	msg := details.AllMessages[0]
	if msg.Type != "user" || msg.Role != "user" {
		t.Fatalf("expected user message, got type=%q role=%q", msg.Type, msg.Role)
	}
	if !strings.HasPrefix(msg.ID, "voice-chat-") {
		t.Fatalf("expected voice-chat-* ID, got %q", msg.ID)
	}
	if msg.VoiceChat == nil {
		t.Fatalf("expected VoiceChat payload to be populated")
	}
	if msg.VoiceChat.DurationSec != 88 {
		t.Fatalf("expected DurationSec=88, got %d", msg.VoiceChat.DurationSec)
	}
	if len(msg.VoiceChat.Lines) != 2 || msg.VoiceChat.Lines[0].Role != "user" || msg.VoiceChat.Lines[1].Role != "ai" {
		t.Fatalf("unexpected voice lines: %+v", msg.VoiceChat.Lines)
	}
	if !strings.Contains(msg.Text, "<voice_call_context>") || !strings.Contains(msg.Text, "voice: 建议先把超时放到 15 秒") {
		t.Fatalf("expected clean fallback text for older clients, got %q", msg.Text)
	}
	if len(details.TurnOutline) != 1 || !details.TurnOutline[0].IsVoiceTurn {
		t.Fatalf("expected TurnOutline to mark voice turn, got %+v", details.TurnOutline)
	}
	if details.Title == "未命名会话" || !strings.Contains(details.Title, "讨论登录接口超时") {
		t.Fatalf("expected untitled session title fallback from voice summary, got %q", details.Title)
	}
}

func TestMergeVoiceChatsIntoDetails_ReplacesRedundantVoiceTurnsAndPreservesWork(t *testing.T) {
	step0, step1, step2, step3, step4 := 0, 1, 2, 3, 4
	details := &TrajectoryDetails{
		CascadeID: "cid-handoff",
		Title:     "修复登录接口超时",
		AllMessages: []CascadeMessageItem{
			{
				ID:          "step-0",
				Type:        "user",
				Role:        "user",
				Text:        "<voice_instructions>internal</voice_instructions><talker_agent_context>user: 帮我看 auth_handler.go</talker_agent_context>",
				Content:     "<voice_instructions>internal</voice_instructions><talker_agent_context>user: 帮我看 auth_handler.go</talker_agent_context>",
				StepIndex:   &step0,
				Timestamp:   "2026-12-10T08:18:10Z",
				isVoiceTurn: true,
			},
			{
				ID:        "tools-1",
				Type:      "tools",
				Role:      "tools",
				StepIndex: &step1,
				ToolCount: 3,
				StartedAt: "2026-12-10T08:18:12Z",
				Timestamp: "2026-12-10T08:18:24Z",
			},
			{
				ID:         "step-2",
				Type:       "agent",
				Role:       "assistant",
				Text:       "已修复超时并补全重试，单测全绿。",
				Content:    "已修复超时并补全重试，单测全绿。",
				StepIndex:  &step2,
				Timestamp:  "2026-12-10T08:18:25Z",
				DurationMs: 12000,
			},
			{
				ID:          "step-3",
				Type:        "user",
				Role:        "user",
				Text:        "<voice_call_context>user: 再确认下 OAuth 刷新</voice_call_context>",
				Content:     "<voice_call_context>user: 再确认下 OAuth 刷新</voice_call_context>",
				StepIndex:   &step3,
				Timestamp:   "2026-12-10T08:19:02Z",
				isVoiceTurn: true,
			},
			{
				ID:        "step-4",
				Type:      "agent",
				Role:      "assistant",
				Text:      "OAuth 走独立 Client，无影响。",
				Content:   "OAuth 走独立 Client，无影响。",
				StepIndex: &step4,
				Timestamp: "2026-12-10T08:19:10Z",
			},
		},
	}

	chats := []upstreamVoiceChat{
		{
			StartedAt: "2026-12-10T08:18:00Z",
			StoppedAt: "2026-12-10T08:19:28Z",
			Summary:   "调整登录超时并确认不影响 OAuth 刷新。",
			Lines: []upstreamVoiceChatLine{
				{Role: "ROLE_USER", Text: "帮我看 auth_handler.go", Time: "2026-12-10T08:18:05Z"},
				{Role: "ROLE_VOICE", Text: "收到，马上改。", Time: "2026-12-10T08:18:10Z"},
				{Role: "ROLE_HANDOFF", Text: "handoff", Time: "2026-12-10T08:18:11Z"},
				{Role: "ROLE_VOICE", Text: "改好了且单测全绿。", Time: "2026-12-10T08:18:30Z"},
				{Role: "ROLE_USER", Text: "再确认下 OAuth 刷新", Time: "2026-12-10T08:19:00Z"},
			},
		},
	}

	mergeVoiceChatsIntoDetails(details, chats)
	if len(details.AllMessages) != 4 {
		t.Fatalf("expected 4 messages (1 merged voice bubble + tools + 2 agent replies, redundant voice_turn dropped), got %d: %+v", len(details.AllMessages), details.AllMessages)
	}
	if details.AllMessages[0].VoiceChat == nil {
		t.Fatalf("expected first message to be replaced with structured VoiceChat")
	}
	if details.AllMessages[1].Type != "tools" || details.AllMessages[2].Type != "agent" || details.AllMessages[3].Type != "agent" {
		t.Fatalf("expected executed tools & agent replies to remain intact")
	}
	hasWorkLine := false
	for _, ln := range details.AllMessages[0].VoiceChat.Lines {
		if ln.Role == "work" && strings.Contains(ln.Text, "已执行 3 项操作") {
			hasWorkLine = true
			break
		}
	}
	if !hasWorkLine {
		t.Fatalf("expected work milestone line interleaved in VoiceChat.Lines, got %+v", details.AllMessages[0].VoiceChat.Lines)
	}
}

func TestParseTrajectoryDetails_NotifyUserRenderedAsAgentMessage(t *testing.T) {
	raw := &upstreamTrajectoryResp{
		Status: "CASCADE_RUN_STATUS_IDLE",
	}
	raw.Trajectory.CascadeID = "cid-notify-user"
	raw.Trajectory.Steps = []TrajectoryStep{
		{
			Type:   "CORTEX_STEP_TYPE_USER_INPUT",
			Status: "CORTEX_STEP_STATUS_DONE",
			UserInput: &TrajectoryUserInput{
				UserResponse: "帮我检查部署脚本",
				Tags:         []string{"voice_turn"},
			},
		},
		{
			Type:   "CORTEX_STEP_TYPE_NOTIFY_USER",
			Status: "CORTEX_STEP_STATUS_DONE",
			NotifyUser: &struct {
				NotificationContent string   `json:"notificationContent,omitempty"`
				ReviewAbsoluteUris  []string `json:"reviewAbsoluteUris,omitempty"`
				IsBlocking          bool     `json:"isBlocking,omitempty"`
				ShouldAutoProceed   bool     `json:"shouldAutoProceed,omitempty"`
			}{
				NotificationContent: "部署脚本检查完成，未发现破坏性变更。",
			},
		},
	}

	details := (&Proxy{}).ParseTrajectoryDetails(raw)
	if len(details.AllMessages) != 2 {
		t.Fatalf("expected 2 messages (user + notifyUser agent), got %d", len(details.AllMessages))
	}
	if !details.AllMessages[0].isVoiceTurn {
		t.Fatalf("expected user message to carry internal isVoiceTurn=true")
	}
	if details.AllMessages[1].Type != "agent" || details.AllMessages[1].Role != "assistant" {
		t.Fatalf("expected NOTIFY_USER to parse as agent message, got %+v", details.AllMessages[1])
	}
	if !strings.Contains(details.AllMessages[1].Text, "部署脚本检查完成") {
		t.Fatalf("unexpected notifyUser text: %q", details.AllMessages[1].Text)
	}
}

func TestIsCachedTrajectoryFreshAgainstRawSummary_ZeroStepsInvalidates(t *testing.T) {
	now := time.Now()
	cached := &upstreamTrajectoryResp{
		Status:        "CASCADE_RUN_STATUS_IDLE",
		NumTotalSteps: 0,
	}
	rawSum := json.RawMessage(`{"status":"CASCADE_RUN_STATUS_IDLE","stepCount":4}`)
	if isCachedTrajectoryFreshAgainstRawSummary(rawSum, now, cached) {
		t.Fatalf("expected 0-step cached trajectory to invalidate when summary reports stepCount=4")
	}
}

func TestInspectVoiceServerFrame_ExtractsCascadeIDAndActivity(t *testing.T) {
	// SessionStatus: field 1 state=2 (0x08 0x02), field 6 cascade_id="cid-bound-99" (0x32 len bytes)
	cid := "cid-bound-99"
	statusPayload := append([]byte{0x08, 0x02, 0x32, byte(len(cid))}, []byte(cid)...)
	// VoiceServerMessage: field 2 status (0x12 len statusPayload)
	frame := append([]byte{0x12, byte(len(statusPayload))}, statusPayload...)

	gotCID, active := inspectVoiceServerFrame(frame)
	if gotCID != cid || !active {
		t.Fatalf("expected cid=%q active=true, got cid=%q active=%v", cid, gotCID, active)
	}

	// VoiceServerMessage: field 1 audio PCM only (0x0a 0x04 0x00 0x01 0x02 0x03) -> no dialogue activity
	audioOnly := []byte{0x0a, 0x04, 0x00, 0x01, 0x02, 0x03}
	gotCID2, active2 := inspectVoiceServerFrame(audioOnly)
	if gotCID2 != "" || active2 {
		t.Fatalf("expected audio-only frame to report no dialogue activity, got cid=%q active=%v", gotCID2, active2)
	}
}

func TestVoiceChatsFetchAndSummaryPendingHashUpdate(t *testing.T) {
	var pending atomic.Bool
	pending.Store(true)
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/voice/chats" {
			http.NotFound(w, r)
			return
		}
		resp := upstreamVoiceChatsResp{
			Chats: []upstreamVoiceChat{
				{
					StartedAt:      "2026-12-10T08:18:00Z",
					StoppedAt:      "2026-12-10T08:19:00Z",
					SummaryPending: pending.Load(),
					Lines: []upstreamVoiceChatLine{
						{Role: "ROLE_USER", Text: "查下线上日志", Time: "2026-12-10T08:18:02Z"},
					},
				},
			},
		}
		if !pending.Load() {
			resp.Chats[0].Summary = "已排查线上日志并定位超时根因。"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()

	u, _ := url.Parse(ts.URL)
	port, _ := strconv.Atoi(u.Port())
	p := &Proxy{shortClient: ts.Client()}
	cid := "cid-voice-fetch-test"
	ClearVoiceChatsCache(cid)
	defer ClearVoiceChatsCache(cid)

	chats1 := p.fetchUpstreamVoiceChats(context.Background(), cid, port, "tok", 0)
	if len(chats1) != 1 || !chats1[0].SummaryPending || !HasPendingVoiceSummary(cid) {
		t.Fatalf("expected initial pending summary, got %+v", chats1)
	}
	sig1 := p.voiceChatsSignature(cid)
	d1 := &TrajectoryDetails{CascadeID: cid}
	mergeVoiceChatsIntoDetails(d1, chats1)
	h1 := hashMessageItem(&d1.AllMessages[0])

	// Flip summaryPending -> false and verify both signature and message hash change for delta streams.
	pending.Store(false)
	ClearVoiceChatsCache(cid)
	chats2 := p.fetchUpstreamVoiceChats(context.Background(), cid, port, "tok", 0)
	if len(chats2) != 1 || chats2[0].SummaryPending || HasPendingVoiceSummary(cid) {
		t.Fatalf("expected settled summary, got %+v", chats2)
	}
	sig2 := p.voiceChatsSignature(cid)
	if sig1 == sig2 {
		t.Fatalf("expected voiceChatsSignature to change when summary finishes")
	}
	d2 := &TrajectoryDetails{CascadeID: cid}
	mergeVoiceChatsIntoDetails(d2, chats2)
	h2 := hashMessageItem(&d2.AllMessages[0])
	if h1 == h2 {
		t.Fatalf("expected hashMessageItem to change when VoiceChat summary settles")
	}
}
