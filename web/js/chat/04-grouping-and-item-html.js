function groupSteps(steps, baseOffset = 0) {
  if (!steps || !steps.length) return [];

  const items = [];
  let currentBatch = null;
  let pendingFocus = "";
  let pendingToolsStartedAt = "";
  let turnPlan = null;
  let turnPlanAnchorIdx = -1;
  let turnStartItemIdx = 0;
  let turnAnchorMs = 0;
  let markedScheduledPrompt = false;
  const sessionIsScheduled = isCascadeScheduledTask(activeCascadeId) &&
    !(typeof currentTrajectories !== "undefined" && currentTrajectories?.[activeCascadeId]?.parentConversationId);

  function flushBatch() {
    if (currentBatch && currentBatch.steps.length > 0) {
      if (pendingFocus) currentBatch.focusText = pendingFocus;
      if (pendingToolsStartedAt) {
        currentBatch.startedAt = pendingToolsStartedAt;
      }
      items.push(currentBatch);
      currentBatch = null;
      pendingToolsStartedAt = "";
    }
  }

  function insertTurnPlan() {
    if (!turnPlan || !turnPlan.items || turnPlan.items.length === 0) return;
    const planItem = {
      type: "step_plan",
      id: `item-step-plan-${turnPlan.anchorStepIndex}`,
      index: turnPlan.anchorStepIndex,
      stepPlan: turnPlan
    };
    let pos = items.length;
    while (pos > turnStartItemIdx && items[pos - 1].type === "agent") {
      pos--;
    }
    if (pos > turnStartItemIdx && items[pos - 1].type === "tools") {
      pos--;
    }
    items.splice(pos, 0, planItem);
    turnPlan = null;
    turnPlanAnchorIdx = -1;
  }

  for (let i = 0; i < steps.length; i++) {
    const absIdx = baseOffset + i;
    const s = steps[i];
    const type = s.type || "";
    const toolName = extractToolNameFromRawStep(s);

    if (toolName === "update_steps") {
      const parsedPlan = extractStepPlanFromRawStep(s, absIdx);
      if (parsedPlan) {
        if (turnPlanAnchorIdx < 0) turnPlanAnchorIdx = absIdx;
        parsedPlan.anchorStepIndex = turnPlanAnchorIdx;
        turnPlan = parsedPlan;
      }
      continue;
    }

    if (toolName === "update_focus") {
      const f = extractFocusFromRawStep(s);
      if (f) {
        pendingFocus = f;
        if (!pendingToolsStartedAt) pendingToolsStartedAt = stepCreatedTimestampWeb(s);
      }
      continue;
    }

    if (type === "CORTEX_STEP_TYPE_USER_INPUT") {
      flushBatch();
      insertTurnPlan();
      pendingFocus = "";
      pendingToolsStartedAt = "";
      const extracted = typeof extractUserInputTextAndSlashCommands === "function"
        ? extractUserInputTextAndSlashCommands(s.userInput)
        : { text: (s.userInput?.userResponse || s.userInput?.items?.[0]?.text || "").trim(), slashCommands: [], quotes: [] };
      const userText = extracted.text;
      const slashCommands = extracted.slashCommands;
      const quotes = Array.isArray(extracted.quotes) ? extracted.quotes : [];
      const hasQuotes = quotes.length > 0;
      const hasMedia = Array.isArray(s.userInput?.media) && s.userInput.media.length > 0;
      const hasImages = Array.isArray(s.userInput?.images) && s.userInput.images.length > 0;
      const isArtifactApproval = Array.isArray(s.userInput?.artifactComments) && s.userInput.artifactComments.length > 0 && !userText;
      const isSystemApprovalText = userText.startsWith("Comments on artifact URI:") || userText.includes("The user has approved this document");

      if ((userText && !isArtifactApproval && !isSystemApprovalText) || hasQuotes || hasMedia || hasImages) {
        const mediaList = [];
        const imageUrls = [];
        if (hasMedia) {
          for (const m of s.userInput.media) {
            if (m.uri) imageUrls.push(m.uri);
            if (m.thumbnail) mediaList.push(m.thumbnail);
            else if (m.inlineData) mediaList.push(m.inlineData);
          }
        }
        if (hasImages) {
          for (const img of s.userInput.images) {
            if (img.base64Data) mediaList.push(img.base64Data);
          }
        }
        const isVoicePrompt = Boolean(
          (Array.isArray(s.userInput?.tags) && s.userInput.tags.includes("voice_turn")) ||
          (typeof userText === "string" && (
            userText.includes("<talker_agent_context>") ||
            userText.includes("</talker_agent_context>") ||
            userText.includes("<voice_call_context>") ||
            userText.includes("</voice_call_context>") ||
            userText.includes("<voice_barge_in_context>") ||
            userText.includes("</voice_barge_in_context>") ||
            userText.includes("<voice_instructions>") ||
            userText.includes("</voice_instructions>") ||
            ((userText.includes("talker:") || userText.includes("voice:")) && (userText.includes("user:") || userText.includes("[202")))
          ))
        );
        const isScheduledPrompt = sessionIsScheduled && !markedScheduledPrompt && !isVoicePrompt && Boolean(userText && userText.trim());
        if (isScheduledPrompt) markedScheduledPrompt = true;
        const userTimestamp = stepCreatedTimestampWeb(s) || (typeof s.timestamp === "string" ? s.timestamp.trim() : "");
        const userParsed = MgyMessageTime.parseDate(userTimestamp);
        if (userParsed) turnAnchorMs = userParsed.getTime();
        items.push({
          type: "user",
          id: `item-user-${absIdx}`,
          index: absIdx,
          text: userText,
          slashCommands: slashCommands,
          quotes: quotes,
          media: mediaList,
          imageUrls: imageUrls,
          isScheduledTask: isScheduledPrompt,
          isVoicePrompt: isVoicePrompt,
          timestamp: userTimestamp,
          step: s
        });
      } else if (isArtifactApproval || isSystemApprovalText) {
        const approvalTs = stepCreatedTimestampWeb(s) || (typeof s.timestamp === "string" ? s.timestamp.trim() : "");
        const approvalDate = MgyMessageTime.parseDate(approvalTs);
        if (approvalDate && approvalDate.getTime() > turnAnchorMs) {
          turnAnchorMs = approvalDate.getTime();
        }
      }
      turnStartItemIdx = items.length;
    } else if (type === "CORTEX_STEP_TYPE_PLANNER_RESPONSE") {
      const p = s.plannerResponse || {};
      const rawResp = (p.response || "").trim();
      const resp = cleanInternalSystemMessage(rawResp);
      const thinking = (p.rawThinking || p.thinking || "").trim();
      const stRaw = s.status || "";
      const isPlannerActive = stRaw === "CORTEX_STEP_STATUS_RUNNING" || stRaw === "CORTEX_STEP_STATUS_GENERATING";
      const plannerToolCalls = Array.isArray(p.toolCalls) ? p.toolCalls : [];
      const isThinkRunning = isPlannerActive && !resp && !p.thinkingDuration && plannerToolCalls.length === 0;

      if (thinking) {
        if (!pendingToolsStartedAt) pendingToolsStartedAt = stepCreatedTimestampWeb(s);
        if (!currentBatch) {
          currentBatch = {
            type: "tools",
            id: `item-tools-${absIdx}`,
            index: absIdx,
            startIndex: absIdx,
            steps: [],
            toolNames: [],
            thinking: "",
            thinkingDuration: "",
            focusText: "",
            startedAt: ""
          };
        } else {
          currentBatch.index = absIdx;
        }
        currentBatch.thinking = currentBatch.thinking ? `${currentBatch.thinking}\n\n${thinking}` : thinking;
        if (p.thinkingDuration) currentBatch.thinkingDuration = p.thinkingDuration;
        currentBatch.steps.push({
          kind: "thinking",
          stepIndex: absIdx,
          name: "thinking",
          text: thinking,
          duration: p.thinkingDuration || "",
          isRunning: isThinkRunning,
          status: isThinkRunning ? "running" : "done",
          raw: s
        });
      }

      // Antigravity 2.41 parity: surface streaming tool calls being prepared inside an active
      // PLANNER_RESPONSE before individual tool execution steps materialize.
      if (isPlannerActive && !resp && plannerToolCalls.length > 0) {
        const materializedIds = new Set();
        let materializedCount = 0;
        for (let j = i + 1; j < steps.length; j++) {
          const nextType = steps[j]?.type || "";
          if (nextType === "CORTEX_STEP_TYPE_USER_INPUT" || nextType === "CORTEX_STEP_TYPE_PLANNER_RESPONSE") break;
          const mId = String(steps[j]?.metadata?.toolCall?.id || "").trim();
          if (mId) materializedIds.add(mId);
          materializedCount++;
        }
        const silentTools = new Set(["", "update_focus", "update_steps", "swarm_wait", "task_boundary"]);
        const argTargetRe = /"(?:Path|path|AbsolutePath|TargetFile|target_file|FilePath|file_path|DirectoryPath|CommandLine|command|Query|query|Pattern|pattern|Url|url|URI|uri|Description|description|ToolName|tool_name|ServerName|server_name)"\s*:\s*"((?:[^"\\]|\\.)*)(?:"|$)/;
        plannerToolCalls.forEach((tc, tcIdx) => {
          const rawName = String(tc?.name || "").trim();
          const lowerName = rawName.toLowerCase();
          if (silentTools.has(lowerName)) return;
          const tcId = String(tc?.id || "").trim();
          if (tcId && materializedIds.has(tcId)) return;
          if (!tcId && tcIdx < materializedCount) return;

          if (!pendingToolsStartedAt) pendingToolsStartedAt = stepCreatedTimestampWeb(s);
          if (!currentBatch) {
            currentBatch = {
              type: "tools",
              id: `item-tools-${absIdx}`,
              index: absIdx,
              startIndex: absIdx,
              steps: [],
              toolNames: [],
              thinking: "",
              thinkingDuration: "",
              focusText: "",
              startedAt: ""
            };
          } else {
            currentBatch.index = absIdx;
          }
          const kind = (lowerName.includes("read_file") || lowerName.includes("view_file") || lowerName.includes("read_resource")) ? "read"
            : (lowerName.includes("edit_file") || lowerName.includes("write_file") || lowerName.includes("write_to_file") || lowerName.includes("replace_file")) ? "edit"
            : (lowerName.includes("command") || lowerName.includes("terminal")) ? "terminal"
            : (lowerName.includes("grep") || lowerName.includes("search") || lowerName.includes("find_by_name")) ? "search"
            : (lowerName.includes("list_dir") || lowerName.includes("list_resources")) ? "list"
            : lowerName.includes("mcp") ? "mcp" : "other";
          const argMatch = String(tc?.argumentsJson || "").match(argTargetRe);
          let title = rawName;
          let fileUri = "";
          let fileName = "";
          let command = "";
          if (argMatch && argMatch[1]) {
            const val = argMatch[1].replace(/\\"/g, '"').replace(/\\\\/g, "\\").replace(/\\n/g, " ").trim();
            if (val) {
              if (kind === "terminal") {
                title = val.slice(0, 120);
                command = title;
              } else if (val.startsWith("/") || val.startsWith("file://")) {
                const clean = val.replace(/^file:\/\//, "");
                const base = clean.split(/[\\/]/).filter(Boolean).pop() || clean;
                title = base;
                fileUri = val;
                fileName = base;
              } else {
                title = val.slice(0, 100);
              }
            }
          }
          currentBatch.steps.push({
            stepIndex: absIdx,
            name: rawName,
            status: "running",
            kind,
            prefix: "Preparing",
            title,
            fileUri,
            fileName,
            startLine: 0,
            endLine: 0,
            additions: 0,
            deletions: 0,
            hasDiffStats: false,
            numResults: 0,
            command,
            cwd: "",
            output: "",
            numLinesAbove: 0,
            exitCode: null,
            markdown: "",
            errorText: "",
            isArtifact: false,
            raw: s
          });
          if (!currentBatch.toolNames.includes(rawName) && currentBatch.toolNames.length < 3) {
            currentBatch.toolNames.push(rawName);
          }
        });
      }

      if (resp) {
        flushBatch();
        pendingFocus = "";
        pendingToolsStartedAt = "";
        const artList = s.artifacts ? [...s.artifacts] : [];
        const completedTs = stepCompletedTimestampWeb(s);
        const createdTs = stepCreatedTimestampWeb(s);
        const agentTimestamp = completedTs || createdTs || (typeof s.timestamp === "string" ? s.timestamp.trim() : "");
        const isStepActive = stRaw === "CORTEX_STEP_STATUS_RUNNING" || stRaw === "CORTEX_STEP_STATUS_GENERATING";
        let durationMs = Number(s.durationMs || 0);
        const endDate = MgyMessageTime.parseDate(completedTs || (!isStepActive ? agentTimestamp : ""));
        if (!(Number.isFinite(durationMs) && durationMs > 0 && durationMs < 86400000)) {
          const fallbackStart = MgyMessageTime.parseDate(createdTs);
          const anchor = turnAnchorMs || (fallbackStart ? fallbackStart.getTime() : 0);
          if (endDate && anchor > 0) {
            const diff = endDate.getTime() - anchor;
            if (diff > 0 && diff < 86400000) durationMs = diff;
          }
        }
        if (endDate) turnAnchorMs = endDate.getTime();
        items.push({
          type: "agent",
          id: `item-agent-${absIdx}`,
          index: absIdx,
          text: resp,
          thinking: "",
          artifacts: artList,
          timestamp: agentTimestamp,
          completedAt: completedTs,
          durationMs: durationMs > 0 ? durationMs : 0,
          isStreaming: Boolean(isStepActive && !completedTs),
          step: s
        });
      }
    } else if (type === "CORTEX_STEP_TYPE_NOTIFY_USER" && s.notifyUser) {
      const notifyResp = cleanInternalSystemMessage((s.notifyUser.notificationContent || "").trim());
      if (notifyResp) {
        flushBatch();
        pendingFocus = "";
        pendingToolsStartedAt = "";
        const completedTs = stepCompletedTimestampWeb(s);
        const createdTs = stepCreatedTimestampWeb(s);
        const agentTimestamp = completedTs || createdTs || (typeof s.timestamp === "string" ? s.timestamp.trim() : "");
        const endDate = MgyMessageTime.parseDate(agentTimestamp);
        if (endDate) turnAnchorMs = endDate.getTime();
        items.push({
          type: "agent",
          id: `item-agent-${absIdx}`,
          index: absIdx,
          text: notifyResp,
          thinking: "",
          artifacts: s.artifacts ? [...s.artifacts] : [],
          timestamp: agentTimestamp,
          completedAt: completedTs,
          durationMs: 0,
          isStreaming: false,
          step: s
        });
      }
    } else if (type === "CORTEX_STEP_TYPE_INVOKE_SUBAGENT") {
      // 与桌面端一致：在调用位置内联展示子代理卡片；Antigravity 2.35 起连续并行启动折叠为单行可展开项
      const inv = s.invokeSubagent || {};
      const specs = Array.isArray(inv.subagents) ? inv.subagents : [];
      const validSubs = [];
      (Array.isArray(inv.results) ? inv.results : []).forEach((res, k) => {
        const conversationId = (res && res.conversationId || "").trim();
        if (!conversationId) return;
        const spec = specs[k] || {};
        validSubs.push({ conversationId, typeName: spec.typeName || "", role: spec.role || "", prompt: spec.initialPrompt || "" });
      });
      if (validSubs.length > 0) {
        flushBatch();
        for (const sub of validSubs) {
          const prev = items[items.length - 1];
          if (prev && prev.type === "subagent_group") {
            prev.subs.push(sub);
          } else if (prev && prev.type === "subagent") {
            items[items.length - 1] = {
              type: "subagent_group",
              id: `item-subagent-group-${prev.sub.conversationId}`,
              index: prev.index,
              subs: [prev.sub, sub],
              step: s
            };
          } else {
            items.push({
              type: "subagent",
              id: `item-subagent-${sub.conversationId}`,
              index: absIdx,
              sub,
              step: s
            });
          }
        }
      }
    } else if (s.workflow || type === "CORTEX_STEP_TYPE_RUN_WORKFLOW" || (s.toolCall && s.toolCall.name === "run_workflow")) {
      flushBatch();
      let wfData = s.workflow;
      if (!wfData && s.toolCall) {
        let args = {};
        try { args = JSON.parse(s.toolCall.argumentsJson || "{}"); } catch (e) {}
        wfData = {
          description: args.description || args.Description || "动态多智能体工作流",
          script: args.script || args.Script || "",
          scriptPath: args.scriptPath || args.ScriptPath || "",
          status: s.status === "CORTEX_STEP_STATUS_RUNNING" ? "running" : "done"
        };
      }
      items.push({
        type: "workflow",
        id: `item-workflow-${absIdx}`,
        index: absIdx,
        workflow: wfData || {},
        step: s
      });
    } else if (type === "CORTEX_STEP_TYPE_ERROR_MESSAGE") {
      const isUserVisible = (() => {
        if (s.errorMessage) {
          if (s.errorMessage.shouldShowUser === true) return true;
          if (s.errorMessage.shouldShowModel === true) return false;
          const short = (s.errorMessage.shortError || "").toLowerCase();
          const userMsg = (s.errorMessage.userErrorMessage || "").toLowerCase();
          if (short.includes("stream was interrupted") || userMsg.includes("stream was interrupted") ||
              short.includes("model produced invalid output") || userMsg.includes("model produced invalid output")) {
            return false;
          }
          return true;
        }
        if (s.error) {
          const short = (s.error.message || s.error.detail || "").toLowerCase();
          if (short.includes("stream was interrupted") || short.includes("model produced invalid output")) {
            return false;
          }
          return true;
        }
        return false;
      })();
      if (!isUserVisible) {
        continue;
      }
      flushBatch();
      const errText = s.errorMessage?.userErrorMessage
        || s.errorMessage?.shortError
        || s.errorMessage?.message
        || s.error?.message
        || "执行遇到错误";
      const errLower = errText.toLowerCase();
      const isOverflow = errLower.includes("context length") ||
        errLower.includes("maximum context") ||
        errLower.includes("context window") ||
        errLower.includes("prompt is too long") ||
        errLower.includes("exceeded the context") ||
        errLower.includes("token limit exceeded") ||
        errLower.includes("payload size exceeds") ||
        errLower.includes("context_overflow");
      items.push({
        type: "error",
        id: `item-error-${absIdx}`,
        index: absIdx,
        text: errText,
        isOverflow: isOverflow,
        step: s
      });
    } else if (type === "CORTEX_STEP_TYPE_ASK_QUESTION" || s.askQuestion) {
      const qaCard = extractAnsweredQuestionFromRawStep(s, absIdx);
      if (qaCard && qaCard.items.length > 0) {
        flushBatch();
        const qaResumeTs = stepCompletedTimestampWeb(s) || stepCreatedTimestampWeb(s);
        const qaResumeDate = MgyMessageTime.parseDate(qaResumeTs);
        if (qaResumeDate && qaResumeDate.getTime() > turnAnchorMs) {
          turnAnchorMs = qaResumeDate.getTime();
        }
        items.push({
          type: "ask_question",
          id: `item-ask-question-${absIdx}`,
          index: absIdx,
          answeredQuestion: qaCard,
          step: s
        });
      }
      continue;
    } else if (type === "CORTEX_STEP_TYPE_SYSTEM_MESSAGE") {
      const sysMsg = String(s.systemMessage?.message || s.systemMessage?.content || "").trim().toLowerCase();
      if (sysMsg.startsWith("above is the conversation history from the parent conversation")) {
        flushBatch();
        insertTurnPlan();
        pendingFocus = "";
        pendingToolsStartedAt = "";
        turnStartItemIdx = items.length;
      }
      continue;
    } else if (type.startsWith("CORTEX_STEP_TYPE_") && type !== "CORTEX_STEP_TYPE_SYSTEM_MESSAGE") {
      if (s.requestedInteraction && s.status !== "CORTEX_STEP_STATUS_RUNNING" && s.status !== "CORTEX_STEP_STATUS_GENERATING" && s.status !== "CORTEX_STEP_STATUS_WAITING" && s.status !== "CORTEX_STEP_STATUS_PENDING") {
        const createdD = MgyMessageTime.parseDate(s.metadata?.createdAt || "");
        const startedD = MgyMessageTime.parseDate(s.metadata?.startedAt || "");
        const completedD = MgyMessageTime.parseDate(s.metadata?.completedAt || "");
        const resumeD = (startedD && (!createdD || startedD.getTime() > createdD.getTime())) ? startedD : completedD;
        if (resumeD && resumeD.getTime() > turnAnchorMs) {
          turnAnchorMs = resumeD.getTime();
        }
      }
      const parsed = parseDesktopToolStepWeb(s, absIdx);
      if (!parsed) continue;

      if (!currentBatch) {
        if (!pendingToolsStartedAt) pendingToolsStartedAt = stepCreatedTimestampWeb(s);
        currentBatch = {
          type: "tools",
          id: `item-tools-${absIdx}`,
          index: absIdx,
          startIndex: absIdx,
          steps: [],
          toolNames: [],
          thinking: "",
          thinkingDuration: "",
          focusText: "",
          startedAt: ""
        };
      } else {
        currentBatch.index = absIdx;
      }

      currentBatch.steps.push(parsed);

      if (!currentBatch.toolNames.includes(parsed.name) && currentBatch.toolNames.length < 3) {
        currentBatch.toolNames.push(parsed.name);
      }
    }
  }

  flushBatch();
  insertTurnPlan();
  items._activeFocus = pendingFocus;
  items._activeFocusStartedAt = pendingToolsStartedAt || "";
  return items;
}

