package notifier

import (
	"encoding/json"
	"testing"

	"antigravity-mobile/internal/proxy"
)

func TestTransitionalProgressMessage(t *testing.T) {
	positiveCases := []string{
		"正在调用 ego-browser 刷新雪球有效会话并加载最新 WAF 凭证...",
		"端到端全链路测试脚本已在后台执行，正在并行拉取五大宏观槽位研报、推演卡片结构、测试截图绑定并渲染验证高保真 PPTX，稍后将自动播报测试结果。",
		"正在等待槽位检索结果返回...",
		"正在等待研报筛选接口返回并启动全链路验证...",
		"正在执行全链路闭环自动化测试（包含 8201 统一服务连通性、Top 5 研报筛选、后台异步 PDF 下载），测试完成后将自动汇报...",
		"正在执行旧槽位向前兼容性接口请求验证...",
		"正在执行全链路闭环端到端自动化测试...",
		"正在将最新改动推送至 GitHub 远程仓库...",
		"正在拉取最新数据...",
		"已在后台启动编译，等待构建完成...",
		"正在处理中，请稍候...",
		"已派出子代理进行调研，等待调研结果返回...",
		"I have launched the iOS generic device Release build verification and will verify the compilation results once it finishes",
		"I have launched the end-to-end verification script to confirm all 7-day freshness filters. I will inspect the results once ready.",
		"I have executed the end-to-end verification script. Standing by for output.",
		"Testing the dual-layer scoring and LLM evaluation pipeline. Standing by for results.",
		"I have started the end-to-end verification test. Standing by for completion.",
		"Waiting for the background process to complete...",
		"The process is currently running in the background.",
	}

	for _, text := range positiveCases {
		if !IsTransitionalProgressMessage(text) {
			t.Errorf("expected %q to be recognized as transitional progress message, but was not", text)
		}
	}

	negativeCases := []string{
		"所有改动已在上一轮中自动完成提交并成功推送至远端：\n- 当前最新 Commit: db1df14\n- 分支状态: origin/main 已同步",
		"数据已更新完毕，共扫描 50 个组合，其中 3 个净值发生变化。",
		"所有组件、插件、专属技能与后端代码已全部落盘并打通，且已通过端到端自动化全链路测试。",
		"所有测试脚本已在后台执行完毕，并成功产出了测试报告。",
		"代码已通过所有单元测试，无 lint 错误。",
		"```json\n{\"status\": \"ok\", \"count\": 50}\n```",
		"| 序号 | 组合代码 | 净值 |\n| --- | --- | --- |\n| 1 | ZH218369 | 15.26 |",
		"Done. All tasks finished successfully.",
	}

	for _, text := range negativeCases {
		if IsTransitionalProgressMessage(text) {
			t.Errorf("expected %q NOT to be recognized as transitional progress message, but it was", text)
		}
	}
}

