// Shared Turn Navigator Pill + AI Chapter Outline Drawer for Built-in Web PWA
// Powered by stream `turnOutline` + POST /gateway/cascade/chapters.
(() => {
  if (window.MgyTurnOutline) return;

  const _t = (s) => (typeof window.t === "function" ? window.t(s) : s);
  const _esc = (s) =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  const state = {
    cascadeId: "",
    turns: [],
    turnIdxByStep: new Map(), // stepIndex -> turnIdx (O(1) lookup)
    currentTurnIndex: 0, // 0-based
    chaptersByCascade: new Map(), // cascadeId -> { sig, chapters: [...] }
    chaptersInFlight: new Map(), // cascadeId -> sig
    filterText: "",
    scrollBound: false,
    langBound: false,
    styleInjected: false,
  };

  function ensureStyles() {
    if (state.styleInjected || document.getElementById("mgy-turn-outline-style")) {
      state.styleInjected = true;
      return;
    }
    const st = document.createElement("style");
    st.id = "mgy-turn-outline-style";
    st.textContent = `
      .turn-outline-capsule {
        display: inline-flex; align-items: center; gap: 4px;
        height: 22px; padding: 0 8px; border-radius: 999px;
        border: 0.5px solid var(--ios-separator-subtle, rgba(128,128,128,0.28));
        background: var(--ios-fill, rgba(120,120,128,0.18));
        color: var(--ios-secondary-label, #8e8e93);
        font-size: 11px; font-weight: 600; font-variant-numeric: tabular-nums;
        cursor: pointer; pointer-events: auto; flex-shrink: 0;
        transition: background-color .15s ease, color .15s ease;
      }
      .turn-outline-capsule:hover { color: var(--ios-label, #fff); }
      .turn-outline-capsule.hidden { display: none !important; }
      .mgy-outline-sheet-body {
        display: flex; flex-direction: column; gap: 10px;
        padding: 12px 16px calc(18px + env(safe-area-inset-bottom, 0px));
        overflow-y: auto; max-height: 74dvh;
      }
      .mgy-outline-toolbar { display: flex; align-items: center; gap: 8px; }
      .mgy-outline-search {
        flex: 1 1 auto; min-width: 0; padding: 8px 11px; border-radius: 10px; font-size: 13.5px;
        background: var(--ios-tertiary-bg, #2c2c2e); color: var(--ios-label, #fff);
        border: 0.5px solid var(--ios-separator-subtle, rgba(128,128,128,0.25)); outline: none;
      }
      .mgy-outline-toolbar .p3-mini-btn {
        white-space: nowrap; flex-shrink: 0;
      }
      .mgy-outline-chapter {
        border: 0.5px solid var(--ios-separator-subtle, rgba(128,128,128,0.24));
        border-radius: 12px; overflow: hidden;
        background: var(--ios-secondary-bg, #1c1c1e);
      }
      .mgy-outline-chapter-head {
        display: flex; align-items: center; justify-content: space-between; gap: 8px;
        padding: 9px 12px; font-size: 12.5px; font-weight: 600;
        color: var(--ios-indigo, #5e5ce6);
        background: rgba(94, 92, 230, 0.08); cursor: pointer;
      }
      .mgy-outline-turn {
        display: flex; align-items: flex-start; gap: 10px; width: 100%;
        padding: 10px 12px; border: none; border-top: 0.5px solid var(--ios-separator-subtle, rgba(128,128,128,0.18));
        background: transparent; color: var(--ios-label, #fff); text-align: left; cursor: pointer;
      }
      .mgy-outline-turn:first-child { border-top: none; }
      .mgy-outline-turn:active, .mgy-outline-turn.active { background: var(--ios-fill, rgba(120,120,128,0.16)); }
      .mgy-outline-num {
        flex-shrink: 0; min-width: 24px; height: 20px; padding: 0 6px; border-radius: 6px;
        background: var(--ios-fill, rgba(120,120,128,0.2)); color: var(--ios-secondary-label, #8e8e93);
        font-size: 11px; font-weight: 600; font-variant-numeric: tabular-nums;
        display: inline-flex; align-items: center; justify-content: center; margin-top: 1px;
      }
      .mgy-outline-turn.active .mgy-outline-num { background: var(--ios-indigo, #5e5ce6); color: #fff; }
      .mgy-outline-turn-main { flex: 1; min-width: 0; }
      .mgy-outline-turn-text {
        font-size: 13.5px; line-height: 1.4;
        display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden;
      }
      .mgy-outline-turn-meta { font-size: 11px; color: var(--ios-secondary-label, #8e8e93); margin-top: 3px; display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
      .mgy-outline-turn-time { margin-left: auto; font-variant-numeric: tabular-nums; color: var(--ios-tertiary-label, rgba(142,142,147,0.85)); }
      .mgy-turn-landed-highlight {
        outline: 2px solid var(--ios-indigo, #5e5ce6);
        outline-offset: 4px;
        border-radius: 16px;
        transition: outline-color 0.8s ease;
      }
    `;
    document.head.appendChild(st);
    state.styleInjected = true;
  }

  function normalizeTurns(rawOutline) {
    if (!rawOutline) return [];
    const arr = Array.isArray(rawOutline)
      ? rawOutline
      : (Array.isArray(rawOutline.turns) ? rawOutline.turns : []);
    return arr.map((item, idx) => ({
      turnNumber: Number(item.turnNumber || item.turn_number || item.turnIndex || idx + 1),
      stepIndex: Number(item.stepIndex ?? item.step_index ?? item.startStepIndex ?? -1),
      prompt: String(item.prompt || item.promptSummary || item.summary || item.title || item.userText || "").trim() || `Turn #${idx + 1}`,
      model: String(item.model || item.modelName || "").trim(),
      toolCount: Number(item.toolCount || item.tool_count || item.totalTools || 0),
      timestamp: String(item.timestamp || item.createdAt || item.created_at || "").trim(),
    }));
  }

  function updatePill() {
    ensureStyles();
    const btn = document.getElementById("chat-turn-outline-btn");
    if (!btn) return;
    const total = state.turns.length;
    if (total < 2 || !state.cascadeId) {
      btn.classList.add("hidden");
      return;
    }
    const cur = Math.max(1, Math.min(total, state.currentTurnIndex + 1));
    const txt = document.getElementById("chat-turn-outline-text");
    if (txt) txt.textContent = `${cur}/${total}`;
    btn.classList.remove("hidden");
  }

  function rebuildStepIndexMap() {
    state.turnIdxByStep.clear();
    for (let i = 0; i < state.turns.length; i++) {
      const si = state.turns[i].stepIndex;
      if (Number.isFinite(si) && si >= 0) {
        state.turnIdxByStep.set(si, i);
      }
    }
  }

  function syncFromVisibleUserRow(rowEl, fallbackIdx = 0) {
    if (state.turns.length < 2) return;
    let turnIdx = fallbackIdx;
    const rawStep = rowEl?.getAttribute?.("data-step-index");
    if (rawStep !== null && rawStep !== undefined && rawStep !== "") {
      const matchedStep = Number(rawStep);
      if (Number.isFinite(matchedStep) && matchedStep >= 0 && state.turnIdxByStep.has(matchedStep)) {
        turnIdx = state.turnIdxByStep.get(matchedStep);
      }
    }
    const clamped = Math.max(0, Math.min(state.turns.length - 1, turnIdx));
    if (clamped !== state.currentTurnIndex) {
      state.currentTurnIndex = clamped;
      updatePill();
    }
  }

  function findVisibleRowIndexBinary(rows, viewTop) {
    let lo = 0;
    let hi = rows.length - 1;
    let activeIdx = 0;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      if (rows[mid].offsetTop <= viewTop) {
        activeIdx = mid;
        lo = mid + 1;
      } else {
        hi = mid - 1;
      }
    }
    return activeIdx;
  }

  function bindScrollTracking() {
    if (state.scrollBound) return;
    const streamEl = document.getElementById("messages-stream");
    if (!streamEl) return;
    // When chat.js owns the unified #messages-stream scroll rAF loop, skip attaching a duplicate listener.
    if (streamEl.dataset.turnOutlineDrivenByChat === "1") {
      state.scrollBound = true;
      return;
    }
    state.scrollBound = true;
    let rafId = 0;
    streamEl.addEventListener("scroll", () => {
      if (streamEl.dataset.turnOutlineDrivenByChat === "1") return;
      if (rafId || state.turns.length < 2) return;
      rafId = requestAnimationFrame(() => {
        rafId = 0;
        if (streamEl.dataset.turnOutlineDrivenByChat === "1") return;
        const rows = streamEl.querySelectorAll(".message-row.user");
        if (!rows.length) return;
        const viewTop = streamEl.scrollTop + 96;
        const activeIdx = findVisibleRowIndexBinary(rows, viewTop);
        syncFromVisibleUserRow(rows[activeIdx], activeIdx);
      });
    }, { passive: true });
  }

  function update(cascadeId, rawOutline) {
    if (!cascadeId) {
      reset();
      return;
    }
    const turns = normalizeTurns(rawOutline);
    const switched = state.cascadeId !== cascadeId;
    state.cascadeId = cascadeId;
    if (turns.length > 0 || switched) {
      state.turns = turns;
      rebuildStepIndexMap();
      if (switched) {
        state.currentTurnIndex = Math.max(0, turns.length - 1);
      }
    }
    bindScrollTracking();
    updatePill();
  }

  function reset(clearCaches = false) {
    state.cascadeId = "";
    state.turns = [];
    state.turnIdxByStep.clear();
    state.currentTurnIndex = 0;
    if (clearCaches) {
      state.chaptersByCascade.clear();
      state.chaptersInFlight.clear();
    }
    updatePill();
  }

  async function ensureChapters() {
    const targetCid = state.cascadeId;
    if (!targetCid || state.turns.length < 3) return [];
    const sig = `${targetCid}:${state.turns.length}`;
    const cached = state.chaptersByCascade.get(targetCid);
    if (cached && cached.sig === sig) return cached.chapters;
    if (state.chaptersInFlight.get(targetCid) === sig) return cached?.chapters || [];
    state.chaptersInFlight.set(targetCid, sig);
    try {
      const turnsSnapshot = state.turns.slice();
      const chunkSize = turnsSnapshot.length >= 12 ? 5 : 3;
      const ranges = [];
      for (let i = 0; i < turnsSnapshot.length; i += chunkSize) {
        const slice = turnsSnapshot.slice(i, i + chunkSize);
        const startStep = slice[0].stepIndex;
        const endStep = slice[slice.length - 1].stepIndex;
        if (startStep >= 0 && endStep >= 0) {
          ranges.push({ startStepIndex: startStep, endStepIndex: endStep, startTurn: i + 1, endTurn: i + slice.length });
        }
      }
      if (!ranges.length) return [];
      const res = await fetch("/gateway/cascade/chapters", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          cascadeId: targetCid,
          ranges: ranges.map((r) => ({ startStepIndex: r.startStepIndex, endStepIndex: r.endStepIndex })),
        }),
      });
      if (!res.ok) return [];
      const data = await res.json().catch(() => ({}));
      const rawChapters = Array.isArray(data.chapters) ? data.chapters : (Array.isArray(data.titles) ? data.titles : []);
      const chapters = ranges.map((r, idx) => {
        const ch = rawChapters[idx];
        const title = typeof ch === "string" ? ch : (ch?.title || ch?.chapterTitle || "");
        return { ...r, title: String(title || "").trim() };
      }).filter((c) => c.title);
      if (state.chaptersByCascade.has(targetCid)) state.chaptersByCascade.delete(targetCid);
      state.chaptersByCascade.set(targetCid, { sig, chapters });
      if (state.chaptersByCascade.size > 32) {
        const oldestKey = state.chaptersByCascade.keys().next().value;
        if (oldestKey && oldestKey !== targetCid) state.chaptersByCascade.delete(oldestKey);
      }
      return state.cascadeId === targetCid ? chapters : [];
    } catch (_) {
      return [];
    } finally {
      if (state.chaptersInFlight.get(targetCid) === sig) {
        state.chaptersInFlight.delete(targetCid);
      }
    }
  }

  function jumpToTurn(turn) {
    const streamEl = document.getElementById("messages-stream");
    if (!streamEl) return;
    let target = null;
    if (turn.stepIndex >= 0) {
      target = streamEl.querySelector(`.message-row[data-step-index="${turn.stepIndex}"]`);
    }
    if (!target) {
      const userRows = streamEl.querySelectorAll(".message-row.user");
      const fallbackIdx = Math.max(0, Math.min(userRows.length - 1, (turn.turnNumber || 1) - 1));
      target = userRows[fallbackIdx] || null;
    }
    if (target) {
      if (typeof interruptAutoFollow === "function") {
        interruptAutoFollow(streamEl);
      }
      if (typeof markProgrammaticStreamScroll === "function") {
        markProgrammaticStreamScroll(450);
      }
      target.scrollIntoView({ behavior: "smooth", block: "start" });
      target.classList.add("mgy-turn-landed-highlight");
      setTimeout(() => target.classList.remove("mgy-turn-landed-highlight"), 1400);
      setTimeout(() => {
        if (typeof scheduleLiveChatBookmarkCapture === "function" && typeof activeCascadeId !== "undefined" && activeCascadeId) {
          scheduleLiveChatBookmarkCapture(activeCascadeId);
        }
      }, 500);
      state.currentTurnIndex = Math.max(0, (turn.turnNumber || 1) - 1);
      updatePill();
    } else {
      window.showToast?.(_t("该轮次位于更早的历史记录中，请向上滚动加载更多"));
    }
  }

  function updateSheetChromeLocale(overlay) {
    const el = overlay || document.getElementById("sheet-turn-outline");
    if (!el) return;
    const titleEl = el.querySelector?.(".sheet-title");
    if (titleEl) titleEl.textContent = _t("对话大纲");
    const closeBtn = el.querySelector?.("#btn-turn-outline-close");
    if (closeBtn) {
      const closeLabel = _t("关闭");
      closeBtn.setAttribute?.("aria-label", closeLabel);
      closeBtn.setAttribute?.("title", closeLabel);
    }
    const filterEl = el.querySelector?.("#mgy-outline-filter");
    if (filterEl) {
      const ph = _t("搜索提问或章节…");
      filterEl.placeholder = ph;
      filterEl.setAttribute?.("placeholder", ph);
    }
    const topBtn = el.querySelector?.("#btn-outline-top");
    if (topBtn) topBtn.textContent = _t("顶部");
    const bottomBtn = el.querySelector?.("#btn-outline-bottom");
    if (bottomBtn) bottomBtn.textContent = _t("底部");
  }

  function handleLanguageChange() {
    const overlay = document.getElementById("sheet-turn-outline");
    if (!overlay) return;
    updateSheetChromeLocale(overlay);
    renderSheetList();
  }

  function openSheet() {
    ensureStyles();
    if (!state.turns.length) return;
    let overlay = document.getElementById("sheet-turn-outline");
    if (!overlay) {
      overlay = document.createElement("div");
      overlay.id = "sheet-turn-outline";
      overlay.className = "ios-sheet-overlay hidden";
      overlay.setAttribute("role", "dialog");
      overlay.setAttribute("aria-modal", "true");
      overlay.innerHTML = `
        <div class="ios-sheet-card">
          <div class="sheet-grabber"></div>
          <div class="sheet-header">
            <h3 class="sheet-title" data-i18n-skip="1">${_esc(_t("对话大纲"))}</h3>
            <button type="button" class="sheet-header-btn" id="btn-turn-outline-close" data-i18n-skip="1" title="${_esc(_t("关闭"))}" aria-label="${_esc(_t("关闭"))}">✕</button>
          </div>
          <div class="mgy-outline-sheet-body">
            <div class="mgy-outline-toolbar">
              <input type="search" id="mgy-outline-filter" class="mgy-outline-search" data-i18n-skip="1" placeholder="${_esc(_t("搜索提问或章节…"))}" autocomplete="off" />
              <button type="button" class="p3-mini-btn" id="btn-outline-top" data-i18n-skip="1">${_esc(_t("顶部"))}</button>
              <button type="button" class="p3-mini-btn" id="btn-outline-bottom" data-i18n-skip="1">${_esc(_t("底部"))}</button>
            </div>
            <div id="mgy-outline-list" style="display:flex;flex-direction:column;gap:8px;"></div>
          </div>
        </div>`;
      document.body.appendChild(overlay);
      overlay.addEventListener("click", (e) => { if (e.target === overlay) closeSheet(); });
      overlay.querySelector("#btn-turn-outline-close")?.addEventListener("click", closeSheet);
      overlay.querySelector("#mgy-outline-filter")?.addEventListener("input", (e) => {
        state.filterText = String(e.target.value || "").trim().toLowerCase();
        state.snapBottomOnRender = false;
        renderSheetList();
      });
      const sheetBody = overlay.querySelector(".mgy-outline-sheet-body");
      if (sheetBody) {
        sheetBody.addEventListener("wheel", () => { state.snapBottomOnRender = false; }, { passive: true });
        sheetBody.addEventListener("touchstart", () => { state.snapBottomOnRender = false; }, { passive: true });
      }
      overlay.querySelector("#btn-outline-top")?.addEventListener("click", () => {
        const s = document.getElementById("messages-stream");
        if (s) s.scrollTo({ top: 0, behavior: "smooth" });
        closeSheet();
      });
      overlay.querySelector("#btn-outline-bottom")?.addEventListener("click", () => {
        const s = document.getElementById("messages-stream");
        if (s) s.scrollTo({ top: s.scrollHeight, behavior: "smooth" });
        closeSheet();
      });
    }
    updateSheetChromeLocale(overlay);
    state.filterText = "";
    state.snapBottomOnRender = true;
    const inp = overlay.querySelector("#mgy-outline-filter");
    if (inp) inp.value = "";
    overlay.classList.remove("hidden");
    renderSheetList();
    ensureChapters().then((chs) => {
      if (chs && chs.length > 0 && !overlay.classList.contains("hidden")) {
        renderSheetList();
      }
    });
  }

  function closeSheet() {
    document.getElementById("sheet-turn-outline")?.classList.add("hidden");
  }

  function formatTurnTimestamp(iso) {
    if (!iso) return "";
    if (window.MgyMessageTime && typeof window.MgyMessageTime.outlineLabel === "function") {
      return window.MgyMessageTime.outlineLabel(iso);
    }
    const ms = Date.parse(iso);
    if (!Number.isFinite(ms) || ms <= 0) return "";
    const d = new Date(ms);
    const now = new Date();
    const pad2 = (n) => String(n).padStart(2, "0");
    const hm = `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
    const sameDay = (a, b) => a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
    if (sameDay(d, now)) return hm;
    const y = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    if (sameDay(d, y)) return `${_t("昨天")} ${hm}`;
    const mmdd = `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
    return d.getFullYear() === now.getFullYear() ? `${mmdd} ${hm}` : `${d.getFullYear()}-${mmdd}`;
  }

  function renderTurnRowHtml(turn, isActive) {
    const meta = [];
    if (turn.model) meta.push(`<span>${_esc(turn.model)}</span>`);
    if (turn.toolCount > 0) meta.push(`<span data-i18n-skip="1">${turn.toolCount} ${_esc(_t("次工具"))}</span>`);
    const timeLabel = formatTurnTimestamp(turn.timestamp);
    if (timeLabel) meta.push(`<span class="mgy-outline-turn-time" data-i18n-skip="1">${_esc(timeLabel)}</span>`);
    return `
      <button type="button" class="mgy-outline-turn${isActive ? " active" : ""}" data-outline-turn="${turn.turnNumber}">
        <span class="mgy-outline-num">${turn.turnNumber}</span>
        <span class="mgy-outline-turn-main">
          <span class="mgy-outline-turn-text">${_esc(turn.prompt)}</span>
          ${meta.length ? `<span class="mgy-outline-turn-meta">${meta.join("")}</span>` : ""}
        </span>
      </button>
    `;
  }

  function renderSheetList() {
    const listEl = document.getElementById("mgy-outline-list");
    if (!listEl) return;
    const q = state.filterText;
    const cached = state.chaptersByCascade.get(state.cascadeId);
    const chapters = (cached && Array.isArray(cached.chapters)) ? cached.chapters : [];

    if (chapters.length > 0 && !q) {
      listEl.innerHTML = chapters.map((ch) => {
        const groupTurns = state.turns.filter((t) => t.turnNumber >= ch.startTurn && t.turnNumber <= ch.endTurn);
        if (!groupTurns.length) return "";
        return `
          <div class="mgy-outline-chapter">
            <div class="mgy-outline-chapter-head">
              <span>${_esc(ch.title)}</span>
              <span style="font-size:11px;opacity:.75;">#${ch.startTurn}–${ch.endTurn}</span>
            </div>
            <div>${groupTurns.map((t) => renderTurnRowHtml(t, t.turnNumber - 1 === state.currentTurnIndex)).join("")}</div>
          </div>`;
      }).join("");
    } else {
      const filtered = state.turns.filter((t) => !q || t.prompt.toLowerCase().includes(q) || String(t.turnNumber).includes(q));
      if (!filtered.length) {
        listEl.innerHTML = `<div class="p3-empty" data-i18n-skip="1">${_esc(_t("无匹配轮次"))}</div>`;
        return;
      }
      listEl.innerHTML = `<div class="mgy-outline-chapter">${filtered.map((t) => renderTurnRowHtml(t, t.turnNumber - 1 === state.currentTurnIndex)).join("")}</div>`;
    }

    listEl.querySelectorAll("[data-outline-turn]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const num = Number(btn.getAttribute("data-outline-turn"));
        const turn = state.turns.find((t) => t.turnNumber === num);
        closeSheet();
        if (turn) jumpToTurn(turn);
      });
    });

    if (state.snapBottomOnRender && !q) {
      const sheetBody = document.querySelector("#sheet-turn-outline .mgy-outline-sheet-body");
      if (sheetBody) {
        sheetBody.scrollTop = sheetBody.scrollHeight;
        requestAnimationFrame(() => {
          if (state.snapBottomOnRender && !state.filterText) {
            sheetBody.scrollTop = sheetBody.scrollHeight;
          }
        });
      }
    }
  }

  function init() {
    document.getElementById("chat-turn-outline-btn")?.addEventListener("click", (e) => {
      e.stopPropagation();
      openSheet();
    });
    if (!state.langBound && typeof window !== "undefined" && typeof window.addEventListener === "function") {
      state.langBound = true;
      window.addEventListener("mgy:languagechange", handleLanguageChange);
    }
  }

  function getTurnNumberForStep(cascadeId, stepIndex) {
    if (!cascadeId || state.cascadeId !== cascadeId) return 0;
    const si = Number(stepIndex);
    if (!Number.isFinite(si) || si < 0) return 0;
    if (state.turnIdxByStep.has(si)) {
      const turn = state.turns[state.turnIdxByStep.get(si)];
      if (turn && turn.turnNumber > 0) return turn.turnNumber;
    }
    return 0;
  }

  window.MgyTurnOutline = { init, update, reset, syncFromVisibleUserRow, getTurnNumberForStep, open: openSheet, openSheet, closeSheet };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
