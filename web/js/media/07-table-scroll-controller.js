// Desktop mouse & keyboard horizontal scroll controller for wide Markdown tables (.table-wrapper).
// Tier-2 implicit progressive enhancement: zero visible chrome/buttons, zero new i18n keys, strict-CSP compliant.

(function () {
  "use strict";

  const TABLE_WRAPPER_SELECTOR = ".table-wrapper";
  const PAN_DRAG_THRESHOLD_PX = 4;
  const PAN_CLICK_SUPPRESS_MS = 180;
  const OVERFLOW_EPSILON_PX = 1;
  const EDGE_EPSILON_PX = 1;
  const DEFAULT_LINE_PX = 16;

  const observedWrappers = typeof WeakSet === "function" ? new WeakSet() : new Set();
  const wheelBoundWrappers = typeof WeakSet === "function" ? new WeakSet() : new Set();
  const scrollBoundWrappers = typeof WeakSet === "function" ? new WeakSet() : new Set();
  const scrollRafPending = typeof WeakSet === "function" ? new WeakSet() : new Set();
  const panTimestamps = typeof WeakMap === "function" ? new WeakMap() : new Map();

  let resizeObserver = null;
  let globalListenersBound = false;
  let resizeSyncTimer = 0;
  let panState = null;
  let pendingSyncRaf = 0;
  const pendingSyncRoots = new Set();

  function nowMs() {
    return Date.now();
  }

  function isElementNode(node) {
    return Boolean(node && node.nodeType === 1);
  }

  function toElement(node) {
    if (!node) return null;
    if (node.nodeType === 1) return node;
    return node.parentElement && node.parentElement.nodeType === 1 ? node.parentElement : null;
  }

  function isEditableTarget(target) {
    const el = toElement(target);
    if (!el) return false;
    const tag = String(el.tagName || "").toUpperCase();
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return true;
    if (el.isContentEditable) return true;
    if (typeof el.getAttribute === "function") {
      const ce = el.getAttribute("contenteditable");
      if (ce === "" || ce === "true" || ce === "plaintext-only") return true;
    }
    return false;
  }

  function hasActiveTextSelection() {
    if (typeof window === "undefined" || typeof window.getSelection !== "function") return false;
    try {
      const sel = window.getSelection();
      if (!sel || sel.isCollapsed) return false;
      return String(sel.toString() || "").length > 0;
    } catch (_) {
      return false;
    }
  }

  function prefersReducedMotion() {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") return false;
    try {
      return Boolean(window.matchMedia("(prefers-reduced-motion: reduce)").matches);
    } catch (_) {
      return false;
    }
  }

  function getScrollBehavior() {
    return prefersReducedMotion() ? "auto" : "smooth";
  }

  function isRtlElement(el) {
    if (!el) return false;
    if (typeof window !== "undefined" && typeof window.getComputedStyle === "function") {
      try {
        const dir = window.getComputedStyle(el)?.direction;
        if (dir) return dir.toLowerCase() === "rtl";
      } catch (_) {}
    }
    if (typeof el.getAttribute === "function") {
      const attrDir = String(el.getAttribute("dir") || "").toLowerCase();
      if (attrDir === "rtl" || attrDir === "ltr") return attrDir === "rtl";
    }
    if (typeof document !== "undefined" && document.documentElement && typeof document.documentElement.getAttribute === "function") {
      return String(document.documentElement.getAttribute("dir") || "").toLowerCase() === "rtl";
    }
    return false;
  }

  function getHorizontalScrollMetrics(wrapper) {
    if (!wrapper) {
      return {
        scrollable: false,
        maxScroll: 0,
        scrollLeft: 0,
        distFromStart: 0,
        distFromEnd: 0,
        canScrollStart: false,
        canScrollEnd: false,
        canMoveLeft: false,
        canMoveRight: false,
        isRtl: false,
      };
    }
    const clientWidth = Number(wrapper.clientWidth) || 0;
    const scrollWidth = Number(wrapper.scrollWidth) || 0;
    const maxScroll = clientWidth > 0 ? Math.max(0, scrollWidth - clientWidth) : 0;
    const scrollable = clientWidth > 0 && maxScroll > OVERFLOW_EPSILON_PX;
    const isRtl = isRtlElement(wrapper);
    const rawScrollLeft = Number(wrapper.scrollLeft) || 0;

    let distFromStart = 0;
    let distFromEnd = 0;
    if (scrollable) {
      if (isRtl) {
        // Modern CSSOM View RTL scrollLeft ranges from 0 (logical start / visual right) to -maxScroll (logical end / visual left).
        distFromStart = Math.min(maxScroll, Math.max(0, rawScrollLeft <= 0 ? -rawScrollLeft : maxScroll - rawScrollLeft));
        distFromEnd = Math.max(0, maxScroll - distFromStart);
      } else {
        distFromStart = Math.min(maxScroll, Math.max(0, rawScrollLeft));
        distFromEnd = Math.max(0, maxScroll - distFromStart);
      }
    }

    const canScrollStart = scrollable && distFromStart > EDGE_EPSILON_PX;
    const canScrollEnd = scrollable && distFromEnd > EDGE_EPSILON_PX;
    const canMoveLeft = isRtl ? canScrollEnd : canScrollStart;
    const canMoveRight = isRtl ? canScrollStart : canScrollEnd;

    return {
      scrollable,
      maxScroll,
      scrollLeft: rawScrollLeft,
      distFromStart,
      distFromEnd,
      canScrollStart,
      canScrollEnd,
      canMoveLeft,
      canMoveRight,
      isRtl,
    };
  }

  function deriveTableAriaLabel(wrapper) {
    if (!wrapper || typeof wrapper.querySelectorAll !== "function") return "";
    const headers = wrapper.querySelectorAll("thead th");
    if (!headers || headers.length === 0) return "";
    const parts = [];
    for (let i = 0; i < headers.length && parts.length < 3; i++) {
      const txt = String(headers[i]?.textContent || "").replace(/\s+/g, " ").trim();
      if (txt) parts.push(txt);
    }
    if (parts.length === 0) return "";
    const joined = parts.join(" / ");
    return joined.length > 80 ? `${joined.slice(0, 77)}...` : joined;
  }

  function setOrRemoveAttr(el, name, value) {
    if (!el || typeof el.setAttribute !== "function") return;
    const cur = typeof el.getAttribute === "function" ? el.getAttribute(name) : null;
    if (value === null || value === undefined || value === "") {
      if (cur !== null && typeof el.removeAttribute === "function") {
        el.removeAttribute(name);
      }
      return;
    }
    const str = String(value);
    if (cur !== str) {
      el.setAttribute(name, str);
    }
  }

  function computeEdgeMetricsFromScrollLeft(m, rawScrollLeft) {
    if (!m || !m.scrollable) {
      return {
        canScrollStart: false,
        canScrollEnd: false,
        canMoveLeft: false,
        canMoveRight: false,
      };
    }
    const maxScroll = m.maxScroll;
    let distFromStart = 0;
    if (m.isRtl) {
      distFromStart = Math.min(maxScroll, Math.max(0, rawScrollLeft <= 0 ? -rawScrollLeft : maxScroll - rawScrollLeft));
    } else {
      distFromStart = Math.min(maxScroll, Math.max(0, rawScrollLeft));
    }
    const distFromEnd = Math.max(0, maxScroll - distFromStart);
    const canScrollStart = distFromStart > EDGE_EPSILON_PX;
    const canScrollEnd = distFromEnd > EDGE_EPSILON_PX;
    return {
      canScrollStart,
      canScrollEnd,
      canMoveLeft: m.isRtl ? canScrollEnd : canScrollStart,
      canMoveRight: m.isRtl ? canScrollStart : canScrollEnd,
    };
  }

  function syncScrollEdges(wrapper, metrics = null) {
    if (!wrapper) return;
    const m = metrics || getHorizontalScrollMetrics(wrapper);
    setOrRemoveAttr(wrapper, "data-can-scroll-start", m.canScrollStart ? "1" : null);
    setOrRemoveAttr(wrapper, "data-can-scroll-end", m.canScrollEnd ? "1" : null);
  }

  function normalizeDeltaValue(rawDelta, deltaMode, clientWidth) {
    const val = Number(rawDelta);
    if (!Number.isFinite(val) || val === 0) return 0;
    const mode = Number(deltaMode) || 0;
    if (mode === 1) return val * DEFAULT_LINE_PX;
    if (mode === 2) return val * Math.max(120, Math.round((Number(clientWidth) || 320) * 0.85));
    return val;
  }

  function normalizeWheelDelta(e, clientWidth) {
    if (!e) return 0;
    const rawX = Number(e.deltaX) || 0;
    const rawY = Number(e.deltaY) || 0;
    if (Math.abs(rawX) >= Math.abs(rawY) && rawX !== 0) {
      return normalizeDeltaValue(rawX, e.deltaMode, clientWidth);
    }
    return normalizeDeltaValue(rawY, e.deltaMode, clientWidth);
  }

  function computeKeyStep(wrapper, shiftKey = false) {
    const cw = Math.max(120, Number(wrapper?.clientWidth) || 320);
    if (shiftKey) {
      return Math.max(120, Math.round(cw * 0.75));
    }
    return Math.max(72, Math.round(cw * 0.18));
  }

  function clampTargetScrollLeft(wrapper, targetLeft, metrics = null) {
    const m = metrics || getHorizontalScrollMetrics(wrapper);
    if (!m.scrollable) return 0;
    if (m.isRtl) {
      return Math.max(-m.maxScroll, Math.min(0, targetLeft));
    }
    return Math.max(0, Math.min(m.maxScroll, targetLeft));
  }

  function scrollWrapperBy(wrapper, dx, behavior = "auto", metrics = null) {
    if (!wrapper || !Number.isFinite(dx) || dx === 0) return null;
    const m = metrics || getHorizontalScrollMetrics(wrapper);
    if (!m.scrollable) return null;
    const next = clampTargetScrollLeft(wrapper, (m.scrollLeft || 0) + dx, m);
    if (behavior === "smooth" && typeof wrapper.scrollBy === "function") {
      wrapper.scrollBy({ left: dx, behavior: "smooth" });
      return next;
    }
    wrapper.scrollLeft = next;
    return next;
  }

  function scrollWrapperTo(wrapper, targetLeft, behavior = "auto", metrics = null) {
    if (!wrapper || !Number.isFinite(targetLeft)) return null;
    const m = metrics || getHorizontalScrollMetrics(wrapper);
    if (!m.scrollable) return null;
    const clamped = clampTargetScrollLeft(wrapper, targetLeft, m);
    if (behavior === "smooth" && typeof wrapper.scrollTo === "function") {
      wrapper.scrollTo({ left: clamped, behavior: "smooth" });
      return clamped;
    }
    wrapper.scrollLeft = clamped;
    return clamped;
  }

  function handleWheel(wrapper, e) {
    if (!wrapper || !e) return false;
    if (e.ctrlKey || e.metaKey || e.altKey) return false;
    // Never hijack plain vertical scrolling; only normalize explicit Shift + Wheel horizontal scroll.
    if (!e.shiftKey) return false;
    const m = getHorizontalScrollMetrics(wrapper);
    if (!m.scrollable) return false;

    const dx = normalizeWheelDelta(e, wrapper.clientWidth);
    if (!dx) return false;

    e.preventDefault();
    e.stopPropagation();
    const canMove = dx < 0 ? m.canMoveLeft : m.canMoveRight;
    if (canMove) {
      const nextLeft = scrollWrapperBy(wrapper, dx, "auto", m);
      if (nextLeft !== null) {
        syncScrollEdges(wrapper, computeEdgeMetricsFromScrollLeft(m, nextLeft));
      }
    }
    return true;
  }

  function ensureWrapperListeners(wrapper) {
    if (!wrapper || typeof wrapper.addEventListener !== "function") return;
    if (!wheelBoundWrappers.has(wrapper)) {
      wheelBoundWrappers.add(wrapper);
      wrapper.addEventListener("wheel", (e) => {
        handleWheel(wrapper, e);
      }, { passive: false });
    }
    if (!scrollBoundWrappers.has(wrapper)) {
      scrollBoundWrappers.add(wrapper);
      wrapper.addEventListener("scroll", () => {
        if (scrollRafPending.has(wrapper)) return;
        scrollRafPending.add(wrapper);
        const flush = () => {
          scrollRafPending.delete(wrapper);
          if (wrapper.isConnected !== false) {
            syncScrollEdges(wrapper);
          }
        };
        if (typeof requestAnimationFrame === "function") {
          requestAnimationFrame(flush);
        } else {
          flush();
        }
      }, { passive: true });
    }
  }

  function ensureResizeObserver() {
    if (resizeObserver || typeof ResizeObserver !== "function") return resizeObserver;
    resizeObserver = new ResizeObserver((entries) => {
      if (!entries) return;
      const seen = new Set();
      const wrappers = [];
      for (let i = 0; i < entries.length; i++) {
        const target = entries[i]?.target;
        if (!target) continue;
        if (target.isConnected === false) {
          try {
            if (typeof resizeObserver.unobserve === "function") {
              resizeObserver.unobserve(target);
            }
          } catch (_) {}
          observedWrappers.delete(target);
          continue;
        }
        const wrapper = target.classList?.contains("table-wrapper")
          ? target
          : target.closest?.(TABLE_WRAPPER_SELECTOR);
        if (wrapper && !seen.has(wrapper)) {
          seen.add(wrapper);
          wrappers.push(wrapper);
        }
      }
      if (wrappers.length > 0) {
        syncBatch(wrappers);
      }
    });
    return resizeObserver;
  }

  function observeWrapper(wrapper) {
    if (!wrapper || observedWrappers.has(wrapper)) return;
    observedWrappers.add(wrapper);
    const ro = ensureResizeObserver();
    if (ro) {
      try {
        ro.observe(wrapper);
        const table = wrapper.querySelector?.("table");
        if (table) ro.observe(table);
      } catch (_) {}
    }
  }

  function applySyncedWrapper(wrapper, m, ariaLabel) {
    observeWrapper(wrapper);
    if (m.scrollable) {
      setOrRemoveAttr(wrapper, "data-scrollable-x", "1");
      setOrRemoveAttr(wrapper, "tabindex", "0");
      if (ariaLabel) {
        setOrRemoveAttr(wrapper, "role", "region");
        setOrRemoveAttr(wrapper, "aria-label", ariaLabel);
        setOrRemoveAttr(wrapper, "data-mgy-table-region", "1");
      } else if (wrapper.getAttribute?.("data-mgy-table-region") === "1") {
        setOrRemoveAttr(wrapper, "role", null);
        setOrRemoveAttr(wrapper, "aria-label", null);
        setOrRemoveAttr(wrapper, "data-mgy-table-region", null);
      }
      ensureWrapperListeners(wrapper);
      syncScrollEdges(wrapper, m);
      return true;
    }

    setOrRemoveAttr(wrapper, "data-scrollable-x", null);
    setOrRemoveAttr(wrapper, "data-can-scroll-start", null);
    setOrRemoveAttr(wrapper, "data-can-scroll-end", null);
    if (wrapper.getAttribute?.("tabindex") === "0") {
      setOrRemoveAttr(wrapper, "tabindex", null);
    }
    if (wrapper.getAttribute?.("data-mgy-table-region") === "1") {
      setOrRemoveAttr(wrapper, "role", null);
      setOrRemoveAttr(wrapper, "aria-label", null);
      setOrRemoveAttr(wrapper, "data-mgy-table-region", null);
    }
    return false;
  }

  function syncBatch(wrappers) {
    if (!wrappers || wrappers.length === 0) return 0;
    // Phase 1: batch all layout/style reads before any DOM attribute mutations to avoid N forced reflows.
    const measured = [];
    for (let i = 0; i < wrappers.length; i++) {
      const wrapper = wrappers[i];
      if (!wrapper || wrapper.isConnected === false) continue;
      const m = getHorizontalScrollMetrics(wrapper);
      const ariaLabel = m.scrollable ? deriveTableAriaLabel(wrapper) : "";
      measured.push({ wrapper, m, ariaLabel });
    }
    // Phase 2: apply DOM attribute writes & listeners.
    let count = 0;
    for (let i = 0; i < measured.length; i++) {
      const entry = measured[i];
      if (applySyncedWrapper(entry.wrapper, entry.m, entry.ariaLabel)) count++;
    }
    return count;
  }

  function syncOne(wrapper) {
    if (!wrapper || wrapper.isConnected === false) return false;
    const m = getHorizontalScrollMetrics(wrapper);
    const ariaLabel = m.scrollable ? deriveTableAriaLabel(wrapper) : "";
    return applySyncedWrapper(wrapper, m, ariaLabel);
  }

  function sync(root = typeof document !== "undefined" ? document : null) {
    if (!root) return 0;
    const wrappers = [];
    if (isElementNode(root) && root.classList?.contains("table-wrapper")) {
      wrappers.push(root);
    }
    if (typeof root.querySelectorAll === "function") {
      const nodes = root.querySelectorAll(TABLE_WRAPPER_SELECTOR);
      for (let i = 0; i < nodes.length; i++) {
        wrappers.push(nodes[i]);
      }
    }
    return syncBatch(wrappers);
  }

  function flushScheduledSyncs() {
    pendingSyncRaf = 0;
    if (pendingSyncRoots.size === 0) return;
    const roots = Array.from(pendingSyncRoots);
    pendingSyncRoots.clear();
    const doc = typeof document !== "undefined" ? document : null;
    if (doc && roots.includes(doc)) {
      sync(doc);
      return;
    }
    for (let i = 0; i < roots.length; i++) {
      const r = roots[i];
      if (r && r.isConnected !== false) sync(r);
    }
  }

  function scheduleSync(root) {
    const target = root || (typeof document !== "undefined" ? document : null);
    if (!target) return;
    const doc = typeof document !== "undefined" ? document : null;
    if (doc && target === doc) {
      pendingSyncRoots.clear();
      pendingSyncRoots.add(doc);
    } else if (!doc || !pendingSyncRoots.has(doc)) {
      pendingSyncRoots.add(target);
    }
    if (typeof requestAnimationFrame === "function") {
      if (!pendingSyncRaf) {
        pendingSyncRaf = requestAnimationFrame(flushScheduledSyncs);
      }
    } else {
      flushScheduledSyncs();
    }
  }

  function captureScrollPositions(root) {
    if (!root || typeof root.querySelectorAll !== "function") return null;
    const wrappers = root.querySelectorAll(TABLE_WRAPPER_SELECTOR);
    if (!wrappers || wrappers.length === 0) return null;
    let saved = null;
    for (let i = 0; i < wrappers.length; i++) {
      const left = Number(wrappers[i]?.scrollLeft) || 0;
      if (Math.abs(left) > 0) {
        if (!saved) saved = [];
        saved.push({ index: i, scrollLeft: left });
      }
    }
    return saved;
  }

  function restoreScrollPositions(root, snapshot) {
    if (!root || !Array.isArray(snapshot) || snapshot.length === 0) return false;
    if (typeof root.querySelectorAll !== "function") return false;
    const wrappers = root.querySelectorAll(TABLE_WRAPPER_SELECTOR);
    if (!wrappers || wrappers.length === 0) return false;
    const targets = [];
    for (let i = 0; i < snapshot.length; i++) {
      const item = snapshot[i];
      const wrapper = wrappers[item.index];
      if (!wrapper || wrapper.isConnected === false) continue;
      const m = getHorizontalScrollMetrics(wrapper);
      const ariaLabel = m.scrollable ? deriveTableAriaLabel(wrapper) : "";
      targets.push({ wrapper, item, m, ariaLabel });
    }
    let restored = false;
    for (let i = 0; i < targets.length; i++) {
      const { wrapper, item, m, ariaLabel } = targets[i];
      applySyncedWrapper(wrapper, m, ariaLabel);
      if (m.scrollable) {
        const nextLeft = clampTargetScrollLeft(wrapper, item.scrollLeft, m);
        wrapper.scrollLeft = nextLeft;
        syncScrollEdges(wrapper, computeEdgeMetricsFromScrollLeft(m, nextLeft));
        restored = true;
      }
    }
    return restored;
  }

  function markRecentlyPanned(wrapper, timestamp = nowMs()) {
    if (!wrapper) return;
    panTimestamps.set(wrapper, timestamp);
    if (wrapper.dataset) {
      wrapper.dataset.mgyJustPanned = "1";
    }
    setTimeout(() => {
      const ts = panTimestamps.get(wrapper) || 0;
      if (nowMs() - ts >= PAN_CLICK_SUPPRESS_MS && wrapper.dataset?.mgyJustPanned === "1") {
        delete wrapper.dataset.mgyJustPanned;
      }
    }, PAN_CLICK_SUPPRESS_MS + 16);
  }

  function isRecentlyPanned(wrapper, now = nowMs()) {
    if (!wrapper) return false;
    const ts = panTimestamps.get(wrapper) || 0;
    return ts > 0 && (now - ts) <= PAN_CLICK_SUPPRESS_MS;
  }

  function finishPan(cancelled = false) {
    if (!panState) return;
    const { wrapper, pointerId, moved } = panState;
    panState = null;
    if (wrapper) {
      wrapper.classList?.remove("is-panning");
      if (pointerId != null && typeof wrapper.releasePointerCapture === "function") {
        try {
          if (typeof wrapper.hasPointerCapture !== "function" || wrapper.hasPointerCapture(pointerId)) {
            wrapper.releasePointerCapture(pointerId);
          }
        } catch (_) {}
      }
      if (moved && !cancelled) {
        markRecentlyPanned(wrapper);
      }
    }
  }

  function handlePointerDown(e) {
    if (!e || e.pointerType === "touch") return false;
    const targetEl = toElement(e.target);
    const wrapper = targetEl?.closest?.(TABLE_WRAPPER_SELECTOR) || null;
    if (!wrapper) return false;

    // Ensure scrollability/tabindex is synced synchronously before focus or drag pan starts.
    const scrollable = syncOne(wrapper);
    if (!scrollable) return false;

    const isMiddle = e.button === 1;
    const isAltLeft = e.button === 0 && Boolean(e.altKey) && !e.ctrlKey && !e.metaKey;
    if (!isMiddle && !isAltLeft) return false;

    // Preserve middle-click "open in new tab" on links and native form/button interaction.
    if (isMiddle && targetEl.closest?.("a[href]")) return false;
    if (targetEl.closest?.("input, textarea, select, button")) return false;

    e.preventDefault();
    panState = {
      wrapper,
      pointerId: e.pointerId != null ? e.pointerId : null,
      startX: Number(e.clientX) || 0,
      startScrollLeft: Number(wrapper.scrollLeft) || 0,
      moved: false,
    };
    return true;
  }

  function handlePointerMove(e) {
    if (!panState || !e) return false;
    if (panState.pointerId != null && e.pointerId != null && e.pointerId !== panState.pointerId) return false;
    const dx = (Number(e.clientX) || 0) - panState.startX;
    if (!panState.moved) {
      if (Math.abs(dx) <= PAN_DRAG_THRESHOLD_PX) return false;
      panState.moved = true;
      panState.wrapper.classList?.add("is-panning");
      if (panState.pointerId != null && typeof panState.wrapper.setPointerCapture === "function") {
        try { panState.wrapper.setPointerCapture(panState.pointerId); } catch (_) {}
      }
    }
    const m = getHorizontalScrollMetrics(panState.wrapper);
    const nextLeft = clampTargetScrollLeft(panState.wrapper, panState.startScrollLeft - dx, m);
    panState.wrapper.scrollLeft = nextLeft;
    syncScrollEdges(panState.wrapper, computeEdgeMetricsFromScrollLeft(m, nextLeft));
    return true;
  }

  function handleMouseDown(e) {
    if (!e || e.button !== 1) return false;
    const targetEl = toElement(e.target);
    const wrapper = targetEl?.closest?.(TABLE_WRAPPER_SELECTOR) || null;
    if (!wrapper) return false;
    if (targetEl.closest?.("a[href], input, textarea, select, button")) return false;
    if (!getHorizontalScrollMetrics(wrapper).scrollable) return false;
    // Suppress Windows/Linux browser middle-click autoscroll indicator on scrollable tables.
    e.preventDefault();
    return true;
  }

  function handleCaptureClick(e) {
    if (!e) return false;
    const targetEl = toElement(e.target);
    const wrapper = targetEl?.closest?.(TABLE_WRAPPER_SELECTOR) || null;
    if (!wrapper || !isRecentlyPanned(wrapper)) return false;
    e.preventDefault();
    e.stopPropagation();
    return true;
  }

  function handleKeydown(e) {
    if (!e || e.defaultPrevented || e.isComposing || e.keyCode === 229) return false;
    if (e.ctrlKey || e.metaKey || e.altKey) return false;

    const key = String(e.key || "");
    if (key !== "ArrowLeft" && key !== "ArrowRight" && key !== "Home" && key !== "End") {
      return false;
    }

    const activeEl = typeof document !== "undefined" ? toElement(document.activeElement) : null;
    if (isEditableTarget(e.target) || isEditableTarget(activeEl)) return false;

    const targetEl = toElement(e.target);
    const wrapper = targetEl?.closest?.(TABLE_WRAPPER_SELECTOR) || activeEl?.closest?.(TABLE_WRAPPER_SELECTOR) || null;
    if (!wrapper) return false;

    syncOne(wrapper);
    const m = getHorizontalScrollMetrics(wrapper);
    if (!m.scrollable) return false;

    const hasSelection = hasActiveTextSelection();
    const isDirectWrapperFocus = activeEl === wrapper || (!activeEl && targetEl === wrapper);

    if (key === "ArrowLeft" || key === "ArrowRight") {
      // Never hijack Shift+Arrow text selection extension when text is selected or focus is on inner text/control.
      if (e.shiftKey && (hasSelection || !isDirectWrapperFocus)) {
        return false;
      }
      const step = computeKeyStep(wrapper, Boolean(e.shiftKey));
      const dx = key === "ArrowLeft" ? -step : step;
      e.preventDefault();
      const nextLeft = scrollWrapperBy(wrapper, dx, getScrollBehavior(), m);
      if (nextLeft !== null) {
        syncScrollEdges(wrapper, computeEdgeMetricsFromScrollLeft(m, nextLeft));
      }
      return true;
    }

    // Home / End: only when table container itself is focused without modifiers or active selection.
    if (e.shiftKey || hasSelection || !isDirectWrapperFocus) {
      return false;
    }
    e.preventDefault();
    const targetLeft = key === "Home" ? 0 : (m.isRtl ? -m.maxScroll : m.maxScroll);
    const nextLeft = scrollWrapperTo(wrapper, targetLeft, getScrollBehavior(), m);
    if (nextLeft !== null) {
      syncScrollEdges(wrapper, computeEdgeMetricsFromScrollLeft(m, nextLeft));
    }
    return true;
  }

  function init() {
    if (globalListenersBound || typeof document === "undefined" || typeof document.addEventListener !== "function") {
      return;
    }
    globalListenersBound = true;

    document.addEventListener("keydown", handleKeydown);
    document.addEventListener("pointerdown", handlePointerDown, true);
    document.addEventListener("pointermove", handlePointerMove, { passive: true });
    document.addEventListener("pointerup", () => finishPan(false), { passive: true });
    document.addEventListener("pointercancel", () => finishPan(true), { passive: true });
    document.addEventListener("mousedown", handleMouseDown, true);
    document.addEventListener("click", handleCaptureClick, true);
    document.addEventListener("auxclick", handleCaptureClick, true);
    document.addEventListener("focusin", (e) => {
      const targetEl = toElement(e.target);
      const wrapper = targetEl?.closest?.(TABLE_WRAPPER_SELECTOR) || null;
      if (wrapper) syncOne(wrapper);
    }, true);
    document.addEventListener("toggle", (e) => {
      const target = e.target;
      if (target && target.tagName === "DETAILS" && target.open) {
        scheduleSync(target);
      }
    }, true);

    if (typeof window !== "undefined" && typeof window.addEventListener === "function") {
      window.addEventListener("blur", () => finishPan(true));
      window.addEventListener("resize", () => {
        if (resizeSyncTimer) clearTimeout(resizeSyncTimer);
        resizeSyncTimer = setTimeout(() => {
          resizeSyncTimer = 0;
          sync(document);
        }, 80);
      }, { passive: true });
    }

    if (document.readyState === "loading") {
      document.addEventListener("DOMContentLoaded", () => {
        if (document.querySelector?.(TABLE_WRAPPER_SELECTOR)) sync(document);
      }, { once: true });
    } else if (document.querySelector?.(TABLE_WRAPPER_SELECTOR)) {
      sync(document);
    }
  }

  init();

  const MgyTableScroll = {
    TABLE_WRAPPER_SELECTOR,
    PAN_DRAG_THRESHOLD_PX,
    PAN_CLICK_SUPPRESS_MS,
    init,
    sync,
    syncOne,
    syncScrollEdges,
    scheduleSync,
    captureScrollPositions,
    restoreScrollPositions,
    isEditableTarget,
    isRtlElement,
    getHorizontalScrollMetrics,
    deriveTableAriaLabel,
    normalizeWheelDelta,
    computeKeyStep,
    isRecentlyPanned,
    markRecentlyPanned,
    handleKeydown,
    handleWheel,
    handlePointerDown,
    handlePointerMove,
    handleMouseDown,
    handleCaptureClick,
    finishPan,
  };

  if (typeof window !== "undefined") {
    window.MgyTableScroll = MgyTableScroll;
  }
})();