func TestIsCascadeInProgress(t *testing.T) {
	// Case 1: Running tasks > 0
	detailsWithRunningTasks := &proxy.TrajectoryDetails{
		RunningTasks: []proxy.RunningTaskItem{
			{
				ID:          "task-238",
				CommandLine: "ego-browser nodejs -e '...'",
			},
		},
		Steps: []proxy.TrajectoryStep{
			{
				Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status:          "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: "正在调用 ego-browser 刷新雪球有效会话并加载最新 WAF 凭证..."},
			},
		},
	}
	inProgress, reason := IsCascadeInProgress(detailsWithRunningTasks, false)
	if !inProgress {
		t.Errorf("expected inProgress=true with RunningTasks > 0, got false")
	}
	if reason != "has active background tasks" {
		t.Errorf("unexpected reason: %s", reason)
	}

	// Case 2: Step actively running
	detailsWithRunningStep := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{
				Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
				Status: "CORTEX_STEP_STATUS_RUNNING",
			},
		},
	}
	inProgress, _ = IsCascadeInProgress(detailsWithRunningStep, false)
	if !inProgress {
		t.Errorf("expected inProgress=true with running step, got false")
	}

	// Case 3: Subagent actively running
	detailsIdle := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{
				Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status:          "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: "Done."},
			},
		},
	}
	inProgress, _ = IsCascadeInProgress(detailsIdle, true)
	if !inProgress {
		t.Errorf("expected inProgress=true with running subagent, got false")
	}

	// Case 4: Transitional statement
	detailsTransitional := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{
				Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status:          "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: "正在等待槽位检索结果返回..."},
			},
		},
	}
	inProgress, _ = IsCascadeInProgress(detailsTransitional, false)
	if !inProgress {
		t.Errorf("expected inProgress=true with transitional sentence, got false")
	}

	// Case 5: Truly completed cascade
	detailsComplete := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{
				Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status:          "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: "所有改动已在上一轮中自动完成提交并成功推送至远端：\n- 当前最新 Commit: db1df14"},
			},
		},
	}
	inProgress, _ = IsCascadeInProgress(detailsComplete, false)
	if inProgress {
		t.Errorf("expected inProgress=false for truly completed cascade, got true")
	}

	// Case 6: Completed cascade with standing IsDaemon=true background task must NOT stay inProgress
	var daemonStep proxy.TrajectoryStep
	daemonStep.Type = "CORTEX_STEP_TYPE_GENERIC"
	daemonStep.Status = "CORTEX_STEP_STATUS_RUNNING"
	daemonStep.Metadata.ToolCall = &struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
	}{
		ID:            "call_daemon",
		Name:          "run_command",
		ArgumentsJson: `{"CommandLine":"mgy","IsDaemon":true}`,
	}
	detailsWithDaemonOnly := &proxy.TrajectoryDetails{
		RunningTasks: []proxy.RunningTaskItem{
			{
				ID:          "task-356",
				CommandLine: "mgy",
				IsDaemon:    true,
			},
		},
		Steps: []proxy.TrajectoryStep{
			daemonStep,
			{
				Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status:          "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: "服务已顺利完成启动。"},
			},
		},
	}
	if inProgress, reason := IsCascadeInProgress(detailsWithDaemonOnly, false); inProgress {
		t.Errorf("expected inProgress=false when only IsDaemon task is running, got true (%s)", reason)
	}

	// Case 7: Daemon step carrying the "running as a background task" notice must not trigger the
	// Option-B background-launch heuristic when the agent ends the turn with a short reply.
	daemonNoticeStep := daemonStep
	daemonNoticeStep.Status = "CORTEX_STEP_STATUS_DONE"
	daemonNoticeStep.Content = "Tool is running as a background task with task id: c/task-7"
	detailsDaemonNotice := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
			daemonNoticeStep,
			{
				Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status:          "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: "服务已顺利完成启动。"},
			},
		},
	}
	if inProgress, reason := IsCascadeInProgress(detailsDaemonNotice, false); inProgress {
		t.Errorf("expected inProgress=false when only a daemon emitted the background notice, got true (%s)", reason)
	}

	// Control: the same notice from a non-daemon step still keeps the turn in progress.
	nonDaemonNoticeStep := proxy.TrajectoryStep{
		Type:    "CORTEX_STEP_TYPE_GENERIC",
		Status:  "CORTEX_STEP_STATUS_DONE",
		Content: "Tool is running as a background task with task id: c/task-8",
	}
	detailsNonDaemonNotice := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			detailsDaemonNotice.Steps[0],
			nonDaemonNoticeStep,
			detailsDaemonNotice.Steps[2],
		},
	}
	if inProgress, _ := IsCascadeInProgress(detailsNonDaemonNotice, false); !inProgress {
		t.Errorf("expected inProgress=true when a non-daemon background task notice precedes a short reply")
	}
}

