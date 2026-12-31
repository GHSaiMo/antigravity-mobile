package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// detectProceed reports whether the latest turn holds an artifact awaiting user feedback.
// Desktop Antigravity (Bjb) parity:
//  1. Must be in the latest turn (after the last USER_INPUT step).
//  2. Status must not be RUNNING.
//  3. No non-artifact code files modified after the plan artifact in this turn.
//  4. An artifact in this turn has requestFeedback == true (step metadata or on-disk metadata).
//  5. The artifact has NOT already been approved in conversation history.
func detectProceed(rawResp *upstreamTrajectoryResp, steps []TrajectoryStep, lastUserInputIdx int) (bool, string) {
	canProceed := false
	proceedArtifactURI := ""
	hasModifiedNonArtifactFilesAfterPlan := false
	approvedArtifacts := collectApprovedArtifacts(steps)

	for i := lastUserInputIdx + 1; i < len(steps); i++ {
		s := steps[i]
		if s.Type == "CORTEX_STEP_TYPE_CODE_ACTION" {
			if s.CodeAction != nil {
				ca := s.CodeAction
				uri := ""
				if ca.ActionResult != nil {
					if ca.ActionResult.Edit != nil && ca.ActionResult.Edit.AbsoluteURI != "" {
						uri = ca.ActionResult.Edit.AbsoluteURI
					} else if ca.ActionResult.AbsoluteURI != "" {
						uri = ca.ActionResult.AbsoluteURI
					}
				}
				if uri == "" && ca.ActionSpec != nil && ca.ActionSpec.CreateFile != nil && ca.ActionSpec.CreateFile.Path != nil {
					uri = ca.ActionSpec.CreateFile.Path.AbsoluteURI
				}

				normURI := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(uri)), "\\", "/")
				isScratch := strings.Contains(normURI, "/scratch/")
				isWalkthrough := strings.Contains(normURI, "walkthrough.md")
				isPlan := strings.Contains(normURI, "implementation_plan.md")

				isArtifact := (ca.IsArtifactFile ||
					isBrainArtifactURI(uri) ||
					isPlan) && !isScratch

				if isArtifact {
					reqFeedback := false
					if !isWalkthrough {
						if ca.ArtifactMetadata != nil && ca.ArtifactMetadata.RequestFeedback {
							reqFeedback = true
						}

						filePath := uriToFilePath(uri)

						isCreateFile := (ca.ActionSpec != nil && ca.ActionSpec.CreateFile != nil) ||
							(ca.ActionResult != nil && ca.ActionResult.Edit != nil && ca.ActionResult.Edit.CreateFile)
						isApproved := approvedArtifacts[uri] || approvedArtifacts[normalizeURI(uri)]

						// If step metadata was missing but this is an artifact step in the current turn, check its specific metadata file.
						// Guard: ONLY check disk .metadata.json if:
						// 1. The step is actually creating/overwriting a file (isCreateFile), not a partial replace_file_content edit.
						// 2. The artifact was NOT already approved earlier.
						if !reqFeedback && !isApproved && isCreateFile {
							if filePath != "" && readMetadataRequestFeedback(filePath+".metadata.json") {
								reqFeedback = true
							}

							// Fallback: ONLY check implementation_plan.md.metadata.json if this step actually targets implementation_plan.md
							if !reqFeedback && isPlan && rawResp.Trajectory.CascadeID != "" {
								if planMetaPath := resolveAntigravitySubPath("brain", rawResp.Trajectory.CascadeID, "implementation_plan.md.metadata.json"); planMetaPath != "" {
									if readMetadataRequestFeedback(planMetaPath) {
										reqFeedback = true
									}
								}
							}
						}
					}

					if reqFeedback && uri != "" && !isWalkthrough {
						canProceed = true
						proceedArtifactURI = uri
						hasModifiedNonArtifactFilesAfterPlan = false
					}
				} else {
					if canProceed {
						hasModifiedNonArtifactFilesAfterPlan = true
					}
				}
			}
		}
	}

	// Desktop parity: if non-artifact files were modified after the plan was created,
	// or if agent is actively running, do not show proceed
	if hasModifiedNonArtifactFilesAfterPlan || rawResp.Status == "CASCADE_RUN_STATUS_RUNNING" {
		canProceed = false
		proceedArtifactURI = ""
	}

	return canProceed, proceedArtifactURI
}

