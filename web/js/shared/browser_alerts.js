// Shared Real-Time Browser Alerts engine for Multigravity Web PWA & Desktop Web
// Consumes authoritative server `alert` frames ("done" | "action" | "error") from WS /gateway/events.
(() => {
  if (window.MgyBrowserAlerts) return;

  const KEY_ENABLED = "mgy_web_notif_enabled";
  const KEY_SOUND = "mgy_web_notif_sound";
  const _t = (s) => (typeof window.t === "function" ? window.t(s) : s);
  const _esc = (s) =>
    String(s ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  const state = {
    enabled: (() => {
      try { return localStorage.getItem(KEY_ENABLED) !== "0"; } catch (_) { return true; }
    })(),
    sound: (() => {
      try { return localStorage.getItem(KEY_SOUND) !== "0"; } catch (_) { return true; }
    })(),
    audioCtx: null,
    blinkTimer: 0,
    blinkFlip: false,
    baseTitle: document.title || "Multigravity",
    osNotifs: new Map(), // cascadeId -> Notification
    allOsNotifs: new Set(), // every active OS Notification (including cascade-less alerts)
    dedupMap: new Map(), // key -> ts
    styleInjected: false,
  };

  const TOAST_TTL_MS = { done: 8000, error: 12000, action: 20000 };
  const OS_NOTIF_TTL_MS = { done: 8000, error: 12000 };

  function clearTimerSafe(id) {
    if (id && typeof clearTimeout === "function") {
      try { clearTimeout(id); } catch (_) {}
    }
  }

  function ensureStyles() {
    if (state.styleInjected || document.getElementById("mgy-browser-alerts-style")) {
      state.styleInjected = true;
      return;
    }
    const st = document.createElement("style");
    st.id = "mgy-browser-alerts-style";
    st.textContent = `
      #mgy-web-alert-stack {
        position: fixed;
        top: calc(var(--navbar-height, 44px) + var(--safe-top, 0px) + 6px);
        right: 8px;
        z-index: 4800;
        display: flex;
        flex-direction: column;
        gap: 8px;
        padding: 6px;
        width: min(356px, calc(100vw - 16px));
        max-height: calc(100vh - 96px);
        overflow-y: auto;
        overscroll-behavior: contain;
        pointer-events: none;
      }
      .mgy-alert-clear-bar {
        pointer-events: auto;
        flex-shrink: 0;
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 5px 10px 5px 12px;
        border-radius: 10px;
        background: var(--ios-secondary-bg, rgba(28, 28, 30, 0.94));
        backdrop-filter: blur(12px);
        -webkit-backdrop-filter: blur(12px);
        border: 0.5px solid var(--ios-separator, rgba(128, 128, 128, 0.3));
        box-shadow: 0 8px 20px rgba(0, 0, 0, 0.28);
        font-size: 11.5px;
        color: var(--ios-secondary-label, #8e8e93);
      }
      .mgy-alert-clear-btn {
        border: none;
        background: rgba(148, 163, 184, 0.16);
        color: var(--ios-label, #fff);
        font-size: 11.5px;
        font-weight: 500;
        padding: 3px 9px;
        border-radius: 6px;
        cursor: pointer;
      }
      .mgy-alert-clear-btn:hover {
        background: rgba(255, 69, 58, 0.2);
        color: var(--ios-red, #ff453a);
      }
      .mgy-alert-toast {
        pointer-events: auto;
        flex-shrink: 0;
        display: flex;
        align-items: flex-start;
        gap: 10px;
        padding: 11px 13px;
        border-radius: 14px;
        background: var(--ios-secondary-bg, #1c1c1e);
        color: var(--ios-label, #fff);
        border: 0.5px solid var(--ios-separator, rgba(128,128,128,0.3));
        box-shadow: 0 12px 32px rgba(0, 0, 0, 0.36);
        cursor: pointer;
        transition: border-color 140ms ease, box-shadow 140ms ease;
        animation: mgyAlertIn .2s cubic-bezier(.2,.8,.2,1);
      }
      .mgy-alert-toast:hover {
        border-color: var(--ios-blue, #0a84ff);
        box-shadow: 0 12px 32px rgba(0, 0, 0, 0.44), 0 0 0 1px rgba(10, 132, 255, 0.2);
      }
      @keyframes mgyAlertIn { from { opacity: 0; transform: translateY(-6px) scale(.98); } to { opacity: 1; transform: translateY(0) scale(1); } }
      .mgy-alert-dot {
        width: 9px; height: 9px; border-radius: 50%; margin-top: 5px; flex-shrink: 0;
        background: var(--ios-green, #30d158);
      }
      .mgy-alert-toast.kind-action .mgy-alert-dot { background: var(--ios-orange, #ff9f0a); }
      .mgy-alert-toast.kind-error .mgy-alert-dot { background: var(--ios-red, #ff453a); }
      .mgy-alert-body { flex: 1; min-width: 0; }
      .mgy-alert-meta { font-size: 11px; line-height: 1.3; display: flex; align-items: center; gap: 6px; flex-wrap: wrap; color: var(--ios-secondary-label, #8e8e93); }
      .mgy-alert-status { font-weight: 600; color: var(--ios-green-text, var(--ios-green, #30d158)); }
      .mgy-alert-toast.kind-action .mgy-alert-status { color: var(--ios-orange-text, var(--ios-orange, #ff9f0a)); }
      .mgy-alert-toast.kind-error .mgy-alert-status { color: var(--ios-red-text, var(--ios-red, #ff453a)); }
      .mgy-alert-ws { padding: 1px 6px; border-radius: 5px; background: var(--ios-fill, rgba(120,120,128,0.2)); color: var(--ios-label, #fff); font-size: 10.5px; max-width: 120px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      .mgy-alert-head { font-size: 13px; font-weight: 600; line-height: 1.35; margin-top: 3px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
      .mgy-alert-sub { font-size: 12px; color: var(--ios-secondary-label, #8e8e93); margin-top: 3px; line-height: 1.45; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; word-break: break-word; }
      .mgy-alert-close {
        border: none; background: transparent; color: var(--ios-secondary-label, #8e8e93);
        width: 24px; height: 24px; border-radius: 50%; cursor: pointer; flex-shrink: 0;
        display: inline-flex; align-items: center; justify-content: center; font-size: 14px;
      }
      .mgy-alert-close:hover { background: var(--ios-fill, rgba(120,120,128,0.2)); }
    `;
    document.head.appendChild(st);
    state.styleInjected = true;
  }

  function unlockAudio() {
    try {
      const AC = window.AudioContext || window.webkitAudioContext;
      if (!AC) {
        window.removeEventListener("pointerdown", unlockAudio);
        return;
      }
      if (!state.audioCtx) state.audioCtx = new AC();
      const detachIfUnlocked = () => {
        if (state.audioCtx && state.audioCtx.state === "running") {
          window.removeEventListener("pointerdown", unlockAudio);
        }
      };
      if (state.audioCtx.state === "suspended") {
        state.audioCtx.resume().then(detachIfUnlocked).catch(() => {});
      } else {
        detachIfUnlocked();
      }
    } catch (_) {}
  }

  window.addEventListener("pointerdown", unlockAudio, { passive: true });

  function playChime(kind) {
    if (!state.sound) return;
    try {
      const AC = window.AudioContext || window.webkitAudioContext;
      if (!AC) return;
      if (!state.audioCtx) state.audioCtx = new AC();
      const ctx = state.audioCtx;
      if (ctx.state === "suspended") ctx.resume().catch(() => {});
      const now = ctx.currentTime;
      const notes = kind === "action"
        ? [587.33, 783.99, 1046.5]
        : kind === "error"
          ? [440, 349.23]
          : [523.25, 783.99];
      notes.forEach((freq, idx) => {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        osc.type = "sine";
        osc.frequency.setValueAtTime(freq, now + idx * 0.11);
        gain.gain.setValueAtTime(0.0001, now + idx * 0.11);
        gain.gain.exponentialRampToValueAtTime(0.08, now + idx * 0.11 + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.0001, now + idx * 0.11 + 0.24);
        osc.connect(gain);
        gain.connect(ctx.destination);
        osc.start(now + idx * 0.11);
        osc.stop(now + idx * 0.11 + 0.26);
      });
    } catch (_) {}
  }

  function stopTitleBlink() {
    if (state.blinkTimer) {
      clearInterval(state.blinkTimer);
      state.blinkTimer = 0;
    }
    if (state.baseTitle) document.title = state.baseTitle;
  }

  function startTitleBlink(label) {
    if (document.visibilityState === "visible") return;
    stopTitleBlink();
    state.baseTitle = document.title || "Multigravity";
    state.blinkFlip = false;
    state.blinkTimer = setInterval(() => {
      state.blinkFlip = !state.blinkFlip;
      document.title = state.blinkFlip ? `[${label}] ${state.baseTitle}` : state.baseTitle;
    }, 1100);
  }

  function closeOSNotification(n, cascadeId) {
    if (!n) return;
    clearTimerSafe(n._mgyAutoCloseTimer);
    n._mgyAutoCloseTimer = 0;
    state.allOsNotifs.delete(n);
    const key = cascadeId || n._mgyCid || "";
    if (key && state.osNotifs.get(key) === n) {
      state.osNotifs.delete(key);
    }
    try { n.close(); } catch (_) {}
  }

  function closeAllOSNotifications() {
    Array.from(state.allOsNotifs).forEach((n) => closeOSNotification(n, n._mgyCid));
    state.osNotifs.forEach((n, cid) => closeOSNotification(n, cid));
    state.osNotifs.clear();
    state.allOsNotifs.clear();
  }

  function getCurrentHashCascadeId() {
    const hash = String((typeof window !== "undefined" && window.location && window.location.hash) || "");
    if (!hash.startsWith("#c=")) return "";
    const raw = hash.slice(3).split("&")[0] || "";
    try {
      return decodeURIComponent(raw).trim();
    } catch (_) {
      return raw.trim();
    }
  }

  function dismissAlertsForCascade(cascadeId) {
    if (!cascadeId) return;
    if (state.osNotifs.has(cascadeId)) {
      closeOSNotification(state.osNotifs.get(cascadeId), cascadeId);
    }
    const stack = document.getElementById("mgy-web-alert-stack");
    if (!stack) return;
    stack.querySelectorAll(`[data-alert-cid="${CSS.escape(cascadeId)}"]`).forEach((el) => {
      if (typeof el._mgyDismiss === "function") el._mgyDismiss();
      else el.remove();
    });
    syncClearBar(stack);
  }

  function onTabBecameActive() {
    stopTitleBlink();
    closeAllOSNotifications();
    const activeHashCid = getCurrentHashCascadeId();
    if (activeHashCid) {
      dismissAlertsForCascade(activeHashCid);
    }
    const stack = document.getElementById("mgy-web-alert-stack");
    if (stack) {
      stack.querySelectorAll(".mgy-alert-toast").forEach((el) => {
        if (typeof el._mgyArmAutoDismiss === "function") {
          el._mgyArmAutoDismiss();
        }
      });
    }
  }

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") onTabBecameActive();
  });
  window.addEventListener("focus", onTabBecameActive);
  window.addEventListener("hashchange", () => {
    const cid = getCurrentHashCascadeId();
    if (cid) dismissAlertsForCascade(cid);
  });

  function stripLeadingEmoji(str) {
    return String(str || "").replace(/^[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}\uFE0F\u200D\s]+/u, "").trim();
  }

  function headingForKind(kind) {
    if (kind === "action") return _t("审批 / 输入等待");
    if (kind === "error") return _t("执行异常");
    return _t("任务已完成");
  }

  function clearAllToasts() {
    const stack = document.getElementById("mgy-web-alert-stack");
    if (stack) {
      stack.querySelectorAll(".mgy-alert-toast").forEach((el) => {
        if (typeof el._mgyClearTimer === "function") el._mgyClearTimer();
        el.remove();
      });
      stack.querySelectorAll(".mgy-alert-clear-bar").forEach((el) => el.remove());
    }
    closeAllOSNotifications();
    stopTitleBlink();
  }

  function syncClearBar(stack) {
    if (!stack) return;
    const cards = Array.from(stack.querySelectorAll(".mgy-alert-toast"));
    let bar = stack.querySelector(".mgy-alert-clear-bar");
    if (cards.length < 2) {
      if (bar) bar.remove();
      return;
    }
    if (!bar) {
      bar = document.createElement("div");
      bar.className = "mgy-alert-clear-bar";
      bar.innerHTML = `
        <span data-alert-count></span>
        <button type="button" class="mgy-alert-clear-btn" data-alert-clear-all="1">${_esc(_t("一键清除"))}</button>
      `;
      bar.querySelector("[data-alert-clear-all]")?.addEventListener("click", (e) => {
        e.stopPropagation();
        clearAllToasts();
      });
      stack.prepend(bar);
    }
    const countEl = bar.querySelector("[data-alert-count]");
    if (countEl) countEl.textContent = `${cards.length} ${_t("条提醒")}`;
  }

  function showToastCard(kind, cascadeId, meta) {
    ensureStyles();
    let stack = document.getElementById("mgy-web-alert-stack");
    if (!stack) {
      stack = document.createElement("div");
      stack.id = "mgy-web-alert-stack";
      stack.setAttribute("data-mgy-ai-ui", "1");
      document.body.appendChild(stack);
    }
    const existing = cascadeId ? stack.querySelector(`[data-alert-cid="${CSS.escape(cascadeId)}"]`) : null;
    if (existing) {
      if (typeof existing._mgyClearTimer === "function") existing._mgyClearTimer();
      existing.remove();
    }

    const heading = headingForKind(kind);
    const convTitle = String(meta?.conversationTitle || meta?.title || "").trim();
    const workspaceName = String(meta?.workspaceName || "").trim();
    const stepCount = Number(meta?.stepCount || 0);
    const summaryText = String(meta?.summary || meta?.body || "").trim();

    const SAFE_ALERT_KINDS = new Set(["action", "done", "error", "stall", "quota", "cockpit"]);
    const safeKind = SAFE_ALERT_KINDS.has(kind) ? kind : "done";
    const card = document.createElement("div");
    card.className = `mgy-alert-toast kind-${safeKind}`;
    if (cascadeId) card.setAttribute("data-alert-cid", cascadeId);
    card.innerHTML = `
      <span class="mgy-alert-dot" aria-hidden="true"></span>
      <div class="mgy-alert-body">
        <div class="mgy-alert-meta">
          <span class="mgy-alert-status">${_esc(heading)}</span>
          ${workspaceName ? `<span class="mgy-alert-ws">${_esc(workspaceName)}</span>` : ""}
          ${stepCount > 0 ? `<span>${stepCount} ${_esc(_t("步"))}</span>` : ""}
        </div>
        ${convTitle ? `<div class="mgy-alert-head">${_esc(convTitle)}</div>` : ""}
        ${summaryText ? `<div class="mgy-alert-sub">${_esc(summaryText)}</div>` : ""}
      </div>
      <button type="button" class="mgy-alert-close" aria-label="${_esc(_t("关闭"))}">×</button>
    `;

    const ttlMs = TOAST_TTL_MS[safeKind] || TOAST_TTL_MS.done;
    let dismissTimer = 0;
    let remainingMs = ttlMs;
    let timerStartedAt = 0;
    let hovered = false;

    const clearAutoTimer = () => {
      clearTimerSafe(dismissTimer);
      dismissTimer = 0;
      timerStartedAt = 0;
    };

    const dismiss = () => {
      clearAutoTimer();
      card.remove();
      syncClearBar(stack);
      if (cascadeId && state.osNotifs.has(cascadeId)) {
        closeOSNotification(state.osNotifs.get(cascadeId), cascadeId);
      }
    };

    const armAutoDismiss = () => {
      if (!card.isConnected || hovered || dismissTimer || document.visibilityState !== "visible") return;
      timerStartedAt = Date.now();
      dismissTimer = setTimeout(() => {
        dismissTimer = 0;
        if (card.isConnected) dismiss();
      }, Math.max(1500, remainingMs));
    };

    card._mgyClearTimer = clearAutoTimer;
    card._mgyDismiss = dismiss;
    card._mgyArmAutoDismiss = armAutoDismiss;

    card.addEventListener("mouseenter", () => {
      hovered = true;
      if (dismissTimer) {
        const elapsed = timerStartedAt ? (Date.now() - timerStartedAt) : 0;
        remainingMs = Math.max(2500, remainingMs - elapsed);
        clearAutoTimer();
      }
    });
    card.addEventListener("mouseleave", () => {
      hovered = false;
      armAutoDismiss();
    });

    card.querySelector(".mgy-alert-close")?.addEventListener("click", (e) => {
      e.stopPropagation();
      dismiss();
    });
    card.addEventListener("click", () => {
      dismiss();
      if (cascadeId && typeof window.selectCascadeConversation === "function") {
        window.selectCascadeConversation(cascadeId);
      }
    });
    const clearBar = stack.querySelector(".mgy-alert-clear-bar");
    if (clearBar && clearBar.nextSibling) {
      stack.insertBefore(card, clearBar.nextSibling);
    } else {
      stack.appendChild(card);
    }
    const cards = Array.from(stack.querySelectorAll(".mgy-alert-toast"));
    while (cards.length > 8) {
      const oldest = cards.pop();
      if (oldest) {
        if (typeof oldest._mgyClearTimer === "function") oldest._mgyClearTimer();
        oldest.remove();
      }
    }
    syncClearBar(stack);
    if (document.visibilityState === "visible") {
      armAutoDismiss();
    }
  }

  function fireOSNotification(kind, cascadeId, meta) {
    if (typeof Notification === "undefined" || Notification.permission !== "granted") return;
    try {
      if (cascadeId && state.osNotifs.has(cascadeId)) {
        closeOSNotification(state.osNotifs.get(cascadeId), cascadeId);
      }
      const heading = headingForKind(kind);
      const convTitle = String(meta?.conversationTitle || meta?.title || "").trim();
      const ws = String(meta?.workspaceName || "").trim();
      const summaryText = String(meta?.summary || meta?.body || "").trim();
      const notifTitle = convTitle
        ? (ws ? `[${ws}] ${convTitle}` : convTitle)
        : heading;
      const n = new Notification(notifTitle, {
        body: summaryText ? `${heading} · ${summaryText}` : _t("点击查看会话"),
        tag: cascadeId ? `mgy-${cascadeId}` : undefined,
        requireInteraction: kind === "action",
      });
      n._mgyCid = cascadeId || "";
      state.allOsNotifs.add(n);
      if (cascadeId) state.osNotifs.set(cascadeId, n);
      const osTtl = OS_NOTIF_TTL_MS[kind];
      if (osTtl) {
        n._mgyAutoCloseTimer = setTimeout(() => closeOSNotification(n, cascadeId), osTtl);
      }
      n.onclose = () => {
        clearTimerSafe(n._mgyAutoCloseTimer);
        n._mgyAutoCloseTimer = 0;
        state.allOsNotifs.delete(n);
        if (cascadeId && state.osNotifs.get(cascadeId) === n) {
          state.osNotifs.delete(cascadeId);
        }
      };
      n.onclick = () => {
        window.focus();
        if (cascadeId) {
          dismissAlertsForCascade(cascadeId);
          if (typeof window.selectCascadeConversation === "function") {
            window.selectCascadeConversation(cascadeId);
          }
        }
        closeOSNotification(n, cascadeId);
      };
    } catch (_) {}
  }

  function handleAlertFrame(alertPayload, opts = {}) {
    if (!state.enabled || !alertPayload) return;
    const isLeader = opts.isLeader !== false;
    const hasFocusedPeer = Boolean(opts.hasFocusedPeer);
    const kind = String(alertPayload.kind || "done").toLowerCase();
    const cascadeId = String(alertPayload.cascadeId || "").trim();
    const title = stripLeadingEmoji(alertPayload.title || "");
    const body = stripLeadingEmoji(alertPayload.body || "");
    const trajs = typeof window.getCurrentTrajectories === "function"
      ? window.getCurrentTrajectories()
      : (typeof window.currentTrajectories === "object" ? window.currentTrajectories : null);
    const cachedSummary = cascadeId && trajs && typeof trajs === "object" ? trajs[cascadeId] : null;
    const convTitle = stripLeadingEmoji(alertPayload.conversationTitle || "")
      || stripLeadingEmoji(cachedSummary?.annotations?.title || cachedSummary?.summary || "");
    const workspaceName = String(alertPayload.workspaceName || cachedSummary?.workspaceName || "").trim();
    const summary = String(alertPayload.summary || "").trim();
    const stepCount = Number(alertPayload.stepCount || cachedSummary?.stepCount || 0);

    // Suppress only if user is actively looking at this exact conversation while tab is visible
    const curActiveId = typeof window.getActiveCascadeId === "function"
      ? window.getActiveCascadeId()
      : (typeof window.activeCascadeId === "string" ? window.activeCascadeId : "");
    const isTabFocused =
      document.visibilityState === "visible" &&
      (typeof document.hasFocus === "function" ? document.hasFocus() : true);
    const isViewingSame =
      isTabFocused &&
      Boolean(cascadeId) &&
      typeof curActiveId === "string" &&
      curActiveId === cascadeId &&
      window.location.hash === `#c=${cascadeId}`;
    if (isViewingSame) return;

    const meta = {
      title,
      body,
      conversationTitle: convTitle,
      workspaceName,
      summary: summary || body,
      stepCount,
    };

    const dedupKey = `${kind}|${cascadeId}|${convTitle || title}|${(meta.summary || "").slice(0, 60)}`;
    const now = Date.now();
    if (now - (state.dedupMap.get(dedupKey) || 0) < 4000) return;
    state.dedupMap.set(dedupKey, now);
    if (state.dedupMap.size > 128) {
      for (const [k, ts] of state.dedupMap.entries()) {
        if (now - ts >= 4000 || state.dedupMap.size > 128) {
          state.dedupMap.delete(k);
        }
      }
    }

    // Cross-tab alert deduplication:
    // - If this tab is currently visible & focused, chime + show toast here (no OS popup needed).
    // - If no tab is focused, ONLY the single leader tab chimes and fires the OS notification once.
    // - Background follower tabs still update their toast/title without duplicating sound or OS popups.
    const shouldPlaySound = isTabFocused || (isLeader && !hasFocusedPeer);
    const shouldFireOS = isLeader && !isTabFocused && !hasFocusedPeer && document.visibilityState !== "visible";

    if (shouldPlaySound) playChime(kind);
    startTitleBlink(convTitle ? `${headingForKind(kind)} · ${convTitle}` : headingForKind(kind));
    showToastCard(kind, cascadeId, meta);
    if (shouldFireOS) {
      fireOSNotification(kind, cascadeId, meta);
    }
  }

  function setEnabled(v) {
    state.enabled = !!v;
    try { localStorage.setItem(KEY_ENABLED, state.enabled ? "1" : "0"); } catch (_) {}
    syncSettingsUI();
    if (typeof window.syncListEventsParticipation === "function") {
      window.syncListEventsParticipation();
    }
  }

  function setSound(v) {
    state.sound = !!v;
    try { localStorage.setItem(KEY_SOUND, state.sound ? "1" : "0"); } catch (_) {}
    syncSettingsUI();
  }

  async function requestSystemPermission() {
    if (typeof Notification === "undefined") {
      window.showToast?.(_t("当前浏览器不支持系统通知（局域网仍可使用提示音与弹窗）"));
      return "unsupported";
    }
    try {
      const p = await Notification.requestPermission();
      syncSettingsUI();
      return p;
    } catch (_) {
      return Notification.permission;
    }
  }

  function sendTestAlert() {
    unlockAudio();
    playChime("action");
    const sampleMeta = {
      conversationTitle: _t("Multigravity 测试会话"),
      workspaceName: "multigravity",
      summary: _t("浏览器提示音、标签页提醒与富摘要弹窗通知工作正常。"),
      stepCount: 18,
    };
    showToastCard("action", "", sampleMeta);
    fireOSNotification("action", "", sampleMeta);
  }

  function syncSettingsUI() {
    const enChk = document.getElementById("settings-web-notif-enabled");
    const sndChk = document.getElementById("settings-web-notif-sound");
    const permLbl = document.getElementById("settings-web-notif-perm-status");
    const permBtn = document.getElementById("btn-web-notif-grant");
    if (enChk) enChk.checked = state.enabled;
    if (sndChk) sndChk.checked = state.sound;
    if (permLbl) {
      if (typeof Notification === "undefined" || !window.isSecureContext) {
        permLbl.textContent = _t("局域网 HTTP 模式（提示音 + 页面弹窗已启用）");
        if (permBtn) permBtn.classList.add("hidden");
      } else if (Notification.permission === "granted") {
        permLbl.textContent = _t("已授权系统桌面通知");
        if (permBtn) permBtn.classList.add("hidden");
      } else if (Notification.permission === "denied") {
        permLbl.textContent = _t("已被浏览器拦截，请在浏览器站点设置中放行");
        if (permBtn) permBtn.classList.add("hidden");
      } else {
        permLbl.textContent = _t("尚未授权系统通知");
        if (permBtn) permBtn.classList.remove("hidden");
      }
    }
  }

  function bindSettingsUI() {
    document.getElementById("settings-web-notif-enabled")?.addEventListener("change", (e) => {
      setEnabled(e.target.checked);
    });
    document.getElementById("settings-web-notif-sound")?.addEventListener("change", (e) => {
      setSound(e.target.checked);
    });
    document.getElementById("btn-web-notif-grant")?.addEventListener("click", () => {
      requestSystemPermission();
    });
    document.getElementById("btn-web-notif-test")?.addEventListener("click", () => {
      sendTestAlert();
    });
    syncSettingsUI();
  }

  window.MgyBrowserAlerts = {
    isEnabled: () => state.enabled,
    isSoundEnabled: () => state.sound,
    setEnabled,
    setSound,
    requestSystemPermission,
    sendTestAlert,
    clearAll: clearAllToasts,
    handleAlertFrame,
    bindSettingsUI,
    syncSettingsUI,
  };
})();
