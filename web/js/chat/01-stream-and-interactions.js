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
const MAX_SCHEDULED_TASK_CASCADE_CACHE = 256;
function markScheduledTaskCascade(cascadeId) {
  if (!cascadeId) return;
  if (scheduledTaskCascadeMap.has(cascadeId)) scheduledTaskCascadeMap.delete(cascadeId);
  while (scheduledTaskCascadeMap.size >= MAX_SCHEDULED_TASK_CASCADE_CACHE) {
    const oldest = scheduledTaskCascadeMap.keys().next().value;
    if (oldest === undefined) break;
    scheduledTaskCascadeMap.delete(oldest);
  }
  scheduledTaskCascadeMap.set(cascadeId, true);
}
/**
 * 内存级会话阅读位置书签（仅在当前页面生命周期有效；刷新页面或清理缓存后清空）。
 * 仅在用户主动离开底部停留时存储；处于底部、回底或发送消息后直接移除（无书签即默认落底）。
 * @type {Map<string, {anchorMessageId: string, offsetFromTop: number}>}
 */
const chatScrollBookmarks = new Map();
const MAX_CHAT_SCROLL_BOOKMARKS = 256;
function setChatScrollBookmark(cascadeId, entry) {
  if (!cascadeId || !entry) return;
  if (chatScrollBookmarks.has(cascadeId)) chatScrollBookmarks.delete(cascadeId);
  while (chatScrollBookmarks.size >= MAX_CHAT_SCROLL_BOOKMARKS) {
    const oldest = chatScrollBookmarks.keys().next().value;
    if (oldest === undefined) break;
    chatScrollBookmarks.delete(oldest);
  }
  chatScrollBookmarks.set(cascadeId, entry);
}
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
    setChatScrollBookmark(cascadeId, {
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
    isCacheKnownStale: false,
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

function resolveSingleQuestionSpec(interaction) {
  const q0 = (interaction?.questions && interaction.questions.length === 1) ? interaction.questions[0] : null;
  const topOptions = Array.isArray(interaction?.options) ? interaction.options : [];
  const options = topOptions.length > 0 ? topOptions : (Array.isArray(q0?.options) ? q0.options : []);
  const hasWriteIn = Boolean(interaction?.hasWriteIn || q0?.hasWriteIn);
  const writeInLabel = interaction?.writeInLabel || q0?.writeInLabel || "";
  const writeInPlaceholder = interaction?.writeInPlaceholder || q0?.writeInPlaceholder || "";
  const defaultOptionId = interaction?.defaultOptionId || q0?.defaultOptionId || "";
  const title = interaction?.title || interaction?.description || q0?.question || "";
  return { q0, options, hasWriteIn, writeInLabel, writeInPlaceholder, defaultOptionId, title };
}

function updatePendingInteraction(interaction, isRunning) {
  const container = document.getElementById("interaction-card-container");
  if (!container) return;

  const hasOptionsOrQuestions = (interaction?.options && interaction.options.length > 0) ||
    interaction?.hasWriteIn ||
    (interaction?.questions && interaction.questions.length > 0);
  if (!interaction || !hasOptionsOrQuestions) {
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

  const singleSpec = resolveSingleQuestionSpec(interaction);
  if (isIdentityChanged) {
    selectedInteractionOptionId = singleSpec.defaultOptionId || singleSpec.options[0]?.id || (singleSpec.hasWriteIn ? "__write_in__" : "");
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
    selectedInteractionOptionId = singleSpec.defaultOptionId || singleSpec.options[0]?.id || (singleSpec.hasWriteIn ? "__write_in__" : "");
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
    case "send_command_input":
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

  const singleSpec = resolveSingleQuestionSpec(interaction);
  const singleTitle = singleSpec.title || tr("需要确认或授权");
  const isLongSingleQuestion = !hasMultiQuestions && (singleTitle.includes("\n") || singleTitle.length > 48);
  const headerTitleText = hasMultiQuestions
    ? tr(`需要确认规格 (${interaction.questions.length} 个问题)`)
    : (isLongSingleQuestion ? tr(resolveCompactInteractionCategory(interaction)) : singleTitle);

  let contentHtml = '';
  if (hasMultiQuestions) {
    contentHtml = `
      <div class="interaction-multi-questions-list" style="display: flex; flex-direction: column; gap: 12px;">
        ${interaction.questions.map((q, qIdx) => {
          const isQMulti = Boolean(q.isMultiSelect);
          const hasWriteIn = q.hasWriteIn && !(q.options || []).some(o => o.id === '__write_in__' || o.isDeny);
          const writeInLabel = tr(resolveWriteInLabel(q.writeInLabel));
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
                        <input type="text" class="interaction-multi-write-in-input" data-q-idx="${qIdx}" placeholder="${escapeHtml(tr(resolveWriteInPlaceholder(q.writeInPlaceholder, false)))}" value="${escapeHtml(multiQuestionWriteIns[qIdx] || '')}" style="flex: 1; font-size: 12.5px; border: none; background: transparent; color: var(--text-primary); outline: none; padding: 0;" />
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
    const singleOptions = singleSpec.options;
    const hasWriteIn = singleSpec.hasWriteIn && !singleOptions.some(o => o.id === '__write_in__' || o.isDeny);
    const writeInLabel = tr(resolveWriteInLabel(singleSpec.writeInLabel));
    const displayOptions = hasWriteIn
      ? [...singleOptions, { id: '__write_in__', text: writeInLabel }]
      : singleOptions;
    const selectedOpt = displayOptions.find(o => o.id === selectedInteractionOptionId) || displayOptions[0];
    const isDenyOrWriteIn = selectedOpt?.isDeny || (isPermission && selectedInteractionOptionId === "5") || selectedInteractionOptionId === "__write_in__" || selectedOpt?.id === "no" || selectedOpt?.id?.toLowerCase().includes("deny");
    const isNumeric = singleOptions.length > 0 && singleOptions.every(o => !isNaN(parseInt(o.id, 10)));

    contentHtml = `
      <div class="interaction-options-list" style="display: flex; flex-direction: column; gap: 6px;">
        ${displayOptions.map((opt, idx) => {
          const isWriteIn = isInteractionOptionWriteIn(opt, singleSpec.hasWriteIn, isPermission);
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
                <input type="text" id="interaction-write-in-input" class="interaction-write-in-input" placeholder="${escapeHtml(tr(resolveWriteInPlaceholder(singleSpec.writeInPlaceholder, isDenyOrWriteIn)))}" value="${escapeHtml(singleWriteInText)}" style="flex: 1; font-size: 13px; border: none; background: transparent; color: var(--text-primary); outline: none; padding: 0;" />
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

  const rawToolArgs = typeof interaction.toolArguments === "string" ? interaction.toolArguments.trim() : "";
  const showToolArgsDisclosure = Boolean(rawToolArgs && (isMcp || isElicitation));
  const hideRedundantMcpTarget = isMcp && showToolArgsDisclosure;
  const displayTarget = hideRedundantMcpTarget
    ? ""
    : ((preview && preview.displayPath && interaction.type !== "run_command")
      ? preview.displayPath
      : (interaction.target || ""));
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
  const toolArgsHtml = showToolArgsDisclosure ? `
    <details class="interaction-tool-args">
      <summary>${escapeHtml(tr("查看工具参数"))}</summary>
      <pre><code>${escapeHtml(rawToolArgs)}</code></pre>
    </details>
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
          <span>${escapeHtml(isInteractionCardExpanded ? tr('收起') : tr('展开'))}</span>
          <span>${isInteractionCardExpanded ? '▾' : '▴'}</span>
        </button>
      </div>

      <div class="interaction-card-body" style="flex: 1 1 auto; min-height: 0; overflow-y: auto; -webkit-overflow-scrolling: touch; overscroll-behavior-y: contain; display: flex; flex-direction: column; gap: 10px; padding: 6px 2px 4px 0;">
        ${isLongSingleQuestion ? `
          <div class="interaction-long-question" style="font-size: 13.5px; font-weight: 500; line-height: 1.5; color: var(--text-primary); white-space: pre-wrap; word-break: break-word;">${escapeHtml(singleTitle)}</div>
        ` : ''}

        ${riskBannerHtml}

        ${targetBoxHtml}

        ${toolArgsHtml}

        ${diffHtml}

        ${contentHtml}
      </div>

      <div class="interaction-card-actions" style="display: flex; align-items: center; gap: 8px; margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--border-color, rgba(255,255,255,0.08)); flex-shrink: 0;">
        ${window.WorkbenchPrefs?.isFloatingComposerEnabled?.() ? `<button type="button" id="btn-interaction-ignore" class="btn-interaction-skip" ${isSubmittingInteraction ? 'disabled' : ''} style="padding: 8px 12px; border-radius: 8px; border: 1px solid var(--border-color); background: transparent; color: var(--text-secondary); cursor: pointer; font-size: 12.5px;">${escapeHtml(tr("忽略"))}</button>` : ''}
        <button type="button" id="btn-interaction-skip" class="btn-interaction-skip" ${isSubmittingInteraction ? 'disabled' : ''} style="flex: 1; text-align: center; padding: 8px 14px; border-radius: 8px; border: 1px solid var(--border-color); background: transparent; color: var(--text-secondary); cursor: pointer;">${escapeHtml(tr("跳过"))}</button>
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

  const targetCascadeId = activeCascadeId;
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
        const singleOptions = resolveSingleQuestionSpec(interaction).options;
        const orderedIds = singleOptions.map(o => o.id).filter(id => singleMultiSelections.includes(id));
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

    const selectedOpt = resolveSingleQuestionSpec(interaction).options.find(o => o.id === selectedOptionId);
    const isPermissionInteraction = interaction.type === "permission" || interaction.type === "file_permission";
    const isDeny = Boolean(selectedOpt?.isDeny) || (isPermissionInteraction && (selectedOptionId === "5" || selectedOptionId === "__write_in__"));

    const payload = {
      cascadeId: targetCascadeId,
      ...(interaction.sourceCascadeId ? { sourceCascadeId: interaction.sourceCascadeId } : {}),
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

    if (currentTrajectories[targetCascadeId]) {
      currentTrajectories[targetCascadeId].needsInput = false;
    }

    // Success: only mutate active view state if user is still on the same conversation.
    if (activeCascadeId === targetCascadeId) {
      singleMultiSelections = [];
      singleWriteInActive = false;
      multiQuestionSelections = {};
      multiQuestionMultiSelections = {};
      multiQuestionWriteInActives = {};
      multiQuestionWriteIns = {};
      singleWriteInText = "";
      if (currentPendingInteraction === interaction) {
        updatePendingInteraction(null, false);
      }
      loadChat(targetCascadeId, true);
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
  const targetCascadeId = activeCascadeId;
  const interaction = currentPendingInteraction;
  const selectedOpt = interaction.options?.find(o => o.id === optionId);
  const isDeny = optionId === "deny" || optionId === "deny_with_feedback";
  const payload = {
    cascadeId: targetCascadeId,
    ...(interaction.sourceCascadeId ? { sourceCascadeId: interaction.sourceCascadeId } : {}),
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
    if (currentTrajectories[targetCascadeId]) {
      currentTrajectories[targetCascadeId].needsInput = false;
    }
    if (activeCascadeId === targetCascadeId) {
      if (currentPendingInteraction === interaction) {
        updatePendingInteraction(null, false);
      }
      loadChat(targetCascadeId, true);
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

