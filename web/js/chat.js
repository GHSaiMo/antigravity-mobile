// --- Chat View & Real-Time Stream ---

let activeWs = null;
let wsReconnectTimer = null;
let wsReconnectAttempts = 0;
let draftDebounceTimer = null;
let userIsNearBottom = true;
let autoFollowStream = true;
let isUserTouching = false;
let lastTouchClientY = null;
let isProgrammaticScroll = false;
let programmaticScrollTimer = null;
let hasInitiallyAligned = false;
let prevWasRunning = false;
let currentCanProceed = false;
let currentProceedArtifactUri = null;
let pendingRenderRaf = null;
let pendingRenderData = null;
const scheduledTaskCascadeMap = new Map();
/**
 * 内存级会话阅读位置书签（仅在当前页面生命周期有效；刷新页面或清理缓存后清空）。
 * 仅在用户主动离开底部停留时存储；处于底部、回底或发送消息后直接移除（无书签即默认落底）。
 * @type {Map<string, {anchorMessageId: string, offsetFromTop: number}>}
 */
const chatScrollBookmarks = new Map();
let chatEntryScrollContext = null;
let chatBookmarkSaveDebounceTimer = null;

function clearChatScrollBookmarks() {
  chatScrollBookmarks.clear();
  chatEntryScrollContext = null;
  if (chatBookmarkSaveDebounceTimer) {
    clearTimeout(chatBookmarkSaveDebounceTimer);
    chatBookmarkSaveDebounceTimer = null;
  }
}

function markChatScrollBookmarkAtBottom(cascadeId) {
  if (!cascadeId) return;
  chatScrollBookmarks.delete(cascadeId);
}

function saveCurrentChatScrollBookmark(cascadeId) {
  if (!cascadeId || !hasInitiallyAligned) return;
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl || streamEl.__currentCascadeId !== cascadeId) return;
  if (streamEl.clientHeight <= 0) return;
  const rows = Array.from(streamEl.querySelectorAll(".message-row[id]")).filter(
    (r) => r.id && r.id !== "agent-thinking-indicator" && !r.id.startsWith("temp-user-") && r.offsetParent !== null
  );
  if (rows.length === 0) return;

  const dist = Math.max(0, streamEl.scrollHeight - streamEl.scrollTop - streamEl.clientHeight);
  const isAtBottomNow = dist <= 48;

  if (!prevWasRunning && typeof markConversationAsRead === "function") {
    markConversationAsRead(cascadeId);
  }

  // 铁律：仅在用户本次亲手手动滑动/跳轮打断跟底时才写入书签；
  // 自动跟底态绝不因异步 Mermaid/KaTeX/图片撑高产生幽灵书签。
  const ctx = chatEntryScrollContext && chatEntryScrollContext.cascadeId === cascadeId
    ? chatEntryScrollContext
    : null;
  if (autoFollowStream || !ctx?.hasUserManuallyScrolled) {
    if (isAtBottomNow && autoFollowStream) {
      chatScrollBookmarks.delete(cascadeId);
    }
    return;
  }

  if (isAtBottomNow) {
    chatScrollBookmarks.delete(cascadeId);
    return;
  }

  const streamRect = streamEl.getBoundingClientRect();
  const visibleMatch = findFirstVisibleMessageRow(rows, streamRect.top + 8);
  let topRow = visibleMatch ? visibleMatch.row : null;
  let topRowRect = visibleMatch ? visibleMatch.rect : null;
  if (!topRow) {
    topRow = rows[0];
    topRowRect = topRow.getBoundingClientRect();
  }
  if (topRow && topRowRect) {
    const rawOffset = topRowRect.top - streamRect.top;
    const clampedOffset = Math.min(Math.max(rawOffset, -Math.max(topRowRect.height, 40)), streamEl.clientHeight || 600);
    chatScrollBookmarks.set(cascadeId, {
      anchorMessageId: topRow.id,
      offsetFromTop: clampedOffset,
    });
  }
}

function findFirstVisibleMessageRow(rows, thresholdTop) {
  const n = rows ? rows.length : 0;
  if (n === 0) return null;
  let lo = 0;
  let hi = n - 1;
  let best = null;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    let probe = mid;
    let rect = rows[probe].getBoundingClientRect();
    if (rect.height <= 0) {
      let found = -1;
      for (let k = mid + 1; k <= hi; k++) {
        const r = rows[k].getBoundingClientRect();
        if (r.height > 0) {
          found = k;
          rect = r;
          break;
        }
      }
      if (found === -1) {
        for (let k = mid - 1; k >= lo; k--) {
          const r = rows[k].getBoundingClientRect();
          if (r.height > 0) {
            found = k;
            rect = r;
            break;
          }
        }
        if (found === -1) break;
        if (rect.bottom > thresholdTop) {
          best = { row: rows[found], rect };
          hi = found - 1;
        } else {
          break;
        }
        continue;
      }
      probe = found;
    }
    if (rect.bottom > thresholdTop) {
      best = { row: rows[probe], rect };
      hi = mid - 1;
    } else {
      lo = probe + 1;
    }
  }
  return best;
}

let pendingScrollEndBookmarkCascadeId = null;

function scheduleLiveChatBookmarkCapture(cascadeId) {
  if (chatBookmarkSaveDebounceTimer) {
    clearTimeout(chatBookmarkSaveDebounceTimer);
  }
  chatBookmarkSaveDebounceTimer = setTimeout(() => {
    chatBookmarkSaveDebounceTimer = null;
    if (cascadeId && cascadeId === activeCascadeId && hasInitiallyAligned && !isProgrammaticScroll) {
      saveCurrentChatScrollBookmark(cascadeId);
    }
  }, 140);
}

function prepareChatEntryScrollContext(cascadeId, summary) {
  if (chatBookmarkSaveDebounceTimer) {
    clearTimeout(chatBookmarkSaveDebounceTimer);
    chatBookmarkSaveDebounceTimer = null;
  }
  pendingScrollEndBookmarkCascadeId = null;
  if (!cascadeId) {
    chatEntryScrollContext = null;
    return;
  }
  const isRunningSummary = summary?.status === "CASCADE_RUN_STATUS_RUNNING" || Boolean(summary?.hasRunningTasks);
  const isUnreadOnEntry = Boolean(
    summary &&
    !isRunningSummary &&
    typeof isConversationUnread === "function" &&
    isConversationUnread(summary)
  );
  chatEntryScrollContext = {
    cascadeId,
    bookmark: chatScrollBookmarks.get(cascadeId) || null,
    isUnreadOnEntry,
    hasUserManuallyScrolled: false,
    hasAppliedAnchor: false,
    lastAppliedAnchorId: null,
    appliedServerUpgrade: false,
  };
}

/**
 * 统一进场目标解析（三档极简确定性规则，与 iOS / Android 完全对齐）：
 * 0. 运行中 / 流式输出 → 最底部；
 * 1. 有新未读对话且第一次点进来 → 最新一轮 Agent 回复开头（优先于旧书签）；
 * 2. 上次手动滑动停留在非底部位置（书签）且锚点仍在当前 DOM 内 → 恢复该书签高度；
 * 3. 默认兜底 → 最底部。
 */
function resolveWebEntryScrollTarget(streamEl, items, isRunning = false) {
  if (!Array.isArray(items) || items.length === 0) return { type: "bottom" };
  const ctx = chatEntryScrollContext;
  if (!ctx || ctx.cascadeId !== activeCascadeId) return { type: "bottom" };
  if (isRunning) return { type: "bottom" };

  if (ctx.isUnreadOnEntry && items[items.length - 1]?.type !== "user") {
    let lastUserIdx = -1;
    for (let i = items.length - 1; i >= 0; i--) {
      if (items[i]?.type === "user") {
        lastUserIdx = i;
        break;
      }
    }
    let agentItem = null;
    if (lastUserIdx >= 0) {
      for (let i = lastUserIdx + 1; i < items.length; i++) {
        if (items[i]?.type === "agent" && items[i]?.id) {
          agentItem = items[i];
          break;
        }
      }
    } else {
      for (let i = items.length - 1; i >= 0; i--) {
        if (items[i]?.type === "agent" && items[i]?.id) {
          agentItem = items[i];
          break;
        }
      }
    }
    if (agentItem?.id) {
      const agentEl = document.getElementById(agentItem.id);
      if (agentEl && streamEl.contains(agentEl) && agentEl.offsetParent !== null) {
        return { type: "unreadAgentStart", messageId: agentItem.id, offsetFromTop: 8 };
      }
    }
  }

  const bm = ctx.bookmark;
  if (bm && bm.anchorMessageId) {
    const anchorEl = document.getElementById(bm.anchorMessageId);
    if (anchorEl && streamEl.contains(anchorEl) && anchorEl.offsetParent !== null) {
      return { type: "bookmark", messageId: bm.anchorMessageId, offsetFromTop: bm.offsetFromTop || 0 };
    }
  }
  return { type: "bottom" };
}

function applyWebEntryScrollTarget(streamEl, target) {
  if (!streamEl || !target) return;
  const maxScrollTop = Math.max(0, streamEl.scrollHeight - streamEl.clientHeight);

  if (target.type === "bottom") {
    autoFollowStream = true;
    userIsNearBottom = true;
    markProgrammaticStreamScroll(220);
    streamEl.scrollTop = streamEl.scrollHeight;
    pjsLastScrollTop = streamEl.scrollTop;
    pjsLastScrollHeight = streamEl.scrollHeight;
    hidePromptJumpStepperImmediately();
    return;
  }

  const row = target.messageId ? document.getElementById(target.messageId) : null;
  if (!row || !streamEl.contains(row)) {
    autoFollowStream = true;
    userIsNearBottom = true;
    markProgrammaticStreamScroll(220);
    streamEl.scrollTop = streamEl.scrollHeight;
    pjsLastScrollTop = streamEl.scrollTop;
    pjsLastScrollHeight = streamEl.scrollHeight;
    return;
  }

  if (target.type === "unreadAgentStart" && activeCascadeId) {
    // 新未读回复优先生效，清理过时旧书签
    chatScrollBookmarks.delete(activeCascadeId);
  }

  markProgrammaticStreamScroll(240);
  const streamRect = streamEl.getBoundingClientRect();
  const rowRect = row.getBoundingClientRect();
  const desiredOffsetFromTop = target.offsetFromTop || 0;
  const desiredTop = streamEl.scrollTop + (rowRect.top - streamRect.top) - desiredOffsetFromTop;
  streamEl.scrollTop = Math.min(Math.max(0, desiredTop), maxScrollTop);
  pjsLastScrollTop = streamEl.scrollTop;
  pjsLastScrollHeight = streamEl.scrollHeight;

  const remainingDist = Math.max(0, streamEl.scrollHeight - streamEl.scrollTop - streamEl.clientHeight);
  if (target.type === "unreadAgentStart" && remainingDist <= 24) {
    // 未读 Agent 回复较短、对齐后已自然触底：保持自动跟底态且不弹出回底按钮
    autoFollowStream = true;
    userIsNearBottom = true;
    hidePromptJumpStepperImmediately();
  } else {
    autoFollowStream = false;
    userIsNearBottom = remainingDist <= 48;
    if (userIsNearBottom) {
      hidePromptJumpStepperImmediately();
    }
  }
}

function isCascadeScheduledTask(cascadeId = activeCascadeId) {
  if (!cascadeId) return false;
  if (scheduledTaskCascadeMap.get(cascadeId) === true) return true;
  if (typeof currentTrajectories !== "undefined" && currentTrajectories?.[cascadeId]?.isScheduledTask) return true;
  return false;
}

function cleanInternalSystemMessage(text) {
  if (!text) return "";
  let t = String(text).trim();
  if (!t) return "";

  // Strip "The following is a <SYSTEM_MESSAGE>..." preamble first
  t = t.replace(/The following is a <SYSTEM_MESSAGE> not actually sent by the user[\s\S]*?(?:<SYSTEM_MESSAGE>|$)/gi, "");
  // Strip <SYSTEM_MESSAGE>...</SYSTEM_MESSAGE>
  t = t.replace(/<SYSTEM_MESSAGE>[\s\S]*?<\/SYSTEM_MESSAGE>/gi, "");
  t = t.trim();

  if (!t || t === "</SYSTEM_MESSAGE>" || t === "<SYSTEM_MESSAGE>") {
    return "";
  }
  if (t.startsWith("<SYSTEM_MESSAGE>") || t.startsWith("The following is a <SYSTEM_MESSAGE>")) {
    return "";
  }
  if (t.startsWith("[Message]") && t.includes("priority=MESSAGE_PRIORITY_")) {
    return "";
  }
  if (t.startsWith('Task id "') && t.includes("finished with result:")) {
    return "";
  }
  return t;
}

function updateProceedButton(canProceed) {
  const proceedGroup = document.getElementById("proceed-chip-group");
  const proceedBtn = document.getElementById("btn-proceed");
  const proceedDismissBtn = document.getElementById("btn-proceed-dismiss");
  if (proceedGroup) {
    proceedGroup.classList.toggle("hidden", !canProceed);
  }
  if (proceedBtn) {
    if (canProceed) {
      proceedBtn.classList.remove("hidden");
    } else {
      proceedBtn.classList.add("hidden");
    }
  }
  if (proceedDismissBtn) {
    const showDismiss = Boolean(canProceed && window.WorkbenchPrefs?.isFloatingComposerEnabled?.());
    proceedDismissBtn.classList.toggle("hidden", !showDismiss);
  }
  window.Phase3?.renderSuggestedResponses?.();
}

function updateContinueButton(canContinue) {
  const continueBtn = document.getElementById("btn-continue");
  if (continueBtn) {
    if (canContinue) {
      continueBtn.classList.remove("hidden");
    } else {
      continueBtn.classList.add("hidden");
    }
  }
  window.Phase3?.renderSuggestedResponses?.();
}

function checkLatestMessageIsError(stepsOrItems, isRunning, preGrouped = false) {
  if (isRunning) return false;
  if (!stepsOrItems || stepsOrItems.length === 0) return false;
  const items = preGrouped ? stepsOrItems : groupSteps(stepsOrItems);
  if (items.length === 0) return false;
  const lastItem = items[items.length - 1];
  if (lastItem && lastItem.type === "error") return true;
  for (let i = items.length - 1; i >= 0; i--) {
    if (items[i].type !== "user") {
      return items[i].type === "error";
    }
  }
  return false;
}

// --- Floating Interaction Card Management ---
let currentPendingInteraction = null;
let selectedInteractionOptionId = null;
let isSubmittingInteraction = false;
let isInteractionCardExpanded = false;
let isInteractionDiffExpanded = false;
let currentPendingInteractionSig = "";

function updatePendingInteraction(interaction, isRunning) {
  const container = document.getElementById("interaction-card-container");
  if (!container) return;

  const hasOptionsOrQuestions = (interaction?.options && interaction.options.length > 0) ||
    interaction?.hasWriteIn ||
    (interaction?.questions && interaction.questions.length > 0);
  if (!isRunning || !interaction || !hasOptionsOrQuestions) {
    currentPendingInteraction = null;
    currentPendingInteractionSig = "";
    selectedInteractionOptionId = null;
    singleMultiSelections = [];
    singleWriteInActive = false;
    singleWriteInText = "";
    multiQuestionSelections = {};
    multiQuestionMultiSelections = {};
    multiQuestionWriteInActives = {};
    multiQuestionWriteIns = {};
    isInteractionCardExpanded = false;
    isInteractionDiffExpanded = false;
    container.innerHTML = "";
    container.classList.add("hidden");
    window.Phase3?.renderSuggestedResponses?.();
    return;
  }

  let payloadSig = "";
  try {
    payloadSig = JSON.stringify(interaction);
  } catch (_) {
    payloadSig = `${interaction.stepIndex}|${interaction.type}|${interaction.title}`;
  }

  const isIdentityChanged = !currentPendingInteraction ||
    currentPendingInteraction.stepIndex !== interaction.stepIndex ||
    currentPendingInteraction.type !== interaction.type ||
    currentPendingInteraction.title !== interaction.title;

  const isDifferent = isIdentityChanged ||
    payloadSig !== currentPendingInteractionSig ||
    container.classList.contains("hidden") ||
    !container.firstElementChild;

  currentPendingInteraction = interaction;
  currentPendingInteractionSig = payloadSig;

  if (isIdentityChanged) {
    selectedInteractionOptionId = interaction.defaultOptionId || interaction.options?.[0]?.id || (interaction.hasWriteIn ? "__write_in__" : "");
    singleMultiSelections = [];
    singleWriteInActive = false;
    singleWriteInText = "";
    multiQuestionSelections = {};
    multiQuestionMultiSelections = {};
    multiQuestionWriteInActives = {};
    multiQuestionWriteIns = {};
    isInteractionCardExpanded = false;
    isInteractionDiffExpanded = false;
  } else if (!selectedInteractionOptionId) {
    selectedInteractionOptionId = interaction.defaultOptionId || interaction.options?.[0]?.id || (interaction.hasWriteIn ? "__write_in__" : "");
  }

  if (!isDifferent) {
    return;
  }

  renderInteractionCard(isIdentityChanged);
  window.Phase3?.closeExpandedComposer?.();
  window.Phase3?.renderSuggestedResponses?.();
}

let singleMultiSelections = [];
let singleWriteInActive = false;
let multiQuestionSelections = {};
let multiQuestionMultiSelections = {};
let multiQuestionWriteInActives = {};
let multiQuestionWriteIns = {};
let singleWriteInText = "";

function isInteractionOptionWriteIn(opt, hasWriteIn, isPermission) {
  if (!opt) return false;
  if (opt.id === "__write_in__") return true;
  if (!hasWriteIn) return false;
  if (opt.isDeny) return true;
  if (isPermission && opt.id === "5") return true;
  return false;
}

function buildOptionIndicatorHtml(isMulti, isSelected, extraClass = "") {
  if (isMulti) {
    return `<span class="interaction-option-checkbox ${extraClass}" style="margin-top: 1.5px; width: 16px; height: 16px; border-radius: 4px; border: 1.5px solid ${isSelected ? '#3b82f6' : 'var(--text-secondary)'}; background: ${isSelected ? '#3b82f6' : 'transparent'}; display: flex; align-items: center; justify-content: center; flex-shrink: 0;">${isSelected ? '<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="#ffffff" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"></polyline></svg>' : ''}</span>`;
  }
  return `<span class="interaction-option-radio" style="margin-top: 2px; width: 15px; height: 15px; border-radius: 50%; border: 1.5px solid ${isSelected ? '#3b82f6' : 'var(--text-secondary)'}; display: flex; align-items: center; justify-content: center; flex-shrink: 0;">${isSelected ? '<span style="width: 7px; height: 7px; border-radius: 50%; background: #3b82f6;"></span>' : ''}</span>`;
}

function resolveWriteInLabel(raw) {
  if (!raw || !raw.trim()) return "自定义输入";
  const lower = raw.trim().toLowerCase();
  if (lower === "other" || lower === "write in" || lower === "write in...") return "自定义输入";
  return raw;
}

function resolveWriteInPlaceholder(raw, isDeny) {
  if (!raw || !raw.trim()) return isDeny ? "告诉 Agent 应该怎么做..." : "输入自定义回答...";
  const lower = raw.trim().toLowerCase();
  if (lower.includes("write in your response") || lower.includes("write in")) return "输入自定义回答...";
  if (lower.includes("tell the agent") || lower.includes("what to do instead")) return "告诉 Agent 应该怎么做...";
  return raw;
}

function resolveCompactInteractionCategory(interaction) {
  if (interaction.permissionGrant) return "权限确认";
  switch (interaction.type) {
    case "permission":
    case "file_permission":
      return "权限确认";
    case "browser_download":
      return "下载确认";
    case "approval":
      return "操作确认";
    case "ask_question":
      return "询问用户";
    case "run_command":
      return "执行命令";
    case "mcp":
      return "MCP 工具确认";
    case "elicitation":
      return "补充信息";
    default:
      return "需要确认";
  }
}

function resolveApprovalRiskReason(code) {
  const tr = (typeof window !== "undefined" && typeof window.t === "function") ? window.t : (s) => s;
  switch (code) {
    case "destructive_delete": return tr("破坏性删除");
    case "force_git": return tr("Git 强推/硬重置");
    case "privilege_exec": return tr("提权执行");
    case "remote_pipe_exec": return tr("远程脚本执行");
    case "destructive_sql": return tr("高危 SQL 删除");
    case "system_ops": return tr("系统级操作");
    case "sensitive_path": return tr("敏感凭证路径");
    case "outside_workspace": return tr("工作区外路径");
    case "overwrite_file": return tr("覆盖写入");
    case "external_write": return tr("外部写入操作");
    case "git_push": return tr("推送远端");
    default: return code;
  }
}

function buildApprovalRiskSummary(preview) {
  if (!preview) return null;
  const tr = (typeof window !== "undefined" && typeof window.t === "function") ? window.t : (s) => s;
  const reasons = Array.isArray(preview.riskReasons) ? preview.riskReasons.map(resolveApprovalRiskReason) : [];
  if (preview.riskLevel === "high") {
    const prefix = tr("高危操作");
    return { level: "high", text: reasons.length > 0 ? `${prefix} · ${reasons.join(" · ")}` : prefix };
  }
  if (preview.riskLevel === "medium" && reasons.length > 0) {
    const prefix = tr("注意");
    return { level: "medium", text: `${prefix} · ${reasons.join(" · ")}` };
  }
  return null;
}

function buildApprovalDiffHtml(preview) {
  if (!preview || !preview.diffPreview) return "";
  const tr = (typeof window !== "undefined" && typeof window.t === "function") ? window.t : (s) => s;
  const lines = String(preview.diffPreview).split("\n");
  if (lines.length === 0) return "";
  const added = Number(preview.addedLines || 0);
  const removed = Number(preview.removedLines || 0);
  const isNew = Boolean(preview.isNewFile) && removed === 0;
  const truncated = Boolean(preview.diffTruncated);
  const toggleLabel = isInteractionDiffExpanded ? tr("收起改动") : tr("预览改动");
  const diffLinesHtml = isInteractionDiffExpanded ? `
    <div class="interaction-diff-box">
      ${lines.map(line => {
        const cls = line.startsWith("+ ") ? "is-add" : (line.startsWith("- ") ? "is-del" : (line === "@@" ? "is-hunk" : ""));
        return `<div class="interaction-diff-line ${cls}">${escapeHtml(line || " ")}</div>`;
      }).join("")}
      ${truncated ? `<div class="interaction-diff-truncated">${escapeHtml(tr("仅展示前 40 行改动"))}</div>` : ""}
    </div>
  ` : "";

  return `
    <div class="interaction-diff-wrap">
      <button type="button" id="btn-interaction-diff-toggle" class="interaction-diff-toggle">
        <span class="interaction-diff-toggle-main">
          <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline><line x1="9" y1="15" x2="15" y2="15"></line></svg>
          <span>${escapeHtml(toggleLabel)}</span>
          ${isNew ? `<span class="interaction-diff-new">${escapeHtml(tr("新建"))}</span>` : ""}
          ${added > 0 ? `<span class="interaction-diff-added">+${added}</span>` : ""}
          ${removed > 0 ? `<span class="interaction-diff-removed">-${removed}</span>` : ""}
        </span>
        <span class="interaction-diff-chevron">${isInteractionDiffExpanded ? "▴" : "▾"}</span>
      </button>
      ${diffLinesHtml}
    </div>
  `;
}

function renderInteractionCard(resetScroll = false) {
  const container = document.getElementById("interaction-card-container");
  if (!container || !currentPendingInteraction) return;

  const prevBody = container.querySelector(".interaction-card-body");
  const prevScrollTop = (!resetScroll && prevBody) ? prevBody.scrollTop : 0;

  const interaction = currentPendingInteraction;

  // 动态多智能体工作流安全审批卡片 (Antigravity 2.32+)
  if (interaction.type === "workflow_approval" || interaction.workflowApproval) {
    const wa = interaction.workflowApproval || {};
    const phases = wa.estimatedPhases || [];
    const script = wa.script || interaction.target || "";
    container.innerHTML = `
      <div class="interaction-card workflow-approval-box">
        <div class="interaction-card-header" style="display: flex; align-items: center; gap: 8px;">
          <div class="interaction-icon" style="color: #6366f1;">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v20M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"></path></svg>
          </div>
          <div class="interaction-title-group" style="flex: 1;">
            <div class="interaction-title" style="font-size: 14px; font-weight: bold; color: var(--text-primary); display: flex; align-items: center; gap: 6px;">
              <span>Workflow 安全审批</span>
              <span class="badge" style="font-size: 10px; background: rgba(99, 102, 241, 0.2); color: #818cf8;">run_workflow</span>
            </div>
          </div>
        </div>

        <div style="font-size: 13px; color: var(--text-secondary); line-height: 1.4;">
          ${escapeHtml(wa.description || interaction.description || "Agent 请求执行多智能体动态工作流编排脚本。")}
        </div>

        ${phases.length > 0 ? `
          <div style="display: flex; align-items: center; gap: 6px; flex-wrap: wrap;">
            <span style="font-size: 11px; color: var(--text-muted);">预估阶段:</span>
            ${phases.map(p => `<span class="badge" style="font-size: 11px; background: var(--bg-tertiary); color: var(--text-secondary);">${escapeHtml(p)}</span>`).join('')}
          </div>
        ` : ''}

        ${script ? `
          <details style="background: rgba(0,0,0,0.3); border-radius: 8px; padding: 6px 10px; font-size: 12px;">
            <summary style="cursor: pointer; color: #6366f1; font-weight: 500;">查看 Python 编排脚本 (${script.split('\n').length} 行)</summary>
            <pre style="margin-top: 8px; max-height: 160px; overflow-y: auto; font-family: monospace; font-size: 11px; color: #cbd5e1; white-space: pre-wrap;"><code>${escapeHtml(script)}</code></pre>
          </details>
        ` : ''}

        <div id="workflow-feedback-container" class="hidden" style="margin-top: 4px;">
          <input type="text" id="workflow-feedback-input" placeholder="输入改进指示并拒绝..." style="width: 100%; box-sizing: border-box; padding: 8px 10px; border-radius: 6px; border: 1px solid var(--border-color); background: var(--bg-tertiary); color: var(--text-primary); font-size: 12px;" />
        </div>

        <div class="workflow-approval-actions">
          <button type="button" class="workflow-approval-btn allow-once" data-action="once">允许运行本次</button>
          <button type="button" class="workflow-approval-btn allow-session" data-action="session">允许本会话运行</button>
          <button type="button" class="workflow-approval-btn deny" data-action="deny">拒绝</button>
          <button type="button" class="workflow-approval-btn deny-feedback" data-action="feedback">拒绝并指导</button>
        </div>
      </div>
    `;

    container.classList.remove("hidden");

    container.querySelectorAll(".workflow-approval-btn").forEach(btn => {
      btn.addEventListener("click", () => {
        const action = btn.dataset.action;
        if (action === "feedback") {
          const fbContainer = container.querySelector("#workflow-feedback-container");
          const fbInput = container.querySelector("#workflow-feedback-input");
          if (fbContainer.classList.contains("hidden")) {
            fbContainer.classList.remove("hidden");
            fbInput.focus();
            btn.textContent = "确认拒绝并发送";
            btn.classList.remove("deny-feedback");
            btn.classList.add("deny");
          } else {
            const text = fbInput.value.trim();
            handleInteractionSubmitDirect("deny_with_feedback", text);
          }
        } else {
          handleInteractionSubmitDirect(action, null);
        }
      });
    });
    return;
  }

  const isPermission = interaction.type === "permission" || interaction.type === "file_permission";
  const isDownload = interaction.type === "browser_download";
  const isMcp = interaction.type === "mcp";
  const isElicitation = interaction.type === "elicitation";
  const isApproval = interaction.type === "approval" || isDownload || isMcp;
  const hasMultiQuestions = interaction.questions && interaction.questions.length > 1;
  const isSingleMultiSelect = !hasMultiQuestions && Boolean(interaction.isMultiSelect || interaction.questions?.[0]?.isMultiSelect);
  const tr = (typeof window !== "undefined" && typeof window.t === "function") ? window.t : (s) => s;
  const multiSelectBadgeHtml = `<span class="interaction-multiselect-badge" style="display: inline-flex; align-items: center; padding: 1px 7px; border-radius: 999px; background: rgba(59,130,246,0.14); color: #3b82f6; font-size: 11px; font-weight: 600; line-height: 1.4; white-space: nowrap; flex-shrink: 0;">${escapeHtml(tr("多选"))}</span>`;
  const preview = interaction.approvalPreview || null;
  const isHighRisk = preview && preview.riskLevel === "high";
  const riskSummary = buildApprovalRiskSummary(preview);
  const diffHtml = buildApprovalDiffHtml(preview);

  const singleMultiCount = isSingleMultiSelect
    ? singleMultiSelections.length + (singleWriteInActive && singleWriteInText.trim().length > 0 ? 1 : 0)
    : 0;
  const canSubmit = hasMultiQuestions
    ? interaction.questions.every((q, idx) => {
        if (!q.isMultiSelect) return true;
        const selected = multiQuestionMultiSelections[idx] || [];
        const hasWriteIn = Boolean(multiQuestionWriteInActives[idx]) && Boolean((multiQuestionWriteIns[idx] || "").trim());
        return selected.length > 0 || hasWriteIn;
      })
    : (!isSingleMultiSelect || singleMultiCount > 0);
  const submitLabelText = isSubmittingInteraction
    ? tr("提交中...")
    : (isSingleMultiSelect && singleMultiCount > 0 ? `${tr("提交")} (${singleMultiCount})` : tr("提交"));

  let iconSvg = '';
  if (isHighRisk) {
    iconSvg = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="#ef4444" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"></path><line x1="12" y1="9" x2="12" y2="13"></line><line x1="12" y1="17" x2="12.01" y2="17"></line></svg>`;
  } else if (isDownload) {
    iconSvg = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="#f59e0b" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="15" x2="12" y2="3"></line></svg>`;
  } else if (isMcp) {
    iconSvg = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="#6366f1" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22v-5"></path><path d="M9 8V2"></path><path d="M15 8V2"></path><path d="M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z"></path></svg>`;
  } else if (isElicitation) {
    iconSvg = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="#06b6d4" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"></path><path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"></path></svg>`;
  } else if (isPermission) {
    iconSvg = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path></svg>`;
  } else {
    iconSvg = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"></circle><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3"></path><line x1="12" y1="17" x2="12.01" y2="17"></line></svg>`;
  }

  const singleTitle = interaction.title || interaction.description || "需要确认或授权";
  const isLongSingleQuestion = !hasMultiQuestions && (singleTitle.includes("\n") || singleTitle.length > 48);
  const headerTitleText = hasMultiQuestions
    ? `需要确认规格 (${interaction.questions.length} 个问题)`
    : (isLongSingleQuestion ? resolveCompactInteractionCategory(interaction) : singleTitle);

  let contentHtml = '';
  if (hasMultiQuestions) {
    contentHtml = `
      <div class="interaction-multi-questions-list" style="display: flex; flex-direction: column; gap: 12px;">
        ${interaction.questions.map((q, qIdx) => {
          const isQMulti = Boolean(q.isMultiSelect);
          const hasWriteIn = q.hasWriteIn && !(q.options || []).some(o => o.id === '__write_in__' || o.isDeny);
          const writeInLabel = resolveWriteInLabel(q.writeInLabel);
          const opts = hasWriteIn
            ? [...(q.options || []), { id: '__write_in__', text: writeInLabel }]
            : (q.options || []);
          const selectedId = multiQuestionSelections[qIdx] || q.defaultOptionId || opts[0]?.id || "1";
          const selectedSet = multiQuestionMultiSelections[qIdx] || [];
          const qWriteInActive = Boolean(multiQuestionWriteInActives[qIdx]);
          const isNumeric = (q.options || []).length > 0 && (q.options || []).every(o => !isNaN(parseInt(o.id, 10)));
          return `
            <div class="interaction-question-block" style="border: 1px solid var(--border-color, rgba(255,255,255,0.08)); border-radius: 8px; padding: 10px; background: rgba(0,0,0,0.15);">
              <div style="display: flex; align-items: flex-start; gap: 6px; margin-bottom: 8px;">
                <span style="background: #4f46e5; color: white; font-size: 10px; font-weight: bold; padding: 2px 5px; border-radius: 4px; font-family: monospace; flex-shrink: 0;">Q${qIdx + 1}</span>
                <span style="font-size: 13px; font-weight: 600; color: var(--text-primary); line-height: 1.4; white-space: pre-wrap; word-break: break-word; flex: 1; min-width: 0;">${escapeHtml(q.question)}</span>
                ${isQMulti ? multiSelectBadgeHtml : ''}
              </div>
              <div class="interaction-options-list" style="display: flex; flex-direction: column; gap: 5px;">
                ${opts.map((opt, optIdx) => {
                  const isWriteIn = isInteractionOptionWriteIn(opt, q.hasWriteIn, false);
                  const isSelected = isQMulti
                    ? (isWriteIn ? qWriteInActive : selectedSet.includes(opt.id))
                    : (opt.id === selectedId);
                  const label = opt.text || opt.label || "";
                  const badge = opt.id === '__write_in__' ? (isNumeric ? String(optIdx + 1) : '✎') : (opt.id || String(optIdx + 1));
                  const toggleCls = (isQMulti && isWriteIn && isSelected) ? 'js-toggle-writein-off' : '';
                  return `
                    <div class="interaction-option-item ${isSelected ? 'selected' : ''}" data-q-idx="${qIdx}" data-opt-id="${escapeHtml(opt.id)}" data-is-multi="${isQMulti ? '1' : '0'}" data-is-writein="${isWriteIn ? '1' : '0'}" style="display: flex; align-items: flex-start; gap: 8px; padding: 7px 9px; border-radius: 6px; cursor: pointer; background: ${isSelected ? 'rgba(59,130,246,0.12)' : 'var(--bg-tertiary, rgba(255,255,255,0.04))'}; border: 1px solid ${isSelected ? '#3b82f6' : 'transparent'};">
                      <span class="interaction-option-badge ${toggleCls}" style="margin-top: 1px; font-size: 11px; font-weight: bold; font-family: monospace; color: ${isSelected ? '#3b82f6' : 'var(--text-secondary)'}; flex-shrink: 0;">[${escapeHtml(badge)}]</span>
                      ${isWriteIn && isSelected ? `
                        <input type="text" class="interaction-multi-write-in-input" data-q-idx="${qIdx}" placeholder="${escapeHtml(resolveWriteInPlaceholder(q.writeInPlaceholder, false))}" value="${escapeHtml(multiQuestionWriteIns[qIdx] || '')}" style="flex: 1; font-size: 12.5px; border: none; background: transparent; color: var(--text-primary); outline: none; padding: 0;" />
                      ` : `
                        <span class="interaction-option-label" style="font-size: 12.5px; line-height: 1.4; color: ${isSelected ? 'var(--text-primary)' : 'var(--text-secondary)'}; white-space: normal; word-break: break-word; flex: 1;">${escapeHtml(isWriteIn && multiQuestionWriteIns[qIdx] ? multiQuestionWriteIns[qIdx] : label)}</span>
                      `}
                      ${buildOptionIndicatorHtml(isQMulti, isSelected, toggleCls)}
                    </div>
                  `;
                }).join('')}
              </div>
            </div>
          `;
        }).join('')}
      </div>
    `;
  } else {
    const hasWriteIn = interaction.hasWriteIn && !(interaction.options || []).some(o => o.id === '__write_in__' || o.isDeny);
    const writeInLabel = resolveWriteInLabel(interaction.writeInLabel);
    const displayOptions = hasWriteIn
      ? [...(interaction.options || []), { id: '__write_in__', text: writeInLabel }]
      : (interaction.options || []);
    const selectedOpt = displayOptions.find(o => o.id === selectedInteractionOptionId) || displayOptions[0];
    const isDenyOrWriteIn = selectedOpt?.isDeny || (isPermission && selectedInteractionOptionId === "5") || selectedInteractionOptionId === "__write_in__" || selectedOpt?.id === "no" || selectedOpt?.id?.toLowerCase().includes("deny");
    const isNumeric = (interaction.options || []).length > 0 && (interaction.options || []).every(o => !isNaN(parseInt(o.id, 10)));

    contentHtml = `
      <div class="interaction-options-list" style="display: flex; flex-direction: column; gap: 6px;">
        ${displayOptions.map((opt, idx) => {
          const isWriteIn = isInteractionOptionWriteIn(opt, interaction.hasWriteIn, isPermission);
          const isSelected = isSingleMultiSelect
            ? (isWriteIn ? singleWriteInActive : singleMultiSelections.includes(opt.id))
            : (opt.id === selectedInteractionOptionId);
          const label = opt.text || opt.label || "";
          const badge = opt.id === '__write_in__' ? (isNumeric ? String(idx + 1) : '✎') : (opt.id || String(idx + 1));
          const toggleCls = (isSingleMultiSelect && isWriteIn && isSelected) ? 'js-toggle-writein-off' : '';
          return `
            <div class="interaction-option-item ${isSelected ? 'selected' : ''}" data-opt-id="${escapeHtml(opt.id)}" data-is-multi="${isSingleMultiSelect ? '1' : '0'}" data-is-writein="${isWriteIn ? '1' : '0'}" style="display: flex; align-items: flex-start; gap: 8px; padding: 8px 10px; border-radius: 8px; cursor: pointer; background: ${isSelected ? 'rgba(59,130,246,0.12)' : 'var(--bg-tertiary, rgba(255,255,255,0.04))'}; border: 1px solid ${isSelected ? '#3b82f6' : 'transparent'};">
              <span class="interaction-option-badge ${toggleCls}" style="margin-top: 1px; font-size: 11px; font-weight: bold; font-family: monospace; color: ${isSelected ? '#3b82f6' : 'var(--text-secondary)'}; flex-shrink: 0;">[${escapeHtml(badge)}]</span>
              ${isWriteIn && isSelected ? `
                <input type="text" id="interaction-write-in-input" class="interaction-write-in-input" placeholder="${escapeHtml(resolveWriteInPlaceholder(interaction.writeInPlaceholder, isDenyOrWriteIn))}" value="${escapeHtml(singleWriteInText)}" style="flex: 1; font-size: 13px; border: none; background: transparent; color: var(--text-primary); outline: none; padding: 0;" />
              ` : `
                <span class="interaction-option-label" style="font-size: 13px; line-height: 1.45; color: ${isSelected ? 'var(--text-primary)' : 'var(--text-secondary)'}; white-space: normal; word-break: break-word; flex: 1;">${escapeHtml(isWriteIn && singleWriteInText ? singleWriteInText : label)}</span>
              `}
              ${buildOptionIndicatorHtml(isSingleMultiSelect, isSelected, toggleCls)}
            </div>
          `;
        }).join('')}
      </div>
    `;
  }

  const displayTarget = (preview && preview.displayPath && interaction.type !== "run_command")
    ? preview.displayPath
    : (interaction.target || "");
  const cwdText = (preview && preview.cwd) ? preview.cwd : "";
  const riskBannerHtml = riskSummary ? `
    <div class="interaction-risk-banner ${riskSummary.level === "high" ? "is-high" : "is-medium"}">
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" style="flex-shrink:0;"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"></path><line x1="12" y1="9" x2="12" y2="13"></line><line x1="12" y1="17" x2="12.01" y2="17"></line></svg>
      <span>${escapeHtml(riskSummary.text)}</span>
    </div>
  ` : "";
  const formatBoldTargetHtml = (raw) => {
    const s = String(raw || "");
    if (!s) return "";
    if (!s.includes("\n")) {
      const slash = s.lastIndexOf("/");
      if (slash >= 0 && slash < s.length - 1) {
        return `${escapeHtml(s.slice(0, slash + 1))}<strong style="color:var(--text-primary);font-weight:700;">${escapeHtml(s.slice(slash + 1))}</strong>`;
      }
    }
    return `<strong style="color:var(--text-primary);font-weight:600;">${escapeHtml(s)}</strong>`;
  };
  const targetBoxHtml = (displayTarget || cwdText) ? `
    <div class="interaction-target-box" style="padding: 6px 10px; border-radius: 6px; background: rgba(0,0,0,0.2); font-family: monospace; font-size: 11.5px; color: ${isHighRisk ? 'var(--text-primary)' : 'var(--text-secondary)'}; word-break: break-all; white-space: pre-wrap;">
      ${displayTarget ? `<div>${formatBoldTargetHtml(displayTarget)}</div>` : ""}
      ${cwdText ? `<div class="interaction-target-cwd">📁 ${escapeHtml(cwdText)}</div>` : ""}
    </div>
  ` : "";

  const cardMaxHeight = isInteractionCardExpanded ? 'min(76dvh, 660px)' : 'min(54dvh, 420px)';
  const cardBorderColor = isHighRisk ? 'rgba(239,68,68,0.48)' : 'rgba(59,130,246,0.35)';
  container.innerHTML = `
    <div class="interaction-card" style="display: flex; flex-direction: column; max-height: ${cardMaxHeight}; padding: 14px; border-radius: 12px; border: 1px solid ${cardBorderColor}; background: var(--bg-secondary, #1a1d24); box-shadow: 0 4px 16px rgba(0,0,0,0.25);">
      <div class="interaction-card-header" style="display: flex; align-items: ${isLongSingleQuestion || hasMultiQuestions ? 'center' : 'flex-start'}; gap: 8px; flex-shrink: 0; padding-bottom: ${isLongSingleQuestion ? '8px' : '6px'}; ${isLongSingleQuestion ? 'border-bottom: 1px solid var(--border-color, rgba(255,255,255,0.08));' : ''}">
        <div class="interaction-icon" style="color: ${isHighRisk ? '#ef4444' : (hasMultiQuestions ? '#4f46e5' : '#3b82f6')}; flex-shrink: 0; margin-top: ${isLongSingleQuestion || hasMultiQuestions ? '0' : '2px'};">${iconSvg}</div>
        <div class="interaction-title-group" style="flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: 4px 6px;">
          <div class="interaction-title" style="font-size: 14px; font-weight: bold; color: var(--text-primary); line-height: 1.35; ${isLongSingleQuestion || hasMultiQuestions ? 'white-space: nowrap; overflow: hidden; text-overflow: ellipsis;' : 'display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; word-break: break-word;'}">
            ${escapeHtml(headerTitleText)}
          </div>
          ${isSingleMultiSelect ? multiSelectBadgeHtml : ''}
        </div>
        <button type="button" id="btn-interaction-expand" class="btn-interaction-expand" style="display: ${isInteractionCardExpanded ? 'inline-flex' : 'none'}; align-items: center; gap: 3px; padding: 3px 9px; border-radius: 999px; border: none; background: var(--bg-tertiary, rgba(255,255,255,0.08)); color: var(--text-secondary); font-size: 11.5px; cursor: pointer; flex-shrink: 0;">
          <span>${isInteractionCardExpanded ? '收起' : '展开'}</span>
          <span>${isInteractionCardExpanded ? '▾' : '▴'}</span>
        </button>
      </div>

      <div class="interaction-card-body" style="flex: 1 1 auto; min-height: 0; overflow-y: auto; -webkit-overflow-scrolling: touch; overscroll-behavior-y: contain; display: flex; flex-direction: column; gap: 10px; padding: 6px 2px 4px 0;">
        ${isLongSingleQuestion ? `
          <div class="interaction-long-question" style="font-size: 13.5px; font-weight: 500; line-height: 1.5; color: var(--text-primary); white-space: pre-wrap; word-break: break-word;">${escapeHtml(singleTitle)}</div>
        ` : ''}

        ${riskBannerHtml}

        ${targetBoxHtml}

        ${diffHtml}

        ${contentHtml}
      </div>

      <div class="interaction-card-actions" style="display: flex; align-items: center; gap: 8px; margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--border-color, rgba(255,255,255,0.08)); flex-shrink: 0;">
        ${window.WorkbenchPrefs?.isFloatingComposerEnabled?.() ? `<button type="button" id="btn-interaction-ignore" class="btn-interaction-skip" ${isSubmittingInteraction ? 'disabled' : ''} style="padding: 8px 12px; border-radius: 8px; border: 1px solid var(--border-color); background: transparent; color: var(--text-secondary); cursor: pointer; font-size: 12.5px;">${escapeHtml(tr("忽略"))}</button>` : ''}
        <button type="button" id="btn-interaction-skip" class="btn-interaction-skip" ${isSubmittingInteraction ? 'disabled' : ''} style="flex: 1; text-align: center; padding: 8px 14px; border-radius: 8px; border: 1px solid var(--border-color); background: transparent; color: var(--text-secondary); cursor: pointer;">跳过</button>
        <button type="button" id="btn-interaction-submit" class="btn-interaction-submit" ${(isSubmittingInteraction || !canSubmit) ? 'disabled' : ''} style="flex: 1; text-align: center; padding: 8px 16px; border-radius: 8px; border: none; background: #2563eb; color: white; font-weight: 600; cursor: ${(isSubmittingInteraction || !canSubmit) ? 'not-allowed' : 'pointer'}; opacity: ${(isSubmittingInteraction || !canSubmit) ? '0.45' : '1'};">
          <span>${escapeHtml(submitLabelText)}</span>
        </button>
      </div>
    </div>
  `;

  container.classList.remove("hidden");

  const bodyEl = container.querySelector(".interaction-card-body");
  const expandBtn = container.querySelector("#btn-interaction-expand");
  if (bodyEl) {
    if (prevScrollTop > 0) {
      bodyEl.scrollTop = prevScrollTop;
    }
    if (expandBtn && (isInteractionCardExpanded || bodyEl.scrollHeight > bodyEl.clientHeight + 4)) {
      expandBtn.style.display = "inline-flex";
    }
  }
  if (expandBtn) {
    expandBtn.addEventListener("click", () => {
      isInteractionCardExpanded = !isInteractionCardExpanded;
      renderInteractionCard(false);
    });
  }
  const ignoreInterBtn = container.querySelector("#btn-interaction-ignore");
  if (ignoreInterBtn) {
    ignoreInterBtn.addEventListener("click", () => {
      if (!activeCascadeId) return;
      const totalSteps = (activeWs && activeWs.__totalSteps) || (currentTrajectories?.[activeCascadeId]?.stepCount) || 0;
      if (typeof window.dismissConversationAttention === "function") {
        window.dismissConversationAttention(activeCascadeId, "interaction", totalSteps, false);
      }
      updatePendingInteraction(null, false);
    });
  }
  const diffToggleBtn = container.querySelector("#btn-interaction-diff-toggle");
  if (diffToggleBtn) {
    diffToggleBtn.addEventListener("click", () => {
      isInteractionDiffExpanded = !isInteractionDiffExpanded;
      renderInteractionCard(false);
    });
  }

  // Multi-question option click handlers
  container.querySelectorAll(".interaction-option-item[data-q-idx]").forEach(item => {
    item.addEventListener("click", (e) => {
      if (e.target && e.target.classList.contains("interaction-multi-write-in-input")) {
        return;
      }
      const qIdx = parseInt(item.dataset.qIdx, 10);
      const optId = item.dataset.optId;
      const isQMulti = item.dataset.isMulti === "1";
      const isWriteIn = item.dataset.isWritein === "1";
      if (!optId) return;

      if (isQMulti) {
        if (isWriteIn) {
          if (multiQuestionWriteInActives[qIdx]) {
            if (e.target && e.target.closest(".js-toggle-writein-off")) {
              multiQuestionWriteInActives[qIdx] = false;
              renderInteractionCard();
            } else {
              const input = container.querySelector(`.interaction-multi-write-in-input[data-q-idx="${qIdx}"]`);
              if (input) input.focus();
            }
            return;
          }
          multiQuestionWriteInActives[qIdx] = true;
          renderInteractionCard();
          setTimeout(() => {
            const input = container.querySelector(`.interaction-multi-write-in-input[data-q-idx="${qIdx}"]`);
            if (input) {
              input.focus();
              input.selectionStart = input.selectionEnd = input.value.length;
            }
          }, 30);
        } else {
          const cur = multiQuestionMultiSelections[qIdx] || [];
          multiQuestionMultiSelections[qIdx] = cur.includes(optId)
            ? cur.filter(id => id !== optId)
            : [...cur, optId];
          renderInteractionCard();
        }
        return;
      }

      multiQuestionSelections[qIdx] = optId;
      renderInteractionCard();
      if (isWriteIn) {
        setTimeout(() => {
          const input = container.querySelector(`.interaction-multi-write-in-input[data-q-idx="${qIdx}"]`);
          if (input) {
            input.focus();
            input.selectionStart = input.selectionEnd = input.value.length;
          }
        }, 30);
      }
    });
  });

  // Multi-question write-in inputs
  container.querySelectorAll(".interaction-multi-write-in-input").forEach(input => {
    input.addEventListener("input", (e) => {
      const qIdx = parseInt(input.dataset.qIdx, 10);
      multiQuestionWriteIns[qIdx] = e.target.value;
      const submitBtnEl = container.querySelector("#btn-interaction-submit");
      if (submitBtnEl && currentPendingInteraction?.questions) {
        const ready = currentPendingInteraction.questions.every((q, idx) => {
          if (!q.isMultiSelect) return true;
          const sel = multiQuestionMultiSelections[idx] || [];
          const hasW = Boolean(multiQuestionWriteInActives[idx]) && Boolean((multiQuestionWriteIns[idx] || "").trim());
          return sel.length > 0 || hasW;
        });
        submitBtnEl.disabled = isSubmittingInteraction || !ready;
        submitBtnEl.style.opacity = submitBtnEl.disabled ? "0.45" : "1";
        submitBtnEl.style.cursor = submitBtnEl.disabled ? "not-allowed" : "pointer";
      }
    });
  });

  // Single-question option click handlers
  container.querySelectorAll(".interaction-option-item:not([data-q-idx])").forEach(item => {
    item.addEventListener("click", (e) => {
      if (e.target && e.target.id === "interaction-write-in-input") {
        return;
      }
      const optId = item.dataset.optId;
      const isMulti = item.dataset.isMulti === "1";
      const isWriteIn = item.dataset.isWritein === "1";
      if (!optId) return;

      if (isMulti) {
        if (isWriteIn) {
          if (singleWriteInActive) {
            if (e.target && e.target.closest(".js-toggle-writein-off")) {
              singleWriteInActive = false;
              renderInteractionCard();
            } else {
              const input = container.querySelector("#interaction-write-in-input");
              if (input) input.focus();
            }
            return;
          }
          singleWriteInActive = true;
          renderInteractionCard();
          setTimeout(() => {
            const input = container.querySelector("#interaction-write-in-input");
            if (input) {
              input.focus();
              input.selectionStart = input.selectionEnd = input.value.length;
            }
          }, 30);
        } else {
          singleMultiSelections = singleMultiSelections.includes(optId)
            ? singleMultiSelections.filter(id => id !== optId)
            : [...singleMultiSelections, optId];
          renderInteractionCard();
        }
        return;
      }

      selectedInteractionOptionId = optId;
      renderInteractionCard();
      if (isWriteIn) {
        setTimeout(() => {
          const input = container.querySelector("#interaction-write-in-input");
          if (input) {
            input.focus();
            input.selectionStart = input.selectionEnd = input.value.length;
          }
        }, 30);
      }
    });
  });

  const writeInInput = container.querySelector("#interaction-write-in-input");
  if (writeInInput) {
    writeInInput.addEventListener("input", (e) => {
      singleWriteInText = e.target.value;
      if (isSingleMultiSelect) {
        const submitBtnEl = container.querySelector("#btn-interaction-submit");
        if (submitBtnEl) {
          const cnt = singleMultiSelections.length + (singleWriteInActive && singleWriteInText.trim().length > 0 ? 1 : 0);
          submitBtnEl.disabled = isSubmittingInteraction || cnt === 0;
          submitBtnEl.style.opacity = submitBtnEl.disabled ? "0.45" : "1";
          submitBtnEl.style.cursor = submitBtnEl.disabled ? "not-allowed" : "pointer";
          const span = submitBtnEl.querySelector("span");
          if (span && !isSubmittingInteraction) {
            span.textContent = cnt > 0 ? `${tr("提交")} (${cnt})` : tr("提交");
          }
        }
      }
    });
    writeInInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        handleInteractionSubmit(false);
      }
    });
  }

  const skipBtn = container.querySelector("#btn-interaction-skip");
  if (skipBtn) {
    skipBtn.addEventListener("click", () => handleInteractionSubmit(true));
  }

  const submitBtn = container.querySelector("#btn-interaction-submit");
  if (submitBtn) {
    submitBtn.addEventListener("click", () => handleInteractionSubmit(false));
  }
}

async function handleInteractionSubmit(isSkip) {
  if (isSubmittingInteraction || !currentPendingInteraction || !activeCascadeId) return;

  const interaction = currentPendingInteraction;
  const hasMultiQuestions = interaction.questions && interaction.questions.length > 1;
  const isSingleMultiSelect = !hasMultiQuestions && Boolean(interaction.isMultiSelect || interaction.questions?.[0]?.isMultiSelect);

  if (!isSkip) {
    if (hasMultiQuestions) {
      const ready = interaction.questions.every((q, idx) => {
        if (!q.isMultiSelect) return true;
        const sel = multiQuestionMultiSelections[idx] || [];
        const hasW = Boolean(multiQuestionWriteInActives[idx]) && Boolean((multiQuestionWriteIns[idx] || "").trim());
        return sel.length > 0 || hasW;
      });
      if (!ready) return;
    } else if (isSingleMultiSelect) {
      const cnt = singleMultiSelections.length + (singleWriteInActive && singleWriteInText.trim().length > 0 ? 1 : 0);
      if (cnt === 0) return;
    }
  }

  isSubmittingInteraction = true;
  renderInteractionCard();

  try {
    let questionResponses = null;
    let selectedOptionId = isSkip ? "" : (selectedInteractionOptionId || "");
    let writeInText = "";

    if (hasMultiQuestions) {
      questionResponses = interaction.questions.map((q, idx) => {
        if (isSkip) {
          return { questionIndex: idx, selectedOptionIds: [], writeInResponse: "", skipped: true };
        }
        if (q.isMultiSelect) {
          const sel = multiQuestionMultiSelections[idx] || [];
          const orderedIds = (q.options || []).map(o => o.id).filter(id => sel.includes(id));
          const writeIn = multiQuestionWriteInActives[idx] ? (multiQuestionWriteIns[idx] || "").trim() : "";
          return {
            questionIndex: idx,
            selectedOptionIds: orderedIds,
            writeInResponse: writeIn,
            skipped: false
          };
        }
        const optId = multiQuestionSelections[idx] || q.defaultOptionId || q.options?.[0]?.id || "1";
        const isW = optId === "__write_in__" || Boolean((q.options || []).find(o => o.id === optId)?.isDeny);
        const writeIn = isW ? (multiQuestionWriteIns[idx] || "").trim() : "";
        return {
          questionIndex: idx,
          selectedOptionIds: isW ? [] : [optId],
          writeInResponse: writeIn,
          skipped: false
        };
      });
      selectedOptionId = questionResponses[0]?.selectedOptionIds?.[0] || "";
    } else if (isSingleMultiSelect) {
      if (isSkip) {
        questionResponses = [{ questionIndex: 0, selectedOptionIds: [], writeInResponse: "", skipped: true }];
        selectedOptionId = "";
        writeInText = "";
      } else {
        const orderedIds = (interaction.options || []).map(o => o.id).filter(id => singleMultiSelections.includes(id));
        const trimmedWriteIn = singleWriteInActive ? singleWriteInText.trim() : "";
        questionResponses = [{
          questionIndex: 0,
          selectedOptionIds: orderedIds,
          writeInResponse: trimmedWriteIn,
          skipped: false
        }];
        selectedOptionId = orderedIds[0] || (trimmedWriteIn ? "__write_in__" : "");
        writeInText = trimmedWriteIn;
      }
    } else {
      const writeInInput = document.getElementById("interaction-write-in-input");
      writeInText = writeInInput ? writeInInput.value.trim() : "";
    }

    const selectedOpt = interaction.options?.find(o => o.id === selectedOptionId);
    const isPermissionInteraction = interaction.type === "permission" || interaction.type === "file_permission";
    const isDeny = Boolean(selectedOpt?.isDeny) || (isPermissionInteraction && (selectedOptionId === "5" || selectedOptionId === "__write_in__"));

    const payload = {
      cascadeId: activeCascadeId,
      trajectoryId: interaction.trajectoryId || "",
      stepIndex: interaction.stepIndex,
      substepIndex: interaction.substepIndex || 0,
      type: interaction.type,
      optionId: selectedOptionId,
      scope: selectedOpt?.scope || 1,
      allow: isSkip ? false : !isDeny,
      writeInResponse: isSkip ? "" : writeInText,
      target: interaction.target || "",
      skipped: isSkip,
      questionResponses: questionResponses
    };

    const res = await fetch("/gateway/cascade/interaction", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Mgy-Interaction-Source": isSkip ? "web_card_skip" : "web_card_submit"
      },
      body: JSON.stringify(payload)
    });

    const data = await res.json();
    if (!res.ok || data.status === "error") {
      throw new Error(data.error || "提交交互选择失败");
    }

    // Success: clear pending interaction
    singleMultiSelections = [];
    singleWriteInActive = false;
    multiQuestionSelections = {};
    multiQuestionMultiSelections = {};
    multiQuestionWriteInActives = {};
    multiQuestionWriteIns = {};
    singleWriteInText = "";
    updatePendingInteraction(null, false);
    if (activeCascadeId && currentTrajectories[activeCascadeId]) {
      currentTrajectories[activeCascadeId].needsInput = false;
    }

    // Prompt stream/chat refresh
    if (activeCascadeId) {
      loadChat(activeCascadeId, true);
    }
  } catch (err) {
    if (window.ErrorDiagnostics?.showChatErrorBanner) {
      window.ErrorDiagnostics.showChatErrorBanner(err, { action: "submitInteraction" });
    } else if (window.MgyDialog?.alert) {
      window.MgyDialog.alert(typeof t === "function" ? t("提交失败: " + err.message) : "提交失败: " + err.message);
    } else {
      alert(typeof t === "function" ? t("提交失败: " + err.message) : "提交失败: " + err.message);
    }
  } finally {
    isSubmittingInteraction = false;
    if (currentPendingInteraction) {
      renderInteractionCard();
    }
  }
}

async function handleInteractionSubmitDirect(optionId, writeInText) {
  if (isSubmittingInteraction || !currentPendingInteraction || !activeCascadeId) return;
  isSubmittingInteraction = true;
  const interaction = currentPendingInteraction;
  const selectedOpt = interaction.options?.find(o => o.id === optionId);
  const isDeny = optionId === "deny" || optionId === "deny_with_feedback";
  const payload = {
    cascadeId: activeCascadeId,
    trajectoryId: interaction.trajectoryId || "",
    stepIndex: interaction.stepIndex,
    substepIndex: interaction.substepIndex || 0,
    type: interaction.type,
    optionId: optionId,
    scope: selectedOpt?.scope || 1,
    allow: !isDeny,
    writeInResponse: writeInText || "",
    target: interaction.target || "",
    skipped: false,
    questionResponses: null
  };
  try {
    const res = await fetch("/gateway/cascade/interaction", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Mgy-Interaction-Source": "web_card_direct"
      },
      body: JSON.stringify(payload)
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || "提交审批选择失败");
    }
    updatePendingInteraction(null, false);
    if (activeCascadeId && currentTrajectories[activeCascadeId]) {
      currentTrajectories[activeCascadeId].needsInput = false;
    }
    if (activeCascadeId) {
      loadChat(activeCascadeId, true);
    }
  } catch (err) {
    if (window.ErrorDiagnostics?.showChatErrorBanner) {
      window.ErrorDiagnostics.showChatErrorBanner(err, { action: "submitApproval" });
    } else if (window.MgyDialog?.alert) {
      window.MgyDialog.alert(typeof t === "function" ? t("审批提交失败: " + err.message) : "审批提交失败: " + err.message);
    } else {
      alert(typeof t === "function" ? t("审批提交失败: " + err.message) : "审批提交失败: " + err.message);
    }
  } finally {
    isSubmittingInteraction = false;
    if (currentPendingInteraction) {
      renderInteractionCard();
    }
  }
}

let pjsDimTimer = null;
let pjsHideTimer = null;
let pjsLastScrollTop = 0;
let pjsLastScrollHeight = 0;

function wakePromptJumpStepper() {
  const stepperEl = document.getElementById("prompt-jump-stepper");
  if (!stepperEl) return;
  const chatInput = document.getElementById("chat-input");
  const isInputFocused = Boolean(chatInput && document.activeElement === chatInput);
  stepperEl.classList.remove("hidden");
  stepperEl.classList.remove("dimmed");

  if (pjsDimTimer) clearTimeout(pjsDimTimer);
  if (pjsHideTimer) clearTimeout(pjsHideTimer);

  // 停止滑动 3s 后，柔和渐隐（输入态保持轻量回底可见）
  pjsDimTimer = setTimeout(() => {
    stepperEl.classList.add("dimmed");
  }, 3000);

  if (!isInputFocused) {
    // 停止滑动 10s 后，完全隐藏
    pjsHideTimer = setTimeout(() => {
      stepperEl.classList.add("hidden");
    }, 10000);
  }
}

function dimPromptJumpStepperOnScrollDown() {
  const stepperEl = document.getElementById("prompt-jump-stepper");
  if (!stepperEl) return;
  const chatInput = document.getElementById("chat-input");
  const isInputFocused = Boolean(chatInput && document.activeElement === chatInput);
  stepperEl.classList.add("dimmed");

  if (pjsDimTimer) clearTimeout(pjsDimTimer);
  if (pjsHideTimer) clearTimeout(pjsHideTimer);

  if (!isInputFocused) {
    pjsHideTimer = setTimeout(() => {
      stepperEl.classList.add("hidden");
    }, 10000);
  }
}

function hidePromptJumpStepperImmediately() {
  const stepperEl = document.getElementById("prompt-jump-stepper");
  if (!stepperEl) return;
  if (pjsDimTimer) clearTimeout(pjsDimTimer);
  if (pjsHideTimer) clearTimeout(pjsHideTimer);
  stepperEl.classList.add("hidden");
}

function markProgrammaticStreamScroll(durationMs = 280) {
  isProgrammaticScroll = true;
  if (programmaticScrollTimer) clearTimeout(programmaticScrollTimer);
  programmaticScrollTimer = setTimeout(() => {
    isProgrammaticScroll = false;
    programmaticScrollTimer = null;
  }, durationMs);
}

function interruptAutoFollow(streamEl) {
  const wasFollowing = autoFollowStream;
  autoFollowStream = false;
  if (chatEntryScrollContext) chatEntryScrollContext.hasUserManuallyScrolled = true;
  if (wasFollowing && streamEl) {
    const dist = streamEl.scrollHeight - streamEl.scrollTop - streamEl.clientHeight;
    if (dist > 24) {
      updatePromptJumpStepper();
      wakePromptJumpStepper();
    }
  }
}

function initPromptJumpStepper() {
  const stepperEl = document.getElementById("prompt-jump-stepper");
  if (!stepperEl || stepperEl.dataset.inited) return;
  stepperEl.dataset.inited = "true";

  const btnTop = document.getElementById("pjs-btn-top");
  const btnUp = document.getElementById("pjs-btn-up");
  const btnDown = document.getElementById("pjs-btn-down");
  const btnBottom = document.getElementById("pjs-btn-bottom");
  const streamEl = document.getElementById("messages-stream");

  const scrollSmoothToTop = () => {
    autoFollowStream = false;
    if (chatEntryScrollContext) chatEntryScrollContext.hasUserManuallyScrolled = true;
    wakePromptJumpStepper();
    markProgrammaticStreamScroll(450);
    streamEl.scrollTo({ top: 0, behavior: "smooth" });
    setTimeout(() => {
      updatePromptJumpStepperStateOnly();
      if (activeCascadeId) scheduleLiveChatBookmarkCapture(activeCascadeId);
    }, 480);
  };

  if (btnTop) {
    btnTop.addEventListener("mousedown", (e) => e.preventDefault());
    btnTop.addEventListener("click", () => {
      scrollSmoothToTop();
    });
  }

  const scrollSmoothToBottom = () => {
    autoFollowStream = true;
    userIsNearBottom = true;
    if (chatEntryScrollContext) chatEntryScrollContext.hasUserManuallyScrolled = true;
    markChatScrollBookmarkAtBottom(activeCascadeId);
    markProgrammaticStreamScroll(450);
    streamEl.scrollTo({ top: streamEl.scrollHeight, behavior: "smooth" });
    hidePromptJumpStepperImmediately();
    setTimeout(() => updatePromptJumpStepper(), 380);
  };

  if (btnUp) {
    btnUp.addEventListener("click", () => {
      autoFollowStream = false;
      if (chatEntryScrollContext) chatEntryScrollContext.hasUserManuallyScrolled = true;
      wakePromptJumpStepper();
      const userRows = Array.from(streamEl.querySelectorAll(".message-row.user"));
      if (userRows.length < 2) return;
      const currentIdx = getVisibleTurnIndex(userRows, streamEl);
      const targetIdx = Math.max(0, currentIdx - 1);
      markProgrammaticStreamScroll(450);
      userRows[targetIdx]?.scrollIntoView({ behavior: "smooth", block: "start" });
      setTimeout(() => {
        updatePromptJumpStepperStateOnly();
        if (activeCascadeId) scheduleLiveChatBookmarkCapture(activeCascadeId);
      }, 480);
    });
  }

  if (btnDown) {
    btnDown.addEventListener("click", () => {
      wakePromptJumpStepper();
      const userRows = Array.from(streamEl.querySelectorAll(".message-row.user"));
      if (userRows.length < 2) {
        scrollSmoothToBottom();
        return;
      }
      const currentIdx = getVisibleTurnIndex(userRows, streamEl);
      if (currentIdx < userRows.length - 1) {
        autoFollowStream = false;
        if (chatEntryScrollContext) chatEntryScrollContext.hasUserManuallyScrolled = true;
        const targetIdx = currentIdx + 1;
        markProgrammaticStreamScroll(450);
        userRows[targetIdx]?.scrollIntoView({ behavior: "smooth", block: "start" });
        setTimeout(() => {
          updatePromptJumpStepperStateOnly();
          if (activeCascadeId) scheduleLiveChatBookmarkCapture(activeCascadeId);
        }, 480);
      } else {
        scrollSmoothToBottom();
      }
    });
  }

  if (btnBottom) {
    // Prevent stealing focus from chat-input while typing so the virtual keyboard stays open
    btnBottom.addEventListener("mousedown", (e) => e.preventDefault());
    btnBottom.addEventListener("click", () => {
      scrollSmoothToBottom();
    });
  }
}

function getCachedStreamUserRows(streamEl) {
  if (!streamEl) return [];
  const epoch = streamEl.__mgyRenderEpoch || 0;
  const count = streamEl.childElementCount;
  if (
    streamEl.__mgyUserRowsCache &&
    streamEl.__mgyUserRowsCacheEpoch === epoch &&
    streamEl.__mgyUserRowsChildCount === count
  ) {
    return streamEl.__mgyUserRowsCache;
  }
  const rows = Array.from(streamEl.querySelectorAll(".message-row.user"));
  streamEl.__mgyUserRowsCache = rows;
  streamEl.__mgyUserRowsCacheEpoch = epoch;
  streamEl.__mgyUserRowsChildCount = count;
  return rows;
}

function invalidateStreamUserRowsCache(streamEl) {
  if (!streamEl) return;
  streamEl.__mgyRenderEpoch = (streamEl.__mgyRenderEpoch || 0) + 1;
  streamEl.__mgyUserRowsCache = null;
}

function getVisibleTurnIndex(userRows, streamEl, preReadScrollTop, preReadStreamOffsetTop) {
  if (!userRows || userRows.length === 0) return 0;
  if (userRows.length === 1) return 0;
  const scrollTop = preReadScrollTop !== undefined ? preReadScrollTop : streamEl.scrollTop;
  const streamOffsetTop = preReadStreamOffsetTop !== undefined ? preReadStreamOffsetTop : streamEl.offsetTop;
  const threshold = scrollTop + 60;
  let lo = 0;
  let hi = userRows.length - 1;
  let bestIdx = 0;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const rowTop = userRows[mid].offsetTop - streamOffsetTop;
    if (rowTop <= threshold) {
      bestIdx = mid;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  return bestIdx;
}

function applyPromptJumpStepperButtons(currentIdx, totalTurns, compactBottomOnly = false, scrollTop = 0) {
  const isSingleTurn = totalTurns < 2;
  const isAtTop = currentIdx <= 0;
  const isAtLastTurn = isSingleTurn || currentIdx >= totalTurns - 1;
  const showBackToTop = !compactBottomOnly && scrollTop > 480;

  const stepperEl = document.getElementById("prompt-jump-stepper");
  const sig = `${isSingleTurn ? 1 : 0}|${isAtTop ? 1 : 0}|${isAtLastTurn ? 1 : 0}|${compactBottomOnly ? 1 : 0}|${showBackToTop ? 1 : 0}`;
  if (stepperEl && stepperEl.dataset.pjsSig === sig) {
    return;
  }
  if (stepperEl) {
    stepperEl.dataset.pjsSig = sig;
    stepperEl.classList.toggle("is-compact-bottom", Boolean(compactBottomOnly));
  }

  const btnTop = document.getElementById("pjs-btn-top");
  const btnUp = document.getElementById("pjs-btn-up");
  const btnDown = document.getElementById("pjs-btn-down");
  const btnBottom = document.getElementById("pjs-btn-bottom");

  if (btnTop) {
    btnTop.classList.toggle("hidden", !showBackToTop);
  }

  if (btnUp) {
    btnUp.classList.toggle("hidden", compactBottomOnly || isSingleTurn);
    btnUp.disabled = isAtTop;
    btnUp.classList.toggle("disabled", isAtTop);
  }

  if (btnDown) {
    btnDown.classList.toggle("hidden", compactBottomOnly || isAtLastTurn);
  }

  if (btnBottom) {
    btnBottom.classList.remove("hidden");
  }
}

function updatePromptJumpStepperStateOnly() {
  const stepperEl = document.getElementById("prompt-jump-stepper");
  const streamEl = document.getElementById("messages-stream");
  const chatInput = document.getElementById("chat-input");
  if (!stepperEl || !streamEl) return;

  const isInputFocused = Boolean(chatInput && document.activeElement === chatInput);
  const userRows = getCachedStreamUserRows(streamEl);
  const totalTurns = userRows.length;
  const currentIdx = totalTurns >= 2 ? getVisibleTurnIndex(userRows, streamEl) : 0;
  applyPromptJumpStepperButtons(currentIdx, totalTurns, isInputFocused, streamEl.scrollTop);
  if (totalTurns >= 2) {
    window.MgyTurnOutline?.syncFromVisibleUserRow?.(userRows[currentIdx], currentIdx);
  }
}

function updatePromptJumpStepper() {
  const stepperEl = document.getElementById("prompt-jump-stepper");
  const streamEl = document.getElementById("messages-stream");
  const chatInput = document.getElementById("chat-input");
  if (!stepperEl || !streamEl) return;

  initPromptJumpStepper();

  // Read all layout metrics before mutating DOM classes
  const userRows = getCachedStreamUserRows(streamEl);
  const totalTurns = userRows.length;
  const hasAnyMessages = totalTurns > 0 || (streamEl.childElementCount > 0 && streamEl.querySelector(".message-row") !== null);
  const isInputFocused = Boolean(chatInput && document.activeElement === chatInput);
  const scrollTop = streamEl.scrollTop;
  const dist = streamEl.scrollHeight - scrollTop - streamEl.clientHeight;
  const isAtBottom = dist <= 24;

  if (!hasAnyMessages || isAtBottom) {
    hidePromptJumpStepperImmediately();
    if (isAtBottom && totalTurns >= 2) {
      window.MgyTurnOutline?.syncFromVisibleUserRow?.(userRows[totalTurns - 1], totalTurns - 1);
    }
    return;
  }

  const currentIdx = totalTurns >= 2 ? getVisibleTurnIndex(userRows, streamEl, scrollTop, streamEl.offsetTop) : 0;
  applyPromptJumpStepperButtons(currentIdx, totalTurns, isInputFocused, scrollTop);
  if (totalTurns >= 2) {
    window.MgyTurnOutline?.syncFromVisibleUserRow?.(userRows[currentIdx], currentIdx);
  }
  if (isInputFocused) {
    wakePromptJumpStepper();
  }
}

function initScrollListener() {
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl || streamEl.dataset.hasScrollListener) return;
  streamEl.dataset.hasScrollListener = "true";
  streamEl.dataset.turnOutlineDrivenByChat = "1";

  initPromptJumpStepper();

  const updateNearBottomAfterTouch = () => {
    const dist = streamEl.scrollHeight - streamEl.scrollTop - streamEl.clientHeight;
    const isAtBottom = dist <= 24;
    userIsNearBottom = isAtBottom;
    const ctx = chatEntryScrollContext && chatEntryScrollContext.cascadeId === activeCascadeId
      ? chatEntryScrollContext
      : null;
    if (isAtBottom) {
      if (ctx?.hasUserManuallyScrolled) {
        autoFollowStream = true;
        pendingScrollEndBookmarkCascadeId = null;
        markChatScrollBookmarkAtBottom(activeCascadeId);
      }
      hidePromptJumpStepperImmediately();
    } else if (hasInitiallyAligned && activeCascadeId && ctx?.hasUserManuallyScrolled) {
      autoFollowStream = false;
      scheduleLiveChatBookmarkCapture(activeCascadeId);
    }
  };

  // Defer expensive bookmark getBoundingClientRect() scans until scrolling actually rests
  // via native `scrollend` (with debounced CustomEvent fallback for Safari < 26.2).
  const onStreamScrollEnd = () => {
    if (isUserTouching || isProgrammaticScroll) return;
    const cid = pendingScrollEndBookmarkCascadeId;
    pendingScrollEndBookmarkCascadeId = null;
    if (cid && cid === activeCascadeId && hasInitiallyAligned) {
      saveCurrentChatScrollBookmark(cid);
    }
  };
  streamEl.addEventListener("scrollend", onStreamScrollEnd, { passive: true });
  const supportsNativeScrollEnd = typeof window !== "undefined" && "onscrollend" in window;
  let scrollEndFallbackTimer = null;

  let scrollRafPending = false;
  streamEl.addEventListener("scroll", () => {
    if (chatBookmarkSaveDebounceTimer) {
      clearTimeout(chatBookmarkSaveDebounceTimer);
      chatBookmarkSaveDebounceTimer = null;
    }
    if (!supportsNativeScrollEnd) {
      if (scrollEndFallbackTimer) clearTimeout(scrollEndFallbackTimer);
      scrollEndFallbackTimer = setTimeout(() => {
        scrollEndFallbackTimer = null;
        streamEl.dispatchEvent(new CustomEvent("scrollend"));
      }, 140);
    }
    if (scrollRafPending) return;
    scrollRafPending = true;
    requestAnimationFrame(() => {
      scrollRafPending = false;
      // Phase 1: Batch all layout/geometry reads together (zero interleaved DOM writes)
      const currentScrollTop = streamEl.scrollTop;
      const currentScrollHeight = streamEl.scrollHeight;
      const dist = currentScrollHeight - currentScrollTop - streamEl.clientHeight;
      const streamOffsetTop = streamEl.offsetTop;
      const userRows = getCachedStreamUserRows(streamEl);
      const totalTurns = userRows.length;
      const hasAnyMessages = totalTurns > 0 || (streamEl.childElementCount > 0 && streamEl.querySelector(".message-row") !== null);
      const isAtBottom = dist <= 24;
      const currentIdx = (!isAtBottom && totalTurns >= 2)
        ? getVisibleTurnIndex(userRows, streamEl, currentScrollTop, streamOffsetTop)
        : (totalTurns >= 2 ? totalTurns - 1 : 0);

      const deltaY = currentScrollTop - pjsLastScrollTop;
      const deltaH = currentScrollHeight - pjsLastScrollHeight;
      pjsLastScrollTop = currentScrollTop;
      pjsLastScrollHeight = currentScrollHeight;

      if (!isProgrammaticScroll) {
        const ctx = chatEntryScrollContext && chatEntryScrollContext.cascadeId === activeCascadeId
          ? chatEntryScrollContext
          : null;
        if (Math.abs(deltaY) > 3) {
          if (ctx) ctx.hasUserManuallyScrolled = true;
          if (deltaY < -3) {
            // 用户主动向上滚动：立即中断自动跟底
            autoFollowStream = false;
          } else if (deltaY > 3 && isAtBottom) {
            // 用户主动下滑回到真正底部边缘：恢复自动跟底并清除历史阅读锚点
            autoFollowStream = true;
            pendingScrollEndBookmarkCascadeId = null;
            markChatScrollBookmarkAtBottom(activeCascadeId);
          }
          if (hasInitiallyAligned && activeCascadeId && !isAtBottom) {
            pendingScrollEndBookmarkCascadeId = activeCascadeId;
          }
        } else if (autoFollowStream && !isUserTouching && !ctx?.hasUserManuallyScrolled && deltaH > 2 && dist > 2) {
          // 异步图片/Mermaid/KaTeX 渲染增高内容但用户从未手动滚动：保持贴底而非误判离底
          markProgrammaticStreamScroll(180);
          streamEl.scrollTop = streamEl.scrollHeight;
          pjsLastScrollTop = streamEl.scrollTop;
          userIsNearBottom = true;
          hidePromptJumpStepperImmediately();
          return;
        }
      }
      userIsNearBottom = isAtBottom;

      if (!isProgrammaticScroll && hasAnyMessages && activeCascadeId && currentScrollTop <= 180) {
        const win = getStepsWindowState(activeCascadeId);
        if (win && win.hasMore && !win.loading && win.loadedOffset > 0) {
          loadEarlierSteps(activeCascadeId);
        }
      }

      // Phase 2: Perform all DOM class/attribute writes after reads complete
      if (totalTurns >= 2) {
        window.MgyTurnOutline?.syncFromVisibleUserRow?.(userRows[currentIdx], currentIdx);
      }
      if (!hasAnyMessages || isAtBottom) {
        hidePromptJumpStepperImmediately();
        return;
      }
      if (!isProgrammaticScroll) {
        if (deltaY < -3) {
          // 往上滑（查看旧历史）-> 唤醒 100%，重置 3s 渐隐与 10s 全隐
          wakePromptJumpStepper();
        } else if (deltaY > 3) {
          // 往下滑（看新消息）-> 立即渐隐至 30%，重置 10s 全隐
          dimPromptJumpStepperOnScrollDown();
        }
      }
      applyPromptJumpStepperButtons(currentIdx, totalTurns);
    });
  }, { passive: true });

  // 桌面端滚轮上滚：毫秒级中断自动跟底（即便距底不足 120px）
  streamEl.addEventListener("wheel", (e) => {
    if (Math.abs(e.deltaY) > 2 && chatEntryScrollContext) {
      chatEntryScrollContext.hasUserManuallyScrolled = true;
    }
    if (e.deltaY < -2) {
      interruptAutoFollow(streamEl);
    }
  }, { passive: true });

  streamEl.addEventListener("touchstart", (e) => {
    isUserTouching = true;
    lastTouchClientY = e.touches && e.touches.length > 0 ? e.touches[0].clientY : null;
  }, { passive: true });
  streamEl.addEventListener("touchmove", (e) => {
    if (lastTouchClientY !== null && e.touches && e.touches.length > 0) {
      const dy = e.touches[0].clientY - lastTouchClientY;
      if (Math.abs(dy) > 6 && chatEntryScrollContext) {
        chatEntryScrollContext.hasUserManuallyScrolled = true;
      }
      // 手指向下拖动内容 = 页面向上翻阅前文：立即中断自动跟底
      if (dy > 6) {
        interruptAutoFollow(streamEl);
      }
    }
  }, { passive: true });
  streamEl.addEventListener("touchend", () => {
    isUserTouching = false;
    lastTouchClientY = null;
    updateNearBottomAfterTouch();
  }, { passive: true });
  streamEl.addEventListener("touchcancel", () => {
    isUserTouching = false;
    lastTouchClientY = null;
    updateNearBottomAfterTouch();
  }, { passive: true });

  // 方案 A：移动端整屏左滑拉出每条消息精确到秒的时间与 AI 回复耗时（GPU translate3d，松手弹簧回弹）
  if (!streamEl.__mgyTimeSwipeBound) {
    streamEl.__mgyTimeSwipeBound = true;
    const TIME_SWIPE_IGNORE = [
      "pre",
      "code",
      "table",
      ".code-block-card",
      ".code-card",
      ".mermaid-card",
      ".mermaid-box",
      ".carousel-card",
      ".table-wrapper",
      ".math-display-block",
      ".katex-display",
      ".agent-embed-card",
      ".artifact-card",
      ".subagent-card",
      ".workflow-card",
      ".step-plan-card",
      ".horizontal-scroll",
      ".user-message-images",
      "input",
      "textarea",
      "[data-no-time-swipe]",
    ].join(", ");
    const hasHorizontalScrollAncestor = (startNode) => {
      let cur = startNode;
      while (cur && cur !== streamEl && cur !== document.body) {
        if (cur.nodeType === 1 && cur.scrollWidth > cur.clientWidth + 4) {
          try {
            const ovX = window.getComputedStyle ? window.getComputedStyle(cur).overflowX : "";
            if (ovX === "auto" || ovX === "scroll") return true;
          } catch (_) {}
        }
        cur = cur.parentElement;
      }
      return false;
    };
    let tsActive = false;
    let tsAxis = null; // null | "h" | "v"
    let tsStartX = 0;
    let tsStartY = 0;
    let tsSnapTimer = 0;

    const resetTimeSwipe = (animate) => {
      if (tsSnapTimer) {
        clearTimeout(tsSnapTimer);
        tsSnapTimer = 0;
      }
      const wasDragging = streamEl.classList.contains("mgy-time-dragging");
      streamEl.classList.remove("mgy-time-dragging");
      if (animate && wasDragging) {
        streamEl.classList.add("mgy-time-snapping");
        tsSnapTimer = setTimeout(() => {
          streamEl.classList.remove("mgy-time-snapping");
          tsSnapTimer = 0;
        }, 280);
      } else {
        streamEl.classList.remove("mgy-time-snapping");
      }
      streamEl.style.setProperty("--mgy-time-drag", "0px");
      streamEl.style.setProperty("--mgy-time-drag-progress", "0");
      tsActive = false;
      tsAxis = null;
    };
    streamEl.__resetTimeSwipe = () => resetTimeSwipe(false);

    streamEl.addEventListener("touchstart", (e) => {
      if (!e.touches || e.touches.length !== 1) {
        if (tsActive) resetTimeSwipe(true);
        return;
      }
      const touch = e.touches[0];
      const vw = typeof window !== "undefined" ? (window.innerWidth || 0) : 0;
      // 避开左右边缘系统返回手势区
      if (touch.clientX < 36 || (vw > 0 && touch.clientX > vw - 16)) return;
      if (e.target && e.target.closest && e.target.closest(TIME_SWIPE_IGNORE)) return;
      if (e.target && hasHorizontalScrollAncestor(e.target)) return;
      if (tsSnapTimer) {
        clearTimeout(tsSnapTimer);
        tsSnapTimer = 0;
        streamEl.classList.remove("mgy-time-snapping");
      }
      tsActive = true;
      tsAxis = null;
      tsStartX = touch.clientX;
      tsStartY = touch.clientY;
    }, { passive: true });

    streamEl.addEventListener("touchmove", (e) => {
      if (!tsActive || !e.touches || e.touches.length !== 1) return;
      const touch = e.touches[0];
      const dx = touch.clientX - tsStartX;
      const dy = touch.clientY - tsStartY;
      if (tsAxis === null) {
        if (Math.hypot(dx, dy) < 8) return;
        if (dx < -6 && Math.abs(dx) > Math.abs(dy) * 1.4) {
          tsAxis = "h";
          streamEl.classList.add("mgy-time-dragging");
        } else {
          tsAxis = "v";
          tsActive = false;
          return;
        }
      }
      if (tsAxis === "h") {
        if (e.cancelable) e.preventDefault();
        const raw = Math.max(0, -dx);
        const baseReveal = 58;
        const overscrollCap = 6;
        const clamped = raw <= baseReveal
          ? raw
          : baseReveal + overscrollCap * (1 - Math.exp(-(raw - baseReveal) / 28));
        const progress = Math.min(1, Math.max(0, (clamped - 8) / 40));
        streamEl.style.setProperty("--mgy-time-drag", `${clamped.toFixed(1)}px`);
        streamEl.style.setProperty("--mgy-time-drag-progress", progress.toFixed(3));
      }
    }, { passive: false });

    streamEl.addEventListener("touchend", () => {
      if (tsAxis === "h" || streamEl.classList.contains("mgy-time-dragging")) {
        resetTimeSwipe(true);
      } else {
        tsActive = false;
        tsAxis = null;
      }
    }, { passive: true });

    streamEl.addEventListener("touchcancel", () => {
      if (tsAxis === "h" || streamEl.classList.contains("mgy-time-dragging")) {
        resetTimeSwipe(true);
      } else {
        tsActive = false;
        tsAxis = null;
      }
    }, { passive: true });
  }

  const chatInput = document.getElementById("chat-input");
  if (chatInput && !chatInput.dataset.hasStepperFocusListener) {
    chatInput.dataset.hasStepperFocusListener = "true";
    chatInput.addEventListener("focus", () => updatePromptJumpStepper());
    chatInput.addEventListener("blur", () => updatePromptJumpStepper());
  }

  if (typeof window !== "undefined" && window.visualViewport && !window.__mgyViewportPinBound) {
    window.__mgyViewportPinBound = true;
    let lastVpHeight = window.visualViewport.height;
    window.visualViewport.addEventListener("resize", () => {
      const nextHeight = window.visualViewport.height;
      const heightDelta = lastVpHeight - nextHeight;
      lastVpHeight = nextHeight;
      if (heightDelta <= 2) return;
      const liveStream = document.getElementById("messages-stream");
      if (!liveStream) return;
      const dist = liveStream.scrollHeight - liveStream.scrollTop - liveStream.clientHeight;
      if (autoFollowStream || userIsNearBottom || dist <= heightDelta + 96) {
        isProgrammaticScroll = true;
        liveStream.scrollTop = Math.max(0, liveStream.scrollHeight - liveStream.clientHeight);
        requestAnimationFrame(() => {
          isProgrammaticScroll = false;
        });
      }
    });
  }
}

function cancelPendingRenderMessages() {
  if (pendingRenderRaf) {
    cancelAnimationFrame(pendingRenderRaf);
    pendingRenderRaf = null;
  }
  pendingRenderData = null;
}

function closeActiveWs(resetBackoff = false, opts = {}) {
  if (opts?.bumpSeq !== false) {
    streamWsSeq++;
  }
  cancelPendingRenderMessages();
  if (resetBackoff) wsReconnectAttempts = 0;
  if (wsReconnectTimer) {
    clearTimeout(wsReconnectTimer);
    wsReconnectTimer = null;
  }
  if (activeWs) {
    activeWs.onopen = null;
    activeWs.onmessage = null;
    activeWs.onerror = null;
    activeWs.onclose = null;
    activeWs.close();
    activeWs = null;
  }
}

function updateChatControls(isRunning, wsUri, hasAction = false) {
  const sendBtn = document.getElementById("btn-send");
  const chatInput = document.getElementById("chat-input");
  const wsText = document.getElementById("chat-workspace-text");
  const activeLang = window.I18n?.getLanguage?.() || "";

  if (wsText && wsUri !== null && wsUri !== undefined) {
    if (wsUri) {
      // Prefer the gateway-resolved official project name/alias when wsUri belongs to the active conversation.
      let resolvedName = "";
      const activeSummary = typeof currentTrajectories !== "undefined" && activeCascadeId ? currentTrajectories[activeCascadeId] : null;
      if (activeSummary?.workspaceName) {
        const norm = (u) => String(u || "").replace(/\/+$/, "");
        const summaryUris = [
          ...(activeSummary.trajectoryMetadata?.workspaceUris || activeSummary.workspaceUris || []),
          ...(activeSummary.workspaces || []).map((w) => w?.workspaceFolderAbsoluteUri),
        ].filter(Boolean).map(norm);
        if (summaryUris.includes(norm(wsUri))) resolvedName = activeSummary.workspaceName;
      }
      const wsName = resolvedName || wsUri.split("/").filter(Boolean).pop() || "Chat";
      const isScheduled = Boolean(activeSummary?.isScheduledTask && wsName !== "Chat" && typeof window.renderScheduledAlarmIconHtml === "function");
      const wsSig = `ws|${wsUri}|${wsName}|${isScheduled ? 1 : 0}`;
      if (!wsText.dataset || wsText.dataset.wsRenderSig !== wsSig) {
        if (wsText.dataset) wsText.dataset.wsRenderSig = wsSig;
        if (isScheduled) {
          wsText.innerHTML = `${escapeHtml(wsName)}${window.renderScheduledAlarmIconHtml()}`;
        } else {
          wsText.textContent = wsName;
        }
        wsText.title = wsUri;
      }
    } else {
      const pureTitle = typeof t === "function" ? t("新对话 · 不关联任何工作区") : "新对话 · 不关联任何工作区";
      const wsSig = `pure|${activeLang}|${pureTitle}`;
      if (!wsText.dataset || wsText.dataset.wsRenderSig !== wsSig) {
        if (wsText.dataset) wsText.dataset.wsRenderSig = wsSig;
        wsText.textContent = "Chat";
        wsText.title = pureTitle;
      }
    }
  }

  if (sendBtn) {
    const hasContextItems = !!(window.Phase3?.contextItems?.length);
    const hasContent = (chatInput && chatInput.value.trim().length > 0) || (pendingImages && pendingImages.length > 0) || (typeof pendingAttachments !== "undefined" && pendingAttachments.length > 0) || !!getSelectedSlashCommand() || hasContextItems;
    const inVoiceCall = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isInCall;
    const voiceEnabled = typeof WebVoiceCallManager !== "undefined" && WebVoiceCallManager.isVoiceModeEnabled();
    const stopGuarded = typeof isPostSendStopGuarded === "function" && isPostSendStopGuarded();

    const stopTaskBtnInVoice = document.getElementById("btn-voice-stop-task");
    if (stopTaskBtnInVoice) {
      const shouldHideVoiceStop = !(inVoiceCall && isRunning);
      if (stopTaskBtnInVoice.classList.contains("hidden") !== shouldHideVoiceStop) {
        stopTaskBtnInVoice.classList.toggle("hidden", shouldHideVoiceStop);
      }
    }

    const ctrlSig = `${inVoiceCall ? 1 : 0}|${hasContent ? 1 : 0}|${isRunning ? 1 : 0}|${voiceEnabled ? 1 : 0}|${stopGuarded ? 1 : 0}|${activeLang}`;
    if (!sendBtn.dataset || sendBtn.dataset.ctrlSig !== ctrlSig) {
      if (sendBtn.dataset) sendBtn.dataset.ctrlSig = ctrlSig;
      const iconSend = sendBtn.querySelector(".icon-send");
      const iconStop = sendBtn.querySelector(".icon-stop");
      const iconVoice = sendBtn.querySelector(".icon-voice");
      const iconHangup = sendBtn.querySelector(".icon-hangup");

      const showOnlyIcon = (activeIcon) => {
        [iconSend, iconStop, iconVoice, iconHangup].forEach(ic => {
          if (!ic) return;
          if (ic === activeIcon) ic.classList.remove("hidden");
          else ic.classList.add("hidden");
        });
      };

      sendBtn.removeAttribute("aria-disabled");
      if (inVoiceCall && !hasContent) {
        sendBtn.className = "btn-action-circle hangup-mode";
        sendBtn.title = typeof t === "function" ? t("挂断实时语音通话") : "挂断实时语音通话";
        sendBtn.setAttribute("aria-label", sendBtn.title);
        showOnlyIcon(iconHangup);
      } else if (hasContent || (!isRunning && !voiceEnabled)) {
        sendBtn.className = "btn-action-circle send-mode" + (hasContent ? " active" : "");
        sendBtn.title = isRunning
          ? (typeof t === "function" ? t("加入待发送队列") : "加入待发送队列")
          : (typeof t === "function" ? t("发送") : "发送");
        sendBtn.setAttribute("aria-label", sendBtn.title);
        showOnlyIcon(iconSend);
      } else if (isRunning && stopGuarded) {
        sendBtn.className = "btn-action-circle stop-mode guarded";
        sendBtn.title = typeof t === "function" ? t("消息发送中") : "消息发送中";
        sendBtn.setAttribute("aria-label", sendBtn.title);
        sendBtn.setAttribute("aria-disabled", "true");
        showOnlyIcon(iconStop);
      } else if (isRunning) {
        sendBtn.className = "btn-action-circle stop-mode";
        sendBtn.title = typeof t === "function" ? t("停止任务") : "停止任务";
        sendBtn.setAttribute("aria-label", sendBtn.title);
        showOnlyIcon(iconStop);
      } else {
        sendBtn.className = "btn-action-circle voice-mode";
        sendBtn.title = typeof t === "function" ? t("实时语音对话") : "实时语音对话";
        sendBtn.setAttribute("aria-label", sendBtn.title);
        showOnlyIcon(iconVoice);
      }
    }

    window.Phase3?.syncExpandInputButton?.();
    window.Phase3?.syncExpandComposerControls?.(isRunning, hasContent, stopGuarded);
    window.Phase3?.syncHoldVoiceUi?.();
    window.V233?.syncPromoteButtonState?.(activeCascadeId, isRunning);
  }
}

const streamStepsWindowMap = new Map();

function getStepsWindowState(cascadeId) {
  if (!cascadeId) return null;
  return streamStepsWindowMap.get(cascadeId) || null;
}

function setStepsWindowState(cascadeId, patch) {
  if (!cascadeId) return null;
  const cur = streamStepsWindowMap.get(cascadeId) || {
    serverOffset: 0,
    loadedOffset: 0,
    totalSteps: 0,
    hasMore: false,
    loading: false,
  };
  const next = Object.assign({}, cur, patch);
  streamStepsWindowMap.set(cascadeId, next);
  if (streamStepsWindowMap.size > MAX_STREAM_RESUME_CACHE * 2) {
    const oldest = streamStepsWindowMap.keys().next().value;
    if (oldest && oldest !== cascadeId) streamStepsWindowMap.delete(oldest);
  }
  return next;
}

// Track cascades that experienced a delta=2 base-length mismatch so reconnect immediately falls back to delta=1.
const delta2FallbackCascades = new Set();

function reconstructDelta2Message(prev, incoming) {
  if (!incoming || typeof incoming !== "object") return { ok: true, msg: incoming };
  const hasTextAppend = typeof incoming.textAppend === "string" && incoming.textAppend.length > 0 && typeof incoming.textBaseLen === "number" && incoming.textBaseLen > 0 && !incoming.text;
  const hasThinkAppend = typeof incoming.thinkingAppend === "string" && incoming.thinkingAppend.length > 0 && typeof incoming.thinkingBaseLen === "number" && incoming.thinkingBaseLen > 0 && !incoming.thinking;
  if (!hasTextAppend && !hasThinkAppend) {
    return { ok: true, msg: incoming };
  }
  if (!prev || typeof prev !== "object") {
    return { ok: false, msg: null };
  }
  const merged = { ...incoming };
  if (hasTextAppend) {
    const prevText = typeof prev.text === "string" ? prev.text : "";
    if (prevText.length !== incoming.textBaseLen) {
      return { ok: false, msg: null };
    }
    merged.text = prevText + incoming.textAppend;
    delete merged.textAppend;
    delete merged.textBaseLen;
  }
  if (hasThinkAppend) {
    const prevThink = typeof prev.thinking === "string" ? prev.thinking : "";
    if (prevThink.length !== incoming.thinkingBaseLen) {
      return { ok: false, msg: null };
    }
    merged.thinking = prevThink + incoming.thinkingAppend;
    delete merged.thinkingAppend;
    delete merged.thinkingBaseLen;
  }
  return { ok: true, msg: merged };
}

function reconstructDelta2Step(prevStep, incomingStep) {
  const pr = incomingStep && typeof incomingStep === "object" ? incomingStep.plannerResponse : null;
  if (!pr || typeof pr !== "object") return { ok: true, step: incomingStep };

  const fields = [
    ["response", "responseAppend", "responseBaseLen"],
    ["thinking", "thinkingAppend", "thinkingBaseLen"],
    ["rawThinking", "rawThinkingAppend", "rawThinkingBaseLen"],
  ];
  let needsPatch = false;
  for (let i = 0; i < fields.length; i++) {
    const [field, appendKey, baseLenKey] = fields[i];
    if (typeof pr[appendKey] === "string" && pr[appendKey].length > 0 && typeof pr[baseLenKey] === "number" && pr[baseLenKey] > 0 && !pr[field]) {
      needsPatch = true;
      break;
    }
  }
  if (!needsPatch) return { ok: true, step: incomingStep };

  const prevPr = prevStep && typeof prevStep === "object" ? prevStep.plannerResponse : null;
  if (!prevPr || typeof prevPr !== "object") {
    return { ok: false, step: null };
  }
  const nextPr = { ...pr };
  for (let i = 0; i < fields.length; i++) {
    const [field, appendKey, baseLenKey] = fields[i];
    if (typeof pr[appendKey] === "string" && pr[appendKey].length > 0 && typeof pr[baseLenKey] === "number" && pr[baseLenKey] > 0 && !pr[field]) {
      const prevVal = typeof prevPr[field] === "string" ? prevPr[field] : "";
      if (prevVal.length !== pr[baseLenKey]) {
        return { ok: false, step: null };
      }
      nextPr[field] = prevVal + pr[appendKey];
      delete nextPr[appendKey];
      delete nextPr[baseLenKey];
    }
  }
  return { ok: true, step: { ...incomingStep, plannerResponse: nextPr } };
}

// Rebuilds a full stream payload from a delta frame (server sends delta=1 or delta=2 frames as changes
// against what this connection already received). The baseline lives on the socket, so every
// new connection starts clean from a complete "init" frame. Returns false when the baseline
// does not line up, in which case the caller reconnects to resync.
function applyStreamDelta(ws, data) {
  if (!data || data.type === "retry") return true;
  if (!data.delta) {
    const serverOff = typeof data.stepsOffset === "number" && data.stepsOffset > 0 ? data.stepsOffset : 0;
    const hasMore = Boolean(data.hasMoreSteps) || serverOff > 0;
    const total = typeof data.totalSteps === "number"
      ? data.totalSteps
      : (Array.isArray(data.steps) ? serverOff + data.steps.length : 0);
    ws.__serverStepsOffset = serverOff;
    ws.__loadedStepsOffset = serverOff;
    ws.__totalSteps = total;
    ws.__hasMoreSteps = hasMore;
    if (ws.__cascadeId) {
      setStepsWindowState(ws.__cascadeId, {
        serverOffset: serverOff,
        loadedOffset: serverOff,
        totalSteps: total,
        hasMore,
        loading: false,
      });
    }
    ws.__steps = data.steps || ws.__steps || null;
    ws.__messages = data.messages || ws.__messages || null;
    return true;
  }

  if (data.delta) {
    const prevSteps = ws.__steps;
    const prevMsgs = ws.__messages;
    if (!prevSteps && !prevMsgs) return false;

    if (Array.isArray(data.messageIds)) {
      const byId = new Map();
      (prevMsgs || []).forEach((m) => byId.set(m.id, m));
      for (const incoming of (data.messages || [])) {
        const res = reconstructDelta2Message(byId.get(incoming.id), incoming);
        if (!res.ok) {
          ws.__delta2Mismatch = true;
          return false;
        }
        byId.set(res.msg.id, res.msg);
      }
      const rebuilt = [];
      for (const id of data.messageIds) {
        const m = byId.get(id);
        if (!m) return false;
        rebuilt.push(m);
      }
      data.messages = rebuilt;
    }

    if (typeof data.stepsFrom === "number") {
      if (!prevSteps) return false;
      const serverOff = typeof data.stepsOffset === "number" ? data.stepsOffset : (ws.__serverStepsOffset || 0);
      const loadedOff = ws.__loadedStepsOffset || 0;
      let localFrom = (serverOff - loadedOff) + data.stepsFrom;
      if (
        localFrom > prevSteps.length &&
        serverOff > 0 &&
        data.stepsFrom >= loadedOff &&
        (data.stepsFrom - loadedOff) <= prevSteps.length
      ) {
        localFrom = data.stepsFrom - loadedOff;
      }
      if (localFrom < 0 || localFrom > prevSteps.length) return false;
      const incomingSteps = data.steps || [];
      const resolvedIncoming = new Array(incomingSteps.length);
      for (let i = 0; i < incomingSteps.length; i++) {
        const res = reconstructDelta2Step(prevSteps[localFrom + i], incomingSteps[i]);
        if (!res.ok) {
          ws.__delta2Mismatch = true;
          return false;
        }
        resolvedIncoming[i] = res.step;
      }
      const rebuilt = prevSteps.slice(0, localFrom).concat(resolvedIncoming);
      if (typeof data.totalSteps === "number") {
        const expectedLen = Math.max(0, data.totalSteps - loadedOff);
        data.steps = rebuilt.slice(0, expectedLen);
        ws.__totalSteps = data.totalSteps;
        if (ws.__cascadeId) {
          setStepsWindowState(ws.__cascadeId, { totalSteps: data.totalSteps });
        }
      } else {
        data.steps = rebuilt;
      }
    }
  }
  ws.__steps = data.steps || ws.__steps || null;
  ws.__messages = data.messages || ws.__messages || null;
  return true;
}

let streamWsSeq = 0;
const streamResumeCache = new Map();
const MAX_STREAM_RESUME_CACHE = 16;
let activeLiveTextTranslations = {};
let activeLiveTextTranslationsCascadeId = "";

function setLiveTextTranslations(cascadeId, mapObj) {
  activeLiveTextTranslationsCascadeId = cascadeId || "";
  activeLiveTextTranslations = (mapObj && typeof mapObj === "object") ? mapObj : {};
}

function resolveLiveTranslatedText(raw) {
  if (typeof raw !== "string") return raw;
  const trimmed = raw.trim();
  if (!trimmed) return raw;
  if (activeLiveTextTranslationsCascadeId && activeCascadeId && activeLiveTextTranslationsCascadeId !== activeCascadeId) {
    return raw;
  }
  if (!Object.prototype.hasOwnProperty.call(activeLiveTextTranslations, trimmed)) return raw;
  const translated = activeLiveTextTranslations[trimmed];
  return (typeof translated === "string" && translated.trim()) ? translated.trim() : raw;
}

function saveStreamResumeState(cascadeId, rev, steps, messages, windowMeta) {
  if (!cascadeId || typeof rev !== "number" || rev <= 0) return;
  if (streamResumeCache.has(cascadeId)) streamResumeCache.delete(cascadeId);
  const meta = windowMeta || getStepsWindowState(cascadeId) || {};
  streamResumeCache.set(cascadeId, {
    rev,
    steps,
    messages,
    serverOffset: Number(meta.serverOffset) || 0,
    loadedOffset: Number(meta.loadedOffset) || 0,
    totalSteps: Number(meta.totalSteps) || 0,
    hasMore: Boolean(meta.hasMore),
  });
  if (streamResumeCache.size > MAX_STREAM_RESUME_CACHE) {
    const oldestKey = streamResumeCache.keys().next().value;
    if (oldestKey) streamResumeCache.delete(oldestKey);
  }
}

async function loadEarlierSteps(cascadeId) {
  if (!cascadeId || cascadeId !== activeCascadeId) return;
  const win = getStepsWindowState(cascadeId);
  if (!win || win.loading || !win.hasMore || win.loadedOffset <= 0) return;
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl) return;

  const pageSize = 120;
  const reqEndOffset = win.loadedOffset;
  const nextOffset = Math.max(0, reqEndOffset - pageSize);
  const reqLimit = reqEndOffset - nextOffset;
  if (reqLimit <= 0) return;

  setStepsWindowState(cascadeId, { loading: true });
  updateLoadEarlierStepsBanner(streamEl, cascadeId);

  try {
    const resp = await fetch(
      `/gateway/cascade/steps?cascadeId=${encodeURIComponent(cascadeId)}&offset=${nextOffset}&limit=${reqLimit}`,
      { credentials: "same-origin" }
    );
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`);
    const payload = await resp.json();
    if (activeCascadeId !== cascadeId) {
      setStepsWindowState(cascadeId, { loading: false });
      return;
    }
    const liveWin = getStepsWindowState(cascadeId);
    if (!liveWin || liveWin.loadedOffset !== reqEndOffset) {
      setStepsWindowState(cascadeId, { loading: false });
      updateLoadEarlierStepsBanner(streamEl, cascadeId);
      return;
    }
    const earlierSteps = Array.isArray(payload.steps) ? payload.steps : [];
    const curSteps = (activeWs && activeWs.__cascadeId === cascadeId && Array.isArray(activeWs.__steps))
      ? activeWs.__steps
      : (getSessionStepsCache(cascadeId)?.steps || []);
    const mergedSteps = earlierSteps.concat(curSteps);
    const resolvedOffset = typeof payload.offset === "number" ? payload.offset : nextOffset;
    const resolvedHasMore = typeof payload.hasMore === "boolean" ? payload.hasMore : resolvedOffset > 0;
    const resolvedTotal = typeof payload.totalSteps === "number" ? payload.totalSteps : Math.max(win.totalSteps || 0, resolvedOffset + mergedSteps.length);

    const updatedWin = setStepsWindowState(cascadeId, {
      loadedOffset: resolvedOffset,
      hasMore: resolvedHasMore,
      totalSteps: resolvedTotal,
      loading: false,
    });
    if (activeWs && activeWs.__cascadeId === cascadeId) {
      activeWs.__steps = mergedSteps;
      activeWs.__loadedStepsOffset = resolvedOffset;
      activeWs.__hasMoreSteps = resolvedHasMore;
      activeWs.__totalSteps = resolvedTotal;
    }
    const cachedResume = streamResumeCache.get(cascadeId);
    if (cachedResume) {
      saveStreamResumeState(cascadeId, cachedResume.rev, mergedSteps, cachedResume.messages, updatedWin);
    }

    // Capture the exact visual anchor element currently near top of viewport before prepending (O(log N) binary search)
    const streamRect = streamEl.getBoundingClientRect();
    let anchorSelector = "";
    let anchorPrevTop = 0;
    const candidateRows = streamEl.querySelectorAll(".message-row[data-step-index], .message-row[id], .message-row");
    const anchorHit = findFirstVisibleMessageRow(candidateRows, streamRect.top + 8);
    if (anchorHit) {
      const stepAttr = anchorHit.row.getAttribute("data-step-index");
      const idAttr = anchorHit.row.id || anchorHit.row.getAttribute("data-msg-id");
      if (idAttr) anchorSelector = `#${CSS.escape(idAttr)}`;
      else if (stepAttr) anchorSelector = `.message-row[data-step-index="${CSS.escape(stepAttr)}"]`;
      anchorPrevTop = anchorHit.rect.top;
    }
    const prevScrollHeight = streamEl.scrollHeight;
    const prevScrollTop = streamEl.scrollTop;
    const isRunning = isCascadeRunning(cascadeId);
    renderMessages(mergedSteps, isRunning, { preserveScrollOnPrepend: true });
    const restoreAnchor = () => {
      if (activeCascadeId !== cascadeId) return;
      const anchoredEl = anchorSelector ? streamEl.querySelector(anchorSelector) : null;
      if (anchoredEl) {
        const diff = anchoredEl.getBoundingClientRect().top - anchorPrevTop;
        if (Math.abs(diff) > 0.5) {
          markProgrammaticStreamScroll(240);
          streamEl.scrollTop += diff;
        }
      } else {
        const deltaH = streamEl.scrollHeight - prevScrollHeight;
        if (deltaH > 0) {
          markProgrammaticStreamScroll(240);
          streamEl.scrollTop = prevScrollTop + deltaH;
        }
      }
    };
    restoreAnchor();
    requestAnimationFrame(restoreAnchor);
  } catch (err) {
    setStepsWindowState(cascadeId, { loading: false });
    if (activeCascadeId === cascadeId) {
      updateLoadEarlierStepsBanner(streamEl, cascadeId);
      if (typeof showToast === "function") {
        const msg = typeof t === "function" ? t("加载更早步骤失败") : "加载更早步骤失败";
        showToast(`${msg}: ${err?.message || ""}`, 2800);
      }
    }
  }
}

function buildLoadEarlierStepsBannerEl(cascadeId) {
  const win = getStepsWindowState(cascadeId);
  if (!win || !win.hasMore || win.loadedOffset <= 0) return null;
  const remaining = win.loadedOffset;
  const label = win.loading
    ? (typeof t === "function" ? t("正在加载更早的步骤…") : "正在加载更早的步骤…")
    : (typeof t === "function" ? t(`加载更早的 ${remaining} 步`) : `加载更早的 ${remaining} 步`);
  const wrap = document.createElement("div");
  wrap.id = "load-earlier-steps-banner";
  wrap.className = "load-earlier-steps-banner";
  wrap.innerHTML = `<button type="button" class="load-earlier-steps-btn"${win.loading ? " disabled" : ""}>${escapeHtml(label)}</button>`;
  const btn = wrap.querySelector("button");
  if (btn) {
    btn.addEventListener("click", () => loadEarlierSteps(cascadeId));
  }
  return wrap;
}

function updateLoadEarlierStepsBanner(streamEl, cascadeId) {
  if (!streamEl) return;
  if (typeof activeCascadeId !== "undefined" && activeCascadeId && cascadeId && activeCascadeId !== cascadeId) return;
  const existing = streamEl.querySelector("#load-earlier-steps-banner");
  const win = getStepsWindowState(cascadeId);
  if (!win || !win.hasMore || win.loadedOffset <= 0) {
    if (existing) existing.remove();
    return;
  }
  const remaining = win.loadedOffset;
  const label = win.loading
    ? (typeof t === "function" ? t("正在加载更早的步骤…") : "正在加载更早的步骤…")
    : (typeof t === "function" ? t(`加载更早的 ${remaining} 步`) : `加载更早的 ${remaining} 步`);
  if (existing) {
    const btn = existing.querySelector("button");
    if (btn) {
      btn.disabled = Boolean(win.loading);
      btn.textContent = label;
    }
    if (streamEl.firstElementChild !== existing) {
      streamEl.prepend(existing);
    }
  } else {
    const el = buildLoadEarlierStepsBannerEl(cascadeId);
    if (el) streamEl.prepend(el);
  }
}

let chatSyncState = "live"; // "live" | "syncing" | "error" | "retrying"
let chatJustSyncedTimer = null;
function setChatSyncPillState(state) {
  const prevState = chatSyncState;
  const activeSend = Boolean(
    typeof window !== "undefined" &&
    typeof window.hasActiveSendDelivery === "function" &&
    activeCascadeId &&
    window.hasActiveSendDelivery(activeCascadeId)
  );
  if (activeSend && (state === "syncing" || state === "retrying")) {
    state = "live";
  }
  chatSyncState = state;
  const pill = document.getElementById("chat-sync-pill");
  const streamEl = document.getElementById("messages-stream");
  if (streamEl) {
    const dimCached = !activeSend && (state === "syncing" || state === "retrying") && Boolean(streamEl.querySelector(".message-row"));
    streamEl.classList.toggle("is-syncing-cached", dimCached);
  }
  if (state === "live" && (prevState === "syncing" || prevState === "retrying") && streamEl && streamEl.querySelector(".message-row")) {
    const ctx = chatEntryScrollContext;
    const isAnchoredEntry = Boolean(ctx?.bookmark || ctx?.hasAppliedAnchor || ctx?.isUnreadOnEntry);
    if (!ctx?.hasUserManuallyScrolled && !isAnchoredEntry && autoFollowStream) {
      requestAnimationFrame(() => {
        const liveCtx = chatEntryScrollContext;
        const stillAnchored = Boolean(liveCtx?.bookmark || liveCtx?.hasAppliedAnchor || liveCtx?.isUnreadOnEntry);
        if (!liveCtx?.hasUserManuallyScrolled && !stillAnchored && autoFollowStream) {
          const maxScrollTop = Math.max(0, streamEl.scrollHeight - streamEl.clientHeight);
          if (maxScrollTop - streamEl.scrollTop > 1) {
            markProgrammaticStreamScroll(220);
            streamEl.scrollTop = streamEl.scrollHeight;
            pjsLastScrollTop = streamEl.scrollTop;
            pjsLastScrollHeight = streamEl.scrollHeight;
          }
          userIsNearBottom = true;
        }
      });
    }
  }
  if (!pill) return;
  if (chatJustSyncedTimer) {
    clearTimeout(chatJustSyncedTimer);
    chatJustSyncedTimer = null;
  }
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  if (state === "live") {
    const hadVisiblePill = (prevState === "syncing" || prevState === "retrying" || prevState === "error");
    if (!activeSend && hadVisiblePill && streamEl && streamEl.querySelector(".message-row")) {
      pill.classList.remove("hidden", "is-error", "is-exiting");
      pill.classList.add("is-synced", "is-icon-only");
      pill.setAttribute("aria-label", _t("已同步"));
      pill.innerHTML = `<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1.2 14.4L6.8 12.4l1.41-1.41 2.59 2.58 5.79-5.79L18 9.2l-7.2 7.2z"/></svg>`;
      chatJustSyncedTimer = setTimeout(() => {
        if (chatSyncState === "live") {
          pill.classList.add("is-exiting");
          chatJustSyncedTimer = setTimeout(() => {
            if (chatSyncState === "live") {
              pill.classList.add("hidden");
              pill.classList.remove("is-synced", "is-icon-only", "is-exiting");
              pill.innerHTML = "";
            }
            chatJustSyncedTimer = null;
          }, 230);
          return;
        }
        chatJustSyncedTimer = null;
      }, 520);
      return;
    }
    pill.classList.add("hidden");
    pill.classList.remove("is-error", "is-synced", "is-icon-only", "is-exiting");
    pill.innerHTML = "";
    return;
  }
  pill.classList.remove("hidden", "is-synced", "is-exiting");
  if (state === "syncing" || state === "retrying") {
    pill.classList.remove("is-error");
    pill.classList.add("is-icon-only");
    pill.setAttribute("aria-label", _t(state === "retrying" ? "更新中…" : "同步中"));
    pill.innerHTML = `<span class="msg-delivery-spinner mgy-sync-spinner" aria-hidden="true"></span>`;
  } else if (state === "error") {
    pill.classList.remove("is-icon-only");
    pill.classList.add("is-error");
    pill.innerHTML = `<span>${escapeHtml(_t("已显示缓存"))}</span><button type="button" class="mgy-sync-retry-btn" data-chat-sync-retry="1">${escapeHtml(_t("刷新"))}</button>`;
    pill.querySelector("[data-chat-sync-retry]")?.addEventListener("click", (e) => {
      e.stopPropagation();
      if (!activeCascadeId) return;
      setChatSyncPillState("retrying");
      connectStreamWs(activeCascadeId, { forceFresh: true });
      loadChat(activeCascadeId, false);
    });
  }
}
window.setChatSyncPillState = setChatSyncPillState;

function renderChatLoadingProgress(streamEl, pg = {}) {
  if (!streamEl) return;
  if (streamEl.querySelector(".message-row")) return;
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const stageMap = {
    connecting: _t("正在连接网关…"),
    loading_trajectory: _t("正在读取会话历史…"),
    paging_steps: _t("正在加载会话步骤…"),
    parsing: _t("正在解析对话内容…"),
    syncing_meta: _t("正在同步上下文信息…"),
  };
  const label = stageMap[pg.stage] || _t("正在同步会话历史与步骤...");
  const pct = Math.max(5, Math.min(99, Number(pg.percent || 10)));
  const stepMeta = (pg.loadedSteps > 0 && pg.expectedSteps > 0)
    ? `${pg.loadedSteps} / ${pg.expectedSteps} · ${pct}%`
    : `${pct}%`;
  const existing = streamEl.querySelector(".chat-load-progress");
  if (existing) {
    const pEl = streamEl.querySelector(".loading-state p");
    const fillEl = existing.querySelector(".chat-load-progress-fill");
    const metaEl = existing.querySelector(".chat-load-progress-meta");
    if (pEl) pEl.textContent = label;
    if (fillEl) fillEl.style.width = `${pct}%`;
    if (metaEl) metaEl.textContent = stepMeta;
    return;
  }
  streamEl.innerHTML = `
    <div class="loading-state">
      <div class="ios-spinner"></div>
      <p>${escapeHtml(label)}</p>
      <div class="chat-load-progress">
        <div class="chat-load-progress-track"><div class="chat-load-progress-fill" style="width:${pct}%"></div></div>
        <div class="chat-load-progress-meta">${escapeHtml(stepMeta)}</div>
      </div>
    </div>
  `;
}
window.renderChatLoadingProgress = renderChatLoadingProgress;

async function connectStreamWs(cascadeId, opts = {}) {
  const forceFresh = Boolean(opts && opts.forceFresh);
  if (forceFresh) {
    streamResumeCache.delete(cascadeId);
  } else if (activeWs && activeWs.__cascadeId === cascadeId && (activeWs.readyState === WebSocket.OPEN || activeWs.readyState === WebSocket.CONNECTING)) {
    return;
  }
  closeActiveWs();
  const mySeq = ++streamWsSeq;

  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const webLangTag = window.AIAssist?.getTargetLangTag?.() || navigator.language || "";
  const deltaVer = delta2FallbackCascades.has(cascadeId) ? "1" : "2";
  let wsUrl = `${proto}//${location.host}/gateway/cascade/stream?cascadeId=${encodeURIComponent(cascadeId)}&delta=${deltaVer}&messages=0&paged=1&progress=1&retry=1`;
  if (webLangTag) {
    wsUrl += `&lang=${encodeURIComponent(webLangTag)}`;
  }
  const resumeState = streamResumeCache.get(cascadeId);
  if (resumeState && resumeState.rev > 0 && (resumeState.steps || resumeState.messages)) {
    wsUrl += `&sinceRev=${encodeURIComponent(String(resumeState.rev))}`;
  }
  try {
    // S9 / C-1: Exchange HttpOnly session cookie for a short-lived one-time ticket
    // so no long-lived token ever appears in query strings or logs.
    const resp = await originalFetch("/api/v1/auth/ws-ticket", { method: "POST" });
    if (resp.ok) {
      const data = await resp.json();
      if (data && data.ticket) {
        wsUrl += `&ticket=${encodeURIComponent(data.ticket)}`;
      }
    }
  } catch (_) {}

  // Abort if active cascade changed or another connectStreamWs superseded us during ticket exchange
  if (mySeq !== streamWsSeq || activeCascadeId !== cascadeId) return;
  closeActiveWs(false, { bumpSeq: false });

  try {
    const ws = new WebSocket(wsUrl);
    ws.__cascadeId = cascadeId;
    if (resumeState && resumeState.rev > 0) {
      ws.__steps = resumeState.steps || null;
      ws.__messages = resumeState.messages || null;
      ws.__serverStepsOffset = Number(resumeState.serverOffset) || 0;
      ws.__loadedStepsOffset = Number(resumeState.loadedOffset) || 0;
      ws.__totalSteps = Number(resumeState.totalSteps) || 0;
      ws.__hasMoreSteps = Boolean(resumeState.hasMore);
      setStepsWindowState(cascadeId, {
        serverOffset: ws.__serverStepsOffset,
        loadedOffset: ws.__loadedStepsOffset,
        totalSteps: ws.__totalSteps,
        hasMore: ws.__hasMoreSteps,
        loading: false,
      });
    }
    activeWs = ws;

    ws.onopen = () => {
      if (activeWs !== ws) return;
      // WS successfully established: stop HTTP polling fallback & reset backoff
      wsReconnectAttempts = 0;
      if (pollTimer) {
        clearInterval(pollTimer);
        pollTimer = null;
      }
    };

    ws.onmessage = (event) => {
      if (activeWs !== ws || activeCascadeId !== cascadeId) return;
      try {
        const data = JSON.parse(event.data);
        if (data.type === "retry") {
          if (data.cascadeId && data.cascadeId !== cascadeId) return;
          if (typeof setChatSyncPillState === "function") setChatSyncPillState("syncing");
          return;
        }
        if (data.cascadeId !== cascadeId) return;

        if (data.type === "progress") {
          const streamEl = document.getElementById("messages-stream");
          renderChatLoadingProgress(streamEl, {
            stage: data.progressStage,
            percent: data.progressPercent,
            loadedSteps: data.loadedSteps,
            expectedSteps: data.expectedSteps,
          });
          return;
        }

        if (data.type === "noop") {
          setChatSyncPillState("live");
          if (typeof data.rev === "number" && data.rev > 0) {
            saveStreamResumeState(cascadeId, data.rev, ws.__steps, ws.__messages);
          }
          return;
        }
        setChatSyncPillState("live");

        if (!applyStreamDelta(ws, data)) {
          // Baseline mismatch: clear cached rev, fall back to delta=1 if delta=2 append drifted, and reconnect for a fresh "init".
          if (ws.__delta2Mismatch) {
            delta2FallbackCascades.add(cascadeId);
          }
          console.warn("[WS] Delta baseline mismatch, resyncing");
          streamResumeCache.delete(cascadeId);
          ws.close();
          return;
        }
        if (typeof data.rev === "number" && data.rev > 0) {
          saveStreamResumeState(cascadeId, data.rev, ws.__steps, ws.__messages);
        }
        setLiveTextTranslations(cascadeId, data.liveTextTranslations || null);

        const alignedModel = typeof resolveAlignedConversationModel === "function"
          ? resolveAlignedConversationModel(data, { isDraft: Boolean(typeof activeDraftSession !== "undefined" && activeDraftSession) })
          : (data.activeModel || data.desktopActiveModel);
        if (alignedModel) {
          syncActiveModel(alignedModel);
        }

        const isRunning = data.status === "CASCADE_RUN_STATUS_RUNNING" || hasActiveRunningTasks(data.runningTasks);
        const hasPending = Boolean((data.pendingInteraction && !data.interactionDismissed) || (data.canProceed && !data.proceedDismissed && !isRunning));

        if (data.contextMeter && typeof updateContextMeterUI === "function") {
          updateContextMeterUI(data.contextMeter, isRunning, hasPending);
        }
        if (data.turnOutline && typeof window.MgyTurnOutline?.update === "function") {
          window.MgyTurnOutline.update(cascadeId, data.turnOutline);
        }

        if (typeof data.canProceed === "boolean") {
          currentCanProceed = data.canProceed && !data.proceedDismissed && !isRunning;
          currentProceedArtifactUri = data.proceedArtifactUri || null;
          updateProceedButton(currentCanProceed);
        } else if (isRunning) {
          currentCanProceed = false;
          updateProceedButton(false);
        }

        if (data.pendingInteraction && !data.interactionDismissed) {
          updatePendingInteraction(data.pendingInteraction, isRunning);
        } else {
          updatePendingInteraction(null, isRunning);
        }

        const hasAction = !!(data.pendingInteraction || currentCanProceed);
        const wsUriArg = data.workspaceUri !== undefined ? data.workspaceUri : (data.type === "init" ? "" : null);
        updateChatControls(isRunning, wsUriArg, hasAction);
        if (data.type === "init" && data.workspaceUri) {
          window.V233?.checkWorkspaceTrust?.(cascadeId, data.workspaceUri);
        }

        const chatTitleEl = document.getElementById("chat-title-text");
        if (data.title && chatTitleEl) {
          chatTitleEl.setAttribute("data-i18n-skip", "1");
          chatTitleEl.textContent = data.title;
        }

        if (data.isScheduledTask) {
          scheduledTaskCascadeMap.set(cascadeId, true);
          if (currentTrajectories[cascadeId]) {
            currentTrajectories[cascadeId].isScheduledTask = true;
          }
        }
        if (currentTrajectories[cascadeId]) {
          currentTrajectories[cascadeId].status = data.status;
          currentTrajectories[cascadeId].runningTasks = Array.isArray(data.runningTasks) ? data.runningTasks : [];
          currentTrajectories[cascadeId].stepCount = data.totalSteps;
          currentTrajectories[cascadeId].needsInput = hasAction;
        }

        if (typeof data.deliveryStrategy === "string" && data.deliveryStrategy) {
          LocalQueueManager.setDeliveryStrategy(data.deliveryStrategy);
          window.CompactModePrefs?.setMessageDeliveryStrategyLocal?.(data.deliveryStrategy);
        }
        if (typeof data.managedQueueEnabled === "boolean") {
          LocalQueueManager.setManagedQueueEnabled(data.managedQueueEnabled);
          window.CompactModePrefs?.setManagedQueueEnabledLocal?.(data.managedQueueEnabled);
        }
        if (data.queueMode) {
          LocalQueueManager.setQueueMode(data.queueMode);
        }
        if (data.queuedMessages !== undefined) {
          LocalQueueManager.syncFromServer(data.queuedMessages, data.steps || data.messages);
        } else if (data.steps) {
          LocalQueueManager.syncFromServer(null, data.steps);
        }

        RunningTasksManager.syncFromServer(data.runningTasks);
        SubagentManager.sync(data);
        if (LocalQueueManager.queue.length > 0) LocalQueueManager.render();
        if (typeof SwarmManager !== "undefined") SwarmManager.sync(data);
        if (window.Phase3?.syncStreamData) window.Phase3.syncStreamData(data);
        const stepsToRender = data.steps || ws.__steps;
        const serverMsgs = Array.isArray(ws.__messages) ? ws.__messages : (Array.isArray(data.messages) ? data.messages : null);
        if (serverMsgs) {
          syncVoiceChatMessagesFromServer(cascadeId, serverMsgs);
        }
        window.V233?.syncBranchState?.(cascadeId, data, { deferApply: Boolean(stepsToRender) });
        if (stepsToRender || (serverMsgs && serverMsgs.some(m => m && m.voiceChat))) {
          scheduleRenderMessages(stepsToRender || [], isRunning);
        }
      } catch (err) {
        console.warn("[WS] Error parsing stream message:", err);
      }
    };

    ws.onerror = () => {
      if (activeWs !== ws) return;
      if (ws.readyState === WebSocket.CLOSED) return;
      fallbackToHttpPolling(cascadeId);
    };

    ws.onclose = (ev) => {
      if (activeWs !== ws) return;
      activeWs = null;
      if (ev && ev.code === 4401) {
        // Explicit E2EE unauthenticated fail-closed: stop any polling/reconnect timers.
        if (pollTimer) {
          clearInterval(pollTimer);
          pollTimer = null;
        }
        if (wsReconnectTimer) {
          clearTimeout(wsReconnectTimer);
          wsReconnectTimer = null;
        }
        return;
      }
      if (activeCascadeId === cascadeId) {
        fallbackToHttpPolling(cascadeId);
        const delay = Math.min(1000 * Math.pow(1.5, wsReconnectAttempts), 15000);
        wsReconnectAttempts++;
        if (wsReconnectTimer) {
          clearTimeout(wsReconnectTimer);
          wsReconnectTimer = null;
        }
        wsReconnectTimer = setTimeout(() => {
          wsReconnectTimer = null;
          if (activeCascadeId === cascadeId) {
            connectStreamWs(cascadeId);
          }
        }, delay);
      }
    };
  } catch (e) {
    fallbackToHttpPolling(cascadeId);
  }
}

function fallbackToHttpPolling(cascadeId) {
  if (activeCascadeId === cascadeId && !pollTimer) {
    // Opening a chat relies on the stream's init frame; if the stream failed before anything
    // was rendered for this session, load it over HTTP right away instead of after the first tick.
    const streamEl = document.getElementById("messages-stream");
    if (streamEl && (streamEl.__currentCascadeId !== cascadeId || streamEl.querySelector(".loading-state"))) {
      loadChat(cascadeId, false);
    } else if (streamEl && streamEl.querySelector(".message-row")) {
      setChatSyncPillState("syncing");
      loadChat(cascadeId, true);
    }
    startFallbackPoll(cascadeId);
  }
}

// HTTP stand-in for the stream: each poll downloads the whole raw trajectory (megabytes for long
// sessions), so poll every tick only while the agent is running and at most every 10s when idle.
let loadChatSeq = 0;
let bgPollInFlight = false;
function startFallbackPoll(cascadeId) {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
  let lastPollAt = Date.now();
  pollTimer = setInterval(() => {
    if (activeCascadeId !== cascadeId || document.visibilityState !== "visible") return;
    if (bgPollInFlight) return;
    const summary = currentTrajectories[cascadeId];
    const running = summary?.status === "CASCADE_RUN_STATUS_RUNNING" || hasActiveRunningTasks(summary?.runningTasks);
    if (!running && Date.now() - lastPollAt < 10000) return;
    lastPollAt = Date.now();
    bgPollInFlight = true;
    Promise.resolve(loadChat(cascadeId, true)).finally(() => {
      bgPollInFlight = false;
    });
  }, 1500);
}

async function loadChat(cascadeId, isBackgroundPoll = false) {
  const reqSeq = ++loadChatSeq;
  const streamEl = document.getElementById("messages-stream");
  initScrollListener();

  if (!isBackgroundPoll && (!streamEl.children.length || streamEl.querySelector(".loading-state, .err-diag-state"))) {
    renderChatLoadingProgress(streamEl, { stage: "loading_trajectory", percent: 25 });
  } else if (!isBackgroundPoll && streamEl.querySelector(".message-row")) {
    setChatSyncPillState("retrying");
  }

  try {
    const data = await rpc("GetCascadeTrajectory", { cascadeId });
    if (activeCascadeId !== cascadeId) return;
    if (reqSeq !== loadChatSeq) return;
    if (isBackgroundPoll && activeWs && activeWs.readyState === WebSocket.OPEN && activeWs.__cascadeId === cascadeId && activeWs.__steps) {
      return;
    }
    setChatSyncPillState("live");
    const traj = data.trajectory || {};
    const steps = traj.steps || [];
    setStepsWindowState(cascadeId, {
      serverOffset: 0,
      loadedOffset: 0,
      totalSteps: steps.length,
      hasMore: false,
      loading: false,
    });

    const trajSidecar = traj.metadata?.sourceMetadata?.sidecar;
    if (trajSidecar && !traj.metadata?.parentConversationId) {
      const scId = String(trajSidecar.sidecarId || trajSidecar.sidecar_id || "").trim();
      const scCfg = trajSidecar.config || {};
      const hasWebUi = Boolean(scCfg.hasWebUi || scCfg.has_web_ui || scCfg.uiConfig || scCfg.ui_config);
      if (scId && !hasWebUi && !scId.includes("/")) {
        scheduledTaskCascadeMap.set(cascadeId, true);
        if (currentTrajectories[cascadeId]) {
          currentTrajectories[cascadeId].isScheduledTask = true;
        }
      }
    }

    const summary = currentTrajectories[cascadeId];
    // The list summary can be stale while the stream is down; the trajectory carries the live status.
    if (summary && data.status) summary.status = data.status;
    const isRunning = summary?.status === "CASCADE_RUN_STATUS_RUNNING" || hasActiveRunningTasks(summary?.runningTasks);
    const wsUri = traj.workspaceUris?.[0] || "";

    const dynamicTitle = formatConversationTitle(traj.annotations, traj.summary, "");
    const chatTitleEl = document.getElementById("chat-title-text");
    if (dynamicTitle && chatTitleEl) {
      chatTitleEl.setAttribute("data-i18n-skip", "1");
      chatTitleEl.textContent = dynamicTitle;
    }

    updateChatControls(isRunning, wsUri);
    window.V233?.checkWorkspaceTrust?.(cascadeId, wsUri);
    LocalQueueManager.init(cascadeId);
    RunningTasksManager.init(cascadeId);
    renderMessages(steps, isRunning);

    // P1 / B-4: Avoid redundant HTTP messages request when WebSocket stream is active
    if (!activeWs || activeWs.readyState !== WebSocket.OPEN) {
      const webLangTag = window.AIAssist?.getTargetLangTag?.() || navigator.language || "";
      const langQ = webLangTag ? `&lang=${encodeURIComponent(webLangTag)}` : "";
      fetch(`/gateway/cascade/messages?cascadeId=${encodeURIComponent(cascadeId)}&limit=1${langQ}`)
        .then(res => res.json())
        .then(info => {
          if (activeCascadeId === cascadeId) {
            if (info.isScheduledTask) {
              const wasScheduled = isCascadeScheduledTask(cascadeId);
              scheduledTaskCascadeMap.set(cascadeId, true);
              if (currentTrajectories[cascadeId]) {
                currentTrajectories[cascadeId].isScheduledTask = true;
              }
              if (!wasScheduled) {
                scheduleRenderMessages(steps, isRunning);
              }
            }
            setLiveTextTranslations(cascadeId, info.liveTextTranslations || null);
            if (info.liveTextTranslations && Object.keys(info.liveTextTranslations).length > 0) {
              scheduleRenderMessages(steps, isRunning);
            }
            const alignedModel = typeof resolveAlignedConversationModel === "function"
              ? resolveAlignedConversationModel(info, { isDraft: Boolean(typeof activeDraftSession !== "undefined" && activeDraftSession) })
              : (info.activeModel || info.desktopActiveModel);
            if (alignedModel) {
              syncActiveModel(alignedModel);
            }
            if (typeof info.deliveryStrategy === "string" && info.deliveryStrategy) {
              LocalQueueManager.setDeliveryStrategy(info.deliveryStrategy);
              window.CompactModePrefs?.setMessageDeliveryStrategyLocal?.(info.deliveryStrategy);
            }
            if (typeof info.managedQueueEnabled === "boolean") {
              LocalQueueManager.setManagedQueueEnabled(info.managedQueueEnabled);
              window.CompactModePrefs?.setManagedQueueEnabledLocal?.(info.managedQueueEnabled);
            }
            if (info.queueMode) {
              LocalQueueManager.setQueueMode(info.queueMode);
            }
            if (info.queuedMessages !== undefined) {
              LocalQueueManager.syncFromServer(info.queuedMessages, info.messages || info.steps);
            } else if (info.messages) {
              LocalQueueManager.syncFromServer(null, info.messages);
            }
            RunningTasksManager.syncFromServer(info.runningTasks);
            SubagentManager.sync(info);
            if (window.Phase3?.syncStreamData) window.Phase3.syncStreamData(info);
            window.V233?.syncBranchState?.(cascadeId, info);
            if (currentTrajectories[cascadeId]) {
              if (info.status) currentTrajectories[cascadeId].status = info.status;
              currentTrajectories[cascadeId].runningTasks = Array.isArray(info.runningTasks) ? info.runningTasks : [];
            }
            const liveRunning = isCascadeRunning(cascadeId);
            const liveHasPending = Boolean(info.pendingInteraction || (info.canProceed && !liveRunning));
            if (info.contextMeter && typeof updateContextMeterUI === "function") {
              updateContextMeterUI(info.contextMeter, liveRunning, liveHasPending);
            }
            if (info.turnOutline && typeof window.MgyTurnOutline?.update === "function") {
              window.MgyTurnOutline.update(cascadeId, info.turnOutline);
            }
            currentCanProceed = !!info.canProceed && !liveRunning;
            currentProceedArtifactUri = info.proceedArtifactUri || null;
            updateProceedButton(currentCanProceed);
            updatePendingInteraction(info.pendingInteraction || null, liveRunning);
            const hasAction = !!(info.pendingInteraction || currentCanProceed);
            updateChatControls(liveRunning, wsUri, hasAction);
            if (currentTrajectories[cascadeId]) {
              currentTrajectories[cascadeId].needsInput = hasAction;
            }
          }
        })
        .catch(() => {});
    }

    if (isRunning && (!activeWs || activeWs.readyState !== WebSocket.OPEN) && !pollTimer) {
      startFallbackPoll(cascadeId);
    } else if (!isRunning && pollTimer && activeWs && activeWs.readyState === WebSocket.OPEN) {
      clearInterval(pollTimer);
      pollTimer = null;
    }
  } catch (err) {
    if (err?.name === "AbortError" || activeCascadeId !== cascadeId) {
      return;
    }
    if (streamEl.querySelector(".message-row")) {
      if (activeWs && activeWs.readyState === WebSocket.OPEN) {
        setChatSyncPillState("live");
        return;
      }
      setChatSyncPillState("error");
      return;
    }
    setChatSyncPillState("live");
    if (!isBackgroundPoll && (!streamEl.children.length || streamEl.querySelector(".loading-state, .err-diag-state"))) {
      if (window.ErrorDiagnostics?.renderErrorStateHtml) {
        streamEl.innerHTML = window.ErrorDiagnostics.renderErrorStateHtml(err, {
          action: "loadChat",
          onRetry: () => { if (typeof loadChat === "function") loadChat(activeCascadeId, false); },
          showNewSession: true
        });
      } else {
        streamEl.innerHTML = `
          <div class="loading-state">
            <p style="color: var(--status-error);">加载会话失败: ${escapeHtml(err.message)}</p>
          </div>
        `;
      }
    }
  }
}

const STEP_PLAN_VALID_STATUSES = new Set(["pending", "in_progress", "done", "skipped", "failed"]);
const STEP_PLAN_MD_STATUS_MAP = { " ": "pending", ">": "in_progress", x: "done", X: "done", "-": "skipped", "!": "failed" };
const STEP_PLAN_MD_LINE_RE = /^\s*[-*]\s+\[([ >xX\-!])\]\s+(.+?)\s*$/;

function extractToolNameFromRawStep(s) {
  if (!s) return "";
  if (s.metadata?.toolCall?.name) return s.metadata.toolCall.name;
  if (s.toolCall?.name) return s.toolCall.name;
  return "";
}

function parseStepPlanMarkdownWeb(md) {
  if (!md || typeof md !== "string") return null;
  const items = [];
  for (const line of md.split("\n")) {
    const m = STEP_PLAN_MD_LINE_RE.exec(line);
    if (m) {
      const title = m[2].trim();
      if (title) {
        items.push({ title, status: STEP_PLAN_MD_STATUS_MAP[m[1]] || "pending" });
      }
    }
  }
  return items.length > 0 ? items : null;
}

function parseStepPlanJsonWeb(raw) {
  let val = raw;
  if (typeof val === "string") {
    try { val = JSON.parse(val); } catch { return null; }
  }
  if (val && typeof val === "object" && !Array.isArray(val) && "steps" in val) {
    return parseStepPlanJsonWeb(val.steps);
  }
  if (!Array.isArray(val)) return null;
  const items = [];
  for (const d of val) {
    if (!d || typeof d !== "object") continue;
    const title = typeof d.title === "string" ? d.title.trim() : "";
    if (!title) continue;
    const status = typeof d.status === "string" && STEP_PLAN_VALID_STATUSES.has(d.status) ? d.status : "pending";
    items.push({ title, status });
  }
  return items.length > 0 ? items : null;
}

function finalizeStepPlanWeb(anchorStepIndex, rawItems) {
  if (!rawItems || rawItems.length === 0) return null;
  const seen = new Set();
  let doneCount = 0;
  let skippedCount = 0;
  let failedCount = 0;
  const items = rawItems.map(it => {
    const base = it.title.trim().toLowerCase().replace(/\s+/g, " ");
    let key = base;
    for (let k = 2; seen.has(key); k++) key = `${base}#${k}`;
    seen.add(key);
    if (it.status === "done") doneCount++;
    else if (it.status === "skipped") skippedCount++;
    else if (it.status === "failed") failedCount++;
    return { key, title: resolveLiveTranslatedText(it.title), status: it.status };
  });
  return {
    anchorStepIndex,
    items,
    doneCount,
    totalCount: items.length - skippedCount,
    skippedCount,
    failedCount
  };
}

function extractStepPlanFromRawStep(s, idx) {
  if (extractToolNameFromRawStep(s) !== "update_steps") return null;
  if (s.status === "CORTEX_STEP_STATUS_ERROR" || s.error?.shortError || s.errorMessage?.error?.shortError) return null;
  const md = s.generic?.result?.stepRenderInfo?.markdown;
  let parsed = parseStepPlanMarkdownWeb(md);
  if (s.status === "CORTEX_STEP_STATUS_CLEARED") {
    return finalizeStepPlanWeb(idx, parsed);
  }
  if (!parsed && s.generic?.args && "steps" in s.generic.args) {
    parsed = parseStepPlanJsonWeb(s.generic.args.steps);
  }
  if (!parsed) {
    const argsJson = s.metadata?.toolCall?.argumentsJson || s.toolCall?.argumentsJson || "";
    if (argsJson) parsed = parseStepPlanJsonWeb(argsJson);
  }
  return finalizeStepPlanWeb(idx, parsed);
}

function extractFocusFromRawStep(s) {
  if (extractToolNameFromRawStep(s) !== "update_focus") return "";
  if (s.status === "CORTEX_STEP_STATUS_ERROR" || s.error?.shortError || s.errorMessage?.error?.shortError) return "";
  const title = s.generic?.result?.stepRenderInfo?.title;
  if (typeof title === "string" && title.trim()) return resolveLiveTranslatedText(title.trim());
  const argFocus = s.generic?.args?.focus;
  if (argFocus !== undefined && argFocus !== null) {
    let val = argFocus;
    if (typeof val === "string") {
      try { const unq = JSON.parse(val); if (typeof unq === "string") val = unq; } catch {}
      if (val.trim()) return resolveLiveTranslatedText(val.trim());
    }
  }
  const argsJson = s.metadata?.toolCall?.argumentsJson || s.toolCall?.argumentsJson || "";
  if (argsJson) {
    try {
      const parsed = JSON.parse(argsJson);
      if (typeof parsed?.focus === "string" && parsed.focus.trim()) return resolveLiveTranslatedText(parsed.focus.trim());
    } catch {}
  }
  return "";
}

function stepCreatedTimestampWeb(s) {
  return (s?.metadata?.createdAt || s?.metadata?.startedAt || s?.startedAt || "").trim();
}

function stepCompletedTimestampWeb(s) {
  return (s?.metadata?.completedAt || s?.completedAt || "").trim();
}

const MgyMessageTime = (() => {
  const FIVE_MIN_MS = 5 * 60 * 1000;
  const FALLBACK_MAX_DURATION_MS = 60 * 60 * 1000;
  const MAX_DURATION_MS = 24 * 60 * 60 * 1000;
  const _tr = (s) => (typeof t === "function" ? t(s) : s);
  const pad2 = (n) => String(n).padStart(2, "0");

  function parseDate(iso) {
    if (!iso || typeof iso !== "string") return null;
    const ms = Date.parse(iso.trim());
    if (!Number.isFinite(ms) || ms <= 0) return null;
    return new Date(ms);
  }

  function isSameDay(a, b) {
    return a.getFullYear() === b.getFullYear() &&
      a.getMonth() === b.getMonth() &&
      a.getDate() === b.getDate();
  }

  function isYesterday(d, now) {
    const y = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    return isSameDay(d, y);
  }

  function formatHm(d) {
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
  }

  function formatHms(d) {
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}`;
  }

  function formatMinuteContext(d, now = new Date()) {
    const hm = formatHm(d);
    if (isSameDay(d, now)) return hm;
    if (isYesterday(d, now)) return `${_tr("昨天")} ${hm}`;
    const mmdd = `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
    if (d.getFullYear() === now.getFullYear()) return `${mmdd} ${hm}`;
    return `${d.getFullYear()}-${mmdd} ${hm}`;
  }

  function dividerLabel(currentIso, previousIso, now = new Date()) {
    const cur = parseDate(currentIso);
    if (!cur) return "";
    const prev = parseDate(previousIso);
    const isCrossDay = !prev || !isSameDay(cur, prev);
    if (isCrossDay || Math.abs(cur.getTime() - prev.getTime()) >= FIVE_MIN_MS) {
      if (isSameDay(cur, now)) {
        return formatHm(cur);
      }
      return formatMinuteContext(cur, now);
    }
    return "";
  }

  function outlineLabel(iso, now = new Date()) {
    const d = parseDate(iso);
    if (!d) return "";
    const hm = formatHm(d);
    if (isSameDay(d, now)) return hm;
    if (isYesterday(d, now)) return `${_tr("昨天")} ${hm}`;
    const mmdd = `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
    if (d.getFullYear() === now.getFullYear()) return `${mmdd} ${hm}`;
    return `${d.getFullYear()}-${mmdd}`;
  }

  function railTimeLabel(iso) {
    const d = parseDate(iso);
    return d ? formatHms(d) : "";
  }

  function formatCompactDuration(ms) {
    if (!Number.isFinite(ms) || ms <= 0 || ms >= MAX_DURATION_MS) return "";
    if (ms < 1000) return "<1s";
    const totalSecs = Math.floor(ms / 1000);
    if (totalSecs < 60) return `${totalSecs}s`;
    const mins = Math.floor(totalSecs / 60);
    const secs = totalSecs % 60;
    if (mins < 60) return secs > 0 ? `${mins}m${secs}s` : `${mins}m`;
    const hrs = Math.floor(mins / 60);
    const remMins = mins % 60;
    return remMins > 0 ? `${hrs}h${remMins}m` : `${hrs}h`;
  }

  function durationLabel(ms) {
    const compact = formatCompactDuration(ms);
    if (!compact) return "";
    const tpl = _tr("用时 %s");
    return tpl.includes("%s") ? tpl.replace("%s", compact) : `${tpl} ${compact}`;
  }

  function resolveDurationMs(item, previousIso) {
    if (!item || item.type !== "agent") return null;
    const explicit = Number(item.durationMs || 0);
    if (Number.isFinite(explicit) && explicit > 0 && explicit < MAX_DURATION_MS) {
      return explicit;
    }
    const cur = parseDate(item.completedAt || item.timestamp);
    const prev = parseDate(previousIso);
    if (cur && prev) {
      const diff = cur.getTime() - prev.getTime();
      if (diff > 0 && diff <= FALLBACK_MAX_DURATION_MS) return diff;
    }
    return null;
  }

  function fullMenuHeader(iso, durationMs) {
    const d = parseDate(iso);
    if (!d) return "";
    const full = `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${formatHms(d)}`;
    const dur = durationLabel(durationMs);
    return dur ? `${full} · ${dur}` : full;
  }

  return {
    parseDate,
    dividerLabel,
    outlineLabel,
    railTimeLabel,
    formatCompactDuration,
    durationLabel,
    resolveDurationMs,
    fullMenuHeader,
  };
})();
if (typeof window !== "undefined") {
  window.MgyMessageTime = MgyMessageTime;
}

function formatElapsedDurationWeb(ms) {
  const secs = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(secs / 3600);
  const m = Math.floor((secs % 3600) / 60);
  const s = secs % 60;
  if (h > 0) return `${h}h ${m}m ${s}s`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

let _focusElapsedIntervalId = null;
function syncFocusElapsedTimers() {
  const els = document.querySelectorAll(".focus-elapsed-timer[data-started-at]");
  if (!els.length) {
    if (_focusElapsedIntervalId) {
      clearInterval(_focusElapsedIntervalId);
      _focusElapsedIntervalId = null;
    }
    return;
  }
  const updateAll = () => {
    if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
    const nodes = document.querySelectorAll(".focus-elapsed-timer[data-started-at]");
    if (!nodes.length) {
      if (_focusElapsedIntervalId) {
        clearInterval(_focusElapsedIntervalId);
        _focusElapsedIntervalId = null;
      }
      return;
    }
    const now = Date.now();
    nodes.forEach(el => {
      const ts = Number(el.getAttribute("data-started-at"));
      if (Number.isFinite(ts) && ts > 0) {
        el.textContent = formatElapsedDurationWeb(now - ts);
      }
    });
  };
  updateAll();
  if (!_focusElapsedIntervalId) {
    _focusElapsedIntervalId = setInterval(updateAll, 1000);
  }
}

function getDesktopUiLangWeb() {
  if (window.I18n?.isZhHant?.()) return "zh-Hant";
  if (window.I18n?.isZhHans?.()) return "zh";
  if (window.I18n?.isJa?.()) return "ja";
  if (window.I18n?.isTr?.()) return "tr";
  if (window.I18n?.isVi?.()) return "vi";
  if (window.I18n?.isKo?.()) return "ko";
  if (window.I18n?.isPtBR?.()) return "pt-BR";
  if (window.I18n?.isRu?.()) return "ru";
  if (window.I18n?.isEs?.()) return "es";
  if (window.I18n?.isDe?.()) return "de";
  if (window.I18n?.isFr?.()) return "fr";
  if (window.I18n?.isId?.()) return "id";
  if (window.I18n?.isTh?.()) return "th";
  if (window.I18n?.isIt?.()) return "it";
  if (window.I18n?.isPl?.()) return "pl";
  if (window.I18n?.isAr?.()) return "ar";
  if (window.I18n?.isUk?.()) return "uk";
  if (window.I18n?.isHe?.()) return "he";
  if (window.I18n?.isMs?.()) return "ms";
  return "en";
}

function plPluralWeb(n, one, few, many) {
  const abs = Math.abs(Math.floor(Number(n) || 0));
  if (abs === 1) return one;
  const mod10 = abs % 10;
  const mod100 = abs % 100;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
  return many;
}

function arPluralWeb(n, zero, one, two, few, many, other) {
  if (window.I18n && typeof window.I18n.arabicPlural === "function") {
    return window.I18n.arabicPlural(n, zero, one, two, few, many, other);
  }
  const abs = Math.abs(Math.floor(Number(n) || 0));
  if (abs === 0) return zero;
  if (abs === 1) return one;
  if (abs === 2) return two;
  const mod100 = abs % 100;
  if (mod100 >= 3 && mod100 <= 10) return few;
  if (mod100 >= 11 && mod100 <= 99) return many;
  return other;
}

function ukPluralWeb(n, one, few, many) {
  if (window.I18n && typeof window.I18n.ukrainianPlural === "function") {
    return window.I18n.ukrainianPlural(n, one, few, many);
  }
  const abs = Math.abs(Math.floor(Number(n) || 0));
  const mod10 = abs % 10;
  const mod100 = abs % 100;
  if (mod10 === 1 && mod100 !== 11) return one;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
  return many;
}

function hePluralWeb(n, one, two, other) {
  if (window.I18n && typeof window.I18n.hebrewPlural === "function") {
    return window.I18n.hebrewPlural(n, one, two, other);
  }
  const abs = Math.abs(Math.floor(Number(n) || 0));
  if (abs === 1) return one;
  if (abs === 2) return two;
  return other;
}

function shortThinkingDurationWeb(raw, lang) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return "";
  if (trimmed.endsWith("s") && !trimmed.endsWith("ms") && !trimmed.includes("m")) {
    const secs = Number(trimmed.slice(0, -1).trim());
    if (Number.isFinite(secs)) {
      const total = Math.max(1, Math.floor(secs));
      const isRu = lang === "ru";
      const isUk = lang === "uk";
      if (total >= 60) {
        const m = Math.floor(total / 60);
        const s = total % 60;
        if (isRu) return s > 0 ? `${m} мин ${s} с` : `${m} мин`;
        if (isUk) return s > 0 ? `${m} хв ${s} с` : `${m} хв`;
        return s > 0 ? `${m}m ${s}s` : `${m}m`;
      }
      return (isRu || isUk) ? `${total} с` : `${total}s`;
    }
  }
  return trimmed;
}

function formatThinkingTitleWeb(duration, isRunning) {
  const lang = getDesktopUiLangWeb();
  if (isRunning) {
    if (lang === "tr") return "Düşünüyor...";
    if (lang === "vi") return "Đang suy luận...";
    if (lang === "ko") return "생각 중...";
    if (lang === "pt-BR") return "Pensando...";
    if (lang === "ru") return "Думает...";
    if (lang === "es") return "Pensando...";
    if (lang === "de") return "Denkt nach...";
    if (lang === "fr") return "Réflexion...";
    if (lang === "id") return "Berpikir...";
    if (lang === "th") return "กำลังคิด...";
    if (lang === "it") return "Riflessione...";
    if (lang === "pl") return "Myślenie...";
    if (lang === "ar") return "جارٍ التفكير...";
    if (lang === "uk") return "Міркує...";
    if (lang === "he") return "חושב...";
    if (lang === "ms") return "Sedang berfikir...";
    return lang === "en" ? "Thinking..." : "思考中...";
  }
  const dur = shortThinkingDurationWeb(duration, lang);
  if (dur) {
    if (lang === "zh" || lang === "zh-Hant") return `已思考 ${dur}`;
    if (lang === "ja") return `${dur} 思考`;
    if (lang === "tr") return `${dur} düşündü`;
    if (lang === "vi") return `Đã suy luận ${dur}`;
    if (lang === "ko") return `${dur} 동안 생각함`;
    if (lang === "pt-BR") return `Pensou por ${dur}`;
    if (lang === "ru") return `Думал ${dur}`;
    if (lang === "es") return `Pensó durante ${dur}`;
    if (lang === "de") return `Dachte ${dur} nach`;
    if (lang === "fr") return `A réfléchi ${dur}`;
    if (lang === "id") return `Berpikir ${dur}`;
    if (lang === "th") return `คิดนาน ${dur}`;
    if (lang === "it") return `Ha riflettuto per ${dur}`;
    if (lang === "pl") return `Myślenie: ${dur}`;
    if (lang === "ar") return `فكّر لمدة ${dur}`;
    if (lang === "uk") return `Міркував ${dur}`;
    if (lang === "he") return `חשב במשך ${dur}`;
    if (lang === "ms") return `Berfikir selama ${dur}`;
    return `Thought for ${dur}`;
  }
  if (lang === "zh-Hant") return "思考過程";
  if (lang === "zh") return "思考过程";
  if (lang === "ja") return "思考プロセス";
  if (lang === "tr") return "Düşünce Süreci";
  if (lang === "vi") return "Quá trình suy luận";
  if (lang === "ko") return "사고 과정";
  if (lang === "pt-BR") return "Processo de raciocínio";
  if (lang === "ru") return "Ход размышлений";
  if (lang === "es") return "Proceso de pensamiento";
  if (lang === "de") return "Denkprozess";
  if (lang === "fr") return "Réflexion";
  if (lang === "id") return "Proses berpikir";
  if (lang === "th") return "กระบวนการคิด";
  if (lang === "it") return "Processo di pensiero";
  if (lang === "pl") return "Proces myślenia";
  if (lang === "ar") return "مسار التفكير";
  if (lang === "uk") return "Хід міркувань";
  if (lang === "he") return "תהליך חשיבה";
  if (lang === "ms") return "Proses Pemikiran";
  return "Thought Process";
}

function localizeDesktopPrefixWeb(raw) {
  const p = String(raw || "").trim();
  const lang = getDesktopUiLangWeb();
  if (!p || lang === "en") return p;
  const sel = (zhHans, zhHant, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) => {
    if (lang === "zh-Hant") return zhHant;
    if (lang === "zh") return zhHans;
    if (lang === "ja") return ja;
    if (lang === "tr") return tr;
    if (lang === "vi") return vi;
    if (lang === "ko") return ko;
    if (lang === "pt-BR") return ptBR;
    if (lang === "ru") return ru;
    if (lang === "es") return es;
    if (lang === "de") return de;
    if (lang === "fr") return fr;
    if (lang === "id") return id;
    if (lang === "th") return th;
    if (lang === "it") return it;
    if (lang === "pl") return pl;
    if (lang === "ar") return ar;
    if (lang === "uk") return uk;
    if (lang === "he") return he;
    if (lang === "ms") return ms;
    return p;
  };
  switch (p.toLowerCase()) {
    case "analyzed": return sel("已分析", "已分析", "分析済み", "İncelendi", "Đã phân tích", "분석 완료", "Analisado", "Проанализировано", "Analizado", "Analysiert", "Analysé", "Dianalisis", "วิเคราะห์แล้ว", "Analizzato", "Przeanalizowano", "تم التحليل", "Проаналізовано", "נותח", "Dianalisis");
    case "analyzing": return sel("正在分析", "正在分析", "分析中", "İnceleniyor", "Đang phân tích", "분석 중", "Analisando", "Анализ", "Analizando", "Analysiert", "Analyse de", "Menganalisis", "กำลังวิเคราะห์", "Analisi di", "Analizowanie", "جارٍ التحليل", "Аналіз", "מנתח", "Menganalisis");
    case "read": return sel("已读取", "已讀取", "読み取り済み", "Okundu", "Đã đọc", "읽기 완료", "Lido", "Прочитано", "Leído", "Gelesen", "Lu", "Dibaca", "อ่านแล้ว", "Letto", "Odczytano", "تمت القراءة", "Прочитано", "נקרא", "Dibaca");
    case "reading": return sel("正在读取", "正在讀取", "読み取り中", "Okunuyor", "Đang đọc", "읽는 중", "Lendo", "Чтение", "Leyendo", "Liest", "Lecture de", "Membaca", "กำลังอ่าน", "Lettura di", "Odczytywanie", "جارٍ القراءة", "Читання", "קורא", "Membaca");
    case "edited": return sel("已编辑", "已編輯", "編集済み", "Düzenlendi", "Đã chỉnh sửa", "편집 완료", "Editado", "Изменено", "Editado", "Bearbeitet", "Modifié", "Diedit", "แก้ไขแล้ว", "Modificato", "Edytowano", "تم التعديل", "Змінено", "נערך", "Disunting");
    case "editing": return sel("正在编辑", "正在編輯", "編集中", "Düzenleniyor", "Đang chỉnh sửa", "편집 중", "Editando", "Редактирование", "Editando", "Bearbeitet", "Modification de", "Mengedit", "กำลังแก้ไข", "Modifica di", "Edytowanie", "جارٍ التعديل", "Редагування", "עורך", "Menyunting");
    case "created": return sel("已创建", "已建立", "作成済み", "Oluşturuldu", "Đã tạo", "생성 완료", "Criado", "Создано", "Creado", "Erstellt", "Créé", "Dibuat", "สร้างแล้ว", "Creato", "Utworzono", "تم الإنشاء", "Створено", "נוצר", "Dicipta");
    case "creating": return sel("正在创建", "正在建立", "作成中", "Oluşturuluyor", "Đang tạo", "생성 중", "Criando", "Создание", "Creando", "Erstellt", "Création de", "Membuat", "กำลังสร้าง", "Creazione di", "Tworzenie", "جارٍ الإنشاء", "Створення", "יוצר", "Mencipta");
    case "deleted": return sel("已删除", "已刪除", "削除済み", "Silindi", "Đã xóa", "삭제 완료", "Excluído", "Удалено", "Eliminado", "Gelöscht", "Supprimé", "Dihapus", "ลบแล้ว", "Eliminato", "Usunięto", "تم الحذف", "Видалено", "נמחק", "Dipadam");
    case "deleting": return sel("正在删除", "正在刪除", "削除中", "Siliniyor", "Đang xóa", "삭제 중", "Excluindo", "Удаление", "Eliminando", "Löscht", "Suppression de", "Menghapus", "กำลังลบ", "Eliminazione di", "Usuwanie", "جارٍ الحذف", "Видалення", "מוחק", "Memadam");
    case "ran": return sel("已运行", "已執行", "実行済み", "Çalıştırıldı", "Đã chạy", "실행 완료", "Executado", "Выполнено", "Ejecutado", "Ausgeführt", "Exécuté", "Dijalankan", "รันแล้ว", "Eseguito", "Uruchomiono", "تم التشغيل", "Виконано", "הורץ", "Dijalankan");
    case "running": return sel("正在运行", "正在執行", "実行中", "Çalıştırılıyor", "Đang chạy", "실행 중", "Executando", "Выполнение", "Ejecutando", "Wird ausgeführt", "Exécution de", "Menjalankan", "กำลังรัน", "Esecuzione di", "Uruchamianie", "جارٍ التشغيل", "Виконання", "מריץ", "Menjalankan");
    case "run": return sel("运行", "執行", "実行", "Çalıştır", "Chạy", "실행", "Executar", "Запуск", "Ejecutar", "Ausführen", "Exécuter", "Jalankan", "รัน", "Esegui", "Uruchom", "تشغيل", "Запуск", "הרץ", "Jalankan");
    case "searched": return sel("已搜索", "已搜尋", "検索済み", "Arandı", "Đã tìm kiếm", "검색 완료", "Pesquisado", "Найдено", "Buscado", "Gesucht", "Recherché", "Dicari", "ค้นหาแล้ว", "Cercato", "Wyszukano", "تم البحث", "Знайдено", "חיפש", "Dicari");
    case "searching": return sel("正在搜索", "正在搜尋", "検索中", "Aranıyor", "Đang tìm kiếm", "검색 중", "Pesquisando", "Поиск", "Buscando", "Sucht", "Recherche de", "Mencari", "กำลังค้นหา", "Ricerca di", "Wyszukiwanie", "جارٍ البحث", "Пошук", "מחפש", "Mencari");
    case "listed": return sel("已浏览", "已瀏覽", "一覧取得済み", "Listelendi", "Đã liệt kê", "목록 조회 완료", "Listado", "Просмотрено", "Listado", "Aufgelistet", "Listé", "Ditampilkan", "แสดงรายการแล้ว", "Elencato", "Wylistowano", "تم العرض", "Переглянуто", "הוצג", "Disenaraikan");
    case "listing": return sel("正在浏览", "正在瀏覽", "一覧取得中", "Listeleniyor", "Đang liệt kê", "목록 조회 중", "Listando", "Просмотр", "Listando", "Listet auf", "Listage de", "Menampilkan", "กำลังแสดงรายการ", "Elenco di", "Listowanie", "جارٍ العرض", "Перегляд", "מציג", "Menyenaraikan");
    case "rejected": return sel("已拒绝", "已拒絕", "拒否済み", "Reddedildi", "Đã từ chối", "거부됨", "Rejeitado", "Отклонено", "Rechazado", "Abgelehnt", "Refusé", "Ditolak", "ปฏิเสธแล้ว", "Rifiutato", "Odrzucono", "مرفوض", "Відхилено", "נדחה", "Ditolak");
    case "canceled": return sel("已取消", "已取消", "キャンセル済み", "İptal edildi", "Đã hủy", "취소됨", "Cancelado", "Отменено", "Cancelado", "Abgebrochen", "Annulé", "Dibatalkan", "ยกเลิกแล้ว", "Annullato", "Anulowano", "ملغى", "Скасовано", "בוטל", "Dibatalkan");
    case "interrupted": return sel("已中断", "已中斷", "中断", "Kesildi", "Đã gián đoạn", "중단됨", "Interrompido", "Прервано", "Interrumpido", "Unterbrochen", "Interrompu", "Terputus", "หยุดชะงัก", "Interrotto", "Przerwano", "تمت المقاطعة", "Перервано", "נקטע", "Terganggu");
    case "errored": return sel("执行出错", "執行出錯", "エラー", "Hata", "Lỗi", "오류", "Erro", "Ошибка", "Error", "Fehler", "Erreur", "Error", "ผิดพลาด", "Errore", "Błąd", "خطأ", "Помилка", "שגיאה", "Ralat");
    case "canceled edit to": return sel("已取消编辑", "已取消編輯", "編集キャンセル", "Düzenleme iptal", "Đã hủy chỉnh sửa", "편집 취소됨", "Edição cancelada de", "Отменена правка", "Edición cancelada de", "Bearbeitung abgebrochen:", "Modification annulée :", "Edit dibatalkan:", "ยกเลิกการแก้ไข", "Modifica annullata:", "Anulowano edycję:", "تم إلغاء تعديل:", "Скасовано редагування:", "בוטלה עריכה של:", "Suntingan dibatalkan:");
    case "canceled creation of": return sel("已取消创建", "已取消建立", "作成キャンセル", "Oluşturma iptal", "Đã hủy tạo", "생성 취소됨", "Criação cancelada de", "Отменено создание", "Creación cancelada de", "Erstellung abgebrochen:", "Création annulée :", "Pembuatan dibatalkan:", "ยกเลิกการสร้าง", "Creazione annullata:", "Anulowano tworzenie:", "تم إلغاء إنشاء:", "Скасовано створення:", "בוטלה יצירה של:", "Penciptaan dibatalkan:");
    case "canceled deletion of": return sel("已取消删除", "已取消刪除", "削除キャンセル", "Silme iptal", "Đã hủy xóa", "삭제 취소됨", "Exclusão cancelada de", "Отменено удаление", "Eliminación cancelada de", "Löschung abgebrochen:", "Suppression annulée :", "Penghapusan dibatalkan:", "ยกเลิกการลบ", "Eliminazione annullata:", "Anulowano usuwanie:", "تم إلغاء حذف:", "Скасовано видалення:", "בוטלה מחיקה של:", "Pemadaman dibatalkan:");
    default: return p;
  }
}

const GENERIC_CMD_NOISE_RE = /^(running|run|execute|executing)?\s*(a\s*)?(shell\s*|bash\s*|terminal\s*)?command(s)?$/i;

function isGenericCmdNoiseWeb(s) {
  const t = String(s || "").trim();
  return !t || GENERIC_CMD_NOISE_RE.test(t);
}

function basenameOfUriWeb(raw) {
  if (!raw) return "";
  let s = String(raw).trim().replace(/^"|"$/g, "");
  s = s.replace(/^file:\/\//i, "").split("#")[0].split("?")[0].replace(/[/\\]+$/, "");
  try { s = decodeURIComponent(s); } catch {}
  return s.split(/[/\\]/).pop() || s;
}

function normalizeFileUriWeb(raw) {
  if (!raw) return "";
  const s = String(raw).trim().replace(/^"|"$/g, "");
  if (!s) return "";
  if (/^file:\/\//i.test(s)) return s;
  if (s.startsWith("/")) return `file://${s}`;
  return s;
}

function lineRangeSuffixWeb(startLine, endLine) {
  const s = Number(startLine) || 0;
  const e = Number(endLine) || 0;
  if (s > 0 && e > 0 && e !== s) return `#L${s}-${e}`;
  if (s > 0) return `#L${s}`;
  if (e > 0) return `#L1-${e}`;
  return "";
}

function truncateTailOutputWeb(raw, existingAbove = 0, maxLines = 80, maxChars = 4096) {
  if (!raw) return { output: "", numLinesAbove: existingAbove };
  let lines = String(raw).replace(/\r\n/g, "\n").split("\n");
  let extra = 0;
  if (lines.length > maxLines) {
    extra = lines.length - maxLines;
    lines = lines.slice(extra);
  }
  let out = lines.join("\n");
  if (out.length > maxChars) {
    const cut = out.length - maxChars;
    const nl = out.indexOf("\n", cut);
    if (nl >= 0 && nl + 1 < out.length) {
      extra += (out.slice(0, nl + 1).match(/\n/g) || []).length;
      out = out.slice(nl + 1);
    } else {
      out = out.slice(cut);
    }
  }
  return { output: out, numLinesAbove: existingAbove + extra };
}

function parseStepArgsWeb(s) {
  const args = {};
  if (s?.generic?.args && typeof s.generic.args === "object") {
    for (const [k, v] of Object.entries(s.generic.args)) {
      if (typeof v === "string") {
        try { args[k] = JSON.parse(v); } catch { args[k] = v; }
      } else {
        args[k] = v;
      }
    }
  }
  const rawJson = s?.metadata?.toolCall?.argumentsJson || s?.toolCall?.argumentsJson || "";
  if (typeof rawJson === "string" && rawJson.trim().startsWith("{")) {
    try {
      const parsed = JSON.parse(rawJson);
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
        for (const [k, v] of Object.entries(parsed)) {
          if (!(k in args)) args[k] = v;
        }
      }
    } catch {}
  }
  return args;
}

function argStrWeb(args, ...keys) {
  for (const k of keys) {
    const v = args?.[k];
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  return "";
}

function argIntWeb(args, ...keys) {
  for (const k of keys) {
    const n = Number(args?.[k]);
    if (Number.isFinite(n) && n > 0) return Math.floor(n);
  }
  return 0;
}

const _parsedToolStepMemo = typeof WeakMap === "function" ? new WeakMap() : null;

function parseDesktopToolStepWeb(s, idx) {
  if (_parsedToolStepMemo && s && typeof s === "object") {
    const cached = _parsedToolStepMemo.get(s);
    if (cached && cached.idx === idx) {
      return cached.value;
    }
    const parsed = _parseDesktopToolStepWebUncached(s, idx);
    _parsedToolStepMemo.set(s, { idx, value: parsed });
    return parsed;
  }
  return _parseDesktopToolStepWebUncached(s, idx);
}

function _parseDesktopToolStepWebUncached(s, idx) {
  const type = s?.type || "";
  if (type === "CORTEX_STEP_TYPE_CHECKPOINT" || type === "CORTEX_STEP_TYPE_EPHEMERAL_MESSAGE") {
    return null;
  }
  const ri = s?.generic?.result?.stepRenderInfo || null;
  if (ri?.hidden) return null;

  const toolName = extractToolNameFromRawStep(s) || type.replace("CORTEX_STEP_TYPE_", "").toLowerCase();
  const lower = toolName.toLowerCase();
  const stRaw = s?.status || "";
  const isRunning = stRaw === "CORTEX_STEP_STATUS_RUNNING" || stRaw === "CORTEX_STEP_STATUS_PENDING" || stRaw === "CORTEX_STEP_STATUS_GENERATING";
  const status = s?.runCommand?.userRejected
    ? "rejected"
    : isRunning
      ? "running"
      : stRaw === "CORTEX_STEP_STATUS_WAITING"
        ? "waiting"
        : stRaw === "CORTEX_STEP_STATUS_CANCELED"
          ? "canceled"
          : stRaw === "CORTEX_STEP_STATUS_INTERRUPTED"
            ? "interrupted"
            : (stRaw === "CORTEX_STEP_STATUS_ERROR" || s?.error?.shortError || s?.errorMessage?.error?.shortError)
              ? "error"
              : "done";

  const args = parseStepArgsWeb(s);
  const metaAction = (s?.metadata?.toolAction || s?.toolCall?.toolAction || argStrWeb(args, "toolAction") || "").trim();
  const metaSummary = (s?.metadata?.toolSummary || s?.toolCall?.toolSummary || argStrWeb(args, "toolSummary") || "").trim();
  const metaLabel = isRunning ? (metaAction || metaSummary) : (metaSummary || metaAction);
  const errorText = (s?.errorMessage?.error?.userErrorMessage || s?.errorMessage?.error?.shortError || s?.error?.userErrorMessage || s?.error?.shortError || "").trim();

  const item = {
    stepIndex: idx,
    name: toolName,
    status,
    kind: "other",
    prefix: "",
    title: "",
    fileUri: "",
    fileName: "",
    startLine: 0,
    endLine: 0,
    additions: 0,
    deletions: 0,
    hasDiffStats: false,
    numResults: 0,
    command: "",
    cwd: "",
    output: "",
    numLinesAbove: 0,
    exitCode: null,
    markdown: "",
    errorText,
    isArtifact: false,
    raw: s
  };

  if (ri) {
    let prefix = String(ri.titlePrefix || "").trim();
    if (status === "rejected") prefix = "Rejected";
    else if (status === "canceled") prefix = "Canceled";
    else if (status === "interrupted") prefix = "Interrupted";
    else if (status === "done" && prefix.toLowerCase() === "running") prefix = "Ran";
    item.prefix = prefix;

    const textParts = [];
    let hasFileDiff = false;
    let hasFileRef = false;
    for (const tp of (ri.titleParts || [])) {
      if (tp.text && String(tp.text).trim()) textParts.push(String(tp.text).trim());
      if (tp.file?.uri) {
        hasFileRef = true;
        if (!item.fileUri) {
          item.fileUri = normalizeFileUriWeb(tp.file.uri);
          item.fileName = basenameOfUriWeb(tp.file.uri);
          item.startLine = Number(tp.file.startLine) || 0;
          item.endLine = Number(tp.file.endLine) || 0;
          item.isArtifact = /\/brain\/|\.gemini\/antigravity\/brain/i.test(item.fileUri);
        } else {
          textParts.push(basenameOfUriWeb(tp.file.uri) + lineRangeSuffixWeb(tp.file.startLine, tp.file.endLine));
        }
      }
      if (tp.fileDiff?.uri) {
        hasFileDiff = true;
        if (!item.fileUri) {
          item.fileUri = normalizeFileUriWeb(tp.fileDiff.uri);
          item.fileName = basenameOfUriWeb(tp.fileDiff.uri);
          item.isArtifact = /\/brain\/|\.gemini\/antigravity\/brain/i.test(item.fileUri);
        }
        if (tp.fileDiff.diffStats) {
          item.additions = Number(tp.fileDiff.diffStats.additions) || 0;
          item.deletions = Number(tp.fileDiff.diffStats.deletions) || 0;
          item.hasDiffStats = true;
        }
      }
      if (tp.badge?.label) textParts.push(String(tp.badge.label).trim());
    }
    item.title = textParts.length > 0 ? textParts.join(" ") : String(ri.title || "").trim();

    let hasTerminal = false;
    const mdParts = [];
    for (const cb of (ri.contentBlocks || [])) {
      if (cb.terminal) {
        hasTerminal = true;
        if (!item.command && cb.terminal.command) item.command = String(cb.terminal.command).trim();
        if (!item.cwd && cb.terminal.cwd) item.cwd = basenameOfUriWeb(cb.terminal.cwd);
        if (cb.terminal.exitCode !== undefined && cb.terminal.exitCode !== null) item.exitCode = Number(cb.terminal.exitCode);
        if (cb.terminal.output || cb.terminal.numLinesAbove) {
          const t = truncateTailOutputWeb(cb.terminal.output || "", Number(cb.terminal.numLinesAbove) || 0);
          item.output = t.output;
          item.numLinesAbove = t.numLinesAbove;
        }
      }
      if (cb.markdown && String(cb.markdown).trim()) mdParts.push(String(cb.markdown).trim());
    }
    if (mdParts.length > 0) item.markdown = mdParts.join("\n\n").slice(0, 4096);
    else if (ri.markdown && String(ri.markdown).trim()) item.markdown = String(ri.markdown).trim().slice(0, 4096);

    const agg = String(ri.aggregationKey || "").toLowerCase();
    if (hasFileDiff || agg === "edits" || ["edit_file", "write_file", "write_to_file", "replace_file_content", "multi_replace_file_content", "delete_file"].includes(lower)) {
      item.kind = "edit";
    } else if (hasTerminal || agg === "terminal" || lower === "run_command" || lower === "shell_command") {
      item.kind = "terminal";
      if (!item.command) item.command = (s?.runCommand?.commandLine || argStrWeb(args, "CommandLine", "commandLine", "command") || "").trim();
      if (!item.cwd) item.cwd = basenameOfUriWeb(s?.runCommand?.cwd || argStrWeb(args, "Cwd", "cwd"));
      if (isGenericCmdNoiseWeb(item.title)) item.title = isGenericCmdNoiseWeb(metaLabel) ? "" : metaLabel;
    } else if (agg === "folders" || lower === "list_dir" || lower === "list_directory") {
      item.kind = "list";
    } else if (hasFileRef || agg === "files" || lower === "read_file" || lower === "view_file") {
      item.kind = "read";
    } else if (/search|grep|find/i.test(lower)) {
      item.kind = "search";
    } else if (lower.startsWith("mcp_") || lower === "call_mcp_tool" || lower === "mcp_tool") {
      item.kind = "mcp";
    }
    if (!item.title && !item.fileName && !item.command && metaLabel) item.title = metaLabel;
    return item;
  }

  if (s?.runCommand || type === "CORTEX_STEP_TYPE_RUN_COMMAND" || ["run_command", "shell_command", "command", "command_status"].includes(lower)) {
    item.kind = "terminal";
    const rc = s?.runCommand || {};
    item.command = (rc.commandLine || rc.proposedCommandLine || argStrWeb(args, "CommandLine", "commandLine", "command") || s?.taskDetails?.description || "").trim();
    item.cwd = basenameOfUriWeb(rc.cwd || argStrWeb(args, "Cwd", "cwd"));
    if (rc.exitCode !== undefined && rc.exitCode !== null) item.exitCode = Number(rc.exitCode);
    const outObj = rc.combinedOutput || rc.stdoutOutput || rc.stderrOutput;
    const rawOut = outObj ? (outObj.full || outObj.truncated || "") : (rc.stdoutBuffer || rc.stderrBuffer || "");
    const rawAbove = outObj ? (Number(outObj.numLinesAbove) || 0) : (Number(rc.stdoutLinesAbove || rc.stderrLinesAbove) || 0);
    if (rawOut || rawAbove > 0) {
      const t = truncateTailOutputWeb(rawOut, rawAbove);
      item.output = t.output;
      item.numLinesAbove = t.numLinesAbove;
    }
    if (!isGenericCmdNoiseWeb(metaLabel)) item.title = metaLabel;
    item.prefix = status === "rejected" ? "Rejected"
      : status === "canceled" ? "Canceled"
      : status === "interrupted" ? "Interrupted"
      : status === "error" ? "Errored"
      : status === "waiting" ? "Run"
      : status === "running" ? "Running" : "Ran";
    if (item.title && item.title.toLowerCase().startsWith(item.prefix.toLowerCase() + " ")) {
      item.prefix = "";
    }
    return item;
  }

  if (s?.viewFile || type === "CORTEX_STEP_TYPE_VIEW_FILE" || lower === "view_file" || lower === "read_file") {
    item.kind = "read";
    item.prefix = isRunning ? "Analyzing" : "Analyzed";
    const rawPath = s?.viewFile?.absolutePathUri || argStrWeb(args, "Path", "AbsolutePath", "path", "absolutePathUri", "TargetFile");
    if (rawPath) {
      item.fileUri = normalizeFileUriWeb(rawPath);
      item.fileName = basenameOfUriWeb(rawPath);
      item.startLine = Number(s?.viewFile?.startLine) || argIntWeb(args, "StartLine", "start_line", "startLine");
      item.endLine = Number(s?.viewFile?.endLine) || argIntWeb(args, "EndLine", "end_line", "endLine");
      item.isArtifact = /\/brain\/|\.gemini\/antigravity\/brain/i.test(item.fileUri);
    } else if (metaLabel) {
      item.title = metaLabel;
    }
    return item;
  }

  if (s?.codeAction || type === "CORTEX_STEP_TYPE_CODE_ACTION" || ["edit_file", "write_file", "write_to_file", "replace_file_content", "multi_replace_file_content", "create_file", "delete_file"].includes(lower)) {
    item.kind = "edit";
    const ca = s?.codeAction || {};
    let isCreate = false;
    let isDelete = lower === "delete_file";
    let rawPath = ca.actionResult?.edit?.absoluteUri || ca.actionResult?.absoluteUri || "";
    if (ca.actionResult?.edit?.createFile) isCreate = true;
    if (ca.actionSpec?.deleteFile) {
      isDelete = true;
      rawPath = rawPath || ca.actionSpec.deleteFile.path?.absoluteUri || ca.actionSpec.deleteFile.path?.absoluteURI || "";
    } else if (ca.actionSpec?.createFile) {
      if (!ca.actionSpec.createFile.overwrite) isCreate = true;
      rawPath = rawPath || ca.actionSpec.createFile.path?.absoluteUri || ca.actionSpec.createFile.path?.absoluteURI || "";
    } else if (ca.actionSpec?.editFile) {
      rawPath = rawPath || ca.actionSpec.editFile.path?.absoluteUri || ca.actionSpec.editFile.path?.absoluteURI || "";
    }
    if (!rawPath) rawPath = argStrWeb(args, "Path", "TargetFile", "targetFile", "AbsolutePath", "path");
    if ((lower === "write_file" || lower === "write_to_file" || lower === "create_file") && !args.Overwrite && !args.overwrite) {
      isCreate = true;
    }
    item.prefix = isDelete ? (isRunning ? "Deleting" : "Deleted")
      : isCreate ? (isRunning ? "Creating" : "Created")
      : (isRunning ? "Editing" : "Edited");
    if (ca.diffStats) {
      item.additions = Number(ca.diffStats.additions) || 0;
      item.deletions = Number(ca.diffStats.deletions) || 0;
      item.hasDiffStats = true;
    }
    if (rawPath) {
      item.fileUri = normalizeFileUriWeb(rawPath);
      item.fileName = basenameOfUriWeb(rawPath);
      item.isArtifact = Boolean(ca.isArtifactFile) || /\/brain\/|\.gemini\/antigravity\/brain/i.test(item.fileUri);
    } else if (metaLabel) {
      item.title = metaLabel;
    }
    return item;
  }

  if (s?.listDirectory || type === "CORTEX_STEP_TYPE_LIST_DIRECTORY" || lower === "list_dir" || lower === "list_directory") {
    item.kind = "list";
    item.prefix = isRunning ? "Analyzing" : "Analyzed";
    const rawPath = s?.listDirectory?.directoryPathUri || argStrWeb(args, "DirectoryPath", "Path", "directoryPathUri", "path");
    if (rawPath) {
      item.fileUri = normalizeFileUriWeb(rawPath);
      item.fileName = basenameOfUriWeb(rawPath);
    } else if (metaLabel) {
      item.title = metaLabel;
    }
    return item;
  }

  if (s?.grepSearch || s?.codeSearch || s?.find || s?.searchWeb || /search|grep|find/i.test(lower)) {
    item.kind = "search";
    item.prefix = isRunning ? "Searching" : "Searched";
    if (s?.grepSearch) {
      item.title = (s.grepSearch.query || "").trim();
      item.numResults = Number(s.grepSearch.totalResults) || 0;
    } else if (s?.codeSearch) {
      item.title = (s.codeSearch.query || "").trim();
    } else if (s?.find) {
      item.title = (s.find.pattern || "").trim();
      item.numResults = Number(s.find.totalResults) || 0;
    } else if (s?.searchWeb) {
      const q = (s.searchWeb.query || "").trim();
      const d = (s.searchWeb.domain || "").trim();
      item.title = d && q ? `${d} for "${q}"` : q ? `web for "${q}"` : "";
    } else {
      item.title = argStrWeb(args, "Query", "query", "Pattern", "pattern") || metaLabel;
    }
    return item;
  }

  if (s?.mcpTool || type === "CORTEX_STEP_TYPE_MCP_TOOL" || lower === "call_mcp_tool" || lower === "mcp_tool") {
    item.kind = "mcp";
    item.prefix = (s?.mcpTool?.serverName || argStrWeb(args, "ServerName", "serverName") || "MCP").trim();
    item.title = (s?.mcpTool?.toolName || argStrWeb(args, "ToolName", "toolName") || metaLabel).trim();
    return item;
  }

  item.title = metaLabel || (s?.taskBoundary?.taskName || "").trim();
  return item;
}

function formatDesktopCompletedSummaryWeb(item) {
  const lang = getDesktopUiLangWeb();
  const steps = item?.steps || [];
  const toolSteps = steps.filter(s => s.kind !== "thinking");
  if (toolSteps.length === 0) {
    const thinkSteps = steps.filter(s => s.kind === "thinking");
    const lastDur = [...thinkSteps].reverse().find(s => s.duration)?.duration || item?.thinkingDuration || "";
    if (thinkSteps.length > 0 || (item?.thinking || "").trim()) {
      return formatThinkingTitleWeb(lastDur, false);
    }
    return (lang === "zh" || lang === "zh-Hant") ? "已完成"
      : (lang === "ja" ? "完了"
        : (lang === "tr" ? "Tamamlandı"
          : (lang === "vi" ? "Xong"
            : (lang === "ko" ? "완료"
              : (lang === "pt-BR" ? "Concluído"
                : (lang === "ru" ? "Готово"
                  : (lang === "es" ? "Listo"
                    : (lang === "de" ? "Fertig"
                      : (lang === "fr" ? "Terminé"
                        : (lang === "id" ? "Selesai"
                          : (lang === "th" ? "เสร็จสิ้น"
                            : (lang === "it" ? "Fatto"
                              : (lang === "pl" ? "Gotowe"
                                : (lang === "ar" ? "تم"
                                  : (lang === "uk" ? "Готово"
                                    : (lang === "he" ? "בוצע"
                                      : (lang === "ms" ? "Selesai" : "Done")))))))))))))))));
  }

  let exploredCount = 0;
  const exploredFiles = new Set();
  let exploredFileCount = 0;
  let exploredArtifactCount = 0;
  let terminalCount = 0;
  let editCount = 0;
  const editFiles = new Set();
  let editFileCount = 0;
  let editArtifactCount = 0;

  for (const s of toolSteps) {
    if (s.status === "error") continue;
    if (s.kind === "terminal") {
      terminalCount++;
    } else if (s.kind === "edit") {
      editCount++;
      const k = (s.fileUri || s.fileName || "").trim();
      if (k) {
        if (!editFiles.has(k)) {
          editFiles.add(k);
          if (s.isArtifact) editArtifactCount++; else editFileCount++;
        }
      } else {
        editFileCount++;
      }
    } else {
      exploredCount++;
      if (s.kind === "read" || s.kind === "list") {
        const k = (s.fileUri || s.fileName || "").trim();
        if (k && !exploredFiles.has(k)) {
          exploredFiles.add(k);
          if (s.isArtifact) exploredArtifactCount++; else exploredFileCount++;
        }
      }
    }
  }

  const noun = (files, arts) => {
    if (lang === "zh-Hant") return files > 0 ? "檔案" : (arts > 0 ? "文件" : "");
    if (lang === "zh") return files > 0 ? "文件" : (arts > 0 ? "文档" : "");
    if (lang === "ja") return files > 0 ? "ファイル" : (arts > 0 ? "ドキュメント" : "");
    if (lang === "tr") return files > 0 ? "dosya" : (arts > 0 ? "artifact" : "");
    if (lang === "vi") return files > 0 ? "tệp" : (arts > 0 ? "tài liệu" : "");
    if (lang === "ko") return files > 0 ? "파일" : (arts > 0 ? "문서" : "");
    if (lang === "pt-BR") {
      if (files > 0) return (files + arts) === 1 ? "arquivo" : "arquivos";
      if (arts > 0) return arts === 1 ? "artefato" : "artefatos";
      return "";
    }
    if (lang === "ru") {
      if (files > 0) return (files + arts) === 1 ? "файл" : "файлы";
      if (arts > 0) return arts === 1 ? "артефакт" : "артефакты";
      return "";
    }
    if (lang === "es") {
      if (files > 0) return (files + arts) === 1 ? "archivo" : "archivos";
      if (arts > 0) return arts === 1 ? "artefacto" : "artefactos";
      return "";
    }
    if (lang === "de") {
      if (files > 0) return (files + arts) === 1 ? "Datei" : "Dateien";
      if (arts > 0) return arts === 1 ? "Artefakt" : "Artefakte";
      return "";
    }
    if (lang === "fr") {
      if (files > 0) return (files + arts) === 1 ? "un fichier" : "des fichiers";
      if (arts > 0) return arts === 1 ? "un artefact" : "des artefacts";
      return "";
    }
    if (lang === "id") {
      if (files > 0) return "file";
      if (arts > 0) return "artefak";
      return "";
    }
    if (lang === "th") {
      if (files > 0) return "ไฟล์";
      if (arts > 0) return "อาร์ติแฟกต์";
      return "";
    }
    if (lang === "it") {
      if (files > 0) return (files + arts) === 1 ? "un file" : "file";
      if (arts > 0) return arts === 1 ? "un artefatto" : "artefatti";
      return "";
    }
    if (lang === "pl") {
      if (files > 0) return (files + arts) === 1 ? "plik" : "pliki";
      if (arts > 0) return arts === 1 ? "artefakt" : "artefakty";
      return "";
    }
    if (lang === "ar") {
      if (files > 0) return (files + arts) === 1 ? "ملفًا" : "ملفات";
      if (arts > 0) return arts === 1 ? "مستندًا" : "مستندات";
      return "";
    }
    if (lang === "uk") {
      if (files > 0) return (files + arts) === 1 ? "файл" : "файли";
      if (arts > 0) return arts === 1 ? "артефакт" : "артефакти";
      return "";
    }
    if (lang === "he") {
      if (files > 0) return (files + arts) === 1 ? "קובץ" : "קבצים";
      if (arts > 0) return arts === 1 ? "תוצר" : "תוצרים";
      return "";
    }
    if (lang === "ms") {
      if (files > 0) return "fail";
      if (arts > 0) return "artifak";
      return "";
    }
    if (files > 0) return (files + arts) === 1 ? "file" : "files";
    if (arts > 0) return arts === 1 ? "artifact" : "artifacts";
    return "";
  };

  const parts = [];
  if (exploredCount > 0) {
    const n = noun(exploredFileCount, exploredArtifactCount);
    if (lang === "zh-Hant") parts.push(n ? `已瀏覽${n}` : "已探索");
    else if (lang === "zh") parts.push(n ? `已浏览${n}` : "已探索");
    else if (lang === "ja") parts.push(n ? `${n}を調査` : "調査済み");
    else if (lang === "tr") parts.push(n ? (n === "dosya" ? "Dosya incelendi" : "Artifact incelendi") : "İncelendi");
    else if (lang === "vi") parts.push(n ? `Đã duyệt ${n}` : "Đã khám phá");
    else if (lang === "ko") parts.push(n ? `${n} 탐색` : "탐색 완료");
    else if (lang === "pt-BR") parts.push(n ? `Explorou ${n}` : "Explorado");
    else if (lang === "ru") parts.push(n ? `Изучил ${n}` : "Изучено");
    else if (lang === "es") parts.push(n ? `Exploró ${n}` : "Explorado");
    else if (lang === "de") parts.push(n ? `${n} untersucht` : "Untersucht");
    else if (lang === "fr") parts.push(n ? `A exploré ${n}` : "Exploré");
    else if (lang === "id") parts.push(n ? `Menjelajahi ${n}` : "Dijelajahi");
    else if (lang === "th") parts.push(n ? `สำรวจ${n}แล้ว` : "สำรวจแล้ว");
    else if (lang === "it") parts.push(n ? `Esplorato ${n}` : "Esplorato");
    else if (lang === "pl") parts.push(n ? `Przejrzano ${n}` : "Przejrzano");
    else if (lang === "ar") parts.push(n ? `استكشف ${n}` : "تم الاستكشاف");
    else if (lang === "uk") parts.push(n ? `Досліджено ${n}` : "Досліджено");
    else if (lang === "he") parts.push(n ? ((exploredFileCount + exploredArtifactCount) === 1 ? `נסרק ${n}` : `נסרקו ${n}`) : "נסרק");
    else if (lang === "ms") parts.push(n ? `Meneroka ${n}` : "Diteroka");
    else parts.push(n ? `Explored ${n}` : "Explored");
  }
  if (terminalCount > 0) {
    if (lang === "zh-Hant") parts.push(parts.length === 0 ? "已執行命令" : "執行命令");
    else if (lang === "zh") parts.push(parts.length === 0 ? "已运行命令" : "运行命令");
    else if (lang === "ja") parts.push("コマンドを実行");
    else if (lang === "tr") parts.push(parts.length === 0 ? "Komut çalıştırıldı" : "komut çalıştırıldı");
    else if (lang === "vi") parts.push(parts.length === 0 ? "Đã chạy lệnh" : "chạy lệnh");
    else if (lang === "ko") parts.push("명령 실행");
    else if (lang === "pt-BR") parts.push(`${parts.length === 0 ? "Executou" : "executou"} ${terminalCount === 1 ? "comando" : "comandos"}`);
    else if (lang === "ru") parts.push(`${parts.length === 0 ? "Выполнил" : "выполнил"} ${terminalCount === 1 ? "команду" : "команды"}`);
    else if (lang === "es") parts.push(`${parts.length === 0 ? "Ejecutó" : "ejecutó"} ${terminalCount === 1 ? "comando" : "comandos"}`);
    else if (lang === "de") parts.push(`${terminalCount === 1 ? "Befehl" : "Befehle"} ausgeführt`);
    else if (lang === "fr") parts.push(`${parts.length === 0 ? "A exécuté" : "a exécuté"} ${terminalCount === 1 ? "une commande" : "des commandes"}`);
    else if (lang === "id") parts.push(`${parts.length === 0 ? "Menjalankan" : "menjalankan"} perintah`);
    else if (lang === "th") parts.push("รันคำสั่งแล้ว");
    else if (lang === "it") parts.push(`${parts.length === 0 ? "Eseguito" : "eseguito"} ${terminalCount === 1 ? "un comando" : "comandi"}`);
    else if (lang === "pl") parts.push(`${parts.length === 0 ? "Uruchomiono" : "uruchomiono"} ${terminalCount === 1 ? "polecenie" : "polecenia"}`);
    else if (lang === "ar") parts.push(terminalCount === 1 ? "نفّذ أمرًا" : "نفّذ أوامر");
    else if (lang === "uk") parts.push(`${parts.length === 0 ? "Виконано" : "виконано"} ${terminalCount === 1 ? "команду" : "команди"}`);
    else if (lang === "he") parts.push(terminalCount === 1 ? "הורצה פקודה" : "הורצו פקודות");
    else if (lang === "ms") parts.push(`${parts.length === 0 ? "Menjalankan" : "menjalankan"} perintah`);
    else parts.push(`${parts.length === 0 ? "Ran" : "ran"} ${terminalCount === 1 ? "command" : "commands"}`);
  }
  if (editCount > 0) {
    const n = noun(editFileCount, editArtifactCount);
    if (lang === "zh-Hant") {
      const v = parts.length === 0 ? "已編輯" : "編輯";
      parts.push(n ? `${v}${n}` : `${v}檔案`);
    } else if (lang === "zh") {
      const v = parts.length === 0 ? "已编辑" : "编辑";
      parts.push(n ? `${v}${n}` : `${v}文件`);
    } else if (lang === "ja") {
      parts.push(n ? `${n}を編集` : "ファイルを編集");
    } else if (lang === "tr") {
      const cap = parts.length === 0;
      parts.push(n ? `${cap ? (n === "dosya" ? "Dosya" : "Artifact") : n} düzenlendi` : (cap ? "Dosya düzenlendi" : "dosya düzenlendi"));
    } else if (lang === "vi") {
      const v = parts.length === 0 ? "Đã sửa" : "sửa";
      parts.push(n ? `${v} ${n}` : `${v} tệp`);
    } else if (lang === "ko") {
      parts.push(n ? `${n} 편집` : "파일 편집");
    } else if (lang === "pt-BR") {
      const v = parts.length === 0 ? "Editou" : "editou";
      parts.push(n ? `${v} ${n}` : `${v} arquivos`);
    } else if (lang === "ru") {
      const v = parts.length === 0 ? "Изменил" : "изменил";
      parts.push(n ? `${v} ${n}` : `${v} файлы`);
    } else if (lang === "es") {
      const v = parts.length === 0 ? "Editó" : "editó";
      parts.push(n ? `${v} ${n}` : `${v} archivos`);
    } else if (lang === "de") {
      parts.push(n ? `${n} bearbeitet` : "Dateien bearbeitet");
    } else if (lang === "fr") {
      const v = parts.length === 0 ? "A modifié" : "a modifié";
      parts.push(n ? `${v} ${n}` : `${v} des fichiers`);
    } else if (lang === "id") {
      const v = parts.length === 0 ? "Mengedit" : "mengedit";
      parts.push(n ? `${v} ${n}` : `${v} file`);
    } else if (lang === "th") {
      parts.push(n ? `แก้ไข${n}แล้ว` : "แก้ไขไฟล์แล้ว");
    } else if (lang === "it") {
      const v = parts.length === 0 ? "Modificato" : "modificato";
      parts.push(n ? `${v} ${n}` : `${v} file`);
    } else if (lang === "pl") {
      const v = parts.length === 0 ? "Edytowano" : "edytowano";
      parts.push(n ? `${v} ${n}` : `${v} pliki`);
    } else if (lang === "ar") {
      parts.push(n ? `عدّل ${n}` : "عدّل ملفات");
    } else if (lang === "uk") {
      const v = parts.length === 0 ? "Змінено" : "змінено";
      parts.push(n ? `${v} ${n}` : `${v} файли`);
    } else if (lang === "he") {
      parts.push(n ? ((editFileCount + editArtifactCount) === 1 ? `נערך ${n}` : `נערכו ${n}`) : "נערכו קבצים");
    } else if (lang === "ms") {
      const v = parts.length === 0 ? "Menyunting" : "menyunting";
      parts.push(n ? `${v} ${n}` : `${v} fail`);
    } else {
      const v = parts.length === 0 ? "Edited" : "edited";
      parts.push(n ? `${v} ${n}` : `${v} files`);
    }
  }

  if (parts.length > 0) {
    return parts.join((lang === "zh" || lang === "zh-Hant") ? "、" : (lang === "ja" ? "・" : (lang === "ar" ? "، " : ", ")));
  }
  if (lang === "zh-Hant") return `已完成 ${toolSteps.length} 項操作`;
  if (lang === "zh") return `已完成 ${toolSteps.length} 项操作`;
  if (lang === "ja") return `${toolSteps.length} 件の操作を完了`;
  if (lang === "tr") return `${toolSteps.length} işlem tamamlandı`;
  if (lang === "vi") return `Đã hoàn thành ${toolSteps.length} thao tác`;
  if (lang === "ko") return `${toolSteps.length}개 작업 완료`;
  if (lang === "pt-BR") return toolSteps.length === 1 ? "1 ação concluída" : `${toolSteps.length} ações concluídas`;
  if (lang === "ru") return `Выполнено действий: ${toolSteps.length}`;
  if (lang === "es") return toolSteps.length === 1 ? "1 acción completada" : `${toolSteps.length} acciones completadas`;
  if (lang === "de") return toolSteps.length === 1 ? "1 Aktion abgeschlossen" : `${toolSteps.length} Aktionen abgeschlossen`;
  if (lang === "fr") return toolSteps.length === 1 ? "1 action effectuée" : `${toolSteps.length} actions effectuées`;
  if (lang === "id") return `${toolSteps.length} tindakan selesai`;
  if (lang === "th") return `ดำเนินการครบ ${toolSteps.length} รายการ`;
  if (lang === "it") return toolSteps.length === 1 ? "1 azione completata" : `${toolSteps.length} azioni completate`;
  if (lang === "pl") return `Ukończono ${toolSteps.length} ${plPluralWeb(toolSteps.length, "akcję", "akcje", "akcji")}`;
  if (lang === "ar") return arPluralWeb(toolSteps.length, "اكتمل 0 إجراء", "اكتمل إجراء واحد", "اكتمل إجراءان", `اكتملت ${toolSteps.length} إجراءات`, `اكتمل ${toolSteps.length} إجراءً`, `اكتمل ${toolSteps.length} إجراء`);
  if (lang === "uk") return `Виконано ${toolSteps.length} ${ukPluralWeb(toolSteps.length, "дію", "дії", "дій")}`;
  if (lang === "he") return hePluralWeb(toolSteps.length, "הושלמה פעולה 1", "הושלמו 2 פעולות", `הושלמו ${toolSteps.length} פעולות`);
  if (lang === "ms") return `${toolSteps.length} tindakan selesai`;
  return toolSteps.length === 1 ? "Completed 1 action" : `Completed ${toolSteps.length} actions`;
}

// In-memory store for lazy-hydrated collapsed <details> markdown (avoids duplicating multi-KB raw text
// inside data-raw-text/data-rendered-text DOM attributes and skips renderMarkdown on collapsed panels).
const lazyStepMarkdownStore = new Map();
const MAX_LAZY_STEP_MD_ENTRIES = 1200;

function setLazyStepMarkdown(key, rawText, renderedText = "") {
  if (!key) return;
  if (lazyStepMarkdownStore.has(key)) {
    lazyStepMarkdownStore.delete(key);
  }
  if (lazyStepMarkdownStore.size >= MAX_LAZY_STEP_MD_ENTRIES) {
    const oldest = lazyStepMarkdownStore.keys().next().value;
    if (oldest !== undefined) lazyStepMarkdownStore.delete(oldest);
  }
  lazyStepMarkdownStore.set(key, {
    raw: typeof rawText === "string" ? rawText : "",
    rendered: typeof renderedText === "string" ? renderedText : "",
  });
}

function getStepMarkdownRaw(bodyEl) {
  if (!bodyEl) return "";
  const key = bodyEl.getAttribute?.("data-lazy-md-key");
  if (key && lazyStepMarkdownStore.has(key)) {
    return lazyStepMarkdownStore.get(key).raw;
  }
  return bodyEl.dataset?.rawText ?? bodyEl.textContent ?? "";
}

// In-memory store for raw Markdown of rendered chat messages (user / agent),
// so single-message "Export MD" outputs exact original Markdown without DOM innerText loss or attribute bloat.
const messageRawMarkdownStore = new Map();
const MAX_MESSAGE_RAW_MD_ENTRIES = 1200;

function setMessageRawMarkdown(id, rawText) {
  if (!id) return;
  const text = typeof rawText === "string" ? rawText : "";
  if (messageRawMarkdownStore.has(id)) {
    messageRawMarkdownStore.delete(id);
  }
  if (messageRawMarkdownStore.size >= MAX_MESSAGE_RAW_MD_ENTRIES) {
    const oldest = messageRawMarkdownStore.keys().next().value;
    if (oldest !== undefined) messageRawMarkdownStore.delete(oldest);
  }
  messageRawMarkdownStore.set(id, text);
}

function clearChatMemoryCaches() {
  lazyStepMarkdownStore.clear();
  messageRawMarkdownStore.clear();
  if (typeof chatScrollBookmarks !== "undefined" && chatScrollBookmarks?.clear) chatScrollBookmarks.clear();
  if (typeof delta2FallbackCascades !== "undefined" && delta2FallbackCascades?.clear) delta2FallbackCascades.clear();
  if (typeof scheduledTaskCascadeMap !== "undefined" && scheduledTaskCascadeMap?.clear) scheduledTaskCascadeMap.clear();
  if (typeof pendingOptimisticSendsByCascade !== "undefined") {
    for (const entry of pendingOptimisticSendsByCascade.values()) {
      revokeOptimisticEntryBlobUrls(entry);
    }
    if (pendingOptimisticSendsByCascade?.clear) pendingOptimisticSendsByCascade.clear();
  }
  if (typeof recentlyDeliveredUserMsgByCascade !== "undefined") {
    for (const entry of recentlyDeliveredUserMsgByCascade.values()) {
      if (entry?.timer) clearTimeout(entry.timer);
    }
    recentlyDeliveredUserMsgByCascade.clear();
  }
}
if (typeof window !== "undefined") {
  window.clearChatMemoryCaches = clearChatMemoryCaches;
}

function getMessageRawMarkdown(rowOrId) {
  const id = typeof rowOrId === "string"
    ? rowOrId
    : (rowOrId && typeof rowOrId.id === "string" ? rowOrId.id : "");
  if (id && messageRawMarkdownStore.has(id)) {
    return messageRawMarkdownStore.get(id);
  }
  return null;
}

if (typeof window !== "undefined") {
  window.setMessageRawMarkdown = setMessageRawMarkdown;
  window.getMessageRawMarkdown = getMessageRawMarkdown;
}

function hydrateLazyMarkdownIn(root) {
  if (!root || typeof root.querySelectorAll !== "function") return false;
  const targets = root.querySelectorAll('[data-lazy-md-key][data-md-hydrated="0"]');
  if (!targets || targets.length === 0) return false;
  let hydratedAny = false;
  for (let i = 0; i < targets.length; i++) {
    const el = targets[i];
    const key = el.getAttribute("data-lazy-md-key");
    const entry = key ? lazyStepMarkdownStore.get(key) : null;
    const textToRender = entry ? (entry.rendered || entry.raw) : (el.dataset?.renderedText ?? el.dataset?.rawText ?? "");
    el.setAttribute("data-md-hydrated", "1");
    if (textToRender) {
      el.innerHTML = typeof getCachedMarkdown === "function"
        ? getCachedMarkdown(textToRender)
        : (typeof renderMarkdown === "function" ? renderMarkdown(textToRender) : escapeHtml(textToRender));
      hydratedAny = true;
    }
  }
  if (hydratedAny) {
    if (typeof renderAllMermaidDiagrams === "function") {
      renderAllMermaidDiagrams(root);
    }
    if (typeof window !== "undefined" && typeof window.ensureKatexLoaded === "function" &&
        !(window.katex && typeof window.katex.renderToString === "function") &&
        root.querySelector?.(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
      window.ensureKatexLoaded();
    }
  }
  return hydratedAny;
}
if (typeof window !== "undefined") {
  window.getStepMarkdownRaw = getStepMarkdownRaw;
  window.hydrateLazyMarkdownIn = hydrateLazyMarkdownIn;
}

const DESKTOP_STEP_CHEVRON_SVG = `<svg class="desktop-step-chevron" width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="9 6 15 12 9 18"></polyline></svg>`;
const DESKTOP_STEP_DOC_SVG = `<svg class="desktop-file-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"></path><polyline points="14 2 14 8 20 8"></polyline></svg>`;
const DESKTOP_STEP_FOLDER_SVG = `<svg class="desktop-file-icon" width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"></path></svg>`;
const DESKTOP_STEP_COPY_SVG = `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>`;

function buildDesktopTimelineRow(item, s, idx, hasTools, lang, forceHydrateOpen = false) {
  const itemIdPrefix = item?.id || "b";
  if (s.kind === "thinking") {
    const title = formatThinkingTitleWeb(s.duration, s.isRunning);
    const stepKey = `think-${s.stepIndex ?? idx}`;
    const trKey = `${itemIdPrefix}:${stepKey}`;
    const openAttr = !hasTools ? " open" : "";
    const shouldRenderNow = Boolean(openAttr || forceHydrateOpen);
    const shimmerCls = s.isRunning ? " is-running" : "";
    const rawThink = s.text || "";
    const trActive = Boolean(window.AIAssist?.isStepDetailTranslateActive?.()) && Boolean(window.AIAssist?.needsStepDetailTranslation?.(rawThink));
    const trRes = trActive
      ? window.AIAssist.renderTranslatedParagraphs("thought", rawThink, trKey)
      : { text: rawThink, hasTr: false, showingTr: false };
    const pillHtml = trActive ? window.AIAssist.buildPillHtml(escapeHtml(trKey), "thought", trRes.hasTr) : "";
    setLazyStepMarkdown(trKey, rawThink, trRes.text);
    const bodyHtml = shouldRenderNow
      ? (typeof getCachedMarkdown === "function" ? getCachedMarkdown(trRes.text) : renderMarkdown(trRes.text))
      : "";
    const stepFp = `t|${lang}|${title}|${s.isRunning ? 1 : 0}|${openAttr ? 1 : 0}|${rawThink.length}|${rawThink.slice(-24)}|${trRes.showingTr ? 1 : 0}|${trRes.text.length}`;
    return {
      stepKey,
      stepFp,
      html: `
        <details class="desktop-thinking-row" data-step-key="${escapeHtml(stepKey)}" data-step-fp="${escapeHtml(stepFp)}" data-tr-key="${escapeHtml(trKey)}" data-running="${s.isRunning ? "1" : "0"}"${openAttr}>
          <summary class="desktop-step-summary${shimmerCls}">
            <span class="desktop-step-text">${escapeHtml(title)}</span>
            ${DESKTOP_STEP_CHEVRON_SVG}
            ${pillHtml}
          </summary>
          <div class="desktop-thinking-body compact-markdown-body${trRes.showingTr ? " is-translated" : ""}" data-i18n-skip="1" data-lazy-md-key="${escapeHtml(trKey)}" data-md-hydrated="${shouldRenderNow ? "1" : "0"}">${bodyHtml}</div>
        </details>
      `,
    };
  }

  const prefix = localizeDesktopPrefixWeb(s.prefix);
  const isRunning = s.status === "running";
  const isError = s.status === "error" || (s.exitCode !== null && s.exitCode !== undefined && s.exitCode !== 0);
  const hasTerminal = Boolean(s.command || s.output || s.numLinesAbove > 0);
  const hasMarkdown = Boolean(s.markdown);
  const hasErrorBody = Boolean(s.errorText);
  const isExpandable = hasTerminal || hasMarkdown || hasErrorBody;
  const stepKey = `step-${s.stepIndex ?? idx}`;
  const trKey = `${itemIdPrefix}:${stepKey}`;

  let bodyParts = "";
  if (prefix) {
    bodyParts += `<span class="desktop-step-prefix">${escapeHtml(prefix)}</span>`;
  }
  if (s.fileName) {
    const refText = s.fileName + lineRangeSuffixWeb(s.startLine, s.endLine);
    const icon = s.kind === "list" ? DESKTOP_STEP_FOLDER_SVG : DESKTOP_STEP_DOC_SVG;
    if (!isExpandable && s.fileUri) {
      bodyParts += `<button type="button" class="desktop-file-link" data-action="open-desktop-file" data-uri="${escapeHtml(s.fileUri)}" data-title="${escapeHtml(s.fileName)}">${icon}<span>${escapeHtml(refText)}</span></button>`;
    } else {
      bodyParts += `<span class="desktop-file-pill">${icon}<span>${escapeHtml(refText)}</span></span>`;
    }
    if (s.hasDiffStats || s.additions > 0 || s.deletions > 0) {
      bodyParts += `<span class="desktop-diff-stats"><span class="desktop-diff-add">+${s.additions || 0}</span><span class="desktop-diff-del">-${s.deletions || 0}</span></span>`;
    }
  } else if (s.title) {
    const cachedTitle = window.AIAssist?.getCachedStepDetail?.("tool_title", s.title);
    bodyParts += `<span class="desktop-step-text desktop-translatable-title" data-i18n-skip="1" data-raw-title="${escapeHtml(s.title)}">${escapeHtml(cachedTitle || s.title)}</span>`;
  } else if (s.command) {
    bodyParts += `<span class="desktop-step-cmd-inline" data-i18n-skip="1">${escapeHtml(s.command)}</span>`;
  } else if (!prefix) {
    bodyParts += `<span class="desktop-step-text">${escapeHtml(formatToolName(s.name))}</span>`;
  }

  if (s.kind === "search" && s.numResults > 0) {
    const badge = lang === "zh-Hant"
      ? `${s.numResults} 筆結果`
      : (lang === "zh"
          ? `${s.numResults} 条结果`
          : (lang === "ja"
              ? `${s.numResults} 件`
              : (lang === "tr"
                  ? `${s.numResults} sonuç`
                  : (lang === "vi"
                      ? `${s.numResults} kết quả`
                      : (lang === "ko"
                          ? `${s.numResults}개 결과`
                          : (lang === "pt-BR"
                              ? (s.numResults === 1 ? "1 resultado" : `${s.numResults} resultados`)
                              : (lang === "ru"
                                  ? `результатов: ${s.numResults}`
                                  : (lang === "es"
                                      ? (s.numResults === 1 ? "1 resultado" : `${s.numResults} resultados`)
                                      : (lang === "de"
                                          ? (s.numResults === 1 ? "1 Ergebnis" : `${s.numResults} Ergebnisse`)
                                          : (lang === "fr"
                                              ? (s.numResults === 1 ? "1 résultat" : `${s.numResults} résultats`)
                                              : (lang === "id"
                                                  ? `${s.numResults} hasil`
                                                  : (lang === "th"
                                                      ? `${s.numResults} ผลลัพธ์`
                                                      : (lang === "it"
                                                          ? (s.numResults === 1 ? "1 risultato" : `${s.numResults} risultati`)
                                                          : (lang === "pl"
                                                              ? `${s.numResults} ${plPluralWeb(s.numResults, "wynik", "wyniki", "wyników")}`
                                                              : (lang === "ar"
                                                                  ? arPluralWeb(s.numResults, "0 نتائج", "نتيجة واحدة", "نتيجتان", `${s.numResults} نتائج`, `${s.numResults} نتيجة`, `${s.numResults} نتيجة`)
                                                                  : (lang === "uk"
                                                                      ? `${s.numResults} ${ukPluralWeb(s.numResults, "результат", "результати", "результатів")}`
                                                                      : (lang === "he"
                                                                          ? hePluralWeb(s.numResults, "תוצאה 1", "2 תוצאות", `${s.numResults} תוצאות`)
                                                                          : (lang === "ms"
                                                                              ? `${s.numResults} hasil`
                                                                              : (s.numResults === 1 ? "1 result" : `${s.numResults} results`)))))))))))))))))));
    bodyParts += `<span class="desktop-results-pill">${escapeHtml(badge)}</span>`;
  }
  if (isError) {
    bodyParts += `<span class="desktop-error-dot" aria-label="Error"></span>`;
  }

  const shimmerCls = isRunning ? " is-running" : "";
  const stepFp = `s|${lang}|${s.status}|${prefix}|${s.fileName || ""}|${s.startLine}|${s.endLine}|${s.additions}|${s.deletions}|${s.title || ""}|${s.numResults}|${s.command || ""}|${(s.output || "").length}|${(s.output || "").slice(-24)}|${s.numLinesAbove}|${s.exitCode ?? ""}|${(s.markdown || "").length}|${(s.markdown || "").slice(-24)}|${(s.errorText || "").length}`;

  if (!isExpandable) {
    return {
      stepKey,
      stepFp,
      html: `<div class="desktop-step-row${shimmerCls}" data-step-key="${escapeHtml(stepKey)}" data-step-fp="${escapeHtml(stepFp)}">${bodyParts}</div>`,
    };
  }

  let detailBlocks = "";
  if (hasTerminal) {
    const cwdPrefix = s.cwd ? `${escapeHtml(s.cwd)} $` : "$";
    const hiddenLine = s.numLinesAbove > 0
      ? `<div class="desktop-terminal-hidden">${escapeHtml(
          (lang === "zh" || lang === "zh-Hant") ? `…（上方已省略 ${s.numLinesAbove} 行）`
            : lang === "ja" ? `…（上部の ${s.numLinesAbove} 行を省略）`
            : lang === "tr" ? `… (yukarıdaki ${s.numLinesAbove} satır gizlendi)`
            : lang === "vi" ? `… (đã ẩn ${s.numLinesAbove} dòng phía trên)`
            : lang === "ko" ? `… (상단 ${s.numLinesAbove}줄 숨김)`
            : lang === "pt-BR" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "linha oculta" : "linhas ocultas"} acima)`
            : lang === "ru" ? `… (скрыто строк выше: ${s.numLinesAbove})`
            : lang === "es" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "línea oculta" : "líneas ocultas"} arriba)`
            : lang === "de" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "Zeile" : "Zeilen"} oben ausgeblendet)`
            : lang === "fr" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "ligne masquée" : "lignes masquées"} au-dessus)`
            : lang === "id" ? `… (${s.numLinesAbove} baris di atas disembunyikan)`
            : lang === "th" ? `… (ซ่อน ${s.numLinesAbove} บรรทัดด้านบน)`
            : lang === "it" ? `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "riga nascosta" : "righe nascoste"} sopra)`
            : lang === "pl" ? `… (ukryto ${s.numLinesAbove} ${plPluralWeb(s.numLinesAbove, "wiersz", "wiersze", "wierszy")} powyżej)`
            : lang === "ar" ? `… (تم إخفاء ${arPluralWeb(s.numLinesAbove, "0 أسطر", "سطر واحد", "سطرين", `${s.numLinesAbove} أسطر`, `${s.numLinesAbove} سطرًا`, `${s.numLinesAbove} سطر`)} أعلاه)`
            : lang === "uk" ? `… (приховано ${s.numLinesAbove} ${ukPluralWeb(s.numLinesAbove, "рядок", "рядки", "рядків")} вище)`
            : lang === "he" ? `… (הוסתרו ${hePluralWeb(s.numLinesAbove, "שורה 1", "2 שורות", `${s.numLinesAbove} שורות`)} מעל)`
            : lang === "ms" ? `… (${s.numLinesAbove} baris di atas disembunyikan)`
            : `… (${s.numLinesAbove} ${s.numLinesAbove === 1 ? "line" : "lines"} above hidden)`
        )}</div>`
      : "";
    const cmdRow = s.command
      ? `
        <div class="desktop-terminal-cmd-row">
          <span class="desktop-terminal-prompt">${cwdPrefix}</span>
          <code class="desktop-terminal-cmd" data-i18n-skip="1">${escapeHtml(s.command)}</code>
          <button type="button" class="desktop-terminal-copy" data-action="copy-terminal-cmd" data-cmd="${escapeHtml(s.command)}" aria-label="Copy command">${DESKTOP_STEP_COPY_SVG}</button>
        </div>
      `
      : "";
    const outRow = (s.output || s.numLinesAbove > 0)
      ? `<pre class="desktop-terminal-output" data-i18n-skip="1">${hiddenLine}${escapeHtml(s.output || "")}</pre>`
      : "";
    detailBlocks += `<div class="desktop-terminal-card">${cmdRow}${outRow}</div>`;
  }
  if (hasMarkdown) {
    const rawMd = s.markdown || "";
    const mdTrActive = Boolean(window.AIAssist?.isStepDetailTranslateActive?.()) && Boolean(window.AIAssist?.needsStepDetailTranslation?.(rawMd));
    const mdRes = mdTrActive
      ? window.AIAssist.renderTranslatedParagraphs("tool_body", rawMd, trKey)
      : { text: rawMd, hasTr: false, showingTr: false };
    const mdBarHtml = mdTrActive
      ? `<div class="step-tr-bar">${window.AIAssist.buildPillHtml(escapeHtml(trKey), "tool_body", mdRes.hasTr)}</div>`
      : "";
    setLazyStepMarkdown(trKey, rawMd, mdRes.text);
    const mdBodyHtml = forceHydrateOpen
      ? (typeof getCachedMarkdown === "function" ? getCachedMarkdown(mdRes.text) : renderMarkdown(mdRes.text))
      : "";
    detailBlocks += `${mdBarHtml}<div class="desktop-step-markdown compact-markdown-body${mdRes.showingTr ? " is-translated" : ""}" data-i18n-skip="1" data-lazy-md-key="${escapeHtml(trKey)}" data-md-hydrated="${forceHydrateOpen ? "1" : "0"}">${mdBodyHtml}</div>`;
  }
  if (hasErrorBody) {
    detailBlocks += `<div class="desktop-step-error-box" data-i18n-skip="1">${escapeHtml(s.errorText)}</div>`;
  }

  return {
    stepKey,
    stepFp,
    html: `
      <details class="desktop-step-expandable" data-step-key="${escapeHtml(stepKey)}" data-step-fp="${escapeHtml(stepFp)}" data-tr-key="${escapeHtml(trKey)}">
        <summary class="desktop-step-summary${shimmerCls}">
          ${bodyParts}
          ${DESKTOP_STEP_CHEVRON_SVG}
        </summary>
        <div class="desktop-step-detail-body">
          ${detailBlocks}
        </div>
      </details>
    `,
  };
}

function buildDesktopTimelineHtml(item) {
  const lang = getDesktopUiLangWeb();
  const steps = item?.steps || [];
  const hasTools = steps.some(s => s.kind !== "thinking");
  const rows = steps.map((s, idx) => buildDesktopTimelineRow(item, s, idx, hasTools, lang, false).html).join("");
  return `<div class="desktop-step-timeline">${rows}</div>`;
}

function patchToolBatchEl(existingEl, item, isRunning, isLastItem) {
  if (!existingEl || !item || item.type !== "tools") return false;
  const isActive = isRunning && isLastItem;
  if (!isActive && window.CompactModePrefs?.shouldCollapseTools?.()) return false;

  const detailsRoot = existingEl.querySelector(isActive ? ":scope > details.focus-tool-row" : ":scope > details.tool-batch-accordion");
  const timelineEl = detailsRoot?.querySelector(":scope > .desktop-tool-expanded > .desktop-step-timeline");
  if (!detailsRoot || !timelineEl) return false;

  // 1. Update summary chrome in place without tearing down open state
  if (isActive) {
    const liveFocus = (item.focusText || "").trim() || (typeof t === "function" ? t("Working") : "Working");
    const focusEl = detailsRoot.querySelector(":scope > summary .focus-tool-text");
    if (focusEl && focusEl.textContent !== liveFocus) focusEl.textContent = liveFocus;
    const startMs = item.startedAt ? Date.parse(item.startedAt) : NaN;
    const timerEl = detailsRoot.querySelector(":scope > summary .focus-elapsed-timer");
    if (Number.isFinite(startMs) && timerEl && timerEl.getAttribute("data-started-at") !== String(startMs)) {
      timerEl.setAttribute("data-started-at", String(startMs));
      timerEl.textContent = formatElapsedDurationWeb(Date.now() - startMs);
    }
  } else {
    const summaryText = formatDesktopCompletedSummaryWeb(item);
    const sumEl = detailsRoot.querySelector(":scope > summary .tool-batch-completed-text");
    if (sumEl && sumEl.textContent !== summaryText) sumEl.textContent = summaryText;
  }

  // 2. Incrementally reconcile [data-step-key] rows inside .desktop-step-timeline
  const lang = getDesktopUiLangWeb();
  const steps = item.steps || [];
  const hasTools = steps.some(s => s.kind !== "thinking");
  const existingByKey = new Map();
  Array.from(timelineEl.children).forEach((child) => {
    const sk = child.getAttribute?.("data-step-key");
    if (sk) existingByKey.set(sk, child);
  });

  const nextKeys = new Set();
  for (let i = 0; i < steps.length; i++) {
    const s = steps[i];
    const stepKey = s.kind === "thinking" ? `think-${s.stepIndex ?? i}` : `step-${s.stepIndex ?? i}`;
    nextKeys.add(stepKey);
    const prevNode = existingByKey.get(stepKey);
    const wasStepOpen = Boolean(prevNode && prevNode.tagName === "DETAILS" && prevNode.open);
    const built = buildDesktopTimelineRow(item, s, i, hasTools, lang, wasStepOpen);
    if (prevNode) {
      if (prevNode.getAttribute("data-step-fp") !== built.stepFp) {
        const tmp = document.createElement("div");
        tmp.innerHTML = built.html.trim();
        const replacement = tmp.firstElementChild;
        if (replacement) {
          if (wasStepOpen && replacement.tagName === "DETAILS") replacement.open = true;
          prevNode.replaceWith(replacement);
          existingByKey.set(stepKey, replacement);
        }
      }
      const curNode = existingByKey.get(stepKey);
      const expectedAtI = timelineEl.children[i];
      if (curNode && expectedAtI !== curNode) {
        timelineEl.insertBefore(curNode, expectedAtI || null);
      }
    } else {
      const tmp = document.createElement("div");
      tmp.innerHTML = built.html.trim();
      const newNode = tmp.firstElementChild;
      if (newNode) {
        if (isRunning && existingByKey.size > 0) {
          newNode.classList.add("is-live-entering");
        }
        const expectedAtI = timelineEl.children[i];
        timelineEl.insertBefore(newNode, expectedAtI || null);
        existingByKey.set(stepKey, newNode);
      }
    }
  }

  Array.from(timelineEl.children).forEach((child) => {
    const sk = child.getAttribute?.("data-step-key");
    if (sk && !nextKeys.has(sk)) child.remove();
  });

  return true;
}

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
  if (item.type === "step_plan") {
    const sp = item.stepPlan || {};
    const statusSig = (sp.items || []).map(it => `${it.key}:${it.status}:${it.title || ""}`).join("|");
    return `sp:${sp.anchorStepIndex || 0}:${isActivePlan ? 1 : 0}:${statusSig}`;
  }
  if (item.type === "ask_question") {
    const qa = item.answeredQuestion || {};
    const sig = (qa.items || []).map(it => `${it.question || ""}:${(it.answers || []).join(",")}:${it.writeIn || ""}`).join("|");
    return `aq:${qa.stepIndex || 0}:${sig}`;
  }
  if (item.type === "user") {
    const mediaLen = (item.media || []).length;
    const scKey = (item.slashCommands || []).map(c => c.name).join(",");
    const qKey = (item.quotes || []).map(q => `${(q.content || "").length}:${(q.content || "").slice(0, 12)}`).join("|");
    const vc = item.voiceChat;
    const vcKey = vc
      ? `vc:${vc.durationSec || 0}:${vc.summaryPending ? 1 : 0}:${(vc.summary || "").length}:${(vc.summaryPoints || []).length}:${(vc.lines || []).length}:${item.isLiveVoice ? 1 : 0}`
      : (item.isVoicePrompt ? "vp:1" : "vp:0");
    return `u:${(item.text || "").length}:${(item.text || "").slice(-10)}:m${mediaLen}:sc${scKey}:q${qKey}:st${item.isScheduledTask ? 1 : 0}:${vcKey}:ds${item.deliveryStatus || ""}:ts${item.timestamp || ""}:div${item._timeDivider || ""}`;
  }
  if (item.type === "agent") {
    const thinkLen = (item.thinking || "").length;
    const textLen = (item.text || "").length;
    const textLast = (item.text || "").slice(-12);
    const artKey = (item.artifacts || []).map(a => a.uri).join(",");
    return `a:${thinkLen}:${textLen}:${textLast}:${artKey}:ts${item.timestamp || ""}:dur${item._durationLabel || ""}:div${item._timeDivider || ""}`;
  }
  if (item.type === "tools") {
    const active = (isRunning && isLastItem) ? "1" : "0";
    const thinkLen = (item.thinking || "").length;
    const lastStep = item.steps[item.steps.length - 1];
    const stepSig = item.steps.map(s => `${s.kind}:${s.status}:${(s.output || "").length}:${(s.title || s.fileName || "").length}:${s.additions || 0}:${s.deletions || 0}`).join("|");
    return `t:${item.steps.length}:${thinkLen}:${item.focusText || ""}:${item.startedAt || ""}:${lastStep?.status || ""}:${active}:${stepSig}`;
  }
  if (item.type === "error") {
    return `e:${item.text.length}:${item.text.slice(-12)}`;
  }
  if (item.type === "subagent") {
    const live = SubagentManager.byId.get(item.sub.conversationId);
    return `s:${item.sub.conversationId}:${live ? live.status : ""}:${live ? live.stepCount || 0 : 0}`;
  }
  if (item.type === "subagent_group") {
    const parts = (item.subs || []).map((sub) => {
      const live = SubagentManager.byId.get(sub.conversationId);
      return `${sub.conversationId}:${live ? live.status : ""}:${live ? live.stepCount || 0 : 0}`;
    });
    return `sg:${parts.join("|")}`;
  }
  if (item.type === "workflow") {
    const wf = item.workflow || {};
    const phasesCount = (wf.phases || []).length;
    const saCount = (wf.phases || []).flatMap(p => p.subagents || []).length;
    return `wf:${wf.status || ""}:${phasesCount}:${saCount}:${wf.duration || ""}`;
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
  const phases = workflow.phases || [];
  const status = (workflow.status || "running").toLowerCase();
  const isRunning = status === "running";
  const isDone = status === "done" || status === "completed";
  const isError = status === "error" || status === "failed";

  const badgeColor = isRunning ? "#6366f1" : (isDone ? "#22c55e" : (isError ? "#ef4444" : "var(--text-secondary)"));
  const badgeText = isRunning ? "运行中" : (isDone ? "已完成" : (isError ? "执行异常" : "等待中"));

  let stepperHtml = "";
  if (phases.length > 0) {
    stepperHtml = `
      <div class="workflow-stepper">
        ${phases.map((ph, idx) => {
          const phStatus = (ph.status || "pending").toLowerCase();
          const phActive = phStatus === "running";
          const phDone = phStatus === "done" || phStatus === "completed";
          const icon = phDone ? "✓" : (phActive ? "●" : String(idx + 1));
          return `
            <div class="workflow-step-item ${phActive ? 'active' : ''} ${phDone ? 'done' : ''}">
              <span style="font-weight: 700;">${icon}</span>
              <span>${escapeHtml(ph.name || `阶段 ${idx + 1}`)}</span>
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
      <div style="font-size: 11px; font-weight: 600; color: var(--text-secondary); margin-top: 4px;">并发智能体矩阵 (${allSubagents.length})</div>
      <div class="workflow-subagent-grid">
        ${allSubagents.map(sa => {
          const saName = sa.displayName || sa.role || sa.typeName || "智能体";
          const saStatus = sa.statusText || (sa.isRunning ? "执行中" : "完成");
          return `
            <div class="workflow-subagent-mini-card">
              <div style="display: flex; justify-content: space-between; align-items: center;">
                <span style="font-weight: 600; color: var(--text-primary);">${escapeHtml(saName)}</span>
                <span style="font-size: 10px; color: ${sa.isRunning ? '#6366f1' : '#22c55e'};">${escapeHtml(saStatus)}</span>
              </div>
              ${sa.prompt ? `<div style="font-size: 11px; color: var(--text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">${escapeHtml(sa.prompt)}</div>` : ''}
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
    errorHtml = `
      <div style="background: rgba(239, 68, 68, 0.1); border: 1px solid rgba(239, 68, 68, 0.3); border-radius: 8px; padding: 8px 10px; font-size: 12px; color: #ef4444;">
        ⚠️ ${escapeHtml(workflow.error)}
      </div>
    `;
  }

  return `
    <div class="workflow-stage-card">
      <div class="workflow-stage-header">
        <div class="workflow-stage-title-wrap">
          <div class="workflow-stage-icon">
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v20M17 5H9.5a3.5 3.5 0 0 0 0 7h5a3.5 3.5 0 0 1 0 7H6"></path></svg>
          </div>
          <div>
            <div class="workflow-stage-title">${escapeHtml(workflow.description || "Workflow")}</div>
            ${workflow.duration ? `<span style="font-size: 11px; color: var(--text-muted);">${escapeHtml(workflow.duration)}</span>` : ''}
          </div>
        </div>
        <div style="display: flex; align-items: center; gap: 8px;">
          <span class="badge" style="font-size: 11px; background: ${badgeColor}22; color: ${badgeColor}; border: 1px solid ${badgeColor}44;">${escapeHtml(badgeText)}</span>
          ${isRunning ? `
            <button type="button" class="btn-cancel-task" data-action="cancel-current-task" style="border: 1px solid rgba(239,68,68,0.4); background: rgba(239,68,68,0.1); color: #ef4444; border-radius: 6px; padding: 3px 8px; font-size: 11px; cursor: pointer;">终止</button>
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
    let imagesHtml = "";
    if (item.imageUrls && item.imageUrls.length > 0) {
      imagesHtml = `<div class="user-message-images">` +
        item.imageUrls.map((u, idx) => {
          const rawUrl = resolveMediaRawUrl(u);
          const thumb = (item.media && item.media[idx]) ? (item.media[idx].startsWith("data:") ? item.media[idx] : `data:image/jpeg;base64,${item.media[idx]}`) : "";
          return buildImageThumbnailCard(rawUrl, thumb, "上传图片");
        }).join("") + `</div>`;
    } else if (item.media && item.media.length > 0) {
      imagesHtml = `<div class="user-message-images">` +
        item.media.map(m => {
          const src = m.startsWith("data:") ? m : `data:image/jpeg;base64,${m}`;
          return `<img src="${escapeHtml(src)}" class="bubble-image" data-action="open-image" alt="上传图片" />`;
        }).join("") + `</div>`;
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
    const bubbleInner = `${imagesHtml}${quotesHtml}${renderedUserText ? `<div class="user-message-text" data-i18n-skip="1">${renderedUserText}</div>` : ""}`;
    if (!filesHtml) {
      const colHtml = `<div class="bubble-col"><div class="user-bubble-row">${deliveryHtml}<div class="bubble">${bubbleInner}</div></div>${actionsHtml}</div>`;
      return `${dividerHtml}<div class="msg-swipe-stage"><div class="msg-swipe-content">${colHtml}</div>${railHtml}</div>`;
    }
    const bubbleHtml = bubbleInner ? `<div class="bubble">${bubbleInner}</div>` : "";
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

  const existingHydrated = bodyEl.querySelectorAll('.agent-embed-card[data-hydrated="true"]');
  if (!existingHydrated || existingHydrated.length === 0) {
    bodyEl.innerHTML = bodyHtml;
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
    return;
  }
  for (let i = 0; i < incomingCards.length; i++) {
    if (incomingCards[i].getAttribute("data-src") !== existingHydrated[i].getAttribute("data-src")) {
      bodyEl.innerHTML = bodyHtml;
      return;
    }
    // Only support non-destructive top-level preservation; fall back if nested cleanly via cache
    if (incomingCards[i].parentElement !== temp || existingHydrated[i].parentElement !== bodyEl) {
      bodyEl.innerHTML = bodyHtml;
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

function renderMessages(steps, isRunning = false, options = null) {
  const isFromCache = Boolean(options && options.isFromCache);
  const preserveScrollOnPrepend = Boolean(options && options.preserveScrollOnPrepend);
  const streamEl = document.getElementById("messages-stream");
  if (!streamEl) return;
  initScrollListener();

  const loadingEl = streamEl.querySelector(".loading-state");
  if (loadingEl) {
    loadingEl.remove();
  }

  const voiceItemsForSession = getVoiceChatItemsForCascade(activeCascadeId);
  if ((!steps || steps.length === 0) && voiceItemsForSession.length === 0) {
    streamEl.innerHTML = '<div class="loading-state"><p>暂无消息</p></div>';
    invalidateStreamUserRowsCache(streamEl);
    updateContinueButton(false);
    return;
  }

  const winState = getStepsWindowState(activeCascadeId);
  const baseStepsOffset = winState && winState.loadedOffset > 0 ? winState.loadedOffset : 0;
  const hasEarlierBanner = Boolean(winState && winState.hasMore && winState.loadedOffset > 0);

  if (activeCascadeId && !(options && options.isPreviewFromMessages)) {
    const prevCache = typeof getSessionStepsCache === "function" ? getSessionStepsCache(activeCascadeId) : null;
    setSessionStepsCache(activeCascadeId, {
      ...(prevCache && typeof prevCache === "object" ? prevCache : {}),
      steps: steps || [],
      isRunning,
      stepsOffset: baseStepsOffset,
    });
  }

  const items = mergeVoiceItemsIntoWebRenderItems(groupSteps(steps || [], baseStepsOffset), voiceItemsForSession);
  if (activeCascadeId && pendingOptimisticSendsByCascade.has(activeCascadeId)) {
    const pending = pendingOptimisticSendsByCascade.get(activeCascadeId);
    const expired = !pending || (Date.now() - (pending.sentAt || 0) > PENDING_OPTIMISTIC_TTL_MS);
    const serverUserCount = Array.isArray(steps)
      ? steps.filter((st) => st && st.type === "CORTEX_STEP_TYPE_USER_INPUT").length
      : items.filter((it) => it && it.type === "user").length;
    if (expired || serverUserCount > (pending.preSendUserCount || 0)) {
      if (!expired) {
        for (let idx = items.length - 1; idx >= 0; idx--) {
          if (items[idx] && items[idx].type === "user") {
            const elapsed = pending.deliveredAt ? (Date.now() - pending.deliveredAt) : 0;
            scheduleRecentlyDeliveredUserMessage(activeCascadeId, items[idx].id, 3500 - elapsed);
            break;
          }
        }
      }
      revokeOptimisticEntryBlobUrls(pending);
      pendingOptimisticSendsByCascade.delete(activeCascadeId);
    } else if (!items.some((it) => it && it.id === pending.id)) {
      items.push({
        id: pending.id,
        type: "user",
        text: pending.text || "",
        images: Array.isArray(pending.images) ? pending.images : [],
        slashCommands: Array.isArray(pending.slashes) ? pending.slashes : [],
        quotes: Array.isArray(pending.quotes) ? pending.quotes : [],
        deliveryStatus: pending.deliveryStatus || "sending",
        timestamp: new Date(pending.sentAt || Date.now()).toISOString(),
        isOptimistic: true,
      });
    }
  }
  decorateItemsWithTimestamps(items, isRunning);
  if (activeCascadeId && recentlyDeliveredUserMsgByCascade.has(activeCascadeId)) {
    const recent = recentlyDeliveredUserMsgByCascade.get(activeCascadeId);
    if (recent && recent.expiresAt > Date.now()) {
      const targetItem = items.find((it) => it && it.type === "user" && it.id === recent.itemId);
      if (targetItem) {
        targetItem.deliveryStatus = "delivered";
      }
    } else {
      recentlyDeliveredUserMsgByCascade.delete(activeCascadeId);
    }
  }
  const isLastError = checkLatestMessageIsError(items, isRunning, true);
  updateContinueButton(isLastError);

  const isSessionSwitch = streamEl.__currentCascadeId !== activeCascadeId;
  streamEl.__currentCascadeId = activeCascadeId;

  const lastItem = items[items.length - 1];
  const isAwaiting = isRunning && lastItem?.type !== "tools";
  // Default-expand the LAST step_plan on entry (running or completed) unless explicitly collapsed.
  let activePlanId = null;
  for (let i = items.length - 1; i >= 0; i--) {
    if (items[i].type === "step_plan") {
      activePlanId = items[i].id;
      break;
    }
  }
  if (!streamEl.__stepPlanToggleBound) {
    streamEl.__stepPlanToggleBound = true;
    streamEl.addEventListener("toggle", (e) => {
      const det = e.target;
      if (!det || det.tagName !== "DETAILS") return;
      if (det.open) {
        hydrateLazyMarkdownIn(det);
      }
      if (!det.matches?.("details.step-plan-collapsible")) return;
      if (det.getAttribute("data-is-latest-plan") !== "1") return;
      const key = det.getAttribute("data-step-plan-key");
      if (key) {
        setStepPlanCollapsedByUser(key, !det.open);
      }
    }, true);
  }
  const activeFocusText = (items._activeFocus || "").trim();
  const activeFocusStartedAt = items._activeFocusStartedAt || "";
  const buildThinkingIndicatorHtml = () => {
    return buildActiveFocusRowHtml(activeFocusText || (typeof t === "function" ? t("Working") : "Working"), activeFocusStartedAt, "", "", false);
  };

  const shouldFollowBottom = autoFollowStream && !isUserTouching;

  let hasDOMChanges = false;
  const changedEls = [];
  const changedItems = [];

  if (isSessionSwitch) {
    lazyStepMarkdownStore.clear();
    if (typeof streamEl.__resetTimeSwipe === "function") streamEl.__resetTimeSwipe();
    // P2 / B-5 Fast Path: Session switch! Replace the entire child tree in one single
    // atomic DOM layout operation via DocumentFragment + replaceChildren to eliminate
    // tens of layout reflows and eliminate stuttering.
    const fragment = document.createDocumentFragment();
    if (hasEarlierBanner) {
      const bannerEl = buildLoadEarlierStepsBannerEl(activeCascadeId);
      if (bannerEl) fragment.appendChild(bannerEl);
    }
    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      const isLastItem = (i === items.length - 1);
      const isActivePlan = item.type === "step_plan" && item.id === activePlanId;
      const fp = getItemFingerprint(item, isRunning, isLastItem, isActivePlan);

      let rowClass = "message-row";
      if (item.type === "user") {
        rowClass = "message-row user has-time-stage";
      } else if (item.type === "agent") {
        rowClass = "message-row agent has-time-stage";
      } else if (item.type === "tools") {
        rowClass = (isRunning && isLastItem) ? "message-row focus-indicator-row" : "message-row tool-batch-row";
      } else if (item.type === "error") {
        rowClass = "message-row agent error-row";
      } else if (item.type === "subagent") {
        rowClass = "message-row subagent-row";
      } else if (item.type === "workflow") {
        rowClass = "message-row workflow-row";
      } else if (item.type === "step_plan") {
        rowClass = "message-row step-plan-row";
      } else if (item.type === "ask_question") {
        rowClass = "message-row answered-qa-row";
      }

      const newEl = document.createElement("div");
      newEl.id = item.id;
      newEl.className = rowClass;
      newEl.setAttribute("data-fp", fp);
      if (item.index !== undefined) newEl.setAttribute("data-step-index", String(item.index));
      const itemHtml = generateItemHtml(item, isRunning, isLastItem, isActivePlan);
      newEl.innerHTML = itemHtml;
      if (itemHtml.includes("agent-embed-card")) {
        newEl.classList.add("has-live-embed");
      }
      fragment.appendChild(newEl);
    }

    if (isAwaiting) {
      const thinkingIndicator = document.createElement("div");
      thinkingIndicator.id = "agent-thinking-indicator";
      thinkingIndicator.className = "message-row focus-indicator-row";
      thinkingIndicator.setAttribute("data-focus-sig", `${activeFocusText}|${activeFocusStartedAt}`);
      thinkingIndicator.innerHTML = buildThinkingIndicatorHtml();
      fragment.appendChild(thinkingIndicator);
    }

    streamEl.replaceChildren(fragment);
    hasDOMChanges = true;
  } else {
    // Incremental diffing for live streaming updates within the same active session
    const currentChildIds = new Set(items.map(it => it.id));
    currentChildIds.add("agent-thinking-indicator");
    if (hasEarlierBanner) currentChildIds.add("load-earlier-steps-banner");

    // Remove nodes that no longer exist
    Array.from(streamEl.children).forEach(child => {
      if (!currentChildIds.has(child.id)) {
        child.remove();
        hasDOMChanges = true;
      }
    });

    if (hasEarlierBanner) {
      updateLoadEarlierStepsBanner(streamEl, activeCascadeId);
    }
    const childIdxOffset = hasEarlierBanner && streamEl.firstElementChild?.id === "load-earlier-steps-banner" ? 1 : 0;

    for (let i = 0; i < items.length; i++) {
      const item = items[i];
      const isLastItem = (i === items.length - 1);
      const isActivePlan = item.type === "step_plan" && item.id === activePlanId;
      const fp = getItemFingerprint(item, isRunning, isLastItem, isActivePlan);

      let rowClass = "message-row";
      if (item.type === "user") {
        rowClass = "message-row user has-time-stage";
      } else if (item.type === "agent") {
        rowClass = "message-row agent has-time-stage";
      } else if (item.type === "tools") {
        rowClass = (isRunning && isLastItem) ? "message-row focus-indicator-row" : "message-row tool-batch-row";
      } else if (item.type === "error") {
        rowClass = "message-row agent error-row";
      } else if (item.type === "subagent") {
        rowClass = "message-row subagent-row";
      } else if (item.type === "workflow") {
        rowClass = "message-row workflow-row";
      } else if (item.type === "step_plan") {
        rowClass = "message-row step-plan-row";
      } else if (item.type === "ask_question") {
        rowClass = "message-row answered-qa-row";
      }

      let existingEl = document.getElementById(item.id);
      if (existingEl) {
        // Keep DOM child order aligned if step_plan moved above a newer active tools batch
        const expectedAtI = streamEl.children[i + childIdxOffset];
        if (expectedAtI !== existingEl) {
          streamEl.insertBefore(existingEl, expectedAtI || null);
          hasDOMChanges = true;
        }
        if (item.index !== undefined) existingEl.setAttribute("data-step-index", String(item.index));
        if (existingEl.getAttribute("data-fp") !== fp) {
          existingEl.setAttribute("data-fp", fp);
          existingEl.className = rowClass;

          // Optimization for agent streaming updates: in-place append-only DOM patch
          const bubble = existingEl.querySelector(".bubble.markdown-body");
          const bodyEl = existingEl.querySelector(".agent-message-body");
          if (item.type === "agent" && bubble && bodyEl) {
            setMessageRawMarkdown(item.id, item.text || "");
            let thoughtDetails = bubble.querySelector(".thought-box");
            if (item.thinking) {
              const thoughtKey = `thought:${item.id}`;
              setLazyStepMarkdown(thoughtKey, item.thinking, item.thinking);
              if (thoughtDetails) {
                const summary = thoughtDetails.querySelector("summary");
                const content = thoughtDetails.querySelector(".thought-content");
                if (summary) summary.textContent = `🧠 Agent 思考过程 (${item.thinking.length} 字符)`;
                if (content) {
                  content.setAttribute("data-lazy-md-key", thoughtKey);
                  if (thoughtDetails.open) {
                    if (content._lastRenderedThink !== item.thinking) {
                      content._lastRenderedThink = item.thinking;
                      content.setAttribute("data-md-hydrated", "1");
                      content.innerHTML = typeof getCachedMarkdown === "function" ? getCachedMarkdown(item.thinking) : renderMarkdown(item.thinking);
                    }
                  } else {
                    content.setAttribute("data-md-hydrated", "0");
                  }
                }
              } else {
                const temp = document.createElement("div");
                temp.innerHTML = `
                  <details class="thought-box">
                    <summary>🧠 Agent 思考过程 (${item.thinking.length} 字符)</summary>
                    <div class="thought-content compact-markdown-body" data-i18n-skip="1" data-lazy-md-key="${escapeHtml(thoughtKey)}" data-md-hydrated="0"></div>
                  </details>
                `;
                bubble.insertBefore(temp.firstElementChild, bodyEl);
              }
            } else if (thoughtDetails) {
              thoughtDetails.remove();
            }

            if (item.text && isRunning && isLastItem && typeof getStreamingMarkdownParts === "function") {
              delete existingEl.dataset.mgyManualTrState;
              const parts = getStreamingMarkdownParts(item.text);
              patchAgentBodyHtml(bodyEl, parts.fullHtml, parts);
              if (parts.fullHtml.includes("agent-embed-card")) {
                existingEl.classList.add("has-live-embed");
              }
            } else {
              let renderedMarkdown = item.text || "";
              if (existingEl.dataset.mgyManualTrState === "translated" && item.text) {
                const trMsgId = existingEl.id || existingEl.getAttribute("data-step-index") || "";
                const cachedTr = window.AIAssist?.getCachedManualAgentReply?.(trMsgId, item.text);
                if (cachedTr) {
                  renderedMarkdown = cachedTr;
                } else {
                  delete existingEl.dataset.mgyManualTrState;
                }
              }
              const bodyHtml = renderedMarkdown ? getCachedMarkdown(renderedMarkdown, { streaming: false }) : '<span style="color:var(--text-muted);">执行中...</span>';
              patchAgentBodyHtml(bodyEl, bodyHtml);
              if (bodyHtml.includes("agent-embed-card")) {
                existingEl.classList.add("has-live-embed");
              }
              if (typeof syncTranslateReplyActionButton === "function") {
                syncTranslateReplyActionButton(existingEl);
              }
            }

            const nextArtSig = buildAgentArtifactsSig(item.artifacts);
            const existingArtifactsEl = bubble.querySelector(".message-artifact-cards");
            if (nextArtSig) {
              if (!existingArtifactsEl || existingArtifactsEl.getAttribute("data-art-sig") !== nextArtSig) {
                const tempArt = document.createElement("div");
                tempArt.innerHTML = buildAgentArtifactsHtml(item.artifacts);
                const nextNode = tempArt.firstElementChild;
                if (nextNode) {
                  if (existingArtifactsEl) existingArtifactsEl.replaceWith(nextNode);
                  else bubble.appendChild(nextNode);
                }
              }
            } else if (existingArtifactsEl) {
              existingArtifactsEl.remove();
            }
            patchMessageTimestampChrome(existingEl, item);
          } else if (item.type === "tools" && patchToolBatchEl(existingEl, item, isRunning, isLastItem)) {
            // Incrementally patched active/completed tool batch rows in place!
          } else {
            const wasOpen = existingEl.querySelector(":scope > details")?.open ?? existingEl.querySelector("details")?.open;
            const wasScheduledExpanded = existingEl.querySelector(".scheduled-task-bubble")?.classList.contains("expanded") === true;
            const wasVoiceExpanded = existingEl.querySelector(".voice-call-bubble")?.classList.contains("expanded") === true;
            const openKeys = new Set();
            const prevStepKeys = new Set();
            existingEl.querySelectorAll("details[data-step-key], [data-step-key]").forEach(d => {
              const sk = d.getAttribute("data-step-key");
              if (sk) prevStepKeys.add(sk);
              if (d.tagName === "DETAILS" && d.open) openKeys.add(sk);
            });
            const nextHtml = generateItemHtml(item, isRunning, isLastItem, isActivePlan);
            existingEl.innerHTML = nextHtml;
            if (nextHtml.includes("agent-embed-card")) {
              existingEl.classList.add("has-live-embed");
            }
            if (item.type === "tools" && isRunning && prevStepKeys.size > 0) {
              existingEl.querySelectorAll("[data-step-key]").forEach(node => {
                const sk = node.getAttribute("data-step-key");
                if (sk && !prevStepKeys.has(sk)) {
                  node.classList.add("is-live-entering");
                }
              });
            }
            if (wasScheduledExpanded) {
              const newSched = existingEl.querySelector(".scheduled-task-bubble");
              if (newSched) {
                newSched.classList.add("expanded");
                newSched.setAttribute("aria-expanded", "true");
              }
            }
            if (wasVoiceExpanded) {
              const newVoice = existingEl.querySelector(".voice-call-bubble");
              if (newVoice) {
                newVoice.classList.add("expanded");
                newVoice.setAttribute("aria-expanded", "true");
                window.AIAssist?.hydrateVoiceCallBubble?.(newVoice);
              }
            }
            if (wasOpen) {
              const newDetails = existingEl.querySelector(":scope > details") || existingEl.querySelector("details");
              if (newDetails) {
                newDetails.open = true;
                hydrateLazyMarkdownIn(newDetails);
              }
            }
            if (openKeys.size > 0) {
              existingEl.querySelectorAll("details[data-step-key]").forEach(d => {
                if (openKeys.has(d.getAttribute("data-step-key"))) {
                  d.open = true;
                  hydrateLazyMarkdownIn(d);
                }
              });
            }
          }
          hasDOMChanges = true;
          changedEls.push(existingEl);
          changedItems.push(item);
        }
      } else {
        const newEl = document.createElement("div");
        newEl.id = item.id;
        // Smooth entrance for newly arriving live messages (skip during prepend of older history)
        newEl.className = preserveScrollOnPrepend ? rowClass : (rowClass + " message-entering");
        newEl.setAttribute("data-fp", fp);
        if (item.index !== undefined) newEl.setAttribute("data-step-index", String(item.index));
        const newHtml = generateItemHtml(item, isRunning, isLastItem, isActivePlan);
        newEl.innerHTML = newHtml;
        if (newHtml.includes("agent-embed-card")) {
          newEl.classList.add("has-live-embed");
        }

        const expectedAtI = streamEl.children[i + childIdxOffset];
        const indicator = document.getElementById("agent-thinking-indicator");
        const refNode = expectedAtI || indicator || null;
        streamEl.insertBefore(newEl, refNode);
        hasDOMChanges = true;
        changedEls.push(newEl);
        changedItems.push(item);
      }
    }

    let thinkingIndicator = document.getElementById("agent-thinking-indicator");
    const focusSig = `${activeFocusText}|${activeFocusStartedAt}`;
    if (isAwaiting) {
      if (!thinkingIndicator) {
        thinkingIndicator = document.createElement("div");
        thinkingIndicator.id = "agent-thinking-indicator";
        thinkingIndicator.className = "message-row focus-indicator-row";
        thinkingIndicator.setAttribute("data-focus-sig", focusSig);
        thinkingIndicator.innerHTML = buildThinkingIndicatorHtml();
        streamEl.appendChild(thinkingIndicator);
        hasDOMChanges = true;
      } else if (thinkingIndicator.getAttribute("data-focus-sig") !== focusSig) {
        thinkingIndicator.className = "message-row focus-indicator-row";
        thinkingIndicator.setAttribute("data-focus-sig", focusSig);
        thinkingIndicator.innerHTML = buildThinkingIndicatorHtml();
        hasDOMChanges = true;
      }
    } else if (thinkingIndicator) {
      thinkingIndicator.remove();
      hasDOMChanges = true;
    }
  }
  syncFocusElapsedTimers();

  // Hydrate Mermaid, <agent-embed> & PR pills only within changed nodes (not the whole streamEl)
  if (hasDOMChanges || isSessionSwitch) {
    invalidateStreamUserRowsCache(streamEl);
  }
  if (hasDOMChanges) {
    maybeTriggerKatexLazyLoad(isSessionSwitch ? items : changedItems, isSessionSwitch ? streamEl : null, isSessionSwitch ? null : changedEls);
    window.AIAssist?.hydrateOpenStepDetails?.(streamEl, false);
    const hydrateRoots = isSessionSwitch ? [streamEl] : changedEls;
    for (const root of hydrateRoots) {
      renderAllMermaidDiagrams(root);
      if (typeof hydrateAllAgentEmbeds === "function") {
        hydrateAllAgentEmbeds(root);
      }
      window.V233?.hydrateChatPRPills?.(root);
    }
  }
  if (hasDOMChanges || isSessionSwitch) {
    window.V233?.applyBranchDecorations?.(streamEl, activeCascadeId);
  }

  // Skip auto-scroll adjustments when prepending earlier history steps so scrollTop stays anchored
  if (preserveScrollOnPrepend) {
    prevWasRunning = isRunning;
    clearTimeout(renderMessages._stepperTimer);
    renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
    return;
  }

  // 1. First-time render on entering a conversation: running -> bottom; unread -> Agent reply start; bookmark -> saved height; else bottom
  if (!hasInitiallyAligned) {
    hasInitiallyAligned = true;
    prevWasRunning = isRunning;
    const target = resolveWebEntryScrollTarget(streamEl, items, isRunning);
    if (chatEntryScrollContext && chatEntryScrollContext.cascadeId === activeCascadeId) {
      const isAnchored = target.type === "bookmark" || target.type === "unreadAgentStart";
      chatEntryScrollContext.hasAppliedAnchor = isAnchored;
      chatEntryScrollContext.lastAppliedAnchorId = isAnchored ? (target.messageId || null) : null;
      if (!isFromCache) {
        chatEntryScrollContext.appliedServerUpgrade = true;
      }
    }
    applyWebEntryScrollTarget(streamEl, target);
    clearTimeout(renderMessages._stepperTimer);
    renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
    return;
  }

  // 1b. First fresh server snapshot after stale cache:
  //     Upgrade unread Agent reply start if server delivered a newer reply; restore missed bookmark; or pin bottom on real content change.
  if (
    !isFromCache &&
    chatEntryScrollContext &&
    chatEntryScrollContext.cascadeId === activeCascadeId &&
    !chatEntryScrollContext.hasUserManuallyScrolled &&
    !chatEntryScrollContext.appliedServerUpgrade
  ) {
    chatEntryScrollContext.appliedServerUpgrade = true;
    const upgradedTarget = resolveWebEntryScrollTarget(streamEl, items, isRunning);
    if (
      upgradedTarget.type === "unreadAgentStart" &&
      upgradedTarget.messageId !== chatEntryScrollContext.lastAppliedAnchorId
    ) {
      chatEntryScrollContext.hasAppliedAnchor = true;
      chatEntryScrollContext.lastAppliedAnchorId = upgradedTarget.messageId;
      prevWasRunning = isRunning;
      applyWebEntryScrollTarget(streamEl, upgradedTarget);
      clearTimeout(renderMessages._stepperTimer);
      renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
      return;
    }
    if (!chatEntryScrollContext.hasAppliedAnchor) {
      if (upgradedTarget.type === "bookmark") {
        chatEntryScrollContext.hasAppliedAnchor = true;
        chatEntryScrollContext.lastAppliedAnchorId = upgradedTarget.messageId;
        prevWasRunning = isRunning;
        applyWebEntryScrollTarget(streamEl, upgradedTarget);
        clearTimeout(renderMessages._stepperTimer);
        renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
        return;
      }
      if (chatEntryScrollContext.bookmark) {
        // 服务端最新快照中仍无旧书签锚点：清理失效书签
        chatScrollBookmarks.delete(activeCascadeId);
      }
      if (hasDOMChanges && autoFollowStream) {
        prevWasRunning = isRunning;
        applyWebEntryScrollTarget(streamEl, { type: "bottom" });
        clearTimeout(renderMessages._stepperTimer);
        renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
        return;
      }
    }
  }

  // 2. Active task finished: preserve position stably without upward jumping
  const justFinished = (prevWasRunning && !isRunning);
  prevWasRunning = isRunning;

  if (justFinished) {
    LocalQueueManager.onAgentCompleted();
    if (typeof refreshActionAvailability === "function") refreshActionAvailability();
    if (activeCascadeId && !activeCascadeId.startsWith("draft_") && typeof markConversationAsRead === "function") {
      markConversationAsRead(activeCascadeId, { force: true });
    }
    if (shouldFollowBottom) {
      userIsNearBottom = true;
      markProgrammaticStreamScroll(220);
      streamEl.scrollTop = streamEl.scrollHeight;
    }
  }

  // 3. Live streaming while running: pin to bottom ONLY while autoFollowStream is engaged
  if (isRunning && hasDOMChanges && shouldFollowBottom) {
    userIsNearBottom = true;
    markProgrammaticStreamScroll(220);
    streamEl.scrollTop = streamEl.scrollHeight;
  }

  clearTimeout(renderMessages._stepperTimer);
  renderMessages._stepperTimer = setTimeout(() => updatePromptJumpStepper(), 50);
}

// --- Running Background Tasks Manager (Desktop Antigravity Parity) ---
const RunningTasksManager = {
  cascadeId: null,
  tasks: [],
  isExpanded: true,
  _lastRenderSig: "",

  init(cascadeId) {
    if (!cascadeId) {
      this.cascadeId = null;
      this.tasks = [];
      this.render();
      return;
    }
    if (this.cascadeId !== cascadeId) {
      this.cascadeId = cascadeId;
      this.tasks = [];
    }
    const expandedKey = `running-tasks-card-expanded-${cascadeId}`;
    const storedExpanded = localStorage.getItem(expandedKey);
    const defaultExpanded = !window.CompactModePrefs?.shouldCollapseTasks?.();
    this.isExpanded = (storedExpanded !== null) ? (storedExpanded === "true") : defaultExpanded;
    this.render();
  },

  syncCompactDefault() {
    this.isExpanded = !window.CompactModePrefs?.shouldCollapseTasks?.();
    if (this.cascadeId) {
      localStorage.removeItem(`running-tasks-card-expanded-${this.cascadeId}`);
    }
    this.render();
  },

  syncFromServer(serverTasks) {
    if (!Array.isArray(serverTasks)) {
      this.tasks = [];
    } else {
      this.tasks = serverTasks;
    }
    this.render();
  },

  toggleExpand() {
    this.isExpanded = !this.isExpanded;
    if (activeCascadeId) {
      localStorage.setItem(`running-tasks-card-expanded-${activeCascadeId}`, String(this.isExpanded));
    }
    this.render();
  },

  async stopTask(stepIndex, taskId, skipConfirm = false) {
    if (!activeCascadeId) return;
    if (!skipConfirm) {
      const targetTask = (this.tasks || []).find((item) => item.stepIndex === stepIndex || (taskId && item.id === taskId));
      const isDaemon = Boolean(targetTask?.isDaemon);
      let userConfirmEnabled = false;
      if (typeof window.Phase3?.shouldConfirmBeforeStop === "function") {
        userConfirmEnabled = window.Phase3.shouldConfirmBeforeStop();
      } else {
        try { userConfirmEnabled = localStorage.getItem("agy_confirm_before_stop") === "1"; } catch (_) {}
      }
      if (isDaemon || userConfirmEnabled) {
        const title = typeof t === "function"
          ? t(isDaemon ? "停止常驻服务？" : "停止后台任务？")
          : (isDaemon ? "停止常驻服务？" : "停止后台任务？");
        const msg = typeof t === "function"
          ? t(isDaemon ? "此任务为常驻服务，终止后对应本地端口或开发服务将下线。确定要停止吗？" : "确定要终止此后台任务吗？")
          : (isDaemon ? "此任务为常驻服务，终止后对应本地端口或开发服务将下线。确定要停止吗？" : "确定要终止此后台任务吗？");
        const confirmText = typeof t === "function"
          ? t(isDaemon ? "停止服务" : "确认停止")
          : (isDaemon ? "停止服务" : "确认停止");
        if (!(await window.MgyDialog.confirm(msg, { title, confirmText, destructive: true }))) return;
      }
    }

    try {
      const resp = await fetch("/gateway/cascade/task/stop", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId: activeCascadeId,
          stepIndex: stepIndex,
          taskId: taskId || `task-${stepIndex}`
        })
      });
      if (!resp.ok) {
        const data = await resp.json().catch(() => ({}));
        throw new Error(data.error || `HTTP ${resp.status}`);
      }
      // Optimistically remove from local tasks list
      this.tasks = this.tasks.filter(t => t.stepIndex !== stepIndex && t.id !== taskId);
      this.render();
    } catch (err) {
      if (window.ErrorDiagnostics?.showChatErrorBanner) {
        window.ErrorDiagnostics.showChatErrorBanner(err, { action: "stopTask" });
      } else if (window.MgyDialog?.alert) {
        window.MgyDialog.alert(typeof t === "function" ? t("终止任务失败: " + err.message) : "终止任务失败: " + err.message);
      } else {
        alert(typeof t === "function" ? t("终止任务失败: " + err.message) : "终止任务失败: " + err.message);
      }
    }
  },

  render() {
    const cardEl = document.getElementById("running-tasks-card");
    const countEl = document.getElementById("tasks-badge-count");
    const titleEl = document.getElementById("tasks-header-title");
    const wrapperEl = document.getElementById("tasks-content-wrapper");
    const arrowEl = cardEl?.querySelector(".expand-arrow");
    const listEl = document.getElementById("tasks-items-list");
    if (!cardEl || !countEl || !wrapperEl || !listEl) return;

    const quickStopEl = document.getElementById("tasks-header-quick-stop");
    if (this.tasks.length === 0) {
      if (this._lastRenderSig === "empty" && cardEl.classList.contains("hidden")) return;
      cardEl.classList.add("hidden");
      listEl.innerHTML = "";
      if (quickStopEl) quickStopEl.innerHTML = "";
      this._lastRenderSig = "empty";
      return;
    }

    const renderSig = JSON.stringify({
      exp: this.isExpanded,
      tasks: this.tasks.map(t => [
        t.id || "",
        t.stepIndex ?? 0,
        t.toolSummary || "",
        t.toolAction || "",
        t.toolName || "",
        t.commandLine || "",
      ]),
    });
    if (renderSig === this._lastRenderSig && !cardEl.classList.contains("hidden")) {
      return;
    }
    this._lastRenderSig = renderSig;

    cardEl.classList.remove("hidden");
    countEl.textContent = this.tasks.length;
    if (titleEl) {
      titleEl.textContent = `${this.tasks.length} 个任务正在执行`;
    }

    if (this.isExpanded) {
      wrapperEl.classList.remove("collapsed");
      arrowEl?.classList.remove("collapsed");
    } else {
      wrapperEl.classList.add("collapsed");
      arrowEl?.classList.add("collapsed");
    }

    if (quickStopEl) {
      if (!this.isExpanded && this.tasks.length === 1) {
        const t = this.tasks[0];
        const tIdEsc = escapeHtml(t.id || "");
        quickStopEl.innerHTML = `
          <button type="button" class="task-stop-btn" data-action="stop-task" data-step="${Number(t.stepIndex) || 0}" data-id="${tIdEsc}" title="终止任务" aria-label="终止任务">
            <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 -960 960 960" fill="currentColor">
              <path d="M330-330H630V-630H330v300ZM480.07-100q-78.84,0-148.2-29.92T211.18-211.13T129.93-331.76T100-479.93t29.92-148.2t81.21-120.68t120.63-81.25T479.93-860t148.2,29.92t120.68,81.21t81.25,120.63T860-480.07t-29.92,148.2T748.87-211.18T628.24-129.93T480.07-100ZM480-160q134,0 227-93t93-227T707-707T480-800T253-707T160-480t93,227t227,93Zm0-320Z"></path>
            </svg>
          </button>
        `;
      } else {
        quickStopEl.innerHTML = "";
      }
    }

    listEl.innerHTML = this.tasks.map(task => {
      const fallbackDesc = typeof t === "function" ? t("后台任务") : "后台任务";
      const desc = escapeHtml(task.toolSummary || task.toolAction || formatToolName(task.toolName) || fallbackDesc);
      const rawCmd = task.commandLine || (typeof t === "function" ? t("运行中...") : "运行中...");
      const cmd = escapeHtml(rawCmd);
      const idEsc = escapeHtml(task.id || "");
      const stepNum = Number(task.stepIndex) || 0;
      return `
        <div class="task-item-row" data-id="${idEsc}" data-step="${stepNum}">
          <div class="task-item-body">
            <span class="task-item-desc">${desc}</span>
            <span class="task-item-cmd" data-action="copy-task-command" data-cmd="${cmd}" title="点击复制命令: ${cmd}">${cmd}</span>
          </div>
          <div class="p3-btn-group">
            <button type="button" class="p3-mini-btn" data-action="send-task-to-background" data-step="${stepNum}" title="转入后台">转后台</button>
            <button type="button" class="p3-mini-btn" data-action="open-tools-board" data-tab="tasks" title="交互终端">终端</button>
            <button class="task-stop-btn" data-action="stop-task" data-step="${stepNum}" data-id="${idEsc}" title="终止任务" aria-label="终止任务">
              <svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 -960 960 960" fill="currentColor">
                <path d="M330-330H630V-630H330v300ZM480.07-100q-78.84,0-148.2-29.92T211.18-211.13T129.93-331.76T100-479.93t29.92-148.2t81.21-120.68t120.63-81.25T479.93-860t148.2,29.92t120.68,81.21t81.25,120.63T860-480.07t-29.92,148.2T748.87-211.18T628.24-129.93T480.07-100ZM480-160q134,0 227-93t93-227T707-707T480-800T253-707T160-480t93,227t227,93Zm0-320Z"></path>
              </svg>
            </button>
          </div>
        </div>
      `;
    }).join("");
  }
};

function copyTaskCommandEl(el) {
  if (!el) return;
  const cmd = el.getAttribute("data-cmd") || el.textContent || "";
  if (!cmd) return;
  navigator.clipboard?.writeText(cmd).then(() => {
    const prevText = el.textContent;
    el.classList.add("copied");
    el.textContent = "✓ 已复制命令";
    setTimeout(() => {
      el.classList.remove("copied");
      el.textContent = prevText;
    }, 1300);
  }).catch(() => {});
}

// --- Local Message Queue Manager (Desktop Parity) ---
const LocalQueueManager = {
  queue: [],
  isExpanded: true,
  deletedTombstones: [],
  _lastRenderSig: "",
  _lastListSig: "",

  init(cascadeId) {
    this.deletedTombstones = [];
    if (!cascadeId) {
      this.queue = [];
      this.render();
      return;
    }
    const expandedKey = `queued-messages-card-expanded-${cascadeId}`;
    const storedExpanded = localStorage.getItem(expandedKey);
    this.isExpanded = (storedExpanded !== null) ? (storedExpanded === "true") : true;

    const storedQueue = localStorage.getItem(`agy_queue_${cascadeId}`);
    if (storedQueue) {
      try {
        this.queue = JSON.parse(storedQueue);
      } catch (e) {
        this.queue = [];
      }
    } else {
      this.queue = [];
    }
    this.render();
  },

  save() {
    if (!activeCascadeId) return;
    localStorage.setItem(`agy_queue_${activeCascadeId}`, JSON.stringify(this.queue));
    this.render();
  },

  normalizeForComparison(txt) {
    if (!txt) return '';
    return String(txt)
      .toLowerCase()
      .replace(/[\s\u200B\uFEFF\u3000]/g, '');
  },

  registerInFlight(clientMessageId, abortController) {
    if (!clientMessageId) return;
    this._inFlightUploads = this._inFlightUploads || new Map();
    this._inFlightUploads.set(clientMessageId, abortController || null);
    this.render();
  },

  clearInFlight(clientMessageId) {
    if (!clientMessageId || !this._inFlightUploads) return;
    const had = this._inFlightUploads.delete(clientMessageId);
    if (had) this.render();
  },

  markConfirming(clientMessageId) {
    if (!clientMessageId) return;
    this._inFlightUploads?.delete(clientMessageId);
    this._confirmingUploads = this._confirmingUploads || new Set();
    this._confirmingUploads.add(clientMessageId);
    this.render();
  },

  markDelivered(clientMessageId, holdMs = 3500) {
    if (!clientMessageId) return;
    this._inFlightUploads?.delete(clientMessageId);
    this._confirmingUploads?.delete(clientMessageId);
    this._deliveredUploads = this._deliveredUploads || new Map();
    const prevTimer = this._deliveredUploads.get(clientMessageId);
    if (prevTimer) clearTimeout(prevTimer);
    const timer = setTimeout(() => {
      if (this._deliveredUploads?.has(clientMessageId)) {
        this._deliveredUploads.delete(clientMessageId);
        this.render();
      }
    }, holdMs);
    this._deliveredUploads.set(clientMessageId, timer);
    this.render();
  },

  getDeliveryStatus(item) {
    const cid = (item?.clientMessageId || "").trim();
    if (!cid) return "";
    if (this._inFlightUploads?.has(cid)) return "sending";
    if (this._confirmingUploads?.has(cid)) return "confirming";
    if (this._deliveredUploads?.has(cid)) return "delivered";
    return "";
  },

  hasActiveDeliveryStatus() {
    return Boolean(
      (this._inFlightUploads && this._inFlightUploads.size > 0) ||
      (this._confirmingUploads && this._confirmingUploads.size > 0) ||
      (this._deliveredUploads && this._deliveredUploads.size > 0)
    );
  },

  cancelInFlight(clientMessageId) {
    if (!clientMessageId) return;
    this._cancelledClientIds = this._cancelledClientIds || new Set();
    if (this._cancelledClientIds.size > 128) this._cancelledClientIds.clear();
    this._cancelledClientIds.add(clientMessageId);
    if (this._inFlightUploads && this._inFlightUploads.has(clientMessageId)) {
      const ctrl = this._inFlightUploads.get(clientMessageId);
      this._inFlightUploads.delete(clientMessageId);
      try { ctrl?.abort(); } catch (_) {}
    }
    this._confirmingUploads?.delete(clientMessageId);
    if (this._deliveredUploads && this._deliveredUploads.has(clientMessageId)) {
      clearTimeout(this._deliveredUploads.get(clientMessageId));
      this._deliveredUploads.delete(clientMessageId);
    }
    this.render();
  },

  isCancelled(clientMessageId) {
    return Boolean(clientMessageId && this._cancelledClientIds && this._cancelledClientIds.has(clientMessageId));
  },

  async _fetchServerQueuedMessages(cascadeId) {
    if (!cascadeId) return [];
    const resp = await fetch(`/gateway/cascade/messages?cascade_id=${encodeURIComponent(cascadeId)}&limit=15`);
    if (!resp.ok) return [];
    const info = await resp.json();
    return Array.isArray(info?.queuedMessages) ? info.queuedMessages : [];
  },

  _findServerQueueItem(serverQueue, item) {
    if (!Array.isArray(serverQueue) || serverQueue.length === 0 || !item) return null;
    const cid = (item.clientMessageId || '').trim();
    if (cid) {
      const byCid = serverQueue.find(s => (s.clientMessageId || '').trim() === cid);
      if (byCid) return byCid;
      if (serverQueue.some(s => (s.clientMessageId || '').trim() !== '')) return null;
    }
    const targetText = (item.text || '').trim();
    return serverQueue.find(s => (s.text || '').trim() === targetText) || null;
  },

  _stripAttachmentBlockBody(raw) {
    const s = String(raw || "");
    if (typeof findFirstAttachmentHeaderRange === "function") {
      const range = findFirstAttachmentHeaderRange(s);
      return (range ? s.slice(0, range.start) : s).trim();
    }
    const header = "📎 附件（已上传到本机，可直接读取）：";
    const idx = s.indexOf(header);
    return (idx >= 0 ? s.slice(0, idx) : s).trim();
  },

  isQueuedItemInMessages(item, userItems) {
    const cleanCid = (item.clientMessageId || '').trim();
    if (cleanCid && userItems.some(u => (u.clientMessageId || '').trim() === cleanCid)) {
      return true;
    }
    const bodyOnly = this._stripAttachmentBlockBody(item.text);
    const normText = this.normalizeForComparison(bodyOnly || item.text);
    const hasAttachments = (item.media && item.media.length > 0) || (item.imageUrls && item.imageUrls.length > 0);
    
    for (let i = userItems.length - 1; i >= 0; i--) {
      const u = userItems[i];
      const trimmedU = String(u.text || '').trim();
      const isMergedTurn = trimmedU.startsWith('[1] ') && trimmedU.includes('\n\n[2] ');
      const uCid = (u.clientMessageId || '').trim();
      if (cleanCid && uCid && cleanCid !== uCid && !isMergedTurn) {
        continue;
      }
      const normMsg = this.normalizeForComparison(u.text);
      const msgHasAttachments = u.hasAttachments;
      
      if (normText) {
        if (normText === normMsg) return true;
        if (isMergedTurn && normText.length >= 4 && normMsg.includes(normText)) {
          return true;
        }
        if (normText.length >= 6 && normMsg.length >= 6 && (normText.includes(normMsg) || normMsg.includes(normText))) {
          return true;
        }
      } else if (hasAttachments && msgHasAttachments) {
        return true;
      }
    }
    return false;
  },

  _isServerQueueId(id) {
    const clean = String(id || "").trim();
    return Boolean(clean && !clean.startsWith("queue-"));
  },

  _isItemTombstoned(item) {
    const list = this.deletedTombstones;
    if (!Array.isArray(list) || list.length === 0 || !item) return false;
    const cleanId = String(item.id || "").trim();
    const cleanCid = String(item.clientMessageId || "").trim();
    const normItem = this.normalizeForComparison(item.text);
    const itemHasServerId = this._isServerQueueId(cleanId);

    for (const tb of list) {
      if (!tb) continue;
      const tbId = String(tb.id || "").trim();
      if (tbId && tbId === cleanId) return true;
      const tbCid = String(tb.clientMessageId || "").trim();
      if (tbCid && cleanCid) {
        if (tbCid === cleanCid) return true;
        // Provably distinct client submissions: never hide by text equality.
        continue;
      }
      if (itemHasServerId && this._isServerQueueId(tbId) && tbId !== cleanId) {
        // Provably distinct server queue entries: never hide by text equality.
        continue;
      }
      const normTb = this.normalizeForComparison(tb.text);
      if (normItem && normTb && normItem === normTb) return true;
    }
    return false;
  },

  _disarmMatchingTextTombstones(text) {
    if (!Array.isArray(this.deletedTombstones) || this.deletedTombstones.length === 0) return;
    const norm = this.normalizeForComparison(text);
    if (!norm) return;
    const next = [];
    for (const tb of this.deletedTombstones) {
      if (!tb) continue;
      if (this.normalizeForComparison(tb.text) !== norm) {
        next.push(tb);
        continue;
      }
      const hasExactIdentity = this._isServerQueueId(tb.id) || Boolean(String(tb.clientMessageId || "").trim());
      if (hasExactIdentity) {
        next.push({ ...tb, text: "" });
      }
    }
    this.deletedTombstones = next;
  },

  _extractGatewayAttachmentId(rawUrl) {
    const m = String(rawUrl || "").trim().match(/\/api\/v1\/attachments\/([^/?#]+)/i);
    if (!m || !m[1]) return "";
    try {
      return decodeURIComponent(m[1]).trim().toLowerCase();
    } catch (_) {
      return String(m[1]).trim().toLowerCase();
    }
  },

  _mergeEditedText(existing, restored) {
    const cur = String(existing || "");
    const next = String(restored || "");
    const curTrim = cur.trim();
    const nextTrim = next.trim();
    if (!curTrim) return next;
    if (!nextTrim) return cur;
    if (curTrim === nextTrim) return cur;
    return `${cur}\n${next}`;
  },

  syncFromServer(serverQueue, currentStepsOrMessages = []) {
    const userItems = [];
    if (Array.isArray(currentStepsOrMessages)) {
      for (const item of currentStepsOrMessages) {
        if (item && item.type === 'CORTEX_STEP_TYPE_USER_INPUT' && item.userInput) {
          const t = (item.userInput.userResponse || item.userInput.response || '').trim();
          const hasMedia = (item.userInput.media && item.userInput.media.length > 0) || (item.userInput.images && item.userInput.images.length > 0);
          userItems.push({ text: t, hasAttachments: hasMedia, clientMessageId: item.userInput.clientMessageId || '' });
        } else if (item && (item.sender === 'user' || item.role === 'user' || item.type === 'user')) {
          const t = (item.content || item.text || '').trim();
          const hasMedia = (item.media && item.media.length > 0) || (item.imageUrls && item.imageUrls.length > 0);
          userItems.push({ text: t, hasAttachments: hasMedia, clientMessageId: item.clientMessageId || '' });
        }
      }
    }

    const now = Date.now();
    this.deletedTombstones = (this.deletedTombstones || []).filter(t => (now - t.deletedAt) < 10000);

    const isUserMsg = (txt, item) => {
      const t = (txt || '').trim();
      const hasMedia = item && ((item.media && item.media.length > 0) || (item.imageUrls && item.imageUrls.length > 0));
      if (!t && !hasMedia) return false;
      if (t.startsWith('Task id "') || t.startsWith('Task "') || t.includes('was canceled with result:') || t.includes('completed with result:') || t.includes('Tool execution was canceled')) {
        return false;
      }
      return true;
    };

    const optMediaByCid = new Map();
    const optImageUrlsByCid = new Map();
    for (const existing of this.queue) {
      if (!existing || !existing.clientMessageId) continue;
      if (Array.isArray(existing.media) && existing.media.length > 0) {
        optMediaByCid.set(existing.clientMessageId, existing.media);
      }
      if (Array.isArray(existing.imageUrls) && existing.imageUrls.length > 0) {
        optImageUrlsByCid.set(existing.clientMessageId, existing.imageUrls);
      }
    }

    if (Array.isArray(serverQueue)) {
      const pendingOpt = this.queue.filter(it => {
        if (!it.id || !it.id.startsWith('queue-')) return false;
        if (now - new Date(it.createdAt).getTime() >= 15000) return false;
        const norm = this.normalizeForComparison(it.text);
        if (this._isItemTombstoned(it)) return false;
        if (this.isQueuedItemInMessages(it, userItems)) {
          this.deletedTombstones.push({ id: it.id, clientMessageId: it.clientMessageId || undefined, text: it.text, deletedAt: now });
          return false;
        }
        if (serverQueue.some(s => {
          if (it.clientMessageId && s.clientMessageId === it.clientMessageId) return true;
          if (it.clientMessageId && s.clientMessageId && s.clientMessageId !== it.clientMessageId) return false;
          return Boolean(norm && this.normalizeForComparison(s.text) === norm);
        })) {
          if (it.clientMessageId && this._confirmingUploads?.has(it.clientMessageId)) {
            this.markDelivered(it.clientMessageId);
          }
          return false;
        }
        return true;
      });

      const baseQueue = serverQueue
        .map(raw => {
          const preservedMedia = (!raw.media || raw.media.length === 0) && raw.clientMessageId
            ? optMediaByCid.get(raw.clientMessageId)
            : raw.media;
          const preservedImageUrls = (!raw.imageUrls || raw.imageUrls.length === 0) && raw.clientMessageId
            ? optImageUrlsByCid.get(raw.clientMessageId)
            : raw.imageUrls;
          return {
            id: raw.id || `server-${Date.now()}`,
            text: raw.text,
            clientMessageId: raw.clientMessageId || undefined,
            media: preservedMedia,
            imageUrls: preservedImageUrls,
            createdAt: raw.createdAt || new Date().toISOString()
          };
        })
        .filter(item => {
          if (!isUserMsg(item.text, item)) return false;
          if (this._isItemTombstoned(item)) return false;
          if (this.isQueuedItemInMessages(item, userItems)) {
            this.deletedTombstones.push({
              id: item.id,
              clientMessageId: item.clientMessageId || undefined,
              text: this._isServerQueueId(item.id) ? "" : item.text,
              deletedAt: now
            });
            return false;
          }
          return true;
        });

      this.queue = [...baseQueue, ...pendingOpt];
    } else {
      this.queue = this.queue.filter(item => {
        if (!isUserMsg(item.text, item)) return false;
        if (this._isItemTombstoned(item)) return false;
        if (this.isQueuedItemInMessages(item, userItems)) {
          this.deletedTombstones.push({
            id: item.id,
            clientMessageId: item.clientMessageId || undefined,
            text: this._isServerQueueId(item.id) ? "" : item.text,
            deletedAt: now
          });
          return false;
        }
        return true;
      });
    }
    this.save();
  },

  enqueue(text, clientMessageId = null, media = null, imageUrls = null) {
    const t = (text || '').trim();
    const cleanMedia = Array.isArray(media) && media.length > 0 ? media : undefined;
    const cleanImageUrls = Array.isArray(imageUrls) && imageUrls.length > 0 ? imageUrls : undefined;
    if (!t && !cleanMedia && !cleanImageUrls) return null;
    if (t) {
      this._disarmMatchingTextTombstones(t);
    }
    const item = {
      id: `queue-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
      text: t,
      clientMessageId: clientMessageId || undefined,
      media: cleanMedia,
      imageUrls: cleanImageUrls,
      createdAt: new Date().toISOString()
    };
    this.queue.push(item);
    this.save();
    return item.id;
  },

  discardOptimistic(id, cascadeId = null) {
    if (!id) return;
    const target = cascadeId || activeCascadeId;
    if (!target || target === activeCascadeId) {
      this.queue = this.queue.filter(it => it.id !== id);
      this.save();
      return;
    }
    try {
      const key = `agy_queue_${target}`;
      const raw = localStorage.getItem(key);
      if (raw) {
        const list = JSON.parse(raw).filter(it => it.id !== id);
        localStorage.setItem(key, JSON.stringify(list));
      }
    } catch (_) {}
  },

  remove(id) {
    const item = this.queue.find(it => it.id === id);
    if (item) {
      this.cancelInFlight(item.clientMessageId);
      this.deletedTombstones = this.deletedTombstones || [];
      this.deletedTombstones.push({
        id: item.id,
        clientMessageId: item.clientMessageId || undefined,
        text: this._isServerQueueId(item.id) ? "" : (item.text || '').trim(),
        deletedAt: Date.now()
      });
    }
    this.queue = this.queue.filter(it => it.id !== id);
    this.save();
    const targetCascadeId = activeCascadeId;
    if (targetCascadeId) {
      const supersedeHeaders = item?.clientMessageId
        ? { "X-Supersedes-Client-Message-Id": item.clientMessageId }
        : {};
      if (id && !id.startsWith("queue-")) {
        rpc("DeleteAgentMessage", { messageId: id, recipient: targetCascadeId }, supersedeHeaders).catch(() => {});
      } else if (item) {
        (async () => {
          if (item.clientMessageId) {
            try {
              await rpc("DeleteAgentMessage", { messageId: "", recipient: targetCascadeId }, supersedeHeaders);
              return;
            } catch (_) {}
          }
          await new Promise(resolve => setTimeout(resolve, 350));
          try {
            const serverQueue = await this._fetchServerQueuedMessages(targetCascadeId);
            const match = this._findServerQueueItem(serverQueue, item);
            if (match && match.id && !match.id.startsWith("queue-")) {
              if (this.deletedTombstones && activeCascadeId === targetCascadeId) {
                this.deletedTombstones.push({
                  id: match.id,
                  clientMessageId: match.clientMessageId || item.clientMessageId || undefined,
                  text: "",
                  deletedAt: Date.now()
                });
              }
              rpc("DeleteAgentMessage", { messageId: match.id, recipient: targetCascadeId }, supersedeHeaders).catch(() => {});
            }
          } catch (_) {}
        })();
      }
    }
  },

  _filterImageUrls(urls) {
    if (!Array.isArray(urls)) return [];
    const videoRe = /\.(mp4|mov|m4v|webm|mkv|avi|3gp|ts|flv|wmv)(\?|#|$)/i;
    const imgRe = /\.(png|jpe?g|gif|webp|heic|heif|bmp|svg|avif)(\?|#|$)/i;
    return urls.filter((raw) => {
      const s = String(raw || "").trim();
      if (!s) return false;
      if (videoRe.test(s)) return false;
      if (/^data:image\//i.test(s)) return true;
      if (/^data:/i.test(s)) return false;
      if (imgRe.test(s)) return true;
      return !/\.[a-z0-9]{2,5}(\?|#|$)/i.test(s);
    });
  },

  async sendNow(id) {
    const item = this.queue.find(it => it.id === id);
    const targetCascadeId = activeCascadeId;
    if (!item || !targetCascadeId) return;
    this._inFlightSendNow = this._inFlightSendNow || new Set();
    if (this._inFlightSendNow.has(id)) return;
    this._inFlightSendNow.add(id);

    // Cancel any in-flight WHEN_IDLE upload for this item before promoting.
    this.cancelInFlight(item.clientMessageId);

    // Optimistic removal from queue UI
    const originalQueue = [...this.queue];
    this.queue = this.queue.filter(it => it.id !== id);
    this.save();

    // Optimistically render user message in chat stream
    const splitQueueSlash = typeof splitLeadingSlashCommands === "function"
      ? splitLeadingSlashCommands(item.text || "")
      : { commands: [], rest: item.text || "" };
    const streamEl = document.getElementById("messages-stream");
    const tempId = `temp-user-${Date.now()}`;
    if (streamEl) {
      const renderedQueueText = item.text
        ? (typeof renderUserTextWithSlashPills === "function"
            ? renderUserTextWithSlashPills(item.text, splitQueueSlash.commands)
            : escapeHtml(item.text))
        : "";
      const textHtml = renderedQueueText ? `<div>${renderedQueueText}</div>` : "";
      streamEl.insertAdjacentHTML("beforeend", `
        <div id="${tempId}" class="message-row user">
          <div class="bubble">${textHtml}</div>
        </div>
      `);
      autoFollowStream = true;
      userIsNearBottom = true;
      markProgrammaticStreamScroll(220);
      streamEl.scrollTop = streamEl.scrollHeight;
    }

    try {
      if (currentTrajectories[targetCascadeId]) {
        currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
        currentTrajectories[targetCascadeId].needsInput = false;
      }
      updateChatControls(true, null, false);
      const clientMsgId = "web-" + Date.now() + "-" + Math.random().toString(36).slice(2);
      const knownServerId = id && !String(id).startsWith("queue-") ? String(id) : "";

      // Fast non-blocking gateway managed-queue dispatch (only when managed merge queue is enabled)
      let dispatchedFast = false;
      if (this.isManagedQueueEnabled()) {
        try {
          const dispatchRes = await fetch("/gateway/queue-mode/dispatch", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              cascadeId: targetCascadeId,
              scope: "item",
              itemId: knownServerId || undefined,
              clientMessageId: item.clientMessageId || undefined,
              dispatchClientMessageId: clientMsgId,
            }),
          });
          if (dispatchRes.ok) {
            dispatchedFast = true;
          } else if (dispatchRes.status !== 404) {
            const errText = await dispatchRes.text().catch(() => "");
            throw new Error(errText || `HTTP ${dispatchRes.status}`);
          }
        } catch (fastErr) {
          if (fastErr && !/404/.test(String(fastErr.message || ""))) {
            throw fastErr;
          }
        }
      }

      if (!dispatchedFast) {
        const sendItems = (splitQueueSlash.commands.length > 0 && typeof buildSendItems === "function")
          ? buildSendItems(splitQueueSlash.rest, splitQueueSlash.commands)
          : [{ text: item.text }];
        const payload = {
          cascadeId: targetCascadeId,
          model: activeModel,
          items: sendItems,
          deliveryStrategy: 1 // NEXT_INVOCATION
        };
        if (Array.isArray(item.media) && item.media.length > 0) {
          payload.media = item.media.map(raw => {
            const cleaned = raw.includes(",") ? raw.split(",").slice(1).join(",") : raw;
            return { inlineData: cleaned, mimeType: "image/jpeg" };
          });
        }
        const sendHeaders = { "X-Client-Message-Id": clientMsgId };
        if (item.clientMessageId) {
          sendHeaders["X-Supersedes-Client-Message-Id"] = item.clientMessageId;
        }
        if (knownServerId) {
          sendHeaders["X-Supersedes-Message-Id"] = knownServerId;
        }
        await rpc("SendUserCascadeMessage", payload, sendHeaders);

        const supersedeHeaders = item.clientMessageId
          ? { "X-Supersedes-Client-Message-Id": item.clientMessageId }
          : {};
        if (knownServerId) {
          rpc("DeleteAgentMessage", { messageId: knownServerId, recipient: targetCascadeId }, supersedeHeaders).catch(() => {});
        } else {
          (async () => {
            for (const waitMs of [350, 1000]) {
              await new Promise(resolve => setTimeout(resolve, waitMs));
              try {
                const serverQueue = await this._fetchServerQueuedMessages(targetCascadeId);
                const match = this._findServerQueueItem(serverQueue, item);
                if (match && match.id && !match.id.startsWith("queue-")) {
                  rpc("DeleteAgentMessage", { messageId: match.id, recipient: targetCascadeId }, supersedeHeaders).catch(() => {});
                  return;
                }
              } catch (_) {}
            }
          })();
        }
      }

      if (!activeWs || activeWs.readyState !== WebSocket.OPEN) {
        connectStreamWs(targetCascadeId);
      }
    } catch (err) {
      if (item.clientMessageId && this._cancelledClientIds) {
        this._cancelledClientIds.delete(item.clientMessageId);
      }
      const tempEl = document.getElementById(tempId);
      if (tempEl) tempEl.remove();
      this.queue = originalQueue;
      this.save();
      if (window.ErrorDiagnostics?.showChatErrorBanner) {
        window.ErrorDiagnostics.showChatErrorBanner(err, { action: "sendQueuedNow" });
      } else if (window.MgyDialog?.alert) {
        window.MgyDialog.alert(typeof t === "function" ? t("发送失败: " + err.message) : "发送失败: " + err.message);
      } else {
        alert(typeof t === "function" ? t("发送失败: " + err.message) : "发送失败: " + err.message);
      }
    } finally {
      this._inFlightSendNow.delete(id);
    }
  },

  async sendAllMergedNow() {
    const targetCascadeId = activeCascadeId;
    if (!targetCascadeId || !Array.isArray(this.queue) || this.queue.length === 0) return;
    if (this.queue.length === 1) {
      return this.sendNow(this.queue[0].id);
    }
    if (this._isDispatchingMerged) return;
    this._isDispatchingMerged = true;

    const originalQueue = [...this.queue];
    const items = [...this.queue];
    for (const it of items) {
      this.cancelInFlight(it.clientMessageId);
    }
    this.queue = [];
    this.save();

    const headerMarker = typeof getLocalizedAttachmentHeader === "function"
      ? getLocalizedAttachmentHeader()
      : (typeof t === "function" ? t("📎 附件（已上传到本机，可直接读取）：") : "📎 附件（已上传到本机，可直接读取）：");
    const consolidatedAttLines = [];
    const seenAttLines = new Set();
    let imgCursor = 1;
    let vidCursor = 1;
    let audCursor = 1;
    let docCursor = 1;

    const uiLang = typeof getDesktopUiLangWeb === "function" ? getDesktopUiLangWeb() : "zh";
    const attTagSpec = (() => {
      switch (uiLang) {
        case "zh-Hant": return { img: "圖片", vid: "影片", aud: "音訊", doc: "文件", sep: "、" };
        case "en": return { img: "Image", vid: "Video", aud: "Audio", doc: "Document", sep: ", " };
        case "ja": return { img: "画像", vid: "動画", aud: "音声", doc: "ドキュメント", sep: "、" };
        case "tr": return { img: "Görsel", vid: "Video", aud: "Ses", doc: "Belge", sep: ", " };
        case "vi": return { img: "Ảnh", vid: "Video", aud: "Âm thanh", doc: "Tài liệu", sep: ", " };
        case "ko": return { img: "이미지", vid: "동영상", aud: "오디오", doc: "문서", sep: ", " };
        case "pt-BR": return { img: "Imagem", vid: "Vídeo", aud: "Áudio", doc: "Documento", sep: ", " };
        case "ru": return { img: "Изображение", vid: "Видео", aud: "Аудио", doc: "Документ", sep: ", " };
        case "es": return { img: "Imagen", vid: "Video", aud: "Audio", doc: "Documento", sep: ", " };
        case "de": return { img: "Bild", vid: "Video", aud: "Audio", doc: "Dokument", sep: ", " };
        case "fr": return { img: "Image", vid: "Vidéo", aud: "Audio", doc: "Document", sep: ", " };
        case "id": return { img: "Gambar", vid: "Video", aud: "Audio", doc: "Dokumen", sep: ", " };
        case "th": return { img: "รูปภาพ", vid: "วิดีโอ", aud: "เสียง", doc: "เอกสาร", sep: ", " };
        case "it": return { img: "Immagine", vid: "Video", aud: "Audio", doc: "Documento", sep: ", " };
        case "pl": return { img: "Obraz", vid: "Wideo", aud: "Audio", doc: "Dokument", sep: ", " };
        case "ar": return { img: "صورة", vid: "فيديو", aud: "صوت", doc: "مستند", sep: "، " };
        case "uk": return { img: "Зображення", vid: "Відео", aud: "Аудіо", doc: "Документ", sep: ", " };
        case "he": return { img: "תמונה", vid: "וידאו", aud: "שמע", doc: "מסמך", sep: ", " };
        case "ms": return { img: "Imej", vid: "Video", aud: "Audio", doc: "Dokumen", sep: ", " };
        default: return { img: "图片", vid: "视频", aud: "音频", doc: "文档", sep: "、" };
      }
    })();

    const mergedLines = items.map((it, idx) => {
      const num = idx + 1;
      const rawText = String(it.text || "");
      const hRange = typeof findFirstAttachmentHeaderRange === "function"
        ? findFirstAttachmentHeaderRange(rawText)
        : (() => {
            const idx = rawText.indexOf(headerMarker);
            return idx >= 0 ? { start: idx, end: idx + headerMarker.length } : null;
          })();
      const body = (hRange ? rawText.slice(0, hRange.start) : rawText).trim();
      const attLines = hRange
        ? rawText.slice(hRange.end).split("\n").map((l) => l.trim()).filter((l) => l.startsWith("- "))
        : [];
      const badgeParts = [];

      const mLen = Array.isArray(it.media) ? it.media.length : 0;
      const uLen = this._filterImageUrls(it.imageUrls).length;
      const imgCount = Math.max(mLen, uLen);
      if (imgCount > 0) {
        const s = imgCursor;
        const e = imgCursor + imgCount - 1;
        imgCursor += imgCount;
        badgeParts.push(
          imgCount === 1
            ? `${attTagSpec.img}${s}`
            : (imgCount === 2 ? `${attTagSpec.img}${s}${attTagSpec.sep}${attTagSpec.img}${e}` : `${attTagSpec.img}${s}-${e}`)
        );
      }

      for (const line of attLines) {
        if (!seenAttLines.has(line)) {
          seenAttLines.add(line);
          consolidatedAttLines.push(line);
        }
        const rawPath = line.replace(/^-\s*/, "").replace(/\s+\([^)]*\)\s*$/, "").trim();
        const base = rawPath.split(/[\\/]/).pop() || rawPath;
        const dispName = base.replace(/^[0-9a-f]{16}-/i, "");
        const ext = (dispName.split(".").pop() || "").toLowerCase();
        if (["mp4", "mov", "mkv", "webm", "avi", "m4v", "3gp"].includes(ext)) {
          badgeParts.push(`${attTagSpec.vid}${vidCursor++}: ${dispName}`);
        } else if (["mp3", "m4a", "wav", "aac", "flac", "ogg", "opus", "caf"].includes(ext)) {
          badgeParts.push(`${attTagSpec.aud}${audCursor++}: ${dispName}`);
        } else {
          badgeParts.push(`${attTagSpec.doc}${docCursor++}: ${dispName}`);
        }
      }

      const assetTag = badgeParts.length > 0 ? `(${badgeParts.join(attTagSpec.sep)})` : "";
      if (assetTag && body) return `[${num}] ${assetTag} ${body}`;
      if (assetTag) return `[${num}] ${assetTag}`;
      if (body) return `[${num}] ${body}`;
      return "";
    }).filter(Boolean);
    const mergedText = consolidatedAttLines.length > 0
      ? `${mergedLines.join("\n\n")}\n\n${headerMarker}\n${consolidatedAttLines.join("\n")}`
      : mergedLines.join("\n\n");

    const streamEl = document.getElementById("messages-stream");
    const tempId = `temp-user-merged-${Date.now()}`;
    if (streamEl && mergedText) {
      streamEl.insertAdjacentHTML("beforeend", `
        <div id="${tempId}" class="message-row user">
          <div class="bubble"><div>${escapeHtml(mergedText).replace(/\n/g, "<br>")}</div></div>
        </div>
      `);
      autoFollowStream = true;
      userIsNearBottom = true;
      markProgrammaticStreamScroll(220);
      streamEl.scrollTop = streamEl.scrollHeight;
    }

    try {
      if (currentTrajectories[targetCascadeId]) {
        currentTrajectories[targetCascadeId].status = "CASCADE_RUN_STATUS_RUNNING";
        currentTrajectories[targetCascadeId].needsInput = false;
      }
      updateChatControls(true, null, false);
      const dispatchClientMsgId = "web-merge-" + Date.now() + "-" + Math.random().toString(36).slice(2);
      const res = await fetch("/gateway/queue-mode/dispatch", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId: targetCascadeId,
          scope: "all",
          dispatchClientMessageId: dispatchClientMsgId,
        }),
      });
      if (!res.ok) {
        if (res.status === 404) {
          const mergedMedia = [];
          for (const it of items) {
            if (Array.isArray(it.media)) {
              for (const raw of it.media) {
                const cleaned = raw.includes(",") ? raw.split(",").slice(1).join(",") : raw;
                mergedMedia.push({ inlineData: cleaned, mimeType: "image/jpeg" });
              }
            }
          }
          const payload = {
            cascadeId: targetCascadeId,
            model: activeModel,
            items: [{ text: mergedText }],
            deliveryStrategy: 1,
          };
          if (mergedMedia.length > 0) payload.media = mergedMedia;
          await rpc("SendUserCascadeMessage", payload, { "X-Client-Message-Id": dispatchClientMsgId });
          for (const it of items) {
            if (it.id && !String(it.id).startsWith("queue-")) {
              rpc("DeleteAgentMessage", { messageId: it.id, recipient: targetCascadeId }, {}).catch(() => {});
            }
          }
        } else {
          const errText = await res.text().catch(() => "");
          throw new Error(errText || `HTTP ${res.status}`);
        }
      }
      if (!activeWs || activeWs.readyState !== WebSocket.OPEN) {
        connectStreamWs(targetCascadeId);
      }
    } catch (err) {
      const tempEl = document.getElementById(tempId);
      if (tempEl) tempEl.remove();
      this.queue = originalQueue;
      this.save();
      if (window.ErrorDiagnostics?.showChatErrorBanner) {
        window.ErrorDiagnostics.showChatErrorBanner(err, { action: "sendAllMergedNow" });
      }
    } finally {
      this._isDispatchingMerged = false;
    }
  },

  edit(id) {
    const item = this.queue.find(it => it.id === id);
    if (!item) return;

    const scopeKey = typeof getActiveDraftScopeKey === "function"
      ? getActiveDraftScopeKey()
      : (activeCascadeId ? window.MgyDraftsSync?.scopeForConversation?.(activeCascadeId) : "");
    // 1. Arm draft tombstone protection BEFORE removing from queue or mutating composer,
    //    so a delayed WS "sent" tombstone (or superseded_by_sent PUT) cannot wipe the restored draft.
    if (scopeKey) {
      window.MgyDraftsSync?.markRestoredFromUndo?.(scopeKey);
    }

    this.remove(id);

    // 2. Non-destructively merge slash commands without clobbering existing composer selections.
    const split = typeof splitLeadingSlashCommands === "function"
      ? splitLeadingSlashCommands(item.text || "")
      : { commands: [], rest: item.text || "" };
    if (split.commands.length > 0 && typeof slashState !== "undefined") {
      const existing = Array.isArray(slashState.selected) ? slashState.selected : [];
      const seen = new Set(existing.map((c) => String(c?.name || "").toLowerCase()));
      const mergedSlashes = [...existing];
      for (const cmd of split.commands) {
        const key = String(cmd?.name || "").toLowerCase();
        if (key && !seen.has(key)) {
          seen.add(key);
          mergedSlashes.push(cmd);
        }
      }
      slashState.selected = mergedSlashes;
      slashState.cascadeId = typeof currentSlashSessionKey === "function" ? currentSlashSessionKey() : activeCascadeId;
      if (typeof renderSlashChip === "function") renderSlashChip();
    }

    // 3. Non-destructively restore queued images (gateway /api/v1/attachments/<id> or inline base64).
    let restoredMediaCount = 0;
    if (typeof pendingImages !== "undefined" && Array.isArray(pendingImages)) {
      const existingAttIds = new Set(
        pendingImages.map((img) => String(img?.attachmentId || "").trim().toLowerCase()).filter(Boolean)
      );
      const existingBase64 = new Set(
        pendingImages.map((img) => String(img?.base64Data || "").trim()).filter(Boolean)
      );
      const maxTotal = (typeof MAX_ATTACHMENTS_PER_MESSAGE === "number" ? MAX_ATTACHMENTS_PER_MESSAGE : 24);
      const currentAttCount = typeof pendingAttachments !== "undefined" && Array.isArray(pendingAttachments)
        ? pendingAttachments.length
        : 0;
      const cleanUrls = this._filterImageUrls(item.imageUrls);
      for (const rawUrl of cleanUrls) {
        if (pendingImages.length + currentAttCount >= maxTotal) break;
        const attId = this._extractGatewayAttachmentId(rawUrl);
        if (!attId || existingAttIds.has(attId)) continue;
        existingAttIds.add(attId);
        pendingImages.push({
          id: attId,
          attachmentId: attId,
          name: `${attId}.jpg`,
          mimeType: "image/jpeg",
          sizeBytes: 0,
          sha256: "",
          gatewayPath: "",
          estimatedTokens: 0,
          base64Data: "",
          previewUrl: "",
          thumbUrl: `/api/v1/attachments/${encodeURIComponent(attId)}?preview=thumb`,
          uploading: false,
        });
        restoredMediaCount++;
      }
      if (restoredMediaCount === 0 && Array.isArray(item.media) && item.media.length > 0) {
        for (let idx = 0; idx < item.media.length; idx++) {
          if (pendingImages.length + currentAttCount >= maxTotal) break;
          const raw = String(item.media[idx] || "").trim();
          if (!raw) continue;
          const isDataUrl = /^data:/i.test(raw);
          const b64 = isDataUrl ? raw.split(",").slice(1).join(",") : raw;
          if (!b64 || existingBase64.has(b64)) continue;
          existingBase64.add(b64);
          const mimeMatch = isDataUrl ? raw.match(/^data:([^;]+);/i) : null;
          const mimeType = mimeMatch && mimeMatch[1] ? mimeMatch[1] : "image/jpeg";
          pendingImages.push({
            id: `queue-img-${Date.now()}-${idx}`,
            attachmentId: "",
            name: `image_${idx + 1}.jpg`,
            mimeType,
            sizeBytes: Math.floor((b64.length * 3) / 4),
            base64Data: b64,
            dataUrl: isDataUrl ? raw : `data:${mimeType};base64,${b64}`,
            previewUrl: "",
            thumbUrl: "",
            uploading: false,
          });
          restoredMediaCount++;
        }
      }
      if (restoredMediaCount > 0 && typeof renderImagePreviews === "function") {
        renderImagePreviews();
      }
    }

    // 4. Non-destructively merge text into composer (and expanded textarea if open),
    //    then persist to MgyDraftsSync and force-push so any prior "sent" tombstone is cleared.
    const inputEl = document.getElementById("chat-input");
    const expOverlay = document.getElementById("composer-expand-overlay");
    const expInput = document.getElementById("composer-expand-textarea");
    const isExpOpen = Boolean(expOverlay && expInput && !expOverlay.classList.contains("hidden"));
    const baseText = isExpOpen ? expInput.value : (inputEl ? inputEl.value : "");
    const nextText = this._mergeEditedText(baseText, split.rest);

    if (inputEl) {
      inputEl.value = nextText;
      inputEl.style.height = "auto";
      if (nextText) {
        inputEl.style.height = Math.min(inputEl.scrollHeight, 120) + "px";
      }
    }
    if (isExpOpen && expInput) {
      expInput.value = nextText;
    }

    if (typeof draftDebounceTimer !== "undefined") {
      clearTimeout(draftDebounceTimer);
    }
    if (scopeKey && window.MgyDraftsSync) {
      const descriptors = typeof collectDescriptorsFromMediaLists === "function"
        ? collectDescriptorsFromMediaLists(
            typeof pendingImages !== "undefined" ? pendingImages : [],
            typeof pendingAttachments !== "undefined" ? pendingAttachments : []
          )
        : [];
      const meta = typeof getActiveDraftMeta === "function" ? getActiveDraftMeta(scopeKey) : null;
      if (nextText.trim() || descriptors.length > 0) {
        const patch = { text: nextText, attachments: descriptors };
        if (meta && typeof meta === "object") {
          if (typeof meta.workspaceUri === "string") patch.workspaceUri = meta.workspaceUri;
          if (typeof meta.workspaceName === "string") patch.workspaceName = meta.workspaceName;
          if (typeof meta.title === "string") patch.title = meta.title;
        }
        window.MgyDraftsSync.updateDraft(scopeKey, patch, { immediate: false });
        window.MgyDraftsSync.forcePushRestoredDraft(scopeKey);
      }
    } else if (activeCascadeId && typeof DraftManager !== "undefined" && typeof DraftManager.set === "function") {
      DraftManager.set(activeCascadeId, nextText);
    }

    const focusTarget = isExpOpen && expInput ? expInput : inputEl;
    if (focusTarget) {
      try {
        focusTarget.focus();
        const len = focusTarget.value.length;
        focusTarget.setSelectionRange?.(len, len);
      } catch (_) {}
    }
    const isRunning = isCascadeRunning(activeCascadeId);
    updateChatControls(isRunning, null, false);
    window.Phase3?.syncExpandInputButton?.();
    window.Phase3?.syncHoldVoiceUi?.();
  },

  managedQueueEnabled: false,
  queueMode: "merge",
  deliveryStrategy: "queue",

  getDeliveryStrategy() {
    return this.deliveryStrategy === "immediate" ? "immediate" : "queue";
  },

  isImmediateDeliveryStrategy() {
    return this.deliveryStrategy === "immediate";
  },

  setDeliveryStrategy(strategy) {
    const norm = strategy === "immediate" ? "immediate" : "queue";
    if (this.deliveryStrategy !== norm) {
      this.deliveryStrategy = norm;
      this.render();
    }
  },

  isManagedQueueEnabled() {
    return Boolean(this.managedQueueEnabled);
  },

  setManagedQueueEnabled(enabled) {
    const next = Boolean(enabled);
    if (this.managedQueueEnabled !== next) {
      this.managedQueueEnabled = next;
      this.render();
    }
  },

  setQueueMode(mode) {
    const norm = mode === "sequential" ? "sequential" : "merge";
    if (this.queueMode !== norm) {
      this.queueMode = norm;
      this.render();
    }
  },

  async selectQueueMode(mode) {
    const next = mode === "sequential" ? "sequential" : "merge";
    if (this.queueMode === next) return;
    this.queueMode = next;
    this.render();
    if (!activeCascadeId) return;
    try {
      const res = await fetch("/gateway/queue-mode", {
        method: "PUT",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId: activeCascadeId, mode: next }),
      });
      if (res.ok) {
        const d = await res.json().catch(() => null);
        if (d && d.mode) this.setQueueMode(d.mode);
      }
    } catch (_) {}
  },

  async toggleQueueMode() {
    const next = this.queueMode === "sequential" ? "merge" : "sequential";
    return this.selectQueueMode(next);
  },

  getAggregateDeliveryStatus() {
    let sawConfirming = false;
    let sawDelivered = false;
    for (const it of this.queue) {
      const st = this.getDeliveryStatus(it);
      if (st === "sending") return "sending";
      if (st === "confirming") sawConfirming = true;
      if (st === "delivered") sawDelivered = true;
    }
    if (sawConfirming) return "confirming";
    if (sawDelivered) return "delivered";
    return "";
  },

  openPreview(id) {
    const idx = this.queue.findIndex((it) => String(it.id) === String(id));
    if (idx < 0) return;
    const item = this.queue[idx];
    const total = this.queue.length;
    const hasPrev = idx > 0;
    const hasNext = idx < total - 1;
    const isMerge = this.isManagedQueueEnabled() && this.queueMode !== "sequential";
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    let modal = document.getElementById("mgy-queued-preview-modal");
    if (modal) modal.remove();
    modal = document.createElement("div");
    modal.id = "mgy-queued-preview-modal";
    modal.className = "mgy-queued-preview-modal";

    const mediaImgs = [];
    if (Array.isArray(item.media) && item.media.length > 0) {
      for (const raw of item.media) {
        if (!raw) continue;
        mediaImgs.push(raw.startsWith("data:") ? raw : `data:image/jpeg;base64,${raw}`);
      }
    } else {
      const cleanUrls = this._filterImageUrls(item.imageUrls);
      for (const u of cleanUrls) {
        mediaImgs.push(typeof resolveMediaRawUrl === "function" ? resolveMediaRawUrl(u) : u);
      }
    }
    const mediaHtml = mediaImgs.length > 0
      ? `<div class="mgy-queued-preview-media">${mediaImgs.map((src) => `<img src="${escapeHtml(src)}" data-action="preview-image" data-src="${escapeHtml(src)}" alt="attachment" />`).join("")}</div>`
      : "";
    const rawId = item.id;
    const navHtml = total > 1
      ? `<div class="mgy-queued-preview-nav">
          <button type="button" class="queued-mode-pill" data-preview-nav="prev" ${hasPrev ? "" : "disabled"}>‹ ${escapeHtml(tr("上一条"))}</button>
          <span class="mgy-queued-preview-pos">${idx + 1} / ${total}</span>
          <button type="button" class="queued-mode-pill" data-preview-nav="next" ${hasNext ? "" : "disabled"}>${escapeHtml(tr("下一条"))} ›</button>
        </div>`
      : "";
    const sendBtnHtml = isMerge
      ? ""
      : `<button type="button" class="queued-mode-pill" data-preview-act="send" style="background:var(--ios-blue);color:#fff">${escapeHtml(tr("立即发送"))}</button>`;
    modal.innerHTML = `
      <div class="mgy-queued-preview-card" role="dialog" aria-modal="true">
        <div class="mgy-queued-preview-head">
          <span>${escapeHtml(tr("队列消息预览"))}</span>
          <button type="button" class="queued-icon-btn" data-close-preview="1" aria-label="${escapeHtml(tr("关闭"))}">✕</button>
        </div>
        ${navHtml}
        <div class="mgy-queued-preview-body">
          ${mediaHtml}
          <div class="mgy-queued-preview-text">${escapeHtml(item.text || "")}</div>
        </div>
        <div class="mgy-queued-preview-actions">
          <button type="button" class="queued-mode-pill" data-preview-act="delete" style="color:var(--ios-red)">${escapeHtml(tr("删除"))}</button>
          <button type="button" class="queued-mode-pill" data-preview-act="edit">${escapeHtml(tr("编辑"))}</button>
          ${sendBtnHtml}
        </div>
      </div>
    `;
    modal.addEventListener("click", (e) => {
      if (e.target === modal || e.target.closest("[data-close-preview]")) {
        modal.remove();
        return;
      }
      const navBtn = e.target.closest("[data-preview-nav]");
      if (navBtn) {
        const dir = navBtn.getAttribute("data-preview-nav");
        const nextIdx = dir === "prev" ? idx - 1 : idx + 1;
        if (nextIdx >= 0 && nextIdx < this.queue.length) {
          this.openPreview(this.queue[nextIdx].id);
        }
        return;
      }
      const img = e.target.closest("img[data-src]");
      if (img && typeof window.openImagePreview === "function") {
        window.openImagePreview(img.getAttribute("data-src"));
        return;
      }
      const actBtn = e.target.closest("[data-preview-act]");
      if (actBtn) {
        const act = actBtn.getAttribute("data-preview-act");
        modal.remove();
        if (act === "send") this.sendNow(rawId);
        else if (act === "edit") this.edit(rawId);
        else if (act === "delete") this.remove(rawId);
      }
    });
    document.body.appendChild(modal);
  },

  toggleExpand() {
    this.isExpanded = !this.isExpanded;
    if (activeCascadeId) {
      localStorage.setItem(`queued-messages-card-expanded-${activeCascadeId}`, String(this.isExpanded));
    }
    const streamEl = document.getElementById("messages-stream");
    const shouldPin = Boolean(streamEl && (autoFollowStream || userIsNearBottom));
    this.render();
    if (shouldPin && streamEl) {
      const startedAt = performance.now();
      const pinFrame = () => {
        isProgrammaticScroll = true;
        streamEl.scrollTop = Math.max(0, streamEl.scrollHeight - streamEl.clientHeight);
        if (performance.now() - startedAt < 340) {
          requestAnimationFrame(pinFrame);
        } else {
          requestAnimationFrame(() => { isProgrammaticScroll = false; });
        }
      };
      requestAnimationFrame(pinFrame);
    }
  },

  onAgentCompleted() {
    // Upstream LanguageServer automatically triggers WHEN_IDLE queued messages.
    // Client-side auto-dispatch is disabled to prevent duplicate triggers.
  },

  render() {
    const cardEl = document.getElementById("queued-messages-card");
    const countEl = document.getElementById("queued-badge-count");
    const wrapperEl = document.getElementById("queued-content-wrapper");
    const arrowEl = cardEl?.querySelector(".expand-arrow");
    const listEl = document.getElementById("queued-items-list");
    if (!cardEl || !countEl || !wrapperEl || !listEl) return;

    if (this.queue.length === 0) {
      if (this._lastRenderSig === "empty" && cardEl.classList.contains("hidden")) return;
      cardEl.classList.add("hidden");
      listEl.innerHTML = "";
      this._lastRenderSig = "empty";
      this._lastListSig = "";
      return;
    }

    const blockers = [];
    if (typeof SubagentManager !== "undefined" && Array.isArray(SubagentManager.list)) {
      for (const sa of SubagentManager.list) {
        if (sa && sa.status === "running") {
          const name = (sa.role || sa.typeName || "").trim();
          if (name) blockers.push(name);
        }
      }
    }
    const rTasks = (typeof RunningTasksManager !== "undefined" && Array.isArray(RunningTasksManager.tasks))
      ? RunningTasksManager.tasks : [];
    const nonDaemon = rTasks.filter((t) => !t.isDaemon);
    const localizeToolFallback = (name) => {
      const tr = (s) => (typeof t === "function" ? t(s) : s);
      switch (String(name || "").toLowerCase()) {
        case "run_command": return tr("运行命令");
        case "browser": return tr("浏览器任务");
        case "research": return tr("代码检索");
        case "search_web": return tr("网页搜索");
        default: return String(name || "");
      }
    };
    for (const task of (nonDaemon.length > 0 ? nonDaemon : rTasks)) {
      const raw = (task.toolSummary || task.commandLine || localizeToolFallback(task.toolName) || "").trim();
      if (raw) blockers.push(raw.length > 18 ? raw.slice(0, 18) + "…" : raw);
    }
    let subText = "当前任务完成后自动发送";
    let subColor = "";
    if (blockers.length > 0) {
      const uiLang = typeof getDesktopUiLangWeb === "function" ? getDesktopUiLangWeb() : "zh";
      const sep = (uiLang === "zh" || uiLang === "zh-Hant") ? "、" : (uiLang === "ja" ? "・" : ", ");
      const head = blockers.slice(0, 2).join(sep);
      subText = blockers.length > 2
        ? `等待 ${head} 等${blockers.length}项完成后出列`
        : `等待 ${head} 完成后出列`;
      subColor = "#f59e0b";
    }

    const aggDelivery = this.getAggregateDeliveryStatus();
    const listSig = JSON.stringify(this.queue.map(it => [
      String(it.id ?? ""),
      it.text || "",
      it.media && it.media.length > 0 ? `${it.media.length}:${String(it.media[0]).slice(0, 32)}` : "",
      it.imageUrls && it.imageUrls.length > 0 ? it.imageUrls[0] : "",
      this.getDeliveryStatus(it),
    ]));
    const managedOn = this.isManagedQueueEnabled();
    const isMerge = managedOn && this.queueMode !== "sequential";
    const fullSig = `${this.isExpanded ? 1 : 0}|${managedOn ? 1 : 0}|${this.queueMode}|${aggDelivery}|${this.queue.length}|${subText}|${listSig}`;
    if (fullSig === this._lastRenderSig && !cardEl.classList.contains("hidden")) {
      return;
    }
    this._lastRenderSig = fullSig;

    cardEl.classList.remove("hidden");
    countEl.textContent = this.queue.length;

    const headerDelivEl = document.getElementById("queued-header-delivery");
    if (headerDelivEl) {
      if (!this.isExpanded && aggDelivery) {
        headerDelivEl.innerHTML = buildUserDeliveryStatusHtml(aggDelivery, true);
        headerDelivEl.classList.remove("hidden");
      } else {
        headerDelivEl.innerHTML = "";
        headerDelivEl.classList.add("hidden");
      }
    }

    const tr = (s) => (typeof t === "function" ? t(s) : s);

    const modeBadgeEl = document.getElementById("queued-mode-badge");
    if (modeBadgeEl) {
      modeBadgeEl.classList.toggle("hidden", !managedOn);
      if (managedOn) {
        modeBadgeEl.textContent = tr(isMerge ? "合并模式" : "逐个模式");
        modeBadgeEl.classList.toggle("is-merge", isMerge);
      }
    }

    const compactSendBtnEl = document.getElementById("btn-queued-compact-send");
    if (compactSendBtnEl) {
      compactSendBtnEl.textContent = tr("立即发送");
      compactSendBtnEl.classList.toggle("hidden", !(isMerge && this.isExpanded && this.queue.length > 0));
    }

    const expandLabelEl = document.getElementById("queued-expand-label");
    if (expandLabelEl) {
      expandLabelEl.textContent = tr(this.isExpanded ? "收起" : "展开");
    }

    const topStatusEl = document.getElementById("queued-top-status");
    if (topStatusEl) {
      topStatusEl.classList.toggle("is-blocking", Boolean(subColor));
      topStatusEl.innerHTML = `${subColor ? '<span class="queued-blocking-dot"></span>' : ""}<span>${escapeHtml(tr(subText))}</span>`;
    }

    const modeBarEl = document.getElementById("queued-mode-bar");
    if (modeBarEl) {
      if (managedOn) {
        modeBarEl.classList.remove("hidden");
        modeBarEl.innerHTML = `
          <div class="queued-mode-segmented" role="tablist">
            <button type="button" class="queued-mode-seg ${isMerge ? "active" : ""}" data-action="queue-select-mode" data-mode="merge">${escapeHtml(tr("合并发送"))}</button>
            <button type="button" class="queued-mode-seg ${!isMerge ? "active" : ""}" data-action="queue-select-mode" data-mode="sequential">${escapeHtml(tr("逐个发送"))}</button>
          </div>
        `;
      } else {
        modeBarEl.innerHTML = "";
        modeBarEl.classList.add("hidden");
      }
    }

    const mergeFooterEl = document.getElementById("queued-merge-footer");
    if (mergeFooterEl) {
      if (isMerge && this.queue.length > 0) {
        const btnLabel = this.queue.length > 1
          ? `${tr("合并并立即发送")} (${this.queue.length})`
          : tr("立即发送");
        mergeFooterEl.innerHTML = `<button type="button" class="queued-merge-send-btn" data-action="queue-send-all-merged">${escapeHtml(btnLabel)}</button>`;
        mergeFooterEl.classList.remove("hidden");
      } else {
        mergeFooterEl.innerHTML = "";
        mergeFooterEl.classList.add("hidden");
      }
    }

    if (this.isExpanded) {
      wrapperEl.classList.remove("collapsed");
      arrowEl?.classList.remove("collapsed");
    } else {
      wrapperEl.classList.add("collapsed");
      arrowEl?.classList.add("collapsed");
    }

    listEl.classList.toggle("is-merge-group", isMerge);
    const renderKey = `${managedOn ? (isMerge ? "M" : "S") : "C"}|${listSig}`;
    if (renderKey === this._lastListSig && listEl.children.length === this.queue.length) {
      return;
    }
    this._lastListSig = renderKey;

    listEl.innerHTML = this.queue.map((item, idx) => {
      let thumbHtml = "";
      const cleanImgUrls = this._filterImageUrls(item.imageUrls);
      if (item.media && item.media.length > 0) {
        const raw = item.media[0];
        const src = raw.startsWith("data:") ? raw : `data:image/jpeg;base64,${raw}`;
        thumbHtml = `<img class="queued-item-thumb" src="${escapeHtml(src)}" alt="attachment" />`;
      } else if (cleanImgUrls.length > 0) {
        const thumbSrc = typeof resolveThumbnailRawUrl === "function" ? resolveThumbnailRawUrl(cleanImgUrls[0]) : cleanImgUrls[0];
        thumbHtml = `<img class="queued-item-thumb" src="${escapeHtml(thumbSrc)}" alt="attachment" />`;
      }
      const safeId = escapeHtml(String(item.id ?? ""));
      const qDeliveryStatus = this.getDeliveryStatus(item);
      const qDeliveryHtml = qDeliveryStatus ? buildUserDeliveryStatusHtml(qDeliveryStatus, true) : "";
      const indexBadge = isMerge
        ? `<span class="queued-idx-tag is-merge">[${idx + 1}]</span>`
        : `<span class="queued-idx-tag">#${idx + 1}</span>${idx === 0 ? `<span class="queued-next-pill">${escapeHtml(tr("下一条"))}</span>` : ""}`;
      const sendNowBtnHtml = isMerge
        ? ""
        : `<button class="queued-icon-btn btn-send-now" data-action="queue-send" data-id="${safeId}" title="${escapeHtml(tr("立即发送"))}" aria-label="${escapeHtml(tr("立即发送"))}">
            <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor">
              <path d="M665.08-450H180v-60H665.08L437.23-737.85L480-780L780-480L480-180l-42.77-42.15L665.08-450Z"></path>
            </svg>
          </button>`;
      return `
      <div class="queued-item-row" data-id="${safeId}">
        ${thumbHtml}
        <div class="queued-item-main" data-action="queue-preview" data-id="${safeId}">
          <div class="queued-item-line">${indexBadge}<span class="queued-item-text">${escapeHtml(item.text || (thumbHtml ? tr("图片") : ""))}</span></div>
          ${qDeliveryHtml}
        </div>
        <div class="queued-actions" data-testid="queued-decorators">
          ${sendNowBtnHtml}
          <button class="queued-icon-btn btn-edit" data-action="queue-edit" data-id="${safeId}" title="${escapeHtml(tr("编辑"))}" aria-label="${escapeHtml(tr("编辑"))}">
            <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor">
              <path d="M200-200h50.46L659.92-609.46l-50.46-50.46L200-250.46V-200Zm-60,60V-275.38L667.62-802.77q9.07-8.24 20.04-12.74T710.65-820t23.31,4.27t19.97,13.58l48.85,49.46q9.31,8.69 13.27,20T820-710.07q0,12.07-4.12,23.03T802.77-667L275.38-140H140ZM760.38-710.15l-50.23-50.23l50.23,50.23Zm-126.13,75.9l-24.79-25.67l50.46,50.46l-25.67-24.79Z"></path>
            </svg>
          </button>
          <button class="queued-icon-btn btn-delete" data-action="queue-remove" data-id="${safeId}" title="${escapeHtml(tr("删除"))}" aria-label="${escapeHtml(tr("删除"))}">
            <svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 -960 960 960" fill="currentColor">
              <path d="M292.31-140q-29.92,0-51.11-21.19T220-212.31V-720H180v-60H360v-35.38H600V-780H780v60H740v507.69Q740-182 719-161t-51.31,21H292.31ZM680-720H280v507.69q0,5.39 3.46,8.85t8.85,3.46H667.69q4.62,0 8.46-3.85t3.85-8.46V-720ZM376.16-280h60V-640h-60v360Zm147.69,0h60V-640h-60v360ZM280-720v507.69q0,5.39 0,8.85t0,3.46q0,0 0-3.46t0-8.85V-720Z"></path>
            </svg>
          </button>
        </div>
      </div>
    `;}).join("");
  }
};

// 语音连接失败后「一键排查」发送给智能体的预设提示词（按当前界面语言选择 zh / en / ja，三端保持一致）
const VOICE_TROUBLESHOOT_SHOWN_KEY = "ag_voice_troubleshoot_bubble_shown";

function getVoiceTroubleshootPrompt() {
  const lang = (typeof window !== "undefined" && window.I18n && typeof window.I18n.getLanguage === "function")
    ? window.I18n.getLanguage()
    : "en";
  if (lang === "zh-Hant") {
    return [
      "【任務】排查「本機無法使用語音（Gemini Live）功能」的問題。",
      "",
      "【現象】",
      "- 即時語音通話無法建立或意外中斷，介面提示無法連線（如「Couldn't connect / Try again」）",
      "",
      "【請按順序排查】",
      "1. 登入與授權：",
      "   - 檢查目前登入態的 OAuth Scope 是否完整；舊登入態可能缺少語音所需權限",
      "   - 如需重新授權，先退出 Antigravity，將 jetski-standalone-oauth-token 檔案重新命名或移走，再重新啟動並登入以取得完整 Scope",
      "2. 網路、防火牆與代理長連線：",
      "   - 語音依賴對 *.googleapis.com 的雙向串流長連線（HTTP/2 / gRPC bidi stream）",
      "   - 檢查目前網路、VPN、防火牆或代理是否攔截或中斷了 HTTP/2 與 gRPC 長連線",
      "   - 檢查日誌中是否出現 context canceled while waiting for connections 或連線逾時特徵",
      "3. 系統麥克風：",
      "   - 確認系統麥克風權限已授予桌面用戶端，且預設輸入裝置正常、未被其他程式佔用",
      "4. 閘道鏈路：",
      "   - 檢查本機閘道語音 WebSocket（/voice/ws）鏈路與日誌（mgy 執行輸出）",
      "   - 若上游 /voice/ws 回傳 HTTP 404，表示目前後端未開啟即時語音中繼（例如 agy CLI 的 remote-control serve 模式）",
      "",
      "【輸出要求】",
      "- 先給出根因判斷與證據（日誌或命令輸出），再提供修復步驟",
      "- 能自動修復的直接修復；涉及修改設定、重新啟動服務或重新登入的，先說明再執行",
      "- 修復後驗證語音是否恢復正常"
    ].join("\n");
  }
  if (lang === "zh-CN") {
    return [
      "【任务】排查「本机无法使用语音（Gemini Live）功能」的问题。",
      "",
      "【现象】",
      "- 实时语音通话无法建立或意外中断，界面提示无法连接（如 “Couldn't connect / Try again”）",
      "",
      "【请按顺序排查】",
      "1. 登录与授权：",
      "   - 检查当前登录态的 OAuth Scope 是否完整；旧登录态可能缺少语音所需权限",
      "   - 如需重新授权，先退出 Antigravity，将 jetski-standalone-oauth-token 文件重命名或移走，再重新启动并登录以拉取完整 Scope",
      "2. 网络、防火墙与代理长连接：",
      "   - 语音依赖对 *.googleapis.com 的双向流式长连接（HTTP/2 / gRPC bidi stream）",
      "   - 检查当前网络、VPN 或防火墙是否拦截了该长连接；如本机使用代理工具（如 Clash / Sing-box 等），确认已开启 TUN 模式或支持 HTTP/2 与 gRPC 转发",
      "   - 检查日志中是否出现 context canceled while waiting for connections 或连接超时特征",
      "3. 系统麦克风：",
      "   - 确认系统麦克风权限已授予桌面客户端，且默认输入设备正常、未被其他程序占用",
      "4. 网关链路：",
      "   - 检查本地网关语音 WebSocket（/voice/ws）链路与日志（mgy 会话输出）",
      "   - 若上游 /voice/ws 返回 HTTP 404，说明当前后端未启用实时语音中继（例如 agy CLI 的 remote-control serve 模式）",
      "",
      "【输出要求】",
      "- 先给出根因判断与证据（日志或命令输出），再给修复步骤",
      "- 能自动修复的直接修复；涉及改配置、重启服务或重新登录的，先说明再执行",
      "- 修复后验证语音是否恢复"
    ].join("\n");
  }
  if (lang === "ja") {
    return [
      "【タスク】このPCでリアルタイム音声（Gemini Live）に接続できない・途中で切断される原因を調査してください。",
      "",
      "【現象】",
      "- 音声通話の接続に失敗する、または予期せず切断される（「Couldn't connect / Try again」など）。",
      "",
      "【確認手順（上から順に）】",
      "1. ログイン状態と OAuth 権限：",
      "   - 現在の OAuth トークンに音声機能に必要なスコープが揃っているか確認してください（古いセッションでは権限が不足している場合があります）。",
      "   - 再認可が必要な場合は、Antigravity を完全に終了し、`jetski-standalone-oauth-token` をリネームまたは移動してから再起動・再ログインして全権限を取得してください。",
      "2. ネットワーク・ファイアウォール・VPN（HTTP/2・gRPC 接続）：",
      "   - 音声機能は `*.googleapis.com` への双方向ストリーミング通信（HTTP/2 / gRPC）を使用します。",
      "   - ネットワーク環境、VPN、ファイアウォール、またはプロキシが HTTP/2・gRPC の常時接続を遮断・切断していないか確認してください。",
      "   - ログに `context canceled while waiting for connections` などのタイムアウト・切断エラーが出ていないか確認してください。",
      "3. PC のマイク設定：",
      "   - OS のマイクアクセス権限がデスクトップアプリに許可されていること、および既定の入力デバイスが正常で他アプリに占有されていないことを確認してください。",
      "4. ゲートウェイ接続：",
      "   - ローカルゲートウェイの `/voice/ws` WebSocket 経路および `mgy` ログを確認してください。",
      "   - 上流の `/voice/ws` が HTTP 404 を返す場合、現在のバックエンド（`agy remote-control serve` など）でリアルタイム音声リレーが無効になっています。",
      "",
      "【出力要件】",
      "- まず原因の特定結果と根拠（ログやコマンド出力）を示し、その後に修復手順を提示してください。",
      "- 安全に自動修復できる項目はそのまま対応し、設定変更・サービス再起動・再ログインが必要な場合は事前に説明してから実行してください。",
      "- 修復後、音声機能が正常に復旧したか確認してください。"
    ].join("\n");
  }
  if (lang === "tr") {
    return [
      "[Görev] Bu bilgisayarda gerçek zamanlı ses (Gemini Live) bağlantısının neden kurulamadığını veya beklenmedik şekilde kesildiğini teşhis et.",
      "",
      "[Belirtiler]",
      "- Sesli arama bağlanamıyor veya beklenmedik biçimde kesiliyor (örn. \"Couldn't connect / Try again\").",
      "",
      "[Sorun Giderme Adımları (sırayla)]",
      "1. Oturum Açma ve OAuth Scope:",
      "   - Mevcut OAuth token'ının gerekli tüm ses izin kapsamlarını (scope) içerip içermediğini kontrol et; eski oturumlarda ses izinleri eksik olabilir.",
      "   - Yeniden yetkilendirme gerekiyorsa Antigravity'yi tamamen kapat, `jetski-standalone-oauth-token` dosyasını yeniden adlandır veya taşı, ardından tekrar başlatıp giriş yaparak tam kapsamları al.",
      "2. Ağ, Güvenlik Duvarı, VPN ve gRPC Akışı:",
      "   - Gerçek zamanlı ses, `*.googleapis.com` adresine çift yönlü kalıcı HTTP/2 / gRPC akışı gerektirir.",
      "   - Ağ, VPN, kurumsal güvenlik duvarı veya proxy'nin HTTP/2 / gRPC bağlantılarını engelleyip engellemediğini kontrol et.",
      "   - Günlüklerde `context canceled while waiting for connections` gibi zaman aşımı veya akış hataları ara.",
      "3. Sistem Mikrofonu:",
      "   - Masaüstü istemcisine sistem mikrofon izninin verildiğini ve varsayılan giriş aygıtının etkin olup başka bir uygulama tarafından kilitlenmediğini doğrula.",
      "4. Yerel Ağ Geçidi Bağlantısı:",
      "   - Yerel ağ geçidi `/voice/ws` WebSocket rölesini ve yukarı akış hataları için `mgy` günlüklerini incele.",
      "   - Yukarı akış `/voice/ws` HTTP 404 döndürüyorsa bu arka uçta (örn. `agy remote-control serve`) gerçek zamanlı ses rölesi devre dışıdır.",
      "",
      "[Çıktı Gereksinimleri]",
      "- Önce somut kanıtlarla (günlükler veya komut çıktıları) kök nedeni bildir, ardından düzeltme adımlarını paylaş.",
      "- Güvenli düzeltmeleri otomatik uygula; yapılandırma değişikliği, servis yeniden başlatma veya yeniden giriş gerekiyorsa önce açıkla.",
      "- Düzeltme sonrasında ses bağlantısının geri geldiğini doğrula."
    ].join("\n");
  }
  if (lang === "vi") {
    return [
      "[Nhiệm vụ] Chẩn đoán nguyên nhân giọng nói thời gian thực (Gemini Live) không thể kết nối hoặc bị ngắt đột ngột trên máy tính này.",
      "",
      "[Triệu chứng]",
      "- Cuộc gọi thoại không thể kết nối hoặc bị ngắt bất ngờ (ví dụ: \"Couldn't connect / Try again\").",
      "",
      "[Các bước kiểm tra (theo thứ tự)]",
      "1. Đăng nhập & OAuth Scope:",
      "   - Kiểm tra xem OAuth token hiện tại đã có đủ các quyền (scope) thoại cần thiết chưa; phiên cũ có thể thiếu quyền thoại.",
      "   - Nếu cần cấp quyền lại, hãy thoát hoàn toàn Antigravity, đổi tên hoặc di chuyển tệp `jetski-standalone-oauth-token`, sau đó mở lại và đăng nhập để lấy đầy đủ scope.",
      "2. Mạng, Tường lửa, VPN & Luồng gRPC:",
      "   - Giọng nói thời gian thực cần kết nối truyền phát hai chiều HTTP/2 / gRPC liên tục tới `*.googleapis.com`.",
      "   - Kiểm tra xem mạng, VPN, tường lửa hoặc proxy có chặn hay làm rớt kết nối HTTP/2 / gRPC không.",
      "   - Kiểm tra nhật ký xem có lỗi quá thời gian hoặc lỗi luồng như `context canceled while waiting for connections` không.",
      "3. Micro hệ thống:",
      "   - Xác nhận đã cấp quyền micro hệ thống cho ứng dụng máy tính và thiết bị đầu vào mặc định hoạt động bình thường, không bị ứng dụng khác chiếm dụng.",
      "4. Liên kết cổng kết nối cục bộ:",
      "   - Kiểm tra đường truyền WebSocket `/voice/ws` của cổng kết nối cục bộ và nhật ký `mgy` để tìm lỗi upstream.",
      "   - Nếu `/voice/ws` phía upstream trả về HTTP 404, backend hiện tại (ví dụ: `agy remote-control serve`) chưa bật chuyển tiếp giọng nói thời gian thực.",
      "",
      "[Yêu cầu đầu ra]",
      "- Nêu nguyên nhân gốc kèm bằng chứng cụ thể (nhật ký hoặc đầu ra lệnh) trước, rồi đưa ra các bước khắc phục.",
      "- Tự động sửa các mục an toàn; giải thích trước khi thay đổi cài đặt, khởi động lại dịch vụ hoặc đăng nhập lại.",
      "- Xác nhận tính năng giọng nói đã hoạt động trở lại sau khi sửa."
    ].join("\n");
  }
  if (lang === "ko") {
    return [
      "[작업] 이 컴퓨터에서 실시간 음성(Gemini Live) 연결이 실패하거나 예기치 않게 끊기는 원인을 진단하세요.",
      "",
      "[증상]",
      "- 음성 통화 연결이 되지 않거나 갑자기 중단됨 (예: \"Couldn't connect / Try again\").",
      "",
      "[점검 순서]",
      "1. 로그인 및 OAuth Scope:",
      "   - 현재 OAuth 토큰에 음성에 필요한 모든 권한(scope)이 포함되어 있는지 확인하세요. 이전 세션에는 음성 권한이 누락되었을 수 있습니다.",
      "   - 재인증이 필요하면 Antigravity를 완전히 종료하고 `jetski-standalone-oauth-token` 파일의 이름을 바꾸거나 이동한 뒤, 다시 실행하여 로그인해 전체 권한을 받으세요.",
      "2. 네트워크, 방화벽, VPN 및 gRPC 스트리밍:",
      "   - 실시간 음성은 `*.googleapis.com`과의 양방향 지속 HTTP/2 / gRPC 스트림 연결이 필요합니다.",
      "   - 네트워크, VPN, 방화벽 또는 프록시가 HTTP/2 / gRPC 연결을 차단하거나 끊는지 확인하세요.",
      "   - 로그에 `context canceled while waiting for connections` 같은 타임아웃 또는 스트림 오류가 있는지 확인하세요.",
      "3. 시스템 마이크:",
      "   - 데스크톱 앱에 시스템 마이크 권한이 허용되어 있고 기본 입력 장치가 정상이며 다른 앱이 점유하고 있지 않은지 확인하세요.",
      "4. 로컬 게이트웨이 경로:",
      "   - 로컬 게이트웨이의 `/voice/ws` WebSocket 릴레이와 `mgy` 로그에서 업스트림 오류를 확인하세요.",
      "   - 업스트림 `/voice/ws`가 HTTP 404를 반환하면 현재 백엔드(예: `agy remote-control serve`)에서 실시간 음성 릴레이가 비활성화되어 있습니다.",
      "",
      "[출력 요구사항]",
      "- 먼저 로그나 명령 출력 등 구체적 근거와 함께 근본 원인을 제시하고, 그다음 해결 단계를 안내하세요.",
      "- 안전한 수정은 바로 적용하되, 설정 변경·서비스 재시작·재로그인이 필요한 경우 먼저 설명한 뒤 진행하세요.",
      "- 수정 후 음성 연결이 정상 복구되었는지 확인하세요."
    ].join("\n");
  }
  if (lang === "pt-BR") {
    return [
      "[Tarefa] Diagnosticar por que a voz em tempo real (Gemini Live) não conecta ou é interrompida inesperadamente neste computador.",
      "",
      "[Sintomas]",
      "- Chamadas de voz falham ao conectar ou caem de forma inesperada (ex.: \"Couldn't connect / Try again\").",
      "",
      "[Etapas de verificação (em ordem)]",
      "1. Login e OAuth Scope:",
      "   - Verifique se o token OAuth atual inclui todos os escopos necessários para voz; sessões antigas podem não ter permissões de voz.",
      "   - Se for preciso reautorizar, encerre totalmente o Antigravity, renomeie ou mova o arquivo `jetski-standalone-oauth-token`, depois reabra e faça login novamente para renovar os escopos.",
      "2. Rede, Firewall, VPN e Streaming gRPC:",
      "   - A voz em tempo real exige streaming bidirecional persistente HTTP/2 / gRPC para `*.googleapis.com`.",
      "   - Verifique se a rede, VPN, firewall corporativo ou proxy está bloqueando ou derrubando conexões HTTP/2 / gRPC.",
      "   - Procure nos logs erros de tempo limite ou stream como `context canceled while waiting for connections`.",
      "3. Microfone do sistema:",
      "   - Confirme se a permissão de microfone do sistema foi concedida ao cliente desktop e se o dispositivo de entrada padrão está ativo e livre de outros apps.",
      "4. Rota do gateway local:",
      "   - Verifique o relay WebSocket `/voice/ws` do gateway local e os logs do `mgy` em busca de erros upstream.",
      "   - Se o `/voice/ws` upstream retornar HTTP 404, o relay de voz em tempo real está desativado neste backend (ex.: `agy remote-control serve`).",
      "",
      "[Requisitos de saída]",
      "- Informe primeiro a causa raiz com evidências concretas (logs ou saída de comandos) e depois os passos de correção.",
      "- Aplique correções seguras automaticamente; explique antes se precisar alterar configurações, reiniciar serviços ou refazer login.",
      "- Verifique se a voz voltou a funcionar após a correção."
    ].join("\n");
  }
  if (lang === "ru") {
    return [
      "[Задача] Выяснить, почему голосовой режим (Gemini Live) не подключается или неожиданно прерывается на этом компьютере.",
      "",
      "[Симптомы]",
      "- Голосовой вызов не устанавливается или обрывается (например, \"Couldn't connect / Try again\").",
      "",
      "[Шаги проверки (по порядку)]",
      "1. Авторизация и OAuth Scope:",
      "   - Проверьте, включает ли текущий OAuth-токен права для голоса; у старых сессий их может не быть.",
      "   - При необходимости переавторизации полностью закройте Antigravity, переименуйте или перенесите `jetski-standalone-oauth-token`, затем запустите снова и войдите заново.",
      "2. Сеть, брандмауэр, VPN и gRPC:",
      "   - Голосовой режим требует постоянного двустороннего HTTP/2 / gRPC-потока к `*.googleapis.com`.",
      "   - Проверьте, не блокирует ли сеть, VPN, брандмауэр или прокси соединения HTTP/2 / gRPC.",
      "   - Поищите в логах ошибки таймаута или потока, например `context canceled while waiting for connections`.",
      "3. Системный микрофон:",
      "   - Убедитесь, что у настольного клиента есть доступ к микрофону и устройство ввода по умолчанию активно и свободно.",
      "4. Локальный шлюз:",
      "   - Проверьте WebSocket-ретрансляцию `/voice/ws` и логи `mgy` на ошибки апстрима.",
      "   - Если `/voice/ws` возвращает HTTP 404, голосовой режим отключён на этом бэкенде (например, `agy remote-control serve`).",
      "",
      "[Требования к ответу]",
      "- Сначала укажите первопричину с доказательствами (логи или вывод команд), затем шаги исправления.",
      "- Безопасные исправления примените сразу; перед изменением настроек, перезапуском или повторным входом предупредите.",
      "- После исправления проверьте, что голосовая связь восстановилась."
    ].join("\n");
  }
  if (lang === "es") {
    return [
      "[Tarea] Diagnosticar por qué la voz en tiempo real (Gemini Live) no se conecta o se interrumpe inesperadamente en este equipo.",
      "",
      "[Síntomas]",
      "- Las llamadas de voz no conectan o se cortan de repente (p. ej., \"Couldn't connect / Try again\").",
      "",
      "[Pasos de verificación (en orden)]",
      "1. Inicio de sesión y alcances OAuth:",
      "   - Comprueba si el token OAuth actual incluye todos los permisos de voz; las sesiones antiguas pueden carecer de ellos.",
      "   - Si hace falta reautorizar, cierra Antigravity por completo, renombra o mueve `jetski-standalone-oauth-token`, vuelve a abrirlo e inicia sesión de nuevo.",
      "2. Red, firewall, VPN y streaming gRPC:",
      "   - La voz en tiempo real requiere streaming bidireccional persistente HTTP/2 / gRPC hacia `*.googleapis.com`.",
      "   - Comprueba si la red, VPN, firewall corporativo o proxy bloquea o corta las conexiones HTTP/2 / gRPC.",
      "   - Revisa los logs en busca de errores de tiempo de espera o flujo como `context canceled while waiting for connections`.",
      "3. Micrófono del sistema:",
      "   - Verifica que el cliente de escritorio tenga permiso de micrófono y que el dispositivo de entrada predeterminado esté activo y libre.",
      "4. Enlace del gateway local:",
      "   - Revisa la ruta WebSocket `/voice/ws` del gateway local y los logs de `mgy` por errores del upstream.",
      "   - Si `/voice/ws` devuelve HTTP 404, la voz en tiempo real está deshabilitada en este backend (p. ej., `agy remote-control serve`).",
      "",
      "[Requisitos de respuesta]",
      "- Indica primero la causa raíz con evidencia concreta (logs o salida de comandos) y luego los pasos de solución.",
      "- Aplica automáticamente correcciones seguras; avisa antes de cambiar ajustes, reiniciar servicios o volver a iniciar sesión.",
      "- Verifica que la voz vuelva a funcionar tras la corrección."
    ].join("\n");
  }
  if (lang === "de") {
    return [
      "[Aufgabe] Analysieren, warum Echtzeit-Sprache (Gemini Live) auf diesem Computer keine Verbindung herstellt oder unerwartet abbricht.",
      "",
      "[Symptome]",
      "- Sprachanrufe verbinden nicht oder brechen ab (z. B. \"Couldn't connect / Try again\").",
      "",
      "[Prüfschritte (in Reihenfolge)]",
      "1. Anmeldung & OAuth-Scopes:",
      "   - Prüfe, ob das aktuelle OAuth-Token alle nötigen Sprach-Scopes enthält; ältere Sitzungen haben sie oft nicht.",
      "   - Falls eine erneute Anmeldung nötig ist: Antigravity komplett beenden, `jetski-standalone-oauth-token` umbenennen oder verschieben, dann neu starten und anmelden.",
      "2. Netzwerk, Firewall, VPN & gRPC-Streaming:",
      "   - Echtzeit-Sprache benötigt dauerhaftes bidirektionales HTTP/2-/gRPC-Streaming zu `*.googleapis.com`.",
      "   - Prüfe, ob Netzwerk, VPN, Firewall oder Proxy HTTP/2-/gRPC-Verbindungen blockieren oder trennen.",
      "   - Suche in den Logs nach Timeout- oder Stream-Fehlern wie `context canceled while waiting for connections`.",
      "3. Systemmikrofon:",
      "   - Prüfe, ob der Desktop-Client Mikrofonzugriff hat und das Standard-Eingabegerät aktiv und nicht blockiert ist.",
      "4. Lokales Gateway:",
      "   - Prüfe das `/voice/ws`-WebSocket-Relay und die `mgy`-Logs auf Upstream-Fehler.",
      "   - Gibt `/voice/ws` HTTP 404 zurück, ist Echtzeit-Sprache in diesem Backend deaktiviert (z. B. `agy remote-control serve`).",
      "",
      "[Anforderungen an die Antwort]",
      "- Nenne zuerst die Ursache mit konkreten Belegen (Logs oder Befehlsausgaben) und dann die Lösungsschritte.",
      "- Sichere Korrekturen direkt anwenden; bei Konfigurationsänderungen, Neustarts oder Neuanmeldung vorher Bescheid geben.",
      "- Prüfe nach der Korrektur, ob Sprache wieder funktioniert."
    ].join("\n");
  }
  if (lang === "fr") {
    return [
      "[Tâche] Diagnostiquer pourquoi la voix en temps réel (Gemini Live) ne se connecte pas ou s'interrompt de manière inattendue sur cet ordinateur.",
      "",
      "[Symptômes]",
      "- Les appels vocaux échouent à la connexion ou se coupent brusquement (ex. : \"Couldn't connect / Try again\").",
      "",
      "[Étapes de vérification (dans l'ordre)]",
      "1. Connexion et scopes OAuth :",
      "   - Vérifie si le jeton OAuth actuel inclut toutes les autorisations vocales requises ; les anciennes sessions peuvent en être dépourvues.",
      "   - Si une réautorisation est nécessaire, quitte complètement Antigravity, renomme ou déplace `jetski-standalone-oauth-token`, puis relance et reconnecte-toi.",
      "2. Réseau, pare-feu, VPN et streaming gRPC :",
      "   - La voix en temps réel nécessite un flux bidirectionnel persistant HTTP/2 / gRPC vers `*.googleapis.com`.",
      "   - Vérifie si le réseau, le VPN, le pare-feu ou le proxy bloque ou coupe les connexions HTTP/2 / gRPC.",
      "   - Recherche dans les journaux des erreurs de délai ou de flux telles que `context canceled while waiting for connections`.",
      "3. Microphone système :",
      "   - Vérifie que l'accès au microphone est accordé au client desktop et que le périphérique d'entrée par défaut est actif et disponible.",
      "4. Lien du Gateway local :",
      "   - Vérifie le relais WebSocket `/voice/ws` du Gateway local et les journaux `mgy` pour d'éventuelles erreurs upstream.",
      "   - Si `/voice/ws` renvoie HTTP 404, le relais vocal en temps réel est désactivé sur ce backend (ex. : `agy remote-control serve`).",
      "",
      "[Exigences de réponse]",
      "- Indique d'abord la cause racine avec des preuves concrètes (journaux ou sorties de commandes), puis les étapes de résolution.",
      "- Applique directement les correctifs sûrs ; préviens avant de modifier des réglages, redémarrer un service ou demander une reconnexion.",
      "- Vérifie ensuite que la voix fonctionne de nouveau."
    ].join("\n");
  }
  if (lang === "id") {
    return [
      "[Tugas] Diagnosis mengapa suara real-time (Gemini Live) gagal terhubung atau terputus mendadak di komputer ini.",
      "",
      "[Gejala]",
      "- Panggilan suara gagal tersambung atau tiba-tiba terputus (mis. \"Couldn't connect / Try again\").",
      "",
      "[Langkah pemeriksaan (berurutan)]",
      "1. Login & OAuth Scope:",
      "   - Periksa apakah token OAuth saat ini mencakup seluruh izin suara yang dibutuhkan; sesi lama mungkin belum memilikinya.",
      "   - Jika perlu otorisasi ulang, tutup Antigravity sepenuhnya, ubah nama atau pindahkan file `jetski-standalone-oauth-token`, lalu buka lagi dan login ulang.",
      "2. Jaringan, Firewall, VPN & Streaming gRPC:",
      "   - Suara real-time memerlukan streaming dua arah persisten HTTP/2 / gRPC ke `*.googleapis.com`.",
      "   - Periksa apakah jaringan, VPN, firewall, atau proxy memblokir atau memutus koneksi HTTP/2 / gRPC.",
      "   - Periksa log untuk error batas waktu atau stream seperti `context canceled while waiting for connections`.",
      "3. Mikrofon sistem:",
      "   - Pastikan izin mikrofon sistem sudah diberikan ke aplikasi desktop serta perangkat input bawaan aktif dan tidak sedang dipakai aplikasi lain.",
      "4. Jalur Gateway lokal:",
      "   - Periksa relay WebSocket `/voice/ws` pada Gateway lokal dan log `mgy` untuk error upstream.",
      "   - Jika `/voice/ws` mengembalikan HTTP 404, relay suara real-time dinonaktifkan pada backend ini (mis. `agy remote-control serve`).",
      "",
      "[Ketentuan jawaban]",
      "- Laporkan akar masalah beserta bukti konkret (log atau output perintah) terlebih dahulu, lalu langkah perbaikannya.",
      "- Terapkan perbaikan aman secara otomatis; beri tahu dulu sebelum mengubah konfigurasi, memulai ulang layanan, atau meminta login ulang.",
      "- Pastikan koneksi suara kembali normal setelah diperbaiki."
    ].join("\n");
  }
  if (lang === "th") {
    return [
      "[ภารกิจ] วิเคราะห์สาเหตุที่เสียงเรียลไทม์ (Gemini Live) เชื่อมต่อไม่ได้หรือหลุดกะทันหันบนคอมพิวเตอร์เครื่องนี้",
      "",
      "[อาการ]",
      "- โทรด้วยเสียงไม่ติดหรือสายหลุดกลางคัน (เช่น \"Couldn't connect / Try again\")",
      "",
      "[ขั้นตอนตรวจสอบ (ตามลำดับ)]",
      "1. การเข้าสู่ระบบและ OAuth Scope:",
      "   - ตรวจสอบว่าโทเค็น OAuth ปัจจุบันมีสิทธิ์ด้านเสียงครบหรือไม่ เซสชันเก่าอาจขาดสิทธิ์ดังกล่าว",
      "   - หากต้องขอสิทธิ์ใหม่ ให้ปิด Antigravity ให้สนิท เปลี่ยนชื่อหรือย้ายไฟล์ `jetski-standalone-oauth-token` แล้วเปิดใหม่และลงชื่อเข้าใช้อีกครั้ง",
      "2. เครือข่าย ไฟร์วอลล์ VPN และสตรีมมิง gRPC:",
      "   - เสียงเรียลไทม์ต้องใช้การสตรีมสองทางแบบต่อเนื่องผ่าน HTTP/2 / gRPC ไปยัง `*.googleapis.com`",
      "   - ตรวจสอบว่าเครือข่าย VPN ไฟร์วอลล์ หรือพร็อกซีบล็อกหรือตัดการเชื่อมต่อ HTTP/2 / gRPC หรือไม่",
      "   - ตรวจบันทึกหาข้อผิดพลาดหมดเวลาหรือสตรีม เช่น `context canceled while waiting for connections`",
      "3. ไมโครโฟนระบบ:",
      "   - ตรวจสอบว่าแอปเดสก์ท็อปได้รับสิทธิ์ไมโครโฟนแล้ว และอุปกรณ์อินพุตเริ่มต้นทำงานปกติไม่ถูกแอปอื่นยึดไว้",
      "4. เส้นทาง Gateway ในเครื่อง:",
      "   - ตรวจ WebSocket relay `/voice/ws` ของ Gateway ในเครื่องและบันทึก `mgy` หาข้อผิดพลาดจากต้นทาง",
      "   - หาก `/voice/ws` คืนค่า HTTP 404 แสดงว่าแบ็กเอนด์นี้ปิดรีเลย์เสียงเรียลไทม์อยู่ (เช่น `agy remote-control serve`)",
      "",
      "[ข้อกำหนดคำตอบ]",
      "- รายงานสาเหตุหลักพร้อมหลักฐานชัดเจน (บันทึกหรือผลคำสั่ง) ก่อน แล้วตามด้วยขั้นตอนแก้ไข",
      "- แก้ไขจุดที่ปลอดภัยได้ทันที แต่หากต้องเปลี่ยนการตั้งค่า รีสตาร์ตบริการ หรือเข้าสู่ระบบใหม่ ให้แจ้งก่อนดำเนินการ",
      "- ตรวจสอบให้แน่ใจว่าเสียงกลับมาใช้งานได้หลังแก้ไข"
    ].join("\n");
  }
  if (lang === "it") {
    return [
      "[Attività] Diagnostica perché la voce in tempo reale (Gemini Live) non si connette o si interrompe su questo computer.",
      "",
      "[Sintomi]",
      "- La chiamata vocale non riesce a connettersi o si interrompe all'improvviso (es. \"Couldn't connect / Try again\").",
      "",
      "[Controlli (in ordine)]",
      "1. Accesso e OAuth Scope:",
      "   - Verifica che il token OAuth corrente includa tutti i permessi vocali richiesti; le sessioni precedenti potrebbero non averli.",
      "   - Se serve una nuova autorizzazione, chiudi del tutto Antigravity, rinomina o sposta il file `jetski-standalone-oauth-token`, poi riapri e accedi nuovamente.",
      "2. Rete, firewall, VPN e streaming gRPC:",
      "   - La voce in tempo reale richiede streaming bidirezionale persistente HTTP/2 / gRPC verso `*.googleapis.com`.",
      "   - Controlla se rete, VPN, firewall o proxy bloccano o interrompono le connessioni HTTP/2 / gRPC.",
      "   - Cerca nei log errori di timeout o stream come `context canceled while waiting for connections`.",
      "3. Microfono di sistema:",
      "   - Verifica che il client desktop abbia il permesso del microfono e che il dispositivo di ingresso predefinito sia attivo e disponibile.",
      "4. Percorso Gateway locale:",
      "   - Controlla il relay WebSocket `/voice/ws` del Gateway locale e i log `mgy` per errori upstream.",
      "   - Se `/voice/ws` restituisce HTTP 404, il relay vocale in tempo reale è disattivato su questo backend (es. `agy remote-control serve`).",
      "",
      "[Requisiti della risposta]",
      "- Indica prima la causa principale con prove concrete (log o output dei comandi), poi i passaggi di risoluzione.",
      "- Applica direttamente le correzioni sicure; avvisa prima di modificare impostazioni, riavviare servizi o richiedere un nuovo accesso.",
      "- Conferma al termine che la voce torni a funzionare normalmente."
    ].join("\n");
  }
  if (lang === "pl") {
    return [
      "[Zadanie] Zdiagnozuj, dlaczego głos w czasie rzeczywistym (Gemini Live) nie łączy się lub niespodziewanie rozłącza na tym komputerze.",
      "",
      "[Objawy]",
      "- Połączenie głosowe nie może się nawiązać albo nagle się zrywa (np. \"Couldn't connect / Try again\").",
      "",
      "[Kroki sprawdzania (po kolei)]",
      "1. Logowanie i OAuth Scope:",
      "   - Sprawdź, czy bieżący token OAuth zawiera wszystkie wymagane uprawnienia głosowe; starsze sesje mogą ich nie mieć.",
      "   - Jeśli potrzebna jest ponowna autoryzacja, zamknij całkowicie Antigravity, zmień nazwę lub przenieś plik `jetski-standalone-oauth-token`, a następnie otwórz aplikację i zaloguj się ponownie.",
      "2. Sieć, zapora, VPN i strumieniowanie gRPC:",
      "   - Głos w czasie rzeczywistym wymaga stałego dwukierunkowego strumienia HTTP/2 / gRPC do `*.googleapis.com`.",
      "   - Sprawdź, czy sieć, VPN, zapora lub proxy nie blokują ani nie zrywają połączeń HTTP/2 / gRPC.",
      "   - Przejrzyj logi pod kątem błędów limitu czasu lub strumienia, takich jak `context canceled while waiting for connections`.",
      "3. Mikrofon systemowy:",
      "   - Sprawdź, czy klient desktopowy ma przyznane uprawnienia do mikrofonu oraz czy domyślne urządzenie wejściowe jest aktywne i nieużywane przez inną aplikację.",
      "4. Połączenie z lokalnym Gateway:",
      "   - Sprawdź przekaźnik WebSocket `/voice/ws` lokalnego Gateway oraz logi `mgy` pod kątem błędów upstream.",
      "   - Jeśli `/voice/ws` zwraca HTTP 404, przekaźnik głosowy w czasie rzeczywistym jest wyłączony na tym backendzie (np. `agy remote-control serve`).",
      "",
      "[Wymagania dotyczące odpowiedzi]",
      "- Najpierw podaj główną przyczynę wraz z konkretnymi dowodami (logi lub wynik poleceń), a następnie kroki naprawy.",
      "- Bezpieczne poprawki zastosuj od razu; ostrzeż przed zmianą ustawień, restartem usług lub wymuszeniem ponownego logowania.",
      "- Na końcu potwierdź, że połączenie głosowe znowu działa prawidłowo."
    ].join("\n");
  }
  if (lang === "ar") {
    return [
      "[المهمة] شخّص سبب تعذر اتصال الصوت الفوري (Gemini Live) أو انقطاعه المفاجئ على هذا الجهاز.",
      "",
      "[الأعراض]",
      "- تعذر إنشاء المكالمة الصوتية أو انقطاعها فجأة (مثل \"Couldn't connect / Try again\").",
      "",
      "[خطوات الفحص (بالترتيب)]",
      "1. تسجيل الدخول ونطاق OAuth Scope:",
      "   - تحقق من أن رمز OAuth الحالي يتضمن جميع أذونات الصوت المطلوبة؛ قد تفتقر الجلسات القديمة إليها.",
      "   - إذا لزم تجديد التفويض، أغلق Antigravity بالكامل ثم أعد تسمية أو نقل ملف `jetski-standalone-oauth-token`، ثم أعد التشغيل وسجّل الدخول مجددًا.",
      "2. الشبكة وجدار الحماية وVPN وبث gRPC:",
      "   - يتطلب الصوت الفوري بث HTTP/2 / gRPC ثنائي الاتجاه ومستمر إلى `*.googleapis.com`.",
      "   - تحقق مما إذا كانت الشبكة أو VPN أو جدار الحماية أو الوكيل يقطع اتصالات HTTP/2 / gRPC.",
      "   - افحص السجلات بحثًا عن أخطاء المهلة أو البث مثل `context canceled while waiting for connections`.",
      "3. ميكروفون النظام:",
      "   - تأكد من منح تطبيق سطح المكتب إذن الميكروفون وأن جهاز الإدخال الافتراضي نشط وغير مستخدم من تطبيق آخر.",
      "4. مسار Gateway المحلي:",
      "   - افحص WebSocket Relay `/voice/ws` في Gateway المحلي وسجلات `mgy` بحثًا عن أخطاء الخادم الأعلى.",
      "   - إذا أعاد `/voice/ws` رمز HTTP 404، فإن مرحّل الصوت الفوري معطّل على هذه الواجهة الخلفية (مثل `agy remote-control serve`).",
      "",
      "[متطلبات الرد]",
      "- اذكر السبب الجذري أولًا مع أدلة ملموسة (السجلات أو مخرجات الأوامر)، ثم خطوات الحل.",
      "- طبّق الإصلاحات الآمنة مباشرة؛ نبّه قبل تعديل الإعدادات أو إعادة تشغيل الخدمات أو طلب تسجيل دخول جديد.",
      "- أكّد في النهاية عودة الصوت الفوري للعمل بشكل طبيعي."
    ].join("\n");
  }
  if (lang === "uk") {
    return [
      "[Завдання] Діагностуй, чому голос у реальному часі (Gemini Live) не підключається або раптово переривається на цьому комп'ютері.",
      "",
      "[Симптоми]",
      "- Голосовий виклик не вдається встановити або він раптово обривається (наприклад, \"Couldn't connect / Try again\").",
      "",
      "[Кроки перевірки (по черзі)]",
      "1. Вхід та OAuth Scope:",
      "   - Перевір, чи поточний токен OAuth містить усі потрібні голосові дозволи; старіші сесії можуть їх не мати.",
      "   - Якщо потрібна повторна авторизація, повністю закрий Antigravity, перейменуй або перемісти файл `jetski-standalone-oauth-token`, а потім відкрий застосунок і увійди знову.",
      "2. Мережа, брандмауер, VPN і потокове gRPC:",
      "   - Голос у реальному часі потребує постійного двонапрямного потоку HTTP/2 / gRPC до `*.googleapis.com`.",
      "   - Перевір, чи мережа, VPN, брандмауер або проксі не блокують чи не обривають з'єднання HTTP/2 / gRPC.",
      "   - Переглянь логи щодо помилок таймауту чи потоку, наприклад `context canceled while waiting for connections`.",
      "3. Системний мікрофон:",
      "   - Переконайся, що десктопний клієнт має дозвіл на мікрофон, а типовий пристрій вводу активний і не зайнятий іншим застосунком.",
      "4. Маршрут локального Gateway:",
      "   - Перевір WebSocket Relay `/voice/ws` локального Gateway і логи `mgy` щодо помилок upstream.",
      "   - Якщо `/voice/ws` повертає HTTP 404, голосовий ретранслятор вимкнено на цьому бекенді (наприклад, `agy remote-control serve`).",
      "",
      "[Вимоги до відповіді]",
      "- Спершу вкажи першопричину з конкретними доказами (логи або вивід команд), а потім кроки виправлення.",
      "- Безпечні виправлення застосуй одразу; попередь перед зміною налаштувань, перезапуском сервісів або вимогою повторного входу.",
      "- Наприкінці підтвердь, що голос у реальному часі знову працює справно."
    ].join("\n");
  }
  if (lang === "he") {
    return [
      "[משימה] אבחן מדוע קול בזמן אמת (Gemini Live) לא מתחבר או מתנתק בפתאומיות במחשב זה.",
      "",
      "[תסמינים]",
      "- שיחת הקול לא מצליחה להתחבר או נקטעת בפתאומיות (למשל \"Couldn't connect / Try again\").",
      "",
      "[שלבי בדיקה (לפי הסדר)]",
      "1. התחברות והרשאות OAuth Scope:",
      "   - ודא שאסימון ה-OAuth הנוכחי כולל את כל הרשאות הקול הנדרשות; הפעלות ישנות עלולות להיות חסרות אותן.",
      "   - אם נדרשת הרשאה מחדש, סגור את Antigravity לחלוטין, שנה שם או העבר את הקובץ `jetski-standalone-oauth-token`, ואז פתח מחדש והתחבר.",
      "2. רשת, חומת אש, VPN והזרמת gRPC:",
      "   - קול בזמן אמת דורש הזרמת HTTP/2 / gRPC דו-כיוונית רציפה אל `*.googleapis.com`.",
      "   - בדוק אם הרשת, ה-VPN, חומת האש או הפרוקסי חוסמים או מנתקים חיבורי HTTP/2 / gRPC.",
      "   - בדוק בלוגים שגיאות תם-זמן או הזרמה כגון `context canceled while waiting for connections`.",
      "3. מיקרופון מערכת:",
      "   - ודא שניתנה ללקוח שולחן העבודה הרשאת מיקרופון ושמכשיר הקלט ברירת המחדל פעיל ואינו בשימוש אפליקציה אחרת.",
      "4. נתיב Gateway מקומי:",
      "   - בדוק את ממסר ה-WebSocket `/voice/ws` ב-Gateway המקומי ואת לוגי `mgy` עבור שגיאות שרת.",
      "   - אם `/voice/ws` מחזיר HTTP 404, ממסר הקול בזמן אמת מושבת בצד השרת (למשל `agy remote-control serve`).",
      "",
      "[דרישות מענה]",
      "- ציין קודם את סיבת השורש עם ראיות קונקרטיות (לוגים או פלט פקודות), ולאחר מכן את שלבי התיקון.",
      "- בצע תיקונים בטוחים ישירות; התרע לפני שינוי הגדרות, הפעלה מחדש של שירותים או דרישה להתחברות מחדש.",
      "- אשר בסיום שהקול בזמן אמת חזר לפעול כראוי."
    ].join("\n");
  }
  if (lang === "ms") {
    return [
      "[Tugas] Diagnosis punca suara masa nyata (Gemini Live) tidak dapat bersambung atau terputus secara tiba-tiba pada komputer ini.",
      "",
      "[Gejala]",
      "- Panggilan suara gagal disambungkan atau terputus mendadak (cth. \"Couldn't connect / Try again\").",
      "",
      "[Langkah Semakan (mengikut turutan)]",
      "1. Log Masuk & OAuth Scope:",
      "   - Sahkan token OAuth semasa mengandungi semua kebenaran suara yang diperlukan; sesi lama mungkin kekurangan skop tersebut.",
      "   - Jika pengesahan semula diperlukan, tutup Antigravity sepenuhnya, namakan semula atau alihkan fail `jetski-standalone-oauth-token`, kemudian buka semula dan log masuk.",
      "2. Rangkaian, Tembok Api, VPN & Penstriman gRPC:",
      "   - Suara masa nyata memerlukan penstriman dwiarah berterusan HTTP/2 / gRPC ke `*.googleapis.com`.",
      "   - Semak sama ada rangkaian, VPN, tembok api atau proksi menyekat atau memutuskan sambungan HTTP/2 / gRPC.",
      "   - Periksa log untuk ralat tamat masa atau penstriman seperti `context canceled while waiting for connections`.",
      "3. Mikrofon Sistem:",
      "   - Pastikan klien desktop diberi kebenaran mikrofon dan peranti input lalai aktif serta tidak digunakan oleh apl lain.",
      "4. Laluan Gateway Tempatan:",
      "   - Semak WebSocket Relay `/voice/ws` pada Gateway tempatan dan log `mgy` untuk ralat hulu.",
      "   - Jika `/voice/ws` memulangkan HTTP 404, geganti suara masa nyata dinyahdayakan pada bahagian belakang ini (cth. `agy remote-control serve`).",
      "",
      "[Keperluan Jawapan]",
      "- Nyatakan punca utama terlebih dahulu berserta bukti konkrit (log atau output perintah), diikuti langkah pembaikan.",
      "- Lakukan pembaikan selamat secara langsung; maklumkan dahulu sebelum mengubah tetapan, memulakan semula perkhidmatan atau meminta log masuk semula.",
      "- Sahkan pada akhirnya bahawa suara masa nyata berfungsi semula dengan normal."
    ].join("\n");
  }
  return [
    "[Task] Diagnose why real-time voice (Gemini Live) cannot connect or was unexpectedly interrupted on this computer.",
    "",
    "[Symptoms]",
    "- Voice calls fail to connect or drop unexpectedly (e.g. \"Couldn't connect / Try again\").",
    "",
    "[Troubleshooting Steps (in order)]",
    "1. Sign-in & OAuth Scope:",
    "   - Check whether the current OAuth token includes all required voice scopes; older sessions may be missing voice permissions.",
    "   - If re-authorization is needed, quit Antigravity completely, rename or move the `jetski-standalone-oauth-token` file, then relaunch and sign in again to refresh scopes.",
    "2. Network, Firewall, VPN & gRPC Streaming:",
    "   - Real-time voice requires persistent bidirectional HTTP/2 / gRPC streaming to `*.googleapis.com`.",
    "   - Check whether the network, VPN, corporate firewall, or proxy is dropping or blocking HTTP/2 / gRPC connections.",
    "   - Inspect logs for timeout or stream errors such as `context canceled while waiting for connections`.",
    "3. System Microphone:",
    "   - Verify that microphone access is granted to the desktop client and that the default input device is active and not exclusively held by another app.",
    "4. Local Gateway Link:",
    "   - Check the local gateway `/voice/ws` WebSocket relay and `mgy` logs for upstream errors.",
    "   - If upstream `/voice/ws` returns HTTP 404, real-time voice relay is disabled by this backend (e.g. `agy remote-control serve`).",
    "",
    "[Output Requirements]",
    "- Report the root cause with concrete evidence (logs or command output) first, followed by fix steps.",
    "- Apply safe fixes automatically; explain before changing configs, restarting services, or requiring re-login.",
    "- Verify whether voice connectivity is restored after the fix."
  ].join("\n");
}

// --- Full-Duplex Real-time Voice Call Manager (jetski-voice-proto) ---
const WebVoiceCallManager = {
  _troubleshootBubbleShown: false,
  isInCall: false,
  callState: "idle", // idle | connecting | listening | reconnecting

  hasShownTroubleshootBubble() {
    if (this._troubleshootBubbleShown) return true;
    try {
      if (localStorage.getItem(VOICE_TROUBLESHOOT_SHOWN_KEY) === "true") {
        this._troubleshootBubbleShown = true;
        return true;
      }
    } catch (_) {}
    return false;
  },

  markTroubleshootBubbleShown() {
    this._troubleshootBubbleShown = true;
    try {
      localStorage.setItem(VOICE_TROUBLESHOOT_SHOWN_KEY, "true");
    } catch (_) {}
  },

  isVoiceModeEnabled() {
    try {
      return localStorage.getItem("ag_enable_voice_mode") === "true";
    } catch (_) {
      return false;
    }
  },

  setVoiceModeEnabled(enabled) {
    try {
      localStorage.setItem("ag_enable_voice_mode", enabled ? "true" : "false");
    } catch (_) {}
    if (!enabled && this.isInCall) {
      this.endCall();
    } else {
      updateChatControls(isCascadeRunning(activeCascadeId), null, false);
    }
  },
  isMicMuted: false,
  isSpeakerMuted: false,
  playbackSpeed: 1.0,
  supportedSpeeds: [0.75, 1.0, 1.25, 1.5, 1.75, 2.0],
  isAgentSpeaking: false,
  soundLevels: new Array(16).fill(0.14),
  ws: null,
  audioCtx: null,
  mediaStream: null,
  scriptNode: null,
  gainNode: null,
  nextPlayTime: 0,
  activeSources: [],
  durationTimer: null,
  startedAt: 0,
  subtitleTimer: null,
  agentSpeakingTimer: null,

  initUI() {
    const barsEl = document.getElementById("voice-waveform-bars");
    if (barsEl && !barsEl.children.length) {
      barsEl.innerHTML = this.soundLevels.map(() => `<span class="voice-wave-bar"></span>`).join("");
    }
    if (this._uiInitialized) return;
    this._uiInitialized = true;
    document.getElementById("btn-vtb-retry")?.addEventListener("click", () => this.hideTroubleshootBubble());
    document.getElementById("btn-vtb-troubleshoot")?.addEventListener("click", () => this.sendTroubleshootPrompt());
    document.getElementById("btn-voice-speed")?.addEventListener("click", () => this.cycleSpeed());
    document.getElementById("btn-voice-mic")?.addEventListener("click", () => this.toggleMicMute());
    document.getElementById("btn-voice-speaker")?.addEventListener("click", () => this.toggleSpeakerMute());
    document.getElementById("btn-voice-stop-task")?.addEventListener("click", () => {
      if (typeof cancelCurrentTask === "function") cancelCurrentTask();
    });
  },

  FAILURE_REASON_RELAY_DISABLED: 100,

  async startCall() {
    if (this.isInCall || this.isStarting) {
      this.endCall();
      return;
    }
    if (typeof isFeatureAvailable === "function" && typeof GATEWAY_FEATURE !== "undefined" && !isFeatureAvailable(GATEWAY_FEATURE.VOICE_CALL)) {
      showToast("当前后端未开启实时语音（如 agy CLI 模式），长按麦克风仍可使用流式语音听写。", 4500);
      return;
    }
    this.isStarting = true;
    const callSeq = (this._callSeq = (this._callSeq || 0) + 1);
    this.initUI();

    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: {
          channelCount: 1,
          sampleRate: 16000,
          echoCancellation: true,
          noiseSuppression: true,
          autoGainControl: false
        }
      });
      if (this._callSeq !== callSeq || !this.isStarting) {
        try { stream.getTracks().forEach(t => t.stop()); } catch (_) {}
        return;
      }
      this.mediaStream = stream;
    } catch (err) {
      if (this._callSeq === callSeq) this.isStarting = false;
      showToast("需要麦克风权限才能开启实时语音对话");
      return;
    }

    // Ensure cascadeId exists if currently in #draft mode
    let targetCascadeId = activeCascadeId;
    if (!targetCascadeId) {
      try {
        const draft = activeDraftSession || { isPure: true, uri: "", rawId: "outside-of-project" };
        const createPayload = {
          workspaceUri: draft.isPure ? "" : (draft.uri || ""),
          prompt: "",
          model: activeModel || "",
          projectId: draft.isPure ? "outside-of-project" : (draft.rawId || "")
        };
        if (draft.isCloud) {
          createPayload.cloud = true;
          if (draft.backend) createPayload.backend = draft.backend;
        }
        const res = await fetch("/gateway/cascade/new", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(createPayload)
        });
        const data = await res.json();
        if (this._callSeq !== callSeq || !this.isStarting) {
          this.cleanupMedia();
          return;
        }
        if (data && data.cascadeId) {
          targetCascadeId = data.cascadeId;
          const draftPermMode = window.Phase3?.localDraftPermissionMode || null;
          if (draftPermMode && window.Phase3?.applyDraftPermissionToCascade) {
            await window.Phase3.applyDraftPermissionToCascade(targetCascadeId, draftPermMode);
            window.Phase3.localDraftPermissionMode = null;
          }
          if (this._callSeq !== callSeq || !this.isStarting) {
            this.cleanupMedia();
            return;
          }
          if (draft && draft.draftScopeKey && window.MgyDraftsSync) {
            window.MgyDraftsSync.deleteDraft(draft.draftScopeKey, { reason: "sent", force: true });
          }
          if (typeof activeDraftSession !== "undefined") {
            activeDraftSession = null;
          }
          activeCascadeId = targetCascadeId;
          window.history.replaceState({}, document.title, `#c=${targetCascadeId}`);
          window.Phase3?.onConversationChanged?.(targetCascadeId, false);
          connectStreamWs(targetCascadeId);
        }
      } catch (e) {
        if (this._callSeq === callSeq) this.isStarting = false;
        showToast("无法创建语音会话");
        this.cleanupMedia();
        return;
      }
    }

    if (this._callSeq !== callSeq || !this.isStarting) {
      this.cleanupMedia();
      return;
    }

    this.isStarting = false;
    this.isInCall = true;
    this.callState = "connecting";
    this.isMicMuted = false;
    this.isSpeakerMuted = false;
    this.isAgentSpeaking = false;
    this.startedAt = Date.now();
    this.activeCallCascadeId = targetCascadeId || "";
    this.liveSessionLines = [];
    this._lastLineAt = 0;
    if (this._lastEndedClearTimer) {
      clearTimeout(this._lastEndedClearTimer);
      this._lastEndedClearTimer = null;
    }
    this.lastEndedCascadeId = "";
    this.lastEndedVoiceChat = null;
    this.setupAudioContext();
    this.renderCard();
    updateChatControls(isCascadeRunning(activeCascadeId), null, false);

    if (this.durationTimer) {
      clearInterval(this.durationTimer);
      this.durationTimer = null;
    }
    this.durationTimer = setInterval(() => this.updateTimerUI(), 500);

    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    let wsUrl = `${proto}//${location.host}/voice/ws?conversation_id=${encodeURIComponent(targetCascadeId || "")}&plan_model=${encodeURIComponent(activeModel || "")}&sample_rate=16000`;
    try {
      const resp = await originalFetch("/api/v1/auth/ws-ticket", { method: "POST" });
      if (resp.ok) {
        const data = await resp.json();
        if (data && data.ticket) {
          wsUrl += `&ticket=${encodeURIComponent(data.ticket)}`;
        }
      }
    } catch (_) {}

    if (!this.isInCall || this._callSeq !== callSeq) return;

    let ws;
    try {
      ws = new WebSocket(wsUrl, ["jetski-voice-proto"]);
    } catch (_) {
      showToast("实时语音连接断开");
      this.endCall();
      this.showTroubleshootBubble();
      return;
    }
    ws.binaryType = "arraybuffer";
    this.ws = ws;

    ws.onopen = () => {
      if (this.ws !== ws) return;
      this.callState = "listening";
      if (this.playbackSpeed !== 1.0) {
        this.sendSettingsUpdate(null, this.playbackSpeed);
      }
      this.renderCard();
    };

    ws.onmessage = (ev) => {
      if (this.ws !== ws || !(ev.data instanceof ArrayBuffer)) return;
      this.handleServerFrame(new Uint8Array(ev.data));
    };

    ws.onclose = () => {
      if (this.ws === ws && this.isInCall) {
        this.endCall();
        this.showTroubleshootBubble();
      }
    };

    ws.onerror = () => {
      if (this.ws === ws && this.isInCall) {
        showToast("实时语音连接断开");
        this.endCall();
        this.showTroubleshootBubble();
      }
    };
  },

  // 连接明确失败（已自动挂断）后弹出排查气泡；安装/首次记录后永久只弹一次
  showTroubleshootBubble() {
    if (this.hasShownTroubleshootBubble()) return;
    this.markTroubleshootBubbleShown();
    document.getElementById("voice-troubleshoot-bubble")?.classList.remove("hidden");
  },

  hideTroubleshootBubble() {
    document.getElementById("voice-troubleshoot-bubble")?.classList.add("hidden");
  },

  async sendTroubleshootPrompt() {
    this.hideTroubleshootBubble();
    const inputEl = document.getElementById("chat-input");
    if (!inputEl || typeof sendMessage !== "function") return;
    const prevDraft = inputEl.value;
    inputEl.value = getVoiceTroubleshootPrompt();
    await sendMessage();
    if (prevDraft && !inputEl.value) inputEl.value = prevDraft;
  },

  endCall() {
    const wasInCall = Boolean(this.isInCall);
    const endedCid = this.activeCallCascadeId || activeCascadeId || "";
    const endedLines = Array.isArray(this.liveSessionLines) ? this.liveSessionLines.slice() : [];
    const endedStartedAt = this.startedAt || 0;
    const endedDurationSec = endedStartedAt > 0 ? Math.max(1, Math.round((Date.now() - endedStartedAt) / 1000)) : 0;

    this._callSeq = (this._callSeq || 0) + 1;
    this.isStarting = false;
    this.isInCall = false;
    this.callState = "idle";
    this.isAgentSpeaking = false;
    this.activeCallCascadeId = "";
    this.liveSessionLines = [];
    this._lastLineAt = 0;

    if (wasInCall && endedCid && endedLines.length > 0) {
      this.lastEndedCascadeId = endedCid;
      this.lastEndedVoiceChat = {
        startedAt: endedStartedAt > 0 ? new Date(endedStartedAt).toISOString() : "",
        stoppedAt: new Date().toISOString(),
        durationSec: endedDurationSec,
        summary: "",
        summaryPoints: [],
        summaryPending: true,
        lines: endedLines,
      };
      if (this._lastEndedClearTimer) clearTimeout(this._lastEndedClearTimer);
      this._lastEndedClearTimer = setTimeout(() => {
        this.lastEndedCascadeId = "";
        this.lastEndedVoiceChat = null;
        rerenderCurrentWebVoiceView();
      }, 25000);
    }

    if (this.durationTimer) {
      clearInterval(this.durationTimer);
      this.durationTimer = null;
    }
    if (this.subtitleTimer) {
      clearTimeout(this.subtitleTimer);
      this.subtitleTimer = null;
    }
    if (this.agentSpeakingTimer) {
      clearTimeout(this.agentSpeakingTimer);
      this.agentSpeakingTimer = null;
    }
    if (this.ws) {
      const oldWs = this.ws;
      this.ws = null;
      oldWs.onopen = null;
      oldWs.onmessage = null;
      oldWs.onerror = null;
      oldWs.onclose = null;
      try { oldWs.close(1000, "Hang up"); } catch (_) {}
    }
    this.cleanupMedia();
    const card = document.getElementById("voice-call-card");
    if (card) card.classList.add("hidden");
    const subRow = document.getElementById("voice-live-subtitle-row");
    if (subRow) subRow.classList.add("hidden");
    updateChatControls(isCascadeRunning(activeCascadeId), null, false);

    if (wasInCall && endedCid) {
      rerenderCurrentWebVoiceView();
      if (activeCascadeId === endedCid) {
        connectStreamWs(endedCid, { forceFresh: true });
        setTimeout(() => {
          if (activeCascadeId === endedCid) {
            connectStreamWs(endedCid, { forceFresh: true });
          }
        }, 1800);
      }
    }
  },

  cleanupMedia() {
    this.clearPlayback();
    if (this.scriptNode) {
      try { this.scriptNode.disconnect(); } catch (_) {}
      this.scriptNode = null;
    }
    if (this.mediaStream) {
      this.mediaStream.getTracks().forEach(t => t.stop());
      this.mediaStream = null;
    }
    if (this.audioCtx) {
      try { this.audioCtx.close(); } catch (_) {}
      this.audioCtx = null;
    }
    this.gainNode = null;
  },

  setupAudioContext() {
    const AudioContextClass = window.AudioContext || window.webkitAudioContext;
    const ctx = new AudioContextClass();
    this.audioCtx = ctx;
    this.gainNode = ctx.createGain();
    this.gainNode.gain.value = this.isSpeakerMuted ? 0 : 1;
    this.gainNode.connect(ctx.destination);
    this.nextPlayTime = 0;

    const source = ctx.createMediaStreamSource(this.mediaStream);
    const proc = ctx.createScriptProcessor(2048, 1, 1);
    this.scriptNode = proc;
    let sampleAcc = [];

    proc.onaudioprocess = (e) => {
      if (!this.isInCall) return;
      const input = e.inputBuffer.getChannelData(0);
      const inRate = ctx.sampleRate || 48000;
      const ratio = inRate / 16000;
      let sumSq = 0;
      for (let i = 0; i < input.length; i += ratio) {
        const idx = Math.min(input.length - 1, Math.floor(i));
        const s = Math.max(-1, Math.min(1, input[idx]));
        sumSq += s * s;
        sampleAcc.push(s < 0 ? Math.round(s * 32768) : Math.round(s * 32767));
      }
      if (!this.isAgentSpeaking) {
        const rms = Math.sqrt(sumSq / Math.max(1, input.length / ratio));
        this.pushWaveLevel(this.isMicMuted ? 0.10 : Math.min(1.0, Math.max(0.12, rms * 5.2)));
      }
      while (sampleAcc.length >= 640) {
        const chunkSamples = sampleAcc.splice(0, 640);
        if (this.ws && this.ws.readyState === WebSocket.OPEN) {
          const pcmBytes = new Uint8Array(1280);
          if (!this.isMicMuted) {
            const view = new DataView(pcmBytes.buffer);
            for (let j = 0; j < 640; j++) {
              view.setInt16(j * 2, chunkSamples[j], true);
            }
          }
          const frame = new Uint8Array(3 + 1280);
          frame[0] = 0x12; // field 2, wire type 2
          frame[1] = 0x80; // varint 1280 low
          frame[2] = 0x0a; // varint 1280 high
          frame.set(pcmBytes, 3);
          this.ws.send(frame.buffer);
        }
      }
    };

    source.connect(proc);
    proc.connect(ctx.destination);
  },

  enqueuePcm24k(pcmBytes) {
    if (!this.audioCtx || !this.gainNode) return;
    const sampleCount = Math.floor(pcmBytes.byteLength / 2);
    if (sampleCount <= 0) return;

    const audioBuf = this.audioCtx.createBuffer(1, sampleCount, 24000);
    const ch = audioBuf.getChannelData(0);
    const view = new DataView(pcmBytes.buffer, pcmBytes.byteOffset, pcmBytes.byteLength);
    let sumSq = 0;
    for (let i = 0; i < sampleCount; i++) {
      const f = view.getInt16(i * 2, true) / 32768;
      ch[i] = f;
      sumSq += f * f;
    }

    const rms = Math.sqrt(sumSq / sampleCount);
    this.isAgentSpeaking = true;
    this.pushWaveLevel(Math.min(1.0, Math.max(0.16, rms * 4.5)));
    this.renderCard();

    const src = this.audioCtx.createBufferSource();
    src.buffer = audioBuf;
    src.connect(this.gainNode);
    const now = this.audioCtx.currentTime;
    const startAt = Math.max(now + 0.01, this.nextPlayTime);
    src.start(startAt);
    this.nextPlayTime = startAt + audioBuf.duration;
    this.activeSources.push(src);
    src.onended = () => {
      this.activeSources = this.activeSources.filter(s => s !== src);
      if (this.activeSources.length === 0) {
        if (this.agentSpeakingTimer) clearTimeout(this.agentSpeakingTimer);
        this.agentSpeakingTimer = setTimeout(() => {
          this.isAgentSpeaking = false;
          this.renderCard();
        }, 240);
      }
    };
  },

  clearPlayback() {
    this.activeSources.forEach(s => {
      try { s.stop(); } catch (_) {}
    });
    this.activeSources = [];
    this.nextPlayTime = 0;
    this.isAgentSpeaking = false;
    this.renderCard();
  },

  toggleMicMute() {
    this.isMicMuted = !this.isMicMuted;
    this.renderCard();
  },

  toggleSpeakerMute() {
    this.isSpeakerMuted = !this.isSpeakerMuted;
    if (this.gainNode) {
      this.gainNode.gain.value = this.isSpeakerMuted ? 0 : 1;
    }
    this.renderCard();
  },

  cycleSpeed() {
    const idx = this.supportedSpeeds.indexOf(this.playbackSpeed);
    this.playbackSpeed = this.supportedSpeeds[(idx + 1) % this.supportedSpeeds.length];
    this.sendSettingsUpdate(null, this.playbackSpeed);
    this.renderCard();
  },

  sendSettingsUpdate(planModelInt, speed) {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;
    const inner = [];
    if (planModelInt && planModelInt > 0) {
      inner.push(0x08);
      this.writeVarint(planModelInt, inner);
    }
    if (typeof speed === "number") {
      inner.push(0x11);
      const buf = new ArrayBuffer(8);
      new DataView(buf).setFloat64(0, speed, true);
      const arr = new Uint8Array(buf);
      for (let i = 0; i < 8; i++) inner.push(arr[i]);
    }
    if (!inner.length) return;
    const out = [0x1a];
    this.writeVarint(inner.length, out);
    const frame = new Uint8Array(out.concat(inner));
    this.ws.send(frame.buffer);
  },

  writeVarint(val, arr) {
    let v = val >>> 0;
    while (v >= 0x80) {
      arr.push((v & 0x7f) | 0x80);
      v >>>= 7;
    }
    arr.push(v);
  },

  readVarint(bytes, state) {
    let res = 0;
    let shift = 0;
    while (state.offset < bytes.length) {
      const b = bytes[state.offset++];
      res |= (b & 0x7f) << shift;
      if ((b & 0x80) === 0) return res >>> 0;
      shift += 7;
    }
    return null;
  },

  handleServerFrame(bytes) {
    const state = { offset: 0 };
    while (state.offset < bytes.length) {
      const tag = this.readVarint(bytes, state);
      if (tag === null) break;
      const field = tag >>> 3;
      const wt = tag & 0x07;
      if (wt === 0) {
        this.readVarint(bytes, state);
      } else if (wt === 1) {
        state.offset += 8;
      } else if (wt === 5) {
        state.offset += 4;
      } else if (wt === 2) {
        const len = this.readVarint(bytes, state);
        if (len === null || state.offset + len > bytes.length) return;
        const sub = bytes.subarray(state.offset, state.offset + len);
        state.offset += len;
        if (field === 1) {
          this.enqueuePcm24k(sub);
        } else if (field === 2) {
          this.handleStatus(sub);
        } else if (field === 7) {
          const text = this.extractFirstString(sub);
          if (text) this.showSubtitle(text, "ai");
        } else if (field === 8) {
          const text = this.extractFirstString(sub);
          if (text) this.showSubtitle(text, "user");
        } else if (field === 9) {
          this.clearPlayback();
        }
      } else {
        return;
      }
    }
  },

  handleStatus(sub) {
    const st = { offset: 0 };
    let stateVal = 0;
    let failureReason = 0;
    let returnedCascadeId = "";
    while (st.offset < sub.length) {
      const tag = this.readVarint(sub, st);
      if (tag === null) break;
      const f = tag >>> 3;
      const wt = tag & 0x07;
      if (wt === 0) {
        const v = this.readVarint(sub, st);
        if (f === 1) stateVal = v;
        else if (f === 2) failureReason = v;
      } else if (wt === 2) {
        const len = this.readVarint(sub, st);
        if (len === null || st.offset + len > sub.length) break;
        if (f === 6) {
          returnedCascadeId = new TextDecoder().decode(sub.subarray(st.offset, st.offset + len)).trim();
        }
        st.offset += len;
      } else if (wt === 1) {
        st.offset += 8;
      } else if (wt === 5) {
        st.offset += 4;
      } else {
        break;
      }
    }
    if (returnedCascadeId && returnedCascadeId !== this.activeCallCascadeId) {
      this.activeCallCascadeId = returnedCascadeId;
      if (activeCascadeId !== returnedCascadeId) {
        if (typeof activeDraftSession !== "undefined") activeDraftSession = null;
        activeCascadeId = returnedCascadeId;
        window.history.replaceState({}, document.title, `#c=${returnedCascadeId}`);
        window.Phase3?.onConversationChanged?.(returnedCascadeId, false);
        connectStreamWs(returnedCascadeId, { forceFresh: true });
      }
    }
    if (stateVal === 1 || stateVal === 2) {
      this.callState = "listening";
      this.renderCard();
    } else if (stateVal === 3) {
      this.callState = "reconnecting";
      this.renderCard();
    } else if (stateVal === 4) {
      this.endCall();
    } else if (stateVal === 5) {
      this.endCall();
      if (failureReason === this.FAILURE_REASON_RELAY_DISABLED) {
        if (typeof markFeatureUnavailable === "function" && typeof GATEWAY_FEATURE !== "undefined") {
          markFeatureUnavailable(GATEWAY_FEATURE.VOICE_CALL);
        }
        showToast("当前后端未开启实时语音（如 agy CLI 模式），长按麦克风仍可使用流式语音听写。", 4500);
      } else {
        this.showTroubleshootBubble();
      }
    }
  },

  extractFirstString(sub) {
    const st = { offset: 0 };
    while (st.offset < sub.length) {
      const tag = this.readVarint(sub, st);
      if (tag === null) break;
      const f = tag >>> 3;
      const wt = tag & 0x07;
      if (wt === 0) {
        this.readVarint(sub, st);
      } else if (wt === 2) {
        const len = this.readVarint(sub, st);
        if (len === null || st.offset + len > sub.length) return null;
        if (f === 1) {
          return new TextDecoder().decode(sub.subarray(st.offset, st.offset + len));
        }
        st.offset += len;
      } else if (wt === 1) {
        st.offset += 8;
      } else if (wt === 5) {
        st.offset += 4;
      } else {
        return null;
      }
    }
    return null;
  },

  showSubtitle(text, role) {
    const cleanText = String(text || "").trim();
    if (cleanText) {
      this.appendLiveSessionLine(cleanText, role);
    }
    const row = document.getElementById("voice-live-subtitle-row");
    const badge = document.getElementById("voice-subtitle-badge");
    const textEl = document.getElementById("voice-subtitle-text");
    if (!row || !badge || !textEl) return;
    badge.textContent = role === "ai" ? "AI" : "我";
    badge.classList.toggle("ai", role === "ai");
    textEl.textContent = cleanText;
    row.classList.remove("hidden");
    if (this.subtitleTimer) clearTimeout(this.subtitleTimer);
    this.subtitleTimer = setTimeout(() => {
      row.classList.add("hidden");
    }, 3200);
  },

  appendLiveSessionLine(text, role) {
    const roleKey = role === "ai" ? "ai" : "user";
    const now = Date.now();
    const iso = new Date(now).toISOString();
    if (!Array.isArray(this.liveSessionLines)) this.liveSessionLines = [];
    const last = this.liveSessionLines[this.liveSessionLines.length - 1];
    if (last && last.role === roleKey) {
      if (last.text === text) {
        this._lastLineAt = now;
        return;
      }
      if (text.startsWith(last.text) || last.text.startsWith(text)) {
        last.text = text.length >= last.text.length ? text : last.text;
        this._lastLineAt = now;
        rerenderCurrentWebVoiceView();
        return;
      }
      if (this._lastLineAt && (now - this._lastLineAt) < 4000 && (last.text.length + text.length) < 420) {
        last.text = `${last.text} ${text}`.trim();
        this._lastLineAt = now;
        rerenderCurrentWebVoiceView();
        return;
      }
    }
    this.liveSessionLines.push({ role: roleKey, text, time: iso });
    if (this.liveSessionLines.length > 120) {
      this.liveSessionLines = this.liveSessionLines.slice(-120);
    }
    this._lastLineAt = now;
    rerenderCurrentWebVoiceView();
  },

  getPendingVoiceBubbleItem(cascadeId, serverVoiceItems = []) {
    if (!cascadeId) return null;
    if (this.isInCall && this.activeCallCascadeId === cascadeId && Array.isArray(this.liveSessionLines) && this.liveSessionLines.length > 0) {
      const durSec = this.startedAt ? Math.max(0, Math.round((Date.now() - this.startedAt) / 1000)) : 0;
      const startedIso = this.startedAt ? new Date(this.startedAt).toISOString() : "";
      return {
        type: "user",
        id: "voice-chat-live",
        text: "",
        timestamp: startedIso,
        isLiveVoice: true,
        voiceChat: {
          startedAt: startedIso,
          stoppedAt: "",
          durationSec: durSec,
          summary: "",
          summaryPoints: [],
          summaryPending: false,
          lines: this.liveSessionLines.slice(),
        },
      };
    }
    if (!this.isInCall && this.lastEndedCascadeId === cascadeId && this.lastEndedVoiceChat) {
      const endedMs = Date.parse(this.lastEndedVoiceChat.startedAt || "");
      const covered = serverVoiceItems.some(it => {
        const sMs = Date.parse(it?.voiceChat?.startedAt || it?.timestamp || "");
        if (!Number.isFinite(endedMs) || !Number.isFinite(sMs)) return true;
        return Math.abs(sMs - endedMs) <= 45000;
      });
      if (covered) return null;
      return {
        type: "user",
        id: "voice-chat-live-ended",
        text: "",
        timestamp: this.lastEndedVoiceChat.startedAt || "",
        isLiveVoice: false,
        voiceChat: this.lastEndedVoiceChat,
      };
    }
    return null;
  },

  pushWaveLevel(level) {
    this.soundLevels.shift();
    this.soundLevels.push(level);
    const bars = document.querySelectorAll("#voice-waveform-bars .voice-wave-bar");
    bars.forEach((bar, i) => {
      const lv = this.soundLevels[i] || 0.14;
      bar.style.height = `${Math.max(4, Math.round(lv * 24))}px`;
    });
  },

  updateTimerUI() {
    const timerEl = document.getElementById("voice-timer-text");
    if (!timerEl) return;
    if (this.callState === "connecting") {
      timerEl.textContent = "连接中";
      return;
    }
    if (this.callState === "reconnecting") {
      timerEl.textContent = "重连中";
      return;
    }
    const sec = Math.floor((Date.now() - this.startedAt) / 1000);
    const m = String(Math.floor(sec / 60)).padStart(2, "0");
    const s = String(sec % 60).padStart(2, "0");
    timerEl.textContent = `${m}:${s}`;
  },

  renderCard() {
    const card = document.getElementById("voice-call-card");
    if (!card) return;
    card.classList.toggle("hidden", !this.isInCall);
    card.classList.toggle("ai-speaking", this.isAgentSpeaking);
    card.classList.toggle("mic-muted", this.isMicMuted);

    const dot = document.getElementById("voice-status-dot");
    if (dot) {
      dot.className = "voice-status-dot " + (
        (this.callState === "connecting" || this.callState === "reconnecting")
          ? "connecting"
          : (this.isAgentSpeaking ? "ai" : "listening")
      );
    }
    const speedBtn = document.getElementById("btn-voice-speed");
    if (speedBtn) {
      speedBtn.textContent = `${this.playbackSpeed}x`;
    }
    const micBtn = document.getElementById("btn-voice-mic");
    if (micBtn) {
      micBtn.classList.toggle("muted-mic", this.isMicMuted);
    }
    const spkBtn = document.getElementById("btn-voice-speaker");
    if (spkBtn) {
      spkBtn.classList.toggle("muted-speaker", this.isSpeakerMuted);
    }
    this.updateTimerUI();
  }
};

// ==========================================================================
// Live Context Meter & Audit Sheet Module
// ==========================================================================

let currentContextMeter = null;
let currentContextIsRunning = false;
let currentContextHasPending = false;

function formatCompactTokensWeb(n) {
  const num = Number(n) || 0;
  if (num >= 1_000_000) return `${(num / 1_000_000).toFixed(1)}M`;
  if (num >= 1_000) return `${Math.round(num / 1_000)}K`;
  return String(num);
}

function getContextCacheDiagnostics(meter, isRunning = false, hasPendingInteraction = false) {
  if (!meter) {
    return { hitRate: null, isMissStreak: false, staleIdleMinutes: null, hasWarning: false };
  }
  let hitRate = null;
  if (typeof meter.cacheHitRate === "number" && !Number.isNaN(meter.cacheHitRate)) {
    hitRate = Math.min(Math.max(meter.cacheHitRate, 0), 100);
  } else {
    const inp = Math.max(Number(meter.inputTokens) || 0, 0);
    const cr = Math.max(Number(meter.cacheReadTokens) || 0, 0);
    if (inp + cr > 0) {
      hitRate = (cr / (inp + cr)) * 100;
    }
  }
  const isMissStreak = meter.cacheStatus === "miss_streak" || (Number(meter.cacheMissStreak) || 0) >= 2;
  let staleIdleMinutes = null;
  if (!isRunning && !hasPendingInteraction && (Number(meter.usedTokens) || 0) >= 40000 && meter.lastActivityAt) {
    const ts = Date.parse(meter.lastActivityAt);
    if (!Number.isNaN(ts)) {
      const mins = Math.floor((Date.now() - ts) / 60000);
      if (mins >= 15) staleIdleMinutes = mins;
    }
  }
  return {
    hitRate,
    isMissStreak,
    staleIdleMinutes,
    hasWarning: isMissStreak || staleIdleMinutes !== null,
  };
}

function formatCacheNoticeWeb(diag, meter) {
  const lang = getDesktopUiLangWeb();

  if (diag.isMissStreak) {
    const streak = Math.max(Number(meter.cacheMissStreak) || 2, 2);
    const uncached = formatCompactTokensWeb(Number(meter.cacheMissTokens) > 0 ? meter.cacheMissTokens : meter.inputTokens);
    if (lang === "en") {
      return `⚠ ${streak} consecutive cache misses (${uncached} uncached input) may drain weekly quota faster. Consider compacting or starting a new session.`;
    }
    if (lang === "tr") {
      return `⚠ Art arda ${streak} cache isabetsizliği (${uncached} önbelleksiz girdi) haftalık kotayı daha hızlı tüketebilir. Sıkıştırmayı veya yeni sohbet açmayı düşünün.`;
    }
    if (lang === "vi") {
      return `⚠ ${streak} lần trượt bộ nhớ đệm liên tiếp (${uncached} đầu vào chưa đệm) có thể làm cạn hạn mức tuần nhanh hơn. Nên nén ngữ cảnh hoặc tạo cuộc trò chuyện mới.`;
    }
    if (lang === "ko") {
      return `⚠ 연속 ${streak}회 캐시 미스(캐시 미적용 입력 ${uncached})로 주간 할당량이 빠르게 소모될 수 있습니다. 압축하거나 새 대화를 시작하세요.`;
    }
    if (lang === "pt-BR") {
      return `⚠ ${streak} falhas de cache consecutivas (${uncached} de entrada sem cache) podem consumir a cota semanal mais rápido. Considere compactar ou iniciar uma nova conversa.`;
    }
    if (lang === "ru") {
      const mod10 = streak % 10;
      const mod100 = streak % 100;
      const missWord = (mod10 === 1 && mod100 !== 11)
        ? "промах"
        : (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14))
          ? "промаха"
          : "промахов";
      const verb = (mod10 === 1 && mod100 !== 11) ? "может" : "могут";
      return `⚠ ${streak} ${missWord} кэша подряд (${uncached} без кэша) ${verb} быстрее расходовать недельную квоту. Рекомендуется сжать контекст или начать новый чат.`;
    }
    if (lang === "es") {
      return `⚠ ${streak} fallos de caché consecutivos (${uncached} de entrada sin caché) pueden consumir la cuota semanal más rápido. Considera compactar o iniciar un nuevo chat.`;
    }
    if (lang === "de") {
      return `⚠ ${streak} Cache-Misses in Folge (${uncached} uncached Input) können das Wochenkontingent schneller aufbrauchen. Komprimieren oder neuen Chat starten empfohlen.`;
    }
    if (lang === "fr") {
      const miss = streak === 1 ? "défaut de cache consécutif" : "défauts de cache consécutifs";
      const verb = streak === 1 ? "peut" : "peuvent";
      return `⚠ ${streak} ${miss} (${uncached} d'entrée non mise en cache) ${verb} consommer le quota hebdomadaire plus vite. Envisagez de compacter ou de démarrer un nouveau chat.`;
    }
    if (lang === "id") {
      return `⚠ ${streak} cache miss berturut-turut (${uncached} input tanpa cache) dapat menghabiskan kuota mingguan lebih cepat. Pertimbangkan untuk meringkas atau memulai chat baru.`;
    }
    if (lang === "th") {
      return `⚠ พลาดแคชต่อเนื่อง ${streak} ครั้ง (อินพุตไม่ใช้แคช ${uncached}) อาจทำให้โควตารายสัปดาห์หมดเร็วขึ้น แนะนำให้บีบอัดบริบทหรือเริ่มแชทใหม่`;
    }
    if (lang === "it") {
      const miss = streak === 1 ? "cache miss consecutivo" : "cache miss consecutivi";
      const verb = streak === 1 ? "può" : "possono";
      return `⚠ ${streak} ${miss} (${uncached} di input non in cache) ${verb} consumare più rapidamente la quota settimanale. Valuta di compattare o aprire una nuova chat.`;
    }
    if (lang === "pl") {
      const miss = plPluralWeb(streak, "nietrafienie", "nietrafienia", "nietrafień");
      const verb = streak === 1 ? "może" : "mogą";
      return `⚠ ${streak} ${miss} cache z rzędu (${uncached} wejścia bez cache) ${verb} szybciej zużywać limit tygodniowy. Rozważ kompresję lub nowy czat.`;
    }
    if (lang === "ar") {
      const missLabel = arPluralWeb(streak, "0 إخفاقات Cache", "إخفاق Cache واحد", "إخفاقان متتاليان في Cache", `${streak} إخفاقات Cache متتالية`, `${streak} إخفاق Cache متتاليًا`, `${streak} إخفاق Cache متتالٍ`);
      return `⚠ ${missLabel} (${uncached} مدخلات دون Cache) قد تستنزف الحصة الأسبوعية أسرع. فكّر في ضغط السياق أو بدء محادثة جديدة.`;
    }
    if (lang === "uk") {
      const miss = ukPluralWeb(streak, "промах", "промахи", "промахів");
      const verb = (streak % 10 === 1 && streak % 100 !== 11) ? "може" : "можуть";
      return `⚠ ${streak} ${miss} кешу поспіль (${uncached} без кешу) ${verb} швидше витрачати тижневу квоту. Рекомендуємо стиснути контекст або почати новий чат.`;
    }
    if (lang === "he") {
      const missLabel = hePluralWeb(streak, "החטאת Cache 1 ברצף", "2 החטאות Cache ברצף", `${streak} החטאות Cache ברצף`);
      return `⚠ ${missLabel} (${uncached} קלט ללא Cache) עלולות לצרוך את המכסה השבועית מהר יותר. מומלץ לדחוס את ההקשר או לפתוח צ'אט חדש.`;
    }
    if (lang === "ms") {
      return `⚠ ${streak} kegagalan cache berturut-turut (${uncached} input tanpa cache) boleh menghabiskan kuota mingguan dengan lebih cepat. Pertimbangkan untuk memampatkan konteks atau memulakan sembang baharu.`;
    }
    if (lang === "ja") {
      return `⚠ 直近 ${streak} ステップ連続でキャッシュ未命中（再計算 ${uncached}）。週間クォータを急消費する恐れがあります。圧縮または新規チャットをおすすめします。`;
    }
    if (lang === "zh-Hant") {
      return `⚠ 近 ${streak} 步均未命中快取（累計重算 ${uncached}），可能正在加速消耗每週額度，建議壓縮或開啟新對話。`;
    }
    return `⚠ 近 ${streak} 步均未命中缓存（累计重算 ${uncached}），可能正在加速消耗周额度，建议压缩或开启新会话。`;
  }

  if (diag.staleIdleMinutes !== null) {
    const mins = diag.staleIdleMinutes;
    const h = Math.floor(mins / 60);
    const rem = mins % 60;
    const idleText =
      lang === "en"
        ? mins < 60 ? `${mins} min` : rem === 0 ? `${h}h` : `${h}h ${rem}m`
        : lang === "tr"
          ? mins < 60 ? `${mins} dk` : rem === 0 ? `${h} sa` : `${h} sa ${rem} dk`
          : lang === "vi"
            ? mins < 60 ? `${mins} phút` : rem === 0 ? `${h} giờ` : `${h} giờ ${rem} phút`
            : lang === "ko"
              ? mins < 60 ? `${mins}분` : rem === 0 ? `${h}시간` : `${h}시간 ${rem}분`
              : lang === "pt-BR"
                ? mins < 60 ? `${mins} min` : rem === 0 ? `${h}h` : `${h}h ${rem}min`
                : lang === "ru"
                  ? mins < 60 ? `${mins} мин` : rem === 0 ? `${h} ч` : `${h} ч ${rem} мин`
                  : lang === "es"
                    ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} h` : `${h} h ${rem} min`
                    : lang === "de"
                      ? mins < 60 ? `${mins} Min.` : rem === 0 ? `${h} Std.` : `${h} Std. ${rem} Min.`
                      : lang === "fr"
                        ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} h` : `${h} h ${rem} min`
                        : lang === "id"
                          ? mins < 60 ? `${mins} mnt` : rem === 0 ? `${h} jam` : `${h} jam ${rem} mnt`
                          : lang === "th"
                            ? mins < 60 ? `${mins} นาที` : rem === 0 ? `${h} ชม.` : `${h} ชม. ${rem} นาที`
                            : lang === "it"
                              ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} h` : `${h} h ${rem} min`
                              : lang === "pl"
                                ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} godz.` : `${h} godz. ${rem} min`
                                : lang === "ar"
                                  ? mins < 60 ? `${mins} د` : rem === 0 ? `${h} س` : `${h} س ${rem} د`
                                  : lang === "uk"
                                    ? mins < 60 ? `${mins} хв` : rem === 0 ? `${h} год` : `${h} год ${rem} хв`
                                    : lang === "he"
                                      ? mins < 60 ? `${mins} דק׳` : rem === 0 ? `${h} שע׳` : `${h} שע׳ ${rem} דק׳`
                                      : lang === "ms"
                                        ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} jam` : `${h} jam ${rem} min`
                                        : lang === "ja"
                  ? mins < 60 ? `${mins} 分` : rem === 0 ? `${h} 時間` : `${h} 時間 ${rem} 分`
                  : lang === "zh-Hant"
                    ? mins < 60 ? `${mins} 分鐘` : rem === 0 ? `${h} 小時` : `${h} 小時 ${rem} 分鐘`
                    : mins < 60 ? `${mins} 分钟` : rem === 0 ? `${h} 小时` : `${h} 小时 ${rem} 分钟`;
    const usedText = formatCompactTokensWeb(meter.usedTokens);
    if (lang === "en") {
      return `❄ Idle for ${idleText} — prompt cache for ~${usedText} context may have expired. Continuing may recompute full input; consider compacting or starting a new session.`;
    }
    if (lang === "tr") {
      return `❄ ${idleText} süredir boşta — yaklaşık ${usedText} bağlam için prompt cache süresi dolmuş olabilir. Devam etmek tüm girdiyi yeniden hesaplayabilir; sıkıştırmayı veya yeni sohbet başlatmayı düşünün.`;
    }
    if (lang === "vi") {
      return `❄ Đã nhàn rỗi ${idleText} — bộ nhớ đệm cho khoảng ${usedText} ngữ cảnh có thể đã hết hạn. Tiếp tục có thể tính lại toàn bộ đầu vào; nên nén hoặc mở cuộc trò chuyện mới.`;
    }
    if (lang === "ko") {
      return `❄ ${idleText} 동안 유휴 상태입니다 — 약 ${usedText} 컨텍스트의 프롬프트 캐시가 만료되었을 수 있습니다. 계속하면 전체 입력을 다시 계산할 수 있으므로 압축하거나 새 대화를 시작하세요.`;
    }
    if (lang === "pt-BR") {
      return `❄ Inativo há ${idleText} — o cache de prompt para ~${usedText} de contexto pode ter expirado. Continuar pode recalcular toda a entrada; considere compactar ou iniciar uma nova conversa.`;
    }
    if (lang === "ru") {
      return `❄ Простой ${idleText} — кэш промпта для ~${usedText} контекста мог истечь. Продолжение может пересчитать весь ввод; лучше сжать контекст или начать новый чат.`;
    }
    if (lang === "es") {
      return `❄ Inactivo durante ${idleText} — la caché de prompt para ~${usedText} de contexto puede haber expirado. Continuar puede recalcular toda la entrada; considera compactar o abrir un nuevo chat.`;
    }
    if (lang === "de") {
      return `❄ Seit ${idleText} inaktiv — der Prompt-Cache für ~${usedText} Kontext könnte abgelaufen sein. Weitermachen berechnet den Input ggf. neu; Komprimieren oder neuer Chat empfohlen.`;
    }
    if (lang === "fr") {
      return `❄ Inactif depuis ${idleText} — le cache de prompt pour ~${usedText} de contexte a peut-être expiré. Continuer risque de recalculer toute l'entrée ; pensez à compacter ou à ouvrir un nouveau chat.`;
    }
    if (lang === "id") {
      return `❄ Tidak aktif selama ${idleText} — cache prompt untuk konteks ~${usedText} mungkin sudah kedaluwarsa. Melanjutkan dapat menghitung ulang seluruh input; pertimbangkan meringkas atau membuka chat baru.`;
    }
    if (lang === "th") {
      return `❄ ไม่ได้ใช้งานมา ${idleText} — แคชพรอมต์สำหรับบริบท ~${usedText} อาจหมดอายุแล้ว การคุยต่ออาจคำนวณอินพุตทั้งหมดใหม่ แนะนำให้บีบอัดหรือเริ่มแชทใหม่`;
    }
    if (lang === "it") {
      return `❄ Inattivo da ${idleText} — la cache del prompt per ~${usedText} di contesto potrebbe essere scaduta. Continuare potrebbe ricalcolare l'intero input; valuta di compattare o aprire una nuova chat.`;
    }
    if (lang === "pl") {
      return `❄ Bezczynność przez ${idleText} — cache promptu dla kontekstu ~${usedText} mógł wygasnąć. Kontynuacja może przeliczyć całe wejście; rozważ kompresję lub nowy czat.`;
    }
    if (lang === "ar") {
      return `❄ خامل منذ ${idleText} — قد تكون ذاكرة Cache لسياق ~${usedText} قد انتهت. قد تؤدي المتابعة لإعادة احتساب كامل المدخلات؛ فكّر في الضغط أو بدء محادثة جديدة.`;
    }
    if (lang === "uk") {
      return `❄ Бездіяльність ${idleText} — кеш промпта для ~${usedText} контексту міг застаріти. Продовження може перерахувати весь ввід; варто стиснути контекст або почати новий чат.`;
    }
    if (lang === "he") {
      return `❄ חוסר פעילות במשך ${idleText} — מטמון הפרומפט עבור הקשר של ~${usedText} אולי פג תוקף. המשך עלול לחשב מחדש את כל הקלט; מומלץ לדחוס או לפתוח צ'אט חדש.`;
    }
    if (lang === "ms") {
      return `❄ Melahu selama ${idleText} — cache prom untuk konteks ~${usedText} mungkin telah tamat tempoh. Meneruskan mungkin mengira semula keseluruhan input; pertimbangkan pemampatan atau sembang baharu.`;
    }
    if (lang === "ja") {
      return `❄ ${idleText} 間アイドル状態です。約 ${usedText} のキャッシュが失効している可能性があります。このまま続行すると入力を再計算するため、圧縮または新規チャットをおすすめします。`;
    }
    if (lang === "zh-Hant") {
      return `❄ 已閒置 ${idleText}，約 ${usedText} 上下文快取可能已失效；直接續聊將重算輸入額度，建議先壓縮或開啟新對話。`;
    }
    return `❄ 已闲置 ${idleText}，约 ${usedText} 上下文缓存可能已失效；直接续聊将重算输入额度，建议先压缩或开启新会话。`;
  }

  const pct = Math.min(Math.max(Number(meter.percentage) || 0, 0), 100);
  const pctInt = Math.round(pct);
  if (meter.isOverflow || pct >= 95) {
    if (lang === "en") {
      return `⚠ Context window is nearly full (${pctInt}%) — auto-compaction or truncation may trigger at any time. Consider compacting now or starting a new session.`;
    }
    if (lang === "tr") {
      return `⚠ Bağlam penceresi neredeyse dolu (%${pctInt}) — otomatik sıkıştırma veya kırpma her an tetiklenebilir. Şimdi sıkıştırmayı veya yeni sohbet açmayı düşünün.`;
    }
    if (lang === "vi") {
      return `⚠ Cửa sổ ngữ cảnh gần đầy (${pctInt}%) — tự động nén hoặc cắt bớt có thể kích hoạt bất cứ lúc nào. Nên nén ngay hoặc mở cuộc trò chuyện mới.`;
    }
    if (lang === "ko") {
      return `⚠ 컨텍스트 창이 거의 가득 찼습니다(${pctInt}%) — 언제든 자동 압축이나 잘림이 발생할 수 있습니다. 지금 압축하거나 새 대화를 시작하세요.`;
    }
    if (lang === "pt-BR") {
      return `⚠ A janela de contexto está quase cheia (${pctInt}%) — a compactação automática ou o corte pode ocorrer a qualquer momento. Considere compactar agora ou iniciar uma nova conversa.`;
    }
    if (lang === "ru") {
      return `⚠ Окно контекста почти заполнено (${pctInt}%) — в любой момент может сработать автосжатие или обрезка. Рекомендуется сжать сейчас или начать новый чат.`;
    }
    if (lang === "es") {
      return `⚠ La ventana de contexto está casi llena (${pctInt}%) — la compactación automática o el recorte pueden activarse en cualquier momento. Considera compactar ahora o iniciar un nuevo chat.`;
    }
    if (lang === "de") {
      return `⚠ Das Kontextfenster ist fast voll (${pctInt}%) — Auto-Komprimierung oder Kürzung kann jederzeit greifen. Jetzt komprimieren oder neuen Chat starten empfohlen.`;
    }
    if (lang === "fr") {
      return `⚠ La fenêtre de contexte est presque pleine (${pctInt} %) — un compactage automatique ou une troncature peut se déclencher à tout moment. Pensez à compacter maintenant ou à démarrer un nouveau chat.`;
    }
    if (lang === "id") {
      return `⚠ Jendela konteks hampir penuh (${pctInt}%) — pemadatan otomatis atau pemotongan dapat terjadi kapan saja. Pertimbangkan meringkas sekarang atau memulai chat baru.`;
    }
    if (lang === "th") {
      return `⚠ หน้าต่างบริบทใกล้เต็มแล้ว (${pctInt}%) — ระบบอาจบีบอัดอัตโนมัติหรือตัดข้อความได้ทุกเมื่อ แนะนำให้บีบอัดตอนนี้หรือเริ่มแชทใหม่`;
    }
    if (lang === "it") {
      return `⚠ La finestra di contesto è quasi piena (${pctInt}%) — la compattazione automatica o il troncamento può attivarsi in qualsiasi momento. Valuta di compattare ora o aprire una nuova chat.`;
    }
    if (lang === "pl") {
      return `⚠ Okno kontekstu jest prawie pełne (${pctInt}%) — automatyczna kompresja lub przycięcie może uruchomić się w każdej chwili. Rozważ kompresję teraz lub nowy czat.`;
    }
    if (lang === "ar") {
      return `⚠ نافذة السياق شبه ممتلئة (${pctInt}%) — قد يبدأ الضغط التلقائي أو الاقتطاع في أي لحظة. يُنصح بالضغط الآن أو بدء محادثة جديدة.`;
    }
    if (lang === "uk") {
      return `⚠ Вікно контексту майже заповнене (${pctInt}%) — у будь-який момент може спрацювати автостиснення або обрізання. Рекомендуємо стиснути зараз або почати новий чат.`;
    }
    if (lang === "he") {
      return `⚠ חלון ההקשר כמעט מלא (${pctInt}%) — דחיסה אוטומטית או חיתוך עלולים להתרחש בכל רגע. מומלץ לדחוס כעת או לפתוח צ'אט חדש.`;
    }
    if (lang === "ms") {
      return `⚠ Tetingkap konteks hampir penuh (${pctInt}%) — pemampatan automatik atau pemotongan boleh berlaku bila-bila masa. Pertimbangkan untuk memampatkan sekarang atau memulakan sembang baharu.`;
    }
    if (lang === "ja") {
      return `⚠ コンテキスト上限間近（${pctInt}%）です。自動圧縮や切り詰めが発生する恐れがあるため、今すぐ圧縮するか新規チャットをおすすめします。`;
    }
    if (lang === "zh-Hant") {
      return `⚠ 上下文視窗已接近上限（${pctInt}%），隨時可能觸發自動壓縮或截斷，建議先一鍵壓縮保留關鍵上下文，或開啟新對話。`;
    }
    return `⚠ 上下文窗口已接近上限（${pctInt}%），随时可能触发自动压缩或截断，建议先一键压缩保留关键上下文，或开启新会话。`;
  }
  if (pct >= 75) {
    if (lang === "en") {
      return `ℹ Context is at ${pctInt}%, approaching auto-compaction. Compacting before the next long step helps avoid redundant input cost.`;
    }
    if (lang === "tr") {
      return `ℹ Bağlam %${pctInt} dolu ve otomatik sıkıştırmaya yaklaşıyor. Bir sonraki uzun adımdan önce sıkıştırmak gereksiz girdi maliyetini azaltır.`;
    }
    if (lang === "vi") {
      return `ℹ Ngữ cảnh đã dùng ${pctInt}%, sắp chạm ngưỡng tự động nén. Nén trước bước dài tiếp theo giúp tránh chi phí đầu vào lặp lại.`;
    }
    if (lang === "ko") {
      return `ℹ 컨텍스트 사용량이 ${pctInt}%에 도달해 자동 압축 임계값에 근접했습니다. 다음 긴 작업 전에 압축하면 중복 입력 비용을 줄일 수 있습니다.`;
    }
    if (lang === "pt-BR") {
      return `ℹ O contexto está em ${pctInt}%, aproximando-se da compactação automática. Compactar antes da próxima etapa longa ajuda a evitar custo redundante de entrada.`;
    }
    if (lang === "ru") {
      return `ℹ Контекст заполнен на ${pctInt}%, близко к автосжатию. Сжатие перед следующим длинным шагом поможет избежать лишнего расхода ввода.`;
    }
    if (lang === "es") {
      return `ℹ El contexto está al ${pctInt}%, cerca de la compactación automática. Compactar antes del siguiente paso largo ayuda a evitar costos redundantes de entrada.`;
    }
    if (lang === "de") {
      return `ℹ Kontext bei ${pctInt}%, nahe der Auto-Komprimierung. Vor dem nächsten großen Schritt zu komprimieren spart doppelte Input-Kosten.`;
    }
    if (lang === "fr") {
      return `ℹ Contexte à ${pctInt} %, proche du compactage automatique. Compacter avant la prochaine grande étape évite des coûts d'entrée redondants.`;
    }
    if (lang === "id") {
      return `ℹ Konteks di ${pctInt}%, mendekati pemadatan otomatis. Meringkas sebelum langkah panjang berikutnya membantu menghindari biaya input berulang.`;
    }
    if (lang === "th") {
      return `ℹ บริบทใช้ไป ${pctInt}% ใกล้ถึงเกณฑ์บีบอัดอัตโนมัติ การบีบอัดก่อนเริ่มขั้นตอนยาวถัดไปจะช่วยลดการคำนวณอินพุตซ้ำ`;
    }
    if (lang === "it") {
      return `ℹ Il contesto è al ${pctInt}%, vicino alla compattazione automatica. Compattare prima del prossimo passaggio lungo aiuta a evitare costi di input ridondanti.`;
    }
    if (lang === "pl") {
      return `ℹ Kontekst wynosi ${pctInt}% i zbliża się do automatycznej kompresji. Kompresja przed kolejnym długim krokiem pomaga uniknąć nadmiarowego zużycia wejścia.`;
    }
    if (lang === "ar") {
      return `ℹ السياق عند ${pctInt}% ويقترب من الضغط التلقائي. يساعد الضغط قبل الخطوة الطويلة التالية على تجنّب تكلفة الإدخال المتكرر.`;
    }
    if (lang === "uk") {
      return `ℹ Контекст заповнено на ${pctInt}%, близько до автостиснення. Стиснення перед наступним довгим кроком допоможе уникнути зайвих витрат вводу.`;
    }
    if (lang === "he") {
      return `ℹ ההקשר עומד על ${pctInt}% ומתקרב לדחיסה אוטומטית. דחיסה לפני השלב הארוך הבא תסייע למנוע עלות קלט כפולה.`;
    }
    if (lang === "ms") {
      return `ℹ Konteks berada pada ${pctInt}%, menghampiri pemampatan automatik. Memampatkan sebelum langkah panjang seterusnya membantu mengelakkan kos input berulang.`;
    }
    if (lang === "ja") {
      return `ℹ コンテキスト使用率が ${pctInt}% に達し、自動圧縮のしきい値に近づいています。長い作業の前に圧縮すると再入力コストを抑えられます。`;
    }
    if (lang === "zh-Hant") {
      return `ℹ 上下文已用 ${pctInt}%，臨近自動壓縮門檻；繼續長任務前建議先一鍵壓縮，減少後續重複輸入消耗。`;
    }
    return `ℹ 上下文已用 ${pctInt}%，临近自动压缩阈值；继续长任务前建议先一键压缩，减少后续重复输入消耗。`;
  }
  return "";
}

function formatSessionTotalsHeaderWeb(steps) {
  const lang = getDesktopUiLangWeb();
  if (lang === "en") {
    return steps > 0 ? `Session Total · ${steps} steps` : "Session Total";
  }
  if (lang === "tr") {
    return steps > 0 ? `Oturum Toplamı · ${steps} adım` : "Oturum Toplamı";
  }
  if (lang === "vi") {
    return steps > 0 ? `Tổng phiên · ${steps} bước` : "Tổng phiên";
  }
  if (lang === "ko") {
    return steps > 0 ? `세션 누적 · ${steps}단계` : "세션 누적";
  }
  if (lang === "pt-BR") {
    return steps > 0 ? `Total da sessão · ${steps} etapas` : "Total da sessão";
  }
  if (lang === "ru") {
    return steps > 0 ? `Итог сессии · ${steps} шаг.` : "Итог сессии";
  }
  if (lang === "es") {
    return steps > 0 ? `Total de sesión · ${steps} pasos` : "Total de sesión";
  }
  if (lang === "de") {
    return steps > 0 ? `Sitzung gesamt · ${steps} Schritte` : "Sitzung gesamt";
  }
  if (lang === "fr") {
    return steps > 0 ? `Total de la session · ${steps} ${steps === 1 ? "étape" : "étapes"}` : "Total de la session";
  }
  if (lang === "id") {
    return steps > 0 ? `Total sesi · ${steps} langkah` : "Total sesi";
  }
  if (lang === "th") {
    return steps > 0 ? `รวมทั้งเซสชัน · ${steps} ขั้นตอน` : "รวมทั้งเซสชัน";
  }
  if (lang === "it") {
    return steps > 0 ? `Totale sessione · ${steps} ${steps === 1 ? "passaggio" : "passaggi"}` : "Totale sessione";
  }
  if (lang === "pl") {
    return steps > 0 ? `Łącznie w sesji · ${steps} ${plPluralWeb(steps, "krok", "kroki", "kroków")}` : "Łącznie w sesji";
  }
  if (lang === "ar") {
    return steps > 0 ? `إجمالي الجلسة · ${arPluralWeb(steps, "0 خطوات", "خطوة واحدة", "خطوتان", `${steps} خطوات`, `${steps} خطوة`, `${steps} خطوة`)}` : "إجمالي الجلسة";
  }
  if (lang === "uk") {
    return steps > 0 ? `Разом за сесію · ${steps} ${ukPluralWeb(steps, "крок", "кроки", "кроків")}` : "Разом за сесію";
  }
  if (lang === "he") {
    return steps > 0 ? `סה"כ בסשן · ${steps} ${steps === 1 ? "שלב" : "שלבים"}` : `סה"כ בסשן`;
  }
  if (lang === "ms") {
    return steps > 0 ? `Jumlah Sesi · ${steps} langkah` : "Jumlah Sesi";
  }
  if (lang === "ja") {
    return steps > 0 ? `セッション累計 · ${steps} ステップ` : "セッション累計";
  }
  if (lang === "zh-Hant") {
    return steps > 0 ? `本對話累計 · ${steps} 步` : "本對話累計";
  }
  return steps > 0 ? `本会话累计 · ${steps} 步` : "本会话累计";
}

function updateContextMeterUI(meter, isRunning, hasPendingInteraction) {
  currentContextMeter = meter;
  if (typeof isRunning === "boolean") currentContextIsRunning = isRunning;
  if (typeof hasPendingInteraction === "boolean") currentContextHasPending = hasPendingInteraction;
  const ringBtn = document.getElementById("chat-context-ring-btn");
  const ringCircle = document.getElementById("context-ring-circle");
  const ringText = document.getElementById("context-ring-text");
  const cacheBadge = document.getElementById("context-cache-badge");
  const speedBadge = document.getElementById("context-speed-badge");

  if (!ringBtn || !meter) {
    if (ringBtn) ringBtn.classList.add("hidden");
    return;
  }

  const diag = getContextCacheDiagnostics(meter, currentContextIsRunning, currentContextHasPending);
  const shouldShow = window.CompactModePrefs
    ? window.CompactModePrefs.shouldShowContextMeter(meter, currentContextIsRunning, currentContextHasPending)
    : true;
  if (!shouldShow) {
    ringBtn.classList.add("hidden");
  } else {
    ringBtn.classList.remove("hidden");
  }
  const pct = Math.min(Math.max(meter.percentage || 0, 0), 100);
  if (ringCircle) {
    ringCircle.setAttribute("stroke-dasharray", `${pct.toFixed(1)}, 100`);
    ringCircle.classList.remove("warn", "danger");
    if (pct >= 90 || meter.isOverflow) {
      ringCircle.classList.add("danger");
    } else if (pct >= 70 || diag.hasWarning) {
      ringCircle.classList.add("warn");
    }
  }
  if (ringText) {
    ringText.textContent = `${Math.round(pct)}%`;
  }
  if (cacheBadge) {
    if (diag.isMissStreak) {
      cacheBadge.textContent = "⚠";
      cacheBadge.classList.remove("hidden");
    } else if (diag.staleIdleMinutes !== null) {
      cacheBadge.textContent = "❄";
      cacheBadge.classList.remove("hidden");
    } else {
      cacheBadge.textContent = "";
      cacheBadge.classList.add("hidden");
    }
  }
  if (speedBadge) {
    if ((currentContextIsRunning || meter.tokensPerSecond > 0) && meter.tokensPerSecond > 0) {
      speedBadge.textContent = `⚡ ${meter.tokensPerSecond.toFixed(1)} t/s`;
      speedBadge.classList.remove("hidden");
    } else {
      speedBadge.classList.add("hidden");
    }
  }

  if (typeof SubagentManager !== "undefined" && SubagentManager.parentId && meter.modelName) {
    const m = String(meter.modelName).trim();
    if (m && SubagentManager.model !== m) {
      SubagentManager.model = m;
      SubagentManager.applyReadOnly(currentContextIsRunning);
    }
  }

  // If audit modal is open, keep it fresh
  const sheet = document.getElementById("sheet-audit");
  if (sheet && !sheet.classList.contains("hidden")) {
    renderAuditSheetContent(meter);
  }
}

function formatAuditModelRouteWeb(meter) {
  const actual = String(meter?.modelName || "").trim();
  if (!actual) return { text: "", isRouted: false, title: "" };
  const requested = String(meter?.requestedModel || "").trim();
  let configured = "";
  if (!requested && typeof activeModel === "string" && activeModel && typeof modelDisplayName === "function") {
    const dn = String(modelDisplayName(activeModel) || "").trim();
    if (dn && dn !== activeModel) configured = dn;
  }
  const source = requested || configured;
  const norm = (s) => s.toLowerCase().replace(/\s+/g, " ").trim();
  const isRouted = Boolean(source && norm(source) !== norm(actual));
  const compact = (s) => (typeof formatFullNameToCompact === "function"
    ? formatFullNameToCompact(s).replace("· Orchestrator", "· Orch") || s
    : s);
  const text = isRouted ? `${compact(source)} → ${compact(actual)}` : actual;
  const title = isRouted ? `${source} → ${actual}` : actual;
  return { text, isRouted, title };
}

function renderAuditSheetContent(meter) {
  if (!meter) return;
  const routeEl = document.getElementById("audit-model-route");
  if (routeEl) {
    const route = formatAuditModelRouteWeb(meter);
    if (route.text) {
      routeEl.textContent = route.text;
      routeEl.title = route.title;
      routeEl.classList.toggle("is-routed", route.isRouted);
      routeEl.classList.remove("hidden");
    } else {
      routeEl.textContent = "";
      routeEl.title = "";
      routeEl.classList.remove("is-routed");
      routeEl.classList.add("hidden");
    }
  }
  const usedEl = document.getElementById("audit-used-tokens");
  const maxEl = document.getElementById("audit-max-tokens");
  const fillEl = document.getElementById("audit-progress-fill");
  const ttftEl = document.getElementById("audit-ttft-val");
  const tpsEl = document.getElementById("audit-tps-val");
  const durEl = document.getElementById("audit-stream-duration");
  const inpEl = document.getElementById("audit-input-tokens");
  const capEl = document.getElementById("audit-cache-tokens");
  const outEl = document.getElementById("audit-output-tokens");
  const thinkEl = document.getElementById("audit-thinking-tokens");
  const noticeEl = document.getElementById("audit-cache-notice");

  const fmtMeterInt = (v) => (window.I18n?.isAr?.() ? Number(v || 0).toLocaleString("ar-u-nu-latn") : (window.I18n?.isHe?.() ? Number(v || 0).toLocaleString("he-u-nu-latn") : Number(v || 0).toLocaleString()));
  const diag = getContextCacheDiagnostics(meter, currentContextIsRunning, currentContextHasPending);
  const pct = Math.min(Math.max(meter.percentage || 0, 0), 100);
  if (usedEl) usedEl.textContent = fmtMeterInt(meter.usedTokens || 0);
  if (maxEl) maxEl.textContent = meter.maxTokens >= 1000 ? `${Math.round(meter.maxTokens / 1000)}k` : String(meter.maxTokens || 200000);
  if (fillEl) {
    fillEl.style.width = `${pct}%`;
    fillEl.style.background =
      pct >= 90 || meter.isOverflow
        ? "var(--ios-red, #ff3b30)"
        : pct >= 70 || diag.hasWarning
          ? "var(--ios-orange, #ff9500)"
          : "var(--ios-green, #34c759)";
  }
  if (ttftEl) ttftEl.textContent = meter.timeToFirstTokenSec > 0 ? meter.timeToFirstTokenSec.toFixed(2) : "--";
  if (tpsEl) tpsEl.textContent = meter.tokensPerSecond > 0 ? meter.tokensPerSecond.toFixed(1) : "--";
  if (durEl) durEl.textContent = meter.streamingDurationSec > 0 ? meter.streamingDurationSec.toFixed(2) : "--";

  if (inpEl) inpEl.textContent = fmtMeterInt(meter.inputTokens || 0);
  if (capEl) {
    const baseText = fmtMeterInt(meter.cacheReadTokens || 0);
    capEl.textContent = diag.hitRate !== null ? `${baseText} (${Math.round(diag.hitRate)}%)` : baseText;
    const lowHit = diag.isMissStreak || (diag.hitRate !== null && (Number(meter.usedTokens) || 0) >= 24000 && diag.hitRate < 20);
    capEl.classList.toggle("audit-val-warn", lowHit);
  }
  if (outEl) outEl.textContent = fmtMeterInt(meter.outputTokens || 0);
  if (thinkEl) thinkEl.textContent = fmtMeterInt(meter.thinkingTokens || 0);

  const sessionSection = document.getElementById("audit-session-section");
  if (sessionSection) {
    const sessSteps = Number(meter.sessionSteps) || 0;
    const sessInp = Number(meter.sessionInputTokens) || 0;
    const sessCache = Number(meter.sessionCacheReadTokens) || 0;
    const sessOut = Number(meter.sessionOutputTokens) || 0;
    const sessThink = Number(meter.sessionThinkingTokens) || 0;
    const hasSessionTotals = sessSteps > 0 || sessInp + sessCache + sessOut + sessThink > 0;
    if (hasSessionTotals) {
      sessionSection.classList.remove("hidden");
      const titleEl = document.getElementById("audit-session-title");
      const costEl = document.getElementById("audit-session-cost");
      const sInpEl = document.getElementById("audit-session-input");
      const sCacheEl = document.getElementById("audit-session-cache");
      const sOutEl = document.getElementById("audit-session-output");
      const sThinkEl = document.getElementById("audit-session-thinking");
      if (titleEl) titleEl.textContent = formatSessionTotalsHeaderWeb(sessSteps);
      if (costEl) {
        const cost = Number(meter.sessionCostUsd) || 0;
        if (cost >= 0.01) {
          costEl.textContent = `≈ $${cost.toFixed(2)}`;
          costEl.classList.remove("hidden");
        } else {
          costEl.textContent = "";
          costEl.classList.add("hidden");
        }
      }
      if (sInpEl) sInpEl.textContent = fmtMeterInt(sessInp);
      if (sCacheEl) {
        let sessHitRate = null;
        if (typeof meter.sessionCacheHitRate === "number" && Number.isFinite(meter.sessionCacheHitRate)) {
          sessHitRate = Math.min(Math.max(meter.sessionCacheHitRate, 0), 100);
        } else if (sessInp + sessCache > 0) {
          sessHitRate = (sessCache / (sessInp + sessCache)) * 100;
        }
        const baseText = fmtMeterInt(sessCache);
        sCacheEl.textContent = sessHitRate !== null ? `${baseText} (${Math.round(sessHitRate)}%)` : baseText;
      }
      if (sOutEl) sOutEl.textContent = fmtMeterInt(sessOut);
      if (sThinkEl) sThinkEl.textContent = fmtMeterInt(sessThink);
      const splitWrap = document.getElementById("audit-subagent-split");
      if (splitWrap) {
        const subCount = Number(meter.subagentCount) || 0;
        const subTok = Number(meter.subagentTotalTokens) || 0;
        if (subCount > 0 || subTok > 0) {
          splitWrap.classList.remove("hidden");
          const lang = getDesktopUiLangWeb();
          const mainSteps = Number(meter.mainSessionSteps) || 0;
          const subSteps = Number(meter.subagentSteps) || 0;
          const mainTok = meter.mainSessionTotalTokens != null
            ? Number(meter.mainSessionTotalTokens) || 0
            : Math.max(0, (Number(meter.sessionTotalTokens) || (sessInp + sessCache + sessOut)) - subTok);
          const mainCost = Number(meter.mainSessionCostUsd) || 0;
          const subCost = Number(meter.subagentCostUsd) || 0;
          const nSub = Math.max(1, subCount);
          const mainLblEl = document.getElementById("audit-main-split-label");
          const subLblEl = document.getElementById("audit-sub-split-label");
          const mainValEl = document.getElementById("audit-main-split-val");
          const subValEl = document.getElementById("audit-sub-split-val");
          if (mainLblEl) {
            mainLblEl.textContent = lang === "en"
              ? (mainSteps > 0 ? `Main Chat (${mainSteps} steps)` : "Main Chat")
              : lang === "tr"
                ? (mainSteps > 0 ? `Ana Sohbet (${mainSteps} adım)` : "Ana Sohbet")
                : lang === "vi"
                  ? (mainSteps > 0 ? `Cuộc trò chuyện chính (${mainSteps} bước)` : "Cuộc trò chuyện chính")
                  : lang === "ko"
                    ? (mainSteps > 0 ? `메인 대화 (${mainSteps}단계)` : "메인 대화")
                    : lang === "pt-BR"
                      ? (mainSteps > 0 ? `Conversa principal (${mainSteps} etapas)` : "Conversa principal")
                      : lang === "ru"
                        ? (mainSteps > 0 ? `Основной чат (${mainSteps} шаг.)` : "Основной чат")
                        : lang === "es"
                          ? (mainSteps > 0 ? `Chat principal (${mainSteps} pasos)` : "Chat principal")
                          : lang === "de"
                            ? (mainSteps > 0 ? `Haupt-Chat (${mainSteps} Schritte)` : "Haupt-Chat")
                            : lang === "fr"
                              ? (mainSteps > 0 ? `Chat principal (${mainSteps} ${mainSteps === 1 ? "étape" : "étapes"})` : "Chat principal")
                              : lang === "id"
                                ? (mainSteps > 0 ? `Chat utama (${mainSteps} langkah)` : "Chat utama")
                                : lang === "th"
                                  ? (mainSteps > 0 ? `แชทหลัก (${mainSteps} ขั้นตอน)` : "แชทหลัก")
                                  : lang === "it"
                                    ? (mainSteps > 0 ? `Chat principale (${mainSteps} ${mainSteps === 1 ? "passaggio" : "passaggi"})` : "Chat principale")
                                    : lang === "pl"
                                      ? (mainSteps > 0 ? `Główny czat (${mainSteps} ${plPluralWeb(mainSteps, "krok", "kroki", "kroków")})` : "Główny czat")
                                      : lang === "ar"
                                        ? (mainSteps > 0 ? `المحادثة الرئيسية (${arPluralWeb(mainSteps, "0 خطوات", "خطوة واحدة", "خطوتان", `${mainSteps} خطوات`, `${mainSteps} خطوة`, `${mainSteps} خطوة`)})` : "المحادثة الرئيسية")
                                        : lang === "uk"
                                          ? (mainSteps > 0 ? `Основний чат (${mainSteps} ${ukPluralWeb(mainSteps, "крок", "кроки", "кроків")})` : "Основний чат")
                                          : lang === "he"
                                            ? (mainSteps > 0 ? `צ'אט ראשי (${mainSteps} ${mainSteps === 1 ? "שלב" : "שלבים"})` : "צ'אט ראשי")
                                            : lang === "ms"
                                              ? (mainSteps > 0 ? `Sembang Utama (${mainSteps} langkah)` : "Sembang Utama")
                                              : lang === "ja"
                        ? (mainSteps > 0 ? `メイン会話 (${mainSteps} ステップ)` : "メイン会話")
                        : lang === "zh-Hant"
                          ? (mainSteps > 0 ? `主對話（${mainSteps} 步）` : "主對話")
                          : (mainSteps > 0 ? `主对话（${mainSteps} 步）` : "主对话");
          }
          if (subLblEl) {
            subLblEl.textContent = lang === "en"
              ? (subSteps > 0 ? `Subagents ×${nSub} (${subSteps} steps)` : `Subagents ×${nSub}`)
              : lang === "tr"
                ? (subSteps > 0 ? `Alt Ajanlar ×${nSub} (${subSteps} adım)` : `Alt Ajanlar ×${nSub}`)
                : lang === "vi"
                  ? (subSteps > 0 ? `Tác nhân con ×${nSub} (${subSteps} bước)` : `Tác nhân con ×${nSub}`)
                  : lang === "ko"
                    ? (subSteps > 0 ? `서브에이전트 ×${nSub} (${subSteps}단계)` : `서브에이전트 ×${nSub}`)
                    : lang === "pt-BR"
                      ? (subSteps > 0 ? `Subagentes ×${nSub} (${subSteps} etapas)` : `Subagentes ×${nSub}`)
                      : lang === "ru"
                        ? (subSteps > 0 ? `Субагенты ×${nSub} (${subSteps} шаг.)` : `Субагенты ×${nSub}`)
                        : lang === "es"
                          ? (subSteps > 0 ? `Subagentes ×${nSub} (${subSteps} pasos)` : `Subagentes ×${nSub}`)
                          : lang === "de"
                            ? (subSteps > 0 ? `Subagenten ×${nSub} (${subSteps} Schritte)` : `Subagenten ×${nSub}`)
                            : lang === "fr"
                              ? (subSteps > 0 ? `Sous-agents ×${nSub} (${subSteps} ${subSteps === 1 ? "étape" : "étapes"})` : `Sous-agents ×${nSub}`)
                              : lang === "id"
                                ? (subSteps > 0 ? `Sub-agen ×${nSub} (${subSteps} langkah)` : `Sub-agen ×${nSub}`)
                                : lang === "th"
                                  ? (subSteps > 0 ? `ซับเอเจนต์ ×${nSub} (${subSteps} ขั้นตอน)` : `ซับเอเจนต์ ×${nSub}`)
                                  : lang === "it"
                                    ? (subSteps > 0 ? `Sub-agenti ×${nSub} (${subSteps} ${subSteps === 1 ? "passaggio" : "passaggi"})` : `Sub-agenti ×${nSub}`)
                                    : lang === "pl"
                                      ? (subSteps > 0 ? `Subagenci ×${nSub} (${subSteps} ${plPluralWeb(subSteps, "krok", "kroki", "kroków")})` : `Subagenci ×${nSub}`)
                                      : lang === "ar"
                                        ? (subSteps > 0 ? `الوكلاء الفرعيون ×${nSub} (${arPluralWeb(subSteps, "0 خطوات", "خطوة واحدة", "خطوتان", `${subSteps} خطوات`, `${subSteps} خطوة`, `${subSteps} خطوة`)})` : `الوكلاء الفرعيون ×${nSub}`)
                                        : lang === "uk"
                                          ? (subSteps > 0 ? `Субагенти ×${nSub} (${subSteps} ${ukPluralWeb(subSteps, "крок", "кроки", "кроків")})` : `Субагенти ×${nSub}`)
                                          : lang === "he"
                                            ? (subSteps > 0 ? `תת-סוכנים ×${nSub} (${subSteps} ${subSteps === 1 ? "שלב" : "שלבים"})` : `תת-סוכנים ×${nSub}`)
                                            : lang === "ms"
                                              ? (subSteps > 0 ? `Sub-ejen ×${nSub} (${subSteps} langkah)` : `Sub-ejen ×${nSub}`)
                                              : lang === "ja"
                        ? (subSteps > 0 ? `サブエージェント ×${nSub} (${subSteps} ステップ)` : `サブエージェント ×${nSub}`)
                        : lang === "zh-Hant"
                          ? (subSteps > 0 ? `子代理 ×${nSub}（${subSteps} 步）` : `子代理 ×${nSub}`)
                          : (subSteps > 0 ? `子智能体 ×${nSub}（${subSteps} 步）` : `子智能体 ×${nSub}`);
          }
          const fmtAuditInt = (v) => (lang === "ar" ? v.toLocaleString("ar-u-nu-latn") : (lang === "he" ? v.toLocaleString("he-u-nu-latn") : v.toLocaleString()));
          if (mainValEl) {
            mainValEl.textContent = mainCost >= 0.01 ? `${fmtAuditInt(mainTok)} (≈ $${mainCost.toFixed(2)})` : fmtAuditInt(mainTok);
          }
          if (subValEl) {
            subValEl.textContent = subCost >= 0.01 ? `${fmtAuditInt(subTok)} (≈ $${subCost.toFixed(2)})` : fmtAuditInt(subTok);
          }
        } else {
          splitWrap.classList.add("hidden");
        }
      }
    } else {
      sessionSection.classList.add("hidden");
    }
  }

  const compactedBadge = document.getElementById("audit-compacted-badge");
  if (compactedBadge) {
    compactedBadge.classList.toggle("hidden", !meter.compacted);
  }

  const breakdownDetails = document.getElementById("audit-breakdown-details");
  const breakdownBody = document.getElementById("audit-breakdown-body");
  if (breakdownDetails && breakdownBody) {
    const bd = meter.breakdown;
    const cats = bd && Array.isArray(bd.categories) ? bd.categories : [];
    const tops = bd && Array.isArray(bd.topConsumers) ? bd.topConsumers : [];
    if (cats.length > 0) {
      breakdownDetails.classList.remove("hidden");
      const p4 = (zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) => window.I18n?.pick
        ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
        : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
      const catMeta = {
        tools: { color: "#ff9500", label: p4("工具与命令", "工具與命令", "Tools & Output", "ツール出力", "Araçlar ve Çıktı", "Công cụ & Đầu ra", "도구 및 출력", "Ferramentas e saída", "Инструменты и вывод", "Herramientas y salida", "Tools & Ausgabe", "Outils et sorties", "Alat & Output", "เครื่องมือและผลลัพธ์", "Strumenti e output", "Narzędzia i wyniki", "الأدوات والمخرجات", "Інструменти й вивід", "כלים ופלט", "Alat & Output") },
        conversation: { color: "#007aff", label: p4("对话正文", "對話正文", "Conversation", "会話履歴", "Sohbet", "Cuộc trò chuyện", "대화", "Conversa", "Диалог", "Conversación", "Gespräch", "Conversation", "Percakapan", "บทสนทนา", "Conversazione", "Rozmowa", "المحادثة", "Діалог", "שיחה", "Perbualan") },
        thinking: { color: "#6366f1", label: p4("深度思考", "深度思考", "Thinking", "思考プロセス", "Düşünme", "Suy luận", "사고 과정", "Raciocínio", "Размышление", "Razonamiento", "Denken", "Réflexion", "Berpikir", "การคิดวิเคราะห์", "Riflessione", "Myślenie", "التفكير", "Міркування", "חשיבה", "Pemikiran") },
        system_attachments: { color: "#0ea5e9", label: p4("系统与附件", "系統與附件", "System & Files", "システム・添付", "Sistem ve Dosyalar", "Hệ thống & Tệp", "시스템 및 파일", "Sistema e arquivos", "Система и файлы", "Sistema y archivos", "System & Dateien", "Système et fichiers", "Sistem & File", "ระบบและไฟล์", "Sistema e file", "System i pliki", "النظام والملفات", "Система та файли", "מערכת וקבצים", "Sistem & Fail") }
      };
      const fmtTok = (n) => (typeof formatTokensCompact === "function" ? formatTokensCompact(n) : String(n || 0));
      const barSegs = cats
        .filter((c) => (Number(c.percent) || 0) > 0.2)
        .map((c) => {
          const meta = Object.prototype.hasOwnProperty.call(catMeta, c.key) ? catMeta[c.key] : { color: "#8e8e93", label: c.key };
          return `<span class="audit-breakdown-seg" style="flex:${Math.max(1.5, Number(c.percent) || 0)};background:${meta.color};"></span>`;
        })
        .join("");
      const catRows = cats
        .map((c) => {
          const meta = Object.prototype.hasOwnProperty.call(catMeta, c.key) ? catMeta[c.key] : { color: "#8e8e93", label: c.key };
          return `
            <div class="audit-breakdown-cat-row">
              <span class="audit-cat-dot" style="background:${meta.color};"></span>
              <span class="audit-cat-name">${escapeHtml(meta.label)}</span>
              <strong class="audit-cat-val">${escapeHtml(fmtTok(c.tokens))}</strong>
              <span class="audit-cat-pct">${Math.round(Number(c.percent) || 0)}%</span>
            </div>
          `;
        })
        .join("");
      let topHtml = "";
      if (tops.length > 0) {
        const topTitle = p4("占用最高 Top 3", "佔用最高 Top 3", "Top 3 Heaviest Steps", "消費量 Top 3 ステップ", "En Yoğun 3 Adım", "Top 3 bước tốn nhiều nhất", "상위 3개 최대 소비 단계", "Top 3 etapas mais pesadas", "Топ-3 самых тяжёлых шага", "Los 3 pasos más pesados", "Top 3 schwerste Schritte", "Top 3 des étapes les plus lourdes", "3 Langkah Terberat", "3 ขั้นตอนที่ใช้มากที่สุด", "Top 3 passaggi più pesanti", "Top 3 najcięższe kroki", "أثقل 3 خطوات استهلاكًا", "Топ-3 найважчі кроки", "3 השלבים הכבדים ביותר", "3 Langkah Terberat");
        const topRows = tops.slice(0, 3).map((item, idx) => {
          const stepAttr = Number.isFinite(Number(item.stepIndex)) ? ` data-step-index="${Number(item.stepIndex)}"` : "";
          const msgAttr = item.messageId ? ` data-msg-id="${escapeHtml(item.messageId)}"` : "";
          return `
            <button type="button" class="audit-consumer-row"${stepAttr}${msgAttr}>
              <span class="audit-consumer-rank">#${idx + 1}</span>
              <span class="audit-consumer-label">${escapeHtml(item.label || item.kind || "Step")}</span>
              <span class="audit-consumer-tok">~${escapeHtml(fmtTok(item.tokens))}</span>
            </button>
          `;
        }).join("");
        topHtml = `<div class="audit-top-title">${escapeHtml(topTitle)}</div><div class="audit-top-list">${topRows}</div>`;
      }
      breakdownBody.innerHTML = `<div class="audit-breakdown-bar">${barSegs}</div><div class="audit-breakdown-cats">${catRows}</div>${topHtml}`;
      breakdownBody.querySelectorAll(".audit-consumer-row").forEach((btn) => {
        btn.addEventListener("click", () => {
          const stepIdx = btn.getAttribute("data-step-index");
          closeAuditSheet();
          if (stepIdx !== null) {
            const streamRoot = document.getElementById("messages-stream");
            let target = streamRoot?.querySelector(`[data-step-index="${CSS.escape(stepIdx)}"]`) || null;
            if (!target && streamRoot) {
              const numIdx = Number(stepIdx);
              if (Number.isFinite(numIdx)) {
                const rows = Array.from(streamRoot.querySelectorAll("[data-step-index]"));
                for (let i = rows.length - 1; i >= 0; i--) {
                  const rowIdx = Number(rows[i].getAttribute("data-step-index"));
                  if (Number.isFinite(rowIdx) && rowIdx <= numIdx) {
                    target = rows[i];
                    break;
                  }
                }
              }
            }
            if (target) {
              target.scrollIntoView({ behavior: "smooth", block: "center" });
            }
          }
        });
      });
    } else {
      breakdownDetails.classList.add("hidden");
      breakdownBody.innerHTML = "";
    }
  }

  if (noticeEl) {
    const noticeText = formatCacheNoticeWeb(diag, meter);
    if (noticeText) {
      noticeEl.textContent = noticeText;
      noticeEl.classList.remove("hidden");
    } else {
      noticeEl.textContent = "";
      noticeEl.classList.add("hidden");
    }
  }
}

function openAuditSheet() {
  const sheet = document.getElementById("sheet-audit");
  if (!sheet) return;
  if (currentContextMeter) {
    renderAuditSheetContent(currentContextMeter);
  }
  sheet.classList.remove("hidden");
}

function closeAuditSheet() {
  const sheet = document.getElementById("sheet-audit");
  if (sheet) sheet.classList.add("hidden");
}

function sendCompactCommand() {
  closeAuditSheet();
  if (typeof sendMessage === "function") {
    const known = (typeof slashState !== "undefined" && Array.isArray(slashState.commands))
      ? slashState.commands.find((c) => (c?.name || "").toLowerCase() === "compact")
      : null;
    const compactCmd = known || { name: "compact", title: "compact", icon: "collapse_all", kind: "system" };
    sendMessage({ overrideText: "", overrideSlashes: [compactCmd], preserveDraft: true });
  }
}

document.addEventListener("DOMContentLoaded", () => {
  const ringBtn = document.getElementById("chat-context-ring-btn");
  if (ringBtn) ringBtn.addEventListener("click", openAuditSheet);

  const closeBtn = document.getElementById("btn-audit-close");
  if (closeBtn) closeBtn.addEventListener("click", closeAuditSheet);

  const compactBtn = document.getElementById("btn-audit-compact");
  if (compactBtn) compactBtn.addEventListener("click", sendCompactCommand);

  const sheet = document.getElementById("sheet-audit");
  if (sheet) {
    sheet.addEventListener("click", (e) => {
      if (e.target === sheet) closeAuditSheet();
    });
  }
});

// ==================== 方案 A 语音通话气泡（/voice/chats + 实时转录聚合） ====================

const voiceChatMessagesByCascade = new Map();

function syncVoiceChatMessagesFromServer(cascadeId, serverMessages) {
  if (!cascadeId || !Array.isArray(serverMessages)) return;
  const voiceItems = [];
  for (const m of serverMessages) {
    if (!m || !m.voiceChat) continue;
    voiceItems.push({
      type: "user",
      id: m.id || `voice-chat-${voiceItems.length}`,
      text: m.text || m.content || "",
      timestamp: m.timestamp || m.voiceChat.startedAt || "",
      voiceChat: m.voiceChat,
      isVoicePrompt: true,
    });
  }
  if (voiceItems.length > 0) {
    voiceChatMessagesByCascade.set(cascadeId, voiceItems);
  } else {
    voiceChatMessagesByCascade.delete(cascadeId);
  }
}

function getVoiceChatItemsForCascade(cascadeId) {
  if (!cascadeId) return [];
  const persisted = voiceChatMessagesByCascade.get(cascadeId) || [];
  const out = persisted.slice();
  if (typeof WebVoiceCallManager !== "undefined" && typeof WebVoiceCallManager.getPendingVoiceBubbleItem === "function") {
    const liveItem = WebVoiceCallManager.getPendingVoiceBubbleItem(cascadeId, persisted);
    if (liveItem) out.push(liveItem);
  }
  return out;
}

function rerenderCurrentWebVoiceView() {
  if (!activeCascadeId) return;
  const cached = typeof getSessionStepsCache === "function" ? getSessionStepsCache(activeCascadeId) : null;
  const steps = Array.isArray(cached?.steps) ? cached.steps : [];
  const running = Boolean(cached?.isRunning || isCascadeRunning(activeCascadeId));
  scheduleRenderMessages(steps, running);
}

function isWebVoicePromptText(raw) {
  const s = String(raw || "").trim();
  if (!s) return false;
  return (
    s.includes("<talker_agent_context>") ||
    s.includes("</talker_agent_context>") ||
    s.includes("<voice_call_context>") ||
    s.includes("</voice_call_context>") ||
    s.includes("<voice_barge_in_context>") ||
    s.includes("</voice_barge_in_context>") ||
    s.includes("<voice_instructions>") ||
    s.includes("</voice_instructions>") ||
    ((s.includes("talker:") || s.includes("voice:")) && (s.includes("user:") || s.includes("[202")))
  );
}

function cleanWebVoiceTranscriptText(raw) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return "";
  let text = trimmed;
  const ctxMatch = trimmed.match(/<(?:talker_agent_context|voice_call_context|voice_barge_in_context)>([\s\S]*?)(?:<\/(?:talker_agent_context|voice_call_context|voice_barge_in_context)>|$)/i);
  if (ctxMatch && ctxMatch[1] && ctxMatch[1].trim()) {
    text = ctxMatch[1].trim();
  } else {
    text = text
      .replace(/<(?:voice_instructions|instructions)>[\s\S]*?(?:<\/(?:voice_instructions|instructions)>|(?=<(?:talker_agent_context|voice_call_context|voice_barge_in_context)>)|$)/gi, "")
      .replace(/<\/?(?:voice_instructions|instructions|talker_agent_context|voice_call_context|voice_barge_in_context)>/gi, "");
  }
  const out = [];
  const userLbl = typeof t === "function" ? t("用户") : "用户";
  const agentLbl = typeof t === "function" ? t("智能体") : "智能体";
  for (const rawLine of text.split(/\r?\n/)) {
    let line = rawLine.trim().replace(/^\[\d{4}[-/]\d{2}[-/]\d{2}[ T][^\]]+\]\s*|^\[\d{2}:\d{2}(?::\d{2})?\]\s*/, "").trim();
    if (!line) continue;
    const roleMatch = line.match(/^(user|human|me|用户|我|talker|voice|agent|assistant|ai|智能体|助手|语音)\s*[:：]\s*(.*)$/i);
    if (roleMatch) {
      const roleKey = roleMatch[1].toLowerCase();
      let content = (roleMatch[2] || "").trim().replace(/^"+|"+$/g, "").trim();
      if (!content) continue;
      const prefix = ["user", "human", "me", "用户", "我"].includes(roleKey) ? `${userLbl}: ` : `${agentLbl}: `;
      const formatted = `${prefix}${content}`;
      if (out[out.length - 1] !== formatted) out.push(formatted);
    } else if (out.length > 0) {
      out[out.length - 1] += "\n" + line.replace(/^"+|"+$/g, "").trim();
    }
  }
  return out.join("\n\n");
}

function mergeVoiceItemsIntoWebRenderItems(items, voiceItems) {
  if (!Array.isArray(voiceItems) || voiceItems.length === 0) return items;
  const out = Array.isArray(items) ? items.slice() : [];
  const parseTs = (ts) => {
    if (!ts) return NaN;
    const ms = Date.parse(ts);
    return Number.isFinite(ms) ? ms : NaN;
  };
  const dropIdx = new Set();
  const replaceAt = new Map();
  const unmatched = [];

  for (const vi of voiceItems) {
    const startMs = parseTs(vi.voiceChat?.startedAt || vi.timestamp);
    const stopMs = parseTs(vi.voiceChat?.stoppedAt);
    if (!Number.isFinite(startMs)) {
      unmatched.push(vi);
      continue;
    }
    const winStart = startMs - 15000;
    const winEnd = Number.isFinite(stopMs) ? stopMs + 30000 : Infinity;
    let firstMatch = -1;
    for (let i = 0; i < out.length; i++) {
      if (dropIdx.has(i) || replaceAt.has(i)) continue;
      const it = out[i];
      if (!it || it.type !== "user" || !(it.isVoicePrompt || isWebVoicePromptText(it.text))) continue;
      const tMs = parseTs(it.timestamp);
      if (!Number.isFinite(tMs) || tMs < winStart || tMs > winEnd) continue;
      if (firstMatch < 0) firstMatch = i;
      else dropIdx.add(i);
    }
    if (firstMatch >= 0) {
      replaceAt.set(firstMatch, vi);
    } else {
      unmatched.push(vi);
    }
  }

  const merged = [];
  for (let i = 0; i < out.length; i++) {
    if (dropIdx.has(i)) continue;
    merged.push(replaceAt.has(i) ? replaceAt.get(i) : out[i]);
  }
  for (const vi of unmatched) {
    const startMs = parseTs(vi.voiceChat?.startedAt || vi.timestamp);
    if (!Number.isFinite(startMs) || merged.length === 0) {
      merged.push(vi);
      continue;
    }
    let pos = merged.length;
    for (let i = 0; i < merged.length; i++) {
      const tMs = parseTs(merged[i]?.timestamp || merged[i]?.startedAt);
      if (Number.isFinite(tMs) && tMs > startMs) {
        pos = i;
        break;
      }
    }
    merged.splice(pos, 0, vi);
  }
  merged._activeFocus = items?._activeFocus || "";
  merged._activeFocusStartedAt = items?._activeFocusStartedAt || "";
  return merged;
}

function formatWebVoiceDuration(sec) {
  if (!sec || sec <= 0) return "";
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  const raw = m > 0 ? `${m}分${String(s).padStart(2, "0")}秒` : `${s}秒`;
  return typeof t === "function" ? t(raw) : raw;
}

function formatWebVoiceClock(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

function buildVoicePlanABubbleHtml(item, fallbackBodyText) {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const vc = item.voiceChat || null;
  const isLive = Boolean(item.isLiveVoice);
  const lines = Array.isArray(vc?.lines) ? vc.lines.filter(l => l && String(l.text || "").trim()) : [];
  const summaryLead = String(vc?.summary || "").trim();
  const summaryPoints = Array.isArray(vc?.summaryPoints) ? vc.summaryPoints.map(p => String(p || "").trim()).filter(Boolean) : [];
  const isSummaryPending = Boolean(vc?.summaryPending && !summaryLead && summaryPoints.length === 0);
  const cleanedFallback = lines.length === 0 ? cleanWebVoiceTranscriptText(fallbackBodyText) : "";

  const durText = formatWebVoiceDuration(vc?.durationSec || 0);
  const startClock = formatWebVoiceClock(vc?.startedAt || item.timestamp);
  const baseTitle = tr(isLive ? "语音通话中" : (vc ? "语音通话" : "语音交互"));
  const headerParts = [baseTitle];
  if (startClock) headerParts.push(startClock);
  if (durText) headerParts.push(durText);
  const headerText = headerParts.join(" · ");

  const displaySummaryLead = summaryLead
    ? (window.AIAssist?.getCachedVoiceSummary?.(summaryLead) || summaryLead)
    : "";

  let previewLine = displaySummaryLead;
  const previewUsesSummary = Boolean(summaryLead);
  if (!previewLine) {
    if (isLive) {
      const lastSpoken = [...lines].reverse().find(l => l.role === "user" || l.role === "ai");
      if (lastSpoken) previewLine = `${lastSpoken.role === "user" ? tr("我") : "AI"}: ${lastSpoken.text}`;
    } else if (isSummaryPending) {
      const firstUser = lines.find(l => l.role === "user");
      previewLine = firstUser ? firstUser.text : tr("正在生成通话摘要…");
    } else {
      const firstSpoken = lines.find(l => l.role === "user") || lines.find(l => l.role === "ai");
      if (firstSpoken) previewLine = firstSpoken.text;
    }
  }

  // Export clean transcript for copy/markdown action bar
  if (lines.length > 0) {
    const rawCopy = lines.map(l => l.role === "work" ? `[${l.text}]` : `${l.role === "user" ? `${tr("用户")}: ` : `${tr("智能体")}: `}${l.text}`).join("\n\n");
    setMessageRawMarkdown(item.id, displaySummaryLead ? `${displaySummaryLead}\n\n${rawCopy}` : rawCopy);
  } else if (cleanedFallback) {
    setMessageRawMarkdown(item.id, cleanedFallback);
  }

  const voiceIconSvg = '<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" style="flex-shrink:0"><rect x="3" y="9" width="2.6" height="6" rx="1.3"/><rect x="7.8" y="5" width="2.6" height="14" rx="1.3"/><rect x="12.6" y="7.5" width="2.6" height="9" rx="1.3"/><path d="M19 4l.8 2.2L22 7l-2.2.8L19 10l-.8-2.2L16 7l2.2-.8L19 4z"/></svg>';
  const chevronSvg = '<svg class="voice-call-bubble-chevron" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"></polyline></svg>';

  let summaryBoxHtml = "";
  if (summaryLead || summaryPoints.length > 0 || isSummaryPending) {
    const ptsHtml = summaryPoints.length > 0
      ? `<ul class="voice-call-summary-points">${summaryPoints.map(p => {
          const disp = window.AIAssist?.getCachedVoiceSummary?.(p) || p;
          return `<li data-raw-summary="${escapeHtml(p)}">${escapeHtml(disp)}</li>`;
        }).join("")}</ul>`
      : "";
    const leadHtml = summaryLead
      ? `<div class="voice-call-summary-lead" data-raw-summary="${escapeHtml(summaryLead)}">${escapeHtml(displaySummaryLead)}</div>`
      : (isSummaryPending ? `<div class="voice-call-summary-lead" style="opacity:0.82;">${escapeHtml(tr("正在生成通话摘要…"))}</div>` : "");
    summaryBoxHtml = `<div class="voice-call-summary-box"><div class="voice-call-summary-label">${escapeHtml(tr("通话摘要"))}</div>${leadHtml}${ptsHtml}</div>`;
  }

  let bodyLinesHtml = "";
  if (lines.length > 0) {
    bodyLinesHtml = `<div class="voice-call-lines">${lines.map(ln => {
      if (ln.role === "work") {
        return `<div class="voice-call-work-divider">${escapeHtml(ln.text)}</div>`;
      }
      const isUser = ln.role === "user";
      const clk = formatWebVoiceClock(ln.time);
      return `<div class="voice-call-line"><div class="voice-call-line-head"><span class="voice-call-role-pill ${isUser ? "user" : "ai"}">${escapeHtml(isUser ? tr("我") : "AI")}</span>${clk ? `<span class="voice-call-line-time">${escapeHtml(clk)}</span>` : ""}</div><div class="voice-call-line-text">${escapeHtml(ln.text)}</div></div>`;
    }).join("")}</div>`;
  } else if (cleanedFallback) {
    bodyLinesHtml = `<div class="voice-call-line-text">${escapeHtml(cleanedFallback)}</div>`;
  }

  const previewRawAttr = previewUsesSummary ? ` data-raw-summary="${escapeHtml(summaryLead)}"` : "";
  const previewHtml = previewLine ? `<div class="voice-call-bubble-preview" data-i18n-skip="1"${previewRawAttr}>${escapeHtml(previewLine)}</div>` : "";
  const canExpand = Boolean(summaryBoxHtml || bodyLinesHtml);
  const bodyHtml = canExpand ? `<div class="voice-call-bubble-body" data-i18n-skip="1">${summaryBoxHtml}${bodyLinesHtml}</div>` : "";

  return `<div class="bubble voice-call-bubble" data-action="toggle-voice-call" role="button" tabindex="0" aria-expanded="false"><div class="voice-call-bubble-header" data-i18n-skip="1">${voiceIconSvg}<span class="voice-call-bubble-title">${escapeHtml(headerText)}</span>${canExpand ? chevronSvg : ""}</div>${previewHtml}${bodyHtml}</div>`;
}


