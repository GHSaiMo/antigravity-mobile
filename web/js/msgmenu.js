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
// 导出 Markdown（language_server ConvertTrajectoryToMarkdown，经网关透传）
// ---------------------------------------------------------------------------
function sanitizeFileName(name) {
  const cleaned = String(name || "")
    .replace(/[\\/:*?"<>|\u0000-\u001f]/g, " ")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, 60);
  return cleaned || "会话";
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

async function exportConversationMarkdown() {
  if (exportingMarkdown) return;
  const cascadeId = typeof activeCascadeId !== "undefined" ? activeCascadeId : "";
  if (!cascadeId) return;
  exportingMarkdown = true;
  showToast(typeof t === "function" ? t("正在导出…") : "正在导出…", 8000);
  try {
    const data = await rpc("ConvertTrajectoryToMarkdown", { conversationId: cascadeId });
    const markdown = data && typeof data.markdown === "string" ? data.markdown : "";
    if (!markdown.trim()) {
      showToast(typeof t === "function" ? t("会话内容为空，没有可导出的内容") : "会话内容为空，没有可导出的内容");
      return;
    }
    // 直接用链接打开会话时导航栏标题可能还是占位文字，优先用会话列表里的真实标题
    let info = typeof currentTrajectories !== "undefined" ? currentTrajectories?.[cascadeId] : null;
    if (!info) {
      // 直接用链接进入会话时列表还没加载过，补取一次拿标题
      try {
        const all = await rpc("GetAllCascadeTrajectories");
        info = all?.trajectorySummaries?.[cascadeId] || null;
      } catch (_) {}
    }
    const listTitle = info && typeof formatConversationTitle === "function" ? formatConversationTitle(info.annotations, info.summary, "") : "";
    const navTitle = document.getElementById("chat-title-text")?.textContent || "";
    const defaultTitle = typeof t === "function" ? t("会话") : "会话";
    const title = listTitle || (navTitle && navTitle !== "会话详情" && navTitle !== "Conversation Details" ? navTitle : "") || defaultTitle;
    const fileName = `${sanitizeFileName(title)}.md`;
    const file = typeof File === "function" ? new File([markdown], fileName, { type: "text/markdown" }) : null;
    // 手机上优先走系统分享面板；不支持文件分享的浏览器（如桌面 Chrome / Firefox）直接下载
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
const MESSAGE_ACTION_IGNORE = "a, button, summary, details, input, textarea, select, img, video, .code-copy-btn, .artifact-preview-card, .thumbnail-card, .msg-time-rail, [data-action]";

function messageRowText(row) {
  const scheduledBody = row.querySelector(".scheduled-task-body");
  if (scheduledBody) return (scheduledBody.textContent || "").trim();
  const body = row.querySelector(".agent-message-body") || row.querySelector(".bubble");
  return body ? body.innerText.trim() : "";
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
      if (action === "copy-time") {
        const fullTime = (actionBtn.getAttribute("data-full-time") || "").trim();
        if (fullTime) {
          const ok = await copyTextToClipboard(fullTime);
          showToast(ok ? (typeof t === "function" ? t("已复制时间") : "已复制时间") : (typeof t === "function" ? t("复制失败，请长按文字手动选择") : "复制失败，请长按文字手动选择"));
        }
      } else if (action === "copy" && row) {
        const ok = await copyTextToClipboard(messageRowText(row));
        showToast(ok ? (typeof t === "function" ? t("已复制") : "已复制") : (typeof t === "function" ? t("复制失败，请长按文字手动选择") : "复制失败，请长按文字手动选择"));
      } else if (action === "export") {
        exportConversationMarkdown();
      } else if (action === "share-card" && row) {
        let prevUserText = "";
        let prev = row.previousElementSibling;
        while (prev) {
          if (prev.classList?.contains("user") || prev.querySelector?.(".bubble.user")) {
            prevUserText = messageRowText(prev);
            break;
          }
          prev = prev.previousElementSibling;
        }
        const modelPill = document.getElementById("btn-model-switch")?.textContent?.trim() || "";
        const convTitle = document.getElementById("chat-title-text")?.textContent?.trim() || "";
        window.MgyShareCard?.openMessageShareCard?.({
          userText: prevUserText,
          agentText: messageRowText(row),
          modelName: modelPill || "Antigravity Agent",
          title: convTitle && convTitle !== "会话详情" && convTitle !== "Conversation Details" ? convTitle : "",
        });
      } else if (action === "fork" && row) {
        const stepIdx = row.getAttribute("data-step-index");
        window.Phase3?.forkAtStep?.(stepIdx);
      } else if (action === "revert" && row) {
        const stepIdx = row.getAttribute("data-step-index");
        window.MgyRevertSheet?.open?.(activeCascadeId, stepIdx, messageRowText(row));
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

    const bubble = e.target.closest(".bubble");
    if (!bubble) {
      closeMessageActions();
      return;
    }
    if (bubble.classList.contains("scheduled-task-bubble")) {
      if (e.target.closest("a, button, img, video, .thumbnail-card, .slash-skill-link")) return;
      const sel = window.getSelection && window.getSelection();
      if (sel && !sel.isCollapsed && sel.toString().length > 0) return;
      const expanded = bubble.classList.toggle("expanded");
      bubble.setAttribute("aria-expanded", expanded ? "true" : "false");
      if (typeof triggerHaptic === "function") triggerHaptic("light");
      const row = bubble.closest(".message-row");
      if (row && row.querySelector(".msg-actions")) {
        closeMessageActions(row);
        row.classList.toggle("actions-open", expanded);
        if (expanded) ensureMessageActionsVisible(stream, row);
      }
      return;
    }
    if (e.target.closest(MESSAGE_ACTION_IGNORE)) return;
    // 正在选字时不展开，避免打断选择
    const sel = window.getSelection && window.getSelection();
    if (sel && !sel.isCollapsed && sel.toString().length > 0) return;

    const row = bubble.closest(".message-row");
    if (!row || !row.querySelector(".msg-actions")) return;
    const willOpen = !row.classList.contains("actions-open");
    closeMessageActions(row);
    row.classList.toggle("actions-open", willOpen);
    if (willOpen) ensureMessageActionsVisible(stream, row);
  });

  stream.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    const bubble = e.target.closest?.(".scheduled-task-bubble");
    if (!bubble) return;
    e.preventDefault();
    const expanded = bubble.classList.toggle("expanded");
    bubble.setAttribute("aria-expanded", expanded ? "true" : "false");
    const row = bubble.closest(".message-row");
    if (row && row.querySelector(".msg-actions")) {
      closeMessageActions(row);
      row.classList.toggle("actions-open", expanded);
      if (expanded) ensureMessageActionsVisible(stream, row);
    }
  });
}

// 生成操作条 HTML。kind: "user" | "agent"，fullTimeLabel 为精确到秒的完整时间（AI 含耗时）
function buildMessageActionsHtml(kind, fullTimeLabel = "") {
  const icon = {
    clock: '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"></circle><polyline points="12 6 12 12 16 14"></polyline></svg>',
    copy: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="13" height="13" rx="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>',
    export: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path><polyline points="7 10 12 15 17 10"></polyline><line x1="12" y1="15" x2="12" y2="3"></line></svg>',
    shareCard: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2" ry="2"></rect><circle cx="8.5" cy="8.5" r="1.5"></circle><polyline points="21 15 16 10 5 21"></polyline></svg>',
    fork: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="18" r="3"></circle><circle cx="6" cy="6" r="3"></circle><circle cx="18" cy="6" r="3"></circle><path d="M18 9v2c0 .6-.4 1-1 1H7c-.6 0-1-.4-1-1V9"></path><path d="M12 12v3"></path></svg>',
    revert: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 7v6h6"></path><path d="M21 17a9 9 0 0 0-9-9 9 9 0 0 0-6 2.3L3 13"></path></svg>',
    narrate: '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"></polygon><path d="M15.54 8.46a5 5 0 0 1 0 7.07"></path></svg>',
    btw: typeof window.renderSideQuestionIconHtml === "function"
      ? window.renderSideQuestionIconHtml(14)
      : '<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 16a2 2 0 0 1-2 2H7.5L3 21.5V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"></path><path d="M9.75 8.2a2.3 2.3 0 0 1 4.45.8c0 1.4-2.2 1.7-2.2 2.75"></path><circle cx="12" cy="15" r="1.05" fill="currentColor" stroke="none"></circle></svg>',
  };
  const tr = typeof t === "function" ? t : (s) => s;
  const esc = (s) => String(s ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  const cleanTime = typeof fullTimeLabel === "string" ? fullTimeLabel.trim() : "";
  let html = "";
  if (cleanTime) {
    html += `<button type="button" class="msg-action-btn msg-action-time" data-msg-action="copy-time" data-full-time="${esc(cleanTime)}" data-i18n-skip="1" title="${esc(tr("复制时间"))}">${icon.clock}<span>${esc(cleanTime)}</span></button>`;
  }
  html += `<button type="button" class="msg-action-btn" data-msg-action="copy">${icon.copy}<span>${tr("复制")}</span></button>`;
  html += `<button type="button" class="msg-action-btn" data-msg-action="btw">${icon.btw}<span>${tr("旁路提问")}</span></button>`;
  if (kind === "user") {
    html += `<button type="button" class="msg-action-btn" data-msg-action="revert" data-feature="revert">${icon.revert}<span>${tr("撤回")}</span></button>`;
  }
  if (kind === "agent") {
    html += `<button type="button" class="msg-action-btn" data-msg-action="fork">${icon.fork}<span>${tr("分叉")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="revert" data-feature="revert">${icon.revert}<span>${tr("撤回")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="narrate">${icon.narrate}<span>${tr("语音播报")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="share-card">${icon.shareCard}<span>${tr("分享长图")}</span></button>`;
    html += `<button type="button" class="msg-action-btn" data-msg-action="export" data-feature="export">${icon.export}<span>${tr("导出MD")}</span></button>`;
  }
  return `<div class="msg-actions" data-msg-kind="${kind}">${html}</div>`;
}
