// 消息操作条（点一下气泡，在它下方展开）、轻提示、导出 Markdown。
//
// 为什么不用长按菜单：触摸设备上长按文字本来就是系统的「选字」手势，和自定义菜单会冲突；
// 点一下展开一条操作条不占位、也不抢手势。

// ---------------------------------------------------------------------------
// 轻提示
// ---------------------------------------------------------------------------
let toastTimer = 0;

function showToast(message, ms = 1800) {
  let el = document.getElementById("app-toast");
  if (!el) {
    el = document.createElement("div");
    el.id = "app-toast";
    el.className = "app-toast";
    el.setAttribute("role", "status");
    document.body.appendChild(el);
  }
  const text = typeof message === "string" ? message : String(message ?? "");
  el.textContent = typeof t === "function" ? t(text) : text;
  el.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.remove("show"), ms);
}

// ---------------------------------------------------------------------------
// 复制
// ---------------------------------------------------------------------------
async function copyTextToClipboard(text) {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch (_) {}
  // 非安全上下文（局域网 http）没有 navigator.clipboard，退回 execCommand
  const ta = document.createElement("textarea");
  ta.value = text;
  ta.setAttribute("readonly", "");
  ta.style.cssText = "position:fixed;top:0;left:0;opacity:0;";
  document.body.appendChild(ta);
  ta.select();
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch (_) {}
  ta.remove();
  return ok;
}
window.copyTextToClipboard = copyTextToClipboard;
window.showToast = showToast;

// ---------------------------------------------------------------------------
// 导出单条消息 Markdown（本地内存直出，不含历史轮次、思维链或工具流水）
// ---------------------------------------------------------------------------
const GENERIC_EXPORT_TITLES = new Set([
  "新对话", "新会话", "会话", "会话详情",
  "New Chat", "New Conversation", "Conversation", "Conversation Details",
]);

