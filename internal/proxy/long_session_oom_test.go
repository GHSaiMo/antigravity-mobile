package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"antigravity-mobile/internal/testutil"
)

func buildSyntheticLongTrajectorySteps(numTools int, outputBytesPerTool int) []TrajectoryStep {
	steps := make([]TrajectoryStep, 0, numTools*2+2)
	steps = append(steps, TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_USER_INPUT",
		Status: "CORTEX_STEP_STATUS_DONE",
		UserInput: &TrajectoryUserInput{
			UserResponse: "/goal run exhaustive verification across the entire workspace",
		},
	})

	// Mix ASCII and multibyte CJK characters to verify UTF-8 safe truncation.
	chunk := strings.Repeat("日志输出-log-line-0123456789\n", (outputBytesPerTool/27)+1)
	if len(chunk) > outputBytesPerTool {
		chunk = truncateUTF8Head(chunk, outputBytesPerTool)
	}
	thinkingChunk := strings.Repeat("深入分析当前模块边界与依赖关系。", 40) // ~1.9 KiB per thinking step

	for i := 0; i < numTools; i++ {
		steps = append(steps, TrajectoryStep{
			Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			Status: "CORTEX_STEP_STATUS_DONE",
			PlannerResponse: &TrajectoryPlannerResponse{
				Thinking:         fmt.Sprintf("Step %d thinking: %s", i, thinkingChunk),
				ThinkingDuration: "1s",
				ToolCalls: []TrajectoryPlannerToolCall{
					{ID: fmt.Sprintf("tc-%d", i), Name: "run_command"},
				},
			},
		})
		stepStatus := "CORTEX_STEP_STATUS_DONE"
		if i == 17 {
			stepStatus = "CORTEX_STEP_STATUS_ERROR"
		} else if i == numTools-1 {
			stepStatus = "CORTEX_STEP_STATUS_RUNNING"
		}
		steps = append(steps, TrajectoryStep{
			Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
			Status: stepStatus,
			RunCommand: &TrajectoryRunCommand{
				CommandLine: fmt.Sprintf("go test ./pkg/mod%d", i),
				Cwd:         "/workspace",
				CombinedOutput: &TrajectoryCommandOutput{
					Full: fmt.Sprintf("run-%d:\n%s", i, chunk),
				},
			},
		})
	}
	return steps
}