function getItemFingerprint(item, isRunning, isLastItem, isActivePlan = false) {
  if (!item) return "";
  const activeLang = (typeof I18n !== "undefined" && typeof I18n.getLang === "function")
    ? I18n.getLang()
    : (typeof document !== "undefined" ? (document.documentElement?.getAttribute("data-lang") || document.documentElement?.lang || "") : "");
  const lp = activeLang ? `lang:${activeLang}:` : "";
  if (item.type === "step_plan") {
    const sp = item.stepPlan || {};
    const statusSig = (sp.items || []).map(it => `${it.key}:${it.status}:${it.title || ""}`).join("|");
    return `${lp}sp:${sp.anchorStepIndex || 0}:${isActivePlan ? 1 : 0}:${statusSig}`;
  }
  if (item.type === "ask_question") {
    const qa = item.answeredQuestion || {};
    const sig = (qa.items || []).map(it => `${it.question || ""}:${(it.answers || []).join(",")}:${it.writeIn || ""}`).join("|");
    return `${lp}aq:${qa.stepIndex || 0}:${sig}`;
  }
  if (item.type === "user") {
    const mediaLen = (item.media || []).length;
    const scKey = (item.slashCommands || []).map(c => c.name).join(",");
    const qKey = (item.quotes || []).map(q => `${(q.content || "").length}:${(q.content || "").slice(0, 12)}`).join("|");
    const vc = item.voiceChat;
    const vcKey = vc
      ? `vc:${vc.durationSec || 0}:${vc.summaryPending ? 1 : 0}:${(vc.summary || "").length}:${(vc.summaryPoints || []).length}:${(vc.lines || []).length}:${item.isLiveVoice ? 1 : 0}`
      : (item.isVoicePrompt ? "vp:1" : "vp:0");
    return `${lp}u:${(item.text || "").length}:${(item.text || "").slice(-10)}:m${mediaLen}:sc${scKey}:q${qKey}:st${item.isScheduledTask ? 1 : 0}:${vcKey}:ds${item.deliveryStatus || ""}:ts${item.timestamp || ""}:div${item._timeDivider || ""}`;
  }
  if (item.type === "agent") {
    const thinkLen = (item.thinking || "").length;
    const textLen = (item.text || "").length;
    const textLast = (item.text || "").slice(-12);
    const artKey = (item.artifacts || []).map(a => a.uri).join(",");
    return `${lp}a:${thinkLen}:${textLen}:${textLast}:${artKey}:ts${item.timestamp || ""}:dur${item._durationLabel || ""}:div${item._timeDivider || ""}`;
  }
  if (item.type === "tools") {
    const active = (isRunning && isLastItem) ? "1" : "0";
    const thinkLen = (item.thinking || "").length;
    const lastStep = item.steps[item.steps.length - 1];
    const stepSig = item.steps.map(s => `${s.kind}:${s.status}:${(s.output || "").length}:${(s.title || s.fileName || "").length}:${s.additions || 0}:${s.deletions || 0}`).join("|");
    return `${lp}t:${item.steps.length}:${thinkLen}:${item.focusText || ""}:${item.startedAt || ""}:${lastStep?.status || ""}:${active}:${stepSig}`;
  }
  if (item.type === "error") {
    return `${lp}e:${item.text.length}:${item.text.slice(-12)}`;
  }
  if (item.type === "subagent") {
    const live = SubagentManager.byId.get(item.sub.conversationId);
    return `${lp}s:${item.sub.conversationId}:${live ? live.status : ""}:${live ? live.stepCount || 0 : 0}`;
  }
  if (item.type === "subagent_group") {
    const parts = (item.subs || []).map((sub) => {
      const live = SubagentManager.byId.get(sub.conversationId);
      return `${sub.conversationId}:${live ? live.status : ""}:${live ? live.stepCount || 0 : 0}`;
    });
    return `${lp}sg:${parts.join("|")}`;
  }
  if (item.type === "workflow") {
    const wf = item.workflow || {};
    const phasesCount = (wf.phases || []).length;
    const saCount = (wf.phases || []).flatMap(p => p.subagents || []).length;
    return `${lp}wf:${wf.status || ""}:${phasesCount}:${saCount}:${wf.duration || ""}`;
  }
  return "";
}

