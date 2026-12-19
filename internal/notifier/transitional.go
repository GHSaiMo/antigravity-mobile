package notifier

import (
	"encoding/json"
	"regexp"
	"strings"

	"antigravity-mobile/internal/proxy"
)

var transitionalPatterns = []*regexp.Regexp{
	// 1. 正在 + 动词开头的过程句（简/繁体均支持）
	regexp.MustCompile(`^正在(调用|呼叫|执行|執行|等待|运行|執行中|刷新|重新整理|重试|重試|拉取|扫描|掃描|分析|处理|處理|构建|建置|打包|推送|推播|生成|產生|验证|驗證|检查|檢查|排查|爬取|抓取|测试|測試|准备|準備|发起|發起|请求|請求|下载|下載|查询|查詢|编译|編譯|部署|同步)`),

	// 2. 含有在后台/背景运行或启动等过渡描述
	regexp.MustCompile(`(已在后台|已在背景|正在后台|正在背景|在后台执行|在背景執行|在后台运行|在背景執行|已启动后台|已啟動背景|已派发后台|已派發背景|已派出子代理|已调用子代理|已呼叫子代理|已启动任务|已啟動任務|已发起任务|已發起任務)`),

	// 3. 正在等待...完成/返回/结果
	regexp.MustCompile(`正在等待.*(完成|返回|回傳|结果|結果|汇报|回報|响应|回應|结束|結束|就绪|就緒|回复|回覆)`),

	// 4. 等待...完成后汇报
	regexp.MustCompile(`(测试|測試|执行|執行|扫描|掃描|构建|建置|抓取|任务|任務|操作)?完成[后後]将(自动)?(汇报|回報|播报|播報|通知|更新|输出|輸出|返回|回傳|同步)`),
	regexp.MustCompile(`(测试|測試|执行|執行|扫描|掃描|构建|建置|抓取|任务|任務|操作)?完成後將(自動)?(回報|播報|通知|更新|輸出|回傳|同步)`),
	regexp.MustCompile(`稍[后後](将|將|会|會)(自动|自動)?(汇报|回報|播报|播報|通知|更新|输出|輸出|返回|回傳|同步)`),
	regexp.MustCompile(`等待.*(返回|回傳|完成|执行结果|執行結果|执行完毕|執行完畢)`),

	// 5. 结尾带有省略号且处于进行时的短句
	regexp.MustCompile(`^(正在|请稍[候后]|請稍[候後]|等待中|处理中|處理中).*(\.{3}|…)$`),

	// 6. English transitional patterns
	regexp.MustCompile(`(?i)^(i have|i've) (launched|started|executed|initiated|spawned|dispatched) .* (wait|standing by|once it finishes|once completed|results)`),
	regexp.MustCompile(`(?i)standing by for (results|completion|output|response)`),
	regexp.MustCompile(`(?i)waiting for .* to (finish|complete|return)`),
	regexp.MustCompile(`(?i)will (verify|check|inspect|report|notify|update) .* once (it finishes|completed|ready|done)`),
	regexp.MustCompile(`(?i)currently running in the background`),
	regexp.MustCompile(`(?i)proceeding to .* while .* finishes`),
}

func looksLikeFinalDeliverable(t string) bool {
	return strings.Contains(t, "```") || strings.Contains(t, "| ---") ||
		strings.Contains(t, "执行完毕") || strings.Contains(t, "執行完畢") ||
		strings.Contains(t, "更新完毕") || strings.Contains(t, "更新完畢") ||
		strings.Contains(t, "执行完成") || strings.Contains(t, "執行完成") ||
		strings.Contains(t, "已完成") || strings.Contains(t, "处理完毕") || strings.Contains(t, "處理完畢") ||
		strings.Contains(t, "全部成功") || strings.Contains(t, "顺利完成") || strings.Contains(t, "順利完成") ||
		strings.Contains(t, "已顺利执行完毕") || strings.Contains(t, "已順利執行完畢") || strings.Contains(t, "已成功")
}

// IsTransitionalProgressMessage determines if an agent's response is an intermediate
// transitional statement (过程句) indicating that work is ongoing in the background.
func IsTransitionalProgressMessage(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}

	// Final reports with code fences, markdown tables, or explicit completion statements
	// are deliverables, not intermediate transitional sentences
	if looksLikeFinalDeliverable(t) {
		return false
	}

	for _, re := range transitionalPatterns {
		if re.MatchString(t) {
			return true
		}
	}
	return false
}

// ExtractLatestAgentResponse returns the last non-empty planner response text and its step index,
// automatically filtering out internal system protocol notifications (<SYSTEM_MESSAGE>...).
func ExtractLatestAgentResponse(steps []proxy.TrajectoryStep) (string, int) {
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if s.Type == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" && s.PlannerResponse != nil {
			resp := proxy.CleanInternalSystemMessage(s.PlannerResponse.Response)
			if resp != "" {
				return resp, i
			}
		}
	}
	return "", -1
}

