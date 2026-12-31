// Phase 4 Native Feature Pack for Web & PWA (Antigravity 2.35.2)
// Covers: BrowserViewerService live frame & touch takeover, RemotingService SSH + interactive prompts,
// Marketplace search/featured, Plugin uninstall & OAuth hybrid closure (host browser + loopback forwarder),
// Desktop self-update & changelog, Workspace Code/File search, Artifact snapshots, Worktree PR, Conversation Starring.

(function () {
  const _t = (s) => (typeof t === "function" ? t(s) : s);
  const _esc = (s) => (typeof escapeHtml === "function" ? escapeHtml(s) : String(s || "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c])));

  const Phase4 = {
    _bv: {
      open: false,
      cascadeId: "",
      sessionId: "",
      tabId: "",
      controlToken: "",
      tabs: [],
      widthPx: 1280,
      heightPx: 800,
      pollTimer: 0,
      renewTick: 0,
      pullingBrowserFrame: false,
      restoreOAuthOnClose: false,
    },

    _sanitizeBrowserCascadeId(raw) {
      const s = typeof raw === "string" ? raw.trim() : "";
      if (!s || s.length > 256) return "";
      const lower = s.toLowerCase();
      if (lower.startsWith("local_draft_") || lower.startsWith("draft_")) return "";
      if (lower === "global" || lower === "home" || lower === "newconversation" || lower === "customview") return "";
      if (/[:\s\x00-\x1f\x7f]/.test(s)) return "";
      return s;
    },

    _resolveBrowserCascadeId(explicit) {
      const cleanExplicit = this._sanitizeBrowserCascadeId(explicit);
      if (cleanExplicit) return cleanExplicit;
      const fromGlobal = typeof activeCascadeId === "string" ? activeCascadeId : "";
      return this._sanitizeBrowserCascadeId(fromGlobal);
    },
    _sshPollTimer: 0,
    _activeSnapshots: [],
    _activeViewerOrig: null,

    init() {
      this.bindDesktopUpdateRow();
      this.bindArtifactHistoryButton();
    },

    // --- 1. BrowserViewerService (Live Frame Polling + Click/Scroll/Paste Takeover) ---
    ensureBrowserOverlay() {
      let el = document.getElementById("p4-browser-overlay");
      if (el) return el;
      el = document.createElement("div");
      el.id = "p4-browser-overlay";
      el.className = "p4-browser-overlay hidden";
      el.innerHTML = `
        <div class="p4-bv-topbar">
          <button type="button" class="p4-bv-icon" id="p4-bv-close" title="关闭">✕</button>
          <button type="button" class="p4-bv-icon" id="p4-bv-back" title="后退">‹</button>
          <button type="button" class="p4-bv-icon" id="p4-bv-fwd" title="前进">›</button>
          <button type="button" class="p4-bv-icon" id="p4-bv-reload" title="刷新">↻</button>
          <input type="url" id="p4-bv-url" class="p4-bv-url" placeholder="https://..." />
          <button type="button" class="p4-bv-go" id="p4-bv-go">跳转</button>
          <select id="p4-bv-tabs" class="p4-bv-tabs hidden" dir="auto" aria-label="切换标签页"></select>
        </div>
        <div id="p4-bv-notice" class="p4-bv-notice hidden"></div>
        <div class="p4-bv-stage" id="p4-bv-stage">
          <div id="p4-bv-loading" class="p4-bv-loading"><div class="ios-spinner"></div><p>正在连接内置浏览器画面…</p></div>
          <img id="p4-bv-img" class="p4-bv-img hidden" alt="内置浏览器实时画面" draggable="false" />
        </div>
        <div class="p4-bv-controls">
          <div class="p4-bv-actions">
            <button type="button" class="p3-mini-btn primary" id="p4-bv-takeover">点击接管</button>
            <button type="button" class="p3-mini-btn" id="p4-bv-save" title="保存当前画面为图片">保存图片</button>
            <button type="button" class="p3-mini-btn" id="p4-bv-up">↑ 上滚</button>
            <button type="button" class="p3-mini-btn" id="p4-bv-down">↓ 下滚</button>
            <button type="button" class="p3-mini-btn" data-bv-key="Enter">Enter</button>
            <button type="button" class="p3-mini-btn" data-bv-key="Backspace">⌫</button>
            <button type="button" class="p3-mini-btn" data-bv-key="Escape">Esc</button>
          </div>
          <div class="p4-bv-paste-row">
            <input type="text" id="p4-bv-text" class="p3-input" placeholder="输入并粘贴文本到页面焦点…" />
            <button type="button" class="p3-mini-btn primary" id="p4-bv-send-text">发送</button>
          </div>
        </div>`;
      document.body.appendChild(el);

      document.getElementById("p4-bv-close")?.addEventListener("click", () => this.closeBrowserViewer());
      document.getElementById("p4-bv-back")?.addEventListener("click", () => this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_BACK"));
      document.getElementById("p4-bv-fwd")?.addEventListener("click", () => this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_FORWARD"));
      document.getElementById("p4-bv-reload")?.addEventListener("click", () => this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_RELOAD"));
      document.getElementById("p4-bv-go")?.addEventListener("click", () => {
        const raw = document.getElementById("p4-bv-url")?.value.trim();
        if (!raw) return;
        const url = raw.includes("://") ? raw : "https://" + raw;
        document.getElementById("p4-bv-url").value = url;
        this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE", { url });
      });
      document.getElementById("p4-bv-url")?.addEventListener("keydown", (e) => {
        if (e.key === "Enter") document.getElementById("p4-bv-go")?.click();
      });
      document.getElementById("p4-bv-tabs")?.addEventListener("change", (e) => {
        const tid = e.target.value;
        if (tid) this.openBrowserTab(tid);
      });
      document.getElementById("p4-bv-takeover")?.addEventListener("click", async () => {
        if (this._bv.controlToken) {
          await this.releaseBrowserControl();
        } else {
          await this.ensureBrowserControl();
        }
      });
      document.getElementById("p4-bv-save")?.addEventListener("click", () => {
        const imgEl = document.getElementById("p4-bv-img");
        const safeSrc = imgEl ? this._sanitizeBrowserFrameDataUrl(imgEl.src, "") : "";
        if (!imgEl || !safeSrc || imgEl.classList.contains("hidden")) {
          showToast?.(_t("暂无可保存的浏览器画面"));
          return;
        }
        const a = document.createElement("a");
        a.href = safeSrc;
        a.download = `antigravity-browser-${Date.now()}.png`;
        document.body.appendChild(a);
        a.click();
        a.remove();
        showToast?.(_t("已保存浏览器图片"));
      });
      document.getElementById("p4-bv-up")?.addEventListener("click", () => {
        this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", {
          inputEvent: { kind: "KIND_WHEEL", x: Math.round(this._bv.widthPx / 2), y: Math.round(this._bv.heightPx / 2), deltaY: -420 },
        });
      });
      document.getElementById("p4-bv-down")?.addEventListener("click", () => {
        this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", {
          inputEvent: { kind: "KIND_WHEEL", x: Math.round(this._bv.widthPx / 2), y: Math.round(this._bv.heightPx / 2), deltaY: 420 },
        });
      });
      el.querySelectorAll("[data-bv-key]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const key = btn.getAttribute("data-bv-key");
          await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", { inputEvent: { kind: "KIND_KEY_DOWN", key } });
          await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", { inputEvent: { kind: "KIND_KEY_UP", key } });
        });
      });
      document.getElementById("p4-bv-send-text")?.addEventListener("click", async () => {
        const inp = document.getElementById("p4-bv-text");
        const text = inp?.value || "";
        if (!text) return;
        inp.value = "";
        await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", { inputEvent: { kind: "KIND_PASTE", text } });
      });
      document.getElementById("p4-bv-text")?.addEventListener("keydown", (e) => {
        if (e.key === "Enter") document.getElementById("p4-bv-send-text")?.click();
      });

      const img = document.getElementById("p4-bv-img");
      const stage = document.getElementById("p4-bv-stage");
      this._initBrowserZoom(el, stage, img);

      img?.addEventListener("click", async (e) => {
        if (this._bvZoom && Date.now() < this._bvZoom.suppressClickUntil) {
          e.preventDefault();
          return;
        }
        const rect = img.getBoundingClientRect();
        if (!rect.width || !rect.height) return;
        const rx = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
        const ry = Math.max(0, Math.min(1, (e.clientY - rect.top) / rect.height));
        const x = Math.round(rx * this._bv.widthPx);
        const y = Math.round(ry * this._bv.heightPx);
        await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", {
          inputEvent: { kind: "KIND_POINTER_DOWN", x, y, button: "MOUSE_BUTTON_LEFT", buttons: 1, clickCount: 1 },
        });
        await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT", {
          inputEvent: { kind: "KIND_POINTER_UP", x, y, button: "MOUSE_BUTTON_LEFT", buttons: 0, clickCount: 1 },
        });
      });
      return el;
    },

    _initBrowserZoom(overlayEl, stageEl, imgEl) {
      if (!overlayEl || !stageEl || !imgEl || this._bvZoom) return;
      const state = {
        scale: 1.0,
        minScale: 1.0,
        maxScale: 4.0,
        translateX: 0,
        translateY: 0,
        dragging: false,
        moved: false,
        dragStartX: 0,
        dragStartY: 0,
        dragStartTx: 0,
        dragStartTy: 0,
        suppressClickUntil: 0,
        interactTimer: 0,
        pinchDist: 0,
        pinchScale: 1.0,
        pinchLastMidX: 0,
        pinchLastMidY: 0,
        touchPanning: false,
        touchStartX: 0,
        touchStartY: 0,
        touchStartTx: 0,
        touchStartTy: 0,
        hud: null,
      };
      this._bvZoom = state;

      const setInteracting = (active, autoClearMs = 0) => {
        if (state.interactTimer) {
          clearTimeout(state.interactTimer);
          state.interactTimer = 0;
        }
        imgEl.classList?.toggle("is-interacting", Boolean(active));
        if (active && autoClearMs > 0) {
          state.interactTimer = setTimeout(() => {
            state.interactTimer = 0;
            imgEl.classList?.remove("is-interacting");
          }, autoClearMs);
        }
      };

      const clampPan = () => {
        if (state.scale <= 1.01) {
          state.translateX = 0;
          state.translateY = 0;
          return;
        }
        const stRect = typeof stageEl.getBoundingClientRect === "function" ? stageEl.getBoundingClientRect() : null;
        if (!stRect || !(stRect.width > 0) || !(stRect.height > 0)) return;
        let baseW = Number(imgEl.offsetWidth || imgEl.clientWidth) || 0;
        let baseH = Number(imgEl.offsetHeight || imgEl.clientHeight) || 0;
        if (!(baseW > 0) || !(baseH > 0)) {
          baseW = stRect.width;
          baseH = stRect.height;
        }
        const maxX = Math.max(0, (baseW * state.scale - stRect.width) / 2 + 40);
        const maxY = Math.max(0, (baseH * state.scale - stRect.height) / 2 + 40);
        state.translateX = Math.max(-maxX, Math.min(maxX, state.translateX));
        state.translateY = Math.max(-maxY, Math.min(maxY, state.translateY));
      };

      const applyTransform = (opts = {}) => {
        clampPan();
        const isZoomed = state.scale > 1.01;
        imgEl.classList?.toggle("is-zoomed", isZoomed);
        if (imgEl.style) {
          imgEl.style.transform = isZoomed
            ? `translate(${state.translateX}px, ${state.translateY}px) scale(${state.scale})`
            : "";
        }
        state.hud?.update?.(state.scale, opts);
      };

      const zoomToAtPoint = (nextScale, clientX, clientY, opts = {}) => {
        const prevScale = state.scale || 1.0;
        let s1 = Math.max(state.minScale, Math.min(state.maxScale, Number(nextScale) || 1.0));
        if (Math.abs(s1 - 1.0) < 0.01) s1 = 1.0;
        s1 = Math.round(s1 * 1000) / 1000;
        if (opts.immediate) setInteracting(true, 140);
        else setInteracting(false);

        if (s1 <= 1.01) {
          state.translateX = 0;
          state.translateY = 0;
        } else if (
          typeof imgEl.getBoundingClientRect === "function" &&
          Number.isFinite(clientX) &&
          Number.isFinite(clientY) &&
          prevScale > 0 &&
          s1 !== prevScale
        ) {
          const rect = imgEl.getBoundingClientRect();
          if (rect.width > 0 && rect.height > 0) {
            const baseCenterX = rect.left + rect.width / 2 - state.translateX;
            const baseCenterY = rect.top + rect.height / 2 - state.translateY;
            const helper = window.MgyPreviewZoom;
            if (helper?.computePointerAnchoredTranslate) {
              const p = helper.computePointerAnchoredTranslate({
                scale: prevScale,
                nextScale: s1,
                translateX: state.translateX,
                translateY: state.translateY,
                clientX,
                clientY,
                anchorX: baseCenterX,
                anchorY: baseCenterY,
              });
              state.translateX = p.translateX;
              state.translateY = p.translateY;
            }
          }
        }
        state.scale = s1;
        applyTransform(opts);
      };

      const controller = {
        getScale: () => state.scale,
        zoomIn: () => zoomToAtPoint(state.scale * 1.25),
        zoomOut: () => zoomToAtPoint(state.scale / 1.25),
        reset: (opts = {}) => {
          setInteracting(false);
          state.scale = 1.0;
          state.translateX = 0;
          state.translateY = 0;
          applyTransform(opts);
        },
        zoomByWheel: (e) => {
          const helper = window.MgyPreviewZoom;
          const next = helper?.computeWheelZoomScale
            ? helper.computeWheelZoomScale(state.scale, e, { min: state.minScale, max: state.maxScale })
            : Math.max(state.minScale, Math.min(state.maxScale, state.scale + (e.deltaY < 0 ? 0.25 : -0.25)));
          zoomToAtPoint(next, e.clientX, e.clientY, { immediate: true });
        },
        handleKeyAction: (act) => {
          if (act === "in") controller.zoomIn();
          else if (act === "out") controller.zoomOut();
          else if (act === "reset") controller.reset();
        },
      };
      state.controller = controller;
      state.hud = window.MgyPreviewZoom?.createZoomHud?.(stageEl, controller) || null;
      window.MgyPreviewZoom?.registerController?.("browser-viewer", controller);

      overlayEl.addEventListener("wheel", (e) => {
        if (overlayEl.classList.contains("hidden")) return;
        if (!e.ctrlKey && !e.metaKey) return;
        e.preventDefault();
        controller.zoomByWheel(e);
      }, { passive: false });

      stageEl.addEventListener("mousedown", (e) => {
        if (overlayEl.classList.contains("hidden") || e.button !== 0 || state.scale <= 1.02) return;
        if (e.target.closest?.(".mgy-preview-zoom-hud")) return;
        state.dragging = true;
        state.moved = false;
        state.dragStartX = e.clientX;
        state.dragStartY = e.clientY;
        state.dragStartTx = state.translateX;
        state.dragStartTy = state.translateY;
      });

      window.addEventListener("mousemove", (e) => {
        if (!state.dragging) return;
        const dx = e.clientX - state.dragStartX;
        const dy = e.clientY - state.dragStartY;
        if (!state.moved && Math.hypot(dx, dy) > 5) {
          state.moved = true;
          setInteracting(true);
          imgEl.classList?.add("is-dragging");
        }
        if (state.moved) {
          state.translateX = state.dragStartTx + dx;
          state.translateY = state.dragStartTy + dy;
          applyTransform();
        }
      });

      const endMouseDrag = () => {
        if (!state.dragging) return;
        const didMove = state.moved;
        state.dragging = false;
        state.moved = false;
        setInteracting(false);
        imgEl.classList?.remove("is-dragging");
        if (didMove) {
          state.suppressClickUntil = Date.now() + 260;
        }
      };
      window.addEventListener("mouseup", endMouseDrag);
      window.addEventListener("blur", endMouseDrag);

      stageEl.addEventListener("touchstart", (e) => {
        if (overlayEl.classList.contains("hidden")) return;
        if (e.target.closest?.(".mgy-preview-zoom-hud")) return;
        if (e.touches.length === 2) {
          state.touchPanning = false;
          state.pinchDist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY
          );
          state.pinchScale = state.scale;
          state.pinchLastMidX = (e.touches[0].clientX + e.touches[1].clientX) / 2;
          state.pinchLastMidY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
          setInteracting(true);
        } else if (e.touches.length === 1 && state.scale > 1.02) {
          state.touchPanning = true;
          state.moved = false;
          state.touchStartX = e.touches[0].clientX;
          state.touchStartY = e.touches[0].clientY;
          state.touchStartTx = state.translateX;
          state.touchStartTy = state.translateY;
        }
      }, { passive: true });

      stageEl.addEventListener("touchmove", (e) => {
        if (overlayEl.classList.contains("hidden")) return;
        if (e.touches.length === 2 && state.pinchDist > 0) {
          e.preventDefault();
          const dist = Math.hypot(
            e.touches[0].clientX - e.touches[1].clientX,
            e.touches[0].clientY - e.touches[1].clientY
          );
          const midX = (e.touches[0].clientX + e.touches[1].clientX) / 2;
          const midY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
          state.translateX += midX - state.pinchLastMidX;
          state.translateY += midY - state.pinchLastMidY;
          state.pinchLastMidX = midX;
          state.pinchLastMidY = midY;
          state.suppressClickUntil = Date.now() + 300;
          zoomToAtPoint(state.pinchScale * (dist / state.pinchDist), midX, midY, { immediate: true });
        } else if (e.touches.length === 1 && state.touchPanning) {
          const dx = e.touches[0].clientX - state.touchStartX;
          const dy = e.touches[0].clientY - state.touchStartY;
          if (!state.moved && Math.hypot(dx, dy) > 6) {
            state.moved = true;
            setInteracting(true);
          }
          if (state.moved) {
            e.preventDefault();
            state.translateX = state.touchStartTx + dx;
            state.translateY = state.touchStartTy + dy;
            applyTransform();
          }
        }
      }, { passive: false });

      stageEl.addEventListener("touchend", (e) => {
        if (e.touches.length < 2) {
          state.pinchDist = 0;
        }
        if (e.touches.length === 0) {
          if (state.moved) {
            state.suppressClickUntil = Date.now() + 260;
          }
          state.touchPanning = false;
          state.moved = false;
          setInteracting(false);
        }
      }, { passive: true });
    },

    setBrowserNotice(msg, isErr) {
      const el = document.getElementById("p4-bv-notice");
      if (!el) return;
      if (!msg) {
        el.classList.add("hidden");
        el.textContent = "";
        return;
      }
      el.textContent = msg;
      el.classList.toggle("err", !!isErr);
      el.classList.remove("hidden");
    },

    updateTakeoverButton() {
      const btn = document.getElementById("p4-bv-takeover");
      if (!btn) return;
      btn.textContent = this._bv.controlToken ? _t("释放接管") : _t("点击接管");
    },

    async openBrowserViewer(opts = {}) {
      const normalized = typeof opts === "string"
        ? { initialTabId: opts, initialUrl: "", cascadeId: "", restoreOAuthOnClose: false }
        : (opts || {});
      const { initialUrl = "", initialTabId = "", cascadeId = "", restoreOAuthOnClose = false } = normalized;
      const overlay = this.ensureBrowserOverlay();
      overlay.classList.remove("hidden");
      this._bv.open = true;
      this._bv.restoreOAuthOnClose = Boolean(restoreOAuthOnClose);
      this._bv.cascadeId = this._resolveBrowserCascadeId(cascadeId);
      this.setBrowserNotice("", false);
      await this.openBrowserTab(initialTabId, initialUrl, this._bv.cascadeId);
    },

    async openBrowserTab(tabId, navigateUrl, explicitCascadeId) {
      const openSeq = (this._bv.openSeq = (this._bv.openSeq || 0) + 1);
      const prevCascadeId = this._bv.cascadeId;
      const cid = this._resolveBrowserCascadeId(explicitCascadeId || this._bv.cascadeId);
      this._bv.cascadeId = cid;
      this.setBrowserNotice("", false);
      if (this._bv.pollTimer) {
        clearInterval(this._bv.pollTimer);
        this._bv.pollTimer = 0;
      }
      if (this._bv.sessionId && this._bv.tabId) {
        if (this._bv.controlToken) {
          const relPayload = { sessionId: this._bv.sessionId, tabId: this._bv.tabId, controlToken: this._bv.controlToken };
          if (prevCascadeId) relPayload.cascadeId = prevCascadeId;
          fetch("/gateway/browser/release", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(relPayload),
          }).catch(() => {});
        }
        fetch("/gateway/browser/close", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sessionId: this._bv.sessionId, tabId: this._bv.tabId }),
        }).catch(() => {});
      }
      this._bv.sessionId = "";
      this._bv.tabId = "";
      this._bv.controlToken = "";
      this.updateTakeoverButton();

      const loading = document.getElementById("p4-bv-loading");
      const img = document.getElementById("p4-bv-img");
      this._bvZoom?.controller?.reset?.({ silent: true });
      loading?.classList.remove("hidden");
      img?.classList.add("hidden");

      try {
        const tabsUrl = cid ? `/gateway/browser/tabs?cascadeId=${encodeURIComponent(cid)}` : "/gateway/browser/tabs";
        const tRes = await fetch(tabsUrl);
        const tData = await tRes.json().catch(() => ({}));
        if (!this._bv.open || this._bv.openSeq !== openSeq) return;
        this._bv.tabs = Array.isArray(tData.tabs) ? tData.tabs : [];
        const sel = document.getElementById("p4-bv-tabs");
        if (sel) {
          if (this._bv.tabs.length > 1) {
            sel.innerHTML = this._bv.tabs.map((tb) => `<option dir="auto" value="${_esc(tb.tabId)}">${_esc(tb.title || tb.url || tb.tabId)}</option>`).join("");
            sel.classList.remove("hidden");
          } else {
            sel.classList.add("hidden");
          }
        }
        if (tRes.ok && this._bv.tabs.length === 0) {
          if (tData.needsConversation) {
            this.setBrowserNotice(_t("请先进入一个具体对话，再接管该对话的内置浏览器标签页"), true);
            loading?.classList.add("hidden");
            return;
          }
          if (tData.hasBrowserHost === false) {
            this.setBrowserNotice(_t("桌面端尚未启用内置浏览器远程流（需保持 Antigravity 窗口开启，且账号已开通远程浏览器流功能）"), true);
            loading?.classList.add("hidden");
            return;
          }
          if (tData.hasBrowserHost === true) {
            this.setBrowserNotice(_t("当前对话暂无可接管的内置浏览器标签页，请先让 Agent 在 Antigravity 内置浏览器中打开网页（不支持系统 Chrome/Safari）"), true);
            loading?.classList.add("hidden");
            return;
          }
        }
        const chosen = tabId || this._bv.tabs.find((x) => x.active)?.tabId || this._bv.tabs[0]?.tabId || "";
        const openBody = { tabId: chosen, leaseSeconds: 60 };
        if (cid) openBody.cascadeId = cid;
        const oRes = await fetch("/gateway/browser/open", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(openBody),
        });
        const oData = await oRes.json().catch(() => ({}));
        const openedTabId = oData.tab?.tabId || chosen;
        if (!this._bv.open || this._bv.openSeq !== openSeq) {
          if (oRes.ok && oData.sessionId) {
            fetch("/gateway/browser/close", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ sessionId: oData.sessionId, tabId: openedTabId }),
            }).catch(() => {});
          }
          return;
        }
        if (!oRes.ok || !oData.sessionId) {
          this.setBrowserNotice(oData.error || _t("内置浏览器未启动或无可用标签页"), true);
          loading?.classList.add("hidden");
          return;
        }
        this._bv.sessionId = oData.sessionId;
        this._bv.tabId = openedTabId;
        if (sel && this._bv.tabId) sel.value = this._bv.tabId;
        const urlEl = document.getElementById("p4-bv-url");
        if (urlEl) urlEl.value = navigateUrl || oData.tab?.url || "";

        if (navigateUrl) {
          await this.sendBrowserAction("BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE", { url: navigateUrl });
        } else {
          await this.pullBrowserFrame();
        }
        if (!this._bv.open || this._bv.openSeq !== openSeq) return;
        this.ensureBrowserVisibilityBinding();
        this._bv.renewTick = 0;
        if (this._bv.pollTimer) {
          clearInterval(this._bv.pollTimer);
          this._bv.pollTimer = 0;
        }
        this._bv.pollTimer = setInterval(() => {
          if (!this._bv.open || this._bv.openSeq !== openSeq) return;
          if (typeof document !== "undefined" && document.visibilityState !== "visible") return;
          this.pullBrowserFrame();
          this._bv.renewTick++;
          if (this._bv.renewTick % 18 === 0) {
            this.renewBrowserLease();
          }
        }, 850);
      } catch (err) {
        if (!this._bv.open || this._bv.openSeq !== openSeq) return;
        this.setBrowserNotice(err.message || _t("无法连接内置浏览器"), true);
        loading?.classList.add("hidden");
      }
    },

    renewBrowserLease() {
      if (!this._bv.open || !this._bv.sessionId || !this._bv.tabId) return;
      fetch("/gateway/browser/renew", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sessionId: this._bv.sessionId, tabId: this._bv.tabId, leaseSeconds: 60 }),
      }).catch(() => {});
    },

    ensureBrowserVisibilityBinding() {
      if (this._bv.visBound || typeof document === "undefined") return;
      this._bv.visBound = true;
      document.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "visible" && this._bv.open && this._bv.sessionId && this._bv.tabId) {
          this.renewBrowserLease();
          this.pullBrowserFrame();
        }
      });
    },

    _sanitizeBrowserFrameDataUrl(imageData, mimeType) {
      if (typeof imageData !== "string") return "";
      const trimmed = imageData.trim();
      if (!trimmed) return "";
      if (trimmed.startsWith("data:")) {
        return /^data:image\/(?:png|jpeg|jpg|webp|gif);base64,[A-Za-z0-9+/=\s]+$/i.test(trimmed) ? trimmed : "";
      }
      const rawMime = String(mimeType || "image/jpeg").trim().toLowerCase();
      const safeMime = /^image\/(?:png|jpeg|jpg|webp|gif)$/.test(rawMime)
        ? (rawMime === "image/jpg" ? "image/jpeg" : rawMime)
        : "image/jpeg";
      if (!/^[A-Za-z0-9+/=\s]+$/.test(trimmed)) return "";
      return `data:${safeMime};base64,${trimmed}`;
    },

    async pullBrowserFrame() {
      if (!this._bv.sessionId || !this._bv.tabId || this._bv.pullingBrowserFrame) return;
      if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
      const reqSessionId = this._bv.sessionId;
      const reqTabId = this._bv.tabId;
      const reqCid = this._bv.cascadeId;
      this._bv.pullingBrowserFrame = true;
      try {
        const cidQ = reqCid ? `&cascadeId=${encodeURIComponent(reqCid)}` : "";
        const res = await fetch(`/gateway/browser/frame?sessionId=${encodeURIComponent(reqSessionId)}&tabId=${encodeURIComponent(reqTabId)}${cidQ}`);
        const d = await res.json().catch(() => ({}));
        if (!this._bv.open || this._bv.sessionId !== reqSessionId || this._bv.tabId !== reqTabId) return;
        if (d.widthPx > 0) this._bv.widthPx = d.widthPx;
        if (d.heightPx > 0) this._bv.heightPx = d.heightPx;
        if (d.imageData) {
          const src = this._sanitizeBrowserFrameDataUrl(d.imageData, d.mimeType);
          if (src) {
            const img = document.getElementById("p4-bv-img");
            const loading = document.getElementById("p4-bv-loading");
            if (img) {
              img.src = src;
              img.classList.remove("hidden");
            }
            loading?.classList.add("hidden");
          }
        }
        if (d.tab?.url) {
          const urlEl = document.getElementById("p4-bv-url");
          if (urlEl && document.activeElement !== urlEl && !urlEl.value) urlEl.value = d.tab.url;
        }
      } catch (_) {} finally {
        this._bv.pullingBrowserFrame = false;
      }
    },

    async ensureBrowserControl() {
      if (this._bv.controlToken) return this._bv.controlToken;
      const reqSessionId = this._bv.sessionId;
      const reqTabId = this._bv.tabId;
      const reqCid = this._bv.cascadeId;
      if (!reqSessionId || !reqTabId) return "";
      try {
        const takeBody = { sessionId: reqSessionId, tabId: reqTabId, leaseSeconds: 90 };
        if (reqCid) takeBody.cascadeId = reqCid;
        const res = await fetch("/gateway/browser/takeover", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(takeBody),
        });
        const d = await res.json().catch(() => ({}));
        if (!this._bv.open || this._bv.sessionId !== reqSessionId || this._bv.tabId !== reqTabId) {
          if (d.controlToken) {
            const relBody = { sessionId: reqSessionId, tabId: reqTabId, controlToken: d.controlToken };
            if (reqCid) relBody.cascadeId = reqCid;
            fetch("/gateway/browser/release", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify(relBody),
            }).catch(() => {});
          }
          return "";
        }
        if (d.controlToken) {
          this._bv.controlToken = d.controlToken;
          this.updateTakeoverButton();
          this.setBrowserNotice(_t("已接管内置浏览器控制权"), false);
          return d.controlToken;
        }
        this.setBrowserNotice(d.error || _t("接管浏览器失败"), true);
        return "";
      } catch (err) {
        if (this._bv.open && this._bv.sessionId === reqSessionId && this._bv.tabId === reqTabId) {
          this.setBrowserNotice(err?.message || _t("接管浏览器失败"), true);
        }
        return "";
      }
    },

    async releaseBrowserControl() {
      if (this._bv.sessionId && this._bv.tabId && this._bv.controlToken) {
        const relBody = { sessionId: this._bv.sessionId, tabId: this._bv.tabId, controlToken: this._bv.controlToken };
        if (this._bv.cascadeId) relBody.cascadeId = this._bv.cascadeId;
        await fetch("/gateway/browser/release", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(relBody),
        }).catch(() => {});
      }
      this._bv.controlToken = "";
      this.updateTakeoverButton();
      this.setBrowserNotice(_t("已释放控制权"), false);
    },

    async sendBrowserAction(action, extra = {}) {
      const tok = await this.ensureBrowserControl();
      if (!tok) return;
      const ctrlBody = {
        sessionId: this._bv.sessionId,
        tabId: this._bv.tabId,
        controlToken: tok,
        action,
        ...extra,
      };
      if (this._bv.cascadeId) ctrlBody.cascadeId = this._bv.cascadeId;
      await fetch("/gateway/browser/control", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(ctrlBody),
      }).catch(() => {});
      setTimeout(() => this.pullBrowserFrame(), 120);
    },

    closeBrowserViewer() {
      this._bv.open = false;
      this._bv.openSeq = (this._bv.openSeq || 0) + 1;
      if (this._bv.pollTimer) {
        clearInterval(this._bv.pollTimer);
        this._bv.pollTimer = 0;
      }
      if (this._bv.sessionId && this._bv.tabId) {
        const sid = this._bv.sessionId;
        const tid = this._bv.tabId;
        const tok = this._bv.controlToken;
        const cid = this._bv.cascadeId;
        if (tok) {
          const relBody = { sessionId: sid, tabId: tid, controlToken: tok };
          if (cid) relBody.cascadeId = cid;
          fetch("/gateway/browser/release", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(relBody),
          }).catch(() => {});
        }
        fetch("/gateway/browser/close", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sessionId: sid, tabId: tid }),
        }).catch(() => {});
      }
      const shouldRestoreOAuth = Boolean(this._bv.restoreOAuthOnClose && !this._bv.sessionId);
      this._bv.restoreOAuthOnClose = false;
      this._bv.sessionId = "";
      this._bv.tabId = "";
      this._bv.controlToken = "";
      this._bvZoom?.controller?.reset?.({ silent: true });
      document.getElementById("p4-browser-overlay")?.classList.add("hidden");
      if (shouldRestoreOAuth) {
        document.getElementById("p4-oauth-overlay")?.classList.remove("hidden");
      }
    },

    // --- 2. OAuth Hybrid Modal (Built-in Browser Takeover + Loopback Callback Forward + MCP Auth Code) ---
    openOAuthHybrid({ title = _t("OAuth 登录"), startResponse = {}, mcpServerName = "", onCompleted = null } = {}) {
      let overlay = document.getElementById("p4-oauth-overlay");
      if (!overlay) {
        overlay = document.createElement("div");
        overlay.id = "p4-oauth-overlay";
        overlay.className = "ios-sheet-overlay hidden";
        document.body.appendChild(overlay);
      }
      const rawAuthUrl = typeof startResponse.authUrl === "string" ? startResponse.authUrl.trim() : "";
      const authUrl = /^https?:\/\//i.test(rawAuthUrl) ? rawAuthUrl : "";
      const isLoopback = !!startResponse.isLoopbackCallback;
      const activeBrowserCid = this._resolveBrowserCascadeId("");
      const canUseBuiltinBrowser = Boolean(authUrl && isLoopback && activeBrowserCid);
      overlay.innerHTML = `
        <div class="ios-sheet-card" style="max-height:82vh;">
          <div class="sheet-grabber"></div>
          <div class="sheet-header">
            <button type="button" class="sheet-header-btn" id="p4-oauth-cancel">${_esc(_t("取消"))}</button>
            <h2 class="sheet-title">${_esc(title)}</h2>
            <button type="button" class="sheet-header-btn primary" id="p4-oauth-done">${_esc(_t("完成"))}</button>
          </div>
          <div class="sheet-body" style="padding:14px 16px 24px;display:flex;flex-direction:column;gap:10px;">
            <p class="settings-note" style="margin:0;">${_esc(isLoopback
              ? (canUseBuiltinBrowser
                  ? _t("该认证使用电脑本机回调地址 (127.0.0.1 / localhost)。推荐直接在内置浏览器接管完成登录，或登录后将回调链接粘贴回此处转发给电脑端。")
                  : _t("该认证使用电脑本机回调地址 (127.0.0.1 / localhost)。请在手机系统浏览器完成登录后，将回调链接粘贴回此处转发给电脑端。"))
              : _t("请打开下方授权链接完成登录，完成后点击「完成」。"))}</p>
            ${!authUrl ? `<div class="p4-warn-box">${_esc(startResponse.error || _t("未获取到有效的授权链接，请关闭后重试。"))}</div>` : ""}
            ${canUseBuiltinBrowser ? `<button type="button" class="git-btn primary" id="p4-oauth-host-browser">${_esc(_t("在内置浏览器直接接管登录"))}</button>` : ""}
            ${authUrl ? `<a class="git-btn" style="text-align:center;text-decoration:none;" href="${_esc(authUrl)}" target="_blank" rel="noopener noreferrer">${_esc(_t("在手机系统浏览器打开"))} ↗</a>` : ""}
            ${isLoopback ? `
              <div class="p3-section-header" style="margin-top:4px;">${_esc(_t("备用：粘贴回调 URL 转发至电脑"))}</div>
              <input type="url" id="p4-oauth-cb-url" class="p3-input monospaced" placeholder="http://127.0.0.1:.../callback?code=..." />
              <button type="button" class="p3-mini-btn primary" id="p4-oauth-forward">${_esc(_t("转发回调完成授权"))}</button>
            ` : ""}
            ${mcpServerName ? `
              <div class="p3-section-header" style="margin-top:4px;">${_esc(_t("或手动提交 MCP 授权码 (Code)"))}</div>
              <input type="text" id="p4-oauth-mcp-code" class="p3-input monospaced" placeholder="code" />
              <button type="button" class="p3-mini-btn" id="p4-oauth-mcp-submit">${_esc(_t("提交 MCP 授权码"))}</button>
            ` : ""}
            <div id="p4-oauth-status" class="settings-note" style="margin:0;"></div>
          </div>
        </div>`;
      overlay.classList.remove("hidden");

      const dismiss = () => {
        overlay.classList.add("hidden");
      };
      const done = () => {
        overlay.classList.add("hidden");
        onCompleted?.();
      };
      overlay.onclick = (e) => { if (e.target === overlay) dismiss(); };
      document.getElementById("p4-oauth-cancel")?.addEventListener("click", dismiss);
      document.getElementById("p4-oauth-done")?.addEventListener("click", done);
      document.getElementById("p4-oauth-host-browser")?.addEventListener("click", () => {
        if (!authUrl || !activeBrowserCid) return;
        overlay.classList.add("hidden");
        this.openBrowserViewer({ initialUrl: authUrl, cascadeId: activeBrowserCid, restoreOAuthOnClose: true });
      });
      document.getElementById("p4-oauth-forward")?.addEventListener("click", async () => {
        const cb = document.getElementById("p4-oauth-cb-url")?.value.trim();
        const stEl = document.getElementById("p4-oauth-status");
        if (!cb) return;
        try {
          const r = await fetch("/gateway/oauth/callback-forward", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ callbackUrl: cb }),
          });
          const d = await r.json().catch(() => ({}));
          if (stEl) stEl.textContent = r.ok && d.ok ? (d.message || _t("回调已成功转发至电脑端")) : (d.error || _t("转发失败"));
          if (r.ok && d.ok) onCompleted?.();
        } catch (err) {
          if (stEl) stEl.textContent = err?.message || _t("转发失败");
        }
      });
      document.getElementById("p4-oauth-mcp-submit")?.addEventListener("click", async () => {
        const code = document.getElementById("p4-oauth-mcp-code")?.value.trim();
        const stEl = document.getElementById("p4-oauth-status");
        if (!code) return;
        try {
          const r = await fetch("/gateway/mcp/oauth/complete", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ serverName: mcpServerName, authorizationCode: code }),
          });
          const d = await r.json().catch(() => ({}));
          if (stEl) stEl.textContent = r.ok && d.ok !== false ? _t("MCP 授权已提交") : (d.error || _t("提交失败"));
          if (r.ok && d.ok !== false) onCompleted?.();
        } catch (err) {
          if (stEl) stEl.textContent = err?.message || _t("提交失败");
        }
      });
    },

    // --- 3. Host Updates: Antigravity Desktop + mgy Gateway (Settings -> About Subpage) ---
    bindDesktopUpdateRow() {
      const btn = document.getElementById("btn-settings-desktop-update");
      if (!btn) return;
      btn.addEventListener("click", () => {
        if (window.V233?.openSettingsSubpage) {
          window.V233.openSettingsSubpage("hostUpdates");
        }
      });
      this.refreshSettingsDesktopUpdateRow();
    },

    async refreshSettingsDesktopUpdateRow() {
      const verEl = document.getElementById("settings-desktop-version");
      const badgeEl = document.getElementById("settings-desktop-update-badge");
      if (!verEl && !badgeEl) return;
      try {
        const [dRes, gRes] = await Promise.all([
          fetch("/gateway/desktop/update").then((r) => (r.ok ? r.json() : null)).catch(() => null),
          fetch("/gateway/self/update").then((r) => (r.ok ? r.json() : null)).catch(() => null),
        ]);
        if (dRes) this._hostUpdatesCache = { ...(this._hostUpdatesCache || {}), desktop: dRes };
        if (gRes) this._hostUpdatesCache = { ...(this._hostUpdatesCache || {}), gateway: gRes };
        const anyUpdate = !!(dRes?.updateAvailable || gRes?.updateAvailable);
        const hasAny = !!(dRes || gRes);
        if (badgeEl) badgeEl.classList.toggle("hidden", !anyUpdate);
        if (verEl) verEl.textContent = !anyUpdate && hasAny ? _t("已是最新") : "";
      } catch (_) {}
    },

    unmountHostUpdatesSubpage() {
      this._gwUpdatePollGen = (this._gwUpdatePollGen || 0) + 1;
      if (this._gwUpdatePollTimer) {
        clearTimeout(this._gwUpdatePollTimer);
        this._gwUpdatePollTimer = null;
      }
      this._hostUpdatesReload = null;
      this._hostUpdatesBusyFn = null;
      this._hostUpdatesRender = null;
    },

    rerenderHostUpdatesSubpage() {
      if (typeof this._hostUpdatesRender === "function") {
        this._hostUpdatesRender();
      }
    },

    refreshHostUpdatesSubpage() {
      if (typeof this._hostUpdatesReload === "function" && !(this._hostUpdatesBusyFn && this._hostUpdatesBusyFn())) {
        this._hostUpdatesReload(true);
      }
    },

    async mountHostUpdatesSubpage() {
      const container = document.getElementById("settings-sub-host-updates");
      if (!container) return;

      this.unmountHostUpdatesSubpage();

      const state = {
        desktop: this._hostUpdatesCache?.desktop || null,
        desktopErr: "",
        desktopNotice: "",
        changelog: "",
        gateway: this._hostUpdatesCache?.gateway || null,
        gatewayUnsupported: false,
        gatewayErr: "",
        gatewayNotice: "",
        gwChannel: (this._hostUpdatesCache?.gateway?.channel === "beta" || String(this._hostUpdatesCache?.gateway?.currentVersion || "").includes("-")) ? "beta" : "stable",
        gwWaitingReconnect: false,
        loading: true,
      };

      const recommendedGatewayCmd = () => {
        const g = state.gateway || {};
        const method = String(g.installMethod || "").toLowerCase();
        const reason = String(g.cannotUpdateReason || "").toLowerCase();
        const isBeta = state.gwChannel === "beta";
        const isBrew = method === "homebrew" || reason.includes("homebrew") || reason.includes("brew upgrade");
        const isWinGet = method === "winget" || reason.includes("winget");
        const isReadonly = method === "readonly" || reason.includes("sudo mgy update");
        const isWin = String(g.os || "").toLowerCase() === "windows";
        if (isBeta) {
          if (isBrew || isWinGet) return "mgy update --beta -force";
          if (isReadonly && !isWin) return "sudo mgy update --beta";
          return "mgy update --beta";
        }
        if (isBrew) return "brew upgrade mgy";
        if (isWinGet) return "winget upgrade GHSaiMo.Multigravity";
        if (isReadonly && !isWin) return "sudo mgy update";
        return "mgy update";
      };

      const buildGatewayAgentPrompt = () => {
        const g = state.gateway || {};
        const curVer = g.currentVersion ? `v${String(g.currentVersion).replace(/^v/i, "")}` : _t("未知");
        const latestVer = g.latestVersion ? `v${String(g.latestVersion).replace(/^v/i, "")}` : "";
        const chLabel = state.gwChannel === "beta" ? _t("测试版 (Beta)") : _t("正式版");
        const hostEnv = [g.os, g.arch].filter(Boolean).join("/") || _t("未知");
        const errDetail = state.gatewayUnsupported
          ? _t("当前网关版本较旧，不支持远程自更新接口 (HTTP 404)")
          : (state.gatewayErr || g.checkError || g.cannotUpdateReason || "");
        const cmd = recommendedGatewayCmd();
        const rollbackHint = g.currentVersion
          ? `mgy update -version v${String(g.currentVersion).replace(/^v/i, "")}`
          : "mgy update -version <previous-version>";
        const lines = [
          _t("请帮我排查并升级本机的 Multigravity (mgy) 网关。"),
          "",
          `${_t("当前环境")}：`,
          `- ${_t("当前网关版本")}：${curVer}`,
          ...(latestVer ? [`- ${_t("目标通道与版本")}：${chLabel} (${latestVer})`] : [`- ${_t("目标通道")}：${chLabel}`]),
          `- ${_t("宿主机环境")}：${hostEnv}`,
          ...(errDetail ? [`- ${_t("错误或限制")}：${String(errDetail).slice(0, 300)}`] : []),
          `- ${_t("建议升级命令")}：\`${cmd}\``,
          "",
          `${_t("执行要求")}：`,
          `1. ${_t("先检查 mgy 当前安装路径与运行托管方式（mgy service status、launchd / systemd / Windows 服务 / tmux 或前台终端），并定位上述报错或无法一键更新的原因。")}`,
          `2. ${_t("执行合适的升级命令升级 mgy；若需要管理员/sudo 密码或交互确认，请先暂停并告知我，不要卡死在终端提示。")}`,
          `3. ${_t("升级完成后，请以原本的托管方式通过异步延迟 1-2 秒的方式重启 mgy（切勿直接杀掉进程后不拉起），重启期间手机会短暂断连数秒后自动重连。")}`,
          `4. ${_t("若升级失败或新版本启动异常，请先排查根因；必要时协助回滚至原版本")}（\`${rollbackHint}\`）。`,
        ];
        return lines.join("\n");
      };

      const handoffToAgent = () => {
        const promptText = buildGatewayAgentPrompt();
        if (typeof closeSettingsSheet === "function") closeSettingsSheet();
        if (typeof startDraftSession === "function") {
          startDraftSession({
            isPure: true,
            name: _t("新对话"),
            path: "",
            uri: "",
            rawId: "outside-of-project",
            prefillText: promptText,
          });
        } else if (navigator.clipboard?.writeText) {
          navigator.clipboard.writeText(promptText).then(() => showToast?.(_t("已复制升级排查指令"), 2500)).catch(() => {});
        }
      };

      const isGwBusy = (g) => !!g && ["checking", "downloading", "verifying", "replacing", "restarting"].includes(g.state);

      const gwStageText = () => {
        if (state.gwWaitingReconnect) return _t("正在重启网关并自动重连...");
        if (state.gateway?.stageMessage) return state.gateway.stageMessage;
        switch (state.gateway?.state) {
          case "checking": return _t("正在检查 mgy 最新版本...");
          case "downloading": return _t("正在下载 mgy 新版本...");
          case "verifying": return _t("正在校验文件完整性...");
          case "replacing": return _t("正在替换网关程序...");
          case "restarting": return _t("正在重启网关并自动重连...");
          default: return _t("正在更新 mgy 网关...");
        }
      };

      const render = () => {
        const body = document.getElementById("settings-sub-host-updates");
        if (!body) return;
        const d = state.desktop;
        const g = state.gateway;
        const busy = isGwBusy(g) || state.gwWaitingReconnect;
        const anyUpdate = !!(d?.updateAvailable || g?.updateAvailable);
        const hasAny = !!(d || g);
        const bothFailed = !state.loading && !hasAny && (!!state.desktopErr || !!state.gatewayErr);

        const refreshBtn = document.getElementById("btn-settings-host-refresh");
        if (refreshBtn) refreshBtn.disabled = state.loading || busy;

        const fmtVer = (v) => (v ? `v${String(v).replace(/^v/i, "")}` : "");
        const dCur = d?.currentVersion ? fmtVer(d.currentVersion) : (state.desktopErr ? _t("未连接") : "-");
        const dLatest = fmtVer(d?.latestVersion);
        const gCur = g?.currentVersion ? fmtVer(g.currentVersion) : "-";
        const gLatest = fmtVer(g?.latestVersion);

        const heroTone = (state.loading && !hasAny)
          ? "neutral"
          : (bothFailed ? "warn" : ((anyUpdate || busy) ? "accent" : "ok"));
        const heroTitle = (state.loading && !hasAny)
          ? _t("正在检查更新...")
          : (bothFailed
            ? _t("检查更新失败")
            : (state.gwWaitingReconnect
              ? _t("正在重启网关...")
              : (anyUpdate ? _t("发现新版本") : _t("已是最新版本"))));
        let heroSubtitle = "";
        if (!(state.loading && !hasAny) && !bothFailed) {
          if (state.gwWaitingReconnect) heroSubtitle = _t("mgy 网关正在重启并恢复连接，请稍候");
          else if (d?.updateAvailable && g?.updateAvailable) heroSubtitle = _t("Antigravity 桌面端与 mgy 网关均有新版本");
          else if (d?.updateAvailable) heroSubtitle = dLatest ? `${_t("Antigravity 桌面端")} → ${dLatest}` : _t("Antigravity 桌面端更新");
          else if (g?.updateAvailable) heroSubtitle = gLatest ? `${_t("mgy 网关")} → ${gLatest}` : _t("mgy 网关");
          else if (d && g) heroSubtitle = _t("宿主机 Antigravity 与 mgy 网关均已是最新版本");
          else if (g) heroSubtitle = _t("宿主机 mgy 网关已是最新版本");
          else if (d) heroSubtitle = _t("宿主机 Antigravity 已是最新版本");
        }

        const badgeSvg = heroTone === "ok"
          ? `<span class="p4-host-hero-badge ok">✓</span>`
          : (heroTone === "accent" && !busy
            ? `<span class="p4-host-hero-badge accent">↓</span>`
            : (heroTone === "warn" ? `<span class="p4-host-hero-badge warn">!</span>` : ""));

        const mdHtml = state.changelog && typeof renderMarkdown === "function"
          ? `<div class="p4-host-changelog-title">${_esc(_t("桌面端更新日志"))}</div><div class="p4-host-card"><div class="md-viewer-markdown">${renderMarkdown(state.changelog)}</div></div>`
          : "";

        body.innerHTML = `
          <div class="p4-host-hero">
            <div class="p4-host-hero-ring ${heroTone}">
              ${(state.loading && !hasAny) || busy
                ? `<div class="ios-spinner"></div>`
                : `<svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="3" width="20" height="14" rx="2" ry="2"></rect><line x1="8" y1="21" x2="16" y2="21"></line><line x1="12" y1="17" x2="12" y2="21"></line></svg>`}
              ${badgeSvg}
            </div>
            <div class="p4-host-hero-title">${_esc(heroTitle)}</div>
            ${heroSubtitle ? `<div class="p4-host-hero-sub">${_esc(heroSubtitle)}</div>` : ""}
          </div>

          ${hasAny || !state.loading ? `
          <div class="p4-host-card">
            <div class="p4-host-card-head">
              <span class="p4-host-card-title">${_esc(_t("Antigravity 桌面端"))}</span>
              ${d?.updateAvailable ? `<span class="p4-badge-warn">${_esc(_t("有更新"))}</span>` : (d ? `<span class="p4-host-ok-tag">${_esc(_t("已是最新"))}</span>` : "")}
            </div>
            <div class="p4-host-kv"><span>${_esc(_t("当前桌面端版本"))}</span><code>${_esc(dCur)}</code></div>
            ${dLatest ? `<div class="p4-host-kv"><span>${_esc(_t("最新可用版本"))}</span><code class="${d?.updateAvailable ? "p4-host-ver-new" : ""}">${_esc(dLatest)}</code></div>` : ""}
            ${d?.updateAvailable && d.runningCount > 0 ? `<div class="p4-warn-box">${_esc(_t(`注意：电脑端当前有 ${d.runningCount} 个活跃会话运行中，应用更新会重启桌面客户端。`))}</div>` : ""}
            ${state.desktopNotice ? `<div class="p4-host-ok">${_esc(state.desktopNotice)}</div>` : ""}
            ${state.desktopErr ? `<div class="p4-host-err">${_esc(state.desktopErr)}</div>` : ""}
            ${d?.updateAvailable && !state.desktopNotice ? `<button type="button" class="p3-mini-btn primary p4-host-action-btn" id="p4-du-apply">${_esc(_t("立即更新桌面端"))}</button>` : ""}
          </div>

          <div class="p4-host-card">
            <div class="p4-host-card-head">
              <span class="p4-host-card-title">${_esc(_t("mgy 网关"))}</span>
              ${g?.updateAvailable && !busy ? `<span class="p4-badge-warn">${_esc(_t("有更新"))}</span>` : (g && !busy && !state.gatewayUnsupported && !g.checkError ? `<span class="p4-host-ok-tag">${_esc(_t("已是最新"))}</span>` : "")}
            </div>
            ${state.gatewayUnsupported ? `<div class="p4-host-muted">${_esc(_t("当前网关版本暂不支持远程自更新检测，请在电脑端执行 mgy update 升级。"))}</div>` : `
              <div class="p4-host-channel-row">
                <span>${_esc(_t("更新通道"))}</span>
                <div class="p4-host-channel-seg" role="group" aria-label="${_esc(_t("更新通道"))}">
                  <button type="button" class="p4-host-channel-btn${state.gwChannel === "stable" ? " active" : ""}" data-p4-gw-channel="stable" ${state.loading || busy ? "disabled" : ""}>${_esc(_t("正式版"))}</button>
                  <button type="button" class="p4-host-channel-btn${state.gwChannel === "beta" ? " active" : ""}" data-p4-gw-channel="beta" ${state.loading || busy ? "disabled" : ""}>Beta</button>
                </div>
              </div>
              <div class="p4-host-kv"><span>${_esc(_t("当前网关版本"))}</span><code>${_esc(gCur)}</code></div>
              ${gLatest ? `<div class="p4-host-kv"><span>${_esc(_t("最新可用版本"))}</span><code class="${g?.updateAvailable ? "p4-host-ver-new" : ""}">${_esc(gLatest)}</code></div>` : (g?.checkError ? `<div class="p4-host-kv"><span>${_esc(_t("最新可用版本"))}</span><span class="p4-host-warn-text">${_esc(_t("检测失败"))}</span></div>` : "")}
              ${busy ? `<div class="p4-host-progress"><div class="ios-spinner" style="width:14px;height:14px;border-width:2px;"></div><span>${_esc(gwStageText())}</span></div>` : ""}
              ${g?.updateAvailable && !busy && g.runningCount > 0 ? `<div class="p4-warn-box">${_esc(_t(`当前有 ${g.runningCount} 个活跃会话运行中，重启网关会短暂断开重连，不会中断电脑端任务。`))}</div>` : ""}
              ${state.gatewayNotice ? `<div class="p4-host-ok">${_esc(state.gatewayNotice)}</div>` : ""}
              ${state.gatewayErr ? `<div class="p4-host-err">${_esc(state.gatewayErr)}</div>` : ""}
              ${g?.updateAvailable && !busy ? (g.canSelfUpdate
                ? `<button type="button" class="p3-mini-btn primary p4-host-action-btn" id="p4-gw-apply">${_esc(state.gwChannel === "beta" ? _t("升级并重启 mgy 网关 (Beta)") : _t("升级并重启 mgy 网关"))}</button>`
                : `<div class="p4-warn-box">${_esc(g.cannotUpdateReason || _t("当前安装环境不支持一键覆盖，请在电脑端执行 mgy update 升级。"))}</div>`) : ""}
            `}
            ${(() => {
              if (busy || !(state.gatewayUnsupported || !!state.gatewayErr || !!g?.checkError || (g?.updateAvailable && !g?.canSelfUpdate))) return "";
              const method = String(g?.installMethod || "").toLowerCase();
              const isHostManualOnly = method === "container" || method === "bind_mount" || method === "noexec";
              const showAgentBtn = !isHostManualOnly && !g?.hubHeadless;
              const showCopyBtn = !isHostManualOnly;
              if (!showAgentBtn && !showCopyBtn) return "";
              return `
                <div class="p4-host-fallback-actions">
                  ${showAgentBtn ? `<button type="button" class="p3-mini-btn primary p4-host-action-btn" id="p4-gw-agent">${_esc(_t("转发给 Agent 协助升级/排查"))}</button>` : ""}
                  ${showCopyBtn ? `<button type="button" class="p3-mini-btn p4-host-secondary-btn" id="p4-gw-copy-cmd">${_esc(_t("复制升级命令"))}: <code>${_esc(recommendedGatewayCmd())}</code></button>` : ""}
                </div>
              `;
            })()}
          </div>

          ${mdHtml}` : ""}`;

        document.getElementById("p4-du-apply")?.addEventListener("click", async (e) => {
          if (!(await window.MgyDialog.confirm(_t("确认重启并更新桌面端？更新期间 Antigravity 将短暂重启。"), { destructive: true }))) return;
          e.target.disabled = true;
          const r = await fetch("/gateway/desktop/update/apply", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ confirm: true }),
          });
          const res = await r.json().catch(() => ({}));
          if (r.ok && res.ok) {
            state.desktopNotice = res.message || _t("已下发桌面端更新指令");
            state.desktopErr = "";
            showToast?.(state.desktopNotice, 3000);
          } else {
            state.desktopErr = res.error || _t("触发更新失败");
            showToast?.(state.desktopErr, 3000);
          }
          render();
        });

        body.querySelectorAll("[data-p4-gw-channel]").forEach((btn) => {
          btn.addEventListener("click", () => {
            const nextCh = btn.getAttribute("data-p4-gw-channel");
            if ((nextCh === "stable" || nextCh === "beta") && nextCh !== state.gwChannel && !state.loading && !busy) {
              state.gwChannel = nextCh;
              state.gatewayErr = "";
              state.gatewayNotice = "";
              loadAll(true);
            }
          });
        });

        document.getElementById("p4-gw-agent")?.addEventListener("click", () => {
          handoffToAgent();
        });

        document.getElementById("p4-gw-copy-cmd")?.addEventListener("click", () => {
          const cmd = recommendedGatewayCmd();
          if (navigator.clipboard?.writeText) {
            navigator.clipboard.writeText(cmd)
              .then(() => showToast?.(`${_t("已复制升级命令")}: ${cmd}`, 2500))
              .catch(() => showToast?.(cmd, 3000));
          } else {
            showToast?.(cmd, 3000);
          }
        });

        document.getElementById("p4-gw-apply")?.addEventListener("click", async (e) => {
          if (!(await window.MgyDialog.confirm(_t("确认更新并重启 mgy 网关？电脑端将下载校验最新版本并重启，期间会短暂断开重连。"), { destructive: true }))) return;
          e.target.disabled = true;
          state.gatewayErr = "";
          state.gatewayNotice = "";
          const prevVer = state.gateway?.currentVersion || "";
          const expectedVer = state.gateway?.latestVersion || "";
          try {
            const r = await fetch("/gateway/self/update/apply", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ confirm: true, channel: state.gwChannel }),
            });
            const res = await r.json().catch(() => ({}));
            if (r.ok && res.ok) {
              if (state.gateway) state.gateway = { ...state.gateway, state: res.state || "checking", stageMessage: res.message || "" };
              render();
              startGwPoll(prevVer, expectedVer);
            } else {
              state.gatewayErr = res.error || _t("触发 mgy 网关更新失败");
              render();
            }
          } catch (err) {
            state.gatewayErr = err.message || _t("触发 mgy 网关更新失败");
            render();
          }
        });
      };

      const stopGwPoll = () => {
        this._gwUpdatePollGen = (this._gwUpdatePollGen || 0) + 1;
        if (this._gwUpdatePollTimer) {
          clearTimeout(this._gwUpdatePollTimer);
          this._gwUpdatePollTimer = null;
        }
      };

      const startGwPoll = (previousVersion, expectedVersion) => {
        stopGwPoll();
        const gen = this._gwUpdatePollGen;
        let sawRestarting = state.gateway?.state === "restarting";
        let consecutiveErrors = 0;
        let errorStartedAt = 0;
        const startedAt = Date.now();
        const baseTimeoutMs = 300000; // 5 min base budget
        const maxTimeoutMs = 360000;  // extend up to 6 min while live progress keeps advancing
        const reconnectGraceMs = 90000; // 90s wall-clock reconnect grace during gateway restart
        let deadline = startedAt + baseTimeoutMs;
        let lastStageMsg = String(state.gateway?.stageMessage || "");
        let lastState = String(state.gateway?.state || "");

        const scheduleNext = () => {
          if (this._gwUpdatePollGen !== gen) return;
          if (Date.now() >= deadline) {
            stopGwPoll();
            state.gwWaitingReconnect = false;
            state.gatewayErr = _t("等待更新超时，请刷新检查当前版本");
            render();
            return;
          }
          this._gwUpdatePollTimer = setTimeout(tick, 1200);
        };

        const tick = async () => {
          this._gwUpdatePollTimer = null;
          if (this._gwUpdatePollGen !== gen) return;
          if (Date.now() >= deadline) {
            stopGwPoll();
            state.gwWaitingReconnect = false;
            state.gatewayErr = _t("等待更新超时，请刷新检查当前版本");
            render();
            return;
          }
          try {
            const r = await fetch(`/gateway/self/update?channel=${encodeURIComponent(state.gwChannel)}`);
            if (this._gwUpdatePollGen !== gen) return;
            if (!r.ok) throw new Error(`HTTP ${r.status}`);
            const st = await r.json();
            if (this._gwUpdatePollGen !== gen) return;
            consecutiveErrors = 0;
            errorStartedAt = 0;
            state.gateway = st;

            const curStageMsg = String(st.stageMessage || "");
            const curState = String(st.state || "");
            if (isGwBusy(st) && (curStageMsg !== lastStageMsg || curState !== lastState)) {
              lastStageMsg = curStageMsg;
              lastState = curState;
              const extended = Math.min(startedAt + maxTimeoutMs, Date.now() + 90000);
              if (extended > deadline) deadline = extended;
            }

            if (st.state === "restarting") {
              sawRestarting = true;
              state.gwWaitingReconnect = true;
              render();
              scheduleNext();
              return;
            }
            if (isGwBusy(st)) {
              render();
              scheduleNext();
              return;
            }
            if (st.state === "failed") {
              stopGwPoll();
              state.gwWaitingReconnect = false;
              state.gatewayErr = st.error || _t("mgy 网关更新失败");
              render();
              return;
            }
            const cur = st.currentVersion || "";
            const versionChanged = cur && previousVersion && cur !== previousVersion;
            const reachedExpected = expectedVersion && cur === expectedVersion;
            if (sawRestarting || versionChanged || reachedExpected || st.state === "completed") {
              stopGwPoll();
              const postStopGen = this._gwUpdatePollGen;
              state.gwWaitingReconnect = false;
              state.gatewayNotice = cur && (sawRestarting || versionChanged || reachedExpected)
                ? `${_t("mgy 网关已升级至")} v${cur}`
                : (st.stageMessage || _t("mgy 网关更新完成"));
              try {
                const fr = await fetch(`/gateway/self/update?channel=${encodeURIComponent(state.gwChannel)}&refresh=1`);
                if (this._gwUpdatePollGen === postStopGen && fr.ok) state.gateway = await fr.json();
              } catch (_) {}
              if (this._gwUpdatePollGen !== postStopGen) return;
              render();
              this.refreshSettingsDesktopUpdateRow();
              return;
            }
            scheduleNext();
          } catch (_) {
            if (this._gwUpdatePollGen !== gen) return;
            consecutiveErrors++;
            const now = Date.now();
            if (!errorStartedAt) errorStartedAt = now;
            state.gwWaitingReconnect = true;
            render();
            if (now - errorStartedAt >= reconnectGraceMs && consecutiveErrors >= 15) {
              stopGwPoll();
              state.gwWaitingReconnect = false;
              state.gatewayErr = _t("网关重启重连超时，请刷新检查状态");
              render();
              return;
            }
            scheduleNext();
          }
        };

        scheduleNext();
      };

      const loadAll = async (forceRefresh) => {
        if (this._hostUpdatesLoadingPromise && !forceRefresh) {
          return this._hostUpdatesLoadingPromise;
        }
        state.loading = true;
        state.desktopErr = "";
        state.gatewayErr = "";
        render();

        const run = (async () => {
          await Promise.all([
            fetch(forceRefresh ? "/gateway/desktop/update?refresh=1" : "/gateway/desktop/update")
              .then(async (r) => {
                const d = await r.json().catch(() => ({}));
                if (r.ok && d.ok !== false) state.desktop = d;
                else state.desktopErr = d.error || `HTTP ${r.status}`;
              })
              .catch((e) => { state.desktopErr = e.message; })
              .then(async () => {
                const currentVer = String(state.desktop?.currentVersion || state.desktop?.latestVersion || "").trim();
                const clUrl = currentVer
                  ? `/gateway/desktop/changelog?version=${encodeURIComponent(currentVer)}`
                  : "/gateway/desktop/changelog";
                try {
                  const r = await fetch(clUrl);
                  if (r.ok) {
                    const cl = await r.json().catch(() => ({}));
                    if (cl && cl.markdown) state.changelog = cl.markdown;
                  }
                } catch (_) {}
              }),
            fetch(`/gateway/self/update?channel=${encodeURIComponent(state.gwChannel)}${forceRefresh ? "&refresh=1" : ""}`)
              .then(async (r) => {
                if (r.status === 404) {
                  state.gatewayUnsupported = true;
                  return;
                }
                const g = await r.json().catch(() => ({}));
                if (r.ok && g.ok !== false) {
                  state.gatewayUnsupported = false;
                  state.gateway = g;
                  if (g.state === "failed" && g.error) state.gatewayErr = g.error;
                  if (isGwBusy(g)) {
                    startGwPoll(g.currentVersion || "", g.targetVersion || g.latestVersion || "");
                  }
                } else {
                  state.gatewayErr = g.error || `HTTP ${r.status}`;
                }
              })
              .catch((e) => { state.gatewayErr = e.message; }),
          ]);

          state.loading = false;
          this._hostUpdatesCache = { desktop: state.desktop, gateway: state.gateway };
          render();
          this.refreshSettingsDesktopUpdateRow();
        })();
        this._hostUpdatesLoadingPromise = run;
        try {
          await run;
        } finally {
          if (this._hostUpdatesLoadingPromise === run) this._hostUpdatesLoadingPromise = null;
        }
      };

      this._hostUpdatesReload = loadAll;
      this._hostUpdatesBusyFn = () => state.loading || isGwBusy(state.gateway) || state.gwWaitingReconnect;
      this._hostUpdatesRender = render;

      await loadAll(false);
    },

    // --- 4. Workspace Code & File Search (Embedded in #sheet-changes) ---
    renderWorkspaceSearchTab(container, cascadeId, mode) {
      if (!container) return;
      const isCode = mode === "code";
      container.innerHTML = `
        <div class="p4-search-bar">
          <input type="search" id="p4-ws-q" class="p3-input" placeholder="${_esc(isCode ? _t("输入代码关键字或正则…") : _t("输入文件名关键字…"))}" />
          <button type="button" id="p4-ws-go" class="p3-mini-btn primary">${_esc(_t("搜索"))}</button>
        </div>
        ${isCode ? `
          <div class="p4-search-opts">
            <label><input type="checkbox" id="p4-ws-regex" /> ${_esc(_t("正则 .*"))}</label>
            <label><input type="checkbox" id="p4-ws-case" /> ${_esc(_t("区分大小写 Aa"))}</label>
          </div>` : ""}
        <div id="p4-ws-results" class="p4-search-results"><div class="p3-empty">${_esc(isCode ? _t("输入关键词检索工作区代码") : _t("输入文件名快速定位文件"))}</div></div>`;

      let searchSeq = 0;
      let searchAbort = null;
      const run = async () => {
        const q = document.getElementById("p4-ws-q")?.value.trim();
        const resEl = document.getElementById("p4-ws-results");
        if (!q || !resEl) return;
        const mySeq = ++searchSeq;
        if (searchAbort) {
          try { searchAbort.abort(); } catch (_) {}
        }
        const ctrl = typeof AbortController === "function" ? new AbortController() : null;
        searchAbort = ctrl;
        resEl.innerHTML = `<div class="sheet-state"><div class="ios-spinner"></div><p>${_esc(_t("正在检索工作区…"))}</p></div>`;
        try {
          const endpoint = isCode ? "/gateway/search/code" : "/gateway/search/files";
          const payload = isCode
            ? { cascadeId, query: q, isRegex: !!document.getElementById("p4-ws-regex")?.checked, caseSensitive: !!document.getElementById("p4-ws-case")?.checked, maxResults: 60 }
            : { cascadeId, query: q, maxResults: 60 };
          const r = await fetch(endpoint, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload), signal: ctrl?.signal });
          const d = await r.json().catch(() => ({}));
          if (mySeq !== searchSeq || !resEl.isConnected) return;
          const hits = Array.isArray(d.results) ? d.results : [];
          if (!hits.length) {
            resEl.innerHTML = `<div class="p3-empty">${_esc(isCode ? _t("未找到匹配的代码片段") : _t("未找到匹配的文件"))}</div>`;
            return;
          }
          resEl.innerHTML = hits.map((h, i) => isCode ? `
            <button type="button" class="p4-hit-card" data-hit-idx="${i}">
              <div class="p4-hit-head"><span class="monospaced">${_esc(h.relativePath || h.path)}</span><span class="p4-hit-line">L${Number(h.lineNumber) || 1}</span></div>
              <div class="p4-hit-snippet monospaced">${_esc((h.snippet || "").trim())}</div>
            </button>` : `
            <button type="button" class="p4-hit-card" data-hit-idx="${i}">
              <div class="p4-hit-head"><span class="monospaced">${h.isDirectory ? "📁 " : "📄 "}${_esc(h.relativePath || h.path)}</span></div>
            </button>`).join("");
          resEl.querySelectorAll("[data-hit-idx]").forEach((btn) => {
            btn.addEventListener("click", () => {
              const hit = hits[Number(btn.getAttribute("data-hit-idx"))];
              if (!hit || hit.isDirectory) return;
              const hitUri = hit.uri || hit.path;
              const hitTitle = hit.relativePath || hit.path;
              if (
                typeof window.isRasterImagePath === "function" &&
                (window.isRasterImagePath(hitUri) || window.isRasterImagePath(hitTitle)) &&
                typeof ImageViewerManager !== "undefined" &&
                typeof ImageViewerManager.open === "function" &&
                typeof resolveMediaRawUrl === "function"
              ) {
                const rawImgUrl = resolveMediaRawUrl(hitUri);
                if (rawImgUrl) {
                  const fullImgUrl = typeof resolveImageOriginalUrl === "function" ? resolveImageOriginalUrl(rawImgUrl) : rawImgUrl;
                  const thumbImgUrl = typeof withImagePreviewUrl === "function" ? withImagePreviewUrl(rawImgUrl, "thumb") : rawImgUrl;
                  ImageViewerManager.open(fullImgUrl, hitTitle || hitUri, thumbImgUrl);
                  return;
                }
              }
              if (typeof openMarkdownViewer === "function") {
                openMarkdownViewer(hitUri, hitTitle);
              }
            });
          });
        } catch (err) {
          if (err?.name === "AbortError" || mySeq !== searchSeq || !resEl.isConnected) return;
          resEl.innerHTML = `<div class="sheet-state warn"><p>${_esc(err.message)}</p></div>`;
        } finally {
          if (searchAbort === ctrl) searchAbort = null;
        }
      };

      document.getElementById("p4-ws-go")?.addEventListener("click", run);
      document.getElementById("p4-ws-q")?.addEventListener("keydown", (e) => {
        if (e.key === "Enter") run();
      });
    },

    // --- 5. RemotingService SSH Hosts (Embedded inside #sheet-new) ---
    async renderRemoteSshSection(container) {
      if (!container) return;
      const remotesFeatureId = (typeof GATEWAY_FEATURE !== "undefined" && GATEWAY_FEATURE.REMOTES) || "remotes";
      const remotesAvail = typeof isFeatureAvailable !== "function" || isFeatureAvailable(remotesFeatureId);
      if (!remotesAvail) {
        this._sshRenderSeq = (this._sshRenderSeq || 0) + 1;
        container.innerHTML = "";
        this.renderCloudRemoteExtras(container);
        return;
      }
      container.innerHTML = `
        <div class="p4-ssh-section">
          <div class="p3-section-header">
            <span>${_esc(_t("SSH 远端主机"))}</span>
            <button type="button" class="p3-mini-btn" id="p4-ssh-add-toggle">${_esc(_t("+ 添加主机"))}</button>
          </div>
          <div id="p4-ssh-add-form" class="p3-form-card hidden">
            <input type="text" id="p4-ssh-name" class="p3-input" placeholder="${_esc(_t("主机名称"))}" />
            <input type="text" id="p4-ssh-host" class="p3-input monospaced" placeholder="${_esc(_t("主机地址 (IP / 域名)"))}" />
            <div style="display:flex;gap:8px;">
              <input type="text" id="p4-ssh-user" class="p3-input" style="flex:1;" placeholder="${_esc(_t("用户名"))}" />
              <input type="number" id="p4-ssh-port" class="p3-input monospaced" style="width:82px;" value="22" placeholder="22" />
            </div>
            <div class="p3-form-actions">
              <button type="button" class="p3-mini-btn" id="p4-ssh-add-cancel">${_esc(_t("取消"))}</button>
              <button type="button" class="p3-mini-btn primary" id="p4-ssh-add-save">${_esc(_t("保存"))}</button>
            </div>
          </div>
          <div id="p4-ssh-list" class="p3-list"><div class="p3-empty">${_esc(_t("正在加载远端主机…"))}</div></div>
        </div>`;

      document.getElementById("p4-ssh-add-toggle")?.addEventListener("click", () => {
        document.getElementById("p4-ssh-add-form")?.classList.toggle("hidden");
      });
      document.getElementById("p4-ssh-add-cancel")?.addEventListener("click", () => {
        document.getElementById("p4-ssh-add-form")?.classList.add("hidden");
      });
      document.getElementById("p4-ssh-add-save")?.addEventListener("click", async () => {
        const host = document.getElementById("p4-ssh-host")?.value.trim();
        const name = document.getElementById("p4-ssh-name")?.value.trim() || host;
        const user = document.getElementById("p4-ssh-user")?.value.trim();
        const port = parseInt(document.getElementById("p4-ssh-port")?.value || "22", 10) || 22;
        if (!host) return;
        try {
          const r = await fetch("/gateway/remotes/save", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ name, host, user, port }),
          });
          if (r.ok) {
            document.getElementById("p4-ssh-add-form")?.classList.add("hidden");
            this.renderRemoteSshSection(container);
          } else {
            const errData = await r.json().catch(() => ({}));
            showToast?.(errData.error || _t("保存远端主机失败"), 3000);
          }
        } catch (err) {
          showToast?.(err?.message || _t("保存远端主机失败"), 3000);
        }
      });

      const parseMultiHop = (rm) => {
        const rawCandidate = typeof rm?.remoteMultiHopRaw === "string" && rm.remoteMultiHopRaw.trim()
          ? rm.remoteMultiHopRaw.trim()
          : (typeof rm?.remoteMultiHop === "string"
            ? rm.remoteMultiHop.trim()
            : (typeof rm?.remoteMultiHop?.raw === "string" ? rm.remoteMultiHop.raw.trim() : ""));
        if (Array.isArray(rm?.remoteMultiHop?.hops) && rm.remoteMultiHop.hops.length > 0) {
          return { raw: rawCandidate, hops: rm.remoteMultiHop.hops };
        }
        if (!rawCandidate) return { raw: "", hops: [] };
        const hops = rawCandidate.split("|").map((seg) => {
          const s = seg.trim();
          if (!s) return null;
          if (s.includes("://")) {
            try {
              const u = new URL(s);
              return {
                scheme: u.protocol.replace(/:$/, "").toLowerCase(),
                host: u.hostname,
                user: u.username || "",
                port: u.port ? parseInt(u.port, 10) : 0,
              };
            } catch (_) {}
          }
          return { host: s };
        }).filter(Boolean);
        return { raw: rawCandidate, hops };
      };

      const listEl = document.getElementById("p4-ssh-list");
      const sshSeq = (this._sshRenderSeq = (this._sshRenderSeq || 0) + 1);
      try {
        const res = await fetch("/gateway/remotes");
        const data = await res.json().catch(() => ({}));
        if (sshSeq !== this._sshRenderSeq || !listEl || listEl.isConnected === false) return;
        if (res.ok && (data.unsupported === true || data.supported === false)) {
          if (typeof markFeatureUnavailable === "function") {
            markFeatureUnavailable(remotesFeatureId);
          }
          const secEl = container.querySelector?.(".p4-ssh-section");
          if (secEl && typeof secEl.remove === "function") {
            secEl.remove();
          } else {
            container.innerHTML = "";
          }
          this.renderCloudRemoteExtras(container);
          return;
        }
        if (!res.ok || data.ok === false) {
          const msg = data.error || `HTTP ${res.status}`;
          listEl.innerHTML = `<div class="p3-empty" style="color:var(--error,#ef4444);">${_esc(msg)}</div>`;
          this.renderCloudRemoteExtras(container);
          return;
        }
        if (data.connectedError) {
          showToast?.(data.connectedError, 3000);
        }
        const remotes = Array.isArray(data.remotes) ? data.remotes : [];
        const connectedIds = new Set();
        (Array.isArray(data.connected) ? data.connected : []).forEach((c) => {
          const parsed = parseMultiHop(c);
          if (c.remoteId) connectedIds.add(c.remoteId);
          if (c.name) connectedIds.add(c.name);
          if (parsed.raw) connectedIds.add(parsed.raw);
        });
        if (!remotes.length) {
          listEl.innerHTML = `<div class="p3-empty">${_esc(_t("暂未配置 SSH 远端主机"))}</div>`;
          this.renderCloudRemoteExtras(container);
          return;
        }
        listEl.innerHTML = remotes.map((rm, idx) => {
          const id = rm.remoteId || rm.name || "";
          const parsed = parseMultiHop(rm);
          const summary = parsed.hops.length
            ? parsed.hops.map((hop) => hop?.host ? `${hop.user ? hop.user + "@" : ""}${hop.host}${hop.port && hop.port !== 22 ? ":" + hop.port : ""}` : "").filter(Boolean).join(" → ")
            : (rm.description || parsed.raw || "");
          const isConn = Boolean(
            (rm.remoteId && connectedIds.has(rm.remoteId)) ||
            (parsed.raw && connectedIds.has(parsed.raw)) ||
            (rm.name && connectedIds.has(rm.name))
          );
          return `<div class="p3-row">
            <div class="p3-row-main">
              <div class="p3-row-title">${_esc(rm.name || summary || id)} ${isConn ? `<span class="p3-badge" style="color:#16a34a;">${_esc(_t("已连接"))}</span>` : ""}</div>
              ${summary ? `<div class="p3-row-sub monospaced">${_esc(summary)}</div>` : ""}
            </div>
            <div class="p3-row-actions">
              ${isConn
                ? `<button type="button" class="p3-mini-btn danger" data-ssh-disc="${idx}">${_esc(_t("断开"))}</button>`
                : `<button type="button" class="p3-mini-btn primary" data-ssh-conn="${idx}">${_esc(_t("连接"))}</button>`}
            </div>
          </div>`;
        }).join("");

        listEl.querySelectorAll("[data-ssh-disc]").forEach((btn) => {
          btn.addEventListener("click", async () => {
            const rm = remotes[Number(btn.getAttribute("data-ssh-disc"))];
            if (!rm) return;
            try {
              await fetch("/gateway/remotes/disconnect", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ remoteId: rm.remoteId || rm.name, name: rm.name }),
              });
              this.renderRemoteSshSection(container);
            } catch (err) {
              showToast?.(err?.message || _t("断开 SSH 连接失败"), 2600);
            }
          });
        });
        listEl.querySelectorAll("[data-ssh-conn]").forEach((btn) => {
          btn.addEventListener("click", async () => {
            const rm = remotes[Number(btn.getAttribute("data-ssh-conn"))];
            if (!rm) return;
            const parsed = parseMultiHop(rm);
            const hop = parsed.hops[0] || {};
            const payload = { name: rm.name || hop.host, remoteId: rm.remoteId, host: hop.host, user: hop.user, port: hop.port };
            if (parsed.raw) payload.remoteMultiHop = parsed.raw;
            try {
              const r = await fetch("/gateway/remotes/connect", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify(payload),
              });
              const d = await r.json().catch(() => ({}));
              if (d.job?.jobId) {
                this.pollSshConnectJob(d.job.jobId, rm.name || hop.host, container);
              } else {
                showToast?.(d.error || _t("发起 SSH 连接失败"), 2600);
              }
            } catch (err) {
              showToast?.(err?.message || _t("发起 SSH 连接失败"), 2600);
            }
          });
        });
      } catch (err) {
        if (sshSeq !== this._sshRenderSeq || !listEl || listEl.isConnected === false) return;
        const msg = err?.message || _t("暂未配置 SSH 远端主机");
        listEl.innerHTML = `<div class="p3-empty" style="color:var(--error,#ef4444);">${_esc(msg)}</div>`;
      }
      if (sshSeq !== this._sshRenderSeq || !listEl || listEl.isConnected === false) return;
      this.renderCloudRemoteExtras(container);
    },

    async renderCloudRemoteExtras(container) {
      if (!container) return;
      const extrasSeq = (this._cloudExtrasSeq = (this._cloudExtrasSeq || 0) + 1);
      let extrasEl = container.querySelector("#p4-cloud-extras");
      if (!extrasEl) {
        extrasEl = document.createElement("div");
        extrasEl.id = "p4-cloud-extras";
        extrasEl.style.marginTop = "14px";
        container.appendChild(extrasEl);
      }
      try {
        const [skRes, plRes] = await Promise.all([
          fetch("/gateway/remote/skills").then((r) => r.json()).catch(() => ({})),
          fetch("/gateway/remote/plugins").then((r) => r.json()).catch(() => ({})),
        ]);
        if (extrasSeq !== this._cloudExtrasSeq || extrasEl.isConnected === false) return;
        const localSkills = Array.isArray(skRes.localSkills) ? skRes.localSkills : [];
        const plugins = Array.isArray(plRes.plugins) ? plRes.plugins : [];
        const parts = [];
        if (typeof activeCascadeId === "string" && activeCascadeId) {
          parts.push(`
            <div class="p3-section-header"><span>${_esc(_t("云端会话管理"))}</span></div>
            <div class="p3-list">
              <div class="p3-row">
                <div class="p3-row-main">
                  <div class="p3-row-title">${_esc(_t("移动到云端项目"))}</div>
                  <div class="p3-row-sub">${_esc(_t("将当前远程会话移入其他项目、新建项目或退回独立对话"))}</div>
                </div>
                <button type="button" class="p3-mini-btn primary" id="p4-btn-move-remote-proj">${_esc(_t("移动"))}</button>
              </div>
            </div>`);
        }
        if (skRes.supported && localSkills.length) {
          parts.push(`
            <div class="p3-section-header" style="margin-top:12px;"><span>${_esc(_t("上传本地 Skill 到云端"))}</span></div>
            <div class="p3-list">
              ${localSkills.slice(0, 12).map((sk, idx) => `
                <div class="p3-row">
                  <div class="p3-row-main">
                    <div class="p3-row-title">${_esc(sk.name)}</div>
                    <div class="p3-row-sub monospaced">${_esc(sk.scope || "")}</div>
                  </div>
                  <button type="button" class="p3-mini-btn" data-upload-skill="${idx}">${_esc(_t("上传"))}</button>
                </div>`).join("")}
            </div>`);
        }
        if (plRes.supported && plugins.length) {
          parts.push(`
            <div class="p3-section-header" style="margin-top:12px;"><span>${_esc(_t("云端默认插件"))}</span></div>
            <div class="p3-list">
              ${plugins.map((pl) => {
                const pid = pl.id || pl.pluginId || pl.name || "";
                const isDef = Boolean(pl.isDefault || pl.default);
                return `
                  <div class="p3-row">
                    <div class="p3-row-main">
                      <div class="p3-row-title">${_esc(pl.displayName || pl.name || pid)} ${isDef ? `<span class="p3-badge" style="color:#0d9488;">${_esc(_t("默认"))}</span>` : ""}</div>
                    </div>
                    <button type="button" class="p3-mini-btn ${isDef ? "" : "primary"}" data-default-rplugin="${_esc(pid)}" data-default-next="${isDef ? "0" : "1"}">${_esc(isDef ? _t("取消默认") : _t("设为默认"))}</button>
                  </div>`;
              }).join("")}
            </div>`);
        }
        extrasEl.innerHTML = parts.join("");
        extrasEl.querySelector("#p4-btn-move-remote-proj")?.addEventListener("click", () => {
          this.openMoveRemoteProjectDialog(activeCascadeId);
        });
        extrasEl.querySelectorAll("[data-upload-skill]").forEach((btn) => {
          btn.addEventListener("click", async () => {
            const sk = localSkills[Number(btn.getAttribute("data-upload-skill"))];
            if (!sk) return;
            btn.disabled = true;
            try {
              await this.uploadRemoteSkill(sk.path, sk.name);
            } catch (_) {
            } finally {
              btn.disabled = false;
            }
          });
        });
        extrasEl.querySelectorAll("[data-default-rplugin]").forEach((btn) => {
          btn.addEventListener("click", async () => {
            const pid = btn.getAttribute("data-default-rplugin");
            const next = btn.getAttribute("data-default-next") === "1";
            btn.disabled = true;
            try {
              await this.setDefaultRemotePlugin(pid, next);
            } catch (_) {
            } finally {
              btn.disabled = false;
            }
            if (container && container.isConnected) {
              this.renderCloudRemoteExtras(container);
            }
          });
        });
      } catch (_) {}
    },

    stopSshPoll() {
      this._sshPollGen = (this._sshPollGen || 0) + 1;
      if (this._sshPollTimer) {
        clearInterval(this._sshPollTimer);
        this._sshPollTimer = 0;
      }
    },

    pollSshConnectJob(jobId, name, container) {
      this.stopSshPoll();
      const pollGen = this._sshPollGen;
      let promptOpen = false;
      let inFlight = false;
      let consecutiveErrors = 0;
      const startedAt = Date.now();
      const MAX_SSH_POLL_MS = 120000;
      showToast?.(`${_t("正在连接 SSH")} ${name}…`);
      this._sshPollTimer = setInterval(async () => {
        if (pollGen !== this._sshPollGen) return;
        const sheetNew = document.getElementById("sheet-new");
        const modalClosed = (sheetNew && sheetNew.classList.contains("hidden")) || (container && !container.isConnected);
        if (modalClosed) {
          this.stopSshPoll();
          return;
        }
        if (Date.now() - startedAt > MAX_SSH_POLL_MS) {
          this.stopSshPoll();
          showToast?.(_t("SSH 连接超时，请重试"), 3000);
          return;
        }
        if (promptOpen || inFlight) return;
        inFlight = true;
        try {
          const r = await fetch(`/gateway/remotes/connect/status?jobId=${encodeURIComponent(jobId)}`);
          if (pollGen !== this._sshPollGen) return;
          if (!r.ok) {
            consecutiveErrors++;
            if (consecutiveErrors >= 10) {
              this.stopSshPoll();
              showToast?.(_t("SSH 连接状态查询失败"), 3000);
            }
            return;
          }
          consecutiveErrors = 0;
          const d = await r.json().catch(() => ({}));
          if (pollGen !== this._sshPollGen) return;
          const job = d.job;
          if (!job) return;
          if (job.status === "prompt" && !promptOpen) {
            promptOpen = true;
            let ans = null;
            try {
              ans = await window.MgyDialog.prompt(job.prompt?.message || _t("请输入 SSH 认证信息 / 密码："), "", {
                inputType: job.prompt?.isSecret === false ? "text" : "password",
              });
            } finally {
              promptOpen = false;
            }
            if (pollGen !== this._sshPollGen) return;
            if (ans === null) {
              this.stopSshPoll();
              showToast?.(_t("已取消 SSH 连接"));
              return;
            }
            await fetch("/gateway/remotes/prompt", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ jobId, response: ans }),
            });
          } else if (job.status === "connected") {
            this.stopSshPoll();
            showToast?.(`${_t("已连接远端主机")} ${name}`);
            this.renderRemoteSshSection(container);
            if (typeof openNewSheet === "function") openNewSheet();
          } else if (job.status === "error" || job.done) {
            this.stopSshPoll();
            if (job.error) showToast?.(job.error, 3000);
          }
        } catch (_) {
          if (pollGen !== this._sshPollGen) return;
          consecutiveErrors++;
          if (consecutiveErrors >= 10) {
            this.stopSshPoll();
            showToast?.(_t("SSH 连接中断，请重试"), 3000);
          }
        } finally {
          inFlight = false;
        }
      }, 950);
    },

    // --- 5b. Antigravity 2.39.0 Remote Conversation Tools (Move to Project, Remote Skills, Default Remote Plugin) ---
    async openMoveRemoteProjectDialog(cascadeId, onDone) {
      if (!cascadeId) return;
      const target = await window.MgyDialog.prompt(_t("输入目标云端项目 ID（留空则移回独立对话，输入 new:<项目名> 可新建项目）："), "", { title: _t("移动到项目") });
      if (target === null) return;
      const trimmed = target.trim();
      const payload = { cascadeId };
      if (!trimmed) {
        payload.standalone = true;
      } else if (trimmed.toLowerCase().startsWith("new:")) {
        payload.createProjectName = trimmed.slice(4).trim();
      } else {
        payload.projectId = trimmed;
      }
      try {
        const r = await fetch("/gateway/remote/move-project", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        const d = await r.json().catch(() => ({}));
        if (d.unsupported) {
          showToast?.(_t("当前宿主机未启用云端项目移动能力"), 2800);
          return;
        }
        if (!r.ok || d.ok === false) throw new Error(d.error || `HTTP ${r.status}`);
        showToast?.(payload.standalone ? _t("已移回独立对话") : _t("已移动到目标项目"), 2400);
        onDone?.();
      } catch (err) {
        showToast?.(_t("移动到项目失败: ") + (err.message || err), 3000);
      }
    },

    async uploadRemoteSkill(skillPath, name) {
      try {
        const r = await fetch("/gateway/remote/skills", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ skillPath, name }),
        });
        const d = await r.json().catch(() => ({}));
        if (d.unsupported) {
          showToast?.(_t("当前宿主机未启用云端 Skill 上传"), 2800);
          return false;
        }
        if (!r.ok || d.ok === false) throw new Error(d.error || `HTTP ${r.status}`);
        showToast?.(_t("已上传技能到云端"), 2400);
        return true;
      } catch (err) {
        showToast?.(_t("上传远程技能失败: ") + (err.message || err), 3000);
        return false;
      }
    },

    async setDefaultRemotePlugin(pluginId, enabled = true) {
      try {
        const r = await fetch("/gateway/remote/plugins", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ action: "set_default", pluginId, enabled }),
        });
        const d = await r.json().catch(() => ({}));
        if (d.unsupported) {
          showToast?.(_t("当前宿主机未启用云端插件管理"), 2800);
          return false;
        }
        if (!r.ok || d.ok === false) throw new Error(d.error || `HTTP ${r.status}`);
        showToast?.(_t("已更新默认远程插件"), 2400);
        return true;
      } catch (err) {
        showToast?.(_t("更新远程插件失败: ") + (err.message || err), 3000);
        return false;
      }
    },

    // --- 6. Worktree PR Create / Update (Embedded in #sheet-git) ---
    async openWorktreePrDialog(cascadeId, onDone) {
      const title = await window.MgyDialog.prompt(_t("输入 Worktree PR 标题（留空由桌面端自动生成）："), "", { title: _t("创建 Worktree PR") });
      if (title === null) return;
      const draft = await window.MgyDialog.confirm(_t("是否创建为草稿 PR (Draft)？（点「取消」则创建正式 PR）"), { confirmText: _t("草稿 PR"), cancelText: _t("正式 PR") });
      try {
        const r = await fetch("/gateway/worktree/pr", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ cascadeId, title: title.trim(), draft }),
        });
        const d = await r.json().catch(() => ({}));
        if (!r.ok || d.ok === false) throw new Error(d.error || `HTTP ${r.status}`);
        showToast?.(d.prUrl ? `${_t("PR 已同步:")} ${d.prUrl}` : _t("Worktree PR 已创建 / 更新"), 3200);
        if (d.prUrl && typeof isSafeURL === "function" && isSafeURL(d.prUrl)) {
          window.open(d.prUrl, "_blank", "noopener,noreferrer");
        }
        onDone?.();
      } catch (err) {
        showToast?.(_t("同步 PR 失败: ") + (err.message || err), 3000);
      }
    },

    // --- 7. Artifact Version Snapshots (Shown ONLY when snapshots.length > 1) ---
    bindArtifactHistoryButton() {
      document.getElementById("btn-md-viewer-history")?.addEventListener("click", () => {
        this.openArtifactSnapshotsPicker();
      });
    },

    async refreshArtifactSnapshots(cascadeId, uri) {
      const seq = (this._snapshotsSeq = (this._snapshotsSeq || 0) + 1);
      const btn = document.getElementById("btn-md-viewer-history");
      this._activeSnapshots = [];
      if (btn) btn.classList.add("hidden");
      if (!cascadeId || !uri) return;
      try {
        const res = await fetch(`/gateway/artifacts/snapshots?cascadeId=${encodeURIComponent(cascadeId)}&artifactUri=${encodeURIComponent(uri)}`);
        const d = await res.json().catch(() => ({}));
        if (seq !== this._snapshotsSeq) return;
        const list = Array.isArray(d.snapshots) ? d.snapshots : [];
        this._activeSnapshots = list;
        if (btn && list.length > 1) {
          btn.classList.remove("hidden");
          btn.title = `${_t("历史版本快照")} (${list.length})`;
        }
      } catch (_) {}
    },

    openArtifactSnapshotsPicker() {
      const snaps = this._activeSnapshots || [];
      if (snaps.length <= 1) return;
      let overlay = document.getElementById("p4-snapshots-overlay");
      if (!overlay) {
        overlay = document.createElement("div");
        overlay.id = "p4-snapshots-overlay";
        overlay.className = "ios-sheet-overlay hidden";
        document.body.appendChild(overlay);
      }
      overlay.innerHTML = `
        <div class="ios-sheet-card" style="max-height:76vh;">
          <div class="sheet-grabber"></div>
          <div class="sheet-header">
            <div style="width:48px;"></div>
            <h2 class="sheet-title">${_esc(_t("历史版本快照"))} (${snaps.length})</h2>
            <button type="button" class="sheet-header-btn primary" id="p4-snap-close">${_esc(_t("完成"))}</button>
          </div>
          <div class="sheet-body" style="padding:12px 16px 24px;display:flex;flex-direction:column;gap:8px;">
            ${snaps.map((s, idx) => `
              <button type="button" class="p4-hit-card" data-snap-idx="${idx}">
                <div class="p4-hit-head"><span>v${idx + 1} · ${_esc(s.artifactName || "")}</span><span class="p4-hit-line">${_esc(s.lastEdited || "")}</span></div>
                ${s.summary ? `<div class="p4-hit-snippet">${_esc(s.summary)}</div>` : ""}
              </button>`).join("")}
          </div>
        </div>`;
      overlay.classList.remove("hidden");
      overlay.onclick = (e) => { if (e.target === overlay) overlay.classList.add("hidden"); };
      document.getElementById("p4-snap-close")?.addEventListener("click", () => overlay.classList.add("hidden"));
      overlay.querySelectorAll("[data-snap-idx]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const idx = Number(btn.getAttribute("data-snap-idx"));
          const snap = snaps[idx];
          overlay.classList.add("hidden");
          const contentEl = document.getElementById("md-viewer-content");
          if (snap && contentEl && typeof renderMarkdown === "function") {
            const renderSnapshot = () => {
              contentEl.innerHTML = `<div class="p4-warn-box" style="display:flex;justify-content:space-between;align-items:center;"><span>${_esc(_t(`正在查看历史快照 v${idx + 1}`))}</span><button type="button" class="p3-mini-btn" id="p4-snap-latest">${_esc(_t("返回最新版"))}</button></div>` + renderMarkdown(snap.content || "");
              if (typeof renderAllMermaidDiagrams === "function") renderAllMermaidDiagrams(contentEl);
              document.getElementById("p4-snap-latest")?.addEventListener("click", () => {
                window.__rerenderActiveViewerSnapshot = null;
                if (typeof openMarkdownViewer === "function" && typeof currentViewerUri === "string") {
                  openMarkdownViewer(currentViewerUri);
                }
              });
              if (typeof window.ensureKatexLoaded === "function" &&
                  !(window.katex && typeof window.katex.renderToString === "function") &&
                  contentEl.querySelector(".math-display-block:not(.katex-rendered), .math-inline:not(.katex-inline)")) {
                window.ensureKatexLoaded();
              }
            };
            window.__rerenderActiveViewerSnapshot = renderSnapshot;
            renderSnapshot();
          }
        });
      });
    },

    // --- 8. Marketplace Search / Featured (Embedded in Tools -> Plugins Tab) ---
    async renderMarketplaceSection(container, installedIds, onInstalled, options = {}) {
      if (!container) return;
      if (options?.marketplaceDisabled) {
        container.innerHTML = `
          <div class="p3-section-header" style="margin-top:14px;"><span>${_esc(_t("插件市场"))}</span></div>
          <div class="p4-warn-box">${_esc(_t("该组织管理员已禁用插件市场"))}</div>`;
        return;
      }
      container.innerHTML = `
        <div class="p3-section-header" style="margin-top:14px;"><span>${_esc(_t("插件市场"))}</span></div>
        <div class="p4-search-bar" style="margin-bottom:8px;">
          <input type="search" id="p4-mkt-q" class="p3-input" placeholder="${_esc(_t("搜索插件市场…"))}" />
          <button type="button" id="p4-mkt-go" class="p3-mini-btn primary">${_esc(_t("搜索"))}</button>
        </div>
        <div id="p4-mkt-list" class="p3-list"><div class="p3-empty">${_esc(_t("加载精选插件中…"))}</div></div>`;

      let mktSeq = 0;
      const load = async (q) => {
        const listEl = document.getElementById("p4-mkt-list");
        if (!listEl) return;
        const mySeq = ++mktSeq;
        const url = q ? `/gateway/marketplace/search?q=${encodeURIComponent(q)}&limit=20` : "/gateway/marketplace/featured";
        try {
          const r = await fetch(url);
          const d = await r.json().catch(() => ({}));
          if (mySeq !== mktSeq || listEl.isConnected === false) return;
          if (r.status === 403 || d.code === "MARKETPLACE_DISABLED_BY_ADMIN" || d.marketplaceDisabled) {
            listEl.innerHTML = `<div class="p4-warn-box">${_esc(d.error || _t("该组织管理员已禁用插件市场"))}</div>`;
            return;
          }
          if (!r.ok) {
            listEl.innerHTML = `<div class="p3-empty">${_esc(d.error || _t("加载插件市场失败"))}</div>`;
            return;
          }
          const items = Array.isArray(d.items) ? d.items : [];
          if (!items.length) {
            listEl.innerHTML = `<div class="p3-empty">${_esc(_t("未找到市场插件"))}</div>`;
            return;
          }
          listEl.innerHTML = items.map((it) => {
            const done = it.installed || installedIds.has(it.id);
            return `<div class="p3-row">
              <div class="p3-row-main">
                <div class="p3-row-title">${_esc(it.name || it.id)}</div>
                <div class="p3-row-sub">${_esc(it.description || it.author || "")}</div>
              </div>
              ${done
                ? `<span class="p3-badge">${_esc(_t("已安装"))}</span>`
                : `<button type="button" class="p3-mini-btn primary" data-mkt-install="${_esc(it.id)}">${_esc(_t("安装"))}</button>`}
            </div>`;
          }).join("");
          listEl.querySelectorAll("[data-mkt-install]").forEach((btn) => {
            btn.addEventListener("click", async () => {
              const pluginId = btn.getAttribute("data-mkt-install");
              btn.disabled = true;
              try {
                const ir = await fetch("/gateway/plugins/install", {
                  method: "POST",
                  headers: { "Content-Type": "application/json" },
                  body: JSON.stringify({ pluginId, cascadeId: typeof activeCascadeId === "string" ? activeCascadeId : "", autoResume: false }),
                });
                const idata = await ir.json().catch(() => ({}));
                if (ir.ok && idata.success !== false) {
                  showToast?.(_t("插件安装成功"));
                  onInstalled?.();
                } else {
                  btn.disabled = false;
                  showToast?.(idata.error || idata.message || _t("插件安装失败"));
                }
              } catch (err) {
                btn.disabled = false;
                showToast?.(err?.message || _t("插件安装失败"));
              }
            });
          });
        } catch (_) {
          if (mySeq !== mktSeq || listEl.isConnected === false) return;
          listEl.innerHTML = `<div class="p3-empty">${_esc(_t("加载插件市场失败"))}</div>`;
        }
      };

      document.getElementById("p4-mkt-go")?.addEventListener("click", () => load(document.getElementById("p4-mkt-q")?.value.trim()));
      document.getElementById("p4-mkt-q")?.addEventListener("keydown", (e) => {
        if (e.key === "Enter") load(e.target.value.trim());
      });
      load("");
    },

    // --- 9. Unified Long-Press Context ActionSheet (Rename / Star / Pin / Mute / Archive / Delete) ---
    openConvContextMenu(id, title) {
      if (!id) return;
      const item = typeof currentTrajectories === "object" ? currentTrajectories[id] : null;
      const isSideQuestion = Boolean(item?.isSideQuestion);
      const isPinned = !isSideQuestion && Boolean(item?.annotations?.pinned);
      const isMuted = !isSideQuestion && Boolean(item?.annotations?.muted);
      const isStarred = !isSideQuestion && Boolean(item?.annotations?.starred);
      const isArchived = !isSideQuestion && Boolean(item?.annotations?.archived);

      let overlay = document.getElementById("p4-conv-menu-overlay");
      if (!overlay) {
        overlay = document.createElement("div");
        overlay.id = "p4-conv-menu-overlay";
        overlay.className = "ios-actionsheet-overlay hidden";
        document.body.appendChild(overlay);
      }
      const primaryActionButtons = isSideQuestion
        ? ""
        : `
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-rename">${_esc(_t("重命名会话"))}</button>
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-move-project">${_esc(_t("移至项目"))}</button>
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-star">${_esc(isStarred ? _t("取消星标") : _t("星标会话"))}</button>
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-pin">${_esc(isPinned ? _t("取消置顶") : _t("置顶会话"))}</button>
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-mute">${_esc(isMuted ? _t("取消静音") : _t("静音通知"))}</button>
            <button type="button" class="ios-actionsheet-btn" id="p4-cm-archive">${_esc(isArchived ? _t("取消归档") : _t("归档会话"))}</button>`;
      overlay.innerHTML = `
        <div class="ios-actionsheet-backdrop" id="p4-conv-menu-backdrop"></div>
        <div class="ios-actionsheet-container">
          <div class="ios-actionsheet-group">
            <div class="ios-actionsheet-header">
              <span class="actionsheet-title">${_esc(title || _t("会话操作"))}</span>
            </div>${primaryActionButtons}
            <button type="button" class="ios-actionsheet-btn destructive" id="p4-cm-delete">${_esc(_t("删除会话"))}</button>
          </div>
          <div class="ios-actionsheet-group">
            <button type="button" class="ios-actionsheet-btn cancel" id="p4-cm-cancel">${_esc(_t("取消"))}</button>
          </div>
        </div>`;
      overlay.classList.remove("hidden");
      const close = () => overlay.classList.add("hidden");
      document.getElementById("p4-conv-menu-backdrop")?.addEventListener("click", close);
      document.getElementById("p4-cm-cancel")?.addEventListener("click", close);
      document.getElementById("p4-cm-rename")?.addEventListener("click", () => {
        close();
        if (typeof openRenameAlert === "function") openRenameAlert(id, title);
      });
      document.getElementById("p4-cm-move-project")?.addEventListener("click", () => {
        close();
        this.openMoveConversationToProject(id, title);
      });
      document.getElementById("p4-cm-star")?.addEventListener("click", () => {
        close();
        this.toggleStarConversation(id, !isStarred);
      });
      document.getElementById("p4-cm-pin")?.addEventListener("click", () => {
        close();
        this.togglePinConversation(id, !isPinned);
      });
      document.getElementById("p4-cm-mute")?.addEventListener("click", () => {
        close();
        this.toggleMuteConversation(id, !isMuted);
      });
      document.getElementById("p4-cm-archive")?.addEventListener("click", () => {
        close();
        if (typeof openArchiveActionSheet === "function") openArchiveActionSheet(id, !isArchived);
      });
      document.getElementById("p4-cm-delete")?.addEventListener("click", () => {
        close();
        if (typeof openDeleteActionSheet === "function") openDeleteActionSheet(id);
      });
    },

    async openMoveConversationToProject(id, title) {
      if (!id || currentTrajectories?.[id]?.isSideQuestion) return;
      let projects = [];
      try {
        const res = await fetch("/gateway/projects", { credentials: "same-origin" });
        if (res.ok) {
          const data = await res.json();
          if (Array.isArray(data)) projects = data;
        }
      } catch (_) {}
      const validProjects = projects.filter((p) => p && p.id && p.id !== "outside-of-project" && !p.archived);
      const curProjId = String(currentTrajectories?.[id]?.trajectoryMetadata?.projectId || currentTrajectories?.[id]?.projectId || "").trim();
      const normalizedCur = curProjId && curProjId !== "outside-of-project" ? curProjId : "";

      const actions = validProjects.map((p) => {
        const label = p.alias || p.name || p.id;
        return {
          id: p.id,
          label: p.id === normalizedCur ? `✓ ${label}` : label,
        };
      });
      if (normalizedCur) {
        actions.push({ id: "outside-of-project", label: _t("移出项目") });
      }
      if (actions.length === 0) {
        showToast?.(_t("暂无可移入的项目"));
        return;
      }
      if (!window.MgyDialog?.actionSheet) return;
      const picked = await window.MgyDialog.actionSheet({
        title: _t("移至项目"),
        subtitle: title || "",
        actions,
      });
      if (!picked || picked === normalizedCur) return;
      try {
        await rpc("UpdateConversationAnnotations", {
          cascadeIds: [id],
          annotations: { projectId: picked },
          mergeAnnotations: true,
        });
        if (currentTrajectories?.[id]) {
          if (!currentTrajectories[id].trajectoryMetadata) currentTrajectories[id].trajectoryMetadata = {};
          currentTrajectories[id].trajectoryMetadata.projectId = picked;
          const targetProj = validProjects.find((p) => p.id === picked);
          if (picked === "outside-of-project") {
            currentTrajectories[id].workspaceName = "";
            currentTrajectories[id].projectId = "";
          } else if (targetProj) {
            currentTrajectories[id].workspaceName = targetProj.alias || targetProj.name || "";
            currentTrajectories[id].projectId = picked;
          }
          if (typeof renderConversationList === "function") {
            renderConversationList(currentTrajectories, { forceReorder: true });
          }
        }
        if (typeof loadConversations === "function") loadConversations();
        showToast?.(picked === "outside-of-project" ? _t("已移出项目") : _t("已移至项目"));
      } catch (_) {
        showToast?.(_t("移动项目失败"));
      }
    },

    async toggleMuteConversation(id, muted) {
      if (!id || currentTrajectories?.[id]?.isSideQuestion) return;
      const prev = currentTrajectories?.[id]?.annotations?.muted;
      if (currentTrajectories && currentTrajectories[id]) {
        if (!currentTrajectories[id].annotations) currentTrajectories[id].annotations = {};
        currentTrajectories[id].annotations.muted = muted;
        if (typeof renderConversationList === "function") {
          renderConversationList(currentTrajectories, { forceReorder: false });
        }
      }
      try {
        const res = await fetch("/gateway/cascade/mute", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ cascadeId: id, muted: !!muted }),
        });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        showToast?.(muted ? _t("已静音通知") : _t("已取消静音"));
      } catch (_) {
        if (currentTrajectories && currentTrajectories[id]?.annotations) {
          currentTrajectories[id].annotations.muted = prev;
          if (typeof renderConversationList === "function") {
            renderConversationList(currentTrajectories, { forceReorder: false });
          }
        }
        showToast?.(_t("静音操作失败"));
      }
    },

    async toggleStarConversation(id, starred) {
      if (!id || currentTrajectories?.[id]?.isSideQuestion) return;
      const prev = currentTrajectories?.[id]?.annotations?.starred;
      if (currentTrajectories && currentTrajectories[id]) {
        if (!currentTrajectories[id].annotations) currentTrajectories[id].annotations = {};
        currentTrajectories[id].annotations.starred = starred;
        if (typeof renderConversationList === "function") {
          renderConversationList(currentTrajectories, { forceReorder: true });
        }
      }
      try {
        const res = await fetch("/gateway/cascade/star", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ cascadeId: id, starred: !!starred }),
        });
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        showToast?.(starred ? _t("已添加星标") : _t("已取消星标"));
      } catch (_) {
        if (currentTrajectories && currentTrajectories[id]?.annotations) {
          currentTrajectories[id].annotations.starred = prev;
          if (typeof renderConversationList === "function") {
            renderConversationList(currentTrajectories, { forceReorder: true });
          }
        }
        showToast?.(_t("星标操作失败"));
      }
    },

    async togglePinConversation(id, pinned) {
      if (!id || currentTrajectories?.[id]?.isSideQuestion) return;
      const prev = currentTrajectories?.[id]?.annotations?.pinned;
      if (currentTrajectories && currentTrajectories[id]) {
        if (!currentTrajectories[id].annotations) currentTrajectories[id].annotations = {};
        currentTrajectories[id].annotations.pinned = pinned;
        if (typeof renderConversationList === "function") {
          renderConversationList(currentTrajectories, { forceReorder: true });
        }
      }
      try {
        await rpc("UpdateConversationAnnotations", {
          cascadeIds: [id],
          annotations: { pinned },
          mergeAnnotations: true,
        });
        if (window.gatewayOrderState) {
          const cur = Array.isArray(window.gatewayOrderState.pinnedConversationOrder)
            ? window.gatewayOrderState.pinnedConversationOrder.filter((x) => x !== id)
            : [];
          window.gatewayOrderState.pinnedConversationOrder = pinned ? [id, ...cur] : cur;
          window.pushGatewayOrderPatch?.({ pinnedConversationOrder: window.gatewayOrderState.pinnedConversationOrder });
          if (typeof renderConversationList === "function" && currentTrajectories) {
            renderConversationList(currentTrajectories, { forceReorder: true });
          }
        }
        showToast?.(pinned ? _t("已置顶会话") : _t("已取消置顶"));
      } catch (_) {
        if (currentTrajectories && currentTrajectories[id]?.annotations) {
          currentTrajectories[id].annotations.pinned = prev;
          if (typeof renderConversationList === "function") {
            renderConversationList(currentTrajectories, { forceReorder: true });
          }
        }
        showToast?.(_t("置顶操作失败"));
      }
    },
  };

  window.Phase4 = Phase4;
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", () => Phase4.init());
  } else {
    Phase4.init();
  }
})();
