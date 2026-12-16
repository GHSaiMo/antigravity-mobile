  // ---- Lexical Composer & Direct Cascade Message Helpers ----

  function findComposerEditor() {
    const comp =
      document.getElementById("antigravity.agentSidePanelInputBox") ||
      document.querySelector('[data-testid="agent-input-box"]') ||
      document.querySelector('[data-testid="chat-composer"]');
    if (!comp) return null;
    return comp.querySelector('[contenteditable="true"]');
  }

  async function sendCascadeDirectText(cascadeId, text) {
    if (!cascadeId || !text) return false;
    const msgId = (typeof crypto !== "undefined" && crypto.randomUUID)
      ? crypto.randomUUID()
      : ("mgy-" + Date.now() + "-" + Math.random().toString(36).slice(2, 10));
    try {
      const res = await fetch("/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", {
        method: "POST",
        credentials: "same-origin",
        headers: {
          "Content-Type": "application/json",
          "Connect-Protocol-Version": "1",
          "X-Client-Message-Id": msgId
        },
        body: JSON.stringify({
          cascadeId: cascadeId,
          items: [{ text: text }]
        })
      });
      return res.ok;
    } catch (_) {
      return false;
    }
  }

  function fillComposerText(text, autoSend) {
    const cid = getActiveCascadeId();
    if (autoSend && cid) {
      sendCascadeDirectText(cid, text).then((ok) => {
        if (ok) {
          setTimeout(() => fetchActiveSessionMeta(true), 350);
        }
      });
      return true;
    }
    const editor = findComposerEditor();
    if (!editor) return false;
    editor.focus();
    try {
      const sel = window.getSelection();
      if (sel) {
        const range = document.createRange();
        range.selectNodeContents(editor);
        sel.removeAllRanges();
        sel.addRange(range);
      }
      let ok = false;
      try {
        ok = document.execCommand("insertText", false, text);
      } catch (_) {}
      if (!ok || (editor.textContent || "").trim() !== text.trim()) {
        const dt = new DataTransfer();
        dt.setData("text/plain", text);
        const pasteEv = new ClipboardEvent("paste", {
          clipboardData: dt,
          bubbles: true,
          cancelable: true
        });
        editor.dispatchEvent(pasteEv);
      }
    } catch (_) {}

    if (autoSend) {
      setTimeout(() => {
        const sendBtn =
          document.querySelector('[data-testid="chat-composer-send"]') ||
          document.querySelector('[data-testid="chat-composer-send-wrapper"] button');
        if (sendBtn && !sendBtn.disabled) {
          sendBtn.click();
        }
      }, 90);
    }
    return true;
  }

  // ---- Per-Conversation Live Session Metadata (/gateway/cascade/messages?fields=meta) ----

  const sessionState = {
    cascadeId: "",
    loadedForCid: "",
    status: "",
    title: "",
    turnOutline: [],
    messageTimestamps: [],
    chapters: null,
    chaptersForKey: "",
    contextMeter: null,
    suggestedResponses: [],
    dismissedSugKey: "",
    currentTurnIdx: 1,
    totalTurns: 0,
    atTop: true,
    atBottom: true,
    manualNavTurn: 0,
    manualNavUntil: 0,
    ctxPopoverOpen: false,
    outlineOpen: false,
    outlineFilter: "",
    collapsedChapters: new Set(),
    fetching: false,
    lastFetchedAt: 0,
    etag: ""
  };

  async function fetchActiveSessionMeta(force) {
    const cid = getActiveCascadeId();
    if (!cid) {
      if (sessionState.cascadeId) {
        sessionState.cascadeId = "";
        sessionState.loadedForCid = "";
        sessionState.turnOutline = [];
      sessionState.messageTimestamps = [];
        sessionState.contextMeter = null;
        sessionState.suggestedResponses = [];
        sessionState.outlineOpen = false;
        sessionState.ctxPopoverOpen = false;
        syncConversationWidgets();
      }
      return;
    }
    const switched = cid !== sessionState.cascadeId;
    if (switched) {
      sessionState.cascadeId = cid;
      sessionState.loadedForCid = "";
      sessionState.turnOutline = [];
      sessionState.messageTimestamps = [];
      sessionState.chapters = null;
      sessionState.chaptersForKey = "";
      sessionState.contextMeter = null;
      sessionState.suggestedResponses = [];
      sessionState.ctxPopoverOpen = false;
      sessionState.outlineOpen = false;
      sessionState.etag = "";
      updateVisibleTurnFromDOM();
      syncConversationWidgets();
      if (sessionState.abortCtrl) {
        try { sessionState.abortCtrl.abort(); } catch (_) {}
        sessionState.abortCtrl = null;
        sessionState.fetching = false;
      }
    }
    if (sessionState.fetching && !switched) return;
    if (!force && !switched && Date.now() - sessionState.lastFetchedAt < 3500) return;

    const reqSeq = (sessionState.fetchSeq = (sessionState.fetchSeq || 0) + 1);
    const ctrl = typeof AbortController !== "undefined" ? new AbortController() : null;
    sessionState.abortCtrl = ctrl;
    sessionState.fetching = true;
    try {
      const headers = {};
      if (!force && sessionState.etag) headers["If-None-Match"] = sessionState.etag;
      const res = await fetch(`/gateway/cascade/messages?cascadeId=${encodeURIComponent(cid)}&fields=meta`, {
        credentials: "same-origin",
        headers: headers,
        signal: ctrl ? ctrl.signal : undefined
      });
      if (sessionState.fetchSeq !== reqSeq || getActiveCascadeId() !== cid) return;
      if (res.status === 304) {
        sessionState.loadedForCid = cid;
        sessionState.lastFetchedAt = Date.now();
        renderComposerContextButton();
        return;
      }
      if (!res.ok) {
        if (getActiveCascadeId() === cid) {
          sessionState.loadedForCid = cid;
          renderComposerContextButton();
        }
        return;
      }
      const et = res.headers.get("ETag") || "";
      const data = await res.json();
      if (sessionState.fetchSeq !== reqSeq || getActiveCascadeId() !== cid) return;
      sessionState.loadedForCid = cid;
      sessionState.etag = et;
      sessionState.lastFetchedAt = Date.now();
      sessionState.status = data.status || "";
      sessionState.title = data.title || "";
      sessionState.turnOutline = Array.isArray(data.turnOutline) ? data.turnOutline : [];
      sessionState.messageTimestamps = Array.isArray(data.messageTimestamps) ? data.messageTimestamps : [];
      sessionState.contextMeter = data.contextMeter || null;
      sessionState.suggestedResponses = Array.isArray(data.suggestedResponses) ? data.suggestedResponses : [];
      updateVisibleTurnFromDOM();
      syncConversationWidgets();
      if (sessionState.outlineOpen) {
        maybeFetchChapters();
        renderOutlinePopover();
      }
      if (sessionState.ctxPopoverOpen) {
        renderContextPopover();
      }
    } catch (_) {
    } finally {
      if (sessionState.fetchSeq === reqSeq) {
        sessionState.fetching = false;
        sessionState.abortCtrl = null;
      }
    }
  }

  async function maybeFetchChapters() {
    const cid = sessionState.cascadeId;
    const turns = sessionState.turnOutline;
    if (!cid || turns.length < 3) return;
    const key = cid + ":" + turns.length;
    if (sessionState.chaptersForKey === key) return;
    sessionState.chaptersForKey = key;

    const chunkSize = turns.length <= 8 ? 3 : 5;
    const ranges = [];
    for (let i = 0; i < turns.length; i += chunkSize) {
      const slice = turns.slice(i, i + chunkSize);
      const sIdx = slice[0].startStepIndex != null ? slice[0].startStepIndex : 0;
      const last = slice[slice.length - 1];
      const eIdx = last.endStepIndex != null ? last.endStepIndex : (sIdx + 10);
      ranges.push({ startStepIndex: sIdx, endStepIndex: eIdx });
    }
    try {
      const res = await fetch("/gateway/cascade/chapters", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ cascadeId: cid, ranges: ranges })
      });
      if (!res.ok) return;
      const data = await res.json();
      if (sessionState.cascadeId !== cid) return;
      if (data && Array.isArray(data.chapters) && data.chapters.length) {
        sessionState.chapters = data.chapters;
        if (sessionState.outlineOpen) renderOutlinePopover();
      }
    } catch (_) {}
  }

  // ---- Chat Viewport & Turn Scroll Tracking ----

  function findChatOverlayHost() {
    return document.querySelector("[data-autoscroll-overlay-host]");
  }

  function findChatScrollViewport(host) {
    const h = host || findChatOverlayHost();
    if (!h) return null;
    const byTestId = h.querySelector('[data-testid="autoscroll-viewport"]');
    if (byTestId) return byTestId;
    const stepList = h.querySelector("[data-step-list]");
    let el = stepList ? stepList.parentElement : null;
    while (el && el !== h) {
      const oy = getComputedStyle(el).overflowY;
      if (oy === "auto" || oy === "scroll" || el.scrollHeight > el.clientHeight + 20) {
        return el;
      }
      el = el.parentElement;
    }
    return null;
  }

  function parseStepIndex(el) {
    if (!el) return -1;
    const raw = el.getAttribute("data-step-index");
    if (raw === null || raw === "") return -1;
    const n = Number(raw);
    return Number.isFinite(n) && n >= 0 ? n : -1;
  }

  function resolveElementStepIndex(el) {
    const direct = parseStepIndex(el);
    if (direct >= 0) return direct;
    if (!el) return -1;
    const anc = el.closest ? el.closest("[data-step-index]") : null;
    const ancIdx = parseStepIndex(anc);
    if (ancIdx >= 0) return ancIdx;
    const desc = el.querySelector ? el.querySelector("[data-step-index]") : null;
    return parseStepIndex(desc);
  }

  function getDomUserMessages(host) {
    const h = host || findChatOverlayHost() || document;
    const all = h.querySelectorAll('[data-testid="user-message"]');
    const out = [];
    for (let i = 0; i < all.length; i++) {
      const el = all[i];
      // Skip inner [data-bubble-side="user"] bubble nested inside an outer [data-testid="user-message"] wrapper
      if (el.parentElement && el.parentElement.closest('[data-testid="user-message"]')) continue;
      out.push(el);
    }
    return out;
  }

  function mapStepToTurn(stepIdx, outline) {
    let best = outline[0].turnIndex || 1;
    for (let i = 0; i < outline.length; i++) {
      const s = outline[i].startStepIndex;
      const e = outline[i].endStepIndex;
      const tIdx = outline[i].turnIndex || (i + 1);
      if (s != null && stepIdx >= s) {
        best = tIdx;
        if (e != null && stepIdx <= e) {
          return tIdx;
        }
      }
    }
    return best;
  }

  function updateVisibleTurnFromDOM() {
    const host = findChatOverlayHost();
    if (!host) return;
    const vp = findChatScrollViewport(host);
    const domMsgs = getDomUserMessages(host);
    const outline = sessionState.turnOutline;
    const total = Math.max(outline.length, domMsgs.length);
    sessionState.totalTurns = total;

    if (vp) {
      sessionState.atTop = vp.scrollTop <= 20;
      sessionState.atBottom = (vp.scrollHeight - vp.scrollTop - vp.clientHeight) <= 36;
    }

    if (!total) {
      sessionState.currentTurnIdx = 0;
      return;
    }

    // Hold explicit user turn-jump target briefly while smooth scroll settles
    if (sessionState.manualNavTurn > 0 && Date.now() < sessionState.manualNavUntil) {
      sessionState.currentTurnIdx = Math.max(1, Math.min(total, sessionState.manualNavTurn));
      return;
    }

    // When scrolled to the very bottom of the conversation, the user is viewing the latest turn
    if (sessionState.atBottom) {
      sessionState.currentTurnIdx = total;
      return;
    }

    const vpRect = vp ? vp.getBoundingClientRect() : host.getBoundingClientRect();
    const probeY = vpRect.top + Math.min(260, vpRect.height * 0.36);

    // Prefer exact step-index mapping across ALL rendered step elements (user messages, tool groups, agent replies)
    if (outline.length > 0) {
      const stepEls = host.querySelectorAll("[data-step-index]");
      let bestStep = -1;
      let firstVisibleStep = -1;
      for (let i = 0; i < stepEls.length; i++) {
        const el = stepEls[i];
        const sIdx = parseStepIndex(el);
        if (sIdx < 0) continue;
        const r = el.getBoundingClientRect();
        if (r.height === 0 && r.width === 0) continue;
        if (r.bottom >= vpRect.top && firstVisibleStep < 0) {
          firstVisibleStep = sIdx;
        }
        if (r.top <= probeY && r.bottom >= vpRect.top - 2000) {
          if (sIdx >= bestStep) bestStep = sIdx;
        }
      }
      const chosenStep = bestStep >= 0 ? bestStep : firstVisibleStep;
      if (chosenStep >= 0) {
        sessionState.currentTurnIdx = mapStepToTurn(chosenStep, outline);
        return;
      }
    }

    if (!domMsgs.length) {
      sessionState.currentTurnIdx = total;
      return;
    }

    let chosenIdx = 0;
    for (let i = 0; i < domMsgs.length; i++) {
      const r = domMsgs[i].getBoundingClientRect();
      if (r.top <= probeY) {
        chosenIdx = i;
      } else {
        break;
      }
    }
    const chosenStep = resolveElementStepIndex(domMsgs[chosenIdx]);
    if (outline.length > 0 && chosenStep >= 0) {
      sessionState.currentTurnIdx = mapStepToTurn(chosenStep, outline);
    } else {
      const offset = Math.max(0, total - domMsgs.length);
      sessionState.currentTurnIdx = offset + chosenIdx + 1;
    }
  }

  async function jumpToTurn(turnNumber) {
    const host = findChatOverlayHost();
    if (!host) return;
    const vp = findChatScrollViewport(host);
    const outline = sessionState.turnOutline;
    const clampedTurn = Math.max(1, Math.min(sessionState.totalTurns || turnNumber, turnNumber));
    sessionState.manualNavTurn = clampedTurn;
    sessionState.manualNavUntil = Date.now() + 750;
    sessionState.currentTurnIdx = clampedTurn;
    renderTitlebarTurnNav();

    const targetOutline = outline.find((t) => t.turnIndex === clampedTurn) || outline[clampedTurn - 1];
    const targetStep = targetOutline && targetOutline.startStepIndex != null ? targetOutline.startStepIndex : null;
    const targetEndStep = targetOutline && targetOutline.endStepIndex != null ? targetOutline.endStepIndex : targetStep;

    const tryFindTargetEl = () => {
      const domMsgs = getDomUserMessages(host);
      if (targetStep != null) {
        const exact = host.querySelector(`[data-testid="user-message"][data-step-index="${targetStep}"]`);
        if (exact) return exact;
        for (let i = 0; i < domMsgs.length; i++) {
          const s = resolveElementStepIndex(domMsgs[i]);
          if (s >= 0 && Math.abs(s - targetStep) <= 2) return domMsgs[i];
        }
        const exactAny = host.querySelector(`[data-step-index="${targetStep}"]`);
        if (exactAny) return exactAny;
        if (targetEndStep != null) {
          const allSteps = host.querySelectorAll("[data-step-index]");
          for (let i = 0; i < allSteps.length; i++) {
            const s = parseStepIndex(allSteps[i]);
            if (s >= targetStep && s <= targetEndStep) return allSteps[i];
          }
        }
      }
      if (!outline.length && domMsgs[clampedTurn - 1]) return domMsgs[clampedTurn - 1];
      if (domMsgs.length === sessionState.totalTurns && domMsgs[clampedTurn - 1]) return domMsgs[clampedTurn - 1];
      return null;
    };

    let el = tryFindTargetEl();
    if (!el && vp) {
      for (let attempt = 0; attempt < 14 && !el; attempt++) {
        vp.scrollTop = 0;
        vp.dispatchEvent(new Event("scroll"));
        const loadBtn = host.querySelector('[data-testid="load-more-status-pill"] button');
        if (loadBtn) loadBtn.click();
        await new Promise((r) => setTimeout(r, 200));
        el = tryFindTargetEl();
      }
    }

    if (el) {
      sessionState.manualNavUntil = Date.now() + 750;
      el.scrollIntoView({ behavior: "smooth", block: "start" });
      el.style.transition = "outline-color 260ms ease, box-shadow 260ms ease";
      el.style.boxShadow = "0 0 0 1.5px var(--primary, #007acc)";
      setTimeout(() => { el.style.boxShadow = ""; }, 1100);
      setTimeout(() => {
        updateVisibleTurnFromDOM();
        renderTitlebarTurnNav();
        if (sessionState.outlineOpen) renderOutlinePopover();
      }, 420);
    }
  }

  function jumpToTop() {
    sessionState.manualNavTurn = 1;
    sessionState.manualNavUntil = Date.now() + 650;
    const vp = findChatScrollViewport();
    if (vp) vp.scrollTo({ top: 0, behavior: "smooth" });
  }

  function jumpToBottom() {
    sessionState.manualNavTurn = sessionState.totalTurns || 1;
    sessionState.manualNavUntil = Date.now() + 650;
    const vp = findChatScrollViewport();
    if (vp) vp.scrollTo({ top: vp.scrollHeight, behavior: "smooth" });
  }