// CascadeProgressSignals carries summary-level and Swarm-level liveness signals
// alongside TrajectoryDetails when evaluating whether a cascade is truly finished.
type CascadeProgressSignals struct {
	HasRunningSubagents bool
	SummaryNotFullyIdle bool
	SummaryBgTaskCount  int
	SwarmState          *proxy.SwarmActivityState
}

func countKnownDaemonTasks(details *proxy.TrajectoryDetails) int {
	if details == nil {
		return 0
	}
	daemonTasks := 0
	for _, t := range details.RunningTasks {
		if t.IsDaemon {
			daemonTasks++
		}
	}
	daemonSteps := 0
	for _, s := range details.Steps {
		if s.Status == "CORTEX_STEP_STATUS_RUNNING" && proxy.IsDaemonStep(s) {
			daemonSteps++
		}
	}
	if daemonSteps > daemonTasks {
		return daemonSteps
	}
	return daemonTasks
}

func stepToolNameAndArgs(s proxy.TrajectoryStep) (string, string) {
	if s.Metadata.ToolCall != nil && s.Metadata.ToolCall.Name != "" {
		return strings.ToLower(strings.TrimSpace(s.Metadata.ToolCall.Name)), s.Metadata.ToolCall.ArgumentsJson
	}
	if s.ToolCall != nil && s.ToolCall.Name != "" {
		return strings.ToLower(strings.TrimSpace(s.ToolCall.Name)), s.ToolCall.ArgumentsJson
	}
	return "", ""
}

func swarmToolAction(s proxy.TrajectoryStep, argsJSON string) string {
	if argsJSON != "" {
		var parsed struct {
			Action string `json:"action"`
		}
		if json.Unmarshal([]byte(argsJSON), &parsed) == nil && parsed.Action != "" {
			return strings.ToLower(strings.TrimSpace(parsed.Action))
		}
	}
	if s.Generic != nil && len(s.Generic.Args) > 0 {
		if raw, ok := s.Generic.Args["action"]; ok {
			var act string
			if json.Unmarshal(raw, &act) == nil && act != "" {
				return strings.ToLower(strings.TrimSpace(act))
			}
		}
	}
	return ""
}

// hasActiveCurrentTurnStep reports whether the latest turn (after the last USER_INPUT)
// contains any non-daemon RUNNING / PENDING / WAITING / GENERATING step that has not
// already been resolved by a subsequent SYSTEM_MESSAGE completion/cancellation notice.
func hasActiveCurrentTurnStep(steps []proxy.TrajectoryStep) (bool, string) {
	lastUserInputIdx := proxy.LastUserInputIndex(steps)
	for i := lastUserInputIdx + 1; i < len(steps); i++ {
		s := steps[i]
		switch s.Status {
		case "CORTEX_STEP_STATUS_RUNNING":
			if proxy.IsDaemonStep(s) {
				continue
			}
			if taskID := proxy.StepBackgroundTaskID(s); taskID != "" &&
				proxy.IsBackgroundTaskCompletedInRange(steps, i+1, len(steps)-1, taskID) {
				continue
			}
			return true, "step is actively running"
		case "CORTEX_STEP_STATUS_PENDING", "CORTEX_STEP_STATUS_WAITING", "CORTEX_STEP_STATUS_GENERATING":
			if !proxy.IsDaemonStep(s) {
				if taskID := proxy.StepBackgroundTaskID(s); taskID != "" &&
					proxy.IsBackgroundTaskCompletedInRange(steps, i+1, len(steps)-1, taskID) {
					continue
				}
			}
			return true, "step is pending/waiting"
		}
	}
	return false, ""
}

// IsCascadeInProgress evaluates whether a cascade is genuinely ongoing, based on:
// 1. Active running tasks (details.RunningTasks)
// 2. Trajectory steps in the latest turn still in RUNNING / PENDING / WAITING / GENERATING state
// 3. Actively running subagents belonging to this cascade
// 4. Latest agent message being a transitional statement (过程句) following an unresolved async dispatch
func IsCascadeInProgress(details *proxy.TrajectoryDetails, hasRunningSubagents bool) (bool, string) {
	return IsCascadeInProgressWithSignals(details, CascadeProgressSignals{
		HasRunningSubagents: hasRunningSubagents,
	})
}