function formatToolName(name) {
  if (!name) return typeof t === "function" ? t("工具操作") : "工具操作";
  const raw = String(name).trim();
  const lower = raw.toLowerCase();
  const map = {
    "run_command": "运行终端命令",
    "manage_task": "管理后台任务",
    "schedule": "定时调度",
    "shell_command": "运行命令",
    "command": "运行命令",
    "view_file": "查看文件",
    "write_to_file": "写入文件",
    "replace_file_content": "编辑文件",
    "edit_file": "编辑文件",
    "create_file": "创建文件",
    "delete_file": "删除文件",
    "read_file": "读取文件",
    "list_dir": "浏览目录",
    "list_directory": "浏览目录",
    "search_code": "搜索代码",
    "grep_search": "搜索代码",
    "file_search": "搜索文件",
    "find_by_name": "搜索文件",
    "search_web": "搜索网络",
    "read_url_content": "读取网页",
    "invoke_subagent": "调用子代理",
    "define_subagent": "定义子代理",
    "manage_subagents": "管理子代理",
    "send_message": "发送消息",
    "browser_subagent": "浏览器代理",
    "ask_question": "询问用户",
    "generate_image": "生成图片",
    "call_mcp_tool": "调用 MCP 工具",
    "list_resources": "列出 MCP 资源",
    "read_resource": "读取 MCP 资源",
    "thinking": "思考中",
    "tool_call": "工具操作",
    "action": "操作"
  };
  if (map[lower]) return typeof t === "function" ? t(map[lower]) : map[lower];
  if (lower.startsWith("mcp_")) return `MCP: ${raw.slice(4)}`;
  return raw;
}

function buildWorkflowCardHtml(workflow) {
  if (!workflow) return "";
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const resolveDyn = (raw) => {
    const clean = String(raw || "").trim();
    if (!clean) return "";
    return window.AIAssist?.getCachedSubagentText?.(clean) || clean;
  };
  const phases = workflow.phases || [];
  const status = (workflow.status || "running").toLowerCase();
  const isRunning = status === "running";
  const isDone = status === "done" || status === "completed";
  const isError = status === "error" || status === "failed";

  const badgeColor = isRunning ? "#6366f1" : (isDone ? "#22c55e" : (isError ? "#ef4444" : "var(--text-secondary)"));
  const badgeText = isRunning ? tr("运行中") : (isDone ? tr("已完成") : (isError ? tr("执行异常") : tr("等待中")));

  let stepperHtml = "";
  if (phases.length > 0) {
    stepperHtml = `
      <div class="workflow-stepper">
        ${phases.map((ph, idx) => {
          const phStatus = (ph.status || "pending").toLowerCase();
          const phActive = phStatus === "running";
          const phDone = phStatus === "done" || phStatus === "completed";
          const icon = phDone ? "✓" : (phActive ? "●" : String(idx + 1));
          const rawPhaseName = String(ph.name || "").trim();
          const phaseLabel = rawPhaseName ? resolveDyn(rawPhaseName) : `${tr("阶段")} ${idx + 1}`;
          const phaseAttrs = rawPhaseName ? ` class="workflow-translatable" data-raw-text="${escapeHtml(rawPhaseName)}" data-i18n-skip="1"` : "";
          return `
            <div class="workflow-step-item ${phActive ? 'active' : ''} ${phDone ? 'done' : ''}">
              <span style="font-weight: 700;">${icon}</span>
              <span${phaseAttrs}>${escapeHtml(phaseLabel)}</span>
              ${ph.duration ? `<span style="font-size: 10px; opacity: 0.7;">(${escapeHtml(ph.duration)})</span>` : ''}
            </div>
          `;
        }).join('<span style="color: var(--border-color); opacity: 0.5;">›</span>')}
      </div>
    `;
  }

  let subagentsHtml = "";
  const allSubagents = phases.flatMap(p => p.subagents || []);
  if (allSubagents.length > 0) {
    subagentsHtml = `
      <div style="font-size: 11px; font-weight: 600; color: var(--text-secondary); margin-top: 4px;">${escapeHtml(tr("并发子智能体"))} (${allSubagents.length})</div>
      <div class="workflow-subagent-grid">
        ${allSubagents.map(sa => {
          const rawName = String(sa.displayName || sa.role || sa.typeName || "").trim();
          const saName = rawName ? resolveDyn(rawName) : tr("子智能体");
          const saNameAttrs = rawName ? ` class="workflow-translatable" data-raw-text="${escapeHtml(rawName)}" data-i18n-skip="1"` : "";
          const saRunning = sa.isRunning || String(sa.status || "").toLowerCase() === "running";
          const saStatus = sa.statusText || (saRunning ? tr("运行中") : tr("已完成"));
          const rawPrompt = String(sa.prompt || "").trim();
          const saPrompt = rawPrompt ? resolveDyn(rawPrompt) : "";
          return `
            <div class="workflow-subagent-mini-card">
              <div style="display: flex; justify-content: space-between; align-items: center;">
                <span${saNameAttrs} style="font-weight: 600; color: var(--text-primary);">${escapeHtml(saName)}</span>
                <span style="font-size: 10px; color: ${saRunning ? '#6366f1' : '#22c55e'};">${escapeHtml(saStatus)}</span>
              </div>
              ${rawPrompt ? `<div class="workflow-translatable" data-raw-text="${escapeHtml(rawPrompt)}" data-i18n-skip="1" style="font-size: 11px; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">${escapeHtml(saPrompt)}</div>` : ''}
            </div>
          `;
        }).join('')}
      </div>
    `;
  }

  let logsHtml = "";
  const allLogs = phases.flatMap(p => p.logs || []);
  if (allLogs.length > 0) {
    logsHtml = `
      <details style="margin-top: 6px;">
        <summary style="cursor: pointer; font-size: 11.5px; color: var(--text-secondary); font-weight: 500;">查看执行日志 (${allLogs.length} 条)</summary>
        <div class="workflow-logs-box" style="margin-top: 6px;">
          ${allLogs.map(l => escapeHtml(l)).join('\n')}
        </div>
      </details>
    `;
  }

  let errorHtml = "";
  if (workflow.error) {
    const rawErr = String(workflow.error).trim();
    const errDisp = resolveDyn(rawErr);
    errorHtml = `
      <div style="background: rgba(239, 68, 68, 0.1); border: 1px solid rgba(239, 68, 68, 0.3); border-radius: 8px; padding: 8px 10px; font-size: 12px; color: #ef4444;">
        ⚠️ <span class="workflow-translatable" data-raw-text="${escapeHtml(rawErr)}" data-i18n-skip="1">${escapeHtml(errDisp)}</span>
      </div>
    `;
  }

  const rawDesc = String(workflow.description || "").trim();
  const titleText = rawDesc ? resolveDyn(rawDesc) : tr("动态多智能体工作流");
  const titleAttrs = rawDesc ? ` data-raw-text="${escapeHtml(rawDesc)}" data-i18n-skip="1"` : "";

  return `
    <div class="workflow-stage-card">
      <div class="workflow-stage-header">
        <div class="workflow-stage-title-wrap">
          <div class="workflow-stage-icon">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v20M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"></path></svg>
          </div>
          <div>
            <div class="workflow-stage-title${rawDesc ? " workflow-translatable" : ""}"${titleAttrs}>${escapeHtml(titleText)}</div>
            ${workflow.duration ? `<span style="font-size: 11px; color: var(--text-muted);">${escapeHtml(workflow.duration)}</span>` : ''}
          </div>
        </div>
        <div style="display: flex; align-items: center; gap: 8px;">
          <span class="badge" style="font-size: 11px; background: ${badgeColor}22; color: ${badgeColor}; border: 1px solid ${badgeColor}44;">${escapeHtml(badgeText)}</span>
          ${isRunning ? `
            <button type="button" class="btn-cancel-task" data-action="cancel-current-task" style="border: 1px solid rgba(239,68,68,0.4); background: rgba(239,68,68,0.1); color: #ef4444; border-radius: 6px; padding: 3px 8px; font-size: 11px; cursor: pointer;">${escapeHtml(tr("终止"))}</button>
          ` : ''}
        </div>
      </div>
      ${stepperHtml}
      ${subagentsHtml}
      ${logsHtml}
      ${errorHtml}
    </div>
  `;
}