func TestLongSession15kStepsParseAndWireCompaction(t *testing.T) {
	// 1 user step + 7,500 * 2 = 15,001 steps inside one mega-turn (/goal style).
	steps := buildSyntheticLongTrajectorySteps(7500, 3200)
	if len(steps) != 15001 {
		t.Fatalf("expected 15001 steps, got %d", len(steps))
	}

	stepHashes := make([]uint64, len(steps))
	for i := range steps {
		stepHashes[i] = uint64(i + 1)
	}

	allMessages, totalTools, cache := buildTrajectoryMessagesIncremental("cascade-15k", steps, stepHashes, nil)
	if totalTools != 7500 {
		t.Fatalf("expected totalTools=7500, got %d", totalTools)
	}
	if cache == nil {
		t.Fatal("expected non-nil stepParseCache")
	}
	if len(cache.checkpoints) > 12 {
		t.Fatalf("expected bounded checkpoints <= 12 for 15k-step trajectory, got %d", len(cache.checkpoints))
	}
	// Last checkpoint should stay close to the tail so live streaming ticks reuse it in O(1).
	lastCP := cache.checkpoints[len(cache.checkpoints)-1].stepCount
	if len(steps)-lastCP > 64 {
		t.Fatalf("expected tail checkpoint within 64 steps of end (len=%d), got lastCP=%d", len(steps), lastCP)
	}

	// Find the mega "tools" capsule.
	toolsIdx := -1
	for i := range allMessages {
		if allMessages[i].Type == "tools" {
			toolsIdx = i
			break
		}
	}
	if toolsIdx < 0 {
		t.Fatalf("expected a tools message, got %d messages", len(allMessages))
	}
	if len(allMessages[toolsIdx].ToolDetails) != 7500 {
		t.Fatalf("expected uncompacted AllMessages to preserve 7500 ToolDetails, got %d", len(allMessages[toolsIdx].ToolDetails))
	}

	rawJSON, err := json.Marshal(allMessages)
	if err != nil {
		t.Fatalf("marshal raw: %v", err)
	}
	if len(rawJSON) < 10*1024*1024 {
		t.Fatalf("expected raw 15k-step payload to exceed 10 MiB (simulating mobile OOM), got %d bytes", len(rawJSON))
	}

	compacted := compactMessagesForMobileWire(allMessages, defaultMobileWireBudgetBytes)

	// Original slice must never be mutated.
	if len(allMessages[toolsIdx].ToolDetails) != 7500 {
		t.Fatalf("compactMessagesForMobileWire mutated original AllMessages (len=%d)", len(allMessages[toolsIdx].ToolDetails))
	}

	cTools := compacted[toolsIdx]
	if cTools.ToolCount != 7500 {
		t.Fatalf("expected ToolCount to remain accurate at 7500, got %d", cTools.ToolCount)
	}
	if len(cTools.ToolDetails) != maxWireToolDetailsPerMessage {
		t.Fatalf("expected compacted ToolDetails len=%d, got %d", maxWireToolDetailsPerMessage, len(cTools.ToolDetails))
	}
	if len(cTools.ToolNames) != maxWireToolNamesPerMessage {
		t.Fatalf("expected compacted ToolNames len=%d, got %d", maxWireToolNamesPerMessage, len(cTools.ToolNames))
	}
	if len(cTools.ThinkingBlocks) != maxWireThinkingBlocksPerMessage {
		t.Fatalf("expected compacted ThinkingBlocks len=%d, got %d", maxWireThinkingBlocksPerMessage, len(cTools.ThinkingBlocks))
	}

	// Verify chronological order, early error retention (index 17), and running tail retention.
	sawEarlyError := false
	sawRunningTail := false
	prevStep := -1
	for i, td := range cTools.ToolDetails {
		if td.StepIndex <= prevStep {
			t.Fatalf("ToolDetails out of chronological order at %d: %d <= %d", i, td.StepIndex, prevStep)
		}
		prevStep = td.StepIndex
		if td.Status == "error" && strings.Contains(td.Command, "mod17") {
			sawEarlyError = true
		}
		if td.Status == "running" && strings.Contains(td.Command, "mod7499") {
			sawRunningTail = true
		}
		if !utf8.ValidString(td.Output) || !utf8.ValidString(td.Markdown) {
			t.Fatalf("invalid UTF-8 in compacted ToolDetail[%d]", i)
		}
	}
	if !sawEarlyError {
		t.Fatal("expected early error tool detail (mod17) to be retained")
	}
	if !sawRunningTail {
		t.Fatal("expected running tail tool detail (mod7499) to be retained")
	}
	if !utf8.ValidString(cTools.Thinking) {
		t.Fatal("invalid UTF-8 in compacted Thinking")
	}

	compactedJSON, err := json.Marshal(compacted)
	if err != nil {
		t.Fatalf("marshal compacted: %v", err)
	}
	if len(compactedJSON) > defaultMobileWireBudgetBytes {
		t.Fatalf("compacted 15k-step JSON (%d bytes) exceeded %d budget", len(compactedJSON), defaultMobileWireBudgetBytes)
	}
	if len(compactedJSON) > 1536*1024 {
		t.Fatalf("expected single compacted mega-turn JSON <= 1.5 MiB, got %d bytes", len(compactedJSON))
	}

	// Incremental +1 step tick should reuse tail checkpoint cleanly.
	steps2 := append(steps, TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
		Status: "CORTEX_STEP_STATUS_DONE",
		RunCommand: &TrajectoryRunCommand{
			CommandLine: "go test ./pkg/mod7500",
			Cwd:         "/workspace",
		},
	})
	hashes2 := append(stepHashes, uint64(len(steps2)))
	allMessages2, totalTools2, _ := buildTrajectoryMessagesIncremental("cascade-15k", steps2, hashes2, cache)
	if totalTools2 != 7501 {
		t.Fatalf("expected incremental totalTools=7501, got %d", totalTools2)
	}
	if allMessages2[toolsIdx].ToolCount != 7501 {
		t.Fatalf("expected incremental ToolCount=7501, got %d", allMessages2[toolsIdx].ToolCount)
	}
}

func TestCompactMessagesFastPathForNormalSessions(t *testing.T) {
	msgs := []CascadeMessageItem{
		{ID: "u-0", Type: "user", Role: "user", Text: "hello", Content: "hello"},
		{
			ID:        "tools-1",
			Type:      "tools",
			Role:      "tools",
			Text:      "已思考并执行 3 项操作",
			Content:   "已思考并执行 3 项操作",
			ToolCount: 3,
			ToolNames: []string{"view_file", "edit_file", "run_command"},
			ToolDetails: []ToolDetailItem{
				{Name: "view_file", Status: "done", StepIndex: 1, Output: "ok"},
				{Name: "edit_file", Status: "done", StepIndex: 2},
				{Name: "run_command", Status: "done", StepIndex: 3, Output: "PASS"},
			},
			Thinking: "short thought",
			ThinkingBlocks: []ThinkingBlockItem{
				{StepIndex: 1, Text: "short thought", Status: "done"},
			},
		},
		{ID: "a-2", Type: "agent", Role: "assistant", Text: "All done!", Content: "All done!"},
	}

	out := compactMessagesForMobileWire(msgs, defaultMobileWireBudgetBytes)
	if &out[0] != &msgs[0] {
		t.Fatal("expected normal session to hit zero-allocation fast path")
	}
}