// IsCascadeInProgressWithSignals extends IsCascadeInProgress with upstream summary
// notFullyIdle/backgroundTaskCount and live Swarm coordination state.
func IsCascadeInProgressWithSignals(details *proxy.TrajectoryDetails, sig CascadeProgressSignals) (bool, string) {
	if details == nil {
		return false, ""
	}

	// 1. Check for active non-daemon background tasks recorded in TrajectoryDetails
	if proxy.HasActiveNonDaemonTasks(details.RunningTasks) {
		return true, "has active background tasks"
	}

	// 2. Check for any trajectory step in the latest turn currently running or pending (excluding standing daemons & resolved tasks)
	if active, reason := hasActiveCurrentTurnStep(details.Steps); active {
		return true, reason
	}

	// 3. Check for active subagents (running OR waiting with background work)
	if sig.HasRunningSubagents {
		return true, "subagent is actively running"
	}

	// 4. Check for active Swarm workers, waiting workers with background tasks/timers,
	// or recent unread board handoff mentions.
	if sig.SwarmState != nil && sig.SwarmState.IsActivelyWorking() {
		return true, "swarm workers or board handoff are active"
	}

	// 5. Check upstream summary notFullyIdle / backgroundTaskCount while exempting standing daemons
	knownDaemons := countKnownDaemonTasks(details)
	if sig.SummaryBgTaskCount > knownDaemons {
		return true, "upstream summary reports active non-daemon background tasks"
	}
	if sig.SummaryBgTaskCount == 0 && sig.SummaryNotFullyIdle && knownDaemons == 0 {
		return true, "upstream summary reports session is not fully idle"
	}

	// 6. Check latest turn for Swarm wait / board dispatch without a final user-facing conclusion.
	turnStart := 0
	for i := len(details.Steps) - 1; i >= 0; i-- {
		if details.Steps[i].Type == "CORTEX_STEP_TYPE_USER_INPUT" {
			turnStart = i + 1
			break
		}
	}
	latestTurnRespText := ""
	latestTurnRespIdx := -1
	lastSwarmWaitIdx := -1
	lastSwarmDispatchIdx := -1
	for i := turnStart; i < len(details.Steps); i++ {
		step := details.Steps[i]
		if step.Type == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" && step.PlannerResponse != nil {
			if resp := proxy.CleanInternalSystemMessage(step.PlannerResponse.Response); resp != "" {
				latestTurnRespText = resp
				latestTurnRespIdx = i
			}
		}
		tcName, tcArgs := stepToolNameAndArgs(step)
		if tcName == "swarm_wait" || strings.Contains(step.Content, "Waiting for a message") {
			lastSwarmWaitIdx = i
		} else if tcName == "post_message" {
			lastSwarmDispatchIdx = i
		} else if tcName == "swarm" {
			switch swarmToolAction(step, tcArgs) {
			case "add", "model", "title":
				lastSwarmDispatchIdx = i
			}
		}
	}
	if lastSwarmWaitIdx >= 0 && lastSwarmWaitIdx >= latestTurnRespIdx {
		return true, "coordinator is parked in swarm_wait"
	}
	if lastSwarmDispatchIdx >= 0 && sig.SwarmState != nil && sig.SwarmState.LiveWorkerCount > 0 {
		if latestTurnRespIdx < lastSwarmDispatchIdx {
			return true, "coordinator dispatched swarm update without final user reply"
		}
		if len(latestTurnRespText) < 300 && !strings.Contains(latestTurnRespText, "\n\n") && !looksLikeFinalDeliverable(latestTurnRespText) {
			return true, "coordinator dispatched swarm update with brief progress note"
		}
	}

	// 7. Check whether latest agent message is a transitional statement ("过程句")
	latestText, latestIdx := ExtractLatestAgentResponse(details.Steps)
	if latestText != "" {
		if IsTransitionalProgressMessage(latestText) {
			return true, "latest message is a transitional progress statement (过程句)"
		}

		// Contextual check: did the current turn launch an unresolved background task before latestIdx?
		lastUserInputIdx := proxy.LastUserInputIndex(details.Steps)
		if latestIdx > lastUserInputIdx+1 {
			for i := latestIdx - 1; i > lastUserInputIdx; i-- {
				step := details.Steps[i]
				if step.Type == "CORTEX_STEP_TYPE_USER_INPUT" {
					break // Scoped strictly to the latest turn
				}
				// Standing daemons (IsDaemon=true) also emit "running as a background task" notices,
				// but they never block the turn, so skip them entirely here.
				if proxy.IsDaemonStep(step) {
					continue
				}
				stepContent := step.Content
				if stepContent == "" && step.SystemMessage != nil {
					stepContent = step.SystemMessage.Content
					if stepContent == "" {
						stepContent = step.SystemMessage.Message
					}
				}
				isBgLaunch := step.TaskDetails != nil ||
					(step.RunCommand != nil && strings.Contains(strings.ToLower(step.RunCommand.CommandLine), "task")) ||
					strings.Contains(stepContent, "Tool is running as a background task") ||
					strings.Contains(stepContent, "YOU MUST TAKE ONE OF THE FOLLOWING TWO ACTIONS")
				if !isBgLaunch {
					continue
				}
				// If a matching completion/cancellation SYSTEM_MESSAGE arrived between this launch step
				// and latestIdx inclusive (including a <SYSTEM_MESSAGE> block prepended inside latestIdx
				// itself, or any task completion notice when the launch step carries no explicit ID),
				// this launch is already resolved and must not trigger Option B.
				launchTaskID := proxy.StepBackgroundTaskID(step)
				if proxy.IsBackgroundTaskCompletedInRange(details.Steps, i+1, latestIdx, launchTaskID) {
					continue
				}
				// In this turn a background task was injected, and agent output is short status update
				if len(latestText) < 300 && !strings.Contains(latestText, "\n\n") {
					return true, "turn ended after background task launch instruction (Option B)"
				}
			}
		}
	}

	return false, ""
}