func TestIsCascadeInProgressWithSignals(t *testing.T) {
	finalDetails := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
			{
				Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status: "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{
					Response: "All tasks completed cleanly.",
				},
			},
		},
	}

	// 1. Upstream summary notFullyIdle=true without standing daemons keeps turn in progress.
	if inProg, _ := IsCascadeInProgressWithSignals(finalDetails, CascadeProgressSignals{
		SummaryNotFullyIdle: true,
	}); !inProg {
		t.Errorf("expected inProgress=true when SummaryNotFullyIdle=true and no standing daemons exist")
	}

	// 2. Standing daemon accounts for SummaryBgTaskCount=1 + SummaryNotFullyIdle=true -> must NOT block.
	daemonDetails := &proxy.TrajectoryDetails{
		RunningTasks: []proxy.RunningTaskItem{
			{ID: "daemon-1", CommandLine: "npm run dev", IsDaemon: true},
		},
		Steps: finalDetails.Steps,
	}
	if inProg, reason := IsCascadeInProgressWithSignals(daemonDetails, CascadeProgressSignals{
		SummaryNotFullyIdle: true,
		SummaryBgTaskCount:  1,
	}); inProg {
		t.Errorf("expected inProgress=false when standing daemon explains SummaryBgTaskCount=1, got true (%s)", reason)
	}

	// 3. Standing daemon + an extra non-daemon background task (SummaryBgTaskCount=2) -> must block.
	if inProg, _ := IsCascadeInProgressWithSignals(daemonDetails, CascadeProgressSignals{
		SummaryNotFullyIdle: true,
		SummaryBgTaskCount:  2,
	}); !inProg {
		t.Errorf("expected inProgress=true when SummaryBgTaskCount (2) exceeds standing daemon count (1)")
	}

	// 4. Active Swarm worker holding background task (BusyWorkerCount > 0) -> must block.
	if inProg, _ := IsCascadeInProgressWithSignals(finalDetails, CascadeProgressSignals{
		SwarmState: &proxy.SwarmActivityState{
			HasSwarm:        true,
			LiveWorkerCount: 2,
			BusyWorkerCount: 1,
		},
	}); !inProg {
		t.Errorf("expected inProgress=true when Swarm BusyWorkerCount > 0")
	}

	// 5. Recent unread Swarm board wakeup -> must block.
	if inProg, _ := IsCascadeInProgressWithSignals(finalDetails, CascadeProgressSignals{
		SwarmState: &proxy.SwarmActivityState{
			HasSwarm:            true,
			LiveWorkerCount:     1,
			HasPendingBoardWake: true,
		},
	}); !inProg {
		t.Errorf("expected inProgress=true when Swarm HasPendingBoardWake=true")
	}

	// 6. Finished Swarm with unkilled idle workers and final reply -> must NOT block in IsCascadeInProgressWithSignals.
	if inProg, reason := IsCascadeInProgressWithSignals(finalDetails, CascadeProgressSignals{
		SwarmState: &proxy.SwarmActivityState{
			HasSwarm:        true,
			LiveWorkerCount: 2,
		},
	}); inProg {
		t.Errorf("expected inProgress=false for quiet Swarm with final user reply, got true (%s)", reason)
	}

	// 7. Coordinator parked in swarm_wait at end of turn -> must block even if earlier text existed.
	var waitStep proxy.TrajectoryStep
	waitStep.Type = "CORTEX_STEP_TYPE_GENERIC"
	waitStep.Status = "CORTEX_STEP_STATUS_DONE"
	waitStep.Metadata.ToolCall = &struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
	}{
		ID:   "call_wait",
		Name: "swarm_wait",
	}
	detailsSwarmWait := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
			{
				Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status:          "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: "Dispatched workers."},
			},
			waitStep,
		},
	}
	if inProg, _ := IsCascadeInProgressWithSignals(detailsSwarmWait, CascadeProgressSignals{}); !inProg {
		t.Errorf("expected inProgress=true when coordinator ends turn with swarm_wait")
	}

	// 8. Coordinator dispatched post_message with no final reply while live workers exist -> must block.
	var postStep proxy.TrajectoryStep
	postStep.Type = "CORTEX_STEP_TYPE_GENERIC"
	postStep.Status = "CORTEX_STEP_STATUS_DONE"
	postStep.Metadata.ToolCall = &struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
	}{
		ID:   "call_post",
		Name: "post_message",
	}
	detailsPostOnly := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
			postStep,
		},
	}
	if inProg, _ := IsCascadeInProgressWithSignals(detailsPostOnly, CascadeProgressSignals{
		SwarmState: &proxy.SwarmActivityState{HasSwarm: true, LiveWorkerCount: 1},
	}); !inProg {
		t.Errorf("expected inProgress=true when coordinator dispatched post_message without final reply")
	}

	// 9. Coordinator called swarm(kill) and gave final summary -> must NOT block.
	var killStep proxy.TrajectoryStep
	killStep.Type = "CORTEX_STEP_TYPE_GENERIC"
	killStep.Status = "CORTEX_STEP_STATUS_DONE"
	killStep.Metadata.ToolCall = &struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
	}{
		ID:            "call_kill",
		Name:          "swarm",
		ArgumentsJson: `{"action":"kill","name":"worker-1"}`,
	}
	detailsKillAndDone := &proxy.TrajectoryDetails{
		Steps: []proxy.TrajectoryStep{
			{Type: "CORTEX_STEP_TYPE_USER_INPUT", Status: "CORTEX_STEP_STATUS_DONE"},
			killStep,
			{
				Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
				Status:          "CORTEX_STEP_STATUS_DONE",
				PlannerResponse: &proxy.TrajectoryPlannerResponse{Response: "All done."},
			},
		},
	}
	if inProg, reason := IsCascadeInProgressWithSignals(detailsKillAndDone, CascadeProgressSignals{
		SwarmState: &proxy.SwarmActivityState{HasSwarm: true, LiveWorkerCount: 1},
	}); inProg {
		t.Errorf("expected inProgress=false after swarm(kill) + final reply, got true (%s)", reason)
	}
}