func TestCompactMessagesFrameBudgetFor500MessageRangeJump(t *testing.T) {
	bigText := strings.Repeat("详细的分析段落内容 ABC123。\n", 1200) // ~36 KiB per message -> 500 * 72 KiB (Text+Content) > 35 MiB
	msgs := make([]CascadeMessageItem, 500)
	for i := range msgs {
		if i%2 == 0 {
			msgs[i] = CascadeMessageItem{
				ID:        fmt.Sprintf("agent-%d", i),
				Type:      "agent",
				Role:      "assistant",
				Text:      bigText,
				Content:   bigText,
				ImageURLs: []string{"/gateway/media/img.png"},
				Media:     []string{"data:image/png;base64," + strings.Repeat("A", 32*1024)},
			}
		} else {
			tds := make([]ToolDetailItem, 80)
			for j := range tds {
				tds[j] = ToolDetailItem{
					Name:      "run_command",
					Status:    "done",
					StepIndex: i*100 + j,
					Output:    strings.Repeat("output line\n", 250),
				}
			}
			msgs[i] = CascadeMessageItem{
				ID:          fmt.Sprintf("tools-%d", i),
				Type:        "tools",
				Role:        "tools",
				Text:        "已思考并执行 80 项操作",
				Content:     "已思考并执行 80 项操作",
				ToolCount:   80,
				ToolDetails: tds,
			}
		}
	}

	out := compactMessagesForMobileWire(msgs, defaultMobileWireBudgetBytes)
	if len(out) != len(msgs) {
		t.Fatalf("expected message count preserved (%d), got %d", len(msgs), len(out))
	}
	for i := range out {
		if out[i].ID != msgs[i].ID {
			t.Fatalf("message ID mismatch at %d: %q != %q", i, out[i].ID, msgs[i].ID)
		}
		if out[i].Type == "tools" && out[i].ToolCount != 80 {
			t.Fatalf("ToolCount lost at %d: got %d", i, out[i].ToolCount)
		}
		if !utf8.ValidString(out[i].Text) || !utf8.ValidString(out[i].Content) {
			t.Fatalf("invalid UTF-8 at message %d", i)
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal compacted 500-msg frame: %v", err)
	}
	if len(raw) > 6*1024*1024 {
		t.Fatalf("expected compacted 500-msg JSON <= 6 MiB, got %d bytes", len(raw))
	}
}

func TestFetchRemainingTrajectoryStepsBeyond64Pages(t *testing.T) {
	testutil.TempHome(t)
	const totalSteps = 15000
	const pageSize = 200 // 75 pages (> old maxTrajectoryStepPages=64 which truncated at 12,800)

	var pagesServed int
	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectorySteps") {
			http.NotFound(w, r)
			return
		}
		var req struct {
			StepOffset int `json:"stepOffset"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		pagesServed++
		end := req.StepOffset + pageSize
		if end > totalSteps {
			end = totalSteps
		}
		steps := make([]TrajectoryStep, 0, max(0, end-req.StepOffset))
		for i := req.StepOffset; i < end; i++ {
			steps = append(steps, TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_VIEW_FILE",
				Status: "CORTEX_STEP_STATUS_DONE",
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"steps": steps})
	})

	port, token := p.ActiveUpstream()
	data := &upstreamTrajectoryResp{
		NumTotalSteps: totalSteps,
	}
	data.Trajectory.CascadeID = "cascade-75pages"
	data.Trajectory.Steps = make([]TrajectoryStep, pageSize)

	fetched, err := p.fetchRemainingTrajectorySteps(context.Background(), "cascade-75pages", port, token, data, 64*1024*1024)
	if err != nil {
		t.Fatalf("fetchRemainingTrajectorySteps error: %v", err)
	}
	if !fetched {
		t.Fatal("expected fetched=true")
	}
	if len(data.Trajectory.Steps) != totalSteps {
		t.Fatalf("expected all %d steps fetched (pagesServed=%d), got %d", totalSteps, pagesServed, len(data.Trajectory.Steps))
	}
	if pagesServed != 74 {
		t.Fatalf("expected 74 paged RPCs, got %d", pagesServed)
	}
}

func TestHandleCascadeMessagesCompacts15kStepMegaTurn(t *testing.T) {
	testutil.TempHome(t)
	const cascadeID = "cid-mega-turn-15k"
	ClearTrajectoryCache(cascadeID)
	t.Cleanup(func() { ClearTrajectoryCache(cascadeID) })

	steps := buildSyntheticLongTrajectorySteps(2500, 2000) // 5,001 steps in 1 turn -> >12 MiB raw JSON
	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			w.Header().Set("Content-Type", "application/json")
			resp := upstreamTrajectoryResp{
				Status:        "CASCADE_RUN_STATUS_RUNNING",
				NumTotalSteps: len(steps),
			}
			resp.Trajectory.CascadeID = cascadeID
			resp.Trajectory.Steps = steps
			_ = json.NewEncoder(w).Encode(resp)
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectoryGeneratorMetadata"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"generatorMetadata":[]}`))
		default:
			http.NotFound(w, r)
		}
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/gateway/cascade/messages?cascadeId="+cascadeID+"&limit=15", nil)
	p.handleCascadeMessages(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() > defaultMobileWireBudgetBytes {
		t.Fatalf("expected compacted REST response <= %d bytes, got %d", defaultMobileWireBudgetBytes, rec.Body.Len())
	}
	var body CascadeMessagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.TotalSteps != len(steps) || body.TotalTools != 2500 {
		t.Fatalf("unexpected totals: steps=%d tools=%d", body.TotalSteps, body.TotalTools)
	}
	var toolsMsg *CascadeMessageItem
	for i := range body.Messages {
		if body.Messages[i].Type == "tools" {
			toolsMsg = &body.Messages[i]
			break
		}
	}
	if toolsMsg == nil {
		t.Fatal("missing tools message in response")
	}
	if toolsMsg.ToolCount != 2500 {
		t.Fatalf("expected accurate ToolCount=2500, got %d", toolsMsg.ToolCount)
	}
	if len(toolsMsg.ToolDetails) != maxWireToolDetailsPerMessage {
		t.Fatalf("expected compacted ToolDetails=%d, got %d", maxWireToolDetailsPerMessage, len(toolsMsg.ToolDetails))
	}
}