// buildPendingInteraction returns the newest step waiting on user input (permission, question,
// file access or command approval). Interactions only matter while the cascade is RUNNING.
func buildPendingInteraction(rawResp *upstreamTrajectoryResp, steps []TrajectoryStep) *PendingInteraction {
	var pendingInteraction *PendingInteraction
	for idx := len(steps) - 1; idx >= 0; idx-- {
		s := steps[idx]
		if s.Status == "CORTEX_STEP_STATUS_WAITING" && s.RequestedInteraction != nil {
			pi := &PendingInteraction{
				TrajectoryID: rawResp.Trajectory.TrajectoryID,
				StepIndex:    idx,
			}
			req := s.RequestedInteraction
			toolName := extractToolNameFromStep(s)
			isWorkflow := toolName == "run_workflow"
			if !isWorkflow && req.Permission != nil {
				actLower := strings.ToLower(req.Permission.Resource.Action)
				descLower := strings.ToLower(req.Permission.ActionDescription)
				if strings.Contains(actLower, "workflow") || strings.Contains(descLower, "workflow") {
					isWorkflow = true
				}
			}

			if isWorkflow {
				pi.Type = "workflow_approval"
				pi.Title = "动态工作流执行申请"
				var args struct {
					Description string `json:"Description"`
					Script      string `json:"Script"`
					ScriptPath  string `json:"ScriptPath"`
				}
				tcArgs := ""
				if s.ToolCall != nil {
					tcArgs = s.ToolCall.ArgumentsJson
				} else if s.Metadata.ToolCall != nil {
					tcArgs = s.Metadata.ToolCall.ArgumentsJson
				}
				if tcArgs != "" {
					_ = json.Unmarshal([]byte(tcArgs), &args)
				}
				desc := args.Description
				if desc == "" && req.Permission != nil {
					desc = req.Permission.ActionDescription
				}
				if desc == "" {
					desc = "执行多智能体动态工作流编排脚本"
				}
				pi.Description = desc
				pi.Target = args.ScriptPath

				phases := extractPhasesFromScript(args.Script)
				concurrency := estimateConcurrencyFromScript(args.Script)
				pi.WorkflowApproval = &WorkflowApprovalDetails{
					Description:     desc,
					Script:          args.Script,
					ScriptPath:      args.ScriptPath,
					EstimatedPhases: phases,
					MaxConcurrency:  concurrency,
				}
				applyPermissionOptions(pi)
				if req.Permission != nil {
					filterPermissionOptionsByScope(pi, req.Permission.ApprovalScopeFilter)
				}
			} else if req.Permission != nil {
				pi.Type = "permission"
				pi.Action = req.Permission.Resource.Action
				pi.Target = req.Permission.Resource.Target
				pi.Description = req.Permission.ActionDescription

				if pg := parsePermissionGrant(pi.Action, pi.Target, pi.Description); pg != nil {
					pi.PermissionGrant = pg
					if pg.Binary == "git" {
						if pg.Branch != "" {
							pi.Title = fmt.Sprintf("Git 权限申请：允许向分支 %s 执行 %s？", pg.Branch, pg.Action)
						} else {
							pi.Title = fmt.Sprintf("Git 权限申请：允许执行 %s？", pg.Action)
						}
					} else if pg.Binary == "gh" {
						repoStr := pg.Repo
						if pg.Org != "" && pg.Repo != "" {
							repoStr = pg.Org + "/" + pg.Repo
						}
						if repoStr != "" {
							pi.Title = fmt.Sprintf("GitHub 权限申请：针对 %s 执行 %s？", repoStr, pg.Action)
						} else {
							pi.Title = fmt.Sprintf("GitHub 权限申请：允许 %s 操作？", pg.Action)
						}
					} else {
						pi.Title = fmt.Sprintf("安全权限申请：%s (%s)", pi.Action, pi.Target)
					}
				} else {
					actionLower := strings.ToLower(pi.Action)
					if strings.Contains(actionLower, "read") {
						pi.Title = "Allow read access to this path?"
					} else if strings.Contains(actionLower, "command") {
						pi.Title = "Allow executing this command?"
					} else if strings.Contains(actionLower, "write") || strings.Contains(actionLower, "edit") {
						pi.Title = "Allow write access to this path?"
					} else if pi.Description != "" {
						pi.Title = "Allow: " + pi.Description + "?"
					} else {
						pi.Title = fmt.Sprintf("Allow %s access?", pi.Action)
					}
				}

				persistBlocked := strings.EqualFold(strings.TrimSpace(req.Permission.PersistSuggestionType), "PERSIST_SUGGESTION_TYPE_BLOCKED")
				actionLower := strings.ToLower(pi.Action)
				isOutsideWriteAction := !persistBlocked && (strings.Contains(actionLower, "write") || strings.Contains(actionLower, "edit") || strings.Contains(actionLower, "create"))
				if isOutsideWriteAction {
					if dirScope := suggestedOutsideDirectoryScope(pi.Target, rawResp.Trajectory.WorkspaceUris, false); dirScope != "" {
						pi.SuggestedDirectoryScope = dirScope
						applyDirectoryScopedPermissionOptions(pi, dirScope)
					} else {
						applyPermissionOptions(pi)
					}
				} else {
					applyPermissionOptions(pi)
				}
				filterPermissionOptionsByScope(pi, req.Permission.ApprovalScopeFilter)
				if persistBlocked || isBrowserUploadPermissionTarget(pi.Target) {
					filterPermissionOptionsByScope(pi, []string{"PERMISSION_SCOPE_ONCE"})
				} else if isBrowserVenuePermissionTarget(pi.Target) {
					filterPermissionOptionsByScope(pi, []string{"PERMISSION_SCOPE_ONCE", "PERMISSION_SCOPE_CONVERSATION"})
				}
			} else if req.AskQuestion != nil && len(req.AskQuestion.Questions) > 0 {
				pi.Type = "ask_question"
				var questions []InteractionQuestion
				for _, qItem := range req.AskQuestion.Questions {
					iq := InteractionQuestion{
						Question:           qItem.Question,
						IsMultiSelect:      qItem.IsMultiSelect,
						HasWriteIn:         true,
						WriteInLabel:       "Other",
						WriteInPlaceholder: "(write in your response)",
					}
					for idx, opt := range qItem.Options {
						optID := opt.ID
						if optID == "" {
							optID = fmt.Sprintf("%d", idx+1)
						}
						iq.Options = append(iq.Options, InteractionOption{
							ID:   optID,
							Text: opt.Text,
						})
					}
					if len(iq.Options) > 0 {
						iq.DefaultOptionID = iq.Options[0].ID
					}
					questions = append(questions, iq)
				}
				pi.Questions = questions

				// For backward compatibility with clients that only inspect top-level single question:
				q0 := questions[0]
				pi.Title = q0.Question
				pi.IsMultiSelect = q0.IsMultiSelect
				pi.Options = q0.Options
				pi.DefaultOptionID = q0.DefaultOptionID
				pi.HasWriteIn = true
				pi.WriteInLabel = "Other"
				pi.WriteInPlaceholder = "(write in your response)"
			} else if req.FilePermission != nil {
				pi.Type = "file_permission"
				pi.Target = req.FilePermission.AbsolutePathURI
				pi.Title = "Allow access to this file outside workspace?"
				if dirScope := suggestedOutsideDirectoryScope(pi.Target, rawResp.Trajectory.WorkspaceUris, true); dirScope != "" {
					pi.SuggestedDirectoryScope = dirScope
					applyDirectoryScopedPermissionOptions(pi, dirScope)
				} else {
					applyPermissionOptions(pi)
				}
			} else if req.RunCommand != nil {
				pi.Type = "run_command"
				pi.Target = req.RunCommand.CommandLine
				pi.Title = "Confirm command execution"
				pi.Options = []InteractionOption{
					{ID: "1", Text: "Yes, run command", Scope: 1},
					{ID: "2", Text: "No", IsDeny: true},
				}
				applyDenyWriteIn(pi)
			} else if req.ApprovalInteraction != nil {
				pi.Type = "approval"
				pi.Title = "操作审批确认"
				if req.ApprovalInteraction.Title != "" {
					pi.Title = req.ApprovalInteraction.Title
				}
				if req.ApprovalInteraction.Description != "" {
					pi.Description = req.ApprovalInteraction.Description
				}
				descLower := strings.ToLower(pi.Description + " " + pi.Title)
				if strings.Contains(descLower, "download") || strings.Contains(descLower, "下载") {
					pi.Type = "browser_download"
					if pi.Title == "操作审批确认" {
						pi.Title = "浏览器文件下载审批"
					}
				}
				pi.Options = []InteractionOption{
					{ID: "1", Text: "允许 (Allow)", Scope: 1},
					{ID: "2", Text: "拒绝 (Deny)", IsDeny: true},
				}
				applyDenyWriteIn(pi)
			} else if req.Mcp != nil {
				pi.Type = "mcp"
				pi.Title = "MCP 工具调用确认"
				mcpLabel := ""
				if s.McpTool != nil && s.McpTool.ToolName != "" {
					if s.McpTool.ServerName != "" {
						mcpLabel = s.McpTool.ServerName + "/" + s.McpTool.ToolName
					} else {
						mcpLabel = s.McpTool.ToolName
					}
					if s.McpTool.ArgumentsJson != "" {
						pi.Target = s.McpTool.ArgumentsJson
					}
				} else if tn := extractToolNameFromStep(s); tn != "" && tn != "mcp_tool" && tn != "run_command" {
					mcpLabel = tn
				}
				if mcpLabel != "" {
					pi.Title = "MCP 工具调用确认：" + mcpLabel
				}
				if pi.Target == "" {
					if args := extractStepToolArgsJSON(s); args != "" {
						pi.Target = args
					}
				}
				pi.ToolArguments = formatInteractionToolArguments(pi.Target)
				pi.Options = []InteractionOption{
					{ID: "1", Text: "允许执行", Scope: 1},
					{ID: "2", Text: "拒绝", IsDeny: true},
				}
				applyDenyWriteIn(pi)
			} else if req.Elicitation != nil {
				pi.Type = "elicitation"
				pi.Title = "MCP 补充信息输入"
				if req.Elicitation.ServerName != "" {
					pi.Title = fmt.Sprintf("MCP 补充信息 (%s)", req.Elicitation.ServerName)
				}
				if req.Elicitation.Message != "" {
					pi.Description = req.Elicitation.Message
				}
				if req.Elicitation.URL != "" {
					pi.Target = req.Elicitation.URL
				}
				rawArgs := ""
				if s.McpTool != nil && strings.TrimSpace(s.McpTool.ArgumentsJson) != "" {
					rawArgs = s.McpTool.ArgumentsJson
				} else {
					rawArgs = extractStepToolArgsJSON(s)
				}
				pi.ToolArguments = formatInteractionToolArguments(rawArgs)
				applyElicitationSchema(pi, req.Elicitation.RequestedSchemaJSON, req.Elicitation.Message)
			} else if req.SendCommandInput != nil {
				pi.Type = "send_command_input"
				pi.Title = firstNonEmptyInteractionText(req.SendCommandInput.Title, "Confirm terminal input")
				pi.Description = strings.TrimSpace(req.SendCommandInput.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.SendCommandInput.CommandLine,
					extractInteractionTargetFromStep(s, "Input", "input", "CommandLine", "commandLine", "command", "CommandId"),
				)
				if pi.Target == "" && s.RunCommand != nil {
					pi.Target = strings.TrimSpace(s.RunCommand.CommandLine)
				}
				pi.ToolArguments = formatInteractionToolArguments(extractStepToolArgsJSON(s))
				applySimpleConfirmOptions(pi)
			} else if req.OpenBrowserUrl != nil {
				pi.Type = "open_browser_url"
				pi.Title = firstNonEmptyInteractionText(req.OpenBrowserUrl.Title, "Allow opening browser URL?")
				pi.Description = strings.TrimSpace(req.OpenBrowserUrl.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.OpenBrowserUrl.URL,
					extractInteractionTargetFromStep(s, "Url", "url", "URL", "targetUrl"),
				)
				pi.ToolArguments = formatInteractionToolArguments(extractStepToolArgsJSON(s))
				applySimpleConfirmOptions(pi)
			} else if req.BrowserAction != nil {
				pi.Type = "browser_action"
				pi.Title = firstNonEmptyInteractionText(req.BrowserAction.Title, "Allow browser action?")
				pi.Description = strings.TrimSpace(req.BrowserAction.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.BrowserAction.URL,
					extractInteractionTargetFromStep(s, "Url", "url", "URL", "Action", "action", "Task", "task"),
				)
				pi.ToolArguments = formatInteractionToolArguments(extractStepToolArgsJSON(s))
				applySimpleConfirmOptions(pi)
			} else if req.OpenBrowserSetup != nil {
				pi.Type = "open_browser_setup"
				pi.Title = firstNonEmptyInteractionText(req.OpenBrowserSetup.Title, "Allow browser setup?")
				pi.Description = strings.TrimSpace(req.OpenBrowserSetup.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.OpenBrowserSetup.URL,
					extractInteractionTargetFromStep(s, "Url", "url", "URL"),
				)
				applySimpleConfirmOptions(pi)
			} else if req.ConfirmBrowserSetup != nil {
				pi.Type = "confirm_browser_setup"
				pi.Title = firstNonEmptyInteractionText(req.ConfirmBrowserSetup.Title, "Confirm browser setup")
				pi.Description = strings.TrimSpace(req.ConfirmBrowserSetup.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.ConfirmBrowserSetup.URL,
					extractInteractionTargetFromStep(s, "Url", "url", "URL"),
				)
				applySimpleConfirmOptions(pi)
			} else if req.ExecuteBrowserJavascript != nil {
				pi.Type = "execute_browser_javascript"
				pi.Title = firstNonEmptyInteractionText(req.ExecuteBrowserJavascript.Title, "Allow executing browser JavaScript?")
				pi.Description = strings.TrimSpace(req.ExecuteBrowserJavascript.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.ExecuteBrowserJavascript.URL,
					extractInteractionTargetFromStep(s, "Javascript", "javascript", "Script", "script", "Url", "url"),
				)
				pi.ToolArguments = formatInteractionToolArguments(extractStepToolArgsJSON(s))
				applySimpleConfirmOptions(pi)
			} else if req.CaptureBrowserScreenshot != nil {
				pi.Type = "capture_browser_screenshot"
				pi.Title = firstNonEmptyInteractionText(req.CaptureBrowserScreenshot.Title, "Allow capturing browser screenshot?")
				pi.Description = strings.TrimSpace(req.CaptureBrowserScreenshot.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.CaptureBrowserScreenshot.URL,
					extractInteractionTargetFromStep(s, "Url", "url", "URL", "PageId", "pageId"),
				)
				applySimpleConfirmOptions(pi)
			} else if req.ClickBrowserPixel != nil {
				pi.Type = "click_browser_pixel"
				pi.Title = firstNonEmptyInteractionText(req.ClickBrowserPixel.Title, "Allow clicking in browser?")
				pi.Description = strings.TrimSpace(req.ClickBrowserPixel.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.ClickBrowserPixel.URL,
					extractInteractionTargetFromStep(s, "Url", "url", "URL", "PageId", "pageId"),
				)
				pi.ToolArguments = formatInteractionToolArguments(extractStepToolArgsJSON(s))
				applySimpleConfirmOptions(pi)
			} else if req.ReadUrlContent != nil {
				pi.Type = "read_url_content"
				pi.Title = firstNonEmptyInteractionText(req.ReadUrlContent.Title, "Allow reading URL content?")
				pi.Description = strings.TrimSpace(req.ReadUrlContent.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.ReadUrlContent.URL,
					extractInteractionTargetFromStep(s, "Url", "url", "URL"),
				)
				pi.ToolArguments = formatInteractionToolArguments(extractStepToolArgsJSON(s))
				applySimpleConfirmOptions(pi)
			} else if req.RunExtensionCode != nil {
				pi.Type = "run_extension_code"
				pi.Title = firstNonEmptyInteractionText(req.RunExtensionCode.Title, "Allow running extension code?")
				pi.Description = strings.TrimSpace(req.RunExtensionCode.Description)
				pi.Target = firstNonEmptyInteractionText(
					req.RunExtensionCode.CommandLine,
					extractInteractionTargetFromStep(s, "Code", "code", "Script", "script", "Command", "command"),
				)
				pi.ToolArguments = formatInteractionToolArguments(extractStepToolArgsJSON(s))
				applySimpleConfirmOptions(pi)
			} else if req.Deploy != nil {
				pi.Type = "deploy"
				pi.Title = "Confirm deployment"
				pi.Target = extractInteractionTargetFromStep(s, "ProjectPath", "projectPath", "Target", "target", "Subdomain", "subdomain")
				if len(req.Deploy.DeployTargetOptions) > 0 {
					for i, opt := range req.Deploy.DeployTargetOptions {
						trimmed := strings.TrimSpace(opt)
						if trimmed == "" {
							continue
						}
						pi.Options = append(pi.Options, InteractionOption{
							ID:    fmt.Sprintf("%d", i+1),
							Text:  trimmed,
							Scope: 1,
						})
					}
					pi.Options = append(pi.Options, InteractionOption{
						ID:     fmt.Sprintf("%d", len(pi.Options)+1),
						Text:   "No",
						IsDeny: true,
					})
					applyDenyWriteIn(pi)
				} else {
					applySimpleConfirmOptions(pi)
				}
			} else {
				// Empty RequestedInteraction object with no recognized oneof field: keep scanning
				// earlier waiting steps instead of returning a broken zero-option shell.
				continue
			}
			pi.ApprovalPreview = buildApprovalPreview(pi, s, rawResp.Trajectory.WorkspaceUris)
			pendingInteraction = pi
			break
		}
	}
	if !isActiveInteractionRunStatus(rawResp.Status) {
		pendingInteraction = nil
	}
	return pendingInteraction
}

func isActiveInteractionRunStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "CASCADE_RUN_STATUS_RUNNING",
		"CASCADE_RUN_STATUS_WAITING_FOR_USER",
		"CASCADE_RUN_STATUS_BUSY",
		"CASCADE_RUN_STATUS_TASK_RUNNING":
		return true
	default:
		return false
	}
}

func applySimpleConfirmOptions(pi *PendingInteraction) {
	pi.Options = []InteractionOption{
		{ID: "1", Text: "Yes, allow this time", Scope: 1},
		{ID: "2", Text: "No", IsDeny: true},
	}
	applyDenyWriteIn(pi)
}

func firstNonEmptyInteractionText(candidates ...string) string {
	for _, c := range candidates {
		if t := strings.TrimSpace(c); t != "" {
			return t
		}
	}
	return ""
}

func extractInteractionTargetFromStep(s TrajectoryStep, keys ...string) string {
	rawArgs := extractStepToolArgsJSON(s)
	if rawArgs != "" {
		var m map[string]interface{}
		if json.Unmarshal([]byte(rawArgs), &m) == nil && len(m) > 0 {
			for _, k := range keys {
				if v, ok := m[k]; ok {
					if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
						return strings.TrimSpace(str)
					}
				}
			}
		}
	}
	if s.Generic != nil && len(s.Generic.Args) > 0 {
		for _, k := range keys {
			if raw, ok := s.Generic.Args[k]; ok && len(raw) > 0 {
				var str string
				if json.Unmarshal(raw, &str) == nil && strings.TrimSpace(str) != "" {
					return strings.TrimSpace(str)
				}
			}
		}
	}
	return ""
}

