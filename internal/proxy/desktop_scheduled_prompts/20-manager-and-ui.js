
  // ---- State & Endpoint Constants ----

  const SCHED_ENDPOINT = "/gateway/scheduled-prompts";
  const QUOTAS_ENDPOINT = "/api/v1/cockpit/quotas";
  const MODELS_ENDPOINT = "/gateway/models";
  const MIN_LEAD_MS = 30 * 1000;
  const MAX_HORIZON_MS = 30 * 24 * 3600 * 1000;
  const EXPAND_KEY_PREFIX = "mgy_desktop_sched_expanded_";

  const state = {
    cascadeId: "",
    items: [],
    graceWindowSec: 1200,
    serverClockOffsetMs: 0,
    isExpanded: true,
    expandedItemIds: new Set(),
    inFlightIds: new Set(),
    fetchSeq: 0,
    lastFetchedAt: 0,
    cachedQuotas: null,
    lastQuotaFetchAt: 0,
    cachedModels: null,
    lastModelsFetchAt: 0,
    modal: null,
    lastBtnSig: "",
    lastCardSig: "",
    refreshTimer: null,
    countdownTimer: null,
    toastTimer: null,
  };

  function getActiveCascadeId() {
    const m = String(location.pathname || "").match(/\/c\/([0-9a-fA-F-]{8,})/);
    return m ? m[1] : "";
  }

  function getActiveProjectId() {
    try {
      const sp = new URLSearchParams(String(location.search || ""));
      const qPid = (sp.get("project") || sp.get("projectId") || "").trim();
      if (qPid && qPid !== "outside-of-project") return qPid;
    } catch (_) {}
    try {
      const pm = String(location.pathname || "").match(/^\/(?:p|project|projects)\/([^/?#]+)/);
      if (pm && pm[1]) {
        const decoded = decodeURIComponent(pm[1]).trim();
        if (decoded && decoded !== "outside-of-project") return decoded;
      }
    } catch (_) {}
    return "";
  }

  function navigateToConversation(cid) {
    const cleanCid = String(cid || "").trim();
    if (!cleanCid) return;
    const draftsBridge = window.__MGY_DESKTOP_DRAFTS__;
    if (draftsBridge && typeof draftsBridge.navigateToConversation === "function") {
      draftsBridge.navigateToConversation(cleanCid);
      return;
    }
    const targetPath = "/c/" + encodeURIComponent(cleanCid);
    if (location.pathname === targetPath) return;
    try {
      if (typeof history !== "undefined" && typeof history.pushState === "function") {
        history.pushState(null, "", targetPath);
        const popEv = (typeof PopStateEvent === "function")
          ? new PopStateEvent("popstate")
          : (typeof Event === "function" ? new Event("popstate") : null);
        if (popEv && typeof window.dispatchEvent === "function") {
          window.dispatchEvent(popEv);
        }
        return;
      }
    } catch (_) {}
    if (typeof location.assign === "function") {
      location.assign(targetPath);
    } else {
      location.href = targetPath;
    }
  }

  function serverNowMs() {
    return Date.now() + (Number(state.serverClockOffsetMs) || 0);
  }

  function isErrorStatus(status) {
    return status === "missed" || status === "failed";
  }

  function sortItems(list) {
    if (!Array.isArray(list)) return [];
    return list
      .filter((it) => it && typeof it === "object" && it.id)
      .slice()
      .sort((a, b) => {
        const errA = isErrorStatus(a.status);
        const errB = isErrorStatus(b.status);
        if (errA !== errB) return errA ? -1 : 1;
        const da = Number(a.deliverAtMs || 0);
        const db = Number(b.deliverAtMs || 0);
        if (da !== db) return da - db;
        return Number(a.createdAtMs || 0) - Number(b.createdAtMs || 0);
      });
  }

  function pad2(n) {
    return String(Math.trunc(Number(n) || 0)).padStart(2, "0");
  }

  function formatDateInputValue(ms) {
    const d = new Date(ms);
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
  }

  function formatTimeInputValue(ms) {
    const d = new Date(ms);
    return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
  }

  function parseDateTimeInputs(dateStr, timeStr) {
    if (!dateStr || !timeStr) return NaN;
    const dm = String(dateStr).trim().match(/^(\d{4})-(\d{2})-(\d{2})$/);
    const tm = String(timeStr).trim().match(/^(\d{2}):(\d{2})(?::(\d{2}))?$/);
    if (!dm || !tm) return NaN;
    const d = new Date(
      Number(dm[1]),
      Number(dm[2]) - 1,
      Number(dm[3]),
      Number(tm[1]),
      Number(tm[2]),
      Number(tm[3] || 0),
      0
    );
    const ms = d.getTime();
    return Number.isFinite(ms) ? ms : NaN;
  }

  function formatTargetTime(ms) {
    const target = Number(ms || 0);
    if (!Number.isFinite(target) || target <= 0) return "";
    const d = new Date(target);
    const now = new Date(serverNowMs());
    const hhmm = `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;

    const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
    const startOfTarget = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
    const dayDiff = Math.round((startOfTarget - startOfToday) / (24 * 3600 * 1000));

    if (dayDiff === 0) return fmt("todayTime", { time: hhmm });
    if (dayDiff === 1) return fmt("tomorrowTime", { time: hhmm });
    if (d.getFullYear() === now.getFullYear()) {
      return `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hhmm}`;
    }
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())} ${hhmm}`;
  }

  function formatCountdown(targetMs) {
    const diffMs = Number(targetMs || 0) - serverNowMs();
    if (!Number.isFinite(diffMs) || diffMs <= 0) return fmt("underMin");
    const totalMin = Math.floor(diffMs / 60000);
    if (totalMin < 1) return fmt("underMin");
    const days = Math.floor(totalMin / (60 * 24));
    const remHours = Math.floor((totalMin % (60 * 24)) / 60);
    const remMins = totalMin % 60;
    if (days >= 1) return fmt("inDaysHours", { d: days, h: remHours });
    if (remHours >= 1) {
      return remMins > 0
        ? fmt("inHoursMins", { h: remHours, m: remMins })
        : fmt("inHours", { h: remHours });
    }
    return fmt("inMins", { m: remMins });
  }

  function validateDeliverAt(ms) {
    const now = serverNowMs();
    if (!Number.isFinite(ms) || ms <= 0 || ms < now + MIN_LEAD_MS) {
      return { ok: false, error: fmt("errTooSoon") };
    }
    if (ms > now + MAX_HORIZON_MS) {
      return { ok: false, error: fmt("errTooFar") };
    }
    return { ok: true, error: "" };
  }

  function computeTomorrowMorningMs() {
    const now = new Date(serverNowMs());
    const t = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 9, 0, 0, 0);
    return t.getTime();
  }

  // ---- Quota & Model Catalog Helpers ----

  function refreshQuotasIfNeeded(force) {
    const now = Date.now();
    if (!force && state.cachedQuotas && now - state.lastQuotaFetchAt < 45000) return Promise.resolve(state.cachedQuotas);
    state.lastQuotaFetchAt = now;
    return fetch(QUOTAS_ENDPOINT, { credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        if (data && typeof data === "object") {
          state.cachedQuotas = data;
          if (state.modal) renderModalPresets();
        }
        return state.cachedQuotas;
      })
      .catch(() => state.cachedQuotas);
  }

  function refreshModelsIfNeeded(force) {
    const now = Date.now();
    if (!force && state.cachedModels && now - state.lastModelsFetchAt < 60000) return Promise.resolve(state.cachedModels);
    state.lastModelsFetchAt = now;
    return fetch(MODELS_ENDPOINT, { credentials: "same-origin" })
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        if (data && typeof data === "object") {
          state.cachedModels = data;
          if (state.modal) {
            renderModalModelSelect();
            renderModalPresets();
          }
        }
        return state.cachedModels;
      })
      .catch(() => state.cachedModels);
  }

  function resolveModel5hResetMs(modelIdOverride) {
    const data = state.cachedQuotas;
    const acc = data && (data.current_account || (Array.isArray(data.accounts) ? data.accounts[0] : null));
    if (!acc) return null;

    const catalog = state.cachedModels;
    const models = catalog && Array.isArray(catalog.models) ? catalog.models : [];
    const effectiveModelId = String(
      modelIdOverride ||
      (catalog && catalog.desktopActiveModel) ||
      ""
    ).trim();
    const lower = effectiveModelId.toLowerCase();
    const matched = models.find(
      (m) => String(m && m.id || "").toLowerCase() === lower || String(m && m.enum || "").toLowerCase() === lower
    );

    let provider = matched && matched.provider && matched.provider !== "other"
      ? String(matched.provider).toLowerCase()
      : (lower.includes("claude") || lower.includes("opus") || lower.includes("sonnet") || lower.includes("haiku")
          ? "claude"
          : "gemini");

    let usesClaude = provider === "claude";
    if (provider === "orchestrator") {
      const explicitPool = String(matched && matched.quotaPool || "").trim().toLowerCase();
      if (explicitPool === "claude") usesClaude = true;
      else if (explicitPool === "gemini") usesClaude = false;
      else usesClaude = /claude|opus|sonnet|haiku/i.test(`${effectiveModelId} ${matched && matched.name || ""}`);
    }

    let bucket = null;
    if (usesClaude) {
      bucket = acc.claude_5h || null;
    } else if (lower.includes("argon") && acc.gemini_4_argon) {
      bucket = acc.gemini_4_argon;
    } else {
      bucket = acc.gemini_5h || acc.claude_5h || null;
    }

    if (!bucket || !bucket.reset_time) return null;
    const rawMs = Date.parse(bucket.reset_time);
    if (!Number.isFinite(rawMs)) return null;
    const targetMs = rawMs + 60 * 1000;
    const now = serverNowMs();
    if (targetMs < now + MIN_LEAD_MS || targetMs > now + MAX_HORIZON_MS) return null;
    return targetMs;
  }

  const SCHED_RASTER_IMAGE_MIMES = new Set([
    "image/png",
    "image/jpeg",
    "image/jpg",
    "image/webp",
    "image/gif",
    "image/bmp",
    "image/x-ms-bmp",
    "image/heic",
    "image/heif",
    "image/avif",
  ]);
  const SCHED_NON_RASTER_EXT_RE = /\.(dwg|dxf|svgz?|psd|ai|eps|tiff?|ico|cur|dng|cr[23]|nef|arw|orf|rw2|raf)$/i;

  function partitionSyncedAttachments(atts) {
    const mediaAttachmentIds = [];
    const attachments = [];
    const seen = new Set();
    if (!Array.isArray(atts)) return { mediaAttachmentIds, attachments };
    for (const a of atts) {
      if (!a || typeof a !== "object") continue;
      const id = String(a.attachmentId || a.id || "").trim().toLowerCase();
      if (!/^[0-9a-f]{16}$/.test(id) || seen.has(id)) continue;
      seen.add(id);
      const fileName = String(a.filename || a.name || "").trim();
      const baseMime = String(a.mimeType || "").split(";")[0].toLowerCase().trim();
      const isNonRaster = SCHED_NON_RASTER_EXT_RE.test(fileName) ||
        (baseMime.startsWith("image/") && !SCHED_RASTER_IMAGE_MIMES.has(baseMime));
      const isImg = !isNonRaster && (
        String(a.kind || "").toLowerCase() === "image" ||
        SCHED_RASTER_IMAGE_MIMES.has(baseMime)
      );
      if (isImg) {
        mediaAttachmentIds.push(id);
      } else {
        attachments.push({ id });
      }
    }
    return { mediaAttachmentIds, attachments };
  }

  // ---- Toast ----

  function showToast(msg, isError) {
    ensureStyles();
    if (!document.body) return;
    let el = document.getElementById("mgy-sched-toast");
    if (!el) {
      el = document.createElement("div");
      el.id = "mgy-sched-toast";
      el.setAttribute("data-mgy-ai-ui", "1");
      el.setAttribute("data-mgy-sched-ui", "1");
      if (IS_RTL) el.setAttribute("dir", "rtl");
      document.body.appendChild(el);
    }
    el.textContent = String(msg || "");
    el.classList.toggle("is-error", Boolean(isError));
    el.classList.add("is-open");
    if (state.toastTimer) clearTimeout(state.toastTimer);
    state.toastTimer = setTimeout(() => {
      state.toastTimer = null;
      el.classList.remove("is-open");
    }, isError ? 3400 : 2200);
  }

  // ---- Gateway API Calls (Hub-compatible with ?cascadeId= on every route) ----

  function loadExpandedPref(cid) {
    if (!cid) return true;
    try {
      const raw = localStorage.getItem(EXPAND_KEY_PREFIX + cid);
      if (raw === "false") return false;
      if (raw === "true") return true;
    } catch (_) {}
    return true;
  }

  function saveExpandedPref(cid, val) {
    if (!cid) return;
    try {
      localStorage.setItem(EXPAND_KEY_PREFIX + cid, String(Boolean(val)));
    } catch (_) {}
  }

  function syncCountdownTimer() {
    const hasPending = state.items.some((it) => it && (it.status === "scheduled" || it.status === "dispatching"));
    if (hasPending && !state.countdownTimer) {
      state.countdownTimer = setInterval(() => {
        if (document.hidden) return;
        if (!state.cascadeId || state.items.length === 0) {
          syncCountdownTimer();
          return;
        }
        renderScheduledCard(true);
        renderComposerScheduleButton(true);
      }, 15000);
    } else if (!hasPending && state.countdownTimer) {
      clearInterval(state.countdownTimer);
      state.countdownTimer = null;
    }
  }

  async function fetchScheduledPrompts(cascadeId, force) {
    const cid = String(cascadeId || getActiveCascadeId() || "").trim();
    if (!cid) return;
    const now = Date.now();
    if (!force && cid === state.cascadeId && now - state.lastFetchedAt < 800) return;
    const seq = ++state.fetchSeq;
    state.lastFetchedAt = now;
    try {
      const resp = await fetch(`${SCHED_ENDPOINT}?cascadeId=${encodeURIComponent(cid)}`, {
        credentials: "same-origin",
      });
      if (!resp.ok) return;
      const data = await resp.json().catch(() => null);
      if (seq !== state.fetchSeq || getActiveCascadeId() !== cid) return;
      if (!data || typeof data !== "object") return;
      if (typeof data.graceWindowSec === "number" && data.graceWindowSec > 0) {
        state.graceWindowSec = data.graceWindowSec;
      }
      if (typeof data.serverNowMs === "number" && data.serverNowMs > 0) {
        state.serverClockOffsetMs = data.serverNowMs - Date.now();
      }
      state.items = sortItems(Array.isArray(data.items) ? data.items : []);
      if (state.items.some((it) => isErrorStatus(it.status))) {
        state.isExpanded = true;
      }
      syncCountdownTimer();
      renderComposerScheduleButton(false);
      renderScheduledCard(false);
    } catch (_) {}
  }

  function scheduleRefresh(delayMs) {
    if (!getActiveCascadeId()) return;
    if (state.refreshTimer) return;
    state.refreshTimer = setTimeout(() => {
      state.refreshTimer = null;
      const cid = getActiveCascadeId();
      if (cid) fetchScheduledPrompts(cid, true);
    }, Math.max(120, Number(delayMs) || 350));
  }

  async function sendItemNow(item) {
    if (!item || !item.id || state.inFlightIds.has(item.id)) return;
    const cid = String(item.cascadeId || state.cascadeId || getActiveCascadeId() || "").trim();
    if (!cid) return;
    state.inFlightIds.add(item.id);
    renderScheduledCard(true);
    try {
      const resp = await fetch(
        `${SCHED_ENDPOINT}/${encodeURIComponent(item.id)}/send-now?cascadeId=${encodeURIComponent(cid)}`,
        { method: "POST", credentials: "same-origin" }
      );
      const data = await resp.json().catch(() => null);
      if (!resp.ok || !data || data.ok === false) {
        throw new Error((data && data.error) || `HTTP ${resp.status}`);
      }
      const resolvedCid = String((data && data.cascadeId) || cid).trim() || cid;
      state.items = state.items.filter((it) => it.id !== item.id);
      syncCountdownTimer();
      showToast(fmt("toastSentNow"), false);
      if (resolvedCid !== cid) {
        navigateToConversation(resolvedCid);
      }
    } catch (err) {
      showToast((err && err.message) || fmt("actionFailed"), true);
      fetchScheduledPrompts(cid, true);
    } finally {
      state.inFlightIds.delete(item.id);
      renderComposerScheduleButton(true);
      renderScheduledCard(true);
    }
  }

  async function deleteItem(item) {
    if (!item || !item.id || state.inFlightIds.has(item.id)) return;
    const cid = String(item.cascadeId || state.cascadeId || getActiveCascadeId() || "").trim();
    if (!cid) return;
    state.inFlightIds.add(item.id);
    renderScheduledCard(true);
    try {
      const resp = await fetch(
        `${SCHED_ENDPOINT}/${encodeURIComponent(item.id)}?cascadeId=${encodeURIComponent(cid)}`,
        { method: "DELETE", credentials: "same-origin" }
      );
      const data = await resp.json().catch(() => null);
      if (!resp.ok || !data || data.ok === false) {
        throw new Error((data && data.error) || `HTTP ${resp.status}`);
      }
      state.items = state.items.filter((it) => it.id !== item.id);
      state.expandedItemIds.delete(item.id);
      syncCountdownTimer();
      showToast(fmt("toastCanceled"), false);
    } catch (err) {
      showToast((err && err.message) || fmt("actionFailed"), true);
      fetchScheduledPrompts(cid, true);
    } finally {
      state.inFlightIds.delete(item.id);
      renderComposerScheduleButton(true);
      renderScheduledCard(true);
    }
  }

  // ---- Composer DOM Anchors (aligned with Power Tools & Roaming Drafts) ----

  function isExcludedComposerHost(el) {
    if (!el || typeof el.closest !== "function") return false;
    return Boolean(
      el.closest('[data-mgy-ai-ui="1"]') ||
      el.closest('[data-testid="side-question-tab-conversation"]') ||
      el.closest('[data-testid="side-question-panel"]')
    );
  }

  function queryFirstMainEl(selector) {
    if (typeof document.querySelectorAll === "function") {
      const nodes = document.querySelectorAll(selector);
      for (let i = 0; i < nodes.length; i++) {
        if (!isExcludedComposerHost(nodes[i])) return nodes[i];
      }
      return null;
    }
    const single = document.querySelector(selector);
    return single && !isExcludedComposerHost(single) ? single : null;
  }

  function findMainComposerBox() {
    const byId = document.getElementById("antigravity.agentSidePanelInputBox");
    const candidates = [
      queryFirstMainEl('[data-testid="agent-input-box"]'),
      byId && !isExcludedComposerHost(byId) ? byId : null,
      queryFirstMainEl('[data-testid="chat-composer"]'),
    ];
    for (const el of candidates) {
      if (el) return el;
    }
    return null;
  }

  function findComposerRightSlot() {
    const box = findMainComposerBox();
    if (!box) return null;
    const footer = box.querySelector(".agy-composer-footer");
    if (!footer || !footer.lastElementChild) return null;
    return footer.lastElementChild;
  }

  function findCardMountAnchor() {
    const inputBox = queryFirstMainEl('[data-testid="agent-input-box"]');
    const byId = document.getElementById("antigravity.agentSidePanelInputBox");
    const cardOuter =
      (byId && !isExcludedComposerHost(byId) ? byId : null) ||
      queryFirstMainEl('[data-testid="chat-composer"]');
    if (!cardOuter || !cardOuter.parentElement) return null;
    const mountParent = inputBox && cardOuter.parentElement === inputBox ? inputBox : cardOuter.parentElement;
    return { mountParent, cardOuter };
  }

  function readFallbackComposerText() {
    const box = findMainComposerBox();
    if (!box) return "";
    const ed = box.querySelector('[contenteditable="true"], textarea');
    if (!ed) return "";
    if (ed.tagName === "TEXTAREA") return String(ed.value || "").trim();
    return String(ed.innerText || ed.textContent || "").replace(/\r\n/g, "\n").replace(/\u200b/g, "").trim();
  }

  // ---- Render Composer Footer Schedule Button ----

  function renderComposerScheduleButton(force) {
    ensureStyles();
    const rightSlot = findComposerRightSlot();
    if (!rightSlot) return;

    let btn = document.getElementById("mgy-composer-sched-btn");
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.id = "mgy-composer-sched-btn";
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.setAttribute("data-mgy-sched-ui", "1");
      btn.setAttribute("data-testid", "mgy-desktop-schedule-btn");
      if (IS_RTL) btn.setAttribute("dir", "rtl");
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        openScheduleModal({ mode: "create" });
      });
    }

    const ctxBtn = document.getElementById("mgy-composer-ctx-btn");
    const targetBefore = (ctxBtn && ctxBtn.parentElement === rightSlot) ? ctxBtn : rightSlot.lastElementChild;
    if (btn.parentElement !== rightSlot || (targetBefore && btn.nextElementSibling !== targetBefore)) {
      rightSlot.insertBefore(btn, targetBefore || null);
    }

    const cid = getActiveCascadeId();
    const isNewChat = !cid && Boolean(findMainComposerBox());
    if (!cid && !isNewChat) {
      btn.style.display = "none";
      state.lastBtnSig = "";
      return;
    }

    const count = cid ? state.items.length : 0;
    const errCount = cid ? state.items.filter((it) => isErrorStatus(it.status)).length : 0;
    const nextItem = cid ? (state.items.find((it) => it.status === "scheduled" || it.status === "dispatching") || null) : null;
    const nextLabel = nextItem ? formatTargetTime(nextItem.deliverAtMs) : "";
    const modalOpen = Boolean(state.modal);
    const scopeKeySig = cid || ("new:" + (getActiveProjectId() || "home"));
    const sig = `${scopeKeySig}:${count}:${errCount}:${nextLabel}:${modalOpen ? 1 : 0}`;

    btn.style.display = "inline-flex";
    if (!force && state.lastBtnSig === sig) return;
    state.lastBtnSig = sig;

    btn.classList.toggle("active", modalOpen);
    btn.classList.toggle("has-items", count > 0 && errCount === 0);
    btn.classList.toggle("has-error", errCount > 0);

    if (count > 0) {
      btn.title = nextLabel
        ? fmt("btnTipWithNext", { n: count, time: nextLabel })
        : fmt("btnTipCount", { n: count });
      btn.setAttribute("aria-label", btn.title);
      btn.innerHTML = `${ICONS.clock}<span class="mgy-sched-btn-badge"><span>${count}</span></span>`;
    } else {
      btn.title = fmt("title");
      btn.setAttribute("aria-label", fmt("title"));
      btn.innerHTML = ICONS.clock;
    }
  }

  // ---- Render Scheduled Messages Card Above Composer ----

  function renderScheduledCard(force) {
    ensureStyles();
    const anchor = findCardMountAnchor();
    let card = document.getElementById("mgy-scheduled-card");
    const cid = getActiveCascadeId();

    if (!anchor || !cid || state.items.length === 0) {
      if (card) {
        card.style.display = "none";
        card.textContent = "";
      }
      state.lastCardSig = "";
      return;
    }

    if (!card) {
      card = document.createElement("div");
      card.id = "mgy-scheduled-card";
      card.setAttribute("data-mgy-ai-ui", "1");
      card.setAttribute("data-mgy-sched-ui", "1");
      card.setAttribute("data-testid", "mgy-desktop-scheduled-card");
      if (IS_RTL) card.setAttribute("dir", "rtl");
    }

    if (card.parentElement !== anchor.mountParent || card.nextElementSibling !== anchor.cardOuter) {
      anchor.mountParent.insertBefore(card, anchor.cardOuter);
    }

    const errItems = state.items.filter((it) => isErrorStatus(it.status));
    const missedCount = errItems.filter((it) => it.status === "missed").length;
    const nextUpcoming = state.items.find((it) => it.status === "scheduled" || it.status === "dispatching") || null;
    const inFlightSig = Array.from(state.inFlightIds).sort().join(",");
    const expItemsSig = Array.from(state.expandedItemIds).sort().join(",");
    const minuteBucket = Math.floor(serverNowMs() / 15000);
    const itemsSig = state.items
      .map((it) => `${it.id}:${it.status}:${it.deliverAtMs}:${it.updatedAtMs || 0}:${it.text || ""}:${it.targetModelName || ""}:${it.attachmentCount || 0}:${it.lastError || ""}`)
      .join("|");
    const sig = `${cid}::${state.isExpanded ? 1 : 0}::${minuteBucket}::${inFlightSig}::${expItemsSig}::${itemsSig}`;

    card.style.display = "flex";
    card.classList.toggle("is-collapsed", !state.isExpanded);
    card.classList.toggle("has-error", errItems.length > 0);

    if (!force && state.lastCardSig === sig) return;
    state.lastCardSig = sig;

    const statusBadge = (st) => {
      if (st === "dispatching") return { cls: "is-dispatching", label: fmt("statusDispatching") };
      if (st === "missed") return { cls: "is-missed", label: fmt("missed") };
      if (st === "failed") return { cls: "is-failed", label: fmt("statusFailed") };
      return { cls: "is-scheduled", label: fmt("statusScheduled") };
    };

    const itemsHtml = state.items
      .map((it) => {
        const badge = statusBadge(it.status);
        const isErr = isErrorStatus(it.status);
        const busy = state.inFlightIds.has(it.id) || it.status === "dispatching";
        const timeStr = it.status === "missed"
          ? fmt("missedWas", { time: formatTargetTime(it.deliverAtMs) })
          : formatTargetTime(it.deliverAtMs);
        const countdownHtml = it.status === "scheduled"
          ? `<span class="mgy-sched-countdown">· ${esc(formatCountdown(it.deliverAtMs))}</span>`
          : "";
        const modelHtml = it.targetModelName
          ? `<span class="mgy-sched-chip" title="${esc(it.targetModelName)}">${esc(it.targetModelName)}</span>`
          : "";
        const attCount = Number(it.attachmentCount || 0) || (Array.isArray(it.imageUrls) ? it.imageUrls.length : 0);
        const attHtml = attCount > 0
          ? `<span class="mgy-sched-chip">${ICONS.paperclip}<span>${esc(fmt("attachmentsLocked", { n: attCount }))}</span></span>`
          : "";
        const errHtml = isErr && it.lastError
          ? `<div class="mgy-sched-err-reason">${esc(it.lastError)}</div>`
          : "";
        const textCls = state.expandedItemIds.has(it.id) ? "mgy-sched-text is-expanded" : "mgy-sched-text";

        return `
          <div class="mgy-sched-item ${isErr ? "is-error" : ""}" data-sched-id="${esc(it.id)}">
            <div class="mgy-sched-item-main">
              <div class="mgy-sched-item-meta">
                <span class="mgy-sched-status ${badge.cls}">${esc(badge.label)}</span>
                <span class="mgy-sched-time">${esc(timeStr)}</span>
                ${countdownHtml}
                ${modelHtml}
                ${attHtml}
              </div>
              <div class="${textCls}" data-sched-toggle-text="${esc(it.id)}">${esc(it.text || "")}</div>
              ${errHtml}
            </div>
            <div class="mgy-sched-item-actions">
              <button type="button" class="mgy-sched-act-btn primary" data-sched-send-now="${esc(it.id)}" title="${esc(fmt("sendNow"))}" ${busy ? "disabled" : ""}>
                ${ICONS.send}<span>${esc(fmt("sendNow"))}</span>
              </button>
              <button type="button" class="mgy-sched-act-btn" data-sched-edit="${esc(it.id)}" title="${esc(fmt("editReschedule"))}" ${busy ? "disabled" : ""}>
                ${ICONS.edit}
              </button>
              <button type="button" class="mgy-sched-act-btn danger" data-sched-del="${esc(it.id)}" title="${esc(fmt("cancelSchedule"))}" ${busy ? "disabled" : ""}>
                ${ICONS.trash}
              </button>
            </div>
          </div>
        `;
      })
      .join("");

    const errBannerHtml = errItems.length > 0
      ? `<div class="mgy-sched-err-banner">${ICONS.alert}<span>${esc(fmt("errorBanner", { n: errItems.length }))}</span></div>`
      : "";

    const errPillText = errItems.length > 0
      ? (missedCount === errItems.length
          ? fmt("missedCount", { n: missedCount })
          : fmt("errorCount", { n: errItems.length }))
      : "";

    const nextPillHtml = nextUpcoming
      ? `<span class="mgy-sched-next-pill">${esc(fmt("nextTime", { time: formatTargetTime(nextUpcoming.deliverAtMs) }))}</span>`
      : "";

    card.innerHTML = `
      <div class="mgy-sched-card-body">
        ${errBannerHtml}
        <div class="mgy-sched-list">${itemsHtml}</div>
      </div>
      <div class="mgy-sched-card-footer">
        <div class="mgy-sched-footer-left">
          <span class="mgy-sched-footer-title">${ICONS.clockSm}<span>${esc(fmt("title"))}</span></span>
          <span class="mgy-sched-count-pill">${state.items.length}</span>
          ${errPillText ? `<span class="mgy-sched-err-pill">${esc(errPillText)}</span>` : ""}
          ${nextPillHtml}
        </div>
        <div class="mgy-sched-footer-right">
          <button type="button" class="mgy-sched-footer-btn" data-sched-add="1" title="${esc(fmt("scheduleBtn"))}">+ ${esc(fmt("scheduleBtn"))}</button>
          <button type="button" class="mgy-sched-footer-btn" data-sched-expand="1" title="${esc(fmt("toggleTitle"))}" aria-label="${esc(fmt("collapseAria"))}">
            <span>${esc(state.isExpanded ? fmt("collapse") : fmt("expand"))}</span>
            ${state.isExpanded ? ICONS.chevronDown : ICONS.chevronUp}
          </button>
        </div>
      </div>
    `;

    card.querySelectorAll("[data-sched-toggle-text]").forEach((el) => {
      el.addEventListener("click", (ev) => {
        ev.stopPropagation();
        const id = el.getAttribute("data-sched-toggle-text");
        if (!id) return;
        if (state.expandedItemIds.has(id)) state.expandedItemIds.delete(id);
        else state.expandedItemIds.add(id);
        renderScheduledCard(true);
      });
    });

    card.querySelectorAll("[data-sched-send-now]").forEach((btnEl) => {
      btnEl.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const id = btnEl.getAttribute("data-sched-send-now");
        const item = state.items.find((x) => x.id === id);
        if (item) sendItemNow(item);
      });
    });

    card.querySelectorAll("[data-sched-edit]").forEach((btnEl) => {
      btnEl.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const id = btnEl.getAttribute("data-sched-edit");
        const item = state.items.find((x) => x.id === id);
        if (item) openScheduleModal({ mode: "edit", item });
      });
    });

    card.querySelectorAll("[data-sched-del]").forEach((btnEl) => {
      btnEl.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const id = btnEl.getAttribute("data-sched-del");
        const item = state.items.find((x) => x.id === id);
        if (item) deleteItem(item);
      });
    });

    const addBtn = card.querySelector("[data-sched-add]");
    if (addBtn) {
      addBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        openScheduleModal({ mode: "create" });
      });
    }

    const expBtn = card.querySelector("[data-sched-expand]");
    if (expBtn) {
      expBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        state.isExpanded = !state.isExpanded;
        saveExpandedPref(cid, state.isExpanded);
        renderScheduledCard(true);
      });
    }
  }

  // ---- Schedule / Edit Modal ----

  function ensureModalDom() {
    ensureStyles();
    let bd = document.getElementById("mgy-sched-modal-backdrop");
    if (bd) return bd;

    bd = document.createElement("div");
    bd.id = "mgy-sched-modal-backdrop";
    bd.setAttribute("data-mgy-ai-ui", "1");
    bd.setAttribute("data-mgy-sched-ui", "1");
    if (IS_RTL) bd.setAttribute("dir", "rtl");
    bd.innerHTML = `
      <div id="mgy-sched-modal" role="dialog" aria-modal="true" aria-labelledby="mgy-sched-modal-title">
        <div class="mgy-sched-modal-hd">
          <div class="mgy-sched-modal-title" id="mgy-sched-modal-title"></div>
          <button type="button" class="mgy-sched-modal-close" data-modal-close="1" aria-label="${esc(fmt("close"))}">${ICONS.close}</button>
        </div>
        <div class="mgy-sched-modal-body">
          <div id="mgy-sched-modal-last-err" class="mgy-sched-err-box" style="display:none;"></div>
          <div id="mgy-sched-modal-native-warn" class="mgy-sched-warn-box" style="display:none;"></div>
          <div class="mgy-sched-field">
            <label class="mgy-sched-label" for="mgy-sched-text-input">${esc(fmt("promptLabel"))}</label>
            <textarea id="mgy-sched-text-input" class="mgy-sched-textarea" placeholder="${esc(fmt("promptPlaceholder"))}"></textarea>
          </div>
          <div id="mgy-sched-modal-atts" class="mgy-sched-att-strip" style="display:none;"></div>
          <div class="mgy-sched-field">
            <span class="mgy-sched-label">${esc(fmt("quickPresets"))}</span>
            <div id="mgy-sched-presets" class="mgy-sched-presets"></div>
          </div>
          <div class="mgy-sched-field">
            <span class="mgy-sched-label">${esc(fmt("customTime"))}</span>
            <div class="mgy-sched-dt-row">
              <input id="mgy-sched-date-input" type="date" class="mgy-sched-input" aria-label="${esc(fmt("dateLabel"))}" />
              <input id="mgy-sched-time-input" type="time" class="mgy-sched-input" aria-label="${esc(fmt("timeLabel"))}" />
            </div>
            <div id="mgy-sched-preview-line" class="mgy-sched-preview-line"></div>
          </div>
          <div class="mgy-sched-field">
            <label class="mgy-sched-label" for="mgy-sched-model-select">${esc(fmt("modelLabel"))}</label>
            <select id="mgy-sched-model-select" class="mgy-sched-select"></select>
          </div>
          <div id="mgy-sched-modal-submit-err" class="mgy-sched-err-box" style="display:none;"></div>
          <div id="mgy-sched-modal-policy" class="mgy-sched-policy"></div>
        </div>
        <div class="mgy-sched-modal-ft">
          <button type="button" class="mgy-sched-ft-btn" data-modal-close="1">${esc(fmt("cancel"))}</button>
          <button type="button" id="mgy-sched-submit-btn" class="mgy-sched-ft-btn primary"></button>
        </div>
      </div>
    `;

    bd.addEventListener("click", (ev) => {
      if (ev.target === bd) closeScheduleModal();
    });
    bd.querySelectorAll("[data-modal-close]").forEach((btnEl) => {
      btnEl.addEventListener("click", (ev) => {
        ev.preventDefault();
        closeScheduleModal();
      });
    });

    const modalEl = bd.querySelector("#mgy-sched-modal");
    modalEl.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape") {
        ev.preventDefault();
        ev.stopPropagation();
        closeScheduleModal();
        return;
      }
      if ((ev.metaKey || ev.ctrlKey) && ev.key === "Enter") {
        ev.preventDefault();
        ev.stopPropagation();
        submitScheduleModal();
        return;
      }
      ev.stopPropagation();
    });

    const textInput = bd.querySelector("#mgy-sched-text-input");
    textInput.addEventListener("input", () => {
      if (!state.modal) return;
      state.modal.text = textInput.value;
      clearModalSubmitError();
      updateModalPreviewAndValidity();
    });

    const dateInput = bd.querySelector("#mgy-sched-date-input");
    const timeInput = bd.querySelector("#mgy-sched-time-input");
    const onDateTimeChanged = () => {
      if (!state.modal) return;
      const ms = parseDateTimeInputs(dateInput.value, timeInput.value);
      state.modal.deliverAtMs = ms;
      state.modal.triggerKind = "custom";
      clearModalSubmitError();
      renderModalPresets();
      updateModalPreviewAndValidity();
    };
    dateInput.addEventListener("input", onDateTimeChanged);
    dateInput.addEventListener("change", onDateTimeChanged);
    timeInput.addEventListener("input", onDateTimeChanged);
    timeInput.addEventListener("change", onDateTimeChanged);

    const modelSel = bd.querySelector("#mgy-sched-model-select");
    modelSel.addEventListener("change", () => {
      if (!state.modal) return;
      state.modal.model = modelSel.value || "";
      const opt = modelSel.options[modelSel.selectedIndex];
      state.modal.targetModelName = (opt && opt.getAttribute("data-model-name")) || "";
      renderModalPresets();
    });

    const submitBtn = bd.querySelector("#mgy-sched-submit-btn");
    submitBtn.addEventListener("click", (ev) => {
      ev.preventDefault();
      submitScheduleModal();
    });

    document.body.appendChild(bd);
    return bd;
  }

  function clearModalSubmitError() {
    const el = document.getElementById("mgy-sched-modal-submit-err");
    if (el) {
      el.style.display = "none";
      el.textContent = "";
    }
  }

  function showModalSubmitError(msg) {
    const el = document.getElementById("mgy-sched-modal-submit-err");
    if (!el) return;
    el.innerHTML = `${ICONS.alert}<span>${esc(msg)}</span>`;
    el.style.display = "flex";
  }

  function renderModalAttachments() {
    const strip = document.getElementById("mgy-sched-modal-atts");
    if (!strip || !state.modal) return;
    const atts = Array.isArray(state.modal.syncedAttachments) ? state.modal.syncedAttachments : [];
    if (atts.length === 0) {
      strip.style.display = "none";
      strip.textContent = "";
      return;
    }
    strip.style.display = "flex";
    const summaryHtml = `<span style="font-size:11.5px;color:var(--mgy-sched-ink-2);display:inline-flex;align-items:center;gap:4px;">${ICONS.paperclip}<span>${esc(fmt("syncedIncluded", { n: atts.length }))}</span></span>`;
    const pillsHtml = atts
      .map(
        (a) => `
          <span class="mgy-sched-att-pill" title="${esc(a.filename || a.attachmentId)}">
            <span>${esc(a.filename || a.attachmentId)}</span>
            <button type="button" class="mgy-sched-att-remove" data-remove-att="${esc(a.attachmentId)}" title="${esc(fmt("removeAttTip"))}" aria-label="${esc(fmt("removeAttTip"))}">&times;</button>
          </span>
        `
      )
      .join("");
    strip.innerHTML = summaryHtml + pillsHtml;
    strip.querySelectorAll("[data-remove-att]").forEach((btnEl) => {
      btnEl.addEventListener("click", (ev) => {
        ev.preventDefault();
        if (!state.modal) return;
        const remId = btnEl.getAttribute("data-remove-att");
        state.modal.syncedAttachments = state.modal.syncedAttachments.filter((a) => a.attachmentId !== remId);
        renderModalAttachments();
        updateModalPreviewAndValidity();
      });
    });
  }

  function renderModalModelSelect() {
    const sel = document.getElementById("mgy-sched-model-select");
    if (!sel || !state.modal) return;
    const catalog = state.cachedModels;
    const models = catalog && Array.isArray(catalog.models) ? catalog.models : [];
    const currentVal = String(state.modal.model || "");

    const opts = [
      `<option value="" data-model-name="">${esc(fmt("keepCurrentModel"))}</option>`,
    ];
    let hasCurrentInList = currentVal === "";
    for (const m of models) {
      if (!m || !m.id) continue;
      if (m.id === currentVal) hasCurrentInList = true;
      const label = m.name || m.id;
      opts.push(
        `<option value="${esc(m.id)}" data-model-name="${esc(label)}">${esc(label)}</option>`
      );
    }
    if (currentVal && !hasCurrentInList) {
      const fallbackName = state.modal.targetModelName || currentVal;
      opts.push(
        `<option value="${esc(currentVal)}" data-model-name="${esc(fallbackName)}">${esc(fallbackName)}</option>`
      );
    }
    sel.innerHTML = opts.join("");
    sel.value = currentVal;
  }

  function renderModalPresets() {
    const container = document.getElementById("mgy-sched-presets");
    if (!container || !state.modal) return;
    const reset5hMs = resolveModel5hResetMs(state.modal.model);
    const tomorrowMs = computeTomorrowMorningMs();

    const presets = [
      { kind: "preset_15m", label: fmt("preset15m"), compute: () => serverNowMs() + 15 * 60 * 1000, enabled: true, sub: "" },
      { kind: "preset_1h", label: fmt("preset1h"), compute: () => serverNowMs() + 60 * 60 * 1000, enabled: true, sub: "" },
      { kind: "preset_3h", label: fmt("preset3h"), compute: () => serverNowMs() + 3 * 60 * 60 * 1000, enabled: true, sub: "" },
      {
        kind: "quota_reset_5h",
        label: fmt("preset5h"),
        compute: () => resolveModel5hResetMs(state.modal && state.modal.model),
        enabled: Boolean(reset5hMs),
        sub: reset5hMs ? formatTimeInputValue(reset5hMs) : "",
        title: reset5hMs ? formatTargetTime(reset5hMs) : fmt("quotaUnavailable"),
      },
      {
        kind: "tomorrow_morning",
        label: fmt("presetTomorrow"),
        compute: () => computeTomorrowMorningMs(),
        enabled: true,
        sub: formatTimeInputValue(tomorrowMs),
      },
    ];

    container.innerHTML = presets
      .map((p) => {
        const active = state.modal.triggerKind === p.kind;
        return `
          <button type="button" class="mgy-sched-preset-btn ${active ? "is-active" : ""}" data-preset-kind="${esc(p.kind)}" ${p.enabled ? "" : "disabled"} title="${esc(p.title || p.label)}">
            <span>${esc(p.label)}</span>
            ${p.sub ? `<span class="mgy-sched-preset-sub">${esc(p.sub)}</span>` : ""}
          </button>
        `;
      })
      .join("");

    container.querySelectorAll("[data-preset-kind]").forEach((btnEl) => {
      btnEl.addEventListener("click", (ev) => {
        ev.preventDefault();
        if (!state.modal) return;
        const kind = btnEl.getAttribute("data-preset-kind");
        const found = presets.find((x) => x.kind === kind);
        if (!found || !found.enabled) return;
        const nextMs = found.compute();
        if (!Number.isFinite(nextMs) || nextMs <= 0) return;
        state.modal.deliverAtMs = nextMs;
        state.modal.triggerKind = kind;
        const dateInp = document.getElementById("mgy-sched-date-input");
        const timeInp = document.getElementById("mgy-sched-time-input");
        if (dateInp) dateInp.value = formatDateInputValue(nextMs);
        if (timeInp) timeInp.value = formatTimeInputValue(nextMs);
        clearModalSubmitError();
        renderModalPresets();
        updateModalPreviewAndValidity();
      });
    });
  }

  function updateModalPreviewAndValidity() {
    if (!state.modal) return;
    const previewEl = document.getElementById("mgy-sched-preview-line");
    const submitBtn = document.getElementById("mgy-sched-submit-btn");
    const check = validateDeliverAt(state.modal.deliverAtMs);
    const hasContent =
      Boolean(String(state.modal.text || "").trim()) ||
      (Array.isArray(state.modal.syncedAttachments) && state.modal.syncedAttachments.length > 0) ||
      Boolean(state.modal.existingAttachmentCount > 0);

    if (previewEl) {
      if (!check.ok) {
        previewEl.classList.add("is-invalid");
        previewEl.textContent = check.error;
      } else {
        previewEl.classList.remove("is-invalid");
        previewEl.textContent = `${formatTargetTime(state.modal.deliverAtMs)} · ${formatCountdown(state.modal.deliverAtMs)}`;
      }
    }
    if (submitBtn) {
      submitBtn.disabled = Boolean(state.modal.submitting || !check.ok || !hasContent);
      if (state.modal.submitting) {
        submitBtn.textContent = state.modal.mode === "edit" ? fmt("savingBtn") : fmt("schedulingBtn");
      } else {
        submitBtn.textContent = state.modal.mode === "edit" ? fmt("save") : fmt("scheduleBtn");
      }
    }
  }

  function openScheduleModal(opts) {
    const cid = getActiveCascadeId();
    const mode = opts && opts.mode === "edit" && opts.item ? "edit" : "create";
    const item = mode === "edit" ? opts.item : null;
    if (mode === "edit" && !cid && !(item && item.cascadeId)) return;
    const isNewChat = mode === "create" && !cid;

    let initialText = "";
    let syncedAttachments = [];
    let draftScopeKey = "";
    let projectId = isNewChat ? getActiveProjectId() : "";
    let capturedFromComposer = false;
    let hasNativeWarn = false;
    let initialDeliverAt = serverNowMs() + 60 * 60 * 1000;
    let initialTrigger = "preset_1h";
    let initialModel = "";
    let initialModelName = "";
    let existingAttachmentCount = 0;

    if (mode === "edit" && item) {
      initialText = String(item.text || "");
      const existingDeliver = Number(item.deliverAtMs || 0);
      if (existingDeliver >= serverNowMs() + MIN_LEAD_MS) {
        initialDeliverAt = existingDeliver;
        initialTrigger = item.triggerKind || "custom";
      } else {
        initialDeliverAt = serverNowMs() + 15 * 60 * 1000;
        initialTrigger = "preset_15m";
      }
      initialModel = String(item.targetModel || "");
      initialModelName = String(item.targetModelName || "");
      existingAttachmentCount = Number(item.attachmentCount || 0) || (Array.isArray(item.imageUrls) ? item.imageUrls.length : 0);
    } else {
      const draftsBridge = window.__MGY_DESKTOP_DRAFTS__;
      if (draftsBridge && typeof draftsBridge.captureComposerForSchedule === "function") {
        const snap = draftsBridge.captureComposerForSchedule(cid);
        if (snap) {
          initialText = String(snap.text || "");
          syncedAttachments = Array.isArray(snap.syncedAttachments) ? snap.syncedAttachments.slice() : [];
          draftScopeKey = String(snap.scopeKey || (cid ? ("conv:" + cid) : (projectId ? ("new:project:" + projectId) : "new:home")));
          if (isNewChat && !projectId && snap.projectId) {
            projectId = String(snap.projectId || "").trim();
          }
          capturedFromComposer = Boolean(initialText.trim() || syncedAttachments.length > 0);
          hasNativeWarn = Boolean(snap.hasUnsyncedNativeAttachments || snap.hasContextMentions);
        }
      } else {
        initialText = readFallbackComposerText();
        draftScopeKey = cid ? ("conv:" + cid) : (projectId ? ("new:project:" + projectId) : "new:home");
        capturedFromComposer = Boolean(initialText.trim());
      }
    }

    state.modal = {
      mode,
      cascadeId: cid || (item ? String(item.cascadeId || "") : ""),
      isNewChat,
      projectId,
      editingId: item ? item.id : "",
      editingItem: item,
      text: initialText,
      deliverAtMs: initialDeliverAt,
      triggerKind: initialTrigger,
      model: initialModel,
      targetModelName: initialModelName,
      syncedAttachments,
      existingAttachmentCount,
      draftScopeKey,
      capturedFromComposer,
      hasNativeWarn,
      submitting: false,
    };

    const bd = ensureModalDom();
    const titleEl = bd.querySelector("#mgy-sched-modal-title");
    if (titleEl) {
      titleEl.innerHTML = `${ICONS.clock}<span>${esc(mode === "edit" ? fmt("editTitle") : fmt("title"))}</span>`;
    }

    const lastErrEl = bd.querySelector("#mgy-sched-modal-last-err");
    if (lastErrEl) {
      if (mode === "edit" && item && isErrorStatus(item.status) && item.lastError) {
        lastErrEl.innerHTML = `${ICONS.alert}<span>${esc(fmt("lastFailedHint", { reason: item.lastError }))}</span>`;
        lastErrEl.style.display = "flex";
      } else {
        lastErrEl.style.display = "none";
        lastErrEl.textContent = "";
      }
    }

    const nativeWarnEl = bd.querySelector("#mgy-sched-modal-native-warn");
    if (nativeWarnEl) {
      if (mode === "create" && hasNativeWarn) {
        nativeWarnEl.innerHTML = `${ICONS.alert}<span>${esc(fmt("nativeWarn"))}</span>`;
        nativeWarnEl.style.display = "flex";
      } else {
        nativeWarnEl.style.display = "none";
        nativeWarnEl.textContent = "";
      }
    }

    const textInput = bd.querySelector("#mgy-sched-text-input");
    if (textInput) textInput.value = initialText;
    const dateInput = bd.querySelector("#mgy-sched-date-input");
    const timeInput = bd.querySelector("#mgy-sched-time-input");
    if (dateInput) dateInput.value = formatDateInputValue(initialDeliverAt);
    if (timeInput) timeInput.value = formatTimeInputValue(initialDeliverAt);

    const policyEl = bd.querySelector("#mgy-sched-modal-policy");
    if (policyEl) {
      const graceMin = Math.max(1, Math.round((Number(state.graceWindowSec) || 1200) / 60));
      policyEl.textContent = fmt("gracePolicy", { m: graceMin });
    }

    clearModalSubmitError();
    renderModalAttachments();
    renderModalModelSelect();
    renderModalPresets();
    updateModalPreviewAndValidity();

    bd.classList.add("is-open");
    renderComposerScheduleButton(true);

    refreshQuotasIfNeeded(false);
    refreshModelsIfNeeded(false);

    if (textInput) {
      setTimeout(() => {
        try {
          textInput.focus();
          textInput.setSelectionRange(textInput.value.length, textInput.value.length);
        } catch (_) {}
      }, 20);
    }
  }

  function closeScheduleModal() {
    state.modal = null;
    const bd = document.getElementById("mgy-sched-modal-backdrop");
    if (bd) bd.classList.remove("is-open");
    renderComposerScheduleButton(true);
  }

  async function submitScheduleModal() {
    const m = state.modal;
    if (!m || m.submitting) return;
    const editedText = String(m.text || "").trim();
    const hasAtts = (Array.isArray(m.syncedAttachments) && m.syncedAttachments.length > 0) || m.existingAttachmentCount > 0;
    if (!editedText && !hasAtts) {
      showModalSubmitError(fmt("errEmpty"));
      return;
    }
    const check = validateDeliverAt(m.deliverAtMs);
    if (!check.ok) {
      showModalSubmitError(check.error);
      return;
    }

    m.submitting = true;
    clearModalSubmitError();
    updateModalPreviewAndValidity();

    try {
      if (m.mode === "edit" && m.editingId) {
        const resp = await fetch(
          `${SCHED_ENDPOINT}/${encodeURIComponent(m.editingId)}?cascadeId=${encodeURIComponent(m.cascadeId)}`,
          {
            method: "PUT",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              text: editedText,
              deliverAtMs: Math.round(m.deliverAtMs),
              triggerKind: m.triggerKind || "custom",
              model: m.model || "",
              targetModelName: m.targetModelName || "",
            }),
          }
        );
        const data = await resp.json().catch(() => null);
        if (!resp.ok || !data || data.ok === false) {
          throw new Error((data && data.error) || `HTTP ${resp.status}`);
        }
        if (data.item) {
          state.items = sortItems([...state.items.filter((it) => it.id !== data.item.id), data.item]);
          syncCountdownTimer();
        }
        closeScheduleModal();
        renderComposerScheduleButton(true);
        renderScheduledCard(true);
        showToast(fmt("toastUpdated"), false);
      } else {
        const part = partitionSyncedAttachments(m.syncedAttachments);
        const payload = {
          deliverAtMs: Math.round(m.deliverAtMs),
          triggerKind: m.triggerKind || "custom",
          text: editedText,
        };
        if (m.isNewChat) {
          payload.createNew = true;
          payload.projectId = m.projectId || "outside-of-project";
        } else {
          payload.cascadeId = m.cascadeId;
        }
        if (editedText) {
          payload.items = [{ text: editedText }];
        }
        if (m.model) {
          payload.model = m.model;
          if (m.targetModelName) payload.targetModelName = m.targetModelName;
        }
        if (part.mediaAttachmentIds.length > 0) {
          payload.mediaAttachmentIds = part.mediaAttachmentIds;
        }
        if (part.attachments.length > 0) {
          payload.attachments = part.attachments;
        }
        const shouldConsumeComposerDraft = Boolean(m.capturedFromComposer && m.draftScopeKey);
        if (shouldConsumeComposerDraft) {
          payload.draftScopeKey = m.draftScopeKey;
        }

        const postUrl = m.isNewChat
          ? SCHED_ENDPOINT
          : `${SCHED_ENDPOINT}?cascadeId=${encodeURIComponent(m.cascadeId)}`;
        const resp = await fetch(postUrl, {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        const data = await resp.json().catch(() => null);
        if (!resp.ok || !data || data.ok === false) {
          throw new Error((data && data.error) || `HTTP ${resp.status}`);
        }
        if (typeof data.graceWindowSec === "number" && data.graceWindowSec > 0) {
          state.graceWindowSec = data.graceWindowSec;
        }
        const newCid = String((data && (data.cascadeId || (data.item && data.item.cascadeId))) || m.cascadeId || "").trim();
        if (shouldConsumeComposerDraft) {
          const draftsBridge = window.__MGY_DESKTOP_DRAFTS__;
          if (draftsBridge && typeof draftsBridge.clearComposerAfterScheduled === "function") {
            draftsBridge.clearComposerAfterScheduled(m.isNewChat ? "" : m.cascadeId, m.draftScopeKey);
          }
        }
        const scheduledTimeLabel = formatTargetTime(m.deliverAtMs);
        closeScheduleModal();
        if (m.isNewChat && newCid) {
          navigateToConversation(newCid);
          onRouteChanged();
          if (data.item) {
            state.cascadeId = newCid;
            state.items = sortItems([data.item]);
            state.isExpanded = true;
            saveExpandedPref(newCid, true);
            syncCountdownTimer();
          }
          renderComposerScheduleButton(true);
          renderScheduledCard(true);
        } else {
          if (data.item) {
            state.items = sortItems([...state.items.filter((it) => it.id !== data.item.id), data.item]);
            state.isExpanded = true;
            saveExpandedPref(m.cascadeId, true);
            syncCountdownTimer();
          }
          renderComposerScheduleButton(true);
          renderScheduledCard(true);
        }
        showToast(fmt("toastScheduled", { time: scheduledTimeLabel }), false);
      }
    } catch (err) {
      if (state.modal === m) {
        m.submitting = false;
        showModalSubmitError((err && err.message) || fmt("actionFailed"));
        updateModalPreviewAndValidity();
      }
    }
  }

  // ---- Route & Realtime Events Integration ----

  function onRouteChanged() {
    const nextCid = getActiveCascadeId();
    if (nextCid === state.cascadeId) return;
    state.cascadeId = nextCid;
    state.items = [];
    state.expandedItemIds.clear();
    state.lastFetchedAt = 0;
    state.lastBtnSig = "";
    state.lastCardSig = "";
    if (state.modal && state.modal.cascadeId !== nextCid) {
      closeScheduleModal();
    }
    state.isExpanded = loadExpandedPref(nextCid);
    syncCountdownTimer();
    renderComposerScheduleButton(true);
    renderScheduledCard(true);
    if (nextCid) {
      fetchScheduledPrompts(nextCid, true);
    }
  }

  function deltaMentionsCascade(delta, cid) {
    if (!delta || typeof delta !== "object" || !cid) return true;
    const checkArr = (arr) =>
      Array.isArray(arr) &&
      arr.some((it) => {
        if (!it) return false;
        if (typeof it === "string") return it === cid;
        return it.cascadeId === cid || it.id === cid;
      });
    if (delta.upserted || delta.updated || delta.removed || delta.deleted) {
      return (
        checkArr(delta.upserted) ||
        checkArr(delta.updated) ||
        checkArr(delta.removed) ||
        checkArr(delta.deleted)
      );
    }
    return true;
  }

  let eventsUnsub = null;

  function connectEventsBus() {
    if (eventsUnsub) return;
    if (typeof window.__MGY_GET_EVENTS_BUS__ !== "function") return;
    const bus = window.__MGY_GET_EVENTS_BUS__();
    if (!bus || typeof bus.subscribe !== "function") return;
    eventsUnsub = bus.subscribe((msg) => {
      if (!msg || typeof msg !== "object") return;
      if (msg.type === "quota_changed") {
        state.lastQuotaFetchAt = 0;
        if (state.modal) refreshQuotasIfNeeded(true);
        return;
      }
      if (msg.type === "account_switched") {
        state.lastQuotaFetchAt = 0;
        state.lastModelsFetchAt = 0;
        if (state.modal) {
          refreshQuotasIfNeeded(true);
          refreshModelsIfNeeded(true);
        }
        return;
      }
      const cid = getActiveCascadeId();
      if (!cid) return;
      if (msg.type === "summaries_delta") {
        if (deltaMentionsCascade(msg.summariesDelta, cid)) {
          scheduleRefresh(300);
        }
      } else if (msg.type === "hello" || msg.type === "changed") {
        scheduleRefresh(350);
      } else if (msg.type === "alert" && msg.alert && (!msg.alert.cascadeId || msg.alert.cascadeId === cid)) {
        scheduleRefresh(200);
      }
    });
  }

  let domRafPending = false;

  function onDomMutated() {
    if (domRafPending) return;
    domRafPending = true;
    requestAnimationFrame(() => {
      domRafPending = false;
      onRouteChanged();
      renderComposerScheduleButton(false);
      renderScheduledCard(false);
    });
  }

  function patchHistoryNavigation() {
    try {
      if (typeof history !== "undefined" && typeof history.pushState === "function") {
        const origPush = history.pushState;
        history.pushState = function () {
          const ret = origPush.apply(this, arguments);
          onRouteChanged();
          return ret;
        };
      }
      if (typeof history !== "undefined" && typeof history.replaceState === "function") {
        const origReplace = history.replaceState;
        history.replaceState = function () {
          const ret = origReplace.apply(this, arguments);
          onRouteChanged();
          return ret;
        };
      }
    } catch (_) {}
    window.addEventListener("popstate", () => onRouteChanged());
  }

  function boot() {
    ensureStyles();
    patchHistoryNavigation();
    onRouteChanged();
    renderComposerScheduleButton(true);
    renderScheduledCard(true);
    connectEventsBus();

    // Retry subscribing briefly in case script load order initializes __MGY_GET_EVENTS_BUS__ slightly later
    if (!eventsUnsub) {
      setTimeout(connectEventsBus, 600);
      setTimeout(connectEventsBus, 2000);
    }

    const obs = new MutationObserver((mutations) => {
      for (let i = 0; i < mutations.length; i++) {
        const t = mutations[i].target;
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-sched-ui="1"]')) continue;
        onDomMutated();
        return;
      }
    });
    if (document.documentElement) {
      obs.observe(document.documentElement, { childList: true, subtree: true });
    }

    document.addEventListener("visibilitychange", () => {
      if (!document.hidden && getActiveCascadeId()) {
        fetchScheduledPrompts(getActiveCascadeId(), false);
      }
    });
  }

  // Expose testable helpers on window.__MGY_DESKTOP_SCHEDULED__
  try {
    window.__MGY_DESKTOP_SCHEDULED__ = {
      LOCALE_KEY,
      IS_RTL,
      I18N_DICTS,
      state,
      fmt,
      sortItems,
      validateDeliverAt,
      formatTargetTime,
      formatCountdown,
      parseDateTimeInputs,
      resolveModel5hResetMs,
      partitionSyncedAttachments,
      deltaMentionsCascade,
      fetchScheduledPrompts,
      openScheduleModal,
      closeScheduleModal,
      submitScheduleModal,
      sendItemNow,
      deleteItem,
      renderComposerScheduleButton,
      renderScheduledCard,
      onRouteChanged,
    };
  } catch (_) {}

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