func TestStreamDelta2WorksWithCompactedMegaTurn(t *testing.T) {
	ds := streamDeltaState{deltaVersion: 2}

	makeToolsMsg := func(count int) CascadeMessageItem {
		tds := make([]ToolDetailItem, count)
		for i := range tds {
			tds[i] = ToolDetailItem{
				Name:      "run_command",
				Status:    "done",
				StepIndex: i + 1,
				Output:    strings.Repeat("line\n", 100),
			}
		}
		return CascadeMessageItem{
			ID:          "tools-1",
			Type:        "tools",
			Role:        "tools",
			Text:        fmt.Sprintf("已思考并执行 %d 项操作", count),
			Content:     fmt.Sprintf("已思考并执行 %d 项操作", count),
			ToolCount:   count,
			ToolDetails: tds,
		}
	}

	baseReply := strings.Repeat("Streaming agent text payload. ", 10)
	initMsgs := compactMessagesForMobileWire([]CascadeMessageItem{
		makeToolsMsg(500),
		{ID: "agent-2", Type: "agent", Role: "assistant", Text: baseReply, Content: baseReply},
	}, defaultMobileWireBudgetBytes)

	pInit := StreamUpdatePayload{Type: "init", Messages: initMsgs}
	ds.applyWithStepHashes(&pInit, nil)
	if len(pInit.Messages) != 2 || len(pInit.Messages[0].ToolDetails) != maxWireToolDetailsPerMessage {
		t.Fatalf("unexpected init compacted tools len: %d", len(pInit.Messages[0].ToolDetails))
	}

	// Next tick: agent streams appended text while mega-turn tools stay unchanged.
	nextReply := baseReply + "Appended delta chunk!"
	updMsgs := compactMessagesForMobileWire([]CascadeMessageItem{
		makeToolsMsg(500),
		{ID: "agent-2", Type: "agent", Role: "assistant", Text: nextReply, Content: nextReply},
	}, defaultMobileWireBudgetBytes)
	pUpd := StreamUpdatePayload{Type: "update", Messages: updMsgs}
	ds.applyWithStepHashes(&pUpd, nil)
	if !pUpd.Delta || len(pUpd.Messages) != 1 || pUpd.Messages[0].ID != "agent-2" {
		t.Fatalf("expected only agent-2 delta frame, got delta=%v msgs=%d", pUpd.Delta, len(pUpd.Messages))
	}
	if pUpd.Messages[0].TextAppend != "Appended delta chunk!" {
		t.Fatalf("expected delta=2 TextAppend, got %q", pUpd.Messages[0].TextAppend)
	}
}