function buildStepPlanStatusIconHtml(status, isRunning) {
  if (status === "done") {
    return `<span class="step-plan-icon done" aria-hidden="true"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9.5"></circle><path d="M8.5 12.4l2.3 2.3 4.8-5"></path></svg></span>`;
  }
  if (status === "failed") {
    return `<span class="step-plan-icon failed" aria-hidden="true"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9.5"></circle><line x1="12" y1="8" x2="12" y2="12.5"></line><line x1="12" y1="16" x2="12.01" y2="16"></line></svg></span>`;
  }
  if (status === "in_progress") {
    if (isRunning) {
      return `<span class="step-plan-icon in-progress" aria-hidden="true"><span class="step-plan-dot-spinner"><span></span><span></span><span></span><span></span></span></span>`;
    }
    return `<span class="step-plan-icon paused" aria-hidden="true"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9.5"></circle><line x1="10" y1="9" x2="10" y2="15"></line><line x1="14" y1="9" x2="14" y2="15"></line></svg></span>`;
  }
  if (status === "skipped") {
    return `<span class="step-plan-icon skipped" aria-hidden="true"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="9.5" stroke-dasharray="3.2 2.8"></circle></svg></span>`;
  }
  return `<span class="step-plan-icon pending" aria-hidden="true"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="9.5"></circle></svg></span>`;
}

function extractAnsweredQuestionFromRawStep(s, absIdx) {
  if (!s) return null;
  if (s.status === "CORTEX_STEP_STATUS_WAITING" || s.status === "CORTEX_STEP_STATUS_PENDING") {
    return null;
  }
  const entries = [];
  let hasAnyAnswer = false;
  const resolveList = (questions, getSelected, getWriteIn) => {
    questions.forEach((q, idx) => {
      const optMap = new Map();
      (Array.isArray(q.options) ? q.options : []).forEach((opt) => {
        const id = String(opt?.id || "").trim();
        if (id) optMap.set(id, String(opt?.text || "").trim());
      });
      const answers = [];
      const seen = new Set();
      (getSelected(q, idx) || []).forEach((rawId) => {
        const id = String(rawId || "").trim();
        if (!id) return;
        const label = optMap.get(id) || id;
        if (!seen.has(label)) {
          seen.add(label);
          answers.push(label);
        }
      });
      const writeIn = String(getWriteIn(q, idx) || "").trim();
      if (answers.length > 0 || writeIn) hasAnyAnswer = true;
      const qText = String(q?.question || "").trim();
      if (qText || answers.length > 0 || writeIn) {
        entries.push({ question: qText, answers, writeIn });
      }
    });
  };
  if (s.askQuestion && Array.isArray(s.askQuestion.questions) && s.askQuestion.questions.length > 0) {
    resolveList(
      s.askQuestion.questions,
      (q) => Array.isArray(q.selectedOptionIds) ? q.selectedOptionIds : [],
      (q) => q.writeInResponse || ""
    );
  }
  if (!hasAnyAnswer && Array.isArray(s.completedInteractions) && s.completedInteractions.length > 0) {
    entries.length = 0;
    s.completedInteractions.forEach((ci) => {
      const qs = ci?.request?.askQuestion?.questions;
      const rs = ci?.response?.askQuestion?.responses;
      if (!Array.isArray(qs) || !Array.isArray(rs)) return;
      resolveList(
        qs,
        (_, idx) => Array.isArray(rs[idx]?.selectedOptionIds) ? rs[idx].selectedOptionIds : [],
        (_, idx) => rs[idx]?.writeInResponse || ""
      );
    });
  }
  if (!hasAnyAnswer || entries.length === 0) return null;
  return { stepIndex: absIdx, items: entries };
}

function buildAnsweredQuestionCardHtml(qa) {
  if (!qa || !Array.isArray(qa.items) || qa.items.length === 0) return "";
  const count = qa.items.length;
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const headerLabel = count === 1 ? _t("1 个问题") : _t("{count} 个问题").replace("{count}", String(count));
  const bodyHtml = qa.items.map((entry, idx) => {
    const qHtml = entry.question ? `<div class="answered-qa-question" data-i18n-skip="1">${escapeHtml(entry.question)}</div>` : "";
    const ansHtml = (Array.isArray(entry.answers) ? entry.answers : [])
      .filter(Boolean)
      .map((a) => `<div class="answered-qa-answer" data-i18n-skip="1">${escapeHtml(a)}</div>`)
      .join("");
    const writeInHtml = entry.writeIn
      ? `<div class="answered-qa-answer" data-i18n-skip="1">${escapeHtml(entry.writeIn)}</div>`
      : "";
    return `<div class="answered-qa-entry${idx > 0 ? " has-divider" : ""}">${qHtml}${ansHtml}${writeInHtml}</div>`;
  }).join("");
  return `
    <div class="answered-qa-card">
      <div class="answered-qa-header">
        <svg class="answered-qa-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="4"></rect><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3"></path><line x1="12" y1="17" x2="12.01" y2="17"></line></svg>
        <span>${escapeHtml(headerLabel)}</span>
      </div>
      <div class="answered-qa-body">${bodyHtml}</div>
    </div>
  `;
}

const STEP_PLAN_COLLAPSE_STORAGE_KEY = "mgy_collapsed_step_plans_v1";
const STEP_PLAN_COLLAPSE_MAX_KEYS = 200;
let _collapsedStepPlanKeys = null;

function _loadCollapsedStepPlans() {
  if (_collapsedStepPlanKeys) return _collapsedStepPlanKeys;
  try {
    const raw = JSON.parse(localStorage.getItem(STEP_PLAN_COLLAPSE_STORAGE_KEY) || "[]");
    _collapsedStepPlanKeys = Array.isArray(raw) ? raw.filter((x) => typeof x === "string") : [];
  } catch (_) {
    _collapsedStepPlanKeys = [];
  }
  return _collapsedStepPlanKeys;
}

function getStepPlanMemoryKey(cascadeId, anchorStepIndex) {
  const cid = String(cascadeId || "").trim();
  return cid ? `${cid}#${anchorStepIndex || 0}` : `plan#${anchorStepIndex || 0}`;
}

function isStepPlanCollapsedByUser(key) {
  return _loadCollapsedStepPlans().includes(key);
}

function setStepPlanCollapsedByUser(key, collapsed) {
  const list = _loadCollapsedStepPlans();
  const idx = list.indexOf(key);
  let changed = false;
  if (collapsed && idx < 0) {
    list.push(key);
    while (list.length > STEP_PLAN_COLLAPSE_MAX_KEYS) list.shift();
    changed = true;
  } else if (!collapsed && idx >= 0) {
    list.splice(idx, 1);
    changed = true;
  }
  if (changed) {
    try { localStorage.setItem(STEP_PLAN_COLLAPSE_STORAGE_KEY, JSON.stringify(list)); } catch (_) {}
  }
}

function buildStepPlanCardHtml(plan, isActivePlan, isRunningNow = false) {
  if (!plan || !Array.isArray(plan.items) || plan.items.length === 0) return "";
  const hasInProgress = plan.items.some((it) => it.status === "in_progress");
  const showSpinner = Boolean(isActivePlan && isRunningNow && hasInProgress);
  const listHtml = `
    <div class="step-plan-card">
      <ol class="step-plan-list">
        ${plan.items.map(it => {
          const st = it.status || "pending";
          return `
            <li class="step-plan-item status-${escapeHtml(st)}">
              ${buildStepPlanStatusIconHtml(st, showSpinner)}
              <span class="step-plan-title" data-i18n-skip="1">${escapeHtml(it.title || "")}</span>
            </li>
          `;
        }).join("")}
      </ol>
    </div>
  `;
  const done = Number(plan.doneCount) || 0;
  const total = Number(plan.totalCount) || 0;
  const failed = Number(plan.failedCount) || 0;
  const skipped = Number(plan.skippedCount) || 0;
  const r = 4.5;
  const circ = 2 * Math.PI * r;
  const ratio = total > 0 ? Math.max(0, Math.min(1, done / total)) : 0;
  const parts = [];
  const isZhHantLang = window.I18n?.isZhHant?.();
  const isZhHansLang = window.I18n?.isZhHans?.();
  const isJapanese = typeof isJa === "function" && isJa();
  const isTurkish = window.I18n?.isTr?.();
  const isVietnamese = window.I18n?.isVi?.();
  const isKorean = window.I18n?.isKo?.();
  const isPtBR = window.I18n?.isPtBR?.();
  const isRu = window.I18n?.isRu?.();
  const isEs = window.I18n?.isEs?.();
  const isDe = window.I18n?.isDe?.();
  const isFr = window.I18n?.isFr?.();
  const isId = window.I18n?.isId?.();
  const isTh = window.I18n?.isTh?.();
  const isIt = window.I18n?.isIt?.();
  const isPl = window.I18n?.isPl?.();
  const isAr = window.I18n?.isAr?.();
  const isUk = window.I18n?.isUk?.();
  const isHe = window.I18n?.isHe?.();
  const isMs = window.I18n?.isMs?.();
  if (total > 0) {
    parts.push((isZhHantLang || isZhHansLang) ? `${done}/${total} 步` : (isJapanese ? `${done}/${total} ステップ` : (isTurkish ? `${done}/${total} adım` : (isVietnamese ? `${done}/${total} bước` : (isKorean ? `${done}/${total}단계` : (isPtBR ? `${done}/${total} etapas` : (isRu ? `${done}/${total} шаг.` : (isEs ? `${done}/${total} pasos` : (isDe ? `${done}/${total} Schritte` : (isFr ? `${done}/${total} ${total === 1 ? "étape" : "étapes"}` : (isId ? `${done}/${total} langkah` : (isTh ? `${done}/${total} ขั้นตอน` : (isIt ? `${done}/${total} ${total === 1 ? "passo" : "passi"}` : (isPl ? `${done}/${total} ${plPluralWeb(total, "krok", "kroki", "kroków")}` : (isAr ? `${done}/${total} ${arPluralWeb(total, "خطوة", "خطوة", "خطوتان", "خطوات", "خطوة", "خطوة")}` : (isUk ? `${done}/${total} ${ukPluralWeb(total, "крок", "кроки", "кроків")}` : (isHe ? `${done}/${total} ${total === 1 ? "שלב" : "שלבים"}` : (isMs ? `${done}/${total} langkah` : `${done}/${total} steps`))))))))))))))))));
  }
  if (failed > 0) {
    parts.push(isZhHantLang ? `${failed} 失敗` : (isZhHansLang ? `${failed} 失败` : (isJapanese ? `${failed} 失敗` : (isTurkish ? `${failed} başarısız` : (isVietnamese ? `${failed} thất bại` : (isKorean ? `${failed} 실패` : (isPtBR ? `${failed} com falha` : (isRu ? `${failed} с ошибкой` : (isEs ? `${failed} fallidos` : (isDe ? `${failed} fehlgeschlagen` : (isFr ? `${failed} en échec` : (isId ? `${failed} gagal` : (isTh ? `ล้มเหลว ${failed}` : (isIt ? `${failed} ${failed === 1 ? "fallito" : "falliti"}` : (isPl ? `${failed} ${plPluralWeb(failed, "nieudany", "nieudane", "nieudanych")}` : (isAr ? `${failed} فشل` : (isUk ? `${failed} з помилкою` : (isHe ? `${failed} נכשלו` : (isMs ? `${failed} gagal` : `${failed} failed`)))))))))))))))))));
  }
  if (skipped > 0) {
    parts.push(isZhHantLang ? `${skipped} 略過` : (isZhHansLang ? `${skipped} 跳过` : (isJapanese ? `${skipped} スキップ` : (isTurkish ? `${skipped} atlandı` : (isVietnamese ? `${skipped} đã bỏ qua` : (isKorean ? `${skipped} 건너뜀` : (isPtBR ? `${skipped} puladas` : (isRu ? `${skipped} пропущено` : (isEs ? `${skipped} omitidos` : (isDe ? `${skipped} übersprungen` : (isFr ? `${skipped} ${skipped === 1 ? "passée" : "passées"}` : (isId ? `${skipped} dilewati` : (isTh ? `ข้าม ${skipped}` : (isIt ? `${skipped} ${skipped === 1 ? "saltato" : "saltati"}` : (isPl ? `${skipped} ${plPluralWeb(skipped, "pominięty", "pominięte", "pominiętych")}` : (isAr ? `${skipped} تم تخطيه` : (isUk ? `${skipped} пропущено` : (isHe ? `${skipped} דולגו` : (isMs ? `${skipped} dilangkau` : `${skipped} skipped`)))))))))))))))))));
  }
  const label = parts.join(" · ");
  const memKey = getStepPlanMemoryKey(typeof activeCascadeId !== "undefined" ? activeCascadeId : "", plan.anchorStepIndex);
  const shouldOpenByDefault = Boolean(isActivePlan && !isStepPlanCollapsedByUser(memKey));
  const chipIconHtml = showSpinner
    ? `<span class="step-plan-dot-spinner"><span></span><span></span><span></span><span></span></span>`
    : `<svg class="step-plan-ring" width="13" height="13" viewBox="0 0 14 14" aria-hidden="true">
          <circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" stroke-opacity="0.25" stroke-width="2"></circle>
          <circle cx="7" cy="7" r="4.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-dasharray="${(ratio * circ).toFixed(2)} ${circ.toFixed(2)}" transform="rotate(-90 7 7)"></circle>
        </svg>`;
  return `
    <details class="step-plan-collapsible" data-step-plan-key="${escapeHtml(memKey)}" data-is-latest-plan="${isActivePlan ? "1" : "0"}"${shouldOpenByDefault ? " open" : ""}>
      <summary class="step-plan-chip">
        ${chipIconHtml}
        <span class="step-plan-chip-label">${escapeHtml(label)}</span>
        <svg class="step-plan-chip-chevron" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 6 15 12 9 18"></polyline></svg>
      </summary>
      ${listHtml}
    </details>
  `;
}

