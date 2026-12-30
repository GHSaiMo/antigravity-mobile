// Shared Preview Zoom Controller for Image Lightbox, HTML Artifact, Dev Preview/Sidecar, Fullscreen Embed, and Browser Viewer.
// Pure CSS/JS, strict-CSP compliant (zero inline handlers), zero new i18n keys (reuses 放大/缩小/重置/适应).

(function () {
  "use strict";

  const _tr = (s) => (typeof window !== "undefined" && typeof window.t === "function" ? window.t(s) : s);

  function clamp(val, min, max) {
    if (!Number.isFinite(val)) return min;
    return Math.max(min, Math.min(max, val));
  }

  function normalizeWheelDeltaY(e) {
    if (!e) return 0;
    let dy = Number(e.deltaY);
    if (!Number.isFinite(dy)) return 0;
    const mode = Number(e.deltaMode) || 0;
    if (mode === 1) dy *= 16;
    else if (mode === 2) dy *= 400;
    return clamp(dy, -160, 160);
  }

  function computeWheelZoomScale(currentScale, e, opts = {}) {
    const min = Number.isFinite(opts.min) ? opts.min : 0.5;
    const max = Number.isFinite(opts.max) ? opts.max : 3.0;
    const cur = clamp(Number(currentScale) || 1.0, min, max);
    const norm = normalizeWheelDeltaY(e);
    if (norm === 0) return cur;

    const mode = Number(e?.deltaMode) || 0;
    const rawAbs = Math.abs(Number(e?.deltaY) || 0);
    const isTrackpadPinch = Boolean((e?.ctrlKey || e?.metaKey) && mode === 0 && rawAbs > 0 && rawAbs < 40);
    const sensitivity = isTrackpadPinch ? 0.01 : 0.0014;
    let next = cur * Math.exp(-norm * sensitivity);
    next = clamp(next, min, max);

    // Subtle 100% detent only when approaching/crossing 1.0 from outside, never trapping starts at 1.0.
    if (Math.abs(cur - 1.0) >= 0.015) {
      const crossed = (cur < 1.0 && next > 1.0) || (cur > 1.0 && next < 1.0);
      if (crossed && Math.abs(next - 1.0) < 0.06) {
        next = 1.0;
      } else if (Math.abs(next - 1.0) < 0.014) {
        next = 1.0;
      }
    }
    return Math.round(next * 1000) / 1000;
  }

  function computePointerAnchoredTranslate({
    scale,
    nextScale,
    translateX,
    translateY,
    clientX,
    clientY,
    anchorX,
    anchorY,
  }) {
    const s0 = Number(scale) || 1.0;
    const s1 = Number(nextScale) || 1.0;
    const tx0 = Number(translateX) || 0;
    const ty0 = Number(translateY) || 0;
    if (!Number.isFinite(clientX) || !Number.isFinite(clientY) || !Number.isFinite(anchorX) || !Number.isFinite(anchorY) || s0 <= 0) {
      return { translateX: tx0, translateY: ty0 };
    }
    const dx = clientX - anchorX;
    const dy = clientY - anchorY;
    const ratio = s1 / s0;
    return {
      translateX: dx - (dx - tx0) * ratio,
      translateY: dy - (dy - ty0) * ratio,
    };
  }

  function isEditableTarget(target) {
    if (!target || target.nodeType !== 1) return false;
    const tag = String(target.tagName || "").toUpperCase();
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return true;
    return Boolean(target.isContentEditable);
  }

  function parseZoomKeyAction(e) {
    if (!e || (!e.ctrlKey && !e.metaKey) || e.altKey) return null;
    const k = String(e.key || "");
    const c = String(e.code || "");
    if (k === "+" || k === "=" || c === "Equal" || c === "NumpadAdd") return "in";
    if (k === "-" || k === "_" || c === "Minus" || c === "NumpadSubtract") return "out";
    if (k === "0" || c === "Digit0" || c === "Numpad0") return "reset";
    return null;
  }

  function createZoomHud(hostEl, controller) {
    if (!hostEl || typeof document === "undefined" || typeof document.createElement !== "function") {
      return {
        update() {},
        hide() {},
        destroy() {},
      };
    }

    let hud = hostEl.querySelector?.(":scope > .mgy-preview-zoom-hud") || null;
    if (!hud) {
      hud = document.createElement("div");
      hud.className = "mgy-preview-zoom-hud hidden";
      hud.setAttribute("role", "group");
      hud.setAttribute("aria-label", _tr("放大"));
      hud.innerHTML = `
        <button type="button" class="mgy-zoom-hud-btn" data-zoom-act="out" aria-label="${escapeHtml(_tr("缩小"))}" title="${escapeHtml(_tr("缩小"))}">−</button>
        <button type="button" class="mgy-zoom-hud-pct" data-zoom-act="reset" aria-label="${escapeHtml(_tr("重置"))}" title="${escapeHtml(_tr("重置"))}">100%</button>
        <button type="button" class="mgy-zoom-hud-btn" data-zoom-act="in" aria-label="${escapeHtml(_tr("放大"))}" title="${escapeHtml(_tr("放大"))}">+</button>
      `;
      hostEl.appendChild(hud);
    }

    const pctBtn = hud.querySelector?.(".mgy-zoom-hud-pct") || null;
    let hideTimer = 0;
    let hovered = false;

    const clearHideTimer = () => {
      if (hideTimer) {
        clearTimeout(hideTimer);
        hideTimer = 0;
      }
    };

    const hideNow = () => {
      clearHideTimer();
      hud.classList?.remove("is-visible");
      hud.classList?.add("hidden");
    };

    const scheduleHideIfDefault = (scale) => {
      clearHideTimer();
      if (Math.abs((Number(scale) || 1) - 1.0) >= 0.01) return;
      hideTimer = setTimeout(() => {
        hideTimer = 0;
        if (hovered) return;
        const cur = typeof controller.getScale === "function" ? controller.getScale() : 1.0;
        if (Math.abs(cur - 1.0) < 0.01) {
          hideNow();
        }
      }, 1400);
    };

    const onClick = (e) => {
      const btn = e.target?.closest?.("[data-zoom-act]");
      if (!btn) return;
      e.preventDefault();
      e.stopPropagation();
      const act = btn.getAttribute("data-zoom-act");
      if (act === "in") controller.zoomIn?.();
      else if (act === "out") controller.zoomOut?.();
      else if (act === "reset") controller.reset?.();
    };
    const onPointerEnter = () => {
      hovered = true;
      clearHideTimer();
    };
    const onPointerLeave = () => {
      hovered = false;
      const cur = typeof controller.getScale === "function" ? controller.getScale() : 1.0;
      scheduleHideIfDefault(cur);
    };
    const onWheel = (e) => {
      if (e.ctrlKey || e.metaKey) {
        e.preventDefault();
        e.stopPropagation();
        controller.zoomByWheel?.(e);
      }
    };

    hud.addEventListener?.("click", onClick);
    hud.addEventListener?.("pointerenter", onPointerEnter);
    hud.addEventListener?.("pointerleave", onPointerLeave);
    hud.addEventListener?.("wheel", onWheel, { passive: false });

    return {
      el: hud,
      update(scale, { silent = false } = {}) {
        const s = Number(scale) || 1.0;
        if (pctBtn) pctBtn.textContent = `${Math.round(s * 100)}%`;
        const isDefault = Math.abs(s - 1.0) < 0.01;
        if (silent && isDefault) {
          hideNow();
          return;
        }
        hud.classList?.remove("hidden");
        hud.classList?.add("is-visible");
        if (isDefault) {
          scheduleHideIfDefault(s);
        } else {
          clearHideTimer();
        }
      },
      hide: hideNow,
      destroy() {
        clearHideTimer();
        hud.removeEventListener?.("click", onClick);
        hud.removeEventListener?.("pointerenter", onPointerEnter);
        hud.removeEventListener?.("pointerleave", onPointerLeave);
        hud.removeEventListener?.("wheel", onWheel);
        hud.remove?.();
      },
    };
  }

  // Registry of active iframe zoom controllers keyed by iframe element (WeakMap when available)
  const _iframeControllers = typeof WeakMap === "function" ? new WeakMap() : new Map();
  // Registry of named topmost preview layers
  const _namedControllers = new Map();

  function registerController(name, controller) {
    if (!name) return;
    if (controller) _namedControllers.set(name, controller);
    else _namedControllers.delete(name);
  }

  function isVisibleEl(el) {
    return Boolean(el && el.isConnected !== false && (!el.classList || !el.classList.contains("hidden")));
  }

  function getTopmostController() {
    if (typeof document === "undefined") return null;

    // 1. Full-screen Image Lightbox (z-index: 99999)
    const imgModal = document.getElementById?.("image-viewer-modal");
    if (isVisibleEl(imgModal) && typeof ImageViewerManager !== "undefined") {
      return {
        kind: "image",
        handleKeyAction(act) {
          if (act === "in") ImageViewerManager.zoomStep?.(1);
          else if (act === "out") ImageViewerManager.zoomStep?.(-1);
          else if (act === "reset") ImageViewerManager.zoomFit?.();
        },
      };
    }

    // 2. Fullscreen Agent Embed Card (z-index: 99999)
    const fsEmbed = document.querySelector?.(".agent-embed-card.fullscreen");
    if (fsEmbed) {
      const frame = fsEmbed.querySelector?.("iframe.agent-embed-frame");
      const ctrl = frame ? _iframeControllers.get(frame) : null;
      if (ctrl) return ctrl;
    }

    // 3. Built-in Browser Viewer Overlay (z-index: 9500)
    const bvOverlay = document.getElementById?.("p4-browser-overlay");
    if (isVisibleEl(bvOverlay)) {
      const bvCtrl = _namedControllers.get("browser-viewer");
      if (bvCtrl) return bvCtrl;
    }

    // 4. Sidecar / Dev Preview Sheet
    const sidecarSheet = document.getElementById?.("sheet-sidecar-web");
    if (isVisibleEl(sidecarSheet)) {
      const scCtrl = _namedControllers.get("sidecar-web");
      if (scCtrl) return scCtrl;
    }

    // 5. HTML Artifact Preview inside Markdown Viewer Sheet
    const mdSheet = document.getElementById?.("sheet-markdown-viewer");
    if (isVisibleEl(mdSheet) && mdSheet.querySelector?.(".md-viewer-sheet-body.is-html-preview")) {
      const htmlCtrl = _namedControllers.get("html-artifact");
      if (htmlCtrl) return htmlCtrl;
    }

    return null;
  }

  function attachIframeZoom({
    name = "",
    overlayEl,
    wrapEl,
    frameEl,
    minScale = 0.5,
    maxScale = 2.5,
    stepFactor = 1.18,
    isActiveFn = () => true,
    bindSameOrigin = false,
  } = {}) {
    if (!frameEl || !wrapEl) return null;

    // Tear down any previous controller bound to the exact same iframe or named host
    const existing = _iframeControllers.get(frameEl);
    if (existing && typeof existing.destroy === "function") {
      existing.destroy();
    }
    const existingNamed = name ? _namedControllers.get(name) : null;
    if (existingNamed && existingNamed !== existing && typeof existingNamed.destroy === "function") {
      existingNamed.destroy();
    }

    let scale = 1.0;
    let sameOriginCleanup = null;
    let destroyed = false;
    let pinchStartDist = 0;
    let pinchStartScale = 1.0;

    const controller = {
      getScale: () => scale,
      setScale(nextScale, opts = {}) {
        if (destroyed) return;
        let s = clamp(Number(nextScale) || 1.0, minScale, maxScale);
        if (Math.abs(s - 1.0) < 0.005) s = 1.0;
        s = Math.round(s * 1000) / 1000;
        scale = s;
        applyFrameScale();
        hud.update(scale, opts);
      },
      zoomIn() {
        controller.setScale(scale * stepFactor);
      },
      zoomOut() {
        controller.setScale(scale / stepFactor);
      },
      reset(opts = {}) {
        controller.setScale(1.0, opts);
      },
      zoomByWheel(e) {
        const next = computeWheelZoomScale(scale, e, { min: minScale, max: maxScale });
        controller.setScale(next);
      },
      zoomByPinchRatio(ratio) {
        const r = Number(ratio);
        if (!Number.isFinite(r) || r <= 0) return;
        controller.setScale(clamp(scale * r, minScale, maxScale));
      },
      handleKeyAction(act) {
        if (act === "in") controller.zoomIn();
        else if (act === "out") controller.zoomOut();
        else if (act === "reset") controller.reset();
      },
      isActive() {
        return !destroyed && Boolean(isActiveFn());
      },
      rebindSameOrigin() {
        if (bindSameOrigin) bindSameOriginFrame();
      },
      destroy() {
        if (destroyed) return;
        destroyed = true;
        detachSameOrigin();
        if (overlayEl) overlayEl.removeEventListener?.("wheel", onOverlayWheel);
        if (bindSameOrigin) frameEl.removeEventListener?.("load", onFrameLoad);
        clearFrameStyle();
        hud.destroy();
        if (_iframeControllers.get(frameEl) === controller) {
          _iframeControllers.delete(frameEl);
        }
        if (name && _namedControllers.get(name) === controller) {
          _namedControllers.delete(name);
        }
      },
    };

    const hud = createZoomHud(wrapEl, controller);

    function clearFrameStyle() {
      wrapEl.classList?.remove("mgy-iframe-zoom-active");
      if (frameEl.style) {
        frameEl.style.width = "";
        frameEl.style.height = "";
        frameEl.style.transform = "";
        frameEl.style.transformOrigin = "";
      }
    }

    function applyFrameScale() {
      if (Math.abs(scale - 1.0) < 0.005) {
        clearFrameStyle();
        return;
      }
      wrapEl.classList?.add("mgy-iframe-zoom-active");
      const pct = `${(100 / scale).toFixed(4)}%`;
      if (frameEl.style) {
        frameEl.style.width = pct;
        frameEl.style.height = pct;
        frameEl.style.transformOrigin = "0 0";
        frameEl.style.transform = `scale(${scale})`;
      }
    }

    function detachSameOrigin() {
      if (typeof sameOriginCleanup === "function") {
        try { sameOriginCleanup(); } catch (_) {}
      }
      sameOriginCleanup = null;
      pinchStartDist = 0;
    }

    function bindSameOriginFrame() {
      detachSameOrigin();
      if (destroyed) return;
      let fWin = null;
      let fDoc = null;
      try {
        fWin = frameEl.contentWindow;
        fDoc = frameEl.contentDocument;
      } catch (_) {
        return;
      }
      if (!fWin || !fDoc) return;

      const onFrameWheel = (e) => {
        if (!controller.isActive()) return;
        if (!e.ctrlKey && !e.metaKey) return;
        e.preventDefault();
        e.stopPropagation();
        controller.zoomByWheel(e);
      };
      const onFrameKeydown = (e) => {
        if (!controller.isActive()) return;
        const act = parseZoomKeyAction(e);
        if (!act || isEditableTarget(e.target)) return;
        e.preventDefault();
        e.stopPropagation();
        controller.handleKeyAction(act);
      };
      const onFrameTouchStart = (e) => {
        if (!controller.isActive() || !e.touches || e.touches.length !== 2) return;
        pinchStartDist = Math.hypot(
          e.touches[0].clientX - e.touches[1].clientX,
          e.touches[0].clientY - e.touches[1].clientY
        );
        pinchStartScale = scale;
      };
      const onFrameTouchMove = (e) => {
        if (!controller.isActive() || !pinchStartDist || !e.touches || e.touches.length !== 2) return;
        e.preventDefault();
        const dist = Math.hypot(
          e.touches[0].clientX - e.touches[1].clientX,
          e.touches[0].clientY - e.touches[1].clientY
        );
        if (dist > 0) {
          controller.setScale(pinchStartScale * (dist / pinchStartDist));
        }
      };
      const onFrameTouchEnd = (e) => {
        if (!e.touches || e.touches.length < 2) {
          pinchStartDist = 0;
        }
      };

      try {
        fWin.addEventListener("wheel", onFrameWheel, { passive: false, capture: true });
        fWin.addEventListener("keydown", onFrameKeydown, true);
        fDoc.addEventListener("touchstart", onFrameTouchStart, { passive: true, capture: true });
        fDoc.addEventListener("touchmove", onFrameTouchMove, { passive: false, capture: true });
        fDoc.addEventListener("touchend", onFrameTouchEnd, { passive: true, capture: true });
        fDoc.addEventListener("touchcancel", onFrameTouchEnd, { passive: true, capture: true });
        sameOriginCleanup = () => {
          try { fWin.removeEventListener("wheel", onFrameWheel, true); } catch (_) {}
          try { fWin.removeEventListener("keydown", onFrameKeydown, true); } catch (_) {}
          try { fDoc.removeEventListener("touchstart", onFrameTouchStart, true); } catch (_) {}
          try { fDoc.removeEventListener("touchmove", onFrameTouchMove, true); } catch (_) {}
          try { fDoc.removeEventListener("touchend", onFrameTouchEnd, true); } catch (_) {}
          try { fDoc.removeEventListener("touchcancel", onFrameTouchEnd, true); } catch (_) {}
        };
      } catch (_) {
        sameOriginCleanup = null;
      }
    }

    const onFrameLoad = () => {
      if (destroyed) return;
      if (bindSameOrigin) bindSameOriginFrame();
    };

    const onOverlayWheel = (e) => {
      if (!controller.isActive()) return;
      if (!e.ctrlKey && !e.metaKey) return;
      e.preventDefault();
      controller.zoomByWheel(e);
    };

    if (overlayEl) {
      overlayEl.addEventListener?.("wheel", onOverlayWheel, { passive: false });
    }
    if (bindSameOrigin) {
      frameEl.addEventListener?.("load", onFrameLoad);
      bindSameOriginFrame();
    }

    _iframeControllers.set(frameEl, controller);
    if (name) registerController(name, controller);
    return controller;
  }

  // Global bridge for sandboxed iframes (html-artifact-preview-frame & fullscreen agent-embed-frame)
  // and global keyboard shortcut router (Ctrl/Cmd + +/-/0 and Escape for fullscreen embed).
  let _globalBound = false;
  function ensureGlobalZoomBindings() {
    if (_globalBound || typeof window === "undefined" || typeof document === "undefined") return;
    _globalBound = true;

    window.addEventListener?.("message", (e) => {
      if (!e || !e.data || typeof e.data !== "object" || e.data.type !== "mgy:iframe-zoom-intent") return;
      if (e.origin && e.origin !== "null" && typeof location !== "undefined" && location?.origin && e.origin !== location.origin) return;
      if (!e.source || typeof document.querySelectorAll !== "function") return;

      let matchedFrame = null;
      const frames = document.querySelectorAll("iframe.html-artifact-preview-frame, iframe.agent-embed-frame");
      for (const f of frames) {
        if (f.isConnected !== false && f.contentWindow === e.source) {
          matchedFrame = f;
          break;
        }
      }
      if (!matchedFrame) return;

      const ctrl = _iframeControllers.get(matchedFrame);
      if (!ctrl || !ctrl.isActive()) return;

      const d = e.data;
      if (d.kind === "wheel") {
        const deltaY = Number(d.deltaY);
        const deltaMode = Number(d.deltaMode) || 0;
        if (!Number.isFinite(deltaY) || deltaY === 0) return;
        ctrl.zoomByWheel({
          deltaY,
          deltaMode,
          ctrlKey: Boolean(d.ctrlKey),
          metaKey: Boolean(d.metaKey),
        });
      } else if (d.kind === "key") {
        const act = d.action;
        if (act === "in" || act === "out" || act === "reset") {
          ctrl.handleKeyAction(act);
        }
      } else if (d.kind === "pinch") {
        const ratio = Number(d.ratio);
        if (Number.isFinite(ratio) && ratio > 0.2 && ratio < 5) {
          ctrl.zoomByPinchRatio(ratio);
        }
      }
    });

    document.addEventListener?.("keydown", (e) => {
      if (!e) return;
      // Allow Escape to exit fullscreen agent-embed-card when lightbox is not open
      if (e.key === "Escape" && !e.defaultPrevented) {
        const imgModal = document.getElementById?.("image-viewer-modal");
        if (!isVisibleEl(imgModal)) {
          const fsCard = document.querySelector?.(".agent-embed-card.fullscreen");
          if (fsCard && typeof window.toggleFullscreenAgentEmbed === "function") {
            e.preventDefault();
            window.toggleFullscreenAgentEmbed(fsCard);
            return;
          }
        }
      }

      const act = parseZoomKeyAction(e);
      if (!act || isEditableTarget(e.target)) return;
      const top = getTopmostController();
      if (!top) return;
      e.preventDefault();
      e.stopPropagation();
      top.handleKeyAction(act);
    }, true);
  }

  ensureGlobalZoomBindings();

  const MgyPreviewZoom = {
    clamp,
    normalizeWheelDeltaY,
    computeWheelZoomScale,
    computePointerAnchoredTranslate,
    isEditableTarget,
    parseZoomKeyAction,
    createZoomHud,
    attachIframeZoom,
    registerController,
    getTopmostController,
    getIframeController(frameEl) {
      return frameEl ? _iframeControllers.get(frameEl) || null : null;
    },
  };

  if (typeof window !== "undefined") {
    window.MgyPreviewZoom = MgyPreviewZoom;
  }
})();