// buildQueuedMessages lists user messages queued while the agent is busy, dropping internal
// agent traffic and entries already reflected in the trajectory.
func (p *Proxy) buildQueuedMessages(rawResp *upstreamTrajectoryResp, steps []TrajectoryStep, allMessages []CascadeMessageItem) []QueuedMessageItem {
	queuedMessages := []QueuedMessageItem{}
	for _, pam := range rawResp.PendingAgentMessages {
		if isInternalAgentMessage(pam.HideFromUser, pam.Sender, pam.SourceMetadata, pam.Content) {
			continue
		}
		if pam.DeliveryStrategy != nil && !isQueuedDeliveryStrategy(pam.DeliveryStrategy) {
			continue
		}
		uMsg := upstreamAgentMessage{
			ID:               pam.ID,
			Sender:           pam.Sender,
			Timestamp:        pam.Timestamp,
			HideFromUser:     pam.HideFromUser,
			Content:          pam.Content,
			StepPayload:      pam.StepPayload,
			DeliveryStrategy: pam.DeliveryStrategy,
			SourceMetadata:   pam.SourceMetadata,
		}
		text := extractQueuedMessageText(uMsg)
		media, imageUrls := extractQueuedMessageMedia(uMsg)
		if (text != "" || len(media) > 0 || len(imageUrls) > 0) && !isInternalAgentMessage(false, "", nil, text) {
			queuedMessages = append(queuedMessages, QueuedMessageItem{
				ID:              pam.ID,
				Text:            text,
				ClientMessageID: extractQueuedClientMessageID(uMsg),
				CreatedAt:       parseAgentMessageTimestamp(pam.Timestamp),
				Media:           media,
				ImageURLs:       imageUrls,
			})
		}
	}
	queuedMessages = p.FilterQueuedMessagesAgainstTrajectory(rawResp.Trajectory.CascadeID, queuedMessages, steps, allMessages)
	return queuedMessages
}

// StepBackgroundTaskID returns the explicit background task ID carried by a step,
// checking TaskDetails.ID first and then any "with task id: <id>" notice in step text.
func StepBackgroundTaskID(s TrajectoryStep) string {
	if s.TaskDetails != nil {
		if id := strings.TrimSpace(s.TaskDetails.ID); id != "" {
			return id
		}
	}
	var texts []string
	if s.Content != "" {
		texts = append(texts, s.Content)
	}
	if s.SystemMessage != nil {
		if s.SystemMessage.Content != "" {
			texts = append(texts, s.SystemMessage.Content)
		}
		if s.SystemMessage.Message != "" {
			texts = append(texts, s.SystemMessage.Message)
		}
	}
	if s.RunCommand != nil {
		for _, out := range []*TrajectoryCommandOutput{s.RunCommand.CombinedOutput, s.RunCommand.StdoutOutput, s.RunCommand.StderrOutput} {
			if out != nil && out.Full != "" {
				texts = append(texts, out.Full)
			}
		}
	}
	for _, txt := range texts {
		if m := backgroundTaskIDRegex.FindStringSubmatch(txt); len(m) >= 2 {
			if id := strings.TrimSpace(m[1]); id != "" {
				return id
			}
		}
	}
	return ""
}

func extractSystemMessageBlocks(text string) []string {
	if !strings.Contains(text, "<SYSTEM_MESSAGE>") && !strings.Contains(text, "<system_message>") {
		return nil
	}
	blocks := systemMessageTagRegex.FindAllString(text, -1)
	if len(blocks) > 0 {
		return blocks
	}
	if idx := strings.Index(strings.ToUpper(text), "<SYSTEM_MESSAGE>"); idx >= 0 {
		return []string{text[idx:]}
	}
	return nil
}

