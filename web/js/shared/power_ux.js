// web/js/shared/power_ux.js — Tips & Keyboard Shortcuts Guide + Global Shortcuts + Activity Hub Popover

(function () {
  "use strict";

  function tr(str) {
    return typeof window.t === "function" ? window.t(str) : str;
  }

  function esc(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function ensureStyles() {
    if (document.getElementById("mgy-power-ux-styles")) return;
    const style = document.createElement("style");
    style.id = "mgy-power-ux-styles";
    style.textContent = `
      .mgy-tips-overlay {
        position: fixed; inset: 0; z-index: 9400;
        background: rgba(0,0,0,0.62);
        backdrop-filter: blur(12px); -webkit-backdrop-filter: blur(12px);
        display: flex; align-items: center; justify-content: center;
        padding: 16px;
      }
      .mgy-tips-modal {
        width: 100%; max-width: 520px; max-height: 86dvh;
        background: var(--ios-surface, #1c1c1e);
        color: var(--ios-label, #fff);
        border: 0.5px solid var(--ios-separator, rgba(255,255,255,0.14));
        border-radius: 18px; display: flex; flex-direction: column; overflow: hidden;
        box-shadow: 0 24px 64px rgba(0,0,0,0.45);
      }
      .mgy-tips-head {
        display: flex; align-items: center; justify-content: space-between;
        padding: 14px 18px;
        border-bottom: 0.5px solid var(--ios-separator-subtle);
      }
      .mgy-tips-body {
        flex: 1; overflow-y: auto; padding: 14px 18px 20px;
        display: flex; flex-direction: column; gap: 14px;
      }
      .mgy-tips-section-title {
        font-size: 12px; font-weight: 700; text-transform: uppercase;
        letter-spacing: 0.4px; color: var(--ios-secondary-label);
        margin-bottom: 6px;
      }
      .mgy-tips-card {
        background: var(--ios-surface-elevated, rgba(128,128,128,0.1));
        border: 0.5px solid var(--ios-separator-subtle);
        border-radius: 12px; overflow: hidden;
      }
      .mgy-tip-row {
        display: flex; align-items: center; justify-content: space-between; gap: 12px;
        padding: 10px 13px;
        border-bottom: 0.5px solid var(--ios-separator-subtle);
      }
      .mgy-tip-row:last-child { border-bottom: none; }
      .mgy-tip-title { font-size: 13.5px; font-weight: 600; color: var(--ios-label); }
      .mgy-tip-desc { font-size: 12px; color: var(--ios-secondary-label); margin-top: 2px; line-height: 1.4; }
      .mgy-kbd {
        flex-shrink: 0; padding: 3px 7px; border-radius: 6px;
        font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
        font-size: 11.5px; font-weight: 600;
        background: rgba(128,128,128,0.18);
        border: 0.5px solid var(--ios-separator, rgba(128,128,128,0.32));
        color: var(--ios-label);
      }

      /* Activity Hub Button & Popover */
      .mgy-activity-btn { position: relative; }
      .mgy-activity-dot {
        position: absolute; top: 6px; right: 6px;
        width: 7px; height: 7px; border-radius: 50%;
        background: var(--ios-green, #30d158);
        border: 1.5px solid var(--ios-surface, #1c1c1e);
      }
      .mgy-activity-popover {
        position: fixed; top: calc(var(--navbar-height, 44px) + var(--safe-top, 0px) + 6px);
        right: 12px; width: 290px; max-width: calc(100vw - 24px);
        z-index: 9100; border-radius: 15px;
        background: var(--ios-surface, #1c1c1e);
        border: 0.5px solid var(--ios-separator, rgba(255,255,255,0.16));
        box-shadow: 0 18px 48px rgba(0,0,0,0.42);
        overflow: hidden;
      }
      .mgy-activity-pop-head {
        padding: 11px 14px; font-size: 13px; font-weight: 700;
        border-bottom: 0.5px solid var(--ios-separator-subtle);
        display: flex; align-items: center; justify-content: space-between;
      }
      .mgy-activity-item {
        width: 100%; display: flex; align-items: center; justify-content: space-between; gap: 10px;
        padding: 10px 14px; border: none; background: transparent;
        color: var(--ios-label); font-size: 13.5px; cursor: pointer; text-align: left;
        border-bottom: 0.5px solid var(--ios-separator-subtle);
      }
      .mgy-activity-item:last-child { border-bottom: none; }
      .mgy-activity-item:hover { background: rgba(128,128,128,0.1); }
      .mgy-activity-badge {
        font-size: 11.5px; font-weight: 600; padding: 2px 7px; border-radius: 999px;
        background: rgba(10,132,255,0.16); color: var(--ios-blue, #0a84ff);
        font-variant-numeric: tabular-nums;
      }
    `;
    document.head.appendChild(style);
  }

  // ---------------------------------------------------------------------------
  // 1. Tips & Keyboard Shortcuts Modal
  // ---------------------------------------------------------------------------
  function openTipsModal() {
    ensureStyles();
    document.getElementById("mgy-tips-overlay")?.remove();
    const isMac = /mac|iphone|ipad/i.test(navigator.platform || navigator.userAgent || "");
    const mod = isMac ? "⌘" : "Ctrl+";

    const overlay = document.createElement("div");
    overlay.id = "mgy-tips-overlay";
    overlay.className = "mgy-tips-overlay";
    overlay.setAttribute("role", "dialog");
    overlay.setAttribute("aria-modal", "true");

    const shortcuts = [
      { title: tr("快速搜索会话与工作区"), desc: tr("直接聚焦左侧会话搜索栏"), kbd: `${mod}K` },
      { title: tr("打开对话大纲导轨"), desc: tr("按轮次或 AI 章节快速跳转"), kbd: `${mod}.` },
      { title: tr("打开全量模型选择器"), desc: tr("按服务商分组查看模型与余量"), kbd: `${mod}/` },
      { title: tr("关闭当前弹窗或面板"), desc: tr("退出大纲、长图预览、设置或模态框"), kbd: "Esc" },
    ];

    const tips = [
      { title: tr("模型胶囊快切"), desc: tr("短按模型胶囊在首选与次选间一键切换；长按或右键打开全模型分组列表。") },
      { title: tr("消息气泡操作条"), desc: tr("轻点任意消息气泡展开操作条：支持复制、/btw 旁路提问、分叉、撤回、语音播报、分享 7 皮肤长图与导出 Markdown。") },
      { title: tr("工作区分组与排序同步"), desc: tr("工作区折叠、置顶与拖拽排序通过 /gateway/conversation-order 与桌面端、iOS、Android 实时同步。") },
      { title: tr("拖放附件与语音片段"), desc: tr("将图片、文件或音视频直接拖入聊天区域即可上传；点击麦克风胶囊录制语音附件（音视频支持至 200 MB）。") },
      { title: tr("蜂群协作图与时间轴回放"), desc: tr("蜂群会话中点击顶部蜂群胶囊，在「协作图」内可切换蜂巢总控/提及拓扑，并用回放进度条逐帧回看协作链路。") },
      { title: tr("多机集群与多宿主机书签"), desc: tr("点击首页顶部 Multigravity 标题可切换 Hub 集群节点或管理跨网多台宿主机网关书签。") },
    ];

    overlay.innerHTML = `
      <div class="mgy-tips-modal">
        <div class="mgy-tips-head">
          <strong style="font-size:16px;">${esc(tr("功能速查与快捷键指南"))}</strong>
          <button type="button" id="mgy-tips-close" style="background:none;border:none;color:var(--ios-blue,#0a84ff);font-size:15px;font-weight:600;cursor:pointer;">${esc(tr("完成"))}</button>
        </div>
        <div class="mgy-tips-body">
          <div>
            <div class="mgy-tips-section-title">${esc(tr("桌面快捷键"))}</div>
            <div class="mgy-tips-card">
              ${shortcuts
                .map(
                  (s) => `<div class="mgy-tip-row">
                    <div><div class="mgy-tip-title">${esc(s.title)}</div><div class="mgy-tip-desc">${esc(s.desc)}</div></div>
                    <kbd class="mgy-kbd">${esc(s.kbd)}</kbd>
                  </div>`
                )
                .join("")}
            </div>
          </div>
          <div>
            <div class="mgy-tips-section-title">${esc(tr("高频效率技巧"))}</div>
            <div class="mgy-tips-card">
              ${tips
                .map(
                  (tip) => `<div class="mgy-tip-row">
                    <div><div class="mgy-tip-title">${esc(tip.title)}</div><div class="mgy-tip-desc">${esc(tip.desc)}</div></div>
                  </div>`
                )
                .join("")}
            </div>
          </div>
        </div>
      </div>
    `;
    document.body.appendChild(overlay);
    const close = () => overlay.remove();
    overlay.querySelector("#mgy-tips-close").onclick = close;
    overlay.addEventListener("click", (e) => {
      if (e.target === overlay) close();
    });
  }

  let closeActivityHubPopover = null;

  // ---------------------------------------------------------------------------
  // 2. Global Keyboard Shortcuts (⌘K, ⌘., ⌘/, Esc)
  // ---------------------------------------------------------------------------
  function initKeyboardShortcuts() {
    if (window._mgyShortcutsBound) return;
    window._mgyShortcutsBound = true;

    document.addEventListener("keydown", (e) => {
      if (e.isComposing || e.keyCode === 229) return;
      if ((e.key === "Enter" || e.key === " ") && e.target instanceof HTMLElement) {
        const tag = e.target.tagName;
        if ((tag === "DIV" || tag === "SPAN") && e.target.getAttribute("role") === "button" && e.target.getAttribute("tabindex") === "0") {
          e.preventDefault();
          e.target.click();
          return;
        }
      }
      const mod = e.metaKey || e.ctrlKey;
      const key = String(e.key || "").toLowerCase();

      if (mod && key === "k") {
        e.preventDefault();
        const search = document.getElementById("conv-search");
        if (search) {
          if (window.innerWidth < 900 && window.location.hash.startsWith("#c=")) {
            window.navigateTo?.("#");
          }
          setTimeout(() => {
            search.focus();
            search.select();
          }, 40);
        }
        return;
      }

      if (mod && key === ".") {
        e.preventDefault();
        const outlineBtn = document.getElementById("chat-turn-outline-btn");
        if (outlineBtn && !outlineBtn.classList.contains("hidden")) {
          outlineBtn.click();
        } else {
          window.MgyTurnOutline?.open?.();
        }
        return;
      }

      if (mod && key === "/") {
        e.preventDefault();
        const modelBtn = document.getElementById("btn-model-switch");
        if (typeof window.openWebModelPicker === "function") {
          window.openWebModelPicker(modelBtn);
        } else if (typeof window.openModelPicker === "function") {
          window.openModelPicker(modelBtn);
        } else if (modelBtn) {
          modelBtn.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, cancelable: true }));
        }
        return;
      }

      if (key === "escape") {
        if (e.defaultPrevented) return;
        // Let native <dialog>, MgyDialog, or full-screen image viewer handle their own Escape first.
        if (
          document.querySelector(".mgy-dlg-overlay") ||
          document.querySelector("dialog[open]") ||
          document.querySelector("#image-viewer-modal:not(.hidden)")
        ) {
          return;
        }
        if (typeof closeActivityHubPopover === "function" && document.getElementById("mgy-activity-popover")) {
          closeActivityHubPopover();
          return;
        }
        const topOverlays = [
          "mgy-currency-popover",
          "mgy-tips-overlay",
          "mgy-share-card-overlay",
          "mgy-hub-modal-overlay",
          "mgy-devices-modal-overlay",
          "mgy-cache-audit-overlay",
          "mgy-activity-popover",
        ];
        for (const id of topOverlays) {
          const el = document.getElementById(id);
          if (el) {
            if (typeof el._cleanup === "function") {
              try { el._cleanup(); } catch (_) {}
            }
            el.remove();
            return;
          }
        }
        const openSheets = Array.from(document.querySelectorAll(".ios-sheet-overlay:not(.hidden)"));
        if (openSheets.length > 0) {
          let topSheet = openSheets[openSheets.length - 1];
          let topZ = -Infinity;
          openSheets.forEach((sheet) => {
            const z = parseInt(window.getComputedStyle(sheet).zIndex, 10);
            const effZ = Number.isFinite(z) ? z : 0;
            if (effZ >= topZ) {
              topZ = effZ;
              topSheet = sheet;
            }
          });
          const sheetClosers = {
            "sheet-settings": window.closeSettingsSheet,
            "sheet-new": window.closeNewSheet,
            "sheet-pairing": window.closePairingSheet,
            "sheet-quota": window.closeQuotaSheet,
            "sheet-audit": window.closeAuditSheet,
            "sheet-changes": window.closeChangesSheet,
            "sheet-git": window.closeGitSheet,
            "sheet-workflows": window.closeWorkflowSheet,
            "sheet-tools": () => window.Phase3?.closeToolsBoard?.(),
            "sheet-sidecar-web": () => window.Phase3?.closeSidecarSheet?.(),
            "sheet-markdown-viewer": () => window.closeMarkdownViewer?.(),
          };
          const closer = sheetClosers[topSheet.id];
          if (typeof closer === "function") {
            closer();
          } else {
            topSheet.classList.add("hidden");
          }
        }
      }
    });
  }

  // ---------------------------------------------------------------------------
  // 3. Unified Activity Hub Popover in Chat Navbar
  // ---------------------------------------------------------------------------
  function toggleActivityHubPopover() {
    ensureStyles();
    const existing = document.getElementById("mgy-activity-popover");
    if (existing) {
      if (typeof closeActivityHubPopover === "function") closeActivityHubPopover();
      else existing.remove();
      return;
    }

    const runningTasksCount = document.querySelectorAll("#tasks-items-list > *").length;
    const subagentList =
      typeof SubagentManager !== "undefined" && Array.isArray(SubagentManager.list)
        ? SubagentManager.list
        : [];
    const subagentsRunning = subagentList.filter((s) => s && s.status === "running").length;
    const subagentsFinished = subagentList.length - subagentsRunning;
    const subagentsBadge =
      subagentsRunning > 0 && subagentsFinished > 0
        ? `${subagentsRunning} ${tr("运行中")} · ${subagentsFinished} ${tr("已结束")}`
        : subagentsRunning > 0
        ? `${subagentsRunning} ${tr("运行中")}`
        : subagentsFinished > 0
        ? `${subagentsFinished} ${tr("已结束")}`
        : tr("空闲");
    const hasSwarm = !document.getElementById("swarm-header-pill")?.classList.contains("hidden");
    const hasChanges = !document.getElementById("btn-changes")?.classList.contains("hidden");
    const hasGit = !document.getElementById("btn-commit-push")?.classList.contains("hidden");

    const pop = document.createElement("div");
    pop.id = "mgy-activity-popover";
    pop.className = "mgy-activity-popover";

    const devPreviewLinks =
      typeof window.Phase3?.extractActiveDevPreviewLinks === "function"
        ? window.Phase3.extractActiveDevPreviewLinks(3)
        : [];

    const items = [
      ...devPreviewLinks.map((dp) => ({
        id: `hub-act-devprev-${dp.port}`,
        label: `${tr("本地预览")} · ${dp.hostPath}`,
        badge: tr("预览"),
        onClick: () => window.Phase3?.openDevPreviewSheet?.(dp.rawLocalUrl, dp.title),
      })),
      {
        id: "hub-act-tasks",
        label: tr("工具与后台任务看板"),
        badge: runningTasksCount > 0 ? `${runningTasksCount} ${tr("运行中")}` : "",
        onClick: () => window.Phase3?.openToolsBoard?.("tasks"),
      },
      {
        id: "hub-act-subagents",
        label: tr("子智能体"),
        badge: subagentsBadge,
        onClick: () => {
          if (subagentList.length > 0 && typeof SubagentManager !== "undefined" && typeof SubagentManager.openListSheet === "function") {
            SubagentManager.openListSheet();
          } else {
            const card = document.getElementById("subagents-card");
            if (card && !card.classList.contains("hidden")) {
              card.scrollIntoView({ behavior: "smooth", block: "nearest" });
            } else {
              window.showToast?.(tr("当前会话暂无运行中的子智能体"));
            }
          }
        },
      },
      ...(hasSwarm
        ? [
            {
              id: "hub-act-swarm",
              label: tr("蜂群协作看板与拓扑图"),
              badge: document.getElementById("swarm-pill-badge")?.textContent || "Swarm",
              onClick: () => window.SwarmManager?.toggleSwarmModal?.(true),
            },
          ]
        : []),
      {
        id: "hub-act-audit",
        label: tr("实时上下文与缓存诊断"),
        badge: document.getElementById("context-ring-text")?.textContent || "",
        onClick: () => document.getElementById("chat-context-ring-btn")?.click(),
      },
      ...(hasChanges
        ? [
            {
              id: "hub-act-changes",
              label: tr("本会话代码改动 (Diff)"),
              badge: tr("有改动"),
              onClick: () => document.getElementById("btn-changes")?.click(),
            },
          ]
        : []),
      ...(hasGit
        ? [
            {
              id: "hub-act-git",
              label: tr("Git 提交 / Worktree 管理"),
              badge: document.getElementById("btn-commit-push")?.textContent?.trim() || "Git",
              onClick: () => document.getElementById("btn-commit-push")?.click(),
            },
          ]
        : []),
      {
        id: "hub-act-tips",
        label: tr("功能速查与快捷键指南"),
        badge: "?",
        onClick: () => openTipsModal(),
      },
    ];

    pop.innerHTML = `
      <div class="mgy-activity-pop-head">
        <span>${esc(tr("活动中心"))}</span>
        <span style="font-size:11px;color:var(--ios-secondary-label);font-weight:500;">Activity Hub</span>
      </div>
      <div>
        ${items
          .map(
            (it) => `<button type="button" class="mgy-activity-item" data-act-id="${esc(it.id)}">
              <span>${esc(it.label)}</span>
              ${it.badge ? `<span class="mgy-activity-badge">${esc(it.badge)}</span>` : ""}
            </button>`
          )
          .join("")}
      </div>
    `;

    document.body.appendChild(pop);

    let outsideBindTimer = 0;
    const onOutside = (e) => {
      if (!pop.contains(e.target) && !e.target.closest("#btn-activity-hub")) {
        cleanup();
      }
    };
    const cleanup = () => {
      if (outsideBindTimer) {
        clearTimeout(outsideBindTimer);
        outsideBindTimer = 0;
      }
      document.removeEventListener("click", onOutside, true);
      if (pop.isConnected) pop.remove();
      if (closeActivityHubPopover === cleanup) closeActivityHubPopover = null;
    };
    closeActivityHubPopover = cleanup;

    items.forEach((it) => {
      const btn = pop.querySelector(`[data-act-id="${it.id}"]`);
      if (btn) {
        btn.onclick = () => {
          cleanup();
          it.onClick();
        };
      }
    });

    outsideBindTimer = setTimeout(() => {
      outsideBindTimer = 0;
      if (pop.isConnected) document.addEventListener("click", onOutside, true);
    }, 0);
  }

  function injectActivityHubButton() {
    const toolsBtn = document.getElementById("btn-chat-tools");
    if (!toolsBtn || document.getElementById("btn-activity-hub")) return;
    ensureStyles();
    const btn = document.createElement("button");
    btn.id = "btn-activity-hub";
    btn.type = "button";
    btn.className = "nav-btn nav-action-btn mgy-activity-btn hidden";
    btn.title = tr("活动中心（任务 / 子代理 / 蜂群 / 改动）");
    btn.setAttribute("aria-label", tr("活动中心"));
    btn.innerHTML = `
      <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <polyline points="22 12 18 12 15 21 9 3 6 12 2 12"></polyline>
      </svg>
    `;
    btn.onclick = () => toggleActivityHubPopover();
    toolsBtn.insertAdjacentElement("beforebegin", btn);

    const navbar = toolsBtn.closest(".ios-navbar");
    const syncVisibility = () => {
      const inChat = !toolsBtn.classList.contains("hidden");
      btn.classList.toggle("hidden", !inChat);
      if (navbar) navbar.classList.toggle("has-activity-hub", inChat);
    };
    const obs = new MutationObserver(syncVisibility);
    obs.observe(toolsBtn, { attributes: true, attributeFilter: ["class"] });
    syncVisibility();
  }

  function bindSettingsTipsRow() {
    const btn = document.getElementById("btn-open-tips-guide");
    if (btn && !btn._mgyTipsBound) {
      btn._mgyTipsBound = true;
      btn.addEventListener("click", () => openTipsModal());
    }
  }

  function init() {
    initKeyboardShortcuts();
    injectActivityHubButton();
    bindSettingsTipsRow();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }

  window.MgyPowerUX = {
    openTipsModal,
    toggleActivityHubPopover,
  };
})();