func TestIsCascadeInProgress_StaleAndResolvedTasks(t *testing.T) {
	mustDecodeSteps := func(raw string) []proxy.TrajectoryStep {
		t.Helper()
		var steps []proxy.TrajectoryStep
		if err := json.Unmarshal([]byte(raw), &steps); err != nil {
			t.Fatalf("unmarshal steps: %v", err)
		}
		return steps
	}

	// 1. Stale RUNNING step from an earlier turn must NOT mark the cascade in progress.
	stalePriorTurn := &proxy.TrajectoryDetails{
		Steps: mustDecodeSteps(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","status":"CORTEX_STEP_STATUS_RUNNING","taskDetails":{"id":"prior-task","description":"old build"}},
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"Done."}}
		]`),
	}
	if inProg, reason := IsCascadeInProgress(stalePriorTurn, false); inProg {
		t.Fatalf("expected stale prior-turn RUNNING step to return false, got true (%s)", reason)
	}

	// 2. Current-turn RUNNING step & Option B launch already resolved by SYSTEM_MESSAGE must NOT stay in progress.
	resolvedCurrentTurn := &proxy.TrajectoryDetails{
		Steps: mustDecodeSteps(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","status":"CORTEX_STEP_STATUS_RUNNING","content":"Tool is running as a background task with task id: task-42","taskDetails":{"id":"task-42","description":"long test"}},
			{"type":"CORTEX_STEP_TYPE_SYSTEM_MESSAGE","status":"CORTEX_STEP_STATUS_DONE","systemMessage":{"content":"Task id \"session/task-42\" finished with result: PASS"}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"All green."}}
		]`),
	}
	if inProg, reason := IsCascadeInProgress(resolvedCurrentTurn, false); inProg {
		t.Fatalf("expected resolved current-turn task to return false, got true (%s)", reason)
	}

	// 3. Unresolved current-turn RUNNING step MUST still report in progress.
	activeCurrentTurn := &proxy.TrajectoryDetails{
		Steps: mustDecodeSteps(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","status":"CORTEX_STEP_STATUS_RUNNING","taskDetails":{"id":"task-99","description":"building"}}
		]`),
	}
	if inProg, _ := IsCascadeInProgress(activeCurrentTurn, false); !inProg {
		t.Fatal("expected unresolved current-turn RUNNING step to return true")
	}

	// 4. Completion <SYSTEM_MESSAGE> prepended inside the final PLANNER_RESPONSE (at latestIdx)
	// must also resolve the Option B launch check.
	inlineResolved := &proxy.TrajectoryDetails{
		Steps: mustDecodeSteps(`[
			{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE"},
			{"type":"CORTEX_STEP_TYPE_RUN_COMMAND","status":"CORTEX_STEP_STATUS_DONE","content":"Tool is running as a background task with task id: task-inline","taskDetails":{"id":"task-inline","description":"quick test"}},
			{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_DONE","plannerResponse":{"response":"<SYSTEM_MESSAGE>\nTask id \"session/task-inline\" finished with result: ok\n</SYSTEM_MESSAGE>\nAll green."}}
		]`),
	}
	if inProg, reason := IsCascadeInProgress(inlineResolved, false); inProg {
		t.Fatalf("expected inline SYSTEM_MESSAGE completion inside latestIdx to resolve Option B, got true (%s)", reason)
	}
}
