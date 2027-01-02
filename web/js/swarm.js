// web/js/swarm.js — Native Swarm Manager for Multigravity Web PWA (Antigravity 2.31+)

const SwarmManager = (() => {
  let activeCascadeId = null;
  let swarmBrief = null;
  let swarmSnapshot = null;
  let activeTab = "overview";
  let pollTimer = null;
  let fetchingSnapshot = false;
  let consecutiveFailures = 0;
  let lastETag = "";
  let loadingEarlier = false;
  const SWARM_PAGE_SIZE = 80;
  const SWARM_MAX_MESSAGES = 600;
  const swarmBoardTrCache = new Map();
  const swarmBoardTrInFlight = new Set();
  const swarmBoardFailedUntil = new Map();
  const SWARM_TR_CACHE_MAX = 600;
  const SWARM_TR_FAIL_BACKOFF_MS = 5 * 60 * 1000;
  const SWARM_HIDE_STORAGE_KEY = "mgy_swarm_banner_hide_v1";
  const SWARM_HIDE_MAX_ENTRIES = 128;

  function loadHideMap() {
    try {
      const raw = localStorage.getItem(SWARM_HIDE_STORAGE_KEY);
      if (!raw) return {};
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  function saveHideMap(map) {
    try {
      const entries = Object.entries(map || {});
      if (entries.length > SWARM_HIDE_MAX_ENTRIES) {
        entries.sort((a, b) => Number(b[1]?.updatedAt || 0) - Number(a[1]?.updatedAt || 0));
        map = Object.fromEntries(entries.slice(0, SWARM_HIDE_MAX_ENTRIES));
      }
      localStorage.setItem(SWARM_HIDE_STORAGE_KEY, JSON.stringify(map));
    } catch (_) {}
  }

  function isBriefLive(brief) {
    return Boolean(brief && brief.active && (Number(brief.workingCount || 0) > 0 || Number(brief.attentionCount || 0) > 0));
  }

  function isBriefIdle(brief) {
    return Boolean(brief && brief.active && Number(brief.workingCount || 0) === 0 && Number(brief.attentionCount || 0) === 0);
  }

  function isBannerHiddenFor(cid, brief) {
    const key = String(cid || "").trim();
    if (!key || !brief || !brief.active) return false;
    const map = loadHideMap();
    const rec = map[key];
    if (!rec || typeof rec !== "object") return false;
    if (rec.allowAutoWakeOnActive && (isBriefLive(brief) || Number(brief.latestSeq || 0) > Number(rec.hiddenAtSeq || 0))) {
      delete map[key];
      saveHideMap(map);
      return false;
    }
    return true;
  }

  function setBannerHidden(cid, brief, hidden, showToastOnHide = false) {
    const key = String(cid || "").trim();
    if (!key) return;
    const map = loadHideMap();
    if (hidden && brief && brief.active) {
      map[key] = {
        hiddenAtSeq: Number(brief.latestSeq || 0),
        allowAutoWakeOnActive: isBriefIdle(brief),
        updatedAt: Date.now(),
      };
      saveHideMap(map);
      if (showToastOnHide) {
        const tr = (s) => (typeof t === "function" ? t(s) : s);
        if (typeof showToast === "function") {
          showToast(tr("已隐藏蜂群横幅 · 可在右上角重新打开"), 2200);
        }
      }
    } else if (key in map) {
      delete map[key];
      saveHideMap(map);
    }
    updateHeaderPill(Boolean(swarmBrief && swarmBrief.active));
  }

  function init() {
    createSwarmUI();
    window.addEventListener("hashchange", () => {
      const modal = document.getElementById("swarm-modal");
      if (modal && !modal.classList.contains("hidden")) {
        toggleSwarmModal(false);
      }
      if (!String(window.location.hash || "").startsWith("#c=")) {
        reset();
      }
    });
    document.addEventListener("visibilitychange", () => {
      const modal = document.getElementById("swarm-modal");
      if (document.visibilityState === "visible" && modal && !modal.classList.contains("hidden")) {
        fetchSnapshot(true);
      }
    });
  }

  function createSwarmUI() {
    // 1. Swarm Header Pill (mounted in a dedicated chat-only sub-bar inside #view-chat so it never collides with #ios-navbar)
    if (!document.getElementById("swarm-header-pill")) {
      const chatView = document.getElementById("view-chat");
      if (chatView) {
        let bar = document.getElementById("swarm-chat-bar");
        if (!bar) {
          bar = document.createElement("div");
          bar.id = "swarm-chat-bar";
          bar.className = "swarm-chat-bar hidden";
          const anchor = document.getElementById("workspace-trust-banner") || document.getElementById("messages-stream");
          if (anchor && anchor.parentElement === chatView) {
            chatView.insertBefore(bar, anchor);
          } else {
            chatView.prepend(bar);
          }
        }
        const pill = document.createElement("div");
        pill.id = "swarm-header-pill";
        pill.className = "swarm-header-pill hidden";
        pill.setAttribute("role", "group");
        pill.innerHTML = `
          <button type="button" class="swarm-pill-main" id="swarm-pill-main">
            <span class="swarm-dot"></span>
            <span class="swarm-pill-title">蜂群协作</span>
            <span class="swarm-pill-badge" id="swarm-pill-badge">0</span>
          </button>
          <button type="button" class="swarm-pill-close hidden" id="swarm-pill-close" aria-label="隐藏蜂群横幅" title="隐藏蜂群横幅">&times;</button>
        `;
        pill.querySelector("#swarm-pill-main").onclick = () => toggleSwarmModal(true);
        pill.querySelector("#swarm-pill-close").onclick = (e) => {
          e.stopPropagation();
          if (activeCascadeId && swarmBrief) {
            setBannerHidden(activeCascadeId, swarmBrief, true, true);
          }
        };
        bar.appendChild(pill);
      }
    }

    // 2. Swarm Modal / Drawer
    if (!document.getElementById("swarm-modal")) {
      const modal = document.createElement("div");
      modal.id = "swarm-modal";
      modal.className = "swarm-modal-overlay hidden";
      modal.innerHTML = `
        <div class="swarm-modal-dialog">
          <div class="swarm-modal-header">
            <div class="swarm-modal-title-box">
              <span class="swarm-icon">🐝</span>
              <h3 id="swarm-modal-title">蜂群看板</h3>
              <span class="swarm-phase-tag" id="swarm-phase-tag">规划中</span>
            </div>
            <button class="swarm-close-btn" id="swarm-close-btn">&times;</button>
          </div>
          <div class="swarm-tabs-nav">
            <button class="swarm-tab-btn active" data-tab="overview">综述 (Overview)</button>
            <button class="swarm-tab-btn" data-tab="board">消息板 (Board)</button>
            <button class="swarm-tab-btn" data-tab="members"><span>成员</span> (<span id="swarm-tab-member-count">0</span>)</button>
            <button class="swarm-tab-btn" data-tab="graph">协作图 (Graph)</button>
          </div>
          <div class="swarm-modal-body" id="swarm-modal-content">
            <div class="swarm-loading">正在读取蜂群状态...</div>
          </div>
          <button
            type="button"
            class="swarm-board-scroll-bottom-btn hidden"
            id="swarm-board-scroll-bottom-btn"
            aria-label="直达底部"
            title="直达底部"
          >
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <line x1="12" y1="5" x2="12" y2="19"></line>
              <polyline points="19 12 12 19 5 12"></polyline>
            </svg>
          </button>
        </div>
      `;
      document.body.appendChild(modal);

      modal.querySelector("#swarm-close-btn").onclick = () => toggleSwarmModal(false);
      modal.onclick = (e) => {
        if (e.target === modal) toggleSwarmModal(false);
      };

      const modalBody = modal.querySelector("#swarm-modal-content");
      const scrollBottomBtn = modal.querySelector("#swarm-board-scroll-bottom-btn");
      if (modalBody && scrollBottomBtn) {
        scrollBottomBtn.onclick = () => {
          modalBody.scrollTo({ top: modalBody.scrollHeight, behavior: "smooth" });
        };
        modalBody.addEventListener("scroll", updateBoardScrollBottomBtn, { passive: true });
      }

      const tabs = modal.querySelectorAll(".swarm-tab-btn");
      tabs.forEach(btn => {
        btn.onclick = () => {
          tabs.forEach(t => t.classList.remove("active"));
          btn.classList.add("active");
          activeTab = btn.getAttribute("data-tab");
          renderCurrentTab();
        };
      });
    }
  }

  function updateBoardScrollBottomBtn() {
    const btn = document.getElementById("swarm-board-scroll-bottom-btn");
    const content = document.getElementById("swarm-modal-content");
    if (!btn || !content) return;
    const hasBoardMsgs = activeTab === "board" && Boolean(swarmSnapshot?.messages?.length);
    if (!hasBoardMsgs) {
      btn.classList.add("hidden");
      return;
    }
    const overflow = content.scrollHeight - content.clientHeight;
    const distanceFromBottom = overflow - content.scrollTop;
    const shouldShow = overflow > 40 && distanceFromBottom > 80;
    btn.classList.toggle("hidden", !shouldShow);
  }

  function sync(data) {
    if (!data) return;
    if (activeCascadeId !== data.cascadeId) {
      activeCascadeId = data.cascadeId;
      swarmSnapshot = null;
      lastETag = "";
    }
    if (data.swarm && data.swarm.active) {
      swarmBrief = data.swarm;
      updateHeaderPill(true);
      if (!document.getElementById("swarm-modal")?.classList.contains("hidden")) {
        fetchSnapshot(true);
      }
    } else {
      swarmBrief = null;
      updateHeaderPill(false);
    }
  }

  function reset() {
    activeCascadeId = null;
    swarmBrief = null;
    swarmSnapshot = null;
    lastETag = "";
    stopReplayTimer();
    if (pollTimer) {
      clearTimeout(pollTimer);
      pollTimer = null;
    }
    updateHeaderPill(false);
  }

  function updateHeaderPill(visible) {
    const pill = document.getElementById("swarm-header-pill");
    const bar = document.getElementById("swarm-chat-bar");
    const chatView = document.getElementById("view-chat");
    const inActiveChat = !chatView || chatView.classList.contains("active");
    if (!pill) return;
    const manuallyHidden = Boolean(visible && swarmBrief && isBannerHiddenFor(activeCascadeId, swarmBrief));
    if (!visible || !swarmBrief || !inActiveChat || manuallyHidden) {
      pill.classList.add("hidden");
      if (bar) bar.classList.add("hidden");
      if (chatView) chatView.classList.remove("has-swarm-pill");
      return;
    }
    pill.classList.remove("hidden");
    if (bar) bar.classList.remove("hidden");
    if (chatView) chatView.classList.add("has-swarm-pill");
    const isIdle = isBriefIdle(swarmBrief);
    pill.classList.toggle("is-idle", isIdle);
    const titleSpan = pill.querySelector(".swarm-pill-title");
    const badgeSpan = document.getElementById("swarm-pill-badge");
    const closeBtn = document.getElementById("swarm-pill-close");
    const tr = (s) => (typeof t === "function" ? t(s) : s);
    if (titleSpan) {
      const fallbackTitle = tr("蜂群");
      const phaseText = swarmBrief.phase ? tr(swarmBrief.phase) : "";
      const phase = (!isIdle && phaseText) ? ` · ${phaseText}` : "";
      titleSpan.textContent = `${swarmBrief.title || fallbackTitle}${phase}`;
    }
    if (badgeSpan) {
      if (swarmBrief.attentionCount > 0) {
        badgeSpan.textContent = `!${swarmBrief.attentionCount}`;
        badgeSpan.style.background = "#ef4444";
      } else if (isIdle) {
        badgeSpan.textContent = `${swarmBrief.workingCount}/${swarmBrief.totalMembers}`;
        badgeSpan.style.background = "var(--ios-secondary-label, #8e8e93)";
      } else {
        badgeSpan.textContent = `${swarmBrief.workingCount}/${swarmBrief.totalMembers}`;
        badgeSpan.style.background = "#6366f1";
      }
    }
    if (closeBtn) {
      closeBtn.classList.toggle("hidden", !isIdle);
      const hideLabel = tr("隐藏蜂群横幅");
      closeBtn.setAttribute("aria-label", hideLabel);
      closeBtn.setAttribute("title", hideLabel);
    }
  }

  function scheduleNextPoll() {
    if (pollTimer) {
      clearTimeout(pollTimer);
      pollTimer = null;
    }
    const modal = document.getElementById("swarm-modal");
    if (!modal || modal.classList.contains("hidden")) return;
    const delayMs = consecutiveFailures > 0
      ? Math.min(20000, 2500 * Math.pow(2, Math.min(consecutiveFailures, 3)))
      : 2500;
    pollTimer = setTimeout(async () => {
      pollTimer = null;
      await fetchSnapshot(true);
      scheduleNextPoll();
    }, delayMs);
  }

  function toggleSwarmModal(open) {
    const modal = document.getElementById("swarm-modal");
    if (!modal) return;
    if (open) {
      modal.classList.remove("hidden");
      consecutiveFailures = 0;
      fetchSnapshot(false).finally(() => scheduleNextPoll());
    } else {
      modal.classList.add("hidden");
      stopReplayTimer();
      document.getElementById("swarm-board-scroll-bottom-btn")?.classList.add("hidden");
      if (pollTimer) {
        clearTimeout(pollTimer);
        pollTimer = null;
      }
    }
  }

  function mergeSwarmMessages(existing, incoming) {
    const bySeq = new Map();
    for (const m of (existing || [])) bySeq.set(m.seq, m);
    for (const m of (incoming || [])) bySeq.set(m.seq, m);
    const sorted = Array.from(bySeq.values()).sort((a, b) => a.seq - b.seq);
    const trimmed = sorted.length > SWARM_MAX_MESSAGES;
    const messages = trimmed ? sorted.slice(sorted.length - SWARM_MAX_MESSAGES) : sorted;
    return { messages, trimmed, totalMerged: sorted.length };
  }

  async function fetchSnapshot(incremental = false) {
    if (!activeCascadeId || document.visibilityState !== "visible") return;
    if (fetchingSnapshot) return;
    const reqCascadeId = activeCascadeId;
    fetchingSnapshot = true;
    try {
      const params = new URLSearchParams({ cascadeId: reqCascadeId });
      const hasSnapshot = Boolean(incremental && swarmSnapshot);
      const existingMsgs = hasSnapshot && Array.isArray(swarmSnapshot.messages) ? swarmSnapshot.messages : [];
      const latestSeq = existingMsgs.length > 0 ? (existingMsgs[existingMsgs.length - 1]?.seq || 0) : 0;
      if (hasSnapshot && latestSeq > 0) {
        params.set("afterSeq", String(latestSeq));
      } else {
        params.set("limit", String(SWARM_PAGE_SIZE));
      }
      const headers = {};
      if (hasSnapshot && lastETag) headers["If-None-Match"] = lastETag;
      const res = await fetch(`/gateway/swarm?${params.toString()}`, { headers });
      if (reqCascadeId !== activeCascadeId) return;
      if (res.status === 304) {
        consecutiveFailures = 0;
        updateModalHeader();
        return;
      }
      if (res.ok) {
        const incoming = await res.json();
        if (reqCascadeId !== activeCascadeId) return;
        consecutiveFailures = 0;
        lastETag = res.headers.get("ETag") || incoming.etag || lastETag;
        if (hasSnapshot && swarmSnapshot && latestSeq > 0) {
          const { messages: mergedMsgs, trimmed, totalMerged } = mergeSwarmMessages(existingMsgs, incoming.messages);
          swarmSnapshot = {
            ...incoming,
            messages: mergedMsgs,
            hasMoreBefore: Boolean(trimmed || swarmSnapshot.hasMoreBefore),
            oldestSeq: mergedMsgs[0]?.seq || swarmSnapshot.oldestSeq || 0,
            totalMessages: Math.max(incoming.totalMessages || 0, totalMerged),
          };
        } else {
          swarmSnapshot = incoming;
        }
        updateModalHeader();
        renderCurrentTab();
      } else {
        consecutiveFailures++;
        updateModalHeader();
      }
    } catch (err) {
      if (reqCascadeId === activeCascadeId) {
        consecutiveFailures++;
        updateModalHeader();
      }
      console.warn("[Swarm] Failed to fetch snapshot:", err);
    } finally {
      fetchingSnapshot = false;
    }
  }

  async function loadEarlierMessages() {
    if (!activeCascadeId || !swarmSnapshot || loadingEarlier || !swarmSnapshot.hasMoreBefore) return;
    const reqCascadeId = activeCascadeId;
    const oldest = swarmSnapshot.oldestSeq || (swarmSnapshot.messages?.[0]?.seq || 0);
    if (!oldest) return;
    loadingEarlier = true;
    renderCurrentTab();
    try {
      const params = new URLSearchParams({
        cascadeId: reqCascadeId,
        beforeSeq: String(oldest),
        limit: String(SWARM_PAGE_SIZE),
      });
      const res = await fetch(`/gateway/swarm?${params.toString()}`);
      if (reqCascadeId !== activeCascadeId || !swarmSnapshot) return;
      if (res.ok) {
        const older = await res.json();
        if (reqCascadeId !== activeCascadeId || !swarmSnapshot) return;
        const { messages: mergedMsgs, trimmed, totalMerged } = mergeSwarmMessages(older.messages, swarmSnapshot.messages);
        swarmSnapshot = {
          ...swarmSnapshot,
          messages: mergedMsgs,
          hasMoreBefore: Boolean(trimmed || older.hasMoreBefore),
          oldestSeq: mergedMsgs[0]?.seq || older.oldestSeq || 0,
          totalMessages: Math.max(older.totalMessages || 0, totalMerged),
        };
      }
    } catch (err) {
      console.warn("[Swarm] Failed to load earlier messages:", err);
    } finally {
      loadingEarlier = false;
      if (reqCascadeId === activeCascadeId) renderCurrentTab();
    }
  }

  function updateModalHeader() {
    if (!swarmSnapshot) return;
    const titleEl = document.getElementById("swarm-modal-title");
    const phaseEl = document.getElementById("swarm-phase-tag");
    const memberCountEl = document.getElementById("swarm-tab-member-count");

    if (titleEl) titleEl.textContent = swarmSnapshot.title || "蜂群协作";
    if (phaseEl) {
      if (consecutiveFailures >= 2) {
        phaseEl.textContent = typeof t === "function" ? t("重连中") : "重连中";
        phaseEl.style.color = "var(--ios-orange, #ff9f0a)";
      } else {
        const rawPhase = swarmSnapshot.brief?.phase || "执行中";
        phaseEl.textContent = typeof t === "function" ? t(rawPhase) : rawPhase;
        phaseEl.style.color = "";
      }
    }
    if (memberCountEl) {
      memberCountEl.textContent = swarmSnapshot.members?.length || 0;
    }
  }

  function renderCurrentTab() {
    const content = document.getElementById("swarm-modal-content");
    if (!content) return;
    if (!swarmSnapshot) {
      content.innerHTML = `<div class="swarm-loading">暂无活跃蜂群数据</div>`;
      updateBoardScrollBottomBtn();
      return;
    }

    switch (activeTab) {
      case "overview":
        renderOverviewTab(content);
        break;
      case "board":
        renderBoardTab(content);
        break;
      case "members":
        renderMembersTab(content);
        break;
      case "graph":
        renderGraphTab(content);
        break;
    }
    if (activeTab === "board") {
      requestAnimationFrame(updateBoardScrollBottomBtn);
    } else {
      updateBoardScrollBottomBtn();
    }
  }

  function renderOverviewTab(container) {
    const view = swarmSnapshot.view;
    let headlineHtml = view?.headline
      ? `<div class="swarm-headline-card"><h4>📌 当前要点</h4><p>${escapeHtml(view.headline)}</p></div>`
      : "";

    let attentionHtml = "";
    if (view?.attention && view.attention.length > 0) {
      attentionHtml = `
        <div class="swarm-attention-section">
          <h4>⚠️ 待处理事项 (${view.attention.length})</h4>
          <div class="swarm-attention-list">
            ${view.attention.map(att => `
              <div class="swarm-attention-item severity-${escapeHtml(att.severity || 'med')}">
                <div class="swarm-att-title"><strong>${escapeHtml(att.title)}</strong> <span class="swarm-att-kind">[${escapeHtml(att.kind)}]</span></div>
                ${att.why ? `<div class="swarm-att-why">${escapeHtml(att.why)}</div>` : ""}
              </div>
            `).join("")}
          </div>
        </div>
      `;
    }

    let workstreamsHtml = "";
    if (view?.workstreams && view.workstreams.length > 0) {
      workstreamsHtml = `
        <div class="swarm-workstreams-section">
          <h4>工作流推进 (${view.workstreams.length})</h4>
          <div class="swarm-workstreams-list">
            ${view.workstreams.map(ws => `
              <div class="swarm-ws-item state-${escapeHtml(ws.state || 'active')}">
                <div class="swarm-ws-header">
                  <span class="swarm-ws-title">${escapeHtml(ws.title)}</span>
                  <span class="swarm-ws-badge">${escapeHtml(ws.state)}</span>
                </div>
                ${ws.note ? `<div class="swarm-ws-note">${escapeHtml(ws.note)}</div>` : ""}
                ${ws.owners ? `<div class="swarm-ws-owners">负责人: ${escapeHtml(ws.owners.join(', '))}</div>` : ""}
              </div>
            `).join("")}
          </div>
        </div>
      `;
    }

    const prevInput = document.getElementById("swarm-feedback-input");
    const savedDraft = prevInput ? prevInput.value : "";
    const wasFocused = prevInput && document.activeElement === prevInput;
    const selStart = wasFocused && typeof prevInput.selectionStart === "number" ? prevInput.selectionStart : null;
    const selEnd = wasFocused && typeof prevInput.selectionEnd === "number" ? prevInput.selectionEnd : null;

    container.innerHTML = `
      <div class="swarm-overview-container">
        ${headlineHtml}
        ${attentionHtml}
        ${workstreamsHtml}
        <div class="swarm-feedback-box">
          <h4>向协调员 / Narrator 纠偏反馈</h4>
          <div class="swarm-feedback-input-row">
            <input type="text" id="swarm-feedback-input" placeholder="输入反馈（例如：先聚焦完成登录模块...）" />
            <button id="swarm-feedback-submit-btn">发送</button>
          </div>
        </div>
      </div>
    `;

    const sendBtn = document.getElementById("swarm-feedback-submit-btn");
    const inputEl = document.getElementById("swarm-feedback-input");
    if (inputEl && savedDraft) {
      inputEl.value = savedDraft;
    }
    if (inputEl && wasFocused) {
      inputEl.focus();
      if (selStart !== null && selEnd !== null) {
        try { inputEl.setSelectionRange(selStart, selEnd); } catch (_) {}
      }
    }
    if (sendBtn && inputEl) {
      sendBtn.onclick = async () => {
        const text = inputEl.value.trim();
        if (!text) return;
        sendBtn.disabled = true;
        sendBtn.textContent = "发送中...";
        try {
          const res = await fetch("/gateway/swarm/feedback", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              cascadeId: activeCascadeId,
              coordinatorId: swarmSnapshot.coordinatorId || swarmSnapshot.coordinatorID,
              feedback: text,
            }),
          });
          if (res.ok) {
            inputEl.value = "";
            window.showToast?.(typeof t === "function" ? t("已成功向协调员同步反馈！") : "已成功向协调员同步反馈！");
          } else {
            window.MgyDialog?.alert(typeof t === "function" ? t("发送失败，请稍后再试") : "发送失败，请稍后再试");
          }
        } catch (err) {
          window.MgyDialog?.alert(typeof t === "function" ? t("请求出错: " + err.message) : "请求出错: " + err.message);
        } finally {
          sendBtn.disabled = false;
          sendBtn.textContent = typeof t === "function" ? t("发送") : "发送";
        }
      };
    }
  }

  function extractBoardTargets(m) {
    const sender = String(m.agent || "").toLowerCase();
    const seen = new Set();
    const out = [];
    for (const target of (m.mentions || [])) {
      const key = String(target || "").toLowerCase();
      if (!key || key === sender || seen.has(key)) continue;
      seen.add(key);
      out.push(target);
    }
    return out;
  }

  function stripLeadingMentions(text) {
    const raw = String(text || "");
    const trimmed = raw.trim();
    if (!trimmed.startsWith("@")) return raw;
    const stripped = trimmed.replace(/^(?:\s*@[A-Za-z0-9_\-\.]+[,:]?)+\s*/, "");
    return stripped.trim() ? stripped : raw;
  }

  function highlightSwarmMentionsInHtml(html) {
    if (!html || !html.includes("@")) return html;
    const parts = html.split(/(<[^>]+>)/g);
    let skipDepth = 0;
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (i % 2 === 1) {
        const lower = part.toLowerCase();
        if (/^<(?:code|pre|a|script|style)\b/i.test(lower) && !/\/>$/.test(lower)) {
          skipDepth++;
        } else if (/^<\/(?:code|pre|a|script|style)\b/i.test(lower)) {
          skipDepth = Math.max(0, skipDepth - 1);
        }
        continue;
      }
      if (skipDepth > 0 || !part.includes("@")) continue;
      parts[i] = part.replace(/(^|[\s（(\[【>])@([a-zA-Z0-9_\-]+)/g, '$1<span class="swarm-mention-pill">@$2</span>');
    }
    return parts.join("");
  }

  function renderBoardMessageHtml(rawText) {
    const text = String(rawText || "");
    if (typeof getCachedMarkdown === "function") {
      return highlightSwarmMentionsInHtml(getCachedMarkdown(text));
    }
    if (typeof renderMarkdown === "function") {
      return highlightSwarmMentionsInHtml(renderMarkdown(text));
    }
    return highlightSwarmMentionsInHtml(escapeHtml(text).replace(/\n/g, "<br/>"));
  }

  function swarmBoardCacheKey(lang, text) {
    return `${lang}|${text}`;
  }

  function swarmBoardCacheSet(key, value) {
    if (swarmBoardTrCache.size >= SWARM_TR_CACHE_MAX) {
      const firstKey = swarmBoardTrCache.keys().next().value;
      if (firstKey !== undefined) swarmBoardTrCache.delete(firstKey);
    }
    swarmBoardTrCache.set(key, value);
  }

  function swarmBoardFailSet(key, until) {
    const now = Date.now();
    if (swarmBoardFailedUntil.has(key)) swarmBoardFailedUntil.delete(key);
    if (swarmBoardFailedUntil.size >= SWARM_TR_CACHE_MAX) {
      for (const [k, exp] of swarmBoardFailedUntil) {
        if (now >= exp) swarmBoardFailedUntil.delete(k);
        if (swarmBoardFailedUntil.size < SWARM_TR_CACHE_MAX) break;
      }
      while (swarmBoardFailedUntil.size >= SWARM_TR_CACHE_MAX) {
        const oldest = swarmBoardFailedUntil.keys().next().value;
        if (oldest === undefined) break;
        swarmBoardFailedUntil.delete(oldest);
      }
    }
    swarmBoardFailedUntil.set(key, until);
  }

  function buildWebSwarmMarkdownPlan(markdown) {
    const rawLines = String(markdown || "").replace(/\r\n/g, "\n").split("\n");
    const plans = [];
    const items = [];
    let inFence = false;
    let fenceMarker = "";
    const needsTr = (s) =>
      typeof window.AIAssist?.needsStepDetailTranslation === "function"
        ? window.AIAssist.needsStepDetailTranslation(s)
        : /[A-Za-z]{4,}/.test(s);

    for (let i = 0; i < rawLines.length; i++) {
      const line = rawLines[i];
      const trimmed = line.trim();
      if (trimmed.startsWith("```") || trimmed.startsWith("~~~")) {
        const marker = trimmed.startsWith("```") ? "```" : "~~~";
        if (!inFence) {
          inFence = true;
          fenceMarker = marker;
        } else if (trimmed.startsWith(fenceMarker)) {
          inFence = false;
          fenceMarker = "";
        }
        plans.push({ pass: true, line });
        continue;
      }
      if (inFence || !trimmed || /^([-*_]\s*){3,}$/.test(trimmed) || (trimmed.startsWith("|") && trimmed.endsWith("|"))) {
        plans.push({ pass: true, line });
        continue;
      }
      const m = line.match(/^(\s*(?:>\s*)*(?:#{1,6}\s+|[-*+]\s+(?:\[[ xX]\]\s+)?|\d+[.)]\s+)?)(.*)$/);
      const prefix = m ? m[1] : "";
      const core = (m ? m[2] : line).trim();
      if (core && needsTr(core)) {
        const id = `ln_${i}`;
        plans.push({ pass: false, prefix, id, original: line });
        items.push({ id, text: core });
      } else {
        plans.push({ pass: true, line });
      }
    }
    return { plans, items };
  }

  function applyWebSwarmMarkdownPlan(plans, resolved) {
    let any = false;
    const out = plans.map((p) => {
      if (p.pass) return p.line;
      const tr = (resolved[p.id] || "").trim();
      if (tr) {
        any = true;
        return p.prefix + tr;
      }
      return p.original;
    });
    return any ? out.join("\n") : null;
  }

  function applySwarmBoardTranslationDom(container, seq, assembled, lang) {
    const el = container?.querySelector?.(`.swarm-msg-text[data-swarm-seq="${seq}"]`);
    if (el && el.isConnected !== false) {
      el.innerHTML = renderBoardMessageHtml(assembled);
      el.setAttribute?.("data-swarm-tr-lang", lang);
    }
  }

  async function translateSwarmBoardMessagesAsync(container, pendingEntries) {
    if (!window.AIAssist?.isSwarmTranslateActive?.() || !pendingEntries.length) return;
    const lang = window.AIAssist.getTargetLangTag?.() || "";
    if (!lang) return;
    const reqCascadeId = activeCascadeId;
    if (!reqCascadeId) return;
    const targetEntries = pendingEntries.slice(-16);
    const seqsByKey = new Map();
    for (const entry of targetEntries) {
      const k = swarmBoardCacheKey(lang, entry.bodyText);
      let list = seqsByKey.get(k);
      if (!list) {
        list = [];
        seqsByKey.set(k, list);
      }
      list.push(entry.seq);
    }
    const now = Date.now();
    for (const entry of targetEntries) {
      if (reqCascadeId !== activeCascadeId || !window.AIAssist?.isSwarmTranslateActive?.()) break;
      const key = swarmBoardCacheKey(lang, entry.bodyText);
      if (swarmBoardTrCache.has(key)) {
        applySwarmBoardTranslationDom(container, entry.seq, swarmBoardTrCache.get(key), lang);
        continue;
      }
      if (swarmBoardTrInFlight.has(key)) continue;
      if (now < (swarmBoardFailedUntil.get(key) || 0)) continue;
      const { plans, items } = buildWebSwarmMarkdownPlan(entry.bodyText);
      if (!items.length) continue;
      swarmBoardTrInFlight.add(key);
      try {
        const resolved = {};
        for (let start = 0; start < items.length; start += 12) {
          if (reqCascadeId !== activeCascadeId || !window.AIAssist?.isSwarmTranslateActive?.()) break;
          const chunk = items.slice(start, start + 12);
          const resp = await fetch("/gateway/ai-assist/translate", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              items: chunk.map((it) => ({ id: it.id, kind: "swarm_board", text: it.text })),
              targetLang: lang,
              client: "web",
              sourceModule: "web.swarm_board",
              cascadeId: reqCascadeId,
            }),
          });
          if (reqCascadeId !== activeCascadeId) break;
          if (!resp.ok) break;
          const data = await resp.json().catch(() => null);
          if (reqCascadeId !== activeCascadeId) break;
          if (data && data.translations) {
            Object.assign(resolved, data.translations);
          }
        }
        const assembled = applyWebSwarmMarkdownPlan(plans, resolved);
        if (assembled) {
          swarmBoardCacheSet(key, assembled);
          swarmBoardFailedUntil.delete(key);
          if (reqCascadeId === activeCascadeId && window.AIAssist?.isSwarmTranslateActive?.()) {
            const matchedSeqs = seqsByKey.get(key) || [entry.seq];
            for (const seq of matchedSeqs) {
              applySwarmBoardTranslationDom(container, seq, assembled, lang);
            }
          }
        } else if (reqCascadeId === activeCascadeId) {
          swarmBoardFailSet(key, Date.now() + SWARM_TR_FAIL_BACKOFF_MS);
        }
      } catch (_) {
        if (reqCascadeId === activeCascadeId) {
          swarmBoardFailSet(key, Date.now() + SWARM_TR_FAIL_BACKOFF_MS);
        }
      } finally {
        swarmBoardTrInFlight.delete(key);
      }
    }
  }

  function renderBoardTab(container) {
    const msgs = swarmSnapshot.messages || [];
    if (msgs.length === 0) {
      container.innerHTML = `<div class="swarm-empty">消息板暂无内容</div>`;
      return;
    }

    const swarmTrOn = Boolean(window.AIAssist?.isSwarmTranslateActive?.());
    const targetLang = swarmTrOn ? (window.AIAssist?.getTargetLangTag?.() || "") : "";
    const boardSig = [
      activeCascadeId || "",
      swarmSnapshot.hasMoreBefore ? "1" : "0",
      loadingEarlier ? "1" : "0",
      swarmTrOn ? targetLang : "",
      msgs.map((m) => {
        const txt = String(m.text || "");
        return `${m.seq}:${txt.length}:${txt.slice(-12)}`;
      }).join("|"),
    ].join("\u001f");

    const existingBoard = container.querySelector?.(".swarm-board-container");
    if (existingBoard && existingBoard.getAttribute?.("data-board-sig") === boardSig) {
      if (swarmTrOn && targetLang) {
        const pendingRetry = [];
        for (const m of msgs) {
          const targets = extractBoardTargets(m);
          const bodyText = targets.length > 0 ? stripLeadingMentions(m.text || "") : (m.text || "");
          const key = swarmBoardCacheKey(targetLang, bodyText);
          if (swarmBoardTrCache.has(key)) {
            const el = container.querySelector?.(`.swarm-msg-text[data-swarm-seq="${m.seq}"]`);
            if (el && el.isConnected !== false && el.getAttribute?.("data-swarm-tr-lang") !== targetLang) {
              el.innerHTML = renderBoardMessageHtml(swarmBoardTrCache.get(key));
              el.setAttribute?.("data-swarm-tr-lang", targetLang);
            }
          } else {
            pendingRetry.push({ seq: m.seq, bodyText });
          }
        }
        if (pendingRetry.length > 0) {
          translateSwarmBoardMessagesAsync(container, pendingRetry);
        }
      }
      return;
    }

    const loadMoreHtml = swarmSnapshot.hasMoreBefore
      ? `<div style="text-align:center;padding:8px 0 12px;"><button id="swarm-load-earlier-btn" class="swarm-nudge-btn" ${loadingEarlier ? "disabled" : ""}>${loadingEarlier ? "正在加载更早消息..." : "加载更早消息"}</button></div>`
      : "";

    const pendingTranslate = [];

    container.innerHTML = `
      <div class="swarm-board-container" data-board-sig="${escapeHtml(boardSig)}">
        ${loadMoreHtml}
        ${msgs.map(m => {
          const targets = extractBoardTargets(m);
          const bodyText = targets.length > 0 ? stripLeadingMentions(m.text || "") : (m.text || "");
          let renderText = bodyText;
          let trLangAttr = "";
          if (swarmTrOn && targetLang) {
            const key = swarmBoardCacheKey(targetLang, bodyText);
            if (swarmBoardTrCache.has(key)) {
              renderText = swarmBoardTrCache.get(key);
              trLangAttr = ` data-swarm-tr-lang="${escapeHtml(targetLang)}"`;
            } else {
              pendingTranslate.push({ seq: m.seq, bodyText });
            }
          }
          const bodyHtml = renderBoardMessageHtml(renderText);
          const targetsHtml = targets.length > 0
            ? `<span class="swarm-msg-arrow">→</span><span class="swarm-msg-targets">${escapeHtml(targets.map(t => "@" + t).join(" "))}</span>`
            : "";
          return `
            <div class="swarm-board-msg">
              <div class="swarm-msg-meta">
                <span class="swarm-msg-agent">@${escapeHtml(m.agent)}</span>
                ${targetsHtml}
                <span class="swarm-msg-seq">#${m.seq}</span>
                <span class="swarm-msg-time">${m.time ? formatTime(m.time) : ""}</span>
              </div>
              <div class="swarm-msg-text swarm-markdown markdown-body" data-swarm-seq="${m.seq}"${trLangAttr}>${bodyHtml}</div>
            </div>
          `;
        }).join("")}
      </div>
    `;
    const earlierBtn = document.getElementById("swarm-load-earlier-btn");
    if (earlierBtn) {
      earlierBtn.onclick = () => loadEarlierMessages();
    }
    if (swarmTrOn && pendingTranslate.length > 0) {
      translateSwarmBoardMessagesAsync(container, pendingTranslate);
    }
  }

  function renderMembersTab(container) {
    const members = swarmSnapshot.members || [];
    if (members.length === 0) {
      container.innerHTML = `<div class="swarm-empty">暂无成员信息</div>`;
      return;
    }

    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const modelLbl = window.I18n?.pick
      ? window.I18n.pick("模型", "模型", "Model", "モデル", "Model", "Mô hình", "모델", "Modelo", "Модель", "Modelo", "Modell", "Modèle", "Model", "โมเดล", "Modello", "Model", "النموذج", "Модель", "מודל", "Model")
      : "模型";
    const activityLbl = window.I18n?.pick
      ? window.I18n.pick("动态", "動態", "Activity", "活動", "Etkinlik", "Hoạt động", "활동", "Atividade", "Активность", "Actividad", "Aktivität", "Activité", "Aktivitas", "กิจกรรม", "Attività", "Aktywność", "النشاط", "Активність", "פעילות", "Aktiviti")
      : "动态";
    const defaultLbl = tr("默认");
    const nudgeLbl = tr("⚡ 催促唤醒");
    const nudgedLbl = tr("已催促");
    const jumpLbl = tr("跳转查看");
    const currentTagLbl = tr("当前会话");

    container.innerHTML = `
      <div class="swarm-members-container">
        ${members.map(m => {
          const isError = m.status === "error" || m.status === "stuck";
          const statusClass = m.killed ? "status-killed" : isError ? "status-error" : (m.status === "working" ? "status-working" : "status-waiting");
          const statusLabel = m.killed ? "已终止" : isError ? "报错/卡住" : (m.status === "working" ? "工作中" : "空闲/等待");
          return `
            <div class="swarm-member-card ${m.isCurrent ? 'is-current' : ''}">
              <div class="swarm-member-header">
                <div class="swarm-member-name-row">
                  <span class="swarm-member-status-dot ${statusClass}"></span>
                  <strong>${escapeHtml(m.name)}</strong>
                  ${m.isCurrent ? `<span class="swarm-current-tag">${escapeHtml(currentTagLbl)}</span>` : ''}
                  <span class="swarm-role-tag">${escapeHtml(m.role || 'worker')}</span>
                </div>
                <div class="swarm-member-actions">
                  <button class="swarm-nudge-btn" data-worker="${escapeHtml(m.name)}" title="${escapeHtml(tr("催促 / 唤醒该智能体"))}">${escapeHtml(nudgeLbl)}</button>
                  ${(m.conversationId || m.conversationID) && !m.isCurrent ? `<button class="swarm-jump-btn" data-conv="${escapeHtml(m.conversationId || m.conversationID)}">${escapeHtml(jumpLbl)}</button>` : ''}
                </div>
              </div>
              <div class="swarm-member-body">
                <div class="swarm-member-model">${escapeHtml(modelLbl)}: <bdi dir="ltr">${escapeHtml(m.model || defaultLbl)}</bdi></div>
                ${m.lastActivity ? `<div class="swarm-member-activity">${escapeHtml(activityLbl)}: <bdi dir="auto">${escapeHtml(m.lastActivity)}</bdi></div>` : ''}
              </div>
            </div>
          `;
        }).join("")}
      </div>
    `;

    // Bind nudge buttons
    container.querySelectorAll(".swarm-nudge-btn").forEach(btn => {
      btn.onclick = async () => {
        const worker = btn.getAttribute("data-worker");
        btn.disabled = true;
        btn.textContent = nudgedLbl;
        try {
          await fetch("/gateway/swarm/nudge", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              cascadeId: activeCascadeId,
              coordinatorId: swarmSnapshot.coordinatorId || swarmSnapshot.coordinatorID,
              workerName: worker,
            }),
          });
        } catch (err) {
          console.warn("Nudge error:", err);
        } finally {
          setTimeout(() => {
            btn.disabled = false;
            btn.textContent = nudgeLbl;
          }, 3000);
        }
      };
    });

    // Bind jump buttons
    container.querySelectorAll(".swarm-jump-btn").forEach(btn => {
      btn.onclick = () => {
        const cid = btn.getAttribute("data-conv");
        if (cid) {
          toggleSwarmModal(false);
          if (typeof navigateTo === "function") {
            navigateTo("#c=" + cid);
          } else if (typeof window.selectCascadeConversation === "function") {
            window.selectCascadeConversation(cid);
          }
        }
      };
    });
  }

  let graphMode = "hive"; // "hive" | "mentions"
  let replayIndex = -1; // -1 = live (all messages)
  let replayPlaying = false;
  let replaySpeed = 1;
  let replayTimer = null;

  function stopReplayTimer() {
    if (replayTimer) {
      clearInterval(replayTimer);
      replayTimer = null;
    }
    replayPlaying = false;
  }

  function renderGraphTab(container) {
    const members = Array.isArray(swarmSnapshot?.members) ? swarmSnapshot.members : [];
    const msgs = Array.isArray(swarmSnapshot?.messages) ? swarmSnapshot.messages : [];
    const totalSteps = msgs.length;

    // Build node set combining roster members + any sender/target seen in messages
    const nodeMap = new Map();
    members.forEach((m) => {
      if (!m || !m.name) return;
      nodeMap.set(m.name, {
        name: m.name,
        role: m.role || "worker",
        status: m.killed ? "killed" : m.status || "waiting",
        isCoordinator: m.role === "coordinator" || m.name === "coordinator",
        isCurrent: Boolean(m.isCurrent),
        conversationId: m.conversationId || m.conversationID || "",
        msgCount: 0,
      });
    });

    const effectiveEnd = replayIndex >= 0 && replayIndex < totalSteps ? replayIndex + 1 : totalSteps;
    const visibleMsgs = msgs.slice(0, effectiveEnd);
    const activeMsg = replayIndex >= 0 && replayIndex < totalSteps ? msgs[replayIndex] : null;

    const edgeMap = new Map();
    const coordName =
      members.find((m) => m.role === "coordinator" || m.name === "coordinator")?.name ||
      members[0]?.name ||
      "coordinator";

    visibleMsgs.forEach((m) => {
      const from = m.agent || "unknown";
      if (!nodeMap.has(from)) {
        nodeMap.set(from, {
          name: from,
          role: from === coordName ? "coordinator" : "worker",
          status: "waiting",
          isCoordinator: from === coordName,
          isCurrent: false,
          conversationId: "",
          msgCount: 0,
        });
      }
      nodeMap.get(from).msgCount += 1;

      const targets = Array.isArray(m.mentions) && m.mentions.length ? m.mentions : [];
      targets.forEach((target) => {
        if (!target || target === from) return;
        if (!nodeMap.has(target)) {
          nodeMap.set(target, {
            name: target,
            role: "worker",
            status: "waiting",
            isCoordinator: false,
            isCurrent: false,
            conversationId: "",
            msgCount: 0,
          });
        }
        const key = `${from}::${target}`;
        edgeMap.set(key, (edgeMap.get(key) || 0) + 1);
      });
      if (graphMode === "hive" && targets.length === 0 && from !== coordName && nodeMap.has(coordName)) {
        const key = `${from}::${coordName}`;
        edgeMap.set(key, (edgeMap.get(key) || 0) + 1);
      }
    });

    const nodes = Array.from(nodeMap.values());
    const W = 520;
    const H = 310;
    const cx = W / 2;
    const cy = H / 2;
    const pos = new Map();

    if (graphMode === "hive" && nodes.length > 1) {
      const centerNode = nodes.find((n) => n.isCoordinator) || nodes[0];
      const satellites = nodes.filter((n) => n !== centerNode);
      pos.set(centerNode.name, { x: cx, y: cy });
      const rx = Math.min(185, 115 + satellites.length * 10);
      const ry = Math.min(98, 84 + satellites.length * 3);
      satellites.forEach((n, idx) => {
        const angle = (Math.PI * 2 * idx) / satellites.length - Math.PI / 2;
        pos.set(n.name, { x: cx + rx * Math.cos(angle), y: cy + ry * Math.sin(angle) });
      });
    } else {
      const r = nodes.length <= 2 ? 100 : 118;
      nodes.forEach((n, idx) => {
        const angle = (Math.PI * 2 * idx) / Math.max(1, nodes.length) - Math.PI / 2;
        pos.set(n.name, {
          x: nodes.length === 1 ? cx : cx + r * 1.35 * Math.cos(angle),
          y: nodes.length === 1 ? cy : cy + r * 0.88 * Math.sin(angle),
        });
      });
    }

    const activeFrom = activeMsg?.agent || "";
    const activeTargets = new Set(Array.isArray(activeMsg?.mentions) ? activeMsg.mentions : []);

    // Build SVG edges
    const edgesHtml = Array.from(edgeMap.entries())
      .map(([key, count]) => {
        const [from, to] = key.split("::");
        const p1 = pos.get(from);
        const p2 = pos.get(to);
        if (!p1 || !p2) return "";
        const dx = p2.x - p1.x;
        const dy = p2.y - p1.y;
        const dist = Math.hypot(dx, dy) || 1;
        const ux = dx / dist;
        const uy = dy / dist;
        const rStart = 24;
        const rEnd = 27;
        const x1 = p1.x + ux * rStart;
        const y1 = p1.y + uy * rStart;
        const x2 = p2.x - ux * rEnd;
        const y2 = p2.y - uy * rEnd;
        // Slight quadratic curve so bidirectional edges don't overlap
        const mx = (x1 + x2) / 2 - uy * 18;
        const my = (y1 + y2) / 2 + ux * 18;
        const isActiveEdge = activeMsg && activeFrom === from && (activeTargets.has(to) || (graphMode === "hive" && activeTargets.size === 0 && to === coordName));
        const strokeColor = isActiveEdge ? "#0A84FF" : "rgba(148,163,184,0.48)";
        const strokeW = isActiveEdge ? 2.8 : Math.min(2.6, 1.1 + count * 0.25);
        return `
          <path d="M ${x1.toFixed(1)} ${y1.toFixed(1)} Q ${mx.toFixed(1)} ${my.toFixed(1)} ${x2.toFixed(1)} ${y2.toFixed(1)}"
                fill="none" stroke="${strokeColor}" stroke-width="${strokeW.toFixed(1)}"
                marker-end="url(#${isActiveEdge ? "swarm-arrow-active" : "swarm-arrow"})" />
          <g transform="translate(${((x1 + 2 * mx + x2) / 4).toFixed(1)}, ${((y1 + 2 * my + y2) / 4).toFixed(1)})">
            <rect x="-11" y="-8" width="22" height="16" rx="8" fill="${isActiveEdge ? "#0A84FF" : "rgba(30,41,59,0.88)"}" stroke="${strokeColor}" stroke-width="1" />
            <text x="0" y="3.5" text-anchor="middle" font-size="10" font-weight="600" fill="#fff">${count}</text>
          </g>
        `;
      })
      .join("");

    const statusStroke = (st) =>
      st === "working" ? "#30D158" : (st === "error" || st === "stuck") ? "#FF453A" : st === "killed" ? "#64748B" : "#0A84FF";

    const nodesHtml = nodes
      .map((n) => {
        const p = pos.get(n.name) || { x: cx, y: cy };
        const isLit = activeMsg && (activeFrom === n.name || activeTargets.has(n.name));
        const ringColor = isLit ? "#FF9F0A" : statusStroke(n.status);
        const rad = n.isCoordinator ? 23 : 19;
        const shortName = n.name.length > 13 ? n.name.slice(0, 12) + "…" : n.name;
        const initials = n.isCoordinator ? "HQ" : n.name.slice(0, 2).toUpperCase();
        const labelAbove = !n.isCoordinator && p.y < cy - 50;
        const nameY = labelAbove ? -(rad + 22) : rad + 14;
        const countY = labelAbove ? -(rad + 10) : rad + 26;
        return `
          <g class="swarm-graph-node" data-conv="${escapeHtml(n.conversationId)}" data-name="${escapeHtml(n.name)}"
             transform="translate(${p.x.toFixed(1)}, ${p.y.toFixed(1)})" style="cursor:${n.conversationId ? "pointer" : "default"};">
            ${n.status === "working" || isLit ? `<circle r="${rad + 6}" fill="none" stroke="${ringColor}" stroke-width="1.5" opacity="0.45" />` : ""}
            <circle r="${rad}" fill="${n.isCoordinator ? "#0A84FF" : "#1E293B"}" stroke="${ringColor}" stroke-width="${isLit ? 3 : 2}" />
            <text x="0" y="4" text-anchor="middle" font-size="11" font-weight="700" fill="#F8FAFC">${escapeHtml(initials)}</text>
            <text x="0" y="${nameY}" text-anchor="middle" font-size="11" font-weight="600" fill="currentColor">${escapeHtml(shortName)}</text>
            <text x="0" y="${countY}" text-anchor="middle" font-size="9.5" opacity="0.65" fill="currentColor">${escapeHtml(typeof t === "function" ? t(`${n.msgCount} 条消息`) : `${n.msgCount} msg`)}</text>
          </g>
        `;
      })
      .join("");

    const tr = (s) => (typeof t === "function" ? t(s) : s);
    const replayLabel =
      replayIndex < 0
        ? tr(`实时全景 (${totalSteps}/${totalSteps})`)
        : tr(`回放步 ${replayIndex + 1} / ${totalSteps}`);
    const sliderVal = replayIndex < 0 ? totalSteps : replayIndex + 1;

    container.innerHTML = `
      <div class="swarm-graph-container">
        <div class="swarm-graph-toolbar">
          <div class="swarm-graph-seg" role="tablist">
            <button type="button" class="swarm-graph-seg-btn${graphMode === "hive" ? " active" : ""}" data-gmode="hive">${escapeHtml(tr("蜂巢总控"))}</button>
            <button type="button" class="swarm-graph-seg-btn${graphMode === "mentions" ? " active" : ""}" data-gmode="mentions">${escapeHtml(tr("提及拓扑"))}</button>
          </div>
          <span class="swarm-graph-stat">${escapeHtml(tr(`${nodes.length} 节点 · ${edgeMap.size} 链路`))}</span>
        </div>

        <div class="swarm-svg-stage">
          ${
            nodes.length > 0
              ? `<svg class="swarm-topology-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="xMidYMid meet">
                   <defs>
                     <marker id="swarm-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
                       <path d="M 0 1 L 10 5 L 0 9 z" fill="rgba(148,163,184,0.7)" />
                     </marker>
                     <marker id="swarm-arrow-active" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
                       <path d="M 0 1 L 10 5 L 0 9 z" fill="#0A84FF" />
                     </marker>
                   </defs>
                   ${edgesHtml}
                   ${nodesHtml}
                 </svg>`
              : `<div class="swarm-empty">${escapeHtml(tr("暂无蜂群拓扑节点"))}</div>`
          }
        </div>

        ${
          totalSteps > 0
            ? `<div class="swarm-replay-bar">
                 <div class="swarm-replay-controls">
                   <button type="button" class="swarm-replay-btn primary" id="swarm-replay-play">${escapeHtml(tr(replayPlaying ? "暂停" : "回放"))}</button>
                   <button type="button" class="swarm-replay-btn" id="swarm-replay-speed">${replaySpeed}x</button>
                   <button type="button" class="swarm-replay-btn" id="swarm-replay-live">${escapeHtml(tr(replayIndex < 0 ? "实时" : "回实时"))}</button>
                   <span class="swarm-replay-step-label">${escapeHtml(replayLabel)}</span>
                 </div>
                 <input type="range" id="swarm-replay-slider" class="swarm-replay-slider" min="1" max="${totalSteps}" value="${Math.max(1, sliderVal)}" />
                 ${
                   activeMsg
                     ? `<div class="swarm-replay-callout">
                          <div class="swarm-replay-callout-head">
                            <strong>${escapeHtml(activeMsg.agent || "Agent")}</strong>
                            ${activeMsg.mentions?.length ? `<span class="swarm-replay-mentions">→ @${escapeHtml(activeMsg.mentions.join(", @"))}</span>` : ""}
                            <span class="swarm-replay-time">${formatTime(activeMsg.timestamp || activeMsg.createdAt || "")}</span>
                          </div>
                          <div class="swarm-replay-callout-text">${escapeHtml(String(activeMsg.text || activeMsg.body || activeMsg.message || "").slice(0, 200))}</div>
                        </div>`
                     : ""
                 }
               </div>`
            : ""
        }

        <div class="swarm-edges-list" style="margin-top:10px;">
          ${
            edgeMap.size > 0
              ? Array.from(edgeMap.entries())
                  .sort((a, b) => b[1] - a[1])
                  .map(([key, count]) => {
                    const [from, to] = key.split("::");
                    return `<div class="swarm-edge-row">
                      <span class="swarm-edge-label">${escapeHtml(from)} → ${escapeHtml(to)}</span>
                      <span class="swarm-edge-count">${escapeHtml(tr(`${count} 次协作`))}</span>
                    </div>`;
                  })
                  .join("")
              : `<div class="swarm-empty">${escapeHtml(tr("暂无提及连线记录"))}</div>`
          }
        </div>
      </div>
    `;

    // Bind mode toggle
    container.querySelectorAll(".swarm-graph-seg-btn[data-gmode]").forEach((btn) => {
      btn.onclick = () => {
        graphMode = btn.getAttribute("data-gmode") || "hive";
        renderGraphTab(container);
      };
    });

    // Bind node click jump
    container.querySelectorAll(".swarm-graph-node[data-conv]").forEach((nodeEl) => {
      nodeEl.onclick = () => {
        const cid = nodeEl.getAttribute("data-conv");
        if (!cid) return;
        stopReplayTimer();
        toggleSwarmModal(false);
        if (typeof navigateTo === "function") navigateTo("#c=" + cid);
        else if (typeof window.selectCascadeConversation === "function") window.selectCascadeConversation(cid);
      };
    });

    // Bind timeline replay controls
    const playBtn = container.querySelector("#swarm-replay-play");
    const speedBtn = container.querySelector("#swarm-replay-speed");
    const liveBtn = container.querySelector("#swarm-replay-live");
    const slider = container.querySelector("#swarm-replay-slider");

    const startReplayLoop = () => {
      const intervalMs = Math.max(250, Math.round(1200 / replaySpeed));
      replayTimer = setInterval(() => {
        const modalEl = document.getElementById("swarm-modal");
        if (!replayPlaying || activeTab !== "graph" || !modalEl || modalEl.classList.contains("hidden")) {
          stopReplayTimer();
          return;
        }
        const currentTotal = swarmSnapshot?.messages?.length || 0;
        if (replayIndex + 1 >= currentTotal) {
          stopReplayTimer();
          renderGraphTab(container);
          return;
        }
        replayIndex += 1;
        renderGraphTab(container);
      }, intervalMs);
    };

    if (playBtn) {
      playBtn.onclick = () => {
        if (replayPlaying) {
          stopReplayTimer();
          renderGraphTab(container);
          return;
        }
        if (replayIndex < 0 || replayIndex >= totalSteps - 1) {
          replayIndex = 0;
        }
        stopReplayTimer();
        replayPlaying = true;
        renderGraphTab(container);
        startReplayLoop();
      };
    }

    if (speedBtn) {
      speedBtn.onclick = () => {
        replaySpeed = replaySpeed === 1 ? 2 : replaySpeed === 2 ? 4 : 1;
        if (replayPlaying) {
          stopReplayTimer();
          replayPlaying = true;
          startReplayLoop();
        }
        renderGraphTab(container);
      };
    }

    if (liveBtn) {
      liveBtn.onclick = () => {
        stopReplayTimer();
        replayIndex = -1;
        renderGraphTab(container);
      };
    }

    if (slider) {
      slider.oninput = () => {
        stopReplayTimer();
        const v = Number(slider.value) || 1;
        replayIndex = Math.max(0, Math.min(totalSteps - 1, v - 1));
        renderGraphTab(container);
      };
    }
  }

  function formatTime(isoStr) {
    try {
      const d = new Date(isoStr);
      if (isNaN(d.getTime())) return escapeHtml(String(isoStr || ""));
      const loc = window.I18n?.isAr?.() ? "ar-u-nu-latn" : (window.I18n?.isHe?.() ? "he-u-nu-latn" : []);
      return d.toLocaleTimeString(loc, { hour: '2-digit', minute: '2-digit', second: '2-digit' });
    } catch {
      return escapeHtml(String(isoStr || ""));
    }
  }

  function escapeHtml(str) {
    if (!str) return "";
    return String(str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#039;");
  }

  const pixelBeeCache = new Map();

  function shiftHue(h, target, amount) {
    const d = (((target - h + 540) % 360) + 360) % 360 - 180;
    return h + d * amount;
  }

  function hslToRGBA(rawH, rawS, rawL, a = 255) {
    const h = ((rawH % 360) + 360) % 360;
    const s = rawS / 100;
    const l = rawL / 100;
    const amp = s * Math.min(l, 1 - l);
    const comp = (n) => {
      const k = (n + h / 30) % 12;
      const v = l - amp * Math.max(-1, Math.min(k - 3, 9 - k, 1));
      return Math.max(0, Math.min(255, Math.round(v * 255)));
    };
    return [comp(0), comp(8), comp(4), a];
  }

  function drawQueenBeeFrame(ctx, offsetX, landed, frame) {
    const w = 22, h = 18;
    const img = ctx.createImageData(w, h);
    const data = img.data;
    const setPixel = (x, y, col) => {
      if (x < 0 || y < 0 || x >= w || y >= h) return;
      const idx = (y * w + x) * 4;
      const sa = col[3] / 255;
      if (col[3] === 255) {
        data[idx] = col[0];
        data[idx + 1] = col[1];
        data[idx + 2] = col[2];
        data[idx + 3] = 255;
      } else if (col[3] > 0) {
        const da = data[idx + 3] / 255;
        const outA = sa + da * (1 - sa);
        if (outA <= 0) return;
        data[idx] = Math.round((col[0] * sa + data[idx] * da * (1 - sa)) / outA);
        data[idx + 1] = Math.round((col[1] * sa + data[idx + 1] * da * (1 - sa)) / outA);
        data[idx + 2] = Math.round((col[2] * sa + data[idx + 2] * da * (1 - sa)) / outA);
        data[idx + 3] = Math.round(outA * 255);
      }
    };

    const hue = 46;
    const r = {
      spec: hslToRGBA(shiftHue(hue, 55, 0.28), 96, 90),
      hi: hslToRGBA(shiftHue(hue, 55, 0.18), 90, 74),
      mid: hslToRGBA(hue, 78, 60),
      sh: hslToRGBA(shiftHue(hue, 220, 0.22), 58, 44),
      ol: hslToRGBA(shiftHue(hue, 220, 0.35), 42, 19),
      skh: hslToRGBA(shiftHue(hue, 220, 0.15), 20, 30),
      sk: hslToRGBA(shiftHue(hue, 220, 0.30), 24, 18),
      skd: hslToRGBA(shiftHue(hue, 220, 0.45), 32, 10),
    };

    const cx = 11.0, cy = 10.5, rx = 7.3, ry = 4.8;
    const inside = (x, y) => {
      const nx = (x + 0.5 - cx) / rx;
      const ny = (y + 0.5 - cy) / ry;
      return nx * nx + ny * ny <= 1.0;
    };
    const lenL = Math.hypot(-0.42, -0.62, 0.66);
    const lx = -0.42 / lenL, ly = -0.62 / lenL, lz = 0.66 / lenL;
    const n4 = [[1, 0], [-1, 0], [0, 1], [0, -1]];
    const rows = (spec) => {
      const pts = [];
      for (const [rowY, x0, x1] of spec) {
        for (let x = x0; x <= x1; x++) pts.push([x, rowY]);
      }
      return pts;
    };
    const drawWing = (pts, glint) => {
      const set = new Set(pts.map(([x, y]) => `${x},${y}`));
      const edgeCol = [140, 160, 192, 230];
      const fillCol = [255, 255, 255, 184];
      for (const [x, y] of pts) {
        const isEdge = n4.some(([dx, dy]) => !set.has(`${x + dx},${y + dy}`));
        setPixel(x, y, isEdge ? edgeCol : fillCol);
      }
      if (glint) {
        const interior = pts
          .filter(([x, y]) => !n4.some(([dx, dy]) => !set.has(`${x + dx},${y + dy}`)))
          .sort((a, b) => a[1] - b[1] || a[0] - b[0]);
        if (interior.length) setPixel(interior[0][0], interior[0][1], [255, 255, 255, 255]);
      }
    };

    let backWing = null, frontWing;
    if (landed) {
      frontWing = rows([[5, 14, 17], [6, 13, 18]]);
    } else if (frame === 0) {
      backWing = rows([[1, 16, 17], [2, 16, 18], [3, 15, 18], [4, 15, 17], [5, 15, 16]]);
      frontWing = rows([[0, 13, 14], [1, 12, 15], [2, 11, 15], [3, 11, 14], [4, 11, 13], [5, 11, 12]]);
    } else {
      backWing = rows([[3, 16, 18], [4, 15, 19], [5, 16, 18]]);
      frontWing = rows([[3, 13, 16], [4, 12, 17], [5, 12, 17], [6, 13, 15]]);
    }
    if (backWing) drawWing(backWing, false);

    const stripe = (x, y) => {
      const ny = (y + 0.5 - cy) / ry;
      const u = x + 0.5 + 1.15 * ny * ny;
      return (u > 10.6 && u < 12.5) || (u > 14.3 && u < 16.1) || u > 17.9;
    };

    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        if (!inside(x, y)) continue;
        const nx = (x + 0.5 - cx) / rx;
        const ny = (y + 0.5 - cy) / ry;
        const nz = Math.sqrt(Math.max(0, 1 - Math.min(1, nx * nx + ny * ny)));
        const intensity = nx * lx + ny * ly + nz * lz;
        if (stripe(x, y)) {
          setPixel(x, y, intensity > 0.80 ? r.skh : intensity > 0.30 ? r.sk : r.skd);
        } else {
          setPixel(x, y, intensity > 0.965 ? r.spec : intensity > 0.78 ? r.hi : intensity > 0.26 ? r.mid : r.sh);
        }
      }
    }

    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        if (inside(x, y)) continue;
        const nbs = n4.filter(([dx, dy]) => inside(x + dx, y + dy));
        if (!nbs.length) continue;
        const nx = (x + 0.5 - cx) / rx;
        const ny = (y + 0.5 - cy) / ry;
        const n = Math.hypot(nx, ny);
        const d = (nx / n) * lx + (ny / n) * ly;
        const nextToStripe = nbs.some(([dx, dy]) => stripe(x + dx, y + dy));
        setPixel(x, y, d > 0.5 && !nextToStripe ? r.sh : r.ol);
      }
    }

    // Stinger, eyes, blush, queen crown
    setPixel(19, 10, r.ol);
    setPixel(20, 10, r.ol);
    setPixel(6, 9, [255, 255, 255, 255]);
    setPixel(7, 9, r.skd);
    setPixel(6, 10, r.skd);
    setPixel(7, 10, r.skd);
    setPixel(5, 11, [245, 132, 96, 140]);
    setPixel(4, 11, [245, 132, 96, 90]);

    const g1 = [247, 206, 91, 255], g2 = [255, 233, 166, 255], g3 = [201, 138, 43, 255], gem = [228, 100, 62, 255];
    for (const [cx2, cy2] of [[5, 5], [6, 5], [7, 5], [8, 5], [9, 5]]) setPixel(cx2, cy2, g1);
    setPixel(5, 4, g2);
    setPixel(7, 4, g2);
    setPixel(9, 4, g2);
    setPixel(7, 3, g2);
    setPixel(5, 5, g3);
    setPixel(9, 5, g3);
    setPixel(7, 5, gem);

    drawWing(frontWing, true);
    ctx.putImageData(img, offsetX, 0);
  }

  function getQueenBeeSpriteSheetURL(isWorking) {
    const key = isWorking ? "working" : "landed";
    if (pixelBeeCache.has(key)) return pixelBeeCache.get(key);
    if (typeof document === "undefined") return "";
    const canvas = document.createElement("canvas");
    canvas.width = isWorking ? 44 : 22;
    canvas.height = 18;
    const ctx = canvas.getContext("2d");
    if (!ctx) return "";
    if (isWorking) {
      drawQueenBeeFrame(ctx, 0, false, 0);
      drawQueenBeeFrame(ctx, 22, false, 1);
    } else {
      drawQueenBeeFrame(ctx, 0, true, 0);
    }
    const url = canvas.toDataURL("image/png");
    pixelBeeCache.set(key, url);
    return url;
  }

  function renderListBeeBadge(isWorking) {
    const url = getQueenBeeSpriteSheetURL(Boolean(isWorking));
    if (!url) return "";
    const label = typeof t === "function" ? t("蜂群会话") : "蜂群会话";
    return `<span class="conv-swarm-bee${isWorking ? " is-working" : ""}" style="background-image:url('${url}')" title="${escapeHtml(label)}" aria-label="${escapeHtml(label)}"></span>`;
  }

  function onTranslatePrefChanged() {
    lastETag = "";
    const modal = document.getElementById("swarm-modal");
    if (modal && !modal.classList.contains("hidden")) {
      fetchSnapshot(false);
    }
  }

  return {
    init,
    sync,
    reset,
    toggleSwarmModal,
    renderListBeeBadge,
    getQueenBeeSpriteURL: (isWorking = false) => getQueenBeeSpriteSheetURL(Boolean(isWorking)),
    onTranslatePrefChanged,
    getBrief: () => (swarmBrief && swarmBrief.active ? { ...swarmBrief } : null),
    isActive: () => Boolean(swarmBrief && swarmBrief.active),
    isBannerVisible: () => Boolean(swarmBrief && swarmBrief.active && !isBannerHiddenFor(activeCascadeId, swarmBrief)),
    toggleBannerVisible: (showToastOnHide = false) => {
      if (!activeCascadeId || !swarmBrief || !swarmBrief.active) return false;
      const currentlyHidden = isBannerHiddenFor(activeCascadeId, swarmBrief);
      setBannerHidden(activeCascadeId, swarmBrief, !currentlyHidden, showToastOnHide);
      return currentlyHidden;
    },
  };
})();

if (typeof window !== "undefined") {
  window.SwarmManager = SwarmManager;
}

// Auto-initialize when DOM ready
if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", SwarmManager.init);
} else {
  SwarmManager.init();
}