function buildActiveFocusRowHtml(focusText, startedAt, thinkingHtml, stepItemsHtml, isExpandable) {
  const startMs = startedAt ? Date.parse(startedAt) : NaN;
  const timerHtml = Number.isFinite(startMs)
    ? `<span class="focus-elapsed-timer" data-started-at="${startMs}">${escapeHtml(formatElapsedDurationWeb(Date.now() - startMs))}</span>`
    : "";
  const hasDetails = isExpandable && (Boolean(thinkingHtml) || Boolean(stepItemsHtml));
  if (!hasDetails) {
    return `
      <div class="focus-tool-row static">
        <span class="focus-tool-text" data-i18n-skip="1">${escapeHtml(focusText)}</span>
        ${timerHtml}
      </div>
    `;
  }
  return `
    <details class="focus-tool-row">
      <summary class="focus-tool-summary">
        <span class="focus-tool-text" data-i18n-skip="1">${escapeHtml(focusText)}</span>
        ${timerHtml}
        <svg class="focus-tool-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 6 15 12 9 18"></polyline></svg>
      </summary>
      <div class="desktop-tool-expanded">
        ${thinkingHtml}
        ${stepItemsHtml}
      </div>
    </details>
  `;
}

// Shared deterministic long-user-prompt threshold and metadata extractor.
// Mirrors iOS (`LongUserPromptPolicy.swift`) and Android (`LongUserPromptPolicy.kt`).
function analyzeLongUserPromptWeb(text) {
  const MIN_LINES_TO_COLLAPSE = 9;
  const MIN_CHARS_TO_COLLAPSE = 360;
  const NARROW_UNITS_PER_LINE = 36;
  const trimmed = String(text || "").trim();
  if (!trimmed) {
    return {
      shouldCollapse: false,
      lineCount: 0,
      estimatedVisualLines: 0,
      charCount: 0,
      formattedCharCount: "0",
      stickyTitle: "",
    };
  }
  const normalized = trimmed.replace(/\r\n/g, "\n").replace(/\r/g, "\n");
  const lines = normalized.split("\n");
  const lineCount = Math.max(1, lines.length);
  let charCount = 0;
  let estimatedVisualLines = 0;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    let units = 0;
    for (const ch of line) {
      const cp = ch.codePointAt(0) || 0;
      units += cp >= 0x2E80 ? 2 : 1;
      charCount += 1;
    }
    if (i < lines.length - 1) charCount += 1;
    estimatedVisualLines += units <= 0 ? 1 : Math.max(1, Math.ceil(units / NARROW_UNITS_PER_LINE));
  }
  const shouldCollapse =
    lineCount >= MIN_LINES_TO_COLLAPSE ||
    estimatedVisualLines >= MIN_LINES_TO_COLLAPSE ||
    charCount >= MIN_CHARS_TO_COLLAPSE;
  const formattedCharCount = charCount >= 1000 ? `${(charCount / 1000).toFixed(1)}k` : String(charCount);
  let stickyTitle = "";
  for (const raw of lines) {
    let cleaned = raw.trim();
    if (!cleaned) continue;
    cleaned = cleaned.replace(/^[#\-*>\s]+/, "").replace(/\*\*/g, "").replace(/__/g, "").replace(/`/g, "").trim();
    if (cleaned) {
      stickyTitle = cleaned.length > 64 ? `${cleaned.slice(0, 64)}…` : cleaned;
      break;
    }
  }
  return {
    shouldCollapse,
    lineCount,
    estimatedVisualLines,
    charCount,
    formattedCharCount,
    stickyTitle,
  };
}

if (typeof window !== "undefined") {
  window.analyzeLongUserPromptWeb = analyzeLongUserPromptWeb;
}

function buildLongUserPromptMetaLabelWeb(meta) {
  const isSingular = Number(meta?.lineCount) === 1;
  const key = isSingular ? "1 行 · {chars} 字" : "{lines} 行 · {chars} 字";
  const tpl = typeof t === "function" ? t(key) : key;
  return tpl
    .replace("{lines}", String(meta.lineCount))
    .replace("{chars}", String(meta.formattedCharCount));
}

function generateItemHtml(item, isRunning, isLastItem, isActivePlan = false) {
  if (item.type === "step_plan") {
    return buildStepPlanCardHtml(item.stepPlan, isActivePlan, isRunning);
  }
  if (item.type === "ask_question") {
    return buildAnsweredQuestionCardHtml(item.answeredQuestion);
  }
  if (item.type === "error") {
    if (item.isOverflow || item.errorKind === "context_overflow") {
      return `
        <div class="rescue-bubble">
          <div class="rescue-bubble-header">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>
            <span>会话上下文超出模型上限</span>
          </div>
          <div class="rescue-bubble-desc">
            当前会话历史累计已达模型物理窗口上限，无法继续接收新的上下文。建议立即压缩或新开对话。<br/>
            <span style="opacity:0.75;font-size:11px;">${escapeHtml(item.text)}</span>
          </div>
          <div class="rescue-bubble-actions">
            <button type="button" class="rescue-btn primary" data-action="send-compact-command" style="display:inline-flex;align-items:center;justify-content:center;gap:5px;">
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M7 5l5 5 5-5"/><path d="M7 19l5-5 5 5"/></svg>
              一键压缩 /compact
            </button>
            <button type="button" class="rescue-btn secondary" data-action="trigger-new-session">开启新会话</button>
          </div>
        </div>
      `;
    }
    const attemptCount = item.attemptCount || 0;
    const maxAttempts = item.maxAttempts || 0;
    const badgeText = (attemptCount && maxAttempts)
      ? `ERROR · 尝试 ${attemptCount}/${maxAttempts}`
      : (attemptCount > 1 ? `ERROR · 重试 ${attemptCount} 次` : "error");
    const guidedErr = window.ErrorDiagnostics?.diagnoseChatBubbleError?.(item.errorKind, item.text);
    if (guidedErr && window.ErrorDiagnostics?.renderGuidedBubbleCardHtml) {
      return window.ErrorDiagnostics.renderGuidedBubbleCardHtml(guidedErr, badgeText, item.text);
    }
    const titleText = (attemptCount > 1)
      ? `执行遇到错误 (已重试 ${attemptCount} 次)`
      : "执行遇到错误";
    return `
      <div class="agent-error-card">
        <div class="agent-error-icon">
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"></path>
            <line x1="12" y1="9" x2="12" y2="13"></line>
            <line x1="12" y1="17" x2="12.01" y2="17"></line>
          </svg>
        </div>
        <div class="agent-error-body">
          <div class="agent-error-header">
            <span class="badge badge-error">${escapeHtml(badgeText)}</span>
            <span class="agent-error-title">${escapeHtml(titleText)}</span>
          </div>
          <div class="agent-error-message">${escapeHtml(item.text)}</div>
        </div>
      </div>
    `;
  }
  if (item.type === "subagent") {
    return buildSubagentCardHtml(item.sub);
  }
  if (item.type === "subagent_group") {
    const subs = item.subs || [];
    let running = 0;
    let done = 0;
    for (const sub of subs) {
      const live = SubagentManager.byId.get(sub.conversationId);
      const st = live?.status || sub.status || "";
      if (st === "running") running++;
      else if (st !== "gone") done++;
    }
    const statusText = running > 0
      ? (done > 0 ? `${running} 运行中 · ${done} 已完成` : `${running} 运行中`)
      : "全部已完成";
    const groupModels = typeof subagentGroupModelSummary === "function" ? subagentGroupModelSummary(subs) : "";
    const metaText = groupModels ? `${statusText} · ${groupModels}` : statusText;
    const iconHtml = running > 0
      ? '<div class="ios-spinner subagent-icon-spin"></div>'
      : '<span class="subagent-icon done">✓</span>';
    return `
      <details class="subagent-group-card"${running > 0 ? " open" : ""}>
        <summary class="subagent-card" style="list-style:none;cursor:pointer;">
          ${iconHtml}
          <span class="subagent-main">
            <span class="subagent-name">并行启动 ${subs.length} 个子代理</span>
            <span class="subagent-meta">${escapeHtml(metaText)}</span>
          </span>
          <span class="subagent-arrow">⌄</span>
        </summary>
        <div class="subagent-group-list" style="padding-left:10px;display:flex;flex-direction:column;gap:6px;margin-top:6px;">
          ${subs.map((sub) => buildSubagentCardHtml(sub)).join("")}
        </div>
      </details>
    `;
  }
  if (item.type === "workflow") {
    return buildWorkflowCardHtml(item.workflow);
  }
  if (item.type === "user") {
    const safeInlineImg = (raw) => {
      if (typeof sanitizeRasterDataImageUrl === "function") return sanitizeRasterDataImageUrl(raw, "image/jpeg");
      const s = String(raw || "").trim();
      if (!s || /[\u0000-\u001F\u007F]/.test(s)) return "";
      if (/^data:/i.test(s)) {
        return /^data:image\/(?:png|jpeg|jpg|gif|webp|bmp|x-icon|vnd\.microsoft\.icon);base64,[A-Za-z0-9+/=\s]+$/i.test(s) ? s : "";
      }
      return /^[A-Za-z0-9+/=\s]+$/.test(s) ? `data:image/jpeg;base64,${s}` : "";
    };
    let imagesHtml = "";
    if (item.imageUrls && item.imageUrls.length > 0) {
      const cards = item.imageUrls.map((u, idx) => {
        const rawUrl = resolveMediaRawUrl(u);
        const thumb = (item.media && item.media[idx]) ? safeInlineImg(item.media[idx]) : "";
        if (!rawUrl && !thumb) return "";
        return buildImageThumbnailCard(rawUrl, thumb, "上传图片");
      }).filter(Boolean).join("");
      if (cards) imagesHtml = `<div class="user-message-images">${cards}</div>`;
    } else if (item.media && item.media.length > 0) {
      const imgs = item.media.map(m => {
        const src = safeInlineImg(m);
        if (!src) return "";
        return `<img src="${escapeHtml(src)}" class="bubble-image" data-action="open-image" alt="上传图片" />`;
      }).filter(Boolean).join("");
      if (imgs) imagesHtml = `<div class="user-message-images">${imgs}</div>`;
    }
    const parsedUser = (typeof parseUserAttachmentBlock === "function" && item.text)
      ? parseUserAttachmentBlock(item.text)
      : { body: item.text || "", files: [] };
    setMessageRawMarkdown(item.id, parsedUser.body || "");
    const filesHtml = (typeof buildUserAttachmentCardsHtml === "function" && parsedUser.files.length > 0)
      ? buildUserAttachmentCardsHtml(parsedUser.files)
      : "";
    const renderedUserText = parsedUser.body
      ? (typeof renderUserTextWithSlashPills === "function"
          ? renderUserTextWithSlashPills(parsedUser.body, item.slashCommands)
          : escapeHtml(parsedUser.body))
      : "";
    const deliveryHtml = buildUserDeliveryStatusHtml(item.deliveryStatus);
    const dividerHtml = item._timeDivider
      ? `<div class="msg-time-divider" data-i18n-skip="1"><span>${escapeHtml(item._timeDivider)}</span></div>`
      : "";
    const railHtml = buildMessageTimeRailHtml(item);
    const actionsHtml = buildMessageActionsHtml("user");
    const isVoiceBubble = Boolean(item.voiceChat || item.isVoicePrompt || isWebVoicePromptText(parsedUser.body));
    if (isVoiceBubble) {
      const voiceBubbleHtml = buildVoicePlanABubbleHtml(item, parsedUser.body);
      const colHtml = `<div class="bubble-col"><div class="user-bubble-row">${deliveryHtml}${voiceBubbleHtml}</div>${actionsHtml}</div>`;
      return `${dividerHtml}<div class="msg-swipe-stage"><div class="msg-swipe-content">${colHtml}</div>${railHtml}</div>`;
    }
    if (item.isScheduledTask && parsedUser.body) {
      const schedLabel = typeof t === "function" ? t("定时任务") : "定时任务";
      const alarmSvg = '<svg class="scheduled-task-alarm-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="13" r="8"></circle><path d="M12 9v4l2 2"></path><path d="M5 3 2 6"></path><path d="m22 6-3-3"></path><path d="M6.38 18.7 4 21"></path><path d="M17.64 18.67 20 21"></path></svg>';
      const schedBubbleHtml = `<div class="bubble scheduled-task-bubble" data-action="toggle-scheduled-prompt" role="button" tabindex="0" aria-expanded="false">${imagesHtml}<div class="scheduled-task-header">${alarmSvg}<span>${escapeHtml(schedLabel)}</span></div><div class="user-message-text scheduled-task-body" data-i18n-skip="1">${renderedUserText}</div></div>`;
      const colHtml = !filesHtml
        ? `<div class="bubble-col"><div class="user-bubble-row">${deliveryHtml}${schedBubbleHtml}</div>${actionsHtml}</div>`
        : `<div class="bubble-col user-bubble-stack">${filesHtml}<div class="user-bubble-row">${deliveryHtml}${schedBubbleHtml}</div>${actionsHtml}</div>`;
      return `${dividerHtml}<div class="msg-swipe-stage"><div class="msg-swipe-content">${colHtml}</div>${railHtml}</div>`;
    }
    const quotesHtml = (Array.isArray(item.quotes) && item.quotes.length > 0 && typeof window.buildUserQuotesHtml === "function")
      ? window.buildUserQuotesHtml(item.quotes)
      : "";
    const longPromptMeta = parsedUser.body ? analyzeLongUserPromptWeb(parsedUser.body) : null;
    const isCollapsibleLongPrompt = Boolean(longPromptMeta && longPromptMeta.shouldCollapse && renderedUserText);
    let bubbleHtml = "";
    if (isCollapsibleLongPrompt) {
      const metaLabel = buildLongUserPromptMetaLabelWeb(longPromptMeta);
      const expandLabel = typeof t === "function" ? t("展开全文") : "展开全文";
      const expandAria = typeof t === "function" ? t("展开提示词") : "展开提示词";
      const chevronSvg = '<svg class="long-prompt-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"></polyline></svg>';
      const topExtrasHtml = (imagesHtml || quotesHtml)
        ? `<div class="long-prompt-top-extras">${imagesHtml}${quotesHtml}</div>`
        : "";
      bubbleHtml =
        `<div class="bubble long-prompt-bubble" data-long-prompt="1" aria-expanded="false">` +
          `${topExtrasHtml}` +
          `<div class="long-prompt-body-wrap${topExtrasHtml ? " has-top-extras" : ""}">` +
            `<div class="user-message-text" data-i18n-skip="1">${renderedUserText}</div>` +
            `<div class="long-prompt-fade" aria-hidden="true"></div>` +
          `</div>` +
          `<div class="long-prompt-footer" data-action="toggle-long-prompt" role="button" tabindex="0" aria-expanded="false" aria-label="${escapeHtml(expandAria)}">` +
            `<span class="long-prompt-meta" data-i18n-skip="1">${escapeHtml(metaLabel)}</span>` +
            `<span class="long-prompt-toggle-pill">` +
              `<span class="long-prompt-toggle-label" data-i18n-skip="1">${escapeHtml(expandLabel)}</span>` +
              `${chevronSvg}` +
            `</span>` +
          `</div>` +
        `</div>`;
    } else {
      const bubbleInner = `${imagesHtml}${quotesHtml}${renderedUserText ? `<div class="user-message-text" data-i18n-skip="1">${renderedUserText}</div>` : ""}`;
      bubbleHtml = bubbleInner ? `<div class="bubble">${bubbleInner}</div>` : "";
    }
    if (!filesHtml) {
      const colHtml = `<div class="bubble-col"><div class="user-bubble-row">${deliveryHtml}${bubbleHtml || '<div class="bubble"></div>'}</div>${actionsHtml}</div>`;
      return `${dividerHtml}<div class="msg-swipe-stage"><div class="msg-swipe-content">${colHtml}</div>${railHtml}</div>`;
    }
    const colHtml = `<div class="bubble-col user-bubble-stack"><div class="user-bubble-row">${deliveryHtml}<div class="user-bubble-stack-inner">${filesHtml}${bubbleHtml}</div></div>${actionsHtml}</div>`;
    return `${dividerHtml}<div class="msg-swipe-stage"><div class="msg-swipe-content">${colHtml}</div>${railHtml}</div>`;
  }

  if (item.type === "agent") {
    setMessageRawMarkdown(item.id, item.text || "");
    let thoughtHtml = "";
    if (item.thinking) {
      const thoughtKey = `thought:${item.id}`;
      setLazyStepMarkdown(thoughtKey, item.thinking, item.thinking);
      thoughtHtml = `
        <details class="thought-box">
          <summary>🧠 Agent 思考过程 (${item.thinking.length} 字符)</summary>
          <div class="thought-content compact-markdown-body" data-i18n-skip="1" data-lazy-md-key="${escapeHtml(thoughtKey)}" data-md-hydrated="0"></div>
        </details>
      `;
    }
    const runningLabel = typeof t === "function" ? t("执行中...") : "执行中...";
    const isStreamingAgent = Boolean(item.text && isRunning && isLastItem);
    let bodyAttrs = 'data-i18n-skip="1"';
    let bodyHtml;
    if (isStreamingAgent && typeof getStreamingMarkdownParts === "function") {
      const parts = getStreamingMarkdownParts(item.text);
      bodyAttrs = `data-i18n-skip="1" data-stream-session="${parts.sessionId}" data-stream-prefix-len="${parts.prefixLen}"`;
      bodyHtml = `<div class="agent-md-prefix">${parts.prefixHtml}</div><div class="agent-md-tail">${parts.tailHtml}</div>`;
    } else {
      bodyHtml = item.text ? getCachedMarkdown(item.text, { streaming: false }) : `<span style="color:var(--text-muted);">${escapeHtml(runningLabel)}</span>`;
    }
    const artifactsHtml = buildAgentArtifactsHtml(item.artifacts);
    const dividerHtml = item._timeDivider
      ? `<div class="msg-time-divider" data-i18n-skip="1"><span>${escapeHtml(item._timeDivider)}</span></div>`
      : "";
    const railHtml = buildMessageTimeRailHtml(item);
    return `${dividerHtml}
      <div class="msg-swipe-stage">
        <div class="msg-swipe-content">
          <div class="bubble-col">
            <div class="bubble markdown-body">
              ${thoughtHtml}
              <div class="agent-message-body" ${bodyAttrs}>${bodyHtml}</div>
              ${artifactsHtml}
            </div>
            ${buildMessageActionsHtml("agent")}
          </div>
        </div>
        ${railHtml}
      </div>
    `;
  }

  if (item.type === "tools") {
    const isActive = isRunning && isLastItem;
    const toolOnlySteps = item.steps.filter(s => s.kind !== "thinking");
    const toolCount = toolOnlySteps.length;
    const timelineHtml = buildDesktopTimelineHtml(item);

    if (isActive) {
      const liveFocus = (item.focusText || "").trim() || (typeof t === "function" ? t("Working") : "Working");
      return buildActiveFocusRowHtml(liveFocus, item.startedAt, "", timelineHtml, true);
    }

    if (window.CompactModePrefs?.shouldCollapseTools?.()) {
      const totalOps = Math.max(toolCount, item.steps.length);
      return `<div class="tool-batch-compact-line">📄 已完成 ${totalOps} 项检索与命令操作</div>`;
    }

    const summaryText = formatDesktopCompletedSummaryWeb(item);
    return `
      <details class="tool-batch-accordion desktop-completed-accordion">
        <summary class="focus-tool-summary">
          <span class="tool-batch-completed-text">${escapeHtml(summaryText)}</span>
          <svg class="focus-tool-chevron" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="9 6 15 12 9 18"></polyline>
          </svg>
        </summary>
        <div class="desktop-tool-expanded">
          ${timelineHtml}
        </div>
      </details>
    `;
  }

  return "";
}

function buildMessageTimeRailHtml(item) {
  if (!item || !item._railTime) return "";
  const full = item._fullTimeLabel || item._railTime;
  const durHtml = item._durationLabel
    ? `<span class="msg-time-rail-dur">${escapeHtml(item._durationLabel)}</span>`
    : "";
  return `<div class="msg-time-rail" title="${escapeHtml(full)}" data-full-time="${escapeHtml(full)}" data-i18n-skip="1"><span class="msg-time-rail-clock">${escapeHtml(item._railTime)}</span>${durHtml}</div>`;
}

function decorateItemsWithTimestamps(items, isRunning = false) {
  let prevTs = "";
  let lastAgentIdx = -1;
  if (isRunning) {
    for (let i = items.length - 1; i >= 0; i--) {
      if (items[i] && items[i].type === "agent") {
        lastAgentIdx = i;
        break;
      }
    }
  }
  for (let i = 0; i < items.length; i++) {
    const it = items[i];
    if (!it || (it.type !== "user" && it.type !== "agent")) continue;
    const ts = typeof it.timestamp === "string" ? it.timestamp.trim() : "";
    it._timeDivider = MgyMessageTime.dividerLabel(ts, prevTs);
    it._prevTimestamp = prevTs;
    const suppressStreamingDur = it.type === "agent" && (
      Boolean(it.isStreaming) ||
      (isRunning && i === lastAgentIdx && !it.completedAt && !(Number(it.durationMs) > 0))
    );
    const durMs = (it.type === "agent" && !suppressStreamingDur)
      ? MgyMessageTime.resolveDurationMs(it, prevTs)
      : null;
    it._railTime = MgyMessageTime.railTimeLabel(ts);
    it._durationLabel = durMs ? MgyMessageTime.durationLabel(durMs) : "";
    it._fullTimeLabel = MgyMessageTime.fullMenuHeader(ts, durMs);
    if (ts) prevTs = ts;
  }
}

function patchMessageTimestampChrome(rowEl, item) {
  if (!rowEl || !item) return;
  const stage = rowEl.querySelector(":scope > .msg-swipe-stage");
  const existingDivider = rowEl.querySelector(":scope > .msg-time-divider");
  if (item._timeDivider) {
    if (existingDivider) {
      const span = existingDivider.querySelector("span");
      if (span && span.textContent !== item._timeDivider) span.textContent = item._timeDivider;
    } else if (stage) {
      const div = document.createElement("div");
      div.className = "msg-time-divider";
      div.setAttribute("data-i18n-skip", "1");
      div.innerHTML = `<span>${escapeHtml(item._timeDivider)}</span>`;
      rowEl.insertBefore(div, stage);
    }
  } else if (existingDivider) {
    existingDivider.remove();
  }

  if (stage) {
    const existingRail = stage.querySelector(":scope > .msg-time-rail");
    if (item._railTime) {
      const full = item._fullTimeLabel || item._railTime;
      if (existingRail) {
        // Update in-place without detaching DOM node so desktop :hover is never disrupted during streaming.
        if (existingRail.getAttribute("title") !== full) existingRail.setAttribute("title", full);
        if (existingRail.getAttribute("data-full-time") !== full) existingRail.setAttribute("data-full-time", full);
        const clockEl = existingRail.querySelector(".msg-time-rail-clock");
        if (clockEl && clockEl.textContent !== item._railTime) clockEl.textContent = item._railTime;
        const durEl = existingRail.querySelector(".msg-time-rail-dur");
        if (item._durationLabel) {
          if (durEl) {
            if (durEl.textContent !== item._durationLabel) durEl.textContent = item._durationLabel;
          } else {
            const span = document.createElement("span");
            span.className = "msg-time-rail-dur";
            span.textContent = item._durationLabel;
            existingRail.appendChild(span);
          }
        } else if (durEl) {
          durEl.remove();
        }
      } else {
        const nextRailHtml = buildMessageTimeRailHtml(item);
        if (nextRailHtml) {
          const tmp = document.createElement("div");
          tmp.innerHTML = nextRailHtml;
          const nextRail = tmp.firstElementChild;
          if (nextRail) stage.appendChild(nextRail);
        }
      }
    } else if (existingRail) {
      existingRail.remove();
    }
  }
}

function buildAgentArtifactsSig(artifacts) {
  if (!Array.isArray(artifacts) || artifacts.length === 0) return "";
  return artifacts.map(a => `${a.uri || ""}|${a.title || ""}|${a.summary || ""}`).join("\n");
}

function buildAgentArtifactsHtml(artifacts) {
  if (!Array.isArray(artifacts) || artifacts.length === 0) return "";
  const sigAttr = escapeHtml(buildAgentArtifactsSig(artifacts));
  return `<div class="message-artifact-cards" data-art-sig="${sigAttr}">` +
    artifacts.map(art => {
      const title = escapeHtml(art.title || (typeof t === "function" ? t("文档详情") : "文档详情"));
      const summary = art.summary ? `<div class="artifact-card-summary" data-i18n-skip="1">${escapeHtml(art.summary)}</div>` : "";
      const uriAttr = escapeHtml(art.uri || "");
      return `
        <div class="artifact-preview-card" data-uri="${uriAttr}" data-title="${title}">
          <div class="artifact-card-header">
            <span class="artifact-card-icon">📄</span>
            <span class="artifact-card-title" data-i18n-skip="1">${title}</span>
          </div>
          ${summary}
        </div>
      `;
    }).join("") + `</div>`;
}

function patchAgentBodyHtml(bodyEl, bodyHtml, streamingParts = null) {
  if (!bodyEl) return;
  if (streamingParts && typeof streamingParts === "object") {
    let prefixEl = bodyEl.querySelector?.(":scope > .agent-md-prefix") || null;
    let tailEl = bodyEl.querySelector?.(":scope > .agent-md-tail") || null;
    if (bodyEl._mdStreamSessionId === undefined) {
      const attrSession = Number(bodyEl.getAttribute?.("data-stream-session") || "0");
      const attrPrefixLen = Number(bodyEl.getAttribute?.("data-stream-prefix-len") || "0");
      if (attrSession > 0) {
        bodyEl._mdStreamSessionId = attrSession;
        bodyEl._mdStreamPrefixLen = attrPrefixLen;
      }
    }
    if (prefixEl && tailEl && !streamingParts.reset && bodyEl._mdStreamSessionId === streamingParts.sessionId) {
      if (streamingParts.prefixLen === bodyEl._mdStreamPrefixLen) {
        // Pure tail update: keep all sealed blocks, KaTeX, Mermaid SVGs & embeds completely untouched!
        tailEl.innerHTML = streamingParts.tailHtml;
        return;
      }
      if (streamingParts.prefixLen > bodyEl._mdStreamPrefixLen && streamingParts.newlySealedHtml) {
        // Append-only seal: insert only newly closed blocks at end of .agent-md-prefix
        prefixEl.insertAdjacentHTML("beforeend", streamingParts.newlySealedHtml);
        bodyEl._mdStreamPrefixLen = streamingParts.prefixLen;
        bodyEl.setAttribute?.("data-stream-prefix-len", String(streamingParts.prefixLen));
        tailEl.innerHTML = streamingParts.tailHtml;
        return;
      }
    }
    // First streaming frame on this element or prefix reset: mount dual prefix/tail containers once.
    bodyEl.innerHTML = `<div class="agent-md-prefix">${streamingParts.prefixHtml}</div><div class="agent-md-tail">${streamingParts.tailHtml}</div>`;
    bodyEl._mdStreamSessionId = streamingParts.sessionId;
    bodyEl._mdStreamPrefixLen = streamingParts.prefixLen;
    bodyEl.setAttribute?.("data-stream-session", String(streamingParts.sessionId));
    bodyEl.setAttribute?.("data-stream-prefix-len", String(streamingParts.prefixLen));
    return;
  }

  bodyEl._mdStreamSessionId = 0;
  bodyEl._mdStreamPrefixLen = 0;
  bodyEl.removeAttribute?.("data-stream-session");
  bodyEl.removeAttribute?.("data-stream-prefix-len");

  const savedTableScrolls = typeof window !== "undefined" && typeof window.MgyTableScroll?.captureScrollPositions === "function"
    ? window.MgyTableScroll.captureScrollPositions(bodyEl)
    : null;
  const restoreSavedTables = () => {
    if (savedTableScrolls && typeof window !== "undefined" && typeof window.MgyTableScroll?.restoreScrollPositions === "function") {
      window.MgyTableScroll.restoreScrollPositions(bodyEl, savedTableScrolls);
    }
  };

  const existingHydrated = bodyEl.querySelectorAll('.agent-embed-card[data-hydrated="true"]');
  if (!existingHydrated || existingHydrated.length === 0) {
    bodyEl.innerHTML = bodyHtml;
    restoreSavedTables();
    return;
  }

  // If settling out of append-only .agent-md-prefix/.agent-md-tail while hydrated embeds live inside prefix,
  // unwrap the prefix container in place so the top-level reconciliation below preserves live iframes.
  const streamPrefix = bodyEl.querySelector?.(":scope > .agent-md-prefix");
  if (streamPrefix) {
    while (streamPrefix.firstChild) {
      bodyEl.insertBefore(streamPrefix.firstChild, streamPrefix);
    }
    streamPrefix.remove();
    bodyEl.querySelector?.(":scope > .agent-md-tail")?.remove();
  }

  // Preserve live hydrated <agent-embed> cards in place so streaming token updates
  // never detach or reload mounted iframes.
  const temp = document.createElement("div");
  temp.innerHTML = bodyHtml;
  const incomingCards = Array.from(temp.querySelectorAll(".agent-embed-card"));
  if (incomingCards.length !== existingHydrated.length) {
    bodyEl.innerHTML = bodyHtml;
    restoreSavedTables();
    return;
  }
  for (let i = 0; i < incomingCards.length; i++) {
    if (incomingCards[i].getAttribute("data-src") !== existingHydrated[i].getAttribute("data-src")) {
      bodyEl.innerHTML = bodyHtml;
      restoreSavedTables();
      return;
    }
    // Only support non-destructive top-level preservation; fall back if nested cleanly via cache
    if (incomingCards[i].parentElement !== temp || existingHydrated[i].parentElement !== bodyEl) {
      bodyEl.innerHTML = bodyHtml;
      restoreSavedTables();
      return;
    }
  }

  // Reconcile segments before/between/after each surviving hydrated card without detaching the card
  const tempNodes = Array.from(temp.childNodes);
  let cursor = bodyEl.firstChild;
  let cardIdx = 0;

  for (const node of tempNodes) {
    if (node.nodeType === 1 && node.classList.contains("agent-embed-card")) {
      const liveCard = existingHydrated[cardIdx++];
      while (cursor && cursor !== liveCard) {
        const next = cursor.nextSibling;
        bodyEl.removeChild(cursor);
        cursor = next;
      }
      if (cursor === liveCard) {
        cursor = liveCard.nextSibling;
      }
    } else {
      bodyEl.insertBefore(node, cursor);
    }
  }
  while (cursor) {
    const next = cursor.nextSibling;
    bodyEl.removeChild(cursor);
    cursor = next;
  }
  restoreSavedTables();
}

function scheduleRenderMessages(steps, isRunning = false) {
  const targetCascadeId = activeCascadeId;
  pendingRenderData = { steps, isRunning, cascadeId: targetCascadeId };
  if (!pendingRenderRaf) {
    pendingRenderRaf = requestAnimationFrame(() => {
      pendingRenderRaf = null;
      const queued = pendingRenderData;
      pendingRenderData = null;
      if (queued && queued.cascadeId === activeCascadeId) {
        renderMessages(queued.steps, queued.isRunning);
      }
    });
  }
}

const LATEX_TRIGGER_RE = /\$\$|\\\[|\\\(|\\begin\{(?:equation|align|aligned|alignat|alignedat|gather|gathered|multline|flalign|eqnarray|subequations|split|cases|dcases|rcases|matrix|pmatrix|bmatrix|Bmatrix|vmatrix|Vmatrix|smallmatrix|displaymath)\*?\}|(?:```|~~~)[ \t]*(?:latex|tex|math|katex)\b|(?:^|[^\\$])\$(?!\s)(?=[^$\n]*[\\^_{}=<>+\-*/a-zA-Z])(?![\d,.]+(?:\s|$))[^$\n]{0,179}[^$\n\s]\$/i;
let katexLazyLoadPromise = null;

function textLikelyContainsLatex(text) {
  return typeof text === "string" && text.length >= 3 && LATEX_TRIGGER_RE.test(text);
}

function ensureKatexLoaded() {
  if (typeof window === "undefined" || typeof document === "undefined") return Promise.resolve(false);
  if (window.katex && typeof window.katex.renderToString === "function") return Promise.resolve(true);
  if (katexLazyLoadPromise) return katexLazyLoadPromise;

  katexLazyLoadPromise = new Promise((resolve) => {
    let cssPromise = Promise.resolve(true);
    const existingCss = document.querySelector('link[data-mgy-katex-css="1"], link[href*="katex.min.css"]');
    if (!existingCss) {
      cssPromise = new Promise((res) => {
        const link = document.createElement("link");
        link.rel = "stylesheet";
        link.href = "/js/vendor/katex/katex.min.css?v=1";
        link.setAttribute("data-mgy-katex-css", "1");
        let done = false;
        const finish = () => {
          if (done) return;
          done = true;
          res(true);
        };
        link.onload = finish;
        link.onerror = finish;
        setTimeout(finish, 1500);
        document.head.appendChild(link);
      });
    }
    const loadScript = (src) => new Promise((res) => {
      const s = document.createElement("script");
      s.src = src;
      s.async = true;
      s.onload = () => res(true);
      s.onerror = () => {
        try { s.remove(); } catch (_) {}
        res(false);
      };
      document.head.appendChild(s);
    });
    const jsPromise = loadScript("/js/vendor/katex/katex.min.js?v=1").then(async (ok) => {
      if (!ok || !window.katex) {
        return false;
      }
      await loadScript("/js/vendor/katex/mhchem.min.js?v=1");
      return true;
    });
    Promise.all([jsPromise, cssPromise]).then(([jsOk]) => {
      if (!jsOk) {
        katexLazyLoadPromise = null;
        resolve(false);
        return;
      }
      resolve(true);
    });
  }).then((loaded) => {
    if (loaded) {
      try {
        if (typeof window !== "undefined" && typeof window.clearMarkdownCache === "function") {
          window.clearMarkdownCache();
        } else if (typeof markdownCache !== "undefined" && markdownCache && typeof markdownCache.clear === "function") {
          markdownCache.clear();
        }
        if (typeof streamingMdMemo !== "undefined" && streamingMdMemo) {
          streamingMdMemo.sessionId = (streamingMdMemo.sessionId || 0) + 1;
          streamingMdMemo.fullPrefix = "";
          streamingMdMemo.prefixHtml = "";
        }
      } catch (_) {}
      const streamEl = document.getElementById("messages-stream");
      if (streamEl) {
        streamEl.querySelectorAll(".message-row").forEach((row) => {
          if (row.querySelector(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
            row.removeAttribute("data-fp");
          }
        });
      }
      if (activeCascadeId && typeof getSessionStepsCache === "function") {
        const cached = getSessionStepsCache(activeCascadeId);
        if (cached && Array.isArray(cached.steps)) {
          renderMessages(cached.steps, Boolean(cached.isRunning), { preserveScrollOnPrepend: true });
        }
      }
      if (typeof window.rerenderMarkdownViewerIfOpen === "function") {
        window.rerenderMarkdownViewerIfOpen();
      }
    }
    return loaded;
  });
  return katexLazyLoadPromise;
}
window.ensureKatexLoaded = ensureKatexLoaded;

function maybeTriggerKatexLazyLoad(items, streamEl, changedRoots = null) {
  if (typeof window === "undefined" || (window.katex && typeof window.katex.renderToString === "function")) return;
  if (katexLazyLoadPromise) return;
  if (Array.isArray(changedRoots) && changedRoots.length > 0) {
    for (let i = 0; i < changedRoots.length; i++) {
      if (changedRoots[i]?.querySelector?.(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
        ensureKatexLoaded();
        return;
      }
    }
  } else if (streamEl && streamEl.querySelector(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
    ensureKatexLoaded();
    return;
  }
  if (!Array.isArray(items) || items.length === 0) return;
  for (let i = 0; i < items.length; i++) {
    const it = items[i];
    if (!it) continue;
    if (textLikelyContainsLatex(it.text) || textLikelyContainsLatex(it.thinking)) {
      ensureKatexLoaded();
      return;
    }
    if (Array.isArray(it.steps)) {
      for (let j = 0; j < it.steps.length; j++) {
        const st = it.steps[j];
        if (st && (textLikelyContainsLatex(st.markdown) || textLikelyContainsLatex(st.text))) {
          ensureKatexLoaded();
          return;
        }
      }
    }
  }
}

function buildUserDeliveryStatusHtml(status, compact = false) {
  if (!status) return "";
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const cls = compact ? "msg-delivery-status is-compact" : "msg-delivery-status";
  if (status === "sending") {
    return `<div class="${cls} is-sending" data-delivery-status="sending" aria-label="${escapeHtml(_t("发送中"))}" title="${escapeHtml(_t("发送中"))}"><span class="msg-delivery-spinner" aria-hidden="true"></span></div>`;
  }
  if (status === "delivered") {
    return `<div class="${cls} is-delivered" data-delivery-status="delivered" aria-label="${escapeHtml(_t("已送达"))}" title="${escapeHtml(_t("已送达"))}"><svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1.2 14.4L6.8 12.4l1.41-1.41 2.59 2.58 5.79-5.79L18 9.2l-7.2 7.2z"/></svg></div>`;
  }
  if (status === "confirming") {
    return `<div class="${cls} is-confirming" data-delivery-status="confirming" aria-label="${escapeHtml(_t("等待服务端确认"))}" title="${escapeHtml(_t("等待服务端确认"))}"><svg width="11.5" height="11.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><polyline points="12 7 12 12 15 14"></polyline></svg></div>`;
  }
  return "";
}
window.buildUserDeliveryStatusHtml = buildUserDeliveryStatusHtml;

const pendingOptimisticSendsByCascade = new Map();
const recentlyDeliveredUserMsgByCascade = new Map();
const PENDING_OPTIMISTIC_TTL_MS = 35000;

window.hasActiveSendDelivery = function hasActiveSendDelivery(cascadeId) {
  if (!cascadeId) return false;
  if (pendingOptimisticSendsByCascade.has(cascadeId)) return true;
  const recent = recentlyDeliveredUserMsgByCascade.get(cascadeId);
  if (recent && recent.expiresAt > Date.now()) return true;
  if (typeof LocalQueueManager !== "undefined" && typeof LocalQueueManager.hasActiveDeliveryStatus === "function" && LocalQueueManager.hasActiveDeliveryStatus()) {
    return true;
  }
  return false;
};

function revokeOptimisticEntryBlobUrls(entry) {
  if (!entry || !Array.isArray(entry.images) || typeof revokeMediaBlobUrl !== "function") return;
  for (const img of entry.images) {
    if (img && img.previewUrl) {
      revokeMediaBlobUrl(img.previewUrl);
    }
  }
}

window.recordPendingOptimisticSend = function recordPendingOptimisticSend(cascadeId, entry) {
  if (!cascadeId || !entry) return;
  const prev = pendingOptimisticSendsByCascade.get(cascadeId);
  if (prev && prev.id !== entry.id) {
    revokeOptimisticEntryBlobUrls(prev);
  }
  const normalized = {
    ...entry,
    deliveryStatus: entry.deliveryStatus || "sending",
    deliveredAt: entry.deliveredAt || null,
  };
  pendingOptimisticSendsByCascade.set(cascadeId, normalized);
  if (cascadeId === activeCascadeId && (chatSyncState === "syncing" || chatSyncState === "retrying")) {
    setChatSyncPillState("live");
  }
};

window.updatePendingOptimisticDeliveryStatus = function updatePendingOptimisticDeliveryStatus(cascadeId, id, status) {
  if (!cascadeId) return;
  const cur = pendingOptimisticSendsByCascade.get(cascadeId);
  if (cur && (!id || cur.id === id)) {
    cur.deliveryStatus = status;
    if (status === "delivered" && !cur.deliveredAt) {
      cur.deliveredAt = Date.now();
    }
    pendingOptimisticSendsByCascade.set(cascadeId, cur);
  }
  if (id) {
    const rowEl = document.getElementById(id);
    if (rowEl) {
      const targetRow = rowEl.querySelector(".user-bubble-row") || rowEl.querySelector(".bubble-col") || rowEl;
      const existingBadge = targetRow.querySelector(".msg-delivery-status");
      const nextHtml = buildUserDeliveryStatusHtml(status);
      if (existingBadge) {
        if (nextHtml) {
          existingBadge.outerHTML = nextHtml;
        } else {
          existingBadge.remove();
        }
      } else if (nextHtml) {
        targetRow.insertAdjacentHTML("afterbegin", nextHtml);
      }
    }
  }
};

function scheduleRecentlyDeliveredUserMessage(cascadeId, itemId, holdMs) {
  if (!cascadeId || !itemId) return;
  const prev = recentlyDeliveredUserMsgByCascade.get(cascadeId);
  if (prev?.timer) clearTimeout(prev.timer);
  const clampedMs = Math.max(1800, Math.min(4000, holdMs || 3500));
  const timer = setTimeout(() => {
    const cur = recentlyDeliveredUserMsgByCascade.get(cascadeId);
    if (cur && cur.itemId === itemId) {
      recentlyDeliveredUserMsgByCascade.delete(cascadeId);
      const el = document.getElementById(itemId);
      if (el) {
        el.querySelector(".msg-delivery-status")?.remove();
      }
    }
  }, clampedMs);
  recentlyDeliveredUserMsgByCascade.set(cascadeId, {
    itemId,
    expiresAt: Date.now() + clampedMs,
    timer,
  });
}

window.clearPendingOptimisticSend = function clearPendingOptimisticSend(cascadeId, id = null, opts = null) {
  if (!cascadeId) return;
  const cur = pendingOptimisticSendsByCascade.get(cascadeId);
  if (!cur) return;
  if (id && cur.id !== id) return;
  if (!opts || opts.revokeBlobs !== false) {
    revokeOptimisticEntryBlobUrls(cur);
  }
  pendingOptimisticSendsByCascade.delete(cascadeId);
};