func extractSystemMessageTaskCompletions(s TrajectoryStep) []string {
	var sources []string
	if s.SystemMessage != nil {
		if t := strings.TrimSpace(s.SystemMessage.Content); t != "" {
			sources = append(sources, t)
		}
		if t := strings.TrimSpace(s.SystemMessage.Message); t != "" {
			sources = append(sources, t)
		}
	}
	if s.Type == "CORTEX_STEP_TYPE_SYSTEM_MESSAGE" {
		if t := strings.TrimSpace(s.Content); t != "" {
			sources = append(sources, t)
		}
	} else if s.Content != "" {
		if blocks := extractSystemMessageBlocks(s.Content); len(blocks) > 0 {
			sources = append(sources, blocks...)
		}
	}
	if s.PlannerResponse != nil && s.PlannerResponse.Response != "" {
		if blocks := extractSystemMessageBlocks(s.PlannerResponse.Response); len(blocks) > 0 {
			sources = append(sources, blocks...)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	var ids []string
	for _, src := range sources {
		matches := taskCompletedNoticeRegex.FindAllStringSubmatch(src, -1)
		for _, m := range matches {
			if len(m) >= 2 {
				if id := strings.TrimSpace(m[1]); id != "" {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}

func taskIDsMatch(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if !strings.Contains(a, "/") && strings.HasSuffix(b, "/"+a) {
		return true
	}
	if !strings.Contains(b, "/") && strings.HasSuffix(a, "/"+b) {
		return true
	}
	return false
}

// IsBackgroundTaskCompletedInRange reports whether steps[startIdx..endIdx] (inclusive)
// contains a SYSTEM_MESSAGE completion/cancellation notice for taskID.
// When taskID is empty, it reports whether any background task completion/cancellation
// SYSTEM_MESSAGE exists in that range.
func IsBackgroundTaskCompletedInRange(steps []TrajectoryStep, startIdx, endIdx int, taskID string) bool {
	if len(steps) == 0 {
		return false
	}
	if startIdx < 0 {
		startIdx = 0
	}
	if endIdx >= len(steps) {
		endIdx = len(steps) - 1
	}
	if startIdx > endIdx {
		return false
	}
	target := strings.TrimSpace(taskID)
	for j := startIdx; j <= endIdx; j++ {
		completedIDs := extractSystemMessageTaskCompletions(steps[j])
		if len(completedIDs) == 0 {
			continue
		}
		if target == "" {
			return true
		}
		for _, cid := range completedIDs {
			if taskIDsMatch(cid, target) {
				return true
			}
		}
	}
	return false
}

// buildRunningTasks lists steps still RUNNING (background commands) with their best-effort command line.
// Standing daemons (IsDaemon=true) are preserved across turns; non-daemon RUNNING steps from
// superseded turns (idx < lastUserInputIdx) or already resolved by a subsequent SYSTEM_MESSAGE
// completion/cancellation notice are ignored.
func buildRunningTasks(steps []TrajectoryStep) []RunningTaskItem {
	lastUserIdx := lastUserInputIndex(steps)
	var runningTasks []RunningTaskItem
	for idx, s := range steps {
		if s.Status != "CORTEX_STEP_STATUS_RUNNING" {
			continue
		}
		isDaemon := IsDaemonStep(s)
		explicitTaskID := StepBackgroundTaskID(s)
		if !isDaemon && idx < lastUserIdx {
			continue
		}
		if explicitTaskID != "" && IsBackgroundTaskCompletedInRange(steps, idx+1, len(steps)-1, explicitTaskID) {
			continue
		}

		stepIdx := idx
		if s.Metadata.SourceTrajectoryStepInfo != nil && s.Metadata.SourceTrajectoryStepInfo.StepIndex > 0 {
			stepIdx = s.Metadata.SourceTrajectoryStepInfo.StepIndex
		}

		cmdLine := ""
		toolName := "run_command"
		taskID := fmt.Sprintf("task-%d", stepIdx)
		logURI := ""

		if explicitTaskID != "" {
			taskID = explicitTaskID
		}
		if s.TaskDetails != nil {
			if s.TaskDetails.Description != "" {
				cmdLine = s.TaskDetails.Description
			}
			if s.TaskDetails.LogURI != "" {
				logURI = s.TaskDetails.LogURI
			}
		}
		if cmdLine == "" && s.RunCommand != nil {
			if s.RunCommand.CommandLine != "" {
				cmdLine = s.RunCommand.CommandLine
			} else if s.RunCommand.ProposedCommandLine != "" {
				cmdLine = s.RunCommand.ProposedCommandLine
			}
		}
		if s.Metadata.ToolCall != nil && s.Metadata.ToolCall.Name != "" {
			toolName = s.Metadata.ToolCall.Name
		}

		if cmdLine == "" && s.Metadata.ToolCall != nil {
			cmdLine = s.Metadata.ToolCall.ArgumentsJson
		}
		if cmdLine == "" {
			cmdLine = s.Metadata.ToolAction
		}

		toolSummary := s.Metadata.ToolSummary
		if toolSummary == "" {
			if rawArgs := extractStepToolArgsJSON(s); rawArgs != "" && strings.Contains(rawArgs, "toolSummary") {
				var argMeta struct {
					ToolSummary string `json:"toolSummary"`
				}
				if err := json.Unmarshal([]byte(rawArgs), &argMeta); err == nil && argMeta.ToolSummary != "" {
					toolSummary = argMeta.ToolSummary
				}
			}
		}

		runningTasks = append(runningTasks, RunningTaskItem{
			ID:          taskID,
			StepIndex:   stepIdx,
			ToolName:    toolName,
			CommandLine: cmdLine,
			ToolSummary: toolSummary,
			ToolAction:  s.Metadata.ToolAction,
			LogURI:      logURI,
			StartedAt:   s.Metadata.CreatedAt,
			IsDaemon:    isDaemon,
		})
	}
	return runningTasks
}

// hasActiveStepInCurrentTurn reports whether the latest turn (after lastUserInputIdx)
// contains any non-daemon step still actively RUNNING / PENDING / WAITING / GENERATING
// (excluding ERROR_MESSAGE steps and background tasks already resolved by a later SYSTEM_MESSAGE).
func hasActiveStepInCurrentTurn(steps []TrajectoryStep, lastUserInputIdx int) bool {
	start := lastUserInputIdx + 1
	if start < 0 {
		start = 0
	}
	for i := start; i < len(steps); i++ {
		s := steps[i]
		if s.Type == "CORTEX_STEP_TYPE_ERROR_MESSAGE" {
			continue
		}
		switch s.Status {
		case "CORTEX_STEP_STATUS_RUNNING":
			if IsDaemonStep(s) {
				continue
			}
			if taskID := StepBackgroundTaskID(s); taskID != "" &&
				IsBackgroundTaskCompletedInRange(steps, i+1, len(steps)-1, taskID) {
				continue
			}
			return true
		case "CORTEX_STEP_STATUS_PENDING", "CORTEX_STEP_STATUS_WAITING", "CORTEX_STEP_STATUS_GENERATING":
			if !IsDaemonStep(s) {
				if taskID := StepBackgroundTaskID(s); taskID != "" &&
					IsBackgroundTaskCompletedInRange(steps, i+1, len(steps)-1, taskID) {
					continue
				}
			}
			return true
		}
	}
	return false
}

// resolveFinalStatus derives the effective run status and error text, scoped strictly to the
// latest turn: errors from earlier turns that were recovered must not mark the session as errored.
// When upstream still reports an active running status and the trailing error step represents a
// recoverable backoff retry (or another step in the latest turn is still GENERATING/RUNNING),
// the session stays in its active running status so clients and watchers do not prematurely treat
// in-flight retries as terminal failures.
func resolveFinalStatus(status string, steps []TrajectoryStep, lastUserInputIdx int) (string, string) {
	latestTurnHasError := false
	var latestTurnErrorText string
	var latestTurnErrorStep *TrajectoryStep
	for i := len(steps) - 1; i > lastUserInputIdx; i-- {
		s := steps[i]
		if s.Type == "CORTEX_STEP_TYPE_ERROR_MESSAGE" {
			if isUserVisibleError(s) {
				latestTurnHasError = true
				sCopy := s
				latestTurnErrorStep = &sCopy
				raw := extractErrorText(s)
				parsed := parseAttemptError(raw)
				if parsed.isAttempt {
					latestTurnErrorText = formatAttemptError(parsed.prefix, parsed.attempt, parsed.maxAttempts, parsed.baseError)
				} else {
					latestTurnErrorText = raw
				}
			}
			break
		} else if s.Type == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" || s.RunCommand != nil || s.CodeAction != nil || s.TaskDetails != nil || s.McpTool != nil {
			// A subsequent step was executed after any earlier error; not terminated by error
			break
		}
	}

	finalStatus := status
	if isActiveInteractionRunStatus(status) {
		if len(steps) > 0 && steps[len(steps)-1].Type == "CORTEX_STEP_TYPE_ERROR_MESSAGE" && latestTurnHasError {
			if !hasActiveStepInCurrentTurn(steps, lastUserInputIdx) &&
				!isRecoverableRunningRetryErrorStep(latestTurnErrorStep, latestTurnErrorText) {
				finalStatus = "CASCADE_RUN_STATUS_ERROR"
			}
		}
	} else if latestTurnHasError {
		finalStatus = "CASCADE_RUN_STATUS_ERROR"
	}

	if finalStatus != "CASCADE_RUN_STATUS_ERROR" {
		latestTurnErrorText = ""
	}

	return finalStatus, latestTurnErrorText
}

// applyDenyWriteIn marks the first option as default and turns "No" into a write-in that lets
// the user tell the agent what to do instead.
func applyDenyWriteIn(pi *PendingInteraction) {
	pi.DefaultOptionID = "1"
	pi.HasWriteIn = true
	pi.WriteInLabel = "No"
	pi.WriteInPlaceholder = "(tell the agent what to do instead)"
}

// formatInteractionToolArguments normalizes and pretty-prints MCP tool arguments JSON (bounded to 16 KiB)
// so clients can render Antigravity 2.42+ "Show tool arguments" disclosures consistently across platforms.
func formatInteractionToolArguments(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return ""
	}
	const maxArgBytes = 16 * 1024
	if json.Valid([]byte(trimmed)) {
		var buf bytes.Buffer
		if err := json.Indent(&buf, []byte(trimmed), "", "  "); err == nil {
			trimmed = buf.String()
		}
	}
	if len(trimmed) > maxArgBytes {
		return truncateGraphemeSafe(trimmed, maxArgBytes, "…")
	}
	return trimmed
}

// applyPermissionOptions installs the standard allow-once / allow-always / deny choices.
func applyPermissionOptions(pi *PendingInteraction) {
	pi.Options = []InteractionOption{
		{ID: "1", Text: "Yes, allow this time", Scope: 1},
		{ID: "2", Text: "Yes, and always allow in this conversation", Scope: 2},
		{ID: "3", Text: "Yes, and always allow in this project", Scope: 3},
		{ID: "4", Text: "Yes, and always allow", Scope: 4},
		{ID: "5", Text: "No", IsDeny: true},
	}
	applyDenyWriteIn(pi)
}

// normalizeArtifactURI promotes bare POSIX or Windows absolute paths to file:// URIs
// while preserving already-prefixed URIs so artifact cards deduplicate consistently across OSes.
func normalizeArtifactURI(raw string) string {
	uri := strings.TrimSpace(raw)
	if uri == "" {
		return ""
	}
	if len(uri) >= len("file://") && strings.EqualFold(uri[:len("file://")], "file://") {
		return uri
	}
	if strings.HasPrefix(uri, "/") {
		return "file://" + uri
	}
	if filepath.IsAbs(uri) || (len(uri) >= 3 && isWindowsDriveLetter(uri[0]) && uri[1] == ':' && (uri[2] == '\\' || uri[2] == '/')) {
		return filePathToURI(uri)
	}
	return uri
}

// suggestedOutsideDirectoryScope derives a directory-level glob suggestion (e.g. "~/notes/*")
// for Antigravity 2.35+ outside-project file write prompts so users can approve a folder scope
// instead of repeatedly approving single files.
func suggestedOutsideDirectoryScope(rawTarget string, workspaceURIs []string, alwaysOutside bool) string {
	clean := strings.TrimSpace(rawTarget)
	if clean == "" {
		return ""
	}
	if len(clean) >= len("file://") && strings.EqualFold(clean[:len("file://")], "file://") {
		clean = uriToFilePath(clean)
	}
	if strings.HasPrefix(clean, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			clean = filepath.Join(home, clean[2:])
		}
	}
	if strings.Contains(clean, "*") {
		return ""
	}
	cleanSlash := cleanSlashPath(clean)
	if !isAbsSlashPath(cleanSlash) {
		return ""
	}
	if !alwaysOutside && len(workspaceURIs) > 0 {
		for _, ws := range workspaceURIs {
			wsSlash := cleanSlashPath(uriToFilePath(ws))
			if wsSlash == "" || wsSlash == "." || wsSlash == "/" {
				continue
			}
			if _, _, inside := matchWorkspaceSlashPrefix(cleanSlash, wsSlash); inside {
				return ""
			}
		}
	}
	dir := path.Dir(cleanSlash)
	if dir == "" || dir == "." || dir == "/" || dir == cleanSlash {
		return ""
	}
	if isWindowsDriveSlashPath(dir) && len(strings.TrimRight(dir, "/")) == 2 {
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		homeSlash := cleanSlashPath(home)
		if rel, exact, inside := matchWorkspaceSlashPrefix(dir, homeSlash); inside {
			if exact || rel == "" {
				return ""
			}
			return "~/" + rel + "/*"
		}
	}
	return dir + "/*"
}

// applyDirectoryScopedPermissionOptions suggests directory-level scopes for outside-project file prompts.
func applyDirectoryScopedPermissionOptions(pi *PendingInteraction, dirScope string) {
	pi.Options = []InteractionOption{
		{ID: "1", Text: "Yes, allow this time", Scope: 1},
		{ID: "2", Text: fmt.Sprintf("Yes, allow %s in this conversation", dirScope), Scope: 2},
		{ID: "3", Text: fmt.Sprintf("Yes, always allow %s in this project", dirScope), Scope: 3},
		{ID: "4", Text: fmt.Sprintf("Yes, always allow %s", dirScope), Scope: 4},
		{ID: "5", Text: "No", IsDeny: true},
	}
	applyDenyWriteIn(pi)
}

// applyElicitationSchema maps an MCP Elicitation JSON Schema into PendingInteraction options/questions
// so existing iOS, Android, and Web cards can collect single-choice, boolean, or free-text answers.
func applyElicitationSchema(pi *PendingInteraction, schemaJSON string, fallbackMsg string) {
	type schemaProp struct {
		Type        string   `json:"type"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Enum        []string `json:"enum"`
		EnumNames   []string `json:"enumNames"`
	}
	var schema struct {
		Properties map[string]schemaProp `json:"properties"`
		Required   []string              `json:"required"`
	}
	if strings.TrimSpace(schemaJSON) != "" {
		_ = json.Unmarshal([]byte(schemaJSON), &schema)
	}

	if len(schema.Properties) > 0 {
		keys := make([]string, 0, len(schema.Properties))
		seen := make(map[string]bool, len(schema.Properties))
		for _, rk := range schema.Required {
			if _, ok := schema.Properties[rk]; ok && !seen[rk] {
				keys = append(keys, rk)
				seen[rk] = true
			}
		}
		rest := make([]string, 0, len(schema.Properties))
		for k := range schema.Properties {
			if !seen[k] {
				rest = append(rest, k)
			}
		}
		sort.Strings(rest)
		keys = append(keys, rest...)

		questions := make([]InteractionQuestion, 0, len(keys))
		for _, k := range keys {
			prop := schema.Properties[k]
			qLabel := strings.TrimSpace(prop.Title)
			if qLabel == "" {
				qLabel = strings.TrimSpace(prop.Description)
			}
			if qLabel == "" {
				qLabel = k
			}
			iq := InteractionQuestion{
				Question: qLabel,
			}
			if len(prop.Enum) > 0 {
				for idx, ev := range prop.Enum {
					txt := ev
					if idx < len(prop.EnumNames) && strings.TrimSpace(prop.EnumNames[idx]) != "" {
						txt = prop.EnumNames[idx]
					}
					iq.Options = append(iq.Options, InteractionOption{ID: ev, Text: txt})
				}
				iq.DefaultOptionID = iq.Options[0].ID
			} else if strings.EqualFold(prop.Type, "boolean") {
				iq.Options = []InteractionOption{
					{ID: "true", Text: "是 (True)"},
					{ID: "false", Text: "否 (False)"},
				}
				iq.DefaultOptionID = "true"
			} else {
				iq.Options = []InteractionOption{}
				iq.HasWriteIn = true
				iq.WriteInLabel = "填写 " + k
				iq.WriteInPlaceholder = "输入 " + qLabel + "..."
				iq.DefaultOptionID = "__write_in__"
			}
			questions = append(questions, iq)
		}

		pi.Action = strings.Join(keys, ",")
		pi.Questions = questions
		q0 := questions[0]
		if len(questions) == 1 && fallbackMsg != "" {
			pi.Title = fallbackMsg
		} else if q0.Question != "" {
			pi.Title = q0.Question
		}
		pi.Options = q0.Options
		pi.DefaultOptionID = q0.DefaultOptionID
		pi.HasWriteIn = q0.HasWriteIn
		pi.WriteInLabel = q0.WriteInLabel
		pi.WriteInPlaceholder = q0.WriteInPlaceholder
		return
	}

	// URL-mode or schema-less confirmation elicitation
	pi.Options = []InteractionOption{
		{ID: "1", Text: "确认继续", Scope: 1},
		{ID: "2", Text: "取消", IsDeny: true},
	}
	pi.DefaultOptionID = "1"
}

func parsePermissionGrant(action, target, desc string) *PermissionGrantDetails {
	action = strings.TrimSpace(action)
	target = strings.TrimSpace(target)
	parts := strings.SplitN(action, ".", 2)
	binary := ""
	act := ""
	if len(parts) == 2 {
		binary = strings.ToLower(parts[0])
		act = parts[1]
	} else {
		if strings.HasPrefix(action, "git") {
			binary = "git"
		} else if strings.HasPrefix(action, "gh") {
			binary = "gh"
		}
	}

	if binary != "git" && binary != "gh" && !strings.HasPrefix(target, "{") {
		return nil
	}

	pg := &PermissionGrantDetails{
		Protocol: "PERMISSION_GRANTS_V2",
		Binary:   binary,
		Action:   act,
		RawScope: target,
	}

	// Try unmarshaling JSON target
	if strings.HasPrefix(target, "{") {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(target), &m); err == nil {
			if v, ok := m["org"].(string); ok {
				pg.Org = v
			}
			if v, ok := m["repo"].(string); ok {
				pg.Repo = v
			}
			if v, ok := m["branch"].(string); ok {
				pg.Branch = v
			}
			if v, ok := m["pr"].(string); ok {
				pg.PR = v
			}
			if v, ok := m["path"].(string); ok {
				pg.Path = v
			}
			if v, ok := m["ref"].(string); ok {
				pg.Ref = v
			}
		}
	}

	return pg
}

var (
	phaseRegex     = regexp.MustCompile(`(?i)phase\s*\(\s*["']([^"']+)["']\s*\)`)
	agentRoleRegex = regexp.MustCompile(`(?i)agent\s*\([^)]*role\s*=\s*["']([^"']+)["'][^)]*\)`)
)

func extractPhasesFromScript(script string) []string {
	if script == "" {
		return nil
	}
	matches := phaseRegex.FindAllStringSubmatch(script, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var phases []string
	for _, m := range matches {
		if len(m) > 1 {
			p := strings.TrimSpace(m[1])
			if p != "" && !seen[p] {
				seen[p] = true
				phases = append(phases, p)
			}
		}
	}
	return phases
}

func estimateConcurrencyFromScript(script string) int {
	if script == "" {
		return 1
	}
	if strings.Contains(script, "parallel") {
		return 4 // 默认并发预估度
	}
	agents := agentRoleRegex.FindAllString(script, -1)
	if len(agents) > 1 {
		return len(agents)
	}
	return 1
}

func extractSubagentsFromScript(script string, stepIndex int) []SubagentItem {
	if script == "" {
		return nil
	}
	matches := agentRoleRegex.FindAllStringSubmatch(script, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var items []SubagentItem
	for _, m := range matches {
		if len(m) > 1 {
			role := strings.TrimSpace(m[1])
			if role != "" && !seen[role] {
				seen[role] = true
				tier := "flash"
				if strings.Contains(strings.ToLower(script), "pro") {
					tier = "pro"
				}
				items = append(items, SubagentItem{
					ConversationID: "",
					TypeName:       "self",
					Role:           role,
					ModelTier:      tier,
					StepIndex:      stepIndex,
					Status:         "pending",
					Title:          role,
				})
			}
		}
	}
	return items
}

func parseWorkflowFromStep(s TrajectoryStep, idx int) *WorkflowItem {
	tcArgs := ""
	if s.ToolCall != nil {
		tcArgs = s.ToolCall.ArgumentsJson
	} else if s.Metadata.ToolCall != nil {
		tcArgs = s.Metadata.ToolCall.ArgumentsJson
	}

	wf := &WorkflowItem{
		Status: "done",
	}

	if s.Status == "CORTEX_STEP_STATUS_RUNNING" {
		wf.Status = "running"
	} else if s.Status == "CORTEX_STEP_STATUS_ERROR" {
		wf.Status = "error"
	}

	if tcArgs != "" {
		var args struct {
			Description string `json:"Description"`
			Script      string `json:"Script"`
			ScriptPath  string `json:"ScriptPath"`
		}
		if err := json.Unmarshal([]byte(tcArgs), &args); err == nil {
			wf.Description = strings.TrimSpace(args.Description)
			wf.Script = args.Script
			wf.ScriptPath = args.ScriptPath
		}
	}

	// Extract step observation / response output
	outText := ""
	if s.PlannerResponse != nil {
		outText = s.PlannerResponse.Response
	}
	if outText == "" && s.Content != "" {
		outText = s.Content
	}
	wf.Output = strings.TrimSpace(outText)

	// Parse phases and logs from output
	if wf.Output != "" {
		lines := strings.Split(wf.Output, "\n")
		var currentPhase *WorkflowPhaseItem
		for _, line := range lines {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "[phase:") && strings.HasSuffix(line, "]") {
				pName := strings.TrimSuffix(strings.TrimPrefix(line, "[phase:"), "]")
				pName = strings.TrimSpace(pName)
				wf.Phases = append(wf.Phases, WorkflowPhaseItem{
					Name:   pName,
					Status: "done",
				})
				currentPhase = &wf.Phases[len(wf.Phases)-1]
			} else if strings.HasPrefix(line, "Phase ") && strings.Contains(line, ":") {
				parts := strings.SplitN(line, ":", 2)
				pName := strings.TrimSpace(parts[1])
				if pName == "" {
					pName = strings.TrimSpace(parts[0])
				}
				wf.Phases = append(wf.Phases, WorkflowPhaseItem{
					Name:   pName,
					Status: "done",
				})
				currentPhase = &wf.Phases[len(wf.Phases)-1]
			} else if currentPhase != nil {
				currentPhase.Logs = append(currentPhase.Logs, line)
			} else {
				wf.Logs = append(wf.Logs, line)
			}

			// Check for JSON schema result
			if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") && wf.ResultJSON == "" {
				var js json.RawMessage
				if err := json.Unmarshal([]byte(line), &js); err == nil {
					wf.ResultJSON = line
				}
			}
		}
	}

	// 如果输出尚未产生阶段，但 Python 源码包含 phase(...) 声明，静态提取预置阶段
	if len(wf.Phases) == 0 && wf.Script != "" {
		estimated := extractPhasesFromScript(wf.Script)
		for _, pName := range estimated {
			wf.Phases = append(wf.Phases, WorkflowPhaseItem{
				Name:   pName,
				Status: "pending",
			})
		}
	}

	// 动态修正各 Phase 状态
	if len(wf.Phases) > 0 {
		if wf.Status == "running" {
			hasRunning := false
			for i := range wf.Phases {
				if wf.Phases[i].Status == "running" {
					hasRunning = true
					break
				}
			}
			if !hasRunning {
				marked := false
				for i := range wf.Phases {
					if wf.Phases[i].Status == "pending" {
						wf.Phases[i].Status = "running"
						marked = true
						break
					}
				}
				if !marked {
					wf.Phases[len(wf.Phases)-1].Status = "running"
				}
			}
		} else if wf.Status == "done" {
			for i := range wf.Phases {
				wf.Phases[i].Status = "done"
			}
		} else if wf.Status == "error" {
			if len(wf.Phases) > 0 {
				wf.Phases[len(wf.Phases)-1].Status = "failed"
			}
		}
	}

	// 挂载当前步骤产生的 Subagents（兼容 INVOKE_SUBAGENT 与 GENERIC StepRenderInfo）
	var saItems []SubagentItem
	seenSA := make(map[string]struct{})
	if s.InvokeSubagent != nil && len(s.InvokeSubagent.Subagents) > 0 {
		for saIdx, sa := range s.InvokeSubagent.Subagents {
			cid := ""
			if saIdx < len(s.InvokeSubagent.Results) {
				cid = strings.TrimSpace(s.InvokeSubagent.Results[saIdx].ConversationID)
			}
			if cid != "" {
				seenSA[cid] = struct{}{}
			}
			saItems = append(saItems, SubagentItem{
				ConversationID: cid,
				TypeName:       sa.TypeName,
				Role:           sa.Role,
				Prompt:         sa.InitialPrompt,
				ModelTier:      sa.ModelTier,
				StepIndex:      idx,
				Status:         wf.Status,
				Title:          sa.Role,
			})
		}
	}
	if s.Generic != nil && s.Generic.Result != nil && s.Generic.Result.StepRenderInfo != nil {
		var renderSA []SubagentItem
		collectStepRenderInfoAgents(s.Generic.Result.StepRenderInfo, idx, seenSA, &renderSA, 0)
		for i := range renderSA {
			if renderSA[i].Status == "" {
				renderSA[i].Status = wf.Status
			}
		}
		saItems = append(saItems, renderSA...)
	}
	if len(saItems) > 0 && len(wf.Phases) > 0 {
		activeIdx := len(wf.Phases) - 1
		for i := range wf.Phases {
			if wf.Phases[i].Status == "running" {
				activeIdx = i
				break
			}
		}
		wf.Phases[activeIdx].Subagents = append(wf.Phases[activeIdx].Subagents, saItems...)
	}

	// 若尚未派生实例且源码含 agent(role=...) 声明，静态挂载预估子代理
	if len(wf.Phases) > 0 && len(wf.Phases[0].Subagents) == 0 && wf.Script != "" {
		estimatedSa := extractSubagentsFromScript(wf.Script, idx)
		if len(estimatedSa) > 0 {
			wf.Phases[0].Subagents = estimatedSa
		}
	}

	return wf
}