function sanitizeFileName(name) {
  const cleaned = String(name || "")
    .replace(/[\\/:*?"<>|\u0000-\u001f]/g, " ")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, 60);
  return cleaned || "会话";
}

function prepareMessageMarkdown(raw) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return "";
  return `${trimmed}\n`;
}

function preferredMessageMarkdownTitle(sessionTitle, markdown) {
  const trimmedTitle = String(sessionTitle || "").trim();
  if (trimmedTitle && !GENERIC_EXPORT_TITLES.has(trimmedTitle)) {
    return trimmedTitle;
  }
  const lines = String(markdown || "").split(/\r?\n/);
  let inCodeFence = false;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].trim();
    if (line.startsWith("```") || line.startsWith("~~~")) {
      inCodeFence = !inCodeFence;
      continue;
    }
    if (inCodeFence || !line) continue;
    if (/^[-*_=]+$/.test(line)) continue;
    const candidate = line
      .replace(/^[#>*+\-\s]+/, "")
      .replace(/\*\*/g, "")
      .replace(/__/g, "")
      .replace(/`/g, "")
      .trim();
    if (candidate) return candidate;
  }
  return "";
}

function messageRowRawMarkdown(row) {
  if (!row) return "";
  const lookup = typeof window !== "undefined" && typeof window.getMessageRawMarkdown === "function"
    ? window.getMessageRawMarkdown
    : (typeof getMessageRawMarkdown === "function" ? getMessageRawMarkdown : null);
  if (lookup) {
    const raw = lookup(row);
    if (typeof raw === "string") return raw;
  }
  if (row.classList?.contains("user")) {
    return userRowEditableText(row);
  }
  return messageRowText(row);
}

function downloadTextFile(fileName, text, mime = "text/markdown") {
  const blob = new Blob([text], { type: `${mime};charset=utf-8` });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = fileName;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 4000);
}

let exportingMarkdown = false;

async function exportMessageMarkdown(row) {
  if (exportingMarkdown || !row) return;
  const markdown = prepareMessageMarkdown(messageRowRawMarkdown(row));
  if (!markdown) {
    showToast(typeof t === "function" ? t("会话内容为空，没有可导出的内容") : "会话内容为空，没有可导出的内容");
    return;
  }
  exportingMarkdown = true;
  try {
    const cascadeId = typeof activeCascadeId !== "undefined" ? activeCascadeId : "";
    const info = cascadeId && typeof currentTrajectories !== "undefined" ? currentTrajectories?.[cascadeId] : null;
    const listTitle = info && typeof formatConversationTitle === "function"
      ? formatConversationTitle(info.annotations, info.summary, "")
      : "";
    const navTitle = (document.getElementById("chat-title-text")?.textContent || "").trim();
    const defaultTitle = typeof t === "function" ? t("会话") : "会话";
    const title = preferredMessageMarkdownTitle(listTitle || navTitle, markdown) || defaultTitle;
    const fileName = `${sanitizeFileName(title)}.md`;
    const file = typeof File === "function" ? new File([markdown], fileName, { type: "text/markdown" }) : null;
    // 手机上优先走系统分享面板（同步到达 navigator.share，保留 iOS Safari 用户手势激活态）；不支持文件分享的浏览器直接下载
    if (file && navigator.canShare && navigator.canShare({ files: [file] })) {
      try {
        await navigator.share({ files: [file], title });
        showToast(typeof t === "function" ? t("已导出") : "已导出");
        return;
      } catch (err) {
        if (err && err.name === "AbortError") {
          showToast(typeof t === "function" ? t("已取消") : "已取消");
          return;
        }
      }
    }
    downloadTextFile(fileName, markdown);
    showToast((typeof t === "function" ? t("已导出为 ") : "已导出为 ") + fileName);
  } catch (err) {
    showToast((typeof t === "function" ? t("导出失败：") : "导出失败：") + (err && err.message ? err.message : (typeof t === "function" ? t("未知错误") : "未知错误")), 3200);
  } finally {
    exportingMarkdown = false;
  }
}

// ---------------------------------------------------------------------------
// 气泡操作条
// ---------------------------------------------------------------------------
let actionsScrollToken = 0;

function closeMessageActions(exceptRow) {
  actionsScrollToken += 1;
  document.querySelectorAll("#messages-stream .message-row.actions-open").forEach((row) => {
    if (row !== exceptRow) row.classList.remove("actions-open");
  });
}

// 展开某条气泡的操作条后，若操作条底部会被底部悬浮输入栏遮住，则随 CSS 展开动画平滑下滚刚好露出全部操作按钮
function ensureMessageActionsVisible(stream, row) {
  if (!stream || !row) return;
  const actions = row.querySelector(".msg-actions");
  if (!actions || typeof actions.getBoundingClientRect !== "function" || typeof stream.getBoundingClientRect !== "function") {
    return;
  }

  const token = ++actionsScrollToken;
  let aborted = false;
  let settled = false;
  const abort = () => { aborted = true; };

  const getSafeBottom = () => {
    const streamRect = stream.getBoundingClientRect();
    let safeBottom = streamRect.bottom;
    const dock = document.getElementById("chat-bottom-stack") || document.querySelector(".ios-input-bar");
    if (dock && typeof dock.getBoundingClientRect === "function") {
      const dockRect = dock.getBoundingClientRect();
      if (dockRect.height > 0 && dockRect.top > streamRect.top) {
        safeBottom = Math.min(safeBottom, dockRect.top);
      }
    }
    return safeBottom - 10;
  };

  const applyScrollIfOccluded = (allowSmooth) => {
    if (aborted || token !== actionsScrollToken || !row.isConnected || !row.classList.contains("actions-open")) {
      return false;
    }
    const actRect = actions.getBoundingClientRect();
    const safeBottom = getSafeBottom();
    const overflow = Math.ceil(actRect.bottom - safeBottom);
    if (overflow > 0) {
      if (typeof markProgrammaticStreamScroll === "function") {
        markProgrammaticStreamScroll(320);
      }
      if (allowSmooth && typeof stream.scrollTo === "function") {
        const reduced = typeof window !== "undefined"
          && typeof window.matchMedia === "function"
          && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
        stream.scrollTo({
          top: stream.scrollTop + overflow,
          behavior: reduced ? "auto" : "smooth",
        });
      } else {
        stream.scrollTop += overflow;
      }
    }
    return true;
  };

  const onTransitionEnd = (ev) => {
    if (ev && ev.target === actions && ev.propertyName === "max-height") {
      finish();
    }
  };

  const cleanupListeners = () => {
    stream.removeEventListener?.("wheel", abort);
    stream.removeEventListener?.("touchstart", abort);
    actions.removeEventListener?.("transitionend", onTransitionEnd);
  };

  const finish = () => {
    if (settled) return;
    settled = true;
    cleanupListeners();
    applyScrollIfOccluded(true);
  };

  stream.addEventListener?.("wheel", abort, { passive: true, once: true });
  stream.addEventListener?.("touchstart", abort, { passive: true, once: true });
  actions.addEventListener?.("transitionend", onTransitionEnd);

  const nowMs = () => (typeof performance !== "undefined" && typeof performance.now === "function" ? performance.now() : Date.now());
  const startedAt = nowMs();
  const MAX_TRACK_MS = 260;

  const step = () => {
    if (settled || aborted || token !== actionsScrollToken || !row.isConnected || !row.classList.contains("actions-open")) {
      cleanupListeners();
      return;
    }
    applyScrollIfOccluded(false);
    const elapsed = nowMs() - startedAt;
    const anims = typeof actions.getAnimations === "function" ? actions.getAnimations() : null;
    const hasRunning = Array.isArray(anims) ? anims.some((a) => a && a.playState === "running") : true;
    if (elapsed >= MAX_TRACK_MS || (elapsed > 34 && !hasRunning)) {
      finish();
      return;
    }
    if (typeof requestAnimationFrame === "function") {
      requestAnimationFrame(step);
    } else {
      finish();
    }
  };

  if (typeof requestAnimationFrame === "function") {
    requestAnimationFrame(step);
  } else {
    finish();
  }
}

// 点击这些元素时不展开操作条（它们有自己的行为）
const MESSAGE_ACTION_IGNORE = "a, button, summary, details, input, textarea, select, img, video, code.inline-code, mark.md-highlight, .code-copy-btn, .artifact-preview-card, .thumbnail-card, .msg-time-rail, .table-wrapper[data-scrollable-x='1'], [data-action]";

function messageRowText(row) {
  const scheduledBody = row.querySelector(".scheduled-task-body");
  if (scheduledBody) return (scheduledBody.textContent || "").trim();
  const userText = row.querySelector(".user-message-text");
  if (userText) return (userText.innerText || userText.textContent || "").trim();
  const body = row.querySelector(".agent-message-body") || row.querySelector(".bubble");
  return body ? body.innerText.trim() : "";
}

function userRowEditableText(row) {
  if (!row) return "";
  const scheduledBody = row.querySelector(".scheduled-task-body");
  if (scheduledBody) return (scheduledBody.textContent || "").trim();
  const userText = row.querySelector(".user-message-text");
  if (userText) return (userText.innerText || userText.textContent || "").trim();
  return messageRowText(row);
}

function getMessageRowTranslateId(row) {
  if (!row) return "";
  return row.id || row.getAttribute("data-id") || row.getAttribute("data-msg-id") || row.getAttribute("data-step-index") || "";
}

function renderAgentBodyMarkdown(bodyEl, markdown) {
  if (!bodyEl) return;
  if (typeof getCachedMarkdown === "function") {
    bodyEl.innerHTML = getCachedMarkdown(markdown, { streaming: false });
  } else if (typeof renderMarkdown === "function") {
    bodyEl.innerHTML = renderMarkdown(markdown);
  } else {
    bodyEl.textContent = markdown;
  }
  if (typeof window.ensureKatexLoaded === "function" &&
      !(window.katex && typeof window.katex.renderToString === "function") &&
      bodyEl.querySelector(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
    window.ensureKatexLoaded();
  }
  if (typeof renderAllMermaidDiagrams === "function") {
    renderAllMermaidDiagrams(bodyEl);
  }
  if (typeof hydrateAllAgentEmbeds === "function") {
    hydrateAllAgentEmbeds(bodyEl);
  }
  window.MgyTableScroll?.sync?.(bodyEl);
}

function syncGuestShareActionButton(row) {
  if (!row || !row.classList?.contains("user")) return;
  const btn = row.querySelector?.('.msg-action-btn[data-msg-action="guest-share"]');
  if (!btn || !btn.classList) return;
  const cid = typeof activeCascadeId === "string" ? activeCascadeId : "";
  const hide = Boolean(cid && window.GuestShareHost?.hasActiveShare?.(cid));
  btn.classList.toggle("hidden", hide);
}

function syncTranslateReplyActionButton(row) {
  if (!row || row.classList.contains("user")) return;
  const btn = row.querySelector('.msg-action-btn[data-msg-action="translate-reply"]');
  if (!btn) return;
  const bodyEl = row.querySelector(".agent-message-body");
  const isStreaming = Boolean(bodyEl && bodyEl.querySelector(".agent-md-tail"));
  const rawMd = messageRowRawMarkdown(row);
  const avail = Boolean(window.AIAssist?.isManualTranslateAvailable?.());
  const msgId = getMessageRowTranslateId(row);
  const cachedTr = avail && rawMd ? window.AIAssist?.getCachedManualAgentReply?.(msgId, rawMd) : null;
  const st = row.dataset.mgyManualTrState || "";
  const busy = row.dataset.mgyManualTrBusy === "1";
  const canShow = !isStreaming && avail && Boolean(rawMd) && (
    busy || Boolean(cachedTr) || st === "translated" || st === "original" || Boolean(window.AIAssist?.needsStepDetailTranslation?.(rawMd))
  );
  btn.classList.toggle("hidden", !canShow);
  btn.disabled = busy;
  if (!canShow) return;
  const tr = typeof t === "function" ? t : (s) => s;
  const labelEl = btn.querySelector("span");
  if (labelEl) {
    if (busy) labelEl.textContent = tr("正在翻译…");
    else if (st === "translated") labelEl.textContent = tr("查看原文");
    else if (cachedTr || st === "original") labelEl.textContent = tr("查看译文");
    else labelEl.textContent = tr("翻译此条");
  }
}

async function handleTranslateReplyAction(row) {
  if (!row || row.classList.contains("user")) return;
  const bodyEl = row.querySelector(".agent-message-body");
  const rawMd = messageRowRawMarkdown(row);
  if (!bodyEl || !rawMd || !window.AIAssist?.isManualTranslateAvailable?.()) return;
  if (row.dataset.mgyManualTrBusy === "1") return;
  const msgId = getMessageRowTranslateId(row);
  const cachedTr = window.AIAssist.getCachedManualAgentReply?.(msgId, rawMd);
  if (row.dataset.mgyManualTrState === "translated") {
    renderAgentBodyMarkdown(bodyEl, rawMd);
    row.dataset.mgyManualTrState = "original";
    syncTranslateReplyActionButton(row);
    return;
  }
  if (cachedTr) {
    renderAgentBodyMarkdown(bodyEl, cachedTr);
    row.dataset.mgyManualTrState = "translated";
    syncTranslateReplyActionButton(row);
    return;
  }
  row.dataset.mgyManualTrBusy = "1";
  syncTranslateReplyActionButton(row);
  showToast("正在翻译…");
  try {
    const cid = typeof activeCascadeId !== "undefined" ? activeCascadeId : "";
    const tr = await window.AIAssist.translateAgentReplyManually?.(rawMd, msgId, cid);
    if (!row.isConnected) return;
    if (tr) {
      const liveBody = row.querySelector(".agent-message-body");
      renderAgentBodyMarkdown(liveBody, tr);
      row.dataset.mgyManualTrState = "translated";
    } else {
      showToast("翻译失败，请稍后重试");
    }
  } finally {
    delete row.dataset.mgyManualTrBusy;
    if (row.isConnected) {
      syncTranslateReplyActionButton(row);
    }
  }
}

function initMessageActions() {
  const stream = document.getElementById("messages-stream");
  if (!stream) return;

  stream.addEventListener("click", async (e) => {
    const timeRail = e.target.closest(".msg-time-rail[data-full-time]");
    if (timeRail) {
      e.stopPropagation();
      const fullTime = (timeRail.getAttribute("data-full-time") || "").trim();
      if (fullTime) {
        if (typeof triggerHaptic === "function") triggerHaptic("light");
        const ok = await copyTextToClipboard(fullTime);
        showToast(ok ? (typeof t === "function" ? t("已复制时间") : "已复制时间") : (typeof t === "function" ? t("复制失败，请长按文字手动选择") : "复制失败，请长按文字手动选择"));
      }
      return;
    }

    const actionBtn = e.target.closest(".msg-action-btn");
    if (actionBtn) {
      const row = actionBtn.closest(".message-row");
      const action = actionBtn.getAttribute("data-msg-action");
      if (typeof triggerHaptic === "function") triggerHaptic("light");
      if (action === "copy" && row) {
        const ok = await copyTextToClipboard(messageRowText(row));
        showToast(ok ? (typeof t === "function" ? t("已复制") : "已复制") : (typeof t === "function" ? t("复制失败，请长按文字手动选择") : "复制失败，请长按文字手动选择"));
      } else if (action === "translate-reply" && row) {
        handleTranslateReplyAction(row);
      } else if (action === "export" && row) {
        exportMessageMarkdown(row);
      } else if (action === "share-card" && row) {
        const targetCascadeId = typeof activeCascadeId === "string" ? activeCascadeId : "";
        let prevUserText = "";
        let prev = row.previousElementSibling;
        while (prev) {
          if (prev.classList?.contains("user") || prev.querySelector?.(".bubble.user")) {
            prevUserText = messageRowText(prev);
            break;
          }
          prev = prev.previousElementSibling;
        }
        const agentText = messageRowText(row);
        const modelPill = document.getElementById("btn-model-switch")?.textContent?.trim() || "";
        const convTitle = document.getElementById("chat-title-text")?.textContent?.trim() || "";
        if (!window.MgyShareCard && typeof window.ensureLazyFeature === "function") {
          await window.ensureLazyFeature("share_card");
          if (!row.isConnected || (typeof activeCascadeId === "string" && activeCascadeId !== targetCascadeId)) {
            return;
          }
        }
        window.MgyShareCard?.openMessageShareCard?.({
          userText: prevUserText,
          agentText,
          modelName: modelPill || "Antigravity Agent",
          title: convTitle && convTitle !== "会话详情" && convTitle !== "Conversation Details" ? convTitle : "",
        });
      } else if (action === "guest-share" && row) {
        if (typeof activeCascadeId === "string" && window.GuestShareHost?.hasActiveShare?.(activeCascadeId)) {
          row.classList.remove("actions-open");
          return;
        }
        const stepIdx = parseInt(row.getAttribute("data-step-index") || "0", 10) || 0;
        const outlineTurn = window.MgyTurnOutline?.getTurnNumberForStep?.(activeCascadeId, stepIdx) || 0;
        const userRows = Array.from(stream.querySelectorAll(".message-row.user"));
        const turnNum = outlineTurn > 0 ? outlineTurn : Math.max(1, userRows.indexOf(row) + 1);
        closeMessageActions();
        window.GuestShareHost?.openCreateModal?.(activeCascadeId, stepIdx, turnNum);
      } else if (action === "fork" && row) {
        const stepIdx = row.getAttribute("data-step-index");
        window.Phase3?.forkAtStep?.(stepIdx);
      } else if (action === "revert" && row) {
        const targetCascadeId = typeof activeCascadeId === "string" ? activeCascadeId : "";
        const stepIdx = row.getAttribute("data-step-index");
        const msgKind = row.querySelector(".msg-actions")?.getAttribute("data-msg-kind")
          || (row.classList.contains("user") ? "user" : "agent");
        const hasMediaOrFiles = Boolean(row.querySelector(".bubble-image, .user-attachment-cards, .user-attachment-card, .attachment-chip"));
        const previewText = msgKind === "user" ? userRowEditableText(row) : messageRowText(row);
        if (!window.MgyRevertSheet && typeof window.ensureLazyFeature === "function") {
          await window.ensureLazyFeature("revert_sheet");
          if (!row.isConnected || (typeof activeCascadeId === "string" && activeCascadeId !== targetCascadeId)) {
            return;
          }
        }
        window.MgyRevertSheet?.open?.(targetCascadeId, stepIdx, previewText, {
          kind: msgKind,
          hasMediaOrFiles,
        });
      } else if (action === "narrate" && row) {
        window.Phase3?.narrateText?.(messageRowText(row));
      } else if (action === "btw" && row) {
        const rawStep = row.getAttribute("data-step-index");
        const stepIndex = rawStep !== null && rawStep !== "" && !Number.isNaN(Number(rawStep)) ? Number(rawStep) : null;
        window.V233?.openBtwModal?.({
          parentCascadeId: activeCascadeId,
          stepIndex,
          preview: messageRowText(row),
        });
      }
      row?.classList.remove("actions-open");
      return;
    }

    const toggleLongPromptBubble = (longBubble) => {
      const longPromptToggle = longBubble.querySelector('[data-action="toggle-long-prompt"]');
      const expanded = longBubble.classList.toggle("expanded");
      longBubble.setAttribute("aria-expanded", expanded ? "true" : "false");
      const trFn = typeof t === "function" ? t : (s) => s;
      if (longPromptToggle) {
        longPromptToggle.setAttribute("aria-expanded", expanded ? "true" : "false");
        longPromptToggle.setAttribute("aria-label", expanded ? trFn("折叠提示词") : trFn("展开提示词"));
        const labelEl = longPromptToggle.querySelector(".long-prompt-toggle-label");
        if (labelEl) {
          labelEl.textContent = expanded ? trFn("收起") : trFn("展开全文");
        }
      }
      if (typeof triggerHaptic === "function") triggerHaptic("light");
      const row = longBubble.closest(".message-row");
      if (row && row.querySelector(".msg-actions")) {
        closeMessageActions(row);
        if (expanded) syncGuestShareActionButton(row);
        row.classList.toggle("actions-open", expanded);
      }
      if (!expanded && typeof longBubble.getBoundingClientRect === "function" && typeof stream.getBoundingClientRect === "function") {
        const bRect = longBubble.getBoundingClientRect();
        const sRect = stream.getBoundingClientRect();
        if (bRect.top < sRect.top) {
          longBubble.scrollIntoView?.({ block: "nearest" });
        }
      }
    };

    const longPromptToggle = e.target.closest?.('[data-action="toggle-long-prompt"]');
    if (longPromptToggle) {
      e.preventDefault();
      e.stopPropagation();
      const longBubble = longPromptToggle.closest(".long-prompt-bubble");
      if (longBubble) {
        toggleLongPromptBubble(longBubble);
      }
      return;
    }

    const bubble = e.target.closest(".bubble");
    if (!bubble) {
      closeMessageActions();
      return;
    }
    if (bubble.classList.contains("long-prompt-bubble")) {
      if (e.target.closest("a, button, img, video, code.inline-code, mark.md-highlight, .thumbnail-card, .slash-skill-link, .user-quote-card")) return;
      const sel = window.getSelection && window.getSelection();
      if (sel && !sel.isCollapsed && sel.toString().length > 0) return;
      toggleLongPromptBubble(bubble);
      return;
    }
    if (bubble.classList.contains("scheduled-task-bubble") || bubble.classList.contains("voice-call-bubble")) {
      if (e.target.closest("a, button, img, video, code.inline-code, mark.md-highlight, .thumbnail-card, .slash-skill-link")) return;
      const sel = window.getSelection && window.getSelection();
      if (sel && !sel.isCollapsed && sel.toString().length > 0) return;
      const expanded = bubble.classList.toggle("expanded");
      bubble.setAttribute("aria-expanded", expanded ? "true" : "false");
      if (expanded && bubble.classList.contains("voice-call-bubble")) {
        window.AIAssist?.hydrateVoiceCallBubble?.(bubble);
      }
      if (typeof triggerHaptic === "function") triggerHaptic("light");
      const row = bubble.closest(".message-row");
      if (row && row.querySelector(".msg-actions")) {
        closeMessageActions(row);
        if (expanded) syncGuestShareActionButton(row);
        row.classList.toggle("actions-open", expanded);
        if (expanded) ensureMessageActionsVisible(stream, row);
      }
      return;
    }
    if (e.target.closest(MESSAGE_ACTION_IGNORE)) return;
    const tableWrap = e.target.closest?.(".table-wrapper");
    if (tableWrap && (tableWrap.dataset?.mgyJustPanned === "1" || window.MgyTableScroll?.isRecentlyPanned?.(tableWrap))) return;
    // 正在选字时不展开，避免打断选择
    const sel = window.getSelection && window.getSelection();
    if (sel && !sel.isCollapsed && sel.toString().length > 0) return;

    const row = bubble.closest(".message-row");
    if (!row || !row.querySelector(".msg-actions")) return;
    const willOpen = !row.classList.contains("actions-open");
    closeMessageActions(row);
    if (willOpen) {
      syncTranslateReplyActionButton(row);
      syncGuestShareActionButton(row);
    }
    row.classList.toggle("actions-open", willOpen);
    if (willOpen) ensureMessageActionsVisible(stream, row);
  });

  stream.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    const longPromptToggle = e.target.closest?.('[data-action="toggle-long-prompt"]');
    if (longPromptToggle) {
      e.preventDefault();
      longPromptToggle.click();
      return;
    }
    const bubble = e.target.closest?.(".scheduled-task-bubble, .voice-call-bubble");
    if (!bubble) return;
    e.preventDefault();
    const expanded = bubble.classList.toggle("expanded");
    bubble.setAttribute("aria-expanded", expanded ? "true" : "false");
    if (expanded && bubble.classList.contains("voice-call-bubble")) {
      window.AIAssist?.hydrateVoiceCallBubble?.(bubble);
    }
    const row = bubble.closest(".message-row");
    if (row && row.querySelector(".msg-actions")) {
      closeMessageActions(row);
      if (expanded) syncGuestShareActionButton(row);
      row.classList.toggle("actions-open", expanded);
      if (expanded) ensureMessageActionsVisible(stream, row);
    }
  });
}

// 生成操作条 HTML。kind: "user" | "agent"
function buildMessageActionsHtml(kind) {
  const icon = {
    copy: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>',
    export: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="15" x2="12" y2="3"></line></svg>',
    shareCard: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect><circle cx="8.5" cy="8.5" r="1.5"></circle><polyline points="21 15 16 10 5 21"></polyline></svg>',
    shareLink: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"></path><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"></path></svg>',
    fork: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="18" r="3"></circle><circle cx="6" cy="6" r="3"></circle><circle cx="18" cy="6" r="3"></circle><path d="M18 9v2c0 .6-.4 1-1 1H7c-.6 0-1-.4-1-1V9"></path><path d="M12 12v3"></path></svg>',
    revert: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7v6h6"></path><path d="M21 17a9 9 0 0 0-9-9 9 9 0 0 0-6 2.3L3 13"></path></svg>',
    narrate: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"></polygon><path d="M15.54 8.46a5 5 0 0 1 0 7.07"></path></svg>',
    translate: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 8 6 6"></path><path d="m4 14 6-6 2-3"></path><path d="M2 5h12"></path><path d="M7 2h1"></path><path d="m22 22-5-10-5 10"></path><path d="M14 18h6"></path></svg>',
    btw: typeof window.renderSideQuestionIconHtml === "function"
      ? window.renderSideQuestionIconHtml(14)
      : '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 16a2 2 0 0 1-2 2H7.5L3 21.5V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path><path d="M9.75 8.2a2.3 2.3 0 0 1 4.45.8c0 1.4-2.2 1.7-2.2 2.75"></path><circle cx="12" cy="15" r="1.05" fill="currentColor" stroke="none"></circle></svg>',
  };
  const tr = typeof t === "function" ? t : (s) => s;
  let html = "";
  html += `<button type="button" class="msg-action-btn" data-msg-action="copy">${icon.copy}<span>${tr("复制")}</span></button>`;
  if (kind === "user") {
    const cid = typeof activeCascadeId === "string" ? activeCascadeId : "";
    const hideGuestShare = Boolean(cid && window.GuestShareHost?.hasActiveShare?.(cid));
    html += `<button type="button" class="msg-action-btn${hideGuestShare ? " hidden" : ""}" data-msg-action="guest-share">${icon.shareLink}<span>${tr("从此分享")}</span></button>`;
  }
  html += `<button type="button" class="msg-action-btn" data-msg-action="btw">${icon.btw}<span>${tr("旁路提问")}</span></button>`;
  if (kind === "user") {
    html += `<button type="button" class="msg-action-btn" data-msg-action="revert" data-feature="revert">${icon.revert}<span>${tr("撤回")}</span></button>`;
  }
  if (kind === "agent") {
    html += `<button type="button" class="msg-action-btn hidden" data-msg-action="translate-reply">${icon.translate}<span>${tr("翻译此条")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="fork">${icon.fork}<span>${tr("分叉")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="revert" data-feature="revert">${icon.revert}<span>${tr("撤回")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="narrate">${icon.narrate}<span>${tr("语音播报")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="share-card">${icon.shareCard}<span>${tr("分享长图")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="export">${icon.export}<span>${tr("导出MD")}</span></button>`;
  }
  return `<div class="msg-actions" data-msg-kind="${kind}">${html}</div>`;
}
